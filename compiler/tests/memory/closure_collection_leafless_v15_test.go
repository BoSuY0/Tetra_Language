package memory_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

const closureCollectionLeaflessPreludeV15 = `struct Holder:
    cb: fn() -> Int
func pick(n: Int) -> Int:
    return n - 1
`

const closureCollectionLeaflessMainV15 = `func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < ITERATIONS:
        bad = bad + step(i)
        i = i + 1
    return bad
`

// Leafless closure elements own no heap leaf: each iteration births only the
// collection backing, and the element itself has zero heap traffic.
var closureCollectionLeaflessRowsV15 = []struct {
	name   string
	births int
	step   string
}{
	{"record-int-capture-direct-put", 1, `func step(i: Int) -> Int uses alloc, mem:
    let k: Int = 3
    let callback: fn() -> Int = fn() -> Int:
        return k
    var values: []Holder = core.collection_new<Holder>(1)
    values[0] = Holder(cb: callback)
    return values[0].cb() - 3
`},
	{"record-int-capture-named-take", 1, `func step(i: Int) -> Int uses alloc, mem:
    let k: Int = 3
    let callback: fn() -> Int = fn() -> Int:
        return k
    let holder: Holder = Holder(cb: callback)
    var values: []Holder = core.collection_new<Holder>(1)
    values[0] = holder
    let moved: Holder = values[0]
    return moved.cb() - 3
`},
	{"record-int-capture-overwrite", 1, `func step(i: Int) -> Int uses alloc, mem:
    let k: Int = 3
    let j: Int = 4
    let first: fn() -> Int = fn() -> Int:
        return k
    let second: fn() -> Int = fn() -> Int:
        return j
    var values: []Holder = core.collection_new<Holder>(1)
    values[0] = Holder(cb: first)
    values[0] = Holder(cb: second)
    return values[0].cb() - 4
`},
	{"function-element-take", 1, `func step(i: Int) -> Int uses alloc, mem:
    let k: Int = 3
    let callback: fn() -> Int = fn() -> Int:
        return k
    var values: []fn() -> Int = core.collection_new<fn() -> Int>(1)
    values[0] = callback
    let call: fn() -> Int = values[0]
    return call() - 3
`},
	// A function that exits after the put still frees the backing once on
	// both paths; the release dataflow sees the marked leafless store.
	{"record-int-capture-early-return-after-put", 1, `func step(i: Int) -> Int uses alloc, mem:
    let k: Int = 3 + i
    let callback: fn() -> Int = fn() -> Int:
        return k
    var values: []Holder = core.collection_new<Holder>(2)
    values[0] = Holder(cb: callback)
    if i % 2 == 0:
        return 0
    return values[0].cb() - k
`},
	{"record-int-capture-early-return-then-take", 1, `func step(i: Int) -> Int uses alloc, mem:
    let k: Int = 3 + i
    let callback: fn() -> Int = fn() -> Int:
        return k
    var values: []Holder = core.collection_new<Holder>(2)
    values[0] = Holder(cb: callback)
    if i % 2 == 0:
        return 0
    let moved: Holder = values[0]
    return moved.cb() - k
`},
	{"function-element-early-return-after-put", 1, `func step(i: Int) -> Int uses alloc, mem:
    let k: Int = 3
    let callback: fn() -> Int = fn() -> Int:
        return k
    var values: []fn() -> Int = core.collection_new<fn() -> Int>(1)
    values[0] = callback
    if i % 3 == 0:
        return 0
    let call: fn() -> Int = values[0]
    return call() - 3
`},
}

func TestClosureCollectionLeaflessNativeV15(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native closure collection evidence requires linux-x64")
	}
	for _, row := range closureCollectionLeaflessRowsV15 {
		t.Run(row.name, func(t *testing.T) {
			build := func(iterations int, explicit bool) int64 {
				t.Helper()
				dir := t.TempDir()
				input := filepath.Join(dir, "main.tetra")
				binary := filepath.Join(dir, "program")
				source := closureCollectionLeaflessPreludeV15 + row.step +
					strings.ReplaceAll(closureCollectionLeaflessMainV15,
						"ITERATIONS", strconv.Itoa(iterations))
				if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
					t.Fatal(err)
				}
				stats, err := compiler.BuildFileWithStatsOpt(input, binary, "linux-x64",
					compiler.BuildOptions{
						Jobs: 1, MemoryRuntimeV2: explicit, EmitMemoryReport: true,
					})
				if err != nil {
					t.Fatalf("build %d explicit=%v: %v", iterations, explicit, err)
				}
				if stats.MemoryRuntimeSelection == nil ||
					stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
					t.Fatalf("selected another route: %+v", stats.MemoryRuntimeSelection)
				}
				if !explicit {
					output, runErr := testkit.NativeCombinedOutput(binary)
					if runErr != nil || len(output) != 0 {
						t.Fatalf("default result: error=%v output=%q", runErr, output)
					}
					return 0
				}
				return testkit.RequireGlobalOwnedNativePeakRSSV8(
					t, binary, uint64(row.births*iterations))
			}
			_ = build(1000, false)
			var peaks [2]int64
			for index, iterations := range []int{1000, 2000} {
				peaks[index] = build(iterations, true)
			}
			if peaks[1] > peaks[0]+512 {
				t.Fatalf("leafless closure collection RSS grows with iterations: %v KiB", peaks)
			}
			t.Logf("peaks %v KiB", peaks)
		})
	}
}

// A leafless put outside the checked length still traps on the capacity guard
// (exit 1, no output), while the same put at an in-bounds index exits 0.
func TestClosureCollectionLeaflessCapacityTrapNativeV15(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native closure collection evidence requires linux-x64")
	}
	for _, row := range []struct {
		index string
		code  int
	}{{"pick(2)", 1}, {"pick(1)", 0}} {
		dir := t.TempDir()
		input := filepath.Join(dir, "main.tetra")
		binary := filepath.Join(dir, "program")
		source := closureCollectionLeaflessPreludeV15 + `func main() -> Int uses alloc, mem:
    let k: Int = 3
    let callback: fn() -> Int = fn() -> Int:
        return k
    let holder: Holder = Holder(cb: callback)
    var values: []Holder = core.collection_new<Holder>(1)
    values[INDEX] = holder
    return 0
`
		source = strings.ReplaceAll(source, "INDEX", row.index)
		if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := compiler.BuildFileWithStatsOpt(input, binary, "linux-x64",
			compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true}); err != nil {
			t.Fatalf("build %s: %v", row.index, err)
		}
		output, err := testkit.NativeCombinedOutput(binary)
		code := 0
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		} else if err != nil {
			t.Fatalf("run %s: %v", row.index, err)
		}
		if code != row.code || len(output) != 0 {
			t.Fatalf("values[%s]: exit %d output %q, want exit %d and no output",
				row.index, code, output, row.code)
		}
	}
}
