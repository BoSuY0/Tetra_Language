package semantics

import (
	"strconv"

	"tetra_language/compiler/internal/releasecontract"
)

// OwnedReleaseGuardV2 identifies a discriminant relative to the checked value
// root. Path names the containing sum; Offset names its physical tag slot.
// ExpectedOrdinal is used only for an enum. Guards are ordered outermost first.
type OwnedReleaseGuardV2 struct {
	Kind            releasecontract.ReleaseGuardKind
	Path            string
	Offset          int
	ExpectedOrdinal int32
}

// OwnedGuardedReleaseLeafV2 keeps descriptor paths and resource paths distinct.
// A layout describes where an owner can occur; it does not establish ownership
// or authorize a conditional birth, transfer, or release.
type OwnedGuardedReleaseLeafV2 struct {
	OwnedAllocationLeafV1
	ResourcePath string
	Guards       []OwnedReleaseGuardV2
}

// OwnedReleaseGuardedLeavesV2 enumerates checked struct, optional and enum
// layouts. Overlapping enum payload slots remain separate leaves with separate
// predicates. Raw/runtime owners and owning collections need their own layout
// contracts. Callers must still enforce their transport and lifetime boundaries.
func OwnedReleaseGuardedLeavesV2(
	name string, types map[string]*TypeInfo,
) ([]OwnedGuardedReleaseLeafV2, bool) {
	if leaves, proved := collectionBackingGuardedLeavesV8(name, types); proved {
		return leaves, true
	}
	if stringAggregateContainsV7(name, types) {
		return ownedStringGuardedLeavesV7(name, types)
	}
	var leaves []OwnedGuardedReleaseLeafV2
	active := map[string]bool{}
	var walk func(string, string, string, int, []OwnedReleaseGuardV2) bool
	walk = func(name, path, resource string, offset int, guards []OwnedReleaseGuardV2) bool {
		if name == "island" || ownedAllocationSliceType(name) || ownedCollectionReleaseV7(name, types) {
			leaves = append(leaves, OwnedGuardedReleaseLeafV2{
				OwnedAllocationLeafV1: OwnedAllocationLeafV1{Path: path, TypeName: name, Offset: offset},
				ResourcePath:          resource,
				Guards:                append([]OwnedReleaseGuardV2(nil), guards...),
			})
			return true
		}
		if isMemoryRawReleaseType(name) {
			return false
		}
		info := types[name]
		if info == nil || info.RuntimeOwned {
			return false
		}
		if active[name] {
			return false
		}
		active[name] = true
		defer delete(active, name)
		switch info.Kind {
		case TypeStruct:
			for _, field := range info.Fields {
				if field.Offset < 0 || !walk(field.TypeName, joinResourcePath(path, field.Name),
					resourceFieldPath(resource, field.Name), offset+field.Offset, guards) {
					return false
				}
			}
		case TypeOptional:
			if info.SlotCount < 2 {
				return false
			}
			guard := OwnedReleaseGuardV2{
				Kind: releasecontract.ReleaseGuardOptionalPresent, Path: path,
				Offset: offset + info.SlotCount - 1,
			}
			nested := append(append([]OwnedReleaseGuardV2(nil), guards...), guard)
			return walk(info.ElemType, joinResourcePath(path, "value"),
				resourceElementPath(resource), offset, nested)
		case TypeArray:
			// Scalar arrays can occur beside owners. Do not silently ignore
			// an element that needs raw, runtime, or repeated owner release.
			before := len(leaves)
			return walk(info.ElemType, path, resource, offset, guards) && len(leaves) == before
		case TypeEnum:
			for _, variant := range info.EnumCases {
				if variant.Ordinal < 0 || len(variant.PayloadSlots) != len(variant.PayloadTypes) {
					return false
				}
				guard := OwnedReleaseGuardV2{
					Kind: releasecontract.ReleaseGuardEnumTagEq, Path: path,
					Offset: offset, ExpectedOrdinal: variant.Ordinal,
				}
				nested := append(append([]OwnedReleaseGuardV2(nil), guards...), guard)
				payloadOffset := offset + 1
				for i, payload := range variant.PayloadTypes {
					child := variant.Name + "." + strconv.Itoa(i)
					if variant.PayloadSlots[i] < 0 ||
						!walk(payload, joinResourcePath(path, child),
							resourceEnumPayloadPath(resource, variant.Ordinal, i), payloadOffset, nested) {
						return false
					}
					payloadOffset += variant.PayloadSlots[i]
				}
			}
		default:
			return !typeContainsOwnedAllocationSlice(name, types, nil) &&
				!typeContainsIslandReleaseV2(name, types, nil)
		}
		return true
	}
	if !walk(name, "", "", 0, nil) {
		return nil, false
	}
	return leaves, true
}
