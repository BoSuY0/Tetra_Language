package lower

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/scalar"
	"tetra_language/compiler/internal/semantics"
)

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
		kind := ir.IRConstI32
		if kinds[slot] == ir.IRScalarI64V1 {
			kind = ir.IRConstI64
		}
		l.emit(ir.IRInstr{Kind: kind, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + slot, Pos: at})
	}
	err := l.visitRawEnumCases(info, layout, base, at, func(field semantics.StorageField) error {
		if err := l.loadFromRaw(field.Type, ptr, offset+field.ByteOffset, at); err != nil {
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
		return l.storeToRaw(field.Type, ptr, offset+field.ByteOffset, base, at)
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
