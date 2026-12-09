package actorsrt

import (
	"encoding/binary"
	"fmt"
	"tetra_language/compiler/codegen/backend/x64"
)

func emitTaskSpawnI32(
	e *x64.Emitter,
	savedGroupFrameOffset int32,
	callPatches *[]callPatch,
) error {
	return emitTaskSpawnI32To(
		e,
		"__tetra_actor_spawn",
		savedGroupFrameOffset,
		callPatches,
	)
}

func emitTaskSpawnI32To(
	e *x64.Emitter,
	actorSpawn string,
	savedGroupFrameOffset int32,
	callPatches *[]callPatch,
) error {
	// Argument: entryID in edi.
	// Returns task.i32 layout: rax=actor handle, rdx=error status.
	e.PushRdi()
	e.MovEaxR14d()
	e.TestEaxEax()
	noGroupAt := e.JzRel32()

	e.PushRax()
	e.MovEdiEax()
	groupStatePtrFromEdi(e)
	e.MovEaxFromRdiDisp(0)
	e.CmpEaxImm32(taskGroupOpen)
	openAt := e.JzRel32()
	e.PopRax()
	e.PopRdi()
	e.XorEaxEax()
	e.MovEdxImm32(1)
	e.Ret()

	openTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, openAt, openTo); err != nil {
		return err
	}
	e.PopRdx()
	e.PopRdi()
	e.PushRdx()
	setPendingSpawnGroupFromEdx(e)
	at := e.CallRel32()
	*callPatches = append(*callPatches, callPatch{at: at, name: actorSpawn})
	e.CmpEaxImm32(-1)
	groupSpawnedAt := e.JnzRel32()
	e.PopRdx()
	e.XorEaxEax()
	e.MovEdxImm32(1)
	e.Ret()

	groupSpawnedTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, groupSpawnedAt, groupSpawnedTo); err != nil {
		return err
	}
	emitShrEaxImm8(e, 16)
	e.PopRdx()
	storeActorGroupForHandleInRaxGroupInRdx(e)
	e.PushRax()
	e.MovRcxRax()
	e.MovRbxRcx()
	e.ShlRbxImm8(actorSizeShift)
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(schedActorsPtrOff)
	e.AddRaxRbx()
	e.MovRdiRax()
	storeActorSavedGroupForActorPtrInRdiGroupInRdx(e, savedGroupFrameOffset)
	e.PopRax()
	e.MovEdxImm32(0)
	e.Ret()

	noGroupTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, noGroupAt, noGroupTo); err != nil {
		return err
	}
	e.PopRdi()
	e.MovEdxImm32(0)
	setPendingSpawnGroupFromEdx(e)
	at = e.CallRel32()
	*callPatches = append(*callPatches, callPatch{at: at, name: actorSpawn})
	e.CmpEaxImm32(-1)
	spawnedAt := e.JnzRel32()
	e.XorEaxEax()
	e.MovEdxImm32(1)
	e.Ret()

	spawnedTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, spawnedAt, spawnedTo); err != nil {
		return err
	}
	emitShrEaxImm8(e, 16)
	e.MovEdxImm32(0)
	e.Ret()
	return nil
}

func actorPtrFromR12ToRdi(e *x64.Emitter) {
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(schedActorsPtrOff)
	e.MovRbxR12()
	e.ShlRbxImm8(actorSizeShift)
	e.AddRaxRbx()
	e.MovRdiRax()
}

func actorPtrFromEaxToRdi(e *x64.Emitter) {
	e.MovEcxEax()
	e.MovRbxRcx()
	e.ShlRbxImm8(actorSizeShift)
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(schedActorsPtrOff)
	e.AddRaxRbx()
	e.MovRdiRax()
}

func emitCmpActorSlotCount(e *x64.Emitter) {
	e.Emit(0x41, 0x3b, 0x47, schedCountOff) // cmp eax, [r15 + schedCountOff]
}

func remoteGenerationPtrFromEaxToRdi(e *x64.Emitter) {
	e.MovEcxEax()
	e.MovRbxRcx()
	e.ShlRbxImm8(2)
	e.MovRaxR15()
	e.AddRaxImm32(schedRemoteGeneration0Off)
	e.AddRaxRbx()
	e.MovRdiRax()
}

func remoteNodeEpochPtrFromEaxToRdi(e *x64.Emitter) {
	e.MovEcxEax()
	e.MovRbxRcx()
	e.ShlRbxImm8(2)
	e.MovRaxR15()
	e.AddRaxImm32(schedNodeEpoch0Off)
	e.AddRaxRbx()
	e.MovRdiRax()
}

func emitLocalActorRefLowFromSlotInEaxActorPtrInRdi(e *x64.Emitter) {
	e.MovEcxFromRdiDisp(actorGenerationOff)
	e.Emit(0xC1, 0xE0, 0x10) // shl eax, 16
	emitOrEaxEcx(e)
}

func emitLocalActorRefReturnFromSlotInEaxActorPtrInRdi(e *x64.Emitter) {
	emitLocalActorRefLowFromSlotInEaxActorPtrInRdi(e)
	e.MovEdxImm32(actorRefLocalHighSlot)
}

func emitAndEaxImm32(e *x64.Emitter, v uint32) {
	e.Emit(0x25)
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], v)
	e.Emit(buf[:]...)
}

func emitOrEaxImm32(e *x64.Emitter, v uint32) {
	e.Emit(0x0D)
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], v)
	e.Emit(buf[:]...)
}

func emitOrEdxImm32(e *x64.Emitter, v uint32) {
	e.Emit(0x81, 0xCA)
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], v)
	e.Emit(buf[:]...)
}

func emitShrEaxImm8(e *x64.Emitter, v byte) {
	e.Emit(0xC1, 0xE8, v)
}

func emitOrEaxEdx(e *x64.Emitter) {
	e.Emit(0x09, 0xD0)
}

func emitOrEaxEcx(e *x64.Emitter) {
	e.Emit(0x09, 0xC8)
}

func emitOrEdxEax(e *x64.Emitter) {
	e.Emit(0x09, 0xC2)
}

func emitMovEsiR8d(e *x64.Emitter) {
	e.Emit(0x44, 0x89, 0xC6)
}

func emitMovR10dEdx(e *x64.Emitter) {
	e.Emit(0x41, 0x89, 0xD2)
}

func emitMovR11dEcx(e *x64.Emitter) {
	e.Emit(0x41, 0x89, 0xCB)
}

func emitDecodeLocalActorRefInRdiRsiToEcx(e *x64.Emitter) ([]int, error) {
	var invalidAts []int

	e.MovEaxEsi()
	e.CmpEaxImm32(actorRefLocalHighSlot)
	highOKAt := e.JzRel32()
	invalidAts = append(invalidAts, e.JmpRel32())
	highOKTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, highOKAt, highOKTo); err != nil {
		return nil, err
	}

	e.MovEaxEdi()
	e.Emit(0xC1, 0xE8, 0x10) // shr eax, 16
	emitCmpActorSlotCount(e)
	invalidAts = append(invalidAts, e.JaeRel32())
	e.MovEcxEax()

	e.MovEaxEdi()
	emitAndEaxImm32(e, 0xFFFF)
	e.MovEdxEax()
	e.MovEaxEcx()
	actorPtrFromEaxToRdi(e)
	e.MovEaxFromRdiDisp(actorGenerationOff)
	e.CmpEaxEdx()
	invalidAts = append(invalidAts, e.JnzRel32())
	return invalidAts, nil
}

func emitDecodeLocalActorRefInRdiRsiToEcxClassified(
	e *x64.Emitter,
) ([]int, []int, error) {
	var invalidAts []int
	var staleAts []int

	e.MovEaxEsi()
	e.CmpEaxImm32(actorRefLocalHighSlot)
	highOKAt := e.JzRel32()
	invalidAts = append(invalidAts, e.JmpRel32())
	highOKTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, highOKAt, highOKTo); err != nil {
		return nil, nil, err
	}

	e.MovEaxEdi()
	e.Emit(0xC1, 0xE8, 0x10) // shr eax, 16
	emitCmpActorSlotCount(e)
	invalidAts = append(invalidAts, e.JaeRel32())
	e.MovEcxEax()

	e.MovEaxEdi()
	emitAndEaxImm32(e, 0xFFFF)
	e.MovEdxEax()
	e.MovEaxEcx()
	actorPtrFromEaxToRdi(e)
	e.MovEaxFromRdiDisp(actorGenerationOff)
	e.CmpEaxEdx()
	staleAts = append(staleAts, e.JnzRel32())
	return invalidAts, staleAts, nil
}

func emitDecodeRemoteActorRefInRdiRsiToLegacyHandleInEdi(
	e *x64.Emitter,
) ([]int, error) {
	var invalidAts []int

	e.MovEaxEsi()
	emitAndEaxImm32(e, actorRefRemoteHighMask)
	e.CmpEaxImm32(actorRefRemoteHighBase)
	highOKAt := e.JzRel32()
	invalidAts = append(invalidAts, e.JmpRel32())
	highOKTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, highOKAt, highOKTo); err != nil {
		return nil, err
	}

	e.MovEaxEsi()
	emitShrEaxImm8(e, 16)
	emitAndEaxImm32(e, 0x07FF)
	e.CmpEaxImm32(maxActors - 1)
	invalidAts = append(invalidAts, e.JaRel32())

	e.MovEaxEsi()
	emitAndEaxImm32(e, 0xFFFF)
	e.TestEaxEax()
	invalidAts = append(invalidAts, e.JzRel32())
	e.PushRax()
	e.MovEaxEsi()
	emitShrEaxImm8(e, 16)
	emitAndEaxImm32(e, 0x07FF)
	e.PushRdi()
	remoteNodeEpochPtrFromEaxToRdi(e)
	e.MovEaxFromRdiDisp(0)
	e.PopRdi()
	e.PopRdx()
	e.CmpEaxEdx()
	invalidAts = append(invalidAts, e.JnzRel32())

	e.MovEaxEdi()
	emitAndEaxImm32(e, 0xFFFF)
	e.TestEaxEax()
	invalidAts = append(invalidAts, e.JzRel32())
	e.MovEdxEax()
	e.MovEaxEdi()
	emitShrEaxImm8(e, 16)
	emitAndEaxImm32(e, 0xFFFF)
	e.CmpEaxImm32(maxActors - 1)
	invalidAts = append(invalidAts, e.JaRel32())
	// The destination checks its own generation for relayed traffic. A single
	// slot cache cannot distinguish actors with the same slot on different nodes.
	e.Emit(0x41, 0x83, 0xbf, schedNetRelayOff&0xff, schedNetRelayOff>>8, 0, 0, 0)
	relayAt := e.JnzRel32()
	e.PushRdi()
	remoteGenerationPtrFromEaxToRdi(e)
	e.MovEaxFromRdiDisp(0)
	e.PopRdi()
	e.CmpEaxEdx()
	invalidAts = append(invalidAts, e.JnzRel32())
	if err := x64.PatchRel32(e.Buf, relayAt, len(e.Buf)); err != nil {
		return nil, err
	}

	e.MovEaxEsi()
	emitAndEaxImm32(e, 0x07FF0000)
	emitOrEaxImm32(e, 0x80000000)
	e.MovEdxEax()
	e.MovEaxEdi()
	emitShrEaxImm8(e, 16)
	emitAndEaxImm32(e, 0xFFFF)
	emitOrEaxEdx(e)
	e.MovEdiEax()
	return invalidAts, nil
}

func emitInvalidActorWaitResultReturn(e *x64.Emitter) {
	e.MovEaxImm32(0xFFFFFFFD)
	e.MovEdxImm32(actorLifecycleStatusDead)
	e.Ret()
}

func emitStaleActorWaitResultReturn(e *x64.Emitter) {
	e.MovEaxImm32(0xFFFFFFFB)
	e.MovEdxImm32(actorLifecycleStatusDead)
	e.Ret()
}

func emitActorWaitDoneResultReturn(e *x64.Emitter) {
	e.MovEaxFromRdiDisp(actorExitCodeOff)
	e.TestEaxEax()
	errorAt := e.JnzRel32()
	e.MovEdxImm32(actorLifecycleStatusExitedNormal)
	e.Ret()

	errorTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, errorAt, errorTo); err != nil {
		panic(err)
	}
	e.MovEdxImm32(actorLifecycleStatusExitedError)
	e.Ret()
}

func patchInvalidActorHandleReturns(e *x64.Emitter, invalidAts []int) error {
	invalidTo := len(e.Buf)
	for _, invalidAt := range invalidAts {
		if err := x64.PatchRel32(e.Buf, invalidAt, invalidTo); err != nil {
			return err
		}
	}
	emitInvalidActorHandleReturn(e)
	return nil
}

func patchInvalidActorWaitResultReturns(e *x64.Emitter, invalidAts []int) error {
	invalidTo := len(e.Buf)
	for _, invalidAt := range invalidAts {
		if err := x64.PatchRel32(e.Buf, invalidAt, invalidTo); err != nil {
			return err
		}
	}
	emitInvalidActorWaitResultReturn(e)
	return nil
}

func patchStaleActorWaitResultReturns(e *x64.Emitter, staleAts []int) error {
	staleTo := len(e.Buf)
	for _, staleAt := range staleAts {
		if err := x64.PatchRel32(e.Buf, staleAt, staleTo); err != nil {
			return err
		}
	}
	emitStaleActorWaitResultReturn(e)
	return nil
}

func emitActorStatusRawReturn(e *x64.Emitter, statusCode uint32, result uint32) {
	e.MovEaxImm32(statusCode)
	e.MovEdxImm32(result)
	e.Ret()
}

func patchActorStatusRawResultReturns(
	e *x64.Emitter,
	patchAts []int,
	result uint32,
) error {
	target := len(e.Buf)
	for _, at := range patchAts {
		if err := x64.PatchRel32(e.Buf, at, target); err != nil {
			return err
		}
	}
	emitActorStatusRawReturn(e, actorLifecycleStatusDead, result)
	return nil
}

func actorGroupPtrFromEaxToRdi(e *x64.Emitter) {
	actorPtrFromEaxToRdi(e)
	e.AddRdiImm32(actorTaskGroupOff)
}

func actorGroupPtrFromR12ToRdi(e *x64.Emitter) {
	actorPtrFromR12ToRdi(e)
	e.AddRdiImm32(actorTaskGroupOff)
}

func storeActorGroupForHandleInRaxGroupInRdx(e *x64.Emitter) {
	e.PushRax()
	actorGroupPtrFromEaxToRdi(e)
	e.MovEaxEdx()
	e.MovMem32RdiDispEax(0)
	e.PopRax()
}

func actorSavedGroupFrameOffset(shadowStackSwitch bool) int32 {
	if shadowStackSwitch {
		return 0
	}
	return 8
}

func storeActorSavedGroupForActorPtrInRdiGroupInRdx(
	e *x64.Emitter,
	frameOffset int32,
) {
	e.MovEaxEdx()
	e.MovMem32RdiDispEax(actorTaskGroupOff)
	e.PushRdx()
	e.MovRaxFromRdiDisp(actorRspOff)
	e.MovRdiRax()
	e.PopRax()
	e.MovMem64RdiDispRax(frameOffset)
}

func setPendingSpawnGroupFromEdx(e *x64.Emitter) {
	e.MovEaxEdx()
	e.MovMem32R15DispEax(schedSpawnGroupOff)
}

func groupStatePtrFromEdi(e *x64.Emitter) {
	e.MovEaxEdi()
	e.AddEaxImm32(-1)
	e.MovEcxEax()
	e.MovRbxRcx()
	e.ShlRbxImm8(2)
	e.MovRaxR15()
	e.AddRaxImm32(schedGroupState0Off)
	e.AddRaxRbx()
	e.MovRdiRax()
}

func emitTaskGroupOpen(e *x64.Emitter) error {
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedGroupCountOff)
	e.CmpEaxImm32(maxTaskGroups)
	fullAt := e.JaeRel32()
	e.AddEaxImm32(1)
	e.MovMem32RdiDispEax(schedGroupCountOff)
	e.PushRax()
	e.MovEdiEax()
	groupStatePtrFromEdi(e)
	e.MovMem32RdiDispImm32(0, taskGroupOpen)
	e.PopRax()
	e.Ret()

	fullTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, fullAt, fullTo); err != nil {
		return err
	}
	e.XorEaxEax()
	e.Ret()
	return nil
}

func emitTaskGroupCancel(e *x64.Emitter) error {
	e.MovEaxEdi()
	e.TestEaxEax()
	nonzeroAt := e.JnzRel32()
	e.Ret()

	nonzeroTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, nonzeroAt, nonzeroTo); err != nil {
		return err
	}
	e.PushRax()
	groupStatePtrFromEdi(e)
	e.MovMem32RdiDispImm32(0, taskGroupCanceled)
	emitLinuxActorNotifyCancellation(e)
	e.PopRax()
	e.Ret()
	return nil
}

func emitTaskGroupCurrent(e *x64.Emitter) error {
	e.MovEaxR14d()
	e.Ret()
	return nil
}

func emitTaskGroupStatus(e *x64.Emitter) error {
	e.MovEaxEdi()
	e.TestEaxEax()
	nonzeroAt := e.JnzRel32()
	e.Ret()

	nonzeroTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, nonzeroAt, nonzeroTo); err != nil {
		return err
	}
	groupStatePtrFromEdi(e)
	e.MovEaxFromRdiDisp(0)
	e.Ret()
	return nil
}

func emitTaskIsCanceled(e *x64.Emitter) error {
	return emitTaskCancellationStatus(e)
}

func emitTaskCheckpoint(e *x64.Emitter) error {
	return emitTaskCancellationStatus(e)
}

func emitTaskCancellationStatus(e *x64.Emitter) error {
	if err := emitCurrentTaskGroupCanceledCheck(e, func() {
		e.MovEaxImm32(1)
		e.Ret()
	}); err != nil {
		return err
	}
	e.XorEaxEax()
	e.Ret()
	return nil
}

func emitCurrentTaskGroupCanceledCheck(
	e *x64.Emitter,
	emitCanceledReturn func(),
) error {
	emitCurrentFutureCancellation(e)
	futureCanceledAt := e.JnzRel32()
	e.MovEaxR14d()
	e.TestEaxEax()
	noGroupAt := e.JzRel32()
	e.MovEdiEax()
	groupStatePtrFromEdi(e)
	e.MovEaxFromRdiDisp(0)
	e.CmpEaxImm32(taskGroupCanceled)
	notCanceledAt := e.JnzRel32()
	if err := x64.PatchRel32(e.Buf, futureCanceledAt, len(e.Buf)); err != nil {
		return err
	}
	emitCanceledReturn()

	continueTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, noGroupAt, continueTo); err != nil {
		return err
	}
	return x64.PatchRel32(e.Buf, notCanceledAt, continueTo)
}

func clampEdiNonNegativeIntoEcx(e *x64.Emitter) error {
	e.MovEcxEdi()
	e.CmpEdiImm32(0)
	nonNegativeAt := e.JgeRel32()
	e.MovEcxImm32(0)
	nonNegativeTo := len(e.Buf)
	return x64.PatchRel32(e.Buf, nonNegativeAt, nonNegativeTo)
}

func clampEdxNonNegativeIntoR13(e *x64.Emitter) error {
	e.MovR13Rdx()
	e.CmpEdxImm32(0)
	nonNegativeAt := e.JgeRel32()
	e.XorEaxEax()
	e.MovR13Rax()
	nonNegativeTo := len(e.Buf)
	return x64.PatchRel32(e.Buf, nonNegativeAt, nonNegativeTo)
}

func emitTimeNowMs(e *x64.Emitter) error {
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedTimeMsOff)
	e.Ret()
	return nil
}

func emitTimerReadyMs(e *x64.Emitter) error {
	if err := clampEdiNonNegativeIntoEcx(e); err != nil {
		return err
	}
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedTimeMsOff)
	e.CmpEaxEcx()
	readyAt := e.JaeRel32()
	e.XorEaxEax()
	e.Ret()

	readyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, readyAt, readyTo); err != nil {
		return err
	}
	e.MovEaxImm32(1)
	e.Ret()
	return nil
}

func emitSleepMs(e *x64.Emitter, callPatches *[]callPatch, realClock bool) error {
	if callPatches == nil {
		return fmt.Errorf("missing callPatches")
	}
	if err := clampEdiNonNegativeIntoEcx(e); err != nil {
		return err
	}
	e.MovEaxEcx()
	e.TestEaxEax()
	nonzeroAt := e.JnzRel32()
	e.XorEaxEax()
	e.Ret()

	nonzeroTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, nonzeroAt, nonzeroTo); err != nil {
		return err
	}
	e.PushRcx()
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedTimeMsOff)
	e.PopRcx()
	if err := emitRelativeActorDeadline(e, realClock); err != nil {
		return err
	}
	e.PushRax()
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedCurrentIdxOff)
	actorWakeAtPtrFromEaxToRdi(e)
	e.PopRax()
	e.MovMem32RdiDispEax(0)

	actorPtrInRax(e)
	e.MovRdiRax()
	e.MovMem32RdiDispImm32(actorStatusOff, statusSleeping)
	at := e.CallRel32()
	*callPatches = append(*callPatches, callPatch{at: at, name: "__tetra_actor_yield"})
	e.XorEaxEax()
	e.Ret()
	return nil
}

func emitSleepUntilMs(e *x64.Emitter, callPatches *[]callPatch) error {
	if callPatches == nil {
		return fmt.Errorf("missing callPatches")
	}
	if err := clampEdiNonNegativeIntoEcx(e); err != nil {
		return err
	}
	e.PushRcx()
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedTimeMsOff)
	e.PopRcx()
	e.CmpEaxEcx()
	dueAt := e.JaeRel32()

	e.PushRcx()
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedCurrentIdxOff)
	actorWakeAtPtrFromEaxToRdi(e)
	e.PopRax()
	e.MovMem32RdiDispEax(0)

	actorPtrInRax(e)
	e.MovRdiRax()
	e.MovMem32RdiDispImm32(actorStatusOff, statusSleeping)
	at := e.CallRel32()
	*callPatches = append(*callPatches, callPatch{at: at, name: "__tetra_actor_yield"})
	e.XorEaxEax()
	e.Ret()

	dueTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, dueAt, dueTo); err != nil {
		return err
	}
	e.XorEaxEax()
	e.Ret()
	return nil
}

func emitDeadlineMs(e *x64.Emitter, realClock bool) error {
	if err := clampEdiNonNegativeIntoEcx(e); err != nil {
		return err
	}
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedTimeMsOff)
	if err := emitRelativeActorDeadline(e, realClock); err != nil {
		return err
	}
	e.Ret()
	return nil
}
