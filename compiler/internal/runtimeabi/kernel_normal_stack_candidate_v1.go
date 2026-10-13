package runtimeabi

import "fmt"

// This private candidate describes only the mandatory reactor's normal stack.
// It is not a Memory public allocation, a Kernel domain, or launch authority.
const (
	KernelNormalStackCandidatePageBytesV1   uint64 = 4096
	KernelNormalStackCandidateUsableBytesV1 uint64 = KernelAuxStackBytesV1
	KernelNormalStackCandidateGuardBytesV1  uint64 = 2 * KernelNormalStackCandidatePageBytesV1
	KernelNormalStackCandidateExtentV1      uint64 = KernelNormalStackCandidateUsableBytesV1 +
		KernelNormalStackCandidateGuardBytesV1
	KernelNormalStackCandidateLeaseBytesV1  = 64
	KernelNormalStackCandidateLedgerBytesV1 = 128
	KernelNormalStackCandidateDataBytesV1   = KernelNormalStackCandidateLedgerBytesV1 +
		KernelNormalStackCandidateLeaseBytesV1
	KernelNormalStackCandidateGovernorBytesV1 = 64
	KernelNormalStackCandidateReactorRowV1    = WorkerShadowReactorRowV1
)

const (
	KernelNormalStackCandidateMapBaseOffsetV1    = 0
	KernelNormalStackCandidateMapExtentOffsetV1  = 8
	KernelNormalStackCandidateUsableOffsetV1     = 16
	KernelNormalStackCandidateUsableSizeOffsetV1 = 24
	KernelNormalStackCandidateGenerationOffsetV1 = 32
	KernelNormalStackCandidateRowOffsetV1        = 40
	KernelNormalStackCandidateTokenOffsetV1      = 48
	KernelNormalStackCandidateReservedOffsetV1   = 56
)

const (
	KernelNormalStackCandidateStateEmptyV1   uint64 = 0
	KernelNormalStackCandidateStateLiveV1    uint64 = 1
	KernelNormalStackCandidateStateRetiredV1 uint64 = 2
)

const (
	KernelNormalStackCandidateCreateSymbolV1   = "__memrt_kernel_normal_stack_create_candidate_v1"
	KernelNormalStackCandidateAbortSymbolV1    = "__memrt_kernel_normal_stack_abort_candidate_v1"
	KernelNormalStackCandidateReclaimSymbolV1  = "__memrt_kernel_normal_stack_reclaim_candidate_v1"
	KernelNormalStackCandidateRootSlotSymbolV1 = "__rtm_kernel_normal_stack_root_slot_candidate_v1"
	KernelNormalStackCandidateOutputSymbolV1   = "__memrt_kernel_normal_stack_output_" +
		"candidate_v1"
	KernelNormalStackCandidateGovernorReserveSymbolV1 = "__kernel_normal_stack_governor_reserve_" +
		"candidate_v1"
	KernelNormalStackCandidateGovernorReleaseSymbolV1 = "__kernel_normal_stack_governor_release_" +
		"candidate_v1"
	KernelNormalStackCandidateStageCreateSymbolV1 = "__kernel_normal_stack_stage_create_candidate_v1"
	KernelNormalStackCandidateStageAbortSymbolV1  = "__kernel_normal_stack_stage_abort_candidate_v1"
)

// KernelNormalStackCandidateLeaseV1 is an observation record. Its token is a
// lookup key in private protected state, never independent release authority.
type KernelNormalStackCandidateLeaseV1 struct {
	MappingBase          uint64
	MappingExtent        uint64
	UsableBase           uint64
	UsableBytes          uint64
	ActivationGeneration uint64
	ShadowRow            uint64
	Token                uint64
	ReservedZero         uint64
}

func ValidateKernelNormalStackCandidateLeaseV1(lease KernelNormalStackCandidateLeaseV1) error {
	if lease.MappingBase == 0 || lease.MappingBase%KernelNormalStackCandidatePageBytesV1 != 0 ||
		lease.MappingExtent != KernelNormalStackCandidateExtentV1 ||
		lease.MappingBase > ^uint64(0)-KernelNormalStackCandidateExtentV1 ||
		lease.UsableBase != lease.MappingBase+KernelNormalStackCandidatePageBytesV1 ||
		lease.UsableBytes != KernelNormalStackCandidateUsableBytesV1 ||
		lease.ActivationGeneration == 0 ||
		lease.ShadowRow != KernelNormalStackCandidateReactorRowV1 ||
		lease.Token == 0 || lease.ReservedZero != 0 {
		return fmt.Errorf("kernel normal-stack candidate lease geometry or identity mismatch")
	}
	return nil
}
