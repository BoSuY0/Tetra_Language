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

const heapEnumNestedNativeV12 = `enum Inner:
    case bytes([]u8)
    case empty
enum Frame:
    case nested(Inner)
    case empty
func main() -> Int uses alloc, mem:
    var frame: Frame = Frame.empty
    var i: Int = 0
    var bad: Int = 0
    while i < ITERATIONS:
        if i % 3 == 0:
            let inner: Inner = Inner.bytes(core.make_u8(1048576))
            frame = Frame.nested(inner)
        else:
            if i % 3 == 1:
                frame = Frame.nested(Inner.empty)
            else:
                frame = Frame.empty
        match frame:
        case Frame.nested(value):
            match value:
            case Inner.bytes(bytes):
                bad = bad + bytes.len - 1048576
            case Inner.empty:
                bad = bad + 0
        case Frame.empty:
            bad = bad + 0
        i = i + 1
    return bad
`

const heapEnumCollectionNativeV12 = `enum Packet:
    case bytes([]u8)
    case empty
enum Group:
    case children([]Packet)
    case empty
enum Frame:
    case groups([]Group)
    case empty
func main() -> Int uses alloc, mem:
    var frame: Frame = Frame.empty
    var i: Int = 0
    while i < ITERATIONS:
        var groups: []Group = core.collection_new<Group>(2)
        var packets: []Packet = core.collection_new<Packet>(2)
        let packet: Packet = Packet.bytes(core.make_u8(1048576))
        packets[0] = packet
        let group: Group = Group.children(packets)
        groups[0] = group
        if i % 2 == 0:
            frame = Frame.groups(groups)
        else:
            frame = Frame.empty
        i = i + 1
    return 0
`

const heapEnumGuardedCollectionNativeV12 = `enum Inner:
    case bytes([]u8)
    case empty
enum Packet:
    case nested(Inner)
    case empty
enum Frame:
    case packets([]Packet)
    case empty
func main() -> Int uses alloc, mem:
    var frame: Frame = Frame.empty
    var i: Int = 0
    while i < ITERATIONS:
        if i % 2 == 0:
            var packetsA: []Packet = core.collection_new<Packet>(2)
            let innerA: Inner = Inner.bytes(core.make_u8(1048576))
            let packetA: Packet = Packet.nested(innerA)
            packetsA[0] = packetA
            frame = Frame.packets(packetsA)
        else:
            var packetsB: []Packet = core.collection_new<Packet>(2)
            let innerB: Inner = Inner.empty
            let packetB: Packet = Packet.nested(innerB)
            packetsB[0] = packetB
            frame = Frame.packets(packetsB)
        i = i + 1
    return 0
`

const heapEnumOptionalStructNativeV12 = `struct Box:
    text: String?
    data: []u8
enum Frame:
    case box(Box)
    case empty
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(4096)
func step(i: Int) -> Int uses alloc, mem:
    let value: Box = Box(text: "abcd".copy(), data: fill())
    let frame: Frame = Frame.box(value)
    match frame:
    case Frame.box(box):
        if let text = box.text:
            return text.len + box.data.len - 4100
        return 1
    case Frame.empty:
        return 1
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < ITERATIONS:
        bad = bad + step(i)
        i = i + 1
    return bad
`

const heapEnumOptionalConsumedNativeV12 = `enum Inner:
    case bytes([]u8)
    case empty
enum Outer:
    case value(Inner?)
    case empty
func measure(value: consume Outer) -> Int:
    match value:
    case Outer.value(maybe):
        if let inner = maybe:
            match inner:
            case Inner.bytes(bytes):
                return bytes.len
            case Inner.empty:
                return 0
        return 0
    case Outer.empty:
        return 0
func step(i: Int) -> Int uses alloc, mem:
    let inner: Inner = Inner.bytes(core.make_u8(4096))
    let maybe: Inner? = inner
    let frame: Outer = Outer.value(maybe)
    return measure(frame) - 4096
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < ITERATIONS:
        bad = bad + step(i)
        i = i + 1
    return bad
`

const heapEnumForwardNativeV12 = `enum Inner:
    case text(String)
    case empty
enum Outer:
    case value(Inner)
    case empty
func forward(value: consume Outer) -> Outer:
    return value
func step(i: Int) -> Int uses alloc, mem:
    let inner: Inner = Inner.text("abc".copy())
    let first: Outer = Outer.value(inner)
    let second: Outer = forward(first)
    match second:
    case Outer.value(value):
        match value:
        case Inner.text(text):
            return text.len - 3
        case Inner.empty:
            return 1
    case Outer.empty:
        return 1
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < ITERATIONS:
        bad = bad + step(i)
        i = i + 1
    return bad
`

const islandEnumNamedNestedNativeV12 = `enum Inner:
    case held(island)
    case empty
enum Frame:
    case value(Inner)
    case empty
func sink(value: consume Frame) -> Int:
    return 0
func step(i: Int) -> Int uses alloc, islands, mem:
    unsafe:
        let inner: Inner = Inner.held(core.island_new(4096))
        let frame: Frame = Frame.value(inner)
        return sink(frame)
func main() -> Int uses alloc, islands, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < ITERATIONS:
        bad = bad + step(i)
        i = i + 1
    return bad
`

func TestHeapEnumFrameNativeV12(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path is unavailable")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "../../.."))
	scratch := filepath.Join(root, ".cache", "heap-enum-frames-v12")
	if session := os.Getenv("W3_SESSION"); session != "" {
		// W3 sessions may be nested labels such as "w13/lane".
		if !filepath.IsLocal(session) {
			t.Fatal("invalid test session")
		}
		scratch = filepath.Join(root, ".cache", "memory-w3-20261011", session,
			"w12", "heap-enum-frame-native-tests")
	}
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name   string
		source string
		births func(int) uint64
	}{
		{"nested_guard", heapEnumNestedNativeV12, func(count int) uint64 {
			return uint64((count + 2) / 3)
		}},
		{"collection_holding_collection", heapEnumCollectionNativeV12,
			func(count int) uint64 { return uint64(3 * count) }},
		{"collection_holding_enum", heapEnumGuardedCollectionNativeV12,
			func(count int) uint64 { return uint64(count + (count+1)/2) }},
		{"optional_struct_frame", heapEnumOptionalStructNativeV12,
			func(count int) uint64 { return uint64(2 * count) }},
		{"optional_consumed_frame", heapEnumOptionalConsumedNativeV12,
			func(count int) uint64 { return uint64(count) }},
		{"nested_forward_frame", heapEnumForwardNativeV12,
			func(count int) uint64 { return uint64(count) }},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			for _, lane := range []struct {
				name     string
				explicit bool
			}{{"default", false}, {"explicit-v2", true}} {
				t.Run(lane.name, func(t *testing.T) {
					t.Parallel()
					var peaks [2]int64
					for index, count := range []int{1000, 2000} {
						t.Run(fmt.Sprintf("iterations-%d", count), func(t *testing.T) {
							dir, err := os.MkdirTemp(scratch, row.name+"-")
							if err != nil {
								t.Fatal(err)
							}
							input := filepath.Join(dir, "frame.tetra")
							binary := filepath.Join(dir, "frame")
							source := strings.ReplaceAll(
								row.source, "ITERATIONS", strconv.Itoa(count),
							)
							if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
								t.Fatal(err)
							}
							stats, err := compiler.BuildFileWithStatsOpt(
								input,
								binary,
								"linux-x64",
								compiler.BuildOptions{
									Jobs:             1,
									MemoryRuntimeV2:  lane.explicit,
									EmitMemoryReport: true,
								},
							)
							if err != nil {
								t.Fatal(err)
							}
							if stats.MemoryRuntimeSelection == nil ||
								stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
								t.Fatalf("frame selected another route: %+v",
									stats.MemoryRuntimeSelection)
							}
							peaks[index] = testkit.RequireGlobalOwnedNativePeakRSSV8(
								t, binary, row.births(count),
							)
						})
					}
					if peaks[1] > peaks[0]+512 {
						t.Fatalf("native RSS grows with iteration count: %v KiB", peaks)
					}
				})
			}
		})
	}
}

func TestIslandEnumNamedNestedNativeV12(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path is unavailable")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "../../.."))
	scratch := filepath.Join(root, ".cache", "island-enum-frame-v12")
	if session := os.Getenv("W3_SESSION"); session != "" {
		// W3 sessions may be nested labels such as "w13/lane".
		if !filepath.IsLocal(session) {
			t.Fatal("invalid test session")
		}
		scratch = filepath.Join(root, ".cache", "memory-w3-20261011", session,
			"w12", "island-enum-frame-native-tests")
	}
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, lane := range []struct {
		name     string
		explicit bool
	}{{"default", false}, {"explicit-v2", true}} {
		t.Run(lane.name, func(t *testing.T) {
			var peaks [2]int64
			for index, count := range []int{1000, 2000} {
				t.Run(fmt.Sprintf("iterations-%d", count), func(t *testing.T) {
					dir, err := os.MkdirTemp(scratch, "named-nested-")
					if err != nil {
						t.Fatal(err)
					}
					input := filepath.Join(dir, "frame.tetra")
					binary := filepath.Join(dir, "frame")
					source := strings.ReplaceAll(
						islandEnumNamedNestedNativeV12,
						"ITERATIONS",
						strconv.Itoa(count),
					)
					if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
						t.Fatal(err)
					}
					stats, err := compiler.BuildFileWithStatsOpt(
						input,
						binary,
						"linux-x64",
						compiler.BuildOptions{
							Jobs: 1, MemoryRuntimeV2: lane.explicit,
							EmitMemoryReport: true,
						},
					)
					if err != nil {
						t.Fatal(err)
					}
					if stats.MemoryRuntimeSelection == nil ||
						stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
						t.Fatalf("frame selected another route: %+v",
							stats.MemoryRuntimeSelection)
					}
					testkit.RequireIslandNativeReleaseV2(t, binary, 0, "")
					peaks[index] = islandNativeFreshRSSV10(t, binary)
				})
			}
			if peaks[1] > peaks[0]+512 {
				t.Fatalf("native RSS grows with iteration count: %v KiB", peaks)
			}
		})
	}
}
