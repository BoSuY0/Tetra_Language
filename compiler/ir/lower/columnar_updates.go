package lower

import (
	"strings"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/rangeproof"
	"tetra_language/compiler/opt/layoutopt"
	"tetra_language/compiler/sema/semantics"
)

func collectRecordLocalUses(stmts []frontend.Stmt, enabled bool) map[string]int {
	if !enabled {
		return nil
	}
	counts := make(map[string]int)
	if !rangeproof.WalkClosedSource(stmts, nil, func(expr frontend.Expr) bool {
		switch e := expr.(type) {
		case *frontend.IdentExpr:
			counts[e.Name]++
		case *frontend.CallExpr:
			if receiver, _, dotted := strings.Cut(e.Name, "."); dotted {
				counts[receiver]++
			}
		case *frontend.ClosureExpr:
			return false
		}
		return true
	}) {
		return nil
	}
	return counts
}

type columnarUpdate struct {
	row     string
	source  *frontend.IndexExpr
	local   semantics.LocalInfo
	columns layoutopt.ColumnLayout
	body    []frontend.Stmt
	load    []int
	store   []int
	length  int
}

// The row has a single local lifetime: read it, update scalar fields, and
// store it back to the same index. No intermediate expression can call out
// or write the array, so fields outside that update need no memory access.
func (l *lowerer) planColumnarUpdate(stmts []frontend.Stmt) (columnarUpdate, bool) {
	if l.columnarLocalUses == nil || l.budgetEnabled ||
		l.canonicalRelease != nil && len(l.canonicalRelease.bindings) != 0 {
		return columnarUpdate{}, false
	}
	start, initial, ok := columnarUpdateStart(stmts)
	if !ok {
		return columnarUpdate{}, false
	}
	columns, ok := l.columnarArray(initial.Base)
	if !ok {
		return columnarUpdate{}, false
	}
	local := l.locals[start.Name]
	info := l.types[local.TypeName]
	elem, err := l.indexElemType(initial.Base)
	if err != nil || elem != local.TypeName || info == nil || info.SlotCount != len(columns.Columns) {
		return columnarUpdate{}, false
	}
	update, ok := matchColumnarUpdate(stmts, start, initial, info, l.columnarLocalUses[start.Name])
	update.local, update.columns = local, columns
	return update, ok
}

func columnarUpdateStart(stmts []frontend.Stmt) (*frontend.LetStmt, *frontend.IndexExpr, bool) {
	if len(stmts) < 3 {
		return nil, nil, false
	}
	start, ok := stmts[0].(*frontend.LetStmt)
	if !ok || !start.Mutable {
		return nil, nil, false
	}
	initial, ok := start.Value.(*frontend.IndexExpr)
	return start, initial, ok
}

func matchColumnarUpdate(
	stmts []frontend.Stmt, start *frontend.LetStmt, initial *frontend.IndexExpr,
	info *semantics.TypeInfo, totalUses int,
) (columnarUpdate, bool) {
	updates := make([]layoutopt.FieldUpdate, 0)
	uses := 0
	for end := 1; end < len(stmts); end++ {
		stmt, ok := stmts[end].(*frontend.AssignStmt)
		if !ok || stmt.CompoundValue != nil {
			return columnarUpdate{}, false
		}
		if target, ok := stmt.Target.(*frontend.IndexExpr); ok {
			value, ident := stmt.Value.(*frontend.IdentExpr)
			if !ident || value.Name != start.Name || totalUses != uses+1 ||
				!sameColumnIndex(target, initial) {
				return columnarUpdate{}, false
			}
			load, store, useful := layoutopt.RecordUpdate(info.SlotCount, updates)
			if !useful {
				return columnarUpdate{}, false
			}
			return columnarUpdate{
				row: start.Name, source: initial,
				body: stmts[1:end], load: load, store: store, length: end + 1,
			}, true
		}
		target, field := recordLocalField(stmt.Target, start.Name, info)
		if !field {
			return columnarUpdate{}, false
		}
		update := layoutopt.FieldUpdate{Write: target.Offset}
		if !recordScalarInputs(stmt.Value, start.Name, info, &update.Reads) {
			return columnarUpdate{}, false
		}
		updates = append(updates, update)
		uses += 1 + len(update.Reads)
	}
	return columnarUpdate{}, false
}

func sameColumnIndex(a, b *frontend.IndexExpr) bool {
	sameIdent := func(a, b frontend.Expr) bool {
		left, leftOK := a.(*frontend.IdentExpr)
		right, rightOK := b.(*frontend.IdentExpr)
		return leftOK && rightOK && left.Name == right.Name
	}
	return sameIdent(a.Base, b.Base) && sameIdent(a.Index, b.Index)
}

func recordLocalField(
	expr frontend.Expr, name string, info *semantics.TypeInfo,
) (semantics.FieldInfo, bool) {
	if e, ok := expr.(*frontend.FieldAccessExpr); ok && e.EnumType == "" {
		if id, ok := e.Base.(*frontend.IdentExpr); ok && id.Name == name {
			field, found := info.FieldMap[e.Field]
			return field, found
		}
	}
	return semantics.FieldInfo{}, false
}

func recordScalarInputs(
	expr frontend.Expr, name string, info *semantics.TypeInfo, slots *[]int,
) bool {
	switch e := expr.(type) {
	case *frontend.NumberExpr, *frontend.BoolLitExpr, *frontend.FloatExpr:
		return true
	case *frontend.IdentExpr:
		return e.Name != name
	case *frontend.UnaryExpr:
		return recordScalarInputs(e.X, name, info, slots)
	case *frontend.BinaryExpr:
		return recordScalarInputs(e.Left, name, info, slots) &&
			recordScalarInputs(e.Right, name, info, slots)
	case *frontend.FieldAccessExpr:
		if field, ok := recordLocalField(e, name, info); ok {
			*slots = append(*slots, field.Offset)
			return true
		}
	}
	return false
}

func (l *lowerer) lowerColumnarUpdate(stmts []frontend.Stmt) (int, error) {
	update, ok := l.planColumnarUpdate(stmts)
	if !ok {
		return 0, nil
	}
	return update.length, l.emitColumnarUpdate(update)
}

func (l *lowerer) emitColumnarUpdate(update columnarUpdate) error {
	source, local, layout := update.source, update.local, update.columns
	cursor, err := l.startColumnIndex(source)
	if err != nil {
		return err
	}
	l.checkColumnIndex(cursor, source.At)
	for _, slot := range update.load {
		l.loadColumn(cursor, layout.Columns[slot], source.At)
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: local.Base + slot, Pos: source.At})
	}
	for _, stmt := range update.body {
		if err := l.lowerStmt(stmt); err != nil {
			return err
		}
	}
	for _, slot := range update.store {
		l.storeColumn(cursor, layout.Columns[slot], local.Base+slot, source.At)
	}
	return nil
}
