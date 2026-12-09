package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateCrossPlatformUIRuntimeAcceptsAllPlatforms(t *testing.T) {
	dir := t.TempDir()
	inputs := writeCrossPlatformReports(t, dir)

	if err := validateCrossPlatformUIRuntime(inputs); err != nil {
		t.Fatalf("validateCrossPlatformUIRuntime: %v", err)
	}
}

func TestValidateCrossPlatformUIRuntimeRejectsBlockedTargetReport(t *testing.T) {
	dir := t.TempDir()
	inputs := writeCrossPlatformReports(t, dir)
	blockedWindows := strings.Replace(
		validPlatformUIReport("windows-x64"),
		`"status":"pass"`,
		`"status":"blocked"`,
		1,
	)
	blockedWindows = strings.Replace(
		blockedWindows,
		`"host":"windows-x64"`,
		`"host":"linux-x64"`,
		1,
	)
	writeFile(t, inputs.Windows, blockedWindows)

	err := validateCrossPlatformUIRuntime(inputs)
	if err == nil {
		t.Fatal("expected blocked Windows report to fail")
	}
	for _, want := range []string{"windows", "status", "host"} {
		if !strings.Contains(strings.ToLower(err.Error()), want) {
			t.Fatalf("error missing %q: %v", want, err)
		}
	}
}

func TestValidateCrossPlatformUIRuntimeRejectsStaleTargetHostReport(t *testing.T) {
	dir := t.TempDir()
	inputs := writeCrossPlatformReports(t, dir)
	staleWindows := strings.Replace(
		validPlatformUIReport("windows-x64"),
		`"git_head":"abcdef1234567890"`,
		`"git_head":"stale123"`,
		1,
	)
	writeFile(t, inputs.Windows, staleWindows)

	err := validateCrossPlatformUIRuntimeWithOptions(inputs, validationOptions{
		ExpectedVersion: "v0.4.0",
		ExpectedGitHead: "abcdef1234567890",
	})
	if err == nil {
		t.Fatal("expected stale Windows report to fail")
	}
	for _, want := range []string{"windows", "git_head"} {
		if !strings.Contains(strings.ToLower(err.Error()), want) {
			t.Fatalf("error missing %q: %v", want, err)
		}
	}
}

func writeCrossPlatformReports(t *testing.T, dir string) crossPlatformInputs {
	t.Helper()
	inputs := crossPlatformInputs{
		Linux:   filepath.Join(dir, "linux.json"),
		Windows: filepath.Join(dir, "windows.json"),
		MacOS:   filepath.Join(dir, "macos.json"),
		Web:     filepath.Join(dir, "web.json"),
	}
	writeFile(
		t,
		inputs.Linux,
		("{\"schema\":\"tetra.ui.desktop-runtime.v1\",\"status\":\"pass" +
			"\",\"target\":\"linux-x64\",\"runtime\":\"desktop-ui-linux-x64" +
			"\",\"ui_schema\":\"tetra.ui.v1\"}"),
	)
	writeFile(t, inputs.Windows, validPlatformUIReport("windows-x64"))
	writeFile(t, inputs.MacOS, validPlatformUIReport("macos-x64"))
	writeFile(
		t,
		inputs.Web,
		("{\"schema\":\"tetra.web-ui-smoke.v1alpha1\",\"status\":\"pass" +
			"\",\"target\":\"wasm32-web\",\"ui_schema\":\"tetra.ui.v1\",\"u" +
			"i_bundle_path\":\"web-smoke.ui.json\",\"ui_module_path\":\"web" +
			"-smoke.ui.web.mjs\",\"dom_snapshot\":\"web-smoke.dom.html\",\"" +
			"runtime_trace\":\"window-mount:ok;root-mount:ok;layout:ok;text" +
			":ok;button:ok;input:ok;list:ok;panel:ok;focus:ok;input-event:o" +
			"k;change:ok;select:ok;click:ok;timer:ok;async-command:ok;redra" +
			"w-update:ok;error-recovery:ok;ui-event-dispatch:web-command-di" +
			"spatch\"}"),
	)
	return inputs
}

func writeFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func validPlatformUIReport(target string) string {
	return ("{\"schema\":\"tetra.ui.platform-runtime.v1\",\"status\":\"pass" +
		"\",\"version\":\"v0.4.0\",\"git_head\":\"abcdef1234567890\",\"" +
		"target\":\"") + target + `","host":"` + target + ("\",\"runtime\":\"platf" +
		"orm-ui-") + target + ((("\",\"runtime_trace\":" +
		"\"platform-proces") +
		"s-spawn:ok;platform-wind") +
		"ow-api:ok;platform-widget-tree:ok;platform-event-dispatch:ok;p" +
		"latform-timer:ok;platform-redraw:ok;window-create:ok;window-sh" +
		"ow:ok;widget-tree-load:ok;layout-measure:ok;layout-place:ok;ev" +
		"ent-loop-start:ok;focus-dispatch:ok;input-dispatch:ok;select-d" +
		"ispatch:ok;click-dispatch:ok;state-update:ok;async-command:ok;" +
		"timer-tick:ok;redraw:ok;error-recovery:ok;window-close:ok\",\"" +
		"ui_schema\":\"tetra.ui.v1\",\"source\":\"tools/cmd/platform-ui" +
		"-runtime-smoke\",\"runner\":\"target-host-runtime-child\",\"pr" +
		"ocesses\":[{\"name\":\"build\",\"kind\":\"build\",\"path\":\"g" +
		"o build ./tools/internal/repocmd/platform-ui-runtime-smoke\",\"ran\":true," +
		"\"pass\":true,\"exit_code\":0},{\"name\":\"app\",\"kind\":\"ap" +
		"p\",\"path\":\"platform-ui-runtime-smoke --child-runtime --tar" +
		"get ") + target + ("\",\"ran\":true,\"pass\":true,\"exit_code\":0},{\"name\":\"run" +
		"time\",\"kind\":\"runtime\",\"path\":\"child-runtime event loo" +
		"p\",\"ran\":true,\"pass\":true,\"exit_code\":0},{\"name\":\"st" +
		"ress\",\"kind\":\"stress\",\"path\":\"child-runtime stress swe" +
		"ep\",\"ran\":true,\"pass\":true,\"exit_code\":0}],\"widgets\":" +
		"[{\"id\":\"AppWindow\",\"kind\":\"window\",\"enabled\":true,\"" +
		"visible\":true,\"bounds\":{\"width\":640,\"height\":480}},{\"i" +
		"d\":\"RootPanel\",\"kind\":\"panel\",\"enabled\":true,\"visibl" +
		"e\":true,\"bounds\":{\"width\":624,\"height\":464}},{\"id\":\"" +
		"TitleText\",\"kind\":\"text\",\"enabled\":true,\"visible\":tru" +
		"e,\"bounds\":{\"width\":608,\"height\":32}},{\"id\":\"NameInpu" +
		"t\",\"kind\":\"input\",\"enabled\":true,\"visible\":true,\"bou" +
		"nds\":{\"width\":608,\"height\":32}},{\"id\":\"ItemList\",\"ki" +
		"nd\":\"list\",\"enabled\":true,\"visible\":true,\"bounds\":{\"" +
		"width\":608,\"height\":240}},{\"id\":\"SaveButton\",\"kind\":" +
		"\"button\",\"enabled\":true,\"visible\":true,\"bounds\":{\"wid" +
		"th\":200,\"height\":44}}],\"events\":[{\"order\":1,\"widget_id" +
		"\":\"NameInput\",\"event\":\"focus\",\"command\":\"focusName\"" +
		",\"pass\":true,\"before_state\":{\"focused\":\"none\"},\"after" +
		"_state\":{\"focused\":\"NameInput\"},\"operations\":[{\"kind\"" +
		":\"focus\"}],\"widget_updates\":[{\"id\":\"NameInput\",\"befor" +
		"e\":\"blurred\",\"after\":\"focused\"}]},{\"order\":2,\"widget" +
		"_id\":\"NameInput\",\"event\":\"input\",\"command\":\"setName" +
		"\",\"pass\":true,\"before_state\":{\"name\":\"tetra\"},\"after" +
		"_state\":{\"name\":\"tetra-ui\"},\"operations\":[{\"kind\":\"s" +
		"tate_set\"}],\"widget_updates\":[{\"id\":\"NameInput\",\"befor" +
		"e\":\"tetra\",\"after\":\"tetra-ui\"}]},{\"order\":3,\"widget_" +
		"id\":\"ItemList\",\"event\":\"select\",\"command\":\"selectIte" +
		"m\",\"pass\":true,\"before_state\":{\"selected\":\"item-1\"}," +
		"\"after_state\":{\"selected\":\"item-2\"},\"operations\":[{\"k" +
		"ind\":\"state_set\"}],\"widget_updates\":[{\"id\":\"ItemList\"" +
		",\"before\":\"item-1\",\"after\":\"item-2\"}]},{\"order\":4,\"" +
		"widget_id\":\"SaveButton\",\"event\":\"click\",\"command\":\"s" +
		"aveAsync\",\"pass\":true,\"before_state\":{\"saved\":\"false\"" +
		"},\"after_state\":{\"saved\":\"true\"},\"operations\":[{\"kind" +
		"\":\"async_command\"},{\"kind\":\"redraw\"}],\"widget_updates" +
		"\":[{\"id\":\"TitleText\",\"before\":\"Editing\",\"after\":\"S" +
		"aved\"}]},{\"order\":5,\"widget_id\":\"AppWindow\",\"event\":" +
		"\"tick\",\"command\":\"timerTick\",\"pass\":true,\"before_stat" +
		"e\":{\"dirty\":\"true\"},\"after_state\":{\"dirty\":\"false\"}" +
		",\"operations\":[{\"kind\":\"timer_tick\"},{\"kind\":\"redraw" +
		"\"}],\"widget_updates\":[{\"id\":\"TitleText\",\"before\":\"Sa" +
		"ved\",\"after\":\"Saved after timer\"}]}],\"cases\":[{\"name\"" +
		":\"window lifecycle\",\"kind\":\"positive\",\"ran\":true,\"pas" +
		"s\":true},{\"name\":\"layout measure and place\",\"kind\":\"po" +
		"sitive\",\"ran\":true,\"pass\":true},{\"name\":\"widget tree l" +
		"oad\",\"kind\":\"positive\",\"ran\":true,\"pass\":true},{\"nam" +
		"e\":\"event loop dispatch\",\"kind\":\"positive\",\"ran\":true" +
		",\"pass\":true},{\"name\":\"state binding update\",\"kind\":\"" +
		"positive\",\"ran\":true,\"pass\":true},{\"name\":\"redraw upda" +
		"te lifecycle\",\"kind\":\"positive\",\"ran\":true,\"pass\":tru" +
		"e},{\"name\":\"async UI command completion\",\"kind\":\"positi" +
		"ve\",\"ran\":true,\"pass\":true},{\"name\":\"timer scheduled r" +
		"edraw\",\"kind\":\"positive\",\"ran\":true,\"pass\":true},{\"n" +
		"ame\":\"invalid widget diagnostic\",\"kind\":\"negative\",\"ra" +
		"n\":true,\"pass\":true,\"expected_error\":\"unknown widget\"}," +
		"{\"name\":\"command failure recovery\",\"kind\":\"negative\"," +
		"\"ran\":true,\"pass\":true,\"expected_error\":\"unknown comman" +
		"d\"},{\"name\":\"crash error handling\",\"kind\":\"negative\"," +
		"\"ran\":true,\"pass\":true,\"expected_error\":\"runtime panic " +
		"recovered\"}],\"audit\":[{\"requirement\":\"real platform runt" +
		"ime evidence\",\"artifact\":\"target-host-runtime child proces" +
		"s\",\"evidence\":\"target-host child process executed runtime " +
		"loop, widgets, events, cases executed\",\"result\":\"pass\"},{" +
		"\"requirement\":\"reject runtime-less evidence\",\"artifact\":" +
		"\"tools/validators/platformui\",\"evidence\":\"validator rejec" +
		"ts runtime-less evidence\",\"result\":\"pass\"}]}")
}
