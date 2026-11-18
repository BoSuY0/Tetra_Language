package ledger

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReceiptBodyCacheRechecksIdentityAndSidecars(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ledger.jsonl")
	if err := os.WriteFile(path, []byte("{\"kind\":\"end\",\"status\":\"incomplete\"}\n"),
		0o600); err != nil {
		t.Fatal(err)
	}
	r := Receipt{Schema: "tetra.verify.receipt.v1", Run: "fixture", Status: "incomplete",
		Sealed: true, Warnings: []string{strings.Repeat("x", 1<<20)}}
	if err := WriteReceipt(dir, r); err != nil {
		t.Fatal(err)
	}
	reads := 0
	receiptBodies.Lock()
	receiptBodies.hook = func(string) { reads++ }
	receiptBodies.Unlock()
	t.Cleanup(func() {
		receiptBodies.Lock()
		receiptBodies.hook = nil
		receiptBodies.Unlock()
	})
	for i := 0; i < 2; i++ {
		got, err := ReadReceipt(dir)
		if err != nil || got.Warnings[0] != r.Warnings[0] {
			t.Fatalf("cached read %d: %v", i, err)
		}
		got.Warnings[0] = "caller mutation"
	}
	if reads != 1 {
		t.Fatalf("large receipt read %d times, want one", reads)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadReceipt(dir); err == nil {
		t.Fatal("cached receipt accepted a damaged ledger")
	}
	if err := os.WriteFile(path, []byte("{\"kind\":\"end\",\"status\":\"incomplete\"}\n"),
		0o600); err != nil {
		t.Fatal(err)
	}
	r.Warnings[0] = "new receipt"
	if err := WriteReceipt(dir, r); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadReceipt(dir); err != nil || got.Warnings[0] != "new receipt" || reads != 2 {
		t.Fatalf("changed receipt: reads=%d error=%v", reads, err)
	}
}

func TestReceiptBodyCacheExcludesRunningAndUnsealed(t *testing.T) {
	for _, tc := range []struct {
		name, status string
		sealed       bool
	}{
		{"running", "running", true},
		{"unsealed", "incomplete", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "ledger.jsonl"),
				[]byte("{\"kind\":\"end\",\"status\":\"incomplete\"}\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := WriteReceipt(dir, Receipt{Schema: "tetra.verify.receipt.v1",
				Run: "fixture", Status: tc.status, Sealed: tc.sealed}); err != nil {
				t.Fatal(err)
			}
			reads := 0
			receiptBodies.Lock()
			receiptBodies.hook = func(string) { reads++ }
			receiptBodies.Unlock()
			defer func() {
				receiptBodies.Lock()
				receiptBodies.hook = nil
				receiptBodies.Unlock()
			}()
			_, _ = ReadReceipt(dir)
			_, _ = ReadReceipt(dir)
			if reads != 2 {
				t.Fatalf("%s receipt read %d times, want two", tc.name, reads)
			}
		})
	}
}
