//go:build linux

package trust

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestRequireLiveStampsRejectsMismatchAndActiveRestamp(t *testing.T) {
	root, slot := fakeSlot(t)
	for _, name := range outputs {
		live := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(live), 0o700); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(filepath.Join(slot, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(live, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	lockPath := filepath.Join(root, ".cache", "trust.lock")
	lock, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := RequireLiveStamps(root, slot, lockPath); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	if err := RequireLiveStamps(root, slot, lockPath); err == nil ||
		!strings.Contains(err.Error(), "in progress") {
		t.Fatalf("active restamp = %v", err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, outputs[0]), []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := RequireLiveStamps(root, slot, lockPath); err == nil ||
		!strings.Contains(err.Error(), outputs[0]) {
		t.Fatalf("stale stamps = %v", err)
	}
}
