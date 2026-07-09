package surfacewindows

import (
	"strings"
	"testing"
)

func TestValidateReportAcceptsWindowsNonClaimBoundary(t *testing.T) {
	raw := []byte(validWindowsNonClaimBoundaryReport())
	if err := ValidateReport(raw); err != nil {
		t.Fatalf("ValidateReport failed: %v\n%s", err, raw)
	}
}

func TestValidateReportAcceptsWindowsBetaTargetHostBoundary(t *testing.T) {
	raw := []byte(validWindowsBetaTargetHostBoundaryReport())
	if err := ValidateReport(raw); err != nil {
		t.Fatalf("ValidateReport failed: %v\n%s", err, raw)
	}
}

func TestValidateReportRejectsWindowsProductionWithoutFullTargetHostDoD(t *testing.T) {
	raw := strings.Replace(validWindowsBetaTargetHostBoundaryReport(),
		`"support_level":"beta-target-host"`,
		`"support_level":"production"`,
		1)
	raw = strings.Replace(raw, `"production_claim":false`, `"production_claim":true`, 1)
	err := ValidateReport([]byte(raw))
	requireIssue(t, err, "production")
}

func TestValidateReportRejectsBuildOnlyWindowsRuntimeEvidence(t *testing.T) {
	raw := strings.Replace(validWindowsBetaTargetHostBoundaryReport(),
		`"evidence_kind":"target-host-surface-beta"`,
		`"evidence_kind":"build-only"`,
		1)
	err := ValidateReport([]byte(raw))
	requireIssue(t, err, "build-only")
}

func TestValidateReportRejectsLinuxHostSyntheticWindowsTargetHostEvidence(
	t *testing.T,
) {
	raw := strings.Replace(validWindowsBetaTargetHostBoundaryReport(),
		`"host":"windows-x64"`,
		`"host":"linux-x64"`,
		1)
	err := ValidateReport([]byte(raw))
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

func validWindowsNonClaimBoundaryReport() string {
	return ("{\n  \"schema\":\"tetra.surface.windows-target.v1\",\n  \"stat" +
		"us\":\"nonclaim\",\n  \"target\":\"windows-x64\",\n  \"host\":" +
		"\"linux-x64\",\n  \"support_level\":\"unsupported\",\n  \"evid" +
		"ence_kind\":\"nonclaim-boundary\",\n  \"surface_schema\":\"tet" +
		"ra.surface.v1\",\n  \"app_shell_abi\":\"tetra.surface.app-shel" +
		"l.v1\",\n  \"production_claim\":false,\n  \"beta_claim\":false" +
		",\n  \"blocked_reason\":\"Windows Surface target-host evidence" +
		" requires a real Windows x64 host\",\n  \"capabilities\":{\"na" +
		"tive_window\":false,\"native_input\":false,\"clipboard\":false" +
		",\"ime\":false,\"dpi\":false,\"menus\":false,\"dialogs\":false" +
		",\"notifications\":false,\"accessibility_bridge\":false,\"app_" +
		"shell\":false},\n  \"processes\":[{\"name\":\"windows surface " +
		"target boundary\",\"kind\":\"validator\",\"path\":\"tools/cmd/" +
		"validate-surface-windows-target\",\"ran\":true,\"pass\":true," +
		"\"exit_code\":0}],\n  \"negative_guards\":{\"build_only_reject" +
		"ed\":true,\"linux_host_synthetic_rejected\":true,\"production_" +
		"without_full_dod_rejected\":true,\"generic_ui_runtime_rejected" +
		"\":true},\n  \"nonclaims\":[\"Windows Surface production targe" +
		"t\",\"build-only Windows UI runtime\",\"linux-host synthetic W" +
		"indows report\",\"generic tetra.ui.v1 platform UI runtime\"]," +
		"\n  \"cases\":[\n    {\"name\":\"windows surface target remain" +
		"s unsupported without target-host evidence\",\"kind\":\"positi" +
		"ve\",\"ran\":true,\"pass\":true},\n    {\"name\":\"windows bui" +
		"ld-only target rejected as Surface UI runtime\",\"kind\":\"neg" +
		"ative\",\"ran\":true,\"pass\":true},\n    {\"name\":\"linux-ho" +
		"st synthetic Windows report rejected\",\"kind\":\"negative\"," +
		"\"ran\":true,\"pass\":true}\n  ]\n}")
}

func validWindowsBetaTargetHostBoundaryReport() string {
	return ("{\n  \"schema\":\"tetra.surface.windows-target.v1\",\n  \"stat" +
		"us\":\"beta\",\n  \"target\":\"windows-x64\",\n  \"host\":\"wi" +
		"ndows-x64\",\n  \"support_level\":\"beta-target-host\",\n  \"e" +
		"vidence_kind\":\"target-host-surface-beta\",\n  \"surface_sche" +
		"ma\":\"tetra.surface.v1\",\n  \"app_shell_abi\":\"tetra.surfac" +
		"e.app-shell.v1\",\n  \"production_claim\":false,\n  \"beta_cla" +
		"im\":true,\n  \"blocked_reason\":\"\",\n  \"capabilities\":{\"" +
		"native_window\":true,\"native_input\":true,\"clipboard\":true," +
		"\"ime\":true,\"dpi\":true,\"menus\":true,\"dialogs\":true,\"no" +
		"tifications\":true,\"accessibility_bridge\":true,\"app_shell\"" +
		":true},\n  \"processes\":[{\"name\":\"windows surface target-h" +
		"ost smoke\",\"kind\":\"runtime\",\"path\":\"surface-windows-ta" +
		"rget-host-smoke.exe\",\"ran\":true,\"pass\":true,\"exit_code\"" +
		":0}],\n  \"negative_guards\":{\"build_only_rejected\":true,\"l" +
		"inux_host_synthetic_rejected\":true,\"production_without_full_" +
		"dod_rejected\":true,\"generic_ui_runtime_rejected\":true},\n  " +
		"\"nonclaims\":[\"Windows Surface production target\",\"build-o" +
		"nly Windows UI runtime\",\"linux-host synthetic Windows report" +
		"\",\"generic tetra.ui.v1 platform UI runtime\"],\n  \"cases\":" +
		"[\n    {\"name\":\"windows beta target-host native window inpu" +
		"t clipboard ime dpi shell\",\"kind\":\"positive\",\"ran\":true" +
		",\"pass\":true},\n    {\"name\":\"windows build-only target re" +
		"jected as Surface UI runtime\",\"kind\":\"negative\",\"ran\":t" +
		"rue,\"pass\":true},\n    {\"name\":\"linux-host synthetic Wind" +
		"ows report rejected\",\"kind\":\"negative\",\"ran\":true,\"pas" +
		"s\":true}\n  ]\n}")
}
