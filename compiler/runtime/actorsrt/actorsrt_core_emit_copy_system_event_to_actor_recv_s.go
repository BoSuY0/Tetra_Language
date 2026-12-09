package actorsrt

import (
	"fmt"
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/runtime/runtimeabi"
)

func emitCopySystemEventToActorRecvScratch(e *x64.Emitter, eventStackDisp int32) {
	// rdx must contain the receiving actor pointer. Slots mirror
	// actor.system_recv_raw after the status returned by begin().
	e.MovRdiRdx()
	e.MovMem32RdiDispImm32(
		actorSystemRecvScratchStatusOff,
		actorSystemRecvStatusMessage,
	)
	e.MovMem32RdiDispImm32(actorSystemRecvScratchCountOff, 7)
	emitStoreSystemEventU32FieldToScratch(e, eventStackDisp, systemEventKindOff, 0)
	emitStoreSystemEventU64FieldToScratch(e, eventStackDisp, systemEventSubjectOff, 1)
	emitStoreSystemEventU64FieldToScratch(
		e,
		eventStackDisp,
		systemEventMonitorRefOff,
		2,
	)
	emitStoreSystemEventU64FieldToScratch(e, eventStackDisp, systemEventNodeIDOff, 3)
	emitStoreSystemEventU64FieldToScratch(e, eventStackDisp, systemEventNodeEpochOff, 4)
	emitStoreSystemEventU32FieldToScratch(
		e,
		eventStackDisp,
		systemEventReasonKindOff,
		5,
	)
	emitStoreSystemEventU32FieldToScratch(
		e,
		eventStackDisp,
		systemEventReasonCodeOff,
		6,
	)
}

func emitRecvSystemBegin(e *x64.Emitter, callPatches *[]callPatch) error {
	if callPatches == nil {
		return fmt.Errorf("missing callPatches")
	}
	e.PushRdi() // mode
	e.PushRsi() // absolute deadline for mode 2

	loopStart := len(e.Buf)
	at := e.CallRel32()
	*callPatches = append(
		*callPatches,
		callPatch{at: at, name: "__tetra_actor_net_pump"},
	)
	actorPtrInRax(e)
	e.MovRdxRax()

	e.MovRdiRdx()
	e.MovRaxFromRdiDisp(actorSystemMailboxHeadOff)
	e.TestRaxRax()
	haveEventAt := e.JnzRel32()

	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedRuntimeClosingOff)
	e.TestEaxEax()
	notClosingAt := e.JzRel32()
	e.MovRdiRdx()
	emitClearActorSystemRecvScratchInRdi(e, actorSystemRecvStatusRuntimeClosed)
	e.MovMem32RdiDispImm32(actorWaitKindOff, actorWaitKindNone)
	e.AddRspImm32(16)
	e.MovEaxImm32(actorSystemRecvStatusRuntimeClosed)
	e.Ret()
	notClosingTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notClosingAt, notClosingTo); err != nil {
		return err
	}

	if err := emitCurrentTaskGroupCanceledCheck(e, func() {
		e.MovRdiRdx()
		emitClearActorSystemRecvScratchInRdi(e, actorSystemRecvStatusCanceled)
		e.MovMem32RdiDispImm32(actorWaitKindOff, actorWaitKindNone)
		e.AddRspImm32(16)
		e.MovEaxImm32(actorSystemRecvStatusCanceled)
		e.Ret()
	}); err != nil {
		return err
	}

	e.MovEaxFromRspDisp(8)
	e.CmpEaxImm32(1)
	pollEmptyAt := e.JzRel32()
	e.CmpEaxImm32(2)
	timedAt := e.JzRel32()
	e.CmpEaxImm32(0)
	blockingAt := e.JzRel32()

	e.MovRdiRdx()
	emitClearActorSystemRecvScratchInRdi(e, actorSystemRecvStatusInvalidState)
	e.AddRspImm32(16)
	e.MovEaxImm32(actorSystemRecvStatusInvalidState)
	e.Ret()

	pollEmptyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, pollEmptyAt, pollEmptyTo); err != nil {
		return err
	}
	e.MovRdiRdx()
	emitClearActorSystemRecvScratchInRdi(e, actorSystemRecvStatusEmpty)
	e.AddRspImm32(16)
	e.MovEaxImm32(actorSystemRecvStatusEmpty)
	e.Ret()

	timedTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, timedAt, timedTo); err != nil {
		return err
	}
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedTimeMsOff)
	e.MovEcxFromRspDisp(0)
	e.CmpEaxEcx()
	timeoutAt := e.JaeRel32()
	e.MovR13Rcx()
	setCurrentActorWakeAtFromR13(e)
	e.MovRdiRdx()
	e.MovMem32RdiDispImm32(actorWaitKindOff, actorWaitKindSystem)
	e.MovMem32RdiDispImm32(actorStatusOff, statusBlocked)
	at = e.CallRel32()
	*callPatches = append(*callPatches, callPatch{at: at, name: "__tetra_actor_yield"})
	timedLoopAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, timedLoopAt, loopStart); err != nil {
		return err
	}

	timeoutTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, timeoutAt, timeoutTo); err != nil {
		return err
	}
	e.MovRdiRdx()
	emitClearActorSystemRecvScratchInRdi(e, actorSystemRecvStatusTimeout)
	e.MovMem32RdiDispImm32(actorWaitKindOff, actorWaitKindNone)
	e.AddRspImm32(16)
	e.MovEaxImm32(actorSystemRecvStatusTimeout)
	e.Ret()

	blockingTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, blockingAt, blockingTo); err != nil {
		return err
	}
	clearCurrentActorWakeAt(e)
	e.MovRdiRdx()
	e.MovMem32RdiDispImm32(actorWaitKindOff, actorWaitKindSystem)
	e.MovMem32RdiDispImm32(actorStatusOff, statusBlocked)
	at = e.CallRel32()
	*callPatches = append(*callPatches, callPatch{at: at, name: "__tetra_actor_yield"})
	blockingLoopAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, blockingLoopAt, loopStart); err != nil {
		return err
	}

	haveEventTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, haveEventAt, haveEventTo); err != nil {
		return err
	}
	e.PushRax()
	emitCopySystemEventToActorRecvScratch(e, 0)

	e.MovRaxFromRspDisp(0)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(systemEventNextOff)
	e.MovRcxRax()

	e.MovRdiRdx()
	e.MovRaxRcx()
	e.MovMem64RdiDispRax(actorSystemMailboxHeadOff)
	e.TestRaxRax()
	keepTailAt := e.JnzRel32()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(actorSystemMailboxTailOff)
	keepTailTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, keepTailAt, keepTailTo); err != nil {
		return err
	}
	emitDecrementSystemMailboxCount(e)
	emitAccountSystemMailboxDequeueInRdi(e)
	e.MovMem32RdiDispImm32(actorWaitKindOff, actorWaitKindNone)
	emitRecycleSystemEventNodeFromRspDisp(e, 0)
	e.AddRspImm32(24)
	e.MovEaxImm32(actorSystemRecvStatusMessage)
	e.Ret()
	return nil
}

func emitRecvSystemSlot(e *x64.Emitter) error {
	e.MovRaxRdi()
	e.CmpRaxImm32(runtimeabi.ActorSystemSubjectHighSlot)
	subjectHighAt := e.JzRel32()
	outOfRangeAt := e.JaRel32()
	e.ShlRaxImm8(3)
	e.AddRaxImm32(actorSystemRecvScratch0Off)
	e.PushRax()
	actorPtrInRax(e)
	e.PopRdx()
	e.AddRaxRdx()
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.Ret()

	if err := x64.PatchRel32(e.Buf, subjectHighAt, len(e.Buf)); err != nil {
		return err
	}
	actorPtrInRax(e)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(actorSystemRecvScratch0Off + 8 + 4)
	e.Ret()

	outOfRangeTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, outOfRangeAt, outOfRangeTo); err != nil {
		return err
	}
	e.XorEaxEax()
	e.Ret()
	return nil
}

func emitRecvSystemCount(e *x64.Emitter) error {
	actorPtrInRax(e)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(actorSystemRecvScratchCountOff)
	e.Ret()
	return nil
}

func emitSelf(e *x64.Emitter) error {
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedCurrentIdxOff)
	e.PushRax()
	actorPtrFromEaxToRdi(e)
	e.PopRax()
	emitLocalActorRefReturnFromSlotInEaxActorPtrInRdi(e)
	e.Ret()
	return nil
}

func emitRememberMessageSenderHigh(e *x64.Emitter) {
	e.PushRdi() // message, with the receiving actor in rdx
	e.MovEaxFromRdiDisp(msgSenderHighOff)
	e.MovRdiRdx()
	e.MovMem32RdiDispEax(actorLastSenderHighOff)
	e.PopRdi()
}

func emitSender(e *x64.Emitter) error {
	actorPtrInRax(e)
	e.MovRdiRax()
	e.MovEdxFromRdiDisp(actorLastSenderHighOff)
	e.TestEdxEdx()
	localAt := e.JzRel32()
	e.MovEaxFromRdiDisp(actorLastSenderOff)
	e.Ret()
	if err := x64.PatchRel32(e.Buf, localAt, len(e.Buf)); err != nil {
		return err
	}
	e.MovEaxFromRdiDisp(actorLastSenderOff)
	e.TestEaxEax()
	validAt := e.JgeRel32()
	e.MovEaxImm32(0xffffffff)
	e.Ret()
	if err := x64.PatchRel32(e.Buf, validAt, len(e.Buf)); err != nil {
		return err
	}
	e.PushRax()
	actorPtrFromEaxToRdi(e)
	e.PopRax()
	emitLocalActorRefReturnFromSlotInEaxActorPtrInRdi(e)
	e.Ret()
	return nil
}

func emitActorStatus(e *x64.Emitter) error {
	invalidAts, err := emitDecodeLocalActorRefInRdiRsiToEcx(e)
	if err != nil {
		return err
	}
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusStarting)
	notStartingAt := e.JnzRel32()
	e.MovEaxImm32(actorLifecycleStatusStarting)
	e.Ret()
	notStartingTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notStartingAt, notStartingTo); err != nil {
		return err
	}

	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusFree)
	notFreeAt := e.JnzRel32()
	e.MovEaxImm32(actorLifecycleStatusDead)
	e.Ret()
	notFreeTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notFreeAt, notFreeTo); err != nil {
		return err
	}

	e.CmpEaxImm32(statusDone)
	skipCanceledForDoneAt := e.JzRel32()
	e.CmpEaxImm32(statusReclaimable)
	skipCanceledForReclaimableAt := e.JzRel32()
	e.CmpEaxImm32(statusStopping)
	skipCanceledForStoppingAt := e.JzRel32()
	e.PushRdi()
	e.MovEaxFromRdiDisp(actorTaskGroupOff)
	e.TestEaxEax()
	noGroupAt := e.JzRel32()
	e.MovEdiEax()
	groupStatePtrFromEdi(e)
	e.MovEaxFromRdiDisp(0)
	e.CmpEaxImm32(taskGroupCanceled)
	notCanceledAt := e.JnzRel32()
	e.PopRdi()
	e.MovEaxImm32(actorLifecycleStatusCanceled)
	e.Ret()

	restoreActorPtrTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, noGroupAt, restoreActorPtrTo); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, notCanceledAt, restoreActorPtrTo); err != nil {
		return err
	}
	e.PopRdi()
	skipCanceledTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, skipCanceledForDoneAt, skipCanceledTo); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, skipCanceledForReclaimableAt, skipCanceledTo); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, skipCanceledForStoppingAt, skipCanceledTo); err != nil {
		return err
	}

	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusReady)
	notReadyAt := e.JnzRel32()
	e.MovEaxImm32(actorLifecycleStatusReady)
	e.Ret()
	notReadyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notReadyAt, notReadyTo); err != nil {
		return err
	}

	e.CmpEaxImm32(statusRunning)
	notRunningAt := e.JnzRel32()
	e.MovEaxImm32(actorLifecycleStatusRunning)
	e.Ret()
	notRunningTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notRunningAt, notRunningTo); err != nil {
		return err
	}

	e.CmpEaxImm32(statusBlocked)
	notBlockedAt := e.JnzRel32()
	e.MovEaxImm32(actorLifecycleStatusBlocked)
	e.Ret()
	notBlockedTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notBlockedAt, notBlockedTo); err != nil {
		return err
	}

	e.CmpEaxImm32(statusStopping)
	notStoppingAt := e.JnzRel32()
	e.MovEaxImm32(actorLifecycleStatusStopping)
	e.Ret()
	notStoppingTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notStoppingAt, notStoppingTo); err != nil {
		return err
	}

	e.CmpEaxImm32(statusDone)
	doneAt := e.JzRel32()
	e.CmpEaxImm32(statusReclaimable)
	reclaimableAt := e.JzRel32()
	notDoneAt := e.JmpRel32()
	terminalTo := len(e.Buf)
	for _, at := range []int{doneAt, reclaimableAt} {
		if err := x64.PatchRel32(e.Buf, at, terminalTo); err != nil {
			return err
		}
	}
	e.MovEaxFromRdiDisp(actorExitCodeOff)
	e.TestEaxEax()
	errorExitAt := e.JnzRel32()
	e.MovEaxImm32(actorLifecycleStatusExitedNormal)
	e.Ret()
	errorExitTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, errorExitAt, errorExitTo); err != nil {
		return err
	}
	e.MovEaxImm32(actorLifecycleStatusExitedError)
	e.Ret()
	notDoneTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notDoneAt, notDoneTo); err != nil {
		return err
	}

	e.CmpEaxImm32(statusSleeping)
	notSleepingAt := e.JnzRel32()
	e.MovEaxImm32(actorLifecycleStatusSleeping)
	e.Ret()
	notSleepingTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notSleepingAt, notSleepingTo); err != nil {
		return err
	}

	e.CmpEaxImm32(statusWaiting)
	notWaitingAt := e.JnzRel32()
	e.MovEaxImm32(actorLifecycleStatusWaiting)
	e.Ret()
	notWaitingTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notWaitingAt, notWaitingTo); err != nil {
		return err
	}

	e.MovEaxImm32(actorLifecycleStatusDead)
	e.Ret()
	return patchInvalidActorHandleReturns(e, invalidAts)
}

func emitActorStatusRaw(e *x64.Emitter) error {
	invalidAts, staleAts, err := emitDecodeLocalActorRefInRdiRsiToEcxClassified(e)
	if err != nil {
		return err
	}
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusStarting)
	notStartingAt := e.JnzRel32()
	emitActorStatusRawReturn(e, actorLifecycleStatusStarting, 0)
	notStartingTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notStartingAt, notStartingTo); err != nil {
		return err
	}

	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusFree)
	notFreeAt := e.JnzRel32()
	emitActorStatusRawReturn(e, actorLifecycleStatusDead, 0)
	notFreeTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notFreeAt, notFreeTo); err != nil {
		return err
	}

	e.CmpEaxImm32(statusDone)
	skipCanceledForDoneAt := e.JzRel32()
	e.CmpEaxImm32(statusReclaimable)
	skipCanceledForReclaimableAt := e.JzRel32()
	e.CmpEaxImm32(statusStopping)
	skipCanceledForStoppingAt := e.JzRel32()
	e.PushRdi()
	e.MovEaxFromRdiDisp(actorTaskGroupOff)
	e.TestEaxEax()
	noGroupAt := e.JzRel32()
	e.MovEdiEax()
	groupStatePtrFromEdi(e)
	e.MovEaxFromRdiDisp(0)
	e.CmpEaxImm32(taskGroupCanceled)
	notCanceledAt := e.JnzRel32()
	e.PopRdi()
	emitActorStatusRawReturn(e, actorLifecycleStatusCanceled, 0)

	restoreActorPtrTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, noGroupAt, restoreActorPtrTo); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, notCanceledAt, restoreActorPtrTo); err != nil {
		return err
	}
	e.PopRdi()
	skipCanceledTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, skipCanceledForDoneAt, skipCanceledTo); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, skipCanceledForReclaimableAt, skipCanceledTo); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, skipCanceledForStoppingAt, skipCanceledTo); err != nil {
		return err
	}

	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusReady)
	notReadyAt := e.JnzRel32()
	emitActorStatusRawReturn(e, actorLifecycleStatusReady, 0)
	notReadyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notReadyAt, notReadyTo); err != nil {
		return err
	}

	e.CmpEaxImm32(statusRunning)
	notRunningAt := e.JnzRel32()
	emitActorStatusRawReturn(e, actorLifecycleStatusRunning, 0)
	notRunningTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notRunningAt, notRunningTo); err != nil {
		return err
	}

	e.CmpEaxImm32(statusBlocked)
	notBlockedAt := e.JnzRel32()
	emitActorStatusRawReturn(e, actorLifecycleStatusBlocked, 0)
	notBlockedTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notBlockedAt, notBlockedTo); err != nil {
		return err
	}

	e.CmpEaxImm32(statusStopping)
	notStoppingAt := e.JnzRel32()
	emitActorStatusRawReturn(e, actorLifecycleStatusStopping, 0)
	notStoppingTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notStoppingAt, notStoppingTo); err != nil {
		return err
	}

	e.CmpEaxImm32(statusDone)
	doneAt := e.JzRel32()
	e.CmpEaxImm32(statusReclaimable)
	reclaimableAt := e.JzRel32()
	notDoneAt := e.JmpRel32()
	terminalTo := len(e.Buf)
	for _, at := range []int{doneAt, reclaimableAt} {
		if err := x64.PatchRel32(e.Buf, at, terminalTo); err != nil {
			return err
		}
	}
	e.MovEaxFromRdiDisp(actorExitCodeOff)
	e.TestEaxEax()
	errorExitAt := e.JnzRel32()
	emitActorStatusRawReturn(e, actorLifecycleStatusExitedNormal, 0)
	errorExitTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, errorExitAt, errorExitTo); err != nil {
		return err
	}
	emitActorStatusRawReturn(e, actorLifecycleStatusExitedError, 0)
	notDoneTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notDoneAt, notDoneTo); err != nil {
		return err
	}

	e.CmpEaxImm32(statusSleeping)
	notSleepingAt := e.JnzRel32()
	emitActorStatusRawReturn(e, actorLifecycleStatusSleeping, 0)
	notSleepingTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notSleepingAt, notSleepingTo); err != nil {
		return err
	}

	e.CmpEaxImm32(statusWaiting)
	notWaitingAt := e.JnzRel32()
	emitActorStatusRawReturn(e, actorLifecycleStatusWaiting, 0)
	notWaitingTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notWaitingAt, notWaitingTo); err != nil {
		return err
	}

	e.MovEdxImm32(0)
	e.Ret()
	if err := patchActorStatusRawResultReturns(e, invalidAts, 0xFFFFFFFD); err != nil {
		return err
	}
	return patchActorStatusRawResultReturns(e, staleAts, 0xFFFFFFFB)
}

func emitActorWait(e *x64.Emitter, callPatches *[]callPatch) error {
	if callPatches == nil {
		return fmt.Errorf("missing callPatches")
	}
	invalidAts, staleAts, err := emitDecodeLocalActorRefInRdiRsiToEcxClassified(e)
	if err != nil {
		return err
	}
	e.MovEaxEcx()
	e.MovRcxRax()
	e.MovR12Rcx()

	loop := len(e.Buf)
	actorPtrFromR12ToRdi(e)
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusDone)
	doneAt := e.JzRel32()
	e.CmpEaxImm32(statusReclaimable)
	reclaimableAt := e.JzRel32()

	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedCurrentIdxOff)
	actorWaitTargetPtrFromEaxToRdi(e)
	e.MovEaxR12d()
	e.MovMem32RdiDispEax(0)

	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedCurrentIdxOff)
	actorWakeAtPtrFromEaxToRdi(e)
	e.XorEaxEax()
	e.MovMem32RdiDispEax(0)

	actorPtrInRax(e)
	e.MovRdiRax()
	e.MovMem32RdiDispImm32(actorStatusOff, statusWaiting)
	at := e.CallRel32()
	*callPatches = append(*callPatches, callPatch{at: at, name: "__tetra_actor_yield"})
	backAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, backAt, loop); err != nil {
		return err
	}

	doneTo := len(e.Buf)
	for _, at := range []int{doneAt, reclaimableAt} {
		if err := x64.PatchRel32(e.Buf, at, doneTo); err != nil {
			return err
		}
	}
	e.MovMem32RdiDispImm32(actorStatusOff, statusReclaimable)
	emitActorWaitDoneResultReturn(e)
	if err := patchInvalidActorWaitResultReturns(e, invalidAts); err != nil {
		return err
	}
	return patchStaleActorWaitResultReturns(e, staleAts)
}

func emitActorWaitUntil(e *x64.Emitter, callPatches *[]callPatch) error {
	if callPatches == nil {
		return fmt.Errorf("missing callPatches")
	}
	if err := clampEdxNonNegativeIntoR13(e); err != nil {
		return err
	}
	invalidAts, staleAts, err := emitDecodeLocalActorRefInRdiRsiToEcxClassified(e)
	if err != nil {
		return err
	}
	e.MovEaxEcx()
	e.MovRcxRax()
	e.MovR12Rcx()

	loop := len(e.Buf)
	actorPtrFromR12ToRdi(e)
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusDone)
	doneAt := e.JzRel32()
	e.CmpEaxImm32(statusReclaimable)
	reclaimableAt := e.JzRel32()
	e.MovEdxEax()
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedTimeMsOff)
	e.MovEcxR13d()
	e.CmpEaxEcx()
	timeoutAt := e.JaeRel32()

	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedCurrentIdxOff)
	actorWaitTargetPtrFromEaxToRdi(e)
	e.MovEaxR12d()
	e.MovMem32RdiDispEax(0)

	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedCurrentIdxOff)
	actorWakeAtPtrFromEaxToRdi(e)
	e.MovEaxR13d()
	e.MovMem32RdiDispEax(0)

	actorPtrInRax(e)
	e.MovRdiRax()
	e.MovMem32RdiDispImm32(actorStatusOff, statusWaiting)
	at := e.CallRel32()
	*callPatches = append(*callPatches, callPatch{at: at, name: "__tetra_actor_yield"})
	backAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, backAt, loop); err != nil {
		return err
	}

	timeoutTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, timeoutAt, timeoutTo); err != nil {
		return err
	}
	e.XorEaxEax()
	e.Ret()

	doneTo := len(e.Buf)
	for _, at := range []int{doneAt, reclaimableAt} {
		if err := x64.PatchRel32(e.Buf, at, doneTo); err != nil {
			return err
		}
	}
	e.MovMem32RdiDispImm32(actorStatusOff, statusReclaimable)
	emitActorWaitDoneResultReturn(e)
	if err := patchInvalidActorWaitResultReturns(e, invalidAts); err != nil {
		return err
	}
	return patchStaleActorWaitResultReturns(e, staleAts)
}

func emitActorStop(e *x64.Emitter) error {
	e.MovR8dEdx()
	invalidAts, err := emitDecodeLocalActorRefInRdiRsiToEcx(e)
	if err != nil {
		return err
	}
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusStopping)
	stoppingAt := e.JzRel32()
	e.CmpEaxImm32(statusDone)
	doneAt := e.JzRel32()
	e.CmpEaxImm32(statusReclaimable)
	reclaimedAt := e.JzRel32()
	e.MovMem32RdiDispR8d(actorExitCodeOff)
	e.MovMem32RdiDispImm32(actorStatusOff, statusStopping)
	emitLinuxActorPublishSlot(e)
	for _, branch := range []int{stoppingAt, doneAt, reclaimedAt} {
		if err := x64.PatchRel32(e.Buf, branch, len(e.Buf)); err != nil {
			return err
		}
	}
	e.XorEaxEax()
	e.Ret()
	return patchInvalidActorHandleReturns(e, invalidAts)
}

func emitActorExitReason(e *x64.Emitter) error {
	invalidAts, err := emitDecodeLocalActorRefInRdiRsiToEcx(e)
	if err != nil {
		return err
	}
	e.MovEaxFromRdiDisp(actorExitCodeOff)
	e.Ret()
	return patchInvalidActorHandleReturns(e, invalidAts)
}

func emitActorReap(e *x64.Emitter) error {
	invalidAts, err := emitDecodeLocalActorRefInRdiRsiToEcx(e)
	if err != nil {
		return err
	}
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusReclaimable)
	reapedAt := e.JzRel32()
	e.CmpEaxImm32(statusDone)
	invalidAts = append(invalidAts, e.JnzRel32())
	e.MovEaxFromRdiDisp(actorExecutingOff)
	e.TestEaxEax()
	invalidAts = append(invalidAts, e.JnzRel32())
	e.MovEaxFromRdiDisp(actorTaskCountOff)
	e.TestEaxEax()
	invalidAts = append(invalidAts, e.JnzRel32())
	e.MovRaxFromRdiDisp(actorFutureFrameOff)
	e.TestRaxRax()
	invalidAts = append(invalidAts, e.JnzRel32())
	e.MovMem32RdiDispImm32(actorStatusOff, statusReclaimable)
	if err := x64.PatchRel32(e.Buf, reapedAt, len(e.Buf)); err != nil {
		return err
	}
	e.XorEaxEax()
	e.Ret()
	return patchInvalidActorHandleReturns(e, invalidAts)
}

func emitActorLink(e *x64.Emitter, nativePolicy bool, patches *[]callPatch) error {
	var invalidAts []int

	if nativePolicy {
		e.MovEaxEsi()
		e.CmpEaxImm32(actorRefLocalHighSlot)
		remoteAt := e.JnzRel32()
		emitLinuxActorSchedulerCall(e, actorLinkLocal, 2, patches)
		e.Ret()
		if err := x64.PatchRel32(e.Buf, remoteAt, len(e.Buf)); err != nil {
			return err
		}
	}

	e.MovEaxEsi()
	e.CmpEaxImm32(actorRefLocalHighSlot)
	localAt := e.JzRel32()

	e.MovR8Rdi()
	e.PushRsi()
	e.PopR10()
	remoteInvalidAts, err := emitDecodeRemoteActorRefInRdiRsiToLegacyHandleInEdi(e)
	if err != nil {
		return err
	}
	invalidAts = append(invalidAts, remoteInvalidAts...)
	actorPtrInRax(e)
	e.MovRdiRax()
	e.MovRdxR8()
	e.PushR10()
	e.PopR9()
	emitAddLinkRefToActorPtrInRdiRefLowInEdxHighInR9d(e)
	e.Ret()

	localTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, localAt, localTo); err != nil {
		return err
	}
	localInvalidAts, err := emitDecodeLocalActorRefInRdiRsiToEcx(e)
	if err != nil {
		return err
	}
	invalidAts = append(invalidAts, localInvalidAts...)

	e.PushRdi()
	e.MovEaxEcx()
	e.Emit(0xC1, 0xE0, 0x10) // shl eax, 16
	e.MovEdxFromRdiDisp(actorGenerationOff)
	emitOrEaxEdx(e)
	e.MovEdxEax()
	e.MovR8dEdx()
	e.PopRdi()

	e.PushRdi()
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedCurrentIdxOff)
	e.PushRax()
	actorPtrFromEaxToRdi(e)
	e.MovEcxFromRdiDisp(actorGenerationOff)
	e.PopRax()
	e.Emit(0xC1, 0xE0, 0x10) // shl eax, 16
	emitOrEaxEcx(e)
	e.MovEdxEax()
	e.PopRdi()

	e.MovR9dImm32(actorRefLocalHighSlot)
	emitAddLinkRefToActorPtrInRdiRefLowInEdxHighInR9d(e)
	e.TestEaxEax()
	firstAddFailedAt := e.JnzRel32()

	actorPtrInRax(e)
	e.MovRdiRax()
	e.MovRdxR8()
	e.MovR9dImm32(actorRefLocalHighSlot)
	emitAddLinkRefToActorPtrInRdiRefLowInEdxHighInR9d(e)
	e.Ret()

	firstAddFailedTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, firstAddFailedAt, firstAddFailedTo); err != nil {
		return err
	}
	e.Ret()
	return patchInvalidActorHandleReturns(e, invalidAts)
}

func emitActorUnlink(e *x64.Emitter) error {
	var invalidAts []int

	e.MovEaxEsi()
	e.CmpEaxImm32(actorRefLocalHighSlot)
	localAt := e.JzRel32()

	e.MovR8Rdi()
	e.PushRsi()
	e.PopR10()
	remoteInvalidAts, err := emitDecodeRemoteActorRefInRdiRsiToLegacyHandleInEdi(e)
	if err != nil {
		return err
	}
	invalidAts = append(invalidAts, remoteInvalidAts...)
	actorPtrInRax(e)
	e.MovRdiRax()
	e.MovRdxR8()
	e.PushR10()
	e.PopR9()
	emitRemoveLinkRefFromActorPtrInRdiRefLowInEdxHighInR9d(e)
	e.Ret()

	localTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, localAt, localTo); err != nil {
		return err
	}
	localInvalidAts, err := emitDecodeLocalActorRefInRdiRsiToEcx(e)
	if err != nil {
		return err
	}
	invalidAts = append(invalidAts, localInvalidAts...)

	e.PushRdi()
	e.MovEaxEcx()
	e.Emit(0xC1, 0xE0, 0x10) // shl eax, 16
	e.MovEdxFromRdiDisp(actorGenerationOff)
	emitOrEaxEdx(e)
	e.MovEdxEax()
	e.MovR8dEdx()
	e.PopRdi()

	e.PushRdi()
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedCurrentIdxOff)
	e.PushRax()
	actorPtrFromEaxToRdi(e)
	e.MovEcxFromRdiDisp(actorGenerationOff)
	e.PopRax()
	e.Emit(0xC1, 0xE0, 0x10) // shl eax, 16
	emitOrEaxEcx(e)
	e.MovEdxEax()
	e.PopRdi()

	e.MovR9dImm32(actorRefLocalHighSlot)
	emitRemoveLinkRefFromActorPtrInRdiRefLowInEdxHighInR9d(e)

	actorPtrInRax(e)
	e.MovRdiRax()
	e.MovRdxR8()
	e.MovR9dImm32(actorRefLocalHighSlot)
	emitRemoveLinkRefFromActorPtrInRdiRefLowInEdxHighInR9d(e)
	e.Ret()
	return patchInvalidActorHandleReturns(e, invalidAts)
}

func emitAddLinkRefToActorPtrInRdiRefLowInEdxHighInR9d(e *x64.Emitter) {
	e.MovEaxFromRdiDisp(actorLinkCountOff)
	e.XorEcxEcx()
	scanStart := len(e.Buf)
	e.CmpEaxEcx()
	insertAt := e.JzRel32()

	e.PushRax()
	e.PushRcx()
	emitLoadActorLinkTableI32AtIndexInEcxToEax(e, actorLinkRef0Off)
	e.CmpEaxEdx()
	lowMatchAt := e.JzRel32()
	e.PopRcx()
	e.PopRax()
	e.AddEcxImm8(1)
	nextAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, nextAt, scanStart); err != nil {
		panic(err)
	}

	lowMatchTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, lowMatchAt, lowMatchTo); err != nil {
		panic(err)
	}
	emitLoadActorLinkTableI32AtIndexInEcxToEax(e, actorLinkHigh0Off)
	emitCmpEaxR9d(e)
	duplicateAt := e.JzRel32()
	e.PopRcx()
	e.PopRax()
	e.AddEcxImm8(1)
	nextAfterHighAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, nextAfterHighAt, scanStart); err != nil {
		panic(err)
	}

	insertTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, insertAt, insertTo); err != nil {
		panic(err)
	}
	e.CmpEaxImm32(maxActorLinks)
	fullAt := e.JaeRel32()
	e.PushRax()
	emitReserveSystemEventCreditForActorPtrInRdi(e)
	e.TestEaxEax()
	reserveFailedAt := e.JnzRel32()
	e.PopRax()
	e.PushRax()
	e.MovEcxEax()
	emitStoreActorLinkTableI32AtIndexInEcxValueInEdx(e, actorLinkRef0Off)
	e.PushR9()
	e.PopRdx()
	emitStoreActorLinkTableI32AtIndexInEcxValueInEdx(e, actorLinkHigh0Off)
	e.PopRax()
	e.AddEaxImm32(1)
	e.MovMem32RdiDispEax(actorLinkCountOff)
	e.XorEaxEax()
	insertDoneAt := e.JmpRel32()

	duplicateTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, duplicateAt, duplicateTo); err != nil {
		panic(err)
	}
	e.PopRcx()
	e.PopRax()
	e.XorEaxEax()
	duplicateDoneAt := e.JmpRel32()

	reserveFailedTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, reserveFailedAt, reserveFailedTo); err != nil {
		panic(err)
	}
	e.PopRax()
	e.MovEaxImm32(0xFFFFFFFE)
	reserveFailedDoneAt := e.JmpRel32()

	fullTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, fullAt, fullTo); err != nil {
		panic(err)
	}
	e.MovEaxImm32(0xFFFFFFFE)

	doneTo := len(e.Buf)
	for _, at := range []int{insertDoneAt, duplicateDoneAt, reserveFailedDoneAt} {
		if err := x64.PatchRel32(e.Buf, at, doneTo); err != nil {
			panic(err)
		}
	}
}

func emitRemoveLinkRefFromActorPtrInRdiRefLowInEdxHighInR9d(e *x64.Emitter) {
	emitRemoveLinkRefFromActorPtrInRdiRefLowInEdxHighInR9dWithCredit(e, true)
}

func emitRemoveLinkRefFromActorPtrInRdiRefLowInEdxHighInR9dWithoutCreditRelease(
	e *x64.Emitter,
) {
	emitRemoveLinkRefFromActorPtrInRdiRefLowInEdxHighInR9dWithCredit(e, false)
}

func emitRemoveLinkRefFromActorPtrInRdiRefLowInEdxHighInR9dWithCredit(
	e *x64.Emitter,
	releaseCredit bool,
) {
	e.MovEaxFromRdiDisp(actorLinkCountOff)
	e.TestEaxEax()
	emptyAt := e.JzRel32()
	e.XorEcxEcx()
	scanStart := len(e.Buf)
	e.CmpEaxEcx()
	notFoundAt := e.JzRel32()

	e.PushRax()
	e.PushRcx()
	emitLoadActorLinkTableI32AtIndexInEcxToEax(e, actorLinkRef0Off)
	e.CmpEaxEdx()
	lowMatchAt := e.JzRel32()
	e.PopRcx()
	e.PopRax()
	e.AddEcxImm8(1)
	nextAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, nextAt, scanStart); err != nil {
		panic(err)
	}

	lowMatchTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, lowMatchAt, lowMatchTo); err != nil {
		panic(err)
	}
	emitLoadActorLinkTableI32AtIndexInEcxToEax(e, actorLinkHigh0Off)
	emitCmpEaxR9d(e)
	foundAt := e.JzRel32()
	e.PopRcx()
	e.PopRax()
	e.AddEcxImm8(1)
	nextAfterHighAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, nextAfterHighAt, scanStart); err != nil {
		panic(err)
	}

	foundTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, foundAt, foundTo); err != nil {
		panic(err)
	}
	e.PopRcx() // found index
	e.PopRax() // original count
	if releaseCredit {
		e.PushRax()
		e.PushRcx()
		emitReleaseSystemEventCreditForActorPtrInRdi(e)
		e.PopRcx()
		e.PopRax()
	}
	e.AddEaxImm32(-1)
	e.PushRax()
	e.CmpEaxEcx()
	skipCopyAt := e.JzRel32()
	emitCopyActorLinkTableI32LastIndexInEaxToIndexInEcx(e, actorLinkRef0Off)
	emitCopyActorLinkTableI32LastIndexInEaxToIndexInEcx(e, actorLinkHigh0Off)
	skipCopyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, skipCopyAt, skipCopyTo); err != nil {
		panic(err)
	}
	e.PopRax()
	e.MovMem32RdiDispEax(actorLinkCountOff)
	foundDoneAt := e.JmpRel32()

	doneTo := len(e.Buf)
	for _, at := range []int{emptyAt, notFoundAt, foundDoneAt} {
		if err := x64.PatchRel32(e.Buf, at, doneTo); err != nil {
			panic(err)
		}
	}
	e.XorEaxEax()
}

func emitLoadActorLinkTableI32AtIndexInEcxToEax(e *x64.Emitter, baseOff int32) {
	e.PushRcx()
	e.MovRaxRdi()
	e.AddRaxImm32(baseOff)
	e.MovRbxRcx()
	e.ShlRbxImm8(2)
	e.AddRaxRbx()
	e.MovEaxFromRaxPtr()
	e.PopRcx()
}

func emitStoreActorLinkTableI32AtIndexInEcxValueInEdx(e *x64.Emitter, baseOff int32) {
	e.PushRcx()
	e.MovRaxRdi()
	e.AddRaxImm32(baseOff)
	e.MovRbxRcx()
	e.ShlRbxImm8(2)
	e.AddRaxRbx()
	e.PushRdx()
	e.PopRcx()
	e.MovMem32RaxPtrEcx()
	e.PopRcx()
}

func emitCopyActorLinkTableI32LastIndexInEaxToIndexInEcx(
	e *x64.Emitter,
	baseOff int32,
) {
	e.PushRax()
	e.PushRcx()
	e.PushRax()
	e.PopRbx()
	e.ShlRbxImm8(2)
	e.MovRaxRdi()
	e.AddRaxImm32(baseOff)
	e.AddRaxRbx()
	e.MovEaxFromRaxPtr()
	e.MovEdxEax()
	e.PopRcx()
	e.PushRcx()
	e.MovRbxRcx()
	e.ShlRbxImm8(2)
	e.MovRaxRdi()
	e.AddRaxImm32(baseOff)
	e.AddRaxRbx()
	e.PushRdx()
	e.PopRcx()
	e.MovMem32RaxPtrEcx()
	e.PopRcx()
	e.PopRax()
}

func emitCmpEaxR9d(e *x64.Emitter) {
	e.Emit(0x44, 0x39, 0xC8)
}

func emitActorMonitor(e *x64.Emitter, remoteMonitoring bool, patches *[]callPatch) error {
	var invalidAts []int

	e.MovEaxEsi()
	e.CmpEaxImm32(actorRefLocalHighSlot)
	localAt := e.JzRel32()

	e.MovR8Rdi()
	e.PushRsi()
	e.PopR10()
	remoteInvalidAts, err := emitDecodeRemoteActorRefInRdiRsiToLegacyHandleInEdi(e)
	if err != nil {
		return err
	}
	invalidAts = append(invalidAts, remoteInvalidAts...)
	targetDecodedAt := e.JmpRel32()

	localTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, localAt, localTo); err != nil {
		return err
	}
	localInvalidAts, err := emitDecodeLocalActorRefInRdiRsiToEcx(e)
	if err != nil {
		return err
	}
	invalidAts = append(invalidAts, localInvalidAts...)
	e.PushRdi()
	e.MovEaxEcx()
	e.Emit(0xC1, 0xE0, 0x10) // shl eax, 16
	e.MovEdxFromRdiDisp(actorGenerationOff)
	emitOrEaxEdx(e)
	e.MovEdxEax()
	e.MovR8dEdx()
	e.MovR10dImm32(actorRefLocalHighSlot)
	e.PopRdi()

	targetDecodedTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, targetDecodedAt, targetDecodedTo); err != nil {
		return err
	}

	e.PushRdi()
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedCurrentIdxOff)
	e.PushRax()
	actorPtrFromEaxToRdi(e)
	e.MovEcxFromRdiDisp(actorGenerationOff)
	e.PopRax()
	e.Emit(0xC1, 0xE0, 0x10) // shl eax, 16
	emitOrEaxEcx(e)
	e.MovEdxEax()
	e.PushRdx()
	e.PopR9()
	e.PopRdi()

	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedMonitorCountOff)
	e.CmpEaxImm32(maxActorMonitors)
	fullAt := e.JaeRel32()
	e.MovEcxEax()
	e.MovEaxFromRdiDisp(schedMonitorNextIDOff)
	e.TestEaxEax()
	idExhaustedAt := e.JleRel32()
	e.PushRcx()
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedCurrentIdxOff)
	actorPtrFromEaxToRdi(e)
	emitReserveSystemEventCreditForActorPtrInRdi(e)
	e.TestEaxEax()
	reserveFailedAt := e.JnzRel32()
	e.PopRcx()
	e.MovRdiR15()

	e.MovEaxFromRdiDisp(schedMonitorNextIDOff)
	e.PushRax()
	e.AddEaxImm32(1)
	e.MovMem32RdiDispEax(schedMonitorNextIDOff)
	e.PopRax()
	e.PushRax()

	e.MovEdxEax()
	emitStoreSchedulerTableI32AtIndexInEcxValueInEdx(e, schedMonitorID0Off)
	e.MovRdxR9()
	emitStoreSchedulerTableI32AtIndexInEcxValueInEdx(e, schedMonitorOwnerRef0Off)
	e.MovRdxR8()
	emitStoreSchedulerTableI32AtIndexInEcxValueInEdx(e, schedMonitorTargetRef0Off)
	e.PushR10()
	e.PopRdx()
	emitStoreSchedulerTableI32AtIndexInEcxValueInEdx(e, schedMonitorTargetHigh0Off)

	e.MovEaxEcx()
	e.AddEaxImm32(1)
	e.MovMem32RdiDispEax(schedMonitorCountOff)
	// Register first so a terminal target uses the same reserved system
	// event path as a live target. The turn lock excludes slot reuse.
	e.Emit(0x44, 0x89, 0xd0) // mov eax, r10d
	e.CmpEaxImm32(actorRefLocalHighSlot)
	remoteAt := e.JnzRel32()
	e.MovRaxR8()
	emitShrEaxImm8(e, 16)
	e.PushRax()
	actorPtrFromEaxToRdi(e)
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusDone)
	doneAt := e.JzRel32()
	e.CmpEaxImm32(statusReclaimable)
	liveAt := e.JnzRel32()
	if err := x64.PatchRel32(e.Buf, doneAt, len(e.Buf)); err != nil {
		return err
	}
	e.MovEaxFromRspDisp(0)
	if err := emitDeliverMonitorDownForActorSlotInEax(e); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, liveAt, len(e.Buf)); err != nil {
		return err
	}
	e.AddRspImm32(8)
	e.PopRax()
	e.Ret()
	if err := x64.PatchRel32(e.Buf, remoteAt, len(e.Buf)); err != nil {
		return err
	}
	if remoteMonitoring {
		e.MovRdiR15()
		e.MovEaxFromRdiDisp(schedNetRelayOff)
		e.TestEaxEax()
		legacy := e.JzRel32()
		e.Emit(0x44, 0x89, 0xd0) // mov eax, r10d: target high word
		e.MovEdxEax()
		e.MovRaxR8()
		e.Emit(0x89, 0xc6) // mov esi, eax: target low word
		e.MovEcxFromRspDisp(0)
		*patches = append(*patches, callPatch{at: e.CallRel32(), name: actorMonitorRegister})
		e.TestEaxEax()
		registered := e.JnzRel32()
		// Failed to enqueue CREATE. Roll back the just-appended row and credit.
		e.MovRdiR15()
		e.MovEaxFromRdiDisp(schedMonitorCountOff)
		e.AddEaxImm32(-1)
		e.MovMem32RdiDispEax(schedMonitorCountOff)
		e.MovEaxFromRdiDisp(schedCurrentIdxOff)
		actorPtrFromEaxToRdi(e)
		emitReleaseSystemEventCreditForActorPtrInRdi(e)
		e.AddRspImm32(8)
		e.MovEaxImm32(0xFFFFFFFE)
		e.Ret()
		for _, at := range []int{legacy, registered} {
			if err := x64.PatchRel32(e.Buf, at, len(e.Buf)); err != nil {
				return err
			}
		}
	}
	e.PopRax()
	e.Ret()

	reserveFailedTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, reserveFailedAt, reserveFailedTo); err != nil {
		return err
	}
	e.PopRcx()
	e.MovEaxImm32(0xFFFFFFFE)
	e.Ret()

	fullTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, fullAt, fullTo); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, idExhaustedAt, fullTo); err != nil {
		return err
	}
	e.MovEaxImm32(0xFFFFFFFE)
	e.Ret()
	return patchInvalidActorHandleReturns(e, invalidAts)
}

func emitActorDemonitor(e *x64.Emitter, remoteMonitoring bool, patches *[]callPatch) error {
	var invalidAts []int

	e.CmpEdiImm32(1)
	validAt := e.JgeRel32()
	invalidAts = append(invalidAts, e.JmpRel32())
	validTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, validAt, validTo); err != nil {
		return err
	}

	e.MovEdxEdi()
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedMonitorCountOff)
	e.TestEaxEax()
	invalidAts = append(invalidAts, e.JzRel32())
	e.XorEcxEcx()
	scanStart := len(e.Buf)
	e.CmpEaxEcx()
	invalidAts = append(invalidAts, e.JzRel32())

	e.PushRax()
	e.PushRcx()
	e.MovRaxR15()
	e.AddRaxImm32(schedMonitorID0Off)
	e.MovRbxRcx()
	e.ShlRbxImm8(2)
	e.AddRaxRbx()
	e.PushRax()
	e.MovEaxFromRaxPtr()
	e.CmpEaxEdx()
	foundAt := e.JzRel32()
	e.PopRax()
	e.PopRcx()
	e.PopRax()
	e.AddEcxImm8(1)
	nextAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, nextAt, scanStart); err != nil {
		return err
	}

	foundTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, foundAt, foundTo); err != nil {
		return err
	}
	if remoteMonitoring {
		e.MovRdiR15()
		e.MovEaxFromRdiDisp(schedNetRelayOff)
		e.TestEaxEax()
		local := e.JzRel32()
		e.MovEaxFromRspDisp(8)
		e.Emit(0x89, 0xc6) // mov esi, eax: table index
		*patches = append(*patches, callPatch{at: e.CallRel32(), name: actorMonitorCancel})
		if err := x64.PatchRel32(e.Buf, local, len(e.Buf)); err != nil {
			return err
		}
	}
	e.PopR8()
	e.PopRcx()
	e.PopRax()
	e.PushRax()
	e.PushRcx()
	emitLoadSchedulerTableI32AtIndexInEcxToEax(e, schedMonitorOwnerRef0Off)
	emitShrEaxImm8(e, 16)
	emitAndEaxImm32(e, 0xFFFF)
	actorPtrFromEaxToRdi(e)
	emitReleaseSystemEventCreditForActorPtrInRdi(e)
	e.PopRcx()
	e.PopRax()
	e.AddEaxImm32(-1)
	e.PushRax()
	e.CmpEaxEcx()
	skipCopyAt := e.JzRel32()
	emitCopySchedulerTableI32LastIndexInEaxToIndexInEcx(e, schedMonitorID0Off)
	emitCopySchedulerTableI32LastIndexInEaxToIndexInEcx(e, schedMonitorOwnerRef0Off)
	emitCopySchedulerTableI32LastIndexInEaxToIndexInEcx(e, schedMonitorTargetRef0Off)
	emitCopySchedulerTableI32LastIndexInEaxToIndexInEcx(e, schedMonitorTargetHigh0Off)
	skipCopyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, skipCopyAt, skipCopyTo); err != nil {
		return err
	}
	e.PopRax()
	e.MovRdiR15()
	e.MovMem32RdiDispEax(schedMonitorCountOff)
	e.XorEaxEax()
	e.Ret()

	invalidTo := len(e.Buf)
	for _, invalidAt := range invalidAts {
		if err := x64.PatchRel32(e.Buf, invalidAt, invalidTo); err != nil {
			return err
		}
	}
	emitInvalidActorHandleReturn(e)
	return nil
}

func emitStoreSchedulerTableI32AtIndexInEcxValueInEdx(e *x64.Emitter, baseOff int32) {
	e.PushRcx()
	e.MovRaxR15()
	e.AddRaxImm32(baseOff)
	e.MovRbxRcx()
	e.ShlRbxImm8(2)
	e.AddRaxRbx()
	e.PushRdx()
	e.PopRcx()
	e.MovMem32RaxPtrEcx()
	e.PopRcx()
}

func emitLoadSchedulerTableI32AtIndexInEcxToEax(e *x64.Emitter, baseOff int32) {
	e.PushRcx()
	e.MovRaxR15()
	e.AddRaxImm32(baseOff)
	e.MovRbxRcx()
	e.ShlRbxImm8(2)
	e.AddRaxRbx()
	e.MovEaxFromRaxPtr()
	e.PopRcx()
}

func emitCopySchedulerTableI32LastIndexInEaxToIndexInEcx(
	e *x64.Emitter,
	baseOff int32,
) {
	e.PushRax()
	e.PushRcx()
	e.PushRax()
	e.PopRbx()
	e.ShlRbxImm8(2)
	e.MovRaxR15()
	e.AddRaxImm32(baseOff)
	e.AddRaxRbx()
	e.MovEaxFromRaxPtr()
	e.MovEdxEax()
	e.PopRcx()
	e.PushRcx()
	e.MovRbxRcx()
	e.ShlRbxImm8(2)
	e.MovRaxR15()
	e.AddRaxImm32(baseOff)
	e.AddRaxRbx()
	e.PushRdx()
	e.PopRcx()
	e.MovMem32RaxPtrEcx()
	e.PopRcx()
	e.PopRax()
}

func emitActorSetTrapExit(e *x64.Emitter) error {
	actorPtrInRax(e)
	e.MovRdiRax()
	e.MovMem32RdiDispEdi(actorTrapExitOff)
	e.XorEaxEax()
	e.Ret()
	return nil
}

func emitActorStateLoad(e *x64.Emitter) error {
	// Args: rdi=slot
	// Returns: eax=value (or 0 when slot is out of bounds)
	e.MovEaxEdi()
	e.CmpEaxImm32(maxActorStateSlots)
	outOfRangeAt := e.JaeRel32()
	e.MovEdxEdi()
	actorPtrInRax(e)
	e.AddRaxImm32(actorStateSlot0Off)
	e.ShlRdxImm8(2)
	e.AddRaxRdx()
	e.MovEaxFromRaxPtr()
	e.Ret()

	outOfRangeTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, outOfRangeAt, outOfRangeTo); err != nil {
		return err
	}
	e.XorEaxEax()
	e.Ret()
	return nil
}

func emitActorStateStore(e *x64.Emitter) error {
	// Args: rdi=slot, rsi=value
	// Returns: eax=value (or 0 when slot is out of bounds)
	e.MovEaxEdi()
	e.CmpEaxImm32(maxActorStateSlots)
	outOfRangeAt := e.JaeRel32()
	e.MovEdxEdi()
	actorPtrInRax(e)
	e.AddRaxImm32(actorStateSlot0Off)
	e.ShlRdxImm8(2)
	e.AddRaxRdx()
	e.MovMem32RaxPtrEsi()
	e.MovEaxEsi()
	e.Ret()

	outOfRangeTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, outOfRangeAt, outOfRangeTo); err != nil {
		return err
	}
	e.XorEaxEax()
	e.Ret()
	return nil
}

func actorPtrInRax(e *x64.Emitter) {
	// rax = sched.actorsPtr + (sched.currentIdx << actorSizeShift)
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedCurrentIdxOff)
	e.MovEcxEax()
	e.MovRbxRcx()
	e.ShlRbxImm8(actorSizeShift)
	e.MovRaxFromRdiDisp(schedActorsPtrOff)
	e.AddRaxRbx()
}

func actorWakeAtPtrFromEaxToRdi(e *x64.Emitter) {
	actorPtrFromEaxToRdi(e)
	e.AddRdiImm32(actorWakeAtOff)
}

func actorWaitTargetPtrFromEaxToRdi(e *x64.Emitter) {
	actorPtrFromEaxToRdi(e)
	e.AddRdiImm32(actorWaitTargetOff)
}

func actorInitialFrameBytes(shadowStackSwitch bool) int32 {
	if shadowStackSwitch {
		return 48
	}
	return 56
}

func emitInitActorStack(
	e *x64.Emitter,
	sysMmap uint32,
	mapFlags uint32,
	shadowStackSwitch bool,
	stackBytes int32,
	leaPatches *[]leaPatch,
	failed *[]int,
) error {
	if err := emitMapGuardedActorStack(e, stackBytes, sysMmap, mapFlags, failed); err != nil {
		return err
	}
	// initRsp = base + stackBytes - frameBytes
	e.AddRaxImm32(stackBytes)
	e.AddRaxImm32(-actorInitialFrameBytes(shadowStackSwitch))
	e.MovRcxRax() // initRsp in rcx

	return emitFillActorStackFrameInRcx(e, shadowStackSwitch, leaPatches)
}

func emitFillActorStackFrameInRcx(
	e *x64.Emitter,
	shadowStackSwitch bool,
	leaPatches *[]leaPatch,
) error {
	// Fill saved regs + return address.
	e.MovRdiRcx()
	if shadowStackSwitch {
		// saved r14..rbx = 0
		e.XorEaxEax()
		e.MovMem64RdiDispRax(0)
		e.MovMem64RdiDispRax(8)
		e.MovMem64RdiDispRax(16)
		e.MovMem64RdiDispRax(24)
		e.MovMem64RdiDispRax(32)

		// resume RIP = __tetra_actor_trampoline
		if leaPatches == nil {
			return fmt.Errorf("missing leaPatches")
		}
		leaAt := e.LeaRaxRipDisp()
		*leaPatches = append(
			*leaPatches,
			leaPatch{at: leaAt, name: "__tetra_actor_trampoline"},
		)
		e.MovMem64RdiDispRax(40)
		return nil
	}
	// saved r15
	e.MovRaxR15()
	e.MovMem64RdiDispRax(0)
	// saved r14..rbx = 0
	e.XorEaxEax()
	e.MovMem64RdiDispRax(8)
	e.MovMem64RdiDispRax(16)
	e.MovMem64RdiDispRax(24)
	e.MovMem64RdiDispRax(32)
	e.MovMem64RdiDispRax(40)

	// return address = __tetra_actor_trampoline
	if leaPatches == nil {
		return fmt.Errorf("missing leaPatches")
	}
	leaAt := e.LeaRaxRipDisp()
	*leaPatches = append(
		*leaPatches,
		leaPatch{at: leaAt, name: "__tetra_actor_trampoline"},
	)
	e.MovMem64RdiDispRax(48)
	return nil
}
