package surfacemacos

import (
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
	return ("{\n  \"schema\":\"tetra.surface.macos-target.v1\",\n  \"status" +
		"\":\"nonclaim\",\n  \"target\":\"macos-x64\",\n  \"host\":\"li" +
		"nux-x64\",\n  \"support_level\":\"unsupported\",\n  \"evidence" +
		"_kind\":\"nonclaim-boundary\",\n  \"surface_schema\":\"tetra.s" +
		"urface.v1\",\n  \"app_shell_abi\":\"tetra.surface.app-shell.v1" +
		"\",\n  \"production_claim\":false,\n  \"beta_claim\":false,\n " +
		" \"blocked_reason\":\"macOS Surface target-host evidence requi" +
		"res a real macOS x64 host\",\n  \"capabilities\":{\"native_win" +
		"dow\":false,\"native_input\":false,\"clipboard\":false,\"ime\"" +
		":false,\"dpi\":false,\"menu_bar\":false,\"dialogs\":false,\"no" +
		"tifications\":false,\"accessibility_bridge\":false,\"screen_re" +
		"ader_bridge\":false,\"app_shell\":false},\n  \"packaging\":{\"" +
		"scope\":\"nonclaim-boundary\",\"signed\":false,\"notarized\":f" +
		"alse,\"distribution_claim\":false},\n  \"processes\":[{\"name" +
		"\":\"macOS surface target boundary\",\"kind\":\"validator\",\"" +
		"path\":\"tools/cmd/validate-surface-macos-target\",\"ran\":tru" +
		"e,\"pass\":true,\"exit_code\":0}],\n  \"negative_guards\":{\"b" +
		"uild_only_rejected\":true,\"linux_host_synthetic_rejected\":tr" +
		"ue,\"production_without_full_dod_rejected\":true,\"generic_ui_" +
		"runtime_rejected\":true,\"non_notarized_production_rejected\":" +
		"true,\"accessibility_without_screen_reader_bridge_rejected\":t" +
		"rue},\n  \"nonclaims\":[\"macOS Surface production target\",\"" +
		"build-only macOS UI runtime\",\"linux-host synthetic macOS rep" +
		"ort\",\"generic tetra.ui.v1 platform UI runtime\",\"non-notari" +
		"zed production distribution\",\"full accessibility without scr" +
		"een-reader bridge\"],\n  \"cases\":[\n    {\"name\":\"macOS su" +
		"rface target remains unsupported without target-host evidence" +
		"\",\"kind\":\"positive\",\"ran\":true,\"pass\":true},\n    {\"" +
		"name\":\"macOS build-only target rejected as Surface UI runtim" +
		"e\",\"kind\":\"negative\",\"ran\":true,\"pass\":true},\n    {" +
		"\"name\":\"linux-host synthetic macOS report rejected\",\"kind" +
		"\":\"negative\",\"ran\":true,\"pass\":true},\n    {\"name\":\"" +
		"non-notarized production distribution rejected\",\"kind\":\"ne" +
		"gative\",\"ran\":true,\"pass\":true},\n    {\"name\":\"full ac" +
		"cessibility without screen-reader bridge rejected\",\"kind\":" +
		"\"negative\",\"ran\":true,\"pass\":true}\n  ]\n}")
}

func validMacOSBetaTargetHostBoundaryReport() string {
	return ("{\n  \"schema\":\"tetra.surface.macos-target.v1\",\n  \"status" +
		"\":\"beta\",\n  \"target\":\"macos-x64\",\n  \"host\":\"macos-" +
		"x64\",\n  \"support_level\":\"beta-target-host\",\n  \"evidenc" +
		"e_kind\":\"target-host-surface-beta\",\n  \"surface_schema\":" +
		"\"tetra.surface.v1\",\n  \"app_shell_abi\":\"tetra.surface.app" +
		"-shell.v1\",\n  \"production_claim\":false,\n  \"beta_claim\":" +
		"true,\n  \"blocked_reason\":\"\",\n  \"capabilities\":{\"nativ" +
		"e_window\":true,\"native_input\":true,\"clipboard\":true,\"ime" +
		"\":true,\"dpi\":true,\"menu_bar\":true,\"dialogs\":true,\"noti" +
		"fications\":true,\"accessibility_bridge\":true,\"screen_reader" +
		"_bridge\":true,\"app_shell\":true},\n  \"packaging\":{\"scope" +
		"\":\"beta-not-production-distribution\",\"signed\":false,\"not" +
		"arized\":false,\"distribution_claim\":false},\n  \"processes\"" +
		":[{\"name\":\"macOS surface target-host smoke\",\"kind\":\"run" +
		"time\",\"path\":\"surface-macos-target-host-smoke\",\"ran\":tr" +
		"ue,\"pass\":true,\"exit_code\":0}],\n  \"negative_guards\":{\"" +
		"build_only_rejected\":true,\"linux_host_synthetic_rejected\":t" +
		"rue,\"production_without_full_dod_rejected\":true,\"generic_ui" +
		"_runtime_rejected\":true,\"non_notarized_production_rejected\"" +
		":true,\"accessibility_without_screen_reader_bridge_rejected\":" +
		"true},\n  \"nonclaims\":[\"macOS Surface production target\"," +
		"\"build-only macOS UI runtime\",\"linux-host synthetic macOS r" +
		"eport\",\"generic tetra.ui.v1 platform UI runtime\",\"non-nota" +
		"rized production distribution\",\"full accessibility without s" +
		"creen-reader bridge\"],\n  \"cases\":[\n    {\"name\":\"macOS " +
		"beta target-host native window input clipboard ime dpi menu ba" +
		"r shell\",\"kind\":\"positive\",\"ran\":true,\"pass\":true},\n" +
		"    {\"name\":\"macOS build-only target rejected as Surface UI" +
		" runtime\",\"kind\":\"negative\",\"ran\":true,\"pass\":true}," +
		"\n    {\"name\":\"linux-host synthetic macOS report rejected\"" +
		",\"kind\":\"negative\",\"ran\":true,\"pass\":true},\n    {\"na" +
		"me\":\"non-notarized production distribution rejected\",\"kind" +
		"\":\"negative\",\"ran\":true,\"pass\":true},\n    {\"name\":\"" +
		"full accessibility without screen-reader bridge rejected\",\"k" +
		"ind\":\"negative\",\"ran\":true,\"pass\":true}\n  ]\n}")
}
