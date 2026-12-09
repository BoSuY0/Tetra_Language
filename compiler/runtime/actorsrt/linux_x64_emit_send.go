package actorsrt

import (
	"fmt"
	"tetra_language/compiler/codegen/backend/x64"
)

func emitDispatch(e *x64.Emitter, entries []string, callPatches *[]callPatch) error {
	if len(entries) == 0 {
		return fmt.Errorf("missing dispatch entries")
	}
	type patch struct {
		at int
		to int
	}
	var patches []patch

	for _, name := range entries {
		id := int32(fnv1a32(name))
		e.CmpEdiImm32(id)
		jnzAt := e.JnzRel32()
		e.SubRspImm32(8)
		callAt := e.CallRel32()
		*callPatches = append(*callPatches, callPatch{at: callAt, name: name})
		e.AddRspImm32(8)
		e.Ret()
		patches = append(patches, patch{at: jnzAt, to: len(e.Buf)})
	}

	defStart := len(e.Buf)
	e.MovEaxImm32(1)
	e.Ret()

	for i := range patches {
		target := patches[i].to
		if i == len(patches)-1 {
			target = defStart
		}
		if err := x64.PatchRel32(e.Buf, patches[i].at, target); err != nil {
			return err
		}
	}
	return nil
}

func emitSpawn(
	e *x64.Emitter,
	sysMmap uint32,
	sysMunmap uint32,
	mapFlags uint32,
	shadowStackSwitch bool,
	stackBytes int32,
	actorLimit int32,
	mailboxDepth uint32,
	callPatches *[]callPatch,
	leaPatches *[]leaPatch,
) error {
	// Argument: entryID in edi.
	// Returns: actor ref in edx:eax.
	e.MovEdxEdi() // entryID -> edx

	e.MovEaxImm32(1)
	reuseScanStart := len(e.Buf)
	e.MovRdiR15()
	e.MovEcxFromRdiDisp(schedCountOff)
	e.CmpEaxEcx()
	noReusableAt := e.JaeRel32()
	e.PushRax() // candidate slot
	actorPtrFromEaxToRdi(e)
	e.MovEaxFromRdiDisp(actorExecutingOff)
	e.TestEaxEax()
	activeAt := e.JnzRel32()
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusReclaimable)
	reclaimableAt := e.JzRel32()
	skipCandidateAts := []int{activeAt, e.JmpRel32()}

	reclaimableTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, reclaimableAt, reclaimableTo); err != nil {
		return err
	}
	// A legacy actor wait can observe completion without closing its scope.
	// Only the owning scope can release a future's result and return its slot.
	e.MovRaxFromRdiDisp(actorFutureFrameOff)
	e.TestRaxRax()
	skipCandidateAts = append(skipCandidateAts, e.JnzRel32())
	e.MovEaxFromRdiDisp(actorGenerationOff)
	e.CmpEaxImm32(actorGenerationMax)
	skipCandidateAts = append(skipCandidateAts, e.JaeRel32())
	e.PopRax()
	e.PushRax()
	e.PushRdx()
	actorPtrFromEaxToRdi(e)
	if err := emitSpawnSlotInit(
		e,
		sysMmap,
		sysMunmap,
		mapFlags,
		shadowStackSwitch,
		stackBytes,
		mailboxDepth,
		leaPatches,
		true,
	); err != nil {
		return err
	}

	skipCandidateTo := len(e.Buf)
	for _, at := range skipCandidateAts {
		if err := x64.PatchRel32(e.Buf, at, skipCandidateTo); err != nil {
			return err
		}
	}
	e.PopRax()
	e.AddEaxImm32(1)
	retryReuseAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, retryReuseAt, reuseScanStart); err != nil {
		return err
	}

	noReusableTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, noReusableAt, noReusableTo); err != nil {
		return err
	}
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedCapacityOff)
	e.MovEcxFromRdiDisp(schedCountOff)
	e.CmpEaxEcx()
	hasCapacity := []int{e.JnzRel32()}
	if actorLimit > maxActors {
		e.CmpEaxImm32(actorLimit)
		atLimit := e.JaeRel32()
		// The slot reservation stays at a stable address. Linux commits its
		// pages on first use. Only newly issued slots get a stack.
		e.AddEaxEcx()
		e.CmpEaxImm32(actorLimit)
		fits := e.JleRel32()
		e.MovEaxImm32(uint32(actorLimit))
		if err := x64.PatchRel32(e.Buf, fits, len(e.Buf)); err != nil {
			return err
		}
		e.MovMem32RdiDispEax(schedCapacityOff)
		hasCapacity = append(hasCapacity, e.JmpRel32())
		if err := x64.PatchRel32(e.Buf, atLimit, len(e.Buf)); err != nil {
			return err
		}
	}
	// At the configured limit, report backpressure without issuing a slot.
	e.MovMem32RdiDispImm32(schedSpawnGroupOff, 0)
	e.MovEaxImm32(uint32(^uint32(0)))
	e.XorEdxEdx()
	e.Ret()
	notFullTo := len(e.Buf)
	for _, jump := range hasCapacity {
		if err := x64.PatchRel32(e.Buf, jump, notFullTo); err != nil {
			return err
		}
	}

	// newIdx = count (ecx)
	e.MovEaxEcx()
	e.PushRax() // save newIdx
	e.PushRdx() // save entryID

	// actorPtr = sched.actorsPtr + (newIdx << shift)
	e.MovEaxEcx()
	e.MovEcxEax()
	e.MovRbxRcx()
	e.ShlRbxImm8(actorSizeShift)
	e.MovRaxFromRdiDisp(schedActorsPtrOff)
	e.AddRaxRbx()
	e.MovRdiRax() // actorPtr

	return emitSpawnSlotInit(
		e,
		sysMmap,
		sysMunmap,
		mapFlags,
		shadowStackSwitch,
		stackBytes,
		mailboxDepth,
		leaPatches,
		false,
	)
}

func emitSpawnSlotInit(
	e *x64.Emitter,
	sysMmap uint32,
	sysMunmap uint32,
	mapFlags uint32,
	shadowStackSwitch bool,
	stackBytes int32,
	mailboxDepth uint32,
	leaPatches *[]leaPatch,
	reuseGeneration bool,
) error {
	// Precondition: rdi=actorPtr, stack top=entryID, next stack slot=actor index.
	e.PushRdi()
	var failed []int
	stackReadyAt := -1
	if reuseGeneration {
		e.MovRaxFromRdiDisp(actorStackInitRspOff)
		e.TestRaxRax()
		allocateStackAt := e.JzRel32()
		e.MovRcxRax()
		if err := emitFillActorStackFrameInRcx(e, shadowStackSwitch, leaPatches); err != nil {
			return err
		}
		if shadowStackSwitch {
			if err := emitInitActorShadowStackForSavedActor(
				e, sysMunmap, false, &failed,
			); err != nil {
				return err
			}
		}
		stackReadyAt = e.JmpRel32()
		if err := x64.PatchRel32(e.Buf, allocateStackAt, len(e.Buf)); err != nil {
			return err
		}
	}
	if err := emitInitActorStack(
		e, sysMmap, mapFlags, shadowStackSwitch, stackBytes, leaPatches, &failed,
	); err != nil {
		return err
	}
	if shadowStackSwitch {
		if err := emitInitActorShadowStackForSavedActor(e, sysMunmap, true, &failed); err != nil {
			return err
		}
	}
	if stackReadyAt >= 0 {
		if err := x64.PatchRel32(e.Buf, stackReadyAt, len(e.Buf)); err != nil {
			return err
		}
	}

	// Publish the slot only after reserving both stacks.
	e.PopRdi()
	e.MovRaxRcx()
	e.MovMem64RdiDispRax(actorRspOff)
	e.MovMem64RdiDispRax(actorStackInitRspOff)

	// actor.entryID = entryID (saved)
	e.PopRdx()
	e.MovEaxEdx()
	e.MovMem32RdiDispEax(actorEntryIDOff)
	if reuseGeneration {
		e.MovEaxFromRdiDisp(actorGenerationOff)
		e.AddEaxImm32(1)
		e.MovMem32RdiDispEax(actorGenerationOff)
	} else {
		e.MovMem32RdiDispImm32(actorGenerationOff, actorGenerationInitial)
	}
	e.MovMem32RdiDispImm32(actorTrapExitOff, 0)
	e.MovMem32RdiDispImm32(actorLinkCountOff, 0)

	e.XorEaxEax()
	e.MovMem64RdiDispRax(actorMailboxHeadOff)
	e.MovMem64RdiDispRax(actorMailboxTailOff)
	e.MovMem32RdiDispImm32(actorLastSenderOff, 0)
	e.MovMem32RdiDispImm32(actorExitCodeOff, 0)
	e.MovMem32RdiDispImm32(actorTaskCountOff, 0)
	e.MovMem32RdiDispImm32(actorTaskGroupOff, 0)
	e.MovMem32RdiDispImm32(actorWakeAtOff, 0)
	e.MovMem32RdiDispImm32(actorWaitTargetOff, 0)
	e.MovMem32RdiDispImm32(actorWorkerOff, 0)
	e.MovMem64RdiDispRax(actorFutureWaitSetOff)
	e.MovMem64RdiDispRax(actorFutureFrameOff)
	e.MovMem64RdiDispRax(actorScopeFieldsOff)
	e.MovMem64RdiDispRax(actorScopeFieldsTail)
	e.MovMem32RdiDispImm32(actorFutureCanceledOff, 0)
	e.MovMem32RdiDispImm32(actorMailboxCountOff, 0)
	emitInitActorByteCountersInRdi(e, mailboxDepth)
	emitInitActorSystemMailboxInRdi(e)
	e.MovMem32RdiDispImm32(actorStatusOff, statusStarting)

	e.PushRdi()
	e.MovRdiR15()
	e.MovEdxFromRdiDisp(schedSpawnGroupOff)
	e.TestEdxEdx()
	haveSpawnGroupAt := e.JnzRel32()
	e.MovEdxR14d()
	haveSpawnGroupTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, haveSpawnGroupAt, haveSpawnGroupTo); err != nil {
		return err
	}
	e.MovMem32RdiDispImm32(schedSpawnGroupOff, 0)
	e.PopRdi()
	storeActorSavedGroupForActorPtrInRdiGroupInRdx(
		e,
		actorSavedGroupFrameOffset(shadowStackSwitch),
	)

	// return local actor ref for newIdx
	e.PopRax()
	if !reuseGeneration {
		e.PushRax()
		e.AddEaxImm32(1)
		e.MovMem32R15DispEax(schedCountOff)
		e.PopRax()
	}
	storeActorGroupForHandleInRaxGroupInRdx(e)
	e.PushRax()
	actorPtrFromEaxToRdi(e)
	e.PopRax()
	emitLinuxActorPublishSlot(e)
	emitLocalActorRefReturnFromSlotInEaxActorPtrInRdi(e)
	e.Ret()
	if len(failed) > 0 {
		for _, jump := range failed {
			if err := x64.PatchRel32(e.Buf, jump, len(e.Buf)); err != nil {
				return err
			}
		}
		e.AddRspImm32(24) // Discard actor pointer, entry ID, and slot index.
		e.MovRdiR15()
		e.MovMem32RdiDispImm32(schedSpawnGroupOff, 0)
		e.XorEdxEdx()
		emitMessagePoolExhaustedReturn(e)
	}
	return nil
}

// Record the generation before the slot can be reused. Keep the receiver in
// ECX and the message pointer in RDX for mailbox publication.
func emitStoreLocalMessageSenderInRdx(e *x64.Emitter) {
	e.PushRcx()
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedCurrentIdxOff)
	e.PushRax()
	actorPtrFromEaxToRdi(e)
	e.PopRax()
	emitLocalActorRefLowFromSlotInEaxActorPtrInRdi(e)
	e.PopRcx()
	e.MovRdiRdx()
	e.MovMem32RdiDispEax(msgSenderOff)
	e.MovMem32RdiDispImm32(msgSenderHighOff, actorRefLocalHighSlot)
}

func emitSend(e *x64.Emitter, mailboxDepth uint32) error {
	// Args: rdi=to.low, rsi=to.high, rdx=value (i32)
	// Returns: eax=value.

	e.MovR8dEdx()
	e.MovEaxEsi()
	e.CmpEaxImm32(actorRefLocalHighSlot)
	localAt := e.JzRel32()
	emitRelayTargetIdentity(e)
	e.Emit(0x41, 0x89, 0xc2) // mov r10d, eax
	remoteInvalidAts, err := emitDecodeRemoteActorRefInRdiRsiToLegacyHandleInEdi(e)
	if err != nil {
		return err
	}
	emitMovEsiR8d(e)
	if err := emitRemoteSendI32(e); err != nil {
		return err
	}
	localTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, localAt, localTo); err != nil {
		return err
	}
	invalidAts, err := emitDecodeLocalActorRefInRdiRsiToEcx(e)
	if err != nil {
		return err
	}
	emitMovEsiR8d(e)

	doneAts := emitDoneActorCheckForReceiverInEcx(e)
	budgetAt := emitMailboxByteBudgetCheckForReceiverInEcx(e)
	fullAt := emitMailboxFullCheckForReceiverInEcx(e, mailboxDepth)

	overflowAt := emitCheckedMessagePoolAlloc(e)

	// msg.next = 0
	e.MovRdiRdx()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(msgNextOff)

	emitStoreLocalMessageSenderInRdx(e)

	// msg.value = esi
	e.MovMem32RdiDispEsi(msgValueOff)
	// msg.tag = 0 (legacy i32 channel)
	e.MovMem32RdiDispImm32(msgTagOff, 0)
	e.MovMem32RdiDispImm32(msgCountOff, 1)
	e.MovMem32RdiDispImm32(msgSystemKindOff, actorSystemKindUser)
	e.MovMem32RdiDispEsi(msgPayload0)

	// actorPtr = sched.actorsPtr + (to<<shift)
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(schedActorsPtrOff)
	e.MovRbxRcx()
	e.ShlRbxImm8(actorSizeShift)
	e.AddRaxRbx()
	e.PushRax() // save actorPtr
	e.MovRdiRax()

	// tail = actor.mailboxTail
	e.MovRaxFromRdiDisp(actorMailboxTailOff)
	e.TestRaxRax()
	emptyAt := e.JzRel32()

	// non-empty: tail.next = msgPtr
	e.MovRdiRax()
	e.MovRaxRdx()
	e.MovMem64RdiDispRax(msgNextOff)
	e.PopRax()
	e.MovRdiRax()
	e.MovRaxRdx()
	e.MovMem64RdiDispRax(actorMailboxTailOff)
	afterAppendAt := e.JmpRel32()

	// empty: head=tail=msgPtr
	emptyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, emptyAt, emptyTo); err != nil {
		return err
	}
	e.PopRax()
	e.MovRdiRax()
	e.MovRaxRdx()
	e.MovMem64RdiDispRax(actorMailboxHeadOff)
	e.MovMem64RdiDispRax(actorMailboxTailOff)

	afterAppendTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, afterAppendAt, afterAppendTo); err != nil {
		return err
	}
	emitIncrementMailboxCount(e)
	emitAccountMailboxEnqueueInRdi(e)

	emitWakeActorIfBlockedOnUserMailboxInRdi(e)

	e.MovEaxEsi()
	e.Ret()
	overflowTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, overflowAt, overflowTo); err != nil {
		return err
	}
	emitMessagePoolAllocationFailure(e)
	emitMessagePoolExhaustedReturn(e)
	budgetTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, budgetAt, budgetTo); err != nil {
		return err
	}
	emitAccountActorByteBackpressureInRdi(e)
	emitMailboxFullReturn(e)
	fullTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, fullAt, fullTo); err != nil {
		return err
	}
	emitAccountActorByteBackpressureInRdi(e)
	emitMailboxFullReturn(e)
	invalidTo := len(e.Buf)
	for _, invalidAt := range append(remoteInvalidAts, invalidAts...) {
		if err := x64.PatchRel32(e.Buf, invalidAt, invalidTo); err != nil {
			return err
		}
	}
	emitInvalidActorHandleReturn(e)
	doneTo := len(e.Buf)
	for _, doneAt := range doneAts {
		if err := x64.PatchRel32(e.Buf, doneAt, doneTo); err != nil {
			return err
		}
	}
	emitActorDoneReturn(e)
	return nil
}

func emitRemoteSendI32(e *x64.Emitter) error {
	var failJumps []int

	e.PushRbp()
	e.MovRbpRsp()
	e.Emit(0x48, 0x83, 0xEC, 0x60)       // sub rsp, 96
	e.Emit(0x89, 0x7C, 0x24, 0x40)       // handle
	e.Emit(0x89, 0x74, 0x24, 0x44)       // value
	e.Emit(0x44, 0x89, 0x54, 0x24, 0x4c) // target epoch and generation

	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedNetFDOff)
	e.TestEaxEax()
	fdOK := e.JnzRel32()
	failJumps = append(failJumps, e.JmpRel32())
	fdOKTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, fdOK, fdOKTo); err != nil {
		return err
	}
	e.Emit(0x89, 0x44, 0x24, 0x48) // fd

	emitActorWireControlFrame(e, 0, actorWireFrameSendI32)
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedNodeIDOff)
	emitMovMem16RspDispAx(e, actorWireOffsetSrc)
	e.MovEaxFromRspDisp(0x40)
	e.Emit(0xC1, 0xE8, 0x10) // shr eax, 16
	e.Emit(0x83, 0xE0, 0x7F) // and eax, 0x7f
	emitMovMem16RspDispAx(e, actorWireOffsetDest)
	e.MovEaxFromRspDisp(0x40)
	emitMovMem16RspDispAx(e, actorWireOffsetActor)
	emitMovMem16RspDispImm16(e, actorWireOffsetSlots, 1)
	e.MovEaxFromRspDisp(0x44)
	emitMovMem32RspDispEax(e, actorWireOffsetValue)
	e.MovEaxFromRspDisp(0x4c)
	if err := emitRelaySendIdentity(e, &failJumps); err != nil {
		return err
	}

	e.Emit(0x8B, 0x7C, 0x24, 0x48)
	emitSendFrame(e)
	e.CmpEaxImm32(actorWireFrameSize)
	writeOK := e.JzRel32()
	failJumps = append(failJumps, e.JmpRel32())
	writeOKTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, writeOK, writeOKTo); err != nil {
		return err
	}

	e.MovEaxFromRspDisp(0x44)
	e.Leave()
	e.Ret()

	failTo := len(e.Buf)
	for _, at := range failJumps {
		if err := x64.PatchRel32(e.Buf, at, failTo); err != nil {
			return err
		}
	}
	e.MovEaxImm32(0xFFFFFFFF)
	e.Leave()
	e.Ret()
	return nil
}

func emitSendMsg(e *x64.Emitter, mailboxDepth uint32) error {
	// Args: rdi=to.low, rsi=to.high, rdx=value (i32), rcx=tag (i32)
	// Returns: eax=value.

	e.MovR8dEdx()
	e.MovR9Rcx()
	e.MovEaxEsi()
	e.CmpEaxImm32(actorRefLocalHighSlot)
	localAt := e.JzRel32()
	emitRelayTargetIdentity(e)
	e.Emit(0x41, 0x89, 0xc2) // mov r10d, eax
	remoteInvalidAts, err := emitDecodeRemoteActorRefInRdiRsiToLegacyHandleInEdi(e)
	if err != nil {
		return err
	}
	emitMovEsiR8d(e)
	e.PushR9()
	e.PopRdx()
	if err := emitRemoteSendMsg(e); err != nil {
		return err
	}
	localTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, localAt, localTo); err != nil {
		return err
	}
	invalidAts, err := emitDecodeLocalActorRefInRdiRsiToEcx(e)
	if err != nil {
		return err
	}
	emitMovEsiR8d(e)

	doneAts := emitDoneActorCheckForReceiverInEcx(e)
	budgetAt := emitMailboxByteBudgetCheckForReceiverInEcx(e)
	fullAt := emitMailboxFullCheckForReceiverInEcx(e, mailboxDepth)
	e.PushR9() // preserve tag across scheduler/actor pointer loads

	overflowAt := emitCheckedMessagePoolAlloc(e)

	// msg.next = 0
	e.MovRdiRdx()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(msgNextOff)

	emitStoreLocalMessageSenderInRdx(e)

	// msg.value = esi; msg.tag = preserved stack value
	e.MovMem32RdiDispEsi(msgValueOff)
	e.MovMem32RdiDispImm32(msgCountOff, 1)
	e.MovMem32RdiDispImm32(msgSystemKindOff, actorSystemKindUser)
	e.MovMem32RdiDispEsi(msgPayload0)
	e.PopRax()
	e.MovMem32RdiDispEax(msgTagOff)

	// actorPtr = sched.actorsPtr + (to<<shift)
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(schedActorsPtrOff)
	e.MovRbxRcx()
	e.ShlRbxImm8(actorSizeShift)
	e.AddRaxRbx()
	e.PushRax() // save actorPtr
	e.MovRdiRax()

	// tail = actor.mailboxTail
	e.MovRaxFromRdiDisp(actorMailboxTailOff)
	e.TestRaxRax()
	emptyAt := e.JzRel32()

	// non-empty: tail.next = msgPtr
	e.MovRdiRax()
	e.MovRaxRdx()
	e.MovMem64RdiDispRax(msgNextOff)
	e.PopRax()
	e.MovRdiRax()
	e.MovRaxRdx()
	e.MovMem64RdiDispRax(actorMailboxTailOff)
	afterAppendAt := e.JmpRel32()

	// empty: head=tail=msgPtr
	emptyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, emptyAt, emptyTo); err != nil {
		return err
	}
	e.PopRax()
	e.MovRdiRax()
	e.MovRaxRdx()
	e.MovMem64RdiDispRax(actorMailboxHeadOff)
	e.MovMem64RdiDispRax(actorMailboxTailOff)

	afterAppendTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, afterAppendAt, afterAppendTo); err != nil {
		return err
	}
	emitIncrementMailboxCount(e)
	emitAccountMailboxEnqueueInRdi(e)

	emitWakeActorIfBlockedOnUserMailboxInRdi(e)

	e.MovEaxEsi()
	e.Ret()
	overflowTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, overflowAt, overflowTo); err != nil {
		return err
	}
	e.PopRax()
	emitMessagePoolAllocationFailure(e)
	emitMessagePoolExhaustedReturn(e)
	budgetTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, budgetAt, budgetTo); err != nil {
		return err
	}
	emitAccountActorByteBackpressureInRdi(e)
	emitMailboxFullReturn(e)
	fullTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, fullAt, fullTo); err != nil {
		return err
	}
	emitAccountActorByteBackpressureInRdi(e)
	emitMailboxFullReturn(e)
	invalidTo := len(e.Buf)
	for _, invalidAt := range append(remoteInvalidAts, invalidAts...) {
		if err := x64.PatchRel32(e.Buf, invalidAt, invalidTo); err != nil {
			return err
		}
	}
	emitInvalidActorHandleReturn(e)
	doneTo := len(e.Buf)
	for _, doneAt := range doneAts {
		if err := x64.PatchRel32(e.Buf, doneAt, doneTo); err != nil {
			return err
		}
	}
	emitActorDoneReturn(e)
	return nil
}

func emitRemoteSendMsg(e *x64.Emitter) error {
	var failJumps []int

	e.PushRbp()
	e.MovRbpRsp()
	e.Emit(0x48, 0x83, 0xEC, 0x60)       // sub rsp, 96
	e.Emit(0x89, 0x7C, 0x24, 0x40)       // handle
	e.Emit(0x89, 0x74, 0x24, 0x44)       // value
	e.Emit(0x89, 0x54, 0x24, 0x48)       // tag
	e.Emit(0x44, 0x89, 0x54, 0x24, 0x50) // target epoch and generation

	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedNetFDOff)
	e.TestEaxEax()
	fdOK := e.JnzRel32()
	failJumps = append(failJumps, e.JmpRel32())
	fdOKTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, fdOK, fdOKTo); err != nil {
		return err
	}
	e.Emit(0x89, 0x44, 0x24, 0x4C) // fd

	emitActorWireControlFrame(e, 0, actorWireFrameSendMsg)
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedNodeIDOff)
	emitMovMem16RspDispAx(e, actorWireOffsetSrc)
	e.MovEaxFromRspDisp(0x40)
	e.Emit(0xC1, 0xE8, 0x10)
	e.Emit(0x83, 0xE0, 0x7F)
	emitMovMem16RspDispAx(e, actorWireOffsetDest)
	e.MovEaxFromRspDisp(0x40)
	emitMovMem16RspDispAx(e, actorWireOffsetActor)
	emitMovMem16RspDispImm16(e, actorWireOffsetSlots, 1)
	e.MovEaxFromRspDisp(0x48)
	emitMovMem32RspDispEax(e, actorWireOffsetTag)
	e.MovEaxFromRspDisp(0x44)
	emitMovMem32RspDispEax(e, actorWireOffsetValue)
	e.MovEaxFromRspDisp(0x50)
	if err := emitRelaySendIdentity(e, &failJumps); err != nil {
		return err
	}

	e.Emit(0x8B, 0x7C, 0x24, 0x4C)
	emitSendFrame(e)
	e.CmpEaxImm32(actorWireFrameSize)
	writeOK := e.JzRel32()
	failJumps = append(failJumps, e.JmpRel32())
	writeOKTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, writeOK, writeOKTo); err != nil {
		return err
	}

	e.MovEaxFromRspDisp(0x44)
	e.Leave()
	e.Ret()

	failTo := len(e.Buf)
	for _, at := range failJumps {
		if err := x64.PatchRel32(e.Buf, at, failTo); err != nil {
			return err
		}
	}
	e.MovEaxImm32(0xFFFFFFFF)
	e.Leave()
	e.Ret()
	return nil
}

func emitSendBegin(e *x64.Emitter, mailboxDepth uint32) error {
	// Args: rdi=to.low, rsi=to.high, rdx=tag, rcx=payload slot count.
	emitMovR10dEdx(e)
	emitMovR11dEcx(e)
	e.MovEaxEsi()
	e.CmpEaxImm32(actorRefLocalHighSlot)
	localAt := e.JzRel32()
	emitRelayTargetIdentity(e)
	e.Emit(0x41, 0x89, 0xc0) // mov r8d, eax
	remoteInvalidAts, err := emitDecodeRemoteActorRefInRdiRsiToLegacyHandleInEdi(e)
	if err != nil {
		return err
	}
	e.PushR10()
	e.PopRsi()
	e.PushR11()
	e.PopRdx()
	if err := emitRemoteSendBegin(e); err != nil {
		return err
	}
	localTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, localAt, localTo); err != nil {
		return err
	}
	invalidAts, err := emitDecodeLocalActorRefInRdiRsiToEcx(e)
	if err != nil {
		return err
	}

	doneAts := emitDoneActorCheckForReceiverInEcx(e)
	budgetAt := emitMailboxByteBudgetCheckForReceiverInEcx(e)
	fullAt := emitMailboxFullCheckForReceiverInEcx(e, mailboxDepth)
	e.PushR10()
	e.PushR11()

	overflowAt := emitCheckedMessagePoolAlloc(e)

	// msg.next = 0
	e.MovRdiRdx()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(msgNextOff)

	emitStoreLocalMessageSenderInRdx(e)

	// msg.tag and msg.count
	e.PopRax()
	e.MovMem32RdiDispEax(msgCountOff)
	e.PopRax()
	e.MovMem32RdiDispEax(msgTagOff)
	e.MovMem32RdiDispImm32(msgValueOff, 0)
	e.MovMem32RdiDispImm32(msgSystemKindOff, actorSystemKindUser)

	// sched.pendingMsg = msgPtr for send_slot calls.
	e.MovRdiR15()
	e.MovRaxRdx()
	e.MovMem64RdiDispRax(schedPendingMsgOff)

	// actorPtr = sched.actorsPtr + (to<<shift)
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(schedActorsPtrOff)
	e.MovRbxRcx()
	e.ShlRbxImm8(actorSizeShift)
	e.AddRaxRbx()
	e.PushRax()
	e.MovRdiRax()

	// tail = actor.mailboxTail
	e.MovRaxFromRdiDisp(actorMailboxTailOff)
	e.TestRaxRax()
	emptyAt := e.JzRel32()

	// non-empty: tail.next = msgPtr
	e.MovRdiRax()
	e.MovRaxRdx()
	e.MovMem64RdiDispRax(msgNextOff)
	e.PopRax()
	e.MovRdiRax()
	e.MovRaxRdx()
	e.MovMem64RdiDispRax(actorMailboxTailOff)
	afterAppendAt := e.JmpRel32()

	emptyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, emptyAt, emptyTo); err != nil {
		return err
	}
	e.PopRax()
	e.MovRdiRax()
	e.MovRaxRdx()
	e.MovMem64RdiDispRax(actorMailboxHeadOff)
	e.MovMem64RdiDispRax(actorMailboxTailOff)

	afterAppendTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, afterAppendAt, afterAppendTo); err != nil {
		return err
	}
	emitIncrementMailboxCount(e)
	emitAccountMailboxEnqueueInRdi(e)

	emitWakeActorIfBlockedOnUserMailboxInRdi(e)

	e.XorEaxEax()
	e.Ret()
	overflowTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, overflowAt, overflowTo); err != nil {
		return err
	}
	e.PopRax()
	e.PopRax()
	emitClearPendingMsg(e)
	emitMessagePoolAllocationFailure(e)
	emitMessagePoolExhaustedReturn(e)
	budgetTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, budgetAt, budgetTo); err != nil {
		return err
	}
	emitAccountActorByteBackpressureInRdi(e)
	emitMailboxFullReturn(e)
	fullTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, fullAt, fullTo); err != nil {
		return err
	}
	emitAccountActorByteBackpressureInRdi(e)
	emitMailboxFullReturn(e)
	invalidTo := len(e.Buf)
	for _, invalidAt := range append(remoteInvalidAts, invalidAts...) {
		if err := x64.PatchRel32(e.Buf, invalidAt, invalidTo); err != nil {
			return err
		}
	}
	emitInvalidActorHandleReturn(e)
	doneTo := len(e.Buf)
	for _, doneAt := range doneAts {
		if err := x64.PatchRel32(e.Buf, doneAt, doneTo); err != nil {
			return err
		}
	}
	emitActorDoneReturn(e)
	return nil
}

func emitRemoteSendBegin(e *x64.Emitter) error {
	// Args: rdi=wire target, rsi=tag, rdx=slot count, r8=target epoch and generation.
	// The pending message is not enqueued locally; send_commit serializes it as
	// actorwire FrameSendTyped.
	e.Emit(0x41, 0x50) // push r8
	e.PushRdi()
	e.PushRsi()
	e.PushRdx()

	overflowAt := emitCheckedMessagePoolAlloc(e)

	e.MovRdiRdx()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(msgNextOff)

	e.PopRax()
	e.MovMem32RdiDispEax(msgCountOff)
	e.PopRax()
	e.MovMem32RdiDispEax(msgTagOff)
	e.PopRax()
	e.MovMem32RdiDispEax(msgSenderOff)
	e.PopRax()
	e.MovMem32RdiDispEax(msgSenderHighOff)
	e.MovMem32RdiDispImm32(msgValueOff, 0)
	e.MovMem32RdiDispImm32(msgSystemKindOff, actorSystemKindUser)

	e.MovRdiR15()
	e.MovRaxRdx()
	e.MovMem64RdiDispRax(schedPendingMsgOff)
	e.XorEaxEax()
	e.Ret()
	overflowTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, overflowAt, overflowTo); err != nil {
		return err
	}
	e.PopRax()
	e.PopRax()
	e.PopRax()
	e.PopRax()
	emitClearPendingMsg(e)
	emitMessagePoolAllocationFailure(e)
	emitMessagePoolExhaustedReturn(e)
	return nil
}

func emitSendSlot(e *x64.Emitter) error {
	// Args: rdi=index, rsi=value.
	e.MovRaxRdi()
	e.ShlRaxImm8(3)
	e.AddRaxImm32(msgPayload0)
	e.MovRdiR15()
	e.MovRdxRax()
	e.MovRaxFromRdiDisp(schedPendingMsgOff)
	e.TestRaxRax()
	havePendingAt := e.JnzRel32()
	e.MovEaxImm32(0xFFFFFFFF)
	e.Ret()
	havePendingTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, havePendingAt, havePendingTo); err != nil {
		return err
	}
	e.AddRaxRdx()
	e.MovRdiRax()
	e.MovRaxRsi()
	e.MovMem64RdiDispRax(0)
	e.XorEaxEax()
	e.Ret()
	return nil
}

func emitSendCommit(e *x64.Emitter) error {
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(schedPendingMsgOff)
	e.TestRaxRax()
	havePendingAt := e.JnzRel32()
	e.MovEaxImm32(0xFFFFFFFF)
	e.Ret()
	havePendingTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, havePendingAt, havePendingTo); err != nil {
		return err
	}

	e.MovRdxRax()
	e.MovRdiRdx()
	// The full local reference can have bit 31 set in its slot and generation word.
	e.MovEaxFromRdiDisp(msgSenderHighOff)
	e.CmpEaxImm32(actorRefLocalHighSlot)
	localAt := e.JzRel32()
	e.MovEaxFromRdiDisp(msgSenderOff)
	e.Emit(0xA9, 0x00, 0x00, 0x00, 0x80) // test eax, remote-handle high bit
	remoteAt := e.JnzRel32()
	if err := x64.PatchRel32(e.Buf, localAt, len(e.Buf)); err != nil {
		return err
	}
	emitClearPendingMsg(e)
	e.Ret()
	remoteTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, remoteAt, remoteTo); err != nil {
		return err
	}
	return emitRemoteSendCommit(e)
}

func emitRemoteSendCommit(e *x64.Emitter) error {
	var failJumps []int

	e.PushRbp()
	e.MovRbpRsp()
	e.Emit(0x48, 0x83, 0xEC, 0x60)       // sub rsp, 96
	e.Emit(0x48, 0x89, 0x54, 0x24, 0x40) // msg ptr
	emitMovMem32RspDispEax(e, 0x48)      // target handle

	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedNetFDOff)
	e.TestEaxEax()
	fdOK := e.JnzRel32()
	failJumps = append(failJumps, e.JmpRel32())
	fdOKTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, fdOK, fdOKTo); err != nil {
		return err
	}
	e.Emit(0x89, 0x44, 0x24, 0x4C) // fd

	emitActorWireControlFrame(e, 0, actorWireFrameSendTyped)
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedNodeIDOff)
	emitMovMem16RspDispAx(e, actorWireOffsetSrc)
	e.MovEaxFromRspDisp(0x48)
	e.Emit(0xC1, 0xE8, 0x10)
	e.Emit(0x83, 0xE0, 0x7F)
	emitMovMem16RspDispAx(e, actorWireOffsetDest)
	e.MovEaxFromRspDisp(0x48)
	emitMovMem16RspDispAx(e, actorWireOffsetActor)

	e.Emit(0x48, 0x8B, 0x7C, 0x24, 0x40) // msg ptr
	e.MovEaxFromRdiDisp(msgCountOff)
	emitMovMem16RspDispAx(e, actorWireOffsetSlots)
	e.MovEaxFromRdiDisp(msgTagOff)
	emitMovMem32RspDispEax(e, actorWireOffsetTag)
	for slot := 0; slot < 8; slot++ {
		e.MovEaxFromRdiDisp(msgPayload0 + int32(slot*msgSlotSize))
		emitMovMem32RspDispEax(e, byte(actorWireOffsetValue+slot*4))
	}
	e.MovEaxFromRdiDisp(msgSenderHighOff)
	if err := emitRelaySendIdentity(e, &failJumps); err != nil {
		return err
	}

	e.Emit(0x8B, 0x7C, 0x24, 0x4C)
	emitSendFrame(e)
	e.CmpEaxImm32(actorWireFrameSize)
	writeOK := e.JzRel32()
	failJumps = append(failJumps, e.JmpRel32())
	writeOKTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, writeOK, writeOKTo); err != nil {
		return err
	}

	emitRecycleMessageNodeFromRspDisp(e, 0x40)
	e.MovRdiR15()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(schedPendingMsgOff)
	e.Leave()
	e.Ret()

	failTo := len(e.Buf)
	for _, at := range failJumps {
		if err := x64.PatchRel32(e.Buf, at, failTo); err != nil {
			return err
		}
	}
	emitRecycleMessageNodeFromRspDisp(e, 0x40)
	e.MovRdiR15()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(schedPendingMsgOff)
	e.MovEaxImm32(0xFFFFFFFF)
	e.Leave()
	e.Ret()
	return nil
}

func emitActorNetPump(
	e *x64.Emitter, nativePolicy bool, mailboxDepth uint32, patches *[]callPatch,
) error {
	var retJumps []int
	var netFailureJumps []int
	var successJumps []int

	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(128)

	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedNetFDOff)
	e.TestEaxEax()
	fdOK := e.JnzRel32()
	retJumps = append(retJumps, e.JmpRel32())
	fdOKTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, fdOK, fdOKTo); err != nil {
		return err
	}
	emitMovMem32RspDispEax(e, 0x40)      // pollfd.fd
	emitMovMem16RspDispImm16(e, 0x44, 1) // POLLIN
	emitMovMem16RspDispImm16(e, 0x46, 0) // revents
	emitLeaRdiRspDisp(e, 0x40)           // pollfd*
	e.Emit(0xBE, 0x01, 0x00, 0x00, 0x00) // nfds = 1
	e.Emit(0x31, 0xD2)                   // timeout = 0
	e.MovEaxImm32(linuxSysPoll)
	e.Syscall()
	e.TestEaxEax()
	pollNonNegativeAt := e.JgeRel32()
	retJumps = append(retJumps, e.JmpRel32())
	pollNonNegativeTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, pollNonNegativeAt, pollNonNegativeTo); err != nil {
		return err
	}
	e.TestEaxEax()
	pollReadyAt := e.JnzRel32()
	retJumps = append(retJumps, e.JmpRel32())
	pollReadyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, pollReadyAt, pollReadyTo); err != nil {
		return err
	}

	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedNetFDOff)
	e.MovEdiEax()
	emitLeaRsiRspDisp(e, 0)
	e.MovEdxImm32(actorWireFrameSize)
	e.MovEaxImm32(linuxSysRead)
	e.Syscall()
	e.CmpEaxImm32(actorWireFrameSize)
	frameReadAt := e.JzRel32()
	retJumps = append(retJumps, e.JmpRel32())
	frameReadTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, frameReadAt, frameReadTo); err != nil {
		return err
	}

	emitMovEaxRspDisp(e, actorWireOffsetMagic)
	e.CmpEaxImm32(actorWireMagic)
	magicOKAt := e.JzRel32()
	retJumps = append(retJumps, e.JmpRel32())
	magicOKTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, magicOKAt, magicOKTo); err != nil {
		return err
	}
	emitMovzxEaxWordRspDisp(e, actorWireOffsetVer)
	e.CmpEaxImm32(actorWireVersion)
	versionOKAt := e.JzRel32()
	retJumps = append(retJumps, e.JmpRel32())
	versionOKTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, versionOKAt, versionOKTo); err != nil {
		return err
	}
	emitMovzxEaxWordRspDisp(e, actorWireOffsetType)
	e.CmpEaxImm32(actorWireFrameSendI32)
	sendI32At := e.JzRel32()
	e.CmpEaxImm32(actorWireFrameSendMsg)
	sendMsgAt := e.JzRel32()
	e.CmpEaxImm32(actorWireFrameSendTyped)
	sendTypedAt := e.JzRel32()
	e.CmpEaxImm32(actorWireFrameNodeDown)
	nodeDownAt := e.JzRel32()
	e.CmpEaxImm32(actorWireFrameError)
	errorAt := e.JzRel32()
	var memberDownAt int
	if nativePolicy {
		e.CmpEaxImm32(actorWireFrameMemberDown)
		memberDownAt = e.JzRel32()
		for _, control := range []struct {
			tag  int32
			name string
		}{
			{actorWireFrameHelloAck, actorResumeNode},
			{actorWireFrameSpawn, actorNodeRequest},
			{actorWireFrameSpawnAck, actorNodeReply},
			{actorWireFrameMemberUp, actorNodeMembership},
			{actorWireMonitorCreate, actorMonitorReceive},
			{actorWireMonitorCancel, actorMonitorReceive},
			{actorWireMonitorDown, actorMonitorReceive},
		} {
			e.CmpEaxImm32(control.tag)
			skip := e.JnzRel32()
			e.MovRdiR15()
			emitLeaRsiRspDisp(e, 0)
			*patches = append(*patches, callPatch{at: e.CallRel32(), name: control.name})
			e.Leave()
			e.Ret()
			if err := x64.PatchRel32(e.Buf, skip, len(e.Buf)); err != nil {
				return err
			}
		}
	}
	retJumps = append(retJumps, e.JmpRel32())
	var memberDeparted int
	if nativePolicy {
		if err := x64.PatchRel32(e.Buf, memberDownAt, len(e.Buf)); err != nil {
			return err
		}
		e.MovRdiR15()
		emitLeaRsiRspDisp(e, 0)
		*patches = append(*patches, callPatch{at: e.CallRel32(), name: actorNodeMembership})
		e.TestEaxEax()
		retJumps = append(retJumps, e.JzRel32())
		emitMovMem32RspDispImm32(e, actorWireOffsetStatus, actorWireStatusDown)
		memberDeparted = e.JmpRel32()
	}

	nodeDownTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, nodeDownAt, nodeDownTo); err != nil {
		return err
	}
	if nativePolicy {
		e.MovRdiR15()
		e.MovEaxFromRdiDisp(schedNetRelayOff)
		e.TestEaxEax()
		legacyAt := e.JzRel32()
		emitLeaRsiRspDisp(e, 0)
		*patches = append(*patches, callPatch{at: e.CallRel32(), name: actorNodeDelivery})
		e.Leave()
		e.Ret()
		if err := x64.PatchRel32(e.Buf, legacyAt, len(e.Buf)); err != nil {
			return err
		}
		if err := x64.PatchRel32(e.Buf, memberDeparted, len(e.Buf)); err != nil {
			return err
		}
	}
	if err := emitDeliverRemoteMonitorNodeDownFromRspFrame(e); err != nil {
		return err
	}
	if err := emitDeliverRemoteLinkedNodeDownFromRspFrame(e); err != nil {
		return err
	}
	if nativePolicy {
		e.MovRdiR15()
		e.MovEaxFromRdiDisp(schedNetRelayOff)
		e.TestEaxEax()
		successJumps = append(successJumps, e.JnzRel32())
	}

	failureStatusTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, errorAt, failureStatusTo); err != nil {
		return err
	}
	emitMovEaxRspDisp(e, actorWireOffsetStatus)
	e.TestEaxEax()
	statusNonZeroAt := e.JnzRel32()
	e.MovEaxImm32(actorWireStatusDown)
	statusReadyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, statusNonZeroAt, statusReadyTo); err != nil {
		return err
	}
	e.MovRdiR15()
	e.MovMem32RdiDispEax(schedNetStatusOff)
	successJumps = append(successJumps, e.JmpRel32())

	sendI32To := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, sendI32At, sendI32To); err != nil {
		return err
	}
	e.XorEaxEax()
	emitMovMem32RspDispEax(e, 0x4C) // normalized tag
	e.MovEaxImm32(1)
	emitMovMem32RspDispEax(e, 0x50) // normalized payload slot count
	sendI32NormalizedAt := e.JmpRel32()

	sendMsgTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, sendMsgAt, sendMsgTo); err != nil {
		return err
	}
	emitMovEaxRspDisp(e, actorWireOffsetTag)
	emitMovMem32RspDispEax(e, 0x4C)
	e.MovEaxImm32(1)
	emitMovMem32RspDispEax(e, 0x50)
	sendMsgNormalizedAt := e.JmpRel32()

	sendTypedTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, sendTypedAt, sendTypedTo); err != nil {
		return err
	}
	emitMovEaxRspDisp(e, actorWireOffsetTag)
	emitMovMem32RspDispEax(e, 0x4C)
	emitMovzxEaxWordRspDisp(e, actorWireOffsetSlots)
	emitMovMem32RspDispEax(e, 0x50)

	normalizedTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, sendI32NormalizedAt, normalizedTo); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, sendMsgNormalizedAt, normalizedTo); err != nil {
		return err
	}

	emitMovzxEaxWordRspDisp(e, actorWireOffsetActor)
	e.CmpEaxImm32(maxActors - 1)
	retJumps = append(retJumps, e.JaRel32())
	emitMovMem32RspDispEax(e, 0x48) // actor id
	if nativePolicy {
		e.MovRdiR15()
		emitLeaRsiRspDisp(e, 0)
		*patches = append(*patches, callPatch{at: e.CallRel32(), name: actorDecodeSender})
		e.TestRaxRax()
		retJumps = append(retJumps, e.JzRel32())
		e.MovMem64RspDispRax(0x58) // sender identity
		e.MovRdiR15()
		e.MovEaxFromRdiDisp(schedNetRelayOff)
		e.TestEaxEax()
		legacyAt := e.JzRel32()
		e.MovEaxFromRspDisp(0x48)
		e.MovEcxEax()
		budgetAt := emitMailboxByteBudgetCheckForReceiverInEcx(e)
		fullAt := emitMailboxFullCheckForReceiverInEcx(e, mailboxDepth)
		admittedAt := e.JmpRel32()
		for _, at := range []int{budgetAt, fullAt} {
			if err := x64.PatchRel32(e.Buf, at, len(e.Buf)); err != nil {
				return err
			}
		}
		emitAccountActorByteBackpressureInRdi(e)
		successJumps = append(successJumps, e.JmpRel32())
		for _, at := range []int{legacyAt, admittedAt} {
			if err := x64.PatchRel32(e.Buf, at, len(e.Buf)); err != nil {
				return err
			}
		}
	}

	overflowAt := emitCheckedMessagePoolAlloc(e)
	netFailureJumps = append(netFailureJumps, overflowAt)

	e.MovRdiRdx()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(msgNextOff)
	if nativePolicy {
		e.MovRaxFromRspDisp(0x58)
		e.MovMem32RdiDispEax(msgSenderOff)
		e.Emit(0x48, 0xc1, 0xe8, 0x20) // shr rax, 32
		e.MovMem32RdiDispEax(msgSenderHighOff)
	} else {
		emitMovzxEaxWordRspDisp(e, actorWireOffsetSrc)
		e.Emit(0xC1, 0xE0, 0x10)             // shl eax, 16
		e.Emit(0x0D, 0x00, 0x00, 0x00, 0x80) // or eax, remote handle bit
		e.MovMem32RdiDispEax(msgSenderOff)
		e.MovMem32RdiDispImm32(msgSenderHighOff, 0)
	}
	emitMovEaxRspDisp(e, actorWireOffsetValue)
	e.MovMem32RdiDispEax(msgValueOff)
	for slot := 0; slot < 8; slot++ {
		emitMovEaxRspDisp(e, byte(actorWireOffsetValue+slot*4))
		e.MovMem32RdiDispEax(msgPayload0 + int32(slot*msgSlotSize))
	}
	emitMovEaxRspDisp(e, 0x4C)
	e.MovMem32RdiDispEax(msgTagOff)
	emitMovEaxRspDisp(e, 0x50)
	e.MovMem32RdiDispEax(msgCountOff)
	e.MovMem32RdiDispImm32(msgSystemKindOff, actorSystemKindUser)

	e.MovRdiR15()
	e.MovRaxFromRdiDisp(schedActorsPtrOff)
	emitMovEaxRspDisp(e, 0x48)
	e.Emit(0x48, 0x89, 0xC3) // mov rbx, rax
	e.ShlRbxImm8(actorSizeShift)
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(schedActorsPtrOff)
	e.AddRaxRbx()
	e.PushRax()
	e.MovRdiRax()

	e.MovRaxFromRdiDisp(actorMailboxTailOff)
	e.TestRaxRax()
	emptyAt := e.JzRel32()
	e.MovRdiRax()
	e.MovRaxRdx()
	e.MovMem64RdiDispRax(msgNextOff)
	e.PopRax()
	e.MovRdiRax()
	e.MovRaxRdx()
	e.MovMem64RdiDispRax(actorMailboxTailOff)
	appendedAt := e.JmpRel32()

	emptyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, emptyAt, emptyTo); err != nil {
		return err
	}
	e.PopRax()
	e.MovRdiRax()
	e.MovRaxRdx()
	e.MovMem64RdiDispRax(actorMailboxHeadOff)
	e.MovMem64RdiDispRax(actorMailboxTailOff)

	appendedTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, appendedAt, appendedTo); err != nil {
		return err
	}
	emitIncrementMailboxCount(e)
	emitAccountMailboxEnqueueInRdi(e)
	emitWakeActorIfBlockedOnUserMailboxInRdi(e)
	e.MovRdiRdx()
	emitMovEaxRspDisp(e, 0x4C)
	e.MovMem32RdiDispEax(msgTagOff)
	emitMovEaxRspDisp(e, 0x50)
	e.MovMem32RdiDispEax(msgCountOff)
	successJumps = append(successJumps, e.JmpRel32())

	netFailureTo := len(e.Buf)
	for _, at := range netFailureJumps {
		if err := x64.PatchRel32(e.Buf, at, netFailureTo); err != nil {
			return err
		}
	}
	emitMessagePoolAllocationFailure(e)
	e.MovRdiR15()
	if nativePolicy {
		e.MovEaxFromRdiDisp(schedNetRelayOff)
		e.TestEaxEax()
		successJumps = append(successJumps, e.JnzRel32())
	}
	e.MovMem32RdiDispImm32(schedNetStatusOff, actorWireStatusDown)
	successJumps = append(successJumps, e.JmpRel32())

	retTo := len(e.Buf)
	for _, at := range retJumps {
		if err := x64.PatchRel32(e.Buf, at, retTo); err != nil {
			return err
		}
	}
	e.XorEaxEax()
	e.Leave()
	e.Ret()

	successTo := len(e.Buf)
	for _, at := range successJumps {
		if err := x64.PatchRel32(e.Buf, at, successTo); err != nil {
			return err
		}
	}
	e.MovEaxImm32(1)
	e.Leave()
	e.Ret()
	return nil
}

func emitActorNetPumpNoop(e *x64.Emitter) error {
	e.XorEaxEax()
	e.Ret()
	return nil
}
