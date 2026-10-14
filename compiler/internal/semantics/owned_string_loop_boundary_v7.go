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
	leafStorage := map[string]bool{}
	emptyGuarded := map[string]bool{}
	var block func([]frontend.Stmt, bool, map[string]bool) error
	block = func(stmts []frontend.Stmt, loop bool, written map[string]bool) error {
		for _, stmt := range stmts {
			for _, expr := range ownedStringStatementReadsV10(stmt) {
				if err := rejectEmptyGuardedStringReadV10(expr, emptyGuarded); err != nil {
					return err
				}
			}
			switch s := stmt.(type) {
			case *frontend.LetStmt:
				delete(emptyGuarded, s.Name)
				leafStorage[s.Name] = ownedStringLeafStorageBirthV10(
					s.Value, locals[s.Name].TypeName, types, leafStorage,
				)
				if !loop {
					continue
				}
				delete(written, s.Name)
				if source, direct := canonicalOwnershipAccessPath(s.Value); direct {
					root, _, _ := strings.Cut(source, ".")
					info := types[locals[root].TypeName]
					if written[root] && info != nil && info.Kind == TypeStruct && source == root &&
						OwnedStringGuardedSuccessorTypeV10(locals[root].TypeName, types) &&
						!ownedStringStructSuccessorV8(locals[root].TypeName, types) && !leafStorage[root] {
						return ownershipDiagnosticf(s.At,
							"guarded String move after replacement requires direct frame leaf storage; "+
								"called roots need a guarded token writeback proof")
					}
					if written[root] && info != nil && info.Kind == TypeStruct && source == root &&
						!ownedStringStructSuccessorV8(locals[root].TypeName, types) &&
						!OwnedStringGuardedSuccessorTypeV10(locals[root].TypeName, types) {
						return ownershipDiagnosticf(s.At,
							"owned String aggregate move after loop replacement requires "+
								"successor-generation alias proof; move before replacement")
					}
				}
			case *frontend.AssignStmt:
				path, direct := canonicalOwnershipAccessPath(s.Target)
				root, _, _ := strings.Cut(path, ".")
				name := locals[root].TypeName
				fieldType := ownedStringStoragePathTypeV10(name, path, types)
				_, _, parameter := state.resourceParamOwnershipForPath(root)
				if direct && path != root && fieldType == "str?" && !parameter && !leafStorage[root] {
					return ownershipDiagnosticf(s.At,
						"optional String field replacement requires direct frame leaf storage; "+
							"called or parameter roots need guarded token writeback proof")
				}
				if !loop {
					continue
				}
				info := types[name]
				if !direct || !stringAggregateContainsV7(name, types) || info == nil {
					continue
				}
				if path == root {
					if _, none := s.Value.(*frontend.NoneLitExpr); !none {
						leafStorage[root] = ownedStringLeafStorageBirthV10(s.Value, name, types, leafStorage)
					}
				} else {
					leafStorage[root] = leafStorage[root] &&
						ownedStringLeafStorageBirthV10(s.Value, fieldType, types, leafStorage)
				}
				if _, none := s.Value.(*frontend.NoneLitExpr); none &&
					info.Kind == TypeOptional && written[root] && name != "str?" &&
					OwnedStringGuardedSuccessorTypeV10(name, types) && !leafStorage[root] {
					return ownershipDiagnosticf(s.At,
						"guarded String none after replacement requires direct frame leaf storage; "+
							"called roots need a guarded token writeback proof")
				}
				if _, none := s.Value.(*frontend.NoneLitExpr); none &&
					info.Kind == TypeOptional && written[root] && name != "str?" &&
					!OwnedStringGuardedSuccessorTypeV10(name, types) {
					return ownershipDiagnosticf(s.At,
						"owned String optional none after loop replacement requires "+
							"successor-generation alias proof; drop the present value")
				}
				if info.Kind == TypeStruct || info.Kind == TypeOptional {
					written[root] = true
				}
				if path == root {
					_, none := s.Value.(*frontend.NoneLitExpr)
					emptyGuarded[root] = none && info.Kind == TypeOptional && name != "str?" &&
						OwnedStringGuardedSuccessorTypeV10(name, types)
				}
			case *frontend.DropStmt:
				path, direct := canonicalOwnershipAccessPath(s.Value)
				if direct && !strings.Contains(path, ".") &&
					OwnedStringGuardedSuccessorTypeV10(locals[path].TypeName, types) {
					info := types[locals[path].TypeName]
					_, plain := OwnedReleaseLeavesV2(locals[path].TypeName, types)
					if info.Kind == TypeStruct && !plain && !leafStorage[path] {
						if closureAggregateGuardedDropV10(s.Value, locals[path].TypeName, types, state) {
							continue
						}
						return ownershipDiagnosticf(s.At,
							"guarded String drop requires direct frame leaf storage; "+
								"called roots need their guarded release ABI")
					}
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
