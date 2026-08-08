package surfaceperf

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSurfacePerfValidateReportAcceptsScopedPerformanceEvidence(t *testing.T) {
	if err := ValidateReport(mustReportJSON(t, validPerfReport())); err != nil {
		t.Fatalf("ValidateReport returned error: %v", err)
	}
}

func TestSurfacePerfValidateReportRejectsMissingBaselineEnvironment(t *testing.T) {
	report := validPerfReport()
	report.Baselines = nil
	report.Environment.Hardware = ""

	err := ValidateReport(mustReportJSON(t, report))
	if err == nil {
		t.Fatal("expected missing baseline/environment to be rejected")
	}
	if !errorContainsAll(err, "baseline", "environment") {
		t.Fatalf("error = %q, want baseline and environment rejection", err.Error())
	}
}

func TestSurfacePerfValidateReportRejectsImpossibleNumbers(t *testing.T) {
	report := validPerfReport()
	report.Budgets[0].Observed = 0
	report.Budgets[1].Observed = -1

	err := ValidateReport(mustReportJSON(t, report))
	if err == nil {
		t.Fatal("expected impossible performance numbers to be rejected")
	}
	if !strings.Contains(err.Error(), "positive") {
		t.Fatalf("error = %q, want positive value rejection", err.Error())
	}
}

func TestSurfacePerfValidateReportRejectsUnboundedCaches(t *testing.T) {
	report := validPerfReport()
	report.Caches.Bounded = false
	report.Caches.LayoutCacheBytes.Bounded = false

	err := ValidateReport(mustReportJSON(t, report))
	if err == nil {
		t.Fatal("expected unbounded cache evidence to be rejected")
	}
	if !errorContainsAll(err, "bounded", "cache") {
		t.Fatalf("error = %q, want bounded cache rejection", err.Error())
	}
}

func TestSurfacePerfValidateReportRejectsUnsupportedElectronSpeedClaim(t *testing.T) {
	report := validPerfReport()
	report.ElectronComparison.FasterThanElectronClaim = true
	report.ElectronComparison.StatisticallySupported = false
	report.ElectronComparison.SampleCount = 2

	err := ValidateReport(mustReportJSON(t, report))
	if err == nil {
		t.Fatal("expected unsupported Electron speed claim to be rejected")
	}
	if !errorContainsAll(err, "Electron", "statistically supported") {
		t.Fatalf("error = %q, want Electron statistical support rejection", err.Error())
	}
}

func errorContainsAll(err error, terms ...string) bool {
	for _, term := range terms {
		if !strings.Contains(err.Error(), term) {
			return false
		}
	}
	return true
}

func validPerfReport() Report {
	return Report{
		Schema:             SchemaV1,
		Status:             "pass",
		Level:              LevelSurfacePerfV1,
		Scope:              "surface-v1-scoped-linux-web-performance-memory",
		ReleaseScope:       "PROD_STABLE_SCOPED_LINUX_WEB_APP_UI",
		GitHead:            "0123456789abcdef0123456789abcdef01234567",
		SameCommit:         true,
		Environment:        perfEnvironment(),
		Targets:            perfTargets(),
		Baselines:          perfBaselines(),
		Budgets:            perfBudgets(),
		Caches:             perfCaches(),
		ElectronComparison: perfElectronComparison(),
		NegativeGuards:     perfNegativeGuards(),
		NonClaims:          perfNonClaims(),
		Cases:              perfCases(),
	}
}

func perfEnvironment() Environment {
	return Environment{
		Hardware:        "ci-standard-8cpu-16gb",
		OS:              "linux",
		Arch:            "amd64",
		Runtime:         "go test -buildvcs=false",
		PowerProfile:    "performance governor captured",
		ColdWarmState:   "cold-and-warm",
		MeasurementTool: "surface-perf-smoke deterministic harness",
	}
}

func perfTargets() []TargetEvidence {
	return []TargetEvidence{
		perfTarget("linux-x64", "production", true, true, "linux-x64 real-window Surface perf smoke"),
		perfTarget(
			"wasm32-web",
			"production",
			true,
			true,
			"wasm32-web browser-canvas Surface perf smoke",
		),
		perfTarget(
			"windows-x64",
			"nonclaim",
			false,
			false,
			"blocked until Windows target-host perf evidence exists",
		),
		perfTarget(
			"macos-x64",
			"nonclaim",
			false,
			false,
			"blocked until macOS target-host perf evidence exists",
		),
	}
}

func perfTarget(
	target string,
	tier string,
	production bool,
	smoke bool,
	evidence string,
) TargetEvidence {
	return TargetEvidence{
		Target:          target,
		Tier:            tier,
		ProductionClaim: production,
		SmokeRan:        smoke,
		Pass:            true,
		Evidence:        evidence,
	}
}

func perfBaselines() []Baseline {
	return []Baseline{
		perfBaseline("surface-v1-linux-cold", "linux-x64", "baselines/surface-v1-linux-cold.json"),
		perfBaseline("surface-v1-web-warm", "wasm32-web", "baselines/surface-v1-web-warm.json"),
	}
}

func perfBaseline(name string, target string, artifact string) Baseline {
	return Baseline{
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

func perfBudgets() []BudgetMeasurement {
	return []BudgetMeasurement{
		perfBudget("startup_time", "ms", 250, 120, ""),
		perfBudget("first_frame_time", "ms", 120, 64, ""),
		perfBudget("steady_frame_time_p95", "ms", 16.7, 11.2, ""),
		perfBudget("peak_rss", "mb", 160, 78, ""),
		perfBudget("frame_allocations", "allocs/frame", 12, 4, ""),
		perfBudget("layout_cache_bytes", "bytes", 1048576, 262144, ""),
		perfBudget("glyph_cache_bytes", "bytes", 1048576, 196608, ""),
		perfBudget("asset_cache_bytes", "bytes", 4194304, 1048576, ""),
		perfBudget("binary_size", "bytes", 52428800, 9437184, ""),
		perfBudget("cpu_idle_power_proxy", "percent", 85, 92, "greater_or_equal"),
		perfBudget("input_latency_p95", "ms", 50, 18, ""),
		perfBudget("animation_frame_jitter_p95", "ms", 4, 1.4, ""),
	}
}

func perfBudget(
	name string,
	unit string,
	budget float64,
	observed float64,
	comparator string,
) BudgetMeasurement {
	return BudgetMeasurement{
		Name:       name,
		Unit:       unit,
		Budget:     budget,
		Observed:   observed,
		Comparator: comparator,
		Pass:       true,
	}
}

func perfCaches() CacheEvidence {
	return CacheEvidence{
		Bounded:          true,
		LayoutCacheBytes: perfCache("layout", 1048576, 262144),
		GlyphCacheBytes:  perfCache("glyph", 1048576, 196608),
		AssetCacheBytes:  perfCache("asset", 4194304, 1048576),
	}
}

func perfCache(name string, limit float64, observed float64) CacheBudget {
	return CacheBudget{
		Name:           name,
		Limit:          limit,
		Observed:       observed,
		Bounded:        true,
		EvictionPolicy: "bounded-lru",
	}
}

func perfElectronComparison() ElectronComparison {
	return ElectronComparison{
		Enabled:                 true,
		SameAppShape:            true,
		SameOSTarget:            true,
		SameColdWarmState:       true,
		HardwareEnvironment:     true,
		StatisticallySupported:  false,
		SampleCount:             0,
		FasterThanElectronClaim: false,
		FastestUIFrameworkClaim: false,
		ZeroMemoryOverheadClaim: false,
		ComparisonArtifact:      "comparisons/electron-fairness-nonclaim.json",
		Decision:                "no faster-than-Electron claim; fair comparison harness shape recorded",
	}
}

func perfNegativeGuards() NegativeGuards {
	return NegativeGuards{
		MissingBaselineRejected:          true,
		MissingEnvironmentRejected:       true,
		ImpossibleNumbersRejected:        true,
		UnboundedCacheRejected:           true,
		UnsupportedElectronSpeedRejected: true,
		FastestUIFrameworkClaimRejected:  true,
		ZeroMemoryOverheadClaimRejected:  true,
	}
}

func perfNonClaims() []string {
	return []string{
		"No fastest UI framework claim.",
		"No faster-than-Electron claim without fair statistically supported comparison.",
		"No zero memory overhead claim.",
		"No cross-platform desktop performance parity claim.",
	}
}

func perfCases() []CaseReport {
	return []CaseReport{
		perfCase("surface startup and first-frame budgets pass", "positive"),
		perfCase("surface steady frame and jitter budgets pass", "positive"),
		perfCase("missing baseline environment rejected", "negative"),
		perfCase("impossible performance numbers rejected", "negative"),
		perfCase("unbounded cache rejected", "negative"),
		perfCase("unsupported Electron speed claim rejected", "negative"),
	}
}

func perfCase(name string, kind string) CaseReport {
	return CaseReport{Name: name, Kind: kind, Ran: true, Pass: true}
}

func mustReportJSON(t *testing.T, report Report) []byte {
	t.Helper()
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
