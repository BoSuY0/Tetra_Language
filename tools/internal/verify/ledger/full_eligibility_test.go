package ledger

import (
	"testing"

	"tetra_language/tools/internal/verify/slot"
)

func TestRequireFullCheck(t *testing.T) {
	full := Receipt{CaptureLevel: slot.Full, Sealed: true, Image: "image", GitTree: "tree",
		Status: "passed", FullCheckEligible: true}
	for _, tc := range []struct {
		name   string
		change func(*Receipt)
		ok     bool
	}{
		{"full", func(*Receipt) {}, true},
		{"quick", func(r *Receipt) { r.CaptureLevel = slot.Quick }, false},
		{"live", func(r *Receipt) { r.Sealed = false }, false},
		{"missing tree", func(r *Receipt) { r.GitTree = "" }, false},
		{"no full plan", func(r *Receipt) { r.FullCheckEligible = false }, false},
		{"incomplete", func(r *Receipt) { r.Status = "incomplete" }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := full
			tc.change(&r)
			if (r.RequireFullCheck() == nil) != tc.ok {
				t.Fatalf("RequireFullCheck(%+v)", r)
			}
		})
	}
}
