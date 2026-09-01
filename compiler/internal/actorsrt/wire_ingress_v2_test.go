package actorsrt

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math"
	"sync"
	"testing"

	"tetra_language/compiler/internal/actorwire"
)

type wireIngressLookupStubV2 struct {
	mu      sync.Mutex
	context WireIngressIdentityContextV2
	err     error
	calls   int
}

func (lookup *wireIngressLookupStubV2) LookupActorWireContextV2() (
	WireIngressIdentityContextV2,
	error,
) {
	lookup.mu.Lock()
	defer lookup.mu.Unlock()
	lookup.calls++
	return lookup.context, lookup.err
}

func (lookup *wireIngressLookupStubV2) Calls() int {
	lookup.mu.Lock()
	defer lookup.mu.Unlock()
	return lookup.calls
}

func TestDecodeWireIngressCommitBeforeAck(t *testing.T) {
	context := wireIngressDecodeContextV2()
	mailbox, target := mustWireIngressMailboxV2(t, context, context.DestinationActors[0])
	lookup := wireIngressLookupV2(context, 5)
	ingress := mustWireIngressV2(t, lookup, mailbox, target, context.DestinationActors[0])

	ackCalls := 0
	ingress.ackReady = func(ack WireIngressAckV2) {
		ackCalls++
		stats := mailbox.StatsV2()
		if stats.MessageCount != 1 || stats.ProducerCount != 0 ||
			ack.ReceiverCommitSequence == 0 {
			t.Fatalf("ACK observed before mailbox commit: ack=%+v stats=%+v", ack, stats)
		}
	}
	record := wireIngressMessageRecordV2(
		t,
		context,
		1,
		actorwire.PrivacyClassSensitiveV1,
		[]byte("accepted"),
	)
	result, err := ingress.DecodeAndCommit(record)
	if err != nil {
		t.Fatalf("DecodeAndCommit returned error: %v", err)
	}
	if !result.Committed || ackCalls != 1 || result.Ack.ReceiverCommitSequence == 0 ||
		result.Ack.Receipt.ReceiverCommitSequence != result.Ack.ReceiverCommitSequence {
		t.Fatalf("commit result = %+v; ACK calls = %d", result, ackCalls)
	}
	decoded, err := actorwire.DecodeDeliveryReceiptV1(result.Ack.ReceiptBytes[:])
	if err != nil || decoded != result.Ack.Receipt {
		t.Fatalf("ACK receipt decode = %+v, %v", decoded, err)
	}

	message, ok := mailbox.ReceiveV2()
	if !ok {
		t.Fatal("mailbox did not return the committed message")
	}
	defer DropMailboxMessageV2(&message)
	if !bytes.Equal(message.Payload, record[actorwire.ActorWireStreamPrefixBytesV1+
		actorwire.ActorWireHeaderBytesV1:]) {
		t.Fatal("mailbox payload is not the complete wire privacy/value composite")
	}
	wantSenderRef := uint64(5)<<32 | uint64(context.SourceActors[0].Slot)
	if message.Layout.Flags != MailboxMessageCopyV2|MailboxMessageRemoteV2 ||
		message.Layout.TypeDigest != context.Schemas[0].SchemaDigest ||
		message.Layout.OwnershipDescriptorDigest != context.Schemas[0].SerializerDigest ||
		message.Layout.SenderRefSlot0 != wantSenderRef ||
		message.Layout.SenderGeneration != context.SourceActors[0].Generation ||
		message.Layout.DestinationGeneration != context.DestinationActors[0].Generation {
		t.Fatalf("remote mailbox layout = %#v", message.Layout)
	}
}

func TestWireIngressMalformedFrameNeverReservesMailbox(t *testing.T) {
	context := wireIngressDecodeContextV2()
	decoderReservationCalls := 0
	context.ReservePayload = func(uint32) error {
		decoderReservationCalls++
		return nil
	}
	mailbox, target := mustWireIngressMailboxV2(t, context, context.DestinationActors[0])
	lookup := wireIngressLookupV2(context, 5)
	ingress := mustWireIngressV2(t, lookup, mailbox, target, context.DestinationActors[0])
	ackCalls := 0
	ingress.ackReady = func(WireIngressAckV2) { ackCalls++ }
	record := wireIngressMessageRecordV2(
		t,
		context,
		1,
		actorwire.PrivacyClassSensitiveV1,
		[]byte("digest failure"),
	)
	record[len(record)-1] ^= 0xff
	if _, err := ingress.DecodeAndCommit(record); !errors.Is(
		err,
		actorwire.ErrActorWirePayloadDigestV1,
	) {
		t.Fatalf("DecodeAndCommit error = %v, want payload digest failure", err)
	}
	stats := mailbox.StatsV2()
	if stats.MessageCount != 0 || stats.ProducerCount != 0 ||
		stats.ReservedPayloadBytes != 0 || ackCalls != 0 || decoderReservationCalls != 0 {
		t.Fatalf(
			"malformed frame mutated mailbox: %+v; ACK=%d decoder-reserve=%d",
			stats,
			ackCalls,
			decoderReservationCalls,
		)
	}
}

func TestWireIngressRejectsPrivacyBeforeMailboxReservation(t *testing.T) {
	context := wireIngressDecodeContextV2()
	remotePolicy := mustWireIngressPrivacyPolicyV2(
		t,
		actorwire.PrivacyClassSensitiveV1,
		actorwire.ActorRemotePurposeIDV1,
	)
	localOnlyPolicy := mustWireIngressPrivacyPolicyV2(
		t,
		actorwire.PrivacyClassSensitiveV1,
		10,
	)
	tests := []struct {
		name   string
		class  actorwire.PrivacyClassV1
		policy WireReceiverPrivacyPolicyV2
	}{
		{"class exceeds actor.remote sink", actorwire.PrivacyClassSecretV1, remotePolicy},
		{"purpose intersection is empty", actorwire.PrivacyClassSensitiveV1, localOnlyPolicy},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mailbox, target := mustWireIngressMailboxV2(
				t,
				context,
				context.DestinationActors[0],
			)
			ingress, err := NewWireIngressV2(
				wireIngressLookupV2(context, 5),
				mailbox,
				target,
				context.DestinationActors[0],
				test.policy,
			)
			if err != nil {
				t.Fatal(err)
			}
			record := wireIngressMessageRecordV2(
				t,
				context,
				1,
				test.class,
				[]byte("private"),
			)
			if _, err := ingress.DecodeAndCommit(record); !errors.Is(
				err,
				ErrWireIngressPrivacyPolicyV2,
			) {
				t.Fatalf("DecodeAndCommit error = %v, want privacy policy failure", err)
			}
			stats := mailbox.StatsV2()
			if stats.MessageCount != 0 || stats.ProducerCount != 0 ||
				stats.ReservedPayloadBytes != 0 {
				t.Fatalf("privacy rejection mutated mailbox: %+v", stats)
			}
		})
	}
}

func TestActorWireMessageMailboxCommitCopiesInputOwnership(t *testing.T) {
	context := wireIngressDecodeContextV2()
	mailbox, target := mustWireIngressMailboxV2(t, context, context.DestinationActors[0])
	ingress := mustWireIngressV2(
		t,
		wireIngressLookupV2(context, 5),
		mailbox,
		target,
		context.DestinationActors[0],
	)
	record := wireIngressMessageRecordV2(
		t,
		context,
		1,
		actorwire.PrivacyClassInternalV1,
		[]byte("owned-value"),
	)
	if _, err := ingress.DecodeAndCommit(record); err != nil {
		t.Fatal(err)
	}
	for index := range record {
		record[index] = 0
	}
	message, ok := mailbox.ReceiveV2()
	if !ok {
		t.Fatal("mailbox did not return the committed message")
	}
	defer DropMailboxMessageV2(&message)
	value := message.Payload[actorwire.RemotePrivacyEnvelopeBytesV1:]
	if string(value) != "owned-value" {
		t.Fatalf("received value = %q", value)
	}
	stats := mailbox.StatsV2()
	if stats.MessageCount != 0 || stats.ReservedPayloadBytes != 0 ||
		stats.ProducerCount != 0 {
		t.Fatalf("mailbox ownership stats = %+v", stats)
	}
}

func TestWireIngressReturnsReceiverPurposeIntersection(t *testing.T) {
	context := wireIngressDecodeContextV2()
	mailbox, target := mustWireIngressMailboxV2(t, context, context.DestinationActors[0])
	ingress := mustWireIngressV2(
		t,
		wireIngressLookupV2(context, 5),
		mailbox,
		target,
		context.DestinationActors[0],
	)
	record := wireIngressMessageRecordV2(
		t,
		context,
		1,
		actorwire.PrivacyClassInternalV1,
		[]byte("intersected"),
		actorwire.ActorRemotePurposeIDV1,
		23,
	)
	result, err := ingress.DecodeAndCommit(record)
	if err != nil {
		t.Fatal(err)
	}
	var want [32]byte
	want[actorwire.ActorRemotePurposeIDV1/8] =
		1 << (actorwire.ActorRemotePurposeIDV1 % 8)
	if result.EffectivePurposeMask != want || result.RemoteEnvelopeDigest == ([32]byte{}) {
		t.Fatalf("privacy result = %+v", result)
	}
	message, ok := mailbox.ReceiveV2()
	if !ok {
		t.Fatal("mailbox did not return the committed message")
	}
	DropMailboxMessageV2(&message)
}

func TestWireIngressRejectsAuthenticatedBindingMismatch(t *testing.T) {
	base := wireIngressDecodeContextV2()
	mailbox, target := mustWireIngressMailboxV2(t, base, base.DestinationActors[0])
	other := actorwire.ActorIdentityV1{Slot: 41, Generation: 31, CreationEpoch: 37}
	context := base
	context.DestinationActors = []actorwire.ActorIdentityV1{other}
	ingress := mustWireIngressV2(
		t,
		wireIngressLookupV2(context, 5),
		mailbox,
		target,
		base.DestinationActors[0],
	)
	record := wireIngressMessageRecordV2(
		t,
		context,
		1,
		actorwire.PrivacyClassPublicV1,
		[]byte("wrong destination"),
	)
	if _, err := ingress.DecodeAndCommit(record); !errors.Is(
		err,
		ErrWireIngressIdentityLookupV2,
	) {
		t.Fatalf("destination mismatch error = %v", err)
	}
	if stats := mailbox.StatsV2(); stats.MessageCount != 0 ||
		stats.ReservedPayloadBytes != 0 {
		t.Fatalf("identity mismatch mutated mailbox: %+v", stats)
	}
}

func TestWireIngressMailboxExactCapsAndCheckedCredits(t *testing.T) {
	context := wireIngressDecodeContextV2()
	mailbox, target := mustWireIngressMailboxV2(t, context, context.DestinationActors[0])
	ingress := mustWireIngressV2(
		t,
		wireIngressLookupV2(context, 5),
		mailbox,
		target,
		context.DestinationActors[0],
	)
	value := make([]byte, actorwire.ActorWireMaxEncodedValueBytesV1)
	record := wireIngressMessageRecordV2(
		t,
		context,
		1,
		actorwire.PrivacyClassPublicV1,
		value,
	)
	if _, err := ingress.DecodeAndCommit(record); err != nil {
		t.Fatalf("maximum wire value returned error: %v", err)
	}
	stats := mailbox.StatsV2()
	if stats.MessageCount != 1 ||
		stats.ReservedPayloadBytes != actorwire.ActorWireMaxPayloadBytesV1 {
		t.Fatalf("maximum wire value stats = %+v", stats)
	}
	message, ok := mailbox.ReceiveV2()
	if !ok || len(message.Payload) != actorwire.ActorWireMaxPayloadBytesV1 ||
		message.Layout.AllocationBytes != MailboxMessageNodeBytesV2+
			actorwire.ActorWireMaxPayloadBytesV1+16 {
		t.Fatalf("maximum wire message = %+v, %t", message.Layout, ok)
	}
	DropMailboxMessageV2(&message)
}

func TestWireIngressCommitFailureRollsBackCanonicalMailboxCredits(t *testing.T) {
	context := wireIngressDecodeContextV2()
	mailbox, target := mustWireIngressMailboxV2(t, context, context.DestinationActors[0])
	ingress := mustWireIngressV2(
		t,
		wireIngressLookupV2(context, 5),
		mailbox,
		target,
		context.DestinationActors[0],
	)
	mailbox.header.EnqueuePosition.Store(
		math.MaxUint64 - uint64(mailbox.header.Capacity) + 1,
	)
	ackCalls := 0
	ingress.ackReady = func(WireIngressAckV2) { ackCalls++ }
	record := wireIngressMessageRecordV2(
		t,
		context,
		1,
		actorwire.PrivacyClassInternalV1,
		[]byte("must-abort"),
	)
	if _, err := ingress.DecodeAndCommit(record); !errors.Is(
		err,
		ErrWireIngressMailboxClosedV2,
	) {
		t.Fatalf("DecodeAndCommit error = %v, want closed mailbox", err)
	}
	stats := mailbox.StatsV2()
	if stats.ProducerCount != 0 || stats.MessageCount != 0 ||
		stats.ReservedPayloadBytes != 0 || !stats.Closed || ackCalls != 0 {
		t.Fatalf("failed commit mailbox stats = %+v; ACK calls = %d", stats, ackCalls)
	}
}

func TestWireIngressReceiverCommitSequenceIsProcessGlobal(t *testing.T) {
	context := wireIngressDecodeContextV2()
	firstMailbox, firstTarget := mustWireIngressMailboxV2(
		t,
		context,
		context.DestinationActors[0],
	)
	secondMailbox, secondTarget := mustWireIngressMailboxV2(
		t,
		context,
		context.DestinationActors[0],
	)
	newIngress := func(mailbox *MailboxV2, target MailboxTargetV2) *WireIngressV2 {
		return mustWireIngressV2(
			t,
			wireIngressLookupV2(context, 5),
			mailbox,
			target,
			context.DestinationActors[0],
		)
	}
	first := newIngress(firstMailbox, firstTarget)
	second := newIngress(secondMailbox, secondTarget)
	firstResult, err := first.DecodeAndCommit(wireIngressMessageRecordV2(
		t,
		context,
		1,
		actorwire.PrivacyClassPublicV1,
		[]byte("first"),
	))
	if err != nil {
		t.Fatal(err)
	}
	secondResult, err := second.DecodeAndCommit(wireIngressMessageRecordV2(
		t,
		context,
		2,
		actorwire.PrivacyClassPublicV1,
		[]byte("second"),
	))
	if err != nil {
		t.Fatal(err)
	}
	if secondResult.Ack.ReceiverCommitSequence <= firstResult.Ack.ReceiverCommitSequence {
		t.Fatalf(
			"process commit sequences = %d then %d",
			firstResult.Ack.ReceiverCommitSequence,
			secondResult.Ack.ReceiverCommitSequence,
		)
	}
}

func TestWireIngressConcurrentCommitConservesCanonicalCredits(t *testing.T) {
	context := wireIngressDecodeContextV2()
	mailbox, target := mustWireIngressMailboxV2(t, context, context.DestinationActors[0])
	lookup := wireIngressLookupV2(context, 5)
	ingress := mustWireIngressV2(t, lookup, mailbox, target, context.DestinationActors[0])
	records := make([][]byte, 64)
	for index := range records {
		records[index] = wireIngressMessageRecordV2(
			t,
			context,
			uint64(index+1),
			actorwire.PrivacyClassPublicV1,
			[]byte("parallel"),
		)
	}
	var wait sync.WaitGroup
	errorsFound := make(chan error, len(records))
	for _, record := range records {
		wait.Add(1)
		go func(record []byte) {
			defer wait.Done()
			_, err := ingress.DecodeAndCommit(record)
			errorsFound <- err
		}(record)
	}
	wait.Wait()
	close(errorsFound)
	for err := range errorsFound {
		if err != nil {
			t.Fatalf("concurrent DecodeAndCommit: %v", err)
		}
	}
	stats := mailbox.StatsV2()
	if stats.MessageCount != 64 || stats.ProducerCount != 0 ||
		stats.ReservedPayloadBytes != 64*96 || lookup.Calls() != 64 {
		t.Fatalf("concurrent mailbox stats = %+v; lookups = %d", stats, lookup.Calls())
	}
	for range records {
		message, ok := mailbox.ReceiveV2()
		if !ok {
			t.Fatal("concurrent mailbox lost a message")
		}
		DropMailboxMessageV2(&message)
	}
}

func wireIngressLookupV2(
	context actorwire.DecodeContextV1,
	routeIndex uint32,
) *wireIngressLookupStubV2 {
	return &wireIngressLookupStubV2{context: WireIngressIdentityContextV2{
		DecodeContext:    context,
		SourceRouteIndex: routeIndex,
	}}
}

func mustWireIngressV2(
	t *testing.T,
	lookup WireIngressIdentityLookupV2,
	mailbox *MailboxV2,
	target MailboxTargetV2,
	destination actorwire.ActorIdentityV1,
) *WireIngressV2 {
	t.Helper()
	policy := mustWireIngressPrivacyPolicyV2(
		t,
		actorwire.PrivacyClassSensitiveV1,
		actorwire.ActorRemotePurposeIDV1,
	)
	ingress, err := NewWireIngressV2(lookup, mailbox, target, destination, policy)
	if err != nil {
		t.Fatal(err)
	}
	return ingress
}

func mustWireIngressMailboxV2(
	t *testing.T,
	context actorwire.DecodeContextV1,
	destination actorwire.ActorIdentityV1,
) (*MailboxV2, MailboxTargetV2) {
	t.Helper()
	slot := &ActorSlotV1{
		Generation:         destination.Generation,
		MemoryDomainHandle: 0x3003,
		AllocatorAuthority: 0x4004,
	}
	lifecycle, err := EncodeActorLifecycleWordV1(ActorLifecycleRunningV1, 1<<9, 1)
	if err != nil {
		t.Fatal(err)
	}
	slot.LifecycleWord.Store(lifecycle)
	idle, err := EncodeActorWaiterWordV1(ActorWaitIdleV1, ActorWaitNoneV1, 1)
	if err != nil {
		t.Fatal(err)
	}
	slot.WaiterWord.Store(idle)
	target := MailboxTargetV2{
		Slot:               slot,
		Generation:         slot.Generation,
		MemoryDomainHandle: slot.MemoryDomainHandle,
		AllocatorAuthority: slot.AllocatorAuthority,
	}
	mailbox, err := NewMailboxV2(MailboxConfigV2{
		Kind:           MailboxUserV2,
		Target:         target,
		RegistryDigest: context.SendableRegistryDigest,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		mailbox.CloseV2()
		_ = mailbox.DrainClosedV2(nil)
	})
	return mailbox, target
}

func mustWireIngressPrivacyPolicyV2(
	t *testing.T,
	maxClass actorwire.PrivacyClassV1,
	purposeIDs ...uint8,
) WireReceiverPrivacyPolicyV2 {
	t.Helper()
	policy, err := NewWireReceiverPrivacyPolicyV2(maxClass, purposeIDs...)
	if err != nil {
		t.Fatal(err)
	}
	return policy
}

func wireIngressDecodeContextV2() actorwire.DecodeContextV1 {
	clusterDigest := sha256.Sum256([]byte("wire-ingress-cluster"))
	registryDigest := sha256.Sum256([]byte("wire-ingress-sendable-registry"))
	schemaDigest := sha256.Sum256([]byte("wire-ingress-message-schema"))
	serializerDigest := sha256.Sum256([]byte("wire-ingress-message-serializer"))
	var clusterID [16]byte
	copy(clusterID[:], clusterDigest[:16])
	return actorwire.DecodeContextV1{
		ClusterIDDigest:            clusterID,
		SendableRegistryDigest:     registryDigest,
		AuthenticatedPeerNodeID:    7,
		AuthenticatedPeerNodeEpoch: 11,
		LocalNodeID:                9,
		LocalNodeEpoch:             13,
		SourceActors: []actorwire.ActorIdentityV1{
			{Slot: 31, Generation: 17, CreationEpoch: 19},
		},
		DestinationActors: []actorwire.ActorIdentityV1{
			{Slot: 37, Generation: 23, CreationEpoch: 29},
		},
		Schemas: []actorwire.SendableSchemaV1{
			{
				SchemaDigest:     schemaDigest,
				SerializerDigest: serializerDigest,
				RemoteCopySafe:   true,
			},
		},
	}
}

func wireIngressMessageRecordV2(
	t *testing.T,
	context actorwire.DecodeContextV1,
	sequence uint64,
	privacyClass actorwire.PrivacyClassV1,
	value []byte,
	purposeIDs ...uint8,
) []byte {
	t.Helper()
	var privacy actorwire.RemotePrivacyEnvelopeV1
	privacy.Version = 1
	privacy.Class = privacyClass
	privacy.PurposeRegistryVersion = 1
	if len(purposeIDs) == 0 {
		purposeIDs = []uint8{actorwire.ActorRemotePurposeIDV1}
	}
	for _, purposeID := range purposeIDs {
		privacy.PurposeMask[purposeID/8] |= 1 << (purposeID % 8)
	}
	privacy.ProvenanceDigest = sha256.Sum256([]byte("wire-ingress-provenance"))
	payload := make([]byte, actorwire.RemotePrivacyEnvelopeBytesV1+len(value))
	if err := actorwire.EncodeRemotePrivacyEnvelopeV1(
		privacy,
		payload[:actorwire.RemotePrivacyEnvelopeBytesV1],
	); err != nil {
		t.Fatal(err)
	}
	copy(payload[actorwire.RemotePrivacyEnvelopeBytesV1:], value)

	var messageID [16]byte
	binary.BigEndian.PutUint64(messageID[:8], context.AuthenticatedPeerNodeEpoch)
	binary.BigEndian.PutUint64(messageID[8:], sequence)
	header := actorwire.ActorWireHeaderV1{
		FrameType:                  actorwire.FrameTypeMessageV1,
		ClusterIDDigest:            context.ClusterIDDigest,
		SchemaPrefix:               actorwire.SchemaPrefixV1(context.Schemas[0].SchemaDigest),
		SchemaRegistryDigest:       context.SendableRegistryDigest,
		SourceNodeID:               context.AuthenticatedPeerNodeID,
		DestinationNodeID:          context.LocalNodeID,
		SourceNodeEpoch:            context.AuthenticatedPeerNodeEpoch,
		DestinationNodeEpoch:       context.LocalNodeEpoch,
		SourceActorSlot:            context.SourceActors[0].Slot,
		DestinationActorSlot:       context.DestinationActors[0].Slot,
		SourceActorGeneration:      context.SourceActors[0].Generation,
		DestinationActorGeneration: context.DestinationActors[0].Generation,
		StreamEpoch:                41,
		Sequence:                   sequence,
		MessageID:                  messageID,
		Attempt:                    1,
		SourceCreationEpoch:        context.SourceActors[0].CreationEpoch,
	}
	record, err := actorwire.EncodeFrameV1(header, payload, context)
	if err != nil {
		t.Fatalf("EncodeFrameV1 returned error: %v", err)
	}
	return record
}
