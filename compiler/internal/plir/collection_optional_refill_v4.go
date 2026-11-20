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

func deriveNominalOptionalRefillV4(
	fn Function, moved CollectionOptionalMoveOutV4, bindings map[string]ReleaseBindingV1,
) (CollectionOptionalRefillV4, bool) {
	var row CollectionOptionalRefillV4
	if len(fn.Ops) != 16 || moved.ObservationGuardID == "" {
		return row, false
	}
	take, call, birth, put := fn.Ops[6], fn.Ops[7], fn.Ops[10], fn.Ops[11]
	if call.Kind != OpCall || call.CallDispatch != CallDispatchDirect || len(call.Inputs) != 0 ||
		len(call.ReleaseUses) != 1 || call.ReleaseUses[0].Role != ReleaseUseProduce ||
		fn.Ops[8].Kind != OpAggregate || fn.Ops[9].Kind != OpAggregate ||
		len(fn.Ops[8].ReleaseUses) != 0 || len(fn.Ops[9].ReleaseUses) != 0 ||
		!OptionalRootInitialNominalMemberV4(birth) || len(birth.ReleaseUses) != 2 ||
		birth.ReleaseUses[0].Role != ReleaseUseTransfer ||
		birth.ReleaseUses[0].BindingID != call.ReleaseUses[0].BindingID ||
		birth.ReleaseUses[1].Role != ReleaseUseProduce {
		return row, false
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
		!slices.Equal(put.Inputs[:2], take.Inputs) ||
		put.CollectionElementStoreV2.Stride != 48 ||
		put.CollectionElementStoreV2.RetirementV4 != nil {
		return row, false
	}
	return CollectionOptionalRefillV4{
		TakeID: take.ID, MemberBindingID: member.ID, MemberTokenID: member.Tokens[0].TokenValueID,
		ResidentBindingID: resident.ID, ResidentTokenID: resident.Tokens[0].TokenValueID,
	}, true
}
