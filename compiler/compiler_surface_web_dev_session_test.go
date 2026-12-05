package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSurfaceWebDevLiteralFastPathIsStructuralAndFailClosed(t *testing.T) {
	t.Parallel()
	oldSource := []byte("module app.main\nfunc main() -> Int:\n    let value: []u8 = \"Build succeeded\"\n    return value.len\n")
	newSource := []byte("module app.main\nfunc main() -> Int:\n    let value: []u8 = \"Build completed\"\n    return value.len\n")
	oldLiteral, newLiteral, ok, err := sameShapeSingleStringEdit(oldSource, newSource, "main.tetra")
	if err != nil || !ok || string(oldLiteral) != "Build succeeded" || string(newLiteral) != "Build completed" {
		t.Fatalf("plain data-only edit = %q → %q ok=%v err=%v", oldLiteral, newLiteral, ok, err)
	}

	cases := map[string][]byte{
		"structural": []byte("module app.main\nfunc main() -> Int:\n    let value: []u8 = \"Build completed\"\n    return value.len + 0\n"),
		"comment":    []byte("module app.main\nfunc main() -> Int:\n    let value: []u8 = \"Build succeeded\" // changed\n    return value.len\n"),
		"duplicate":  []byte("module app.main\nfunc main() -> Int:\n    let first: []u8 = \"Build completed\"\n    let second: []u8 = \"Build succeeded\"\n    return first.len + second.len\n"),
	}
	for name, candidate := range cases {
		if _, _, accepted, _ := sameShapeSingleStringEdit(oldSource, candidate, "main.tetra"); accepted {
			t.Fatalf("%s edit entered data-only fast path", name)
		}
	}

	annotationOld := []byte("module app.main\n@export(\"public_old_name\")\nfunc main() -> Int:\n    return 0\n")
	annotationNew := []byte("module app.main\n@export(\"public_new_name\")\nfunc main() -> Int:\n    return 0\n")
	if _, _, accepted, _ := sameShapeSingleStringEdit(annotationOld, annotationNew, "main.tetra"); accepted {
		t.Fatal("compile-time annotation entered runtime data fast path")
	}

	lengthOld := []byte("module app.main\nfunc main() -> Int:\n    let value: []u8 = \"Build succeeded\"\n    return value.len\n")
	lengthNew := []byte("module app.main\nfunc main() -> Int:\n    let value: []u8 = \"Build completed!\"\n    return value.len\n")
	oldValue, newValue, accepted, err := sameShapeSingleStringEdit(lengthOld, lengthNew, "main.tetra")
	if err != nil || !accepted || string(oldValue) != "Build succeeded" || string(newValue) != "Build completed!" {
		t.Fatalf("bounded length-changing data edit = %q → %q accepted=%v err=%v", oldValue, newValue, accepted, err)
	}
}

func TestSurfaceWebDevScalarFastPathRequiresOneFunctionScopedLiteral(t *testing.T) {
	t.Parallel()
	oldSource := []byte("module app.main\nfunc init() -> Int:\n    return 220 * 64\nfunc main() -> Int:\n    return init()\n")
	newSource := []byte("module app.main\nfunc init() -> Int:\n    return 221 * 64\nfunc main() -> Int:\n    return init()\n")
	function, oldValue, newValue, ok, err := sameShapeSingleNumberEdit(oldSource, newSource, "main.tetra")
	if err != nil || !ok || function != "app.main.init" || oldValue != 220 || newValue != 221 {
		t.Fatalf("scalar code edit = function %q %d → %d ok=%v err=%v", function, oldValue, newValue, ok, err)
	}

	ambiguousOld := []byte("module app.main\nfunc init() -> Int:\n    return 220 + 220\nfunc main() -> Int:\n    return init()\n")
	ambiguousNew := []byte("module app.main\nfunc init() -> Int:\n    return 221 + 220\nfunc main() -> Int:\n    return init()\n")
	if _, _, _, accepted, _ := sameShapeSingleNumberEdit(ambiguousOld, ambiguousNew, "main.tetra"); accepted {
		t.Fatal("ambiguous function-scoped scalar entered code patch fast path")
	}

	structural := []byte("module app.main\nfunc init() -> Int:\n    return 221 * 64 + 0\nfunc main() -> Int:\n    return init()\n")
	if _, _, _, accepted, _ := sameShapeSingleNumberEdit(oldSource, structural, "main.tetra"); accepted {
		t.Fatal("non-scalar structural edit entered code patch fast path")
	}
}

func TestSurfaceWebDevSessionPatchesVerifiedScalarWithoutWholeWorldCompile(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "app", "main.tetra")
	outputPath := filepath.Join(tmp, "app.wasm")
	if err := os.MkdirAll(filepath.Dir(sourcePath), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(value string) {
		t.Helper()
		source := "module app.main\nfunc main() -> Int:\n    return " + value + "\n"
		if err := os.WriteFile(sourcePath, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("220")
	session, _, err := NewSurfaceWebDevBuildSession(sourcePath, outputPath, BuildOptions{Jobs: 1})
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	write("221")
	stats, err := session.Rebuild(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(stats.CompiledModules) != 0 || len(stats.CacheHits) != 1 || stats.CacheHits[0] != "app.main" || stats.PhaseDurationsMS["incremental_patch"] < 0 {
		t.Fatalf("scalar dev rebuild stats = %#v", stats)
	}
	if string(before) == string(after) {
		t.Fatal("scalar dev rebuild published stale WebAssembly")
	}
}
