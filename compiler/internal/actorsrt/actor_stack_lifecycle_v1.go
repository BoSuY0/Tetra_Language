package actorsrt

import (
	"fmt"
	"math"
	"sync"
	"unsafe"

	"tetra_language/compiler/internal/runtimeabi"
)

const (
	ActorContextFrameBytesV2                  = 48
	ActorNormalStackBytesV2            uint64 = 65_536
	ActorNormalStackGuardBytesV2              = 4_096
	ActorNormalStackReservationBytesV2        = ActorNormalStackBytesV2 +
		2*ActorNormalStackGuardBytesV2
	ActorMaximumTerminalActivationsV2 = 1_400_000
	ActorTurnSafePointLimitV2         = 1_024

	ActorTerminalNormalV2         uint32 = 1
	ActorTerminalErrorV2          uint32 = 2
	ActorTerminalCanceledV2       uint32 = 3
	ActorTerminalShutdownV2       uint32 = 4
	ActorTerminalSupervisorStopV2 uint32 = 5
	ActorTerminalNodeDownV2       uint32 = 6
	ActorTerminalResourceLimitV2  uint32 = 7

	ActorShadowReactorResultBytesV2 = 32
)

type ActorContextFrameV2 struct {
	R14       uint64
	R13       uint64
	R12       uint64
	RBP       uint64
	RBX       uint64
	ResumeRIP uint64
}

var (
	_ [ActorContextFrameBytesV2 - int(unsafe.Sizeof(ActorContextFrameV2{}))]byte
	_ [int(unsafe.Sizeof(ActorContextFrameV2{})) - ActorContextFrameBytesV2]byte
	_ [0 - int(unsafe.Offsetof(ActorContextFrameV2{}.R14))]byte
	_ [int(unsafe.Offsetof(ActorContextFrameV2{}.R14)) - 0]byte
	_ [8 - int(unsafe.Offsetof(ActorContextFrameV2{}.R13))]byte
	_ [int(unsafe.Offsetof(ActorContextFrameV2{}.R13)) - 8]byte
	_ [16 - int(unsafe.Offsetof(ActorContextFrameV2{}.R12))]byte
	_ [int(unsafe.Offsetof(ActorContextFrameV2{}.R12)) - 16]byte
	_ [24 - int(unsafe.Offsetof(ActorContextFrameV2{}.RBP))]byte
	_ [int(unsafe.Offsetof(ActorContextFrameV2{}.RBP)) - 24]byte
	_ [32 - int(unsafe.Offsetof(ActorContextFrameV2{}.RBX))]byte
	_ [int(unsafe.Offsetof(ActorContextFrameV2{}.RBX)) - 32]byte
	_ [40 - int(unsafe.Offsetof(ActorContextFrameV2{}.ResumeRIP))]byte
	_ [int(unsafe.Offsetof(ActorContextFrameV2{}.ResumeRIP)) - 40]byte
)

type ActorStackStateV2 uint8

const (
	ActorStackFreeV2 ActorStackStateV2 = iota
	ActorStackPreparingV2
	ActorStackTokenReadyV2
	ActorStackActiveV2
	ActorStackHandoffPendingV2
	ActorStackCleanupV2
	ActorStackClosingV2
	ActorStackClosedV2
)

type ActorShadowOperationV2 uint8

const (
	ActorShadowMapV2 ActorShadowOperationV2 = iota + 1
	ActorShadowUnmapV2
)

type ActorTurnKindV2 uint8

const (
	ActorTurnNormalV2 ActorTurnKindV2 = iota + 1
	ActorTurnCleanupV2
	ActorTurnRedirectedV2
)

type ActorHandoffActionV2 uint32

const (
	ActorHandoffNoneV2 ActorHandoffActionV2 = iota
	ActorHandoffRescheduleV2
	ActorHandoffWaitV2
	ActorHandoffTerminateV2
	ActorHandoffCleanupV2
)

type ActorStackAdmissionV2 struct {
	Ordinal               uint32
	ActorGeneration       uint64
	OwnerWorkerID         uint32
	NormalReservationBase uint64
}

// ActorShadowReactorDescriptorV2 is the bounded CPU-to-reactor handoff. The
// reactor owns the only map_shadow_stack/munmap instruction sites. This type
// does not emulate either syscall.
type ActorShadowReactorDescriptorV2 struct {
	Operation             ActorShadowOperationV2
	DescriptorGeneration  uint64
	Ordinal               uint32
	OwnerWorkerID         uint32
	ActorGeneration       uint64
	LifecycleGeneration   uint64
	MapInstanceGeneration uint64
	ContextGeneration     uint64
	ActorDomainHandle     uint64
	SlotPointer           uint64
	NormalReservationBase uint64
	NormalStackBase       uint64
	NormalStackBytes      uint64
	ShadowBase            uint64
	ShadowExtent          uint64
	ResultBytes           uint32
	FileDescriptor        int32
	EpollRegistration     uint64
	IPCHandle             uint64
	PinHandle             uint64
}

type ActorShadowMapResultV2 struct {
	DescriptorGeneration uint64
	Status               int32
	ShadowBase           uint64
	ShadowExtent         uint64
	SavedSSP             uint64
	RestoreTokenWord     uint64
	VMShadowStack        bool
}

type ActorShadowUnmapResultV2 struct {
	DescriptorGeneration uint64
	Status               int32
	ShadowBase           uint64
	ShadowExtent         uint64
}

type ActorTurnV2 struct {
	Kind                 ActorTurnKindV2
	Ordinal              uint32
	ActorGeneration      uint64
	ActivationGeneration uint64
	ContextGeneration    uint64
	WorkerID             uint32
	Fresh                bool
	Frame                ActorContextFrameV2
	claim                SchedulerQueueClaimV1
}

type ActorHandoffV2 struct {
	Action           ActorHandoffActionV2
	SavedRSP         uint64
	SavedSSP         uint64
	RestoreTokenWord uint64
	Frame            ActorContextFrameV2
	WaiterWord       uint64
}

type ActorSchedulerSnapshotV2 struct {
	WorkerCount             uint32
	PreparedStackCount      uint32
	MappedStackCount        uint32
	ActiveNormalTurnCount   uint32
	ActiveCleanupTurnCount  uint32
	ClosingStackCount       uint32
	ClosedStackCount        uint32
	TerminalActivationCount uint64
	Shutdown                bool
	Queue                   SchedulerQueueSnapshotV1
}

type actorStackRecordV2 struct {
	state                 ActorStackStateV2
	slot                  *ActorSlotV1
	shadow                *ActorShadowContextV1
	actorGeneration       uint64
	normalReservationBase uint64
	previousCommitted     uint64
	previousReserved      uint64
	frame                 ActorContextFrameV2
	frameValid            bool
	runningWorker         uint32
	terminalActivations   uint32
	pendingAction         ActorHandoffActionV2
	descriptor            ActorShadowReactorDescriptorV2
	p68PendingClaimV3     SchedulerQueueClaimV1
	p68HeldReasonV3       uint32
}

// ActorSchedulerV2 owns scheduler transitions only. It consumes an existing
// Kernel queue and existing Kernel WorkerLocal rows. It creates no goroutine,
// OS thread, reactor, ticket pool, queue, Memory domain, or stack mapping.
type ActorSchedulerV2 struct {
	mu sync.Mutex

	owner   *ActorRuntimeOwnerV1
	queue   *SchedulerQueueV1
	workers []*runtimeabi.WorkerLocalV1
	stacks  [ActorTaskRecordCountV1]actorStackRecordV2

	descriptorGeneration uint64
	runSequence          uint64
	shutdown             bool
	turnSelectionV3      actorTurnSelectionV3
	p68FailStoppedV3     bool
}

func NewActorSchedulerV2(
	owner *ActorRuntimeOwnerV1,
	queue *SchedulerQueueV1,
	workers []*runtimeabi.WorkerLocalV1,
) (*ActorSchedulerV2, error) {
	if owner == nil || owner.RegistryV1() == nil || queue == nil ||
		len(workers) == 0 || len(workers) > SchedulerMaximumWorkersV1 {
		return nil, fmt.Errorf("ACTORSCHED2001 scheduler Kernel bindings are invalid")
	}
	queueSnapshot := queue.SnapshotV1()
	if queueSnapshot.WorkerCount != uint32(len(workers)) ||
		!queueSnapshot.NonExecutable || queueSnapshot.PromotionEligible {
		return nil, fmt.Errorf("ACTORSCHED2002 queue control does not match WorkerLocal rows")
	}
	seenPhysicalIDs := make(map[uint64]struct{}, len(workers))
	bound := append([]*runtimeabi.WorkerLocalV1(nil), workers...)
	for index, worker := range bound {
		if worker == nil || worker.Self != uint64(uintptr(unsafe.Pointer(worker))) ||
			worker.PhysicalID == 0 || worker.PhysicalID&(uint64(1)<<63) != 0 ||
			worker.ABIVersion != runtimeabi.ExecutionKernelABIVersionV1 ||
			worker.StructBytes != runtimeabi.WorkerLocalBytesV1 ||
			worker.SchedulerRSP == 0 || worker.SchedulerRSP&15 != 0 ||
			worker.CurrentActor != 0 || worker.HandoffActor != 0 ||
			worker.ShadowContextPtr == 0 || worker.ShadowContextGeneration == 0 {
			return nil, fmt.Errorf("ACTORSCHED2003 WorkerLocal %d is not scheduler-ready", index+1)
		}
		if _, exists := seenPhysicalIDs[worker.PhysicalID]; exists {
			return nil, fmt.Errorf("ACTORSCHED2004 duplicate physical worker identity")
		}
		seenPhysicalIDs[worker.PhysicalID] = struct{}{}
	}
	if err := queue.bindExecutableRuntimeV2(); err != nil {
		return nil, fmt.Errorf("ACTORSCHED2002 executable queue bind: %w", err)
	}
	return &ActorSchedulerV2{owner: owner, queue: queue, workers: bound}, nil
}

func (scheduler *ActorSchedulerV2) PrepareActorStackV2(
	input ActorStackAdmissionV2,
) (ActorShadowReactorDescriptorV2, error) {
	if scheduler == nil {
		return ActorShadowReactorDescriptorV2{}, fmt.Errorf("ACTORSCHED2005 scheduler is missing")
	}
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	if scheduler.shutdown || scheduler.p68FailStoppedV3 || input.OwnerWorkerID == 0 ||
		int(input.OwnerWorkerID) > len(scheduler.workers) {
		return ActorShadowReactorDescriptorV2{},
			fmt.Errorf("ACTORSCHED2006 stack admission owner is invalid")
	}
	record, stack, err := scheduler.stackRecordLockedV2(input.Ordinal, input.ActorGeneration)
	if err != nil {
		return ActorShadowReactorDescriptorV2{}, err
	}
	state, flags, lifecycleGeneration, ok := DecodeActorLifecycleWordV1(
		record.Slot.LifecycleWord.Load(),
	)
	if !ok || state != ActorLifecycleReadyV1 || flags != 0 ||
		record.Slot.ContextRSP != 0 || record.Slot.ContextGeneration != 0 ||
		record.Slot.StackBase != 0 || record.Slot.StackBytes != 0 ||
		stack.state != ActorStackFreeV2 || stack.slot != nil {
		return ActorShadowReactorDescriptorV2{},
			fmt.Errorf("ACTORSCHED2007 Actor is not a fresh READY stack owner")
	}
	if err := validateNormalStackReservationV2(input.NormalReservationBase); err != nil {
		return ActorShadowReactorDescriptorV2{}, err
	}
	shadow, err := scheduler.owner.shadow.LookupV1(
		input.Ordinal,
		input.ActorGeneration,
		scheduler.owner.mappingGeneration,
		0,
	)
	if err != nil || shadow.StateFlags.Load() != uint64(ActorShadowFreeV1) ||
		!actorShadowPayloadZeroV1(shadow) {
		return ActorShadowReactorDescriptorV2{},
			fmt.Errorf("ACTORSCHED2008 Actor shadow row is not canonical FREE")
	}
	committedDelta := ActorNormalStackBytesV2 + ActorShadowStackExtentBytesV1
	reservedDelta := ActorNormalStackReservationBytesV2 + ActorShadowStackExtentBytesV1
	if record.Slot.CommittedCharge > math.MaxUint64-committedDelta ||
		record.Slot.ReservedVirtualCharge > math.MaxUint64-reservedDelta {
		return ActorShadowReactorDescriptorV2{},
			fmt.Errorf("ACTORSCHED2009 stack admission charge overflows")
	}
	if scheduler.descriptorGeneration == math.MaxUint64 {
		return ActorShadowReactorDescriptorV2{},
			fmt.Errorf("ACTORSCHED2010 reactor descriptor generation is exhausted")
	}
	scheduler.descriptorGeneration++
	descriptor := ActorShadowReactorDescriptorV2{
		Operation:             ActorShadowMapV2,
		DescriptorGeneration:  scheduler.descriptorGeneration,
		Ordinal:               input.Ordinal,
		OwnerWorkerID:         input.OwnerWorkerID,
		ActorGeneration:       input.ActorGeneration,
		LifecycleGeneration:   lifecycleGeneration,
		MapInstanceGeneration: shadow.MapInstanceGeneration,
		ContextGeneration:     0,
		ActorDomainHandle:     record.Slot.MemoryDomainHandle,
		SlotPointer:           uint64(uintptr(unsafe.Pointer(&record.Slot))),
		NormalReservationBase: input.NormalReservationBase,
		NormalStackBase:       input.NormalReservationBase + ActorNormalStackGuardBytesV2,
		NormalStackBytes:      ActorNormalStackBytesV2,
		ShadowExtent:          ActorShadowStackExtentBytesV1,
		ResultBytes:           ActorShadowReactorResultBytesV2,
	}
	if err := validateActorShadowDescriptorV2(descriptor); err != nil {
		return ActorShadowReactorDescriptorV2{}, err
	}
	if !shadow.StateFlags.CompareAndSwap(
		uint64(ActorShadowFreeV1),
		uint64(ActorShadowPreparingV1),
	) {
		return ActorShadowReactorDescriptorV2{},
			fmt.Errorf("ACTORSCHED2011 Actor shadow FREE-to-PREPARING CAS lost")
	}
	stack.state = ActorStackPreparingV2
	stack.slot = &record.Slot
	stack.shadow = shadow
	stack.actorGeneration = input.ActorGeneration
	stack.normalReservationBase = input.NormalReservationBase
	stack.previousCommitted = record.Slot.CommittedCharge
	stack.previousReserved = record.Slot.ReservedVirtualCharge
	stack.descriptor = descriptor
	record.Slot.CommittedCharge += committedDelta
	record.Slot.ReservedVirtualCharge += reservedDelta
	return descriptor, nil
}

func validateNormalStackReservationV2(base uint64) error {
	if base < uint64(1)<<32 || base%ActorNormalStackGuardBytesV2 != 0 ||
		base > math.MaxUint64-ActorNormalStackReservationBytesV2 {
		return fmt.Errorf("ACTORSCHED2012 normal stack/guard reservation is invalid")
	}
	return nil
}

func validateActorShadowDescriptorV2(descriptor ActorShadowReactorDescriptorV2) error {
	if (descriptor.Operation != ActorShadowMapV2 && descriptor.Operation != ActorShadowUnmapV2) ||
		descriptor.DescriptorGeneration == 0 || descriptor.ActorGeneration == 0 ||
		descriptor.LifecycleGeneration == 0 || descriptor.MapInstanceGeneration == 0 ||
		descriptor.ActorDomainHandle == 0 || descriptor.SlotPointer == 0 ||
		descriptor.OwnerWorkerID == 0 || descriptor.ResultBytes != ActorShadowReactorResultBytesV2 ||
		descriptor.FileDescriptor != 0 || descriptor.EpollRegistration != 0 ||
		descriptor.IPCHandle != 0 || descriptor.PinHandle != 0 ||
		descriptor.NormalStackBytes != ActorNormalStackBytesV2 ||
		descriptor.ShadowExtent != ActorShadowStackExtentBytesV1 {
		return fmt.Errorf("ACTORSCHED2013 shadow reactor descriptor is invalid")
	}
	if err := validateNormalStackReservationV2(descriptor.NormalReservationBase); err != nil ||
		descriptor.NormalStackBase != descriptor.NormalReservationBase+ActorNormalStackGuardBytesV2 {
		return fmt.Errorf("ACTORSCHED2014 descriptor normal stack geometry is invalid")
	}
	if descriptor.Operation == ActorShadowMapV2 && descriptor.ShadowBase != 0 {
		return fmt.Errorf("ACTORSCHED2015 SHADOW_MAP descriptor exposes a result base")
	}
	if descriptor.Operation == ActorShadowUnmapV2 &&
		(descriptor.ShadowBase < uint64(1)<<32 ||
			descriptor.ShadowBase%ActorNormalStackGuardBytesV2 != 0) {
		return fmt.Errorf("ACTORSCHED2016 SHADOW_UNMAP range is invalid")
	}
	return nil
}

func (scheduler *ActorSchedulerV2) CompleteActorStackAdmissionV2(
	descriptor ActorShadowReactorDescriptorV2,
	result ActorShadowMapResultV2,
) error {
	if scheduler == nil {
		return fmt.Errorf("ACTORSCHED2017 scheduler is missing")
	}
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	if scheduler.p68FailStoppedV3 {
		return fmt.Errorf("ACTORSCHED2088 P68 scheduler is fail-stopped")
	}
	_, stack, err := scheduler.stackRecordLockedV2(descriptor.Ordinal, descriptor.ActorGeneration)
	if err != nil {
		return err
	}
	if stack.state != ActorStackPreparingV2 || stack.descriptor != descriptor ||
		descriptor.Operation != ActorShadowMapV2 || result.DescriptorGeneration != descriptor.DescriptorGeneration ||
		result.Status != 0 || !result.VMShadowStack ||
		result.ShadowExtent != ActorShadowStackExtentBytesV1 ||
		result.ShadowBase < uint64(1)<<32 ||
		result.ShadowBase%ActorNormalStackGuardBytesV2 != 0 ||
		result.ShadowBase > math.MaxUint64-result.ShadowExtent ||
		result.SavedSSP != result.ShadowBase+result.ShadowExtent ||
		result.RestoreTokenWord != result.SavedSSP|1 ||
		result.RestoreTokenWord&2 != 0 {
		return fmt.Errorf("ACTORSCHED2018 SHADOW_MAP result is invalid")
	}
	shadow := stack.shadow
	if shadow == nil || shadow.StateFlags.Load() != uint64(ActorShadowPreparingV1) ||
		shadow.SlotGeneration != descriptor.ActorGeneration ||
		shadow.MapInstanceGeneration != descriptor.MapInstanceGeneration ||
		shadow.ContextGeneration != 0 || !actorShadowPayloadZeroV1(shadow) {
		return fmt.Errorf("ACTORSCHED2019 PREPARING shadow identity changed")
	}
	ticket, err := scheduler.owner.schedulerActivationTicketV2(
		descriptor.Ordinal,
		descriptor.ActorGeneration,
	)
	if err != nil {
		return fmt.Errorf("ACTORSCHED2021 resolve prebound activation ticket: %w", err)
	}
	if err := scheduler.queue.attachExecutablePreboundTicketV2(stack.slot, ticket); err != nil {
		return fmt.Errorf("ACTORSCHED2021 attach prebound activation ticket: %w", err)
	}
	shadow.ShadowBase = result.ShadowBase
	shadow.ShadowExtent = result.ShadowExtent
	shadow.SavedSSP = result.SavedSSP
	shadow.RestoreTokenAddr = result.SavedSSP - 8
	if !shadow.StateFlags.CompareAndSwap(
		uint64(ActorShadowPreparingV1),
		uint64(ActorShadowTokenReadyV1),
	) {
		return fmt.Errorf("ACTORSCHED2020 PREPARING-to-TOKEN_READY CAS lost")
	}
	stack.slot.StackBase = descriptor.NormalStackBase
	stack.slot.StackBytes = descriptor.NormalStackBytes
	stack.slot.ContextRSP = 0
	stack.slot.ContextGeneration = 0
	stack.state = ActorStackTokenReadyV2
	return nil
}

func (scheduler *ActorSchedulerV2) AbortActorStackAdmissionV2(
	descriptor ActorShadowReactorDescriptorV2,
) error {
	if scheduler == nil {
		return fmt.Errorf("ACTORSCHED2022 scheduler is missing")
	}
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	_, stack, err := scheduler.stackRecordLockedV2(descriptor.Ordinal, descriptor.ActorGeneration)
	if err != nil {
		return err
	}
	if stack.state != ActorStackPreparingV2 || stack.descriptor != descriptor ||
		stack.shadow == nil || stack.shadow.StateFlags.Load() != uint64(ActorShadowPreparingV1) ||
		stack.shadow.ContextGeneration != 0 || !actorShadowPayloadZeroV1(stack.shadow) {
		return fmt.Errorf("ACTORSCHED2023 stack admission is not abortable PREPARING")
	}
	if !stack.shadow.StateFlags.CompareAndSwap(
		uint64(ActorShadowPreparingV1),
		uint64(ActorShadowFreeV1),
	) {
		return fmt.Errorf("ACTORSCHED2024 PREPARING-to-FREE rollback CAS lost")
	}
	stack.slot.CommittedCharge = stack.previousCommitted
	stack.slot.ReservedVirtualCharge = stack.previousReserved
	*stack = actorStackRecordV2{}
	return nil
}

func (scheduler *ActorSchedulerV2) PublishActorReadyV2(
	ordinal uint32,
	actorGeneration uint64,
) (SchedulerQueuePublicationV1, error) {
	if scheduler == nil {
		return SchedulerQueuePublicationV1{}, fmt.Errorf("ACTORSCHED2025 scheduler is missing")
	}
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	if scheduler.p68FailStoppedV3 {
		return SchedulerQueuePublicationV1{}, fmt.Errorf("ACTORSCHED2088 P68 scheduler is fail-stopped")
	}
	_, stack, err := scheduler.stackRecordLockedV2(ordinal, actorGeneration)
	if err != nil {
		return SchedulerQueuePublicationV1{}, err
	}
	if scheduler.shutdown || stack.state != ActorStackTokenReadyV2 || stack.slot == nil {
		return SchedulerQueuePublicationV1{},
			fmt.Errorf("ACTORSCHED2026 Actor stack is not publication-ready")
	}
	return scheduler.queue.publishExecutableV2(
		stack.slot,
		actorGeneration,
		SchedulerQueueInitialReadyV1,
		0,
	)
}

func (scheduler *ActorSchedulerV2) PublishActorWakeV2(
	ordinal uint32,
	actorGeneration uint64,
	source SchedulerQueueSourceV1,
) (SchedulerQueuePublicationV1, error) {
	if scheduler == nil {
		return SchedulerQueuePublicationV1{}, fmt.Errorf("ACTORSCHED2027 scheduler is missing")
	}
	if source != SchedulerQueueExternalWakeV1 && source != SchedulerQueueReactorWakeV1 {
		return SchedulerQueuePublicationV1{},
			fmt.Errorf("ACTORSCHED2028 wake source is not external/reactor")
	}
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	if scheduler.p68FailStoppedV3 {
		return SchedulerQueuePublicationV1{}, fmt.Errorf("ACTORSCHED2088 P68 scheduler is fail-stopped")
	}
	_, stack, err := scheduler.stackRecordLockedV2(ordinal, actorGeneration)
	if err != nil {
		return SchedulerQueuePublicationV1{}, err
	}
	if stack.state != ActorStackTokenReadyV2 && stack.state != ActorStackActiveV2 {
		return SchedulerQueuePublicationV1{},
			fmt.Errorf("ACTORSCHED2029 wake does not name a live Actor stack")
	}
	return scheduler.queue.publishExecutableV2(stack.slot, actorGeneration, source, 0)
}

func (scheduler *ActorSchedulerV2) claimNextV2Locked(
	workerID uint32,
) (SchedulerQueueClaimV1, error) {
	return scheduler.queue.claimNextWithLifecycleV1(
		workerID,
		validSchedulerPublishedLifecycleV2,
		true,
	)
}

func validSchedulerPublishedLifecycleV2(ticket *schedulerTicketRecordV1) bool {
	if ticket == nil || ticket.slot == nil {
		return false
	}
	state, flags, generation, ok := DecodeActorLifecycleWordV1(ticket.slot.LifecycleWord.Load())
	if !ok || generation != ticket.descriptor.preclaimActivationGeneration {
		return false
	}
	if ticket.descriptor.source == SchedulerQueueNonRunningCleanupV1 {
		want := uint16(actorLifecycleQueuedMaskV1 | actorLifecycleCancelMaskV1 |
			actorLifecycleTerminalMaskV1)
		return state == ActorLifecycleCleanupScheduledV1 && flags == want
	}
	ordinary := uint16(actorLifecycleQueuedMaskV1)
	terminal := ordinary | uint16(actorLifecycleCancelMaskV1|actorLifecycleTerminalMaskV1)
	return state == ActorLifecycleScheduledV1 && (flags == ordinary || flags == terminal)
}

func validSchedulerClaimSuccessorLifecycleV2(ticket *schedulerTicketRecordV1) bool {
	if ticket == nil || ticket.slot == nil ||
		ticket.descriptor.preclaimActivationGeneration >= actorLifecycleGenerationMaxV1 {
		return false
	}
	state, flags, generation, ok := DecodeActorLifecycleWordV1(ticket.slot.LifecycleWord.Load())
	if !ok || generation != ticket.descriptor.preclaimActivationGeneration+1 {
		return false
	}
	workerID := uint32((uint64(flags) & actorLifecycleWorkerMaskV1) >> 9)
	if workerID == 0 {
		return false
	}
	workerFlags := uint16(uint64(workerID) << 9)
	if ticket.descriptor.source == SchedulerQueueNonRunningCleanupV1 {
		want := uint16(actorLifecycleCancelMaskV1 | actorLifecycleTerminalMaskV1 |
			actorLifecycleCleanupMaskV1)
		return state == ActorLifecycleCleanupRunningV1 && flags == workerFlags|want
	}
	if state == ActorLifecycleRunningV1 {
		return flags == workerFlags
	}
	want := uint16(actorLifecycleCancelMaskV1 | actorLifecycleTerminalMaskV1 |
		actorLifecycleCleanupMaskV1)
	return state == ActorLifecycleCleanupRunningV1 && flags == workerFlags|want
}

func (scheduler *ActorSchedulerV2) ClaimActorTurnV2(workerID uint32) (ActorTurnV2, error) {
	return scheduler.claimActorTurnWithSelectionV3(workerID, actorTurnLegacyV3)
}

func (scheduler *ActorSchedulerV2) claimActorTurnWithSelectionV3(
	workerID uint32,
	selection actorTurnSelectionV3,
) (ActorTurnV2, error) {
	if scheduler == nil {
		return ActorTurnV2{}, fmt.Errorf("ACTORSCHED2030 scheduler is missing")
	}
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	if scheduler.p68FailStoppedV3 {
		return ActorTurnV2{}, fmt.Errorf("ACTORSCHED2088 P68 scheduler is fail-stopped")
	}
	if selection != actorTurnLegacyV3 && selection != actorTurnP68NativeV3 {
		return ActorTurnV2{}, fmt.Errorf("ACTORSCHED2079 turn selection is invalid")
	}
	if scheduler.turnSelectionV3 != 0 && scheduler.turnSelectionV3 != selection {
		return ActorTurnV2{}, fmt.Errorf("ACTORSCHED2079 scheduler turn selection changed")
	}
	worker, err := scheduler.workerLockedV2(workerID)
	if err != nil {
		return ActorTurnV2{}, err
	}
	if scheduler.shutdown || worker.CurrentActor != 0 || worker.HandoffActor != 0 {
		return ActorTurnV2{}, fmt.Errorf("ACTORSCHED2031 worker already owns a turn/handoff")
	}
	var claim SchedulerQueueClaimV1
	if selection == actorTurnP68NativeV3 {
		claim, err = scheduler.claimNextP68V3Locked(workerID)
	} else {
		claim, err = scheduler.claimNextV2Locked(workerID)
	}
	if err != nil {
		return ActorTurnV2{}, err
	}
	// A post-consumption P68 error cannot be recovered by returning a new turn.
	// Stop every later scheduler admission until the selected native coordinator
	// takes its mandatory fatal path. Before consumption, the queue stays intact.
	completedClaim := false
	if selection == actorTurnP68NativeV3 {
		defer func() {
			if !completedClaim {
				scheduler.p68FailStoppedV3 = true
			}
		}()
	}
	scheduler.turnSelectionV3 = selection
	if claim.ActorSlot == 0 {
		return ActorTurnV2{}, fmt.Errorf("ACTORSCHED2032 queue claim has zero Actor slot")
	}
	ordinal := claim.ActorSlot - 1
	_, stack, err := scheduler.stackRecordLockedV2(ordinal, claim.ActorGeneration)
	if err != nil {
		return ActorTurnV2{}, err
	}
	from := stack.slot.LifecycleWord.Load()
	state, flags, activationGeneration, ok := DecodeActorLifecycleWordV1(from)
	if !ok || activationGeneration != claim.PreclaimActivationGeneration ||
		activationGeneration == actorLifecycleGenerationMaxV1 {
		return ActorTurnV2{}, fmt.Errorf("ACTORSCHED2033 claim lifecycle identity is stale")
	}
	kind := ActorTurnNormalV2
	terminalRedirect := false
	var targetState ActorLifecycleStateV1
	var targetFlags uint16
	workerFlags := uint16(uint64(workerID) << 9)
	if claim.Source == SchedulerQueueNonRunningCleanupV1 {
		kind = ActorTurnCleanupV2
		want := uint16(actorLifecycleQueuedMaskV1 | actorLifecycleCancelMaskV1 |
			actorLifecycleTerminalMaskV1)
		if state != ActorLifecycleCleanupScheduledV1 || flags != want ||
			stack.state != ActorStackTokenReadyV2 {
			return ActorTurnV2{}, fmt.Errorf("ACTORSCHED2034 cleanup claim is invalid")
		}
		targetState = ActorLifecycleCleanupRunningV1
		targetFlags = workerFlags | uint16(actorLifecycleCancelMaskV1|
			actorLifecycleTerminalMaskV1|actorLifecycleCleanupMaskV1)
	} else {
		ordinaryFlags := uint16(actorLifecycleQueuedMaskV1)
		terminalFlags := ordinaryFlags | uint16(actorLifecycleCancelMaskV1|actorLifecycleTerminalMaskV1)
		if state != ActorLifecycleScheduledV1 ||
			(flags != ordinaryFlags && flags != terminalFlags) ||
			stack.state != ActorStackTokenReadyV2 {
			return ActorTurnV2{}, fmt.Errorf("ACTORSCHED2035 normal claim is invalid")
		}
		if flags == terminalFlags {
			if stack.terminalActivations >= ActorMaximumTerminalActivationsV2 ||
				!terminalTicketWithinBoundV2(claim.TicketHandle) {
				return ActorTurnV2{},
					fmt.Errorf("ACTORSCHED2035 terminal redirect exceeds the frozen bound")
			}
			kind = ActorTurnCleanupV2
			terminalRedirect = true
			targetState = ActorLifecycleCleanupRunningV1
			targetFlags = workerFlags | uint16(actorLifecycleCancelMaskV1|
				actorLifecycleTerminalMaskV1|actorLifecycleCleanupMaskV1)
		} else {
			targetState = ActorLifecycleRunningV1
			targetFlags = workerFlags
		}
	}
	to, err := EncodeActorLifecycleWordV1(targetState, targetFlags, activationGeneration+1)
	if err != nil || stack.slot.CompareAndSwapLifecycleV1(from, to) != nil {
		return ActorTurnV2{}, fmt.Errorf("ACTORSCHED2036 exclusive RUNNING claim CAS lost")
	}
	if selection == actorTurnLegacyV3 || kind == ActorTurnCleanupV2 {
		_, _, err = scheduler.queue.completeClaimWithLifecycleV1(
			claim,
			validSchedulerClaimSuccessorLifecycleV2,
			true,
		)
		if err != nil {
			return ActorTurnV2{}, fmt.Errorf("ACTORSCHED2037 complete queue claim: %w", err)
		}
	}
	if terminalRedirect {
		stack.terminalActivations++
	}
	turn := ActorTurnV2{
		Kind:                 kind,
		Ordinal:              ordinal,
		ActorGeneration:      claim.ActorGeneration,
		ActivationGeneration: activationGeneration + 1,
		ContextGeneration:    stack.slot.ContextGeneration,
		WorkerID:             workerID,
		claim:                claim,
	}
	if kind == ActorTurnCleanupV2 {
		if err := validateActorShadowTokenReadyV2(stack); err != nil {
			return ActorTurnV2{}, err
		}
		stack.state = ActorStackCleanupV2
		stack.runningWorker = workerID
		worker.HandoffActor = uint64(uintptr(unsafe.Pointer(stack.slot)))
		worker.HandoffLifecycleWord = to
		worker.HandoffAction = uint32(ActorHandoffCleanupV2)
		worker.HandoffEpoch.Add(1)
		completedClaim = true
		return turn, nil
	}
	if stack.slot.CleanupPending.Load() != 0 {
		if selection == actorTurnP68NativeV3 && kind == ActorTurnNormalV2 {
			if _, _, err := scheduler.queue.completeClaimWithLifecycleV1(
				claim, validSchedulerClaimSuccessorLifecycleV2, true,
			); err != nil {
				return ActorTurnV2{}, fmt.Errorf("ACTORSCHED2037 complete P68 redirected claim: %w", err)
			}
		}
		if _, err := scheduler.markRunningTerminalLockedV2(stack, workerID, stack.slot.TerminalReason); err != nil {
			return ActorTurnV2{}, err
		}
		if _, err := scheduler.publishRunningCleanupLockedV2(stack, workerID); err != nil {
			return ActorTurnV2{}, err
		}
		turn.Kind = ActorTurnRedirectedV2
		completedClaim = true
		return turn, nil
	}
	var fresh bool
	if selection == actorTurnP68NativeV3 {
		fresh, err = scheduler.validateP68TurnContextLockedV3(stack, turn.ActivationGeneration)
	} else {
		fresh, err = scheduler.validateTurnContextLockedV2(stack)
	}
	if err != nil {
		return ActorTurnV2{}, err
	}
	if fresh {
		if selection == actorTurnLegacyV3 {
			if stack.slot.DispatchCount == math.MaxUint64 {
				return ActorTurnV2{}, fmt.Errorf("ACTORSCHED2038 fresh dispatch counter is exhausted")
			}
			stack.slot.DispatchCount++
		}
	} else {
		turn.Frame = stack.frame
	}
	if !stack.shadow.StateFlags.CompareAndSwap(
		uint64(ActorShadowTokenReadyV1),
		uint64(ActorShadowActiveNoTokenV1),
	) {
		return ActorTurnV2{}, fmt.Errorf("ACTORSCHED2039 Actor token claim CAS lost")
	}
	stack.shadow.RestoreTokenAddr = 0
	stack.state = ActorStackActiveV2
	stack.runningWorker = workerID
	scheduler.runSequence++
	stack.slot.LastRunSequence = scheduler.runSequence
	stack.slot.SafePointCount = 0
	worker.CurrentActor = uint64(uintptr(unsafe.Pointer(stack.slot)))
	worker.HandoffPayloadPtr = uint64(uintptr(unsafe.Pointer(stack.shadow)))
	worker.HandoffPayloadBytes = ActorShadowContextBytesV1
	worker.HandoffCompletionWord = stack.slot.ContextGeneration
	turn.Fresh = fresh
	if selection == actorTurnP68NativeV3 {
		if fresh {
			stack.p68PendingClaimV3 = claim
		} else {
			if _, _, err := scheduler.queue.completeClaimWithLifecycleV1(
				claim, validSchedulerClaimSuccessorLifecycleV2, true,
			); err != nil {
				return ActorTurnV2{}, fmt.Errorf("ACTORSCHED2037 complete P68 resume claim: %w", err)
			}
		}
	}
	completedClaim = true
	return turn, nil
}

func terminalTicketWithinBoundV2(handle uint64) bool {
	generation, _, ok := runtimeabi.DecodeKernelHandleV1(handle)
	if !ok || generation == math.MaxUint32 {
		return false
	}
	if generation < runtimeabi.ActivationTerminalFirstV1 {
		return true
	}
	return uint64(generation-runtimeabi.ActivationTerminalFirstV1) <
		ActorMaximumTerminalActivationsV2
}

func (scheduler *ActorSchedulerV2) validateTurnContextLockedV2(
	stack *actorStackRecordV2,
) (bool, error) {
	if stack == nil || stack.slot == nil || stack.shadow == nil ||
		stack.runningWorker != 0 || stack.slot.StackBytes != ActorNormalStackBytesV2 ||
		stack.slot.StackBase != stack.normalReservationBase+ActorNormalStackGuardBytesV2 ||
		stack.shadow.StateFlags.Load() != uint64(ActorShadowTokenReadyV1) ||
		stack.shadow.SlotGeneration != stack.actorGeneration ||
		stack.shadow.MapInstanceGeneration == 0 ||
		stack.shadow.ContextGeneration != stack.slot.ContextGeneration {
		return false, fmt.Errorf("ACTORSCHED2040 normal/shadow context identity is split")
	}
	if err := validateActorShadowTokenReadyV2(stack); err != nil {
		return false, err
	}
	if stack.slot.ContextRSP == 0 && stack.slot.ContextGeneration == 0 {
		if stack.frameValid || stack.slot.DispatchCount != uint64(stack.slot.RestartCount) {
			return false, fmt.Errorf("ACTORSCHED2041 fresh-incarnation discriminator is invalid")
		}
		return true, nil
	}
	if stack.slot.ContextRSP == 0 || stack.slot.ContextGeneration == 0 || !stack.frameValid ||
		stack.frame.ResumeRIP == 0 ||
		stack.slot.DispatchCount != uint64(stack.slot.RestartCount)+1 ||
		!validActorNormalRSPV2(stack.slot, stack.slot.ContextRSP) {
		return false, fmt.Errorf("ACTORSCHED2042 resume/migration context is invalid")
	}
	return false, nil
}

func validateActorShadowTokenReadyV2(stack *actorStackRecordV2) error {
	if stack == nil || stack.shadow == nil ||
		stack.shadow.StateFlags.Load() != uint64(ActorShadowTokenReadyV1) ||
		stack.shadow.ShadowBase < uint64(1)<<32 ||
		stack.shadow.ShadowBase%ActorNormalStackGuardBytesV2 != 0 ||
		stack.shadow.ShadowExtent != ActorShadowStackExtentBytesV1 ||
		stack.shadow.ShadowBase > math.MaxUint64-stack.shadow.ShadowExtent ||
		stack.shadow.SavedSSP <= stack.shadow.ShadowBase ||
		stack.shadow.SavedSSP > stack.shadow.ShadowBase+stack.shadow.ShadowExtent ||
		stack.shadow.SavedSSP&7 != 0 ||
		stack.shadow.RestoreTokenAddr != stack.shadow.SavedSSP-8 {
		return fmt.Errorf("ACTORSCHED2043 Actor TOKEN_READY range/token is invalid")
	}
	return nil
}

func validActorNormalRSPV2(slot *ActorSlotV1, rsp uint64) bool {
	if slot == nil || slot.StackBytes != ActorNormalStackBytesV2 ||
		slot.StackBase > math.MaxUint64-slot.StackBytes || rsp&7 != 0 ||
		rsp < slot.StackBase || rsp > slot.StackBase+slot.StackBytes {
		return false
	}
	return rsp <= slot.StackBase+slot.StackBytes-ActorContextFrameBytesV2
}

func (scheduler *ActorSchedulerV2) HandoffActorV2(
	turn ActorTurnV2,
	handoff ActorHandoffV2,
) (handoffErr error) {
	if scheduler == nil {
		return fmt.Errorf("ACTORSCHED2044 scheduler is missing")
	}
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	p68Committed := false
	defer func() {
		if p68Committed && handoffErr != nil {
			scheduler.p68FailStoppedV3 = true
		}
	}()
	if scheduler.p68FailStoppedV3 {
		return fmt.Errorf("ACTORSCHED2088 P68 scheduler is fail-stopped")
	}
	if handoff.Action != ActorHandoffRescheduleV2 && handoff.Action != ActorHandoffWaitV2 &&
		handoff.Action != ActorHandoffTerminateV2 {
		return fmt.Errorf("ACTORSCHED2045 Actor handoff action is invalid")
	}
	worker, err := scheduler.workerLockedV2(turn.WorkerID)
	if err != nil {
		return err
	}
	_, stack, err := scheduler.stackRecordLockedV2(turn.Ordinal, turn.ActorGeneration)
	if err != nil {
		return err
	}
	actorPointer := uint64(uintptr(unsafe.Pointer(stack.slot)))
	if turn.Kind != ActorTurnNormalV2 || turn.ActivationGeneration == 0 ||
		stack.state != ActorStackActiveV2 || stack.runningWorker != turn.WorkerID ||
		worker.CurrentActor != actorPointer || stack.shadow == nil ||
		stack.shadow.StateFlags.Load() != uint64(ActorShadowActiveNoTokenV1) ||
		stack.shadow.RestoreTokenAddr != 0 ||
		stack.shadow.ContextGeneration != stack.slot.ContextGeneration ||
		stack.slot.ContextGeneration == math.MaxUint64 {
		return fmt.Errorf("ACTORSCHED2046 active Actor handoff identity is invalid")
	}
	if scheduler.turnSelectionV3 == actorTurnP68NativeV3 &&
		stack.slot.DispatchCount != 1 {
		return fmt.Errorf("ACTORSCHED2080 native validator has not published dispatch count one")
	}
	current := stack.slot.LifecycleWord.Load()
	state, flags, activationGeneration, ok := DecodeActorLifecycleWordV1(current)
	boundWorker := uint32((uint64(flags) & actorLifecycleWorkerMaskV1) >> 9)
	if !ok || state != ActorLifecycleRunningV1 || boundWorker != turn.WorkerID ||
		activationGeneration != turn.ActivationGeneration ||
		!validActorNormalRSPV2(stack.slot, handoff.SavedRSP) ||
		handoff.Frame.ResumeRIP == 0 ||
		handoff.SavedSSP <= stack.shadow.ShadowBase ||
		handoff.SavedSSP > stack.shadow.ShadowBase+stack.shadow.ShadowExtent ||
		handoff.SavedSSP&7 != 0 ||
		handoff.RestoreTokenWord != handoff.SavedSSP|1 ||
		handoff.RestoreTokenWord&2 != 0 {
		return fmt.Errorf("ACTORSCHED2047 Actor handoff frame/token is invalid")
	}
	if scheduler.turnSelectionV3 == actorTurnP68NativeV3 &&
		stack.p68PendingClaimV3.TicketHandle != 0 {
		if stack.p68PendingClaimV3 != turn.claim {
			return fmt.Errorf("ACTORSCHED2089 P68 held activation ticket changed")
		}
		if _, _, err := scheduler.queue.completeClaimWithLifecycleV1(
			stack.p68PendingClaimV3,
			validP68HeldClaimSuccessorLifecycleV3(
				turn.WorkerID, stack.p68HeldReasonV3,
			), true,
		); err != nil {
			scheduler.p68FailStoppedV3 = true
			return fmt.Errorf("ACTORSCHED2089 complete P68 held activation ticket: %w", err)
		}
		stack.p68PendingClaimV3 = SchedulerQueueClaimV1{}
		stack.p68HeldReasonV3 = 0
	}
	p68Committed = scheduler.turnSelectionV3 == actorTurnP68NativeV3
	nextContextGeneration := stack.slot.ContextGeneration + 1
	if scheduler.turnSelectionV3 == actorTurnP68NativeV3 {
		nextContextGeneration = turn.ActivationGeneration
	}
	stack.shadow.ContextGeneration = nextContextGeneration
	stack.shadow.SavedSSP = handoff.SavedSSP
	stack.shadow.RestoreTokenAddr = handoff.SavedSSP - 8
	if !stack.shadow.StateFlags.CompareAndSwap(
		uint64(ActorShadowActiveNoTokenV1),
		uint64(ActorShadowTokenReadyV1),
	) {
		if scheduler.turnSelectionV3 == actorTurnP68NativeV3 {
			scheduler.p68FailStoppedV3 = true
		}
		return fmt.Errorf("ACTORSCHED2048 Actor ACTIVE_NO_TOKEN publication CAS lost")
	}
	stack.slot.ContextRSP = handoff.SavedRSP
	stack.slot.ContextGeneration = nextContextGeneration
	stack.frame = handoff.Frame
	stack.frameValid = true
	stack.slot.SafePointCount++
	stack.state = ActorStackTokenReadyV2
	stack.pendingAction = handoff.Action
	worker.HandoffActor = actorPointer
	worker.HandoffLifecycleWord = current
	worker.HandoffAction = uint32(handoff.Action)
	worker.HandoffEpoch.Add(1)
	worker.CurrentActor = 0

	if handoff.Action == ActorHandoffTerminateV2 || stack.slot.CleanupPending.Load() != 0 ||
		flags&uint16(actorLifecycleCancelMaskV1|actorLifecycleTerminalMaskV1) != 0 {
		if _, err := scheduler.markRunningTerminalLockedV2(
			stack,
			turn.WorkerID,
			stack.slot.TerminalReason,
		); err != nil {
			return err
		}
		if _, err := scheduler.publishRunningCleanupLockedV2(stack, turn.WorkerID); err != nil {
			stack.state = ActorStackHandoffPendingV2
			return err
		}
		scheduler.clearWorkerHandoffLockedV2(worker, stack)
		return nil
	}
	if handoff.Action == ActorHandoffWaitV2 {
		parked, err := scheduler.tryParkActorLockedV2(stack, turn.WorkerID, handoff.WaiterWord)
		if err != nil {
			return err
		}
		if parked {
			scheduler.clearWorkerHandoffLockedV2(worker, stack)
			return nil
		}
	}
	if scheduler.ordinaryTicketTerminalLockedV2(stack.slot) {
		if err := setActorTerminalReasonV2(stack.slot, ActorTerminalResourceLimitV2); err != nil {
			return err
		}
		if _, err := scheduler.markRunningTerminalLockedV2(
			stack,
			turn.WorkerID,
			ActorTerminalResourceLimitV2,
		); err != nil {
			return err
		}
		if _, err := scheduler.publishRunningCleanupLockedV2(stack, turn.WorkerID); err != nil {
			stack.state = ActorStackHandoffPendingV2
			return err
		}
	} else if _, err := scheduler.queue.publishExecutableV2(
		stack.slot,
		stack.actorGeneration,
		SchedulerQueueCurrentWorkerRescheduleV1,
		turn.WorkerID,
	); err != nil {
		stack.state = ActorStackHandoffPendingV2
		return fmt.Errorf("ACTORSCHED2049 reschedule publication: %w", err)
	}
	scheduler.clearWorkerHandoffLockedV2(worker, stack)
	return nil
}

func (scheduler *ActorSchedulerV2) PollActorSafePointV2(
	turn ActorTurnV2,
) (bool, error) {
	if scheduler == nil {
		return false, fmt.Errorf("ACTORSCHED2044 scheduler is missing")
	}
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	if scheduler.p68FailStoppedV3 {
		return false, fmt.Errorf("ACTORSCHED2088 P68 scheduler is fail-stopped")
	}
	worker, err := scheduler.workerLockedV2(turn.WorkerID)
	if err != nil {
		return false, err
	}
	_, stack, err := scheduler.stackRecordLockedV2(turn.Ordinal, turn.ActorGeneration)
	if err != nil {
		return false, err
	}
	if turn.Kind != ActorTurnNormalV2 || stack.state != ActorStackActiveV2 ||
		stack.runningWorker != turn.WorkerID ||
		worker.CurrentActor != uint64(uintptr(unsafe.Pointer(stack.slot))) {
		return false, fmt.Errorf("ACTORSCHED2044 safe point lacks exclusive RUNNING ownership")
	}
	if scheduler.turnSelectionV3 == actorTurnP68NativeV3 &&
		stack.slot.DispatchCount != 1 {
		return false, fmt.Errorf("ACTORSCHED2080 native validator has not published dispatch count one")
	}
	if stack.slot.SafePointCount == math.MaxUint64 {
		return false, fmt.Errorf("ACTORSCHED2044 safe-point counter is exhausted")
	}
	stack.slot.SafePointCount++
	_, flags, _, ok := DecodeActorLifecycleWordV1(stack.slot.LifecycleWord.Load())
	if !ok {
		return false, fmt.Errorf("ACTORSCHED2044 safe-point lifecycle is invalid")
	}
	yield := stack.slot.SafePointCount >= ActorTurnSafePointLimitV2 ||
		flags&uint16(actorLifecyclePendingMaskV1|actorLifecycleCancelMaskV1|
			actorLifecycleTerminalMaskV1) != 0 ||
		stack.slot.CleanupPending.Load() != 0 ||
		worker.HandoffAction != uint32(ActorHandoffNoneV2)
	return yield, nil
}

func (scheduler *ActorSchedulerV2) tryParkActorLockedV2(
	stack *actorStackRecordV2,
	workerID uint32,
	expectedWaiter uint64,
) (bool, error) {
	current := stack.slot.LifecycleWord.Load()
	state, flags, generation, ok := DecodeActorLifecycleWordV1(current)
	if !ok || state != ActorLifecycleRunningV1 ||
		uint32((uint64(flags)&actorLifecycleWorkerMaskV1)>>9) != workerID {
		return false, fmt.Errorf("ACTORSCHED2050 wait handoff lost RUNNING ownership")
	}
	waitState, waitKind, waitGeneration, waiterOK := DecodeActorWaiterWordV1(expectedWaiter)
	if !waiterOK || waitState != ActorWaitArmingV1 || waitKind == ActorWaitNoneV1 ||
		stack.slot.WaiterWord.Load() != expectedWaiter ||
		!validateActorWaitTargetV1(waitKind, waitGeneration, stack.slot.WaitTarget) {
		return false, fmt.Errorf("ACTORSCHED2051 wait handoff substituted waiter identity")
	}
	if flags&uint16(actorLifecyclePendingMaskV1) != 0 ||
		stack.slot.CleanupPending.Load() != 0 {
		notified, _ := EncodeActorWaiterWordV1(ActorWaitNotifiedV1, waitKind, waitGeneration)
		if !stack.slot.WaiterWord.CompareAndSwap(expectedWaiter, notified) &&
			stack.slot.WaiterWord.Load() != notified {
			return false, fmt.Errorf("ACTORSCHED2052 pending wake waiter CAS lost")
		}
		return false, nil
	}
	parked, _ := EncodeActorWaiterWordV1(ActorWaitParkedV1, waitKind, waitGeneration)
	if !stack.slot.WaiterWord.CompareAndSwap(expectedWaiter, parked) {
		return false, nil
	}
	if stack.slot.WaiterWord.Load() != parked {
		return false, nil
	}
	waiting, err := EncodeActorLifecycleWordV1(ActorLifecycleWaitingV1, 0, generation)
	if err != nil || stack.slot.CompareAndSwapLifecycleV1(current, waiting) != nil {
		return false, nil
	}
	return true, nil
}

func (scheduler *ActorSchedulerV2) RetryActorHandoffV2(turn ActorTurnV2) error {
	if scheduler == nil {
		return fmt.Errorf("ACTORSCHED2053 scheduler is missing")
	}
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	worker, err := scheduler.workerLockedV2(turn.WorkerID)
	if err != nil {
		return err
	}
	_, stack, err := scheduler.stackRecordLockedV2(turn.Ordinal, turn.ActorGeneration)
	if err != nil {
		return err
	}
	if stack.state != ActorStackHandoffPendingV2 || stack.runningWorker != turn.WorkerID ||
		worker.CurrentActor != 0 || worker.HandoffActor != uint64(uintptr(unsafe.Pointer(stack.slot))) {
		return fmt.Errorf("ACTORSCHED2054 no fail-stopped scheduler-stack handoff exists")
	}
	return fmt.Errorf("ACTORSCHED2054 post-commit scheduler-stack handoff is fail-stopped")
}

func (scheduler *ActorSchedulerV2) ordinaryTicketTerminalLockedV2(slot *ActorSlotV1) bool {
	if slot == nil || slot.ActorSlot == 0 || slot.ActorSlot > ActorTaskRecordCountV1 {
		return true
	}
	scheduler.queue.mu.Lock()
	defer scheduler.queue.mu.Unlock()
	ticket := &scheduler.queue.tickets[slot.ActorSlot-1]
	state, generation, ok := schedulerTicketControlStateV1(ticket)
	return !ok || state != SchedulerTicketDormantV1 ||
		generation >= runtimeabi.ActivationTerminalFirstV1
}

func (scheduler *ActorSchedulerV2) markRunningTerminalLockedV2(
	stack *actorStackRecordV2,
	workerID uint32,
	reason uint32,
) (uint64, error) {
	if stack == nil || stack.slot == nil {
		return 0, fmt.Errorf("ACTORSCHED2055 terminal Actor is missing")
	}
	if reason == 0 {
		reason = ActorTerminalNormalV2
	}
	if err := validateActorTerminalReasonV2(stack.slot, reason); err != nil {
		return 0, err
	}
	for {
		current := stack.slot.LifecycleWord.Load()
		state, flags, generation, ok := DecodeActorLifecycleWordV1(current)
		if !ok || state != ActorLifecycleRunningV1 ||
			uint32((uint64(flags)&actorLifecycleWorkerMaskV1)>>9) != workerID {
			return 0, fmt.Errorf("ACTORSCHED2056 terminal request lacks RUNNING ownership")
		}
		intent := uint16(actorLifecycleCancelMaskV1 | actorLifecycleTerminalMaskV1)
		terminalFlags := intent | uint16(actorLifecyclePendingMaskV1)
		if flags&terminalFlags == terminalFlags {
			stack.slot.CleanupPending.Store(1)
			if err := setActorTerminalReasonV2(stack.slot, reason); err != nil {
				return 0, err
			}
			return current, nil
		}
		terminal, err := EncodeActorLifecycleWordV1(
			ActorLifecycleRunningV1,
			flags|terminalFlags,
			generation,
		)
		if err != nil {
			return 0, err
		}
		if stack.slot.LifecycleWord.CompareAndSwap(current, terminal) {
			stack.slot.CleanupPending.Store(1)
			if err := setActorTerminalReasonV2(stack.slot, reason); err != nil {
				return 0, err
			}
			return terminal, nil
		}
	}
}

func setActorTerminalReasonV2(slot *ActorSlotV1, reason uint32) error {
	if err := validateActorTerminalReasonV2(slot, reason); err != nil {
		return err
	}
	slot.TerminalReason = reason
	return nil
}

func validateActorTerminalReasonV2(slot *ActorSlotV1, reason uint32) error {
	if slot == nil {
		return fmt.Errorf("ACTORSCHED2056 terminal reason slot is missing")
	}
	if reason < ActorTerminalNormalV2 || reason > ActorTerminalResourceLimitV2 {
		return fmt.Errorf("ACTORSCHED2056 terminal reason is outside the closed enum")
	}
	if slot.TerminalReason != 0 && slot.TerminalReason != reason {
		return fmt.Errorf("ACTORSCHED2056 terminal reason is immutable")
	}
	return nil
}

func notifyActorWaiterForTerminalV2(slot *ActorSlotV1, currentWaiterRequired bool) error {
	if slot == nil {
		return fmt.Errorf("ACTORSCHED2056 terminal waiter slot is missing")
	}
	for attempts := 0; attempts < 3; attempts++ {
		current := slot.WaiterWord.Load()
		state, kind, generation, ok := DecodeActorWaiterWordV1(current)
		if !ok {
			return fmt.Errorf("ACTORSCHED2056 terminal waiter identity is invalid")
		}
		switch state {
		case ActorWaitIdleV1:
			if kind != ActorWaitNoneV1 {
				return fmt.Errorf("ACTORSCHED2056 IDLE terminal waiter has a kind")
			}
			if currentWaiterRequired {
				return fmt.Errorf("ACTORSCHED2056 WAITING terminal Actor lacks its current waiter")
			}
			return nil
		case ActorWaitNotifiedV1:
			if !validateActorWaitTargetV1(kind, generation, slot.WaitTarget) {
				return fmt.Errorf("ACTORSCHED2056 notified terminal waiter target mismatch")
			}
			return nil
		case ActorWaitArmingV1, ActorWaitParkedV1:
			if !validateActorWaitTargetV1(kind, generation, slot.WaitTarget) {
				return fmt.Errorf("ACTORSCHED2056 terminal waiter target mismatch")
			}
			notified, _ := EncodeActorWaiterWordV1(ActorWaitNotifiedV1, kind, generation)
			if slot.WaiterWord.CompareAndSwap(current, notified) {
				return nil
			}
		default:
			return fmt.Errorf("ACTORSCHED2056 terminal waiter state is invalid")
		}
	}
	return fmt.Errorf("ACTORSCHED2056 terminal waiter CAS retry bound exceeded")
}

func (scheduler *ActorSchedulerV2) publishRunningCleanupLockedV2(
	stack *actorStackRecordV2,
	workerID uint32,
) (SchedulerQueuePublicationV1, error) {
	if stack == nil || stack.slot == nil ||
		stack.terminalActivations >= ActorMaximumTerminalActivationsV2 {
		return SchedulerQueuePublicationV1{},
			fmt.Errorf("ACTORSCHED2057 terminal activation proof bound is exhausted")
	}
	queue := scheduler.queue
	queue.mu.Lock()
	defer queue.mu.Unlock()
	ticket, state, flags, activationGeneration, lifecycleWord, err :=
		queue.validateTicketInputLockedV1(
			stack.slot,
			stack.actorGeneration,
			stack.slot.LifecycleWord.Load(),
			true,
		)
	if err != nil {
		return SchedulerQueuePublicationV1{}, err
	}
	intent := uint16(actorLifecycleCancelMaskV1 | actorLifecycleTerminalMaskV1)
	if state != ActorLifecycleRunningV1 || flags&intent != intent ||
		uint32((uint64(flags)&actorLifecycleWorkerMaskV1)>>9) != workerID {
		return SchedulerQueuePublicationV1{},
			fmt.Errorf("ACTORSCHED2058 cleanup publication lacks terminal RUNNING identity")
	}
	ticketState, ticketGeneration, ok := schedulerTicketControlStateV1(ticket)
	if !ok || ticketState != SchedulerTicketDormantV1 || ticketGeneration == math.MaxUint32 ||
		(ticketGeneration >= runtimeabi.ActivationTerminalFirstV1 &&
			uint64(ticketGeneration-runtimeabi.ActivationTerminalFirstV1) >=
				ActorMaximumTerminalActivationsV2) ||
		SchedulerQueueKindV1(stack.slot.ReadyQueueKind.Load()) != SchedulerQueueNoneV1 {
		return SchedulerQueuePublicationV1{},
			fmt.Errorf("ACTORSCHED2059 terminal activation ticket is not reusable")
	}
	if queue.nextReadySequence == math.MaxUint64 {
		return SchedulerQueuePublicationV1{},
			fmt.Errorf("ACTORSCHED2060 cleanup ready sequence is exhausted")
	}
	queueKind, ownerWorkerID, err := queue.reserveQueueCreditLockedV1(false, 0)
	if err != nil {
		return SchedulerQueuePublicationV1{}, err
	}
	dormantControl := ticket.controlLoadV1()
	reservingControl := schedulerTicketControlWordV1(SchedulerTicketReservingV1, ticketGeneration)
	if !runtimeabi.ValidKernelTicketControlTransitionV1(dormantControl, reservingControl) ||
		!ticket.controlCASV1(dormantControl, reservingControl) {
		queue.releaseQueueCreditLockedV1(queueKind, ownerWorkerID)
		return SchedulerQueuePublicationV1{},
			fmt.Errorf("ACTORSCHED2061 cleanup ticket reservation CAS lost")
	}
	if !stack.slot.ReadyQueueKind.CompareAndSwap(
		uint32(SchedulerQueueNoneV1),
		uint32(queueKind),
	) {
		queue.releaseQueueCreditLockedV1(queueKind, ownerWorkerID)
		queue.advanceRolledBackTicketLockedV1(ticket)
		return SchedulerQueuePublicationV1{},
			fmt.Errorf("ACTORSCHED2062 cleanup queue-kind reservation CAS lost")
	}
	cleanupFlags := uint16(actorLifecycleQueuedMaskV1 | actorLifecycleCancelMaskV1 |
		actorLifecycleTerminalMaskV1)
	cleanupWord, encodeErr := EncodeActorLifecycleWordV1(
		ActorLifecycleCleanupScheduledV1,
		cleanupFlags,
		activationGeneration,
	)
	if encodeErr != nil || !stack.slot.LifecycleWord.CompareAndSwap(lifecycleWord, cleanupWord) {
		if !stack.slot.ReadyQueueKind.CompareAndSwap(
			uint32(queueKind),
			uint32(SchedulerQueueNoneV1),
		) {
			panic("ACTORSCHED2063 cleanup queue-kind rollback was corrupted")
		}
		queue.releaseQueueCreditLockedV1(queueKind, ownerWorkerID)
		queue.advanceRolledBackTicketLockedV1(ticket)
		if encodeErr != nil {
			return SchedulerQueuePublicationV1{}, encodeErr
		}
		return SchedulerQueuePublicationV1{},
			fmt.Errorf("ACTORSCHED2064 cleanup lifecycle reservation CAS lost")
	}
	queue.nextReadySequence++
	stack.slot.ReadySequence = queue.nextReadySequence
	stack.slot.ReadyAge.Store(0)
	descriptor := schedulerTicketDescriptorV1{
		actorSlot:                    stack.slot.ActorSlot,
		actorGeneration:              stack.actorGeneration,
		preclaimActivationGeneration: activationGeneration,
		queueKind:                    queueKind,
		ownerWorkerID:                ownerWorkerID,
		source:                       SchedulerQueueNonRunningCleanupV1,
		nonExecutable:                false,
		promotionEligible:            false,
	}
	if !ticket.storeDescriptorV1(descriptor) {
		panic("ACTORSCHED2065 cleanup descriptor publication was corrupted")
	}
	publishedControl := schedulerTicketControlWordV1(SchedulerTicketPublishedV1, ticketGeneration)
	if !runtimeabi.ValidKernelTicketControlTransitionV1(reservingControl, publishedControl) ||
		!ticket.controlCASV1(reservingControl, publishedControl) {
		panic("ACTORSCHED2065 cleanup ticket publication was corrupted")
	}
	queue.publishReservedCellLockedV1(queueKind, ownerWorkerID, ticket.handle)
	woken := queue.wakeForPublicationLockedV1(
		queueKind,
		ownerWorkerID,
		make([]uint32, 0, queue.workerCount),
	)
	stack.terminalActivations++
	stack.state = ActorStackTokenReadyV2
	return SchedulerQueuePublicationV1{
		TicketHandle:      ticket.handle,
		QueueKind:         queueKind,
		NonExecutable:     false,
		PromotionEligible: false,
		WokenWorkers:      woken,
	}, nil
}

func (scheduler *ActorSchedulerV2) RequestActorTerminationV2(
	ordinal uint32,
	actorGeneration uint64,
	reason uint32,
) error {
	if scheduler == nil || reason < ActorTerminalNormalV2 ||
		reason > ActorTerminalResourceLimitV2 {
		return fmt.Errorf("ACTORSCHED2066 terminal request is invalid")
	}
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	_, stack, err := scheduler.stackRecordLockedV2(ordinal, actorGeneration)
	if err != nil {
		return err
	}
	current := stack.slot.LifecycleWord.Load()
	state, flags, generation, ok := DecodeActorLifecycleWordV1(current)
	if !ok {
		return fmt.Errorf("ACTORSCHED2067 terminal lifecycle is invalid")
	}
	if err := validateActorTerminalReasonV2(stack.slot, reason); err != nil {
		return err
	}
	if (state == ActorLifecycleRunningV1 || state == ActorLifecycleScheduledV1 ||
		state == ActorLifecycleWaitingV1) &&
		stack.terminalActivations >= ActorMaximumTerminalActivationsV2 {
		return fmt.Errorf("ACTORSCHED2067 terminal activation proof bound is exhausted")
	}
	switch state {
	case ActorLifecycleRunningV1:
		if err := notifyActorWaiterForTerminalV2(stack.slot, false); err != nil {
			return err
		}
		workerID := uint32((uint64(flags) & actorLifecycleWorkerMaskV1) >> 9)
		_, err := scheduler.markRunningTerminalLockedV2(stack, workerID, reason)
		if err == nil && scheduler.turnSelectionV3 == actorTurnP68NativeV3 &&
			stack.p68PendingClaimV3.TicketHandle != 0 {
			stack.p68HeldReasonV3 = reason
		}
		return err
	case ActorLifecycleScheduledV1:
		if err := notifyActorWaiterForTerminalV2(stack.slot, false); err != nil {
			return err
		}
		terminal, encodeErr := EncodeActorLifecycleWordV1(
			ActorLifecycleScheduledV1,
			flags|uint16(actorLifecycleCancelMaskV1|actorLifecycleTerminalMaskV1),
			generation,
		)
		if encodeErr != nil || stack.slot.CompareAndSwapLifecycleV1(current, terminal) != nil {
			return fmt.Errorf("ACTORSCHED2068 SCHEDULED terminal CAS lost")
		}
		if err := setActorTerminalReasonV2(stack.slot, reason); err != nil {
			return err
		}
		stack.slot.CleanupPending.Store(1)
		return nil
	case ActorLifecycleWaitingV1:
		if err := notifyActorWaiterForTerminalV2(stack.slot, true); err != nil {
			return err
		}
		terminal, err := EncodeActorLifecycleWordV1(
			ActorLifecycleWaitingV1,
			flags|uint16(actorLifecycleCancelMaskV1|actorLifecycleTerminalMaskV1),
			generation,
		)
		if err != nil || stack.slot.CompareAndSwapLifecycleV1(current, terminal) != nil {
			return fmt.Errorf("ACTORSCHED2068 WAITING terminal CAS lost")
		}
		if err := setActorTerminalReasonV2(stack.slot, reason); err != nil {
			return err
		}
		stack.slot.CleanupPending.Store(1)
		_, err = scheduler.queue.publishExecutableV2(
			stack.slot,
			actorGeneration,
			SchedulerQueueNonRunningCleanupV1,
			0,
		)
		if err != nil {
			return err
		}
		stack.terminalActivations++
		return nil
	case ActorLifecycleCleanupScheduledV1, ActorLifecycleCleanupRunningV1,
		ActorLifecycleClosedV1:
		return nil
	default:
		return fmt.Errorf("ACTORSCHED2069 lifecycle is not terminal-request-ready")
	}
}

func (scheduler *ActorSchedulerV2) BeginActorCleanupV2(
	turn ActorTurnV2,
) (ActorShadowReactorDescriptorV2, error) {
	if scheduler == nil {
		return ActorShadowReactorDescriptorV2{}, fmt.Errorf("ACTORSCHED2070 scheduler is missing")
	}
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	worker, err := scheduler.workerLockedV2(turn.WorkerID)
	if err != nil {
		return ActorShadowReactorDescriptorV2{}, err
	}
	_, stack, err := scheduler.stackRecordLockedV2(turn.Ordinal, turn.ActorGeneration)
	if err != nil {
		return ActorShadowReactorDescriptorV2{}, err
	}
	current := stack.slot.LifecycleWord.Load()
	state, flags, generation, ok := DecodeActorLifecycleWordV1(current)
	if turn.Kind != ActorTurnCleanupV2 || stack.state != ActorStackCleanupV2 ||
		stack.runningWorker != turn.WorkerID || worker.CurrentActor != 0 ||
		worker.HandoffActor != uint64(uintptr(unsafe.Pointer(stack.slot))) ||
		!ok || state != ActorLifecycleCleanupRunningV1 || generation != turn.ActivationGeneration ||
		uint32((uint64(flags)&actorLifecycleWorkerMaskV1)>>9) != turn.WorkerID {
		return ActorShadowReactorDescriptorV2{},
			fmt.Errorf("ACTORSCHED2071 scheduler-stack cleanup identity is invalid")
	}
	if err := validateActorShadowTokenReadyV2(stack); err != nil {
		return ActorShadowReactorDescriptorV2{}, err
	}
	for _, other := range scheduler.workers {
		if other.CurrentActor == uint64(uintptr(unsafe.Pointer(stack.slot))) {
			return ActorShadowReactorDescriptorV2{},
				fmt.Errorf("ACTORSCHED2072 cleanup overlaps a normal Actor turn")
		}
	}
	if scheduler.descriptorGeneration == math.MaxUint64 {
		return ActorShadowReactorDescriptorV2{},
			fmt.Errorf("ACTORSCHED2073 cleanup descriptor generation is exhausted")
	}
	if !stack.shadow.StateFlags.CompareAndSwap(
		uint64(ActorShadowTokenReadyV1),
		uint64(ActorShadowClosingV1),
	) {
		return ActorShadowReactorDescriptorV2{},
			fmt.Errorf("ACTORSCHED2074 TOKEN_READY-to-CLOSING CAS lost")
	}
	scheduler.descriptorGeneration++
	descriptor := ActorShadowReactorDescriptorV2{
		Operation:             ActorShadowUnmapV2,
		DescriptorGeneration:  scheduler.descriptorGeneration,
		Ordinal:               turn.Ordinal,
		OwnerWorkerID:         turn.WorkerID,
		ActorGeneration:       turn.ActorGeneration,
		LifecycleGeneration:   generation,
		MapInstanceGeneration: stack.shadow.MapInstanceGeneration,
		ContextGeneration:     stack.shadow.ContextGeneration,
		ActorDomainHandle:     stack.slot.MemoryDomainHandle,
		SlotPointer:           uint64(uintptr(unsafe.Pointer(stack.slot))),
		NormalReservationBase: stack.normalReservationBase,
		NormalStackBase:       stack.slot.StackBase,
		NormalStackBytes:      stack.slot.StackBytes,
		ShadowBase:            stack.shadow.ShadowBase,
		ShadowExtent:          stack.shadow.ShadowExtent,
		ResultBytes:           ActorShadowReactorResultBytesV2,
	}
	if err := validateActorShadowDescriptorV2(descriptor); err != nil {
		return ActorShadowReactorDescriptorV2{}, err
	}
	stack.slot.CleanupPending.Store(0)
	stack.state = ActorStackClosingV2
	stack.descriptor = descriptor
	return descriptor, nil
}

func (scheduler *ActorSchedulerV2) CompleteActorCleanupV2(
	descriptor ActorShadowReactorDescriptorV2,
	result ActorShadowUnmapResultV2,
) error {
	if scheduler == nil {
		return fmt.Errorf("ACTORSCHED2075 scheduler is missing")
	}
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	worker, err := scheduler.workerLockedV2(descriptor.OwnerWorkerID)
	if err != nil {
		return err
	}
	_, stack, err := scheduler.stackRecordLockedV2(descriptor.Ordinal, descriptor.ActorGeneration)
	if err != nil {
		return err
	}
	if descriptor.Operation != ActorShadowUnmapV2 || stack.state != ActorStackClosingV2 ||
		stack.descriptor != descriptor || result.DescriptorGeneration != descriptor.DescriptorGeneration ||
		result.Status != 0 || result.ShadowBase != descriptor.ShadowBase ||
		result.ShadowExtent != descriptor.ShadowExtent || stack.shadow == nil ||
		stack.shadow.StateFlags.Load() != uint64(ActorShadowClosingV1) ||
		stack.shadow.ShadowBase != descriptor.ShadowBase ||
		stack.shadow.ShadowExtent != descriptor.ShadowExtent {
		return fmt.Errorf("ACTORSCHED2076 SHADOW_UNMAP completion is invalid")
	}
	current := stack.slot.LifecycleWord.Load()
	state, _, generation, ok := DecodeActorLifecycleWordV1(current)
	if !ok || state != ActorLifecycleCleanupRunningV1 ||
		generation != descriptor.LifecycleGeneration {
		return fmt.Errorf("ACTORSCHED2077 cleanup lifecycle changed before unmap completion")
	}
	// The reactor has completed the sole unmap. Stack scrubbing is therefore
	// last, while the scheduler shadow is active and no Actor frame is resumed.
	stack.shadow.ContextGeneration = 0
	stack.shadow.ShadowBase = 0
	stack.shadow.ShadowExtent = 0
	stack.shadow.SavedSSP = 0
	stack.shadow.RestoreTokenAddr = 0
	if !stack.shadow.StateFlags.CompareAndSwap(
		uint64(ActorShadowClosingV1),
		uint64(ActorShadowClosedV1),
	) {
		return fmt.Errorf("ACTORSCHED2078 CLOSING-to-CLOSED CAS lost")
	}
	stack.slot.ContextRSP = 0
	stack.slot.ContextGeneration = 0
	stack.slot.StackBase = 0
	stack.slot.StackBytes = 0
	stack.slot.CommittedCharge = stack.previousCommitted
	stack.slot.ReservedVirtualCharge = stack.previousReserved
	closed, err := EncodeActorLifecycleWordV1(ActorLifecycleClosedV1, 0, generation)
	if err != nil || stack.slot.CompareAndSwapLifecycleV1(current, closed) != nil {
		return fmt.Errorf("ACTORSCHED2079 cleanup CLOSED lifecycle CAS lost")
	}
	if err := scheduler.queue.unbindExecutableTicketV2(
		stack.slot,
		stack.actorGeneration,
	); err != nil {
		return fmt.Errorf("ACTORSCHED2079 cleanup ticket unbind: %w", err)
	}
	stack.state = ActorStackClosedV2
	stack.runningWorker = 0
	stack.frame = ActorContextFrameV2{}
	stack.frameValid = false
	stack.pendingAction = ActorHandoffNoneV2
	scheduler.clearWorkerHandoffLockedV2(worker, stack)
	return nil
}

func (scheduler *ActorSchedulerV2) clearWorkerHandoffLockedV2(
	worker *runtimeabi.WorkerLocalV1,
	stack *actorStackRecordV2,
) {
	if worker != nil {
		worker.CurrentActor = 0
		worker.HandoffActor = 0
		worker.HandoffLifecycleWord = 0
		worker.HandoffAction = uint32(ActorHandoffNoneV2)
		worker.HandoffPayloadPtr = 0
		worker.HandoffPayloadBytes = 0
		worker.HandoffCompletionWord = 0
	}
	if stack != nil && stack.state != ActorStackCleanupV2 && stack.state != ActorStackClosingV2 {
		stack.runningWorker = 0
		stack.pendingAction = ActorHandoffNoneV2
	}
}

func (scheduler *ActorSchedulerV2) BeginShutdownV2() error {
	if scheduler == nil {
		return fmt.Errorf("ACTORSCHED2080 scheduler is missing")
	}
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	if scheduler.shutdown {
		return nil
	}
	scheduler.shutdown = true
	scheduler.queue.WakeAllV1()
	return nil
}

func (scheduler *ActorSchedulerV2) SnapshotV2() ActorSchedulerSnapshotV2 {
	if scheduler == nil {
		return ActorSchedulerSnapshotV2{}
	}
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	snapshot := ActorSchedulerSnapshotV2{
		WorkerCount: uint32(len(scheduler.workers)),
		Shutdown:    scheduler.shutdown,
		Queue:       scheduler.queue.SnapshotV1(),
	}
	for index := range scheduler.stacks {
		stack := &scheduler.stacks[index]
		snapshot.TerminalActivationCount += uint64(stack.terminalActivations)
		switch stack.state {
		case ActorStackPreparingV2:
			snapshot.PreparedStackCount++
		case ActorStackTokenReadyV2, ActorStackHandoffPendingV2:
			snapshot.MappedStackCount++
		case ActorStackActiveV2:
			snapshot.MappedStackCount++
			snapshot.ActiveNormalTurnCount++
		case ActorStackCleanupV2:
			snapshot.MappedStackCount++
			snapshot.ActiveCleanupTurnCount++
		case ActorStackClosingV2:
			snapshot.ClosingStackCount++
		case ActorStackClosedV2:
			snapshot.ClosedStackCount++
		}
	}
	return snapshot
}

func (scheduler *ActorSchedulerV2) ValidateV2() error {
	if scheduler == nil {
		return fmt.Errorf("ACTORSCHED2081 scheduler is missing")
	}
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	return scheduler.validateLockedV2(false)
}

func (scheduler *ActorSchedulerV2) ValidateShutdownV2() error {
	if scheduler == nil {
		return fmt.Errorf("ACTORSCHED2082 scheduler is missing")
	}
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	if !scheduler.shutdown {
		return fmt.Errorf("ACTORSCHED2083 shutdown was not published")
	}
	return scheduler.validateLockedV2(true)
}

func (scheduler *ActorSchedulerV2) validateLockedV2(requireClosed bool) error {
	if err := scheduler.queue.validateWithLifecycleV1(
		validSchedulerPublishedLifecycleV2,
		validSchedulerClaimSuccessorLifecycleV2,
		true,
	); err != nil {
		return fmt.Errorf("ACTORSCHED2084 queue conservation: %w", err)
	}
	queueSnapshot := scheduler.queue.SnapshotV1()
	if queueSnapshot.WorkerCount != uint32(len(scheduler.workers)) ||
		queueSnapshot.CreatedWorkerCount != 0 || queueSnapshot.CreatedThreadCount != 0 ||
		queueSnapshot.CreatedReactorCount != 0 || queueSnapshot.MappedStackCount != 0 ||
		queueSnapshot.ExecutedActorInstructions != 0 {
		return fmt.Errorf("ACTORSCHED2085 queue control created or executed runtime resources")
	}
	activeBySlot := make(map[uint64]uint32)
	for index, worker := range scheduler.workers {
		if worker == nil || worker.Self != uint64(uintptr(unsafe.Pointer(worker))) {
			return fmt.Errorf("ACTORSCHED2086 WorkerLocal %d identity changed", index+1)
		}
		if worker.CurrentActor != 0 {
			if previous, exists := activeBySlot[worker.CurrentActor]; exists {
				return fmt.Errorf(
					"ACTORSCHED2087 Actor executes on workers %d and %d",
					previous,
					index+1,
				)
			}
			activeBySlot[worker.CurrentActor] = uint32(index + 1)
		}
		if requireClosed && (worker.CurrentActor != 0 || worker.HandoffActor != 0) {
			return fmt.Errorf("ACTORSCHED2088 shutdown retains worker ownership")
		}
	}
	for ordinal := range scheduler.stacks {
		stack := &scheduler.stacks[ordinal]
		if stack.terminalActivations > ActorMaximumTerminalActivationsV2 {
			return fmt.Errorf("ACTORSCHED2089 terminal activation bound exceeded")
		}
		if requireClosed && stack.state != ActorStackFreeV2 && stack.state != ActorStackClosedV2 {
			return fmt.Errorf(
				"ACTORSCHED2090 shutdown retains stack %d state %d",
				ordinal,
				stack.state,
			)
		}
		switch stack.state {
		case ActorStackFreeV2:
			if stack.slot != nil || stack.shadow != nil {
				return fmt.Errorf("ACTORSCHED2091 FREE stack record retains identity")
			}
		case ActorStackPreparingV2:
			if stack.shadow == nil ||
				stack.shadow.StateFlags.Load() != uint64(ActorShadowPreparingV1) {
				return fmt.Errorf("ACTORSCHED2092 PREPARING stack lost sidecar state")
			}
		case ActorStackTokenReadyV2, ActorStackHandoffPendingV2, ActorStackCleanupV2:
			if err := validateActorShadowTokenReadyV2(stack); err != nil {
				return err
			}
		case ActorStackActiveV2:
			if stack.shadow == nil ||
				stack.shadow.StateFlags.Load() != uint64(ActorShadowActiveNoTokenV1) ||
				stack.runningWorker == 0 {
				return fmt.Errorf("ACTORSCHED2093 ACTIVE stack lost exclusive worker/token state")
			}
		case ActorStackClosingV2:
			if stack.shadow == nil ||
				stack.shadow.StateFlags.Load() != uint64(ActorShadowClosingV1) {
				return fmt.Errorf("ACTORSCHED2094 CLOSING stack lost sidecar state")
			}
		case ActorStackClosedV2:
			if stack.shadow == nil || stack.shadow.StateFlags.Load() != uint64(ActorShadowClosedV1) ||
				stack.shadow.ContextGeneration != 0 || !actorShadowPayloadZeroV1(stack.shadow) ||
				stack.slot == nil || stack.slot.StackBase != 0 ||
				stack.slot.StackBytes != 0 {
				return fmt.Errorf("ACTORSCHED2095 CLOSED stack is not scrubbed")
			}
		default:
			return fmt.Errorf("ACTORSCHED2096 unknown stack state %d", stack.state)
		}
	}
	if requireClosed && (queueSnapshot.GlobalPublished != 0 || queueSnapshot.GlobalReserved != 0) {
		return fmt.Errorf("ACTORSCHED2097 shutdown retains GLOBAL queue work")
	}
	if requireClosed {
		for _, count := range queueSnapshot.LocalPublished {
			if count != 0 {
				return fmt.Errorf("ACTORSCHED2098 shutdown retains LOCAL queue work")
			}
		}
		for _, count := range queueSnapshot.LocalReserved {
			if count != 0 {
				return fmt.Errorf("ACTORSCHED2099 shutdown retains LOCAL queue credit")
			}
		}
	}
	return nil
}

func (scheduler *ActorSchedulerV2) stackRecordLockedV2(
	ordinal uint32,
	actorGeneration uint64,
) (*ActorTaskSlotRecordV1, *actorStackRecordV2, error) {
	if scheduler.owner == nil || scheduler.owner.RegistryV1() == nil ||
		ordinal >= ActorTaskRecordCountV1 || actorGeneration == 0 {
		return nil, nil, fmt.Errorf("ACTORSCHED2100 Actor stack identity is invalid")
	}
	record, err := scheduler.owner.RegistryV1().RecordV1(ordinal)
	if err != nil {
		return nil, nil, err
	}
	if record.Slot.Generation != actorGeneration || record.Slot.ActorSlot != ordinal+1 ||
		record.Slot.MemoryDomainHandle == 0 || record.Slot.AllocatorAuthority == 0 {
		return nil, nil, fmt.Errorf("ACTORSCHED2101 Actor slot/Memory identity mismatch")
	}
	stack := &scheduler.stacks[ordinal]
	if stack.slot != nil &&
		(stack.slot != &record.Slot || stack.actorGeneration != actorGeneration) {
		return nil, nil, fmt.Errorf("ACTORSCHED2102 stale stack generation")
	}
	return record, stack, nil
}

func (scheduler *ActorSchedulerV2) workerLockedV2(
	workerID uint32,
) (*runtimeabi.WorkerLocalV1, error) {
	if workerID == 0 || int(workerID) > len(scheduler.workers) {
		return nil, fmt.Errorf("ACTORSCHED2103 worker ID is invalid")
	}
	worker := scheduler.workers[workerID-1]
	if worker == nil || worker.Self != uint64(uintptr(unsafe.Pointer(worker))) {
		return nil, fmt.Errorf("ACTORSCHED2104 WorkerLocal self identity mismatch")
	}
	return worker, nil
}
