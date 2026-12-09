package actorsrt

import (
	"bytes"
	"errors"
	"testing"
)

func TestTerminalPublicationSupportsEventFirstAndResultFirstV1(t *testing.T) {
	runtime := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, runtime)
	root := openStructuredTestRootV1(t, runtime)
	firstGeneration := admitStructuredTestTaskV1(t, runtime, root, 1, false)
	if err := runtime.PublishTaskTerminalWorkV1(1, firstGeneration); err != nil {
		t.Fatal(err)
	}
	firstBuilder, err := runtime.BeginTaskTerminalPublicationV1(
		TaskTerminalPublicationV1{
			TaskSlot:       1,
			TaskGeneration: firstGeneration,
			ResultBytes:    []byte("event-first"),
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.PublishTaskTerminalEventV1(firstBuilder); err != nil {
		t.Fatal(err)
	}
	processed, err := runtime.DrainTaskEventsV1(
		0,
		structuredTestOwnerGenerationV1,
		TaskScopeEventQuantumV1,
	)
	if err != nil || processed != 0 {
		t.Fatalf("BUILDING event drain = %d, %v", processed, err)
	}
	if err := runtime.PublishTaskResultReadyV1(firstBuilder); err != nil {
		t.Fatal(err)
	}
	if err := runtime.FinishTaskTerminalPublicationV1(firstBuilder); err != nil {
		t.Fatal(err)
	}
	processed, err = runtime.DrainTaskEventsV1(
		0,
		structuredTestOwnerGenerationV1,
		TaskScopeEventQuantumV1,
	)
	if err != nil || processed != 1 {
		t.Fatalf("event-first final drain = %d, %v", processed, err)
	}

	secondGeneration := admitStructuredTestTaskV1(t, runtime, root, 2, false)
	if err := runtime.PublishTaskTerminalWorkV1(2, secondGeneration); err != nil {
		t.Fatal(err)
	}
	secondBuilder, err := runtime.BeginTaskTerminalPublicationV1(
		TaskTerminalPublicationV1{
			TaskSlot:       2,
			TaskGeneration: secondGeneration,
			ResultBytes:    []byte("result-first"),
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.PublishTaskResultReadyV1(secondBuilder); err != nil {
		t.Fatal(err)
	}
	if err := runtime.PublishTaskTerminalEventV1(secondBuilder); err != nil {
		t.Fatal(err)
	}
	if err := runtime.FinishTaskTerminalPublicationV1(secondBuilder); err != nil {
		t.Fatal(err)
	}
	snapshot, err := runtime.TaskResultSnapshotV1(2, secondGeneration)
	if err != nil || snapshot.ResultState != TaskResultReadyV1 ||
		!snapshot.EventPublished || !snapshot.ResultPublished || !snapshot.TerminalClosed {
		t.Fatalf("result-first snapshot = %+v, %v", snapshot, err)
	}
}

func TestResultTeardownRestoresReadyOnBackpressureAndClaimsOnceV1(t *testing.T) {
	runtime := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, runtime)
	root := openStructuredTestRootV1(t, runtime)
	taskGeneration := admitStructuredTestTaskV1(t, runtime, root, 4, false)
	publishStructuredTestTerminalV1(
		t,
		runtime,
		4,
		taskGeneration,
		[]byte("affine-result"),
	)
	beforeResult, err := runtime.TaskResultSnapshotV1(4, taskGeneration)
	if err != nil {
		t.Fatal(err)
	}
	beforeMembership, err := runtime.MembershipSnapshotV1(4, taskGeneration)
	if err != nil {
		t.Fatal(err)
	}
	output := bytes.Repeat([]byte{0xaa}, len("affine-result"))
	if err := runtime.JoinTaskResultV1(
		4,
		taskGeneration,
		output,
		TaskResultTransferBusyV1,
	); !errors.Is(err, ErrTaskResultBusyV1) {
		t.Fatalf("BUSY result = %v", err)
	}
	afterBusy, err := runtime.TaskResultSnapshotV1(4, taskGeneration)
	if err != nil || afterBusy != beforeResult ||
		!bytes.Equal(output, bytes.Repeat([]byte{0xaa}, len(output))) {
		t.Fatal("BUSY changed result state or destination")
	}
	if err := runtime.JoinTaskResultV1(
		4,
		taskGeneration,
		output,
		TaskResultTransferBudgetV1,
	); !errors.Is(err, ErrTaskResultBudgetV1) {
		t.Fatalf("BUDGET result = %v", err)
	}
	afterMembership, err := runtime.MembershipSnapshotV1(4, taskGeneration)
	if err != nil || afterMembership != beforeMembership {
		t.Fatal("recoverable pressure changed membership authority")
	}
	if err := runtime.JoinTaskResultV1(
		4,
		taskGeneration,
		output,
		TaskResultTransferOKV1,
	); err != nil {
		t.Fatal(err)
	}
	if string(output) != "affine-result" {
		t.Fatalf("joined bytes = %q", output)
	}
	if err := runtime.JoinTaskResultV1(
		4,
		taskGeneration,
		output,
		TaskResultTransferOKV1,
	); !errors.Is(err, ErrStructuredScopeStaleV1) {
		t.Fatalf("duplicate join = %v", err)
	}
	scope, err := runtime.ScopeSnapshotV1(root, structuredTestOwnerGenerationV1)
	if err != nil || scope.ResultReservationCount != 0 {
		t.Fatalf("result reservation after join = %+v, %v", scope, err)
	}
}

func TestReservationCounterAutoDropReleasesExactlyOnceV1(t *testing.T) {
	runtime := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, runtime)
	root := openStructuredTestRootV1(t, runtime)
	taskGeneration := admitStructuredTestTaskV1(t, runtime, root, 8, true)
	publishStructuredTestTerminalV1(
		t,
		runtime,
		8,
		taskGeneration,
		[]byte("drop-me"),
	)
	if err := runtime.DropTaskResultV1(8, taskGeneration); err != nil {
		t.Fatal(err)
	}
	if err := runtime.DropTaskResultV1(
		8,
		taskGeneration,
	); !errors.Is(err, ErrStructuredScopeStaleV1) {
		t.Fatalf("duplicate drop = %v", err)
	}
	scope, err := runtime.ScopeSnapshotV1(root, structuredTestOwnerGenerationV1)
	if err != nil || scope.ResultReservationCount != 0 ||
		runtime.memberships[8].TaskResultReserved != 0 {
		t.Fatalf("auto-drop reservation state = %+v, %v", scope, err)
	}
}

func TestResultTeardownDomainCloseRetriesPreserveRequestV1(t *testing.T) {
	runtime := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, runtime)
	root := openStructuredTestRootV1(t, runtime)
	taskGeneration := admitStructuredTestTaskV1(t, runtime, root, 10, false)
	publishStructuredTestTerminalV1(
		t,
		runtime,
		10,
		taskGeneration,
		[]byte("close"),
	)
	if err := runtime.JoinTaskResultV1(
		10,
		taskGeneration,
		make([]byte, len("close")),
		TaskResultTransferOKV1,
	); err != nil {
		t.Fatal(err)
	}
	for _, status := range []TaskDomainCloseStatusV1{
		TaskDomainCloseBusyV1,
		TaskDomainCloseNotEmptyV1,
	} {
		if err := runtime.TryCloseTaskDomainV1(
			10,
			taskGeneration,
			status,
		); !errors.Is(err, ErrTaskDomainClosePendingV1) {
			t.Fatalf("close status %d = %v", status, err)
		}
		snapshot, err := runtime.TaskResultSnapshotV1(10, taskGeneration)
		if err != nil || !snapshot.DomainCloseRequested ||
			snapshot.DomainCloseClaimed || snapshot.DomainClosed {
			t.Fatalf("pending close = %+v, %v", snapshot, err)
		}
	}
	if err := runtime.TryCloseTaskDomainV1(
		10,
		taskGeneration,
		TaskDomainCloseOKV1,
	); err != nil {
		t.Fatal(err)
	}
	snapshot, err := runtime.TaskResultSnapshotV1(10, taskGeneration)
	if err != nil || snapshot.DomainCloseRequested ||
		snapshot.DomainCloseClaimed || !snapshot.DomainClosed {
		t.Fatalf("closed domain = %+v, %v", snapshot, err)
	}
}

func TestTaskJoinTerminalPublicationPreservesCleanupAuthorityV1(t *testing.T) {
	runtime := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, runtime)
	root := openStructuredTestRootV1(t, runtime)
	taskGeneration := admitStructuredTestTaskV1(t, runtime, root, 12, false)
	var waiter TaskJoinWaiterV1
	if err := InitializeTaskJoinWaiterV1(&waiter); err != nil {
		t.Fatal(err)
	}
	arm := TaskJoinArmV1{
		TaskSlotPtr:          0x1000,
		TaskGeneration:       taskGeneration,
		CompletionEpoch:      1,
		DeadlineNS:           100,
		OwnerActorSlotPtr:    0x2000,
		OwnerActorGeneration: structuredTestOwnerGenerationV1,
		OwnerWorkerHandle:    0x3000,
		ResultPtr:            0x4000,
		ResultBytes:          16,
		Recoverable:          true,
	}
	if generation, err := runtime.ArmTaskJoinV1(
		12,
		taskGeneration,
		&waiter,
		arm,
	); err != nil || generation != 2 {
		t.Fatalf("arm = %d, %v", generation, err)
	}
	publishStructuredTestTerminalV1(
		t,
		runtime,
		12,
		taskGeneration,
		[]byte("joined"),
	)
	runtime.mu.Lock()
	completion := &runtime.taskMeta[12].actorSlot.CompletionWord
	current := completion.Load()
	runtime.mu.Unlock()
	clearing, err := waiter.ClaimTaskJoinCleanupV1(completion, current)
	if err != nil {
		t.Fatal(err)
	}
	if err := waiter.FinishTaskJoinCleanupV1(completion, clearing); err != nil {
		t.Fatal(err)
	}
	snapshot, err := runtime.TaskResultSnapshotV1(12, taskGeneration)
	if err != nil || snapshot.WaitState != TaskWaitIdleV1 ||
		!TaskJoinWaiterPayloadZeroV1(&waiter) {
		t.Fatalf("join cleanup = %+v, %v", snapshot, err)
	}
}

func TestTaskSlotReuseRequiresConsumedEmptyBitAndIdleWaiterV1(t *testing.T) {
	runtime := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, runtime)
	root := openStructuredTestRootV1(t, runtime)
	taskGeneration := admitStructuredTestTaskV1(t, runtime, root, 14, false)
	publishStructuredTestTerminalV1(
		t,
		runtime,
		14,
		taskGeneration,
		[]byte("done"),
	)
	processed, err := runtime.DrainTaskEventsV1(
		0,
		structuredTestOwnerGenerationV1,
		TaskScopeEventQuantumV1,
	)
	if err != nil || processed != 1 {
		t.Fatalf("event drain = %d, %v", processed, err)
	}
	output := make([]byte, len("done"))
	if err := runtime.JoinTaskResultV1(
		14,
		taskGeneration,
		output,
		TaskResultTransferOKV1,
	); err != nil {
		t.Fatal(err)
	}
	if err := runtime.MarkTaskDomainClosedV1(14, taskGeneration); err != nil {
		t.Fatal(err)
	}
	actorSlot := runtime.taskMeta[14].actorSlot
	if err := runtime.UnlinkTaskV1(14, taskGeneration); err != nil {
		t.Fatal(err)
	}
	var waiter TaskJoinWaiterV1
	if err := InitializeTaskJoinWaiterV1(&waiter); err != nil {
		t.Fatal(err)
	}
	reusable, err := runtime.TaskSlotReusableV1(
		14,
		taskGeneration,
		actorSlot,
		&waiter,
	)
	if err != nil || !reusable {
		t.Fatalf("slot reusable = %v, %v", reusable, err)
	}
	waiter.TaskSlotPtr = 1
	reusable, err = runtime.TaskSlotReusableV1(
		14,
		taskGeneration,
		actorSlot,
		&waiter,
	)
	if err != nil || reusable {
		t.Fatalf("busy waiter reusable = %v, %v", reusable, err)
	}
	waiter.TaskSlotPtr = 0
	if err := runtime.RecycleTaskResultSlotV1(
		14,
		taskGeneration,
		actorSlot,
		&waiter,
	); err != nil {
		t.Fatal(err)
	}
	if !runtime.results[14].zeroV1() {
		t.Fatal("Task result slot did not return to zero")
	}
}

func TestTransferPlanBoundsRejectBeforeTerminalMutationV1(t *testing.T) {
	runtime := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, runtime)
	root := openStructuredTestRootV1(t, runtime)
	taskGeneration := admitStructuredTestTaskV1(t, runtime, root, 16, false)
	if err := runtime.PublishTaskTerminalWorkV1(16, taskGeneration); err != nil {
		t.Fatal(err)
	}
	beforeMembership := runtime.memberships[16].Control.Load()
	actorSlot := runtime.taskMeta[16].actorSlot
	beforeCompletion := actorSlot.CompletionWord.Load()
	entries := make([]TaskResultTransferEntryV1, TaskResultTransferMaxEntriesV1+1)
	for index := range entries {
		entries[index] = TaskResultTransferEntryV1{
			AllocationToken: uint64(index) + 1,
			PayloadPointer:  uint64(index) + 0x1000,
			SourceDomain:    1,
			SourceAuthority: 2,
			LogicalBytes:    1,
		}
	}
	_, err := runtime.BeginTaskTerminalPublicationV1(TaskTerminalPublicationV1{
		TaskSlot:        16,
		TaskGeneration:  taskGeneration,
		ResultBytes:     []byte{1},
		TransferEntries: entries,
	})
	if !errors.Is(err, ErrStructuredScopeResourceExhaustedV1) ||
		runtime.memberships[16].Control.Load() != beforeMembership ||
		actorSlot.CompletionWord.Load() != beforeCompletion {
		t.Fatal("257-entry plan changed terminal authority")
	}
	duplicate := entries[:2]
	duplicate[1].AllocationToken = duplicate[0].AllocationToken
	_, err = runtime.BeginTaskTerminalPublicationV1(TaskTerminalPublicationV1{
		TaskSlot:        16,
		TaskGeneration:  taskGeneration,
		ResultBytes:     []byte{1},
		TransferEntries: duplicate,
	})
	if !errors.Is(err, ErrStructuredScopeInvalidV1) ||
		runtime.memberships[16].Control.Load() != beforeMembership ||
		actorSlot.CompletionWord.Load() != beforeCompletion {
		t.Fatal("duplicate allocation plan changed terminal authority")
	}
	tooLarge := []TaskResultTransferEntryV1{{
		AllocationToken: 1,
		PayloadPointer:  0x2000,
		SourceDomain:    1,
		SourceAuthority: 2,
		LogicalBytes:    TaskResultTransferMaxBytesV1 + 1,
	}}
	_, err = runtime.BeginTaskTerminalPublicationV1(TaskTerminalPublicationV1{
		TaskSlot:        16,
		TaskGeneration:  taskGeneration,
		ResultBytes:     []byte{1},
		TransferEntries: tooLarge,
	})
	if !errors.Is(err, ErrStructuredScopeResourceExhaustedV1) ||
		runtime.memberships[16].Control.Load() != beforeMembership ||
		actorSlot.CompletionWord.Load() != beforeCompletion {
		t.Fatal("8 MiB plus one plan changed terminal authority")
	}
}

func publishStructuredTestTerminalV1(
	t *testing.T,
	runtime *StructuredConcurrencyRuntimeV1,
	taskSlot uint32,
	taskGeneration uint64,
	result []byte,
) {
	t.Helper()
	if err := runtime.PublishTaskTerminalWorkV1(taskSlot, taskGeneration); err != nil {
		t.Fatal(err)
	}
	if err := runtime.PublishTaskTerminalV1(TaskTerminalPublicationV1{
		TaskSlot:       taskSlot,
		TaskGeneration: taskGeneration,
		ResultBytes:    result,
	}); err != nil {
		t.Fatal(err)
	}
}
