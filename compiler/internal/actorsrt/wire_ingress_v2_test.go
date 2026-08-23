package actorsrt

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"sync"
	"testing"

	"tetra_language/compiler/internal/actorwire"
)

type wireIngressLookupStubV2 struct {
	mu      sync.Mutex
	context actorwire.DecodeContextV1
	err     error
	calls   int
}

func (lookup *wireIngressLookupStubV2) LookupActorWireContextV2() (
	actorwire.DecodeContextV1,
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
	lookup := &wireIngressLookupStubV2{context: context}
	mailbox := mustWireIngressMailboxV2(t, 2, 4096)
	policy := mustWireIngressPrivacyPolicyV2(
		t,
		actorwire.PrivacyClassSensitiveV1,
		actorwire.ActorRemotePurposeIDV1,
	)
	ingress, err := NewWireIngressV2(lookup, mailbox, policy)
	if err != nil {
		t.Fatalf("NewWireIngressV2 returned error: %v", err)
	}

	ackCalls := 0
	ingress.ackReady = func(ack WireIngressAckV2) {
		ackCalls++
		stats := mailbox.Stats()
		if stats.CommittedMessages != 1 || stats.QueuedMessages != 1 ||
			ack.ReceiverCommitSequence != stats.LastCommitSequence {
			t.Fatalf("ACK observed before owner commit: ack=%+v stats=%+v", ack, stats)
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
	if ackCalls != 1 || result.Ack.ReceiverCommitSequence == 0 ||
		result.Ack.Receipt.ReceiverCommitSequence != result.Ack.ReceiverCommitSequence {
		t.Fatalf("commit result = %+v; ACK calls = %d", result, ackCalls)
	}
	decoded, err := actorwire.DecodeDeliveryReceiptV1(result.Ack.ReceiptBytes[:])
	if err != nil || decoded != result.Ack.Receipt {
		t.Fatalf("ACK receipt decode = %+v, %v", decoded, err)
	}
}

func TestWireIngressMalformedFrameNeverReservesMailbox(t *testing.T) {
	context := wireIngressDecodeContextV2()
	decoderReservationCalls := 0
	context.ReservePayload = func(uint32) error {
		decoderReservationCalls++
		return nil
	}
	lookup := &wireIngressLookupStubV2{context: context}
	mailbox := mustWireIngressMailboxV2(t, 2, 4096)
	policy := mustWireIngressPrivacyPolicyV2(
		t,
		actorwire.PrivacyClassSensitiveV1,
		actorwire.ActorRemotePurposeIDV1,
	)
	ingress, err := NewWireIngressV2(lookup, mailbox, policy)
	if err != nil {
		t.Fatal(err)
	}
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
	stats := mailbox.Stats()
	if stats.ReservedMessages != 0 || stats.ReservedBytes != 0 ||
		stats.CommittedMessages != 0 || stats.AbortedReservations != 0 {
		t.Fatalf("malformed frame mutated mailbox: %+v", stats)
	}
	if decoderReservationCalls != 0 {
		t.Fatalf("generated decoder reservation calls = %d, want 0", decoderReservationCalls)
	}
}

func TestWireIngressRejectsPrivacyBeforeReservation(t *testing.T) {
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
			mailbox := mustWireIngressMailboxV2(t, 2, 4096)
			ingress, err := NewWireIngressV2(
				&wireIngressLookupStubV2{context: context},
				mailbox,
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
			stats := mailbox.Stats()
			if stats.ReservedMessages != 0 || stats.CommittedMessages != 0 ||
				stats.AbortedReservations != 0 {
				t.Fatalf("privacy rejection mutated mailbox: %+v", stats)
			}
		})
	}
}

func TestActorWireMessageMailboxCommitCopiesAndTransfersOwnership(t *testing.T) {
	context := wireIngressDecodeContextV2()
	mailbox := mustWireIngressMailboxV2(t, 2, 4096)
	ingress := mustWireIngressV2(t, context, mailbox)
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
	message, ok := mailbox.Receive()
	if !ok || string(message.Value) != "owned-value" {
		t.Fatalf("received message = %+v, %t", message, ok)
	}
	stats := mailbox.Stats()
	if stats.QueuedMessages != 0 || stats.QueuedBytes != 0 ||
		stats.TransferredMessages != 1 || stats.ReservedMessages != 0 {
		t.Fatalf("mailbox ownership stats = %+v", stats)
	}
}

func TestWireIngressStoresReceiverPurposeIntersection(t *testing.T) {
	context := wireIngressDecodeContextV2()
	mailbox := mustWireIngressMailboxV2(t, 2, 4096)
	ingress := mustWireIngressV2(t, context, mailbox)
	record := wireIngressMessageRecordV2(
		t,
		context,
		1,
		actorwire.PrivacyClassInternalV1,
		[]byte("intersected"),
		actorwire.ActorRemotePurposeIDV1,
		23,
	)
	if _, err := ingress.DecodeAndCommit(record); err != nil {
		t.Fatal(err)
	}
	message, ok := mailbox.Receive()
	if !ok {
		t.Fatal("mailbox did not return the committed message")
	}
	var want [32]byte
	want[actorwire.ActorRemotePurposeIDV1/8] =
		1 << (actorwire.ActorRemotePurposeIDV1 % 8)
	if message.EffectivePurposeMask != want {
		t.Fatalf("effective purpose mask = %x, want %x", message.EffectivePurposeMask, want)
	}
	if message.Privacy.PurposeMask == message.EffectivePurposeMask {
		t.Fatal("receiver purpose intersection retained the sender-only purpose")
	}
	if message.RemoteEnvelopeDigest == ([32]byte{}) {
		t.Fatal("remote envelope digest is zero")
	}
}

func TestWireIngressMailboxExactCapsAndCheckedCredits(t *testing.T) {
	if _, err := NewWireIngressMailboxV2(
		WireIngressUserMailboxCapacityV2+1,
		WireIngressMessageNodeBytesV2,
	); !errors.Is(err, ErrWireIngressMailboxConfigV2) {
		t.Fatalf("message cap+1 error = %v", err)
	}
	if _, err := NewWireIngressMailboxV2(
		1,
		WireIngressUserMailboxBytesPerActorV2+1,
	); !errors.Is(err, ErrWireIngressMailboxConfigV2) {
		t.Fatalf("per-Actor byte cap+1 error = %v", err)
	}

	mailbox := mustWireIngressMailboxV2(
		t,
		1,
		WireIngressMessageNodeBytesV2+16,
	)
	reservation, err := mailbox.reserve(1)
	if err != nil {
		t.Fatalf("exact rounded reservation returned error: %v", err)
	}
	if _, err := mailbox.reserve(1); !errors.Is(err, ErrWireIngressMailboxFullV2) {
		t.Fatalf("message cap+1 reservation error = %v", err)
	}
	mailbox.abort(reservation)
	mailbox.abort(reservation)
	stats := mailbox.Stats()
	if stats.AbortedReservations != 1 || stats.ReservedMessages != 0 ||
		stats.ReservedBytes != 0 {
		t.Fatalf("exact-cap rollback stats = %+v", stats)
	}

	maxMailbox := mustWireIngressMailboxV2(
		t,
		WireIngressUserMailboxCapacityV2,
		WireIngressUserMailboxBytesPerActorV2,
	)
	maxReservation, err := maxMailbox.reserve(actorwire.ActorWireMaxEncodedValueBytesV1)
	if err != nil {
		t.Fatalf("maximum encoded value reservation returned error: %v", err)
	}
	maxMailbox.abort(maxReservation)
	if _, err := maxMailbox.reserve(
		actorwire.ActorWireMaxEncodedValueBytesV1 + 1,
	); !errors.Is(err, ErrWireIngressReservationV2) {
		t.Fatalf("encoded value cap+1 error = %v", err)
	}

	budget := &wireIngressMailboxBudgetV2{capacityBytes: 16}
	if !budget.reserve(16) || budget.reserve(1) {
		t.Fatal("process mailbox budget did not enforce its exact cap")
	}
	budget.release(16)
}

func TestWireIngressReceiverCommitSequenceIsProcessGlobal(t *testing.T) {
	context := wireIngressDecodeContextV2()
	first := mustWireIngressV2(t, context, mustWireIngressMailboxV2(t, 1, 4096))
	second := mustWireIngressV2(t, context, mustWireIngressMailboxV2(t, 1, 4096))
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

func TestWireIngressCommitFailureAbortsReservationExactlyOnce(t *testing.T) {
	context := wireIngressDecodeContextV2()
	mailbox := mustWireIngressMailboxV2(t, 2, 4096)
	ingress := mustWireIngressV2(t, context, mailbox)
	ingress.beforeCommit = mailbox.Close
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
	stats := mailbox.Stats()
	if stats.AbortedReservations != 1 || stats.ReservedMessages != 0 ||
		stats.ReservedBytes != 0 || stats.CommittedMessages != 0 ||
		stats.QueuedMessages != 0 {
		t.Fatalf("failed commit ownership stats = %+v", stats)
	}
}

func TestWireIngressConcurrentCommitConservesCredits(t *testing.T) {
	context := wireIngressDecodeContextV2()
	mailbox := mustWireIngressMailboxV2(t, 64, 64*(WireIngressMessageNodeBytesV2+16))
	lookup := &wireIngressLookupStubV2{context: context}
	policy := mustWireIngressPrivacyPolicyV2(
		t,
		actorwire.PrivacyClassSensitiveV1,
		actorwire.ActorRemotePurposeIDV1,
	)
	ingress, err := NewWireIngressV2(lookup, mailbox, policy)
	if err != nil {
		t.Fatal(err)
	}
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
	stats := mailbox.Stats()
	if stats.QueuedMessages != 64 || stats.CommittedMessages != 64 ||
		stats.ReservedMessages != 0 || stats.ReservedBytes != 0 ||
		stats.AbortedReservations != 0 || lookup.Calls() != 64 {
		t.Fatalf("concurrent mailbox stats = %+v; lookups = %d", stats, lookup.Calls())
	}
}

func mustWireIngressV2(
	t *testing.T,
	context actorwire.DecodeContextV1,
	mailbox *WireIngressMailboxV2,
) *WireIngressV2 {
	t.Helper()
	policy := mustWireIngressPrivacyPolicyV2(
		t,
		actorwire.PrivacyClassSensitiveV1,
		actorwire.ActorRemotePurposeIDV1,
	)
	ingress, err := NewWireIngressV2(
		&wireIngressLookupStubV2{context: context},
		mailbox,
		policy,
	)
	if err != nil {
		t.Fatal(err)
	}
	return ingress
}

func mustWireIngressMailboxV2(
	t *testing.T,
	capacity uint32,
	byteCapacity uint64,
) *WireIngressMailboxV2 {
	t.Helper()
	mailbox, err := NewWireIngressMailboxV2(capacity, byteCapacity)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mailbox.Close)
	return mailbox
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
