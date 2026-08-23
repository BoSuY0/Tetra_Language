package actorsrt

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"
	"unsafe"
)

func TestTaskJoinWaiterLayoutContractMatchesRepositoryV1(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "contracts", "actors",
		"task-join-waiter-layout.v1.json",
	)
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, TaskJoinWaiterLayoutJSONV1()) {
		t.Fatal("TaskJoinWaiter layout contract is stale")
	}
}

func TestTaskJoinWaiterLayoutBootstrapAndFirstArmV1(t *testing.T) {
	if unsafe.Sizeof(TaskJoinWaiterV1{}) != TaskJoinWaiterBytesV1 ||
		TaskJoinWaiterAlignV1 != 64 || unsafe.Offsetof(TaskJoinWaiterV1{}.JoinGeneration) != 0 ||
		unsafe.Offsetof(TaskJoinWaiterV1{}.ReservedZero) != 80 {
		t.Fatal("TaskJoinWaiterV1 layout changed")
	}
	var waiter TaskJoinWaiterV1
	if err := InitializeTaskJoinWaiterV1(&waiter); err != nil {
		t.Fatal(err)
	}
	if waiter.JoinGeneration.Load() != 1 || !TaskJoinWaiterPayloadZeroV1(&waiter) {
		t.Fatal("TaskJoinWaiter bootstrap image is not generation one plus zero payload")
	}
	completion, _ := EncodeTaskCompletionWordV1(TaskResultEmptyV1, TaskWaitIdleV1, 1)
	var slot ActorSlotV1
	slot.CompletionWord.Store(completion)
	arm := validTaskJoinArmForTestV1()
	generation, err := waiter.ArmTaskJoinWaiterV1(&slot.CompletionWord, arm)
	if err != nil {
		t.Fatal(err)
	}
	if generation != 2 ||
		waiter.JoinGeneration.Load() != 2 ||
		waiter.TaskGeneration != arm.TaskGeneration {
		t.Fatalf("first arm = generation %d join %d task %d",
			generation, waiter.JoinGeneration.Load(), waiter.TaskGeneration)
	}
	_, waitState, epoch, ok := DecodeTaskCompletionWordV1(slot.CompletionWord.Load())
	if !ok || waitState != TaskWaitArmingV1 || epoch != 1 {
		t.Fatalf("completion after arm = %d/%d/%v", waitState, epoch, ok)
	}
}

func TestTaskJoinWaiterGenerationExhaustionRejectsBeforeMutationV1(t *testing.T) {
	var waiter TaskJoinWaiterV1
	waiter.JoinGeneration.Store(math.MaxUint64 - 1)
	completion, _ := EncodeTaskCompletionWordV1(TaskResultEmptyV1, TaskWaitIdleV1, 7)
	var slot ActorSlotV1
	slot.CompletionWord.Store(completion)
	before := slot.CompletionWord.Load()
	arm := validTaskJoinArmForTestV1()
	arm.Recoverable = true
	if _, err := waiter.ArmTaskJoinWaiterV1(&slot.CompletionWord, arm); err == nil ||
		slot.CompletionWord.Load() != before || waiter.JoinGeneration.Load() != math.MaxUint64-1 ||
		!TaskJoinWaiterPayloadZeroV1(&waiter) {
		t.Fatal("recoverable arm at MAX-1 changed completion or component bytes")
	}
	arm.Recoverable = false
	arm.TerminalBlocking = true
	arm.DeadlineNS = 0
	arm.CompletionEpoch = 7
	if generation, err := waiter.ArmTaskJoinWaiterV1(&slot.CompletionWord, arm); err != nil ||
		generation != math.MaxUint64 {
		t.Fatalf("terminal final arm = %d, %v", generation, err)
	}
}

func TestTaskJoinWaiterTerminalBlockingRejectsTimeoutV1(t *testing.T) {
	var waiter TaskJoinWaiterV1
	if err := InitializeTaskJoinWaiterV1(&waiter); err != nil {
		t.Fatal(err)
	}
	completion, _ := EncodeTaskCompletionWordV1(TaskResultEmptyV1, TaskWaitIdleV1, 1)
	var slot ActorSlotV1
	slot.CompletionWord.Store(completion)
	arm := validTaskJoinArmForTestV1()
	arm.Recoverable = false
	arm.TerminalBlocking = true
	if _, err := waiter.ArmTaskJoinWaiterV1(&slot.CompletionWord, arm); err == nil ||
		slot.CompletionWord.Load() != completion || waiter.JoinGeneration.Load() != 1 ||
		!TaskJoinWaiterPayloadZeroV1(&waiter) {
		t.Fatal("terminal blocking arm accepted a timeout or changed state")
	}
}

func TestTaskJoinWaiterClearingIsSoleCleanupLeaseV1(t *testing.T) {
	var waiter TaskJoinWaiterV1
	if err := InitializeTaskJoinWaiterV1(&waiter); err != nil {
		t.Fatal(err)
	}
	completion, _ := EncodeTaskCompletionWordV1(TaskResultReadyV1, TaskWaitNotifiedV1, 3)
	var slot ActorSlotV1
	slot.CompletionWord.Store(completion)
	waiter.TaskSlotPtr = 0x1000
	waiter.TaskGeneration = 9
	clearing, err := waiter.ClaimTaskJoinCleanupV1(&slot.CompletionWord, completion)
	if err != nil {
		t.Fatal(err)
	}
	_, state, _, _ := DecodeTaskCompletionWordV1(clearing)
	if state != TaskWaitClearingV1 {
		t.Fatalf("cleanup state = %d", state)
	}
	if err := waiter.FinishTaskJoinCleanupV1(&slot.CompletionWord, clearing); err != nil {
		t.Fatal(err)
	}
	result, state, epoch, ok := DecodeTaskCompletionWordV1(slot.CompletionWord.Load())
	if !ok || result != TaskResultReadyV1 || state != TaskWaitIdleV1 || epoch != 3 ||
		waiter.JoinGeneration.Load() != 1 || !TaskJoinWaiterPayloadZeroV1(&waiter) {
		t.Fatalf("cleanup result = %d/%d/%d/%v join=%d payload-zero=%v", result, state,
			epoch, ok, waiter.JoinGeneration.Load(), TaskJoinWaiterPayloadZeroV1(&waiter))
	}
	parked, _ := EncodeTaskCompletionWordV1(TaskResultReadyV1, TaskWaitParkedV1, 4)
	slot.CompletionWord.Store(parked)
	if _, err := waiter.ClaimTaskJoinCleanupV1(&slot.CompletionWord, parked); err == nil ||
		slot.CompletionWord.Load() != parked {
		t.Fatal("PARKED entered CLEARING")
	}
}

func validTaskJoinArmForTestV1() TaskJoinArmV1 {
	return TaskJoinArmV1{
		TaskSlotPtr:          0x1000,
		TaskGeneration:       5,
		CompletionEpoch:      1,
		DeadlineNS:           99,
		OwnerActorSlotPtr:    0x2000,
		OwnerActorGeneration: 7,
		OwnerWorkerHandle:    0x3000,
		ResultPtr:            0x4000,
		ResultBytes:          32,
		Recoverable:          true,
	}
}
