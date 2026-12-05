package plir

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

// CollectionElementStoreV2 binds an indexed write to every transferred leaf.
// Unlike a scalar store, the operation must carry the full element's existing
// release uses. It does not authorize unplanned writes or omit a leaf.
type CollectionElementStoreV2 struct {
	CollectionType    string   `json:"collection_type"`
	DescriptorID      string   `json:"descriptor_id"`
	Stride            uint32   `json:"stride"`
	LeafDescriptorIDs []string `json:"leaf_descriptor_ids"`
	IslandV12         bool     `json:"island_v12,omitempty"`

	RetirementV4 *CollectionOptionalRetirementV4 `json:"retirement_v4,omitempty"`
	RefillV4     *CollectionOptionalRefillV4     `json:"refill_v4,omitempty"`

	// LeaflessV15 marks a checked leafless closure element store. It carries
	// no leaf, no transfer use and no value input
	// (walkCollectionLeaflessPutV15, collectionLeaflessStoreProofV15).
	LeaflessV15 bool `json:"leafless_v15,omitempty"`
}

func (b *builder) recordCollectionElementStoreV2(index *frontend.IndexExpr) {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || index == nil || len(b.ops) == 0 {
		return
	}
	_, layout, ok := b.collectionIndexLayoutV1(index)
	if !ok || len(layout.OwnedLeaves) == 0 {
		return
	}
	for _, leaf := range layout.OwnedLeaves {
		if leaf.IslandV12 {
			// Island transport must carry its dedicated checked fact. The
			// ordinary recorder cannot authorize it from a layout alone.
			return
		}
	}
	typeName := b.typeNameForValuePath(exprPath(index.Base))
	id, err := semantics.OwnedAllocationDescriptorIDV1(typeName)
	if err != nil {
		return
	}
	fact := &CollectionElementStoreV2{
		CollectionType: typeName, DescriptorID: id, Stride: layout.Stride,
	}
	for _, leaf := range layout.OwnedLeaves {
		id, err := semantics.OwnedAllocationDescriptorIDV1(leaf.TypeName)
		if err != nil {
			return
		}
		fact.LeafDescriptorIDs = append(fact.LeafDescriptorIDs, id)
	}
	op := &b.ops[len(b.ops)-1]
	if op.Kind == OpIndexStore {
		op.CollectionElementStoreV2 = fact
	}
}

func collectionElementStoreProofV2(fn Function, op Operation) bool {
	fact := op.CollectionElementStoreV2
	if fact != nil && fact.LeaflessV15 {
		return collectionLeaflessStoreProofV15(op)
	}
	if fact == nil || fact.Stride == 0 || len(fact.LeafDescriptorIDs) == 0 ||
		op.Kind != OpIndexStore || len(op.Outputs) != 0 ||
		len(op.Inputs) != 2+len(fact.LeafDescriptorIDs) ||
		len(op.ReleaseUses) != len(fact.LeafDescriptorIDs) ||
		op.Note != fmt.Sprintf(
			"collection_put stride:%d leaves:%d", fact.Stride, len(fact.LeafDescriptorIDs),
		) {
		return false
	}
	if fact.IslandV12 && !islandCollectionTransportProofV12(fn, op) {
		return false
	}
	id, err := semantics.OwnedAllocationDescriptorIDV1(fact.CollectionType)
	if err != nil || !plirCanonicalCollectionTypeV1(fact.CollectionType) || fact.DescriptorID != id {
		return false
	}
	used := map[string]bool{}
	remainingDescriptors := make(map[string]int, len(fact.LeafDescriptorIDs))
	for _, id := range fact.LeafDescriptorIDs {
		if id == "" {
			return false
		}
		remainingDescriptors[id]++
	}
	for i, use := range op.ReleaseUses {
		if use.Role != ReleaseUseTransfer || used[use.BindingID] ||
			remainingDescriptors[use.DescriptorID] == 0 {
			return false
		}
		remainingDescriptors[use.DescriptorID]--
		used[use.BindingID] = true
		found := false
		for _, binding := range fn.ReleaseBindings {
			if binding.ID == use.BindingID && binding.DescriptorID == use.DescriptorID &&
				releaseOperationValueMatches(binding.ValueID, op.Inputs[i+2]) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func releaseDataflowCollectionElementStoreV2(
	fn Function, binding ReleaseBindingV1, op Operation,
) bool {
	fact := op.CollectionElementStoreV2
	if !collectionElementStoreProofV2(fn, op) || fact.CollectionType != binding.TypeName ||
		fact.DescriptorID != binding.DescriptorID ||
		!releaseOperationValueMatches(binding.ValueID, op.Inputs[0]) {
		return false
	}
	for _, input := range op.Inputs[1:] {
		if releaseOperationValueMatches(binding.ValueID, input) {
			return false
		}
	}
	return true
}

func verifyCollectionElementStoresV2(fn Function) error {
	for position := range fn.Ops {
		op := &fn.Ops[position]
		store := op.CollectionElementStoreV2
		if store == nil {
			continue
		}
		if store.RetirementV4 != nil {
			put, candidate := nominalOptionalRetirementSiteV4(fn)
			if !candidate || put != op {
				return fmt.Errorf("plir verifier: %s has retirement outside its nominal put", fn.Name)
			}
		}
		if store.RefillV4 != nil {
			layout, known := nominalOptionalTakeLayoutForV4(fn.Ops)
			if !known || position != layout.refillAt ||
				fn.Ops[layout.takeAt].CollectionOptionalMoveOutV4 == nil || store.RetirementV4 != nil {
				return fmt.Errorf("plir verifier: %s has refill outside its nominal take corridor", fn.Name)
			}
		}
		if !collectionElementStoreProofV2(fn, *op) {
			return fmt.Errorf("plir verifier: %s malformed collection element store at %s", fn.Name, op.ID)
		}
	}
	return nil
}
