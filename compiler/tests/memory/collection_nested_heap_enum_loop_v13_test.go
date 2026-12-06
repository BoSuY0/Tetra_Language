package memory_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

// nativeLaneRowV13 is one loop program whose every iteration births exactly
// births owners on the v2 memory runtime.
type nativeLaneRowV13 struct {
	name   string
	births uint64
	source string
}

const collectionNestedLoopMainV13 = `func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < ITERATIONS:
        bad = bad + step(i)
        i = i + 1
    return bad
`

var collectionNestedConsumedLengthRowsV13 = []nativeLaneRowV13{
	{"recursive_enum_collections_03", 4, `enum Packet:
    case bytes([]u8)
    case empty
func step(i: Int) -> Int uses alloc, mem:
    var outer: [][][]Packet = core.collection_new<[][]Packet>(2)
    var middle: [][]Packet = core.collection_new<[]Packet>(2)
    var inner: []Packet = core.collection_new<Packet>(2)
    let packet: Packet = Packet.bytes(core.make_u8(4096))
    inner[0] = packet
    middle[0] = inner
    outer[0] = middle
    return outer.len + middle.len + inner.len - 6
` + collectionNestedLoopMainV13},
	{"recursive_enum_collections_06", 3, `enum Packet:
    case text(String)
    case empty
enum Envelope:
    case packet(Packet?)
    case empty
func step(i: Int) -> Int uses alloc, mem:
    var outer: [][]Envelope = core.collection_new<[]Envelope>(2)
    var inner: []Envelope = core.collection_new<Envelope>(2)
    let packet: Packet = Packet.text("abc".copy())
    let maybe: Packet? = packet
    inner[0] = Envelope.packet(maybe)
    outer[0] = inner
    return outer.len + inner.len - 4
` + collectionNestedLoopMainV13},
	{"mixed_family_loops_01", 3, `enum Leaf:
    case text(String)
    case empty
enum Frame:
    case value(Leaf?)
    case empty
func step(i: Int) -> Int uses alloc, mem:
    var outer: [][]Frame = core.collection_new<[]Frame>(1)
    var inner: []Frame = core.collection_new<Frame>(1)
    let leaf: Leaf = Leaf.text("abc".copy())
    let maybe: Leaf? = leaf
    inner[0] = Frame.value(maybe)
    outer[0] = inner
    return outer.len + inner.len - 2
` + collectionNestedLoopMainV13},
	{"mixed_family_loops_05", 3, `enum Fault:
    case failed
enum Packet:
    case bytes([]u8)
    case empty
func work(i: Int) -> Int throws Fault uses alloc, mem:
    var outer: [][]Packet = core.collection_new<[]Packet>(1)
    var inner: []Packet = core.collection_new<Packet>(1)
    inner[0] = Packet.bytes(core.make_u8(4096))
    outer[0] = inner
    if i % 3 == 0:
        throw Fault.failed
    return outer.len + inner.len - 2
func step(i: Int) -> Int uses alloc, mem:
    return catch work(i):
    case Fault.failed:
        0
` + collectionNestedLoopMainV13},
}

var collectionEnumOptionalPayloadRowsV13 = []nativeLaneRowV13{
	{"direct_optional_payload", 2, `enum Packet:
    case maybe([]u8?)
    case empty
func step(i: Int) -> Int uses alloc, mem:
    var xs: []Packet = core.collection_new<Packet>(2)
    let payload: []u8? = core.make_u8(8)
    xs[0] = Packet.maybe(payload)
    return 0
` + collectionNestedLoopMainV13},
	{"optional_from_owner", 2, `enum Packet:
    case maybe([]u8?)
    case empty
func step(i: Int) -> Int uses alloc, mem:
    var xs: []Packet = core.collection_new<Packet>(2)
    let bytes: []u8 = core.make_u8(8)
    let payload: []u8? = bytes
    xs[0] = Packet.maybe(payload)
    return 0
` + collectionNestedLoopMainV13},
}

var heapEnumReturnChainRowsV13 = []nativeLaneRowV13{
	{"return_chain_owned_05", 1, `enum Packet:
    case bytes([]u8)
    case empty
func leaf() -> Packet uses alloc, mem:
    return Packet.bytes(core.make_u8(64))
func relay_one() -> Packet uses alloc, mem:
    return leaf()
func relay_two() -> Packet uses alloc, mem:
    return relay_one()
func step(i: Int) -> Int uses alloc, mem:
    let packet: Packet = relay_two()
    match packet:
    case Packet.bytes(data):
        return data.len - 64
    case Packet.empty:
        return 1
` + collectionNestedLoopMainV13},
}

var loopInoutTransferRowsV13 = []nativeLaneRowV13{
	{"loop_carried_inout_identity", 1, `struct Box:
    data: []u8
func mutate(value: inout Box, mark: Int) -> Int:
    value.data[0] = mark
    return value.data[0] - mark
func step(i: Int) -> Int uses alloc, mem:
    var box: Box = Box(data: core.make_u8(32))
    var j: Int = 0
    var result: Int = 0
    while j < 3:
        let delta: Int = mutate(box, j + 1)
        result = result + delta
        j = j + 1
    return result
` + collectionNestedLoopMainV13},
}

// requireNativeLaneRowsV13 builds each row on the default lane and on explicit
// v2 at 1,000 and 2,000 iterations. Default must run clean; explicit v2 must
// select v2, release every birth exactly, and keep RSS flat.
func requireNativeLaneRowsV13(t *testing.T, rows []nativeLaneRowV13) {
	t.Helper()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires linux-x64")
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			build := func(iterations int, explicit bool) int64 {
				t.Helper()
				dir := t.TempDir()
				input := filepath.Join(dir, "main.tetra")
				binary := filepath.Join(dir, "program")
				source := strings.ReplaceAll(row.source, "ITERATIONS", strconv.Itoa(iterations))
				if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
					t.Fatal(err)
				}
				stats, err := compiler.BuildFileWithStatsOpt(
					input, binary, "linux-x64",
					compiler.BuildOptions{
						Jobs: 1, MemoryRuntimeV2: explicit, EmitMemoryReport: true,
					},
				)
				if err != nil {
					t.Fatalf("build iterations=%d explicit=%t: %v", iterations, explicit, err)
				}
				if stats.MemoryRuntimeSelection == nil ||
					stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
					t.Fatalf("explicit=%t selected another route: %+v",
						explicit, stats.MemoryRuntimeSelection)
				}
				if !explicit {
					output, runErr := testkit.NativeCombinedOutput(binary)
					if runErr != nil || len(output) != 0 {
						t.Fatalf("default result: error=%v output=%q", runErr, output)
					}
					return 0
				}
				return testkit.RequireGlobalOwnedNativePeakRSSV8(
					t, binary, row.births*uint64(iterations),
				)
			}
			_ = build(1000, false)
			var peaks [2]int64
			for index, iterations := range []int{1000, 2000} {
				t.Run(fmt.Sprintf("explicit-v2-%d", iterations), func(t *testing.T) {
					peaks[index] = build(iterations, true)
				})
			}
			if peaks[1] > peaks[0]+512 {
				t.Fatalf("%s RSS grows with iterations: %v KiB", row.name, peaks)
			}
		})
	}
}

func TestCollectionNestedConsumedLengthNativeV13(t *testing.T) {
	t.Parallel()
	requireNativeLaneRowsV13(t, collectionNestedConsumedLengthRowsV13)
}

func TestCollectionNestedEnumOptionalPayloadNativeV13(t *testing.T) {
	t.Parallel()
	requireNativeLaneRowsV13(t, collectionEnumOptionalPayloadRowsV13)
}

func TestHeapEnumReturnChainNativeV13(t *testing.T) {
	t.Parallel()
	requireNativeLaneRowsV13(t, heapEnumReturnChainRowsV13)
}

func TestLoopInoutTransferNativeV13(t *testing.T) {
	t.Parallel()
	requireNativeLaneRowsV13(t, loopInoutTransferRowsV13)
}
