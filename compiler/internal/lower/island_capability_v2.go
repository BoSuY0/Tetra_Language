package lower

import (
	"fmt"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
)

func (l *lowerer) emitClearConsumedIslandViewsV2(
	ref ir.IRReleasePlanRefV1, pos frontend.Position,
) error {
	if l.canonicalRelease == nil || ref.PlanID == "" {
		return nil
	}
	binding, _, found := l.canonicalRelease.bindingForRef(ref)
	if !found || binding.storage != canonicalReleaseStorageIsland {
		return nil
	}
	// The verified release CFG ended every borrow before this consume. Erase
	// its dead local copies just as an explicit drop does. Argument copies on
	// the stack remain visible to the allocation lifetime verifier.
	return l.emitClearIslandSliceLocalsForFreeExpr(
		&frontend.IdentExpr{Name: binding.localName, At: pos}, pos,
	)
}

func (l *lowerer) islandCapabilityBirthV2(
	ref ir.IRReleasePlanRefV1, pos frontend.Position,
) (ir.IRInstr, error) {
	instr := ir.IRInstr{Kind: ir.IRIslandNew, ReleasePlan: ref, Pos: pos}
	if l.target != "linux-x64" {
		return instr, nil
	}
	if l.memoryDomainLocal < 0 || l.allocatorAuthorityLocal < 0 ||
		l.memoryDomainLocal == l.allocatorAuthorityLocal {
		return ir.IRInstr{}, fmt.Errorf("%s: Island creation lacks its hidden Memory pair",
			frontend.FormatPos(pos))
	}
	instr.RequiresMemDomain = true
	instr.MemoryDomainLocal = l.memoryDomainLocal
	instr.AllocatorAuthorityLocal = l.allocatorAuthorityLocal
	return instr, nil
}

// A release plan authenticates the operation as well as the owner. Keep the
// verified PLIR call identity when translating a capability-producing call.
func (f *canonicalReleaseFunction) islandCallMatchesV2(
	fn ir.IRFunc, index int, instr ir.IRInstr, release allocplan.ReleasePlanV1,
) bool {
	op, ok := f.operations[release.ActionID]
	if !ok || op.Kind != plir.OpCall || op.Source != releaseSource(instr.Pos) ||
		release.ActionSource != op.Source {
		return false
	}
	switch instr.Kind {
	case ir.IRIslandNew:
		return op.CallTarget == "core.island_new"
	case ir.IRIslandReset:
		return op.CallTarget == "core.island_reset"
	case ir.IRCall:
		if instr.Name != op.CallTarget {
			return false
		}
		if !fn.RequiresCallABIDigest {
			return true
		}
		site, found := f.leafPlanSites[index]
		if !found || site.kind != instr.Kind || site.name != instr.Name ||
			site.source != op.Source || site.callABI != instr.CallABIDigest ||
			site.logicalCallABI != instr.LogicalCallABIDigest ||
			site.requiresMemDomain != instr.RequiresMemDomain ||
			site.argSlots != instr.ArgSlots || site.retSlots != instr.RetSlots {
			return false
		}
		if op.RequiresMemDomain {
			return instr.RequiresMemDomain && instr.CallABIDigest != "" &&
				instr.LogicalCallABIDigest == op.LogicalCallABIDigest
		}
		// Pure calls can still need Memory to release consumed heap owners.
		// PLIR has no Memory ABI for them; lowering pins the physical site.
		return true
	default:
		return false
	}
}

func (f *canonicalReleaseFunction) islandResetMatchesV2(fn ir.IRFunc, index int) bool {
	instr := fn.Instrs[index]
	consume := instr.ReleaseConsumePlan
	produce := instr.ReleaseProducePlan
	from, _, fromOK := f.bindingForRef(consume)
	to, _, toOK := f.bindingForRef(produce)
	if !fromOK || !toOK || from.storage != canonicalReleaseStorageIsland ||
		to.storage != canonicalReleaseStorageIsland || consume.PlanID == "" ||
		produce.PlanID == "" || consume.BindingID == produce.BindingID ||
		consume.ActionID != produce.ActionID || consume.ActionSource != produce.ActionSource ||
		instr.HasOwnerToken || instr.HasConsumeOwnerToken || index == 0 {
		return false
	}
	// The predecessor is an affine local. A numeric constant or another owner's
	// local must not acquire authority merely by copying its release annotation.
	return canonicalIslandInputLocalV2(fn, index, from.local)
}

func canonicalIslandInputLocalV2(fn ir.IRFunc, before, want int) bool {
	return canonicalIslandInputSlotLocalV2(fn, before, want, 0)
}

func canonicalIslandInputSlotLocalV2(fn ir.IRFunc, before, want, depth int) bool {
	if want < 0 || want >= fn.LocalSlots {
		return false
	}
	return canonicalIslandInputOriginV2(fn, before, want, depth, nil)
}

func canonicalIslandInputOriginV2(
	fn ir.IRFunc, before, want, depth int, constant *int32,
) bool {
	if before <= 0 || before >= len(fn.Instrs) {
		return false
	}
	labels := map[int]int{}
	for i, instr := range fn.Instrs {
		if instr.Kind == ir.IRLabel {
			if _, duplicate := labels[instr.Label]; duplicate {
				return false
			}
			labels[instr.Label] = i
		}
	}
	preds := make([][]int, len(fn.Instrs))
	for i, instr := range fn.Instrs {
		if instr.Kind == ir.IRJmp || instr.Kind == ir.IRJmpIfZero {
			target, found := labels[instr.Label]
			if !found {
				return false
			}
			preds[target] = append(preds[target], i)
		}
		if instr.Kind != ir.IRJmp && instr.Kind != ir.IRReturn && i+1 < len(fn.Instrs) {
			preds[i+1] = append(preds[i+1], i)
		}
	}
	// Budget guards spill arguments across a conditional edge. Trace exact
	// stack/local copies on every predecessor instead of trusting a nearby
	// store. Cyclic, escaping or overwritten scratch values fail closed.
	type origin struct{ at, slot, local int }
	state := map[origin]uint8{}
	active := map[int]bool{}
	var from func(origin) bool
	from = func(value origin) bool {
		if active[value.at] {
			return false
		}
		if status := state[value]; status != 0 {
			return status == 2
		}
		active[value.at] = true
		defer delete(active, value.at)
		state[value] = 1
		if len(preds[value.at]) == 0 {
			return false
		}
		for _, i := range preds[value.at] {
			instr := fn.Instrs[i]
			next := value
			next.at = i
			if value.local >= 0 {
				if instr.Kind == ir.IRCall || instr.Kind == ir.IRLocalAddr {
					return false
				}
				if instr.Kind == ir.IRStoreLocal && instr.Local == value.local {
					next.local, next.slot = -1, 0
				}
			} else {
				pop, push, known := stackEffect(instr)
				if !known || pop < 0 || push < 0 {
					return false
				}
				if push > value.slot {
					if value.slot == 0 && instr.Kind == ir.IRConstI32 &&
						constant != nil && instr.Imm == *constant {
						continue
					}
					if value.slot != 0 || instr.Kind != ir.IRLoadLocal ||
						instr.Local < 0 || instr.Local >= fn.LocalSlots {
						return false
					}
					if constant == nil && instr.Local == want {
						continue
					}
					next.local, next.slot = instr.Local, 0
				} else {
					next.slot += pop - push
				}
			}
			if !from(next) {
				return false
			}
		}
		state[value] = 2
		return true
	}
	return from(origin{at: before, slot: depth, local: -1})
}

// Follow the produced stack value, not merely a later store with the same local
// number. Cleanup may operate above it, but must not replace or consume it.
func canonicalIslandValueStoredAfterV2(
	fn ir.IRFunc, birthIndex int, binding canonicalReleaseBinding,
) bool {
	return canonicalIslandResultStoredAfterV2(fn, birthIndex, binding, 0)
}

func canonicalIslandResultStoredAfterV2(
	fn ir.IRFunc, birthIndex int, binding canonicalReleaseBinding, slot int,
) bool {
	if binding.slots != 1 || birthIndex < 0 || birthIndex >= len(fn.Instrs) {
		return false
	}
	above := 0
	if fn.Instrs[birthIndex].Kind == ir.IRCall {
		above = fn.Instrs[birthIndex].RetSlots - 1 - slot
		if above < 0 {
			return false
		}
	}
	for index := birthIndex + 1; index < len(fn.Instrs); index++ {
		instr := fn.Instrs[index]
		if next, ok := canonicalIslandBudgetRestoreV2(fn, index, above); ok {
			for spill := index; fn.Instrs[spill].Kind == ir.IRStoreLocal; spill++ {
				if fn.Instrs[spill].Local == binding.local {
					return false
				}
			}
			index = next - 1
			continue
		}
		if instr.Kind == ir.IRStoreLocal && above == 0 {
			return binding.local >= 0 && instr.Local == binding.local
		}
		if instr.Kind == ir.IRReturn {
			for _, result := range instr.IslandResultPlansV2 {
				if result.Plan.BindingID == binding.binding.ID && binding.local == -1 {
					return above == fn.ReturnSlots-1-result.Slot
				}
			}
			return binding.local == -1 && binding.localName == "$return" &&
				above == 0 && fn.ReturnSlots == 1 &&
				instr.ReleaseTransferPlan.BindingID == binding.binding.ID
		}
		if instr.Kind == ir.IRLabel || instr.Kind == ir.IRJmp || instr.Kind == ir.IRJmpIfZero {
			return false
		}
		pop, push, known := stackEffect(instr)
		if !known || pop < 0 || push < 0 || pop > above {
			return false
		}
		above += push - pop
	}
	return false
}

// A checked budget guard preserves the complete stack and clears every scratch
// copy. Treat only that exact sequence as transparent to the produced value.
func canonicalIslandBudgetRestoreV2(fn ir.IRFunc, start, above int) (int, bool) {
	if !fn.Policy.HasBudget || fn.Instrs[start].Kind != ir.IRStoreLocal {
		return 0, false
	}
	guard := start
	for guard < len(fn.Instrs) && fn.Instrs[guard].Kind == ir.IRStoreLocal {
		local := fn.Instrs[guard].Local
		if local < fn.ParamSlots || local >= fn.LocalSlots {
			return 0, false
		}
		guard++
	}
	depth := guard - start
	next := guard + budgetGuardInstrs + 3*depth
	if depth <= above || next >= len(fn.Instrs) {
		return 0, false
	}
	cost, charged := budgetChargeForInstr(fn.Instrs[next].Kind)
	if !charged || !matchesBudgetGuardBefore(fn, next, depth, fn.Policy, cost) {
		return 0, false
	}
	return next, true
}
