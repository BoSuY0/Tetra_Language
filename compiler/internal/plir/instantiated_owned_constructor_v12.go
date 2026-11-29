package plir

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

type ownedCtorCallProofV12 struct {
	semantics.InstantiatedOwnedConstructorCallProofV12
}

func collectInstantiatedOwnedConstructorCallsV12(
	checked *semantics.CheckedProgram,
) map[string]ownedCtorCallProofV12 {
	proofs := map[string]ownedCtorCallProofV12{}
	if checked == nil {
		return proofs
	}
	for _, fn := range checked.Funcs {
		proof, exact := semantics.CheckedInstantiatedOwnedConstructorCallV12(
			fn, checked,
		)
		if exact {
			proofs[fn.Name] = ownedCtorCallProofV12{proof}
		}
	}
	return proofs
}

// adoptInstantiatedOwnedConstructorResultV12 materializes the one allocation
// leaf that an exact specialized constructor transfers through a guarded
// aggregate parameter. The caller proof fixes the active enum case, so this
// binding is an unconditional leaf claim in this frame.
func (b *builder) adoptInstantiatedOwnedConstructorResultV12(
	opIndex int,
	call *frontend.CallExpr,
	target string,
	resolvedName string,
	sig semantics.FuncSig,
) bool {
	if b == nil || call == nil || !b.fn.ExplicitMemoryRuntimeV2 ||
		!b.fn.CanonicalAggregateReleaseV1 || b.frameIsReleaseQuarantinedV1() ||
		opIndex < 0 || opIndex >= len(b.ops) {
		return false
	}
	callProof, exact := b.ownedCtorCallsV12[b.fn.Name]
	if !exact || callProof.CalleeName != resolvedName ||
		callProof.TargetName != target || callProof.CallPosition != call.At {
		return false
	}
	proof := callProof.Return
	if proof.ReturnType != sig.ReturnType || sig.ReturnReleaseDescriptor == nil ||
		sig.ReturnReleaseDescriptor.Kind != releasecontract.DescriptorRefConcrete ||
		sig.ReturnReleaseDescriptor.DescriptorID != proof.ReturnDescriptorID ||
		len(proof.Leaves) != 1 || len(call.Args) != 1 {
		return b.rejectInstantiatedOwnedConstructorResultV12("signature identity")
	}
	op := &b.ops[opIndex]
	if op.Kind != OpCall || op.CallDispatch != CallDispatchDirect ||
		op.CallTarget != resolvedName || len(op.Outputs) != 1 ||
		op.Outputs[0] != valueID(ValueLocal, target) {
		return b.rejectInstantiatedOwnedConstructorResultV12(
			"call operation identity: kind=%s dispatch=%s target=%q outputs=%v",
			op.Kind, op.CallDispatch, op.CallTarget, op.Outputs,
		)
	}
	leaf := proof.Leaves[0]
	if leaf.ReturnPath == "" || leaf.ParameterPath == "" ||
		leaf.ParameterIndex != 0 || leaf.TypeName == "" ||
		leaf.ParameterType == "" || leaf.ParameterDescriptorID == "" ||
		leaf.LeafDescriptorID == "" ||
		semanticStringAtV1(sig.ParamTypes, 0) != leaf.ParameterType ||
		semanticStringAtV1(sig.ParamOwnership, 0) != "consume" ||
		len(sig.ParamReleaseDescriptors) != 1 ||
		sig.ParamReleaseDescriptors[0] == nil ||
		sig.ParamReleaseDescriptors[0].Kind != releasecontract.DescriptorRefConcrete ||
		sig.ParamReleaseDescriptors[0].DescriptorID != leaf.ParameterDescriptorID ||
		b.typeNameForValuePath(target+"."+leaf.ReturnPath) != leaf.TypeName {
		return b.rejectInstantiatedOwnedConstructorResultV12("leaf identity")
	}
	descriptors := releaseDescriptorsInPool(b.releasePool)
	returnLeafID, returnLeafExact := instantiatedOwnedConstructorDescriptorLeafV12(
		proof.ReturnDescriptorID, leaf.ReturnPath, descriptors, map[string]bool{},
	)
	parameterGuards := releaseDescriptorGuardIDs(
		b.releasePool, leaf.ParameterDescriptorID,
	)
	if !returnLeafExact || returnLeafID != leaf.LeafDescriptorID ||
		len(parameterGuards) == 0 {
		return b.rejectInstantiatedOwnedConstructorResultV12(
			"descriptor identity: leaf=%q guards=%v",
			returnLeafID, parameterGuards,
		)
	}
	argPath := exprPath(call.Args[0])
	if argPath == "" || len(op.ReleaseUses) != 1 {
		return b.rejectInstantiatedOwnedConstructorResultV12(
			"consume use count %d", len(op.ReleaseUses),
		)
	}
	consume := op.ReleaseUses[0]
	consumedBinding, present := b.releaseBindingByID[consume.BindingID]
	claimPath := argPath + "." + leaf.ParameterPath
	if !present || consume.Role != ReleaseUseConsume ||
		consume.DescriptorID != leaf.LeafDescriptorID ||
		!equalStrings(
			consume.GuardIDs,
			releaseDescriptorGuardIDs(b.releasePool, leaf.LeafDescriptorID),
		) || consumedBinding.TypeName != leaf.TypeName ||
		consumedBinding.DescriptorID != leaf.LeafDescriptorID ||
		!releaseOperationValueMatches(consumedBinding.ValueID, claimPath) {
		return b.rejectInstantiatedOwnedConstructorResultV12(
			"consume identity: use=%#v binding=%#v argument=%q guards=%v",
			consume, consumedBinding, argPath, parameterGuards,
		)
	}
	descriptor := descriptors[leaf.LeafDescriptorID]
	if descriptor.ID != leaf.LeafDescriptorID ||
		descriptor.Layout.Kind != releasecontract.ReleaseLayoutAllocation ||
		descriptor.Action.Kind != releasecontract.ReleaseActionAllocation ||
		len(descriptor.Children) != 0 || len(descriptor.Guards) != 0 ||
		!descriptor.EarlyReleaseSafe {
		return b.rejectInstantiatedOwnedConstructorResultV12("allocation descriptor")
	}
	owner := target + "." + leaf.ReturnPath
	output := b.addAdoptedAggregateFieldValue(owner, leaf.TypeName, *op)
	ordinal := len(op.Outputs)
	op.Outputs = append(op.Outputs, output)
	birth := fmt.Sprintf("%s:output:%d", op.ID, ordinal)
	binding := releasecontract.ReleaseBindingV1{
		ID: "binding:" + b.fn.Name + ":" + birth, FunctionID: b.fn.Name,
		ValueID: output, BirthID: birth, TypeName: leaf.TypeName,
		DescriptorID: leaf.LeafDescriptorID,
		Tokens: releaseInheritedTokenBindings(
			b.releasePool, leaf.LeafDescriptorID, birth,
		),
	}
	finalized, err := releasecontract.FinalizeReleaseBindingV1(
		binding, b.releasePool,
	)
	if err == nil {
		err = b.addCallResultReleaseValues(finalized, owner, *op)
	}
	if err == nil {
		err = b.registerReleaseBinding(finalized, owner)
	}
	if err != nil {
		b.setReleaseError("plir: instantiated owned constructor result: %v", err)
		return true
	}
	b.appendReleaseBirth(owner, finalized.ID)
	op.ReleaseUses = append(op.ReleaseUses, ReleaseUseV1{
		Role: ReleaseUseProduce, BindingID: finalized.ID,
		DescriptorID: finalized.DescriptorID,
	})
	return true
}

func instantiatedOwnedConstructorDescriptorLeafV12(
	id string,
	path string,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
	active map[string]bool,
) (string, bool) {
	descriptor, found := descriptors[id]
	if !found || descriptor.ID != id || active[id] {
		return "", false
	}
	if path == "" {
		return id, descriptor.Layout.Kind == releasecontract.ReleaseLayoutAllocation &&
			descriptor.Action.Kind == releasecontract.ReleaseActionAllocation &&
			len(descriptor.Children) == 0
	}
	active[id] = true
	defer delete(active, id)
	matched, leafID := 0, ""
	for _, child := range descriptor.Children {
		if child.Path == "" || child.TypeParamIndex != nil || child.Repeat != nil {
			continue
		}
		rest := ""
		if path != child.Path {
			var nested bool
			rest, nested = strings.CutPrefix(path, child.Path+".")
			if !nested {
				continue
			}
		}
		candidate, exact := instantiatedOwnedConstructorDescriptorLeafV12(
			child.DescriptorID, rest, descriptors, active,
		)
		if exact {
			matched, leafID = matched+1, candidate
		}
	}
	return leafID, matched == 1
}

func (b *builder) instantiatedOwnedConstructorControlFlowV12() bool {
	if b == nil {
		return false
	}
	callProof, exact := b.ownedCtorCallsV12[b.fn.Name]
	if !exact || len(callProof.Return.Leaves) != 1 {
		return false
	}
	leaf := callProof.Return.Leaves[0]
	owner := callProof.TargetName + "." + leaf.ReturnPath
	matches := 0
	for _, op := range b.ops {
		if op.Kind != OpCall || op.CallDispatch != CallDispatchDirect ||
			op.CallTarget != callProof.CalleeName ||
			op.Source != sourceString(callProof.CallPosition) {
			continue
		}
		consumes, produces := 0, 0
		for _, use := range op.ReleaseUses {
			binding, present := b.releaseBindingByID[use.BindingID]
			switch {
			case use.Role == ReleaseUseConsume &&
				use.DescriptorID == leaf.LeafDescriptorID:
				consumes++
			case use.Role == ReleaseUseProduce && present &&
				use.DescriptorID == leaf.LeafDescriptorID &&
				binding.TypeName == leaf.TypeName &&
				binding.DescriptorID == leaf.LeafDescriptorID &&
				releaseOperationValueMatches(binding.ValueID, owner):
				produces++
			}
		}
		if consumes != 1 || produces != 1 {
			return false
		}
		matches++
	}
	return matches == 1
}

func (b *builder) rejectInstantiatedOwnedConstructorResultV12(
	format string,
	args ...any,
) bool {
	b.setReleaseError(
		"plir: instantiated owned constructor result lacks exact "+format,
		args...,
	)
	return true
}
