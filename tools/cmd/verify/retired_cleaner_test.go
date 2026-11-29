//go:build linux

package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/slot"
)

func TestRetiredSlotCleanerHelper(t *testing.T) {
	root := os.Getenv("TETRA_TEST_CLEANER_ROOT")
	switch os.Getenv("TETRA_TEST_CLEANER_ROLE") {
	case "parent":
		cleanerCommand = func(executable string) *exec.Cmd {
			return exec.Command(executable, "-test.run=^TestRetiredSlotCleanerHelper$")
		}
		if err := os.Setenv("TETRA_TEST_CLEANER_ROLE", "cleaner"); err != nil {
			t.Fatal(err)
		}
		if err := startRetiredCleaner(root); err != nil {
			t.Fatal(err)
		}
		fmt.Println("parent returned")
	case "cleaner":
		inherited, err := io.ReadAll(os.Stdin)
		if err != nil {
			t.Fatal(err)
		}
		gate, err := os.Open(filepath.Join(root, "cleaner-gate"))
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, gate)
		_ = gate.Close()
		runtime.LockOSThread()
		code := runRetiredCleaner(root)
		priority, _, _ := syscall.Syscall(syscall.SYS_GETPRIORITY, syscall.PRIO_PROCESS, 0, 0)
		iopriority, _, _ := syscall.Syscall(syscall.SYS_IOPRIO_GET, 1, 0, 0)
		session, _, _ := syscall.Syscall(syscall.SYS_GETSID, 0, 0, 0)
		result := fmt.Sprintf("%d,%d,%d,%t,%d", code, priority, iopriority>>13,
			int(session) == os.Getpid(), len(inherited))
		runtime.UnlockOSThread()
		if err := os.WriteFile(filepath.Join(root, "cleaner-done"),
			[]byte(result), 0o600); err != nil {
			t.Fatal(err)
		}
	case "blocked-cleaner":
		original := cleanupRetiredSlot
		cleanupRetiredSlot = func(ctx context.Context, path, identity string, scratch []string) error {
			ready := filepath.Join(root, "cleaner-ready")
			if err := os.WriteFile(ready, []byte("ready"), 0o600); err != nil {
				return err
			}
			gate, err := os.Open(filepath.Join(root, "cleaner-gate"))
			if err != nil {
				return err
			}
			_, _ = io.Copy(io.Discard, gate)
			_ = gate.Close()
			return original(ctx, path, identity, scratch)
		}
		if code := runRetiredCleaner(root); code != 0 {
			t.Fatalf("cleaner returned %d", code)
		}
	}
}

func TestRetiredSlotDetachedCleaner(t *testing.T) {
	f := newRetiredSlotFixture(t, 5, true)
	group := &retiredCleanups{}
	ctx := context.WithValue(context.Background(), retiredCleanupKey{}, group)
	s, err := reserve(ctx, f.root, f.manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.release(false); err != nil {
		t.Fatal(err)
	}
	dir, _ := heldSlot(t, f.root)
	gate := filepath.Join(f.root, "cleaner-gate")
	if err := syscall.Mkfifo(gate, 0o600); err != nil {
		t.Fatal(err)
	}
	donePath := filepath.Join(f.root, "cleaner-done")
	if err := syscall.Mkfifo(donePath, 0o600); err != nil {
		t.Fatal(err)
	}
	deadline, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	parent := exec.CommandContext(deadline, os.Args[0], "-test.run=^TestRetiredSlotCleanerHelper$")
	parent.Stdin = strings.NewReader("not for the cleaner")
	parent.Env = append(os.Environ(), "TETRA_TEST_CLEANER_ROOT="+f.root,
		"TETRA_TEST_CLEANER_ROLE=parent")
	output, err := parent.CombinedOutput()
	if err != nil || !strings.Contains(string(output), "parent returned") {
		t.Fatalf("parent or its pipes did not close: %v: %s", err, output)
	}
	if _, err := os.Stat(filepath.Join(dir, "tree")); err != nil {
		t.Fatalf("tree removed before parent exited: %v", err)
	}
	type completion struct {
		result []byte
		err    error
	}
	done := make(chan completion, 1)
	go func() {
		result, err := os.ReadFile(donePath)
		done <- completion{result, err}
	}()
	opened := make(chan error, 1)
	go func() {
		writer, err := os.OpenFile(gate, os.O_WRONLY, 0)
		if err == nil {
			err = writer.Close()
		}
		opened <- err
	}()
	select {
	case err := <-opened:
		if err != nil {
			t.Fatal(err)
		}
	case <-deadline.Done():
		t.Fatal("cleaner did not open its gate")
	}
	var finished completion
	select {
	case finished = <-done:
	case <-deadline.Done():
		t.Fatal("cleaner did not finish")
	}
	// Linux getpriority returns 20 minus the nice value.
	if finished.err != nil || string(finished.result) != "0,1,3,true,0" {
		log, _ := os.ReadFile(filepath.Join(f.root, ".cache/verify/retired-cleaner.log"))
		t.Fatalf("cleaner result=%q error=%v log=%s", finished.result, finished.err, log)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatalf("detached cleaner did not remove the tree: %v", err)
	}
}

func TestRetiredSlotCleanerSingleInstance(t *testing.T) {
	f := newRetiredSlotFixture(t, 1, false)
	path := filepath.Join(f.root, ".cache/verify/retired-cleaner.lock")
	lock, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	if code := runRetiredCleaner(f.root); code != 0 {
		t.Fatalf("second cleaner returned %d", code)
	}
}

func TestRetiredSlotHeadroomWaitsForDetachedCleaner(t *testing.T) {
	f := newRetiredSlotFixture(t, 2, false)
	group := &retiredCleanups{}
	s, err := reserve(context.WithValue(context.Background(), retiredCleanupKey{}, group),
		f.root, f.manifest)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.release(false)
	for _, name := range []string{"cleaner-ready", "cleaner-gate"} {
		if err := syscall.Mkfifo(filepath.Join(f.root, name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	deadline, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	child := exec.CommandContext(deadline, os.Args[0], "-test.run=^TestRetiredSlotCleanerHelper$")
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	child.Env = append(os.Environ(), "TETRA_TEST_CLEANER_ROOT="+f.root,
		"TETRA_TEST_CLEANER_ROLE=blocked-cleaner")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })
	ready := make(chan error, 1)
	go func() {
		_, err := os.ReadFile(filepath.Join(f.root, "cleaner-ready"))
		ready <- err
	}()
	select {
	case err := <-ready:
		if err != nil {
			t.Fatal(err)
		}
	case <-deadline.Done():
		t.Fatal("cleaner did not acquire the tree")
	}
	originalRequire, originalMeasure := requireSlotMetadataHeadroom, measureSlotMetadataHeadroom
	t.Cleanup(func() {
		requireSlotMetadataHeadroom, measureSlotMetadataHeadroom = originalRequire, originalMeasure
	})
	requireSlotMetadataHeadroom = func(context.Context, string) error {
		return &slot.MetadataHeadroomError{Bytes: 1}
	}
	measured := make(chan struct{}, 1)
	measureSlotMetadataHeadroom = func(context.Context, string) (uint64, bool, error) {
		measured <- struct{}{}
		return 2 << 30, true, nil
	}
	result := make(chan error, 1)
	go func() { result <- requireImageHeadroom(deadline, f.root, f.root) }()
	select {
	case err := <-result:
		t.Fatalf("headroom did not wait for the cleaner: %v", err)
	case <-time.After(30 * time.Millisecond):
	}
	gate, err := os.OpenFile(filepath.Join(f.root, "cleaner-gate"), os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_ = gate.Close()
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-deadline.Done():
		t.Fatal("headroom did not resume")
	}
	select {
	case <-measured:
	default:
		t.Fatal("headroom was not measured after detached cleanup")
	}
	if err := child.Wait(); err != nil {
		t.Fatal(err)
	}
}

func TestRetiredSlotRecoverySpawnsWithoutWaiting(t *testing.T) {
	f := newRetiredSlotFixture(t, 1, false)
	calls := 0
	spawnRetiredCleaner = func(root string) error {
		calls++
		if root != f.root {
			t.Fatalf("wrong root: %s", root)
		}
		return nil
	}
	group := &retiredCleanups{}
	ctx := context.WithValue(context.Background(), retiredCleanupKey{}, group)
	first, err := reserve(ctx, f.root, f.manifest)
	if err != nil {
		t.Fatal(err)
	}
	_ = first.release(false)
	dir, _ := heldSlot(t, f.root)
	second, err := reserve(ctx, f.root, f.manifest)
	if err != nil {
		t.Fatal(err)
	}
	_ = second.release(false)
	if calls != 1 {
		t.Fatalf("cleaner starts=%d", calls)
	}
	if _, err := os.Stat(filepath.Join(dir, "tree")); err != nil {
		t.Fatalf("reservation waited for removal: %v", err)
	}
}
