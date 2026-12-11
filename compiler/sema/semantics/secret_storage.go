package semantics

import (
	"fmt"
	"strings"

	frontend "tetra_language/compiler/frontend/syntax"
)

// SecretBufferName identifies one compiler-owned byte allocation. Source
// identifiers cannot contain angle brackets. Locals are unique per function.
func SecretBufferName(at frontend.Position, slot int) string {
	return fmt.Sprintf("<secret:%d:%d:%d>", at.Line, at.Col, slot)
}

// Put backing allocations in the ordinary checked body before release planning.
// The planner owns their lifetimes and accounting. Drop wipes the private bytes
// before the backing owners are released. A declassified local receives its own
// copy, so explicitly dropping its source cannot invalidate it.
func prepareSecretStorage(
	fn *frontend.FuncDecl, locals map[string]LocalInfo, slots *int, types map[string]*TypeInfo,
) (*frontend.FuncDecl, error) {
	declare := func(name, typ string, at frontend.Position, value frontend.Expr) frontend.Stmt {
		width := types[typ].SlotCount
		locals[name] = LocalInfo{Base: *slots, TypeName: typ, SlotCount: width}
		*slots += width
		return &frontend.LetStmt{
			Name: name, At: at, Value: value,
			Type: frontend.TypeRef{At: at, Name: typ, Kind: frontend.TypeRefNamed},
		}
	}
	var failed error
	var expand func([]frontend.Stmt) []frontend.Stmt
	expand = func(stmts []frontend.Stmt) []frontend.Stmt {
		var out []frontend.Stmt
		for _, stmt := range stmts {
			switch s := stmt.(type) {
			case *frontend.LetStmt:
				e, ok := s.Value.(*frontend.CallExpr)
				if !ok || !IsSecretOperation(e.Name) {
					break
				}
				payload := strings.TrimPrefix(e.ResolvedType, "secret.")
				offsets, err := SecretByteSlots(payload, types)
				if err != nil {
					failed = err
					return nil
				}
				if len(offsets) == 0 {
					break
				}
				input, named := e.Args[0].(*frontend.IdentExpr)
				if !named || locals[input.Name].SlotCount == 0 {
					name := SecretBufferName(e.At, -1)
					out = append(out, declare(name, payload, e.At, e.Args[0]))
					input = &frontend.IdentExpr{Name: name, At: e.At}
					copyCall, copyLet := *e, *s
					copyCall.Args = []frontend.Expr{input}
					copyLet.Value = &copyCall
					stmt = &copyLet
				}
				for _, offset := range offsets {
					name := SecretBufferName(e.At, offset)
					if _, exists := locals[name]; exists {
						failed = privacyDiagnosticf(e.At, "duplicate secret storage binding")
						return nil
					}
					// Internal view of the checked pointer/length pair. No payload
					// expression is re-evaluated to determine a buffer length.
					length := name + ".len"
					locals[length] = LocalInfo{
						Base: locals[input.Name].Base + offset + 1, TypeName: "i32", SlotCount: 1,
					}
					at := e.At
					// Allocation provenance must be distinct from both the input
					// expression and the consuming let, including on a single line.
					at.File += name
					makeBytes := &frontend.CallExpr{
						Name: "core.make_u8", At: at, ResolvedType: "[]u8",
						Args: []frontend.Expr{&frontend.IdentExpr{Name: length, At: at}},
					}
					out = append(out, declare(name, "[]u8", at, makeBytes))
				}
			case *frontend.IfStmt:
				t := *s
				t.Then, t.Else = expand(s.Then), expand(s.Else)
				stmt = &t
			case *frontend.IfLetStmt:
				t := *s
				t.Then, t.Else = expand(s.Then), expand(s.Else)
				stmt = &t
			case *frontend.WhileStmt:
				t := *s
				t.Body = expand(s.Body)
				stmt = &t
			case *frontend.ForRangeStmt:
				t := *s
				t.Body = expand(s.Body)
				stmt = &t
			case *frontend.MatchStmt:
				t := *s
				t.Cases = append([]frontend.MatchCase(nil), s.Cases...)
				for i := range t.Cases {
					t.Cases[i].Body = expand(s.Cases[i].Body)
				}
				stmt = &t
			case *frontend.UnsafeStmt:
				t := *s
				t.Body = expand(s.Body)
				stmt = &t
			case *frontend.IslandStmt:
				t := *s
				t.Body = expand(s.Body)
				stmt = &t
			case *frontend.DeferStmt:
				t := *s
				t.Body = expand(s.Body)
				stmt = &t
			}
			out = append(out, stmt)
		}
		return out
	}
	decl := *fn
	decl.Body = expand(fn.Body)
	return &decl, failed
}
