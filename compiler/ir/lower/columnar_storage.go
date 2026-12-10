package lower

import (
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/rangeproof"
	"tetra_language/compiler/ir/scalar"
	"tetra_language/compiler/sema/semantics"
)

type columnarFieldWrites struct {
	// The backing starts at zero. Every later store either obeys these
	// bounds or preserves the value already in this private array.
	low, high int64
	proved    bool
	keepWidth bool
}

type columnarWriteScan struct {
	lookup    func(frontend.Expr) (*frontend.IdentExpr, *columnarArrayCandidate)
	fn        semantics.CheckedFunc
	localUses map[string]int
	types     map[string]*semantics.TypeInfo
	updates   map[*frontend.AssignStmt][]int
	partial   map[*frontend.IndexExpr]bool
}

func (s columnarWriteScan) block(body []frontend.Stmt, repeated bool) {
	if s.localUses == nil {
		return
	}
	for i := range body {
		start, source, ok := columnarUpdateStart(body[i:])
		if !ok {
			continue
		}
		_, row := s.lookup(source.Base)
		if row == nil || s.fn.Locals[start.Name].TypeName != row.elem {
			continue
		}
		if update, ok := matchColumnarUpdate(
			body[i:], start, source, row.record, s.localUses[start.Name],
		); ok {
			store := body[i+update.length-1].(*frontend.AssignStmt)
			s.updates[store] = update.store
			row.projected = true
			if repeated {
				s.partial[source], s.partial[store.Target.(*frontend.IndexExpr)] = true, true
				for _, fields := range [][]int{update.load, update.store} {
					for _, slot := range fields {
						row.hot[slot] = true
					}
				}
			}
		}
	}
}

func (s columnarWriteScan) statement(node frontend.Stmt, repeated bool) bool {
	assign, ok := node.(*frontend.AssignStmt)
	if !ok {
		return true
	}
	index := columnarRootIndex(assign.Target)
	if index == nil {
		return true
	}
	_, row := s.lookup(index.Base)
	if row == nil {
		return true
	}
	if index != assign.Target {
		// An indexed field lvalue does not use the whole-record column store.
		row.escaped = true
		return true
	}
	if slots, ok := s.updates[assign]; ok {
		// Untouched fields preserve their previous values. Keep the width of
		// fields written by this loop so its SIMD stores stay full lanes.
		for _, slot := range slots {
			row.writes[slot].keepWidth = true
		}
		return true
	}
	if source, ok := assign.Value.(*frontend.IndexExpr); ok && assign.CompoundValue == nil {
		if _, origin := s.lookup(source.Base); origin == row {
			return true // A copy within the same array cannot add new values.
		}
	}
	var args []frontend.Expr
	if assign.CompoundValue == nil {
		args = scalarRecordConstructorFields(row.elem, row.record, assign.Value)
	}
	if repeated && args != nil {
		// An independent row initialization does not read the cold record.
		s.partial[index] = true
	}
	for _, field := range row.record.Fields {
		write := &row.writes[field.Offset]
		kind := semantics.ScalarKind(field.TypeName, s.types)
		if write.keepWidth || kind != scalar.I32 && kind != scalar.U32 {
			continue
		}
		if args == nil {
			write.keepWidth = true
			continue
		}
		value, known := rangeproof.CheckedIntegerInterval(args[field.Offset], s.types)
		if !known || value.Kind != kind {
			write.keepWidth = true
			continue
		}
		write.low = min(write.low, value.Min)
		write.high = max(write.high, value.Max)
		write.proved = true
	}
	return true
}

func columnarRootIndex(expr frontend.Expr) *frontend.IndexExpr {
	for {
		field, ok := expr.(*frontend.FieldAccessExpr)
		if !ok {
			break
		}
		expr = field.Base
	}
	index, _ := expr.(*frontend.IndexExpr)
	return index
}

// Match only the checked constructor forms used by scalar record lowering.
// A call returning a record is not a constructor and gives no field bounds.
func scalarRecordConstructorFields(
	name string, info *semantics.TypeInfo, expr frontend.Expr,
) []frontend.Expr {
	values := make([]frontend.Expr, info.SlotCount)
	set := func(fieldName string, value frontend.Expr) bool {
		field, ok := info.FieldMap[fieldName]
		if !ok || values[field.Offset] != nil || value == nil {
			return false
		}
		values[field.Offset] = value
		return true
	}
	switch e := expr.(type) {
	case *frontend.StructLitExpr:
		if e.Type.Name != name || len(e.Fields) != len(values) {
			return nil
		}
		for _, field := range e.Fields {
			if !set(field.Name, field.Value) {
				return nil
			}
		}
	case *frontend.CallExpr:
		if e.Name == frontend.TupleLiteralCall && e.ResolvedType == name &&
			len(e.Args) == len(values) {
			for i, field := range info.Fields {
				values[field.Offset] = e.Args[i]
			}
			return values
		}
		if e.Name != name || len(e.ArgLabels) != len(values) || len(e.Args) != len(values) {
			return nil
		}
		for i, label := range e.ArgLabels {
			if !set(label, e.Args[i]) {
				return nil
			}
		}
	default:
		return nil
	}
	return values
}
