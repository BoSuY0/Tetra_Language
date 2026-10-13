package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

// `var xs: []u8 = core.make_u8(4)` and then nothing -- no `drop`, no `free`.
// The release is planned by PLIR's cleanup plan, which walks the body and frees
// the owner at every edge leaving its scope, and that walk has always been
// control-flow aware. What quarantined the program was not the plan but the
// gate in front of it: the carve-outs all proved something about where an
// explicit release runs, and there is no explicit release here to reason about.
//
// These pin the carve-out that closes that gap, and the boundary around it. The
// rule it enforces is narrow and can be said in one line: nothing in the
// function may lay a second claim on an owner, and every owner is born at the
// top level of the body.

// cleanupOnlyFuncDecl parses and checks a program and hands back the checked
// function by name, which is how these tests reach a real FuncSig and a real
// type table rather than a hand-built one.
func cleanupOnlyFuncDecl(
	t *testing.T,
	source string,
	name string,
) (CheckedFunc, *CheckedProgram) {
	t.Helper()
	prog, err := frontend.Parse([]byte(source))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	for _, fn := range checked.Funcs {
		if fn.Name == name {
			return fn, checked
		}
	}
	t.Fatalf("no checked function %q", name)
	return CheckedFunc{}, nil
}

// cleanupOnlyReceivedBoxV1 is the producing half of the hand-off the
// sixteenth slice admits: a struct and a pure pass-through that packs an
// owned allocation slice into it. Nothing here allocates, so the allocation
// the struct carries was always born in the caller's frame.
const cleanupOnlyReceivedBoxV1 = `
struct Box:
    value: []u8

func wrap(value: []u8) -> Box:
    return Box(value: value)
`

// cleanupOnlyHolds asks the predicate the way PLIR asks it.
func cleanupOnlyHolds(t *testing.T, source string) bool {
	t.Helper()
	fn, checked := cleanupOnlyFuncDecl(t, source, "main")
	return CheckedFunctionHasCanonicalCleanupOnlyReleaseLifecycleV1(
		fn,
		checked.FuncSigs,
		checked.Types,
	)
}

// The shapes the carve-out exists for. Each is an owner born at the top level,
// read through an element or iterated, and left to the plan.
func TestCleanupOnlyPredicateAcceptsAPlannedRelease(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			name: "a branch reads the owner",
			source: `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    if flag:
        total = total + xs[0]
    return total - 7
`,
		},
		{
			name: "both arms return",
			source: `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    if flag:
        return xs[0] - 7
    return 1
`,
		},
		{
			name: "a while loop reads the owner",
			source: `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var i: Int = 0
    var total: Int = 0
    while i < 2:
        total = total + xs[0]
        i = i + 1
    return total - 14
`,
		},
		{
			// The owner as the iterable, which the previous slice made
			// provable for an explicit release and which rangeHeaderIsReadOnly
			// admits here by the same argument.
			name: "a range loop iterates the owner",
			source: `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    for v in xs:
        total = total + v
    return total - 7
`,
		},
		{
			name: "a match arm reads the owner",
			source: `
func main() -> Int
uses alloc, mem:
    var k: Int = 1
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    match k:
    case 1:
        total = total + xs[0]
    case _:
        total = 0
    return total - 7
`,
		},
		{
			name: "two owners at once",
			source: `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    var ys: []u8 = core.make_u8(4)
    xs[0] = 3
    ys[0] = 4
    var total: Int = 0
    if flag:
        total = xs[0] + ys[0]
    return total - 7
`,
		},
		{
			// An element write is a read of the name and a write of one
			// element, which is the same shape the element read has.
			name: "an element is written inside an arm",
			source: `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u16 = core.make_u16(4)
    if flag:
        xs[2] = 9
    return xs[2] - 9
`,
		},
		{
			// An ordinary local beside the owner is admitted by classifyLocal
			// as a local that needs no release, and is not counted as an owner.
			name: "an ordinary local beside the owner",
			source: `
func main() -> Int
uses alloc, mem:
    var xs: []i32 = core.make_i32(4)
    xs[0] = 7
    var label: Bool = true
    var total: Int = 0
    if label:
        total = xs[0]
    return total - 7
`,
		},
		{
			// A call cannot unwind past the planned release, because the
			// checker refuses a call to a throwing function unless it is
			// written under `try` or `catch`, and both of those are expression
			// shapes the walker still rejects.
			name: "a call between the birth and the exit",
			source: `
func twice(n: Int) -> Int:
    return n + n

func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    if flag:
        total = twice(xs[0])
    return total - 14
`,
		},
		{
			// The owner itself as an argument. The callee borrows it: only a
			// `consume` parameter retires an owner, and only a `consume`
			// parameter makes the callee free one.
			name: "a call borrows the owner",
			source: `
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
`,
		},
		{
			// A catch draws both of its edges into the CFG, so the throw it
			// covers reaches the next statement rather than leaving the frame.
			name: "a catch covers a throwing call",
			source: `
enum ReadError:
    case eof

func risky(flag: Bool) -> Int throws ReadError:
    if flag:
        return 7
    throw ReadError.eof

func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    if flag:
        total = total + xs[0]
    let n: Int = catch risky(flag):
    case ReadError.eof:
        0
    return n + total - 14
`,
		},
		{
			// The shape the sixteenth slice opened: the owner is handed to a
			// call once, the struct that comes back is only read through a
			// field, and the frame branches on a value read out of it. The
			// release stays here -- a plain owned allocation slice parameter is
			// not consuming -- so the plan still frees `raw` at both exits.
			name: "a received struct read through its field, then a branch",
			source: cleanupOnlyReceivedBoxV1 + `

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let box: Box = wrap(raw)
    let total: Int = box.value[0]
    if total == 7:
        return 0
    return total
`,
		},
		{
			// The same with a loop rather than a branch. The aggregate carve-out
			// cleared the straight-line spelling already; these two rows keep the
			// halves pinned together so a regression in either is visible.
			name: "a received struct with a loop in the frame",
			source: cleanupOnlyReceivedBoxV1 + `

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let box: Box = wrap(raw)
    var i: Int = 0
    while i < 2:
        i = i + 1
    return box.value[0] - 7
`,
		},
		{
			// The eighteenth slice. `widen` takes the struct by value and does
			// not consume it, so the cleanup plan retires nothing at the call
			// and the release still stands at every exit of this frame.
			// Measured at 2,000,000 x 4 KB under a 4 GB address-space cap.
			name: "the received struct is passed to a non-consuming call",
			source: cleanupOnlyReceivedBoxV1 + `

func widen(box: Box) -> Int:
    return box.value[0]

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let box: Box = wrap(raw)
    if raw[0] == 7:
        return widen(box) - 7
    return 1
`,
		},
		{
			// A function with no control flow at all was never quarantined, so
			// the predicate saying yes to it changes nothing. It is here to
			// record that the carve-out is about a second claim on the owner
			// and not about whether the body branches.
			name: "no control flow at all",
			source: `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    return xs[0] - 7
`,
		},
		{
			// `lib.core.surface.poll_event` in miniature: the owner is handed
			// to a host extern that fills it, and the frame returns from more
			// than one branch. A `core.` callee used to be refused outright,
			// because PLIR rewrites some of them into operations of its own
			// and this side could not tell which. A surface builtin is not one
			// of those -- it reaches PLIR as a plain `call`, which PLIR's half
			// of this carve-out already admits an owner argument on.
			name: "the owner is filled by a host extern",
			source: `
func main() -> Int
uses alloc, mem, surface:
    var slots: []i32 = core.make_i32(9)
    let copied: Int = core.surface_poll_event_into(0, slots)
    if copied >= 9:
        return slots[0]
    return slots[0]
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !cleanupOnlyHolds(t, test.source) {
				t.Fatal("predicate refused a planned release")
			}
		})
	}
}

// The boundary. Each of these is a real program that type-checks, and each is
// outside the carve-out for a reason the comment beside it names.
func TestCleanupOnlyPredicateRefusals(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// The other side of the carve-out above.
			// `core.slice_borrow_u8` is a core builtin too, but PLIR turns it
			// into a view operation rather than a call -- and PLIR's half of
			// this carve-out admits an owner argument on a call and on nothing
			// else. So this side has to refuse it, or the two gates would
			// disagree and the function would fail in the verifier instead of
			// being quarantined. The borrow is read inline rather than bound,
			// because a `[]u8` local born from anything but an allocation is
			// refused one rule earlier and the row would stop proving
			// anything about the callee.
			name: "the owner is handed to a rewritten core builtin",
			source: `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    if core.slice_borrow_u8(xs)[0] == 0:
        return xs[0] - 7
    return xs[0] - 7
`,
		},
		{
			// An explicit release in the frame. The carve-out's whole claim is
			// that the plan is the only claimant, and this is a second one.
			name: "an explicit drop",
			source: `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    if flag:
        total = total + xs[0]
    drop(xs)
    return total - 7
`,
		},
		{
			// The owner is born inside the loop body, so it leaves through a
			// block edge once per iteration rather than through a function
			// exit, and the PLIR half of this carve-out reads exits.
			name: "an owner born inside a loop body",
			source: `
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 4:
        var a: []u8 = core.make_u8(4)
        a[0] = 1
        total = total + a[0]
        i = i + 1
    return total - 4
`,
		},
		{
			name: "an owner born inside an arm",
			source: `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var total: Int = 0
    if flag:
        var a: []u8 = core.make_u8(4)
        a[0] = 5
        total = total + a[0]
    return total - 5
`,
		},
		{
			// A call through a function value carries no callee name on the
			// PLIR operation, and the other half of this carve-out reads that
			// name to reach the callee's parameter ownership.
			name: "a call through a function value",
			source: `
func twice(n: Int) -> Int:
    return n + n

func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    let f: fn(Int) -> Int = twice
    var total: Int = 0
    if flag:
        total = f(xs[0])
    return total - 14
`,
		},
		{
			// Only one side of a short-circuit is evaluated, so a call there
			// runs conditionally. The cleanup plan's transfer walk is
			// structural and would retire the owner on a path the program
			// never takes.
			name: "a call in a short-circuit operand",
			source: `
func dispose(value: consume []u8) -> Bool
uses mem:
    drop(value)
    return true

func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    if flag:
        total = xs[0]
    let released: Bool = false && dispose(xs)
    return total - 7
`,
		},
		{
			// The same rule on the other operator, and with the call on the
			// left rather than the right.
			name: "a call in the left operand of an or",
			source: `
func check(n: Int) -> Bool:
    return n > 0

func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    if flag:
        total = xs[0]
    let ok: Bool = check(total) || flag
    return total - 7
`,
		},
		{
			// Built here, not received. When the allocation is born in this
			// frame that is the measured use-after-free the quarantine exists
			// for, so the shape stays out whatever the birth site.
			name: "a struct built in this frame",
			source: cleanupOnlyReceivedBoxV1 + `

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let box: Box = Box(value: raw)
    if box.value[0] == 7:
        return 0
    return 1
`,
		},
		{
			// Returning the struct hands the alias out of the frame while the
			// plan still frees the allocation here.
			name: "the received struct is returned",
			source: cleanupOnlyReceivedBoxV1 + `

func take() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let box: Box = wrap(raw)
    if raw[0] == 7:
        return box
    return box

func main() -> Int:
    return 0
`,
		},
		{
			// A `consume` parameter is the one hand-off that moves the struct,
			// and the cleanup plan retires the argument at it. The release
			// this predicate promises at every exit would then be missing.
			name: "the received struct is passed to a consuming call",
			source: cleanupOnlyReceivedBoxV1 + `

func widen(box: consume Box) -> Int:
    return box.value[0]

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let box: Box = wrap(raw)
    if raw[0] == 7:
        return widen(box) - 7
    return 1
`,
		},
		{
			// Assigning over the binding strands the struct the plan bound.
			name: "the received struct is reassigned",
			source: cleanupOnlyReceivedBoxV1 + `

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    var spare: []u8 = core.make_u8(4)
    raw[0] = 7
    var box: Box = wrap(raw)
    if raw[0] == 7:
        box = wrap(spare)
    return box.value[0] - 7
`,
		},
		{
			// No owner at all. Such a function has nothing for this predicate
			// to say and must keep whatever decision the other gates reach.
			name: "no owner in the function",
			source: `
func main() -> Int:
    var flag: Bool = true
    var total: Int = 0
    if flag:
        total = 1
    return total - 1
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if cleanupOnlyHolds(t, test.source) {
				t.Fatal("predicate accepted a shape outside the carve-out")
			}
		})
	}
}

// The top-level rule is the one that keeps the PLIR half's argument true, so it
// is pinned on its own rather than only through the table above. The same body
// is written twice: once with the owner born before the loop and once with it
// born inside, and nothing else differs.
func TestCleanupOnlyOwnersMustBeBornAtTheTopLevel(t *testing.T) {
	outside := `
func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(4)
    var i: Int = 0
    var total: Int = 0
    while i < 4:
        a[0] = 1
        total = total + a[0]
        i = i + 1
    return total - 4
`
	inside := `
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 4:
        var a: []u8 = core.make_u8(4)
        a[0] = 1
        total = total + a[0]
        i = i + 1
    return total - 4
`
	if !cleanupOnlyHolds(t, outside) {
		t.Fatal("an owner born before the loop was refused")
	}
	if cleanupOnlyHolds(t, inside) {
		t.Fatal("an owner born inside the loop was accepted")
	}
}

// The carve-out does not widen the entry gate, and this says so from both
// sides: the body still reads as control flow, and the quarantine still clears
// it. A later change that moved the widening into the gate would keep the
// second assertion and break the first.
func TestACleanupOnlyFunctionIsStillControlFlowAtTheGate(t *testing.T) {
	fn, checked := cleanupOnlyFuncDecl(t, `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    if flag:
        total = total + xs[0]
    return total - 7
`, "main")
	if !releaseQuarantineStmtsContainControlFlow(fn.Decl.Body) {
		t.Fatal("the body is not reported as control flow")
	}
	if functionNeedsControlFlowReleaseQuarantine(
		fn.Decl,
		checked.FuncSigs[fn.Name],
		checked.FuncSigs,
		checked.Types,
		fn.Module,
		fn.Imports,
		false,
	) {
		t.Fatal("the quarantine still holds a planned release")
	}
}

// A `try` is the one call shape that still leaves this frame on an edge the
// function's own exits do not name: the cleanup plan records it as a `try`
// edge of its own. It cannot be written in `main`, which may not throw, so it
// is pinned here against a named function rather than in the table above.
func TestCleanupOnlyRefusesATryThatCanUnwind(t *testing.T) {
	source := `
enum ReadError:
    case eof

func risky(flag: Bool) -> Int throws ReadError:
    if flag:
        return 7
    throw ReadError.eof

func caught(flag: Bool) -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    if flag:
        total = total + xs[0]
    let n: Int = catch risky(flag):
    case ReadError.eof:
        0
    return n + total - 14

func thrown(flag: Bool) -> Int throws ReadError
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    if flag:
        total = total + xs[0]
    let n: Int = try risky(flag)
    return n + total - 14

func main() -> Int:
    return 0
`
	for _, test := range []struct {
		name string
		want bool
	}{
		{"caught", true},
		{"thrown", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			fn, checked := cleanupOnlyFuncDecl(t, source, test.name)
			got := CheckedFunctionHasCanonicalCleanupOnlyReleaseLifecycleV1(
				fn,
				checked.FuncSigs,
				checked.Types,
			)
			if got != test.want {
				t.Fatalf("predicate = %v, want %v", got, test.want)
			}
		})
	}
}
