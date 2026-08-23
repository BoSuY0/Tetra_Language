package actorsrt

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"sync/atomic"

	"tetra_language/compiler/internal/actorwire"
)

const (
	WireIngressUserMailboxCapacityV2      uint32 = 256
	WireIngressUserMailboxBytesPerActorV2 uint64 = 262_144
	WireIngressUserMailboxBytesMaxV2      uint64 = 268_435_456
	WireIngressMessageNodeBytesV2         uint64 = 128

	wireIngressPurposeCountV2 = 24
)

var (
	ErrWireIngressV2               = errors.New("Actor wire ingress v2")
	ErrWireIngressIdentityLookupV2 = fmt.Errorf(
		"%w: authenticated identity lookup",
		ErrWireIngressV2,
	)
	ErrWireIngressPrivacyPolicyV2 = fmt.Errorf(
		"%w: receiver privacy policy",
		ErrWireIngressV2,
	)
	ErrWireIngressFrameTypeV2     = fmt.Errorf("%w: frame is not MESSAGE", ErrWireIngressV2)
	ErrWireIngressMailboxConfigV2 = fmt.Errorf(
		"%w: mailbox configuration",
		ErrWireIngressV2,
	)
	ErrWireIngressMailboxFullV2    = fmt.Errorf("%w: mailbox full", ErrWireIngressV2)
	ErrWireIngressMailboxClosedV2  = fmt.Errorf("%w: mailbox closed", ErrWireIngressV2)
	ErrWireIngressReservationV2    = fmt.Errorf("%w: mailbox reservation", ErrWireIngressV2)
	ErrWireIngressCommitSequenceV2 = fmt.Errorf(
		"%w: receiver commit sequence exhausted",
		ErrWireIngressV2,
	)
)

var wireIngressReceiverCommitSequenceV2 atomic.Uint64

var wireIngressUserMailboxBudgetV2 = wireIngressMailboxBudgetV2{
	capacityBytes: WireIngressUserMailboxBytesMaxV2,
}

// WireIngressIdentityLookupV2 supplies a context bound to the authenticated
// transport peer and the current local Actor and Sendable registries.
type WireIngressIdentityLookupV2 interface {
	LookupActorWireContextV2() (actorwire.DecodeContextV1, error)
}

type WireReceiverPrivacyPolicyV2 struct {
	maxClass        actorwire.PrivacyClassV1
	allowedPurposes [32]byte
}

func NewWireReceiverPrivacyPolicyV2(
	maxClass actorwire.PrivacyClassV1,
	purposeIDs ...uint8,
) (WireReceiverPrivacyPolicyV2, error) {
	if maxClass > actorwire.PrivacyClassSensitiveV1 || len(purposeIDs) == 0 {
		return WireReceiverPrivacyPolicyV2{}, ErrWireIngressPrivacyPolicyV2
	}
	policy := WireReceiverPrivacyPolicyV2{maxClass: maxClass}
	for _, purposeID := range purposeIDs {
		if purposeID >= wireIngressPurposeCountV2 {
			return WireReceiverPrivacyPolicyV2{}, ErrWireIngressPrivacyPolicyV2
		}
		policy.allowedPurposes[purposeID/8] |= 1 << (purposeID % 8)
	}
	return policy, nil
}

func (policy WireReceiverPrivacyPolicyV2) intersect(
	envelope actorwire.RemotePrivacyEnvelopeV1,
) ([32]byte, bool) {
	if envelope.Class > policy.maxClass {
		return [32]byte{}, false
	}
	var effective [32]byte
	for index := range policy.allowedPurposes {
		effective[index] = envelope.PurposeMask[index] & policy.allowedPurposes[index]
	}
	return effective, effective != ([32]byte{})
}

type WireIngressMessageV2 struct {
	Header                 actorwire.ActorWireHeaderV1
	Schema                 actorwire.SendableSchemaV1
	Privacy                actorwire.RemotePrivacyEnvelopeV1
	EffectivePurposeMask   [32]byte
	RemoteEnvelopeDigest   [32]byte
	Value                  []byte
	AllocationBytes        uint64
	ReceiverCommitSequence uint64
}

type WireIngressMailboxStatsV2 struct {
	CapacityMessages    uint32
	CapacityBytes       uint64
	QueuedMessages      uint32
	QueuedBytes         uint64
	ReservedMessages    uint32
	ReservedBytes       uint64
	CommittedMessages   uint64
	TransferredMessages uint64
	AbortedReservations uint64
	LastCommitSequence  uint64
	Closed              bool
}

type WireIngressMailboxV2 struct {
	mu sync.Mutex

	capacityMessages uint32
	capacityBytes    uint64
	messages         []WireIngressMessageV2
	queuedBytes      uint64
	reservedMessages uint32
	reservedBytes    uint64

	committedMessages   uint64
	transferredMessages uint64
	abortedReservations uint64
	lastCommitSequence  uint64
	closed              bool
}

type wireIngressMailboxBudgetV2 struct {
	mu            sync.Mutex
	capacityBytes uint64
	usedBytes     uint64
}

func (budget *wireIngressMailboxBudgetV2) reserve(bytes uint64) bool {
	if budget == nil || bytes == 0 {
		return false
	}
	budget.mu.Lock()
	defer budget.mu.Unlock()
	if budget.usedBytes > budget.capacityBytes || bytes > budget.capacityBytes-budget.usedBytes {
		return false
	}
	budget.usedBytes += bytes
	return true
}

func (budget *wireIngressMailboxBudgetV2) release(bytes uint64) {
	if budget == nil || bytes == 0 {
		return
	}
	budget.mu.Lock()
	defer budget.mu.Unlock()
	if bytes > budget.usedBytes {
		panic("Actor wire ingress mailbox budget underflow")
	}
	budget.usedBytes -= bytes
}

type wireIngressReservationV2 struct {
	mailbox         *WireIngressMailboxV2
	valueBytes      uint32
	allocationBytes uint64
	state           uint8
}

const (
	wireIngressReservationActiveV2 uint8 = iota + 1
	wireIngressReservationCommittedV2
	wireIngressReservationAbortedV2
)

func NewWireIngressMailboxV2(
	capacityMessages uint32,
	capacityBytes uint64,
) (*WireIngressMailboxV2, error) {
	if capacityMessages == 0 || capacityMessages > WireIngressUserMailboxCapacityV2 ||
		capacityBytes < WireIngressMessageNodeBytesV2 ||
		capacityBytes > WireIngressUserMailboxBytesPerActorV2 {
		return nil, ErrWireIngressMailboxConfigV2
	}
	return &WireIngressMailboxV2{
		capacityMessages: capacityMessages,
		capacityBytes:    capacityBytes,
		messages:         make([]WireIngressMessageV2, 0, capacityMessages),
	}, nil
}

func (mailbox *WireIngressMailboxV2) reserve(
	valueBytes uint32,
) (*wireIngressReservationV2, error) {
	if mailbox == nil || valueBytes == 0 ||
		valueBytes > actorwire.ActorWireMaxEncodedValueBytesV1 {
		return nil, ErrWireIngressReservationV2
	}
	allocationBytes := WireIngressMessageNodeBytesV2 +
		((uint64(valueBytes) + 15) &^ uint64(15))

	mailbox.mu.Lock()
	defer mailbox.mu.Unlock()
	if mailbox.closed {
		return nil, ErrWireIngressMailboxClosedV2
	}
	usedMessages := uint64(len(mailbox.messages)) + uint64(mailbox.reservedMessages)
	usedBytes := mailbox.queuedBytes + mailbox.reservedBytes
	if usedMessages >= uint64(mailbox.capacityMessages) ||
		usedBytes > mailbox.capacityBytes ||
		allocationBytes > mailbox.capacityBytes-usedBytes {
		return nil, ErrWireIngressMailboxFullV2
	}
	if !wireIngressUserMailboxBudgetV2.reserve(allocationBytes) {
		return nil, ErrWireIngressMailboxFullV2
	}
	mailbox.reservedMessages++
	mailbox.reservedBytes += allocationBytes
	return &wireIngressReservationV2{
		mailbox:         mailbox,
		valueBytes:      valueBytes,
		allocationBytes: allocationBytes,
		state:           wireIngressReservationActiveV2,
	}, nil
}

func (mailbox *WireIngressMailboxV2) commit(
	reservation *wireIngressReservationV2,
	message WireIngressMessageV2,
) (uint64, error) {
	if mailbox == nil || reservation == nil || reservation.mailbox != mailbox {
		return 0, ErrWireIngressReservationV2
	}
	mailbox.mu.Lock()
	defer mailbox.mu.Unlock()
	if reservation.state != wireIngressReservationActiveV2 {
		return 0, ErrWireIngressReservationV2
	}
	if mailbox.closed {
		return 0, ErrWireIngressMailboxClosedV2
	}
	if uint32(len(message.Value)) != reservation.valueBytes {
		return 0, ErrWireIngressReservationV2
	}

	ownedValue := make([]byte, len(message.Value))
	copy(ownedValue, message.Value)
	commitSequence, err := nextWireIngressReceiverCommitSequenceV2()
	if err != nil {
		for index := range ownedValue {
			ownedValue[index] = 0
		}
		return 0, err
	}
	mailbox.reservedMessages--
	mailbox.reservedBytes -= reservation.allocationBytes
	mailbox.queuedBytes += reservation.allocationBytes
	mailbox.lastCommitSequence = commitSequence
	message.Value = ownedValue
	message.AllocationBytes = reservation.allocationBytes
	message.ReceiverCommitSequence = commitSequence
	mailbox.messages = append(mailbox.messages, message)
	mailbox.committedMessages++
	reservation.state = wireIngressReservationCommittedV2
	return commitSequence, nil
}

func nextWireIngressReceiverCommitSequenceV2() (uint64, error) {
	for {
		current := wireIngressReceiverCommitSequenceV2.Load()
		if current == math.MaxUint64 {
			return 0, ErrWireIngressCommitSequenceV2
		}
		if wireIngressReceiverCommitSequenceV2.CompareAndSwap(current, current+1) {
			return current + 1, nil
		}
	}
}

func (mailbox *WireIngressMailboxV2) abort(
	reservation *wireIngressReservationV2,
) {
	if mailbox == nil || reservation == nil || reservation.mailbox != mailbox {
		return
	}
	mailbox.mu.Lock()
	defer mailbox.mu.Unlock()
	if reservation.state != wireIngressReservationActiveV2 {
		return
	}
	mailbox.reservedMessages--
	mailbox.reservedBytes -= reservation.allocationBytes
	mailbox.abortedReservations++
	reservation.state = wireIngressReservationAbortedV2
	wireIngressUserMailboxBudgetV2.release(reservation.allocationBytes)
}

func (mailbox *WireIngressMailboxV2) Receive() (WireIngressMessageV2, bool) {
	if mailbox == nil {
		return WireIngressMessageV2{}, false
	}
	mailbox.mu.Lock()
	defer mailbox.mu.Unlock()
	if len(mailbox.messages) == 0 {
		return WireIngressMessageV2{}, false
	}
	message := mailbox.messages[0]
	copy(mailbox.messages, mailbox.messages[1:])
	mailbox.messages[len(mailbox.messages)-1] = WireIngressMessageV2{}
	mailbox.messages = mailbox.messages[:len(mailbox.messages)-1]
	mailbox.queuedBytes -= message.AllocationBytes
	mailbox.transferredMessages++
	wireIngressUserMailboxBudgetV2.release(message.AllocationBytes)
	return message, true
}

func (mailbox *WireIngressMailboxV2) Close() {
	if mailbox == nil {
		return
	}
	mailbox.mu.Lock()
	defer mailbox.mu.Unlock()
	if mailbox.closed {
		return
	}
	mailbox.closed = true
	queuedBytes := mailbox.queuedBytes
	for index := range mailbox.messages {
		for byteIndex := range mailbox.messages[index].Value {
			mailbox.messages[index].Value[byteIndex] = 0
		}
		mailbox.messages[index] = WireIngressMessageV2{}
	}
	mailbox.messages = nil
	mailbox.queuedBytes = 0
	wireIngressUserMailboxBudgetV2.release(queuedBytes)
}

func (mailbox *WireIngressMailboxV2) Stats() WireIngressMailboxStatsV2 {
	if mailbox == nil {
		return WireIngressMailboxStatsV2{}
	}
	mailbox.mu.Lock()
	defer mailbox.mu.Unlock()
	return WireIngressMailboxStatsV2{
		CapacityMessages:    mailbox.capacityMessages,
		CapacityBytes:       mailbox.capacityBytes,
		QueuedMessages:      uint32(len(mailbox.messages)),
		QueuedBytes:         mailbox.queuedBytes,
		ReservedMessages:    mailbox.reservedMessages,
		ReservedBytes:       mailbox.reservedBytes,
		CommittedMessages:   mailbox.committedMessages,
		TransferredMessages: mailbox.transferredMessages,
		AbortedReservations: mailbox.abortedReservations,
		LastCommitSequence:  mailbox.lastCommitSequence,
		Closed:              mailbox.closed,
	}
}

type WireIngressAckV2 struct {
	Receipt                actorwire.DeliveryReceiptV1
	ReceiptBytes           [actorwire.DeliveryReceiptBytesV1]byte
	ReceiverCommitSequence uint64
}

type WireIngressResultV2 struct {
	Committed bool
	Ack       WireIngressAckV2
}

type WireIngressV2 struct {
	identityLookup WireIngressIdentityLookupV2
	mailbox        *WireIngressMailboxV2
	privacyPolicy  WireReceiverPrivacyPolicyV2

	ackReady     func(WireIngressAckV2)
	beforeCommit func()
}

func NewWireIngressV2(
	identityLookup WireIngressIdentityLookupV2,
	mailbox *WireIngressMailboxV2,
	privacyPolicy WireReceiverPrivacyPolicyV2,
) (*WireIngressV2, error) {
	if identityLookup == nil || mailbox == nil ||
		privacyPolicy.allowedPurposes == ([32]byte{}) {
		return nil, ErrWireIngressV2
	}
	return &WireIngressV2{
		identityLookup: identityLookup,
		mailbox:        mailbox,
		privacyPolicy:  privacyPolicy,
	}, nil
}

func (ingress *WireIngressV2) DecodeAndCommit(
	record []byte,
) (WireIngressResultV2, error) {
	if ingress == nil || ingress.identityLookup == nil || ingress.mailbox == nil {
		return WireIngressResultV2{}, ErrWireIngressV2
	}
	context, err := ingress.identityLookup.LookupActorWireContextV2()
	if err != nil {
		return WireIngressResultV2{}, fmt.Errorf(
			"%w: %w",
			ErrWireIngressIdentityLookupV2,
			err,
		)
	}
	// The generated decoder must not reserve from an attacker-controlled length.
	// Ingress reserves only after frame, identity, schema and privacy checks pass.
	context.ReservePayload = nil
	view, err := actorwire.DecodeFrameV1(record, context)
	if err != nil {
		return WireIngressResultV2{}, err
	}
	if view.Header.FrameType != actorwire.FrameTypeMessageV1 {
		return WireIngressResultV2{}, ErrWireIngressFrameTypeV2
	}
	privacy, err := actorwire.DecodeRemotePrivacyEnvelopeV1(
		view.Payload[:actorwire.RemotePrivacyEnvelopeBytesV1],
	)
	if err != nil {
		return WireIngressResultV2{}, err
	}
	effectivePurposeMask, allowed := ingress.privacyPolicy.intersect(privacy)
	if !allowed {
		return WireIngressResultV2{}, ErrWireIngressPrivacyPolicyV2
	}
	value := view.Payload[actorwire.RemotePrivacyEnvelopeBytesV1:]
	reservation, err := ingress.mailbox.reserve(uint32(len(value)))
	if err != nil {
		return WireIngressResultV2{}, err
	}
	committed := false
	defer func() {
		if !committed {
			ingress.mailbox.abort(reservation)
		}
	}()
	if ingress.beforeCommit != nil {
		ingress.beforeCommit()
	}
	commitSequence, err := ingress.mailbox.commit(reservation, WireIngressMessageV2{
		Header:               view.Header,
		Schema:               view.Schema,
		Privacy:              privacy,
		EffectivePurposeMask: effectivePurposeMask,
		RemoteEnvelopeDigest: actorwire.RemotePrivacyEnvelopeDigestV1(
			view.Payload[:actorwire.RemotePrivacyEnvelopeBytesV1],
		),
		Value: value,
	})
	if err != nil {
		return WireIngressResultV2{}, err
	}
	committed = true

	receipt := actorwire.DeliveryReceiptV1{
		MessageID:              view.Header.MessageID,
		StreamEpoch:            view.Header.StreamEpoch,
		Sequence:               view.Header.Sequence,
		StatusCode:             uint32(actorwire.WireStatusOKV1),
		ReceiverCommitSequence: commitSequence,
	}
	ack := WireIngressAckV2{
		Receipt:                receipt,
		ReceiverCommitSequence: commitSequence,
	}
	if err := actorwire.EncodeDeliveryReceiptV1(receipt, ack.ReceiptBytes[:]); err != nil {
		return WireIngressResultV2{Committed: true}, fmt.Errorf(
			"%w: encode committed ACK: %v",
			ErrWireIngressV2,
			err,
		)
	}
	if ingress.ackReady != nil {
		ingress.ackReady(ack)
	}
	return WireIngressResultV2{Committed: true, Ack: ack}, nil
}
