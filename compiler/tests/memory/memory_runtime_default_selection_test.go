package memory_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	compiler "tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
	"tetra_language/internal/strictjson"
	"time"
)

func TestMemoryRuntimeDefaultSelectionV10RequestedReports(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 selection")
	}
	for _, test := range []struct {
		name   string
		policy compiler.MemoryRuntimePolicy
		want   compiler.MemoryRuntimeSelectionV8
	}{
		{"auto", compiler.MemoryRuntimeAuto,
			compiler.MemoryRuntimeSelectionV8{RequestedPolicy: "auto", SelectedRoute: "v2"}},
		{"v2", compiler.MemoryRuntimeV2,
			compiler.MemoryRuntimeSelectionV8{RequestedPolicy: "v2", SelectedRoute: "v2"}},
		{"legacy", compiler.MemoryRuntimeLegacy,
			compiler.MemoryRuntimeSelectionV8{RequestedPolicy: "legacy", SelectedRoute: "legacy"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "main.tetra")
			output := filepath.Join(dir, "program")
			profile := filepath.Join(t.TempDir(), "new-parent", "requested-profile.json")
			if err := os.WriteFile(input,
				[]byte("func main() -> Int:\n    return 17\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			stats, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", compiler.BuildOptions{
				MemoryRuntimePolicy: test.policy, Explain: true, EmitMemoryReport: true,
				EmitCompilerPhaseReport: true, CompilerPhaseReportPath: " " + profile + " ",
			})
			if err != nil {
				t.Fatal(err)
			}
			if stats == nil || !reflect.DeepEqual(stats.MemoryRuntimeSelection, &test.want) ||
				stats.CompilerPhaseProfilePath != profile {
				t.Fatalf("requested statistics = %#v, want choice %#v and profile %q",
					stats, test.want, profile)
			}
			for _, path := range []string{profile, output + ".validation-pipeline-coverage.json"} {
				var report map[string]any
				if err := strictjson.DecodeFile(path, &report, strictjson.DefaultLimits()); err != nil {
					t.Fatal(err)
				}
				if strings.Contains(stringMustReadDefaultV10(t, path), ".tetra-v2-") {
					t.Fatalf("report binds a private build path: %s", path)
				}
				if got := report["output_path"]; path == profile && got != output {
					t.Fatalf("report %s output_path = %v, want %s", path, got, output)
				}
				if path != profile {
					entries, ok := report["entries"].([]any)
					if !ok || len(entries) == 0 {
						t.Fatalf("pipeline report has no entries: %s", path)
					}
					for _, entry := range entries {
						row := entry.(map[string]any)
						if row["status"] == "validated_by_pipeline" && row["artifact_path"] != output {
							t.Fatalf("pipeline artifact binding = %#v, want %s", row, output)
						}
					}
				}
			}
			private, err := filepath.Glob(filepath.Join(dir, ".tetra-v2-*"))
			if err != nil || len(private) != 0 {
				t.Fatalf("private build remains: %v, error %v", private, err)
			}
		})
	}
}

func TestMemoryRuntimeDefaultSelectionV10RefusalPreservesCallerFiles(t *testing.T) {
	t.Parallel()
	for _, policy := range []compiler.MemoryRuntimePolicy{
		compiler.MemoryRuntimeAuto, compiler.MemoryRuntimeV2, compiler.MemoryRuntimeLegacy,
	} {
		t.Run(fmt.Sprintf("policy_%d", policy), func(t *testing.T) {
			dir := t.TempDir()
			input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
			if err := os.WriteFile(input,
				[]byte("func main() -> Int:\n    return missing\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			paths := []string{output, output + ".memory.json", output + ".memory-runtime.json"}
			for _, path := range paths {
				if err := os.WriteFile(path, []byte("caller-owned sentinel"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", compiler.BuildOptions{
				MemoryRuntimePolicy: policy, Explain: true, EmitMemoryReport: true,
			})
			if err == nil || !strings.Contains(err.Error(), "missing") {
				t.Fatalf("source refusal = %v", err)
			}
			for _, path := range paths {
				if got := stringMustReadDefaultV10(t, path); got != "caller-owned sentinel" {
					t.Fatalf("refusal changed caller file %s: %q", path, got)
				}
			}
		})
	}
}

func TestMemoryRuntimeDefaultSelectionV10SuccessfulCachePublication(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 selection")
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(input,
		[]byte("func main() -> Int:\n    return 17\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for index, name := range []string{"cold", "warm"} {
		t.Run(name, func(t *testing.T) {
			stats, err := compiler.BuildFileWithStatsOpt(input, filepath.Join(dir, name), "linux-x64",
				compiler.BuildOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if stats.MemoryRuntimeSelection == nil || stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
				t.Fatalf("selection = %#v", stats.MemoryRuntimeSelection)
			}
			if index == 0 && len(stats.CompiledModules) == 0 || index == 1 && len(stats.CacheHits) == 0 {
				t.Fatalf("%s cache statistics = %#v", name, stats)
			}
		})
	}
}

func stringMustReadDefaultV10(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestMemoryRuntimeDefaultSelectionV8(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 selection")
	}
	for _, test := range []struct {
		name    string
		options compiler.BuildOptions
		policy  string
		route   string
		refusal string
	}{
		{name: "auto", policy: "auto", route: "v2"},
		{
			name: "forced_v2", policy: "v2", route: "v2",
			options: compiler.BuildOptions{MemoryRuntimePolicy: compiler.MemoryRuntimeV2},
		},
		{
			name: "compatibility_bool", policy: "v2", route: "v2",
			options: compiler.BuildOptions{MemoryRuntimeV2: true},
		},
		{
			name: "forced_legacy", policy: "legacy", route: "legacy",
			options: compiler.BuildOptions{MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy},
		},
		{
			name: "fallback", policy: "auto", route: "previous-default",
			options: compiler.BuildOptions{OwnedAllocDropLowering: true},
			refusal: "memory runtime v2 conflicts with legacy OwnedAllocDropLowering",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
			source := "func main() -> Int:\n    return 17\n"
			if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
				t.Fatal(err)
			}
			test.options.EmitMemoryReport = true
			stats, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", test.options)
			if err != nil {
				t.Fatal(err)
			}
			want := compiler.MemoryRuntimeSelectionV8{
				RequestedPolicy: test.policy, SelectedRoute: test.route, V2Refusal: test.refusal,
			}
			if stats == nil || !reflect.DeepEqual(stats.MemoryRuntimeSelection, &want) {
				t.Fatalf("selection stats = %#v, want %#v", stats, want)
			}
			if test.name == "auto" && (len(stats.CacheHits) != 0 || len(stats.CompiledModules) == 0) {
				t.Fatalf("private probe warmed the cold selected build: %#v", stats)
			}
			var report compiler.MemoryRuntimeSelectionV8
			if err := strictjson.DecodeFile(
				output+".memory-runtime.json", &report, strictjson.DefaultLimits(),
			); err != nil || report != want {
				t.Fatalf("selection report = %#v, error %v, want %#v", report, err, want)
			}
			private, err := filepath.Glob(filepath.Join(dir, ".tetra-v2-probe-*"))
			if err != nil || len(private) != 0 {
				t.Fatalf("private probe remains: %v, error %v", private, err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			raw, runErr := exec.CommandContext(
				ctx, "prlimit", "--as=1638400000", "--", output,
			).CombinedOutput()
			exit, ok := runErr.(*exec.ExitError)
			if !ok || exit.ExitCode() != 17 || len(raw) != 0 || ctx.Err() != nil {
				t.Fatalf("native result = %v, output %q, deadline %v", runErr, raw, ctx.Err())
			}
		})
	}
}

func TestMemoryRuntimeDefaultSelectionV8RefusesImplicitLegacyHeap(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	source := `func bytes_for(count: Int) -> []u8 uses alloc, mem:
    return core.make_u8(count)

func main() -> Int uses alloc, mem:
    let bytes: []u8 = bytes_for(16)
    return bytes[0]
`
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	options := compiler.BuildOptions{OwnedAllocDropLowering: true}
	_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", options)
	if err == nil || !strings.Contains(err.Error(), "select --allocator=arena") {
		t.Fatalf("implicit legacy heap refusal: %v", err)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("allocator refusal published output: %v", err)
	}
}

func TestMemoryRuntimeDefaultSelectionV8ForcedRefusal(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	if err := os.WriteFile(input, []byte("func main() -> Int:\n    return 17\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", compiler.BuildOptions{
		MemoryRuntimePolicy: compiler.MemoryRuntimeV2, OwnedAllocDropLowering: true,
	})
	want := "memory runtime v2 conflicts with legacy OwnedAllocDropLowering"
	if err == nil || err.Error() != want {
		t.Fatalf("forced V2 refusal = %v, want %q", err, want)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("refused build published output: %v", err)
	}
}

func TestMemoryRuntimeDefaultSelectionV8PreservesFallbackDiagnostic(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	source := "func main() -> Int:\n    return missing\n"
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	var refusal string
	for _, policy := range []compiler.MemoryRuntimePolicy{
		compiler.MemoryRuntimeLegacy, compiler.MemoryRuntimeAuto,
	} {
		_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", compiler.BuildOptions{
			MemoryRuntimePolicy: policy,
		})
		if err == nil || !strings.Contains(err.Error(), "missing") {
			t.Fatalf("source must refuse: %v", err)
		}
		if refusal != "" && err.Error() != refusal {
			t.Fatalf("fallback diagnostic = %q, want %q", err, refusal)
		}
		refusal = err.Error()
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("refused build published output: %v", err)
	}
}

func TestMemoryRuntimeDefaultSelectionV8BorrowedIsland(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 selection")
	}
	var firstPeak int64
	for _, iterations := range []int{0, 1000, 2000} {
		t.Run(stringRunCountDefaultV8(iterations), func(t *testing.T) {
			dir := t.TempDir()
			input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
			source := borrowedIslandMakeNativeSourceV2("u8", false, iterations)
			if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
				t.Fatal(err)
			}
			stats, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", compiler.BuildOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if stats.MemoryRuntimeSelection.SelectedRoute != "v2" ||
				stats.MemoryRuntimeSelection.RequestedPolicy != "auto" {
				t.Fatalf("borrowed Island selection = %#v", stats.MemoryRuntimeSelection)
			}
			wantExit := 0
			if iterations == 0 {
				wantExit = 13
			}
			testkit.RequireIslandNativeReleaseV2(t, output, wantExit, "")
			if iterations > 0 {
				peak := borrowedIslandMakeFreshRSSV2(t, output)
				t.Logf("Auto borrowed Island iterations=%d fresh peak RSS=%d KiB", iterations, peak)
				if iterations == 1000 {
					firstPeak = peak
				} else if peak > firstPeak+512 {
					t.Fatalf("Auto RSS grew: 1000=%d, 2000=%d KiB", firstPeak, peak)
				}
			}
		})
	}
}

func stringRunCountDefaultV8(count int) string {
	switch count {
	case 0:
		return "bounded"
	case 1000:
		return "1000"
	default:
		return "2000"
	}
}

func TestMemoryRuntimeDefaultSelectionV8HeapOwners(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 selection")
	}
	for _, global := range []bool{false, true} {
		var firstPeak int64
		for _, iterations := range []int{1000, 2000} {
			t.Run(fmt.Sprintf("global_%t/%d", global, iterations), func(t *testing.T) {
				source := fmt.Sprintf(`func step() -> Int uses alloc, mem:
    var bytes: []u8 = core.make_u8(16)
    bytes[0] = 13
    let result: Int = bytes[0]
    drop(bytes)
    return result
func main() -> Int uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < %d:
        total = total + step()
        index = index + 1
    return total - %d
`, iterations, 13*iterations)
				wantBirths := uint64(iterations)
				if global {
					source = globalRootsLoopSourceV7(false, iterations)
					wantBirths++
				}
				dir := t.TempDir()
				input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
				if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
					t.Fatal(err)
				}
				stats, err := compiler.BuildFileWithStatsOpt(
					input, output, "linux-x64", compiler.BuildOptions{},
				)
				if err != nil {
					t.Fatal(err)
				}
				if stats.MemoryRuntimeSelection.SelectedRoute != "v2" ||
					stats.MemoryRuntimeSelection.RequestedPolicy != "auto" {
					t.Fatalf("heap selection = %#v", stats.MemoryRuntimeSelection)
				}
				peak := testkit.RequireGlobalOwnedNativePeakRSSV8(t, output, wantBirths)
				t.Logf("Auto heap global=%t iterations=%d fresh peak RSS=%d KiB",
					global, iterations, peak)
				if iterations == 1000 {
					firstPeak = peak
				} else if peak > firstPeak+512 {
					t.Fatalf("Auto heap RSS grew: 1000=%d, 2000=%d KiB", firstPeak, peak)
				}
			})
		}
	}
}

func TestMemoryRuntimeDefaultSelectionV8InterfaceOnly(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	source := "func helper() -> Int:\n    return 17\n"
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	const previous = "existing output must remain unchanged"
	if err := os.WriteFile(output, []byte(previous), 0o600); err != nil {
		t.Fatal(err)
	}
	stats, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", compiler.BuildOptions{
		InterfaceOnly: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := compiler.MemoryRuntimeSelectionV8{
		RequestedPolicy: "auto", SelectedRoute: "unchanged-target",
	}
	if stats == nil || !reflect.DeepEqual(stats.MemoryRuntimeSelection, &want) {
		t.Fatalf("interface selection stats = %#v, want %#v", stats, want)
	}
	data, err := os.ReadFile(output)
	if err != nil || string(data) != previous {
		t.Fatalf("interface-only changed output: %q, error %v", data, err)
	}
	private, err := filepath.Glob(filepath.Join(dir, ".tetra-v2-probe-*"))
	if err != nil || len(private) != 0 {
		t.Fatalf("interface-only created a probe: %v, error %v", private, err)
	}
}
