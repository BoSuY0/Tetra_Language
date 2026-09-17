package lower

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
)

func (l *lowerer) lowerRawTryAllocateV1(
	attempt *frontend.TryExpr, call *frontend.CallExpr,
) (int, error) {
	f := l.canonicalRelease
	if f == nil || !f.rawTryV1 || !l.inheritedMemoryCallABIV3 || len(call.Args) != 3 ||
		l.throwsType != "raw.AllocateError" || l.throwErrorSlots != 2 || l.throwCompact ||
		f.rawTrySourceV1[releaseSource(call.At)] != releaseSource(attempt.At) {
		return 0, fmt.Errorf("lower: raw allocation lacks its canonical exceptional edge")
	}
	ref, err := f.takeProduce(call.At)
	if err != nil {
		return 0, err
	}
	binding, _, ok := f.bindingForRef(ref)
	if !ok || ref.PlanID == "" || binding.storage != canonicalReleaseStorageRawAllocation {
		return 0, fmt.Errorf("lower: raw allocation lacks its conditional local birth")
	}
	for i, arg := range call.Args {
		slots, err := l.lowerExpr(arg)
		if err != nil {
			return 0, err
		}
		if slots != []int{2, 2, 1}[i] {
			return 0, fmt.Errorf("lower: raw allocation argument %d has an invalid width", i)
		}
	}
	start := len(l.instrs)
	l.emit(ir.IRInstr{Kind: ir.IRRawAllocateV1, ReleasePlan: ref, Pos: call.At})
	success := l.newLabel()
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: success, Pos: attempt.At})
	for slot := 1; slot >= 0; slot-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.throwScratchBase + slot, Pos: attempt.At})
	}
	for slot := 0; slot < 5; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.ensureDiscardLocal(), Pos: attempt.At})
	}
	if err := l.emitCanonicalReleaseCleanup("try", attempt.At); err != nil {
		return 0, err
	}
	l.emitZeroSlots(l.throwSuccessSlots, attempt.At)
	for slot := 0; slot < 2; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: l.throwScratchBase + slot, Pos: attempt.At})
	}
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 1, Pos: attempt.At})
	l.emitFunctionTempRegionReset(attempt.At)
	l.emit(ir.IRInstr{Kind: ir.IRReturn, Pos: attempt.At})
	// Only linear emitter accounting sees this padding. The successful branch
	// retains the five owner words and two inactive error words from the call.
	l.emitZeroSlots(7, attempt.At)
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: success, Pos: attempt.At})
	for slot := 0; slot < 2; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.ensureDiscardLocal(), Pos: attempt.At})
	}
	if f.rawTryGroupsV1 == nil {
		f.rawTryGroupsV1 = map[string][]ir.IRInstr{}
	}
	if len(f.rawTryGroupsV1[ref.PlanID]) != 0 {
		return 0, fmt.Errorf("lower: duplicate raw allocation outcome emission")
	}
	f.rawTryGroupsV1[ref.PlanID] = append([]ir.IRInstr(nil), l.instrs[start:]...)
	return 5, nil
}

func (f *canonicalReleaseFunction) canonicalRawAllocationBirthValidV1(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1,
) bool {
	group := f.rawTryGroupsV1[ref.PlanID]
	end := index + len(group)
	if !fn.UsesInheritedMemoryBindingV3 || binding.slots != 5 || len(group) < 2 || index < 0 ||
		end+5 > len(fn.Instrs) || group[0].Kind != ir.IRRawAllocateV1 ||
		group[0].ReleasePlan != ref ||
		!reflect.DeepEqual(fn.Instrs[index:end], group) {
		return false
	}
	for offset := 0; offset < 5; offset++ {
		store := fn.Instrs[end+offset]
		if !reflect.DeepEqual(store, ir.IRInstr{
			Kind: ir.IRStoreLocal, Local: binding.local + 4 - offset, Pos: store.Pos,
		}) {
			return false
		}
	}
	labels := map[int]bool{}
	for _, instr := range group {
		if instr.Kind == ir.IRLabel {
			labels[instr.Label] = true
		}
	}
	for i, instr := range fn.Instrs {
		if i >= index && i < end {
			continue
		}
		if (instr.Kind == ir.IRJmp || instr.Kind == ir.IRJmpIfZero) && labels[instr.Label] {
			return false
		}
	}
	return true
}

func (l *lowerer) emitCanonicalRawAllocationDropV1(
	binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1, pos frontend.Position,
) error {
	if binding.storage != canonicalReleaseStorageRawAllocation || binding.slots != 5 ||
		len(l.canonicalRelease.cleanupGroupsV1[ref.PlanID]) != 0 {
		return fmt.Errorf("lower: invalid or repeated raw allocation cleanup")
	}
	if err := l.emitRawOwnerLoanCleanupV1(binding.binding.ID, "drop", pos); err != nil {
		return err
	}
	start := len(l.instrs)
	for offset := 0; offset < 5; offset++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local + offset, Pos: pos})
	}
	l.emit(ir.IRInstr{Kind: ir.IRRawDropV1, ReleasePlan: ref, Pos: pos})
	for offset := 0; offset < 5; offset++ {
		l.emit(ir.IRInstr{Kind: ir.IRConstU64, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: binding.local + offset, Pos: pos})
	}
	if l.canonicalRelease.cleanupGroupsV1 == nil {
		l.canonicalRelease.cleanupGroupsV1 = map[string][]ir.IRInstr{}
	}
	l.canonicalRelease.cleanupGroupsV1[ref.PlanID] = append([]ir.IRInstr(nil), l.instrs[start:]...)
	return nil
}
