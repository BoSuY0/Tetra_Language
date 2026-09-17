package runtimeabi

import (
	"encoding/binary"
	"fmt"
	"math"
)

// These contracts describe full-v1, not the executable legacy actor profile.
// They do not allocate slots, construct registries, or assign final entry IDs.
const (
	ActorRefBytesV1        = 16
	ActorABISlotBytesV1    = 8
	ActorSlotLimitV1       = 4096
	ActorRouteLimitV1      = 131071
	TaskResultBytesMaxV1   = 8388608
	TaskResultHeaderSizeV1 = 32
)

// ActorTaskOperationV1 binds the closed operation code to its external symbol.
// CallerMemory adds exactly the domain and allocator-authority hidden slots.
type ActorTaskOperationV1 struct {
	Code         uint16
	Source       string
	Symbol       string
	CallerMemory bool
}

var actorTaskOperationsV1 = [...]ActorTaskOperationV1{
	{1, "actor_spawn", "__tetra_actor_spawn_typed_v1", true},
	{2, "actor_self", "__tetra_actor_self_typed_v1", false},
	{3, "receive_typed", "__tetra_actor_receive_typed_v1", true},
	{4, "receive_typed_until", "__tetra_actor_receive_typed_until_v1", true},
	{5, "send_typed", "__tetra_actor_send_typed_v1", true},
	{6, "task_scope_open", "__tetra_task_scope_open_root_v1", false},
	{7, "task_scope_open_until", "__tetra_task_scope_open_root_until_v1", false},
	{8, "task_scope_open_child", "__tetra_task_scope_open_child_v1", false},
	{9, "task_scope_open_child_until", "__tetra_task_scope_open_child_until_v1", false},
	{10, "task_scope_cancel", "__tetra_task_scope_cancel_v1", false},
	{11, "task_scope_checkpoint", "__tetra_task_scope_checkpoint_v1", false},
	{12, "task_scope_finish", "__tetra_task_scope_finish_v1", false},
	{13, "generated_scope_unwind", "__tetra_task_scope_unwind_v1", false},
	{14, "task_spawn_with_payload", "__tetra_task_spawn_payload_scoped_v1", true},
	{15, "task_join", "__tetra_task_join_scoped_v1", true},
	{16, "task_join_until", "__tetra_task_join_until_scoped_v1", true},
	{17, "task_poll", "__tetra_task_poll_scoped_v1", true},
	{18, "task_cancel", "__tetra_task_cancel_scoped_v1", true},
	{19, "task_checkpoint", "__tetra_task_checkpoint_current_v1", false},
	{20, "generated_task_drop", "__tetra_task_drop_scoped_v1", false},
	{21, "monotonic_now", "__tetra_monotonic_now_v1", false},
}

func ActorTaskOperationsV1() []ActorTaskOperationV1 {
	return append([]ActorTaskOperationV1(nil), actorTaskOperationsV1[:]...)
}

func ActorTaskSignatureV1(name string) (Signature, bool) {
	for _, operation := range actorTaskOperationsV1 {
		if operation.Symbol == name {
			slots := 1 // The read-only ActorTaskRuntimeCallV1 pointer.
			if operation.CallerMemory {
				slots += 2
			}
			return Signature{ParamSlots: slots, ReturnSlots: 1}, true
		}
	}
	return Signature{}, false
}

// ActorRefV1 is a physical identity. Phantom message types belong to semantics.
// A route index is process-local and must never be serialized as a wire identity.
type ActorRefV1 struct {
	Slot       uint32
	Route      uint32
	Generation uint64
}

func (ref ActorRefV1) Validate() error {
	if ref.Slot == 0 || ref.Slot > ActorSlotLimitV1 ||
		ref.Route > ActorRouteLimitV1 || ref.Generation == 0 {
		return fmt.Errorf("actor full-v1: invalid reference identity")
	}
	return nil
}

func (ref ActorRefV1) MarshalBinary() ([ActorRefBytesV1]byte, error) {
	var out [ActorRefBytesV1]byte
	if err := ref.Validate(); err != nil {
		return out, err
	}
	binary.LittleEndian.PutUint32(out[0:4], ref.Slot)
	binary.LittleEndian.PutUint32(out[4:8], ref.Route)
	binary.LittleEndian.PutUint64(out[8:16], ref.Generation)
	return out, nil
}

func DecodeActorRefV1(data []byte) (ActorRefV1, error) {
	if len(data) != ActorRefBytesV1 {
		return ActorRefV1{}, fmt.Errorf("actor full-v1: reference must be 16 bytes")
	}
	ref := ActorRefV1{
		Slot:       binary.LittleEndian.Uint32(data[0:4]),
		Route:      binary.LittleEndian.Uint32(data[4:8]),
		Generation: binary.LittleEndian.Uint64(data[8:16]),
	}
	if err := ref.Validate(); err != nil {
		return ActorRefV1{}, err
	}
	return ref, nil
}

// TaskHandleV1 has no route and is distinct from ActorRefV1. Scope membership
// and affine ownership require semantic/runtime checks beyond these bytes.
type TaskHandleV1 struct {
	Slot       uint32
	Generation uint64
}

func (task TaskHandleV1) MarshalBinary() ([ActorRefBytesV1]byte, error) {
	return (ActorRefV1{Slot: task.Slot, Generation: task.Generation}).MarshalBinary()
}

func DecodeTaskHandleV1(data []byte) (TaskHandleV1, error) {
	ref, err := DecodeActorRefV1(data)
	if err != nil {
		return TaskHandleV1{}, err
	}
	if ref.Route != 0 {
		return TaskHandleV1{}, fmt.Errorf("actor full-v1: Task route must be zero")
	}
	return TaskHandleV1{Slot: ref.Slot, Generation: ref.Generation}, nil
}

// NextActorGenerationV1 never truncates or wraps. False requires slot retirement.
func NextActorGenerationV1(current uint64) (uint64, bool) {
	if current == 0 || current == math.MaxUint64 {
		return 0, false
	}
	return current + 1, true
}

// ActorDynamicLayoutV1 computes one present dynamic field. Zero-sized values
// still have a nonzero offset. An absent field must instead use offset zero.
func ActorDynamicLayoutV1(header, bytes, align uint64) (uint32, uint32, error) {
	if align == 0 || align&(align-1) != 0 {
		return 0, 0, fmt.Errorf("actor full-v1: invalid descriptor alignment")
	}
	if align < 8 {
		align = 8
	}
	if header == 0 || header > math.MaxUint32 || align > math.MaxUint32 {
		return 0, 0, fmt.Errorf("actor full-v1: dynamic layout overflow")
	}
	offset := (header + align - 1) & ^(align - 1)
	if offset > math.MaxUint32 || bytes > math.MaxUint32-offset {
		return 0, 0, fmt.Errorf("actor full-v1: dynamic layout overflow")
	}
	return uint32(offset), uint32(offset + bytes), nil
}
