//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/slot"
)

func useProcFixture(t *testing.T, root, kind string) {
	t.Helper()
	proc := t.TempDir()
	current := filepath.Join(t.TempDir(), "verify")
	if err := os.WriteFile(current, []byte("current"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(proc, "self"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(current, filepath.Join(proc, "self/exe")); err != nil {
		t.Fatal(err)
	}
	if kind != "none" {
		pid := filepath.Join(proc, "123")
		if err := os.Mkdir(pid, 0o700); err != nil {
			t.Fatal(err)
		}
		if kind == "kernel" || kind == "metadata" || kind == "zombie" {
			if err := os.WriteFile(filepath.Join(pid, "exe"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			status := "State:\tS (sleeping)\nKthread:\t0\n"
			if kind == "kernel" {
				status = "State:\tI (idle)\nKthread:\t1\n"
			} else if kind == "zombie" {
				status = "State:\tZ (zombie)\nKthread:\t0\n"
			}
			if err := os.WriteFile(filepath.Join(pid, "status"), []byte(status), 0o600); err != nil {
				t.Fatal(err)
			}
		} else if kind == "unreadable" {
			if err := os.Symlink(current, filepath.Join(pid, "exe")); err != nil {
				t.Fatal(err)
			}
			if os.Geteuid() == 0 {
				if err := os.Remove(filepath.Join(pid, "exe")); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(pid, "exe"), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.Chmod(pid, 0); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(pid, 0o700) })
			}
		} else {
			target := current
			if kind != "current" {
				name := "verify"
				if kind == "deleted" {
					name += " (deleted)"
				}
				if kind == "candidate" {
					name = "verify-build-123"
				}
				target = filepath.Join(root, ".cache/verify/bin", name)
				if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(target, []byte("old"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink(target, filepath.Join(pid, "exe")); err != nil {
				t.Fatal(err)
			}
		}
	}
	previous := procRoot
	procRoot = proc
	t.Cleanup(func() { procRoot = previous })
}

func TestLegacyReaderUnreadableExecutableMetadata(t *testing.T) {
	for _, tc := range []struct {
		name, comm, argv string
		omitComm         bool
		omitArgs         bool
		blocked          bool
	}{
		{"harmless", "dbus-daemon\n", "/usr/bin/dbus-daemon\x00--system\x00", false, false, false},
		{"verify comm", "verify-old\n", "/usr/bin/other\x00", false, false, true},
		{"candidate comm", ".verify-build.12\n", "/usr/bin/other\x00", false, false, true},
		{"verify argv", "other\n", "/opt/verify-old\x00", false, false, true},
		{"candidate argv", "other\n", "BIN/.verify-build.123\x00", false, false, true},
		{"candidate basename", "other\n", ".verify-build.123\x00", false, false, true},
		{"relative unknown", "other\n", "./other\x00", false, false, true},
		{"missing comm", "", "/usr/bin/other\x00", true, false, true},
		{"missing argv", "other\n", "", false, true, true},
		{"empty comm", "", "/usr/bin/other\x00", false, false, true},
		{"empty cmdline", "other\n", "", false, false, true},
		{"empty first argument", "other\n", "\x00extra\x00", false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			useProcFixture(t, root, "metadata")
			dir := filepath.Join(procRoot, "123")
			if !tc.omitComm {
				if err := os.WriteFile(filepath.Join(dir, "comm"), []byte(tc.comm), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if !tc.omitArgs {
				argv := strings.ReplaceAll(tc.argv, "BIN", filepath.Join(root, ".cache/verify/bin"))
				if err := os.WriteFile(filepath.Join(dir, "cmdline"), []byte(argv), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := legacyReadersStopped(root); (err != nil) != tc.blocked {
				t.Fatalf("scan error=%v, blocked=%t", err, tc.blocked)
			}
		})
	}
}

func TestLegacyReaderActualUnreadableExecutable(t *testing.T) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		dir := filepath.Join("/proc", entry.Name())
		if _, err := os.Readlink(filepath.Join(dir, "exe")); err == nil || processCannotBeReader(dir) {
			continue
		}
		comm, commErr := os.ReadFile(filepath.Join(dir, "comm"))
		args, argsErr := os.ReadFile(filepath.Join(dir, "cmdline"))
		if commErr != nil || argsErr != nil || !harmlessProcessName(dir, "/unused/verify/bin") {
			continue
		}
		root := t.TempDir()
		useProcFixture(t, root, "metadata")
		pid := filepath.Join(procRoot, "123")
		for name, data := range map[string][]byte{"comm": comm, "cmdline": args} {
			if err := os.WriteFile(filepath.Join(pid, name), data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := legacyReadersStopped(root); err != nil {
			t.Fatalf("harmless live process %s was blocked: %v", entry.Name(), err)
		}
		t.Logf("checked live process %s (%s)", entry.Name(), strings.TrimSpace(string(comm)))
		return
	}
	t.Log("no readable harmless process with an inaccessible executable on this host")
}

func TestLegacyReaderProcessScan(t *testing.T) {
	for _, tc := range []struct {
		kind    string
		blocked bool
	}{
		{"none", false}, {"old", true}, {"deleted", true}, {"unreadable", true},
		{"current", false}, {"candidate", true}, {"kernel", false}, {"zombie", false},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			root := t.TempDir()
			useProcFixture(t, root, tc.kind)
			if err := legacyReadersStopped(root); (err != nil) != tc.blocked {
				t.Fatalf("scan error=%v, blocked=%t", err, tc.blocked)
			}
		})
	}
}

func TestLegacyReaderRelativeArgument(t *testing.T) {
	for _, tc := range []struct {
		name, cwd, arg string
		blocked        bool
	}{
		{"outside bin", "OUT", "./other", false},
		{"inside bin", "BIN", "./other", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			useProcFixture(t, root, "metadata")
			dir := filepath.Join(procRoot, "123")
			if err := os.WriteFile(filepath.Join(dir, "comm"), []byte("other\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "cmdline"), []byte(tc.arg+"\x00"),
				0o600); err != nil {
				t.Fatal(err)
			}
			cwd := root
			if tc.cwd == "BIN" {
				cwd = filepath.Join(root, ".cache/verify/bin")
			}
			if err := os.Symlink(cwd, filepath.Join(dir, "cwd")); err != nil {
				t.Fatal(err)
			}
			if err := legacyReadersStopped(root); (err != nil) != tc.blocked {
				t.Fatalf("scan error=%v, blocked=%t", err, tc.blocked)
			}
		})
	}
	if !processCannotBeReader(filepath.Join(t.TempDir(), "gone")) {
		t.Fatal("a gone process must not block adoption")
	}
}

func TestImageRetentionAdoptsPreLeaseAndPublicationUsesCache(t *testing.T) {
	fixture := newRetainedFixture(t)
	useProcFixture(t, fixture.root, "none")
	states, err := fixtureImageStates(fixture.root)
	if err != nil {
		t.Fatal(err)
	}
	var journal bytes.Buffer
	for _, state := range states {
		state.record.Identity = ""
		if err := json.NewEncoder(&journal).Encode(state.record); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(imageInventory(fixture.root), journal.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	cold := filepath.Join(fixture.root, ".cache/cold/.cold.lock")
	if err := pruneFixture(t, fixture.root, slot.RetentionLimits{Count: 6, Bytes: 1 << 30},
		cold); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(states[0].record.Path); !os.IsNotExist(err) {
		t.Fatalf("old image not retired: %v", err)
	}
	remaining, err := fixtureImageStates(fixture.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, state := range remaining {
		if !state.removed && (!state.leased || state.record.Identity == "") {
			t.Fatalf("remaining record not adopted: %+v", state)
		}
	}
	oldTree, oldRoot, oldCold := measureImageTree, measureImageRoot, imageRetentionColdLock
	t.Cleanup(func() {
		measureImageTree, measureImageRoot, imageRetentionColdLock = oldTree, oldRoot, oldCold
	})
	walks := 0
	measureImageTree = func(ctx context.Context, path string) (uint64, error) {
		walks++
		return oldTree(ctx, path)
	}
	measureImageRoot = func(ctx context.Context, path string, scratch []string) (uint64, error) {
		walks++
		return oldRoot(ctx, path, scratch)
	}
	imageRetentionColdLock = cold
	last := remaining[len(remaining)-1].record
	dir, err := runDir(fixture.root, last.Run)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := ledger.ReadReceipt(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := addImageToInventory(fixture.root, receipt); err != nil {
		t.Fatal(err)
	}
	if walks != 0 {
		t.Fatalf("publication walked %d retained roots", walks)
	}
	data, err := os.ReadFile(imageInventory(fixture.root))
	if err != nil || !strings.Contains(string(data), `"lease_protocol"`) {
		t.Fatalf("missing durable lease marker: %v", err)
	}
}
