package actorsrt

import (
	"errors"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestActorScopeWaitUsesOnlyActorSlotWaiterV1(t *testing.T) {
	scopes, kernel, root := newStructuredKernelRuntimeForTestV1(t)
	actor := newScopeWaitActorForTestV1(t, 501)
	arming, target, err := kernel.ArmActorScopeWaitV1(
		actor,
		501,
		root,
		structuredTestOwnerGenerationV1,
	)
	if err != nil || target.ObservedEpoch != 0 {
		t.Fatalf("actor scope arm = %#x, %+v, %v", arming, target, err)
	}
	parked, err := kernel.ParkActorScopeWaitV1(
		actor,
		arming,
		target,
		structuredTestOwnerGenerationV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	scopes.mu.Lock()
	scopes.scopeRows[0][0].CompletionEpoch.Add(1)
	scopes.mu.Unlock()
	if err := kernel.NotifyActorScopeWaitV1(
		actor,
		target,
		structuredTestOwnerGenerationV1,
	); err != nil {
		t.Fatal(err)
	}
	notified := actor.WaiterWord.Load()
	if notified == parked || actor.WaitTarget != target {
		t.Fatal("scope notification did not use the ActorSlot waiter")
	}
	if err := kernel.ClearActorScopeWaitV1(actor, notified, target); err != nil {
		t.Fatal(err)
	}
	state, kind, _, valid := DecodeActorWaiterWordV1(actor.WaiterWord.Load())
	if !valid || state != ActorWaitIdleV1 || kind != ActorWaitNoneV1 ||
		actor.WaitTarget != (ActorWaitTargetV1{}) {
		t.Fatal("ActorSlot scope waiter did not return to IDLE/NONE")
	}
}

func TestCoordinatorScopeWaitUsesEmbeddedOwnerTargetV1(t *testing.T) {
	scopes, kernel, root := newStructuredKernelRuntimeForTestV1(t)
	const coordinatorGeneration = uint64(700)
	if err := scopes.BindOwnerV1(
		TaskScopeMaxOwnerOrdinalV1,
		coordinatorGeneration,
		ActorScopeOwnerCoordinatorV1,
	); err != nil {
		t.Fatal(err)
	}
	arming, target, err := kernel.ArmCoordinatorScopeWaitV1(
		coordinatorGeneration,
		root,
		structuredTestOwnerGenerationV1,
		0x101,
		9,
	)
	if err != nil || target.WaiterGeneration != 2 {
		t.Fatalf("coordinator arm = %#x, %+v, %v", arming, target, err)
	}
	parked, err := kernel.ParkCoordinatorScopeWaitV1(
		coordinatorGeneration,
		structuredTestOwnerGenerationV1,
		arming,
		target,
	)
	if err != nil {
		t.Fatal(err)
	}
	scopes.mu.Lock()
	scopes.scopeRows[0][0].CompletionEpoch.Add(1)
	scopes.mu.Unlock()
	if err := kernel.NotifyCoordinatorScopeWaitV1(
		coordinatorGeneration,
		structuredTestOwnerGenerationV1,
		target,
	); err != nil {
		t.Fatal(err)
	}
	coordinator := &scopes.owners[TaskScopeMaxOwnerOrdinalV1]
	notified := coordinator.CoordinatorWaitWord.Load()
	if notified == parked || coordinatorWaitTargetV1(coordinator) != target ||
		coordinator.CoordinatorObservedParkEpoch != 10 {
		t.Fatal("coordinator notification lost target or park epoch")
	}
	if err := kernel.ClearCoordinatorScopeWaitV1(
		coordinatorGeneration,
		notified,
		target,
	); err != nil {
		t.Fatal(err)
	}
	if coordinatorWaitTargetV1(coordinator) != (ActorWaitTargetV1{}) ||
		coordinator.CoordinatorWorkerHandle != 0 ||
		coordinator.CoordinatorObservedParkEpoch != 0 {
		t.Fatal("coordinator scope target did not return to zero")
	}
}

func TestDeadlineTimerUsesSingletonOwnerCandidateV1(t *testing.T) {
	scopes := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, scopes)
	root, err := scopes.OpenScopeV1(TaskScopeOpenRequestV1{
		OwnerOrdinal:    0,
		OwnerGeneration: structuredTestOwnerGenerationV1,
		DeadlineNS:      50,
	})
	if err != nil {
		t.Fatal(err)
	}
	deadline := newKernelDeadlineServiceForTestV1()
	kernel, err := NewTaskScopeKernelRuntimeV1(scopes, deadline)
	if err != nil {
		t.Fatal(err)
	}
	if err := kernel.BindDeadlineOwnerV1(0, structuredTestOwnerGenerationV1); err != nil {
		t.Fatal(err)
	}
	minimum, err := kernel.PublishOwnerDeadlineV1(0, structuredTestOwnerGenerationV1)
	if err != nil || minimum != 50 {
		t.Fatalf("deadline candidate = %d, %v", minimum, err)
	}
	if applied, err := kernel.ApplyDeadlineUpdatesV1(64); err != nil || applied != 1 {
		t.Fatalf("deadline apply = %d, %v", applied, err)
	}
	selected, err := kernel.FireOwnerDeadlineV1(
		0,
		structuredTestOwnerGenerationV1,
		50,
	)
	if err != nil || selected != root {
		t.Fatalf("deadline fire = %+v, %v", selected, err)
	}
	snapshot, err := scopes.ScopeSnapshotV1(root, structuredTestOwnerGenerationV1)
	if err != nil || snapshot.State != TaskScopeDrainingV1 ||
		snapshot.Cause != TaskScopeDeadlineCauseV1 || !snapshot.AdmissionClosed ||
		scopes.owners[0].WakeReasonBits.Load()&TaskScopeWakeDeadlineV1 == 0 {
		t.Fatalf("deadline result = %+v, %v", snapshot, err)
	}
	if applied, err := kernel.ApplyDeadlineUpdatesV1(64); err != nil || applied != 1 {
		t.Fatalf("deadline disarm apply = %d, %v", applied, err)
	}
	if err := kernel.UnbindDeadlineOwnerV1(
		0,
		structuredTestOwnerGenerationV1,
	); err != nil {
		t.Fatal(err)
	}
	if err := kernel.BindDeadlineOwnerV1(
		TaskScopeOwnerCountV1,
		structuredTestOwnerGenerationV1,
	); !errors.Is(err, ErrStructuredScopeInvalidV1) {
		t.Fatalf("deadline owner 4098 = %v", err)
	}
}

func TestCoordinatorScopeWaitRejectsTaskDomainCloseHintV1(t *testing.T) {
	scopes, kernel, root := newStructuredKernelRuntimeForTestV1(t)
	const coordinatorGeneration = uint64(701)
	if err := scopes.BindOwnerV1(
		TaskScopeMaxOwnerOrdinalV1,
		coordinatorGeneration,
		ActorScopeOwnerCoordinatorV1,
	); err != nil {
		t.Fatal(err)
	}
	scopes.owners[TaskScopeMaxOwnerOrdinalV1].WakeReasonBits.Store(
		TaskScopeWakeTaskDomainCloseV1,
	)
	_, _, err := kernel.ArmCoordinatorScopeWaitV1(
		coordinatorGeneration,
		root,
		structuredTestOwnerGenerationV1,
		1,
		1,
	)
	if !errors.Is(err, ErrStructuredScopeNotReadyV1) {
		t.Fatalf("coordinator close-hint arm = %v", err)
	}
}

func newScopeWaitActorForTestV1(t *testing.T, generation uint64) *ActorSlotV1 {
	t.Helper()
	actor := &ActorSlotV1{
		Generation: generation,
		SlotFlags:  uint64(ActorSlotKindActorV1),
	}
	waiter, err := EncodeActorWaiterWordV1(
		ActorWaitIdleV1,
		ActorWaitNoneV1,
		1,
	)
	if err != nil {
		t.Fatal(err)
	}
	actor.WaiterWord.Store(waiter)
	return actor
}

func newKernelDeadlineServiceForTestV1() *runtimeabi.KernelDeadlineServiceModelV1 {
	return runtimeabi.NewKernelDeadlineServiceModelV1()
}
