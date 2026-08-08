package surfaceinspector

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestValidateSnapshotAcceptsDeveloperInspectorEvidence(t *testing.T) {
	raw := mustMarshalSnapshotForTest(t, validSnapshotForTest())
	if err := ValidateSnapshot(raw); err != nil {
		t.Fatalf("ValidateSnapshot failed: %v\n%s", err, raw)
	}
}

func TestValidateSnapshotRejectsMissingSourceLocations(t *testing.T) {
	snapshot := validSnapshotForTest()
	snapshot.SourceLocations = nil
	raw := mustMarshalSnapshotForTest(t, snapshot)

	err := ValidateSnapshot(raw)
	if err == nil || !strings.Contains(err.Error(), "source_locations") {
		t.Fatalf("ValidateSnapshot error = %v, want source_locations rejection", err)
	}
}

func TestValidateSnapshotRejectsDocsOnlyTree(t *testing.T) {
	snapshot := validSnapshotForTest()
	snapshot.Summary.DocsOnly = true
	snapshot.NegativeGuards.DocsOnlyTreeRejected = false
	raw := mustMarshalSnapshotForTest(t, snapshot)

	err := ValidateSnapshot(raw)
	if err == nil || !strings.Contains(err.Error(), "docs-only") {
		t.Fatalf("ValidateSnapshot error = %v, want docs-only rejection", err)
	}
}

func TestValidateSnapshotRejectsMissingPerformanceCounters(t *testing.T) {
	snapshot := validSnapshotForTest()
	snapshot.PerformanceCounters = nil
	raw := mustMarshalSnapshotForTest(t, snapshot)

	err := ValidateSnapshot(raw)
	if err == nil || !strings.Contains(err.Error(), "performance_counters") {
		t.Fatalf("ValidateSnapshot error = %v, want performance_counters rejection", err)
	}
}

func mustMarshalSnapshotForTest(t *testing.T, snapshot Snapshot) []byte {
	t.Helper()
	raw, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		t.Fatalf("marshal snapshot: %v", err)
	}
	return raw
}

func validSnapshotForTest() Snapshot {
	return Snapshot{
		Schema:              SchemaV1,
		Level:               LevelV1,
		Source:              "examples/surface_block_system.tetra",
		Target:              "headless",
		Runtime:             "surface-headless",
		ReleaseScope:        ReleaseScopeSurfaceV1LinuxWeb,
		GeneratedFrom:       validSnapshotGeneratedFromForTest(),
		Summary:             validSummaryForTest(),
		BlockTree:           validBlockTreeForTest(),
		MorphResolution:     validMorphResolutionForTest(),
		LayoutBoxes:         validLayoutBoxesForTest(),
		PaintLayers:         validPaintLayersForTest(),
		Events:              validEventsForTest(),
		Focus:               validFocusForTest(),
		Accessibility:       validAccessibilityForTest(),
		PerformanceCounters: validPerformanceCountersForTest(),
		SourceLocations:     validSourceLocationsForTest(),
		Diagnostics:         validDiagnosticsForTest(),
		NegativeGuards:      validNegativeGuardsForTest(),
		NonClaims:           validNonClaimsForTest(),
	}
}

func validSnapshotGeneratedFromForTest() string {
	return "reports/surface-prod/P23-inspector/headless/surface-headless-block-system.json"
}

func validSummaryForTest() Summary {
	return Summary{
		ComponentCount:          2,
		LayoutBoxCount:          2,
		PaintLayerCount:         2,
		EventCount:              1,
		FocusCount:              1,
		AccessibilityNodeCount:  1,
		PerformanceCounterCount: 2,
		SourceLocationCount:     12,
		DocsOnly:                false,
	}
}

func validBlockTreeForTest() []BlockNode {
	return []BlockNode{
		{
			ID:               "BlockSystemApp",
			Type:             "examples.surface_block_system.BlockSystemApp",
			Path:             []string{"BlockSystemApp"},
			Bounds:           Rect{X: 0, Y: 0, W: 320, H: 200},
			SourceLocationID: "src-block-root",
			LayoutBoxID:      "layout-BlockSystemApp",
		},
		{
			ID:               "SubmitBlock",
			Type:             "lib.core.block.Button",
			Parent:           "BlockSystemApp",
			Path:             []string{"BlockSystemApp", "SubmitBlock"},
			Bounds:           Rect{X: 24, Y: 32, W: 128, H: 44},
			SourceLocationID: "src-block-submit",
			LayoutBoxID:      "layout-SubmitBlock",
		},
	}
}

func validMorphResolutionForTest() MorphResolution {
	return MorphResolution{
		Present:              true,
		Schema:               "tetra.surface.morph.style-graph.v1",
		Capsule:              "examples.surface_morph_command_palette",
		TokenCount:           8,
		MaterialCount:        4,
		RecipeCount:          11,
		MotionPresetCount:    2,
		SourceLocationID:     "src-morph-resolution",
		ResolutionDiagnostic: "typed style graph resolved before Block emission",
	}
}

func validLayoutBoxesForTest() []LayoutBox {
	return []LayoutBox{
		{
			ID:               "layout-BlockSystemApp",
			BlockID:          "BlockSystemApp",
			Rect:             Rect{X: 0, Y: 0, W: 320, H: 200},
			Mode:             "root",
			SourceLocationID: "src-layout-root",
		},
		{
			ID:               "layout-SubmitBlock",
			BlockID:          "SubmitBlock",
			Rect:             Rect{X: 24, Y: 32, W: 128, H: 44},
			Mode:             "block",
			SourceLocationID: "src-layout-submit",
		},
	}
}

func validPaintLayersForTest() []PaintLayer {
	return []PaintLayer{
		{
			ID:               "paint-root",
			BlockID:          "BlockSystemApp",
			Kind:             "fill",
			Checksum:         "sha256:" + strings.Repeat("a", 64),
			SourceLocationID: "src-paint-root",
		},
		{
			ID:               "paint-submit",
			BlockID:          "SubmitBlock",
			Kind:             "border",
			Checksum:         "sha256:" + strings.Repeat("b", 64),
			SourceLocationID: "src-paint-submit",
		},
	}
}

func validEventsForTest() []Event {
	return []Event{{
		Order:            1,
		Kind:             "mouse_up",
		TargetComponent:  "SubmitBlock",
		Handled:          true,
		SourceLocationID: "src-event-submit",
	}}
}

func validFocusForTest() Focus {
	return Focus{
		Order:            []string{"SubmitBlock"},
		FocusedID:        "SubmitBlock",
		SourceLocationID: "src-focus-submit",
	}
}

func validAccessibilityForTest() []AccessibilityNode {
	return []AccessibilityNode{{
		ID:               "a11y-submit",
		Role:             "button",
		Name:             "Submit",
		SourceLocationID: "src-a11y-submit",
	}}
}

func validPerformanceCountersForTest() []PerformanceCounter {
	return []PerformanceCounter{
		{
			Name:             "component_count",
			Value:            2,
			Unit:             "count",
			SourceLocationID: "src-perf-component",
		},
		{
			Name:             "frame_count",
			Value:            3,
			Unit:             "count",
			SourceLocationID: "src-perf-frame",
		},
	}
}

func validSourceLocationsForTest() []SourceLocation {
	return []SourceLocation{
		testSourceLocation("src-block-root", 1, "block"),
		testSourceLocation("src-block-submit", 2, "block"),
		testSourceLocation("src-morph-resolution", 3, "morph"),
		testSourceLocation("src-layout-root", 4, "layout"),
		testSourceLocation("src-layout-submit", 5, "layout"),
		testSourceLocation("src-paint-root", 6, "paint"),
		testSourceLocation("src-paint-submit", 7, "paint"),
		testSourceLocation("src-event-submit", 8, "event"),
		testSourceLocation("src-focus-submit", 9, "focus"),
		testSourceLocation("src-a11y-submit", 10, "accessibility"),
		testSourceLocation("src-perf-component", 11, "performance"),
		testSourceLocation("src-perf-frame", 12, "performance"),
	}
}

func validDiagnosticsForTest() []Diagnostic {
	return []Diagnostic{{
		Code: "surface.inspector.snapshot",
		Message: "developer inspector snapshot captures Block tree, " +
			"Morph style resolution, layout, paint, events, focus, " +
			"accessibility, and counters",
		SourceLocationID: "src-block-root",
	}}
}

func validNegativeGuardsForTest() NegativeGuards {
	return NegativeGuards{
		DocsOnlyTreeRejected:                  true,
		MissingSourceLocationsRejected:        true,
		MissingLayoutBoxesRejected:            true,
		MissingAccessibilityViewRejected:      true,
		MissingPerformanceCountersRejected:    true,
		MissingTargetRuntimeEvidenceRejected:  true,
		MissingEventFocusInspectionRejected:   true,
		MissingPaintLayerInspectionRejected:   true,
		MissingMorphResolutionInspectionGuard: true,
	}
}

func validNonClaimsForTest() []string {
	return []string{
		"interactive devtools UI",
		"perfect source maps",
		"production profiler",
		"browser devtools parity",
	}
}

func testSourceLocation(id string, line int, kind string) SourceLocation {
	return SourceLocation{
		ID:     id,
		Path:   "examples/surface_block_system.tetra",
		Line:   line,
		Column: 1,
		Kind:   kind,
	}
}
