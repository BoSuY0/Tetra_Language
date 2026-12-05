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

const closureCollectionOwnedCapturePreludeV14 = `struct Holder:
    cb: fn() -> Int
func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(4096)
    bytes[0] = 7
    return bytes
`

const closureCollectionOwnedCaptureMainV14 = `func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < ITERATIONS:
        bad = bad + step(i)
        i = i + 1
    return bad
`

var closureCollectionOwnedCaptureRowsV14 = []struct {
	name   string
	births int
	step   string
}{
	{"record-direct-put-bytes", 2, `func step(i: Int) -> Int uses alloc, mem:
    let data: []u8 = fill()
    let callback: fn() -> Int = fn() -> Int:
        return data[0]
    var values: []Holder = core.collection_new<Holder>(1)
    values[0] = Holder(cb: callback)
    return values[0].cb() - 7
`},
	{"record-direct-put-string", 2, `func step(i: Int) -> Int uses alloc, mem:
    let text: String = "abc".copy()
    let callback: fn() -> Int = fn() -> Int:
        return text.len
    var values: []Holder = core.collection_new<Holder>(1)
    values[0] = Holder(cb: callback)
    return values[0].cb() - 3
`},
	{"record-named-put-take", 2, `func step(i: Int) -> Int uses alloc, mem:
    let data: []u8 = fill()
    let callback: fn() -> Int = fn() -> Int:
        return data[0]
    let holder: Holder = Holder(cb: callback)
    var values: []Holder = core.collection_new<Holder>(1)
    values[0] = holder
    let moved: Holder = values[0]
    return moved.cb() - 7
`},
	{"function-element-take", 2, `func step(i: Int) -> Int uses alloc, mem:
    let data: []u8 = fill()
    let callback: fn() -> Int = fn() -> Int:
        return data[0]
    var values: []fn() -> Int = core.collection_new<fn() -> Int>(1)
    values[0] = callback
    let call: fn() -> Int = values[0]
    return call() - 7
`},
}

func TestClosureCollectionOwnedCaptureNativeV14(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native closure collection evidence requires linux-x64")
	}
	for _, row := range closureCollectionOwnedCaptureRowsV14 {
		t.Run(row.name, func(t *testing.T) {
			build := func(iterations int, explicit bool) int64 {
				t.Helper()
				dir := t.TempDir()
				input := filepath.Join(dir, "main.tetra")
				binary := filepath.Join(dir, "program")
				source := closureCollectionOwnedCapturePreludeV14 + row.step +
					strings.ReplaceAll(closureCollectionOwnedCaptureMainV14,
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
				t.Fatalf("closure collection RSS grows with iterations: %v KiB", peaks)
			}
			t.Log(fmt.Sprintf("peaks %v KiB", peaks))
		})
	}
}
