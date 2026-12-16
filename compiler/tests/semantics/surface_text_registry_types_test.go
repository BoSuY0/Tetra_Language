package compiler_test

import (
	"path/filepath"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

func TestSurfaceTextRegistryTypesCompileOnlyThroughSealedModule(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"cli",
		"core",
		"surface",
		"core_surface2_smoke.tetra",
	)
	world, err := compiler.LoadWorld(entry)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld sealed Surface Text module: %v", err)
	}
}

func TestSurfaceTextRegistryTypesRejectDirectUserSpelling(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	testkit.WriteFiles(t, tmp, map[string]string{
		"app/main.t4": `module app.main
import lib.core.widgets.text_editor as editor

func forbidden(value: text.editor) -> Int:
    return 0

func main() -> Int:
    return 0
`,
	})
	entry := filepath.Join(tmp, "app", "main.t4")
	world, err := compiler.LoadWorldOpt(entry, compiler.WorldOptions{
		DependencyRoots: []compiler.ModuleRoot{{Root: testkit.RepoRoot(t)}},
	})
	if err != nil {
		t.Fatalf("LoadWorldOpt: %v", err)
	}
	_, err = compiler.CheckWorld(world)
	if err == nil || !strings.Contains(err.Error(), "TETRA2704") {
		t.Fatalf("CheckWorld error = %v, want TETRA2704", err)
	}
}
