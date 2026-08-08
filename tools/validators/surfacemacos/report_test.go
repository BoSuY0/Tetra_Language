package surfacemacos

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestValidateReportAcceptsMacOSNonClaimBoundary(t *testing.T) {
	raw := []byte(validMacOSNonClaimBoundaryReport())
	if err := ValidateReport(raw); err != nil {
		t.Fatalf("ValidateReport failed: %v\n%s", err, raw)
	}
}

func TestValidateReportAcceptsMacOSBetaTargetHostBoundary(t *testing.T) {
	raw := []byte(validMacOSBetaTargetHostBoundaryReport())
	if err := ValidateReport(raw); err != nil {
		t.Fatalf("ValidateReport failed: %v\n%s", err, raw)
	}
}

func TestValidateReportRejectsMacOSProductionWithoutFullTargetHostDoD(t *testing.T) {
	raw := strings.Replace(validMacOSBetaTargetHostBoundaryReport(),
		`"support_level":"beta-target-host"`,
		`"support_level":"production"`,
		1)
	raw = strings.Replace(raw, `"production_claim":false`, `"production_claim":true`, 1)
	err := ValidateReport([]byte(raw))
	requireIssue(t, err, "production")
}

func TestValidateReportRejectsLinuxHostSyntheticMacOSTargetHostEvidence(t *testing.T) {
	raw := strings.Replace(validMacOSBetaTargetHostBoundaryReport(),
		`"host":"macos-x64"`,
		`"host":"linux-x64"`,
		1)
	err := ValidateReport([]byte(raw))
	requireIssue(t, err, "target-host")
	requireIssue(t, err, "macos-x64")
}

func TestValidateReportRejectsNonNotarizedProductionDistribution(t *testing.T) {
	raw := strings.Replace(validMacOSBetaTargetHostBoundaryReport(),
		`"distribution_claim":false`,
		`"distribution_claim":true`,
		1)
	err := ValidateReport([]byte(raw))
	requireIssue(t, err, "notarized")
	requireIssue(t, err, "production distribution")
}

func TestValidateReportRejectsFullAccessibilityWithoutScreenReaderBridge(t *testing.T) {
	raw := strings.Replace(validMacOSBetaTargetHostBoundaryReport(),
		`"screen_reader_bridge":true`,
		`"screen_reader_bridge":false`,
		1)
	err := ValidateReport([]byte(raw))
	requireIssue(t, err, "screen-reader")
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

func validMacOSNonClaimBoundaryReport() string {
	return mustReportJSON(validMacOSNonClaimBoundary())
}

func validMacOSBetaTargetHostBoundaryReport() string {
	return mustReportJSON(validMacOSBetaTargetHostBoundary())
}

func mustReportJSON(report Report) string {
	raw, err := json.Marshal(report)
	if err != nil {
		panic(err)
	}
	return string(raw)
}

func validMacOSNonClaimBoundary() Report {
	report := macOSBaseReport()
	report.Status = "nonclaim"
	report.Host = "linux-x64"
	report.SupportLevel = "unsupported"
	report.EvidenceKind = "nonclaim-boundary"
	report.BlockedReason = "macOS Surface target-host evidence requires a real macOS x64 host"
	report.Capabilities = CapabilityReport{}
	report.Packaging = PackagingReport{Scope: "nonclaim-boundary"}
	report.Processes = []ProcessReport{
		process("macOS surface target boundary", "validator", "tools/cmd/validate-surface-macos-target"),
	}
	report.Cases = append([]CaseReport{
		{
			Name: "macOS surface target remains unsupported without target-host evidence",
			Kind: "positive",
			Ran:  true,
			Pass: true,
		},
	}, negativeMacOSCases()...)
	return report
}

func validMacOSBetaTargetHostBoundary() Report {
	report := macOSBaseReport()
	report.Status = "beta"
	report.Host = "macos-x64"
	report.SupportLevel = "beta-target-host"
	report.EvidenceKind = "target-host-surface-beta"
	report.BetaClaim = true
	report.Capabilities = fullMacOSCapabilities()
	report.Packaging = PackagingReport{Scope: "beta-not-production-distribution"}
	report.Processes = []ProcessReport{
		process("macOS surface target-host smoke", "runtime", "surface-macos-target-host-smoke"),
	}
	report.Cases = append([]CaseReport{
		{
			Name: "macOS beta target-host native window input clipboard ime dpi menu bar shell",
			Kind: "positive",
			Ran:  true,
			Pass: true,
		},
	}, negativeMacOSCases()...)
	return report
}

func macOSBaseReport() Report {
	return Report{
		Schema:          SchemaV1,
		Target:          "macos-x64",
		SurfaceSchema:   "tetra.surface.v1",
		AppShellABI:     "tetra.surface.app-shell.v1",
		NegativeGuards:  validMacOSNegativeGuards(),
		NonClaims:       validMacOSNonClaims(),
		ProductionClaim: false,
	}
}

func fullMacOSCapabilities() CapabilityReport {
	return CapabilityReport{
		NativeWindow:        true,
		NativeInput:         true,
		Clipboard:           true,
		IME:                 true,
		DPI:                 true,
		MenuBar:             true,
		Dialogs:             true,
		Notifications:       true,
		AccessibilityBridge: true,
		ScreenReaderBridge:  true,
		AppShell:            true,
	}
}

func process(name string, kind string, path string) ProcessReport {
	exitCode := 0
	return ProcessReport{
		Name:     name,
		Kind:     kind,
		Path:     path,
		Ran:      true,
		Pass:     true,
		ExitCode: &exitCode,
	}
}

func validMacOSNegativeGuards() NegativeGuardsReport {
	return NegativeGuardsReport{
		BuildOnlyRejected:                true,
		LinuxHostSyntheticRejected:       true,
		ProductionWithoutFullDoDRejected: true,
		GenericUIRuntimeRejected:         true,
		NonNotarizedProductionRejected:   true,
		A11yNoScreenReaderRejected:       true,
	}
}

func validMacOSNonClaims() []string {
	return []string{
		"macOS Surface production target",
		"build-only macOS UI runtime",
		"linux-host synthetic macOS report",
		"generic tetra.ui.v1 platform UI runtime",
		"non-notarized production distribution",
		"full accessibility without screen-reader bridge",
	}
}

func negativeMacOSCases() []CaseReport {
	return []CaseReport{
		{
			Name: "macOS build-only target rejected as Surface UI runtime",
			Kind: "negative",
			Ran:  true,
			Pass: true,
		},
		{
			Name: "linux-host synthetic macOS report rejected",
			Kind: "negative",
			Ran:  true,
			Pass: true,
		},
		{
			Name: "non-notarized production distribution rejected",
			Kind: "negative",
			Ran:  true,
			Pass: true,
		},
		{
			Name: "full accessibility without screen-reader bridge rejected",
			Kind: "negative",
			Ran:  true,
			Pass: true,
		},
	}
}
