//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/slot"
)

func writeLegacyFixtureJournal(t *testing.T, root string, states []imageState) {
	t.Helper()
	var data bytes.Buffer
	enc := json.NewEncoder(&data)
	if err := enc.Encode(map[string]string{"lease_protocol": imageLeaseProtocol}); err != nil {
		t.Fatal(err)
	}
	for _, state := range states {
		state.record.Identity = ""
		if err := enc.Encode(state.record); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(imageInventory(root), data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writePreLeaseFixtureJournal(t *testing.T, root string, states []imageState) {
	t.Helper()
	var data bytes.Buffer
	encoder := json.NewEncoder(&data)
	states[0].record.Identity = ""
	if err := encoder.Encode(states[0].record); err != nil {
		t.Fatal(err)
	}
	if err := encoder.Encode(map[string]string{"lease_protocol": imageLeaseProtocol}); err != nil {
		t.Fatal(err)
	}
	for _, state := range states[1:] {
		if err := encoder.Encode(state.record); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(imageInventory(root), data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestImageRetentionAdoptsLeasedLegacyRecords(t *testing.T) {
	fixture := newRetainedFixture(t)
	states, err := fixtureImageStates(fixture.root)
	if err != nil {
		t.Fatal(err)
	}
	writeLegacyFixtureJournal(t, fixture.root, states)
	if err := pruneFixture(t, fixture.root, slot.RetentionLimits{Count: 6, Bytes: 1 << 30},
		filepath.Join(fixture.root, ".cache/cold/.cold.lock")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(states[0].record.Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old eligible image was not retired: %v", err)
	}
	for _, index := range []int{2, 5, 6} {
		if _, err := os.Lstat(states[index].record.Path); err != nil {
			t.Fatalf("last green or failure was removed: %v", err)
		}
	}
	data, err := os.ReadFile(imageInventory(fixture.root))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"adopted":"`+states[0].record.Run+`"`) ||
		!strings.Contains(string(data), `"retired":"`+states[0].record.Run+`"`) ||
		strings.Contains(string(data), `"removed":"`+states[0].record.Run+`"`) {
		t.Fatalf("adoption or deferred retirement was not journaled: %s", data)
	}
	if _, err := drainRetiredSlots(context.Background(), fixture.root); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(imageInventory(fixture.root))
	if err != nil || !strings.Contains(string(data), `"removed":"`+states[0].record.Run+`"`) {
		t.Fatalf("removal was not journaled: %s: %v", data, err)
	}
}

func TestImageRetentionRefusesUnsafeLegacyAdoption(t *testing.T) {
	for _, kind := range []string{"image mismatch", "owner mismatch", "status mismatch",
		"start mismatch",
		"path mismatch", "non-subvolume", "symbolic path"} {
		t.Run(kind, func(t *testing.T) {
			fixture := newRetainedFixture(t)
			states, err := fixtureImageStates(fixture.root)
			if err != nil {
				t.Fatal(err)
			}
			originalPath := states[0].record.Path
			switch kind {
			case "image mismatch":
				states[0].record.Image = "different-image"
			case "owner mismatch":
				states[0].record.Owner = "different-owner"
			case "status mismatch":
				states[0].record.Status = "failed"
			case "start mismatch":
				states[0].record.Started = states[0].record.Started.Add(time.Second)
			case "path mismatch":
				states[0].record.Path = filepath.Join(fixture.root, "outside")
			case "non-subvolume", "symbolic path":
				path := states[0].record.Path
				if err := slot.Cleanup(context.Background(), path,
					[]string{".cache", ".tetra_cache"}); err != nil {
					t.Fatal(err)
				}
				if kind == "non-subvolume" {
					if err := os.Mkdir(path, 0o700); err != nil {
						t.Fatal(err)
					}
				} else if err := os.Symlink(states[1].record.Path, path); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := os.Remove(path); err != nil {
						t.Error(err)
					}
				})
			}
			writeLegacyFixtureJournal(t, fixture.root, states)
			err = pruneFixture(t, fixture.root, slot.RetentionLimits{Count: 20, Bytes: 1 << 30},
				filepath.Join(fixture.root, ".cache/cold/.cold.lock"))
			switch kind {
			case "non-subvolume", "symbolic path":
				if err == nil || !strings.Contains(err.Error(), "remain protected") {
					t.Fatalf("unsafe adoption error=%v", err)
				}
			case "path mismatch":
				if err == nil || !strings.Contains(err.Error(), "unsafe image inventory") {
					t.Fatalf("unsafe adoption error=%v", err)
				}
			default:
				if err == nil || !strings.Contains(err.Error(), "receipt") {
					t.Fatalf("unsafe adoption error=%v", err)
				}
			}
			if _, err := os.Lstat(originalPath); err != nil {
				t.Fatalf("unsafe image was removed: %v", err)
			}
			data, err := os.ReadFile(imageInventory(fixture.root))
			if err != nil || strings.Contains(string(data), `"adopted":"`+states[0].record.Run+`"`) {
				t.Fatalf("unsafe image was adopted: %v", err)
			}
		})
	}
}

func TestImageRetentionPreLeaseReaderGate(t *testing.T) {
	for _, tc := range []struct {
		kind    string
		blocked bool
	}{
		{"none", false}, {"old", true}, {"deleted", true}, {"unreadable", true},
		{"current", false},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			fixture := newRetainedFixture(t)
			useProcFixture(t, fixture.root, tc.kind)
			states, err := fixtureImageStates(fixture.root)
			if err != nil {
				t.Fatal(err)
			}
			writePreLeaseFixtureJournal(t, fixture.root, states)
			err = pruneFixture(t, fixture.root, slot.RetentionLimits{Count: 20, Bytes: 1 << 30},
				filepath.Join(fixture.root, ".cache/cold/.cold.lock"))
			if tc.blocked && (err == nil ||
				strings.Count(err.Error(), "pre-lease images remain protected") != 1) ||
				!tc.blocked && err != nil {
				t.Fatalf("blocked=%t error=%v", tc.blocked, err)
			}
			if _, err := os.Lstat(states[0].record.Path); err != nil {
				t.Fatalf("protected image was removed: %v", err)
			}
			current, err := fixtureImageStates(fixture.root)
			if err != nil || current[0].leased == tc.blocked ||
				(current[0].record.Identity == "") != tc.blocked {
				t.Fatalf("blocked=%t state=%+v error=%v", tc.blocked, current, err)
			}
		})
	}
}

func TestImageRetentionReaderWarningWhenColdLockBusy(t *testing.T) {
	fixture := newRetainedFixture(t)
	useProcFixture(t, fixture.root, "old")
	states, err := fixtureImageStates(fixture.root)
	if err != nil {
		t.Fatal(err)
	}
	writePreLeaseFixtureJournal(t, fixture.root, states)
	cold := filepath.Join(fixture.root, ".cache/cold/.cold.lock")
	if err := os.MkdirAll(filepath.Dir(cold), 0o700); err != nil {
		t.Fatal(err)
	}
	lock, err := os.OpenFile(cold, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	err = pruneFixture(t, fixture.root, slot.RetentionLimits{Count: 1, Bytes: 1}, cold)
	if err == nil || !strings.Contains(err.Error(), "cold run") ||
		strings.Count(err.Error(), "pre-lease images remain protected") != 1 {
		t.Fatalf("missing deferred reader warning: %v", err)
	}
}

func TestImageRetentionRetiresOnlyOlderOwnerFailure(t *testing.T) {
	fixture := newRetainedFixture(t)
	states, err := fixtureImageStates(fixture.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, index := range []int{0, 1} {
		record := &states[index].record
		dir, err := runDir(fixture.root, record.Run)
		if err != nil {
			t.Fatal(err)
		}
		r, err := ledger.ReadReceipt(dir)
		if err != nil {
			t.Fatal(err)
		}
		r.Status, r.Results[0].Status, record.Status = "failed", "failed", "failed"
		end, err := json.Marshal(ledger.Event{Kind: "end", Status: "failed", Time: time.Now()})
		if err != nil || os.WriteFile(filepath.Join(dir, "ledger.jsonl"),
			append(end, '\n'), 0o600) != nil {
			t.Fatal("write failed fixture ledger")
		}
		result := `{"Action":"fail","Package":"tetra_language/p",` +
			`"Test":"TestOne"}` + "\n"
		if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), []byte(result), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := ledger.WriteReceipt(dir, r); err != nil {
			t.Fatal(err)
		}
	}
	writeLegacyFixtureJournal(t, fixture.root, states)
	if err := pruneFixture(t, fixture.root, slot.RetentionLimits{Count: 6, Bytes: 1 << 30},
		filepath.Join(fixture.root, ".cache/cold/.cold.lock")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(states[0].record.Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("older failure was not retired: %v", err)
	}
	if _, err := os.Lstat(states[1].record.Path); err != nil {
		t.Fatalf("newest failure was not protected: %v", err)
	}
	for _, index := range []int{0, 1} {
		dir, _ := runDir(fixture.root, states[index].record.Run)
		if _, err := ledger.ReadReceipt(dir); err != nil {
			t.Fatalf("failure receipt did not survive: %v", err)
		}
		if _, err := os.Stat(filepath.Join(dir, "results.jsonl")); err != nil {
			t.Fatalf("failure log did not survive: %v", err)
		}
	}
}
