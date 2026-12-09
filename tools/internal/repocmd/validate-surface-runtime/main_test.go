package command

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/validators/surface"
)

func TestValidateSurfaceRuntimeReportAcceptsHeadlessEvidence(t *testing.T) {
	dir := t.TempDir()
	artifactDir := surfaceArtifactFixtureDir(t, dir)
	artifactPath, artifactSHA, artifactSize := writeSurfaceArtifactFixture(
		t,
		artifactDir,
	)
	tracePath, traceSHA, traceSize := writeSurfaceTraceFixture(t, artifactDir)
	reportPath := filepath.Join(dir, "surface-headless.json")
	if err := os.WriteFile(

		reportPath,

		validSurfaceRuntimeReportJSON(
			artifactPath,
			artifactSHA,
			artifactSize,
			tracePath,
			traceSHA,
			traceSize,
		),

		0o644,
	); err != nil {
		t.Fatalf("write report: %v", err)
	}
	if err := validateSurfaceRuntimeReport(reportPath); err != nil {
		t.Fatalf("validateSurfaceRuntimeReport failed: %v", err)
	}
}

func TestValidateSurfaceRuntimeReportAcceptsProductionTextInputSchema(t *testing.T) {
	dir := t.TempDir()
	reportPath := filepath.Join(dir, "surface-text-input.json")
	raw := []byte(("{\n  \"schema\": \"tetra.surface.text-input.v1\",\n  \"target" +
		"\": \"headless\",\n  \"source\": \"examples/apps/surface/release/su" +
		"rface_release_text_input.tetra\",\n  \"level\": \"production-t" +
		"ext-input-v1\",\n  \"experimental\": false,\n  \"production_cl" +
		"aim\": true,\n  \"storage\": \"owned-utf8-byte-buffer\",\n  \"" +
		"utf8_validation\": true,\n  \"invalid_utf8_rejected\": true,\n" +
		"  \"caret\": true,\n  \"selection\": true,\n  \"selection_clip" +
		"board_transfer\": true,\n  \"multiline\": true,\n  \"backspace" +
		"\": true,\n  \"delete\": true,\n  \"home_end\": true,\n  \"arr" +
		"ow_left_right\": true,\n  \"composition_events\": true,\n  \"c" +
		"omposition_commit\": true,\n  \"composition_cancel\": true,\n " +
		" \"clipboard_read\": true,\n  \"clipboard_write\": true,\n  \"" +
		"clipboard_host_abi\": true,\n  \"clipboard_owned_copy\": true," +
		"\n  \"target_host_composition_trace\": true,\n  \"composition_" +
		"trace\": {\"start\":true,\"update\":true,\"commit\":true,\"can" +
		"cel\":true},\n  \"text_shaping_plan\": {\"quality_level\":\"sc" +
		"oped-text-shaping-plan-v1\",\"fallback_fonts\":true,\"grapheme" +
		"_boundaries\":\"byte-offset-codepoint-v1\",\"line_breaking\":" +
		"\"newline-storage-plus-wrap-plan-v1\",\"bidi\":\"nonclaim-full" +
		"-bidi-v1\",\"rich_text\":\"nonclaim-rich-text-editor-v1\"},\n " +
		" \"reference_traces\": [\n    {\"source\":\"examples/apps/surface/m" +
		"orph_core/surface_morph_settings.tetra\",\"trace\":\"settings " +
		"text field trace\",\"focus\":true,\"selection\":true,\"clipboa" +
		"rd\":true,\"composition\":true,\"multiline\":true,\"pass\":tru" +
		"e},\n    {\"source\":\"examples/apps/surface/morph_core/surface_mor" +
		"ph_editor_shell.tetra\",\"trace\":\"editor shell text area tra" +
		"ce\",\"focus\":true,\"selection\":true,\"clipboard\":true,\"co" +
		"mposition\":true,\"multiline\":true,\"pass\":true}\n  ],\n  \"" +
		"unsupported_claims\": [\"full-rich-text-editor\",\"full-bidi-s" +
		"haping\",\"grapheme-cluster-caret\",\"ide-grade-editor\"],\n  " +
		"\"rich_text_production_claim\": false,\n  \"bidi_production_cl" +
		"aim\": false,\n  \"full_editor_production_claim\": false,\n  " +
		"\"borrowed_view_storage\": false,\n  \"safe_view_lifetime_chec" +
		"ked\": true,\n  \"processes\": [\n    {\"name\":\"tetra build" +
		"\",\"kind\":\"build\",\"path\":\"tetra build --target linux-x6" +
		"4 examples/apps/surface/release/surface_release_text_input.tetra -o" +
		" /tmp/surface-artifacts/surface-release-text-input\",\"ran\":t" +
		"rue,\"pass\":true,\"exit_code\":0},\n    {\"name\":\"surface c" +
		"omponent app\",\"kind\":\"app\",\"path\":\"/tmp/surface-artifa" +
		"cts/surface-release-text-input\",\"ran\":true,\"pass\":true,\"" +
		"exit_code\":1,\"expected_exit_code\":1},\n    {\"name\":\"surf" +
		"ace headless runtime\",\"kind\":\"runtime\",\"path\":\"tools/c" +
		"md/surface-runtime-smoke --mode headless-release-text-input\"," +
		"\"ran\":true,\"pass\":true,\"exit_code\":0}\n  ],\n  \"artifac" +
		"ts\": [\n    {\"kind\":\"component-app\",\"path\":\"/tmp/surfa" +
		"ce-artifacts/surface-release-text-input\",\"sha256\":\"sha256:" +
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" +
		"aa\",\"size\":4096},\n    {\"kind\":\"runner-trace\",\"path\":" +
		"\"/tmp/surface-artifacts/surface-runner-trace.json\",\"sha256" +
		"\":\"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" +
		"bbbbbbbbbbbbbb\",\"size\":2048}\n  ],\n  \"artifact_scan\": {" +
		"\"root\":\"/tmp/surface-artifacts\",\"files_checked\":2,\"forb" +
		"idden_paths\":[],\"pass\":true},\n  \"cases\": [\n    {\"name" +
		"\":\"host-provided pointer event dispatch\",\"kind\":\"positiv" +
		"e\",\"ran\":true,\"pass\":true},\n    {\"name\":\"host event b" +
		"uffer poll_event\",\"kind\":\"positive\",\"ran\":true,\"pass\"" +
		":true},\n    {\"name\":\"pre/post event frame sequence\",\"kin" +
		"d\":\"positive\",\"ran\":true,\"pass\":true},\n    {\"name\":" +
		"\"component hierarchy dispatch\",\"kind\":\"positive\",\"ran\"" +
		":true,\"pass\":true},\n    {\"name\":\"component text input sc" +
		"alar dispatch\",\"kind\":\"positive\",\"ran\":true,\"pass\":tr" +
		"ue},\n    {\"name\":\"host text payload buffer\",\"kind\":\"po" +
		"sitive\",\"ran\":true,\"pass\":true},\n    {\"name\":\"compone" +
		"nt focus dispatch\",\"kind\":\"positive\",\"ran\":true,\"pass" +
		"\":true},\n    {\"name\":\"component accessibility metadata\"," +
		"\"kind\":\"positive\",\"ran\":true,\"pass\":true},\n    {\"nam" +
		"e\":\"no legacy UI sidecar artifacts\",\"kind\":\"positive\"," +
		"\"ran\":true,\"pass\":true},\n    {\"name\":\"release text inp" +
		"ut ASCII insertion\",\"kind\":\"positive\",\"ran\":true,\"pass" +
		"\":true},\n    {\"name\":\"release text input UTF-8 insertion" +
		"\",\"kind\":\"positive\",\"ran\":true,\"pass\":true},\n    {\"" +
		"name\":\"release text input invalid UTF-8 rejected\",\"kind\":" +
		"\"negative\",\"ran\":true,\"pass\":true,\"expected_error\":\"i" +
		"nvalid utf8 rejected\"},\n    {\"name\":\"release text input m" +
		"ultiline storage\",\"kind\":\"positive\",\"ran\":true,\"pass\"" +
		":true},\n    {\"name\":\"release text input caret home end arr" +
		"ows\",\"kind\":\"positive\",\"ran\":true,\"pass\":true},\n    " +
		"{\"name\":\"release text input selection replacement\",\"kind" +
		"\":\"positive\",\"ran\":true,\"pass\":true},\n    {\"name\":\"" +
		"release text input selection clipboard transfer\",\"kind\":\"p" +
		"ositive\",\"ran\":true,\"pass\":true},\n    {\"name\":\"releas" +
		"e text input backspace delete\",\"kind\":\"positive\",\"ran\":" +
		"true,\"pass\":true},\n    {\"name\":\"release text input clipb" +
		"oard owned copy transfer\",\"kind\":\"positive\",\"ran\":true," +
		"\"pass\":true},\n    {\"name\":\"release text input compositio" +
		"n start update\",\"kind\":\"positive\",\"ran\":true,\"pass\":t" +
		"rue},\n    {\"name\":\"release text input composition commit\"" +
		",\"kind\":\"positive\",\"ran\":true,\"pass\":true},\n    {\"na" +
		"me\":\"release text input composition cancel\",\"kind\":\"posi" +
		"tive\",\"ran\":true,\"pass\":true},\n    {\"name\":\"release t" +
		"ext input shaping plan scoped\",\"kind\":\"positive\",\"ran\":" +
		"true,\"pass\":true},\n    {\"name\":\"settings reference text " +
		"input trace\",\"kind\":\"positive\",\"ran\":true,\"pass\":true" +
		"},\n    {\"name\":\"editor reference text input trace\",\"kind" +
		"\":\"positive\",\"ran\":true,\"pass\":true},\n    {\"name\":\"" +
		"release text input safe view lifetime checked\",\"kind\":\"pos" +
		"itive\",\"ran\":true,\"pass\":true},\n    {\"name\":\"reject l" +
		"egacy UI evidence\",\"kind\":\"negative\",\"ran\":true,\"pass" +
		"\":true,\"expected_error\":\"legacy UI evidence rejected\"}\n " +
		" ]\n}"))
	if err := os.WriteFile(reportPath, raw, 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	if err := validateSurfaceRuntimeReport(reportPath); err != nil {
		t.Fatalf("validateSurfaceRuntimeReport failed: %v", err)
	}
}

func TestTextInputReleaseValidatorAcceptsProductionTextInputReport(t *testing.T) {
	dir := t.TempDir()
	reportPath := filepath.Join(dir, "surface-text-input.json")
	if err := os.WriteFile(reportPath, validProductionTextInputReportJSON(t), 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	if err := validateSurfaceRuntimeReportWithOptions(
		reportPath,
		surfaceRuntimeValidationOptions{Release: "text-input"},
	); err != nil {
		t.Fatalf("validateSurfaceRuntimeReportWithOptions text-input failed: %v", err)
	}
}

func TestAppModelReleaseValidatorAcceptsHeadlessCommandReducerReport(t *testing.T) {
	dir := t.TempDir()
	artifactDir := surfaceArtifactFixtureDir(t, dir)
	artifactPath, artifactSHA, artifactSize := writeNamedSurfaceArtifactFixture(
		t,
		artifactDir,
		"surface-app-model",
		[]byte("surface app-model fixture\n"),
		0o755,
	)
	tracePath, traceSHA, traceSize := writeSurfaceTraceFixtureWithSourceAndFrames(
		t,
		artifactDir,
		"examples/apps/surface/toolkit/surface_app_model.tetra",
		[]surfaceTraceFrameFixture{
			{
				Order:     1,
				Width:     320,
				Height:    200,
				Stride:    1280,
				Checksum:  "1111111111111111111111111111111111111111111111111111111111111111",
				Presented: true,
			},
			{
				Order:     2,
				Width:     320,
				Height:    200,
				Stride:    1280,
				Checksum:  "2222222222222222222222222222222222222222222222222222222222222222",
				Presented: true,
			},
		},
	)
	reportPath := filepath.Join(dir, "surface-headless-app-model.json")
	raw := validAppModelReleaseRuntimeReportJSON(
		t,
		artifactPath,
		artifactSHA,
		artifactSize,
		tracePath,
		traceSHA,
		traceSize,
	)
	if err := os.WriteFile(reportPath, raw, 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	if err := validateSurfaceRuntimeReportWithOptions(
		reportPath,
		surfaceRuntimeValidationOptions{Release: "app-model"},
	); err != nil {
		t.Fatalf(
			"validateSurfaceRuntimeReportWithOptions app-model failed: %v\n%s",
			err,
			raw,
		)
	}
}

func TestAppModelReleaseValidatorRejectsHiddenStateRuntimeSubstitute(t *testing.T) {
	dir := t.TempDir()
	artifactDir := surfaceArtifactFixtureDir(t, dir)
	artifactPath, artifactSHA, artifactSize := writeNamedSurfaceArtifactFixture(
		t,
		artifactDir,
		"surface-app-model",
		[]byte("surface app-model fixture\n"),
		0o755,
	)
	tracePath, traceSHA, traceSize := writeSurfaceTraceFixture(t, artifactDir)
	reportPath := filepath.Join(dir, "surface-headless-app-model-hidden-state.json")
	var report surface.Report
	if err := json.Unmarshal(

		validAppModelReleaseRuntimeReportJSON(
			t,
			artifactPath,
			artifactSHA,
			artifactSize,
			tracePath,
			traceSHA,
			traceSize,
		),

		&report,
	); err != nil {
		t.Fatalf("decode app-model report: %v", err)
	}
	report.AppModel.HiddenAppState = true
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("marshal mutated app-model report: %v", err)
	}
	if err := os.WriteFile(reportPath, raw, 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	err = validateSurfaceRuntimeReportWithOptions(
		reportPath,
		surfaceRuntimeValidationOptions{Release: "app-model"},
	)
	if err == nil {
		t.Fatalf("expected hidden app state app-model substitute to fail")
	}
	if !strings.Contains(err.Error(), "app_model") ||
		!strings.Contains(err.Error(), "hidden app state") {
		t.Fatalf("error = %v, want app_model hidden app state diagnostic", err)
	}
}

func TestLinuxAppShellReleaseValidatorAcceptsTargetHostReport(t *testing.T) {
	dir := t.TempDir()
	artifactDir := surfaceArtifactFixtureDir(t, dir)
	reportPath := filepath.Join(dir, "surface-linux-x64-release-app-shell.json")
	raw := validLinuxAppShellReleaseRuntimeReportJSON(t, artifactDir, nil)
	if err := os.WriteFile(reportPath, raw, 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	if err := validateSurfaceRuntimeReportWithOptions(
		reportPath,
		surfaceRuntimeValidationOptions{Release: "linux-app-shell"},
	); err != nil {
		t.Fatalf(
			"validateSurfaceRuntimeReportWithOptions linux-app-shell failed: %v\n%s",
			err,
			raw,
		)
	}
}

func TestLinuxAppShellReleaseValidatorRejectsNativeWidgetSubstitute(t *testing.T) {
	dir := t.TempDir()
	artifactDir := surfaceArtifactFixtureDir(t, dir)
	reportPath := filepath.Join(
		dir,
		"surface-linux-x64-release-app-shell-native-widget.json",
	)
	raw := validLinuxAppShellReleaseRuntimeReportJSON(
		t,
		artifactDir,
		func(report map[string]any) {
			appShell := report["linux_app_shell"].(map[string]any)
			appShell["negative_guards"].(map[string]any)["no_qt"] = false
		},
	)
	if err := os.WriteFile(reportPath, raw, 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	err := validateSurfaceRuntimeReportWithOptions(
		reportPath,
		surfaceRuntimeValidationOptions{Release: "linux-app-shell"},
	)
	if err == nil {
		t.Fatalf("expected native widget app-shell substitute to fail")
	}
	if !strings.Contains(err.Error(), "GTK/Qt/native widget UI") {
		t.Fatalf("error = %v, want native widget diagnostic", err)
	}
}

func TestLinuxAppShellReleaseValidatorRejectsMissingP16FeatureLedger(t *testing.T) {
	dir := t.TempDir()
	artifactDir := surfaceArtifactFixtureDir(t, dir)
	reportPath := filepath.Join(
		dir,
		"surface-linux-x64-release-app-shell-missing-error-report.json",
	)
	raw := validLinuxAppShellReleaseRuntimeReportJSON(
		t,
		artifactDir,
		func(report map[string]any) {
			appShell := report["linux_app_shell"].(map[string]any)
			appShell["shell_features"] = withoutLinuxAppShellRuntimeFeature(
				p16LinuxAppShellRuntimeFeaturesForTest(),
				"error_report",
			)
		},
	)
	if err := os.WriteFile(reportPath, raw, 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	err := validateSurfaceRuntimeReportWithOptions(
		reportPath,
		surfaceRuntimeValidationOptions{Release: "linux-app-shell"},
	)
	if err == nil {
		t.Fatalf("expected missing P16 error_report ledger row to fail")
	}
	if !strings.Contains(err.Error(), "error_report") {
		t.Fatalf("error = %v, want error_report diagnostic", err)
	}
}

func TestLinuxAppShellReleaseValidatorRejectsMissingP17SecurityPermissions(
	t *testing.T,
) {
	dir := t.TempDir()
	artifactDir := surfaceArtifactFixtureDir(t, dir)
	reportPath := filepath.Join(
		dir,
		"surface-linux-x64-release-app-shell-missing-security.json",
	)
	raw := validLinuxAppShellReleaseRuntimeReportJSON(
		t,
		artifactDir,
		func(report map[string]any) {
			delete(report, "security_permissions")
		},
	)
	if err := os.WriteFile(reportPath, raw, 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	err := validateSurfaceRuntimeReportWithOptions(
		reportPath,
		surfaceRuntimeValidationOptions{Release: "linux-app-shell"},
	)
	if err == nil {
		t.Fatalf("expected missing P17 security permissions to fail")
	}
	if !strings.Contains(err.Error(), "security_permissions") {
		t.Fatalf("error = %v, want security_permissions diagnostic", err)
	}
}

func TestLinuxAppShellReleaseValidatorRejectsMissingP18PerformanceBudget(t *testing.T) {
	dir := t.TempDir()
	artifactDir := surfaceArtifactFixtureDir(t, dir)
	reportPath := filepath.Join(
		dir,
		"surface-linux-x64-release-app-shell-missing-performance.json",
	)
	raw := validLinuxAppShellReleaseRuntimeReportJSON(
		t,
		artifactDir,
		func(report map[string]any) {
			delete(report, "surface_performance_budget")
		},
	)
	if err := os.WriteFile(reportPath, raw, 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	err := validateSurfaceRuntimeReportWithOptions(
		reportPath,
		surfaceRuntimeValidationOptions{Release: "linux-app-shell"},
	)
	if err == nil {
		t.Fatalf("expected missing P18 performance budget to fail")
	}
	if !strings.Contains(err.Error(), "surface_performance_budget") {
		t.Fatalf("error = %v, want surface_performance_budget diagnostic", err)
	}
}

func TestNativeSurfaceHostReleaseValidatorAcceptsDirectNativeHostReport(t *testing.T) {
	dir := t.TempDir()
	artifactDir := surfaceArtifactFixtureDir(t, dir)
	reportPath := filepath.Join(dir, "surface-linux-x64-native-host.json")
	raw := validNativeSurfaceHostReleaseRuntimeReportJSON(t, artifactDir, nil)
	if err := os.WriteFile(reportPath, raw, 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	err := validateSurfaceRuntimeReportWithOptions(
		reportPath,
		surfaceRuntimeValidationOptions{Release: "linux-x64-native-host"},
	)
	if err != nil {
		t.Fatalf(
			"validateSurfaceRuntimeReportWithOptions linux-x64-native-host failed: %v\n%s",
			err,
			raw,
		)
	}
}

func TestNativeSurfaceHostReleaseValidatorRejectsRealWindowProbeSubstitute(
	t *testing.T,
) {
	dir := t.TempDir()
	artifactDir := surfaceArtifactFixtureDir(t, dir)
	reportPath := filepath.Join(dir, "surface-linux-x64-native-host-probe.json")
	raw := validNativeSurfaceHostReleaseRuntimeReportJSON(
		t,
		artifactDir,
		func(report map[string]any) {
			report["host_evidence"] = map[string]any{
				"level":                        "linux-x64-release-window-v1",
				"backend":                      "wayland-shm-rgba-release-v1",
				"framebuffer":                  true,
				"real_window":                  true,
				"native_input":                 true,
				"text_input":                   true,
				"clipboard":                    true,
				"composition":                  true,
				"accessibility_bridge":         true,
				"user_facing_platform_widgets": false,
			}
			delete(report, "native_surface_host")
			processes := report["processes"].([]any)
			processes = append(processes, map[string]any{
				"name": "surface linux-x64 real-window probe",
				"kind": "app",
				"path": filepath.Join(
					artifactDir,
					"surface-real-window-probe",
				) + " --probe-frame",
				"ran":                true,
				"pass":               true,
				"exit_code":          42,
				"expected_exit_code": 42,
			})
			report["processes"] = processes
		},
	)
	if err := os.WriteFile(reportPath, raw, 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	err := validateSurfaceRuntimeReportWithOptions(
		reportPath,
		surfaceRuntimeValidationOptions{Release: "linux-x64-native-host"},
	)
	if err == nil {
		t.Fatalf(
			"expected real-window probe substitute to fail native Surface host release gate",
		)
	}
	lower := strings.ToLower(err.Error())
	if !strings.Contains(lower, "native") && !strings.Contains(lower, "probe") {
		t.Fatalf("error = %v, want native/probe diagnostic", err)
	}
}

func TestValidateSurfaceRuntimeReportAcceptsReleaseSummarySchema(t *testing.T) {
	dir := t.TempDir()
	reportPath := filepath.Join(dir, "surface-release-summary.json")
	raw := []byte(("{\n  \"schema\": \"tetra.surface.release.v1\",\n  \"release_sc" +
		"ope\": \"surface-v1-linux-web\",\n  \"status\": \"current\",\n" +
		"  \"production_claim\": true,\n  \"experimental\": false,\n  " +
		"\"producer\": \"scripts/release/surface/release-gate.sh\",\n  " +
		"\"git_head\": \"0123456789abcdef0123456789abcdef01234567\",\n " +
		" \"version\": \"tetra_language\",\n  \"git_dirty\": false,\n  " +
		"\"host_os\": \"linux\",\n  \"host_arch\": \"amd64\",\n  \"gene" +
		"rated_at_utc\": \"2026-06-08T16:00:00Z\",\n  \"command_line\":" +
		" \"bash scripts/release/surface/release-gate.sh --report-dir r" +
		"eports/surface-release-v1\",\n  \"supported_targets\": [\"head" +
		"less\", \"linux-x64\", \"wasm32-web\"],\n  \"runtime_targets\"" +
		": [\"linux-x64\", \"wasm32-web\"],\n  \"test_targets\": [\"hea" +
		"dless\"],\n  \"unsupported_targets\": [\"macos-x64\", \"window" +
		"s-x64\", \"wasm32-wasi\"],\n  \"host_abi\": \"tetra.surface.ho" +
		"st.v1\",\n  \"toolkit\": \"production-widgets-v1\",\n  \"text_" +
		"input\": \"production-text-input-v1\",\n  \"clipboard\": \"cli" +
		"pboard-text-v1\",\n  \"ime\": \"composition-baseline-v1\",\n  " +
		"\"accessibility\": \"platform-bridge-v1\",\n\t  \"app_model\":" +
		" \"explicit-command-reducer-v1\",\n\t  \"linux_app_shell\": \"" +
		"linux-app-shell-subset-v1\",\n\t  \"app_shell_features\": \"el" +
		"ectron-feature-ledger-v1\",\n\t  \"security_permissions\": \"s" +
		"urface-security-permission-v1\",\n\t  \"performance_budget\": " +
		"\"surface-performance-budget-v1\",\n\t  \"developer_fast_loop" +
		"\": \"surface-dev-workflow-v1\",\n\t  \"inspector\": \"surface" +
		"-inspector-v1\",\n\t  \"project_templates\": \"surface-templat" +
		"e-smoke-v1\",\n\t  \"reference_apps\": \"surface-reference-app" +
		"-suite-v1\",\n\t  \"surface_package\": \"surface-package-v1\"," +
		"\n\t  \"crash_reporting\": \"surface-crash-report-v1\",\n\t  " +
		"\"i18n_localization\": \"surface-i18n-v1\",\n\t  \"widget_migr" +
		"ation\": \"surface-widget-migration-v1\",\n\t  \"browser_surfa" +
		"ce\": \"browser-canvas-release-v1\",\n\t  \"linux_surface\": " +
		"\"linux-x64-release-window-v1\",\n  \"block_system\": \"block-" +
		"system\",\n  \"block_system_gate\": \"tetra.surface.block-syst" +
		"em.gate.v1\",\n  \"morph\": \"morph-capsule\",\n  \"morph_gate" +
		"\": \"tetra.surface.morph.gate.v1\",\n  \"artifact_hashes_vali" +
		"dated\": true,\n  \"legacy_sidecars\": false,\n  \"dom_ui\": f" +
		"alse,\n  \"user_js\": false,\n  \"platform_widgets\": false\n}"))
	if err := os.WriteFile(reportPath, raw, 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	if err := validateSurfaceRuntimeReport(reportPath); err != nil {
		t.Fatalf("validateSurfaceRuntimeReport failed: %v", err)
	}
}

func TestValidateSurfaceRuntimeReportReleaseModeAcceptsReleaseSummary(t *testing.T) {
	dir := t.TempDir()
	reportPath := filepath.Join(dir, "surface-release-summary.json")
	if err := os.WriteFile(reportPath, validSurfaceRuntimeReleaseSummaryJSON(), 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	if err := validateSurfaceRuntimeReportWithOptions(
		reportPath,
		surfaceRuntimeValidationOptions{Release: "surface-v1"},
	); err != nil {
		t.Fatalf("validateSurfaceRuntimeReportWithOptions failed: %v", err)
	}
}

func TestHeadlessReleaseValidatorAcceptsHeadlessRuntimeReport(t *testing.T) {
	dir := t.TempDir()
	artifactDir := surfaceArtifactFixtureDir(t, dir)
	artifactPath, artifactSHA, artifactSize := writeSurfaceArtifactFixture(
		t,
		artifactDir,
	)
	tracePath, traceSHA, traceSize := writeSurfaceTraceFixture(t, artifactDir)
	reportPath := filepath.Join(dir, "surface-headless-release.json")
	raw := headlessReleaseRuntimeReportJSON(
		artifactPath,
		artifactSHA,
		artifactSize,
		tracePath,
		traceSHA,
		traceSize,
	)
	if err := os.WriteFile(reportPath, raw, 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	if err := validateSurfaceRuntimeReportWithOptions(
		reportPath,
		surfaceRuntimeValidationOptions{Release: "headless"},
	); err != nil {
		t.Fatalf(
			"validateSurfaceRuntimeReportWithOptions(headless) failed: %v\n%s",
			err,
			raw,
		)
	}
}

func TestHeadlessReleaseValidatorRejectsLinuxOrBrowserSubstitute(t *testing.T) {
	dir := t.TempDir()
	artifactDir := surfaceArtifactFixtureDir(t, dir)
	artifactPath, artifactSHA, artifactSize := writeSurfaceArtifactFixture(
		t,
		artifactDir,
	)
	tracePath, traceSHA, traceSize := writeSurfaceTraceFixture(t, artifactDir)
	reportPath := filepath.Join(dir, "surface-linux-x64.json")
	raw := strings.Replace(
		string(
			headlessReleaseRuntimeReportJSON(
				artifactPath,
				artifactSHA,
				artifactSize,
				tracePath,
				traceSHA,
				traceSize,
			),
		),
		`"target": "headless"`,
		`"target": "linux-x64"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"runtime": "surface-headless"`,
		`"runtime": "surface-linux-x64"`,
		1,
	)
	if err := os.WriteFile(reportPath, []byte(raw), 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	err := validateSurfaceRuntimeReportWithOptions(
		reportPath,
		surfaceRuntimeValidationOptions{Release: "headless"},
	)
	if err == nil {
		t.Fatalf(
			"expected linux/browser substitute to fail headless release validation",
		)
	}
	if !strings.Contains(err.Error(), "headless") {
		t.Fatalf("error = %v, want headless diagnostic", err)
	}
}

func TestBrowserReleaseRequiresChromium(t *testing.T) {
	dir := t.TempDir()
	reportPath := writeWASM32WebBrowserReleaseRuntimeReport(t, dir)
	raw, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	var report map[string]any
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	processes := report["processes"].([]any)
	for _, item := range processes {
		process := item.(map[string]any)
		if process["name"] == "surface wasm32-web browser canvas component app" {
			process["path"] = "node scripts/tools/web_run_module.mjs surface-release-form.wasm"
		}
	}
	raw, err = json.Marshal(report)
	if err != nil {
		t.Fatalf("marshal report: %v", err)
	}
	if err := os.WriteFile(reportPath, raw, 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	err = validateWASM32WebBrowserReleaseEnvelope(surface.SchemaV1, raw)
	if err == nil {
		t.Fatalf("expected Node-only browser release substitute to fail")
	}
	if !strings.Contains(err.Error(), "Chromium-compatible browser") {
		t.Fatalf("error = %v, want Chromium-compatible browser diagnostic", err)
	}
}
