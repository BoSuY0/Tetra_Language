package structure

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestReleaseSurfaceSmokeScriptsUseStrictReleaseValidation(t *testing.T) {
	root := repoRoot(t)
	scripts, err := filepath.Glob(
		filepath.Join(root, "scripts", "release", "surface", "*release*.sh"),
	)
	if err != nil {
		t.Fatalf("glob Surface release scripts: %v", err)
	}
	if len(scripts) == 0 {
		t.Fatalf("no Surface release scripts matched")
	}
	for _, script := range scripts {
		raw, err := os.ReadFile(script)
		if err != nil {
			t.Fatalf("read Surface release script %s: %v", script, err)
		}
		text := string(raw)
		if strings.Contains(text, "validate-surface-runtime") &&
			!strings.Contains(text, "--release ") {
			t.Fatalf(
				"Surface release script %s validates runtime reports without a strict --release selector",
				script,
			)
		}
		if strings.Contains(text, `--report ""`) {
			t.Fatalf("Surface release script %s has empty --report argument", script)
		}
	}
}

func TestReleaseSurfaceAPIStabilityGateDocumentsStableAPIChecks(t *testing.T) {
	root := repoRoot(t)
	path := filepath.Join(root, "scripts", "release", "surface", "api-stability-gate.sh")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read Surface API stability gate: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"Usage: bash scripts/release/surface/api-stability-gate.sh [--report-dir DIR]",
		"lib.core.surface",
		"lib.core.draw",
		"lib.core.component",
		"lib.core.widgets",
		"lib.core.accessibility",
		"lib.core.text",
		"lib.core.style",
		"stable_module_pattern='^module lib\\.core\\.'",
		"stable_module_pattern+='(surface|draw|component|widgets|accessibility|text|style)$'",
		`rg -n "$stable_module_pattern" lib/core`,
		"rg -n '^module lib\\.core\\..*(experimental|v[0-9]+|_[vV][0-9]+)' lib/core",
		"rg -n '^import lib\\.experimental(\\.|$)' examples/surface/release/surface_release_*.tetra",
		"go run -buildvcs=false ./cli/cmd/tetra doc lib/core examples",
		"go run -buildvcs=false ./tools/cmd/validate-api-docs --docs",
		"go run ./tools/cmd/validate-manifest --manifest docs/generated/manifest.json",
		"go run ./tools/cmd/verify-docs --manifest docs/generated/manifest.json",
		"public-surface-api-summary.txt",
		`"public_api_summary": "public-surface-api-summary.txt"`,
		"surface-api-stability-summary.json",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("Surface API stability gate missing %q", want)
		}
	}
}

func TestReleaseSurfaceExamplesExistAndUseStableCoreModules(t *testing.T) {
	root := repoRoot(t)
	examples := []struct {
		path string
		want []string
	}{
		{
			path: "examples/surface/release/surface_release_counter.tetra",
			want: []string{
				"import lib.core.widgets as widgets",
				"import lib.core.style as style",
				"import lib.core.accessibility as accessibility",
				"examples.surface.release.surface_release_counter",
				"surface.open",
				"surface.present",
				"event_mouse_up",
				"event_key_down",
				"event_resize",
				"accessibility.value_name",
			},
		},
		{
			path: "examples/surface/release/surface_release_form.tetra",
			want: []string{
				"import lib.core.widgets as widgets",
				"import lib.core.style as style",
				"widgets.add_textbox",
				"widgets.add_checkbox",
				"widgets.add_scroll",
				"widgets.status_text_init",
			},
		},
		{
			path: "examples/surface/release/surface_release_text_input.tetra",
			want: []string{
				"import lib.core.text as text",
				"clipboard_write_text",
				"clipboard_read_text_into",
				"poll_composition",
				"composition_clear",
			},
		},
		{
			path: "examples/surface/release/surface_release_accessibility.tetra",
			want: []string{
				"import lib.core.widgets as widgets",
				"import lib.core.accessibility as accessibility",
				"add_accessible_textbox",
				"add_accessible_button",
				"validate_settings_counts",
			},
		},
	}
	for _, example := range examples {
		raw, err := os.ReadFile(filepath.Join(root, example.path))
		if err != nil {
			t.Fatalf("read Surface release example %s: %v", example.path, err)
		}
		text := string(raw)
		for _, want := range example.want {
			if !strings.Contains(text, want) {
				t.Fatalf("Surface release example %s missing %q", example.path, want)
			}
		}
		if strings.Contains(text, "import lib.experimental.") {
			t.Fatalf("Surface release example %s imports lib.experimental.*", example.path)
		}
	}
}

func TestReleaseSurfaceExamplesRejectFakePromotionSources(t *testing.T) {
	root := repoRoot(t)
	examples, err := filepath.Glob(
		filepath.Join(root, "examples", "surface", "release", "surface_release_*.tetra"),
	)
	if err != nil {
		t.Fatalf("glob Surface release examples: %v", err)
	}
	if len(examples) == 0 {
		t.Fatalf("no Surface release examples found")
	}

	localDemoWidgetStruct := regexp.MustCompile(
		`(?m)^struct\s+\w*(Button|TextBox|Row|Column|Panel|Scroll|Checkbox)\w*\s*:`,
	)
	manualTreeWrite := regexp.MustCompile(
		`(?m)\.(id|parent_id|rect|first_child|child_count|flags)\s*=`,
	)
	for _, path := range examples {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatalf("relpath Surface release example %s: %v", path, err)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read Surface release example %s: %v", rel, err)
		}
		text := string(raw)
		lower := strings.ToLower(text)
		for _, want := range []string{
			"import lib.core.widgets as widgets",
			"import lib.core.style as style",
		} {
			if !strings.Contains(text, want) {
				t.Fatalf("Surface release example %s missing anti-fake import %q", rel, want)
			}
		}
		if strings.Contains(rel, "text_input") &&
			!strings.Contains(text, "import lib.core.text as text") {
			t.Fatalf("Surface text/input release example %s must import lib.core.text", rel)
		}
		if strings.Contains(text, "accessibility.") &&
			!strings.Contains(text, "import lib.core.accessibility as accessibility") {
			t.Fatalf(
				"Surface accessibility release example %s must import lib.core.accessibility",
				rel,
			)
		}
		if match := localDemoWidgetStruct.FindString(text); match != "" {
			t.Fatalf(
				"Surface release example %s defines local demo widget struct %q",
				rel,
				strings.TrimSpace(match),
			)
		}
		if strings.Contains(text, "component.TreeNode(") {
			t.Fatalf(
				"Surface release example %s manually constructs component.TreeNode structural evidence",
				rel,
			)
		}
		if match := manualTreeWrite.FindString(text); match != "" {
			t.Fatalf(
				"Surface release example %s writes TreeNode structural field %q manually",
				rel,
				match,
			)
		}
		for _, forbidden := range []string{
			"react",
			"vue",
			"svelte",
			"dom ui",
			"user js",
			"user javascript",
			".ui.json",
			".ui.html",
			".ui.web.mjs",
		} {
			if strings.Contains(lower, forbidden) {
				t.Fatalf(
					"Surface release example %s contains forbidden fake-promotion marker %q",
					rel,
					forbidden,
				)
			}
		}
	}
}
