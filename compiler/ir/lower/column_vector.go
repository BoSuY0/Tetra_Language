package lower

import (
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

// The prefix processes independent rows of a nonescaping global array.
// The original loop starts again at the first row the backend did not process.
func (l *lowerer) tryColumnVectorPrefix(s *frontend.ForRangeStmt, loopLocal, endLocal int) {
	start, ok := s.Start.(*frontend.NumberExpr)
	if len(l.arrayColumns) == 0 || !ok || !start.IsUnsuffixedMagnitude(0) {
		return
	}
	end, ok := s.End.(*frontend.FieldAccessExpr)
	if !ok || end.Field != "len" {
		return
	}
	array, ok := end.Base.(*frontend.IdentExpr)
	if !ok {
		return
	}
	update, ok := l.planColumnarUpdate(s.Body)
	if !ok || update.length != len(s.Body) {
		return
	}
	base := update.source.Base.(*frontend.IdentExpr)
	index, ok := update.source.Index.(*frontend.IdentExpr)
	if !ok || index.Name != s.Name || base.Name != array.Name {
		return
	}
	global := l.globals[base.Name]
	info := l.types[global.TypeName]
	if info == nil || info.Kind != semantics.TypeArray {
		return
	}
	loop := l.planColumnVector(update, info.ArrayLen)
	if loop == nil {
		return
	}
	// Reading len above has initialized the backing stored at this slot.
	l.emit(ir.IRInstr{Kind: ir.IRLoadGlobal, Local: global.DataIndex, Pos: s.At})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: endLocal, Pos: s.At})
	l.emit(ir.IRInstr{Kind: ir.IRColumnVectorPrefix, ColumnVector: loop, Pos: s.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: loopLocal, Pos: s.At})
}

type columnVectorBuilder struct {
	update    columnarUpdate
	record    *semantics.TypeInfo
	loop      *ir.ColumnVectorLoop
	fields    map[int]int
	columns   map[int]int
	constants map[int32]int
}

func (l *lowerer) planColumnVector(update columnarUpdate, rows int) *ir.ColumnVectorLoop {
	if rows < 4 {
		return nil
	}
	loop := &ir.ColumnVectorLoop{Rows: int32(rows), Bytes: int32(update.columns.Bytes)}
	b := columnVectorBuilder{
		update: update, record: l.types[update.local.TypeName], loop: loop,
		fields: map[int]int{}, columns: map[int]int{}, constants: map[int32]int{},
	}
	for _, stmt := range update.body {
		assign := stmt.(*frontend.AssignStmt)
		field, ok := recordLocalField(assign.Target, update.row, b.record)
		if !ok || !columnVectorField(field) {
			return nil
		}
		value, ok := b.expression(assign.Value)
		if !ok {
			return nil
		}
		b.fields[field.Offset] = value
	}
	for _, slot := range update.store {
		column, ok := b.column(slot)
		value, written := b.fields[slot]
		if !ok || !written || loop.Columns[column].Width != 4 {
			return nil
		}
		loop.Stores = append(loop.Stores, ir.ColumnVectorStore{Column: column, Value: value})
	}
	if loop.Validate() != nil {
		return nil
	}
	return loop
}

func columnVectorField(field semantics.FieldInfo) bool {
	return field.TypeName == "i32" || field.TypeName == "u32"
}

func (b *columnVectorBuilder) column(slot int) (int, bool) {
	if column, ok := b.columns[slot]; ok {
		return column, true
	}
	layout := b.update.columns.Columns[slot]
	if layout.Stride != layout.Width ||
		layout.Width != 1 && layout.Width != 2 && layout.Width != 4 {
		return 0, false
	}
	column := len(b.loop.Columns)
	b.loop.Columns = append(b.loop.Columns, ir.ColumnVectorColumn{
		Offset: int32(layout.Offset), Width: uint8(layout.Width), Signed: layout.Signed,
	})
	b.columns[slot] = column
	return column, true
}

func (b *columnVectorBuilder) add(value ir.ColumnVectorValue) int {
	index := len(b.loop.Values)
	b.loop.Values = append(b.loop.Values, value)
	return index
}

func (b *columnVectorBuilder) constant(imm int32) int {
	if value, ok := b.constants[imm]; ok {
		return value
	}
	value := b.add(ir.ColumnVectorValue{Op: ir.ColumnVectorConstant, Imm: imm})
	b.constants[imm] = value
	return value
}

func (b *columnVectorBuilder) expression(expr frontend.Expr) (int, bool) {
	switch e := expr.(type) {
	case *frontend.NumberExpr:
		switch e.Literal.Suffix {
		case frontend.IntegerLiteralSuffixNone, frontend.IntegerLiteralSuffixI32:
			if e.Literal.MagnitudeU64 > 1<<31-1 {
				return 0, false
			}
		case frontend.IntegerLiteralSuffixU32:
			if e.Literal.MagnitudeU64 > 1<<32-1 {
				return 0, false
			}
		default:
			return 0, false
		}
		return b.constant(int32(e.Literal.MagnitudeU64)), true
	case *frontend.FieldAccessExpr:
		field, ok := recordLocalField(e, b.update.row, b.record)
		if !ok || !columnVectorField(field) {
			return 0, false
		}
		if value, ok := b.fields[field.Offset]; ok {
			return value, true
		}
		column, ok := b.column(field.Offset)
		if !ok {
			return 0, false
		}
		value := b.add(ir.ColumnVectorValue{Op: ir.ColumnVectorLoad, Column: column})
		b.fields[field.Offset] = value
		return value, true
	case *frontend.UnaryExpr:
		value, ok := b.expression(e.X)
		if !ok {
			return 0, false
		}
		var op ir.ColumnVectorValue
		switch e.Op {
		case frontend.TokenMinus:
			op = ir.ColumnVectorValue{Op: ir.ColumnVectorSub, Left: b.constant(0), Right: value}
		case frontend.TokenTilde:
			op = ir.ColumnVectorValue{Op: ir.ColumnVectorXor, Left: value, Right: b.constant(-1)}
		default:
			return 0, false
		}
		return b.add(op), true
	case *frontend.BinaryExpr:
		op := columnVectorBinary(e.Op)
		if op == 0 {
			return 0, false
		}
		left, ok := b.expression(e.Left)
		if !ok {
			return 0, false
		}
		right, ok := b.expression(e.Right)
		if !ok {
			return 0, false
		}
		return b.add(ir.ColumnVectorValue{Op: op, Left: left, Right: right}), true
	}
	return 0, false
}

func columnVectorBinary(op frontend.TokenType) ir.ColumnVectorOp {
	switch op {
	case frontend.TokenPlus:
		return ir.ColumnVectorAdd
	case frontend.TokenMinus:
		return ir.ColumnVectorSub
	case frontend.TokenStar:
		return ir.ColumnVectorMul
	case frontend.TokenAmp:
		return ir.ColumnVectorAnd
	case frontend.TokenPipe:
		return ir.ColumnVectorOr
	case frontend.TokenCaret:
		return ir.ColumnVectorXor
	}
	return 0
}
