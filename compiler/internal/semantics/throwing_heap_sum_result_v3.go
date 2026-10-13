package semantics

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// This result has one possible heap owner. Its exact descriptor and one
// discriminator remain a whole-root claim; this does not admit partial roots,
// owned errors, owner inputs, or aggregate catch joins.
func ThrowingSingleHeapSumLeavesV3(
	name string, types map[string]*TypeInfo,
) ([]OwnedGuardedReleaseLeafV2, bool) {
	info := types[name]
	if info == nil || info.RuntimeOwned || info.SlotCount != 3 {
		return nil, false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	if !supported || len(leaves) != 1 || !ownedAllocationSliceType(leaves[0].TypeName) ||
		len(leaves[0].Guards) != 1 ||
		leaves[0].Guards[0].Path != "" {
		return nil, false
	}
	switch info.Kind {
	case TypeOptional:
		if info.ElemType != leaves[0].TypeName || leaves[0].Path != "value" ||
			leaves[0].Offset != 0 || leaves[0].Guards[0].Offset != 2 ||
			leaves[0].Guards[0].Kind != releasecontract.ReleaseGuardOptionalPresent {
			return nil, false
		}
	case TypeEnum:
		if leaves[0].Offset != 1 || leaves[0].Guards[0].Offset != 0 {
			return nil, false
		}
		owners := 0
		for _, variant := range info.EnumCases {
			if len(variant.PayloadTypes) == 0 {
				continue
			}
			if len(variant.PayloadTypes) != 1 || len(variant.PayloadSlots) != 1 ||
				variant.PayloadTypes[0] != leaves[0].TypeName || variant.PayloadSlots[0] != 2 ||
				leaves[0].Path != variant.Name+".0" ||
				leaves[0].Guards[0].Kind != releasecontract.ReleaseGuardEnumTagEq ||
				leaves[0].Guards[0].ExpectedOrdinal != variant.Ordinal {
				return nil, false
			}
			owners++
		}
		if owners != 1 {
			return nil, false
		}
	default:
		return nil, false
	}
	return leaves, true
}

// Signature support is checked before the aggregate quarantine is decided.
// It cannot grant authority to an unsupported producer at a call site.
func throwingSingleHeapSumSignatureV3(sig FuncSig, types map[string]*TypeInfo) bool {
	if !sig.ReleaseContractLocal || sig.Async || sig.Generic || sig.ThrowsType == "" ||
		semanticNormalizeOwnership(sig.ReturnOwnership) == "borrow" ||
		sig.ThrowReleaseDescriptor != nil ||
		!canonicalNestedThrowingResultDescriptorV2(sig.ReturnType, sig.ReturnReleaseDescriptor, types) ||
		len(sig.ParamReleaseDescriptors) != 0 && len(sig.ParamReleaseDescriptors) != len(sig.ParamTypes) {
		return false
	}
	errType := types[sig.ThrowsType]
	if errType == nil || errType.Kind != TypeEnum || errType.RuntimeOwned || errType.SlotCount != 1 {
		return false
	}
	for _, variant := range errType.EnumCases {
		if len(variant.PayloadTypes) != 0 {
			return false
		}
	}
	for index, name := range sig.ParamTypes {
		if semanticTypeNeedsReleaseLifecycleV1(name, types) ||
			index < len(sig.ParamOwnership) &&
				(semanticNormalizeOwnership(sig.ParamOwnership[index]) == "consume" ||
					semanticNormalizeOwnership(sig.ParamOwnership[index]) == "inout") {
			return false
		}
	}
	for _, ref := range sig.ParamReleaseDescriptors {
		if ref != nil {
			return false
		}
	}
	_, supported := ThrowingSingleHeapSumLeavesV3(sig.ReturnType, types)
	return supported
}

func ThrowingSingleHeapSumProducerV3(sig FuncSig, types map[string]*TypeInfo) bool {
	return sig.ReleaseLifecycleUnsupported == "" && throwingSingleHeapSumSignatureV3(sig, types)
}

func (s *releaseDataflowBoundaryV1) throwingSingleHeapSumTryV3(
	sig FuncSig, call *frontend.CallExpr,
) bool {
	return s.explicitDeferredReleaseV2 && ThrowingSingleHeapSumProducerV3(sig, s.types) &&
		s.expression(call)
}

func bindThrowingSingleHeapSumResultV3(
	target, typeName, valueType string, expr frontend.Expr,
	funcs map[string]FuncSig, types map[string]*TypeInfo, state *regionState,
) bool {
	if state == nil || !state.explicitMemoryRuntimeV2 || target == "" || typeName != valueType {
		return false
	}
	try, direct := expr.(*frontend.TryExpr)
	if !direct || try == nil {
		return false
	}
	call, direct := try.X.(*frontend.CallExpr)
	if !direct || call == nil {
		return false
	}
	sig, found := ownedAllocationSliceCallSig(call, funcs)
	if !found || sig.ReturnType != typeName || !ThrowingSingleHeapSumProducerV3(sig, types) {
		return false
	}
	clearOwnedAllocationSliceFieldsV1(target, state)
	state.ownedAllocationSlices[target] = true
	return true
}
