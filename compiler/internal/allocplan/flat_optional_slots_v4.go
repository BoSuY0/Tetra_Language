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
	afterTake     ir.IRReleasePlanRefV1
}

type flatOptionalSlotsV4 struct {
	backing string
	length  int32
	cells   map[int32]flatOptionalSlotValueV4
	members map[string]bool
	moved   flatOptionalMovedSlotV4
}

type flatOptionalMovedSlotV4 struct {
	ref    ir.IRReleasePlanRefV1
	source flatOptionalSlotValueV4
	index  int32
}

func (s *flatOptionalSlotsV4) take(
	step flatOptionalSlotTransitionV4, index int32, ref ir.IRReleasePlanRefV1,
) bool {
	cell := s.cells[index]
	if s.backing == "" || s.backing != step.backing || index != step.index ||
		index < 0 || index >= s.length || cell != step.after ||
		cell.kind != flatOptionalSlotPresentV4 || !s.members[cell.member.BindingID] ||
		ref.PlanID == "" || s.moved.ref.PlanID != "" {
		return false
	}
	delete(s.cells, index)
	delete(s.members, cell.member.BindingID)
	s.moved = flatOptionalMovedSlotV4{ref: ref, source: cell, index: index}
	return true
}

func (s *flatOptionalSlotsV4) put(
	step flatOptionalSlotTransitionV4, index int32, value flatOptionalSlotValueV4, canRetire bool,
) bool {
	var noMember ir.IRReleasePlanRefV1
	if s.backing == "" || s.backing != step.backing || index != step.index ||
		index < 0 || index >= s.length ||
		value != step.after || value.put.PlanID == "" {
		return false
	}
	switch value.kind {
	case flatOptionalSlotNoneV4:
		if value.member != noMember {
			return false
		}
	case flatOptionalSlotPresentV4:
		if value.member.PlanID == "" || s.members[value.member.BindingID] {
			return false
		}
	default:
		return false
	}
	cell := s.cells[index]
	if cell != step.before {
		return false
	}
	if step.afterTake != noMember && (canRetire || cell.kind != flatOptionalSlotUninitializedV4 ||
		s.moved.ref != step.afterTake || s.moved.index != index ||
		value.kind != flatOptionalSlotPresentV4 ||
		value.member.BindingID == s.moved.source.member.BindingID) {
		return false
	}
	switch cell.kind {
	case flatOptionalSlotUninitializedV4:
	case flatOptionalSlotPresentV4:
		if !canRetire {
			return false
		}
		delete(s.members, cell.member.BindingID)
	default:
		return false
	}
	if s.cells == nil {
		s.cells = map[int32]flatOptionalSlotValueV4{}
	}
	if value.kind == flatOptionalSlotPresentV4 {
		if s.members == nil {
			s.members = map[string]bool{}
		}
		s.members[value.member.BindingID] = true
	}
	s.cells[index] = value
	return true
}

func (row *flatOptionalCaptureV4) bindSlotTransitionsV4() bool {
	replaces := row.retirement.InitialPutID != ""
	moved := row.moveOut
	taking := moved.TakenBindingID != ""
	refills := row.refill.TakeID != ""
	chooses := moved.Choice.GuardID != ""
	if taking {
		count := 1
		if refills || chooses {
			count = 2
		}
		if len(row.steps) != count || row.conditional || replaces || row.read.source != "" ||
			chooses && (refills || row.read.choiceGuard == "" || row.takenGuard == "") ||
			row.make.BindingID != moved.BackingBindingID || row.take.BindingID != moved.TakenBindingID ||
			row.takenDrop.BindingID != moved.TakenBindingID {
			return false
		}
	} else if refills {
		return false
	}
	initial := flatOptionalSlotsV4{backing: row.make.BindingID, length: row.length}
	row.terminalSlots = [2]flatOptionalSlotsV4{initial, initial}
	for i := range row.steps {
		step := &row.steps[i]
		after := flatOptionalSlotValueV4{kind: flatOptionalSlotNoneV4, put: step.put}
		if member := step.producer.member; member.PlanID != "" {
			after.kind, after.member = flatOptionalSlotPresentV4, member
		}
		transition := flatOptionalSlotTransitionV4{
			backing: row.make.BindingID, index: step.slot, after: after,
		}
		retire := replaces && i == 1
		if retire {
			first := row.steps[0].transition
			if first.after.put.ActionID != row.retirement.InitialPutID ||
				step.slot != row.retirement.Slot {
				return false
			}
			transition.before = first.after
		}
		refill := refills && i == 1
		if refill {
			if row.take.ActionID != row.refill.TakeID || step.slot != moved.Slot ||
				step.put.BindingID != row.refill.ResidentBindingID ||
				after.member.BindingID != row.refill.MemberBindingID {
				return false
			}
			transition.afterTake = row.take
		}
		path := 0
		if row.conditional {
			path = i
		}
		ledger := &row.terminalSlots[path]
		if !ledger.put(transition, step.slot, after, retire) {
			return false
		}
		if chooses && !row.terminalSlots[1].put(transition, step.slot, after, false) {
			return false
		}
		step.transition = transition
		if taking && !chooses && i == 0 && (after.put.ActionID != moved.InitialPutID ||
			after.put.BindingID != moved.ResidentBindingID ||
			after.member.BindingID != moved.MemberBindingID ||
			!ledger.take(transition, moved.Slot, row.take)) {
			return false
		}
	}
	if chooses {
		for path, target := range row.read.targets {
			transition := row.steps[target.step].transition
			alternative := moved.Choice.Alternatives[path]
			if transition.after.put.ActionID != alternative.PutID ||
				transition.after.put.BindingID != alternative.ResidentBindingID ||
				transition.after.member.BindingID != alternative.MemberBindingID ||
				!row.terminalSlots[path].take(transition, alternative.Slot, row.take) {
				return false
			}
		}
	}
	return true
}
