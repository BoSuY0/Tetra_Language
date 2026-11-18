package proof

import (
	"go/ast"
	"go/token"
	"go/types"
)

type reviewedReflectionWalker struct {
	digest       string
	roots        []string
	reflected    bool
	callback     bool
	helper       string
	helperDigest string
}

const nativeReflectionGroup = "tetra_language/compiler.cloneLoopCurrentOwnerNativeValueV1"

// Only these source nodes are reviewed. Other statements in the two callers stay scanned.
var nativeSourceDigests = struct {
	clone, call, assign, compare, keys string
}{
	clone:   "480289fb9c9749edf8e57cd2fbf645ccbe7cb4b7ebd6c16c94b7a22ece01f09f",
	call:    "38671169c6d196802faa736036a38aa14e24babe2b7639d4e8a3cb7c2c43e0cf",
	assign:  "5efb899a0983236fab0e4a8ca5bc8c61b78c2eabce7ff3048e9128347cdd262a",
	compare: "2df71a8da5b3c8e6a896d2d0f1c7a929cf1f8a62e13462a2da06e3408e012a2f",
	keys:    "c2ac6709c5f222d53f3156313a4bbdf347bdaa783f9dd21d7dae13d2ee0527a5",
}

// The root describes the value, before reflect.ValueOf, at each entry call.
var reviewedReflectionWalkers = map[string]reviewedReflectionWalker{
	"tetra_language/compiler/internal/semantics.cloneClosureWorldV7": {
		digest:       "01e969715ef6f641d703efba212bc66afbb1addb854444daee2464637ca960fb",
		roots:        []string{"*tetra_language/compiler/internal/module.World"},
		helper:       "cloneClosureASTValueV7",
		helperDigest: "b6734bdfbef3eec2e575d71ea763cf93b0d59c2257b22b98b92004768a05fdf1",
	},
	"tetra_language/compiler/internal/lower.visitErasedCallExpressionsV10": {
		digest: "f7aa25b5ea8ecf0e03b33565aeedf0a4f4af94c4d638ec7b01099384f5243e96",
		roots: []string{"tetra_language/compiler/internal/frontend.Expr",
			"[]tetra_language/compiler/internal/frontend.Stmt"},
		reflected: true, callback: true,
	},
	"tetra_language/compiler/internal/semantics.cloneStringArrayNodesV10": {
		digest:   "48fa12fb16d474e7c2b0fb3fdcf4e197f18dbf1d5ede66906c6d70404746f823",
		roots:    []string{"*tetra_language/compiler/internal/frontend.FileAST"},
		callback: true,
	},
	"tetra_language/compiler.countASTStringLiteral": {
		digest: "534c1eb01b799163a79e49a858bf9ede967ad1f597e72bd3a09055f6f3b87ce6",
		roots:  []string{"*tetra_language/compiler/internal/frontend.FileAST"},
	},
	"tetra_language/compiler.countASTNumberLiteral": {
		digest: "82d6a2b6571a083ffef9c4ad067561fea7152c7000c5e7bc6134315ce86cb913",
		roots:  []string{"[]tetra_language/compiler/internal/frontend.Stmt"},
	},
}

func reviewedReflectionKey(pkg *typedPackage, fn *ast.FuncDecl) string {
	return plainImport(pkg.meta.ImportPath) + "." + fn.Name.Name
}

func (s *TypedProcessClassifier) reviewedReflectionCall(
	caller *typedPackage, node ast.Node, parents map[ast.Node]ast.Node, id *ast.Ident,
	callee *typedPackage, fn *ast.FuncDecl, parentGroup string,
) string {
	key := reviewedReflectionKey(callee, fn)
	review, ok := reviewedReflectionWalkers[key]
	if !ok && parentGroup != "" {
		parent := reviewedReflectionWalkers[parentGroup]
		if plainImport(callee.meta.ImportPath)+"."+parent.helper == key &&
			parent.helper != "" && sourceNodeDigest(callee, fn) == parent.helperDigest {
			return parentGroup
		}
		return ""
	}
	if !ok || sourceNodeDigest(callee, fn) != review.digest {
		return ""
	}
	if review.helper != "" {
		helper := callee.functions[review.helper]
		if helper == nil || sourceNodeDigest(callee, helper) != review.helperDigest {
			return ""
		}
	}
	if parentGroup == key {
		return key
	}
	call := reviewedDirectCall(id, parents)
	if call == nil || len(call.Args) == 0 || call.Ellipsis.IsValid() {
		return ""
	}
	root := call.Args[0]
	if review.reflected {
		reflected, ok := root.(*ast.CallExpr)
		if !ok || len(reflected.Args) != 1 {
			return ""
		}
		selector, ok := reflected.Fun.(*ast.SelectorExpr)
		if !ok {
			return ""
		}
		object, ok := caller.info.Uses[selector.Sel].(*types.Func)
		if !ok || object.Pkg() == nil || object.Pkg().Path() != "reflect" ||
			object.Name() != "ValueOf" {
			return ""
		}
		root = reflected.Args[0]
	}
	typ := caller.info.TypeOf(root)
	if typ == nil {
		return ""
	}
	name := types.TypeString(typ, func(pkg *types.Package) string { return pkg.Path() })
	matched := false
	for _, allowed := range review.roots {
		matched = matched || name == allowed
	}
	reads, known := s.reflectionType(typ)
	if !matched || !known || reads || review.callback &&
		(len(call.Args) != 2 || !reviewedWalkerCallback(caller.info, node, parents, call.Args[1])) {
		return ""
	}
	return key
}

func reviewedDirectCall(id *ast.Ident, parents map[ast.Node]ast.Node) *ast.CallExpr {
	var expr ast.Node = id
	if selector, ok := parents[expr].(*ast.SelectorExpr); ok && selector.Sel == id {
		expr = selector
	}
	call, _ := parents[expr].(*ast.CallExpr)
	if call == nil || call.Fun != expr {
		return nil
	}
	return call
}

// A local literal is scanned with its caller. Other callback flows stay unknown.
func reviewedWalkerCallback(
	info *types.Info, node ast.Node, parents map[ast.Node]ast.Node, expr ast.Expr,
) bool {
	if _, ok := expr.(*ast.FuncLit); ok {
		return true
	}
	id, ok := expr.(*ast.Ident)
	if !ok {
		return false
	}
	if _, ok := info.Uses[id].(*types.Func); ok {
		return true
	}
	variable, ok := info.Uses[id].(*types.Var)
	if !ok || variable.Parent() == nil || variable.Pkg() != nil &&
		variable.Parent() == variable.Pkg().Scope() {
		return false
	}
	defined, assignments, safe := false, 0, true
	ast.Inspect(node, func(n ast.Node) bool {
		use, ok := n.(*ast.Ident)
		if !ok {
			return safe
		}
		if info.Defs[use] == variable {
			decl, ok := parents[use].(*ast.ValueSpec)
			if !ok || len(decl.Names) != 1 || len(decl.Values) != 0 {
				safe = false
			} else {
				defined = true
			}
		}
		if info.Uses[use] != variable {
			return safe
		}
		switch parent := parents[use].(type) {
		case *ast.AssignStmt:
			if parent.Tok != token.ASSIGN || len(parent.Lhs) != 1 || parent.Lhs[0] != use ||
				len(parent.Rhs) != 1 {
				safe = false
			} else if _, ok := parent.Rhs[0].(*ast.FuncLit); !ok {
				safe = false
			} else {
				assignments++
			}
		case *ast.CallExpr:
			if parent.Fun != use {
				called, ok := parent.Fun.(*ast.Ident)
				fn, fnOK := info.Uses[called].(*types.Func)
				if !ok || !fnOK || fn.Pkg() == nil || fn.Pkg().Path() !=
					"tetra_language/compiler/internal/lower" ||
					fn.Name() != "visitErasedCallExpressionsV10" {
					safe = false
				}
			}
		default:
			safe = false
		}
		return safe
	})
	return safe && defined && assignments == 1
}
