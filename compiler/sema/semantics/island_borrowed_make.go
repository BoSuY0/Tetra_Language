package semantics

// islandMakeBorrowOperandV2 admits only the non-consuming Island operand of
// the four exact allocation intrinsics. The result retains that operand's
// checked region through the intrinsic's existing ReturnRegionParam=0.
// No consume, reset, owner release or non-borrow escape acquires permission.
func islandMakeBorrowOperandV2(
	name string, index int, argType string, argRegion int,
	locals map[string]LocalInfo, state *regionState,
) bool {
	if state == nil || !state.explicitMemoryRuntimeV2 ||
		!state.canonicalAggregateReleaseV1 || index != 0 || argType != "island" {
		return false
	}
	owner, borrowed := state.borrowedParamOwner(argRegion)
	if !borrowed || locals[owner].TypeName != "island" {
		return false
	}
	switch name {
	case "core.island_make_u8", "core.island_make_u16",
		"core.island_make_i32", "core.island_make_bool":
		return true
	default:
		return false
	}
}
