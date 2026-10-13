package semantics

import "tetra_language/compiler/internal/frontend"

func reassignedHeapRootV2(
	path string, typeName string, types map[string]*TypeInfo, state *regionState,
) bool {
	if state == nil || !state.explicitMemoryRuntimeV2 || path == "" {
		return false
	}
	info := types[typeName]
	if info == nil || info.Kind != TypeStruct && info.Kind != TypeOptional && info.Kind != TypeEnum {
		return false
	}
	leaves, supported := OwnedAllocationLeavesV1(typeName, types)
	if info.Kind == TypeOptional || info.Kind == TypeEnum || !supported {
		guarded, sumSupported := OwnedReleaseGuardedLeavesV2(typeName, types)
		leaves, supported = nil, sumSupported
		for _, leaf := range guarded {
			leaves = append(leaves, leaf.OwnedAllocationLeafV1)
		}
	}
	if !supported || len(leaves) == 0 {
		return false
	}
	for _, leaf := range leaves {
		if !ownedAllocationSliceType(leaf.TypeName) {
			return false
		}
	}
	return true
}

// A fresh full-root replacement invalidates saved views of its old payload.
// Keep that invalidation on the saved name, so a later payload birth cannot
// revive it by clearing the root's consumed leaf. RHS reads were checked first.
func invalidateReassignedHeapRootViewsV2(
	path string, typeName string, value frontend.Expr, pos frontend.Position,
	types map[string]*TypeInfo, state *regionState,
) {
	// Reading the root on the RHS does not prove allocation preservation.
	// Calls and field reads can return a different payload. Without an exact
	// preservation proof, every replacement retires views of the old payload.
	if !reassignedHeapRootV2(path, typeName, types, state) {
		return
	}
	if proof := state.payloadViewsV4; proof != nil {
		if at, preserved := proof.borrowedReinjectionsV5[value]; preserved && at == pos {
			return // The allocation remains owned by the outer slice, not this carrier.
		}
		if at, unreachable := proof.unreachable[value]; unreachable && at == pos {
			return // The D2 control-flow proof has no execution path to this write.
		}
	}
	for alias := range state.ownershipAliases {
		if alias == path || ownershipPathPrefix(path, alias) {
			continue
		}
		if state.payloadViewsV4.provesLastUse(value, pos, alias) {
			continue
		}
		owner, found := state.ownershipAliasSource(alias)
		if found && (owner == path || ownershipPathPrefix(path, owner)) {
			state.markConsumedDirect(alias, pos)
		}
	}
	for leaf := range state.ownedAllocationSlices {
		if leaf == path || ownershipPathPrefix(path, leaf) {
			retireUnprovedHeapRootViewsV4(leaf, value, pos, state)
		}
	}
	// These aliases describe the overwritten payload. The fresh binding will
	// install its own aliases. Outside views retain their consumed facts.
	for alias := range state.ownershipAliases {
		if alias == path || ownershipPathPrefix(path, alias) {
			delete(state.ownershipAliases, alias)
		}
	}
}

// Preserve the original borrowed-owner checks. Only the exact D2 last-use
// proof can omit a view marker; other views retain the old fail-closed guard.
func retireUnprovedHeapRootViewsV4(
	owner string, value frontend.Expr, pos frontend.Position, state *regionState,
) {
	if state.payloadViewsV4 == nil {
		state.markBorrowedSliceViewsConsumedByOwner(owner, pos)
		return
	}
	for path, regionID := range state.regionVars {
		borrowedOwner, borrowed := state.borrowedParamOwner(regionID)
		if !borrowed || borrowedOwner == "" {
			continue
		}
		if source, ok := state.ownershipAliasSource(borrowedOwner); ok {
			borrowedOwner = source
		}
		if !ownershipAccessPathsAlias(owner, borrowedOwner) &&
			!state.resourcePathsAlias(owner, borrowedOwner) {
			continue
		}
		if !state.payloadViewsV4.provesLastUse(value, pos, path) {
			state.markConsumedDirect(path, pos)
		}
	}
}

// A full assignment resets every leaf slot under the written root, rather
// than following aliases into a released source or into an outside saved view.
func clearConsumedReassignedHeapRootV2(
	path string, typeName string, types map[string]*TypeInfo, state *regionState,
) bool {
	if !reassignedHeapRootV2(path, typeName, types, state) {
		return false
	}
	for name := range state.consumedVars {
		if name == path || ownershipPathPrefix(path, name) {
			delete(state.consumedVars, name)
		}
	}
	for name := range state.maybeConsumedVars {
		if name == path || ownershipPathPrefix(path, name) {
			delete(state.maybeConsumedVars, name)
		}
	}
	return true
}
