package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"tetra_language/compiler"
)

var studioTestSource = sync.OnceValue(func() string {
	return surfaceAppSourceV2(surfaceAppTemplateSpec{Kind: "studio"})
})

func TestSurfacePresenterV2WebRejectsMissingMemoryCallABIAdapter(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "app", "main.tetra")
	outputPath := filepath.Join(tmp, "presenter.wasm")
	if err := os.MkdirAll(filepath.Dir(sourcePath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sourcePath, []byte(`
module app.main

func main() -> Int
uses mem:
    return 0
`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		outputPath,
		"wasm32-web",
		compiler.BuildOptions{Jobs: 1},
	)
	want := `target "wasm32-web" has no physical adapter for hidden Memory or ` +
		`owner-token CallABI v3`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("wasm32-web Memory CallABI rejection = %v, want %q", err, want)
	}
	if _, statErr := os.Stat(outputPath); !os.IsNotExist(statErr) {
		t.Fatalf("rejected wasm32-web build wrote %s: %v", outputPath, statErr)
	}
}

func TestSurfaceStudioWebTemplateRejectsMissingMemoryCallABIAdapter(t *testing.T) {
	t.Parallel()
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "main.tetra")
	outputPath := filepath.Join(tmp, "studio.wasm")
	source := studioTestSource()
	for _, forbidden := range []string{
		"tetra_surface_web_step",
		"tetra_surface_web_animation_active",
		"tetra_surface_web_profile",
	} {
		if strings.Contains(source, forbidden) {
			t.Fatalf("Studio template retained pre-CallABI Web export %q", forbidden)
		}
	}
	if err := os.WriteFile(
		sourcePath,
		[]byte(source),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	_, err = compiler.BuildFileWithStatsOpt(
		sourcePath,
		outputPath,
		"wasm32-web",
		compiler.BuildOptions{
			DependencyRoots: []compiler.ModuleRoot{{Root: repoRoot}},
			Jobs:            1,
		},
	)
	want := `target "wasm32-web" has no physical adapter for hidden Memory or ` +
		`owner-token CallABI v3`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("Studio Web Memory CallABI adapter rejection = %v, want %q", err, want)
	}
	if _, statErr := os.Stat(outputPath); !os.IsNotExist(statErr) {
		t.Fatalf("rejected Studio Web build wrote %s: %v", outputPath, statErr)
	}
}

func TestSurfaceStudioTemplateReleasesEveryRegisteredFontOnInitializationFailure(t *testing.T) {
	t.Parallel()
	source := studioTestSource()
	for _, want := range []string{
		"release_partial_emoji",
		"release_common_failure_arabic",
		"release_partial_common",
		"release_emoji_failure_arabic",
		"release_event_common",
		"release_event_emoji",
		"release_event_arabic",
		"release_inspector_common",
		"release_inspector_emoji",
		"release_inspector_arabic",
		"close_inspector_failure",
	} {
		if !strings.Contains(source, want) {
			t.Fatalf("Studio initialization cleanup contract missing %q", want)
		}
	}
}

func TestSurfaceStudioTemplateDamageBuffersCoverFlagshipAtTwoX(t *testing.T) {
	t.Parallel()
	source := studioTestSource()
	for _, want := range []string{
		"runtime.tile_words = core.make_i32(4096)",
		"runtime.damage_storage = core.make_u8(8192)",
	} {
		if !strings.Contains(source, want) {
			t.Fatalf("Studio flagship 1280x800@2x damage capacity missing %q", want)
		}
	}
}

func TestSurfaceStudioTemplateBuildsCommandPaletteAsCanonicalSceneOverlay(t *testing.T) {
	t.Parallel()
	source := studioTestSource()
	for _, want := range []string{
		"if state.palette_open:",
		"kind: morph.recipe_kind_menu()",
		"Search commands",
		"expected_studio_nodes = expected_studio_nodes + 1",
	} {
		if !strings.Contains(source, want) {
			t.Fatalf("Studio command palette overlay missing %q", want)
		}
	}
}

func TestSurfaceStudioTemplateConsumesCompiledLocaleCatalogs(t *testing.T) {
	t.Parallel()
	source := studioTestSource()
	for _, want := range []string{
		"import lib.core.i18n as i18n",
		"en_catalog: i18n.CompiledCatalog",
		"uk_catalog: i18n.CompiledCatalog",
		"ar_catalog: i18n.CompiledCatalog",
		"func draft_studio_catalog_text",
		"i18n.catalog_lookup(catalog, key)",
		"i18n.catalog_key_app_title()",
		"i18n.catalog_key_status_ready()",
	} {
		if !strings.Contains(source, want) {
			t.Fatalf("Studio compiled-catalog integration missing %q", want)
		}
	}
}
