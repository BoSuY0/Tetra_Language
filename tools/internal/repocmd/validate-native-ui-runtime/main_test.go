package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateNativeUIRuntimeReportAcceptsExecutableEvidence(t *testing.T) {
	reportPath := filepath.Join(t.TempDir(), "native-ui.json")
	if err := os.WriteFile(reportPath, validNativeUIRuntimeReportJSON(), 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	if err := validateNativeUIRuntimeReport(reportPath); err != nil {
		t.Fatalf("validateNativeUIRuntimeReport failed: %v", err)
	}
}

func TestValidateNativeUIRuntimeReportRejectsSidecarOnlyEvidence(t *testing.T) {
	reportPath := filepath.Join(t.TempDir(), "native-ui.json")
	raw := []byte(
		("{\"schema\":\"tetra.ui.native-shell.v1\",\"ui_schema\":\"tetra" +
			".ui.v0.4.0\",\"runtime\":\"native shell command dispatch\"}"),
	)
	if err := os.WriteFile(reportPath, raw, 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	err := validateNativeUIRuntimeReport(reportPath)
	if err == nil {
		t.Fatalf("expected sidecar-only report to fail")
	}
	if !strings.Contains(err.Error(), "tetra.ui.native-runtime.v1") {
		t.Fatalf("error = %v, want native-runtime schema rejection", err)
	}
}

func validNativeUIRuntimeReportJSON() []byte {
	return []byte(("{\n  \"schema\": \"tetra.ui.native-runtime.v1\",\n  \"status\"" +
		": \"pass\",\n  \"target\": \"linux-x64\",\n  \"host\": \"linux" +
		"-x64\",\n  \"runtime\": \"native-ui-linux-x64\",\n  \"ui_schem" +
		"a\": \"tetra.ui.v0.4.0\",\n  \"source\": \"examples/apps/ui/ui_nati" +
		"ve_shell_smoke.tetra\",\n  \"processes\": [\n    {\"name\":\"t" +
		"etra build\",\"kind\":\"build\",\"path\":\"/tmp/tetra\",\"ran" +
		"\":true,\"pass\":true,\"exit_code\":0},\n    {\"name\":\"nativ" +
		"e app\",\"kind\":\"app\",\"path\":\"/tmp/ui-native\",\"ran\":t" +
		"rue,\"pass\":true,\"exit_code\":0},\n    {\"name\":\"native ui" +
		" runtime\",\"kind\":\"runtime\",\"path\":\"tools/cmd/native-ui" +
		"-runtime-smoke\",\"ran\":true,\"pass\":true,\"exit_code\":0}\n" +
		"  ],\n  \"widgets\": [\n    {\"id\":\"ShellView\",\"kind\":\"v" +
		"iew\",\"parent\":\"\",\"enabled\":true,\"visible\":true,\"boun" +
		"ds\":{\"x\":0,\"y\":0,\"width\":320,\"height\":96}},\n    {\"i" +
		"d\":\"ShellView.toggles\",\"kind\":\"value\",\"parent\":\"Shel" +
		"lView\",\"binding\":\"toggles\",\"value\":\"0\",\"enabled\":tr" +
		"ue,\"visible\":true,\"bounds\":{\"x\":8,\"y\":8,\"width\":304," +
		"\"height\":24}},\n    {\"id\":\"ShellView.submit\",\"kind\":\"" +
		"action\",\"parent\":\"ShellView\",\"event\":\"submit\",\"comma" +
		"nd\":\"toggle\",\"enabled\":true,\"visible\":true,\"bounds\":{" +
		"\"x\":8,\"y\":40,\"width\":304,\"height\":24}}\n  ],\n  \"even" +
		"ts\": [\n    {\"order\":1,\"widget_id\":\"ShellView.submit\"," +
		"\"event\":\"click\",\"command\":\"toggle\",\"pass\":true,\"bef" +
		"ore_state\":{\"ShellState.toggles\":\"0\"},\"after_state\":{\"" +
		"ShellState.toggles\":\"1\"},\"operations\":[{\"kind\":\"state_" +
		"add\",\"target\":\"state.toggles\",\"value\":\"1\",\"state_fie" +
		"ld\":\"toggles\",\"state_value\":\"1\"}],\"widget_updates\":[{" +
		"\"id\":\"ShellView.toggles\",\"before\":\"0\",\"after\":\"1\"}" +
		"]},\n    {\"order\":2,\"widget_id\":\"ShellView.submit\",\"eve" +
		"nt\":\"click\",\"command\":\"toggle\",\"pass\":true,\"before_s" +
		"tate\":{\"ShellState.toggles\":\"1\"},\"after_state\":{\"Shell" +
		"State.toggles\":\"2\"},\"operations\":[{\"kind\":\"state_add\"" +
		",\"target\":\"state.toggles\",\"value\":\"1\",\"state_field\":" +
		"\"toggles\",\"state_value\":\"2\"}],\"widget_updates\":[{\"id" +
		"\":\"ShellView.toggles\",\"before\":\"1\",\"after\":\"2\"}]}\n" +
		"  ],\n  \"cases\": [\n    {\"name\":\"load widget tree\",\"ran" +
		"\":true,\"pass\":true},\n    {\"name\":\"dispatch click comman" +
		"d\",\"ran\":true,\"pass\":true},\n    {\"name\":\"propagate st" +
		"ate update\",\"ran\":true,\"pass\":true},\n    {\"name\":\"dis" +
		"patch multiple ordered events\",\"ran\":true,\"pass\":true},\n" +
		"    {\"name\":\"reject invalid widget id\",\"ran\":true,\"pass" +
		"\":true,\"expected_error\":\"unknown widget\"},\n    {\"name\"" +
		":\"reject malformed metadata\",\"ran\":true,\"pass\":true,\"ex" +
		"pected_error\":\"malformed metadata\"},\n    {\"name\":\"rejec" +
		"t unsupported event kind\",\"ran\":true,\"pass\":true,\"expect" +
		"ed_error\":\"unsupported event\"},\n    {\"name\":\"reject com" +
		"mand failure\",\"ran\":true,\"pass\":true,\"expected_error\":" +
		"\"unknown command\"},\n    {\"name\":\"close runtime\",\"ran\"" +
		":true,\"pass\":true}\n  ]\n}"))
}
