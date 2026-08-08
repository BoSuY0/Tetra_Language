package release_gate_wiring

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseSurfaceI18nSmokeAndGateWiring(t *testing.T) {
	root := repoRoot(t)
	scriptPath := filepath.Join(root, "scripts", "release", "surface", "surface-i18n-smoke.sh")
	raw, err := os.ReadFile(scriptPath)
	if err != nil {
		t.Fatalf("read Surface i18n smoke script: %v", err)
	}
	script := normalizeShellContractText(string(raw))
	for _, want := range []string{
		"Usage: bash scripts/release/surface/surface-i18n-smoke.sh [--report-dir DIR]",
		"surface-i18n.json",
		"surface_reference_localized_form.tetra",
		"go run ./cli/cmd/tetra check \"$source_path\"",
		"go run ./cli/cmd/tetra build --target linux-x64 -o \"$linux_binary\" \"$source_path\"",
		"tetra.surface.i18n.v1",
		"surface-i18n-v1",
		"fallback_locale",
		"missing_key_diagnostic",
		"format_hooks",
		"rtl-placeholder-without-full-bidi-shaping-v1",
		"no_full_bidi_claim",
		"go run ./tools/cmd/validate-surface-i18n --report \"$report_path\"",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("Surface i18n smoke script missing %q", want)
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
		"scripts/release/surface/surface-i18n-smoke.sh",
		"surface-i18n.json",
		"\"i18n_localization\": \"surface-i18n-v1\"",
		"go run ./tools/cmd/validate-surface-i18n --report \"$report_dir/surface-i18n.json\"",
	} {
		if !strings.Contains(gate, want) {
			t.Fatalf("Surface release gate missing i18n wiring %q", want)
		}
	}
	assertOrderedFragments(t, gate,
		`surface-crash-report-smoke.sh`,
		`surface-i18n-smoke.sh`,
		`surface-widget-migration-smoke.sh`,
		`summary_path="$report_dir/surface-release-summary.json"`,
		`validate-surface-crash-report --report "$report_dir/surface-crash-report.json"`,
		`validate-surface-i18n --report "$report_dir/surface-i18n.json"`,
		`validate-surface-widget-migration --report "$report_dir/surface-widget-migration.json"`,
		`validate-surface-release-state --report-dir "$report_dir"`,
	)
}

func TestReleaseSurfaceWidgetMigrationSmokeAndGateWiring(t *testing.T) {
	root := repoRoot(t)
	scriptPath := filepath.Join(
		root,
		"scripts",
		"release",
		"surface",
		"surface-widget-migration-smoke.sh",
	)
	raw, err := os.ReadFile(scriptPath)
	if err != nil {
		t.Fatalf("read Surface widget migration smoke script: %v", err)
	}
	script := normalizeShellContractText(string(raw))
	for _, want := range []string{
		"Usage: bash scripts/release/surface/surface-widget-migration-smoke.sh [--report-dir DIR]",
		"surface-widget-migration.json",
		"surface_reference_migration.tetra",
		"core_widgets_smoke.tetra",
		"go run ./cli/cmd/tetra check \"$source_path\"",
		"go run ./cli/cmd/tetra build --target linux-x64 -o \"$linux_binary\" \"$source_path\"",
		"tetra.surface.widget-migration.v1",
		"surface-widget-migration-v1",
		"lib.core.widgets",
		"Panel",
		"Button",
		"TextBox",
		"recipe_region_panel",
		"recipe_control_action",
		"recipe_field_text",
		"block_only_core_primitive",
		"no_future_core_primitive_promotion",
		"go run ./tools/cmd/validate-surface-widget-migration --report \"$report_path\"",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("Surface widget migration smoke script missing %q", want)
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
		"scripts/release/surface/surface-widget-migration-smoke.sh",
		"surface-widget-migration.json",
		"\"widget_migration\": \"surface-widget-migration-v1\"",
		("go run ./tools/cmd/validate-surface-widget-migration --report " +
			"\"$report_dir/surface-widget-migration.json\""),
	} {
		if !strings.Contains(gate, want) {
			t.Fatalf("Surface release gate missing widget migration wiring %q", want)
		}
	}
	assertOrderedFragments(t, gate,
		`surface-i18n-smoke.sh`,
		`surface-widget-migration-smoke.sh`,
		`summary_path="$report_dir/surface-release-summary.json"`,
		`validate-surface-i18n --report "$report_dir/surface-i18n.json"`,
		`validate-surface-widget-migration --report "$report_dir/surface-widget-migration.json"`,
		`validate-surface-release-state --report-dir "$report_dir"`,
	)
}

func TestReleaseSurfaceCrashReportSmokeAndGateWiring(t *testing.T) {
	root := repoRoot(t)
	scriptPath := filepath.Join(
		root,
		"scripts",
		"release",
		"surface",
		"surface-crash-report-smoke.sh",
	)
	raw, err := os.ReadFile(scriptPath)
	if err != nil {
		t.Fatalf("read Surface crash report smoke script: %v", err)
	}
	script := normalizeShellContractText(string(raw))
	for _, want := range []string{
		"Usage: bash scripts/release/surface/surface-crash-report-smoke.sh [--report-dir DIR]",
		"surface-crash-report.json",
		"surface_reference_command_palette.tetra",
		"go run ./cli/cmd/tetra build --target linux-x64 -o \"$linux_binary\" \"$source_path\"",
		"command_failure",
		"host_crash",
		"restart_recovery",
		"tetra.surface.diagnostic.v1",
		"surface-non-user-data-diagnostics-v1",
		"surface-diagnostic-redaction-v1",
		"scoped-linux-x64-process-restart-v1",
		"no_restart_claim_without_evidence",
		"no_electron_crash_reporter_dependency",
		"go run ./tools/cmd/validate-surface-crash-report --report \"$report_path\"",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("Surface crash report smoke script missing %q", want)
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
		"scripts/release/surface/surface-crash-report-smoke.sh",
		"surface-crash-report.json",
		"\"crash_reporting\": \"surface-crash-report-v1\"",
		("go run ./tools/cmd/validate-surface-crash-report --report " +
			"\"$report_dir/surface-crash-report.json\""),
	} {
		if !strings.Contains(gate, want) {
			t.Fatalf("Surface release gate missing crash report wiring %q", want)
		}
	}
	assertOrderedFragments(t, gate,
		`surface-package-smoke.sh`,
		`surface-crash-report-smoke.sh`,
		`summary_path="$report_dir/surface-release-summary.json"`,
		`validate-surface-package --report "$report_dir/surface-package.json"`,
		`validate-surface-crash-report --report "$report_dir/surface-crash-report.json"`,
		`validate-surface-release-state --report-dir "$report_dir"`,
	)
}
