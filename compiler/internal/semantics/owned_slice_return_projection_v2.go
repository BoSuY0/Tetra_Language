package semantics

// Return classification uses the same all-return authority proof as
// checkedOwnedConsumeReturnContractV2. It also applies to already-admitted
// named owners on the default lane; it does not admit temporary arguments.
func checkedOwnedSliceReturnProjectionV2(sig FuncSig, state *regionState) FuncSig {
	sig = checkedOwnedConsumeReturnContractV2(sig, state)
	if state == nil || state.explicitMemoryRuntimeV2 || sig.ReturnOwnership == "borrow" ||
		!ownedAllocationSliceType(sig.ReturnType) || !state.ownedSliceReturnSet ||
		!state.ownedSliceReturn {
		return sig
	}
	for _, index := range state.returnRegionSummary {
		if semanticStringAt(sig.ParamOwnership, index) == "consume" {
			sig.ReturnOwnership = "owned"
			return sig
		}
	}
	return sig
}
