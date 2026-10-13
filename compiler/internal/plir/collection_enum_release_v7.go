package plir

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

func (b *builder) walkCollectionEnumPutV7(
	stmt *frontend.AssignStmt, index *frontend.IndexExpr,
	layout *semantics.CollectionElementLayoutV1,
) bool {
	if layout.EnumV7 == nil {
		return false
	}
	id, err := semantics.CollectionEnumReleaseDescriptorV7(layout, b.types,
		releaseDescriptorsInPool(b.releasePool))
	if err != nil || !b.fn.ExplicitMemoryRuntimeV2 {
		b.setReleaseError("plir: enum collection put: %v", err)
		return true
	}
	b.walkExpr(stmt.Value, "")
	b.walkExpr(index.Base, "")
	b.walkExpr(index.Index, "")
	name := exprPath(stmt.Value)
	binding, found := b.releaseBindingForValue(name)
	if !found || binding.TypeName != layout.EnumV7.ElementType ||
		binding.DescriptorID != id || len(binding.DropFlags) != 0 {
		b.setReleaseError("plir: enum collection put lacks its exact guarded sum claim")
		return true
	}
	use, found := b.terminalReleaseUseForValue(name, ReleaseUseTransfer, id)
	if !found {
		return true
	}
	root := b.typeNameForValuePath(exprPath(index.Base))
	rootID, err := semantics.OwnedAllocationDescriptorIDV1(root)
	if err != nil {
		b.setReleaseError("plir: enum collection backing claim: %v", err)
		return true
	}
	b.addOperation(Operation{
		Kind: OpIndexStore, Source: sourceString(stmt.At),
		Inputs:      []string{exprPath(index.Base), exprPath(index.Index), binding.ValueID},
		ReleaseUses: []ReleaseUseV1{use},
		Note:        fmt.Sprintf("collection_put stride:%d leaves:%d", layout.Stride, 1),
		CollectionElementStoreV2: &CollectionElementStoreV2{
			CollectionType: root, DescriptorID: rootID, Stride: layout.Stride,
			LeafDescriptorIDs: []string{id},
		},
	})
	return true
}
