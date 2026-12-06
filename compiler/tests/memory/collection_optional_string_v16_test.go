package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

const collectionOptionalStringLoopV16 = `func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < ITERATIONS:
        bad = bad + step(i)
        i = i + 1
    return bad
`

type collectionOptionalStringRowV16 struct {
	name, step string
	births     uint64
}

// A String copy put into a []String? slot and an absent put, then a take,
// a borrowed read, an overwrite of a present slot, or no take at all, so the
// collection drop releases the slot. Each step returns 0. Births count the
// collection itself and every String copy.
var collectionOptionalStringRowsV16 = []collectionOptionalStringRowV16{
	{"put_take", `func step(i: Int) -> Int uses alloc, mem:
    var xs: [](String?) = core.collection_new<String?>(2)
    let a: String? = "abc".copy()
    let b: String? = none
    xs[0] = a
    xs[1] = b
    let taken: String? = xs[0]
    if let t = taken:
        return t.len - 3
    return 1
`, 2000},
	{"take_absent", `func step(i: Int) -> Int uses alloc, mem:
    var xs: [](String?) = core.collection_new<String?>(2)
    let a: String? = "abc".copy()
    let b: String? = none
    xs[0] = a
    xs[1] = b
    let taken: String? = xs[1]
    if let t = taken:
        return 1
    return 0
`, 2000},
	{"read", `func step(i: Int) -> Int uses alloc, mem:
    var xs: [](String?) = core.collection_new<String?>(2)
    let a: String? = "abc".copy()
    xs[0] = a
    if let t = xs[0]:
        return t.len - 3
    return 1
`, 2000},
	{"overwrite", `func step(i: Int) -> Int uses alloc, mem:
    var xs: [](String?) = core.collection_new<String?>(2)
    let a: String? = "abc".copy()
    xs[0] = a
    let c: String? = "wxyz".copy()
    xs[0] = c
    let taken: String? = xs[0]
    if let t = taken:
        return t.len - 4
    return 1
`, 3000},
	{"drop", `func step(i: Int) -> Int uses alloc, mem:
    var xs: [](String?) = core.collection_new<String?>(2)
    let a: String? = "abcd".copy()
    let b: String? = none
    xs[0] = a
    xs[1] = b
    return 0
`, 2000},
}

func collectionOptionalStringSourceV16(step, iterations string) string {
	return guardedSumSourceV14(step+collectionOptionalStringLoopV16, iterations)
}

// Every String copy is released exactly once on explicit v2 and the default
// lane selects v2. Forced legacy has no []String? element support, so it
// keeps its type refusal and there is no legacy exit to compare.
func TestCollectionOptionalStringV16ReleasesExactly(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires linux-x64")
	}
	for _, row := range collectionOptionalStringRowsV16 {
		t.Run(row.name, func(t *testing.T) {
			source := collectionOptionalStringSourceV16(row.step, "1000")
			binary, err := buildBlockLocalSource(t, row.name, source)
			if err != nil {
				t.Fatalf("explicit v2 build: %v", err)
			}
			testkit.RequireGlobalOwnedNativeReleaseV7(t, binary, 0, row.births)
			auto, stats := buildGuardedSumPolicyV14(t, "auto", source, compiler.MemoryRuntimeAuto)
			if stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
				t.Fatalf("default selection = %#v", stats.MemoryRuntimeSelection)
			}
			if got := guardedSumExitV14(t, auto); got != 0 {
				t.Fatalf("auto exit = %d, want 0", got)
			}
		})
	}
}

// Doubling the iterations doubles the births and keeps the peak RSS flat
// under the 1,600,000 KiB address-space cap.
func TestCollectionOptionalStringV16KeepsRSSFlat(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native RSS evidence requires linux-x64")
	}
	for _, row := range collectionOptionalStringRowsV16 {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			short, err := buildBlockLocalSource(t, row.name+"-1000",
				collectionOptionalStringSourceV16(row.step, "1000"))
			if err != nil {
				t.Fatalf("explicit v2 build: %v", err)
			}
			long, err := buildBlockLocalSource(t, row.name+"-2000",
				collectionOptionalStringSourceV16(row.step, "2000"))
			if err != nil {
				t.Fatalf("explicit v2 build: %v", err)
			}
			runIsolatedNativeRSSV1(t, row.name+"-1000", short, 1600000, 16384)
			runIsolatedNativeRSSV1(t, row.name+"-2000", long, 1600000, 16384)
			shortPeak := testkit.RequireGlobalOwnedNativePeakRSSV8(t, short, row.births)
			longPeak := testkit.RequireGlobalOwnedNativePeakRSSV8(t, long, 2*row.births)
			if longPeak-shortPeak > 512 {
				t.Fatalf("peak RSS grew %d KiB from 1000 to 2000 iterations",
					longPeak-shortPeak)
			}
		})
	}
}

// A slot source read after a branch may have consumed it keeps its typed
// refusal. Forced legacy keeps its element type refusal.
func TestCollectionOptionalStringV16KeepsRefusals(t *testing.T) {
	t.Parallel()
	for _, row := range []struct{ name, step, want string }{
		{"maybe_consumed_source", `func step(i: Int) -> Int uses alloc, mem:
    var xs: [](String?) = core.collection_new<String?>(2)
    let a: String? = "abc".copy()
    if i % 2 == 0:
        xs[0] = a
    if let t = a:
        return t.len - 3
    return 0
`, "optional collection source 'a' is used after consume"},
	} {
		t.Run(row.name, func(t *testing.T) {
			source := collectionOptionalStringSourceV16(row.step, "1000")
			if _, err := buildBlockLocalSource(t, row.name, source); err == nil ||
				!strings.Contains(err.Error(), row.want) {
				t.Fatalf("explicit v2 build error = %v, want %q", err, row.want)
			}
		})
	}
	source := collectionOptionalStringSourceV16(collectionOptionalStringRowsV16[0].step, "1000")
	dir := t.TempDir()
	input := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := compiler.BuildFileWithStatsOpt(input, filepath.Join(dir, "legacy"), "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err == nil || !strings.Contains(err.Error(), "slice element type 'str?' is not supported") {
		t.Fatalf("legacy build error = %v", err)
	}
}
