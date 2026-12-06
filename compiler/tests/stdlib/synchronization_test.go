package stdlib_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func TestNativeSynchronization(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the synchronization fixture uses the Linux x86-64 ABI")
	}
	entry := testkit.RepoPath(t, "examples", "stdlib", "synchronization.tetra")
	program := filepath.Join(t.TempDir(), "fixture")
	opt := compiler.BuildOptions{
		Jobs: 1, ReleaseOptimize: true, Linker: "cc", Libraries: []string{"pthread", "atomic"},
	}
	if _, err := compiler.BuildFileWithStatsOpt(entry, program, "linux-x64", opt); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	if log, err := exec.CommandContext(ctx, program).CombinedOutput(); err != nil || len(log) != 0 {
		t.Fatalf("native synchronization fixture: %v\n%s", err, log)
	}
}
