package memory_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
)

// islandNativeRowV14 is one source shape. Loop shapes repeat step() N times
// with N replacing ITERATIONS; births are exact functions of N.
type islandNativeRowV14 struct {
	name, source, file string
	loop               bool
	islands, heap      func(n int) int
	// refusal is the exact build diagnostic on both lanes, with INPUT in
	// place of the input path. A refused shape is never run.
	refusal string
	// defect marks a recorded defect without a stable diagnostic. Its build
	// may fail with any text, which is logged and never pinned, and must then
	// leave no executable. Once a later wave admits the shape, the row runs
	// as an ordinary native row with the islands and heap counts below.
	defect bool
}

func islandNativeRowsCountV14(per int) func(int) int {
	return func(n int) int { return per * n }
}

const islandNativeRowsLoopMainV14 = `func main() -> Int uses alloc, islands, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < ITERATIONS:
        bad = bad + step()
        i = i + 1
    return bad
`

// SPEC-reset: allocate, reset, allocate again from the successor, drop.
const islandNativeRowsResetV14 = `func step() -> Int uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(4096)
        if true:
            let bytes: []u8 = core.island_make_u8(first, 64)
            let value: Int = bytes[0]
        let second: island = core.island_reset(first)
        let again: []u8 = core.island_make_u8(second, 64)
        let result: Int = again[0]
        drop(second)
        return result
` + islandNativeRowsLoopMainV14

// SHAPE-enums v12: a named nested Island enum frame consumed by a scalar sink.
const islandNativeRowsEnumFrameV14 = `enum Inner:
    case held(island)
    case empty
enum Frame:
    case value(Inner)
    case empty
func sink(value: consume Frame) -> Int:
    return 0
func step() -> Int uses alloc, islands, mem:
    unsafe:
        let inner: Inner = Inner.held(core.island_new(64))
        let frame: Frame = Frame.value(inner)
        return sink(frame)
` + islandNativeRowsLoopMainV14

// SHAPE-enums v13: direct active rebind of a mutable Island enum.
const islandNativeRowsEnumMutableV14 = `enum Frame:
    case held(island)
    case empty
func step() -> Int uses alloc, islands, mem:
    unsafe:
        var frame: Frame = Frame.held(core.island_new(4096))
        frame = Frame.held(core.island_new(8192))
        return 0
` + islandNativeRowsLoopMainV14

// SHAPE-collections v12: one put and one take of an Island struct element.
const islandNativeRowsCollectionV14 = `struct Box:
    value: island
func step() -> Int uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        var boxes: []Box = core.collection_new<Box>(1)
        boxes[0] = Box(value: owner)
        let box: Box = boxes[0]
        drop(box.value)
        return 0
` + islandNativeRowsLoopMainV14

// The named form of the v13 rebind. It was outside the release lifecycle on
// 2026-10-31 (recorded defect, no stable code).
const islandNativeRowsEnumNamedV14 = `enum Frame:
    case held(island)
    case empty
func main() -> Int uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(64)
        var frame: Frame = Frame.held(first)
        let second: island = core.island_new(128)
        frame = Frame.held(second)
        return 0
`

func islandNativeRowsLoopV14() []islandNativeRowV14 {
	return []islandNativeRowV14{
		{name: "reset", source: islandNativeRowsResetV14, loop: true,
			islands: islandNativeRowsCountV14(1), heap: islandNativeRowsCountV14(0)},
		{name: "enum-frame-nested", source: islandNativeRowsEnumFrameV14, loop: true,
			islands: islandNativeRowsCountV14(1), heap: islandNativeRowsCountV14(0)},
		{name: "enum-mutable-direct", source: islandNativeRowsEnumMutableV14, loop: true,
			islands: islandNativeRowsCountV14(2), heap: islandNativeRowsCountV14(0)},
		{name: "collection-transport", source: islandNativeRowsCollectionV14, loop: true,
			islands: islandNativeRowsCountV14(1), heap: islandNativeRowsCountV14(1)},
	}
}

func islandNativeRowsServicesV14() []islandNativeRowV14 {
	const base = "examples/services/microservices/memory/islands/"
	one, none := islandNativeRowsCountV14(1), islandNativeRowsCountV14(0)
	return []islandNativeRowV14{
		{name: "bool-flags", file: base + "core/island_bool_flags_service.tetra",
			islands: one, heap: none},
		{name: "slice-matrix", file: base + "core/island_slice_matrix_service.tetra",
			islands: one, heap: none},
		{name: "optional-generic-box",
			file:    base + "optional/memory_island_optional_generic_box_service.tetra",
			islands: one, heap: none},
		{name: "optional-struct-box",
			file:    base + "optional/memory_island_optional_struct_box_service.tetra",
			islands: one, heap: none},
		{name: "enum-mutable-named", source: islandNativeRowsEnumNamedV14, defect: true,
			islands: islandNativeRowsCountV14(2), heap: none},
	}
}

type islandNativeRowsModeV14 struct {
	name            string
	debug, optimize bool
}

var islandNativeRowsModesV14 = []islandNativeRowsModeV14{
	{"normal", false, false},
	{"debug", true, false},
	{"optimized", false, true},
	{"debug-optimized", true, true},
}

func islandNativeRowsScratchV14(t *testing.T) (string, string) {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path is unavailable")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "../../.."))
	scratch := filepath.Join(root, ".cache", "island-native-rows-v14")
	if session := os.Getenv("W3_SESSION"); session != "" {
		if !filepath.IsLocal(session) {
			t.Fatal("invalid test session")
		}
		scratch = filepath.Join(root, ".cache", "memory-w3-20261011", session,
			"island-native-rows-v14")
	}
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		t.Fatal(err)
	}
	return root, scratch
}

// buildIslandNativeRowV14 builds one row and asserts the selected route. It
// returns "" for a refused row after checking the exact refusal, or for a
// defect row whose build failed, after checking that no executable exists.
func buildIslandNativeRowV14(t *testing.T, root, scratch string, row islandNativeRowV14,
	explicit bool, mode islandNativeRowsModeV14, count int,
) string {
	t.Helper()
	dir, err := os.MkdirTemp(scratch, row.name+"-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	input, binary := filepath.Join(dir, "row.tetra"), filepath.Join(dir, "row")
	if row.file != "" {
		input = filepath.Join(root, filepath.FromSlash(row.file))
	} else {
		source := strings.ReplaceAll(row.source, "ITERATIONS", strconv.Itoa(count))
		if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stats, err := compiler.BuildFileWithStatsOpt(input, binary, "linux-x64",
		compiler.BuildOptions{
			Jobs: 1, MemoryRuntimeV2: explicit, EmitMemoryReport: true,
			IslandsDebug: mode.debug, ReleaseOptimize: mode.optimize,
		})
	lane := islandNativeRowsLaneNameV14(explicit)
	if row.refusal != "" || (row.defect && err != nil) {
		got := ""
		if err != nil {
			got = strings.ReplaceAll(err.Error(), input, "INPUT")
		}
		if row.refusal != "" && got != row.refusal {
			t.Fatalf("build refusal = %q; want %q", got, row.refusal)
		}
		if _, statErr := os.Lstat(binary); !errors.Is(statErr, fs.ErrNotExist) {
			t.Fatalf("refused build left an executable at %s (%v)", binary, statErr)
		}
		route := "refused"
		if row.defect {
			route = "refused-defect"
		}
		t.Logf("V14 row %s lane=%s route=%s diagnostic=%q", row.name, lane, route, got)
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	if row.defect {
		t.Logf("V14 row %s lane=%s: recorded defect now builds; checking it as a native row",
			row.name, lane)
	}
	if stats.MemoryRuntimeSelection == nil ||
		stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
		t.Fatalf("row selected another route: %+v", stats.MemoryRuntimeSelection)
	}
	return binary
}

func requireIslandNativeRowV14(t *testing.T, row islandNativeRowV14, binary string,
	count int,
) islandNativeRowEvidenceV14 {
	t.Helper()
	islands, heap := row.islands(count), row.heap(count)
	evidence := islandNativeRowsTraceV14(t, binary, true, uint64(heap))
	if evidence.Exit != 0 || evidence.IslandBirths != islands ||
		evidence.IslandReleases != islands {
		t.Fatalf("native evidence %+v; want exit 0 and %d Island births released once",
			evidence, islands)
	}
	t.Logf("V14 row %s route=v2 exit=%d island_births=%d island_releases=%d "+
		"heap_births=%d heap_releases=%d peak_rss_kib=%d %s",
		row.name, evidence.Exit, evidence.IslandBirths, evidence.IslandReleases,
		evidence.HeapBirths, evidence.HeapReleases, evidence.PeakKiB, evidence.THP)
	return evidence
}

func islandNativeRowsLaneNameV14(explicit bool) string {
	if explicit {
		return "explicit-v2"
	}
	return "default"
}

// TestIslandNativeRowsV14Loops covers reset, the v12/v13 enum shapes and the
// v12 collection transport on the default (Auto) lane and explicit v2. Normal
// images keep the fresh-process RSS flat across N within 512 KiB. A debug
// image retains each dropped mapping until teardown by contract, so its pair
// is bounded by 4.5 KiB per extra retained mapping on top of the 512 KiB.
func TestIslandNativeRowsV14Loops(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	root, scratch := islandNativeRowsScratchV14(t)
	for _, row := range islandNativeRowsLoopV14() {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			for _, explicit := range []bool{false, true} {
				t.Run(islandNativeRowsLaneNameV14(explicit), func(t *testing.T) {
					t.Parallel()
					for _, mode := range islandNativeRowsModesV14 {
						t.Run(mode.name, func(t *testing.T) {
							t.Parallel()
							runIslandNativeLoopRowV14(t, root, scratch, row, explicit, mode)
						})
					}
				})
			}
		})
	}
}

func runIslandNativeLoopRowV14(t *testing.T, root, scratch string,
	row islandNativeRowV14, explicit bool, mode islandNativeRowsModeV14,
) {
	t.Helper()
	counts := [2]int{1000, 2000}
	var peaks [2]int64
	for index, count := range counts {
		binary := buildIslandNativeRowV14(t, root, scratch, row, explicit, mode, count)
		peaks[index] = requireIslandNativeRowV14(t, row, binary, count).PeakKiB
	}
	bound := peaks[0] + 512
	if mode.debug {
		// Each retained debug mapping keeps its PROT_NONE 4 KiB header page
		// resident plus never-reused owner and domain metadata (about 320
		// bytes measured) until teardown, capped at 4,096 mappings.
		extra := row.islands(counts[1]) - row.islands(counts[0])
		bound += int64(extra) * 9 / 2
	}
	t.Logf("V14 row %s lane=%s mode=%s rss_pair_kib=%v bound_kib=%d",
		row.name, islandNativeRowsLaneNameV14(explicit), mode.name, peaks, bound)
	if peaks[1] > bound {
		t.Fatalf("native RSS grows with iteration count: %v KiB, bound %d", peaks, bound)
	}
}

// TestIslandNativeRowsV14Services covers the four documented microservice
// Island services (exit 0) and the named enum rebind, a recorded defect. The
// RSS pair is default versus explicit v2 for the same mode.
func TestIslandNativeRowsV14Services(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	root, scratch := islandNativeRowsScratchV14(t)
	for _, row := range islandNativeRowsServicesV14() {
		t.Run(row.name, func(t *testing.T) {
			for _, mode := range islandNativeRowsModesV14 {
				t.Run(mode.name, func(t *testing.T) {
					var peaks [2]int64
					for index, explicit := range []bool{false, true} {
						binary := buildIslandNativeRowV14(t, root, scratch, row,
							explicit, mode, 1)
						if binary == "" {
							continue
						}
						peaks[index] = requireIslandNativeRowV14(t, row, binary, 1).PeakKiB
					}
					if peaks != [2]int64{} {
						t.Logf("V14 row %s mode=%s rss_pair_kib(default,v2)=%v",
							row.name, mode.name, peaks)
					}
				})
			}
		})
	}
}

// islandNativeRowsSpecFormsV14 maps the ownership and result forms of
// docs/spec/memory/islands.md to single-shot programs. Their default-lane outcome is
// the input for the Auto-admission decision; see the lane's final report.
func islandNativeRowsSpecFormsV14() []islandNativeRowV14 {
	c := islandNativeRowsCountV14
	return []islandNativeRowV14{
		{name: "f01-scoped", islands: c(1), heap: c(0), source: `func main() -> Int
uses alloc, islands, mem:
    island(4096) as isl:
        var bytes: []u8 = core.island_make_u8(isl, 64)
        bytes[0] = 1
    return 0
`},
		{name: "f02-explicit", islands: c(1), heap: c(0), source: `func owner() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(4096)
        let bytes: []u8 = core.island_make_u8(isl, 64)
        drop(isl)
    return 0
func main() -> Int uses alloc, islands, mem:
    return owner()
`},
		{name: "f03-reset", islands: c(1), heap: c(0), source: `func reset_owner() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(4096)
        if true:
            let bytes: []u8 = core.island_make_u8(first, 64)
            let value: Int = bytes[0]
        let second: island = core.island_reset(first)
        drop(second)
    return 0
func main() -> Int uses alloc, islands, mem:
    return reset_owner()
`},
		{name: "f04-alias", islands: c(1), heap: c(0), source: `func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let first: island = owner
        let second: island = first
        let bytes: []u8 = core.island_make_u8(second, 1)
        let result: Int = bytes[0]
        drop(owner)
        return result
`},
		{name: "f05-struct-drop", islands: c(1), heap: c(1), source: `struct Pair:
    first: island
    bytes: []u8
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let pair: Pair = Pair(first: core.island_new(64), bytes: core.make_u8(8))
        let view: []u8 = core.island_make_u8(pair.first, 1)
        let result: Int = view[0]
        drop(pair)
        return result
`},
		{name: "f06-consume-bare", islands: c(1), heap: c(0),
			source: `func dispose(owner: consume island) -> Int:
    drop(owner)
    return 0
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        return dispose(owner)
`},
		{name: "f07-consume-struct-forward", islands: c(2), heap: c(0), source: `struct Pair:
    first: island
    marker: Int
    second: island
func forward(pair: consume Pair) -> Pair:
    return pair
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let input: Pair = Pair(first: core.island_new(32), marker: 19,
            second: core.island_new(64))
        let pair: Pair = forward(input)
        let first: []u8 = core.island_make_u8(pair.first, 1)
        let result: Int = first[0] + pair.marker - 19
        drop(pair)
        return result
`},
		{name: "f08-fresh-struct-result", islands: c(1), heap: c(0), source: `struct Box:
    owner: island
func create() -> Box
uses alloc, islands, mem:
    unsafe:
        let box: Box = Box(owner: core.island_new(64))
        return box
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let box: Box = create()
        let bytes: []u8 = core.island_make_u8(box.owner, 1)
        let result: Int = bytes[0]
        drop(box)
        return result
`},
		{name: "f09-optional-result", islands: c(1), heap: c(1), source: `struct Owner:
    arena: island
    bytes: []u8
func create(flag: Bool) -> Owner?
uses alloc, islands, mem:
    unsafe:
        if flag:
            return Owner(arena: core.island_new(64), bytes: make_u8(8))
        return none
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Owner? = create(true)
        drop(value)
        let other: Owner? = create(false)
        drop(other)
        return 0
`},
		{name: "f10-enum-result", islands: c(1), heap: c(2), source: `enum Owner:
    case empty
    case held(island, []u8)
    case bytes([]u8)
func create(which: Int) -> Owner uses alloc, islands, mem:
    unsafe:
        if which == 0:
            return Owner.empty
        if which == 1:
            return Owner.held(core.island_new(64), make_u8(8))
        return Owner.bytes(make_u8(8))
func main() -> Int uses alloc, islands, mem:
    var index: Int = 0
    while index < 3:
        let value: Owner = create(index)
        drop(value)
        index = index + 1
    return 0
`},
		{name: "f11-conditional-bare-return", islands: c(2), heap: c(0),
			source: `func keep(owner: consume island, flag: Bool) -> island?
uses alloc, islands, mem:
    if flag:
        return owner
    drop(owner)
    return none
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let kept: island? = keep(core.island_new(64), true)
        drop(kept)
        let gone: island? = keep(core.island_new(64), false)
        drop(gone)
        return 0
`},
		{name: "f12-nested-sum-result", islands: c(1), heap: c(0), source: `enum Inner:
    case held(island)
    case empty
enum Frame:
    case value(Inner)
    case empty
func create() -> Frame uses alloc, islands, mem:
    unsafe:
        return Frame.value(Inner.held(core.island_new(64)))
func main() -> Int uses alloc, islands, mem:
    let frame: Frame = create()
    drop(frame)
    return 0
`},
		{name: "f13-consumed-sum-param", islands: c(1), heap: c(0),
			source: strings.Replace(strings.Replace(islandNativeRowsEnumFrameV14,
				islandNativeRowsLoopMainV14, "", 1), "func step()", "func main()", 1)},
		{name: "f14-sum-replace-direct", islands: c(2), heap: c(0),
			source: strings.Replace(strings.Replace(islandNativeRowsEnumMutableV14,
				islandNativeRowsLoopMainV14, "", 1), "func step()", "func main()", 1)},
		{name: "f14-sum-replace-named", source: islandNativeRowsEnumNamedV14, defect: true,
			islands: c(2), heap: c(0)},
		{name: "f15-throwing-struct-result", islands: c(2), heap: c(0), source: `enum Failure:
    case failed
struct Box:
    owner: island
func make(fail: Bool) -> Box throws Failure
uses alloc, islands, mem:
    unsafe:
        let box: Box = Box(owner: core.island_new(64))
        if fail:
            throw Failure.failed
        return box
func inspect(fail: Bool) -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        let box: Box = try make(fail)
        let bytes: []u8 = core.island_make_u8(box.owner, 1)
        let result: Int = bytes[0]
        drop(box)
        return result
func main() -> Int
uses alloc, islands, mem:
    let success: Int = catch inspect(false):
    case Failure.failed:
        7
    let failure: Int = catch inspect(true):
    case Failure.failed:
        7
    if success != 0:
        return 1
    if failure != 7:
        return 2
    return 0
`},
		{name: "f16-throwing-optional-result", islands: c(1), heap: c(0),
			source: `enum Failure:
    case failed
func make(fail: Bool) -> island? throws Failure
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        if fail:
            drop(owner)
            throw Failure.failed
        return owner
func inspect(fail: Bool) -> Int throws Failure
uses alloc, islands, mem:
    let value: island? = try make(fail)
    drop(value)
    return 0
func main() -> Int
uses alloc, islands, mem:
    let success: Int = catch inspect(false):
    case Failure.failed:
        7
    return success
`},
		{name: "f17-collection-transport", islands: c(1), heap: c(1),
			source: strings.Replace(strings.Replace(islandNativeRowsCollectionV14,
				islandNativeRowsLoopMainV14, "", 1), "func step()", "func main()", 1)},
		{name: "f18-borrowed-make", islands: c(1), heap: c(0),
			source: `func view(owner: borrow island) -> borrow []u8
uses alloc, islands, mem:
    unsafe:
        return core.island_make_u8(owner, 4)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        var bytes: []u8 = view(owner)
        bytes[0] = 13
        let result: Int = bytes[0]
        drop(owner)
        return result - 13
`},
		{name: "f19-scope-escape", source: `func leak() -> []u8
uses alloc, islands, mem:
    island(64) as isl:
        let bytes: []u8 = core.island_make_u8(isl, 4)
        return bytes
    return core.make_u8(1)
func main() -> Int uses alloc, islands, mem:
    let bytes: []u8 = leak()
    return 0
`, refusal: "INPUT:5:9: slice from scoped island cannot escape to outer scope " +
			"(value: isl#0(isl), target: root)"},
		{name: "f20-reset-live-borrow", source: `func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(64)
        let bytes: []u8 = core.island_make_u8(first, 4)
        let second: island = core.island_reset(first)
        let value: Int = bytes[0]
        drop(second)
        return value
`, refusal: "INPUT:6:48: cannot reset island 'first' while borrowed slice 'bytes' is alive"},
		{name: "f21-double-drop", source: `func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        drop(owner)
        drop(owner)
        return 0
`, refusal: "INPUT:6:14: cannot use dropped resource 'owner' (dropped at INPUT:5:14)"},
		{name: "f22-zero-capacity", islands: c(1), heap: c(0), source: `func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(0)
        drop(owner)
        return 0
`},
	}
}

// TestIslandNativeRowsV14SpecForms records the default-lane outcome of each
// spec form with exact Island and heap conservation, in the normal profile.
func TestIslandNativeRowsV14SpecForms(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	root, scratch := islandNativeRowsScratchV14(t)
	for _, row := range islandNativeRowsSpecFormsV14() {
		t.Run(row.name, func(t *testing.T) {
			var peaks [2]int64
			for index, explicit := range []bool{false, true} {
				binary := buildIslandNativeRowV14(t, root, scratch, row, explicit,
					islandNativeRowsModesV14[0], 1)
				if binary == "" {
					continue
				}
				peaks[index] = requireIslandNativeRowV14(t, row, binary, 1).PeakKiB
			}
			if peaks != [2]int64{} {
				t.Logf("V14 row %s rss_pair_kib(default,v2)=%v", row.name, peaks)
			}
		})
	}
}
