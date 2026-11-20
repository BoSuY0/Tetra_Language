package allocplan

import "tetra_language/compiler/internal/ir"

type flatOptionalSlotKindV4 uint8

const (
	flatOptionalSlotUninitializedV4 flatOptionalSlotKindV4 = iota
	flatOptionalSlotNoneV4
	flatOptionalSlotPresentV4
)

type flatOptionalSlotValueV4 struct {
	kind        flatOptionalSlotKindV4
	put, member ir.IRReleasePlanRefV1
}

type flatOptionalSlotTransitionV4 struct {
	backing       string
	index         int32
	before, after flatOptionalSlotValueV4
}

type flatOptionalSlotCellV4 struct {
	index int32
	value flatOptionalSlotValueV4
}

type flatOptionalSlotsV4 struct {
	backing string
	cells   [2]flatOptionalSlotCellV4
}

func (s *flatOptionalSlotsV4) put(
	step flatOptionalSlotTransitionV4, index int32, value flatOptionalSlotValueV4, canRetire bool,
) bool {
	var noMember ir.IRReleasePlanRefV1
	if s.backing == "" || s.backing != step.backing || index != step.index ||
		value != step.after || value.put.PlanID == "" {
		return false
	}
	switch value.kind {
	case flatOptionalSlotNoneV4:
		if value.member != noMember {
			return false
		}
	case flatOptionalSlotPresentV4:
		if value.member.PlanID == "" {
			return false
		}
		for _, cell := range s.cells {
			if cell.value.kind == flatOptionalSlotPresentV4 &&
				cell.value.member.BindingID == value.member.BindingID {
				return false
			}
		}
	default:
		return false
	}
	for i, cell := range s.cells {
		if cell.value.kind != flatOptionalSlotUninitializedV4 && cell.index != index {
			continue
		}
		if cell.value != step.before {
			return false
		}
		switch cell.value.kind {
		case flatOptionalSlotUninitializedV4:
		case flatOptionalSlotPresentV4:
			if !canRetire {
				return false
			}
		default:
			return false
		}
		s.cells[i] = flatOptionalSlotCellV4{index, value}
		return true
	}
	return false
}

func (row *flatOptionalCaptureV4) bindSlotTransitionsV4() bool {
	for i, put := range row.put {
		after := flatOptionalSlotValueV4{kind: flatOptionalSlotNoneV4, put: put}
		if member := row.producers[i].member; member.PlanID != "" {
			after.kind, after.member = flatOptionalSlotPresentV4, member
		}
		row.slotTransitions[i] = flatOptionalSlotTransitionV4{
			backing: row.make.BindingID, index: row.slots[i], after: after,
		}
	}
	first, second := &row.slotTransitions[0], &row.slotTransitions[1]
	replaces := row.retirement.InitialPutID != ""
	if replaces {
		if first.after.put.ActionID != row.retirement.InitialPutID ||
			second.index != row.retirement.Slot {
			return false
		}
		second.before = first.after
	}
	for i := range row.terminalSlots {
		row.terminalSlots[i].backing = row.make.BindingID
	}
	if !row.terminalSlots[0].put(*first, first.index, first.after, false) {
		return false
	}
	if row.conditional {
		return row.terminalSlots[1].put(*second, second.index, second.after, false)
	}
	return row.terminalSlots[0].put(*second, second.index, second.after, replaces)
}
