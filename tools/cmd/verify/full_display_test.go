package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/slot"
)

func TestShowFullReceiptRejectsCorruptLedger(t *testing.T) {
	root := t.TempDir()
	id := "20261109T123456-1234567890abcdef"
	dir, err := runDir(root, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "owner.lock"), nil, 0o600); err != nil {
		t.Fatal(err)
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
	record, err := json.Marshal(map[string]any{"schema": "tetra.verify.full-result.v1", "run": id,
		"complete": true, "maps": "passed"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "full.json"), record, 0o600); err != nil {
		t.Fatal(err)
	}
	receipt := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: id, Status: "passed",
		Image: "image", GitTree: "tree", CaptureLevel: slot.Full, Sealed: true,
		FullCheckEligible: true, Started: time.Now(),
		Results: []ledger.Result{{ID: "./p/TestOne", Status: "passed"}}}
	if err := ledger.WriteReceipt(dir, receipt); err != nil {
		t.Fatal(err)
	}
	if got := show(root, id, false, true, false); got != 0 {
		t.Fatalf("show valid full receipt: %d", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "ledger.jsonl"), []byte("bad\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := show(root, id, false, true, false); got != 2 {
		t.Fatalf("show accepted corrupt full receipt: %d", got)
	}
}
