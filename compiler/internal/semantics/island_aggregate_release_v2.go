package semantics

import (
	"tetra_language/compiler/internal/frontend"
)

// Heap authority tracking can visit a mixed struct without assigning the
// Island leaves to the owned-allocation map.
func ownedAllocationLeavesForStateV2(
	name string, types map[string]*TypeInfo, state *regionState,
) ([]OwnedAllocationLeafV1, bool) {
	if !stateCanonicalReleaseV1(state) {
		return OwnedAllocationLeavesV1(name, types)
	}
	leaves, supported := OwnedReleaseLeavesV2(name, types)
	var allocations []OwnedAllocationLeafV1
	for _, leaf := range leaves {
		if ownedAllocationSliceType(leaf.TypeName) || ownedStringLeafV7(leaf.TypeName, types) ||
			ownedCollectionReleaseV7(leaf.TypeName, types) {
			allocations = append(allocations, leaf)
		}
	}
	return allocations, supported
}

// OwnedReleaseLeavesV2 enumerates unguarded release storage without treating
// an Island capability as a heap allocation or adding an allocation token.
func OwnedReleaseLeavesV2(name string, types map[string]*TypeInfo) ([]OwnedAllocationLeafV1, bool) {
	if leaves, proved := collectionBackingLeavesV8(name, types); proved {
		return leaves, true
	}
	if stringAggregateContainsV7(name, types) {
		return ownedStringUnguardedLeavesV7(name, types)
	}
	var leaves []OwnedAllocationLeafV1
	active := map[string]bool{}
	var walk func(string, string, int) bool
	walk = func(name, path string, offset int) bool {
		if name == "island" || ownedAllocationSliceType(name) || ownedCollectionReleaseV7(name, types) {
			leaves = append(leaves, OwnedAllocationLeafV1{Path: path, TypeName: name, Offset: offset})
			return true
		}
		if isMemoryRawReleaseType(name) {
			return false
		}
		info := types[name]
		if info == nil || info.Kind != TypeStruct {
			return !typeContainsOwnedAllocationSlice(name, types, nil) &&
				!typeContainsIslandReleaseV2(name, types, nil)
		}
		if active[name] {
			return false
		}
		active[name] = true
		defer delete(active, name)
		for _, field := range info.Fields {
			if !walk(field.TypeName, joinResourcePath(path, field.Name), offset+field.Offset) {
				return false
			}
		}
		return true
	}
	ok := walk(name, "", 0)
	return leaves, ok
}

func typeContainsIslandReleaseV2(
	name string, types map[string]*TypeInfo, active map[string]bool,
) bool {
	if name == "island" {
		return true
	}
	info := types[name]
	if info == nil || active[name] {
		return false
	}
	if active == nil {
		active = map[string]bool{}
	}
	active[name] = true
	defer delete(active, name)
	switch info.Kind {
	case TypeStruct:
		for _, field := range info.Fields {
			if typeContainsIslandReleaseV2(field.TypeName, types, active) {
				return true
			}
		}
	case TypeArray, TypeOptional:
		return typeContainsIslandReleaseV2(info.ElemType, types, active)
	case TypeEnum:
		for _, variant := range info.EnumCases {
			for _, payload := range variant.PayloadTypes {
				if typeContainsIslandReleaseV2(payload, types, active) {
					return true
				}
			}
		}
	}
	return false
}

func aggregateIslandDropOwnerV2(
	path string, state *regionState, pos frontend.Position,
) (string, error) {
	source := resourceSourceForPath(path, state)
	if source.ambiguous || source.unknown || !source.known {
		return "", ownershipDiagnosticf(pos,
			"drop requires known, unambiguous Island ownership for '%s'", path)
	}
	ownership, _, parameter := state.resourceParamOwnershipForPath(source.name)
	if parameter && ownership != "consume" {
		return "", ownershipDiagnosticf(pos,
			"drop requires explicit consume ownership for parameter-derived value '%s'", path)
	}
	if err := state.checkResourceNotFinalized(source.name, pos); err != nil {
		return "", err
	}
	if deferredAt, pending := state.pendingDeferredDrop(source.name); pending {
		return "", ownershipDiagnosticf(pos,
			"resource '%s' is already scheduled for drop by defer at %s",
			path, frontend.FormatPos(deferredAt))
	}
	return state.preferredResourceOwnerPath(source.name), nil
}

// A locally checked owned producer with no parameter provenance returns fresh
// Island lifetimes. Absence of an alias summary does not make those leaves
// ambiguous. Other resource kinds retain their existing provenance checks.
func freshIslandAggregateResultV2(
	name, typeName string, sig FuncSig, types map[string]*TypeInfo, state *regionState,
) bool {
	if !stateCanonicalReleaseV1(state) || !sig.ReleaseContractLocal ||
		sig.ReturnOwnership == "borrow" || sig.ReturnResourceParam != regionNone {
		return false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(typeName, types)
	if !supported {
		return false
	}
	islands := map[string]bool{}
	for _, leaf := range leaves {
		if leaf.TypeName == "island" {
			islands[leaf.ResourcePath] = true
		}
	}
	if len(islands) == 0 {
		return false
	}
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		path := joinResourcePath(name, leaf)
		if islands[leaf] {
			state.bindResource(path, "", true)
		} else {
			state.bindUnknownResource(path)
		}
	}
	return true
}
