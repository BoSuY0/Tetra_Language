package lower

import (
	"strings"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/rangeproof"
	"tetra_language/compiler/opt/layoutopt"
	"tetra_language/compiler/sema/semantics"
)

type columnarArrayCandidate struct {
	elem      string
	record    *semantics.TypeInfo
	fields    []layoutopt.ColumnField
	writes    []columnarFieldWrites
	hot       []bool
	stride    int
	count     int
	indexed   bool
	projected bool
	escaped   bool
	wholeRow  bool
}

// A module-private fixed array can change representation only when every use
// goes through indexing or len. An alias or raw pointer keeps its row layout.
func collectColumnarArrays(
	checked *semantics.CheckedProgram, enabled bool,
) map[string]map[string]layoutopt.ColumnLayout {
	if !enabled {
		return nil
	}
	candidates := make(map[string]map[string]*columnarArrayCandidate)
	for module, globals := range checked.GlobalsByModule {
		for name, global := range globals {
			array := checked.Types[global.TypeName]
			if global.Public || global.Extern != "" || !global.Mutable || array == nil ||
				array.Kind != semantics.TypeArray || len(global.ArrayBackings) != 1 ||
				global.ArrayBackings[0].HeaderOffset != 0 {
				continue
			}
			layout, ok := semantics.ScalarRecordArrayLayout(array.ElemType, checked.Types)
			if !ok || layout.EncodingLocked {
				continue
			}
			record := checked.Types[array.ElemType]
			policy := layoutopt.PolicyForRepresentation(record.Repr)
			if !policy.MayTransformAoSToSoA {
				continue
			}
			fields := make([]layoutopt.ColumnField, len(layout.Fields))
			for _, field := range layout.Fields {
				info := checked.Types[field.Type]
				kind := semantics.ScalarKind(field.Type, checked.Types)
				fields[field.SlotOffset] = layoutopt.ColumnField{
					Size: info.ScalarBytes, Align: info.ScalarAlign, Signed: kind.Signed(),
				}
			}
			if candidates[module] == nil {
				candidates[module] = make(map[string]*columnarArrayCandidate)
			}
			candidates[module][name] = &columnarArrayCandidate{
				elem: array.ElemType, record: record,
				fields: fields, stride: layout.Size, count: array.ArrayLen,
				writes: make([]columnarFieldWrites, len(fields)), hot: make([]bool, len(fields)),
			}
		}
	}
	for _, fn := range checked.Funcs {
		rows := candidates[fn.Module]
		if len(rows) != 0 && !scanColumnarArrayUses(fn, rows, checked.Types) {
			delete(candidates, fn.Module)
		}
	}
	selected := make(map[string]map[string]layoutopt.ColumnLayout)
	for module, rows := range candidates {
		for name, row := range rows {
			if row.escaped || !row.indexed {
				continue
			}
			for slot, write := range row.writes {
				if write.proved && !write.keepWidth {
					row.fields[slot] = layoutopt.CompactIntegerColumn(
						row.fields[slot], write.low, write.high,
					)
				}
			}
			hot := row.hot
			if row.wholeRow || !layoutopt.PolicyForRepresentation(row.record.Repr).MaySplitHotCold {
				hot = nil
			}
			layout, ok := layoutopt.PlanColumns(
				row.count, row.stride, row.fields, row.projected, hot,
			)
			if !ok {
				continue
			}
			if selected[module] == nil {
				selected[module] = make(map[string]layoutopt.ColumnLayout)
			}
			selected[module][name] = layout
		}
	}
	return selected
}

func scanColumnarArrayUses(
	fn semantics.CheckedFunc, rows map[string]*columnarArrayCandidate,
	types map[string]*semantics.TypeInfo,
) bool {
	if fn.Decl == nil {
		return false
	}
	allowed := make(map[*frontend.IdentExpr]bool)
	lookup := func(expr frontend.Expr) (*frontend.IdentExpr, *columnarArrayCandidate) {
		id, ok := expr.(*frontend.IdentExpr)
		if !ok {
			return nil, nil
		}
		if _, local := fn.Locals[id.Name]; local {
			return nil, nil
		}
		if _, actor := fn.ActorState[id.Name]; actor {
			return nil, nil
		}
		return id, rows[id.Name]
	}
	localUses := collectRecordLocalUses(fn.Decl.Body, true)
	writes := columnarWriteScan{
		lookup: lookup, fn: fn, localUses: localUses, types: types,
		updates: make(map[*frontend.AssignStmt][]int),
		partial: make(map[*frontend.IndexExpr]bool),
	}
	return rangeproof.WalkClosedSourceWithLoops(fn.Decl.Body, writes.block, writes.statement,
		func(expr frontend.Expr, repeated bool) bool {
			switch e := expr.(type) {
			case *frontend.IndexExpr:
				if id, row := lookup(e.Base); row != nil {
					allowed[id], row.indexed = true, true
					row.wholeRow = row.wholeRow || repeated && !writes.partial[e]
				}
			case *frontend.FieldAccessExpr:
				if id, row := lookup(e.Base); row != nil && e.Field == "len" {
					allowed[id] = true
				}
				if index, ok := e.Base.(*frontend.IndexExpr); ok {
					if _, row := lookup(index.Base); row != nil {
						if field, ok := row.record.FieldMap[e.Field]; ok {
							row.projected = true
							if repeated {
								writes.partial[index], row.hot[field.Offset] = true, true
							}
						}
					}
				}
			case *frontend.IdentExpr:
				if id, row := lookup(e); row != nil && !allowed[id] {
					row.escaped = true
				}
			case *frontend.CallExpr:
				if root, _, dotted := strings.Cut(e.Name, "."); dotted && rows[root] != nil {
					rows[root].escaped = true
				}
				if e.Name == frontend.AddressOfCall {
					for _, arg := range e.Args {
						if idx := columnarRootIndex(arg); idx != nil {
							if _, row := lookup(idx.Base); row != nil {
								row.escaped = true
							}
						}
					}
				}
			}
			return true
		})
}

func (l *lowerer) columnarArray(base frontend.Expr) (layoutopt.ColumnLayout, bool) {
	id, ok := base.(*frontend.IdentExpr)
	if !ok {
		return layoutopt.ColumnLayout{}, false
	}
	if _, local := l.locals[id.Name]; local {
		return layoutopt.ColumnLayout{}, false
	}
	if _, actor := l.actorState[id.Name]; actor {
		return layoutopt.ColumnLayout{}, false
	}
	layout, ok := l.arrayColumns[id.Name]
	return layout, ok
}

func columnarBytesBySlot(
	globals map[string]semantics.GlobalInfo, arrays map[string]layoutopt.ColumnLayout,
) map[int]int {
	if len(arrays) == 0 {
		return nil
	}
	result := make(map[int]int, len(arrays))
	for name, layout := range arrays {
		result[globals[name].DataIndex] = layout.Bytes
	}
	return result
}

func (l *lowerer) lowerColumnarLoad(
	e *frontend.IndexExpr, projection string,
) (int, bool, error) {
	layout, ok := l.columnarArray(e.Base)
	if !ok {
		return 0, false, nil
	}
	elem, err := l.indexElemType(e.Base)
	if err != nil {
		return 0, true, err
	}
	info := l.types[elem]
	cursor, err := l.startColumnIndex(e)
	if err != nil {
		return 0, true, err
	}
	l.checkColumnIndex(cursor, e.At)
	if projection != "" {
		field, exists := info.FieldMap[projection]
		if !exists {
			return 0, true, lowerUnsupportedError(e.At, "unknown projected field %q", projection)
		}
		l.loadColumn(cursor, layout.Columns[field.Offset], e.At)
		return 1, true, nil
	}
	for _, field := range info.Fields {
		l.loadColumn(cursor, layout.Columns[field.Offset], e.At)
	}
	return info.SlotCount, true, nil
}

func (l *lowerer) lowerColumnarStore(
	stmt *frontend.AssignStmt, index *frontend.IndexExpr,
) (bool, error) {
	layout, ok := l.columnarArray(index.Base)
	if !ok {
		return false, nil
	}
	elem, err := l.indexElemType(index.Base)
	if err != nil {
		return true, err
	}
	cursor, err := l.startColumnIndex(index)
	if err != nil {
		return true, err
	}
	slots, err := l.lowerExprAs(stmt.Value, elem)
	if err != nil {
		return true, err
	}
	info := l.types[elem]
	if slots != info.SlotCount {
		return true, lowerUnsupportedError(stmt.At, "columnar assignment value slot mismatch")
	}
	value := l.saveStorageValue(elem, slots, stmt.At)
	l.checkColumnIndex(cursor, stmt.At)
	for _, field := range info.Fields {
		l.storeColumn(cursor, layout.Columns[field.Offset], value+field.Offset, stmt.At)
	}
	return true, nil
}

func (l *lowerer) loadColumn(cursor columnIndex, column layoutopt.Column, at frontend.Position) {
	addr := l.columnAddress(cursor, column, at)
	l.loadRawLane(addr, 0, column.Width, column.Signed, at)
}

func (l *lowerer) storeColumn(
	cursor columnIndex, column layoutopt.Column, value int, at frontend.Position,
) {
	addr := l.columnAddress(cursor, column, at)
	l.storeRawLane(addr, 0, column.Width, value, at)
}

type columnIndex struct {
	base   int
	length int
	index  int
}

func (l *lowerer) startColumnIndex(e *frontend.IndexExpr) (columnIndex, error) {
	if slots, err := l.lowerExpr(e.Base); err != nil || slots != 2 {
		if err == nil {
			err = lowerUnsupportedError(e.At, "columnar array base slot mismatch")
		}
		return columnIndex{}, err
	}
	if slots, err := l.lowerExpr(e.Index); err != nil || slots != 1 {
		if err == nil {
			err = lowerUnsupportedError(e.At, "columnar array index slot mismatch")
		}
		return columnIndex{}, err
	}
	return l.saveColumnIndex(e.At), nil
}

func (l *lowerer) saveColumnIndex(at frontend.Position) columnIndex {
	index := l.saveStorageValue("i32", 1, at)
	length := l.saveStorageValue("i32", 1, at)
	base := l.saveStorageValue("ptr", 1, at)
	return columnIndex{base: base, length: length, index: index}
}

func (l *lowerer) checkColumnIndex(cursor columnIndex, at frontend.Position) {
	l.loadStoredSlots(cursor.base, 1, at)
	l.loadStoredSlots(cursor.length, 1, at)
	l.loadStoredSlots(cursor.index, 1, at)
	l.emit(ir.IRInstr{Kind: ir.IRIndexLoadU8, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.ensureDiscardLocal(), Pos: at})
}

func (l *lowerer) columnAddress(
	cursor columnIndex, column layoutopt.Column, at frontend.Position,
) int {
	l.loadRawAddress(cursor.base, column.Offset, at)
	l.loadStoredSlots(cursor.index, 1, at)
	native := semantics.ScalarKind("usize", l.types)
	l.emit(ir.ScalarInstruction(ir.ScalarCast, semantics.ScalarKind("i32", l.types), native, at))
	if column.Stride != 1 {
		l.emitScalarLiteral("usize", uint64(column.Stride), at)
		l.emit(ir.ScalarInstruction(ir.ScalarMul, native, 0, at))
	}
	l.emit(ir.ScalarInstruction(ir.ScalarAdd, native, 0, at))
	return l.saveStorageValue("ptr", 1, at)
}
