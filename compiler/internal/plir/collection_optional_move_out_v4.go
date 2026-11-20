package plir

import (
	"fmt"
	"slices"
	"strconv"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

type CollectionOptionalMoveOutV4 struct {
	InitialPutID      string `json:"initial_put_id"`
	BackingBindingID  string `json:"backing_binding_id"`
	BackingTokenID    string `json:"backing_token_id"`
	Slot              int32  `json:"slot"`
	ResidentBindingID string `json:"resident_binding_id"`
	ResidentTokenID   string `json:"resident_token_id"`
	MemberBindingID   string `json:"member_binding_id"`
	MemberTokenID     string `json:"member_token_id"`
	MemberDescriptor  string `json:"member_descriptor"`
	TakenBindingID    string `json:"taken_binding_id"`
	TakenTokenID      string `json:"taken_token_id"`
	LeafPath          string `json:"leaf_path"`
}

func (b *builder) bindNominalOptionalMoveOutV4(fn *Function) error {
	shape := b.nominalOptionalV4
	if !fn.ExplicitMemoryRuntimeV2 || shape.Take == nil {
		return nil
	}
	row, valid := deriveNominalOptionalMoveOutV4(
		*fn, releaseDescriptorsInPool(b.releasePool), b.releaseBindingByID,
	)
	if !valid || fn.Ops[5].Source != sourceString(shape.Initialization[0].Put.At) ||
		fn.Ops[6].Source != sourceString(shape.Take.Value.(*frontend.IndexExpr).At) ||
		!slices.Equal(fn.Ops[6].Outputs, []string{"local:" + shape.Take.Name}) {
		return fmt.Errorf("plir: %s lacks its checked nominal resident move-out", fn.Name)
	}
	fn.Ops[6].CollectionOptionalMoveOutV4 = &row
	return nil
}

func verifyNominalOptionalMoveOutV4(
	fn Function, descriptors map[string]releasecontract.ReleaseDescriptorV1,
	bindings map[string]ReleaseBindingV1,
) error {
	for i, op := range fn.Ops {
		take := false
		if op.Kind == OpIndexLoad {
			for _, use := range op.ReleaseUses {
				binding := bindings[use.BindingID]
				descriptor := descriptors[binding.DescriptorID]
				if use.Role == ReleaseUseProduce &&
					descriptor.Layout.Kind == releasecontract.ReleaseLayoutOptional {
					_, take = optionalRootNominalDescriptorV4(binding, descriptor, descriptors)
					if take {
						break
					}
				}
			}
		}
		if !take && op.CollectionOptionalMoveOutV4 == nil {
			continue
		}
		row, valid := deriveNominalOptionalMoveOutV4(fn, descriptors, bindings)
		if i != 6 || !valid || op.CollectionOptionalMoveOutV4 == nil ||
			*op.CollectionOptionalMoveOutV4 != row {
			return fmt.Errorf("plir verifier: %s nominal take lacks exact resident move-out", fn.Name)
		}
	}
	return nil
}

func deriveNominalOptionalMoveOutV4(
	fn Function, descriptors map[string]releasecontract.ReleaseDescriptorV1,
	bindings map[string]ReleaseBindingV1,
) (CollectionOptionalMoveOutV4, bool) {
	var row CollectionOptionalMoveOutV4
	if !fn.ExplicitMemoryRuntimeV2 || len(fn.Ops) != 8 || len(bindings) != 4 ||
		len(fn.CleanupPlan) != 2 || len(fn.Blocks) != 1 {
		return row, false
	}
	block := fn.Blocks[0]
	if !block.Entry || !block.Exit || len(block.Succs) != 0 || len(block.Ops) != len(fn.Ops) {
		return row, false
	}
	for i, op := range fn.Ops {
		if op.ID != block.Ops[i] || op.Block != block.ID {
			return row, false
		}
	}
	makeOp, call, birth := fn.Ops[0], fn.Ops[1], fn.Ops[4]
	put, take, ret := fn.Ops[5], fn.Ops[6], fn.Ops[7]
	if makeOp.Kind != OpAllocIntent || call.Kind != OpCall ||
		call.CallDispatch != CallDispatchDirect || len(call.Inputs) != 0 ||
		fn.Ops[2].Kind != OpAggregate || fn.Ops[3].Kind != OpAggregate ||
		len(fn.Ops[2].ReleaseUses) != 0 || len(fn.Ops[3].ReleaseUses) != 0 ||
		!OptionalRootInitialNominalMemberV4(birth) || len(birth.ReleaseUses) != 2 ||
		take.Kind != OpIndexLoad || take.Note != "collection_optional_take_v4 stride:48" ||
		take.CollectionElementReadV2 != nil || len(take.Inputs) != 2 ||
		ret.Kind != OpReturn || len(ret.Inputs) != 1 || len(ret.ReleaseUses) != 0 ||
		len(makeOp.ReleaseUses) != 1 || len(call.ReleaseUses) != 1 || len(take.ReleaseUses) != 1 {
		return row, false
	}
	produced := func(op Operation, use ReleaseUseV1) (ReleaseBindingV1, bool) {
		binding := bindings[use.BindingID]
		return binding, use.Role == ReleaseUseProduce && use.DescriptorID == binding.DescriptorID &&
			binding.BirthID == op.ID+":output:0" && len(binding.Tokens) == 1
	}
	backing, made := produced(makeOp, makeOp.ReleaseUses[0])
	member, returned := produced(call, call.ReleaseUses[0])
	taken, moved := produced(take, take.ReleaseUses[0])
	resident := bindings[birth.ReleaseUses[1].BindingID]
	memberDescriptor, nominal := optionalRootNominalDescriptorV4(
		resident, descriptors[resident.DescriptorID], descriptors,
	)
	if !made || !returned || !moved || !nominal || !nominalOptionalPutProofV4(
		fn, put, resident, bindings,
	) || put.CollectionElementStoreV2.DescriptorID != backing.DescriptorID ||
		put.CollectionElementStoreV2.RetirementV4 != nil ||
		!slices.Equal(take.Inputs, put.Inputs[:2]) ||
		!releaseOperationValueMatches(backing.ValueID, take.Inputs[0]) ||
		birth.ReleaseUses[0].Role != ReleaseUseTransfer ||
		birth.ReleaseUses[0].BindingID != member.ID ||
		birth.ReleaseUses[1].Role != ReleaseUseProduce ||
		member.DescriptorID != memberDescriptor || taken.DescriptorID != resident.DescriptorID ||
		taken.TypeName != resident.TypeName ||
		!slices.Equal(makeOp.Outputs, []string{backing.ValueID}) ||
		!slices.Equal(take.Outputs, []string{taken.ValueID}) ||
		backing.Tokens[0].Allocation.Kind != releasecontract.ReleaseAllocationIntent ||
		backing.Tokens[0].Allocation.AllocationValueID != backing.ValueID ||
		member.Tokens[0].Allocation.Kind != releasecontract.ReleaseAllocationInherited ||
		taken.Tokens[0].Allocation.Kind != releasecontract.ReleaseAllocationInherited ||
		taken.Tokens[0].LeafPath != resident.Tokens[0].LeafPath {
		return row, false
	}
	slot, err := strconv.ParseInt(take.Inputs[1], 10, 32)
	if err != nil || slot < 0 || strconv.FormatInt(slot, 10) != take.Inputs[1] {
		return row, false
	}
	if _, err := strconv.ParseInt(ret.Inputs[0], 10, 32); err != nil {
		return row, false
	}
	if !slices.ContainsFunc(fn.Values, func(value Value) bool {
		return value.ID == backing.ValueID && value.Alloc != nil &&
			value.Alloc.Builtin == "core.collection_new" && value.Alloc.LengthConstKnown &&
			slot < int64(value.Alloc.LengthConst)
	}) {
		return row, false
	}
	for i, binding := range [2]ReleaseBindingV1{taken, backing} {
		cleanup := fn.CleanupPlan[i]
		if cleanup.Order != i || cleanup.Kind != cleanupKindOwnedValue ||
			cleanup.Source != "return@"+ret.Source ||
			!releaseOperationValueMatches(binding.ValueID, cleanup.OwnerPath) ||
			cleanup.ReleaseBindingID != binding.ID ||
			cleanup.ReleaseDescriptorID != binding.DescriptorID ||
			!slices.Equal(cleanup.GuardIDs,
				descriptorScopedReleaseGuardIDs(binding.DescriptorID, descriptors)) {
			return row, false
		}
	}
	return CollectionOptionalMoveOutV4{
		InitialPutID: put.ID, BackingBindingID: backing.ID,
		BackingTokenID: backing.Tokens[0].TokenValueID, Slot: int32(slot),
		ResidentBindingID: resident.ID, ResidentTokenID: resident.Tokens[0].TokenValueID,
		MemberBindingID: member.ID, MemberTokenID: member.Tokens[0].TokenValueID,
		MemberDescriptor: memberDescriptor, TakenBindingID: taken.ID,
		TakenTokenID: taken.Tokens[0].TokenValueID, LeafPath: taken.Tokens[0].LeafPath,
	}, true
}
