package semantics

import (
	"testing"
)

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

func TestAggregateParameterTransferAcceptsAPassThrough(t *testing.T) {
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
func TestAggregateParameterTransferRefusesEveryOtherShape(t *testing.T) {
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

func TestAggregateCallResultReadAcceptsAReceivedStruct(t *testing.T) {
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

func TestAggregateCallResultReadRefusesASecondClaim(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// A `consume` parameter does move the struct, and with it the
			// release -- so the frame that receives it has to be one the sink
			// proof has spoken for, which is what a seeded parameter release
			// descriptor records. This callee branches, which that proof
			// refuses -- its release would then depend on which arm ran -- so
			// no descriptor is seeded and the hand-off has no one on the
			// other side of it.
			name: "the struct is passed to an unproven consuming call",
			source: aggregateCallResultProduceV1 + `
func widen(box: consume Box) -> Int:
    if box.count > 0:
        return box.count
    return 0

func step() -> Int
uses alloc, mem:
    let box: Box = produce()
    return widen(box)
`,
		},
		{
			// The callee is a proven sink, but the struct is this frame's own
			// owner passed through rather than an allocation adopted from the
			// callee: the claim is still on `words`, and there is nothing
			// bound at `box.words` to hand over.
			name: "an assembled struct is passed to a proven consuming call",
			source: aggregateCallResultPackV1 + `
func present(box: consume Box) -> Int:
    return box.count

func step() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = pack(words, 1)
    return present(box)
`,
		},
		{
			// Returning the struct is the producing half's shape, and its own
			// proof has to speak for the birth.
			name: "the struct is returned",
			source: aggregateCallResultPackV1 + `
func step() -> Box
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = pack(words, 1)
    return box
`,
		},
		{
			// A struct built in place rather than received is the sibling
			// proof's, not this one's.
			name: "the struct is built here",
			source: aggregateParameterTransferBoxV1 + `
func step() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = Box(words: words, count: 1)
    return box.words[0]
`,
		},
		{
			// A loop body hands the same owner over on every iteration.
			name: "the hand-off stands in a loop",
			source: aggregateCallResultPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    var i: Int = 0
    var total: Int = 0
    while i < n:
        let box: Box = pack(words, 1)
        total = total + box.words[0]
        i = i + 1
    return total
`,
		},
		{
			// No struct at all. Nothing here raised the quarantine.
			name: "no aggregate in the function",
			source: aggregateCallResultPackV1 + `
func step() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = 7
    return words[0]
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if aggregateCallResultReadHolds(t, test.source, "step") {
				t.Fatal("predicate accepted a shape outside the carve-out")
			}
		})
	}
}
