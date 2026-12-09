package actorsrt

import (
	"math"
	"testing"
	"unsafe"
)

func TestActorSlotLayoutAndReservedZeroV1(t *testing.T) {
	if unsafe.Sizeof(ActorSlotV1{}) != ActorSlotBytesV1 || ActorSlotAlignV1 != 64 {
		t.Fatalf("ActorSlotV1 shape = %d/%d", unsafe.Sizeof(ActorSlotV1{}), ActorSlotAlignV1)
	}
	if unsafe.Offsetof(ActorSlotV1{}.WaiterWord) != 96 ||
		unsafe.Offsetof(ActorSlotV1{}.CompletionWord) != 360 ||
		unsafe.Offsetof(ActorSlotV1{}.WaitTarget) != 480 ||
		unsafe.Sizeof(ActorWaitTargetV1{}) != 32 {
		t.Fatal("ActorSlotV1 authority offsets changed")
	}
	var slot ActorSlotV1
	if err := ValidateActorSlotReservedZeroV1(&slot); err != nil {
		t.Fatal(err)
	}
	slot.MailboxCountReservedZero[7] = 1
	if err := ValidateActorSlotReservedZeroV1(&slot); err == nil {
		t.Fatal("accepted a nonzero reserved ActorSlot byte")
	}
}

func TestActorSlotWaitKindTargetAndGenerationV1(t *testing.T) {
	var slot ActorSlotV1
	idle, err := EncodeActorWaiterWordV1(ActorWaitIdleV1, ActorWaitNoneV1, 1)
	if err != nil {
		t.Fatal(err)
	}
	slot.WaiterWord.Store(idle)
	target := ActorWaitTargetV1{
		TargetPlusOne:    7,
		TargetKind:       uint32(ActorWaitTaskJoinV1),
		TargetGeneration: 11,
		WaiterGeneration: 2,
		ObservedEpoch:    9,
	}
	armed, err := slot.ArmActorWaitV1(ActorWaitTaskJoinV1, target)
	if err != nil {
		t.Fatal(err)
	}
	state, kind, generation, ok := DecodeActorWaiterWordV1(armed)
	if !ok || state != ActorWaitArmingV1 || kind != ActorWaitTaskJoinV1 || generation != 2 {
		t.Fatalf("armed waiter = %d/%d/%d/%v", state, kind, generation, ok)
	}
	wrong := target
	wrong.ObservedEpoch++
	if err := slot.NotifyActorWaitV1(armed, wrong); err == nil || slot.WaiterWord.Load() != armed {
		t.Fatal("target substitution mutated the waiter")
	}
	if err := slot.NotifyActorWaitV1(armed, target); err != nil {
		t.Fatal(err)
	}
	notified := slot.WaiterWord.Load()
	if err := slot.ClearActorWaitV1(notified, target); err != nil {
		t.Fatal(err)
	}
	state, kind, generation, ok = DecodeActorWaiterWordV1(slot.WaiterWord.Load())
	if !ok || state != ActorWaitIdleV1 || kind != ActorWaitNoneV1 || generation != 2 ||
		slot.WaitTarget != (ActorWaitTargetV1{}) {
		t.Fatalf("cleared waiter = %d/%d/%d/%v target=%#v", state, kind, generation, ok, slot.WaitTarget)
	}

	mailboxIdle, _ := EncodeActorWaiterWordV1(ActorWaitIdleV1, ActorWaitNoneV1, 4)
	slot.WaiterWord.Store(mailboxIdle)
	if _, err := slot.ArmActorWaitV1(
		ActorWaitMailboxV1,
		ActorWaitTargetV1{TargetPlusOne: 1},
	); err == nil {
		t.Fatal("MAILBOX accepted a nonzero target")
	}
	exhausted, _ := EncodeActorWaiterWordV1(ActorWaitIdleV1, ActorWaitNoneV1, (uint64(1)<<60)-1)
	slot.WaiterWord.Store(exhausted)
	if _, err := slot.ArmActorWaitV1(ActorWaitMailboxV1, ActorWaitTargetV1{}); err == nil {
		t.Fatal("waiter generation wrapped")
	}
}

func TestActorSlotLifecycleUsesFullWordCASV1(t *testing.T) {
	var slot ActorSlotV1
	free, err := EncodeActorLifecycleWordV1(ActorLifecycleFreeV1, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	initializing, _ := EncodeActorLifecycleWordV1(ActorLifecycleInitializingV1, 0, 1)
	slot.LifecycleWord.Store(free)
	if err := slot.CompareAndSwapLifecycleV1(free|(1<<5), initializing); err == nil ||
		slot.LifecycleWord.Load() != free {
		t.Fatal("partial lifecycle authority changed the word")
	}
	if err := slot.CompareAndSwapLifecycleV1(free, initializing); err != nil {
		t.Fatal(err)
	}
	if _, err := EncodeActorLifecycleWordV1(ActorLifecycleFreeV1, 0, 0); err == nil {
		t.Fatal("accepted zero lifecycle generation")
	}
	if _, err := EncodeActorLifecycleWordV1(ActorLifecycleFreeV1, 0, uint64(1)<<48); err == nil {
		t.Fatal("accepted overflowing lifecycle generation")
	}
	if _, err := EncodeActorWaiterWordV1(
		ActorWaitIdleV1,
		ActorWaitNoneV1,
		math.MaxUint64,
	); err == nil {
		t.Fatal("accepted overflowing waiter generation")
	}
}

func TestActorSlotLifecycleRejectsDirectCleanupAndUsesExactGenerationV1(t *testing.T) {
	workerOne := uint16(1 << 9)
	queuedTerminal := uint16(1<<4 | 1<<6 | 1<<7)
	cleanupRunningFlags := uint16(1<<6 | 1<<7 | 1<<8 | 1<<9)
	running, err := EncodeActorLifecycleWordV1(ActorLifecycleRunningV1, workerOne, 7)
	if err != nil {
		t.Fatal(err)
	}
	directCleanup, err := EncodeActorLifecycleWordV1(
		ActorLifecycleCleanupRunningV1,
		cleanupRunningFlags,
		7,
	)
	if err != nil {
		t.Fatal(err)
	}
	var slot ActorSlotV1
	slot.LifecycleWord.Store(running)
	if err := slot.CompareAndSwapLifecycleV1(running, directCleanup); err == nil ||
		slot.LifecycleWord.Load() != running {
		t.Fatal("RUNNING entered CLEANUP_RUNNING directly")
	}
	cleanupScheduled, err := EncodeActorLifecycleWordV1(
		ActorLifecycleCleanupScheduledV1,
		queuedTerminal,
		7,
	)
	if err != nil {
		t.Fatal(err)
	}
	runningTerminal, err := EncodeActorLifecycleWordV1(
		ActorLifecycleRunningV1,
		workerOne|1<<6|1<<7,
		7,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := slot.CompareAndSwapLifecycleV1(running, runningTerminal); err != nil {
		t.Fatal(err)
	}
	if err := slot.CompareAndSwapLifecycleV1(runningTerminal, cleanupScheduled); err != nil {
		t.Fatal(err)
	}
	cleanupRunning, err := EncodeActorLifecycleWordV1(
		ActorLifecycleCleanupRunningV1,
		cleanupRunningFlags,
		8,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := slot.CompareAndSwapLifecycleV1(cleanupScheduled, cleanupRunning); err != nil {
		t.Fatal(err)
	}
	if err := slot.CompareAndSwapLifecycleV1(cleanupRunning, cleanupScheduled); err == nil {
		t.Fatal("CLEANUP_RUNNING reused an old activation generation")
	}
	cleanupScheduledNext, err := EncodeActorLifecycleWordV1(
		ActorLifecycleCleanupScheduledV1,
		queuedTerminal,
		8,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := slot.CompareAndSwapLifecycleV1(cleanupRunning, cleanupScheduledNext); err != nil {
		t.Fatal(err)
	}
	ready, err := EncodeActorLifecycleWordV1(ActorLifecycleTaskFinalizeReadyV1, 1<<6|1<<7, 11)
	if err != nil {
		t.Fatal(err)
	}
	taskFinalizingSame, err := EncodeActorLifecycleWordV1(
		ActorLifecycleTaskFinalizingV1,
		1<<6|1<<7|workerOne,
		11,
	)
	if err != nil {
		t.Fatal(err)
	}
	slot.LifecycleWord.Store(ready)
	if err := slot.CompareAndSwapLifecycleV1(ready, taskFinalizingSame); err == nil {
		t.Fatal("TASK_FINALIZE_READY entered TASK_FINALIZING without advancing generation")
	}
	taskFinalizingNext, err := EncodeActorLifecycleWordV1(
		ActorLifecycleTaskFinalizingV1,
		1<<6|1<<7|workerOne,
		12,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := slot.CompareAndSwapLifecycleV1(ready, taskFinalizingNext); err != nil {
		t.Fatal(err)
	}
	if _, err := EncodeActorLifecycleWordV1(ActorLifecycleReadyV1, 1<<4, 1); err == nil {
		t.Fatal("READY accepted a queued flag")
	}
}

func TestActorSlotLifecycleRejectsFlagRegressionAndTerminalBypassV1(t *testing.T) {
	workerOne := uint16(1 << 9)
	terminal := uint16(1<<6 | 1<<7)
	runningTerminal, err := EncodeActorLifecycleWordV1(
		ActorLifecycleRunningV1,
		workerOne|terminal,
		21,
	)
	if err != nil {
		t.Fatal(err)
	}
	runningRegressed, err := EncodeActorLifecycleWordV1(ActorLifecycleRunningV1, workerOne, 21)
	if err != nil {
		t.Fatal(err)
	}
	var slot ActorSlotV1
	slot.LifecycleWord.Store(runningTerminal)
	if err := slot.CompareAndSwapLifecycleV1(runningTerminal, runningRegressed); err == nil ||
		slot.LifecycleWord.Load() != runningTerminal {
		t.Fatal("same-state lifecycle transition cleared terminal intent")
	}
	if _, err := EncodeActorLifecycleWordV1(
		ActorLifecycleCleanupRunningV1,
		1<<8|workerOne,
		23,
	); err == nil {
		t.Fatal("cleanup state accepted no terminal intent")
	}
	scheduledTerminal, err := EncodeActorLifecycleWordV1(
		ActorLifecycleScheduledV1,
		1<<4|terminal,
		24,
	)
	if err != nil {
		t.Fatal(err)
	}
	runningAfterTerminal, err := EncodeActorLifecycleWordV1(
		ActorLifecycleRunningV1,
		workerOne|terminal,
		25,
	)
	if err != nil {
		t.Fatal(err)
	}
	slot.LifecycleWord.Store(scheduledTerminal)
	if err := slot.CompareAndSwapLifecycleV1(scheduledTerminal, runningAfterTerminal); err == nil ||
		slot.LifecycleWord.Load() != scheduledTerminal {
		t.Fatal("terminal SCHEDULED work resumed normal execution")
	}
}

func TestActorSlotSharedRegistryRejects4097thBeforeMutationV1(t *testing.T) {
	registry, err := NewActorTaskRegistryV1(1)
	if err != nil {
		t.Fatal(err)
	}
	for ordinal := uint32(0); ordinal < ActorTaskRecordCountV1; ordinal++ {
		kind := ActorSlotKindActorV1
		if ordinal%2 != 0 {
			kind = ActorSlotKindTaskV1
		}
		gotOrdinal, generation, reserveErr := registry.ReserveSlotV1(kind)
		if reserveErr != nil {
			t.Fatalf("reserve %d: %v", ordinal, reserveErr)
		}
		if gotOrdinal != ordinal || generation != 1 {
			t.Fatalf("reserve %d = ordinal %d generation %d", ordinal, gotOrdinal, generation)
		}
	}
	nextBefore := registry.nextOrdinal
	if _, _, err := registry.ReserveSlotV1(ActorSlotKindActorV1); err == nil {
		t.Fatal("the 4,097th combined Actor/Task slot succeeded")
	}
	if registry.nextOrdinal != nextBefore {
		t.Fatal("capacity rejection changed the round-robin cursor")
	}
	for ordinal := uint32(0); ordinal < ActorTaskRecordCountV1; ordinal++ {
		record, recordErr := registry.RecordV1(ordinal)
		if recordErr != nil {
			t.Fatal(recordErr)
		}
		state, _, _, ok := DecodeActorLifecycleWordV1(record.Slot.LifecycleWord.Load())
		if !ok || state != ActorLifecycleInitializingV1 {
			t.Fatalf("slot %d changed after capacity rejection", ordinal)
		}
	}
}

func TestActorSlotFullGenerationDoesNotAliasActivationGenerationV1(t *testing.T) {
	registry, err := NewActorTaskRegistryV1(1)
	if err != nil {
		t.Fatal(err)
	}
	record, err := registry.RecordV1(0)
	if err != nil {
		t.Fatal(err)
	}
	wantGeneration := uint64(1)<<60 | 17
	record.Slot.Generation = wantGeneration
	free, err := EncodeActorLifecycleWordV1(ActorLifecycleFreeV1, 0, 19)
	if err != nil {
		t.Fatal(err)
	}
	record.Slot.LifecycleWord.Store(free)
	ordinal, generation, err := registry.ReserveSlotV1(ActorSlotKindActorV1)
	if err != nil {
		t.Fatal(err)
	}
	if ordinal != 0 || generation != wantGeneration {
		t.Fatalf("full slot generation aliased activation generation: %d/%d", ordinal, generation)
	}
	_, _, activationGeneration, ok := DecodeActorLifecycleWordV1(record.Slot.LifecycleWord.Load())
	if !ok || activationGeneration != 19 {
		t.Fatalf("activation generation = %d/%v", activationGeneration, ok)
	}
}

func TestActorSlotLifecycleRetiresBeforeFullGenerationWrapV1(t *testing.T) {
	registry, err := NewActorTaskRegistryV1(1)
	if err != nil {
		t.Fatal(err)
	}
	record, err := registry.RecordV1(0)
	if err != nil {
		t.Fatal(err)
	}
	record.Slot.Generation = math.MaxUint64
	closed, err := EncodeActorLifecycleWordV1(ActorLifecycleClosedV1, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	record.Slot.LifecycleWord.Store(closed)
	if err := registry.recycleClosedSlotV1(0, math.MaxUint64); err != nil {
		t.Fatal(err)
	}
	state, _, activationGeneration, ok := DecodeActorLifecycleWordV1(
		record.Slot.LifecycleWord.Load(),
	)
	if !ok || state != ActorLifecycleRetiredV1 || activationGeneration != 1 ||
		record.Slot.Generation != math.MaxUint64 {
		t.Fatalf("exhausted slot = state %d activation %d generation %d valid %v",
			state, activationGeneration, record.Slot.Generation, ok)
	}
}
