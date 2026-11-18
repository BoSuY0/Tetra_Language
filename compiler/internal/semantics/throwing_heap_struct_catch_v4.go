package semantics

import "tetra_language/compiler/internal/frontend"

// Keep this catch proof finite: an unguarded struct has one primitive heap
// leaf, and both the success result and every catch fill create a fresh owner.
// Borrowed inputs, owned errors, nested sums and partial literals remain outside
// this transport proof. The exact descriptor is derived from the checked type.
func ThrowingHeapStructCatchV4(
	expr *frontend.CatchExpr, funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string,
) (FuncSig, OwnedAllocationLeafV1, bool) {
	var absent FuncSig
	var noLeaf OwnedAllocationLeafV1
	if expr == nil || expr.ResultLocal == "" || len(expr.Cases) == 0 ||
		!CatchExpressionIsClosedV1(expr, types, module, imports) {
		return absent, noLeaf, false
	}
	call, direct := expr.Call.(*frontend.CallExpr)
	if !direct || call == nil || !OwnedSliceBranchArmArgsPlainV2(call) {
		return absent, noLeaf, false
	}
	name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	sig, found := funcs[name]
	if err != nil || !found || sig.ReturnType != expr.ResultType || sig.ThrowsType != expr.ErrorType ||
		!heapCatchProducerSignatureV4(sig, types, true) ||
		!canonicalNestedThrowingResultDescriptorV2(sig.ReturnType, sig.ReturnReleaseDescriptor, types) {
		return absent, noLeaf, false
	}
	info := types[sig.ReturnType]
	leaves, supported := OwnedReleaseLeavesV2(sig.ReturnType, types)
	if info == nil || info.Kind != TypeStruct || !supported || len(leaves) != 1 ||
		!ownedAllocationSliceType(leaves[0].TypeName) || leaves[0].Path == "" {
		return absent, noLeaf, false
	}
	leaf := leaves[0]
	// A direct field has no intermediate aggregate storage or guard.
	field, found := info.FieldMap[leaf.Path]
	if !found || field.TypeName != leaf.TypeName || field.Offset != leaf.Offset {
		return absent, noLeaf, false
	}
	for _, arm := range expr.Cases {
		literal, direct := arm.Value.(*frontend.StructLitExpr)
		if arm.Guard != nil || !direct || literal == nil ||
			literal.Type.Name != sig.ReturnType || len(literal.Fields) != len(info.Fields) {
			return absent, noLeaf, false
		}
		seen := map[string]bool{}
		for _, init := range literal.Fields {
			if seen[init.Name] {
				return absent, noLeaf, false
			}
			seen[init.Name] = true
			declared, found := info.FieldMap[init.Name]
			if !found {
				return absent, noLeaf, false
			}
			if init.Name != leaf.Path {
				if semanticTypeNeedsReleaseLifecycleV1(declared.TypeName, types) ||
					!OwnedSliceBranchPlainReadV2(init.Value) {
					return absent, noLeaf, false
				}
				continue
			}
			fill, direct := init.Value.(*frontend.CallExpr)
			if !direct || fill == nil || !OwnedSliceBranchArmArgsPlainV2(fill) {
				return absent, noLeaf, false
			}
			if born, builtin := canonicalOwnedAllocationSliceBuiltinReturnType(fill.Name); builtin {
				if born != leaf.TypeName {
					return absent, noLeaf, false
				}
				continue
			}
			fillName, err := resolveCheckedCallName(fill.Name, funcs, module, imports, fill.At)
			producer, found := funcs[fillName]
			if err != nil || !found || producer.ReturnType != leaf.TypeName ||
				!heapCatchProducerSignatureV4(producer, types, false) ||
				producer.ReturnReleaseDescriptor == nil {
				return absent, noLeaf, false
			}
		}
	}
	return sig, leaf, true
}

func heapCatchProducerSignatureV4(sig FuncSig, types map[string]*TypeInfo, throwing bool) bool {
	if sig.Async || sig.Generic || !sig.ReleaseContractLocal ||
		sig.ReleaseLifecycleUnsupported != "" || (sig.ThrowsType != "") != throwing ||
		semanticNormalizeOwnership(sig.ReturnOwnership) == "borrow" ||
		sig.ThrowReleaseDescriptor != nil ||
		len(sig.ParamReleaseDescriptors) != 0 && len(sig.ParamReleaseDescriptors) != len(sig.ParamTypes) {
		return false
	}
	if throwing {
		info := types[sig.ThrowsType]
		if info == nil || info.Kind != TypeEnum || info.RuntimeOwned || info.SlotCount != 1 ||
			len(info.EnumCases) == 0 {
			return false
		}
		for _, arm := range info.EnumCases {
			if len(arm.PayloadTypes) != 0 {
				return false
			}
		}
	}
	for index, name := range sig.ParamTypes {
		ownership := semanticStringAt(sig.ParamOwnership, index)
		if semanticTypeNeedsReleaseLifecycleV1(name, types) || ownership == "consume" ||
			ownership == "inout" || index < len(sig.ParamReleaseDescriptors) &&
			sig.ParamReleaseDescriptors[index] != nil {
			return false
		}
	}
	for _, sources := range sig.ReturnResourceSummary {
		for _, source := range sources {
			if source.ParamIndex != SummaryParamNone {
				return false
			}
		}
	}
	return true
}

func ThrowingHeapSliceProducerV4(sig FuncSig, types map[string]*TypeInfo) bool {
	return ownedAllocationSliceType(sig.ReturnType) &&
		heapCatchProducerSignatureV4(sig, types, true) &&
		canonicalNestedThrowingResultDescriptorV2(sig.ReturnType, sig.ReturnReleaseDescriptor, types)
}

func bindThrowingHeapStructCatchV4(
	target, typeName, valueType string, expr frontend.Expr, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string, state *regionState,
) bool {
	if bindThrowingOwnedStringCatchV12(
		target, typeName, valueType, expr, funcs, types, module, imports, state,
	) {
		return true
	}
	if state == nil || !state.explicitMemoryRuntimeV2 || target == "" || typeName != valueType {
		return false
	}
	catch, direct := expr.(*frontend.CatchExpr)
	if !direct || catch == nil || catch.ResultType != typeName {
		return false
	}
	_, leaf, proved := ThrowingHeapStructCatchV4(catch, funcs, types, module, imports)
	if !proved {
		return false
	}
	clearOwnedAllocationSliceFieldsV1(target, state)
	state.ownedAllocationSlices[target+"."+leaf.Path] = true
	return true
}
