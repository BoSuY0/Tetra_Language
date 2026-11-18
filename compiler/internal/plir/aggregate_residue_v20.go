package plir

import (
	"slices"
	"strings"
)

// ownedStringRootBranchSuccessorV20 proves that every path reaching a branch
// join still owns one generation of the same direct owned String local. A path
// that reassigned the String holds the copy it made and released the incoming
// generation on its own edge; a path that left it alone holds the incoming
// generation. All generations share the one local slot and its leaf String
// descriptor, so one owned_value release at the join reads that slot and frees
// whichever generation reached it. ownedStringCleanupGenerationV7 rewrites the
// kept owner to the slot's current generation, and the release dataflow
// verifier still checks the String binding group on every path.
//
// A root String is the String analogue of structLeafBranchSuccessorV18: no
// guard tokens, no dotted field path, and a single-token leaf descriptor rather
// than an owned slice. An arm that moved the String out holds no owner for it
// and fails the agreement, so no release is kept for a path that already gave
// the String away.
func (p *cleanupPlanBuilder) ownedStringRootBranchSuccessorV20(
	incoming cleanupPlanItem, arms []cleanupPlanState,
) bool {
	if p == nil || p.builder == nil || !p.builder.fn.CanonicalAggregateReleaseV1 ||
		!p.builder.fn.ExplicitMemoryRuntimeV2 || len(p.loops) != 0 || len(arms) < 2 ||
		incoming.ownerPath == "" || incoming.conditional != nil ||
		len(incoming.guardIDs) != 0 || incoming.kind != cleanupKindOwnedValue ||
		!p.builder.ownedStringRootOwnerPathV20(incoming.ownerPath) {
		return false
	}
	base, ok := p.builder.releaseBindingByID[incoming.releaseBindingID]
	if !ok || !ownedStringLeafBindingV20(base) ||
		releaseDataflowValuePathV1(base.ValueID) != incoming.ownerPath {
		return false
	}
	changed := false
	for _, arm := range arms {
		match, matches := cleanupPlanItem{}, 0
		for _, candidate := range arm.owners {
			if candidate.ownerPath == incoming.ownerPath {
				match = candidate
				matches++
			}
		}
		if matches != 1 || match.kind != incoming.kind || match.conditional != nil ||
			match.releaseDescriptorID != incoming.releaseDescriptorID ||
			!slices.Equal(match.guardIDs, incoming.guardIDs) {
			return false
		}
		binding, found := p.builder.releaseBindingByID[match.releaseBindingID]
		if !found || !ownedStringLeafBindingV20(binding) ||
			binding.DescriptorID != base.DescriptorID ||
			releaseDataflowValuePathV1(binding.ValueID) != incoming.ownerPath {
			return false
		}
		changed = changed || binding.ID != base.ID
	}
	return changed
}

// ownedStringRootOwnerPathV20 reports a direct, undotted local name.
func (b *builder) ownedStringRootOwnerPathV20(path string) bool {
	if b == nil || path == "" || strings.ContainsAny(path, ".$") {
		return false
	}
	_, local := b.fn.Locals[path]
	return local
}

// ownedStringLeafBindingV20 reports a single-token owned String binding with no
// retained drop flags: one String allocation held whole in one slot.
func ownedStringLeafBindingV20(binding ReleaseBindingV1) bool {
	return binding.TypeName == "str" && binding.DescriptorID != "" &&
		len(binding.Tokens) == 1 && len(binding.DropFlags) == 0
}
