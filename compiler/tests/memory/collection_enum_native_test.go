package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	compiler "tetra_language/compiler"
)

const collectionEnumLoopV8 = `enum Packet:
    case bytes([]u8, []u8)
    case other([]u8)
    case empty
func main() -> Int uses alloc, mem:
    var xs: []Packet = core.collection_new<Packet>(32768)
    var i: Int = 0
    var bad: Int = 0
    while i < 1500:
        if i % 3 == 0:
            var bytesA: []u8 = core.make_u8(1048576)
            var bytesB: []u8 = core.make_u8(1048576)
            bytesA[0] = 3
            bytesB[0] = 5
            let both: Packet = Packet.bytes(bytesA, bytesB)
            xs[0] = both
        else:
            if i % 3 == 1:
                let direct: Packet = Packet.other(core.make_u8(1048576))
                xs[0] = direct
            else:
                let empty: Packet = Packet.empty
                xs[0] = empty
        let observed: Int = match (xs[0]):
        case Packet.bytes(a, b):
            a[0] + b[0] - 8
        case Packet.other(a):
            a.len - 1048576
        case Packet.empty:
            0
        let taken: Packet = xs[0]
        let measured: Int = match taken:
        case Packet.bytes(a, b):
            a[0] + b[0] - 8
        case Packet.other(a):
            a.len - 1048576
        case Packet.empty:
            0
        xs[0] = taken
        bad = bad + observed + measured
        i = i + 1
    return bad
`

const collectionEnumRecursiveV8 = `enum Packet:
    case bytes([]u8)
    case empty
enum Group:
    case children([]Packet)
    case empty
func step(i: Int) -> Int uses alloc, mem:
    var outer: []Group = core.collection_new<Group>(32768)
    var inner: []Packet = core.collection_new<Packet>(32768)
    if i % 2 == 0:
        let leaf: Packet = Packet.bytes(core.make_u8(1048576))
        inner[0] = leaf
    else:
        let emptyLeaf: Packet = Packet.empty
        inner[0] = emptyLeaf
    let group: Group = Group.children(inner)
    outer[0] = group
    let taken: Group = outer[0]
    let size: Int = match taken:
    case Group.children(children):
        children.len
    case Group.empty:
        0
    outer[0] = taken
    return size - 32768
`

const collectionEnumNestedV8 = `enum Packet:
    case bytes([]u8)
    case empty
func step(i: Int) -> Int uses alloc, mem:
    var outer: [][]Packet = core.collection_new<[]Packet>(32768)
    var inner: []Packet = core.collection_new<Packet>(32768)
    if i % 2 == 0:
        let leaf: Packet = Packet.bytes(core.make_u8(1048576))
        inner[0] = leaf
    else:
        let emptyLeaf: Packet = Packet.empty
        inner[0] = emptyLeaf
    outer[0] = inner
    var moved: []Packet = outer[0]
    let taken: Packet = moved[0]
    moved[0] = taken
    outer[0] = moved
    return 0
`

const collectionEnumStringV8 = `enum Text:
    case empty
    case text(String, []u8)
func step(i: Int) -> Int uses alloc, mem:
    var xs: []Text = core.collection_new<Text>(32768)
    if i % 2 == 0:
        let string: String = "owned".copy()
        let first: Text = Text.text(string, core.make_u8(1048576))
        xs[0] = first
    else:
        let empty: Text = Text.empty
        xs[0] = empty
    let taken: Text = xs[0]
    let size: Int = match taken:
    case Text.text(s, a):
        s.len + a.len - 1048581
    case Text.empty:
        0
    xs[0] = taken
    return size
`

const collectionEnumThrowV8 = `enum Packet:
    case bytes([]u8)
    case empty
enum Group:
    case children([]Packet)
    case empty
enum Failure:
    case stopped
func run(i: Int) -> Int throws Failure uses alloc, mem:
    var outer: []Group = core.collection_new<Group>(32768)
    var inner: []Packet = core.collection_new<Packet>(32768)
    if i % 2 == 0:
        let first: Packet = Packet.bytes(core.make_u8(1048576))
        inner[0] = first
    if i % 3 == 0:
        let group: Group = Group.children(inner)
        outer[0] = group
    if i % 5 == 0:
        throw Failure.stopped
    return 0
func step(i: Int) -> Int uses alloc, mem:
    return catch run(i):
    case Failure.stopped:
        0
`

func TestCollectionEnumNativeV8(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct{ name, source string }{
		{"loop_read_take_multiple", collectionEnumLoopV8},
		{"recursive_enum", collectionEnumRecursiveV8 + collectionRecursiveLoopV7},
		{"nested_enum", collectionEnumNestedV8 + collectionRecursiveLoopV7},
		{"String_leaf", collectionEnumStringV8 + collectionRecursiveLoopV7},
		{"partial_throw", collectionEnumThrowV8 + collectionRecursiveLoopV7},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			input, output := filepath.Join(dir, "enum.tetra"), filepath.Join(dir, "enum")
			if err := os.WriteFile(input, []byte(test.source), 0o644); err != nil {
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
