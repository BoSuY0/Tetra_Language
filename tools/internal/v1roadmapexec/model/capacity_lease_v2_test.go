package model

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestCapacityLeaseV2AcceptsFourEqualStandardVectors(t *testing.T) {
	t.Parallel()
	receipt := capacityLeaseV2Fixture(4)
	wantOrder := []string{"task-1", "task-2", "task-3", "task-4"}
	bound := ResourceVectorV1{
		RSSBytes:       SemanticU64(4 * 8589934592),
		PIDs:           SemanticU64(4 * 256),
		FDUpperBound:   SemanticU64(4 * 131072),
		WorkspaceBytes: SemanticU64(4 * 17179869184),
	}
	if err := ValidateCapacityLeaseV2(receipt, wantOrder, bound); err != nil {
		t.Fatalf("ValidateCapacityLeaseV2: %v", err)
	}
	encoded, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &object); err != nil {
		t.Fatal(err)
	}
	for _, legacy := range []string{"selected_task_attempt_ids", "per_task_vectors", "cgroup_child_ids", "project_quota_ids"} {
		if _, exists := object[legacy]; exists {
			t.Fatalf("V2 receipt contains legacy parallel array %q", legacy)
		}
	}
}

func TestCapacityLeaseV2RejectsClosedNegativeFixtures(t *testing.T) {
	t.Parallel()
	standard := capacityLeaseV2Fixture(2)
	order := []string{"task-1", "task-2"}
	bound := ResourceVectorV1{
		RSSBytes:       SemanticU64(2 * 8589934592),
		PIDs:           SemanticU64(2 * 256),
		FDUpperBound:   SemanticU64(2 * 131072),
		WorkspaceBytes: SemanticU64(2 * 17179869184),
	}

	tests := []struct {
		name   string
		mutate func(*CapacityLeaseV2Document)
		order  []string
		bound  ResourceVectorV1
		code   string
	}{
		{
			name: "duplicate task attempt",
			mutate: func(receipt *CapacityLeaseV2Document) {
				receipt.TaskAllocations[1].TaskAttemptID = receipt.TaskAllocations[0].TaskAttemptID
			},
			order: order, bound: bound, code: "CAPACITY_LEASE_DUPLICATE_TASK_ATTEMPT",
		},
		{
			name: "duplicate cgroup child",
			mutate: func(receipt *CapacityLeaseV2Document) {
				receipt.TaskAllocations[1].CgroupChildID = receipt.TaskAllocations[0].CgroupChildID
			},
			order: order, bound: bound, code: "CAPACITY_LEASE_DUPLICATE_CGROUP_CHILD",
		},
		{
			name: "duplicate project quota",
			mutate: func(receipt *CapacityLeaseV2Document) {
				receipt.TaskAllocations[1].ProjectQuotaID = receipt.TaskAllocations[0].ProjectQuotaID
			},
			order: order, bound: bound, code: "CAPACITY_LEASE_DUPLICATE_PROJECT_QUOTA",
		},
		{
			name: "reordered allocation",
			mutate: func(receipt *CapacityLeaseV2Document) {
				receipt.TaskAllocations[0], receipt.TaskAllocations[1] = receipt.TaskAllocations[1], receipt.TaskAllocations[0]
			},
			order: order, bound: bound, code: "CAPACITY_LEASE_SELECTION_ORDER_MISMATCH",
		},
		{
			name: "reserved vector mismatch",
			mutate: func(receipt *CapacityLeaseV2Document) {
				receipt.ReservedVector.PIDs++
			},
			order: order, bound: bound, code: "CAPACITY_RESERVED_VECTOR_MISMATCH",
		},
		{
			name:   "bound exceeded",
			mutate: func(*CapacityLeaseV2Document) {},
			order:  order,
			bound: ResourceVectorV1{
				RSSBytes:       bound.RSSBytes,
				PIDs:           bound.PIDs - 1,
				FDUpperBound:   bound.FDUpperBound,
				WorkspaceBytes: bound.WorkspaceBytes,
			},
			code: "CAPACITY_BOUND_EXCEEDED",
		},
		{
			name: "sum overflow",
			mutate: func(receipt *CapacityLeaseV2Document) {
				receipt.TaskAllocations[0].ResourceVector.RSSBytes = SemanticU64(math.MaxUint64)
				receipt.TaskAllocations[1].ResourceVector.RSSBytes = 1
			},
			order: order,
			bound: ResourceVectorV1{
				RSSBytes: math.MaxUint64, PIDs: math.MaxUint64,
				FDUpperBound: math.MaxUint64, WorkspaceBytes: math.MaxUint64,
			},
			code: "CAPACITY_VECTOR_OVERFLOW",
		},
	}

	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			receipt := standard
			receipt.TaskAllocations = append([]TaskCapacityAllocationV1(nil), standard.TaskAllocations...)
			test.mutate(&receipt)
			if err := ValidateCapacityLeaseV2(receipt, test.order, test.bound); ErrorCode(err) != test.code {
				t.Fatalf("error = %v (%q), want %q", err, ErrorCode(err), test.code)
			}
		})
	}
}

func TestCapacityLeaseV2RejectsLegacyShapeAndStaleV1Submission(t *testing.T) {
	t.Parallel()
	valid, err := json.Marshal(capacityLeaseV2Fixture(1))
	if err != nil {
		t.Fatal(err)
	}
	var legacy map[string]any
	if err := json.Unmarshal(valid, &legacy); err != nil {
		t.Fatal(err)
	}
	delete(legacy, "task_allocations")
	legacy["selected_task_attempt_ids"] = []string{"task-1"}
	legacy["per_task_vectors"] = []any{map[string]string{
		"rss_bytes_u64": "8589934592", "pids_u64": "256",
		"fd_upper_bound_u64": "131072", "workspace_bytes_u64": "17179869184",
	}}
	legacy["cgroup_child_ids"] = []string{"cgroup-1"}
	legacy["project_quota_ids"] = []string{"project-1"}
	legacyJSON, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeCapacityLeaseV2(legacyJSON); ErrorCode(err) != "CAPACITY_LEASE_SCHEMA_INVALID" {
		t.Fatalf("legacy parallel arrays error = %v, want schema rejection", err)
	}

	legacy["schema"] = "tetra.v1.capacity-lease.v1"
	delete(legacy, "selected_task_attempt_ids")
	delete(legacy, "per_task_vectors")
	delete(legacy, "cgroup_child_ids")
	delete(legacy, "project_quota_ids")
	legacy["task_allocations"] = []any{map[string]any{
		"task_attempt_id": "task-1", "resource_vector": map[string]string{
			"rss_bytes_u64": "8589934592", "pids_u64": "256",
			"fd_upper_bound_u64": "131072", "workspace_bytes_u64": "17179869184",
		}, "cgroup_child_id": "cgroup-1", "project_quota_id": "project-1",
	}}
	staleJSON, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeCapacityLeaseV2(staleJSON); ErrorCode(err) != "CAPACITY_LEASE_STALE_SCHEMA" {
		t.Fatalf("stale V1 error = %v, want stale-schema rejection", err)
	}
}

func TestCapacityLeaseV1HistoricalReplayRequiresOriginalSchemaDigest(t *testing.T) {
	t.Parallel()
	current := capacityLeaseV2Fixture(1)
	allocation := current.TaskAllocations[0]
	historical := map[string]any{
		"schema":                     "tetra.v1.capacity-lease.v1",
		"round_u64":                  current.Round,
		"lease_nonce":                current.LeaseNonce,
		"boot_id":                    current.BootID,
		"controller_identity_sha256": current.ControllerIdentitySHA256,
		"capacity_snapshot_sha256":   current.CapacitySnapshotSHA256,
		"selected_task_attempt_ids":  []string{allocation.TaskAttemptID},
		"reserved_vector":            current.ReservedVector,
		"per_task_vectors":           []ResourceVectorV1{allocation.ResourceVector},
		"issued_monotonic_ns_u64":    current.IssuedMonotonicNS,
		"expires_monotonic_ns_u64":   current.ExpiresMonotonicNS,
		"cgroup_child_ids":           []string{allocation.CgroupChildID},
		"project_quota_ids":          []string{allocation.ProjectQuotaID},
	}
	input, err := json.Marshal(historical)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BindHistoricalCapacityLeaseV1(input, HistoricalExecutionReceiptsV2SchemaSHA256); err != nil {
		t.Fatalf("historical replay binding: %v", err)
	}
	if _, err := BindHistoricalCapacityLeaseV1(input, strings.Repeat("0", 64)); ErrorCode(err) != "CAPACITY_LEASE_HISTORICAL_SCHEMA_DIGEST_MISMATCH" {
		t.Fatalf("wrong historical digest error = %v", err)
	}
	if _, err := DecodeCapacityLeaseV2(input); ErrorCode(err) != "CAPACITY_LEASE_STALE_SCHEMA" {
		t.Fatalf("historical receipt entered active producer path: %v", err)
	}
}

func TestCapacityLeaseV2InventoryReplacesV1(t *testing.T) {
	t.Parallel()
	models := ReceiptModelNames()
	if containsString(models, "CapacityLeaseV1") || !containsString(models, "CapacityLeaseV2") {
		t.Fatalf("active receipt inventory = %v, want V2 and no V1", models)
	}
	if reflect.TypeOf(CapacityLeaseV2(nil)).Kind() != reflect.Map {
		t.Fatal("CapacityLeaseV2 must retain the closed immutable storage model")
	}
}

func capacityLeaseV2Fixture(count int) CapacityLeaseV2Document {
	vector := ResourceVectorV1{
		RSSBytes: 8589934592, PIDs: 256,
		FDUpperBound: 131072, WorkspaceBytes: 17179869184,
	}
	receipt := CapacityLeaseV2Document{
		Schema: "tetra.v1.capacity-lease.v2", Round: 7,
		LeaseNonce:               "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		BootID:                   "00000000-0000-0000-0000-000000000001",
		ControllerIdentitySHA256: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		CapacitySnapshotSHA256:   "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
		IssuedMonotonicNS:        100, ExpiresMonotonicNS: 200,
	}
	for index := 1; index <= count; index++ {
		receipt.TaskAllocations = append(receipt.TaskAllocations, TaskCapacityAllocationV1{
			TaskAttemptID: "task-" + string(rune('0'+index)), ResourceVector: vector,
			CgroupChildID:  "cgroup-" + string(rune('0'+index)),
			ProjectQuotaID: "project-" + string(rune('0'+index)),
		})
		receipt.ReservedVector.RSSBytes += vector.RSSBytes
		receipt.ReservedVector.PIDs += vector.PIDs
		receipt.ReservedVector.FDUpperBound += vector.FDUpperBound
		receipt.ReservedVector.WorkspaceBytes += vector.WorkspaceBytes
	}
	return receipt
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
