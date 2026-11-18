package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func TestCollectionOwnershipRejectsUnsoundSlotMovesV1(t *testing.T) {
	for _, test := range []struct {
		name, source, want string
	}{
		{
			name: "mutable index cannot identify a restored slot",
			source: `func transfer(xs: inout [][]u8, fresh: consume []u8) -> []u8:
    var i: Int = 0
    let old: []u8 = xs[i]
    i = i + 1
    xs[i] = fresh
    return old
func main() -> Int:
    return 0
`,
			want: "collection element take requires a stable index",
		},
		{
			name: "immutable index can alias another slot key",
			source: `func transfer(xs: inout [][]u8, fresh: consume []u8, i: Int) -> []u8:
    let old: []u8 = xs[i]
    xs[i] = fresh
    return old
func main() -> Int:
    return 0
`,
			want: "collection element take requires a stable index",
		},
		{
			name: "identifier can alias literal taken slot",
			source: `func take_twice(xs: consume [][]u8) -> Int:
    let i: Int = 0
    let first: []u8 = xs[0]
    let second: []u8 = xs[i]
    return first.len + second.len
func main() -> Int:
    return 0
`,
			want: "inout collection element must be restored on every exit",
		},
		{
			name: "hex literal aliases decimal taken slot",
			source: `func take_twice(xs: consume [][]u8) -> Int:
    let first: []u8 = xs[0]
    let second: []u8 = xs[0x0]
    return first.len + second.len
func main() -> Int:
    return 0
`,
			want: "collection element is already empty",
		},
		{
			name: "assigned take records empty slot",
			source: `func take_twice(xs: consume [][]u8) -> Int uses alloc, mem:
    var first: []u8 = core.make_u8(1)
    first = xs[0]
    let second: []u8 = xs[0]
    return first.len + second.len
func main() -> Int:
    return 0
`,
			want: "collection element is already empty",
		},
		{
			name: "borrowed replacement revokes local take authority",
			source: `func steal(xs: borrow [][]u8) -> Int uses alloc, mem:
    var ys: [][]u8 = core.collection_new<[]u8>(1)
    ys = xs
    let old: []u8 = ys[0]
    return old.len
func main() -> Int:
    return 0
`,
			want: "collection element take requires consume, inout, or local ownership",
		},
		{
			name: "borrowed call result cannot grant take authority",
			source: `func view(xs: borrow [][]u8) -> borrow [][]u8:
    return xs
func steal(xs: borrow [][]u8) -> Int:
    let ys: [][]u8 = view(xs)
    let bad: []u8 = ys[0]
    return bad.len
func main() -> Int:
    return 0
`,
			want: "collection element take requires consume, inout, or local ownership",
		},
		{
			name: "borrowed call result blocks source take before aliased read",
			source: `func view(xs: borrow [][]u8) -> borrow [][]u8:
    return xs
func main() -> Int uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let fresh: []u8 = core.make_u8(2)
    xs[0] = fresh
    let ys: [][]u8 = view(xs)
    let old: []u8 = xs[0]
    return ys[0].len + old.len
`,
			want: "collection element take requires unaliased collection ownership",
		},
		{
			name: "borrowed call result blocks source take before aliased move",
			source: `func view(xs: borrow [][]u8) -> borrow [][]u8:
    return xs
func main() -> Int uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let fresh: []u8 = core.make_u8(2)
    xs[0] = fresh
    let ys: [][]u8 = view(xs)
    let old: []u8 = xs[0]
    let again: []u8 = ys[0]
    return old.len + again.len
`,
			want: "collection element take requires unaliased collection ownership",
		},
		{
			name: "consumed collection cannot take one slot twice",
			source: `func take_twice(xs: consume [][]u8) -> Int:
    let first: []u8 = xs[0]
    let second: []u8 = xs[0]
    return first.len + second.len
func main() -> Int:
    return 0
`,
			want: "collection element is already empty",
		},
		{
			name: "local collection cannot take one slot twice",
			source: `func main() -> Int uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let value: []u8 = core.make_u8(2)
    xs[0] = value
    let first: []u8 = xs[0]
    let second: []u8 = xs[0]
    return first.len + second.len
`,
			want: "collection element is already empty",
		},
		{
			name: "consumed collection cannot read an empty slot",
			source: `func read_after_take(xs: consume [][]u8) -> Int:
    let first: []u8 = xs[0]
    return xs[0].len + first.len
func main() -> Int:
    return 0
`,
			want: "collection element is already empty",
		},
		{
			name: "inout collection cannot read before refill",
			source: `func read_before_refill(xs: inout [][]u8, fresh: consume []u8) -> Int:
    let old: []u8 = xs[0]
    let length: Int = xs[0].len
    xs[0] = fresh
    return old.len + length
func main() -> Int:
    return 0
`,
			want: "collection element is already empty",
		},
		{
			name: "collection move cannot hide an empty slot",
			source: `func move_after_take(xs: consume [][]u8) -> Int:
    let first: []u8 = xs[0]
    let moved: [][]u8 = xs
    return moved[0].len + first.len
func main() -> Int:
    return 0
`,
			want: "collection element must be restored before moving collection",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			program, err := frontend.Parse([]byte(test.source))
			if err != nil {
				t.Fatal(err)
			}
			_, err = checkReleaseDataflowLaneV1(program, true)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Check = %v, want %q", err, test.want)
			}
		})
	}
}

func TestCollectionOwnershipAcceptsProvenSlotMovesV1(t *testing.T) {
	for _, test := range []struct {
		name, source string
	}{
		{
			name: "literal inout take and refill",
			source: `func transfer(xs: inout [][]u8, fresh: consume []u8) -> []u8:
    let old: []u8 = xs[0]
    xs[0] = fresh
    return old
func main() -> Int:
    return 0
`,
		},
		{
			name: "single consumed take",
			source: `func take(xs: consume [][]u8) -> []u8:
    return xs[0]
func main() -> Int:
    return 0
`,
		},
		{
			name: "local owned producer call grants take authority",
			source: `func produce() -> [][]u8 uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let fresh: []u8 = core.make_u8(2)
    xs[0] = fresh
    return xs
func main() -> Int uses alloc, mem:
    let xs: [][]u8 = produce()
    let old: []u8 = xs[0]
    return old.len
`,
		},
		{
			name: "owned collection move grants destination take authority",
			source: `func inspect(xs: consume [][]u8) -> Int:
    let ys: [][]u8 = xs
    let old: []u8 = ys[0]
    return old.len
func main() -> Int:
    return 0
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			program, err := frontend.Parse([]byte(test.source))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := checkReleaseDataflowLaneV1(program, true); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// checkCollectionOwnershipV2 runs the explicit V2 release lane, the only lane
// that admits closure-record collections, so a slot restore in a leafless
// element reaches the hole-walker put.
func checkCollectionOwnershipV2(t *testing.T, source string) error {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "collection-ownership.tetra")
	if err != nil {
		t.Fatal(err)
	}
	_, err = CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	return err
}

// A take that opens a collection hole fires when the taken element type owns
// collection leaves; the restoring put must close that hole on the same
// predicate. A leafless element (an Int-capturing closure record) reports no
// layout leaf, so before the symmetry fix its restore was skipped and a second
// read failed "collection element is already empty". The leaf-bearing element
// (a String capture) already recorded its restore and stays admitted.
func TestCollectionOwnershipLeaflessSlotRestoreV1(t *testing.T) {
	const holder = `struct Holder:
    cb: fn() -> Int
`
	body := func(capture string) string {
		return holder + `func main() -> Int uses alloc, mem:
` + capture + `    var values: []Holder = core.collection_new<Holder>(1)
    values[0] = Holder(cb: callback)
    let taken: Holder = values[0]
    let r: Int = taken.cb()
    values[0] = taken
    return values[0].cb() + r - 6
`
	}
	for _, test := range []struct{ name, capture string }{
		{"leafless int capture", `    let k: Int = 3
    let callback: fn() -> Int = fn() -> Int:
        return k
`},
		{"leaf-bearing string capture", `    let text: String = "abc".copy()
    let callback: fn() -> Int = fn() -> Int:
        return text.len
`},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := checkCollectionOwnershipV2(t, body(test.capture)); err != nil {
				t.Fatalf("Check = %v, want admitted", err)
			}
		})
	}
}

// A borrow callee that observes the same collection element twice without a
// take-restore (`values[0].cb() + values[0].cb()`) is not a hole-walker restore
// and stays refused by the enum-collection take check (owned by
// collection_enum_source_v8.go, outside this lane). The leafless-slot restore
// symmetry fix must not admit this double-observe shape; it keeps a correct
// typed refusal for both the leafless Int capture and the leaf-bearing String
// capture.
func TestCollectionOwnershipDoubleObserveBorrowRefusedV1(t *testing.T) {
	const holder = `struct Holder:
    cb: fn() -> Int
func run(values: borrow []Holder) -> Int:
    return values[0].cb() + values[0].cb()
`
	body := func(capture string) string {
		return holder + `func main() -> Int uses alloc, mem:
` + capture + `    var values: []Holder = core.collection_new<Holder>(1)
    values[0] = Holder(cb: callback)
    return run(values) - 6
`
	}
	const want = "enum collection take requires a locally initialized stable slot"
	for _, test := range []struct{ name, capture string }{
		{"leafless int capture", `    let k: Int = 3
    let callback: fn() -> Int = fn() -> Int:
        return k
`},
		{"leaf-bearing string capture", `    let text: String = "abc".copy()
    let callback: fn() -> Int = fn() -> Int:
        return text.len
`},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkCollectionOwnershipV2(t, body(test.capture))
			if err == nil {
				t.Fatalf("Check = nil, want refused with %q", want)
			}
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("Check = %v, want refusal containing %q", err, want)
			}
		})
	}
}
