package actorsrt

import (
	"encoding/binary"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

const actorWorkerChild = "__tetra_actor_worker_boot"

func emitLinuxActorWorkerBootstrap(
	e *x64.Emitter,
	emitFunc func(string, func() error) error,
	config linuxActorWorkers,
	patches *[]callPatch,
) error {
	if err := emitFunc(actorWorkerPrepare, func() error {
		if config.memory {
			e.PushRbx()
			e.Emit(0x48, 0x89, 0xfb) // mov rbx, rdi
			emitMemrtActorWorkerAttach(e, runtimeabi.MemoryWorkerAttachPrepareCloneV2, patches)
			e.Emit(0x48, 0x89, 0xdf) // mov rdi, rbx
			e.MovMem64RdiDispRdx(workerMemoryTLSOff)
			e.PopRbx()
		} else {
			e.XorEaxEax()
		}
		e.Ret()
		return nil
	}); err != nil {
		return err
	}
	if err := emitFunc(actorWorkerAbort, func() error {
		if config.memory {
			emitMemrtActorWorkerDetach(e, runtimeabi.MemoryWorkerDetachAbortPreparedV2, patches)
		} else {
			e.XorEaxEax()
		}
		e.Ret()
		return nil
	}); err != nil {
		return err
	}
	if err := emitFunc(actorWorkerLaunch, func() error {
		return emitLinuxActorLaunchWorker(e, patches)
	}); err != nil {
		return err
	}
	return emitFunc(actorWorkerChild, func() error {
		return emitLinuxActorWorkerChild(e, config.memory, patches)
	})
}

func emitLinuxActorLaunchWorker(e *x64.Emitter, patches *[]callPatch) error {
	e.MovRaxR15()
	e.AddRaxImm32(linuxMainWorkerOff + linuxWorkerBytes)
	e.Emit(0x48, 0x39, 0xc2) // cmp rdx, rax
	reject := []int{e.JbRel32()}
	e.AddRaxImm32((linuxMaxActorWorkers - 1) * linuxWorkerBytes)
	e.Emit(0x48, 0x39, 0xc2)
	reject = append(reject, e.JaeRel32())
	e.Emit(0x48, 0x8b, 0x42, workerSchedulerOff) // mov rax, [rdx+scheduler]
	e.Emit(0x4c, 0x39, 0xf8)                     // cmp rax, r15
	reject = append(reject, e.JnzRel32())
	e.Emit(0x48, 0x8b, 0x42, workerSelfOff) // mov rax, [rdx+self]
	e.CmpRaxRdx()
	reject = append(reject, e.JnzRel32())
	e.AddRaxImm32(workerCloneArgsOff)
	e.Emit(0x48, 0x39, 0xf8) // cmp rax, rdi
	reject = append(reject, e.JnzRel32())
	e.MovRaxRsi()
	e.CmpRaxImm32(88)
	reject = append(reject, e.JnzRel32())
	e.MovRaxFromRdiDisp(0)
	e.CmpRaxImm32(0x3d0f00)
	reject = append(reject, e.JnzRel32())
	e.Emit(0x48, 0x8b, 0x42, workerMemoryTLSOff) // mov rax, [rdx+worker TLS]
	e.Emit(0x48, 0x3b, 0x47, 56)                 // cmp rax, [rdi+clone TLS]
	reject = append(reject, e.JnzRel32())
	if err := emitLinuxActorClone(e, actorWorkerChild, patches); err != nil {
		return err
	}
	return emitLinuxActorRejectedClone(e, reject)
}

func emitLinuxActorWorkerChild(e *x64.Emitter, memory bool, patches *[]callPatch) error {
	e.PushRbx()
	e.Emit(0x48, 0x89, 0xfb)                     // mov rbx, rdi
	e.Emit(0x4c, 0x8b, 0x7b, workerSchedulerOff) // mov r15, [rbx+scheduler]
	if err := emitInstallLinuxActorThreadState(e); err != nil {
		return err
	}
	if memory {
		emitMemrtActorWorkerAttach(e, runtimeabi.MemoryWorkerAttachActivateCloneV2, patches)
		if err := emitRequireActorWorkerMemory(e); err != nil {
			return err
		}
	}
	e.Emit(0x48, 0x89, 0xdf) // mov rdi, rbx
	*patches = append(*patches, callPatch{at: e.CallRel32(), name: actorWorkerEntry})
	if memory {
		e.Emit(0x48, 0x89, 0xdf) // mov rdi, rbx
		emitMemrtActorWorkerDetach(e, runtimeabi.MemoryWorkerDetachCurrentV2, patches)
		if err := emitRequireActorWorkerMemory(e); err != nil {
			return err
		}
	}
	e.XorEaxEax()
	e.PopRbx()
	e.Ret()
	return nil
}

func emitLinuxActorReactorBoot(e *x64.Emitter, patches *[]callPatch) error {
	e.PushRbx()
	e.MovRaxR15()
	e.AddRaxImm32(linuxReactorWorkerOff)
	e.Emit(0x48, 0x89, 0xc3) // mov rbx, rax
	if err := emitInstallLinuxActorThreadState(e); err != nil {
		return err
	}
	e.MovRdiR15()
	e.AddRdiImm32(actorClockStateOff)
	*patches = append(*patches, callPatch{at: e.CallRel32(), name: actorReactorEntry})
	e.PopRbx()
	e.Ret()
	return nil
}

// The record in RBX owns the current worker's guarded signal stack.
func emitInstallLinuxActorThreadState(e *x64.Emitter) error {
	e.Emit(0x48, 0x89, 0xde) // mov rsi, rbx
	e.MovEdiImm32(0x1001)    // ARCH_SET_GS
	e.MovEaxImm32(158)       // arch_prctl
	e.Syscall()
	if err := emitRequireActorMapping(e); err != nil {
		return err
	}
	e.SubRspImm32(32)
	e.Emit(0x48, 0x8b, 0x43, workerSignalStackOff) // mov rax, [rbx+signal stack]
	e.MovMem64RspDispRax(0)
	e.XorEaxEax()
	e.MovMem64RspDispRax(8)
	e.MovEaxImm32(linuxActorWorkerStackBytes)
	e.MovMem64RspDispRax(16)
	emitMovRdiRsp(e)
	emitXorEsiEsi(e)
	e.MovEaxImm32(131) // sigaltstack
	e.Syscall()
	e.AddRspImm32(32)
	return emitRequireActorMapping(e)
}

func emitMemrtActorWorkerAttach(
	e *x64.Emitter, mode runtimeabi.MemoryWorkerAttachModeV2, patches *[]callPatch,
) {
	e.Emit(0x8b, 0x7b, workerPhysicalIDOff) // mov edi, [rbx+physical id]
	e.Emit(0x83, 0xc7, 0x01)                // add edi, 1
	e.Emit(0x48, 0xbe)                      // movabs rsi, process domain
	e.Emit(binary.LittleEndian.AppendUint64(nil, runtimeabi.MemoryProcessRootDomainHandleV2)...)
	e.Emit(0x48, 0x89, 0xda) // mov rdx, rbx
	if mode == runtimeabi.MemoryWorkerAttachActivateCloneV2 {
		e.Emit(0x48, 0x8b, 0x4b, workerMemoryTLSOff) // mov rcx, [rbx+tls]
	} else {
		e.XorEcxEcx()
	}
	e.MovR8dImm32(uint32(mode))
	*patches = append(*patches, callPatch{
		at: e.CallRel32(), name: runtimeabi.MemoryRuntimeWorkerAttachV2Symbol,
	})
}

func emitMemrtActorWorkerDetach(
	e *x64.Emitter, mode runtimeabi.MemoryWorkerDetachModeV2, patches *[]callPatch,
) {
	e.MovRaxFromRdiDisp(workerMemoryTLSOff)
	e.MovRdiRax()
	e.Emit(0xbe, byte(mode), 0, 0, 0) // mov esi, mode
	e.PushRbp()
	e.MovRbpRsp()
	e.Emit(0x48, 0x83, 0xe4, 0xf0) // and rsp, -16
	*patches = append(*patches, callPatch{
		at: e.CallRel32(), name: runtimeabi.MemoryRuntimeWorkerDetachV2Symbol,
	})
	e.Leave()
}

func emitRequireActorWorkerMemory(e *x64.Emitter) error {
	e.TestEaxEax()
	ok := e.JzRel32()
	if err := emitFatalActorDiagnostic(
		e, "tetra: actor worker allocator binding failed\n", 70,
	); err != nil {
		return err
	}
	return x64.PatchRel32(e.Buf, ok, len(e.Buf))
}
