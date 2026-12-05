package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

// A returned enum whose cases carry a capturing function value directly is a
// whole result carrier (closureWholeResultCarrierV14). Each row returns one per
// iteration; its one owned capture must be released exactly once.
const closureReturnedEnumMainV14 = `func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(4096)
    bytes[0] = 7
    return bytes
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < ITERATIONS:
        bad = bad + step(i)
        i = i + 1
    return bad
`

var closureReturnedEnumRowsV14 = []struct {
	name   string
	births int
	enum   string
	step   string
}{
	{"bytes-capture", 1, `enum Callback:
    case some(fn() -> Int)
    case empty
`, `func make(data: consume []u8) -> Callback:
    let callback: fn() -> Int = fn() -> Int:
        return data[0]
    return Callback.some(callback)
func step(i: Int) -> Int uses alloc, mem:
    let value: Callback = make(fill())
    match value:
    case Callback.some(call):
        return call() - 7
    case Callback.empty:
        return 1
`},
	{"two-function-cases", 1, `enum Callback:
    case first(fn() -> Int)
    case second(fn() -> Int)
`, `func make(data: consume []u8) -> Callback:
    let callback: fn() -> Int = fn() -> Int:
        return data[0]
    return Callback.second(callback)
func step(i: Int) -> Int uses alloc, mem:
    let value: Callback = make(fill())
    match value:
    case Callback.first(call):
        return call()
    case Callback.second(call):
        return call() - 7
`},
}

func TestClosureReturnedEnumNativeV14(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native closure enum result evidence requires linux-x64")
	}
	for _, row := range closureReturnedEnumRowsV14 {
		t.Run(row.name, func(t *testing.T) {
			build := func(iterations int, explicit bool) int64 {
				t.Helper()
				dir := t.TempDir()
				input := filepath.Join(dir, "main.tetra")
				binary := filepath.Join(dir, "program")
				source := row.enum + row.step + strings.ReplaceAll(closureReturnedEnumMainV14,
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
				t.Fatalf("returned closure enum RSS grows with iterations: %v KiB", peaks)
			}
			t.Logf("peaks %v KiB", peaks)
		})
	}
}
