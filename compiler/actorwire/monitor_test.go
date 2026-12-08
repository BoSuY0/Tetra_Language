package actorwire

import (
	"errors"
	"slices"
	"testing"
)

func TestMonitorFrameRoundTripAndAdmission(t *testing.T) {
	frame := Frame{
		Type: FrameMonitorCreate, SourceNodeID: 1, DestNodeID: 2,
		SequenceID: 19, ActorID: 3, Status: 6<<16 | 2,
	}
	for _, kind := range []FrameType{FrameMonitorCreate, FrameMonitorCancel, FrameMonitorDown} {
		want := frame
		want.Type = kind
		if kind == FrameMonitorDown {
			want.Payload = []int32{-123456}
		}
		if IsSend(kind) || !IsPeerFrame(kind) || !BindsPeerEpoch(kind) {
			t.Fatalf("monitor classification for %v", kind)
		}
		raw, err := EncodeFrame(want)
		if err != nil {
			t.Fatal(err)
		}
		got, err := DecodeFrame(raw)
		if err != nil || got.Type != kind || got.SourceNodeID != want.SourceNodeID ||
			got.DestNodeID != want.DestNodeID || got.SequenceID != want.SequenceID ||
			got.ActorID != want.ActorID || got.Status != want.Status ||
			!slices.Equal(got.Payload, want.Payload) {
			t.Fatalf("monitor round trip = %+v, %v", got, err)
		}
	}
	for _, test := range []struct {
		name string
		edit func(*Frame)
	}{
		{"same node", func(f *Frame) { f.DestNodeID = f.SourceNodeID }},
		{"missing epoch", func(f *Frame) { f.Status = 2 }},
		{"missing generation", func(f *Frame) { f.Status = 6 << 16 }},
		{"out of range subject", func(f *Frame) { f.ActorID = 128 }},
		{"invalid monitor ID", func(f *Frame) { f.SequenceID = 0x80000000 }},
		{"create payload", func(f *Frame) { f.Payload = []int32{1} }},
		{"terminal lacks reason code", func(f *Frame) { f.Type = FrameMonitorDown }},
		{"unknown rejection", func(f *Frame) {
			f.Type, f.Tag, f.Payload = FrameMonitorDown, MonitorReasonRejected, []int32{3}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			bad := frame
			test.edit(&bad)
			if _, err := EncodeFrame(bad); !errors.Is(err, ErrInvalidMonitorFrame) {
				t.Fatalf("want invalid monitor frame, got %v", err)
			}
		})
	}
}
