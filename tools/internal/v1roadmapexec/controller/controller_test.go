package controller

import (
	"crypto/sha256"
	"testing"
)

func TestBootstrapStateMachineAdjacentReplayAndDivergence(t *testing.T) {
	t.Parallel()
	machine := NewMachine(sha256.Sum256([]byte("controller-generation")))
	if machine.State() != Uninitialized {
		t.Fatalf("initial state = %s", machine.State())
	}
	input := sha256.Sum256([]byte("source-capture"))
	result := sha256.Sum256([]byte("source-receipt"))
	receipt, err := machine.Advance(SourceCaptured, input, result)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Edge != "UNINITIALIZED->SOURCE_CAPTURED" || receipt.PreviousReceiptSHA256 != nil || receipt.TransitionSequence.String() != "1" || len(receipt.Canonical) == 0 {
		t.Fatalf("receipt does not match BootstrapTransitionV2: %+v", receipt)
	}
	replayed, err := machine.Advance(SourceCaptured, input, result)
	if err != nil || replayed.Digest != receipt.Digest {
		t.Fatalf("idempotent replay = (%x, %v), want %x", replayed.Digest, err, receipt.Digest)
	}
	if _, err := machine.Advance(SourceCaptured, input, sha256.Sum256([]byte("divergent"))); ErrorCode(err) != "BOOTSTRAP_RECEIPT_CHAIN_MISMATCH" {
		t.Fatalf("divergent replay error = %v", err)
	}
	if _, err := machine.Advance(IntegrationImported, input, result); ErrorCode(err) != "BOOTSTRAP_STATE_EDGE_INVALID" {
		t.Fatalf("skipped state error = %v", err)
	}
}

func TestBootstrapStateMachineHasExactlySevenStatesSixEdges(t *testing.T) {
	t.Parallel()
	if len(States()) != 7 || len(Transitions()) != 6 {
		t.Fatalf("states/edges = %d/%d, want 7/6", len(States()), len(Transitions()))
	}
	machine := NewMachine(sha256.Sum256([]byte("controller-generation")))
	for index, next := range States()[1:] {
		input := sha256.Sum256([]byte{byte(index), 1})
		result := sha256.Sum256([]byte{byte(index), 2})
		if _, err := machine.Advance(next, input, result); err != nil {
			t.Fatalf("advance %s: %v", next, err)
		}
	}
	if machine.State() != TaskMode {
		t.Fatalf("final state = %s", machine.State())
	}
}
