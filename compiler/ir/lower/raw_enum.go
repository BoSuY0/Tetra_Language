package lower

import (
	"strings"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/scalar"
	"tetra_language/compiler/sema/semantics"
)

func (l *lowerer) emitStorageZero(kind ir.IRScalarKindV1, at frontend.Position) {
	op := ir.IRConstI32
	if kind == ir.IRScalarI64V1 {
		op = ir.IRConstI64
	}
	l.emit(ir.IRInstr{Kind: op, Pos: at})
}

func (l *lowerer) emitStorageZeroTail(name string, count int, at frontend.Position) {
	// Target-neutral IR must preserve the width of each zero before code generation.
	if count == 0 || l.target != "" && !strings.HasPrefix(l.target, "wasm32-") {
		l.emitZeroSlots(count, at)
		return
	}
	kinds := irScalarKindsForTypeV1(name, l.types, make(map[string]bool))
	if count > len(kinds) {
		l.emitZeroSlots(count-len(kinds), at)
		count = len(kinds)
	}
	for _, kind := range kinds[len(kinds)-count:] {
		l.emitStorageZero(kind, at)
	}
}

func (l *lowerer) fitSumPayload(
	sum, arm string, offset, slots int, at frontend.Position,
) {
	if slots == 0 || !strings.HasPrefix(l.target, "wasm32-") {
		return
	}
	input := irScalarKindsForTypeV1(arm, l.types, make(map[string]bool))
	output := irScalarKindsForTypeV1(sum, l.types, make(map[string]bool))
	if len(input) != slots || offset+slots > len(output) {
		return
	}
	diff := false
	for slot := range input {
		diff = diff || (input[slot] == ir.IRScalarI64V1) != (output[offset+slot] == ir.IRScalarI64V1)
	}
	if !diff {
		return
	}
	base := l.saveStorageValue(arm, slots, at)
	for slot, kind := range input {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base + slot, Pos: at})
		l.reshapeStorageCarrier(kind, output[offset+slot], at)
	}
}

func (l *lowerer) loadRawEnum(
	info *semantics.TypeInfo, layout semantics.StorageLayout, ptr, offset int, at frontend.Position,
) error {
	if err := l.loadFromRaw(layout.TagType, ptr, offset, at); err != nil {
		return err
	}
	rep := semantics.ScalarKind(layout.TagType, l.types)
	if rep.Bits() == 64 {
		l.emit(ir.ScalarInstruction(ir.ScalarCast, rep, scalar.I32, at))
	}
	if info.SlotCount == 1 {
		return nil
	}
	base := l.storageScratch(info.Name, info.SlotCount)
	kinds := irScalarKindsForTypeV1(info.Name, l.types, make(map[string]bool))
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base, Pos: at})
	for slot := 1; slot < info.SlotCount; slot++ {
		l.emitStorageZero(kinds[slot], at)
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + slot, Pos: at})
	}
	err := l.visitRawEnumCases(info, layout, base, at, func(field semantics.StorageField) error {
		if err := l.loadRawValue(
			field.Type, ptr, offset+field.ByteOffset, layout.EncodingLocked, at,
		); err != nil {
			return err
		}
		fieldKinds := irScalarKindsForTypeV1(field.Type, l.types, make(map[string]bool))
		for slot := len(fieldKinds) - 1; slot >= 0; slot-- {
			out := field.SlotOffset + slot
			l.reshapeStorageCarrier(fieldKinds[slot], kinds[out], at)
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + out, Pos: at})
		}
		return nil
	})
	for slot := 0; slot < info.SlotCount; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base + slot, Pos: at})
	}
	return err
}

func (l *lowerer) storeRawEnum(
	info *semantics.TypeInfo, layout semantics.StorageLayout, ptr, offset, value int,
	at frontend.Position,
) error {
	tag := l.types[layout.TagType]
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: ptr, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: value, Pos: at})
	if tag.ScalarBytes == 8 {
		l.emit(ir.ScalarInstruction(ir.ScalarCast, scalar.I32, scalar.U64, at))
	}
	l.emit(ir.IRInstr{
		Kind: ir.IRRawStore, Imm: int32(tag.ScalarBytes), Imm64: uint64(offset), Pos: at,
	})
	kinds := irScalarKindsForTypeV1(info.Name, l.types, make(map[string]bool))
	return l.visitRawEnumCases(info, layout, value, at, func(field semantics.StorageField) error {
		fieldKinds := irScalarKindsForTypeV1(field.Type, l.types, make(map[string]bool))
		for slot, kind := range fieldKinds {
			in := field.SlotOffset + slot
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: value + in, Pos: at})
			l.reshapeStorageCarrier(kinds[in], kind, at)
		}
		base := l.saveStorageValue(field.Type, len(fieldKinds), at)
		return l.storeRawValue(field.Type, ptr, offset+field.ByteOffset, base, layout.EncodingLocked, at)
	})
}

func (l *lowerer) reshapeStorageCarrier(from, to ir.IRScalarKindV1, at frontend.Position) {
	if from == ir.IRScalarI64V1 && to != ir.IRScalarI64V1 {
		l.emit(ir.ScalarInstruction(ir.ScalarCast, scalar.U64, scalar.U32, at))
	}
	if from != ir.IRScalarI64V1 && to == ir.IRScalarI64V1 {
		l.emit(ir.IRInstr{Kind: ir.IRI64FromU32, Pos: at})
	}
}

func (l *lowerer) visitRawEnumCases(
	info *semantics.TypeInfo, layout semantics.StorageLayout, tagLocal int, at frontend.Position,
	visit func(semantics.StorageField) error,
) error {
	if info.SlotCount == 1 {
		return nil
	}
	done := l.newLabel()
	for _, enumCase := range info.EnumCases {
		if len(enumCase.PayloadTypes) == 0 {
			continue
		}
		fields, err := semantics.EnumPayloadStorage(enumCase, layout, l.types)
		if err != nil {
			return err
		}
		next := l.newLabel()
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: tagLocal, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: enumCase.Ordinal, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: next, Pos: at})
		for _, field := range fields {
			if err := visit(field); err != nil {
				return err
			}
		}
		l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: done, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: next, Pos: at})
	}
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: done, Pos: at})
	return nil
}
