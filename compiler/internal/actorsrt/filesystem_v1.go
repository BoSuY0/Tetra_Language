package actorsrt

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"sync"

	"tetra_language/compiler/internal/runtimeabi"
)

const (
	FilesystemNativeIOProviderSHA256V1 = "651f2055478dd0bf365a886b299b4a9" +
		"14260eb64284daa7ecf7b73f363fc7008"
	FilesystemBlockingContractSHA256V1 = runtimeabi.KernelBlockingContractSHA256V1

	FilesystemWholeFileLimitBytesV1 = uint64(64 * 1024 * 1024)
	FilesystemPendingIOLimitBytesV1 = uint64(256 * 1024 * 1024)
	FilesystemParentLimitBytesV1    = uint64(1024 * 1024 * 1024)
	FilesystemMaximumPathBytesV1    = uint64(4095)
	FilesystemQuiescenceTimeoutNSV1 = uint64(30_000_000_000)
)

var (
	ErrFilesystemInvalidV1           = errors.New("filesystem authority is invalid")
	ErrFilesystemStaleV1             = errors.New("filesystem authority is stale")
	ErrFilesystemResourceExhaustedV1 = errors.New(
		"filesystem bounded resource is exhausted",
	)
	ErrFilesystemBusyV1     = errors.New("filesystem authority is busy")
	ErrFilesystemCorruptV1  = errors.New("filesystem authority is corrupt")
	ErrFilesystemFailStopV1 = errors.New("filesystem quiescence timeout requires fail-stop")
)

type FilesystemWorkerV1 struct {
	Ordinal       uint32
	Persistent    bool
	FSBase        uint64
	R15           uint64
	WorkerBinding uint64
	MemrtAttached bool
}

type FilesystemBootstrapCapabilityV1 struct {
	Slot              uint32
	RawFD             int32
	Class             runtimeabi.FdCapabilityClassV1
	Access            runtimeabi.FdCapabilityAccessV1
	Generation        uint32
	OwnerDomainHandle uint64
	IdentityDigest    [32]byte
	Flags             uint32
}

// FilesystemRequestV1 is the CPU-owned source boundary. It contains typed
// capability handles only. A raw fd can enter the runtime only through the
// closed bootstrap capability method above.
type FilesystemRequestV1 struct {
	Scope                   ScopeRefV1
	OwnerGeneration         uint64
	ExpectedCompletionEpoch uint64
	OperationKind           runtimeabi.BlockingOperationKindV1
	DomainHandle            uint64
	ActorSlotPtr            uint64
	ActorGeneration         uint64
	OwnerWorkerHandle       uint64
	DirectoryCapability     uint64
	FileCapability          uint64
	Path                    []byte
	Access                  runtimeabi.FdCapabilityAccessV1
	FileOffset              uint64
	BufferPtr               uint64
	BufferBytes             uint64
	RequestedBytes          uint64
	ResultPtr               uint64
	DeadlineNS              uint64
	OperationCookie         uint64
	Input                   []byte
}

type FilesystemOperationV1 struct {
	DescriptorHandle uint64
	BindingHandle    uint64
	PinLeaseHandle   uint64
	DescriptorSlot   uint32
}

type FilesystemResultV1 struct {
	Operation  FilesystemOperationV1
	Scope      TaskScopeIOResultV1
	Completion FilesystemCompletionV1
}

type FilesystemCompletionV1 struct {
	DescriptorHandle  uint64
	Status            int32
	Flags             uint32
	PositiveErrno     uint32
	CompletedBytes    uint64
	ResultValue       int64
	OperationCookie   uint64
	ActorGeneration   uint64
	OwnerWorkerHandle uint64
	ResultDigest      [32]byte
}

type FilesystemSnapshotV1 struct {
	WorkerCount         uint32
	DescriptorCapacity  uint32
	CapabilityCapacity  uint32
	ActiveDescriptors   uint32
	QueuedDescriptors   uint32
	ParentPinnedBytes   uint64
	ChildPinnedBytes    uint64
	QuiescenceTimeoutNS uint64
	ShutdownDeadlineNS  uint64
	Closing             bool
	Quiesced            bool
	FailStop            bool
	CapabilitiesSealed  bool
	Workers             [runtimeabi.MaximumBlockingWorkersV1]FilesystemWorkerV1
}

type filesystemOperationMetaV1 struct {
	operation           FilesystemOperationV1
	ownerGeneration     uint64
	operationCookie     uint64
	pinnedBytes         uint64
	queued              bool
	claimedWorker       uint32
	completionPublished bool
	active              bool
}

type filesystemShutdownStateV1 uint8

const (
	filesystemShutdownOpenV1 filesystemShutdownStateV1 = iota
	filesystemShutdownClosingV1
	filesystemShutdownQuiescedV1
	filesystemShutdownFailStopV1
)

// FilesystemRuntimeV1 composes the frozen blocking descriptor model with the
// structured-scope binding index. It does not execute syscalls. Only one of
// the four auxiliary worker identities can publish a syscall observation.
type FilesystemRuntimeV1 struct {
	scopes *TaskScopeKernelRuntimeV1

	mu            sync.Mutex
	descriptors   [runtimeabi.BlockingQueueCapacityV1]*runtimeabi.KernelBlockingDescriptorModelV1
	meta          [runtimeabi.BlockingQueueCapacityV1]filesystemOperationMetaV1
	pinGeneration [runtimeabi.BlockingQueueCapacityV1]uint32
	queue         [runtimeabi.BlockingQueueCapacityV1]uint64
	queueHead     uint32
	queueCount    uint32

	capabilities  [runtimeabi.FdCapabilityCapacityV1]*runtimeabi.FdCapabilitySlotModelV1
	registrations [runtimeabi.ReactorRegistrationCapacityV1]*runtimeabi.ReactorRegistrationModelV1
	workers       [runtimeabi.MaximumBlockingWorkersV1]FilesystemWorkerV1

	activeDescriptors  uint32
	parentPinnedBytes  uint64
	childPinnedBytes   uint64
	shutdown           filesystemShutdownStateV1
	shutdownDeadline   uint64
	capabilitiesSealed bool
}

func ValidateFilesystemTopologyV1(workerCount uint32, descriptorCount uint32) error {
	if workerCount != runtimeabi.MaximumBlockingWorkersV1 ||
		descriptorCount != runtimeabi.BlockingQueueCapacityV1 {
		return ErrFilesystemInvalidV1
	}
	return nil
}

func NewFilesystemRuntimeV1(
	scopes *TaskScopeKernelRuntimeV1,
) (*FilesystemRuntimeV1, error) {
	if scopes == nil || scopes.scopes == nil {
		return nil, ErrFilesystemInvalidV1
	}
	if err := ValidateFilesystemTopologyV1(
		runtimeabi.MaximumBlockingWorkersV1,
		runtimeabi.BlockingQueueCapacityV1,
	); err != nil {
		return nil, err
	}
	runtimeState := &FilesystemRuntimeV1{scopes: scopes}
	for index := uint32(0); index < runtimeabi.BlockingQueueCapacityV1; index++ {
		descriptor, err := runtimeabi.NewKernelBlockingDescriptorModelV1(index, 1)
		if err != nil {
			return nil, err
		}
		runtimeState.descriptors[index] = descriptor
		runtimeState.pinGeneration[index] = 1
	}
	for index := range runtimeState.workers {
		runtimeState.workers[index] = FilesystemWorkerV1{
			Ordinal:    uint32(index) + 1,
			Persistent: true,
		}
	}
	return runtimeState, nil
}

// BindBootstrapCapabilityV1 is the only raw-fd import boundary in this model.
// Production binds it before READY from the authenticated Kernel bootstrap.
func (runtimeState *FilesystemRuntimeV1) BindBootstrapCapabilityV1(
	input FilesystemBootstrapCapabilityV1,
) (uint64, error) {
	if runtimeState == nil || input.Slot >= runtimeabi.FdCapabilityCapacityV1 ||
		(input.Class != runtimeabi.FdCapabilityClassDirectoryV1 &&
			input.Class != runtimeabi.FdCapabilityClassRegularV1) ||
		input.IdentityDigest == ([32]byte{}) {
		return 0, ErrFilesystemInvalidV1
	}
	runtimeState.mu.Lock()
	defer runtimeState.mu.Unlock()
	if runtimeState.shutdown != filesystemShutdownOpenV1 || runtimeState.capabilitiesSealed ||
		runtimeState.capabilities[input.Slot] != nil ||
		runtimeState.registrations[input.Slot] != nil {
		return 0, ErrFilesystemStaleV1
	}
	capability, err := runtimeabi.NewFdCapabilitySlotModelV1(
		input.Slot,
		input.RawFD,
		input.Class,
		input.Access,
		input.Generation,
	)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrFilesystemInvalidV1, err)
	}
	if err := capability.BindAuthorityV1(
		input.OwnerDomainHandle,
		input.IdentityDigest,
		input.Flags,
	); err != nil {
		return 0, fmt.Errorf("%w: %v", ErrFilesystemInvalidV1, err)
	}
	registration, err := runtimeabi.NewReactorRegistrationModelV1(
		input.RawFD,
		input.Generation,
		capability.HandleV1(),
	)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrFilesystemInvalidV1, err)
	}
	runtimeState.capabilities[input.Slot] = capability
	runtimeState.registrations[input.Slot] = registration
	return capability.HandleV1(), nil
}

func (runtimeState *FilesystemRuntimeV1) ReserveOutputCapabilityV1(
	slot uint32,
	generation uint32,
) (uint64, error) {
	if runtimeState == nil || slot >= runtimeabi.FdCapabilityCapacityV1 || generation == 0 {
		return 0, ErrFilesystemInvalidV1
	}
	runtimeState.mu.Lock()
	defer runtimeState.mu.Unlock()
	if runtimeState.shutdown != filesystemShutdownOpenV1 || runtimeState.capabilitiesSealed ||
		runtimeState.capabilities[slot] != nil || runtimeState.registrations[slot] != nil {
		return 0, ErrFilesystemStaleV1
	}
	capability, err := runtimeabi.NewFreeFdCapabilitySlotModelV1(slot, generation)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrFilesystemInvalidV1, err)
	}
	registration, err := runtimeabi.NewFreeReactorRegistrationModelV1(
		generation,
		capability.HandleV1(),
	)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrFilesystemInvalidV1, err)
	}
	runtimeState.capabilities[slot] = capability
	runtimeState.registrations[slot] = registration
	return capability.HandleV1(), nil
}

func (runtimeState *FilesystemRuntimeV1) CapabilityV1(
	handle uint64,
) (*runtimeabi.FdCapabilitySlotModelV1, error) {
	if runtimeState == nil {
		return nil, ErrFilesystemInvalidV1
	}
	runtimeState.mu.Lock()
	defer runtimeState.mu.Unlock()
	return runtimeState.capabilityLockedV1(handle)
}

// AcquireRecycledOutputCapabilityV1 returns only the current generation of an
// exact FREE registry row. It also rebinds the same-index empty registration
// to that generation before another OPENAT2 can reserve it.
func (runtimeState *FilesystemRuntimeV1) AcquireRecycledOutputCapabilityV1(
	slot uint32,
) (uint64, error) {
	if runtimeState == nil || slot >= runtimeabi.FdCapabilityCapacityV1 {
		return 0, ErrFilesystemInvalidV1
	}
	runtimeState.mu.Lock()
	defer runtimeState.mu.Unlock()
	if runtimeState.shutdown == filesystemShutdownFailStopV1 {
		return 0, ErrFilesystemFailStopV1
	}
	capability := runtimeState.capabilities[slot]
	if capability == nil {
		return 0, ErrFilesystemStaleV1
	}
	state, refs, generation, valid := runtimeabi.UnpackFdCapabilityControlV1(
		capability.Record.Control.Load(),
	)
	if !valid || state != runtimeabi.FdCapabilityFreeV1 || refs != 0 ||
		capability.Record.RawFD != -1 || capability.Record.Class != 0 ||
		capability.Record.Access != 0 || capability.Record.Flags != 0 ||
		capability.Record.OwnerDomainHandle != 0 ||
		capability.Record.IdentityDigest != ([32]byte{}) {
		return 0, ErrFilesystemStaleV1
	}
	handle := capability.HandleV1()
	registration, err := runtimeabi.NewFreeReactorRegistrationModelV1(generation, handle)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrFilesystemCorruptV1, err)
	}
	runtimeState.registrations[slot] = registration
	return handle, nil
}

func (runtimeState *FilesystemRuntimeV1) SubmitV1(
	request FilesystemRequestV1,
) (FilesystemOperationV1, error) {
	if runtimeState == nil {
		return FilesystemOperationV1{}, ErrFilesystemInvalidV1
	}
	runtimeState.mu.Lock()
	defer runtimeState.mu.Unlock()
	if runtimeState.shutdown == filesystemShutdownFailStopV1 {
		return FilesystemOperationV1{}, ErrFilesystemFailStopV1
	}
	if runtimeState.shutdown != filesystemShutdownOpenV1 {
		return FilesystemOperationV1{}, ErrFilesystemBusyV1
	}
	if err := validateFilesystemRequestV1(request); err != nil {
		return FilesystemOperationV1{}, err
	}
	authority, err := runtimeState.authorityLockedV1(request)
	if err != nil {
		return FilesystemOperationV1{}, err
	}
	runtimeState.capabilitiesSealed = true
	slot, descriptorHandle, err := runtimeState.reserveDescriptorLockedV1()
	if err != nil {
		return FilesystemOperationV1{}, err
	}
	pinnedBytes := filesystemPinnedBytesV1(request)
	if err := runtimeState.reserveCreditsLockedV1(pinnedBytes); err != nil {
		return FilesystemOperationV1{}, err
	}
	creditsReserved := true
	defer func() {
		if creditsReserved {
			_ = runtimeState.releaseCreditsLockedV1(pinnedBytes)
		}
	}()
	pinHandle := runtimeabi.EncodeKernelHandleV1(runtimeState.pinGeneration[slot], slot+1)
	template := buildFilesystemDescriptorV1(request, pinHandle)
	model := runtimeState.descriptors[slot]
	preparedHandle, err := model.PrepareWithAuthorityV1(template, authority)
	if err != nil {
		return FilesystemOperationV1{}, fmt.Errorf("%w: %v", ErrFilesystemInvalidV1, err)
	}
	if preparedHandle != descriptorHandle {
		if preparedHandle != 0 {
			if cancelErr := model.CancelV1(
				preparedHandle,
				runtimeabi.CancelReasonShutdownV1,
			); cancelErr == nil {
				_ = model.ConsumeV1(preparedHandle)
			}
		}
		return FilesystemOperationV1{}, ErrFilesystemCorruptV1
	}
	bindingHandle, err := runtimeState.scopes.SubmitScopeIOV1(TaskScopeIORequestV1{
		Scope:                   request.Scope,
		OwnerGeneration:         request.OwnerGeneration,
		ExpectedCompletionEpoch: request.ExpectedCompletionEpoch,
		DescriptorKind:          TaskScopeKernelDescriptorBlockingV1,
		DescriptorHandle:        descriptorHandle,
		OperationCookie:         request.OperationCookie,
		PinnedBytes:             pinnedBytes,
		SubmitStatus:            TaskScopeKernelSubmitOKV1,
	})
	if err != nil {
		cancelErr := model.CancelV1(descriptorHandle, runtimeabi.CancelReasonShutdownV1)
		consumeErr := error(nil)
		if cancelErr == nil {
			consumeErr = model.ConsumeV1(descriptorHandle)
		}
		if cancelErr != nil || consumeErr != nil {
			runtimeState.shutdown = filesystemShutdownFailStopV1
			creditsReserved = false
			return FilesystemOperationV1{}, fmt.Errorf(
				"%w: scope rollback failed: cancel=%v consume=%v",
				ErrFilesystemCorruptV1,
				cancelErr,
				consumeErr,
			)
		}
		return FilesystemOperationV1{}, err
	}
	operation := FilesystemOperationV1{
		DescriptorHandle: descriptorHandle,
		BindingHandle:    bindingHandle,
		PinLeaseHandle:   pinHandle,
		DescriptorSlot:   slot,
	}
	if err := model.SubmitV1(descriptorHandle); err != nil {
		runtimeState.retainFatalOperationLockedV1(
			operation,
			request.OwnerGeneration,
			request.OperationCookie,
			pinnedBytes,
			false,
		)
		creditsReserved = false
		return operation, fmt.Errorf("%w: prepared submit failed: %v", ErrFilesystemCorruptV1, err)
	}
	runtimeState.meta[slot] = filesystemOperationMetaV1{
		operation:       operation,
		ownerGeneration: request.OwnerGeneration,
		operationCookie: request.OperationCookie,
		pinnedBytes:     pinnedBytes,
		queued:          true,
		active:          true,
	}
	if err := runtimeState.enqueueLockedV1(descriptorHandle); err != nil {
		runtimeState.retainFatalOperationLockedV1(
			operation,
			request.OwnerGeneration,
			request.OperationCookie,
			pinnedBytes,
			true,
		)
		creditsReserved = false
		return operation, fmt.Errorf("%w: %v", ErrFilesystemCorruptV1, err)
	}
	runtimeState.activeDescriptors++
	creditsReserved = false
	return operation, nil
}

func (runtimeState *FilesystemRuntimeV1) ClaimNextV1(
	workerOrdinal uint32,
) (FilesystemOperationV1, error) {
	if runtimeState == nil || workerOrdinal == 0 ||
		workerOrdinal > runtimeabi.MaximumBlockingWorkersV1 {
		return FilesystemOperationV1{}, ErrFilesystemInvalidV1
	}
	runtimeState.mu.Lock()
	defer runtimeState.mu.Unlock()
	if runtimeState.shutdown == filesystemShutdownFailStopV1 {
		return FilesystemOperationV1{}, ErrFilesystemFailStopV1
	}
	descriptorHandle, err := runtimeState.dequeueLockedV1()
	if err != nil {
		return FilesystemOperationV1{}, err
	}
	_, slotPlusOne, ok := runtimeabi.DecodeKernelHandleV1(descriptorHandle)
	if !ok || slotPlusOne == 0 {
		return FilesystemOperationV1{}, ErrFilesystemCorruptV1
	}
	slot := slotPlusOne - 1
	meta := &runtimeState.meta[slot]
	if !meta.active || !meta.queued || meta.operation.DescriptorHandle != descriptorHandle ||
		meta.claimedWorker != 0 {
		return FilesystemOperationV1{}, ErrFilesystemCorruptV1
	}
	if err := runtimeState.descriptors[slot].ClaimV1(descriptorHandle); err != nil {
		return FilesystemOperationV1{}, fmt.Errorf("%w: %v", ErrFilesystemCorruptV1, err)
	}
	meta.queued = false
	meta.claimedWorker = workerOrdinal
	return meta.operation, nil
}

func (runtimeState *FilesystemRuntimeV1) CompleteClaimedV1(
	operation FilesystemOperationV1,
	workerOrdinal uint32,
	result runtimeabi.KernelBlockingSyscallResultV1,
) error {
	if runtimeState == nil || workerOrdinal == 0 ||
		workerOrdinal > runtimeabi.MaximumBlockingWorkersV1 {
		return ErrFilesystemInvalidV1
	}
	runtimeState.mu.Lock()
	defer runtimeState.mu.Unlock()
	if runtimeState.shutdown == filesystemShutdownFailStopV1 {
		return ErrFilesystemFailStopV1
	}
	meta, model, err := runtimeState.operationLockedV1(operation)
	if err != nil {
		return err
	}
	if meta.queued || meta.claimedWorker != workerOrdinal || meta.completionPublished {
		return ErrFilesystemStaleV1
	}
	if err := model.CompleteV1(operation.DescriptorHandle, result); err != nil {
		return fmt.Errorf("%w: %v", ErrFilesystemInvalidV1, err)
	}
	return runtimeState.publishCompletionLockedV1(meta, model)
}

func (runtimeState *FilesystemRuntimeV1) CancelV1(
	operation FilesystemOperationV1,
	reason runtimeabi.CancelReasonV1,
) error {
	if runtimeState == nil {
		return ErrFilesystemInvalidV1
	}
	runtimeState.mu.Lock()
	defer runtimeState.mu.Unlock()
	if runtimeState.shutdown == filesystemShutdownFailStopV1 {
		return ErrFilesystemFailStopV1
	}
	meta, model, err := runtimeState.operationLockedV1(operation)
	if err != nil {
		return err
	}
	if meta.completionPublished {
		return ErrFilesystemStaleV1
	}
	if err := runtimeState.scopes.CancelKernelScopeIOV1(
		operation.BindingHandle,
		meta.ownerGeneration,
		TaskScopeCancelObservationV1{Status: TaskScopeKernelCancelOKV1},
	); err != nil {
		return err
	}
	if err := model.CancelV1(operation.DescriptorHandle, reason); err != nil {
		return fmt.Errorf("%w: %v", ErrFilesystemCorruptV1, err)
	}
	state, _, valid := runtimeabi.UnpackNativeDescriptorControlV1(model.Descriptor.Control.Load())
	if !valid {
		return ErrFilesystemCorruptV1
	}
	if runtimeabi.BlockingDescriptorStateV1(state) == runtimeabi.BlockingDescriptorCanceledV1 {
		if meta.queued {
			if err := runtimeState.removeQueuedLockedV1(operation.DescriptorHandle); err != nil {
				return err
			}
			meta.queued = false
		}
		return runtimeState.publishCompletionLockedV1(meta, model)
	}
	return nil
}

func (runtimeState *FilesystemRuntimeV1) ConsumeV1(
	operation FilesystemOperationV1,
	ownerGeneration uint64,
) (FilesystemResultV1, error) {
	if runtimeState == nil {
		return FilesystemResultV1{}, ErrFilesystemInvalidV1
	}
	runtimeState.mu.Lock()
	defer runtimeState.mu.Unlock()
	if runtimeState.shutdown == filesystemShutdownFailStopV1 {
		return FilesystemResultV1{}, ErrFilesystemFailStopV1
	}
	meta, model, err := runtimeState.operationLockedV1(operation)
	if err != nil {
		return FilesystemResultV1{}, err
	}
	if !meta.completionPublished || meta.ownerGeneration != ownerGeneration {
		return FilesystemResultV1{}, ErrFilesystemStaleV1
	}
	completion := filesystemCompletionSnapshotV1(&model.Completion)
	if completion.DescriptorHandle != operation.DescriptorHandle ||
		completion.OperationCookie != meta.operationCookie {
		return FilesystemResultV1{}, ErrFilesystemCorruptV1
	}
	scopeResult, err := runtimeState.scopes.ConsumeScopeIOCompletionV1(
		operation.BindingHandle,
		ownerGeneration,
	)
	if err != nil {
		return FilesystemResultV1{}, err
	}
	if err := model.ConsumeV1(operation.DescriptorHandle); err != nil {
		return FilesystemResultV1{}, fmt.Errorf("%w: %v", ErrFilesystemCorruptV1, err)
	}
	// The child charge is always released before its parent charge.
	if err := runtimeState.releaseCreditsLockedV1(meta.pinnedBytes); err != nil {
		runtimeState.shutdown = filesystemShutdownFailStopV1
		return FilesystemResultV1{}, err
	}
	if runtimeState.activeDescriptors == 0 {
		return FilesystemResultV1{}, ErrFilesystemCorruptV1
	}
	runtimeState.activeDescriptors--
	slot := operation.DescriptorSlot
	if runtimeState.pinGeneration[slot] == math.MaxUint32 {
		runtimeState.pinGeneration[slot] = math.MaxUint32
	} else {
		runtimeState.pinGeneration[slot]++
	}
	runtimeState.meta[slot] = filesystemOperationMetaV1{}
	return FilesystemResultV1{
		Operation:  operation,
		Scope:      scopeResult,
		Completion: completion,
	}, nil
}

func (runtimeState *FilesystemRuntimeV1) BeginShutdownV1(nowNS uint64) error {
	if runtimeState == nil || nowNS > math.MaxUint64-FilesystemQuiescenceTimeoutNSV1 {
		return ErrFilesystemInvalidV1
	}
	runtimeState.mu.Lock()
	defer runtimeState.mu.Unlock()
	if runtimeState.shutdown != filesystemShutdownOpenV1 {
		return ErrFilesystemStaleV1
	}
	runtimeState.shutdown = filesystemShutdownClosingV1
	runtimeState.shutdownDeadline = nowNS + FilesystemQuiescenceTimeoutNSV1
	return nil
}

func (runtimeState *FilesystemRuntimeV1) QuiesceV1(nowNS uint64) error {
	if runtimeState == nil {
		return ErrFilesystemInvalidV1
	}
	runtimeState.mu.Lock()
	defer runtimeState.mu.Unlock()
	switch runtimeState.shutdown {
	case filesystemShutdownFailStopV1:
		return ErrFilesystemFailStopV1
	case filesystemShutdownQuiescedV1:
		return nil
	case filesystemShutdownClosingV1:
	default:
		return ErrFilesystemInvalidV1
	}
	if runtimeState.activeDescriptors == 0 && runtimeState.queueCount == 0 &&
		runtimeState.parentPinnedBytes == 0 && runtimeState.childPinnedBytes == 0 {
		runtimeState.shutdown = filesystemShutdownQuiescedV1
		return nil
	}
	if nowNS < runtimeState.shutdownDeadline {
		return ErrFilesystemBusyV1
	}
	// The winning timeout retains every live mapping, pin and descriptor.
	runtimeState.shutdown = filesystemShutdownFailStopV1
	return ErrFilesystemFailStopV1
}

func (runtimeState *FilesystemRuntimeV1) SnapshotV1() FilesystemSnapshotV1 {
	if runtimeState == nil {
		return FilesystemSnapshotV1{}
	}
	runtimeState.mu.Lock()
	defer runtimeState.mu.Unlock()
	return FilesystemSnapshotV1{
		WorkerCount:         runtimeabi.MaximumBlockingWorkersV1,
		DescriptorCapacity:  runtimeabi.BlockingQueueCapacityV1,
		CapabilityCapacity:  runtimeabi.FdCapabilityCapacityV1,
		ActiveDescriptors:   runtimeState.activeDescriptors,
		QueuedDescriptors:   runtimeState.queueCount,
		ParentPinnedBytes:   runtimeState.parentPinnedBytes,
		ChildPinnedBytes:    runtimeState.childPinnedBytes,
		QuiescenceTimeoutNS: FilesystemQuiescenceTimeoutNSV1,
		ShutdownDeadlineNS:  runtimeState.shutdownDeadline,
		Closing:             runtimeState.shutdown == filesystemShutdownClosingV1,
		Quiesced:            runtimeState.shutdown == filesystemShutdownQuiescedV1,
		FailStop:            runtimeState.shutdown == filesystemShutdownFailStopV1,
		CapabilitiesSealed:  runtimeState.capabilitiesSealed,
		Workers:             runtimeState.workers,
	}
}

func validateFilesystemRequestV1(request FilesystemRequestV1) error {
	if request.Scope == (ScopeRefV1{}) || request.OwnerGeneration == 0 ||
		request.OperationKind < runtimeabi.BlockingOperationOpenat2V1 ||
		request.OperationKind > runtimeabi.BlockingOperationCloseV1 ||
		request.OperationCookie == 0 || request.ResultPtr == 0 || request.ResultPtr%64 != 0 ||
		request.DeadlineNS == math.MaxUint64 {
		return ErrFilesystemInvalidV1
	}
	if _, _, ok := runtimeabi.DecodeKernelHandleV1(request.DomainHandle); !ok {
		return ErrFilesystemInvalidV1
	}
	actorOwner := request.ActorSlotPtr != 0 && request.ActorGeneration != 0 &&
		request.OwnerWorkerHandle == 0
	coordinatorOwner := request.ActorSlotPtr == 0 && request.ActorGeneration == 0 &&
		request.OwnerWorkerHandle != 0
	if !actorOwner && !coordinatorOwner {
		return ErrFilesystemInvalidV1
	}
	if uint64(len(request.Path)) > FilesystemMaximumPathBytesV1 ||
		request.BufferBytes > FilesystemWholeFileLimitBytesV1 ||
		uint64(len(request.Input)) > FilesystemWholeFileLimitBytesV1 {
		return ErrFilesystemResourceExhaustedV1
	}
	return validateFilesystemRequestProfileV1(request)
}

func validateFilesystemRequestProfileV1(request FilesystemRequestV1) error {
	pathZero := len(request.Path) == 0
	inputZero := len(request.Input) == 0
	bufferZero := request.BufferPtr == 0 && request.BufferBytes == 0 &&
		request.RequestedBytes == 0
	regularAuthority := request.DirectoryCapability == 0 && pathZero && request.Access == 0
	emptyOperation := regularAuthority && request.FileOffset == 0
	switch request.OperationKind {
	case runtimeabi.BlockingOperationOpenat2V1:
		if request.DirectoryCapability == 0 || request.FileCapability == 0 || pathZero ||
			!inputZero || !bufferZero || request.FileOffset != 0 ||
			(request.Access != runtimeabi.FdCapabilityAccessReadV1 &&
				request.Access != runtimeabi.FdCapabilityAccessWriteV1) {
			return ErrFilesystemInvalidV1
		}
	case runtimeabi.BlockingOperationPreadV1:
		if !regularAuthority || request.FileCapability == 0 || !inputZero ||
			request.BufferPtr == 0 || request.BufferBytes == 0 || request.RequestedBytes == 0 ||
			request.RequestedBytes > request.BufferBytes {
			return ErrFilesystemInvalidV1
		}
	case runtimeabi.BlockingOperationPwriteV1:
		if !regularAuthority || request.FileCapability == 0 || request.BufferPtr == 0 ||
			request.BufferBytes == 0 || request.RequestedBytes == 0 ||
			request.RequestedBytes > request.BufferBytes ||
			uint64(len(request.Input)) != request.RequestedBytes {
			return ErrFilesystemInvalidV1
		}
	case runtimeabi.BlockingOperationFsyncV1, runtimeabi.BlockingOperationCloseV1:
		if !emptyOperation || request.FileCapability == 0 || !inputZero || !bufferZero {
			return ErrFilesystemInvalidV1
		}
	case runtimeabi.BlockingOperationFstatV1:
		if !emptyOperation || request.FileCapability == 0 || !inputZero ||
			request.BufferPtr == 0 || request.BufferBytes != 64 || request.RequestedBytes != 64 {
			return ErrFilesystemInvalidV1
		}
	default:
		return ErrFilesystemInvalidV1
	}
	return nil
}

func buildFilesystemDescriptorV1(
	request FilesystemRequestV1,
	pinHandle uint64,
) *runtimeabi.KernelBlockingDescriptorV1 {
	template := &runtimeabi.KernelBlockingDescriptorV1{
		OperationKind:         uint32(request.OperationKind),
		DomainHandle:          request.DomainHandle,
		ActorSlotPtr:          request.ActorSlotPtr,
		ActorGeneration:       request.ActorGeneration,
		ScopeGeneration:       request.Scope.Generation,
		DirFD:                 -1,
		FD:                    -1,
		FileOffset:            request.FileOffset,
		BufferPtr:             request.BufferPtr,
		BufferBytes:           request.BufferBytes,
		RequestedBytes:        request.RequestedBytes,
		ResultPtr:             request.ResultPtr,
		ResultBytes:           runtimeabi.KernelBlockingCompletionBytesV1,
		DeadlineNS:            request.DeadlineNS,
		OwnerWorkerHandle:     request.OwnerWorkerHandle,
		PinnedLeaseHandle:     pinHandle,
		OperationCookie:       request.OperationCookie,
		ContractDigest:        runtimeabi.KernelBlockingContractDigestBytesV1(),
		DirFDCapabilityHandle: request.DirectoryCapability,
		FDCapabilityHandle:    request.FileCapability,
	}
	switch request.OperationKind {
	case runtimeabi.BlockingOperationOpenat2V1:
		template.PathPtr = filesystemStablePointerV1(request.Path)
		template.PathBytes = uint64(len(request.Path))
		template.InputDigest = sha256.Sum256(request.Path)
		template.Flags = uint32(
			runtimeabi.BlockingFlagNofollowV1 | runtimeabi.BlockingFlagDirectoryBeneathV1,
		)
		if request.Access == runtimeabi.FdCapabilityAccessWriteV1 {
			template.Flags |= uint32(runtimeabi.BlockingFlagWriteExistingV1)
		} else {
			template.Flags |= uint32(runtimeabi.BlockingFlagReadOnlyV1)
		}
	case runtimeabi.BlockingOperationPreadV1:
		template.Flags = uint32(runtimeabi.BlockingFlagReadOnlyV1)
	case runtimeabi.BlockingOperationPwriteV1:
		template.Flags = uint32(runtimeabi.BlockingFlagWriteExistingV1)
		template.InputDigest = sha256.Sum256(request.Input)
	}
	return template
}

func filesystemCompletionSnapshotV1(
	completion *runtimeabi.KernelBlockingCompletionV1,
) FilesystemCompletionV1 {
	if completion == nil {
		return FilesystemCompletionV1{}
	}
	return FilesystemCompletionV1{
		DescriptorHandle:  completion.DescriptorHandle,
		Status:            completion.Status,
		Flags:             completion.Flags,
		PositiveErrno:     completion.PositiveErrno,
		CompletedBytes:    completion.CompletedBytes,
		ResultValue:       completion.ResultValue,
		OperationCookie:   completion.OperationCookie,
		ActorGeneration:   completion.ActorGeneration,
		OwnerWorkerHandle: completion.OwnerWorkerHandle,
		ResultDigest:      completion.ResultDigest,
	}
}

func filesystemStablePointerV1(value []byte) uint64 {
	if len(value) == 0 {
		return 0
	}
	// The model never dereferences the address. A fixed nonzero aligned token
	// represents the already-pinned native buffer in descriptor validation.
	return 0x1000
}

func filesystemPinnedBytesV1(request FilesystemRequestV1) uint64 {
	bytes := request.BufferBytes
	if pathBytes := uint64(len(request.Path)); pathBytes > bytes {
		bytes = pathBytes
	}
	if bytes < runtimeabi.KernelBlockingCompletionBytesV1 {
		bytes = runtimeabi.KernelBlockingCompletionBytesV1
	}
	return bytes
}

func (runtimeState *FilesystemRuntimeV1) authorityLockedV1(
	request FilesystemRequestV1,
) (runtimeabi.KernelBlockingAuthorityV1, error) {
	var directory *runtimeabi.FdCapabilitySlotModelV1
	var file *runtimeabi.FdCapabilitySlotModelV1
	var registration *runtimeabi.ReactorRegistrationModelV1
	var err error
	if request.DirectoryCapability != 0 {
		directory, err = runtimeState.capabilityLockedV1(request.DirectoryCapability)
		if err != nil {
			return runtimeabi.KernelBlockingAuthorityV1{}, err
		}
	}
	if request.FileCapability != 0 {
		file, err = runtimeState.capabilityLockedV1(request.FileCapability)
		if err != nil {
			return runtimeabi.KernelBlockingAuthorityV1{}, err
		}
		_, slotPlusOne, _ := runtimeabi.DecodeKernelHandleV1(request.FileCapability)
		registration = runtimeState.registrations[slotPlusOne-1]
		if registration == nil {
			return runtimeabi.KernelBlockingAuthorityV1{}, ErrFilesystemStaleV1
		}
	}
	authority := runtimeabi.KernelBlockingAuthorityV1{}
	switch request.OperationKind {
	case runtimeabi.BlockingOperationOpenat2V1:
		authority.Directory = directory
		authority.File = file
		authority.Registration = registration
		authority.Input = append([]byte(nil), request.Path...)
	case runtimeabi.BlockingOperationPwriteV1:
		authority.File = file
		authority.Input = append([]byte(nil), request.Input...)
	case runtimeabi.BlockingOperationCloseV1:
		authority.File = file
		authority.Registration = registration
	default:
		authority.File = file
	}
	return authority, nil
}

func (runtimeState *FilesystemRuntimeV1) capabilityLockedV1(
	handle uint64,
) (*runtimeabi.FdCapabilitySlotModelV1, error) {
	_, slotPlusOne, ok := runtimeabi.DecodeKernelHandleV1(handle)
	if !ok || slotPlusOne == 0 || slotPlusOne > runtimeabi.FdCapabilityCapacityV1 {
		return nil, ErrFilesystemStaleV1
	}
	capability := runtimeState.capabilities[slotPlusOne-1]
	if capability == nil || capability.HandleV1() != handle {
		return nil, ErrFilesystemStaleV1
	}
	return capability, nil
}

func (runtimeState *FilesystemRuntimeV1) reserveDescriptorLockedV1() (
	uint32,
	uint64,
	error,
) {
	if runtimeState.activeDescriptors >= runtimeabi.BlockingQueueCapacityV1 {
		return 0, 0, ErrFilesystemResourceExhaustedV1
	}
	for slot, model := range runtimeState.descriptors {
		state, generation, valid := runtimeabi.UnpackNativeDescriptorControlV1(
			model.Descriptor.Control.Load(),
		)
		if valid && runtimeabi.BlockingDescriptorStateV1(state) == runtimeabi.BlockingDescriptorFreeV1 &&
			!runtimeState.meta[slot].active && runtimeState.pinGeneration[slot] != math.MaxUint32 {
			return uint32(slot), runtimeabi.EncodeKernelHandleV1(generation, uint32(slot)+1), nil
		}
	}
	return 0, 0, ErrFilesystemResourceExhaustedV1
}

func (runtimeState *FilesystemRuntimeV1) reserveCreditsLockedV1(bytes uint64) error {
	if bytes == 0 || bytes > FilesystemParentLimitBytesV1 ||
		runtimeState.parentPinnedBytes > FilesystemParentLimitBytesV1-bytes {
		return ErrFilesystemResourceExhaustedV1
	}
	runtimeState.parentPinnedBytes += bytes
	if bytes > FilesystemPendingIOLimitBytesV1 ||
		runtimeState.childPinnedBytes > FilesystemPendingIOLimitBytesV1-bytes {
		runtimeState.parentPinnedBytes -= bytes
		return ErrFilesystemResourceExhaustedV1
	}
	runtimeState.childPinnedBytes += bytes
	return nil
}

func (runtimeState *FilesystemRuntimeV1) releaseCreditsLockedV1(bytes uint64) error {
	if bytes == 0 || runtimeState.childPinnedBytes < bytes || runtimeState.parentPinnedBytes < bytes {
		return ErrFilesystemCorruptV1
	}
	runtimeState.childPinnedBytes -= bytes
	runtimeState.parentPinnedBytes -= bytes
	return nil
}

func (runtimeState *FilesystemRuntimeV1) enqueueLockedV1(handle uint64) error {
	if handle == 0 || runtimeState.queueCount >= runtimeabi.BlockingQueueCapacityV1 {
		return ErrFilesystemResourceExhaustedV1
	}
	for scanned := uint32(0); scanned < runtimeabi.BlockingQueueCapacityV1; scanned++ {
		index := (runtimeState.queueHead + scanned) % runtimeabi.BlockingQueueCapacityV1
		if runtimeState.queue[index] == 0 {
			runtimeState.queue[index] = handle
			runtimeState.queueCount++
			return nil
		}
	}
	return ErrFilesystemCorruptV1
}

func (runtimeState *FilesystemRuntimeV1) dequeueLockedV1() (uint64, error) {
	if runtimeState.queueCount == 0 {
		return 0, ErrFilesystemBusyV1
	}
	for scanned := uint32(0); scanned < runtimeabi.BlockingQueueCapacityV1; scanned++ {
		index := (runtimeState.queueHead + scanned) % runtimeabi.BlockingQueueCapacityV1
		handle := runtimeState.queue[index]
		if handle == 0 {
			continue
		}
		runtimeState.queue[index] = 0
		runtimeState.queueHead = (index + 1) % runtimeabi.BlockingQueueCapacityV1
		runtimeState.queueCount--
		return handle, nil
	}
	return 0, ErrFilesystemCorruptV1
}

func (runtimeState *FilesystemRuntimeV1) removeQueuedLockedV1(handle uint64) error {
	if runtimeState.queueCount == 0 {
		return ErrFilesystemCorruptV1
	}
	for index := range runtimeState.queue {
		if runtimeState.queue[index] == handle {
			runtimeState.queue[index] = 0
			runtimeState.queueCount--
			return nil
		}
	}
	return ErrFilesystemCorruptV1
}

func (runtimeState *FilesystemRuntimeV1) operationLockedV1(
	operation FilesystemOperationV1,
) (*filesystemOperationMetaV1, *runtimeabi.KernelBlockingDescriptorModelV1, error) {
	if operation.DescriptorSlot >= runtimeabi.BlockingQueueCapacityV1 ||
		operation.DescriptorHandle == 0 || operation.BindingHandle == 0 ||
		operation.PinLeaseHandle == 0 {
		return nil, nil, ErrFilesystemInvalidV1
	}
	meta := &runtimeState.meta[operation.DescriptorSlot]
	if !meta.active || meta.operation != operation {
		return nil, nil, ErrFilesystemStaleV1
	}
	return meta, runtimeState.descriptors[operation.DescriptorSlot], nil
}

func (runtimeState *FilesystemRuntimeV1) retainFatalOperationLockedV1(
	operation FilesystemOperationV1,
	ownerGeneration uint64,
	operationCookie uint64,
	pinnedBytes uint64,
	queued bool,
) {
	runtimeState.meta[operation.DescriptorSlot] = filesystemOperationMetaV1{
		operation:       operation,
		ownerGeneration: ownerGeneration,
		operationCookie: operationCookie,
		pinnedBytes:     pinnedBytes,
		queued:          queued,
		active:          true,
	}
	runtimeState.activeDescriptors++
	runtimeState.shutdown = filesystemShutdownFailStopV1
}

func (runtimeState *FilesystemRuntimeV1) publishCompletionLockedV1(
	meta *filesystemOperationMetaV1,
	model *runtimeabi.KernelBlockingDescriptorModelV1,
) error {
	if meta == nil || model == nil || meta.completionPublished ||
		model.Completion.DescriptorHandle != meta.operation.DescriptorHandle ||
		model.Completion.OperationCookie != meta.operationCookie {
		return ErrFilesystemStaleV1
	}
	if err := runtimeState.scopes.PublishKernelScopeIOCompletionV1(TaskScopeIOCompletionV1{
		DescriptorKind:   TaskScopeKernelDescriptorBlockingV1,
		DescriptorHandle: meta.operation.DescriptorHandle,
		OperationCookie:  meta.operationCookie,
		ResultCode:       int64(model.Completion.Status),
		ResultBytes:      model.Completion.CompletedBytes,
	}); err != nil {
		return err
	}
	meta.completionPublished = true
	return nil
}
