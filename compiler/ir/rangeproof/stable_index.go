package rangeproof

import (
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/scalar"
	"tetra_language/compiler/sema/semantics"
)

const StableIndexProofKind = "stable-index"

// StableIndexProofs records private slice headers that never change and index
// intervals that hold across every write, including on loop back edges.
type StableIndexProofs struct {
	headers map[string]bool
	extents map[string]int64
	locals  map[string]IntegerInterval
	sites   map[*frontend.IndexExpr]bool
	loops   map[*frontend.ForRangeStmt]bool
	types   map[string]*semantics.TypeInfo
}

type StableIndexProof struct {
	Base   string
	Length int64
	Index  IntegerInterval
}

func (p StableIndexProof) ID(pos frontend.Position) string {
	return RangeBoundsProofID(StableIndexProofKind, "bounded", p.Base, pos)
}

func (p StableIndexProofs) ForIndex(index *frontend.IndexExpr) (StableIndexProof, bool) {
	if len(p.extents) == 0 || !p.sites[index] {
		return StableIndexProof{}, false
	}
	base, ok := index.Base.(*frontend.IdentExpr)
	if !ok || p.extents[base.Name] == 0 {
		return StableIndexProof{}, false
	}
	var interval IntegerInterval
	switch e := index.Index.(type) {
	case *frontend.IdentExpr:
		interval, ok = p.locals[e.Name]
	case *frontend.NumberExpr:
		return StableIndexProof{}, false // Constant accesses already have a separate path.
	default:
		interval, ok = CheckedIntegerInterval(e, p.types)
	}
	length := p.extents[base.Name]
	if !ok || !indexInterval(interval) || interval.Max >= length {
		return StableIndexProof{}, false
	}
	return StableIndexProof{Base: base.Name, Length: length, Index: interval}, true
}

func indexInterval(v IntegerInterval) bool {
	return (v.Kind == scalar.I32 || v.Kind == scalar.U8) && v.Min >= 0
}

func CollectStableIndexProofs(
	fn semantics.CheckedFunc, types map[string]*semantics.TypeInfo,
) StableIndexProofs {
	if fn.Decl == nil {
		return StableIndexProofs{}
	}
	var headers map[string]bool
	var extents map[string]int64
	addHeader := func(name string) {
		if headers == nil {
			headers = make(map[string]bool)
		}
		headers[name] = true
	}
	// A parameter starts with its own descriptor. Element stores do not
	// replace that descriptor; every rebinding or escape below excludes it.
	for _, param := range fn.Decl.Params {
		if rangeSlice(fn.Locals[param.Name]) && fn.Locals[param.Name].Mutable {
			addHeader(param.Name)
		}
	}
	for _, stmt := range fn.Decl.Body {
		decl, ok := stmt.(*frontend.LetStmt)
		if !ok || !rangeSlice(fn.Locals[decl.Name]) {
			continue
		}
		call, ok := decl.Value.(*frontend.CallExpr)
		if !ok || len(call.Args) != 1 {
			continue
		}
		lengthExpr, ok := AllocationLengthExpr(call)
		if !ok {
			continue
		}
		addHeader(decl.Name)
		v, ok := CheckedIntegerInterval(lengthExpr, types)
		if ok && v.Kind == scalar.I32 && v.Min == v.Max && v.Min > 0 {
			if extents == nil {
				extents = make(map[string]int64)
			}
			extents[decl.Name] = v.Min
		}
	}
	if len(headers) == 0 {
		return StableIndexProofs{}
	}
	s := stableIndexScan{
		StableIndexProofs: StableIndexProofs{
			headers: headers, extents: extents, locals: make(map[string]IntegerInterval),
			sites: make(map[*frontend.IndexExpr]bool), loops: make(map[*frontend.ForRangeStmt]bool),
			types: types,
		},
		fn: fn, excluded: make(map[string]bool), initialized: make(map[string]bool),
	}
	for _, param := range fn.Decl.Params {
		if headers[param.Name] {
			s.initialized[param.Name] = true
		}
	}
	walk := sourceVisitor{
		enterBlock: func([]frontend.Stmt) { s.scopes = append(s.scopes, nil) },
		leaveBlock: s.leaveBlock, stmt: s.statement, afterStmt: s.afterStmt, expr: s.expression,
	}
	if !walk.block(fn.Decl.Body) {
		return StableIndexProofs{}
	}
	return s.StableIndexProofs
}

type stableIndexScan struct {
	StableIndexProofs
	fn          semantics.CheckedFunc
	excluded    map[string]bool
	initialized map[string]bool
	scopes      [][]string
	allowedBase *frontend.IdentExpr
}

func (s *stableIndexScan) leaveBlock() {
	scope := len(s.scopes) - 1
	for _, name := range s.scopes[scope] {
		delete(s.initialized, name)
	}
	s.scopes = s.scopes[:scope]
}

func (s *stableIndexScan) afterStmt(stmt frontend.Stmt) {
	decl, ok := stmt.(*frontend.LetStmt)
	if !ok {
		return
	}
	if _, bounded := s.locals[decl.Name]; bounded || s.headers[decl.Name] {
		s.initialized[decl.Name] = true
		scope := len(s.scopes) - 1
		s.scopes[scope] = append(s.scopes[scope], decl.Name)
	}
}

func (s *stableIndexScan) exclude(names ...string) {
	for _, name := range names {
		if name != "" {
			s.excluded[name] = true
			delete(s.headers, name)
			delete(s.locals, name)
			delete(s.extents, name)
		}
	}
}

func (s *stableIndexScan) write(name string, expr frontend.Expr, declaration bool) {
	if s.excluded[name] {
		return
	}
	kind := semantics.ScalarKind(s.fn.Locals[name].TypeName, s.types)
	if kind != scalar.I32 && kind != scalar.U8 {
		return
	}
	previous, hasPrevious := s.locals[name]
	value, ok := CheckedIntegerInterval(expr, s.types)
	if !ok || value.Kind != kind || !indexInterval(value) || declaration == hasPrevious {
		s.exclude(name)
		return
	}
	if hasPrevious {
		value.Min = min(value.Min, previous.Min)
		value.Max = max(value.Max, previous.Max)
	}
	s.locals[name] = value
}

func (s *stableIndexScan) statement(stmt frontend.Stmt) bool {
	switch n := stmt.(type) {
	case *frontend.LetStmt:
		s.write(n.Name, n.Value, true)
	case *frontend.AssignStmt:
		if id, ok := n.Target.(*frontend.IdentExpr); ok {
			if n.CompoundValue != nil || s.headers[id.Name] {
				s.exclude(id.Name)
			} else {
				s.write(id.Name, n.Value, false)
			}
		}
		if field, ok := n.Target.(*frontend.FieldAccessExpr); ok {
			if base, ok := field.Base.(*frontend.IdentExpr); ok {
				s.exclude(base.Name)
			}
		}
	case *frontend.ForRangeStmt:
		s.exclude(n.Name, n.IterableLocal, n.IndexLocal, n.EndLocal)
		if base := numericSliceLoopBase(n); s.headers[base] {
			previous, visited := s.loops[n]
			s.loops[n] = s.initialized[base] && (!visited || previous)
		}
	case *frontend.IfLetStmt:
		s.exclude(n.Name, n.ValueLocal)
		return s.excludePattern(n.Pattern)
	case *frontend.MatchStmt:
		s.exclude(n.ScrutineeLocal)
		for _, arm := range n.Cases {
			if !s.excludePattern(arm.Pattern) {
				return false
			}
		}
	case *frontend.UnsafeStmt:
		return false // Raw writes can bypass the checked local and slice operations.
	}
	return true
}

func (s *stableIndexScan) expression(expr frontend.Expr) bool {
	switch e := expr.(type) {
	case *frontend.IndexExpr:
		s.allowedBase, _ = e.Base.(*frontend.IdentExpr)
		if base := s.allowedBase; base != nil && s.extents[base.Name] != 0 {
			id, local := e.Index.(*frontend.IdentExpr)
			previous, visited := s.sites[e]
			s.sites[e] = s.initialized[base.Name] && (!local || s.initialized[id.Name]) &&
				(!visited || previous)
		}
	case *frontend.FieldAccessExpr:
		if e.Field == "len" {
			s.allowedBase, _ = e.Base.(*frontend.IdentExpr)
		}
	case *frontend.IdentExpr:
		// Only direct element and length reads expose no alias of the header.
		if s.headers[e.Name] && e != s.allowedBase {
			s.exclude(e.Name)
		}
		s.allowedBase = nil
	case *frontend.CallExpr:
		if e.Name != frontend.CastCall {
			for _, arg := range e.Args {
				if id, ok := arg.(*frontend.IdentExpr); ok {
					// A call can take the address or use an inout argument.
					s.exclude(id.Name)
				}
			}
		}
	case *frontend.MatchExpr:
		s.exclude(e.ScrutineeLocal, e.ResultLocal)
		for _, arm := range e.Cases {
			if !s.excludePattern(arm.Pattern) {
				return false
			}
		}
	case *frontend.CatchExpr:
		s.exclude(e.ErrorLocal, e.ResultLocal)
		for _, arm := range e.Cases {
			if !s.excludePattern(arm.Pattern) {
				return false
			}
		}
	case *frontend.ClosureExpr:
		return false // A lifted body can capture locals and run at another site.
	}
	return true
}

func (s *stableIndexScan) excludePattern(pattern frontend.Expr) bool {
	return (sourceVisitor{expr: func(expr frontend.Expr) bool {
		switch e := expr.(type) {
		case *frontend.IdentExpr:
			s.exclude(e.Name)
		case *frontend.SomePatternExpr:
			s.exclude(e.Name)
		case *frontend.EnumCasePatternExpr:
			s.exclude(e.Bindings...)
		}
		return true
	}}).expression(pattern)
}

// AllocationLengthExpr returns the length operand of the checked slice allocators.
func AllocationLengthExpr(call *frontend.CallExpr) (frontend.Expr, bool) {
	if call == nil {
		return nil, false
	}
	name := call.Name
	if target, ok := semantics.ResolveBuiltinAlias(name); ok {
		name = target
	}
	switch name {
	case "core.make_u8", "core.make_u16", "core.make_i32", "core.make_bool":
		if len(call.Args) == 1 {
			return call.Args[0], true
		}
	case "core.island_make_u8", "core.island_make_u16", "core.island_make_i32",
		"core.island_make_bool":
		if len(call.Args) >= 2 {
			return call.Args[1], true
		}
	}
	return nil, false
}
