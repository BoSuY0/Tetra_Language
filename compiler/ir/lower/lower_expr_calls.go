package lower

import (
	"tetra_language/compiler/frontend/syntax"
)

func expressionMayBranch(expr frontend.Expr) bool {
	switch value := expr.(type) {
	case *frontend.BinaryExpr:
		return value.Op == frontend.TokenAmpAmp || value.Op == frontend.TokenPipePipe ||
			expressionMayBranch(value.Left) || expressionMayBranch(value.Right)
	case *frontend.UnaryExpr:
		return expressionMayBranch(value.X)
	case *frontend.TryExpr:
		return true
	case *frontend.AwaitExpr:
		return expressionMayBranch(value.X)
	case *frontend.CallExpr:
		for _, arg := range value.Args {
			if expressionMayBranch(arg) {
				return true
			}
		}
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if expressionMayBranch(field.Value) {
				return true
			}
		}
	case *frontend.FieldAccessExpr:
		return expressionMayBranch(value.Base)
	case *frontend.IndexExpr:
		return expressionMayBranch(value.Base) || expressionMayBranch(value.Index)
	case *frontend.MatchExpr, *frontend.CatchExpr:
		return true
	}
	return false
}
