package actorsrt

import (
	"errors"
	"fmt"
	"math"
	"sync/atomic"

	"tetra_language/compiler/internal/actorwire"
)

const (
	wireIngressPurposeCountV2   = 24
	wireIngressRemoteRouteMaxV2 = 131_071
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
	ErrWireIngressMailboxCommitV2  = fmt.Errorf("%w: mailbox commit", ErrWireIngressV2)
	ErrWireIngressCommitSequenceV2 = fmt.Errorf(
		"%w: receiver commit sequence exhausted",
		ErrWireIngressV2,
	)
)

var wireIngressReceiverCommitSequenceV2 atomic.Uint64

// WireIngressIdentityContextV2 binds the generated decoder context to the
// immutable local route for the authenticated transport peer.
type WireIngressIdentityContextV2 struct {
	DecodeContext    actorwire.DecodeContextV1
	SourceRouteIndex uint32
}

// WireIngressIdentityLookupV2 supplies current identities and registries for
// one authenticated transport peer. The wire record cannot select this data.
type WireIngressIdentityLookupV2 interface {
	LookupActorWireContextV2() (WireIngressIdentityContextV2, error)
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

type WireIngressAckV2 struct {
	Receipt                actorwire.DeliveryReceiptV1
	ReceiptBytes           [actorwire.DeliveryReceiptBytesV1]byte
	ReceiverCommitSequence uint64
}

type WireIngressResultV2 struct {
	Committed            bool
	Ack                  WireIngressAckV2
	EffectivePurposeMask [32]byte
	RemoteEnvelopeDigest [32]byte
}

type WireIngressV2 struct {
	identityLookup WireIngressIdentityLookupV2
	mailbox        *MailboxV2
	mailboxTarget  MailboxTargetV2
	destination    actorwire.ActorIdentityV1
	privacyPolicy  WireReceiverPrivacyPolicyV2

	ackReady func(WireIngressAckV2)
}

func NewWireIngressV2(
	identityLookup WireIngressIdentityLookupV2,
	mailbox *MailboxV2,
	mailboxTarget MailboxTargetV2,
	destination actorwire.ActorIdentityV1,
	privacyPolicy WireReceiverPrivacyPolicyV2,
) (*WireIngressV2, error) {
	if identityLookup == nil || mailbox == nil ||
		privacyPolicy.allowedPurposes == ([32]byte{}) ||
		privacyPolicy.maxClass > actorwire.PrivacyClassSensitiveV1 ||
		destination.Slot == 0 || destination.Slot > actorwire.ActorWireMaxActorSlotV1 ||
		destination.Generation == 0 || mailboxTarget != mailbox.target ||
		mailboxTarget.Generation != destination.Generation ||
		mailboxTarget.Slot == nil || mailboxTarget.Slot.Generation != destination.Generation {
		return nil, ErrWireIngressMailboxConfigV2
	}
	return &WireIngressV2{
		identityLookup: identityLookup,
		mailbox:        mailbox,
		mailboxTarget:  mailboxTarget,
		destination:    destination,
		privacyPolicy:  privacyPolicy,
	}, nil
}

func (ingress *WireIngressV2) DecodeAndCommit(
	record []byte,
) (WireIngressResultV2, error) {
	if ingress == nil || ingress.identityLookup == nil || ingress.mailbox == nil {
		return WireIngressResultV2{}, ErrWireIngressV2
	}
	identity, err := ingress.identityLookup.LookupActorWireContextV2()
	if err != nil {
		return WireIngressResultV2{}, fmt.Errorf(
			"%w: %w",
			ErrWireIngressIdentityLookupV2,
			err,
		)
	}
	if identity.SourceRouteIndex == 0 ||
		identity.SourceRouteIndex > wireIngressRemoteRouteMaxV2 ||
		identity.DecodeContext.SendableRegistryDigest != ingress.mailbox.registryDigest {
		return WireIngressResultV2{}, ErrWireIngressIdentityLookupV2
	}

	// The generated decoder validates the complete record before the canonical
	// mailbox sees a payload length or can reserve credit.
	context := identity.DecodeContext
	context.ReservePayload = nil
	view, err := actorwire.DecodeFrameV1(record, context)
	if err != nil {
		return WireIngressResultV2{}, err
	}
	if view.Header.FrameType != actorwire.FrameTypeMessageV1 {
		return WireIngressResultV2{}, ErrWireIngressFrameTypeV2
	}
	if view.Header.DestinationActorSlot != ingress.destination.Slot ||
		view.Header.DestinationActorGeneration != ingress.destination.Generation {
		return WireIngressResultV2{}, ErrWireIngressIdentityLookupV2
	}
	wantMailboxKind := MailboxUserV2
	if view.Schema.RuntimeSystem {
		wantMailboxKind = MailboxSystemV2
	}
	if ingress.mailbox.kind != wantMailboxKind {
		return WireIngressResultV2{}, ErrWireIngressMailboxConfigV2
	}

	envelopeBytes := view.Payload[:actorwire.RemotePrivacyEnvelopeBytesV1]
	privacy, err := actorwire.DecodeRemotePrivacyEnvelopeV1(envelopeBytes)
	if err != nil {
		return WireIngressResultV2{}, err
	}
	effectivePurposeMask, allowed := ingress.privacyPolicy.intersect(privacy)
	if !allowed {
		return WireIngressResultV2{}, ErrWireIngressPrivacyPolicyV2
	}
	remoteEnvelopeDigest := actorwire.RemotePrivacyEnvelopeDigestV1(envelopeBytes)

	// Reserve a unique nonzero receipt sequence before publication. A failed
	// mailbox send can leave a harmless gap, but it cannot publish without a
	// sequence that is available for its post-commit ACK.
	commitSequence, err := nextWireIngressReceiverCommitSequenceV2()
	if err != nil {
		return WireIngressResultV2{}, err
	}
	descriptor := MailboxDescriptorV2{
		RegistryDigest:            context.SendableRegistryDigest,
		TypeDigest:                view.Schema.SchemaDigest,
		OwnershipDescriptorDigest: view.Schema.SerializerDigest,
		SenderRefSlot0: uint64(identity.SourceRouteIndex)<<32 |
			uint64(view.Header.SourceActorSlot),
		SenderGeneration: view.Header.SourceActorGeneration,
		TransferMode:     MailboxTransferCopyV2,
		Remote:           true,
	}
	status := ingress.mailbox.SendCopyV2(ingress.mailboxTarget, descriptor, view.Payload)
	if status != SendStatusSentV1 {
		return WireIngressResultV2{}, wireIngressMailboxStatusErrorV2(status)
	}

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
		return WireIngressResultV2{
			Committed:            true,
			EffectivePurposeMask: effectivePurposeMask,
			RemoteEnvelopeDigest: remoteEnvelopeDigest,
		}, fmt.Errorf("%w: encode committed ACK: %v", ErrWireIngressV2, err)
	}
	if ingress.ackReady != nil {
		ingress.ackReady(ack)
	}
	return WireIngressResultV2{
		Committed:            true,
		Ack:                  ack,
		EffectivePurposeMask: effectivePurposeMask,
		RemoteEnvelopeDigest: remoteEnvelopeDigest,
	}, nil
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

func wireIngressMailboxStatusErrorV2(status SendStatusV1) error {
	switch status {
	case SendStatusMailboxFullV1, SendStatusResourceExhaustedV1:
		return fmt.Errorf("%w: status %d", ErrWireIngressMailboxFullV2, status)
	case SendStatusTargetExitedV1, SendStatusShutdownV1:
		return fmt.Errorf("%w: status %d", ErrWireIngressMailboxClosedV2, status)
	default:
		return fmt.Errorf("%w: status %d", ErrWireIngressMailboxCommitV2, status)
	}
}
