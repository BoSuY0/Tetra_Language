package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRejectsTransitiveCompilerDependency(t *testing.T) {
	graph := map[string][]string{
		"compiler/frontend": {"compiler/ir"},
		"compiler/ir":       {"compiler/frontend", "compiler/codegen/x64"},
	}
	path := reaches(graph, "compiler/frontend", "compiler/codegen")
	if got := strings.Join(path, " "); got != "compiler/frontend compiler/ir compiler/codegen/x64" {
		t.Fatalf("dependency path = %s", got)
	}
}

func TestRejectsSurfaceImportFromCore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invalid.t4")
	const source = "module lib.core.invalid\n\nimport lib.core.surface as ui\n"
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkCore(path, "lib/core/invalid.t4"); err == nil {
		t.Fatal("expected a Surface import to fail")
	}
}
