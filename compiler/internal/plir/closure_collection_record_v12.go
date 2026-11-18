package plir

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func closureCollectionRecordLayoutV12(layout *semantics.CollectionElementLayoutV1) bool {
	return layout != nil && layout.EnumV7 != nil && len(layout.EnumV7.Cases) == 0 &&
		len(layout.EnumV7.ValuesV10) != 0 && len(layout.EnumV7.TagsV10) != 0 &&
		len(layout.EnumV7.Leaves) == len(layout.OwnedLeaves) && len(layout.OwnedLeaves) != 0
}

// A record that contains an erased closure does not have a whole-record claim
// until it is taken from collection storage. Its named fields still alias the
// exact allocation claims used to construct it. Move every physical guarded
// leaf in layout order; a missing or inactive alternative remains refused.
func (b *builder) walkClosureCollectionRecordLeafPutV12(
	stmt *frontend.AssignStmt,
	index *frontend.IndexExpr,
	layout *semantics.CollectionElementLayoutV1,
) bool {
	if b == nil || stmt == nil || index == nil || !closureCollectionRecordLayoutV12(layout) {
		return false
	}
	source, named := stmt.Value.(*frontend.IdentExpr)
	if !named || b.typeNameForValuePath(source.Name) != layout.EnumV7.ElementType {
		return false
	}
	recordID, err := semantics.CollectionEnumReleaseDescriptorV7(
		layout,
		b.types,
		releaseDescriptorsInPool(b.releasePool),
	)
	if err != nil || !b.fn.ExplicitMemoryRuntimeV2 {
		b.setReleaseError("plir: closure collection record put: %v", err)
		return true
	}
	if whole, found := b.releaseBindingForValue(source.Name); found &&
		whole.TypeName == layout.EnumV7.ElementType && whole.DescriptorID == recordID &&
		len(whole.DropFlags) == 0 {
		return false
	}

	type leafClaim struct {
		path       string
		binding    releasecontract.ReleaseBindingV1
		descriptor string
	}
	claims := make([]leafClaim, 0, len(layout.OwnedLeaves))
	used := make(map[string]bool, len(layout.OwnedLeaves))
	for _, leaf := range layout.OwnedLeaves {
		path := source.Name
		if leaf.Path != "" {
			path += "." + leaf.Path
		}
		binding, found := b.releaseBindingForValue(path)
		leafID, leafErr := semantics.OwnedAllocationDescriptorIDV1(leaf.TypeName)
		if !found || leafErr != nil || used[binding.ID] || binding.TypeName != leaf.TypeName ||
			binding.DescriptorID != leafID || len(binding.Tokens) != 1 ||
			binding.Tokens[0].LeafPath != "" || len(binding.DropFlags) != 0 {
			b.setReleaseError(
				"plir: closure collection record put lacks exact active leaf at %s",
				path,
			)
			return true
		}
		used[binding.ID] = true
		claims = append(claims, leafClaim{path: path, binding: binding, descriptor: leafID})
	}

	b.walkExpr(stmt.Value, "")
	b.walkExpr(index.Base, "")
	b.walkExpr(index.Index, "")
	uses := make([]ReleaseUseV1, 0, len(claims))
	inputs := make([]string, 0, 2+len(claims))
	inputs = append(inputs, exprPath(index.Base), exprPath(index.Index))
	leafIDs := make([]string, 0, len(claims))
	for _, claim := range claims {
		use, live := b.terminalReleaseUseForValue(
			claim.path,
			ReleaseUseTransfer,
			claim.descriptor,
		)
		if !live {
			return true
		}
		uses = append(uses, use)
		inputs = append(inputs, claim.binding.ValueID)
		leafIDs = append(leafIDs, claim.descriptor)
	}
	collectionType := b.typeNameForValuePath(exprPath(index.Base))
	collectionID, err := semantics.OwnedAllocationDescriptorIDV1(collectionType)
	if err != nil {
		b.setReleaseError("plir: closure collection record backing claim: %v", err)
		return true
	}
	op := b.addOperation(Operation{
		Kind:        OpIndexStore,
		Source:      sourceString(stmt.At),
		Inputs:      inputs,
		ReleaseUses: uses,
		Note: fmt.Sprintf(
			"collection_put stride:%d leaves:%d",
			layout.Stride,
			len(layout.OwnedLeaves),
		),
		CollectionElementStoreV2: &CollectionElementStoreV2{
			CollectionType:    collectionType,
			DescriptorID:      collectionID,
			Stride:            layout.Stride,
			LeafDescriptorIDs: leafIDs,
		},
	})
	if proof, found := b.activeProofForIndex(index); found &&
		proofUseAllowedForIndexStore(proof.ID) {
		b.proofUses = append(b.proofUses, ProofUse{
			ProofID: proof.ID,
			Block:   op.Block,
			OpID:    op.ID,
			UseKind: "bounds_check",
			Source:  op.Source,
		})
	}
	return true
}
