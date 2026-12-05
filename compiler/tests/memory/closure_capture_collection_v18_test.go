package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

const closureCaptureCollectionPreludeV18 = `enum Failure:
    case failed
struct Named:
    name: String
    id: Int
func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(4096)
    bytes[0] = 7
    return bytes
`

const closureCaptureCollectionBirthV18 = `func step(i: Int) -> Int uses alloc, mem:
    var xs: []String = core.collection_new<String>(1)
    let a: String = "abc".copy()
    xs[0] = a
`

const closureCaptureCollectionMainV18 = `func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < ITERATIONS:
        bad = bad + step(i)
        i = i + 1
    return bad
`

// births counts provider owners per step: the collection and every element
// String; the environment record lives in the frame.
var closureCaptureCollectionRowsV18 = []struct {
	name   string
	births int
	step   string
}{
	{"string-collection", 3, `func step(i: Int) -> Int uses alloc, mem:
    var xs: []String = core.collection_new<String>(2)
    let a: String = "ab".copy()
    let b: String = "cde".copy()
    xs[0] = a
    xs[1] = b
    let f: fn() -> Int = fn() -> Int:
        return xs[0].len + xs[1].len
    return f() - 5
`},
	{"record-collection", 2, `func step(i: Int) -> Int uses alloc, mem:
    var xs: []Named = core.collection_new<Named>(1)
    let a: Named = Named(name: "abcd".copy(), id: 1)
    xs[0] = a
    let f: fn() -> Int = fn() -> Int:
        return xs[0].name.len + xs[0].id
    return f() - 5
`},
	{"default-param-calls-only", 2, `func run(f: fn() -> Int) -> Int:
    return f() + f()
` + closureCaptureCollectionBirthV18 + `    let f: fn() -> Int = fn() -> Int:
        return xs[0].len
    return run(f) - 6
`},
	{"copy-out-expression", 3, closureCaptureCollectionBirthV18 +
		`    let f: fn() -> String uses alloc, mem = fn() -> String uses alloc, mem:
        return xs[0].copy()
    let out: String = f()
    return out.len - 3
`},
	{"two-string-collections", 4, closureCaptureCollectionBirthV18 +
		`    var ys: []String = core.collection_new<String>(1)
    let b: String = "de".copy()
    ys[0] = b
    let f: fn() -> Int = fn() -> Int:
        return xs[0].len + ys[0].len
    return f() - 5
`},
	{"nested-environment-empty-slot", 2, `func step(i: Int) -> Int uses alloc, mem:
    var xs: []String = core.collection_new<String>(2)
    let a: String = "abc".copy()
    xs[0] = a
    let f: fn() -> Int = fn() -> Int:
        return xs[0].len
    let g: fn() -> Int = fn() -> Int:
        return f() + 1
    return g() - 4
`},
	{"owned-env-across-caught-call", 3, `func run(f: fn() -> Int, i: Int) -> Int throws Failure:
    if i % 2 == 0:
        throw Failure.failed
    return f()
func step(i: Int) -> Int uses alloc, mem:
    var xs: []String = core.collection_new<String>(2)
    let a: String = "ab".copy()
    let b: String = "cd".copy()
    xs[0] = a
    xs[1] = b
    let f: fn() -> Int = fn() -> Int:
        return xs[0].len
    let r: Int = catch run(f, i):
    case Failure.failed:
        2
    return r - 2
`},
	{"borrowed-capture-in-throwing-fn", 3, `func work(xs: borrow []String, i: Int) -> Int ` +
		`throws Failure uses alloc, mem:
    let f: fn() -> Int = fn() -> Int:
        return xs[0].len + xs[1].len
    if i % 2 == 0:
        throw Failure.failed
    return f() - 4
func step(i: Int) -> Int uses alloc, mem:
    var xs: []String = core.collection_new<String>(2)
    let a: String = "ab".copy()
    let b: String = "cd".copy()
    xs[0] = a
    xs[1] = b
    return catch work(xs, i):
    case Failure.failed:
        0
`},
	{"bytes-default-param", 1, `func run(f: fn() -> Int) -> Int:
    return f() + f()
func step(i: Int) -> Int uses alloc, mem:
    let data: []u8 = fill()
    let f: fn() -> Int = fn() -> Int:
        return data[0]
    return run(f) - 14
`},
}

func closureCaptureCollectionBuildV18(t *testing.T, step string, iterations int,
	explicit bool,
) string {
	t.Helper()
	dir := t.TempDir()
	input := filepath.Join(dir, "main.tetra")
	binary := filepath.Join(dir, "program")
	source := closureCaptureCollectionPreludeV18 + step + strings.ReplaceAll(
		closureCaptureCollectionMainV18, "ITERATIONS", strconv.Itoa(iterations))
	if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	stats, err := compiler.BuildFileWithStatsOpt(input, binary, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: explicit, EmitMemoryReport: true})
	if err != nil {
		t.Fatalf("build %d explicit=%v: %v", iterations, explicit, err)
	}
	if stats.MemoryRuntimeSelection == nil ||
		stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
		t.Fatalf("selected another route: %+v", stats.MemoryRuntimeSelection)
	}
	return binary
}

// A closure that captures a local collection with owned elements releases the
// collection and every element with its environment: births equal releases,
// nothing stays live, and the exact fresh-process peak does not grow from
// 1000 to 20000 iterations.
func TestClosureCaptureCollectionV18Native(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native closure collection evidence requires linux-x64")
	}
	for _, row := range closureCaptureCollectionRowsV18 {
		t.Run(row.name, func(t *testing.T) {
			auto := closureCaptureCollectionBuildV18(t, row.step, 1000, false)
			if output, err := testkit.NativeCombinedOutput(auto); err != nil ||
				len(output) != 0 {
				t.Fatalf("default result: error=%v output=%q", err, output)
			}
			small := closureCaptureCollectionBuildV18(t, row.step, 1000, true)
			testkit.RequireGlobalOwnedNativePeakRSSV8(t, small, uint64(row.births*1000))
			large := closureCaptureCollectionBuildV18(t, row.step, 20000, true)
			var peaks [2]int64
			for index, binary := range []string{small, large} {
				peak := testkit.RequireNativeExactRSSV10c(t, binary, 1_600_000, 60*time.Second)
				if len(peak.Stdout) != 0 || len(peak.Stderr) != 0 {
					t.Fatalf("native stdout=%q stderr=%q", peak.Stdout, peak.Stderr)
				}
				peaks[index] = peak.RSS
			}
			if peaks[1] > peaks[0]+512 {
				t.Fatalf("closure collection RSS grows with iterations: %v KiB", peaks)
			}
			t.Logf("births %d per step, exact peaks %v KiB", row.births, peaks)
		})
	}
}
