package actorwire

import (
	"bytes"
	"testing"
)

func FuzzActorFrameRoundTrip(f *testing.F) {
	f.Add([]byte{})
	for kind := FrameHello; kind <= FrameMemberDown; kind++ {
		frame, err := EncodeFrame(Frame{
			Type: kind, SourceNodeID: 1, DestNodeID: 2, SequenceID: 3,
			ActorID: 4, Tag: 5, Payload: []int32{6, -7},
		})
		if err != nil {
			f.Fatal(err)
		}
		f.Add(frame)
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		frame, err := DecodeFrame(raw)
		if err != nil {
			return
		}
		encoded, err := EncodeFrame(frame)
		if err != nil {
			t.Fatalf("decoded frame cannot encode: %v", err)
		}
		end := FramePayloadOffset + 4*len(frame.Payload)
		if !bytes.Equal(raw[:end], encoded[:end]) {
			t.Fatal("round trip changed a header or payload byte")
		}
		if _, err := DecodeFrameForActorRefSlots(raw, 2); err == nil {
			t.Fatal("legacy frame entered the two-slot actor reference lane")
		}
	})
}

func FuzzActorRefIdentityRoundTrip(f *testing.F) {
	local, _ := NewLocalActorRef(2, 3)
	remote, _ := NewRemoteActorRef(1, 2, 3, 4)
	f.Add(uint64(0))
	f.Add(local.Raw())
	f.Add(remote.Raw())
	f.Fuzz(func(t *testing.T, raw uint64) {
		parts, err := DecodeActorRefV2(raw)
		if err != nil {
			return
		}
		var rebuilt ActorRef
		if parts.Kind == ActorRefLocal {
			rebuilt, err = NewLocalActorRef(parts.Slot, parts.Generation)
		} else {
			rebuilt, err = NewRemoteActorRef(parts.NodeID, parts.NodeEpoch, parts.Slot, parts.Generation)
		}
		if err != nil || rebuilt.Raw() != raw {
			t.Fatalf("accepted actor reference changed identity: %v", err)
		}
	})
}
