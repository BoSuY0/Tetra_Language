package runtimeabi

import (
	"encoding/hex"
	"fmt"
	"sync"
	"sync/atomic"
)

const (
	ExecutionKernelABIVersionV1 = 1

	ExecutionKernelProviderSHA256V1         = "e2d69892a1f9e6142e5de7ae5329fc8c36f8cdb312a0c26ca9a457efed97d6c2"
	ExecutionKernelNativeIOProviderSHA256V1 = "651f2055478dd0bf365a886b299b4a914260eb64284daa7ecf7b73f363fc7008"
	ExecutionKernelDispatchConsumerSHA256V1 = "6df70829c0427e4458e64a671d4f251b05692d3b9a7eb7116a6ae78604093edc"
	ExecutionKernelLayoutSHA256V1           = "6353d7d351ad72e2d3c3311867f9fa66576feb880d777c402aa116b155a91aa2"
	ExecutionKernelPhysicalABISHA256V1      = "2c7a565cd2efc4fd7989767fd456af2337f784bac03204f508826162eb5f9e71"
	ExecutionKernelCombinedSHA256V1         = "605110d7ae26d41787b439bdd8df62e41d66cc9df482970a61139d20758fecfa"
	ActivationDescriptorContractSHA256V1    = "2e106eb6312326d155f77a8b6521c913c2db4c50cc7ab745447c078a85bc8141"

	ExecCapabilitiesBytesV1 = 160
	ExecCapabilitiesAlignV1 = 16
	ExecConfigBytesV1       = 64
	ExecConfigAlignV1       = 16
	ExecDomainConfigBytesV1 = 80
	ExecDomainConfigAlignV1 = 16
	ExecJobHeaderBytesV1    = 96
	ExecJobHeaderAlignV1    = 16
	ExecResultBytesV1       = 64
	ExecResultAlignV1       = 16
	WorkerBindingBytesV1    = 192
	WorkerBindingAlignV1    = 64
	WorkerLocalBytesV1      = 192
	WorkerLocalAlignV1      = 64
	KernelTicketSlotBytesV1 = 192
	KernelTicketSlotAlignV1 = 64

	KernelRuntimeGlobalHeaderBytesV1       = 192
	KernelRuntimeGlobalReactorArenaBytesV1 = ReactorCapacityV1 *
		(KernelReactorDescriptorBytesV1 + KernelReactorCompletionBytesV1)
	KernelRuntimeGlobalBlockingArenaBytesV1 = BlockingQueueCapacityV1 *
		(KernelBlockingDescriptorBytesV1 + KernelBlockingCompletionBytesV1)
	KernelRuntimeGlobalWorkerBindingArenaOffsetV1 = KernelRuntimeGlobalHeaderBytesV1 +
		KernelRuntimeGlobalReactorArenaBytesV1 + KernelRuntimeGlobalBlockingArenaBytesV1
	KernelRuntimeGlobalWorkerBindingArenaBytesV1 = MaximumCPUWorkersV1 * WorkerBindingBytesV1
	KernelRuntimeGlobalWorkerLocalArenaOffsetV1  = KernelRuntimeGlobalWorkerBindingArenaOffsetV1 +
		KernelRuntimeGlobalWorkerBindingArenaBytesV1
	KernelRuntimeGlobalWorkerLocalArenaBytesV1 = MaximumCPUWorkersV1 * WorkerLocalBytesV1
	KernelRuntimeGlobalBytesV1                 = KernelRuntimeGlobalWorkerLocalArenaOffsetV1 +
		KernelRuntimeGlobalWorkerLocalArenaBytesV1

	MaximumCPUWorkersV1        = 64
	MaximumDomainsV1           = 16
	MaximumTicketsV1           = 8192
	MaximumSurfaceLanesV1      = 4
	MaximumBlockingWorkersV1   = 4
	MaximumReactorsV1          = 1
	MaximumNewKernelClonesV1   = 68
	ActivationTicketCapacityV1 = 4096
	BatchTicketCapacityV1      = 4096
	BlockingQueueCapacityV1    = 256
	ReactorCapacityV1          = 32768
	ActorDequeCapacityV1       = 1024
	ActorInjectionCapacityV1   = 4096
	ActivationTerminalFirstV1  = uint32(0xffe00000)
	BlockingIORootGenerationV1 = uint64(1)
	BlockingIODomainFlagsV1    = uint32(0x7)
	BlockingIOResourceBudgetV1 = uint64(268435456)
)

type ExecCapabilityFlagV1 uint64

const (
	ExecCapabilitySurfaceV1 ExecCapabilityFlagV1 = 1 << iota
	ExecCapabilityActorV1
	ExecCapabilityBlockingIOV1
	ExecCapabilityReactorV1
	ExecCapabilityMemrtCompanionV1
)

const execCapabilityKnownMaskV1 = ExecCapabilitySurfaceV1 |
	ExecCapabilityActorV1 |
	ExecCapabilityBlockingIOV1 |
	ExecCapabilityReactorV1 |
	ExecCapabilityMemrtCompanionV1

type ExecDomainFlagV1 uint32

const (
	ExecDomainSurfaceV1 ExecDomainFlagV1 = 1 << iota
	ExecDomainActorV1
	ExecDomainBlockingIOV1
)

const execDomainKnownMaskV1 = ExecDomainSurfaceV1 | ExecDomainActorV1 | ExecDomainBlockingIOV1

type ExecDomainKindV1 uint32

const (
	ExecDomainKindSurfaceV1 ExecDomainKindV1 = iota + 1
	ExecDomainKindActorV1
	ExecDomainKindBlockingIOV1
)

type ExecStatusV1 int32

const (
	ExecStatusOKV1 ExecStatusV1 = iota
	ExecStatusInvalidArgumentV1
	ExecStatusInvalidStateV1
	ExecStatusStaleHandleV1
	ExecStatusResourceExhaustedV1
	ExecStatusCanceledV1
	ExecStatusDeadlineExceededV1
	ExecStatusDomainClosedV1
	ExecStatusWorkerFailedV1
	ExecStatusOSErrorV1
	ExecStatusABIMismatchV1
	ExecStatusCorruptV1
	ExecStatusUnsupportedV1
	ExecStatusBusyV1
)

type CancelReasonV1 uint32

const (
	CancelReasonUserV1 CancelReasonV1 = iota + 1
	CancelReasonDomainCloseV1
	CancelReasonShutdownV1
	CancelReasonDeadlineV1
)

type TicketKindV1 uint16

const (
	TicketKindActivationV1 TicketKindV1 = iota + 1
	TicketKindBatchV1
)

type ActivationTicketStateV1 uint16

const (
	ActivationTicketUnboundV1 ActivationTicketStateV1 = iota
	ActivationTicketDormantV1
	ActivationTicketReservingV1
	ActivationTicketPublishedV1
	ActivationTicketClaimedV1
	ActivationTicketRetiredV1
	ActivationTicketBindingV1
	ActivationTicketUnbindingV1
)

func (state ActivationTicketStateV1) ticketStateV1() uint16 { return uint16(state) }

type BatchTicketStateV1 uint16

const (
	BatchTicketFreeV1 BatchTicketStateV1 = iota + 16
	BatchTicketPreparedV1
	BatchTicketPublishedV1
	BatchTicketRunningV1
	BatchTicketCompletingV1
	BatchTicketCompletedV1
	BatchTicketCancelRequestedV1
	BatchTicketCanceledV1
	BatchTicketRetiredV1
)

func (state BatchTicketStateV1) ticketStateV1() uint16 { return uint16(state) }

type WorkerKindV1 uint32

const (
	WorkerKindMainCPUV1 WorkerKindV1 = iota + 1
	WorkerKindHelperCPUV1
)

type WorkerBindingStateV1 uint32

const (
	WorkerBindingFreeV1 WorkerBindingStateV1 = iota
	WorkerBindingReservedV1
	WorkerBindingMemrtPreparedV1
	WorkerBindingActiveUnpublishedV1
	WorkerBindingReadyV1
	WorkerBindingQuiescingV1
	WorkerBindingDetachedV1
	WorkerBindingJoinedV1
	WorkerBindingRevokedV1
)

type WorkerLocalStateFlagV1 uint32

const (
	WorkerLocalParkingV1 WorkerLocalStateFlagV1 = 1 << iota
	WorkerLocalMaintenanceDueV1
	WorkerLocalShutdownV1
)

const workerLocalKnownStateMaskV1 = WorkerLocalParkingV1 |
	WorkerLocalMaintenanceDueV1 |
	WorkerLocalShutdownV1

type WorkerHandoffActionV1 uint32

const (
	WorkerHandoffWaitV1 WorkerHandoffActionV1 = iota + 1
	WorkerHandoffRescheduleV1
	WorkerHandoffTerminateV1
	WorkerHandoffTaskCompleteV1
)

// ExecCapabilitiesV1 is the exact little-endian logical ABI record. The native
// object writes the same field sequence from immutable RData.
type ExecCapabilitiesV1 struct {
	ABIVersion               uint32
	StructBytes              uint32
	KernelProviderDigest     [32]byte
	DispatchConsumerDigest   [32]byte
	MaxCPUWorkers            uint32
	MaxDomains               uint32
	MaxTickets               uint32
	MaxSurfaceLanes          uint32
	MaxBlockingWorkers       uint32
	MaxReactors              uint32
	WorkerBindingBytes       uint32
	WorkerLocalBytes         uint32
	CapabilityFlags          uint64
	LayoutDigest             [32]byte
	TicketSlotBytes          uint32
	ActivationTicketCapacity uint32
	BatchTicketCapacity      uint32
	ReservedZero             uint32
}

type ExecConfigV1 struct {
	ABIVersion             uint32
	StructBytes            uint32
	ConfiguredCPUCap       uint32
	EnabledDomainFlags     uint32
	TicketCapacity         uint32
	BlockingQueueCapacity  uint32
	ReactorCapacity        uint32
	ActorDequeCapacity     uint32
	ActorInjectionCapacity uint32
	SurfaceLaneCapacity    uint32
	ReservedZero           [24]byte
}

type ExecDomainConfigV1 struct {
	ABIVersion      uint32
	StructBytes     uint32
	Kind            uint32
	Flags           uint32
	MaxInflight     uint32
	LaneLimit       uint32
	ResourceBudget  uint64
	OwnerGeneration uint64
	ContractDigest  [32]byte
	ReservedZero    [8]byte
}

type ExecJobHeaderV1 struct {
	ABIVersion               uint32
	HeaderBytes              uint32
	EntryID                  uint32
	Flags                    uint32
	DomainHandle             uint64
	DescriptorGeneration     uint64
	DescriptorContractDigest [32]byte
	PayloadPtr               uint64
	PayloadBytes             uint64
	ResultPtr                uint64
	LaneCount                uint32
	ReservedZero             uint32
}

type ExecResultV1 struct {
	ABIVersion           uint32
	StructBytes          uint32
	Status               int32
	Detail               uint32
	FirstErrorLane       uint32
	CompletedLanes       uint32
	SubmittedLanes       uint32
	CanceledLanes        uint32
	TicketHandle         uint64
	DescriptorGeneration uint64
	ReservedZero         [16]byte
}

type WorkerBindingV1 struct {
	ABIVersion                uint32
	StructBytes               uint32
	State                     atomic.Uint32
	Kind                      uint32
	LifecycleFlags            uint64
	PhysicalID                uint64
	KernelHandle              uint64
	MemrtTLSBase              uint64
	AllocatorShard            uint64
	WorkerLocalPtr            uint64
	DefaultDomain             uint64
	ExplicitDomainPolicy      uint64
	MemoryV2FullDigest        [32]byte
	MaintenanceProviderDigest [32]byte
	KernelContractDigest      [32]byte
	MemrtRouteHandle          uint64
	ReservedZero              [8]byte
}

type WorkerLocalV1 struct {
	Self                    uint64
	RuntimeGlobal           uint64
	BindingPtr              uint64
	PhysicalID              uint64
	SchedulerRSP            uint64
	CurrentActor            uint64
	LocalQueue              uint64
	AllocatorShard          uint64
	ParkEpoch               atomic.Uint64
	StateFlags              atomic.Uint32
	ABIVersion              uint32
	StructBytes             uint32
	ReservedZero0           uint32
	DefaultDomain           uint64
	ScratchBase             uint64
	ScratchBytes            uint64
	HandoffActor            uint64
	HandoffLifecycleWord    uint64
	HandoffAction           uint32
	ReservedZero1           uint32
	HandoffEpoch            atomic.Uint64
	HandoffPayloadPtr       uint64
	HandoffPayloadBytes     uint64
	HandoffCompletionWord   uint64
	RemotePublisherRoute    uint64
	ShadowContextPtr        uint64
	ShadowContextGeneration uint64
}

type RuntimeWakeStateV1 struct {
	ParkingMask        atomic.Uint64
	ShutdownGeneration atomic.Uint64
}

type KernelTicketSlotV1 struct {
	Control                  atomic.Uint64
	Flags                    atomic.Uint32
	ReservedZero0            uint32
	DomainHandle             uint64
	OwnerGeneration          uint64
	DescriptorContractDigest [32]byte
	DescriptorStorage        [96]byte
	ResultEpoch              atomic.Uint64
	CancelWord               atomic.Uint64
	ReservedZero2            [16]byte
}

type ticketStateCodeV1 interface {
	ticketStateV1() uint16
}

func PackKernelTicketControlV1(
	kind TicketKindV1,
	state ticketStateCodeV1,
	generation uint32,
) (uint64, bool) {
	if generation == 0 || state == nil {
		return 0, false
	}
	code := state.ticketStateV1()
	switch kind {
	case TicketKindActivationV1:
		if code > uint16(ActivationTicketUnbindingV1) {
			return 0, false
		}
	case TicketKindBatchV1:
		if code < uint16(BatchTicketFreeV1) || code > uint16(BatchTicketRetiredV1) {
			return 0, false
		}
	default:
		return 0, false
	}
	return uint64(generation)<<32 | uint64(code)<<16 | uint64(kind), true
}

func UnpackKernelTicketControlV1(word uint64) (
	TicketKindV1,
	uint16,
	uint32,
	bool,
) {
	kind := TicketKindV1(word & 0xffff)
	state := uint16(word >> 16)
	generation := uint32(word >> 32)
	if generation == 0 {
		return 0, 0, 0, false
	}
	switch kind {
	case TicketKindActivationV1:
		if state > uint16(ActivationTicketUnbindingV1) {
			return 0, 0, 0, false
		}
	case TicketKindBatchV1:
		if state < uint16(BatchTicketFreeV1) || state > uint16(BatchTicketRetiredV1) {
			return 0, 0, 0, false
		}
	default:
		return 0, 0, 0, false
	}
	return kind, state, generation, true
}

func ValidKernelTicketControlTransitionV1(from, to uint64) bool {
	fromKind, fromState, fromGeneration, fromOK := UnpackKernelTicketControlV1(from)
	toKind, toState, toGeneration, toOK := UnpackKernelTicketControlV1(to)
	if !fromOK || !toOK || fromKind != toKind {
		return false
	}
	same := fromGeneration == toGeneration
	next := fromGeneration != ^uint32(0) && toGeneration == fromGeneration+1
	if fromKind == TicketKindActivationV1 {
		switch ActivationTicketStateV1(fromState) {
		case ActivationTicketUnboundV1:
			return same && ActivationTicketStateV1(toState) == ActivationTicketBindingV1
		case ActivationTicketBindingV1:
			return same && ActivationTicketStateV1(toState) == ActivationTicketDormantV1
		case ActivationTicketDormantV1:
			return same && (ActivationTicketStateV1(toState) == ActivationTicketReservingV1 ||
				ActivationTicketStateV1(toState) == ActivationTicketUnbindingV1)
		case ActivationTicketReservingV1:
			return (same && ActivationTicketStateV1(toState) == ActivationTicketPublishedV1) ||
				(next && ActivationTicketStateV1(toState) == ActivationTicketDormantV1)
		case ActivationTicketPublishedV1:
			return same && ActivationTicketStateV1(toState) == ActivationTicketClaimedV1
		case ActivationTicketClaimedV1:
			return (next && ActivationTicketStateV1(toState) == ActivationTicketDormantV1) ||
				(same && ActivationTicketStateV1(toState) == ActivationTicketRetiredV1)
		case ActivationTicketUnbindingV1:
			return (next && ActivationTicketStateV1(toState) == ActivationTicketUnboundV1) ||
				(same && ActivationTicketStateV1(toState) == ActivationTicketRetiredV1)
		default:
			return false
		}
	}
	switch BatchTicketStateV1(fromState) {
	case BatchTicketFreeV1:
		return same && BatchTicketStateV1(toState) == BatchTicketPreparedV1
	case BatchTicketPreparedV1:
		return same && (BatchTicketStateV1(toState) == BatchTicketPublishedV1 ||
			BatchTicketStateV1(toState) == BatchTicketCanceledV1)
	case BatchTicketPublishedV1:
		return same && (BatchTicketStateV1(toState) == BatchTicketRunningV1 ||
			BatchTicketStateV1(toState) == BatchTicketCanceledV1)
	case BatchTicketRunningV1:
		return same && (BatchTicketStateV1(toState) == BatchTicketCompletingV1 ||
			BatchTicketStateV1(toState) == BatchTicketCancelRequestedV1)
	case BatchTicketCancelRequestedV1:
		return same && BatchTicketStateV1(toState) == BatchTicketCompletingV1
	case BatchTicketCompletingV1:
		return same && (BatchTicketStateV1(toState) == BatchTicketCompletedV1 ||
			BatchTicketStateV1(toState) == BatchTicketCanceledV1)
	case BatchTicketCompletedV1, BatchTicketCanceledV1:
		return (next && BatchTicketStateV1(toState) == BatchTicketFreeV1) ||
			(same && BatchTicketStateV1(toState) == BatchTicketRetiredV1)
	default:
		return false
	}
}

func EncodeKernelHandleV1(generation, slotPlusOne uint32) uint64 {
	if generation == 0 || slotPlusOne == 0 {
		return 0
	}
	return uint64(generation)<<32 | uint64(slotPlusOne)
}

func DecodeKernelHandleV1(handle uint64) (generation, slotPlusOne uint32, ok bool) {
	generation = uint32(handle >> 32)
	slotPlusOne = uint32(handle)
	return generation, slotPlusOne, generation != 0 && slotPlusOne != 0
}

func ActivationDescriptorDigestBytesV1() [32]byte {
	return mustExecutionKernelDigestV1(ActivationDescriptorContractSHA256V1)
}

func ExecutionKernelCombinedDigestBytesV1() [32]byte {
	return mustExecutionKernelDigestV1(ExecutionKernelCombinedSHA256V1)
}

func ExecutionKernelLayoutDigestBytesV1() [32]byte {
	return mustExecutionKernelDigestV1(ExecutionKernelLayoutSHA256V1)
}

func DefaultExecCapabilitiesV1(flags ExecCapabilityFlagV1) (ExecCapabilitiesV1, error) {
	if flags&^execCapabilityKnownMaskV1 != 0 || flags&ExecCapabilityReactorV1 == 0 {
		return ExecCapabilitiesV1{}, fmt.Errorf(
			"EXECKERNEL1001 invalid capability flags %#x",
			flags,
		)
	}
	return ExecCapabilitiesV1{
		ABIVersion:           ExecutionKernelABIVersionV1,
		StructBytes:          ExecCapabilitiesBytesV1,
		KernelProviderDigest: mustExecutionKernelDigestV1(ExecutionKernelProviderSHA256V1),
		DispatchConsumerDigest: mustExecutionKernelDigestV1(
			ExecutionKernelDispatchConsumerSHA256V1,
		),
		MaxCPUWorkers:            MaximumCPUWorkersV1,
		MaxDomains:               MaximumDomainsV1,
		MaxTickets:               MaximumTicketsV1,
		MaxSurfaceLanes:          MaximumSurfaceLanesV1,
		MaxBlockingWorkers:       MaximumBlockingWorkersV1,
		MaxReactors:              MaximumReactorsV1,
		WorkerBindingBytes:       WorkerBindingBytesV1,
		WorkerLocalBytes:         WorkerLocalBytesV1,
		CapabilityFlags:          uint64(flags),
		LayoutDigest:             mustExecutionKernelDigestV1(ExecutionKernelLayoutSHA256V1),
		TicketSlotBytes:          KernelTicketSlotBytesV1,
		ActivationTicketCapacity: ActivationTicketCapacityV1,
		BatchTicketCapacity:      BatchTicketCapacityV1,
	}, nil
}

func DefaultExecConfigV1(cpuCap uint32, domains ExecDomainFlagV1) ExecConfigV1 {
	return ExecConfigV1{
		ABIVersion:             ExecutionKernelABIVersionV1,
		StructBytes:            ExecConfigBytesV1,
		ConfiguredCPUCap:       cpuCap,
		EnabledDomainFlags:     uint32(domains),
		TicketCapacity:         MaximumTicketsV1,
		BlockingQueueCapacity:  BlockingQueueCapacityV1,
		ReactorCapacity:        ReactorCapacityV1,
		ActorDequeCapacity:     ActorDequeCapacityV1,
		ActorInjectionCapacity: ActorInjectionCapacityV1,
		SurfaceLaneCapacity:    MaximumSurfaceLanesV1,
	}
}

func ValidateExecConfigV1(config ExecConfigV1) error {
	if config.ABIVersion != ExecutionKernelABIVersionV1 || config.StructBytes != ExecConfigBytesV1 {
		return fmt.Errorf("EXECKERNEL1002 config ABI header mismatch")
	}
	if config.ConfiguredCPUCap == 0 || config.ConfiguredCPUCap > MaximumCPUWorkersV1 {
		return fmt.Errorf(
			"EXECKERNEL1003 configured CPU cap %d is outside 1..64",
			config.ConfiguredCPUCap,
		)
	}
	if ExecDomainFlagV1(config.EnabledDomainFlags)&^execDomainKnownMaskV1 != 0 {
		return fmt.Errorf("EXECKERNEL1004 unknown enabled domain flag")
	}
	if config.TicketCapacity != MaximumTicketsV1 ||
		config.BlockingQueueCapacity != BlockingQueueCapacityV1 ||
		config.ReactorCapacity != ReactorCapacityV1 ||
		config.ActorDequeCapacity != ActorDequeCapacityV1 ||
		config.ActorInjectionCapacity != ActorInjectionCapacityV1 ||
		config.SurfaceLaneCapacity != MaximumSurfaceLanesV1 {
		return fmt.Errorf("EXECKERNEL1005 release capacity substitution")
	}
	for _, value := range config.ReservedZero {
		if value != 0 {
			return fmt.Errorf("EXECKERNEL1006 config reserved byte is nonzero")
		}
	}
	return nil
}

func DefaultBlockingExecDomainConfigV1(ownerGeneration uint64) ExecDomainConfigV1 {
	return ExecDomainConfigV1{
		ABIVersion:      ExecutionKernelABIVersionV1,
		StructBytes:     ExecDomainConfigBytesV1,
		Kind:            uint32(ExecDomainKindBlockingIOV1),
		Flags:           BlockingIODomainFlagsV1,
		MaxInflight:     BlockingQueueCapacityV1,
		LaneLimit:       MaximumBlockingWorkersV1,
		ResourceBudget:  BlockingIOResourceBudgetV1,
		OwnerGeneration: ownerGeneration,
		ContractDigest:  KernelBlockingContractDigestBytesV1(),
	}
}

func ValidateExecDomainConfigV1(
	kind ExecDomainKindV1,
	config ExecDomainConfigV1,
	expectedOwnerGeneration uint64,
) error {
	if kind < ExecDomainKindSurfaceV1 || kind > ExecDomainKindBlockingIOV1 ||
		config.ABIVersion != ExecutionKernelABIVersionV1 ||
		config.StructBytes != ExecDomainConfigBytesV1 ||
		config.Kind != uint32(kind) {
		return fmt.Errorf("EXECKERNEL1044 domain ABI or kind mismatch")
	}
	if kind != ExecDomainKindBlockingIOV1 {
		return fmt.Errorf("EXECKERNEL1045 V1-041 cannot open Surface or Actor domains")
	}
	if config.Flags != BlockingIODomainFlagsV1 ||
		config.MaxInflight != BlockingQueueCapacityV1 ||
		config.LaneLimit != MaximumBlockingWorkersV1 ||
		config.ResourceBudget != BlockingIOResourceBudgetV1 ||
		config.OwnerGeneration == 0 ||
		config.OwnerGeneration != expectedOwnerGeneration ||
		config.ContractDigest != KernelBlockingContractDigestBytesV1() {
		return fmt.Errorf("EXECKERNEL1046 Blocking I/O domain profile or root authority mismatch")
	}
	for _, value := range config.ReservedZero {
		if value != 0 {
			return fmt.Errorf("EXECKERNEL1047 domain reserved byte is nonzero")
		}
	}
	return nil
}

func ValidateExecJobHeaderV1(header ExecJobHeaderV1) error {
	if header.ABIVersion != ExecutionKernelABIVersionV1 ||
		header.HeaderBytes != ExecJobHeaderBytesV1 {
		return fmt.Errorf("EXECKERNEL1007 job header ABI mismatch")
	}
	if header.Flags != 0 || header.ReservedZero != 0 {
		return fmt.Errorf("EXECKERNEL1008 job flags or reserved field is nonzero")
	}
	if _, _, ok := DecodeKernelHandleV1(header.DomainHandle); !ok {
		return fmt.Errorf("EXECKERNEL1009 invalid domain handle")
	}
	if header.DescriptorGeneration == 0 || header.DescriptorContractDigest == ([32]byte{}) {
		return fmt.Errorf("EXECKERNEL1010 invalid descriptor identity")
	}
	if header.EntryID == 0 || (header.EntryID > 0x0fff &&
		(header.EntryID < 0x1000 || header.EntryID > 0x1fff)) {
		return fmt.Errorf("EXECKERNEL1011 entry ID is reserved")
	}
	if header.LaneCount == 0 || header.LaneCount > MaximumSurfaceLanesV1 {
		return fmt.Errorf("EXECKERNEL1012 invalid lane count")
	}
	if header.PayloadBytes != 0 && header.PayloadPtr == 0 {
		return fmt.Errorf("EXECKERNEL1013 payload range is incomplete")
	}
	return nil
}

func ValidateExecResultV1(result ExecResultV1) error {
	if result.ABIVersion != ExecutionKernelABIVersionV1 || result.StructBytes != ExecResultBytesV1 {
		return fmt.Errorf("EXECKERNEL1014 result ABI mismatch")
	}
	if result.Status < int32(ExecStatusOKV1) || result.Status > int32(ExecStatusBusyV1) {
		return fmt.Errorf("EXECKERNEL1015 unknown result status")
	}
	if (ExecStatusV1(result.Status) == ExecStatusOSErrorV1) != (result.Detail != 0) {
		return fmt.Errorf("EXECKERNEL1016 errno detail/status mismatch")
	}
	if result.SubmittedLanes == 0 || result.CompletedLanes > result.SubmittedLanes ||
		result.CanceledLanes > result.SubmittedLanes ||
		result.CompletedLanes+result.CanceledLanes != result.SubmittedLanes {
		return fmt.Errorf("EXECKERNEL1017 impossible lane conservation")
	}
	if ExecStatusV1(result.Status) == ExecStatusOKV1 {
		if result.CompletedLanes != result.SubmittedLanes || result.CanceledLanes != 0 ||
			result.FirstErrorLane != ^uint32(0) {
			return fmt.Errorf("EXECKERNEL1018 invalid successful result")
		}
	} else if result.FirstErrorLane >= result.SubmittedLanes {
		return fmt.Errorf("EXECKERNEL1019 invalid failing lane")
	}
	if _, _, ok := DecodeKernelHandleV1(result.TicketHandle); !ok ||
		result.DescriptorGeneration == 0 {
		return fmt.Errorf("EXECKERNEL1020 invalid result identity")
	}
	for _, value := range result.ReservedZero {
		if value != 0 {
			return fmt.Errorf("EXECKERNEL1021 result reserved byte is nonzero")
		}
	}
	return nil
}

type KernelTicketV1 struct {
	Slot   KernelTicketSlotV1
	index  uint32
	mu     sync.Mutex
	result ExecResultV1
	ready  bool
}

func NewKernelTicketV1(index uint32) (*KernelTicketV1, error) {
	if index >= MaximumTicketsV1 {
		return nil, fmt.Errorf("KERNELTICKET1001 slot %d exceeds capacity", index)
	}
	ticket := &KernelTicketV1{index: index}
	var control uint64
	if index < ActivationTicketCapacityV1 {
		control, _ = PackKernelTicketControlV1(
			TicketKindActivationV1,
			ActivationTicketUnboundV1,
			1,
		)
	} else {
		control, _ = PackKernelTicketControlV1(TicketKindBatchV1, BatchTicketFreeV1, 1)
	}
	ticket.Slot.Control.Store(control)
	ticket.Slot.CancelWord.Store(uint64(1) << 32)
	return ticket, nil
}

func (ticket *KernelTicketV1) BindActivationV1(
	domainHandle uint64,
	ownerGeneration uint64,
	digest [32]byte,
) error {
	if ticket == nil {
		return fmt.Errorf("KERNELTICKET1002 missing ticket")
	}
	if _, _, ok := DecodeKernelHandleV1(domainHandle); !ok || ownerGeneration == 0 ||
		digest != ActivationDescriptorDigestBytesV1() {
		return fmt.Errorf("KERNELTICKET1003 invalid activation owner identity")
	}
	ticket.mu.Lock()
	defer ticket.mu.Unlock()
	old := ticket.Slot.Control.Load()
	kind, state, generation, ok := UnpackKernelTicketControlV1(old)
	if !ok || kind != TicketKindActivationV1 || state != uint16(ActivationTicketUnboundV1) {
		return fmt.Errorf("KERNELTICKET1004 activation slot is not UNBOUND")
	}
	binding, _ := PackKernelTicketControlV1(kind, ActivationTicketBindingV1, generation)
	if !ticket.Slot.Control.CompareAndSwap(old, binding) {
		return fmt.Errorf("KERNELTICKET1005 activation bind CAS lost")
	}
	if ticket.Slot.Flags.Load() != 0 || ticket.Slot.ResultEpoch.Load() != 0 ||
		ticket.Slot.DescriptorStorage != ([96]byte{}) {
		if !ticket.Slot.Control.CompareAndSwap(binding, old) {
			return fmt.Errorf("KERNELTICKET1006 exclusive BINDING rollback was corrupted")
		}
		return fmt.Errorf("KERNELTICKET1006 activation slot payload is not zero")
	}
	ticket.Slot.DomainHandle = domainHandle
	ticket.Slot.OwnerGeneration = ownerGeneration
	ticket.Slot.DescriptorContractDigest = digest
	ticket.Slot.CancelWord.Store(uint64(generation) << 32)
	dormant, _ := PackKernelTicketControlV1(kind, ActivationTicketDormantV1, generation)
	if !ticket.Slot.Control.CompareAndSwap(binding, dormant) {
		return fmt.Errorf("KERNELTICKET1007 exclusive BINDING state was corrupted")
	}
	return nil
}

func (ticket *KernelTicketV1) ReserveActivationV1(header ExecJobHeaderV1) (uint64, error) {
	if ticket == nil || ticket.index >= ActivationTicketCapacityV1 {
		return 0, fmt.Errorf("KERNELTICKET1028 activation API received batch slot")
	}
	if err := ValidateExecJobHeaderV1(header); err != nil {
		return 0, err
	}
	if header.DescriptorContractDigest != ActivationDescriptorDigestBytesV1() {
		return 0, fmt.Errorf("KERNELTICKET1029 activation descriptor digest mismatch")
	}
	ticket.mu.Lock()
	defer ticket.mu.Unlock()
	old := ticket.Slot.Control.Load()
	kind, state, generation, ok := UnpackKernelTicketControlV1(old)
	if !ok || kind != TicketKindActivationV1 ||
		state != uint16(ActivationTicketDormantV1) ||
		generation >= ActivationTerminalFirstV1 ||
		header.DomainHandle != ticket.Slot.DomainHandle ||
		header.DescriptorGeneration != ticket.Slot.OwnerGeneration {
		return 0, fmt.Errorf("KERNELTICKET1030 activation owner or state mismatch")
	}
	reserving, _ := PackKernelTicketControlV1(kind, ActivationTicketReservingV1, generation)
	if !ticket.Slot.Control.CompareAndSwap(old, reserving) {
		return 0, fmt.Errorf("KERNELTICKET1031 activation reserve CAS lost")
	}
	encodeExecJobHeaderIntoV1(ticket.Slot.DescriptorStorage[:], header)
	ticket.Slot.ResultEpoch.Store(0)
	ticket.Slot.CancelWord.Store(uint64(generation) << 32)
	return EncodeKernelHandleV1(generation, ticket.index+1), nil
}

func (ticket *KernelTicketV1) PublishActivationV1(handle uint64) error {
	return ticket.transitionActivationHandleV1(
		handle,
		ActivationTicketReservingV1,
		ActivationTicketPublishedV1,
	)
}

func (ticket *KernelTicketV1) ClaimActivationV1(handle uint64) error {
	return ticket.transitionActivationHandleV1(
		handle,
		ActivationTicketPublishedV1,
		ActivationTicketClaimedV1,
	)
}

func (ticket *KernelTicketV1) CompleteActivationV1(handle uint64) error {
	if ticket == nil {
		return fmt.Errorf("KERNELTICKET1032 missing ticket")
	}
	ticket.mu.Lock()
	defer ticket.mu.Unlock()
	generation, slotPlusOne, ok := DecodeKernelHandleV1(handle)
	if !ok || slotPlusOne != ticket.index+1 {
		return fmt.Errorf("KERNELTICKET1033 invalid activation handle")
	}
	old, _ := PackKernelTicketControlV1(
		TicketKindActivationV1,
		ActivationTicketClaimedV1,
		generation,
	)
	if ticket.Slot.Control.Load() != old {
		return fmt.Errorf("KERNELTICKET1034 activation is not CLAIMED")
	}
	ticket.Slot.DescriptorStorage = [96]byte{}
	ticket.Slot.ResultEpoch.Store(0)
	ticket.Slot.Flags.Store(0)
	if generation == ^uint32(0) || generation+1 >= ActivationTerminalFirstV1 {
		ticket.Slot.CancelWord.Store(uint64(generation)<<32 | uint64(CancelReasonShutdownV1))
		retired, _ := PackKernelTicketControlV1(
			TicketKindActivationV1,
			ActivationTicketRetiredV1,
			generation,
		)
		if !ticket.Slot.Control.CompareAndSwap(old, retired) {
			return fmt.Errorf("KERNELTICKET1035 activation retire CAS lost")
		}
		return nil
	}
	nextGeneration := generation + 1
	ticket.Slot.CancelWord.Store(uint64(nextGeneration) << 32)
	dormant, _ := PackKernelTicketControlV1(
		TicketKindActivationV1,
		ActivationTicketDormantV1,
		nextGeneration,
	)
	if !ticket.Slot.Control.CompareAndSwap(old, dormant) {
		return fmt.Errorf("KERNELTICKET1036 activation completion CAS lost")
	}
	return nil
}

func (ticket *KernelTicketV1) CancelActivationV1(handle uint64, reason CancelReasonV1) error {
	return ticket.publishCancelV1(handle, TicketKindActivationV1, reason)
}

func (ticket *KernelTicketV1) UnbindActivationV1() error {
	if ticket == nil {
		return fmt.Errorf("KERNELTICKET1008 missing ticket")
	}
	ticket.mu.Lock()
	defer ticket.mu.Unlock()
	old := ticket.Slot.Control.Load()
	kind, state, generation, ok := UnpackKernelTicketControlV1(old)
	if !ok || kind != TicketKindActivationV1 || state != uint16(ActivationTicketDormantV1) {
		return fmt.Errorf("KERNELTICKET1009 activation slot is not DORMANT")
	}
	unbinding, _ := PackKernelTicketControlV1(kind, ActivationTicketUnbindingV1, generation)
	if !ticket.Slot.Control.CompareAndSwap(old, unbinding) {
		return fmt.Errorf("KERNELTICKET1010 activation unbind CAS lost")
	}
	if ticket.Slot.DescriptorStorage != ([96]byte{}) || ticket.Slot.ResultEpoch.Load() != 0 ||
		ticket.Slot.Flags.Load() != 0 {
		return fmt.Errorf("KERNELTICKET1011 activation slot still owns work")
	}
	ticket.Slot.DomainHandle = 0
	ticket.Slot.OwnerGeneration = 0
	ticket.Slot.DescriptorContractDigest = [32]byte{}
	if generation >= ActivationTerminalFirstV1 {
		ticket.Slot.CancelWord.Store(uint64(generation)<<32 | uint64(CancelReasonShutdownV1))
		retired, _ := PackKernelTicketControlV1(kind, ActivationTicketRetiredV1, generation)
		if !ticket.Slot.Control.CompareAndSwap(unbinding, retired) {
			return fmt.Errorf("KERNELTICKET1012 activation retire CAS lost")
		}
		return nil
	}
	next := generation + 1
	ticket.Slot.CancelWord.Store(uint64(next) << 32)
	unbound, _ := PackKernelTicketControlV1(kind, ActivationTicketUnboundV1, next)
	if !ticket.Slot.Control.CompareAndSwap(unbinding, unbound) {
		return fmt.Errorf("KERNELTICKET1013 activation release CAS lost")
	}
	return nil
}

func (ticket *KernelTicketV1) PrepareBatchV1(
	header ExecJobHeaderV1,
	ownerGeneration uint64,
) (uint64, error) {
	if ticket == nil || ticket.index < ActivationTicketCapacityV1 {
		return 0, fmt.Errorf("KERNELTICKET1014 public batch API received activation slot")
	}
	if err := ValidateExecJobHeaderV1(header); err != nil {
		return 0, err
	}
	if ownerGeneration == 0 {
		return 0, fmt.Errorf("KERNELTICKET1015 zero batch owner generation")
	}
	ticket.mu.Lock()
	defer ticket.mu.Unlock()
	old := ticket.Slot.Control.Load()
	kind, state, generation, ok := UnpackKernelTicketControlV1(old)
	if !ok || kind != TicketKindBatchV1 || state != uint16(BatchTicketFreeV1) {
		return 0, fmt.Errorf("KERNELTICKET1016 batch slot is not FREE")
	}
	if ticket.Slot.Flags.Load() != 0 {
		return 0, fmt.Errorf("KERNELTICKET1017 batch flags are nonzero")
	}
	ticket.Slot.DomainHandle = header.DomainHandle
	ticket.Slot.OwnerGeneration = ownerGeneration
	ticket.Slot.DescriptorContractDigest = header.DescriptorContractDigest
	encodeExecJobHeaderIntoV1(ticket.Slot.DescriptorStorage[:], header)
	ticket.Slot.ResultEpoch.Store(0)
	ticket.Slot.CancelWord.Store(uint64(generation) << 32)
	prepared, _ := PackKernelTicketControlV1(kind, BatchTicketPreparedV1, generation)
	if !ticket.Slot.Control.CompareAndSwap(old, prepared) {
		ticket.clearBatchPayloadV1()
		return 0, fmt.Errorf("KERNELTICKET1018 batch prepare CAS lost")
	}
	return EncodeKernelHandleV1(generation, ticket.index+1), nil
}

func (ticket *KernelTicketV1) SubmitBatchV1(handle uint64) error {
	return ticket.transitionBatchHandleV1(handle, BatchTicketPreparedV1, BatchTicketPublishedV1)
}

func (ticket *KernelTicketV1) ClaimBatchV1(handle uint64) error {
	return ticket.transitionBatchHandleV1(handle, BatchTicketPublishedV1, BatchTicketRunningV1)
}

func (ticket *KernelTicketV1) CompleteBatchV1(handle uint64, result ExecResultV1) error {
	if err := ValidateExecResultV1(result); err != nil {
		return err
	}
	if result.TicketHandle != handle {
		return fmt.Errorf("KERNELTICKET1019 result handle substitution")
	}
	if err := ticket.transitionBatchHandleV1(handle, BatchTicketRunningV1, BatchTicketCompletingV1); err != nil {
		if cancelErr := ticket.transitionBatchHandleV1(
			handle,
			BatchTicketCancelRequestedV1,
			BatchTicketCompletingV1,
		); cancelErr != nil {
			return err
		}
	}
	ticket.mu.Lock()
	ticket.result = result
	ticket.ready = true
	ticket.Slot.ResultEpoch.Store(1)
	ticket.mu.Unlock()
	return ticket.transitionBatchHandleV1(handle, BatchTicketCompletingV1, BatchTicketCompletedV1)
}

func (ticket *KernelTicketV1) CancelBatchV1(handle uint64, reason CancelReasonV1) error {
	if ticket == nil {
		return fmt.Errorf("KERNELTICKET1037 missing ticket")
	}
	if err := ticket.publishCancelV1(handle, TicketKindBatchV1, reason); err != nil {
		return err
	}
	ticket.mu.Lock()
	defer ticket.mu.Unlock()
	generation, slotPlusOne, ok := DecodeKernelHandleV1(handle)
	if !ok || slotPlusOne != ticket.index+1 {
		return fmt.Errorf("KERNELTICKET1038 invalid batch handle")
	}
	control := ticket.Slot.Control.Load()
	_, state, currentGeneration, valid := UnpackKernelTicketControlV1(control)
	if !valid || currentGeneration != generation {
		return fmt.Errorf("KERNELTICKET1039 stale batch cancellation")
	}
	var next BatchTicketStateV1
	switch BatchTicketStateV1(state) {
	case BatchTicketPreparedV1, BatchTicketPublishedV1:
		next = BatchTicketCanceledV1
	case BatchTicketRunningV1:
		next = BatchTicketCancelRequestedV1
	default:
		return fmt.Errorf("KERNELTICKET1040 batch state is not cancelable")
	}
	nextControl, _ := PackKernelTicketControlV1(TicketKindBatchV1, next, generation)
	if !ticket.Slot.Control.CompareAndSwap(control, nextControl) {
		return fmt.Errorf("KERNELTICKET1041 batch cancellation CAS lost")
	}
	if next == BatchTicketCanceledV1 {
		lanes := read32V1(ticket.Slot.DescriptorStorage[88:92])
		descriptorGeneration := read64V1(ticket.Slot.DescriptorStorage[24:32])
		ticket.result = ExecResultV1{
			ABIVersion: runtimeABIHeaderVersionV1(), StructBytes: ExecResultBytesV1,
			Status: int32(ExecStatusCanceledV1), FirstErrorLane: 0,
			SubmittedLanes: lanes, CanceledLanes: lanes,
			TicketHandle: handle, DescriptorGeneration: descriptorGeneration,
		}
		ticket.ready = true
		ticket.Slot.ResultEpoch.Store(1)
	}
	return nil
}

func (ticket *KernelTicketV1) ConsumeBatchResultV1(handle uint64) (ExecResultV1, error) {
	if ticket == nil {
		return ExecResultV1{}, fmt.Errorf("KERNELTICKET1020 missing ticket")
	}
	ticket.mu.Lock()
	defer ticket.mu.Unlock()
	generation, slotPlusOne, ok := DecodeKernelHandleV1(handle)
	if !ok || slotPlusOne != ticket.index+1 {
		return ExecResultV1{}, fmt.Errorf("KERNELTICKET1021 invalid batch handle")
	}
	old := ticket.Slot.Control.Load()
	kind, state, currentGeneration, valid := UnpackKernelTicketControlV1(old)
	if !valid || kind != TicketKindBatchV1 || currentGeneration != generation ||
		(state != uint16(BatchTicketCompletedV1) && state != uint16(BatchTicketCanceledV1)) ||
		!ticket.ready {
		return ExecResultV1{}, fmt.Errorf("KERNELTICKET1022 batch result is not consumable")
	}
	result := ticket.result
	ticket.result = ExecResultV1{}
	ticket.ready = false
	ticket.clearBatchPayloadV1()
	if generation == ^uint32(0) {
		retired, _ := PackKernelTicketControlV1(kind, BatchTicketRetiredV1, generation)
		if !ticket.Slot.Control.CompareAndSwap(old, retired) {
			return ExecResultV1{}, fmt.Errorf("KERNELTICKET1023 batch retire CAS lost")
		}
		return result, nil
	}
	next := generation + 1
	ticket.Slot.CancelWord.Store(uint64(next) << 32)
	free, _ := PackKernelTicketControlV1(kind, BatchTicketFreeV1, next)
	if !ticket.Slot.Control.CompareAndSwap(old, free) {
		return ExecResultV1{}, fmt.Errorf("KERNELTICKET1024 batch recycle CAS lost")
	}
	return result, nil
}

func (ticket *KernelTicketV1) transitionActivationHandleV1(
	handle uint64,
	from ActivationTicketStateV1,
	to ActivationTicketStateV1,
) error {
	if ticket == nil {
		return fmt.Errorf("KERNELTICKET1042 missing ticket")
	}
	generation, slotPlusOne, ok := DecodeKernelHandleV1(handle)
	if !ok || slotPlusOne != ticket.index+1 || ticket.index >= ActivationTicketCapacityV1 {
		return fmt.Errorf("KERNELTICKET1043 invalid activation handle")
	}
	expected, _ := PackKernelTicketControlV1(TicketKindActivationV1, from, generation)
	next, _ := PackKernelTicketControlV1(TicketKindActivationV1, to, generation)
	if !ticket.Slot.Control.CompareAndSwap(expected, next) {
		return fmt.Errorf("KERNELTICKET1044 stale handle or invalid activation transition")
	}
	return nil
}

func (ticket *KernelTicketV1) publishCancelV1(
	handle uint64,
	kind TicketKindV1,
	reason CancelReasonV1,
) error {
	if ticket == nil || reason < CancelReasonUserV1 || reason > CancelReasonDeadlineV1 {
		return fmt.Errorf("KERNELTICKET1045 invalid cancellation")
	}
	generation, slotPlusOne, ok := DecodeKernelHandleV1(handle)
	if !ok || slotPlusOne != ticket.index+1 {
		return fmt.Errorf("KERNELTICKET1046 invalid cancellation handle")
	}
	controlKind, controlState, controlGeneration, valid := UnpackKernelTicketControlV1(
		ticket.Slot.Control.Load(),
	)
	if !valid || controlKind != kind || controlGeneration != generation {
		return fmt.Errorf("KERNELTICKET1047 cancellation generation substitution")
	}
	if kind == TicketKindActivationV1 {
		state := ActivationTicketStateV1(controlState)
		if state != ActivationTicketReservingV1 && state != ActivationTicketPublishedV1 &&
			state != ActivationTicketClaimedV1 {
			return fmt.Errorf("KERNELTICKET1047 activation state is not cancelable")
		}
	} else {
		state := BatchTicketStateV1(controlState)
		if state != BatchTicketPreparedV1 && state != BatchTicketPublishedV1 &&
			state != BatchTicketRunningV1 {
			return fmt.Errorf("KERNELTICKET1047 batch state is not cancelable")
		}
	}
	old := uint64(generation) << 32
	next := old | uint64(reason)
	if !ticket.Slot.CancelWord.CompareAndSwap(old, next) {
		return fmt.Errorf("KERNELTICKET1048 duplicate or stale cancellation")
	}
	return nil
}

func (ticket *KernelTicketV1) transitionBatchHandleV1(
	handle uint64,
	from BatchTicketStateV1,
	to BatchTicketStateV1,
) error {
	if ticket == nil {
		return fmt.Errorf("KERNELTICKET1025 missing ticket")
	}
	generation, slotPlusOne, ok := DecodeKernelHandleV1(handle)
	if !ok || slotPlusOne != ticket.index+1 {
		return fmt.Errorf("KERNELTICKET1026 invalid batch handle")
	}
	expected, _ := PackKernelTicketControlV1(TicketKindBatchV1, from, generation)
	next, _ := PackKernelTicketControlV1(TicketKindBatchV1, to, generation)
	if !ticket.Slot.Control.CompareAndSwap(expected, next) {
		return fmt.Errorf("KERNELTICKET1027 stale handle or invalid batch transition")
	}
	return nil
}

func (ticket *KernelTicketV1) clearBatchPayloadV1() {
	ticket.Slot.DomainHandle = 0
	ticket.Slot.OwnerGeneration = 0
	ticket.Slot.DescriptorContractDigest = [32]byte{}
	ticket.Slot.DescriptorStorage = [96]byte{}
	ticket.Slot.ResultEpoch.Store(0)
	ticket.Slot.Flags.Store(0)
	ticket.Slot.ReservedZero0 = 0
	ticket.Slot.ReservedZero2 = [16]byte{}
}

func runtimeABIHeaderVersionV1() uint32 { return ExecutionKernelABIVersionV1 }

func read32V1(in []byte) uint32 {
	_ = in[3]
	return uint32(in[0]) | uint32(in[1])<<8 | uint32(in[2])<<16 | uint32(in[3])<<24
}

func read64V1(in []byte) uint64 {
	_ = in[7]
	return uint64(read32V1(in[0:4])) | uint64(read32V1(in[4:8]))<<32
}

func encodeExecJobHeaderIntoV1(out []byte, header ExecJobHeaderV1) {
	if len(out) != ExecJobHeaderBytesV1 {
		panic("ExecJobHeaderV1 output has wrong size")
	}
	put32V1(out[0:4], header.ABIVersion)
	put32V1(out[4:8], header.HeaderBytes)
	put32V1(out[8:12], header.EntryID)
	put32V1(out[12:16], header.Flags)
	put64V1(out[16:24], header.DomainHandle)
	put64V1(out[24:32], header.DescriptorGeneration)
	copy(out[32:64], header.DescriptorContractDigest[:])
	put64V1(out[64:72], header.PayloadPtr)
	put64V1(out[72:80], header.PayloadBytes)
	put64V1(out[80:88], header.ResultPtr)
	put32V1(out[88:92], header.LaneCount)
	put32V1(out[92:96], header.ReservedZero)
}

type RuntimeTopologyV1 struct {
	CPUWorkers      uint32
	BlockingWorkers uint32
	Reactors        uint32
	LiveThreads     uint32
	NewClones       uint32
}

func NewRuntimeTopologyV1(cpuWorkers, blockingWorkers uint32) (RuntimeTopologyV1, error) {
	if cpuWorkers == 0 || cpuWorkers > MaximumCPUWorkersV1 {
		return RuntimeTopologyV1{}, fmt.Errorf("EXECKERNEL1028 CPU worker count is outside 1..64")
	}
	if blockingWorkers > MaximumBlockingWorkersV1 {
		return RuntimeTopologyV1{}, fmt.Errorf("EXECKERNEL1029 blocking worker count exceeds four")
	}
	live := cpuWorkers + blockingWorkers + MaximumReactorsV1
	clones := cpuWorkers - 1 + blockingWorkers + MaximumReactorsV1
	if live > 69 || clones > 68 {
		return RuntimeTopologyV1{}, fmt.Errorf("EXECKERNEL1030 thread budget overflow")
	}
	return RuntimeTopologyV1{
		CPUWorkers: cpuWorkers, BlockingWorkers: blockingWorkers,
		Reactors: MaximumReactorsV1, LiveThreads: live, NewClones: clones,
	}, nil
}

type RunnableInputsV1 struct {
	LocalQueueItems     uint32
	ActorInjectionItems uint32
	ReactorCompletions  uint32
	BlockingCompletions uint32
	DeadlineCompletions uint32
	MaintenanceDue      bool
	ShutdownWork        bool
}

// WorkerRunnableStateV1 is the live Kernel-owned predicate state. Parking
// reads it both before and after publishing parking_mask, closing the classic
// enqueue-between-check-and-sleep lost-wakeup window without a callback.
type WorkerRunnableStateV1 struct {
	LocalQueueItems     atomic.Uint32
	ActorInjectionItems atomic.Uint32
	ReactorCompletions  atomic.Uint32
	BlockingCompletions atomic.Uint32
	DeadlineCompletions atomic.Uint32
	MaintenanceDue      atomic.Bool
	ShutdownWork        atomic.Bool
}

func WorkerRunnablePredicateV1(inputs RunnableInputsV1) bool {
	return inputs.LocalQueueItems != 0 || inputs.ActorInjectionItems != 0 ||
		inputs.ReactorCompletions != 0 || inputs.BlockingCompletions != 0 ||
		inputs.DeadlineCompletions != 0 || inputs.MaintenanceDue || inputs.ShutdownWork
}

func (state *WorkerRunnableStateV1) SnapshotV1() RunnableInputsV1 {
	if state == nil {
		return RunnableInputsV1{}
	}
	return RunnableInputsV1{
		LocalQueueItems:     state.LocalQueueItems.Load(),
		ActorInjectionItems: state.ActorInjectionItems.Load(),
		ReactorCompletions:  state.ReactorCompletions.Load(),
		BlockingCompletions: state.BlockingCompletions.Load(),
		DeadlineCompletions: state.DeadlineCompletions.Load(),
		MaintenanceDue:      state.MaintenanceDue.Load(),
		ShutdownWork:        state.ShutdownWork.Load(),
	}
}

func (state *WorkerRunnableStateV1) RunnableV1() bool {
	return state != nil && WorkerRunnablePredicateV1(state.SnapshotV1())
}

func NewWorkerLocalV1(physicalID uint64) *WorkerLocalV1 {
	worker := &WorkerLocalV1{
		PhysicalID:  physicalID,
		ABIVersion:  ExecutionKernelABIVersionV1,
		StructBytes: WorkerLocalBytesV1,
	}
	worker.ParkEpoch.Store(1)
	worker.HandoffEpoch.Store(1)
	return worker
}

func TryPublishWorkerParkingV1(
	wake *RuntimeWakeStateV1,
	worker *WorkerLocalV1,
	workerSlot uint32,
	runnable *WorkerRunnableStateV1,
) (bool, error) {
	if wake == nil || worker == nil || runnable == nil || workerSlot >= MaximumCPUWorkersV1 {
		return false, fmt.Errorf("EXECKERNEL1031 invalid parking owner")
	}
	if runnable.RunnableV1() {
		return false, nil
	}
	for {
		old := worker.StateFlags.Load()
		if WorkerLocalStateFlagV1(old)&^workerLocalKnownStateMaskV1 != 0 {
			return false, fmt.Errorf("EXECKERNEL1032 worker state has unknown flags")
		}
		if old&uint32(WorkerLocalParkingV1) != 0 ||
			worker.StateFlags.CompareAndSwap(old, old|uint32(WorkerLocalParkingV1)) {
			break
		}
	}
	bit := uint64(1) << workerSlot
	for {
		old := wake.ParkingMask.Load()
		if old&bit != 0 || wake.ParkingMask.CompareAndSwap(old, old|bit) {
			break
		}
	}
	if runnable.RunnableV1() {
		clearWorkerParkingV1(wake, worker, bit)
		return false, nil
	}
	return true, nil
}

func WorkerCanSleepV1(
	wake *RuntimeWakeStateV1,
	worker *WorkerLocalV1,
	workerSlot uint32,
	runnable *WorkerRunnableStateV1,
) bool {
	if wake == nil || worker == nil || workerSlot >= MaximumCPUWorkersV1 ||
		runnable == nil || runnable.RunnableV1() {
		return false
	}
	bit := uint64(1) << workerSlot
	return wake.ParkingMask.Load()&bit != 0 &&
		worker.StateFlags.Load()&uint32(WorkerLocalParkingV1) != 0
}

func PublishWorkerRunnableV1(
	wake *RuntimeWakeStateV1,
	workers []*WorkerLocalV1,
	wakeMask uint64,
) uint32 {
	if wake == nil || wakeMask == 0 {
		return 0
	}
	var count uint32
	// Two bounded passes cover a worker that republishes its parking bit while
	// the first broadcast is being consumed. A later parker still performs its
	// mandatory live-predicate recheck and therefore cannot sleep on this work.
	for pass := 0; pass < 2; pass++ {
		selected := wake.ParkingMask.Load() & wakeMask
		if selected == 0 {
			break
		}
		for slot := uint32(0); slot < MaximumCPUWorkersV1; slot++ {
			bit := uint64(1) << slot
			if selected&bit == 0 || int(slot) >= len(workers) || workers[slot] == nil {
				continue
			}
			worker := workers[slot]
			for {
				old := worker.ParkEpoch.Load()
				if old == ^uint64(0) {
					panic("EXECKERNEL1033 park epoch exhausted")
				}
				if worker.ParkEpoch.CompareAndSwap(old, old+1) {
					break
				}
			}
			clearWorkerParkingV1(wake, worker, bit)
			count++
		}
	}
	return count
}

func clearWorkerParkingV1(wake *RuntimeWakeStateV1, worker *WorkerLocalV1, bit uint64) {
	for {
		old := wake.ParkingMask.Load()
		if old&bit == 0 || wake.ParkingMask.CompareAndSwap(old, old&^bit) {
			break
		}
	}
	for {
		old := worker.StateFlags.Load()
		if old&uint32(WorkerLocalParkingV1) == 0 ||
			worker.StateFlags.CompareAndSwap(old, old&^uint32(WorkerLocalParkingV1)) {
			break
		}
	}
}

type ExecutionKernelStateV1 uint32

const (
	ExecutionKernelUninitializedV1 ExecutionKernelStateV1 = iota
	ExecutionKernelInitializingV1
	ExecutionKernelReadyV1
	ExecutionKernelQuiescingV1
	ExecutionKernelShutdownV1
)

type ExecDomainStateV1 uint32

const (
	ExecDomainAvailableV1 ExecDomainStateV1 = iota
	ExecDomainOpeningV1
	ExecDomainOpenV1
	ExecDomainClosingV1
	ExecDomainClosedV1
)

func packExecDomainControlV1(state ExecDomainStateV1, generation uint32) (uint64, bool) {
	if state > ExecDomainClosedV1 || generation == 0 {
		return 0, false
	}
	return uint64(generation)<<32 | uint64(state), true
}

func unpackExecDomainControlV1(word uint64) (ExecDomainStateV1, uint32, bool) {
	if word&0xffffffff00000000 == 0 || uint32(word) > uint32(ExecDomainClosedV1) {
		return 0, 0, false
	}
	return ExecDomainStateV1(uint32(word)), uint32(word >> 32), true
}

type ExecutionKernelV1 struct {
	config          ExecConfigV1
	topology        RuntimeTopologyV1
	state           atomic.Uint32
	pool            atomic.Uint32
	reactors        atomic.Uint32
	deadlineService atomic.Pointer[KernelDeadlineServiceModelV1]
	clones          atomic.Uint32
	threadFilter    atomic.Bool
	domainControl   atomic.Uint64
	domainLive      atomic.Uint32
	domainMu        sync.Mutex
	domainKind      ExecDomainKindV1
	domainConfig    ExecDomainConfigV1
	blockingRoot    uint64
}

func NewExecutionKernelV1(config ExecConfigV1) (*ExecutionKernelV1, error) {
	if err := ValidateExecConfigV1(config); err != nil {
		return nil, err
	}
	if ExecDomainFlagV1(config.EnabledDomainFlags)&(ExecDomainSurfaceV1|ExecDomainActorV1) != 0 {
		return nil, fmt.Errorf("EXECKERNEL1038 V1-041 cannot start Surface or Actor domains")
	}
	blocking := uint32(0)
	if ExecDomainFlagV1(config.EnabledDomainFlags)&ExecDomainBlockingIOV1 != 0 {
		blocking = MaximumBlockingWorkersV1
	}
	topology, err := NewRuntimeTopologyV1(config.ConfiguredCPUCap, blocking)
	if err != nil {
		return nil, err
	}
	kernel := &ExecutionKernelV1{
		config:       config,
		topology:     topology,
		blockingRoot: BlockingIORootGenerationV1,
	}
	available, _ := packExecDomainControlV1(ExecDomainAvailableV1, 1)
	kernel.domainControl.Store(available)
	return kernel, nil
}

func (kernel *ExecutionKernelV1) InitializeV1() error {
	if kernel == nil || !kernel.state.CompareAndSwap(
		uint32(ExecutionKernelUninitializedV1),
		uint32(ExecutionKernelInitializingV1),
	) {
		return fmt.Errorf("EXECKERNEL1034 Kernel init is not one-shot")
	}
	kernel.pool.Store(1)
	kernel.reactors.Store(MaximumReactorsV1)
	deadlineService := NewKernelDeadlineServiceModelV1()
	if !kernel.deadlineService.CompareAndSwap(nil, deadlineService) {
		return fmt.Errorf("EXECKERNEL1039 second deadline service mapping is forbidden")
	}
	// All helpers, including the mandatory reactor, are admitted before READY.
	kernel.clones.Store(kernel.topology.NewClones)
	// The release model records the mandatory TSYNC no-new-thread filter as the
	// final pre-READY transition. CloneAfterReadyV1 remains fail-closed.
	kernel.threadFilter.Store(true)
	kernel.state.Store(uint32(ExecutionKernelReadyV1))
	return nil
}

func (kernel *ExecutionKernelV1) TopologyV1() RuntimeTopologyV1 {
	if kernel == nil {
		return RuntimeTopologyV1{}
	}
	return kernel.topology
}

func (kernel *ExecutionKernelV1) OpenDomainV1(
	kind ExecDomainKindV1,
	config ExecDomainConfigV1,
) (uint64, error) {
	if kernel == nil || ExecutionKernelStateV1(kernel.state.Load()) != ExecutionKernelReadyV1 {
		return 0, fmt.Errorf("EXECKERNEL1048 Kernel is not READY")
	}
	if kind != ExecDomainKindBlockingIOV1 ||
		ExecDomainFlagV1(kernel.config.EnabledDomainFlags)&ExecDomainBlockingIOV1 == 0 {
		return 0, fmt.Errorf("EXECKERNEL1049 requested domain is not enabled in V1-041")
	}
	if err := ValidateExecDomainConfigV1(kind, config, kernel.blockingRoot); err != nil {
		return 0, err
	}
	kernel.domainMu.Lock()
	defer kernel.domainMu.Unlock()
	available, _ := packExecDomainControlV1(ExecDomainAvailableV1, 1)
	opening, _ := packExecDomainControlV1(ExecDomainOpeningV1, 1)
	if !kernel.domainControl.CompareAndSwap(available, opening) {
		return 0, fmt.Errorf("EXECKERNEL1050 domain is already opened or retired")
	}
	kernel.domainKind = kind
	kernel.domainConfig = config
	opened, _ := packExecDomainControlV1(ExecDomainOpenV1, 1)
	if !kernel.domainControl.CompareAndSwap(opening, opened) {
		return 0, fmt.Errorf("EXECKERNEL1051 domain publication control is corrupt")
	}
	return EncodeKernelHandleV1(1, 1), nil
}

func (kernel *ExecutionKernelV1) AcquireDomainWorkV1(handle uint64) error {
	if kernel == nil || ExecutionKernelStateV1(kernel.state.Load()) != ExecutionKernelReadyV1 {
		return fmt.Errorf("EXECKERNEL1052 Kernel is not admitting domain work")
	}
	generation, slot, ok := DecodeKernelHandleV1(handle)
	if !ok || generation != 1 || slot != 1 {
		return fmt.Errorf("EXECKERNEL1053 stale domain handle")
	}
	opened, _ := packExecDomainControlV1(ExecDomainOpenV1, generation)
	if kernel.domainControl.Load() != opened {
		return fmt.Errorf("EXECKERNEL1053 stale domain handle")
	}
	for {
		old := kernel.domainLive.Load()
		if old >= kernel.domainConfig.MaxInflight {
			return fmt.Errorf("EXECKERNEL1054 domain live-work capacity exhausted")
		}
		if kernel.domainLive.CompareAndSwap(old, old+1) {
			break
		}
	}
	if kernel.domainControl.Load() != opened ||
		ExecutionKernelStateV1(kernel.state.Load()) != ExecutionKernelReadyV1 {
		kernel.domainLive.Add(^uint32(0))
		return fmt.Errorf("EXECKERNEL1055 domain admission closed concurrently")
	}
	return nil
}

func (kernel *ExecutionKernelV1) ReleaseDomainWorkV1(handle uint64) error {
	if kernel == nil {
		return fmt.Errorf("EXECKERNEL1056 nil Kernel")
	}
	generation, slot, ok := DecodeKernelHandleV1(handle)
	if !ok || generation != 1 || slot != 1 {
		return fmt.Errorf("EXECKERNEL1057 stale domain handle")
	}
	for {
		old := kernel.domainLive.Load()
		if old == 0 {
			return fmt.Errorf("EXECKERNEL1058 domain live-work underflow")
		}
		if kernel.domainLive.CompareAndSwap(old, old-1) {
			return nil
		}
	}
}

func (kernel *ExecutionKernelV1) CloseDomainV1(handle uint64) error {
	if kernel == nil || ExecutionKernelStateV1(kernel.state.Load()) != ExecutionKernelReadyV1 {
		return fmt.Errorf("EXECKERNEL1059 Kernel is not READY")
	}
	generation, slot, ok := DecodeKernelHandleV1(handle)
	if !ok || generation != 1 || slot != 1 {
		return fmt.Errorf("EXECKERNEL1060 stale domain handle")
	}
	opened, _ := packExecDomainControlV1(ExecDomainOpenV1, generation)
	closing, _ := packExecDomainControlV1(ExecDomainClosingV1, generation)
	if !kernel.domainControl.CompareAndSwap(opened, closing) {
		return fmt.Errorf("EXECKERNEL1060 stale domain handle")
	}
	if kernel.domainLive.Load() != 0 {
		if !kernel.domainControl.CompareAndSwap(closing, opened) {
			return fmt.Errorf("EXECKERNEL1061 domain control corrupt while restoring admission")
		}
		return fmt.Errorf("EXECKERNEL1062 domain has live work")
	}
	closed, _ := packExecDomainControlV1(ExecDomainClosedV1, generation)
	if !kernel.domainControl.CompareAndSwap(closing, closed) {
		return fmt.Errorf("EXECKERNEL1063 domain close control is corrupt")
	}
	return nil
}

func (kernel *ExecutionKernelV1) CreateSecondPoolV1() error {
	return fmt.Errorf("EXECKERNEL1035 second execution pool is forbidden")
}

func (kernel *ExecutionKernelV1) CreateSecondReactorV1() error {
	return fmt.Errorf("EXECKERNEL1040 second reactor is forbidden")
}

func (kernel *ExecutionKernelV1) CreateSecondDeadlineServiceV1() error {
	return fmt.Errorf("EXECKERNEL1041 second deadline service mapping is forbidden")
}

func (kernel *ExecutionKernelV1) DeadlineServiceV1() (*KernelDeadlineServiceModelV1, error) {
	if kernel == nil || ExecutionKernelStateV1(kernel.state.Load()) < ExecutionKernelReadyV1 {
		return nil, fmt.Errorf("EXECKERNEL1042 deadline service is unavailable before READY")
	}
	service := kernel.deadlineService.Load()
	if service == nil || kernel.reactors.Load() != MaximumReactorsV1 ||
		!kernel.threadFilter.Load() {
		return nil, fmt.Errorf("EXECKERNEL1043 Kernel singleton topology is incomplete")
	}
	return service, nil
}

func (kernel *ExecutionKernelV1) CloneAfterReadyV1() error {
	if kernel == nil || ExecutionKernelStateV1(kernel.state.Load()) >= ExecutionKernelReadyV1 {
		return fmt.Errorf("EXECKERNEL1036 post-READY clone is forbidden")
	}
	kernel.clones.Add(1)
	return nil
}

func (kernel *ExecutionKernelV1) ShutdownV1() error {
	if kernel == nil || !kernel.state.CompareAndSwap(
		uint32(ExecutionKernelReadyV1),
		uint32(ExecutionKernelQuiescingV1),
	) {
		return fmt.Errorf("EXECKERNEL1037 Kernel is not READY")
	}
	restoreReady := func(message string) error {
		if !kernel.state.CompareAndSwap(
			uint32(ExecutionKernelQuiescingV1),
			uint32(ExecutionKernelReadyV1),
		) {
			return fmt.Errorf("EXECKERNEL1064 Kernel quiescing state is corrupt")
		}
		return fmt.Errorf("EXECKERNEL1065 %s", message)
	}
	if kernel.domainLive.Load() != 0 {
		return restoreReady("Kernel has live domain work")
	}
	control := kernel.domainControl.Load()
	domainState, generation, ok := unpackExecDomainControlV1(control)
	if !ok || generation != 1 {
		return fmt.Errorf("EXECKERNEL1066 domain control is corrupt during shutdown")
	}
	if domainState == ExecDomainOpenV1 {
		closing, _ := packExecDomainControlV1(ExecDomainClosingV1, generation)
		if !kernel.domainControl.CompareAndSwap(control, closing) {
			return fmt.Errorf("EXECKERNEL1067 domain close admission CAS lost during shutdown")
		}
		if kernel.domainLive.Load() != 0 {
			opened, _ := packExecDomainControlV1(ExecDomainOpenV1, generation)
			if !kernel.domainControl.CompareAndSwap(closing, opened) {
				return fmt.Errorf("EXECKERNEL1068 domain close rollback is corrupt")
			}
			return restoreReady("Kernel acquired domain work during shutdown entry")
		}
		closed, _ := packExecDomainControlV1(ExecDomainClosedV1, generation)
		if !kernel.domainControl.CompareAndSwap(closing, closed) {
			return fmt.Errorf("EXECKERNEL1069 shutdown-owned domain close CAS lost")
		}
	} else if domainState != ExecDomainAvailableV1 && domainState != ExecDomainClosedV1 {
		return fmt.Errorf("EXECKERNEL1070 transitional domain state during shutdown")
	}
	kernel.state.Store(uint32(ExecutionKernelShutdownV1))
	return nil
}

func ExecutionKernelProviderSymbolsV1() []string {
	return []string{
		"__tetra_exec_v1_abi_version",
		"__tetra_exec_v1_capabilities",
		"__tetra_exec_v1_init",
		"__tetra_exec_v1_domain_open",
		"__tetra_exec_v1_prepare_batch",
		"__tetra_exec_v1_submit",
		"__tetra_exec_v1_join",
		"__tetra_exec_v1_cancel",
		"__tetra_exec_v1_domain_close",
		"__tetra_exec_v1_shutdown",
	}
}

func ExecutionKernelNativeIOSymbolsV1() []string {
	return []string{
		"__tetra_exec_native_io_v1_prepare_reactor",
		"__tetra_exec_native_io_v1_submit_reactor",
		"__tetra_exec_native_io_v1_cancel_reactor",
		"__tetra_exec_native_io_v1_prepare_blocking",
		"__tetra_exec_native_io_v1_submit_blocking",
		"__tetra_exec_native_io_v1_cancel_blocking",
	}
}

func ExecutionKernelSignatureV1(name string) (Signature, bool) {
	switch name {
	case "__tetra_exec_v1_abi_version":
		return Signature{ParamSlots: 0, ReturnSlots: 1}, true
	case "__tetra_exec_v1_capabilities", "__tetra_exec_v1_init":
		return Signature{ParamSlots: 2, ReturnSlots: 1}, true
	case "__tetra_exec_v1_domain_open":
		return Signature{ParamSlots: 4, ReturnSlots: 1}, true
	case "__tetra_exec_v1_prepare_batch":
		return Signature{ParamSlots: 4, ReturnSlots: 1}, true
	case "__tetra_exec_v1_submit", "__tetra_exec_v1_domain_close":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_exec_v1_join":
		return Signature{ParamSlots: 3, ReturnSlots: 1}, true
	case "__tetra_exec_v1_cancel":
		return Signature{ParamSlots: 2, ReturnSlots: 1}, true
	case "__tetra_exec_v1_shutdown":
		return Signature{ParamSlots: 0, ReturnSlots: 1}, true
	case "__tetra_exec_native_io_v1_prepare_reactor",
		"__tetra_exec_native_io_v1_prepare_blocking":
		return Signature{ParamSlots: 4, ReturnSlots: 1}, true
	case "__tetra_exec_native_io_v1_submit_reactor",
		"__tetra_exec_native_io_v1_submit_blocking":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_exec_native_io_v1_cancel_reactor",
		"__tetra_exec_native_io_v1_cancel_blocking":
		return Signature{ParamSlots: 2, ReturnSlots: 1}, true
	default:
		return Signature{}, false
	}
}

func mustExecutionKernelDigestV1(value string) [32]byte {
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != 32 {
		panic("invalid execution-kernel digest authority")
	}
	var out [32]byte
	copy(out[:], raw)
	return out
}

func put32V1(out []byte, value uint32) {
	_ = out[3]
	out[0] = byte(value)
	out[1] = byte(value >> 8)
	out[2] = byte(value >> 16)
	out[3] = byte(value >> 24)
}

func put64V1(out []byte, value uint64) {
	_ = out[7]
	for index := 0; index < 8; index++ {
		out[index] = byte(value >> (8 * index))
	}
}
