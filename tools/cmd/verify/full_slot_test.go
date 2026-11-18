//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/admission"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/slot"
)

type fullSlotNoopExecutor struct{}

func (fullSlotNoopExecutor) Run(context.Context, verifyexec.Job) (verifyexec.Outcome, error) {
	return verifyexec.Outcome{}, nil
}

type fullSlotUncertainExecutor struct{}

func (fullSlotUncertainExecutor) Run(context.Context, verifyexec.Job) (verifyexec.Outcome, error) {
	return verifyexec.Outcome{}, admission.ErrScopeUncertain
}

type fullSlotCommandExecutor struct{}

func (fullSlotCommandExecutor) Run(ctx context.Context,
	job verifyexec.Job,
) (verifyexec.Outcome, error) {
	cmd := exec.CommandContext(ctx, job.Argv[0], job.Argv[1:]...)
	cmd.Dir, cmd.Env = job.Dir, job.Env
	out, err := cmd.CombinedOutput()
	if job.Stdout != nil {
		_, _ = job.Stdout.Write(out)
	}
	if err != nil {
		return verifyexec.Outcome{}, fmt.Errorf("fixture job: %w: %s", err, out)
	}
	return verifyexec.Outcome{}, nil
}

func TestFullSlotRequiresTrackedExecutor(t *testing.T) {
	provider := &fullSlots{}
	if _, err := provider.Acquire(context.Background(), slot.Full); err == nil {
		t.Fatal("slot provider accepted an untracked executor")
	}
}

func TestFullSlotRetainsUncertainScope(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "slot")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "input"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	lock, err := os.Create(filepath.Join(root, "lock"))
	if err != nil {
		t.Fatal(err)
	}
	tracker := &fullExecutor{inner: fullSlotUncertainExecutor{}}
	_, err = tracker.Run(context.Background(), verifyexec.Job{})
	if !errors.Is(err, admission.ErrScopeUncertain) {
		t.Fatalf("uncertain executor result: %v", err)
	}
	lease := &fullLease{provider: &fullSlots{executor: tracker},
		reserved: &reservedSlot{path: path, lock: lock}}
	if err := lease.Release(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(path, "input")); err != nil {
		t.Fatalf("uncertain slot was cleaned: %v", err)
	}
}

func TestFullSlotSealsModuleCacheAndChecksLiveTree(t *testing.T) {
	base := os.Getenv("TETRA_FULL_SLOT_FIXTURE_DIR")
	if base == "" {
		t.Skip("set TETRA_FULL_SLOT_FIXTURE_DIR to a task-owned Btrfs directory")
	}
	root, err := os.MkdirTemp(base, "full-slot-")
	if err != nil {
		t.Fatal(err)
	}
	retained := true
	defer func() {
		if retained {
			t.Logf("fixture retained at %s", root)
			return
		}
		if err := os.RemoveAll(root); err != nil {
			t.Errorf("remove fixture: %v", err)
		}
	}()
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{".git/objects", ".git/refs/heads", ".cache/v",
		".cache/module", ".cache/toolchain/bin"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write(".git/HEAD", "ref: refs/heads/main\n")
	write(".git/config", "[core]\nrepositoryformatversion = 0\nbare = false\n")
	write(".gitignore", ".cache/\n")
	write("source.go", "package sample\n")
	for _, name := range []string{
		"compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go",
		"compiler/internal/runtimeobjecttrust/generated_denials_v1.go",
		"compiler/internal/runtimeobjecttrust/generated_linux_x64_standalone_static_v2.go",
		"docs/contracts/runtime/runtime-object-trust-manifest.v1.json",
		"docs/contracts/runtime/runtime-object-trust-manifest.standalone-static.v2.json",
	} {
		write(name, "fixture-stamp\n")
	}
	write(".cache/trust.lock", "")
	write(".cache/module/input", "module\n")
	write(".cache/toolchain/bin/go", "toolchain\n")
	write(".cache/.ignore", "fixture exception\n")
	for _, name := range []string{".cache/toolchain", ".cache/toolchain/bin",
		".cache/toolchain/bin/go"} {
		if err := os.Chmod(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	archiveDigest := fixtureToolchainArchive(t, filepath.Join(root, ".cache/module"),
		map[string]string{"bin/go": "toolchain\n"})
	tracked := &fullExecutor{inner: fullSlotCommandExecutor{}}
	provider := &fullSlots{root: root, moduleSource: filepath.Join(root, ".cache/module"),
		goRoot:        filepath.Join(root, ".cache/toolchain"),
		trustLock:     filepath.Join(root, ".cache/trust.lock"),
		archiveDigest: archiveDigest, manifest: slot.Manifest{Scratch: []string{".cache"},
			IgnoredInputs:           []string{".cache/.ignore"},
			WritableInputExceptions: []string{".cache/.ignore"}},
		executor: tracked}
	lease, err := provider.Acquire(context.Background(), slot.Full)
	if err != nil {
		t.Fatal(err)
	}
	path := lease.Path()
	module := filepath.Join(path, ".cache", "gomodcache")
	exception := filepath.Join(path, ".cache", ".ignore")
	if err := os.WriteFile(exception, []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := provider.verifyImage(context.Background(), lease); err == nil {
		t.Fatal("changed writable input was accepted")
	}
	if err := os.WriteFile(exception, []byte("fixture exception\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := provider.verifyImage(context.Background(), lease); err != nil {
		t.Fatalf("restored writable input was refused: %v", err)
	}
	for _, name := range []string{"new", ".verify-toolchain/bin/go"} {
		err = os.WriteFile(filepath.Join(module, name), []byte("bad"), 0o600)
		if !errors.Is(err, syscall.EROFS) {
			t.Fatalf("sealed input %s is writable: %v", name, err)
		}
	}
	env, err := fullLeaseEnvironment(lease, []string{
		"PATH=/usr/bin:/bin", "PWD=/old", "GOMODCACHE=" + module,
	})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(env, "\n")
	goRoot := filepath.Join(module, ".verify-toolchain")
	for _, want := range []string{"PATH=" + filepath.Join(goRoot, "bin") + ":/usr/bin:/bin",
		"GOROOT=" + goRoot, "PWD=" + path} {
		if !strings.Contains(joined, want+"\n") && !strings.HasSuffix(joined, want) {
			t.Fatalf("lease environment missing %q: %q", want, joined)
		}
	}
	if _, err := fullLeaseEnvironment(lease, []string{"PATH=/usr/bin:relative"}); err == nil {
		t.Fatal("relative PATH was accepted")
	}
	probe := `if printf bad > "$1/input" 2>/dev/null; then exit 1; fi`
	if _, err := tracked.Run(context.Background(), verifyexec.Job{Dir: path, Env: env,
		CompilerWeight: 1, Argv: []string{"/bin/bash", "-c", probe, "fixture", module}}); err != nil {
		t.Fatalf("sealed module cache was writable: %v", err)
	}
	var scoped *fullExecutor
	if os.Getenv("TETRA_ADMISSION_INTEGRATION") == "1" {
		locks := filepath.Join(root, ".cache", "admission-locks")
		executor, err := admission.New(admission.Config{
			StateDir: filepath.Join(locks, "verify-admission"), LegacyDir: locks,
		})
		if err != nil {
			t.Fatal(err)
		}
		if limitation := executor.Limitation(); limitation != "" {
			t.Fatalf("real admission unavailable: %s", limitation)
		}
		scoped = &fullExecutor{inner: executor}
		scoped.module.Store(tracked.module.Load())
		var stdout, stderr bytes.Buffer
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		out, err := scoped.Run(ctx, verifyexec.Job{RunKey: "full-isolation-fixture",
			Name: "full isolation fixture", Class: "cold", Dir: path, Env: env,
			Argv:           []string{"/bin/bash", "-c", probe, "fixture", module},
			CompilerWeight: 1, MemoryMiB: 256, CPUBudgetSeconds: 30,
			Stdout: &stdout, Stderr: &stderr})
		cancel()
		if err != nil || out.ExitCode != 0 || out.CPUBudgetExceeded {
			t.Fatalf("admitted job failed: %+v %v: %s", out, err, stderr.String())
		}
		parity, err := mapProcessAttributes(context.Background(), scoped,
			"full-process-parity-fixture", path, env)
		if err != nil || !parity {
			t.Fatalf("admitted process attributes differ from caller: parity=%t err=%v", parity, err)
		}
	}
	for _, badEnv := range [][]string{
		{"PATH=/usr/bin:/bin", "GOMODCACHE=" + module, "GOROOT=" + goRoot},
		append(append([]string(nil), env...), "GOROOT=/different"),
	} {
		if _, err := tracked.Run(context.Background(), verifyexec.Job{Dir: path, Env: badEnv,
			CompilerWeight: 1, Argv: []string{"/bin/true"}}); err == nil {
			t.Fatal("unbound Go environment was accepted")
		}
	}
	if err := fullCommand(context.Background(), "btrfs", "property", "set", "-ts", module,
		"ro", "false"); err != nil {
		t.Fatal(err)
	}
	if err := provider.verifyImage(context.Background(), lease); err == nil {
		t.Fatal("writable module cache was accepted")
	}
	if err := fullCommand(context.Background(), "btrfs", "property", "set", "-ts", module,
		"ro", "true"); err != nil {
		t.Fatal(err)
	}
	moved := module + "-moved"
	if err := os.Rename(module, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(module, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(module, "input"),
		[]byte("replacement\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := provider.verifyImage(context.Background(), lease); err == nil {
		t.Fatal("replaced module cache was accepted")
	}
	boundProbe := `test "$(cat "$1/input")" = replacement; test ! -e /proc/self/fd/6`
	if _, err := tracked.Run(context.Background(), verifyexec.Job{Dir: path, Env: env,
		CompilerWeight: 1,
		Argv:           []string{"/bin/bash", "-ec", boundProbe, "fixture", module}}); err != nil {
		t.Fatalf("ordinary job did not see the replaced module directory: %v", err)
	}
	if scoped != nil {
		var stderr bytes.Buffer
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		out, err := scoped.Run(ctx, verifyexec.Job{RunKey: "full-isolation-fixture",
			Name: "pinned module fixture", Class: "cold", Dir: path, Env: env,
			Argv:           []string{"/bin/bash", "-ec", boundProbe, "fixture", module},
			CompilerWeight: 1, MemoryMiB: 256, CPUBudgetSeconds: 30, Stderr: &stderr})
		cancel()
		if err != nil || out.ExitCode != 0 || out.CPUBudgetExceeded {
			t.Fatalf("admitted job did not see replacement: %+v %v: %s", out, err, stderr.String())
		}
	}
	if err := os.Remove(filepath.Join(module, "input")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(module); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(moved, module); err != nil {
		t.Fatal(err)
	}
	write("source.go", "package changed\n")
	if err := provider.verifyImage(context.Background(), lease); err == nil {
		t.Fatal("changed live tree was accepted")
	}
	// A run that did not pass keeps its tree, and the next full check takes the slot.
	if err := lease.Release(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	identity, err := slot.Identity(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	marker, err := os.ReadFile(filepath.Join(root, ".cache/verify/slots/1.marker"))
	if err != nil || string(marker) != "tetra.verify.slot.v1 idle "+identity+"\n" {
		t.Fatalf("kept full slot marker: %q, %v", marker, err)
	}
	if _, err := os.Lstat(filepath.Join(path, "source.go")); err != nil {
		t.Fatalf("kept full slot lost its tree: %v", err)
	}
	next, err := provider.Acquire(context.Background(), slot.Full)
	if err != nil {
		t.Fatalf("a kept full slot refused the next full check: %v", err)
	}
	if next.Path() != path {
		t.Fatalf("next full check used %s", next.Path())
	}
	if err := next.Release(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if _, err := drainRetiredSlots(context.Background(), root); err != nil {
		t.Fatalf("remove the kept tree: %v", err)
	}
	retained = false
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("released slot still exists: %v", err)
	}
}

func TestFullSlotKeptTreeLeavesAnIdleMarker(t *testing.T) {
	for name, tc := range map[string]struct {
		recorded, actual string
		uncertain        bool
		want             string
	}{
		"certain scope":   {"7:42", "7:42", false, "tetra.verify.slot.v1 idle 7:42\n"},
		"uncertain scope": {"7:42", "7:42", true, "tetra.verify.slot.v1 busy\n"},
		"replaced tree":   {"7:42", "7:43", false, "tetra.verify.slot.v1 busy\n"},
		"unknown tree":    {"", "", false, "tetra.verify.slot.v1 busy\n"},
	} {
		root := t.TempDir()
		path, marker := filepath.Join(root, "slot"), filepath.Join(root, "marker")
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(marker, []byte("tetra.verify.slot.v1 busy\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		lock, err := os.Create(filepath.Join(root, "lock"))
		if err != nil {
			t.Fatal(err)
		}
		tracker := &fullExecutor{inner: fullSlotNoopExecutor{}}
		tracker.uncertain.Store(tc.uncertain)
		provider := &fullSlots{executor: tracker,
			identify: func(context.Context, string) (string, error) { return tc.actual, nil }}
		lease := &fullLease{provider: provider, reserved: &reservedSlot{path: path,
			marker: marker, lock: lock, identity: tc.recorded}}
		if err := lease.Release(context.Background(), true); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got, err := os.ReadFile(marker)
		if err != nil || string(got) != tc.want {
			t.Fatalf("%s: marker %q, %v", name, got, err)
		}
		if _, err := os.Lstat(path); err != nil {
			t.Fatalf("%s: kept tree was removed: %v", name, err)
		}
	}
}

type fullSlotRecordingExecutor struct{ jobs []verifyexec.Job }

func (e *fullSlotRecordingExecutor) Run(_ context.Context,
	job verifyexec.Job,
) (verifyexec.Outcome, error) {
	e.jobs = append(e.jobs, job)
	return verifyexec.Outcome{}, nil
}

func TestFullExecutorBindsCodeGraphCopyToItsLeg(t *testing.T) {
	image := t.TempDir()
	copyPath := filepath.Join(image, ".cache", "codegraph-run-1")
	digest := "sha256:" + strings.Repeat("ab", 32)
	inner := &fullSlotRecordingExecutor{}
	prepared := 0
	tracked := &fullExecutor{inner: inner,
		codeGraph: func(_ context.Context, dir string) (string, string, error) {
			prepared++
			if dir != image || len(inner.jobs) != 1 {
				t.Errorf("copy prepared for %s after %d jobs", dir, len(inner.jobs))
			}
			return copyPath, digest, nil
		}}
	env := []string{"PATH=/usr/bin", codeGraphVariable + "=/stale"}
	other, err := tracked.Run(context.Background(),
		verifyexec.Job{Name: "merge.go", Dir: image, Env: env})
	if err != nil || len(other.Bound) != 0 || prepared != 0 {
		t.Fatalf("other leg: bound=%v prepared=%d error=%v", other.Bound, prepared, err)
	}
	var log strings.Builder
	graph, err := tracked.Run(context.Background(),
		verifyexec.Job{Name: codeGraphLeg, Dir: image, Env: env, Stdout: &log})
	want := []string{codeGraphVariable + "=" + copyPath, "codegraph_copy_digest=" + digest}
	if err != nil || prepared != 1 || len(inner.jobs) != 2 ||
		strings.Join(graph.Bound, "\n") != strings.Join(want, "\n") ||
		!strings.Contains(log.String(), digest) {
		t.Fatalf("graph leg: bound=%v prepared=%d log=%q error=%v", graph.Bound, prepared,
			log.String(), err)
	}
	seen := 0
	for _, item := range inner.jobs[1].Env {
		if strings.HasPrefix(item, codeGraphVariable+"=") {
			seen++
			if item != want[0] {
				t.Fatalf("graph leg saw %q", item)
			}
		}
	}
	if seen != 1 || strings.Join(inner.jobs[0].Env, "\n") != strings.Join(env, "\n") {
		t.Fatalf("graph variable count=%d, other leg env=%v", seen, inner.jobs[0].Env)
	}
}

func TestFullExecutorRefusesCodeGraphLegOnCopyMismatch(t *testing.T) {
	image := t.TempDir()
	for name, prepare := range map[string]func(context.Context, string) (string, string, error){
		"differs": func(context.Context, string) (string, string, error) {
			return "", "", errors.New("CodeGraph copy differs from captured input")
		},
		"no digest": func(context.Context, string) (string, string, error) {
			return filepath.Join(image, "copy"), "", nil
		},
		"relative copy": func(context.Context, string) (string, string, error) {
			return "copy", "sha256:" + strings.Repeat("ab", 32), nil
		},
		"bare digest": func(context.Context, string) (string, string, error) {
			return filepath.Join(image, "copy"), strings.Repeat("ab", 32), nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			inner := &fullSlotRecordingExecutor{}
			tracked := &fullExecutor{inner: inner, codeGraph: prepare}
			out, err := tracked.Run(context.Background(),
				verifyexec.Job{Name: codeGraphLeg, Dir: image})
			if err == nil || !strings.Contains(err.Error(), codeGraphLeg+" refused") ||
				len(inner.jobs) != 0 || len(out.Bound) != 0 {
				t.Fatalf("jobs=%d bound=%v error=%v", len(inner.jobs), out.Bound, err)
			}
			if _, err := tracked.Run(context.Background(),
				verifyexec.Job{Name: "merge.go", Dir: image}); err != nil || len(inner.jobs) != 1 {
				t.Fatalf("another leg was refused too: jobs=%d error=%v", len(inner.jobs), err)
			}
		})
	}
}
