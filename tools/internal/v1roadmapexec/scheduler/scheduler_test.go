package scheduler

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"tetra_language/tools/internal/v1roadmapexec/model"
)

func TestCapacityLeaseV2ReceiptBindsFourEqualAllocationsInSelectionOrder(t *testing.T) {
	t.Parallel()
	profile := Profiles()["standard"]
	snapshot := Snapshot{
		BootID:       "00000000-0000-0000-0000-000000000001",
		ControllerID: strings.Repeat("a", 64), CgroupIdentity: strings.Repeat("b", 64),
		QuotaIdentity: "quota-generation-1",
		Available:     Vector{RSSBytes: 4 * profile.RSSBytes, PIDs: 4 * profile.PIDs, FDUpperBound: 4 * profile.FDUpperBound, WorkspaceBytes: 4 * profile.WorkspaceBytes},
	}
	ready := []Task{
		{ID: "task-4", Barrier: 1, Profile: profile},
		{ID: "task-2", Barrier: 0, LaneRank: 1, Profile: profile},
		{ID: "task-1", Barrier: 0, LaneRank: 0, Profile: profile},
		{ID: "task-3", Barrier: 1, Profile: profile},
	}
	lease, err := Pack(3, snapshot, ready)
	if err != nil {
		t.Fatal(err)
	}
	if err := lease.CommitReservations(
		[]string{"cgroup-1", "cgroup-2", "cgroup-3", "cgroup-4"},
		[]string{"project-1", "project-2", "project-3", "project-4"},
		strings.Repeat("c", 64), strings.Repeat("d", 64), 100,
	); err != nil {
		t.Fatal(err)
	}
	receipt, err := lease.Receipt()
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Schema != model.CapacityLeaseV2Schema || len(receipt.TaskAllocations) != 4 {
		t.Fatalf("receipt schema/allocations = %q/%d", receipt.Schema, len(receipt.TaskAllocations))
	}
	order := []string{"task-1", "task-2", "task-3", "task-4"}
	bound := model.ResourceVectorV1{
		RSSBytes: model.SemanticU64(snapshot.Available.RSSBytes), PIDs: model.SemanticU64(snapshot.Available.PIDs),
		FDUpperBound: model.SemanticU64(snapshot.Available.FDUpperBound), WorkspaceBytes: model.SemanticU64(snapshot.Available.WorkspaceBytes),
	}
	if err := model.ValidateCapacityLeaseV2(receipt, order, bound); err != nil {
		t.Fatalf("semantic V2 validation: %v", err)
	}
	encoded, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	for _, legacy := range []string{"selected_task_attempt_ids", "per_task_vectors", "cgroup_child_ids", "project_quota_ids"} {
		if strings.Contains(string(encoded), `"`+legacy+`"`) {
			t.Fatalf("V2 receipt retained legacy parallel array %q: %s", legacy, encoded)
		}
	}
}

func TestCapacityProfilesAndFourTaskPacking(t *testing.T) {
	t.Parallel()
	profiles := Profiles()
	if len(profiles) != 3 {
		t.Fatalf("profile count = %d", len(profiles))
	}
	if profiles["standard"].FDUpperBound != 131072 || profiles["campaign"].FDUpperBound != 524288 || profiles["external-publication"].FDUpperBound != 131072 {
		t.Fatalf("P44 profile drift: %+v", profiles)
	}
	snapshot := Snapshot{
		BootID: "boot-a", ControllerID: "controller-a", CgroupIdentity: "cg-a", QuotaIdentity: "quota-a",
		Available: Vector{RSSBytes: math.MaxUint64, PIDs: 4096, FDUpperBound: 4 * 131072, WorkspaceBytes: math.MaxUint64},
	}
	ready := []Task{
		{ID: "V1-004", Barrier: 1, LaneRank: 0, Profile: profiles["standard"]},
		{ID: "V1-002", Barrier: 0, LaneRank: 1, Profile: profiles["standard"]},
		{ID: "V1-001", Barrier: 0, LaneRank: 0, Profile: profiles["standard"]},
		{ID: "V1-003", Barrier: 1, LaneRank: 0, Profile: profiles["standard"]},
		{ID: "V1-005", Barrier: 2, LaneRank: 0, Profile: profiles["standard"]},
	}
	lease, err := Pack(3, snapshot, ready)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"V1-001", "V1-002", "V1-003", "V1-004"}
	for i, id := range want {
		if lease.Tasks[i].ID != id {
			t.Fatalf("selection[%d] = %s, want %s", i, lease.Tasks[i].ID, id)
		}
	}
	if len(lease.Tasks) != 4 {
		t.Fatalf("selected %d tasks, want 4", len(lease.Tasks))
	}
}

func TestCapacityLeaseRequiresCommittedReservationsAndSemanticU64Receipt(t *testing.T) {
	t.Parallel()
	profile := Profiles()["standard"]
	snapshot := Snapshot{BootID: "00000000-0000-0000-0000-000000000001", ControllerID: strings.Repeat("a", 64), CgroupIdentity: strings.Repeat("b", 64), QuotaIdentity: "quota-generation-1", Available: profile.Vector()}
	lease, err := Pack(9, snapshot, []Task{{ID: "V1-001.attempt-1", Profile: profile}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lease.Receipt(); ErrorCode(err) != "CAPACITY_RESERVATION_RACE" {
		t.Fatalf("uncommitted lease receipt error = %v", err)
	}
	if err := lease.CommitReservations([]string{"cgroup-1"}, []string{"project-1"}, strings.Repeat("c", 64), strings.Repeat("d", 64), 100); err != nil {
		t.Fatal(err)
	}
	receipt, err := lease.Receipt()
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"round_u64":"9"`) || !strings.Contains(string(encoded), `"fd_upper_bound_u64":"131072"`) {
		t.Fatalf("capacity receipt does not use semantic-u64 strings: %s", encoded)
	}
}

func TestCapacityRejectsOverflowStaleIdentityAndLivePriorRound(t *testing.T) {
	t.Parallel()
	if _, err := CheckedFDUpperBound(math.MaxUint64, 2); ErrorCode(err) != "FD_UPPER_BOUND_OVERFLOW" {
		t.Fatalf("multiply overflow = %v", err)
	}
	profile := Profiles()["standard"]
	snapshot := Snapshot{BootID: "boot-a", ControllerID: "controller-a", CgroupIdentity: "cg-a", QuotaIdentity: "quota-a", Available: profile.Vector()}
	lease, err := Pack(1, snapshot, []Task{{ID: "V1-001", Profile: profile}})
	if err != nil {
		t.Fatal(err)
	}
	if err := lease.ValidateIdentity(Snapshot{BootID: "boot-b", ControllerID: "controller-a", CgroupIdentity: "cg-a", QuotaIdentity: "quota-a"}); ErrorCode(err) != "BOOT_ID_MISMATCH" {
		t.Fatalf("stale boot error = %v", err)
	}
	if err := AssertPriorRoundClosed(CleanupStatus{LiveDescendants: 1}); ErrorCode(err) != "OLD_ROUND_STILL_LIVE" {
		t.Fatalf("live prior round error = %v", err)
	}
}

func TestCapacityFullScanSkipsNonFittingAndConflictingTasks(t *testing.T) {
	t.Parallel()
	profile := Profiles()["standard"]
	tooLarge := profile
	tooLarge.WorkspaceBytes = math.MaxUint64
	snapshot := Snapshot{BootID: "b", ControllerID: "c", CgroupIdentity: "g", QuotaIdentity: "q", Available: Vector{RSSBytes: math.MaxUint64, PIDs: 1024, FDUpperBound: 3 * profile.FDUpperBound, WorkspaceBytes: 3 * profile.WorkspaceBytes}}
	lease, err := Pack(1, snapshot, []Task{
		{ID: "A", Barrier: 0, Profile: tooLarge},
		{ID: "B", Barrier: 1, Profile: profile, ConflictKeys: []string{"same"}},
		{ID: "C", Barrier: 2, Profile: profile, ConflictKeys: []string{"same"}},
		{ID: "D", Barrier: 3, Profile: profile},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(lease.Tasks) != 2 || lease.Tasks[0].ID != "B" || lease.Tasks[1].ID != "D" {
		t.Fatalf("full scan selected %+v", lease.Tasks)
	}
}
