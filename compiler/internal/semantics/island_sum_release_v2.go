package semantics

import "tetra_language/compiler/internal/frontend"

// A checked empty case contributes no provenance for any inactive Island leaf.
// Do not treat the constructor's spelling as a local resource access path.
func islandEmptyCaseV2(expr frontend.Expr, name string, types map[string]*TypeInfo) bool {
	value, ok := expr.(*frontend.FieldAccessExpr)
	info := types[name]
	if !ok || value.EnumType != name || info == nil || info.Kind != TypeEnum ||
		!typeContainsIslandReleaseV2(name, types, nil) {
		return false
	}
	variant, found := info.CaseMap[value.Field]
	return found && variant.Ordinal == value.EnumOrdinal && len(variant.PayloadTypes) == 0
}

// Checked sum locals omit inactive Island paths. Unknown paths have an
// explicit unknown resource ID and must not use this absence rule.
func islandSumResourceLeafV2(name, path string, types map[string]*TypeInfo) bool {
	if _, supported := OwnedReleaseSumLeavesV2(name, types); !supported {
		return false
	}
	leaves, _ := OwnedReleaseGuardedLeavesV2(name, types)
	for _, leaf := range leaves {
		if leaf.TypeName == "island" && leaf.ResourcePath == path {
			return true
		}
	}
	return false
}

// Sum descriptors and resource provenance use different path spellings at
// every nested optional and enum. Use the checked layout for the full path.
func sumIslandResourcePathV2(
	root, path, typeName string, types map[string]*TypeInfo,
) string {
	leaves, supported := OwnedReleaseGuardedLeavesV2(typeName, types)
	if !supported {
		return ""
	}
	for _, leaf := range leaves {
		if leaf.Path == path && leaf.TypeName == "island" {
			return joinResourcePath(root, leaf.ResourcePath)
		}
	}
	return ""
}
