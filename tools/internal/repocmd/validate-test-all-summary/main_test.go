package command

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tetra_language/internal/toon"
)

func TestValidateTestAllSummaryAcceptsPassingReport(t *testing.T) {
	dir, summary := fullSummaryFixture(t, "full")
	raw := writeFullSummaryFixture(t, dir, summary)
	out, err := runSummaryValidator(t, dir)
	if err != nil {
		t.Fatalf("validator failed: %v\n%s", err, out)
	}
	toonRaw, err := toon.ConvertJSONToTOON(raw, toon.DefaultEncoderOptions())
	if err != nil {
		t.Fatal(err)
	}
	if err := validateTestAllSummaryFormat(toonRaw, dir, "toon"); err != nil {
		t.Fatalf("validate full TOON summary: %v", err)
	}
}

func TestValidateTestAllSummaryAcceptsTOONReport(t *testing.T) {
	dir := makeSummaryReport(t, `{
  "mode": "quick",
  "status": "pass",
  "started_at": "2026-04-25T13:00:00Z",
  "ended_at": "2026-04-25T13:00:01Z",
  "step_count": 3,
  "failed_count": 0,
  "release_version": "v0.2.0",
  "release_artifact": "tetra.release.v0_2_0.test-all-summary.v1",
  "steps": [
    {
      "name": "compile all Go test packages",
      "status": "pass",
      "duration_seconds": 0,
      "exit_code": 0,
      "command": "go test ./compiler/... ./cli/... ./tools/... -run '^$' -count=1",
      "log": "logs/01-step.log"
    },
    {
      "name": "json diagnostic shape",
      "status": "pass",
      "duration_seconds": 1,
      "exit_code": 0,
      "command": "check_json_diagnostic",
      "log": "logs/02-step.log"
    },
    {
      "name": "host smoke linux-x64",
      "status": "pass",
      "duration_seconds": 1,
      "exit_code": 0,
      "command": "check_host_smoke",
      "log": "logs/03-step.log"
    }
  ]
}`)
	raw, err := os.ReadFile(filepath.Join(dir, "summary.json"))
	if err != nil {
		t.Fatal(err)
	}
	toonRaw, err := toon.ConvertJSONToTOON(
		raw,
		toon.DefaultEncoderOptions(),
	)
	if err != nil {
		t.Fatalf("convert summary to TOON: %v", err)
	}
	if err := validateTestAllSummaryFormat(toonRaw, dir, "toon"); err != nil {
		t.Fatalf("validate TOON summary: %v\n%s", err, toonRaw)
	}
}

func TestValidateTestAllSummaryAcceptsStabilizationReport(t *testing.T) {
	dir, summary := fullSummaryFixture(t, "stabilization")
	writeFullSummaryFixture(t, dir, summary)
	out, err := runSummaryValidator(t, dir)
	if err != nil {
		t.Fatalf("validator failed: %v\n%s", err, out)
	}
}

func TestValidateTestAllSummaryReusesOnlyMatchingLinuxHostReport(t *testing.T) {
	dir, summary := fullSummaryFixture(t, "full")
	raw := writeFullSummaryFixture(t, dir, summary)
	host, err := os.ReadFile(filepath.Join(dir, "host-smoke.json"))
	if err != nil {
		t.Fatal(err)
	}
	linux := filepath.Join(dir, "linux-smoke.json")
	if err := os.WriteFile(linux, host, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := validateTestAllSummary(raw, dir); err != nil {
		t.Fatalf("identical Linux build and run report was refused: %v", err)
	}
	object := bytes.TrimSpace(host)
	changed := append(bytes.Clone(object[:len(object)-1]), `,"other_run":true}`...)
	if err := os.WriteFile(linux, changed, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := validateTestAllSummary(raw, dir); err == nil ||
		!strings.Contains(err.Error(), "linux-smoke.json has wrong execution mode") {
		t.Fatalf("different Linux run report substituted for build report: %v", err)
	}
}

func TestValidateTestAllSummaryRejectsIncompleteFullEvidence(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*testing.T, *testAllSummary, string)
		want   string
	}{
		{"legacy Go step", func(_ *testing.T, s *testAllSummary, _ string) {
			s.Steps[0].Name = "go test all packages"
		}, `missing required step "repo test script"`},
		{"substituted repo command", func(_ *testing.T, s *testAllSummary, _ string) {
			s.Steps[0].Command = "go test ./..."
		}, "does not record the canonical test.sh invocation"},
		{"missing target", func(_ *testing.T, s *testAllSummary, _ string) {
			s.Steps = slices.DeleteFunc(s.Steps, func(step testAllStep) bool {
				return step.Name == "cross-target build smoke macos-x64"
			})
		}, `missing required step "cross-target build smoke macos-x64"`},
		{"unknown step", func(_ *testing.T, s *testAllSummary, _ string) {
			step := s.Steps[0]
			step.Name = "unregistered check"
			s.Steps = append(s.Steps, step)
		}, `unknown step "unregistered check"`},
		{"duplicate result", func(_ *testing.T, s *testAllSummary, _ string) {
			s.Steps = append(s.Steps, s.Steps[0])
		}, `duplicate step name "repo test script"`},
		{"unknown terminal", func(_ *testing.T, s *testAllSummary, _ string) {
			s.Steps[0].Status = "unknown"
		}, `invalid status "unknown"`},
		{"missing terminal exit", func(_ *testing.T, s *testAllSummary, _ string) {
			s.Steps[0].ExitCode = nil
		}, "missing exit code"},
		{"missing report", func(t *testing.T, _ *testAllSummary, dir string) {
			if err := os.Remove(filepath.Join(dir, "macos-smoke.json")); err != nil {
				t.Fatal(err)
			}
		}, "smoke evidence macos-smoke.json:"},
		{"build substituted for runtime", func(t *testing.T, _ *testAllSummary, dir string) {
			writeSmokeFixture(t, dir, "host-smoke.json", "linux-x64", false)
		}, "host-smoke.json has wrong execution mode"},
		{"runtime substituted for build", func(t *testing.T, _ *testAllSummary, dir string) {
			writeSmokeFixture(t, dir, "macos-smoke.json", "macos-x64", true)
		}, "macos-smoke.json has wrong execution mode"},
		{"wrong target", func(t *testing.T, _ *testAllSummary, dir string) {
			writeSmokeFixture(t, dir, "macos-smoke.json", "windows-x64", false)
		}, "macos-smoke.json has wrong target"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir, summary := fullSummaryFixture(t, "full")
			test.change(t, &summary, dir)
			raw := writeFullSummaryFixture(t, dir, summary)
			if err := validateTestAllSummary(raw, dir); err == nil ||
				!strings.Contains(err.Error(), test.want) {
				t.Fatalf("validation: %v; want %q", err, test.want)
			}
		})
	}
}

func TestValidateTestAllSummaryPreservesObservedFailureWithMissingEvidence(t *testing.T) {
	dir, summary := fullSummaryFixture(t, "full")
	summary.Steps = slices.DeleteFunc(summary.Steps, func(step testAllStep) bool {
		return step.Name == "cross-target build smoke windows-x64"
	})
	for i := range summary.Steps {
		if summary.Steps[i].Name == "cross-target build smoke macos-x64" {
			exit := 1
			summary.Steps[i].Status, summary.Steps[i].ExitCode = "fail", &exit
		}
	}
	summary.FailedCount = 1
	if err := os.Remove(filepath.Join(dir, "macos-smoke.json")); err != nil {
		t.Fatal(err)
	}
	raw := writeFullSummaryFixture(t, dir, summary)
	if err := validateTestAllSummary(raw, dir); err == nil ||
		!strings.Contains(err.Error(), "pass summary contains failing steps") {
		t.Fatalf("observed failure did not block pass first: %v", err)
	}
	summary.Status = "fail"
	if err := validateTestAllSummary(writeFullSummaryFixture(t, dir, summary), dir); err != nil {
		t.Fatalf("partial failure summary should remain valid: %v", err)
	}
}

func fullSummaryFixture(t *testing.T, mode string) (string, testAllSummary) {
	t.Helper()
	dir := t.TempDir()
	summary := testAllSummary{
		Mode:            mode,
		Status:          "pass",
		StartedAt:       "2026-04-25T13:00:00Z",
		EndedAt:         "2026-04-25T13:00:01Z",
		ReleaseVersion:  "v0.2.0",
		ReleaseArtifact: "tetra.release.v0_2_0.test-all-summary.v1",
	}
	names := append([]string{}, fullPassingSteps...)
	if mode == "stabilization" {
		names = append(names, stabilizationPassingSteps...)
	}
	exit := 0
	for _, name := range names {
		command := "fixture " + name
		if name == "repo test script" {
			command = canonicalRepoTestCommand
		}
		summary.Steps = append(summary.Steps, testAllStep{
			Name: name, Status: "pass", ExitCode: &exit, Command: command,
		})
	}
	writeSmokeFixture(t, dir, "host-smoke.json", "linux-x64", true)
	writeSmokeFixture(t, dir, "linux-smoke.json", "linux-x64", false)
	writeSmokeFixture(t, dir, "macos-smoke.json", "macos-x64", false)
	writeSmokeFixture(t, dir, "windows-smoke.json", "windows-x64", false)
	writeSmokeFixture(t, dir, "wasm32-wasi-artifact-smoke.json", "wasm32-wasi", false)
	writeSmokeFixture(t, dir, "wasm32-web-artifact-smoke.json", "wasm32-web", false)
	return dir, summary
}

func writeSmokeFixture(t *testing.T, dir, name, target string, ran bool) {
	t.Helper()
	exit := ""
	if ran {
		exit = `,"actual_exit":0`
	}
	raw := fmt.Sprintf(`{"target":%q,"host":"linux-x64","cases":[`+
		`{"name":"fixture","pass":true,"ran":%t%s}]}`, target, ran, exit)
	if err := os.WriteFile(filepath.Join(dir, name), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeFullSummaryFixture(t *testing.T, dir string, summary testAllSummary) []byte {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i := range summary.Steps {
		name := fmt.Sprintf("logs/%02d-step.log", i+1)
		summary.Steps[i].Log = name
		if err := os.WriteFile(filepath.Join(dir, name), []byte("fixture\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	summary.StepCount = len(summary.Steps)
	raw, err := json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "summary.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestValidateTestAllSummaryRejectsCountMismatch(t *testing.T) {
	dir := makeSummaryReport(t, `{
  "mode": "quick",
  "status": "pass",
  "started_at": "2026-04-25T13:00:00Z",
  "ended_at": "2026-04-25T13:00:01Z",
  "step_count": 3,
  "failed_count": 0,
  "steps": [
    {
      "name": "one",
      "status": "pass",
      "duration_seconds": 0,
      "exit_code": 0,
      "command": "true",
      "log": "logs/01-one.log"
    }
  ]
}`)
	out, err := runSummaryValidator(t, dir)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "step_count mismatch") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateTestAllSummaryRejectsPassingReportWithNoSteps(t *testing.T) {
	dir := makeSummaryReport(t, `{
  "mode": "full",
  "status": "pass",
  "started_at": "2026-04-25T13:00:00Z",
  "ended_at": "2026-04-25T13:00:01Z",
  "step_count": 0,
  "failed_count": 0,
  "steps": []
}`)
	out, err := runSummaryValidator(t, dir)
	if err == nil {
		t.Fatalf("expected validator failure for empty passing report\n%s", out)
	}
	if !strings.Contains(string(out), "at least one step") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateTestAllSummaryRejectsFullPassMissingSafetyOwnershipSteps(t *testing.T) {
	dir, summary := fullSummaryFixture(t, "full")
	summary.Steps = slices.DeleteFunc(summary.Steps, func(step testAllStep) bool {
		return step.Name == "safety readiness evidence" || step.Name == "ownership production audit"
	})
	raw := writeFullSummaryFixture(t, dir, summary)
	if err := validateTestAllSummary(raw, dir); err == nil ||
		!strings.Contains(err.Error(), `missing required step "safety readiness evidence"`) {
		t.Fatalf("unexpected result: %v", err)
	}
}

func TestValidateTestAllSummaryRejectsUnknownFields(t *testing.T) {
	dir := makeSummaryReport(t, `{
  "mode": "full",
  "status": "pass",
  "started_at": "2026-04-25T13:00:00Z",
  "ended_at": "2026-04-25T13:00:01Z",
  "step_count": 1,
  "failed_count": 0,
  "steps": [
    {
      "name": "one",
      "status": "pass",
      "duration_seconds": 0,
      "exit_code": 0,
      "command": "true",
      "log": "logs/01-one.log",
      "extra": true
    }
  ]
}`)
	out, err := runSummaryValidator(t, dir)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "unknown field") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateTestAllSummaryRejectsPassWithNonZeroExit(t *testing.T) {
	dir := makeSummaryReport(t, `{
  "mode": "quick",
  "status": "pass",
  "started_at": "2026-04-25T13:00:00Z",
  "ended_at": "2026-04-25T13:00:01Z",
  "step_count": 1,
  "failed_count": 0,
  "steps": [
    {
      "name": "one",
      "status": "pass",
      "duration_seconds": 0,
      "exit_code": 7,
      "command": "true",
      "log": "logs/01-one.log"
    }
  ]
}`)
	out, err := runSummaryValidator(t, dir)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "pass step one has non-zero exit code") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateTestAllSummaryRejectsMissingLog(t *testing.T) {
	dir := makeSummaryReport(t, `{
  "mode": "quick",
  "status": "pass",
  "started_at": "2026-04-25T13:00:00Z",
  "ended_at": "2026-04-25T13:00:01Z",
  "step_count": 1,
  "failed_count": 0,
  "steps": [
    {
      "name": "one",
      "status": "pass",
      "duration_seconds": 0,
      "exit_code": 0,
      "command": "true",
      "log": "logs/01-missing.log"
    }
  ]
}`)
	out, err := runSummaryValidator(t, dir)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "missing log file") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateTestAllSummaryRejectsMissingCommand(t *testing.T) {
	dir := makeSummaryReport(t, `{
  "mode": "quick",
  "status": "pass",
  "started_at": "2026-04-25T13:00:00Z",
  "ended_at": "2026-04-25T13:00:01Z",
  "step_count": 1,
  "failed_count": 0,
  "steps": [
    {
      "name": "one",
      "status": "pass",
      "duration_seconds": 0,
      "exit_code": 0,
      "log": "logs/01-one.log"
    }
  ]
}`)
	out, err := runSummaryValidator(t, dir)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "missing command") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateTestAllSummaryRejectsDuplicateStepNameAndLog(t *testing.T) {
	dir := makeSummaryReport(t, `{
  "mode": "quick",
  "status": "pass",
  "started_at": "2026-04-25T13:00:00Z",
  "ended_at": "2026-04-25T13:00:01Z",
  "step_count": 2,
  "failed_count": 0,
  "steps": [
    {
      "name": "one",
      "status": "pass",
      "duration_seconds": 0,
      "exit_code": 0,
      "command": "true",
      "log": "logs/01-one.log"
    },
    {
      "name": "one",
      "status": "pass",
      "duration_seconds": 0,
      "exit_code": 0,
      "command": "true",
      "log": "logs/02-two.log"
    }
  ]
}`)
	out, err := runSummaryValidator(t, dir)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "duplicate step name") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateTestAllSummaryRejectsUnsafeLogPath(t *testing.T) {
	dir := makeSummaryReport(t, `{
  "mode": "quick",
  "status": "pass",
  "started_at": "2026-04-25T13:00:00Z",
  "ended_at": "2026-04-25T13:00:01Z",
  "step_count": 1,
  "failed_count": 0,
  "steps": [
    {
      "name": "one",
      "status": "pass",
      "duration_seconds": 0,
      "exit_code": 0,
      "command": "true",
      "log": "../outside.log"
    }
  ]
}`)
	out, err := runSummaryValidator(t, dir)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "unsafe log path") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateTestAllSummaryRejectsOutOfOrderLogOrdinal(t *testing.T) {
	dir := makeSummaryReport(t, `{
  "mode": "quick",
  "status": "pass",
  "started_at": "2026-04-25T13:00:00Z",
  "ended_at": "2026-04-25T13:00:01Z",
  "step_count": 2,
  "failed_count": 0,
  "steps": [
    {
      "name": "one",
      "status": "pass",
      "duration_seconds": 0,
      "exit_code": 0,
      "command": "true",
      "log": "logs/02-two.log"
    },
    {
      "name": "two",
      "status": "pass",
      "duration_seconds": 0,
      "exit_code": 0,
      "command": "true",
      "log": "logs/01-one.log"
    }
  ]
}`)
	out, err := runSummaryValidator(t, dir)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "log ordinal") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateTestAllSummaryRejectsInvalidTimestampOrder(t *testing.T) {
	dir := makeSummaryReport(t, `{
  "mode": "quick",
  "status": "pass",
  "started_at": "2026-04-25T13:00:02Z",
  "ended_at": "2026-04-25T13:00:01Z",
  "step_count": 1,
  "failed_count": 0,
  "steps": [
    {
      "name": "one",
      "status": "pass",
      "duration_seconds": 0,
      "exit_code": 0,
      "command": "true",
      "log": "logs/01-one.log"
    }
  ]
}`)
	out, err := runSummaryValidator(t, dir)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "ended_at must not be before started_at") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateTestAllSummaryRejectsUnknownReleaseArtifact(t *testing.T) {
	dir := makeSummaryReport(t, `{
  "mode": "quick",
  "status": "pass",
  "started_at": "2026-04-25T13:00:00Z",
  "ended_at": "2026-04-25T13:00:01Z",
  "step_count": 3,
  "failed_count": 0,
  "release_artifact": "tetra.release.unknown",
  "steps": [
    {
      "name": "go test all packages",
      "status": "pass",
      "duration_seconds": 0,
      "exit_code": 0,
      "command": "go test",
      "log": "logs/01-step.log"
    },
    {
      "name": "json diagnostic shape",
      "status": "pass",
      "duration_seconds": 1,
      "exit_code": 0,
      "command": "check_json_diagnostic",
      "log": "logs/02-step.log"
    },
    {
      "name": "host smoke linux-x64",
      "status": "pass",
      "duration_seconds": 1,
      "exit_code": 0,
      "command": "check_host_smoke",
      "log": "logs/03-step.log"
    }
  ]
}`)
	out, err := runSummaryValidator(t, dir)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "release_artifact") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func makeSummaryReport(t *testing.T, summary string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"01-one.log", "02-two.log"} {
		if err := os.WriteFile(filepath.Join(dir, "logs", name), []byte("ok\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for i := 1; i <= 32; i++ {
		name := fmt.Sprintf("%02d-step.log", i)
		if err := os.WriteFile(filepath.Join(dir, "logs", name), []byte("ok\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "summary.json"), []byte(summary), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func runSummaryValidator(t *testing.T, reportDir string) ([]byte, error) {
	t.Helper()
	cmd := exec.Command(
		"go",
		"run",
		"tetra_language/tools/cmd/repo",
		"validate-test-all-summary",
		"--summary",
		filepath.Join(reportDir, "summary.json"),
		"--report-dir",
		reportDir,
	)
	cmd.Dir = "."
	return cmd.CombinedOutput()
}
