package semantics

import (
	"tetra_language/compiler/internal/frontend"
)

// matchArmV1 is the part of one match arm that every closedness question
// reads: the pattern it selects on, the guard that can still refuse it after
// the pattern accepted, and whether it is the default arm.
//
// A match statement and a match expression differ only in what an arm *does* --
// a body of statements, or a single value -- and no closedness question asks
// about that. Describing both as this triple is what lets the two share one
// answer, the same way the PLIR builder and the semantic carve-outs already
// share it.
type matchArmV1 struct {
	Pattern frontend.Expr
	Guard   frontend.Expr
	Default bool
}

func matchStatementArmsV1(stmt *frontend.MatchStmt) []matchArmV1 {
	arms := make([]matchArmV1, 0, len(stmt.Cases))
	for index := range stmt.Cases {
		matchCase := &stmt.Cases[index]
		arms = append(arms, matchArmV1{
			Pattern: matchCase.Pattern,
			Guard:   matchCase.Guard,
			Default: matchCase.Default,
		})
	}
	return arms
}

func matchExpressionArmsV1(expr *frontend.MatchExpr) []matchArmV1 {
	arms := make([]matchArmV1, 0, len(expr.Cases))
	for index := range expr.Cases {
		matchCase := &expr.Cases[index]
		arms = append(arms, matchArmV1{
			Pattern: matchCase.Pattern,
			Guard:   matchCase.Guard,
			Default: matchCase.Default,
		})
	}
	return arms
}

// catchExprArmsV1 is the third form the same triple describes.
//
// A catch arm is `{Pattern, Guard, Default, Value}` in the frontend, exactly
// like a match-expression arm, and the checker asks the same three
// exhaustiveness questions about it. Routing it through matchArmV1 is therefore
// not an analogy -- it is the same question about the same data.
func catchExprArmsV1(expr *frontend.CatchExpr) []matchArmV1 {
	arms := make([]matchArmV1, 0, len(expr.Cases))
	for index := range expr.Cases {
		catchCase := &expr.Cases[index]
		arms = append(arms, matchArmV1{
			Pattern: catchCase.Pattern,
			Guard:   catchCase.Guard,
			Default: catchCase.Default,
		})
	}
	return arms
}

// MatchStatementIsClosedV1 reports whether a match statement always enters one
// of its arms, so that control can never fall past the last test.
//
// This is the one question a release proof has to ask about a match, and both
// the semantic carve-outs and the PLIR builder have to answer it the same way:
// a match the builder treats as closed gets no fall-through edge to its join,
// and a semantic proof that disagreed would lift the quarantine from a function
// whose CFG the PLIR proof then reads differently. Exporting one answer is what
// keeps the two from drifting apart.
func MatchStatementIsClosedV1(
	stmt *frontend.MatchStmt,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	if stmt == nil {
		return false
	}
	return matchArmsAreClosedV1(
		matchStatementArmsV1(stmt),
		types,
		module,
		imports,
	)
}

// MatchExpressionIsClosedV1 answers the same question for a match expression.
//
// Every match expression the checker accepts is already exhaustive -- it is
// refused with "match expression must be exhaustive" otherwise, against the
// same three shapes below -- so in a well-typed program this is always true.
// It is still computed rather than assumed, because the quarantine runs in the
// signature pass where a scrutinee's type may not resolve, and a "no" there
// only draws a fall-through edge the program never takes. An edge too many
// costs coverage; an edge too few would let a proof conclude that a path which
// exists does not.
func MatchExpressionIsClosedV1(
	expr *frontend.MatchExpr,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	if expr == nil {
		return false
	}
	return matchArmsAreClosedV1(
		matchExpressionArmsV1(expr),
		types,
		module,
		imports,
	)
}

// CatchExpressionIsClosedV1 answers the same question for a catch expression.
//
// Like a match expression, every catch the checker accepts is exhaustive: it is
// refused with "catch expression must be exhaustive" otherwise, against the same
// three shapes. The checker asks them of `e.ErrorType`, which is the callee's
// declared `throws` type; this asks them of the patterns alone, for the reason
// matchArmsCoverOneEnumV1 gives -- the quarantine has to be decidable before any
// local has a type. The two can only disagree about a program the checker is
// already rejecting, and where they disagree here the answer is "not closed",
// which draws an edge rather than removing one.
//
// Closedness is a smaller part of the story for a catch than for a match. A
// catch never falls through on the error path once it is exhaustive, and it
// always has a second path the arms know nothing about: the call returning
// normally. That edge is drawn unconditionally by walkCatchExprV1.
func CatchExpressionIsClosedV1(
	expr *frontend.CatchExpr,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	if expr == nil {
		return false
	}
	return matchArmsAreClosedV1(
		catchExprArmsV1(expr),
		types,
		module,
		imports,
	)
}

// matchArmsAreClosedV1 is the one closedness answer both forms route through.
//
// Three shapes close a match. A default arm with no guard accepts everything
// that reached it. An optional matched on both `none` and `some` with no guard
// on either leaves nothing over. And an enum whose every case is named by an
// unguarded pattern covers its scrutinee exactly. A guard can fail at run time
// however well its pattern matched, so an arm carrying one never closes a
// match and is skipped by all three.
func matchArmsAreClosedV1(
	arms []matchArmV1,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	return matchArmsHaveDefaultV1(arms) ||
		matchArmsCoverOptionalV1(arms) ||
		matchArmsCoverOneEnumV1(arms, types, module, imports)
}

// matchArmsHaveDefaultV1 reports whether an unguarded default arm is present.
func matchArmsHaveDefaultV1(arms []matchArmV1) bool {
	for _, arm := range arms {
		if arm.Default && arm.Guard == nil {
			return true
		}
	}
	return false
}

// matchArmsCoverOptionalV1 reports whether the unguarded arms name both halves
// of an optional. A default arm covers the rest on its own.
func matchArmsCoverOptionalV1(arms []matchArmV1) bool {
	seenNone := false
	seenSome := false
	for _, arm := range arms {
		if arm.Guard != nil {
			continue
		}
		if arm.Default {
			return true
		}
		if _, ok := arm.Pattern.(*frontend.NoneLitExpr); ok {
			seenNone = true
		}
		if _, ok := arm.Pattern.(*frontend.SomePatternExpr); ok {
			seenSome = true
		}
	}
	return seenNone && seenSome
}

// matchArmsCoverOneEnumV1 reports whether the unguarded arms of a match name
// every case of one enum type.
//
// It deliberately does not reuse matchHasCompleteEnumPatterns. That one needs
// the scrutinee's type, which is unavailable here, and it writes the resolved
// enum type and ordinal back into the pattern nodes as a side effect. A
// quarantine decision must be able to run early and repeatedly without moving
// the program, so everything below is read-only.
//
// The enum answer is read off the patterns alone, never off the scrutinee.
// That is not a shortcut -- the earliest place the quarantine is decided runs
// in the signature pass, before any local has a type at all -- and it is sound
// because the checker refuses an enum pattern whose type is not exactly the
// scrutinee's type (matchPatternCompatible returns false the moment an enum
// appears on one side alone). So a match whose unguarded patterns name every
// case of one enum either has a scrutinee of that enum, or is rejected before
// anything here can matter.
func matchArmsCoverOneEnumV1(
	arms []matchArmV1,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	enumType := ""
	seen := map[string]bool{}
	for _, arm := range arms {
		if arm.Guard != nil {
			continue
		}
		if arm.Default {
			return true
		}
		caseType, caseName, ok := matchCasePatternEnumCaseV1(
			arm.Pattern,
			types,
			module,
			imports,
		)
		if !ok {
			return false
		}
		if enumType == "" {
			enumType = caseType
		} else if enumType != caseType {
			return false
		}
		seen[caseName] = true
	}
	info, ok := types[enumType]
	if !ok || info.Kind != TypeEnum || len(info.EnumCases) == 0 {
		return false
	}
	return len(seen) == len(info.EnumCases)
}

// matchCasePatternEnumCaseV1 names the enum type and case one pattern selects.
//
// A bare `Enum.case` pattern selects a case only when that case carries no
// payload; a payload case written without its bindings is a diagnostic the body
// pass raises, not a cover. An `Enum.case(a, b)` pattern must bind exactly as
// many names as the case carries payload values, for the same reason. Binding
// names are irrefutable, so a pattern that passes either rule covers the whole
// case rather than a part of it.
func matchCasePatternEnumCaseV1(
	pattern frontend.Expr,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (string, string, bool) {
	switch value := pattern.(type) {
	case *frontend.FieldAccessExpr:
		enumType, caseName, ok := bareEnumPatternTypeAndCase(
			value,
			module,
			imports,
		)
		if !ok {
			return "", "", false
		}
		info, ok := types[enumType]
		if !ok || info.Kind != TypeEnum {
			return "", "", false
		}
		caseInfo, ok := info.CaseMap[caseName]
		if !ok || len(caseInfo.PayloadTypes) != 0 {
			return "", "", false
		}
		return enumType, caseName, true
	case *frontend.EnumCasePatternExpr:
		enumType, info, ok := enumPatternTypeReadOnlyV1(
			value,
			types,
			module,
			imports,
		)
		if !ok {
			return "", "", false
		}
		caseInfo, ok := info.CaseMap[value.CaseName]
		if !ok || len(caseInfo.PayloadTypes) != len(value.Bindings) {
			return "", "", false
		}
		return enumType, value.CaseName, true
	default:
		return "", "", false
	}
}

// enumPatternTypeReadOnlyV1 resolves the enum an `Enum.case(...)` pattern names
// without touching the pattern node.
//
// It mirrors resolveEnumCasePattern's two-step lookup, including the fallback
// to a unique enum with that short name, so the two cannot disagree about which
// type a pattern refers to. What it drops is the write-back of the resolved
// type, ordinal and payload slots, which belongs to the body pass alone.
func enumPatternTypeReadOnlyV1(
	pattern *frontend.EnumCasePatternExpr,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (string, *TypeInfo, bool) {
	ref := frontend.TypeRef{
		At:   pattern.At,
		Kind: frontend.TypeRefNamed,
		Name: pattern.TypeName,
	}
	enumType, err := resolveTypeName(&ref, module, imports)
	if err == nil {
		if info, ok := types[enumType]; ok && info.Kind == TypeEnum {
			return enumType, info, true
		}
	}
	altType, altInfo, found := findUniqueEnumByShortName(
		pattern.TypeName,
		module,
		types,
	)
	if !found {
		return "", nil, false
	}
	return altType, altInfo, true
}

// releaseQuarantineExprControlFlowRejoinsV1 reports whether all the control
// flow an expression carries is guaranteed to come back: a closed match
// expression, or an exhaustive catch, whose own parts carry none.
//
// The quarantine gate counts both as control flow, and both are: evaluating
// one takes a branch. What changed is that the branch is now drawn in the CFG
// instead of standing behind an opaque boundary, so a proof that reads blocks
// can see through it. This predicate is how a carve-out asks whether the
// control flow it was about to refuse is exactly one of those two shapes.
//
// "Rejoins" is the whole claim, and it is claimed for different reasons in the
// two cases. A match expression's arms are values, so no arm can return, throw,
// break or continue; control leaves the match only through its join. A catch's
// arms are values for the same reason, and its call -- the one thing in either
// construct that could unwind -- cannot escape it: `e.ErrorType` is the
// callee's declared `throws` type and the arms are exhaustive over exactly
// that, so the throw is handled and control reaches the join either way.
//
// The question is asked of the whole expression and then of its parts, by the
// same rule at every depth. That uniformity is the point: a closed match
// written as an arm value, as a scrutinee, as a guard, as a call argument or
// as an operand of `&&` rejoins wherever it is written, so the construct it is
// written in rejoins too, and the CFG the builder draws is exactly that
// nesting -- an inner join inside one arm, and that arm ending at the outer
// join. An earlier version stopped the recursion at the first arm and called
// everything below it unmeasured; the shapes were then measured, and this is
// what they turned out to be.
//
// Recursing is not the same as waving through. Each level is put to the full
// question, so an open match nested inside a closed one is still refused, and
// a closure anywhere inside still is. What this predicate never decides is
// whether something may unwind past a release between a birth and a drop --
// that is inertness, which is a separate walk and still refuses a bare call.
func releaseQuarantineExprControlFlowRejoinsV1(
	expr frontend.Expr,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	rejoins := func(inner frontend.Expr) bool {
		return releaseQuarantineExprControlFlowRejoinsV1(
			inner, types, module, imports,
		)
	}
	switch value := expr.(type) {
	case *frontend.MatchExpr:
		if !MatchExpressionIsClosedV1(value, types, module, imports) {
			return false
		}
		// The scrutinee, the guards and the arm values are asked this same
		// question and not the gate's. That is what lets one of these
		// constructs appear inside another: a closed match written as an arm
		// value rejoins where it is written, so the arm it is written in
		// rejoins too, and the CFG the builder draws is exactly that nesting.
		if !rejoins(value.Value) {
			return false
		}
		for index := range value.Cases {
			matchCase := &value.Cases[index]
			if !rejoins(matchCase.Guard) || !rejoins(matchCase.Value) {
				return false
			}
		}
		return true
	case *frontend.CatchExpr:
		if !CatchExpressionIsClosedV1(value, types, module, imports) {
			return false
		}
		// The call is not asked whether it is a call -- being one is the point
		// of a catch. It is asked about its arguments, which are ordinary
		// expressions evaluated before the callee runs and are therefore not
		// covered by the catch at all.
		if !rejoins(value.Call) {
			return false
		}
		for index := range value.Cases {
			catchCase := &value.Cases[index]
			if !rejoins(catchCase.Guard) || !rejoins(catchCase.Value) {
				return false
			}
		}
		return true
	case *frontend.CallExpr:
		// A call is not control flow this predicate can refuse: a callee that
		// throws is legal only under `try` or `catch`, and either one is
		// answered where it is written. What is left is the arguments, which
		// are ordinary expressions evaluated in this frame before the callee
		// runs, so each is asked the same question.
		//
		// Inertness is the separate question, and it still says no to a call:
		// a call may not sit between a birth and a release unless a catch
		// covers it. This predicate decides whether a statement *ends a run*,
		// not what may happen inside one.
		for _, arg := range value.Args {
			if !rejoins(arg) {
				return false
			}
		}
		return true
	case *frontend.BinaryExpr:
		// `&&` and `||` are the only operators that branch, and the branch
		// they make always comes back: the right operand is skipped, never
		// jumped past the expression. Every other operator evaluates both
		// sides, so it carries whatever its operands carry and is answered by
		// the default below.
		//
		// Each operand is put to this same question rather than to
		// releaseQuarantineExprContainsControlFlow, so `p && (q || r)` and a
		// closed match written as an operand are admitted for the reason they
		// deserve, and a call or a closure in either operand is still refused.
		if value.Op != frontend.TokenAmpAmp && value.Op != frontend.TokenPipePipe {
			return !releaseQuarantineExprContainsControlFlow(value)
		}
		return rejoins(value.Left) && rejoins(value.Right)
	default:
		return !releaseQuarantineExprContainsControlFlow(expr)
	}
}

// releaseQuarantineStmtControlFlowRejoinsV1 is the statement form, and a
// deliberate mirror of releaseQuarantineStmtIsStraightLineV1: the same
// statement kinds, the same fields, with the relaxed expression test in place
// of the strict one. A statement kind that walker refuses is refused here too,
// so this predicate widens exactly one thing and nothing else.
func releaseQuarantineStmtControlFlowRejoinsV1(
	stmt frontend.Stmt,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	rejoins := func(expr frontend.Expr) bool {
		return releaseQuarantineExprControlFlowRejoinsV1(
			expr,
			types,
			module,
			imports,
		)
	}
	switch value := stmt.(type) {
	case *frontend.LetStmt:
		return rejoins(value.Value)
	case *frontend.AssignStmt:
		return rejoins(value.Target) &&
			rejoins(value.Value) &&
			rejoins(value.CompoundValue)
	case *frontend.ExprStmt:
		return rejoins(value.Expr)
	case *frontend.PrintStmt:
		return rejoins(value.Value)
	case *frontend.DropStmt:
		return rejoins(value.Value)
	case *frontend.ReturnStmt:
		return rejoins(value.Value)
	default:
		return false
	}
}
