package surfaceprod

import (
	"encoding/json"
	"strings"
	"testing"
)

const claimFixtureGitHead = "0123456789abcdef0123456789abcdef01234567"

func TestValidateClaimAcceptsScopedLinuxWebProductionClaim(t *testing.T) {
	raw := []byte(validSurfaceProdClaim())
	if err := ValidateClaim(raw); err != nil {
		t.Fatalf("ValidateClaim failed: %v\n%s", err, raw)
	}
}

func TestValidateClaimRejectsFakeElectronReactCSSReplacement(t *testing.T) {
	raw := validSurfaceProdClaimWith(func(report *ClaimReport) {
		report.Summary = "Surface fully replaces Electron, React, and CSS for all production UI."
	})
	err := ValidateClaim([]byte(raw))
	requireIssue(t, err, "electron")
	requireIssue(t, err, "all production ui")
}

func TestValidateClaimRejectsFakeCrossPlatformSupport(t *testing.T) {
	raw := validSurfaceProdClaimWith(func(report *ClaimReport) {
		report.SupportedTargets = append(report.SupportedTargets, TargetClaim{
			Target:       "windows-x64",
			SupportLevel: "production",
			Evidence:     "docs-only planned Windows support",
		})
	})
	err := ValidateClaim([]byte(raw))
	requireIssue(t, err, "windows-x64")
	requireIssue(t, err, "unsupported")
}

func TestValidateClaimRejectsFakeGPUProductionClaim(t *testing.T) {
	raw := validSurfaceProdClaimWith(func(report *ClaimReport) {
		report.Capabilities.GPUProduction = true
	})
	err := ValidateClaim([]byte(raw))
	requireIssue(t, err, "gpu")
}

func TestValidateClaimRejectsFakeFullAccessibilityClaim(t *testing.T) {
	raw := validSurfaceProdClaimWith(func(report *ClaimReport) {
		report.Capabilities.FullAccessibilityParity = true
	})
	err := ValidateClaim([]byte(raw))
	requireIssue(t, err, "accessibility")
}

func TestValidateClaimRejectsMissingTargetHostEvidence(t *testing.T) {
	raw := validSurfaceProdClaimWith(func(report *ClaimReport) {
		report.TargetHostEvidence = []TargetHostEvidence{}
	})
	err := ValidateClaim([]byte(raw))
	requireIssue(t, err, "target-host")
	requireIssue(t, err, "linux-x64")
	requireIssue(t, err, "wasm32-web")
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

func validSurfaceProdClaim() string {
	return validSurfaceProdClaimWith(nil)
}

func validSurfaceProdClaimWith(mutate func(*ClaimReport)) string {
	report := validSurfaceProdClaimReport()
	if mutate != nil {
		mutate(&report)
	}
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		panic(err)
	}
	return string(raw)
}

func validSurfaceProdClaimReport() ClaimReport {
	return ClaimReport{
		Schema:    SchemaV1,
		Status:    "pass",
		ClaimTier: ClaimTierProdStableScopedLinuxWebApp,
		Scope:     ScopeSurfaceProdScopedLinuxWeb,
		Summary: "Scoped Linux/web Surface production claim with explicit Electron, React, " +
			"CSS, GPU, accessibility, and cross-platform nonclaims.",
		Producer:                "tools/cmd/validate-surface-prod-claim",
		GitHead:                 claimFixtureGitHead,
		GitDirty:                false,
		RuntimeDependencyPolicy: validRuntimeDependencyPolicy(),
		Capabilities:            validCapabilityClaims(),
		SupportedTargets:        validSupportedTargets(),
		UnsupportedTargets:      []string{"macos-x64", "windows-x64", "wasm32-wasi"},
		NonClaims:               validNonClaims(),
		TargetHostEvidence:      validTargetHostEvidence(),
		GateEvidence:            validGateEvidence(),
		Cases:                   validCaseReports(),
	}
}

func validRuntimeDependencyPolicy() RuntimeDependencyPolicy {
	return RuntimeDependencyPolicy{}
}

func validCapabilityClaims() CapabilityClaims {
	return CapabilityClaims{
		Renderer:                   "software-rgba",
		GPUProduction:              false,
		CrossPlatformDesktopParity: false,
		AccessibilityLevel:         "scoped-platform-bridge-v1",
		FullAccessibilityParity:    false,
	}
}

func validSupportedTargets() []TargetClaim {
	return []TargetClaim{
		targetClaim(
			"headless",
			"test-evidence",
			"reports/surface-release-v1/surface-headless-release-smoke.json",
		),
		targetClaim(
			"linux-x64",
			"production",
			"reports/surface-release-v1/surface-linux-x64-release-window.json",
		),
		targetClaim(
			"wasm32-web",
			"production",
			"reports/surface-release-v1/surface-wasm32-web-release-browser.json",
		),
	}
}

func targetClaim(target string, level string, evidence string) TargetClaim {
	return TargetClaim{Target: target, SupportLevel: level, Evidence: evidence}
}

func validNonClaims() []string {
	return []string{
		"not a broad Electron replacement",
		"not cross-platform desktop parity",
		"not GPU production rendering",
		"not full accessibility parity",
		"not a CSS cascade runtime",
	}
}

func validTargetHostEvidence() []TargetHostEvidence {
	return []TargetHostEvidence{
		{
			Target:      "linux-x64",
			Host:        "linux-x64",
			Level:       "target-host",
			RealWindow:  true,
			NativeInput: true,
			SameCommit:  true,
			Report:      "reports/surface-release-v1/surface-linux-x64-release-window.json",
		},
		{
			Target:        "wasm32-web",
			Host:          "chromium-linux",
			Level:         "browser-canvas",
			BrowserCanvas: true,
			SameCommit:    true,
			Report:        "reports/surface-release-v1/surface-wasm32-web-release-browser.json",
		},
	}
}

func validGateEvidence() []GateEvidence {
	return []GateEvidence{
		{
			Name:     "surface release state",
			Status:   "pass",
			Evidence: "scripts/release/surface/release-gate.sh",
		},
		{
			Name:     "renderer backend decision gate",
			Status:   "pass",
			Evidence: "tools/cmd/validate-surface-renderer-report",
		},
		{
			Name:     "claim taxonomy negative fixtures",
			Status:   "pass",
			Evidence: "tools/validators/surfaceprod/report_test.go",
		},
	}
}

func validCaseReports() []CaseReport {
	return []CaseReport{
		caseReport("fake electron/react/css replacement rejected"),
		caseReport("fake cross-platform support rejected"),
		caseReport("fake gpu production claim rejected"),
		caseReport("gpu production without target-host backend reports rejected"),
		caseReport("fake full accessibility parity rejected"),
		caseReport("missing target-host evidence rejected"),
	}
}

func caseReport(name string) CaseReport {
	return CaseReport{Name: name, Kind: "negative", Ran: true, Pass: true}
}
