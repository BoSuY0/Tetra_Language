package validation

import (
	"fmt"
	"maps"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
)

func islandResultHandleTagV2(function string, index, slot int) string {
	return fmt.Sprintf("%s:result:%d", explicitIslandHandleTag(function, index), slot)
}

func (c islandCallLifetimesV2) plannedIslandReturn(fn ir.IRFunc, instr ir.IRInstr) bool {
	return c.plannedIslandRoleV2(fn, instr, "transfer")
}

func (c islandCallLifetimesV2) plannedIslandRoleV2(
	fn ir.IRFunc, instr ir.IRInstr, role string,
) bool {
	for _, release := range c.plans[fn.Name].Releases {
		if string(release.Role) == role &&
			release.ActionSource == frontend.FormatPos(instr.Pos) &&
			release.DescriptorAction.Kind == releasecontract.ReleaseActionIsland {
			return true
		}
	}
	return false
}

// Every Island plan attached to the same typed result action must name one
// distinct physical slot. An omitted secondary leaf cannot silently become an
// unowned scalar result merely because the primary plan belongs to the heap.
func (c islandCallLifetimesV2) resultBindings(
	fn ir.IRFunc, instr ir.IRInstr, role string, limit int,
) (map[int]string, bool) {
	anchor := instr.ReleaseProducePlan
	if role == "transfer" {
		anchor = instr.ReleaseTransferPlan
	}
	if !c.releaseRef(fn.Name, anchor, role, instr.Pos) {
		return nil, false
	}
	expected := map[string]bool{}
	for _, release := range c.plans[fn.Name].Releases {
		if release.ActionID == anchor.ActionID && release.ActionSource == anchor.ActionSource &&
			string(release.Role) == role &&
			release.DescriptorAction.Kind == releasecontract.ReleaseActionIsland {
			expected[release.BindingID] = true
		}
	}
	if len(expected) == 0 || len(expected) != len(instr.IslandResultPlansV2) {
		return nil, false
	}
	result := map[int]string{}
	for _, leaf := range instr.IslandResultPlansV2 {
		// Guarded results must use the path-correlated call/return proof.
		// This flat binding map cannot represent mutually exclusive owners.
		if len(leaf.Guards) != 0 {
			return nil, false
		}
		ref := leaf.Plan
		if leaf.Slot < 0 || leaf.Slot >= limit || result[leaf.Slot] != "" ||
			leaf.StatusSlot != instr.IslandResultPlansV2[0].StatusSlot ||
			leaf.StatusSlot != 0 && (leaf.StatusSlot != limit-1 || leaf.Slot >= leaf.StatusSlot) ||
			ref.ActionID != anchor.ActionID || !expected[ref.BindingID] ||
			!c.islandRef(fn.Name, ref, role, instr.Pos) {
			return nil, false
		}
		result[leaf.Slot] = ref.BindingID
		delete(expected, ref.BindingID)
	}
	return result, len(expected) == 0
}

func (c islandCallLifetimesV2) aggregateResultSlots(
	fn ir.IRFunc,
) (map[int]int, bool, error) {
	aggregate := false
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRReturn && (len(instr.IslandResultPlansV2) != 0 ||
			fn.ReturnSlots > 1 && c.plannedIslandReturn(fn, instr)) {
			aggregate = true
		}
	}
	if !aggregate {
		return nil, false, nil
	}
	var expected map[int]int
	for _, instr := range fn.Instrs {
		if instr.Kind != ir.IRReturn || len(instr.IslandResultPlansV2) == 0 &&
			!c.plannedIslandReturn(fn, instr) {
			continue
		}
		bindings, valid := c.resultBindings(fn, instr, "transfer", fn.ReturnSlots)
		slots := map[int]int{}
		for _, leaf := range instr.IslandResultPlansV2 {
			if bindings[leaf.Slot] != "" {
				slots[leaf.Slot] = leaf.StatusSlot
			}
		}
		if !valid || expected != nil && !maps.Equal(slots, expected) {
			return nil, true, fmt.Errorf(
				"allocation lowering validation: %s invalid Island aggregate return slots", fn.Name)
		}
		expected = slots
	}
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRReturn && len(instr.IslandResultPlansV2) == 0 {
			for _, status := range expected {
				if status == 0 {
					return nil, true, fmt.Errorf(
						"allocation lowering validation: %s missing Island aggregate return slots", fn.Name)
				}
			}
		}
	}
	return expected, true, nil
}

func (c islandCallLifetimesV2) validateAggregateReturn(
	fn ir.IRFunc, instr ir.IRInstr, stack []string,
) (bool, error) {
	slots, aggregate, err := c.aggregateResultSlots(fn)
	if err != nil || !aggregate {
		return aggregate, err
	}
	bindings, valid := c.resultBindings(fn, instr, "transfer", fn.ReturnSlots)
	if len(stack) == fn.ReturnSlots {
		for _, statusSlot := range slots {
			if statusSlot == 0 {
				continue
			}
			status, known := islandI32ConstValue(stack[statusSlot])
			if known && status == 1 && len(instr.IslandResultPlansV2) == 0 &&
				instr.ReleaseTransferPlan == (ir.IRReleasePlanRefV1{}) &&
				!c.plannedIslandReturn(fn, instr) {
				for slot := range slots {
					value, zero := islandI32ConstValue(stack[slot])
					if !zero || value != 0 {
						return true, fmt.Errorf(
							"allocation lowering validation: %s failed Island result is not zero", fn.Name)
					}
				}
				return true, nil
			}
			if !known || status != 0 {
				return true, fmt.Errorf(
					"allocation lowering validation: %s invalid Island result status", fn.Name)
			}
		}
	}
	if !valid || len(stack) != fn.ReturnSlots {
		return true, fmt.Errorf(
			"allocation lowering validation: %s invalid Island aggregate return authority", fn.Name)
	}
	seen := map[string]bool{}
	for slot, binding := range bindings {
		tag := stack[slot]
		if seen[tag] || c.ownerBinding(fn, tag) != binding {
			return true, fmt.Errorf(
				"allocation lowering validation: %s invalid Island aggregate return operand", fn.Name)
		}
		seen[tag] = true
	}
	return true, nil
}
