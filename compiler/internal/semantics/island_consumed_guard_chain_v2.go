package semantics

import (
	"strconv"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

func islandConsumedSumReleaseSupportedV2(name string, types map[string]*TypeInfo) bool {
	leaves, ok := OwnedReleaseGuardedLeavesV2(name, types)
	if !ok {
		return false
	}
	for _, leaf := range leaves {
		if leaf.TypeName == "island" && IslandConsumedGuardChainV2(name, leaf, types) {
			_, supported := OwnedReleaseSumLeavesV2(name, types)
			return supported
		}
	}
	return false
}

// Replay the materialization boundary that existed before the general-chain
// extension. The auto route still reaches its original lowering refusal for
// unsupported chains and retains its existing Inner? proof.
func islandConsumedLegacySumReleaseSupportV2(
	name string, types map[string]*TypeInfo,
) (bool, bool) {
	if leaves, ok := OwnedReleaseGuardedLeavesV2(name, types); ok {
		for _, leaf := range leaves {
			if leaf.TypeName == "island" && len(leaf.Guards) > 1 {
				_, supported := OwnedReleaseSumLeavesV2(name, types)
				return true, supported
			}
		}
	}
	return false, false
}

// IslandConsumedGuardChainV2 replays each checked sum edge. It proves the
// discriminator and payload offsets together, including nested enum slots.
func IslandConsumedGuardChainV2(
	rootType string, leaf OwnedGuardedReleaseLeafV2, types map[string]*TypeInfo,
) bool {
	if len(leaf.Guards) == 0 {
		return false
	}
	name, path, offset := rootType, "", 0
	for _, guard := range leaf.Guards {
		info := types[name]
		if info == nil || guard.Path != path {
			return false
		}
		switch info.Kind {
		case TypeOptional:
			if info.SlotCount < 2 || guard.Kind != releasecontract.ReleaseGuardOptionalPresent ||
				guard.Offset != offset+info.SlotCount-1 || guard.ExpectedOrdinal != 0 {
				return false
			}
			name, path = info.ElemType, joinResourcePath(path, "value")
		case TypeEnum:
			if guard.Kind != releasecontract.ReleaseGuardEnumTagEq || guard.Offset != offset {
				return false
			}
			found := false
			parentPath, parentOffset := path, offset
			for _, variant := range info.EnumCases {
				if variant.Ordinal != guard.ExpectedOrdinal ||
					len(variant.PayloadSlots) != len(variant.PayloadTypes) {
					continue
				}
				payloadOffset := parentOffset + 1
				for index, payload := range variant.PayloadTypes {
					child := joinResourcePath(parentPath, variant.Name+"."+strconv.Itoa(index))
					if leaf.Path == child || strings.HasPrefix(leaf.Path, child+".") {
						if found {
							return false
						}
						name, path, offset = payload, child, payloadOffset
						found = true
					}
					payloadOffset += variant.PayloadSlots[index]
				}
			}
			if !found {
				return false
			}
		default:
			return false
		}
	}
	return name == leaf.TypeName && path == leaf.Path && offset == leaf.Offset
}

// IslandConsumedDirectConstructionV2 accepts only checked direct births and
// sum constructors. It grants no authority to an alias or a function result.
func IslandConsumedDirectConstructionV2(
	expr frontend.Expr, name string, types map[string]*TypeInfo,
) bool {
	info := types[name]
	if info == nil {
		return false
	}
	if info.Kind == TypeOptional {
		if _, none := expr.(*frontend.NoneLitExpr); none {
			return true
		}
		return IslandConsumedDirectConstructionV2(expr, info.ElemType, types)
	}
	if info.Kind == TypeEnum {
		if value, empty := expr.(*frontend.FieldAccessExpr); empty {
			variant, found := info.CaseMap[value.Field]
			return found && value.EnumType == name && value.EnumOrdinal == variant.Ordinal &&
				len(variant.PayloadTypes) == 0
		}
		call, ok := expr.(*frontend.CallExpr)
		if !ok || call.ResolvedType != name {
			return false
		}
		for _, variant := range info.EnumCases {
			if call.Name != name+"."+variant.Name || len(call.Args) != len(variant.PayloadTypes) {
				continue
			}
			for index, payload := range variant.PayloadTypes {
				if !IslandConsumedDirectConstructionV2(call.Args[index], payload, types) {
					return false
				}
			}
			return true
		}
		return false
	}
	call, ok := expr.(*frontend.CallExpr)
	return ok && (name == "island" && call.Name == "core.island_new" ||
		ownedAllocationSliceType(name) && strings.HasPrefix(call.Name, "core.make_"))
}

// IslandConsumedLeafInactiveV2 requires a direct checked construction. The
// first mismatched sum edge proves absence; matching edges descend to the
// exact payload instead of guessing from its physical slot.
func IslandConsumedLeafInactiveV2(
	expr frontend.Expr, name, leafPath string, types map[string]*TypeInfo,
) bool {
	if !IslandConsumedDirectConstructionV2(expr, name, types) {
		return false
	}
	info := types[name]
	if info.Kind == TypeOptional {
		if _, none := expr.(*frontend.NoneLitExpr); none {
			return strings.HasPrefix(leafPath, "value")
		}
		rest, ok := strings.CutPrefix(leafPath, "value.")
		if leafPath == "value" {
			rest, ok = "", true
		}
		return ok && IslandConsumedLeafInactiveV2(expr, info.ElemType, rest, types)
	}
	if info.Kind != TypeEnum {
		return false
	}
	if _, empty := expr.(*frontend.FieldAccessExpr); empty {
		return leafPath != ""
	}
	call := expr.(*frontend.CallExpr)
	for _, variant := range info.EnumCases {
		for index, payload := range variant.PayloadTypes {
			child := variant.Name + "." + strconv.Itoa(index)
			rest, matches := strings.CutPrefix(leafPath, child+".")
			if leafPath == child {
				rest, matches = "", true
			}
			if matches {
				if call.Name != name+"."+variant.Name {
					return true
				}
				return IslandConsumedLeafInactiveV2(call.Args[index], payload, rest, types)
			}
		}
	}
	return false
}
