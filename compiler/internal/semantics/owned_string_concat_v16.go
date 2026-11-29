package semantics

// OwnedStringProvenFreshReturnV16 reports whether a String result of sig is a
// fresh owner that no non-consuming argument can still hold. A local function
// keeps its String return descriptor only when the checker proved every return
// an owned String birth: a copy, a checked concatenation, or an owned local. A
// borrowed or by-value String parameter is never that authority, so the
// result cannot alias the caller's arguments.
func OwnedStringProvenFreshReturnV16(sig FuncSig, leaf OwnedAllocationLeafV1) bool {
	return leaf.Path == "" && leaf.TypeName == "str" && sig.ReturnType == "str" &&
		sig.ReleaseContractLocal && !sig.Generic && !sig.Async &&
		semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow" &&
		sig.ReturnReleaseDescriptor != nil
}
