package actorsrt

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"
)

const (
	UserMailboxCapacityV2          uint32 = 256
	SystemMailboxCapacityV2        uint32 = 512
	MailboxMessageBytesMaxV2       uint64 = 65_536
	UserMailboxBytesPerActorV2     uint64 = 262_144
	SystemMailboxBytesPerActorV2   uint64 = 262_144
	MailboxProcessBytesMaxV2       uint64 = 268_435_456
	SystemMailboxProcessBytesMaxV2 uint64 = 16_777_216
	MailboxProducerCountMaxV2      uint64 = 64

	MailboxRingBytesV2        = 64
	MailboxCellBytesV2        = 16
	MailboxMessageNodeBytesV2 = 128
	MailboxMessageNodeABIV2   = 1
)

const (
	mailboxClosedMaskV2     uint64 = 1
	mailboxProducerShiftV2         = 1
	mailboxProducerBitsV2          = 7
	mailboxMessageShiftV2          = 8
	mailboxMessageBitsV2           = 10
	mailboxByteUnitsShiftV2        = 18
	mailboxProducerMaskV2   uint64 = ((1 << mailboxProducerBitsV2) - 1) << mailboxProducerShiftV2
	mailboxMessageMaskV2    uint64 = ((1 << mailboxMessageBitsV2) - 1) << mailboxMessageShiftV2
	mailboxByteUnitsMaskV2  uint64 = ^uint64((1 << mailboxByteUnitsShiftV2) - 1)
)

const (
	MailboxMessageCopyV2 uint32 = 1 << iota
	MailboxMessageMoveV2
	MailboxMessageSystemV2
	MailboxMessageRemoteV2
)

var (
	ErrMailboxConfigV2            = errors.New("Actor MailboxV2 configuration is invalid")
	ErrMailboxClosedV2            = errors.New("Actor MailboxV2 is closed")
	ErrMailboxFullV2              = errors.New("Actor MailboxV2 capacity is exhausted")
	ErrMailboxProcessBudgetV2     = errors.New("Actor MailboxV2 process budget is exhausted")
	ErrMailboxPositionExhaustedV2 = errors.New("Actor MailboxV2 position is exhausted")
	ErrMailboxCorruptV2           = errors.New("Actor MailboxV2 contract is corrupt")
)

// SendStatusV1 is the frozen TD-005-L public send status.
type SendStatusV1 uint32

const (
	SendStatusSentV1 SendStatusV1 = iota
	SendStatusMailboxFullV1
	SendStatusMessageTooLargeV1
	SendStatusTargetExitedV1
	SendStatusInvalidV1
	SendStatusStaleV1
	SendStatusProtocolMismatchV1
	SendStatusResourceExhaustedV1
	SendStatusDeliveryIndeterminateV1
	SendStatusRuntimeErrorV1
	SendStatusCanceledV1
	SendStatusShutdownV1
)

type MailboxKindV2 uint8

const (
	MailboxUserV2 MailboxKindV2 = iota + 1
	MailboxSystemV2
)

type MailboxTransferModeV2 uint8

const (
	MailboxTransferCopyV2 MailboxTransferModeV2 = iota + 1
	MailboxTransferMoveV2
)

// MailboxTargetV2 binds a send to the complete ActorSlot identity and Memory
// allocator-authority pair. It never derives either value from TLS.
type MailboxTargetV2 struct {
	Slot               *ActorSlotV1
	Generation         uint64
	MemoryDomainHandle uint64
	AllocatorAuthority uint64
}

type MailboxDescriptorV2 struct {
	RegistryDigest            [32]byte
	TypeDigest                [32]byte
	OwnershipDescriptorDigest [32]byte
	SenderRefSlot0            uint64
	SenderGeneration          uint64
	TransferMode              MailboxTransferModeV2
	Remote                    bool
	Terminal                  bool
}

type MailboxConfigV2 struct {
	Kind                   MailboxKindV2
	Target                 MailboxTargetV2
	RegistryDigest         [32]byte
	ByteCapacity           uint64
	Wake                   func()
	AuthorizeTerminalCause func(ActorWaitTargetV1) bool
}

// MailboxRingLayoutV2 is the exact 64-byte sequence-ring header projection.
// Cells is an opaque runtime address in native code. Go keeps the traced cell
// slice separately and leaves this projection free of a forged pointer.
type MailboxRingLayoutV2 struct {
	EnqueuePosition atomic.Uint64
	DequeuePosition atomic.Uint64
	ReservationWord atomic.Uint64
	ReservedZero0   uint64
	Capacity        uint32
	Mask            uint32
	Cells           uint64
	Generation      uint64
	ReservedZero1   uint64
}

type mailboxCellV2 struct {
	Sequence atomic.Uint64
	Node     atomic.Pointer[mailboxMessageNodeV2]
}

// MailboxMessageNodeLayoutV2 is the exact 128-byte immutable node metadata.
// PayloadPointer projects the native ABI address. Payload remains the traced
// Go owner and keeps that address live through consumption.
type MailboxMessageNodeLayoutV2 struct {
	ABIVersion                uint32
	StructBytes               uint32
	TypeDigest                [32]byte
	PayloadBytes              uint32
	PayloadUnits16            uint32
	Flags                     uint32
	ReservedZero              uint32
	SenderRefSlot0            uint64
	SenderGeneration          uint64
	DestinationGeneration     uint64
	OwnershipDescriptorDigest [32]byte
	PayloadPointer            uint64
	AllocationBytes           uint64
}

type mailboxMessageNodeV2 struct {
	Layout   MailboxMessageNodeLayoutV2
	Payload  []byte
	Terminal bool
}

type MailboxMessageV2 struct {
	Layout  MailboxMessageNodeLayoutV2
	Payload []byte
}

type MailboxStatsV2 struct {
	Capacity             uint32
	ByteCapacity         uint64
	ProducerCount        uint64
	MessageCount         uint64
	ReservedPayloadBytes uint64
	EnqueuePosition      uint64
	DequeuePosition      uint64
	Generation           uint64
	Closed               bool
	PositionExhausted    bool
}

// MailboxPayloadOwnerV2 is the one source owner used by MOVE sends. The same
// pointer is returned on every pre-commit failure. State 2 is consumed.
type MailboxPayloadOwnerV2 struct {
	state atomic.Uint32
	mu    sync.Mutex
	bytes []byte
}

func NewMailboxPayloadOwnerV2(payload []byte) *MailboxPayloadOwnerV2 {
	return &MailboxPayloadOwnerV2{bytes: append([]byte(nil), payload...)}
}

func (owner *MailboxPayloadOwnerV2) BytesV2() ([]byte, bool) {
	if owner == nil || owner.state.Load() != 0 {
		return nil, false
	}
	owner.mu.Lock()
	defer owner.mu.Unlock()
	if owner.state.Load() != 0 {
		return nil, false
	}
	return append([]byte(nil), owner.bytes...), true
}

func (owner *MailboxPayloadOwnerV2) ConsumedV2() bool {
	return owner != nil && owner.state.Load() == 2
}

func (owner *MailboxPayloadOwnerV2) prepareMoveV2() bool {
	return owner != nil && owner.state.CompareAndSwap(0, 1)
}

func (owner *MailboxPayloadOwnerV2) rollbackMoveV2() {
	if owner == nil || !owner.state.CompareAndSwap(1, 0) {
		panic("MailboxV2 move rollback lost provisional owner")
	}
}

func (owner *MailboxPayloadOwnerV2) commitMoveV2() []byte {
	if owner == nil || !owner.state.CompareAndSwap(1, 2) {
		panic("MailboxV2 move commit lost provisional owner")
	}
	owner.mu.Lock()
	payload := owner.bytes
	owner.bytes = nil
	owner.mu.Unlock()
	return payload
}

type ActorSendResultV2 struct {
	Status   SendStatusV1
	Detail   int32
	Returned *MailboxPayloadOwnerV2
}

func (result ActorSendResultV2) SentV2() bool {
	return result.Status == SendStatusSentV1 && result.Returned == nil
}

type MailboxV2 struct {
	header                 MailboxRingLayoutV2
	cells                  []mailboxCellV2
	kind                   MailboxKindV2
	target                 MailboxTargetV2
	registryDigest         [32]byte
	byteCapacity           uint64
	wake                   func()
	authorizeTerminalCause func(ActorWaitTargetV1) bool
	positionExhausted      atomic.Bool
	consumerMu             sync.Mutex
}

var (
	mailboxProcessAllocationBytesV2       atomic.Uint64
	systemMailboxProcessAllocationBytesV2 atomic.Uint64
)

var (
	_ [MailboxRingBytesV2 - int(unsafe.Sizeof(MailboxRingLayoutV2{}))]byte
	_ [int(unsafe.Sizeof(MailboxRingLayoutV2{})) - MailboxRingBytesV2]byte
	_ [MailboxCellBytesV2 - int(unsafe.Sizeof(mailboxCellV2{}))]byte
	_ [int(unsafe.Sizeof(mailboxCellV2{})) - MailboxCellBytesV2]byte
	_ [MailboxMessageNodeBytesV2 - int(unsafe.Sizeof(MailboxMessageNodeLayoutV2{}))]byte
	_ [int(unsafe.Sizeof(MailboxMessageNodeLayoutV2{})) - MailboxMessageNodeBytesV2]byte
)

func NewMailboxV2(config MailboxConfigV2) (*MailboxV2, error) {
	capacity := UserMailboxCapacityV2
	defaultBytes := UserMailboxBytesPerActorV2
	if config.Kind == MailboxSystemV2 {
		capacity = SystemMailboxCapacityV2
		defaultBytes = SystemMailboxBytesPerActorV2
	} else if config.Kind != MailboxUserV2 {
		return nil, ErrMailboxConfigV2
	}
	if config.ByteCapacity == 0 {
		config.ByteCapacity = defaultBytes
	}
	if config.ByteCapacity > defaultBytes || config.Target.Slot == nil ||
		config.Target.Generation == 0 || config.Target.MemoryDomainHandle == 0 ||
		config.Target.AllocatorAuthority == 0 || zeroDigestV2(config.RegistryDigest) ||
		config.Target.Slot.Generation != config.Target.Generation ||
		config.Target.Slot.MemoryDomainHandle != config.Target.MemoryDomainHandle ||
		config.Target.Slot.AllocatorAuthority != config.Target.AllocatorAuthority {
		return nil, ErrMailboxConfigV2
	}
	mailbox := &MailboxV2{
		cells:                  make([]mailboxCellV2, capacity),
		kind:                   config.Kind,
		target:                 config.Target,
		registryDigest:         config.RegistryDigest,
		byteCapacity:           config.ByteCapacity,
		wake:                   config.Wake,
		authorizeTerminalCause: config.AuthorizeTerminalCause,
	}
	mailbox.header.Capacity = capacity
	mailbox.header.Mask = capacity - 1
	mailbox.header.Cells = uint64(uintptr(unsafe.Pointer(unsafe.SliceData(mailbox.cells))))
	mailbox.header.Generation = 1
	for index := range mailbox.cells {
		mailbox.cells[index].Sequence.Store(uint64(index))
	}
	return mailbox, nil
}

func (mailbox *MailboxV2) SendMoveV2(
	target MailboxTargetV2,
	descriptor MailboxDescriptorV2,
	owner *MailboxPayloadOwnerV2,
) ActorSendResultV2 {
	if owner == nil {
		return ActorSendResultV2{Status: SendStatusInvalidV1}
	}
	if !owner.prepareMoveV2() {
		return ActorSendResultV2{Status: SendStatusInvalidV1}
	}
	owner.mu.Lock()
	payloadBytes := uint64(len(owner.bytes))
	owner.mu.Unlock()
	status, detail := mailbox.validateSendV2(target, descriptor, payloadBytes, MailboxTransferMoveV2)
	if status != SendStatusSentV1 {
		owner.rollbackMoveV2()
		return ActorSendResultV2{Status: status, Detail: detail, Returned: owner}
	}
	allocationBytes, ok := mailboxAllocationBytesV2(payloadBytes)
	if !ok {
		owner.rollbackMoveV2()
		return ActorSendResultV2{Status: SendStatusMessageTooLargeV1, Returned: owner}
	}
	payloadUnits := mailboxPayloadUnitsV2(payloadBytes)
	if err := mailbox.reserveCreditsV2(payloadUnits, allocationBytes); err != nil {
		owner.rollbackMoveV2()
		return ActorSendResultV2{Status: statusForMailboxErrorV2(err), Returned: owner}
	}
	node := &mailboxMessageNodeV2{
		Layout: mailbox.nodeLayoutV2(
			descriptor,
			payloadBytes,
			payloadUnits,
			allocationBytes,
		),
		Terminal: descriptor.Terminal,
	}
	position, cell, err := mailbox.reservePositionV2()
	if err != nil {
		mailbox.abortCreditsV2(payloadUnits, allocationBytes)
		owner.rollbackMoveV2()
		return ActorSendResultV2{Status: statusForMailboxErrorV2(err), Returned: owner}
	}
	node.Payload = owner.commitMoveV2()
	node.Layout.PayloadPointer = mailboxPayloadPointerV2(node.Payload)
	mailbox.publishV2(position, cell, node)
	return ActorSendResultV2{Status: SendStatusSentV1}
}

func (mailbox *MailboxV2) SendCopyV2(
	target MailboxTargetV2,
	descriptor MailboxDescriptorV2,
	payload []byte,
) SendStatusV1 {
	status, _ := mailbox.validateSendV2(
		target,
		descriptor,
		uint64(len(payload)),
		MailboxTransferCopyV2,
	)
	if status != SendStatusSentV1 {
		return status
	}
	allocationBytes, ok := mailboxAllocationBytesV2(uint64(len(payload)))
	if !ok {
		return SendStatusMessageTooLargeV1
	}
	payloadUnits := mailboxPayloadUnitsV2(uint64(len(payload)))
	if err := mailbox.reserveCreditsV2(payloadUnits, allocationBytes); err != nil {
		return statusForMailboxErrorV2(err)
	}
	node := &mailboxMessageNodeV2{
		Layout: mailbox.nodeLayoutV2(
			descriptor,
			uint64(len(payload)),
			payloadUnits,
			allocationBytes,
		),
		Payload:  append([]byte(nil), payload...),
		Terminal: descriptor.Terminal,
	}
	node.Layout.PayloadPointer = mailboxPayloadPointerV2(node.Payload)
	position, cell, err := mailbox.reservePositionV2()
	if err != nil {
		zeroMailboxBytesV2(node.Payload)
		mailbox.abortCreditsV2(payloadUnits, allocationBytes)
		return statusForMailboxErrorV2(err)
	}
	mailbox.publishV2(position, cell, node)
	return SendStatusSentV1
}

func (mailbox *MailboxV2) validateSendV2(
	target MailboxTargetV2,
	descriptor MailboxDescriptorV2,
	payloadBytes uint64,
	mode MailboxTransferModeV2,
) (SendStatusV1, int32) {
	if mailbox == nil || target.Slot == nil || target.Slot != mailbox.target.Slot ||
		target.Generation == 0 || target.MemoryDomainHandle == 0 || target.AllocatorAuthority == 0 {
		return SendStatusInvalidV1, 0
	}
	if target.Generation != mailbox.target.Generation || target.Slot.Generation != target.Generation {
		return SendStatusStaleV1, 0
	}
	if target.MemoryDomainHandle != mailbox.target.MemoryDomainHandle ||
		target.AllocatorAuthority != mailbox.target.AllocatorAuthority ||
		target.Slot.MemoryDomainHandle != target.MemoryDomainHandle ||
		target.Slot.AllocatorAuthority != target.AllocatorAuthority {
		return SendStatusInvalidV1, 0
	}
	lifecycle, _, _, ok := DecodeActorLifecycleWordV1(target.Slot.LifecycleWord.Load())
	if !ok {
		return SendStatusInvalidV1, 0
	}
	if lifecycle == ActorLifecycleFreeV1 || lifecycle == ActorLifecycleInitializingV1 ||
		lifecycle >= ActorLifecycleCleanupScheduledV1 {
		return SendStatusTargetExitedV1, 0
	}
	if payloadBytes > MailboxMessageBytesMaxV2 {
		return SendStatusMessageTooLargeV1, int32(MailboxMessageBytesMaxV2)
	}
	if descriptor.RegistryDigest != mailbox.registryDigest || zeroDigestV2(descriptor.TypeDigest) ||
		zeroDigestV2(descriptor.OwnershipDescriptorDigest) || descriptor.TransferMode != mode ||
		(descriptor.Remote && mode != MailboxTransferCopyV2) ||
		(mailbox.kind == MailboxUserV2 && descriptor.Terminal) {
		return SendStatusProtocolMismatchV1, 0
	}
	return SendStatusSentV1, 0
}

func (mailbox *MailboxV2) nodeLayoutV2(
	descriptor MailboxDescriptorV2,
	payloadBytes uint64,
	payloadUnits uint64,
	allocationBytes uint64,
) MailboxMessageNodeLayoutV2 {
	flags := MailboxMessageCopyV2
	if descriptor.TransferMode == MailboxTransferMoveV2 {
		flags = MailboxMessageMoveV2
	}
	if mailbox.kind == MailboxSystemV2 {
		flags |= MailboxMessageSystemV2
	}
	if descriptor.Remote {
		flags |= MailboxMessageRemoteV2
	}
	return MailboxMessageNodeLayoutV2{
		ABIVersion:                MailboxMessageNodeABIV2,
		StructBytes:               MailboxMessageNodeBytesV2,
		TypeDigest:                descriptor.TypeDigest,
		PayloadBytes:              uint32(payloadBytes),
		PayloadUnits16:            uint32(payloadUnits),
		Flags:                     flags,
		SenderRefSlot0:            descriptor.SenderRefSlot0,
		SenderGeneration:          descriptor.SenderGeneration,
		DestinationGeneration:     mailbox.target.Generation,
		OwnershipDescriptorDigest: descriptor.OwnershipDescriptorDigest,
		AllocationBytes:           allocationBytes,
	}
}

func (mailbox *MailboxV2) reserveCreditsV2(
	payloadUnits uint64,
	allocationBytes uint64,
) error {
	if mailbox == nil || payloadUnits > MailboxMessageBytesMaxV2>>4 ||
		allocationBytes == 0 || allocationBytes&15 != 0 {
		return ErrMailboxFullV2
	}
	for {
		word := mailbox.header.ReservationWord.Load()
		if word&mailboxClosedMaskV2 != 0 {
			return ErrMailboxClosedV2
		}
		producers, messages, usedUnits := decodeMailboxReservationV2(word)
		if producers >= MailboxProducerCountMaxV2 || messages >= uint64(mailbox.header.Capacity) ||
			usedUnits > mailbox.byteCapacity>>4 ||
			payloadUnits > (mailbox.byteCapacity>>4)-usedUnits {
			return ErrMailboxFullV2
		}
		next := word + 1<<mailboxProducerShiftV2 + 1<<mailboxMessageShiftV2 +
			payloadUnits<<mailboxByteUnitsShiftV2
		if mailbox.header.ReservationWord.CompareAndSwap(word, next) {
			if mailbox.reserveProcessBytesV2(allocationBytes) {
				return nil
			}
			mailbox.releaseReservationV2(payloadUnits, true)
			return ErrMailboxProcessBudgetV2
		}
	}
}

func (mailbox *MailboxV2) abortCreditsV2(
	payloadUnits uint64,
	allocationBytes uint64,
) {
	mailbox.releaseReservationV2(payloadUnits, true)
	mailbox.releaseProcessBytesV2(allocationBytes)
}

func (mailbox *MailboxV2) releaseProducerV2() {
	for {
		word := mailbox.header.ReservationWord.Load()
		producers, _, _ := decodeMailboxReservationV2(word)
		if producers == 0 {
			panic("MailboxV2 producer count underflow")
		}
		if mailbox.header.ReservationWord.CompareAndSwap(word, word-1<<mailboxProducerShiftV2) {
			return
		}
	}
}

func (mailbox *MailboxV2) releaseReservationV2(payloadUnits uint64, producer bool) {
	for {
		word := mailbox.header.ReservationWord.Load()
		producers, messages, usedUnits := decodeMailboxReservationV2(word)
		if messages == 0 || usedUnits < payloadUnits || (producer && producers == 0) {
			panic("MailboxV2 reservation count underflow")
		}
		delta := uint64(1)<<mailboxMessageShiftV2 |
			payloadUnits<<mailboxByteUnitsShiftV2
		if producer {
			delta |= 1 << mailboxProducerShiftV2
		}
		if mailbox.header.ReservationWord.CompareAndSwap(word, word-delta) {
			return
		}
	}
}

func (mailbox *MailboxV2) reservePositionV2() (uint64, *mailboxCellV2, error) {
	capacity := uint64(mailbox.header.Capacity)
	for {
		position := mailbox.header.EnqueuePosition.Load()
		if position > math.MaxUint64-capacity {
			mailbox.positionExhausted.Store(true)
			mailbox.CloseV2()
			return 0, nil, ErrMailboxPositionExhaustedV2
		}
		cell := &mailbox.cells[position&uint64(mailbox.header.Mask)]
		sequence := cell.Sequence.Load()
		if mailbox.header.EnqueuePosition.Load() != position {
			continue
		}
		if sequence < position {
			runtime.Gosched()
			continue
		}
		if sequence > position {
			return 0, nil, ErrMailboxCorruptV2
		}
		if mailbox.header.EnqueuePosition.CompareAndSwap(position, position+1) {
			return position, cell, nil
		}
	}
}

func (mailbox *MailboxV2) publishV2(
	position uint64,
	cell *mailboxCellV2,
	node *mailboxMessageNodeV2,
) {
	if mailbox == nil || cell == nil || node == nil || cell.Node.Load() != nil ||
		!mailbox.validMessageNodeV2(node) {
		panic("MailboxV2 publication contract is corrupt")
	}
	cell.Node.Store(node)
	cell.Sequence.Store(position + 1)
	mailbox.notifyV2(node.Terminal)
	mailbox.releaseProducerV2()
}

func (mailbox *MailboxV2) notifyV2(terminal bool) {
	slot := mailbox.target.Slot
	word := slot.WaiterWord.Load()
	state, kind, _, ok := DecodeActorWaiterWordV1(word)
	if !ok {
		return
	}
	if kind == ActorWaitMailboxV1 &&
		(state == ActorWaitArmingV1 || state == ActorWaitParkedV1) {
		if slot.NotifyActorWaitV1(word, ActorWaitTargetV1{}) == nil && mailbox.wake != nil {
			mailbox.wake()
		}
		return
	}
	if mailbox.kind == MailboxSystemV2 && terminal &&
		kind != ActorWaitNoneV1 && mailbox.authorizeTerminalCause != nil &&
		mailbox.authorizeTerminalCause(slot.WaitTarget) &&
		(state == ActorWaitArmingV1 || state == ActorWaitParkedV1) {
		if slot.NotifyActorWaitV1(word, slot.WaitTarget) == nil && mailbox.wake != nil {
			mailbox.wake()
		}
		return
	}
	if mailbox.kind == MailboxUserV2 && kind != ActorWaitTaskScopeV1 {
		latchActorPendingV2(slot)
	}
}

func (slot *ActorSlotV1) ParkActorWaitV1(
	expected uint64,
	target ActorWaitTargetV1,
) (uint64, error) {
	if slot == nil || slot.WaiterWord.Load() != expected || slot.WaitTarget != target {
		return 0, fmt.Errorf("ActorSlot wait park authority mismatch")
	}
	state, kind, generation, ok := DecodeActorWaiterWordV1(expected)
	if !ok || state != ActorWaitArmingV1 ||
		!validateActorWaitTargetV1(kind, generation, target) {
		return 0, fmt.Errorf("ActorSlot wait park state is invalid")
	}
	parked, _ := EncodeActorWaiterWordV1(ActorWaitParkedV1, kind, generation)
	if !slot.WaiterWord.CompareAndSwap(expected, parked) {
		return 0, fmt.Errorf("ActorSlot wait park CAS lost")
	}
	return parked, nil
}

func latchActorPendingV2(slot *ActorSlotV1) {
	for {
		word := slot.LifecycleWord.Load()
		state, _, _, ok := DecodeActorLifecycleWordV1(word)
		if !ok || state != ActorLifecycleRunningV1 || word&actorLifecyclePendingMaskV1 != 0 {
			return
		}
		if slot.LifecycleWord.CompareAndSwap(word, word|actorLifecyclePendingMaskV1) {
			return
		}
	}
}

func (mailbox *MailboxV2) ReceiveV2() (MailboxMessageV2, bool) {
	if mailbox == nil {
		return MailboxMessageV2{}, false
	}
	mailbox.consumerMu.Lock()
	defer mailbox.consumerMu.Unlock()
	position := mailbox.header.DequeuePosition.Load()
	cell := &mailbox.cells[position&uint64(mailbox.header.Mask)]
	if cell.Sequence.Load() != position+1 {
		return MailboxMessageV2{}, false
	}
	node := cell.Node.Swap(nil)
	if !mailbox.validMessageNodeV2(node) {
		panic("MailboxV2 published cell has an invalid node")
	}
	cell.Sequence.Store(position + uint64(mailbox.header.Capacity))
	mailbox.header.DequeuePosition.Store(position + 1)
	mailbox.releaseReservationV2(uint64(node.Layout.PayloadUnits16), false)
	mailbox.releaseProcessBytesV2(node.Layout.AllocationBytes)
	message := MailboxMessageV2{Layout: node.Layout, Payload: node.Payload}
	node.Payload = nil
	return message, true
}

func DropMailboxMessageV2(message *MailboxMessageV2) {
	if message == nil {
		return
	}
	zeroMailboxBytesV2(message.Payload)
	*message = MailboxMessageV2{}
}

func (mailbox *MailboxV2) CloseV2() {
	if mailbox == nil {
		return
	}
	for {
		word := mailbox.header.ReservationWord.Load()
		if word&mailboxClosedMaskV2 != 0 ||
			mailbox.header.ReservationWord.CompareAndSwap(word, word|mailboxClosedMaskV2) {
			return
		}
	}
}

func (mailbox *MailboxV2) DrainClosedV2(drop func(*MailboxMessageV2)) error {
	if mailbox == nil || mailbox.header.ReservationWord.Load()&mailboxClosedMaskV2 == 0 {
		return ErrMailboxClosedV2
	}
	for turn := 0; turn < 1_024; turn++ {
		stats := mailbox.StatsV2()
		if stats.ProducerCount != 0 {
			runtime.Gosched()
			continue
		}
		message, ok := mailbox.ReceiveV2()
		if ok {
			if drop != nil {
				drop(&message)
			} else {
				DropMailboxMessageV2(&message)
			}
			continue
		}
		stats = mailbox.StatsV2()
		if stats.MessageCount != 0 || stats.ReservedPayloadBytes != 0 ||
			stats.EnqueuePosition != stats.DequeuePosition {
			return ErrMailboxCorruptV2
		}
		if mailbox.header.Generation == math.MaxUint64 {
			return ErrMailboxPositionExhaustedV2
		}
		mailbox.header.Generation++
		return nil
	}
	return ErrMailboxCorruptV2
}

func (mailbox *MailboxV2) StatsV2() MailboxStatsV2 {
	if mailbox == nil {
		return MailboxStatsV2{}
	}
	word := mailbox.header.ReservationWord.Load()
	producers, messages, units := decodeMailboxReservationV2(word)
	return MailboxStatsV2{
		Capacity:             mailbox.header.Capacity,
		ByteCapacity:         mailbox.byteCapacity,
		ProducerCount:        producers,
		MessageCount:         messages,
		ReservedPayloadBytes: units << 4,
		EnqueuePosition:      mailbox.header.EnqueuePosition.Load(),
		DequeuePosition:      mailbox.header.DequeuePosition.Load(),
		Generation:           mailbox.header.Generation,
		Closed:               word&mailboxClosedMaskV2 != 0,
		PositionExhausted:    mailbox.positionExhausted.Load(),
	}
}

func decodeMailboxReservationV2(word uint64) (uint64, uint64, uint64) {
	return (word & mailboxProducerMaskV2) >> mailboxProducerShiftV2,
		(word & mailboxMessageMaskV2) >> mailboxMessageShiftV2,
		(word & mailboxByteUnitsMaskV2) >> mailboxByteUnitsShiftV2
}

func mailboxAllocationBytesV2(payloadBytes uint64) (uint64, bool) {
	if payloadBytes > MailboxMessageBytesMaxV2 || payloadBytes > math.MaxUint64-15 {
		return 0, false
	}
	rounded := (payloadBytes + 15) &^ uint64(15)
	if rounded > math.MaxUint64-MailboxMessageNodeBytesV2-16 {
		return 0, false
	}
	return MailboxMessageNodeBytesV2 + rounded + 16, true
}

func (mailbox *MailboxV2) reserveProcessBytesV2(bytes uint64) bool {
	usedBytes := &mailboxProcessAllocationBytesV2
	limit := MailboxProcessBytesMaxV2
	if mailbox.kind == MailboxSystemV2 {
		usedBytes = &systemMailboxProcessAllocationBytesV2
		limit = SystemMailboxProcessBytesMaxV2
	}
	for {
		used := usedBytes.Load()
		if used > limit || bytes > limit-used {
			return false
		}
		if usedBytes.CompareAndSwap(used, used+bytes) {
			return true
		}
	}
}

func (mailbox *MailboxV2) releaseProcessBytesV2(bytes uint64) {
	usedBytes := &mailboxProcessAllocationBytesV2
	if mailbox.kind == MailboxSystemV2 {
		usedBytes = &systemMailboxProcessAllocationBytesV2
	}
	for {
		used := usedBytes.Load()
		if used < bytes {
			panic("MailboxV2 process budget underflow")
		}
		if usedBytes.CompareAndSwap(used, used-bytes) {
			return
		}
	}
}

func statusForMailboxErrorV2(err error) SendStatusV1 {
	switch {
	case errors.Is(err, ErrMailboxFullV2):
		return SendStatusMailboxFullV1
	case errors.Is(err, ErrMailboxProcessBudgetV2):
		return SendStatusResourceExhaustedV1
	case errors.Is(err, ErrMailboxClosedV2), errors.Is(err, ErrMailboxPositionExhaustedV2):
		return SendStatusTargetExitedV1
	default:
		return SendStatusRuntimeErrorV1
	}
}

func zeroDigestV2(digest [32]byte) bool {
	return digest == [32]byte{}
}

func mailboxPayloadUnitsV2(payloadBytes uint64) uint64 {
	return (payloadBytes + 15) >> 4
}

func mailboxPayloadPointerV2(payload []byte) uint64 {
	if len(payload) == 0 {
		return 0
	}
	return uint64(uintptr(unsafe.Pointer(unsafe.SliceData(payload))))
}

func zeroMailboxBytesV2(payload []byte) {
	for index := range payload {
		payload[index] = 0
	}
}

func (mailbox *MailboxV2) validMessageNodeV2(node *mailboxMessageNodeV2) bool {
	if mailbox == nil || node == nil || node.Layout.ABIVersion != MailboxMessageNodeABIV2 ||
		node.Layout.StructBytes != MailboxMessageNodeBytesV2 ||
		node.Layout.ReservedZero != 0 || zeroDigestV2(node.Layout.TypeDigest) ||
		zeroDigestV2(node.Layout.OwnershipDescriptorDigest) ||
		node.Layout.PayloadBytes != uint32(len(node.Payload)) ||
		node.Layout.PayloadUnits16 != uint32(mailboxPayloadUnitsV2(uint64(len(node.Payload)))) ||
		node.Layout.PayloadPointer != mailboxPayloadPointerV2(node.Payload) ||
		node.Layout.DestinationGeneration != mailbox.target.Generation ||
		(node.Layout.SenderRefSlot0 == 0) != (node.Layout.SenderGeneration == 0) {
		return false
	}
	allocationBytes, ok := mailboxAllocationBytesV2(uint64(len(node.Payload)))
	if !ok || node.Layout.AllocationBytes != allocationBytes {
		return false
	}
	const allowedFlags = MailboxMessageCopyV2 | MailboxMessageMoveV2 |
		MailboxMessageSystemV2 | MailboxMessageRemoteV2
	flags := node.Layout.Flags
	if flags&^allowedFlags != 0 ||
		(flags&MailboxMessageCopyV2 == 0) == (flags&MailboxMessageMoveV2 == 0) ||
		(flags&MailboxMessageSystemV2 != 0) != (mailbox.kind == MailboxSystemV2) ||
		flags&MailboxMessageRemoteV2 != 0 && flags&MailboxMessageCopyV2 == 0 {
		return false
	}
	return mailbox.kind == MailboxSystemV2 || !node.Terminal
}

func (mailbox *MailboxV2) validateInternalV2() error {
	if mailbox == nil || mailbox.header.Capacity == 0 ||
		mailbox.header.Capacity&(mailbox.header.Capacity-1) != 0 ||
		len(mailbox.cells) != int(mailbox.header.Capacity) ||
		mailbox.header.ReservedZero0 != 0 || mailbox.header.ReservedZero1 != 0 ||
		mailbox.header.Cells == 0 || mailbox.header.Cells !=
		uint64(uintptr(unsafe.Pointer(unsafe.SliceData(mailbox.cells)))) {
		return fmt.Errorf("%w: ring layout", ErrMailboxCorruptV2)
	}
	return nil
}
