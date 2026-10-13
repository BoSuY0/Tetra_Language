package semantics

import (
	"strconv"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// IndependentHeapSumResultLeavesV3 describes only flat heap sums with at
// least two owners in every nonempty variant. It is a layout predicate, not
// ownership authority. A direct owned producer and exact descriptor ancestry
// must separately establish each conditional claim.
func IndependentHeapSumResultLeavesV3(
	name string, types map[string]*TypeInfo,
) ([]OwnedGuardedReleaseLeafV2, bool) {
	info := types[name]
	if info == nil || info.Kind != TypeEnum || info.RuntimeOwned || info.SlotCount < 5 {
		return nil, false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	if !supported || len(leaves) < 2 {
		return nil, false
	}
	expected := map[string]OwnedGuardedReleaseLeafV2{}
	for _, variant := range info.EnumCases {
		if len(variant.PayloadTypes) == 0 {
			continue
		}
		if len(variant.PayloadTypes) < 2 || len(variant.PayloadSlots) != len(variant.PayloadTypes) {
			return nil, false
		}
		offset := 1
		for index, payload := range variant.PayloadTypes {
			if !ownedAllocationSliceType(payload) || variant.PayloadSlots[index] != 2 {
				return nil, false
			}
			path := variant.Name + "." + strconv.Itoa(index)
			if _, duplicate := expected[path]; duplicate {
				return nil, false
			}
			expected[path] = OwnedGuardedReleaseLeafV2{
				OwnedAllocationLeafV1: OwnedAllocationLeafV1{Path: path, TypeName: payload, Offset: offset},
				Guards: []OwnedReleaseGuardV2{{Kind: releasecontract.ReleaseGuardEnumTagEq,
					Path: "", Offset: 0, ExpectedOrdinal: variant.Ordinal}},
			}
			offset += 2
		}
		if offset > info.SlotCount {
			return nil, false
		}
	}
	if len(expected) != len(leaves) {
		return nil, false
	}
	for _, leaf := range leaves {
		want, found := expected[leaf.Path]
		if !found || leaf.TypeName != want.TypeName || leaf.Offset != want.Offset ||
			len(leaf.Guards) != 1 || leaf.Guards[0] != want.Guards[0] {
			return nil, false
		}
		delete(expected, leaf.Path)
	}
	return leaves, len(expected) == 0
}

// Only a nonthrowing local producer with no owned input can establish this
// result birth. Consumed roots keep their predecessor whole-root guard.
func IndependentHeapSumProducerV3(sig FuncSig, types map[string]*TypeInfo) bool {
	if !sig.ReleaseContractLocal || sig.Async || sig.Generic || sig.ThrowsType != "" ||
		sig.ReleaseLifecycleUnsupported != "" || sig.ReturnOwnership == "borrow" ||
		sig.ReturnReleaseDescriptor == nil ||
		sig.ReturnReleaseDescriptor.Kind != releasecontract.DescriptorRefConcrete ||
		sig.ReturnReleaseDescriptor.DescriptorID == "" ||
		len(sig.ParamReleaseDescriptors) != 0 && len(sig.ParamTypes) != len(sig.ParamReleaseDescriptors) {
		return false
	}
	for _, typeName := range sig.ParamTypes {
		if semanticTypeNeedsReleaseLifecycleV1(typeName, types) {
			return false
		}
	}
	for _, ref := range sig.ParamReleaseDescriptors {
		if ref != nil {
			return false
		}
	}
	_, supported := IndependentHeapSumResultLeavesV3(sig.ReturnType, types)
	return supported
}

func bindIndependentHeapSumResultV3(
	target, typeName, valueType string, expr frontend.Expr,
	funcs map[string]FuncSig, types map[string]*TypeInfo, state *regionState,
) bool {
	if state == nil || !state.explicitMemoryRuntimeV2 || target == "" || typeName != valueType {
		return false
	}
	call, direct := expr.(*frontend.CallExpr)
	if !direct {
		return false
	}
	sig, found := ownedAllocationSliceCallSig(call, funcs)
	if !found || sig.ReturnType != typeName || !IndependentHeapSumProducerV3(sig, types) {
		return false
	}
	leaves, _ := IndependentHeapSumResultLeavesV3(typeName, types)
	clearOwnedAllocationSliceFieldsV1(target, state)
	delete(state.ownedAllocationSlices, target)
	for _, leaf := range leaves {
		state.ownedAllocationSlices[joinResourcePath(target, leaf.Path)] = true
	}
	return true
}
