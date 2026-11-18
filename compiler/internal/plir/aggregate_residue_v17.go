package plir

import (
	"slices"
	"strings"

	"tetra_language/compiler/internal/semantics"
)

// guardedSumBranchSuccessorV17 proves that every path reaching an if join
// still owns one generation of the same direct enum local. A path that
// overwrote the local holds the overwrite's generation, the others hold the
// incoming one; the overwrite already released the incoming generation on
// its own path. All generations live in the one local slot and share its
// guarded descriptor, so one guarded release at the join's cleanup reads the
// current discriminant and closes whichever generation reached it. The
// release dataflow verifier still checks the binding group on every path.
func (p *cleanupPlanBuilder) guardedSumBranchSuccessorV17(
	incoming cleanupPlanItem, arms []cleanupPlanState,
) bool {
	if strings.Contains(incoming.ownerPath, ".") {
		return p.structLeafBranchSuccessorV18(incoming, arms)
	}
	if len(incoming.guardIDs) == 0 {
		return p.ownedStringRootBranchSuccessorV20(incoming, arms)
	}
	if p == nil || p.builder == nil || !p.builder.fn.CanonicalAggregateReleaseV1 ||
		len(p.loops) != 0 || len(arms) < 2 || incoming.ownerPath == "" ||
		incoming.conditional != nil {
		return false
	}
	base, ok := p.builder.releaseBindingByID[incoming.releaseBindingID]
	if !ok || base.DescriptorID == "" || len(base.DropFlags) != 0 ||
		base.ValueID != valueID(ValueLocal, incoming.ownerPath) ||
		!guardedSumLocalTypeV17(base.TypeName, p.builder.types) {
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
		if !found || binding.ValueID != base.ValueID || binding.TypeName != base.TypeName ||
			binding.DescriptorID != base.DescriptorID || len(binding.DropFlags) != 0 {
			return false
		}
		changed = changed || binding.ID != base.ID
	}
	return changed
}

// guardedSumLocalTypeV17 reports a user enum whose cases carry owned leaves.
func guardedSumLocalTypeV17(name string, types map[string]*semantics.TypeInfo) bool {
	info := types[name]
	return info != nil && info.Kind == semantics.TypeEnum
}
