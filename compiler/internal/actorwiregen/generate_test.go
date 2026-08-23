package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/actorwire"
)

func TestGenerateActorWireArtifactsV1DeterministicAndCurrent(t *testing.T) {
	goSourceA, schemaA, err := generateActorWireArtifactsV1()
	if err != nil {
		t.Fatalf("generateActorWireArtifactsV1 returned error: %v", err)
	}
	goSourceB, schemaB, err := generateActorWireArtifactsV1()
	if err != nil {
		t.Fatalf("second generateActorWireArtifactsV1 returned error: %v", err)
	}
	if !bytes.Equal(goSourceA, goSourceB) || !bytes.Equal(schemaA, schemaB) {
		t.Fatal("actor wire generation is not deterministic")
	}

	generatedPath := filepath.Join("..", "actorwire", "generated_v1.go")
	generated, err := os.ReadFile(generatedPath)
	if err != nil {
		t.Fatalf("read generated Go source: %v", err)
	}
	if !bytes.Equal(generated, goSourceA) {
		t.Fatal("generated_v1.go is stale relative to the sole generator")
	}
	schemaPath := filepath.Join(
		"..", "..", "..", "docs", "contracts", "actors", "actor-wire-v1.schema.json",
	)
	schema, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("read actor wire schema: %v", err)
	}
	if !bytes.Equal(schema, schemaA) {
		t.Fatal("actor-wire-v1.schema.json is stale relative to the sole generator")
	}

	for _, forbidden := range []string{"hash/fnv", "route_index", "RouteIndex"} {
		if bytes.Contains(goSourceA, []byte(forbidden)) {
			t.Fatalf("generated source contains forbidden %q", forbidden)
		}
	}
	if !bytes.Contains(goSourceA, []byte(actorWirePhysicalABISHA256V1)) {
		t.Fatal("generated source does not bind the active TD-005-W successor digest")
	}

	var document map[string]any
	if err := json.Unmarshal(schemaA, &document); err != nil {
		t.Fatalf("generated schema is invalid JSON: %v", err)
	}
	canonical, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		t.Fatalf("canonicalize generated schema: %v", err)
	}
	canonical = append(canonical, '\n')
	if !bytes.Equal(schemaA, canonical) {
		t.Fatal("generated schema is not canonical indented JSON with final LF")
	}
	metadata, ok := document["x-tetra-wire-v1"].(map[string]any)
	if !ok {
		t.Fatal("generated schema is missing x-tetra-wire-v1 metadata")
	}
	wireMetadata, ok := metadata["actor_wire"].(map[string]any)
	if !ok {
		t.Fatal("generated schema is missing actor_wire metadata")
	}
	if got := wireMetadata["physical_abi_sha256"]; got != actorWirePhysicalABISHA256V1 {
		t.Fatalf("schema wire digest = %v, want %s", got, actorWirePhysicalABISHA256V1)
	}
	generatedDigest := sha256.Sum256(goSourceA)
	if got := metadata["generated_go_sha256"]; got != fmt.Sprintf("%x", generatedDigest) {
		t.Fatalf("schema generated Go digest = %v, want %x", got, generatedDigest)
	}
	if got := int(metadata["header_bytes"].(float64)); got != actorwire.ActorWireHeaderBytesV1 {
		t.Fatalf("schema header bytes = %d, want %d", got, actorwire.ActorWireHeaderBytesV1)
	}
	if got := int(metadata["remote_privacy_envelope_bytes"].(float64)); got != 80 {
		t.Fatalf("schema privacy envelope bytes = %d, want 80", got)
	}
}

func TestActorWireHeaderV1UsesExactBigEndianLayoutAndFullIdentity(t *testing.T) {
	context, schema := actorWireTestContextV1()
	payload := actorWireMessagePayloadV1(t, 1)
	header := actorWireMessageHeaderV1(context, schema)
	record, err := actorwire.EncodeFrameV1(header, payload, context)
	if err != nil {
		t.Fatalf("EncodeFrameV1 returned error: %v", err)
	}
	if got, want := len(record), actorwire.ActorWireStreamPrefixBytesV1+
		actorwire.ActorWireHeaderBytesV1+len(payload); got != want {
		t.Fatalf("record bytes = %d, want %d", got, want)
	}
	if got := binary.BigEndian.Uint32(record[:4]); got != uint32(len(record)-4) {
		t.Fatalf("stream prefix = %d, want %d", got, len(record)-4)
	}
	wireHeader := record[actorwire.ActorWireStreamPrefixBytesV1:]
	if got := string(wireHeader[actorwire.ActorWireMagicOffsetV1:8]); got != "TETRACT1" {
		t.Fatalf("magic = %q, want TETRACT1", got)
	}
	if got := binary.BigEndian.Uint16(wireHeader[actorwire.ActorWireVersionOffsetV1:]); got != 1 {
		t.Fatalf("version = %d, want 1", got)
	}
	if got := binary.BigEndian.Uint16(
		wireHeader[actorwire.ActorWireHeaderBytesOffsetV1:],
	); got != actorwire.ActorWireHeaderBytesV1 {
		t.Fatalf("header bytes = %d, want %d", got, actorwire.ActorWireHeaderBytesV1)
	}
	if got := binary.BigEndian.Uint32(
		wireHeader[actorwire.ActorWireSourceNodeIDOffsetV1:],
	); got != context.AuthenticatedPeerNodeID {
		t.Fatalf("source node ID = %d, want %d", got, context.AuthenticatedPeerNodeID)
	}
	if got := binary.BigEndian.Uint64(
		wireHeader[actorwire.ActorWireSourceNodeEpochOffsetV1:],
	); got != context.AuthenticatedPeerNodeEpoch {
		t.Fatalf("source node epoch = %d, want %d", got, context.AuthenticatedPeerNodeEpoch)
	}
	if got := binary.BigEndian.Uint64(
		wireHeader[actorwire.ActorWireSourceActorGenerationOffsetV1:],
	); got != header.SourceActorGeneration {
		t.Fatalf("source Actor generation = %d, want %d", got, header.SourceActorGeneration)
	}
	if got := binary.BigEndian.Uint64(
		wireHeader[actorwire.ActorWireSourceCreationEpochOffsetV1:],
	); got != header.SourceCreationEpoch {
		t.Fatalf("source creation epoch = %d, want %d", got, header.SourceCreationEpoch)
	}
	schemaDigestOffset := actorwire.ActorWireSchemaRegistryDigestOffsetV1
	schemaDigestEnd := schemaDigestOffset + 32
	if !bytes.Equal(
		wireHeader[schemaDigestOffset:schemaDigestEnd],
		context.SendableRegistryDigest[:],
	) {
		t.Fatal("header does not carry the full Sendable registry digest")
	}

	view, err := actorwire.DecodeFrameV1(record, context)
	if err != nil {
		t.Fatalf("DecodeFrameV1 returned error: %v", err)
	}
	if view.Header != header {
		t.Fatalf("decoded header = %+v, want %+v", view.Header, header)
	}
	if !bytes.Equal(view.Payload, payload) {
		t.Fatal("decoded payload does not preserve exact bytes")
	}
	if view.Schema != schema {
		t.Fatalf("decoded schema row = %+v, want %+v", view.Schema, schema)
	}
}

func TestDecodeFrameV1RejectsBeforePayloadReservation(t *testing.T) {
	context, schema := actorWireTestContextV1()
	payload := actorWireMessagePayloadV1(t, 1)
	header := actorWireMessageHeaderV1(context, schema)
	record, err := actorwire.EncodeFrameV1(header, payload, context)
	if err != nil {
		t.Fatalf("EncodeFrameV1 returned error: %v", err)
	}

	tests := []struct {
		name string
		edit func([]byte, *actorwire.DecodeContextV1)
		want error
	}{
		{
			name: "old frame",
			edit: func(raw []byte, _ *actorwire.DecodeContextV1) {
				copy(raw, make([]byte, 60))
			},
			want: actorwire.ErrActorWireMagicV1,
		},
		{
			name: "interim header",
			edit: func(raw []byte, _ *actorwire.DecodeContextV1) {
				binary.BigEndian.PutUint16(raw[4+actorwire.ActorWireHeaderBytesOffsetV1:], 248)
			},
			want: actorwire.ErrActorWireVersionV1,
		},
		{
			name: "mixed registry",
			edit: func(raw []byte, _ *actorwire.DecodeContextV1) {
				raw[4+actorwire.ActorWireSchemaRegistryDigestOffsetV1] ^= 0x80
			},
			want: actorwire.ErrActorWireRegistryV1,
		},
		{
			name: "payload digest",
			edit: func(raw []byte, _ *actorwire.DecodeContextV1) {
				raw[len(raw)-1] ^= 0x01
			},
			want: actorwire.ErrActorWirePayloadDigestV1,
		},
		{
			name: "prefix collision",
			edit: func(_ []byte, decode *actorwire.DecodeContextV1) {
				collision := schema
				collision.SchemaDigest[31] ^= 1
				decode.Schemas = append(decode.Schemas, collision)
			},
			want: actorwire.ErrActorWireSchemaCollisionV1,
		},
		{
			name: "not RemoteCopySafe",
			edit: func(_ []byte, decode *actorwire.DecodeContextV1) {
				decode.Schemas = append([]actorwire.SendableSchemaV1(nil), decode.Schemas...)
				decode.Schemas[0].RemoteCopySafe = false
			},
			want: actorwire.ErrActorWireRemoteCopyV1,
		},
		{
			name: "stale Actor generation",
			edit: func(raw []byte, _ *actorwire.DecodeContextV1) {
				offset := 4 + actorwire.ActorWireSourceActorGenerationOffsetV1
				binary.BigEndian.PutUint64(raw[offset:], header.SourceActorGeneration+1)
			},
			want: actorwire.ErrActorWireActorIdentityV1,
		},
		{
			name: "schema prefix",
			edit: func(raw []byte, _ *actorwire.DecodeContextV1) {
				raw[4+actorwire.ActorWireSchemaPrefixOffsetV1] ^= 1
			},
			want: actorwire.ErrActorWireSchemaV1,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			raw := append([]byte(nil), record...)
			decode := context
			decode.Schemas = append([]actorwire.SendableSchemaV1(nil), context.Schemas...)
			reservations := 0
			decode.ReservePayload = func(uint32) error {
				reservations++
				return nil
			}
			test.edit(raw, &decode)
			_, err := actorwire.DecodeFrameV1(raw, decode)
			if !errors.Is(err, test.want) {
				t.Fatalf("DecodeFrameV1 error = %v, want %v", err, test.want)
			}
			if reservations != 0 {
				t.Fatalf("payload reservation count = %d, want 0", reservations)
			}
		})
	}
}

func TestRemotePrivacyEnvelopeV1ExactLayoutAndNegativeFields(t *testing.T) {
	envelope := actorWirePrivacyEnvelopeV1()
	raw := make([]byte, actorwire.RemotePrivacyEnvelopeBytesV1)
	if err := actorwire.EncodeRemotePrivacyEnvelopeV1(envelope, raw); err != nil {
		t.Fatalf("EncodeRemotePrivacyEnvelopeV1 returned error: %v", err)
	}
	if got := binary.BigEndian.Uint16(raw[:2]); got != 1 {
		t.Fatalf("envelope version = %d, want 1", got)
	}
	if got := binary.BigEndian.Uint32(raw[4:8]); got != 1 {
		t.Fatalf("purpose registry version = %d, want 1", got)
	}
	decoded, err := actorwire.DecodeRemotePrivacyEnvelopeV1(raw)
	if err != nil {
		t.Fatalf("DecodeRemotePrivacyEnvelopeV1 returned error: %v", err)
	}
	if decoded != envelope {
		t.Fatalf("decoded envelope = %+v, want %+v", decoded, envelope)
	}
	identity := actorwire.RemotePrivacyEnvelopeDigestV1(raw)
	wantIdentity := sha256.Sum256(append(
		[]byte("tetra.actor.remote-privacy-envelope.v1\x00"), raw...,
	))
	if identity != wantIdentity {
		t.Fatalf("envelope digest = %x, want %x", identity, wantIdentity)
	}

	tests := []struct {
		name string
		edit func([]byte)
	}{
		{"Credential class", func(value []byte) { value[2] = 4 }},
		{"unknown flags", func(value []byte) { value[3] = 4 }},
		{"stale purpose registry", func(value []byte) { value[7] = 2 }},
		{"missing actor remote purpose", func(value []byte) { value[8+1] &^= 1 << 3 }},
		{"zero provenance", func(value []byte) { copy(value[40:72], make([]byte, 32)) }},
		{"reserved byte", func(value []byte) { value[79] = 1 }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value := append([]byte(nil), raw...)
			test.edit(value)
			if _, err := actorwire.DecodeRemotePrivacyEnvelopeV1(value); !errors.Is(
				err,
				actorwire.ErrActorWirePrivacyV1,
			) {
				t.Fatalf("DecodeRemotePrivacyEnvelopeV1 error = %v, want privacy error", err)
			}
		})
	}
	if _, err := actorwire.DecodeRemotePrivacyEnvelopeV1(raw[:79]); !errors.Is(
		err,
		actorwire.ErrActorWirePrivacyV1,
	) {
		t.Fatalf("short envelope error = %v, want privacy error", err)
	}
}

func TestMessageBoundsRemoteCopyFlagAndSchemaCollision(t *testing.T) {
	context, schema := actorWireTestContextV1()
	for _, encodedBytes := range []int{1, actorwire.ActorWireMaxEncodedValueBytesV1} {
		payload := actorWireMessagePayloadV1(t, encodedBytes)
		header := actorWireMessageHeaderV1(context, schema)
		record, err := actorwire.EncodeFrameV1(header, payload, context)
		if err != nil {
			t.Fatalf("EncodeFrameV1 encoded bytes %d: %v", encodedBytes, err)
		}
		reserved := uint32(0)
		decode := context
		decode.ReservePayload = func(value uint32) error {
			reserved = value
			return nil
		}
		if _, err := actorwire.DecodeFrameV1(record, decode); err != nil {
			t.Fatalf("DecodeFrameV1 encoded bytes %d: %v", encodedBytes, err)
		}
		if reserved != uint32(encodedBytes) {
			t.Fatalf("reserved bytes = %d, want %d", reserved, encodedBytes)
		}
	}

	for _, encodedBytes := range []int{0, actorwire.ActorWireMaxEncodedValueBytesV1 + 1} {
		payload := actorWireMessagePayloadV1(t, encodedBytes)
		header := actorWireMessageHeaderV1(context, schema)
		if _, err := actorwire.EncodeFrameV1(header, payload, context); !errors.Is(
			err,
			actorwire.ErrActorWireFrameSizeV1,
		) {
			t.Fatalf("EncodeFrameV1 encoded bytes %d error = %v, want size error", encodedBytes, err)
		}
	}

	unsafeContext := context
	unsafeContext.Schemas = append([]actorwire.SendableSchemaV1(nil), context.Schemas...)
	unsafeContext.Schemas[0].RemoteCopySafe = false
	payload := actorWireMessagePayloadV1(t, 1)
	header := actorWireMessageHeaderV1(context, schema)
	if _, err := actorwire.EncodeFrameV1(header, payload, unsafeContext); !errors.Is(
		err,
		actorwire.ErrActorWireRemoteCopyV1,
	) {
		t.Fatalf("EncodeFrameV1 unsafe schema error = %v, want RemoteCopySafe rejection", err)
	}
}

func TestDeliveryReceiptAndHeartbeatCodecsV1(t *testing.T) {
	context, _ := actorWireTestContextV1()
	messageID := actorWireMessageIDV1(context.AuthenticatedPeerNodeEpoch, 7)
	receipt := actorwire.DeliveryReceiptV1{
		MessageID:              messageID,
		StreamEpoch:            9,
		Sequence:               11,
		StatusCode:             uint32(actorwire.WireStatusOKV1),
		ReceiverCommitSequence: 13,
	}
	receiptRaw := make([]byte, actorwire.DeliveryReceiptBytesV1)
	if err := actorwire.EncodeDeliveryReceiptV1(receipt, receiptRaw); err != nil {
		t.Fatalf("EncodeDeliveryReceiptV1 returned error: %v", err)
	}
	gotReceipt, err := actorwire.DecodeDeliveryReceiptV1(receiptRaw)
	if err != nil {
		t.Fatalf("DecodeDeliveryReceiptV1 returned error: %v", err)
	}
	if gotReceipt != receipt {
		t.Fatalf("decoded receipt = %+v, want %+v", gotReceipt, receipt)
	}
	badReceipt := append([]byte(nil), receiptRaw...)
	badReceipt[36] = 1
	if _, err := actorwire.DecodeDeliveryReceiptV1(badReceipt); !errors.Is(
		err,
		actorwire.ErrActorWireReceiptV1,
	) {
		t.Fatalf("reserved receipt error = %v, want receipt error", err)
	}

	heartbeat := actorwire.ActorHeartbeatV1{
		NodeEpoch:         context.AuthenticatedPeerNodeEpoch,
		MembershipEpoch:   3,
		Counter:           5,
		RevocationVersion: 7,
	}
	heartbeatRaw := make([]byte, actorwire.ActorHeartbeatBytesV1)
	if err := actorwire.EncodeActorHeartbeatV1(heartbeat, heartbeatRaw); err != nil {
		t.Fatalf("EncodeActorHeartbeatV1 returned error: %v", err)
	}
	gotHeartbeat, err := actorwire.DecodeActorHeartbeatV1(heartbeatRaw)
	if err != nil {
		t.Fatalf("DecodeActorHeartbeatV1 returned error: %v", err)
	}
	if gotHeartbeat != heartbeat {
		t.Fatalf("decoded heartbeat = %+v, want %+v", gotHeartbeat, heartbeat)
	}
	copy(heartbeatRaw[8:16], make([]byte, 8))
	if _, err := actorwire.DecodeActorHeartbeatV1(heartbeatRaw); !errors.Is(
		err,
		actorwire.ErrActorWireHeartbeatV1,
	) {
		t.Fatalf("zero membership epoch error = %v, want heartbeat error", err)
	}
}

func TestAllFrameTypesAndSystemSchemasAreClosedV1(t *testing.T) {
	seenSchemas := make(map[[32]byte]actorwire.FrameTypeV1)
	for raw := uint16(1); raw <= 25; raw++ {
		frameType := actorwire.FrameTypeV1(raw)
		if !actorwire.IsFrameTypeV1(frameType) {
			t.Fatalf("frame type %d is not admitted", raw)
		}
		if frameType == actorwire.FrameTypeMessageV1 || frameType == actorwire.FrameTypeCloseV1 {
			continue
		}
		digest, ok := actorwire.SystemSchemaDigestV1(frameType)
		if !ok || digest == ([32]byte{}) {
			t.Fatalf("frame type %d has no full fixed schema digest", raw)
		}
		if previous, duplicate := seenSchemas[digest]; duplicate &&
			!actorWireSameSystemSchemaV1(previous, frameType) {
			t.Fatalf("frame types %d and %d unexpectedly share a schema digest", previous, frameType)
		}
		seenSchemas[digest] = frameType
	}
	if actorwire.IsFrameTypeV1(0) || actorwire.IsFrameTypeV1(26) {
		t.Fatal("unlisted frame type was admitted")
	}
}

func TestRemoteControlFramePayloadShapesV1(t *testing.T) {
	context, _ := actorWireTestContextV1()
	tests := []struct {
		frameType actorwire.FrameTypeV1
		build     func(actorwire.ActorWireHeaderV1) []byte
	}{
		{actorwire.FrameTypeSpawnPrepareV1, actorWireSpawnPreparePayloadV1},
		{actorwire.FrameTypeSpawnPreparedV1, actorWireSpawnReceiptPayloadV1},
		{actorwire.FrameTypeSpawnClaimV1, actorWireSpawnControlPayloadV1},
		{actorwire.FrameTypeSpawnAckV1, actorWireSpawnReceiptPayloadV1},
		{actorwire.FrameTypeSpawnNackV1, actorWireSpawnReceiptPayloadV1},
		{actorwire.FrameTypeSpawnQueryV1, actorWireSpawnControlPayloadV1},
		{actorwire.FrameTypeSpawnRevokeV1, actorWireSpawnControlPayloadV1},
		{actorwire.FrameTypeLeaseRenewV1, actorWireLeaseRenewPayloadV1},
		{actorwire.FrameTypeLeaseTerminalV1, actorWireLeaseStatusPayloadV1},
		{actorwire.FrameTypeMonitorCreateV1, actorWireMonitorCommandPayloadV1},
		{actorwire.FrameTypeMonitorAckV1, actorWireMonitorReceiptPayloadV1},
		{actorwire.FrameTypeMonitorCancelV1, actorWireMonitorCommandPayloadV1},
		{actorwire.FrameTypeMonitorCancelAckV1, actorWireMonitorReceiptPayloadV1},
		{actorwire.FrameTypeMonitorDownV1, actorWireMonitorReceiptPayloadV1},
		{actorwire.FrameTypeMonitorQueryV1, actorWireMonitorCommandPayloadV1},
		{actorwire.FrameTypeMonitorStatusV1, actorWireMonitorReceiptPayloadV1},
	}
	for _, test := range tests {
		t.Run(fmt.Sprintf("frame-%d", test.frameType), func(t *testing.T) {
			header := actorWireRemoteHeaderV1(context, test.frameType)
			payload := test.build(header)
			record, err := actorwire.EncodeFrameV1(header, payload, context)
			if err != nil {
				t.Fatalf("EncodeFrameV1 returned error: %v", err)
			}
			view, err := actorwire.DecodeFrameV1(record, context)
			if err != nil {
				t.Fatalf("DecodeFrameV1 returned error: %v", err)
			}
			if view.Header != header || !bytes.Equal(view.Payload, payload) {
				t.Fatal("remote control frame did not round trip")
			}
			invalid := append([]byte(nil), payload...)
			switch test.frameType {
			case actorwire.FrameTypeSpawnClaimV1, actorwire.FrameTypeSpawnQueryV1,
				actorwire.FrameTypeSpawnRevokeV1:
				invalid[44] = 1
			case actorwire.FrameTypeLeaseRenewV1:
				invalid[34] = 1
			default:
				invalid[len(invalid)-1] ^= 1
			}
			if _, err := actorwire.EncodeFrameV1(header, invalid, context); err == nil {
				t.Fatal("nonzero reserved or invalid terminal byte was accepted")
			}
		})
	}
}

func actorWireRemoteHeaderV1(
	context actorwire.DecodeContextV1,
	frameType actorwire.FrameTypeV1,
) actorwire.ActorWireHeaderV1 {
	digest, ok := actorwire.SystemSchemaDigestV1(frameType)
	if !ok {
		panic("missing system schema")
	}
	header := actorwire.ActorWireHeaderV1{
		FrameType:            frameType,
		ClusterIDDigest:      context.ClusterIDDigest,
		SchemaPrefix:         actorwire.SchemaPrefixV1(digest),
		SchemaRegistryDigest: context.SendableRegistryDigest,
		SourceNodeID:         context.AuthenticatedPeerNodeID,
		DestinationNodeID:    context.LocalNodeID,
		SourceNodeEpoch:      context.AuthenticatedPeerNodeEpoch,
		DestinationNodeEpoch: context.LocalNodeEpoch,
	}
	switch frameType {
	case actorwire.FrameTypeSpawnPrepareV1:
		header.Flags = actorwire.FrameFlagSystemV1 | actorwire.FrameFlagHasTTLV1
		header.SourceActorSlot = context.SourceActors[0].Slot
		header.SourceActorGeneration = context.SourceActors[0].Generation
		header.SourceCreationEpoch = context.SourceActors[0].CreationEpoch
		header.MessageID = actorWireMessageIDV1(header.SourceNodeEpoch, 1)
		header.TTLMillis = 30_000
		header.Attempt = 1
	case actorwire.FrameTypeSpawnPreparedV1, actorwire.FrameTypeSpawnAckV1,
		actorwire.FrameTypeSpawnNackV1:
		header.Flags = actorwire.FrameFlagSystemV1 | actorwire.FrameFlagResponseV1
		header.MessageID = actorWireMessageIDV1(header.DestinationNodeEpoch, 2)
	case actorwire.FrameTypeSpawnClaimV1, actorwire.FrameTypeSpawnQueryV1,
		actorwire.FrameTypeSpawnRevokeV1:
		header.Flags = actorwire.FrameFlagSystemV1
		header.SourceActorSlot = context.SourceActors[0].Slot
		header.SourceActorGeneration = context.SourceActors[0].Generation
		header.SourceCreationEpoch = context.SourceActors[0].CreationEpoch
		header.MessageID = actorWireMessageIDV1(header.SourceNodeEpoch, 3)
	case actorwire.FrameTypeLeaseRenewV1:
		header.Flags = actorwire.FrameFlagSystemV1
	case actorwire.FrameTypeLeaseTerminalV1:
		header.Flags = actorwire.FrameFlagSystemV1 | actorwire.FrameFlagResponseV1
	case actorwire.FrameTypeMonitorCreateV1, actorwire.FrameTypeMonitorCancelV1,
		actorwire.FrameTypeMonitorQueryV1:
		header.Flags = actorwire.FrameFlagSystemV1
		header.SourceActorSlot = context.SourceActors[0].Slot
		header.SourceActorGeneration = context.SourceActors[0].Generation
		header.SourceCreationEpoch = context.SourceActors[0].CreationEpoch
		header.DestinationActorSlot = context.DestinationActors[0].Slot
		header.DestinationActorGeneration = context.DestinationActors[0].Generation
		header.MessageID = actorWireMessageIDV1(header.SourceNodeEpoch, 4)
	default:
		header.Flags = actorwire.FrameFlagSystemV1 | actorwire.FrameFlagResponseV1
		header.MessageID = actorWireMessageIDV1(header.DestinationNodeEpoch, 5)
	}
	return header
}

func actorWireSpawnPreparePayloadV1(header actorwire.ActorWireHeaderV1) []byte {
	payload := make([]byte, 400)
	binary.BigEndian.PutUint16(payload[0:2], 1)
	binary.BigEndian.PutUint16(payload[2:4], 320)
	binary.BigEndian.PutUint32(payload[4:8], uint32(len(payload)))
	copy(payload[8:24], header.MessageID[:])
	binary.BigEndian.PutUint32(payload[24:28], header.SourceActorSlot)
	binary.BigEndian.PutUint32(payload[28:32], 0x1000)
	binary.BigEndian.PutUint64(payload[32:40], header.SourceActorGeneration)
	binary.BigEndian.PutUint64(payload[40:48], header.SourceNodeEpoch)
	binary.BigEndian.PutUint64(payload[48:56], header.DestinationNodeEpoch)
	for offset := 64; offset < 288; offset += 32 {
		payload[offset] = byte(offset/32 + 1)
	}
	stateDigest := sha256.Sum256(nil)
	copy(payload[288:320], stateDigest[:])
	envelope := actorWirePrivacyEnvelopeV1()
	if err := actorwire.EncodeRemotePrivacyEnvelopeV1(envelope, payload[320:400]); err != nil {
		panic(err)
	}
	return payload
}

func actorWireSpawnReceiptPayloadV1(header actorwire.ActorWireHeaderV1) []byte {
	payload := make([]byte, 192)
	binary.BigEndian.PutUint16(payload[0:2], 1)
	binary.BigEndian.PutUint16(payload[2:4], 192)
	status := uint32(1)
	if header.FrameType == actorwire.FrameTypeSpawnAckV1 {
		status = 0
	} else if header.FrameType == actorwire.FrameTypeSpawnNackV1 {
		status = 2
	}
	binary.BigEndian.PutUint32(payload[4:8], status)
	copy(payload[8:24], header.MessageID[:])
	binary.BigEndian.PutUint64(payload[24:32], 1)
	binary.BigEndian.PutUint32(payload[32:36], header.SourceNodeID)
	binary.BigEndian.PutUint64(payload[40:48], header.SourceNodeEpoch)
	payload[96] = 1
	payload[128] = 1
	if status <= 1 {
		binary.BigEndian.PutUint32(payload[36:40], 1)
		binary.BigEndian.PutUint64(payload[48:56], 1)
		binary.BigEndian.PutUint64(payload[56:64], 1)
		payload[64] = 1
	} else {
		payload[160] = 1
	}
	return payload
}

func actorWireSpawnControlPayloadV1(header actorwire.ActorWireHeaderV1) []byte {
	payload := make([]byte, 128)
	binary.BigEndian.PutUint16(payload[0:2], 1)
	binary.BigEndian.PutUint16(payload[2:4], 128)
	operation := uint32(header.FrameType-actorwire.FrameTypeSpawnClaimV1) + 1
	binary.BigEndian.PutUint32(payload[4:8], operation)
	copy(payload[8:24], header.MessageID[:])
	binary.BigEndian.PutUint64(payload[24:32], header.SourceNodeEpoch)
	binary.BigEndian.PutUint64(payload[32:40], header.DestinationNodeEpoch)
	binary.BigEndian.PutUint32(payload[40:44], header.SourceActorSlot)
	binary.BigEndian.PutUint64(payload[48:56], header.SourceActorGeneration)
	binary.BigEndian.PutUint64(payload[56:64], header.SourceCreationEpoch)
	if operation == 1 {
		payload[64] = 1
	}
	payload[96] = 1
	return payload
}

func actorWireLeaseRenewPayloadV1(header actorwire.ActorWireHeaderV1) []byte {
	payload := make([]byte, 96)
	binary.BigEndian.PutUint16(payload[0:2], 1)
	binary.BigEndian.PutUint16(payload[2:4], 32)
	binary.BigEndian.PutUint32(payload[4:8], uint32(len(payload)))
	binary.BigEndian.PutUint64(payload[8:16], 1)
	binary.BigEndian.PutUint64(payload[16:24], header.SourceNodeEpoch)
	binary.BigEndian.PutUint32(payload[24:28], 1)
	binary.BigEndian.PutUint16(payload[32:34], 1)
	binary.BigEndian.PutUint32(payload[36:40], 1)
	binary.BigEndian.PutUint64(payload[40:48], 1)
	binary.BigEndian.PutUint64(payload[48:56], 1)
	binary.BigEndian.PutUint64(payload[56:64], 1)
	payload[64] = 1
	return payload
}

func actorWireLeaseStatusPayloadV1(_ actorwire.ActorWireHeaderV1) []byte {
	payload := make([]byte, 96)
	binary.BigEndian.PutUint16(payload[0:2], 1)
	binary.BigEndian.PutUint16(payload[2:4], 96)
	binary.BigEndian.PutUint32(payload[4:8], 1)
	binary.BigEndian.PutUint32(payload[8:12], 1)
	binary.BigEndian.PutUint32(payload[12:16], 1)
	payload[24] = 1
	payload[56] = 1
	binary.BigEndian.PutUint64(payload[72:80], 1)
	return payload
}

func actorWireMonitorCommandPayloadV1(header actorwire.ActorWireHeaderV1) []byte {
	payload := make([]byte, 160)
	binary.BigEndian.PutUint16(payload[0:2], 1)
	binary.BigEndian.PutUint16(payload[2:4], 160)
	operation := uint32(1)
	if header.FrameType == actorwire.FrameTypeMonitorCancelV1 {
		operation = 2
	} else if header.FrameType == actorwire.FrameTypeMonitorQueryV1 {
		operation = 3
	}
	binary.BigEndian.PutUint32(payload[4:8], operation)
	copy(payload[8:24], header.MessageID[:])
	binary.BigEndian.PutUint32(payload[24:28], header.SourceNodeID)
	binary.BigEndian.PutUint32(payload[28:32], header.DestinationNodeID)
	binary.BigEndian.PutUint64(payload[32:40], header.SourceNodeEpoch)
	binary.BigEndian.PutUint64(payload[40:48], header.DestinationNodeEpoch)
	binary.BigEndian.PutUint32(payload[48:52], header.SourceActorSlot)
	binary.BigEndian.PutUint32(payload[52:56], header.DestinationActorSlot)
	binary.BigEndian.PutUint64(payload[56:64], header.SourceActorGeneration)
	binary.BigEndian.PutUint64(payload[64:72], header.DestinationActorGeneration)
	binary.BigEndian.PutUint64(payload[72:80], header.SourceCreationEpoch)
	sequence := uint64(1)
	if operation != 1 {
		payload[80] = 1
		sequence = 2
	}
	binary.BigEndian.PutUint64(payload[112:120], sequence)
	return payload
}

func actorWireMonitorReceiptPayloadV1(header actorwire.ActorWireHeaderV1) []byte {
	payload := make([]byte, 192)
	binary.BigEndian.PutUint16(payload[0:2], 1)
	binary.BigEndian.PutUint16(payload[2:4], 192)
	status := uint32(0)
	if header.FrameType == actorwire.FrameTypeMonitorCancelAckV1 ||
		header.FrameType == actorwire.FrameTypeMonitorDownV1 {
		status = 1
	}
	binary.BigEndian.PutUint32(payload[4:8], status)
	copy(payload[8:24], header.MessageID[:])
	binary.BigEndian.PutUint32(payload[24:28], header.DestinationNodeID)
	binary.BigEndian.PutUint32(payload[28:32], header.SourceNodeID)
	binary.BigEndian.PutUint64(payload[32:40], header.DestinationNodeEpoch)
	binary.BigEndian.PutUint64(payload[40:48], header.SourceNodeEpoch)
	binary.BigEndian.PutUint32(payload[48:52], 1)
	binary.BigEndian.PutUint32(payload[52:56], 2)
	binary.BigEndian.PutUint64(payload[56:64], 1)
	binary.BigEndian.PutUint64(payload[64:72], 1)
	binary.BigEndian.PutUint64(payload[72:80], 1)
	binary.BigEndian.PutUint64(payload[80:88], 1)
	payload[88] = 1
	if status == 1 {
		binary.BigEndian.PutUint32(payload[120:124], 1)
	}
	binary.BigEndian.PutUint64(payload[128:136], 1)
	return payload
}

func actorWireTestContextV1() (actorwire.DecodeContextV1, actorwire.SendableSchemaV1) {
	schema := actorwire.SendableSchemaV1{
		SchemaDigest:     sha256.Sum256([]byte("tetra.test.message-schema.v1")),
		SerializerDigest: sha256.Sum256([]byte("tetra.test.message-serializer.v1")),
		RemoteCopySafe:   true,
	}
	context := actorwire.DecodeContextV1{
		ClusterIDDigest:            actorWireDigest16V1("cluster"),
		SendableRegistryDigest:     sha256.Sum256([]byte("full-sendable-registry")),
		AuthenticatedPeerNodeID:    7,
		AuthenticatedPeerNodeEpoch: 0x0102030405060708,
		LocalNodeID:                11,
		LocalNodeEpoch:             0x1112131415161718,
		SourceActors: []actorwire.ActorIdentityV1{{
			Slot: 17, Generation: 0x2122232425262728, CreationEpoch: 0x3132333435363738,
		}},
		DestinationActors: []actorwire.ActorIdentityV1{{
			Slot: 19, Generation: 0x4142434445464748,
		}},
		Schemas: []actorwire.SendableSchemaV1{schema},
	}
	return context, schema
}

func actorWireMessageHeaderV1(
	context actorwire.DecodeContextV1,
	schema actorwire.SendableSchemaV1,
) actorwire.ActorWireHeaderV1 {
	return actorwire.ActorWireHeaderV1{
		FrameType:                  actorwire.FrameTypeMessageV1,
		ClusterIDDigest:            context.ClusterIDDigest,
		SchemaPrefix:               actorwire.SchemaPrefixV1(schema.SchemaDigest),
		SchemaRegistryDigest:       context.SendableRegistryDigest,
		SourceNodeID:               context.AuthenticatedPeerNodeID,
		DestinationNodeID:          context.LocalNodeID,
		SourceNodeEpoch:            context.AuthenticatedPeerNodeEpoch,
		DestinationNodeEpoch:       context.LocalNodeEpoch,
		SourceActorSlot:            context.SourceActors[0].Slot,
		DestinationActorSlot:       context.DestinationActors[0].Slot,
		SourceActorGeneration:      context.SourceActors[0].Generation,
		DestinationActorGeneration: context.DestinationActors[0].Generation,
		StreamEpoch:                0x5152535455565758,
		Sequence:                   0x6162636465666768,
		MessageID: actorWireMessageIDV1(
			context.AuthenticatedPeerNodeEpoch,
			0x7172737475767778,
		),
		Attempt:             1,
		SourceCreationEpoch: context.SourceActors[0].CreationEpoch,
	}
}

func actorWireMessagePayloadV1(t *testing.T, encodedBytes int) []byte {
	t.Helper()
	envelope := actorWirePrivacyEnvelopeV1()
	payload := make([]byte, actorwire.RemotePrivacyEnvelopeBytesV1+encodedBytes)
	if err := actorwire.EncodeRemotePrivacyEnvelopeV1(
		envelope,
		payload[:actorwire.RemotePrivacyEnvelopeBytesV1],
	); err != nil {
		t.Fatalf("EncodeRemotePrivacyEnvelopeV1 returned error: %v", err)
	}
	for index := actorwire.RemotePrivacyEnvelopeBytesV1; index < len(payload); index++ {
		payload[index] = byte(index*17 + 3)
	}
	return payload
}

func actorWirePrivacyEnvelopeV1() actorwire.RemotePrivacyEnvelopeV1 {
	var purpose [32]byte
	purpose[actorwire.ActorRemotePurposeIDV1/8] = 1 << (actorwire.ActorRemotePurposeIDV1 % 8)
	return actorwire.RemotePrivacyEnvelopeV1{
		Version:                1,
		Class:                  actorwire.PrivacyClassSensitiveV1,
		Flags:                  actorwire.PrivacyFlagDynamicV1,
		PurposeRegistryVersion: 1,
		PurposeMask:            purpose,
		ProvenanceDigest:       sha256.Sum256([]byte("remote privacy provenance")),
	}
}

func actorWireMessageIDV1(epoch, counter uint64) [16]byte {
	var value [16]byte
	binary.BigEndian.PutUint64(value[:8], epoch)
	binary.BigEndian.PutUint64(value[8:], counter)
	return value
}

func actorWireDigest16V1(value string) [16]byte {
	full := sha256.Sum256([]byte(value))
	var out [16]byte
	copy(out[:], full[:16])
	return out
}

func actorWireSameSystemSchemaV1(left, right actorwire.FrameTypeV1) bool {
	groups := [][]actorwire.FrameTypeV1{
		{actorwire.FrameTypeHelloV1, actorwire.FrameTypeHelloAckV1},
		{actorwire.FrameTypeAckV1, actorwire.FrameTypeNackV1},
		{actorwire.FrameTypeHeartbeatV1, actorwire.FrameTypeNodeDownV1},
		{
			actorwire.FrameTypeSpawnPreparedV1,
			actorwire.FrameTypeSpawnAckV1,
			actorwire.FrameTypeSpawnNackV1,
		},
		{
			actorwire.FrameTypeSpawnClaimV1,
			actorwire.FrameTypeSpawnQueryV1,
			actorwire.FrameTypeSpawnRevokeV1,
		},
		{
			actorwire.FrameTypeMonitorCreateV1,
			actorwire.FrameTypeMonitorCancelV1,
			actorwire.FrameTypeMonitorQueryV1,
		},
		{
			actorwire.FrameTypeMonitorAckV1,
			actorwire.FrameTypeMonitorCancelAckV1,
			actorwire.FrameTypeMonitorDownV1,
			actorwire.FrameTypeMonitorStatusV1,
		},
	}
	for _, group := range groups {
		leftFound := false
		rightFound := false
		for _, value := range group {
			leftFound = leftFound || value == left
			rightFound = rightFound || value == right
		}
		if leftFound && rightFound {
			return true
		}
	}
	return false
}

func TestGeneratedSourceHasNoCompatibilityCodec(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "actorwire", "generated_v1.go"))
	if err != nil {
		t.Fatalf("read generated source: %v", err)
	}
	text := string(raw)
	for _, forbidden := range []string{
		"LittleEndian", "FNV", "fnv", "legacy", "compatibility", "route index", "route_index",
	} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("generated source contains forbidden compatibility token %q", forbidden)
		}
	}
}
