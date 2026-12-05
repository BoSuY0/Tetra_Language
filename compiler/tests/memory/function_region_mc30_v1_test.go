package memory_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

// MC-30 asks for a function-temporary region that holds several non-escaping
// allocations of different sizes. work makes three fixed buffers and three
// dynamic copies; keep returns one copy, which escapes. These rows pin what
// holds today: exact birth/release balance and flat fresh-process RSS on the
// default lane, and the forced-legacy plan, which lowers only the first
// dynamic copy of work into the function region. The storage of every other
// allocation is logged, not pinned: v2 plans no function region yet.
const functionRegionMC30SourceV1 = `func work(seed: Int, n: Int) -> Int
uses alloc, mem:
    var xs: []u8 = make_u8(64)
    xs[0] = 1
    var ws: []i32 = make_i32(64)
    ws[1] = 2
    var hs: []u16 = make_u16(64)
    hs[2] = 3
    let a: []u8 = xs.window(0, n).copy()
    let b: []i32 = ws.window(0, n + 3).copy()
    let c: []u16 = hs.window(0, n + 9).copy()
    return a[0] + b[1] + c[2] + a.len + b.len + c.len + seed

func keep(n: Int) -> []u8
uses alloc, mem:
    var xs: []u8 = make_u8(32)
    xs[0] = 9
    return xs.window(0, n).copy()

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    while i < %d:
        if work(i, 5) != 33 + i:
            return 1
        let kept: []u8 = keep(4)
        if kept[0] + kept.len != 13:
            return 2
        i = i + 1
    return 0
`

// Births per iteration on the default lane: six in work, two in keep.
const functionRegionMC30BirthsPerCallV1 = 8

type functionRegionMC30ReportV1 struct {
	Functions []struct {
		Name        string `json:"name"`
		Allocations []struct {
			ID      string `json:"id"`
			Builtin string `json:"builtin"`
			Escape  string `json:"escape"`
			Planned string `json:"planned_storage"`
			Actual  string `json:"actual_lowering_storage"`
			Path    string `json:"runtime_path"`
		} `json:"allocations"`
	} `json:"functions"`
}

type functionRegionMC30RowV1 struct{ escape, planned, actual, path string }

func functionRegionMC30BuildV1(t *testing.T, input, output string,
	options compiler.BuildOptions,
) *compiler.BuildStats {
	t.Helper()
	options.Jobs = 1
	stats, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", options)
	if err != nil {
		t.Fatalf("build %s: %v", filepath.Base(output), err)
	}
	return stats
}

// The report build is separate from the measured binary.
func functionRegionMC30PlanV1(t *testing.T, input string,
	options compiler.BuildOptions,
) map[string]functionRegionMC30RowV1 {
	t.Helper()
	output := filepath.Join(t.TempDir(), "report")
	options.EmitAllocReport = true
	functionRegionMC30BuildV1(t, input, output, options)
	data, err := os.ReadFile(output + ".alloc.json")
	if err != nil {
		t.Fatal(err)
	}
	var report functionRegionMC30ReportV1
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	rows := map[string]functionRegionMC30RowV1{}
	for _, function := range report.Functions {
		for _, allocation := range function.Allocations {
			key := function.Name + "." + allocation.ID
			rows[key] = functionRegionMC30RowV1{allocation.Escape, allocation.Planned,
				allocation.Actual, allocation.Path}
			t.Logf("%s %s escape=%s planned=%s actual=%s path=%s", key,
				allocation.Builtin, allocation.Escape, allocation.Planned,
				allocation.Actual, allocation.Path)
		}
	}
	return rows
}

func functionRegionMC30RequireNotRegionV1(t *testing.T, lane string,
	rows map[string]functionRegionMC30RowV1,
) {
	t.Helper()
	kept, ok := rows["keep.$return"]
	if !ok || kept.escape != "EscapesReturn" {
		t.Fatalf("%s: no escaping keep allocation in %#v", lane, rows)
	}
	if kept.planned == "FunctionTempRegion" || kept.actual == "FunctionTempRegion" {
		t.Fatalf("%s: escaping keep allocation in region storage: %#v", lane, kept)
	}
}

func TestFunctionRegionMC30V1WorkLoopReleasesAndStaysFlat(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	peaks := map[int]int64{}
	for _, iterations := range []int{1000, 2000} {
		dir := t.TempDir()
		input := filepath.Join(dir, "main.tetra")
		source := fmt.Sprintf(functionRegionMC30SourceV1, iterations)
		if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
		defaultPath, legacyPath := filepath.Join(dir, "default"), filepath.Join(dir, "legacy")
		stats := functionRegionMC30BuildV1(t, input, defaultPath, compiler.BuildOptions{})
		if stats.MemoryRuntimeSelection == nil ||
			stats.MemoryRuntimeSelection.SelectedRoute != "v2" ||
			stats.MemoryRuntimeSelection.RequestedPolicy != "auto" {
			t.Fatalf("default selection = %#v", stats.MemoryRuntimeSelection)
		}
		legacy := compiler.BuildOptions{MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy}
		functionRegionMC30BuildV1(t, input, legacyPath, legacy)
		testkit.RequireGlobalOwnedNativeReleaseV7(t, defaultPath, 0,
			uint64(functionRegionMC30BirthsPerCallV1*iterations))
		got, want := rssLegacyLoopRunV13(t, defaultPath), rssLegacyLoopRunV13(t, legacyPath)
		if got.exit != 0 || want.exit != 0 || len(got.stdout)+len(got.stderr) != 0 ||
			len(want.stdout)+len(want.stderr) != 0 {
			t.Fatalf("%d iterations: default=%+v legacy=%+v", iterations, got, want)
		}
		peaks[iterations] = islandNativeFreshRSSV10(t, defaultPath)
		if iterations != 1000 {
			continue
		}
		defaultRows := functionRegionMC30PlanV1(t, input, compiler.BuildOptions{})
		functionRegionMC30RequireNotRegionV1(t, "default", defaultRows)
		legacyRows := functionRegionMC30PlanV1(t, input, legacy)
		functionRegionMC30RequireNotRegionV1(t, "legacy", legacyRows)
		first := legacyRows["work.a"]
		if first.escape != "NoEscape" || first.planned != "FunctionTempRegion" ||
			first.actual != "FunctionTempRegion" {
			t.Fatalf("legacy work.a = %#v", first)
		}
		regions := 0
		for key, row := range defaultRows {
			if row.planned == "FunctionTempRegion" || row.actual == "FunctionTempRegion" {
				regions++
				t.Logf("default region allocation %s", key)
			}
		}
		t.Logf("default lane function-region allocations: %d of %d", regions, len(defaultRows))
	}
	if peaks[2000] > peaks[1000]+512 {
		t.Fatalf("fresh RSS grew: 1000=%d KiB 2000=%d KiB", peaks[1000], peaks[2000])
	}
	t.Logf("fresh RSS: 1000=%d KiB 2000=%d KiB", peaks[1000], peaks[2000])
}
