package actorsrt

import (
	"fmt"
	"math"
)

const (
	taskWorkPublisherTaskV1  = uint8(1)
	taskWorkPublisherCauseV1 = uint8(2)
)

type TaskScopeCompletionSnapshotV1 struct {
	OwnerOrdinal      uint32
	OwnerGeneration   uint64
	ReadyEpoch        uint64
	PendingEventCount uint32
	SetBitCount       uint32
	ScanWord          uint32
	ScanBit           uint32
}

func (runtime *StructuredConcurrencyRuntimeV1) PublishTaskTerminalWorkV1(
	taskSlot uint32,
	taskGeneration uint64,
) error {
	if runtime == nil {
		return ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	_, _, flags, cause, _, err := runtime.authMembershipLockedV1(
		taskSlot,
		taskGeneration,
		TaskScopeMembershipLiveV1,
	)
	if err != nil {
		return err
	}
	if flags&TaskScopeMembershipCausePublishingV1 != 0 {
		return ErrStructuredScopeNotReadyV1
	}
	if err := runtime.preflightTaskWorkBitLockedV1(
		taskSlot,
		taskGeneration,
		taskWorkPublisherTaskV1,
	); err != nil {
		return err
	}
	actorSlot := runtime.taskMeta[taskSlot].actorSlot
	if actorSlot == nil || actorSlot.Generation != taskGeneration {
		return ErrStructuredScopeStaleV1
	}
	oldLifecycle := actorSlot.LifecycleWord.Load()
	lifecycleState, lifecycleFlags, lifecycleGeneration, valid :=
		DecodeActorLifecycleWordV1(oldLifecycle)
	if !valid || lifecycleState != ActorLifecycleRunningV1 {
		return ErrStructuredScopeStaleV1
	}
	workerFlags := lifecycleFlags & uint16(actorLifecycleWorkerMaskV1)
	releasingFlags := workerFlags | uint16(actorLifecycleTerminalMaskV1)
	if cause != 0 {
		releasingFlags |= uint16(actorLifecycleCancelMaskV1)
	}
	releasing, encodeErr := EncodeActorLifecycleWordV1(
		ActorLifecycleTaskFinalizeReleasingV1,
		releasingFlags,
		lifecycleGeneration,
	)
	if encodeErr != nil {
		return ErrStructuredScopeCorruptV1
	}
	readyFlags := releasingFlags &^ uint16(actorLifecycleWorkerMaskV1)
	ready, encodeErr := EncodeActorLifecycleWordV1(
		ActorLifecycleTaskFinalizeReadyV1,
		readyFlags,
		lifecycleGeneration,
	)
	if encodeErr != nil {
		return ErrStructuredScopeCorruptV1
	}
	if err := runtime.publishTaskWorkBitLockedV1(
		taskSlot,
		taskGeneration,
		taskWorkPublisherTaskV1,
	); err != nil {
		return err
	}
	if !actorSlot.LifecycleWord.CompareAndSwap(oldLifecycle, releasing) ||
		!actorSlot.LifecycleWord.CompareAndSwap(releasing, ready) {
		return ErrStructuredScopeCorruptV1
	}
	return nil
}

func (runtime *StructuredConcurrencyRuntimeV1) preflightTaskWorkBitLockedV1(
	taskSlot uint32,
	taskGeneration uint64,
	role uint8,
) error {
	if taskSlot >= uint32(len(runtime.taskMeta)) || taskGeneration == 0 ||
		(role != taskWorkPublisherTaskV1 && role != taskWorkPublisherCauseV1) {
		return ErrStructuredScopeInvalidV1
	}
	metadata := runtime.taskMeta[taskSlot]
	if !metadata.linked || metadata.taskBitRole&role != 0 ||
		runtime.memberships[taskSlot].TaskGeneration != taskGeneration {
		return ErrStructuredScopeStaleV1
	}
	index := runtime.indexes[metadata.ownerOrdinal]
	if index == nil || index.OwnerGeneration == 0 {
		return ErrStructuredScopeCorruptV1
	}
	set := taskCompletionBitSetV1(index, taskSlot)
	if set != (metadata.taskBitRole != 0) {
		return ErrStructuredScopeCorruptV1
	}
	return nil
}

func (runtime *StructuredConcurrencyRuntimeV1) publishTaskWorkBitLockedV1(
	taskSlot uint32,
	taskGeneration uint64,
	role uint8,
) error {
	if err := runtime.preflightTaskWorkBitLockedV1(
		taskSlot,
		taskGeneration,
		role,
	); err != nil {
		return err
	}
	metadata := &runtime.taskMeta[taskSlot]
	index := runtime.indexes[metadata.ownerOrdinal]
	word, bit := taskCompletionWordBitV1(taskSlot)
	old := index.ReadyBits[word].Or(bit)
	if (old&bit != 0) != (metadata.taskBitRole != 0) {
		return ErrStructuredScopeCorruptV1
	}
	metadata.taskBitRole |= role
	return nil
}

func (runtime *StructuredConcurrencyRuntimeV1) publishTaskTerminalEventLockedV1(
	builder TaskTerminalBuilderV1,
) error {
	result, membership, state, flags, cause, epoch, err :=
		runtime.authTerminalBuilderLockedV1(builder)
	if err != nil {
		return err
	}
	if result.eventPublished || state != TaskScopeMembershipTerminalPublishingV1 {
		return ErrStructuredScopeStaleV1
	}
	metadata := runtime.taskMeta[builder.TaskSlot]
	index := runtime.indexes[metadata.ownerOrdinal]
	owner := &runtime.owners[metadata.ownerOrdinal]
	if index == nil || !taskCompletionBitSetV1(index, builder.TaskSlot) ||
		metadata.taskBitRole&taskWorkPublisherTaskV1 == 0 ||
		owner.PendingTaskEventCount.Load() == math.MaxUint32 {
		return ErrStructuredScopeCorruptV1
	}
	parent, _, _, err := runtime.authScopeLockedV1(
		membership.ParentScopeRef,
		metadata.parent.OwnerGeneration,
		TaskScopeOpenV1,
		TaskScopeCancelingV1,
		TaskScopeDrainingV1,
	)
	if err != nil {
		return err
	}
	readyEpoch := index.ReadyEpoch.Load()
	completionEpoch := parent.CompletionEpoch.Load()
	if readyEpoch == math.MaxUint64 || completionEpoch == math.MaxUint64 {
		return ErrStructuredScopeResourceExhaustedV1
	}
	newReadyEpoch := readyEpoch + 1
	newCompletionEpoch := completionEpoch + 1
	index.ReadyEpoch.Store(newReadyEpoch)
	parent.CompletionEpoch.Store(newCompletionEpoch)
	membership.CompletionEventEpoch = newReadyEpoch
	owner.PendingTaskEventCount.Add(1)
	eventReady, _ := EncodeTaskScopeMembershipControlV1(
		TaskScopeMembershipEventReadyV1,
		flags,
		cause,
		epoch,
	)
	membership.Control.Store(eventReady)
	result.eventPublished = true
	return nil
}

func (runtime *StructuredConcurrencyRuntimeV1) DrainTaskEventsV1(
	ownerOrdinal uint32,
	ownerGeneration uint64,
	limit uint32,
) (uint32, error) {
	if runtime == nil || limit == 0 || limit > TaskScopeEventQuantumV1 {
		return 0, ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	owner, _, err := runtime.authOwnerLockedV1(ownerOrdinal, ownerGeneration)
	if err != nil {
		return 0, err
	}
	index := runtime.indexes[ownerOrdinal]
	if index == nil || index.OwnerGeneration != ownerGeneration ||
		owner.CompletionScanWord >= 64 || owner.CompletionScanBit >= 64 {
		return 0, ErrStructuredScopeCorruptV1
	}
	start := owner.CompletionScanWord*64 + owner.CompletionScanBit
	processed := uint32(0)
	visitedSetBits := uint32(0)
	for offset := uint32(0); offset < TaskScopeMembershipV1CountV1; offset++ {
		taskSlot := (start + offset) % TaskScopeMembershipV1CountV1
		if !taskCompletionBitSetV1(index, taskSlot) {
			continue
		}
		visitedSetBits++
		next := (taskSlot + 1) % TaskScopeMembershipV1CountV1
		owner.CompletionScanWord = next / 64
		owner.CompletionScanBit = next % 64
		membership := &runtime.memberships[taskSlot]
		state, flags, cause, epoch, valid := DecodeTaskScopeMembershipControlV1(
			membership.Control.Load(),
		)
		if !valid || membership.TaskGeneration == 0 ||
			!runtime.taskMeta[taskSlot].linked {
			return processed, ErrStructuredScopeCorruptV1
		}
		if state != TaskScopeMembershipEventReadyV1 {
			if visitedSetBits == limit {
				break
			}
			continue
		}
		actorSlot := runtime.taskMeta[taskSlot].actorSlot
		if actorSlot == nil || actorSlot.Generation != membership.TaskGeneration {
			return processed, ErrStructuredScopeCorruptV1
		}
		resultState, _, _, resultValid := DecodeTaskCompletionWordV1(
			actorSlot.CompletionWord.Load(),
		)
		if !resultValid {
			return processed, ErrStructuredScopeCorruptV1
		}
		if resultState == TaskResultBuildingV1 {
			if visitedSetBits == limit {
				break
			}
			continue
		}
		if !taskResultAllowsEventConsumptionV1(resultState) {
			return processed, ErrStructuredScopeCorruptV1
		}
		consuming, _ := EncodeTaskScopeMembershipControlV1(
			TaskScopeMembershipEventConsumingV1,
			flags,
			cause,
			epoch,
		)
		membership.Control.Store(consuming)
		word, bit := taskCompletionWordBitV1(taskSlot)
		old := index.ReadyBits[word].And(^bit)
		if old&bit == 0 || owner.PendingTaskEventCount.Load() == 0 {
			return processed, ErrStructuredScopeCorruptV1
		}
		owner.PendingTaskEventCount.Add(^uint32(0))
		parent, _, _, parentErr := runtime.authScopeLockedV1(
			membership.ParentScopeRef,
			runtime.taskMeta[taskSlot].parent.OwnerGeneration,
			TaskScopeOpenV1,
			TaskScopeCancelingV1,
			TaskScopeDrainingV1,
		)
		if parentErr != nil || parent.LiveTaskCount == 0 ||
			parent.ChildPayloadReserved < membership.TaskPayloadReserved {
			return processed, ErrStructuredScopeCorruptV1
		}
		parent.LiveTaskCount--
		parent.ChildPayloadReserved -= membership.TaskPayloadReserved
		membership.TaskPayloadReserved = 0
		observed, _ := EncodeTaskScopeMembershipControlV1(
			TaskScopeMembershipEventObservedV1,
			flags,
			cause,
			epoch,
		)
		membership.Control.Store(observed)
		processed++
		if processed == limit || visitedSetBits == TaskScopeEventQuantumV1 {
			break
		}
	}
	return processed, nil
}

func taskResultAllowsEventConsumptionV1(state TaskResultStateV1) bool {
	switch state {
	case TaskResultReadyV1,
		TaskResultTransferPreparingV1,
		TaskResultJoinClaimedV1,
		TaskResultDropClaimedV1,
		TaskResultConsumedV1:
		return true
	default:
		return false
	}
}

func (runtime *StructuredConcurrencyRuntimeV1) CompletionSnapshotV1(
	ownerOrdinal uint32,
	ownerGeneration uint64,
) (TaskScopeCompletionSnapshotV1, error) {
	if runtime == nil {
		return TaskScopeCompletionSnapshotV1{}, ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	owner, _, err := runtime.authOwnerLockedV1(ownerOrdinal, ownerGeneration)
	if err != nil {
		return TaskScopeCompletionSnapshotV1{}, err
	}
	index := runtime.indexes[ownerOrdinal]
	if index == nil {
		return TaskScopeCompletionSnapshotV1{}, ErrStructuredScopeCorruptV1
	}
	var count uint32
	for word := range index.ReadyBits {
		value := index.ReadyBits[word].Load()
		for value != 0 {
			value &= value - 1
			count++
		}
	}
	return TaskScopeCompletionSnapshotV1{
		OwnerOrdinal:      ownerOrdinal,
		OwnerGeneration:   ownerGeneration,
		ReadyEpoch:        index.ReadyEpoch.Load(),
		PendingEventCount: owner.PendingTaskEventCount.Load(),
		SetBitCount:       count,
		ScanWord:          owner.CompletionScanWord,
		ScanBit:           owner.CompletionScanBit,
	}, nil
}

func taskCompletionWordBitV1(taskSlot uint32) (uint32, uint64) {
	return taskSlot / 64, uint64(1) << (taskSlot % 64)
}

func taskCompletionBitSetV1(index *TaskCompletionIndexV1, taskSlot uint32) bool {
	if index == nil || taskSlot >= TaskScopeMembershipV1CountV1 {
		return false
	}
	word, bit := taskCompletionWordBitV1(taskSlot)
	return index.ReadyBits[word].Load()&bit != 0
}

func taskBitForSlotLockedV1(
	runtime *StructuredConcurrencyRuntimeV1,
	ownerOrdinal uint32,
	taskSlot uint32,
) bool {
	return taskCompletionBitSetV1(runtime.indexes[ownerOrdinal], taskSlot)
}

func (runtime *StructuredConcurrencyRuntimeV1) validateCompletionConservationLockedV1(
	ownerOrdinal uint32,
) error {
	owner := &runtime.owners[ownerOrdinal]
	index := runtime.indexes[ownerOrdinal]
	if index == nil {
		return ErrStructuredScopeCorruptV1
	}
	var pending uint32
	for taskSlot := uint32(0); taskSlot < TaskScopeMembershipV1CountV1; taskSlot++ {
		if runtime.taskMeta[taskSlot].ownerOrdinal != ownerOrdinal ||
			!runtime.taskMeta[taskSlot].linked {
			continue
		}
		state, _, _, _, valid := DecodeTaskScopeMembershipControlV1(
			runtime.memberships[taskSlot].Control.Load(),
		)
		if !valid {
			return ErrStructuredScopeCorruptV1
		}
		if state == TaskScopeMembershipEventReadyV1 ||
			state == TaskScopeMembershipEventConsumingV1 {
			if !taskCompletionBitSetV1(index, taskSlot) {
				return fmt.Errorf("%w: pending event without bit", ErrStructuredScopeCorruptV1)
			}
			pending++
		}
	}
	if pending != owner.PendingTaskEventCount.Load() {
		return fmt.Errorf("%w: pending event count", ErrStructuredScopeCorruptV1)
	}
	return nil
}
