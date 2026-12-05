package compiler_test

import (
	"os"
	"path/filepath"
	"testing"

	compiler "tetra_language/compiler"
)

func TestBuildStatsBindExactLoadedSourceClosure(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	appDir := filepath.Join(dir, "app")
	engineDir := filepath.Join(dir, "engine")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(engineDir, 0o755); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(appDir, "main.tetra")
	dependency := filepath.Join(engineDir, "render.tetra")
	if err := os.WriteFile(entry, []byte("module app.main\nimport engine.render as render\nfunc main() -> Int:\n    return render.value() + 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeDependency := func(value string) {
		t.Helper()
		if err := os.WriteFile(dependency, []byte("module engine.render\nfunc value() -> Int:\n    return "+value+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeDependency("41")
	first, err := compiler.BuildFileWithStatsOpt(entry, filepath.Join(dir, "first"), "linux-x64", compiler.BuildOptions{Jobs: 1, ReleaseOptimize: true})
	if err != nil {
		t.Fatal(err)
	}
	if first.CompilerVersion == "" || first.SourceClosureSHA256 == "" || len(first.SourceUnits) != 2 ||
		first.SourceUnits[0].Module != "app.main" || first.SourceUnits[1].Module != "engine.render" {
		t.Fatalf("first provenance = %#v", first)
	}
	writeDependency("42")
	second, err := compiler.BuildFileWithStatsOpt(entry, filepath.Join(dir, "second"), "linux-x64", compiler.BuildOptions{Jobs: 1, ReleaseOptimize: true})
	if err != nil {
		t.Fatal(err)
	}
	if second.SourceClosureSHA256 == first.SourceClosureSHA256 || second.SourceUnits[0] != first.SourceUnits[0] ||
		second.SourceUnits[1].SHA256 == first.SourceUnits[1].SHA256 {
		t.Fatalf("dependency mutation did not change only its closure unit: first=%#v second=%#v", first.SourceUnits, second.SourceUnits)
	}
}
