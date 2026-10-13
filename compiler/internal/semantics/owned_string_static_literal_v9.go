package semantics

import "tetra_language/compiler/internal/frontend"

// A checked String literal names read-only image storage. It has no heap
// allocation token to transfer into an aggregate or to release at frame exit.
func ownedStringStaticLiteralV9(
	name string, expr frontend.Expr, types map[string]*TypeInfo,
) bool {
	literal, direct := expr.(*frontend.StringLitExpr)
	return direct && literal != nil && ownedStringLeafV7(name, types)
}
