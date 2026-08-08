package surfacewindows

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestValidateReportAcceptsWindowsNonClaimBoundary(t *testing.T) {
	raw := mustReportJSON(t, validWindowsNonClaimBoundaryReport())
	if err := ValidateReport(raw); err != nil {
		t.Fatalf("ValidateReport failed: %v\n%s", err, raw)
	}
}

func TestValidateReportAcceptsWindowsBetaTargetHostBoundary(t *testing.T) {
	raw := mustReportJSON(t, validWindowsBetaTargetHostBoundaryReport())
	if err := ValidateReport(raw); err != nil {
		t.Fatalf("ValidateReport failed: %v\n%s", err, raw)
	}
}

func TestValidateReportRejectsWindowsProductionWithoutFullTargetHostDoD(t *testing.T) {
	report := validWindowsBetaTargetHostBoundaryReport()
	report.SupportLevel = "production"
	report.ProductionClaim = true

	err := ValidateReport(mustReportJSON(t, report))
	requireIssue(t, err, "production")
}

func TestValidateReportRejectsBuildOnlyWindowsRuntimeEvidence(t *testing.T) {
	report := validWindowsBetaTargetHostBoundaryReport()
	report.EvidenceKind = evidenceBuildOnlyMarker

	err := ValidateReport(mustReportJSON(t, report))
	requireIssue(t, err, "build-only")
}

func TestValidateReportRejectsLinuxHostSyntheticWindowsTargetHostEvidence(t *testing.T) {
	report := validWindowsBetaTargetHostBoundaryReport()
	report.Host = "linux-x64"

	err := ValidateReport(mustReportJSON(t, report))
	requireIssue(t, err, "target-host")
	requireIssue(t, err, "windows-x64")
}

func requireIssue(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected issue containing %q, got nil", want)
	}
	if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(want)) {
		t.Fatalf("error = %v, want substring %q", err, want)
	}
}

func mustReportJSON(t *testing.T, report Report) []byte {
	t.Helper()
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("marshal report: %v", err)
	}
	return raw
}

func validWindowsNonClaimBoundaryReport() Report {
	return Report{
		Schema:          SchemaV1,
		Status:          statusNonclaim,
		Target:          targetWindowsX64,
		Host:            "linux-x64",
		SupportLevel:    nonclaimSupportLevel,
		EvidenceKind:    nonclaimEvidenceKind,
		SurfaceSchema:   surfaceSchemaV1,
		AppShellABI:     appShellABIV1,
		ProductionClaim: false,
		BetaClaim:       false,
		BlockedReason:   "Windows Surface target-host evidence requires a real Windows x64 host",
		Capabilities:    CapabilityReport{},
		Processes: []ProcessReport{{
			Name:     "windows surface target boundary",
			Kind:     "validator",
			Path:     "tools/cmd/validate-surface-windows-target",
			Ran:      true,
			Pass:     true,
			ExitCode: exitCode(0),
		}},
		NegativeGuards: allWindowsNegativeGuards(),
		NonClaims:      windowsNonClaims(),
		Cases: []CaseReport{
			windowsCase(
				"windows surface target remains unsupported without target-host evidence",
				"positive",
			),
			windowsCase("windows build-only target rejected as Surface UI runtime", "negative"),
			windowsCase("linux-host synthetic Windows report rejected", "negative"),
		},
	}
}

func validWindowsBetaTargetHostBoundaryReport() Report {
	return Report{
		Schema:          SchemaV1,
		Status:          statusBeta,
		Target:          targetWindowsX64,
		Host:            targetWindowsX64,
		SupportLevel:    betaSupportLevel,
		EvidenceKind:    betaEvidenceKind,
		SurfaceSchema:   surfaceSchemaV1,
		AppShellABI:     appShellABIV1,
		ProductionClaim: false,
		BetaClaim:       true,
		BlockedReason:   "",
		Capabilities:    allWindowsCapabilities(),
		Processes: []ProcessReport{{
			Name:     "windows surface target-host smoke",
			Kind:     "runtime",
			Path:     "surface-windows-target-host-smoke.exe",
			Ran:      true,
			Pass:     true,
			ExitCode: exitCode(0),
		}},
		NegativeGuards: allWindowsNegativeGuards(),
		NonClaims:      windowsNonClaims(),
		Cases: []CaseReport{
			windowsCase(
				"windows beta target-host native window input clipboard ime dpi shell",
				"positive",
			),
			windowsCase("windows build-only target rejected as Surface UI runtime", "negative"),
			windowsCase("linux-host synthetic Windows report rejected", "negative"),
		},
	}
}

func allWindowsCapabilities() CapabilityReport {
	return CapabilityReport{
		NativeWindow:        true,
		NativeInput:         true,
		Clipboard:           true,
		IME:                 true,
		DPI:                 true,
		Menus:               true,
		Dialogs:             true,
		Notifications:       true,
		AccessibilityBridge: true,
		AppShell:            true,
	}
}

func allWindowsNegativeGuards() NegativeGuardsReport {
	return NegativeGuardsReport{
		BuildOnlyRejected:                true,
		LinuxHostSyntheticRejected:       true,
		ProductionWithoutFullDoDRejected: true,
		GenericUIRuntimeRejected:         true,
	}
}

func windowsNonClaims() []string {
	return []string{
		"Windows Surface production target",
		"build-only Windows UI runtime",
		"linux-host synthetic Windows report",
		"generic tetra.ui.v1 platform UI runtime",
	}
}

func windowsCase(name string, kind string) CaseReport {
	return CaseReport{Name: name, Kind: kind, Ran: true, Pass: true}
}

func exitCode(code int) *int {
	return &code
}
