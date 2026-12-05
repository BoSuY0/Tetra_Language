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
	Slot  int32  `json:"slot"`
	PutID string `json:"put_id"`
	// A verified write of none has a resident binding but no member binding.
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
	fn Function, layout nominalOptionalTakeLayoutV4, moved CollectionOptionalMoveOutV4,
	bindings map[string]ReleaseBindingV1, extent int64,
) (CollectionOptionalTakeChoiceV4, bool) {
	var row CollectionOptionalTakeChoiceV4
	var member, resident ReleaseBindingV1
	var put Operation
	var valid bool
	if layout.otherNone {
		put = fn.Ops[layout.otherAt+1]
		resident, valid = nominalOptionalEmptyPutV4(
			fn, fn.Ops[layout.otherAt], put, bindings[moved.ResidentBindingID], bindings,
		)
	} else {
		put = fn.Ops[layout.otherAt+4]
		member, resident, valid = nominalOptionalFreshPresentPutV4(fn, layout.otherAt, moved, bindings)
	}
	takeAt := layout.takeAt
	take := fn.Ops[takeAt]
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
	init, guard := fn.Ops[takeAt-4], fn.Ops[takeAt-3]
	assign, index := fn.Ops[takeAt-2], fn.Ops[takeAt-1]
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
		Slot: int32(slot), PutID: put.ID, MemberBindingID: member.ID,
		ResidentBindingID: resident.ID, ResidentTokenID: resident.Tokens[0].TokenValueID,
	}
	if !layout.otherNone {
		second.MemberTokenID = member.Tokens[0].TokenValueID
	}
	row.Alternatives = [2]CollectionOptionalTakeAlternativeV4{first, second}
	firstIndex := strconv.FormatInt(int64(first.Slot), 10)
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
		len(entry.Ops) != takeAt-2 || !slices.Equal(then.Ops, []string{assign.ID}) ||
		assign.Block != then.ID {
		return row, false
	}
	if !nominalOptionalBlockOpsV4(entry, fn.Ops[:takeAt-2]) {
		return row, false
	}
	row.GuardID, row.IndexID = guard.ID, index.ID
	return row, true
}
