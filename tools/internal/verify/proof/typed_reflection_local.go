package proof

import (
	"go/ast"
	"go/types"
)

func (s *TypedProcessClassifier) safeLocalReflectionValue(
	info *types.Info, use *ast.Ident, object *types.Var, parents map[ast.Node]ast.Node,
) bool {
	var definition *ast.Ident
	for node := range parents {
		if id, ok := node.(*ast.Ident); ok && info.Defs[id] == object {
			definition = id
			break
		}
	}
	if definition == nil {
		return false
	}
	var literal *ast.FuncLit
	for node := ast.Node(definition); node != nil; node = parents[node] {
		if found, ok := node.(*ast.FuncLit); ok {
			literal = found
			break
		}
		if _, ok := node.(*ast.FuncDecl); ok {
			return false
		}
	}
	if literal == nil || literal.Type.Params == nil {
		return false
	}
	walker, _ := localReflectionWalker(info, literal, parents)
	if walker == nil {
		return false
	}
	for _, field := range literal.Type.Params.List {
		for _, id := range field.Names {
			parameter, ok := info.Defs[id].(*types.Var)
			if ok && isReflectValue(parameter.Type()) &&
				s.safeLocalReflectionParameter(info, parameter, parents) &&
				localReflectDerived(info, use, parameter, walker, literal, parents,
					map[types.Object]bool{}) {
				return true
			}
		}
	}
	return false
}

// A local recursive visitor may consume only values derived from its initial,
// statically typed roots. Escapes, callbacks and mutations remain unknown.
func (s *TypedProcessClassifier) safeLocalReflectionParameter(
	info *types.Info, parameter *types.Var, parents map[ast.Node]ast.Node,
) bool {
	var definition *ast.Ident
	for node := range parents {
		if id, ok := node.(*ast.Ident); ok && info.Defs[id] == parameter {
			definition = id
			break
		}
	}
	if definition == nil {
		return false
	}
	var literal *ast.FuncLit
	for node := ast.Node(definition); node != nil; node = parents[node] {
		if found, ok := node.(*ast.FuncLit); ok {
			literal = found
			break
		}
		if _, ok := node.(*ast.FuncDecl); ok {
			return false
		}
	}
	if literal == nil || literal.Type.Params == nil {
		return false
	}
	index, count := -1, 0
	for _, field := range literal.Type.Params.List {
		for _, id := range field.Names {
			if info.Defs[id] == parameter {
				index = count
			}
			count++
		}
	}
	if index < 0 || count != 1 {
		return false
	}
	walker, binder := localReflectionWalker(info, literal, parents)
	if walker == nil || !localReflectUses(info, parameter, walker, literal, parents) {
		return false
	}
	seeded := false
	for node := range parents {
		id, ok := node.(*ast.Ident)
		if !ok || info.Uses[id] != walker {
			continue
		}
		if parents[id] == binder {
			continue
		}
		call, ok := parents[id].(*ast.CallExpr)
		if !ok || call.Fun != id || call.Ellipsis.IsValid() || index >= len(call.Args) {
			return false
		}
		arg := call.Args[index]
		if localReflectDerived(info, arg, parameter, walker, literal, parents,
			map[types.Object]bool{}) {
			continue
		}
		if !s.localReflectionRoot(info, arg) {
			return false
		}
		seeded = true
	}
	return seeded
}

func (s *TypedProcessClassifier) localReflectionRoot(info *types.Info, expr ast.Expr) bool {
	if paren, ok := expr.(*ast.ParenExpr); ok {
		return s.localReflectionRoot(info, paren.X)
	}
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	fn, ok := info.Uses[selector.Sel].(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "reflect" {
		return false
	}
	if fn.Name() == "ValueOf" || fn.Name() == "TypeOf" {
		if len(call.Args) != 1 {
			return false
		}
		reads, known := s.reflectionType(info.TypeOf(call.Args[0]))
		return known && !reads
	}
	return reflectionReadMethod(fn.Name()) && s.localReflectionRoot(info, selector.X)
}

func localReflectionWalker(
	info *types.Info, literal *ast.FuncLit, parents map[ast.Node]ast.Node,
) (*types.Var, *ast.AssignStmt) {
	switch parent := parents[literal].(type) {
	case *ast.AssignStmt:
		if len(parent.Lhs) != 1 || len(parent.Rhs) != 1 || parent.Rhs[0] != literal {
			return nil, nil
		}
		id, ok := parent.Lhs[0].(*ast.Ident)
		if !ok {
			return nil, nil
		}
		walker, _ := info.Defs[id].(*types.Var)
		if walker == nil {
			walker, _ = info.Uses[id].(*types.Var)
		}
		return walker, parent
	}
	return nil, nil
}

func localReflectDerived(
	info *types.Info, expr ast.Expr, parameter, walker *types.Var, literal *ast.FuncLit,
	parents map[ast.Node]ast.Node, seen map[types.Object]bool,
) bool {
	switch expr := expr.(type) {
	case *ast.ParenExpr:
		return localReflectDerived(info, expr.X, parameter, walker, literal, parents, seen)
	case *ast.CallExpr:
		selector, ok := expr.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		fn, ok := info.Uses[selector.Sel].(*types.Func)
		if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "reflect" ||
			!reflectionReadMethod(fn.Name()) || !isReflectValue(info.TypeOf(expr)) {
			return false
		}
		return localReflectDerived(info, selector.X, parameter, walker, literal, parents, seen)
	case *ast.Ident:
		object, ok := info.Uses[expr].(*types.Var)
		if !ok || seen[object] {
			return false
		}
		if object == parameter {
			return true
		}
		seen[object] = true
		if !localReflectUses(info, object, walker, literal, parents) {
			return false
		}
		for node := range parents {
			id, ok := node.(*ast.Ident)
			if !ok || info.Defs[id] != object {
				continue
			}
			assign, ok := parents[id].(*ast.AssignStmt)
			return ok && len(assign.Lhs) == 1 && len(assign.Rhs) == 1 &&
				localReflectDerived(info, assign.Rhs[0], parameter, walker, literal, parents, seen)
		}
	}
	return false
}

func localReflectUses(
	info *types.Info, object, walker *types.Var, literal *ast.FuncLit,
	parents map[ast.Node]ast.Node,
) bool {
	for node := range parents {
		id, ok := node.(*ast.Ident)
		if !ok || info.Uses[id] != object {
			continue
		}
		inside := false
		for ancestor := ast.Node(id); ancestor != nil; ancestor = parents[ancestor] {
			if ancestor == literal {
				inside = true
				break
			}
			if nested, ok := ancestor.(*ast.FuncLit); ok && nested != literal {
				return false
			}
		}
		if !inside {
			return false
		}
		switch parent := parents[id].(type) {
		case *ast.SelectorExpr:
			fn, ok := info.Uses[parent.Sel].(*types.Func)
			call, called := parents[parent].(*ast.CallExpr)
			if parent.X != id || !ok || fn.Pkg() == nil || fn.Pkg().Path() != "reflect" ||
				!reflectionReadMethod(fn.Name()) || !called || call.Fun != parent {
				return false
			}
			if fn.Name() == "Interface" {
				if _, ok := parents[call].(*ast.TypeAssertExpr); !ok {
					return false
				}
			}
		case *ast.CallExpr:
			name, ok := parent.Fun.(*ast.Ident)
			if !ok || info.Uses[name] != walker {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func isReflectValue(t types.Type) bool {
	if t == nil {
		return false
	}
	named, ok := types.Unalias(t).(*types.Named)
	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "reflect" &&
		named.Obj().Name() == "Value"
}
