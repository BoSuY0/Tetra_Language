package stdlib_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

func TestNativeProcess(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the process fixture uses the Linux x86-64 ABI")
	}
	entry := testkit.RepoPath(t, "examples", "cli", "stdlib", "process.tetra")
	dir := t.TempDir()
	program := filepath.Join(dir, "fixture")
	opt := compiler.BuildOptions{Jobs: 1, ReleaseOptimize: true, Linker: "cc"}
	if _, err := compiler.BuildFileWithStatsOpt(entry, program, "linux-x64", opt); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, program)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "T6_P=original", "T6_K=inherited")
	if log, err := cmd.CombinedOutput(); err != nil || len(log) != 0 {
		t.Fatalf("native process fixture: %v\n%s", err, log)
	}
}
