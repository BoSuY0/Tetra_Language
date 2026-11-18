//go:build linux

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/slot"
)

type retiredSlotFixture struct {
	root, path, base, identity string
	manifest                   slot.Manifest
}

func newRetiredSlotFixture(t *testing.T, files int, sealed bool) retiredSlotFixture {
	t.Helper()
	originalSpawn := spawnRetiredCleaner
	spawnRetiredCleaner = func(string) error { return nil }
	t.Cleanup(func() { spawnRetiredCleaner = originalSpawn })
	base := os.Getenv("TETRA_MUTATION_TEST_DIR")
	if base == "" {
		t.Skip("set TETRA_MUTATION_TEST_DIR for the Btrfs fixture")
	}
	root, err := os.MkdirTemp(base, "retired-slot-")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ".cache/v/1")
	locks := filepath.Join(root, ".cache/verify/slots")
	for _, dir := range []string{filepath.Dir(path), locks} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	manifest := slot.Manifest{Scratch: []string{".cache", ".tetra_cache"}}
	t.Cleanup(func() {
		paths := []string{path}
		entries, _ := os.ReadDir(retiredBase(root))
		for _, entry := range entries {
			paths = append(paths, filepath.Join(retiredBase(root), entry.Name(), "tree"))
		}
		for _, p := range paths {
			if _, err := os.Lstat(p); err == nil {
				if err := slot.Cleanup(context.Background(), p, manifest.Scratch); err != nil {
					t.Errorf("clean fixture %s: %v", p, err)
				}
			}
		}
		if err := os.RemoveAll(root); err != nil {
			t.Error(err)
		}
	})
	btrfsFixtureCommand(t, "subvolume", "create", path)
	for _, scratch := range manifest.Scratch {
		p := filepath.Join(path, scratch)
		btrfsFixtureCommand(t, "subvolume", "create", p)
		if err := os.WriteFile(filepath.Join(p, "scratch-file"), []byte("scratch"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < files; i++ {
		dir := filepath.Join(path, fmt.Sprintf("dir-%03d", i/100))
		if i%100 == 0 {
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("file-%03d", i%100)),
			[]byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if sealed {
		btrfsFixtureCommand(t, "property", "set", "-ts", path, "ro", "true")
	}
	identity, err := slot.Identity(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(locks, "1.marker")
	if err := os.WriteFile(marker, []byte("tetra.verify.slot.v1 idle "+identity+"\n"),
		0o600); err != nil {
		t.Fatal(err)
	}
	return retiredSlotFixture{root, path, locks, identity, manifest}
}

func heldSlot(t *testing.T, root string) (string, retiredSlotRecord) {
	t.Helper()
	entries, err := os.ReadDir(retiredBase(root))
	if err != nil || len(entries) != 1 {
		t.Fatalf("held entries=%v error=%v", entries, err)
	}
	dir := filepath.Join(retiredBase(root), entries[0].Name())
	record, err := readRetiredRecord(dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir, record
}

func TestRetiredSlotConcurrentCleanup(t *testing.T) {
	f := newRetiredSlotFixture(t, 5, true)
	original := cleanupRetiredSlot
	cleanupRetiredSlot = func(ctx context.Context, path, identity string, scratch []string) error {
		t.Fatal("reservation must not remove the held tree")
		return nil
	}
	t.Cleanup(func() { cleanupRetiredSlot = original })
	group := &retiredCleanups{}
	ctx := context.WithValue(context.Background(), retiredCleanupKey{}, group)
	s, err := reserve(ctx, f.root, f.manifest)
	if err != nil {
		t.Fatal(err)
	}
	dir, record := heldSlot(t, f.root)
	if record.Identity != f.identity || strings.Join(record.Scratch, ",") != ".cache,.tetra_cache" {
		t.Fatalf("held record=%+v", record)
	}
	for _, name := range []string{"dir-000/file-000", ".cache/scratch-file"} {
		if _, err := os.Stat(filepath.Join(dir, "tree", name)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Lstat(f.path); !os.IsNotExist(err) {
		t.Fatalf("fixed slot still occupied: %v", err)
	}
	btrfsFixtureCommand(t, "subvolume", "create", f.path)
	receipt := ledger.Receipt{Status: "passed"}
	collectRetiredWarnings(&receipt, group)
	if receipt.Status != "passed" || len(receipt.Warnings) != 0 {
		t.Fatalf("receipt=%+v", receipt)
	}
	if err := s.release(false); err != nil {
		t.Fatal(err)
	}
	cleanupRetiredSlot = original
	if _, err := drainRetiredSlots(context.Background(), f.root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatalf("held directory remains: %v", err)
	}
}

func TestRetiredSlotFailureAndRecovery(t *testing.T) {
	f := newRetiredSlotFixture(t, 2, true)
	original := cleanupRetiredSlot
	cleanupRetiredSlot = func(context.Context, string, string, []string) error {
		return errors.New("fixture removal failure")
	}
	t.Cleanup(func() { cleanupRetiredSlot = original })
	group := &retiredCleanups{}
	ctx := context.WithValue(context.Background(), retiredCleanupKey{}, group)
	s, err := reserve(ctx, f.root, f.manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.release(false); err != nil {
		t.Fatal(err)
	}
	receipt := ledger.Receipt{Status: "passed"}
	collectRetiredWarnings(&receipt, group)
	if receipt.Status != "passed" || len(receipt.Warnings) != 0 {
		t.Fatalf("receipt=%+v", receipt)
	}
	dir, _ := heldSlot(t, f.root)
	if _, err := drainRetiredSlots(context.Background(), f.root); err == nil ||
		!strings.Contains(err.Error(), "fixture removal failure") {
		t.Fatalf("cleanup failure=%v", err)
	}
	cleanupRetiredSlot = original
	if _, err := drainRetiredSlots(context.Background(), f.root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatalf("recovery left held tree: %v", err)
	}
}

func TestRetiredSlotRenameFallback(t *testing.T) {
	f := newRetiredSlotFixture(t, 3, true)
	original := renameRetiredSlot
	renameRetiredSlot = func(string, string) error { return syscall.EXDEV }
	t.Cleanup(func() { renameRetiredSlot = original })
	group := &retiredCleanups{}
	ctx := context.WithValue(context.Background(), retiredCleanupKey{}, group)
	s, err := reserve(ctx, f.root, f.manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.release(false); err != nil {
		t.Fatal(err)
	}
	warnings := group.wait()
	if len(warnings) != 1 || !strings.Contains(warnings[0], "inline fallback") ||
		!strings.Contains(warnings[0], "cross-device") {
		t.Fatalf("fallback warnings=%v", warnings)
	}
	if _, err := os.Lstat(f.path); !os.IsNotExist(err) {
		t.Fatalf("inline cleanup left slot: %v", err)
	}
}

func TestRetiredSlotPartialCapture(t *testing.T) {
	f := newRetiredSlotFixture(t, 1, false)
	missing := filepath.Join(f.path, ".tetra_cache")
	if err := slot.Cleanup(context.Background(), missing, nil); err != nil {
		t.Fatal(err)
	}
	group := &retiredCleanups{}
	err := retireOrCleanupSlot(f.root, f.path, f.identity, 1, f.manifest.Scratch, group)
	if err != nil {
		t.Fatal(err)
	}
	if warnings := group.wait(); len(warnings) != 0 {
		t.Fatalf("partial image used a fallback: %v", warnings)
	}
	dir, _ := heldSlot(t, f.root)
	if _, err := os.Stat(filepath.Join(dir, "tree", "dir-000", "file-000")); err != nil {
		t.Fatalf("partial tree was removed in the request: %v", err)
	}
	if _, err := drainRetiredSlots(context.Background(), f.root); err != nil {
		t.Fatal(err)
	}
}

func TestRetiredSlotSealedAndUnsealed(t *testing.T) {
	for _, sealed := range []bool{true, false} {
		t.Run(fmt.Sprintf("sealed=%t", sealed), func(t *testing.T) {
			f := newRetiredSlotFixture(t, 1, sealed)
			group := &retiredCleanups{}
			ctx := context.WithValue(context.Background(), retiredCleanupKey{}, group)
			s, err := reserve(ctx, f.root, f.manifest)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.release(false); err != nil {
				t.Fatal(err)
			}
			if warnings := group.wait(); len(warnings) != 0 {
				t.Fatalf("warnings=%v", warnings)
			}
			if _, err := os.Lstat(f.path); !os.IsNotExist(err) {
				t.Fatalf("slot still exists: %v", err)
			}
		})
	}
}

func TestRetiredSlotCrashBeforeRename(t *testing.T) {
	f := newRetiredSlotFixture(t, 2, false)
	dir := filepath.Join(retiredBase(f.root), "1-prepared")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	record := retiredSlotRecord{Schema: "tetra.verify.retired-slot.v1", Identity: f.identity,
		Scratch: f.manifest.Scratch}
	data, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "record.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "lock"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	group := &retiredCleanups{}
	ctx := context.WithValue(context.Background(), retiredCleanupKey{}, group)
	s, err := reserve(ctx, f.root, f.manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.release(false); err != nil {
		t.Fatal(err)
	}
	if warnings := group.wait(); len(warnings) != 0 {
		t.Fatal(warnings)
	}
	if _, err := drainRetiredSlots(context.Background(), f.root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatalf("abandoned preparation remains: %v", err)
	}
	if _, err := os.Lstat(f.path); !os.IsNotExist(err) {
		t.Fatalf("unsealed slot remains: %v", err)
	}
}

func TestRetiredSlotCrashHelper(t *testing.T) {
	dir := os.Getenv("TETRA_RETIRED_CRASH_FIXTURE")
	if dir == "" {
		return
	}
	lock, err := openRetiredLock(dir, syscall.O_RDWR)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	fmt.Println("retired-lock-ready")
	_, _ = io.Copy(io.Discard, os.Stdin)
	_ = lock.Close()
}

func TestRetiredSlotRecoveryAfterProcessDeath(t *testing.T) {
	f := newRetiredSlotFixture(t, 2, false)
	base := retiredBase(f.root)
	if err := os.Mkdir(base, 0o700); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(base, "1-crashed")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	record := retiredSlotRecord{Schema: "tetra.verify.retired-slot.v1", Identity: f.identity,
		Scratch: f.manifest.Scratch}
	data, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "record.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "lock"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(f.path, filepath.Join(dir, "tree")); err != nil {
		t.Fatal(err)
	}
	child := exec.Command(os.Args[0], "-test.run=^TestRetiredSlotCrashHelper$")
	child.Env = append(os.Environ(), "TETRA_RETIRED_CRASH_FIXTURE="+dir)
	stdout, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdin, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait(); _ = stdin.Close() })
	if !bufio.NewScanner(stdout).Scan() {
		t.Fatal("child did not lock the held tree")
	}
	if processed, err := drainRetiredSlots(context.Background(), f.root); err != nil || processed {
		t.Fatalf("busy cleanup processed=%t err=%v", processed, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "tree")); err != nil {
		t.Fatal(err)
	}
	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = child.Wait()
	recovered := &retiredCleanups{}
	ctx := context.WithValue(context.Background(), retiredCleanupKey{}, recovered)
	s, err := reserve(ctx, f.root, f.manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.release(false); err != nil {
		t.Fatal(err)
	}
	if warnings := recovered.wait(); len(warnings) != 0 {
		t.Fatal(warnings)
	}
	if _, err := drainRetiredSlots(context.Background(), f.root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatalf("crashed owner's tree remains: %v", err)
	}
}

func TestRetiredSlotRecoveryRejectsChangedIdentity(t *testing.T) {
	f := newRetiredSlotFixture(t, 1, false)
	dir := filepath.Join(retiredBase(f.root), "1-wrong-identity")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	record := retiredSlotRecord{Schema: "tetra.verify.retired-slot.v1", Identity: "wrong",
		Scratch: f.manifest.Scratch}
	data, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "record.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "lock"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(f.path, filepath.Join(dir, "tree")); err != nil {
		t.Fatal(err)
	}
	_, err = drainRetiredSlots(context.Background(), f.root)
	if err == nil || !strings.Contains(err.Error(), "identity changed") {
		t.Fatalf("cleanup error=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "tree", "dir-000/file-000")); err != nil {
		t.Fatalf("changed tree was removed: %v", err)
	}
}

func TestRetiredSlotReserveTiming(t *testing.T) {
	old := newRetiredSlotFixture(t, 18000, true)
	started := time.Now()
	s, _, err := tryReserve(old.root, old.base, old.manifest)
	before := time.Since(started)
	if err != nil || s == nil {
		t.Fatalf("inline reserve: %v", err)
	}
	if err := s.release(false); err != nil {
		t.Fatal(err)
	}
	current := newRetiredSlotFixture(t, 18000, true)
	group := &retiredCleanups{}
	ctx := context.WithValue(context.Background(), retiredCleanupKey{}, group)
	started = time.Now()
	s, err = reserve(ctx, current.root, current.manifest)
	after := time.Since(started)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.release(false); err != nil {
		t.Fatal(err)
	}
	if warnings := group.wait(); len(warnings) != 0 {
		t.Fatal(warnings)
	}
	if _, err := drainRetiredSlots(context.Background(), current.root); err != nil {
		t.Fatal(err)
	}
	t.Logf("reserve 18,000 files: inline=%s, background=%s", before, after)
}

func TestRetiredSlotMetadataHeadroomWait(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(retiredBase(root), "1-active")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	lock, err := openRetiredLock(dir, syscall.O_CREAT|syscall.O_EXCL|syscall.O_RDWR)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	origRequire, origMeasure := requireSlotMetadataHeadroom, measureSlotMetadataHeadroom
	t.Cleanup(func() {
		requireSlotMetadataHeadroom, measureSlotMetadataHeadroom = origRequire, origMeasure
	})
	measured := make(chan struct{})
	requireSlotMetadataHeadroom = func(context.Context, string) error {
		close(measured)
		return &slot.MetadataHeadroomError{Bytes: 1}
	}
	measureSlotMetadataHeadroom = func(context.Context, string) (uint64, bool, error) {
		return 2 << 30, true, nil
	}
	done := make(chan error, 1)
	go func() { done <- requireImageHeadroom(context.Background(), root, root) }()
	<-measured
	select {
	case err := <-done:
		t.Fatalf("headroom check did not wait: %v", err)
	case <-time.After(30 * time.Millisecond):
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(imageInventory(root)); !os.IsNotExist(err) {
		t.Fatalf("retention ran despite recovered headroom: %v", err)
	}
}

func TestRetiredSlotHeadroomWaitBeforeRefusal(t *testing.T) {
	base := os.Getenv("TETRA_MUTATION_TEST_DIR")
	if base == "" {
		t.Skip("set TETRA_MUTATION_TEST_DIR for the Btrfs fixture")
	}
	root, err := os.MkdirTemp(base, "retired-headroom-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	dir := filepath.Join(retiredBase(root), "1-active")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	lock, err := openRetiredLock(dir, syscall.O_CREAT|syscall.O_EXCL|syscall.O_RDWR)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := "#!/bin/sh\nprintf '%s\\n' 'Metadata, DUP: total=2GiB, used=1GiB' " +
		"'GlobalReserve, single: total=512MiB, used=0B'\n"
	if err := os.WriteFile(filepath.Join(bin, "btrfs"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	origRequire, origMeasure := requireSlotMetadataHeadroom, measureSlotMetadataHeadroom
	t.Cleanup(func() {
		requireSlotMetadataHeadroom, measureSlotMetadataHeadroom = origRequire, origMeasure
	})
	first, second := make(chan struct{}), make(chan struct{})
	requireSlotMetadataHeadroom = func(context.Context, string) error {
		close(first)
		return &slot.MetadataHeadroomError{Bytes: 1}
	}
	measureSlotMetadataHeadroom = func(context.Context, string) (uint64, bool, error) {
		close(second)
		return 1, true, nil
	}
	done := make(chan error, 1)
	go func() { done <- requireImageHeadroom(context.Background(), root, root) }()
	<-first
	select {
	case err := <-done:
		t.Fatalf("headroom check did not wait: %v", err)
	case <-time.After(30 * time.Millisecond):
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	err = <-done
	var low *slot.MetadataHeadroomError
	if !errors.As(err, &low) {
		t.Fatalf("shortage was not refused: %v", err)
	}
	select {
	case <-second:
	default:
		t.Fatal("headroom was not remeasured after waiting")
	}
}
