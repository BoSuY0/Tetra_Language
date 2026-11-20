package plir

import (
	"slices"
	"strconv"
)

type CollectionOptionalTakeChoiceV4 struct {
	GuardID      string                                 `json:"guard_id"`
	IndexID      string                                 `json:"index_id"`
	Alternatives [2]CollectionOptionalTakeAlternativeV4 `json:"alternatives"`
}

type CollectionOptionalTakeAlternativeV4 struct {
	Slot              int32  `json:"slot"`
	PutID             string `json:"put_id"`
	MemberBindingID   string `json:"member_binding_id"`
	MemberTokenID     string `json:"member_token_id"`
	ResidentBindingID string `json:"resident_binding_id"`
	ResidentTokenID   string `json:"resident_token_id"`
}

func (moved CollectionOptionalMoveOutV4) InitialAlternative() CollectionOptionalTakeAlternativeV4 {
	return CollectionOptionalTakeAlternativeV4{
		Slot: moved.Slot, PutID: moved.InitialPutID,
		MemberBindingID: moved.MemberBindingID, MemberTokenID: moved.MemberTokenID,
		ResidentBindingID: moved.ResidentBindingID, ResidentTokenID: moved.ResidentTokenID,
	}
}

func deriveNominalOptionalTakeChoiceV4(
	fn Function, moved CollectionOptionalMoveOutV4, bindings map[string]ReleaseBindingV1,
	extent int64,
) (CollectionOptionalTakeChoiceV4, bool) {
	var row CollectionOptionalTakeChoiceV4
	put, take := fn.Ops[10], fn.Ops[15]
	member, resident, valid := nominalOptionalFreshPresentPutV4(fn, 6, moved, bindings)
	if !valid || put.Inputs[0] != take.Inputs[0] || put.CollectionElementStoreV2.RefillV4 != nil {
		return row, false
	}
	slot, err := strconv.ParseInt(put.Inputs[1], 10, 32)
	if err != nil || slot < 0 || slot >= extent || slot == int64(moved.Slot) ||
		strconv.FormatInt(slot, 10) != put.Inputs[1] {
		return row, false
	}
	summary := fn.Summary
	if summary == nil || !slices.Equal(summary.ParamTypes, []string{"bool"}) ||
		len(summary.ParamNames) != 1 {
		return row, false
	}
	init, guard, assign, index := fn.Ops[11], fn.Ops[12], fn.Ops[13], fn.Ops[14]
	if init.Kind != OpAssign || len(init.Inputs) != 1 || len(init.Outputs) != 1 ||
		assign.Kind != OpAssign || len(assign.Inputs) != 1 ||
		!slices.Equal(assign.Outputs, init.Outputs) ||
		guard.Kind != OpGuard || !slices.Equal(guard.Inputs, summary.ParamNames) ||
		len(guard.Outputs) != 0 || index.Kind != OpAssign ||
		!slices.Equal(index.Inputs, init.Outputs) ||
		!slices.Equal(index.Outputs, take.Inputs[1:]) ||
		take.Inputs[1] == init.Outputs[0] ||
		len(init.ReleaseUses)+len(guard.ReleaseUses)+len(assign.ReleaseUses)+len(index.ReleaseUses) != 0 {
		return row, false
	}
	first := moved.InitialAlternative()
	second := CollectionOptionalTakeAlternativeV4{
		Slot: int32(slot), PutID: put.ID,
		MemberBindingID: member.ID, MemberTokenID: member.Tokens[0].TokenValueID,
		ResidentBindingID: resident.ID, ResidentTokenID: resident.Tokens[0].TokenValueID,
	}
	row.Alternatives = [2]CollectionOptionalTakeAlternativeV4{first, second}
	firstIndex := fn.Ops[5].Inputs[1]
	switch {
	case assign.Inputs[0] == firstIndex && init.Inputs[0] == put.Inputs[1]:
	case init.Inputs[0] == firstIndex && assign.Inputs[0] == put.Inputs[1]:
		row.Alternatives = [2]CollectionOptionalTakeAlternativeV4{second, first}
	default:
		return row, false
	}
	entry, then, join := fn.Blocks[0], fn.Blocks[1], fn.Blocks[2]
	if !entry.Entry || entry.Exit || then.Entry || then.Exit || join.Entry || join.Exit ||
		then.Kind != "if_then" || join.Kind != "if_join" ||
		then.Source != guard.Source || join.Source != guard.Source ||
		!slices.Equal(entry.Succs, []string{join.ID, then.ID}) ||
		!slices.Equal(then.Succs, []string{join.ID}) ||
		len(entry.Ops) != 13 || !slices.Equal(then.Ops, []string{assign.ID}) ||
		assign.Block != then.ID {
		return row, false
	}
	for i, op := range fn.Ops[:13] {
		if entry.Ops[i] != op.ID || op.Block != entry.ID {
			return row, false
		}
	}
	row.GuardID, row.IndexID = guard.ID, index.ID
	return row, true
}
