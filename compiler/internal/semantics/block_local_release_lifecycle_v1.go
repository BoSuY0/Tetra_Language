package semantics

import (
	"tetra_language/compiler/internal/frontend"
)

// functionHasCanonicalBlockLocalReleaseLifecycleV1 identifies the release shape
// the canonical lowering proves over arbitrary `if`/`while` nesting: every
// owned allocation is born and released inside one straight-line run of
// statements, with no control flow at all between the birth and the release.
//
// The run is the unit that matters because it is what a PLIR basic block is
// made of. A block runs to its end once it is entered, so a birth and a release
// that share one run happen as a pair on every path, however the surrounding
// control flow reaches that run and however often. No merge-point lattice is
// needed, because no owner is ever live on a control-flow edge.
//
// This is strictly wider than the single-loop shape
// functionHasCanonicalLoopLocalAllocationDropLifecycleV1 admits, and it is not
// a replacement for it: that predicate proves an owner across a backedge in one
// specific CFG, and the quarantine lifts when either one accepts.
//
// It is also deliberately narrower than "every path releases once". An owner
// that is born in one run and released in another -- the two arms of an `if`,
// an early `return`, a release after the loop that allocated -- is still
// quarantined, because proving those needs the per-binding merge lattice and
// the multi-site release plan keys this predicate does not assume.
func functionHasCanonicalBlockLocalReleaseLifecycleV1(
	fn *frontend.FuncDecl,
	sig FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	if fn == nil || sig.Async ||
		releaseLifecycleCrossesFunctionSignatureV1(sig, types) {
		return false
	}
	scan := &blockLocalReleaseScanV1{
		types:    types,
		module:   module,
		imports:  imports,
		declared: map[string]bool{},
	}
	if !scan.run(fn.Body) {
		return false
	}
	// A function with nothing to release must keep the quarantine decision it
	// would otherwise have reached: this predicate may only speak for owners it
	// actually proved.
	return scan.owners != 0
}

// blockLocalReleaseScanV1 carries the function-wide state of the scan. Only the
// owner count and the declared-name set are function-wide; every ownership
// question is answered inside one run of statements.
type blockLocalReleaseScanV1 struct {
	types    map[string]*TypeInfo
	module   string
	imports  map[string]string
	declared map[string]bool
	owners   int
}

// run reports whether one straight-line-and-control-flow statement list obeys
// the block-local rule, descending into every nested body it admits.
//
// A statement that transfers control -- `if`, `while`, `return`, `break`,
// `continue` -- is a barrier: it ends the current run. An owner whose birth and
// release are separated by a barrier is rejected here, which is exactly the
// case the PLIR proof would find split across two basic blocks.
func (s *blockLocalReleaseScanV1) run(stmts []frontend.Stmt) bool {
	births := map[string]int{}
	deaths := map[string]int{}
	barriers := make([]bool, len(stmts))
	for index, stmt := range stmts {
		switch value := stmt.(type) {
		case *frontend.IfStmt:
			barriers[index] = true
			// The condition is asked whether its control flow comes back, not
			// whether it has none. `if p && q:` evaluates q under a branch of
			// its own, and that branch joins before the `if` tests anything --
			// so the condition ends in one block, which is the only thing this
			// scan needs of it. A closure in either operand still answers no.
			//
			// The `while` condition below is asked the same question for the
			// same reason. A short circuit there splits the header and leaves
			// the loop's own guard in the short-circuit join, which is a
			// different block from the header -- and that turns out not to
			// matter to either loop proof, because both read the *body* as a
			// statement list and neither requires the test to be the header's
			// own operation.
			if !releaseQuarantineExprControlFlowRejoinsV1(
				value.Cond, s.types, s.module, s.imports,
			) || !s.run(value.Then) || !s.run(value.Else) {
				return false
			}
			continue
		case *frontend.IfLetStmt:
			barriers[index] = true
			if releaseQuarantineExprContainsControlFlow(value.Value) ||
				!ifLetPayloadIsInertV1(value) ||
				!s.run(value.Then) || !s.run(value.Else) {
				return false
			}
			continue
		case *frontend.MatchStmt:
			barriers[index] = true
			if !matchArmsAreProvableV1(value) {
				return false
			}
			for caseIndex := range value.Cases {
				if !s.run(value.Cases[caseIndex].Body) {
					return false
				}
			}
			continue
		case *frontend.WhileStmt:
			barriers[index] = true
			if !releaseQuarantineExprControlFlowRejoinsV1(
				value.Cond, s.types, s.module, s.imports,
			) || !s.run(value.Body) {
				return false
			}
			continue
		case *frontend.ForRangeStmt:
			// A range loop is a barrier for the same reason a while loop is:
			// its body runs an unknown number of times, so an owner born
			// before it and released after it is not one run of statements.
			// The body itself is such a run, and an owner born and released
			// inside it is what this predicate is here to admit.
			//
			// The bounds and the iterable are evaluated once, before the body,
			// and they are asked whether their control flow comes back rather
			// than whether they have none. A branch there splits the preheader
			// -- walkForRangeStmt reads `b.current` after walking them, so the
			// edge into the header is drawn from wherever that walk ended --
			// and a split preheader is still one run of statements arriving at
			// the loop. A closure in any of the three still answers no.
			barriers[index] = true
			if !releaseQuarantineExprControlFlowRejoinsV1(
				value.Start, s.types, s.module, s.imports,
			) || !releaseQuarantineExprControlFlowRejoinsV1(
				value.End, s.types, s.module, s.imports,
			) || !releaseQuarantineExprControlFlowRejoinsV1(
				value.Iterable, s.types, s.module, s.imports,
			) || !s.run(value.Body) {
				return false
			}
			continue
		case *frontend.ReturnStmt:
			barriers[index] = true
			if releaseQuarantineExprContainsControlFlow(value.Value) {
				return false
			}
			continue
		case *frontend.BreakStmt:
			barriers[index] = true
			continue
		case *frontend.ContinueStmt:
			barriers[index] = true
			continue
		}
		if !releaseQuarantineStmtIsStraightLineV1(stmt) {
			if !s.rejoiningControlFlowBarrierV1(stmt) {
				return false
			}
			// A closed match expression, or an exhaustive catch, splits the
			// block where it is evaluated, so this statement ends the current
			// run exactly as an `if` does. That is the whole of its effect
			// here: the arms of either are expressions, so no owner is born or
			// released inside one.
			barriers[index] = true
			continue
		}
		switch value := stmt.(type) {
		case *frontend.LetStmt:
			owns, ok := s.classifyLocal(value.Type)
			if !ok {
				return false
			}
			if !owns {
				continue
			}
			// The owner must be born by an allocation here. Any other
			// initialiser -- a call to a user function that returns an owned
			// slice, a copy handed over by another local -- means the storage
			// was created somewhere else and this run only received it. The
			// PLIR proof then finds a birth that is not an alloc_intent and
			// refuses, which surfaces as an internal consistency error rather
			// than as a diagnostic.
			if !blockLocalBirthIsAllocationV1(value.Value) {
				return false
			}
			// One name per function, not per run. Two sibling runs declaring
			// the same owner name would share one PLIR value identity, and the
			// proof there reasons about exactly one birth per owner.
			if s.declared[value.Name] {
				return false
			}
			s.declared[value.Name] = true
			births[value.Name] = index
			s.owners++
		case *frontend.DropStmt:
			name, isIdent := value.Value.(*frontend.IdentExpr)
			if !isIdent {
				return false
			}
			// Only a whole local counts. A field or element owner path closes
			// part of an aggregate, which the aggregate proof covers instead.
			if value.OwnerPath != "" && value.OwnerPath != name.Name {
				return false
			}
			if _, exists := deaths[name.Name]; exists {
				return false
			}
			deaths[name.Name] = index
		}
	}
	return s.runPairsEveryOwnerV1(stmts, births, deaths, barriers)
}

// rejoiningControlFlowBarrierV1 reports whether a statement the straight-line
// walker refused may still be admitted, as a barrier, because all the control
// flow it carries comes back: a closed match expression, or an exhaustive
// catch.
//
// A declaration is the one case that stays out. An owner born on the arms is
// born on two paths and bound once, which is a birth this proof has no place
// to put: the PLIR side would find an allocation intent per arm for a single
// binding. Refusing it keeps that program on the quarantine path it is on
// today.
func (s *blockLocalReleaseScanV1) rejoiningControlFlowBarrierV1(
	stmt frontend.Stmt,
) bool {
	if !releaseQuarantineStmtControlFlowRejoinsV1(
		stmt,
		s.types,
		s.module,
		s.imports,
	) {
		return false
	}
	let, isLet := stmt.(*frontend.LetStmt)
	if !isLet {
		return true
	}
	owns, ok := s.classifyLocal(let.Type)
	return ok && !owns
}

// blockLocalBirthIsAllocationV1 reports whether an owner's initialiser is a
// call to an owned-allocation builtin. Those calls are exactly the ones the
// PLIR builder turns into an alloc_intent operation, and an alloc_intent
// output is the only producer the block proof accepts as a birth.
func blockLocalBirthIsAllocationV1(expr frontend.Expr) bool {
	call, isCall := expr.(*frontend.CallExpr)
	return isCall && ownedAllocationSliceBuiltin(call.Name)
}

// ifLetPayloadIsInertV1 reports whether an if-let's bound payload stays outside
// the release lifecycle these proofs reason about.
//
// The payload is produced by the pattern and not by a let, so nothing gives it
// an allocation intent, and the PLIR builder gives it no release binding. A
// `drop` written against it would then be a release the plan never heard of,
// which the canonical lowering refuses outright instead of quarantining -- a
// hard error where a quarantine was wanted. Refusing the whole if-let keeps
// that program on the quarantine path it is on today.
//
// The same answer covers a payload that reuses the name of an owner the scan is
// proving: it shadows that owner inside the arms, and a release written there
// would otherwise be read as the owner's own.
func ifLetPayloadIsInertV1(stmt *frontend.IfLetStmt) bool {
	if stmt == nil {
		return false
	}
	if stmt.Name == "" {
		return true
	}
	return !stmtsDropNameV1(stmt.Then, stmt.Name) &&
		!stmtsDropNameV1(stmt.Else, stmt.Name)
}

// matchArmsAreProvableV1 reports whether a match's tests and payload bindings
// stay outside the release lifecycle these proofs reason about.
//
// The scrutinee runs before any arm and a guard runs before its own arm, so
// neither may hide control flow that would materialise a lifecycle where the
// proof sees none. A payload bound by a pattern is the same case as an if-let's:
// nothing produces it as an allocation intent, so a `drop` written against it is
// a release the plan never heard of.
//
// A pattern shape this walker does not recognise is refused rather than assumed
// to bind nothing, so a pattern kind added later keeps the quarantine until it
// is classified here by hand.
func matchArmsAreProvableV1(stmt *frontend.MatchStmt) bool {
	if stmt == nil || releaseQuarantineExprContainsControlFlow(stmt.Value) {
		return false
	}
	for index := range stmt.Cases {
		matchCase := &stmt.Cases[index]
		if releaseQuarantineExprContainsControlFlow(matchCase.Guard) {
			return false
		}
		names, ok := matchCasePayloadNamesV1(matchCase)
		if !ok {
			return false
		}
		for _, name := range names {
			if stmtsDropNameV1(matchCase.Body, name) {
				return false
			}
		}
	}
	return true
}

// matchCasePayloadNamesV1 returns the names one case's pattern binds, and
// whether the pattern was recognised at all.
func matchCasePayloadNamesV1(matchCase *frontend.MatchCase) ([]string, bool) {
	switch pattern := matchCase.Pattern.(type) {
	case nil:
		// A default arm binds nothing.
		return nil, true
	case *frontend.EnumCasePatternExpr:
		return pattern.Bindings, true
	case *frontend.SomePatternExpr:
		return []string{pattern.Name}, true
	case *frontend.NoneLitExpr, *frontend.IdentExpr, *frontend.NumberExpr,
		*frontend.StringLitExpr, *frontend.BoolLitExpr,
		*frontend.FieldAccessExpr:
		return nil, true
	default:
		return nil, false
	}
}

// stmtsDropNameV1 reports whether a statement list can release the named local.
func stmtsDropNameV1(stmts []frontend.Stmt, name string) bool {
	for _, stmt := range stmts {
		if stmtDropsNameV1(stmt, name) {
			return true
		}
	}
	return false
}

// stmtDropsNameV1 answers the same question for one statement, and answers true
// for any shape it does not recognise. A statement kind added later therefore
// keeps the conservative answer until it is classified here by hand.
func stmtDropsNameV1(stmt frontend.Stmt, name string) bool {
	switch value := stmt.(type) {
	case *frontend.DropStmt:
		if value.OwnerPath == name {
			return true
		}
		ident, isIdent := value.Value.(*frontend.IdentExpr)
		return isIdent && ident.Name == name
	case *frontend.LetStmt, *frontend.AssignStmt, *frontend.ExprStmt,
		*frontend.PrintStmt, *frontend.ReturnStmt, *frontend.ThrowStmt,
		*frontend.BreakStmt, *frontend.ContinueStmt:
		return false
	case *frontend.IfStmt:
		return stmtsDropNameV1(value.Then, name) ||
			stmtsDropNameV1(value.Else, name)
	case *frontend.IfLetStmt:
		return stmtsDropNameV1(value.Then, name) ||
			stmtsDropNameV1(value.Else, name)
	case *frontend.WhileStmt:
		return stmtsDropNameV1(value.Body, name)
	case *frontend.ForRangeStmt:
		return stmtsDropNameV1(value.Body, name)
	case *frontend.MatchStmt:
		for index := range value.Cases {
			if stmtsDropNameV1(value.Cases[index].Body, name) {
				return true
			}
		}
		return false
	default:
		return true
	}
}

// runPairsEveryOwnerV1 checks the birth/release pairing of one run: every
// release closes a birth from the same run, every birth is closed later in that
// run, no barrier separates the two, the owner is mentioned only through an
// element or field path in between, and it is not mentioned at all afterwards.
func (s *blockLocalReleaseScanV1) runPairsEveryOwnerV1(
	stmts []frontend.Stmt,
	births map[string]int,
	deaths map[string]int,
	barriers []bool,
) bool {
	// A release with no birth in this run closes an owner declared elsewhere,
	// so the pair straddles a control-flow edge this proof cannot speak for.
	for name := range deaths {
		if _, exists := births[name]; !exists {
			return false
		}
	}
	for name, birth := range births {
		death, exists := deaths[name]
		if !exists || death <= birth {
			return false
		}
		for index := birth + 1; index < death; index++ {
			if barriers[index] ||
				!blockLocalStmtIsInertV1(stmts[index], births) ||
				loopLocalStmtMentionsNameOutsideElementPathV1(stmts[index], name) {
				return false
			}
		}
		for index := death + 1; index < len(stmts); index++ {
			if blockLocalStmtMentionsNameV1(stmts[index], name) {
				return false
			}
		}
	}
	return true
}

// blockLocalStmtIsInertV1 reports whether a statement between a birth and its
// release can be executed without handing control anywhere but the next
// statement. It is the semantic mirror of the PLIR inert-opcode allow-list: a
// callee that throws would unwind past the release, so a call in that window
// takes the function out of this shape.
//
// The one call-shaped exception is a sibling owner's own birth. An allocation
// builtin becomes an allocation intent rather than a call, which the PLIR proof
// admits, and interleaved owner lifecycles inside one run are the ordinary way
// to hold two buffers at once.
//
// Both walkers reject what they do not recognise, so a statement or expression
// shape added later keeps the quarantine until it is classified here by hand.
func blockLocalStmtIsInertV1(stmt frontend.Stmt, births map[string]int) bool {
	switch value := stmt.(type) {
	case *frontend.LetStmt:
		if _, isOwner := births[value.Name]; isOwner {
			return true
		}
		return blockLocalExprIsInertV1(value.Value)
	case *frontend.AssignStmt:
		return blockLocalExprIsInertV1(value.Target) &&
			blockLocalExprIsInertV1(value.Value) &&
			blockLocalExprIsInertV1(value.CompoundValue)
	case *frontend.PrintStmt:
		return blockLocalExprIsInertV1(value.Value)
	case *frontend.DropStmt:
		return blockLocalExprIsInertV1(value.Value)
	default:
		return false
	}
}

func blockLocalExprIsInertV1(expr frontend.Expr) bool {
	switch value := expr.(type) {
	case nil:
		return true
	case *frontend.CatchExpr:
		// The one construct that may contain a call instead of being refused
		// for holding one. `e.ErrorType` is the callee's declared `throws`
		// type and the arms are exhaustive over exactly that type, so the
		// callee's throw is handled here and control reaches the statement
		// below on both paths.
		//
		// Everything around the call is judged normally, because the catch
		// does not cover it. The arguments are evaluated before the callee
		// runs, and an arm value is evaluated after it, in this frame -- a
		// `try`, or a second throwing call, written in either place would
		// still unwind past the release. Both reach the default arm below.
		//
		// Exhaustiveness is not re-tested here because it cannot fail: the
		// checker refuses a catch that is not exhaustive. The scan reaches
		// this statement through rejoiningControlFlowBarrierV1, which does
		// test it, and the PLIR builder draws a fall-through edge to the join
		// when it disagrees -- so a catch this walker were wrong about would
		// still be refused on the other side.
		call, isCall := value.Call.(*frontend.CallExpr)
		if !isCall {
			return false
		}
		for _, arg := range call.Args {
			if !blockLocalExprIsInertV1(arg) {
				return false
			}
		}
		for index := range value.Cases {
			catchCase := &value.Cases[index]
			if !blockLocalExprIsInertV1(catchCase.Guard) ||
				!blockLocalExprIsInertV1(catchCase.Value) {
				return false
			}
		}
		return true
	case *frontend.MatchExpr:
		// A match expression transfers control, but it always comes back: its
		// arms are expressions, so none of them can return, throw, break or
		// continue on its own. What can still unwind past a release is a call
		// written inside one, which is why every part is put to the same
		// question rather than the construct being waved through.
		if !blockLocalExprIsInertV1(value.Value) {
			return false
		}
		for index := range value.Cases {
			matchCase := &value.Cases[index]
			if !blockLocalExprIsInertV1(matchCase.Guard) ||
				!blockLocalExprIsInertV1(matchCase.Value) {
				return false
			}
		}
		return true
	case *frontend.IdentExpr, *frontend.NumberExpr, *frontend.StringLitExpr,
		*frontend.BoolLitExpr, *frontend.NoneLitExpr:
		return true
	case *frontend.BinaryExpr:
		return blockLocalExprIsInertV1(value.Left) &&
			blockLocalExprIsInertV1(value.Right)
	case *frontend.UnaryExpr:
		return blockLocalExprIsInertV1(value.X)
	case *frontend.IndexExpr:
		return blockLocalExprIsInertV1(value.Base) &&
			blockLocalExprIsInertV1(value.Index)
	case *frontend.FieldAccessExpr:
		return blockLocalExprIsInertV1(value.Base)
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if !blockLocalExprIsInertV1(field.Value) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// classifyLocal reports whether a declared local owns an allocation this proof
// models, and whether the declaration could be classified at all.
//
// Only an owned allocation slice qualifies. Any other release-bearing local --
// an island, a raw allocator, an aggregate carrying an owned slice -- is
// rejected rather than ignored: those reach different lowering paths, and
// admitting one here would lift the quarantine from a function the PLIR proof
// then refuses.
func (s *blockLocalReleaseScanV1) classifyLocal(
	ref frontend.TypeRef,
) (bool, bool) {
	name, err := resolveTypeName(&ref, s.module, s.imports)
	if err != nil || name == "" {
		return false, false
	}
	if ownedAllocationSliceType(name) {
		return true, true
	}
	if semanticTypeNeedsReleaseLifecycleV1(name, s.types) {
		return false, false
	}
	return false, true
}

// blockLocalStmtMentionsNameV1 reports whether a statement can read the named
// local, descending into the nested bodies of the control-flow statements this
// proof admits. Every other statement shape is handed to the straight-line
// walker, whose unhandled nodes count as a mention, so the answer stays
// fail-closed.
func blockLocalStmtMentionsNameV1(stmt frontend.Stmt, name string) bool {
	switch value := stmt.(type) {
	case *frontend.IfStmt:
		return loopLocalExprMentionsNameV1(value.Cond, name) ||
			blockLocalStmtsMentionNameV1(value.Then, name) ||
			blockLocalStmtsMentionNameV1(value.Else, name)
	case *frontend.IfLetStmt:
		// A payload that reuses the name shadows it inside the arms, so a read
		// there names a different value. Reporting it anyway only ever refuses
		// more, which is the safe direction for a mention question.
		return loopLocalExprMentionsNameV1(value.Value, name) ||
			blockLocalStmtsMentionNameV1(value.Then, name) ||
			blockLocalStmtsMentionNameV1(value.Else, name)
	case *frontend.MatchStmt:
		if loopLocalExprMentionsNameV1(value.Value, name) {
			return true
		}
		for index := range value.Cases {
			matchCase := &value.Cases[index]
			if loopLocalExprMentionsNameV1(matchCase.Guard, name) ||
				blockLocalStmtsMentionNameV1(matchCase.Body, name) {
				return true
			}
		}
		return false
	case *frontend.WhileStmt:
		return loopLocalExprMentionsNameV1(value.Cond, name) ||
			blockLocalStmtsMentionNameV1(value.Body, name)
	case *frontend.ForRangeStmt:
		// The loop variable shadows the name inside the body when the two
		// coincide, so a read there names a different value. Reporting it as a
		// mention anyway only ever refuses more, which is the safe direction.
		return loopLocalExprMentionsNameV1(value.Start, name) ||
			loopLocalExprMentionsNameV1(value.End, name) ||
			loopLocalExprMentionsNameV1(value.Iterable, name) ||
			blockLocalStmtsMentionNameV1(value.Body, name)
	case *frontend.BreakStmt, *frontend.ContinueStmt:
		return false
	default:
		return loopLocalStmtMentionsNameV1(stmt, name)
	}
}

func blockLocalStmtsMentionNameV1(stmts []frontend.Stmt, name string) bool {
	for _, stmt := range stmts {
		if blockLocalStmtMentionsNameV1(stmt, name) {
			return true
		}
	}
	return false
}

// CheckedFunctionHasCanonicalBlockLocalReleaseLifecycleV1 answers the same
// question for a checked function, so the PLIR builder can tell a proven
// block-local release lifecycle apart from an unproven control-flow one.
func CheckedFunctionHasCanonicalBlockLocalReleaseLifecycleV1(
	fn CheckedFunc,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
) bool {
	if fn.Decl == nil {
		return false
	}
	sig, ok := funcs[fn.Name]
	if !ok {
		return false
	}
	return functionHasCanonicalBlockLocalReleaseLifecycleV1(
		fn.Decl,
		sig,
		types,
		fn.Module,
		fn.Imports,
	)
}
