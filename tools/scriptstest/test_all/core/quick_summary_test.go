package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	harness "tetra_language/tools/scriptstest/test_all/internal/testallharness"
)

func TestTestAllQuickJSONIncludesStepExitCodes(t *testing.T) {
	root := harness.FakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := harness.Run(t, root, nil, "--quick", "--json-only", "--report-dir", reportDir)
	if err != nil {
		t.Fatalf("test_all quick failed: %v\n%s", err, out)
	}
	summary := harness.DecodeSummary(t, out)
	if summary.Status != "pass" || len(summary.Steps) == 0 {
		t.Fatalf("summary = %#v", summary)
	}
	if summary.StepCount != len(summary.Steps) || summary.FailedCount != 0 {
		t.Fatalf(
			"summary counts = steps:%d failed:%d len:%d",
			summary.StepCount,
			summary.FailedCount,
			len(summary.Steps),
		)
	}
	if summary.ReleaseVersion != "v0.4.0" {
		t.Fatalf("release_version = %q", summary.ReleaseVersion)
	}
	if summary.ReleaseArtifact != "tetra.release.v0_4_0.test-all-summary.v1" {
		t.Fatalf("release_artifact = %q", summary.ReleaseArtifact)
	}
	for _, step := range summary.Steps {
		if step.Status != "pass" || step.ExitCode == nil || *step.ExitCode != 0 {
			t.Fatalf("step missing pass exit code: %#v", step)
		}
		if step.Command == "" {
			t.Fatalf("step missing command: %#v", step)
		}
	}
}

func TestTestAllQuickWritesTOONSummaryMirror(t *testing.T) {
	root := harness.FakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := harness.Run(
		t,
		root,
		nil,
		"--quick",
		"--json-only",
		"--report-dir",
		reportDir,
		"--report-format",
		"both",
	)
	if err != nil {
		t.Fatalf("test_all quick failed: %v\n%s", err, out)
	}
	summary := harness.DecodeSummary(t, out)
	if summary.Status != "pass" || summary.StepCount == 0 {
		t.Fatalf("summary = %#v", summary)
	}
	if _, err := os.Stat(filepath.Join(reportDir, "summary.json")); err != nil {
		t.Fatalf("expected summary.json: %v", err)
	}
	if _, err := os.Stat(filepath.Join(reportDir, "summary.toon")); err != nil {
		t.Fatalf("expected summary.toon mirror: %v", err)
	}
}

func TestTestAllReleaseArtifactFollowsReleaseVersion(t *testing.T) {
	root := harness.FakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := harness.Run(t, root, []string{
		"TETRA_TEST_ALL_RELEASE_VERSION=v0.3.0",
		"TETRA_FAKE_TETRA_VERSION=v0.3.0",
	}, "--quick", "--json-only", "--report-dir", reportDir)
	if err != nil {
		t.Fatalf("test_all quick failed: %v\n%s", err, out)
	}
	summary := harness.DecodeSummary(t, out)
	if summary.ReleaseVersion != "v0.3.0" {
		t.Fatalf("release_version = %q", summary.ReleaseVersion)
	}
	if summary.ReleaseArtifact != "tetra.release.v0_3_0.test-all-summary.v1" {
		t.Fatalf("release_artifact = %q", summary.ReleaseArtifact)
	}
}

func TestTestAllReleaseArtifactCanBeOverridden(t *testing.T) {
	root := harness.FakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := harness.Run(t, root, []string{
		"TETRA_TEST_ALL_RELEASE_VERSION=v0.3.0",
		"TETRA_TEST_ALL_RELEASE_ARTIFACT=tetra.release.custom.test-all-summary.v1",
		"TETRA_FAKE_TETRA_VERSION=v0.3.0",
	}, "--quick", "--json-only", "--report-dir", reportDir)
	if err != nil {
		t.Fatalf("test_all quick failed: %v\n%s", err, out)
	}
	summary := harness.DecodeSummary(t, out)
	if summary.ReleaseArtifact != "tetra.release.custom.test-all-summary.v1" {
		t.Fatalf("release_artifact = %q", summary.ReleaseArtifact)
	}
}

func TestTestAllKeepGoingJSONRecordsFailingExitCode(t *testing.T) {
	root := harness.FakeRepo(t, true)
	reportDir := filepath.Join(root, "report")
	out, err := harness.Run(
		t,
		root,
		[]string{"TETRA_FAIL_FMT=1"},
		"--quick",
		"--keep-going",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err == nil {
		t.Fatalf("expected failing test_all run\n%s", out)
	}
	summary := harness.DecodeSummary(t, out)
	if summary.Status != "fail" {
		t.Fatalf("status = %q, want fail", summary.Status)
	}
	if summary.StepCount != len(summary.Steps) || summary.FailedCount != 1 {
		t.Fatalf(
			"summary counts = steps:%d failed:%d len:%d",
			summary.StepCount,
			summary.FailedCount,
			len(summary.Steps),
		)
	}
	var sawFmt bool
	var sawLaterStep bool
	for _, step := range summary.Steps {
		if step.Name == harness.FormatterStepName {
			sawFmt = true
			if step.Status != "fail" || step.ExitCode == nil || *step.ExitCode != 7 {
				t.Fatalf("formatter step = %#v", step)
			}
		}
		if step.Name == "host smoke linux-x64" && step.Status == "pass" && step.ExitCode != nil &&
			*step.ExitCode == 0 {
			sawLaterStep = true
		}
	}
	if !sawFmt || !sawLaterStep {
		t.Fatalf("summary did not record failing and later steps: %#v", summary.Steps)
	}
}

func TestTestAllFailurePathPreservesSummaryWhenSummaryValidatorFails(t *testing.T) {
	root := harness.FakeRepo(t, true)
	reportDir := filepath.Join(root, "report")
	stdout, stderr, err := harness.RunSplit(t, root, []string{
		"TETRA_FAIL_FMT=1",
		"TETRA_FAIL_SUMMARY_VALIDATOR=1",
	}, "--quick", "--json-only", "--report-dir", reportDir)
	if err == nil {
		t.Fatalf("expected failing test_all run\nstdout:\n%s\nstderr:\n%s", stdout, stderr)
	}
	if !strings.Contains(
		string(stderr),
		"warning: summary validation failed; preserving original test failure",
	) {
		t.Fatalf("stderr missing best-effort validator warning:\n%s", stderr)
	}
	summary := harness.DecodeSummary(t, stdout)
	if summary.Status != "fail" {
		t.Fatalf("status = %q, want fail", summary.Status)
	}
	if summary.StepCount != len(summary.Steps) || summary.FailedCount != 1 {
		t.Fatalf(
			"summary counts = steps:%d failed:%d len:%d",
			summary.StepCount,
			summary.FailedCount,
			len(summary.Steps),
		)
	}
	if got := len(summary.Steps); got == 0 {
		t.Fatalf("summary has no steps")
	}
	step := summary.Steps[len(summary.Steps)-1]
	if step.Name != harness.FormatterStepName || step.Status != "fail" || step.ExitCode == nil ||
		*step.ExitCode != 7 {
		t.Fatalf("last failing step = %#v", step)
	}
}
