package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/validators/surfacemigration"
)

func TestSurfaceMigrationReportCommandAcceptsValidReport(t *testing.T) {
	dir := t.TempDir()
	report := commandMigrationReport()
	reportPath := filepath.Join(dir, "surface-migration-report.json")
	writeMigrationJSON(t, reportPath, report)

	var stdout, stderr bytes.Buffer
	code := runValidateSurfaceMigrationReport([]string{"--report", reportPath}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "surface migration report OK") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestSurfaceMigrationReportCommandRejectsBrokenV1Example(t *testing.T) {
	dir := t.TempDir()
	report := commandMigrationReport()
	report.Examples[0].Pass = false
	reportPath := filepath.Join(dir, "surface-migration-report.json")
	writeMigrationJSON(t, reportPath, report)

	var stdout, stderr bytes.Buffer
	code := runValidateSurfaceMigrationReport([]string{"--report", reportPath}, &stdout, &stderr)
	if code == 0 {
		t.Fatalf("expected nonzero exit, stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "v1 example") {
		t.Fatalf("stderr = %q, want v1 example rejection", stderr.String())
	}
}

func commandMigrationReport() surfacemigration.Report {
	return surfacemigration.Report{
		Schema:       surfacemigration.SchemaV1,
		Status:       "pass",
		Level:        surfacemigration.LevelSurfaceMigrationV1,
		Scope:        "surface-v1-widget-compat-to-block-morph",
		ReleaseScope: "PROD_STABLE_SCOPED_LINUX_WEB_APP_UI",
		GitHead:      "0123456789abcdef0123456789abcdef01234567",
		SameCommit:   true,
		Policy: surfacemigration.MigrationPolicy{
			CompatibilityLayer:            true,
			DocsRecommendBlockMorph:       true,
			WidgetsCoreFinalArchitecture:  false,
			DeprecationBeforeCoverage:     false,
			BreakV1ExamplesAllowed:        false,
			MigrationDiagnosticsAvailable: true,
		},
		Mappings: []surfacemigration.WidgetMapping{
			commandMigrationMapping("Panel", "panel", "column", "region_panel"),
			commandMigrationMapping("Button", "button", "row", "control_action"),
			commandMigrationMapping("TextBox", "textbox", "row", "field_text"),
			commandMigrationMapping("StatusText", "text", "fixed", "status_message"),
		},
		Examples: []surfacemigration.ExampleEvidence{
			commandMigrationExample("examples/surface_toolkit_form.tetra", "v1-widget", false, false),
			commandMigrationExample(
				"examples/surface_migration_widgets_to_block.tetra",
				"migration",
				true,
				true,
			),
		},
		Diagnostics: []surfacemigration.DiagnosticEvidence{
			commandMigrationDiagnostic(
				"surface.migration.use_block_morph",
				"new production UI should prefer Block/Morph recipes",
			),
			commandMigrationDiagnostic(
				"surface.migration.widgets_not_final_core",
				"widgets remain compatibility helpers",
			),
		},
		NegativeGuards: surfacemigration.NegativeGuards{
			WidgetsCoreFinalRejected:      true,
			BreakingV1ExamplesRejected:    true,
			MissingMappingRejected:        true,
			DeprecationBeforeCoverage:     true,
			MissingBlockMorphDocsRejected: true,
		},
		NonClaims: []string{
			"Widgets are not the core final architecture.",
			"No deprecation before production examples and gates cover replacement.",
			"No breaking Surface v1 examples without migration.",
			"New production UI should prefer Block/Morph recipes.",
		},
		Cases: []surfacemigration.CaseReport{
			commandMigrationCase("existing Surface v1 widget examples still pass", "positive"),
			commandMigrationCase("widgets map to Block/Morph recipes", "positive"),
			commandMigrationCase("widgets as core final architecture rejected", "negative"),
			commandMigrationCase("breaking v1 examples without migration rejected", "negative"),
		},
	}
}

func commandMigrationMapping(
	widget string,
	kind string,
	layout string,
	recipe string,
) surfacemigration.WidgetMapping {
	return surfacemigration.WidgetMapping{
		Widget:             widget,
		ComponentKind:      kind,
		BlockLayout:        layout,
		MorphRecipe:        recipe,
		CompatibilityLayer: true,
		BlockEquivalent:    true,
		MorphRecommended:   true,
	}
}

func commandMigrationExample(
	path string,
	kind string,
	usesBlock bool,
	usesMorph bool,
) surfacemigration.ExampleEvidence {
	return surfacemigration.ExampleEvidence{
		Path:        path,
		Kind:        kind,
		Ran:         true,
		Pass:        true,
		UsesWidgets: true,
		UsesBlock:   usesBlock,
		UsesMorph:   usesMorph,
	}
}

func commandMigrationDiagnostic(code string, message string) surfacemigration.DiagnosticEvidence {
	return surfacemigration.DiagnosticEvidence{Code: code, Message: message, Emitted: true}
}

func commandMigrationCase(name string, kind string) surfacemigration.CaseReport {
	return surfacemigration.CaseReport{Name: name, Kind: kind, Ran: true, Pass: true}
}

func writeMigrationJSON(t *testing.T, path string, value any) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}
