package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// The intrinsic borrows one authenticated field. An aggregate region alone
// is insufficient: its exact parameter-relative resource path must agree.
func islandMakeAggregateBorrowRegionV10(
	name string, index int, arg frontend.Expr, argType string, argRegion int,
	locals map[string]LocalInfo, types map[string]*TypeInfo, state *regionState,
) (int, bool) {
	if state == nil || !state.explicitMemoryRuntimeV2 ||
		!state.canonicalAggregateReleaseV1 || index != 0 || argType != "island" {
		return regionNone, false
	}
	switch name {
	case "core.island_make_u8", "core.island_make_u16",
		"core.island_make_i32", "core.island_make_bool":
	default:
		return regionNone, false
	}
	path, known := resourcePathForExpr(arg)
	if !known {
		return regionNone, false
	}
	seen := map[string]bool{}
	for {
		if seen[path] {
			return regionNone, false
		}
		seen[path] = true
		source, alias := state.ownershipAliasSource(path)
		if !alias {
			break
		}
		path = source
	}
	param, relative, proved := state.resourceParamOwner(path)
	if !proved || param < 0 || param >= len(state.paramNames) ||
		param >= len(state.paramOwnership) || state.paramOwnership[param] != "borrow" ||
		relative == "" {
		return regionNone, false
	}
	root := state.paramNames[param]
	region, regionKnown := state.regionVars[root]
	owner, borrowed := state.borrowedParamOwner(region)
	regionParam, regionProved := state.paramRegionIndex[region]
	id, resourceKnown := state.resourceID(path)
	rootID, rootKnown := state.resourceID(joinResourcePath(root, relative))
	if root == "" || !regionKnown || !borrowed || owner != root ||
		!regionProved || regionParam != param || !resourceKnown || !rootKnown || id != rootID ||
		id <= 0 || state.resourceUnknown(path) ||
		argRegion != regionNone && argRegion != region {
		return regionNone, false
	}
	typeName := locals[root].TypeName
	for _, segment := range strings.Split(relative, ".") {
		info := types[typeName]
		if segment == "" || info == nil || info.Kind != TypeStruct {
			return regionNone, false
		}
		field, exists := info.FieldMap[segment]
		if !exists {
			return regionNone, false
		}
		typeName = field.TypeName
	}
	if typeName != "island" {
		return regionNone, false
	}
	state.islandBorrowedAggregateV10 = true
	return region, true
}
