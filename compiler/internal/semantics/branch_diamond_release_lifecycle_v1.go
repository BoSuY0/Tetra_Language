package semantics

import (
	"tetra_language/compiler/internal/frontend"
)

// ownerLivenessV1 is the two-point lattice the branch scan carries for one
// owner: it either still holds the allocation or has already handed it back.
// There is no third "maybe" point on purpose -- a join where the arms disagree
// is refused rather than widened, because the lowering emits an unconditional
// release and has no run-time flag to consult.
type ownerLivenessV1 uint8

const (
	ownerLiveV1 ownerLivenessV1 = iota
	ownerClosedV1
)

// functionHasCanonicalBranchDiamondReleaseLifecycleV1 identifies the release
// shape one step past the block-local one: an owner born in a run of
// statements and released on every branch of the control flow that follows it,
// rather than in that same run.
//
// The block-local proof stops exactly where an owner becomes live on a
// control-flow edge, because a birth and a release in one basic block need no
// reasoning about paths at all. This predicate takes on that reasoning for the
// one shape where it is finite: `if c: drop a else: drop a`, a drop before an
// early `return` paired with a drop on the path that falls through, and any
// nesting of those. Each arm is walked from the state at the branch, and a
// join keeps a state only when every arm that reaches it agrees on it.
//
// What stays out: a release whose presence depends on a value rather than on
// the shape of the control flow. One arm dropping and the other not is refused
// here, and refusing it is the point -- that program compiled before this
// predicate existed only because the quarantine hid it, and it releases the
// same allocation twice at run time.
//
// Loops are barriers for an owner already born. A `while` between a birth and
// its release could run the release any number of times, so the owner may only
// be read through an element path inside one, never handed back there. An
// owner born inside a loop body is a different matter: its birth run is that
// body, and the whole shape is proved there like any other.
func functionHasCanonicalBranchDiamondReleaseLifecycleV1(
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
	scan := &branchDiamondReleaseScanV1{
		types:    types,
		module:   module,
		imports:  imports,
		declared: map[string]bool{},
	}
	if !scan.run(fn.Body) {
		return false
	}
	// A function this predicate proved nothing about must keep the quarantine
	// decision it would otherwise have reached.
	return scan.owners != 0
}

// branchDiamondReleaseScanV1 carries the function-wide state: the owner count
// and the declared-name set. Every ownership question is answered against the
// statements that follow one birth.
type branchDiamondReleaseScanV1 struct {
	types    map[string]*TypeInfo
	module   string
	imports  map[string]string
	declared map[string]bool
	owners   int
}

// run validates one statement list and proves every owner born in it.
//
// The structural half mirrors the block-local scan: control flow is admitted
// only in the shapes listed here, and every other statement must pass the
// straight-line walker, which refuses what it does not recognise. The
// ownership half is delegated to closeOwnerV1 over the statements after the
// birth, which is where this predicate and the block-local one part company.
func (s *branchDiamondReleaseScanV1) run(stmts []frontend.Stmt) bool {
	for index, stmt := range stmts {
		switch value := stmt.(type) {
		case *frontend.IfStmt:
			// Short-circuit control flow in the condition is admitted here for
			// the reason given in the block-local scan: it rejoins before the
			// branch is taken. The `while` condition below is admitted on the
			// same ground. A `for` range keeps the stricter question, because
			// its bounds and iterable are evaluated once in the preheader and
			// the proofs about what a range loop reads are written against
			// that single evaluation.
			if !releaseQuarantineExprControlFlowRejoinsV1(
				value.Cond, s.types, s.module, s.imports,
			) || !s.run(value.Then) || !s.run(value.Else) {
				return false
			}
			continue
		case *frontend.IfLetStmt:
			if releaseQuarantineExprContainsControlFlow(value.Value) ||
				!ifLetPayloadIsInertV1(value) ||
				!s.run(value.Then) || !s.run(value.Else) {
				return false
			}
			continue
		case *frontend.MatchStmt:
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
			if !releaseQuarantineExprControlFlowRejoinsV1(
				value.Cond, s.types, s.module, s.imports,
			) || !s.run(value.Body) {
				return false
			}
			continue
		case *frontend.ForRangeStmt:
			// The bounds and the iterable are evaluated once, before the body.
			// Each is asked whether its control flow comes back, which is the
			// same question this scan asks of a `while` condition and of every
			// other expression it reads: a branch that rejoins splits the
			// preheader and leaves one run of statements arriving at the loop.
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
			if releaseQuarantineExprContainsControlFlow(value.Value) {
				return false
			}
			continue
		case *frontend.BreakStmt, *frontend.ContinueStmt:
			continue
		}
		if !releaseQuarantineStmtIsStraightLineV1(stmt) {
			// The same relaxation the block-local scan makes: a statement
			// whose control flow all comes back -- a closed match expression,
			// an exhaustive catch -- is a branch this scan can read rather
			// than one it must refuse. It declares no owner, because
			// rejoiningControlFlowBarrierV1 refuses a declaration, so there is
			// nothing here for the ownership half to prove, and closeOwnerV1
			// judges the statement again for every owner already live.
			if !s.rejoiningControlFlowBarrierV1(stmt) {
				return false
			}
			continue
		}
		let, isLet := stmt.(*frontend.LetStmt)
		if !isLet {
			// A release of an owner born in an enclosing run is reached from
			// that run's own proof, so there is nothing to do for it here.
			continue
		}
		owns, ok := s.classifyLocal(let.Type)
		if !ok {
			return false
		}
		if !owns {
			continue
		}
		// The owner must be born by an allocation. Any other initialiser means
		// the storage was created elsewhere and this run only received it,
		// which the PLIR proof sees as a birth that is not an alloc_intent.
		if !blockLocalBirthIsAllocationV1(let.Value) {
			return false
		}
		// One name per function, not per run: two sibling runs declaring the
		// same owner name share one PLIR value identity, and the proof there
		// reasons about exactly one birth per owner.
		if s.declared[let.Name] {
			return false
		}
		s.declared[let.Name] = true
		s.owners++
		state, terminated, ok := s.closeOwnerV1(
			stmts[index+1:],
			let.Name,
			ownerLiveV1,
		)
		if !ok {
			return false
		}
		// Falling off the end of the run with the owner still held is a leak
		// on that path. Having left the run through a terminator is not: the
		// terminator itself refused to pass a live owner.
		if !terminated && state != ownerClosedV1 {
			return false
		}
	}
	return true
}

// rejoiningControlFlowBarrierV1 is the branch-diamond copy of the block-local
// rule, and answers for the same reason: an owner born on the arms of a match
// or a catch is born on two paths and bound once, which neither proof has a
// place to put.
func (s *branchDiamondReleaseScanV1) rejoiningControlFlowBarrierV1(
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

// closeOwnerV1 walks the statements after a birth and reports the owner's
// state at the end of that walk, whether the walk left the run through a
// terminator, and whether the shape is provable at all.
//
// The three answers are separate because a join needs all three: an arm that
// returned says nothing about the state at the join and is left out of the
// merge, while an arm that fell through must agree with its siblings.
func (s *branchDiamondReleaseScanV1) closeOwnerV1(
	stmts []frontend.Stmt,
	name string,
	state ownerLivenessV1,
) (ownerLivenessV1, bool, bool) {
	for _, stmt := range stmts {
		switch value := stmt.(type) {
		case *frontend.DropStmt:
			ident, isIdent := value.Value.(*frontend.IdentExpr)
			if !isIdent || ident.Name != name {
				// Another owner's release is inert for this one, and a release
				// through anything but a plain name closes part of an
				// aggregate, which the aggregate proof owns.
				if !branchDiamondStmtIsInertV1(stmt) {
					return state, false, false
				}
				continue
			}
			// Only a whole local counts, and only once per path.
			if value.OwnerPath != "" && value.OwnerPath != name {
				return state, false, false
			}
			if state == ownerClosedV1 {
				return state, false, false
			}
			state = ownerClosedV1
		case *frontend.ReturnStmt:
			if state != ownerClosedV1 ||
				releaseQuarantineExprContainsControlFlow(value.Value) ||
				branchDiamondExprMentionsNameV1(value.Value, name) {
				return state, false, false
			}
			return state, true, true
		case *frontend.BreakStmt, *frontend.ContinueStmt:
			// Leaving the loop early is a path like any other: it may not
			// carry the owner out, because nothing after the loop is part of
			// this shape.
			if state != ownerClosedV1 {
				return state, false, false
			}
			return state, true, true
		case *frontend.IfStmt:
			next, terminated, ok := s.closeOwnerAcrossArmsV1(
				value.Cond,
				value.Then,
				value.Else,
				name,
				state,
			)
			if !ok {
				return state, false, false
			}
			if terminated {
				return next, true, true
			}
			state = next
		case *frontend.IfLetStmt:
			// An if-let is a two-arm branch on whether the pattern matched, so
			// the owner merges across it exactly as it does across an `if`.
			// The payload guard is repeated here so that this walk answers for
			// the shape on its own rather than relying on the structural scan
			// having reached the same statement first.
			if !ifLetPayloadIsInertV1(value) {
				return state, false, false
			}
			next, terminated, ok := s.closeOwnerAcrossArmsV1(
				value.Value,
				value.Then,
				value.Else,
				name,
				state,
			)
			if !ok {
				return state, false, false
			}
			if terminated {
				return next, true, true
			}
			state = next
		case *frontend.MatchStmt:
			next, terminated, ok := s.closeOwnerAcrossMatchV1(value, name, state)
			if !ok {
				return state, false, false
			}
			if terminated {
				return next, true, true
			}
			state = next
		case *frontend.WhileStmt:
			// A loop runs its body an unknown number of times, so a release
			// inside one is not a release on a path -- it is a release per
			// iteration. The owner may only be read here, and only through an
			// element path while it is still held.
			if !releaseQuarantineExprControlFlowRejoinsV1(
				value.Cond, s.types, s.module, s.imports,
			) || loopLocalExprMentionsNameV1(value.Cond, name) {
				return state, false, false
			}
			if !s.loopBodyLeavesOwnerV1(value.Body, name, state) {
				return state, false, false
			}
		case *frontend.ForRangeStmt:
			// Same reasoning as the while loop above, over the three
			// expressions this construct evaluates before its body: each may
			// branch as long as it comes back.
			//
			// One of the three may name the owner, and only in one way: the
			// iterable, written as the owner's bare name. `for v in a:` is the
			// ordinary reason to allocate a buffer at all, and it is a read,
			// not a transfer. Three facts make it one. classifyLocal admits
			// only []u8, []u16, []i32 and []bool, so the loop variable is a
			// scalar copy of an element and cannot carry the buffer anywhere.
			// The builder takes a *view* of the iterable -- ensureViewValue,
			// with the len-stable fact whose reason is that the header is
			// copied into a hidden slice -- so the loop borrows for its
			// duration and the release below is still the only one. And the
			// body is walked by loopBodyLeavesOwnerV1 below, which refuses a
			// release or a hand-off inside it.
			//
			// Anything else keeps the old refusal. A bound naming the owner is
			// read once per loop rather than once per path, and an iterable
			// that is a call *taking* the owner hands it to a callee that may
			// hold it past the release.
			iterableIsOwnerV1 := loopLocalExprIsBareNameV1(value.Iterable, name)
			if iterableIsOwnerV1 && state == ownerClosedV1 {
				// Past the release the owner may not be read at all, and
				// iterating it is the plainest read there is.
				return state, false, false
			}
			if !releaseQuarantineExprControlFlowRejoinsV1(
				value.Start, s.types, s.module, s.imports,
			) || !releaseQuarantineExprControlFlowRejoinsV1(
				value.End, s.types, s.module, s.imports,
			) || !releaseQuarantineExprControlFlowRejoinsV1(
				value.Iterable, s.types, s.module, s.imports,
			) || loopLocalExprMentionsNameV1(value.Start, name) ||
				loopLocalExprMentionsNameV1(value.End, name) ||
				(!iterableIsOwnerV1 &&
					loopLocalExprMentionsNameV1(value.Iterable, name)) {
				return state, false, false
			}
			if !s.loopBodyLeavesOwnerV1(value.Body, name, state) {
				return state, false, false
			}
		default:
			if state == ownerClosedV1 {
				// Past the release there is no release left to skip, so a
				// statement that can leave the function is not this owner's
				// problem any more. What is still its problem is being read,
				// which by here is a use after release.
				if blockLocalStmtMentionsNameV1(stmt, name) {
					return state, false, false
				}
				continue
			}
			// Before the release the statement has to fall through to the
			// next one, or the release below it is skipped on that path. The
			// owner itself may only be reached through an element path.
			if !branchDiamondStmtIsInertV1(stmt) ||
				loopLocalStmtMentionsNameOutsideElementPathV1(stmt, name) {
				return state, false, false
			}
		}
	}
	return state, false, true
}

// closeOwnerAcrossArmsV1 merges the two arms of a branch at their join. The
// guard is the `if` condition or the if-let scrutinee; both are evaluated
// before either arm runs, so neither may hide control flow or read the owner.
//
// Both arms start from the state at the branch, because they are alternatives
// and not a sequence. An arm that returned, broke or continued never reaches
// the join and contributes nothing to the merge. Of the rest, every arm must
// agree: one arm that releases and one that does not is precisely the program
// that releases twice at run time, and it is refused here.
//
// A branch with no else arm still has two paths. The missing arm is the empty
// statement list, which carries the state at the branch to the join unchanged.
func (s *branchDiamondReleaseScanV1) closeOwnerAcrossArmsV1(
	guard frontend.Expr,
	thenStmts []frontend.Stmt,
	elseStmts []frontend.Stmt,
	name string,
	state ownerLivenessV1,
) (ownerLivenessV1, bool, bool) {
	// The guard may branch as long as it comes back -- a short circuit, or a
	// closed match written as a condition. What it may not do is mention the
	// owner, on either operand, because a short-circuited operand is a path
	// this walk would otherwise have to reason about separately.
	if !releaseQuarantineExprControlFlowRejoinsV1(
		guard, s.types, s.module, s.imports,
	) || loopLocalExprMentionsNameV1(guard, name) {
		return state, false, false
	}
	thenState, thenTerminated, ok := s.closeOwnerV1(thenStmts, name, state)
	if !ok {
		return state, false, false
	}
	elseState, elseTerminated, ok := s.closeOwnerV1(elseStmts, name, state)
	if !ok {
		return state, false, false
	}
	switch {
	case thenTerminated && elseTerminated:
		// Nothing reaches the join, so the statements after the `if` are
		// unreachable and the owner's fate was decided on both arms.
		return state, true, true
	case thenTerminated:
		return elseState, false, true
	case elseTerminated:
		return thenState, false, true
	case thenState == elseState:
		return thenState, false, true
	default:
		return state, false, false
	}
}

// closeOwnerAcrossMatchV1 merges the arms of a match at their join.
//
// It is the N-way form of the two-arm merge. Every arm starts from the state at
// the match, an arm that returned, broke or continued contributes nothing, and
// the arms that do reach the join must all agree.
//
// A match that can fall past its last test contributes one arm more: the path
// that matched nothing, carrying the state at the match unchanged. That is what
// refuses an owner released in every written arm of an open match -- a program
// that leaks whenever no arm accepts -- and it is the same answer the PLIR
// builder reaches, because both ask MatchStatementIsClosedV1.
func (s *branchDiamondReleaseScanV1) closeOwnerAcrossMatchV1(
	stmt *frontend.MatchStmt,
	name string,
	state ownerLivenessV1,
) (ownerLivenessV1, bool, bool) {
	if !matchArmsAreProvableV1(stmt) ||
		loopLocalExprMentionsNameV1(stmt.Value, name) {
		return state, false, false
	}
	reaching := []ownerLivenessV1(nil)
	if !MatchStatementIsClosedV1(stmt, s.types, s.module, s.imports) {
		reaching = append(reaching, state)
	}
	for index := range stmt.Cases {
		matchCase := &stmt.Cases[index]
		if loopLocalExprMentionsNameV1(matchCase.Guard, name) {
			return state, false, false
		}
		armState, terminated, ok := s.closeOwnerV1(matchCase.Body, name, state)
		if !ok {
			return state, false, false
		}
		if terminated {
			continue
		}
		reaching = append(reaching, armState)
	}
	if len(reaching) == 0 {
		// Nothing reaches the join, so the statements after the match are
		// unreachable and the owner's fate was decided on every arm.
		return state, true, true
	}
	merged := reaching[0]
	for _, armState := range reaching[1:] {
		if armState != merged {
			return state, false, false
		}
	}
	return merged, false, true
}

// loopBodyLeavesOwnerV1 reports whether a loop body can be entered any number
// of times without changing the owner's state, which is the only way a loop is
// admitted between a birth and its release.
//
// The body is walked by the same rules as any other run, and then held to two
// extra conditions. It must end in the state it started in, because a body that
// releases the owner would release it once per iteration. And it must not leave
// through a terminator: a `return` inside the body carries a live owner out of
// the function, and a `break` carries it past the loop into statements this
// walk has already passed.
func (s *branchDiamondReleaseScanV1) loopBodyLeavesOwnerV1(
	stmts []frontend.Stmt,
	name string,
	state ownerLivenessV1,
) bool {
	next, terminated, ok := s.closeOwnerV1(stmts, name, state)
	return ok && !terminated && next == state
}

// branchDiamondStmtIsInertV1 reports whether a statement can be executed
// without handing control anywhere but the next statement, which is what lets
// it sit between a birth and its release without splitting the path.
//
// It is the block-local inert rule plus one case that rule takes as a
// parameter: a sibling owner's birth. An allocation builtin becomes an
// allocation intent rather than a call, and holding two buffers at once is the
// ordinary reason to write one inside another's window. The sibling gets its
// own proof from the scan that found it.
func branchDiamondStmtIsInertV1(stmt frontend.Stmt) bool {
	if let, isLet := stmt.(*frontend.LetStmt); isLet {
		if blockLocalBirthIsAllocationV1(let.Value) {
			return true
		}
	}
	return blockLocalStmtIsInertV1(stmt, nil)
}

// loopLocalExprIsBareNameV1 reports whether an expression is exactly the
// owner's name: an IdentExpr and nothing wrapped around it. A bare name is the
// only shape that reads the owner without also doing something to it, which is
// why it is the one shape a range loop may iterate.
func loopLocalExprIsBareNameV1(expr frontend.Expr, name string) bool {
	ident, isIdent := expr.(*frontend.IdentExpr)
	return isIdent && ident.Name == name
}

// branchDiamondExprMentionsNameV1 reports whether a returned expression reads
// the owner. Returning it would hand the allocation to the caller, which is a
// transfer and not a release, and the signature guard has already refused a
// function whose result carries one.
func branchDiamondExprMentionsNameV1(expr frontend.Expr, name string) bool {
	if expr == nil {
		return false
	}
	return loopLocalExprMentionsNameV1(expr, name)
}

// classifyLocal reports whether a declared local owns an allocation this proof
// models, and whether the declaration could be classified at all. Any other
// release-bearing local reaches a different lowering path, so it is refused
// rather than ignored.
func (s *branchDiamondReleaseScanV1) classifyLocal(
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

// CheckedFunctionHasCanonicalBranchDiamondReleaseLifecycleV1 answers the same
// question for a checked function, so the PLIR builder can tell a proven
// branch release lifecycle apart from an unproven control-flow one.
func CheckedFunctionHasCanonicalBranchDiamondReleaseLifecycleV1(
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
	return functionHasCanonicalBranchDiamondReleaseLifecycleV1(
		fn.Decl,
		sig,
		types,
		fn.Module,
		fn.Imports,
	)
}
