package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"tetra_language/cli/internal/symbolgraph"
)

func TestInspectSymbolsCommandWritesJSON(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	source := filepath.Join(root, "main.tetra")
	if err := os.WriteFile(source, []byte("func main() -> Int:\n    return 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"inspect", "symbols", source, "--root", root, "--format=json"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit = %d, stderr=%q", code, stderr.String())
	}
	var graph symbolgraph.Graph
	if err := json.Unmarshal(stdout.Bytes(), &graph); err != nil {
		t.Fatalf("decode JSON: %v\n%s", err, stdout.String())
	}
	if graph.Schema != symbolgraph.SchemaV1 {
		t.Fatalf("schema = %q", graph.Schema)
	}
	if !strings.Contains(stdout.String(), `"source_file": "main.tetra"`) {
		t.Fatalf("relative source path missing: %s", stdout.String())
	}
}

func TestInspectSymbolsCommandReportsPerFileDiagnosticsWithSuccess(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	broken := filepath.Join(root, "broken.tetra")
	if err := os.WriteFile(broken, []byte("func broken( -> Int\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"inspect", "symbols", "--root", root, broken}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit = %d, stderr=%q", code, stderr.String())
	}
	var graph symbolgraph.Graph
	if err := json.Unmarshal(stdout.Bytes(), &graph); err != nil {
		t.Fatal(err)
	}
	if len(graph.Diagnostics) != 1 || graph.Diagnostics[0].SourceFile != "broken.tetra" {
		t.Fatalf("diagnostics = %#v", graph.Diagnostics)
	}
}

func TestInspectSymbolsCommandArgumentErrors(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	if code := runCLI([]string{"inspect", "symbols", "--format=yaml"}, &stdout, &stderr); code != 2 {
		t.Fatalf("invalid format exit = %d, stderr=%q", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := runCLI([]string{"inspect", "--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("inspect help exit = %d", code)
	}
}

func TestInspectSymbolsCommandInfrastructureError(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	missing := filepath.Join(t.TempDir(), "missing.tetra")
	if code := runCLI([]string{"inspect", "symbols", missing}, &stdout, &stderr); code != 1 {
		t.Fatalf("missing path exit = %d, stderr=%q", code, stderr.String())
	}
}
