package actorsrt

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"sync/atomic"

	"tetra_language/compiler/internal/runtimeabi"
)

const (
	TaskScopeKernelMaxIOPerScopeV1       = uint32(32)
	TaskScopeKernelMaxReactorPerOwnerV1  = uint32(8)
	TaskScopeKernelMaxBlockingPerOwnerV1 = uint32(32)
	TaskScopeDeadlineCandidateLimitV1    = uint32(33)
	TaskScopeDeadlineCauseV1             = uint8(2)
	TaskScopeBindingRetiredCauseV1       = uint8(15)
	TaskScopeWakeDeadlineV1              = uint32(8)
	TaskScopeWakeTaskDomainCloseV1       = uint32(256)
	taskScopeBindingGenerationMaxV1      = uint64(1<<48) - 1
)

var (
	ErrTaskScopeKernelBusyV1         = errors.New("structured Kernel authority is busy")
	ErrTaskScopeKernelInvalidStateV1 = errors.New(
		"structured Kernel descriptor state is invalid",
	)
)

type KernelScopeBindingStateV1 uint8

const (
	KernelScopeBindingFreeV1 KernelScopeBindingStateV1 = iota
	KernelScopeBindingBindingV1
	KernelScopeBindingBoundV1
	KernelScopeBindingCompletionReadyV1
	KernelScopeBindingConsumingV1
	KernelScopeBindingUnbindingV1
	KernelScopeBindingRetiredV1
)

type TaskScopeKernelDescriptorKindV1 uint8

const (
	TaskScopeKernelDescriptorReactorV1 TaskScopeKernelDescriptorKindV1 = iota + 1
	TaskScopeKernelDescriptorBlockingV1
)

type TaskScopeKernelDescriptorStateV1 uint8

const (
	TaskScopeKernelDescriptorPreparedV1 TaskScopeKernelDescriptorStateV1 = iota + 1
	TaskScopeKernelDescriptorSubmittingV1
	TaskScopeKernelDescriptorInFlightV1
	TaskScopeKernelDescriptorCancelRequestedV1
	TaskScopeKernelDescriptorCompletingV1
	TaskScopeKernelDescriptorReleasedV1
	TaskScopeKernelDescriptorRetiredV1
)

type TaskScopeKernelSubmitStatusV1 uint8

const (
	TaskScopeKernelSubmitOKV1 TaskScopeKernelSubmitStatusV1 = iota
	TaskScopeKernelSubmitFailedV1
)

type TaskScopeKernelCancelStatusV1 uint8

const (
	TaskScopeKernelCancelOKV1 TaskScopeKernelCancelStatusV1 = iota
	TaskScopeKernelCancelInvalidStateV1
)

type TaskScopeIORequestV1 struct {
	Scope                   ScopeRefV1
	OwnerGeneration         uint64
	ExpectedCompletionEpoch uint64
	DescriptorKind          TaskScopeKernelDescriptorKindV1
	DescriptorHandle        uint64
	OperationCookie         uint64
	PinnedBytes             uint64
	SubmitStatus            TaskScopeKernelSubmitStatusV1
}

type TaskScopeIOCompletionV1 struct {
	DescriptorKind   TaskScopeKernelDescriptorKindV1
	DescriptorHandle uint64
	OperationCookie  uint64
	ResultCode       int64
	ResultBytes      uint64
}

type TaskScopeIOResultV1 struct {
	BindingHandle    uint64
	DescriptorKind   TaskScopeKernelDescriptorKindV1
	DescriptorHandle uint64
	OperationCookie  uint64
	ResultCode       int64
	ResultBytes      uint64
}

type TaskScopeCancelObservationV1 struct {
	Status               TaskScopeKernelCancelStatusV1
	DescriptorState      TaskScopeKernelDescriptorStateV1
	DescriptorGeneration uint32
	IndexPublished       bool
}

type TaskScopeBindingSnapshotV1 struct {
	BindingHandle       uint64
	BindingRow          uint32
	BindingGeneration   uint64
	BindingState        KernelScopeBindingStateV1
	DescriptorKind      TaskScopeKernelDescriptorKindV1
	DescriptorHandle    uint64
	DescriptorState     TaskScopeKernelDescriptorStateV1
	OperationCookie     uint64
	OwnerGeneration     uint64
	Scope               ScopeRefV1
	PinnedBytes         uint64
	IndexPublished      bool
	CompletionPublished bool
}

type taskScopeKernelBindingMetaV1 struct {
	receipt              TaskScopeAdmissionReceiptV1
	bindingHandle        uint64
	descriptorKind       TaskScopeKernelDescriptorKindV1
	descriptorGeneration uint32
	descriptorState      TaskScopeKernelDescriptorStateV1
	pinnedBytes          uint64
	linked               bool
	completionPublished  bool
	resultCode           int64
	resultBytes          uint64
}

type TaskScopeKernelRuntimeV1 struct {
	scopes   *StructuredConcurrencyRuntimeV1
	deadline *runtimeabi.KernelDeadlineServiceModelV1

	mu               sync.Mutex
	bindings         []KernelScopeOperationBindingV1
	descriptorIndex  []atomic.Uint64
	meta             []taskScopeKernelBindingMetaV1
	ownerReactor     [TaskScopeOwnerCountV1]uint32
	ownerBlocking    [TaskScopeOwnerCountV1]uint32
	deadlineOwnerGen [TaskScopeOwnerCountV1]uint64
}

func NewTaskScopeKernelRuntimeV1(
	scopes *StructuredConcurrencyRuntimeV1,
	deadline *runtimeabi.KernelDeadlineServiceModelV1,
) (*TaskScopeKernelRuntimeV1, error) {
	if scopes == nil || deadline == nil || deadline.Layout == nil ||
		unsafeDeadlineLayoutInvalidV1(deadline.Layout) {
		return nil, ErrStructuredScopeInvalidV1
	}
	if err := scopes.ValidateStructuredRuntimeV1(); err != nil {
		return nil, err
	}
	return &TaskScopeKernelRuntimeV1{
		scopes:          scopes,
		deadline:        deadline,
		bindings:        make([]KernelScopeOperationBindingV1, KernelScopeOperationBindingCountV1),
		descriptorIndex: make([]atomic.Uint64, KernelScopeOperationBindingCountV1),
		meta:            make([]taskScopeKernelBindingMetaV1, KernelScopeOperationBindingCountV1),
	}, nil
}

func unsafeDeadlineLayoutInvalidV1(layout *runtimeabi.KernelDeadlineServiceV1) bool {
	if layout == nil || len(layout.Nodes) != TaskScopeOwnerCountV1 ||
		len(layout.Heap) != runtimeabi.KernelDeadlineHeapEntriesV1 {
		return true
	}
	return layout.Header.LayoutDigest != runtimeabi.ExecutionKernelLayoutDigestBytesV1()
}

func EncodeKernelScopeBindingControlV1(
	state KernelScopeBindingStateV1,
	generation uint64,
) (uint64, error) {
	if state > KernelScopeBindingRetiredV1 || generation > taskScopeBindingGenerationMaxV1 ||
		state != KernelScopeBindingFreeV1 && generation == 0 {
		return 0, ErrStructuredScopeInvalidV1
	}
	return generation<<16 | uint64(state), nil
}

func DecodeKernelScopeBindingControlV1(
	word uint64,
) (KernelScopeBindingStateV1, uint64, bool) {
	state := KernelScopeBindingStateV1(word & 0xff)
	generation := word >> 16
	return state, generation,
		word&0xff00 == 0 && state <= KernelScopeBindingRetiredV1 &&
			(state == KernelScopeBindingFreeV1 || generation != 0)
}

func EncodeKernelScopeBindingHandleV1(row uint32, generation uint64) (uint64, error) {
	if row >= KernelScopeOperationBindingCountV1 || generation == 0 ||
		generation > taskScopeBindingGenerationMaxV1 {
		return 0, ErrStructuredScopeInvalidV1
	}
	return generation<<16 | uint64(row+1), nil
}

func DecodeKernelScopeBindingHandleV1(handle uint64) (uint32, uint64, bool) {
	rowPlusOne := uint32(handle & 0xffff)
	generation := handle >> 16
	if rowPlusOne == 0 || rowPlusOne > KernelScopeOperationBindingCountV1 ||
		generation == 0 || generation > taskScopeBindingGenerationMaxV1 {
		return 0, 0, false
	}
	return rowPlusOne - 1, generation, true
}

func KernelScopeBindingRowForDescriptorV1(
	kind TaskScopeKernelDescriptorKindV1,
	descriptorHandle uint64,
) (uint32, uint32, error) {
	generation, slotPlusOne, ok := runtimeabi.DecodeKernelHandleV1(descriptorHandle)
	if !ok {
		return 0, 0, ErrStructuredScopeInvalidV1
	}
	switch kind {
	case TaskScopeKernelDescriptorReactorV1:
		if slotPlusOne > KernelScopeBindingReactorRowsV1 {
			return 0, 0, ErrStructuredScopeInvalidV1
		}
		return slotPlusOne - 1, generation, nil
	case TaskScopeKernelDescriptorBlockingV1:
		if slotPlusOne > KernelScopeBindingBlockingRowsV1 {
			return 0, 0, ErrStructuredScopeInvalidV1
		}
		return KernelScopeBindingReactorRowsV1 + slotPlusOne - 1, generation, nil
	default:
		return 0, 0, ErrStructuredScopeInvalidV1
	}
}

func (kernel *TaskScopeKernelRuntimeV1) SubmitScopeIOV1(
	request TaskScopeIORequestV1,
) (uint64, error) {
	if kernel == nil || kernel.scopes == nil || request.OperationCookie == 0 ||
		request.PinnedBytes == 0 || request.SubmitStatus > TaskScopeKernelSubmitFailedV1 {
		return 0, ErrStructuredScopeInvalidV1
	}
	bindingRow, descriptorGeneration, err := KernelScopeBindingRowForDescriptorV1(
		request.DescriptorKind,
		request.DescriptorHandle,
	)
	if err != nil {
		return 0, err
	}
	scopes := kernel.scopes
	scopes.mu.Lock()
	defer scopes.mu.Unlock()
	scope, ownerOrdinal, _, err := scopes.authScopeLockedV1(
		request.Scope,
		request.OwnerGeneration,
		TaskScopeOpenV1,
	)
	if err != nil {
		return 0, err
	}
	if scope.CompletionEpoch.Load() != request.ExpectedCompletionEpoch ||
		scope.InflightScopeIOCount >= TaskScopeKernelMaxIOPerScopeV1 ||
		scope.IOPinnedBytes > math.MaxUint64-request.PinnedBytes {
		return 0, ErrStructuredScopeResourceExhaustedV1
	}
	if request.DescriptorKind == TaskScopeKernelDescriptorReactorV1 &&
		kernel.ownerReactor[ownerOrdinal] >= TaskScopeKernelMaxReactorPerOwnerV1 ||
		request.DescriptorKind == TaskScopeKernelDescriptorBlockingV1 &&
			kernel.ownerBlocking[ownerOrdinal] >= TaskScopeKernelMaxBlockingPerOwnerV1 {
		return 0, ErrStructuredScopeResourceExhaustedV1
	}
	receipt, err := scopes.acquireAdmissionLockedV1(
		request.Scope,
		request.OwnerGeneration,
		true,
	)
	if err != nil {
		return 0, err
	}
	kernel.mu.Lock()
	defer kernel.mu.Unlock()
	binding := &kernel.bindings[bindingRow]
	state, generation, valid := DecodeKernelScopeBindingControlV1(binding.Control.Load())
	if !valid || state != KernelScopeBindingFreeV1 ||
		!kernel.bindingPayloadZeroLockedV1(bindingRow) ||
		kernel.descriptorIndex[bindingRow].Load() != 0 {
		_ = scopes.releaseAdmissionLockedV1(receipt, true)
		return 0, ErrStructuredScopeStaleV1
	}
	if generation == taskScopeBindingGenerationMaxV1 {
		retired, _ := EncodeKernelScopeBindingControlV1(
			KernelScopeBindingRetiredV1,
			generation,
		)
		binding.Control.Store(retired)
		_ = scopes.releaseAdmissionLockedV1(receipt, true)
		retireScopeForBindingExhaustionLockedV1(scope)
		return 0, ErrStructuredScopeResourceExhaustedV1
	}
	nextGeneration := generation + 1
	bindingHandle, _ := EncodeKernelScopeBindingHandleV1(bindingRow, nextGeneration)
	bindingWord, _ := EncodeKernelScopeBindingControlV1(
		KernelScopeBindingBindingV1,
		nextGeneration,
	)
	binding.Control.Store(bindingWord)
	binding.DescriptorHandle = request.DescriptorHandle
	binding.OperationCookie = request.OperationCookie
	binding.OwnerGeneration = request.OwnerGeneration
	binding.ScopeRef = request.Scope
	meta := &kernel.meta[bindingRow]
	*meta = taskScopeKernelBindingMetaV1{
		receipt:              receipt,
		bindingHandle:        bindingHandle,
		descriptorKind:       request.DescriptorKind,
		descriptorGeneration: descriptorGeneration,
		descriptorState:      TaskScopeKernelDescriptorPreparedV1,
		pinnedBytes:          request.PinnedBytes,
		linked:               true,
	}
	if err := kernel.linkBindingLockedV1(scope, bindingRow, bindingHandle); err != nil {
		kernel.resetBindingBeforeBoundLockedV1(bindingRow, generation)
		_ = scopes.releaseAdmissionLockedV1(receipt, true)
		return 0, err
	}
	scope.InflightScopeIOCount++
	scope.IOPinnedBytes += request.PinnedBytes
	if request.DescriptorKind == TaskScopeKernelDescriptorReactorV1 {
		kernel.ownerReactor[ownerOrdinal]++
	} else {
		kernel.ownerBlocking[ownerOrdinal]++
	}
	bound, _ := EncodeKernelScopeBindingControlV1(
		KernelScopeBindingBoundV1,
		nextGeneration,
	)
	binding.Control.Store(bound)
	kernel.descriptorIndex[bindingRow].Store(bindingHandle)
	meta.descriptorState = TaskScopeKernelDescriptorSubmittingV1
	if request.SubmitStatus != TaskScopeKernelSubmitOKV1 {
		return bindingHandle, ErrStructuredScopeCorruptV1
	}
	meta.descriptorState = TaskScopeKernelDescriptorInFlightV1
	return bindingHandle, nil
}

func retireScopeForBindingExhaustionLockedV1(scope *TaskScopeRowV1) {
	if scope == nil {
		return
	}
	state, cause, generation, valid := DecodeTaskScopeControlV1(scope.Control.Load())
	if !valid || state != TaskScopeOpenV1 {
		return
	}
	count, _, admissionValid := DecodeTaskScopeAdmissionV1(scope.Admission.Load())
	credits, _ := DecodeTaskScopeTreeCreditV1(scope.TreeCreditWord.Load())
	if !admissionValid {
		return
	}
	scope.Admission.Store(EncodeTaskScopeAdmissionV1(count, true))
	closedCredits, _ := EncodeTaskScopeTreeCreditV1(credits, true)
	scope.TreeCreditWord.Store(closedCredits)
	if cause == 0 {
		cause = TaskScopeBindingRetiredCauseV1
	}
	draining, _ := EncodeTaskScopeControlV1(TaskScopeDrainingV1, cause, generation)
	scope.Control.Store(draining)
}

func (kernel *TaskScopeKernelRuntimeV1) PublishKernelScopeIOCompletionV1(
	completion TaskScopeIOCompletionV1,
) error {
	if kernel == nil {
		return ErrStructuredScopeInvalidV1
	}
	bindingRow, descriptorGeneration, err := KernelScopeBindingRowForDescriptorV1(
		completion.DescriptorKind,
		completion.DescriptorHandle,
	)
	if err != nil || completion.OperationCookie == 0 {
		return ErrStructuredScopeInvalidV1
	}
	kernel.mu.Lock()
	defer kernel.mu.Unlock()
	bindingHandle := kernel.descriptorIndex[bindingRow].Load()
	row, generation, ok := DecodeKernelScopeBindingHandleV1(bindingHandle)
	if !ok || row != bindingRow {
		return ErrStructuredScopeStaleV1
	}
	binding := &kernel.bindings[bindingRow]
	state, controlGeneration, valid := DecodeKernelScopeBindingControlV1(
		binding.Control.Load(),
	)
	meta := &kernel.meta[bindingRow]
	if !valid || state != KernelScopeBindingBoundV1 ||
		controlGeneration != generation || meta.bindingHandle != bindingHandle ||
		!meta.linked || meta.descriptorKind != completion.DescriptorKind ||
		meta.descriptorGeneration != descriptorGeneration ||
		(meta.descriptorState != TaskScopeKernelDescriptorInFlightV1 &&
			meta.descriptorState != TaskScopeKernelDescriptorCancelRequestedV1) ||
		binding.DescriptorHandle != completion.DescriptorHandle ||
		binding.OperationCookie != completion.OperationCookie {
		return ErrStructuredScopeStaleV1
	}
	meta.descriptorState = TaskScopeKernelDescriptorCompletingV1
	meta.resultCode = completion.ResultCode
	meta.resultBytes = completion.ResultBytes
	ready, _ := EncodeKernelScopeBindingControlV1(
		KernelScopeBindingCompletionReadyV1,
		generation,
	)
	if !binding.Control.CompareAndSwap(
		mustKernelScopeBindingControlV1(KernelScopeBindingBoundV1, generation),
		ready,
	) {
		return ErrStructuredScopeCorruptV1
	}
	meta.completionPublished = true
	return nil
}

func (kernel *TaskScopeKernelRuntimeV1) ConsumeScopeIOCompletionV1(
	bindingHandle uint64,
	ownerGeneration uint64,
) (TaskScopeIOResultV1, error) {
	if kernel == nil || bindingHandle == 0 {
		return TaskScopeIOResultV1{}, ErrStructuredScopeInvalidV1
	}
	bindingRow, generation, ok := DecodeKernelScopeBindingHandleV1(bindingHandle)
	if !ok {
		return TaskScopeIOResultV1{}, ErrStructuredScopeInvalidV1
	}
	scopes := kernel.scopes
	scopes.mu.Lock()
	defer scopes.mu.Unlock()
	kernel.mu.Lock()
	defer kernel.mu.Unlock()
	binding := &kernel.bindings[bindingRow]
	state, controlGeneration, valid := DecodeKernelScopeBindingControlV1(
		binding.Control.Load(),
	)
	meta := &kernel.meta[bindingRow]
	if !valid || state != KernelScopeBindingCompletionReadyV1 ||
		controlGeneration != generation || meta.bindingHandle != bindingHandle ||
		!meta.linked || !meta.completionPublished ||
		binding.OwnerGeneration != ownerGeneration ||
		kernel.descriptorIndex[bindingRow].Load() != bindingHandle {
		return TaskScopeIOResultV1{}, ErrStructuredScopeStaleV1
	}
	scope, ownerOrdinal, _, err := scopes.authScopeLockedV1(
		binding.ScopeRef,
		ownerGeneration,
		TaskScopeOpenV1,
		TaskScopeCancelingV1,
		TaskScopeDrainingV1,
	)
	if err != nil || meta.receipt.Scope != binding.ScopeRef ||
		meta.receipt.OwnerGeneration != ownerGeneration ||
		scope.InflightScopeIOCount == 0 || scope.IOPinnedBytes < meta.pinnedBytes {
		return TaskScopeIOResultV1{}, ErrStructuredScopeCorruptV1
	}
	if err := validateAssignedReceiptLockedV1(scopes, meta.receipt); err != nil {
		return TaskScopeIOResultV1{}, err
	}
	consuming, _ := EncodeKernelScopeBindingControlV1(
		KernelScopeBindingConsumingV1,
		generation,
	)
	ready := mustKernelScopeBindingControlV1(
		KernelScopeBindingCompletionReadyV1,
		generation,
	)
	if !binding.Control.CompareAndSwap(ready, consuming) {
		return TaskScopeIOResultV1{}, ErrStructuredScopeCorruptV1
	}
	result := TaskScopeIOResultV1{
		BindingHandle:    bindingHandle,
		DescriptorKind:   meta.descriptorKind,
		DescriptorHandle: binding.DescriptorHandle,
		OperationCookie:  binding.OperationCookie,
		ResultCode:       meta.resultCode,
		ResultBytes:      meta.resultBytes,
	}
	if err := kernel.unlinkBindingLockedV1(scope, bindingRow, bindingHandle); err != nil {
		return TaskScopeIOResultV1{}, err
	}
	scope.InflightScopeIOCount--
	scope.IOPinnedBytes -= meta.pinnedBytes
	if meta.descriptorKind == TaskScopeKernelDescriptorReactorV1 {
		if kernel.ownerReactor[ownerOrdinal] == 0 {
			return TaskScopeIOResultV1{}, ErrStructuredScopeCorruptV1
		}
		kernel.ownerReactor[ownerOrdinal]--
	} else {
		if kernel.ownerBlocking[ownerOrdinal] == 0 {
			return TaskScopeIOResultV1{}, ErrStructuredScopeCorruptV1
		}
		kernel.ownerBlocking[ownerOrdinal]--
	}
	if !kernel.descriptorIndex[bindingRow].CompareAndSwap(bindingHandle, 0) {
		return TaskScopeIOResultV1{}, ErrStructuredScopeCorruptV1
	}
	meta.descriptorState = TaskScopeKernelDescriptorReleasedV1
	if err := scopes.releaseAdmissionLockedV1(meta.receipt, true); err != nil {
		return TaskScopeIOResultV1{}, err
	}
	unbinding, _ := EncodeKernelScopeBindingControlV1(
		KernelScopeBindingUnbindingV1,
		generation,
	)
	binding.Control.Store(unbinding)
	*binding = KernelScopeOperationBindingV1{}
	*meta = taskScopeKernelBindingMetaV1{}
	if generation == taskScopeBindingGenerationMaxV1 {
		retired, _ := EncodeKernelScopeBindingControlV1(
			KernelScopeBindingRetiredV1,
			generation,
		)
		binding.Control.Store(retired)
		retireScopeForBindingExhaustionLockedV1(scope)
		return result, nil
	}
	free, _ := EncodeKernelScopeBindingControlV1(
		KernelScopeBindingFreeV1,
		generation,
	)
	binding.Control.Store(free)
	return result, nil
}

func validateAssignedReceiptLockedV1(
	scopes *StructuredConcurrencyRuntimeV1,
	receipt TaskScopeAdmissionReceiptV1,
) error {
	record, ok := scopes.receipts[receipt.Token]
	if !ok || record.receipt != receipt || !record.assigned {
		return ErrStructuredScopeCorruptV1
	}
	return nil
}

func (kernel *TaskScopeKernelRuntimeV1) CancelKernelScopeIOV1(
	bindingHandle uint64,
	ownerGeneration uint64,
	observation TaskScopeCancelObservationV1,
) error {
	if kernel == nil || observation.Status > TaskScopeKernelCancelInvalidStateV1 {
		return ErrStructuredScopeInvalidV1
	}
	bindingRow, generation, ok := DecodeKernelScopeBindingHandleV1(bindingHandle)
	if !ok {
		return ErrStructuredScopeInvalidV1
	}
	kernel.mu.Lock()
	defer kernel.mu.Unlock()
	binding := &kernel.bindings[bindingRow]
	state, controlGeneration, valid := DecodeKernelScopeBindingControlV1(
		binding.Control.Load(),
	)
	meta := &kernel.meta[bindingRow]
	if !valid || controlGeneration != generation || meta.bindingHandle != bindingHandle ||
		binding.OwnerGeneration != ownerGeneration || !meta.linked {
		return ErrStructuredScopeStaleV1
	}
	if observation.Status == TaskScopeKernelCancelOKV1 {
		if state != KernelScopeBindingBoundV1 ||
			meta.descriptorState != TaskScopeKernelDescriptorInFlightV1 ||
			kernel.descriptorIndex[bindingRow].Load() != bindingHandle {
			return ErrTaskScopeKernelInvalidStateV1
		}
		meta.descriptorState = TaskScopeKernelDescriptorCancelRequestedV1
		return nil
	}
	if validCancelInvalidStateProofV1(
		meta,
		state,
		kernel.descriptorIndex[bindingRow].Load(),
		observation,
	) {
		return nil
	}
	return ErrTaskScopeKernelInvalidStateV1
}

func validCancelInvalidStateProofV1(
	meta *taskScopeKernelBindingMetaV1,
	bindingState KernelScopeBindingStateV1,
	index uint64,
	observation TaskScopeCancelObservationV1,
) bool {
	if meta == nil || observation.DescriptorGeneration == 0 {
		return false
	}
	current := meta.descriptorGeneration
	if observation.DescriptorGeneration < current {
		return false
	}
	if observation.DescriptorGeneration > current {
		return index == 0 && !observation.IndexPublished &&
			observation.DescriptorState >= TaskScopeKernelDescriptorPreparedV1 &&
			observation.DescriptorState <= TaskScopeKernelDescriptorRetiredV1
	}
	if current == math.MaxUint32 &&
		observation.DescriptorState == TaskScopeKernelDescriptorRetiredV1 {
		return bindingState == KernelScopeBindingRetiredV1 || index == 0
	}
	if observation.DescriptorState == TaskScopeKernelDescriptorCompletingV1 {
		return bindingState == KernelScopeBindingCompletionReadyV1 &&
			observation.IndexPublished && index == meta.bindingHandle
	}
	if observation.DescriptorState == TaskScopeKernelDescriptorReleasedV1 {
		return !observation.IndexPublished && index == 0 &&
			(bindingState == KernelScopeBindingUnbindingV1 ||
				bindingState == KernelScopeBindingFreeV1 ||
				bindingState == KernelScopeBindingRetiredV1)
	}
	return false
}

func (kernel *TaskScopeKernelRuntimeV1) BindingSnapshotV1(
	bindingHandle uint64,
) (TaskScopeBindingSnapshotV1, error) {
	if kernel == nil {
		return TaskScopeBindingSnapshotV1{}, ErrStructuredScopeInvalidV1
	}
	bindingRow, generation, ok := DecodeKernelScopeBindingHandleV1(bindingHandle)
	if !ok {
		return TaskScopeBindingSnapshotV1{}, ErrStructuredScopeInvalidV1
	}
	kernel.mu.Lock()
	defer kernel.mu.Unlock()
	binding := &kernel.bindings[bindingRow]
	state, controlGeneration, valid := DecodeKernelScopeBindingControlV1(
		binding.Control.Load(),
	)
	meta := &kernel.meta[bindingRow]
	if !valid || controlGeneration != generation || meta.bindingHandle != bindingHandle {
		return TaskScopeBindingSnapshotV1{}, ErrStructuredScopeStaleV1
	}
	return TaskScopeBindingSnapshotV1{
		BindingHandle:       bindingHandle,
		BindingRow:          bindingRow,
		BindingGeneration:   generation,
		BindingState:        state,
		DescriptorKind:      meta.descriptorKind,
		DescriptorHandle:    binding.DescriptorHandle,
		DescriptorState:     meta.descriptorState,
		OperationCookie:     binding.OperationCookie,
		OwnerGeneration:     binding.OwnerGeneration,
		Scope:               binding.ScopeRef,
		PinnedBytes:         meta.pinnedBytes,
		IndexPublished:      kernel.descriptorIndex[bindingRow].Load() == bindingHandle,
		CompletionPublished: meta.completionPublished,
	}, nil
}

func (kernel *TaskScopeKernelRuntimeV1) OwnerKernelQuiescentV1(
	ownerOrdinal uint32,
	ownerGeneration uint64,
) (bool, error) {
	if kernel == nil || ownerOrdinal >= TaskScopeOwnerCountV1 || ownerGeneration == 0 {
		return false, ErrStructuredScopeInvalidV1
	}
	kernel.scopes.mu.Lock()
	defer kernel.scopes.mu.Unlock()
	if _, _, err := kernel.scopes.authOwnerLockedV1(
		ownerOrdinal,
		ownerGeneration,
	); err != nil {
		return false, err
	}
	kernel.mu.Lock()
	defer kernel.mu.Unlock()
	return kernel.ownerReactor[ownerOrdinal] == 0 &&
		kernel.ownerBlocking[ownerOrdinal] == 0 &&
		kernel.deadlineOwnerGen[ownerOrdinal] == 0, nil
}

func (kernel *TaskScopeKernelRuntimeV1) linkBindingLockedV1(
	scope *TaskScopeRowV1,
	bindingRow uint32,
	bindingHandle uint64,
) error {
	binding := &kernel.bindings[bindingRow]
	if scope.IOBindingTail == 0 {
		if scope.IOBindingHead != 0 {
			return ErrStructuredScopeCorruptV1
		}
		scope.IOBindingHead = bindingHandle
		scope.IOBindingTail = bindingHandle
		return nil
	}
	tailRow, _, ok := DecodeKernelScopeBindingHandleV1(scope.IOBindingTail)
	if !ok || tailRow >= uint32(len(kernel.bindings)) {
		return ErrStructuredScopeCorruptV1
	}
	tail := &kernel.bindings[tailRow]
	if tail.NextHandle != 0 || !kernel.meta[tailRow].linked ||
		tail.ScopeRef != scope.SelfRef {
		return ErrStructuredScopeCorruptV1
	}
	tail.NextHandle = bindingHandle
	binding.PreviousHandle = scope.IOBindingTail
	scope.IOBindingTail = bindingHandle
	return nil
}

func (kernel *TaskScopeKernelRuntimeV1) unlinkBindingLockedV1(
	scope *TaskScopeRowV1,
	bindingRow uint32,
	bindingHandle uint64,
) error {
	binding := &kernel.bindings[bindingRow]
	if binding.PreviousHandle != 0 {
		previousRow, _, ok := DecodeKernelScopeBindingHandleV1(binding.PreviousHandle)
		if !ok || kernel.bindings[previousRow].NextHandle != bindingHandle {
			return ErrStructuredScopeCorruptV1
		}
		kernel.bindings[previousRow].NextHandle = binding.NextHandle
	} else if scope.IOBindingHead == bindingHandle {
		scope.IOBindingHead = binding.NextHandle
	} else {
		return ErrStructuredScopeCorruptV1
	}
	if binding.NextHandle != 0 {
		nextRow, _, ok := DecodeKernelScopeBindingHandleV1(binding.NextHandle)
		if !ok || kernel.bindings[nextRow].PreviousHandle != bindingHandle {
			return ErrStructuredScopeCorruptV1
		}
		kernel.bindings[nextRow].PreviousHandle = binding.PreviousHandle
	} else if scope.IOBindingTail == bindingHandle {
		scope.IOBindingTail = binding.PreviousHandle
	} else {
		return ErrStructuredScopeCorruptV1
	}
	if scope.IOBindingCursor == bindingHandle {
		scope.IOBindingCursor = binding.NextHandle
	}
	return nil
}

func (kernel *TaskScopeKernelRuntimeV1) resetBindingBeforeBoundLockedV1(
	bindingRow uint32,
	priorGeneration uint64,
) {
	binding := &kernel.bindings[bindingRow]
	*binding = KernelScopeOperationBindingV1{}
	kernel.meta[bindingRow] = taskScopeKernelBindingMetaV1{}
	free, _ := EncodeKernelScopeBindingControlV1(
		KernelScopeBindingFreeV1,
		priorGeneration,
	)
	binding.Control.Store(free)
}

func (kernel *TaskScopeKernelRuntimeV1) bindingPayloadZeroLockedV1(row uint32) bool {
	binding := &kernel.bindings[row]
	return binding.DescriptorHandle == 0 && binding.OperationCookie == 0 &&
		binding.OwnerGeneration == 0 && binding.ScopeRef == (ScopeRefV1{}) &&
		binding.PreviousHandle == 0 && binding.NextHandle == 0 &&
		kernel.meta[row] == (taskScopeKernelBindingMetaV1{})
}

func mustKernelScopeBindingControlV1(
	state KernelScopeBindingStateV1,
	generation uint64,
) uint64 {
	word, err := EncodeKernelScopeBindingControlV1(state, generation)
	if err != nil {
		panic(err)
	}
	return word
}

func (kernel *TaskScopeKernelRuntimeV1) BindDeadlineOwnerV1(
	ownerOrdinal uint32,
	ownerGeneration uint64,
) error {
	if kernel == nil || ownerOrdinal >= TaskScopeOwnerCountV1 || ownerGeneration == 0 {
		return ErrStructuredScopeInvalidV1
	}
	kernel.scopes.mu.Lock()
	defer kernel.scopes.mu.Unlock()
	if _, _, err := kernel.scopes.authOwnerLockedV1(
		ownerOrdinal,
		ownerGeneration,
	); err != nil {
		return err
	}
	kernel.mu.Lock()
	defer kernel.mu.Unlock()
	if kernel.deadlineOwnerGen[ownerOrdinal] != 0 {
		return ErrStructuredScopeStaleV1
	}
	if err := kernel.deadline.BindOwnerV1(ownerOrdinal, ownerGeneration); err != nil {
		return fmt.Errorf("%w: %v", ErrStructuredScopeCorruptV1, err)
	}
	kernel.deadlineOwnerGen[ownerOrdinal] = ownerGeneration
	return nil
}

func (kernel *TaskScopeKernelRuntimeV1) PublishOwnerDeadlineV1(
	ownerOrdinal uint32,
	ownerGeneration uint64,
) (uint64, error) {
	if kernel == nil || ownerOrdinal >= TaskScopeOwnerCountV1 {
		return 0, ErrStructuredScopeInvalidV1
	}
	kernel.scopes.mu.Lock()
	defer kernel.scopes.mu.Unlock()
	owner, rows, err := kernel.scopes.authOwnerLockedV1(ownerOrdinal, ownerGeneration)
	if err != nil {
		return 0, err
	}
	if rows == nil {
		return 0, ErrStructuredScopeCorruptV1
	}
	minimum := uint64(0)
	for local := uint32(0); local < TaskScopeRowsPerOwnerV1; local++ {
		row := &rows[local]
		state, _, _, valid := DecodeTaskScopeControlV1(row.Control.Load())
		if !valid {
			return 0, ErrStructuredScopeCorruptV1
		}
		if state != TaskScopeOpenV1 && state != TaskScopeCancelingV1 &&
			state != TaskScopeDrainingV1 {
			continue
		}
		if row.DeadlineNS != 0 && (minimum == 0 || row.DeadlineNS < minimum) {
			minimum = row.DeadlineNS
		}
	}
	if owner.DeadlineRequestGeneration.Load() == math.MaxUint64 {
		return 0, ErrStructuredScopeResourceExhaustedV1
	}
	nextRequest := owner.DeadlineRequestGeneration.Load() + 1
	kernel.mu.Lock()
	defer kernel.mu.Unlock()
	if kernel.deadlineOwnerGen[ownerOrdinal] != ownerGeneration {
		return 0, ErrStructuredScopeStaleV1
	}
	if minimum == 0 {
		err = kernel.deadline.DisarmDeadlineV1(ownerOrdinal, ownerGeneration)
	} else {
		err = kernel.deadline.PublishDeadlineV1(ownerOrdinal, ownerGeneration, minimum)
	}
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrStructuredScopeCorruptV1, err)
	}
	owner.DesiredDeadlineNS.Store(minimum)
	owner.DeadlineRequestGeneration.Store(nextRequest)
	return minimum, nil
}

func (kernel *TaskScopeKernelRuntimeV1) ApplyDeadlineUpdatesV1(
	limit uint32,
) (uint32, error) {
	if kernel == nil {
		return 0, ErrStructuredScopeInvalidV1
	}
	return kernel.deadline.ApplyDirtyV1(limit)
}

func (kernel *TaskScopeKernelRuntimeV1) FireOwnerDeadlineV1(
	ownerOrdinal uint32,
	ownerGeneration uint64,
	nowNS uint64,
) (ScopeRefV1, error) {
	if kernel == nil || nowNS == 0 || ownerOrdinal >= TaskScopeOwnerCountV1 {
		return ScopeRefV1{}, ErrStructuredScopeInvalidV1
	}
	minimumOwner, minimumDeadline, ok := kernel.deadline.MinimumV1()
	if !ok || minimumOwner != ownerOrdinal || minimumDeadline > nowNS {
		return ScopeRefV1{}, ErrStructuredScopeNotReadyV1
	}
	scopes := kernel.scopes
	scopes.mu.Lock()
	defer scopes.mu.Unlock()
	owner, rows, err := scopes.authOwnerLockedV1(ownerOrdinal, ownerGeneration)
	if err != nil {
		return ScopeRefV1{}, err
	}
	var selected *TaskScopeRowV1
	for local := uint32(0); local < TaskScopeRowsPerOwnerV1; local++ {
		row := &rows[local]
		state, _, _, valid := DecodeTaskScopeControlV1(row.Control.Load())
		if !valid {
			return ScopeRefV1{}, ErrStructuredScopeCorruptV1
		}
		if state == TaskScopeOpenV1 && row.DeadlineNS != 0 && row.DeadlineNS <= nowNS &&
			(selected == nil || row.DeadlineNS < selected.DeadlineNS) {
			selected = row
		}
	}
	if selected == nil {
		return ScopeRefV1{}, ErrStructuredScopeNotReadyV1
	}
	state, cause, generation, _ := DecodeTaskScopeControlV1(selected.Control.Load())
	if state != TaskScopeOpenV1 {
		return ScopeRefV1{}, ErrStructuredScopeStaleV1
	}
	count, _, valid := DecodeTaskScopeAdmissionV1(selected.Admission.Load())
	credits, _ := DecodeTaskScopeTreeCreditV1(selected.TreeCreditWord.Load())
	if !valid || selected.CompletionEpoch.Load() == math.MaxUint64 ||
		owner.DeadlineFireEpoch.Load() == math.MaxUint64 {
		return ScopeRefV1{}, ErrStructuredScopeResourceExhaustedV1
	}
	kernel.mu.Lock()
	if kernel.deadlineOwnerGen[ownerOrdinal] != ownerGeneration {
		kernel.mu.Unlock()
		return ScopeRefV1{}, ErrStructuredScopeStaleV1
	}
	if err := kernel.deadline.DisarmDeadlineV1(ownerOrdinal, ownerGeneration); err != nil {
		kernel.mu.Unlock()
		return ScopeRefV1{}, fmt.Errorf("%w: %v", ErrStructuredScopeCorruptV1, err)
	}
	kernel.mu.Unlock()
	if cause == 0 {
		cause = TaskScopeDeadlineCauseV1
	}
	selected.Admission.Store(EncodeTaskScopeAdmissionV1(count, true))
	closedCredits, _ := EncodeTaskScopeTreeCreditV1(credits, true)
	selected.TreeCreditWord.Store(closedCredits)
	selected.CompletionEpoch.Add(1)
	draining, _ := EncodeTaskScopeControlV1(TaskScopeDrainingV1, cause, generation)
	selected.Control.Store(draining)
	owner.DeadlineFiredGeneration.Store(owner.DeadlineRequestGeneration.Load())
	owner.DeadlineFireEpoch.Add(1)
	owner.WakeReasonBits.Or(TaskScopeWakeDeadlineV1)
	return selected.SelfRef, nil
}

func (kernel *TaskScopeKernelRuntimeV1) UnbindDeadlineOwnerV1(
	ownerOrdinal uint32,
	ownerGeneration uint64,
) error {
	if kernel == nil || ownerOrdinal >= TaskScopeOwnerCountV1 {
		return ErrStructuredScopeInvalidV1
	}
	kernel.scopes.mu.Lock()
	defer kernel.scopes.mu.Unlock()
	if _, _, err := kernel.scopes.authOwnerLockedV1(
		ownerOrdinal,
		ownerGeneration,
	); err != nil {
		return err
	}
	kernel.mu.Lock()
	defer kernel.mu.Unlock()
	if kernel.deadlineOwnerGen[ownerOrdinal] != ownerGeneration ||
		kernel.ownerReactor[ownerOrdinal] != 0 || kernel.ownerBlocking[ownerOrdinal] != 0 {
		return ErrStructuredScopeNotReadyV1
	}
	if err := kernel.deadline.DisarmDeadlineV1(ownerOrdinal, ownerGeneration); err != nil {
		return fmt.Errorf("%w: %v", ErrStructuredScopeCorruptV1, err)
	}
	if _, err := kernel.deadline.ApplyDirtyV1(64); err != nil {
		return fmt.Errorf("%w: %v", ErrStructuredScopeCorruptV1, err)
	}
	if err := kernel.deadline.UnbindOwnerV1(ownerOrdinal, ownerGeneration); err != nil {
		return fmt.Errorf("%w: %v", ErrStructuredScopeNotReadyV1, err)
	}
	kernel.deadlineOwnerGen[ownerOrdinal] = 0
	return nil
}

func (kernel *TaskScopeKernelRuntimeV1) ArmActorScopeWaitV1(
	actorSlot *ActorSlotV1,
	actorGeneration uint64,
	scopeRef ScopeRefV1,
	scopeOwnerGeneration uint64,
) (uint64, ActorWaitTargetV1, error) {
	if kernel == nil || actorSlot == nil || actorSlot.Generation != actorGeneration ||
		ActorSlotKindV1(actorSlot.SlotFlags) != ActorSlotKindActorV1 {
		return 0, ActorWaitTargetV1{}, ErrStructuredScopeInvalidV1
	}
	kernel.scopes.mu.Lock()
	defer kernel.scopes.mu.Unlock()
	scope, _, _, err := kernel.scopes.authScopeLockedV1(
		scopeRef,
		scopeOwnerGeneration,
		TaskScopeOpenV1,
		TaskScopeCancelingV1,
		TaskScopeDrainingV1,
	)
	if err != nil {
		return 0, ActorWaitTargetV1{}, err
	}
	current := actorSlot.WaiterWord.Load()
	state, kind, generation, valid := DecodeActorWaiterWordV1(current)
	if !valid || state != ActorWaitIdleV1 || kind != ActorWaitNoneV1 ||
		generation == actorWaiterGenerationMaxV1 {
		return 0, ActorWaitTargetV1{}, ErrStructuredScopeResourceExhaustedV1
	}
	target := ActorWaitTargetV1{
		TargetPlusOne:    scopeRef.OwnerMajorOrdinalPlusOne,
		TargetKind:       uint32(ActorWaitTaskScopeV1),
		TargetGeneration: scopeRef.Generation,
		WaiterGeneration: generation + 1,
		ObservedEpoch:    scope.CompletionEpoch.Load(),
	}
	actorSlot.WaitTarget = target
	armed, _ := EncodeActorWaiterWordV1(
		ActorWaitArmingV1,
		ActorWaitTaskScopeV1,
		generation+1,
	)
	if !actorSlot.WaiterWord.CompareAndSwap(current, armed) {
		return 0, ActorWaitTargetV1{}, ErrStructuredScopeCorruptV1
	}
	if scope.CompletionEpoch.Load() != target.ObservedEpoch {
		if err := notifyActorScopeWaitWordV1(actorSlot, armed, target); err != nil {
			return 0, ActorWaitTargetV1{}, ErrStructuredScopeCorruptV1
		}
		return actorSlot.WaiterWord.Load(), target, nil
	}
	return armed, target, nil
}

func (kernel *TaskScopeKernelRuntimeV1) ParkActorScopeWaitV1(
	actorSlot *ActorSlotV1,
	expected uint64,
	target ActorWaitTargetV1,
	scopeOwnerGeneration uint64,
) (uint64, error) {
	if kernel == nil || actorSlot == nil {
		return 0, ErrStructuredScopeInvalidV1
	}
	kernel.scopes.mu.Lock()
	defer kernel.scopes.mu.Unlock()
	scopeRef := ScopeRefV1{
		OwnerMajorOrdinalPlusOne: target.TargetPlusOne,
		Generation:               target.TargetGeneration,
	}
	scope, _, _, err := kernel.scopes.authScopeLockedV1(
		scopeRef,
		scopeOwnerGeneration,
		TaskScopeOpenV1,
		TaskScopeCancelingV1,
		TaskScopeDrainingV1,
	)
	if err != nil {
		return 0, err
	}
	if scope.CompletionEpoch.Load() != target.ObservedEpoch {
		if err := notifyActorScopeWaitWordV1(actorSlot, expected, target); err != nil {
			return 0, ErrStructuredScopeCorruptV1
		}
		return actorSlot.WaiterWord.Load(), nil
	}
	state, kind, generation, valid := DecodeActorWaiterWordV1(expected)
	if !valid || state != ActorWaitArmingV1 || kind != ActorWaitTaskScopeV1 ||
		generation != target.WaiterGeneration || actorSlot.WaiterWord.Load() != expected ||
		actorSlot.WaitTarget != target {
		return 0, ErrStructuredScopeStaleV1
	}
	parked, _ := EncodeActorWaiterWordV1(
		ActorWaitParkedV1,
		ActorWaitTaskScopeV1,
		generation,
	)
	if !actorSlot.WaiterWord.CompareAndSwap(expected, parked) {
		return 0, ErrStructuredScopeCorruptV1
	}
	return parked, nil
}

func (kernel *TaskScopeKernelRuntimeV1) NotifyActorScopeWaitV1(
	actorSlot *ActorSlotV1,
	target ActorWaitTargetV1,
	scopeOwnerGeneration uint64,
) error {
	if kernel == nil || actorSlot == nil {
		return ErrStructuredScopeInvalidV1
	}
	kernel.scopes.mu.Lock()
	defer kernel.scopes.mu.Unlock()
	scopeRef := ScopeRefV1{
		OwnerMajorOrdinalPlusOne: target.TargetPlusOne,
		Generation:               target.TargetGeneration,
	}
	scope, _, _, err := kernel.scopes.authScopeLockedV1(
		scopeRef,
		scopeOwnerGeneration,
		TaskScopeOpenV1,
		TaskScopeCancelingV1,
		TaskScopeDrainingV1,
	)
	if err != nil || scope.CompletionEpoch.Load() == target.ObservedEpoch {
		return ErrStructuredScopeNotReadyV1
	}
	word := actorSlot.WaiterWord.Load()
	if err := notifyActorScopeWaitWordV1(actorSlot, word, target); err != nil {
		return ErrStructuredScopeStaleV1
	}
	return nil
}

func (kernel *TaskScopeKernelRuntimeV1) ClearActorScopeWaitV1(
	actorSlot *ActorSlotV1,
	expected uint64,
	target ActorWaitTargetV1,
) error {
	if kernel == nil || actorSlot == nil || actorSlot.WaiterWord.Load() != expected ||
		actorSlot.WaitTarget != target {
		return ErrStructuredScopeInvalidV1
	}
	state, kind, generation, valid := DecodeActorWaiterWordV1(expected)
	if !valid || state != ActorWaitNotifiedV1 || kind != ActorWaitTaskScopeV1 ||
		generation != target.WaiterGeneration {
		return ErrStructuredScopeStaleV1
	}
	idle, _ := EncodeActorWaiterWordV1(
		ActorWaitIdleV1,
		ActorWaitNoneV1,
		generation,
	)
	if !actorSlot.WaiterWord.CompareAndSwap(expected, idle) {
		return ErrStructuredScopeCorruptV1
	}
	actorSlot.WaitTarget = ActorWaitTargetV1{}
	return nil
}

func notifyActorScopeWaitWordV1(
	actorSlot *ActorSlotV1,
	expected uint64,
	target ActorWaitTargetV1,
) error {
	if actorSlot == nil || actorSlot.WaiterWord.Load() != expected ||
		actorSlot.WaitTarget != target || target.TargetPlusOne == 0 ||
		target.TargetKind != uint32(ActorWaitTaskScopeV1) ||
		target.TargetGeneration == 0 {
		return ErrStructuredScopeStaleV1
	}
	state, kind, generation, valid := DecodeActorWaiterWordV1(expected)
	if !valid || (state != ActorWaitArmingV1 && state != ActorWaitParkedV1) ||
		kind != ActorWaitTaskScopeV1 || generation != target.WaiterGeneration {
		return ErrStructuredScopeStaleV1
	}
	notified, _ := EncodeActorWaiterWordV1(
		ActorWaitNotifiedV1,
		ActorWaitTaskScopeV1,
		generation,
	)
	if !actorSlot.WaiterWord.CompareAndSwap(expected, notified) {
		return ErrStructuredScopeCorruptV1
	}
	return nil
}

func (kernel *TaskScopeKernelRuntimeV1) ArmCoordinatorScopeWaitV1(
	coordinatorGeneration uint64,
	scopeRef ScopeRefV1,
	scopeOwnerGeneration uint64,
	workerHandle uint64,
	parkEpoch uint64,
) (uint64, ActorWaitTargetV1, error) {
	if kernel == nil || workerHandle == 0 || parkEpoch == 0 {
		return 0, ActorWaitTargetV1{}, ErrStructuredScopeInvalidV1
	}
	scopes := kernel.scopes
	scopes.mu.Lock()
	defer scopes.mu.Unlock()
	coordinator, _, err := scopes.authOwnerLockedV1(
		TaskScopeMaxOwnerOrdinalV1,
		coordinatorGeneration,
	)
	if err != nil || ActorScopeOwnerKindV1(coordinator.OwnerKind) !=
		ActorScopeOwnerCoordinatorV1 {
		return 0, ActorWaitTargetV1{}, ErrStructuredScopeStaleV1
	}
	if coordinator.WakeReasonBits.Load()&TaskScopeWakeTaskDomainCloseV1 != 0 {
		return 0, ActorWaitTargetV1{}, ErrStructuredScopeNotReadyV1
	}
	scope, _, _, err := scopes.authScopeLockedV1(
		scopeRef,
		scopeOwnerGeneration,
		TaskScopeOpenV1,
		TaskScopeCancelingV1,
		TaskScopeDrainingV1,
	)
	if err != nil {
		return 0, ActorWaitTargetV1{}, err
	}
	current := coordinator.CoordinatorWaitWord.Load()
	state, kind, generation, valid := DecodeActorWaiterWordV1(current)
	if !valid || state != ActorWaitIdleV1 || kind != ActorWaitNoneV1 {
		return 0, ActorWaitTargetV1{}, ErrStructuredScopeNotReadyV1
	}
	if generation == actorWaiterGenerationMaxV1 {
		_, ownerEpoch, _ := decodeTaskScopeOwnerControlV1(coordinator.Control.Load())
		retired, _ := encodeTaskScopeOwnerControlV1(ActorScopeOwnerRetiredV1, ownerEpoch)
		coordinator.Control.Store(retired)
		return 0, ActorWaitTargetV1{}, ErrStructuredScopeResourceExhaustedV1
	}
	target := ActorWaitTargetV1{
		TargetPlusOne:    scopeRef.OwnerMajorOrdinalPlusOne,
		TargetKind:       uint32(ActorWaitTaskScopeV1),
		TargetGeneration: scopeRef.Generation,
		WaiterGeneration: generation + 1,
		ObservedEpoch:    scope.CompletionEpoch.Load(),
	}
	setCoordinatorWaitTargetV1(coordinator, target)
	coordinator.CoordinatorWorkerHandle = workerHandle
	coordinator.CoordinatorObservedParkEpoch = parkEpoch
	arming, _ := EncodeActorWaiterWordV1(
		ActorWaitArmingV1,
		ActorWaitTaskScopeV1,
		generation+1,
	)
	if !coordinator.CoordinatorWaitWord.CompareAndSwap(current, arming) {
		return 0, ActorWaitTargetV1{}, ErrStructuredScopeCorruptV1
	}
	if scope.CompletionEpoch.Load() != target.ObservedEpoch {
		notified, _ := EncodeActorWaiterWordV1(
			ActorWaitNotifiedV1,
			ActorWaitTaskScopeV1,
			generation+1,
		)
		if !coordinator.CoordinatorWaitWord.CompareAndSwap(arming, notified) {
			return 0, ActorWaitTargetV1{}, ErrStructuredScopeCorruptV1
		}
		return notified, target, nil
	}
	return arming, target, nil
}

func (kernel *TaskScopeKernelRuntimeV1) ParkCoordinatorScopeWaitV1(
	coordinatorGeneration uint64,
	scopeOwnerGeneration uint64,
	expected uint64,
	target ActorWaitTargetV1,
) (uint64, error) {
	if kernel == nil {
		return 0, ErrStructuredScopeInvalidV1
	}
	scopes := kernel.scopes
	scopes.mu.Lock()
	defer scopes.mu.Unlock()
	coordinator, _, err := scopes.authOwnerLockedV1(
		TaskScopeMaxOwnerOrdinalV1,
		coordinatorGeneration,
	)
	if err != nil || coordinatorWaitTargetV1(coordinator) != target ||
		coordinator.CoordinatorWaitWord.Load() != expected ||
		coordinator.WakeReasonBits.Load()&TaskScopeWakeTaskDomainCloseV1 != 0 {
		return 0, ErrStructuredScopeStaleV1
	}
	scopeRef := ScopeRefV1{
		OwnerMajorOrdinalPlusOne: target.TargetPlusOne,
		Generation:               target.TargetGeneration,
	}
	scope, _, _, err := scopes.authScopeLockedV1(
		scopeRef,
		scopeOwnerGeneration,
		TaskScopeOpenV1,
		TaskScopeCancelingV1,
		TaskScopeDrainingV1,
	)
	if err != nil {
		return 0, err
	}
	state, kind, generation, valid := DecodeActorWaiterWordV1(expected)
	if !valid || state != ActorWaitArmingV1 || kind != ActorWaitTaskScopeV1 ||
		generation != target.WaiterGeneration {
		return 0, ErrStructuredScopeStaleV1
	}
	if scope.CompletionEpoch.Load() != target.ObservedEpoch {
		notified, _ := EncodeActorWaiterWordV1(
			ActorWaitNotifiedV1,
			ActorWaitTaskScopeV1,
			generation,
		)
		if !coordinator.CoordinatorWaitWord.CompareAndSwap(expected, notified) {
			return 0, ErrStructuredScopeCorruptV1
		}
		return notified, nil
	}
	parked, _ := EncodeActorWaiterWordV1(
		ActorWaitParkedV1,
		ActorWaitTaskScopeV1,
		generation,
	)
	if !coordinator.CoordinatorWaitWord.CompareAndSwap(expected, parked) {
		return 0, ErrStructuredScopeCorruptV1
	}
	return parked, nil
}

func (kernel *TaskScopeKernelRuntimeV1) NotifyCoordinatorScopeWaitV1(
	coordinatorGeneration uint64,
	scopeOwnerGeneration uint64,
	target ActorWaitTargetV1,
) error {
	if kernel == nil {
		return ErrStructuredScopeInvalidV1
	}
	scopes := kernel.scopes
	scopes.mu.Lock()
	defer scopes.mu.Unlock()
	coordinator, _, err := scopes.authOwnerLockedV1(
		TaskScopeMaxOwnerOrdinalV1,
		coordinatorGeneration,
	)
	if err != nil || coordinatorWaitTargetV1(coordinator) != target {
		return ErrStructuredScopeStaleV1
	}
	scopeRef := ScopeRefV1{
		OwnerMajorOrdinalPlusOne: target.TargetPlusOne,
		Generation:               target.TargetGeneration,
	}
	scope, _, _, err := scopes.authScopeLockedV1(
		scopeRef,
		scopeOwnerGeneration,
		TaskScopeOpenV1,
		TaskScopeCancelingV1,
		TaskScopeDrainingV1,
	)
	if err != nil || scope.CompletionEpoch.Load() == target.ObservedEpoch {
		return ErrStructuredScopeNotReadyV1
	}
	word := coordinator.CoordinatorWaitWord.Load()
	state, kind, generation, valid := DecodeActorWaiterWordV1(word)
	if !valid || (state != ActorWaitArmingV1 && state != ActorWaitParkedV1) ||
		kind != ActorWaitTaskScopeV1 || generation != target.WaiterGeneration {
		return ErrStructuredScopeStaleV1
	}
	notified, _ := EncodeActorWaiterWordV1(
		ActorWaitNotifiedV1,
		ActorWaitTaskScopeV1,
		generation,
	)
	if coordinator.CoordinatorObservedParkEpoch == math.MaxUint64 {
		return ErrStructuredScopeResourceExhaustedV1
	}
	if !coordinator.CoordinatorWaitWord.CompareAndSwap(word, notified) {
		return ErrStructuredScopeCorruptV1
	}
	coordinator.CoordinatorObservedParkEpoch++
	return nil
}

func (kernel *TaskScopeKernelRuntimeV1) ClearCoordinatorScopeWaitV1(
	coordinatorGeneration uint64,
	expected uint64,
	target ActorWaitTargetV1,
) error {
	if kernel == nil {
		return ErrStructuredScopeInvalidV1
	}
	scopes := kernel.scopes
	scopes.mu.Lock()
	defer scopes.mu.Unlock()
	coordinator, _, err := scopes.authOwnerLockedV1(
		TaskScopeMaxOwnerOrdinalV1,
		coordinatorGeneration,
	)
	if err != nil || coordinator.CoordinatorWaitWord.Load() != expected ||
		coordinatorWaitTargetV1(coordinator) != target {
		return ErrStructuredScopeStaleV1
	}
	state, kind, generation, valid := DecodeActorWaiterWordV1(expected)
	if !valid || state != ActorWaitNotifiedV1 || kind != ActorWaitTaskScopeV1 ||
		generation != target.WaiterGeneration {
		return ErrStructuredScopeStaleV1
	}
	idle, _ := EncodeActorWaiterWordV1(
		ActorWaitIdleV1,
		ActorWaitNoneV1,
		generation,
	)
	if !coordinator.CoordinatorWaitWord.CompareAndSwap(expected, idle) {
		return ErrStructuredScopeCorruptV1
	}
	setCoordinatorWaitTargetV1(coordinator, ActorWaitTargetV1{})
	coordinator.CoordinatorWorkerHandle = 0
	coordinator.CoordinatorObservedParkEpoch = 0
	return nil
}

func coordinatorWaitTargetV1(owner *ActorScopeOwnerV1) ActorWaitTargetV1 {
	if owner == nil {
		return ActorWaitTargetV1{}
	}
	return ActorWaitTargetV1{
		TargetPlusOne:    owner.CoordinatorWaitTargetPlusOne,
		TargetKind:       owner.CoordinatorWaitTargetKind,
		TargetGeneration: owner.CoordinatorWaitTargetGeneration,
		WaiterGeneration: owner.CoordinatorWaitTargetWaiterGeneration,
		ObservedEpoch:    owner.CoordinatorWaitTargetObservedEpoch,
	}
}

func setCoordinatorWaitTargetV1(owner *ActorScopeOwnerV1, target ActorWaitTargetV1) {
	owner.CoordinatorWaitTargetPlusOne = target.TargetPlusOne
	owner.CoordinatorWaitTargetKind = target.TargetKind
	owner.CoordinatorWaitTargetGeneration = target.TargetGeneration
	owner.CoordinatorWaitTargetWaiterGeneration = target.WaiterGeneration
	owner.CoordinatorWaitTargetObservedEpoch = target.ObservedEpoch
}
