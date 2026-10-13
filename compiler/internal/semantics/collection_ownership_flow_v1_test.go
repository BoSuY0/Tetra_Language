package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

// The cases below cover the slot proof across calls, exits, aliases and
// struct fields: what it now proves, and the unsound neighbors it must
// still refuse.

func TestCollectionOwnershipFlowAcceptsV1(t *testing.T) {
	for _, test := range []struct {
		name, source string
	}{
		{
			name: "local take survives an unrelated call before refill",
			source: `func fill() -> []u8 uses alloc, mem:
    return core.make_u8(2)
func main() -> Int uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let first: []u8 = fill()
    xs[0] = first
    let old: []u8 = xs[0]
    let fresh: []u8 = fill()
    xs[0] = fresh
    return old.len + xs[0].len
`,
		},
		{
			name: "consumed take in a returning branch",
			source: `func pick(xs: consume [][]u8, first: Bool) -> []u8:
    if first:
        return xs[0]
    return xs[1]
func main() -> Int:
    return 0
`,
		},
		{
			name: "consumed take in returning match arms",
			source: `func pick(xs: consume [][]u8, n: Int) -> []u8:
    match n:
        case 0:
            return xs[0]
        case _:
            return xs[1]
func main() -> Int:
    return 0
`,
		},
		{
			name: "unrelated borrow used before the take",
			source: `func take(a: borrow [][]u8, b: consume [][]u8) -> []u8:
    let n: Int = a.len
    return b[0]
func main() -> Int:
    return 0
`,
		},
		{
			name: "struct field collection put and refill",
			source: `struct Bag:
    items: [][]u8
func main() -> Int uses alloc, mem:
    var items: [][]u8 = core.collection_new<[]u8>(1)
    var bag: Bag = Bag(items: items)
    let a: []u8 = core.make_u8(2)
    bag.items[0] = a
    let old: []u8 = bag.items[0]
    let b: []u8 = core.make_u8(3)
    bag.items[0] = b
    return old.len + bag.items[0].len
`,
		},
		{
			name: "scalar sibling field read while a nested field slot is empty",
			source: `struct Bag2:
    a: [][]u8
    b: [][]u8
struct Outer:
    inner: Bag2
    n: Int
func main() -> Int uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    var ys: [][]u8 = core.collection_new<[]u8>(1)
    var o: Outer = Outer(inner: Bag2(a: xs, b: ys), n: 3)
    let first: []u8 = core.make_u8(2)
    o.inner.a[0] = first
    let old: []u8 = o.inner.a[0]
    let k: Int = o.n
    let fresh: []u8 = core.make_u8(2)
    o.inner.a[0] = fresh
    return old.len + k
`,
		},
		{
			name: "inout struct field take and refill",
			source: `struct Bag:
    items: [][]u8
func swap(bag: inout Bag, fresh: consume []u8) -> []u8:
    let old: []u8 = bag.items[0]
    bag.items[0] = fresh
    return old
func main() -> Int:
    return 0
`,
		},
		{
			name: "local take and refill inside a loop",
			source: `func main() -> Int uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let first: []u8 = core.make_u8(2)
    xs[0] = first
    var i: Int = 0
    var total: Int = 0
    while i < 3:
        let old: []u8 = xs[0]
        let fresh: []u8 = core.make_u8(2)
        xs[0] = fresh
        total = total + old.len
        i = i + 1
    return total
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

func TestCollectionOwnershipFlowRejectsV1(t *testing.T) {
	for _, test := range []struct {
		name, source, want string
	}{
		{
			name: "call that sees the collection while a slot is empty",
			source: `func inspect(xs: borrow [][]u8) -> Int:
    return xs.len
func main() -> Int uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let first: []u8 = core.make_u8(2)
    xs[0] = first
    let old: []u8 = xs[0]
    let n: Int = inspect(xs)
    xs[0] = old
    return n
`,
			want: collectionInoutRestoreDiagnosticV1,
		},
		{
			name: "possible alias used while a slot is empty",
			source: `func take(a: borrow [][]u8, b: consume [][]u8) -> []u8:
    let old: []u8 = b[0]
    let n: Int = a.len
    return old
func main() -> Int:
    return 0
`,
			want: collectionAliasDiagnosticV1,
		},
		{
			name: "call through a function value while a slot is empty",
			source: `func size(n: Int) -> Int:
    return n
func take(xs: consume [][]u8) -> Int:
    let f: fn(Int) -> Int = size
    let old: []u8 = xs[0]
    let n: Int = f(1)
    return old.len + n
func main() -> Int:
    return 0
`,
			want: collectionAliasDiagnosticV1,
		},
		{
			name: "borrowed replacement on one branch revokes take authority",
			source: `func steal(v: borrow [][]u8, flag: Bool) -> Int uses alloc, mem:
    var ys: [][]u8 = core.collection_new<[]u8>(1)
    if flag:
        ys = v
    let old: []u8 = ys[0]
    return old.len
func main() -> Int:
    return 0
`,
			want: "collection element take requires consume, inout, or local ownership",
		},
		{
			name: "borrowed replacement in a loop revokes take authority",
			source: `func steal(v: borrow [][]u8) -> Int uses alloc, mem:
    var ys: [][]u8 = core.collection_new<[]u8>(1)
    let first: []u8 = core.make_u8(2)
    ys[0] = first
    var i: Int = 0
    var total: Int = 0
    while i < 2:
        let old: []u8 = ys[0]
        let fresh: []u8 = core.make_u8(2)
        ys[0] = fresh
        total = total + old.len
        ys = v
        i = i + 1
    return total
func main() -> Int:
    return 0
`,
			want: "collection element take requires consume, inout, or local ownership",
		},
		{
			name: "struct literal over a borrowed collection is a view",
			source: `struct Bag:
    items: [][]u8
func steal(v: borrow [][]u8) -> Int uses alloc, mem:
    let bag: Bag = Bag(items: v)
    let old: []u8 = bag.items[0]
    return old.len
func main() -> Int:
    return 0
`,
			want: collectionFieldTakeDiagnosticV1,
		},
		{
			name: "borrowed field assignment revokes take authority",
			source: `struct Bag:
    items: [][]u8
func steal(v: borrow [][]u8) -> Int uses alloc, mem:
    var items: [][]u8 = core.collection_new<[]u8>(1)
    var bag: Bag = Bag(items: items)
    bag.items = v
    let old: []u8 = bag.items[0]
    return old.len
func main() -> Int:
    return 0
`,
			want: collectionFieldTakeDiagnosticV1,
		},
		{
			name: "struct field slot cannot be read while empty",
			source: `struct Bag:
    items: [][]u8
func main() -> Int uses alloc, mem:
    var items: [][]u8 = core.collection_new<[]u8>(1)
    var bag: Bag = Bag(items: items)
    let a: []u8 = core.make_u8(2)
    bag.items[0] = a
    let old: []u8 = bag.items[0]
    return old.len + bag.items[0].len
`,
			want: "collection element is already empty",
		},
		{
			name: "struct with an empty slot cannot move",
			source: `struct Bag:
    items: [][]u8
func main() -> Int uses alloc, mem:
    var items: [][]u8 = core.collection_new<[]u8>(1)
    var bag: Bag = Bag(items: items)
    let a: []u8 = core.make_u8(2)
    bag.items[0] = a
    let old: []u8 = bag.items[0]
    let moved: Bag = bag
    return old.len + moved.items.len
`,
			want: collectionEmptyMoveDiagnosticV1,
		},
		{
			name: "sibling field naming the same collection while a slot is empty",
			source: `struct Bag2:
    a: [][]u8
    b: [][]u8
func main() -> Int uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let first: []u8 = core.make_u8(2)
    xs[0] = first
    var bag: Bag2 = Bag2(a: xs, b: xs)
    let old: []u8 = bag.a[0]
    let again: []u8 = bag.b[0]
    return old.len + again.len
`,
			want: collectionAliasDiagnosticV1,
		},
		{
			name: "sibling field assigned the same collection while a slot is empty",
			source: `struct Bag2:
    a: [][]u8
    b: [][]u8
func main() -> Int uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    var ys: [][]u8 = core.collection_new<[]u8>(1)
    let first: []u8 = core.make_u8(2)
    xs[0] = first
    var bag: Bag2 = Bag2(a: xs, b: ys)
    bag.b = xs
    let old: []u8 = bag.a[0]
    let n: Int = bag.b[0].len
    bag.a[0] = old
    return n
`,
			want: collectionAliasDiagnosticV1,
		},
		{
			name: "put through a sibling field while a slot is empty",
			source: `struct Bag2:
    a: [][]u8
    b: [][]u8
func main() -> Int uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let first: []u8 = core.make_u8(2)
    xs[0] = first
    var bag: Bag2 = Bag2(a: xs, b: xs)
    let old: []u8 = bag.a[0]
    let fresh: []u8 = core.make_u8(2)
    bag.b[0] = fresh
    return old.len
`,
			want: collectionAliasDiagnosticV1,
		},
		{
			name: "consumed struct field take",
			source: `struct Bag:
    items: [][]u8
func take(bag: consume Bag) -> []u8:
    return bag.items[0]
func main() -> Int:
    return 0
`,
			want: collectionFieldTakeDiagnosticV1,
		},
		{
			name: "struct returned by a call carries no field proof",
			source: `struct Bag:
    items: [][]u8
func make() -> Bag uses alloc, mem:
    var items: [][]u8 = core.collection_new<[]u8>(1)
    let first: []u8 = core.make_u8(2)
    items[0] = first
    let bag: Bag = Bag(items: items)
    return bag
func main() -> Int uses alloc, mem:
    var bag: Bag = make()
    let fresh: []u8 = core.make_u8(2)
    bag.items[0] = fresh
    return bag.items[0].len
`,
			want: collectionFieldPutDiagnosticV1,
		},
		{
			name: "struct literal over a consumed struct carries no field proof",
			source: `struct Bag:
    items: [][]u8
struct Outer:
    inner: Bag
func take(bag: consume Bag) -> []u8:
    let o: Outer = Outer(inner: bag)
    return o.inner.items[0]
func main() -> Int:
    return 0
`,
			want: collectionFieldTakeDiagnosticV1,
		},
		{
			name: "inout refill only in one match arm",
			source: `func refill(b: inout [][]u8, fresh: consume []u8, n: Int) -> []u8:
    let old: []u8 = b[0]
    match n:
        case 0:
            b[0] = fresh
    return old
func main() -> Int:
    return 0
`,
			want: collectionInoutRestoreDiagnosticV1,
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
