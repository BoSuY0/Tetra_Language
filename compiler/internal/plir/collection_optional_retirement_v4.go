package plir

import (
	"fmt"
	"slices"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

type CollectionOptionalRetirementV4 struct {
	InitialPutID      string `json:"initial_put_id"`
	BackingBindingID  string `json:"backing_binding_id"`
	Slot              int32  `json:"slot"`
	ResidentBindingID string `json:"resident_binding_id"`
	ResidentTokenID   string `json:"resident_token_id"`
	LeafPath          string `json:"leaf_path"`
	MemberBindingID   string `json:"member_binding_id"`
	MemberTokenID     string `json:"member_token_id"`
	MemberDescriptor  string `json:"member_descriptor"`
}

func (b *builder) bindNominalOptionalRetirementV4(fn *Function) error {
	if !fn.ExplicitMemoryRuntimeV2 {
		return nil
	}
	shape, ok := semantics.NominalOptionalCollectionSourceV4(
		b.fn.Decl, b.types, b.fn.Module, b.fn.Imports,
	)
	if !ok || !shape.Retires {
		return nil
	}
	put, found := nominalOptionalRetirementSiteV4(*fn)
	if !found || fn.Ops[5].Source != sourceString(shape.Puts[0].At) ||
		put.Source != sourceString(shape.Puts[1].At) {
		return fmt.Errorf("plir: %s lacks its checked nominal replacement site", fn.Name)
	}
	row, valid := deriveNominalOptionalRetirementV4(
		*fn, releaseDescriptorsInPool(b.releasePool), b.releaseBindingByID,
	)
	if !valid {
		return fmt.Errorf("plir: %s lacks its exact resident retirement", fn.Name)
	}
	put.CollectionElementStoreV2.RetirementV4 = &row
	return nil
}

func nominalOptionalRetirementSiteV4(fn Function) (*Operation, bool) {
	if !fn.ExplicitMemoryRuntimeV2 || len(fn.Ops) != 9 {
		return nil, false
	}
	first, next := &fn.Ops[5], &fn.Ops[7]
	return next, OptionalRootInitialNominalMemberV4(fn.Ops[4]) &&
		first.Kind == OpIndexStore && next.Kind == OpIndexStore &&
		first.CollectionElementStoreV2 != nil && next.CollectionElementStoreV2 != nil &&
		len(first.Inputs) == 3 && len(next.Inputs) == 3 &&
		first.Inputs[0] == next.Inputs[0] && first.Inputs[1] == next.Inputs[1]
}

func verifyNominalOptionalRetirementV4(
	fn Function, descriptors map[string]releasecontract.ReleaseDescriptorV1,
	bindings map[string]ReleaseBindingV1,
) error {
	put, candidate := nominalOptionalRetirementSiteV4(fn)
	if !candidate {
		return nil
	}
	row, valid := deriveNominalOptionalRetirementV4(fn, descriptors, bindings)
	actual := put.CollectionElementStoreV2.RetirementV4
	if !valid || actual == nil || *actual != row {
		return fmt.Errorf("plir verifier: %s nominal put lacks exact resident retirement", fn.Name)
	}
	return nil
}

func deriveNominalOptionalRetirementV4(
	fn Function, descriptors map[string]releasecontract.ReleaseDescriptorV1,
	bindings map[string]ReleaseBindingV1,
) (CollectionOptionalRetirementV4, bool) {
	var row CollectionOptionalRetirementV4
	if len(fn.Blocks) != 1 || !fn.Blocks[0].Entry || !fn.Blocks[0].Exit ||
		len(fn.Blocks[0].Ops) != len(fn.Ops) || len(fn.CleanupPlan) != 1 ||
		len(bindings) != 4 {
		return row, false
	}
	for i, op := range fn.Ops {
		if fn.Blocks[0].Ops[i] != op.ID || op.Block != fn.Blocks[0].ID {
			return row, false
		}
	}
	makeOp, call, present := fn.Ops[0], fn.Ops[1], fn.Ops[4]
	first, empty, next, ret := fn.Ops[5], fn.Ops[6], fn.Ops[7], fn.Ops[8]
	if makeOp.Kind != OpAllocIntent || len(makeOp.Outputs) != 1 ||
		call.Kind != OpCall || call.CallDispatch != CallDispatchDirect || len(call.Inputs) != 0 ||
		fn.Ops[2].Kind != OpAggregate || fn.Ops[3].Kind != OpAggregate ||
		ret.Kind != OpReturn || first.Inputs[1] != "0" ||
		len(makeOp.ReleaseUses) != 1 || len(call.ReleaseUses) != 1 ||
		len(present.ReleaseUses) != 2 || len(empty.ReleaseUses) != 1 ||
		makeOp.ReleaseUses[0].Role != ReleaseUseProduce ||
		call.ReleaseUses[0].Role != ReleaseUseProduce ||
		present.ReleaseUses[0].Role != ReleaseUseTransfer ||
		present.ReleaseUses[0].BindingID != call.ReleaseUses[0].BindingID ||
		present.ReleaseUses[1].Role != ReleaseUseProduce ||
		empty.ReleaseUses[0].Role != ReleaseUseProduce {
		return row, false
	}
	_, absent, marked := OptionalRootSlotOperationV2(empty)
	if !marked || !absent || !slices.Equal(empty.Inputs, []string{"none"}) {
		return row, false
	}
	backing := bindings[makeOp.ReleaseUses[0].BindingID]
	member := bindings[call.ReleaseUses[0].BindingID]
	resident := bindings[present.ReleaseUses[1].BindingID]
	absentBinding := bindings[empty.ReleaseUses[0].BindingID]
	id, nominal := optionalRootNominalDescriptorV4(
		resident, descriptors[resident.DescriptorID], descriptors,
	)
	if !nominal || member.DescriptorID != id || len(member.Tokens) != 1 ||
		len(backing.Tokens) != 1 || backing.BirthID != makeOp.ID+":output:0" ||
		backing.ValueID != makeOp.Outputs[0] ||
		backing.Tokens[0].Allocation.Kind != releasecontract.ReleaseAllocationIntent ||
		backing.Tokens[0].Allocation.AllocationValueID != backing.ValueID ||
		absentBinding.DescriptorID != resident.DescriptorID ||
		!nominalOptionalPutProofV4(fn, first, resident, bindings) ||
		!nominalOptionalPutProofV4(fn, next, absentBinding, bindings) ||
		!releaseOperationValueMatches(backing.ValueID, first.Inputs[0]) {
		return row, false
	}
	for _, value := range fn.Values {
		if value.ID != backing.ValueID {
			continue
		}
		if value.Alloc == nil || value.Alloc.Builtin != "core.collection_new" ||
			!value.Alloc.LengthConstKnown || value.Alloc.LengthConst != 1 {
			return row, false
		}
		cleanup := fn.CleanupPlan[0]
		if cleanup.ReleaseBindingID != backing.ID ||
			cleanup.ReleaseDescriptorID != backing.DescriptorID ||
			cleanup.Source != "return@"+ret.Source {
			return row, false
		}
		return CollectionOptionalRetirementV4{
			InitialPutID: first.ID, BackingBindingID: backing.ID, Slot: 0,
			ResidentBindingID: resident.ID, ResidentTokenID: resident.Tokens[0].TokenValueID,
			LeafPath:        resident.Tokens[0].LeafPath,
			MemberBindingID: member.ID, MemberTokenID: member.Tokens[0].TokenValueID,
			MemberDescriptor: member.DescriptorID,
		}, true
	}
	return row, false
}
