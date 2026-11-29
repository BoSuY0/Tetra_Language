package semantics

import (
	"fmt"
	"maps"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

const collectionCallPutPrefixV15 = "$collectionPutV15_"

// prepareInlineCollectionCallPutsV15 names the call result that a put stores
// into a local String or []u8 collection slot. `xs[k] = f()` becomes
// `let $t: E = f(); xs[k] = $t`, the checked named-put form. The value is
// evaluated before the slot in both forms, and the index is a literal or a
// local the value never names, so no evaluation order changes. This runs only
// on the explicit V2 successor; the previous default never sees the rewrite.
func prepareInlineCollectionCallPutsV15(
	fn *frontend.FuncDecl, types map[string]*TypeInfo, module string, imports map[string]string,
) {
	locals := map[string]*frontend.TypeRef{}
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
				locals[stmt.Name] = collectionCallPutElemRefV15(stmt, types, module, imports)
			case *frontend.AssignStmt:
				elem, call := collectionCallPutV15(stmt, locals)
				if elem == nil {
					break
				}
				pos := call.Pos()
				name := fmt.Sprintf("%s%d_%d", collectionCallPutPrefixV15, pos.Line, pos.Col)
				ref := *elem
				ref.At = pos
				result = append(result, &frontend.LetStmt{
					At: pos, Name: name, Type: ref, Value: call,
				})
				changed = true
				copy := *stmt
				copy.Value = &frontend.IdentExpr{At: pos, Name: name}
				raw = &copy
			case *frontend.IfStmt:
				copy := *stmt
				copy.Then, copy.Else = nested(stmt.Then), nested(stmt.Else)
				raw = &copy
			case *frontend.IfLetStmt:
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
	// The pass repeats after node-keyed facts exist; a no-op keeps every node.
	if changed {
		fn.Body = body
	}
	prepareCollectionSlotMovesV18(fn, types, module, imports)
}

// collectionCallPutElemRefV15 returns the element type of a local collection
// whose slot holds exactly one String or []u8 leaf, or nil.
func collectionCallPutElemRefV15(
	stmt *frontend.LetStmt, types map[string]*TypeInfo, module string, imports map[string]string,
) *frontend.TypeRef {
	var elem *frontend.TypeRef
	switch {
	case stmt.Type.Kind == frontend.TypeRefSlice && stmt.Type.Elem != nil:
		elem = stmt.Type.Elem
	case stmt.Type.Name == "" && stmt.Type.Elem == nil:
		call, ok := stmt.Value.(*frontend.CallExpr)
		if !ok || !collectionNewBuiltinV1(call.Name) || len(call.TypeArgs) != 1 {
			return nil
		}
		elem = &call.TypeArgs[0]
	default:
		return nil
	}
	ref := *elem
	name, err := resolveTypeName(&ref, module, imports)
	if err != nil || name != "str" && name != "[]u8" {
		return nil
	}
	root := types["[]"+name]
	if root == nil || root.CollectionElement == nil ||
		root.CollectionElement.EnumV7 != nil || root.CollectionElement.OptionalV4 != nil ||
		root.CollectionElement.NestedV7 != nil || len(root.CollectionElement.OwnedLeaves) != 1 {
		return nil
	}
	return elem
}

// collectionCallPutV15 matches `root[k] = call(...)` on a recorded local
// collection root with a literal index or a local index the call never names.
func collectionCallPutV15(
	stmt *frontend.AssignStmt, locals map[string]*frontend.TypeRef,
) (*frontend.TypeRef, *frontend.CallExpr) {
	if stmt == nil || stmt.CompoundValue != nil || stmt.Op != 0 {
		return nil, nil
	}
	index, indexed := stmt.Target.(*frontend.IndexExpr)
	call, isCall := stmt.Value.(*frontend.CallExpr)
	if !indexed || !isCall || call.At == stmt.At {
		return nil, nil
	}
	base, named := index.Base.(*frontend.IdentExpr)
	if !named || locals[base.Name] == nil {
		return nil, nil
	}
	switch key := index.Index.(type) {
	case *frontend.NumberExpr:
	case *frontend.IdentExpr:
		if exprNamesLocalV15(call, key.Name) {
			return nil, nil
		}
	default:
		return nil, nil
	}
	return locals[base.Name], call
}

// exprNamesLocalV15 reports whether expr mentions name anywhere.
func exprNamesLocalV15(expr frontend.Expr, name string) bool {
	found := false
	visitExprIdentsV15(expr, func(ident *frontend.IdentExpr) {
		if ident.Name == name {
			found = true
		}
	})
	return found
}

func visitExprIdentsV15(expr frontend.Expr, visit func(*frontend.IdentExpr)) {
	if ident, ok := expr.(*frontend.IdentExpr); ok {
		visit(ident)
		return
	}
	_ = visitClosureExprsV7(
		reflect.ValueOf(expr), func(child frontend.Expr) (frontend.Expr, error) {
			visitExprIdentsV15(child, visit)
			return child, nil
		})
}

// collectionElementCopyReceiverV15 resolves `xs[k].copy()` on a local
// collection whose slot holds exactly one String or []u8 leaf. The element is
// only read: the rewritten call is `core.string_copy(xs[k])` or
// `core.slice_copy_u8(xs[k])`, which borrow their argument, so the slot keeps
// its owner and the copy is a fresh birth. Every other method and receiver,
// including `.copy()` of a whole collection, keeps the ordinary refusal.
func collectionElementCopyReceiverV15(
	expr frontend.Expr, method string, locals map[string]LocalInfo, types map[string]*TypeInfo,
) (string, bool) {
	index, ok := expr.(*frontend.IndexExpr)
	if !ok || method != "copy" {
		return "", false
	}
	base, ok := index.Base.(*frontend.IdentExpr)
	if !ok {
		return "", false
	}
	local, ok := locals[base.Name]
	if !ok || local.TypeName != "[]str" && local.TypeName != "[][]u8" {
		return "", false
	}
	root := types[local.TypeName]
	if root == nil || root.CollectionElement == nil ||
		root.CollectionElement.EnumV7 != nil || root.CollectionElement.OptionalV4 != nil ||
		root.CollectionElement.NestedV7 != nil || len(root.CollectionElement.OwnedLeaves) != 1 {
		return "", false
	}
	return strings.TrimPrefix(local.TypeName, "[]"), true
}
