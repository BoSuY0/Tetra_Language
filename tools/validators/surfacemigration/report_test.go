package surfacemigration

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSurfaceMigrationValidateReportAcceptsCompatibilityEvidence(t *testing.T) {
	if err := ValidateReport(mustReportJSON(t, validMigrationReport())); err != nil {
		t.Fatalf("ValidateReport returned error: %v", err)
	}
}

func TestSurfaceMigrationValidateReportRejectsWidgetsAsCoreFinalArchitecture(t *testing.T) {
	report := validMigrationReport()
	report.Policy.WidgetsCoreFinalArchitecture = true
	report.NegativeGuards.WidgetsCoreFinalRejected = false

	err := ValidateReport(mustReportJSON(t, report))
	if err == nil {
		t.Fatal("expected widgets-as-core-final-architecture claim to be rejected")
	}
	if !strings.Contains(err.Error(), "core final architecture") {
		t.Fatalf("error = %q, want core final architecture rejection", err.Error())
	}
}

func TestSurfaceMigrationValidateReportRejectsBrokenV1Examples(t *testing.T) {
	report := validMigrationReport()
	report.Examples[0].Pass = false
	report.NegativeGuards.BreakingV1ExamplesRejected = false

	err := ValidateReport(mustReportJSON(t, report))
	if err == nil {
		t.Fatal("expected broken v1 example to be rejected")
	}
	if !strings.Contains(err.Error(), "v1 example") {
		t.Fatalf("error = %q, want v1 example rejection", err.Error())
	}
}

func TestSurfaceMigrationValidateReportRejectsMissingBlockMorphRecommendation(t *testing.T) {
	report := validMigrationReport()
	report.Policy.DocsRecommendBlockMorph = false

	err := ValidateReport(mustReportJSON(t, report))
	if err == nil {
		t.Fatal("expected missing Block/Morph recommendation to be rejected")
	}
	if !strings.Contains(err.Error(), "Block/Morph") {
		t.Fatalf("error = %q, want Block/Morph recommendation rejection", err.Error())
	}
}

func validMigrationReport() Report {
	return Report{
		Schema:       SchemaV1,
		Status:       "pass",
		Level:        LevelSurfaceMigrationV1,
		Scope:        "surface-v1-widget-compat-to-block-morph",
		ReleaseScope: "PROD_STABLE_SCOPED_LINUX_WEB_APP_UI",
		GitHead:      "0123456789abcdef0123456789abcdef01234567",
		SameCommit:   true,
		Policy: MigrationPolicy{
			CompatibilityLayer:            true,
			DocsRecommendBlockMorph:       true,
			WidgetsCoreFinalArchitecture:  false,
			DeprecationBeforeCoverage:     false,
			BreakV1ExamplesAllowed:        false,
			MigrationDiagnosticsAvailable: true,
		},
		Mappings: []WidgetMapping{
			validMigrationMapping("Panel", "panel", "column", "region_panel"),
			validMigrationMapping("Button", "button", "row", "control_action"),
			validMigrationMapping("TextBox", "textbox", "row", "field_text"),
			validMigrationMapping("StatusText", "text", "fixed", "status_message"),
		},
		Examples: []ExampleEvidence{
			validMigrationExample("examples/surface_toolkit_form.tetra", "v1-widget", false, false),
			validMigrationExample(
				"examples/surface_migration_widgets_to_block.tetra",
				"migration",
				true,
				true,
			),
		},
		Diagnostics: []DiagnosticEvidence{
			validMigrationDiagnostic(
				"surface.migration.use_block_morph",
				"new production UI should prefer Block/Morph recipes",
			),
			validMigrationDiagnostic(
				"surface.migration.widgets_not_final_core",
				"widgets remain compatibility helpers",
			),
		},
		NegativeGuards: NegativeGuards{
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
		Cases: []CaseReport{
			validMigrationCase("existing Surface v1 widget examples still pass", "positive"),
			validMigrationCase("widgets map to Block/Morph recipes", "positive"),
			validMigrationCase("widgets as core final architecture rejected", "negative"),
			validMigrationCase("breaking v1 examples without migration rejected", "negative"),
		},
	}
}

func validMigrationMapping(widget string, kind string, layout string, recipe string) WidgetMapping {
	return WidgetMapping{
		Widget:             widget,
		ComponentKind:      kind,
		BlockLayout:        layout,
		MorphRecipe:        recipe,
		CompatibilityLayer: true,
		BlockEquivalent:    true,
		MorphRecommended:   true,
	}
}

func validMigrationExample(
	path string,
	kind string,
	usesBlock bool,
	usesMorph bool,
) ExampleEvidence {
	return ExampleEvidence{
		Path:        path,
		Kind:        kind,
		Ran:         true,
		Pass:        true,
		UsesWidgets: true,
		UsesBlock:   usesBlock,
		UsesMorph:   usesMorph,
	}
}

func validMigrationDiagnostic(code string, message string) DiagnosticEvidence {
	return DiagnosticEvidence{Code: code, Message: message, Emitted: true}
}

func validMigrationCase(name string, kind string) CaseReport {
	return CaseReport{Name: name, Kind: kind, Ran: true, Pass: true}
}

func mustReportJSON(t *testing.T, report Report) []byte {
	t.Helper()
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
