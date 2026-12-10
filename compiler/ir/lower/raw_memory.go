package lower

import (
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/scalar"
	"tetra_language/compiler/sema/semantics"
)

func (l *lowerer) lowerBitPack(e *frontend.CallExpr) (int, error) {
	name, err := l.inferExprType(e.Args[0])
	if err != nil {
		return 0, err
	}
	kind := semantics.ScalarKind(name, l.types)
	shift, mask, err := semantics.BitPackingRange(e, kind.Bits())
	if err != nil {
		return 0, err
	}
	if _, err := l.lowerExpr(e.Args[0]); err != nil {
		return 0, err
	}
	l.emitScalarLiteral(name, ^(mask<<shift)&kind.MaxInteger(), e.At)
	l.emit(ir.ScalarInstruction(ir.ScalarAnd, kind, scalar.Invalid, e.At))
	if _, err := l.lowerExpr(e.Args[1]); err != nil {
		return 0, err
	}
	l.emitScalarLiteral(name, mask, e.At)
	l.emit(ir.ScalarInstruction(ir.ScalarAnd, kind, scalar.Invalid, e.At))
	if shift != 0 {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(shift), Pos: e.At})
		l.emit(ir.ScalarInstruction(ir.ScalarShl, kind, scalar.I32, e.At))
	}
	l.emit(ir.ScalarInstruction(ir.ScalarOr, kind, scalar.Invalid, e.At))
	return 1, nil
}

func (l *lowerer) lowerRawMethod(call *frontend.CallExpr, op string) (int, error) {
	pointer, err := l.inferExprType(call.Args[0])
	if err != nil {
		return 0, err
	}
	elem, _, ok := semantics.RawPointerElement(pointer)
	if !ok {
		return 0, lowerUnsupportedError(call.At, "expected a typed raw pointer")
	}
	slots, err := l.lowerExpr(call.Args[0])
	if err != nil {
		return 0, err
	}
	if slots != 1 {
		return 0, lowerUnsupportedError(call.At, "pointer operand must use one slot")
	}
	if op == "offset" {
		return l.lowerRawOffset(call, elem)
	}
	if op == "slice" {
		if _, err := l.lowerExprAs(call.Args[1], "i32"); err != nil {
			return 0, err
		}
		shift := int32(0)
		switch elem {
		case "u16":
			shift = 1
		case "i32":
			shift = 2
		}
		l.emit(ir.IRInstr{Kind: ir.IRRawSliceFromParts, Imm: shift, ArgSlots: 2, Pos: call.At})
		return 2, nil
	}
	base := l.allocScratchSlots(1)
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base, Pos: call.At})
	switch op {
	case "read":
		err := l.loadFromRaw(elem, base, 0, call.At)
		return l.types[elem].SlotCount, err
	case "write":
		valueSlots, err := l.lowerExprAs(call.Args[1], elem)
		if err != nil {
			return 0, err
		}
		if valueSlots != l.types[elem].SlotCount {
			return 0, lowerUnsupportedError(call.At, "pointer write value slot mismatch")
		}
		value := l.saveStorageValue(elem, valueSlots, call.At)
		return 0, l.storeToRaw(elem, base, 0, value, call.At)
	}
	return 0, lowerUnsupportedError(call.At, "unknown raw pointer operation %q", op)
}

func (l *lowerer) lowerRawOffset(call *frontend.CallExpr, elem string) (int, error) {
	layout, err := semantics.LayoutOf(elem, l.types)
	if err != nil {
		return 0, err
	}
	offsetType, err := l.inferExprType(call.Args[1])
	if err != nil {
		return 0, err
	}
	slots, err := l.lowerExpr(call.Args[1])
	if err != nil {
		return 0, err
	}
	if slots != 1 {
		return 0, lowerUnsupportedError(call.At, "pointer offset must use one slot")
	}
	native := semantics.ScalarKind("usize", l.types)
	offset := semantics.ScalarKind(offsetType, l.types)
	if native != offset {
		l.emit(ir.ScalarInstruction(ir.ScalarCast, offset, native, call.At))
	}
	if layout.Size != 1 {
		l.emitScalarLiteral("usize", uint64(layout.Size), call.At)
		l.emit(ir.ScalarInstruction(ir.ScalarMul, native, scalar.Invalid, call.At))
	}
	l.emit(ir.ScalarInstruction(ir.ScalarAdd, native, scalar.Invalid, call.At))
	return 1, nil
}

func (l *lowerer) storageScratch(name string, slots int) int {
	base := l.allocScratchSlots(slots)
	kinds := irScalarKindsForTypeV1(name, l.types, make(map[string]bool))
	if l.storageScratchKinds == nil {
		l.storageScratchKinds = make(map[int]ir.IRScalarKindV1)
	}
	for slot, kind := range kinds {
		if slot < slots {
			l.storageScratchKinds[base+slot] = kind
		}
	}
	return base
}

func (l *lowerer) saveStorageValue(name string, slots int, at frontend.Position) int {
	base := l.storageScratch(name, slots)
	for slot := slots - 1; slot >= 0; slot-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + slot, Pos: at})
	}
	return base
}

func (l *lowerer) loadRawLane(ptr, offset, width int, signed bool, at frontend.Position) {
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: ptr, Pos: at})
	if signed && width < 4 {
		width = -width
	}
	l.emit(ir.IRInstr{Kind: ir.IRRawLoad, Imm: int32(width), Imm64: uint64(offset), Pos: at})
}

func (l *lowerer) storeRawLane(ptr, offset, width, value int, at frontend.Position) {
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: ptr, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: value, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRRawStore, Imm: int32(width), Imm64: uint64(offset), Pos: at})
}

func (l *lowerer) loadFromRaw(name string, ptr, offset int, at frontend.Position) error {
	return l.loadRawValue(name, ptr, offset, false, at)
}

func (l *lowerer) loadRawValue(
	name string, ptr, offset int, locked bool, at frontend.Position,
) error {
	layout, err := semantics.LayoutOfWithLock(name, l.types, locked)
	if err != nil {
		return err
	}
	info := l.types[name]
	if layout.BoolSum != 0 {
		l.loadRawBoolSum(info.Kind == semantics.TypeOptional, layout.BoolSum, ptr, offset, at)
		return nil
	}
	if info.ScalarAlign > 0 {
		l.loadRawLane(ptr, offset, layout.Size, semantics.ScalarKind(name, l.types).Signed(), at)
		return nil
	}
	switch info.Kind {
	case semantics.TypeUnit:
		return nil
	case semantics.TypeUnion:
		for i := range layout.Size {
			l.loadRawLane(ptr, offset+i, 1, false, at)
		}
		return nil
	case semantics.TypeArray:
		l.loadRawAddress(ptr, offset, at)
		l.emitScalarLiteral("i32", uint64(info.ArrayLen), at)
		return nil
	case semantics.TypeEnum:
		return l.loadRawEnum(info, layout, ptr, offset, at)
	}
	fields := layout.Fields
	if info.Kind == semantics.TypeOptional {
		fields = []semantics.StorageField{fields[1], fields[0]} // Tag last in logical slots.
	}
	for _, field := range fields {
		if err := l.loadRawValue(
			field.Type, ptr, offset+field.ByteOffset, layout.EncodingLocked, at,
		); err != nil {
			return err
		}
	}
	return nil
}

func (l *lowerer) loadRawAddress(ptr, offset int, at frontend.Position) {
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: ptr, Pos: at})
	if offset != 0 {
		l.emitScalarLiteral("usize", uint64(offset), at)
		rep := semantics.ScalarKind("usize", l.types)
		l.emit(ir.ScalarInstruction(ir.ScalarAdd, rep, scalar.Invalid, at))
	}
}

func (l *lowerer) storeToRaw(name string, ptr, offset, value int, at frontend.Position) error {
	return l.storeRawValue(name, ptr, offset, value, false, at)
}

func (l *lowerer) storeRawValue(
	name string, ptr, offset, value int, locked bool, at frontend.Position,
) error {
	layout, err := semantics.LayoutOfWithLock(name, l.types, locked)
	if err != nil {
		return err
	}
	info := l.types[name]
	if layout.BoolSum != 0 {
		l.storeRawBoolSum(info.Kind == semantics.TypeOptional, layout.BoolSum, ptr, offset, value, at)
		return nil
	}
	if info.ScalarAlign > 0 {
		l.storeRawLane(ptr, offset, layout.Size, value, at)
		return nil
	}
	switch info.Kind {
	case semantics.TypeUnit:
		return nil
	case semantics.TypeUnion:
		for i := range layout.Size {
			l.storeRawLane(ptr, offset+i, 1, value+i, at)
		}
		return nil
	case semantics.TypeArray:
		if layout.Size != 0 {
			l.loadRawAddress(ptr, offset, at)
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: value, Pos: at})
			l.emit(ir.IRInstr{Kind: ir.IRRawCopy, Imm: int32(layout.Size), Pos: at})
		}
		return nil
	case semantics.TypeEnum:
		return l.storeRawEnum(info, layout, ptr, offset, value, at)
	}
	for _, field := range layout.Fields {
		err := l.storeRawValue(
			field.Type, ptr, offset+field.ByteOffset, value+field.SlotOffset, layout.EncodingLocked, at,
		)
		if err != nil {
			return err
		}
	}
	return nil
}
