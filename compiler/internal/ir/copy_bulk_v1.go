package ir

import (
	"reflect"
	"strings"
)

// CopyBulkElementShiftV1 accepts only primitive operations with no retain or
// release effect. A collection record operation must keep its element path.
func CopyBulkElementShiftV1(load, store IRInstrKind) (int32, bool) {
	switch {
	case (load == IRIndexLoadU8 || load == IRIndexLoadU8Unchecked) && store == IRIndexStoreU8:
		return 0, true
	case (load == IRIndexLoadU16 || load == IRIndexLoadU16Unchecked) && store == IRIndexStoreU16:
		return 1, true
	case (load == IRIndexLoadI32 || load == IRIndexLoadI32Unchecked) && store == IRIndexStoreI32:
		return 2, true
	default:
		return 0, false
	}
}

const CopyBulkProofLoopInstructionsV1 = 23

// ProofLoopV1 exposes every source read, destination write and loop bound to
// the existing stack-IR validators. Budgeted copies must keep their original
// per-element charges and must not use the target-late operation.
func (op IRBulkCopyV1) ProofLoopV1() []IRInstr {
	load, store := IRIndexLoadU8Unchecked, IRIndexStoreU8
	switch op.ElementShift {
	case 1:
		load, store = IRIndexLoadU16Unchecked, IRIndexStoreU16
	case 2:
		load, store = IRIndexLoadI32Unchecked, IRIndexStoreI32
	}
	code := []IRInstr{
		{Kind: IRConstI32},
		{Kind: IRStoreLocal, Local: op.IndexLocal},
		{Kind: IRLabel, Label: op.StartLabel},
		{Kind: IRLoadLocal, Local: op.IndexLocal},
		{Kind: IRLoadLocal, Local: op.SourceLengthLocal},
		{Kind: IRCmpLtI32},
		{Kind: IRJmpIfZero, Label: op.EndLabel},
		{Kind: IRLoadLocal, Local: op.SourcePointerLocal},
		{Kind: IRLoadLocal, Local: op.SourceLengthLocal},
		{Kind: IRLoadLocal, Local: op.IndexLocal},
		{Kind: load, ProofID: op.ProofID},
		{Kind: IRStoreLocal, Local: op.ValueLocal},
		{Kind: IRLoadLocal, Local: op.DestinationPointerLocal},
		{Kind: IRLoadLocal, Local: op.DestinationLengthLocal},
		{Kind: IRLoadLocal, Local: op.IndexLocal},
		{Kind: IRLoadLocal, Local: op.ValueLocal},
		{Kind: store},
		{Kind: IRLoadLocal, Local: op.IndexLocal},
		{Kind: IRConstI32, Imm: 1},
		{Kind: IRAddI32},
		{Kind: IRStoreLocal, Local: op.IndexLocal},
		{Kind: IRJmp, Label: op.StartLabel},
		{Kind: IRLabel, Label: op.EndLabel},
	}
	for i := range code {
		code[i].Pos = op.Pos
	}
	return code
}

// MatchCopyBulkV1 fails closed on a changed loop, release annotation, observed
// scratch slot, incoming branch or policy budget. It grants no new source
// admission or bounds-proof authority.
func MatchCopyBulkV1(fn IRFunc, at int) (IRBulkCopyV1, bool) {
	if fn.Policy.HasBudget || at < 0 || at > len(fn.Instrs)-CopyBulkProofLoopInstructionsV1 {
		return IRBulkCopyV1{}, false
	}
	loop := fn.Instrs[at : at+CopyBulkProofLoopInstructionsV1]
	shift, ok := CopyBulkElementShiftV1(loop[10].Kind, loop[16].Kind)
	if !ok || !strings.HasPrefix(loop[10].ProofID, "proof:copy-loop:") {
		return IRBulkCopyV1{}, false
	}
	op := IRBulkCopyV1{
		SourcePointerLocal: loop[7].Local, SourceLengthLocal: loop[4].Local,
		DestinationPointerLocal: loop[12].Local, DestinationLengthLocal: loop[13].Local,
		IndexLocal: loop[1].Local, ValueLocal: loop[11].Local,
		StartLabel: loop[2].Label, EndLabel: loop[22].Label,
		ElementShift: shift, ProofID: loop[10].ProofID, Pos: loop[0].Pos,
	}
	if op.StartLabel < 0 || op.EndLabel < 0 || op.StartLabel == op.EndLabel ||
		!reflect.DeepEqual(loop, op.ProofLoopV1()) {
		return IRBulkCopyV1{}, false
	}
	seen := map[int]bool{}
	for _, local := range []int{op.SourcePointerLocal, op.SourceLengthLocal,
		op.DestinationPointerLocal, op.DestinationLengthLocal, op.IndexLocal, op.ValueLocal} {
		if local < 0 || local >= fn.LocalSlots || seen[local] {
			return IRBulkCopyV1{}, false
		}
		seen[local] = true
	}
	for i, instr := range fn.Instrs {
		if i >= at && i < at+len(loop) {
			continue
		}
		if copyBulkScratchObservedV1(reflect.ValueOf(instr), op.IndexLocal, op.ValueLocal) {
			return IRBulkCopyV1{}, false
		}
		switch instr.Kind {
		case IRLocalAddr:
			// A raw local address can expose adjacent scratch storage too.
			return IRBulkCopyV1{}, false
		case IRStackSliceU8, IRStackSliceU16, IRStackSliceI32:
			if (op.IndexLocal >= instr.Local && op.IndexLocal-instr.Local < instr.ArgSlots) ||
				(op.ValueLocal >= instr.Local && op.ValueLocal-instr.Local < instr.ArgSlots) {
				return IRBulkCopyV1{}, false
			}
		case IRLabel, IRJmp, IRJmpIfZero:
			if instr.Label == op.StartLabel || instr.Label == op.EndLabel {
				return IRBulkCopyV1{}, false
			}
		}
	}
	return op, true
}

// Include local references carried in ownership, raw-bounds and collection
// metadata, not only ordinary load/store instructions. Unrecognized metadata
// never supplies permission to discard a scratch result.
func copyBulkScratchObservedV1(value reflect.Value, index, element int) bool {
	switch value.Kind() {
	case reflect.Struct:
		typ := value.Type()
		for i := 0; i < value.NumField(); i++ {
			field := value.Field(i)
			name := typ.Field(i).Name
			if strings.HasSuffix(name, "Local") && field.Kind() == reflect.Int &&
				(int(field.Int()) == index || int(field.Int()) == element) {
				return true
			}
			if strings.HasSuffix(name, "Locals") && field.Kind() == reflect.Slice {
				for j := 0; j < field.Len(); j++ {
					if field.Index(j).Kind() == reflect.Int &&
						(int(field.Index(j).Int()) == index || int(field.Index(j).Int()) == element) {
						return true
					}
				}
			}
			if copyBulkScratchObservedV1(field, index, element) {
				return true
			}
		}
	case reflect.Slice:
		if value.Type().Elem().Kind() == reflect.Struct {
			for i := 0; i < value.Len(); i++ {
				if copyBulkScratchObservedV1(value.Index(i), index, element) {
					return true
				}
			}
		}
	}
	return false
}
