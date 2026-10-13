package validation

import (
	"fmt"
	"slices"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
)

func islandBoundResultTagV2(function string, index int, result ir.IRIslandResultPlanV2) string {
	tag := islandResultHandleTagV2(function, index, result.Slot)
	if len(result.Guards) != 0 {
		tag += ":binding:" + result.Plan.BindingID
	}
	return tag
}

func sameConditionalIslandShapeV2(a, b ir.IRIslandResultPlanV2) bool {
	return a.Slot == b.Slot && a.StatusSlot == b.StatusSlot && slices.Equal(a.Guards, b.Guards)
}

// A layout is the union of physical return shapes, not a union of lifetimes.
// Different return sites can supply different bindings for the same shape.
func conditionalIslandResultLayoutV2(
	fn ir.IRFunc,
) ([]ir.IRIslandResultPlanV2, bool, error) {
	guarded := false
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRReturn {
			guarded = guarded || hasConditionalIslandResultsV2(instr)
		}
	}
	if !guarded {
		return nil, false, nil
	}
	var layout []ir.IRIslandResultPlanV2
	for _, instr := range fn.Instrs {
		if instr.Kind != ir.IRReturn {
			continue
		}
		for _, result := range instr.IslandResultPlansV2 {
			if result.Slot < 0 || result.Slot >= fn.ReturnSlots ||
				result.StatusSlot != 0 && (result.StatusSlot != fn.ReturnSlots-1 ||
					result.Slot >= result.StatusSlot) ||
				!ir.ValidIslandResultGuardsV2(result, fn.ReturnSlots) {
				return nil, true, conditionalIslandErrorV2(fn, "invalid result shape")
			}
			duplicate := false
			for _, prior := range layout {
				if sameConditionalIslandShapeV2(prior, result) {
					duplicate = true
					break
				}
				if result.StatusSlot != prior.StatusSlot || result.Slot == prior.Slot &&
					!ir.IslandResultGuardsDisjointV2(prior.Guards, result.Guards) {
					return nil, true, conditionalIslandErrorV2(fn, "overlapping result shapes")
				}
			}
			if !duplicate {
				result.Plan = ir.IRReleasePlanRefV1{}
				result.Guards = slices.Clone(result.Guards)
				layout = append(layout, result)
			}
		}
	}
	return layout, true, nil
}

func hasConditionalIslandResultsV2(instr ir.IRInstr) bool {
	for _, result := range instr.IslandResultPlansV2 {
		if len(result.Guards) != 0 {
			return true
		}
	}
	return false
}

func conditionalIslandErrorV2(fn ir.IRFunc, reason string) error {
	return fmt.Errorf(
		"allocation lowering validation: %s conditional Island result: %s", fn.Name, reason,
	)
}

// These references authorize possible transfers. Their predicates still need
// physical operand proof, and only active transfers can create a lifetime.
func (c islandCallLifetimesV2) conditionalIslandReferencesV2(
	fn ir.IRFunc, instr ir.IRInstr, role string,
) bool {
	anchor := instr.ReleaseProducePlan
	if role == "transfer" {
		anchor = instr.ReleaseTransferPlan
	}
	if len(instr.IslandResultPlansV2) == 0 {
		if c.plannedIslandRoleV2(fn, instr, role) {
			return false
		}
		// An inactive Island case may still transfer a heap payload. Its
		// exact non-Island plan remains subject to ordinary heap validation.
		return anchor == (ir.IRReleasePlanRefV1{}) ||
			anchor.DescriptorAction != string(releasecontract.ReleaseActionIsland) &&
				c.releaseRef(fn.Name, anchor, role, instr.Pos)
	}
	if !c.releaseRef(fn.Name, anchor, role, instr.Pos) {
		return false
	}
	expected := map[string]bool{}
	for _, release := range c.plans[fn.Name].Releases {
		if release.ActionID == anchor.ActionID && release.ActionSource == anchor.ActionSource &&
			string(release.Role) == role &&
			release.DescriptorAction.Kind == releasecontract.ReleaseActionIsland {
			expected[release.BindingID] = true
		}
	}
	if len(expected) != len(instr.IslandResultPlansV2) {
		return false
	}
	for _, result := range instr.IslandResultPlansV2 {
		ref := result.Plan
		if ref.ActionID != anchor.ActionID || !expected[ref.BindingID] ||
			!c.islandRef(fn.Name, ref, role, instr.Pos) {
			return false
		}
		delete(expected, ref.BindingID)
	}
	return len(expected) == 0
}

func activeConditionalIslandResultV2(result ir.IRIslandResultPlanV2, tags []string) (bool, bool) {
	for _, guard := range result.Guards {
		if guard.Slot < 0 || guard.Slot >= len(tags) {
			return false, false
		}
		value, known := islandI32ConstValue(tags[guard.Slot])
		if !known {
			return false, false
		}
		switch guard.Kind {
		case ir.IRIslandResultEnumTagEqV2:
			if value != guard.ExpectedOrdinal {
				return false, true
			}
		case ir.IRIslandResultOptionalPresentV2:
			if value == 0 {
				return false, true
			}
		default:
			return false, false
		}
	}
	return true, true
}

// The shape index identifies the active caller binding without conflating
// different enum cases that reuse the same physical payload slot.
func (c islandCallLifetimesV2) validateConditionalIslandReturnV2(
	fn ir.IRFunc, instr ir.IRInstr, stack []string, layout []ir.IRIslandResultPlanV2,
) (map[int]int, error) {
	fail := func(reason string) (map[int]int, error) {
		return nil, conditionalIslandErrorV2(fn, reason)
	}
	if len(stack) != fn.ReturnSlots || len(layout) == 0 ||
		!c.conditionalIslandReferencesV2(fn, instr, "transfer") {
		return fail("invalid return authority")
	}
	active := map[int]int{}
	if statusSlot := layout[0].StatusSlot; statusSlot != 0 {
		status, known := islandI32ConstValue(stack[statusSlot])
		if !known || status != 0 && status != 1 {
			return fail("unknown or invalid return status")
		}
		if status == 1 {
			if len(instr.IslandResultPlansV2) != 0 ||
				instr.ReleaseTransferPlan != (ir.IRReleasePlanRefV1{}) {
				return fail("failed return carries successful authority")
			}
			for _, result := range layout {
				value, zero := islandI32ConstValue(stack[result.Slot])
				if !zero || value != 0 {
					return fail("failed capability result is not zero")
				}
			}
			if firstExplicitIslandHandleTag(stack) != "" {
				return fail("failed return carries an unproved owner")
			}
			return active, nil
		}
	}
	seen := map[string]bool{}
	for shape, result := range layout {
		on, known := activeConditionalIslandResultV2(result, stack)
		if !known {
			return fail("unknown result discriminator")
		}
		if !on {
			continue
		}
		var binding string
		for _, returned := range instr.IslandResultPlansV2 {
			if sameConditionalIslandShapeV2(result, returned) {
				if binding != "" {
					return fail("duplicate active return shape")
				}
				binding = returned.Plan.BindingID
			}
		}
		tag := stack[result.Slot]
		if binding == "" || seen[tag] || c.ownerBinding(fn, tag) != binding {
			return fail("active return operand has no matching owner")
		}
		seen[tag] = true
		active[result.Slot] = shape
	}
	for slot, tag := range stack {
		if firstExplicitIslandHandleTag([]string{tag}) != "" {
			if _, authorized := active[slot]; !authorized {
				return fail("capability escaped through an inactive result slot")
			}
		}
	}
	return active, nil
}
