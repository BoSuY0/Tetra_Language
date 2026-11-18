//go:build linux

package trust

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// RequireLiveStamps refuses if live stamps differ from the derived slot. The
// caller must also prove that the slot's bound inputs match the live image.
// It does not write stamps or wait for an active restamp.
func RequireLiveStamps(liveRoot, slot, lockPath string) error {
	if !filepath.IsAbs(liveRoot) || !filepath.IsAbs(slot) || !filepath.IsAbs(lockPath) {
		return errors.New("trust stamp paths must be absolute")
	}
	lockInfo, err := os.Lstat(lockPath)
	if err != nil || !lockInfo.Mode().IsRegular() {
		return errors.New("trust lock is not a regular file")
	}
	lock, err := os.Open(lockPath)
	if err != nil {
		return fmt.Errorf("open trust lock: %w", err)
	}
	defer lock.Close()
	opened, err := lock.Stat()
	if err != nil || !os.SameFile(lockInfo, opened) {
		return errors.New("trust lock changed while opening")
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
		if err == syscall.EWOULDBLOCK || err == syscall.EAGAIN {
			return errors.New("runtime trust restamp is in progress")
		}
		return err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	liveRoot, err = filepath.EvalSymlinks(liveRoot)
	if err != nil {
		return err
	}
	slot, err = filepath.EvalSymlinks(slot)
	if err != nil {
		return err
	}
	var changed []string
	for _, name := range outputs {
		live, err := readStableStamp(liveRoot, name)
		if err != nil {
			return err
		}
		derived, err := readStableStamp(slot, name)
		if err != nil {
			return err
		}
		if !bytes.Equal(live, derived) {
			changed = append(changed, name)
		}
	}
	if len(changed) != 0 {
		return fmt.Errorf("live runtime trust stamps differ: %s", strings.Join(changed, ", "))
	}
	return nil
}

func readStableStamp(root, name string) ([]byte, error) {
	path := filepath.Join(root, name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("trust stamp is not a regular file: %s", path)
	}
	if info.Size() <= 0 || info.Size() > 32<<20 {
		return nil, fmt.Errorf("trust stamp has invalid size: %s", path)
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return nil, fmt.Errorf("trust stamp has a symlinked parent: %s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 32<<20+1))
	if err != nil {
		return nil, err
	}
	after, err := f.Stat()
	if err != nil || !os.SameFile(info, after) || info.Size() != after.Size() ||
		info.Mode() != after.Mode() || !info.ModTime().Equal(after.ModTime()) {
		return nil, fmt.Errorf("trust stamp changed while read: %s", path)
	}
	current, err := os.Lstat(path)
	if err != nil || !os.SameFile(info, current) || !info.ModTime().Equal(current.ModTime()) {
		return nil, fmt.Errorf("trust stamp changed while read: %s", path)
	}
	return raw, nil
}
