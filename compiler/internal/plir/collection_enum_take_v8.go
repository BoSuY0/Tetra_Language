package plir

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func (b *builder) walkCollectionEnumTakeV8(
	index *frontend.IndexExpr, target string, layout *semantics.CollectionElementLayoutV1,
) bool {
	if layout.EnumV7 == nil || !b.collectionOptionalLocalTakeSourceV4(index, target) {
		return false
	}
	id, err := semantics.CollectionEnumReleaseDescriptorV7(layout, b.types,
		releaseDescriptorsInPool(b.releasePool))
	if err != nil || !b.fn.ExplicitMemoryRuntimeV2 {
		b.setReleaseError("plir: guarded enum collection take: %v", err)
		return true
	}
	b.walkExpr(index.Base, "")
	b.walkExpr(index.Index, "")
	output := valueID(ValueLocal, target)
	op := b.addOperation(Operation{
		Kind: OpIndexLoad, Source: sourceString(index.At),
		Inputs: []string{exprPath(index.Base), exprPath(index.Index)}, Outputs: []string{output},
		Note: fmt.Sprintf("collection_enum_take_v8 stride:%d", layout.Stride),
	})
	birth := op.ID + ":output:0"
	b.addValue(Value{
		ID: output, Kind: ValueLocal, Type: layout.EnumV7.ElementType, Source: op.Source,
		Region: "fn:" + b.fn.Name, Borrow: BorrowMove, Escape: EscapeNoEscape,
		Provenance: Provenance{Kind: ProvenanceAllocation, Root: target},
		Lifetime:   Lifetime{Birth: birth, Death: "release", Owner: target},
	})
	binding := releasecontract.ReleaseBindingV1{
		ID: "binding:" + b.fn.Name + ":" + birth, FunctionID: b.fn.Name,
		ValueID: output, BirthID: birth, TypeName: layout.EnumV7.ElementType, DescriptorID: id,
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
		b.setReleaseError("plir: guarded enum collection binding: %v", err)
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
