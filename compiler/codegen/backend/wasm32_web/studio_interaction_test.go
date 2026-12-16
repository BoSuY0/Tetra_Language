package wasm32_web_test

import (
	_ "embed"
	"os"
	"path/filepath"
	"testing"
)

//go:embed testdata/studio_interaction.html
var studioInteractionPage []byte

//go:embed testdata/surface_levels.html
var levelsPage []byte

func TestSurfaceLevels(t *testing.T) {
	root := buildSurfaceApp(t, "surface_levels")
	if err := os.WriteFile(filepath.Join(root, "index.html"), levelsPage, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := runSurfaceWebPage(t, root); got != "exit:0" {
		t.Fatalf("Surface levels input: %s", got)
	}
}

func TestStudioAdaptiveInteraction(t *testing.T) {
	checkStudioInteraction(t, buildStudioWeb(t))
}

func checkStudioInteraction(t *testing.T, root string) {
	t.Helper()
	page := filepath.Join(root, "index.html")
	if err := os.WriteFile(page, studioInteractionPage, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := runSurfaceWebPage(t, root); got != "exit:0" {
		t.Fatalf("Studio input and semantics: %s", got)
	}
}
