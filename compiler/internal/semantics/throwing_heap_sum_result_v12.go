package semantics

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// ThrowingHeapSumFrameResultLeavesV12 accepts two exact whole-root layouts:
// a flat multi-owner enum and an optional value whose payload is one direct
// owner or a flat owner struct. The result stays guarded by its discriminator.
func ThrowingHeapSumFrameResultLeavesV12(
	name string, types map[string]*TypeInfo,
) ([]OwnedGuardedReleaseLeafV2, bool) {
	if leaves, supported := IndependentHeapSumResultLeavesV3(name, types); supported {
		return leaves, true
	}
	info := types[name]
	if info == nil || info.Kind != TypeOptional || info.RuntimeOwned {
		return nil, false
	}
	if (info.ElemType == "str" || ownedAllocationSliceType(info.ElemType)) &&
		info.SlotCount == 3 {
		leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
		if !supported || len(leaves) != 1 || leaves[0].Path != "value" ||
			leaves[0].TypeName != info.ElemType || leaves[0].Offset != 0 ||
			len(leaves[0].Guards) != 1 ||
			leaves[0].Guards[0].Kind != releasecontract.ReleaseGuardOptionalPresent ||
			leaves[0].Guards[0].Path != "" || leaves[0].Guards[0].Offset != 2 {
			return nil, false
		}
		return leaves, true
	}
	if info.SlotCount < 5 {
		return nil, false
	}
	element := types[info.ElemType]
	if element == nil || element.Kind != TypeStruct || element.RuntimeOwned ||
		len(element.Fields) < 2 || info.SlotCount != element.SlotCount+1 {
		return nil, false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	if !supported || len(leaves) != len(element.Fields) {
		return nil, false
	}
	expected := make(map[string]FieldInfo, len(element.Fields))
	for _, field := range element.Fields {
		if field.Offset < 0 || field.SlotCount != 2 ||
			!ownedAllocationSliceType(field.TypeName) && field.TypeName != "str" {
			return nil, false
		}
		path := joinResourcePath("value", field.Name)
		if _, duplicate := expected[path]; duplicate {
			return nil, false
		}
		expected[path] = field
	}
	for _, leaf := range leaves {
		field, found := expected[leaf.Path]
		if !found || leaf.TypeName != field.TypeName || leaf.Offset != field.Offset ||
			len(leaf.Guards) != 1 ||
			leaf.Guards[0].Kind != releasecontract.ReleaseGuardOptionalPresent ||
			leaf.Guards[0].Path != "" || leaf.Guards[0].Offset != info.SlotCount-1 {
			return nil, false
		}
		delete(expected, leaf.Path)
	}
	return leaves, len(expected) == 0
}

// This predicate runs before lifecycle quarantine is finalized. It proves
// only the signature and canonical result descriptor; call-site authority is
// granted separately after the completed signature has no refusal marker.
func throwingHeapSumFrameSignatureV12(sig FuncSig, types map[string]*TypeInfo) bool {
	if !sig.ReleaseContractLocal || sig.Async || sig.Generic ||
		sig.ThrowsType == "" || semanticNormalizeOwnership(sig.ReturnOwnership) == "borrow" ||
		sig.ThrowReleaseDescriptor != nil ||
		!canonicalNestedThrowingResultDescriptorV2(
			sig.ReturnType, sig.ReturnReleaseDescriptor, types,
		) || len(sig.ParamReleaseDescriptors) != 0 &&
		len(sig.ParamReleaseDescriptors) != len(sig.ParamTypes) {
		return false
	}
	errorType := types[sig.ThrowsType]
	if errorType == nil || errorType.Kind != TypeEnum || errorType.RuntimeOwned ||
		errorType.SlotCount != 1 {
		return false
	}
	for _, variant := range errorType.EnumCases {
		if len(variant.PayloadTypes) != 0 {
			return false
		}
	}
	for index, typeName := range sig.ParamTypes {
		ownership := semanticStringAt(sig.ParamOwnership, index)
		if semanticTypeNeedsReleaseLifecycleV1(typeName, types) ||
			ownership == "consume" || ownership == "inout" {
			return false
		}
	}
	for _, ref := range sig.ParamReleaseDescriptors {
		if ref != nil {
			return false
		}
	}
	leaves, supported := ThrowingHeapSumFrameResultLeavesV12(sig.ReturnType, types)
	return supported && len(leaves) >= 1
}

func ThrowingHeapSumFrameProducerV12(sig FuncSig, types map[string]*TypeInfo) bool {
	return sig.ReleaseLifecycleUnsupported == "" &&
		throwingHeapSumFrameSignatureV12(sig, types)
}

func (s *releaseDataflowBoundaryV1) throwingHeapSumFrameTryV12(
	sig FuncSig, call *frontend.CallExpr,
) bool {
	return s.explicitDeferredReleaseV2 &&
		ThrowingHeapSumFrameProducerV12(sig, s.types) && s.expression(call)
}

func bindThrowingHeapSumFrameResultV12(
	target, typeName, valueType string, expr frontend.Expr,
	funcs map[string]FuncSig, types map[string]*TypeInfo, state *regionState,
) bool {
	if state == nil || !state.explicitMemoryRuntimeV2 || target == "" ||
		typeName != valueType {
		return false
	}
	tried, direct := expr.(*frontend.TryExpr)
	if !direct || tried == nil {
		return false
	}
	call, direct := tried.X.(*frontend.CallExpr)
	if !direct || call == nil {
		return false
	}
	sig, found := ownedAllocationSliceCallSig(call, funcs)
	if !found || sig.ReturnType != typeName ||
		!ThrowingHeapSumFrameProducerV12(sig, types) {
		return false
	}
	clearOwnedAllocationSliceFieldsV1(target, state)
	state.ownedAllocationSlices[target] = true
	return true
}
