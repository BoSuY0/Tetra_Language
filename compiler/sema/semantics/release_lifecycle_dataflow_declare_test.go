package semantics

import (
	"testing"
	"tetra_language/compiler/frontend/syntax"
)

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

func (s *cleanupOnlyReleaseScanV1) isOwnerName(expr frontend.Expr) bool {
	ident, isIdent := expr.(*frontend.IdentExpr)
	return isIdent && s.owners[ident.Name]
}

func (s *cleanupOnlyReleaseScanV1) isReceivedName(expr frontend.Expr) bool {
	ident, isIdent := expr.(*frontend.IdentExpr)
	return isIdent && s.received[ident.Name]
}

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

func (s *cleanupOnlyReleaseScanV1) runNested(stmts []frontend.Stmt) bool {
	s.depth++
	ok := s.run(stmts)
	s.depth--
	return ok
}

// The twenty-fourth slice widened the pass-through three times, and each
// widening was measured against `lib.core.i18n.catalog_build` before it was
// written. That function is the corpus row the slice exists for, and it needed
// all three: it branches per locale, it never writes a struct literal at all,
// and it fills the catalogue by handing it to `catalog_append` seven times.
//
// Nothing about the argument changed. This frame allocates nothing, so it
// holds no release to skip, and the slices it was handed leave inside the
// value it returns. Whichever path runs, exactly one aggregate goes out and it
// carries exactly the parameters that came in.
//
// The tables below pin the three widenings and, more importantly, the edges
// they stopped at.

// aggregateBranchingCatalogV1 is the catalogue shape reduced to what the proof
// reads: a flat struct over two parameters, a producer that packs them, and a
// filler that writes through the aggregate without taking it anywhere.
const aggregateBranchingCatalogV1 = `
struct Cat:
    words: []i32
    bytes: []u8
    count: Int

func cat_empty(words: []i32, bytes: []u8, tag: Int) -> Cat:
    return Cat(words: words, bytes: bytes, count: tag)

func cat_append(cat: inout Cat, key: Int) -> Int:
    cat.count = cat.count + key
    return cat.count
`

func checkPriorAggregateParameterTransferAcceptsABranchingPassThrough(t *testing.T) {
	for _, test := range []struct {
		name   string
		fn     string
		source string
	}{
		{
			// The first widening on its own: two returns, two literals,
			// one path. Measured: this program builds on both lanes and
			// exits zero.
			name: "two returns of two literals",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8, n: Int) -> Pair:
    if n < 1:
        return Pair(a: a, b: b, n: 0)
    return Pair(a: a, b: b, n: n)
`,
		},
		{
			// The second thing a branch needs: a condition that reads a
			// source. `catalog_build` asks `records.len < ...` before it
			// chooses. A field read moves nothing.
			name: "a condition reading a source field",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8) -> Pair:
    if b.len < 1:
        return Pair(a: a, b: b, n: 0)
    return Pair(a: a, b: b, n: 1)
`,
		},
		{
			// An element read is no wider than a field read here: both
			// leave the slice where it is.
			name: "a condition reading a source element",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8) -> Pair:
    if b[0] == 7:
        return Pair(a: a, b: b, n: 1)
    return Pair(a: a, b: b, n: 0)
`,
		},
		{
			// An `else` arm is walked like a `then` arm.
			name: "a branch with both arms returning",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8, n: Int) -> Pair:
    if n < 1:
        return Pair(a: a, b: b, n: 0)
    else:
        return Pair(a: a, b: b, n: n)
`,
		},
		{
			// Nesting is not a new rule; it falls out of walking arms with
			// the same admits.
			name: "nested branches",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8, n: Int) -> Pair:
    if n < 1:
        if b.len < 1:
            return Pair(a: a, b: b, n: 0)
        return Pair(a: a, b: b, n: 1)
    return Pair(a: a, b: b, n: n)
`,
		},
		{
			// The second widening: the aggregate arrives from a call and is
			// returned. This frame writes no literal of its own.
			name: "a producer call bound and returned",
			fn:   "build",
			source: aggregateBranchingCatalogV1 + `
func build(words: []i32, bytes: []u8) -> Cat:
    var cat: Cat = cat_empty(words, bytes, 7)
    return cat
`,
		},
		{
			// The same producer call standing in the return itself.
			name: "a producer call returned directly",
			fn:   "build",
			source: aggregateBranchingCatalogV1 + `
func build(words: []i32, bytes: []u8) -> Cat:
    return cat_empty(words, bytes, 7)
`,
		},
		{
			// Both widenings together, which is the reduced `catalog_build`:
			// a producer call, a branch on a source read, and a second
			// producer call on the other path.
			name: "a branch between two producer calls",
			fn:   "build",
			source: aggregateBranchingCatalogV1 + `
func build(words: []i32, bytes: []u8) -> Cat:
    var cat: Cat = cat_empty(words, bytes, 7)
    if bytes.len < 96:
        return cat_empty(words, bytes, 0)
    return cat
`,
		},
		{
			// The third widening: the aggregate handed to a filler that
			// writes through it and hands nothing out. `catalog_append` is
			// `inout`, which is not `consume`, so the aggregate is still
			// this frame's when the return comes.
			name: "the aggregate handed to an inout filler",
			fn:   "build",
			source: aggregateBranchingCatalogV1 + `
func build(words: []i32, bytes: []u8) -> Cat:
    var cat: Cat = cat_empty(words, bytes, 7)
    if bytes.len < 96:
        return cat_empty(words, bytes, 0)
    let _first: Int = cat_append(cat, 1)
    let _second: Int = cat_append(cat, 2)
    return cat
`,
		},
		{
			// A `while` counting in front of the literal, the twin of
			// the counting `for` above. Nothing inside it may mention
			// a source, so both slices are still in hand when the
			// literal takes them.
			name: "a while loop counting before the literal",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8, n: Int) -> Pair:
    var i: Int = 0
    while i < n:
        i = i + 1
    return Pair(a: a, b: b, n: i)
`,
		},
		{
			// lib.core.text.model_init, the shape 24 corpus rows stop
			// at: the struct bound to a local, a scalar written into
			// one of its own fields on a giving-up path, and a header
			// zeroed inside the allocation it carries.
			name: "a scalar field and an element written through the local",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8, n: Int) -> Pair:
    var pair: Pair = Pair(a: a, b: b, n: n)
    if n <= 0:
        pair.n = -1
        return pair
    var i: Int = 0
    while i < 4:
        pair.a[i] = 0
        i = i + 1
    return pair
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !aggregateParameterTransferHolds(t, test.source, test.fn) {
				t.Fatal("the predicate refused a shape this slice admits")
			}
		})
	}
}

// Where each widening stops. Every row was measured before it was written.
//
// Three shapes that would belong here have no row, because the checker refuses
// them before any release proof runs, and a table row for them would pass for
// the wrong reason. Each was measured:
//
//   - a producer that takes a source as `borrow` and packs it -- "aggregate
//     'Cat' contains borrowed slice field 'bytes' that cannot escape through
//     owned return". The predicate refuses it a second time so the two never
//     disagree, which is the whole reason the `borrow` check is written into
//     admitsProducerCall.
//   - the aggregate handed to a `consume` parameter and then returned --
//     "cannot use consumed value 'cat.bytes'". Same relationship: the
//     predicate refuses it too, and the checker gets there first.
//   - an index store through a source parameter -- "cannot assign to val 'b'".
//     A source is not a variable, so the read-only carve-out for conditions
//     could not have been widened into a write even by accident.
//
// One parser limitation surfaced while writing these and is unrelated to the
// slice: `for i in 0..<n:` with an identifier upper bound does not parse
// ("expected :, got =" on the following line). A literal bound does. Every
// counting loop in these tables therefore counts to a literal.
func checkPriorAggregateParameterTransferRefusesAWiderPassThrough(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
		fn     string
	}{
		{
			// A bare source in a condition is a mention that could move it,
			// and it is refused wherever it stands. Only a read through it
			// is admitted.
			name: "a bare source inside a condition",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func width(b: []u8) -> Int:
    return b.len

func pack(a: []i32, b: []u8) -> Pair:
    if width(b) < 1:
        return Pair(a: a, b: b, n: 0)
    return Pair(a: a, b: b, n: 1)
`,
		},
		{
			// Installing an allocation born here into an owned field
			// would strand the slice the field held and put a local
			// allocation inside a struct that escapes -- the measured
			// segfault this whole proof is drawn around.
			//
			// admitsAssign carries a field-type guard for it, and that
			// guard is redundant today: isInert refuses the value
			// first, because a call whose result carries an owned
			// allocation slice is not an inert value. Removing the
			// guard alone leaves this row passing; removing the guard
			// *and* the value rule flips it, which is how the row was
			// shown not to be vacuous. The guard stays because it is
			// the rule the argument rests on, not because anything
			// reaches it.
			name: "an allocation installed into an owned field",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8) -> Pair
uses alloc, mem:
    var pair: Pair = Pair(a: a, b: b, n: 0)
    pair.a = core.make_i32(4)
    return pair
`,
		},
		{
			// Reading back through the local would be as harmless as
			// writing into it, but nothing measured asks for it, so it
			// keeps this row until something does.
			name: "a scalar field read back through the local",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8, n: Int) -> Pair:
    var pair: Pair = Pair(a: a, b: b, n: n)
    let seen: Int = pair.n
    if seen < 0:
        return pair
    return pair
`,
		},
		{
			// A return inside a `while` is refused for the reason a
			// return inside a counting loop is: the struct would be
			// carried out on some iterations only.
			name: "a return inside a while loop",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8, n: Int) -> Pair:
    var i: Int = 0
    while i < n:
        i = i + 1
        return Pair(a: a, b: b, n: i)
    return Pair(a: a, b: b, n: 0)
`,
		},
		{
			// A return inside a counting loop stays refused: the loop may
			// run zero times, so the struct is built on some paths only.
			name: "a return inside a counting loop",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8, n: Int) -> Pair:
    var seen: Int = 0
    for i in 0..<3:
        seen = seen + i
        return Pair(a: a, b: b, n: seen)
    return Pair(a: a, b: b, n: 0)
`,
		},
		{
			// The producer has to take every source. One left behind would
			// be this frame's to account for, which is a different proof.
			name: "a producer call missing a source",
			fn:   "build",
			source: aggregateBranchingCatalogV1 + `
func cat_half(words: []i32, tag: Int) -> Cat
uses alloc, mem:
    return Cat(words: words, bytes: core.make_u8(1), count: tag)

func build(words: []i32, bytes: []u8) -> Cat
uses alloc, mem:
    return cat_half(words, 7)
`,
		},
		{
			// Two release-bearing locals of the return type. Only one may be
			// the aggregate this frame speaks for.
			name: "two aggregate locals",
			fn:   "build",
			source: aggregateBranchingCatalogV1 + `
func build(words: []i32, bytes: []u8) -> Cat:
    var first: Cat = cat_empty(words, bytes, 7)
    var second: Cat = cat_empty(words, bytes, 8)
    return second
`,
		},
		{
			// A callee that hands the aggregate back inside another
			// allocation-bearing value could repack the slices into a second
			// escaping struct, which this proof knows nothing about.
			name: "the aggregate handed to a repacking callee",
			fn:   "build",
			source: aggregateBranchingCatalogV1 + `
func cat_again(cat: inout Cat) -> Cat:
    return Cat(words: cat.words, bytes: cat.bytes, count: 0)

func build(words: []i32, bytes: []u8) -> Cat:
    var cat: Cat = cat_empty(words, bytes, 7)
    let _copy: Cat = cat_again(cat)
    return cat
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if aggregateParameterTransferHolds(t, test.source, test.fn) {
				t.Fatal("the predicate admitted a shape it cannot prove")
			}
		})
	}
}

// aggregateConsumeSinkHolds asks the sink proof about one function of a
// program the checker has already accepted.
//
// The whole program is checked, not just the one declaration, because the
// proof reads signatures other than its own: whether a callee consumes what
// it is handed is a question about that callee's signature, and a proof
// answered from a half-built table would not be the one the checker runs.
func aggregateConsumeSinkHolds(
	t *testing.T,
	source string,
	name string,
) bool {
	t.Helper()
	fn, checked := cleanupOnlyFuncDecl(
		t,
		source+aggregateParameterTransferMainV1,
		name,
	)
	sig, ok := checked.FuncSigs[fn.Name]
	if !ok {
		t.Fatalf("no signature for %q", fn.Name)
	}
	return functionHasCanonicalAggregateConsumeSinkV1(
		fn.Decl,
		sig,
		checked.FuncSigs,
		checked.Types,
		fn.Module,
		fn.Imports,
	)
}

func checkPriorAggregateConsumeSinkAcceptsAHandedOverStruct(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// `lib.core.surface.present` in miniature, and the shape the
			// whole slice is for: the struct arrives by `consume`, the frame
			// reads it, and the allocation inside it dies with the frame.
			name: "a consumed struct read through its fields",
			source: aggregateParameterTransferBoxV1 + `
func present(box: consume Box) -> Int:
    return box.words[0] + box.count
`,
		},
		{
			// Reading the scalar field alone is still the same shape. The
			// allocation is never named here, and it is still this frame's to
			// release at the exit.
			name: "a consumed struct read through its scalar field only",
			source: aggregateParameterTransferBoxV1 + `
func present(box: consume Box) -> Int:
    return box.count
`,
		},
		{
			// A scalar local off a field is an ordinary read, and several
			// exits are not in play: the frame still has exactly one.
			name: "a scalar local bound from a field",
			source: aggregateParameterTransferBoxV1 + `
func present(box: consume Box) -> Int:
    let first: Int = box.words[0]
    let total: Int = first + box.count
    return total
`,
		},
		{
			// The owned field may stand whole as an argument to a callee that
			// leaves it here. That is a read through a helper, and the claim
			// does not move: it is still retired at this frame's exit.
			name: "the owned field is handed to a borrowing callee",
			source: aggregateParameterTransferBoxV1 + `
func peek(words: borrow []i32) -> Int:
    return words[0]

func present(box: consume Box) -> Int:
    return peek(box.words)
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !aggregateConsumeSinkHolds(t, test.source, "present") {
				t.Fatal("predicate refused a consumed struct")
			}
		})
	}
}

// TestAggregateConsumeSinkRefusals covers the shapes this proof is what
// refuses. Three of its documented refusals are not rows here because the
// checker stops those programs before any release proof runs: handing the
// owned field to a second consumer and dropping it both need owned allocation
// authority the field does not have, and returning it wants `-> borrow` or a
// copy. Those branches stay in the proof as the closed door they are, but a
// row for them would measure the checker rather than the proof.
func checkPriorAggregateConsumeSinkRefusals(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// A borrowed struct was never transferred, so this frame owes it
			// no release and the non-owning frame proof is the one that
			// speaks for it.
			name: "the struct is borrowed rather than consumed",
			source: aggregateParameterTransferBoxV1 + `
func present(box: borrow Box) -> Int:
    return box.count
`,
		},
		{
			// Two owned allocation slices inside one value, and a signature
			// carries one release descriptor per parameter -- so there would
			// be nothing to name the second claim with.
			name: "the struct carries two owned fields",
			source: aggregateParameterTransferPairV1 + `
func present(pair: consume Pair) -> Int:
    return pair.a[0] + pair.n
`,
		},
		{
			// Binding the owned field to a local of its own gives the
			// allocation a second name, and the plan retires one of them.
			name: "the owned field is bound to a local",
			source: aggregateParameterTransferBoxV1 + `
func present(box: consume Box) -> Int:
    let words: []i32 = box.words
    return words[0]
`,
		},
		{
			// Branching gives the frame more than one exit, and which one
			// released the allocation is a coverage question this proof does
			// not answer.
			name: "the frame branches",
			source: aggregateParameterTransferBoxV1 + `
func present(box: consume Box) -> Int:
    if box.count > 0:
        return box.words[0]
    return 0
`,
		},
		{
			// An allocation of the frame's own is a second claim with a
			// lifetime of its own, which this proof does not track.
			name: "the frame allocates as well",
			source: aggregateParameterTransferBoxV1 + `
func present(box: consume Box) -> Int
uses alloc, mem:
    var mine: []i32 = core.make_i32(2)
    return box.count + mine[0]
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if aggregateConsumeSinkHolds(t, test.source, "present") {
				t.Fatal("predicate accepted a shape outside the carve-out")
			}
		})
	}
}

// The twenty-third slice let an enum be the aggregate. Until it, this proof
// only knew the struct: a set of named fields, one of them holding the owned
// allocation slice, all of them present at once. An enum holds one case at a
// time, so the allocation is reachable only through the arm that matched it,
// and the name it is reachable under is invented by that arm.
//
// That is the whole of the difference, and it splits into two obligations the
// tables below pin separately. The construction has to be narrow enough that
// there is exactly one place the allocation can be: one case carrying exactly
// one owned slice, filled from a local this scan already follows. And the
// `match` has to bind that payload under a name no other rule has claimed, so
// the read-only walk can hold the binding to the same element-read bar an
// aggregate field is held to.
//
// A `match` is control flow, so every program here is also judged by the rule
// the twentieth slice wrote: with control flow present the body is admitted
// only in the shape the PLIR cleanup-only verifier can follow too. That is why
// `payload[i]` is an acceptance row below and `payload.len` is a refusal.

// aggregateEnumStoreV1 is the enum every program here is about: one case
// carrying the allocation, one case carrying nothing.
const aggregateEnumStoreV1 = `
enum Buffer:
    case bytes([]u8)
    case empty
`

func checkPriorAggregateReleaseLifecycleAcceptsAnEnumPayload(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// examples/services/microservices/memory/slices/
			// memory_slice_enum_service.tetra reduced to its shape, and the
			// corpus row this slice exists for. Measured: this program
			// builds on both lanes and exits zero.
			name: "the payload read through the arm binding",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    raw[1] = 14
    raw[2] = 21
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        let total: Int = payload[0] + payload[1] + payload[2]
        if total == 42:
            return 0
        return total
    case Buffer.empty:
        return 99
`,
		},
		{
			// The arm may bind the payload and never read it. The binding
			// still has to be judged, because a name that reaches no read
			// here could reach one in a later statement.
			name: "the arm binding never read",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        return 0
    case Buffer.empty:
        return 99
`,
		},
		{
			// No `match` at all. The enum is built and dropped by the plan,
			// which is the flat case the fifteenth slice proved for a struct.
			name: "the enum built and never matched",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    return 0
`,
		},
		{
			// A default arm binds nothing, so there is no alias to judge.
			name: "a default arm beside the owned case",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        return payload[0] - 7
    case _:
        return 99
`,
		},
		{
			// The `match` may sit under a branch. The twentieth slice already
			// admitted nesting; this row only confirms the new arm does not
			// undo it.
			name: "the match nested in a branch",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    if raw.len == 3:
        match box:
        case Buffer.bytes(payload):
            return payload[0] - 7
        case Buffer.empty:
            return 98
    return 99
`,
		},
		{
			// The carrying case need not be written first. The scan finds it
			// by what it carries, not by its ordinal.
			name: "the owned case declared second",
			source: `
enum Buffer:
    case empty
    case bytes([]u8)
` + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.empty:
        return 99
    case Buffer.bytes(payload):
        return payload[0] - 7
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !aggregateControlFlowHolds(t, test.source) {
				t.Fatal("the predicate refused a shape this slice admits")
			}
		})
	}
}

// Each refusal below was measured against the compiler before it became a row:
// every one of these programs is still quarantined as `aggregate transfer` on
// the v2 lane, so nothing here is a refusal this table invented.
//
// One shape is missing on purpose. A store through the arm binding --
// `payload[0] = 9` -- never reaches any release proof: the checker refuses it
// first with "cannot assign to val 'payload'", because a match binding is not a
// variable. There is no program to put in this table for it.
func checkPriorAggregateReleaseLifecycleRefusesAWiderEnumPayload(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// Two cases carrying an allocation means two places the owner
			// could be, and the arm that did not match holds the other. This
			// scan follows one payload, so it follows none of these.
			name: "two cases carrying an allocation",
			source: `
enum Buffer:
    case first([]u8)
    case second([]u8)

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.first(raw)
    match box:
    case Buffer.first(payload):
        return payload[0] - 7
    case Buffer.second(other):
        return 99
`,
		},
		{
			// One case, two payloads: the arm binds two names and only one of
			// them is the owner. Telling them apart is a rule this scan does
			// not have.
			name: "one case carrying two allocations",
			source: `
enum Buffer:
    case pair([]u8, []u8)
    case empty

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    var two: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.pair(raw, two)
    match box:
    case Buffer.pair(a, b):
        return a[0] - 7
    case Buffer.empty:
        return 99
`,
		},
		{
			// A payload that merely contains an owned slice is a second
			// aggregate inside the first. The arm would bind the struct, not
			// the allocation, and the element read would be two hops deep.
			name: "a payload that only contains an allocation",
			source: `
struct Inner:
    bytes: []u8

enum Buffer:
    case wrapped(Inner)
    case empty

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let inner: Inner = Inner(bytes: raw)
    let box: Buffer = Buffer.wrapped(inner)
    match box:
    case Buffer.wrapped(w):
        return 0
    case Buffer.empty:
        return 99
`,
		},
		{
			// The payload has to come from a local this scan already follows.
			// An allocation made in the argument position is born and handed
			// over in one step, with no name to plan a release against.
			name: "the payload filled by a call",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    let box: Buffer = Buffer.bytes(core.make_u8(3))
    match box:
    case Buffer.bytes(payload):
        return payload[0]
    case Buffer.empty:
        return 99
`,
		},
		{
			// `payload.len` is a field read, which is wider than an element
			// read: it reaches the verifier as a path rooted at a name PLIR
			// cannot follow. With control flow present the narrow shape is
			// the only one admitted.
			name: "a wide read through the arm binding",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        return payload.len - 3
    case Buffer.empty:
        return 99
`,
		},
		{
			// Handing the binding to a callee moves the whole slice across a
			// call boundary. Whether the callee keeps it is a question the
			// aggregate scan answers for a struct field and not for an arm
			// binding, so the binding is refused outright.
			name: "the arm binding handed to a callee",
			source: aggregateEnumStoreV1 + `
func first(view: []u8) -> Int:
    return view[0]

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        return first(payload) - 7
    case Buffer.empty:
        return 99
`,
		},
		{
			// An arm on a case other than the carrying one may test, but not
			// bind: a name bound there is a payload of a different shape, and
			// this scan has no rule for it.
			name: "an arm that binds on another case",
			source: `
enum Buffer:
    case bytes([]u8)
    case n(Int)

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        return payload[0] - 7
    case Buffer.n(v):
        return v
`,
		},
		{
			// A second name for the payload is a second alias, and the plan
			// releases the owner once. The bare mention on the right of the
			// `let` is what the read-only walk refuses.
			name: "the arm binding aliased into a local",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        let alias: []u8 = payload
        return alias[0] - 7
    case Buffer.empty:
        return 99
`,
		},
		{
			// An explicit `drop` beside a planned release is the shape the
			// twentieth slice already refused for a struct, and an enum
			// changes nothing about it: the owner would be freed twice.
			name: "an explicit drop beside the match",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        drop(raw)
        return payload[0] - 7
    case Buffer.empty:
        return 99
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if aggregateControlFlowHolds(t, test.source) {
				t.Fatal("the predicate admitted a shape it cannot prove")
			}
		})
	}
}

// An enum that carries no allocation is not an aggregate at all, and this proof
// has nothing to say about it. Measured: the program below builds on both lanes
// anyway, because the owner beside the enum is an ordinary top-level owner and
// the cleanup-only proof is what carries it. The row is here so that boundary
// is written down rather than guessed at: the `match` arm binding `v` is not a
// payload this scan tracks, and the enum local is not one either.
func checkPriorAggregateReleaseLifecycleLeavesAPayloadFreeEnumToCleanupOnly(t *testing.T) {
	const source = `
enum Tag:
    case n(Int)
    case empty

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let t: Tag = Tag.n(3)
    match t:
    case Tag.n(v):
        return raw[0] + v - 10
    case Tag.empty:
        return 99
`
	if aggregateControlFlowHolds(t, source) {
		t.Fatal("the aggregate proof claimed a function with no aggregate")
	}
	if !cleanupOnlyHolds(t, source) {
		t.Fatal("no proof carries the owner, yet the program builds")
	}
}

// The aggregate escape is the one transfer the sibling proofs could not
// speak for: an allocation born in this frame, packed into a flat struct
// and handed back inside it. Every other aggregate proof rests on the
// allocation having been born somewhere else, so none of them could say
// what happens to a claim this frame created and then gave away.
//
// The tables below pin both halves of that claim. What is admitted is a
// frame whose every allocation leaves inside the returned literal, so the
// frame keeps no release at all; what is refused is every shape where the
// frame would still hold one, or where a second claimant could appear.
//
// `lib.core.surface.begin_frame` is the corpus site, and the first row of
// the acceptance table is that function with its scalars cut away.

// aggregateEscapeMainV1 gives every program below an entry point. None of
// these tests says anything about it.
const aggregateEscapeMainV1 = `
func main() -> Int:
    return 0
`

// aggregateEscapeBoxV1 is the returned aggregate: one owned allocation
// slice field, which is the shape a single return release descriptor can
// describe.
const aggregateEscapeBoxV1 = `
struct Box:
    bytes: []u8
`

// aggregateEscapeHolds asks the proof the way the seed asks it.
func aggregateEscapeHolds(t *testing.T, source, name string) bool {
	t.Helper()
	fn, checked := cleanupOnlyFuncDecl(
		t,
		source+aggregateEscapeMainV1,
		name,
	)
	sig, ok := checked.FuncSigs[fn.Name]
	if !ok {
		t.Fatalf("no signature for %q", fn.Name)
	}
	return functionHasCanonicalAggregateEscapeV1(
		fn.Decl,
		sig,
		checked.FuncSigs,
		checked.Types,
		fn.Module,
		fn.Imports,
	)
}

func checkPriorAggregateEscapeAdmitsTheAllocationItHandsOut(t *testing.T) {
	for _, test := range []struct {
		name   string
		target string
		source string
	}{
		{
			// lib.core.surface.begin_frame with its scalar fields
			// cut away: allocate, fill, pack, return. Measured:
			// this exact program builds and exits zero on both
			// lanes.
			name:   "an allocation bound to a local and packed out",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    return Box(bytes: raw)
`,
		},
		{
			// The scalar fields put back. They carry no claim, so
			// they are judged only on mentioning no allocation.
			name:   "a scalar field beside the owned one",
			target: "make_box",
			source: `
struct Box:
    bytes: []u8
    n: Int

func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    return Box(bytes: raw, n: 2)
`,
		},
		{
			// A borrowed slice parameter carries no claim in, and
			// cannot reach the owned field, so reading one is as
			// harmless as reading a scalar.
			name:   "a borrowed slice parameter read along the way",
			target: "sized",
			source: aggregateEscapeBoxV1 + `
func sized(xs: borrow []u8) -> Box
uses alloc, mem:
    let width: Int = xs[0] + 1
    var raw: []u8 = core.make_u8(width)
    raw[0] = xs[0]
    return Box(bytes: raw)
`,
		},
		{
			// An aggregate parameter holding nothing owned is a
			// plain value; begin_frame takes its Surface this way.
			name:   "a borrowed aggregate holding no allocation",
			target: "frame_of",
			source: `
struct Screen:
    width: Int
    height: Int

struct Box:
    bytes: []u8
    stride: Int

func frame_of(screen: borrow Screen) -> Box
uses alloc, mem:
    let stride: Int = screen.width * 4
    var raw: []u8 = core.make_u8(stride * screen.height)
    raw[0] = 0
    return Box(bytes: raw, stride: stride)
`,
		},
		{
			// lib.core.block.tree_init: clamp the argument, then
			// allocate on the path that always runs and hand the
			// result out at the one exit. The branch holds neither
			// the birth nor the exit, which is the whole condition.
			name:   "a guard before the allocation",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box(capacity: Int) -> Box
uses alloc, mem:
    var safe: Int = capacity
    if safe < 0:
        safe = 0
    var raw: []u8 = core.make_u8(safe)
    return Box(bytes: raw)
`,
		},
		{
			// An arm that fills the allocation moves nothing. The
			// owner is the same one on both edges out of the join.
			name:   "a branch filling the allocation",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box(flag: Bool) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    if flag:
        raw[0] = 42
    return Box(bytes: raw)
`,
		},
		{
			// The same for a loop, which is the ordinary way an
			// allocation gets filled before it is handed out.
			name:   "a loop filling the allocation",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    var index: Int = 0
    while index < 2:
        raw[index] = 1
        index = index + 1
    return Box(bytes: raw)
`,
		},
		{
			// A for range over something that is not the owner is
			// control flow the walk steps through, nothing more.
			name:   "a for range over a borrowed slice",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box(src: borrow []u8) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    var total: Int = 0
    for v in src:
        total = total + v
    raw[0] = total
    return Box(bytes: raw)
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !aggregateEscapeHolds(t, test.source, test.target) {
				t.Fatalf("aggregate escape refused")
			}
		})
	}
}

func checkPriorAggregateEscapeRefusesEverythingElse(t *testing.T) {
	for _, test := range []struct {
		name   string
		target string
		source string
	}{
		{
			// A second allocation stays behind, so the frame does
			// hold a release -- the one thing this proof says it
			// has none of.
			name:   "an allocation the return does not carry out",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    var scratch: []u8 = core.make_u8(2)
    scratch[0] = 1
    raw[0] = 42
    return Box(bytes: raw)
`,
		},
		{
			// The escape is recorded at exits, and a literal bound
			// to a local moves its owners one statement earlier
			// than that. This spelling stays quarantined.
			name:   "the literal bound to a local first",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    let box: Box = Box(bytes: raw)
    return box
`,
		},
		{
			// Two exits handing out two different allocations is
			// what the nested guard is for. The accounting is
			// flow-insensitive, so it sees two births and two
			// escapes and balances, while at run time each path
			// leaks whichever one it did not carry.
			name:   "two exits each handing out its own allocation",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box(flag: Bool) -> Box
uses alloc, mem:
    var a: []u8 = core.make_u8(2)
    var b: []u8 = core.make_u8(4)
    if flag:
        return Box(bytes: a)
    return Box(bytes: b)
`,
		},
		{
			// The same two exits over one allocation. The escaped
			// bookkeeping refuses this one as well, by seeing the
			// second hand-off of a value already handed out.
			name:   "an exit inside a branch",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box(flag: Bool) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    if flag:
        return Box(bytes: raw)
    return Box(bytes: raw)
`,
		},
		{
			// A birth inside a loop happens once per iteration and
			// leaves every allocation but the last with nothing
			// that ends it. Measured: a local born in an arm or a
			// body is out of scope after it ("identifier 'raw' is
			// out of scope"), so no such birth can reach the exit,
			// and the escaped bookkeeping refuses this shape too.
			name:   "a birth inside a loop",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    var index: Int = 0
    while index < 2:
        var scratch: []u8 = core.make_u8(2)
        index = index + 1
    return Box(bytes: raw)
`,
		},
		{
			// Iterating the owner hands the loop a view of it, and
			// what that view may do is a separate argument from
			// the one this proof makes.
			name:   "a for range over the born allocation",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    var total: Int = 0
    for v in raw:
        total = total + v
    return Box(bytes: raw)
`,
		},
		{
			// A frame that releases and transfers the same
			// allocation is two claimants on one owner.
			name:   "a drop of a second allocation",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var scratch: []u8 = core.make_u8(2)
    drop(scratch)
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    return Box(bytes: raw)
`,
		},
		{
			// An owned slice parameter arrives with a claim this
			// frame would have to answer for. That is the
			// parameter transfer proof's shape, not this one.
			name:   "an owned slice parameter",
			target: "wrap",
			source: aggregateEscapeBoxV1 + `
func wrap(xs: []u8) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = xs[0]
    return Box(bytes: raw)
`,
		},
		{
			// An aggregate carrying owned slices arrives whole and
			// is a different proof again.
			name:   "an aggregate parameter carrying an allocation",
			target: "rebox",
			source: aggregateEscapeBoxV1 + `
func rebox(other: borrow Box) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = other.bytes[0]
    return Box(bytes: raw)
`,
		},
		{
			// A signature carries one return release descriptor,
			// so a frame handing back two allocations inside one
			// value has nothing to name the second with.
			name:   "two owned fields in the returned struct",
			target: "make_pair",
			source: `
struct Pair:
    left: []u8
    right: []u8

func make_pair() -> Pair
uses alloc, mem:
    var a: []u8 = core.make_u8(2)
    var b: []u8 = core.make_u8(2)
    a[0] = 1
    b[0] = 2
    return Pair(left: a, right: b)
`,
		},
		{
			// Every born local has exactly one use that moves it:
			// the field it fills. A read leaves a second mention
			// the escape cannot account for.
			name:   "the born allocation read before it leaves",
			target: "make_box",
			source: `
struct Box:
    bytes: []u8
    n: Int

func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    let first: Int = raw[0]
    return Box(bytes: raw, n: first)
`,
		},
		{
			// A builtin allocation written straight into the field
			// has no local to name it, and the cleanup plan records
			// the escape by retiring the owner a field names.
			// Measured: this program fails lowering with
			// "unplanned release birth".
			name:   "a builtin allocation in the field position",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    return Box(bytes: core.make_u8(2))
`,
		},
		{
			// A transferring helper in the field position is the
			// same gap, and fails lowering with the aggregate
			// transfer quarantine itself.
			name:   "a transferring helper in the field position",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_raw() -> []u8
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    return raw

func make_box() -> Box
uses alloc, mem:
    return Box(bytes: make_raw())
`,
		},
		{
			// Nothing was born here, so there is no claim to hand
			// over and no reason for this carve-out to speak.
			name:   "a struct built out of scalars only",
			target: "span_of",
			source: `
struct Span:
    lo: Int
    hi: Int

func span_of(width: Int) -> Span:
    return Span(lo: 0, hi: width)
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if aggregateEscapeHolds(t, test.source, test.target) {
				t.Fatalf("aggregate escape admitted")
			}
		})
	}
}

// The seed and the checker have to agree, because the seed decides what the
// signature advertises and the checker decides whether the body may be
// lowered. A frame admitted by the checker whose signature advertises no
// claim is the one shape that must never exist: its callers cannot adopt
// what it hands out, so they stay quarantined and the build fails with no
// diagnostic naming the cause.
func checkPriorAggregateEscapeQuarantineFollowsTheSeededDescriptor(t *testing.T) {
	for _, test := range []struct {
		name   string
		target string
		source string
		want   bool
	}{
		{
			name:   "the admitted producer advertises its claim",
			target: "make_box",
			want:   true,
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    return Box(bytes: raw)
`,
		},
		{
			name:   "a returned local advertises its leaves",
			target: "make_box",
			want:   true,
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    let box: Box = Box(bytes: raw)
    return box
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			fn, checked := cleanupOnlyFuncDecl(
				t,
				test.source+aggregateEscapeMainV1,
				test.target,
			)
			sig, ok := checked.FuncSigs[fn.Name]
			if !ok {
				t.Fatalf("no signature for %q", fn.Name)
			}
			if got := sig.ReturnReleaseDescriptor != nil; got != test.want {
				t.Fatalf("return release descriptor present = %v, want %v",
					got, test.want)
			}
			cleared := functionCanUseReleaseDataflowV1(
				fn.Decl,
				sig,
				checked.FuncSigs,
				checked.Types,
				fn.Module,
				fn.Imports,
				false,
			)
			if cleared != test.want {
				t.Fatalf("quarantine cleared = %v, want %v",
					cleared, test.want)
			}
		})
	}
}
