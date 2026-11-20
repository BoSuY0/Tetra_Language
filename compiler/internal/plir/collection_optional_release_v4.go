package plir

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func (b *builder) walkCollectionOptionalTakeV4(
	index *frontend.IndexExpr, target string,
	layout *semantics.CollectionElementLayoutV1,
) bool {
	if layout.OptionalV4 == nil || !b.collectionOptionalLocalTakeSourceV4(index, target) {
		return false
	}
	id, err := semantics.CollectionOptionalReleaseDescriptorV4(
		layout, b.types, releaseDescriptorsInPool(b.releasePool),
	)
	if err != nil || !b.fn.ExplicitMemoryRuntimeV2 {
		b.setReleaseError("plir: guarded optional collection take: %v", err)
		return true
	}
	b.walkExpr(index.Base, "")
	b.walkExpr(index.Index, "")
	output := valueID(ValueLocal, target)
	op := b.addOperation(Operation{
		Kind: OpIndexLoad, Source: sourceString(index.At),
		Inputs: []string{exprPath(index.Base), exprPath(index.Index)}, Outputs: []string{output},
		Note: fmt.Sprintf("collection_optional_take_v4 stride:%d", layout.Stride),
	})
	birth := op.ID + ":output:0"
	b.addValue(Value{
		ID: output, Kind: ValueLocal, Type: layout.OptionalV4.ElementType, Source: op.Source,
		Region: "fn:" + b.fn.Name, Borrow: BorrowMove, Escape: EscapeNoEscape,
		Provenance: Provenance{Kind: ProvenanceAllocation, Root: target},
		Lifetime:   Lifetime{Birth: birth, Death: "release", Owner: target},
	})
	binding := releasecontract.ReleaseBindingV1{
		ID: "binding:" + b.fn.Name + ":" + birth, FunctionID: b.fn.Name,
		ValueID: output, BirthID: birth, TypeName: layout.OptionalV4.ElementType, DescriptorID: id,
		Tokens: releaseInheritedTokenBindings(b.releasePool, id, "owner-token:"+birth),
	}
	final, err := releasecontract.FinalizeReleaseBindingV1(binding, b.releasePool)
	if err == nil {
		err = b.addCallResultReleaseValues(final, target, op)
	}
	if err == nil {
		err = b.registerReleaseBinding(final, target)
	}
	if err != nil {
		b.setReleaseError("plir: guarded optional collection binding: %v", err)
		return true
	}
	b.appendReleaseBirth(target, final.ID)
	b.ops[len(b.ops)-1].ReleaseUses = []ReleaseUseV1{{
		Role: ReleaseUseProduce, BindingID: final.ID, DescriptorID: id,
		GuardIDs: releaseDescriptorGuardIDs(b.releasePool, id),
	}}
	if b.collectionTakeExprs == nil {
		b.collectionTakeExprs = map[*frontend.IndexExpr]bool{}
	}
	b.collectionTakeExprs[index] = true
	return true
}

// A hidden if-let scrutinee is an observation. Only a checked declaration of
// a new local can take the guarded claim out of its collection slot.
func (b *builder) collectionOptionalLocalTakeSourceV4(
	index *frontend.IndexExpr, target string,
) bool {
	if b == nil || b.fn.Decl == nil || !b.fn.ExplicitMemoryRuntimeV2 {
		return false
	}
	found := false
	var walk func([]frontend.Stmt)
	walk = func(body []frontend.Stmt) {
		for _, raw := range body {
			switch stmt := raw.(type) {
			case *frontend.LetStmt:
				found = found || stmt.Name == target && stmt.Value == index
			case *frontend.WhileStmt:
				walk(stmt.Body)
			case *frontend.IfStmt:
				walk(stmt.Then)
				walk(stmt.Else)
			case *frontend.IfLetStmt:
				walk(stmt.Then)
				walk(stmt.Else)
			}
		}
	}
	walk(b.fn.Decl.Body)
	return found
}

func (b *builder) walkCollectionOptionalPutV4(
	stmt *frontend.AssignStmt, index *frontend.IndexExpr,
	layout *semantics.CollectionElementLayoutV1,
) bool {
	if layout.OptionalV4 == nil {
		return false
	}
	id, err := semantics.CollectionOptionalReleaseDescriptorV4(
		layout, b.types, releaseDescriptorsInPool(b.releasePool),
	)
	if err != nil || !b.fn.ExplicitMemoryRuntimeV2 {
		b.setReleaseError("plir: guarded optional collection put: %v", err)
		return true
	}
	b.walkExpr(stmt.Value, "")
	b.walkExpr(index.Base, "")
	b.walkExpr(index.Index, "")
	name := exprPath(stmt.Value)
	binding, found := b.releaseBindingForValue(name)
	if !found || binding.TypeName != layout.OptionalV4.ElementType ||
		binding.DescriptorID != id || len(binding.DropFlags) != 0 {
		b.setReleaseError("plir: guarded optional collection put lacks exact sum claim")
		return true
	}
	use, found := b.terminalReleaseUseForValue(name, ReleaseUseTransfer, id)
	if !found {
		return true
	}
	collectionType := b.typeNameForValuePath(exprPath(index.Base))
	collectionID, err := semantics.OwnedAllocationDescriptorIDV1(collectionType)
	if err != nil {
		b.setReleaseError("plir: guarded optional collection root: %v", err)
		return true
	}
	b.addOperation(Operation{
		Kind: OpIndexStore, Source: sourceString(stmt.At),
		Inputs:      []string{exprPath(index.Base), exprPath(index.Index), binding.ValueID},
		ReleaseUses: []ReleaseUseV1{use},
		Note:        fmt.Sprintf("collection_put stride:%d leaves:%d", layout.Stride, 1),
		CollectionElementStoreV2: &CollectionElementStoreV2{
			CollectionType: collectionType, DescriptorID: collectionID, Stride: layout.Stride,
			LeafDescriptorIDs: []string{id},
		},
	})
	return true
}

// The guarded store already carries its whole sum descriptor. Do not replace
// it with the legacy flat-leaf marker after the collection walk returns.
func (b *builder) recordCollectionElementStoreIfUnmarkedV4(index *frontend.IndexExpr) {
	if len(b.ops) != 0 && b.ops[len(b.ops)-1].CollectionElementStoreV2 == nil {
		b.recordCollectionElementStoreV2(index)
	}
}

// A collection transfer needs a slot claim even when the value is absent.
// A direct payload birth uses the existing optional root generation contract.
func (b *builder) walkCollectionOptionalLocalV4(stmt *frontend.LetStmt) bool {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || b.releaseLifecycleQuarantinedV1() {
		return false
	}
	info := b.types[b.typeNameForValuePath(stmt.Name)]
	if info == nil || info.Kind != semantics.TypeOptional {
		return false
	}
	layout := info.CollectionValue
	shape, nominal := semantics.NominalOptionalCollectionSourceV4(
		b.fn.Decl, b.types, b.fn.Module, b.fn.Imports,
	)
	nominal = nominal && (shape.Present == stmt || shape.Second == stmt) &&
		info.Name == shape.OptionalType
	if nominal {
		root := b.types[b.typeNameForValuePath(shape.Root.Name)]
		if !semantics.IsNominalOptionalCollectionV4(root) || root.Kind != semantics.TypeSlice ||
			root.Name != shape.CollectionType || root.ElemType != info.Name {
			b.setReleaseError("plir: guarded nominal optional lacks its checked collection root")
			return true
		}
		layout = root.CollectionElement
	} else if layout == nil || layout.OptionalV4 == nil ||
		!b.collectionOptionalPutSourceV4(stmt.Name, b.fn.Decl.Body) {
		return false
	}
	id, err := semantics.CollectionOptionalReleaseDescriptorV4(
		layout, b.types, releaseDescriptorsInPool(b.releasePool),
	)
	if err != nil {
		b.setReleaseError("plir: guarded optional collection local: %v", err)
		return true
	}
	if _, none := stmt.Value.(*frontend.NoneLitExpr); none {
		index := len(b.ops)
		b.addOperation(Operation{
			Kind: OpAssign, Source: sourceString(stmt.At), Inputs: []string{"none"},
			Outputs: []string{stmt.Name}, Note: optionalRootEmptySlotV2,
		})
		b.produceOptionalRootSlotV2(index, stmt.Name, id)
		return true
	}
	if nominal {
		temporary := fmt.Sprintf("%s$overwrite%d", stmt.Name, b.opSeq)
		b.walkExpr(stmt.Value, temporary)
		input := temporary + ".value." + shape.Member
		payload, live := b.releaseBindingForValue(input)
		if !live || payload.TypeName != "[]u8" || payload.ValueID != valueID(ValueLocal, input) {
			b.setReleaseError("plir: guarded nominal optional lacks its exact member birth")
			return true
		}
		transfer, found := b.terminalReleaseUseForValue(input, ReleaseUseTransfer, payload.DescriptorID)
		if found {
			index := b.recordLocalAssignmentPath(stmt.Name, input, stmt.At)
			b.ops[index].Note = optionalRootNominalMemberV4
			b.ops[index].ReleaseUses = []ReleaseUseV1{transfer}
			b.produceOptionalRootSlotV2(index, stmt.Name, id)
		}
		return true
	}
	call, direct := stmt.Value.(*frontend.CallExpr)
	if !direct {
		return false
	}
	sig, found := b.funcSigForReleaseCall(call, call.Name)
	if !found || sig.ReturnType != info.ElemType || sig.ReturnOwnership == "borrow" ||
		sig.ThrowsType != "" {
		return false
	}
	temporary := fmt.Sprintf("%s$overwrite%d", stmt.Name, b.opSeq)
	b.walkExpr(stmt.Value, temporary)
	input := temporary + ".value"
	payload, live := b.releaseBindingForValue(input)
	if !live || payload.TypeName != info.ElemType {
		b.setReleaseError("plir: guarded optional collection local lacks exact payload birth")
		return true
	}
	transfer, found := b.terminalReleaseUseForValue(input, ReleaseUseTransfer, payload.DescriptorID)
	if !found {
		return true
	}
	index := b.recordLocalAssignmentPath(stmt.Name, input, stmt.At)
	b.ops[index].Note = optionalRootInitialPayloadV4
	b.ops[index].ReleaseUses = []ReleaseUseV1{transfer}
	b.produceOptionalRootSlotV2(index, stmt.Name, id)
	return true
}

func (b *builder) collectionOptionalPutSourceV4(name string, body []frontend.Stmt) bool {
	for _, raw := range body {
		switch stmt := raw.(type) {
		case *frontend.AssignStmt:
			index, indexed := stmt.Target.(*frontend.IndexExpr)
			if exprPath(stmt.Value) == name && indexed {
				_, layout, ok := b.collectionIndexLayoutV1(index)
				if ok && layout.OptionalV4 != nil {
					return true
				}
			}
		case *frontend.WhileStmt:
			if b.collectionOptionalPutSourceV4(name, stmt.Body) {
				return true
			}
		case *frontend.IfStmt:
			if b.collectionOptionalPutSourceV4(name, stmt.Then) ||
				b.collectionOptionalPutSourceV4(name, stmt.Else) {
				return true
			}
		case *frontend.IfLetStmt:
			if b.collectionOptionalPutSourceV4(name, stmt.Then) ||
				b.collectionOptionalPutSourceV4(name, stmt.Else) {
				return true
			}
		}
	}
	return false
}
