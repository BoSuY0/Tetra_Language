package semantics

import "tetra_language/compiler/internal/frontend"

// consumeStringTemporaryV15 admits a String temporary moved into a consume
// parameter when the argument itself creates a new owner: a String copy or a
// direct call whose checked result is an owned String. The temporary then
// has the same storage, release and move as a named String local.
func consumeStringTemporaryV15(
	arg frontend.Expr, funcs map[string]FuncSig, module string,
	imports map[string]string, state *regionState,
) bool {
	call, direct := arg.(*frontend.CallExpr)
	return direct && state != nil && state.explicitMemoryRuntimeV2 &&
		!releaseQuarantineExprContainsControlFlow(call) &&
		canonicalOwnedStringRvalueV1(call, funcs, module, imports, state)
}

// ownedStringConsumeTemporaryV15 reports whether expr is a call argument the
// v2 lane already materializes as a consume temporary. Its owner is that
// temporary, so the expression is not an unbound owned String rvalue.
func ownedStringConsumeTemporaryV15(expr frontend.Expr, state *regionState) bool {
	if state == nil || !state.explicitMemoryRuntimeV2 {
		return false
	}
	_, ok := state.consumeArgTemporariesV2[expr]
	return ok
}
