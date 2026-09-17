package physicalabi

import (
	"reflect"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

// IsInheritedOwnedAggregateParamV3 admits local allocation-backed records.
// Descriptor derivation checks the root separately from the physical layout.
// Imported owners, raw composites and owning results retain their own gates.
func IsInheritedOwnedAggregateParamV3(
	sig semantics.FuncSig, index int, types map[string]*semantics.TypeInfo,
) bool {
	if !sig.ReleaseContractLocal || sig.ThrowsType != "" ||
		index < 0 || index >= len(sig.ParamTypes) ||
		index >= len(sig.ParamOwnership) || index >= len(sig.ParamReleaseDescriptors) ||
		(sig.ParamOwnership[index] != "consume" && sig.ParamOwnership[index] != "inout") ||
		inheritedParamCallableMetadataV3(sig, index) {
		return false
	}
	name := sig.ParamTypes[index]
	info := types[name]
	return info != nil && info.Kind == semantics.TypeStruct &&
		inheritedMemoryLayoutV3(name, types, map[string]bool{}, true) &&
		semantics.AggregateAllocationReleaseReferenceMatchesV1(
			name, types, sig.ParamReleaseDescriptors[index])
}

// IsInheritedOwnedAllocationResultV3 admits one nonthrowing, local slice result.
// Its two header words and separate token must retain a source-bound transfer.
func IsInheritedOwnedAllocationResultV3(
	sig semantics.FuncSig, types map[string]*semantics.TypeInfo,
) bool {
	return sig.ReleaseContractLocal && sig.ThrowsType == "" &&
		(sig.ReturnOwnership == "" || sig.ReturnOwnership == "owned") &&
		!inheritedResultCallableMetadataV3(sig) && sig.ReturnSlots == 2 &&
		inheritedAllocationSliceLayoutV3(sig.ReturnType, types[sig.ReturnType]) &&
		semantics.AllocationSliceReleaseReferenceMatchesV1(sig.ReturnType, sig.ReturnReleaseDescriptor)
}

func inheritedResultCallableMetadataV3(sig semantics.FuncSig) bool {
	return sig.ReturnFunctionType || sig.ReturnFunctionHandleValue ||
		sig.ReturnFunctionTouchesMutableGlobals || len(sig.ReturnFunctionParams) != 0 ||
		len(sig.ReturnFunctionParamOwnership) != 0 || len(sig.ReturnFunctionEffects) != 0 ||
		len(sig.ReturnFunctionCaptures) != 0 || len(sig.ReturnFunctionFields) != 0 ||
		len(sig.ReturnEnumPayloadFunctions) != 0 || len(sig.ReturnEnumPayloadFields) != 0 ||
		sig.ReturnFunctionReturn != "" || sig.ReturnFunctionReturnOwnership != "" ||
		sig.ReturnFunctionThrows != "" || sig.ReturnFunctionSymbol != "" ||
		sig.ReturnFunctionParamName != "" || sig.ReturnFunctionEscapeKind != ""
}

func inheritedAllocationFieldRefV3(
	field semantics.FieldInfo, types map[string]*semantics.TypeInfo,
) bool {
	info := types[field.TypeName]
	ref := field.FunctionTypeRef
	if info == nil || info.Kind != semantics.TypeSlice || ref.Kind != frontend.TypeRefSlice ||
		ref.Name != field.TypeName || ref.Elem == nil || ref.Elem.Name != info.ElemType {
		return false
	}
	elem := frontend.TypeRef{At: ref.Elem.At, Name: ref.Elem.Name}
	return reflect.DeepEqual(ref, frontend.TypeRef{
		At: ref.At, Kind: frontend.TypeRefSlice, Name: field.TypeName, Elem: &elem,
	})
}

func inheritedAllocationSliceLayoutV3(name string, info *semantics.TypeInfo) bool {
	elem := ""
	switch name {
	case "[]u8":
		elem = "u8"
	case "[]u16":
		elem = "u16"
	case "[]i32":
		elem = "i32"
	case "[]bool":
		elem = "bool"
	default:
		return false
	}
	fields := []semantics.FieldInfo{
		{Name: "ptr", TypeName: "ptr", Offset: 0, SlotCount: 1},
		{Name: "len", TypeName: "i32", Offset: 1, SlotCount: 1},
	}
	return reflect.DeepEqual(info, &semantics.TypeInfo{
		Name: name, Kind: semantics.TypeSlice, Public: true, SlotCount: 2, ElemType: elem,
		Fields: fields, FieldMap: map[string]semantics.FieldInfo{"ptr": fields[0], "len": fields[1]},
	})
}
