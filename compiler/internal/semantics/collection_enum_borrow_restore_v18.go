package semantics

import (
	"reflect"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// An indexed closure observation `values[k].cb()` takes the element into a
// checked observe local before the call. On an explicit borrow parameter the
// caller keeps the slot, so the element must go back once the observing
// statement is done. The observe lets and their statement are followed by a
// put of each observe local into its slot; a returned value is first bound to
// a result local so the put runs before the return. Synthetic statements take
// positions inside the `let` or `return` keyword of the observing statement,
// which no other node starts at, because release plans are keyed by source
// position. A shape
// that does not fit is left alone and the enum collection checker refuses the
// unrestored slot at the function exit.
//
// The checker refuses an assignment to an immutable parameter unless its
// statement check admits collectionEnumBorrowRestorePutV18. Until that hook is
// in the checker the pass stays off, and a borrowed take keeps the typed exit
// refusal of the enum collection checker.
const collectionEnumBorrowRestoreHookedV18 = true

func (p *closureProgramV7) restoreClosureCollectionBorrowsV18(
	fn *frontend.FuncDecl, borrowed map[string]bool,
) {
	if !collectionEnumBorrowRestoreHookedV18 || fn == nil || len(borrowed) == 0 {
		return
	}
	restore := &collectionEnumBorrowRestoreV18{fn: fn, borrowed: borrowed}
	restore.visit(reflect.ValueOf(fn).Elem())
}

type collectionEnumBorrowRestoreV18 struct {
	fn       *frontend.FuncDecl
	borrowed map[string]bool
	next     int
}

func (r *collectionEnumBorrowRestoreV18) visit(value reflect.Value) {
	switch value.Kind() {
	case reflect.Interface, reflect.Pointer:
		if !value.IsNil() {
			r.visit(value.Elem())
		}
	case reflect.Struct:
		for i := 0; i < value.NumField(); i++ {
			if value.Type().Field(i).IsExported() {
				r.visit(value.Field(i))
			}
		}
	case reflect.Slice:
		for i := 0; i < value.Len(); i++ {
			r.visit(value.Index(i))
		}
		if value.Type() == closureStmtListTypeV14 && value.CanSet() {
			value.Set(reflect.ValueOf(r.block(value.Interface().([]frontend.Stmt))))
		}
	}
}

func (r *collectionEnumBorrowRestoreV18) observe(raw frontend.Stmt) (*frontend.LetStmt, bool) {
	let, ok := raw.(*frontend.LetStmt)
	if !ok || !strings.HasPrefix(let.Name, closureNamespaceV7+"observe_") {
		return nil, false
	}
	index, indexed := let.Value.(*frontend.IndexExpr)
	if !indexed {
		return nil, false
	}
	root, named := index.Base.(*frontend.IdentExpr)
	if !named || !r.borrowed[root.Name] {
		return nil, false
	}
	switch index.Index.(type) {
	case *frontend.NumberExpr, *frontend.IdentExpr:
		return let, true
	}
	return nil, false
}

func (r *collectionEnumBorrowRestoreV18) block(body []frontend.Stmt) []frontend.Stmt {
	var out []frontend.Stmt
	for i := 0; i < len(body); i++ {
		var lets []*frontend.LetStmt
		j := i
		for ; j < len(body); j++ {
			let, ok := r.observe(body[j])
			if !ok {
				break
			}
			lets = append(lets, let)
		}
		if len(lets) == 0 || j == len(body) {
			if out != nil {
				out = append(out, body[i])
			}
			continue
		}
		restored, ok := r.restore(lets, body[j])
		if !ok {
			if out != nil {
				out = append(out, body[i])
			}
			continue
		}
		if out == nil {
			out = append(make([]frontend.Stmt, 0, len(body)+len(restored)), body[:i]...)
		}
		for _, let := range lets {
			out = append(out, let)
		}
		out = append(out, restored...)
		i = j
	}
	if out == nil {
		return body
	}
	return out
}

func (r *collectionEnumBorrowRestoreV18) restore(
	lets []*frontend.LetStmt, raw frontend.Stmt,
) ([]frontend.Stmt, bool) {
	var at frontend.Position
	var head, tail []frontend.Stmt
	first, span := 1, len("let")
	switch stmt := raw.(type) {
	case *frontend.LetStmt:
		at, head = stmt.At, []frontend.Stmt{stmt}
	case *frontend.ReturnStmt:
		if stmt.Value == nil ||
			(r.fn.ReturnType.Kind == frontend.TypeRefNamed && r.fn.ReturnType.Name == "") {
			return nil, false
		}
		at, first, span = stmt.At, 2, len("return")
		name := closureNamespaceV7 + "borrow_result_v18_" + strconv.Itoa(r.next)
		r.next++
		head = []frontend.Stmt{&frontend.LetStmt{At: shiftColumnV18(at, 1), Name: name,
			Type: r.fn.ReturnType, Value: stmt.Value}}
		stmt.Value = &frontend.IdentExpr{At: stmt.At, Name: name}
		tail = []frontend.Stmt{stmt}
	default:
		return nil, false
	}
	if first+len(lets) > span {
		return nil, false
	}
	puts := make([]frontend.Stmt, 0, len(lets))
	for k := len(lets) - 1; k >= 0; k-- {
		index := lets[k].Value.(*frontend.IndexExpr)
		put := shiftColumnV18(at, first+len(puts))
		puts = append(puts, &frontend.AssignStmt{At: put,
			Target: &frontend.IndexExpr{At: put, Base: cloneLeafExprV18(index.Base, put),
				Index: cloneLeafExprV18(index.Index, put)},
			Value: &frontend.IdentExpr{At: put, Name: lets[k].Name}})
	}
	out := append(head, puts...)
	return append(out, tail...), true
}

func shiftColumnV18(at frontend.Position, by int) frontend.Position {
	at.Col += by
	return at
}

func cloneLeafExprV18(raw frontend.Expr, at frontend.Position) frontend.Expr {
	switch e := raw.(type) {
	case *frontend.IdentExpr:
		copy := *e
		copy.At = at
		return &copy
	case *frontend.NumberExpr:
		copy := *e
		copy.At = at
		return &copy
	}
	return raw
}

// collectionEnumBorrowRestorePutV18 reports a put this pass synthesized: an
// observe local of the reserved closure namespace, which source cannot name,
// back into a slot of an explicit borrow parameter. The checker admits it on
// the immutable parameter; the collection hole walker refuses the take that
// emptied the slot unless the enum collection checker proved that every exit
// restores it.
func collectionEnumBorrowRestorePutV18(
	s *frontend.AssignStmt, borrowedParams map[string]struct{},
) bool {
	if s == nil || s.CompoundValue != nil {
		return false
	}
	value, named := s.Value.(*frontend.IdentExpr)
	index, indexed := s.Target.(*frontend.IndexExpr)
	if !named || !indexed || !strings.HasPrefix(value.Name, closureNamespaceV7+"observe_") {
		return false
	}
	base, root := index.Base.(*frontend.IdentExpr)
	if !root {
		return false
	}
	_, borrowed := borrowedParams[base.Name]
	return borrowed
}
