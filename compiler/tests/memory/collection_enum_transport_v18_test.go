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

// Closure enum collection roots that cross a function boundary as one whole
// owner: a consume parameter the callee reads through the guarded slot or
// only measures, and a whole root returned to the caller. Each iteration
// births the backing and, for a String capture, the captured text, and the
// traced run releases each exactly once.
func collectionEnumTransportRowsV18() []struct {
	name   string
	births int
	source string
} {
	type row = struct {
		name   string
		births int
		source string
	}
	holder := closureCollectionTransportHolderV16
	var rows []row
	for _, capture := range []string{"int", "string"} {
		births := 1
		if capture == "string" {
			births = 2
		}
		record := closureCollectionTransportStepV16("Holder", "Holder(cb: callback)", capture)
		function := closureCollectionTransportStepV16("fn() -> Int", "callback", capture)
		rows = append(rows, row{"record-consume-read-" + capture, births,
			holder + `func run(values: consume []Holder) -> Int:
    return values[0].cb()
` + record + "    return run(values) - 3\n"})
		rows = append(rows, row{"function-consume-len-" + capture, births,
			`func run(values: consume []fn() -> Int) -> Int:
    return values.len + 2
` + function + "    return run(values) - 3\n"})
		maker := strings.Replace(record, "func step(i: Int) -> Int uses alloc, mem:",
			"func make(i: Int) -> []Holder uses alloc, mem:", 1)
		rows = append(rows, row{"record-return-" + capture, births,
			holder + maker + `    return values
func step(i: Int) -> Int uses alloc, mem:
    let values: []Holder = make(i)
    return values[0].cb() - 3
`})
	}
	return rows
}

func TestCollectionEnumTransportNativeV18(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native closure collection evidence requires linux-x64")
	}
	for _, row := range collectionEnumTransportRowsV18() {
		t.Run(row.name, func(t *testing.T) {
			build := func(iterations int, explicit bool) int64 {
				t.Helper()
				dir := t.TempDir()
				input := filepath.Join(dir, "main.tetra")
				binary := filepath.Join(dir, "program")
				source := row.source + strings.ReplaceAll(closureCollectionTransportMainV16,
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
			// String rows stop at 4000 like the other traced String rows.
			long := 20000
			if strings.HasSuffix(row.name, "-string") {
				long = 4000
			}
			var peaks [2]int64
			for index, iterations := range []int{1000, long} {
				peaks[index] = build(iterations, true)
			}
			if peaks[1] > peaks[0]+512 {
				t.Fatalf("closure collection transport RSS grows with iterations: %v KiB", peaks)
			}
			t.Logf("peaks %v KiB", peaks)
		})
	}
}
