package actorsrt

import (
	"errors"
	"testing"
)

func TestMembershipStateModeAndCausePublicationV1(t *testing.T) {
	runtime := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, runtime)
	root := openStructuredTestRootV1(t, runtime)
	taskGeneration := admitStructuredTestTaskV1(t, runtime, root, 7, false)
	snapshot, err := runtime.MembershipSnapshotV1(7, taskGeneration)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.State != TaskScopeMembershipLiveV1 ||
		snapshot.Flags&TaskScopeMembershipHandleLiveV1 == 0 ||
		snapshot.Flags&TaskScopeMembershipResultReservationLiveV1 == 0 ||
		snapshot.StructuredDepth != 2 {
		t.Fatalf("initial membership = %+v", snapshot)
	}
	if err := runtime.ConvertTaskHandleToAutoDropV1(7, taskGeneration); err != nil {
		t.Fatal(err)
	}
	if err := runtime.PublishTaskCancellationCauseV1(
		7,
		taskGeneration,
		3,
	); err != nil {
		t.Fatal(err)
	}
	snapshot, err = runtime.MembershipSnapshotV1(7, taskGeneration)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Cause != 3 ||
		snapshot.Flags&TaskScopeMembershipAutoDropV1 == 0 ||
		snapshot.Flags&TaskScopeMembershipHandleLiveV1 != 0 ||
		snapshot.Flags&TaskScopeMembershipCausePublishingV1 != 0 {
		t.Fatalf("published membership = %+v", snapshot)
	}
	before := runtime.indexes[0].ReadyBits[0].Load()
	if err := runtime.PublishTaskCancellationCauseV1(
		7,
		taskGeneration,
		4,
	); !errors.Is(err, ErrStructuredScopeStaleV1) ||
		runtime.indexes[0].ReadyBits[0].Load() != before {
		t.Fatal("duplicate cause publication changed the completion latch")
	}
	if err := runtime.ValidateStructuredRuntimeV1(); err != nil {
		t.Fatal(err)
	}
}

func TestMembershipStateEpochExhaustionRejectsBeforeParentMutationV1(t *testing.T) {
	runtime := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, runtime)
	root := openStructuredTestRootV1(t, runtime)
	runtime.mu.Lock()
	membership := &runtime.memberships[9]
	control, _ := EncodeTaskScopeMembershipControlV1(
		TaskScopeMembershipEmptyV1,
		0,
		0,
		taskScopeMembershipEpochMaxV1,
	)
	membership.Control.Store(control)
	parent := &runtime.scopeRows[0][0]
	beforeMembers := parent.MemberTaskCount
	beforeAdmission := parent.Admission.Load()
	runtime.mu.Unlock()
	err := runtime.AdmitTaskV1(structuredTaskAdmissionForTestV1(root, 9, false))
	if !errors.Is(err, ErrStructuredScopeResourceExhaustedV1) {
		t.Fatalf("membership epoch exhaustion = %v", err)
	}
	state, _, _, epoch, valid := DecodeTaskScopeMembershipControlV1(
		membership.Control.Load(),
	)
	if !valid || state != TaskScopeMembershipRetiredV1 ||
		epoch != taskScopeMembershipEpochMaxV1 ||
		parent.MemberTaskCount != beforeMembers || parent.Admission.Load() != beforeAdmission {
		t.Fatal("membership retirement changed parent authority")
	}
}

func TestMembershipStateRejectsStaleTaskGenerationBeforeMutationV1(t *testing.T) {
	runtime := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, runtime)
	root := openStructuredTestRootV1(t, runtime)
	taskGeneration := admitStructuredTestTaskV1(t, runtime, root, 11, false)
	before := runtime.memberships[11].Control.Load()
	if err := runtime.PublishTaskCancellationCauseV1(
		11,
		taskGeneration+1,
		1,
	); !errors.Is(err, ErrStructuredScopeStaleV1) ||
		runtime.memberships[11].Control.Load() != before ||
		taskBitForSlotLockedV1(runtime, 0, 11) {
		t.Fatal("stale Task generation changed membership or bitmap")
	}
}

func admitStructuredTestTaskV1(
	t *testing.T,
	runtime *StructuredConcurrencyRuntimeV1,
	root ScopeRefV1,
	taskSlot uint32,
	autoDrop bool,
) uint64 {
	t.Helper()
	request := structuredTaskAdmissionForTestV1(root, taskSlot, autoDrop)
	if err := runtime.AdmitTaskV1(request); err != nil {
		t.Fatal(err)
	}
	return request.TaskGeneration
}

func structuredTaskAdmissionForTestV1(
	root ScopeRefV1,
	taskSlot uint32,
	autoDrop bool,
) TaskScopeTaskAdmissionV1 {
	taskGeneration := uint64(taskSlot) + 201
	slot := &ActorSlotV1{
		Generation: taskGeneration,
		SlotFlags:  uint64(ActorSlotKindTaskV1),
	}
	lifecycle, _ := EncodeActorLifecycleWordV1(
		ActorLifecycleRunningV1,
		1<<9,
		1,
	)
	completion, _ := EncodeTaskCompletionWordV1(
		TaskResultEmptyV1,
		TaskWaitIdleV1,
		1,
	)
	slot.LifecycleWord.Store(lifecycle)
	slot.CompletionWord.Store(completion)
	return TaskScopeTaskAdmissionV1{
		TaskSlot:               taskSlot,
		TaskGeneration:         taskGeneration,
		ActorSlot:              slot,
		ParentScope:            root,
		OwnerGeneration:        structuredTestOwnerGenerationV1,
		TaskPayloadReserved:    32,
		TaskResultReserved:     64,
		TaskEntryDigest:        structuredTestDigestV1(5),
		ResultDescriptorDigest: structuredTestDigestV1(6),
		TransferPlanDigest:     structuredTestDigestV1(7),
		AutoDrop:               autoDrop,
	}
}

func structuredTestDigestV1(value byte) [32]byte {
	var result [32]byte
	for index := range result {
		result[index] = value
	}
	return result
}
