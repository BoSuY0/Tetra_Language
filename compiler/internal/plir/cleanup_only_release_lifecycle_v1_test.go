package plir

import (
	"strings"
	"testing"
)

// The cleanup-only proof is the first one that does not start from a drop
// operation, because the functions it speaks for have none. What it reads
// instead is the cleanup plan, and the claim it makes is a comparison: the
// exits the plan says it covers and the exits the CFG actually holds are two
// lists of the same strings.
//
// These pin both halves. The first is that the comparison succeeds on the
// shapes the slice exists for. The rest damage one entry of one list at a time
// and check that the proof notices -- which is the only way to know the
// comparison is load-bearing rather than vacuous.

// cleanupOnlyBranchProgram is one owner, one branch, one exit: the smallest
// program the previous twelve slices all refused.
const cleanupOnlyBranchProgram = `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    if flag:
        total = total + xs[0]
    return total - 7
`

// cleanupOnlyTwoExitProgram returns from both arms, so the plan holds two
// actions for the one owner and the exit list has two entries.
const cleanupOnlyTwoExitProgram = `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    if flag:
        return xs[0] - 7
    return 1
`

// cleanupOnlyIteratedProgram reads the owner through a range loop, which is
// the one way a value other than the owner comes to carry the owner's path.
const cleanupOnlyIteratedProgram = `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    for v in xs:
        total = total + v
    return total - 7
`

// cleanupOnlyCallProgram hands the owner to a callee that borrows it, which is
// the shape the fourteenth slice admits and every earlier proof refuses.
const cleanupOnlyCallProgram = `
func total_of(xs: []u8) -> Int:
    return xs[0] + xs[1]

func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    xs[1] = 7
    var total: Int = 0
    if flag:
        total = total_of(xs)
    return total - 14
`

// cleanupOnlyEarlyExitProgram returns before it allocates, which is what a
// function that validates its arguments first looks like. The early exit is an
// exit with no owner alive at it, and the plan rightly holds no action there.
const cleanupOnlyEarlyExitProgram = `
func main() -> Int
uses alloc, mem:
    var flag: Bool = false
    if flag:
        return 1
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    return xs[0] - 7
`

// cleanupOnlyFunction builds one program and hands back its main, which every
// test below then damages in its own way.
func cleanupOnlyFunction(t *testing.T, source string) Function {
	t.Helper()
	return findFunction(t, blockLocalProgram(t, source), "main")
}

// cleanupOnlyWantError runs the proof and insists on a specific refusal.
func cleanupOnlyWantError(t *testing.T, fn Function, want string) {
	t.Helper()
	err := verifyCanonicalCleanupOnlyReleaseLifecycleV1(fn)
	if err == nil {
		t.Fatalf("proof accepted the function, want %q", want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %q, want it to contain %q", err, want)
	}
}

// The proof has to accept the shapes it exists for, or every rejection below
// would pass for the wrong reason.
func TestCleanupOnlyProofAcceptsAPlannedRelease(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{"one branch and one exit", cleanupOnlyBranchProgram},
		{"two exits", cleanupOnlyTwoExitProgram},
		{"an iterated owner", cleanupOnlyIteratedProgram},
		{"a call that borrows the owner", cleanupOnlyCallProgram},
		{"an exit above the birth", cleanupOnlyEarlyExitProgram},
	} {
		t.Run(test.name, func(t *testing.T) {
			fn := cleanupOnlyFunction(t, test.source)
			if err := verifyCanonicalCleanupOnlyReleaseLifecycleV1(fn); err != nil {
				t.Fatalf("verifyCanonicalCleanupOnlyReleaseLifecycleV1 = %v, want nil", err)
			}
			if !ReleaseLifecycleHasCanonicalCleanupOnlyReleaseV1(fn) {
				t.Fatal("the exported predicate disagrees with the proof")
			}
		})
	}
}

// None of the four proofs that start from a drop may claim this shape. If one
// of them did, the lowering would relax its linearity rule on the strength of
// an argument that was never made about this function.
func TestCleanupOnlyShapeIsClaimedByNoOtherProof(t *testing.T) {
	fn := cleanupOnlyFunction(t, cleanupOnlyTwoExitProgram)
	for _, test := range []struct {
		name  string
		proof func(Function) error
	}{
		{"closed raw Memory", verifyClosedMemoryRawReleaseLifecycleV1},
		{"loop-local", verifyCanonicalLoopLocalAllocationDropLifecycle},
		{"block-local", verifyCanonicalBlockLocalReleaseLifecycleV1},
		{"branch diamond", verifyCanonicalBranchDiamondReleaseLifecycleV1},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := test.proof(fn); err == nil {
				t.Fatal("proof accepted a function with no release operation")
			}
		})
	}
}

// The comparison is per exit, so losing one action loses one exit's release.
// The program leaks on the path that action stood for, and nothing about the
// other path changes -- which is exactly why counting actions would not catch
// it and matching them by position does.
func TestCleanupOnlyProofRejectsAnUncoveredExit(t *testing.T) {
	fn := cleanupOnlyFunction(t, cleanupOnlyTwoExitProgram)
	if len(fn.CleanupPlan) != 2 {
		t.Fatalf(
			"cleanup plan holds %d actions, want one per exit",
			len(fn.CleanupPlan),
		)
	}
	dropped := fn.CleanupPlan[1].Source
	fn.CleanupPlan = fn.CleanupPlan[:1]
	cleanupOnlyWantError(t, fn, "leaks at "+quoted(dropped))
}

// Two actions at one exit free one allocation twice.
func TestCleanupOnlyProofRejectsADoubleFree(t *testing.T) {
	fn := cleanupOnlyFunction(t, cleanupOnlyBranchProgram)
	fn.CleanupPlan = append(fn.CleanupPlan, fn.CleanupPlan[0])
	cleanupOnlyWantError(t, fn, "is freed twice at")
}

// An action whose source is not an exit is an action at an edge this proof
// never examined. The block edge a loop-born owner leaves through is the
// shape that reaches here in practice, and it is refused rather than assumed
// equivalent to an exit.
func TestCleanupOnlyProofRejectsAnActionAtABlockEdge(t *testing.T) {
	for _, source := range []string{
		// The block edge a loop-born owner leaves through.
		"block@line 6:5",
		// The edge a `try` leaves on. This is how a call that can unwind is
		// refused: the plan records the unwind as an edge of its own, and the
		// exit list names only `return` and `throw`.
		"try_error@line 6:5",
	} {
		t.Run(source, func(t *testing.T) {
			fn := cleanupOnlyFunction(t, cleanupOnlyBranchProgram)
			fn.CleanupPlan[0].Source = source
			cleanupOnlyWantError(t, fn, "which is not an exit")
		})
	}
}

// A defer runs a statement of the user's at a scope edge. Whatever it does, it
// is not the owned release this proof accounts for, and an unbound or
// differently kinded action fails closed.
func TestCleanupOnlyProofRejectsAForeignCleanupAction(t *testing.T) {
	for _, test := range []struct {
		name   string
		damage func(*CleanupAction)
		want   string
	}{
		{
			name:   "a deferred statement",
			damage: func(a *CleanupAction) { a.Kind = cleanupKindDefer },
			want:   "has a defer action",
		},
		{
			name:   "an island scope",
			damage: func(a *CleanupAction) { a.Kind = cleanupKindIslandScope },
			want:   "has a island_scope action",
		},
		{
			name:   "an action bound to nothing",
			damage: func(a *CleanupAction) { a.ReleaseBindingID = "" },
			want:   "has an unbound owned_value action",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			fn := cleanupOnlyFunction(t, cleanupOnlyBranchProgram)
			test.damage(&fn.CleanupPlan[0])
			cleanupOnlyWantError(t, fn, test.want)
		})
	}
}

// The whole argument is that the plan is the only claimant. One release
// operation makes that false, and the proof does not try to arbitrate between
// the two -- the four proofs that start from a drop are the ones that speak
// for a function with one.
func TestCleanupOnlyProofRejectsAHandWrittenRelease(t *testing.T) {
	for _, role := range []ReleaseUseRole{
		ReleaseUseDrop,
		ReleaseUseConsume,
		ReleaseUseTransfer,
	} {
		t.Run(string(role), func(t *testing.T) {
			fn := cleanupOnlyFunction(t, cleanupOnlyBranchProgram)
			binding := fn.ReleaseBindings[0].ID
			for index := range fn.Ops {
				if fn.Ops[index].Kind != OpReturn {
					continue
				}
				fn.Ops[index].ReleaseUses = []ReleaseUseV1{
					{Role: role, BindingID: binding},
				}
				break
			}
			cleanupOnlyWantError(t, fn, "is retired by "+string(role))
		})
	}
}

// A call through a function value is the one call shape this proof refuses,
// and the reason is not that it can leave the frame -- it cannot, the checker
// sees to that -- but that its callee is not named on the operation. The
// cleanup plan reads a callee's parameter ownership to decide whether an
// argument was consumed, and a callee it cannot name is one whose `consume` it
// cannot have seen.
//
// The dispatch is written in by hand because no program reaches this check: the
// semantics carve-out refuses an indirect call first, so PLIR never
// materializes a release lifecycle for one. That makes the check unreachable
// through a source program and load-bearing all the same -- it is the PLIR half
// of a boundary the two gates are required to agree on.
func TestCleanupOnlyProofRejectsAnIndirectCall(t *testing.T) {
	fn := cleanupOnlyFunction(t, cleanupOnlyCallProgram)
	damaged := false
	for index := range fn.Ops {
		if fn.Ops[index].Kind != OpCall {
			continue
		}
		fn.Ops[index].CallDispatch = CallDispatchIndirect
		damaged = true
		break
	}
	if !damaged {
		t.Fatal("no call operation to damage")
	}
	cleanupOnlyWantError(t, fn, "is taken by call")
}

// A call that writes the owner's own name has replaced the allocation the
// birth made, and the action the plan holds at each exit would then free a
// buffer nothing in this proof accounted for.
func TestCleanupOnlyProofRejectsACallThatRebindsTheOwner(t *testing.T) {
	fn := cleanupOnlyFunction(t, cleanupOnlyCallProgram)
	owner := fn.ReleaseBindings[0].ValueID
	damaged := false
	for index := range fn.Ops {
		if fn.Ops[index].Kind != OpCall {
			continue
		}
		fn.Ops[index].Outputs = append(fn.Ops[index].Outputs, owner)
		damaged = true
		break
	}
	if !damaged {
		t.Fatal("no call operation to damage")
	}
	cleanupOnlyWantError(t, fn, "is taken by call")
}

// An action above the birth frees a buffer that does not exist yet. The
// coverage rule reads operation order to decide which exits an owner is alive
// at, so the same order has to refuse a release placed before it.
func TestCleanupOnlyProofRejectsAReleaseBeforeTheBirth(t *testing.T) {
	fn := cleanupOnlyFunction(t, cleanupOnlyEarlyExitProgram)
	if len(fn.CleanupPlan) != 1 {
		t.Fatalf(
			"cleanup plan holds %d actions, want one for the live exit",
			len(fn.CleanupPlan),
		)
	}
	early := ""
	for _, op := range fn.Ops {
		if op.Kind == OpReturn {
			early = string(op.Kind) + "@" + op.Source
			break
		}
	}
	if early == "" || early == fn.CleanupPlan[0].Source {
		t.Fatalf("no exit above the birth, first exit %q", early)
	}
	fn.CleanupPlan[0].Source = early
	cleanupOnlyWantError(t, fn, "which precedes its birth")
}

// Two exits at one position would make the two lists the same length while
// describing different things, so the exit list refuses to hold a duplicate.
func TestCleanupOnlyProofRejectsTwoExitsAtOneSource(t *testing.T) {
	fn := cleanupOnlyFunction(t, cleanupOnlyTwoExitProgram)
	source := ""
	for index := range fn.Ops {
		if fn.Ops[index].Kind != OpReturn {
			continue
		}
		if source == "" {
			source = fn.Ops[index].Source
			continue
		}
		fn.Ops[index].Source = source
	}
	cleanupOnlyWantError(t, fn, "has two exits at")
}

// The owner is held still between its birth and the exits. An operation that
// reaches it by path may read or write one element and nothing else: an
// element of an owner is a scalar, so what it obtains is a copy.
func TestCleanupOnlyProofRejectsAnOwnerTakenWhole(t *testing.T) {
	fn := cleanupOnlyFunction(t, cleanupOnlyBranchProgram)
	for index := range fn.Ops {
		if fn.Ops[index].Kind != OpIndexStore {
			continue
		}
		// One operand instead of the element base and its index: the
		// operation now names the buffer itself.
		fn.Ops[index].Inputs = fn.Ops[index].Inputs[:1]
		break
	}
	cleanupOnlyWantError(t, fn, "is taken by index_store")
}

// A value reaches the owner by provenance rather than by path, and the one
// shape admitted is the immutable non-escaping view a range loop borrows.
// Each of these is that view with one attribute changed.
func TestCleanupOnlyProofRejectsAnAliasThatIsNotABorrowedView(t *testing.T) {
	for _, test := range []struct {
		name   string
		damage func(*Value)
	}{
		{"a mutable borrow", func(v *Value) { v.Borrow = BorrowMut }},
		{"an escaping view", func(v *Value) { v.Escape = EscapeReturn }},
		{"a value that is not a view", func(v *Value) { v.Kind = ValueLocal }},
	} {
		t.Run(test.name, func(t *testing.T) {
			fn := cleanupOnlyFunction(t, cleanupOnlyIteratedProgram)
			owner := fn.ReleaseBindings[0].ValueID
			damaged := false
			for index := range fn.Values {
				value := &fn.Values[index]
				if value.ID == owner || value.Kind != ValueView ||
					!releaseOperationValueMatches(owner, value.Lifetime.Owner) {
					continue
				}
				test.damage(value)
				damaged = true
				break
			}
			if !damaged {
				t.Fatal("no borrowed view of the owner to damage")
			}
			cleanupOnlyWantError(t, fn, "is aliased by")
		})
	}
}

// A stand-in operation stands for a region whose edges the CFG does not draw,
// and the exit list is read off those edges.
func TestCleanupOnlyProofRejectsUnmaterializedControlFlow(t *testing.T) {
	fn := cleanupOnlyFunction(t, cleanupOnlyBranchProgram)
	for index := range fn.Ops {
		if fn.Ops[index].Kind != OpGuard {
			continue
		}
		fn.Ops[index].Kind = OpControlFlowBoundary
		break
	}
	cleanupOnlyWantError(t, fn, "unmaterialized control flow")
}

// quoted is the %q of one string, written out so the expectations above read
// as the text the proof emits.
func quoted(value string) string {
	return "\"" + value + "\""
}

// cleanupOnlyAggregateProgram is the twentieth slice's shape: the owner is put
// into a struct field, and every later reading of it goes through that field.
// Two loops and a branch stand between the birth and the exits, which is what
// brings this function to the cleanup-only proof rather than the straight-line
// one.
const cleanupOnlyAggregateProgram = `
struct Window:
    bytes: []u8

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    var i: Int = 0
    while i < 4:
        raw[i] = i + 9
        i = i + 1
    let window: Window = Window(bytes: raw)
    var total: Int = 0
    var j: Int = 0
    while j < 4:
        total = total + window.bytes[j]
        j = j + 1
    if total == 42:
        return 0
    return total
`

// cleanupOnlyAggregateElementLoad finds the operation that reads one element
// through the struct field, which is the only mention of the struct the proof
// admits. Every damage test below works on it.
func cleanupOnlyAggregateElementLoad(t *testing.T, fn Function) int {
	t.Helper()
	for index, op := range fn.Ops {
		if op.Kind == OpIndexLoad && len(op.Inputs) == 2 &&
			op.Inputs[0] == "window.bytes" {
			return index
		}
	}
	t.Fatal("no element load through the struct field")
	return 0
}

// Putting an owner into a struct field creates no second claim on it: the
// checker binds field and local as one ownership alias, so the plan still
// holds one binding and still retires it once per exit. The proof accepts it.
func TestCleanupOnlyProofAcceptsAnAggregateAlias(t *testing.T) {
	fn := cleanupOnlyFunction(t, cleanupOnlyAggregateProgram)
	if err := verifyCanonicalCleanupOnlyReleaseLifecycleV1(fn); err != nil {
		t.Fatalf("proof refused the aggregate alias: %v", err)
	}
}

// What the construction could do, and what the proof therefore checks, is give
// the program a second path to the allocation. Each damage below is one such
// path, and each must be refused at the construction.
func TestCleanupOnlyProofRejectsAWiderAggregateUse(t *testing.T) {
	for _, test := range []struct {
		name   string
		damage func(*testing.T, *Function)
	}{
		{
			// The struct taken whole rather than read through one field.
			name: "the struct is taken whole",
			damage: func(t *testing.T, fn *Function) {
				at := cleanupOnlyAggregateElementLoad(t, *fn)
				fn.Ops[at].Inputs[0] = "window"
			},
		},
		{
			// A store through the field rather than a load out of it.
			name: "the struct field is written",
			damage: func(t *testing.T, fn *Function) {
				at := cleanupOnlyAggregateElementLoad(t, *fn)
				fn.Ops[at].Kind = OpIndexStore
			},
		},
		{
			// The field handed to a call, which could keep it.
			name: "the struct field is handed to a call",
			damage: func(t *testing.T, fn *Function) {
				at := cleanupOnlyAggregateElementLoad(t, *fn)
				fn.Ops[at].Kind = OpCall
			},
		},
		{
			// A write whose output is a path under the struct.
			name: "the struct is an output",
			damage: func(t *testing.T, fn *Function) {
				at := cleanupOnlyAggregateElementLoad(t, *fn)
				fn.Ops[at].Outputs = []string{"window.bytes"}
			},
		},
		{
			// An aggregate operation that assigns a field after the fact
			// is not a construction, and is never the admitted shape.
			name: "the aggregate operation is a field assignment",
			damage: func(t *testing.T, fn *Function) {
				for index, op := range fn.Ops {
					if op.Kind == OpAggregate {
						fn.Ops[index].Note = "aggregate field assignment"
						return
					}
				}
				t.Fatal("no aggregate operation")
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			fn := cleanupOnlyFunction(t, cleanupOnlyAggregateProgram)
			test.damage(t, &fn)
			cleanupOnlyWantError(t, fn, "is taken by aggregate")
		})
	}
}

// cleanupOnlyOptionalProgram is the twenty-first slice's shape: the owner is
// put into an optional struct field, and the only reading of it goes through
// the local an `if let` binds. The unwrap lowers to a guard carrying the field
// path, and the binding itself appears on no operation at all -- which is why
// admitting that guard costs the extra obligation this file's rule adds.
const cleanupOnlyOptionalProgram = `
struct Buffer:
    bytes: []u8?

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 10
    raw[1] = 11
    raw[2] = 21
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        let total: Int = payload[0] + payload[1] + payload[2]
        if total == 42:
            return 0
        return total
    return 99
`

// cleanupOnlyOptionalUnwrapGuard finds the guard the `if let` lowered to. It
// is the operation the slice admits, and the one every damage below works on.
func cleanupOnlyOptionalUnwrapGuard(t *testing.T, fn Function) int {
	t.Helper()
	for index, op := range fn.Ops {
		if op.Kind == OpGuard && len(op.Inputs) == 1 &&
			op.Inputs[0] == "box.bytes" {
			return index
		}
	}
	t.Fatal("no unwrap guard over the optional field")
	return 0
}

// cleanupOnlyOptionalPayloadLoad finds one element read through the local the
// unwrap bound. That local is on no operation's outputs, so this load is the
// only place the verifier can see it at all.
func cleanupOnlyOptionalPayloadLoad(t *testing.T, fn Function) int {
	t.Helper()
	for index, op := range fn.Ops {
		if op.Kind == OpIndexLoad && len(op.Inputs) == 2 &&
			op.Inputs[0] == "payload" {
			return index
		}
	}
	t.Fatal("no element load through the payload binding")
	return 0
}

// Reading the allocation through an optional field costs one guard on the
// field path. The allocation is the same one, under the same single binding,
// retired by the same plan; the proof accepts it.
func TestCleanupOnlyProofAcceptsAnOptionalUnwrap(t *testing.T) {
	fn := cleanupOnlyFunction(t, cleanupOnlyOptionalProgram)
	if err := verifyCanonicalCleanupOnlyReleaseLifecycleV1(fn); err != nil {
		t.Fatalf("proof refused the optional unwrap: %v", err)
	}
}

// The guard is admitted only in the exact shape the unwrap produces. Anything
// else carrying the field path is a use of the struct the proof has made no
// argument about.
func TestCleanupOnlyProofRejectsAWiderUnwrapGuard(t *testing.T) {
	for _, test := range []struct {
		name   string
		damage func(*testing.T, *Function)
	}{
		{
			// A guard steered by the field *and* something else is not the
			// unwrap; the second input is a value the proof has not seen.
			name: "the guard takes a second input",
			damage: func(t *testing.T, fn *Function) {
				at := cleanupOnlyOptionalUnwrapGuard(t, *fn)
				fn.Ops[at].Inputs = append(fn.Ops[at].Inputs, "raw")
			},
		},
		{
			// The unwrap produces nothing on the operation. One that does
			// is writing somewhere this proof cannot follow.
			name: "the guard produces an output",
			damage: func(t *testing.T, fn *Function) {
				at := cleanupOnlyOptionalUnwrapGuard(t, *fn)
				fn.Ops[at].Outputs = []string{"other"}
			},
		},
		{
			// The note is what tells an unwrap from a guard that merely
			// mentions the field in a condition of its own, which reaches
			// the verifier as source text rather than as a path.
			name: "the guard note is a condition",
			damage: func(t *testing.T, fn *Function) {
				at := cleanupOnlyOptionalUnwrapGuard(t, *fn)
				fn.Ops[at].Note = "box.bytes != none"
			},
		},
		{
			// The same path in any other operation is the struct being
			// taken, which is what the rule refused before this slice.
			name: "another operation takes the field",
			damage: func(t *testing.T, fn *Function) {
				at := cleanupOnlyOptionalUnwrapGuard(t, *fn)
				fn.Ops[at].Kind = OpCall
			},
		},
		{
			// A guard whose input is the struct itself rather than one
			// field of it: the whole aggregate, not an unwrap.
			name: "the guard takes the struct whole",
			damage: func(t *testing.T, fn *Function) {
				at := cleanupOnlyOptionalUnwrapGuard(t, *fn)
				fn.Ops[at].Inputs[0] = "box"
				fn.Ops[at].Note = "box"
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			fn := cleanupOnlyFunction(t, cleanupOnlyOptionalProgram)
			test.damage(t, &fn)
			cleanupOnlyWantError(t, fn, "is taken by aggregate")
		})
	}
}

// Admitting the guard admits a name the verifier cannot see: the local the arm
// binds is on no operation. What closes it is holding every local of the
// owner's own slice type to the element-read-only rule, which is a superset of
// the bindings an unwrap can produce. These damages are what that buys.
func TestCleanupOnlyProofRejectsAWiderPayloadUse(t *testing.T) {
	for _, test := range []struct {
		name   string
		damage func(*testing.T, *Function)
	}{
		{
			// The binding handed to a call, which could keep or free it.
			name: "the payload is handed to a call",
			damage: func(t *testing.T, fn *Function) {
				at := cleanupOnlyOptionalPayloadLoad(t, *fn)
				fn.Ops[at].Kind = OpCall
			},
		},
		{
			// A store through the binding rather than a load out of it.
			name: "the payload is written through",
			damage: func(t *testing.T, fn *Function) {
				at := cleanupOnlyOptionalPayloadLoad(t, *fn)
				fn.Ops[at].Kind = OpIndexStore
			},
		},
		{
			// A write whose output is a path under the binding.
			name: "the payload is an output",
			damage: func(t *testing.T, fn *Function) {
				at := cleanupOnlyOptionalPayloadLoad(t, *fn)
				fn.Ops[at].Outputs = []string{"payload.bytes"}
			},
		},
		{
			// The binding read as something other than an element: a bare
			// path under it, which is `payload.len` in the source.
			name: "the payload is read wider than an element",
			damage: func(t *testing.T, fn *Function) {
				at := cleanupOnlyOptionalPayloadLoad(t, *fn)
				fn.Ops[at].Inputs = []string{"payload.len"}
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			fn := cleanupOnlyFunction(t, cleanupOnlyOptionalProgram)
			test.damage(t, &fn)
			cleanupOnlyWantError(t, fn, "is taken by aggregate")
		})
	}
}

// cleanupOnlyCarrierProgram is the twenty-second slice's shape: the struct is
// built by a call, put into an optional, and opened again with `if let`.
//
// The measurement this file exists to pin is what PLIR can see of that. The
// owner's path is named for the last time as the argument of the packing call;
// the struct, the carrier and the unwrapped local are separate locals with
// paths of their own, so no operation after the call mentions the owner and
// no value's lifetime is rooted at it. The carrier's assign and the unwrap's
// guard are therefore not admitted by any rule here -- they are never reached,
// because neither names the owner.
//
// That is why the semantics half is the load-bearing one for this shape: it
// holds the struct, the carrier and the binding to field reads and to callees
// that do not consume them, and PLIR proves only what it can see, which is
// that the plan retires the one allocation once at every exit.
const cleanupOnlyCarrierProgram = `
struct Box:
    value: []u8

func wrap(value: []u8) -> Box:
    return Box(value: value)

func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    let box: Box = wrap(xs)
    let maybe: Box? = box
    if let returned = maybe:
        if returned.value[0] == 7:
            return 0
        return 1
    return 99
`

// The proof accepts the carried struct, and the three claims above are each
// asserted rather than assumed.
func TestCleanupOnlyProofAcceptsACarriedAggregate(t *testing.T) {
	fn := cleanupOnlyFunction(t, cleanupOnlyCarrierProgram)
	if err := verifyCanonicalCleanupOnlyReleaseLifecycleV1(fn); err != nil {
		t.Fatalf("proof refused the carried struct: %v", err)
	}

	// The last operation naming the owner is the packing call, and it is a
	// direct one that does not rebind the name -- the two conditions
	// canonicalCleanupOnlyOwnerCallV1 asks of it.
	owner := "alloc_intent:xs"
	last := -1
	for index, op := range fn.Ops {
		if releaseOperationValuesContain(owner, op.Inputs) ||
			releaseOperationValuesContain(owner, op.Outputs) {
			last = index
		}
	}
	if last < 0 {
		t.Fatal("no operation names the owner at all")
	}
	if fn.Ops[last].Kind != OpCall {
		t.Fatalf(
			"last owner use is %s at %q, want the packing call",
			fn.Ops[last].Kind,
			fn.Ops[last].ID,
		)
	}
	if !canonicalCleanupOnlyOwnerCallV1(fn.Ops[last], owner) {
		t.Fatalf("the packing call at %q is not the borrowing shape",
			fn.Ops[last].ID)
	}

	// Neither the carrier's assign nor the unwrap's guard names the owner,
	// so neither is judged here. Their soundness is the semantics half's.
	for _, op := range fn.Ops {
		if op.Kind != OpAssign && op.Kind != OpGuard {
			continue
		}
		if releaseOperationValuesContain(owner, op.Inputs) ||
			releaseOperationValuesContain(owner, op.Outputs) {
			t.Fatalf("%s at %q names the owner", op.Kind, op.ID)
		}
	}

	// And the element read through the unwrapped local is a real load with
	// the binding's own path, not a guard carrying source text.
	found := false
	for _, op := range fn.Ops {
		if op.Kind == OpIndexLoad && len(op.Inputs) == 2 &&
			op.Inputs[0] == "returned.value" {
			found = true
		}
	}
	if !found {
		t.Fatal("no element load through the unwrapped local")
	}
}

// The plan is what frees the allocation, so it has to cover every exit of the
// carried shape -- three returns, one per path out of the frame.
func TestCleanupOnlyCarrierPlanCoversEveryExit(t *testing.T) {
	fn := cleanupOnlyFunction(t, cleanupOnlyCarrierProgram)
	exits, err := canonicalCleanupOnlyExitsV1(fn)
	if err != nil {
		t.Fatalf("exits: %v", err)
	}
	if len(exits) != 3 {
		t.Fatalf("exits = %d, want the three returns", len(exits))
	}
	if len(fn.CleanupPlan) != len(exits) {
		t.Fatalf(
			"cleanup plan holds %d actions for %d exits",
			len(fn.CleanupPlan),
			len(exits),
		)
	}
	for _, action := range fn.CleanupPlan {
		if action.OwnerPath != "xs" {
			t.Fatalf("cleanup action frees %q, want the owner",
				action.OwnerPath)
		}
	}
}

// cleanupOnlyEnumProgram is the twenty-third slice's shape: the owner is
// handed to an enum construction, and the only way back to it is the `match`
// arm that binds its payload.
const cleanupOnlyEnumProgram = `
enum Buffer:
    case bytes([]u8)
    case empty

func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    xs[1] = 7
    let box: Buffer = Buffer.bytes(xs)
    match box:
    case Buffer.bytes(payload):
        return payload[0] + payload[1] - 14
    case Buffer.empty:
        return 99
`

// What this test is for: the enum half of the proof lives entirely in
// semantics, and the reason is measurable here. PLIR sees the construction as
// an opaque call and the arm binding as a name out of nowhere -- it can follow
// neither back to the owner. So every claim about where the allocation went
// after `Buffer.bytes(xs)` is the semantics scan's, and this test pins the
// three facts that make that division correct.
func TestCleanupOnlyProofAcceptsAnEnumPayload(t *testing.T) {
	fn := cleanupOnlyFunction(t, cleanupOnlyEnumProgram)
	if err := verifyCanonicalCleanupOnlyReleaseLifecycleV1(fn); err != nil {
		t.Fatalf("proof refused the enum payload: %v", err)
	}

	// First: the last operation naming the owner is the enum construction,
	// and it is the borrowing shape -- a direct call that does not rebind the
	// name, which is all canonicalCleanupOnlyOwnerCallV1 asks of it.
	owner := "alloc_intent:xs"
	last := -1
	for index, op := range fn.Ops {
		if releaseOperationValuesContain(owner, op.Inputs) ||
			releaseOperationValuesContain(owner, op.Outputs) {
			last = index
		}
	}
	if last < 0 {
		t.Fatal("no operation names the owner at all")
	}
	construction := fn.Ops[last]
	if construction.Kind != OpCall {
		t.Fatalf(
			"last owner use is %s at %q, want the enum construction",
			construction.Kind,
			construction.ID,
		)
	}
	if !canonicalCleanupOnlyOwnerCallV1(construction, owner) {
		t.Fatalf("the construction at %q is not the borrowing shape",
			construction.ID)
	}

	// Second: that call is opaque. PLIR does not know an enum case from any
	// other callee, so it cannot tell whether the owner was kept, copied or
	// freed inside. The semantics scan is what rules the first two out.
	if !strings.Contains(construction.Note, "unknown external call") {
		t.Fatalf("construction note = %q, want an opaque call", construction.Note)
	}

	// Third: the arm binding is a name PLIR never saw created. The element
	// reads are rooted at it, and no operation relates it to the owner, so
	// nothing here could catch a binding that had escaped the frame.
	loads := 0
	for _, op := range fn.Ops {
		if op.Kind == OpIndexLoad && len(op.Inputs) == 2 &&
			op.Inputs[0] == "payload" {
			loads++
		}
		if releaseOperationValuesContain("payload", op.Inputs) &&
			releaseOperationValuesContain(owner, op.Inputs) {
			t.Fatalf("%s at %q relates the binding to the owner",
				op.Kind, op.ID)
		}
	}
	if loads != 2 {
		t.Fatalf("element loads through the binding = %d, want 2", loads)
	}
}

// The plan is still what frees the allocation, and the arms are alternatives,
// so it has to cover both of them.
func TestCleanupOnlyEnumPlanCoversEveryExit(t *testing.T) {
	fn := cleanupOnlyFunction(t, cleanupOnlyEnumProgram)
	exits, err := canonicalCleanupOnlyExitsV1(fn)
	if err != nil {
		t.Fatalf("exits: %v", err)
	}
	if len(exits) != 2 {
		t.Fatalf("exits = %d, want one per arm", len(exits))
	}
	if len(fn.CleanupPlan) != len(exits) {
		t.Fatalf(
			"cleanup plan holds %d actions for %d exits",
			len(fn.CleanupPlan),
			len(exits),
		)
	}
	for _, action := range fn.CleanupPlan {
		if action.OwnerPath != "xs" {
			t.Fatalf("cleanup action frees %q, want the owner",
				action.OwnerPath)
		}
	}
}
