package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
)

const collectionTakeBoxesV18 = `struct Box:
    data: []u8
func fillk(k: Int) -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(1024)
    bytes[0] = k
    return bytes
func boxes() -> []Box uses alloc, mem:
    var xs: []Box = core.collection_new<Box>(4)
    let a: Box = Box(data: fillk(4))
    let b: Box = Box(data: fillk(2))
    let c: Box = Box(data: fillk(3))
    let d: Box = Box(data: fillk(1))
    xs[0] = a
    xs[1] = b
    xs[2] = c
    xs[3] = d
    return xs
`

// Each iteration births the collection and its four byte buffers (the
// String rotation births the collection and three strings). A slot-to-slot
// move moves an owner and births nothing.
var collectionTakeNativeRowsV18 = []nativeLaneRowV13{
	{"swap_slots_temp", 5, collectionTakeBoxesV18 + `func step(i: Int) -> Int uses alloc, mem:
    var xs: []Box = boxes()
    let t: Box = xs[0]
    xs[0] = xs[3]
    xs[3] = t
    return xs[0].data[0] + xs[3].data[0] - 5
` + collectionNestedLoopMainV13},
	{"bubble_sort_mutable", 5, collectionTakeBoxesV18 + `func step(i: Int) -> Int uses alloc, mem:
    var xs: []Box = boxes()
    var a: Int = 0
    while a < 4:
        var b: Int = 0
        while b < 3:
            if xs[b].data[0] > xs[b + 1].data[0]:
                let t: Box = xs[b]
                xs[b] = xs[b + 1]
                xs[b + 1] = t
            b = b + 1
        a = a + 1
    return xs[0].data[0] + xs[3].data[0] - 5
` + collectionNestedLoopMainV13},
	{"minus_offset", 5, collectionTakeBoxesV18 + `func step(i: Int) -> Int uses alloc, mem:
    var xs: []Box = boxes()
    var b: Int = 3
    while b > 0:
        if xs[b - 1].data[0] > xs[b].data[0]:
            let t: Box = xs[b]
            xs[b] = xs[b - 1]
            xs[b - 1] = t
        b = b - 1
    return xs[0].data[0] - 1
` + collectionNestedLoopMainV13},
	{"symbolic_immutable_index", 5, collectionTakeBoxesV18 + `func step(i: Int) -> Int uses alloc, mem:
    var xs: []Box = boxes()
    let j: Int = i % 3
    let t: Box = xs[j]
    xs[j] = xs[j + 1]
    xs[j + 1] = t
    return xs[0].data[0] + xs[1].data[0] + xs[2].data[0] + xs[3].data[0] - 10
` + collectionNestedLoopMainV13},
	{"conditional_swap", 5, collectionTakeBoxesV18 + `func step(i: Int) -> Int uses alloc, mem:
    var xs: []Box = boxes()
    if i % 2 == 0:
        let t: Box = xs[0]
        xs[0] = xs[1]
        xs[1] = t
    return xs[0].data[0] + xs[1].data[0] - 6
` + collectionNestedLoopMainV13},
	{"overwrite_filled_slot", 5, collectionTakeBoxesV18 + `func step(i: Int) -> Int uses alloc, mem:
    var xs: []Box = boxes()
    xs[0] = xs[3]
    return xs[0].data[0] + xs[1].data[0] - 3
` + collectionNestedLoopMainV13},
	{"string_rotate", 4, `func step(i: Int) -> Int uses alloc, mem:
    var xs: []String = core.collection_new<String>(3)
    let a: String = "a".copy()
    let b: String = "bb".copy()
    let c: String = "ccc".copy()
    xs[0] = a
    xs[1] = b
    xs[2] = c
    let t: String = xs[0]
    xs[0] = xs[1]
    xs[1] = xs[2]
    xs[2] = t
    return xs[0].len * 100 + xs[1].len * 10 + xs[2].len - 231
` + collectionNestedLoopMainV13},
}

func TestCollectionTakeV18SlotMovesNative(t *testing.T) {
	t.Parallel()
	requireNativeLaneRowsV13(t, collectionTakeNativeRowsV18)
}

func TestCollectionTakeV18KeptRefusals(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct{ name, source, want string }{
		{"inout_swap_helper", collectionTakeBoxesV18 +
			`func swap(xs: inout []Box, a: Int, b: Int) -> Int:
    let t: Box = xs[a]
    xs[a] = xs[b]
    xs[b] = t
    return 0
func main() -> Int uses alloc, mem:
    var xs: []Box = boxes()
    let r: Int = swap(xs, 0, 3)
    return r + xs[0].data[0] - 1
`, "collection element access may alias a taken symbolic index"},
		{"move_from_taken_slot", collectionTakeBoxesV18 + `func main() -> Int uses alloc, mem:
    var xs: []Box = boxes()
    let t: Box = xs[0]
    xs[1] = xs[0]
    xs[0] = t
    return 0
`, "collection element is already empty"},
		{"move_from_maybe_empty_slot", collectionTakeBoxesV18 + `func main() -> Int uses alloc, mem:
    var xs: []Box = boxes()
    if xs.len == 4:
        let t: Box = xs[0]
        xs[2] = t
    xs[1] = xs[0]
    return 0
`, "must be restored on every exit"},
		{"index_mutated_while_slot_empty", collectionTakeBoxesV18 +
			`func main() -> Int uses alloc, mem:
    var xs: []Box = boxes()
    var j: Int = 0
    let t: Box = xs[j]
    j = j + 1
    xs[j] = t
    return 0
`, "collection element take requires a stable index"},
		{"two_symbolic_indices", collectionTakeBoxesV18 +
			`func run(b: Int, c: Int) -> Int uses alloc, mem:
    var xs: []Box = boxes()
    let t: Box = xs[b]
    xs[b] = xs[c]
    xs[c] = t
    return 0
func main() -> Int uses alloc, mem:
    return run(0, 1)
`, "collection element access may alias a taken symbolic index"},
		{"cross_collection_move", collectionTakeBoxesV18 + `func main() -> Int uses alloc, mem:
    var xs: []Box = boxes()
    var ys: []Box = core.collection_new<Box>(2)
    ys[0] = xs[1]
    ys[1] = xs[3]
    return ys[0].data[0] + ys[1].data[0] + xs[0].data[0] - 7
`, "collection element take requires unaliased collection ownership"},
		{"optional_aggregate_with_collection_return", `struct Bag:
    items: []String
func maybe(flag: Bool) -> Bag? uses alloc, mem:
    if flag:
        var items: []String = core.collection_new<String>(1)
        let a: String = "abc".copy()
        items[0] = a
        return Bag(items: items)
    return none
func main() -> Int uses alloc, mem:
    let o: Bag? = maybe(true)
    if let b = o:
        return b.items[0].len - 3
    return 0
`, "aggregate with a collection field cannot be returned, thrown or consumed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "main.tetra")
			if err := os.WriteFile(path, []byte(test.source), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := compiler.BuildFileWithStatsOpt(path, filepath.Join(dir, "v2"), "linux-x64",
				compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("v2 build = %v, want %q", err, test.want)
			}
		})
	}
}
