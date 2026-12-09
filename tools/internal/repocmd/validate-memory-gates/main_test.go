package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateMemoryLeakGateRejectsMissingPprofArtifact(t *testing.T) {
	dir := t.TempDir()
	reportPath := filepath.Join(dir, "memory-leak-soak.json")
	if err := os.WriteFile(reportPath, []byte(validMemoryLeakGateReport()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fd-summary.json"), []byte(`{"open_fd_count":4}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rss-summary.json"), []byte(`{"rss_bytes":123456}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryGateReport(reportPath, dir, "leak")
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "pprof") {
		t.Fatalf("validateMemoryGateReport error = %v, want missing pprof rejection", err)
	}
}

func TestValidateMemoryLeakGateRejectsLatencyOnlyReport(t *testing.T) {
	dir := t.TempDir()
	reportPath := filepath.Join(dir, "memory-runtime-latency.json")
	if err := os.WriteFile(reportPath, []byte(validMemoryLatencyGateReport()), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryGateReport(reportPath, dir, "leak")
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "latency") {
		t.Fatalf("validateMemoryGateReport error = %v, want latency-only rejection", err)
	}
}

func TestValidateMemoryGateReportsAcceptValidLeakAndLatencyReports(t *testing.T) {
	dir := t.TempDir()
	for rel, contents := range map[string]string{
		"memory-leak-soak.json":       validMemoryLeakGateReport(),
		"pprof/goroutine-pprof.txt":   "goroutine pprof evidence\n",
		"fd-summary.json":             `{"open_fd_count":4}` + "\n",
		"rss-summary.json":            `{"rss_bytes":123456}` + "\n",
		"memory-runtime-latency.json": validMemoryLatencyGateReport(),
		"bench-summary.json":          `{"latency_canary":"pass"}` + "\n",
	} {
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	if err := validateMemoryGateReport(filepath.Join(dir, "memory-leak-soak.json"), dir, "leak"); err != nil {
		t.Fatalf("validate leak gate: %v", err)
	}
	if err := validateMemoryGateReport(filepath.Join(dir, "memory-runtime-latency.json"), dir, "bench"); err != nil {
		t.Fatalf("validate bench gate: %v", err)
	}
}

func validMemoryLeakGateReport() string {
	return `{
  "schema": "tetra.memory.leak-soak.v1",
  "target": "linux-x64",
  "status": "pass",
  "gate_type": "correctness_leak_soak",
  "blocks_release": true,
  "commands": [
    "go test ./cli/internal/actornet -run 'Leak|CloseWithoutCancel|Broker' -count=1"
  ],
  "artifacts": {
    "pprof_report": "pprof/goroutine-pprof.txt",
    "fd_summary": "fd-summary.json",
    "rss_summary": "rss-summary.json"
  },
  "non_claims": [
    "not a latency benchmark",
    "not proof of global host leak impossibility"
  ]
}`
}

func validMemoryLatencyGateReport() string {
	return `{
  "schema": "tetra.memory.runtime-latency.v1",
  "target": "linux-x64",
  "status": "pass",
  "gate_type": "latency_cost_canary",
  "blocks_release": false,
  "commands": [
    "go test ./tools/internal/repocmd/memory-production-smoke -run 'Benchmark|RequiredPassingBenchmarks' -count=1"
  ],
  "artifacts": {
    "bench_summary": "bench-summary.json"
  },
  "non_claims": [
    "latency-only report is not leak proof",
    "not an official performance claim"
  ]
}`
}
