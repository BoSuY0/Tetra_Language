package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"reflect"
)

const (
	CapacityLeaseV2Schema                     = "tetra.v1.capacity-lease.v2"
	HistoricalExecutionReceiptsV2SchemaSHA256 = "1cac12ebfd2b1865184e503043ea85aa836c5f42628bcbed2c0552fa684aee21"
)

// ResourceVectorV1 is the P41 JSON representation of one enforceable task
// reservation. It deliberately contains no task identity and remains reusable.
type ResourceVectorV1 struct {
	RSSBytes       SemanticU64 `json:"rss_bytes_u64"`
	PIDs           SemanticU64 `json:"pids_u64"`
	FDUpperBound   SemanticU64 `json:"fd_upper_bound_u64"`
	WorkspaceBytes SemanticU64 `json:"workspace_bytes_u64"`
}

// TaskCapacityAllocationV1 binds all positional lease data into one closed
// object, eliminating the parallel-array alignment ambiguity in CapacityLeaseV1.
type TaskCapacityAllocationV1 struct {
	TaskAttemptID  string           `json:"task_attempt_id"`
	ResourceVector ResourceVectorV1 `json:"resource_vector"`
	CgroupChildID  string           `json:"cgroup_child_id"`
	ProjectQuotaID string           `json:"project_quota_id"`
}

// CapacityLeaseV2Document is the active typed producer document. The closed
// CapacityLeaseV2 storage model remains in receipts.go and is populated only
// after schema plus semantic validation.
type CapacityLeaseV2Document struct {
	Schema                   string                     `json:"schema"`
	Round                    SemanticU64                `json:"round_u64"`
	LeaseNonce               string                     `json:"lease_nonce"`
	BootID                   string                     `json:"boot_id"`
	ControllerIdentitySHA256 string                     `json:"controller_identity_sha256"`
	CapacitySnapshotSHA256   string                     `json:"capacity_snapshot_sha256"`
	ReservedVector           ResourceVectorV1           `json:"reserved_vector"`
	TaskAllocations          []TaskCapacityAllocationV1 `json:"task_allocations"`
	IssuedMonotonicNS        SemanticU64                `json:"issued_monotonic_ns_u64"`
	ExpiresMonotonicNS       SemanticU64                `json:"expires_monotonic_ns_u64"`
}

var (
	capacityLeaseV2Members = []string{
		"schema", "round_u64", "lease_nonce", "boot_id",
		"controller_identity_sha256", "capacity_snapshot_sha256",
		"reserved_vector", "task_allocations", "issued_monotonic_ns_u64",
		"expires_monotonic_ns_u64",
	}
	capacityAllocationMembers = []string{
		"task_attempt_id", "resource_vector", "cgroup_child_id", "project_quota_id",
	}
	resourceVectorMembers = []string{
		"rss_bytes_u64", "pids_u64", "fd_upper_bound_u64", "workspace_bytes_u64",
	}
	capacityLeaseV1Members = []string{
		"schema", "round_u64", "lease_nonce", "boot_id",
		"controller_identity_sha256", "capacity_snapshot_sha256",
		"selected_task_attempt_ids", "reserved_vector", "per_task_vectors",
		"issued_monotonic_ns_u64", "expires_monotonic_ns_u64",
		"cgroup_child_ids", "project_quota_ids",
	}
)

// DecodeCapacityLeaseV2 performs the closed producer-side shape check before
// semantic validation. It rejects stale V1 submissions distinctly so callers
// cannot silently route them through the current producer path.
func DecodeCapacityLeaseV2(input []byte) (CapacityLeaseV2Document, error) {
	var raw map[string]json.RawMessage
	if err := decodeOneJSON(input, &raw); err != nil {
		return CapacityLeaseV2Document{}, &codedError{"CAPACITY_LEASE_SCHEMA_INVALID", err.Error()}
	}
	var schema string
	if value, exists := raw["schema"]; exists {
		if err := json.Unmarshal(value, &schema); err != nil {
			return CapacityLeaseV2Document{}, &codedError{"CAPACITY_LEASE_SCHEMA_INVALID", "schema must be a string"}
		}
	}
	if schema == "tetra.v1.capacity-lease.v1" {
		return CapacityLeaseV2Document{}, &codedError{"CAPACITY_LEASE_STALE_SCHEMA", "V1 is historical-replay-only and cannot enter the active producer path"}
	}
	if schema != CapacityLeaseV2Schema {
		return CapacityLeaseV2Document{}, &codedError{"CAPACITY_LEASE_SCHEMA_INVALID", "unexpected capacity lease schema tag"}
	}
	if err := requireExactMembers(raw, capacityLeaseV2Members); err != nil {
		return CapacityLeaseV2Document{}, &codedError{"CAPACITY_LEASE_SCHEMA_INVALID", err.Error()}
	}
	if err := validateRawResourceVector(raw["reserved_vector"]); err != nil {
		return CapacityLeaseV2Document{}, &codedError{"CAPACITY_LEASE_SCHEMA_INVALID", "reserved_vector: " + err.Error()}
	}
	var allocations []json.RawMessage
	if err := json.Unmarshal(raw["task_allocations"], &allocations); err != nil || len(allocations) < 1 || len(allocations) > 4 {
		return CapacityLeaseV2Document{}, &codedError{"CAPACITY_LEASE_SCHEMA_INVALID", "task_allocations must contain 1..4 objects"}
	}
	for index, allocationInput := range allocations {
		var allocation map[string]json.RawMessage
		if err := json.Unmarshal(allocationInput, &allocation); err != nil {
			return CapacityLeaseV2Document{}, &codedError{"CAPACITY_LEASE_SCHEMA_INVALID", fmt.Sprintf("task_allocations[%d] is not an object", index)}
		}
		if err := requireExactMembers(allocation, capacityAllocationMembers); err != nil {
			return CapacityLeaseV2Document{}, &codedError{"CAPACITY_LEASE_SCHEMA_INVALID", fmt.Sprintf("task_allocations[%d]: %v", index, err)}
		}
		if err := validateRawResourceVector(allocation["resource_vector"]); err != nil {
			return CapacityLeaseV2Document{}, &codedError{"CAPACITY_LEASE_SCHEMA_INVALID", fmt.Sprintf("task_allocations[%d].resource_vector: %v", index, err)}
		}
	}
	var receipt CapacityLeaseV2Document
	if err := decodeOneJSON(input, &receipt); err != nil {
		return CapacityLeaseV2Document{}, &codedError{"CAPACITY_LEASE_SCHEMA_INVALID", err.Error()}
	}
	return receipt, nil
}

// ValidateCapacityLeaseV2 checks the semantic rules JSON Schema cannot express:
// allocation identity uniqueness, scheduler order, checked sums, exact reserved
// vector equality and fit within the bound capacity snapshot.
func ValidateCapacityLeaseV2(receipt CapacityLeaseV2Document, selectedTaskAttemptIDs []string, bound ResourceVectorV1) error {
	if receipt.Schema == "tetra.v1.capacity-lease.v1" {
		return &codedError{"CAPACITY_LEASE_STALE_SCHEMA", "V1 is historical-replay-only"}
	}
	if receipt.Schema != CapacityLeaseV2Schema || len(receipt.TaskAllocations) < 1 || len(receipt.TaskAllocations) > 4 {
		return &codedError{"CAPACITY_LEASE_SCHEMA_INVALID", "active schema tag and 1..4 allocations are required"}
	}
	if len(selectedTaskAttemptIDs) != len(receipt.TaskAllocations) {
		return &codedError{"CAPACITY_LEASE_SELECTION_ORDER_MISMATCH", "selection and allocation counts differ"}
	}
	taskIDs := make(map[string]struct{}, len(receipt.TaskAllocations))
	cgroupIDs := make(map[string]struct{}, len(receipt.TaskAllocations))
	quotaIDs := make(map[string]struct{}, len(receipt.TaskAllocations))
	var sum ResourceVectorV1
	for index, allocation := range receipt.TaskAllocations {
		if allocation.TaskAttemptID != "" && !insertUnique(taskIDs, allocation.TaskAttemptID) {
			return &codedError{"CAPACITY_LEASE_DUPLICATE_TASK_ATTEMPT", "task-attempt IDs must be unique"}
		}
		if allocation.TaskAttemptID == "" || allocation.TaskAttemptID != selectedTaskAttemptIDs[index] {
			return &codedError{"CAPACITY_LEASE_SELECTION_ORDER_MISMATCH", fmt.Sprintf("allocation %d does not preserve scheduler selection order", index)}
		}
		if allocation.CgroupChildID == "" || !insertUnique(cgroupIDs, allocation.CgroupChildID) {
			return &codedError{"CAPACITY_LEASE_DUPLICATE_CGROUP_CHILD", "cgroup-child IDs must be unique and nonempty"}
		}
		if allocation.ProjectQuotaID == "" || !insertUnique(quotaIDs, allocation.ProjectQuotaID) {
			return &codedError{"CAPACITY_LEASE_DUPLICATE_PROJECT_QUOTA", "project-quota IDs must be unique and nonempty"}
		}
		var err error
		sum, err = addResourceVector(sum, allocation.ResourceVector)
		if err != nil {
			return err
		}
	}
	if !reflect.DeepEqual(sum, receipt.ReservedVector) {
		return &codedError{"CAPACITY_RESERVED_VECTOR_MISMATCH", "reserved vector does not equal the checked allocation sum"}
	}
	if !resourceVectorFits(sum, bound) {
		return &codedError{"CAPACITY_BOUND_EXCEEDED", "reserved vector exceeds the bound capacity snapshot"}
	}
	return nil
}

// BindHistoricalCapacityLeaseV1 is the only model entry point for archived V1
// receipts. The caller must bind the exact historical schema bytes; active
// producers must use DecodeCapacityLeaseV2 instead.
func BindHistoricalCapacityLeaseV1(input []byte, schemaSHA256 string) (ClosedReceipt, error) {
	if schemaSHA256 != HistoricalExecutionReceiptsV2SchemaSHA256 {
		return nil, &codedError{"CAPACITY_LEASE_HISTORICAL_SCHEMA_DIGEST_MISMATCH", "historical V1 replay requires the original receipts-v2 schema digest"}
	}
	var raw map[string]json.RawMessage
	if err := decodeOneJSON(input, &raw); err != nil {
		return nil, &codedError{"CAPACITY_LEASE_SCHEMA_INVALID", err.Error()}
	}
	if err := requireExactMembers(raw, capacityLeaseV1Members); err != nil {
		return nil, &codedError{"CAPACITY_LEASE_SCHEMA_INVALID", err.Error()}
	}
	var schema string
	if err := json.Unmarshal(raw["schema"], &schema); err != nil || schema != "tetra.v1.capacity-lease.v1" {
		return nil, &codedError{"CAPACITY_LEASE_SCHEMA_INVALID", "historical replay input is not CapacityLeaseV1"}
	}
	return ClosedReceipt(raw), nil
}

func decodeOneJSON(input []byte, destination any) error {
	decoder := json.NewDecoder(bytes.NewReader(input))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return fmt.Errorf("trailing JSON value")
		}
		return err
	}
	return nil
}

func requireExactMembers(object map[string]json.RawMessage, required []string) error {
	if len(object) != len(required) {
		return fmt.Errorf("member count = %d, want %d", len(object), len(required))
	}
	for _, name := range required {
		if _, exists := object[name]; !exists {
			return fmt.Errorf("missing required member %q", name)
		}
	}
	return nil
}

func validateRawResourceVector(input json.RawMessage) error {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(input, &object); err != nil {
		return fmt.Errorf("not an object")
	}
	return requireExactMembers(object, resourceVectorMembers)
}

func addResourceVector(left, right ResourceVectorV1) (ResourceVectorV1, error) {
	values := [4][2]uint64{
		{uint64(left.RSSBytes), uint64(right.RSSBytes)},
		{uint64(left.PIDs), uint64(right.PIDs)},
		{uint64(left.FDUpperBound), uint64(right.FDUpperBound)},
		{uint64(left.WorkspaceBytes), uint64(right.WorkspaceBytes)},
	}
	var sum [4]SemanticU64
	for index, pair := range values {
		if pair[0] > math.MaxUint64-pair[1] {
			return ResourceVectorV1{}, &codedError{"CAPACITY_VECTOR_OVERFLOW", "allocation vector sum overflows u64"}
		}
		sum[index] = SemanticU64(pair[0] + pair[1])
	}
	return ResourceVectorV1{sum[0], sum[1], sum[2], sum[3]}, nil
}

func resourceVectorFits(used, available ResourceVectorV1) bool {
	return used.RSSBytes <= available.RSSBytes &&
		used.PIDs <= available.PIDs &&
		used.FDUpperBound <= available.FDUpperBound &&
		used.WorkspaceBytes <= available.WorkspaceBytes
}

func insertUnique(seen map[string]struct{}, value string) bool {
	if _, exists := seen[value]; exists {
		return false
	}
	seen[value] = struct{}{}
	return true
}
