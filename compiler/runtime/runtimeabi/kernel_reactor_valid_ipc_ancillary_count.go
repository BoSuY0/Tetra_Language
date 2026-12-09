package runtimeabi

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sync"
	"sync/atomic"
	"syscall"
)

func validIPCAncillaryCountV1(
	profile IPCAncillaryProfileV1,
	completedBytes uint64,
	count uint32,
) bool {
	if completedBytes == 0 {
		return count == 0
	}
	switch profile {
	case IPCAncillaryNoneV1:
		return count == 0
	case IPCAncillaryReceiveCredentialsOnlyV1:
		return count == 1
	case IPCAncillaryReceiveCredentialsOneFDV1:
		return count == 1 || count == 2
	case IPCAncillaryReceiveExactOneFDOnlyV1:
		return count == 1
	default:
		return false
	}
}

func validInotifyRecordsV1(value []byte) bool {
	if len(value) < 16 {
		return false
	}
	for len(value) != 0 {
		if len(value) < 16 {
			return false
		}
		nameBytes := uint64(binary.LittleEndian.Uint32(value[12:16]))
		if nameBytes%4 != 0 || nameBytes > uint64(len(value)-16) {
			return false
		}
		value = value[16+int(nameBytes):]
	}
	return true
}

func (model *KernelReactorDescriptorModelV1) PublishCanceledV1(handle uint64) error {
	return model.publishCanceledV1(handle, nil, false)
}

func (model *KernelReactorDescriptorModelV1) PublishRegisteredCanceledV1(
	handle uint64,
	detachObservation *ReactorEpollCtlObservationV1,
) error {
	return model.publishCanceledV1(handle, detachObservation, true)
}

func (model *KernelReactorDescriptorModelV1) publishCanceledV1(
	handle uint64,
	detachObservation *ReactorEpollCtlObservationV1,
	requireCapability bool,
) error {
	if model == nil {
		return fmt.Errorf("KREACTOR1121 missing descriptor model")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	generation, err := model.validateHandleV1(handle)
	if err != nil {
		return err
	}
	cancelGeneration, reason, ok := UnpackCancelWordV1(model.Descriptor.CancelWord.Load())
	if !ok || cancelGeneration != generation || reason == 0 {
		return fmt.Errorf("KREACTOR1122 cancellation reason is not closed")
	}
	if requireCapability != model.capabilityRefHeld {
		return fmt.Errorf("KREACTOR1163 cancellation authority namespace mismatch")
	}
	if model.directionAttached {
		if model.registration == nil || detachObservation == nil {
			return fmt.Errorf("KREACTOR1164 attached cancellation lacks epoll detach proof")
		}
	} else if detachObservation != nil {
		return fmt.Errorf("KREACTOR1165 unattached cancellation supplied epoll evidence")
	}
	if model.directionAttached {
		if err := model.registration.DetachV1(model.direction, *detachObservation); err != nil {
			return err
		}
		model.directionReserved = false
		model.directionAttached = false
	} else if model.capabilityRefHeld && model.directionReserved {
		if model.registration == nil {
			return fmt.Errorf("KREACTOR1171 unattached cancellation lost its registration")
		}
		if err := model.registration.ReleaseReservedDirectionV1(model.direction, handle); err != nil {
			return err
		}
		model.directionReserved = false
	}
	requested, _ := PackNativeDescriptorControlV1(
		uint8(ReactorDescriptorCancelRequestedV1),
		generation,
	)
	canceling, _ := PackNativeDescriptorControlV1(uint8(ReactorDescriptorCancelingV1), generation)
	if model.Descriptor.Control.Load() == requested &&
		!model.Descriptor.Control.CompareAndSwap(requested, canceling) {
		return fmt.Errorf("KREACTOR1183 EAGAIN cancellation handoff CAS lost")
	}
	building, err := beginNativeCompletionV1(&model.Completion.Control, generation)
	if err != nil {
		return err
	}
	canceled, _ := PackNativeDescriptorControlV1(uint8(ReactorDescriptorCanceledV1), generation)
	if !model.Descriptor.Control.CompareAndSwap(canceling, canceled) {
		free, _ := PackNativeCompletionControlV1(NativeCompletionFreeV1, generation)
		model.Completion.Control.CompareAndSwap(building, free)
		return fmt.Errorf("KREACTOR1123 descriptor is not CANCELING")
	}
	status := ExecStatusCanceledV1
	if reason == CancelReasonDeadlineV1 {
		status = ExecStatusDeadlineExceededV1
	}
	model.Completion.DescriptorHandle = handle
	model.Completion.Status = int32(status)
	model.Completion.Flags = uint32(ReactorCompletionCancellationObservedV1)
	model.Completion.OperationCookie = model.Descriptor.OperationCookie
	model.Completion.ActorGeneration = model.Descriptor.ActorGeneration
	model.Completion.OwnerWorkerHandle = model.Descriptor.OwnerWorkerHandle
	model.Completion.IPCSessionHandle = model.Descriptor.IPCSessionHandle
	model.Completion.TransientFDLeaseHandle = model.Descriptor.TransientFDLeaseHandle
	model.Completion.TransferObjectHandle = model.Descriptor.TransferObjectHandle
	return publishNativeCompletionV1(&model.Completion.Control, building, generation)
}

func (model *KernelReactorDescriptorModelV1) ConsumeV1(handle uint64) error {
	if model == nil {
		return fmt.Errorf("KREACTOR1124 missing descriptor model")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	generation, err := model.validateHandleV1(handle)
	if err != nil {
		return err
	}
	if model.directionAttached || model.directionReserved {
		return fmt.Errorf("KREACTOR1166 completion cannot consume before direction release")
	}
	err = consumeNativeDescriptorV1(
		&model.Descriptor.Control,
		&model.Completion.Control,
		&model.Descriptor.CancelWord,
		generation,
		[]NativeDescriptorStateV1{ReactorDescriptorCompletedV1, ReactorDescriptorCanceledV1},
		ReactorDescriptorRetiredV1,
		func() error {
			if !model.capabilityRefHeld {
				return nil
			}
			if model.capability == nil || model.capability.FdCapabilityV1 == nil {
				return fmt.Errorf("KREACTOR1167 retained fd reference lost its capability")
			}
			return model.capability.ReleaseRefV1()
		},
		func() {
			clearKernelReactorDescriptorPayloadV1(&model.Descriptor)
			clearKernelReactorCompletionPayloadV1(&model.Completion)
		},
	)
	if err != nil {
		return err
	}
	model.capability = nil
	model.registration = nil
	model.capabilityRefHeld = false
	model.directionReserved = false
	model.directionAttached = false
	model.direction = 0
	return nil
}

func (model *KernelReactorDescriptorModelV1) validateHandleV1(handle uint64) (uint32, error) {
	generation, slotPlusOne, ok := DecodeKernelHandleV1(handle)
	if !ok || slotPlusOne != model.slot+1 {
		return 0, fmt.Errorf("KREACTOR1125 stale or foreign descriptor handle")
	}
	_, currentGeneration, valid := UnpackNativeDescriptorControlV1(model.Descriptor.Control.Load())
	if !valid || currentGeneration != generation {
		return 0, fmt.Errorf("KREACTOR1126 descriptor generation mismatch")
	}
	return generation, nil
}

func (model *KernelReactorDescriptorModelV1) validateHandleStateV1(
	handle uint64,
	want NativeDescriptorStateV1,
) (uint32, error) {
	generation, err := model.validateHandleV1(handle)
	if err != nil {
		return 0, err
	}
	state, _, ok := UnpackNativeDescriptorControlV1(model.Descriptor.Control.Load())
	if !ok || NativeDescriptorStateV1(state) != want {
		return 0, fmt.Errorf("KREACTOR1157 descriptor state mismatch")
	}
	return generation, nil
}

func (model *KernelReactorDescriptorModelV1) transitionV1(
	handle uint64,
	from NativeDescriptorStateV1,
	to NativeDescriptorStateV1,
) error {
	generation, err := model.validateHandleV1(handle)
	if err != nil {
		return err
	}
	old, _ := PackNativeDescriptorControlV1(uint8(from), generation)
	next, _ := PackNativeDescriptorControlV1(uint8(to), generation)
	if !model.Descriptor.Control.CompareAndSwap(old, next) {
		return fmt.Errorf("KREACTOR1127 invalid full-control transition %d to %d", from, to)
	}
	return nil
}

// KernelBlockingDescriptorModelV1 owns one fixed Blocking I/O descriptor and
// its one-to-one completion record.
type KernelBlockingDescriptorModelV1 struct {
	Descriptor       KernelBlockingDescriptorV1
	Completion       KernelBlockingCompletionV1
	slot             uint32
	directory        *FdCapabilitySlotModelV1
	file             *FdCapabilitySlotModelV1
	registration     *ReactorRegistrationModelV1
	directoryRefHeld bool
	fileRefHeld      bool
	outputReserved   bool
	outputInstalled  bool
	closePrepared    bool
	closeObserved    bool
	input            []byte
	mu               sync.Mutex
}

// KernelBlockingAuthorityV1 contains the already-authenticated authority
// records consumed while resolving one raw Blocking I/O descriptor. Input is
// the exact path or write prefix whose digest is frozen into the template.
type KernelBlockingAuthorityV1 struct {
	Directory    *FdCapabilitySlotModelV1
	File         *FdCapabilitySlotModelV1
	Registration *ReactorRegistrationModelV1
	Input        []byte
}

func NewKernelBlockingDescriptorModelV1(
	slot uint32,
	generation uint32,
) (*KernelBlockingDescriptorModelV1, error) {
	if slot >= BlockingQueueCapacityV1 || generation == 0 {
		return nil, fmt.Errorf("KBLOCK1101 descriptor slot or generation exceeds the fixed queue")
	}
	model := &KernelBlockingDescriptorModelV1{slot: slot}
	control, _ := PackNativeDescriptorControlV1(uint8(BlockingDescriptorFreeV1), generation)
	completion, _ := PackNativeCompletionControlV1(NativeCompletionFreeV1, generation)
	cancel, _ := PackCancelWordV1(generation, 0)
	model.Descriptor.Control.Store(control)
	model.Descriptor.CancelWord.Store(cancel)
	model.Completion.Control.Store(completion)
	return model, nil
}

func (model *KernelBlockingDescriptorModelV1) PrepareV1(
	template *KernelBlockingDescriptorV1,
) (uint64, error) {
	if model == nil {
		return 0, fmt.Errorf("KBLOCK1102 missing descriptor model")
	}
	if err := ValidateKernelBlockingDescriptorTemplateV1(template); err != nil {
		return 0, err
	}
	return 0, fmt.Errorf("KBLOCK1130 blocking operation requires capability-bound preparation")
}

func (model *KernelBlockingDescriptorModelV1) PrepareWithAuthorityV1(
	template *KernelBlockingDescriptorV1,
	authority KernelBlockingAuthorityV1,
) (uint64, error) {
	if model == nil {
		return 0, fmt.Errorf("KBLOCK1131 missing descriptor model")
	}
	if err := ValidateKernelBlockingDescriptorTemplateV1(template); err != nil {
		return 0, err
	}
	if err := validateKernelBlockingInputV1(template, authority.Input); err != nil {
		return 0, err
	}
	kind := BlockingOperationKindV1(template.OperationKind)
	switch kind {
	case BlockingOperationOpenat2V1:
		return model.prepareOpenat2V1(template, authority)
	case BlockingOperationPreadV1, BlockingOperationPwriteV1,
		BlockingOperationFsyncV1, BlockingOperationFstatV1:
		return model.prepareRegularOperationV1(template, authority)
	case BlockingOperationCloseV1:
		return model.prepareCloseV1(template, authority)
	default:
		return 0, fmt.Errorf("KBLOCK1132 unknown Blocking I/O authority profile")
	}
}

func validateKernelBlockingInputV1(
	template *KernelBlockingDescriptorV1,
	input []byte,
) error {
	kind := BlockingOperationKindV1(template.OperationKind)
	switch kind {
	case BlockingOperationOpenat2V1:
		if uint64(len(input)) != template.PathBytes ||
			sha256.Sum256(input) != template.InputDigest {
			return fmt.Errorf("KBLOCK1133 OPENAT2 path digest substitution")
		}
		if len(input) == 0 || input[0] == '/' || bytes.IndexByte(input, 0) >= 0 {
			return fmt.Errorf("KBLOCK1161 OPENAT2 path is empty, absolute or contains NUL")
		}
		for _, component := range bytes.Split(input, []byte{'/'}) {
			if bytes.Equal(component, []byte("..")) {
				return fmt.Errorf("KBLOCK1162 OPENAT2 path contains a parent component")
			}
		}
	case BlockingOperationPwriteV1:
		if uint64(len(input)) != template.RequestedBytes ||
			sha256.Sum256(input) != template.InputDigest {
			return fmt.Errorf("KBLOCK1134 PWRITE input digest substitution")
		}
	default:
		if len(input) != 0 {
			return fmt.Errorf("KBLOCK1135 input bytes supplied to a non-input operation")
		}
	}
	return nil
}

func (model *KernelBlockingDescriptorModelV1) prepareOpenat2V1(
	template *KernelBlockingDescriptorV1,
	authority KernelBlockingAuthorityV1,
) (uint64, error) {
	if authority.Directory == nil || authority.File == nil || authority.Registration == nil {
		return 0, fmt.Errorf("KBLOCK1136 OPENAT2 authority set mismatch")
	}
	if err := authority.Directory.AcquireRefV1(); err != nil {
		return 0, err
	}
	releaseDirectory := true
	defer func() {
		if releaseDirectory {
			_ = authority.Directory.ReleaseRefV1()
		}
	}()
	if err := validateBlockingOpenat2DirectoryV1(template, authority.Directory); err != nil {
		return 0, err
	}
	if err := validateBlockingFreeOutputV1(template, authority.File); err != nil {
		return 0, err
	}
	if err := validateBlockingFreeOutputRegistrationV1(template, authority.Registration); err != nil {
		return 0, err
	}
	wantAccess := FdCapabilityAccessReadV1
	if BlockingFlagV1(template.Flags)&BlockingFlagWriteExistingV1 != 0 {
		wantAccess = FdCapabilityAccessWriteV1
	}
	if err := authority.File.ReserveOpenat2OutputV1(
		template.DirFDCapabilityHandle,
		template.OperationCookie,
		wantAccess,
		template.DomainHandle,
		template.InputDigest,
	); err != nil {
		return 0, err
	}
	releaseOutput := true
	defer func() {
		if releaseOutput {
			_ = authority.File.ReleaseReservedV1()
		}
	}()
	if err := validateBlockingReservedOutputV1(template, authority.File); err != nil {
		return 0, err
	}
	handle, err := model.prepareValidatedV1(
		template,
		authority.Directory.Record.RawFD,
		-1,
		authority.Directory,
		authority.File,
		authority.Registration,
		authority.Input,
		true,
		false,
		true,
		false,
	)
	if err != nil {
		return 0, err
	}
	releaseOutput = false
	releaseDirectory = false
	return handle, nil
}

func (model *KernelBlockingDescriptorModelV1) prepareRegularOperationV1(
	template *KernelBlockingDescriptorV1,
	authority KernelBlockingAuthorityV1,
) (uint64, error) {
	if authority.Directory != nil || authority.File == nil || authority.Registration != nil {
		return 0, fmt.Errorf("KBLOCK1137 regular-file authority set mismatch")
	}
	if err := authority.File.AcquireRefV1(); err != nil {
		return 0, err
	}
	releaseFile := true
	defer func() {
		if releaseFile {
			_ = authority.File.ReleaseRefV1()
		}
	}()
	if err := validateBlockingRegularFileV1(template, authority.File, true); err != nil {
		return 0, err
	}
	handle, err := model.prepareValidatedV1(
		template,
		-1,
		authority.File.Record.RawFD,
		nil,
		authority.File,
		nil,
		authority.Input,
		false,
		true,
		false,
		false,
	)
	if err != nil {
		return 0, err
	}
	releaseFile = false
	return handle, nil
}

func (model *KernelBlockingDescriptorModelV1) prepareCloseV1(
	template *KernelBlockingDescriptorV1,
	authority KernelBlockingAuthorityV1,
) (uint64, error) {
	if authority.Directory != nil || authority.File == nil || authority.Registration == nil {
		return 0, fmt.Errorf("KBLOCK1138 CLOSE authority set mismatch")
	}
	if err := validateBlockingRegularFileV1(template, authority.File, false); err != nil {
		return 0, err
	}
	rawFD := authority.File.Record.RawFD
	if err := authority.File.PrepareCloseV1(); err != nil {
		return 0, err
	}
	rollbackCapability := true
	defer func() {
		if rollbackCapability {
			_ = authority.File.CancelCloseV1()
		}
	}()
	if err := authority.Registration.PrepareCloseV1(template.FDCapabilityHandle, rawFD); err != nil {
		return 0, err
	}
	rollbackRegistration := true
	defer func() {
		if rollbackRegistration {
			_ = authority.Registration.CancelCloseV1(template.FDCapabilityHandle, rawFD)
		}
	}()
	handle, err := model.prepareValidatedV1(
		template,
		-1,
		rawFD,
		nil,
		authority.File,
		authority.Registration,
		nil,
		false,
		false,
		false,
		true,
	)
	if err != nil {
		return 0, err
	}
	rollbackRegistration = false
	rollbackCapability = false
	return handle, nil
}

func (model *KernelBlockingDescriptorModelV1) prepareValidatedV1(
	template *KernelBlockingDescriptorV1,
	resolvedDirFD int32,
	resolvedFD int32,
	directory *FdCapabilitySlotModelV1,
	file *FdCapabilitySlotModelV1,
	registration *ReactorRegistrationModelV1,
	input []byte,
	directoryRefHeld bool,
	fileRefHeld bool,
	outputReserved bool,
	closePrepared bool,
) (uint64, error) {
	model.mu.Lock()
	defer model.mu.Unlock()
	if model.directory != nil || model.file != nil || model.registration != nil ||
		model.directoryRefHeld || model.fileRefHeld || model.outputReserved ||
		model.outputInstalled || model.closePrepared || model.closeObserved || len(model.input) != 0 {
		return 0, fmt.Errorf("KBLOCK1139 descriptor retained stale fd authority")
	}
	old := model.Descriptor.Control.Load()
	state, generation, ok := UnpackNativeDescriptorControlV1(old)
	if !ok || BlockingDescriptorStateV1(state) != BlockingDescriptorFreeV1 {
		return 0, fmt.Errorf("KBLOCK1103 descriptor is not FREE")
	}
	freeCompletion, _ := PackNativeCompletionControlV1(NativeCompletionFreeV1, generation)
	if model.Completion.Control.Load() != freeCompletion {
		return 0, fmt.Errorf("KBLOCK1104 completion is not FREE at the descriptor generation")
	}
	reserved, _ := PackNativeDescriptorControlV1(uint8(BlockingDescriptorReservedV1), generation)
	if !model.Descriptor.Control.CompareAndSwap(old, reserved) {
		return 0, fmt.Errorf("KBLOCK1105 FREE to RESERVED full-control CAS lost")
	}
	copyKernelBlockingDescriptorPayloadV1(&model.Descriptor, template)
	model.Descriptor.DirFD = resolvedDirFD
	model.Descriptor.FD = resolvedFD
	cancel, _ := PackCancelWordV1(generation, 0)
	model.Descriptor.CancelWord.Store(cancel)
	model.directory = directory
	model.file = file
	model.registration = registration
	model.directoryRefHeld = directoryRefHeld
	model.fileRefHeld = fileRefHeld
	model.outputReserved = outputReserved
	model.closePrepared = closePrepared
	model.input = append(model.input[:0], input...)
	return EncodeKernelHandleV1(generation, model.slot+1), nil
}

func validateBlockingOpenat2DirectoryV1(
	descriptor *KernelBlockingDescriptorV1,
	capability *FdCapabilitySlotModelV1,
) error {
	if capability == nil || capability.FdCapabilityV1 == nil ||
		capability.HandleV1() != descriptor.DirFDCapabilityHandle {
		return fmt.Errorf("KBLOCK1140 OPENAT2 directory capability handle substitution")
	}
	record := &capability.Record
	state, refs, _, ok := UnpackFdCapabilityControlV1(record.Control.Load())
	access := FdCapabilityAccessV1(record.Access)
	if !ok || state != FdCapabilityOpenV1 || refs == 0 || record.RawFD < 0 ||
		FdCapabilityClassV1(record.Class) != FdCapabilityClassDirectoryV1 ||
		(access != FdCapabilityAccessReadV1 && access != FdCapabilityAccessReadWriteV1) ||
		record.OwnerDomainHandle != descriptor.DomainHandle || record.IdentityDigest == ([32]byte{}) {
		return fmt.Errorf("KBLOCK1141 OPENAT2 directory authority is not live and bound")
	}
	return nil
}

func validateBlockingReservedOutputV1(
	descriptor *KernelBlockingDescriptorV1,
	capability *FdCapabilitySlotModelV1,
) error {
	if capability == nil || capability.FdCapabilityV1 == nil ||
		capability.HandleV1() != descriptor.FDCapabilityHandle {
		return fmt.Errorf("KBLOCK1142 OPENAT2 output capability handle substitution")
	}
	record := &capability.Record
	state, refs, _, ok := UnpackFdCapabilityControlV1(record.Control.Load())
	wantAccess := FdCapabilityAccessReadV1
	if BlockingFlagV1(descriptor.Flags)&BlockingFlagWriteExistingV1 != 0 {
		wantAccess = FdCapabilityAccessWriteV1
	}
	if !ok || state != FdCapabilityReservedV1 || refs != 0 || record.RawFD != -1 ||
		FdCapabilityClassV1(record.Class) != FdCapabilityClassRegularV1 ||
		FdCapabilityAccessV1(record.Access) != wantAccess ||
		record.OwnerDomainHandle != descriptor.DomainHandle ||
		record.IdentityDigest != openat2OutputIdentityDigestV1(
			mustKernelHandleGenerationV1(descriptor.DirFDCapabilityHandle),
			descriptor.OperationCookie,
			wantAccess,
			descriptor.InputDigest,
		) {
		return fmt.Errorf("KBLOCK1143 OPENAT2 output is not authenticated RESERVED")
	}
	return nil
}

func validateBlockingFreeOutputV1(
	descriptor *KernelBlockingDescriptorV1,
	capability *FdCapabilitySlotModelV1,
) error {
	if capability == nil || capability.FdCapabilityV1 == nil ||
		capability.HandleV1() != descriptor.FDCapabilityHandle {
		return fmt.Errorf("KBLOCK1156 OPENAT2 free output handle substitution")
	}
	record := &capability.Record
	state, refs, _, ok := UnpackFdCapabilityControlV1(record.Control.Load())
	if !ok || state != FdCapabilityFreeV1 || refs != 0 || record.RawFD != -1 ||
		record.Class != 0 || record.Access != 0 || record.Flags != 0 ||
		record.OwnerDomainHandle != 0 || record.IdentityDigest != ([32]byte{}) {
		return fmt.Errorf("KBLOCK1157 OPENAT2 output slot is not exact FREE")
	}
	return nil
}

func validateBlockingFreeOutputRegistrationV1(
	descriptor *KernelBlockingDescriptorV1,
	registration *ReactorRegistrationModelV1,
) error {
	if registration == nil || registration.fdCapabilityHandle != descriptor.FDCapabilityHandle {
		return fmt.Errorf("KBLOCK1158 OPENAT2 output registration handle substitution")
	}
	registration.mu.Lock()
	defer registration.mu.Unlock()
	state, attached, generation, ok := unpackReactorRegistrationControlV1(
		registration.Record.Control.Load(),
	)
	_, slotPlusOne, handleOK := DecodeKernelHandleV1(descriptor.FDCapabilityHandle)
	if registration.poisoned || !ok || !handleOK || state != ReactorRegistrationFreeV1 ||
		attached != 0 || generation != registration.generation ||
		registration.slotPlusOne != slotPlusOne || registration.Record.FDCapabilityHandle != 0 ||
		registration.Record.RawFD != -1 || registration.Record.CurrentMask != 0 ||
		registration.Record.ReadDescriptorHandle.Load() != 0 ||
		registration.Record.WriteDescriptorHandle.Load() != 0 ||
		registration.Record.ReadMask != 0 || registration.Record.WriteMask != 0 ||
		registration.Record.EventToken != 0 {
		return fmt.Errorf("KBLOCK1159 OPENAT2 output registration is not exact FREE")
	}
	return nil
}

func mustKernelHandleGenerationV1(handle uint64) uint32 {
	generation, _, _ := DecodeKernelHandleV1(handle)
	return generation
}

func validateBlockingRegularFileV1(
	descriptor *KernelBlockingDescriptorV1,
	capability *FdCapabilitySlotModelV1,
	referenceHeld bool,
) error {
	if capability == nil || capability.FdCapabilityV1 == nil ||
		capability.HandleV1() != descriptor.FDCapabilityHandle {
		return fmt.Errorf("KBLOCK1144 regular-file capability handle substitution")
	}
	record := &capability.Record
	state, refs, _, ok := UnpackFdCapabilityControlV1(record.Control.Load())
	if !ok || state != FdCapabilityOpenV1 || record.RawFD < 0 ||
		FdCapabilityClassV1(record.Class) != FdCapabilityClassRegularV1 ||
		record.OwnerDomainHandle != descriptor.DomainHandle || record.IdentityDigest == ([32]byte{}) ||
		(referenceHeld && refs == 0) || (!referenceHeld && refs != 0) {
		return fmt.Errorf("KBLOCK1145 regular-file authority is not live and bound")
	}
	access := FdCapabilityAccessV1(record.Access)
	readable := access == FdCapabilityAccessReadV1 || access == FdCapabilityAccessReadWriteV1
	writable := access == FdCapabilityAccessWriteV1 || access == FdCapabilityAccessReadWriteV1
	validAccess := false
	switch BlockingOperationKindV1(descriptor.OperationKind) {
	case BlockingOperationPreadV1:
		validAccess = readable
	case BlockingOperationPwriteV1, BlockingOperationFsyncV1:
		validAccess = writable
	case BlockingOperationFstatV1, BlockingOperationCloseV1:
		validAccess = readable || writable
	}
	if !validAccess {
		return fmt.Errorf("KBLOCK1146 regular-file access substitution")
	}
	return nil
}

func (model *KernelBlockingDescriptorModelV1) validateBlockingAuthorityV1() error {
	switch BlockingOperationKindV1(model.Descriptor.OperationKind) {
	case BlockingOperationOpenat2V1:
		if !model.directoryRefHeld || model.directory == nil || model.file == nil ||
			model.registration == nil || !model.outputReserved || model.outputInstalled {
			return fmt.Errorf("KBLOCK1165 OPENAT2 retained authority mismatch")
		}
		if err := validateBlockingOpenat2DirectoryV1(&model.Descriptor, model.directory); err != nil {
			return err
		}
		if model.directory.Record.RawFD != model.Descriptor.DirFD {
			return fmt.Errorf("KBLOCK1166 OPENAT2 resolved directory raw-fd substitution")
		}
		if err := validateBlockingReservedOutputV1(&model.Descriptor, model.file); err != nil {
			return err
		}
		return validateBlockingFreeOutputRegistrationV1(&model.Descriptor, model.registration)
	case BlockingOperationPreadV1, BlockingOperationPwriteV1,
		BlockingOperationFsyncV1, BlockingOperationFstatV1:
		if !model.fileRefHeld || model.file == nil || model.directory != nil ||
			model.registration != nil {
			return fmt.Errorf("KBLOCK1167 regular-file retained authority mismatch")
		}
		if err := validateBlockingRegularFileV1(&model.Descriptor, model.file, true); err != nil {
			return err
		}
		if model.file.Record.RawFD != model.Descriptor.FD {
			return fmt.Errorf("KBLOCK1168 resolved regular-file raw-fd substitution")
		}
		return nil
	case BlockingOperationCloseV1:
		return model.validatePreparedCloseV1()
	default:
		return fmt.Errorf("KBLOCK1169 unknown retained authority operation")
	}
}

func (model *KernelBlockingDescriptorModelV1) validatePreparedCloseV1() error {
	if model.file == nil || model.file.FdCapabilityV1 == nil || model.registration == nil ||
		!model.closePrepared || model.closeObserved ||
		model.file.HandleV1() != model.Descriptor.FDCapabilityHandle {
		return fmt.Errorf("KBLOCK1170 CLOSE retained authority mismatch")
	}
	record := &model.file.Record
	state, refs, _, ok := UnpackFdCapabilityControlV1(record.Control.Load())
	access := FdCapabilityAccessV1(record.Access)
	if !ok || state != FdCapabilityClosingV1 || refs != 1 ||
		record.RawFD != model.Descriptor.FD ||
		FdCapabilityClassV1(record.Class) != FdCapabilityClassRegularV1 ||
		(access != FdCapabilityAccessReadV1 && access != FdCapabilityAccessWriteV1 &&
			access != FdCapabilityAccessReadWriteV1) ||
		record.OwnerDomainHandle != model.Descriptor.DomainHandle || record.IdentityDigest == ([32]byte{}) {
		return fmt.Errorf("KBLOCK1171 CLOSE capability is not exact CLOSING(1)")
	}
	model.registration.mu.Lock()
	defer model.registration.mu.Unlock()
	registrationState, attached, generation, registrationOK := unpackReactorRegistrationControlV1(
		model.registration.Record.Control.Load(),
	)
	if model.registration.poisoned || !registrationOK ||
		registrationState != ReactorRegistrationUnbindingV1 ||
		generation != model.registration.generation || attached != 0 ||
		model.registration.Record.FDCapabilityHandle != model.Descriptor.FDCapabilityHandle ||
		model.registration.Record.RawFD != model.Descriptor.FD ||
		model.registration.Record.ReadDescriptorHandle.Load() != 0 ||
		model.registration.Record.WriteDescriptorHandle.Load() != 0 ||
		model.registration.Record.ReadMask != 0 || model.registration.Record.WriteMask != 0 ||
		model.registration.Record.CurrentMask != 0 {
		return fmt.Errorf("KBLOCK1172 CLOSE registration is not exact UNBINDING-empty")
	}
	return nil
}

func (model *KernelBlockingDescriptorModelV1) validateInstalledOpenat2OutputV1(rawFD int32) error {
	if model.file == nil || model.registration == nil || !model.outputInstalled || rawFD < 0 {
		return fmt.Errorf("KBLOCK1173 OPENAT2 installed authority mismatch")
	}
	record := &model.file.Record
	state, refs, _, ok := UnpackFdCapabilityControlV1(record.Control.Load())
	if !ok || state != FdCapabilityOpenV1 || refs != 0 || record.RawFD != rawFD {
		return fmt.Errorf("KBLOCK1174 OPENAT2 output is not exact OPEN(0)")
	}
	return model.registration.ValidateCapabilityBindingV1(
		model.Descriptor.FDCapabilityHandle,
		rawFD,
	)
}

func (model *KernelBlockingDescriptorModelV1) validateObservedCloseV1() error {
	if model.file == nil || !model.closeObserved || !model.file.closeObserved.Load() {
		return fmt.Errorf("KBLOCK1175 CLOSE return was not observed exactly once")
	}
	state, refs, _, ok := UnpackFdCapabilityControlV1(model.file.Record.Control.Load())
	if !ok || state != FdCapabilityRevokedV1 || refs != 1 ||
		model.file.Record.RawFD != model.Descriptor.FD {
		return fmt.Errorf("KBLOCK1176 CLOSE return did not select REVOKED(1)")
	}
	return nil
}

func (model *KernelBlockingDescriptorModelV1) SubmitV1(handle uint64) error {
	if model == nil {
		return fmt.Errorf("KBLOCK1106 missing descriptor model")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	return model.transitionV1(handle, BlockingDescriptorReservedV1, BlockingDescriptorQueuedV1)
}

func (model *KernelBlockingDescriptorModelV1) ClaimV1(handle uint64) error {
	if model == nil {
		return fmt.Errorf("KBLOCK1107 missing descriptor model")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	generation, err := model.validateHandleV1(handle)
	if err != nil {
		return err
	}
	if cancelGeneration, reason, ok := UnpackCancelWordV1(model.Descriptor.CancelWord.Load()); !ok ||
		cancelGeneration != generation ||
		reason != 0 {
		return fmt.Errorf("KBLOCK1108 descriptor cancellation closed before worker claim")
	}
	if err := model.transitionV1(handle, BlockingDescriptorQueuedV1, BlockingDescriptorRunningV1); err != nil {
		return err
	}
	if _, err := beginNativeCompletionV1(&model.Completion.Control, generation); err != nil {
		return err
	}
	if err := model.validateBlockingAuthorityV1(); err != nil {
		return fmt.Errorf("KBLOCK1163 pre-syscall authority validation failed: %w", err)
	}
	return nil
}

func (model *KernelBlockingDescriptorModelV1) CancelV1(
	handle uint64,
	reason CancelReasonV1,
) error {
	if model == nil || reason < CancelReasonUserV1 || reason > CancelReasonDeadlineV1 {
		return fmt.Errorf("KBLOCK1109 invalid cancellation request")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	generation, err := model.validateHandleV1(handle)
	if err != nil {
		return err
	}
	open, _ := PackCancelWordV1(generation, 0)
	closed, _ := PackCancelWordV1(generation, reason)
	if !model.Descriptor.CancelWord.CompareAndSwap(open, closed) {
		return fmt.Errorf("KBLOCK1110 cancellation reason already published")
	}
	for {
		old := model.Descriptor.Control.Load()
		state, currentGeneration, ok := UnpackNativeDescriptorControlV1(old)
		if !ok || currentGeneration != generation {
			return fmt.Errorf("KBLOCK1111 stale cancellation generation")
		}
		switch BlockingDescriptorStateV1(state) {
		case BlockingDescriptorReservedV1, BlockingDescriptorQueuedV1:
			if model.closePrepared && !model.closeObserved {
				if err := model.rollbackPreparedCloseV1(); err != nil {
					return err
				}
			}
			canceled, _ := PackNativeDescriptorControlV1(
				uint8(BlockingDescriptorCanceledV1),
				generation,
			)
			if !model.Descriptor.Control.CompareAndSwap(old, canceled) {
				continue
			}
			building, err := beginNativeCompletionV1(&model.Completion.Control, generation)
			if err != nil {
				return err
			}
			status := ExecStatusCanceledV1
			if reason == CancelReasonDeadlineV1 {
				status = ExecStatusDeadlineExceededV1
			}
			model.Completion.DescriptorHandle = handle
			model.Completion.Status = int32(status)
			model.Completion.Flags = uint32(BlockingCompletionCancellationObservedV1)
			model.Completion.OperationCookie = model.Descriptor.OperationCookie
			model.Completion.ActorGeneration = model.Descriptor.ActorGeneration
			model.Completion.OwnerWorkerHandle = model.Descriptor.OwnerWorkerHandle
			return publishNativeCompletionV1(&model.Completion.Control, building, generation)
		case BlockingDescriptorRunningV1:
			requested, _ := PackNativeDescriptorControlV1(
				uint8(BlockingDescriptorCancelRequestedV1),
				generation,
			)
			if model.Descriptor.Control.CompareAndSwap(old, requested) {
				return nil
			}
		case BlockingDescriptorCancelRequestedV1:
			return nil
		default:
			return fmt.Errorf("KBLOCK1112 descriptor state is not cancelable")
		}
	}
}

func (model *KernelBlockingDescriptorModelV1) rollbackPreparedCloseV1() error {
	if model.file == nil || model.file.FdCapabilityV1 == nil || model.registration == nil ||
		!model.closePrepared || model.closeObserved {
		return fmt.Errorf("KBLOCK1147 CLOSE rollback authority mismatch")
	}
	if err := model.file.CancelCloseV1(); err != nil {
		return err
	}
	if err := model.registration.CancelCloseV1(
		model.Descriptor.FDCapabilityHandle,
		model.Descriptor.FD,
	); err != nil {
		return err
	}
	model.file = nil
	model.registration = nil
	model.closePrepared = false
	return nil
}

func (model *KernelBlockingDescriptorModelV1) CompleteV1(
	handle uint64,
	result KernelBlockingSyscallResultV1,
) error {
	if model == nil {
		return fmt.Errorf("KBLOCK1113 missing descriptor model")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	generation, err := model.validateHandleV1(handle)
	if err != nil {
		return err
	}
	if err := model.validateBlockingAuthorityV1(); err != nil {
		return fmt.Errorf("KBLOCK1164 pre-completion authority validation failed: %w", err)
	}
	flags, resultDigest, err := validateKernelBlockingSyscallResultV1(
		&model.Descriptor,
		result,
		model.input,
	)
	if err != nil {
		return err
	}
	building, _ := PackNativeCompletionControlV1(NativeCompletionBuildingV1, generation)
	if model.Completion.Control.Load() != building {
		return fmt.Errorf("KBLOCK1114 worker did not claim completion before syscall")
	}
	var predecessor BlockingDescriptorStateV1
	for _, state := range []BlockingDescriptorStateV1{
		BlockingDescriptorRunningV1,
		BlockingDescriptorCancelRequestedV1,
	} {
		old, _ := PackNativeDescriptorControlV1(uint8(state), generation)
		completing, _ := PackNativeDescriptorControlV1(
			uint8(BlockingDescriptorCompletingV1),
			generation,
		)
		if model.Descriptor.Control.CompareAndSwap(old, completing) {
			predecessor = state
			break
		}
	}
	if predecessor == 0 {
		return fmt.Errorf("KBLOCK1115 descriptor is not RUNNING or CANCEL_REQUESTED")
	}
	switch BlockingOperationKindV1(model.Descriptor.OperationKind) {
	case BlockingOperationOpenat2V1:
		if result.Status == ExecStatusOKV1 {
			if model.file == nil || model.registration == nil || !model.outputReserved ||
				model.outputInstalled {
				return fmt.Errorf("KBLOCK1148 OPENAT2 output authority is not singly installable")
			}
			if err := model.registration.BindV1(
				result.OpenedRawFD,
				model.Descriptor.FDCapabilityHandle,
			); err != nil {
				_ = closeRuntimeFD(int(result.OpenedRawFD))
				return fmt.Errorf("KBLOCK1149 OPENAT2 registration bind failed: %w", err)
			}
			if err := model.file.InstallReservedV1(result.OpenedRawFD, 0); err != nil {
				_ = model.registration.UnbindV1(
					model.Descriptor.FDCapabilityHandle,
					result.OpenedRawFD,
				)
				_ = closeRuntimeFD(int(result.OpenedRawFD))
				return fmt.Errorf("KBLOCK1160 OPENAT2 output install failed: %w", err)
			}
			model.outputInstalled = true
			if err := model.validateInstalledOpenat2OutputV1(result.OpenedRawFD); err != nil {
				return err
			}
		}
	case BlockingOperationCloseV1:
		if model.file == nil || model.registration == nil || !model.closePrepared ||
			model.closeObserved {
			return fmt.Errorf("KBLOCK1150 CLOSE return lacks prepared authority")
		}
		var closeErr error
		if result.Status == ExecStatusOSErrorV1 {
			closeErr = syscall.Errno(result.PositiveErrno)
		}
		if err := model.file.ObserveCloseReturnV1(closeErr); err != nil {
			return err
		}
		model.closeObserved = true
		if err := model.validateObservedCloseV1(); err != nil {
			return err
		}
	}
	completing, _ := PackNativeDescriptorControlV1(
		uint8(BlockingDescriptorCompletingV1),
		generation,
	)
	completed, _ := PackNativeDescriptorControlV1(uint8(BlockingDescriptorCompletedV1), generation)
	if !model.Descriptor.Control.CompareAndSwap(completing, completed) {
		return fmt.Errorf("KBLOCK1116 COMPLETING to COMPLETED full-control CAS lost")
	}
	flags |= BlockingCompletionSyscallEnteredV1
	if predecessor == BlockingDescriptorCancelRequestedV1 {
		flags |= BlockingCompletionCancellationObservedV1
	}
	model.Completion.DescriptorHandle = handle
	model.Completion.Status = int32(result.Status)
	model.Completion.Flags = uint32(flags)
	model.Completion.PositiveErrno = result.PositiveErrno
	model.Completion.CompletedBytes = result.CompletedBytes
	model.Completion.ResultValue = result.ResultValue
	model.Completion.OperationCookie = model.Descriptor.OperationCookie
	model.Completion.ActorGeneration = model.Descriptor.ActorGeneration
	model.Completion.OwnerWorkerHandle = model.Descriptor.OwnerWorkerHandle
	model.Completion.ResultDigest = resultDigest
	return publishNativeCompletionV1(&model.Completion.Control, building, generation)
}

func validateKernelBlockingSyscallResultV1(
	descriptor *KernelBlockingDescriptorV1,
	result KernelBlockingSyscallResultV1,
	input []byte,
) (BlockingCompletionFlagV1, [32]byte, error) {
	if descriptor == nil ||
		(result.Status != ExecStatusOKV1 && result.Status != ExecStatusOSErrorV1) ||
		(result.Status == ExecStatusOSErrorV1) != (result.PositiveErrno != 0) {
		return 0, [32]byte{}, fmt.Errorf("KBLOCK1121 invalid status or positive errno")
	}
	isOK := result.Status == ExecStatusOKV1
	if !isOK &&
		(result.CompletedBytes != 0 || result.ResultValue != 0 || len(result.ResultBytes) != 0) {
		return 0, [32]byte{}, fmt.Errorf(
			"KBLOCK1122 failing syscall result exposes bytes or a value",
		)
	}
	flags := BlockingCompletionFlagV1(0)
	resultDigest := [32]byte{}
	kind := BlockingOperationKindV1(descriptor.OperationKind)
	if kind != BlockingOperationOpenat2V1 && (result.OpenedRawFDValid || result.OpenedRawFD != 0) {
		return 0, [32]byte{}, fmt.Errorf("KBLOCK1151 non-OPENAT2 result contains a raw fd")
	}
	switch kind {
	case BlockingOperationOpenat2V1:
		if len(result.ResultBytes) != 0 || result.CompletedBytes != 0 ||
			(isOK && (uint64(result.ResultValue) != descriptor.FDCapabilityHandle ||
				!result.OpenedRawFDValid || result.OpenedRawFD < 0)) ||
			(!isOK && (result.OpenedRawFDValid || result.OpenedRawFD != 0)) {
			return 0, [32]byte{}, fmt.Errorf("KBLOCK1123 OPENAT2 completion capability mismatch")
		}
	case BlockingOperationPreadV1:
		if isOK && (result.CompletedBytes > descriptor.RequestedBytes ||
			uint64(len(result.ResultBytes)) != result.CompletedBytes || result.ResultValue != 0) {
			return 0, [32]byte{}, fmt.Errorf("KBLOCK1124 PREAD completion byte count mismatch")
		}
		if isOK {
			if result.CompletedBytes > 0 && result.CompletedBytes < descriptor.RequestedBytes {
				flags |= BlockingCompletionPartialResultV1
			}
			resultDigest = sha256.Sum256(result.ResultBytes)
		}
	case BlockingOperationPwriteV1:
		if isOK &&
			(result.CompletedBytes == 0 || result.CompletedBytes > descriptor.RequestedBytes ||
				len(result.ResultBytes) != 0 || result.ResultValue != 0 ||
				uint64(len(input)) != descriptor.RequestedBytes ||
				sha256.Sum256(input) != descriptor.InputDigest) {
			return 0, [32]byte{}, fmt.Errorf("KBLOCK1125 PWRITE completion byte count mismatch")
		}
		if isOK {
			if result.CompletedBytes < descriptor.RequestedBytes {
				flags |= BlockingCompletionPartialResultV1
			}
			resultDigest = sha256.Sum256(input[:int(result.CompletedBytes)])
		}
	case BlockingOperationFsyncV1:
		if isOK &&
			(result.CompletedBytes != 0 || result.ResultValue != 0 || len(result.ResultBytes) != 0) {
			return 0, [32]byte{}, fmt.Errorf("KBLOCK1126 FSYNC completion must be empty")
		}
	case BlockingOperationFstatV1:
		if isOK && (result.CompletedBytes != 64 || len(result.ResultBytes) != 64 ||
			result.ResultValue != int64(binary.LittleEndian.Uint64(result.ResultBytes[:8])) ||
			binary.LittleEndian.Uint32(result.ResultBytes[32:36]) >= 1_000_000_000 ||
			binary.LittleEndian.Uint64(result.ResultBytes[56:64]) != 0) {
			return 0, [32]byte{}, fmt.Errorf(
				"KBLOCK1127 FSTAT completion is not an exact TetraFileStatV1",
			)
		}
		if isOK {
			resultDigest = sha256.Sum256(result.ResultBytes)
		}
	case BlockingOperationCloseV1:
		if result.CompletedBytes != 0 || result.ResultValue != 0 || len(result.ResultBytes) != 0 {
			return 0, [32]byte{}, fmt.Errorf("KBLOCK1128 CLOSE completion must be empty")
		}
	default:
		return 0, [32]byte{}, fmt.Errorf("KBLOCK1129 unknown operation kind")
	}
	return flags, resultDigest, nil
}

func (model *KernelBlockingDescriptorModelV1) ConsumeV1(handle uint64) error {
	if model == nil {
		return fmt.Errorf("KBLOCK1117 missing descriptor model")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	generation, err := model.validateHandleV1(handle)
	if err != nil {
		return err
	}
	err = consumeNativeDescriptorV1(
		&model.Descriptor.Control,
		&model.Completion.Control,
		&model.Descriptor.CancelWord,
		generation,
		[]NativeDescriptorStateV1{
			NativeDescriptorStateV1(BlockingDescriptorCompletedV1),
			NativeDescriptorStateV1(BlockingDescriptorCanceledV1),
		},
		NativeDescriptorStateV1(BlockingDescriptorRetiredV1),
		model.finalizeAuthorityAfterConsumptionV1,
		func() {
			clearKernelBlockingDescriptorPayloadV1(&model.Descriptor)
			clearKernelBlockingCompletionPayloadV1(&model.Completion)
		},
	)
	if err != nil {
		return err
	}
	model.directory = nil
	model.file = nil
	model.registration = nil
	model.directoryRefHeld = false
	model.fileRefHeld = false
	model.outputReserved = false
	model.outputInstalled = false
	model.closePrepared = false
	model.closeObserved = false
	model.input = nil
	return nil
}

func (model *KernelBlockingDescriptorModelV1) finalizeAuthorityAfterConsumptionV1() error {
	if model.directoryRefHeld {
		if model.directory == nil || model.directory.FdCapabilityV1 == nil {
			return fmt.Errorf("KBLOCK1152 retained directory reference lost its capability")
		}
		if err := model.directory.ReleaseRefV1(); err != nil {
			return err
		}
	}
	if model.fileRefHeld {
		if model.file == nil || model.file.FdCapabilityV1 == nil {
			return fmt.Errorf("KBLOCK1153 retained file reference lost its capability")
		}
		if err := model.file.ReleaseRefV1(); err != nil {
			return err
		}
	}
	if model.outputReserved && !model.outputInstalled {
		if model.file == nil || model.file.FdCapabilityV1 == nil {
			return fmt.Errorf("KBLOCK1154 reserved output lost its capability")
		}
		if err := model.file.ReleaseReservedV1(); err != nil {
			return err
		}
	}
	if model.closePrepared {
		if !model.closeObserved || model.file == nil || model.file.FdCapabilityV1 == nil ||
			model.registration == nil {
			return fmt.Errorf("KBLOCK1155 CLOSE completion lacks observed authority")
		}
		if err := model.registration.ConsumeCloseV1(
			model.Descriptor.FDCapabilityHandle,
			model.Descriptor.FD,
		); err != nil {
			return err
		}
		if err := model.file.ConsumeCloseV1(); err != nil {
			return err
		}
	}
	return nil
}

func (model *KernelBlockingDescriptorModelV1) validateHandleV1(handle uint64) (uint32, error) {
	generation, slotPlusOne, ok := DecodeKernelHandleV1(handle)
	if !ok || slotPlusOne != model.slot+1 {
		return 0, fmt.Errorf("KBLOCK1118 stale or foreign descriptor handle")
	}
	_, currentGeneration, valid := UnpackNativeDescriptorControlV1(model.Descriptor.Control.Load())
	if !valid || currentGeneration != generation {
		return 0, fmt.Errorf("KBLOCK1119 descriptor generation mismatch")
	}
	return generation, nil
}

func (model *KernelBlockingDescriptorModelV1) transitionV1(
	handle uint64,
	from BlockingDescriptorStateV1,
	to BlockingDescriptorStateV1,
) error {
	generation, err := model.validateHandleV1(handle)
	if err != nil {
		return err
	}
	old, _ := PackNativeDescriptorControlV1(uint8(from), generation)
	next, _ := PackNativeDescriptorControlV1(uint8(to), generation)
	if !model.Descriptor.Control.CompareAndSwap(old, next) {
		return fmt.Errorf("KBLOCK1120 invalid full-control transition %d to %d", from, to)
	}
	return nil
}

func beginNativeCompletionV1(control *atomic.Uint64, generation uint32) (uint64, error) {
	free, _ := PackNativeCompletionControlV1(NativeCompletionFreeV1, generation)
	building, _ := PackNativeCompletionControlV1(NativeCompletionBuildingV1, generation)
	if !control.CompareAndSwap(free, building) {
		return 0, fmt.Errorf("KCOMP1001 completion is not FREE at the descriptor generation")
	}
	return building, nil
}

func publishNativeCompletionV1(control *atomic.Uint64, building uint64, generation uint32) error {
	ready, _ := PackNativeCompletionControlV1(NativeCompletionReadyV1, generation)
	if !control.CompareAndSwap(building, ready) {
		return fmt.Errorf("KCOMP1002 BUILDING to READY full-control CAS lost")
	}
	return nil
}

func consumeNativeDescriptorV1(
	descriptorControl *atomic.Uint64,
	completionControl *atomic.Uint64,
	cancelWord *atomic.Uint64,
	generation uint32,
	terminalStates []NativeDescriptorStateV1,
	retiredState NativeDescriptorStateV1,
	finalize func() error,
	clear func(),
) error {
	var descriptorTerminal uint64
	for _, state := range terminalStates {
		candidate, _ := PackNativeDescriptorControlV1(uint8(state), generation)
		if descriptorControl.Load() == candidate {
			descriptorTerminal = candidate
			break
		}
	}
	if descriptorTerminal == 0 {
		return fmt.Errorf("KCOMP1003 descriptor is not terminal")
	}
	ready, _ := PackNativeCompletionControlV1(NativeCompletionReadyV1, generation)
	claimed, _ := PackNativeCompletionControlV1(NativeCompletionClaimedV1, generation)
	consumed, _ := PackNativeCompletionControlV1(NativeCompletionConsumedV1, generation)
	if !completionControl.CompareAndSwap(ready, claimed) ||
		!completionControl.CompareAndSwap(claimed, consumed) {
		return fmt.Errorf("KCOMP1004 completion is not singly consumable")
	}
	if finalize != nil {
		if err := finalize(); err != nil {
			return fmt.Errorf("KCOMP1009 completion authority finalization failed: %w", err)
		}
	}
	clear()
	if generation == ^uint32(0) {
		completionRetired, _ := PackNativeCompletionControlV1(NativeCompletionRetiredV1, generation)
		descriptorRetired, _ := PackNativeDescriptorControlV1(uint8(retiredState), generation)
		if !completionControl.CompareAndSwap(consumed, completionRetired) {
			return fmt.Errorf("KCOMP1005 completion retire CAS lost")
		}
		cancel, _ := PackCancelWordV1(generation, CancelReasonShutdownV1)
		cancelWord.Store(cancel)
		if !descriptorControl.CompareAndSwap(descriptorTerminal, descriptorRetired) {
			return fmt.Errorf("KCOMP1006 descriptor retire CAS lost")
		}
		return nil
	}
	nextGeneration := generation + 1
	completionFree, _ := PackNativeCompletionControlV1(NativeCompletionFreeV1, nextGeneration)
	descriptorFree, _ := PackNativeDescriptorControlV1(
		uint8(ReactorDescriptorFreeV1),
		nextGeneration,
	)
	if !completionControl.CompareAndSwap(consumed, completionFree) {
		return fmt.Errorf("KCOMP1007 completion recycle CAS lost")
	}
	cancel, _ := PackCancelWordV1(nextGeneration, 0)
	cancelWord.Store(cancel)
	if !descriptorControl.CompareAndSwap(descriptorTerminal, descriptorFree) {
		return fmt.Errorf("KCOMP1008 descriptor recycle CAS lost")
	}
	return nil
}

func copyKernelReactorDescriptorPayloadV1(
	out *KernelReactorDescriptorV1,
	in *KernelReactorDescriptorV1,
) {
	out.OperationKind = in.OperationKind
	out.Flags = in.Flags
	out.DomainHandle = in.DomainHandle
	out.ActorSlotPtr = in.ActorSlotPtr
	out.ActorGeneration = in.ActorGeneration
	out.NodeEpoch = in.NodeEpoch
	out.FD = in.FD
	out.Events = in.Events
	out.DeadlineNS = in.DeadlineNS
	out.OwnerWorkerHandle = in.OwnerWorkerHandle
	out.PinnedBufferPtr = in.PinnedBufferPtr
	out.PinnedBufferBytes = in.PinnedBufferBytes
	out.ResultPtr = in.ResultPtr
	out.ResultBytes = in.ResultBytes
	out.OperationCookie = in.OperationCookie
	out.PinnedLeaseHandle = in.PinnedLeaseHandle
	out.ContractDigest = in.ContractDigest
	out.PayloadDigest = in.PayloadDigest
	out.FDCapabilityHandle = in.FDCapabilityHandle
	out.IPCSessionHandle = in.IPCSessionHandle
	out.IPCStagingSlotHandle = in.IPCStagingSlotHandle
	out.IPCPacketCapacity = in.IPCPacketCapacity
	out.IPCPacketProfile = in.IPCPacketProfile
	out.IPCAncillaryProfile = in.IPCAncillaryProfile
	out.IPCControlCapacity = in.IPCControlCapacity
	out.IPCRightsPolicy = in.IPCRightsPolicy
	out.TransientFDLeaseHandle = in.TransientFDLeaseHandle
	out.TransferObjectHandle = in.TransferObjectHandle
}

func copyKernelBlockingDescriptorPayloadV1(
	out *KernelBlockingDescriptorV1,
	in *KernelBlockingDescriptorV1,
) {
	out.OperationKind = in.OperationKind
	out.Flags = in.Flags
	out.DomainHandle = in.DomainHandle
	out.ActorSlotPtr = in.ActorSlotPtr
	out.ActorGeneration = in.ActorGeneration
	out.ScopeGeneration = in.ScopeGeneration
	out.DirFD = in.DirFD
	out.FD = in.FD
	out.PathPtr = in.PathPtr
	out.PathBytes = in.PathBytes
	out.FileOffset = in.FileOffset
	out.BufferPtr = in.BufferPtr
	out.BufferBytes = in.BufferBytes
	out.RequestedBytes = in.RequestedBytes
	out.ResultPtr = in.ResultPtr
	out.ResultBytes = in.ResultBytes
	out.DeadlineNS = in.DeadlineNS
	out.OwnerWorkerHandle = in.OwnerWorkerHandle
	out.PinnedLeaseHandle = in.PinnedLeaseHandle
	out.OperationCookie = in.OperationCookie
	out.ContractDigest = in.ContractDigest
	out.InputDigest = in.InputDigest
	out.DirFDCapabilityHandle = in.DirFDCapabilityHandle
	out.FDCapabilityHandle = in.FDCapabilityHandle
	out.ReservedZero1 = in.ReservedZero1
}

func clearKernelReactorDescriptorPayloadV1(out *KernelReactorDescriptorV1) {
	out.OperationKind = 0
	out.Flags = 0
	out.DomainHandle = 0
	out.ActorSlotPtr = 0
	out.ActorGeneration = 0
	out.NodeEpoch = 0
	out.FD = 0
	out.Events = 0
	out.DeadlineNS = 0
	out.OwnerWorkerHandle = 0
	out.PinnedBufferPtr = 0
	out.PinnedBufferBytes = 0
	out.ResultPtr = 0
	out.ResultBytes = 0
	out.OperationCookie = 0
	out.PinnedLeaseHandle = 0
	out.ContractDigest = [32]byte{}
	out.PayloadDigest = [32]byte{}
	out.FDCapabilityHandle = 0
	out.IPCSessionHandle = 0
	out.IPCStagingSlotHandle = 0
	out.IPCPacketCapacity = 0
	out.IPCPacketProfile = 0
	out.IPCAncillaryProfile = 0
	out.IPCControlCapacity = 0
	out.IPCRightsPolicy = 0
	out.TransientFDLeaseHandle = 0
	out.TransferObjectHandle = 0
}

func clearKernelReactorCompletionPayloadV1(out *KernelReactorCompletionV1) {
	out.DescriptorHandle = 0
	out.Status = 0
	out.Detail = 0
	out.Flags = 0
	out.ReservedZero0 = 0
	out.CompletedBytes = 0
	out.OperationCookie = 0
	out.ActorGeneration = 0
	out.OwnerWorkerHandle = 0
	out.OutputDigest = [32]byte{}
	out.IPCTransferDisposition = 0
	out.IPCAncillaryCount = 0
	out.IPCSessionHandle = 0
	out.TransientFDLeaseHandle = 0
	out.TransferObjectHandle = 0
}

func clearKernelBlockingDescriptorPayloadV1(out *KernelBlockingDescriptorV1) {
	out.OperationKind = 0
	out.Flags = 0
	out.DomainHandle = 0
	out.ActorSlotPtr = 0
	out.ActorGeneration = 0
	out.ScopeGeneration = 0
	out.DirFD = 0
	out.FD = 0
	out.PathPtr = 0
	out.PathBytes = 0
	out.FileOffset = 0
	out.BufferPtr = 0
	out.BufferBytes = 0
	out.RequestedBytes = 0
	out.ResultPtr = 0
	out.ResultBytes = 0
	out.DeadlineNS = 0
	out.OwnerWorkerHandle = 0
	out.PinnedLeaseHandle = 0
	out.OperationCookie = 0
	out.ContractDigest = [32]byte{}
	out.InputDigest = [32]byte{}
	out.DirFDCapabilityHandle = 0
	out.FDCapabilityHandle = 0
	out.ReservedZero1 = [16]byte{}
}

func clearKernelBlockingCompletionPayloadV1(out *KernelBlockingCompletionV1) {
	out.DescriptorHandle = 0
	out.Status = 0
	out.Flags = 0
	out.PositiveErrno = 0
	out.ReservedZero0 = 0
	out.CompletedBytes = 0
	out.ResultValue = 0
	out.OperationCookie = 0
	out.ActorGeneration = 0
	out.OwnerWorkerHandle = 0
	out.ResultDigest = [32]byte{}
	out.ReservedZero1 = [24]byte{}
}

type FdCapabilityStateV1 uint8

const (
	FdCapabilityFreeV1 FdCapabilityStateV1 = iota
	FdCapabilityReservedV1
	FdCapabilityOpenV1
	FdCapabilityClosingV1
	FdCapabilityRevokedV1
	FdCapabilityRetiredV1
)

type FdCapabilityClassV1 uint32

const (
	FdCapabilityClassDirectoryV1 FdCapabilityClassV1 = iota + 1
	FdCapabilityClassRegularV1
	FdCapabilityClassStreamV1
	FdCapabilityClassSeqpacketV1
	FdCapabilityClassSignalfdV1
	FdCapabilityClassTimerfdV1
	FdCapabilityClassInotifyV1
	FdCapabilityClassEventfdV1
)

type FdCapabilityAccessV1 uint32

const (
	FdCapabilityAccessReadV1 FdCapabilityAccessV1 = iota + 1
	FdCapabilityAccessWriteV1
	FdCapabilityAccessReadWriteV1
)

type FdCapabilityRecordV1 struct {
	Control           atomic.Uint64
	RawFD             int32
	Class             uint32
	Access            uint32
	Flags             uint32
	OwnerDomainHandle uint64
	IdentityDigest    [32]byte
}

type FdCapabilityRegistryV1 struct {
	Records [FdCapabilityCapacityV1]FdCapabilityRecordV1
}

func PackFdCapabilityControlV1(
	state FdCapabilityStateV1,
	refs uint32,
	generation uint32,
) (uint64, bool) {
	if state > FdCapabilityRetiredV1 || refs > FdCapabilityMaximumRefsV1 || generation == 0 {
		return 0, false
	}
	return uint64(generation)<<32 | uint64(refs)<<8 | uint64(state), true
}

func UnpackFdCapabilityControlV1(word uint64) (
	state FdCapabilityStateV1,
	refs uint32,
	generation uint32,
	ok bool,
) {
	state = FdCapabilityStateV1(word & 0xff)
	refs = uint32(word>>8) & 0xffffff
	generation = uint32(word >> 32)
	if state > FdCapabilityRetiredV1 || refs > FdCapabilityMaximumRefsV1 || generation == 0 {
		return 0, 0, 0, false
	}
	return state, refs, generation, true
}

type FdCapabilityV1 struct {
	Record        FdCapabilityRecordV1
	closeObserved atomic.Bool
	closeConsumed atomic.Bool
	mu            sync.Mutex
}

type FdCapabilitySlotModelV1 struct {
	*FdCapabilityV1
	slot uint32
}

func NewFdCapabilitySlotModelV1(
	slot uint32,
	rawFD int32,
	class FdCapabilityClassV1,
	access FdCapabilityAccessV1,
	generation uint32,
) (*FdCapabilitySlotModelV1, error) {
	if slot >= FdCapabilityCapacityV1 {
		return nil, fmt.Errorf("FDCAP1019 fd capability registry is full")
	}
	capability, err := NewFdCapabilityV1(rawFD, class, access, generation)
	if err != nil {
		return nil, err
	}
	return &FdCapabilitySlotModelV1{FdCapabilityV1: capability, slot: slot}, nil
}

func NewFreeFdCapabilitySlotModelV1(
	slot uint32,
	generation uint32,
) (*FdCapabilitySlotModelV1, error) {
	if slot >= FdCapabilityCapacityV1 || generation == 0 {
		return nil, fmt.Errorf("FDCAP1023 invalid free capability slot")
	}
	capability := &FdCapabilityV1{}
	capability.Record.RawFD = -1
	control, _ := PackFdCapabilityControlV1(FdCapabilityFreeV1, 0, generation)
	capability.Record.Control.Store(control)
	return &FdCapabilitySlotModelV1{FdCapabilityV1: capability, slot: slot}, nil
}

func (capability *FdCapabilitySlotModelV1) ReserveOpenat2OutputV1(
	directoryCapabilityHandle uint64,
	operationCookie uint64,
	access FdCapabilityAccessV1,
	ownerDomainHandle uint64,
	pathDigest [32]byte,
) error {
	if capability == nil || capability.FdCapabilityV1 == nil || operationCookie == 0 ||
		(access != FdCapabilityAccessReadV1 && access != FdCapabilityAccessWriteV1) ||
		pathDigest == ([32]byte{}) {
		return fmt.Errorf("FDCAP1024 invalid OPENAT2 output reservation")
	}
	directoryGeneration, _, directoryOK := DecodeKernelHandleV1(directoryCapabilityHandle)
	if directoryGeneration == 0 || !directoryOK {
		return fmt.Errorf("FDCAP1024 invalid OPENAT2 directory generation")
	}
	if _, _, ok := DecodeKernelHandleV1(ownerDomainHandle); !ok {
		return fmt.Errorf("FDCAP1024 invalid reserved output owner")
	}
	capability.mu.Lock()
	defer capability.mu.Unlock()
	old := capability.Record.Control.Load()
	state, refs, generation, ok := UnpackFdCapabilityControlV1(old)
	if !ok || state != FdCapabilityFreeV1 || refs != 0 || capability.Record.RawFD != -1 ||
		capability.Record.Class != 0 || capability.Record.Access != 0 || capability.Record.Flags != 0 ||
		capability.Record.OwnerDomainHandle != 0 || capability.Record.IdentityDigest != ([32]byte{}) {
		return fmt.Errorf("FDCAP1025 output capability is not exact FREE")
	}
	reserved, _ := PackFdCapabilityControlV1(FdCapabilityReservedV1, 0, generation)
	if !capability.Record.Control.CompareAndSwap(old, reserved) {
		return fmt.Errorf("FDCAP1026 FREE to RESERVED full-control CAS lost")
	}
	capability.Record.Class = uint32(FdCapabilityClassRegularV1)
	capability.Record.Access = uint32(access)
	capability.Record.OwnerDomainHandle = ownerDomainHandle
	capability.Record.IdentityDigest = openat2OutputIdentityDigestV1(
		directoryGeneration,
		operationCookie,
		access,
		pathDigest,
	)
	return nil
}

func openat2OutputIdentityDigestV1(
	directoryGeneration uint32,
	operationCookie uint64,
	access FdCapabilityAccessV1,
	pathDigest [32]byte,
) [32]byte {
	var preimage [48]byte
	binary.LittleEndian.PutUint32(preimage[0:4], directoryGeneration)
	binary.LittleEndian.PutUint64(preimage[4:12], operationCookie)
	binary.LittleEndian.PutUint32(preimage[12:16], uint32(access))
	copy(preimage[16:], pathDigest[:])
	return sha256.Sum256(preimage[:])
}

func (capability *FdCapabilitySlotModelV1) HandleV1() uint64 {
	if capability == nil || capability.FdCapabilityV1 == nil {
		return 0
	}
	_, _, generation, ok := UnpackFdCapabilityControlV1(capability.Record.Control.Load())
	if !ok {
		return 0
	}
	return EncodeKernelHandleV1(generation, capability.slot+1)
}

func (capability *FdCapabilitySlotModelV1) InstallReservedV1(rawFD int32, flags uint32) error {
	if capability == nil || capability.FdCapabilityV1 == nil || rawFD < 0 {
		return fmt.Errorf("FDCAP1027 invalid reserved capability install")
	}
	capability.mu.Lock()
	defer capability.mu.Unlock()
	old := capability.Record.Control.Load()
	state, refs, generation, ok := UnpackFdCapabilityControlV1(old)
	if !ok || state != FdCapabilityReservedV1 || refs != 0 || capability.Record.RawFD != -1 ||
		capability.Record.IdentityDigest == ([32]byte{}) || capability.Record.OwnerDomainHandle == 0 {
		return fmt.Errorf("FDCAP1028 output capability is not authenticated RESERVED")
	}
	capability.Record.RawFD = rawFD
	capability.Record.Flags = flags
	opened, _ := PackFdCapabilityControlV1(FdCapabilityOpenV1, 0, generation)
	if !capability.Record.Control.CompareAndSwap(old, opened) {
		capability.Record.RawFD = -1
		capability.Record.Flags = 0
		return fmt.Errorf("FDCAP1029 RESERVED to OPEN full-control CAS lost")
	}
	return nil
}
