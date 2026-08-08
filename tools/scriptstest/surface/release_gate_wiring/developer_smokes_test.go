package release_gate_wiring

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseSurfaceDevWorkflowSmokeAndGateWiring(t *testing.T) {
	root := repoRoot(t)
	scriptPath := filepath.Join(
		root,
		"scripts",
		"release",
		"surface",
		"surface-dev-workflow-smoke.sh",
	)
	raw, err := os.ReadFile(scriptPath)
	if err != nil {
		t.Fatalf("read Surface dev workflow smoke script: %v", err)
	}
	script := normalizeShellContractText(string(raw))
	for _, want := range []string{
		"Usage: bash scripts/release/surface/surface-dev-workflow-smoke.sh [--report-dir DIR]",
		"surface-dev-workflow.json",
		"go run ./cli/cmd/tetra surface dev",
		"--change-file \"token:$tokens_path\"",
		"--change-file \"recipe:$recipes_path\"",
		"--change-file \"source:$source_path\"",
		"go run ./tools/cmd/validate-surface-dev-workflow --report \"$report_path\"",
		"tetra.surface.dev-workflow.v1",
		"surface-dev-workflow-v1",
		"fast rebuild",
		"token/recipe/source",
		"no hot reload claim",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("Surface dev workflow smoke script missing %q", want)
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
		"scripts/release/surface/surface-dev-workflow-smoke.sh",
		"surface-dev-workflow.json",
		"\"developer_fast_loop\": \"surface-dev-workflow-v1\"",
		("go run ./tools/cmd/validate-surface-dev-workflow --report " +
			"\"$report_dir/surface-dev-workflow.json\""),
	} {
		if !strings.Contains(gate, want) {
			t.Fatalf("Surface release gate missing dev workflow wiring %q", want)
		}
	}
	assertOrderedFragments(t, gate,
		`surface-linux-x64-release-app-shell-smoke.sh`,
		`surface-dev-workflow-smoke.sh`,
		`summary_path="$report_dir/surface-release-summary.json"`,
		`validate-surface-dev-workflow --report "$report_dir/surface-dev-workflow.json"`,
		`validate-surface-release-state --report-dir "$report_dir"`,
	)
}

func TestSurfaceDevLoopGateUsesCurrentDevWorkflowContract(t *testing.T) {
	root := repoRoot(t)
	scriptPath := filepath.Join(root, "scripts", "release", "surface", "dev-loop-gate.sh")
	raw, err := os.ReadFile(scriptPath)
	if err != nil {
		t.Fatalf("read Surface dev-loop gate script: %v", err)
	}
	script := normalizeShellContractText(string(raw))
	for _, want := range []string{
		"Usage: bash scripts/release/surface/dev-loop-gate.sh [--report-dir DIR]",
		"surface-dev-workflow.json",
		"go run -buildvcs=false ./cli/cmd/tetra new surface-app --template dashboard",
		"go run -buildvcs=false ./cli/cmd/tetra surface dev",
		"source_path=\"examples/surface/morph_flagship/surface_morph_rendered_studio_shell.tetra\"",
		"tokens_path=\"lib/core/morph/morph.tetra\"",
		"recipes_path=\"lib/core/morph/morph.tetra\"",
		"--source \"$source_path\"",
		"--out-dir \"$artifact_dir\"",
		"--change-file \"token:$tokens_path\"",
		"--change-file \"recipe:$recipes_path\"",
		"--change-file \"source:$source_path\"",
		"go run -buildvcs=false ./tools/cmd/validate-surface-dev-workflow --report \"$report_path\"",
		"tetra.surface.dev-workflow.v1",
		"surface-dev-workflow-v1",
		"fast rebuild",
		"no hot reload claim",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("Surface dev-loop gate missing current dev-workflow contract %q", want)
		}
	}
	for _, stale := range []string{
		"--template surface-dashboard",
		"--project \"$scaffold_dir\"",
		"--once",
		"--state \"$state_path\"",
		"validate-surface-dev-report",
		"tetra.surface.dev-loop.v1",
	} {
		if strings.Contains(script, stale) {
			t.Fatalf("Surface dev-loop gate still contains stale contract fragment %q", stale)
		}
	}
}

func TestReleaseSurfaceInspectorSmokeAndGateWiring(t *testing.T) {
	root := repoRoot(t)
	scriptPath := filepath.Join(root, "scripts", "release", "surface", "surface-inspector-smoke.sh")
	raw, err := os.ReadFile(scriptPath)
	if err != nil {
		t.Fatalf("read Surface inspector smoke script: %v", err)
	}
	script := normalizeShellContractText(string(raw))
	for _, want := range []string{
		"Usage: bash scripts/release/surface/surface-inspector-smoke.sh [--report-dir DIR]",
		"surface-inspector.json",
		"surface-inspector.html",
		"go run ./tools/cmd/surface-runtime-smoke --mode headless-block-system",
		"go run ./tools/cmd/surface-runtime-smoke --mode headless-morph",
		"go run ./tools/cmd/surface-runtime-smoke --mode headless-app-model",
		"go run ./tools/cmd/surface-runtime-smoke --mode headless-release-accessibility",
		"go run ./tools/cmd/surface-runtime-smoke --mode headless-block-events",
		"go run ./tools/cmd/surface-inspector",
		"go run ./tools/cmd/validate-surface-inspector --report \"$report_path\"",
		"tetra.surface.inspector.v1",
		"surface-inspector-v1",
		"static tool report",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("Surface inspector smoke script missing %q", want)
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
		"scripts/release/surface/surface-inspector-smoke.sh",
		"surface-inspector.json",
		"\"inspector\": \"surface-inspector-v1\"",
		"go run ./tools/cmd/validate-surface-inspector --report \"$report_dir/surface-inspector.json\"",
	} {
		if !strings.Contains(gate, want) {
			t.Fatalf("Surface release gate missing inspector wiring %q", want)
		}
	}
	assertOrderedFragments(t, gate,
		`surface-dev-workflow-smoke.sh`,
		`surface-inspector-smoke.sh`,
		`summary_path="$report_dir/surface-release-summary.json"`,
		`validate-surface-inspector --report "$report_dir/surface-inspector.json"`,
		`validate-surface-release-state --report-dir "$report_dir"`,
	)
}

func TestReleaseSurfaceAppModelSmokeAndGateWiring(t *testing.T) {
	root := repoRoot(t)
	scriptPath := filepath.Join(
		root,
		"scripts",
		"release",
		"surface",
		"surface-headless-app-model-smoke.sh",
	)
	raw, err := os.ReadFile(scriptPath)
	if err != nil {
		t.Fatalf("read Surface app-model smoke script: %v", err)
	}
	script := normalizeShellContractText(string(raw))
	for _, want := range []string{
		"Usage: bash scripts/release/surface/surface-headless-app-model-smoke.sh [--report-dir DIR]",
		"surface-headless-app-model.json",
		"go run ./tools/cmd/surface-runtime-smoke --mode headless-app-model",
		"--source examples/surface/toolkit/surface_app_model.tetra",
		"go run ./tools/cmd/validate-surface-runtime --report \"$report_path\" --release app-model",
		"tetra.surface.app-model.v1",
		"explicit command/reducer",
		"React hooks",
		"DOM event model",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("Surface app-model smoke script missing %q", want)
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
		"scripts/release/surface/surface-headless-app-model-smoke.sh",
		"surface-headless-app-model.json",
		"\"app_model\": \"explicit-command-reducer-v1\"",
	} {
		if !strings.Contains(gate, want) {
			t.Fatalf("Surface release gate missing app-model wiring %q", want)
		}
	}
	assertOrderedFragments(
		t,
		gate,
		`surface-headless-release-accessibility-smoke.sh`,
		`surface-headless-app-model-smoke.sh`,
		`summary_path="$report_dir/surface-release-summary.json"`,
		("validate-surface-runtime --report " +
			`"$report_dir/surface-release-summary.json" --release surface-v1`),
	)
}

func TestReleaseSurfaceLinuxAppShellSmokeAndGateWiring(t *testing.T) {
	root := repoRoot(t)
	scriptPath := filepath.Join(
		root,
		"scripts",
		"release",
		"surface",
		"surface-linux-x64-release-app-shell-smoke.sh",
	)
	raw, err := os.ReadFile(scriptPath)
	if err != nil {
		t.Fatalf("read Surface linux app-shell smoke script: %v", err)
	}
	script := normalizeShellContractText(string(raw))
	for _, want := range []string{
		("Usage: bash scripts/release/surface/surface-linux-x64-release-" +
			"app-shell-smoke.sh [--report-dir DIR]"),
		"surface-linux-x64-release-app-shell.json",
		"go run ./tools/cmd/surface-runtime-smoke --mode linux-x64-release-app-shell",
		"--source examples/surface/toolkit/surface_linux_app_shell_notes.tetra",
		"go run ./tools/cmd/validate-surface-runtime --report \"$report_path\" --release linux-app-shell",
		"go run ./tools/cmd/validate-surface-security-report --report \"$report_path\"",
		"go run ./tools/cmd/validate-surface-performance-budget --report \"$report_path\"",
		"tetra.surface.linux-app-shell.v1",
		"linux-app-shell-subset-v1",
		"electron feature ledger",
		"surface-security-permission-v1",
		"surface-performance-budget-v1",
		"startup/frame/memory/cache/framebuffer",
		"no faster-than-Electron claim",
		"capability-checked IPC/process boundaries",
		"local hashed asset/font/image",
		"multi-window notes",
		"lifecycle open/close/reopen",
		"resize/DPI/cursors",
		"file dialog",
		"file picker",
		"notification",
		"tray",
		"crash/error",
		"blocked-pass",
		"GTK/Qt/native widget UI",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("Surface linux app-shell smoke script missing %q", want)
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
		"scripts/release/surface/surface-linux-x64-release-app-shell-smoke.sh",
		"surface-linux-x64-release-app-shell.json",
		"\"linux_app_shell\": \"linux-app-shell-subset-v1\"",
		"\"app_shell_features\": \"electron-feature-ledger-v1\"",
		"\"security_permissions\": \"surface-security-permission-v1\"",
		"\"performance_budget\": \"surface-performance-budget-v1\"",
		("go run ./tools/cmd/validate-surface-security-report --report " +
			"\"$report_dir/surface-linux-x64-release-app-shell.json\""),
		("go run ./tools/cmd/validate-surface-performance-budget --report " +
			"\"$report_dir/surface-linux-x64-release-app-shell.json\""),
	} {
		if !strings.Contains(gate, want) {
			t.Fatalf("Surface release gate missing linux app-shell wiring %q", want)
		}
	}
	assertOrderedFragments(
		t,
		gate,
		`surface-linux-x64-release-window-smoke.sh`,
		`surface-linux-x64-release-app-shell-smoke.sh`,
		`summary_path="$report_dir/surface-release-summary.json"`,
		("validate-surface-runtime --report " +
			`"$report_dir/surface-release-summary.json" --release surface-v1`),
	)
}
