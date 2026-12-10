package lower

import (
	"fmt"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/scalar"
	"tetra_language/compiler/sema/semantics"
)

func (l *lowerer) lowerAggregateLiteral(e *frontend.CallExpr) (int, error) {
	info := l.types[e.ResolvedType]
	if info == nil {
		return 0, fmt.Errorf("%s: aggregate literal has no checked type", frontend.FormatPos(e.At))
	}
	if e.Name == frontend.TupleLiteralCall || info.Vector {
		saved := make([]int, len(e.Args))
		for index, arg := range e.Args {
			field := info.Fields[index]
			slots, err := l.lowerExprAs(arg, field.TypeName)
			if err != nil {
				return 0, err
			}
			saved[index] = l.saveStorageValue(field.TypeName, slots, arg.Pos())
		}
		for index, field := range info.Fields {
			l.loadStoredSlots(saved[index], field.SlotCount, e.At)
		}
		return info.SlotCount, nil
	}
	elem := info.ElemType
	storedElem := semantics.LiteralStorageType(elem)
	layout, err := semantics.LayoutOf(storedElem, l.types)
	if err != nil {
		return 0, err
	}
	l.emitScalarLiteral("i32", uint64(layout.Size*len(e.Args)), e.At)
	l.emit(ir.IRInstr{Kind: ir.IRMakeSliceU8, Pos: e.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.ensureDiscardLocal(), Pos: e.At})
	ptr := l.saveStorageValue("ptr", 1, e.At)
	for index, arg := range e.Args {
		slots, err := l.lowerExprAs(arg, elem)
		if err != nil {
			return 0, err
		}
		value := l.saveStorageValue(elem, slots, arg.Pos())
		if err := l.storeToRaw(storedElem, ptr, index*layout.Size, value, arg.Pos()); err != nil {
			return 0, err
		}
	}
	l.loadStoredSlots(ptr, 1, e.At)
	l.emitScalarLiteral("i32", uint64(len(e.Args)), e.At)
	return 2, nil
}

func (l *lowerer) lowerConstantTable(g semantics.GlobalInfo, at frontend.Position) int {
	data := g.ConstantTable.Bytes
	l.emitScalarLiteral("i32", uint64(len(data)), at)
	l.emit(ir.IRInstr{Kind: ir.IRMakeSliceU8, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.ensureDiscardLocal(), Pos: at})
	ptr := l.saveStorageValue("ptr", 1, at)
	if len(data) != 0 {
		l.loadStoredSlots(ptr, 1, at)
		l.emit(ir.IRInstr{Kind: ir.IRStrLit, Str: data, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.ensureDiscardLocal(), Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRRawCopy, Imm: int32(len(data)), Pos: at})
	}
	l.loadStoredSlots(ptr, 1, at)
	l.emitScalarLiteral("i32", uint64(g.ConstantTable.Count), at)
	return 2
}

func (l *lowerer) lowerConstantTableIndexBase(base frontend.Expr) bool {
	id, ok := base.(*frontend.IdentExpr)
	if !ok {
		return false
	}
	if _, local := l.locals[id.Name]; local {
		return false
	}
	table := l.globals[id.Name].ConstantTable
	if table == nil {
		return false
	}
	l.emit(ir.IRInstr{Kind: ir.IRStrLit, Str: table.Bytes, Pos: id.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.ensureDiscardLocal(), Pos: id.At})
	l.emitScalarLiteral("i32", uint64(table.Count), id.At)
	return true
}

func (l *lowerer) typedIndexStorage(base frontend.Expr, elem string) string {
	if semantics.FutureResultName(elem) != "" {
		return "u64"
	}
	_, supported := lowerIndexLoadKind(elem, l.types)
	if !supported && semantics.ScalarKind(elem, l.types) != scalar.Invalid {
		return elem
	}
	if name, err := l.inferExprType(base); err == nil {
		if info := l.types[name]; info != nil && info.Kind == semantics.TypeArray {
			if _, ok := semantics.ScalarRecordArrayLayout(elem, l.types); ok {
				return elem
			}
		}
	}
	return ""
}

func (l *lowerer) typedIndexAddress(elem string, at frontend.Position) (int, error) {
	layout, err := semantics.LayoutOf(elem, l.types)
	if err != nil {
		return 0, err
	}
	index := l.saveStorageValue("i32", 1, at)
	length := l.saveStorageValue("i32", 1, at)
	ptr := l.saveStorageValue("ptr", 1, at)
	l.loadStoredSlots(ptr, 1, at)
	l.loadStoredSlots(length, 1, at)
	l.loadStoredSlots(index, 1, at)
	// Every initialized scalar occupies at least one byte. Use the existing
	// checked index op on the unscaled index before doing pointer arithmetic.
	l.emit(ir.IRInstr{Kind: ir.IRIndexLoadU8, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.ensureDiscardLocal(), Pos: at})
	l.loadStoredSlots(ptr, 1, at)
	l.loadStoredSlots(index, 1, at)
	native := semantics.ScalarKind("usize", l.types)
	l.emit(ir.ScalarInstruction(ir.ScalarCast, scalar.I32, native, at))
	l.emitScalarLiteral("usize", uint64(layout.Size), at)
	l.emit(ir.ScalarInstruction(ir.ScalarMul, native, scalar.Invalid, at))
	l.emit(ir.ScalarInstruction(ir.ScalarAdd, native, scalar.Invalid, at))
	return l.saveStorageValue("ptr", 1, at), nil
}
