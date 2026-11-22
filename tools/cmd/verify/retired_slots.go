//go:build linux

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/slot"
)

type retiredSlotRecord struct {
	Schema   string   `json:"schema"`
	Identity string   `json:"identity"`
	Scratch  []string `json:"scratch"`
	Run      string   `json:"run,omitempty"`
}

type retiredCleanupKey struct{}

type retiredCleanups struct {
	mu       sync.Mutex
	warnings []string
}

var renameRetiredSlot = os.Rename
var cleanupRetiredSlot = slot.CleanupRetained

type retiredMovedError struct{ err error }

func (e *retiredMovedError) Error() string { return e.err.Error() }
func (e *retiredMovedError) Unwrap() error { return e.err }

func (g *retiredCleanups) warn(message string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.warnings = append(g.warnings, message)
}

func (g *retiredCleanups) wait() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.warnings...)
}

func collectRetiredWarnings(receipt *ledger.Receipt, g *retiredCleanups) {
	receipt.Warnings = append(receipt.Warnings, g.wait()...)
}

func slotTreeBase(root string) string { return filepath.Join(root, ".cache/v") }

func retiredBase(root string) string { return filepath.Join(root, ".cache/v-retired") }

func openRetiredLock(dir string, flags int) (*os.File, error) {
	fd, err := syscall.Open(filepath.Join(dir, "lock"),
		flags|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), "retired-slot-lock")
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, errors.Join(errors.New("invalid retired slot lock"), err)
	}
	return f, nil
}

// retireSlot records the removal before moving the tree. Its lock protects both
// preparation and removal, including against recovery in another process.
func retireSlot(root, path, identity string, number int, scratch []string,
	g *retiredCleanups,
) (returnErr error) {
	return retireTree(root, path, identity, number, scratch, "")
}

func retireOrCleanupSlot(root, path, identity string, number int, scratch []string,
	g *retiredCleanups,
) error {
	if g == nil {
		return slot.Cleanup(context.Background(), path, scratch)
	}
	err := retireSlot(root, path, identity, number, scratch, g)
	if err == nil {
		return nil
	}
	var moved *retiredMovedError
	if errors.As(err, &moved) {
		g.warn(fmt.Sprintf("slot %d retirement sync failed: %v", number, err))
		return nil
	}
	g.warn(fmt.Sprintf("slot %d cleanup used inline fallback: %v", number, err))
	return slot.Cleanup(context.Background(), path, scratch)
}

func retireTree(root, path, identity string, number int, scratch []string,
	run string,
) (returnErr error) {
	ctx := context.Background()
	if err := slot.ValidateRetainedCleanup(ctx, path, identity, scratch); err != nil {
		return err
	}
	base := retiredBase(root)
	for _, dir := range []string{root, filepath.Join(root, ".cache"), base} {
		if err := canonicalOptionalDirectory(dir); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(base, 0o700); err != nil {
		return err
	}
	if err := syncDirectory(filepath.Dir(base)); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(base, fmt.Sprintf("%d-", number))
	if err != nil {
		return err
	}
	var lock *os.File
	moved := false
	defer func() {
		if moved {
			return
		}
		if lock != nil {
			_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
			_ = lock.Close()
		}
		for _, name := range []string{"record.json", "lock"} {
			if err := os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
				returnErr = errors.Join(returnErr, err)
			}
		}
		if err := os.Remove(dir); err != nil && !os.IsNotExist(err) {
			returnErr = errors.Join(returnErr, err)
		}
	}()
	lock, err = openRetiredLock(dir, syscall.O_CREAT|syscall.O_EXCL|syscall.O_RDWR)
	if err != nil {
		return err
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return err
	}
	record := retiredSlotRecord{Schema: "tetra.verify.retired-slot.v1", Identity: identity,
		Scratch: append([]string(nil), scratch...), Run: run}
	f, err := os.OpenFile(filepath.Join(dir, "record.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	err = json.NewEncoder(f).Encode(record)
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	if err = syncDirectory(dir); err != nil {
		return err
	}
	if err = syncDirectory(base); err != nil {
		return err
	}
	if err = fullCommand(ctx, "btrfs", "property", "set", "-ts", path, "ro", "false"); err != nil {
		return err
	}
	if err = renameRetiredSlot(path, filepath.Join(dir, "tree")); err != nil {
		return err
	}
	moved = true
	syncErr := errors.Join(syncDirectory(filepath.Dir(path)), syncDirectory(dir))
	_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	_ = lock.Close()
	if syncErr != nil {
		return &retiredMovedError{syncErr}
	}
	return nil
}

func readRetiredRecord(dir string) (retiredSlotRecord, error) {
	var record retiredSlotRecord
	fd, err := syscall.Open(filepath.Join(dir, "record.json"),
		syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return record, err
	}
	f := os.NewFile(uintptr(fd), "retired-slot-record")
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return record, errors.Join(errors.New("invalid retired slot record"), err)
	}
	if err := decodeBoundedJSON(f, 1<<20, &record, true); err != nil {
		return record, err
	}
	if record.Schema != "tetra.verify.retired-slot.v1" || record.Identity == "" {
		return record, errors.New("invalid retired slot record")
	}
	return record, nil
}

func cleanRetiredSlot(ctx context.Context, root, dir string, record retiredSlotRecord) error {
	sourceParent := slotTreeBase(root)
	if record.Run != "" {
		sourceParent = retainedImageBase(root)
	}
	if err := errors.Join(syncDirectory(sourceParent), syncDirectory(dir)); err != nil {
		return err
	}
	tree := filepath.Join(dir, "tree")
	if _, err := os.Lstat(tree); err == nil {
		if err := cleanupRetiredSlot(ctx, tree, record.Identity,
			record.Scratch); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if record.Run != "" {
		if err := completeRetiredImage(root, record); err != nil {
			return err
		}
	}
	for _, name := range []string{"record.json", "lock"} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if err := os.Remove(dir); err != nil && !os.IsNotExist(err) {
		return err
	}
	return syncDirectory(filepath.Dir(dir))
}

// resumeRetiredSlots starts recovery without performing any removals.
func resumeRetiredSlots(root string, g *retiredCleanups) {
	base := retiredBase(root)
	if err := canonicalOptionalDirectory(base); err != nil {
		g.warn("retired slot recovery: " + err.Error())
		return
	}
	entries, err := os.ReadDir(base)
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		g.warn("retired slot recovery: " + err.Error())
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.Contains(entry.Name(), "-") {
			continue
		}
		dir := filepath.Join(base, entry.Name())
		lock, err := openRetiredLock(dir, syscall.O_RDWR)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			g.warn("retired slot recovery: " + err.Error())
			continue
		}
		if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			_ = lock.Close()
			if !errors.Is(err, syscall.EWOULDBLOCK) {
				g.warn("retired slot recovery: " + err.Error())
			}
			continue
		}
		_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
		_ = lock.Close()
		if err := spawnRetiredCleaner(root); err != nil {
			g.warn("retired slot recovery: " + err.Error())
		}
		return
	}
}

// waitForRetiredSlots waits for active removals in this or another process.
func waitForRetiredSlots(ctx context.Context, root string) (bool, error) {
	base := retiredBase(root)
	if err := canonicalOptionalDirectory(base); err != nil {
		return false, err
	}
	entries, err := os.ReadDir(base)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	waited := false
	for _, entry := range entries {
		if !entry.IsDir() || !strings.Contains(entry.Name(), "-") {
			continue
		}
		lock, err := openRetiredLock(filepath.Join(base, entry.Name()), syscall.O_RDWR)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return waited, err
		}
		err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
			_ = lock.Close()
			continue
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			_ = lock.Close()
			return waited, err
		}
		waited = true
		done := make(chan error, 1)
		go func() {
			err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX)
			if err == nil {
				_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
			}
			_ = lock.Close()
			done <- err
		}()
		select {
		case err := <-done:
			if err != nil {
				return waited, err
			}
		case <-ctx.Done():
			return waited, ctx.Err()
		}
	}
	return waited, nil
}
