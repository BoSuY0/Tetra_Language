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

const closureCollectionTransportHolderV16 = `struct Holder:
    cb: fn() -> Int
`

const closureCollectionTransportMainV16 = `func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < ITERATIONS:
        bad = bad + step(i)
        i = i + 1
    return bad
`

func closureCollectionTransportStepV16(element, put, capture string) string {
	text := `func step(i: Int) -> Int uses alloc, mem:
    let k: Int = 3
    let callback: fn() -> Int = fn() -> Int:
        return k
`
	if capture == "string" {
		text = `func step(i: Int) -> Int uses alloc, mem:
    let text: String = "abc".copy()
    let callback: fn() -> Int = fn() -> Int:
        return text.len
`
	}
	return text + "    var values: []" + element + " = core.collection_new<" + element +
		">(1)\n    values[0] = " + put + "\n"
}

// A borrowed whole closure collection root that the callee only measures:
// the caller keeps the only owner, so each iteration births the backing and,
// for a String capture, the captured text, and releases both exactly once.
func closureCollectionTransportRowsV16() []struct {
	name   string
	births int
	source string
} {
	type row = struct {
		name   string
		births int
		source string
	}
	var rows []row
	for _, capture := range []string{"int", "string"} {
		births := 1
		if capture == "string" {
			births = 2
		}
		rows = append(rows, row{"function-borrow-len-" + capture, births,
			`func run(values: borrow []fn() -> Int) -> Int:
    return values.len + 2
` + closureCollectionTransportStepV16("fn() -> Int", "callback", capture) +
				"    return run(values) - 3\n"})
		rows = append(rows, row{"record-borrow-len-then-call-" + capture, births,
			closureCollectionTransportHolderV16 + `func run(values: borrow []Holder) -> Int:
    return values.len + 2
` + closureCollectionTransportStepV16("Holder", "Holder(cb: callback)", capture) +
				"    let n: Int = run(values)\n    return values[0].cb() + n - 6\n"})
		rows = append(rows, row{"record-borrow-read-" + capture, births,
			closureCollectionTransportHolderV16 + `func run(values: borrow []Holder) -> Int:
    return values[0].cb()
` + closureCollectionTransportStepV16("Holder", "Holder(cb: callback)", capture) +
				"    return run(values) - 3\n"})
	}
	return rows
}

func TestClosureCollectionTransportBorrowNativeV16(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native closure collection evidence requires linux-x64")
	}
	for _, row := range closureCollectionTransportRowsV16() {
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
			// A String capture doubles the traced births; at 20000 iterations
			// its traced run passed the testkit's 30 s trace timer under gate
			// load (exit -9), so it stops at 4000 like the other String rows.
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

// Boundary forms the enum collection proof cannot close keep one typed
// refusal each on the explicit v2 lane: a borrowed slot the callee observes
// stays out until the checker admits the synthesized restore put, and a put
// into a consume parameter is an assignment to an immutable parameter.
func TestClosureCollectionTransportKeptRefusalsNativeV16(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("explicit memory runtime v2 builds require linux-x64")
	}
	holder := closureCollectionTransportHolderV16
	record := closureCollectionTransportStepV16("Holder", "Holder(cb: callback)", "int")
	function := closureCollectionTransportStepV16("fn() -> Int", "callback", "string")
	for _, row := range []struct{ name, source, want string }{
		{"function-consume-take", `func run(values: consume []fn() -> Int) -> Int:
    let call: fn() -> Int = values[0]
    let result: Int = call()
    values[0] = call
    return result
` + function + "    return run(values) - 3\n", "cannot assign to val 'values'"},
		{"record-inout", holder + `func run(values: inout []Holder) -> Int:
    return values.len
` + record + "    return run(values) - 1\n",
			"closure aggregate consume or inout parameters need a guarded whole-root entry proof"},
		{"global", holder + `var handlers: []Holder = core.collection_new<Holder>(1)
func step(i: Int) -> Int uses alloc, mem:
    let k: Int = 3
    let callback: fn() -> Int = fn() -> Int:
        return k
    handlers[0] = Holder(cb: callback)
    return handlers[0].cb() - 3
`, "global closure aggregate storage requires a process-root environment release proof"},
	} {
		t.Run(row.name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "main.tetra")
			source := row.source + strings.ReplaceAll(closureCollectionTransportMainV16,
				"ITERATIONS", "10")
			if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := compiler.BuildFileWithStatsOpt(input, filepath.Join(dir, "program"),
				"linux-x64", compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true})
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("kept form was not refused with %q: %v", row.want, err)
			}
		})
	}
}
