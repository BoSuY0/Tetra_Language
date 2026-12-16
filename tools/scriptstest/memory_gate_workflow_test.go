package scriptstest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCIWorkflowIncludesMemoryLeakAndLatencyGates(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := normalizeMemoryGateShell(string(raw))
	for _, want := range []string{
		"memory-leak-soak-linux: if: github.event_name == 'workflow_dispatch'",
		"memory-runtime-latency-linux: if: github.event_name == 'workflow_dispatch'",
		"bash scripts/release/post_v0_4/memory-leak-soak-gate.sh --report-dir reports/memory-leak-soak",
		"bash scripts/release/post_v0_4/memory-runtime-latency-gate.sh --report-dir reports/memory-runtime-latency",
		("go run ./tools/cmd/repo validate-memory-gates --kind " +
			"leak --report " +
			"reports/memory-leak-soak/memory-leak-soak.json " +
			"--report-dir reports/memory-leak-soak"),
		("go run ./tools/cmd/repo validate-memory-gates --kind " +
			"bench --report " +
			"reports/memory-runtime-latency/memory-runtime-latency.json --report-dir reports/memory-runtime-latency"),
		"tetra-v1.0.0-${{ github.sha }}-memory-leak-soak-linux",
		"tetra-v1.0.0-${{ github.sha }}-memory-runtime-latency-linux",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("ci workflow missing memory gate requirement %q", want)
		}
	}
	leakIdx := strings.Index(text, "memory-leak-soak-linux:")
	latencyIdx := strings.Index(text, "memory-runtime-latency-linux:")
	if leakIdx < 0 || latencyIdx < 0 || leakIdx > latencyIdx {
		t.Fatalf("ci workflow should list correctness/leak gate before latency canary")
	}
}

func TestMemoryGateScriptsNameSchemasValidatorsAndNonClaims(t *testing.T) {
	tests := []struct {
		path string
		want []string
	}{
		{
			path: "scripts/release/post_v0_4/memory-leak-soak-gate.sh",
			want: []string{
				"tetra.memory.leak-soak.v1",
				"correctness_leak_soak",
				"pprof/goroutine-pprof.txt",
				"fd-summary.json",
				"rss-summary.json",
				"go test ./cli/internal/actornet -run 'Leak|CloseWithoutCancel|Broker' -count=1",
				"go run ./tools/cmd/repo validate-memory-gates --kind leak",
				"not proof of global host leak impossibility",
			},
		},
		{
			path: "scripts/release/post_v0_4/memory-runtime-latency-gate.sh",
			want: []string{
				"tetra.memory.runtime-latency.v1",
				"latency_cost_canary",
				"bench-summary.json",
				("go test ./tools/internal/repocmd/memory-production-smoke " +
					"-run 'Benchmark|RequiredPassingBenchmarks' -count=1"),
				"go run ./tools/cmd/repo validate-memory-gates --kind bench",
				"latency-only report is not leak proof",
				"not an official performance claim",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(repoRoot(t), filepath.FromSlash(tt.path)))
			if err != nil {
				t.Fatalf("read %s: %v", tt.path, err)
			}
			text := string(raw)
			for _, want := range tt.want {
				if !strings.Contains(text, want) {
					t.Fatalf("%s missing %q", tt.path, want)
				}
			}
		})
	}
}

func TestReleasePostV04MemoryProductionSmokeRunsSeparateLeakAndBenchGates(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), "scripts", "release", "post_v0_4", "memory-production-linux-x64-smoke.sh"))
	if err != nil {
		t.Fatalf("read memory production smoke script: %v", err)
	}
	text := normalizeMemoryGateShell(string(raw))
	for _, want := range []string{
		`memory_leak_dir="$report_dir/memory-leak-soak"`,
		`memory_latency_dir="$report_dir/memory-runtime-latency"`,
		`bash scripts/release/post_v0_4/memory-leak-soak-gate.sh --report-dir "$memory_leak_dir"`,
		`bash scripts/release/post_v0_4/memory-runtime-latency-gate.sh --report-dir "$memory_latency_dir"`,
		`go run ./tools/cmd/repo validate-memory-gates --kind leak --report "$memory_leak_dir/memory-leak-soak.json" --report-dir "$memory_leak_dir"`,
		`go run ./tools/cmd/repo validate-memory-gates --kind bench --report "$memory_latency_dir/memory-runtime-latency.json" --report-dir "$memory_latency_dir"`,
		`memory-leak-soak/memory-leak-soak.json`,
		`memory-runtime-latency/memory-runtime-latency.json`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("memory production smoke script missing P15 gate requirement %q", want)
		}
	}
	leakIdx := strings.Index(text, `bash scripts/release/post_v0_4/memory-leak-soak-gate.sh --report-dir "$memory_leak_dir"`)
	latencyIdx := strings.Index(text, `bash scripts/release/post_v0_4/memory-runtime-latency-gate.sh --report-dir "$memory_latency_dir"`)
	hashIdx := strings.Index(text, `artifact_hashes_write_command=`)
	if leakIdx < 0 || latencyIdx < 0 || hashIdx < 0 || leakIdx > hashIdx || latencyIdx > hashIdx {
		t.Fatalf("memory leak and latency gate artifacts must be validated before artifact hashes")
	}
}

func normalizeMemoryGateShell(text string) string {
	text = strings.ReplaceAll(text, "\\\n", " ")
	return strings.Join(strings.Fields(text), " ")
}
