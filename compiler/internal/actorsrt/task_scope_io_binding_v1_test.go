package actorsrt

import (
	"errors"
	"math"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestKernelDescriptorIndexSeparatesReactorAndBlockingRowsV1(t *testing.T) {
	reactorHandle := runtimeabi.EncodeKernelHandleV1(3, 1)
	blockingHandle := runtimeabi.EncodeKernelHandleV1(4, 1)
	reactorRow, reactorGeneration, err := KernelScopeBindingRowForDescriptorV1(
		TaskScopeKernelDescriptorReactorV1,
		reactorHandle,
	)
	if err != nil || reactorRow != 0 || reactorGeneration != 3 {
		t.Fatalf("reactor descriptor index = %d, %d, %v", reactorRow, reactorGeneration, err)
	}
	blockingRow, blockingGeneration, err := KernelScopeBindingRowForDescriptorV1(
		TaskScopeKernelDescriptorBlockingV1,
		blockingHandle,
	)
	if err != nil || blockingRow != KernelScopeBindingReactorRowsV1 ||
		blockingGeneration != 4 {
		t.Fatalf("blocking descriptor index = %d, %d, %v", blockingRow, blockingGeneration, err)
	}
	if _, _, err := KernelScopeBindingRowForDescriptorV1(
		TaskScopeKernelDescriptorBlockingV1,
		runtimeabi.EncodeKernelHandleV1(1, KernelScopeBindingBlockingRowsV1+1),
	); !errors.Is(err, ErrStructuredScopeInvalidV1) {
		t.Fatalf("blocking descriptor cap plus one = %v", err)
	}
}

func TestScopeIOBindingCompletionClearsIndexBeforeReuseV1(t *testing.T) {
	scopes, kernel, root := newStructuredKernelRuntimeForTestV1(t)
	descriptor := runtimeabi.EncodeKernelHandleV1(7, 3)
	binding, err := kernel.SubmitScopeIOV1(TaskScopeIORequestV1{
		Scope:                   root,
		OwnerGeneration:         structuredTestOwnerGenerationV1,
		ExpectedCompletionEpoch: 0,
		DescriptorKind:          TaskScopeKernelDescriptorReactorV1,
		DescriptorHandle:        descriptor,
		OperationCookie:         0xabc,
		PinnedBytes:             4096,
		SubmitStatus:            TaskScopeKernelSubmitOKV1,
	})
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := kernel.BindingSnapshotV1(binding)
	if err != nil || snapshot.BindingState != KernelScopeBindingBoundV1 ||
		snapshot.DescriptorState != TaskScopeKernelDescriptorInFlightV1 ||
		!snapshot.IndexPublished || snapshot.BindingRow != 2 {
		t.Fatalf("bound snapshot = %+v, %v", snapshot, err)
	}
	if err := kernel.PublishKernelScopeIOCompletionV1(TaskScopeIOCompletionV1{
		DescriptorKind:   TaskScopeKernelDescriptorReactorV1,
		DescriptorHandle: descriptor,
		OperationCookie:  0xabc,
		ResultCode:       -7,
		ResultBytes:      123,
	}); err != nil {
		t.Fatal(err)
	}
	result, err := kernel.ConsumeScopeIOCompletionV1(
		binding,
		structuredTestOwnerGenerationV1,
	)
	if err != nil || result.ResultCode != -7 || result.ResultBytes != 123 ||
		result.OperationCookie != 0xabc {
		t.Fatalf("completion result = %+v, %v", result, err)
	}
	row, generation, _ := DecodeKernelScopeBindingHandleV1(binding)
	state, controlGeneration, valid := DecodeKernelScopeBindingControlV1(
		kernel.bindings[row].Control.Load(),
	)
	if !valid || state != KernelScopeBindingFreeV1 ||
		controlGeneration != generation || kernel.descriptorIndex[row].Load() != 0 {
		t.Fatal("binding reused before index clear or did not return FREE")
	}
	scope, err := scopes.ScopeSnapshotV1(root, structuredTestOwnerGenerationV1)
	if err != nil || scopes.scopeRows[0][0].InflightScopeIOCount != 0 ||
		scopes.scopeRows[0][0].IOPinnedBytes != 0 || scope.AdmissionCount != 0 {
		t.Fatalf("scope I/O conservation = %+v, %v", scope, err)
	}
	if err := kernel.PublishKernelScopeIOCompletionV1(TaskScopeIOCompletionV1{
		DescriptorKind:   TaskScopeKernelDescriptorReactorV1,
		DescriptorHandle: descriptor,
		OperationCookie:  0xabc,
	}); !errors.Is(err, ErrStructuredScopeStaleV1) {
		t.Fatalf("stale completion after reuse = %v", err)
	}
}

func TestSubmitterPreemptRetainsBoundBindingEvidenceV1(t *testing.T) {
	_, kernel, root := newStructuredKernelRuntimeForTestV1(t)
	descriptor := runtimeabi.EncodeKernelHandleV1(9, 4)
	binding, err := kernel.SubmitScopeIOV1(TaskScopeIORequestV1{
		Scope:                   root,
		OwnerGeneration:         structuredTestOwnerGenerationV1,
		ExpectedCompletionEpoch: 0,
		DescriptorKind:          TaskScopeKernelDescriptorReactorV1,
		DescriptorHandle:        descriptor,
		OperationCookie:         1,
		PinnedBytes:             1,
		SubmitStatus:            TaskScopeKernelSubmitFailedV1,
	})
	if !errors.Is(err, ErrStructuredScopeCorruptV1) || binding == 0 {
		t.Fatalf("submit failure = %#x, %v", binding, err)
	}
	snapshot, snapshotErr := kernel.BindingSnapshotV1(binding)
	if snapshotErr != nil || snapshot.BindingState != KernelScopeBindingBoundV1 ||
		snapshot.DescriptorState != TaskScopeKernelDescriptorSubmittingV1 ||
		!snapshot.IndexPublished {
		t.Fatalf("retained submit evidence = %+v, %v", snapshot, snapshotErr)
	}
}

func TestCancelInvalidStateRequiresExactTerminalProofV1(t *testing.T) {
	_, kernel, root := newStructuredKernelRuntimeForTestV1(t)
	descriptor := runtimeabi.EncodeKernelHandleV1(11, 5)
	binding, err := kernel.SubmitScopeIOV1(TaskScopeIORequestV1{
		Scope:                   root,
		OwnerGeneration:         structuredTestOwnerGenerationV1,
		ExpectedCompletionEpoch: 0,
		DescriptorKind:          TaskScopeKernelDescriptorReactorV1,
		DescriptorHandle:        descriptor,
		OperationCookie:         2,
		PinnedBytes:             2,
		SubmitStatus:            TaskScopeKernelSubmitOKV1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := kernel.PublishKernelScopeIOCompletionV1(TaskScopeIOCompletionV1{
		DescriptorKind:   TaskScopeKernelDescriptorReactorV1,
		DescriptorHandle: descriptor,
		OperationCookie:  2,
	}); err != nil {
		t.Fatal(err)
	}
	if err := kernel.CancelKernelScopeIOV1(
		binding,
		structuredTestOwnerGenerationV1,
		TaskScopeCancelObservationV1{
			Status:               TaskScopeKernelCancelInvalidStateV1,
			DescriptorState:      TaskScopeKernelDescriptorCompletingV1,
			DescriptorGeneration: 11,
			IndexPublished:       true,
		},
	); err != nil {
		t.Fatal(err)
	}
	if err := kernel.CancelKernelScopeIOV1(
		binding,
		structuredTestOwnerGenerationV1,
		TaskScopeCancelObservationV1{
			Status:               TaskScopeKernelCancelInvalidStateV1,
			DescriptorState:      TaskScopeKernelDescriptorCompletingV1,
			DescriptorGeneration: 10,
			IndexPublished:       true,
		},
	); !errors.Is(err, ErrTaskScopeKernelInvalidStateV1) {
		t.Fatalf("lower-generation INVALID_STATE = %v", err)
	}
}

func TestBindingRetirementClosesScopeBeforeMutationV1(t *testing.T) {
	scopes, kernel, root := newStructuredKernelRuntimeForTestV1(t)
	descriptor := runtimeabi.EncodeKernelHandleV1(13, 6)
	row, _, err := KernelScopeBindingRowForDescriptorV1(
		TaskScopeKernelDescriptorReactorV1,
		descriptor,
	)
	if err != nil {
		t.Fatal(err)
	}
	control, _ := EncodeKernelScopeBindingControlV1(
		KernelScopeBindingFreeV1,
		taskScopeBindingGenerationMaxV1,
	)
	kernel.bindings[row].Control.Store(control)
	_, err = kernel.SubmitScopeIOV1(TaskScopeIORequestV1{
		Scope:                   root,
		OwnerGeneration:         structuredTestOwnerGenerationV1,
		ExpectedCompletionEpoch: 0,
		DescriptorKind:          TaskScopeKernelDescriptorReactorV1,
		DescriptorHandle:        descriptor,
		OperationCookie:         3,
		PinnedBytes:             3,
		SubmitStatus:            TaskScopeKernelSubmitOKV1,
	})
	if !errors.Is(err, ErrStructuredScopeResourceExhaustedV1) {
		t.Fatalf("binding retirement = %v", err)
	}
	state, generation, valid := DecodeKernelScopeBindingControlV1(
		kernel.bindings[row].Control.Load(),
	)
	scope, snapshotErr := scopes.ScopeSnapshotV1(root, structuredTestOwnerGenerationV1)
	if !valid || state != KernelScopeBindingRetiredV1 ||
		generation != taskScopeBindingGenerationMaxV1 || snapshotErr != nil ||
		scope.State != TaskScopeDrainingV1 || !scope.AdmissionClosed ||
		scopes.scopeRows[0][0].InflightScopeIOCount != 0 ||
		kernel.descriptorIndex[row].Load() != 0 {
		t.Fatalf("retirement state = %d, %d, %+v, %v", state, generation, scope, snapshotErr)
	}
}

func TestScopeIOBindingCapsRejectBeforeMutationV1(t *testing.T) {
	scopes, kernel, root := newStructuredKernelRuntimeForTestV1(t)
	for index := uint32(0); index < TaskScopeKernelMaxBlockingPerOwnerV1; index++ {
		_, err := kernel.SubmitScopeIOV1(TaskScopeIORequestV1{
			Scope:                   root,
			OwnerGeneration:         structuredTestOwnerGenerationV1,
			ExpectedCompletionEpoch: 0,
			DescriptorKind:          TaskScopeKernelDescriptorBlockingV1,
			DescriptorHandle:        runtimeabi.EncodeKernelHandleV1(1, index+1),
			OperationCookie:         uint64(index) + 1,
			PinnedBytes:             1,
			SubmitStatus:            TaskScopeKernelSubmitOKV1,
		})
		if err != nil {
			t.Fatalf("blocking admission %d = %v", index, err)
		}
	}
	before := scopes.scopeRows[0][0].Admission.Load()
	_, err := kernel.SubmitScopeIOV1(TaskScopeIORequestV1{
		Scope:                   root,
		OwnerGeneration:         structuredTestOwnerGenerationV1,
		ExpectedCompletionEpoch: 0,
		DescriptorKind:          TaskScopeKernelDescriptorBlockingV1,
		DescriptorHandle: runtimeabi.EncodeKernelHandleV1(
			1,
			TaskScopeKernelMaxBlockingPerOwnerV1+1,
		),
		OperationCookie: 100,
		PinnedBytes:     1,
		SubmitStatus:    TaskScopeKernelSubmitOKV1,
	})
	if !errors.Is(err, ErrStructuredScopeResourceExhaustedV1) ||
		scopes.scopeRows[0][0].InflightScopeIOCount !=
			TaskScopeKernelMaxIOPerScopeV1 ||
		scopes.scopeRows[0][0].Admission.Load() != before {
		t.Fatal("33rd scope I/O admission changed authority")
	}

	_, reactorKernel, reactorRoot := newStructuredKernelRuntimeForTestV1(t)
	for index := uint32(0); index < TaskScopeKernelMaxReactorPerOwnerV1; index++ {
		_, err = reactorKernel.SubmitScopeIOV1(TaskScopeIORequestV1{
			Scope:                   reactorRoot,
			OwnerGeneration:         structuredTestOwnerGenerationV1,
			ExpectedCompletionEpoch: 0,
			DescriptorKind:          TaskScopeKernelDescriptorReactorV1,
			DescriptorHandle:        runtimeabi.EncodeKernelHandleV1(1, index+1),
			OperationCookie:         uint64(index) + 1,
			PinnedBytes:             1,
			SubmitStatus:            TaskScopeKernelSubmitOKV1,
		})
		if err != nil {
			t.Fatalf("reactor admission %d = %v", index, err)
		}
	}
	_, err = reactorKernel.SubmitScopeIOV1(TaskScopeIORequestV1{
		Scope:                   reactorRoot,
		OwnerGeneration:         structuredTestOwnerGenerationV1,
		ExpectedCompletionEpoch: 0,
		DescriptorKind:          TaskScopeKernelDescriptorReactorV1,
		DescriptorHandle: runtimeabi.EncodeKernelHandleV1(
			1,
			TaskScopeKernelMaxReactorPerOwnerV1+1,
		),
		OperationCookie: 100,
		PinnedBytes:     1,
		SubmitStatus:    TaskScopeKernelSubmitOKV1,
	})
	if !errors.Is(err, ErrStructuredScopeResourceExhaustedV1) {
		t.Fatalf("ninth owner reactor admission = %v", err)
	}
}

func TestScopeIOBindingGenerationRejectsWrapV1(t *testing.T) {
	if _, err := EncodeKernelScopeBindingHandleV1(
		0,
		uint64(math.MaxUint64),
	); !errors.Is(err, ErrStructuredScopeInvalidV1) {
		t.Fatalf("binding generation wrap = %v", err)
	}
}

func newStructuredKernelRuntimeForTestV1(
	t *testing.T,
) (*StructuredConcurrencyRuntimeV1, *TaskScopeKernelRuntimeV1, ScopeRefV1) {
	t.Helper()
	scopes := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, scopes)
	root := openStructuredTestRootV1(t, scopes)
	kernel, err := NewTaskScopeKernelRuntimeV1(
		scopes,
		runtimeabi.NewKernelDeadlineServiceModelV1(),
	)
	if err != nil {
		t.Fatal(err)
	}
	return scopes, kernel, root
}
