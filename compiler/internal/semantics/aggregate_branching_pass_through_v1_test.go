package semantics

import (
	"testing"
)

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

func TestAggregateParameterTransferAcceptsABranchingPassThrough(t *testing.T) {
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
func TestAggregateParameterTransferRefusesAWiderPassThrough(t *testing.T) {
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
