package compiler_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

func TestCInteropSystemLibrariesExample(t *testing.T) {
	cCompilerForABI(t)
	if pkg, err := exec.LookPath("pkg-config"); err == nil {
		if err := exec.CommandContext(t.Context(), pkg, "--exists", "sqlite3").Run(); err != nil {
			t.Skip("SQLite development library unavailable")
		}
	}
	root := testkit.RepoRoot(t)
	program := filepath.Join(root, "examples", "cli", "ffi", "system_libraries.tetra")
	out := filepath.Join(t.TempDir(), "libraries")
	if _, err := compiler.BuildFileWithStatsOpt(program, out, "linux-x64", compiler.BuildOptions{
		Jobs: 1, Linker: "cc", Libraries: []string{"sqlite3", "m", "c"},
	}); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), out)
	cmd.Dir = root
	if result, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("libc, libm, or SQLite check failed: %v\n%s", err, result)
	}
}

func TestCInteropLibraryCallbacksBothWays(t *testing.T) {
	cc := cCompilerForABI(t)
	fixtures := testkit.RepoPath(t, "examples", "cli", "ffi")
	source := filepath.Join(fixtures, "callback_library.tetra")
	client := filepath.Join(fixtures, "callback_client.c")
	for _, f := range []struct {
		suffix string
		mode   compiler.EmitMode
	}{{".a", compiler.EmitStaticLib}, {".so", compiler.EmitSharedLib}} {
		t.Run(f.suffix, func(t *testing.T) {
			dir := t.TempDir()
			library := filepath.Join(dir, "libcallback"+f.suffix)
			if _, err := compiler.BuildFileWithStatsOpt(
				source, library, "linux-x64", compiler.BuildOptions{
					Jobs: 1, Emit: f.mode,
				}); err != nil {
				t.Fatal(err)
			}
			runCABIClient(t, cc, dir, library, client, "linux-x64")
		})
	}
}

func TestFormatCInteropKeywordSymbol(t *testing.T) {
	path := testkit.RepoPath(t, "examples", "cli", "ffi", "system_libraries.tetra")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	formatted, err := compiler.FormatSource(src, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.FormatSource(formatted, path); err != nil {
		t.Fatal(err)
	}
}
