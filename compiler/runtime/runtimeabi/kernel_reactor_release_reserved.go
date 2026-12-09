package runtimeabi

import (
	"fmt"
	"sync"
	"sync/atomic"
)

func (capability *FdCapabilitySlotModelV1) ReleaseReservedV1() error {
	if capability == nil || capability.FdCapabilityV1 == nil {
		return fmt.Errorf("FDCAP1030 missing reserved capability")
	}
	capability.mu.Lock()
	defer capability.mu.Unlock()
	old := capability.Record.Control.Load()
	state, refs, generation, ok := UnpackFdCapabilityControlV1(old)
	if !ok || state != FdCapabilityReservedV1 || refs != 0 || capability.Record.RawFD != -1 {
		return fmt.Errorf("FDCAP1031 capability is not releasable RESERVED")
	}
	capability.Record.Class = 0
	capability.Record.Access = 0
	capability.Record.Flags = 0
	capability.Record.OwnerDomainHandle = 0
	capability.Record.IdentityDigest = [32]byte{}
	if generation == ^uint32(0) {
		retired, _ := PackFdCapabilityControlV1(FdCapabilityRetiredV1, 0, generation)
		if !capability.Record.Control.CompareAndSwap(old, retired) {
			return fmt.Errorf("FDCAP1032 reserved capability retirement CAS lost")
		}
		return nil
	}
	free, _ := PackFdCapabilityControlV1(FdCapabilityFreeV1, 0, generation+1)
	if !capability.Record.Control.CompareAndSwap(old, free) {
		return fmt.Errorf("FDCAP1033 reserved capability recycle CAS lost")
	}
	return nil
}

func NewFdCapabilityV1(
	rawFD int32,
	class FdCapabilityClassV1,
	access FdCapabilityAccessV1,
	generation uint32,
) (*FdCapabilityV1, error) {
	if rawFD < 0 || class < FdCapabilityClassDirectoryV1 || class > FdCapabilityClassEventfdV1 ||
		access < FdCapabilityAccessReadV1 || access > FdCapabilityAccessReadWriteV1 || generation == 0 {
		return nil, fmt.Errorf("FDCAP1001 invalid fd capability identity")
	}
	value := &FdCapabilityV1{}
	value.Record.RawFD = rawFD
	value.Record.Class = uint32(class)
	value.Record.Access = uint32(access)
	control, _ := PackFdCapabilityControlV1(FdCapabilityOpenV1, 0, generation)
	value.Record.Control.Store(control)
	return value, nil
}

func (capability *FdCapabilityV1) BindAuthorityV1(
	ownerDomainHandle uint64,
	identityDigest [32]byte,
	flags uint32,
) error {
	if capability == nil || identityDigest == ([32]byte{}) {
		return fmt.Errorf("FDCAP1020 missing capability authority")
	}
	if _, _, ok := DecodeKernelHandleV1(ownerDomainHandle); !ok {
		return fmt.Errorf("FDCAP1021 invalid capability owner domain")
	}
	capability.mu.Lock()
	defer capability.mu.Unlock()
	state, refs, _, ok := UnpackFdCapabilityControlV1(capability.Record.Control.Load())
	if !ok || state != FdCapabilityOpenV1 || refs != 0 ||
		capability.Record.OwnerDomainHandle != 0 || capability.Record.IdentityDigest != ([32]byte{}) {
		return fmt.Errorf("FDCAP1022 capability authority is already published or in use")
	}
	capability.Record.OwnerDomainHandle = ownerDomainHandle
	capability.Record.IdentityDigest = identityDigest
	capability.Record.Flags = flags
	return nil
}

func (capability *FdCapabilityV1) AcquireRefV1() error {
	if capability == nil {
		return fmt.Errorf("FDCAP1002 missing capability")
	}
	for {
		old := capability.Record.Control.Load()
		state, refs, generation, ok := UnpackFdCapabilityControlV1(old)
		if !ok || state != FdCapabilityOpenV1 || refs >= FdCapabilityMaximumRefsV1 {
			return fmt.Errorf("FDCAP1003 capability cannot acquire a reference")
		}
		next, _ := PackFdCapabilityControlV1(state, refs+1, generation)
		if capability.Record.Control.CompareAndSwap(old, next) {
			return nil
		}
	}
}

func (capability *FdCapabilityV1) ReleaseRefV1() error {
	if capability == nil {
		return fmt.Errorf("FDCAP1004 missing capability")
	}
	for {
		old := capability.Record.Control.Load()
		state, refs, generation, ok := UnpackFdCapabilityControlV1(old)
		if !ok || state != FdCapabilityOpenV1 || refs == 0 {
			return fmt.Errorf("FDCAP1005 capability has no releasable reference")
		}
		next, _ := PackFdCapabilityControlV1(state, refs-1, generation)
		if capability.Record.Control.CompareAndSwap(old, next) {
			return nil
		}
	}
}

func (capability *FdCapabilityV1) PrepareCloseV1() error {
	if capability == nil {
		return fmt.Errorf("FDCAP1006 missing capability")
	}
	old := capability.Record.Control.Load()
	state, refs, generation, ok := UnpackFdCapabilityControlV1(old)
	if !ok || state != FdCapabilityOpenV1 || refs != 0 {
		return fmt.Errorf("FDCAP1007 close requires OPEN(0)")
	}
	next, _ := PackFdCapabilityControlV1(FdCapabilityClosingV1, 1, generation)
	if !capability.Record.Control.CompareAndSwap(old, next) {
		return fmt.Errorf("FDCAP1008 close prepare CAS lost")
	}
	return nil
}

func (capability *FdCapabilityV1) CancelCloseV1() error {
	if capability == nil || capability.closeObserved.Load() {
		return fmt.Errorf("FDCAP1009 close cannot be canceled")
	}
	old := capability.Record.Control.Load()
	state, refs, generation, ok := UnpackFdCapabilityControlV1(old)
	if !ok || state != FdCapabilityClosingV1 || refs != 1 {
		return fmt.Errorf("FDCAP1010 close is not prepared")
	}
	next, _ := PackFdCapabilityControlV1(FdCapabilityOpenV1, 0, generation)
	if !capability.Record.Control.CompareAndSwap(old, next) {
		return fmt.Errorf("FDCAP1011 close cancel CAS lost")
	}
	return nil
}

func (capability *FdCapabilityV1) ObserveCloseReturnV1(_ error) error {
	if capability == nil {
		return fmt.Errorf("FDCAP1012 missing capability")
	}
	capability.mu.Lock()
	defer capability.mu.Unlock()
	if capability.closeObserved.Load() {
		return fmt.Errorf("FDCAP1012 Linux close return was already observed")
	}
	old := capability.Record.Control.Load()
	state, refs, generation, ok := UnpackFdCapabilityControlV1(old)
	if !ok || state != FdCapabilityClosingV1 || refs != 1 {
		return fmt.Errorf("FDCAP1013 close return without CLOSING(1)")
	}
	next, _ := PackFdCapabilityControlV1(FdCapabilityRevokedV1, 1, generation)
	if !capability.Record.Control.CompareAndSwap(old, next) {
		return fmt.Errorf("FDCAP1014 close return CAS lost")
	}
	capability.closeObserved.Store(true)
	return nil
}

func (capability *FdCapabilityV1) ConsumeCloseV1() error {
	if capability == nil {
		return fmt.Errorf("FDCAP1015 missing capability")
	}
	capability.mu.Lock()
	defer capability.mu.Unlock()
	if !capability.closeObserved.Load() || capability.closeConsumed.Load() {
		return fmt.Errorf("FDCAP1015 close return was not observed")
	}
	old := capability.Record.Control.Load()
	state, refs, generation, ok := UnpackFdCapabilityControlV1(old)
	if !ok || state != FdCapabilityRevokedV1 || refs != 1 {
		return fmt.Errorf("FDCAP1016 close completion is not consumable")
	}
	capability.Record.RawFD = -1
	capability.Record.Class = 0
	capability.Record.Access = 0
	capability.Record.Flags = 0
	capability.Record.OwnerDomainHandle = 0
	capability.Record.IdentityDigest = [32]byte{}
	if generation == ^uint32(0) {
		next, _ := PackFdCapabilityControlV1(FdCapabilityRetiredV1, 0, generation)
		if !capability.Record.Control.CompareAndSwap(old, next) {
			return fmt.Errorf("FDCAP1017 fd capability retire CAS lost")
		}
		capability.closeConsumed.Store(true)
		return nil
	}
	next, _ := PackFdCapabilityControlV1(FdCapabilityFreeV1, 0, generation+1)
	if !capability.Record.Control.CompareAndSwap(old, next) {
		return fmt.Errorf("FDCAP1018 fd capability recycle CAS lost")
	}
	capability.closeConsumed.Store(true)
	return nil
}

type ReactorRegistrationStateV1 uint8

const (
	ReactorRegistrationFreeV1 ReactorRegistrationStateV1 = iota
	ReactorRegistrationBindingV1
	ReactorRegistrationBoundV1
	ReactorRegistrationUnbindingV1
	ReactorRegistrationRetiredV1
)

type ReactorDirectionV1 uint32

const (
	ReactorDirectionReadV1 ReactorDirectionV1 = iota + 1
	ReactorDirectionWriteV1
)

type ReactorRegistrationV1 struct {
	Control               atomic.Uint64
	FDCapabilityHandle    uint64
	RawFD                 int32
	CurrentMask           uint32
	ReadDescriptorHandle  atomic.Uint64
	WriteDescriptorHandle atomic.Uint64
	ReadMask              uint32
	WriteMask             uint32
	EventToken            uint64
	ReservedZero          [8]byte
}

type ReactorRegistrationRegistryV1 struct {
	Records [ReactorRegistrationCapacityV1]ReactorRegistrationV1
}

func packReactorRegistrationControlV1(
	state ReactorRegistrationStateV1,
	attached uint8,
	generation uint32,
) uint64 {
	return uint64(generation)<<32 | uint64(attached&3)<<4 | uint64(state)
}

func unpackReactorRegistrationControlV1(word uint64) (
	state ReactorRegistrationStateV1,
	attached uint8,
	generation uint32,
	ok bool,
) {
	if word&0x00000000ffffffc0 != 0 {
		return 0, 0, 0, false
	}
	state = ReactorRegistrationStateV1(word & 0xf)
	attached = uint8(word>>4) & 3
	generation = uint32(word >> 32)
	return state, attached, generation,
		state <= ReactorRegistrationRetiredV1 && generation != 0
}

type ReactorRegistrationModelV1 struct {
	Record             ReactorRegistrationV1
	generation         uint32
	slotPlusOne        uint32
	fdCapabilityHandle uint64
	poisoned           bool
	mu                 sync.Mutex
}

type ReactorEpollOperationV1 uint32

const (
	ReactorEpollAddV1 ReactorEpollOperationV1 = iota + 1
	ReactorEpollModV1
	ReactorEpollDelV1
)

type ReactorEpollCtlObservationV1 struct {
	Operation     ReactorEpollOperationV1
	RawFD         int32
	Mask          uint32
	EventToken    uint64
	PositiveErrno uint32
}

type reactorEpollAttachFailureV1 struct {
	positiveErrno uint32
	fatal         bool
}

func (failure *reactorEpollAttachFailureV1) Error() string {
	if failure.fatal {
		return fmt.Sprintf(
			"RREG1009 attached-direction epoll MOD failure is fatal: errno %d",
			failure.positiveErrno,
		)
	}
	return fmt.Sprintf(
		"RREG1008 first-direction epoll ADD failed with errno %d",
		failure.positiveErrno,
	)
}

func NewReactorRegistrationModelV1(
	rawFD int32,
	registrationGeneration uint32,
	fdCapabilityHandle uint64,
) (*ReactorRegistrationModelV1, error) {
	model, err := NewFreeReactorRegistrationModelV1(
		registrationGeneration,
		fdCapabilityHandle,
	)
	if err != nil {
		return nil, err
	}
	if err := model.BindV1(rawFD, fdCapabilityHandle); err != nil {
		return nil, err
	}
	return model, nil
}

func NewFreeReactorRegistrationModelV1(
	registrationGeneration uint32,
	fdCapabilityHandle uint64,
) (*ReactorRegistrationModelV1, error) {
	fdGeneration, fdCapabilitySlotPlusOne, ok := DecodeKernelHandleV1(fdCapabilityHandle)
	model := &ReactorRegistrationModelV1{
		generation:         registrationGeneration,
		slotPlusOne:        fdCapabilitySlotPlusOne,
		fdCapabilityHandle: fdCapabilityHandle,
	}
	if registrationGeneration == 0 || !ok || fdGeneration == 0 ||
		fdCapabilitySlotPlusOne > ReactorRegistrationCapacityV1 {
		return nil, fmt.Errorf("RREG1001 invalid registration identity")
	}
	model.Record.RawFD = -1
	model.Record.Control.Store(packReactorRegistrationControlV1(
		ReactorRegistrationFreeV1,
		0,
		registrationGeneration,
	))
	return model, nil
}

func (model *ReactorRegistrationModelV1) BindV1(
	rawFD int32,
	fdCapabilityHandle uint64,
) error {
	if model == nil || rawFD < 0 || fdCapabilityHandle != model.fdCapabilityHandle {
		return fmt.Errorf("RREG1043 invalid registration binding")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	old := model.Record.Control.Load()
	state, attached, generation, ok := unpackReactorRegistrationControlV1(old)
	if model.poisoned || !ok || state != ReactorRegistrationFreeV1 || attached != 0 ||
		generation != model.generation || model.Record.FDCapabilityHandle != 0 ||
		model.Record.RawFD != -1 || model.Record.CurrentMask != 0 ||
		model.Record.ReadDescriptorHandle.Load() != 0 || model.Record.WriteDescriptorHandle.Load() != 0 ||
		model.Record.ReadMask != 0 || model.Record.WriteMask != 0 || model.Record.EventToken != 0 {
		return fmt.Errorf("RREG1044 registration record is not exact FREE")
	}
	binding := packReactorRegistrationControlV1(
		ReactorRegistrationBindingV1,
		0,
		model.generation,
	)
	if !model.Record.Control.CompareAndSwap(old, binding) {
		return fmt.Errorf("RREG1045 FREE to BINDING full-control CAS lost")
	}
	model.Record.FDCapabilityHandle = fdCapabilityHandle
	model.Record.RawFD = rawFD
	model.Record.EventToken = EncodeReactorEventTokenV1(model.generation, model.slotPlusOne)
	bound := packReactorRegistrationControlV1(
		ReactorRegistrationBoundV1,
		0,
		model.generation,
	)
	if !model.Record.Control.CompareAndSwap(binding, bound) {
		return fmt.Errorf("RREG1046 BINDING to BOUND publication CAS lost")
	}
	return nil
}

func EncodeReactorEventTokenV1(generation, fdCapabilitySlotPlusOne uint32) uint64 {
	if generation == 0 || fdCapabilitySlotPlusOne == 0 {
		return 0
	}
	return uint64(generation)<<32 | uint64(fdCapabilitySlotPlusOne)
}

func (model *ReactorRegistrationModelV1) ReserveDirectionV1(
	direction ReactorDirectionV1,
	descriptorHandle uint64,
	mask uint32,
) error {
	if model == nil || descriptorHandle == 0 || !validReactorDirectionMaskV1(direction, mask) {
		return fmt.Errorf("RREG1047 invalid direction reservation")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	state, attached, generation, ok := unpackReactorRegistrationControlV1(
		model.Record.Control.Load(),
	)
	if model.poisoned || !ok || state != ReactorRegistrationBoundV1 ||
		generation != model.generation {
		return fmt.Errorf("RREG1048 registration cannot reserve a direction")
	}
	var directionHandle *atomic.Uint64
	var directionMask *uint32
	var attachedBit uint8
	switch direction {
	case ReactorDirectionReadV1:
		directionHandle = &model.Record.ReadDescriptorHandle
		directionMask = &model.Record.ReadMask
		attachedBit = 1
	case ReactorDirectionWriteV1:
		directionHandle = &model.Record.WriteDescriptorHandle
		directionMask = &model.Record.WriteMask
		attachedBit = 2
	default:
		return fmt.Errorf("RREG1049 unknown direction")
	}
	if attached&attachedBit != 0 || *directionMask != 0 ||
		!directionHandle.CompareAndSwap(0, descriptorHandle) {
		return fmt.Errorf("RREG1050 direction is occupied")
	}
	*directionMask = mask
	return nil
}

func (model *ReactorRegistrationModelV1) ReleaseReservedDirectionV1(
	direction ReactorDirectionV1,
	descriptorHandle uint64,
) error {
	if model == nil || descriptorHandle == 0 {
		return fmt.Errorf("RREG1051 invalid reserved direction release")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	state, attached, generation, ok := unpackReactorRegistrationControlV1(
		model.Record.Control.Load(),
	)
	if model.poisoned || !ok || state != ReactorRegistrationBoundV1 ||
		generation != model.generation {
		return fmt.Errorf("RREG1052 registration cannot release a reserved direction")
	}
	var directionHandle *atomic.Uint64
	var directionMask *uint32
	var attachedBit uint8
	if direction == ReactorDirectionReadV1 {
		directionHandle = &model.Record.ReadDescriptorHandle
		directionMask = &model.Record.ReadMask
		attachedBit = 1
	} else if direction == ReactorDirectionWriteV1 {
		directionHandle = &model.Record.WriteDescriptorHandle
		directionMask = &model.Record.WriteMask
		attachedBit = 2
	} else {
		return fmt.Errorf("RREG1053 unknown direction")
	}
	if attached&attachedBit != 0 || *directionMask == 0 ||
		!directionHandle.CompareAndSwap(descriptorHandle, 0) {
		return fmt.Errorf("RREG1054 direction is not an exact unattached reservation")
	}
	*directionMask = 0
	return nil
}

func (model *ReactorRegistrationModelV1) ValidateDirectionV1(
	direction ReactorDirectionV1,
	descriptorHandle uint64,
	mask uint32,
	wantAttached bool,
) error {
	if model == nil || descriptorHandle == 0 || !validReactorDirectionMaskV1(direction, mask) {
		return fmt.Errorf("RREG1055 invalid direction validation")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	state, attached, generation, ok := unpackReactorRegistrationControlV1(
		model.Record.Control.Load(),
	)
	if model.poisoned || !ok || state != ReactorRegistrationBoundV1 ||
		generation != model.generation {
		return fmt.Errorf("RREG1056 registration is not live BOUND")
	}
	var handle uint64
	var storedMask uint32
	var attachedBit uint8
	if direction == ReactorDirectionReadV1 {
		handle = model.Record.ReadDescriptorHandle.Load()
		storedMask = model.Record.ReadMask
		attachedBit = 1
	} else if direction == ReactorDirectionWriteV1 {
		handle = model.Record.WriteDescriptorHandle.Load()
		storedMask = model.Record.WriteMask
		attachedBit = 2
	} else {
		return fmt.Errorf("RREG1057 unknown direction")
	}
	isAttached := attached&attachedBit != 0
	if handle != descriptorHandle || storedMask != mask || isAttached != wantAttached ||
		(wantAttached && model.Record.CurrentMask&mask != mask) {
		return fmt.Errorf("RREG1058 descriptor direction binding mismatch")
	}
	return nil
}

func (model *ReactorRegistrationModelV1) AttachV1(
	direction ReactorDirectionV1,
	descriptorHandle uint64,
	mask uint32,
	observation ReactorEpollCtlObservationV1,
) error {
	if model == nil || descriptorHandle == 0 || !validReactorDirectionMaskV1(direction, mask) {
		return fmt.Errorf("RREG1002 invalid direction reservation")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	if model.poisoned {
		return fmt.Errorf("RREG1003 registration is retained after fatal epoll_ctl ambiguity")
	}
	oldControl := model.Record.Control.Load()
	state, attachedBefore, generation, ok := unpackReactorRegistrationControlV1(oldControl)
	if !ok || state != ReactorRegistrationBoundV1 || generation != model.generation {
		return fmt.Errorf("RREG1004 registration is not generation-bound BOUND")
	}
	var directionHandle *atomic.Uint64
	var directionMask *uint32
	var attachedBit uint8
	switch direction {
	case ReactorDirectionReadV1:
		directionHandle = &model.Record.ReadDescriptorHandle
		directionMask = &model.Record.ReadMask
		attachedBit = 1
	case ReactorDirectionWriteV1:
		directionHandle = &model.Record.WriteDescriptorHandle
		directionMask = &model.Record.WriteMask
		attachedBit = 2
	default:
		return fmt.Errorf("RREG1005 unknown direction")
	}
	reservedHere := false
	if directionHandle.Load() == 0 {
		if !directionHandle.CompareAndSwap(0, descriptorHandle) {
			return fmt.Errorf("RREG1006 direction is occupied")
		}
		*directionMask = mask
		reservedHere = true
	} else if directionHandle.Load() != descriptorHandle || *directionMask != mask {
		return fmt.Errorf("RREG1006 direction is occupied")
	}
	if attachedBefore&attachedBit != 0 {
		if reservedHere {
			directionHandle.Store(0)
			*directionMask = 0
		}
		return fmt.Errorf("RREG1006 direction is already attached")
	}
	attached := attachedBefore | attachedBit
	currentMask := model.Record.CurrentMask | mask
	wantOperation := ReactorEpollAddV1
	if attachedBefore != 0 {
		wantOperation = ReactorEpollModV1
	}
	if observation.Operation != wantOperation || observation.RawFD != model.Record.RawFD ||
		observation.Mask != currentMask || observation.EventToken != model.Record.EventToken {
		if reservedHere {
			directionHandle.Store(0)
			*directionMask = 0
		}
		return fmt.Errorf("RREG1007 epoll ADD/MOD observation substitution")
	}
	if observation.PositiveErrno != 0 {
		if wantOperation == ReactorEpollAddV1 {
			directionHandle.Store(0)
			*directionMask = 0
			return &reactorEpollAttachFailureV1{positiveErrno: observation.PositiveErrno}
		}
		model.poisoned = true
		return &reactorEpollAttachFailureV1{
			positiveErrno: observation.PositiveErrno,
			fatal:         true,
		}
	}
	nextControl := packReactorRegistrationControlV1(
		ReactorRegistrationBoundV1,
		attached,
		model.generation,
	)
	if !model.Record.Control.CompareAndSwap(oldControl, nextControl) {
		if reservedHere {
			directionHandle.Store(0)
			*directionMask = 0
		}
		return fmt.Errorf("RREG1010 registration attach full-control CAS lost")
	}
	model.Record.CurrentMask = currentMask
	return nil
}

func (model *ReactorRegistrationModelV1) DetachV1(
	direction ReactorDirectionV1,
	observation ReactorEpollCtlObservationV1,
) error {
	if model == nil {
		return fmt.Errorf("RREG1011 missing registration")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	if model.poisoned {
		return fmt.Errorf("RREG1012 registration is retained after fatal epoll_ctl ambiguity")
	}
	oldControl := model.Record.Control.Load()
	state, attachedBefore, generation, ok := unpackReactorRegistrationControlV1(oldControl)
	if !ok || state != ReactorRegistrationBoundV1 || generation != model.generation {
		return fmt.Errorf("RREG1013 registration is not generation-bound BOUND")
	}
	var directionHandle *atomic.Uint64
	var directionMask *uint32
	var attachedBit uint8
	switch direction {
	case ReactorDirectionReadV1:
		directionHandle = &model.Record.ReadDescriptorHandle
		directionMask = &model.Record.ReadMask
		attachedBit = 1
	case ReactorDirectionWriteV1:
		directionHandle = &model.Record.WriteDescriptorHandle
		directionMask = &model.Record.WriteMask
		attachedBit = 2
	default:
		return fmt.Errorf("RREG1014 unknown direction")
	}
	handle := directionHandle.Load()
	if handle == 0 || attachedBefore&attachedBit == 0 {
		return fmt.Errorf("RREG1015 direction is empty")
	}
	oldMask := *directionMask
	oldCurrentMask := model.Record.CurrentMask
	attached := attachedBefore &^ attachedBit
	nextMask := uint32(0)
	if attached&1 != 0 {
		nextMask |= model.Record.ReadMask
	}
	if attached&2 != 0 {
		nextMask |= model.Record.WriteMask
	}
	wantOperation := ReactorEpollDelV1
	if attached != 0 {
		wantOperation = ReactorEpollModV1
	}
	if observation.Operation != wantOperation || observation.RawFD != model.Record.RawFD ||
		observation.Mask != nextMask || observation.EventToken != model.Record.EventToken {
		return fmt.Errorf("RREG1016 epoll MOD/DEL observation substitution")
	}
	if observation.PositiveErrno != 0 {
		model.poisoned = true
		return fmt.Errorf("RREG1017 attached epoll MOD/DEL failure is fatal")
	}
	if !directionHandle.CompareAndSwap(handle, 0) {
		return fmt.Errorf("RREG1018 direction changed before detach publication")
	}
	*directionMask = 0
	model.Record.CurrentMask = nextMask
	nextGeneration := model.generation
	nextState := ReactorRegistrationBoundV1
	if attached == 0 {
		if model.generation == ^uint32(0) {
			nextState = ReactorRegistrationRetiredV1
			model.Record.EventToken = 0
		} else {
			nextGeneration++
			model.Record.EventToken = EncodeReactorEventTokenV1(nextGeneration, model.slotPlusOne)
		}
	}
	nextControl := packReactorRegistrationControlV1(
		nextState,
		attached,
		nextGeneration,
	)
	if !model.Record.Control.CompareAndSwap(oldControl, nextControl) {
		directionHandle.Store(handle)
		*directionMask = oldMask
		model.Record.CurrentMask = oldCurrentMask
		model.Record.EventToken = EncodeReactorEventTokenV1(model.generation, model.slotPlusOne)
		return fmt.Errorf("RREG1019 registration detach full-control CAS lost")
	}
	model.generation = nextGeneration
	return nil
}

func (model *ReactorRegistrationModelV1) RearmV1(
	observation ReactorEpollCtlObservationV1,
) error {
	if model == nil {
		return fmt.Errorf("RREG1029 missing registration")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	state, attached, generation, ok := unpackReactorRegistrationControlV1(
		model.Record.Control.Load(),
	)
	if model.poisoned || !ok || state != ReactorRegistrationBoundV1 ||
		generation != model.generation || attached == 0 || model.Record.CurrentMask == 0 {
		return fmt.Errorf("RREG1030 registration cannot rearm")
	}
	if observation.Operation != ReactorEpollModV1 || observation.RawFD != model.Record.RawFD ||
		observation.Mask != model.Record.CurrentMask || observation.EventToken != model.Record.EventToken {
		return fmt.Errorf("RREG1031 epoll MOD rearm observation substitution")
	}
	if observation.PositiveErrno != 0 {
		model.poisoned = true
		return fmt.Errorf("RREG1032 epoll MOD rearm failure is fatal")
	}
	return nil
}

func (model *ReactorRegistrationModelV1) ValidateEventTokenV1(token uint64) error {
	if model == nil || token != EncodeReactorEventTokenV1(model.generation, model.slotPlusOne) ||
		token != model.Record.EventToken {
		return fmt.Errorf("RREG1020 stale registration generation or numeric-fd ABA")
	}
	state, _, generation, ok := unpackReactorRegistrationControlV1(model.Record.Control.Load())
	if !ok || state != ReactorRegistrationBoundV1 || generation != model.generation ||
		model.Record.FDCapabilityHandle != model.fdCapabilityHandle ||
		model.Record.RawFD < 0 {
		return fmt.Errorf("RREG1021 event token does not bind the current fd capability")
	}
	return nil
}

func (model *ReactorRegistrationModelV1) ValidateCapabilityBindingV1(
	fdCapabilityHandle uint64,
	rawFD int32,
) error {
	if model == nil {
		return fmt.Errorf("RREG1022 missing registration")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	state, _, generation, ok := unpackReactorRegistrationControlV1(model.Record.Control.Load())
	if model.poisoned || !ok || state != ReactorRegistrationBoundV1 ||
		generation != model.generation || fdCapabilityHandle != model.fdCapabilityHandle ||
		model.Record.FDCapabilityHandle != fdCapabilityHandle || rawFD != model.Record.RawFD {
		return fmt.Errorf("RREG1023 registration/capability generation or raw-fd mismatch")
	}
	return nil
}

func (model *ReactorRegistrationModelV1) ValidateCloseProofV1(
	fdCapabilityHandle uint64,
	rawFD int32,
) error {
	if model == nil {
		return fmt.Errorf("RREG1024 missing registration")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	state, attached, generation, ok := unpackReactorRegistrationControlV1(
		model.Record.Control.Load(),
	)
	if model.poisoned || !ok || state != ReactorRegistrationBoundV1 || generation != model.generation ||
		attached != 0 || fdCapabilityHandle != model.fdCapabilityHandle ||
		model.Record.FDCapabilityHandle != fdCapabilityHandle || rawFD != model.Record.RawFD ||
		model.Record.ReadDescriptorHandle.Load() != 0 ||
		model.Record.WriteDescriptorHandle.Load() != 0 ||
		model.Record.ReadMask != 0 ||
		model.Record.WriteMask != 0 ||
		model.Record.CurrentMask != 0 {
		return fmt.Errorf("RREG1025 close lacks an empty generation-bound registration proof")
	}
	return nil
}

func (model *ReactorRegistrationModelV1) PrepareCloseV1(
	fdCapabilityHandle uint64,
	rawFD int32,
) error {
	if model == nil {
		return fmt.Errorf("RREG1033 missing registration")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	old := model.Record.Control.Load()
	state, attached, generation, ok := unpackReactorRegistrationControlV1(old)
	if model.poisoned || !ok || state != ReactorRegistrationBoundV1 ||
		generation != model.generation || attached != 0 ||
		fdCapabilityHandle != model.fdCapabilityHandle ||
		model.Record.FDCapabilityHandle != fdCapabilityHandle || rawFD != model.Record.RawFD ||
		model.Record.ReadDescriptorHandle.Load() != 0 || model.Record.WriteDescriptorHandle.Load() != 0 ||
		model.Record.ReadMask != 0 || model.Record.WriteMask != 0 || model.Record.CurrentMask != 0 {
		return fmt.Errorf("RREG1034 close lacks an empty generation-bound registration proof")
	}
	unbinding := packReactorRegistrationControlV1(
		ReactorRegistrationUnbindingV1,
		0,
		model.generation,
	)
	if !model.Record.Control.CompareAndSwap(old, unbinding) {
		return fmt.Errorf("RREG1035 close registration reservation CAS lost")
	}
	return nil
}

func (model *ReactorRegistrationModelV1) CancelCloseV1(
	fdCapabilityHandle uint64,
	rawFD int32,
) error {
	if model == nil {
		return fmt.Errorf("RREG1036 missing registration")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	old := model.Record.Control.Load()
	state, attached, generation, ok := unpackReactorRegistrationControlV1(old)
	if model.poisoned || !ok || state != ReactorRegistrationUnbindingV1 ||
		generation != model.generation || attached != 0 ||
		fdCapabilityHandle != model.fdCapabilityHandle ||
		model.Record.FDCapabilityHandle != fdCapabilityHandle || rawFD != model.Record.RawFD {
		return fmt.Errorf("RREG1037 close registration is not cancelable")
	}
	bound := packReactorRegistrationControlV1(
		ReactorRegistrationBoundV1,
		0,
		model.generation,
	)
	if !model.Record.Control.CompareAndSwap(old, bound) {
		return fmt.Errorf("RREG1038 close registration cancel CAS lost")
	}
	return nil
}

func (model *ReactorRegistrationModelV1) ConsumeCloseV1(
	fdCapabilityHandle uint64,
	rawFD int32,
) error {
	if model == nil {
		return fmt.Errorf("RREG1039 missing registration")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	old := model.Record.Control.Load()
	state, attached, generation, ok := unpackReactorRegistrationControlV1(old)
	if model.poisoned || !ok || state != ReactorRegistrationUnbindingV1 ||
		generation != model.generation || attached != 0 ||
		fdCapabilityHandle != model.fdCapabilityHandle ||
		model.Record.FDCapabilityHandle != fdCapabilityHandle || rawFD != model.Record.RawFD {
		return fmt.Errorf("RREG1040 close registration is not consumable")
	}
	model.Record.FDCapabilityHandle = 0
	model.Record.RawFD = -1
	model.Record.EventToken = 0
	if model.generation == ^uint32(0) {
		retired := packReactorRegistrationControlV1(
			ReactorRegistrationRetiredV1,
			0,
			model.generation,
		)
		if !model.Record.Control.CompareAndSwap(old, retired) {
			return fmt.Errorf("RREG1041 close registration retirement CAS lost")
		}
		return nil
	}
	nextGeneration := model.generation + 1
	free := packReactorRegistrationControlV1(
		ReactorRegistrationFreeV1,
		0,
		nextGeneration,
	)
	if !model.Record.Control.CompareAndSwap(old, free) {
		return fmt.Errorf("RREG1042 close registration recycle CAS lost")
	}
	model.generation = nextGeneration
	return nil
}

func (model *ReactorRegistrationModelV1) UnbindV1(
	fdCapabilityHandle uint64,
	rawFD int32,
) error {
	if err := model.PrepareCloseV1(fdCapabilityHandle, rawFD); err != nil {
		return err
	}
	return model.ConsumeCloseV1(fdCapabilityHandle, rawFD)
}

func validReactorDirectionMaskV1(direction ReactorDirectionV1, mask uint32) bool {
	switch direction {
	case ReactorDirectionReadV1:
		return mask == 0x40000019 || mask == 0x40002019
	case ReactorDirectionWriteV1:
		return mask == 0x4000001c
	default:
		return false
	}
}

type FdAdmissionRecordV1 struct {
	Control               atomic.Uint64
	SourceKind            uint32
	Class                 uint32
	Access                uint32
	Flags                 uint32
	OwnerDomainHandle     uint64
	ImportAuthorityHandle uint64
	SourceSequence        uint64
	RawFD                 int32
	ReservedZero0         uint32
	CapabilityHandle      uint64
	IdentityDigest        [32]byte
	ChannelBindingDigest  [32]byte
}

type FdImportAuthorityV1 struct {
	Control                 atomic.Uint64
	ChannelCapabilityHandle uint64
	OwnerDomainHandle       uint64
	PeerPID                 uint32
	PeerUID                 uint32
	ImportedCount           atomic.Uint32
	InflightCount           atomic.Uint32
	MaxImports              uint32
	AllowedClasses          uint32
	PeerIdentityDigest      [32]byte
	ChannelBindingDigest    [32]byte
	NextSequence            atomic.Uint64
	ReservedZero            [8]byte
}

type FdBootstrapEnvelopeV1 struct {
	ABIVersion           uint32
	StructBytes          uint32
	AuthorityHandle      uint64
	Sequence             uint64
	OwnerDomainHandle    uint64
	Class                uint32
	Access               uint32
	ImportNonce          [32]byte
	PeerIdentityDigest   [32]byte
	ChannelBindingDigest [32]byte
	ReservedZero         [24]byte
}

type FdAdmissionRegistryV1 struct {
	Records [FdAdmissionCapacityV1]FdAdmissionRecordV1
}

type FdImportAuthorityRegistryV1 struct {
	Records [FdImportAuthorityCapacityV1]FdImportAuthorityV1
}

type FdAdmissionStateV1 uint8

const (
	FdAdmissionFreeV1 FdAdmissionStateV1 = iota
	FdAdmissionReservedV1
	FdAdmissionValidatingV1
	FdAdmissionInstallingV1
	FdAdmissionInstalledV1
	FdAdmissionConsumedV1
	FdAdmissionRetiredV1
)

type FdAdmissionSourceV1 uint32

const (
	FdAdmissionKernelSignalfdV1 FdAdmissionSourceV1 = iota + 1
	FdAdmissionKernelTimerfdV1
	FdAdmissionKernelInotifyV1
	FdAdmissionKernelBootstrapSeqpacketV1
	FdAdmissionAuthenticatedSCMRightsV1
	FdAdmissionKernelEventfdV1
)

type FdInternalSourceFlagV1 uint32

const (
	FdInternalDeadlineControlV1 FdInternalSourceFlagV1 = 1 << iota
	FdInternalDeadlineTimerV1
)

type FdImportAuthorityStateV1 uint8

const (
	FdImportAuthorityFreeV1 FdImportAuthorityStateV1 = iota
	FdImportAuthorityAuthenticatingV1
	FdImportAuthorityAuthenticatedV1
	FdImportAuthorityRevokingV1
	FdImportAuthorityRevokedV1
	FdImportAuthorityRetiredV1
)

type FdImportAllowedClassV1 uint32

const (
	FdImportAllowDirectoryV1 FdImportAllowedClassV1 = 1 << iota
	FdImportAllowStreamV1
	FdImportAllowSeqpacketV1
)

const FdImportMaximumPerAuthorityV1 = 64

func PackFdAdmissionControlV1(state FdAdmissionStateV1, generation uint32) (uint64, bool) {
	if state > FdAdmissionRetiredV1 || generation == 0 {
		return 0, false
	}
	return uint64(generation)<<32 | uint64(state), true
}

func UnpackFdAdmissionControlV1(word uint64) (
	state FdAdmissionStateV1,
	generation uint32,
	ok bool,
) {
	if word&0xffffff00 != 0 {
		return 0, 0, false
	}
	state = FdAdmissionStateV1(word)
	generation = uint32(word >> 32)
	return state, generation, state <= FdAdmissionRetiredV1 && generation != 0
}

func PackFdImportAuthorityControlV1(
	state FdImportAuthorityStateV1,
	generation uint32,
) (uint64, bool) {
	if state > FdImportAuthorityRetiredV1 || generation == 0 {
		return 0, false
	}
	return uint64(generation)<<32 | uint64(state), true
}

func UnpackFdImportAuthorityControlV1(word uint64) (
	state FdImportAuthorityStateV1,
	generation uint32,
	ok bool,
) {
	if word&0xffffff00 != 0 {
		return 0, 0, false
	}
	state = FdImportAuthorityStateV1(word)
	generation = uint32(word >> 32)
	return state, generation, state <= FdImportAuthorityRetiredV1 && generation != 0
}

type FdAdmissionModelV1 struct {
	Record     FdAdmissionRecordV1
	slot       uint32
	generation uint32
	mu         sync.Mutex
}

func NewFdAdmissionModelV1(slot, generation uint32) (*FdAdmissionModelV1, error) {
	if slot >= FdAdmissionCapacityV1 || generation == 0 {
		return nil, fmt.Errorf("FDADM1001 admission slot or generation exceeds the fixed registry")
	}
	model := &FdAdmissionModelV1{slot: slot, generation: generation}
	control, _ := PackFdAdmissionControlV1(FdAdmissionFreeV1, generation)
	model.Record.Control.Store(control)
	model.Record.RawFD = -1
	return model, nil
}

func (model *FdAdmissionModelV1) ReserveV1(
	source FdAdmissionSourceV1,
	class FdCapabilityClassV1,
	access FdCapabilityAccessV1,
	ownerDomainHandle uint64,
	importAuthorityHandle uint64,
	sourceSequence uint64,
	rawFD int32,
	flags FdInternalSourceFlagV1,
) (uint64, error) {
	if model == nil || rawFD < 0 || source < FdAdmissionKernelSignalfdV1 ||
		source > FdAdmissionKernelEventfdV1 || class < FdCapabilityClassDirectoryV1 ||
		class > FdCapabilityClassEventfdV1 || access < FdCapabilityAccessReadV1 ||
		access > FdCapabilityAccessReadWriteV1 {
		return 0, fmt.Errorf("FDADM1002 invalid admission tuple")
	}
	if _, _, ok := DecodeKernelHandleV1(ownerDomainHandle); !ok {
		return 0, fmt.Errorf("FDADM1003 invalid admission owner")
	}
	if flags&^(FdInternalDeadlineControlV1|FdInternalDeadlineTimerV1) != 0 ||
		flags == FdInternalDeadlineControlV1|FdInternalDeadlineTimerV1 {
		return 0, fmt.Errorf("FDADM1004 internal source flag mismatch")
	}
	if source == FdAdmissionAuthenticatedSCMRightsV1 {
		if _, _, ok := DecodeKernelHandleV1(importAuthorityHandle); !ok || sourceSequence == 0 ||
			flags != 0 {
			return 0, fmt.Errorf("FDADM1005 SCM_RIGHTS admission lacks authenticated authority")
		}
	} else if importAuthorityHandle != 0 || sourceSequence != 0 {
		return 0, fmt.Errorf("FDADM1006 Kernel-created admission contains import authority")
	}
	if !fdAdmissionSourceMatchesClassV1(source, class, flags) {
		return 0, fmt.Errorf("FDADM1007 source, class or internal-use substitution")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	free, _ := PackFdAdmissionControlV1(FdAdmissionFreeV1, model.generation)
	reserved, _ := PackFdAdmissionControlV1(FdAdmissionReservedV1, model.generation)
	if !model.Record.Control.CompareAndSwap(free, reserved) {
		return 0, fmt.Errorf("FDADM1008 admission record is not FREE")
	}
	model.Record.SourceKind = uint32(source)
	model.Record.Class = uint32(class)
	model.Record.Access = uint32(access)
	model.Record.Flags = uint32(flags)
	model.Record.OwnerDomainHandle = ownerDomainHandle
	model.Record.ImportAuthorityHandle = importAuthorityHandle
	model.Record.SourceSequence = sourceSequence
	model.Record.RawFD = rawFD
	return EncodeKernelHandleV1(model.generation, model.slot+1), nil
}

func (model *FdAdmissionModelV1) ValidateV1(
	handle uint64,
	identityDigest [32]byte,
	channelBindingDigest [32]byte,
) error {
	if model == nil || identityDigest == ([32]byte{}) {
		return fmt.Errorf("FDADM1009 missing verified admission identity")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	if FdAdmissionSourceV1(model.Record.SourceKind) == FdAdmissionAuthenticatedSCMRightsV1 {
		if channelBindingDigest == ([32]byte{}) {
			return fmt.Errorf("FDADM1010 imported fd lacks channel binding")
		}
	} else if channelBindingDigest != ([32]byte{}) {
		return fmt.Errorf("FDADM1011 Kernel-created fd contains channel binding")
	}
	if err := model.transitionV1(handle, FdAdmissionReservedV1, FdAdmissionValidatingV1); err != nil {
		return err
	}
	model.Record.IdentityDigest = identityDigest
	model.Record.ChannelBindingDigest = channelBindingDigest
	return nil
}

func (model *FdAdmissionModelV1) InstallV1(handle, capabilityHandle uint64) error {
	if model == nil {
		return fmt.Errorf("FDADM1012 missing admission record")
	}
	if _, _, ok := DecodeKernelHandleV1(capabilityHandle); !ok {
		return fmt.Errorf("FDADM1013 invalid installed capability handle")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	if model.Record.IdentityDigest == ([32]byte{}) {
		return fmt.Errorf("FDADM1014 unvalidated admission cannot install")
	}
	if err := model.transitionV1(handle, FdAdmissionValidatingV1, FdAdmissionInstallingV1); err != nil {
		return err
	}
	model.Record.CapabilityHandle = capabilityHandle
	return model.transitionV1(handle, FdAdmissionInstallingV1, FdAdmissionInstalledV1)
}

func (model *FdAdmissionModelV1) ConsumeV1(handle uint64) error {
	if model == nil {
		return fmt.Errorf("FDADM1015 missing admission record")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	if err := model.transitionV1(handle, FdAdmissionInstalledV1, FdAdmissionConsumedV1); err != nil {
		return err
	}
	model.Record.SourceKind = 0
	model.Record.Class = 0
	model.Record.Access = 0
	model.Record.Flags = 0
	model.Record.OwnerDomainHandle = 0
	model.Record.ImportAuthorityHandle = 0
	model.Record.SourceSequence = 0
	model.Record.RawFD = -1
	model.Record.ReservedZero0 = 0
	model.Record.CapabilityHandle = 0
	model.Record.IdentityDigest = [32]byte{}
	model.Record.ChannelBindingDigest = [32]byte{}
	consumed, _ := PackFdAdmissionControlV1(FdAdmissionConsumedV1, model.generation)
	if model.generation == ^uint32(0) {
		retired, _ := PackFdAdmissionControlV1(FdAdmissionRetiredV1, model.generation)
		if !model.Record.Control.CompareAndSwap(consumed, retired) {
			return fmt.Errorf("FDADM1016 admission retire CAS lost")
		}
		return nil
	}
	next := model.generation + 1
	free, _ := PackFdAdmissionControlV1(FdAdmissionFreeV1, next)
	if !model.Record.Control.CompareAndSwap(consumed, free) {
		return fmt.Errorf("FDADM1017 admission recycle CAS lost")
	}
	model.generation = next
	return nil
}

func (model *FdAdmissionModelV1) transitionV1(
	handle uint64,
	from, to FdAdmissionStateV1,
) error {
	if handle != EncodeKernelHandleV1(model.generation, model.slot+1) {
		return fmt.Errorf("FDADM1018 stale admission handle")
	}
	old, _ := PackFdAdmissionControlV1(from, model.generation)
	next, _ := PackFdAdmissionControlV1(to, model.generation)
	if !model.Record.Control.CompareAndSwap(old, next) {
		return fmt.Errorf("FDADM1019 invalid admission full-control transition")
	}
	return nil
}

func fdAdmissionSourceMatchesClassV1(
	source FdAdmissionSourceV1,
	class FdCapabilityClassV1,
	flags FdInternalSourceFlagV1,
) bool {
	switch source {
	case FdAdmissionKernelSignalfdV1:
		return class == FdCapabilityClassSignalfdV1 && flags == 0
	case FdAdmissionKernelTimerfdV1:
		return class == FdCapabilityClassTimerfdV1 &&
			(flags == 0 || flags == FdInternalDeadlineTimerV1)
	case FdAdmissionKernelInotifyV1:
		return class == FdCapabilityClassInotifyV1 && flags == 0
	case FdAdmissionKernelBootstrapSeqpacketV1:
		return class == FdCapabilityClassSeqpacketV1 && flags == 0
	case FdAdmissionAuthenticatedSCMRightsV1:
		return (class == FdCapabilityClassDirectoryV1 || class == FdCapabilityClassStreamV1 ||
			class == FdCapabilityClassSeqpacketV1) && flags == 0
	case FdAdmissionKernelEventfdV1:
		return class == FdCapabilityClassEventfdV1 &&
			(flags == 0 || flags == FdInternalDeadlineControlV1)
	default:
		return false
	}
}

type FdImportAuthenticationV1 struct {
	KernelCreatedBootstrapSeqpacket bool
	PeerCredentialsMatch            bool
	PIDFDLive                       bool
	PeerExecutableDigestMatch       bool
	ChallengeChannelBindingMatch    bool
	BeforeKernelReady               bool
}

type FdImportAuthorityModelV1 struct {
	Authority  FdImportAuthorityV1
	slot       uint32
	generation uint32
	inflight   map[uint64]struct{}
	mu         sync.Mutex
}

type FdImportProcessBudgetV1 struct {
	admitted atomic.Uint32
}

func (budget *FdImportProcessBudgetV1) AdmitV1() error {
	if budget == nil {
		return fmt.Errorf("FDIMPORT1020 missing process import budget")
	}
	for {
		old := budget.admitted.Load()
		if old >= FdAdmissionCapacityV1 {
			return fmt.Errorf("FDIMPORT1021 process import limit reached")
		}
		if budget.admitted.CompareAndSwap(old, old+1) {
			return nil
		}
	}
}

func (budget *FdImportProcessBudgetV1) CountV1() uint32 {
	if budget == nil {
		return 0
	}
	return budget.admitted.Load()
}

func NewFdImportAuthorityModelV1(
	slot, generation uint32,
	channelCapabilityHandle uint64,
	ownerDomainHandle uint64,
	peerPID, peerUID uint32,
	allowedClasses FdImportAllowedClassV1,
	peerIdentityDigest [32]byte,
	channelBindingDigest [32]byte,
	authentication FdImportAuthenticationV1,
) (*FdImportAuthorityModelV1, error) {
	if slot >= FdImportAuthorityCapacityV1 || generation == 0 || peerPID == 0 ||
		allowedClasses == 0 || allowedClasses&^(FdImportAllowDirectoryV1|FdImportAllowStreamV1|
		FdImportAllowSeqpacketV1) != 0 || peerIdentityDigest == ([32]byte{}) ||
		channelBindingDigest == ([32]byte{}) {
		return nil, fmt.Errorf("FDIMPORT1001 invalid import authority identity")
	}
	if _, _, ok := DecodeKernelHandleV1(channelCapabilityHandle); !ok {
		return nil, fmt.Errorf("FDIMPORT1002 invalid bootstrap channel capability")
	}
	if _, _, ok := DecodeKernelHandleV1(ownerDomainHandle); !ok {
		return nil, fmt.Errorf("FDIMPORT1003 invalid import owner domain")
	}
	if !authentication.KernelCreatedBootstrapSeqpacket || !authentication.PeerCredentialsMatch ||
		!authentication.PIDFDLive || !authentication.PeerExecutableDigestMatch ||
		!authentication.ChallengeChannelBindingMatch || !authentication.BeforeKernelReady {
		return nil, fmt.Errorf("FDIMPORT1004 incomplete pre-READY peer authentication")
	}
	model := &FdImportAuthorityModelV1{
		slot: slot, generation: generation, inflight: make(map[uint64]struct{}),
	}
	free, _ := PackFdImportAuthorityControlV1(FdImportAuthorityFreeV1, generation)
	model.Authority.Control.Store(free)
	authenticating, _ := PackFdImportAuthorityControlV1(
		FdImportAuthorityAuthenticatingV1,
		generation,
	)
	if !model.Authority.Control.CompareAndSwap(free, authenticating) {
		return nil, fmt.Errorf("FDIMPORT1005 authority authentication CAS lost")
	}
	model.Authority.ChannelCapabilityHandle = channelCapabilityHandle
	model.Authority.OwnerDomainHandle = ownerDomainHandle
	model.Authority.PeerPID = peerPID
	model.Authority.PeerUID = peerUID
	model.Authority.MaxImports = FdImportMaximumPerAuthorityV1
	model.Authority.AllowedClasses = uint32(allowedClasses)
	model.Authority.PeerIdentityDigest = peerIdentityDigest
	model.Authority.ChannelBindingDigest = channelBindingDigest
	model.Authority.NextSequence.Store(1)
	authenticated, _ := PackFdImportAuthorityControlV1(FdImportAuthorityAuthenticatedV1, generation)
	if !model.Authority.Control.CompareAndSwap(authenticating, authenticated) {
		return nil, fmt.Errorf("FDIMPORT1006 authority publication CAS lost")
	}
	return model, nil
}

func (model *FdImportAuthorityModelV1) HandleV1() uint64 {
	if model == nil {
		return 0
	}
	return EncodeKernelHandleV1(model.generation, model.slot+1)
}

func (model *FdImportAuthorityModelV1) AuthorizeEnvelopeV1(
	envelope FdBootstrapEnvelopeV1,
	observation IPCAncillaryObservationV1,
) (*ReceivedFdGuardV1, error) {
	if model == nil {
		return nil, fmt.Errorf("FDIMPORT1007 missing import authority")
	}
	if observation.Profile != IPCAncillaryReceiveExactOneFDOnlyV1 {
		closeObservedAncillaryRightsV1(observation.Records)
		return nil, fmt.Errorf("FDIMPORT1011 import requires exact-one-fd-only ancillary profile")
	}
	result, err := ValidateIPCAncillaryObservationV1(observation)
	if err != nil || !result.HasReceivedFD {
		closeObservedAncillaryRightsV1(observation.Records)
		return nil, fmt.Errorf("FDIMPORT1012 imported SCM_RIGHTS record rejected: %w", err)
	}
	guard, err := NewReceivedFdGuardV1(int(result.ReceivedFD))
	if err != nil {
		closeObservedAncillaryRightsV1(observation.Records)
		return nil, err
	}
	reject := func(err error) (*ReceivedFdGuardV1, error) {
		_ = guard.CloseOnceV1()
		return nil, err
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	authenticated, _ := PackFdImportAuthorityControlV1(
		FdImportAuthorityAuthenticatedV1,
		model.generation,
	)
	if model.Authority.Control.Load() != authenticated {
		return reject(fmt.Errorf("FDIMPORT1008 import authority is closed"))
	}
	sequence := model.Authority.NextSequence.Load()
	if sequence == 0 || sequence == ^uint64(0) ||
		envelope.ABIVersion != ExecutionKernelABIVersionV1 ||
		envelope.StructBytes != FdBootstrapEnvelopeBytesV1 ||
		envelope.AuthorityHandle != model.HandleV1() || envelope.Sequence != sequence ||
		envelope.OwnerDomainHandle != model.Authority.OwnerDomainHandle ||
		envelope.PeerIdentityDigest != model.Authority.PeerIdentityDigest ||
		envelope.ChannelBindingDigest != model.Authority.ChannelBindingDigest ||
		envelope.ImportNonce == ([32]byte{}) || envelope.ReservedZero != ([24]byte{}) {
		return reject(fmt.Errorf("FDIMPORT1009 envelope identity, sequence or digest mismatch"))
	}
	class := FdCapabilityClassV1(envelope.Class)
	if !model.classAllowedV1(class) || envelope.Access < uint32(FdCapabilityAccessReadV1) ||
		envelope.Access > uint32(FdCapabilityAccessReadWriteV1) ||
		model.Authority.ImportedCount.Load()+model.Authority.InflightCount.Load() >=
			model.Authority.MaxImports {
		return reject(fmt.Errorf("FDIMPORT1010 import class, access or bounded credit rejected"))
	}
	model.inflight[sequence] = struct{}{}
	model.Authority.InflightCount.Add(1)
	model.Authority.NextSequence.Store(sequence + 1)
	return guard, nil
}

func closeObservedAncillaryRightsV1(records []IPCAncillaryRecordV1) {
	for _, record := range records {
		if record.Level == IPCSocketLevelV1 && record.Type == IPCSCMRightsTypeV1 && record.FD >= 0 {
			// One close syscall per observed right. Never retry, including EINTR.
			_ = closeRuntimeFD(int(record.FD))
		}
	}
}

func (model *FdImportAuthorityModelV1) CompleteImportV1(sequence uint64) error {
	if model == nil {
		return fmt.Errorf("FDIMPORT1013 missing import authority")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	if _, ok := model.inflight[sequence]; !ok {
		return fmt.Errorf("FDIMPORT1014 replayed or unknown import sequence")
	}
	delete(model.inflight, sequence)
	model.Authority.InflightCount.Add(^uint32(0))
	model.Authority.ImportedCount.Add(1)
	return nil
}

func (model *FdImportAuthorityModelV1) AbortImportV1(sequence uint64) error {
	if model == nil {
		return fmt.Errorf("FDIMPORT1015 missing import authority")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	if _, ok := model.inflight[sequence]; !ok {
		return fmt.Errorf("FDIMPORT1016 replayed or unknown import sequence")
	}
	delete(model.inflight, sequence)
	model.Authority.InflightCount.Add(^uint32(0))
	return nil
}

func (model *FdImportAuthorityModelV1) RevokeBeforeReadyV1() error {
	if model == nil {
		return fmt.Errorf("FDIMPORT1017 missing import authority")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	if model.Authority.InflightCount.Load() != 0 || len(model.inflight) != 0 {
		return fmt.Errorf("FDIMPORT1018 import authority still has in-flight rights")
	}
	authenticated, _ := PackFdImportAuthorityControlV1(
		FdImportAuthorityAuthenticatedV1,
		model.generation,
	)
	revoking, _ := PackFdImportAuthorityControlV1(FdImportAuthorityRevokingV1, model.generation)
	revoked, _ := PackFdImportAuthorityControlV1(FdImportAuthorityRevokedV1, model.generation)
	if !model.Authority.Control.CompareAndSwap(authenticated, revoking) ||
		!model.Authority.Control.CompareAndSwap(revoking, revoked) {
		return fmt.Errorf("FDIMPORT1019 authority revoke full-control CAS failed")
	}
	return nil
}

func (model *FdImportAuthorityModelV1) classAllowedV1(class FdCapabilityClassV1) bool {
	var bit FdImportAllowedClassV1
	switch class {
	case FdCapabilityClassDirectoryV1:
		bit = FdImportAllowDirectoryV1
	case FdCapabilityClassStreamV1:
		bit = FdImportAllowStreamV1
	case FdCapabilityClassSeqpacketV1:
		bit = FdImportAllowSeqpacketV1
	default:
		return false
	}
	return FdImportAllowedClassV1(model.Authority.AllowedClasses)&bit != 0
}

type ScopeRefV1 struct {
	OwnerMajorOrdinalPlusOne uint32
	ReservedZero             uint32
	Generation               uint64
}

type KernelScopeOperationBindingV1 struct {
	Control          atomic.Uint64
	DescriptorHandle uint64
	OperationCookie  uint64
	OwnerGeneration  uint64
	ScopeRef         ScopeRefV1
	PreviousHandle   uint64
	NextHandle       uint64
}

type KernelDeadlineServiceStateV1 uint8

const (
	KernelDeadlineUninitializedV1 KernelDeadlineServiceStateV1 = iota
	KernelDeadlineInitializingV1
	KernelDeadlineReadyV1
	KernelDeadlineQuiescingV1
	KernelDeadlineQuiescedV1
	KernelDeadlineRetiredV1
)

type KernelDeadlineNodeStateV1 uint8

const (
	KernelDeadlineNodeUnboundV1 KernelDeadlineNodeStateV1 = iota
	KernelDeadlineNodeBindingV1
	KernelDeadlineNodeBoundV1
	KernelDeadlineNodeQuiescingV1
	KernelDeadlineNodeQuiescedV1
	KernelDeadlineNodeRetiredV1
)

type KernelDeadlineServiceHeaderV1 struct {
	Control                          atomic.Uint64
	TimerFDCapabilityHandle          uint64
	ReactorRegistrationHandle        uint64
	HeapCount                        atomic.Uint32
	ReservedZero0                    uint32
	ProgrammedDeadlineNS             atomic.Uint64
	ProgramSequence                  atomic.Uint64
	DirtyScanCursor                  atomic.Uint32
	ReadyScanCursor                  atomic.Uint32
	LayoutDigest                     [32]byte
	DirtyBits                        [KernelDeadlineBitmapWordsV1]atomic.Uint64
	ReadyBits                        [KernelDeadlineBitmapWordsV1]atomic.Uint64
	ControlEventFDCapabilityHandle   uint64
	ControlEventFDRegistrationHandle uint64
	ControlEventFDRawFD              int32
	ControlEventFDFlags              uint32
	BacklogFlags                     atomic.Uint32
	ReservedZero2                    uint32
	EventFDWakeSequence              atomic.Uint64
	EventFDDrainSequence             atomic.Uint64
	ReadyDrainControl                atomic.Uint64
	ReservedZero3                    [2912]byte
}

type KernelDeadlineOwnerNodeV1 struct {
	NodeControl               atomic.Uint64
	DesiredControl            atomic.Uint64
	Desired0OwnerGeneration   atomic.Uint64
	Desired0DeadlineNS        atomic.Uint64
	Desired1OwnerGeneration   atomic.Uint64
	Desired1DeadlineNS        atomic.Uint64
	AppliedControl            atomic.Uint64
	AppliedOwnerGeneration    atomic.Uint64
	AppliedDeadlineNS         atomic.Uint64
	HeapIndexPlusOne          atomic.Uint32
	ReactorState              atomic.Uint32
	EventBits                 atomic.Uint32
	ReservedZero0             uint32
	CompletionControl         atomic.Uint64
	CompletionOwnerGeneration atomic.Uint64
	CompletionRequestControl  atomic.Uint64
	CompletionObservedNowNS   atomic.Uint64
	BoundOwnerGeneration      atomic.Uint64
}

type KernelDeadlineServiceV1 struct {
	Header KernelDeadlineServiceHeaderV1
	Nodes  [KernelDeadlineOwnerCountV1]KernelDeadlineOwnerNodeV1
	Heap   [KernelDeadlineHeapEntriesV1]uint32
	Tail   [KernelDeadlineTailBytesV1]byte
}

type KernelDeadlineServiceModelV1 struct {
	Layout *KernelDeadlineServiceV1
	mu     sync.Mutex
}

func NewKernelDeadlineServiceModelV1() *KernelDeadlineServiceModelV1 {
	layout := &KernelDeadlineServiceV1{}
	layout.Header.LayoutDigest = mustExecutionKernelDigestV1(ExecutionKernelLayoutSHA256V1)
	layout.Header.ControlEventFDFlags = KernelDeadlineEventFDFlagsV1
	layout.Header.Control.Store(uint64(1)<<16 | uint64(KernelDeadlineReadyV1))
	layout.Header.EventFDWakeSequence.Store(1)
	layout.Header.EventFDDrainSequence.Store(1)
	return &KernelDeadlineServiceModelV1{Layout: layout}
}

func (service *KernelDeadlineServiceModelV1) BindOwnerV1(
	owner uint32,
	ownerGeneration uint64,
) error {
	if service == nil || service.Layout == nil || owner >= KernelDeadlineOwnerCountV1 ||
		ownerGeneration == 0 {
		return fmt.Errorf("KDEADLINE1001 invalid owner binding")
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	node := &service.Layout.Nodes[owner]
	old := node.NodeControl.Load()
	state := KernelDeadlineNodeStateV1(old & 0xff)
	epoch := old >> 8
	if old != 0 && (state != KernelDeadlineNodeUnboundV1 || epoch == 0) {
		return fmt.Errorf("KDEADLINE1002 owner node is not UNBOUND")
	}
	if epoch == ^uint64(0)>>8 {
		retired := epoch<<8 | uint64(KernelDeadlineNodeRetiredV1)
		if !node.NodeControl.CompareAndSwap(old, retired) {
			return fmt.Errorf("KDEADLINE1002 owner retire CAS lost")
		}
		return fmt.Errorf("KDEADLINE1002 owner node epoch exhausted")
	}
	epoch++
	binding := epoch<<8 | uint64(KernelDeadlineNodeBindingV1)
	if !node.NodeControl.CompareAndSwap(old, binding) {
		return fmt.Errorf("KDEADLINE1002 owner bind CAS lost")
	}
	node.BoundOwnerGeneration.Store(ownerGeneration)
	bound := epoch<<8 | uint64(KernelDeadlineNodeBoundV1)
	if !node.NodeControl.CompareAndSwap(binding, bound) {
		return fmt.Errorf("KDEADLINE1002 exclusive BINDING state was corrupted")
	}
	return nil
}
