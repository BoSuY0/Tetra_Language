package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/validators/surfaceprod"
)

func TestValidateSurfaceProdClaimAcceptsValidReportFile(t *testing.T) {
	path := writeSurfaceProdClaimFixture(t, validSurfaceProdClaimReport())
	if err := validateSurfaceProdClaim(path); err != nil {
		t.Fatalf("validateSurfaceProdClaim failed: %v", err)
	}
}

func TestValidateSurfaceProdClaimRejectsBroadElectronOverclaim(t *testing.T) {
	report := validSurfaceProdClaimReport()
	report.Summary = "Surface fully replaces Electron, React, and CSS for all production UI."
	path := writeSurfaceProdClaimFixture(t, report)

	err := validateSurfaceProdClaim(path)
	if err == nil {
		t.Fatalf("expected broad Electron overclaim to fail")
	}
	for _, want := range []string{"electron", "all production ui"} {
		if !strings.Contains(strings.ToLower(err.Error()), want) {
			t.Fatalf("error = %v, want %q", err, want)
		}
	}
}

func writeSurfaceProdClaimFixture(t *testing.T, report surfaceprod.ClaimReport) string {
	t.Helper()
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	path := filepath.Join(t.TempDir(), "surface-prod-claim.json")
	if err := os.WriteFile(path, append(raw, '\n'), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return path
}

func validSurfaceProdClaimReport() surfaceprod.ClaimReport {
	return surfaceprod.ClaimReport{
		Schema:    surfaceprod.SchemaV1,
		Status:    "pass",
		ClaimTier: surfaceprod.ClaimTierProdStableScopedLinuxWebApp,
		Scope:     surfaceprod.ScopeSurfaceProdScopedLinuxWeb,
		Summary: "Scoped Linux/web Surface production claim with explicit Electron, React, " +
			"CSS, GPU, accessibility, and cross-platform nonclaims.",
		Producer: "tools/cmd/validate-surface-prod-claim",
		GitHead:  "0123456789abcdef0123456789abcdef01234567",
		GitDirty: false,
		RuntimeDependencyPolicy: surfaceprod.RuntimeDependencyPolicy{
			Electron:             false,
			ChromiumDesktopShell: false,
			ReactRuntime:         false,
			DOMUI:                false,
			CSSRuntime:           false,
			UserJSAppLogic:       false,
			PlatformWidgets:      false,
		},
		Capabilities: surfaceprod.CapabilityClaims{
			Renderer:                   "software-rgba",
			GPUProduction:              false,
			CrossPlatformDesktopParity: false,
			AccessibilityLevel:         "scoped-platform-bridge-v1",
			FullAccessibilityParity:    false,
		},
		SupportedTargets: []surfaceprod.TargetClaim{
			validTargetClaim("headless", "test-evidence", "surface-headless-release-smoke.json"),
			validTargetClaim("linux-x64", "production", "surface-linux-x64-release-window.json"),
			validTargetClaim("wasm32-web", "production", "surface-wasm32-web-release-browser.json"),
		},
		UnsupportedTargets: []string{"macos-x64", "windows-x64", "wasm32-wasi"},
		NonClaims: []string{
			"not a broad Electron replacement",
			"not cross-platform desktop parity",
			"not GPU production rendering",
			"not full accessibility parity",
			"not a CSS cascade runtime",
		},
		TargetHostEvidence: []surfaceprod.TargetHostEvidence{
			validTargetHostEvidence(
				"linux-x64",
				"linux-x64",
				"target-host",
				true,
				true,
				false,
				"surface-linux-x64-release-window.json",
			),
			validTargetHostEvidence(
				"wasm32-web",
				"chromium-linux",
				"browser-canvas",
				false,
				false,
				true,
				"surface-wasm32-web-release-browser.json",
			),
		},
		GateEvidence: []surfaceprod.GateEvidence{
			validGateEvidence("surface release state", "scripts/release/surface/release-gate.sh"),
			validGateEvidence(
				"renderer backend decision gate",
				"tools/cmd/validate-surface-renderer-report",
			),
			validGateEvidence(
				"claim taxonomy negative fixtures",
				"tools/validators/surfaceprod/report_test.go",
			),
		},
		Cases: []surfaceprod.CaseReport{
			validCaseReport("fake electron/react/css replacement rejected"),
			validCaseReport("fake cross-platform support rejected"),
			validCaseReport("fake gpu production claim rejected"),
			validCaseReport("gpu production without target-host backend reports rejected"),
			validCaseReport("fake full accessibility parity rejected"),
			validCaseReport("missing target-host evidence rejected"),
		},
	}
}

func validTargetClaim(target string, supportLevel string, artifact string) surfaceprod.TargetClaim {
	return surfaceprod.TargetClaim{
		Target:       target,
		SupportLevel: supportLevel,
		Evidence:     filepath.Join("reports/surface-release-v1", artifact),
	}
}

func validTargetHostEvidence(
	target string,
	host string,
	level string,
	realWindow bool,
	nativeInput bool,
	browserCanvas bool,
	artifact string,
) surfaceprod.TargetHostEvidence {
	return surfaceprod.TargetHostEvidence{
		Target:        target,
		Host:          host,
		Level:         level,
		RealWindow:    realWindow,
		NativeInput:   nativeInput,
		BrowserCanvas: browserCanvas,
		SameCommit:    true,
		Report:        filepath.Join("reports/surface-release-v1", artifact),
	}
}

func validGateEvidence(name string, evidence string) surfaceprod.GateEvidence {
	return surfaceprod.GateEvidence{Name: name, Status: "pass", Evidence: evidence}
}

func validCaseReport(name string) surfaceprod.CaseReport {
	return surfaceprod.CaseReport{Name: name, Kind: "negative", Ran: true, Pass: true}
}
