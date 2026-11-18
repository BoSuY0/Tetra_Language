//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
)

var cleanerCommand = func(executable string) *exec.Cmd {
	return exec.Command(executable, "_clean_retired")
}

var spawnRetiredCleaner = startRetiredCleaner

func launchRetiredCleaner(root string) {
	if err := spawnRetiredCleaner(root); err != nil {
		fmt.Fprintln(os.Stderr, "retired slot cleaner:", err)
	}
}

func startRetiredCleaner(root string) error {
	dir := filepath.Join(root, ".cache/verify")
	for _, path := range []string{root, filepath.Join(root, ".cache"), dir} {
		if err := canonicalOptionalDirectory(path); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	fd, err := syscall.Open(filepath.Join(dir, "retired-cleaner.log"),
		syscall.O_CREAT|syscall.O_WRONLY|syscall.O_APPEND|syscall.O_CLOEXEC|syscall.O_NOFOLLOW,
		0o600)
	if err != nil {
		return err
	}
	log := os.NewFile(uintptr(fd), "retired-cleaner-log")
	defer log.Close()
	info, err := log.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return errors.Join(errors.New("invalid cleaner log"), err)
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := cleanerCommand(executable)
	cmd.Dir, cmd.Stdout, cmd.Stderr = root, log, log
	cmd.Env = append(os.Environ(), "TETRA_VERIFY_ROOT="+root)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func runRetiredCleaner(root string) int {
	dir := filepath.Join(root, ".cache/verify")
	for _, path := range []string{root, filepath.Join(root, ".cache"), dir} {
		if err := canonicalOptionalDirectory(path); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
	}
	fd, err := syscall.Open(filepath.Join(dir, "retired-cleaner.lock"),
		syscall.O_CREAT|syscall.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	lock := os.NewFile(uintptr(fd), "retired-cleaner-lock")
	defer lock.Close()
	info, err := lock.Stat()
	if err != nil || !info.Mode().IsRegular() {
		fmt.Fprintln(os.Stderr, "invalid cleaner lock:", err)
		return 2
	}
	if err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return 0
		}
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer syscall.Flock(fd, syscall.LOCK_UN)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	session, _, sessionErr := syscall.Syscall(syscall.SYS_GETSID, 0, 0, 0)
	if sessionErr != 0 || int(session) != os.Getpid() || syscall.Getpgrp() != os.Getpid() {
		fmt.Fprintln(os.Stderr, "cleaner is not in its own session")
		return 2
	}
	if err := syscall.Setpriority(syscall.PRIO_PGRP, 0, 19); err != nil {
		fmt.Fprintln(os.Stderr, "cleaner nice:", err)
		return 2
	}
	// Linux IOPRIO_WHO_PGRP=2, IOPRIO_CLASS_IDLE=3.
	_, _, errno := syscall.Syscall(syscall.SYS_IOPRIO_SET, 2, 0, 3<<13)
	if errno != 0 {
		fmt.Fprintln(os.Stderr, "cleaner I/O priority:", errno)
		return 2
	}
	_, firstErr := drainRetiredSlots(context.Background(), root)
	artifactErr := cleanDeferredArtifacts(root)
	_, lastErr := drainRetiredSlots(context.Background(), root)
	err = errors.Join(firstErr, artifactErr, lastErr)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	return 0
}

func cleanDeferredArtifacts(root string) error {
	path := imageInventory(root)
	fd, err := syscall.Open(path, syscall.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(fd), "retention-inventory")
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return errors.Join(errors.New("invalid retention inventory"), err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	ctx := context.WithValue(context.Background(), artifactCleanupKey{}, true)
	ctx = context.WithValue(ctx, detachedArtifactCleanupKey{}, true)
	for {
		err := pruneImageInventory(ctx, root, f, defaultImageLimits, imageRetentionColdLock)
		if !errors.Is(err, errArtifactCleaned) {
			return err
		}
	}
}

// drainRetiredSlots only takes abandoned per-tree locks. A later run retries failures.
func drainRetiredSlots(ctx context.Context, root string) (bool, error) {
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
	var result error
	processed := false
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return processed, errors.Join(result, err)
		}
		if !entry.IsDir() || !strings.Contains(entry.Name(), "-") {
			continue
		}
		dir := filepath.Join(base, entry.Name())
		lock, err := openRetiredLock(dir, syscall.O_RDWR)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			result = errors.Join(result, err)
			continue
		}
		if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			_ = lock.Close()
			if !errors.Is(err, syscall.EWOULDBLOCK) {
				result = errors.Join(result, err)
			}
			continue
		}
		processed = true
		record, err := readRetiredRecord(dir)
		if err == nil {
			err = cleanRetiredSlot(ctx, root, dir, record)
		}
		_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
		_ = lock.Close()
		if err != nil {
			result = errors.Join(result, fmt.Errorf("retired tree kept %s: %w", dir, err))
		}
	}
	return processed, result
}

func completeRetiredImage(root string, record retiredSlotRecord) error {
	if _, err := runDir(root, record.Run); err != nil {
		return err
	}
	path := filepath.Join(root, ".cache/verify/images", record.Run)
	if _, err := os.Lstat(path); err == nil {
		// The process died before moving this tree; the inventory retries it.
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	f, err := os.OpenFile(imageInventory(root), os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	states, _, err := readImageJournal(f)
	if err != nil {
		return err
	}
	for _, state := range states {
		if state.record.Run == record.Run && state.retired {
			if state.record.Path != path || state.record.Identity != record.Identity ||
				!slices.Equal(state.scratch, record.Scratch) {
				return errors.New("held image does not match its inventory retirement")
			}
			if state.removed {
				return nil
			}
			return appendImageEvent(f, map[string]string{"removed": record.Run})
		}
	}
	return errors.New("retired image has no matching inventory event")
}

func retiredImageHeld(root, run string) (bool, error) {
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
	for _, entry := range entries {
		if !entry.IsDir() || !strings.Contains(entry.Name(), "-") {
			continue
		}
		record, err := readRetiredRecord(filepath.Join(base, entry.Name()))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return false, err
		}
		if record.Run == run {
			return true, nil
		}
	}
	return false, nil
}
