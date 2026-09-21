package semantics

import (
	"testing"
)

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
func TestAggregateCallResultReadAcceptsAnOptionalCarrier(t *testing.T) {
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

func TestAggregateCallResultReadRefusesAWiderCarrier(t *testing.T) {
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
func TestCleanupOnlyPredicateAcceptsAnOptionalCarrier(t *testing.T) {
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

func TestCleanupOnlyPredicateRefusesAWiderCarrier(t *testing.T) {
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
