package controller

import (
	"crypto/sha256"
	"encoding/json"
	"testing"

	"tetra_language/tools/internal/v1roadmapexec/model"
)

func TestControllerAcceptsOnlyCapacityLeaseV2AfterTaskMode(t *testing.T) {
	t.Parallel()
	machine := NewMachine(sha256.Sum256([]byte("controller-generation")))
	vector := model.ResourceVectorV1{RSSBytes: 1, PIDs: 1, FDUpperBound: 1, WorkspaceBytes: 1}
	receipt := model.CapacityLeaseV2Document{
		Schema: model.CapacityLeaseV2Schema, Round: 1,
		LeaseNonce:               "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		BootID:                   "00000000-0000-0000-0000-000000000001",
		ControllerIdentitySHA256: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		CapacitySnapshotSHA256:   "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
		ReservedVector:           vector,
		TaskAllocations: []model.TaskCapacityAllocationV1{{
			TaskAttemptID: "task-1", ResourceVector: vector,
			CgroupChildID: "cgroup-1", ProjectQuotaID: "project-1",
		}},
		IssuedMonotonicNS: 1, ExpiresMonotonicNS: 2,
	}
	input, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	context := CapacityDispatchContext{
		BootID: receipt.BootID, ControllerIdentitySHA256: receipt.ControllerIdentitySHA256,
		CapacitySnapshotSHA256: receipt.CapacitySnapshotSHA256, MonotonicNS: 1,
	}
	if _, err := machine.ValidateCapacityLease(input, []string{"task-1"}, vector, context); ErrorCode(err) != "BOOTSTRAP_STATE_EDGE_INVALID" {
		t.Fatalf("pre-task-mode lease error = %v", err)
	}
	for index, next := range States()[1:] {
		if _, err := machine.Advance(next, sha256.Sum256([]byte{byte(index), 1}), sha256.Sum256([]byte{byte(index), 2})); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := machine.ValidateCapacityLease(input, []string{"task-1"}, vector, context); err != nil {
		t.Fatalf("active V2 lease: %v", err)
	}
	expired := context
	expired.MonotonicNS = 2
	if _, err := machine.ValidateCapacityLease(input, []string{"task-1"}, vector, expired); ErrorCode(err) != "CAPACITY_LEASE_EXPIRED" {
		t.Fatalf("expired lease error = %v", err)
	}
	wrongBoot := context
	wrongBoot.BootID = "00000000-0000-0000-0000-000000000002"
	if _, err := machine.ValidateCapacityLease(input, []string{"task-1"}, vector, wrongBoot); ErrorCode(err) != "BOOT_ID_MISMATCH" {
		t.Fatalf("wrong boot error = %v", err)
	}
	wrongController := context
	wrongController.ControllerIdentitySHA256 = "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
	if _, err := machine.ValidateCapacityLease(input, []string{"task-1"}, vector, wrongController); ErrorCode(err) != "CONTROLLER_IDENTITY_MISMATCH" {
		t.Fatalf("wrong controller error = %v", err)
	}
	wrongSnapshot := context
	wrongSnapshot.CapacitySnapshotSHA256 = "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
	if _, err := machine.ValidateCapacityLease(input, []string{"task-1"}, vector, wrongSnapshot); ErrorCode(err) != "CAPACITY_SNAPSHOT_INVALID" {
		t.Fatalf("wrong snapshot error = %v", err)
	}
	receipt.Schema = "tetra.v1.capacity-lease.v1"
	stale, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := machine.ValidateCapacityLease(stale, []string{"task-1"}, vector, context); model.ErrorCode(err) != "CAPACITY_LEASE_STALE_SCHEMA" {
		t.Fatalf("stale V1 lease error = %v", err)
	}
}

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
