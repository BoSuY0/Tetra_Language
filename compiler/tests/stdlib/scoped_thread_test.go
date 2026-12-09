package stdlib_test

import (
	"bufio"
	"bytes"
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
	"tetra_language/internal/evidencestop"
)

func TestNativeScopedThreads(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" || runtime.NumCPU() < 2 {
		t.Skip("needs Linux x86-64 with two available CPUs")
	}
	entry := testkit.RepoPath(t, "examples", "cli", "stdlib", "scoped_threads.tetra")
	for _, lane := range []string{"normal", "optimized"} {
		t.Run(lane, func(t *testing.T) {
			program := filepath.Join(t.TempDir(), "fixture")
			opt := compiler.BuildOptions{
				Jobs: 1, ActorWorkers: 2, ActorLimit: 2, MemoryRuntimeV2: true,
				ReleaseOptimize: lane == "optimized",
			}
			if _, err := compiler.BuildFileWithStatsOpt(entry, program, "linux-x64", opt); err != nil {
				t.Fatal(err)
			}
			testkit.RequireGlobalOwnedNativeReleaseV7(t, program, 0, 3)
		})
	}
}

func TestNativeScopedThreadsOverlap(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" || runtime.NumCPU() < 3 {
		t.Skip("needs Linux x86-64 with three available CPUs")
	}
	const source = `module app

import lib.core.wire as wire
import lib.sys.linux as linux

func wait_for_release() -> Int
uses io:
    var scratch = wire.allocate(1)
    defer:
        wire.close(scratch)
    if scratch.status != 0:
        return -1
    print("ready\n")
    unsafe:
        let address = wire.write_ptr(scratch, 0, 1)
        return linux.syscall3(0u64, 0u64, address as u64, 1u64) as Int

func worker(number: Int) -> Int
uses alloc, io, mem:
    let text = "worker".copy()
    return wait_for_release() + text.len + number

func main() -> Int
uses alloc, io, mem, tasks:
    let scope = core.task_scope_open(-1)
    let first = core.start_thread(scope, worker(10))
    let second = core.start_thread(scope, worker(20))
    if core.task_scope_cancel(scope) != 0:
        return 1
    let a = core.join_thread(scope, first)
    let b = core.join_thread(scope, second)
    if a.error != 0 || a.value != 17 || b.error != 0 || b.value != 27:
        return 2
    return core.task_scope_close(scope)
`
	dir := t.TempDir()
	entry, program := filepath.Join(dir, "app.tetra"), filepath.Join(dir, "fixture")
	if err := os.WriteFile(entry, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	opt := compiler.BuildOptions{
		Jobs: 1, ActorWorkers: 3, ActorLimit: 3, MemoryRuntimeV2: true, ReleaseOptimize: true,
		DependencyRoots: []compiler.ModuleRoot{{Root: testkit.RepoRoot(t)}},
	}
	if _, err := compiler.BuildFileWithStatsOpt(entry, program, "linux-x64", opt); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, program)
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var diagnostic bytes.Buffer
	cmd.Stderr = &diagnostic
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			cancel()
			_ = cmd.Wait()
		}
	})
	stop := evidencestop.Continue(cmd)
	defer stop()
	reader := bufio.NewReader(output)
	for range 2 {
		line, err := reader.ReadString('\n')
		if err != nil || line != "ready\n" {
			t.Fatalf("expected both workers to reach the read: %q, %v", line, err)
		}
	}
	if _, err := input.Write([]byte{0, 0}); err != nil {
		t.Fatal(err)
	}
	if err := input.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil || diagnostic.Len() != 0 {
		t.Fatalf("join two native workers: %v\n%s", err, &diagnostic)
	}
}

func TestNativeScopedThreadRejectsBorrowedCapture(t *testing.T) {
	const source = `module app

func worker(input: borrow String) -> Int uses mem:
    return input.len

func main() -> Int uses alloc, mem, tasks:
    let text = "root".copy()
    let scope = core.task_scope_open(-1)
    let child = core.start_thread(scope, worker(text))
    return core.join_thread(scope, child).value
`
	dir := t.TempDir()
	entry := filepath.Join(dir, "app.tetra")
	if err := os.WriteFile(entry, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	opt := compiler.BuildOptions{Jobs: 1, ActorWorkers: 2, MemoryRuntimeV2: true}
	_, err := compiler.BuildFileWithStatsOpt(entry, filepath.Join(dir, "fixture"), "linux-x64", opt)
	if err == nil || !strings.Contains(err.Error(), "plain scalar arguments") {
		t.Fatalf("expected scoped thread capture refusal, got %v", err)
	}
}

func TestNativeScopedThreadsRequireParallelBuiltin(t *testing.T) {
	entry := testkit.RepoPath(t, "examples", "cli", "stdlib", "scoped_threads.tetra")
	for _, check := range []struct {
		name, want string
		workers    int
		runtime    compiler.RuntimeMode
	}{
		{"one worker", "scoped threads require standalone parallel Memory workers", 1,
			compiler.RuntimeBuiltin},
		{"self-host", "start_thread requires standalone Linux x64 Memory and dedicated workers", 2,
			compiler.RuntimeSelfHost},
	} {
		t.Run(check.name, func(t *testing.T) {
			program := filepath.Join(t.TempDir(), "fixture")
			opt := compiler.BuildOptions{
				Jobs: 1, ActorWorkers: check.workers, MemoryRuntimeV2: true, Runtime: check.runtime,
			}
			_, err := compiler.BuildFileWithStatsOpt(entry, program, "linux-x64", opt)
			if err == nil || !strings.Contains(err.Error(), check.want) {
				t.Fatalf("expected native thread profile refusal, got %v", err)
			}
		})
	}
}
