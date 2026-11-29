package plir

import "strings"

// conditionalOwnedSliceSuccessorV12 proves that every path reaching an if
// join still owns the same direct local slot. Some paths can hold the incoming
// generation and other paths can hold a fresh overwrite generation. The
// release bindings remain distinct, but lowering stores all generations in the
// same value and token locals.
func (p *cleanupPlanBuilder) conditionalOwnedSliceSuccessorV12(
	incoming cleanupPlanItem,
	arms []cleanupPlanState,
) bool {
	if p == nil || p.builder == nil || !p.builder.fn.ExplicitMemoryRuntimeV2 ||
		len(p.loops) != 0 || len(arms) < 2 || incoming.ownerPath == "" ||
		strings.Contains(incoming.ownerPath, ".") || len(incoming.guardIDs) != 0 ||
		incoming.conditional != nil {
		return false
	}
	base, ok := p.builder.releaseBindingByID[incoming.releaseBindingID]
	if !ok || !plirOwnedAllocationSliceType(base.TypeName) ||
		base.DescriptorID == "" || len(base.DropFlags) != 0 {
		return false
	}
	changed := false
	for _, arm := range arms {
		match := cleanupPlanItem{}
		matches := 0
		for _, candidate := range arm.owners {
			if candidate.ownerPath == incoming.ownerPath {
				match = candidate
				matches++
			}
		}
		if matches != 1 || len(match.guardIDs) != 0 || match.conditional != nil {
			return false
		}
		binding, found := p.builder.releaseBindingByID[match.releaseBindingID]
		_, owner, direct := strings.Cut(binding.ValueID, ":")
		if !found || !direct || owner != incoming.ownerPath ||
			binding.TypeName != base.TypeName || binding.DescriptorID != base.DescriptorID ||
			len(binding.DropFlags) != 0 {
			return false
		}
		changed = changed || binding.ID != base.ID
	}
	return changed
}
