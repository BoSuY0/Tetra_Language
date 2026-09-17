package lower

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
)

type canonicalRawFreeGroupV1 struct {
	instrs       []ir.IRInstr
	nativeOffset int
	consumed     string
}

func (l *lowerer) lowerRawFreeResultV1(call *frontend.CallExpr) (int, error) {
	f := l.canonicalRelease
	if f == nil || !f.rawTryV1 || !l.inheritedMemoryCallABIV3 || len(call.Args) != 2 {
		return 0, fmt.Errorf("lower: raw free lacks its canonical lifecycle")
	}
	owner, named := call.Args[0].(*frontend.IdentExpr)
	consumes := f.consumeBySource[releaseSource(call.At)]
	if !named || len(consumes) != 1 {
		return 0, fmt.Errorf("lower: raw free requires one planned local owner")
	}
	consume := releasePlanIRRef(consumes[0])
	input, _, ok := f.bindingForRef(consume)
	if !ok || input.storage != canonicalReleaseStorageRawAllocation || input.localName != owner.Name {
		return 0, fmt.Errorf("lower: raw free input authority mismatch")
	}
	produce, err := f.takeProduce(call.At)
	if err != nil {
		return 0, err
	}
	output, _, ok := f.bindingForRef(produce)
	if !ok || output.storage != canonicalReleaseStorageRawFreeResult || output.slots != 7 {
		return 0, fmt.Errorf("lower: raw free lacks a conditional result wrapper")
	}
	f.consumeBySource[releaseSource(call.At)] = nil
	if err := l.emitRawOwnerLoanCleanupV1(input.binding.ID, "free", call.At); err != nil {
		return 0, err
	}
	start := len(l.instrs)
	for offset := 0; offset < 5; offset++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: input.local + offset, Pos: call.At})
	}
	if slots, err := l.lowerExpr(call.Args[1]); err != nil || slots != 1 {
		if err != nil {
			return 0, err
		}
		return 0, fmt.Errorf("lower: raw free capability width mismatch")
	}
	nativeOffset := len(l.instrs) - start
	l.emit(ir.IRInstr{Kind: ir.IRRawFreeV1, ReleasePlan: produce,
		ReleaseConsumePlan: consume, Pos: call.At})
	scratch := l.allocScratchSlots(6)
	for offset := 5; offset >= 0; offset-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: scratch + offset, Pos: call.At})
	}
	// Both outcomes have consumed the source record. A rejected owner now
	// belongs exclusively to the result wrapper in this same call frame.
	for offset := 0; offset < 5; offset++ {
		l.emit(ir.IRInstr{Kind: ir.IRConstU64, Pos: call.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: input.local + offset, Pos: call.At})
	}
	// Trusted IRRawFreeV1 returns either six zero words or the packed
	// (rejected | capability_denied<<32) word followed by the exact owner.
	// The source error has ordinal zero; it occupies a separate seventh word.
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: scratch, Pos: call.At})
	l.emit(ir.IRInstr{Kind: ir.IRTestBitI64, Imm: 0, Pos: call.At})
	for offset := 1; offset < 6; offset++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: scratch + offset, Pos: call.At})
	}
	l.emit(ir.IRInstr{Kind: ir.IRConstU64, Pos: call.At})
	// Once the result is on the evaluation stack, erase the private transport
	// record as well. A retired frame must not retain another authority copy.
	for offset := 0; offset < 6; offset++ {
		l.emit(ir.IRInstr{Kind: ir.IRConstU64, Pos: call.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: scratch + offset, Pos: call.At})
	}
	if f.rawFreeGroupsV1 == nil {
		f.rawFreeGroupsV1 = map[string]canonicalRawFreeGroupV1{}
	}
	if len(f.rawFreeGroupsV1[produce.PlanID].instrs) != 0 {
		return 0, fmt.Errorf("lower: repeated raw free result publication")
	}
	f.rawFreeGroupsV1[produce.PlanID] = canonicalRawFreeGroupV1{
		instrs:       append([]ir.IRInstr(nil), l.instrs[start:]...),
		nativeOffset: nativeOffset, consumed: consume.BindingID,
	}
	return 7, nil
}

func (f *canonicalReleaseFunction) canonicalRawFreeGroupValidV1(fn ir.IRFunc, index int) bool {
	if index < 0 || index >= len(fn.Instrs) || !fn.UsesInheritedMemoryBindingV3 {
		return false
	}
	instr := fn.Instrs[index]
	group := f.rawFreeGroupsV1[instr.ReleasePlan.PlanID]
	start := index - group.nativeOffset
	end := start + len(group.instrs)
	binding, _, ok := f.bindingForRef(instr.ReleasePlan)
	input, _, inputOK := f.bindingForRef(instr.ReleaseConsumePlan)
	if !ok || !inputOK || instr.Kind != ir.IRRawFreeV1 || len(group.instrs) == 0 ||
		start < 0 || end+7 > len(fn.Instrs) || input.binding.ID != group.consumed ||
		binding.storage != canonicalReleaseStorageRawFreeResult || binding.slots != 7 ||
		input.storage != canonicalReleaseStorageRawAllocation || input.slots != 5 ||
		!reflect.DeepEqual(fn.Instrs[start:end], group.instrs) ||
		!rawInstructionGroupClosedV1(fn, start, end+7) {
		return false
	}
	for offset := 0; offset < 7; offset++ {
		store := fn.Instrs[end+offset]
		if !reflect.DeepEqual(store, ir.IRInstr{
			Kind: ir.IRStoreLocal, Local: binding.local + 6 - offset, Pos: store.Pos,
		}) {
			return false
		}
	}
	return true
}

func rawInstructionGroupClosedV1(fn ir.IRFunc, start, end int) bool {
	labels := map[int]bool{}
	for _, instr := range fn.Instrs[start:end] {
		if instr.Kind == ir.IRLabel {
			labels[instr.Label] = true
		}
	}
	for index, instr := range fn.Instrs {
		if index >= start && index < end {
			continue
		}
		if (instr.Kind == ir.IRJmp || instr.Kind == ir.IRJmpIfZero) && labels[instr.Label] {
			return false
		}
	}
	return true
}

func (l *lowerer) emitCanonicalRawFreeResultDropV1(
	binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1, pos frontend.Position,
) error {
	f := l.canonicalRelease
	if binding.storage != canonicalReleaseStorageRawFreeResult || binding.slots != 7 ||
		len(f.cleanupGroupsV1[ref.PlanID]) != 0 {
		return fmt.Errorf("lower: invalid or repeated raw free result cleanup")
	}
	if f.rawFreedBindingsV1[binding.binding.ID] {
		l.emitRawFreedCleanupV1(binding, ref, pos)
		return nil
	}
	start, skipped := len(l.instrs), l.newLabel()
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: skipped, Pos: pos})
	for offset := 1; offset <= 5; offset++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local + offset, Pos: pos})
	}
	l.emit(ir.IRInstr{Kind: ir.IRRawDropV1, ReleasePlan: ref, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: skipped, Pos: pos})
	for offset := 0; offset < 7; offset++ {
		l.emit(ir.IRInstr{Kind: ir.IRConstU64, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: binding.local + offset, Pos: pos})
	}
	if f.cleanupGroupsV1 == nil {
		f.cleanupGroupsV1 = map[string][]ir.IRInstr{}
	}
	f.cleanupGroupsV1[ref.PlanID] = append([]ir.IRInstr(nil), l.instrs[start:]...)
	return nil
}

func (f *canonicalReleaseFunction) rawFreeResultCleanupBoundsV1(
	fn ir.IRFunc, index int,
) (int, int, bool) {
	if index < 7 || index >= len(fn.Instrs) || fn.Instrs[index].Kind != ir.IRRawDropV1 {
		return 0, 0, false
	}
	ref := fn.Instrs[index].ReleasePlan
	group := f.cleanupGroupsV1[ref.PlanID]
	start, end := index-7, index-7+len(group)
	binding, _, ok := f.bindingForRef(ref)
	if !ok || binding.storage != canonicalReleaseStorageRawFreeResult || len(group) != 23 ||
		end > len(fn.Instrs) || !reflect.DeepEqual(fn.Instrs[start:end], group) ||
		!rawInstructionGroupClosedV1(fn, start, end) {
		return 0, 0, false
	}
	return start, end, true
}
