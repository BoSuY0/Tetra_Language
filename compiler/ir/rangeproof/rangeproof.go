package rangeproof

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/sema/semantics"
)

const maxInt64 = int64(^uint64(0) >> 1)

const minInt64 = -maxInt64 - 1

type BoundKind string

const (
	BoundUnknown     BoundKind = "unknown"
	BoundConst       BoundKind = "const"
	BoundSymbol      BoundKind = "symbol"
	BoundSymbolPlus  BoundKind = "symbol_plus"
	BoundSymbolMinus BoundKind = "symbol_minus"
)

type Bound struct {
	Kind   BoundKind
	Symbol string
	Const  int64
}

type Range struct {
	Value          string
	Known          bool
	Lower          Bound
	Upper          Bound
	InclusiveLower bool
	InclusiveUpper bool
	Derivation     []string
}

func Unknown(value string) Range {
	return Range{Value: value}
}

func Const(value int64) Bound {
	return Bound{Kind: BoundConst, Const: value}
}

func Symbol(name string) Bound {
	if name == "" {
		return Bound{Kind: BoundUnknown}
	}
	return Bound{Kind: BoundSymbol, Symbol: name}
}

func SymbolPlus(name string, delta int64) Bound {
	if delta == 0 {
		return Symbol(name)
	}
	return Bound{Kind: BoundSymbolPlus, Symbol: name, Const: delta}
}

func SymbolMinus(name string, delta int64) Bound {
	if delta == 0 {
		return Symbol(name)
	}
	return Bound{Kind: BoundSymbolMinus, Symbol: name, Const: delta}
}

func LessThanLen(value string, base string) Range {
	return Range{
		Value:          value,
		Known:          true,
		Lower:          Const(0),
		Upper:          Symbol(base + ".len"),
		InclusiveLower: true,
		InclusiveUpper: false,
		Derivation:     []string{"non_negative", "less_than_len"},
	}
}

func LessEqualLenMinusOne(value string, base string) Range {
	return Range{
		Value:          value,
		Known:          true,
		Lower:          Const(0),
		Upper:          SymbolMinus(base+".len", 1),
		InclusiveLower: true,
		InclusiveUpper: true,
		Derivation:     []string{"non_negative", "less_equal_len_minus_one"},
	}
}

func AddConst(r Range, value string, delta int64) Range {
	if !r.Known {
		return Unknown(value)
	}
	out := r
	out.Value = value
	out.Lower = addBoundConst(out.Lower, delta)
	out.Upper = addBoundConst(out.Upper, delta)
	if !boundKnown(out.Lower) || !boundKnown(out.Upper) {
		return Unknown(value)
	}
	out.Derivation = appendDerivation(
		out.Derivation,
		fmt.Sprintf("add_const:%d", delta),
	)
	return out
}

func SubConst(r Range, value string, delta int64) Range {
	if !r.Known {
		return Unknown(value)
	}
	out := r
	out.Value = value
	out.Lower = addBoundConst(out.Lower, -delta)
	out.Upper = addBoundConst(out.Upper, -delta)
	if !boundKnown(out.Lower) || !boundKnown(out.Upper) {
		return Unknown(value)
	}
	out.Derivation = appendDerivation(
		out.Derivation,
		fmt.Sprintf("sub_const:%d", delta),
	)
	return out
}

func MinClamp(value string, lower Bound, upper Bound) Range {
	return Range{
		Value:          value,
		Known:          boundKnown(lower) && boundKnown(upper),
		Lower:          lower,
		Upper:          upper,
		InclusiveLower: true,
		InclusiveUpper: true,
		Derivation:     []string{"min_max_clamp"},
	}
}

func MaxClamp(value string, lower Bound, upper Bound) Range {
	return Range{
		Value:          value,
		Known:          boundKnown(lower) && boundKnown(upper),
		Lower:          lower,
		Upper:          upper,
		InclusiveLower: true,
		InclusiveUpper: true,
		Derivation:     []string{"min_max_clamp"},
	}
}

func Join(a Range, b Range) Range {
	if !a.Known || !b.Known || a.Value != b.Value {
		return Unknown(a.Value)
	}
	if a.Lower != b.Lower || a.InclusiveLower != b.InclusiveLower {
		return Unknown(a.Value)
	}
	upper, inclusiveUpper, ok := joinUpper(
		a.Upper,
		a.InclusiveUpper,
		b.Upper,
		b.InclusiveUpper,
	)
	if !ok {
		return Unknown(a.Value)
	}
	return Range{
		Value:          a.Value,
		Known:          true,
		Lower:          a.Lower,
		Upper:          upper,
		InclusiveLower: a.InclusiveLower,
		InclusiveUpper: inclusiveUpper,
		Derivation: appendDerivation(
			mergeDerivation(a.Derivation, b.Derivation),
			"join",
		),
	}
}

func Widen(previous Range, next Range) Range {
	return Join(previous, next)
}

func addBoundConst(bound Bound, delta int64) Bound {
	if delta == 0 {
		return bound
	}
	switch bound.Kind {
	case BoundConst:
		value, ok := checkedAddInt64(bound.Const, delta)
		if !ok {
			return Bound{Kind: BoundUnknown}
		}
		return Const(value)
	case BoundSymbol:
		if delta > 0 {
			return SymbolPlus(bound.Symbol, delta)
		}
		return SymbolMinus(bound.Symbol, -delta)
	case BoundSymbolPlus:
		value, ok := checkedAddInt64(bound.Const, delta)
		if !ok {
			return Bound{Kind: BoundUnknown}
		}
		return symbolOffset(bound.Symbol, value)
	case BoundSymbolMinus:
		value, ok := checkedAddInt64(-bound.Const, delta)
		if !ok {
			return Bound{Kind: BoundUnknown}
		}
		return symbolOffset(bound.Symbol, value)
	default:
		return Bound{Kind: BoundUnknown}
	}
}

func checkedAddInt64(left int64, right int64) (int64, bool) {
	if right > 0 && left > maxInt64-right {
		return 0, false
	}
	if right < 0 && left < minInt64-right {
		return 0, false
	}
	return left + right, true
}

func symbolOffset(symbol string, delta int64) Bound {
	switch {
	case delta == 0:
		return Symbol(symbol)
	case delta > 0:
		return SymbolPlus(symbol, delta)
	default:
		return SymbolMinus(symbol, -delta)
	}
}

func joinUpper(a Bound, aInclusive bool, b Bound, bInclusive bool) (Bound, bool, bool) {
	if a == b {
		return a, aInclusive || bInclusive, true
	}
	if a.Kind == BoundSymbol && b.Kind == BoundSymbolMinus && a.Symbol == b.Symbol &&
		b.Const >= 0 {
		return a, false, true
	}
	if b.Kind == BoundSymbol && a.Kind == BoundSymbolMinus && b.Symbol == a.Symbol &&
		a.Const >= 0 {
		return b, false, true
	}
	return Bound{}, false, false
}

func boundKnown(bound Bound) bool {
	return bound.Kind != "" && bound.Kind != BoundUnknown
}

func appendDerivation(in []string, item string) []string {
	out := append([]string(nil), in...)
	if item != "" {
		out = append(out, item)
	}
	return out
}

func mergeDerivation(a []string, b []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(a)+len(b))
	for _, item := range append(append([]string(nil), a...), b...) {
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out
}

func isZeroIntegerLiteral(expr frontend.Expr) bool {
	num, ok := expr.(*frontend.NumberExpr)
	value, exact := frontendNumberExprInt64(num)
	return ok && num != nil && exact && value == 0
}

func frontendNumberExprInt64(expr *frontend.NumberExpr) (int64, bool) {
	if expr == nil || expr.Literal.Suffix != frontend.IntegerLiteralSuffixNone ||
		expr.Literal.MagnitudeU64 > uint64(^uint64(0)>>1) {
		return 0, false
	}
	return int64(expr.Literal.MagnitudeU64), true
}

type HelperSummaryStore struct {
	Index  int64
	Source frontend.Position
}

type HelperSummaryProof struct {
	Callee     string
	Caller     string
	ParamName  string
	ParamIndex int
	ActualName string
	Length     int64
	Stores     []HelperSummaryStore
}

func (p HelperSummaryProof) Empty() bool {
	return p.Callee == "" || p.ParamName == "" || len(p.Stores) == 0
}

func (p HelperSummaryProof) StoreForIndex(index int64) (HelperSummaryStore, bool) {
	for _, store := range p.Stores {
		if store.Index == index {
			return store, true
		}
	}
	return HelperSummaryStore{}, false
}

func (p HelperSummaryProof) Derivation() []string {
	return []string{
		"helper_summary_local_call",
		"caller:" + p.Caller,
		"callee:" + p.Callee,
		"param:" + p.ParamName,
		"actual:" + p.ActualName,
		"caller_known_length:" + strconv.FormatInt(p.Length, 10),
	}
}

func (p HelperSummaryProof) Condition(index int64) string {
	return fmt.Sprintf(
		"%s -> %s %s.len >= %d && %d < %d",
		p.Caller,
		p.Callee,
		p.ParamName,
		p.Length,
		index,
		p.Length,
	)
}

func HelperSummaryBoundsProofID(
	paramName string,
	index int64,
	pos frontend.Position,
) string {
	paramName = strings.NewReplacer(".", "_", " ", "_").Replace(paramName)
	if paramName == "" {
		paramName = "param"
	}
	return fmt.Sprintf(
		"proof:helper-summary:%d:%s:%d:%d",
		index,
		paramName,
		pos.Line,
		pos.Col,
	)
}

func CollectHelperSummaryProofs(
	checked *semantics.CheckedProgram,
) map[string]HelperSummaryProof {
	if checked == nil {
		return nil
	}
	candidates := map[string]helperSummaryCandidate{}
	for _, fn := range checked.Funcs {
		if candidate, ok := helperSummaryCalleeCandidate(fn); ok {
			candidates[fn.Name] = candidate
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	calls := map[string][]helperSummaryCall{}
	unsafeCallee := map[string]bool{}
	for _, fn := range checked.Funcs {
		collector := helperSummaryCallCollector{
			fn:         fn,
			candidates: candidates,
			allocLen:   map[string]int64{},
			calls:      calls,
			unsafe:     unsafeCallee,
		}
		collector.walkStatements(fn.Decl.Body)
	}
	out := map[string]HelperSummaryProof{}
	for callee, candidate := range candidates {
		if unsafeCallee[callee] || len(calls[callee]) != 1 {
			continue
		}
		minLength := int64(0)
		caller := ""
		actual := ""
		allSafe := true
		for i, call := range calls[callee] {
			if call.Length <= candidate.MaxIndex {
				allSafe = false
				break
			}
			if i == 0 || call.Length < minLength {
				minLength = call.Length
				caller = call.Caller
				actual = call.ActualName
			}
		}
		if !allSafe || minLength <= candidate.MaxIndex {
			continue
		}
		out[callee] = HelperSummaryProof{
			Callee:     callee,
			Caller:     caller,
			ParamName:  candidate.ParamName,
			ParamIndex: candidate.ParamIndex,
			ActualName: actual,
			Length:     minLength,
			Stores:     append([]HelperSummaryStore(nil), candidate.Stores...),
		}
	}
	return out
}

type HelperOffsetAccess struct {
	Delta       int64
	ActualIndex int64
	Operation   string
	Source      frontend.Position
}

type HelperOffsetProof struct {
	Callee           string
	Caller           string
	ParamName        string
	ParamIndex       int
	OffsetParamName  string
	OffsetParamIndex int
	ActualName       string
	Length           int64
	ActualOffset     int64
	MaxDelta         int64
	Accesses         []HelperOffsetAccess
}

func (p HelperOffsetProof) Empty() bool {
	return p.Callee == "" || p.ParamName == "" || p.OffsetParamName == "" ||
		len(p.Accesses) == 0
}

func (p HelperOffsetProof) AccessForIndex(
	index frontend.Expr,
	operation string,
) (HelperOffsetAccess, bool) {
	if p.Empty() {
		return HelperOffsetAccess{}, false
	}
	delta, ok := helperOffsetIndexDeltaForParam(index, p.OffsetParamName)
	if !ok || delta < 0 {
		return HelperOffsetAccess{}, false
	}
	actualIndex, ok := checkedAddInt64(p.ActualOffset, delta)
	if !ok || actualIndex < 0 || actualIndex >= p.Length {
		return HelperOffsetAccess{}, false
	}
	for _, access := range p.Accesses {
		if access.Delta == delta && (operation == "" || access.Operation == operation) {
			access.ActualIndex = actualIndex
			return access, true
		}
	}
	return HelperOffsetAccess{}, false
}

func (p HelperOffsetProof) Derivation(access HelperOffsetAccess) []string {
	return []string{
		"helper_offset_local_call",
		"caller:" + p.Caller,
		"callee:" + p.Callee,
		"param:" + p.ParamName,
		"actual:" + p.ActualName,
		"offset_param:" + p.OffsetParamName,
		"actual_offset:" + strconv.FormatInt(p.ActualOffset, 10),
		"access_delta:" + strconv.FormatInt(access.Delta, 10),
		"caller_known_length:" + strconv.FormatInt(p.Length, 10),
		"max_access_delta:" + strconv.FormatInt(p.MaxDelta, 10),
	}
}

func (p HelperOffsetProof) Condition(access HelperOffsetAccess) string {
	return fmt.Sprintf(
		"%s -> %s %s.len >= %d && actual_offset %d >= 0 && %d < %d",
		p.Caller,
		p.Callee,
		p.ParamName,
		p.Length,
		p.ActualOffset,
		access.ActualIndex,
		p.Length,
	)
}

func HelperOffsetBoundsProofID(
	paramName string,
	actualIndex int64,
	pos frontend.Position,
) string {
	paramName = strings.NewReplacer(".", "_", " ", "_").Replace(paramName)
	if paramName == "" {
		paramName = "param"
	}
	return fmt.Sprintf(
		"proof:helper-offset:%d:%s:%d:%d",
		actualIndex,
		paramName,
		pos.Line,
		pos.Col,
	)
}

func CollectHelperOffsetProofs(
	checked *semantics.CheckedProgram,
) map[string]HelperOffsetProof {
	if checked == nil {
		return nil
	}
	candidates := map[string]helperOffsetCandidate{}
	for _, fn := range checked.Funcs {
		if !privateRangeHelper(checked, fn) {
			continue
		}
		if candidate, ok := helperOffsetCalleeCandidate(fn); ok {
			candidates[fn.Name] = candidate
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	calls := map[string][]helperOffsetCall{}
	unsafeCallee := map[string]bool{}
	resolve := sourceCallResolver(checked.FuncSigs)
	interested := func(name string) bool {
		_, ok := candidates[name]
		return ok
	}
	writeElementsOnly := func(name string, index int) bool {
		candidate, ok := candidates[name]
		return ok && candidate.ParamIndex == index
	}
	for _, fn := range checked.Funcs {
		if fn.Decl == nil {
			continue
		}
		facts := callerLengthFacts{
			resolve: resolve, fn: fn, signatures: checked.FuncSigs,
			globals: checked.GlobalsByModule[fn.Module], writeElementsOnly: writeElementsOnly,
		}
		if !facts.collect(interested, unsafeCallee) {
			return nil
		}
		if len(facts.calls) == 0 {
			continue
		}
		byCall := make(map[*frontend.CallExpr]int, len(facts.calls))
		for _, site := range facts.calls {
			byCall[site.expr] = site.top
		}
		collector := helperOffsetCallCollector{
			fn:         fn,
			candidates: candidates,
			facts:      &facts,
			notVisited: byCall,
			consts:     map[string]int64{},
			calls:      calls,
			unsafe:     unsafeCallee,
		}
		collector.walkStatements(fn.Decl.Body)
		for missed := range collector.notVisited {
			unsafeCallee[resolve(fn, missed.Name, missed.At)] = true
		}
	}
	invalidateGlobalReferences(checked, resolve, interested, unsafeCallee)
	out := map[string]HelperOffsetProof{}
	for callee, candidate := range candidates {
		callSites := calls[callee]
		if unsafeCallee[callee] || len(callSites) == 0 {
			continue
		}
		firstOffset := callSites[0].ActualOffset
		minLength := callSites[0].Length
		caller := callSites[0].Caller
		actual := callSites[0].ActualName
		allSafe := true
		for _, call := range callSites {
			if call.ActualOffset != firstOffset {
				allSafe = false
				break
			}
			if call.Length < minLength {
				minLength = call.Length
				caller = call.Caller
				actual = call.ActualName
			}
			maxIndex, ok := checkedAddInt64(call.ActualOffset, candidate.MaxDelta)
			if !ok || call.ActualOffset < 0 || maxIndex < 0 || maxIndex >= call.Length {
				allSafe = false
				break
			}
		}
		if !allSafe {
			continue
		}
		out[callee] = HelperOffsetProof{
			Callee:           callee,
			Caller:           caller,
			ParamName:        candidate.ParamName,
			ParamIndex:       candidate.ParamIndex,
			OffsetParamName:  candidate.OffsetParamName,
			OffsetParamIndex: candidate.OffsetParamIndex,
			ActualName:       actual,
			Length:           minLength,
			ActualOffset:     firstOffset,
			MaxDelta:         candidate.MaxDelta,
			Accesses:         append([]HelperOffsetAccess(nil), candidate.Accesses...),
		}
	}
	return out
}

type helperOffsetCandidate struct {
	Module           string
	ParamName        string
	ParamIndex       int
	OffsetParamName  string
	OffsetParamIndex int
	Accesses         []HelperOffsetAccess
	MaxDelta         int64
	ReturnDelta      int64
	HasReturnDelta   bool
}

type helperOffsetCall struct {
	Caller       string
	ActualName   string
	Length       int64
	ActualOffset int64
}

func helperOffsetCalleeCandidate(
	fn semantics.CheckedFunc,
) (helperOffsetCandidate, bool) {
	if fn.Decl == nil || len(fn.Decl.Params) == 0 {
		return helperOffsetCandidate{}, false
	}
	sliceParams := map[string]int{}
	offsetParams := map[string]int{}
	for i, param := range fn.Decl.Params {
		info, ok := fn.Locals[param.Name]
		if !ok {
			continue
		}
		switch info.TypeName {
		case "[]u8":
			sliceParams[param.Name] = i
		case "Int", "i32":
			offsetParams[param.Name] = i
		}
	}
	if len(sliceParams) == 0 || len(offsetParams) == 0 {
		return helperOffsetCandidate{}, false
	}
	scanner := helperOffsetCalleeScanner{
		sliceParams:  sliceParams,
		offsetParams: offsetParams,
		safe:         true,
	}
	for i, stmt := range fn.Decl.Body {
		switch s := stmt.(type) {
		case *frontend.LetStmt:
			scanner.walkExpr(s.Value)
		case *frontend.AssignStmt:
			index, ok := s.Target.(*frontend.IndexExpr)
			if !ok || s.CompoundValue != nil {
				return helperOffsetCandidate{}, false
			}
			scanner.recordIndexAccess(index, "index_store", s.At)
			scanner.walkExpr(s.Value)
		case *frontend.ReturnStmt:
			if i != len(fn.Decl.Body)-1 {
				return helperOffsetCandidate{}, false
			}
			scanner.walkExpr(s.Value)
		default:
			return helperOffsetCandidate{}, false
		}
	}
	if !scanner.safe || scanner.paramName == "" || scanner.offsetParamName == "" ||
		len(scanner.accesses) == 0 {
		return helperOffsetCandidate{}, false
	}
	sort.Slice(scanner.accesses, func(i, j int) bool {
		if scanner.accesses[i].Delta == scanner.accesses[j].Delta {
			return scanner.accesses[i].Source.Line < scanner.accesses[j].Source.Line ||
				(scanner.accesses[i].Source.Line ==
					scanner.accesses[j].Source.Line &&
					scanner.accesses[i].Source.Col <
						scanner.accesses[j].Source.Col)
		}
		return scanner.accesses[i].Delta < scanner.accesses[j].Delta
	})
	var returnDelta int64
	var hasReturnDelta bool
	if last, ok := fn.Decl.Body[len(fn.Decl.Body)-1].(*frontend.ReturnStmt); ok &&
		fn.ReturnType == "i32" {
		returnDelta, hasReturnDelta = helperOffsetReturnDelta(last.Value, scanner.offsetParamName)
	}
	return helperOffsetCandidate{
		Module:           fn.Module,
		ParamName:        scanner.paramName,
		ParamIndex:       sliceParams[scanner.paramName],
		OffsetParamName:  scanner.offsetParamName,
		OffsetParamIndex: offsetParams[scanner.offsetParamName],
		Accesses:         scanner.accesses,
		MaxDelta:         scanner.maxDelta,
		ReturnDelta:      returnDelta,
		HasReturnDelta:   hasReturnDelta,
	}, true
}

type helperOffsetCalleeScanner struct {
	sliceParams     map[string]int
	offsetParams    map[string]int
	paramName       string
	offsetParamName string
	accesses        []HelperOffsetAccess
	maxDelta        int64
	safe            bool
}

func (s *helperOffsetCalleeScanner) walkExpr(expr frontend.Expr) {
	if !s.safe || expr == nil {
		return
	}
	switch e := expr.(type) {
	case *frontend.IndexExpr:
		s.recordIndexAccess(e, "index_load", e.Pos())
	case *frontend.CallExpr:
		if e.Name != frontend.CastCall || len(e.Args) != 1 {
			s.safe = false
			return
		}
		s.walkExpr(e.Args[0])
	case *frontend.BinaryExpr:
		s.walkExpr(e.Left)
		s.walkExpr(e.Right)
	case *frontend.UnaryExpr:
		s.walkExpr(e.X)
	case *frontend.IdentExpr:
		_, escapes := s.sliceParams[e.Name]
		s.safe = !escapes
	case *frontend.NumberExpr, *frontend.BoolLitExpr, *frontend.UnitExpr:
	default:
		s.safe = false
	}
}

func (s *helperOffsetCalleeScanner) recordIndexAccess(
	index *frontend.IndexExpr,
	operation string,
	pos frontend.Position,
) {
	if !s.safe || index == nil {
		return
	}
	base := helperSummaryExprPath(index.Base)
	if _, ok := s.sliceParams[base]; !ok || base == "" {
		s.safe = false
		return
	}
	offsetName, delta, ok := helperOffsetIndexDelta(index.Index, s.offsetParams)
	if !ok || delta < 0 {
		s.safe = false
		return
	}
	if s.paramName == "" {
		s.paramName = base
	} else if s.paramName != base {
		s.safe = false
		return
	}
	if s.offsetParamName == "" {
		s.offsetParamName = offsetName
	} else if s.offsetParamName != offsetName {
		s.safe = false
		return
	}
	s.accesses = append(
		s.accesses,
		HelperOffsetAccess{Delta: delta, Operation: operation, Source: pos},
	)
	if len(s.accesses) == 1 || delta > s.maxDelta {
		s.maxDelta = delta
	}
}

type helperOffsetCallCollector struct {
	fn         semantics.CheckedFunc
	candidates map[string]helperOffsetCandidate
	facts      *callerLengthFacts
	notVisited map[*frontend.CallExpr]int
	consts     map[string]int64
	calls      map[string][]helperOffsetCall
	unsafe     map[string]bool
}

func (c *helperOffsetCallCollector) walkStatements(stmts []frontend.Stmt) {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.LetStmt:
			c.walkExpr(s.Value)
			c.remember(s.Name, s.Value)
		case *frontend.AssignStmt:
			c.walkExpr(s.Target, s.Value, s.CompoundValue)
			if name := localName(s.Target); name != "" {
				if s.CompoundValue != nil {
					delete(c.consts, name)
				} else {
					c.remember(name, s.Value)
				}
			}
		case *frontend.IfStmt:
			c.walkExpr(s.Cond)
			c.branches(s.Then, s.Else)
		case *frontend.IfLetStmt:
			c.walkExpr(s.Value)
			c.branches(s.Then, s.Else)
		case *frontend.WhileStmt:
			c.withoutMutableValues()
			c.walkExpr(s.Cond)
			nested := c.branch()
			nested.walkStatements(s.Body)
		case *frontend.ForRangeStmt:
			c.withoutMutableValues()
			c.walkExpr(s.Start, s.End, s.Iterable)
			nested := c.branch()
			nested.walkStatements(s.Body)
		case *frontend.MatchStmt:
			c.walkExpr(s.Value)
			for _, arm := range s.Cases {
				nested := c.branch()
				nested.walkExpr(arm.Guard)
				nested.walkStatements(arm.Body)
			}
			c.withoutMutableValues()
		case *frontend.DeferStmt:
			nested := c.branch()
			nested.withoutMutableValues()
			nested.walkStatements(s.Body)
		case *frontend.IslandStmt:
			c.walkExpr(s.Size)
			c.walkStatements(s.Body)
		case *frontend.UnsafeStmt:
			// The closed-call scan invalidates any proof that depends on this caller.
		case *frontend.ReturnStmt, *frontend.ThrowStmt, *frontend.PrintStmt,
			*frontend.ExprStmt, *frontend.ExpectStmt, *frontend.DropStmt, *frontend.FreeStmt:
			v := sourceVisitor{expr: c.observe}
			v.statement(stmt)
		}
	}
}

func (c *helperOffsetCallCollector) branch() helperOffsetCallCollector {
	nested := *c
	nested.consts = cloneInt64MapLocal(c.consts)
	return nested
}

func (c *helperOffsetCallCollector) branches(then, otherwise []frontend.Stmt) {
	left, right := c.branch(), c.branch()
	left.walkStatements(then)
	right.walkStatements(otherwise)
	c.consts = intersectInt64MapValues(left.consts, right.consts)
}

func (c *helperOffsetCallCollector) withoutMutableValues() {
	for name := range c.consts {
		if c.facts.written[name] {
			delete(c.consts, name)
		}
	}
}

func (c *helperOffsetCallCollector) walkExpr(exprs ...frontend.Expr) {
	v := sourceVisitor{expr: c.observe}
	v.expressions(exprs...)
}

func (c *helperOffsetCallCollector) observe(expr frontend.Expr) bool {
	if _, closure := expr.(*frontend.ClosureExpr); closure {
		return false // Its captured constants belong to a different frame.
	}
	if call, ok := expr.(*frontend.CallExpr); ok {
		c.recordCall(call)
	}
	return true
}

func (c *helperOffsetCallCollector) recordCall(call *frontend.CallExpr) {
	top, seen := c.notVisited[call]
	if !seen {
		return
	}
	delete(c.notVisited, call)
	callee := c.facts.resolve(c.fn, call.Name, call.At)
	candidate := c.candidates[callee]
	if c.fn.Module != candidate.Module || c.facts.unsafe ||
		candidate.ParamIndex >= len(call.Args) || candidate.OffsetParamIndex >= len(call.Args) {
		c.unsafe[callee] = true
		return
	}
	actual := localName(call.Args[candidate.ParamIndex])
	actualAt, declared := c.facts.declarations[actual]
	length, lengthOK := helperSummaryAllocationLen(c.facts.allocated[actual])
	offset, offsetOK := c.constArgValue(call.Args[candidate.OffsetParamIndex])
	maxIndex, addOK := checkedAddInt64(offset, candidate.MaxDelta)
	if !declared || actualAt >= top || c.facts.written[actual] || !lengthOK ||
		length > maxSignedI32 || !offsetOK || !addOK || offset < 0 || maxIndex >= length {
		c.unsafe[callee] = true
		return
	}
	c.calls[callee] = append(c.calls[callee], helperOffsetCall{
		Caller: c.fn.Name, ActualName: actual, Length: length, ActualOffset: offset,
	})
}

const maxSignedI32 = int64(1<<31 - 1)

func (c *helperOffsetCallCollector) remember(name string, expr frontend.Expr) {
	if !c.facts.exposed[name] && rangeI32(c.fn.Locals[name]) {
		if value, ok := c.callReturnConst(expr); ok {
			c.consts[name] = value
			return
		}
		if value, ok := c.constArgValue(expr); ok {
			c.consts[name] = value
			return
		}
	}
	delete(c.consts, name)
}

func (c *helperOffsetCallCollector) callReturnConst(expr frontend.Expr) (int64, bool) {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || c.facts.possiblyIndirect(call) {
		return 0, false
	}
	callee := c.facts.resolve(c.fn, call.Name, call.At)
	candidate, ok := c.candidates[callee]
	if !ok || candidate.Module != c.fn.Module || !candidate.HasReturnDelta ||
		candidate.OffsetParamIndex >= len(call.Args) {
		return 0, false
	}
	actualOffset, ok := c.constArgValue(call.Args[candidate.OffsetParamIndex])
	if !ok {
		return 0, false
	}
	return addI32(actualOffset, candidate.ReturnDelta)
}
