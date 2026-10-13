package lower

import (
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
)

// Match the result to its physical CallABI without following a later alias of
// its owner path. A bare Island has no owner-token sidecar. Only the explicit
// successor frame selects this additional result proof.
func (l *lowerer) annotateIslandTryResultStatusV2(instr *ir.IRInstr) {
	f := l.canonicalRelease
	if f == nil || instr == nil || instr.Kind != ir.IRCall ||
		len(instr.IslandResultPlansV2) != 0 || f.sourceCheckedProgramV1 == nil {
		return
	}
	explicit, successor := false, false
	for _, checked := range f.sourceCheckedProgramV1.Funcs {
		if checked.Name == f.name {
			explicit = checked.ExplicitMemoryRuntimeV2
		}
	}
	for _, op := range f.operations {
		successor = successor || op.Note == "Island try checked successor alias"
	}
	ref := instr.ReleaseProducePlan
	if !explicit || !successor || ref.Role != "produce" ||
		ref.DescriptorAction != string(releasecontract.ReleaseActionIsland) {
		return
	}
	sig, found := l.funcs[instr.Name]
	if !found || sig.ReturnType != "island" || sig.ThrowsType == "" || sig.Async {
		return
	}
	abi, err := deriveLinuxX64OwnerTokenLoweringABI(instr.Name, sig, l.types,
		l.releaseDescriptors, l.target, l.physicalOwnerTokenEnabled)
	if err != nil || abi == nil || !abi.contract.Throws ||
		abi.
			contract.ResultSlotCount != instr.RetSlots || len(abi.contract.ResultSlots) != instr.RetSlots ||
		abi.contract.StatusSlot != instr.RetSlots-1 || abi.contract.StatusSlot <= 0 ||
		abi.contract.
			Digest != instr.CallABIDigest || abi.contract.LogicalDigest != instr.LogicalCallABIDigest {
		return
	}
	resultSlot := -1
	for index, slot := range abi.contract.ResultSlots {
		if slot.Slot != index {
			return
		}
		if slot.Kind == callabi.LinuxX64SlotResultValueV2 {
			if resultSlot >= 0 || index >= abi.contract.StatusSlot {
				return
			}
			resultSlot = index
		}
		if slot.
			Kind == callabi.LinuxX64SlotResultTokenV2 || slot.Kind == callabi.LinuxX64SlotErrorTokenV2 {
			return
		}
	}
	if resultSlot < 0 {
		return
	}
	plan, planned := f.expected[ref.PlanID]
	binding := f.bindings[ref.BindingID]
	op, called := f.operations[ref.ActionID]
	if !planned || ref != releasePlanIRRef(plan) || !called || op.CallTarget != instr.Name ||
		op.Source != releaseSource(instr.Pos) || binding.storage != canonicalReleaseStorageIsland ||
		binding.slots != 1 || len(binding.binding.Tokens) != 0 {
		return
	}
	instr.IslandResultPlansV2 = []ir.IRIslandResultPlanV2{{
		Slot: resultSlot, StatusSlot: abi.contract.StatusSlot, Plan: ref,
	}}
}

func (l *lowerer) emitIslandTryReplacementV2(
	stmt *frontend.AssignStmt, target lvalueInfo,
) (bool, error) {
	f := l.canonicalRelease
	if f ==
		nil || stmt == nil || target.Global || target.TypeName != "island" || target.SlotCount != 1 {
		return false, nil
	}
	owner, named := stmt.Target.(*frontend.IdentExpr)
	tried, throwing := stmt.Value.(*frontend.TryExpr)
	if !named || !throwing {
		return false, nil
	}
	call, direct := tried.X.(*frontend.CallExpr)
	if !direct {
		return false, nil
	}
	drops, births := f.dropBySource[releaseSource(stmt.At)], f.produceBySource[releaseSource(call.At)]
	if len(drops) != 1 || len(births) != 1 || len(f.transferBySource[releaseSource(stmt.At)]) != 0 ||
		len(f.produceBySource[releaseSource(stmt.At)]) != 0 {
		return false, nil
	}
	old, next := f.bindings[drops[0].BindingID], f.bindings[births[0].BindingID]
	_, nextPath, nextNamed := strings.Cut(next.binding.ValueID, ":")
	base, synthetic := canonicalOverwriteAllocationLocal(nextPath)
	if old.localName != owner.Name || next.localName != owner.Name || old.local != target.Base ||
		next.local != target.Base || old.storage != canonicalReleaseStorageIsland ||
		next.storage != canonicalReleaseStorageIsland || old.binding.ID == next.binding.ID ||
		!nextNamed || !synthetic || base != owner.Name ||
		old.binding.DescriptorID != next.binding.DescriptorID {
		return false, nil
	}
	slots, err := l.lowerExprAs(stmt.Value, target.TypeName)
	if err != nil {
		return true, err
	}
	if slots != 1 {
		return true, canonicalReleaseUnsupported(f.name, "Island try replacement RHS slot")
	}
	if err := l.emitAggregateOverwriteDropsV1(stmt.At); err != nil {
		return true, err
	}
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: target.Base, Pos: stmt.At})
	return true, nil
}

func (l *lowerer) bindIslandTryReplacementDropV2(
	drop allocplan.ReleasePlanV1, binding canonicalReleaseBinding,
) (canonicalReleaseBinding, bool, error) {
	local, found := l.locals[binding.localName]
	if !found || local.TypeName != "island" || local.SlotCount != 1 ||
		strings.Contains(binding.localName, ".") {
		return binding, false, nil
	}
	if binding.local != local.Base || binding.slots != 1 || len(binding.islandGuards) != 0 {
		return binding, true, canonicalReleaseUnsupported(l.canonicalRelease.name,
			"Island try replacement owner layout")
	}
	l.canonicalRelease.bindings[drop.BindingID] = binding
	return binding, true, nil
}

// The success-only result remains on the stack while the exact predecessor
// slot is loaded and freed. The physical result proof checks both call
// outcomes, so this adjacent store cannot occur on the exceptional edge.
func (f *canonicalReleaseFunction) islandTryReplacementDroppedV2(
	fn ir.IRFunc, dropIndex int, old canonicalReleaseBinding,
) bool {
	if f == nil || dropIndex <= 0 || dropIndex+2 >= len(fn.Instrs) ||
		old.storage != canonicalReleaseStorageIsland || len(old.islandGuards) != 0 ||
		strings.Contains(old.localName, ".") || old.local < 0 ||
		fn.Instrs[dropIndex-1].Kind != ir.IRLoadLocal || fn.Instrs[dropIndex-1].Local != old.local ||
		fn.Instrs[dropIndex+1].Kind != ir.IRIslandFree ||
		fn.Instrs[dropIndex+1].ReleasePlan != fn.Instrs[dropIndex].ReleasePlan ||
		fn.Instrs[dropIndex+2].Kind != ir.IRStoreLocal || fn.Instrs[dropIndex+2].Local != old.local {
		return false
	}
	oldCall, nextCall, initialStore := -1, -1, -1
	for index := 0; index < dropIndex; index++ {
		instr := fn.Instrs[index]
		if instr.Kind == ir.IRLocalAddr && instr.Local == old.local {
			return false
		}
		if instr.Kind == ir.IRStoreLocal && instr.Local == old.local {
			if initialStore >= 0 {
				return false
			}
			initialStore = index
		}
		if instr.Kind != ir.IRCall {
			continue
		}
		for _, result := range instr.IslandResultPlansV2 {
			binding := f.bindings[result.Plan.BindingID]
			_, path, named := strings.Cut(binding.binding.ValueID, ":")
			base, synthetic := canonicalOverwriteAllocationLocal(path)
			if binding.local != old.local || binding.storage != canonicalReleaseStorageIsland ||
				binding.binding.ValueID != old.binding.ValueID &&
					(!named || !synthetic || base != old.localName) {
				continue
			}
			if result.StatusSlot != instr.RetSlots-1 || result.StatusSlot <= 0 ||
				result.Plan.Role != "produce" || binding.binding.DescriptorID != old.binding.DescriptorID ||
				!f.islandProduceMatchesV2(fn, index, binding, result.Plan) {
				return false
			}
			if binding.binding.ID == old.binding.ID {
				if oldCall >= 0 {
					return false
				}
				oldCall = index
			} else {
				if nextCall >= 0 {
					return false
				}
				nextCall = index
			}
		}
	}
	return oldCall >= 0 && initialStore > oldCall && nextCall > initialStore &&
		canonicalIslandOverwriteDominatesV2(fn, initialStore, dropIndex) &&
		canonicalIslandInputLocalV2(fn, dropIndex, old.local)
}
