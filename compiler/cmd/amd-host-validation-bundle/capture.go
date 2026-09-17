package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func readSnapshotFile(path string) (AMDSnapshot, error) {
	if path == "" {
		return AMDSnapshot{}, fmt.Errorf("snapshot path is empty")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return AMDSnapshot{}, fmt.Errorf("inspect snapshot file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return AMDSnapshot{}, fmt.Errorf("snapshot path is not a regular file")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return AMDSnapshot{}, fmt.Errorf("read snapshot file: %w", err)
	}
	return parseSnapshot(raw)
}

func writePrivateAtomic(path string, raw []byte) error {
	if path == "" {
		return fmt.Errorf("report path is empty")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve report path: %w", err)
	}
	parent := filepath.Dir(absolute)
	parentInfo, err := os.Lstat(parent)
	if err != nil {
		return fmt.Errorf("inspect report parent: %w", err)
	}
	if !parentInfo.IsDir() || parentInfo.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("report parent must be a real directory")
	}
	if info, err := os.Lstat(absolute); err == nil {
		if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("report output must be a regular non-symlink file")
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("inspect report output: %w", err)
	}
	temporary, err := os.CreateTemp(parent, ".amd-host-report-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary report: %w", err)
	}
	temporaryPath := temporary.Name()
	removeTemporary := true
	defer func() {
		if removeTemporary {
			_ = os.Remove(temporaryPath)
		}
	}()
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("set report permissions: %w", err)
	}
	if _, err := temporary.Write(raw); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("write report: %w", err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("sync report: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close report: %w", err)
	}
	if err := os.Rename(temporaryPath, absolute); err != nil {
		return fmt.Errorf("replace report: %w", err)
	}
	removeTemporary = false
	return nil
}
