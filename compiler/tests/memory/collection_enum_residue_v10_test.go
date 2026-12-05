package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	compiler "tetra_language/compiler"
)

const collectionEnumStructLoopV10 = `struct Pair:
    left: []u8
    right: []u8
enum Packet:
    case pair(Pair)
    case empty
func main() -> Int uses alloc, mem:
    var xs: []Packet = core.collection_new<Packet>(32768)
    var i: Int = 0
    var bad: Int = 0
    while i < 1500:
        if i % 3 == 0:
            let pair: Pair = Pair{left: core.make_u8(1048576), right: core.make_u8(1048576)}
            let first: Packet = Packet.pair(pair)
            xs[0] = first
        else:
            if i % 3 == 1:
                xs[0] = Packet.pair(Pair{
                    left: core.make_u8(1048576), right: core.make_u8(1048576)})
            else:
                xs[0] = Packet.empty
        let measured: Int = match (xs[0]):
        case Packet.pair(pair):
            pair.left.len + pair.right.len - 2097152
        case Packet.empty:
            0
        let taken: Packet = xs[0]
        xs[0] = taken
        bad = bad + measured
        i = i + 1
    return bad
`

const collectionEnumSumLoopV10 = `enum Inner:
    case bytes([]u8)
    case pair([]u8, []u8)
    case empty
enum Packet:
    case value(Inner?)
    case empty
func makePacket(i: Int) -> Packet uses alloc, mem:
    if i % 5 == 0:
        let inner: Inner = Inner.bytes(core.make_u8(1048576))
        let present: Inner? = inner
        return Packet.value(present)
    if i % 5 == 1:
        let pair: Inner = Inner.pair(core.make_u8(1048576), core.make_u8(1048576))
        let presentPair: Inner? = pair
        return Packet.value(presentPair)
    if i % 5 == 2:
        let empty: Inner = Inner.empty
        let presentEmpty: Inner? = empty
        return Packet.value(presentEmpty)
    if i % 5 == 3:
        let absent: Inner? = none
        return Packet.value(absent)
    return Packet.empty
func measure(packet: borrow Packet) -> Int:
    match packet:
    case Packet.value(maybe):
        if let inner = maybe:
            return match inner:
            case Inner.bytes(bytes):
                bytes.len - 1048576
            case Inner.pair(left, right):
                left.len + right.len - 2097152
            case Inner.empty:
                0
        return 0
    case Packet.empty:
        return 0
func main() -> Int uses alloc, mem:
    var xs: []Packet = core.collection_new<Packet>(32768)
    var i: Int = 0
    var bad: Int = 0
    while i < 1500:
        xs[0] = makePacket(i)
        bad = bad + measure(xs[0])
        let taken: Packet = xs[0]
        bad = bad + measure(taken)
        xs[0] = taken
        i = i + 1
    return bad
`

const collectionEnumCopyLoopV10 = `enum Packet:
    case bytes([]u8)
    case empty
func clone(value: borrow Packet) -> Packet uses alloc, mem:
    match value:
    case Packet.bytes(bytes):
        let owned: []u8 = bytes.copy()
        return Packet.bytes(owned)
    case Packet.empty:
        return Packet.empty
func length(xs: borrow []Packet) -> Int:
    return xs.len
func main() -> Int uses alloc, mem:
    var xs: []Packet = core.collection_new<Packet>(32768)
    var i: Int = 0
    var bad: Int = 0
    while i < 1500:
        if i % 2 == 0:
            var bytes: []u8 = core.make_u8(1048576)
            bytes[0] = 9
            xs[0] = Packet.bytes(bytes)
        else:
            xs[0] = Packet.empty
        let copied: Packet = clone(xs[0])
        xs[0] = Packet.empty
        let measured: Int = match copied:
        case Packet.bytes(bytes):
            bytes[0] - 9 + bytes.len - 1048576
        case Packet.empty:
            0
        xs[0] = copied
        var slot: Int = i % 2
        xs[slot] = Packet.empty
        bad = bad + measured + length(xs) - 32768
        i = i + 1
    return bad
`

func TestCollectionEnumResidueNativeV10(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path is unavailable")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "../../.."))
	scratch := filepath.Join(root, ".cache/memory-w3-20261011/w3-s01/wave10/test-artifacts")
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ name, source string }{
		{"struct_payload", collectionEnumStructLoopV10},
		{"nested_sum", collectionEnumSumLoopV10},
		{"copy_replace_dynamic_put_borrow_len", collectionEnumCopyLoopV10},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir, err := os.MkdirTemp(scratch, test.name+"-")
			if err != nil {
				t.Fatal(err)
			}
			input, binary := filepath.Join(dir, "enum.tetra"), filepath.Join(dir, "enum")
			if err := os.WriteFile(input, []byte(test.source), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := compiler.BuildFileWithStatsOpt(input, binary, "linux-x64",
				compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true}); err != nil {
				t.Fatal(err)
			}
			runIsolatedNativeRSSV1(t, test.name, binary, 1600000, 64*1024)
		})
	}
}
