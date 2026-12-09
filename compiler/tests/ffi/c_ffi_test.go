package compiler_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tetra_language/compiler"
	ctarget "tetra_language/compiler/target"
	"tetra_language/compiler/tests/testkit"
)

func TestFormatCInterop(t *testing.T) {
	path := testkit.RepoPath(t, "examples", "cli", "ffi", "c_boundary.tetra")
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	first, err := compiler.FormatSource(source, path)
	if err != nil {
		t.Fatal(err)
	}
	second, err := compiler.FormatSource(first, path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(second, first) || !bytes.Contains(first, []byte("as tetra_rotate_pair")) ||
		!bytes.Contains(first, []byte("extern \"C\" fn(f64, i32) -> bool")) {
		t.Fatalf("C syntax did not survive formatting:\n%s", first)
	}
}

func TestBuildCInteropBoundaries(t *testing.T) {
	input := testkit.RepoPath(t, "examples", "cli", "ffi", "c_boundary.tetra")
	host, runnable := ctarget.Host()
	for _, target := range []string{"linux-x64", "windows-x64", "macos-x64"} {
		t.Run(target, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "c_boundary")
			_, err := compiler.BuildFileWithStatsOpt(input, out, target, compiler.BuildOptions{
				Emit: compiler.EmitExe, Jobs: 1, ReleaseOptimize: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			if !runnable || target != host.Triple {
				return
			}
			run := exec.CommandContext(t.Context(), out)
			if output, err := run.CombinedOutput(); err != nil {
				t.Fatalf("C boundary failed: %v\n%s", err, output)
			}
		})
	}
}
