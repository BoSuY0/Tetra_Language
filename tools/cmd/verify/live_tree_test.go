package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/admission"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
)

type liveExecutor struct {
	t       *testing.T
	root    string
	invoked bool
	err     error
}

type liveNarrower struct{}

func (liveNarrower) Skip(context.Context, string) (string, error) { return "proof", nil }

func (f *liveExecutor) Run(_ context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	f.invoked = true
	if job.Dir != f.root {
		f.t.Errorf("live job directory = %s", job.Dir)
	}
	owner, err := os.ReadFile(filepath.Join(f.root, ".cache/memory-w3-20261011/locks/tree/owner"))
	if err != nil || !strings.Contains(string(owner), "protocol=v2") {
		f.t.Errorf("job did not hold the tree lock: %s, %v", owner, err)
	}
	_, _ = fmt.Fprintln(job.Stdout,
		`{"Action":"pass","Package":"tetra_language/sample","Test":"TestLive","Elapsed":0.01}`)
	return verifyexec.Outcome{ExitCode: 0}, f.err
}

func TestUncertainLiveScopeRetainsTreeLock(t *testing.T) {
	root, id := liveFixture(t)
	oldFS, oldServices := filesystemIsBtrfs, services
	t.Cleanup(func() { filesystemIsBtrfs, services = oldFS, oldServices })
	filesystemIsBtrfs = func(string) (bool, error) { return false, nil }
	services = verify.Services{Executor: &liveExecutor{t: t, root: root,
		err: fmt.Errorf("executor: %w", admission.ErrScopeUncertain)}}
	opts := options{Selectors: []string{"TestLive"}, Budget: 120 * time.Second, NoWait: true}
	tests, manifest, err := selected(root, opts)
	if err != nil {
		t.Fatal(err)
	}
	log, err := ledger.Open(filepath.Join(root, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	r := ledger.Receipt{Status: "incomplete"}
	runOwner(context.Background(), spec{Root: root, ID: id, Options: opts, Tests: tests,
		Manifest: &manifest}, root, log, &r)
	if r.Status != "incomplete" || !strings.Contains(strings.Join(r.Warnings, " "),
		"scope is uncertain") {
		t.Fatalf("uncertain receipt = %+v", r)
	}
	lock := &treeLock{dir: filepath.Join(root, ".cache/memory-w3-20261011/locks"),
		run: "verify-" + id}
	if err := lock.checkOwner(); err != nil {
		t.Fatalf("tree lock not retained: %v", err)
	}
}

func TestStaleTrustCannotRunOnLiveTree(t *testing.T) {
	root, id := liveFixture(t)
	oldFS, oldServices := filesystemIsBtrfs, services
	t.Cleanup(func() { filesystemIsBtrfs, services = oldFS, oldServices })
	filesystemIsBtrfs = func(string) (bool, error) { return false, nil }
	executor := &liveExecutor{t: t, root: root}
	services = verify.Services{Executor: executor}
	opts := options{Selectors: []string{"TestLive"}, Budget: 60 * time.Second, NoWait: true}
	tests, manifest, err := selected(root, opts)
	if err != nil {
		t.Fatal(err)
	}
	log, err := ledger.Open(filepath.Join(root, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	r := ledger.Receipt{Status: "incomplete"}
	runOwner(context.Background(), spec{Root: root, ID: id, Options: opts, Tests: tests,
		Manifest: &manifest, NeedsDerivedTrust: true}, root, log, &r)
	if executor.invoked || r.Status != "incomplete" || !strings.Contains(
		strings.Join(r.Warnings, " "), "stale trust requires a sealed derived-trust run") {
		t.Fatalf("live stale trust: %+v, executor invoked=%t", r, executor.invoked)
	}
}

func liveFixture(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	writeLiveFixture(t, root)
	return root, "20261108T123456-1234567890abcdef"
}

func writeLiveFixture(t *testing.T, root string) {
	t.Helper()
	for _, dir := range []string{".git", "bin", "sample", "scripts/ci",
		".cache/memory-w3-20261011/bin"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(name, data string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), mode); err != nil {
			t.Fatal(err)
		}
	}
	write(".git/index", "index", 0o600)
	write("sample/sample_test.go", "package sample\nimport \"testing\"\n"+
		"func TestLive(t *testing.T) {}\n", 0o600)
	write("scripts/ci/verify-slot-manifest.json", `{"schema":"tetra.verify.slot-manifest.v1"}`,
		0o600)
	write("bin/git", "#!/bin/sh\nwhile [ \"$1\" = -c ]; do shift 2; done\n"+
		"case \"$1 $2\" in\n"+
		"'rev-parse --verify') printf 'tree\\n';;\n"+
		"'rev-parse --git-path') printf '.git/index\\n';;\n"+
		"'ls-files -z') printf 'sample/sample_test.go\\0';;\n"+
		"'ls-files -v') printf 'H sample/sample_test.go\\0';;\n"+
		"*) exit 1;;\nesac\n", 0o700)
	write(".cache/memory-w3-20261011/bin/lock-try", "#!/bin/sh\n"+
		"mkdir \"$LOCK_DIR/tree\" 2>/dev/null || exit 1\n"+
		"printf 'run=%s\\nprotocol=v2\\n' \"$1\" > \"$LOCK_DIR/tree/owner\"\n", 0o700)
	t.Setenv("PATH", filepath.Join(root, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestNonBtrfsRunsUnderLockAndCannotAnchor(t *testing.T) {
	root, id := liveFixture(t)
	oldFS, oldServices := filesystemIsBtrfs, services
	t.Cleanup(func() { filesystemIsBtrfs, services = oldFS, oldServices })
	// A Btrfs cache on a non-Btrfs source must still use the live-tree path.
	filesystemIsBtrfs = func(path string) (bool, error) { return path != root, nil }
	executor := &liveExecutor{t: t, root: root}
	services = verify.Services{Executor: executor, Narrower: liveNarrower{}}
	dir := filepath.Join(root, "run")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	log, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	r := ledger.Receipt{Status: "incomplete"}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	opts := options{
		Selectors: []string{"TestLive"}, Budget: 120 * time.Second, NoWait: true,
	}
	tests, manifest, err := selected(root, opts)
	if err != nil {
		t.Fatal(err)
	}
	runOwner(ctx, spec{Root: root, ID: id, Options: opts, Tests: tests, Manifest: &manifest},
		dir, log, &r)
	if !executor.invoked || r.Status != "passed" || r.Sealed || r.FullCheckEligible ||
		r.GitTree != "" || r.RequireFullImage() == nil || r.RequireFullCheck() == nil ||
		r.ImageKind != "unsealed live-tree run" {
		t.Fatalf("live receipt = %+v, executor invoked = %v", r, executor.invoked)
	}
	if !strings.Contains(strings.Join(r.Warnings, " "), "writers may ignore the tree lock") {
		t.Fatalf("missing live-tree warning: %v", r.Warnings)
	}
	if !strings.Contains(strings.Join(r.Warnings, " "), "proof narrowing is disabled") {
		t.Fatalf("missing proof warning: %v", r.Warnings)
	}
	tree := filepath.Join(root, ".cache/memory-w3-20261011/locks/tree")
	if _, err := os.Stat(tree); !os.IsNotExist(err) {
		t.Fatalf("tree lock was not released: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "ledger.jsonl"))
	if err != nil || strings.Count(string(raw), `"kind":"capture_phase"`) != 10 {
		t.Fatalf("capture phases: %s, %v", raw, err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.Contains(line, `"kind":"capture_phase"`) &&
			!strings.Contains(line, `"seconds":`) {
			t.Fatalf("capture duration is missing: %s", line)
		}
	}
}

func TestPreflightManifestChangeStopsRun(t *testing.T) {
	root, id := liveFixture(t)
	opts := options{Selectors: []string{"TestLive"}, Budget: 60 * time.Second, NoWait: true}
	tests, manifest, err := selected(root, opts)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "scripts/ci/verify-slot-manifest.json")
	if err := os.WriteFile(path, []byte(`{"schema":"tetra.verify.slot-manifest.v1",`+
		`"ignored_inputs":["new"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	log, err := ledger.Open(filepath.Join(root, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	r := ledger.Receipt{Status: "incomplete"}
	runOwner(context.Background(), spec{Root: root, ID: id, Options: opts, Tests: tests,
		Manifest: &manifest}, root, log, &r)
	if r.Status != "incomplete" || !strings.Contains(strings.Join(r.Warnings, " "),
		"manifest changed since preflight") {
		t.Fatalf("manifest change did not stop run: %+v", r)
	}
}

func TestTreeLockDoesNotRemoveAnotherOwner(t *testing.T) {
	root, id := liveFixture(t)
	tree := filepath.Join(root, ".cache/memory-w3-20261011/locks/tree")
	if err := os.MkdirAll(tree, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "owner"), []byte("run=other\nprotocol=v2\n"),
		0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	if _, err := acquireTreeLock(ctx, root, id); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected lock deadline, got %v", err)
	}
	if raw, err := os.ReadFile(filepath.Join(tree, "owner")); err != nil ||
		string(raw) != "run=other\nprotocol=v2\n" {
		t.Fatalf("another owner's lock changed: %s, %v", raw, err)
	}
}
