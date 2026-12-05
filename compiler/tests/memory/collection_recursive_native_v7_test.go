package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	compiler "tetra_language/compiler"
)

const collectionRecursiveLoopV7 = `func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 1500:
        bad = bad + step(i)
        i = i + 1
    return bad
`

const collectionRecursiveTakeV7 = `func step(i: Int) -> Int uses alloc, mem:
    var outer: [][][]u8 = core.collection_new<[][]u8>(32768)
    var inner: [][]u8 = core.collection_new<[]u8>(32768)
    var bytes: []u8 = core.make_u8(1048576)
    bytes[0] = 7
    inner[0] = bytes
    outer[0] = inner
    var moved: [][]u8 = outer[0]
    let leaf: []u8 = moved[0]
    let bad: Int = leaf[0] - 7
    moved[0] = leaf
    outer[0] = moved
    return bad
`

const collectionRecursiveAggregateV7 = `struct Bag:
    items: [][]u8
    mark: Int
func step(i: Int) -> Int uses alloc, mem:
    var bags: []Bag = core.collection_new<Bag>(32768)
    var items: [][]u8 = core.collection_new<[]u8>(32768)
    let bytes: []u8 = core.make_u8(1048576)
    items[0] = bytes
    let bag: Bag = Bag(items: items, mark: 3)
    bags[0] = bag
    var moved: Bag = bags[0]
    let leaf: []u8 = moved.items[0]
    let size: Int = leaf.len
    moved.items[0] = leaf
    bags[0] = moved
    return size - 1048576
`

const collectionRecursiveDepthV7 = `func step(i: Int) -> Int uses alloc, mem:
    var outer: [][][][]u8 = core.collection_new<[][][]u8>(32768)
    var middle: [][][]u8 = core.collection_new<[][]u8>(32768)
    var inner: [][]u8 = core.collection_new<[]u8>(32768)
    let bytes: []u8 = core.make_u8(1048576)
    inner[0] = bytes
    middle[0] = inner
    outer[0] = middle
    return 0
`

const collectionRecursiveThrowV7 = `enum CollectionError:
    case failed
func run(i: Int) -> Int throws CollectionError uses alloc, mem:
    var outer: [][][]u8 = core.collection_new<[][]u8>(32768)
    var inner: [][]u8 = core.collection_new<[]u8>(32768)
    if i % 2 == 0:
        let bytes: []u8 = core.make_u8(1048576)
        inner[0] = bytes
    outer[0] = inner
    if i % 3 == 0:
        throw CollectionError.failed
    return 0
func step(i: Int) -> Int uses alloc, mem:
    return catch run(i):
    case CollectionError.failed:
        0
`

const collectionEnumNativeV7 = `enum Packet:
    case bytes([]u8)
    case empty
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(1048576)
func step(i: Int) -> Int uses alloc, mem:
    var xs: []Packet = core.collection_new<Packet>(32768)
    let first: Packet = Packet.bytes(fill())
    xs[0] = first
    let empty: Packet = Packet.empty
    xs[1] = empty
    let absent: Packet = Packet.empty
    xs[0] = absent
    let fresh: Packet = Packet.bytes(fill())
    xs[0] = fresh
    return xs.len - 32768
`

func TestCollectionRecursiveNativeV7(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct{ name, source string }{
		{"take_restore", collectionRecursiveTakeV7},
		{"aggregate", collectionRecursiveAggregateV7},
		{"depth_four", collectionRecursiveDepthV7},
		{"partial_throw", collectionRecursiveThrowV7},
		{"C05_mixed", collectionEnumNativeV7},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			input, output := filepath.Join(dir, "recursive.tetra"), filepath.Join(dir, "recursive")
			if err := os.WriteFile(input, []byte(test.source+collectionRecursiveLoopV7), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64",
				compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true}); err != nil {
				t.Fatal(err)
			}
			runIsolatedNativeRSSV1(t, test.name, output, 1600000, 64*1024)
		})
	}
}
