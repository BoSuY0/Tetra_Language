//go:build linux

package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
)

func TestNamesPathMatchesTheTreeAndNotASibling(t *testing.T) {
	const path = "/r/.cache/v/1"
	for text, want := range map[string]bool{
		path: true, path + "/compiler": true, "PWD=" + path + "\x00A=b": true,
		path + " (deleted)": true, "A=" + path + "0\x00B=" + path + ":/bin": true,
		path + "0": false, path + "-old/x": false, "/r/.cache/v/2": false, "": false,
	} {
		if got := namesPath(text, path); got != want {
			t.Errorf("namesPath(%q) = %t", text, got)
		}
	}
}

func fakeProcess(t *testing.T, proc, pid, cwd, environ, open string) {
	t.Helper()
	dir := filepath.Join(proc, pid)
	if err := os.MkdirAll(filepath.Join(dir, "fd"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"cwd": cwd, "root": "/", "exe": "/usr/bin/tool"} {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{"cmdline": "tool\x00run\x00", "environ": environ} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if open != "" {
		if err := os.Symlink(open, filepath.Join(dir, "fd", "3")); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSlotUsersListsProcessesThatNameTheTree(t *testing.T) {
	proc, path := t.TempDir(), "/r/.cache/v/1"
	fakeProcess(t, proc, "2000000001", path+"/compiler", "A=b\x00", "")
	fakeProcess(t, proc, "2000000002", "/home", "A=b\x00GOTMPDIR="+path+"/.cache/tmp\x00", "")
	fakeProcess(t, proc, "2000000003", "/home", "A=b\x00", path+"/out.log")
	fakeProcess(t, proc, "2000000004", path+"0", "PWD=/r/.cache/v/2\x00", "/r/.cache/v/10/x")
	fakeProcess(t, proc, "self", path, "", "")
	if err := os.WriteFile(filepath.Join(proc, "uptime"), []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A process the kernel hides from this user is judged by what stays readable.
	fakeProcess(t, proc, "2000000005", "/home", "GOTMPDIR="+path+"\x00", "")
	fakeProcess(t, proc, "2000000006", "/home", "", "")
	hidden := filepath.Join(proc, "2000000006", "cmdline")
	if err := os.WriteFile(hidden, []byte("tool\x00"+path+"/x\x00"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, pid := range []string{"2000000005", "2000000006"} {
		if err := os.Chmod(filepath.Join(proc, pid, "environ"), 0); err != nil {
			t.Fatal(err)
		}
	}
	users, err := slotUsers(proc, path)
	if err != nil || !reflect.DeepEqual(users, []string{"2000000001", "2000000002",
		"2000000003", "2000000006"}) {
		t.Fatalf("users %v, %v", users, err)
	}
	// A process of this user that cannot be inspected refuses the recovery.
	if err := os.Remove(filepath.Join(proc, "2000000004", "environ")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(proc, "2000000004", "environ"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := slotUsers(proc, path); err == nil ||
		!strings.Contains(err.Error(), "cannot inspect process 2000000004") {
		t.Fatalf("uninspectable process: %v", err)
	}
}

func TestRecoverSlotReturnsOnlyAnAbandonedSlot(t *testing.T) {
	root := t.TempDir()
	original := procRoot
	procRoot = filepath.Join(root, "proc")
	defer func() { procRoot = original }()
	if err := os.Mkdir(procRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	identity := "7:42"
	identify := func(context.Context, string) (string, error) { return identity, nil }
	recover := func() (string, error) {
		return recoverSlotMarker(context.Background(), root, 1, identify)
	}
	base, tree := filepath.Join(root, ".cache/verify/slots"), filepath.Join(root, ".cache/v/1")
	marker := filepath.Join(base, "1.marker")
	read := func() string {
		raw, err := os.ReadFile(marker)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	if message, err := recover(); err != nil || !strings.Contains(message, "never used") {
		t.Fatalf("unused slot: %q, %v", message, err)
	}
	for _, dir := range []string{base, tree} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	lock, err := os.Create(filepath.Join(base, "1.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := os.WriteFile(marker, []byte(busySlotMarker), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	if _, err := recover(); err == nil || !strings.Contains(err.Error(), "holds it") {
		t.Fatalf("held slot: %v", err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	fakeProcess(t, procRoot, "2000000001", tree+"/compiler", "", "")
	if _, err := recover(); err == nil || !strings.Contains(err.Error(), "2000000001") ||
		read() != busySlotMarker {
		t.Fatalf("slot in use: %v, marker %q", err, read())
	}
	if err := os.RemoveAll(filepath.Join(procRoot, "2000000001")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("tetra.verify.slot.v1 idle 7:41\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := recover(); err == nil || !strings.Contains(err.Error(), "unexpected marker") {
		t.Fatalf("foreign marker: %v", err)
	}
	if err := os.WriteFile(marker, []byte(busySlotMarker), 0o600); err != nil {
		t.Fatal(err)
	}
	want := "tetra.verify.slot.v1 idle " + identity + "\n"
	if message, err := recover(); err != nil || !strings.Contains(message, "recovered") ||
		read() != want {
		t.Fatalf("abandoned slot: %q, %v, marker %q", message, err, read())
	}
	if message, err := recover(); err != nil || !strings.Contains(message, "already idle") ||
		read() != want {
		t.Fatalf("idle slot: %q, %v", message, err)
	}
	// The lock is free again, so a reservation can take the slot.
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatalf("recovery kept the slot lock: %v", err)
	}
}
