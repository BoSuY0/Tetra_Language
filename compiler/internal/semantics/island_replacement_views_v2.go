package semantics

import "tetra_language/compiler/internal/frontend"

const islandOwnerReplacementStateV2 = "island owner replaced"

// Retire views only on the checked assignment's success continuation. The
// RHS, including a try error continuation, is checked before this hook runs.
// Stable resource IDs keep a view tied to its old owner after the local or
// field is rebound. These facts refuse reads; they grant no release authority.
func retireIslandReplacementViewsV2(
	stmt *frontend.AssignStmt, target, targetType string,
	types map[string]*TypeInfo, state *regionState,
) {
	if state == nil || !state.explicitMemoryRuntimeV2 || !state.canonicalAggregateReleaseV1 ||
		stmt == nil || target == "" {
		return
	}
	if source, ok := resourcePathForExpr(stmt.Value); ok && state.resourcePathsAlias(target, source) {
		return // A checked self-assignment has not replaced the owner generation.
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(targetType, types)
	if !supported {
		return
	}
	for _, leaf := range leaves {
		if leaf.TypeName != "island" {
			continue
		}
		owner := joinResourcePath(target, leaf.Path)
		if _, live := state.liveOwnedRegionSliceForOwner(owner); !live {
			continue
		}
		// The existing consumed-view facts survive branch/loop snapshots and
		// keep the later ownership checks in force. A finalization reason on
		// the old resource ID makes the read diagnostic specific to replacement.
		state.markOwnedRegionSlicesConsumedByOwner(owner, stmt.At)
		if id, known := state.resourceID(owner); known {
			state.finalizedResources[id] = resourceFinalization{
				state: islandOwnerReplacementStateV2, pos: stmt.At,
			}
		}
	}
}

func (s *regionState) checkIslandReplacementViewUseV2(
	name string, pos frontend.Position,
) error {
	if s == nil || !s.explicitMemoryRuntimeV2 || !s.canonicalAggregateReleaseV1 {
		return nil
	}
	owner, borrowed := s.ownedRegionSliceOwner(name)
	id, stable := ownedRegionSliceResourceID(owner)
	if !borrowed || !stable {
		return nil
	}
	final, found := s.finalizedResources[id]
	if !found {
		return nil
	}
	replacedAt, replaced := resourceFinalizationStatePositions(final)[islandOwnerReplacementStateV2]
	if !replaced {
		return nil
	}
	if final.maybe || final.mayBeAvailable {
		return ownershipDiagnosticf(pos,
			"borrowed Island view '%s' may refer to an owner replaced at %s after control-flow merge",
			name, frontend.FormatPos(replacedAt))
	}
	return ownershipDiagnosticf(pos,
		"borrowed Island view '%s' cannot be used after owner replacement at %s",
		name, frontend.FormatPos(replacedAt))
}
