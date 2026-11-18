package semantics

// A closure carrier without an owned capture leaf (an Int capture, or no
// capture at all) has no guarded token/live pair. Since V15 such an element is
// admitted as a filled-word-only guarded record when it has at least one value
// word beside the tag (ValueBytes >= 16); a tag-only carrier stays refused by
// the enum layout rule.
func closureCollectionLeaflessCarrierV14(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	if info == nil || info.Kind != TypeEnum || !closureCarrierTypeV12(name) {
		return false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	return supported && len(leaves) == 0
}
