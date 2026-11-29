//go:build linux

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// procRoot is replaceable by a fixture; production always scans the local /proc.
var procRoot = "/proc"

// legacyReadersStopped must run under the inventory lock. An uninspectable
// process is unsafe unless other process metadata rules it out as a reader.
func legacyReadersStopped(root string) error {
	self, err := os.Stat(filepath.Join(procRoot, "self/exe"))
	if err != nil {
		return fmt.Errorf("cannot inspect the running verify executable: %w", err)
	}
	entries, err := os.ReadDir(procRoot)
	if err != nil {
		return fmt.Errorf("cannot inspect running processes: %w", err)
	}
	bin := filepath.Join(root, ".cache/verify/bin")
	for _, entry := range entries {
		if _, err := strconv.ParseUint(entry.Name(), 10, 31); err != nil {
			continue
		}
		dir := filepath.Join(procRoot, entry.Name())
		exe := filepath.Join(dir, "exe")
		link, err := os.Readlink(exe)
		if err != nil {
			if processCannotBeReader(dir) {
				continue
			}
			if harmlessProcessName(dir, bin) {
				continue
			}
			return fmt.Errorf("cannot inspect process %s executable: %w", entry.Name(), err)
		}
		name := strings.TrimSuffix(link, " (deleted)")
		rel, relErr := filepath.Rel(bin, name)
		inBin := relErr == nil && rel != "." && rel != ".." &&
			!strings.HasPrefix(rel, ".."+string(filepath.Separator))
		if filepath.Base(name) != "verify" && !inBin {
			continue
		}
		info, err := os.Stat(exe)
		if err != nil {
			if processCannotBeReader(dir) {
				continue
			}
			return fmt.Errorf("cannot identify process %s executable: %w", entry.Name(), err)
		}
		if !os.SameFile(self, info) {
			return fmt.Errorf("another verify executable is running (process %s)", entry.Name())
		}
	}
	return nil
}

func harmlessProcessName(dir, bin string) bool {
	comm, commErr := os.ReadFile(filepath.Join(dir, "comm"))
	args, argsErr := os.ReadFile(filepath.Join(dir, "cmdline"))
	if commErr != nil || argsErr != nil || len(comm) == 0 || len(args) == 0 {
		return false
	}
	name := strings.TrimSuffix(string(comm), "\n")
	first, _, _ := strings.Cut(string(args), "\x00")
	argumentName := filepath.Base(first)
	if name == "" || first == "" || strings.HasPrefix(name, "verify") ||
		strings.HasPrefix(name, ".verify-build.") || strings.HasPrefix(argumentName, "verify") ||
		strings.HasPrefix(argumentName, ".verify-build.") {
		return false
	}
	if !filepath.IsAbs(first) && strings.ContainsRune(first, filepath.Separator) {
		cwd, err := os.Readlink(filepath.Join(dir, "cwd"))
		if err != nil || !filepath.IsAbs(cwd) {
			return false
		}
		first = filepath.Join(cwd, first)
	}
	rel, err := filepath.Rel(bin, first)
	return err != nil || rel == "." || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func processCannotBeReader(dir string) bool {
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return true
	}
	status, err := os.ReadFile(filepath.Join(dir, "status"))
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(status), "\n") {
		if strings.HasPrefix(line, "State:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 && (fields[1] == "Z" || fields[1] == "X") {
				return true
			}
		}
		if strings.HasPrefix(line, "Kthread:") {
			fields := strings.Fields(line)
			if len(fields) == 2 && fields[1] == "1" {
				return true
			}
		}
	}
	return false
}
