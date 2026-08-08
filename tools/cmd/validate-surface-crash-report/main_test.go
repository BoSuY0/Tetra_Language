package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/validators/surfacecrash"
)

func TestValidateSurfaceCrashReportCommandAcceptsValidReport(t *testing.T) {
	dir := t.TempDir()
	report := commandCrashReport()
	reportPath := filepath.Join(dir, "surface-crash-report.json")
	writeJSON(t, reportPath, report)

	var stdout, stderr bytes.Buffer
	code := runValidateSurfaceCrashReport([]string{"--report", reportPath}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "surface crash report OK") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestValidateSurfaceCrashReportCommandRejectsSecretLeak(t *testing.T) {
	dir := t.TempDir()
	report := commandCrashReport()
	report.Crashes[0].Diagnostic.Message = "panic includes password=not-redacted"
	report.Crashes[0].SecretScan.ContainsSecrets = true
	reportPath := filepath.Join(dir, "surface-crash-report.json")
	writeJSON(t, reportPath, report)

	var stdout, stderr bytes.Buffer
	code := runValidateSurfaceCrashReport([]string{"--report", reportPath}, &stdout, &stderr)
	if code == 0 {
		t.Fatalf("expected nonzero exit, stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "secret") {
		t.Fatalf("stderr = %q, want secret rejection", stderr.String())
	}
}

func commandCrashReport() surfacecrash.Report {
	return surfacecrash.Report{
		Schema:       surfacecrash.SchemaV1,
		Status:       "pass",
		Level:        surfacecrash.LevelCrashDiagnosticsV1,
		Scope:        "surface-v1-scoped-linux-web-crash-diagnostics",
		ReleaseScope: "PROD_STABLE_SCOPED_LINUX_WEB_APP_UI",
		GitHead:      "0123456789abcdef0123456789abcdef01234567",
		SameCommit:   true,
		Policy: surfacecrash.CrashPolicy{
			Name:                  "crash-safe-diagnostics-v1",
			RestartPolicy:         "supervised-restart-opt-in-v1",
			DevOverlay:            true,
			ProductionErrorHook:   true,
			ProductionDevOverlay:  false,
			SecretScrubbing:       true,
			ExpectedCrashBoundary: true,
		},
		Crashes:    commandCrashEntries(),
		Operations: commandCrashOperations(),
		NegativeGuards: surfacecrash.NegativeGuards{
			CrashSwallowedAsPassRejected:     true,
			SecretLeakRejected:               true,
			MissingSourceLocationRejected:    true,
			MissingDiagnosticBundleRejected:  true,
			UnsurfacedErrorRejected:          true,
			ExpectedNegativeCrashSeparation:  true,
			ProductionDevOverlayRejected:     true,
			SameCommitCrashArtifactsRequired: true,
		},
		NonClaims: []string{
			"No automatic crash recovery beyond the scoped restart policy.",
			"No telemetry upload or external crash reporter.",
			"No secret capture in production error reports.",
			"No Electron crash reporter compatibility claim.",
		},
		Cases: commandCrashCases(),
	}
}

func commandCrashEntries() []surfacecrash.CrashEntry {
	return []surfacecrash.CrashEntry{
		{
			ID:             "panic-command",
			Kind:           "panic",
			Status:         "recovered",
			SurfacedToUser: true,
			RecoveryAction: "show-error-boundary-and-restart-background-service",
			ExitCode:       70,
			Source: commandCrashSource(
				"examples/surface_crash_demo.tetra",
				12,
				5,
				"run",
			),
			Diagnostic: commandCrashDiagnostic(
				"SURFACE5001",
				"Surface command panic recovered and reported",
				"open the diagnostic bundle",
			),
			Bundle: commandCrashArtifact(
				"crash/panic-command-diagnostic.json",
				"sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			),
			SecretScan: commandCrashSecretScan("env", "clipboard"),
		},
		{
			ID:             "expected-negative",
			Kind:           "expected-negative",
			Status:         "diagnostic",
			Expected:       true,
			SurfacedToUser: true,
			RecoveryAction: "report-negative-case-without-crash-promotion",
			ExitCode:       1,
			Source: commandCrashSource(
				"examples/surface_crash_demo.tetra",
				21,
				9,
				"negative_case",
			),
			Diagnostic: commandCrashDiagnostic(
				"SURFACE5002",
				"Expected negative case reported separately",
				"negative case did not count as runtime crash",
			),
			Bundle: commandCrashArtifact(
				"crash/expected-negative-diagnostic.json",
				"sha256:abcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcd",
			),
			SecretScan: commandCrashSecretScan("env"),
		},
	}
}

func commandCrashSource(
	file string,
	line int,
	column int,
	function string,
) surfacecrash.SourceLocation {
	return surfacecrash.SourceLocation{
		File:     file,
		Line:     line,
		Column:   column,
		Function: function,
	}
}

func commandCrashDiagnostic(code string, message string, hint string) surfacecrash.Diagnostic {
	return surfacecrash.Diagnostic{
		Code:     code,
		Severity: "error",
		Message:  message,
		Hint:     hint,
	}
}

func commandCrashArtifact(path string, sha string) surfacecrash.ArtifactRef {
	return surfacecrash.ArtifactRef{
		Path:   path,
		SHA256: sha,
		Size:   256,
	}
}

func commandCrashSecretScan(fields ...string) surfacecrash.SecretScan {
	return surfacecrash.SecretScan{
		Scanned:        true,
		RedactedFields: fields,
	}
}

func commandCrashOperations() []surfacecrash.Operation {
	return []surfacecrash.Operation{
		commandCrashOperation("crash report schema validated", "schema"),
		commandCrashOperation("secret scrubbing validated", "security"),
		commandCrashOperation("source locations validated", "diagnostic"),
		commandCrashOperation("error surfacing validated", "diagnostic"),
		commandCrashOperation("expected negative cases separated from crashes", "recovery"),
	}
}

func commandCrashOperation(name string, kind string) surfacecrash.Operation {
	return surfacecrash.Operation{Name: name, Kind: kind, Ran: true, Pass: true}
}

func commandCrashCases() []surfacecrash.CaseReport {
	return []surfacecrash.CaseReport{
		commandCrashCase("failing app produces useful diagnostics", "positive"),
		commandCrashCase("crash swallowed as pass rejected", "negative"),
		commandCrashCase("error report includes secrets rejected", "negative"),
		commandCrashCase("missing source location rejected", "negative"),
		commandCrashCase("missing diagnostic bundle rejected", "negative"),
		commandCrashCase("unsurfaced error rejected", "negative"),
		commandCrashCase("expected negative separated from crash", "negative"),
		commandCrashCase("production dev overlay rejected", "negative"),
	}
}

func commandCrashCase(name string, kind string) surfacecrash.CaseReport {
	return surfacecrash.CaseReport{Name: name, Kind: kind, Ran: true, Pass: true}
}

func writeJSON(t *testing.T, path string, value any) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}
