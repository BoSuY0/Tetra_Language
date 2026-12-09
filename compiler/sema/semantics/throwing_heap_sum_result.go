package semantics

import (
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/releasecontract"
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
