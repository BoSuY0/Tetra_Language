package runtimeabi_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestTaskResultHeaderRejectsMalformedErrorSpan(t *testing.T) {
	header := runtimeabi.TaskResultHeaderV1{
		Terminal: 1, Flags: 1, Value: -1, ErrorOffset: 32, TotalBytes: 40,
	}
	encoded, err := header.MarshalBinary(8, 8)
	if err != nil {
		t.Fatal(err)
	}
	valid := make([]byte, 40)
	copy(valid, encoded[:])
	for _, mutation := range []struct {
		offset int
		value  uint32
	}{
		{0, 3}, {4, 0}, {4, 3}, {12, 1}, {16, 0}, {16, 31},
		{16, 33}, {16, 40}, {16, 0xffffffff}, {20, 0}, {20, 39},
		{20, 41}, {20, 0xffffffff},
	} {
		bad := append([]byte(nil), valid...)
		binary.LittleEndian.PutUint32(bad[mutation.offset:], mutation.value)
		if _, err := runtimeabi.DecodeTaskResultHeaderV1(bad, 8, 8); err == nil {
			t.Fatalf("accepted malformed error offset %d value %d", mutation.offset, mutation.value)
		}
	}
	for i := 24; i < 32; i++ {
		bad := append([]byte(nil), valid...)
		bad[i] = 1
		if _, err := runtimeabi.DecodeTaskResultHeaderV1(bad, 8, 8); err == nil {
			t.Fatalf("accepted reserved byte %d", i)
		}
	}
	for _, descriptor := range [][2]uint32{
		{0, 8}, {7, 8}, {9, 8}, {8, 0}, {8, 3}, {8, 64},
	} {
		_, err := runtimeabi.DecodeTaskResultHeaderV1(valid, descriptor[0], descriptor[1])
		if err == nil {
			t.Fatalf("accepted wrong descriptor %v", descriptor)
		}
	}
	header.TotalBytes = 32 + 8388609
	if _, err := header.MarshalBinary(8388609, 8); err == nil {
		t.Fatal("accepted error above the 8 MiB bound")
	}
}

func FuzzActorStaticABIReference(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{1, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 128})
	f.Fuzz(func(t *testing.T, data []byte) {
		ref, err := runtimeabi.DecodeActorRefV1(data)
		if err != nil {
			if ref != (runtimeabi.ActorRefV1{}) {
				t.Fatal("failed decode exposed a partial reference")
			}
			return
		}
		encoded, err := ref.MarshalBinary()
		if err != nil || !bytes.Equal(encoded[:], data) {
			t.Fatal("reference decode changed identity bits")
		}
		task, err := runtimeabi.DecodeTaskHandleV1(data)
		if ref.Route == 0 {
			if err != nil || task.Slot != ref.Slot || task.Generation != ref.Generation {
				t.Fatal("local task identity mismatch")
			}
		} else if err == nil {
			t.Fatal("remote actor became a Task")
		}
	})
}

func FuzzTaskResultHeaderV1(f *testing.F) {
	f.Add([]byte{}, uint32(0), uint32(8))
	for _, h := range []runtimeabi.TaskResultHeaderV1{
		{Value: -1, TotalBytes: 32},
		{Terminal: 1, Flags: 1, ErrorOffset: 32, TotalBytes: 32},
		{Terminal: 2, CancelCause: 7, TotalBytes: 32},
	} {
		encoded, err := h.MarshalBinary(0, 8)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(encoded[:], uint32(0), uint32(8))
	}
	f.Fuzz(func(t *testing.T, data []byte, errorBytes, errorAlign uint32) {
		h, err := runtimeabi.DecodeTaskResultHeaderV1(data, errorBytes, errorAlign)
		if err != nil {
			if h != (runtimeabi.TaskResultHeaderV1{}) {
				t.Fatal("failed decode exposed a partial result")
			}
			return
		}
		encoded, err := h.MarshalBinary(errorBytes, errorAlign)
		if err != nil || !bytes.Equal(encoded[:], data[:32]) {
			t.Fatal("TaskResult header decode changed bits")
		}
	})
}
