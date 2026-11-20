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
		index < 0 || index >= s.length || cell != step.after || cell.put.PlanID == "" ||
		ref.PlanID == "" || s.moved.ref.PlanID != "" {
		return false
	}
	switch cell.kind {
	case flatOptionalSlotPresentV4:
		if !s.members[cell.member.BindingID] {
			return false
		}
		delete(s.members, cell.member.BindingID)
	case flatOptionalSlotNoneV4:
		if cell.member != (ir.IRReleasePlanRefV1{}) {
			return false
		}
	default:
		return false
	}
	delete(s.cells, index)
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
	site := row.takeSite
	taking := site.id != ""
	refills := row.refill.TakeID != ""
	chooses := site.choiceGuard != "" && !row.conditional
	targets := site.targets[:1]
	if chooses || row.conditional {
		targets = site.targets[:]
	}
	initialWrites := len(targets)
	if taking {
		count := initialWrites
		if refills {
			count++
		}
		if len(row.steps) != count || replaces || row.read.source != "" ||
			(chooses || row.conditional) && row.takenGuard == "" {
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
			first := row.steps[0].transitions[0]
			if first.after.put.ActionID != row.retirement.InitialPutID ||
				step.slot != row.retirement.Slot {
				return false
			}
			transition.before = first.after
		}
		refill := refills && i == initialWrites
		if refill {
			if row.take.ActionID != row.refill.TakeID || !chooses && step.slot != targets[0].index ||
				step.put.BindingID != row.refill.ResidentBindingID ||
				after.member.BindingID != row.refill.MemberBindingID {
				return false
			}
			transition.afterTake = row.take
		}
		firstPath, endPath := 0, 1
		if row.conditional && !refill {
			firstPath, endPath = i, i+1
		} else if chooses || row.conditional {
			endPath = len(targets)
		}
		for path := firstPath; path < endPath; path++ {
			if refill {
				transition.index = targets[path].index
			}
			if !row.terminalSlots[path].put(transition, transition.index, after, retire) {
				return false
			}
			step.transitions[path] = transition
		}
		if taking && !refill && (row.conditional || i+1 == initialWrites) {
			for path := firstPath; path < endPath; path++ {
				target := targets[path]
				if target.step >= initialWrites || !row.terminalSlots[path].take(
					row.steps[target.step].transitions[path], target.index, row.take,
				) {
					return false
				}
			}
		}
	}
	return true
}
