package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSurfaceInspectWritesSnapshot(t *testing.T) {
	dir := t.TempDir()
	reportPath := filepath.Join(dir, "surface-runtime.json")
	outPath := filepath.Join(dir, "surface-inspector.json")
	if err := os.WriteFile(reportPath, surfaceInspectorCLIReportJSON(t), 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}

	var stdout, stderr bytes.Buffer
	code := runCLI(
		[]string{"surface", "inspect", "--report", reportPath, "--out", outPath},
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf("exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "surface inspector snapshot") {
		t.Fatalf("stdout = %q, want snapshot write confirmation", stdout.String())
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	var snapshot struct {
		Schema       string `json:"schema"`
		Level        string `json:"level"`
		Source       string `json:"source"`
		ReleaseScope string `json:"release_scope"`
		Summary      struct {
			ComponentCount          int  `json:"component_count"`
			LayoutBoxCount          int  `json:"layout_box_count"`
			PaintLayerCount         int  `json:"paint_layer_count"`
			AccessibilityNodeCount  int  `json:"accessibility_node_count"`
			PerformanceCounterCount int  `json:"performance_counter_count"`
			DocsOnly                bool `json:"docs_only"`
		} `json:"summary"`
		SourceLocations []struct {
			ID   string `json:"id"`
			Path string `json:"path"`
			Line int    `json:"line"`
		} `json:"source_locations"`
	}
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatalf("unmarshal snapshot: %v\n%s", err, raw)
	}
	if snapshot.Schema != "tetra.surface.inspector-snapshot.v1" ||
		snapshot.Level != "surface-inspector-json-mvp-v1" {
		t.Fatalf("snapshot schema/level = %s/%s", snapshot.Schema, snapshot.Level)
	}
	if snapshot.Source != "examples/surface_counter.tetra" ||
		snapshot.ReleaseScope != "surface-v1-linux-web" {
		t.Fatalf("snapshot source/scope = %s/%s", snapshot.Source, snapshot.ReleaseScope)
	}
	if snapshot.Summary.ComponentCount != 2 ||
		snapshot.Summary.LayoutBoxCount == 0 ||
		snapshot.Summary.PaintLayerCount == 0 ||
		snapshot.Summary.AccessibilityNodeCount == 0 ||
		snapshot.Summary.PerformanceCounterCount == 0 ||
		snapshot.Summary.DocsOnly {
		t.Fatalf("snapshot summary = %#v, want real inspector views", snapshot.Summary)
	}
	if len(snapshot.SourceLocations) == 0 ||
		snapshot.SourceLocations[0].Path == "" ||
		snapshot.SourceLocations[0].Line <= 0 {
		t.Fatalf("source locations = %#v, want source mapping evidence", snapshot.SourceLocations)
	}
}

func TestSurfacePackagePacksGeneratedSurfaceProject(t *testing.T) {
	dir := t.TempDir()
	appDir := filepath.Join(dir, "SurfaceDesk")
	pkgPath := filepath.Join(dir, "surface-desk.tdx")

	var stdout, stderr bytes.Buffer
	if code := runCLI(
		[]string{"new", "surface-app", "--template", "dashboard", appDir},
		&stdout,
		&stderr,
	); code != 0 {
		t.Fatalf("new surface-app exit = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := runCLI(
		[]string{"surface", "package", appDir, "-o", pkgPath},
		&stdout,
		&stderr,
	); code != 0 {
		t.Fatalf("surface package exit = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "Packed: "+pkgPath) {
		t.Fatalf("stdout = %q, want package confirmation", stdout.String())
	}
	if _, err := os.Stat(pkgPath); err != nil {
		t.Fatalf("expected package file: %v", err)
	}

	outDir := filepath.Join(dir, "unpacked")
	stdout.Reset()
	stderr.Reset()
	if code := runCLI([]string{"eco", "unpack", pkgPath, "-C", outDir}, &stdout, &stderr); code != 0 {
		t.Fatalf("eco unpack exit = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	for _, rel := range []string{"Capsule.t4", "src/main.tetra", "surface-template.json"} {
		if _, err := os.Stat(filepath.Join(outDir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected bundled %s: %v", rel, err)
		}
	}
}

func surfaceInspectorCLIReportJSON(t *testing.T) []byte {
	t.Helper()

	raw, err := json.Marshal(surfaceInspectorCLIReport())
	if err != nil {
		t.Fatalf("marshal surface inspector fixture: %v", err)
	}
	return raw
}

func surfaceInspectorCLIReport() map[string]any {
	return map[string]any{
		"schema":         "tetra.surface.runtime.v1",
		"status":         "pass",
		"target":         "headless",
		"host":           "linux-x64",
		"runtime":        "surface-headless",
		"surface_schema": "tetra.surface.v1",
		"host_abi":       "tetra.surface.host-abi.v1",
		"host_evidence":  surfaceInspectorHostEvidence(),
		"source":         "examples/surface_counter.tetra",
		"processes":      surfaceInspectorProcesses(),
		"artifacts":      surfaceInspectorArtifacts(),
		"artifact_scan": map[string]any{
			"root":            "/tmp/surface-artifacts",
			"files_checked":   2,
			"forbidden_paths": []string{},
			"pass":            true,
		},
		"components":        surfaceInspectorComponents(),
		"events":            surfaceInspectorEvents(),
		"frames":            surfaceInspectorFrames(),
		"state_transitions": surfaceInspectorStateTransitions(),
		"cases":             surfaceInspectorCases(),
	}
}

func surfaceInspectorHostEvidence() map[string]any {
	return map[string]any{
		"level":                        "deterministic-headless",
		"backend":                      "software-rgba",
		"framebuffer":                  true,
		"real_window":                  false,
		"native_input":                 false,
		"user_facing_platform_widgets": false,
	}
}

func surfaceInspectorProcesses() []map[string]any {
	return []map[string]any{
		{
			"name": "tetra build",
			"kind": "build",
			"path": "tetra build --target linux-x64 examples/surface_counter.tetra " +
				"-o /tmp/surface-artifacts/surface-counter",
			"ran":       true,
			"pass":      true,
			"exit_code": 0,
		},
		{
			"name":               "surface component app",
			"kind":               "app",
			"path":               "/tmp/surface-artifacts/surface-counter",
			"ran":                true,
			"pass":               true,
			"exit_code":          1,
			"expected_exit_code": 1,
		},
		{
			"name":      "surface headless runtime",
			"kind":      "runtime",
			"path":      "tools/cmd/surface-runtime-smoke",
			"ran":       true,
			"pass":      true,
			"exit_code": 0,
		},
	}
}

func surfaceInspectorArtifacts() []map[string]any {
	return []map[string]any{
		{
			"kind":   "component-app",
			"path":   "/tmp/surface-artifacts/surface-counter",
			"sha256": "sha256:" + strings.Repeat("a", 64),
			"size":   49172,
		},
		{
			"kind":   "runner-trace",
			"path":   "/tmp/surface-artifacts/surface-runner-trace.json",
			"sha256": "sha256:" + strings.Repeat("c", 64),
			"size":   409,
		},
	}
}

func surfaceInspectorComponents() []map[string]any {
	return []map[string]any{
		{
			"id":        "CounterApp",
			"type":      "examples.surface_counter.CounterApp",
			"bounds":    surfaceInspectorRect(0, 0, 320, 200),
			"abilities": surfaceInspectorAbilities(),
			"state": map[string]string{
				"count":              "1",
				"text_count":         "1",
				"accessibility_role": "button",
			},
		},
		{
			"id":        "CounterButton",
			"type":      "examples.surface_counter.CounterButton",
			"parent":    "CounterApp",
			"bounds":    surfaceInspectorRect(32, 80, 160, 48),
			"abilities": surfaceInspectorAbilities(),
			"state": map[string]string{
				"pressed":            "false",
				"focused":            "true",
				"text_len_seen":      "2",
				"accessibility_role": "button",
				"label":              "Counter",
			},
		},
	}
}

func surfaceInspectorAbilities() []string {
	return []string{"measure", "layout", "draw", "event", "focus", "text", "accessibility"}
}

func surfaceInspectorRect(x, y, w, h int) map[string]int {
	return map[string]int{"x": x, "y": y, "w": w, "h": h}
}

func surfaceInspectorEvents() []map[string]any {
	return []map[string]any{
		{
			"order":            1,
			"kind":             "none",
			"target_component": "CounterApp",
			"dispatch_path":    []string{"CounterApp"},
			"handled":          false,
			"pass":             true,
			"x":                0,
			"y":                0,
			"before_state":     map[string]string{"CounterApp.count": "0"},
			"after_state":      map[string]string{"CounterApp.count": "0"},
		},
		{
			"order":            2,
			"kind":             "mouse_up",
			"target_component": "CounterButton",
			"dispatch_path":    []string{"CounterApp", "CounterButton"},
			"handled":          true,
			"pass":             true,
			"x":                48,
			"y":                96,
			"key":              0,
			"width":            320,
			"height":           200,
			"timestamp_ms":     0,
			"buffer_slots":     []int{5, 48, 96, 1, 0, 320, 200, 0, 0},
			"before_state": map[string]string{
				"CounterApp.count":      "0",
				"CounterButton.pressed": "false",
			},
			"after_state": map[string]string{
				"CounterApp.count":      "1",
				"CounterButton.pressed": "false",
			},
		},
		{
			"order":            3,
			"kind":             "text_input",
			"target_component": "CounterButton",
			"dispatch_path":    []string{"CounterApp", "CounterButton"},
			"handled":          true,
			"pass":             true,
			"x":                0,
			"y":                0,
			"key":              0,
			"width":            320,
			"height":           200,
			"timestamp_ms":     1,
			"text_len":         2,
			"text_bytes_hex":   "4f4b",
			"buffer_slots":     []int{8, 0, 0, 0, 0, 320, 200, 1, 2},
			"before_state": map[string]string{
				"CounterApp.text_count":       "0",
				"CounterButton.text_len_seen": "0",
			},
			"after_state": map[string]string{
				"CounterApp.text_count":       "1",
				"CounterButton.text_len_seen": "2",
			},
		},
	}
}

func surfaceInspectorFrames() []map[string]any {
	return []map[string]any{
		{
			"order":     1,
			"width":     320,
			"height":    200,
			"stride":    1280,
			"checksum":  strings.Repeat("1", 64),
			"presented": true,
		},
		{
			"order":     2,
			"width":     320,
			"height":    200,
			"stride":    1280,
			"checksum":  strings.Repeat("2", 64),
			"presented": true,
		},
	}
}

func surfaceInspectorStateTransitions() []map[string]any {
	return []map[string]any{
		{
			"order":     1,
			"component": "CounterApp",
			"field":     "count",
			"before":    "0",
			"after":     "1",
			"cause":     "mouse_up",
		},
		{
			"order":     2,
			"component": "CounterApp",
			"field":     "text_count",
			"before":    "0",
			"after":     "1",
			"cause":     "text_input",
		},
	}
}

func surfaceInspectorCases() []map[string]any {
	cases := []map[string]any{}
	for _, name := range []string{
		"pure Tetra component app",
		"headless event dispatch",
		"headless framebuffer checksum",
		"headless actual runner trace",
		"host-provided pointer event dispatch",
		"host event buffer poll_event",
		"pre/post event frame sequence",
		"component hierarchy dispatch",
		"component text input scalar dispatch",
		"host text payload buffer",
		"component focus dispatch",
		"component accessibility metadata",
		"no legacy UI sidecar artifacts",
		"state transition",
	} {
		cases = append(cases, map[string]any{
			"name": name,
			"kind": "positive",
			"ran":  true,
			"pass": true,
		})
	}
	cases = append(cases, map[string]any{
		"name":           "reject legacy UI evidence",
		"kind":           "negative",
		"ran":            true,
		"pass":           true,
		"expected_error": "legacy UI evidence rejected",
	})
	return cases
}
