package actorsrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
)

const actorGuardPageBytes = 4096

// Return the writable stack base. The inaccessible pages stay part of the
// reservation until the scheduler releases the complete actor stack.
func emitMapGuardedActorStack(
	e *x64.Emitter, stackBytes int32, sysMmap, mapFlags uint32, failed *[]int,
) error {
	darwin := sysMmap == darwinLibraryCall
	abi := x64abi.LinuxSysV()
	emitMmapAnonProtect(e, stackBytes+2*actorGuardPageBytes, sysMmap, mapFlags, 0)
	if failed == nil {
		if err := emitRequireUnixActorMapping(e, darwin); err != nil {
			return err
		}
	} else {
		e.TestRaxRax()
		*failed = append(*failed, e.JlRel32())
	}
	e.AddRaxImm32(actorGuardPageBytes)
	e.PushRax()
	e.MovRdiRax()
	e.MovEaxImm32(uint32(stackBytes))
	e.MovRsiRax()
	e.MovEdxImm32(3) // PROT_READ | PROT_WRITE
	if darwin {
		emitDarwinActorMemoryCall(e, "_mprotect")
		e.MovsxdRaxEax()
	} else {
		e.MovEaxImm32(abi.SysMprotect)
		e.Syscall()
	}
	e.TestRaxRax()
	writable := e.JzRel32()
	if failed == nil {
		if err := emitUnixActorStackMapFailure(e, darwin); err != nil {
			return err
		}
	} else {
		e.PopRax()
		e.AddRaxImm32(-actorGuardPageBytes)
		e.MovRdiRax()
		size := uint32(stackBytes + 2*actorGuardPageBytes)
		unmap := abi.SysMunmap
		if darwin {
			unmap = darwinLibraryCall
		}
		emitUnmapActorExtent(e, unmap, size)
		*failed = append(*failed, e.JmpRel32())
	}
	if err := x64.PatchRel32(e.Buf, writable, len(e.Buf)); err != nil {
		return err
	}
	e.PopRax()
	return nil
}

func emitRequireActorMapping(e *x64.Emitter) error {
	return emitRequireUnixActorMapping(e, false)
}

func emitRequireUnixActorMapping(e *x64.Emitter, darwin bool) error {
	e.TestRaxRax()
	mapped := e.JgeRel32()
	if err := emitUnixActorStackMapFailure(e, darwin); err != nil {
		return err
	}
	return x64.PatchRel32(e.Buf, mapped, len(e.Buf))
}

func emitActorStackMapFailure(e *x64.Emitter) error {
	return emitUnixActorStackMapFailure(e, false)
}

func emitUnixActorStackMapFailure(e *x64.Emitter, darwin bool) error {
	const message = "tetra: cannot map actor runtime memory\n"
	if darwin {
		return emitFatalUnixActorDiagnostic(e, message, 71, darwinLibraryCall, darwinLibraryCall)
	}
	return emitFatalActorDiagnostic(e, message, 71)
}

func emitUnmapActorExtent(e *x64.Emitter, sysMunmap, length uint32) {
	e.MovEaxImm32(length)
	e.MovRsiRax()
	if sysMunmap == darwinLibraryCall {
		emitDarwinActorMemoryCall(e, "_munmap")
		e.MovsxdRaxEax()
		return
	}
	e.MovEaxImm32(sysMunmap)
	e.Syscall()
}

func emitInitActorShadowStackForSavedActor(
	e *x64.Emitter, sysMunmap uint32, freshNormalStack bool, failed *[]int,
) error {
	// Preserve the normal-stack RSP. The next slot holds the actor pointer.
	e.PushRcx()
	e.MovEdiImm32(0)
	e.MovEaxImm32(ActorShadowStackExtentBytesV1)
	e.MovRsiRax()
	e.MovEdxImm32(1)   // SHADOW_STACK_SET_TOKEN
	e.MovEaxImm32(453) // map_shadow_stack
	e.Syscall()
	e.TestRaxRax()
	mapped := e.JgeRel32()
	if failed == nil {
		if err := emitActorStackMapFailure(e); err != nil {
			return err
		}
	} else {
		e.PopRcx()
		if freshNormalStack {
			e.MovRaxRcx()
			e.AddRaxImm32(48 - stackSize - actorGuardPageBytes)
			e.MovRdiRax()
			emitUnmapActorExtent(e, sysMunmap, stackSize+2*actorGuardPageBytes)
		}
		*failed = append(*failed, e.JmpRel32())
	}
	if err := x64.PatchRel32(e.Buf, mapped, len(e.Buf)); err != nil {
		return err
	}

	// Keep the old mapping until a replacement has been reserved.
	e.MovRdxRax()
	emitMovRdiFromRspDisp(e, 8)
	e.MovRaxFromRdiDisp(actorShadowStackBaseOff)
	e.TestRaxRax()
	empty := e.JzRel32()
	e.MovRdiRax()
	emitUnmapActorExtent(e, sysMunmap, ActorShadowStackExtentBytesV1)
	if err := x64.PatchRel32(e.Buf, empty, len(e.Buf)); err != nil {
		return err
	}
	emitMovRdiFromRspDisp(e, 8)
	e.MovMem64RdiDispRdx(actorShadowStackBaseOff)
	e.MovRaxRdx()
	e.AddRaxImm32(ActorShadowStackExtentBytesV1 - 8)
	e.MovMem64RdiDispRax(actorShadowTokenOff)
	e.PopRcx()
	return nil
}
