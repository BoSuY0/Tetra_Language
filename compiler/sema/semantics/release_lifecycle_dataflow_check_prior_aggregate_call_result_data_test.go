package semantics

import (
	"testing"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
)

func checkPriorAggregateCallResultDataflowGeneralizesTransfers(t *testing.T) {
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
			fn, checked := cleanupOnlyFuncDecl(
				t, test.source+aggregateParameterTransferMainV1, "step",
			)
			if !CheckedFunctionCanUseReleaseDataflowV1(fn, checked.FuncSigs, checked.Types) {
				t.Fatal("dataflow gate rejected the aggregate lifecycle")
			}
		})
	}
}

// A frame that is handed an aggregate and owns nothing of its own holds no
// release at all: the allocation inside was born in the caller's frame, an
// aggregate parameter cannot be dropped here ("drop expects an owned value,
// got 'Store'"), and every way of acquiring one of this frame's own is
// refused below. An empty release plan is canonical by construction, which is
// the whole of this carve-out.
//
// Storing a scalar through the aggregate leaves the plan empty too, so the
// nineteenth slice admitted it. What stays refused is the store that decides
// which allocation the struct holds.
//
// The boundary these tables pin is the one the aggregate quarantine has always
// been about: a frame that *acquires* an allocation and puts it in a struct is
// a measured use-after-free on the canonical release lane, and stays refused.

// nonOwningAggregateHolds asks the predicate the way both gates ask it.
func nonOwningAggregateHolds(t *testing.T, source, name string) bool {
	t.Helper()
	fn, checked := cleanupOnlyFuncDecl(
		t,
		source+nonOwningAggregateMainV1,
		name,
	)
	sig, ok := checked.FuncSigs[fn.Name]
	if !ok {
		t.Fatalf("no signature for %q", fn.Name)
	}
	return functionHasCanonicalNonOwningAggregateFrameV1(
		fn.Decl,
		sig,
		checked.FuncSigs,
		checked.Types,
		fn.Module,
		fn.Imports,
	)
}

// Every program below needs an entry point; none of these tests says anything
// about it.
const nonOwningAggregateMainV1 = `
func main() -> Int:
    return 0
`

const nonOwningAggregateStoreV1 = `
struct Store:
    words: []i32
    count: Int
`

// A one-field carrier, so that a returned view names exactly one allocation
// and nothing has to be accounted for alongside it.
const nonOwningAggregatePropsV1 = `
struct Props:
    values: []i32
`

func checkPriorNonOwningAggregateFrameAcceptsAReader(t *testing.T) {
	for _, test := range []struct {
		name   string
		target string
		source string
	}{
		{
			// The smallest shape there is: one field read out and
			// returned as a scalar.
			name:   "a field read",
			target: "total",
			source: nonOwningAggregateStoreV1 + `
func total(store: Store) -> Int:
    return store.count
`,
		},
		{
			// lib.core.collections.hash_map_get_i32_i32_or, written
			// with one aggregate instead of two type parameters: a
			// loop over one field, a branch, an element read out of
			// another, and a scalar out.
			name:   "a loop, a branch and an element read",
			target: "find",
			source: nonOwningAggregateStoreV1 + `
func find(store: Store, needle: i32) -> Int
uses mem:
    var index: Int = 0
    for word in store.words:
        if index >= store.count:
            return -1
        if word == needle:
            return store.words[index]
        index = index + 1
    return -1
`,
		},
		{
			// lib.core.assets.asset_find: a borrowed aggregate handed
			// straight through to a helper that only reads it. The
			// hand-off is what markOwnedAllocationAggregateCoercion
			// used to quarantine the caller for.
			name:   "the aggregate handed to a borrowing helper",
			target: "find",
			source: nonOwningAggregateStoreV1 + `
func word_at(store: borrow Store, index: Int) -> i32:
    if index < 0 || index >= store.count:
        return 0
    return store.words[index]

func find(store: borrow Store, needle: i32) -> Int:
    var index: Int = 0
    while index < store.count:
        if word_at(store, index) == needle:
            return index
        index = index + 1
    return -1
`,
		},
		{
			// An `inout` parameter the frame never writes through is
			// a reader like any other.
			name:   "an inout aggregate that is only read",
			target: "peek",
			source: nonOwningAggregateStoreV1 + `
func peek(store: inout Store) -> Int:
    return store.count
`,
		},
		{
			// A scalar field written through an `inout` aggregate.
			// The store lands in a struct the caller owns and
			// creates nothing, so the empty plan stays empty.
			name:   "a scalar field written through the aggregate",
			target: "reset",
			source: nonOwningAggregateStoreV1 + `
func reset(store: inout Store) -> Int:
    store.count = 0
    return store.count
`,
		},
		{
			// An element written through the aggregate's owned
			// allocation slice field. Every such field is
			// []u8/[]u16/[]i32/[]bool, so the element is a scalar
			// and what is stored is a copy.
			name:   "an element written through the aggregate",
			target: "bump",
			source: nonOwningAggregateStoreV1 + `
func bump(store: inout Store) -> Int:
    store.words[0] = 7
    return store.count
`,
		},
		{
			// lib.core.assets.asset_declare in miniature, and the
			// row this slice exists for: a borrowed hand-off to a
			// reader -- the one thing that marked the frame -- then
			// both admitted stores. Measured: this exact shape
			// builds and exits zero on both lanes.
			name:   "a reader call and both stores",
			target: "put",
			source: nonOwningAggregateStoreV1 + `
func find(store: borrow Store, needle: i32) -> Int:
    var index: Int = 0
    while index < store.count:
        if store.words[index] == needle:
            return index
        index = index + 1
    return -1

func put(store: inout Store, value: i32) -> Int:
    let existing: Int = find(store, value)
    if existing >= 0:
        return existing
    store.words[store.count] = value
    store.count = store.count + 1
    return store.count
`,
		},
		{
			// lib.core.text.font_pack_append_ready_handle, the shape
			// 24 corpus rows stop at: a borrowed aggregate handed to
			// a reader -- which is what marks the frame -- and an
			// `inout` slice the answer is written into. The store is
			// the same scalar copy as through an aggregate's field.
			name:   "an inout slice written beside the aggregate",
			target: "append_ready",
			source: nonOwningAggregateStoreV1 + `
func find(store: borrow Store, needle: i32) -> Int
uses mem:
    var index: Int = 0
    while index < store.count:
        if store.words[index] == needle:
            return index
        index = index + 1
    return -1

func append_ready(
    store: borrow Store,
    needle: i32,
    out_handles: inout []i32,
    at: Int
) -> Int
uses mem:
    if at < 0 || at >= out_handles.len:
        return -1
    let index: Int = find(store, needle)
    if index < 0:
        return -2
    out_handles[at] = store.words[index]
    return 0
`,
		},
		{
			// Both reads a borrowed slice admits: an element, which
			// is a scalar, and `len`, which a slice declares
			// alongside `ptr` and nothing else.
			name:   "a borrowed slice read beside the aggregate",
			target: "total",
			source: nonOwningAggregateStoreV1 + `
func total(store: borrow Store, extra: borrow []i32) -> Int
uses mem:
    return store.count + extra[0] + extra.len
`,
		},
		{
			// The borrowed slice travelling on, the way the
			// aggregate already could. The callee borrows it, so
			// nothing is transferred here either.
			name:   "the borrowed slice handed to a borrowing helper",
			target: "total",
			source: nonOwningAggregateStoreV1 + `
func sum(values: borrow []i32, count: Int) -> Int
uses mem:
    var running: Int = 0
    var index: Int = 0
    while index < count && index < values.len:
        running = running + values[index]
        index = index + 1
    return running

func total(store: borrow Store, extra: borrow []i32) -> Int
uses mem:
    return sum(extra, store.count)
`,
		},
		{
			// lib.core.text.editable_text_input, the shape 24 corpus
			// rows stop at: a local struct that names the caller's
			// allocation a second time, is lent to a helper that
			// writes through it, and is read back into the caller's
			// aggregate. Nothing was allocated and nothing moved.
			name:   "a view over the inout aggregate",
			target: "edit",
			source: nonOwningAggregateStoreV1 + `
func fill(view: inout Store, extra: borrow []i32) -> Int
uses mem:
    if view.count >= view.words.len:
        return 0
    view.words[view.count] = extra[0]
    view.count = view.count + 1
    return 1

func edit(store: inout Store, extra: borrow []i32) -> Int
uses mem:
    var view: Store = Store(words: store.words, count: store.count)
    let written: Int = fill(view, extra)
    store.count = view.count
    return written
`,
		},
		{
			// The view answers to the same store rule its source
			// does: a scalar into its own field, a scalar into the
			// caller's allocation, and no allocation either way.
			name:   "the view written through directly",
			target: "edit",
			source: nonOwningAggregateStoreV1 + `
func edit(store: inout Store, seed: i32) -> Int
uses mem:
    var view: Store = Store(words: store.words, count: store.count)
    view.words[0] = seed
    view.count = view.count + 1
    store.count = view.count
    return view.count
`,
		},
		{
			// The other way an allocation may reach a view's field:
			// a borrowed slice parameter, whole. It was no more this
			// frame's to release inside the struct than outside it.
			name:   "a view built over the borrowed slice",
			target: "wrap",
			source: nonOwningAggregateStoreV1 + `
func wrap(store: borrow Store, extra: borrow []i32) -> Int
uses mem:
    let view: Store = Store(words: extra, count: store.count)
    return view.words[0] + view.count
`,
		},
		{
			// lib.core.text.insert_bytes, where the 24 rows above
			// land next: an inout aggregate written through, and a
			// cursor beside it that carries no allocation at all.
			// Storing into the cursor copies a scalar into a struct
			// with nothing but scalars in it.
			name:   "a scalar field of a plain struct parameter",
			target: "insert",
			source: nonOwningAggregateStoreV1 + `
struct Cursor:
    at: Int

func clamp(store: borrow Store, index: Int) -> Int:
    if index > store.count:
        return store.count
    return index

func insert(store: inout Store, cursor: inout Cursor, value: i32) -> Int
uses mem:
    let idx: Int = clamp(store, cursor.at)
    if idx >= store.words.len:
        return -1
    store.words[idx] = value
    store.count = store.count + 1
    cursor.at = idx + 1
    return 0
`,
		},
		{
			// The same store through a local. A struct built here
			// that carries no allocation was already admitted; being
			// allowed to write to it changes nothing about the
			// release plan, which is still empty.
			name:   "a scalar field of a local struct",
			target: "shift",
			source: nonOwningAggregateStoreV1 + `
struct Span:
    lo: Int
    hi: Int

func shift(store: Store) -> Int:
    var span: Span = Span(lo: 0, hi: store.count)
    span.lo = 1
    return span.hi - span.lo
`,
		},
		{
			// A plain value built here carries no allocation, so it
			// is none of this proof's business.
			name:   "a scalar struct built in the frame",
			target: "width",
			source: nonOwningAggregateStoreV1 + `
struct Span:
    lo: Int
    hi: Int

func width(store: Store) -> Int:
    let span: Span = Span(lo: 0, hi: store.count)
    return span.hi - span.lo
`,
		},
		{
			// The corpus shape, in miniature: scalar words written
			// through an `inout` slice and the frame ending with
			// that slice named inside the result. `ptr` and `len`
			// are copied; the allocation stays where the caller
			// left it and this frame releases nothing.
			name:   "the inout slice written and returned as a view",
			target: "make_props",
			source: nonOwningAggregatePropsV1 + `
func make_props(values: inout []i32, seed: Int) -> Props:
    var i: Int = 0
    while i < values.len:
        values[i] = seed + i
        i = i + 1
    return Props(values: values)
`,
		},
		{
			// The same view from two exits. Each is judged on its
			// own literal, both name the same borrowed source, and
			// neither one owes a release.
			name:   "the view returned from two exits",
			target: "make_props",
			source: nonOwningAggregatePropsV1 + `
func make_props(values: inout []i32, seed: Int) -> Props:
    if values.len == 0:
        return Props(values: values)
    values[0] = seed
    return Props(values: values)
`,
		},
		{
			// The source is a field of the inout aggregate rather
			// than a slice parameter: the same copy, one
			// indirection further in.
			name:   "the aggregate's field returned as a view",
			target: "snapshot",
			source: nonOwningAggregateStoreV1 +
				nonOwningAggregatePropsV1 + `
func snapshot(store: inout Store) -> Props:
    store.count = store.count + 1
    return Props(values: store.words)
`,
		},
		{
			// lib.core.scene.asset_at: the words are written through
			// the lent slice here and the struct is packed one frame
			// down, by a producer that cannot allocate and takes the
			// slice `inout`.
			name:   "the view built by a producer call",
			target: "at",
			source: nonOwningAggregatePropsV1 + `
func make_props(values: inout []i32) -> Props:
    return Props(values: values)

func at(values: inout []i32, seed: Int) -> Props
uses mem:
    var i: Int = 0
    while i < 4:
        values[i] = seed + i
        i = i + 1
    return make_props(values)
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !nonOwningAggregateHolds(t, test.source, test.target) {
				t.Fatalf("non-owning aggregate frame refused")
			}
		})
	}
}

// One documented refusal is deliberately not a row below: handing a borrowed
// slice to a `consume` parameter. The checker stops that program before this
// predicate is asked -- "consume parameter of 'take' requires owned
// allocation authority for 'extra'; pass island/raw/borrowed slices through
// borrow or a region-specific API", measured on linux-x64 -- so a row would
// measure the checker rather than the proof. admitsCall refuses it anyway.
func checkPriorNonOwningAggregateFrameRefusesEverythingElse(t *testing.T) {
	for _, test := range []struct {
		name   string
		target string
		source string
	}{
		{
			// The aggregate leaves the frame, so something has to
			// account for the allocation on the way out. That is the
			// transfer proofs' question, not this one's.
			name:   "the aggregate is returned",
			target: "pass",
			source: nonOwningAggregateStoreV1 + `
func pass(store: Store) -> Store:
    return store
`,
		},
		{
			// A local of aggregate type is the frame taking one over.
			name:   "the aggregate is bound to a local",
			target: "copy_out",
			source: nonOwningAggregateStoreV1 + `
func copy_out(store: Store) -> Int:
    let held: Store = store
    return held.count
`,
		},
		{
			// An allocation born here is exactly what the quarantine
			// is for, however little the frame then does with it.
			name:   "the frame allocates",
			target: "grow",
			source: nonOwningAggregateStoreV1 + `
func grow(store: Store) -> Int
uses alloc, mem:
    var extra: []i32 = core.make_i32(4)
    extra[0] = store.count
    return extra[0]
`,
		},
		{
			// The store that decides which allocation the struct
			// holds: it strands the one the field held and adopts
			// another. A frame that owns nothing never does that.
			name:   "an aggregate field carrying an allocation is written",
			target: "swap_words",
			source: nonOwningAggregateStoreV1 + `
func swap_words(store: inout Store, other: Store) -> Int:
    store.words = other.words
    return store.count
`,
		},
		{
			// A store through a nested path. The struct at the end
			// of it is not one this scan tracked the type of, so
			// there is nothing to read the field's type off and no
			// argument to make.
			name:   "a field is written through a nested path",
			target: "shift",
			source: nonOwningAggregateStoreV1 + `
struct Span:
    lo: Int
    hi: Int

struct Pair:
    span: Span
    tag: Int

func shift(store: Store) -> Int:
    var pair: Pair = Pair(span: Span(lo: 0, hi: store.count), tag: 0)
    pair.span.lo = 1
    return pair.span.hi - pair.span.lo
`,
		},
		{
			// A bare mention that is neither a field read nor a call
			// argument. Taking an aggregate over is the frame
			// deciding which allocation it holds, which is the one
			// thing a reader never does.
			name:   "the aggregate is assigned over",
			target: "adopt",
			source: nonOwningAggregateStoreV1 + `
func adopt(store: inout Store, other: Store) -> Int:
    store = other
    return store.count
`,
		},
		{
			// An allocation born here, put straight into the
			// result. That is the shape the aggregate quarantine
			// exists for, and the frame being a reader otherwise
			// changes nothing about it.
			name:   "the returned view holds an allocation born here",
			target: "rebuild",
			source: nonOwningAggregatePropsV1 + `
func rebuild(values: inout []i32) -> Props
uses alloc, mem:
    return Props(values: core.make_i32(4))
`,
		},
		{
			// An optional carrying the view. The view rule reads
			// the declared fields of a struct, and an optional
			// declares none, so there is nothing to read the
			// sources off and no argument to make.
			//
			// A bare `-> []i32` never reaches the predicate at
			// all: the checker stops the program first with
			// "borrowed slice return requires '-> borrow []i32'
			// or '.copy()'", measured on linux-x64. The guard for
			// it in nonOwningAggregateReturnV1 stays as the
			// statement of intent it is.
			name:   "an optional view is returned",
			target: "maybe",
			source: nonOwningAggregatePropsV1 + `
func maybe(values: inout []i32) -> Props?:
    return Props(values: values)
`,
		},
		{
			// Nothing carries an allocation in, so there is nothing
			// for this proof to speak about. The frame is judged by
			// whichever carve-out its own shape belongs to.
			name:   "no aggregate parameter at all",
			target: "plain",
			source: nonOwningAggregateStoreV1 + `
func plain(count: Int) -> Int:
    return count + 1
`,
		},
		{
			// A view names an allocation this frame already holds.
			// One born here is the frame acquiring something, and
			// putting it in a struct is exactly what the aggregate
			// quarantine exists for.
			name:   "a local aggregate holds an allocation of its own",
			target: "edit",
			source: nonOwningAggregateStoreV1 + `
func edit(store: inout Store) -> Int
uses alloc, mem:
    let view: Store = Store(words: core.make_i32(4), count: store.count)
    return view.count
`,
		},
		{
			// The stricter call rule, reaching a view. A by-value
			// aggregate parameter is fine for a parameter this
			// frame's own caller settled; the view is this frame's
			// to account for, and handing it over by value is a
			// transfer it has no claim to make.
			name:   "the view fills a by-value parameter",
			target: "edit",
			source: nonOwningAggregateStoreV1 + `
func widen(view: Store) -> Int:
    return view.count

func edit(store: inout Store) -> Int:
    let view: Store = Store(words: store.words, count: store.count)
    return widen(view)
`,
		},
		{
			// Only the literal makes a view. A second local bound to
			// the first is a bare mention of something this frame
			// holds, refused for the same reason the aggregate
			// parameter itself may not be bound to a local.
			name:   "the view is bound to a second local",
			target: "edit",
			source: nonOwningAggregateStoreV1 + `
func edit(store: inout Store) -> Int:
    let view: Store = Store(words: store.words, count: store.count)
    let held: Store = view
    return held.count
`,
		},
		{
			// A view is no more allowed to decide which allocation a
			// struct holds than the aggregate parameter is. The
			// write would strand the one the caller handed in.
			name:   "the view's allocation field is written",
			target: "edit",
			source: nonOwningAggregateStoreV1 + `
func edit(store: inout Store, other: Store) -> Int:
    var view: Store = Store(words: store.words, count: store.count)
    view.words = other.words
    return view.count
`,
		},
		{
			// A by-value owned allocation slice parameter. Whether
			// this frame owes it a release is the transfer proofs'
			// question; a `borrow` or `inout` one is admitted above,
			// because that one was never transferred.
			name:   "a by-value owned slice parameter beside the aggregate",
			target: "mix",
			source: nonOwningAggregateStoreV1 + `
func mix(store: Store, extra: []i32) -> Int
uses mem:
    return store.count + extra[0]
`,
		},
		{
			// A local of slice type is the frame taking the
			// allocation over, exactly as a local of aggregate type
			// is. Measured: this program builds and runs today,
			// because nothing marks the frame -- the predicate is
			// still asked, and still has to say no.
			name:   "the borrowed slice is bound to a local",
			target: "hold",
			source: nonOwningAggregateStoreV1 + `
func hold(store: borrow Store, extra: inout []i32) -> Int
uses mem:
    let held: []i32 = extra
    return held[0]
`,
		},
		{
			// Deciding which allocation the caller's slice variable
			// holds strands the one it held, the same defect as
			// `store.words = other.words`.
			name:   "the borrowed slice is assigned over",
			target: "adopt",
			source: nonOwningAggregateStoreV1 + `
func adopt(store: borrow Store, extra: inout []i32, other: inout []i32) -> Int
uses mem:
    extra = other
    return extra[0]
`,
		},
		{
			// The row the stricter call rule exists for. Not-consumed
			// is enough for an aggregate, whose by-value parameter
			// takes a copy of the struct; a by-value slice parameter
			// is a transfer, and the checker lets an `inout`
			// argument fill one -- measured on linux-x64, where the
			// same call written with a `borrow` argument is refused
			// outright as "borrowed value derived from 'extra'
			// cannot be passed to non-borrow parameter".
			name:   "the borrowed slice fills a by-value parameter",
			target: "pass_on",
			source: nonOwningAggregateStoreV1 + `
func widen(values: []i32) -> Int
uses mem:
    return values.len

func pass_on(store: borrow Store, extra: inout []i32) -> Int
uses mem:
    return store.count + widen(extra)
`,
		},
		{
			// The producer claims the slice by value. Nothing goes
			// wrong today -- a by-value slice parameter arrives as a
			// `val`, so the producer can neither write through it nor
			// drop it -- but the signature says a transfer happened
			// and the caller still owns the allocation.
			name:   "the producer takes the slice by value",
			target: "at",
			source: nonOwningAggregatePropsV1 + `
func make_props(values: []i32) -> Props:
    return Props(values: values)

func at(values: inout []i32) -> Props:
    return make_props(values)
`,
		},
		{
			// The producer declares `alloc`, so the allocation the
			// result carries may be one it minted rather than the one
			// it was lent. Tetra propagates the effect through calls,
			// so a producer without it cannot allocate transitively.
			name:   "the producer may allocate",
			target: "at",
			source: nonOwningAggregatePropsV1 + `
func make_props(values: inout []i32, fresh: Int) -> Props
uses alloc, mem:
    if fresh > 0:
        return Props(values: core.make_i32(4))
    return Props(values: values)

func at(values: inout []i32) -> Props
uses alloc, mem:
    return make_props(values, 0)
`,
		},
		{
			// Nothing this frame was lent reaches the producer, so
			// whatever allocation comes back was sourced somewhere
			// the frame cannot see. Reading it out of the aggregate
			// inside the producer would be sound; proving that needs
			// the aggregate to count as a source, which it does not
			// yet.
			name:   "the producer is handed nothing from here",
			target: "at",
			source: nonOwningAggregateStoreV1 +
				nonOwningAggregatePropsV1 + `
func make_props(store: inout Store) -> Props:
    return Props(values: store.words)

func at(store: inout Store) -> Props:
    return make_props(store)
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if nonOwningAggregateHolds(t, test.source, test.target) {
				t.Fatalf("non-owning aggregate frame admitted")
			}
		})
	}
}

func TestAggregateSemanticRegressionShapesV1(t *testing.T) {
	for _, test := range []struct {
		name string
		run  func(*testing.T)
	}{
		{
			name: "AggregateParameterTransferAcceptsABranchingPassThrough",
			run:  checkPriorAggregateParameterTransferAcceptsABranchingPassThrough,
		},
		{
			name: "AggregateParameterTransferRefusesAWiderPassThrough",
			run:  checkPriorAggregateParameterTransferRefusesAWiderPassThrough,
		},
		{
			name: "AggregateConsumeSinkAcceptsAHandedOverStruct",
			run:  checkPriorAggregateConsumeSinkAcceptsAHandedOverStruct,
		},
		{
			name: "AggregateConsumeSinkRefusals",
			run:  checkPriorAggregateConsumeSinkRefusals,
		},
		{
			name: "AggregateReleaseLifecycleAcceptsAnEnumPayload",
			run:  checkPriorAggregateReleaseLifecycleAcceptsAnEnumPayload,
		},
		{
			name: "AggregateReleaseLifecycleRefusesAWiderEnumPayload",
			run:  checkPriorAggregateReleaseLifecycleRefusesAWiderEnumPayload,
		},
		{
			name: "AggregateReleaseLifecycleLeavesAPayloadFreeEnumToCleanupOnly",
			run:  checkPriorAggregateReleaseLifecycleLeavesAPayloadFreeEnumToCleanupOnly,
		},
		{
			name: "AggregateEscapeAdmitsTheAllocationItHandsOut",
			run:  checkPriorAggregateEscapeAdmitsTheAllocationItHandsOut,
		},
		{
			name: "AggregateEscapeRefusesEverythingElse",
			run:  checkPriorAggregateEscapeRefusesEverythingElse,
		},
		{
			name: "AggregateEscapeQuarantineFollowsTheSeededDescriptor",
			run:  checkPriorAggregateEscapeQuarantineFollowsTheSeededDescriptor,
		},
		{
			name: "AggregateEscapeOwnedFieldNamesTheSingleOwnedField",
			run:  checkPriorAggregateEscapeOwnedFieldNamesTheSingleOwnedField,
		},
		{
			name: "AggregateCallResultReadAcceptsAnOptionalCarrier",
			run:  checkPriorAggregateCallResultReadAcceptsAnOptionalCarrier,
		},
		{
			name: "AggregateCallResultReadRefusesAWiderCarrier",
			run:  checkPriorAggregateCallResultReadRefusesAWiderCarrier,
		},
		{
			name: "CleanupOnlyPredicateAcceptsAnOptionalCarrier",
			run:  checkPriorCleanupOnlyPredicateAcceptsAnOptionalCarrier,
		},
		{
			name: "CleanupOnlyPredicateRefusesAWiderCarrier",
			run:  checkPriorCleanupOnlyPredicateRefusesAWiderCarrier,
		},
		{
			name: "AggregateReleaseLifecycleAcceptsAnOptionalField",
			run:  checkPriorAggregateReleaseLifecycleAcceptsAnOptionalField,
		},
		{
			name: "AggregateReleaseLifecycleRefusesAWiderOptional",
			run:  checkPriorAggregateReleaseLifecycleRefusesAWiderOptional,
		},
		{
			name: "AggregateReleaseLifecycleAcceptsControlFlow",
			run:  checkPriorAggregateReleaseLifecycleAcceptsControlFlow,
		},
		{
			name: "AggregateReleaseLifecycleRefusesWiderControlFlow",
			run:  checkPriorAggregateReleaseLifecycleRefusesWiderControlFlow,
		},
		{
			name: "AggregateFieldDropReportsCanonicalOwner",
			run:  checkPriorAggregateFieldDropReportsCanonicalOwner,
		},
		{
			name: "OwnedSliceDropWithoutAliasKeepsItsOwnName",
			run:  checkPriorOwnedSliceDropWithoutAliasKeepsItsOwnName,
		},
		{
			name: "AggregateParameterTransferAcceptsAPassThrough",
			run:  checkPriorAggregateParameterTransferAcceptsAPassThrough,
		},
		{
			name: "AggregateParameterTransferRefusesEveryOtherShape",
			run:  checkPriorAggregateParameterTransferRefusesEveryOtherShape,
		},
		{
			name: "AggregateCallResultReadAcceptsAReceivedStruct",
			run:  checkPriorAggregateCallResultReadAcceptsAReceivedStruct,
		},
		{
			name: "AggregateCallResultDataflowGeneralizesTransfers",
			run:  checkPriorAggregateCallResultDataflowGeneralizesTransfers,
		},
		{
			name: "NonOwningAggregateFrameAcceptsAReader",
			run:  checkPriorNonOwningAggregateFrameAcceptsAReader,
		},
		{
			name: "NonOwningAggregateFrameRefusesEverythingElse",
			run:  checkPriorNonOwningAggregateFrameRefusesEverythingElse,
		},
	} {
		t.Run(test.name, test.run)
	}
}

// checkReleaseDataflowLaneV1 checks one program on the default lane, or on the
// canonical linux-x64 --memory-runtime-v2 lane when canonical is set.
func checkReleaseDataflowLaneV1(
	program *frontend.Program, canonical bool,
) (*CheckedProgram, error) {
	if !canonical {
		return Check(program)
	}
	file := &frontend.FileAST{
		Enums: program.Enums, Structs: program.Structs, Funcs: program.Funcs,
	}
	return CheckWorldOpt(&module.World{
		Files:    []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{"": file},
	}, CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true})
}
