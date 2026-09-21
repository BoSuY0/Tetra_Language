package semantics

import (
	"testing"
)

// The twentieth slice let a branch and a loop stand in a body this proof
// speaks for. Nothing about ownership changed: the owners are still born at
// the top level, still aliased into one struct each, and still released by the
// plan alone. What changed is that the statements between the birth and the
// exits may now steer.
//
// The relaxation carries a second obligation, and these tables pin it. With
// control flow present the function is proved a second time, in PLIR, by the
// cleanup-only verifier -- and that verifier reads operations. It can follow
// an element load through a struct field and nothing finer. So a body with
// control flow is admitted here only in the shape that verifier can also
// follow: `agg.field[i]` and nothing else, no `drop`, no aggregate inside a
// condition. Without control flow none of that applies, and the first two
// refusal rows below are acceptance rows again.

// aggregateControlFlowStoreV1 is the struct every program here is about: one
// owned allocation slice in one field.
const aggregateControlFlowStoreV1 = `
struct Window:
    bytes: []u8
`

// aggregateControlFlowHolds asks the predicate the way both gates ask it.
func aggregateControlFlowHolds(t *testing.T, source string) bool {
	t.Helper()
	fn, checked := cleanupOnlyFuncDecl(t, source, "main")
	sig, ok := checked.FuncSigs[fn.Name]
	if !ok {
		t.Fatalf("no signature for %q", fn.Name)
	}
	return functionHasCanonicalAggregateOwnedSliceReleaseLifecycleV1(
		fn.Decl,
		sig,
		checked.Types,
		fn.Module,
		fn.Imports,
	)
}

func TestAggregateReleaseLifecycleAcceptsControlFlow(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// examples/microservices/memory/slices/
			// memory_slice_struct_loop_service.tetra, the row this slice
			// exists for: a loop that fills the owner, the struct built
			// from it, a loop that reads it back through the field, and a
			// branch with an exit in each arm. Measured: this exact
			// program builds and exits zero on both lanes.
			name: "two loops and a branch",
			source: aggregateControlFlowStoreV1 + `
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
`,
		},
		{
			// A branch alone, with the element read inside one arm.
			name: "a branch over the element read",
			source: aggregateControlFlowStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let window: Window = Window(bytes: raw)
    var total: Int = 0
    if raw[0] == 7:
        total = window.bytes[0]
    return total - 7
`,
		},
		{
			// A scalar local declared inside the loop is not a source and
			// not an aggregate, so it adds nothing this proof accounts for.
			name: "a scalar local inside the loop",
			source: aggregateControlFlowStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let window: Window = Window(bytes: raw)
    var total: Int = 0
    var j: Int = 0
    while j < 1:
        let seen: Int = window.bytes[j]
        total = total + seen
        j = j + 1
    return total - 7
`,
		},
		{
			// An element read inside a condition. Measured: the builder
			// emits a real index_load carrying the path
			// `in=[window.bytes 0]`, and the guard beside it then carries
			// no inputs and no note at all. So PLIR sees exactly the read
			// it sees anywhere else, and the element rule covers it. The
			// same holds for `if agg.field[i]` without a comparison, for
			// `while agg.field[i] > n`, and for an element read in either
			// operand of a short-circuit.
			name: "the aggregate element inside a condition",
			source: aggregateControlFlowStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let window: Window = Window(bytes: raw)
    var total: Int = 0
    if window.bytes[0] == 7:
        total = 7
    return total - 7
`,
		},
		{
			// No control flow, so the second obligation never arises: a
			// bare field read and an explicit drop are both admitted, as
			// they have been since the third slice.
			name: "a field read and a drop with no control flow",
			source: aggregateControlFlowStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let window: Window = Window(bytes: raw)
    let seen: Int = window.bytes.len
    drop(window)
    return seen - 4
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !aggregateControlFlowHolds(t, test.source) {
				t.Fatal("the aggregate release proof refused")
			}
		})
	}
}

func TestAggregateReleaseLifecycleRefusesWiderControlFlow(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// A bare field read is wider than an element read, and PLIR
			// cannot tell it from any other mention of the struct. With a
			// branch in the body the two proofs have to agree, so this one
			// stops here.
			name: "a bare field read beside a branch",
			source: aggregateControlFlowStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let window: Window = Window(bytes: raw)
    var total: Int = window.bytes.len
    if total == 4:
        total = total + 3
    return total - 7
`,
		},
		{
			// A cleanup-only function is by definition one with no release
			// operation in it, so an explicit drop and control flow cannot
			// stand together.
			name: "an explicit drop beside a branch",
			source: aggregateControlFlowStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let window: Window = Window(bytes: raw)
    var total: Int = window.bytes[0]
    if total == 7:
        total = total + 1
    drop(window)
    return total - 8
`,
		},
		{
			// A guard carries its condition as source text only when the
			// condition holds nothing the builder has a path for. A bare
			// field read is such a condition: PLIR sees the struct
			// mentioned in a string it cannot take apart, so the two
			// proofs cannot agree on what was read and this one stops.
			name: "a bare field read inside a condition",
			source: aggregateControlFlowStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let window: Window = Window(bytes: raw)
    var total: Int = 0
    if window.bytes.len == 4:
        total = 7
    return total - 7
`,
		},
		{
			// An allocation born inside a loop lives for one iteration,
			// not for the frame. The loop-local carve-out owns that shape.
			name: "an allocation born inside the loop",
			source: aggregateControlFlowStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let window: Window = Window(bytes: raw)
    var j: Int = 0
    while j < 1:
        var extra: []u8 = core.make_u8(4)
        extra[0] = 1
        drop(extra)
        j = j + 1
    return window.bytes[0] - 7
`,
		},
		{
			// A release on some paths and not others. The top-level drop
			// this proof admits retires the owner on every path out; a
			// conditional one does not.
			name: "a drop inside a branch",
			source: aggregateControlFlowStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let window: Window = Window(bytes: raw)
    var total: Int = window.bytes[0]
    if total == 7:
        drop(window)
    return total - 7
`,
		},
		{
			// A write through the aggregate's own field. The field is an
			// alias of the source local, and proving a write through the
			// alias cannot outlive the owner is a separate argument this
			// proof has not made -- inside a loop exactly as outside one.
			//
			// There is no row here for writing *over* a source
			// (`raw = other`) inside a loop: the checker refuses that
			// program itself, with "cannot use consumed value 'other'",
			// before any release proof runs. The rule in
			// admitsAssignTarget still stands; nothing can reach it.
			name: "a write through the aggregate field inside the loop",
			source: aggregateControlFlowStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    var window: Window = Window(bytes: raw)
    var j: Int = 0
    while j < 1:
        window.bytes[j] = 1
        j = j + 1
    return window.bytes[0] - 1
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if aggregateControlFlowHolds(t, test.source) {
				t.Fatal("the aggregate release proof admitted")
			}
		})
	}
}
