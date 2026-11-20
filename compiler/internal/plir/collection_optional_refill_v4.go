package plir

import (
	"slices"

	"tetra_language/compiler/internal/releasecontract"
)

type CollectionOptionalRefillV4 struct {
	TakeID            string `json:"take_id"`
	MemberBindingID   string `json:"member_binding_id"`
	MemberTokenID     string `json:"member_token_id"`
	ResidentBindingID string `json:"resident_binding_id"`
	ResidentTokenID   string `json:"resident_token_id"`
}

func nominalOptionalRefillAtV4(fn Function) int {
	switch len(fn.Ops) {
	case 16:
		return 11
	case 19:
		return 14
	case 25:
		return 20
	default:
		return -1
	}
}

func deriveNominalOptionalRefillV4(
	fn Function, at int, moved CollectionOptionalMoveOutV4, bindings map[string]ReleaseBindingV1,
) (CollectionOptionalRefillV4, bool) {
	var row CollectionOptionalRefillV4
	if at < 0 || moved.ObservationGuardID == "" {
		return row, false
	}
	takeAt := nominalOptionalTakeAtV4(fn)
	take, put := fn.Ops[takeAt], fn.Ops[at]
	member, resident, valid := nominalOptionalFreshPresentPutV4(fn, takeAt+1, moved, bindings)
	if !valid || !slices.Equal(put.Inputs[:2], take.Inputs) {
		return row, false
	}
	if takeAt == 9 {
		empty := bindings[fn.Ops[7].ReleaseUses[0].BindingID]
		if len(empty.Tokens) != 1 || resident.ID == empty.ID ||
			resident.Tokens[0].TokenValueID == empty.Tokens[0].TokenValueID {
			return row, false
		}
	}
	if choice := moved.Choice; choice.GuardID != "" {
		snapshot := fn.Ops[takeAt-1]
		if snapshot.ID != choice.IndexID || !slices.Equal(snapshot.Outputs, take.Inputs[1:]) {
			return row, false
		}
		for _, op := range fn.Ops[takeAt+1 : at] {
			for _, output := range op.Outputs {
				if releaseOperationValueMatches(output, take.Inputs[0]) ||
					releaseOperationValueMatches(output, take.Inputs[1]) {
					return row, false
				}
			}
		}
		for _, original := range choice.Alternatives {
			if member.ID == original.MemberBindingID ||
				member.Tokens[0].TokenValueID == original.MemberTokenID ||
				resident.ID == original.ResidentBindingID ||
				resident.Tokens[0].TokenValueID == original.ResidentTokenID {
				return row, false
			}
		}
	}
	return CollectionOptionalRefillV4{
		TakeID: take.ID, MemberBindingID: member.ID, MemberTokenID: member.Tokens[0].TokenValueID,
		ResidentBindingID: resident.ID, ResidentTokenID: resident.Tokens[0].TokenValueID,
	}, true
}

func nominalOptionalFreshPresentPutV4(
	fn Function, at int, moved CollectionOptionalMoveOutV4, bindings map[string]ReleaseBindingV1,
) (ReleaseBindingV1, ReleaseBindingV1, bool) {
	call, birth, put := fn.Ops[at], fn.Ops[at+3], fn.Ops[at+4]
	if call.Kind != OpCall || call.CallDispatch != CallDispatchDirect || len(call.Inputs) != 0 ||
		len(call.ReleaseUses) != 1 || call.ReleaseUses[0].Role != ReleaseUseProduce ||
		fn.Ops[at+1].Kind != OpAggregate || fn.Ops[at+2].Kind != OpAggregate ||
		len(fn.Ops[at+1].ReleaseUses) != 0 || len(fn.Ops[at+2].ReleaseUses) != 0 ||
		!OptionalRootInitialNominalMemberV4(birth) || len(birth.ReleaseUses) != 2 ||
		birth.ReleaseUses[0].Role != ReleaseUseTransfer ||
		birth.ReleaseUses[0].BindingID != call.ReleaseUses[0].BindingID ||
		birth.ReleaseUses[1].Role != ReleaseUseProduce {
		return ReleaseBindingV1{}, ReleaseBindingV1{}, false
	}
	member := bindings[call.ReleaseUses[0].BindingID]
	resident := bindings[birth.ReleaseUses[1].BindingID]
	previous := bindings[moved.ResidentBindingID]
	if member.ID == moved.MemberBindingID || member.DescriptorID != moved.MemberDescriptor ||
		member.BirthID != call.ID+":output:0" || len(member.Tokens) != 1 ||
		member.Tokens[0].Allocation.Kind != releasecontract.ReleaseAllocationInherited ||
		member.Tokens[0].TokenValueID == moved.MemberTokenID ||
		resident.ID == previous.ID || resident.ID == moved.TakenBindingID ||
		resident.BirthID != birth.ID+":output:0" || len(resident.Tokens) != 1 ||
		resident.TypeName != previous.TypeName || resident.DescriptorID != previous.DescriptorID ||
		resident.Tokens[0].LeafPath != moved.LeafPath ||
		resident.Tokens[0].Allocation != member.Tokens[0].Allocation ||
		resident.Tokens[0].TokenValueID == moved.ResidentTokenID ||
		resident.Tokens[0].TokenValueID == moved.TakenTokenID ||
		!nominalOptionalPutProofV4(fn, put, resident, bindings) ||
		put.CollectionElementStoreV2.Stride != 48 ||
		put.CollectionElementStoreV2.RetirementV4 != nil {
		return member, resident, false
	}
	return member, resident, true
}
