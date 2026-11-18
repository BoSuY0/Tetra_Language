package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/ledger"
)

func TestImageInventoryRequiresValidatedOwnedReceipt(t *testing.T) {
	root := t.TempDir()
	id := "20261108T123456-1234567890abcdef"
	dir, err := runDir(root, id)
	if err != nil {
		t.Fatal(err)
	}
	retained := filepath.Join(root, ".cache/verify/images", id)
	for _, path := range []string{dir, retained} {
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	log, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err := log.Append(ledger.Event{Time: time.Now(), Kind: "end", Status: "passed"}); err != nil {
		t.Fatal(err)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), []byte(
		`{"Action":"pass","Package":"tetra_language/p","Test":"TestOne"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: id, Status: "passed",
		Owner: "alice", Image: "image", RetainedImage: retained, Started: time.Now(),
		Results: []ledger.Result{{ID: "./p/TestOne", Status: "passed"}}}
	if err := ledger.WriteReceipt(dir, r); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := addImageToInventory(root, r); err == nil ||
			!strings.Contains(err.Error(), "remain protected") {
			t.Fatalf("non-subvolume fixture must remain protected: %v", err)
		}
	}
	images, err := ownedImages(root, "alice")
	if err != nil || len(images) != 1 || images[0].Run != id {
		t.Fatalf("images=%+v error=%v", images, err)
	}
	other, err := ownedImages(root, "bob")
	if err != nil || len(other) != 0 {
		t.Fatalf("other images=%+v error=%v", other, err)
	}
	r.Image = "changed"
	if err := ledger.WriteReceipt(dir, r); err != nil {
		t.Fatal(err)
	}
	if _, err := ownedImages(root, "alice"); err == nil {
		t.Fatal("inventory accepted a changed receipt")
	}
}
