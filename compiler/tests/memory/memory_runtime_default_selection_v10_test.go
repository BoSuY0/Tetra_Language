package memory_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/internal/strictjson"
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
