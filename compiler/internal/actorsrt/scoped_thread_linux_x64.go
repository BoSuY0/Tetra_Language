package actorsrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

const actorThreadWorkerOff = 4 // u32 in the scoped frame, zero for ordinary futures

func emitScopedThreadStart(e *x64.Emitter, patches *[]callPatch) error {
	// Reject other domains before the scheduler publishes the job. Pass the
	// original binding, never substitute the process's binding for the caller's.
	e.MovRaxImm64(runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xc6) // cmp rsi, rax
	wrongDomain := e.JnzRel32()
	e.MovRaxImm64(runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	e.CmpRaxRdx()
	wrongAuthority := e.JnzRel32()
	emitLinuxActorSchedulerCall(e, runtimeabi.ActorThreadStartSymbol+"_linux", 3, patches)
	e.Ret()
	for _, jump := range []int{wrongDomain, wrongAuthority} {
		if err := x64.PatchRel32(e.Buf, jump, len(e.Buf)); err != nil {
			return err
		}
	}
	e.XorEaxEax()
	e.Ret()
	return nil
}

func emitScopedThreadJoin(e *x64.Emitter, patches *[]callPatch) {
	e.Emit(0x89, 0xff)             // mov edi, edi
	e.Emit(0x48, 0xc1, 0xe6, 0x20) // shl rsi, 32
	e.Emit(0x48, 0x09, 0xf7)       // or rdi, rsi: pack scope identity and generation
	e.Emit(0x48, 0x89, 0xd6)       // mov rsi, rdx: thread handle
	emitLinuxActorSchedulerCall(e, runtimeabi.ActorThreadJoinSymbol+"_linux", 2, patches)
	e.MovRdxRax()
	e.Emit(0x48, 0xc1, 0xea, 0x20) // shr rdx, 32: result status
	e.Emit(0x89, 0xc0)             // mov eax, eax: result value
	e.Ret()
}

// RDI identifies the current frame. The scheduler pins a thread before
// publishing it and establishes its Memory attachment before running user code.
// Return a forward jump from the managed callback, or fall through for a future.
func emitScopedThreadDispatch(e *x64.Emitter) (int, error) {
	e.MovEcxFromRdiDisp(actorThreadWorkerOff)
	e.TestEcxEcx()
	future := e.JzRel32()
	e.Emit(0x65, 0x8b, 0x04, 0x25, workerPhysicalIDOff, 0, 0, 0) // mov eax, gs:[id]
	e.Emit(0x39, 0xc1)                                           // cmp ecx, eax
	invalid := []int{e.JnzRel32()}
	e.Emit(0x65, 0x48, 0x8b, 0x04, 0x25, workerMemoryTLSOff, 0, 0, 0)
	e.TestRaxRax()
	invalid = append(invalid, e.JzRel32())

	// Check the physical thread's FS base against its published attachment.
	e.PushRdi()
	e.PushRax()
	e.SubRspImm32(8)
	e.MovEdiImm32(0x1003)    // ARCH_GET_FS
	e.Emit(0x48, 0x89, 0xe6) // mov rsi, rsp
	e.MovEaxImm32(158)       // arch_prctl
	e.Syscall()
	e.Emit(0x48, 0x8b, 0x14, 0x24) // mov rdx, [rsp]
	e.AddRspImm32(8)
	e.PopRcx()
	e.PopRdi()
	e.TestEaxEax()
	invalid = append(invalid, e.JnzRel32())
	e.Emit(0x48, 0x39, 0xca) // cmp rdx, rcx
	invalid = append(invalid, e.JnzRel32())

	e.MovEcxFromRdiDisp(0) // mapped frame bytes
	e.MovRaxFromRdiDisp(actorFutureEntryOff)
	e.Emit(0x48, 0x8b, 0x74, 0x0f, 0xf8) // mov rsi, [rdi+rcx-8]: authority
	e.Emit(0x48, 0x8b, 0x7c, 0x0f, 0xf0) // mov rdi, [rdi+rcx-16]: domain
	e.Emit(0xff, 0xd0)                   // call rax
	done := e.JmpRel32()
	for _, jump := range invalid {
		if err := x64.PatchRel32(e.Buf, jump, len(e.Buf)); err != nil {
			return 0, err
		}
	}
	if err := emitFatalActorDiagnostic(
		e, "tetra: invalid scoped thread Memory attachment\n", 70,
	); err != nil {
		return 0, err
	}
	return done, x64.PatchRel32(e.Buf, future, len(e.Buf))
}
