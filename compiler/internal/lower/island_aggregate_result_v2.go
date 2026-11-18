package lower

import (
	"sort"
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// Only a checked result shape can assign physical slots and guards to Island
// plans. The private call/return site retains this mapping for independent
// verification of the emitted operands and result stores.
func (l *lowerer) annotateIslandResultPlansV2(
	instr *ir.IRInstr, extra []allocplan.ReleasePlanV1,
) {
	f := l.canonicalRelease
	if f == nil {
		return
	}
	name, throws, role := l.returnType, l.throwsType, "transfer"
	primary := instr.ReleaseTransferPlan
	if instr.Kind == ir.IRCall {
		sig := l.funcs[instr.Name]
		name, throws, role = sig.ReturnType, sig.ThrowsType, "produce"
		primary = instr.ReleaseProducePlan
	} else if instr.Kind != ir.IRReturn {
		return
	}
	if name == "island" && throws == "" || primary.PlanID == "" {
		return
	}
	statusSlot := 0
	if throws != "" {
		if !l.physicalOwnerTokenEnabled {
			return
		}
		statusSlot = instr.RetSlots - 1
		if instr.Kind == ir.IRReturn {
			statusSlot = l.abiReturnSlots - 1
		}
	}
	leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(name, l.types)
	if !supported {
		return
	}
	op, found := f.operations[primary.ActionID]
	if !found {
		return
	}
	root := "$return"
	if instr.Kind == ir.IRCall && op.Kind == plir.OpCall && len(op.Outputs) > 0 {
		root = releaseValuePathV2(op.Outputs[0])
	} else if instr.Kind == ir.IRReturn && op.Kind == plir.OpReturn && len(op.Inputs) > 0 {
		if input := releaseValuePathV2(op.Inputs[0]); input != "" {
			root = input
		}
	} else {
		return
	}
	injectedOptional := false
	if info := l.types[name]; instr.Kind == ir.IRReturn && info != nil &&
		info.Kind == semantics.TypeOptional {
		local, found := canonicalReleaseAggregateFieldStorage(
			semantics.CheckedFunc{Locals: l.locals}, l.types, root)
		if direct, ok := l.locals[root]; ok {
			local, found = direct, true
		}
		injectedOptional = found && local.TypeName == info.ElemType
	}
	refs := []ir.IRReleasePlanRefV1{primary}
	for _, plan := range extra {
		refs = append(refs, releasePlanIRRef(plan))
	}
	for _, ref := range refs {
		if ref.Role != role || ref.DescriptorAction != string(releasecontract.ReleaseActionIsland) {
			continue
		}
		binding, _, valid := f.bindingForRef(ref)
		if !valid || binding.storage != canonicalReleaseStorageIsland {
			continue
		}
		for _, leaf := range leaves {
			if leaf.TypeName != "island" {
				continue
			}
			path := root
			suffix := leaf.Path
			if injectedOptional {
				suffix = strings.TrimPrefix(strings.TrimPrefix(suffix, "value"), ".")
			}
			if suffix != "" {
				path += "." + suffix
			}
			seen := map[string]bool{}
			for f.aliases[path] != "" && !seen[path] {
				seen[path] = true
				path = f.aliases[path]
			}
			if path == binding.localName {
				result := ir.IRIslandResultPlanV2{Slot: leaf.Offset, Plan: ref, StatusSlot: statusSlot}
				for _, guard := range leaf.Guards {
					result.Guards = append(result.Guards, ir.IRIslandResultGuardV2{
						Slot: guard.Offset, Kind: ir.IRIslandResultGuardKindV2(guard.Kind),
						ExpectedOrdinal: guard.ExpectedOrdinal,
					})
				}
				instr.IslandResultPlansV2 = append(instr.IslandResultPlansV2,
					result)
			}
		}
	}
	sort.Slice(instr.IslandResultPlansV2, func(i, j int) bool {
		return instr.IslandResultPlansV2[i].Slot < instr.IslandResultPlansV2[j].Slot
	})
}

func releaseValuePathV2(value string) string {
	kind, path, found := strings.Cut(value, ":")
	if found && (kind == "local" || kind == "param" || kind == "alloc_intent" || kind == "view") {
		return path
	}
	return value
}

func (f *canonicalReleaseFunction) islandResultSlotV2(
	fn ir.IRFunc, index int, ref ir.IRReleasePlanRefV1,
) (int, bool) {
	instr := fn.Instrs[index]
	if !ir.EqualIslandResultPlansV2(instr.IslandResultPlansV2, f.leafPlanSites[index].islandResults) {
		return 0, false
	}
	for _, result := range instr.IslandResultPlansV2 {
		if result.Plan == ref {
			limit := instr.RetSlots
			if instr.Kind == ir.IRReturn {
				limit = fn.ReturnSlots
			}
			return result.Slot, result.Slot >= 0 && result.Slot < limit
		}
	}
	return 0, false
}

func (f *canonicalReleaseFunction) islandReturnMatchesV2(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1,
) bool {
	if slot, found := f.islandResultSlotV2(fn, index, ref); found {
		for _, result := range fn.Instrs[index].IslandResultPlansV2 {
			if result.Plan == ref && !f.islandResultGuardsMatchV2(fn, index, result) {
				return false
			}
			if result.Plan == ref && result.StatusSlot != 0 {
				zero := int32(0)
				if !canonicalIslandInputOriginV2(fn, index, -1, 0, &zero) {
					return false
				}
			}
		}
		return binding.local == -1 ||
			canonicalIslandInputSlotLocalV2(fn, index, binding.local, fn.ReturnSlots-1-slot)
	}
	return len(fn.Instrs[index].IslandResultPlansV2) == 0 && fn.ReturnSlots == 1 &&
		(binding.local == -1 || canonicalIslandInputLocalV2(fn, index, binding.local))
}

func (f *canonicalReleaseFunction) islandProduceMatchesV2(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1,
) bool {
	if slot, found := f.islandResultSlotV2(fn, index, ref); found {
		for _, result := range fn.Instrs[index].IslandResultPlansV2 {
			if result.Plan == ref && !f.islandResultGuardsMatchV2(fn, index, result) {
				return false
			}
			if result.Plan == ref && result.StatusSlot != 0 {
				return canonicalThrowingIslandResultStoredV2(fn, index, binding, result)
			}
		}
		return canonicalIslandResultStoredAfterV2(fn, index, binding, slot)
	}
	return len(fn.Instrs[index].IslandResultPlansV2) == 0 &&
		(fn.Instrs[index].Kind != ir.IRCall || fn.Instrs[index].RetSlots == 1) &&
		canonicalIslandValueStoredAfterV2(fn, index, binding)
}

func (f *canonicalReleaseFunction) islandResultPlansMatchV2(index int, instr ir.IRInstr) bool {
	return ir.EqualIslandResultPlansV2(instr.IslandResultPlansV2, f.leafPlanSites[index].islandResults)
}

func verifyIslandResultSlotsV2(fn ir.IRFunc, index int, instr *ir.IRInstr) error {
	if len(instr.IslandResultPlansV2) == 0 {
		return nil
	}
	limit, role := instr.RetSlots, "produce"
	if instr.Kind == ir.IRReturn {
		limit, role = fn.ReturnSlots, "transfer"
	} else if instr.Kind != ir.IRCall {
		return verifyError(fn, index, "Island result authority requires a call or return")
	}
	seen := map[int][]ir.IRIslandResultPlanV2{}
	for _, result := range instr.IslandResultPlansV2 {
		ref := result.Plan
		if result.Slot < 0 || result.Slot >= limit ||
			result.StatusSlot != instr.IslandResultPlansV2[0].StatusSlot ||
			result.StatusSlot != 0 && (result.StatusSlot != limit-1 || result.Slot >= result.StatusSlot) ||
			!ir.ValidIslandResultGuardsV2(result, limit) ||
			ref.PlanID == "" || ref.Role != role ||
			ref.DescriptorAction != string(releasecontract.ReleaseActionIsland) {
			return verifyError(fn, index, "invalid Island result slot authority")
		}
		for _, prior := range seen[result.Slot] {
			if !ir.IslandResultGuardsDisjointV2(prior.Guards, result.Guards) {
				return verifyError(fn, index, "overlapping Island result slot authority")
			}
		}
		seen[result.Slot] = append(seen[result.Slot], result)
	}
	return nil
}
