package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/validators/surfaceperf"
)

func TestValidateSurfacePerfReportCommandAcceptsValidReport(t *testing.T) {
	dir := t.TempDir()
	report := commandPerfReport()
	reportPath := filepath.Join(dir, "surface-perf-report.json")
	writePerfJSON(t, reportPath, report)

	var stdout, stderr bytes.Buffer
	code := runValidateSurfacePerfReport([]string{"--report", reportPath}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "surface performance report OK") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestValidateSurfacePerfReportCommandRejectsFastestClaim(t *testing.T) {
	dir := t.TempDir()
	report := commandPerfReport()
	report.ElectronComparison.FastestUIFrameworkClaim = true
	reportPath := filepath.Join(dir, "surface-perf-report.json")
	writePerfJSON(t, reportPath, report)

	var stdout, stderr bytes.Buffer
	code := runValidateSurfacePerfReport([]string{"--report", reportPath}, &stdout, &stderr)
	if code == 0 {
		t.Fatalf("expected nonzero exit, stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "fastest UI framework") {
		t.Fatalf("stderr = %q, want fastest UI framework rejection", stderr.String())
	}
}

func commandPerfReport() surfaceperf.Report {
	report := surfaceperf.Report{
		Schema:       surfaceperf.SchemaV1,
		Status:       "pass",
		Level:        surfaceperf.LevelSurfacePerfV1,
		Scope:        "surface-v1-scoped-linux-web-performance-memory",
		ReleaseScope: "PROD_STABLE_SCOPED_LINUX_WEB_APP_UI",
		GitHead:      "0123456789abcdef0123456789abcdef01234567",
		SameCommit:   true,
		Environment: surfaceperf.Environment{
			Hardware:        "ci-standard-8cpu-16gb",
			OS:              "linux",
			Arch:            "amd64",
			Runtime:         "go test -buildvcs=false",
			PowerProfile:    "performance governor captured",
			ColdWarmState:   "cold-and-warm",
			MeasurementTool: "surface-perf-smoke deterministic harness",
		},
		Targets:   commandPerfTargets(),
		Baselines: commandPerfBaselines(),
		Budgets:   commandPerfBudgets(),
		Caches:    commandPerfCaches(),
		ElectronComparison: surfaceperf.ElectronComparison{
			Enabled:                 true,
			SameAppShape:            true,
			SameOSTarget:            true,
			SameColdWarmState:       true,
			HardwareEnvironment:     true,
			StatisticallySupported:  false,
			FasterThanElectronClaim: false,
			FastestUIFrameworkClaim: false,
			ZeroMemoryOverheadClaim: false,
			ComparisonArtifact:      "comparisons/electron-fairness-nonclaim.json",
			Decision:                "no faster-than-Electron claim; fair comparison harness shape recorded",
		},
		NegativeGuards: surfaceperf.NegativeGuards{
			MissingBaselineRejected:          true,
			MissingEnvironmentRejected:       true,
			ImpossibleNumbersRejected:        true,
			UnboundedCacheRejected:           true,
			UnsupportedElectronSpeedRejected: true,
			FastestUIFrameworkClaimRejected:  true,
			ZeroMemoryOverheadClaimRejected:  true,
		},
		NonClaims: []string{
			"No fastest UI framework claim.",
			"No faster-than-Electron claim without fair statistically supported comparison.",
			"No zero memory overhead claim.",
			"No cross-platform desktop performance parity claim.",
		},
		Cases: []surfaceperf.CaseReport{
			{Name: "surface startup and first-frame budgets pass", Kind: "positive", Ran: true, Pass: true},
			{Name: "surface steady frame and jitter budgets pass", Kind: "positive", Ran: true, Pass: true},
			{Name: "missing baseline environment rejected", Kind: "negative", Ran: true, Pass: true},
			{Name: "impossible performance numbers rejected", Kind: "negative", Ran: true, Pass: true},
			{Name: "unbounded cache rejected", Kind: "negative", Ran: true, Pass: true},
			{Name: "unsupported Electron speed claim rejected", Kind: "negative", Ran: true, Pass: true},
		},
	}
	return report
}

func commandPerfTargets() []surfaceperf.TargetEvidence {
	return []surfaceperf.TargetEvidence{
		commandPerfTarget("linux-x64", "linux perf smoke"),
		commandPerfTarget("wasm32-web", "web perf smoke"),
	}
}

func commandPerfTarget(target string, evidence string) surfaceperf.TargetEvidence {
	return surfaceperf.TargetEvidence{
		Target:          target,
		Tier:            "production",
		ProductionClaim: true,
		SmokeRan:        true,
		Pass:            true,
		Evidence:        evidence,
	}
}

func commandPerfBaselines() []surfaceperf.Baseline {
	return []surfaceperf.Baseline{
		commandPerfBaseline(
			"surface-v1-linux-cold",
			"linux-x64",
			"baselines/surface-v1-linux-cold.json",
		),
		commandPerfBaseline(
			"surface-v1-web-warm",
			"wasm32-web",
			"baselines/surface-v1-web-warm.json",
		),
	}
}

func commandPerfBaseline(name string, target string, artifact string) surfaceperf.Baseline {
	return surfaceperf.Baseline{
		Name:                name,
		Target:              target,
		Commit:              "0123456789abcdef0123456789abcdef01234567",
		SameAppShape:        true,
		SameOSTarget:        true,
		SameColdWarmState:   true,
		EnvironmentCaptured: true,
		Artifact:            artifact,
	}
}

func commandPerfBudgets() []surfaceperf.BudgetMeasurement {
	return []surfaceperf.BudgetMeasurement{
		commandPerfBudget("startup_time", "ms", 250, 120, ""),
		commandPerfBudget("first_frame_time", "ms", 120, 64, ""),
		commandPerfBudget("steady_frame_time_p95", "ms", 16.7, 11.2, ""),
		commandPerfBudget("peak_rss", "mb", 160, 78, ""),
		commandPerfBudget("frame_allocations", "allocs/frame", 12, 4, ""),
		commandPerfBudget("layout_cache_bytes", "bytes", 1048576, 262144, ""),
		commandPerfBudget("glyph_cache_bytes", "bytes", 1048576, 196608, ""),
		commandPerfBudget("asset_cache_bytes", "bytes", 4194304, 1048576, ""),
		commandPerfBudget("binary_size", "bytes", 52428800, 9437184, ""),
		commandPerfBudget("cpu_idle_power_proxy", "percent", 85, 92, "greater_or_equal"),
		commandPerfBudget("input_latency_p95", "ms", 50, 18, ""),
		commandPerfBudget("animation_frame_jitter_p95", "ms", 4, 1.4, ""),
	}
}

func commandPerfBudget(
	name string,
	unit string,
	budget float64,
	observed float64,
	comparator string,
) surfaceperf.BudgetMeasurement {
	return surfaceperf.BudgetMeasurement{
		Name:       name,
		Unit:       unit,
		Budget:     budget,
		Observed:   observed,
		Comparator: comparator,
		Pass:       true,
	}
}

func commandPerfCaches() surfaceperf.CacheEvidence {
	return surfaceperf.CacheEvidence{
		Bounded:          true,
		LayoutCacheBytes: commandPerfCache("layout", 1048576, 262144),
		GlyphCacheBytes:  commandPerfCache("glyph", 1048576, 196608),
		AssetCacheBytes:  commandPerfCache("asset", 4194304, 1048576),
	}
}

func commandPerfCache(name string, limit float64, observed float64) surfaceperf.CacheBudget {
	return surfaceperf.CacheBudget{
		Name:           name,
		Limit:          limit,
		Observed:       observed,
		Bounded:        true,
		EvictionPolicy: "bounded-lru",
	}
}

func writePerfJSON(t *testing.T, path string, value any) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}
