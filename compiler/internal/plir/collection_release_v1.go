package plir

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func (b *builder) recordCollectionMakeV1(
	call *frontend.CallExpr,
	targetName string,
) {
	if b == nil || call == nil || len(call.TypeArgs) != 1 {
		b.setReleaseError("plir: malformed collection_new call")
		return
	}
	elemType := call.TypeArgs[0].Name
	collectionType := "[]" + elemType
	if call.ResolvedType != "" {
		collectionType = call.ResolvedType
	}
	info := b.types[collectionType]
	layout, wideScalar := collectionWideScalarLayoutV12(info, elemType)
	if !wideScalar && info != nil {
		layout = info.CollectionElement
	}
	if layout == nil || len(layout.OwnedLeaves) == 0 && !wideScalar &&
		!b.collectionLeaflessClosureLayoutV15(elemType, layout) {
		b.setReleaseError("plir: collection_new has no checked owned element layout")
		return
	}
	if targetName == "" {
		targetName = b.syntheticTargetName("alloc", call)
	}
	opIndex := len(b.ops)
	b.recordMakeSliceCall("core.collection_new", elemType, call, targetName)
	if opIndex >= len(b.ops) {
		b.setReleaseError("plir: collection_new emitted no allocation intent")
		return
	}
	output := valueID(ValueAllocIntent, targetName)
	value, ok := b.values[output]
	if !ok || value.Alloc == nil {
		b.setReleaseError("plir: collection_new emitted no allocation value")
		return
	}
	value.Alloc.ElementSize = int(layout.Stride)
	value.Alloc.Builtin = "core.collection_new"
	b.values[output] = value
	b.ops[opIndex].Note = fmt.Sprintf(
		"collection_new<%s> stride:%d token_table:%d",
		elemType,
		layout.Stride,
		len(layout.OwnedLeaves),
	)
	descriptorID, err := semantics.OwnedAllocationDescriptorIDV1(collectionType)
	if err != nil {
		b.setReleaseError("plir: collection_new descriptor: %v", err)
		return
	}
	birthID := fmt.Sprintf("%s:output:0", b.ops[opIndex].ID)
	binding := releasecontract.ReleaseBindingV1{
		ID:           fmt.Sprintf("binding:%s:%s", b.fn.Name, birthID),
		FunctionID:   b.fn.Name,
		ValueID:      output,
		BirthID:      birthID,
		TypeName:     collectionType,
		DescriptorID: descriptorID,
		Tokens: releaseAllocationIntentTokenBindings(
			b.releasePool,
			descriptorID,
			"owner-token:"+birthID,
			output,
		),
		DropFlags: releaseAlwaysSetDropFlags(b.releasePool, descriptorID),
	}
	finalized, err := releasecontract.FinalizeReleaseBindingV1(binding, b.releasePool)
	if err == nil {
		err = b.addCallResultReleaseValues(finalized, targetName, b.ops[opIndex])
	}
	if err == nil {
		err = b.registerReleaseBinding(finalized, targetName)
	}
	if err != nil {
		b.setReleaseError("plir: collection_new release binding: %v", err)
		return
	}
	b.appendReleaseBirth(targetName, finalized.ID)
	b.ops[opIndex].ReleaseUses = append(b.ops[opIndex].ReleaseUses, ReleaseUseV1{
		Role:         ReleaseUseProduce,
		BindingID:    finalized.ID,
		DescriptorID: finalized.DescriptorID,
	})
}

func (b *builder) walkCollectionTakeV1(
	index *frontend.IndexExpr,
	targetName string,
) bool {
	if b == nil || index == nil || targetName == "" ||
		b.releaseLifecycleQuarantinedV1() {
		return false
	}
	if targetName == "$return" &&
		semantics.CheckedManagedBackingRead(b.fn, b.funcs[b.fn.Name], index, b.types) {
		return false
	}
	_, layout, ok := b.collectionIndexLayoutV1(index)
	if !ok || len(layout.OwnedLeaves) == 0 {
		return false
	}
	if b.walkIslandCollectionTakeV12(index, targetName, layout) {
		return true
	}
	if layout.OptionalV4 != nil {
		return b.walkCollectionOptionalTakeV4(index, targetName, layout)
	}
	if layout.EnumV7 != nil {
		return b.walkCollectionEnumTakeV8(index, targetName, layout)
	}
	b.walkExpr(index.Base, "")
	b.walkExpr(index.Index, "")
	outputs := make([]string, 0, len(layout.OwnedLeaves))
	paths := make([]string, 0, len(layout.OwnedLeaves))
	for _, leaf := range layout.OwnedLeaves {
		path := targetName
		if leaf.Path != "" {
			path += "." + leaf.Path
		}
		paths = append(paths, path)
		outputs = append(outputs, valueID(ValueLocal, path))
	}
	op := b.addOperation(Operation{
		Kind:    OpIndexLoad,
		Source:  sourceString(index.At),
		Inputs:  []string{exprPath(index.Base), exprPath(index.Index)},
		Outputs: outputs,
		Note: fmt.Sprintf(
			"collection_take stride:%d leaves:%d",
			layout.Stride,
			len(layout.OwnedLeaves),
		),
	})
	opIndex := len(b.ops) - 1
	for ordinal, leaf := range layout.OwnedLeaves {
		descriptorID, err := semantics.OwnedAllocationDescriptorIDV1(leaf.TypeName)
		if err != nil {
			b.setReleaseError("plir: collection take descriptor: %v", err)
			return true
		}
		birthID := fmt.Sprintf("%s:output:%d", op.ID, ordinal)
		b.addValue(Value{
			ID:         outputs[ordinal],
			Kind:       ValueLocal,
			Type:       leaf.TypeName,
			Source:     op.Source,
			Region:     "fn:" + b.fn.Name,
			Provenance: Provenance{Kind: ProvenanceAllocation, Root: paths[ordinal]},
			Lifetime: Lifetime{
				Birth: birthID,
				Death: "release",
				Owner: paths[ordinal],
			},
			Borrow: BorrowMove,
			Escape: EscapeNoEscape,
		})
		binding := releasecontract.ReleaseBindingV1{
			ID:           fmt.Sprintf("binding:%s:%s", b.fn.Name, birthID),
			FunctionID:   b.fn.Name,
			ValueID:      outputs[ordinal],
			BirthID:      birthID,
			TypeName:     leaf.TypeName,
			DescriptorID: descriptorID,
			Tokens: releaseInheritedTokenBindings(
				b.releasePool,
				descriptorID,
				"owner-token:"+birthID,
			),
			DropFlags: releaseAlwaysSetDropFlags(b.releasePool, descriptorID),
		}
		finalized, finalizeErr := releasecontract.FinalizeReleaseBindingV1(
			binding,
			b.releasePool,
		)
		if finalizeErr == nil {
			finalizeErr = b.addCallResultReleaseValues(finalized, paths[ordinal], op)
		}
		if finalizeErr == nil {
			finalizeErr = b.registerReleaseBinding(finalized, paths[ordinal])
		}
		if finalizeErr != nil {
			b.setReleaseError("plir: collection take release binding: %v", finalizeErr)
			return true
		}
		b.appendReleaseBirth(paths[ordinal], finalized.ID)
		b.ops[opIndex].ReleaseUses = append(b.ops[opIndex].ReleaseUses, ReleaseUseV1{
			Role:         ReleaseUseProduce,
			BindingID:    finalized.ID,
			DescriptorID: finalized.DescriptorID,
		})
	}
	if b.collectionTakeExprs == nil {
		b.collectionTakeExprs = make(map[*frontend.IndexExpr]bool)
	}
	b.collectionTakeExprs[index] = true
	if proof, found := b.activeProofForIndex(index); found {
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

func (b *builder) walkCollectionPutV1(stmt *frontend.AssignStmt) bool {
	if b == nil || stmt == nil || b.releaseLifecycleQuarantinedV1() {
		return false
	}
	index, ok := stmt.Target.(*frontend.IndexExpr)
	if !ok {
		return false
	}
	_, layout, ok := b.collectionIndexLayoutV1(index)
	if ok && len(layout.OwnedLeaves) == 0 && b.walkCollectionLeaflessPutV15(stmt, index) {
		return true
	}
	if !ok || len(layout.OwnedLeaves) == 0 {
		return false
	}
	if b.walkIslandCollectionPutV12(stmt, index, layout) {
		return true
	}
	if b.walkClosureCollectionRecordLeafPutV12(stmt, index, layout) ||
		b.walkCollectionEnumPutV7(stmt, index, layout) ||
		b.walkCollectionOptionalPutV4(stmt, index, layout) {
		return true
	}
	b.walkExpr(stmt.Value, "")
	b.walkExpr(index.Base, "")
	b.walkExpr(index.Index, "")
	uses, values := b.aggregatePathReleaseUsesV1(exprPath(stmt.Value))
	op := b.addOperation(Operation{
		Kind:   OpIndexStore,
		Source: sourceString(stmt.At),
		Inputs: append(
			[]string{exprPath(index.Base), exprPath(index.Index)},
			values...,
		),
		ReleaseUses: uses,
		Note: fmt.Sprintf(
			"collection_put stride:%d leaves:%d",
			layout.Stride,
			len(layout.OwnedLeaves),
		),
	})
	if len(uses) != len(layout.OwnedLeaves) {
		b.setReleaseError(
			"plir: collection put transfers %d owned leaves, want %d",
			len(uses),
			len(layout.OwnedLeaves),
		)
		return true
	}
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

func (b *builder) collectionIndexLayoutV1(
	index *frontend.IndexExpr,
) (string, *semantics.CollectionElementLayoutV1, bool) {
	if b == nil || index == nil {
		return "", nil, false
	}
	baseType := b.typeNameForValuePath(exprPath(index.Base))
	info := b.types[baseType]
	if info == nil ||
		(info.Kind != semantics.TypeSlice && info.Kind != semantics.TypeArray) ||
		info.CollectionElement == nil {
		return "", nil, false
	}
	return info.ElemType, info.CollectionElement, true
}

func plirCanonicalCollectionTypeV1(typeName string) bool {
	return strings.HasPrefix(typeName, "[]")
}
