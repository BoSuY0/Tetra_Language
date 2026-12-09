package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
)

// checkAggregateCollectionLaneV1 checks program on the canonical release
// lane. explicit selects an explicit V2 memory runtime build; without it the
// options match the default lane's auto memory-runtime route.
func checkAggregateCollectionLaneV1(
	program *frontend.Program,
	explicit bool,
) (*CheckedProgram, error) {
	file := &frontend.FileAST{
		Enums: program.Enums, Structs: program.Structs, Funcs: program.Funcs,
	}
	return CheckWorldOpt(&module.World{
		Files:    []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{"": file},
	}, CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2:     explicit,
	})
}

func TestAggregateCollectionLeafV1(t *testing.T) {
	types := map[string]*TypeInfo{
		"[]u8":   {Name: "[]u8", Kind: TypeSlice, ElemType: "u8"},
		"[]u8?":  {Name: "[]u8?", Kind: TypeOptional, ElemType: "[]u8"},
		"[]i64":  {Name: "[]i64", Kind: TypeSlice, ElemType: "i64"},
		"[][]u8": {Name: "[][]u8", Kind: TypeSlice, ElemType: "[]u8"},
		"[][]u8?": {
			Name: "[][]u8?", Kind: TypeOptional, ElemType: "[][]u8",
		},
		"Buffer": {Name: "Buffer", Kind: TypeStruct, Fields: []FieldInfo{
			{Name: "bytes", TypeName: "[]u8?"},
			{Name: "raw", TypeName: "[]u8"},
		}},
		"Bag": {Name: "Bag", Kind: TypeStruct, Fields: []FieldInfo{
			{Name: "n", TypeName: "i32"},
			{Name: "items", TypeName: "[][]u8"},
		}},
		"Bag?":   {Name: "Bag?", Kind: TypeOptional, ElemType: "Bag"},
		"[2]Bag": {Name: "[2]Bag", Kind: TypeArray, ElemType: "Bag"},
		"Outer": {Name: "Outer", Kind: TypeStruct, Fields: []FieldInfo{
			{Name: "inner", TypeName: "Bag"},
		}},
		"Wide": {Name: "Wide", Kind: TypeStruct, Fields: []FieldInfo{
			{Name: "values", TypeName: "[]i64"},
		}},
		"Maybe": {Name: "Maybe", Kind: TypeStruct, Fields: []FieldInfo{
			{Name: "items", TypeName: "[][]u8?"},
		}},
		"Generic": {Name: "Generic", Kind: TypeStruct, Fields: []FieldInfo{
			{Name: "items", TypeName: "[]T"},
		}},
		"Held": {Name: "Held", Kind: TypeEnum, EnumCases: []EnumCaseInfo{
			{Name: "empty"},
			{Name: "some", PayloadTypes: []string{"i32", "[][]u8"}},
		}},
		"Node": {Name: "Node", Kind: TypeStruct, Fields: []FieldInfo{
			{Name: "next", TypeName: "Node?"},
		}},
		"Node?": {Name: "Node?", Kind: TypeOptional, ElemType: "Node"},
	}
	tests := []struct {
		typeName   string
		path       string
		collection string
	}{
		{"Bag", "items", "[][]u8"},
		{"Bag?", "items", "[][]u8"},
		{"[2]Bag", "items", "[][]u8"},
		{"Outer", "inner.items", "[][]u8"},
		{"Wide", "values", "[]i64"},
		{"Maybe", "items", "[][]u8"},
		{"Held", "some.1", "[][]u8"},
		// A flat owned allocation slice is not a collection, optional or not.
		{"Buffer", "", ""},
		// An unresolved generic element has no checked collection type.
		{"Generic", "", ""},
		// A bare collection reaches no collection through an aggregate.
		{"[][]u8", "", ""},
		{"Node", "", ""},
	}
	for _, test := range tests {
		path, collection, held := aggregateCollectionLeafV1(test.typeName, types, map[string]bool{})
		if held != (test.path != "") || path != test.path || collection != test.collection {
			t.Errorf(
				"%s: got (%q, %q, %v), want (%q, %q)",
				test.typeName, path, collection, held, test.path, test.collection,
			)
		}
	}
}

// TestAggregateCollectionFieldCheckV1 runs the checker on the canonical lane
// of an explicit V2 build: an aggregate retires the local it takes, a
// collection field needs a named local source, the aggregate cannot cross the
// frame boundary, a borrowed return of a collection names only parameter
// storage, and a pending defer is replayed against the holes of every exit it
// runs at.
func TestAggregateCollectionFieldCheckV1(t *testing.T) {
	const bag = `struct Bag:
    items: [][]u8
struct Outer:
    inner: Bag
struct OB:
    items: [][]u8?
enum Held:
    case some([][]u8)
    case empty
struct W:
    h: Held
    n: Int
struct Box<T>:
    value: T
func make() -> [][]u8 uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let first: []u8 = core.make_u8(2)
    xs[0] = first
    return xs
`
	for _, test := range []struct {
		name, source, want string
	}{
		{
			name: "literal retires its source",
			source: bag + `func main() -> Int uses alloc, mem:
    var xs: [][]u8 = make()
    let b: Bag = Bag(items: xs)
    return xs.len + b.items.len
`,
			want: "cannot use consumed value 'xs'",
		},
		{
			name: "enum payload retires its source",
			source: bag + `func main() -> Int uses alloc, mem:
    var xs: [][]u8 = make()
    let h: Held = Held.some(xs)
    return xs.len
`,
			want: "cannot use consumed value 'xs'",
		},
		{
			name: "call source has no owning local",
			source: bag + `func main() -> Int uses alloc, mem:
    let b: Bag = Bag(items: make())
    return b.items.len
`,
			want: aggregateCollectionSourceDiagnosticV1,
		},
		{
			name: "aggregate cannot be returned",
			source: bag + `func wrap(xs: consume [][]u8) -> Bag:
    return Bag(items: xs)
func main() -> Int:
    return 0
`,
			want: aggregateCollectionBoundaryDiagnosticV1,
		},
		{
			name: "consumed struct field take",
			source: bag + `func take(bag: consume Bag) -> []u8:
    let x: []u8 = bag.items[0]
    return x
func main() -> Int:
    return 0
`,
			want: aggregateCollectionBoundaryDiagnosticV1,
		},
		{
			name: "optional field needs a guarded release binding",
			source: bag + `func main() -> Int uses alloc, mem:
    var xs: [][]u8 = make()
    let b: OB = OB(items: xs)
    return xs.len
`,
			want: aggregateOptionalCollectionDiagnosticV1,
		},
		{
			name: "optional field call source has no owning local",
			source: bag + `func main() -> Int uses alloc, mem:
    let b: OB = OB(items: make())
    return 0
`,
			want: aggregateOptionalCollectionDiagnosticV1 + " (field 'items' of 'OB')",
		},
		{
			name: "borrowed return of a local aggregate",
			source: bag + `func mk(seed: borrow Bag) -> borrow Bag uses alloc, mem:
    var xs: [][]u8 = make()
    let b: Bag = Bag(items: xs)
    return b
func main() -> Int:
    return 0
`,
			want: borrowedCollectionReturnDiagnosticV1 +
				" (return type 'Bag' holds '[][]u8'; 'b' is a local of this frame)",
		},
		{
			name: "borrowed return of a local collection",
			source: bag + `func mk(seed: borrow [][]u8) -> borrow [][]u8 uses alloc, mem:
    var xs: [][]u8 = make()
    return xs
func main() -> Int:
    return 0
`,
			want: borrowedCollectionReturnDiagnosticV1,
		},
		{
			// The copy is borrowed from the parameter until the field write
			// puts a collection this frame owns into it.
			name: "borrowed return of a written copy",
			source: bag + `func mk(seed: borrow Bag) -> borrow Bag uses alloc, mem:
    var xs: [][]u8 = make()
    var c: Bag = seed
    c.items = xs
    return c
func main() -> Int:
    return 0
`,
			want: borrowedCollectionReturnDiagnosticV1 +
				" (return type 'Bag' holds '[][]u8'; 'c' is a local of this frame)",
		},
		{
			name: "borrowed return through a call of a local",
			source: bag + `func first(b: borrow Bag) -> borrow Bag:
    return b
func mk(seed: borrow Bag) -> borrow Bag uses alloc, mem:
    var xs: [][]u8 = make()
    let b: Bag = Bag(items: xs)
    return first(b)
func main() -> Int:
    return 0
`,
			want: borrowedCollectionReturnDiagnosticV1,
		},
		{
			// The B4e use after free: ys is released at the end of the if
			// body while the outer h still holds its storage.
			name: "enum payload escapes an inner scope",
			source: bag + `func main() -> Int uses alloc, mem:
    var h: Held = Held.empty
    var k: Int = 0
    if k == 0:
        var ys: [][]u8 = make()
        h = Held.some(ys)
    return k
`,
			want: aggregateCollectionScopeDiagnosticV1 +
				" ('h' outlives 'ys', which is released at the end of its inner scope)",
		},
		{
			name: "enum payload escapes a loop body",
			source: bag + `func main() -> Int uses alloc, mem:
    var h: Held = Held.empty
    var k: Int = 0
    while k < 1:
        var ys: [][]u8 = make()
        h = Held.some(ys)
        k = k + 1
    return k
`,
			want: aggregateCollectionScopeDiagnosticV1,
		},
		{
			name: "inner aggregate local escapes by whole assignment",
			source: bag + `func main() -> Int uses alloc, mem:
    var zs: [][]u8 = make()
    var b: Bag = Bag(items: zs)
    var k: Int = 0
    if k == 0:
        var ys: [][]u8 = make()
        var t: Bag = Bag(items: ys)
        b = t
    return b.items.len
`,
			want: aggregateCollectionScopeDiagnosticV1 + " ('b' outlives 't'",
		},
		{
			name: "enum payload escapes into a field of an outer struct",
			source: bag + `func main() -> Int uses alloc, mem:
    var w: W = W(h: Held.empty, n: 0)
    var k: Int = 0
    if k == 0:
        var ys: [][]u8 = make()
        w.h = Held.some(ys)
    return k
`,
			want: aggregateCollectionScopeDiagnosticV1 + " ('w' outlives 'ys'",
		},
		{
			name: "enum payload escapes into an outer optional",
			source: bag + `func main() -> Int uses alloc, mem:
    var o: Held? = none
    var k: Int = 0
    if k == 0:
        var ys: [][]u8 = make()
        o = Held.some(ys)
    return k
`,
			want: aggregateCollectionScopeDiagnosticV1 + " ('o' outlives 'ys'",
		},
		{
			name: "enum payload escapes through an inout parameter",
			source: bag + `func put(h: inout Held) -> Int uses alloc, mem:
    var ys: [][]u8 = make()
    h = Held.some(ys)
    return 0
func main() -> Int:
    return 0
`,
			want: aggregateCollectionScopeDiagnosticV1 +
				" ('h' is an inout parameter that outlives this frame and cannot hold " +
				"the collection of 'ys')",
		},
		{
			name: "generic instance is named in source form",
			source: bag + `func pass(b: consume Box<[][]u8>) -> Int:
    return 0
func main() -> Int:
    return 0
`,
			want: aggregateCollectionBoundaryDiagnosticV1 +
				" (consume parameter 'b' type 'Box<[][]u8>' holds '[][]u8' at 'value')",
		},
		{
			name: "defer observes a slot taken before the return",
			source: `func make() -> [][]u8 uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let first: []u8 = core.make_u8(2)
    xs[0] = first
    return xs
func main() -> Int uses alloc, mem:
    var xs: [][]u8 = make()
    defer:
        let n: Int = xs[0].len
    let old: []u8 = xs[0]
    return old.len
`,
			want: collectionDeferHoleDiagnosticV1,
		},
		{
			name: "defer in a block observes a slot taken before the block ends",
			source: `func make() -> [][]u8 uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let first: []u8 = core.make_u8(2)
    xs[0] = first
    return xs
func main() -> Int uses alloc, mem:
    var xs: [][]u8 = make()
    var total: Int = 0
    if total == 0:
        defer:
            let n: Int = xs[0].len
        let old: []u8 = xs[0]
        total = old.len
    return total
`,
			want: collectionDeferHoleDiagnosticV1,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			program, err := frontend.Parse([]byte(test.source))
			if err != nil {
				t.Fatal(err)
			}
			_, err = checkAggregateCollectionLaneV1(program, true)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Check = %v, want %q", err, test.want)
			}
		})
	}
	for _, test := range []struct {
		name, source string
	}{
		{
			name: "aggregate reads stay inside the owning frame",
			source: bag + `func count(b: borrow Bag) -> Int:
    return b.items.len
func main() -> Int uses alloc, mem:
    var xs: [][]u8 = make()
    let b: Bag = Bag(items: xs)
    return count(b) + b.items[0].len
`,
		},
		{
			name: "borrowed source stays available",
			source: bag + `func view(xs: borrow [][]u8) -> Int:
    let b: Bag = Bag(items: xs)
    return b.items.len + xs.len
func main() -> Int:
    return 0
`,
		},
		{
			name: "borrowed returns name parameter storage",
			source: bag + `func first(b: borrow Bag) -> borrow Bag:
    return b
func items(b: borrow Bag) -> borrow [][]u8:
    return b.items
func inner(o: borrow Outer) -> borrow Bag:
    return o.inner
func wrap(xs: borrow [][]u8) -> borrow Bag:
    return Bag(items: xs)
func again(b: borrow Bag) -> borrow Bag:
    return first(b)
func view(b: inout Bag) -> borrow Bag:
    return b
func main() -> Int:
    return 0
`,
		},
		{
			name: "aggregate stays inside the scope of its source",
			source: bag + `func count(b: borrow Bag) -> Int:
    return b.items.len
func main() -> Int uses alloc, mem:
    var h: Held = Held.empty
    var zs: [][]u8 = make()
    var w: W = W(h: Held.empty, n: 0)
    var k: Int = 0
    if k == 0:
        h = Held.some(zs)
        var ys: [][]u8 = make()
        var inner: Held = Held.empty
        inner = Held.some(ys)
        var tt: [][]u8 = make()
        var t: Bag = Bag(items: tt)
        w = W(h: Held.empty, n: t.items.len + count(t))
    var xs: [][]u8 = make()
    h = Held.some(xs)
    return k
`,
		},
		{
			name: "optional field takes none",
			source: bag + `func main() -> Int uses alloc, mem:
    let b: OB = OB(items: none)
    return 0
`,
		},
		{
			name: "defer in a block runs before a later take",
			source: `func make() -> [][]u8 uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let first: []u8 = core.make_u8(2)
    xs[0] = first
    return xs
func main() -> Int uses alloc, mem:
    var xs: [][]u8 = make()
    var total: Int = 0
    if total == 0:
        defer:
            let n: Int = xs[0].len
        total = 1
    let old: []u8 = xs[0]
    return old.len + total
`,
		},
		{
			name: "defer sees a slot refilled before the return",
			source: `func make() -> [][]u8 uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let first: []u8 = core.make_u8(2)
    xs[0] = first
    return xs
func main() -> Int uses alloc, mem:
    var xs: [][]u8 = make()
    defer:
        let n: Int = xs[0].len
    let old: []u8 = xs[0]
    let fresh: []u8 = core.make_u8(2)
    xs[0] = fresh
    return old.len
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			program, err := frontend.Parse([]byte(test.source))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := checkAggregateCollectionLaneV1(program, true); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAggregateCollectionConsumersAndOptionalMovesV2(t *testing.T) {
	const declarations = `struct Bag:
    items: [][]u8
struct Outer:
    inner: Bag
enum Msg:
    case direct([][]u8)
    case bag(Bag)
    case outer(Outer)
    case maybe(Bag?)
    case empty
func produce() -> [][]u8 uses alloc, mem:
    return core.collection_new<[]u8>(1)
func take(xs: consume [][]u8) -> []u8:
    return xs[0]
`
	for _, test := range []struct{ name, body, want string }{
		{"send direct collection payload", `    var xs: [][]u8 = produce()
    return core.send_typed(core.self(), Msg.direct(xs))
`, aggregateCollectionBoundaryDiagnosticV1},
		{"send struct payload", `    var xs: [][]u8 = produce()
    let b: Bag = Bag(items: xs)
    return core.send_typed(core.self(), Msg.bag(b))
`, aggregateCollectionBoundaryDiagnosticV1},
		{"send nested struct payload", `    var xs: [][]u8 = produce()
    let b: Bag = Bag(items: xs)
    let o: Outer = Outer(inner: b)
    return core.send_typed(core.self(), Msg.outer(o))
`, aggregateCollectionBoundaryDiagnosticV1},
		{"send optional struct payload", `    var xs: [][]u8 = produce()
    let b: Bag = Bag(items: xs)
    let o: Bag? = b
    return core.send_typed(core.self(), Msg.maybe(o))
`, aggregateCollectionBoundaryDiagnosticV1},
		{"optional local retires source", `    var xs: [][]u8 = produce()
    let o: [][]u8? = xs
    let v: []u8 = take(xs)
    return v.len
`, "cannot use consumed value 'xs'"},
		{"optional assignment retires source", `    var xs: [][]u8 = produce()
    var o: [][]u8? = none
    o = xs
    let v: []u8 = take(xs)
    return v.len
`, "cannot use consumed value 'xs'"},
	} {
		t.Run(test.name, func(t *testing.T) {
			program, err := frontend.Parse([]byte(declarations +
				"func main() -> Int uses actors, alloc, mem:\n" + test.body))
			if err != nil {
				t.Fatal(err)
			}
			_, err = checkAggregateCollectionLaneV1(program, true)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("explicit V2 Check = %v, want %q", err, test.want)
			}
		})
	}
}

// TestAggregateCollectionRulesExplicitOnlyV1 keeps the default lane's auto
// memory-runtime route unchanged: each shape is refused by an aggregate
// collection rule on an explicit V2 build and still checks without one.
func TestAggregateCollectionRulesExplicitOnlyV1(t *testing.T) {
	const bag = `struct Bag:
    items: [][]u8
`
	for _, test := range []struct {
		name, source, want string
	}{
		{
			name: "boundary consume parameter",
			source: bag + `func take(bag: consume Bag) -> Int:
    return 0
func main() -> Int:
    return 0
`,
			want: aggregateCollectionBoundaryDiagnosticV1,
		},
		{
			name: "optional collection consume parameter",
			source: bag + `func take(xs: consume [][]u8?) -> Int:
    return 0
func main() -> Int:
    return 0
`,
			want: aggregateCollectionBoundaryDiagnosticV1,
		},
		{
			name: "boundary return",
			source: bag + `func pass(bag: consume Bag) -> Bag:
    return bag
func main() -> Int:
    return 0
`,
			want: aggregateCollectionBoundaryDiagnosticV1,
		},
		{
			name: "source retirement",
			source: bag + `func f(xs: borrow [][]u8, ys: consume [][]u8) -> Int:
    let b: Bag = Bag(items: ys)
    return ys.len + xs.len
func main() -> Int:
    return 0
`,
			want: "cannot use consumed value 'ys'",
		},
		{
			name: "call source",
			source: bag + `func g(xs: consume [][]u8) -> [][]u8:
    return xs
func f(xs: consume [][]u8) -> Int:
    let b: Bag = Bag(items: g(xs))
    return b.items.len
func main() -> Int:
    return 0
`,
			want: aggregateCollectionSourceDiagnosticV1,
		},
		{
			name: "borrowed return",
			source: bag + `func mk(seed: borrow Bag, xs: consume [][]u8) -> borrow [][]u8:
    return xs
func main() -> Int:
    return 0
`,
			want: borrowedCollectionReturnDiagnosticV1,
		},
		{
			name: "scope escape",
			source: bag + `enum Held:
    case some([][]u8)
    case empty
func f(xs: consume [][]u8) -> Int:
    var h: Held = Held.empty
    var k: Int = 0
    if k == 0:
        var ys: [][]u8 = xs
        h = Held.some(ys)
    return k
func main() -> Int:
    return 0
`,
			want: aggregateCollectionScopeDiagnosticV1,
		},
		{
			name: "defer replay",
			source: `func f(xs: consume [][]u8) -> Int:
    var n: Int = 0
    defer:
        n = xs[0].len
    let a: []u8 = xs[0]
    return a.len
func main() -> Int:
    return 0
`,
			want: collectionDeferHoleDiagnosticV1,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			program, err := frontend.Parse([]byte(test.source))
			if err != nil {
				t.Fatal(err)
			}
			_, err = checkAggregateCollectionLaneV1(program, true)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("explicit V2 Check = %v, want %q", err, test.want)
			}
			program, err = frontend.Parse([]byte(test.source))
			if err != nil {
				t.Fatal(err)
			}
			_, err = checkAggregateCollectionLaneV1(program, false)
			if test.name == "borrowed return" {
				// Consume moves authority into the callee; borrow cannot return it
				// (docs/spec/runtime/ownership_v1.md:75-77).
				if err == nil || !strings.Contains(
					err.Error(), "borrow result requires caller storage from a borrow or inout parameter",
				) {
					t.Fatalf("auto route Check = %v, want consumed borrowed-return refusal", err)
				}
			} else if err != nil {
				t.Fatalf("auto route Check = %v, want no aggregate collection rule", err)
			}
		})
	}
}
