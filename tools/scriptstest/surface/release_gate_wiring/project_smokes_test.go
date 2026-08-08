package release_gate_wiring

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseSurfaceTemplateSmokeAndGateWiring(t *testing.T) {
	root := repoRoot(t)
	scriptPath := filepath.Join(root, "scripts", "release", "surface", "surface-template-smoke.sh")
	raw, err := os.ReadFile(scriptPath)
	if err != nil {
		t.Fatalf("read Surface template smoke script: %v", err)
	}
	script := normalizeShellContractText(string(raw))
	for _, want := range []string{
		"Usage: bash scripts/release/surface/surface-template-smoke.sh [--report-dir DIR]",
		"surface-template-smoke.json",
		"go run ./cli/cmd/tetra new surface-app",
		"--template command-palette",
		"--template settings",
		"--template dashboard",
		"--template editor-shell",
		"--template studio-shell",
		"--template multi-window-notes",
		"--template web-canvas",
		"go run ./cli/cmd/tetra check",
		"go run ./cli/cmd/tetra build --target linux-x64",
		"go run ./cli/cmd/tetra run --target linux-x64",
		"go run ./tools/cmd/surface-inspector",
		"go run ./tools/cmd/surface-visual-diff",
		"golden_runtime_dir=\"$runtime_dir/template-goldens\"",
		`block_golden_base="examples/surface/block_core/surface_block_system.tetra,headless,"`,
		`--golden-artifact "$block_golden_order_1"`,
		`--golden-artifact "$block_golden_order_2"`,
		`--golden-artifact "$block_golden_order_3"`,
		"tar -czf",
		"go run ./tools/cmd/validate-surface-template-smoke --report \"$report_path\"",
		"tetra.surface.template-smoke.v1",
		"surface-template-smoke-v1",
		"no React",
		"no Electron",
		"no DOM app UI tree",
		"no CSS runtime",
		"Block/Morph",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("Surface template smoke script missing %q", want)
		}
	}

	gateRaw, err := os.ReadFile(
		filepath.Join(root, "scripts", "release", "surface", "release-gate.sh"),
	)
	if err != nil {
		t.Fatalf("read Surface release gate script: %v", err)
	}
	gate := normalizeShellContractText(string(gateRaw))
	for _, want := range []string{
		"scripts/release/surface/surface-template-smoke.sh",
		"surface-template-smoke.json",
		"\"project_templates\": \"surface-template-smoke-v1\"",
		("go run ./tools/cmd/validate-surface-template-smoke --report " +
			"\"$report_dir/surface-template-smoke.json\""),
	} {
		if !strings.Contains(gate, want) {
			t.Fatalf("Surface release gate missing template smoke wiring %q", want)
		}
	}
	assertOrderedFragments(t, gate,
		`surface-inspector-smoke.sh`,
		`surface-template-smoke.sh`,
		`surface-reference-apps-smoke.sh`,
		`surface-package-smoke.sh`,
		`summary_path="$report_dir/surface-release-summary.json"`,
		`validate-surface-template-smoke --report "$report_dir/surface-template-smoke.json"`,
		`validate-surface-reference-apps --report "$report_dir/surface-reference-apps.json"`,
		`validate-surface-package --report "$report_dir/surface-package.json"`,
		`validate-surface-release-state --report-dir "$report_dir"`,
	)
}

func TestReleaseSurfaceReferenceAppsSmokeAndGateWiring(t *testing.T) {
	root := repoRoot(t)
	scriptPath := filepath.Join(
		root,
		"scripts",
		"release",
		"surface",
		"surface-reference-apps-smoke.sh",
	)
	raw, err := os.ReadFile(scriptPath)
	if err != nil {
		t.Fatalf("read Surface reference apps smoke script: %v", err)
	}
	script := normalizeShellContractText(string(raw))
	helperRaw, err := os.ReadFile(
		filepath.Join(
			root,
			"scripts",
			"release",
			"surface",
			"surface-reference-apps-smoke",
			"helpers.sh",
		),
	)
	if err != nil {
		t.Fatalf("read Surface reference apps smoke helper script: %v", err)
	}
	script += "\n" + normalizeShellContractText(string(helperRaw))
	for _, want := range []string{
		"Usage: bash scripts/release/surface/surface-reference-apps-smoke.sh [--report-dir DIR]",
		"surface-reference-apps.json",
		"surface_reference_command_palette.tetra",
		"surface_reference_settings.tetra",
		"surface_reference_dashboard.tetra",
		"surface_reference_editor_shell.tetra",
		"surface_reference_file_manager.tetra",
		"surface_reference_dialog_notification.tetra",
		"surface_reference_localized_form.tetra",
		"surface_reference_accessibility_form.tetra",
		"surface_reference_multi_window_notes.tetra",
		"surface_reference_migration.tetra",
		"go run ./cli/cmd/tetra check \"$source\"",
		"go run ./cli/cmd/tetra build --target linux-x64 -o \"$build_path\" \"$source\"",
		"go run ./cli/cmd/tetra run --target linux-x64 \"$source\"",
		"write_rgba_artifact",
		"\"artifact_path\": $(json_string \"$frame_path\")",
		"\"artifact_sha256\": $(json_string \"$frame_checksum\")",
		"\"golden_artifact_path\": $(json_string \"$golden_frame_path\")",
		"\"golden_artifact_sha256\": $(json_string \"$golden_frame_checksum\")",
		"\"self_golden_rejected\": true",
		"\"metadata_checksum_rejected\": true",
		"\"fixture_frame_only_rejected\": true",
		"\"missing_png_or_rgba_artifact_rejected\": true",
		"go run ./tools/cmd/validate-surface-reference-apps --report \"$report_path\"",
		"go run ./tools/cmd/validate-surface-visual-report --report \"$visual_report\"",
		"tetra.surface.reference-app-suite.v1",
		"surface-reference-app-suite-v1",
		"headless",
		"linux-x64-real-window",
		"wasm32-web-browser-canvas",
		"React",
		"Electron",
		"DOM app UI",
		"CSS runtime",
		"migration",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("Surface reference apps smoke script missing %q", want)
		}
	}

	gateRaw, err := os.ReadFile(
		filepath.Join(root, "scripts", "release", "surface", "release-gate.sh"),
	)
	if err != nil {
		t.Fatalf("read Surface release gate script: %v", err)
	}
	gate := normalizeShellContractText(string(gateRaw))
	for _, want := range []string{
		"scripts/release/surface/surface-reference-apps-smoke.sh",
		"surface-reference-apps.json",
		"\"reference_apps\": \"surface-reference-app-suite-v1\"",
		("go run ./tools/cmd/validate-surface-reference-apps --report " +
			"\"$report_dir/surface-reference-apps.json\""),
	} {
		if !strings.Contains(gate, want) {
			t.Fatalf("Surface release gate missing reference apps wiring %q", want)
		}
	}
	assertOrderedFragments(t, gate,
		`surface-template-smoke.sh`,
		`surface-reference-apps-smoke.sh`,
		`surface-package-smoke.sh`,
		`summary_path="$report_dir/surface-release-summary.json"`,
		`validate-surface-reference-apps --report "$report_dir/surface-reference-apps.json"`,
		`validate-surface-package --report "$report_dir/surface-package.json"`,
		`validate-surface-release-state --report-dir "$report_dir"`,
	)
}

func TestReleaseSurfaceReferenceAppsSmokeScriptsStayUnderHardCeiling(t *testing.T) {
	root := repoRoot(t)
	paths := []string{
		filepath.Join(root, "scripts", "release", "surface", "surface-reference-apps-smoke.sh"),
	}
	matches, err := filepath.Glob(
		filepath.Join(root, "scripts", "release", "surface", "surface-reference-apps-smoke", "*.sh"),
	)
	if err != nil {
		t.Fatalf("glob Surface reference apps helper scripts: %v", err)
	}
	paths = append(paths, matches...)

	var oversized []string
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read Surface reference apps script %s: %v", path, err)
		}
		if physicalLineCount(string(raw)) <= 400 {
			continue
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatalf("relativize Surface reference apps script %s: %v", path, err)
		}
		oversized = append(oversized, filepath.ToSlash(rel))
	}
	if len(oversized) > 0 {
		t.Fatalf(
			"Surface reference apps scripts must stay under 400 lines: %s",
			strings.Join(oversized, ", "),
		)
	}
}

func physicalLineCount(text string) int {
	if text == "" {
		return 0
	}
	lines := strings.Count(text, "\n")
	if !strings.HasSuffix(text, "\n") {
		lines++
	}
	return lines
}

func TestReleaseSurfacePackageSmokeAndGateWiring(t *testing.T) {
	root := repoRoot(t)
	scriptPath := filepath.Join(root, "scripts", "release", "surface", "surface-package-smoke.sh")
	raw, err := os.ReadFile(scriptPath)
	if err != nil {
		t.Fatalf("read Surface package smoke script: %v", err)
	}
	script := normalizeShellContractText(string(raw))
	helperRaw, err := os.ReadFile(
		filepath.Join(root, "scripts", "release", "surface", "surface-package-smoke", "helpers.sh"),
	)
	if err != nil {
		t.Fatalf("read Surface package smoke helper script: %v", err)
	}
	script += "\n" + normalizeShellContractText(string(helperRaw))
	for _, want := range []string{
		("Usage: bash scripts/release/surface/surface-package-smoke.sh [--" +
			"report-dir DIR] [--source PATH] [--app-id ID] [--app-title TITLE] [--" +
			"expected-exit-code N]"),
		"surface-package.json",
		"surface_reference_command_palette.tetra",
		"surface_morph_rendered_studio_shell.tetra",
		"--expected-exit-code",
		"go run ./cli/cmd/tetra check \"$source_path\"",
		"go run ./cli/cmd/tetra build --target linux-x64 -o \"$linux_binary\" \"$source_path\"",
		"go run ./cli/cmd/tetra build --target wasm32-web -o \"$wasm_binary\" \"$source_path\"",
		"linux_package_name=\"$app_binary_name-linux-x64\"",
		"web_package_name=\"$app_binary_name-wasm32-web\"",
		"$app_binary_name.mjs",
		"surface-browser-canvas-host.mjs",
		"surface_browser_canvas_host",
		"scripts/tools/surface_browser_canvas_host.mjs",
		"scripts/tools/surface_browser_canvas_host/*.mjs",
		"runSurfaceBrowserCanvas",
		"id=\"surface-status\"",
		"new URL(\"./$app_binary_name.wasm\", import.meta.url)",
		"tetra.surface.package.v1",
		"surface-package-v1",
		"surface-app-package-v1",
		"tetra.surface.update-channel.v1",
		"hash-pinned-channel-manifest-v1",
		"auto_update_runtime_claim",
		"network_update_claim",
		"no_unsigned_signing_claim",
		"--expected-exit-code must be 0 for Surface package evidence",
		"preinstall_expected_exit_code=\"$expected_exit_code\"",
		"go run ./tools/cmd/validate-surface-package --report \"$report_path\"",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("Surface package smoke script missing %q", want)
		}
	}

	gateRaw, err := os.ReadFile(
		filepath.Join(root, "scripts", "release", "surface", "release-gate.sh"),
	)
	if err != nil {
		t.Fatalf("read Surface release gate script: %v", err)
	}
	gate := normalizeShellContractText(string(gateRaw))
	for _, want := range []string{
		"scripts/release/surface/surface-package-smoke.sh",
		"surface-package.json",
		"\"surface_package\": \"surface-package-v1\"",
		"go run ./tools/cmd/validate-surface-package --report \"$report_dir/surface-package.json\"",
	} {
		if !strings.Contains(gate, want) {
			t.Fatalf("Surface release gate missing package wiring %q", want)
		}
	}
	assertOrderedFragments(t, gate,
		`surface-reference-apps-smoke.sh`,
		`surface-package-smoke.sh`,
		`summary_path="$report_dir/surface-release-summary.json"`,
		`validate-surface-package --report "$report_dir/surface-package.json"`,
		`validate-surface-release-state --report-dir "$report_dir"`,
	)
}

func TestReleaseSurfacePackageSmokeScriptsStayUnderHardCeiling(t *testing.T) {
	root := repoRoot(t)
	paths := []string{
		filepath.Join(root, "scripts", "release", "surface", "surface-package-smoke.sh"),
	}
	matches, err := filepath.Glob(
		filepath.Join(root, "scripts", "release", "surface", "surface-package-smoke", "*.sh"),
	)
	if err != nil {
		t.Fatalf("glob Surface package helper scripts: %v", err)
	}
	paths = append(paths, matches...)

	var oversized []string
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read Surface package script %s: %v", path, err)
		}
		if physicalLineCount(string(raw)) <= 400 {
			continue
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatalf("relativize Surface package script %s: %v", path, err)
		}
		oversized = append(oversized, filepath.ToSlash(rel))
	}
	if len(oversized) > 0 {
		t.Fatalf(
			"Surface package scripts must stay under 400 lines: %s",
			strings.Join(oversized, ", "),
		)
	}
}

func TestSurfaceBrowserCanvasHostKeepsStudioShellFullFrame(t *testing.T) {
	root := repoRoot(t)
	host := readSurfaceBrowserCanvasHostBundle(t, root)
	for _, want := range []string{
		"function dispatchStudioShellBrowserInput(context, surface)",
		`scenario === "studio-shell"`,
		"clientX: 720",
		"clientY: 336",
	} {
		if !strings.Contains(host, want) {
			t.Fatalf("Surface browser canvas host missing studio-shell full-frame wiring %q", want)
		}
	}

	const marker = "function dispatchStudioShellBrowserInput(context, surface)"
	start := strings.Index(host, marker)
	if start < 0 {
		t.Fatalf("Surface browser canvas host missing %s", marker)
	}
	section := host[start:]
	if next := strings.Index(section[len(marker):], "\nfunction "); next >= 0 {
		section = section[:len(marker)+next]
	}
	for _, forbidden := range []string{
		"canvas.width = 400",
		"canvas.height = 240",
		"dispatchCounterBrowserInput(surface)",
	} {
		if strings.Contains(section, forbidden) {
			t.Fatalf(
				"studio-shell browser input must not use cropped counter behavior %q:\n%s",
				forbidden,
				section,
			)
		}
	}
}

func readSurfaceBrowserCanvasHostBundle(t *testing.T, root string) string {
	t.Helper()
	paths := []string{filepath.Join(root, "scripts", "tools", "surface_browser_canvas_host.mjs")}
	helperPaths, err := filepath.Glob(
		filepath.Join(root, "scripts", "tools", "surface_browser_canvas_host", "*.mjs"),
	)
	if err != nil {
		t.Fatalf("glob Surface browser canvas host helper modules: %v", err)
	}
	paths = append(paths, helperPaths...)
	var parts []string
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read Surface browser canvas host file %s: %v", path, err)
		}
		parts = append(parts, string(raw))
	}
	return strings.Join(parts, "\n")
}

func TestSurfaceBrowserCanvasHostScriptsStayUnderHardCeiling(t *testing.T) {
	root := repoRoot(t)
	entryPath := filepath.Join(root, "scripts", "tools", "surface_browser_canvas_host.mjs")
	paths := []string{entryPath}
	helperPaths, err := filepath.Glob(
		filepath.Join(root, "scripts", "tools", "surface_browser_canvas_host", "*.mjs"),
	)
	if err != nil {
		t.Fatalf("glob Surface browser canvas host helper modules: %v", err)
	}
	if len(helperPaths) == 0 {
		t.Fatalf("Surface browser canvas host must keep helper modules under scripts/tools")
	}
	paths = append(paths, helperPaths...)

	entryRaw, err := os.ReadFile(entryPath)
	if err != nil {
		t.Fatalf("read Surface browser canvas host entry: %v", err)
	}
	if !strings.Contains(string(entryRaw), `./surface_browser_canvas_host/core.mjs`) {
		t.Fatalf("Surface browser canvas host entry must delegate to the core helper module")
	}

	var oversized []string
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read Surface browser canvas host script %s: %v", path, err)
		}
		if physicalLineCount(string(raw)) <= 400 {
			continue
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatalf("relativize Surface browser canvas host script %s: %v", path, err)
		}
		oversized = append(oversized, filepath.ToSlash(rel))
	}
	if len(oversized) > 0 {
		t.Fatalf(
			"Surface browser canvas host scripts exceed 400 lines: %s",
			strings.Join(oversized, ", "),
		)
	}
}
