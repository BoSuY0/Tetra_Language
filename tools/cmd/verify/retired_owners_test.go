//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/slot"
)

func TestImageRetentionRecentOwners(t *testing.T) {
	for _, protection := range []string{"none", "lease", "anchor"} {
		t.Run(protection, func(t *testing.T) {
			fixture := newRetainedFixture(t)
			states, err := fixtureImageStates(fixture.root)
			if err != nil {
				t.Fatal(err)
			}
			owners := []string{"old", "old", "old", "one", "two", "three", "four"}
			var journal bytes.Buffer
			encoder := json.NewEncoder(&journal)
			if err := encoder.Encode(map[string]string{"lease_protocol": imageLeaseProtocol}); err != nil {
				t.Fatal(err)
			}
			for i := range states {
				states[i].record.Owner = owners[i]
				dir, err := runDir(fixture.root, states[i].record.Run)
				if err != nil {
					t.Fatal(err)
				}
				receipt, err := ledger.ReadReceipt(dir)
				if err != nil {
					t.Fatal(err)
				}
				receipt.Owner = owners[i]
				if err := ledger.WriteReceipt(dir, receipt); err != nil {
					t.Fatal(err)
				}
				if err := encoder.Encode(states[i].record); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(imageInventory(fixture.root), journal.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
			if protection == "lease" {
				lease, err := openImageLease(fixture.root, states[2].record.Run)
				if err != nil {
					t.Fatal(err)
				}
				defer lease.Close()
				if err := syscall.Flock(int(lease.Fd()), syscall.LOCK_SH); err != nil {
					t.Fatal(err)
				}
			}
			if protection == "anchor" {
				dir := filepath.Join(fixture.root, ".cache/verify/anchors")
				if err := os.MkdirAll(dir, 0o700); err != nil {
					t.Fatal(err)
				}
				body := fmt.Sprintf(`{"body":{"schema":"tetra.verify.full-anchor.v1",`+
					`"receipt":{"image":%q}}}`, states[2].record.Image)
				if err := os.WriteFile(filepath.Join(dir, "1.json"), []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			count := 4
			if protection != "none" {
				count = 5
			}
			if err := pruneFixture(t, fixture.root, slot.RetentionLimits{Count: count, Bytes: 1 << 30},
				filepath.Join(fixture.root, ".cache/cold/.cold.lock")); err != nil {
				t.Fatalf("bounds should be satisfied: %v", err)
			}
			_, err = os.Lstat(states[2].record.Path)
			if (err == nil) != (protection != "none") {
				t.Fatalf("old owner protection %s: %v", protection, err)
			}
			for _, i := range []int{3, 4, 5, 6} {
				if _, err := os.Lstat(states[i].record.Path); err != nil {
					t.Fatalf("recent owner image %d: %v", i, err)
				}
			}
			if protection == "none" {
				if err := pruneFixture(t, fixture.root,
					slot.RetentionLimits{Count: 4, Bytes: 1 << 30},
					filepath.Join(fixture.root, ".cache/cold/.cold.lock")); err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(imageInventory(fixture.root))
				if err != nil || strings.Contains(string(data), `"removed":"`+states[2].record.Run+`"`) {
					t.Fatalf("removal recorded before cleanup: %v", err)
				}
				if _, err := drainRetiredSlots(context.Background(), fixture.root); err != nil {
					t.Fatal(err)
				}
				data, err = os.ReadFile(imageInventory(fixture.root))
				if err != nil || !strings.Contains(string(data), `"removed":"`+states[2].record.Run+`"`) {
					t.Fatalf("removal not recorded after cleanup: %v", err)
				}
			}
		})
	}
}

func TestImageRetentionRenameFallback(t *testing.T) {
	fixture := newRetainedFixture(t)
	original := renameRetiredSlot
	renameRetiredSlot = func(string, string) error { return syscall.EXDEV }
	t.Cleanup(func() { renameRetiredSlot = original })
	err := pruneFixture(t, fixture.root, slot.RetentionLimits{Count: 6, Bytes: 1 << 30},
		filepath.Join(fixture.root, ".cache/cold/.cold.lock"))
	if err == nil || !strings.Contains(err.Error(), "inline fallback") {
		t.Fatalf("fallback warning=%v", err)
	}
	if _, err := os.Lstat(fixture.images[0].Path); !os.IsNotExist(err) {
		t.Fatalf("inline fallback left image: %v", err)
	}
	journal, err := os.ReadFile(imageInventory(fixture.root))
	if err != nil || !strings.Contains(string(journal),
		`"removed":"`+fixture.images[0].Run+`"`) {
		t.Fatalf("inline fallback did not record removal: %v", err)
	}
}

func TestImageRetentionResumesAfterHeldTreeRemoval(t *testing.T) {
	fixture := newRetainedFixture(t)
	if err := pruneFixture(t, fixture.root, slot.RetentionLimits{Count: 6, Bytes: 1 << 30},
		filepath.Join(fixture.root, ".cache/cold/.cold.lock")); err != nil {
		t.Fatal(err)
	}
	original := cleanupRetiredSlot
	cleanupRetiredSlot = func(ctx context.Context, path, identity string, scratch []string) error {
		if err := original(ctx, path, identity, scratch); err != nil {
			return err
		}
		return errors.New("fixture interrupted after tree removal")
	}
	t.Cleanup(func() { cleanupRetiredSlot = original })
	if _, err := drainRetiredSlots(context.Background(), fixture.root); err == nil {
		t.Fatal("interrupted cleanup succeeded")
	}
	journal, err := os.ReadFile(imageInventory(fixture.root))
	removed := `"removed":"` + fixture.images[0].Run + `"`
	if err != nil || strings.Contains(string(journal), removed) {
		t.Fatalf("interrupted cleanup recorded removal too early: %v", err)
	}
	cleanupRetiredSlot = original
	if _, err := drainRetiredSlots(context.Background(), fixture.root); err != nil {
		t.Fatal(err)
	}
	journal, err = os.ReadFile(imageInventory(fixture.root))
	if err != nil || !strings.Contains(string(journal), removed) {
		t.Fatalf("recovery did not record removal: %v", err)
	}
}

func TestImageRetentionHeldRecordMatchesInventory(t *testing.T) {
	fixture := newRetainedFixture(t)
	if err := pruneFixture(t, fixture.root, slot.RetentionLimits{Count: 5, Bytes: 1 << 30},
		filepath.Join(fixture.root, ".cache/cold/.cold.lock")); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(retiredBase(fixture.root))
	if err != nil || len(entries) != 2 {
		t.Fatalf("held entries=%v error=%v", entries, err)
	}
	first, err := readRetiredRecord(filepath.Join(retiredBase(fixture.root), entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	second, err := readRetiredRecord(filepath.Join(retiredBase(fixture.root), entries[1].Name()))
	if err != nil {
		t.Fatal(err)
	}
	first.Run = second.Run
	if err := completeRetiredImage(fixture.root, first); err == nil ||
		!strings.Contains(err.Error(), "does not match") {
		t.Fatalf("mismatched held record was accepted: %v", err)
	}
	journal, err := os.ReadFile(imageInventory(fixture.root))
	if err != nil || strings.Contains(string(journal), `"removed":"`+second.Run+`"`) {
		t.Fatalf("mismatched record marked the image removed: %v", err)
	}
}
