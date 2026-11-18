package semantics

import "strings"

// loopCarriedInoutIdentityTransferV12 proves that an aggregate inout call
// preserves the exact owner in every release leaf. It grants no replacement
// authority: a new source, a missing leaf, a second leaf, or another release
// parameter keeps the aggregate-transfer quarantine.
func loopCarriedInoutIdentityTransferV12(
	sig FuncSig,
	destination int,
	types map[string]*TypeInfo,
) bool {
	if destination < 0 || destination >= len(sig.ParamTypes) ||
		semanticStringAt(sig.ParamOwnership, destination) != "inout" ||
		!sig.ReleaseContractLocal || sig.ReleaseLifecycleUnsupported != "" ||
		sig.Async || sig.Generic || sig.ThrowsType != "" ||
		sig.TouchesMutableGlobals || len(sig.InoutSliceOwnerSummary) != 1 ||
		semanticTypeNeedsReleaseLifecycleV1(sig.ReturnType, types) {
		return false
	}
	typeName := sig.ParamTypes[destination]
	info := types[typeName]
	leaves, supported := OwnedReleaseLeavesV2(typeName, types)
	if info == nil || info.Kind != TypeStruct || !supported || len(leaves) != 1 ||
		leaves[0].Path == "" || strings.Contains(leaves[0].Path, ".") ||
		!ownedAllocationSliceType(leaves[0].TypeName) {
		return false
	}
	summary, found := sig.InoutSliceOwnerSummary[destination]
	if !found || len(summary) != 1 {
		return false
	}
	sources := summary[leaves[0].Path]
	if len(sources) != 1 || sources[0].ParamIndex != destination ||
		sources[0].ParamPath != leaves[0].Path {
		return false
	}
	for index, paramType := range sig.ParamTypes {
		if index == destination || !semanticTypeNeedsReleaseLifecycleV1(paramType, types) {
			continue
		}
		ownership := semanticStringAt(sig.ParamOwnership, index)
		if ownership == "consume" || ownership == "inout" {
			return false
		}
	}
	return true
}
