package fmtcmd

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"tetra_language/compiler"
	"time"
)

func TestErgonomicFormatPreservesSyntax(t *testing.T) {
	src := []byte(`func get(input: Int? , offset: Int=2) -> Int:
  guard let x=input else: return 0
  let values=0 ..= x
  let label="entry \(x) \\(literal)"
  return (find(values) ?? offset) + transform { it * 2 }
`)
	formatted, err := FormatSource(src, "fixture.t4")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"offset: Int = 2",
		"    guard let x = input else:\n        return 0",
		"    let values = (0..=x)",
		"entry \\(x) \\\\(literal)",
		"(find(values) ?? offset) + transform { it * 2 }",
	} {
		if !bytes.Contains(formatted, []byte(want)) {
			t.Errorf("formatted source lacks %q:\n%s", want, formatted)
		}
	}
	second, err := FormatSource(formatted, "fixture.t4")
	if err != nil || !bytes.Equal(second, formatted) {
		t.Fatalf("formatting is not idempotent: %v\nfirst:\n%s\nsecond:\n%s",
			err, formatted, second)
	}
}

func TestErgonomicsCompiledFixture(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("fixture requires the Linux x86-64 memory runtime")
	}
	dir := t.TempDir()
	for _, name := range []string{"main.t4", "settings.t4"} {
		original, err := os.ReadFile(filepath.Join("testdata", "ergonomics", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), original, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var diagnostics bytes.Buffer
	for _, mode := range []string{"--write", "--check"} {
		if got := Run([]string{mode, dir}, io.Discard, &diagnostics); got != 0 {
			t.Fatalf("tetra fmt %s exited %d:\n%s", mode, got, &diagnostics)
		}
	}
	repo, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	options := compiler.BuildOptions{
		Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeV2,
		DependencyRoots: []compiler.ModuleRoot{{Root: repo, StdlibFallback: true}},
	}
	entry := filepath.Join(dir, "main.t4")
	exe := filepath.Join(dir, "ergonomics")
	if _, err := compiler.BuildFileWithStatsOpt(entry, exe, "linux-x64", options); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, exe).CombinedOutput()
	if err != nil {
		t.Fatalf("fixture failed: %v\n%s", err, output)
	}
	if want := "Hello, Zoë! count=13; '\\(' true quoted 26\n"; string(output) != want {
		t.Fatalf("output = %q, want %q", output, want)
	}
}

func TestErgonomicFormatNestedGuard(t *testing.T) {
	source := "func f(v: Int?, take: Bool) -> Int:\n" +
		"  if take:\n    return 0\n  else:\n" +
		"    guard let x = v else: return 1\n    return x\n"
	formatted, err := FormatSource([]byte(source), "nested.t4")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(formatted), "    else:\n        guard let x = v else:") {
		t.Fatalf("expected nested guard, got:\n%s", formatted)
	}
}
