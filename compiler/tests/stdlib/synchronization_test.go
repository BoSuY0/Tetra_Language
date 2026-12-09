package stdlib_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

func TestNativeSynchronization(t *testing.T) {
	runSynchronizationFixture(t, "synchronization.tetra")
}

func TestNativeChannelContention(t *testing.T) {
	runSynchronizationFixture(t, "channel_contention.tetra")
}

func runSynchronizationFixture(t *testing.T, name string) {
	t.Helper()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the synchronization fixture uses the Linux x86-64 ABI")
	}
	entry := testkit.RepoPath(t, "examples", "cli", "stdlib", name)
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
		t.Fatalf("native synchronization fixture %s: %v\n%s", name, err, log)
	}
}

func TestNativeValueChannelRejectsOwnedMessages(t *testing.T) {
	const source = `module app
import lib.core.sync.mpsc as mpsc

func main() -> Int uses alloc, mem, io, link:
    var queue = mpsc.value_channel<String>(2)
    let message: String = "owned".copy()
    return mpsc.send_value<String>(queue, message)
`
	dir := t.TempDir()
	entry := filepath.Join(dir, "app.tetra")
	if err := os.WriteFile(entry, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	opt := compiler.BuildOptions{
		Jobs: 1, Linker: "cc", Libraries: []string{"atomic"},
		DependencyRoots: []compiler.ModuleRoot{{Root: testkit.RepoRoot(t)}},
	}
	_, err := compiler.BuildFileWithStatsOpt(entry, filepath.Join(dir, "fixture"), "linux-x64", opt)
	if err == nil || !strings.Contains(err.Error(), "supports only i32, u8, u16, and bool elements") {
		t.Fatalf("expected a scalar-only diagnostic, got %v", err)
	}
}
