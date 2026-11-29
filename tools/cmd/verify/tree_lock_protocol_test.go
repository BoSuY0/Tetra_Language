package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTreeLockProtocolV2Helper(t *testing.T) {
	helper := os.Getenv("TETRA_VERIFY_LOCK_TEST_HELPER")
	if helper == "" {
		t.Skip("set TETRA_VERIFY_LOCK_TEST_HELPER to test the installed protocol helper")
	}
	data, err := os.ReadFile(helper)
	if err != nil {
		t.Fatal(err)
	}
	root, id := liveFixture(t)
	fixture := filepath.Join(root, ".cache/memory-w3-20261011/bin/lock-try")
	if err := os.WriteFile(fixture, data, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	lock, err := acquireTreeLock(ctx, root, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := lock.checkOwner(); err != nil {
		t.Fatal(err)
	}
	if err := lock.release(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"tree", "queue-verify-" + id, "want-verify-" + id} {
		if _, err := os.Lstat(filepath.Join(lock.dir, name)); !os.IsNotExist(err) {
			t.Fatalf("protocol file %s remains: %v", name, err)
		}
	}
	foreign := filepath.Join(lock.dir, "tree")
	if err := os.Mkdir(foreign, 0o700); err != nil {
		t.Fatal(err)
	}
	owner := []byte("run=another\nprotocol=v2\n")
	if err := os.WriteFile(filepath.Join(foreign, "owner"), owner, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel = context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	if _, err := acquireTreeLock(ctx, root, id); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected lock deadline, got %v", err)
	}
	actual, err := os.ReadFile(filepath.Join(foreign, "owner"))
	if err != nil || string(actual) != string(owner) {
		t.Fatalf("foreign lock changed: %q, %v", actual, err)
	}
	for _, name := range []string{"queue-verify-" + id, "want-verify-" + id} {
		if _, err := os.Lstat(filepath.Join(lock.dir, name)); !os.IsNotExist(err) {
			t.Fatalf("abandoned queue file %s: %v", name, err)
		}
	}
}
