package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// functionHasCanonicalCleanupOnlyReleaseLifecycleV1 identifies the release
// shape that has no release in it: a function that allocates and never writes
// `drop`.
//
// Every carve-out before this one proves something about where an explicit
// release runs. None of them can say anything about a function that has no
// explicit release, so all of them refused it -- and a program that allocates a
// buffer and simply lets it go out of scope is the most ordinary program there
// is. On the v2 lane it compiled only while the function was straight-line; one
// `if` anywhere in the body was enough to quarantine it.
//
// The release in that program is not missing, it is planned elsewhere. PLIR's
// cleanup plan (cleanup_plan.go) walks the body structurally and emits an owned
// cleanup action at every edge that leaves a scope: the end of a block, a
// `return`, a `throw`, a `break`, a `continue`. It merges branches
// conservatively -- an owner survives a join only when every arm that reaches
// it still holds it, and counts as handed away only when every arm handed it
// away. That walk is control-flow aware and always has been; it is what frees
// the buffer in the straight-line case, and it does not stop working when an
// `if` appears.
//
// What could stop it working is a second claim on the same allocation. The
// cleanup plan retires an owner when something takes it -- a `drop`, a `free`,
// a return of the name, an assignment of it elsewhere, a call that consumes it
// -- and a retirement that happens on one path and not another is exactly the
// disagreement the release proofs exist to adjudicate. So this predicate does
// not adjudicate it. It proves there is nothing to adjudicate:
//
//   - no `drop`, `free` or island statement anywhere in the body, so no
//     release binding is created and every PLIR release proof is vacuous;
//   - no owner is ever reassigned, redeclared, returned, thrown, captured by a
//     closure or stored into anything -- an owner may be read only through an
//     element or field path, may be iterated by its own bare name, and may be
//     handed to a call by its own bare name under the rule below;
//   - the signature carries no owned allocation in or out, which is the
//     existing releaseLifecycleCrossesFunctionSignatureV1 rule;
//   - every owner is born at the top level of the function body, so its scope
//     is the whole body and the edges that leave that scope are exactly the
//     function's own `return` and `throw` statements. PLIR's half of this
//     carve-out proves the plan covers every one of them by matching each
//     exit operation against a cleanup action, and it can only do that when
//     the exits it can see are the edges that matter.
//
// With no retirement anywhere, the cleanup plan's merge has nothing to
// disagree about: every owner is held on every path out of its scope and freed
// exactly once there.
//
// # Why a call is admitted here and nowhere else
//
// The four carve-outs before this one refuse a call outright, because each of
// them proves that an explicit `drop` is reached, and a callee that unwound
// would skip it. This one proves something the unwind cannot skip, and four
// separate facts close the four ways a call could still interfere:
//
//   - It cannot unwind past the planned release. The checker refuses a call to
//     a throwing function unless it is written under `try` or `catch`
//     (semantics_expressions.go, three sites, function values included), and
//     both of those are expression shapes this walker rejects. So a bare call
//     in an accepted body has a callee that cannot throw.
//   - It cannot retire the owner behind the plan's back. The plan marks an
//     argument transferred exactly when the callee's parameter is `consume`
//     (cleanup_plan.go walkExprForTransfers), and a transferred owner gets no
//     action at the exits -- which PLIR's exit-coverage half then reports as a
//     leak. A consuming call is therefore refused by proof rather than by
//     inspection here, where the callee's signature is not reliably resolvable
//     yet.
//   - It cannot replace the allocation the owner holds. Assigning to an owned
//     slice through an `inout` parameter is refused by the checker outright,
//     and no other parameter ownership can write the caller's local at all.
//   - It cannot free a buffer it did not consume. The plan takes cleanup
//     owners from `consume` parameters only (consumeParamOwners), so a callee
//     that borrows an owner emits no release for it and there is no double
//     free to arbitrate.
//
// A call through a function value is refused instead of admitted: its callee
// is not named on the operation, so PLIR cannot ask of it the question this
// side is relying on PLIR to ask.
//
// What this deliberately does not cover: a function that drops one owner and
// lets another go out of scope. Mixing the two is a real shape and a
// reasonable next step, but it puts an explicit release and a planned one in
// the same frame, and that interaction has not been measured. The first
// statement of a `drop` takes the function out of this predicate entirely.
//
// Nor does it cover an owner born inside a loop body or an arm, whose scope
// ends at a block edge rather than at a function exit. That owner is freed by
// a `block` cleanup action per iteration, and proving the plan emits one per
// live path is a different argument from the one below; it is left for the
// next slice.
func functionHasCanonicalCleanupOnlyReleaseLifecycleV1(
	fn *frontend.FuncDecl,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	if fn == nil || sig.Async ||
		releaseLifecycleCrossesFunctionSignatureV1(sig, types) {
		return false
	}
	scan := &cleanupOnlyReleaseScanV1{
		funcs:    funcs,
		types:    types,
		module:   module,
		imports:  imports,
		owners:   map[string]bool{},
		locals:   map[string]bool{},
		received: map[string]bool{},
	}
	for _, param := range fn.Params {
		scan.locals[param.Name] = true
	}
	if !scan.run(fn.Body) {
		return false
	}
	// A function with no owner at all is not this shape, and must keep
	// whatever decision the other gates would have reached for it.
	return scan.count != 0
}

// cleanupOnlyReleaseScanV1 walks a whole function body once, collecting the
// owners it declares and checking every statement against the two rules above:
// nothing releases, and nothing hands an owner anywhere.
type cleanupOnlyReleaseScanV1 struct {
	funcs   map[string]FuncSig
	types   map[string]*TypeInfo
	module  string
	imports map[string]string
	owners  map[string]bool
	locals  map[string]bool
	// received holds locals bound to a struct a call returned, whose fields
	// may alias an owner this frame still holds. See declareReceived.
	received map[string]bool
	count    int
	depth    int
}

// runNested walks a body one scope in. The depth it tracks is read by declare,
// which admits an owner only at the top level of the function body.
func (s *cleanupOnlyReleaseScanV1) runNested(stmts []frontend.Stmt) bool {
	s.depth++
	ok := s.run(stmts)
	s.depth--
	return ok
}

func (s *cleanupOnlyReleaseScanV1) run(stmts []frontend.Stmt) bool {
	for _, stmt := range stmts {
		switch value := stmt.(type) {
		case *frontend.LetStmt:
			if !s.declare(value) {
				return false
			}
		case *frontend.AssignStmt:
			// An owner is never the target. Reassigning one strands the
			// allocation it held, which is the leak the cleanup plan's own
			// owner list cannot express and the matrix records as such.
			if target, isIdent := value.Target.(*frontend.IdentExpr); isIdent &&
				(s.owners[target.Name] || s.received[target.Name]) {
				return false
			}
			if !s.exprIsSafe(value.Target) ||
				!s.exprIsSafe(value.Value) ||
				!s.exprIsSafe(value.CompoundValue) {
				return false
			}
		case *frontend.PrintStmt:
			if !s.exprIsSafe(value.Value) {
				return false
			}
		case *frontend.ExprStmt:
			if !s.exprIsSafe(value.Expr) {
				return false
			}
		case *frontend.ReturnStmt:
			// `return a[0] - 7` reads an element and returns a scalar, and
			// PLIR's exprPath sees no path in it, so the cleanup edge for the
			// return frees every owner as usual. `return a` does have a path,
			// and is refused here as well as by the signature rule above.
			if !s.exprIsSafe(value.Value) {
				return false
			}
		case *frontend.ThrowStmt:
			if !s.exprIsSafe(value.Value) {
				return false
			}
		case *frontend.BreakStmt, *frontend.ContinueStmt:
			// Both leave a scope, and both are edges the cleanup plan already
			// emits an owned action on, from the loop's own owner mark.
		case *frontend.IfStmt:
			if !s.exprIsSafe(value.Cond) ||
				!s.runNested(value.Then) || !s.runNested(value.Else) {
				return false
			}
		case *frontend.IfLetStmt:
			if !s.admitsUnwrap(value) {
				return false
			}
		case *frontend.MatchStmt:
			if !s.exprIsSafe(value.Value) {
				return false
			}
			for index := range value.Cases {
				matchCase := &value.Cases[index]
				if !s.exprIsSafe(matchCase.Guard) ||
					!s.runNested(matchCase.Body) {
					return false
				}
			}
		case *frontend.WhileStmt:
			if !s.exprIsSafe(value.Cond) || !s.runNested(value.Body) {
				return false
			}
		case *frontend.ForRangeStmt:
			if !s.rangeHeaderIsReadOnly(value) || !s.runNested(value.Body) {
				return false
			}
		default:
			// A statement shape this walker does not name may do anything at
			// all with an owner, so it is refused rather than assumed inert.
			// `drop`, `free` and island statements reach this arm, and that is
			// the whole boundary of the predicate.
			return false
		}
	}
	return true
}

// declare admits one local: an owner if its type is an owned allocation slice
// born by an allocation, an ordinary local otherwise.
func (s *cleanupOnlyReleaseScanV1) declare(let *frontend.LetStmt) bool {
	// A name that shadows an owner would give the cleanup plan two allocations
	// under one path, and this walk keeps one set for the whole function.
	if s.owners[let.Name] {
		return false
	}
	switch s.classifyLocal(let.Type) {
	case cleanupOnlyLocalRefusedV1:
		return false
	case cleanupOnlyLocalOrdinaryV1:
		if !s.exprIsSafe(let.Value) {
			return false
		}
		s.locals[let.Name] = true
		return true
	case cleanupOnlyLocalReceivedV1:
		return s.declareReceived(let)
	}
	// An owner must be born at the top level of the body, so that the scope it
	// lives in is the function body and the edges leaving that scope are the
	// function's own exits. An owner born in a loop body or an arm leaves
	// through a block edge instead, which this carve-out does not prove.
	if s.depth != 0 {
		return false
	}
	// An owner must be born by an allocation. Any other initialiser received
	// storage from somewhere else, which is a transfer into this frame and not
	// a birth the cleanup plan owns.
	if !blockLocalBirthIsAllocationV1(let.Value) || !s.exprIsSafe(let.Value) {
		return false
	}
	s.owners[let.Name] = true
	s.locals[let.Name] = true
	s.count++
	return true
}

// declareReceived admits one local of a type that carries a release lifecycle
// -- a struct with an owned allocation slice field -- on the single condition
// that this frame did not build it and does not let go of it.
//
// # Why a frame may hold one at all
//
// The aggregate quarantine exists because of a measured use-after-free: an
// allocation born in a frame and returned inside a struct is freed at the
// return and the caller reads freed memory. That hazard belongs to the frame
// that *returns* the struct. A frame that receives one and only reads it is on
// the other side of that boundary, and
// functionHasCanonicalAggregateCallResultReadV1 already speaks for exactly
// this shape -- it is what clears the aggregate marker. What this predicate
// adds is that such a frame may also *branch*, which is the whole reason it
// reaches the control-flow gate at all.
//
// The owner is not moved by the hand-off, and that is the load-bearing fact.
// The cleanup plan retires an argument only when the callee's parameter is
// `consume` (walkExprForTransfers), and a plain owned allocation slice
// parameter is not consuming -- the checker refuses `drop` on one outright
// with "drop requires owned allocation authority". So the release stays this
// frame's, the plan still emits it at every exit, and the struct's field is an
// alias that dies here with the struct. One allocation, one release.
//
// # What is refused
//
//   - A struct this frame built (`Box(words: xs, ...)`) or received from
//     anything but a call. Building one is the sibling proof's shape, and it
//     is the segfaulting side of the boundary when the allocation was born
//     here.
//   - Any mention of the local except as the base of a field read and as a
//     whole argument to a named callee that does not consume it. Returning it
//     or assigning over it hands the alias somewhere this frame cannot
//     follow, which is exactly what exprIsSafe's IdentExpr arm refuses once
//     the name is recorded here; the argument position is callIsSafe's, and
//     it is admitted because a non-consuming parameter moves nothing.
//   - A call through a function value, and a `core.` builtin taking a bare
//     owner, for the reasons callIsSafe already gives.
//   - An optional standing over an owner rather than over a received struct.
//     The tag would sit between the release plan and the birth it anchors on,
//     and the plan retires the name on the right of a `let` whose value is a
//     bare identifier, so the owner would lose its release entirely.
func (s *cleanupOnlyReleaseScanV1) declareReceived(
	let *frontend.LetStmt,
) bool {
	if s.carriesReceivedStruct(let) {
		s.locals[let.Name] = true
		s.received[let.Name] = true
		return true
	}
	call, isCall := let.Value.(*frontend.CallExpr)
	if !isCall || !s.callIsSafe(call) {
		return false
	}
	s.locals[let.Name] = true
	s.received[let.Name] = true
	return true
}

// admitsUnwrap walks one `if let`, and binds the arm's local as a received
// struct when what is being unwrapped is one.
//
// The optional is a tag beside the struct, so opening it copies no storage:
// the arm's local is another name for the same struct, and its field still
// aliases the allocation this frame holds. Recording the binding is what makes
// the arm's body read under the received rules -- field reads only, no
// hand-off anywhere this frame cannot follow -- instead of reading as an
// ordinary scalar local, which is what an unrecorded binding would look like
// to exprIsSafe.
//
// Every other unwrap is judged as it was: the value must be safe to evaluate,
// and the binding is an ordinary local.
func (s *cleanupOnlyReleaseScanV1) admitsUnwrap(
	stmt *frontend.IfLetStmt,
) bool {
	if s.isReceivedName(stmt.Value) {
		if stmt.Name == "" || stmt.Pattern != nil ||
			s.owners[stmt.Name] || s.received[stmt.Name] {
			return false
		}
		s.locals[stmt.Name] = true
		s.received[stmt.Name] = true
	} else if !s.exprIsSafe(stmt.Value) {
		return false
	}
	if !s.runNested(stmt.Then) {
		return false
	}
	return s.runNested(stmt.Else)
}

// carriesReceivedStruct reports whether this local is an optional standing
// over a struct the frame already received from a call.
//
// The optional adds a tag and no storage, so the carrier names what the
// received struct names and inherits its rules wholesale. It is recorded as
// received for that reason: the two are the same alias under two names, and
// neither may travel anywhere this frame cannot follow.
func (s *cleanupOnlyReleaseScanV1) carriesReceivedStruct(
	let *frontend.LetStmt,
) bool {
	name, err := resolveTypeName(&let.Type, s.module, s.imports)
	if err != nil || name == "" {
		return false
	}
	info := s.types[name]
	if info == nil || info.Kind != TypeOptional || info.ElemType == "" {
		return false
	}
	ident, named := let.Value.(*frontend.IdentExpr)
	return named && s.received[ident.Name] && !s.owners[ident.Name]
}

// rangeHeaderIsReadOnly checks the three expressions a range loop evaluates
// before its body. An owner may be the iterable written as its own bare name,
// for the reason established where that rule already lives -- iterating
// borrows an owner of scalars and hands it nowhere -- and may appear in any of
// the three only through an element path otherwise.
func (s *cleanupOnlyReleaseScanV1) rangeHeaderIsReadOnly(
	loop *frontend.ForRangeStmt,
) bool {
	if !s.exprIsSafe(loop.Start) || !s.exprIsSafe(loop.End) {
		return false
	}
	if loop.Iterable == nil {
		return true
	}
	for name := range s.owners {
		if loopLocalExprIsBareNameV1(loop.Iterable, name) {
			return blockLocalExprIsInertV1(loop.Iterable)
		}
	}
	return s.exprIsSafe(loop.Iterable)
}

// exprIsSafe answers, in one walk, the two questions this carve-out asks of
// every expression it meets: can evaluating it leave this frame, and can it
// hand an owner to anything.
//
// It is the union of the two walkers the earlier carve-outs use separately --
// blockLocalExprIsInertV1 and loopLocalExprMentionsNameOutsideElementPathV1 --
// with the one hole this slice opens: a call may be evaluated, and a call may
// take an owner by the owner's own bare name. Everything it does not name is
// refused, so an expression shape added later keeps the quarantine until it is
// classified here by hand.
func (s *cleanupOnlyReleaseScanV1) exprIsSafe(expr frontend.Expr) bool {
	switch value := expr.(type) {
	case nil:
		return true
	case *frontend.IdentExpr:
		// A bare owner read anywhere but the positions named below is the
		// owner itself travelling, not a scalar copied out of it. A received
		// struct travels the same way, because one of its fields aliases an
		// owner: the two mentions of it this carve-out admits are as the base
		// of a field read, which the FieldAccessExpr arm below handles before
		// the base reaches here, and as a whole argument to a callee that does
		// not consume it, which callIsSafe handles before its arguments reach
		// here.
		return !s.owners[value.Name] && !s.received[value.Name]
	case *frontend.NumberExpr, *frontend.StringLitExpr,
		*frontend.BoolLitExpr, *frontend.NoneLitExpr:
		return true
	case *frontend.BinaryExpr:
		if value.Op == frontend.TokenAmpAmp ||
			value.Op == frontend.TokenPipePipe {
			return s.conditionalIsSafe(value.Left) &&
				s.conditionalIsSafe(value.Right)
		}
		return s.exprIsSafe(value.Left) && s.exprIsSafe(value.Right)
	case *frontend.UnaryExpr:
		return s.exprIsSafe(value.X)
	case *frontend.IndexExpr:
		// Reading or writing one element of an owner is the read this
		// carve-out exists to allow; the index is a separate value.
		if !s.isOwnerName(value.Base) && !s.exprIsSafe(value.Base) {
			return false
		}
		return s.exprIsSafe(value.Index)
	case *frontend.FieldAccessExpr:
		return s.isOwnerName(value.Base) ||
			s.isReceivedName(value.Base) ||
			s.exprIsSafe(value.Base)
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if !s.exprIsSafe(field.Value) {
				return false
			}
		}
		return true
	case *frontend.CallExpr:
		return s.callIsSafe(value)
	case *frontend.MatchExpr:
		// A match expression transfers control, but it always comes back: its
		// arms are expressions, so none of them can return, throw, break or
		// continue on its own.
		if !s.exprIsSafe(value.Value) {
			return false
		}
		for index := range value.Cases {
			matchCase := &value.Cases[index]
			if !s.conditionalIsSafe(matchCase.Guard) ||
				!s.conditionalIsSafe(matchCase.Value) {
				return false
			}
		}
		return true
	case *frontend.CatchExpr:
		// The arms are exhaustive over exactly the callee's declared `throws`
		// type, so the throw is handled here and control reaches the next
		// statement on both paths. Everything around the call is judged
		// normally, because the catch does not cover it.
		if s.owners[value.ErrorLocal] || s.owners[value.ResultLocal] {
			return false
		}
		call, isCall := value.Call.(*frontend.CallExpr)
		if !isCall || !s.callIsSafe(call) {
			return false
		}
		for index := range value.Cases {
			catchCase := &value.Cases[index]
			if !s.conditionalIsSafe(catchCase.Guard) ||
				!s.conditionalIsSafe(catchCase.Value) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// conditionalIsSafe judges an expression that may not be evaluated: the two
// operands of a short-circuit, a match guard, an arm's value.
//
// It is exprIsSafe plus one refusal: no call may stand there. The cleanup
// plan's transfer walk is structural, so it marks an argument a callee
// consumes whether or not the call is reached -- `false && dispose(bytes)`
// retires `bytes` in the plan and never frees it at run time. That is the
// conditional release this carve-out promises not to adjudicate, and the
// earlier proofs are the ones that speak for a function with one.
func (s *cleanupOnlyReleaseScanV1) conditionalIsSafe(
	expr frontend.Expr,
) bool {
	return !cleanupOnlyExprHoldsACallV1(expr) && s.exprIsSafe(expr)
}

// cleanupOnlyExprHoldsACallV1 reports whether evaluating the expression calls
// anything. It walks only the shapes exprIsSafe admits, because every other
// shape is already refused there.
func cleanupOnlyExprHoldsACallV1(expr frontend.Expr) bool {
	switch value := expr.(type) {
	case *frontend.CallExpr, *frontend.CatchExpr:
		return true
	case *frontend.BinaryExpr:
		return cleanupOnlyExprHoldsACallV1(value.Left) ||
			cleanupOnlyExprHoldsACallV1(value.Right)
	case *frontend.UnaryExpr:
		return cleanupOnlyExprHoldsACallV1(value.X)
	case *frontend.IndexExpr:
		return cleanupOnlyExprHoldsACallV1(value.Base) ||
			cleanupOnlyExprHoldsACallV1(value.Index)
	case *frontend.FieldAccessExpr:
		return cleanupOnlyExprHoldsACallV1(value.Base)
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if cleanupOnlyExprHoldsACallV1(field.Value) {
				return true
			}
		}
		return false
	case *frontend.MatchExpr:
		if cleanupOnlyExprHoldsACallV1(value.Value) {
			return true
		}
		for index := range value.Cases {
			matchCase := &value.Cases[index]
			if cleanupOnlyExprHoldsACallV1(matchCase.Guard) ||
				cleanupOnlyExprHoldsACallV1(matchCase.Value) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

// callIsSafe judges one call. The callee must be named, because a call through
// a function value carries no target on the PLIR operation and the other half
// of this carve-out reads the target to reach the callee's parameter
// ownership. Each argument is judged as an ordinary expression, except that an
// owner written as its own bare name is the admitted hand-over, and a received
// struct written as its own bare name is admitted to a callee that does not
// consume it.
func (s *cleanupOnlyReleaseScanV1) callIsSafe(call *frontend.CallExpr) bool {
	if call == nil || call.Name == "" || s.locals[call.Name] {
		return false
	}
	lowered := s.calleeIsLoweredBuiltin(call)
	for index, arg := range call.Args {
		if s.isOwnerName(arg) {
			if lowered {
				return false
			}
			continue
		}
		if s.isReceivedName(arg) {
			if lowered || !s.calleeKeepsArgument(call, index) {
				return false
			}
			continue
		}
		if !s.exprIsSafe(arg) {
			return false
		}
	}
	return true
}

// calleeKeepsArgument reports whether the callee's parameter at this position
// leaves the argument where it is.
//
// The cleanup plan retires an argument only when that parameter says
// `consume`; that is the one condition walkExprForTransfers reads. Every other
// ownership -- the default, `borrow`, `inout` -- hands nothing over, so a
// received struct passed there is still an alias this frame outlives, and the
// one release the plan emits at the exits is still the right one. Measured at
// 2,000,000 x 4 KB: a received struct handed to a reader peaks at 8 MB under a
// 4 GB address-space cap.
//
// A callee this frame cannot name is refused rather than assumed harmless: an
// ownership the scan could not find is one the plan could not have read
// either.
func (s *cleanupOnlyReleaseScanV1) calleeKeepsArgument(
	call *frontend.CallExpr,
	index int,
) bool {
	name, err := resolveCheckedCallName(
		call.Name, s.funcs, s.module, s.imports, call.At,
	)
	if err != nil {
		return false
	}
	sig, found := s.funcs[name]
	if !found {
		return false
	}
	return semanticNormalizeOwnership(
		semanticStringAt(sig.ParamOwnership, index),
	) != "consume"
}

// calleeIsLoweredBuiltin reports whether PLIR may turn this call into an
// operation of its own rather than into a `call`.
//
// The distinction matters only for an argument that is an owner. PLIR's half
// of this carve-out judges a `call` that names an owner and refuses every
// other operation that does, so `xs.window(0, n)` -- which desugars to
// `core.slice_window_u8(xs, 0, n)` and lowers to a slice-window operation --
// must be refused here too, or the two gates would disagree and a function
// this side admitted would fail in the verifier instead of being quarantined.
//
// The test is the `core.` namespace rather than the exact list of builtins
// PLIR lowers, because that list lives in the PLIR package and this one cannot
// see it. It is the conservative side of the difference: a core builtin that
// stays a `call` is refused an owner argument it could have taken. What it
// costs is measured, and it is zero programs. `core.surface_poll_event_into`
// in `lib.core.surface.poll_event` is the one corpus site, and 48 corpus rows
// stop there.
//
// The call one step further on, `lib.core.surface.begin_frame`, used to stop
// them a second time with `unsupported: aggregate transfer`; the aggregate
// escape carve-out lifted that, so this rule is now the only thing in the way.
//
// Measured on a four-rung ladder: an allocation read through and returned once
// builds; adding the builtin call keeps it building, because a straight-line
// body never reaches this scan; adding a second return keeps it building too.
// Only the two together fail, and an `-emit-plir` dump says why the refusal is
// unnecessary -- `core.surface_poll_event_into` lowers to a plain `call`
// operation, which PLIR's own half already admits an owner argument on.
func (s *cleanupOnlyReleaseScanV1) calleeIsLoweredBuiltin(
	call *frontend.CallExpr,
) bool {
	resolved, err := resolveCallName(call.Name, s.module, s.imports, call.At)
	if err != nil {
		return true
	}
	if !strings.HasPrefix(resolved, "core.") {
		return false
	}
	return !coreBuiltinStaysACallV1(resolved)
}

// coreBuiltinStaysACallV1 carves the two families out of the namespace above:
// the host externs. PLIR rewrites a core builtin only where it has something
// to say about the memory -- the slice and string views and copies, the
// allocations, the island and raw intrinsics -- and every one of those is
// named `core.slice_`, `core.string_`, `core.make_`, `core.island_` or one of
// the four raw entry points. A surface or net builtin is a call into the host
// and stays an `OpCall`, which is the operation PLIR's half of this carve-out
// already admits an owner argument on.
//
// The carve-out is by prefix and not by exact name because the two families
// are closed: every member is an extern declared in the same table, and a new
// one is an extern too. It is still fail-closed for everything else -- a core
// builtin outside these two families keeps the broad refusal, whether or not
// PLIR rewrites it.
//
// The pairing is asserted rather than assumed: a table in the PLIR package
// walks `DescribeBuiltins` and fails if any name admitted here matches one of
// PLIR's own rewrite predicates.
func coreBuiltinStaysACallV1(name string) bool {
	return strings.HasPrefix(name, "core.surface_") ||
		strings.HasPrefix(name, "core.net_")
}

// isOwnerName reports whether the expression is one owner written as nothing
// but its own name.
func (s *cleanupOnlyReleaseScanV1) isOwnerName(expr frontend.Expr) bool {
	ident, isIdent := expr.(*frontend.IdentExpr)
	return isIdent && s.owners[ident.Name]
}

func (s *cleanupOnlyReleaseScanV1) isReceivedName(expr frontend.Expr) bool {
	ident, isIdent := expr.(*frontend.IdentExpr)
	return isIdent && s.received[ident.Name]
}

// cleanupOnlyLocalKindV1 is what declare does with one local: hold it as the
// owner of an allocation, hold it as a struct that may alias one, or let it
// pass as an ordinary value.
type cleanupOnlyLocalKindV1 int

const (
	cleanupOnlyLocalRefusedV1 cleanupOnlyLocalKindV1 = iota
	cleanupOnlyLocalOrdinaryV1
	cleanupOnlyLocalOwnerV1
	cleanupOnlyLocalReceivedV1
)

func (s *cleanupOnlyReleaseScanV1) classifyLocal(
	ref frontend.TypeRef,
) cleanupOnlyLocalKindV1 {
	name, err := resolveTypeName(&ref, s.module, s.imports)
	if err != nil || name == "" {
		return cleanupOnlyLocalRefusedV1
	}
	if ownedAllocationSliceType(name) {
		return cleanupOnlyLocalOwnerV1
	}
	if semanticTypeNeedsReleaseLifecycleV1(name, s.types) {
		return cleanupOnlyLocalReceivedV1
	}
	return cleanupOnlyLocalOrdinaryV1
}

// CheckedFunctionHasCanonicalCleanupOnlyReleaseLifecycleV1 exposes the exact
// predicate boundary to PLIR, which mirrors the quarantine decision and must
// ask the same question rather than a weaker one.
func CheckedFunctionHasCanonicalCleanupOnlyReleaseLifecycleV1(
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
	return functionHasCanonicalCleanupOnlyReleaseLifecycleV1(
		fn.Decl,
		sig,
		funcs,
		types,
		fn.Module,
		fn.Imports,
	)
}
