//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"tetra_language/tools/internal/verify/slot"
)

const busySlotMarker = "tetra.verify.slot.v1 busy\n"

// recoverSlot returns a slot whose run ended without releasing it. The slot
// lock shows that no verify process owns the slot, and the process scan shows
// that no job still uses its tree. The next request retires the tree.
func recoverSlot(root string, args []string, stdout, stderr io.Writer) int {
	number, err := strconv.Atoi(strings.Join(args, " "))
	if err != nil || number < 1 || number > 4 {
		fmt.Fprintln(stderr, "usage: verify recover-slot <1-4>")
		return 4
	}
	message, err := recoverSlotMarker(context.Background(), root, number, slot.Identity)
	if err != nil {
		fmt.Fprintf(stderr, "verify recover-slot: slot %d: %v\n", number, err)
		return 2
	}
	fmt.Fprintf(stdout, "slot %d: %s\n", number, message)
	return 0
}

func recoverSlotMarker(ctx context.Context, root string, number int,
	identify func(context.Context, string) (string, error),
) (string, error) {
	base := filepath.Join(root, ".cache/verify/slots")
	for _, dir := range []string{root, filepath.Join(root, ".cache"),
		filepath.Join(root, ".cache/verify"), base, filepath.Join(root, ".cache/v")} {
		if err := canonicalOptionalDirectory(dir); err != nil {
			return "", err
		}
	}
	name := strconv.Itoa(number)
	lock, err := os.OpenFile(filepath.Join(base, name+".lock"), os.O_RDONLY, 0)
	if errors.Is(err, os.ErrNotExist) {
		return "was never used; nothing to recover", nil
	}
	if err != nil {
		return "", err
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = lock.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return "", errors.New("a verify run holds it")
		}
		return "", err
	}
	s := &reservedSlot{path: filepath.Join(root, ".cache/v", name),
		marker: filepath.Join(base, name+".marker"), lock: lock, number: number}
	if _, err := os.Lstat(s.path); errors.Is(err, os.ErrNotExist) {
		return "has no tree; nothing to recover", s.release(false)
	} else if err != nil {
		return "", errors.Join(err, s.release(false))
	}
	identity, err := identify(ctx, s.path)
	if err != nil || identity == "" {
		return "", errors.Join(errors.New("cannot identify its tree"), err, s.release(false))
	}
	marker, err := os.ReadFile(s.marker)
	if err != nil {
		return "", errors.Join(err, s.release(false))
	}
	if string(marker) == "tetra.verify.slot.v1 idle "+identity+"\n" {
		return "is already idle", s.release(false)
	}
	if string(marker) != busySlotMarker {
		return "", errors.Join(fmt.Errorf("unexpected marker %q", strings.TrimSpace(string(marker))),
			s.release(false))
	}
	users, err := slotUsers(procRoot, s.path)
	if err != nil {
		return "", errors.Join(err, s.release(false))
	}
	if len(users) != 0 {
		return "", errors.Join(fmt.Errorf("processes still use its tree: %s",
			strings.Join(users, ", ")), s.release(false))
	}
	s.identity = identity
	if err := s.release(true); err != nil {
		return "", err
	}
	return "recovered; the next request retires its tree", nil
}

// slotUsers lists the processes of this user whose working directory, root,
// executable, open files, arguments or environment name the slot tree. Every
// job receives the slot path in its environment, so a surviving job is listed.
func slotUsers(proc, path string) ([]string, error) {
	entries, err := os.ReadDir(proc)
	if err != nil {
		return nil, fmt.Errorf("cannot inspect running processes: %w", err)
	}
	self, user := strconv.Itoa(os.Getpid()), uint32(os.Getuid())
	var users []string
	for _, entry := range entries {
		pid := entry.Name()
		if _, err := strconv.ParseUint(pid, 10, 31); err != nil || pid == self {
			continue
		}
		dir := filepath.Join(proc, pid)
		info, err := os.Stat(dir)
		if err != nil {
			continue // The process ended during the scan.
		}
		// Another user's process cannot enter the private slot directory.
		if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Uid != user {
			continue
		}
		uses, err := processUsesPath(dir, path)
		if err != nil {
			if processCannotBeReader(dir) {
				continue
			}
			return nil, fmt.Errorf("cannot inspect process %s: %w", pid, err)
		}
		if uses {
			users = append(users, pid)
		}
	}
	return users, nil
}

func processUsesPath(dir, path string) (bool, error) {
	// The kernel hides a process that changed its credentials or is not dumpable,
	// such as the user's service manager. A job is started by verify as an
	// ordinary process, so only the readable entries of a hidden one are checked.
	gone := func(err error) bool {
		return errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ESRCH) ||
			errors.Is(err, os.ErrPermission)
	}
	for _, name := range []string{"cwd", "root", "exe"} {
		link, err := os.Readlink(filepath.Join(dir, name))
		if err != nil {
			if gone(err) {
				continue
			}
			return false, err
		}
		if namesPath(link, path) {
			return true, nil
		}
	}
	for _, name := range []string{"cmdline", "environ"} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			if gone(err) {
				continue
			}
			return false, err
		}
		if namesPath(string(raw), path) {
			return true, nil
		}
	}
	files, err := os.ReadDir(filepath.Join(dir, "fd"))
	if err != nil {
		if gone(err) {
			return false, nil
		}
		return false, err
	}
	for _, file := range files {
		link, err := os.Readlink(filepath.Join(dir, "fd", file.Name()))
		if err == nil && namesPath(link, path) {
			return true, nil
		}
	}
	return false, nil
}

// namesPath reports whether text names path or something below it; a longer
// sibling name such as "<path>0" does not count.
func namesPath(text, path string) bool {
	for rest := text; ; {
		at := strings.Index(rest, path)
		if at < 0 {
			return false
		}
		rest = rest[at+len(path):]
		if rest == "" {
			return true
		}
		next := rest[0]
		if !(next == '.' || next == '-' || next == '_' || next >= '0' && next <= '9' ||
			next >= 'a' && next <= 'z' || next >= 'A' && next <= 'Z') {
			return true
		}
	}
}
