package surfacecrash

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestValidateReportAcceptsSurfaceCrashDiagnostics(t *testing.T) {
	raw := mustMarshal(t, validCrashReport())
	if err := ValidateReport(raw); err != nil {
		t.Fatalf("ValidateReport failed: %v\n%s", err, raw)
	}
}

func TestValidateReportRejectsCrashSwallowedAsPass(t *testing.T) {
	report := validCrashReport()
	report.Crashes[0].Status = "pass"
	report.Crashes[0].Swallowed = true
	report.Crashes[0].SurfacedToUser = false
	raw := mustMarshal(t, report)
	err := ValidateReport(raw)
	if err == nil || !strings.Contains(err.Error(), "swallowed") {
		t.Fatalf("expected swallowed crash rejection, got %v", err)
	}
}

func TestValidateReportRejectsSecretLeak(t *testing.T) {
	report := validCrashReport()
	report.Crashes[0].Diagnostic.Message = "panic while opening token=prod-secret"
	report.Crashes[0].SecretScan.ContainsSecrets = true
	raw := mustMarshal(t, report)
	err := ValidateReport(raw)
	if err == nil || !strings.Contains(err.Error(), "secret") {
		t.Fatalf("expected secret leak rejection, got %v", err)
	}
}

func TestValidateReportRejectsMissingSourceLocation(t *testing.T) {
	report := validCrashReport()
	report.Crashes[0].Source.Line = 0
	raw := mustMarshal(t, report)
	err := ValidateReport(raw)
	if err == nil || !strings.Contains(err.Error(), "source location") {
		t.Fatalf("expected source location rejection, got %v", err)
	}
}

func TestValidateReportRejectsMissingDiagnosticBundle(t *testing.T) {
	report := validCrashReport()
	report.Crashes[0].Bundle.Path = ""
	raw := mustMarshal(t, report)
	err := ValidateReport(raw)
	if err == nil || !strings.Contains(err.Error(), "bundle") {
		t.Fatalf("expected diagnostic bundle rejection, got %v", err)
	}
}

func TestValidateReportRejectsUnsurfacedError(t *testing.T) {
	report := validCrashReport()
	report.Crashes[0].SurfacedToUser = false
	raw := mustMarshal(t, report)
	err := ValidateReport(raw)
	if err == nil || !strings.Contains(err.Error(), "surfaced") {
		t.Fatalf("expected surfaced error rejection, got %v", err)
	}
}

func validCrashReport() Report {
	return Report{
		Schema:         SchemaV1,
		Status:         "pass",
		Level:          LevelCrashDiagnosticsV1,
		Scope:          "surface-v1-scoped-linux-web-crash-diagnostics",
		ReleaseScope:   "PROD_STABLE_SCOPED_LINUX_WEB_APP_UI",
		GitHead:        "0123456789abcdef0123456789abcdef01234567",
		SameCommit:     true,
		Policy:         validCrashPolicy(),
		Crashes:        validCrashEntries(),
		Operations:     validCrashOperations(),
		NegativeGuards: validCrashNegativeGuards(),
		NonClaims:      validCrashNonClaims(),
		Cases:          validCrashCases(),
	}
}

func validCrashPolicy() CrashPolicy {
	return CrashPolicy{
		Name:                  "crash-safe-diagnostics-v1",
		RestartPolicy:         "supervised-restart-opt-in-v1",
		DevOverlay:            true,
		ProductionErrorHook:   true,
		ProductionDevOverlay:  false,
		SecretScrubbing:       true,
		ExpectedCrashBoundary: true,
	}
}

func validCrashEntries() []CrashEntry {
	return []CrashEntry{
		{
			ID:             "panic-command",
			Kind:           "panic",
			Status:         "recovered",
			SurfacedToUser: true,
			RecoveryAction: "show-error-boundary-and-restart-background-service",
			ExitCode:       70,
			Source: crashSource(
				"examples/surface_crash_demo.tetra",
				12,
				5,
				"run",
			),
			Diagnostic: crashDiagnostic(
				"SURFACE5001",
				"Surface command panic recovered and reported",
				"open the diagnostic bundle",
			),
			Bundle: crashBundle(
				"crash/panic-command-diagnostic.json",
				"sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			),
			SecretScan: secretScan("env", "clipboard"),
		},
		{
			ID:             "expected-negative",
			Kind:           "expected-negative",
			Status:         "diagnostic",
			Expected:       true,
			SurfacedToUser: true,
			RecoveryAction: "report-negative-case-without-crash-promotion",
			ExitCode:       1,
			Source: crashSource(
				"examples/surface_crash_demo.tetra",
				21,
				9,
				"negative_case",
			),
			Diagnostic: crashDiagnostic(
				"SURFACE5002",
				"Expected negative case reported separately",
				"negative case did not count as runtime crash",
			),
			Bundle: crashBundle(
				"crash/expected-negative-diagnostic.json",
				"sha256:abcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcd",
			),
			SecretScan: secretScan("env"),
		},
	}
}

func crashSource(file string, line int, column int, function string) SourceLocation {
	return SourceLocation{File: file, Line: line, Column: column, Function: function}
}

func crashDiagnostic(code string, message string, hint string) Diagnostic {
	return Diagnostic{Code: code, Severity: "error", Message: message, Hint: hint}
}

func crashBundle(path string, sha string) ArtifactRef {
	return ArtifactRef{Path: path, SHA256: sha, Size: 256}
}

func secretScan(fields ...string) SecretScan {
	return SecretScan{Scanned: true, ContainsSecrets: false, RedactedFields: fields}
}

func validCrashOperations() []Operation {
	return []Operation{
		{Name: "crash report schema validated", Kind: "schema", Ran: true, Pass: true},
		{Name: "secret scrubbing validated", Kind: "security", Ran: true, Pass: true},
		{Name: "source locations validated", Kind: "diagnostic", Ran: true, Pass: true},
		{Name: "error surfacing validated", Kind: "diagnostic", Ran: true, Pass: true},
		operation("expected negative cases separated from crashes", "recovery"),
	}
}

func operation(name string, kind string) Operation {
	return Operation{Name: name, Kind: kind, Ran: true, Pass: true}
}

func validCrashNegativeGuards() NegativeGuards {
	return NegativeGuards{
		CrashSwallowedAsPassRejected:     true,
		SecretLeakRejected:               true,
		MissingSourceLocationRejected:    true,
		MissingDiagnosticBundleRejected:  true,
		UnsurfacedErrorRejected:          true,
		ExpectedNegativeCrashSeparation:  true,
		ProductionDevOverlayRejected:     true,
		SameCommitCrashArtifactsRequired: true,
	}
}

func validCrashNonClaims() []string {
	return []string{
		"No automatic crash recovery beyond the scoped restart policy.",
		"No telemetry upload or external crash reporter.",
		"No secret capture in production error reports.",
		"No Electron crash reporter compatibility claim.",
	}
}

func validCrashCases() []CaseReport {
	return []CaseReport{
		caseReport("failing app produces useful diagnostics", "positive"),
		caseReport("crash swallowed as pass rejected", "negative"),
		caseReport("error report includes secrets rejected", "negative"),
		caseReport("missing source location rejected", "negative"),
		caseReport("missing diagnostic bundle rejected", "negative"),
		caseReport("unsurfaced error rejected", "negative"),
		caseReport("expected negative separated from crash", "negative"),
		caseReport("production dev overlay rejected", "negative"),
	}
}

func caseReport(name string, kind string) CaseReport {
	return CaseReport{Name: name, Kind: kind, Ran: true, Pass: true}
}

func mustMarshal(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
