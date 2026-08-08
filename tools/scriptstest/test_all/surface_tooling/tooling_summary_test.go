package surface_tooling

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	harness "tetra_language/tools/scriptstest/test_all/internal/testallharness"
)

func TestTestAllFullAggregatesToolingSummary(t *testing.T) {
	root := harness.FakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := harness.Run(t, root, nil, "--full", "--json-only", "--report-dir", reportDir)
	if err != nil {
		t.Fatalf("test_all full failed: %v\n%s", err, out)
	}
	summary := harness.DecodeSummary(t, out)
	if !harness.HasStep(summary, "tooling summary aggregation") {
		t.Fatalf("full gate missing tooling summary aggregation step: %#v", summary.Steps)
	}
	raw, err := os.ReadFile(filepath.Join(reportDir, "tooling-summary.json"))
	if err != nil {
		t.Fatalf("read tooling summary: %v", err)
	}
	for _, want := range []string{
		`"schema": "tetra.tooling-summary.v1alpha1"`,
		`"targets.json"`,
		`"doctor.json"`,
		`"safety-readiness.json"`,
		`"wasm32-wasi-artifact-smoke.json"`,
		`"wasm32-web-artifact-smoke.json"`,
	} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("tooling summary missing %q:\n%s", want, raw)
		}
	}
}

func TestTestAllFullToolingSummaryFailsOnZeroByteRequiredArtifact(t *testing.T) {
	root := harness.FakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := harness.Run(
		t,
		root,
		[]string{"TETRA_FAKE_ZERO_DOCTOR_REPORT=1"},
		"--full",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err == nil {
		t.Fatalf("expected full tooling summary to fail on zero-byte required artifact\n%s", out)
	}
	summary := harness.DecodeSummary(t, out)
	if summary.Status != "fail" || summary.FailedCount != 1 {
		t.Fatalf("summary = %#v", summary)
	}
	var sawToolingFailure bool
	for _, step := range summary.Steps {
		if step.Name == "tooling summary aggregation" && step.Status == "fail" {
			sawToolingFailure = true
		}
	}
	if !sawToolingFailure {
		t.Fatalf("summary missing failing tooling summary step: %#v", summary.Steps)
	}
	logRaw, err := os.ReadFile(
		filepath.Join(reportDir, harness.StepLog(t, summary, "tooling summary aggregation")),
	)
	if err != nil {
		t.Fatalf("read tooling summary log: %v", err)
	}
	log := string(logRaw)
	if !strings.Contains(log, "required artifact is zero-byte: doctor.json") {
		t.Fatalf("tooling summary log missing zero-byte artifact detail:\n%s", log)
	}
}

func TestTestAllStabilizationToolingSummaryRequiresFocusedArtifacts(t *testing.T) {
	root := harness.FakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := harness.Run(
		t,
		root,
		[]string{"TETRA_FAKE_SKIP_WEB_UI_SMOKE_REPORT=1"},
		"--stabilization",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err == nil {
		t.Fatalf(
			"expected stabilization tooling summary to fail on missing focused artifact\n%s",
			out,
		)
	}
	summary := harness.DecodeSummary(t, out)
	if summary.Status != "fail" || summary.FailedCount != 1 {
		t.Fatalf("summary = %#v", summary)
	}
	var sawToolingFailure bool
	for _, step := range summary.Steps {
		if step.Name == "tooling summary aggregation" && step.Status == "fail" {
			sawToolingFailure = true
		}
	}
	if !sawToolingFailure {
		t.Fatalf("summary missing failing tooling summary step: %#v", summary.Steps)
	}
	logRaw, err := os.ReadFile(
		filepath.Join(reportDir, harness.StepLog(t, summary, "tooling summary aggregation")),
	)
	if err != nil {
		t.Fatalf("read tooling summary log: %v", err)
	}
	log := string(logRaw)
	if !strings.Contains(log, "required artifact missing: web-ui-smoke.json") {
		t.Fatalf("tooling summary log missing required artifact detail:\n%s", log)
	}
}

func TestTestAllStabilizationRunsFocusedGates(t *testing.T) {
	root := harness.FakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	goLog := filepath.Join(root, "go.log")
	out, err := harness.Run(
		t,
		root,
		[]string{"TETRA_FAKE_GO_LOG=" + goLog},
		"--stabilization",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err != nil {
		t.Fatalf("test_all stabilization failed: %v\n%s", err, out)
	}
	summary := harness.DecodeSummary(t, out)
	if summary.Status != "pass" {
		t.Fatalf("summary status = %q", summary.Status)
	}
	if !harness.HasStep(summary, "compiler pipeline focused gate") ||
		!harness.HasStep(summary, "api diff no-change") {
		t.Fatalf("stabilization summary missing focused gates: %#v", summary.Steps)
	}
	if !harness.HasStep(summary, "wasi runner smoke") ||
		!harness.HasStep(summary, "web runtime browser smoke") {
		t.Fatalf("stabilization summary missing smoke gates: %#v", summary.Steps)
	}
	if summary.StepCount <= 24 {
		t.Fatalf("stabilization should extend full gate step count, got %d", summary.StepCount)
	}
	raw, err := os.ReadFile(goLog)
	if err != nil {
		t.Fatalf("read fake go log: %v", err)
	}
	log := string(raw)
	for _, want := range []string{
		"test ./tools/cmd/validate-lsp-stdio/...",
		"./tools/cmd/validate-api-docs/...",
		"./tools/cmd/validate-wasi-smoke-report/...",
		"./tools/cmd/verify-docs/...",
	} {
		if !strings.Contains(log, want) {
			t.Fatalf("stabilization missing validator go invocation %q in log:\n%s", want, log)
		}
	}
}
