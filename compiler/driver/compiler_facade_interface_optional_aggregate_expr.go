package driver

import (
	"fmt"
	"tetra_language/compiler/frontend/syntax"
)

func interfaceOptionalAggregateExpr(
	expr frontend.Expr,
	aliases map[string]string,
	params map[string]bool,
) (string, bool) {
	if !interfaceDirectAggregateExpr(expr) {
		return "", false
	}
	formatted, ok := interfaceAggregateStubExprWithAliases(expr, aliases)
	if !ok {
		return "", false
	}
	if !interfaceExprRefsAnyParam(expr, params) &&
		!interfaceExprRefsAnyAlias(expr, aliases) {
		return "", false
	}
	return formatted, true
}

func interfaceOptionalReturnFromStmts(
	stmts []frontend.Stmt,
	aliases map[string]string,
) (string, bool) {
	for _, stmt := range stmts {
		ret, ok := stmt.(*frontend.ReturnStmt)
		if !ok {
			continue
		}
		id, ok := ret.Value.(*frontend.IdentExpr)
		if !ok {
			continue
		}
		if paramName := aliases[id.Name]; paramName != "" {
			return paramName, true
		}
	}
	return "", false
}

func interfaceFunctionBody(fn *frontend.FuncDecl) string {
	if body, ok := interfaceFunctionMatchReturnBody(fn); ok {
		return body
	}
	if body, ok := interfaceReturnedClosureCaptureBody(fn); ok {
		return body
	}
	if expr, ok := interfaceThrowExpr(fn); ok {
		return "    throw " + expr
	}
	if body, ok := interfaceBorrowedReturnBody(fn); ok {
		return body
	}
	return "    return " + interfaceReturnExpr(fn)
}

func interfaceBorrowedReturnBody(fn *frontend.FuncDecl) (string, bool) {
	source, ok := interfaceBorrowedReturnExpr(fn)
	if !ok {
		return "", false
	}
	return fmt.Sprintf(
		("    // tetra-interface-lifetime: return=borrow source=%s " +
			"provenance=param lifetime=call\n    return %s"),
		source,
		source,
	), true
}
