package compose

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestPinExcludesSlotReuse(t *testing.T) {
	root := t.TempDir()
	locks := filepath.Join(root, ".cache/verify/slots")
	if err := os.MkdirAll(locks, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".cache/v/1"), 0o700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "slot-alias")
	if err := os.Symlink(filepath.Join(root, ".cache/v"), alias); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(locks, "1.lock")
	f, err := os.OpenFile(lock, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	release, err := Pin(filepath.Join(root, "slot-alias/1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err == nil {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		release()
		t.Fatal("recycled a pinned slot")
	}
	release()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatalf("slot stayed locked after release: %v", err)
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	if _, err := Pin(filepath.Join(root, ".cache/v/1")); err == nil {
		t.Fatal("pinned a slot already held exclusively")
	}
}
