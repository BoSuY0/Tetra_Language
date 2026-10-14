package semantics

import (
	"fmt"
	"maps"

	"tetra_language/compiler/internal/frontend"
)

// An inline put owns its temporary before replacement starts. This private
// statement expansion changes no frontend fields or public value slots.
func prepareInlineEnumElementPutsV10(
	fn *frontend.FuncDecl, types map[string]*TypeInfo, module string, imports map[string]string,
) {
	locals := map[string]string{}
	changed := false
	var walk func([]frontend.Stmt) []frontend.Stmt
	nested := func(body []frontend.Stmt) []frontend.Stmt {
		outer := locals
		locals = maps.Clone(locals)
		result := walk(body)
		locals = outer
		return result
	}
	walk = func(body []frontend.Stmt) []frontend.Stmt {
		var result []frontend.Stmt
		for _, raw := range body {
			switch stmt := raw.(type) {
			case *frontend.LetStmt:
				name, _ := resolveTypeName(&stmt.Type, module, imports)
				if stmt.Type.Name == "" && stmt.Type.Elem == nil {
					name = collectionEnumConstructorTypeV8(
						collectionInlineCallV10(stmt.Value), types, module, imports,
					)
				}
				locals[stmt.Name] = name
			case *frontend.AssignStmt:
				index, indexed := stmt.Target.(*frontend.IndexExpr)
				if !indexed {
					break
				}
				base, named := index.Base.(*frontend.IdentExpr)
				if !named {
					break
				}
				root := types[locals[base.Name]]
				if root == nil || root.CollectionElement == nil || root.CollectionElement.EnumV7 == nil {
					break
				}
				if _, alreadyNamed := stmt.Value.(*frontend.IdentExpr); alreadyNamed {
					break
				}
				// Do not normalize takes or arbitrary control-flow expressions.
				if _, call := stmt.Value.(*frontend.CallExpr); !call {
					if _, field := stmt.Value.(*frontend.FieldAccessExpr); !field {
						break
					}
				}
				pos := stmt.Value.Pos()
				name := fmt.Sprintf("$collectionPutV10_%d_%d", pos.Line, pos.Col)
				result = append(result, &frontend.LetStmt{Name: name, At: pos,
					Type:  frontend.TypeRef{Name: root.ElemType, Kind: frontend.TypeRefNamed, At: pos},
					Value: stmt.Value})
				changed = true
				copy := *stmt
				copy.Value = &frontend.IdentExpr{Name: name, At: pos}
				raw = &copy
			case *frontend.IfStmt:
				copy := *stmt
				copy.Then, copy.Else = nested(stmt.Then), nested(stmt.Else)
				raw = &copy
			case *frontend.WhileStmt:
				copy := *stmt
				copy.Body = nested(stmt.Body)
				raw = &copy
			case *frontend.MatchStmt:
				copy := *stmt
				copy.Cases = append([]frontend.MatchCase(nil), stmt.Cases...)
				for i := range copy.Cases {
					copy.Cases[i].Body = nested(copy.Cases[i].Body)
				}
				raw = &copy
			}
			result = append(result, raw)
		}
		return result
	}
	body := walk(fn.Body)
	// Local collection repeats this pass after node-keyed ownership facts exist.
	// A no-op pass must keep those exact checked nodes.
	if changed {
		fn.Body = body
	}
}

func collectionInlineCallV10(expr frontend.Expr) *frontend.CallExpr {
	call, _ := expr.(*frontend.CallExpr)
	return call
}
