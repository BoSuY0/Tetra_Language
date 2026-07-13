package surfaceprod

import (
	"strings"
	"testing"
)

func TestValidateClaimAcceptsScopedLinuxWebProductionClaim(t *testing.T) {
	raw := []byte(validSurfaceProdClaim())
	if err := ValidateClaim(raw); err != nil {
		t.Fatalf("ValidateClaim failed: %v\n%s", err, raw)
	}
}

func TestValidateClaimRejectsFakeElectronReactCSSReplacement(t *testing.T) {
	raw := strings.Replace(
		validSurfaceProdClaim(),
		("\"summary\":\"Scoped Linux/web Surface production claim with e" +
			"xplicit Electron, React, CSS, GPU, accessibility, and cross-pl" +
			"atform nonclaims.\""),
		`"summary":"Surface fully replaces Electron, React, and CSS for all production UI."`,
		1,
	)
	err := ValidateClaim([]byte(raw))
	requireIssue(t, err, "electron")
	requireIssue(t, err, "all production ui")
}

func TestValidateClaimRejectsFakeCrossPlatformSupport(t *testing.T) {
	raw := strings.Replace(
		validSurfaceProdClaim(),
		("{\"target\":\"wasm32-web\",\"support_level\":\"production\",\"" +
			"evidence\":\"reports/surface-release-v1/surface-wasm32-web-rel" +
			"ease-browser.json\"}"),
		("{\"target\":\"wasm32-web\",\"support_level\":\"production\",\"" +
			"evidence\":\"reports/surface-release-v1/surface-wasm32-web-rel" +
			"ease-browser.json\"},\n    {\"target\":\"windows-x64\",\"suppo" +
			"rt_level\":\"production\",\"evidence\":\"docs-only planned Win" +
			"dows support\"}"),
		1,
	)
	err := ValidateClaim([]byte(raw))
	requireIssue(t, err, "windows-x64")
	requireIssue(t, err, "unsupported")
}

func TestValidateClaimRejectsFakeGPUProductionClaim(t *testing.T) {
	raw := strings.Replace(validSurfaceProdClaim(),
		`"gpu_production":false`,
		`"gpu_production":true`,
		1)
	err := ValidateClaim([]byte(raw))
	requireIssue(t, err, "gpu")
}

func TestValidateClaimRejectsFakeFullAccessibilityClaim(t *testing.T) {
	raw := strings.Replace(validSurfaceProdClaim(),
		`"full_accessibility_parity":false`,
		`"full_accessibility_parity":true`,
		1)
	err := ValidateClaim([]byte(raw))
	requireIssue(t, err, "accessibility")
}

func TestValidateClaimRejectsMissingTargetHostEvidence(t *testing.T) {
	raw := strings.Replace(validSurfaceProdClaim(),
		("  \"target_host_evidence\":[\n    {\"target\":\"linux-x64\",\"" +
			"host\":\"linux-x64\",\"level\":\"target-host\",\"real_window\"" +
			":true,\"native_input\":true,\"browser_canvas\":false,\"same_co" +
			"mmit\":true,\"report\":\"reports/surface-release-v1/surface-li" +
			"nux-x64-release-window.json\"},\n    {\"target\":\"wasm32-web" +
			"\",\"host\":\"chromium-linux\",\"level\":\"browser-canvas\",\"" +
			"real_window\":false,\"native_input\":false,\"browser_canvas\":" +
			"true,\"same_commit\":true,\"report\":\"reports/surface-release" +
			"-v1/surface-wasm32-web-release-browser.json\"}\n  ],\n"),
		`  "target_host_evidence":[],
`,
		1)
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
	return ("{\n  \"schema\":\"tetra.surface.prod-claim.v1\",\n  \"status\"" +
		":\"pass\",\n  \"claim_tier\":\"PROD_STABLE_SCOPED_LINUX_WEB_AP" +
		"P_UI\",\n  \"scope\":\"surface-prod-scoped-linux-web\",\n  \"s" +
		"ummary\":\"Scoped Linux/web Surface production claim with expl" +
		"icit Electron, React, CSS, GPU, accessibility, and cross-platf" +
		"orm nonclaims.\",\n  \"producer\":\"tools/cmd/validate-surface" +
		"-prod-claim\",\n  \"git_head\":\"0123456789abcdef0123456789abc" +
		"def01234567\",\n  \"git_dirty\":false,\n  \"runtime_dependency" +
		"_policy\":{\n    \"electron\":false,\n    \"chromium_desktop_s" +
		"hell\":false,\n    \"react_runtime\":false,\n    \"dom_ui\":fa" +
		"lse,\n    \"css_runtime\":false,\n    \"user_js_app_logic\":fa" +
		"lse,\n    \"platform_widgets\":false\n  },\n  \"capabilities\"" +
		":{\n    \"renderer\":\"software-rgba\",\n    \"gpu_production" +
		"\":false,\n    \"cross_platform_desktop_parity\":false,\n    " +
		"\"accessibility_level\":\"scoped-platform-bridge-v1\",\n    \"" +
		"full_accessibility_parity\":false\n  },\n  \"supported_targets" +
		"\":[\n    {\"target\":\"headless\",\"support_level\":\"test-ev" +
		"idence\",\"evidence\":\"reports/surface-release-v1/surface-hea" +
		"dless-release-smoke.json\"},\n    {\"target\":\"linux-x64\",\"" +
		"support_level\":\"production\",\"evidence\":\"reports/surface-" +
		"release-v1/surface-linux-x64-release-window.json\"},\n    {\"t" +
		"arget\":\"wasm32-web\",\"support_level\":\"production\",\"evid" +
		"ence\":\"reports/surface-release-v1/surface-wasm32-web-release" +
		"-browser.json\"}\n  ],\n  \"unsupported_targets\":[\"macos-x64" +
		"\",\"windows-x64\",\"wasm32-wasi\"],\n  \"nonclaims\":[\n    " +
		"\"not a broad Electron replacement\",\n    \"not cross-platfor" +
		"m desktop parity\",\n    \"not GPU production rendering\",\n  " +
		"  \"not full accessibility parity\",\n    \"not a CSS cascade " +
		"runtime\"\n  ],\n  \"target_host_evidence\":[\n    {\"target\"" +
		":\"linux-x64\",\"host\":\"linux-x64\",\"level\":\"target-host" +
		"\",\"real_window\":true,\"native_input\":true,\"browser_canvas" +
		"\":false,\"same_commit\":true,\"report\":\"reports/surface-rel" +
		"ease-v1/surface-linux-x64-release-window.json\"},\n    {\"targ" +
		"et\":\"wasm32-web\",\"host\":\"chromium-linux\",\"level\":\"br" +
		"owser-canvas\",\"real_window\":false,\"native_input\":false,\"" +
		"browser_canvas\":true,\"same_commit\":true,\"report\":\"report" +
		"s/surface-release-v1/surface-wasm32-web-release-browser.json\"" +
		"}\n  ],\n  \"gate_evidence\":[\n    {\"name\":\"surface releas" +
		"e state\",\"status\":\"pass\",\"evidence\":\"scripts/release/s" +
		"urface/release-gate.sh\"},\n    {\"name\":\"renderer backend d" +
		"ecision gate\",\"status\":\"pass\",\"evidence\":\"tools/cmd/va" +
		"lidate-surface-renderer-report\"},\n    {\"name\":\"claim taxo" +
		"nomy negative fixtures\",\"status\":\"pass\",\"evidence\":\"to" +
		"ols/validators/surfaceprod/report_test.go\"}\n  ],\n  \"cases" +
		"\":[\n    {\"name\":\"fake electron/react/css replacement reje" +
		"cted\",\"kind\":\"negative\",\"ran\":true,\"pass\":true},\n   " +
		" {\"name\":\"fake cross-platform support rejected\",\"kind\":" +
		"\"negative\",\"ran\":true,\"pass\":true},\n    {\"name\":\"fak" +
		"e gpu production claim rejected\",\"kind\":\"negative\",\"ran" +
		"\":true,\"pass\":true},\n    {\"name\":\"gpu production withou" +
		"t target-host backend reports rejected\",\"kind\":\"negative\"" +
		",\"ran\":true,\"pass\":true},\n    {\"name\":\"fake full acces" +
		"sibility parity rejected\",\"kind\":\"negative\",\"ran\":true," +
		"\"pass\":true},\n    {\"name\":\"missing target-host evidence " +
		"rejected\",\"kind\":\"negative\",\"ran\":true,\"pass\":true}\n" +
		"  ]\n}\n")
}
