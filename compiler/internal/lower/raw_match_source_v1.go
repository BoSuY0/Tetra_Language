package lower

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

type canonicalRawMatchGroupV1 struct {
	instrs        []ir.IRInstr
	consumeOffset int
	produceOffset int
	consumed      string
	produced      string
	scratch       int
	bodyLabels    [2]int
}

func (l *lowerer) lowerRawMatchV1(stmt *frontend.MatchStmt) error {
	f := l.canonicalRelease
	freed, rejected, ok := semantics.CanonicalRawFreeResultMatchV1(stmt)
	if !ok || f == nil || !f.rawTryV1 || !l.inheritedMemoryCallABIV3 {
		return fmt.Errorf("lower: raw match lacks its canonical source lifecycle")
	}
	source := releaseSource(stmt.At)
	op := f.rawMatchOpsV1[source]
	consumes := f.consumeBySource[source]
	if op.RawMatch == nil || len(consumes) != 1 || len(op.Outputs) != 2 {
		return fmt.Errorf("lower: raw match lacks its exact payload plan")
	}
	consume := releasePlanIRRef(consumes[0])
	input, _, inputOK := f.bindingForRef(consume)
	produce, err := f.takeProduce(stmt.At)
	if err != nil {
		return err
	}
	output, _, outputOK := f.bindingForRef(produce)
	pattern := stmt.Cases[rejected].Pattern.(*frontend.EnumCasePatternExpr)
	errorLocal, errorOK := l.locals[pattern.Bindings[1]]
	if !inputOK || !outputOK || input.storage != canonicalReleaseStorageRawFreeResult ||
		input.localName != stmt.Value.(*frontend.IdentExpr).Name || input.slots != 7 ||
		output.storage != canonicalReleaseStorageRawAllocation || output.slots != 5 ||
		output.localName != pattern.Bindings[0] || op.Outputs[0] != output.binding.ValueID ||
		op.Outputs[1] != "local:"+pattern.Bindings[1] || !errorOK ||
		errorLocal.TypeName != "raw.FreeError" || errorLocal.SlotCount != 1 ||
		!semantics.MemoryRawTypeMatchesV1("raw.FreeResult", l.types["raw.FreeResult"]) ||
		!semantics.MemoryRawTypeMatchesV1("raw.FreeError", l.types["raw.FreeError"]) {
		return fmt.Errorf("lower: raw match source/payload authority mismatch")
	}
	f.consumeBySource[source] = nil
	start := len(l.instrs)
	scratch := l.allocScratchSlots(7)
	group := canonicalRawMatchGroupV1{
		consumed: consume.BindingID, produced: produce.BindingID, scratch: scratch,
		bodyLabels: [2]int{l.newLabel(), l.newLabel()},
	}
	clear := func(base, slots int) {
		for offset := 0; offset < slots; offset++ {
			l.emit(ir.IRInstr{Kind: ir.IRConstU64, Pos: stmt.At})
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + offset, Pos: stmt.At})
		}
	}
	// The sealed dispatch holds the wrapper privately while it erases the
	// public source. No case can access that transport record directly.
	for offset := 0; offset < 7; offset++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: input.local + offset, Pos: stmt.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: scratch + offset, Pos: stmt.At})
	}
	clear(input.local, 7)
	group.consumeOffset = len(l.instrs) - start - 1
	l.instrs[len(l.instrs)-1].ReleaseConsumePlan = consume
	freedPrologue := l.newLabel()
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: scratch, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: freedPrologue, Pos: stmt.At})
	for offset := 1; offset < 7; offset++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: scratch + offset, Pos: stmt.At})
	}
	clear(scratch, 7)
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: errorLocal.Base, Pos: stmt.At})
	for offset := 4; offset >= 0; offset-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: output.local + offset, Pos: stmt.At})
	}
	group.produceOffset = len(l.instrs) - start - 1
	l.instrs[len(l.instrs)-1].ReleaseProducePlan = produce
	l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: group.bodyLabels[rejected], Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: freedPrologue, Pos: stmt.At})
	clear(scratch, 7)
	l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: group.bodyLabels[freed], Pos: stmt.At})
	group.instrs = append([]ir.IRInstr(nil), l.instrs[start:]...)
	if f.rawMatchGroupsV1 == nil {
		f.rawMatchGroupsV1 = map[string]canonicalRawMatchGroupV1{}
	}
	if len(f.rawMatchGroupsV1[consume.PlanID].instrs) != 0 ||
		len(f.rawMatchGroupsV1[produce.PlanID].instrs) != 0 {
		return fmt.Errorf("lower: repeated raw match publication")
	}
	f.rawMatchGroupsV1[consume.PlanID], f.rawMatchGroupsV1[produce.PlanID] = group, group
	for i, arm := range stmt.Cases {
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: group.bodyLabels[i], Pos: arm.At})
		for _, statement := range arm.Body {
			if err := l.lowerStmt(statement); err != nil {
				return err
			}
		}
	}
	return nil
}

func (f *canonicalReleaseFunction) canonicalRawMatchGroupValidV1(
	fn ir.IRFunc, index int, ref ir.IRReleasePlanRefV1,
) bool {
	group := f.rawMatchGroupsV1[ref.PlanID]
	offset := group.consumeOffset
	if ref.Role == string(plir.ReleaseUseProduce) {
		offset = group.produceOffset
	} else if ref.Role != string(plir.ReleaseUseConsume) {
		return false
	}
	start, end := index-offset, index-offset+len(group.instrs)
	if !fn.UsesInheritedMemoryBindingV3 || len(group.instrs) == 0 || start < 0 ||
		end > len(fn.Instrs) || !reflect.DeepEqual(fn.Instrs[start:end], group.instrs) ||
		!rawInstructionGroupClosedV1(fn, start, end) {
		return false
	}
	for i, instr := range fn.Instrs {
		if i >= start && i < end {
			continue
		}
		if (instr.Kind == ir.IRLoadLocal || instr.Kind == ir.IRStoreLocal) &&
			instr.Local >= group.scratch && instr.Local < group.scratch+7 {
			return false
		}
		if (instr.Kind == ir.IRJmp || instr.Kind == ir.IRJmpIfZero) &&
			(instr.Label == group.bodyLabels[0] || instr.Label == group.bodyLabels[1]) {
			return false
		}
	}
	return true
}
