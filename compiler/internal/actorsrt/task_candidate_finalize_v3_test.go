package actorsrt

import (
	"encoding/binary"
	"errors"
	"reflect"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func taskCandidateIdentityForTestV3() TaskCandidateFinalizeIdentityV3 {
	return TaskCandidateFinalizeIdentityV3{
		OwnerHandle:            8,
		TaskGeneration:         19,
		ScopeGeneration:        23,
		WorkerGeneration:       29,
		MappingGeneration:      31,
		LifecycleGeneration:    37,
		ResultDescriptorDigest: taskTerminalDigestForActorsTestV3("result"),
		TransferPlanDigest:     taskTerminalDigestForActorsTestV3("transfer"),
	}
}

func taskTerminalDigestForActorsTestV3(label string) [32]byte {
	var result [32]byte
	copy(result[:], []byte("actors-task-terminal-v3:"+label))
	return result
}

func taskCandidateReserveForTestV3(
	identity TaskCandidateFinalizeIdentityV3,
	outcome uint32,
) [TaskCandidateReserveBytesV3]byte {
	var reserve [TaskCandidateReserveBytesV3]byte
	binary.LittleEndian.PutUint32(
		reserve[0:4],
		runtimeabi.TaskSourceCandidateVersionV3,
	)
	binary.LittleEndian.PutUint32(
		reserve[4:8],
		runtimeabi.TaskSourceCandidateBytesV3,
	)
	binary.LittleEndian.PutUint32(reserve[8:12], outcome)
	binary.LittleEndian.PutUint64(reserve[16:24], identity.OwnerHandle)
	binary.LittleEndian.PutUint64(reserve[24:32], identity.TaskGeneration)
	copy(reserve[32:64], identity.ResultDescriptorDigest[:])
	copy(reserve[64:96], identity.TransferPlanDigest[:])
	switch outcome {
	case runtimeabi.TaskSourceCandidateSuccessV3:
		binary.LittleEndian.PutUint64(reserve[96:104], 0x400000)
		binary.LittleEndian.PutUint64(reserve[104:112], 17)
		binary.LittleEndian.PutUint64(reserve[112:120], 41)
	case runtimeabi.TaskSourceCandidateSourceFailedV3:
		binary.LittleEndian.PutUint64(reserve[120:128], 43)
	case runtimeabi.TaskSourceCandidateBuildFailedV3:
		binary.LittleEndian.PutUint64(
			reserve[120:128],
			runtimeabi.PackMemoryRuntimeV2Status(
				runtimeabi.MemoryRuntimeV2StatusBudgetExceeded,
				0,
			),
		)
	case runtimeabi.TaskSourceCandidateCancelledV3:
		binary.LittleEndian.PutUint64(reserve[120:128], 47)
	}
	return reserve
}

func taskCandidateReadyFinalizerForTestV3(
	t *testing.T,
	outcome uint32,
	cause TaskCandidateFrozenCauseV3,
) (*TaskCandidateFinalizerV3, TaskCandidateFinalizeLeaseV3) {
	t.Helper()
	identity := taskCandidateIdentityForTestV3()
	finalizer, err := NewTaskCandidateFinalizerV3(identity)
	if err != nil {
		t.Fatal(err)
	}
	if err := finalizer.CommitCandidateV3(
		taskCandidateReserveForTestV3(identity, outcome),
	); err != nil {
		t.Fatal(err)
	}
	if err := finalizer.FreezeCauseV3(cause); err != nil {
		t.Fatal(err)
	}
	lease, err := finalizer.ClaimFinalizeV3()
	if err != nil {
		t.Fatal(err)
	}
	return finalizer, lease
}

func taskCandidateNoCauseForTestV3() TaskCandidateFrozenCauseV3 {
	return TaskCandidateFrozenCauseV3{
		Kind:            TaskCandidateCauseNoneV3,
		ScopeGeneration: taskCandidateIdentityForTestV3().ScopeGeneration,
		Sequence:        1,
	}
}

func TestTaskCandidateFinalizeV3SuccessMovesPhysicalTokenOnce(t *testing.T) {
	finalizer, lease := taskCandidateReadyFinalizerForTestV3(
		t,
		runtimeabi.TaskSourceCandidateSuccessV3,
		taskCandidateNoCauseForTestV3(),
	)
	var published TaskCandidatePublicationV3
	releases := 0
	if err := finalizer.PublishFinalCandidateV3(
		&lease,
		func(TaskCandidateOwnedValueV3) error {
			releases++
			return nil
		},
		func(value TaskCandidatePublicationV3) error {
			published = value
			return nil
		},
	); err != nil {
		t.Fatal(err)
	}
	if releases != 0 || published.Outcome != runtimeabi.TaskSourceCandidateSuccessV3 ||
		published.Value.Pointer != 0x400000 || published.Value.LogicalBytes != 17 ||
		published.Value.AllocationToken != 41 {
		t.Fatal("successful publication changed the physical owner")
	}

	first, err := finalizer.ClaimResultV3()
	if err != nil {
		t.Fatal(err)
	}
	if err := finalizer.AbortPublishedResultClaimV3(&first); err != nil {
		t.Fatal(err)
	}
	second, err := finalizer.ClaimResultV3()
	if err != nil {
		t.Fatal(err)
	}
	moved, err := finalizer.CommitPublishedResultMoveV3(&second)
	if err != nil {
		t.Fatal(err)
	}
	if moved != published.Value {
		t.Fatal("caller move changed the physical token")
	}
	if err := finalizer.DropUnobservedResultV3(
		func(TaskCandidateOwnedValueV3) error { return nil },
	); err == nil {
		t.Fatal("caller-moved result was released")
	}
	snapshot := finalizer.SnapshotV3()
	if snapshot.OwnedBirths != 1 || snapshot.ReleaseAttempts != 0 ||
		snapshot.OwnedReleases != 0 || snapshot.OwnedMoves != 1 ||
		snapshot.ResultState != TaskCandidateResultMovedV3 {
		t.Fatalf("success ownership counts differ: %#v", snapshot)
	}
}

func TestTaskCandidateFinalizeV3CancellationDropsUnselectedSuccessFirst(t *testing.T) {
	cause := TaskCandidateFrozenCauseV3{
		Kind:            TaskCandidateCauseCancelledV3,
		ScopeGeneration: taskCandidateIdentityForTestV3().ScopeGeneration,
		Sequence:        2,
		Detail:          53,
	}
	finalizer, lease := taskCandidateReadyFinalizerForTestV3(
		t,
		runtimeabi.TaskSourceCandidateSuccessV3,
		cause,
	)
	var order []string
	var released TaskCandidateOwnedValueV3
	var published TaskCandidatePublicationV3
	err := finalizer.PublishFinalCandidateV3(
		&lease,
		func(value TaskCandidateOwnedValueV3) error {
			order = append(order, "release")
			released = value
			return nil
		},
		func(value TaskCandidatePublicationV3) error {
			order = append(order, "publish")
			published = value
			return nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(order, []string{"release", "publish"}) ||
		released.AllocationToken != 41 ||
		published.Outcome != runtimeabi.TaskSourceCandidateCancelledV3 ||
		published.Detail != cause.Detail || published.Value != (TaskCandidateOwnedValueV3{}) {
		t.Fatal("cancellation did not drop the unselected success first")
	}
	snapshot := finalizer.SnapshotV3()
	if snapshot.OwnedBirths != 1 || snapshot.ReleaseAttempts != 1 ||
		snapshot.OwnedReleases != 1 || snapshot.OwnedMoves != 0 ||
		snapshot.ResultState != TaskCandidateResultDroppedV3 {
		t.Fatalf("cancellation ownership counts differ: %#v", snapshot)
	}
	if err := finalizer.PublishFinalCandidateV3(
		&lease,
		func(TaskCandidateOwnedValueV3) error { return nil },
		func(TaskCandidatePublicationV3) error { return nil },
	); err == nil {
		t.Fatal("finalization lease was reused")
	}
}

func TestTaskCandidateFinalizeV3BuildFailurePublishesNoOwner(t *testing.T) {
	finalizer, lease := taskCandidateReadyFinalizerForTestV3(
		t,
		runtimeabi.TaskSourceCandidateBuildFailedV3,
		taskCandidateNoCauseForTestV3(),
	)
	releases := 0
	var publication TaskCandidatePublicationV3
	if err := finalizer.PublishFinalCandidateV3(
		&lease,
		func(TaskCandidateOwnedValueV3) error {
			releases++
			return nil
		},
		func(value TaskCandidatePublicationV3) error {
			publication = value
			return nil
		},
	); err != nil {
		t.Fatal(err)
	}
	if releases != 0 || publication.Outcome != runtimeabi.TaskSourceCandidateBuildFailedV3 ||
		publication.Value != (TaskCandidateOwnedValueV3{}) || publication.Detail == 0 {
		t.Fatal("construction failure created or released a success owner")
	}
	if _, err := finalizer.ClaimResultV3(); err == nil {
		t.Fatal("nonsuccess publication exposed a movable result")
	}
}

func TestTaskCandidateFinalizeV3RejectsMalformedCandidate(t *testing.T) {
	identity := taskCandidateIdentityForTestV3()
	valid := taskCandidateReserveForTestV3(
		identity,
		runtimeabi.TaskSourceCandidateSuccessV3,
	)
	for _, test := range []struct {
		name   string
		mutate func(*[TaskCandidateReserveBytesV3]byte)
	}{
		{"version", func(value *[136]byte) { value[0]++ }},
		{"bytes", func(value *[136]byte) { value[4]++ }},
		{"reserved", func(value *[136]byte) { value[12] = 1 }},
		{"owner", func(value *[136]byte) { value[16]++ }},
		{"generation", func(value *[136]byte) { value[24]++ }},
		{"descriptor", func(value *[136]byte) { value[32]++ }},
		{"plan", func(value *[136]byte) { value[64]++ }},
		{"pointer", func(value *[136]byte) { clear(value[96:104]) }},
		{"length", func(value *[136]byte) { clear(value[104:112]) }},
		{"token", func(value *[136]byte) { clear(value[112:120]) }},
		{"success detail", func(value *[136]byte) { value[120] = 1 }},
		{"tail", func(value *[136]byte) { value[128] = 1 }},
		{"outcome", func(value *[136]byte) { value[8] = 99 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			reserve := valid
			test.mutate(&reserve)
			finalizer, err := NewTaskCandidateFinalizerV3(identity)
			if err != nil {
				t.Fatal(err)
			}
			if err := finalizer.CommitCandidateV3(reserve); err == nil {
				t.Fatal("malformed candidate accepted")
			}
		})
	}

	for _, outcome := range []uint32{
		runtimeabi.TaskSourceCandidateSourceFailedV3,
		runtimeabi.TaskSourceCandidateCancelledV3,
	} {
		reserve := taskCandidateReserveForTestV3(identity, outcome)
		clear(reserve[120:128])
		finalizer, err := NewTaskCandidateFinalizerV3(identity)
		if err != nil {
			t.Fatal(err)
		}
		if err := finalizer.CommitCandidateV3(reserve); err == nil {
			t.Fatalf("outcome %d accepted zero detail", outcome)
		}
	}
	reserve := taskCandidateReserveForTestV3(
		identity,
		runtimeabi.TaskSourceCandidateBuildFailedV3,
	)
	binary.LittleEndian.PutUint64(reserve[120:128], 0)
	finalizer, err := NewTaskCandidateFinalizerV3(identity)
	if err != nil {
		t.Fatal(err)
	}
	if err := finalizer.CommitCandidateV3(reserve); err == nil {
		t.Fatal("construction failure accepted an invalid status")
	}
}

func TestTaskCandidateFinalizeV3ClaimSequenceAndCauseAreClosed(t *testing.T) {
	identity := taskCandidateIdentityForTestV3()
	finalizer, err := NewTaskCandidateFinalizerV3(identity)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := finalizer.ClaimFinalizeV3(); err == nil {
		t.Fatal("empty finalizer granted a claim")
	}
	reserve := taskCandidateReserveForTestV3(
		identity,
		runtimeabi.TaskSourceCandidateSuccessV3,
	)
	if err := finalizer.CommitCandidateV3(reserve); err != nil {
		t.Fatal(err)
	}
	if err := finalizer.CommitCandidateV3(reserve); err == nil {
		t.Fatal("candidate committed twice")
	}
	if _, err := finalizer.ClaimFinalizeV3(); err == nil {
		t.Fatal("unfrozen cause granted a claim")
	}
	wrongCause := taskCandidateNoCauseForTestV3()
	wrongCause.ScopeGeneration++
	if err := finalizer.FreezeCauseV3(wrongCause); err == nil {
		t.Fatal("wrong scope cause was frozen")
	}
	if err := finalizer.FreezeCauseV3(taskCandidateNoCauseForTestV3()); err != nil {
		t.Fatal(err)
	}
	if err := finalizer.FreezeCauseV3(taskCandidateNoCauseForTestV3()); err == nil {
		t.Fatal("cause was frozen twice")
	}
	lease, err := finalizer.ClaimFinalizeV3()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := finalizer.ClaimFinalizeV3(); err == nil {
		t.Fatal("second scope-owner claim succeeded")
	}
	forged := lease
	forged.nonce++
	if err := finalizer.PublishFinalCandidateV3(
		&forged,
		func(TaskCandidateOwnedValueV3) error { return nil },
		func(TaskCandidatePublicationV3) error { return nil },
	); err == nil {
		t.Fatal("forged finalization lease published")
	}
}

func TestTaskCandidateFinalizeV3PublicationFailureDropsSelectedSuccess(t *testing.T) {
	finalizer, lease := taskCandidateReadyFinalizerForTestV3(
		t,
		runtimeabi.TaskSourceCandidateSuccessV3,
		taskCandidateNoCauseForTestV3(),
	)
	wantErr := errors.New("publish refused")
	releases := 0
	err := finalizer.PublishFinalCandidateV3(
		&lease,
		func(value TaskCandidateOwnedValueV3) error {
			if value.AllocationToken != 41 {
				t.Fatal("release token differs")
			}
			releases++
			return nil
		},
		func(TaskCandidatePublicationV3) error { return wantErr },
	)
	if !errors.Is(err, ErrTaskCandidateFinalizePublishV3) || releases != 1 {
		t.Fatalf("publication failure did not release once: %v, %d", err, releases)
	}
	snapshot := finalizer.SnapshotV3()
	if snapshot.State != TaskCandidateFinalizeFailedV3 ||
		snapshot.ResultState != TaskCandidateResultDroppedV3 ||
		snapshot.OwnedBirths != 1 || snapshot.ReleaseAttempts != 1 ||
		snapshot.OwnedReleases != 1 {
		t.Fatalf("publication failure ownership differs: %#v", snapshot)
	}
}

func TestTaskCandidateFinalizeV3ReleaseFailureRetainsOwnerWithoutRetry(t *testing.T) {
	cause := TaskCandidateFrozenCauseV3{
		Kind:            TaskCandidateCauseCancelledV3,
		ScopeGeneration: taskCandidateIdentityForTestV3().ScopeGeneration,
		Sequence:        2,
		Detail:          59,
	}
	finalizer, lease := taskCandidateReadyFinalizerForTestV3(
		t,
		runtimeabi.TaskSourceCandidateSuccessV3,
		cause,
	)
	releases := 0
	err := finalizer.PublishFinalCandidateV3(
		&lease,
		func(TaskCandidateOwnedValueV3) error {
			releases++
			return errors.New("release refused")
		},
		func(TaskCandidatePublicationV3) error {
			t.Fatal("publication ran after release failure")
			return nil
		},
	)
	if err == nil || releases != 1 {
		t.Fatalf("release failure was not terminal: %v, %d", err, releases)
	}
	if err := finalizer.PublishFinalCandidateV3(
		&lease,
		func(TaskCandidateOwnedValueV3) error {
			releases++
			return nil
		},
		func(TaskCandidatePublicationV3) error { return nil },
	); err == nil || releases != 1 {
		t.Fatal("failed release was retried")
	}
	snapshot := finalizer.SnapshotV3()
	if snapshot.State != TaskCandidateFinalizeFailedV3 ||
		snapshot.ResultState != TaskCandidateResultUnobservedV3 ||
		snapshot.OwnedBirths != 1 || snapshot.ReleaseAttempts != 1 ||
		snapshot.OwnedReleases != 0 {
		t.Fatalf("release failure hid the live owner: %#v", snapshot)
	}
}

func TestTaskCandidateFinalizeV3DropsUnobservedResultOnce(t *testing.T) {
	finalizer, lease := taskCandidateReadyFinalizerForTestV3(
		t,
		runtimeabi.TaskSourceCandidateSuccessV3,
		taskCandidateNoCauseForTestV3(),
	)
	if err := finalizer.PublishFinalCandidateV3(
		&lease,
		func(TaskCandidateOwnedValueV3) error { return nil },
		func(TaskCandidatePublicationV3) error { return nil },
	); err != nil {
		t.Fatal(err)
	}
	releases := 0
	release := func(value TaskCandidateOwnedValueV3) error {
		if value.AllocationToken != 41 {
			t.Fatal("drop token differs")
		}
		releases++
		return nil
	}
	if err := finalizer.DropUnobservedResultV3(release); err != nil {
		t.Fatal(err)
	}
	if err := finalizer.DropUnobservedResultV3(release); err == nil || releases != 1 {
		t.Fatal("unobserved result was dropped twice")
	}
	snapshot := finalizer.SnapshotV3()
	if snapshot.OwnedBirths != snapshot.OwnedReleases ||
		snapshot.ReleaseAttempts != 1 || snapshot.ResultState != TaskCandidateResultDroppedV3 {
		t.Fatalf("unobserved result accounting differs: %#v", snapshot)
	}
}

func TestTaskCandidateFinalizeV3RejectsIncompleteIdentity(t *testing.T) {
	identity := taskCandidateIdentityForTestV3()
	for _, mutate := range []func(*TaskCandidateFinalizeIdentityV3){
		func(value *TaskCandidateFinalizeIdentityV3) { value.OwnerHandle = 0 },
		func(value *TaskCandidateFinalizeIdentityV3) { value.OwnerHandle = 4_097 },
		func(value *TaskCandidateFinalizeIdentityV3) { value.TaskGeneration = 0 },
		func(value *TaskCandidateFinalizeIdentityV3) { value.ScopeGeneration = 0 },
		func(value *TaskCandidateFinalizeIdentityV3) { value.WorkerGeneration = 0 },
		func(value *TaskCandidateFinalizeIdentityV3) { value.MappingGeneration = 0 },
		func(value *TaskCandidateFinalizeIdentityV3) { value.LifecycleGeneration = 0 },
		func(value *TaskCandidateFinalizeIdentityV3) {
			value.ResultDescriptorDigest = [32]byte{}
		},
		func(value *TaskCandidateFinalizeIdentityV3) {
			value.TransferPlanDigest = [32]byte{}
		},
	} {
		changed := identity
		mutate(&changed)
		if _, err := NewTaskCandidateFinalizerV3(changed); err == nil {
			t.Fatal("incomplete finalizer identity accepted")
		}
	}
}
