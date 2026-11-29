//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/slot"
)

func TestFortyImageReceiptPublicationFixture(t *testing.T) {
	base := os.Getenv("TETRA_MUTATION_TEST_DIR")
	if base == "" {
		t.Skip("set TETRA_MUTATION_TEST_DIR for the Btrfs fixture")
	}
	if err := slot.RequireMetadataHeadroom(context.Background(), base); err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp(base, "publication-40-")
	if err != nil {
		t.Fatal(err)
	}
	seed := filepath.Join(root, "seed")
	var paths []string
	t.Cleanup(func() {
		if _, err := drainRetiredSlots(context.Background(), root); err != nil {
			t.Error(err)
		}
		for _, path := range paths {
			if _, err := os.Lstat(path); err == nil {
				if err := slot.Cleanup(context.Background(), path, []string{"scratch"}); err != nil {
					t.Error(err)
					return
				}
			}
		}
		if _, err := os.Lstat(seed); err == nil {
			if err := slot.Cleanup(context.Background(), seed, nil); err != nil {
				t.Error(err)
				return
			}
		}
		if err := os.RemoveAll(root); err != nil {
			t.Error(err)
		}
	})
	images := filepath.Join(root, ".cache/verify/images")
	if err := os.MkdirAll(images, 0o700); err != nil {
		t.Fatal(err)
	}
	btrfsFixtureCommand(t, "subvolume", "create", seed)
	if err := os.MkdirAll(filepath.Join(seed, "scripts/ci"), 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := `{"schema":"tetra.verify.slot-manifest.v1","scratch":["scratch"]}`
	if err := os.WriteFile(filepath.Join(seed, "scripts/ci/verify-slot-manifest.json"),
		[]byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 200; i++ {
		name := filepath.Join(seed, fmt.Sprintf("file-%03d", i))
		if err := os.WriteFile(name, []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	btrfsFixtureCommand(t, "property", "set", "-ts", seed, "ro", "true")
	var journal bytes.Buffer
	encoder := json.NewEncoder(&journal)
	if err := encoder.Encode(map[string]string{"lease_protocol": imageLeaseProtocol}); err != nil {
		t.Fatal(err)
	}
	var last ledger.Receipt
	for i := 0; i < 40; i++ {
		id := fmt.Sprintf("20261109T12%04d-%016x", i, i+1)
		path := filepath.Join(images, id)
		btrfsFixtureCommand(t, "subvolume", "snapshot", seed, path)
		paths = append(paths, path)
		btrfsFixtureCommand(t, "subvolume", "create", filepath.Join(path, "scratch"))
		btrfsFixtureCommand(t, "property", "set", "-ts", path, "ro", "true")
		info, err := subvolumeInfoFor(path)
		if err != nil {
			t.Fatal(err)
		}
		dir, err := runDir(root, id)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "ledger.jsonl"),
			[]byte("{\"kind\":\"end\",\"status\":\"passed\"}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), []byte(
			`{"Action":"pass","Package":"tetra_language/p","Test":"TestOne"}`+"\n"),
			0o600); err != nil {
			t.Fatal(err)
		}
		started := time.Unix(1_700_000_000+int64(i), 0).UTC()
		last = ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: id, Status: "passed",
			Owner: fmt.Sprintf("owner-%d", i), Image: "image-" + id, RetainedImage: path,
			Started: started, CaptureLevel: slot.Quick,
			Results: []ledger.Result{{ID: "./p/TestOne", Status: "passed"}}}
		if err := ledger.WriteReceipt(dir, last); err != nil {
			t.Fatal(err)
		}
		if err := encoder.Encode(imageRecord{Run: id, Owner: last.Owner, Image: last.Image,
			Path: path, Status: last.Status, Started: started, Identity: info.identity}); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(imageInventory(root), journal.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	coldLock := filepath.Join(root, ".cache/cold/.cold.lock")
	limits := slot.RetentionLimits{Count: 41, Bytes: 1 << 40}
	if err := pruneFixture(t, root, limits, coldLock); err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		id := filepath.Base(path)
		if _, err := os.Stat(imageSizePath(root, id)); err != nil {
			t.Fatalf("missing warmed size for %s: %v", id, err)
		}
	}
	oldColdLock := imageRetentionColdLock
	imageRetentionColdLock = coldLock
	t.Cleanup(func() { imageRetentionColdLock = oldColdLock })
	dir, err := runDir(root, last.Run)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := ledger.WriteReceipt(dir, last); err != nil {
		t.Fatal(err)
	}
	if err := addImageToInventory(root, last); err != nil {
		t.Fatal(err)
	}
	if err := recoverNotices(root, last.Run); err != nil {
		t.Fatal(err)
	}
	t.Logf("receipt publication with 40 warm images and 200 files each: %s",
		time.Since(start))
}
