package ledger

import (
	"testing"

	"tetra_language/tools/internal/verify/slot"
)

func TestPassImageOmissionRejectsInconsistentReceipts(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Receipt)
	}{
		{"failed", func(r *Receipt) { r.Status = "failed" }},
		{"unsealed", func(r *Receipt) { r.Sealed = false }},
		{"retained", func(r *Receipt) { r.RetainedImage = "image" }},
		{"joined", func(r *Receipt) { r.SharedRun = "another run" }},
		{"full", func(r *Receipt) { r.CheckClass = "full"; r.CaptureLevel = slot.Full }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			r := Receipt{Schema: "tetra.verify.receipt.v1", Status: "passed", Sealed: true,
				CheckClass: "quick", CaptureLevel: slot.Quick, Image: "image", PassImageOmitted: true}
			tc.change(&r)
			if err := WriteReceipt(dir, r); err != nil {
				t.Fatal(err)
			}
			if _, err := ReadReceipt(dir); err == nil || err.Error() != "invalid passing image omission" {
				t.Fatalf("read receipt returned %v", err)
			}
		})
	}
}
