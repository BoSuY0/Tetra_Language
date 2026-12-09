package semantics

import (
	"testing"
	"tetra_language/compiler/frontend/syntax"
)

// AggregateEscapeOwnedFieldV1 is read by PLIR as well as by this package: it
// is what names the field a caller adopts its claim under. One owned field
// is the whole contract, so a struct with none and a struct with two are
// both answered the same way.
func checkPriorAggregateEscapeOwnedFieldNamesTheSingleOwnedField(t *testing.T) {
	_, checked := cleanupOnlyFuncDecl(t, `
struct Box:
    bytes: []u8
    n: Int

struct Pair:
    left: []u8
    right: []u8

struct Span:
    lo: Int
    hi: Int
`+aggregateEscapeMainV1, "main")
	for _, test := range []struct {
		typeName  string
		wantField string
		wantType  string
		wantOK    bool
	}{
		{typeName: "Box", wantField: "bytes", wantType: "[]u8", wantOK: true},
		{typeName: "Pair"},
		{typeName: "Span"},
		{typeName: "Int"},
	} {
		t.Run(test.typeName, func(t *testing.T) {
			field, fieldType, ok := AggregateEscapeOwnedFieldV1(
				test.typeName,
				checked.Types,
			)
			if ok != test.wantOK || field != test.wantField ||
				fieldType != test.wantType {
				t.Fatalf("got (%q, %q, %v), want (%q, %q, %v)",
					field, fieldType, ok,
					test.wantField, test.wantType, test.wantOK)
			}
		})
	}
}

// The twenty-second slice: the struct a frame received from a call is put into
// an optional and opened again with `if let`.
//
// The twenty-first slice did this one level in -- an optional *field* inside a
// struct the frame built. This is the same coercion one level out, over the
// whole struct, and it is the shape the three generic box services in the
// corpus are written in:
//
//	let box: Box<[]bool> = wrap(flags)
//	let maybe: Box<[]bool>? = box
//	if let returned = maybe:
//	    ... returned.value[0] ...
//
// Two proofs have to admit it, because the frame both receives an aggregate
// and branches. functionHasCanonicalAggregateCallResultReadV1 clears the
// aggregate marker and functionHasCanonicalCleanupOnlyReleaseLifecycleV1
// clears the control-flow one; a frame that satisfies only one of them is
// still quarantined, which is why both tables below exist.
//
// The load-bearing fact in both is that the optional adds a tag and no
// storage. The carrier names what the struct names, the unwrapped local names
// it again, and the allocation underneath all three is still the one the
// call already spent this frame's owner on. So there is one allocation and
// one release, and what each proof has to enforce is only that none of the
// three names travels anywhere the frame cannot follow.

// aggregateOptionalCarrierPackV1 is the producing half: a pass-through that
// packs an owner into a struct, so every `step` below receives one rather than
// building it.
const aggregateOptionalCarrierPackV1 = aggregateParameterTransferBoxV1 + `
func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)

func read(box: Box) -> Int:
    return box.count
`

// The receiving half of the aggregate marker: the carrier and the unwrap are
// admitted, and the arm's local reads like the struct it stands for.
func checkPriorAggregateCallResultReadAcceptsAnOptionalCarrier(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// The corpus shape, with the element read in a condition the
			// way the box services write it.
			name: "the struct carried and unwrapped",
			source: aggregateOptionalCarrierPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = n
    let box: Box = pack(words, 1)
    let maybe: Box? = box
    if let returned = maybe:
        if returned.words[0] == 7:
            return 0
        return returned.words[0]
    return 99
`,
		},
		{
			// An else arm beside the unwrap. Neither arm can change what
			// the frame owns, because neither may name the owner at all.
			name: "an else arm beside the unwrap",
			source: aggregateOptionalCarrierPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = n
    let box: Box = pack(words, 1)
    let maybe: Box? = box
    if let returned = maybe:
        return returned.words[0]
    else:
        return 99
`,
		},
		{
			// A scalar local inside the arm is neither a carrier nor an
			// aggregate, so it adds nothing this proof accounts for.
			name: "a scalar local inside the arm",
			source: aggregateOptionalCarrierPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = n
    let box: Box = pack(words, 1)
    let maybe: Box? = box
    if let returned = maybe:
        let seen: Int = returned.words[0]
        return seen
    return 99
`,
		},
		{
			// The binding handed whole to a callee that does not consume
			// it. Recording the binding in `aggregates` is what puts it
			// under that rule: an unrecorded one would have read as an
			// ordinary local and been passed to a consuming callee too.
			name: "the binding handed to a reader",
			source: aggregateOptionalCarrierPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = n
    let box: Box = pack(words, 1)
    let maybe: Box? = box
    if let returned = maybe:
        return read(returned)
    return 99
`,
		},
		{
			// A scalar field of the unwrapped local. The binding reads
			// exactly as the aggregate it stands for does -- through a
			// field, and no other way.
			name: "a scalar field of the binding",
			source: aggregateOptionalCarrierPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = n
    let box: Box = pack(words, 1)
    let maybe: Box? = box
    if let returned = maybe:
        return returned.count
    return 99
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !aggregateCallResultReadHolds(t, test.source, "step") {
				t.Fatal("the call result proof refused a carried struct")
			}
		})
	}
}

func checkPriorAggregateCallResultReadRefusesAWiderCarrier(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// The optional stands over the owner itself. The tag would sit
			// between the release plan and the birth it anchors on, and the
			// plan retires the name on the right of a `let` whose value is
			// a bare identifier, so the owner would lose its release.
			name: "an optional over the owner",
			source: aggregateOptionalCarrierPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = n
    let maybe: []i32? = words
    if let held = maybe:
        return held[0]
    return 99
`,
		},
		{
			// An unwrap of something this scan never recorded as a carrier.
			// The binding would be an alias the proof cannot account for,
			// so the whole frame stays behind the marker.
			name: "an unwrap of an untracked optional",
			source: aggregateOptionalCarrierPackV1 + `
func step(n: Int, maybe: Int?) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = n
    let box: Box = pack(words, 1)
    if let seen = maybe:
        return box.words[0] + seen
    return 99
`,
		},
		{
			// The carrier mentioned as a whole value rather than opened.
			// A second name for the struct is a second path to the
			// allocation, which is what this proof refuses everywhere.
			name: "the carrier read as a whole value",
			source: aggregateOptionalCarrierPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = n
    let box: Box = pack(words, 1)
    let maybe: Box? = box
    let again: Box? = maybe
    if let returned = again:
        return returned.words[0]
    return 99
`,
		},
		{
			// The binding built into a second struct. A second aggregate
			// over the same allocation is a second path to it.
			name: "the binding built into a second struct",
			source: aggregateOptionalCarrierPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = n
    let box: Box = pack(words, 1)
    let maybe: Box? = box
    if let returned = maybe:
        let again: Box = Box(words: returned.words, count: 1)
        return again.words[0]
    return 99
`,
		},
		// There is no row here for a binding that shadows the aggregate it
		// stands for: the checker refuses `if let box = maybe` beside a
		// `let box` with "duplicate local 'box'" before any release proof
		// runs. The shadow guard in admitsUnwrap is therefore unreachable
		// from source and stands only against a malformed tree.
	} {
		t.Run(test.name, func(t *testing.T) {
			if aggregateCallResultReadHolds(t, test.source, "step") {
				t.Fatal("the call result proof accepted a wider carrier")
			}
		})
	}
}

// cleanupOnlyCarrierBoxV1 is the cleanup-only side's producing half, written
// against that file's own fixture so the two tables stay independent.
const cleanupOnlyCarrierBoxV1 = cleanupOnlyReceivedBoxV1 + `
func count(box: Box) -> Int:
    return box.value.len
`

// The control-flow half. The same programs have to clear this gate too, and
// what it adds is that the arm's local is held to the received rules rather
// than read as an ordinary scalar.
func checkPriorCleanupOnlyPredicateAcceptsAnOptionalCarrier(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			name: "the struct carried and unwrapped",
			source: cleanupOnlyCarrierBoxV1 + `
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
`,
		},
		{
			name: "an else arm beside the unwrap",
			source: cleanupOnlyCarrierBoxV1 + `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    let box: Box = wrap(xs)
    let maybe: Box? = box
    if let returned = maybe:
        return returned.value[0] - 7
    else:
        return 99
`,
		},
		{
			// The binding handed whole to a callee that does not consume
			// it. A non-consuming parameter moves nothing, so the plan's
			// one release at the exits is still the right one -- the same
			// rule the received struct itself already travels under.
			name: "the binding handed to a reader",
			source: cleanupOnlyCarrierBoxV1 + `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    let box: Box = wrap(xs)
    let maybe: Box? = box
    if let returned = maybe:
        return count(returned) - 4
    return 99
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !cleanupOnlyHolds(t, test.source) {
				t.Fatal("the cleanup-only proof refused a carried struct")
			}
		})
	}
}

func checkPriorCleanupOnlyPredicateRefusesAWiderCarrier(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// An optional over the owner rather than over the received
			// struct, for the reason the sibling table already gives.
			name: "an optional over the owner",
			source: cleanupOnlyCarrierBoxV1 + `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    let maybe: []u8? = xs
    if let held = maybe:
        return held[0] - 7
    return 99
`,
		},
		{
			// The unwrapped local assigned over. Rebinding a name that
			// aliases the allocation strands what it held, which is the one
			// thing the received rules exist to refuse.
			name: "the binding assigned over",
			source: cleanupOnlyCarrierBoxV1 + `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    let box: Box = wrap(xs)
    var maybe: Box? = box
    if let returned = maybe:
        maybe = returned
        return returned.value[0] - 7
    return 99
`,
		},
		{
			// The binding built into a second struct. A second aggregate
			// over the same allocation is a second path to it, and this
			// proof never admits one.
			name: "the binding built into a second struct",
			source: cleanupOnlyCarrierBoxV1 + `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    let box: Box = wrap(xs)
    let maybe: Box? = box
    if let returned = maybe:
        let again: Box = Box(value: returned.value)
        return again.value[0] - 7
    return 99
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if cleanupOnlyHolds(t, test.source) {
				t.Fatal("the cleanup-only proof accepted a wider carrier")
			}
		})
	}
}

// The twenty-first slice let one wrapper stand between an aggregate field and
// the allocation in it: an optional.
//
// The measurement that scoped it is in the matrix note. Three probes, all
// refused before this slice and all correct on the default lane, separate the
// three things that could have been the obstacle: a struct with an optional
// field and no read of it at all was refused, so the read was not it; an
// `if let` over an `Int?` beside a live owner was already admitted, so the
// unwrap was not it; and `let maybe: []u8? = raw` with no struct anywhere was
// refused, so the aggregate was not it either. What was left is the coercion
// itself -- `typeContainsOwnedAllocationSlice` follows an optional into its
// element, `ownedAllocationSliceType("[]u8?")` is false, and the field read as
// a nested aggregate whose leaf has no alias.
//
// An optional does have an alias there, and that is the whole argument: it
// stores the same slice an unwrapped field stores, with a tag beside it, so a
// field declared `[]u8?` and filled from a local names that local's
// allocation exactly as `[]u8` would. The release plan's owner is unchanged.
//
// Two refusals pay for it, and both are measured rather than assumed. An
// allocation called straight into an optional field reaches lowering as
// `unplanned release birth` -- the plan looks for the stores that fill the
// binding under the field path, and the tag sits between -- so only a local
// may fill one. And the local an `if let` binds is held to the same
// element-read-only rule the field is, because PLIR cannot see that name at
// all: the guard the unwrap lowers to carries the field path and nothing else.

// aggregateOptionalStoreV1 is the struct these programs are about: one owned
// allocation slice behind one optional.
const aggregateOptionalStoreV1 = `
struct Buffer:
    bytes: []u8?
`

// aggregateOptionalHolds asks the predicate the way both gates ask it.
func aggregateOptionalHolds(t *testing.T, source string) bool {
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

func checkPriorAggregateReleaseLifecycleAcceptsAnOptionalField(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// examples/services/microservices/memory/slices/
			// memory_slice_optional_service.tetra, the row this slice
			// exists for. Measured: this exact program builds and exits
			// zero on both lanes.
			name: "the payload read through if let",
			source: aggregateOptionalStoreV1 + `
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
`,
		},
		{
			// The optional never opened. The field is still a coercion, so
			// the marker is still raised and this proof is still the one
			// that has to clear it.
			name: "an optional field that is never read",
			source: aggregateOptionalStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 10
    let box: Buffer = Buffer(bytes: raw)
    let total: Int = 42
    if total == 42:
        return 0
    return total
`,
		},
		{
			// The else arm is an ordinary body, judged by the same rules.
			name: "an else arm beside the payload",
			source: aggregateOptionalStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 21
    raw[1] = 21
    raw[2] = 0
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        return payload[0] + payload[1] - 42
    return 99
`,
		},
		{
			// A scalar local declared inside the arm is not a tracked one,
			// so it stands where a source or an aggregate could not.
			name: "a scalar local inside the arm",
			source: aggregateOptionalStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 20
    raw[1] = 22
    raw[2] = 0
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        let half: Int = payload[0] + payload[1]
        if half == 42:
            return 0
        return half
    return 99
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !aggregateOptionalHolds(t, test.source) {
				t.Fatalf("optional aggregate field refused: %s", test.name)
			}
		})
	}
}

func checkPriorAggregateReleaseLifecycleRefusesAWiderOptional(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// Measured: admitting this one reaches lowering as `unplanned
			// release birth`, because the plan proves a birth by finding
			// the stores that fill the binding's own storage and an
			// optional field's storage carries a tag the search does not
			// cross. A local filling the same field is fine -- it carries
			// the birth itself -- which is the acceptance table above.
			name: "an allocation born straight into the optional field",
			source: aggregateOptionalStoreV1 + `
func main() -> Int
uses alloc, mem:
    let box: Buffer = Buffer(bytes: core.make_u8(3))
    let total: Int = 42
    if total == 42:
        return 0
    return total
`,
		},
		{
			// The binding is an alias of the allocation, and PLIR cannot
			// see its name: the guard the unwrap lowers to carries the
			// field path and nothing else. So it is held to element reads,
			// and a whole-name mention is refused here as it would be for
			// the field.
			name: "the payload handed to a call",
			source: aggregateOptionalStoreV1 + `
func sum(bytes: []u8) -> Int:
    return bytes[0]

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 42
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        return sum(payload) - 42
    return 99
`,
		},
		{
			// A bare field read of the binding -- its length -- is wider
			// than an element read, and PLIR sees it as a path rooted at a
			// name it cannot follow. It is refused for the same reason
			// `agg.field` beside control flow is.
			name: "the payload length read",
			source: aggregateOptionalStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 42
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        return payload[0] + payload.len - 45
    return 99
`,
		},
		// There is no row for a store through the binding. An `if let`
		// binds a `val`, so `payload[0] = 7` is refused by the checker
		// itself -- "cannot assign to val 'payload'" -- before any release
		// proof runs. The rule in admitsAssignTarget still stands through
		// namesTrackedLocal; nothing can reach it. The same finding shape
		// as the eighteenth slice's `spent` and the twentieth's `raw =
		// other`.
		{
			// An optional over anything but an owned allocation slice is
			// the nested aggregate the proof has always refused: its leaf
			// has no alias of its own.
			name: "an optional over a nested struct",
			source: `
struct Inner:
    bytes: []u8

struct Outer:
    inner: Inner?

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 42
    let inner: Inner = Inner(bytes: raw)
    let box: Outer = Outer(inner: inner)
    let total: Int = 42
    if total == 42:
        return 0
    return total
`,
		},
		{
			// Unwrapping something that is not an optional aggregate field
			// binds a name this proof has made no argument about.
			name: "an unwrap of a local rather than a field",
			source: aggregateOptionalStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 42
    let box: Buffer = Buffer(bytes: raw)
    let maybe: []u8? = box.bytes
    if let payload = maybe:
        return payload[0] - 42
    return 99
`,
		},
		{
			// A drop beside the unwrap is a release on one path and not the
			// other, and a cleanup-only function is by definition one with
			// no release operation in it.
			name: "a drop beside the unwrap",
			source: aggregateOptionalStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 42
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        let total: Int = payload[0]
        drop(raw)
        return total - 42
    return 99
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if aggregateOptionalHolds(t, test.source) {
				t.Fatalf("optional aggregate field admitted: %s", test.name)
			}
		})
	}
}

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

func checkPriorAggregateReleaseLifecycleAcceptsControlFlow(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// examples/services/microservices/memory/slices/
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

func checkPriorAggregateReleaseLifecycleRefusesWiderControlFlow(t *testing.T) {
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

// Lowering keys a release by the local that owns the allocation, so a drop
// written through an aggregate field must report that local rather than the
// field path. Reporting the field would leave the release unplanned.
func checkPriorAggregateFieldDropReportsCanonicalOwner(t *testing.T) {
	program, err := frontend.Parse([]byte(`
struct Pair:
    first: []u8
    second: []u8

func main() -> Int
uses alloc, mem:
    let first: []u8 = core.make_u8(19)
    let second: []u8 = core.make_u8(37)
    let pair: Pair = Pair(first: first, second: second)
    drop(pair.first)
    drop(pair.second)
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := Check(program); err != nil {
		t.Fatalf("Check aggregate field drop: %v", err)
	}
	var owners []string
	for _, fn := range program.Funcs {
		for _, stmt := range fn.Body {
			if drop, ok := stmt.(*frontend.DropStmt); ok {
				owners = append(owners, drop.OwnerPath)
			}
		}
	}
	want := []string{"first", "second"}
	if len(owners) != len(want) {
		t.Fatalf("drop owners = %v, want %v", owners, want)
	}
	for index, owner := range owners {
		if owner != want[index] {
			t.Fatalf("drop owner %d = %q, want %q", index, owner, want[index])
		}
	}
}

// A slice that was never moved into an aggregate keeps its own name, so the
// resolution must not rewrite an owner that has no alias.
func checkPriorOwnedSliceDropWithoutAliasKeepsItsOwnName(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(19)
    drop(bytes)
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := Check(program); err != nil {
		t.Fatalf("Check plain owned slice drop: %v", err)
	}
	for _, fn := range program.Funcs {
		for _, stmt := range fn.Body {
			drop, ok := stmt.(*frontend.DropStmt)
			if !ok {
				continue
			}
			if drop.OwnerPath != "bytes" {
				t.Fatalf("drop owner = %q, want \"bytes\"", drop.OwnerPath)
			}
		}
	}
}

// A function that packs owned allocation slices it was handed into a struct
// and returns it allocates nothing, writes nothing and releases nothing. The
// allocation was born in the caller's frame and goes back to the caller inside
// the struct, so there is no release in this frame to prove anything about.
//
// The boundary is the one measured fact that made this carve-out possible and
// keeps it narrow: an allocation born **here** and returned inside a struct is
// freed at the return and the caller reads freed memory -- a segmentation
// fault on linux-x64. These tables pin the line between the two.

// aggregateParameterTransferHolds asks the predicate about one named function
// the way the checker asks it.
func aggregateParameterTransferHolds(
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
	return functionHasCanonicalAggregateParameterTransferV1(
		fn.Decl,
		sig,
		checked.FuncSigs,
		checked.Types,
		fn.Module,
		fn.Imports,
	)
}

// Every program below needs an entry point to check; none of these tests says
// anything about it.
const aggregateParameterTransferMainV1 = `
func main() -> Int:
    return 0
`

const aggregateParameterTransferBoxV1 = `
struct Box:
    words: []i32
    count: Int
`

const aggregateParameterTransferPairV1 = `
struct Pair:
    a: []i32
    b: []u8
    n: Int
`

// The carriers whose allocation-bearing field is a nested aggregate rather
// than a slice. Only a producer call may fill one -- see
// admitsProducerCallOfType.
const aggregateParameterTransferRuntimeV1 = aggregateParameterTransferPairV1 + `
struct Runtime:
    scene: Pair
    width: Int
`

const aggregateParameterTransferHolderV1 = aggregateParameterTransferBoxV1 + `
struct Holder:
    box: Box
    width: Int
`

const aggregateParameterTransferMixedV1 = aggregateParameterTransferBoxV1 + `
struct Mixed:
    box: Box
    extra: []i32
    width: Int
`

func checkPriorAggregateParameterTransferAcceptsAPassThrough(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// The shape the whole carve-out is for, and the shape
			// lib.core.assets.asset_store and lib.core.surface.i18n's
			// catalog_empty are written in.
			name: "the literal is the return value",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box:
    return Box(words: words, count: 0)
`,
		},
		{
			// lib.core.text.buffer_init, and the shape 24 corpus rows
			// stopped at: the parameter fills the owned field and its
			// length fills a scalar one. The read copies an i32 out of
			// the slice header and aliases nothing.
			name: "a source length fills a scalar field",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box:
    return Box(words: words, count: words.len)
`,
		},
		{
			// The length standing in an expression rather than alone.
			// Nothing about the read changes with the arithmetic.
			name: "a source length inside an expression",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box:
    return Box(words: words, count: words.len - 1)
`,
		},
		{
			// The length read before the literal, in a statement of its
			// own. isInert judges the read the same wherever it stands.
			name: "a source length read into a local first",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box:
    let capacity: Int = words.len
    return Box(words: words, count: capacity)
`,
		},
		{
			// The same function with the struct named first. The local is
			// allowed because it is bound once to the literal and returned
			// unchanged.
			name: "the literal is bound to a local first",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box:
    let box: Box = Box(words: words, count: 0)
    return box
`,
		},
		{
			// Two owned fields from two parameters, and scalars around them.
			name: "two owned fields and a scalar",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8, n: Int) -> Pair:
    return Pair(a: a, b: b, n: n)
`,
		},
		{
			// A scalar field computed from a scalar parameter is an ordinary
			// read and touches nothing the transfer rests on.
			name: "a computed scalar field",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32, n: Int) -> Box:
    return Box(words: words, count: n * 2 + 1)
`,
		},
		{
			// lib.core.collections.hash_map_from_slices: the pass-through
			// with a counting loop in front of it. Iterating a source
			// reads it and cannot move it, so both sources are still in
			// the frame's hands when the literal takes them.
			name: "a counting loop in front of the literal",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box
uses mem:
    var count: Int = 0
    for word in words:
        count = count + 1
    return Box(words: words, count: count)
`,
		},
		{
			// A numeric loop names no source at all, which is the easy
			// half of the same rule.
			name: "a numeric loop in front of the literal",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box:
    var count: Int = 0
    for i in 0..<3:
        count = count + i
    return Box(words: words, count: count)
`,
		},
		{
			// lib.core.scene.window_init, and the 23 corpus rows that
			// stop there. Both sources leave through a nested
			// aggregate field the callee packed, beside scalars that
			// mention neither. The extra hop changes nothing: this
			// frame still allocates nothing and still holds no
			// release to skip.
			name: "a producer call fills a nested field",
			source: aggregateParameterTransferRuntimeV1 + `
func pack_scene(a: []i32, b: []u8, n: Int) -> Pair:
    return Pair(a: a, b: b, n: n)

func pack(a: []i32, b: []u8, n: Int) -> Runtime:
    return Runtime(scene: pack_scene(a, b, n), width: 800)
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !aggregateParameterTransferHolds(t, test.source, "pack") {
				t.Fatal("predicate refused a parameter transfer")
			}
		})
	}
}

// Two rows stood here until the twenty-fourth slice: "a second return" and
// "the frame branches", both refused because a second exit would need its own
// coverage argument. It got one -- every return is judged on its own and the
// checker already refuses a path that falls off the end -- so both shapes are
// acceptance rows now, in
// aggregate_branching_pass_through_v1_test.go. A return inside a counting loop
// is still refused, and that boundary moved there with them.
func checkPriorAggregateParameterTransferRefusesEveryOtherShape(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// A literal cannot fill a nested field. What the callee
			// does with the sources is read off its signature, and a
			// struct written here has no signature to read.
			//
			// Two rules refuse this row and only one of them can be
			// mutated away at a time: letting the nested branch take
			// anything still leaves the sources uncounted, so the
			// literal-level accounting refuses it a second time.
			// Measured: deleting both together is what flips it.
			name: "a nested field filled by a literal",
			source: aggregateParameterTransferRuntimeV1 + `
func pack(a: []i32, b: []u8, n: Int) -> Runtime:
    return Runtime(scene: Pair(a: a, b: b, n: n), width: 800)
`,
		},
		{
			// A source the producer never takes. It arrived owned and
			// nothing hands it on, so this frame would owe it a
			// release -- the one thing the transfer argument rests on
			// not happening.
			name: "a source the producer never takes",
			source: aggregateParameterTransferHolderV1 + `
func pack_box(words: []i32) -> Box:
    return Box(words: words, count: 0)

func pack(words: []i32, extra: []u8) -> Holder:
    return Holder(box: pack_box(words), width: 1)
`,
		},
		{
			// The same slice handed to the producer and to a sibling
			// field. One allocation would reach the caller under two
			// names it then releases separately.
			name: "a source fills the producer and a sibling field",
			source: aggregateParameterTransferMixedV1 + `
func pack_box(words: []i32) -> Box:
    return Box(words: words, count: 0)

func pack(words: []i32) -> Mixed:
    return Mixed(box: pack_box(words), extra: words, width: 1)
`,
		},
		{
			// The measured segfault. The allocation is born here, so this
			// frame holds a release for it, and the plan runs that release at
			// the return the struct leaves by.
			name: "the allocation is born in this frame",
			source: aggregateParameterTransferBoxV1 + `
func pack() -> Box
uses alloc, mem:
    let words: []i32 = core.make_i32(4)
    return Box(words: words, count: 0)
`,
		},
		{
			// The same birth written inside the literal.
			name: "the allocation is born in the literal",
			source: aggregateParameterTransferBoxV1 + `
func pack(n: Int) -> Box
uses alloc, mem:
    return Box(words: core.make_i32(n), count: n)
`,
		},
		{
			// One parameter and one birth. The birth is enough on its own.
			name: "one parameter beside one birth",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, n: Int) -> Pair
uses alloc, mem:
    return Pair(a: a, b: core.make_u8(n), n: n)
`,
		},
		{
			// The slice header's other field. `ptr` is an address, and
			// handing an address out is an alias this argument does not
			// cover, so the field name is checked and not the base alone.
			// It has no struct field to fill -- `rawptr` is reserved for
			// the target layout and cannot be spelled in source -- so the
			// row reads it into a local, which the length row above proves
			// is admitted in that position.
			name: "a source pointer is read",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box:
    let address = words.ptr
    return Box(words: words, count: 0)
`,
		},
		{
			// A source read a second time. The proof rests on each parameter
			// having exactly one claim-carrying use, the field it fills, and
			// `words.len` is admitted above because it carries nothing. An
			// element read carries nothing either, and stays refused all the
			// same: a subscript needs a bounds fact this proof does not carry,
			// the corpus does not ask for it, and one rule for every subscript
			// in the body is the cheaper thing to keep true.
			name: "a source is read as well as transferred",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box:
    return Box(words: words, count: words[0])
`,
		},
		{
			// One parameter filling two fields would alias one allocation into
			// two owners.
			name: "one source fills two fields",
			source: `
struct Twin:
    a: []i32
    b: []i32

func pack(words: []i32) -> Twin:
    return Twin(a: words, b: words)
`,
		},
		{
			// An owned parameter left behind would have to be released by this
			// frame, which is a different proof.
			name: "an owned parameter is not transferred",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32, spare: []i32) -> Box:
    return Box(words: words, count: 0)
`,
		},
		{
			// A drop in the same frame is a second claimant, and the local it
			// needs is already the refused half of the boundary. There is no
			// row here for dropping a *source*: the checker refuses it
			// outright with "drop requires owned allocation authority", which
			// is the language saying a parameter is not this frame's to free.
			name: "a drop beside the transfer",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box
uses alloc, mem:
    let spare: []i32 = core.make_i32(4)
    drop(spare)
    return Box(words: words, count: 0)
`,
		},
		{
			// A nested aggregate field carries no alias of its own.
			name: "a nested aggregate field",
			source: aggregateParameterTransferBoxV1 + `
struct Outer:
    inner: Box
    n: Int

func pack(inner: Box) -> Outer:
    return Outer(inner: inner, n: 0)
`,
		},
		{
			// A struct with no owned field is not what the quarantine was
			// raised for, so it is not this proof's to lift.
			name: "no owned field in the struct",
			source: `
struct Plain:
    n: Int

func pack(n: Int) -> Plain:
    return Plain(n: n)
`,
		},
		{
			// The literal has already taken the source, so the loop reads
			// through a binding that has moved.
			name: "the loop reads a source the literal took",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box
uses mem:
    var count: Int = 0
    let box: Box = Box(words: words, count: 0)
    for word in words:
        count = count + 1
    return box
`,
		},
		{
			// A return inside the loop carries the struct out on some
			// iterations and not others. The single return this proof
			// counts on is the one at the end.
			name: "the return stands inside the loop",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box
uses mem:
    for word in words:
        return Box(words: words, count: 1)
    return Box(words: words, count: 0)
`,
		},
		{
			// The body still has to be inert. A source named anywhere but
			// the iterable is a use this proof does not account for.
			name: "the loop body names a source",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box
uses mem:
    var count: Int = 0
    for word in words:
        count = count + words[0]
    return Box(words: words, count: count)
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if aggregateParameterTransferHolds(t, test.source, "pack") {
				t.Fatal("predicate accepted a shape outside the carve-out")
			}
		})
	}
}

// aggregateCallResultReadHolds asks the receiving half about one named
// function.
func aggregateCallResultReadHolds(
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
	return functionHasCanonicalAggregateCallResultReadV1(
		fn.Decl,
		sig,
		checked.FuncSigs,
		checked.Types,
		fn.Module,
		fn.Imports,
	)
}

const aggregateCallResultPackV1 = aggregateParameterTransferBoxV1 + `
func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)
`

// aggregateCallResultProduceV1 is the other way an aggregate reaches a frame:
// allocated by the callee and handed back inside the struct, so the claim
// arrives with it rather than staying behind under a name of this frame's.
const aggregateCallResultProduceV1 = aggregateParameterTransferBoxV1 + `
func produce() -> Box
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = 7
    return Box(words: words, count: 1)
`

func checkPriorAggregateCallResultReadAcceptsAReceivedStruct(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// `lib.core.surface.begin_frame` then `present`, in miniature:
			// the struct arrived carrying an allocation born in the callee,
			// and this frame hands it on to one that consumes it. The sink
			// proof is what says the other side takes the claim -- it seeds
			// the parameter release descriptor this reads -- so exactly one
			// frame ends up freeing the allocation. Measured: 2,000,000
			// hand-offs of a 4 KB allocation peak at 8,320 kB resident on the
			// v2 lane.
			name: "an adopted struct is handed to a proven consuming call",
			source: aggregateCallResultProduceV1 + `
func present(box: consume Box) -> Int:
    return box.count

func step() -> Int
uses alloc, mem:
    let box: Box = produce()
    return present(box)
`,
		},
		{
			// The shape measured under an address-space cap: allocate, write
			// through the owner, hand it over, read it back through the field.
			name: "an owner handed over and read back",
			source: aggregateCallResultPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = n
    let box: Box = pack(words, 1)
    return box.words[0]
`,
		},
		{
			// No write before the hand-off, and the field read is the only
			// mention of the struct.
			name: "an owner handed over unwritten",
			source: aggregateCallResultPackV1 + `
func step() -> Int
uses alloc, mem:
    let words: []i32 = core.make_i32(4)
    let box: Box = pack(words, 1)
    return box.words[0] + box.count
`,
		},
		{
			// A branch after the hand-off is not this proof's business: the
			// checker raises its control-flow quarantine after this marker is
			// cleared, so whichever control-flow carve-out speaks for the
			// shape still has to. What this proof owes is that the transfer
			// stays single, and it does.
			name: "the frame branches after the hand-off",
			source: aggregateCallResultPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = n
    let box: Box = pack(words, 1)
    let total: Int = box.words[0]
    if total == 42:
        return 0
    return total
`,
		},
		{
			// The hand-off itself may stand in an arm.
			name: "the hand-off stands in a branch arm",
			source: aggregateCallResultPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    if n > 0:
        let box: Box = pack(words, 1)
        return box.words[0]
    return 0
`,
		},
		{
			// The eighteenth slice. `pack` does not consume its parameter, so
			// the owner never moved and reading it afterwards reads the
			// allocation this frame still holds. Measured at 2,000,000 x 4 KB
			// under a 4 GB address-space cap: nothing leaks, nothing double
			// frees.
			name: "the owner is read after the hand-off",
			source: aggregateCallResultPackV1 + `
func step() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = pack(words, 1)
    return box.words[0] + words[0]
`,
		},
		{
			// A write through the same still-live binding, for the same
			// reason.
			name: "the owner is written after the hand-off",
			source: aggregateCallResultPackV1 + `
func step() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = pack(words, 1)
    words[0] = 7
    return box.words[0]
`,
		},
		{
			// Two aggregates naming one allocation is two aliases, not two
			// claims: the release is still the frame's single one. Also
			// measured under the cap.
			name: "one owner handed to two non-consuming calls",
			source: aggregateCallResultPackV1 + `
func step() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let first: Box = pack(words, 1)
    let second: Box = pack(words, 2)
    return first.words[0] + second.words[0]
`,
		},
		{
			// A branch does not take an owner away that the hand-off left
			// alone.
			name: "the owner is read in a later branch arm",
			source: aggregateCallResultPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = pack(words, 1)
    if n > 0:
        return words[0]
    return box.words[0]
`,
		},
		{
			// One hand-off per arm, which the earlier conservatism refused
			// along with a genuine double hand-off. Neither moves anything.
			name: "a hand-off in both arms of a branch",
			source: aggregateCallResultPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    if n > 0:
        let first: Box = pack(words, 1)
        return first.words[0]
    else:
        let second: Box = pack(words, 2)
        return second.words[0]
`,
		},
		{
			// The aggregate itself handed to a reader. `total` takes it by
			// value and does not consume it, so the call reads through the
			// struct exactly as a field read here would.
			name: "the aggregate handed to a non-consuming reader",
			source: aggregateCallResultPackV1 + `
func total(box: Box) -> Int:
    return box.count

func step() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = pack(words, 1)
    return total(box) + box.words[0]
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !aggregateCallResultReadHolds(t, test.source, "step") {
				t.Fatal("predicate refused a received struct")
			}
		})
	}
}
