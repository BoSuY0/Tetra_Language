package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

const collectionFillSourceV1 = `func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(65536)
    var offset: Int = 0
    while offset < bytes.len:
        bytes[offset] = 1
        offset = offset + 4096
    return bytes
`

func TestCollectionReleaseLifecycleV1(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	tests := []struct {
		name        string
		source      string
		wantV2      string
		wantDefault string
		wantLegacy  string
	}{
		{
			name: "a01_array_literal_rejects_managed_element",
			source: `struct Box:
    value: []u8
func main() -> Int uses alloc, mem:
    let xs: []Box = [Box(value: make_u8(2))]
    drop(xs)
    return 0
`,
			wantV2: "array literal element type 'Box' requires managed storage",
		},
		{
			name: "a02_borrowed_nested_slice_inspection",
			source: collectionFillSourceV1 + `
func produce() -> [][]u8 uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(2)
    let first: []u8 = fill()
    xs[0] = first
    let second: []u8 = fill()
    xs[1] = second
    return xs
func inspect(xs: borrow [][]u8) -> Int:
    return xs.len + xs[0].len
func step() -> Int uses alloc, mem:
    let xs: [][]u8 = produce()
    return inspect(xs) - 65538
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 2048:
        bad = bad + step()
        i = i + 1
    return bad
`,
			wantLegacy: "array element types are not supported yet",
		},
		{
			name: "a03_borrowed_struct_slice_inspection",
			source: `struct Box:
    value: []u8
` + collectionFillSourceV1 + `
func produce() -> []Box uses alloc, mem:
    var xs: []Box = core.collection_new<Box>(2)
    let first: Box = Box(value: fill())
    xs[0] = first
    let second: Box = Box(value: fill())
    xs[1] = second
    return xs
func inspect(xs: borrow []Box) -> Int:
    return xs[0].value.len
func step() -> Int uses alloc, mem:
    let xs: []Box = produce()
    return inspect(xs) - 65536
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 2048:
        bad = bad + step()
        i = i + 1
    return bad
`,
			wantDefault: "slice element type 'Box' is not supported",
		},
		{
			name: "a04_take_from_consumed_collection",
			source: `struct Box:
    value: []u8
` + collectionFillSourceV1 + `
func produce() -> []Box uses alloc, mem:
    var xs: []Box = core.collection_new<Box>(2)
    let first: Box = Box(value: fill())
    xs[0] = first
    let second: Box = Box(value: fill())
    xs[1] = second
    return xs
func take(xs: consume []Box) -> Box uses mem:
    return xs[0]
func step() -> Int uses alloc, mem:
    let xs: []Box = produce()
    let first: Box = take(xs)
    return first.value.len - 65536
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 2048:
        bad = bad + step()
        i = i + 1
    return bad
`,
			wantDefault: "slice element type 'Box' is not supported",
		},
		{
			name: "a05_put_through_exclusive_inout",
			source: `struct Box:
    value: []u8
` + collectionFillSourceV1 + `
func put(xs: inout []Box, replacement: consume Box) -> Int uses mem:
    xs[0] = replacement
    return 0
func inspect(xs: borrow []Box) -> Int:
    return xs[0].value.len
func step() -> Int uses alloc, mem:
    var xs: []Box = core.collection_new<Box>(1)
    let old: Box = Box(value: fill())
    xs[0] = old
    let replacement: Box = Box(value: fill())
    let status: Int = put(xs, replacement)
    return inspect(xs) + status - 65536
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 2048:
        bad = bad + step()
        i = i + 1
    return bad
`,
			wantDefault: "slice element type 'Box' is not supported",
		},
		{
			name: "a06_take_and_refill",
			source: collectionFillSourceV1 + `
func produce() -> [][]u8 uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let first: []u8 = fill()
    xs[0] = first
    return xs
func transfer(xs: inout [][]u8, fresh: consume []u8) -> []u8 uses mem:
    let old: []u8 = xs[0]
    xs[0] = fresh
    return old
func inspect(xs: borrow [][]u8) -> Int:
    return xs[0].len
func step() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    let fresh: []u8 = fill()
    let old: []u8 = transfer(xs, fresh)
    return old.len + inspect(xs) - 131072
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 2048:
        bad = bad + step()
        i = i + 1
    return bad
`,
			wantLegacy: "array element types are not supported yet",
		},
		{
			name: "a06_hole_diagnostic",
			source: `func transfer(
    xs: inout [][]u8,
    fresh: consume []u8,
    refill: Bool
) -> []u8:
    let old: []u8 = xs[0]
    if refill:
        xs[0] = fresh
    return old
func main() -> Int:
    return 0
`,
			wantV2: "inout collection element must be restored on every exit",
		},
		{
			name: "a07_borrowed_struct_slice_iteration",
			source: `struct Box:
    value: []u8
` + collectionFillSourceV1 + `
func produce() -> []Box uses alloc, mem:
    var xs: []Box = core.collection_new<Box>(2)
    let first: Box = Box(value: fill())
    xs[0] = first
    let second: Box = Box(value: fill())
    xs[1] = second
    return xs
func total(xs: borrow []Box) -> Int:
    var n: Int = 0
    for box in xs:
        n = n + box.value.len
    return n
func step() -> Int uses alloc, mem:
    let xs: []Box = produce()
    return total(xs) - 131072
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 2048:
        bad = bad + step()
        i = i + 1
    return bad
`,
			wantDefault: "slice element type 'Box' is not supported",
		},
		{
			name: "a08_zeroed_global_array_read",
			source: `struct Box:
    value: []u8
var storage: [2]Box
func inspect() -> Int:
    var i: Int = 0
    var total: Int = 0
    while i < 2:
        total = total + storage[i].value.len
        i = i + 1
    return total
func main() -> Int:
    var i: Int = 0
    var bad: Int = 0
    while i < 200000:
        bad = bad + inspect()
        i = i + 1
    return bad
`,
			wantDefault: "global 'storage' has unsupported type '[2]Box'",
		},
		{
			// Keep the historical case name. Explicit V7 now releases the
			// inner Box owners before it releases each backing allocation.
			name: "a09_nested_owned_collection_refused",
			source: `struct Box:
    value: []u8
` + collectionFillSourceV1 + `
func produce() -> []Box uses alloc, mem:
    var xs: []Box = core.collection_new<Box>(2)
    let first: Box = Box(value: fill())
    xs[0] = first
    let second: Box = Box(value: fill())
    xs[1] = second
    return xs
func step() -> Int uses alloc, mem:
    var outer: [][]Box = core.collection_new<[]Box>(1)
    let inner: []Box = produce()
    outer[0] = inner
    return outer.len - 1
func main() -> Int uses alloc, mem:
    return step()
`,
			wantDefault: "slice element type 'Box' is not supported",
		},
		{
			name: "a09_nested_owned_collection_signature_refused",
			source: `struct Box:
    value: []u8
func inspect(xs: borrow [][]Box) -> Int:
    return xs.len
func main() -> Int uses alloc, mem:
    return 0
`,
			wantDefault: "slice element type '[]Box' is not supported",
			wantLegacy:  "array element types are not supported yet",
		},
		{
			name: "a09_nested_owned_collection_field_refused",
			source: `struct Box:
    value: []u8
struct Holder:
    items: []Box
` + collectionFillSourceV1 + `
func step() -> Int uses alloc, mem:
    var xs: []Box = core.collection_new<Box>(1)
    let first: Box = Box(value: fill())
    xs[0] = first
    let holder: Holder = Holder(items: xs)
    var holders: []Holder = core.collection_new<Holder>(1)
    holders[0] = holder
    return holders.len - 1
func main() -> Int uses alloc, mem:
    return step()
`,
			wantDefault: "slice element type 'Box' is not supported",
		},
		{
			// The hole stays open across fill(), a call that cannot see xs.
			name: "a10_local_take_refill",
			source: `struct Box:
    value: []u8
` + collectionFillSourceV1 + `
func produce() -> []Box uses alloc, mem:
    var xs: []Box = core.collection_new<Box>(2)
    let first: Box = Box(value: fill())
    xs[0] = first
    let second: Box = Box(value: fill())
    xs[1] = second
    return xs
func step() -> Int uses alloc, mem:
    var xs: []Box = produce()
    let old: Box = xs[0]
    let fresh: Box = Box(value: fill())
    xs[0] = fresh
    return old.value.len + xs[0].value.len - 131072
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 2048:
        bad = bad + step()
        i = i + 1
    return bad
`,
			wantDefault: "slice element type 'Box' is not supported",
		},
		{
			// The returning branch leaves its hole behind; only the
			// fall-through path reaches the second take.
			name: "a11_take_in_returning_branch",
			source: `struct Box:
    value: []u8
` + collectionFillSourceV1 + `
func produce() -> []Box uses alloc, mem:
    var xs: []Box = core.collection_new<Box>(2)
    let first: Box = Box(value: fill())
    xs[0] = first
    let second: Box = Box(value: fill())
    xs[1] = second
    return xs
func pick(xs: consume []Box, first: Bool) -> Box uses mem:
    if first:
        return xs[0]
    return xs[1]
func step(flag: Bool) -> Int uses alloc, mem:
    let c: []Box = produce()
    let b: Box = pick(c, flag)
    return b.value.len - 65536
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 2048:
        bad = bad + step(i % 2 == 0)
        i = i + 1
    return bad
`,
			wantDefault: "slice element type 'Box' is not supported",
		},
		{
			// a may alias b, but it is not used while the slot of b is empty.
			name: "a12_unrelated_borrow_take",
			source: `struct Box:
    value: []u8
` + collectionFillSourceV1 + `
func produce() -> []Box uses alloc, mem:
    var xs: []Box = core.collection_new<Box>(2)
    let first: Box = Box(value: fill())
    xs[0] = first
    let second: Box = Box(value: fill())
    xs[1] = second
    return xs
func take(a: borrow []Box, b: consume []Box) -> Box uses mem:
    let n: Int = a.len
    let first: Box = b[0]
    return first
func step() -> Int uses alloc, mem:
    let a: []Box = produce()
    let c: []Box = produce()
    let b: Box = take(a, c)
    return b.value.len + a.len - 65538
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 2048:
        bad = bad + step()
        i = i + 1
    return bad
`,
			wantDefault: "slice element type 'Box' is not supported",
		},
		{
			// The collection lives in a struct field; the struct variable
			// owns it, so its slots take puts, a take and a refill.
			name: "a13_struct_field_collection_put",
			source: `struct Bag:
    items: [][]u8
` + collectionFillSourceV1 + `
func step() -> Int uses alloc, mem:
    var items: [][]u8 = core.collection_new<[]u8>(2)
    var bag: Bag = Bag(items: items)
    let a: []u8 = fill()
    bag.items[0] = a
    let b: []u8 = fill()
    bag.items[1] = b
    let old: []u8 = bag.items[0]
    let c: []u8 = fill()
    bag.items[0] = c
    return old.len + bag.items[0].len + bag.items[1].len - 196608
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 2048:
        bad = bad + step()
        i = i + 1
    return bad
`,
			wantDefault: "array element types are not supported yet",
		},
		{
			// inspect receives xs while slot 0 is empty and could read it.
			name: "a14_hole_visible_to_call",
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
    let old: []u8 = xs[0]
    let n: Int = inspect(xs)
    let fresh: []u8 = fill()
    xs[0] = fresh
    return old.len + n
func main() -> Int uses alloc, mem:
    return step()
`,
			wantV2: "inout collection element must be restored on every exit",
		},
		{
			// Fields a and b hold one collection, so b observes the slot
			// that the take through a emptied.
			name: "a15_aliased_struct_field_read_refused",
			source: `struct Bag2:
    a: [][]u8
    b: [][]u8
` + collectionFillSourceV1 + `
func produce() -> [][]u8 uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let first: []u8 = fill()
    xs[0] = first
    return xs
func step() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    var bag: Bag2 = Bag2(a: xs, b: xs)
    let old: []u8 = bag.a[0]
    let n: Int = bag.b[0].len
    let c: []u8 = fill()
    bag.a[0] = c
    return old.len + n
func main() -> Int uses alloc, mem:
    return step() - 131072
`,
			wantV2: "collection element take requires unaliased collection ownership",
		},
		{
			// A second take through the aliasing field would take the
			// same slot twice.
			name: "a16_aliased_struct_field_second_take_refused",
			source: `struct Bag2:
    a: [][]u8
    b: [][]u8
` + collectionFillSourceV1 + `
func produce() -> [][]u8 uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let first: []u8 = fill()
    xs[0] = first
    return xs
func step() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    var bag: Bag2 = Bag2(a: xs, b: xs)
    let old: []u8 = bag.a[0]
    let old2: []u8 = bag.b[0]
    return 7
func main() -> Int uses alloc, mem:
    return step()
`,
			wantV2: "collection element take requires unaliased collection ownership",
		},
		{
			// A copy of the struct names the same collection, so the copy
			// observes the slot that the take through the original emptied.
			name: "a16_copied_struct_field_read_refused",
			source: `struct Bag:
    items: [][]u8
` + collectionFillSourceV1 + `
func produce() -> [][]u8 uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let first: []u8 = fill()
    xs[0] = first
    return xs
func step() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    var bag: Bag = Bag(items: xs)
    var copy: Bag = bag
    let old: []u8 = bag.items[0]
    let n: Int = copy.items[0].len
    let c: []u8 = fill()
    bag.items[0] = c
    return old.len + n - 65536
func main() -> Int uses alloc, mem:
    return step()
`,
			wantV2: "collection element take requires unaliased collection ownership",
		},
		{
			// A consumed struct carries no proof that its caller does not
			// still name the collection in its field. Such a struct cannot
			// cross the frame boundary at all, so the signature refuses it.
			name: "a17_consumed_struct_field_take_refused",
			source: `struct Bag:
    items: [][]u8
` + collectionFillSourceV1 + `
func make() -> Bag uses alloc, mem:
    var items: [][]u8 = core.collection_new<[]u8>(2)
    var bag: Bag = Bag(items: items)
    let a: []u8 = fill()
    bag.items[0] = a
    let b: []u8 = fill()
    bag.items[1] = b
    return bag
func take(bag: consume Bag) -> []u8 uses mem:
    return bag.items[1]
func main() -> Int uses alloc, mem:
    let bag: Bag = make()
    let x: []u8 = take(bag)
    return x.len - 65536
`,
			wantV2: "aggregate with a collection field cannot be returned, thrown or consumed " +
				"(return type 'Bag' holds '[][]u8' at 'items')",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			sourcePath := filepath.Join(dir, "main.tetra")
			if err := os.WriteFile(sourcePath, []byte(test.source), 0o644); err != nil {
				t.Fatal(err)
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
			defaultPath := filepath.Join(dir, "default")
			_, defaultErr := compiler.BuildFileWithStatsOpt(
				sourcePath,
				defaultPath,
				"linux-x64",
				compiler.BuildOptions{Jobs: 1},
			)
			if defaultErr != nil {
				t.Fatalf("default V2 selection: %v", defaultErr)
			}
			// Keep the predecessor refusal on the explicitly selected legacy lane.
			if test.wantDefault != "" && test.wantLegacy == "" {
				_, legacyErr := compiler.BuildFileWithStatsOpt(
					sourcePath, filepath.Join(dir, "previous-default"), "linux-x64",
					compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy},
				)
				if legacyErr == nil || !strings.Contains(legacyErr.Error(), test.wantDefault) {
					t.Fatalf("legacy build error = %v, want %q", legacyErr, test.wantDefault)
				}
			}
			if test.wantLegacy != "" {
				_, legacyErr := compiler.BuildFileWithStatsOpt(
					sourcePath,
					filepath.Join(dir, "legacy"),
					"linux-x64",
					compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy},
				)
				if legacyErr == nil || !strings.Contains(legacyErr.Error(), test.wantLegacy) {
					t.Fatalf("legacy build error = %v, want %q", legacyErr, test.wantLegacy)
				}
			}
			const maxResidentKB = 64 * 1024
			runIsolatedNativeRSSV1(t, t.Name(), v2Path, 1600000, maxResidentKB)
			runIsolatedNativeRSSV1(t, t.Name()+"/default", defaultPath, 1600000, maxResidentKB)
		})
	}
}

const collectionSymbolicTypesV2 = `struct Box:
    value: []u8
struct Pair:
    z: []u8
    a: []i32
enum Err:
    case failed
enum Index:
    case at(Int)
` + collectionFillSourceV1 + `func produce() -> []Box uses alloc, mem:
    var xs: []Box = core.collection_new<Box>(2)
    let a: Box = Box(value: fill())
    xs[0] = a
    let b: Box = Box(value: fill())
    xs[1] = b
    return xs
`

const collectionSymbolicLoopV2 = `func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 1500:
        bad = bad + step()
        i = i + 1
    return bad
`

func TestCollectionSymbolicIndexV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct{ name, source, want string }{
		{"parameter_take_consumed", collectionSymbolicTypesV2 +
			`func take(xs: consume []Box, k: Int) -> Box uses mem:
    return xs[k]
func step() -> Int uses alloc, mem:
    let xs: []Box = produce()
    let b: Box = take(xs, 1)
    return b.value.len + b.value[0] - 65537
` + collectionSymbolicLoopV2, ""},
		{"immutable_local_take_restore", collectionSymbolicTypesV2 + `func step() -> Int uses alloc, mem:
    var xs: []Box = produce()
    let k: Int = 1
    let fresh: Box = Box(value: fill())
    let old: Box = xs[k]
    xs[k] = fresh
    return old.value.len + xs[k].value.len + old.value[0] + xs[k].value[0] - 131074
` + collectionSymbolicLoopV2, ""},
		{"parameter_inout_take_restore", collectionSymbolicTypesV2 +
			`func swap(xs: inout []Box, k: Int, fresh: consume Box) -> Box uses mem:
    let old: Box = xs[k]
    xs[k] = fresh
    return old
func step() -> Int uses alloc, mem:
    var xs: []Box = produce()
    let fresh: Box = Box(value: fill())
    let old: Box = swap(xs, 1, fresh)
    return old.value.len + old.value[0] - 65537
` + collectionSymbolicLoopV2, ""},
		{"mutable_index_put_loop", collectionSymbolicTypesV2 + `func step() -> Int uses alloc, mem:
    var xs: []Box = core.collection_new<Box>(2)
    var k: Int = 0
    while k < 2:
        let b: Box = Box(value: fill())
        xs[k] = b
        k = k + 1
    return xs[0].value.len + xs[1].value.len + xs[0].value[0] + xs[1].value[0] - 131074
` + collectionSymbolicLoopV2, ""},
		{"dynamic_put_preserves_leaf_order", collectionSymbolicTypesV2 +
			`func step() -> Int uses alloc, mem:
    var xs: []Pair = core.collection_new<Pair>(1)
    let k: Int = 0
    let pair: Pair = Pair(z: fill(), a: core.make_i32(16384))
    xs[k] = pair
    return xs[k].z.len + xs[k].a.len + xs[k].z[0] + xs[k].a[0] - 81921
` + collectionSymbolicLoopV2, ""},
		{"throwing_partial_collection_cleanup", collectionSymbolicTypesV2 +
			`func build(flag: Bool) -> []Box throws Err uses alloc, mem:
    var xs: []Box = core.collection_new<Box>(2)
    let a: Box = Box(value: fill())
    xs[0] = a
    if flag:
        throw Err.failed
    let b: Box = Box(value: fill())
    xs[1] = b
    return xs
func run(flag: Bool) -> Int throws Err uses alloc, mem:
    let xs: []Box = try build(flag)
    return xs[0].value.len + xs[1].value.len + xs[0].value[0] + xs[1].value[0] - 131074
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 1500:
        bad = bad + catch run(i % 3 == 0):
            case Err.failed:
                0
        i = i + 1
    return bad
`, ""},
		{"parameter_reassigned_before_restore", collectionSymbolicTypesV2 +
			`func swap(xs: inout []Box, k: inout Int, fresh: consume Box) -> Box uses mem:
    let old: Box = xs[k]
    k = k + 1
    xs[k] = fresh
    return old
func step() -> Int:
    return 0
` + collectionSymbolicLoopV2, "collection element take requires a stable index"},
		{"mutable_local_take_refused", collectionSymbolicTypesV2 + `func step() -> Int uses alloc, mem:
    var xs: []Box = produce()
    var k: Int = 0
    let old: Box = xs[k]
    return old.value.len
` + collectionSymbolicLoopV2, "collection element take requires a stable index"},
		{"repeated_pattern_index_refused", collectionSymbolicTypesV2 +
			`func step() -> Int uses alloc, mem:
    var xs: []Box = produce()
    let fresh: Box = Box(value: fill())
    let first: Index = Index.at(1)
    match first:
    case Index.at(k):
        let old: Box = xs[k]
        xs[k] = fresh
    let second: Index = Index.at(0)
    match second:
    case Index.at(k):
        return k
` + collectionSymbolicLoopV2, "collection element take requires a stable index"},
		{"symbolic_hole_literal_read_refused", collectionSymbolicTypesV2 +
			`func step() -> Int uses alloc, mem:
    var xs: []Box = produce()
    let k: Int = 1
    let old: Box = xs[k]
    return old.value.len + xs[0].value.len
` + collectionSymbolicLoopV2, "collection element access may alias a taken symbolic index"},
		{"symbolic_hole_alias_put_refused", collectionSymbolicTypesV2 +
			`func step() -> Int uses alloc, mem:
    var xs: []Box = produce()
    let k: Int = 1
    let j: Int = k
    let fresh: Box = Box(value: fill())
    let old: Box = xs[k]
    xs[j] = fresh
    return old.value.len
` + collectionSymbolicLoopV2, "collection element access may alias a taken symbolic index"},
		{"symbolic_hole_root_replacement_refused", collectionSymbolicTypesV2 +
			`func step() -> Int uses alloc, mem:
    var xs: []Box = produce()
    let k: Int = 1
    let old: Box = xs[k]
    xs = produce()
    return old.value.len
` + collectionSymbolicLoopV2, "collection element take requires a stable index"},
		{"symbolic_hole_index_inout_call_refused", collectionSymbolicTypesV2 +
			`func change(k: inout Int) -> Int:
    k = k + 1
    return k
func swap(xs: inout []Box, k: inout Int, fresh: consume Box) -> Box uses mem:
    let old: Box = xs[k]
    let n: Int = change(k)
    xs[k] = fresh
    return old
func step() -> Int:
    return 0
` + collectionSymbolicLoopV2, "collection element take requires a stable index"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "main.tetra")
			if err := os.WriteFile(path, []byte(test.source), 0o644); err != nil {
				t.Fatal(err)
			}
			binary := filepath.Join(dir, "v2")
			_, err := compiler.BuildFileWithStatsOpt(path, binary, "linux-x64",
				compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true})
			if test.want != "" {
				if err == nil || !strings.Contains(err.Error(), test.want) {
					t.Fatalf("v2 build = %v, want %q", err, test.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			runIsolatedNativeRSSV1(t, t.Name(), binary, 1600000, 64*1024)
		})
	}
}

func TestCollectionElementReadProofV2(t *testing.T) {
	t.Parallel()
	source := collectionSymbolicTypesV2 + `func step() -> Int uses alloc, mem:
    var xs: []Box = core.collection_new<Box>(2)
    var k: Int = 0
    while k < 2:
        let b: Box = Box(value: fill())
        xs[k] = b
        k = k + 1
    return xs[0].value.len + xs[1].value.len - 131072
func main() -> Int uses alloc, mem:
    return step()
`
	file, err := frontend.ParseFile([]byte(source), "collection-read-v2.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		Files: []*frontend.FileAST{file}, ByModule: map[string]*frontend.FileAST{"": file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	program, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	if err := plir.VerifyProgram(program); err != nil {
		for _, fn := range program.Funcs {
			if fn.Name == "step" {
				t.Logf("step quarantine: %q", checked.FuncSigs["step"].ReleaseLifecycleUnsupported)
				for _, op := range fn.Ops {
					t.Logf("%s %s inputs=%v outputs=%v uses=%v read=%+v note=%q", op.ID, op.Kind,
						op.Inputs, op.Outputs, op.ReleaseUses, op.CollectionElementReadV2, op.Note)
				}
			}
		}
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		store  bool
		mutate func(*plir.Operation)
	}{
		{"read cannot authorize store", false, func(op *plir.Operation) { op.Kind = plir.OpIndexStore }},
		{"read cannot produce owner", false, func(op *plir.Operation) {
			op.Outputs = []string{"local:xs"}
		}},
		{"read cannot use foreign descriptor", false, func(op *plir.Operation) {
			op.CollectionElementReadV2.DescriptorID = "forged"
		}},
		{"store cannot omit a transfer", true, func(op *plir.Operation) { op.ReleaseUses = nil }},
		{"store cannot consume a leaf", true, func(op *plir.Operation) {
			op.ReleaseUses[0].Role = plir.ReleaseUseConsume
		}},
		{"store cannot use foreign leaf descriptor", true, func(op *plir.Operation) {
			op.CollectionElementStoreV2.LeafDescriptorIDs[0] = "forged"
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			clone, err := plir.FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			changed := false
			for i := range clone.Funcs {
				for j := range clone.Funcs[i].Ops {
					op := &clone.Funcs[i].Ops[j]
					if !test.store && op.CollectionElementReadV2 != nil ||
						test.store && op.CollectionElementStoreV2 != nil {
						test.mutate(op)
						changed = true
						break
					}
				}
				if changed {
					break
				}
			}
			if !changed {
				t.Fatal("no collection element proof")
			}
			if err := plir.VerifyProgram(clone); err == nil {
				t.Fatal("forged collection element proof passed verification")
			}
		})
	}
}

const collectionOptionalMixedSourceV4 = `func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(1048576)
    bytes[0] = 7
    bytes[1048575] = 9
    return bytes
func main() -> Int uses alloc, mem:
    var xs: []([]u8?) = core.collection_new<[]u8?>(32768)
    let initial: []u8? = none
    xs[0] = initial
    var i: Int = 0
    while i < 1500:
        if i % 2 == 0:
            let some: []u8? = fill()
            xs[0] = some
            if let view = xs[0]:
                if view.len != 1048576:
                    return 1
                if view[0] != 7:
                    return 2
                if view[1048575] != 9:
                    return 3
            else:
                return 4
        else:
            let empty: []u8? = none
            xs[0] = empty
            if let unexpected = xs[0]:
                return 5
        let moved: []u8? = xs[0]
        xs[0] = moved
        if let restored = xs[0]:
            if i % 2 != 0:
                return 6
            if restored.len != 1048576:
                return 7
            if restored[0] != 7:
                return 8
            if restored[1048575] != 9:
                return 9
        else:
            if i % 2 == 0:
                return 10
        i = i + 1
    let final: []u8? = fill()
    xs[1] = final
    return 0
`

func TestCollectionOptionalElementsNativeV4(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct{ name, source string }{
		{"mixed_1500", collectionOptionalMixedSourceV4},
		{"C06_1500", `func fill() -> []u8 uses alloc, mem:
    return core.make_u8(1048576)
func step() -> Int uses alloc, mem:
    var xs: []([]u8?) = core.collection_new<[]u8?>(2)
    let first: []u8? = fill()
    xs[0] = first
    let second: []u8? = none
    xs[1] = second
    return xs.len - 2
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 1500:
        bad = bad + step()
        i = i + 1
    return bad
`},
		{"absent_1500", `func main() -> Int uses alloc, mem:
    var xs: []([]u8?) = core.collection_new<[]u8?>(32768)
    var i: Int = 0
    while i < 1500:
        let empty: []u8? = none
        xs[0] = empty
        let moved: []u8? = xs[0]
        xs[0] = moved
        if let unexpected = xs[0]:
            return 1
        i = i + 1
    return 0
`},
		{"empty_present_1500", `func fill() -> []u8 uses alloc, mem:
    return core.make_u8(0)
func main() -> Int uses alloc, mem:
    var xs: []([]u8?) = core.collection_new<[]u8?>(32768)
    var i: Int = 0
    while i < 1500:
        let some: []u8? = fill()
        xs[0] = some
        let moved: []u8? = xs[0]
        xs[0] = moved
        if let view = xs[0]:
            if view.len != 0:
                return 1
        else:
            return 2
        i = i + 1
    return 0
`},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "optional-elements.tetra")
			if err := os.WriteFile(input, []byte(test.source), 0o644); err != nil {
				t.Fatal(err)
			}
			output := filepath.Join(dir, "optional-elements")
			if _, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64",
				compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true}); err != nil {
				t.Fatal(err)
			}
			defaultPath := filepath.Join(dir, "default")
			if _, err := compiler.BuildFileWithStatsOpt(input, defaultPath,
				"linux-x64", compiler.BuildOptions{Jobs: 1}); err != nil {
				t.Fatalf("default optional elements: %v", err)
			}
			if _, err := compiler.BuildFileWithStatsOpt(input, filepath.Join(dir, "legacy"),
				"linux-x64", compiler.BuildOptions{Jobs: 1,
					MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy}); err == nil ||
				!strings.Contains(err.Error(), "slice element type '[]u8?' is not supported") {
				t.Fatalf("legacy optional element refusal = %v", err)
			}
			runIsolatedNativeRSSV1(t, t.Name(), output, 1600000, 64*1024)
			runIsolatedNativeRSSV1(t, t.Name()+"/default", defaultPath, 1600000, 64*1024)
		})
	}
}
