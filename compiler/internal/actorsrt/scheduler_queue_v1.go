package actorsrt

import (
	"encoding/binary"
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"

	"tetra_language/compiler/internal/runtimeabi"
)

const (
	SchedulerMaximumWorkersV1               = runtimeabi.MaximumCPUWorkersV1
	SchedulerLocalQueueCapacityV1           = runtimeabi.ActorDequeCapacityV1
	SchedulerGlobalQueueCapacityV1          = runtimeabi.ActorInjectionCapacityV1
	SchedulerMaximumConsecutiveGlobalV1     = 8
	SchedulerReadyAgeSaturationV1           = 64
	SchedulerContinuousReadyDispatchBoundV1 = 8_192

	actorActivationDescriptorABIVersionV1 = 1
	actorActivationDescriptorBytesV1      = 64
	actorActivationTurnFlagV1             = 1
	actorActivationCleanupFlagV1          = 2
	actorActivationSystemFlagV1           = 4
)

type SchedulerQueueKindV1 uint32

const (
	SchedulerQueueNoneV1 SchedulerQueueKindV1 = iota
	SchedulerQueueLocalV1
	SchedulerQueueGlobalV1
)

type SchedulerQueueSourceV1 uint8

const (
	SchedulerQueueInitialReadyV1 SchedulerQueueSourceV1 = iota + 1
	SchedulerQueueExternalWakeV1
	SchedulerQueueReactorWakeV1
	SchedulerQueueCurrentWorkerRescheduleV1
	SchedulerQueueNonRunningCleanupV1
)

type SchedulerTicketStateV1 uint8

const (
	SchedulerTicketDormantV1 SchedulerTicketStateV1 = SchedulerTicketStateV1(
		runtimeabi.ActivationTicketDormantV1,
	)
	SchedulerTicketReservingV1 SchedulerTicketStateV1 = SchedulerTicketStateV1(
		runtimeabi.ActivationTicketReservingV1,
	)
	SchedulerTicketPublishedV1 SchedulerTicketStateV1 = SchedulerTicketStateV1(
		runtimeabi.ActivationTicketPublishedV1,
	)
	SchedulerTicketClaimedV1 SchedulerTicketStateV1 = SchedulerTicketStateV1(
		runtimeabi.ActivationTicketClaimedV1,
	)
	SchedulerTicketRetiredV1 SchedulerTicketStateV1 = SchedulerTicketStateV1(
		runtimeabi.ActivationTicketRetiredV1,
	)
)

type SchedulerQueuePublicationV1 struct {
	TicketHandle      uint64
	QueueKind         SchedulerQueueKindV1
	PendingOnly       bool
	NonExecutable     bool
	PromotionEligible bool
	WokenWorkers      []uint32
}

type SchedulerQueueClaimV1 struct {
	TicketHandle                 uint64
	ActorSlot                    uint32
	ActorGeneration              uint64
	PreclaimActivationGeneration uint64
	QueueKind                    SchedulerQueueKindV1
	OwnerWorkerID                uint32
	Source                       SchedulerQueueSourceV1
	NonExecutable                bool
	PromotionEligible            bool
	ExecutedActorInstructions    uint64
}

type SchedulerQueueSnapshotV1 struct {
	WorkerCount               uint32
	LocalCapacityPerWorker    uint32
	GlobalCapacity            uint32
	LocalPublished            []uint32
	LocalReserved             []uint32
	GlobalPublished           uint32
	GlobalReserved            uint32
	ParkingMask               uint64
	ShutdownGeneration        uint64
	NonExecutable             bool
	PromotionEligible         bool
	ExecutedActorInstructions uint64
	MappedStackCount          uint64
	CreatedWorkerCount        uint64
	CreatedThreadCount        uint64
	CreatedReactorCount       uint64
}

type SchedulerParkTokenV1 struct {
	WorkerID           uint32
	ParkEpoch          uint64
	ShutdownGeneration uint64
	NonExecutable      bool
	PromotionEligible  bool
}

type SchedulerQueueWakeV1 struct {
	WokenWorkers      []uint32
	NonExecutable     bool
	PromotionEligible bool
}

type schedulerTicketDescriptorV1 struct {
	actorSlot                    uint32
	actorGeneration              uint64
	preclaimActivationGeneration uint64
	queueKind                    SchedulerQueueKindV1
	ownerWorkerID                uint32
	source                       SchedulerQueueSourceV1
	nonExecutable                bool
	promotionEligible            bool
}

type schedulerTicketRecordV1 struct {
	attached        bool
	executable      bool
	slot            *ActorSlotV1
	actorGeneration uint64
	handle          uint64
	control         atomic.Uint64
	kernelTicket    *runtimeabi.KernelTicketV1
	descriptor      schedulerTicketDescriptorV1
}

type schedulerLocalDequeV1 struct {
	cells    [SchedulerLocalQueueCapacityV1]uint64
	top      uint64
	bottom   uint64
	reserved uint32
}

func (deque *schedulerLocalDequeV1) countV1() uint32 {
	return uint32(deque.bottom - deque.top)
}

type schedulerSequenceRingV1 struct {
	handles   [SchedulerGlobalQueueCapacityV1]uint64
	sequences [SchedulerGlobalQueueCapacityV1]uint64
	head      uint64
	tail      uint64
	reserved  uint32
}

func (ring *schedulerSequenceRingV1) countV1() uint32 {
	return uint32(ring.tail - ring.head)
}

type SchedulerQueueV1 struct {
	mu sync.Mutex

	workerCount uint32
	localLimit  uint32
	globalLimit uint32
	locals      []schedulerLocalDequeV1
	global      schedulerSequenceRingV1
	tickets     [ActorTaskRecordCountV1]schedulerTicketRecordV1

	nextReadySequence  uint64
	globalStreak       uint32
	stealCursor        []uint32
	parkingMask        uint64
	parkEpoch          []uint64
	shutdownGeneration uint64
	executableRuntime  bool
}

// NewSchedulerQueueV1 creates queue control only. It does not create workers,
// threads, reactors, stacks, or an executable Actor publication.
func NewSchedulerQueueV1(workerCount uint32) (*SchedulerQueueV1, error) {
	return newSchedulerQueueWithLimitsV1(
		workerCount,
		SchedulerLocalQueueCapacityV1,
		SchedulerGlobalQueueCapacityV1,
	)
}

func newSchedulerQueueWithLimitsV1(
	workerCount uint32,
	localLimit uint32,
	globalLimit uint32,
) (*SchedulerQueueV1, error) {
	if workerCount == 0 || workerCount > SchedulerMaximumWorkersV1 ||
		localLimit == 0 || localLimit > SchedulerLocalQueueCapacityV1 ||
		globalLimit == 0 || globalLimit > SchedulerGlobalQueueCapacityV1 {
		return nil, fmt.Errorf("SCHEDQUEUE1001 queue bounds are invalid")
	}
	return &SchedulerQueueV1{
		workerCount:        workerCount,
		localLimit:         localLimit,
		globalLimit:        globalLimit,
		locals:             make([]schedulerLocalDequeV1, workerCount),
		stealCursor:        make([]uint32, workerCount),
		parkEpoch:          make([]uint64, workerCount),
		shutdownGeneration: 1,
	}, nil
}

func (queue *SchedulerQueueV1) AttachPreboundTicketV1(slot *ActorSlotV1) error {
	if queue == nil || slot == nil {
		return fmt.Errorf("SCHEDQUEUE1002 prebound ticket is missing")
	}
	queue.mu.Lock()
	defer queue.mu.Unlock()
	if queue.executableRuntime {
		return fmt.Errorf("SCHEDQUEUE1002 non-executable ticket attachment is closed")
	}
	return queue.attachPreboundTicketLockedV1(slot, nil, false)
}

func (queue *SchedulerQueueV1) attachExecutablePreboundTicketV2(
	slot *ActorSlotV1,
	ticket *runtimeabi.KernelTicketV1,
) error {
	if queue == nil || slot == nil || ticket == nil {
		return fmt.Errorf("SCHEDQUEUE1002 executable prebound ticket is missing")
	}
	queue.mu.Lock()
	defer queue.mu.Unlock()
	if !queue.executableRuntime {
		return fmt.Errorf("SCHEDQUEUE1002 executable ticket authority is not bound")
	}
	return queue.attachPreboundTicketLockedV1(slot, ticket, true)
}

func (queue *SchedulerQueueV1) attachPreboundTicketLockedV1(
	slot *ActorSlotV1,
	ticket *runtimeabi.KernelTicketV1,
	executable bool,
) error {
	if slot.ActorSlot == 0 || slot.ActorSlot > ActorTaskRecordCountV1 ||
		slot.Generation == 0 ||
		SchedulerQueueKindV1(slot.ReadyQueueKind.Load()) != SchedulerQueueNoneV1 {
		return fmt.Errorf("SCHEDQUEUE1003 prebound Actor slot identity is invalid")
	}
	state, _, activationGeneration, ok := DecodeActorLifecycleWordV1(
		slot.LifecycleWord.Load(),
	)
	if !ok || activationGeneration == 0 ||
		state == ActorLifecycleFreeV1 || state == ActorLifecycleInitializingV1 ||
		state == ActorLifecycleClosedV1 || state == ActorLifecycleRetiredV1 {
		return fmt.Errorf("SCHEDQUEUE1004 prebound Actor lifecycle is invalid")
	}
	ticketGeneration, slotPlusOne, ok := runtimeabi.DecodeKernelHandleV1(slot.ReadyTicket)
	if !ok || slotPlusOne != slot.ActorSlot {
		return fmt.Errorf("SCHEDQUEUE1005 prebound activation ticket identity is invalid")
	}
	record := &queue.tickets[slot.ActorSlot-1]
	if record.attached {
		return fmt.Errorf("SCHEDQUEUE1006 duplicate activation ticket")
	}
	record.attached = true
	record.executable = executable
	record.slot = slot
	record.actorGeneration = slot.Generation
	record.handle = slot.ReadyTicket
	if executable {
		controlKind, controlState, controlGeneration, controlOK :=
			runtimeabi.UnpackKernelTicketControlV1(ticket.Slot.Control.Load())
		if !controlOK || controlKind != runtimeabi.TicketKindActivationV1 ||
			runtimeabi.ActivationTicketStateV1(controlState) !=
				runtimeabi.ActivationTicketDormantV1 ||
			controlGeneration != ticketGeneration ||
			ticket.Slot.DomainHandle == 0 ||
			ticket.Slot.DomainHandle != slot.MemoryDomainHandle ||
			ticket.Slot.OwnerGeneration != slot.Generation ||
			ticket.Slot.DescriptorContractDigest !=
				runtimeabi.ActivationDescriptorDigestBytesV1() ||
			ticket.Slot.DescriptorStorage != ([96]byte{}) ||
			ticket.Slot.Flags.Load() != 0 || ticket.Slot.ResultEpoch.Load() != 0 ||
			ticket.Slot.CancelWord.Load() != uint64(ticketGeneration)<<32 {
			record.attached = false
			record.executable = false
			record.slot = nil
			record.actorGeneration = 0
			record.handle = 0
			return fmt.Errorf("SCHEDQUEUE1006 executable Kernel ticket is not exact DORMANT")
		}
		record.kernelTicket = ticket
	} else {
		record.control.Store(schedulerTicketControlWordV1(
			SchedulerTicketDormantV1,
			ticketGeneration,
		))
	}
	return nil
}

func (queue *SchedulerQueueV1) bindExecutableRuntimeV2() error {
	if queue == nil {
		return fmt.Errorf("SCHEDQUEUE1002 executable queue is missing")
	}
	queue.mu.Lock()
	defer queue.mu.Unlock()
	if queue.executableRuntime || queue.parkingMask != 0 || queue.workAvailableLockedV1() ||
		queue.global.reserved != 0 {
		return fmt.Errorf("SCHEDQUEUE1002 V1-064Q state is not promotable")
	}
	for index := range queue.locals {
		if queue.locals[index].reserved != 0 {
			return fmt.Errorf("SCHEDQUEUE1002 V1-064Q LOCAL state is not promotable")
		}
	}
	for index := range queue.tickets {
		if queue.tickets[index].attached {
			return fmt.Errorf("SCHEDQUEUE1002 V1-064Q ticket state is not promotable")
		}
	}
	queue.executableRuntime = true
	return nil
}

func (record *schedulerTicketRecordV1) controlLoadV1() uint64 {
	if record != nil && record.kernelTicket != nil {
		return record.kernelTicket.Slot.Control.Load()
	}
	if record == nil {
		return 0
	}
	return record.control.Load()
}

func (record *schedulerTicketRecordV1) controlCASV1(from, to uint64) bool {
	if record != nil && record.kernelTicket != nil {
		return record.kernelTicket.Slot.Control.CompareAndSwap(from, to)
	}
	return record != nil && record.control.CompareAndSwap(from, to)
}

func actorActivationDescriptorFlagsV1(source SchedulerQueueSourceV1) (uint32, bool) {
	switch source {
	case SchedulerQueueInitialReadyV1, SchedulerQueueCurrentWorkerRescheduleV1:
		return actorActivationTurnFlagV1, true
	case SchedulerQueueExternalWakeV1, SchedulerQueueReactorWakeV1:
		return actorActivationTurnFlagV1 | actorActivationSystemFlagV1, true
	case SchedulerQueueNonRunningCleanupV1:
		return actorActivationCleanupFlagV1 | actorActivationSystemFlagV1, true
	default:
		return 0, false
	}
}

func (record *schedulerTicketRecordV1) exactDescriptorStorageV1(
	descriptor schedulerTicketDescriptorV1,
) ([96]byte, bool) {
	var storage [96]byte
	if record == nil || record.slot == nil || record.handle == 0 ||
		descriptor.actorSlot != record.slot.ActorSlot ||
		descriptor.actorGeneration != record.actorGeneration ||
		descriptor.preclaimActivationGeneration == 0 ||
		descriptor.preclaimActivationGeneration > actorLifecycleGenerationMaxV1 ||
		(descriptor.queueKind != SchedulerQueueLocalV1 &&
			descriptor.queueKind != SchedulerQueueGlobalV1) ||
		descriptor.nonExecutable != !record.executable || descriptor.promotionEligible ||
		record.slot.ProgramEntryID < 0x1000 || record.slot.ProgramEntryID > 0x1fff {
		return storage, false
	}
	ticketGeneration, slotPlusOne, ok := runtimeabi.DecodeKernelHandleV1(record.handle)
	flags, flagsOK := actorActivationDescriptorFlagsV1(descriptor.source)
	if !ok || !flagsOK || slotPlusOne != record.slot.ActorSlot {
		return storage, false
	}
	binary.LittleEndian.PutUint32(storage[0:4], actorActivationDescriptorABIVersionV1)
	binary.LittleEndian.PutUint32(storage[4:8], actorActivationDescriptorBytesV1)
	binary.LittleEndian.PutUint64(
		storage[8:16],
		uint64(uintptr(unsafe.Pointer(record.slot))),
	)
	binary.LittleEndian.PutUint64(storage[16:24], descriptor.actorGeneration)
	binary.LittleEndian.PutUint64(
		storage[24:32],
		descriptor.preclaimActivationGeneration,
	)
	binary.LittleEndian.PutUint64(storage[32:40], record.handle)
	binary.LittleEndian.PutUint32(storage[48:52], flags)
	binary.LittleEndian.PutUint32(storage[52:56], record.slot.ProgramEntryID)
	binary.LittleEndian.PutUint64(storage[56:64], uint64(ticketGeneration))
	return storage, true
}

func (record *schedulerTicketRecordV1) storeDescriptorV1(
	descriptor schedulerTicketDescriptorV1,
) bool {
	if record != nil && !record.executable {
		if record.slot == nil || descriptor.actorSlot != record.slot.ActorSlot ||
			descriptor.actorGeneration != record.actorGeneration ||
			descriptor.preclaimActivationGeneration == 0 ||
			(descriptor.queueKind != SchedulerQueueLocalV1 &&
				descriptor.queueKind != SchedulerQueueGlobalV1) ||
			!descriptor.nonExecutable || descriptor.promotionEligible {
			return false
		}
		record.descriptor = descriptor
		return true
	}
	storage, ok := record.exactDescriptorStorageV1(descriptor)
	if !ok {
		return false
	}
	if record.executable {
		if record.kernelTicket == nil ||
			record.kernelTicket.Slot.DescriptorStorage != ([96]byte{}) ||
			record.kernelTicket.Slot.Flags.Load() != 0 ||
			record.kernelTicket.Slot.ResultEpoch.Load() != 0 {
			return false
		}
		state, _, controlOK := schedulerTicketControlStateV1(record)
		if !controlOK || state != SchedulerTicketReservingV1 {
			return false
		}
		record.kernelTicket.Slot.DescriptorStorage = storage
	}
	record.descriptor = descriptor
	return true
}

func (record *schedulerTicketRecordV1) clearDescriptorV1() {
	if record == nil {
		return
	}
	if record.executable {
		if record.kernelTicket == nil {
			panic("SCHEDQUEUE1006 executable ticket pointer is missing")
		}
		record.kernelTicket.Slot.DescriptorStorage = [96]byte{}
	}
	record.descriptor = schedulerTicketDescriptorV1{}
}

func (record *schedulerTicketRecordV1) prepareCancelGenerationV1(
	generation uint32,
	reason uint32,
) {
	if record == nil || !record.executable {
		return
	}
	if record.kernelTicket == nil || generation == 0 {
		panic("SCHEDQUEUE1006 executable cancel generation is invalid")
	}
	record.kernelTicket.Slot.CancelWord.Store(uint64(generation)<<32 | uint64(reason))
}

func (record *schedulerTicketRecordV1) hasExactExecutableDescriptorV1() bool {
	if record == nil || !record.executable || record.kernelTicket == nil {
		return record != nil && !record.executable
	}
	want, ok := record.exactDescriptorStorageV1(record.descriptor)
	return ok && record.kernelTicket.Slot.DescriptorStorage == want &&
		record.kernelTicket.Slot.Flags.Load() == 0 &&
		record.kernelTicket.Slot.ResultEpoch.Load() == 0
}

func schedulerTicketControlWordV1(
	state SchedulerTicketStateV1,
	generation uint32,
) uint64 {
	word, ok := runtimeabi.PackKernelTicketControlV1(
		runtimeabi.TicketKindActivationV1,
		runtimeabi.ActivationTicketStateV1(state),
		generation,
	)
	if !ok {
		panic("SCHEDQUEUE1007 activation ticket control is invalid")
	}
	return word
}

func schedulerTicketControlStateV1(
	record *schedulerTicketRecordV1,
) (SchedulerTicketStateV1, uint32, bool) {
	if record == nil {
		return 0, 0, false
	}
	kind, state, generation, ok := runtimeabi.UnpackKernelTicketControlV1(
		record.controlLoadV1(),
	)
	if !ok || kind != runtimeabi.TicketKindActivationV1 ||
		state < uint16(SchedulerTicketDormantV1) ||
		state > uint16(SchedulerTicketRetiredV1) {
		return 0, 0, false
	}
	return SchedulerTicketStateV1(state), generation, true
}

func (queue *SchedulerQueueV1) PublishV1(
	slot *ActorSlotV1,
	actorGeneration uint64,
	source SchedulerQueueSourceV1,
	workerID uint32,
) (SchedulerQueuePublicationV1, error) {
	if queue == nil || slot == nil {
		return SchedulerQueuePublicationV1{}, fmt.Errorf("SCHEDQUEUE1007 queue is missing")
	}
	return queue.publishObservedWithModeV1(
		slot,
		actorGeneration,
		slot.LifecycleWord.Load(),
		source,
		workerID,
		false,
	)
}

func (queue *SchedulerQueueV1) publishExecutableV2(
	slot *ActorSlotV1,
	actorGeneration uint64,
	source SchedulerQueueSourceV1,
	workerID uint32,
) (SchedulerQueuePublicationV1, error) {
	if queue == nil || slot == nil {
		return SchedulerQueuePublicationV1{}, fmt.Errorf("SCHEDQUEUE1007 queue is missing")
	}
	return queue.publishObservedWithModeV1(
		slot,
		actorGeneration,
		slot.LifecycleWord.Load(),
		source,
		workerID,
		true,
	)
}

func (queue *SchedulerQueueV1) PublishObservedV1(
	slot *ActorSlotV1,
	actorGeneration uint64,
	observedLifecycleWord uint64,
	source SchedulerQueueSourceV1,
	workerID uint32,
) (SchedulerQueuePublicationV1, error) {
	return queue.publishObservedWithModeV1(
		slot,
		actorGeneration,
		observedLifecycleWord,
		source,
		workerID,
		false,
	)
}

func (queue *SchedulerQueueV1) publishObservedWithModeV1(
	slot *ActorSlotV1,
	actorGeneration uint64,
	observedLifecycleWord uint64,
	source SchedulerQueueSourceV1,
	workerID uint32,
	executable bool,
) (SchedulerQueuePublicationV1, error) {
	if queue == nil {
		return SchedulerQueuePublicationV1{}, fmt.Errorf("SCHEDQUEUE1007 queue is missing")
	}
	queue.mu.Lock()
	defer queue.mu.Unlock()
	record, state, flags, activationGeneration, lifecycleWord, err :=
		queue.validateTicketInputLockedV1(
			slot,
			actorGeneration,
			observedLifecycleWord,
			executable,
		)
	if err != nil {
		return SchedulerQueuePublicationV1{}, err
	}
	ticketState, ticketGeneration, ticketOK := schedulerTicketControlStateV1(record)
	if !ticketOK || ticketState != SchedulerTicketDormantV1 ||
		SchedulerQueueKindV1(slot.ReadyQueueKind.Load()) != SchedulerQueueNoneV1 {
		return SchedulerQueuePublicationV1{},
			fmt.Errorf("SCHEDQUEUE1008 activation ticket is not unique DORMANT/NONE")
	}
	if ticketGeneration == ^uint32(0) {
		return SchedulerQueuePublicationV1{},
			fmt.Errorf("SCHEDQUEUE1009 final ticket generation is terminal")
	}
	if ticketGeneration >= runtimeabi.ActivationTerminalFirstV1 &&
		source != SchedulerQueueNonRunningCleanupV1 {
		return SchedulerQueuePublicationV1{},
			fmt.Errorf("SCHEDQUEUE1009 terminal reserve rejects ordinary work")
	}
	if (source == SchedulerQueueExternalWakeV1 || source == SchedulerQueueReactorWakeV1) &&
		state == ActorLifecycleRunningV1 {
		return queue.publishRunningPendingLockedV1(
			slot,
			activationGeneration,
			flags,
			lifecycleWord,
			workerID,
			executable,
		)
	}
	targetState, targetFlags, preferLocal, err := queue.publicationPlanLockedV1(
		state,
		flags,
		source,
		workerID,
	)
	if err != nil {
		return SchedulerQueuePublicationV1{}, err
	}
	if queue.nextReadySequence == ^uint64(0) {
		return SchedulerQueuePublicationV1{},
			fmt.Errorf("SCHEDQUEUE1010 ready sequence is exhausted")
	}
	wakeBuffer := make([]uint32, 0, queue.workerCount)
	queueKind, ownerWorkerID, err := queue.reserveQueueCreditLockedV1(
		preferLocal,
		workerID,
	)
	if err != nil {
		return SchedulerQueuePublicationV1{}, err
	}
	dormantControl := record.controlLoadV1()
	reservingControl := schedulerTicketControlWordV1(
		SchedulerTicketReservingV1,
		ticketGeneration,
	)
	if !runtimeabi.ValidKernelTicketControlTransitionV1(
		dormantControl,
		reservingControl,
	) || !record.controlCASV1(dormantControl, reservingControl) {
		queue.releaseQueueCreditLockedV1(queueKind, ownerWorkerID)
		return SchedulerQueuePublicationV1{},
			fmt.Errorf("SCHEDQUEUE1011 ticket reservation CAS lost")
	}
	if !slot.ReadyQueueKind.CompareAndSwap(
		uint32(SchedulerQueueNoneV1),
		uint32(queueKind),
	) {
		queue.releaseQueueCreditLockedV1(queueKind, ownerWorkerID)
		queue.advanceRolledBackTicketLockedV1(record)
		return SchedulerQueuePublicationV1{},
			fmt.Errorf("SCHEDQUEUE1012 ready queue kind reservation CAS lost")
	}
	targetWord, err := EncodeActorLifecycleWordV1(
		targetState,
		targetFlags,
		activationGeneration,
	)
	if err != nil || !slot.LifecycleWord.CompareAndSwap(lifecycleWord, targetWord) {
		if !slot.ReadyQueueKind.CompareAndSwap(
			uint32(queueKind),
			uint32(SchedulerQueueNoneV1),
		) {
			panic("SCHEDQUEUE1013 queue-kind rollback was corrupted")
		}
		queue.releaseQueueCreditLockedV1(queueKind, ownerWorkerID)
		queue.advanceRolledBackTicketLockedV1(record)
		if err != nil {
			return SchedulerQueuePublicationV1{}, err
		}
		return SchedulerQueuePublicationV1{},
			fmt.Errorf("SCHEDQUEUE1014 Actor lifecycle reservation CAS lost")
	}
	queue.nextReadySequence++
	slot.ReadySequence = queue.nextReadySequence
	slot.ReadyAge.Store(0)
	descriptor := schedulerTicketDescriptorV1{
		actorSlot:                    slot.ActorSlot,
		actorGeneration:              actorGeneration,
		preclaimActivationGeneration: activationGeneration,
		queueKind:                    queueKind,
		ownerWorkerID:                ownerWorkerID,
		source:                       source,
		nonExecutable:                !executable,
		promotionEligible:            false,
	}
	if !record.storeDescriptorV1(descriptor) {
		panic("SCHEDQUEUE1015 executable ticket descriptor publication was corrupted")
	}
	publishedControl := schedulerTicketControlWordV1(
		SchedulerTicketPublishedV1,
		ticketGeneration,
	)
	if !runtimeabi.ValidKernelTicketControlTransitionV1(
		reservingControl,
		publishedControl,
	) || !record.controlCASV1(reservingControl, publishedControl) {
		panic("SCHEDQUEUE1015 ticket publication CAS was corrupted")
	}
	queue.publishReservedCellLockedV1(queueKind, ownerWorkerID, record.handle)
	woken := queue.wakeForPublicationLockedV1(
		queueKind,
		ownerWorkerID,
		wakeBuffer,
	)
	return SchedulerQueuePublicationV1{
		TicketHandle:      record.handle,
		QueueKind:         queueKind,
		NonExecutable:     !executable,
		PromotionEligible: false,
		WokenWorkers:      woken,
	}, nil
}

func (queue *SchedulerQueueV1) validateTicketInputLockedV1(
	slot *ActorSlotV1,
	actorGeneration uint64,
	observedLifecycleWord uint64,
	executable bool,
) (
	*schedulerTicketRecordV1,
	ActorLifecycleStateV1,
	uint16,
	uint64,
	uint64,
	error,
) {
	if slot == nil || actorGeneration == 0 || slot.ActorSlot == 0 ||
		slot.ActorSlot > ActorTaskRecordCountV1 {
		return nil, 0, 0, 0, 0,
			fmt.Errorf("SCHEDQUEUE1014 Actor ticket input is invalid")
	}
	record := &queue.tickets[slot.ActorSlot-1]
	if queue.executableRuntime != executable || !record.attached ||
		record.executable != executable || record.slot != slot ||
		record.actorGeneration != actorGeneration || slot.Generation != actorGeneration ||
		record.handle == 0 || slot.ReadyTicket != record.handle {
		return nil, 0, 0, 0, 0,
			fmt.Errorf("SCHEDQUEUE1015 stale Actor or ticket generation")
	}
	ticketGeneration, slotPlusOne, ok := runtimeabi.DecodeKernelHandleV1(record.handle)
	_, controlGeneration, controlOK := schedulerTicketControlStateV1(record)
	if !ok || !controlOK || ticketGeneration != controlGeneration ||
		slotPlusOne != slot.ActorSlot {
		return nil, 0, 0, 0, 0,
			fmt.Errorf("SCHEDQUEUE1016 stale activation ticket handle")
	}
	lifecycleWord := observedLifecycleWord
	state, flags, lifecycleGeneration, ok := DecodeActorLifecycleWordV1(lifecycleWord)
	if !ok || lifecycleGeneration == 0 {
		return nil, 0, 0, 0, 0,
			fmt.Errorf("SCHEDQUEUE1017 stale Actor lifecycle generation")
	}
	return record, state, flags, lifecycleGeneration, lifecycleWord, nil
}

func (queue *SchedulerQueueV1) publishRunningPendingLockedV1(
	slot *ActorSlotV1,
	activationGeneration uint64,
	flags uint16,
	lifecycleWord uint64,
	workerID uint32,
	executable bool,
) (SchedulerQueuePublicationV1, error) {
	if workerID != 0 ||
		flags&uint16(actorLifecycleCancelMaskV1|actorLifecycleTerminalMaskV1) != 0 {
		return SchedulerQueuePublicationV1{},
			fmt.Errorf("SCHEDQUEUE1018 RUNNING wake input is invalid")
	}
	if flags&uint16(actorLifecyclePendingMaskV1) == 0 {
		pendingWord, err := EncodeActorLifecycleWordV1(
			ActorLifecycleRunningV1,
			flags|uint16(actorLifecyclePendingMaskV1),
			activationGeneration,
		)
		if err != nil || !slot.LifecycleWord.CompareAndSwap(lifecycleWord, pendingWord) {
			return SchedulerQueuePublicationV1{},
				fmt.Errorf("SCHEDQUEUE1019 RUNNING wake PENDING CAS lost")
		}
	}
	return SchedulerQueuePublicationV1{
		QueueKind:         SchedulerQueueNoneV1,
		PendingOnly:       true,
		NonExecutable:     !executable,
		PromotionEligible: false,
	}, nil
}

func (queue *SchedulerQueueV1) publicationPlanLockedV1(
	state ActorLifecycleStateV1,
	flags uint16,
	source SchedulerQueueSourceV1,
	workerID uint32,
) (ActorLifecycleStateV1, uint16, bool, error) {
	queued := uint16(actorLifecycleQueuedMaskV1)
	intent := uint16(actorLifecycleCancelMaskV1 | actorLifecycleTerminalMaskV1)
	switch source {
	case SchedulerQueueInitialReadyV1:
		if state != ActorLifecycleReadyV1 || flags != 0 || workerID != 0 {
			break
		}
		return ActorLifecycleScheduledV1, queued, false, nil
	case SchedulerQueueExternalWakeV1, SchedulerQueueReactorWakeV1:
		if state != ActorLifecycleWaitingV1 || flags != 0 || workerID != 0 {
			break
		}
		return ActorLifecycleScheduledV1, queued, false, nil
	case SchedulerQueueCurrentWorkerRescheduleV1:
		boundWorker := uint32(
			(uint64(flags) & actorLifecycleWorkerMaskV1) >> 9,
		)
		if state != ActorLifecycleRunningV1 || workerID == 0 ||
			workerID > queue.workerCount || boundWorker != workerID || flags&intent != 0 {
			break
		}
		return ActorLifecycleScheduledV1, queued, true, nil
	case SchedulerQueueNonRunningCleanupV1:
		if state != ActorLifecycleWaitingV1 || workerID != 0 || flags&intent != intent {
			break
		}
		return ActorLifecycleCleanupScheduledV1, queued | intent, false, nil
	default:
		return 0, 0, false, fmt.Errorf("SCHEDQUEUE1020 third scheduler queue is forbidden")
	}
	return 0, 0, false, fmt.Errorf("SCHEDQUEUE1021 queue source/lifecycle pair is invalid")
}

func (queue *SchedulerQueueV1) reserveQueueCreditLockedV1(
	preferLocal bool,
	workerID uint32,
) (SchedulerQueueKindV1, uint32, error) {
	if preferLocal {
		local := &queue.locals[workerID-1]
		if local.countV1()+local.reserved < queue.localLimit {
			local.reserved++
			return SchedulerQueueLocalV1, workerID, nil
		}
	}
	if queue.global.countV1()+queue.global.reserved >= queue.globalLimit {
		return SchedulerQueueNoneV1, 0,
			fmt.Errorf("SCHEDQUEUE1022 GLOBAL queue capacity is exhausted")
	}
	queue.global.reserved++
	return SchedulerQueueGlobalV1, 0, nil
}

func (queue *SchedulerQueueV1) releaseQueueCreditLockedV1(
	kind SchedulerQueueKindV1,
	ownerWorkerID uint32,
) {
	switch kind {
	case SchedulerQueueLocalV1:
		local := &queue.locals[ownerWorkerID-1]
		if local.reserved == 0 {
			panic("SCHEDQUEUE1022 LOCAL credit underflow")
		}
		local.reserved--
	case SchedulerQueueGlobalV1:
		if queue.global.reserved == 0 {
			panic("SCHEDQUEUE1023 GLOBAL credit underflow")
		}
		queue.global.reserved--
	default:
		panic("SCHEDQUEUE1024 invalid reserved queue kind")
	}
}

func (queue *SchedulerQueueV1) advanceRolledBackTicketLockedV1(
	record *schedulerTicketRecordV1,
) {
	state, generation, ok := schedulerTicketControlStateV1(record)
	if !ok || state != SchedulerTicketReservingV1 || generation == ^uint32(0) {
		panic("SCHEDQUEUE1025 ticket rollback source is corrupt")
	}
	reservingControl := record.controlLoadV1()
	dormantControl := schedulerTicketControlWordV1(
		SchedulerTicketDormantV1,
		generation+1,
	)
	record.clearDescriptorV1()
	record.prepareCancelGenerationV1(generation+1, 0)
	if !runtimeabi.ValidKernelTicketControlTransitionV1(
		reservingControl,
		dormantControl,
	) || !record.controlCASV1(reservingControl, dormantControl) {
		panic("SCHEDQUEUE1026 ticket rollback CAS was corrupted")
	}
	record.handle = runtimeabi.EncodeKernelHandleV1(
		generation+1,
		record.slot.ActorSlot,
	)
	record.slot.ReadyTicket = record.handle
}

func (queue *SchedulerQueueV1) publishReservedCellLockedV1(
	kind SchedulerQueueKindV1,
	ownerWorkerID uint32,
	handle uint64,
) {
	switch kind {
	case SchedulerQueueLocalV1:
		local := &queue.locals[ownerWorkerID-1]
		position := local.bottom % SchedulerLocalQueueCapacityV1
		if local.reserved == 0 || local.cells[position] != 0 {
			panic("SCHEDQUEUE1025 LOCAL publication invariant failed")
		}
		local.cells[position] = handle
		local.bottom++
		local.reserved--
	case SchedulerQueueGlobalV1:
		position := queue.global.tail % SchedulerGlobalQueueCapacityV1
		if queue.global.reserved == 0 || queue.global.handles[position] != 0 ||
			queue.global.sequences[position] != 0 {
			panic("SCHEDQUEUE1026 GLOBAL publication invariant failed")
		}
		queue.global.handles[position] = handle
		queue.global.sequences[position] = queue.global.tail + 1
		queue.global.tail++
		queue.global.reserved--
	default:
		panic("SCHEDQUEUE1027 invalid publication queue kind")
	}
}

type schedulerQueueCandidateV1 struct {
	handle        uint64
	kind          SchedulerQueueKindV1
	ownerWorkerID uint32
	steal         bool
	record        *schedulerTicketRecordV1
}

type schedulerTicketLifecycleValidatorV1 func(*schedulerTicketRecordV1) bool

func (queue *SchedulerQueueV1) ClaimNextV1(
	workerID uint32,
) (SchedulerQueueClaimV1, error) {
	return queue.claimNextWithLifecycleV1(
		workerID,
		validSchedulerPublishedLifecycleV1,
		false,
	)
}

func (queue *SchedulerQueueV1) claimNextWithLifecycleV1(
	workerID uint32,
	validPublished schedulerTicketLifecycleValidatorV1,
	executable bool,
) (SchedulerQueueClaimV1, error) {
	if queue == nil || workerID == 0 || workerID > queue.workerCount {
		return SchedulerQueueClaimV1{}, fmt.Errorf("SCHEDQUEUE1028 claim worker is invalid")
	}
	if validPublished == nil || queue.executableRuntime != executable {
		return SchedulerQueueClaimV1{}, fmt.Errorf("SCHEDQUEUE1028 claim lifecycle validator is missing")
	}
	queue.mu.Lock()
	defer queue.mu.Unlock()
	candidates, err := queue.sampleCandidatesLockedV1(workerID, validPublished)
	if err != nil {
		return SchedulerQueueClaimV1{}, err
	}
	if len(candidates) == 0 {
		return SchedulerQueueClaimV1{}, fmt.Errorf("SCHEDQUEUE1029 queue is empty")
	}
	selected := queue.selectCandidateLockedV1(candidates)
	for index := range candidates {
		age := candidates[index].record.slot.ReadyAge.Load()
		if index == selected {
			candidates[index].record.slot.ReadyAge.Store(0)
			continue
		}
		if age < SchedulerReadyAgeSaturationV1 {
			candidates[index].record.slot.ReadyAge.Store(age + 1)
		}
	}
	candidate := candidates[selected]
	record := candidate.record
	ticketState, ticketGeneration, ticketOK := schedulerTicketControlStateV1(record)
	publishedControl := record.controlLoadV1()
	claimedControl := schedulerTicketControlWordV1(
		SchedulerTicketClaimedV1,
		ticketGeneration,
	)
	if !ticketOK || ticketState != SchedulerTicketPublishedV1 ||
		!runtimeabi.ValidKernelTicketControlTransitionV1(
			publishedControl,
			claimedControl,
		) || !record.controlCASV1(publishedControl, claimedControl) {
		return SchedulerQueueClaimV1{},
			fmt.Errorf("SCHEDQUEUE1030 ticket claim CAS lost")
	}
	if !record.slot.ReadyQueueKind.CompareAndSwap(
		uint32(candidate.kind),
		uint32(SchedulerQueueNoneV1),
	) {
		panic("SCHEDQUEUE1031 queue claim kind CAS was corrupted")
	}
	queue.consumeCandidateLockedV1(candidate)
	if candidate.kind == SchedulerQueueGlobalV1 {
		if queue.globalStreak < SchedulerMaximumConsecutiveGlobalV1 {
			queue.globalStreak++
		}
	} else {
		queue.globalStreak = 0
	}
	return SchedulerQueueClaimV1{
		TicketHandle:                 candidate.handle,
		ActorSlot:                    record.descriptor.actorSlot,
		ActorGeneration:              record.descriptor.actorGeneration,
		PreclaimActivationGeneration: record.descriptor.preclaimActivationGeneration,
		QueueKind:                    candidate.kind,
		OwnerWorkerID:                candidate.ownerWorkerID,
		Source:                       record.descriptor.source,
		NonExecutable:                !executable,
		PromotionEligible:            false,
		ExecutedActorInstructions:    0,
	}, nil
}

func (queue *SchedulerQueueV1) sampleCandidatesLockedV1(
	workerID uint32,
	validPublished schedulerTicketLifecycleValidatorV1,
) ([]schedulerQueueCandidateV1, error) {
	candidates := make([]schedulerQueueCandidateV1, 0, 3)
	local := &queue.locals[workerID-1]
	if local.countV1() != 0 {
		position := (local.bottom - 1) % SchedulerLocalQueueCapacityV1
		candidate, err := queue.candidateForHandleLockedV1(
			local.cells[position],
			SchedulerQueueLocalV1,
			workerID,
			false,
			validPublished,
		)
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, candidate)
	}
	if queue.global.countV1() != 0 {
		position := queue.global.head % SchedulerGlobalQueueCapacityV1
		if queue.global.sequences[position] != queue.global.head+1 {
			return nil, fmt.Errorf("SCHEDQUEUE1031 GLOBAL sequence cell is corrupt")
		}
		candidate, err := queue.candidateForHandleLockedV1(
			queue.global.handles[position],
			SchedulerQueueGlobalV1,
			0,
			false,
			validPublished,
		)
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, candidate)
	}
	if queue.workerCount > 1 {
		start := queue.stealCursor[workerID-1]
		for offset := uint32(0); offset < queue.workerCount; offset++ {
			victimID := (start+offset)%queue.workerCount + 1
			if victimID == workerID {
				continue
			}
			victim := &queue.locals[victimID-1]
			if victim.countV1() == 0 {
				continue
			}
			position := victim.top % SchedulerLocalQueueCapacityV1
			candidate, err := queue.candidateForHandleLockedV1(
				victim.cells[position],
				SchedulerQueueLocalV1,
				victimID,
				true,
				validPublished,
			)
			if err != nil {
				return nil, err
			}
			queue.stealCursor[workerID-1] = victimID % queue.workerCount
			candidates = append(candidates, candidate)
			break
		}
	}
	return candidates, nil
}

func (queue *SchedulerQueueV1) candidateForHandleLockedV1(
	handle uint64,
	kind SchedulerQueueKindV1,
	ownerWorkerID uint32,
	steal bool,
	validPublished schedulerTicketLifecycleValidatorV1,
) (schedulerQueueCandidateV1, error) {
	ticketGeneration, slotPlusOne, ok := runtimeabi.DecodeKernelHandleV1(handle)
	if !ok || slotPlusOne > ActorTaskRecordCountV1 {
		return schedulerQueueCandidateV1{},
			fmt.Errorf("SCHEDQUEUE1032 queue cell handle is invalid")
	}
	record := &queue.tickets[slotPlusOne-1]
	controlState, controlGeneration, controlOK := schedulerTicketControlStateV1(record)
	if !record.attached || record.executable != queue.executableRuntime ||
		record.handle != handle ||
		!controlOK || controlGeneration != ticketGeneration ||
		controlState != SchedulerTicketPublishedV1 ||
		record.descriptor.queueKind != kind ||
		record.descriptor.ownerWorkerID != ownerWorkerID ||
		record.descriptor.nonExecutable != !record.executable ||
		record.descriptor.promotionEligible ||
		record.slot.ReadyQueueKind.Load() != uint32(kind) ||
		!validSchedulerTicketDescriptorV1(record) ||
		!validPublished(record) {
		return schedulerQueueCandidateV1{},
			fmt.Errorf("SCHEDQUEUE1033 queue cell/ticket binding is corrupt")
	}
	return schedulerQueueCandidateV1{
		handle:        handle,
		kind:          kind,
		ownerWorkerID: ownerWorkerID,
		steal:         steal,
		record:        record,
	}, nil
}

func (queue *SchedulerQueueV1) selectCandidateLockedV1(
	candidates []schedulerQueueCandidateV1,
) int {
	hasSaturated := false
	hasLocal := false
	for index := range candidates {
		if candidates[index].record.slot.ReadyAge.Load() >= SchedulerReadyAgeSaturationV1 {
			hasSaturated = true
		}
		if candidates[index].kind == SchedulerQueueLocalV1 {
			hasLocal = true
		}
	}
	restrictLocal := !hasSaturated && hasLocal &&
		queue.globalStreak >= SchedulerMaximumConsecutiveGlobalV1
	selected := -1
	for index := range candidates {
		candidate := candidates[index]
		if hasSaturated &&
			candidate.record.slot.ReadyAge.Load() < SchedulerReadyAgeSaturationV1 {
			continue
		}
		if restrictLocal && candidate.kind != SchedulerQueueLocalV1 {
			continue
		}
		if selected < 0 || schedulerCandidateBeforeV1(candidate, candidates[selected]) {
			selected = index
		}
	}
	if selected < 0 {
		panic("SCHEDQUEUE1034 fairness sampler selected no candidate")
	}
	return selected
}

func schedulerCandidateBeforeV1(
	left schedulerQueueCandidateV1,
	right schedulerQueueCandidateV1,
) bool {
	leftSlot := left.record.slot
	rightSlot := right.record.slot
	if leftSlot.ReadySequence != rightSlot.ReadySequence {
		return leftSlot.ReadySequence < rightSlot.ReadySequence
	}
	if leftSlot.ActorSlot != rightSlot.ActorSlot {
		return leftSlot.ActorSlot < rightSlot.ActorSlot
	}
	return left.record.actorGeneration < right.record.actorGeneration
}

func (queue *SchedulerQueueV1) consumeCandidateLockedV1(
	candidate schedulerQueueCandidateV1,
) {
	switch candidate.kind {
	case SchedulerQueueLocalV1:
		local := &queue.locals[candidate.ownerWorkerID-1]
		var position uint64
		if candidate.steal {
			position = local.top % SchedulerLocalQueueCapacityV1
			local.top++
		} else {
			local.bottom--
			position = local.bottom % SchedulerLocalQueueCapacityV1
		}
		if local.cells[position] != candidate.handle {
			panic("SCHEDQUEUE1035 LOCAL claim position changed")
		}
		local.cells[position] = 0
		if local.top == local.bottom {
			local.top = 0
			local.bottom = 0
		}
	case SchedulerQueueGlobalV1:
		position := queue.global.head % SchedulerGlobalQueueCapacityV1
		if queue.global.handles[position] != candidate.handle ||
			queue.global.sequences[position] != queue.global.head+1 {
			panic("SCHEDQUEUE1036 GLOBAL claim position changed")
		}
		queue.global.handles[position] = 0
		queue.global.sequences[position] = 0
		queue.global.head++
		if queue.global.head == queue.global.tail {
			queue.global.head = 0
			queue.global.tail = 0
		}
	default:
		panic("SCHEDQUEUE1037 invalid claim queue kind")
	}
}

func (queue *SchedulerQueueV1) CompleteClaimV1(
	claim SchedulerQueueClaimV1,
) (uint64, bool, error) {
	return queue.completeClaimWithLifecycleV1(
		claim,
		validSchedulerClaimSuccessorLifecycleV1,
		false,
	)
}

func (queue *SchedulerQueueV1) completeClaimWithLifecycleV1(
	claim SchedulerQueueClaimV1,
	validSuccessor schedulerTicketLifecycleValidatorV1,
	executable bool,
) (uint64, bool, error) {
	if queue == nil || claim.TicketHandle == 0 ||
		claim.NonExecutable != !executable ||
		claim.PromotionEligible || claim.ExecutedActorInstructions != 0 {
		return 0, false, fmt.Errorf("SCHEDQUEUE1038 claim completion input is invalid")
	}
	if validSuccessor == nil || queue.executableRuntime != executable {
		return 0, false, fmt.Errorf("SCHEDQUEUE1038 claim lifecycle validator is missing")
	}
	queue.mu.Lock()
	defer queue.mu.Unlock()
	ticketGeneration, slotPlusOne, ok := runtimeabi.DecodeKernelHandleV1(claim.TicketHandle)
	if !ok || slotPlusOne > ActorTaskRecordCountV1 {
		return 0, false, fmt.Errorf("SCHEDQUEUE1039 stale claim handle")
	}
	record := &queue.tickets[slotPlusOne-1]
	controlState, controlGeneration, controlOK := schedulerTicketControlStateV1(record)
	if !record.attached || record.executable != executable ||
		record.handle != claim.TicketHandle ||
		!controlOK || controlGeneration != ticketGeneration ||
		controlState != SchedulerTicketClaimedV1 ||
		record.descriptor.actorSlot != claim.ActorSlot ||
		record.descriptor.actorGeneration != claim.ActorGeneration ||
		record.descriptor.preclaimActivationGeneration !=
			claim.PreclaimActivationGeneration ||
		record.descriptor.queueKind != claim.QueueKind ||
		record.descriptor.ownerWorkerID != claim.OwnerWorkerID ||
		record.descriptor.source != claim.Source ||
		record.slot.ReadyQueueKind.Load() != uint32(SchedulerQueueNoneV1) ||
		!validSuccessor(record) {
		return 0, false, fmt.Errorf("SCHEDQUEUE1040 stale or substituted queue claim")
	}
	claimedControl := record.controlLoadV1()
	record.clearDescriptorV1()
	if ticketGeneration == ^uint32(0) {
		record.prepareCancelGenerationV1(
			ticketGeneration,
			uint32(runtimeabi.CancelReasonShutdownV1),
		)
		retiredControl := schedulerTicketControlWordV1(
			SchedulerTicketRetiredV1,
			ticketGeneration,
		)
		if !runtimeabi.ValidKernelTicketControlTransitionV1(
			claimedControl,
			retiredControl,
		) || !record.controlCASV1(claimedControl, retiredControl) {
			panic("SCHEDQUEUE1041 ticket retire CAS was corrupted")
		}
		return record.handle, true, nil
	}
	dormantControl := schedulerTicketControlWordV1(
		SchedulerTicketDormantV1,
		ticketGeneration+1,
	)
	record.prepareCancelGenerationV1(ticketGeneration+1, 0)
	if !runtimeabi.ValidKernelTicketControlTransitionV1(
		claimedControl,
		dormantControl,
	) || !record.controlCASV1(claimedControl, dormantControl) {
		panic("SCHEDQUEUE1042 ticket recycle CAS was corrupted")
	}
	record.handle = runtimeabi.EncodeKernelHandleV1(
		ticketGeneration+1,
		record.slot.ActorSlot,
	)
	record.slot.ReadyTicket = record.handle
	return record.handle, false, nil
}

func (queue *SchedulerQueueV1) TicketStateV1(
	slotPlusOne uint32,
) (SchedulerTicketStateV1, uint32, error) {
	if queue == nil || slotPlusOne == 0 || slotPlusOne > ActorTaskRecordCountV1 {
		return 0, 0, fmt.Errorf("SCHEDQUEUE1041 ticket slot is invalid")
	}
	queue.mu.Lock()
	defer queue.mu.Unlock()
	record := &queue.tickets[slotPlusOne-1]
	if !record.attached {
		return 0, 0, fmt.Errorf("SCHEDQUEUE1042 ticket is not attached")
	}
	state, generation, ok := schedulerTicketControlStateV1(record)
	if !ok {
		return 0, 0, fmt.Errorf("SCHEDQUEUE1043 ticket control is corrupt")
	}
	return state, generation, nil
}

func (queue *SchedulerQueueV1) unbindExecutableTicketV2(
	slot *ActorSlotV1,
	actorGeneration uint64,
) error {
	if queue == nil || slot == nil || actorGeneration == 0 || slot.ActorSlot == 0 ||
		slot.ActorSlot > ActorTaskRecordCountV1 {
		return fmt.Errorf("SCHEDQUEUE1043 executable ticket unbind identity is invalid")
	}
	queue.mu.Lock()
	defer queue.mu.Unlock()
	record := &queue.tickets[slot.ActorSlot-1]
	state, generation, ok := schedulerTicketControlStateV1(record)
	handleGeneration, slotPlusOne, handleOK := runtimeabi.DecodeKernelHandleV1(record.handle)
	if !queue.executableRuntime || !record.attached || !record.executable ||
		record.kernelTicket == nil || record.slot != slot ||
		record.actorGeneration != actorGeneration || slot.Generation != actorGeneration ||
		state != SchedulerTicketDormantV1 || !ok || !handleOK ||
		handleGeneration != generation || slotPlusOne != slot.ActorSlot ||
		slot.ReadyTicket != record.handle ||
		SchedulerQueueKindV1(slot.ReadyQueueKind.Load()) != SchedulerQueueNoneV1 ||
		record.descriptor != (schedulerTicketDescriptorV1{}) ||
		record.kernelTicket.Slot.DescriptorStorage != ([96]byte{}) ||
		record.kernelTicket.Slot.Flags.Load() != 0 ||
		record.kernelTicket.Slot.ResultEpoch.Load() != 0 {
		return fmt.Errorf("SCHEDQUEUE1043 executable ticket is not unbind-ready DORMANT")
	}
	if err := record.kernelTicket.UnbindActivationV1(); err != nil {
		return fmt.Errorf("SCHEDQUEUE1043 unbind Kernel activation ticket: %w", err)
	}
	slot.ReadyTicket = 0
	record.attached = false
	record.executable = false
	record.slot = nil
	record.actorGeneration = 0
	record.handle = 0
	record.kernelTicket = nil
	record.descriptor = schedulerTicketDescriptorV1{}
	record.control.Store(0)
	return nil
}

func (queue *SchedulerQueueV1) PrepareParkV1(
	workerID uint32,
) (SchedulerParkTokenV1, error) {
	if queue == nil || workerID == 0 || workerID > queue.workerCount {
		return SchedulerParkTokenV1{}, fmt.Errorf("SCHEDQUEUE1043 park worker is invalid")
	}
	queue.mu.Lock()
	defer queue.mu.Unlock()
	if queue.workAvailableLockedV1() {
		return SchedulerParkTokenV1{}, fmt.Errorf("SCHEDQUEUE1044 work predicate is true")
	}
	bit := uint64(1) << (workerID - 1)
	if queue.parkingMask&bit != 0 {
		return SchedulerParkTokenV1{}, fmt.Errorf("SCHEDQUEUE1045 worker already published PARKING")
	}
	queue.parkingMask |= bit
	return SchedulerParkTokenV1{
		WorkerID:           workerID,
		ParkEpoch:          queue.parkEpoch[workerID-1],
		ShutdownGeneration: queue.shutdownGeneration,
		NonExecutable:      true,
		PromotionEligible:  false,
	}, nil
}

func (queue *SchedulerQueueV1) CommitParkV1(
	token SchedulerParkTokenV1,
) (bool, error) {
	if queue == nil || token.WorkerID == 0 || token.WorkerID > queue.workerCount ||
		!token.NonExecutable || token.PromotionEligible {
		return false, fmt.Errorf("SCHEDQUEUE1046 park token is invalid")
	}
	queue.mu.Lock()
	defer queue.mu.Unlock()
	bit := uint64(1) << (token.WorkerID - 1)
	if queue.parkingMask&bit == 0 ||
		queue.parkEpoch[token.WorkerID-1] != token.ParkEpoch ||
		queue.shutdownGeneration != token.ShutdownGeneration ||
		queue.workAvailableLockedV1() {
		queue.parkingMask &^= bit
		return false, nil
	}
	return true, nil
}

func (queue *SchedulerQueueV1) WakeWorkerV1(
	workerID uint32,
) (SchedulerQueueWakeV1, error) {
	if queue == nil || workerID == 0 || workerID > queue.workerCount {
		return SchedulerQueueWakeV1{}, fmt.Errorf("SCHEDQUEUE1047 wake worker is invalid")
	}
	queue.mu.Lock()
	defer queue.mu.Unlock()
	woken := make([]uint32, 0, 1)
	return SchedulerQueueWakeV1{
		WokenWorkers:      queue.wakeWorkerIntoLockedV1(workerID, woken),
		NonExecutable:     true,
		PromotionEligible: false,
	}, nil
}

func (queue *SchedulerQueueV1) WakeAllV1() SchedulerQueueWakeV1 {
	if queue == nil {
		return SchedulerQueueWakeV1{}
	}
	queue.mu.Lock()
	defer queue.mu.Unlock()
	woken := make([]uint32, 0, queue.workerCount)
	return SchedulerQueueWakeV1{
		WokenWorkers:      queue.wakeAllIntoLockedV1(woken),
		NonExecutable:     true,
		PromotionEligible: false,
	}
}

func (queue *SchedulerQueueV1) wakeForPublicationLockedV1(
	kind SchedulerQueueKindV1,
	ownerWorkerID uint32,
	woken []uint32,
) []uint32 {
	if kind == SchedulerQueueLocalV1 {
		return queue.wakeWorkerIntoLockedV1(ownerWorkerID, woken)
	}
	return queue.wakeAllIntoLockedV1(woken)
}

func (queue *SchedulerQueueV1) wakeWorkerIntoLockedV1(
	workerID uint32,
	woken []uint32,
) []uint32 {
	if queue.parkEpoch[workerID-1] == ^uint64(0) {
		panic("SCHEDQUEUE1048 park epoch is exhausted")
	}
	queue.parkEpoch[workerID-1]++
	bit := uint64(1) << (workerID - 1)
	if queue.parkingMask&bit == 0 {
		return woken
	}
	queue.parkingMask &^= bit
	return append(woken, workerID)
}

func (queue *SchedulerQueueV1) wakeAllIntoLockedV1(woken []uint32) []uint32 {
	mask := queue.parkingMask
	queue.parkingMask = 0
	for workerID := uint32(1); workerID <= queue.workerCount; workerID++ {
		bit := uint64(1) << (workerID - 1)
		if mask&bit == 0 {
			continue
		}
		if queue.parkEpoch[workerID-1] == ^uint64(0) {
			panic("SCHEDQUEUE1049 park epoch is exhausted")
		}
		queue.parkEpoch[workerID-1]++
		woken = append(woken, workerID)
	}
	return woken
}

func (queue *SchedulerQueueV1) workAvailableLockedV1() bool {
	if queue.global.countV1() != 0 {
		return true
	}
	for index := range queue.locals {
		if queue.locals[index].countV1() != 0 {
			return true
		}
	}
	return false
}

func (queue *SchedulerQueueV1) SnapshotV1() SchedulerQueueSnapshotV1 {
	if queue == nil {
		return SchedulerQueueSnapshotV1{}
	}
	queue.mu.Lock()
	defer queue.mu.Unlock()
	localPublished := make([]uint32, len(queue.locals))
	localReserved := make([]uint32, len(queue.locals))
	for index := range queue.locals {
		localPublished[index] = queue.locals[index].countV1()
		localReserved[index] = queue.locals[index].reserved
	}
	return SchedulerQueueSnapshotV1{
		WorkerCount:               queue.workerCount,
		LocalCapacityPerWorker:    queue.localLimit,
		GlobalCapacity:            queue.globalLimit,
		LocalPublished:            localPublished,
		LocalReserved:             localReserved,
		GlobalPublished:           queue.global.countV1(),
		GlobalReserved:            queue.global.reserved,
		ParkingMask:               queue.parkingMask,
		ShutdownGeneration:        queue.shutdownGeneration,
		NonExecutable:             true,
		PromotionEligible:         false,
		ExecutedActorInstructions: 0,
		MappedStackCount:          0,
		CreatedWorkerCount:        0,
		CreatedThreadCount:        0,
		CreatedReactorCount:       0,
	}
}

func (queue *SchedulerQueueV1) ValidateV1() error {
	return queue.validateWithLifecycleV1(
		validSchedulerPublishedLifecycleV1,
		validSchedulerClaimSuccessorLifecycleV1,
		false,
	)
}

func (queue *SchedulerQueueV1) validateWithLifecycleV1(
	validPublished schedulerTicketLifecycleValidatorV1,
	validClaimSuccessor schedulerTicketLifecycleValidatorV1,
	executable bool,
) error {
	if queue == nil {
		return fmt.Errorf("SCHEDQUEUE1050 queue is missing")
	}
	if validPublished == nil || validClaimSuccessor == nil ||
		queue.executableRuntime != executable {
		return fmt.Errorf("SCHEDQUEUE1050 queue lifecycle validator is missing")
	}
	queue.mu.Lock()
	defer queue.mu.Unlock()
	if queue.workerCount == 0 || queue.workerCount > SchedulerMaximumWorkersV1 ||
		queue.localLimit == 0 || queue.localLimit > SchedulerLocalQueueCapacityV1 ||
		queue.globalLimit == 0 || queue.globalLimit > SchedulerGlobalQueueCapacityV1 ||
		len(queue.locals) != int(queue.workerCount) ||
		len(queue.parkEpoch) != int(queue.workerCount) ||
		len(queue.stealCursor) != int(queue.workerCount) {
		return fmt.Errorf("SCHEDQUEUE1051 queue bounds are corrupt")
	}
	seen := make(map[uint64]SchedulerQueueKindV1)
	for index := range queue.locals {
		local := &queue.locals[index]
		if local.bottom < local.top || local.countV1()+local.reserved > queue.localLimit ||
			local.reserved != 0 {
			return fmt.Errorf("SCHEDQUEUE1052 LOCAL credit conservation failed")
		}
		for position := local.top; position < local.bottom; position++ {
			handle := local.cells[position%SchedulerLocalQueueCapacityV1]
			if err := addSchedulerQueueCellV1(seen, handle, SchedulerQueueLocalV1); err != nil {
				return err
			}
		}
	}
	if queue.global.tail < queue.global.head ||
		queue.global.countV1()+queue.global.reserved > queue.globalLimit ||
		queue.global.reserved != 0 {
		return fmt.Errorf("SCHEDQUEUE1053 GLOBAL credit conservation failed")
	}
	for position := queue.global.head; position < queue.global.tail; position++ {
		cell := position % SchedulerGlobalQueueCapacityV1
		if queue.global.sequences[cell] != position+1 {
			return fmt.Errorf("SCHEDQUEUE1054 GLOBAL sequence ring is corrupt")
		}
		if err := addSchedulerQueueCellV1(
			seen,
			queue.global.handles[cell],
			SchedulerQueueGlobalV1,
		); err != nil {
			return err
		}
	}
	for index := range queue.tickets {
		record := &queue.tickets[index]
		if !record.attached {
			continue
		}
		if record.executable != executable || record.slot == nil ||
			record.actorGeneration == 0 || record.handle == 0 ||
			record.slot.ActorSlot != uint32(index+1) ||
			record.slot.Generation != record.actorGeneration ||
			record.slot.ReadyTicket != record.handle ||
			record.slot.ReadyAge.Load() > SchedulerReadyAgeSaturationV1 {
			return fmt.Errorf("SCHEDQUEUE1055 attached ticket identity is corrupt")
		}
		generation, slotPlusOne, ok := runtimeabi.DecodeKernelHandleV1(record.handle)
		controlState, controlGeneration, controlOK :=
			schedulerTicketControlStateV1(record)
		if !ok || !controlOK || generation != controlGeneration ||
			slotPlusOne != uint32(index+1) {
			return fmt.Errorf("SCHEDQUEUE1056 attached ticket handle is stale")
		}
		if executable && (record.kernelTicket == nil ||
			record.kernelTicket.Slot.DomainHandle != record.slot.MemoryDomainHandle ||
			record.kernelTicket.Slot.OwnerGeneration != record.actorGeneration ||
			record.kernelTicket.Slot.DescriptorContractDigest !=
				runtimeabi.ActivationDescriptorDigestBytesV1() ||
			record.kernelTicket.Slot.Flags.Load() != 0 ||
			record.kernelTicket.Slot.ResultEpoch.Load() != 0) {
			return fmt.Errorf("SCHEDQUEUE1056 executable Kernel ticket binding is corrupt")
		}
		queueKind := SchedulerQueueKindV1(record.slot.ReadyQueueKind.Load())
		cellKind, inQueue := seen[record.handle]
		switch controlState {
		case SchedulerTicketDormantV1, SchedulerTicketRetiredV1:
			if inQueue || queueKind != SchedulerQueueNoneV1 ||
				record.descriptor != (schedulerTicketDescriptorV1{}) ||
				(executable && record.kernelTicket.Slot.DescriptorStorage != ([96]byte{})) {
				return fmt.Errorf("SCHEDQUEUE1057 inactive ticket retains publication state")
			}
		case SchedulerTicketPublishedV1:
			if !inQueue || cellKind != queueKind ||
				queueKind != record.descriptor.queueKind ||
				!validSchedulerTicketDescriptorV1(record) ||
				!validPublished(record) {
				return fmt.Errorf("SCHEDQUEUE1058 published ticket/cell conservation failed")
			}
		case SchedulerTicketClaimedV1:
			if inQueue || queueKind != SchedulerQueueNoneV1 ||
				!validSchedulerTicketDescriptorV1(record) ||
				(!validPublished(record) &&
					!validClaimSuccessor(record)) {
				return fmt.Errorf("SCHEDQUEUE1059 claimed ticket retains a queue cell")
			}
		case SchedulerTicketReservingV1:
			return fmt.Errorf("SCHEDQUEUE1060 RESERVING leaked outside publication")
		default:
			return fmt.Errorf("SCHEDQUEUE1061 ticket state is invalid")
		}
		delete(seen, record.handle)
	}
	if len(seen) != 0 {
		return fmt.Errorf("SCHEDQUEUE1062 queue cell has no ticket owner")
	}
	return nil
}

func addSchedulerQueueCellV1(
	seen map[uint64]SchedulerQueueKindV1,
	handle uint64,
	kind SchedulerQueueKindV1,
) error {
	if handle == 0 || (kind != SchedulerQueueLocalV1 && kind != SchedulerQueueGlobalV1) {
		return fmt.Errorf("SCHEDQUEUE1063 queue cell payload is invalid")
	}
	if _, exists := seen[handle]; exists {
		return fmt.Errorf("SCHEDQUEUE1064 duplicate activation ticket cell")
	}
	seen[handle] = kind
	return nil
}

func validSchedulerTicketDescriptorV1(record *schedulerTicketRecordV1) bool {
	if record == nil || record.slot == nil {
		return false
	}
	descriptor := record.descriptor
	return descriptor.actorSlot == record.slot.ActorSlot &&
		descriptor.actorGeneration == record.actorGeneration &&
		descriptor.preclaimActivationGeneration != 0 &&
		(descriptor.queueKind == SchedulerQueueLocalV1 ||
			descriptor.queueKind == SchedulerQueueGlobalV1) &&
		descriptor.nonExecutable == !record.executable &&
		!descriptor.promotionEligible && record.hasExactExecutableDescriptorV1()
}

func validSchedulerPublishedLifecycleV1(record *schedulerTicketRecordV1) bool {
	if record == nil || record.slot == nil {
		return false
	}
	state, flags, generation, ok := DecodeActorLifecycleWordV1(
		record.slot.LifecycleWord.Load(),
	)
	if !ok || generation != record.descriptor.preclaimActivationGeneration {
		return false
	}
	if record.descriptor.source == SchedulerQueueNonRunningCleanupV1 {
		wantFlags := uint16(
			actorLifecycleQueuedMaskV1 |
				actorLifecycleCancelMaskV1 |
				actorLifecycleTerminalMaskV1,
		)
		return state == ActorLifecycleCleanupScheduledV1 && flags == wantFlags
	}
	return state == ActorLifecycleScheduledV1 &&
		flags == uint16(actorLifecycleQueuedMaskV1)
}

func validSchedulerClaimSuccessorLifecycleV1(record *schedulerTicketRecordV1) bool {
	if record == nil || record.slot == nil ||
		record.descriptor.preclaimActivationGeneration >= actorLifecycleGenerationMaxV1 {
		return false
	}
	state, _, generation, ok := DecodeActorLifecycleWordV1(
		record.slot.LifecycleWord.Load(),
	)
	if !ok || generation != record.descriptor.preclaimActivationGeneration+1 {
		return false
	}
	if record.descriptor.source == SchedulerQueueNonRunningCleanupV1 {
		return state == ActorLifecycleCleanupRunningV1
	}
	return state == ActorLifecycleRunningV1
}
