package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

const (
	aggregateCollectionConsumedV1 = "owned allocation 'xs' is used after release " +
		"(cannot use consumed value 'xs'"
	aggregateCollectionBoundaryV1 = "aggregate with a collection field " +
		"cannot be returned, thrown or consumed"
	aggregateCollectionSourceV1 = "collection field must be initialized " +
		"from a named local collection"
	aggregateCollectionDeferV1 = "deferred body observes a collection " +
		"element that is still taken at this exit"
	aggregateCollectionBorrowReturnV1 = "borrowed return of a collection " +
		"must borrow from a parameter"
	aggregateCollectionScopeV1 = "value holding a collection cannot " +
		"outlive the local that owns the collection"
	aggregateOptionalCollectionV2 = "optional collection field requires " +
		"a guarded collection release binding"
)

// aggregateCollectionWrapV1 declares a struct with an enum payload field; it
// goes before aggregateCollectionTypesV1.
const aggregateCollectionWrapV1 = `struct W:
    h: Held
    n: Int
`

// aggregateCollectionReadHeldV1 reads both elements of an enum payload; it
// goes after aggregateCollectionTypesV1.
const aggregateCollectionReadHeldV1 = `func readh(h: borrow Held) -> Int uses mem:
    match h:
    case Held.some(v):
        return v[0].len + v[1].len - 131072
    case Held.empty:
        return 1
`

// aggregateCollectionOptionalV1 declares a struct with an optional
// collection field; it goes before aggregateCollectionTypesV1.
const aggregateCollectionOptionalV1 = `struct OB:
    items: [][]u8?
`

// aggregateCollectionTypesV1 declares the aggregates and helpers the cases
// share: a struct, a struct nesting it, an enum payload, a producer of a
// two-slot collection and a consumer that frees one.
const aggregateCollectionTypesV1 = `struct Bag:
    items: [][]u8
struct Outer:
    inner: Bag
    n: Int
enum Held:
    case some([][]u8)
    case empty
` + collectionFillSourceV1 + `
func produce() -> [][]u8 uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(2)
    let first: []u8 = fill()
    xs[0] = first
    let second: []u8 = fill()
    xs[1] = second
    return xs
func take(xs: consume [][]u8) -> []u8 uses mem:
    return xs[0]
`

const aggregateCollectionLoopV1 = `func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 512:
        bad = bad + step()
        i = i + 1
    return bad
`

const aggregateCollectionFieldReturnSourceV1 = aggregateCollectionTypesV1 + `
func make() -> Bag uses alloc, mem:
    var items: [][]u8 = produce()
    let bag: Bag = Bag(items: items)
    return bag
func main() -> Int uses alloc, mem:
    let bag: Bag = make()
    return bag.items[1].len - 65536
`

// TestAggregateCollectionFieldV1 covers the canonical lane's rules for a
// collection held in a struct field or enum payload: the aggregate retires
// the local that supplied the collection, a collection field needs a named
// local source, and by-value boundaries require an exact release proof.
// Admitted shapes must run to exit 0 under the 1.6 GB address-space cap.
func TestAggregateCollectionFieldV1(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	tests := []struct {
		name             string
		source           string
		wantV2           string
		traceFieldReturn bool
	}{
		{
			// The g4 use after free: take(xs) freed the collection that
			// bag.items still read.
			name: "g4_struct_literal_retires_source",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    let bag: Bag = Bag(items: xs)
    let v: []u8 = take(xs)
    return v.len + bag.items[0].len - 131072
` + aggregateCollectionLoopV1,
			wantV2: aggregateCollectionConsumedV1,
		},
		{
			name: "g4_nested_literal_retires_source",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    let o: Outer = Outer(inner: Bag(items: xs), n: 1)
    let v: []u8 = take(xs)
    return o.inner.items[0].len + v.len - 131072
` + aggregateCollectionLoopV1,
			wantV2: aggregateCollectionConsumedV1,
		},
		{
			name: "g4_enum_payload_retires_source",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    let h: Held = Held.some(xs)
    let v: []u8 = take(xs)
    return v.len - 65536
` + aggregateCollectionLoopV1,
			wantV2: aggregateCollectionConsumedV1,
		},
		{
			name: "g4_drop_after_literal_refused",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    let bag: Bag = Bag(items: xs)
    drop(xs)
    return bag.items[0].len - 65536
` + aggregateCollectionLoopV1,
			wantV2: "owned allocation 'xs' is released twice",
		},
		{
			// Rebinding the retired local would release the collection the
			// aggregate still reads.
			name: "g4_reassign_retired_source_refused",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    let bag: Bag = Bag(items: xs)
    xs = produce()
    return bag.items[0].len + xs[0].len - 131072
` + aggregateCollectionLoopV1,
			wantV2: aggregateCollectionConsumedV1,
		},
		{
			name: "g4_duplicate_field_source_refused",
			source: `struct Bag2:
    a: [][]u8
    b: [][]u8
` + aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    let bag: Bag2 = Bag2(a: xs, b: xs)
    return bag.a[0].len - 65536
` + aggregateCollectionLoopV1,
			wantV2: aggregateCollectionConsumedV1,
		},
		{
			// No local owns a collection a call left in a field, so nothing
			// would release it.
			name: "g4_call_source_refused",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    let bag: Bag = Bag(items: produce())
    return bag.items.len - 2
` + aggregateCollectionLoopV1,
			wantV2: aggregateCollectionSourceV1 + " (field 'items' of 'Bag')",
		},
		{
			name: "g4_enum_call_source_refused",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    let h: Held = Held.some(produce())
    return 0
` + aggregateCollectionLoopV1,
			wantV2: aggregateCollectionSourceV1 + " (payload 1 of 'Held.some')",
		},
		{
			name: "h3_return_and_consume_refused",
			source: aggregateCollectionTypesV1 + `
func make() -> Bag uses alloc, mem:
    var items: [][]u8 = produce()
    let bag: Bag = Bag(items: items)
    return bag
func size(bag: consume Bag) -> Int uses mem:
    return bag.items[1].len
func step() -> Int uses alloc, mem:
    let bag: Bag = make()
    return size(bag) - 65536
` + aggregateCollectionLoopV1,
			wantV2: aggregateCollectionBoundaryV1 +
				" (return type 'Bag' holds '[][]u8' at 'items')",
		},
		{
			name:             "h5_returned_struct_releases_once",
			source:           aggregateCollectionFieldReturnSourceV1,
			traceFieldReturn: true,
		},
		{
			name: "h5_uninitialized_element_refused",
			source: strings.Replace(aggregateCollectionFieldReturnSourceV1,
				"    let first: []u8 = fill()\n    xs[0] = first\n", "", 1),
			wantV2: "collection field result: producer backing length or element layout",
		},
		{
			name: "h5_second_caller_refused",
			source: aggregateCollectionFieldReturnSourceV1 + `
func extra() -> Int uses alloc, mem:
    let another: Bag = make()
    return another.items[0].len
`,
			wantV2: "collection field result: multiple callers",
		},
		{
			name: "h9_returned_struct_loop_refused",
			source: aggregateCollectionTypesV1 + `
func make() -> Bag uses alloc, mem:
    var items: [][]u8 = core.collection_new<[]u8>(2)
    let a: []u8 = fill()
    items[0] = a
    let b: []u8 = fill()
    items[1] = b
    let bag: Bag = Bag(items: items)
    return bag
func step() -> Int uses alloc, mem:
    let bag: Bag = make()
    return bag.items[1].len - 65536
` + aggregateCollectionLoopV1,
			wantV2: aggregateCollectionBoundaryV1,
		},
		{
			name: "h9a_returned_struct_once_refused",
			source: aggregateCollectionTypesV1 + `
func make() -> Bag uses alloc, mem:
    var items: [][]u8 = core.collection_new<[]u8>(2)
    let a: []u8 = fill()
    items[0] = a
    let b: []u8 = fill()
    items[1] = b
    let bag: Bag = Bag(items: items)
    return bag
func step() -> Int uses alloc, mem:
    let bag: Bag = make()
    return bag.items[1].len - 65536
func main() -> Int uses alloc, mem:
    return step()
`,
			wantV2: aggregateCollectionBoundaryV1,
		},
		{
			name: "h11_returned_struct_filled_by_field_refused",
			source: aggregateCollectionTypesV1 + `
func make() -> Bag uses alloc, mem:
    var items: [][]u8 = core.collection_new<[]u8>(2)
    var bag: Bag = Bag(items: items)
    let a: []u8 = fill()
    bag.items[0] = a
    let b: []u8 = fill()
    bag.items[1] = b
    return bag
func step() -> Int uses alloc, mem:
    let bag: Bag = make()
    return bag.items[1].len - 65536
` + aggregateCollectionLoopV1,
			wantV2: aggregateCollectionBoundaryV1,
		},
		{
			name: "h7_consume_parameter_refused",
			source: aggregateCollectionTypesV1 + `
func size(bag: consume Bag) -> Int uses mem:
    return bag.items[1].len
func main() -> Int uses alloc, mem:
    var items: [][]u8 = produce()
    let bag: Bag = Bag(items: items)
    return size(bag) - 65536
`,
			wantV2: aggregateCollectionBoundaryV1 +
				" (consume parameter 'bag' type 'Bag' holds '[][]u8' at 'items')",
		},
		{
			name: "boundary_throw_refused",
			source: aggregateCollectionTypesV1 + `
func make() -> Int throws Bag uses alloc, mem:
    var xs: [][]u8 = produce()
    throw Bag(items: xs)
func main() -> Int uses alloc, mem:
    return 0
`,
			wantV2: aggregateCollectionBoundaryV1 +
				" (throw type 'Bag' holds '[][]u8' at 'items')",
		},
		{
			name: "boundary_optional_return_refused",
			source: aggregateCollectionTypesV1 + `
func make() -> Bag? uses alloc, mem:
    var xs: [][]u8 = produce()
    let bag: Bag = Bag(items: xs)
    return bag
func main() -> Int uses alloc, mem:
    return 0
`,
			wantV2: aggregateCollectionBoundaryV1 +
				" (return type 'Bag?' holds '[][]u8' at 'items')",
		},
		{
			name: "boundary_nested_return_refused",
			source: aggregateCollectionTypesV1 + `
func make() -> Outer uses alloc, mem:
    var xs: [][]u8 = produce()
    let o: Outer = Outer(inner: Bag(items: xs), n: 1)
    return o
func main() -> Int uses alloc, mem:
    return 0
`,
			wantV2: aggregateCollectionBoundaryV1 +
				" (return type 'Outer' holds '[][]u8' at 'inner.items')",
		},
		{
			name: "boundary_enum_consume_refused",
			source: aggregateCollectionTypesV1 + `
func size(h: consume Held) -> Int uses mem:
    return 1
func main() -> Int uses alloc, mem:
    return 0
`,
			wantV2: aggregateCollectionBoundaryV1 +
				" (consume parameter 'h' type 'Held' holds '[][]u8' at 'some.0')",
		},
		{
			// The defer runs at the return, after the take emptied slot 0.
			name: "d1_defer_reads_taken_slot_refused",
			source: collectionFillSourceV1 + `
func produce() -> [][]u8 uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let first: []u8 = fill()
    xs[0] = first
    return xs
func inspect(xs: borrow [][]u8) -> Int:
    return xs[0].len
func step() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    defer:
        let n: Int = inspect(xs)
    let old: []u8 = xs[0]
    return old.len - 65536
func main() -> Int uses alloc, mem:
    return step()
`,
			wantV2: aggregateCollectionDeferV1,
		},
		{
			// The frame releases xs at its exit, so the caller would read
			// the borrowed Bag after release (r15: wrong result and a leak).
			name: "r15_borrow_return_local_refused",
			source: aggregateCollectionTypesV1 + `
func mk(seed: borrow Bag) -> borrow Bag uses alloc, mem:
    var xs: [][]u8 = produce()
    let bag: Bag = Bag(items: xs)
    return bag
func step() -> Int uses alloc, mem:
    var ys: [][]u8 = produce()
    let seed: Bag = Bag(items: ys)
    return mk(seed).items[0].len - 65536
` + aggregateCollectionLoopV1,
			wantV2: aggregateCollectionBorrowReturnV1 +
				" (return type 'Bag' holds '[][]u8'; 'bag' is a local of this frame)",
		},
		{
			name: "borrow_return_local_collection_refused",
			source: aggregateCollectionTypesV1 + `
func mk(seed: borrow [][]u8) -> borrow [][]u8 uses alloc, mem:
    var xs: [][]u8 = produce()
    return xs
func step() -> Int uses alloc, mem:
    var ys: [][]u8 = produce()
    return mk(ys)[0].len - 65536
` + aggregateCollectionLoopV1,
			wantV2: aggregateCollectionBorrowReturnV1 +
				" (return type '[][]u8' holds '[][]u8'; 'xs' is a local of this frame)",
		},
		{
			// The field write puts a collection this frame owns into the
			// copy of the borrowed parameter (wrong result before).
			name: "borrow_return_written_copy_refused",
			source: aggregateCollectionTypesV1 + `
func first(bag: borrow Bag) -> borrow Bag:
    return bag
func mk(bag: borrow Bag) -> borrow Bag uses alloc, mem:
    var xs: [][]u8 = produce()
    var c: Bag = bag
    c.items = xs
    return first(c)
func step() -> Int uses alloc, mem:
    var ys: [][]u8 = produce()
    let seed: Bag = Bag(items: ys)
    return mk(seed).items[0].len - 65536
` + aggregateCollectionLoopV1,
			wantV2: aggregateCollectionBorrowReturnV1 +
				" (return type 'Bag' holds '[][]u8'; 'c' is a local of this frame)",
		},
		{
			name: "optional_field_guarded_binding_refused",
			source: aggregateCollectionOptionalV1 + aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    let bag: OB = OB(items: xs)
    let v: []u8 = take(xs)
    return v.len - 65536
` + aggregateCollectionLoopV1,
			wantV2: aggregateOptionalCollectionV2,
		},
		{
			// A call result in an optional field had no owner (wrong result
			// before).
			name: "optional_field_call_source_refused",
			source: aggregateCollectionOptionalV1 + aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    let bag: OB = OB(items: produce())
    if let ys = bag.items:
        return ys[0].len - 65536
    return 5
` + aggregateCollectionLoopV1,
			wantV2: aggregateOptionalCollectionV2 + " (field 'items' of 'OB')",
		},
		{
			name: "admitted_borrow_return_parameter_paths",
			source: aggregateCollectionTypesV1 + `
func first(bag: borrow Bag) -> borrow Bag:
    return bag
func again(bag: borrow Bag) -> borrow Bag:
    return first(bag)
func items(bag: borrow Bag) -> borrow [][]u8:
    return bag.items
func inner(o: borrow Outer) -> borrow Bag:
    return o.inner
func wrap(xs: borrow [][]u8) -> borrow Bag:
    return Bag(items: xs)
func step() -> Int uses alloc, mem:
    var ys: [][]u8 = produce()
    let seed: Bag = Bag(items: ys)
    let a: Int = again(seed).items[0].len + items(seed)[1].len
    let b: Int = wrap(items(seed)).items[1].len
    let o: Outer = Outer(inner: seed, n: 1)
    let c: Int = inner(o).items[0].len
    return a + b + c - 262144
` + aggregateCollectionLoopV1,
		},
		{
			name: "admitted_optional_field_none",
			source: aggregateCollectionOptionalV1 + aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    let bag: OB = OB(items: none)
    if let ys = bag.items:
        return 7
    return 0
` + aggregateCollectionLoopV1,
		},
		{
			// Reads only through the aggregate, inside the owning frame.
			name: "admitted_literal_reads_through_field",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    let bag: Bag = Bag(items: xs)
    return bag.items[0].len + bag.items[1].len - 131072
` + aggregateCollectionLoopV1,
		},
		{
			name: "admitted_nested_aggregate_from_local",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    let bag: Bag = Bag(items: xs)
    let o: Outer = Outer(inner: bag, n: 1)
    return o.inner.items[1].len + o.n - 65537
` + aggregateCollectionLoopV1,
		},
		{
			name: "admitted_borrow_inout_and_borrow_return",
			source: aggregateCollectionTypesV1 + `
func count(bag: borrow Bag) -> Int uses mem:
    return bag.items.len
func bump(bag: inout Bag) -> Int uses mem:
    return bag.items[0].len
func pick(bag: borrow Bag) -> borrow Bag uses mem:
    return bag
func step() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    var bag: Bag = Bag(items: xs)
    let n: Int = count(bag) + bump(bag)
    return n + pick(bag).items[1].len - 131074
` + aggregateCollectionLoopV1,
		},
		{
			name: "admitted_enum_payload_from_local",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    let h: Held = Held.some(xs)
    return 0
` + aggregateCollectionLoopV1,
		},
		{
			// A borrowed collection stays its caller's; the aggregate only
			// aliases it inside this frame.
			name: "admitted_borrowed_source_stays_available",
			source: aggregateCollectionTypesV1 + `
func view(xs: borrow [][]u8) -> Int uses mem:
    let bag: Bag = Bag(items: xs)
    return bag.items[0].len + xs[1].len
func step() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    return view(xs) - 131072
` + aggregateCollectionLoopV1,
		},
		{
			name: "admitted_defer_reads_length_only",
			source: collectionFillSourceV1 + `
func produce() -> [][]u8 uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let first: []u8 = fill()
    xs[0] = first
    return xs
func step() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    defer:
        let n: Int = xs.len
    let old: []u8 = xs[0]
    return old.len - 65536
` + aggregateCollectionLoopV1,
		},
		{
			// The aggregate leaves no release binding: ys is released at the
			// end of the if block while the outer h still holds its storage.
			name: "scope_escape_enum_payload_inner_if",
			source: aggregateCollectionTypesV1 + aggregateCollectionReadHeldV1 + `
func step() -> Int uses alloc, mem:
    var k: Int = 1
    var h: Held = Held.empty
    if k > 0:
        var ys: [][]u8 = produce()
        h = Held.some(ys)
    return readh(h)
` + aggregateCollectionLoopV1,
			wantV2: aggregateCollectionScopeV1 +
				" ('h' outlives 'ys', which is released at the end of its inner scope)",
		},
		{
			name: "scope_escape_enum_payload_loop_body",
			source: aggregateCollectionTypesV1 + aggregateCollectionReadHeldV1 + `
func step() -> Int uses alloc, mem:
    var h: Held = Held.empty
    var k: Int = 0
    while k < 1:
        var ys: [][]u8 = produce()
        h = Held.some(ys)
        k = k + 1
    return readh(h)
` + aggregateCollectionLoopV1,
			wantV2: aggregateCollectionScopeV1 + " ('h' outlives 'ys'",
		},
		{
			name: "scope_escape_inner_enum_local",
			source: aggregateCollectionTypesV1 + aggregateCollectionReadHeldV1 + `
func step() -> Int uses alloc, mem:
    var k: Int = 1
    var h: Held = Held.empty
    if k > 0:
        var ys: [][]u8 = produce()
        var t: Held = Held.some(ys)
        h = t
    return readh(h)
` + aggregateCollectionLoopV1,
			wantV2: aggregateCollectionScopeV1 + " ('h' outlives 't'",
		},
		{
			name: "scope_escape_inner_struct_local",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var k: Int = 1
    var zs: [][]u8 = produce()
    var b: Bag = Bag(items: zs)
    if k > 0:
        var ys: [][]u8 = produce()
        var t: Bag = Bag(items: ys)
        b = t
    return b.items[0].len + b.items[1].len - 131072
` + aggregateCollectionLoopV1,
			wantV2: aggregateCollectionScopeV1 + " ('b' outlives 't'",
		},
		{
			name: "scope_escape_outer_struct_field",
			source: aggregateCollectionWrapV1 + aggregateCollectionTypesV1 +
				aggregateCollectionReadHeldV1 + `
func step() -> Int uses alloc, mem:
    var k: Int = 1
    var w: W = W(h: Held.empty, n: 0)
    if k > 0:
        var ys: [][]u8 = produce()
        w.h = Held.some(ys)
    return readh(w.h)
` + aggregateCollectionLoopV1,
			wantV2: aggregateCollectionScopeV1 + " ('w' outlives 'ys'",
		},
		{
			name: "scope_escape_outer_optional",
			source: aggregateCollectionTypesV1 + aggregateCollectionReadHeldV1 + `
func step() -> Int uses alloc, mem:
    var k: Int = 1
    var o: Held? = none
    if k > 0:
        var ys: [][]u8 = produce()
        o = Held.some(ys)
    if let h = o:
        return readh(h)
    return 1
` + aggregateCollectionLoopV1,
			wantV2: aggregateCollectionScopeV1 + " ('o' outlives 'ys'",
		},
		{
			name: "scope_escape_inout_parameter",
			source: aggregateCollectionTypesV1 + aggregateCollectionReadHeldV1 + `
func put(h: inout Held) -> Int uses alloc, mem:
    var ys: [][]u8 = produce()
    h = Held.some(ys)
    return 0
func step() -> Int uses alloc, mem:
    var h: Held = Held.empty
    let z: Int = put(h)
    return readh(h) + z
` + aggregateCollectionLoopV1,
			wantV2: aggregateCollectionScopeV1 + " ('h' is an inout parameter " +
				"that outlives this frame and cannot hold the collection of 'ys')",
		},
		{
			name: "admitted_scope_outer_source_inner_assign",
			source: aggregateCollectionTypesV1 + aggregateCollectionReadHeldV1 + `
func step() -> Int uses alloc, mem:
    var k: Int = 1
    var h: Held = Held.empty
    var ys: [][]u8 = produce()
    if k > 0:
        h = Held.some(ys)
    return readh(h)
` + aggregateCollectionLoopV1,
		},
		{
			name: "admitted_scope_inner_source_inner_target",
			source: aggregateCollectionTypesV1 + aggregateCollectionReadHeldV1 + `
func step() -> Int uses alloc, mem:
    var k: Int = 1
    var r: Int = 1
    if k > 0:
        var ys: [][]u8 = produce()
        var h: Held = Held.empty
        h = Held.some(ys)
        r = readh(h)
    return r
` + aggregateCollectionLoopV1,
		},
		{
			name: "admitted_scope_same_scope_reassign",
			source: aggregateCollectionTypesV1 + aggregateCollectionReadHeldV1 + `
func step() -> Int uses alloc, mem:
    var zs: [][]u8 = produce()
    var h: Held = Held.some(zs)
    var ys: [][]u8 = produce()
    h = Held.some(ys)
    return readh(h)
` + aggregateCollectionLoopV1,
		},
		{
			name: "admitted_scope_inner_aggregate_read_inside",
			source: aggregateCollectionTypesV1 + aggregateCollectionReadHeldV1 + `
func step() -> Int uses alloc, mem:
    var k: Int = 1
    var h: Held = Held.empty
    if k > 0:
        var ys: [][]u8 = produce()
        let t: Held = Held.some(ys)
        return readh(t)
    return readh(h)
` + aggregateCollectionLoopV1,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			sourcePath := filepath.Join(dir, "main.tetra")
			if err := os.WriteFile(sourcePath, []byte(test.source), 0o644); err != nil {
				t.Fatal(err)
			}
			if test.traceFieldReturn {
				for _, route := range []struct {
					name   string
					policy compiler.MemoryRuntimePolicy
				}{
					{"auto", compiler.MemoryRuntimeAuto},
					{"forced_v2", compiler.MemoryRuntimeV2},
				} {
					t.Run(route.name, func(t *testing.T) {
						path := filepath.Join(dir, route.name)
						stats, err := compiler.BuildFileWithStatsOpt(
							sourcePath, path, "linux-x64", compiler.BuildOptions{
								Jobs: 1, MemoryRuntimePolicy: route.policy,
							},
						)
						if err != nil {
							t.Fatal(err)
						}
						if stats == nil || stats.MemoryRuntimeSelection == nil {
							t.Fatal("missing memory-runtime selection")
						}
						selection := stats.MemoryRuntimeSelection
						if selection.SelectedRoute != "v2" || selection.V2Refusal != "" {
							t.Fatalf("selected route: %+v", selection)
						}
						testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 3)
					})
				}
				return
			}
			v2Path := filepath.Join(dir, "v2")
			_, v2Err := compiler.BuildFileWithStatsOpt(
				sourcePath,
				v2Path,
				"linux-x64",
				compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
			)
			if test.wantV2 != "" {
				if v2Err == nil || !strings.Contains(v2Err.Error(), test.wantV2) {
					t.Fatalf("v2 build error = %v, want %q", v2Err, test.wantV2)
				}
				return
			}
			if v2Err != nil {
				t.Fatalf("v2 build: %v\nsource:\n%s", v2Err, test.source)
			}
			const maxResidentKB = 64 * 1024
			runIsolatedNativeRSSV1(t, t.Name(), v2Path, 1600000, maxResidentKB)
		})
	}
}

func TestAggregateCollectionConsumerRefusalsV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const message = `enum Msg:
    case bag(Bag)
    case outer(Outer)
    case maybe(Bag?)
    case empty
`
	const sendBody = `    var xs: [][]u8 = produce()
    let b: Bag = Bag(items: xs)
    let s: Int = core.send_typed(core.self(), Msg.bag(b))
`
	for _, test := range []struct{ name, source, want string }{
		{"send_undelivered", message + aggregateCollectionTypesV1 +
			"func main() -> Int uses actors, alloc, mem:\n" + sendBody +
			"    return s - s\n", aggregateCollectionBoundaryV1},
		{"send_recv_same_frame", message + aggregateCollectionTypesV1 +
			"func main() -> Int uses actors, alloc, mem:\n" + sendBody +
			"    let m: Msg = core.recv_typed<Msg>()\n    return s - s\n", aggregateCollectionBoundaryV1},
		{"send_recv_other_frame", message + aggregateCollectionTypesV1 +
			"func sendit() -> Int uses actors, alloc, mem:\n" + sendBody +
			`    return s
func main() -> Int uses actors, alloc, mem:
    let s: Int = sendit()
    let m: Msg = core.recv_typed<Msg>()
    match m:
    case Msg.bag(b):
        return b.items[0].len - 65536
    case _:
        return 7
`, aggregateCollectionBoundaryV1},
		{"send_nested_struct", message + aggregateCollectionTypesV1 +
			`func main() -> Int uses actors, alloc, mem:
    var xs: [][]u8 = produce()
    let b: Bag = Bag(items: xs)
    let o: Outer = Outer(inner: b, n: 0)
    return core.send_typed(core.self(), Msg.outer(o))
`, aggregateCollectionBoundaryV1},
		{"send_optional_struct", message + aggregateCollectionTypesV1 +
			`func main() -> Int uses actors, alloc, mem:
    var xs: [][]u8 = produce()
    let b: Bag = Bag(items: xs)
    let o: Bag? = b
    return core.send_typed(core.self(), Msg.maybe(o))
`, aggregateCollectionBoundaryV1},
		{"optional_local_source_reuse", aggregateCollectionTypesV1 +
			`func main() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    let o: [][]u8? = xs
    let v: []u8 = take(xs)
    return v.len
`, "cannot use consumed value 'xs'"},
		{"optional_assignment_source_reuse", aggregateCollectionTypesV1 +
			`func main() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    var o: [][]u8? = none
    o = xs
    let v: []u8 = take(xs)
    return v.len
`, "cannot use consumed value 'xs'"},
		{"optional_collection_consume", aggregateCollectionTypesV1 +
			`func consume_optional(xs: consume [][]u8?) -> Int uses mem:
    return 0
func main() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    let o: [][]u8? = xs
    return consume_optional(o)
`, aggregateCollectionBoundaryV1},
		{"optional_field_without_source_reuse",
			aggregateCollectionOptionalV1 + aggregateCollectionTypesV1 +
				`func main() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    let b: OB = OB(items: xs)
    return 0
`, aggregateOptionalCollectionV2},
		{"generic_source_form_boundary", `struct Box<T>:
    value: T
` + aggregateCollectionTypesV1 + `func consume_box(b: consume Box<[][]u8>) -> Int:
    return 0
func main() -> Int:
    return 0
`, aggregateCollectionBoundaryV1 +
			" (consume parameter 'b' type 'Box<[][]u8>' holds '[][]u8' at 'value')"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "main.tetra")
			if err := os.WriteFile(path, []byte(test.source), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, lane := range []struct {
				name string
				v2   bool
				want string
			}{{"v2", true, test.want}, {"default", false, "array element types are not supported yet"}} {
				_, err := compiler.BuildFileWithStatsOpt(path, filepath.Join(dir, lane.name), "linux-x64",
					compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: lane.v2})
				if err == nil || !strings.Contains(err.Error(), lane.want) {
					t.Fatalf("%s build = %v, want %q", lane.name, err, lane.want)
				}
			}
		})
	}
}

// TestAggregateCollectionFieldDefaultLaneV1 keeps the default lane: every
// shape is refused by an aggregate collection rule with --memory-runtime-v2
// and still builds without it, where the auto memory-runtime route checks it.
func TestAggregateCollectionFieldDefaultLaneV1(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const bag = `struct Bag:
    items: [][]u8
`
	for _, test := range []struct {
		name, source, wantV2 string
		needsReleasingHeap   bool
	}{
		{
			name: "boundary_consume_parameter",
			source: bag + `func take(bag: consume Bag) -> Int:
    return 0
func main() -> Int:
    return 0
`,
			wantV2: aggregateCollectionBoundaryV1,
		},
		{
			name: "boundary_return",
			source: bag + `func pass(bag: consume Bag) -> Bag:
    return bag
func main() -> Int:
    return 0
`,
			wantV2: aggregateCollectionBoundaryV1,
		},
		{
			name: "source_retirement",
			source: bag + `func f(xs: consume [][]u8) -> Int:
    let b: Bag = Bag(items: xs)
    return xs.len
func main() -> Int:
    return 0
`,
			wantV2: aggregateCollectionConsumedV1,
		},
		{
			name: "call_source",
			source: bag + `func g(xs: consume [][]u8) -> [][]u8:
    return xs
func f(xs: consume [][]u8) -> Int:
    let b: Bag = Bag(items: g(xs))
    return b.items.len
func main() -> Int:
    return 0
`,
			wantV2: aggregateCollectionSourceV1,
		},
		{
			name: "defer_replay",
			source: collectionFillSourceV1 + `
func produce() -> [][]u8 uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let first: []u8 = fill()
    xs[0] = first
    return xs
func inspect(xs: borrow [][]u8) -> Int:
    return xs[0].len
func step() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    defer:
        let n: Int = inspect(xs)
    let old: []u8 = xs[0]
    return old.len - 65536
func main() -> Int uses alloc, mem:
    return step()
`,
			wantV2:             aggregateCollectionDeferV1,
			needsReleasingHeap: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			sourcePath := filepath.Join(dir, "main.tetra")
			if err := os.WriteFile(sourcePath, []byte(test.source), 0o644); err != nil {
				t.Fatal(err)
			}
			_, v2Err := compiler.BuildFileWithStatsOpt(
				sourcePath,
				filepath.Join(dir, "v2"),
				"linux-x64",
				compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
			)
			if v2Err == nil || !strings.Contains(v2Err.Error(), test.wantV2) {
				t.Fatalf("v2 build error = %v, want %q", v2Err, test.wantV2)
			}
			if test.needsReleasingHeap {
				requireAutoAllocatorRefusal(t, test.source, test.wantV2)
				return
			}
			output := filepath.Join(dir, "program")
			if _, err := compiler.BuildFileWithStatsOpt(
				sourcePath,
				output,
				"linux-x64",
				compiler.BuildOptions{Jobs: 1},
			); err != nil {
				t.Fatalf("heap-free default build: %v", err)
			}
		})
	}
}
