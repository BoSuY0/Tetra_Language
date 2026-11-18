package plir

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func (b *builder) walkClosureAggregateDropV10(stmt *frontend.DropStmt) bool {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || b.frameIsReleaseQuarantinedV1() {
		return false
	}
	root := exprPath(stmt.Value)
	_, proved := semantics.ClosureAggregateLeavesV10(b.typeNameForValuePath(root), b.types)
	if !proved {
		return false
	}
	uses, paths := b.aggregatePathReleaseUsesV1(root)
	for i := range uses {
		uses[i].Role = ReleaseUseDrop
	}
	if len(uses) != 0 {
		b.addOperation(Operation{Kind: OpRelease, Source: sourceString(stmt.At),
			Inputs: paths, ReleaseUses: uses,
			Note: "drop closes the authenticated closure aggregate root"})
	}
	return true
}

func (b *builder) walkClosureAggregateOverwriteV10(stmt *frontend.AssignStmt) bool {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || b.frameIsReleaseQuarantinedV1() {
		return false
	}
	target, named := stmt.Target.(*frontend.IdentExpr)
	if !named || b.isGlobalName(target.Name) || exprPath(stmt.Value) == target.Name {
		return false
	}
	if _, proved := semantics.ClosureAggregateLeavesV10(
		b.typeNameForValuePath(target.Name), b.types); !proved {
		return false
	}
	temporary := fmt.Sprintf("%s$overwrite%d", target.Name, b.opSeq)
	b.walkExpr(stmt.Value, temporary)
	if b.releaseErr != nil {
		return true
	}
	uses, paths := b.aggregatePathReleaseUsesV1(target.Name)
	for i := range uses {
		uses[i].Role = ReleaseUseDrop
	}
	if len(uses) != 0 {
		b.addOperation(Operation{Kind: OpRelease, Source: sourceString(stmt.At),
			Inputs: paths, ReleaseUses: uses,
			Note: "closure aggregate overwrite retires the old root after RHS evaluation"})
	}
	if replacement, born := b.releaseBindingForValue(temporary); born &&
		replacement.TypeName == b.typeNameForValuePath(target.Name) {
		index := b.recordLocalAssignmentPath(target.Name, temporary, stmt.At)
		b.attachLocalMoveReleaseLifecycle(index, temporary, target.Name)
	} else {
		source := exprPath(stmt.Value)
		if source == "" {
			source = temporary
		}
		b.recordLocalAssignmentPath(target.Name, source, stmt.At)
		b.bindAggregatePathAliasesV1(target.Name, source)
	}
	return true
}

// Keep a returned closure-bearing struct as one guarded release root. Every
// possible payload carries its inherited physical token; the field's tag
// selects the live payload. Do not flatten this into unconditional leaf births.
func (b *builder) adoptClosureAggregateResultV10(
	opIndex int, target string, sig semantics.FuncSig,
) bool {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || b.frameIsReleaseQuarantinedV1() ||
		!sig.ReleaseContractLocal || sig.Async || sig.Generic ||
		sig.ReturnOwnership == "borrow" || sig.ReturnReleaseDescriptor == nil ||
		sig.ReturnReleaseDescriptor.Kind != releasecontract.DescriptorRefConcrete {
		return false
	}
	if sig.ThrowsType != "" &&
		(b.fn.ThrowsType != sig.ThrowsType ||
			!semantics.ThrowingClosureFrameProducerV12(sig, b.types)) {
		return false
	}
	if _, proved := semantics.ClosureAggregateLeavesV10(sig.ReturnType, b.types); !proved {
		return false
	}
	if opIndex < 0 || opIndex >= len(b.ops) || b.ops[opIndex].Kind != OpCall ||
		b.ops[opIndex].CallDispatch != CallDispatchDirect ||
		len(b.ops[opIndex].Outputs) != 1 || b.ops[opIndex].Outputs[0] != valueID(ValueLocal, target) {
		return false
	}
	id := sig.ReturnReleaseDescriptor.DescriptorID
	descriptor := releaseDescriptorsInPool(b.releasePool)[id]
	digest, err := releasecontract.ReleaseDescriptorDigestV1(descriptor)
	if err != nil || digest != id || descriptor.Layout.Kind != releasecontract.ReleaseLayoutStruct ||
		descriptor.Action.Kind != releasecontract.ReleaseActionChildren {
		b.setReleaseError("plir: closure aggregate result lacks its exact guarded descriptor")
		return true
	}
	if sig.ThrowsType != "" {
		return b.adoptThrowingClosureFrameResultV12(opIndex, target, sig, descriptor)
	}
	output := b.ops[opIndex].Outputs[0]
	birth := b.ops[opIndex].ID + ":output:0"
	binding := releasecontract.ReleaseBindingV1{
		ID: fmt.Sprintf("binding:%s:%s", b.fn.Name, birth), FunctionID: b.fn.Name,
		ValueID: output, BirthID: birth, TypeName: sig.ReturnType, DescriptorID: id,
		Tokens:    releaseInheritedTokenBindings(b.releasePool, id, "owner-token:"+birth),
		DropFlags: releaseAlwaysSetDropFlags(b.releasePool, id),
	}
	final, err := releasecontract.FinalizeReleaseBindingV1(binding, b.releasePool)
	if err == nil {
		err = b.addCallResultReleaseValues(final, target, b.ops[opIndex])
	}
	if err == nil {
		err = b.registerReleaseBinding(final, target)
	}
	if err != nil {
		b.setReleaseError("plir: closure aggregate result: %v", err)
		return true
	}
	b.appendReleaseBirth(target, final.ID)
	b.ops[opIndex].ReleaseUses = append(b.ops[opIndex].ReleaseUses, ReleaseUseV1{
		Role: ReleaseUseProduce, BindingID: final.ID, DescriptorID: id,
		GuardIDs: releaseDescriptorGuardIDs(b.releasePool, id),
	})
	return true
}
