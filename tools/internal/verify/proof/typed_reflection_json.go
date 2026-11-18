package proof

import (
	"go/ast"
	"go/token"
	"go/types"
)

// Only an unescaped, zero-initialized local interface can use this rule.
func decodedJSONLocal(
	info *types.Info, node ast.Node, parents map[ast.Node]ast.Node, expr ast.Expr,
) bool {
	id, ok := expr.(*ast.Ident)
	if !ok {
		return false
	}
	variable, ok := info.Uses[id].(*types.Var)
	if !ok || variable.Pkg() != nil && variable.Parent() == variable.Pkg().Scope() {
		return false
	}
	iface, ok := types.Unalias(variable.Type()).Underlying().(*types.Interface)
	if !ok || iface.Complete().NumMethods() != 0 {
		return false
	}
	declared, decoded, safe := false, false, true
	ast.Inspect(node, func(n ast.Node) bool {
		use, ok := n.(*ast.Ident)
		if !ok {
			return safe
		}
		if info.Defs[use] == variable {
			decl, ok := parents[use].(*ast.ValueSpec)
			declared = ok && len(decl.Names) == 1 && len(decl.Values) == 0
			if !declared {
				safe = false
			}
		}
		if info.Uses[use] != variable {
			return safe
		}
		switch parent := parents[use].(type) {
		case *ast.UnaryExpr:
			call, ok := parents[parent].(*ast.CallExpr)
			if parent.Op != token.AND || !ok || len(call.Args) != 2 || call.Args[1] != parent ||
				!isPackageCall(info, call, "encoding/json", "Unmarshal") {
				safe = false
			} else {
				decoded = true
			}
		case *ast.CallExpr:
			if !isPackageCall(info, parent, "reflect", "DeepEqual") {
				safe = false
			}
		default:
			safe = false
		}
		return safe
	})
	return declared && decoded && safe
}

func isPackageCall(info *types.Info, call *ast.CallExpr, path, name string) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	fn, ok := info.Uses[selector.Sel].(*types.Func)
	return ok && fn.Pkg() != nil && fn.Pkg().Path() == path && fn.Name() == name
}
