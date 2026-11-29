package plir

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

// A leafless closure element owns no leaf. Its put, read and take move only
// value words; the guarded record keeps the filled-word state checks, and the
// backing release frees the allocation without an element walk.
func (b *builder) collectionLeaflessClosureLayoutV15(
	element string, layout *semantics.CollectionElementLayoutV1,
) bool {
	return b != nil && b.fn.ExplicitMemoryRuntimeV2 &&
		semantics.CollectionLeaflessClosureLayoutV15(element, layout, b.types)
}

// collectionLeaflessIndexV15 returns the collection type, its root descriptor
// and the element stride when index addresses a checked leafless closure
// collection.
func (b *builder) collectionLeaflessIndexV15(
	index *frontend.IndexExpr,
) (string, string, uint32, bool) {
	if b == nil || index == nil {
		return "", "", 0, false
	}
	element, layout, ok := b.collectionIndexLayoutV1(index)
	if !ok || len(layout.OwnedLeaves) != 0 || layout.Stride == 0 ||
		!b.collectionLeaflessClosureLayoutV15(element, layout) {
		return "", "", 0, false
	}
	typeName := b.typeNameForValuePath(exprPath(index.Base))
	id, err := semantics.OwnedAllocationDescriptorIDV1(typeName)
	if err != nil || !plirCanonicalCollectionTypeV1(typeName) {
		return "", "", 0, false
	}
	return typeName, id, layout.Stride, true
}

// walkCollectionLeaflessPutV15 walks `values[i] = element` for a checked
// leafless closure element exactly like a plain index store (value, base,
// index, bounds proof use) and marks the store. The release dataflow then
// accepts the collection owner as the store base on every path, including a
// function that exits early after the put. The marker moves no owner: the
// store keeps two inputs and no release use.
func (b *builder) walkCollectionLeaflessPutV15(
	stmt *frontend.AssignStmt, index *frontend.IndexExpr,
) bool {
	if b == nil || stmt == nil || index == nil || stmt.Target != index {
		return false
	}
	typeName, id, stride, ok := b.collectionLeaflessIndexV15(index)
	if !ok {
		return false
	}
	b.walkExpr(stmt.Value, "")
	b.walkExpr(index.Base, "")
	b.walkExpr(index.Index, "")
	op := b.addOperation(Operation{
		Kind:   OpIndexStore,
		Source: sourceString(stmt.At),
		Inputs: []string{exprPath(index.Base), exprPath(index.Index)},
		CollectionElementStoreV2: &CollectionElementStoreV2{
			CollectionType: typeName, DescriptorID: id, Stride: stride, LeaflessV15: true,
		},
	})
	if proof, ok := b.activeProofForIndex(index); ok && proofUseAllowedForIndexStore(proof.ID) {
		b.proofUses = append(b.proofUses, ProofUse{
			ProofID: proof.ID,
			Block:   op.Block,
			OpID:    op.ID,
			UseKind: "bounds_check",
			Source:  sourceString(stmt.At),
		})
	}
	return true
}

// collectionLeaflessReadV15 marks a read or a take of a leafless closure
// element. Neither has an owner to produce, so the ordinary read successor
// (no token, no release use) describes both exactly.
func (b *builder) collectionLeaflessReadV15(index *frontend.IndexExpr) *CollectionElementReadV2 {
	typeName, id, _, ok := b.collectionLeaflessIndexV15(index)
	if !ok {
		return nil
	}
	return &CollectionElementReadV2{CollectionType: typeName, DescriptorID: id}
}

// collectionLeaflessStoreProofV15 admits only the exact leafless store shape:
// base and index inputs, no output, no release use, no leaf and no note. It
// cannot authorize a transfer, an island leaf or a value input.
func collectionLeaflessStoreProofV15(op Operation) bool {
	fact := op.CollectionElementStoreV2
	if fact == nil || !fact.LeaflessV15 || fact.IslandV12 || fact.Stride == 0 ||
		len(fact.LeafDescriptorIDs) != 0 || op.Kind != OpIndexStore ||
		len(op.Inputs) != 2 || len(op.Outputs) != 0 || len(op.ReleaseUses) != 0 ||
		op.Note != "" {
		return false
	}
	id, err := semantics.OwnedAllocationDescriptorIDV1(fact.CollectionType)
	return err == nil && plirCanonicalCollectionTypeV1(fact.CollectionType) &&
		fact.DescriptorID == id
}
