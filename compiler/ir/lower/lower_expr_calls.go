package lower

import (
	"strings"

	"tetra_language/compiler/frontend/syntax"
)

func plainMemoryCall(call *frontend.CallExpr, abi *linuxX64OwnerTokenLoweringABI) bool {
	if strings.HasPrefix(call.Name, "core.") || !abi.contract.RequiresMemDomain ||
		abi.contract.RequiresPrivacyContext || abi.contract.Throws ||
		len(abi.contract.RawPointerBounds) != 0 || len(abi.contract.OwnerTokens.Lanes) != 0 {
		return false
	}
	// Scalar and two-word view calls retain their existing scratch
	// protocol. Target the redundant staging of wide record arguments.
	for _, param := range abi.contract.ParamLayouts {
		if param.InputValueSlots > 2 {
			return true
		}
	}
	return false
}

func (l *lowerer) directMemoryArguments(call *frontend.CallExpr) bool {
	for _, arg := range call.Args {
		if !l.plainArgument(arg) {
			return false
		}
	}
	return true
}

func (l *lowerer) plainArgument(arg frontend.Expr) bool {
	switch value := arg.(type) {
	case *frontend.IdentExpr:
		local, ok := l.locals[value.Name]
		_, drop := l.scopeDrop(value.Name)
		return ok && !local.ActorField && local.FunctionValue == "" && !drop
	case *frontend.FieldAccessExpr:
		return l.plainArgument(value.Base)
	case *frontend.UnaryExpr:
		return l.plainArgument(value.X)
	case *frontend.BinaryExpr:
		return l.plainArgument(value.Left) && l.plainArgument(value.Right)
	case *frontend.NumberExpr, *frontend.FloatExpr, *frontend.BoolLitExpr,
		*frontend.CharExpr, *frontend.StringLitExpr:
		return true
	}
	return false
}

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
