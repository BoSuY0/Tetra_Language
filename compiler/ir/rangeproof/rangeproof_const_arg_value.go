package rangeproof

import (
	"sort"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/sema/semantics"
)

func (c *helperOffsetCallCollector) constArgValue(expr frontend.Expr) (int64, bool) {
	switch e := expr.(type) {
	case *frontend.NumberExpr:
		v, ok := frontendNumberExprInt64(e)
		return v, ok && v <= maxSignedI32
	case *frontend.UnaryExpr:
		if e == nil || e.Op != frontend.TokenMinus {
			return 0, false
		}
		value, ok := c.constArgValue(e.X)
		if !ok {
			return 0, false
		}
		return addI32(0, -value)
	case *frontend.BinaryExpr:
		if e == nil {
			return 0, false
		}
		left, leftOK := c.constArgValue(e.Left)
		right, rightOK := c.constArgValue(e.Right)
		if !leftOK || !rightOK {
			return 0, false
		}
		switch e.Op {
		case frontend.TokenPlus:
			return addI32(left, right)
		case frontend.TokenMinus:
			return addI32(left, -right)
		default:
			return 0, false
		}
	case *frontend.IdentExpr:
		if e == nil || e.Name == "" {
			return 0, false
		}
		value, ok := c.consts[e.Name]
		return value, ok
	default:
		return 0, false
	}
}

func addI32(left, right int64) (int64, bool) {
	result, ok := checkedAddInt64(left, right)
	return result, ok && result >= -maxSignedI32-1 && result <= maxSignedI32
}

func helperOffsetIndexDelta(
	index frontend.Expr,
	offsetParams map[string]int,
) (string, int64, bool) {
	for name := range offsetParams {
		if delta, ok := helperOffsetIndexDeltaForParam(index, name); ok {
			return name, delta, true
		}
	}
	return "", 0, false
}

func helperOffsetIndexDeltaForParam(
	index frontend.Expr,
	offsetParam string,
) (int64, bool) {
	if offsetParam == "" {
		return 0, false
	}
	if id, ok := index.(*frontend.IdentExpr); ok && id != nil &&
		id.Name == offsetParam {
		return 0, true
	}
	bin, ok := index.(*frontend.BinaryExpr)
	if !ok || bin == nil || bin.Op != frontend.TokenPlus {
		return 0, false
	}
	if id, ok := bin.Left.(*frontend.IdentExpr); ok && id != nil &&
		id.Name == offsetParam {
		delta, ok := helperSummaryConstInt(bin.Right)
		return delta, ok
	}
	if id, ok := bin.Right.(*frontend.IdentExpr); ok && id != nil &&
		id.Name == offsetParam {
		delta, ok := helperSummaryConstInt(bin.Left)
		return delta, ok
	}
	return 0, false
}

func helperOffsetReturnDelta(expr frontend.Expr, offsetParam string) (int64, bool) {
	delta, ok := helperOffsetIndexDeltaForParam(expr, offsetParam)
	return delta, ok && delta >= 0
}

type helperSummaryCandidate struct {
	Module     string
	ParamName  string
	ParamIndex int
	Stores     []HelperSummaryStore
	MaxIndex   int64
}

type helperSummaryCall struct {
	Caller     string
	ActualName string
	Length     int64
}

func helperSummaryCalleeCandidate(
	fn semantics.CheckedFunc,
) (helperSummaryCandidate, bool) {
	if fn.Decl == nil || len(fn.Decl.Params) == 0 {
		return helperSummaryCandidate{}, false
	}
	paramIndex := -1
	paramName := ""
	for i, param := range fn.Decl.Params {
		if param.Ownership == "inout" {
			info, ok := fn.Locals[param.Name]
			if !ok || info.TypeName != "[]u8" {
				return helperSummaryCandidate{}, false
			}
			if paramIndex >= 0 {
				return helperSummaryCandidate{}, false
			}
			paramIndex = i
			paramName = param.Name
		}
	}
	if paramIndex < 0 {
		return helperSummaryCandidate{}, false
	}
	scanner := helperSummaryCalleeScanner{paramName: paramName, safe: true}
	scanner.walkStatements(fn.Decl.Body)
	if !scanner.safe || len(scanner.stores) == 0 {
		return helperSummaryCandidate{}, false
	}
	sort.Slice(scanner.stores, func(i, j int) bool {
		return scanner.stores[i].Index < scanner.stores[j].Index
	})
	return helperSummaryCandidate{
		Module:     fn.Module,
		ParamName:  paramName,
		ParamIndex: paramIndex,
		Stores:     scanner.stores,
		MaxIndex:   scanner.maxIndex,
	}, true
}

type helperSummaryCalleeScanner struct {
	paramName string
	stores    []HelperSummaryStore
	maxIndex  int64
	safe      bool
}

func (s *helperSummaryCalleeScanner) walkStatements(stmts []frontend.Stmt) {
	for _, stmt := range stmts {
		if !s.safe {
			return
		}
		s.walkStatement(stmt)
	}
}

func (s *helperSummaryCalleeScanner) walkStatement(stmt frontend.Stmt) {
	switch st := stmt.(type) {
	case *frontend.LetStmt:
		if helperSummaryExprContainsPath(st.Value, s.paramName) {
			s.safe = false
		}
	case *frontend.AssignStmt:
		if idx, ok := st.Target.(*frontend.IndexExpr); ok && idx != nil && helperSummaryExprPath(
			idx.Base,
		) == s.paramName {
			index, ok := helperSummaryConstInt(idx.Index)
			if !ok || index < 0 || helperSummaryExprContainsPath(st.Value, s.paramName) {
				s.safe = false
				return
			}
			s.stores = append(s.stores, HelperSummaryStore{Index: index, Source: st.At})
			if len(s.stores) == 1 || index > s.maxIndex {
				s.maxIndex = index
			}
			return
		}
		if helperSummaryExprContainsPath(
			st.Target,
			s.paramName,
		) || helperSummaryExprContainsPath(
			st.Value,
			s.paramName,
		) {
			s.safe = false
		}
	case *frontend.ReturnStmt:
		if helperSummaryExprContainsPath(st.Value, s.paramName) {
			s.safe = false
		}
	case *frontend.ThrowStmt:
		if helperSummaryExprContainsPath(st.Value, s.paramName) {
			s.safe = false
		}
	case *frontend.PrintStmt:
		if helperSummaryExprContainsPath(st.Value, s.paramName) {
			s.safe = false
		}
	case *frontend.DropStmt:
		if helperSummaryExprContainsPath(st.Value, s.paramName) {
			s.safe = false
		}
	case *frontend.ExprStmt:
		if helperSummaryExprContainsPath(st.Expr, s.paramName) {
			s.safe = false
		}
	case *frontend.IfStmt:
		if helperSummaryExprContainsPath(st.Cond, s.paramName) {
			s.safe = false
			return
		}
		s.walkStatements(st.Then)
		s.walkStatements(st.Else)
	case *frontend.IfLetStmt:
		if helperSummaryExprContainsPath(
			st.Value,
			s.paramName,
		) || helperSummaryExprContainsPath(
			st.Pattern,
			s.paramName,
		) {
			s.safe = false
			return
		}
		s.walkStatements(st.Then)
		s.walkStatements(st.Else)
	case *frontend.WhileStmt:
		if helperSummaryExprContainsPath(st.Cond, s.paramName) {
			s.safe = false
			return
		}
		s.walkStatements(st.Body)
	case *frontend.ForRangeStmt:
		if helperSummaryExprContainsPath(st.Start, s.paramName) ||
			helperSummaryExprContainsPath(st.End, s.paramName) ||
			helperSummaryExprContainsPath(st.Iterable, s.paramName) {
			s.safe = false
			return
		}
		s.walkStatements(st.Body)
	case *frontend.MatchStmt:
		if helperSummaryExprContainsPath(st.Value, s.paramName) {
			s.safe = false
			return
		}
		for _, c := range st.Cases {
			if helperSummaryExprContainsPath(c.Guard, s.paramName) {
				s.safe = false
				return
			}
			s.walkStatements(c.Body)
		}
	case *frontend.UnsafeStmt:
		s.safe = false
	case *frontend.DeferStmt:
		if helperSummaryStatementsContainPath(st.Body, s.paramName) {
			s.safe = false
		}
	case *frontend.IslandStmt:
		if helperSummaryExprContainsPath(st.Size, s.paramName) {
			s.safe = false
			return
		}
		s.walkStatements(st.Body)
	}
}

type helperSummaryCallCollector struct {
	fn         semantics.CheckedFunc
	candidates map[string]helperSummaryCandidate
	allocLen   map[string]int64
	calls      map[string][]helperSummaryCall
	unsafe     map[string]bool
}

func (c *helperSummaryCallCollector) walkStatements(stmts []frontend.Stmt) {
	for _, stmt := range stmts {
		c.walkStatement(stmt)
	}
}

func (c *helperSummaryCallCollector) walkStatement(stmt frontend.Stmt) {
	switch st := stmt.(type) {
	case *frontend.LetStmt:
		c.walkExpr(st.Value)
		c.rememberLocalLength(st.Name, st.Value)
	case *frontend.AssignStmt:
		c.walkExpr(st.Value)
		c.walkExpr(st.Target)
		if id, ok := st.Target.(*frontend.IdentExpr); ok && id != nil {
			c.rememberLocalLength(id.Name, st.Value)
		}
	case *frontend.ReturnStmt:
		c.walkExpr(st.Value)
	case *frontend.ThrowStmt:
		c.walkExpr(st.Value)
	case *frontend.PrintStmt:
		c.walkExpr(st.Value)
	case *frontend.DropStmt:
		c.walkExpr(st.Value)
	case *frontend.ExprStmt:
		c.walkExpr(st.Expr)
	case *frontend.IfStmt:
		c.walkExpr(st.Cond)
		thenState := *c
		thenState.allocLen = cloneInt64MapLocal(c.allocLen)
		thenState.walkStatements(st.Then)
		elseState := *c
		elseState.allocLen = cloneInt64MapLocal(c.allocLen)
		elseState.walkStatements(st.Else)
		c.allocLen = intersectInt64MapValues(thenState.allocLen, elseState.allocLen)
	case *frontend.IfLetStmt:
		c.walkExpr(st.Value)
		c.walkExpr(st.Pattern)
		thenState := *c
		thenState.allocLen = cloneInt64MapLocal(c.allocLen)
		thenState.walkStatements(st.Then)
		elseState := *c
		elseState.allocLen = cloneInt64MapLocal(c.allocLen)
		elseState.walkStatements(st.Else)
	case *frontend.WhileStmt:
		c.walkExpr(st.Cond)
		bodyState := *c
		bodyState.allocLen = cloneInt64MapLocal(c.allocLen)
		bodyState.walkStatements(st.Body)
	case *frontend.ForRangeStmt:
		c.walkExpr(st.Start)
		c.walkExpr(st.End)
		c.walkExpr(st.Iterable)
		bodyState := *c
		bodyState.allocLen = cloneInt64MapLocal(c.allocLen)
		bodyState.walkStatements(st.Body)
	case *frontend.MatchStmt:
		c.walkExpr(st.Value)
		for _, mc := range st.Cases {
			c.walkExpr(mc.Guard)
			branch := *c
			branch.allocLen = cloneInt64MapLocal(c.allocLen)
			branch.walkStatements(mc.Body)
		}
	case *frontend.UnsafeStmt:
		nested := *c
		nested.allocLen = cloneInt64MapLocal(c.allocLen)
		nested.walkStatements(st.Body)
	case *frontend.DeferStmt:
		nested := *c
		nested.allocLen = cloneInt64MapLocal(c.allocLen)
		nested.walkStatements(st.Body)
	case *frontend.IslandStmt:
		c.walkExpr(st.Size)
		nested := *c
		nested.allocLen = cloneInt64MapLocal(c.allocLen)
		nested.walkStatements(st.Body)
	}
}

func (c *helperSummaryCallCollector) walkExpr(expr frontend.Expr) {
	if expr == nil {
		return
	}
	switch e := expr.(type) {
	case *frontend.CallExpr:
		c.recordCall(e)
		for _, arg := range e.Args {
			c.walkExpr(arg)
		}
	case *frontend.BinaryExpr:
		c.walkExpr(e.Left)
		c.walkExpr(e.Right)
	case *frontend.UnaryExpr:
		c.walkExpr(e.X)
	case *frontend.FieldAccessExpr:
		c.walkExpr(e.Base)
	case *frontend.IndexExpr:
		c.walkExpr(e.Base)
		c.walkExpr(e.Index)
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			c.walkExpr(field.Value)
		}
	case *frontend.MatchExpr:
		c.walkExpr(e.Value)
		for _, mc := range e.Cases {
			c.walkExpr(mc.Guard)
			c.walkExpr(mc.Value)
		}
	case *frontend.CatchExpr:
		c.walkExpr(e.Call)
		for _, mc := range e.Cases {
			c.walkExpr(mc.Guard)
			c.walkExpr(mc.Value)
		}
	case *frontend.TryExpr:
		c.walkExpr(e.X)
	case *frontend.AwaitExpr:
		c.walkExpr(e.X)
	case *frontend.ClosureExpr:
		if e.Decl != nil {
			for _, stmt := range e.Decl.Body {
				c.walkStatement(stmt)
			}
		}
	}
}

func (c *helperSummaryCallCollector) recordCall(call *frontend.CallExpr) {
	callee := helperSummaryResolvedCallName(c.fn.Module, call)
	candidate, ok := c.candidates[callee]
	if !ok {
		return
	}
	if c.fn.Module == "" || !strings.HasPrefix(callee, c.fn.Module+".") {
		c.unsafe[callee] = true
		return
	}
	if candidate.ParamIndex < 0 || candidate.ParamIndex >= len(call.Args) {
		c.unsafe[callee] = true
		return
	}
	actual := helperSummaryExprPath(call.Args[candidate.ParamIndex])
	length, ok := c.allocLen[actual]
	if !ok || actual == "" {
		c.unsafe[callee] = true
		return
	}
	c.calls[callee] = append(c.calls[callee], helperSummaryCall{
		Caller:     c.fn.Name,
		ActualName: actual,
		Length:     length,
	})
}

func (c *helperSummaryCallCollector) rememberLocalLength(
	name string,
	expr frontend.Expr,
) {
	if name == "" {
		return
	}
	if length, ok := helperSummaryAllocationLen(expr); ok {
		c.allocLen[name] = length
		return
	}
	if source := helperSummaryExprPath(expr); source != "" {
		if length, ok := c.allocLen[source]; ok {
			c.allocLen[name] = length
			return
		}
	}
	delete(c.allocLen, name)
}

func helperSummaryResolvedCallName(moduleName string, call *frontend.CallExpr) string {
	if call == nil || call.Name == "" {
		return ""
	}
	name := call.Name
	if target, ok := semantics.ResolveBuiltinAlias(name); ok {
		name = target
	}
	if strings.Contains(name, ".") {
		return name
	}
	if moduleName != "" {
		return moduleName + "." + name
	}
	return name
}

func helperSummaryAllocationLen(expr frontend.Expr) (int64, bool) {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil || len(call.Args) != 1 {
		return 0, false
	}
	name := call.Name
	if target, ok := semantics.ResolveBuiltinAlias(name); ok {
		name = target
	}
	if name != "core.make_u8" && name != "make_u8" {
		return 0, false
	}
	length, ok := helperSummaryConstInt(call.Args[0])
	return length, ok && length >= 0
}

func helperSummaryConstInt(expr frontend.Expr) (int64, bool) {
	switch e := expr.(type) {
	case *frontend.NumberExpr:
		return frontendNumberExprInt64(e)
	case *frontend.UnaryExpr:
		if e == nil || e.Op != frontend.TokenMinus {
			return 0, false
		}
		value, ok := helperSummaryConstInt(e.X)
		if !ok {
			return 0, false
		}
		return -value, true
	default:
		return 0, false
	}
}

func helperSummaryStatementsContainPath(stmts []frontend.Stmt, path string) bool {
	scanner := helperSummaryPathScanner{path: path}
	for _, stmt := range stmts {
		scanner.walkStatement(stmt)
		if scanner.found {
			return true
		}
	}
	return false
}

type helperSummaryPathScanner struct {
	path  string
	found bool
}

func (s *helperSummaryPathScanner) walkStatement(stmt frontend.Stmt) {
	switch st := stmt.(type) {
	case *frontend.LetStmt:
		s.walkExpr(st.Value)
	case *frontend.AssignStmt:
		s.walkExpr(st.Target)
		s.walkExpr(st.Value)
	case *frontend.ReturnStmt:
		s.walkExpr(st.Value)
	case *frontend.ThrowStmt:
		s.walkExpr(st.Value)
	case *frontend.PrintStmt:
		s.walkExpr(st.Value)
	case *frontend.DropStmt:
		s.walkExpr(st.Value)
	case *frontend.ExprStmt:
		s.walkExpr(st.Expr)
	case *frontend.IfStmt:
		s.walkExpr(st.Cond)
		for _, nested := range st.Then {
			s.walkStatement(nested)
		}
		for _, nested := range st.Else {
			s.walkStatement(nested)
		}
	case *frontend.IfLetStmt:
		s.walkExpr(st.Pattern)
		s.walkExpr(st.Value)
		for _, nested := range st.Then {
			s.walkStatement(nested)
		}
		for _, nested := range st.Else {
			s.walkStatement(nested)
		}
	case *frontend.WhileStmt:
		s.walkExpr(st.Cond)
		for _, nested := range st.Body {
			s.walkStatement(nested)
		}
	case *frontend.ForRangeStmt:
		s.walkExpr(st.Start)
		s.walkExpr(st.End)
		s.walkExpr(st.Iterable)
		for _, nested := range st.Body {
			s.walkStatement(nested)
		}
	case *frontend.MatchStmt:
		s.walkExpr(st.Value)
		for _, mc := range st.Cases {
			s.walkExpr(mc.Guard)
			for _, nested := range mc.Body {
				s.walkStatement(nested)
			}
		}
	case *frontend.UnsafeStmt:
		for _, nested := range st.Body {
			s.walkStatement(nested)
		}
	case *frontend.DeferStmt:
		for _, nested := range st.Body {
			s.walkStatement(nested)
		}
	case *frontend.IslandStmt:
		s.walkExpr(st.Size)
		for _, nested := range st.Body {
			s.walkStatement(nested)
		}
	}
}

func (s *helperSummaryPathScanner) walkExpr(expr frontend.Expr) {
	if s.found || expr == nil {
		return
	}
	if helperSummaryExprPath(expr) == s.path {
		s.found = true
		return
	}
	switch e := expr.(type) {
	case *frontend.CallExpr:
		for _, arg := range e.Args {
			s.walkExpr(arg)
		}
	case *frontend.BinaryExpr:
		s.walkExpr(e.Left)
		s.walkExpr(e.Right)
	case *frontend.UnaryExpr:
		s.walkExpr(e.X)
	case *frontend.FieldAccessExpr:
		s.walkExpr(e.Base)
	case *frontend.IndexExpr:
		s.walkExpr(e.Base)
		s.walkExpr(e.Index)
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			s.walkExpr(field.Value)
		}
	case *frontend.MatchExpr:
		s.walkExpr(e.Value)
		for _, mc := range e.Cases {
			s.walkExpr(mc.Guard)
			s.walkExpr(mc.Value)
		}
	case *frontend.CatchExpr:
		s.walkExpr(e.Call)
		for _, mc := range e.Cases {
			s.walkExpr(mc.Guard)
			s.walkExpr(mc.Value)
		}
	case *frontend.TryExpr:
		s.walkExpr(e.X)
	case *frontend.AwaitExpr:
		s.walkExpr(e.X)
	case *frontend.ClosureExpr:
		if e.Decl != nil {
			for _, stmt := range e.Decl.Body {
				s.walkStatement(stmt)
			}
		}
	}
}

func helperSummaryExprContainsPath(expr frontend.Expr, path string) bool {
	if path == "" {
		return false
	}
	scanner := helperSummaryPathScanner{path: path}
	scanner.walkExpr(expr)
	return scanner.found
}

func helperSummaryExprPath(expr frontend.Expr) string {
	switch e := expr.(type) {
	case *frontend.IdentExpr:
		if e == nil {
			return ""
		}
		return e.Name
	case *frontend.FieldAccessExpr:
		if e == nil {
			return ""
		}
		base := helperSummaryExprPath(e.Base)
		if base == "" || e.Field == "" {
			return ""
		}
		return base + "." + e.Field
	default:
		return ""
	}
}

func cloneInt64MapLocal(in map[string]int64) map[string]int64 {
	out := make(map[string]int64, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func intersectInt64MapValues(
	left map[string]int64,
	right map[string]int64,
) map[string]int64 {
	out := map[string]int64{}
	keys := make([]string, 0, len(left))
	for key := range left {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if value, ok := right[key]; ok && value == left[key] {
			out[key] = value
		}
	}
	return out
}
