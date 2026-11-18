package semantics

import "tetra_language/compiler/internal/frontend"

// ownedStringMatchLetResultV17 names the function results a String match let
// may live under. A result with no owned allocation keeps the V16 admission.
// A plain owned String result is admitted too: the let's owner authority
// (ownedStringMatchLetAuthorityV17) makes a later `return s` prove an owned
// result, so the result gets its release descriptor and the caller releases
// it. Before that authority the result had no descriptor, nothing released
// it, and the binary died at teardown with MEMRT2011. A borrowed, throwing,
// async or generic String result and every aggregate result (a struct,
// optional or enum holding the String) keep the refusal: lower has no return
// token for a match-born leaf inside an aggregate.
func ownedStringMatchLetResultV17(sig FuncSig, types map[string]*TypeInfo) bool {
	if !semanticTypeNeedsReleaseLifecycleV1(sig.ReturnType, types) {
		return true
	}
	return sig.ReturnType == "str" &&
		semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow" &&
		sig.ThrowsType == "" && !sig.Async && !sig.Generic
}

// ownedStringMatchLetAuthorityV17 gives a String bound from an admitted match
// birth the owner authority each arm's fresh copy carries, as a let from one
// `.copy()` has it.
func ownedStringMatchLetAuthorityV17(
	typeName string, expr frontend.Expr, state *regionState,
) bool {
	return typeName == "str" && ownedStringMatchBirthSyntaxV16(expr, state)
}
