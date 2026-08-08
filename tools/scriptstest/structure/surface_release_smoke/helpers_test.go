package surface_release_smoke

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type scriptCase struct {
	name string
	want []string
}

func repoRoot(t *testing.T) string {
	t.Helper()

	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(filename), "..", "..", "..", ".."))
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("repo root %s missing go.mod: %v", root, err)
	}
	return root
}

func usage(script string) string {
	return "Usage: bash scripts/release/surface/" + script + " [--report-dir DIR]"
}

func assertSurfaceScripts(t *testing.T, root string, cases []scriptCase) {
	t.Helper()

	for _, script := range cases {
		assertSurfaceScript(t, root, script.name, script.want)
	}
}

func assertSurfaceScript(t *testing.T, root string, name string, want []string) {
	t.Helper()

	path := filepath.Join(root, "scripts", "release", "surface", name)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read Surface smoke script %s: %v", name, err)
	}
	text := string(raw)
	for _, expected := range want {
		if !strings.Contains(text, expected) {
			t.Fatalf("Surface smoke script %s missing %q", name, expected)
		}
	}
}
