package physicalabi

import (
	"fmt"
	"reflect"
	"slices"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

// ValidateInheritedMemoryValueSignatureV3 bounds imported V3 implementations.
// Plain inline records use the canonical register or SRet value transport.
// Ownership and indirect callables remain excluded. Plain throwing values use
// separate success, error and status words, including the raw allocation error.
func ValidateInheritedMemoryValueSignatureV3(
	name string, sig semantics.FuncSig, types map[string]*semantics.TypeInfo,
) error {
	return validateInheritedMemoryValueSignatureV3(name, sig, types, false)
}

// ValidateInheritedMemorySourceSignatureV3 additionally admits authenticated
// raw owners, borrowed allocators, capabilities, allocation-backed record
// parameters and owned slice results of checked local source bodies. Calls require lifecycle
// proofs in lowering, including exact consume/inout authority transport.
// Imported objects must retain the stricter value-signature boundary above.
func ValidateInheritedMemorySourceSignatureV3(
	name string, sig semantics.FuncSig, types map[string]*semantics.TypeInfo,
) error {
	return validateInheritedMemoryValueSignatureV3(name, sig, types, sig.ReleaseContractLocal)
}

func validateInheritedMemoryValueSignatureV3(
	name string, sig semantics.FuncSig, types map[string]*semantics.TypeInfo, source bool,
) error {
	if !slices.Equal(sig.Effects, []string{"mem"}) &&
		!slices.Equal(sig.Effects, []string{"alloc", "mem"}) &&
		!slices.Equal(sig.Effects, []string{"capability", "mem"}) &&
		!slices.Equal(sig.Effects, []string{"alloc", "capability", "mem"}) {
		return fmt.Errorf(
			"function %q inherited memory CallABI v3 requires mem "+
				"with optional alloc and capability effects",
			name,
		)
	}
	ownedResult := source && IsInheritedOwnedAllocationResultV3(sig, types)
	if (sig.ReturnOwnership != "" || sig.ReturnReleaseDescriptor != nil) && !ownedResult ||
		sig.ThrowReleaseDescriptor != nil {
		return fmt.Errorf(
			"function %q inherited memory CallABI v3 supports only unowned results and errors", name,
		)
	}
	for index, typeName := range sig.ParamTypes {
		borrowedAllocator := source && IsInheritedBorrowedAllocatorParamV3(sig, index, types)
		ownedRaw := source && IsInheritedOwnedRawParamV3(sig, index, types)
		ownedAggregate := source && IsInheritedOwnedAggregateParamV3(sig, index, types)
		if index < len(sig.ParamOwnership) && sig.ParamOwnership[index] != "" &&
			!borrowedAllocator && !ownedRaw && !ownedAggregate {
			return fmt.Errorf(
				"function %q inherited memory CallABI v3 does not support owned or inout parameter %d",
				name, index,
			)
		}
		if index < len(sig.ParamReleaseDescriptors) &&
			sig.ParamReleaseDescriptors[index] != nil && !ownedRaw && !ownedAggregate {
			return fmt.Errorf(
				"function %q inherited memory CallABI v3 does not support release parameter %d",
				name, index,
			)
		}
		capability := source && typeName == "cap.mem" && reflect.DeepEqual(types[typeName],
			&semantics.TypeInfo{Name: "cap.mem", Kind: semantics.TypeCap,
				SlotCount: 1, Public: true})
		if !borrowedAllocator && !ownedRaw && !ownedAggregate && !capability &&
			!inheritedMemoryValueV3(typeName, types, map[string]bool{}) {
			return fmt.Errorf(
				"function %q inherited memory CallABI v3 requires plain value parameter %d", name, index,
			)
		}
	}
	if sig.ReturnType != "" && !ownedResult &&
		!inheritedMemoryValueV3(sig.ReturnType, types, map[string]bool{}) {
		return fmt.Errorf("function %q inherited memory CallABI v3 requires plain value result", name)
	}
	if sig.ThrowsType != "" && !inheritedMemoryValueV3(sig.ThrowsType, types, map[string]bool{}) {
		return fmt.Errorf("function %q inherited memory CallABI v3 requires plain value error", name)
	}
	return nil
}

// IsInheritedOwnedRawParamV3 admits checked direct owners whose source and
// physical widths agree. FreeResult needs a separate packed transport adapter.
func IsInheritedOwnedRawParamV3(
	sig semantics.FuncSig, index int, types map[string]*semantics.TypeInfo,
) bool {
	if !sig.ReleaseContractLocal || index < 0 || index >= len(sig.ParamTypes) ||
		index >= len(sig.ParamOwnership) || sig.ParamOwnership[index] != "consume" ||
		index >= len(sig.ParamReleaseDescriptors) || inheritedParamCallableMetadataV3(sig, index) {
		return false
	}
	name := sig.ParamTypes[index]
	return (name == "raw.Allocator" || name == "raw.Allocation") &&
		semantics.MemoryRawTypeMatchesV1(name, types[name]) &&
		semantics.MemoryRawReleaseReferenceMatchesV1(name, sig.ParamReleaseDescriptors[index])
}

// IsInheritedBorrowedAllocatorParamV3 authenticates only the direct parameter.
// It does not authorize callable metadata, captures, owner transfer or imports.
func IsInheritedBorrowedAllocatorParamV3(
	sig semantics.FuncSig, index int, types map[string]*semantics.TypeInfo,
) bool {
	return sig.ReleaseContractLocal && index >= 0 && index < len(sig.ParamTypes) &&
		sig.ParamTypes[index] == "raw.Allocator" && index < len(sig.ParamOwnership) &&
		sig.ParamOwnership[index] == "borrow" &&
		(index >= len(sig.ParamReleaseDescriptors) || sig.ParamReleaseDescriptors[index] == nil) &&
		!inheritedParamCallableMetadataV3(sig, index) &&
		semantics.MemoryRawTypeMatchesV1("raw.Allocator", types["raw.Allocator"])
}

func inheritedParamCallableMetadataV3(sig semantics.FuncSig, index int) bool {
	if index < len(sig.ParamFunctionTypes) && sig.ParamFunctionTypes[index] {
		return true
	}
	for _, rows := range [][][]string{
		sig.ParamFunctionParams, sig.ParamFunctionOwnership, sig.ParamFunctionEffects,
	} {
		if index < len(rows) && len(rows[index]) != 0 {
			return true
		}
	}
	for _, rows := range [][]string{
		sig.ParamFunctionReturns, sig.ParamFunctionReturnOwnership, sig.ParamFunctionThrows,
	} {
		if index < len(rows) && rows[index] != "" {
			return true
		}
	}
	return false
}

func inheritedMemoryValueV3(
	typeName string, types map[string]*semantics.TypeInfo, active map[string]bool,
) bool {
	return inheritedMemoryLayoutV3(typeName, types, active, false)
}

func inheritedMemoryLayoutV3(
	typeName string, types map[string]*semantics.TypeInfo, active map[string]bool, allocation bool,
) bool {
	if typeName == "cap.mem" {
		// This capability is admitted only by the exact source parameter rule.
		return false
	}
	info := types[typeName]
	if typeName == "raw.AllocateError" {
		return semantics.MemoryRawTypeMatchesV1(typeName, info)
	}
	if info == nil || info.SlotCount < 1 || info.SlotCount > callabi.LinuxX64ParamValueSlotLimitV2 ||
		info.RuntimeOwned || linuxX64NeedsRawSlotsV3(typeName, info) || active[typeName] {
		return false
	}
	switch info.Kind {
	case semantics.TypeSlice:
		return allocation && inheritedAllocationSliceLayoutV3(typeName, info)
	case semantics.TypeI32, semantics.TypeI64, semantics.TypeU8, semantics.TypeBool,
		semantics.TypePtr:
		return info.SlotCount == 1
	case semantics.TypeStruct:
		if len(info.Fields) == 0 || len(info.Fields) != len(info.FieldMap) {
			return false
		}
		active[typeName] = true
		defer delete(active, typeName)
		slots := 0
		seen := make(map[string]bool, len(info.Fields))
		for _, field := range info.Fields {
			plain := semantics.FieldInfo{
				Name: field.Name, TypeName: field.TypeName, Offset: field.Offset,
				SlotCount: field.SlotCount, UserAssignable: field.UserAssignable,
				FunctionTypeRef: frontend.TypeRef{
					At: field.FunctionTypeRef.At, Name: field.FunctionTypeRef.Name,
				},
			}
			if allocation && inheritedAllocationFieldRefV3(field, types) {
				plain.FunctionTypeRef = field.FunctionTypeRef
			}
			if field.Name == "" || seen[field.Name] || field.Offset != slots ||
				(field.FunctionTypeRef.Name != "" && field.FunctionTypeRef.Name != field.TypeName) ||
				!reflect.DeepEqual(field, plain) || !reflect.DeepEqual(field, info.FieldMap[field.Name]) ||
				!inheritedMemoryLayoutV3(field.TypeName, types, active, allocation) {
				return false
			}
			seen[field.Name] = true
			if field.SlotCount != types[field.TypeName].SlotCount ||
				field.SlotCount > info.SlotCount-slots {
				return false
			}
			slots += field.SlotCount
		}
		return slots == info.SlotCount
	case semantics.TypeEnum:
		return inheritedMemoryEnumValueV3(typeName, info, types, active)
	default:
		return false
	}
}

func inheritedMemoryEnumValueV3(
	name string, info *semantics.TypeInfo,
	types map[string]*semantics.TypeInfo, active map[string]bool,
) bool {
	if len(info.EnumCases) == 0 || len(info.EnumCases) != len(info.CaseMap) ||
		len(info.Fields) != 0 || len(info.FieldMap) != 0 {
		return false
	}
	active[name] = true
	defer delete(active, name)
	maxSlots := 0
	seen := map[string]bool{}
	for index, variant := range info.EnumCases {
		if variant.Name == "" || seen[variant.Name] || variant.Ordinal != int32(index) ||
			!reflect.DeepEqual(variant, info.CaseMap[variant.Name]) ||
			len(variant.PayloadSlots) != len(variant.PayloadTypes) {
			return false
		}
		seen[variant.Name] = true
		slots := 0
		for i, payload := range variant.PayloadTypes {
			if !inheritedMemoryValueV3(payload, types, active) ||
				variant.PayloadSlots[i] != types[payload].SlotCount {
				return false
			}
			slots += variant.PayloadSlots[i]
		}
		if slots != variant.SlotCount || !inheritedMemoryEnumMetadataV3(variant) {
			return false
		}
		if slots > maxSlots {
			maxSlots = slots
		}
	}
	return info.SlotCount == maxSlots+1
}

func inheritedMemoryEnumMetadataV3(variant semantics.EnumCaseInfo) bool {
	count := len(variant.PayloadTypes)
	for _, length := range []int{
		len(variant.PayloadFunctionTypes), len(variant.PayloadFunctionRefs),
		len(variant.PayloadFunctionParams), len(variant.PayloadFunctionOwns),
		len(variant.PayloadFunctionReturns), len(variant.PayloadFunctionReturnOwns),
		len(variant.PayloadFunctionThrows), len(variant.PayloadFunctionEffects),
	} {
		if length != 0 && length != count {
			return false
		}
	}
	for _, function := range variant.PayloadFunctionTypes {
		if function {
			return false
		}
	}
	for index, ref := range variant.PayloadFunctionRefs {
		plain := frontend.TypeRef{At: ref.At, Name: ref.Name}
		if !reflect.DeepEqual(ref, plain) || ref.Name != "" && ref.Name != variant.PayloadTypes[index] {
			return false
		}
	}
	for _, rows := range [][][]string{
		variant.PayloadFunctionParams, variant.PayloadFunctionOwns, variant.PayloadFunctionEffects,
	} {
		for _, row := range rows {
			if len(row) != 0 {
				return false
			}
		}
	}
	for _, rows := range [][]string{
		variant.PayloadFunctionReturns, variant.PayloadFunctionReturnOwns, variant.PayloadFunctionThrows,
	} {
		for _, value := range rows {
			if value != "" {
				return false
			}
		}
	}
	return true
}
