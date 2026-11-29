package compose

import (
	"context"
	"testing"

	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/slot"
)

func TestRetainPinnedRequiresCorrectResultClass(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status string
		green  bool
	}{
		{"failure as green", "failed", true},
		{"pass as failure", "passed", false},
		{"incomplete as green", "incomplete", true},
		{"incomplete as failure", "incomplete", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var err error
			if tc.green {
				err = RetainGreenPinned(context.Background(), "", "", ledger.Receipt{Status: tc.status},
					slot.Manifest{})
			} else {
				err = RetainPinned(context.Background(), "", "", ledger.Receipt{Status: tc.status},
					slot.Manifest{})
			}
			if err == nil {
				t.Fatal("incorrect result class was accepted")
			}
		})
	}
}

func TestRetainCandidateRejectsPassingOrUnsealedImage(t *testing.T) {
	for _, r := range []ledger.Receipt{
		{Status: "passed", Sealed: true},
		{Status: "incomplete", Sealed: false},
	} {
		if err := RetainCandidatePinned(context.Background(), "", "", r, slot.Manifest{}); err == nil {
			t.Fatalf("candidate accepted: %+v", r)
		}
	}
}
