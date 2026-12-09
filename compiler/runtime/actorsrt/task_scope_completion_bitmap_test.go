package actorsrt

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

func TestScopeBitmapHasOneTaskPublisherPerRoleV1(t *testing.T) {
	runtime := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, runtime)
	root := openStructuredTestRootV1(t, runtime)
	taskGeneration := admitStructuredTestTaskV1(t, runtime, root, 3, false)
	var success atomic.Uint32
	var stale atomic.Uint32
	var wait sync.WaitGroup
	for index := 0; index < 16; index++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			err := runtime.PublishTaskTerminalWorkV1(3, taskGeneration)
			switch {
			case err == nil:
				success.Add(1)
			case errors.Is(err, ErrStructuredScopeStaleV1):
				stale.Add(1)
			default:
				t.Errorf("terminal publisher: %v", err)
			}
		}()
	}
	wait.Wait()
	if success.Load() != 1 || stale.Load() != 15 {
		t.Fatalf("publishers = success %d stale %d", success.Load(), stale.Load())
	}
	if err := runtime.PublishTaskCancellationCauseV1(
		3,
		taskGeneration,
		2,
	); err != nil {
		t.Fatal(err)
	}
	snapshot, err := runtime.CompletionSnapshotV1(
		0,
		structuredTestOwnerGenerationV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.SetBitCount != 1 || snapshot.PendingEventCount != 0 ||
		runtime.taskMeta[3].taskBitRole !=
			taskWorkPublisherTaskV1|taskWorkPublisherCauseV1 {
		t.Fatalf("completion latch = %+v roles %#x",
			snapshot,
			runtime.taskMeta[3].taskBitRole)
	}
}

func TestScopeBitmapEventDrainClearsOnlyReadyTaskV1(t *testing.T) {
	runtime := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, runtime)
	root := openStructuredTestRootV1(t, runtime)
	taskGeneration := admitStructuredTestTaskV1(t, runtime, root, 5, false)
	if err := runtime.PublishTaskTerminalWorkV1(5, taskGeneration); err != nil {
		t.Fatal(err)
	}
	if err := runtime.PublishTaskTerminalV1(TaskTerminalPublicationV1{
		TaskSlot:       5,
		TaskGeneration: taskGeneration,
		ResultBytes:    []byte("result"),
	}); err != nil {
		t.Fatal(err)
	}
	processed, err := runtime.DrainTaskEventsV1(
		0,
		structuredTestOwnerGenerationV1,
		TaskScopeEventQuantumV1,
	)
	if err != nil || processed != 1 {
		t.Fatalf("drain = %d, %v", processed, err)
	}
	membership, err := runtime.MembershipSnapshotV1(5, taskGeneration)
	if err != nil {
		t.Fatal(err)
	}
	scope, err := runtime.ScopeSnapshotV1(root, structuredTestOwnerGenerationV1)
	if err != nil {
		t.Fatal(err)
	}
	completion, err := runtime.CompletionSnapshotV1(
		0,
		structuredTestOwnerGenerationV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	if membership.State != TaskScopeMembershipEventObservedV1 ||
		scope.LiveTaskCount != 0 || completion.PendingEventCount != 0 ||
		completion.SetBitCount != 0 || runtime.memberships[5].TaskPayloadReserved != 0 {
		t.Fatalf("drained state = membership %+v scope %+v completion %+v",
			membership,
			scope,
			completion)
	}
}

func TestScopeBitmapProcessesAtMost64EventsPerTurnV1(t *testing.T) {
	runtime := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, runtime)
	root := openStructuredTestRootV1(t, runtime)
	for taskSlot := uint32(0); taskSlot < 65; taskSlot++ {
		taskGeneration := admitStructuredTestTaskV1(
			t,
			runtime,
			root,
			taskSlot,
			false,
		)
		if err := runtime.PublishTaskTerminalWorkV1(
			taskSlot,
			taskGeneration,
		); err != nil {
			t.Fatal(err)
		}
		if err := runtime.PublishTaskTerminalV1(TaskTerminalPublicationV1{
			TaskSlot:       taskSlot,
			TaskGeneration: taskGeneration,
			ResultBytes:    []byte{byte(taskSlot)},
		}); err != nil {
			t.Fatal(err)
		}
	}
	processed, err := runtime.DrainTaskEventsV1(
		0,
		structuredTestOwnerGenerationV1,
		TaskScopeEventQuantumV1,
	)
	if err != nil || processed != TaskScopeEventQuantumV1 {
		t.Fatalf("first quantum = %d, %v", processed, err)
	}
	snapshot, err := runtime.CompletionSnapshotV1(
		0,
		structuredTestOwnerGenerationV1,
	)
	if err != nil || snapshot.PendingEventCount != 1 || snapshot.SetBitCount != 1 {
		t.Fatalf("remaining events = %+v, %v", snapshot, err)
	}
	processed, err = runtime.DrainTaskEventsV1(
		0,
		structuredTestOwnerGenerationV1,
		TaskScopeEventQuantumV1,
	)
	if err != nil || processed != 1 {
		t.Fatalf("second quantum = %d, %v", processed, err)
	}
}
