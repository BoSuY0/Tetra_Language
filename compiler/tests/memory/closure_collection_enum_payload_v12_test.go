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

const closureCollectionEnumPayloadNativeV12 = `enum Callback:
    case some(fn() -> Int)
    case empty
struct Outer:
    values: []Callback
func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(4096)
    bytes[0] = 7
    return bytes
func step(i: Int) -> Int uses alloc, mem:
    let data: []u8 = fill()
    let callback: fn() -> Int = fn() -> Int:
        return data[0]
    var values: []Callback = core.collection_new<Callback>(1)
    values[0] = Callback.some(callback)
    let outer: Outer = Outer(values: values)
    return outer.values.len - 1
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < ITERATIONS:
        bad = bad + step(i)
        i = i + 1
    return bad
`

func TestClosureCollectionEnumPayloadNativeV12(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native closure collection evidence requires linux-x64")
	}
	build := func(name string, iterations int, explicit bool) (string, int64) {
		t.Helper()
		dir := t.TempDir()
		input := filepath.Join(dir, "main.tetra")
		binary := filepath.Join(dir, "program")
		source := strings.ReplaceAll(
			closureCollectionEnumPayloadNativeV12,
			"ITERATIONS",
			strconv.Itoa(iterations),
		)
		if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		stats, err := compiler.BuildFileWithStatsOpt(
			input,
			binary,
			"linux-x64",
			compiler.BuildOptions{
				Jobs: 1, MemoryRuntimeV2: explicit, EmitMemoryReport: true,
			},
		)
		if err != nil {
			t.Fatalf("%s build: %v", name, err)
		}
		if explicit && (stats.MemoryRuntimeSelection == nil ||
			stats.MemoryRuntimeSelection.SelectedRoute != "v2") {
			t.Fatalf("%s selected another route: %+v", name, stats.MemoryRuntimeSelection)
		}
		if !explicit {
			output, runErr := testkit.NativeCombinedOutput(binary)
			if runErr != nil || len(output) != 0 {
				t.Fatalf("%s result: error=%v output=%q", name, runErr, output)
			}
			return binary, 0
		}
		peak := testkit.RequireGlobalOwnedNativePeakRSSV8(
			t,
			binary,
			uint64(2*iterations),
		)
		return binary, peak
	}
	_, _ = build("default", 1000, false)
	var peaks [2]int64
	for index, iterations := range []int{1000, 2000} {
		_, peaks[index] = build(
			fmt.Sprintf("explicit-v2-%d", iterations),
			iterations,
			true,
		)
	}
	if peaks[1] > peaks[0]+512 {
		t.Fatalf("closure collection RSS grows with iterations: %v KiB", peaks)
	}
}
