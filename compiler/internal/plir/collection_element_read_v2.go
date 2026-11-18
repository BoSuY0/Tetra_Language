package plir

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

// CollectionElementReadV2 records a checked, non-moving element observation.
// It grants no element token or release binding. Takes and puts must retain
// their existing produce and transfer uses instead.
type CollectionElementReadV2 struct {
	CollectionType string `json:"collection_type"`
	DescriptorID   string `json:"descriptor_id"`
}

func (b *builder) collectionElementReadV2(index *frontend.IndexExpr) *CollectionElementReadV2 {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || index == nil {
		return nil
	}
	_, layout, ok := b.collectionIndexLayoutV1(index)
	if !ok {
		return nil
	}
	if len(layout.OwnedLeaves) == 0 {
		return b.collectionLeaflessReadV15(index)
	}
	typeName := b.typeNameForValuePath(exprPath(index.Base))
	id, err := semantics.OwnedAllocationDescriptorIDV1(typeName)
	if err != nil {
		return nil
	}
	return &CollectionElementReadV2{CollectionType: typeName, DescriptorID: id}
}

// releaseDataflowCollectionElementReadV2 admits only the read successor.
// The original scalar-only check still handles every unmarked operation.
// A marker cannot admit a write, a produced owner, an owner as an index, or
// another collection's descriptor.
func releaseDataflowCollectionElementReadV2(binding ReleaseBindingV1, op Operation) bool {
	fact := op.CollectionElementReadV2
	if fact == nil || op.Kind != OpIndexLoad || len(op.Inputs) != 2 ||
		len(op.Outputs) != 0 || len(op.ReleaseUses) != 0 ||
		!releaseOperationValueMatches(binding.ValueID, op.Inputs[0]) ||
		releaseOperationValueMatches(binding.ValueID, op.Inputs[1]) ||
		!plirCanonicalCollectionTypeV1(binding.TypeName) ||
		fact.CollectionType != binding.TypeName || fact.DescriptorID != binding.DescriptorID {
		return false
	}
	id, err := semantics.OwnedAllocationDescriptorIDV1(binding.TypeName)
	return err == nil && fact.DescriptorID == id
}

func verifyCollectionElementReadsV2(fn Function) error {
	for position := range fn.Ops {
		fact := fn.Ops[position].CollectionElementReadV2
		if fact == nil {
			continue
		}
		op := fn.Ops[position]
		id, err := semantics.OwnedAllocationDescriptorIDV1(fact.CollectionType)
		if err != nil || !plirCanonicalCollectionTypeV1(fact.CollectionType) ||
			fact.DescriptorID != id || op.Kind != OpIndexLoad || len(op.Inputs) != 2 ||
			len(op.Outputs) != 0 || len(op.ReleaseUses) != 0 || op.Note != "" {
			return fmt.Errorf("plir verifier: %s malformed collection element read at %s", fn.Name, op.ID)
		}
	}
	return nil
}
