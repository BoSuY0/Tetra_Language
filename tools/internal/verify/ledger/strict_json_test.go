package ledger

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestReceiptReaderAcceptsExtensionsAndRejectsMalformedJSON(t *testing.T) {
	for _, tc := range []struct {
		name, receipt string
		valid         bool
	}{
		{"extension", `{"schema":"tetra.verify.receipt.v1","status":"incomplete",` +
			`"run":"one","future":true}`, true},
		{"malformed", `{"schema":`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "ledger.jsonl"),
				[]byte(`{"kind":"end","status":"incomplete"}`+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "receipt.json"),
				[]byte(tc.receipt), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := ReadReceipt(dir)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v error=%v", tc.valid, err)
			}
		})
	}
}

func TestScratchInventoryIsReceiptBound(t *testing.T) {
	dir := t.TempDir()
	data := []byte("{\"path\":\".cache/output\"}\n")
	sum := sha256.Sum256(data)
	path := filepath.Join(dir, "scratch-files.jsonl")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ledger.jsonl"),
		[]byte(`{"kind":"end","status":"incomplete"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	receipt := Receipt{Schema: "tetra.verify.receipt.v1", Status: "incomplete", Run: "one",
		ScratchInventory: "scratch-files.jsonl", ScratchInventoryDigest: "sha256:" +
			hex.EncodeToString(sum[:])}
	if err := WriteReceipt(dir, receipt); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadReceipt(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadReceipt(dir); err == nil {
		t.Fatal("changed scratch inventory accepted")
	}
	legacy := `{"schema":"tetra.verify.receipt.v1","status":"incomplete","run":"one",` +
		`"scratch_inventory":"scratch-files.jsonl"}`
	if err := os.WriteFile(filepath.Join(dir, "receipt.json"), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadReceipt(dir); err != nil {
		t.Fatalf("legacy inventory reference rejected: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadReceipt(dir); err == nil {
		t.Fatal("missing scratch inventory accepted")
	}
}
