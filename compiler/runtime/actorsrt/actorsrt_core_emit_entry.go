package actorsrt

import (
	"fmt"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/backend/x64abi"
)

func emitEntry(
	e *x64.Emitter,
	mainSymbol string,
	sysMmap uint32,
	sysMunmap uint32,
	mapFlags uint32,
	shadowStackSwitch bool,
	stackBytes int32,
	nativePolicy bool,
	clockMode actorClockMode,
	mailboxBytes uint32,
	mailboxDepth uint32,
	actorLimit int32,
	workerLimit int,
	owned *ownedMailboxEmitterV2,
	stackFault *actorStackFault,
	callPatches *[]callPatch,
	leaPatches *[]leaPatch,
) error {
	// Allocate scheduler + actor slots.
	headerBytes := int32(schedSize)
	realClock := clockMode == actorClockMonotonic
	darwin := sysMmap == darwinLibraryCall
	sysExit := actorProcessExitSyscall(darwin)
	workerLocal := nativePolicy && shadowStackSwitch
	if workerLocal {
		headerBytes = linuxReactorWorkerOff + linuxWorkerBytes
	} else if realClock {
		headerBytes += actorClockStateBytes
	}
	// The legacy remote notification table still addresses its first 128 slots.
	reservedSlots := max(int32(maxActors), actorLimit)
	bytes := reservedSlots*actorSize + headerBytes
	if workerLocal {
		bytes += reservedSlots * linuxActorTurnBytes
	}
	emitMmapAnon(e, bytes, sysMmap, mapFlags)
	if sysMmap == x64abi.LinuxSysV().SysMmap {
		// The scheduler and turn tables use only the active slots. Keep
		// base pages so one write cannot fault in a huge page of unused slots.
		e.SparseMetadataNoHugePagesV10c()
	}
	if err := emitCheckUnixActorMapping(e, darwin); err != nil {
		return err
	}
	e.MovR15Rax()
	if workerLocal {
		if err := emitBindLinuxMainActorWorker(e); err != nil {
			return err
		}
	}
	if stackFault != nil {
		if err := stackFault.install(sysMmap, mapFlags, leaPatches); err != nil {
			return err
		}
	}

	// sched.actorsPtr = sched + schedSize
	e.MovRdiR15()
	e.AddRdiImm32(headerBytes)
	e.MovRaxRdi()
	e.MovRdiR15()
	e.MovMem64RdiDispRax(schedActorsPtrOff)
	if workerLocal {
		e.AddRaxImm32(reservedSlots * actorSize)
		e.MovMem64RdiDispRax(schedTurnTableOff)
	}

	e.MovMem32RdiDispImm32(schedCapacityOff, min(int32(maxActors), actorLimit))
	e.MovMem32RdiDispImm32(schedCountOff, 1)
	e.MovMem32RdiDispImm32(schedCurrentIdxOff, 0)
	e.MovMem32RdiDispImm32(schedGroupCountOff, 0)
	e.MovMem32RdiDispImm32(schedCloseGroupOff, 0)
	e.MovMem32RdiDispImm32(schedCurrentGroupOff, 0)
	e.MovMem32RdiDispImm32(schedSpawnGroupOff, 0)
	e.MovMem32RdiDispImm32(schedTimeMsOff, 0)
	e.MovMem32RdiDispImm32(schedNetFDOff, 0)
	e.MovMem32RdiDispImm32(schedNodeIDOff, 0)
	e.MovMem32RdiDispImm32(schedNetStatusOff, 1)
	e.MovMem32RdiDispImm32(schedRuntimeClosingOff, 0)
	if shadowStackSwitch {
		e.XorEaxEax()
		e.MovMem64RdiDispRax(schedShadowTokenOff)
	}
	e.MovMem32RdiDispImm32(schedMonitorNextIDOff, 1)
	e.MovMem32RdiDispImm32(schedMonitorCountOff, 0)
	if realClock {
		emitXorEsiEsi(e)
		if stackFault != nil {
			e.Emit(0xbe, 0x01, 0x00, 0x00, 0x00) // mov esi, 1: own interrupt signals
		}
		if err := emitActorClockCall(e, actorClockInit, sysExit, callPatches); err != nil {
			return err
		}
	}

	// Message pool
	emitMmapAnon(e, int32(mailboxBytes), sysMmap, mapFlags)
	if err := emitCheckUnixActorMapping(e, darwin); err != nil {
		return err
	}
	e.MovRdiR15()
	e.MovMem64RdiDispRax(schedMsgBaseOff)
	e.MovMem64RdiDispRax(schedMsgBumpOff)
	e.AddRaxImm32(int32(mailboxBytes))
	e.MovMem64RdiDispRax(schedMsgEndOff)
	e.XorEaxEax()
	e.MovMem64RdiDispRax(schedMsgFreeOff)
	emitInitSchedulerMessagePoolCounters(e, mailboxBytes)
	if owned != nil {
		if err := owned.mapRows(sysMmap, mapFlags); err != nil {
			return err
		}
	}

	// Runtime-owned system event pool, physically separate from user messages.
	emitMmapAnon(e, systemEventPoolSize, sysMmap, mapFlags)
	if err := emitCheckUnixActorMapping(e, darwin); err != nil {
		return err
	}
	e.MovRdiR15()
	e.MovMem64RdiDispRax(schedSystemEventBaseOff)
	e.MovMem64RdiDispRax(schedSystemEventBumpOff)
	e.AddRaxImm32(systemEventPoolSize)
	e.MovMem64RdiDispRax(schedSystemEventEndOff)
	e.XorEaxEax()
	e.MovMem64RdiDispRax(schedSystemEventFreeOff)
	emitInitSchedulerSystemEventPoolCounters(e)

	// actor0 = sched.actorsPtr + 0
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(schedActorsPtrOff)
	e.MovRdxRax() // actor0 ptr in rdx
	e.MovRdiRdx()

	// actor0.status = ready
	e.MovMem32RdiDispImm32(actorStatusOff, statusReady)
	// actor0.entryID = hash(main symbol)
	e.MovMem32RdiDispImm32(actorEntryIDOff, int32(fnv1a32(mainSymbol)))
	e.MovMem32RdiDispImm32(actorGenerationOff, actorGenerationInitial)
	e.MovMem32RdiDispImm32(actorTrapExitOff, 0)
	e.MovMem32RdiDispImm32(actorLinkCountOff, 0)
	// actor0.mailbox = empty
	e.XorEaxEax()
	e.MovMem64RdiDispRax(actorMailboxHeadOff)
	e.MovMem64RdiDispRax(actorMailboxTailOff)
	e.MovMem32RdiDispImm32(actorLastSenderOff, 0)
	e.MovMem32RdiDispImm32(actorExitCodeOff, 0)
	e.MovMem32RdiDispImm32(actorTaskCountOff, 0)
	e.MovMem32RdiDispImm32(actorTaskGroupOff, 0)
	e.MovMem32RdiDispImm32(actorMailboxCountOff, 0)
	emitInitActorByteCountersInRdi(e, mailboxDepth)
	emitInitActorSystemMailboxInRdi(e)
	for i := 0; i < maxActorStateSlots; i++ {
		e.MovMem32RdiDispImm32(actorStateSlot0Off+int32(i*4), 0)
	}

	// Allocate actor0 stack and initialize its starting context. initRsp is in rcx.
	e.PushRdx()
	e.MovRdiRdx()
	if err := emitInitActorStack(
		e,
		sysMmap,
		mapFlags,
		shadowStackSwitch,
		stackBytes,
		leaPatches,
		nil,
	); err != nil {
		return err
	}
	if shadowStackSwitch {
		if err := emitInitActorShadowStackForSavedActor(e, sysMunmap, true, nil); err != nil {
			return err
		}
	}
	e.PopRdx()
	// Store actor0.rsp = initRsp
	e.MovRdiRdx()
	e.MovRaxRcx()
	e.MovMem64RdiDispRax(actorRspOff)
	e.MovMem64RdiDispRax(actorStackInitRspOff)
	if nativePolicy {
		return emitEnterActorScheduler(
			e, clockMode, workerLocal, workerLocal && owned == nil, workerLimit, sysExit, callPatches,
		)
	}
	e.MovMem32RdiDispImm32(actorStatusOff, statusRunning)

	// Switch to actor0 to start execution.
	if shadowStackSwitch {
		e.MovRsiRdx()
		e.MovRdiRdx()
		e.MovRdxFromRdiDisp(actorShadowTokenOff)
		e.MovRaxR15()
		e.AddRaxImm32(schedShadowTokenOff)
		e.MovRcxRax()
		e.MovRdiR15()
		e.AddRdiImm32(schedRspOff)
	} else {
		e.MovRdiR15()
		e.AddRdiImm32(schedRspOff)
		e.MovRaxRdx()
		e.MovRsiRax()
	}
	at := e.CallRel32()
	*callPatches = append(*callPatches, callPatch{at: at, name: "__tetra_switch_to"})

	// Scheduler loop.
	loopStart := len(e.Buf)
	if err := emitTrimDoneActorStacks(e, sysMunmap, shadowStackSwitch, stackBytes); err != nil {
		return err
	}

	// Load count into ecx.
	e.MovRdiR15()
	e.MovEcxFromRdiDisp(schedCountOff)
	// candidate = currentIdx (eax)
	e.MovEaxFromRdiDisp(schedCurrentIdxOff)
	// tries = count (edx)
	e.MovEdxEcx()
	e.TestEdxEdx()
	noReadyAt := e.JzRel32()

	tryLoop := len(e.Buf)
	e.MovRdiR15()
	e.MovEcxFromRdiDisp(schedCountOff)
	// candidate++
	e.AddEaxImm32(1)
	// if candidate == count => candidate = 0
	e.CmpEaxEcx()
	skipWrapAt := e.JnzRel32()
	e.MovEaxImm32(0)
	skipWrapTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, skipWrapAt, skipWrapTo); err != nil {
		return err
	}

	// Save candidate index.
	e.PushRax()

	// actorPtr = sched.actorsPtr + candidate<<actorSizeShift
	e.MovEcxEax()
	e.MovRbxRcx()
	e.ShlRbxImm8(actorSizeShift)
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(schedActorsPtrOff)
	e.AddRaxRbx()
	e.MovRdiRax()
	// status = actor.status
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusReady)
	readyAt := e.JzRel32()
	e.CmpEaxImm32(statusStarting)
	startingAt := e.JzRel32()
	e.CmpEaxImm32(statusStopping)
	stoppingAt := e.JzRel32()
	e.CmpEaxImm32(statusSleeping)
	sleepingAt := e.JzRel32()
	e.CmpEaxImm32(statusBlocked)
	blockedAt := e.JzRel32()
	e.CmpEaxImm32(statusWaiting)
	waitingAt := e.JzRel32()
	notReadyAt := e.JmpRel32()

	// Stop requests become terminal during the scheduler scan, after one
	// observable stopping window for lifecycle status queries.
	stoppingTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, stoppingAt, stoppingTo); err != nil {
		return err
	}
	// explicit-v2 owners leave a stopped actor's mailbox before terminal state
	emitSendTypedOwnedStoppingDrainV2(e)
	e.MovMem32RdiDispImm32(actorStatusOff, statusDone)
	stoppingDoneAt := e.JmpRel32()

	// Sleeping actors become ready when their group is canceled.
	sleepingTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, sleepingAt, sleepingTo); err != nil {
		return err
	}
	e.PushRdi()
	e.MovEaxFromRdiDisp(actorTaskGroupOff)
	e.TestEaxEax()
	hasGroupAt := e.JnzRel32()
	e.PopRdi()
	noGroupCheckWakeAt := e.JmpRel32()

	hasGroupTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, hasGroupAt, hasGroupTo); err != nil {
		return err
	}
	e.MovEdiEax()
	groupStatePtrFromEdi(e)
	e.MovEaxFromRdiDisp(0)
	e.CmpEaxImm32(taskGroupCanceled)
	canceledAt := e.JzRel32()
	e.PopRdi()
	notCanceledCheckWakeAt := e.JmpRel32()

	canceledTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, canceledAt, canceledTo); err != nil {
		return err
	}
	e.PopRdi()
	e.MovMem32RdiDispImm32(actorStatusOff, statusReady)
	canceledReadyAt := e.JmpRel32()

	// Sleeping actors also become ready once the logical clock reaches wake_at.
	checkWakeTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, noGroupCheckWakeAt, checkWakeTo); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, notCanceledCheckWakeAt, checkWakeTo); err != nil {
		return err
	}
	e.PushRdi()
	e.MovEaxFromRspDisp(8)
	actorWakeAtPtrFromEaxToRdi(e)
	e.MovEcxFromRdiDisp(0)
	e.PopRdi()
	e.PushRdi()
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedTimeMsOff)
	e.PopRdi()
	e.CmpEaxEcx()
	dueAt := e.JaeRel32()
	notDueAt := e.JmpRel32()

	dueTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, dueAt, dueTo); err != nil {
		return err
	}
	e.MovMem32RdiDispImm32(actorStatusOff, statusReady)
	dueReadyAt := e.JmpRel32()

	// Timed receive waiters become ready once their deadline is due.
	blockedTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, blockedAt, blockedTo); err != nil {
		return err
	}
	blockedReadyAts, blockedNotReadyAts, err := emitBlockedDeadlineWakeCheck(e)
	if err != nil {
		return err
	}

	// Task join waiters become ready when the target is done.
	waitingTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, waitingAt, waitingTo); err != nil {
		return err
	}
	waitReadyAts, waitNotReadyAts, err := emitWaitingTaskWakeCheck(e)
	if err != nil {
		return err
	}

	// Ready: restore candidate index and run it.
	readyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, readyAt, readyTo); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, startingAt, readyTo); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, canceledReadyAt, readyTo); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, dueReadyAt, readyTo); err != nil {
		return err
	}
	for _, at := range blockedReadyAts {
		if err := x64.PatchRel32(e.Buf, at, readyTo); err != nil {
			return err
		}
	}
	for _, at := range waitReadyAts {
		if err := x64.PatchRel32(e.Buf, at, readyTo); err != nil {
			return err
		}
	}
	e.PopRax()

	// sched.currentIdx = candidate
	e.MovRdiR15()
	e.MovMem32RdiDispEax(schedCurrentIdxOff)

	// actorPtr = sched.actorsPtr + candidate<<actorSizeShift
	e.MovEcxEax()
	e.MovRbxRcx()
	e.ShlRbxImm8(actorSizeShift)
	e.MovRaxFromRdiDisp(schedActorsPtrOff)
	e.AddRaxRbx()
	e.PushRax()
	e.MovRdiRax()
	e.MovEdxFromRdiDisp(actorTaskGroupOff)
	e.MovEaxEdx()
	e.MovRdiR15()
	e.MovMem32RdiDispEax(schedCurrentGroupOff)
	e.PopRax()
	e.PushRax()
	e.MovRdiRax()
	storeActorSavedGroupForActorPtrInRdiGroupInRdx(
		e,
		actorSavedGroupFrameOffset(shadowStackSwitch),
	)
	e.PopRax()
	e.PushRax()
	e.MovRdiRax()
	e.MovMem32RdiDispImm32(actorStatusOff, statusRunning)
	e.PopRax()

	// switch_to(&sched.rsp, &actor.rsp)
	if shadowStackSwitch {
		e.MovRsiRax()
		e.MovRdiRax()
		e.MovRdxFromRdiDisp(actorShadowTokenOff)
		e.MovRaxR15()
		e.AddRaxImm32(schedShadowTokenOff)
		e.MovRcxRax()
		e.MovRdiR15()
		e.AddRdiImm32(schedRspOff)
	} else {
		e.MovRdiR15()
		e.AddRdiImm32(schedRspOff)
		e.MovRsiRax()
	}
	at = e.CallRel32()
	*callPatches = append(*callPatches, callPatch{at: at, name: "__tetra_switch_to"})
	backAt := e.JmpRel32()

	// Not ready: restore candidate and continue loop.
	notReadyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notReadyAt, notReadyTo); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, stoppingDoneAt, notReadyTo); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, notDueAt, notReadyTo); err != nil {
		return err
	}
	for _, at := range blockedNotReadyAts {
		if err := x64.PatchRel32(e.Buf, at, notReadyTo); err != nil {
			return err
		}
	}
	for _, at := range waitNotReadyAts {
		if err := x64.PatchRel32(e.Buf, at, notReadyTo); err != nil {
			return err
		}
	}
	e.PopRax()
	e.AddEdxImm32(-1)
	e.TestEdxEdx()
	noReadyAt2 := e.JzRel32()
	jmpTry := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, jmpTry, tryLoop); err != nil {
		return err
	}

	// No ready actors: advance logical time to the next sleeping actor.
	noReadyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, noReadyAt, noReadyTo); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, noReadyAt2, noReadyTo); err != nil {
		return err
	}
	at = e.CallRel32()
	*callPatches = append(
		*callPatches,
		callPatch{at: at, name: "__tetra_actor_net_pump"},
	)
	e.TestEaxEax()
	noNetworkWorkAt := e.JzRel32()
	networkLoopAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, networkLoopAt, loopStart); err != nil {
		return err
	}
	noNetworkWorkTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, noNetworkWorkAt, noNetworkWorkTo); err != nil {
		return err
	}
	if err := emitAdvanceClockToNextSleepingWake(e, loopStart); err != nil {
		return err
	}
	if err := emitMarkRuntimeClosingAndWakeSystemWaiters(e, loopStart); err != nil {
		return err
	}

	// Patch loop-back.
	if err := x64.PatchRel32(e.Buf, backAt, loopStart); err != nil {
		return err
	}

	// drain remaining explicit-v2 payloads before the root coordinator
	emitSendTypedOwnedProcessDrainV2(e)
	emitActorRootExit(e)
	return nil
}

func emitActorRootExit(e *x64.Emitter) {
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(schedActorsPtrOff)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(actorExitCodeOff)
	e.Ret()
}

func emitSwitchTo(e *x64.Emitter, shadowStackSwitch bool) error {
	if shadowStackSwitch {
		return emitShadowStackSwitchTo(e)
	}
	// Signature:
	//   __tetra_switch_to(fromRspPtr: ptr, toRspPtr: ptr)
	//
	// Saves callee-saved regs by pushing them, stores rsp into *fromRspPtr,
	// then restores rsp from *toRspPtr and pops regs + ret.
	e.PushRbx()
	e.PushRbp()
	e.PushR12()
	e.PushR13()
	e.PushR14()
	e.PushR15()

	// *from = rsp
	e.MovMem64RdiDispRsp(0)
	// rsp = *to
	e.MovRdiRsi()
	e.MovRspFromRdiDisp(0)

	e.PopR15()
	e.PopR14()
	e.PopR13()
	e.PopR12()
	e.PopRbp()
	e.PopRbx()
	e.Ret()
	return nil
}

func emitShadowStackSwitchTo(e *x64.Emitter) error {
	// Signature:
	//   __tetra_switch_to(
	//       fromRspPtr: ptr,
	//       toRspPtr: ptr,
	//       toRestoreToken: ptr,
	//       fromRestoreTokenPtr: ptr,
	//   )
	//
	// The normal-stack frame is r14,r13,r12,rbp,rbx,resume_rip. The
	// process-local scheduler pointer in r15 stays authenticated by the only
	// Linux scheduler thread and never enters an Actor-owned frame.
	e.SubRspImm32(48)
	e.Emit(0x4c, 0x89, 0x34, 0x24)       // mov [rsp+0],r14
	e.Emit(0x4c, 0x89, 0x6c, 0x24, 0x08) // mov [rsp+8],r13
	e.Emit(0x4c, 0x89, 0x64, 0x24, 0x10) // mov [rsp+16],r12
	e.Emit(0x48, 0x89, 0x6c, 0x24, 0x18) // mov [rsp+24],rbp
	e.Emit(0x48, 0x89, 0x5c, 0x24, 0x20) // mov [rsp+32],rbx
	resumeAddressPatch := e.LeaRaxRipDisp()
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x28) // mov [rsp+40],rax
	e.MovMem64RdiDispRsp(0)

	// CALL placed the caller's continuation on the outgoing shadow stack.
	// SAVEPREVSSP writes its restore token at outgoing_ssp-8.
	e.Emit(0xf3, 0x48, 0x0f, 0x1e, 0xc8) // rdsspq rax
	e.AddRaxImm32(-8)
	e.Emit(0x48, 0x89, 0x01) // mov [rcx],rax
	e.Emit(
		0xf3, 0x0f, 0x01, 0x2a, // rstorssp [rdx]
		0xf3, 0x0f, 0x01, 0xea, // saveprevssp
	)

	e.MovRdiRsi()
	e.MovRspFromRdiDisp(0)
	e.Emit(0x4c, 0x8b, 0x34, 0x24)       // mov r14,[rsp+0]
	e.Emit(0x4c, 0x8b, 0x6c, 0x24, 0x08) // mov r13,[rsp+8]
	e.Emit(0x4c, 0x8b, 0x64, 0x24, 0x10) // mov r12,[rsp+16]
	e.Emit(0x48, 0x8b, 0x6c, 0x24, 0x18) // mov rbp,[rsp+24]
	e.Emit(0x48, 0x8b, 0x5c, 0x24, 0x20) // mov rbx,[rsp+32]
	e.Emit(0x48, 0x8b, 0x44, 0x24, 0x28) // mov rax,[rsp+40]
	e.AddRspImm32(48)
	e.Emit(0xff, 0xe0) // jmp rax

	resume := len(e.Buf)
	e.Ret()
	return x64.PatchRel32(e.Buf, resumeAddressPatch, resume)
}

func emitAdvanceClockToNextSleepingWake(e *x64.Emitter, loopStart int) error {
	e.MovRdiR15()
	e.MovEcxFromRdiDisp(schedCountOff)
	e.XorEaxEax()
	e.MovEdxImm32(0x7fffffff)

	scanStart := len(e.Buf)
	e.CmpEaxEcx()
	scanDoneAt := e.JaeRel32()
	e.PushRax()
	e.PushRcx()

	e.MovEcxEax()
	e.MovRbxRcx()
	e.ShlRbxImm8(actorSizeShift)
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(schedActorsPtrOff)
	e.AddRaxRbx()
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusSleeping)
	eligibleSleepingAt := e.JzRel32()
	e.CmpEaxImm32(statusBlocked)
	eligibleBlockedAt := e.JzRel32()
	e.CmpEaxImm32(statusWaiting)
	eligibleWaitingAt := e.JzRel32()
	notEligibleAt := e.JmpRel32()

	eligibleTo := len(e.Buf)
	for _, at := range []int{eligibleSleepingAt, eligibleBlockedAt, eligibleWaitingAt} {
		if err := x64.PatchRel32(e.Buf, at, eligibleTo); err != nil {
			return err
		}
	}
	e.MovEaxFromRspDisp(8)
	actorWakeAtPtrFromEaxToRdi(e)
	e.MovEaxFromRdiDisp(0)
	e.TestEaxEax()
	noWakeAt := e.JzRel32()
	e.CmpEaxEdx()
	notEarlierAt := e.JaeRel32()
	e.MovEdxEax()

	continueTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notEligibleAt, continueTo); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, noWakeAt, continueTo); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, notEarlierAt, continueTo); err != nil {
		return err
	}
	e.PopRcx()
	e.PopRax()
	e.AddEaxImm32(1)
	nextAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, nextAt, scanStart); err != nil {
		return err
	}

	scanDoneTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, scanDoneAt, scanDoneTo); err != nil {
		return err
	}
	e.MovEaxEdx()
	e.CmpEaxImm32(0x7fffffff)
	noSleepingAt := e.JzRel32()
	e.MovRdiR15()
	e.MovMem32RdiDispEax(schedTimeMsOff)
	loopAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, loopAt, loopStart); err != nil {
		return err
	}

	noSleepingTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, noSleepingAt, noSleepingTo); err != nil {
		return err
	}
	return nil
}

func emitMarkRuntimeClosingAndWakeSystemWaiters(e *x64.Emitter, loopStart int) error {
	e.MovRdiR15()
	e.MovMem32RdiDispImm32(schedRuntimeClosingOff, 1)
	e.MovEcxFromRdiDisp(schedCountOff)
	e.XorEaxEax()
	e.XorEdxEdx()

	scanStart := len(e.Buf)
	e.CmpEaxEcx()
	doneAt := e.JaeRel32()
	e.PushRax()
	e.PushRcx()

	e.MovEcxEax()
	e.MovRbxRcx()
	e.ShlRbxImm8(actorSizeShift)
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(schedActorsPtrOff)
	e.AddRaxRbx()
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusBlocked)
	notSystemWaiterAt := e.JnzRel32()
	e.MovEaxFromRdiDisp(actorWaitKindOff)
	e.CmpEaxImm32(actorWaitKindSystem)
	notSystemWaitKindAt := e.JnzRel32()
	e.MovMem32RdiDispImm32(actorStatusOff, statusReady)
	e.MovMem32RdiDispImm32(actorWaitKindOff, actorWaitKindNone)
	e.AddEdxImm32(1)

	continueTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notSystemWaiterAt, continueTo); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, notSystemWaitKindAt, continueTo); err != nil {
		return err
	}
	e.PopRcx()
	e.PopRax()
	e.AddEaxImm32(1)
	nextAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, nextAt, scanStart); err != nil {
		return err
	}

	doneTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, doneAt, doneTo); err != nil {
		return err
	}
	e.TestEdxEdx()
	noSystemWaitersAt := e.JzRel32()
	loopAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, loopAt, loopStart); err != nil {
		return err
	}
	noSystemWaitersTo := len(e.Buf)
	return x64.PatchRel32(e.Buf, noSystemWaitersAt, noSystemWaitersTo)
}

func emitBlockedDeadlineWakeCheck(e *x64.Emitter) ([]int, []int, error) {
	// Candidate actor index is saved at rsp+0 by the scheduler scan.
	e.MovEaxFromRspDisp(0)
	actorPtrFromEaxToRdi(e)
	e.MovEaxFromRdiDisp(actorTaskGroupOff)
	e.TestEaxEax()
	noGroupAt := e.JzRel32()
	e.MovEdiEax()
	groupStatePtrFromEdi(e)
	e.MovEaxFromRdiDisp(0)
	e.CmpEaxImm32(taskGroupCanceled)
	canceledAt := e.JzRel32()

	deadlineCheckTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, noGroupAt, deadlineCheckTo); err != nil {
		return nil, nil, err
	}
	e.MovEaxFromRspDisp(0)
	actorWakeAtPtrFromEaxToRdi(e)
	e.MovEcxFromRdiDisp(0)
	e.MovEaxEcx()
	e.TestEaxEax()
	noDeadlineAt := e.JzRel32()
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedTimeMsOff)
	e.CmpEaxEcx()
	dueAt := e.JaeRel32()
	notDueAt := e.JmpRel32()

	dueTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, canceledAt, dueTo); err != nil {
		return nil, nil, err
	}
	if err := x64.PatchRel32(e.Buf, dueAt, dueTo); err != nil {
		return nil, nil, err
	}
	e.MovEaxFromRspDisp(0)
	actorPtrFromEaxToRdi(e)
	e.MovMem32RdiDispImm32(actorStatusOff, statusReady)
	readyAt := e.JmpRel32()

	return []int{readyAt}, []int{noDeadlineAt, notDueAt}, nil
}

func emitWaitingTaskWakeCheck(e *x64.Emitter) ([]int, []int, error) {
	// Candidate actor index is saved at rsp+0 by the scheduler scan.
	e.MovEaxFromRspDisp(0)
	actorWaitTargetPtrFromEaxToRdi(e)
	e.MovEaxFromRdiDisp(0)
	actorPtrFromEaxToRdi(e)
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusDone)
	targetDoneAt := e.JzRel32()
	e.CmpEaxImm32(statusWaiting)
	targetWaitingAt := e.JzRel32()
	e.MovEaxFromRdiDisp(actorTaskGroupOff)
	e.TestEaxEax()
	noGroupAt := e.JzRel32()
	e.MovEdiEax()
	groupStatePtrFromEdi(e)
	e.MovEaxFromRdiDisp(0)
	e.CmpEaxImm32(taskGroupCanceled)
	targetCanceledAt := e.JzRel32()

	deadlineCheckTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, targetWaitingAt, deadlineCheckTo); err != nil {
		return nil, nil, err
	}
	if err := x64.PatchRel32(e.Buf, noGroupAt, deadlineCheckTo); err != nil {
		return nil, nil, err
	}
	e.MovEaxFromRspDisp(0)
	actorWakeAtPtrFromEaxToRdi(e)
	e.MovEcxFromRdiDisp(0)
	e.MovEaxEcx()
	e.TestEaxEax()
	noDeadlineAt := e.JzRel32()
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedTimeMsOff)
	e.CmpEaxEcx()
	deadlineDueAt := e.JaeRel32()
	notReadyAt := e.JmpRel32()

	doneReadyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, targetDoneAt, doneReadyTo); err != nil {
		return nil, nil, err
	}
	if err := x64.PatchRel32(e.Buf, targetCanceledAt, doneReadyTo); err != nil {
		return nil, nil, err
	}
	if err := x64.PatchRel32(e.Buf, deadlineDueAt, doneReadyTo); err != nil {
		return nil, nil, err
	}
	e.MovEaxFromRspDisp(0)
	actorPtrFromEaxToRdi(e)
	e.MovMem32RdiDispImm32(actorStatusOff, statusReady)
	readyAt := e.JmpRel32()

	return []int{readyAt}, []int{noDeadlineAt, notReadyAt}, nil
}

func emitActorYield(
	e *x64.Emitter,
	shadowStackSwitch bool,
	workerLocal bool,
	callPatches *[]callPatch,
) error {
	// switch_to(&actor.rsp, &worker.rsp)
	if workerLocal {
		emitLoadLinuxActiveActor(e)
	} else {
		actorPtrInRax(e)
	}
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusRunning)
	notRunningAt := e.JnzRel32()
	e.MovMem32RdiDispImm32(actorStatusOff, statusReady)
	notRunningTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notRunningAt, notRunningTo); err != nil {
		return err
	}
	// rsi = &worker.rsp
	if workerLocal {
		e.MovRaxRdi()
		e.AddRaxImm32(actorShadowTokenOff)
		e.MovRcxRax()
		emitLoadLinuxActorWorker(e)
		e.MovRsiRax()
		e.Emit(0x48, 0x8b, 0x56, workerShadowTokenOff) // mov rdx, [rsi+token]
		e.AddRsiImm32(workerSavedRspOff)
	} else if shadowStackSwitch {
		e.MovRdiR15()
		e.MovRdxFromRdiDisp(schedShadowTokenOff)
		actorPtrInRax(e)
		e.MovRdiRax()
		e.AddRaxImm32(actorShadowTokenOff)
		e.MovRcxRax()
		e.MovRaxR15()
		e.MovRsiRax()
		e.AddRsiImm32(schedRspOff)
	} else {
		e.MovRaxR15()
		e.MovRsiRax()
		e.AddRsiImm32(schedRspOff)
	}
	at := e.CallRel32()
	*callPatches = append(*callPatches, callPatch{at: at, name: "__tetra_switch_to"})
	e.Ret()
	return nil
}

func emitActorYieldNow(e *x64.Emitter, callPatches *[]callPatch) error {
	if callPatches == nil {
		return fmt.Errorf("missing callPatches")
	}
	at := e.CallRel32()
	*callPatches = append(*callPatches, callPatch{at: at, name: "__tetra_actor_yield"})
	e.XorEaxEax()
	e.Ret()
	return nil
}

func emitActorExit(
	e *x64.Emitter, nativePolicy, scopedFutures, scopedChannels bool, callPatches *[]callPatch,
) error {
	// Argument: exitCode in edi.
	// actor.exitCode = edi; drain pending mailbox nodes; actor.status = done; yield.
	if scopedFutures {
		e.PushRbp()
		e.MovRbpRsp()
		e.Emit(0x48, 0x83, 0xe4, 0xf0) // and rsp, -16
		e.PushRdi()
		emitLinuxActorSchedulerCall(e, actorScopeExitLinux, 0, callPatches)
		if scopedChannels {
			if err := emitScopedChannelTrim(e, callPatches); err != nil {
				return err
			}
		}
		e.PopRdi()
		e.Leave()
	}
	e.MovEdxEdi()
	actorPtrInRax(e)
	e.MovRdiRax()
	e.MovEaxEdx()
	e.MovMem32RdiDispEax(actorExitCodeOff)
	emitDrainActorMailboxInRdi(e)
	emitDrainActorSystemMailboxInRdi(e)
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedCurrentIdxOff)
	if err := emitDeliverMonitorDownForActorSlotInEax(e); err != nil {
		return err
	}
	if nativePolicy {
		actorPtrInRax(e)
		e.MovRdiRax()
		e.MovMem32RdiDispImm32(actorStatusOff, statusDone)
		e.MovRdiR15()
		e.MovEaxFromRdiDisp(schedCurrentIdxOff)
		e.MovRdiRax()
		emitLinuxActorSchedulerCall(e, actorFinishLinks, 1, callPatches)
	} else {
		actorPtrInRax(e)
		e.MovRdiRax()
		e.MovEdxFromRdiDisp(actorExitCodeOff)
		emitPropagateLinkedAbnormalExitFromActorPtrInRdiExitCodeInEdx(e)
		e.MovMem32RdiDispImm32(actorStatusOff, statusDone)
	}
	at := e.CallRel32()
	*callPatches = append(*callPatches, callPatch{at: at, name: "__tetra_actor_yield"})
	// Should never resume.
	e.MovEaxImm32(0)
	e.Ret()
	return nil
}

func emitDrainActorMailboxInRdi(e *x64.Emitter) {
	e.PushRdi() // keep actorPtr stable while recycling nodes through scheduler state
	loopStart := len(e.Buf)
	e.MovRaxFromRdiDisp(actorMailboxHeadOff)
	e.TestRaxRax()
	doneAt := e.JzRel32()

	e.PushRax() // nodePtr; saved actorPtr remains at rsp+8
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(msgNextOff)
	emitMovRdiFromRspDisp(e, 8)
	e.MovMem64RdiDispRax(actorMailboxHeadOff)
	e.PushRax() // next
	emitDecrementMailboxCount(e)
	emitAccountMailboxDequeueInRdi(e)
	e.PopRax()
	e.TestRaxRax()
	keepTailAt := e.JnzRel32()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(actorMailboxTailOff)
	keepTailTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, keepTailAt, keepTailTo); err != nil {
		panic(err)
	}
	e.PopRax()
	emitRecycleMessageNodeInRax(e)
	emitMovRdiFromRspDisp(e, 0)
	againAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, againAt, loopStart); err != nil {
		panic(err)
	}

	doneTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, doneAt, doneTo); err != nil {
		panic(err)
	}
	e.XorEaxEax()
	e.MovMem64RdiDispRax(actorMailboxTailOff)
	e.MovMem32RdiDispImm32(actorMailboxCountOff, 0)
	e.MovMem64RdiDispRax(actorMailboxBytesOff)
	e.PopRdi()
}

func emitDrainActorSystemMailboxInRdi(e *x64.Emitter) {
	e.PushRdi()
	loopStart := len(e.Buf)
	e.MovRaxFromRdiDisp(actorSystemMailboxHeadOff)
	e.TestRaxRax()
	doneAt := e.JzRel32()

	e.PushRax()
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(systemEventNextOff)
	emitMovRdiFromRspDisp(e, 8)
	e.MovMem64RdiDispRax(actorSystemMailboxHeadOff)
	e.PushRax()
	emitDecrementSystemMailboxCount(e)
	emitAccountSystemMailboxDequeueInRdi(e)
	e.PopRax()
	e.TestRaxRax()
	keepTailAt := e.JnzRel32()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(actorSystemMailboxTailOff)
	keepTailTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, keepTailAt, keepTailTo); err != nil {
		panic(err)
	}
	e.PopRax()
	emitRecycleSystemEventNodeInRax(e)
	emitMovRdiFromRspDisp(e, 0)
	againAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, againAt, loopStart); err != nil {
		panic(err)
	}

	doneTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, doneAt, doneTo); err != nil {
		panic(err)
	}
	e.XorEaxEax()
	e.MovMem64RdiDispRax(actorSystemMailboxTailOff)
	e.MovMem32RdiDispImm32(actorSystemMailboxCountOff, 0)
	e.MovMem64RdiDispRax(actorSystemMailboxBytesOff)
	e.MovMem32RdiDispImm32(actorWaitKindOff, actorWaitKindNone)
	e.PopRdi()
}

func emitPropagateLinkedAbnormalExitFromActorPtrInRdiExitCodeInEdx(e *x64.Emitter) {
	e.MovEaxEdx()
	e.TestEaxEax()
	normalExitAt := e.JzRel32()
	e.MovR8dEdx()
	for i := 0; i < maxActorLinks; i++ {
		e.MovEaxFromRdiDisp(actorLinkCountOff)
		e.CmpEaxImm32(int32(i + 1))
		skipAt := e.JlRel32()

		e.PushRdi()
		e.MovEaxFromRdiDisp(actorLinkRef0Off + int32(i*4))
		e.PushRax()
		e.MovEaxFromRdiDisp(actorLinkHigh0Off + int32(i*4))
		e.CmpEaxImm32(actorRefLocalHighSlot)
		localHighAt := e.JzRel32()
		e.PopRax()
		e.PopRdi()
		remoteLinkDoneAt := e.JmpRel32()

		localHighTo := len(e.Buf)
		if err := x64.PatchRel32(e.Buf, localHighAt, localHighTo); err != nil {
			panic(err)
		}
		e.MovEaxFromRspDisp(0)
		emitAndEaxImm32(e, 0xFFFF)
		e.MovEdxEax()
		e.MovEaxFromRspDisp(0)
		emitShrEaxImm8(e, 16)
		emitAndEaxImm32(e, 0xFFFF)
		actorPtrFromEaxToRdi(e)
		e.MovEaxFromRdiDisp(actorGenerationOff)
		e.CmpEaxEdx()
		staleAt := e.JnzRel32()
		e.MovEaxFromRdiDisp(actorStatusOff)
		e.CmpEaxImm32(statusDone)
		doneAt := e.JzRel32()
		e.MovEaxFromRdiDisp(actorTrapExitOff)
		e.TestEaxEax()
		trapAt := e.JnzRel32()
		e.MovRdxR8()
		e.MovEaxEdx()
		e.MovMem32RdiDispEax(actorExitCodeOff)
		emitReleaseSystemEventCreditForActorPtrInRdi(e)
		e.MovMem32RdiDispImm32(actorStatusOff, statusDone)
		emitLinuxActorPublishSlot(e)
		killedAt := e.JmpRel32()

		trapTo := len(e.Buf)
		if err := x64.PatchRel32(e.Buf, trapAt, trapTo); err != nil {
			panic(err)
		}
		emitDeliverLinkedTrapExitFromActorPtrInRdiExitCodeInR8d(e)

		slotDoneTo := len(e.Buf)
		for _, at := range []int{staleAt, doneAt, killedAt} {
			if err := x64.PatchRel32(e.Buf, at, slotDoneTo); err != nil {
				panic(err)
			}
		}
		e.PopRax()
		e.PopRdi()

		skipTo := len(e.Buf)
		if err := x64.PatchRel32(e.Buf, remoteLinkDoneAt, skipTo); err != nil {
			panic(err)
		}
		if err := x64.PatchRel32(e.Buf, skipAt, skipTo); err != nil {
			panic(err)
		}
	}
	doneTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, normalExitAt, doneTo); err != nil {
		panic(err)
	}
}

func emitDeliverLinkedTrapExitFromActorPtrInRdiExitCodeInR8d(e *x64.Emitter) {
	e.PushRdi() // trapped actor pointer
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedCurrentIdxOff)
	e.Emit(0xC1, 0xE0, 0x10) // shl eax, 16
	e.PushRax()
	actorPtrInRax(e)
	e.MovRdiRax()
	e.MovEdxFromRdiDisp(actorGenerationOff)
	e.PopRax()
	emitOrEaxEdx(e)
	e.Emit(0x41, 0x89, 0xc2) // mov r10d, eax
	e.PopRdi()
	emitQueueLinkedExit(e)
}

func emitQueueLinkedExit(e *x64.Emitter) {
	// The target in rdi owns a credit for the source in r10d.
	e.PushRdi()
	e.PushR8()  // exit reason
	e.PushR10() // source actor low ref

	overflowAt := emitCheckedSystemEventPoolAlloc(e)

	e.MovRdiRdx()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(systemEventNextOff)
	e.MovMem32RdiDispEax(systemEventFlagsOff)
	e.MovMem64RdiDispRax(systemEventMonitorRefOff)
	e.MovMem64RdiDispRax(systemEventNodeIDOff)
	e.MovMem64RdiDispRax(systemEventNodeEpochOff)
	e.MovMem64RdiDispRax(systemEventDedupKeyOff)
	e.MovMem32RdiDispImm32(systemEventKindOff, actorSystemKindExit)
	e.MovEaxFromRspDisp(0)
	e.MovMem64RdiDispRax(systemEventSubjectOff)
	e.MovMem32RdiDispImm32(systemEventSubjectOff+4, actorRefLocalHighSlot)
	e.MovEaxFromRspDisp(8)
	e.MovMem32RdiDispEax(systemEventReasonCodeOff)
	e.MovMem32RdiDispImm32(systemEventReasonKindOff, 0)

	e.MovRaxFromRspDisp(16)
	e.MovRdiRax()
	emitEnqueueSystemEventForActorPtrInRdiNodeInRdx(e)

	doneAt := e.JmpRel32()
	overflowTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, overflowAt, overflowTo); err != nil {
		panic(err)
	}
	emitSystemEventPoolAllocationFailure(e)

	doneTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, doneAt, doneTo); err != nil {
		panic(err)
	}
	e.MovR8dFromRspDisp(8)
	e.AddRspImm32(24)
}

func emitDeliverMonitorDownForActorSlotInEax(e *x64.Emitter) error {
	// Monitor DOWN messages use a runtime-only system lane. Ordinary user send
	// paths cannot set msg.system_kind, so later system-message receivers can
	// distinguish these events from user tags with the same payload values.
	e.PushRax()
	actorPtrFromEaxToRdi(e)
	e.MovEdxFromRdiDisp(actorGenerationOff)
	e.PopRax()
	e.Emit(0xC1, 0xE0, 0x10) // shl eax, 16
	emitOrEaxEdx(e)
	e.PushRax()
	e.PopR8() // target actor low ref

	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedMonitorCountOff)
	e.TestEaxEax()
	var doneAts []int
	doneAts = append(doneAts, e.JzRel32())
	e.XorEcxEcx()

	scanStart := len(e.Buf)
	e.CmpEaxEcx()
	doneAts = append(doneAts, e.JzRel32())
	e.PushRax() // monitor count
	e.PushRcx() // scan index
	emitLoadSchedulerTableI32AtIndexInEcxToEax(e, schedMonitorTargetHigh0Off)
	e.CmpEaxImm32(actorRefLocalHighSlot)
	localTargetAt := e.JzRel32()
	e.PopRcx()
	e.PopRax()
	e.AddEcxImm8(1)
	nextAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, nextAt, scanStart); err != nil {
		return err
	}

	localTargetTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, localTargetAt, localTargetTo); err != nil {
		return err
	}
	emitLoadSchedulerTableI32AtIndexInEcxToEax(e, schedMonitorTargetRef0Off)
	e.PushR8()
	e.PopRdx()
	e.CmpEaxEdx()
	foundAt := e.JzRel32()
	e.PopRcx()
	e.PopRax()
	e.AddEcxImm8(1)
	againAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, againAt, scanStart); err != nil {
		return err
	}

	foundTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, foundAt, foundTo); err != nil {
		return err
	}
	e.PopRcx()
	e.PopRax()
	e.PushRax() // count
	e.PushRcx() // index
	emitLoadSchedulerTableI32AtIndexInEcxToEax(e, schedMonitorOwnerRef0Off)
	e.PushRax() // owner ref
	emitLoadSchedulerTableI32AtIndexInEcxToEax(e, schedMonitorID0Off)
	e.PushRax() // monitor ref/id
	e.PushR8()  // target ref
	e.MovEaxFromRspDisp(0)
	emitShrEaxImm8(e, 16)
	actorPtrFromEaxToRdi(e)
	e.MovEaxFromRdiDisp(actorExitCodeOff)
	e.PushRax() // exit reason
	// Stack: exit, target ref, monitor id, owner ref, index, count.

	e.MovEaxFromRspDisp(24)
	emitAndEaxImm32(e, 0xFFFF)
	e.MovEdxEax()
	e.MovEaxFromRspDisp(24)
	emitShrEaxImm8(e, 16)
	emitAndEaxImm32(e, 0xFFFF)
	actorPtrFromEaxToRdi(e)
	e.MovEaxFromRdiDisp(actorGenerationOff)
	e.CmpEaxEdx()
	var skipDeliveryAts []int
	skipDeliveryAts = append(skipDeliveryAts, e.JnzRel32())
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusDone)
	skipDeliveryAts = append(skipDeliveryAts, e.JzRel32())

	overflowAt := emitCheckedSystemEventPoolAlloc(e)
	skipDeliveryAts = append(skipDeliveryAts, overflowAt)
	e.MovRdiRdx()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(systemEventNextOff)
	e.MovMem32RdiDispEax(systemEventFlagsOff)
	e.MovMem64RdiDispRax(systemEventNodeIDOff)
	e.MovMem64RdiDispRax(systemEventNodeEpochOff)
	e.MovMem64RdiDispRax(systemEventDedupKeyOff)
	e.MovMem32RdiDispImm32(systemEventKindOff, actorSystemKindDown)
	e.MovEaxFromRspDisp(8)
	e.MovMem64RdiDispRax(systemEventSubjectOff)
	e.MovMem32RdiDispImm32(systemEventSubjectOff+4, actorRefLocalHighSlot)
	e.MovEaxFromRspDisp(16)
	e.MovMem64RdiDispRax(systemEventMonitorRefOff)
	e.MovMem32RdiDispImm32(systemEventReasonKindOff, 0)
	e.MovEaxFromRspDisp(0)
	e.MovMem32RdiDispEax(systemEventReasonCodeOff)

	e.MovEaxFromRspDisp(24)
	emitShrEaxImm8(e, 16)
	emitAndEaxImm32(e, 0xFFFF)
	actorPtrFromEaxToRdi(e)
	emitEnqueueSystemEventForActorPtrInRdiNodeInRdx(e)

	skipDeliveryTo := len(e.Buf)
	for _, at := range skipDeliveryAts {
		if err := x64.PatchRel32(e.Buf, at, skipDeliveryTo); err != nil {
			return err
		}
	}

	e.MovEaxFromRspDisp(40)
	e.MovEcxFromRspDisp(32)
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
	e.MovEcxFromRspDisp(32)
	e.AddRspImm32(48)
	recheckAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, recheckAt, scanStart); err != nil {
		return err
	}

	doneTo := len(e.Buf)
	for _, at := range doneAts {
		if err := x64.PatchRel32(e.Buf, at, doneTo); err != nil {
			return err
		}
	}
	return nil
}

func emitDeliverRemoteMonitorNodeDownFromRspFrame(e *x64.Emitter) error {
	// Remote monitor NODE_DOWN messages use the same runtime-only system lane
	// as local DOWN/EXIT. The frame currently lives at rsp in
	// __tetra_actor_net_pump; every local push in this helper adjusts frame
	// offsets explicitly.
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedMonitorCountOff)
	e.TestEaxEax()
	var doneAts []int
	doneAts = append(doneAts, e.JzRel32())
	e.XorEcxEcx()

	scanStart := len(e.Buf)
	e.CmpEaxEcx()
	doneAts = append(doneAts, e.JzRel32())
	e.PushRax() // monitor count
	e.PushRcx() // scan index
	emitLoadSchedulerTableI32AtIndexInEcxToEax(e, schedMonitorTargetHigh0Off)
	e.PushRax() // target high
	emitAndEaxImm32(e, actorRefRemoteHighMask)
	e.CmpEaxImm32(actorRefRemoteHighBase)
	remoteTargetAt := e.JzRel32()
	e.PopRax()
	e.PopRcx()
	e.PopRax()
	e.AddEcxImm8(1)
	nextAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, nextAt, scanStart); err != nil {
		return err
	}

	remoteTargetTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, remoteTargetAt, remoteTargetTo); err != nil {
		return err
	}
	e.MovEaxFromRspDisp(0)
	emitShrEaxImm8(e, 16)
	emitAndEaxImm32(e, 0x07FF)
	e.PushRax()
	emitMovzxEaxWordRspDisp(e, actorWireOffsetSrc+32)
	e.PopRdx()
	e.CmpEaxEdx()
	foundAt := e.JzRel32()
	e.PopRax()
	e.PopRcx()
	e.PopRax()
	e.AddEcxImm8(1)
	againAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, againAt, scanStart); err != nil {
		return err
	}

	foundTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, foundAt, foundTo); err != nil {
		return err
	}
	// Stack: target high, index, count.
	emitLoadSchedulerTableI32AtIndexInEcxToEax(e, schedMonitorTargetRef0Off)
	e.PushRax() // target low
	emitLoadSchedulerTableI32AtIndexInEcxToEax(e, schedMonitorOwnerRef0Off)
	e.PushRax() // owner ref
	emitLoadSchedulerTableI32AtIndexInEcxToEax(e, schedMonitorID0Off)
	e.PushRax() // monitor ref/id
	e.MovEaxFromRspDisp(48 + actorWireOffsetStatus)
	e.PushRax() // status/reason
	// Stack: status, monitor id, owner ref, target low, target high, index, count.

	e.MovEaxFromRspDisp(16)
	emitAndEaxImm32(e, 0xFFFF)
	e.MovEdxEax()
	e.MovEaxFromRspDisp(16)
	emitShrEaxImm8(e, 16)
	emitAndEaxImm32(e, 0xFFFF)
	actorPtrFromEaxToRdi(e)
	e.MovEaxFromRdiDisp(actorGenerationOff)
	e.CmpEaxEdx()
	var skipDeliveryAts []int
	skipDeliveryAts = append(skipDeliveryAts, e.JnzRel32())
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusDone)
	skipDeliveryAts = append(skipDeliveryAts, e.JzRel32())

	overflowAt := emitCheckedSystemEventPoolAlloc(e)
	skipDeliveryAts = append(skipDeliveryAts, overflowAt)
	e.MovRdiRdx()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(systemEventNextOff)
	e.MovMem32RdiDispEax(systemEventFlagsOff)
	e.MovMem64RdiDispRax(systemEventDedupKeyOff)
	e.MovMem32RdiDispImm32(systemEventKindOff, actorSystemKindNodeDown)
	e.MovEaxFromRspDisp(24)
	e.MovMem64RdiDispRax(systemEventSubjectOff)
	e.MovEaxFromRspDisp(32)
	e.MovMem32RdiDispEax(systemEventSubjectOff + 4)
	e.MovEaxFromRspDisp(8)
	e.MovMem64RdiDispRax(systemEventMonitorRefOff)
	e.MovEaxFromRspDisp(32)
	emitShrEaxImm8(e, 16)
	emitAndEaxImm32(e, 0x07ff)
	e.MovMem64RdiDispRax(systemEventNodeIDOff)
	e.MovEaxFromRspDisp(32)
	emitAndEaxImm32(e, 0xffff)
	e.MovMem64RdiDispRax(systemEventNodeEpochOff)
	e.MovMem32RdiDispImm32(systemEventReasonKindOff, actorExitReasonKindNodeDown)
	e.MovEaxFromRspDisp(0)
	e.MovMem32RdiDispEax(systemEventReasonCodeOff)

	e.MovEaxFromRspDisp(16)
	emitShrEaxImm8(e, 16)
	emitAndEaxImm32(e, 0xFFFF)
	actorPtrFromEaxToRdi(e)
	emitEnqueueSystemEventForActorPtrInRdiNodeInRdx(e)

	skipDeliveryTo := len(e.Buf)
	for _, at := range skipDeliveryAts {
		if err := x64.PatchRel32(e.Buf, at, skipDeliveryTo); err != nil {
			return err
		}
	}

	e.MovEaxFromRspDisp(48)
	e.MovEcxFromRspDisp(40)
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
	e.MovEcxFromRspDisp(40)
	e.AddRspImm32(56)
	recheckAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, recheckAt, scanStart); err != nil {
		return err
	}

	doneTo := len(e.Buf)
	for _, at := range doneAts {
		if err := x64.PatchRel32(e.Buf, at, doneTo); err != nil {
			return err
		}
	}
	return nil
}

func emitDeliverRemoteLinkedNodeDownFromRspFrame(e *x64.Emitter) error {
	// A node departure is terminal for every link to that node.
	const slot = 0x60 // network pump scratch, outside the frame
	emitMovMem32RspDispImm32(e, slot, 0)
	actorScan := len(e.Buf)
	e.MovEaxFromRspDisp(slot)
	emitCmpActorSlotCount(e)
	done := e.JaeRel32()
	{
		actorPtrFromEaxToRdi(e)
		e.MovEaxFromRdiDisp(actorStatusOff)
		e.CmpEaxImm32(statusDone)
		actorDoneAt := e.JzRel32()
		e.XorEcxEcx()

		scanStart := len(e.Buf)
		e.MovEaxFromRdiDisp(actorLinkCountOff)
		e.CmpEaxEcx()
		linksDoneAt := e.JzRel32()

		e.PushRdi() // actor pointer
		e.PushRcx() // link index
		emitLoadActorLinkTableI32AtIndexInEcxToEax(e, actorLinkHigh0Off)
		e.PushRax() // remote actor high slot
		emitAndEaxImm32(e, actorRefRemoteHighMask)
		e.CmpEaxImm32(actorRefRemoteHighBase)
		remoteLinkAt := e.JzRel32()
		if err := emitRemoteLinkedNodeDownScanAdvance(e, scanStart); err != nil {
			return err
		}

		remoteLinkTo := len(e.Buf)
		if err := x64.PatchRel32(e.Buf, remoteLinkAt, remoteLinkTo); err != nil {
			return err
		}
		e.MovEaxFromRspDisp(0)
		emitShrEaxImm8(e, 16)
		emitAndEaxImm32(e, 0x07FF)
		e.PushRax()
		emitMovzxEaxWordRspDisp(e, actorWireOffsetSrc+32)
		e.PopRdx()
		e.CmpEaxEdx()
		nodeMatchAt := e.JzRel32()
		if err := emitRemoteLinkedNodeDownScanAdvance(e, scanStart); err != nil {
			return err
		}

		nodeMatchTo := len(e.Buf)
		if err := x64.PatchRel32(e.Buf, nodeMatchAt, nodeMatchTo); err != nil {
			return err
		}
		// Stack: target high, link index, actor pointer.
		e.MovEcxFromRspDisp(8)
		emitLoadActorLinkTableI32AtIndexInEcxToEax(e, actorLinkRef0Off)
		e.PushRax() // target low
		// Stack: target low, target high, link index, actor pointer.
		e.MovRaxFromRspDisp(24)
		e.MovRdiRax()
		e.MovEaxFromRdiDisp(actorTrapExitOff)
		e.TestEaxEax()
		trapExitAt := e.JnzRel32()

		emitLoadNodeDownStatusFromRspFrameDispToEax(e, actorWireOffsetStatus+32)
		e.MovMem32RdiDispEax(actorExitCodeOff)
		e.MovMem32RdiDispImm32(actorTerminalReasonKindOff, actorExitReasonKindNodeDown)
		e.MovMem32RdiDispEax(actorTerminalReasonCodeOff)
		e.MovEdxFromRspDisp(0)
		e.MovR9dFromRspDisp(8)
		emitRemoveLinkRefFromActorPtrInRdiRefLowInEdxHighInR9d(e)
		e.MovMem32RdiDispImm32(actorStatusOff, statusDone)
		emitLinuxActorPublishSlot(e)
		handledAt := e.JmpRel32()

		trapExitTo := len(e.Buf)
		if err := x64.PatchRel32(e.Buf, trapExitAt, trapExitTo); err != nil {
			return err
		}
		overflowAt := emitCheckedSystemEventPoolAlloc(e)

		e.MovRdiRdx()
		e.XorEaxEax()
		e.MovMem64RdiDispRax(systemEventNextOff)
		e.MovMem32RdiDispEax(systemEventFlagsOff)
		e.MovMem64RdiDispRax(systemEventMonitorRefOff)
		e.MovMem64RdiDispRax(systemEventDedupKeyOff)
		e.MovMem32RdiDispImm32(systemEventKindOff, actorSystemKindExit)
		e.MovEaxFromRspDisp(0)
		e.MovMem64RdiDispRax(systemEventSubjectOff)
		e.MovEaxFromRspDisp(8)
		e.MovMem32RdiDispEax(systemEventSubjectOff + 4)
		emitShrEaxImm8(e, 16)
		emitAndEaxImm32(e, 0x07FF)
		e.MovMem64RdiDispRax(systemEventNodeIDOff)
		e.MovEaxFromRspDisp(8)
		emitAndEaxImm32(e, 0xFFFF)
		e.MovMem64RdiDispRax(systemEventNodeEpochOff)
		e.MovMem32RdiDispImm32(systemEventReasonKindOff, actorExitReasonKindNodeDown)
		emitLoadNodeDownStatusFromRspFrameDispToEax(e, actorWireOffsetStatus+32)
		e.MovMem32RdiDispEax(systemEventReasonCodeOff)

		e.MovRaxFromRspDisp(24)
		e.MovRdiRax()
		emitEnqueueSystemEventForActorPtrInRdiNodeInRdx(e)

		e.MovRaxFromRspDisp(24)
		e.MovRdiRax()
		e.MovEdxFromRspDisp(0)
		e.MovR9dFromRspDisp(8)
		emitRemoveLinkRefFromActorPtrInRdiRefLowInEdxHighInR9dWithoutCreditRelease(e)
		trapHandledAt := e.JmpRel32()

		overflowTo := len(e.Buf)
		if err := x64.PatchRel32(e.Buf, overflowAt, overflowTo); err != nil {
			return err
		}
		emitSystemEventPoolAllocationFailure(e)
		e.PopRax() // target low
		e.PopRax() // target high
		e.PopRcx() // link index
		e.PopRdi() // actor pointer
		e.AddEcxImm8(1)
		overflowNextAt := e.JmpRel32()
		if err := x64.PatchRel32(e.Buf, overflowNextAt, scanStart); err != nil {
			return err
		}

		handledTo := len(e.Buf)
		for _, at := range []int{handledAt, trapHandledAt} {
			if err := x64.PatchRel32(e.Buf, at, handledTo); err != nil {
				return err
			}
		}
		e.MovEcxFromRspDisp(16)
		e.MovRaxFromRspDisp(24)
		e.MovRdiRax()
		e.AddRspImm32(32)
		recheckAt := e.JmpRel32()
		if err := x64.PatchRel32(e.Buf, recheckAt, scanStart); err != nil {
			return err
		}

		actorDoneTo := len(e.Buf)
		for _, at := range []int{actorDoneAt, linksDoneAt} {
			if err := x64.PatchRel32(e.Buf, at, actorDoneTo); err != nil {
				return err
			}
		}
	}
	e.MovEaxFromRspDisp(slot)
	e.AddRaxImm32(1)
	emitMovMem32RspDispEax(e, slot)
	if err := x64.PatchRel32(e.Buf, e.JmpRel32(), actorScan); err != nil {
		return err
	}
	return x64.PatchRel32(e.Buf, done, len(e.Buf))
}

func emitRemoteLinkedNodeDownScanAdvance(e *x64.Emitter, scanStart int) error {
	e.PopRax() // remote actor high slot
	e.PopRcx() // link index
	e.PopRdi() // actor pointer
	e.AddEcxImm8(1)
	nextAt := e.JmpRel32()
	return x64.PatchRel32(e.Buf, nextAt, scanStart)
}

func emitLoadNodeDownStatusFromRspFrameDispToEax(e *x64.Emitter, statusDisp int32) {
	e.MovEaxFromRspDisp(statusDisp)
	e.TestEaxEax()
	statusReadyAt := e.JnzRel32()
	e.MovEaxImm32(actorWireStatusDown)
	statusReadyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, statusReadyAt, statusReadyTo); err != nil {
		panic(err)
	}
}

func emitActorTrampoline(
	e *x64.Emitter, turnLock bool, workers linuxActorWorkers, callPatches *[]callPatch,
) error {
	scopedFutures := workers.scopedFutures
	// entryID := currentActor.entryID
	actorPtrInRax(e)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(actorEntryIDOff)
	if scopedFutures {
		e.MovRdxFromRdiDisp(actorFutureFrameOff)
	}
	e.MovEdiEax()
	if turnLock {
		e.PushRdi()
		if scopedFutures {
			e.PushRdx()
		}
		emitLinuxActorWorkerHook(e, actorLeaveRuntime, callPatches)
		if scopedFutures {
			e.PopRdx()
		}
		e.PopRdi()
	}
	var skipDispatch int
	if scopedFutures {
		e.TestRdxRdx()
		plain := e.JzRel32()
		e.MovRdiRdx()
		var threadDone int
		if workers.scopedThreads {
			var err error
			threadDone, err = emitScopedThreadDispatch(e)
			if err != nil {
				return err
			}
		}
		e.MovRaxFromRdiDisp(actorFutureEntryOff)
		e.Emit(0xff, 0xd0) // call rax
		if workers.scopedThreads {
			if err := x64.PatchRel32(e.Buf, threadDone, len(e.Buf)); err != nil {
				return err
			}
		}
		skipDispatch = e.JmpRel32()
		if err := x64.PatchRel32(e.Buf, plain, len(e.Buf)); err != nil {
			return err
		}
	}
	at := e.CallRel32()
	*callPatches = append(
		*callPatches,
		callPatch{at: at, name: "__tetra_actor_dispatch"},
	)
	if scopedFutures {
		if err := x64.PatchRel32(e.Buf, skipDispatch, len(e.Buf)); err != nil {
			return err
		}
	}
	// exit(code)
	e.MovEdiEax()
	if turnLock {
		e.PushRdi()
		if err := emitLinuxActorLockTurn(e, callPatches); err != nil {
			return err
		}
		e.PopRdi()
	}
	at = e.CallRel32()
	*callPatches = append(*callPatches, callPatch{at: at, name: "__tetra_actor_exit"})
	e.MovEaxImm32(0)
	e.Ret()
	return nil
}
