package plir

import (
	"strings"

	"tetra_language/compiler/internal/semantics"
)

// Conditional Island results carry one possible claim per descriptor leaf.
// Their physical discriminants decide which claim is live. Heap leaves inherit
// their allocation tokens; Island leaves never acquire heap authority.
func (b *builder) conditionalIslandResultLeavesV2(
	name, descriptorID string,
) ([]aggregateReleaseLeafV1, bool) {
	if !b.fn.CanonicalAggregateReleaseV1 {
		return nil, false
	}
	leaves, supported := semantics.OwnedReleaseSumLeavesV2(name, b.types)
	if !supported || len(leaves) == 0 {
		return nil, false
	}
	var result []aggregateReleaseLeafV1
	hasIsland := false
	for _, leaf := range leaves {
		hasIsland = hasIsland || leaf.TypeName == "island"
		id := b.islandResultDescriptorLeafV2(descriptorID, leaf.Path, map[string]bool{})
		if id == "" {
			return nil, false
		}
		result = append(result, aggregateReleaseLeafV1{leaf.Path, leaf.TypeName, id})
	}
	// Heap-only sums retain their established composite-root representation.
	return result, hasIsland
}

// Checked value paths use dots; descriptor child segments can themselves be
// an enum case and payload index. Resolve complete segments before descending.
func (b *builder) islandResultDescriptorLeafV2(id, path string, active map[string]bool) string {
	if active[id] {
		return ""
	}
	active[id] = true
	defer delete(active, id)
	for _, descriptor := range b.releasePool.Descriptors {
		if descriptor.ID != id {
			continue
		}
		for _, child := range descriptor.Children {
			if child.Path == path {
				return child.DescriptorID
			}
			if rest, found := strings.CutPrefix(path, child.Path+"."); found {
				if leaf := b.islandResultDescriptorLeafV2(child.DescriptorID, rest, active); leaf != "" {
					return leaf
				}
			}
		}
	}
	return ""
}
