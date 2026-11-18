package execkernel

import (
	"tetra_language/compiler/internal/asyncauthorityabi"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	TaskTerminalJoinV3Symbol        = runtimeabi.TaskTerminalJoinV3Symbol
	TaskTerminalFrozenGetV3Symbol   = runtimeabi.TaskTerminalFrozenGetV3Symbol
	TaskTerminalFrozenRecordBytesV3 = runtimeabi.TaskTerminalFrozenRecordBytesV3
	taskTerminalJoinStateBytesV3    = 2_624
	taskTerminalJoinRecordOffsetV3  = 64
	taskTerminalJoinCensusOffsetV3  = taskTerminalJoinRecordOffsetV3 +
		runtimeabi.TaskTerminalFrozenCensusOffsetV3
	taskTerminalJoinConstructOffsetV3 = taskTerminalJoinRecordOffsetV3 +
		runtimeabi.TaskTerminalFrozenConstructV3
	taskTerminalJoinProducerOffsetV3 = taskTerminalJoinRecordOffsetV3 +
		runtimeabi.TaskTerminalFrozenProducerOffsetV3
)

// These names are the operation-bound native ABI published by package A's
// immutable interface receipt. The closed join construction lives in the leaf
// asyncauthorityabi package; these values let package tests check its bytes
// against an independent copy of the private layout.
const (
	taskOwnerFinalizeV3       = "__tetra_task_owner_retained_finalize_v3"
	taskOwnerLeaseClaimV3     = "__tetra_task_owner_lease_claim_v3"
	taskOwnerScopeDrainV3     = "__tetra_task_owner_scope_drain_v3"
	taskOwnerWorkerJoinV3     = "__tetra_task_owner_worker_join_v3"
	taskOwnerDomainCloseV3    = "__tetra_task_owner_domain_close_v3"
	taskOwnerCensusGetV3      = "__tetra_task_owner_census_get_v3"
	taskOwnerConstructionV3   = "__tetra_task_owner_construction_get_v3"
	taskOwnerLeaseReleaseV3   = "__tetra_task_owner_lease_release_v3"
	taskTerminalProducerV4    = runtimeabi.TaskTerminalProducerV4Symbol
	taskTerminalProducerGetV4 = runtimeabi.TaskTerminalProducerFrozenGetV4Symbol
	taskTerminalOperationMask = runtimeabi.TaskTerminalNativeOperationMaskV3
)

const (
	taskTerminalPhaseVirginV3 = iota
	taskTerminalPhaseFinalizedV3
	taskTerminalPhaseDrainedV3
	taskTerminalPhaseChildrenTerminalV3
	taskTerminalPhaseWorkerJoinedV3
	taskTerminalPhaseDomainClosedV3
	taskTerminalPhaseCensusFrozenV3
	taskTerminalPhaseFrozenV3
)

// BuildTaskTerminalJoinObjectV3 emits the retained, no-argument native join
// from the leaf construction package. It is unselected and grants no
// final-image or source admission.
func BuildTaskTerminalJoinObjectV3() (*tobj.Object, error) {
	return asyncauthorityabi.BuildTaskTerminalJoinObjectV3()
}

// ValidateTaskTerminalJoinObjectV3 replays the complete source construction.
// Final placement, target bytes, and A's provider object remain C's proof.
func ValidateTaskTerminalJoinObjectV3(candidate *tobj.Object) error {
	return asyncauthorityabi.ValidateTaskTerminalJoinObjectV3(candidate)
}
