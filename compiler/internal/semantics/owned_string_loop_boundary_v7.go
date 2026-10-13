package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// A loop needs a successor-generation alias proof for these combinations.
// Keep the materializer's existing refusal as a second boundary. Straight-line
// replacement and a loop's replacement followed by drop remain supported.
func rejectOwnedStringLoopSuccessorV7(
	stmts []frontend.Stmt, locals map[string]LocalInfo, types map[string]*TypeInfo,
	state *regionState,
) error {
	if state == nil || !state.explicitMemoryRuntimeV2 {
		return nil
	}
	var block func([]frontend.Stmt, bool, map[string]bool) error
	block = func(stmts []frontend.Stmt, loop bool, written map[string]bool) error {
		for _, stmt := range stmts {
			switch s := stmt.(type) {
			case *frontend.LetStmt:
				if !loop {
					continue
				}
				delete(written, s.Name)
				if source, direct := canonicalOwnershipAccessPath(s.Value); direct {
					root, _, _ := strings.Cut(source, ".")
					info := types[locals[root].TypeName]
					if written[root] && info != nil && info.Kind == TypeStruct && source == root &&
						!ownedStringStructSuccessorV8(locals[root].TypeName, types) {
						return ownershipDiagnosticf(s.At,
							"owned String aggregate move after loop replacement requires "+
								"successor-generation alias proof; move before replacement")
					}
				}
			case *frontend.AssignStmt:
				if !loop {
					continue
				}
				path, direct := canonicalOwnershipAccessPath(s.Target)
				root, _, _ := strings.Cut(path, ".")
				name := locals[root].TypeName
				info := types[name]
				if !direct || !stringAggregateContainsV7(name, types) || info == nil {
					continue
				}
				if _, none := s.Value.(*frontend.NoneLitExpr); none &&
					info.Kind == TypeOptional && written[root] && name != "str?" {
					return ownershipDiagnosticf(s.At,
						"owned String optional none after loop replacement requires "+
							"successor-generation alias proof; drop the present value")
				}
				if info.Kind == TypeStruct || info.Kind == TypeOptional {
					written[root] = true
				}
			case *frontend.WhileStmt:
				if err := block(s.Body, true, map[string]bool{}); err != nil {
					return err
				}
			case *frontend.ForRangeStmt:
				if err := block(s.Body, true, map[string]bool{}); err != nil {
					return err
				}
			case *frontend.IfStmt:
				if err := block(s.Then, loop, written); err != nil {
					return err
				}
				if err := block(s.Else, loop, written); err != nil {
					return err
				}
			case *frontend.IfLetStmt:
				if err := block(s.Then, loop, written); err != nil {
					return err
				}
				if err := block(s.Else, loop, written); err != nil {
					return err
				}
			case *frontend.MatchStmt:
				for _, arm := range s.Cases {
					if err := block(arm.Body, loop, written); err != nil {
						return err
					}
				}
			case *frontend.UnsafeStmt:
				if err := block(s.Body, loop, written); err != nil {
					return err
				}
			case *frontend.IslandStmt:
				if err := block(s.Body, loop, written); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return block(stmts, false, map[string]bool{})
}
