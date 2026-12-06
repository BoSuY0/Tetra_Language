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

const islandHeapDirectNativeV13 = `enum Frame:
    case bytes([]u8)
    case empty
struct IslandFrame:
    owner: island
    frame: Frame
func step() -> Int uses alloc, islands, mem:
    unsafe:
        let value: IslandFrame = IslandFrame(owner: core.island_new(4096),
            frame: Frame.bytes(core.make_u8(1048576)))
        return 0
func main() -> Int uses alloc, islands, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < ITERATIONS:
        bad = bad + step()
        i = i + 1
    return bad
`

const islandHeapNamedNativeV13 = `enum Frame:
    case bytes([]u8)
    case empty
struct IslandFrame:
    owner: island
    frame: Frame
func step() -> Int uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(4096)
        let bytes: []u8 = core.make_u8(1048576)
        let frame: Frame = Frame.bytes(bytes)
        let value: IslandFrame = IslandFrame(owner: owner, frame: frame)
        return 0
func main() -> Int uses alloc, islands, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < ITERATIONS:
        bad = bad + step()
        i = i + 1
    return bad
`

const islandHeapBorrowedNativeV13 = `enum Frame:
    case bytes([]u8)
    case empty
struct IslandFrame:
    owner: island
    frame: Frame
func step() -> Int uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(4096)
        let bytes: []u8 = core.island_make_u8(owner, 1024)
        let frame: Frame = Frame.bytes(bytes)
        let value: IslandFrame = IslandFrame(owner: owner, frame: frame)
        return 0
func main() -> Int uses alloc, islands, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < ITERATIONS:
        bad = bad + step()
        i = i + 1
    return bad
`

const islandEnumMutableNativeV13 = `enum Frame:
    case held(island)
    case empty
func step() -> Int uses alloc, islands, mem:
    unsafe:
        var frame: Frame = Frame.held(core.island_new(4096))
        frame = Frame.held(core.island_new(8192))
        return 0
func main() -> Int uses alloc, islands, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < ITERATIONS:
        bad = bad + step()
        i = i + 1
    return bad
`

func TestIslandExactAggregateTransferNativeV13(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path is unavailable")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "../../.."))
	scratch := filepath.Join(root, ".cache", "island-exact-aggregate-v13")
	if session := os.Getenv("W3_SESSION"); session != "" {
		// W3 sessions may be nested labels such as "w13/lane".
		if !filepath.IsLocal(session) {
			t.Fatal("invalid test session")
		}
		scratch = filepath.Join(
			root,
			".cache",
			"memory-w3-20261011",
			session,
			"w12c",
			"island-exact-aggregate-native-tests",
		)
	}
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name       string
		source     string
		heapBirths bool
	}{
		{"island-heap-direct", islandHeapDirectNativeV13, true},
		{"island-heap-named", islandHeapNamedNativeV13, true},
		{"island-heap-borrowed", islandHeapBorrowedNativeV13, false},
		{"island-enum-mutable", islandEnumMutableNativeV13, false},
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
							input := filepath.Join(dir, "aggregate.tetra")
							binary := filepath.Join(dir, "aggregate")
							source := strings.ReplaceAll(
								row.source,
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
								t.Fatalf(
									"aggregate selected another route: %+v",
									stats.MemoryRuntimeSelection,
								)
							}
							if row.heapBirths {
								// Measure in a THP-disabled fresh helper. Under
								// load a 1 MiB untouched payload can land on one
								// 2 MiB huge page in either count's image. The
								// exact birth count and the bound do not change.
								evidence := islandNativeRowsTraceV14(
									t,
									binary,
									true,
									uint64(count),
								)
								peaks[index] = evidence.PeakKiB
								t.Logf(
									"heap row births=releases=%d peak=%d KiB %s",
									evidence.HeapBirths,
									evidence.PeakKiB,
									evidence.THP,
								)
							} else {
								testkit.RequireIslandNativeReleaseV2(t, binary, 0, "")
								peaks[index] = islandNativeFreshRSSV10(t, binary)
							}
						})
					}
					if peaks[1] > peaks[0]+512 {
						t.Fatalf(
							"native RSS grows with iteration count: %v KiB",
							peaks,
						)
					}
				})
			}
		})
	}
}
