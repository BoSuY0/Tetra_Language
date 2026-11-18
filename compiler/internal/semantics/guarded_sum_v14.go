package semantics

import "strings"

// guardedStructPayloadEnumV14 is an enum whose owners are owned slices held
// directly or by a flat struct payload, each guarded only by the enum's own
// tag. A struct payload may hold owned slices and scalars; nested structs,
// strings and Islands keep their boundary.
func guardedStructPayloadEnumV14(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	if info == nil || info.Kind != TypeEnum || stringAggregateContainsV7(name, types) {
		return false
	}
	for _, variant := range info.EnumCases {
		for _, payload := range variant.PayloadTypes {
			if !ownedAllocationSliceType(payload) && !enumFieldScalarTypeV13(payload, types) &&
				!guardedFlatSliceStructV14(payload, types) {
				return false
			}
		}
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	if !supported || len(leaves) == 0 {
		return false
	}
	for _, leaf := range leaves {
		depth := strings.Count(leaf.Path, ".")
		if !ownedAllocationSliceType(leaf.TypeName) || len(leaf.Guards) != 1 ||
			leaf.Guards[0].Path != "" || depth < 1 || depth > 2 {
			return false
		}
	}
	return true
}

// GuardedStructPayloadEnumV14 reports guardedStructPayloadEnumV14.
func GuardedStructPayloadEnumV14(name string, types map[string]*TypeInfo) bool {
	return guardedStructPayloadEnumV14(name, types)
}

// guardedFlatSliceStructV14 is a struct of owned slices and scalars with at
// least one owned slice.
func guardedFlatSliceStructV14(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	if info == nil || info.Kind != TypeStruct || stringAggregateContainsV7(name, types) {
		return false
	}
	owners := 0
	for _, field := range info.Fields {
		switch {
		case ownedAllocationSliceType(field.TypeName):
			owners++
		case enumFieldScalarTypeV13(field.TypeName, types):
		default:
			return false
		}
	}
	return owners != 0
}

// guardedEnumPayloadOwnsV14 reports whether a payload type holds an owner.
func guardedEnumPayloadOwnsV14(payload string, types map[string]*TypeInfo) bool {
	return ownedAllocationSliceType(payload) || guardedFlatSliceStructV14(payload, types)
}
