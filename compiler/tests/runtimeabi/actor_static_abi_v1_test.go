package runtimeabi_test

import (
	"encoding/binary"
	"math"
	"reflect"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestActorStaticABISymbols(t *testing.T) {
	want := []struct {
		name string
		args int
	}{
		{"__tetra_actor_spawn_typed_v1", 3},
		{"__tetra_actor_self_typed_v1", 1},
		{"__tetra_actor_receive_typed_v1", 3},
		{"__tetra_actor_receive_typed_until_v1", 3},
		{"__tetra_actor_send_typed_v1", 3},
		{"__tetra_task_scope_open_root_v1", 1},
		{"__tetra_task_scope_open_root_until_v1", 1},
		{"__tetra_task_scope_open_child_v1", 1},
		{"__tetra_task_scope_open_child_until_v1", 1},
		{"__tetra_task_scope_cancel_v1", 1},
		{"__tetra_task_scope_checkpoint_v1", 1},
		{"__tetra_task_scope_finish_v1", 1},
		{"__tetra_task_scope_unwind_v1", 1},
		{"__tetra_task_spawn_payload_scoped_v1", 3},
		{"__tetra_task_join_scoped_v1", 3},
		{"__tetra_task_join_until_scoped_v1", 3},
		{"__tetra_task_poll_scoped_v1", 3},
		{"__tetra_task_cancel_scoped_v1", 3},
		{"__tetra_task_checkpoint_current_v1", 1},
		{"__tetra_task_drop_scoped_v1", 1},
		{"__tetra_monotonic_now_v1", 1},
	}
	rows := runtimeabi.ActorTaskOperationsV1()
	if len(rows) != len(want) {
		t.Fatalf("got %d operations, want 21", len(rows))
	}
	for i, expected := range want {
		row := rows[i]
		if row.Code != uint16(i+1) || row.Symbol != expected.name {
			t.Fatalf("operation %d: %+v", i+1, row)
		}
		sig, ok := runtimeabi.SignatureForSymbol(expected.name)
		if !ok || sig.ParamSlots != expected.args || sig.ReturnSlots != 1 {
			t.Fatalf("%s signature: %+v, known=%v", expected.name, sig, ok)
		}
	}
	for _, name := range []string{"__tetra_instant_after_ms_v1", "__tetra_actor_send_typed_v2"} {
		if _, ok := runtimeabi.SignatureForSymbol(name); ok {
			t.Fatalf("accepted extra entry %q", name)
		}
	}
	rows[0].Code = 99
	if runtimeabi.ActorTaskOperationsV1()[0].Code != 1 {
		t.Fatal("caller mutated compiler-owned operation table")
	}
}

func TestActorStaticABIHandleFullWidth(t *testing.T) {
	want := [16]byte{0, 16, 0, 0, 255, 255, 1, 0, 8, 7, 6, 5, 4, 3, 2, 1}
	handle := runtimeabi.ActorRefV1{Slot: 4096, Route: 131071, Generation: 0x0102030405060708}
	got, err := handle.MarshalBinary()
	if err != nil || got != want {
		t.Fatalf("encode: %x, %v", got, err)
	}
	decoded, err := runtimeabi.DecodeActorRefV1(want[:])
	if err != nil || decoded != handle {
		t.Fatalf("decode: %+v, %v", decoded, err)
	}
	for _, invalid := range []runtimeabi.ActorRefV1{
		{}, {Slot: 4097, Generation: 1}, {Slot: 1, Route: 131072, Generation: 1},
		{Slot: 1},
	} {
		if _, err := invalid.MarshalBinary(); err == nil {
			t.Fatalf("accepted invalid handle %+v", invalid)
		}
	}
	for _, size := range []int{0, 8, 15, 17} {
		if _, err := runtimeabi.DecodeActorRefV1(make([]byte, size)); err == nil {
			t.Fatalf("accepted %d-byte handle", size)
		}
	}
	if _, err := runtimeabi.DecodeTaskHandleV1(want[:]); err == nil {
		t.Fatal("accepted remote route in Task")
	}
	want[4], want[5], want[6] = 0, 0, 0
	if task, err := runtimeabi.DecodeTaskHandleV1(want[:]); err != nil ||
		task.Generation != handle.Generation {
		t.Fatalf("local Task decode: %+v, %v", task, err)
	}
	for _, generation := range []uint64{1, math.MaxUint32, math.MaxUint64 - 1} {
		next, reusable := runtimeabi.NextActorGenerationV1(generation)
		if !reusable || next != generation+1 {
			t.Fatalf("generation truncated: %d -> %d, %v", generation, next, reusable)
		}
	}
	for _, generation := range []uint64{0, math.MaxUint64} {
		if next, reusable := runtimeabi.NextActorGenerationV1(generation); reusable || next != 0 {
			t.Fatalf("invalid or terminal generation reused: %d", generation)
		}
	}
}

func TestActorStaticABIContextFrame(t *testing.T) {
	frame, ok := runtimeabi.ActorStaticLayoutV1("context_frame")
	want := []runtimeabi.ActorABIFieldV1{
		{Name: "r14", Offset: 0, Bytes: 8},
		{Name: "r13", Offset: 8, Bytes: 8},
		{Name: "r12", Offset: 16, Bytes: 8},
		{Name: "rbp", Offset: 24, Bytes: 8},
		{Name: "rbx", Offset: 32, Bytes: 8},
		{Name: "resume_rip", Offset: 40, Bytes: 8},
	}
	if !ok || frame.Bytes != 48 || frame.Align != 8 || !reflect.DeepEqual(frame.Fields, want) {
		t.Fatalf("context must have exactly six registers and no r15: %+v", frame)
	}
	frame.Fields[0].Offset = 999
	frame, _ = runtimeabi.ActorStaticLayoutV1("context_frame")
	if frame.Fields[0].Offset != 0 {
		t.Fatal("caller mutated compiler-owned layout")
	}
}

func TestTaskResultHeaderExactI32(t *testing.T) {
	for _, value := range []int32{math.MinInt32, -1, 0, 1, math.MaxInt32} {
		header := runtimeabi.TaskResultHeaderV1{Value: value, TotalBytes: 32}
		encoded, err := header.MarshalBinary(0, 8)
		if err != nil {
			t.Fatal(err)
		}
		var want [32]byte
		binary.LittleEndian.PutUint32(want[8:12], uint32(value))
		want[20] = 32
		if encoded != want {
			t.Fatalf("i32 widened or misplaced: %x, want %x", encoded, want)
		}
		decoded, err := runtimeabi.DecodeTaskResultHeaderV1(encoded[:], 0, 8)
		if err != nil || decoded != header {
			t.Fatalf("decode: %+v, %v", decoded, err)
		}
	}
}

func TestTaskResultHeaderVariants(t *testing.T) {
	for cause := uint32(1); cause <= 7; cause++ {
		header := runtimeabi.TaskResultHeaderV1{
			Terminal: 2, CancelCause: cause, TotalBytes: 32,
		}
		if _, err := header.MarshalBinary(0, 8); err != nil {
			t.Fatalf("valid canceled cause %d: %v", cause, err)
		}
	}
	for _, size := range []uint32{0, 1, 8, 8388608} {
		header := runtimeabi.TaskResultHeaderV1{
			Terminal: 1, Flags: 1, Value: -42, ErrorOffset: 64, TotalBytes: 64 + size,
		}
		encoded, err := header.MarshalBinary(size, 64)
		if err != nil {
			t.Fatal(err)
		}
		span := make([]byte, header.TotalBytes)
		copy(span, encoded[:])
		got, err := runtimeabi.DecodeTaskResultHeaderV1(span, size, 64)
		if err != nil || got != header {
			t.Fatalf("error payload size %d: %+v, %v", size, got, err)
		}
	}
	valid := runtimeabi.TaskResultHeaderV1{TotalBytes: 32}
	mutations := []func(*runtimeabi.TaskResultHeaderV1){
		func(h *runtimeabi.TaskResultHeaderV1) { h.Terminal = 3 },
		func(h *runtimeabi.TaskResultHeaderV1) { h.Flags = 1 },
		func(h *runtimeabi.TaskResultHeaderV1) { h.Flags = 2 },
		func(h *runtimeabi.TaskResultHeaderV1) { h.CancelCause = 1 },
		func(h *runtimeabi.TaskResultHeaderV1) { h.ErrorOffset = 32 },
		func(h *runtimeabi.TaskResultHeaderV1) { h.TotalBytes = 33 },
		func(h *runtimeabi.TaskResultHeaderV1) { h.Reserved = 1 },
		func(h *runtimeabi.TaskResultHeaderV1) { h.Terminal = 1 },
		func(h *runtimeabi.TaskResultHeaderV1) { h.Terminal = 2 },
		func(h *runtimeabi.TaskResultHeaderV1) { h.Terminal = 2; h.CancelCause = 8 },
		func(h *runtimeabi.TaskResultHeaderV1) {
			h.Terminal = 2
			h.CancelCause = 1
			h.Value = -1
		},
	}
	for i, mutate := range mutations {
		h := valid
		mutate(&h)
		if _, err := h.MarshalBinary(0, 8); err == nil {
			t.Fatalf("accepted invalid result mutation %d: %+v", i, h)
		}
	}
	for _, size := range []int{0, 31, 33} {
		span := make([]byte, size)
		if size >= 24 {
			span[20] = 32
		}
		if _, err := runtimeabi.DecodeTaskResultHeaderV1(span, 0, 8); err == nil {
			t.Fatalf("accepted truncated/extra span of %d bytes", size)
		}
	}
}

func TestActorStaticABIDynamicLayoutOverflow(t *testing.T) {
	for _, input := range [][3]uint64{
		{32, 1, 0}, {32, 1, 3}, {math.MaxUint64, 1, 8},
		{32, math.MaxUint64, 8}, {32, math.MaxUint32, 8}, {32, 1, 1 << 63},
	} {
		if _, _, err := runtimeabi.ActorDynamicLayoutV1(input[0], input[1], input[2]); err == nil {
			t.Fatalf("accepted overflowing or misaligned layout %v", input)
		}
	}
	for _, alignment := range []uint64{1, 2, 4, 8, 16, 32, 64} {
		offset, total, err := runtimeabi.ActorDynamicLayoutV1(40, 0, alignment)
		want := uint32(40)
		if alignment > 8 {
			want = uint32((40 + alignment - 1) & ^(alignment - 1))
		}
		if err != nil || offset != want || total != want || offset == 0 {
			t.Fatalf("present zero-sized value lost: %d %d %v", offset, total, err)
		}
	}
}
