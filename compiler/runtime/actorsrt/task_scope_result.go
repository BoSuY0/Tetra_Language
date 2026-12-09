package actorsrt

import (
	"errors"
	"math"
)

const TaskResultTransferMaxBytesV1 = 8 * 1024 * 1024
const TaskResultTransferMaxEntriesV1 = 256

var (
	ErrTaskResultBusyV1         = errors.New("Task result destination is busy")
	ErrTaskResultBudgetV1       = errors.New("Task result destination budget is exhausted")
	ErrTaskResultCapacityV1     = errors.New("Task result output capacity is insufficient")
	ErrTaskDomainClosePendingV1 = errors.New("Task result domain close is pending")
)

type TaskResultTransferStatusV1 uint8

const (
	TaskResultTransferOKV1 TaskResultTransferStatusV1 = iota
	TaskResultTransferBusyV1
	TaskResultTransferBudgetV1
)

type TaskDomainCloseStatusV1 uint8

const (
	TaskDomainCloseOKV1 TaskDomainCloseStatusV1 = iota
	TaskDomainCloseBusyV1
	TaskDomainCloseNotEmptyV1
	TaskDomainCloseStaleV1
	TaskDomainCloseInvalidV1
)

type TaskTerminalBuilderV1 struct {
	TaskSlot       uint32
	TaskGeneration uint64
	Nonce          uint64
}

type TaskTerminalPublicationV1 struct {
	TaskSlot           uint32
	TaskGeneration     uint64
	ResultBytes        []byte
	TransferPlanDigest [32]byte
	TransferEntries    []TaskResultTransferEntryV1
}

type TaskResultTransferEntryV1 struct {
	AllocationToken uint64
	PayloadPointer  uint64
	SourceDomain    uint64
	SourceAuthority uint64
	LogicalBytes    uint64
	Interior        bool
	Envelope        bool
}

type TaskResultSnapshotV1 struct {
	TaskSlot             uint32
	TaskGeneration       uint64
	ResultState          TaskResultStateV1
	WaitState            TaskWaitStateV1
	CompletionEpoch      uint64
	EventPublished       bool
	ResultPublished      bool
	TerminalClosed       bool
	DomainCloseRequested bool
	DomainCloseClaimed   bool
	DomainClosed         bool
	ResultBytes          uint64
	TransferEntryCount   uint32
	TransferLogicalBytes uint64
}

type structuredTaskResultRuntimeV1 struct {
	taskGeneration     uint64
	nextNonce          uint64
	activeNonce        uint64
	builderActive      bool
	eventPublished     bool
	resultPublished    bool
	terminalClosed     bool
	resultClaimed      bool
	domainRequested    bool
	domainClaimed      bool
	domainClosed       bool
	resultBytes        []byte
	transferEntryCount uint32
	transferBytes      uint64
}

func (result *structuredTaskResultRuntimeV1) zeroV1() bool {
	return result != nil && result.taskGeneration == 0 && result.nextNonce == 0 &&
		result.activeNonce == 0 && !result.builderActive &&
		!result.eventPublished && !result.resultPublished &&
		!result.terminalClosed && !result.resultClaimed &&
		!result.domainRequested && !result.domainClaimed && !result.domainClosed &&
		result.resultBytes == nil &&
		result.transferEntryCount == 0 && result.transferBytes == 0
}

func (result *structuredTaskResultRuntimeV1) initializeV1(taskGeneration uint64) {
	result.taskGeneration = taskGeneration
	result.nextNonce = 1
}

func (result *structuredTaskResultRuntimeV1) consumedAndDomainClosedV1(
	completionWord uint64,
) bool {
	if result == nil || result.taskGeneration == 0 || !result.terminalClosed ||
		!result.resultClaimed || !result.domainClosed || result.resultBytes != nil {
		return false
	}
	state, _, _, ok := DecodeTaskCompletionWordV1(completionWord)
	return ok && state == TaskResultConsumedV1
}

func (runtime *StructuredConcurrencyRuntimeV1) BeginTaskTerminalPublicationV1(
	publication TaskTerminalPublicationV1,
) (TaskTerminalBuilderV1, error) {
	if runtime == nil || len(publication.ResultBytes) > TaskResultTransferMaxBytesV1 {
		return TaskTerminalBuilderV1{}, ErrStructuredScopeInvalidV1
	}
	prepared := append([]byte(nil), publication.ResultBytes...)
	transferBytes, err := validateTaskResultTransferPlanV1(
		publication.TransferEntries,
	)
	if err != nil {
		return TaskTerminalBuilderV1{}, err
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	membership, _, flags, cause, epoch, err := runtime.authMembershipLockedV1(
		publication.TaskSlot,
		publication.TaskGeneration,
		TaskScopeMembershipLiveV1,
	)
	if err != nil {
		return TaskTerminalBuilderV1{}, err
	}
	if !validPreclaimMembershipModeV1(flags) ||
		flags&TaskScopeMembershipCausePublishingV1 != 0 ||
		flags&TaskScopeMembershipResultReservationLiveV1 == 0 {
		return TaskTerminalBuilderV1{}, ErrStructuredScopeNotReadyV1
	}
	planDigest := publication.TransferPlanDigest
	if planDigest == ([32]byte{}) {
		planDigest = membership.TransferPlanDigest
	}
	if planDigest != membership.TransferPlanDigest {
		return TaskTerminalBuilderV1{}, ErrStructuredScopeStaleV1
	}
	metadata := runtime.taskMeta[publication.TaskSlot]
	actorSlot := metadata.actorSlot
	index := runtime.indexes[metadata.ownerOrdinal]
	if actorSlot == nil || actorSlot.Generation != publication.TaskGeneration ||
		index == nil || !taskCompletionBitSetV1(index, publication.TaskSlot) ||
		metadata.taskBitRole&taskWorkPublisherTaskV1 == 0 {
		return TaskTerminalBuilderV1{}, ErrStructuredScopeNotReadyV1
	}
	result := &runtime.results[publication.TaskSlot]
	oldCompletion := actorSlot.CompletionWord.Load()
	resultState, waitState, completionEpoch, valid := DecodeTaskCompletionWordV1(
		oldCompletion,
	)
	oldLifecycle := actorSlot.LifecycleWord.Load()
	lifecycleState, lifecycleFlags, lifecycleGeneration, lifecycleValid :=
		DecodeActorLifecycleWordV1(oldLifecycle)
	if !valid || result.taskGeneration != publication.TaskGeneration ||
		resultState != TaskResultEmptyV1 || result.builderActive ||
		result.terminalClosed || result.nextNonce == 0 ||
		result.nextNonce == math.MaxUint64 || !lifecycleValid ||
		lifecycleState != ActorLifecycleTaskFinalizeReadyV1 ||
		lifecycleFlags&uint16(actorLifecycleTerminalMaskV1) == 0 ||
		lifecycleGeneration == actorLifecycleGenerationMaxV1 {
		return TaskTerminalBuilderV1{}, ErrStructuredScopeStaleV1
	}
	terminal, _ := EncodeTaskScopeMembershipControlV1(
		TaskScopeMembershipTerminalPublishingV1,
		flags,
		cause,
		epoch,
	)
	building, _ := EncodeTaskCompletionWordV1(
		TaskResultBuildingV1,
		waitState,
		completionEpoch,
	)
	finalizingFlags := lifecycleFlags & uint16(
		actorLifecycleCancelMaskV1|actorLifecycleTerminalMaskV1,
	)
	finalizingFlags |= 1 << 9
	finalizing, encodeErr := EncodeActorLifecycleWordV1(
		ActorLifecycleTaskFinalizingV1,
		finalizingFlags,
		lifecycleGeneration+1,
	)
	if encodeErr != nil {
		return TaskTerminalBuilderV1{}, ErrStructuredScopeCorruptV1
	}
	membership.Control.Store(terminal)
	if !actorSlot.LifecycleWord.CompareAndSwap(oldLifecycle, finalizing) {
		return TaskTerminalBuilderV1{}, ErrStructuredScopeCorruptV1
	}
	if !actorSlot.CompletionWord.CompareAndSwap(oldCompletion, building) {
		return TaskTerminalBuilderV1{}, ErrStructuredScopeCorruptV1
	}
	builder := TaskTerminalBuilderV1{
		TaskSlot:       publication.TaskSlot,
		TaskGeneration: publication.TaskGeneration,
		Nonce:          result.nextNonce,
	}
	result.nextNonce++
	result.activeNonce = builder.Nonce
	result.builderActive = true
	result.resultBytes = prepared
	result.transferEntryCount = uint32(len(publication.TransferEntries))
	result.transferBytes = transferBytes
	return builder, nil
}

func (runtime *StructuredConcurrencyRuntimeV1) PublishTaskTerminalEventV1(
	builder TaskTerminalBuilderV1,
) error {
	if runtime == nil {
		return ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	return runtime.publishTaskTerminalEventLockedV1(builder)
}

func (runtime *StructuredConcurrencyRuntimeV1) PublishTaskResultReadyV1(
	builder TaskTerminalBuilderV1,
) error {
	if runtime == nil {
		return ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	result, _, _, _, _, _, err := runtime.authTerminalBuilderLockedV1(builder)
	if err != nil {
		return err
	}
	if result.resultPublished {
		return ErrStructuredScopeStaleV1
	}
	actorSlot := runtime.taskMeta[builder.TaskSlot].actorSlot
	if actorSlot == nil || actorSlot.Generation != builder.TaskGeneration {
		return ErrStructuredScopeStaleV1
	}
	old := actorSlot.CompletionWord.Load()
	resultState, waitState, epoch, valid := DecodeTaskCompletionWordV1(old)
	if !valid || resultState != TaskResultBuildingV1 {
		return ErrStructuredScopeCorruptV1
	}
	if waitState == TaskWaitParkedV1 {
		waitState = TaskWaitSnapshottingV1
	}
	ready, _ := EncodeTaskCompletionWordV1(TaskResultReadyV1, waitState, epoch)
	if !actorSlot.CompletionWord.CompareAndSwap(old, ready) {
		return ErrStructuredScopeCorruptV1
	}
	result.resultPublished = true
	return nil
}

func (runtime *StructuredConcurrencyRuntimeV1) FinishTaskTerminalPublicationV1(
	builder TaskTerminalBuilderV1,
) error {
	if runtime == nil {
		return ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	result, _, state, _, _, _, err := runtime.authTerminalBuilderLockedV1(builder)
	if err != nil {
		return err
	}
	actorSlot := runtime.taskMeta[builder.TaskSlot].actorSlot
	if actorSlot == nil || actorSlot.Generation != builder.TaskGeneration {
		return ErrStructuredScopeStaleV1
	}
	resultState, _, _, valid := DecodeTaskCompletionWordV1(
		actorSlot.CompletionWord.Load(),
	)
	oldLifecycle := actorSlot.LifecycleWord.Load()
	lifecycleState, _, lifecycleGeneration, lifecycleValid :=
		DecodeActorLifecycleWordV1(oldLifecycle)
	if !valid || state != TaskScopeMembershipEventReadyV1 ||
		resultState != TaskResultReadyV1 || !result.eventPublished ||
		!result.resultPublished || result.terminalClosed || !lifecycleValid ||
		lifecycleState != ActorLifecycleTaskFinalizingV1 {
		return ErrStructuredScopeNotReadyV1
	}
	closed, encodeErr := EncodeActorLifecycleWordV1(
		ActorLifecycleClosedV1,
		0,
		lifecycleGeneration,
	)
	if encodeErr != nil || !actorSlot.LifecycleWord.CompareAndSwap(oldLifecycle, closed) {
		return ErrStructuredScopeCorruptV1
	}
	result.builderActive = false
	result.activeNonce = 0
	result.terminalClosed = true
	return nil
}

func (runtime *StructuredConcurrencyRuntimeV1) PublishTaskTerminalV1(
	publication TaskTerminalPublicationV1,
) error {
	builder, err := runtime.BeginTaskTerminalPublicationV1(publication)
	if err != nil {
		return err
	}
	if err = runtime.PublishTaskTerminalEventV1(builder); err != nil {
		return err
	}
	if err = runtime.PublishTaskResultReadyV1(builder); err != nil {
		return err
	}
	return runtime.FinishTaskTerminalPublicationV1(builder)
}

func (runtime *StructuredConcurrencyRuntimeV1) ArmTaskJoinV1(
	taskSlot uint32,
	taskGeneration uint64,
	waiter *TaskJoinWaiterV1,
	arm TaskJoinArmV1,
) (uint64, error) {
	if runtime == nil || waiter == nil {
		return 0, ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if taskSlot >= uint32(len(runtime.results)) {
		return 0, ErrStructuredScopeInvalidV1
	}
	result := &runtime.results[taskSlot]
	actorSlot := runtime.taskMeta[taskSlot].actorSlot
	if actorSlot == nil || actorSlot.Generation != taskGeneration {
		return 0, ErrStructuredScopeStaleV1
	}
	_, _, completionEpoch, valid := DecodeTaskCompletionWordV1(
		actorSlot.CompletionWord.Load(),
	)
	if !valid || result.taskGeneration != taskGeneration ||
		arm.TaskGeneration != taskGeneration || arm.CompletionEpoch != completionEpoch {
		return 0, ErrStructuredScopeStaleV1
	}
	return waiter.ArmTaskJoinWaiterV1(&actorSlot.CompletionWord, arm)
}

func (runtime *StructuredConcurrencyRuntimeV1) JoinTaskResultV1(
	taskSlot uint32,
	taskGeneration uint64,
	output []byte,
	status TaskResultTransferStatusV1,
) error {
	if runtime == nil || status > TaskResultTransferBudgetV1 {
		return ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	membership, _, flags, cause, membershipEpoch, err :=
		runtime.authMembershipLockedV1(
			taskSlot,
			taskGeneration,
			TaskScopeMembershipEventReadyV1,
			TaskScopeMembershipEventObservedV1,
		)
	if err != nil {
		return err
	}
	result := &runtime.results[taskSlot]
	actorSlot := runtime.taskMeta[taskSlot].actorSlot
	if actorSlot == nil || actorSlot.Generation != taskGeneration {
		return ErrStructuredScopeStaleV1
	}
	lifecycleState, _, _, lifecycleValid := DecodeActorLifecycleWordV1(
		actorSlot.LifecycleWord.Load(),
	)
	if !result.terminalClosed || result.resultClaimed ||
		!lifecycleValid || lifecycleState != ActorLifecycleClosedV1 ||
		flags&TaskScopeMembershipHandleLiveV1 == 0 ||
		flags&TaskScopeMembershipAutoDropV1 != 0 ||
		flags&TaskScopeMembershipResultReservationLiveV1 == 0 ||
		len(output) < len(result.resultBytes) {
		if len(output) < len(result.resultBytes) {
			return ErrTaskResultCapacityV1
		}
		return ErrStructuredScopeStaleV1
	}
	original := actorSlot.CompletionWord.Load()
	resultState, waitState, epoch, valid := DecodeTaskCompletionWordV1(original)
	if !valid || resultState != TaskResultReadyV1 {
		return ErrStructuredScopeNotReadyV1
	}
	preparing, _ := EncodeTaskCompletionWordV1(
		TaskResultTransferPreparingV1,
		waitState,
		epoch,
	)
	if !actorSlot.CompletionWord.CompareAndSwap(original, preparing) {
		return ErrStructuredScopeStaleV1
	}
	if status != TaskResultTransferOKV1 {
		if !actorSlot.CompletionWord.CompareAndSwap(preparing, original) {
			return ErrStructuredScopeCorruptV1
		}
		if status == TaskResultTransferBusyV1 {
			return ErrTaskResultBusyV1
		}
		return ErrTaskResultBudgetV1
	}
	claimed, _ := EncodeTaskCompletionWordV1(
		TaskResultJoinClaimedV1,
		waitState,
		epoch,
	)
	if !actorSlot.CompletionWord.CompareAndSwap(preparing, claimed) {
		return ErrStructuredScopeCorruptV1
	}
	copy(output, result.resultBytes)
	return runtime.consumeTaskResultLockedV1(
		taskSlot,
		membership,
		flags,
		cause,
		membershipEpoch,
		TaskScopeMembershipHandleLiveV1,
		waitState,
		epoch,
	)
}

func (runtime *StructuredConcurrencyRuntimeV1) DropTaskResultV1(
	taskSlot uint32,
	taskGeneration uint64,
) error {
	if runtime == nil {
		return ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	membership, _, flags, cause, membershipEpoch, err :=
		runtime.authMembershipLockedV1(
			taskSlot,
			taskGeneration,
			TaskScopeMembershipEventReadyV1,
			TaskScopeMembershipEventObservedV1,
		)
	if err != nil {
		return err
	}
	result := &runtime.results[taskSlot]
	actorSlot := runtime.taskMeta[taskSlot].actorSlot
	if actorSlot == nil || actorSlot.Generation != taskGeneration {
		return ErrStructuredScopeStaleV1
	}
	lifecycleState, _, _, lifecycleValid := DecodeActorLifecycleWordV1(
		actorSlot.LifecycleWord.Load(),
	)
	original := actorSlot.CompletionWord.Load()
	resultState, waitState, epoch, valid := DecodeTaskCompletionWordV1(
		original,
	)
	if !valid || !lifecycleValid || lifecycleState != ActorLifecycleClosedV1 ||
		!result.terminalClosed || result.resultClaimed ||
		resultState != TaskResultReadyV1 ||
		flags&TaskScopeMembershipAutoDropV1 == 0 ||
		flags&TaskScopeMembershipHandleLiveV1 != 0 ||
		flags&TaskScopeMembershipResultReservationLiveV1 == 0 {
		return ErrStructuredScopeStaleV1
	}
	claimed, _ := EncodeTaskCompletionWordV1(
		TaskResultDropClaimedV1,
		waitState,
		epoch,
	)
	if !actorSlot.CompletionWord.CompareAndSwap(original, claimed) {
		return ErrStructuredScopeStaleV1
	}
	return runtime.consumeTaskResultLockedV1(
		taskSlot,
		membership,
		flags,
		cause,
		membershipEpoch,
		TaskScopeMembershipAutoDropV1,
		waitState,
		epoch,
	)
}

func (runtime *StructuredConcurrencyRuntimeV1) consumeTaskResultLockedV1(
	taskSlot uint32,
	membership *TaskScopeMembershipV1,
	flags TaskScopeMembershipFlagsV1,
	cause uint8,
	membershipEpoch uint64,
	mode TaskScopeMembershipFlagsV1,
	waitState TaskWaitStateV1,
	completionEpoch uint64,
) error {
	metadata := runtime.taskMeta[taskSlot]
	actorSlot := metadata.actorSlot
	result := &runtime.results[taskSlot]
	if actorSlot == nil || actorSlot.Generation != result.taskGeneration {
		return ErrStructuredScopeCorruptV1
	}
	claimed := actorSlot.CompletionWord.Load()
	claimedState, claimedWait, claimedEpoch, claimedValid := DecodeTaskCompletionWordV1(
		claimed,
	)
	if !claimedValid || claimedWait != waitState || claimedEpoch != completionEpoch ||
		(claimedState != TaskResultJoinClaimedV1 &&
			claimedState != TaskResultDropClaimedV1) {
		return ErrStructuredScopeCorruptV1
	}
	parent, _, _, err := runtime.authScopeLockedV1(
		membership.ParentScopeRef,
		metadata.parent.OwnerGeneration,
		TaskScopeOpenV1,
		TaskScopeCancelingV1,
		TaskScopeDrainingV1,
	)
	if err != nil || parent.ResultReservationCount == 0 ||
		parent.ChildResultReserved < membership.TaskResultReserved {
		return ErrStructuredScopeCorruptV1
	}
	flags &^= mode
	flags &^= TaskScopeMembershipResultReservationLiveV1
	state, _, _, _, valid := DecodeTaskScopeMembershipControlV1(
		membership.Control.Load(),
	)
	if !valid {
		return ErrStructuredScopeCorruptV1
	}
	updated, _ := EncodeTaskScopeMembershipControlV1(
		state,
		flags,
		cause,
		membershipEpoch,
	)
	membership.Control.Store(updated)
	parent.ResultReservationCount--
	parent.ChildResultReserved -= membership.TaskResultReserved
	membership.TaskResultReserved = 0
	result.resultBytes = nil
	result.transferEntryCount = 0
	result.transferBytes = 0
	result.resultClaimed = true
	result.domainRequested = true
	result.domainClaimed = false
	consumed, _ := EncodeTaskCompletionWordV1(
		TaskResultConsumedV1,
		waitState,
		completionEpoch,
	)
	if !actorSlot.CompletionWord.CompareAndSwap(claimed, consumed) {
		return ErrStructuredScopeCorruptV1
	}
	return nil
}

func (runtime *StructuredConcurrencyRuntimeV1) MarkTaskDomainClosedV1(
	taskSlot uint32,
	taskGeneration uint64,
) error {
	if runtime == nil {
		return ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	return runtime.closeTaskDomainLockedV1(
		taskSlot,
		taskGeneration,
		TaskDomainCloseOKV1,
	)
}

func (runtime *StructuredConcurrencyRuntimeV1) TryCloseTaskDomainV1(
	taskSlot uint32,
	taskGeneration uint64,
	status TaskDomainCloseStatusV1,
) error {
	if runtime == nil || status > TaskDomainCloseInvalidV1 {
		return ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	return runtime.closeTaskDomainLockedV1(taskSlot, taskGeneration, status)
}

func (runtime *StructuredConcurrencyRuntimeV1) closeTaskDomainLockedV1(
	taskSlot uint32,
	taskGeneration uint64,
	status TaskDomainCloseStatusV1,
) error {
	if taskSlot >= uint32(len(runtime.results)) {
		return ErrStructuredScopeInvalidV1
	}
	result := &runtime.results[taskSlot]
	actorSlot := runtime.taskMeta[taskSlot].actorSlot
	if actorSlot == nil || actorSlot.Generation != taskGeneration {
		return ErrStructuredScopeStaleV1
	}
	lifecycleState, _, _, lifecycleValid := DecodeActorLifecycleWordV1(
		actorSlot.LifecycleWord.Load(),
	)
	state, _, _, valid := DecodeTaskCompletionWordV1(
		actorSlot.CompletionWord.Load(),
	)
	if !valid || !lifecycleValid || lifecycleState != ActorLifecycleClosedV1 ||
		result.taskGeneration != taskGeneration ||
		state != TaskResultConsumedV1 || !result.domainRequested ||
		result.domainClaimed || result.domainClosed {
		return ErrStructuredScopeStaleV1
	}
	result.domainClaimed = true
	switch status {
	case TaskDomainCloseBusyV1, TaskDomainCloseNotEmptyV1:
		result.domainClaimed = false
		return ErrTaskDomainClosePendingV1
	case TaskDomainCloseOKV1:
		result.domainRequested = false
		result.domainClaimed = false
		result.domainClosed = true
		return nil
	default:
		return ErrStructuredScopeCorruptV1
	}
}

func (runtime *StructuredConcurrencyRuntimeV1) TaskSlotReusableV1(
	taskSlot uint32,
	taskGeneration uint64,
	actorSlot *ActorSlotV1,
	waiter *TaskJoinWaiterV1,
) (bool, error) {
	if runtime == nil || actorSlot == nil || waiter == nil ||
		taskSlot >= uint32(len(runtime.results)) {
		return false, ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	return runtime.taskSlotReusableLockedV1(
		taskSlot,
		taskGeneration,
		actorSlot,
		waiter,
	)
}

func (runtime *StructuredConcurrencyRuntimeV1) taskSlotReusableLockedV1(
	taskSlot uint32,
	taskGeneration uint64,
	actorSlot *ActorSlotV1,
	waiter *TaskJoinWaiterV1,
) (bool, error) {
	membership := &runtime.memberships[taskSlot]
	state, _, _, _, valid := DecodeTaskScopeMembershipControlV1(
		membership.Control.Load(),
	)
	result := &runtime.results[taskSlot]
	lifecycleState, _, _, lifecycleValid := DecodeActorLifecycleWordV1(
		actorSlot.LifecycleWord.Load(),
	)
	resultState, waitState, _, resultValid := DecodeTaskCompletionWordV1(
		actorSlot.CompletionWord.Load(),
	)
	if !valid || !lifecycleValid || !resultValid {
		return false, ErrStructuredScopeCorruptV1
	}
	return state == TaskScopeMembershipEmptyV1 &&
		taskScopeMembershipPayloadZeroV1(membership) &&
		actorSlot.Generation == taskGeneration &&
		ActorSlotKindV1(actorSlot.SlotFlags) == ActorSlotKindTaskV1 &&
		lifecycleState == ActorLifecycleClosedV1 &&
		result.taskGeneration == taskGeneration &&
		resultState == TaskResultConsumedV1 && waitState == TaskWaitIdleV1 &&
		result.consumedAndDomainClosedV1(actorSlot.CompletionWord.Load()) &&
		!runtime.taskMeta[taskSlot].linked &&
		!taskBitPresentAnywhereLockedV1(runtime, taskSlot) &&
		waiter.JoinGeneration.Load() != 0 &&
		waiter.JoinGeneration.Load() < math.MaxUint64-1 &&
		TaskJoinWaiterPayloadZeroV1(waiter), nil
}

func (runtime *StructuredConcurrencyRuntimeV1) RecycleTaskResultSlotV1(
	taskSlot uint32,
	taskGeneration uint64,
	actorSlot *ActorSlotV1,
	waiter *TaskJoinWaiterV1,
) error {
	if runtime == nil || actorSlot == nil || waiter == nil ||
		taskSlot >= uint32(len(runtime.results)) {
		return ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	reusable, err := runtime.taskSlotReusableLockedV1(
		taskSlot,
		taskGeneration,
		actorSlot,
		waiter,
	)
	if err != nil || !reusable {
		if err != nil {
			return err
		}
		return ErrStructuredScopeNotReadyV1
	}
	result := &runtime.results[taskSlot]
	result.taskGeneration = 0
	result.nextNonce = 0
	result.activeNonce = 0
	result.builderActive = false
	result.eventPublished = false
	result.resultPublished = false
	result.terminalClosed = false
	result.resultClaimed = false
	result.domainRequested = false
	result.domainClaimed = false
	result.domainClosed = false
	result.resultBytes = nil
	result.transferEntryCount = 0
	result.transferBytes = 0
	return nil
}

func (runtime *StructuredConcurrencyRuntimeV1) TaskResultSnapshotV1(
	taskSlot uint32,
	taskGeneration uint64,
) (TaskResultSnapshotV1, error) {
	if runtime == nil || taskSlot >= uint32(len(runtime.results)) {
		return TaskResultSnapshotV1{}, ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	result := &runtime.results[taskSlot]
	actorSlot := runtime.taskMeta[taskSlot].actorSlot
	if actorSlot == nil || actorSlot.Generation != taskGeneration {
		return TaskResultSnapshotV1{}, ErrStructuredScopeStaleV1
	}
	state, wait, epoch, valid := DecodeTaskCompletionWordV1(
		actorSlot.CompletionWord.Load(),
	)
	if !valid || result.taskGeneration != taskGeneration {
		return TaskResultSnapshotV1{}, ErrStructuredScopeStaleV1
	}
	return TaskResultSnapshotV1{
		TaskSlot:             taskSlot,
		TaskGeneration:       taskGeneration,
		ResultState:          state,
		WaitState:            wait,
		CompletionEpoch:      epoch,
		EventPublished:       result.eventPublished,
		ResultPublished:      result.resultPublished,
		TerminalClosed:       result.terminalClosed,
		DomainCloseRequested: result.domainRequested,
		DomainCloseClaimed:   result.domainClaimed,
		DomainClosed:         result.domainClosed,
		ResultBytes:          uint64(len(result.resultBytes)),
		TransferEntryCount:   result.transferEntryCount,
		TransferLogicalBytes: result.transferBytes,
	}, nil
}

func validateTaskResultTransferPlanV1(
	entries []TaskResultTransferEntryV1,
) (uint64, error) {
	if len(entries) > TaskResultTransferMaxEntriesV1 {
		return 0, ErrStructuredScopeResourceExhaustedV1
	}
	var total uint64
	for index, entry := range entries {
		if entry.AllocationToken == 0 || entry.PayloadPointer == 0 ||
			entry.SourceDomain == 0 || entry.SourceAuthority == 0 ||
			entry.LogicalBytes == 0 || entry.Interior || entry.Envelope {
			return 0, ErrStructuredScopeInvalidV1
		}
		if entry.LogicalBytes > TaskResultTransferMaxBytesV1-total {
			return 0, ErrStructuredScopeResourceExhaustedV1
		}
		for previous := 0; previous < index; previous++ {
			if entries[previous].AllocationToken == entry.AllocationToken ||
				entries[previous].PayloadPointer == entry.PayloadPointer {
				return 0, ErrStructuredScopeInvalidV1
			}
		}
		total += entry.LogicalBytes
	}
	return total, nil
}

func (runtime *StructuredConcurrencyRuntimeV1) authTerminalBuilderLockedV1(
	builder TaskTerminalBuilderV1,
) (
	*structuredTaskResultRuntimeV1,
	*TaskScopeMembershipV1,
	TaskScopeMembershipStateV1,
	TaskScopeMembershipFlagsV1,
	uint8,
	uint64,
	error,
) {
	if builder.TaskSlot >= uint32(len(runtime.results)) || builder.TaskGeneration == 0 ||
		builder.Nonce == 0 {
		return nil, nil, 0, 0, 0, 0, ErrStructuredScopeInvalidV1
	}
	membership, state, flags, cause, epoch, err := runtime.authMembershipLockedV1(
		builder.TaskSlot,
		builder.TaskGeneration,
		TaskScopeMembershipTerminalPublishingV1,
		TaskScopeMembershipEventReadyV1,
	)
	if err != nil {
		return nil, nil, 0, 0, 0, 0, err
	}
	result := &runtime.results[builder.TaskSlot]
	if result.taskGeneration != builder.TaskGeneration || !result.builderActive ||
		result.activeNonce != builder.Nonce {
		return nil, nil, 0, 0, 0, 0, ErrStructuredScopeStaleV1
	}
	return result, membership, state, flags, cause, epoch, nil
}

func validPreclaimMembershipModeV1(flags TaskScopeMembershipFlagsV1) bool {
	handle := flags&TaskScopeMembershipHandleLiveV1 != 0
	autoDrop := flags&TaskScopeMembershipAutoDropV1 != 0
	return handle != autoDrop
}

func taskBitPresentAnywhereLockedV1(
	runtime *StructuredConcurrencyRuntimeV1,
	taskSlot uint32,
) bool {
	for _, index := range runtime.indexes {
		if taskCompletionBitSetV1(index, taskSlot) {
			return true
		}
	}
	return false
}
