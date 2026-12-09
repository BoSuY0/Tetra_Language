package actorsrt

import (
	"fmt"
	"math"
	"sync/atomic"
	"unsafe"
)

const (
	TaskJoinWaiterBytesV1  = 128
	TaskJoinWaiterAlignV1  = 64
	TaskJoinWaiterOffsetV1 = 512
)

const taskJoinWaiterLayoutJSONV1 = "" +
	"{\"align_bytes\":64,\"component_offset\":512,\"fields\":[{\"name\":\"join_generat" +
	"ion\",\"offset_bytes\":0,\"size_bytes\":8,\"type\":\"atomic_u64\"},{\"name\":\"task_" +
	"slot_ptr\",\"offset_bytes\":8,\"size_bytes\":8,\"type\":\"u64\"},{\"name\":\"task_ge" +
	"neration\",\"offset_bytes\":16,\"size_bytes\":8,\"type\":\"u64\"},{\"name\":\"comple" +
	"tion_epoch\",\"offset_bytes\":24,\"size_bytes\":8,\"type\":\"u64\"},{\"name\":\"dead" +
	"line_ns\",\"offset_bytes\":32,\"size_bytes\":8,\"type\":\"u64\"},{\"name\":\"owner_a" +
	"ctor_slot_ptr\",\"offset_bytes\":40,\"size_bytes\":8,\"type\":\"u64\"},{\"name\":\"o" +
	"wner_actor_generation\",\"offset_bytes\":48,\"size_bytes\":8,\"type\":\"u64\"},{\"" +
	"name\":\"owner_worker_handle\",\"offset_bytes\":56,\"size_bytes\":8,\"type\":\"u64" +
	"\"},{\"name\":\"result_ptr\",\"offset_bytes\":64,\"size_bytes\":8,\"type\":\"u64\"},{" +
	"\"name\":\"result_bytes\",\"offset_bytes\":72,\"size_bytes\":8,\"type\":\"u64\"},{\"n" +
	"ame\":\"reserved_zero\",\"offset_bytes\":80,\"size_bytes\":48,\"type\":\"bytes48\"}" +
	"],\"generation\":{\"bootstrap\":1,\"first_arm\":2,\"wrap_forbidden\":true,\"zero_" +
	"forbidden\":true},\"schema\":\"tetra.actor.task-join-waiter-layout.v1\",\"size" +
	"_bytes\":128,\"target\":\"linux-x64\",\"version\":1,\"wait_states\":[\"IDLE\",\"ARMI" +
	"NG\",\"PARKED\",\"NOTIFIED\",\"TIMED_OUT\",\"CANCELED\",\"SNAPSHOTTING\",\"CLEARING\"" +
	"]}"

func TaskJoinWaiterLayoutJSONV1() []byte {
	return []byte(taskJoinWaiterLayoutJSONV1)
}

// TaskJoinWaiterV1 is the one persistent join component in an Actor/Task
// composite row. JoinGeneration is never cleared with the payload.
type TaskJoinWaiterV1 struct {
	JoinGeneration       atomic.Uint64
	TaskSlotPtr          uint64
	TaskGeneration       uint64
	CompletionEpoch      uint64
	DeadlineNS           uint64
	OwnerActorSlotPtr    uint64
	OwnerActorGeneration uint64
	OwnerWorkerHandle    uint64
	ResultPtr            uint64
	ResultBytes          uint64
	ReservedZero         [48]byte
}

type TaskJoinArmV1 struct {
	TaskSlotPtr          uint64
	TaskGeneration       uint64
	CompletionEpoch      uint64
	DeadlineNS           uint64
	OwnerActorSlotPtr    uint64
	OwnerActorGeneration uint64
	OwnerWorkerHandle    uint64
	ResultPtr            uint64
	ResultBytes          uint64
	Recoverable          bool
	TerminalBlocking     bool
}

var (
	_ [TaskJoinWaiterBytesV1 - int(unsafe.Sizeof(TaskJoinWaiterV1{}))]byte
	_ [int(unsafe.Sizeof(TaskJoinWaiterV1{})) - TaskJoinWaiterBytesV1]byte
	_ [8 - int(unsafe.Offsetof(TaskJoinWaiterV1{}.TaskSlotPtr))]byte
	_ [int(unsafe.Offsetof(TaskJoinWaiterV1{}.TaskSlotPtr)) - 8]byte
	_ [80 - int(unsafe.Offsetof(TaskJoinWaiterV1{}.ReservedZero))]byte
	_ [int(unsafe.Offsetof(TaskJoinWaiterV1{}.ReservedZero)) - 80]byte
)

func InitializeTaskJoinWaiterV1(waiter *TaskJoinWaiterV1) error {
	if waiter == nil || waiter.JoinGeneration.Load() != 0 || !TaskJoinWaiterPayloadZeroV1(waiter) {
		return fmt.Errorf("TaskJoinWaiter bootstrap requires one zero component")
	}
	waiter.JoinGeneration.Store(1)
	return nil
}

func TaskJoinWaiterPayloadZeroV1(waiter *TaskJoinWaiterV1) bool {
	if waiter == nil || waiter.TaskSlotPtr != 0 || waiter.TaskGeneration != 0 ||
		waiter.CompletionEpoch != 0 || waiter.DeadlineNS != 0 ||
		waiter.OwnerActorSlotPtr != 0 || waiter.OwnerActorGeneration != 0 ||
		waiter.OwnerWorkerHandle != 0 || waiter.ResultPtr != 0 || waiter.ResultBytes != 0 {
		return false
	}
	for _, value := range waiter.ReservedZero {
		if value != 0 {
			return false
		}
	}
	return true
}

func (waiter *TaskJoinWaiterV1) ArmTaskJoinWaiterV1(
	completion *atomic.Uint64,
	arm TaskJoinArmV1,
) (uint64, error) {
	if waiter == nil || completion == nil || !validTaskJoinArmV1(arm) ||
		!TaskJoinWaiterPayloadZeroV1(waiter) {
		return 0, fmt.Errorf("TaskJoinWaiter arm identity or idle payload is invalid")
	}
	currentGeneration := waiter.JoinGeneration.Load()
	if currentGeneration == 0 || currentGeneration == math.MaxUint64 ||
		(currentGeneration == math.MaxUint64-1 && (!arm.TerminalBlocking || arm.Recoverable)) {
		return 0, fmt.Errorf("TaskJoinWaiter generation is exhausted for this wait")
	}
	if arm.TerminalBlocking && (arm.Recoverable || arm.DeadlineNS != 0) {
		return 0, fmt.Errorf("TaskJoinWaiter terminal wait must be non-timeout and blocking")
	}
	oldCompletion := completion.Load()
	result, waitState, epoch, ok := DecodeTaskCompletionWordV1(oldCompletion)
	if !ok || waitState != TaskWaitIdleV1 || epoch != arm.CompletionEpoch {
		return 0, fmt.Errorf("Task completion wait axis is not matching IDLE")
	}
	newCompletion, _ := EncodeTaskCompletionWordV1(result, TaskWaitArmingV1, epoch)
	if !completion.CompareAndSwap(oldCompletion, newCompletion) {
		return 0, fmt.Errorf("Task completion IDLE-to-ARMING CAS lost")
	}
	nextGeneration := currentGeneration + 1
	waiter.JoinGeneration.Store(nextGeneration)
	waiter.TaskSlotPtr = arm.TaskSlotPtr
	waiter.TaskGeneration = arm.TaskGeneration
	waiter.CompletionEpoch = arm.CompletionEpoch
	waiter.DeadlineNS = arm.DeadlineNS
	waiter.OwnerActorSlotPtr = arm.OwnerActorSlotPtr
	waiter.OwnerActorGeneration = arm.OwnerActorGeneration
	waiter.OwnerWorkerHandle = arm.OwnerWorkerHandle
	waiter.ResultPtr = arm.ResultPtr
	waiter.ResultBytes = arm.ResultBytes
	return nextGeneration, nil
}

func validTaskJoinArmV1(arm TaskJoinArmV1) bool {
	if arm.TaskSlotPtr == 0 || arm.TaskGeneration == 0 || arm.CompletionEpoch == 0 ||
		arm.OwnerActorSlotPtr == 0 || arm.OwnerActorGeneration == 0 ||
		arm.OwnerWorkerHandle == 0 || (arm.ResultBytes != 0 && arm.ResultPtr == 0) {
		return false
	}
	if arm.Recoverable && arm.DeadlineNS == 0 {
		return false
	}
	return true
}

func (waiter *TaskJoinWaiterV1) ClaimTaskJoinCleanupV1(
	completion *atomic.Uint64,
	expected uint64,
) (uint64, error) {
	if waiter == nil || completion == nil || waiter.JoinGeneration.Load() == 0 ||
		completion.Load() != expected {
		return 0, fmt.Errorf("TaskJoinWaiter cleanup authority mismatch")
	}
	result, state, epoch, ok := DecodeTaskCompletionWordV1(expected)
	if !ok || (state != TaskWaitArmingV1 && state != TaskWaitNotifiedV1 &&
		state != TaskWaitTimedOutV1 && state != TaskWaitCanceledV1) {
		return 0, fmt.Errorf("TaskJoinWaiter state cannot enter CLEARING")
	}
	clearing, _ := EncodeTaskCompletionWordV1(result, TaskWaitClearingV1, epoch)
	if !completion.CompareAndSwap(expected, clearing) {
		return 0, fmt.Errorf("TaskJoinWaiter cleanup lease CAS lost")
	}
	return clearing, nil
}

func (waiter *TaskJoinWaiterV1) FinishTaskJoinCleanupV1(
	completion *atomic.Uint64,
	clearing uint64,
) error {
	if waiter == nil || completion == nil || waiter.JoinGeneration.Load() == 0 ||
		completion.Load() != clearing {
		return fmt.Errorf("TaskJoinWaiter CLEARING authority mismatch")
	}
	result, state, epoch, ok := DecodeTaskCompletionWordV1(clearing)
	if !ok || state != TaskWaitClearingV1 {
		return fmt.Errorf("TaskJoinWaiter cleanup requires CLEARING")
	}
	waiter.clearPayloadV1()
	current := clearing
	currentResult := result
	for attempt := 0; attempt < 3; attempt++ {
		idle, _ := EncodeTaskCompletionWordV1(currentResult, TaskWaitIdleV1, epoch)
		if completion.CompareAndSwap(current, idle) {
			return nil
		}
		observed := completion.Load()
		nextResult, nextState, nextEpoch, valid := DecodeTaskCompletionWordV1(observed)
		if !valid || nextState != TaskWaitClearingV1 || nextEpoch != epoch ||
			!compatibleTaskJoinCleanupAdvanceV1(currentResult, nextResult) {
			return fmt.Errorf("TaskJoinWaiter CLEARING changed incompatibly")
		}
		current = observed
		currentResult = nextResult
	}
	return fmt.Errorf("TaskJoinWaiter cleanup exceeded three CAS attempts")
}

func compatibleTaskJoinCleanupAdvanceV1(from, to TaskResultStateV1) bool {
	return (from == TaskResultEmptyV1 && to == TaskResultBuildingV1) ||
		(from == TaskResultBuildingV1 && to == TaskResultReadyV1)
}

func (waiter *TaskJoinWaiterV1) clearPayloadV1() {
	waiter.TaskSlotPtr = 0
	waiter.TaskGeneration = 0
	waiter.CompletionEpoch = 0
	waiter.DeadlineNS = 0
	waiter.OwnerActorSlotPtr = 0
	waiter.OwnerActorGeneration = 0
	waiter.OwnerWorkerHandle = 0
	waiter.ResultPtr = 0
	waiter.ResultBytes = 0
	waiter.ReservedZero = [48]byte{}
}
