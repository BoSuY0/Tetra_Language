package loweringevidence

import "tetra_language/compiler/internal/allocplan"

type Evidence struct {
	Allocations               []Allocation                               `json:"allocations,omitempty"`
	CollectionFieldCleanupsV1 []allocplan.CollectionFieldCleanupLocalsV1 `json:"-"`
	FlatOptionalCapturesV4    []allocplan.FlatOptionalCaptureLocalsV4    `json:"-"`
	// line-length: ignore-next-line
	GuardedConsumePhysicalV2 []allocplan.GuardedConsumePhysicalV2 `json:"guarded_consume_physical_v2,omitempty"`
	// line-length: ignore-next-line
	GuardedConsumeViewPhysicalV3 []allocplan.GuardedConsumeViewPhysicalV3 `json:"guarded_consume_view_physical_v3,omitempty"`
	// line-length: ignore-next-line
	LoopCurrentOwnerPhysicalV1 []allocplan.LoopCurrentOwnerPhysicalV1 `json:"loop_current_owner_physical_v1,omitempty"`
}

type Allocation struct {
	Function         string                 `json:"function"`
	AllocationID     string                 `json:"allocation_id"`
	ValueID          string                 `json:"value_id,omitempty"`
	PlannedStorage   allocplan.StorageClass `json:"planned_storage"`
	ActualStorage    allocplan.StorageClass `json:"actual_storage"`
	ArtifactID       string                 `json:"artifact_id"`
	DecisionCode     string                 `json:"decision_code"`
	Reason           string                 `json:"reason,omitempty"`
	SourceFactIDs    []string               `json:"source_fact_ids,omitempty"`
	ProofIDs         []string               `json:"proof_ids,omitempty"`
	PlanDigest       string                 `json:"plan_digest,omitempty"`
	FirstInstruction int                    `json:"first_instruction"`
	LastInstruction  int                    `json:"last_instruction"`
}
