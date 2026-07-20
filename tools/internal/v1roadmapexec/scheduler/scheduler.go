// Package scheduler implements deterministic, checked, four-task capacity packing.
package scheduler

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"tetra_language/tools/internal/v1roadmapexec/model"
)

type codedError struct{ code, message string }

func (err *codedError) Error() string { return err.code + ": " + err.message }
func (err *codedError) Code() string  { return err.code }

func ErrorCode(err error) string {
	var coded interface{ Code() string }
	if errors.As(err, &coded) {
		return coded.Code()
	}
	return ""
}

type Vector struct {
	RSSBytes       uint64
	PIDs           uint64
	FDUpperBound   uint64
	WorkspaceBytes uint64
}

type Profile struct {
	ID               string
	RSSBytes         uint64
	PIDs             uint64
	PerProcessNOFILE uint64
	FDUpperBound     uint64
	WorkspaceBytes   uint64
	WallSeconds      uint64
}

func (profile Profile) Vector() Vector {
	return Vector{profile.RSSBytes, profile.PIDs, profile.FDUpperBound, profile.WorkspaceBytes}
}

var exactProfiles = map[string]Profile{
	"standard":             {ID: "standard", RSSBytes: 8589934592, PIDs: 256, PerProcessNOFILE: 512, FDUpperBound: 131072, WorkspaceBytes: 17179869184, WallSeconds: 7200},
	"campaign":             {ID: "campaign", RSSBytes: 17179869184, PIDs: 512, PerProcessNOFILE: 1024, FDUpperBound: 524288, WorkspaceBytes: 68719476736, WallSeconds: 43200},
	"external-publication": {ID: "external-publication", RSSBytes: 8589934592, PIDs: 256, PerProcessNOFILE: 512, FDUpperBound: 131072, WorkspaceBytes: 17179869184, WallSeconds: 7200},
}

func Profiles() map[string]Profile {
	result := make(map[string]Profile, len(exactProfiles))
	for key, value := range exactProfiles {
		result[key] = value
	}
	return result
}

type Snapshot struct {
	BootID           string
	ControllerID     string
	CgroupIdentity   string
	QuotaIdentity    string
	Available        Vector
	CaptureMonotonic uint64
}

type Task struct {
	ID           string
	Barrier      uint64
	LaneRank     uint64
	Profile      Profile
	ConflictKeys []string
}

type Lease struct {
	Round                  uint64
	Snapshot               Snapshot
	Tasks                  []Task
	Reserved               Vector
	MaxWall                uint64
	LeaseNonce             string
	ReservationsCommitted  bool
	CapacitySnapshotSHA256 string
	IssuedMonotonicNS      uint64
	ExpiresMonotonicNS     uint64
	CgroupChildIDs         []string
	ProjectQuotaIDs        []string
}

type ResourceVectorReceipt struct {
	RSSBytes       model.SemanticU64 `json:"rss_bytes_u64"`
	PIDs           model.SemanticU64 `json:"pids_u64"`
	FDUpperBound   model.SemanticU64 `json:"fd_upper_bound_u64"`
	WorkspaceBytes model.SemanticU64 `json:"workspace_bytes_u64"`
}

type CapacityLeaseReceipt struct {
	Schema                   string                  `json:"schema"`
	Round                    model.SemanticU64       `json:"round_u64"`
	LeaseNonce               string                  `json:"lease_nonce"`
	BootID                   string                  `json:"boot_id"`
	ControllerIdentitySHA256 string                  `json:"controller_identity_sha256"`
	CapacitySnapshotSHA256   string                  `json:"capacity_snapshot_sha256"`
	SelectedTaskAttemptIDs   []string                `json:"selected_task_attempt_ids"`
	ReservedVector           ResourceVectorReceipt   `json:"reserved_vector"`
	PerTaskVectors           []ResourceVectorReceipt `json:"per_task_vectors"`
	IssuedMonotonicNS        model.SemanticU64       `json:"issued_monotonic_ns_u64"`
	ExpiresMonotonicNS       model.SemanticU64       `json:"expires_monotonic_ns_u64"`
	CgroupChildIDs           []string                `json:"cgroup_child_ids"`
	ProjectQuotaIDs          []string                `json:"project_quota_ids"`
}

type CleanupStatus struct {
	LiveProcesses     uint64
	LiveDescendants   uint64
	OpenDescriptors   uint64
	CgroupMembers     uint64
	QuotaReservations uint64
}

func CheckedFDUpperBound(pids, perProcess uint64) (uint64, error) {
	if pids == 0 || perProcess == 0 {
		return 0, &codedError{"FD_PER_PROCESS_LIMIT_INVALID", "pids and per-process limit must be positive"}
	}
	if pids > math.MaxUint64/perProcess {
		return 0, &codedError{"FD_UPPER_BOUND_OVERFLOW", "pids times per-process nofile overflows u64"}
	}
	return pids * perProcess, nil
}

func Pack(round uint64, snapshot Snapshot, ready []Task) (Lease, error) {
	if round == 0 || snapshot.BootID == "" || snapshot.ControllerID == "" || snapshot.CgroupIdentity == "" || snapshot.QuotaIdentity == "" {
		return Lease{}, &codedError{"CAPACITY_SNAPSHOT_INVALID", "round and boot-bound identities are required"}
	}
	tasks := append([]Task(nil), ready...)
	sort.Slice(tasks, func(i, j int) bool {
		if tasks[i].Barrier != tasks[j].Barrier {
			return tasks[i].Barrier < tasks[j].Barrier
		}
		if tasks[i].LaneRank != tasks[j].LaneRank {
			return tasks[i].LaneRank < tasks[j].LaneRank
		}
		return tasks[i].ID < tasks[j].ID
	})
	lease := Lease{Round: round, Snapshot: snapshot}
	conflicts := make(map[string]struct{})
	seenIDs := make(map[string]struct{})
	for _, task := range tasks {
		if len(lease.Tasks) == 4 {
			break
		}
		if task.ID == "" {
			continue
		}
		if _, exists := seenIDs[task.ID]; exists {
			return Lease{}, &codedError{"CAPACITY_SNAPSHOT_INVALID", "duplicate ready task ID"}
		}
		seenIDs[task.ID] = struct{}{}
		if err := validateProfile(task.Profile); err != nil {
			return Lease{}, err
		}
		blocked := false
		for _, key := range task.ConflictKeys {
			if _, exists := conflicts[key]; exists {
				blocked = true
				break
			}
		}
		if blocked {
			continue
		}
		next, err := addVector(lease.Reserved, task.Profile.Vector())
		if err != nil {
			return Lease{}, err
		}
		if !fits(next, snapshot.Available) {
			continue
		}
		lease.Reserved = next
		lease.Tasks = append(lease.Tasks, task)
		if task.Profile.WallSeconds > lease.MaxWall {
			lease.MaxWall = task.Profile.WallSeconds
		}
		for _, key := range task.ConflictKeys {
			conflicts[key] = struct{}{}
		}
	}
	if len(lease.Tasks) == 0 {
		return Lease{}, &codedError{"INSUFFICIENT_EXECUTION_CAPACITY", "no READY task fits the enforceable vector"}
	}
	return lease, nil
}

func (lease Lease) ValidateIdentity(current Snapshot) error {
	if lease.Snapshot.BootID != current.BootID {
		return &codedError{"BOOT_ID_MISMATCH", "boot identity changed"}
	}
	if lease.Snapshot.ControllerID != current.ControllerID {
		return &codedError{"CONTROLLER_IDENTITY_MISMATCH", "controller identity changed"}
	}
	if lease.Snapshot.CgroupIdentity != current.CgroupIdentity {
		return &codedError{"CGROUP_GENERATION_MISMATCH", "cgroup identity changed"}
	}
	if lease.Snapshot.QuotaIdentity != current.QuotaIdentity {
		return &codedError{"QUOTA_GENERATION_MISMATCH", "quota identity changed"}
	}
	return nil
}

func (lease *Lease) CommitReservations(cgroupIDs, quotaIDs []string, nonce, snapshotDigest string, issuedMonotonicNS uint64) error {
	if lease == nil || lease.ReservationsCommitted {
		return &codedError{"CAPACITY_RESERVATION_RACE", "lease is nil or already committed"}
	}
	if len(cgroupIDs) != len(lease.Tasks) || len(quotaIDs) != len(lease.Tasks) || !lowerHexSHA256(nonce) || !lowerHexSHA256(snapshotDigest) {
		return &codedError{"CAPACITY_RESERVATION_RACE", "reservation identities do not bind every selected task"}
	}
	if !uniqueNonempty(cgroupIDs) || !uniqueNonempty(quotaIDs) {
		return &codedError{"CAPACITY_RESERVATION_RACE", "reservation identities must be unique and nonempty"}
	}
	seconds, overflow := checkedAdd(lease.MaxWall, 600)
	if overflow || seconds > math.MaxUint64/1_000_000_000 || issuedMonotonicNS > math.MaxUint64-seconds*1_000_000_000 {
		return &codedError{"CAPACITY_VECTOR_OVERFLOW", "lease expiry overflows monotonic u64"}
	}
	lease.LeaseNonce = nonce
	lease.CapacitySnapshotSHA256 = snapshotDigest
	lease.IssuedMonotonicNS = issuedMonotonicNS
	lease.ExpiresMonotonicNS = issuedMonotonicNS + seconds*1_000_000_000
	lease.CgroupChildIDs = append([]string(nil), cgroupIDs...)
	lease.ProjectQuotaIDs = append([]string(nil), quotaIDs...)
	lease.ReservationsCommitted = true
	return nil
}

func (lease Lease) Receipt() (CapacityLeaseReceipt, error) {
	if !lease.ReservationsCommitted {
		return CapacityLeaseReceipt{}, &codedError{"CAPACITY_RESERVATION_RACE", "dispatch receipt requested before all reservations committed"}
	}
	receipt := CapacityLeaseReceipt{
		Schema: "tetra.v1.capacity-lease.v1", Round: model.SemanticU64(lease.Round), LeaseNonce: lease.LeaseNonce,
		BootID: lease.Snapshot.BootID, ControllerIdentitySHA256: lease.Snapshot.ControllerID, CapacitySnapshotSHA256: lease.CapacitySnapshotSHA256,
		ReservedVector: vectorReceipt(lease.Reserved), IssuedMonotonicNS: model.SemanticU64(lease.IssuedMonotonicNS), ExpiresMonotonicNS: model.SemanticU64(lease.ExpiresMonotonicNS),
		CgroupChildIDs: append([]string(nil), lease.CgroupChildIDs...), ProjectQuotaIDs: append([]string(nil), lease.ProjectQuotaIDs...),
	}
	for _, task := range lease.Tasks {
		receipt.SelectedTaskAttemptIDs = append(receipt.SelectedTaskAttemptIDs, task.ID)
		receipt.PerTaskVectors = append(receipt.PerTaskVectors, vectorReceipt(task.Profile.Vector()))
	}
	return receipt, nil
}

func AssertPriorRoundClosed(status CleanupStatus) error {
	if status.LiveProcesses != 0 || status.LiveDescendants != 0 || status.OpenDescriptors != 0 || status.CgroupMembers != 0 || status.QuotaReservations != 0 {
		return &codedError{"OLD_ROUND_STILL_LIVE", fmt.Sprintf("cleanup state is nonzero: %+v", status)}
	}
	return nil
}

func validateProfile(profile Profile) error {
	upper, err := CheckedFDUpperBound(profile.PIDs, profile.PerProcessNOFILE)
	if err != nil {
		return err
	}
	if upper != profile.FDUpperBound || profile.RSSBytes == 0 || profile.WorkspaceBytes == 0 || profile.WallSeconds == 0 {
		return &codedError{"FD_PROFILE_FIELD_AMBIGUOUS", "profile is incomplete or fd upper bound differs"}
	}
	return nil
}

func addVector(left, right Vector) (Vector, error) {
	values := [4][2]uint64{{left.RSSBytes, right.RSSBytes}, {left.PIDs, right.PIDs}, {left.FDUpperBound, right.FDUpperBound}, {left.WorkspaceBytes, right.WorkspaceBytes}}
	result := [4]uint64{}
	for index, pair := range values {
		if pair[0] > math.MaxUint64-pair[1] {
			return Vector{}, &codedError{"CAPACITY_VECTOR_OVERFLOW", "round capacity addition overflows u64"}
		}
		result[index] = pair[0] + pair[1]
	}
	return Vector{result[0], result[1], result[2], result[3]}, nil
}

func fits(used, available Vector) bool {
	return used.RSSBytes <= available.RSSBytes && used.PIDs <= available.PIDs && used.FDUpperBound <= available.FDUpperBound && used.WorkspaceBytes <= available.WorkspaceBytes
}

func vectorReceipt(vector Vector) ResourceVectorReceipt {
	return ResourceVectorReceipt{model.SemanticU64(vector.RSSBytes), model.SemanticU64(vector.PIDs), model.SemanticU64(vector.FDUpperBound), model.SemanticU64(vector.WorkspaceBytes)}
}

func lowerHexSHA256(value string) bool {
	if len(value) != 64 || strings.ToLower(value) != value {
		return false
	}
	for _, r := range value {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}

func uniqueNonempty(values []string) bool {
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		if value == "" {
			return false
		}
		if _, exists := seen[value]; exists {
			return false
		}
		seen[value] = struct{}{}
	}
	return true
}

func checkedAdd(left, right uint64) (uint64, bool) {
	if left > math.MaxUint64-right {
		return 0, true
	}
	return left + right, false
}
