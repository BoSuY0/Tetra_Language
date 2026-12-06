package actorsrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

func emitEnterActorScheduler(
	e *x64.Emitter, clock actorClockMode, workerLocal, turnLock bool,
	workerLimit int, sysExit uint32, patches *[]callPatch,
) error {
	e.PushRbp()
	e.MovRbpRsp()
	e.Emit(0x48, 0x83, 0xe4, 0xf0) // and rsp, -16
	if workerLocal {
		e.MovRdiR15()
		*patches = append(*patches, callPatch{at: e.CallRel32(), name: actorMainStack})
		if err := emitRequireActorMapping(e); err != nil {
			return err
		}
		e.Emit(0x48, 0x89, 0xc4) // mov rsp, rax; leave restores the boot stack
	}
	e.MovRdiR15()
	e.Emit(0xbe, byte(clock), 0x00, 0x00, 0x00) // mov esi, clock
	if turnLock {
		e.MovEdxImm32(1)
	} else {
		e.XorEdxEdx()
	}
	e.MovEcxImm32(uint32(workerLimit))
	*patches = append(*patches, callPatch{at: e.CallRel32(), name: actorSchedulerLoop})
	e.Leave()

	emitSendTypedOwnedProcessDrainV2(e)
	if clock == actorClockMonotonic {
		if err := emitActorClockCall(e, actorClockStop, sysExit, patches); err != nil {
			return err
		}
	}
	emitActorRootExit(e)
	return nil
}

// Keep the stack switch and existing mailbox operations below the Tetra scheduler.
func emitActorSchedulerBridges(
	e *x64.Emitter,
	emitFunc func(string, func() error) error,
	sysMunmap uint32,
	shadowStack bool,
	stackBytes int32,
	workerLocal bool,
	turnLock bool,
	patches *[]callPatch,
) error {
	if err := emitFunc(actorRunABI, func() error {
		e.PushRbx()
		e.MovEaxEdi()
		e.MovMem32R15DispEax(schedCurrentIdxOff)
		if workerLocal {
			e.PushRax()
			emitLoadLinuxActorWorker(e)
			e.MovRdiRax()
			e.PopRax()
			e.MovMem32RdiDispEax(workerActorIndexOff)
		}
		actorPtrFromEaxToRdi(e)
		e.PushRdi()
		e.MovEdxFromRdiDisp(actorTaskGroupOff)
		e.MovEaxEdx()
		e.MovMem32R15DispEax(schedCurrentGroupOff)
		storeActorSavedGroupForActorPtrInRdiGroupInRdx(e, actorSavedGroupFrameOffset(shadowStack))
		e.PopRdi()
		e.MovMem32RdiDispImm32(actorStatusOff, statusRunning)
		if turnLock {
			e.MovMem32RdiDispImm32(actorExecutingOff, 1)
		}
		e.MovRsiRdi()
		if workerLocal {
			e.MovRdxFromRdiDisp(actorShadowTokenOff)
			emitLoadLinuxActorWorker(e)
			e.MovRdiRax()
			e.MovRaxRsi()
			e.MovMem64RdiDispRax(workerActiveActorOff)
			e.MovRaxRdi()
			e.AddRaxImm32(workerShadowTokenOff)
			e.MovRcxRax()
			e.AddRdiImm32(workerSavedRspOff)
		} else {
			if shadowStack {
				e.MovRdxFromRdiDisp(actorShadowTokenOff)
				e.MovRaxR15()
				e.AddRaxImm32(schedShadowTokenOff)
				e.MovRcxRax()
			}
			e.MovRdiR15()
			e.AddRdiImm32(schedRspOff)
		}
		*patches = append(*patches, callPatch{at: e.CallRel32(), name: "__tetra_switch_to"})
		if turnLock {
			emitLinuxActorWorkerHook(e, actorSaveTurn, patches)
			emitLoadLinuxActiveActor(e)
			e.MovRdiRax()
			e.MovMem32RdiDispImm32(actorExecutingOff, 0)
		}
		if workerLocal {
			emitClearLinuxActiveActor(e)
		}
		e.PopRbx()
		e.Ret()
		return nil
	}); err != nil {
		return err
	}
	if err := emitFunc(actorDrainStoppedABI, func() error {
		e.PushRbx()
		e.PushRdi() // Keep the stopped slot across mailbox and relation handling.
		e.MovEaxEdi()
		actorPtrFromEaxToRdi(e)
		emitSendTypedOwnedStoppingDrainV2(e)
		emitDrainActorMailboxInRdi(e)
		emitDrainActorSystemMailboxInRdi(e)
		e.MovMem32RdiDispImm32(actorStatusOff, statusDone)
		e.MovEaxFromRspDisp(0)
		if err := emitDeliverMonitorDownForActorSlotInEax(e); err != nil {
			return err
		}
		e.PopRsi()
		e.MovRdiR15()
		*patches = append(*patches, callPatch{at: e.CallRel32(), name: actorFinishLinks})
		e.PopRbx()
		e.Ret()
		return nil
	}); err != nil {
		return err
	}
	if err := emitFunc(actorQueueLinkExit, func() error {
		e.PushRbx()
		e.MovEaxEdi()
		e.MovR8dEdx()
		e.Emit(0x41, 0x89, 0xf2) // mov r10d, esi
		actorPtrFromEaxToRdi(e)
		emitQueueLinkedExit(e)
		e.PopRbx()
		e.Ret()
		return nil
	}); err != nil {
		return err
	}
	if err := emitFunc(actorReserveLink, func() error {
		e.PushRbx()
		e.MovEaxEdi()
		actorPtrFromEaxToRdi(e)
		emitReserveSystemEventCreditForActorPtrInRdi(e)
		e.PopRbx()
		e.Ret()
		return nil
	}); err != nil {
		return err
	}
	if err := emitFunc(actorSpawnNodeEntry, func() error {
		e.PushRbx()
		e.PushR14()
		e.SubRspImm32(8)
		e.Emit(0x45, 0x31, 0xf6) // xor r14d, r14d: root task group
		*patches = append(*patches, callPatch{at: e.CallRel32(), name: "__tetra_actor_spawn"})
		e.AddRspImm32(8)
		e.PopR14()
		e.PopRbx()
		e.Ret()
		return nil
	}); err != nil {
		return err
	}
	if err := emitFunc(runtimeabi.ActorSupervisorChild, func() error {
		emitLinuxActorSchedulerCall(e, actorSupervisorLocal, 1, patches)
		e.MovRdxRax()
		e.Emit(0x48, 0xc1, 0xea, 0x20) // shr rdx, 32
		e.Emit(0x89, 0xc0)             // mov eax, eax
		e.Ret()
		return nil
	}); err != nil {
		return err
	}
	if err := emitFunc(runtimeabi.ActorSupervisorSet, func() error {
		emitLinuxActorSchedulerCall(e, actorSupervisorStore, 3, patches)
		e.Ret()
		return nil
	}); err != nil {
		return err
	}
	if err := emitFunc(actorTrimStacksABI, func() error {
		e.PushRbx()
		if err := emitTrimDoneActorStacks(e, sysMunmap, shadowStack, stackBytes); err != nil {
			return err
		}
		e.PopRbx()
		e.Ret()
		return nil
	}); err != nil {
		return err
	}
	if err := emitFunc(actorReleaseStackABI, func() error {
		e.PushRbx()
		e.MovEaxEdi()
		actorPtrFromEaxToRdi(e)
		e.MovRaxFromRdiDisp(actorStackInitRspOff)
		e.TestRaxRax()
		alreadyReleased := e.JzRel32()
		if err := emitReleaseDoneActorStack(e, sysMunmap, shadowStack, stackBytes); err != nil {
			return err
		}
		if err := x64.PatchRel32(e.Buf, alreadyReleased, len(e.Buf)); err != nil {
			return err
		}
		e.PopRbx()
		e.Ret()
		return nil
	}); err != nil {
		return err
	}
	return emitFunc(actorPumpNetworkABI, func() error {
		e.PushRbx()
		*patches = append(*patches, callPatch{at: e.CallRel32(), name: "__tetra_actor_net_pump"})
		e.PopRbx()
		e.Ret()
		return nil
	})
}
