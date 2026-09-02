package actorsrt

import (
	"fmt"
	"math"
)

const taskScopeMembershipEpochMaxV1 = uint64(1<<52) - 1

type TaskScopeTaskAdmissionV1 struct {
	TaskSlot               uint32
	TaskGeneration         uint64
	ActorSlot              *ActorSlotV1
	ParentScope            ScopeRefV1
	OwnerGeneration        uint64
	TaskPayloadReserved    uint64
	TaskResultReserved     uint64
	TaskEntryDigest        [32]byte
	ResultDescriptorDigest [32]byte
	TransferPlanDigest     [32]byte
	AutoDrop               bool
}

type TaskScopeMembershipSnapshotV1 struct {
	TaskSlot        uint32
	TaskGeneration  uint64
	State           TaskScopeMembershipStateV1
	Flags           TaskScopeMembershipFlagsV1
	Cause           uint8
	Epoch           uint64
	ParentScope     ScopeRefV1
	TreeRoot        ScopeRefV1
	StructuredDepth uint32
	CompletionEpoch uint64
}

func EncodeTaskScopeMembershipControlV1(
	state TaskScopeMembershipStateV1,
	flags TaskScopeMembershipFlagsV1,
	cause uint8,
	epoch uint64,
) (uint64, error) {
	if state > TaskScopeMembershipRetiredV1 || uint8(flags) > 15 || cause > 15 ||
		epoch > taskScopeMembershipEpochMaxV1 ||
		state != TaskScopeMembershipEmptyV1 && epoch == 0 {
		return 0, ErrStructuredScopeInvalidV1
	}
	return epoch<<12 | uint64(cause)<<8 | uint64(flags)<<4 | uint64(state), nil
}

func DecodeTaskScopeMembershipControlV1(
	word uint64,
) (
	TaskScopeMembershipStateV1,
	TaskScopeMembershipFlagsV1,
	uint8,
	uint64,
	bool,
) {
	state := TaskScopeMembershipStateV1(word & 0x0f)
	flags := TaskScopeMembershipFlagsV1((word >> 4) & 0x0f)
	cause := uint8(word>>8) & 0x0f
	epoch := word >> 12
	validEpoch := epoch != 0 || state == TaskScopeMembershipEmptyV1
	return state, flags, cause, epoch,
		state <= TaskScopeMembershipRetiredV1 && validEpoch
}

func (runtime *StructuredConcurrencyRuntimeV1) AdmitTaskV1(
	request TaskScopeTaskAdmissionV1,
) error {
	if runtime == nil {
		return ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if request.TaskSlot >= TaskScopeMembershipV1CountV1 || request.TaskGeneration == 0 ||
		request.ActorSlot == nil || request.ActorSlot.Generation != request.TaskGeneration ||
		ActorSlotKindV1(request.ActorSlot.SlotFlags) != ActorSlotKindTaskV1 ||
		request.TaskEntryDigest == ([32]byte{}) ||
		request.ResultDescriptorDigest == ([32]byte{}) ||
		request.TransferPlanDigest == ([32]byte{}) {
		return fmt.Errorf("%w: task admission", ErrStructuredScopeInvalidV1)
	}
	parent, ownerOrdinal, _, err := runtime.authScopeLockedV1(
		request.ParentScope,
		request.OwnerGeneration,
		TaskScopeOpenV1,
	)
	if err != nil {
		return err
	}
	owner, _, err := runtime.authOwnerLockedV1(ownerOrdinal, request.OwnerGeneration)
	if err != nil {
		return err
	}
	if parent.Depth >= TaskScopeMaxDepthV1 ||
		parent.MemberTaskCount+parent.DirectScopeCount >= TaskScopeMaxDirectRecordsV1 ||
		owner.LinkedTaskCount >= TaskScopeMaxDirectRecordsV1 ||
		parent.ChildPayloadReserved > math.MaxUint64-request.TaskPayloadReserved ||
		parent.ChildResultReserved > math.MaxUint64-request.TaskResultReserved {
		return ErrStructuredScopeResourceExhaustedV1
	}
	rootRef := parent.TreeRootRef
	root, _, _, err := runtime.authScopeLockedV1(
		rootRef,
		request.OwnerGeneration,
		TaskScopeOpenV1,
	)
	if err != nil {
		return err
	}
	rootCredits, rootClosed := DecodeTaskScopeTreeCreditV1(root.TreeCreditWord.Load())
	if rootClosed || rootCredits >= TaskScopeMaxDirectRecordsV1 {
		return ErrStructuredScopeResourceExhaustedV1
	}
	index := runtime.indexes[ownerOrdinal]
	if index == nil || index.OwnerGeneration != request.OwnerGeneration ||
		index.ReadyEpoch.Load() > math.MaxUint64-TaskScopeMaxDirectRecordsV1 {
		return ErrStructuredScopeResourceExhaustedV1
	}
	lifecycleState, _, _, lifecycleValid := DecodeActorLifecycleWordV1(
		request.ActorSlot.LifecycleWord.Load(),
	)
	resultState, waitState, _, completionValid := DecodeTaskCompletionWordV1(
		request.ActorSlot.CompletionWord.Load(),
	)
	if !lifecycleValid || lifecycleState != ActorLifecycleRunningV1 ||
		!completionValid || resultState != TaskResultEmptyV1 ||
		waitState != TaskWaitIdleV1 {
		return ErrStructuredScopeInvalidV1
	}
	membership := &runtime.memberships[request.TaskSlot]
	state, _, _, epoch, valid := DecodeTaskScopeMembershipControlV1(
		membership.Control.Load(),
	)
	if !valid || state != TaskScopeMembershipEmptyV1 ||
		!taskScopeMembershipPayloadZeroV1(membership) ||
		runtime.taskMeta[request.TaskSlot].linked ||
		!runtime.results[request.TaskSlot].zeroV1() ||
		taskCompletionBitSetV1(index, request.TaskSlot) {
		return fmt.Errorf("%w: task slot is not reusable", ErrStructuredScopeStaleV1)
	}
	if epoch == taskScopeMembershipEpochMaxV1 {
		retired, _ := EncodeTaskScopeMembershipControlV1(
			TaskScopeMembershipRetiredV1,
			0,
			0,
			epoch,
		)
		membership.Control.Store(retired)
		return ErrStructuredScopeResourceExhaustedV1
	}
	parentReceipt, err := runtime.acquireAdmissionLockedV1(
		request.ParentScope,
		request.OwnerGeneration,
		true,
	)
	if err != nil {
		return err
	}
	var rootReceipt TaskScopeAdmissionReceiptV1
	hasRootReceipt := rootRef != request.ParentScope
	if hasRootReceipt {
		rootReceipt, err = runtime.acquireAdmissionLockedV1(
			rootRef,
			request.OwnerGeneration,
			true,
		)
		if err != nil {
			_ = runtime.releaseAdmissionLockedV1(parentReceipt, true)
			return err
		}
	}
	nextEpoch := epoch + 1
	linking, _ := EncodeTaskScopeMembershipControlV1(
		TaskScopeMembershipLinkingV1,
		0,
		0,
		nextEpoch,
	)
	membership.Control.Store(linking)
	membership.TaskGeneration = request.TaskGeneration
	membership.ParentScopeRef = request.ParentScope
	membership.StructuredDepth = parent.Depth + 1
	membership.SpawnSequence = parent.IssueSequence + 1
	membership.TaskPayloadReserved = request.TaskPayloadReserved
	membership.TaskResultReserved = request.TaskResultReserved
	membership.TaskEntryDigest = request.TaskEntryDigest
	membership.ResultDescriptorDigest = request.ResultDescriptorDigest
	membership.TransferPlanDigest = request.TransferPlanDigest
	membership.TreeRootRef = rootRef
	runtime.appendTaskMembershipLockedV1(parent, request.TaskSlot, membership)
	parent.IssueSequence++
	parent.MemberTaskCount++
	parent.LiveTaskCount++
	parent.ResultReservationCount++
	parent.ChildPayloadReserved += request.TaskPayloadReserved
	parent.ChildResultReserved += request.TaskResultReserved
	root.TreeCreditWord.Store(rootCredits + 1)
	owner.LinkedTaskCount++
	mode := TaskScopeMembershipHandleLiveV1
	if request.AutoDrop {
		mode = TaskScopeMembershipAutoDropV1
	}
	flags := mode | TaskScopeMembershipResultReservationLiveV1
	live, _ := EncodeTaskScopeMembershipControlV1(
		TaskScopeMembershipLiveV1,
		flags,
		0,
		nextEpoch,
	)
	runtime.taskMeta[request.TaskSlot] = taskMembershipRuntimeV1{
		ownerOrdinal: ownerOrdinal,
		actorSlot:    request.ActorSlot,
		parent:       parentReceipt,
		root:         rootReceipt,
		hasRoot:      hasRootReceipt,
		linked:       true,
	}
	runtime.results[request.TaskSlot].initializeV1(request.TaskGeneration)
	membership.Control.Store(live)
	return nil
}

func (runtime *StructuredConcurrencyRuntimeV1) ConvertTaskHandleToAutoDropV1(
	taskSlot uint32,
	taskGeneration uint64,
) error {
	if runtime == nil {
		return ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	membership, state, flags, cause, epoch, err := runtime.authMembershipLockedV1(
		taskSlot,
		taskGeneration,
		TaskScopeMembershipLiveV1,
	)
	if err != nil {
		return err
	}
	if flags&TaskScopeMembershipHandleLiveV1 == 0 ||
		flags&TaskScopeMembershipAutoDropV1 != 0 {
		return ErrStructuredScopeStaleV1
	}
	flags &^= TaskScopeMembershipHandleLiveV1
	flags |= TaskScopeMembershipAutoDropV1
	updated, _ := EncodeTaskScopeMembershipControlV1(state, flags, cause, epoch)
	membership.Control.Store(updated)
	return nil
}

func (runtime *StructuredConcurrencyRuntimeV1) PublishTaskCancellationCauseV1(
	taskSlot uint32,
	taskGeneration uint64,
	cause uint8,
) error {
	if runtime == nil || cause == 0 || cause > 15 {
		return ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	membership, _, flags, oldCause, epoch, err := runtime.authMembershipLockedV1(
		taskSlot,
		taskGeneration,
		TaskScopeMembershipLiveV1,
	)
	if err != nil {
		return err
	}
	if oldCause != 0 || flags&TaskScopeMembershipCausePublishingV1 != 0 {
		return ErrStructuredScopeStaleV1
	}
	if err := runtime.preflightTaskWorkBitLockedV1(
		taskSlot,
		taskGeneration,
		taskWorkPublisherCauseV1,
	); err != nil {
		return err
	}
	leasedFlags := flags | TaskScopeMembershipCausePublishingV1
	leased, _ := EncodeTaskScopeMembershipControlV1(
		TaskScopeMembershipLiveV1,
		leasedFlags,
		cause,
		epoch,
	)
	membership.Control.Store(leased)
	if err := runtime.publishTaskWorkBitLockedV1(
		taskSlot,
		taskGeneration,
		taskWorkPublisherCauseV1,
	); err != nil {
		return err
	}
	published, _ := EncodeTaskScopeMembershipControlV1(
		TaskScopeMembershipLiveV1,
		flags,
		cause,
		epoch,
	)
	membership.Control.Store(published)
	return nil
}

func (runtime *StructuredConcurrencyRuntimeV1) UnlinkTaskV1(
	taskSlot uint32,
	taskGeneration uint64,
) error {
	if runtime == nil {
		return ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	membership, _, flags, cause, epoch, err := runtime.authMembershipLockedV1(
		taskSlot,
		taskGeneration,
		TaskScopeMembershipEventObservedV1,
	)
	if err != nil {
		return err
	}
	metadata := runtime.taskMeta[taskSlot]
	actorSlot := metadata.actorSlot
	if actorSlot == nil || actorSlot.Generation != taskGeneration {
		return ErrStructuredScopeStaleV1
	}
	lifecycleState, _, _, lifecycleValid := DecodeActorLifecycleWordV1(
		actorSlot.LifecycleWord.Load(),
	)
	if !lifecycleValid || lifecycleState != ActorLifecycleClosedV1 || flags != 0 ||
		!runtime.results[taskSlot].consumedAndDomainClosedV1(
			actorSlot.CompletionWord.Load(),
		) {
		return ErrStructuredScopeNotReadyV1
	}
	if !metadata.linked || taskBitForSlotLockedV1(runtime, metadata.ownerOrdinal, taskSlot) {
		return ErrStructuredScopeCorruptV1
	}
	if err := runtime.validateTaskReceiptsLockedV1(metadata); err != nil {
		return err
	}
	parent, _, _, err := runtime.authScopeLockedV1(
		membership.ParentScopeRef,
		metadata.parent.OwnerGeneration,
		TaskScopeOpenV1,
		TaskScopeCancelingV1,
		TaskScopeDrainingV1,
	)
	if err != nil || parent.MemberTaskCount == 0 {
		return ErrStructuredScopeCorruptV1
	}
	root, _, _, err := runtime.authScopeLockedV1(
		membership.TreeRootRef,
		metadata.parent.OwnerGeneration,
		TaskScopeOpenV1,
		TaskScopeCancelingV1,
		TaskScopeDrainingV1,
	)
	if err != nil {
		return ErrStructuredScopeCorruptV1
	}
	credits, treeClosed := DecodeTaskScopeTreeCreditV1(root.TreeCreditWord.Load())
	owner := &runtime.owners[metadata.ownerOrdinal]
	if credits == 0 || owner.LinkedTaskCount == 0 {
		return ErrStructuredScopeCorruptV1
	}
	unlinking, _ := EncodeTaskScopeMembershipControlV1(
		TaskScopeMembershipUnlinkingV1,
		0,
		cause,
		epoch,
	)
	membership.Control.Store(unlinking)
	runtime.unlinkTaskMembershipLockedV1(parent, taskSlot, membership)
	parent.MemberTaskCount--
	rootWord, _ := EncodeTaskScopeTreeCreditV1(credits-1, treeClosed)
	root.TreeCreditWord.Store(rootWord)
	owner.LinkedTaskCount--
	if metadata.hasRoot {
		if err := runtime.releaseAdmissionLockedV1(metadata.root, true); err != nil {
			return err
		}
	}
	if err := runtime.releaseAdmissionLockedV1(metadata.parent, true); err != nil {
		return err
	}
	*membership = TaskScopeMembershipV1{}
	empty, _ := EncodeTaskScopeMembershipControlV1(
		TaskScopeMembershipEmptyV1,
		0,
		0,
		epoch,
	)
	membership.Control.Store(empty)
	runtime.taskMeta[taskSlot] = taskMembershipRuntimeV1{}
	return nil
}

func (runtime *StructuredConcurrencyRuntimeV1) MembershipSnapshotV1(
	taskSlot uint32,
	taskGeneration uint64,
) (TaskScopeMembershipSnapshotV1, error) {
	if runtime == nil {
		return TaskScopeMembershipSnapshotV1{}, ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	membership, state, flags, cause, epoch, err := runtime.authMembershipLockedV1(
		taskSlot,
		taskGeneration,
		TaskScopeMembershipLiveV1,
		TaskScopeMembershipTerminalPublishingV1,
		TaskScopeMembershipEventReadyV1,
		TaskScopeMembershipEventConsumingV1,
		TaskScopeMembershipEventObservedV1,
	)
	if err != nil {
		return TaskScopeMembershipSnapshotV1{}, err
	}
	return TaskScopeMembershipSnapshotV1{
		TaskSlot:        taskSlot,
		TaskGeneration:  taskGeneration,
		State:           state,
		Flags:           flags,
		Cause:           cause,
		Epoch:           epoch,
		ParentScope:     membership.ParentScopeRef,
		TreeRoot:        membership.TreeRootRef,
		StructuredDepth: membership.StructuredDepth,
		CompletionEpoch: membership.CompletionEventEpoch,
	}, nil
}

func (runtime *StructuredConcurrencyRuntimeV1) authMembershipLockedV1(
	taskSlot uint32,
	taskGeneration uint64,
	allowed ...TaskScopeMembershipStateV1,
) (
	*TaskScopeMembershipV1,
	TaskScopeMembershipStateV1,
	TaskScopeMembershipFlagsV1,
	uint8,
	uint64,
	error,
) {
	if taskSlot >= uint32(len(runtime.memberships)) || taskGeneration == 0 {
		return nil, 0, 0, 0, 0, ErrStructuredScopeInvalidV1
	}
	membership := &runtime.memberships[taskSlot]
	metadata := runtime.taskMeta[taskSlot]
	actorSlot := metadata.actorSlot
	state, flags, cause, epoch, valid := DecodeTaskScopeMembershipControlV1(
		membership.Control.Load(),
	)
	if !valid || membership.TaskGeneration != taskGeneration ||
		!metadata.linked || actorSlot == nil ||
		actorSlot.Generation != taskGeneration ||
		ActorSlotKindV1(actorSlot.SlotFlags) != ActorSlotKindTaskV1 {
		return nil, 0, 0, 0, 0, ErrStructuredScopeStaleV1
	}
	for _, want := range allowed {
		if state == want {
			return membership, state, flags, cause, epoch, nil
		}
	}
	return nil, 0, 0, 0, 0, ErrStructuredScopeStaleV1
}

func taskScopeMembershipPayloadZeroV1(membership *TaskScopeMembershipV1) bool {
	return membership != nil && membership.TaskGeneration == 0 &&
		membership.ParentScopeRef == (ScopeRefV1{}) &&
		membership.PrevTaskSlotPlusOne == 0 && membership.NextTaskSlotPlusOne == 0 &&
		membership.StructuredDepth == 0 && membership.ReservedZero0 == 0 &&
		membership.SpawnSequence == 0 && membership.CompletionEventEpoch == 0 &&
		membership.TaskPayloadReserved == 0 && membership.TaskResultReserved == 0 &&
		membership.TaskEntryDigest == ([32]byte{}) &&
		membership.ResultDescriptorDigest == ([32]byte{}) &&
		membership.TransferPlanDigest == ([32]byte{}) &&
		membership.TreeRootRef == (ScopeRefV1{})
}

func (runtime *StructuredConcurrencyRuntimeV1) appendTaskMembershipLockedV1(
	parent *TaskScopeRowV1,
	taskSlot uint32,
	membership *TaskScopeMembershipV1,
) {
	plusOne := taskSlot + 1
	if parent.TaskTailSlotPlusOne == 0 {
		parent.TaskHeadSlotPlusOne = plusOne
		parent.TaskTailSlotPlusOne = plusOne
		return
	}
	tail := &runtime.memberships[parent.TaskTailSlotPlusOne-1]
	tail.NextTaskSlotPlusOne = plusOne
	membership.PrevTaskSlotPlusOne = parent.TaskTailSlotPlusOne
	parent.TaskTailSlotPlusOne = plusOne
}

func (runtime *StructuredConcurrencyRuntimeV1) unlinkTaskMembershipLockedV1(
	parent *TaskScopeRowV1,
	taskSlot uint32,
	membership *TaskScopeMembershipV1,
) {
	if membership.PrevTaskSlotPlusOne != 0 {
		previous := &runtime.memberships[membership.PrevTaskSlotPlusOne-1]
		previous.NextTaskSlotPlusOne = membership.NextTaskSlotPlusOne
	} else {
		parent.TaskHeadSlotPlusOne = membership.NextTaskSlotPlusOne
	}
	if membership.NextTaskSlotPlusOne != 0 {
		next := &runtime.memberships[membership.NextTaskSlotPlusOne-1]
		next.PrevTaskSlotPlusOne = membership.PrevTaskSlotPlusOne
	} else {
		parent.TaskTailSlotPlusOne = membership.PrevTaskSlotPlusOne
	}
	_ = taskSlot
}

func (runtime *StructuredConcurrencyRuntimeV1) validateTaskReceiptsLockedV1(
	metadata taskMembershipRuntimeV1,
) error {
	parent, ok := runtime.receipts[metadata.parent.Token]
	if !ok || parent.receipt != metadata.parent || !parent.assigned {
		return ErrStructuredScopeCorruptV1
	}
	if metadata.hasRoot {
		root, rootOK := runtime.receipts[metadata.root.Token]
		if !rootOK || root.receipt != metadata.root || !root.assigned {
			return ErrStructuredScopeCorruptV1
		}
	}
	return nil
}
