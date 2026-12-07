package actorsrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/faultabi"
	"tetra_language/compiler/internal/format/tobj"
)

const (
	actorStackHandler  = "__tetra_actor_stack_signal"
	actorStackRestorer = "__tetra_actor_stack_signal_return"
)

type actorStackFault struct {
	e           *x64.Emitter
	workerLocal bool
	trace       bool
	stackBytes  int32
	frameBytes  int32
	patches     *[]callPatch
	relocs      []tobj.Reloc
}

func (s *actorStackFault) rootAddress() {
	s.relocs = append(s.relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: uint32(s.e.LeaRaxRipDisp()),
	})
}

func (s *actorStackFault) install(mmap, flags uint32, leas *[]leaPatch) error {
	const alternateBytes = 64 * 1024
	e := s.e
	if !s.workerLocal {
		s.rootAddress()
		e.MovRdiRax()
		e.MovRaxR15()
		e.MovMem64RdiDispRax(0)
	}
	if err := emitMapGuardedActorStack(e, alternateBytes, mmap, flags, nil); err != nil {
		return err
	}
	e.SubRspImm32(32)
	e.MovMem64RspDispRax(0)
	e.XorEaxEax()
	e.MovMem64RspDispRax(8)
	e.MovEaxImm32(alternateBytes)
	e.MovMem64RspDispRax(16)
	emitLeaRdiRspDisp(e, 0)
	e.Emit(0x31, 0xf6) // xor esi, esi
	e.MovEaxImm32(131) // sigaltstack
	e.Syscall()
	if err := emitRequireActorMapping(e); err != nil {
		return err
	}
	*leas = append(*leas, leaPatch{at: e.LeaRaxRipDisp(), name: actorStackHandler})
	e.MovMem64RspDispRax(0)
	e.MovEaxImm32(0x0c000004) // SA_ONSTACK | SA_RESTORER | SA_SIGINFO
	e.MovMem64RspDispRax(8)
	*leas = append(*leas, leaPatch{at: e.LeaRaxRipDisp(), name: actorStackRestorer})
	e.MovMem64RspDispRax(16)
	e.XorEaxEax()
	e.MovMem64RspDispRax(24)
	e.MovEdiImm32(11) // SIGSEGV
	emitLeaRsiRspDisp(e, 0)
	e.XorEdxEdx()
	e.MovR10dImm32(8) // Kernel sigset size.
	e.MovEaxImm32(13) // rt_sigaction
	e.Syscall()
	e.AddRspImm32(32)
	return emitRequireActorMapping(e)
}

func (s *actorStackFault) handler() error {
	e := s.e
	if s.trace {
		e.PushRdx() // Preserve the kernel context across guard detection.
	}
	e.MovRaxRsi() // Kernel siginfo.
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(8)
	e.CmpEaxImm32(2) // SEGV_ACCERR
	generic := []int{e.JnzRel32()}
	e.MovRaxFromRdiDisp(16)
	e.MovR8Rax() // Fault address.
	var checkWorker []int
	if s.workerLocal {
		emitLoadLinuxActiveActor(e)
		e.TestRaxRax()
		checkWorker = append(checkWorker, e.JzRel32())
	} else {
		s.rootAddress()
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(0)
		e.MovR15Rax()
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(schedActorsPtrOff)
		e.TestRaxRax()
		generic = append(generic, e.JzRel32())
		actorPtrInRax(e)
	}
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(actorStackInitRspOff)
	e.TestRaxRax()
	checkWorker = append(checkWorker, e.JzRel32())

	e.AddRaxImm32(-s.stackBytes - actorGuardPageBytes + s.frameBytes)
	checkWorker = append(checkWorker, emitActorGuardAddressCheck(e, s.stackBytes)...)
	if err := s.fail(4, "tetra: actor stack guard page fault\n"); err != nil {
		return err
	}
	for _, jump := range checkWorker {
		if err := x64.PatchRel32(e.Buf, jump, len(e.Buf)); err != nil {
			return err
		}
	}
	if s.workerLocal {
		emitLoadLinuxActorWorker(e)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(workerStackMapOff)
		e.TestRaxRax()
		generic = append(generic, e.JzRel32())
		generic = append(generic, emitActorGuardAddressCheck(e, linuxActorWorkerStackBytes)...)
		if err := s.fail(5, "tetra: worker stack guard page fault\n"); err != nil {
			return err
		}
	}
	for _, jump := range generic {
		if err := x64.PatchRel32(e.Buf, jump, len(e.Buf)); err != nil {
			return err
		}
	}
	return s.fail(256+11, "tetra: invalid memory access (SIGSEGV)\n")
}

func (s *actorStackFault) fail(reason uint32, message string) error {
	if !s.trace {
		return emitFatalActorDiagnostic(s.e, message, 139)
	}
	e := s.e
	e.PopRdx()
	e.MovEdiImm32(reason)
	faultabi.EmitSignalContext(e)
	*s.patches = append(*s.patches, callPatch{at: faultabi.EmitReport(e), name: faultabi.Report})
	return nil
}

// Fall through for addresses in either guard. The caller patches the other addresses.
func emitActorGuardAddressCheck(e *x64.Emitter, stackBytes int32) []int {
	e.MovRdxRax()
	e.MovRaxR8()
	e.Emit(0x48, 0x29, 0xd0) // sub rax, rdx
	e.CmpRaxImm32(actorGuardPageBytes)
	lowerGuard := e.JbRel32()
	e.CmpRaxImm32(actorGuardPageBytes + stackBytes)
	insideStack := e.JbRel32()
	e.CmpRaxImm32(2*actorGuardPageBytes + stackBytes)
	outside := e.JaeRel32()
	if err := x64.PatchRel32(e.Buf, lowerGuard, len(e.Buf)); err != nil {
		panic(err)
	}
	return []int{insideStack, outside}
}

func emitFatalActorDiagnostic(e *x64.Emitter, message string, status uint32) error {
	return emitFatalUnixActorDiagnostic(e, message, status, 1, 231)
}

func emitFatalUnixActorDiagnostic(
	e *x64.Emitter, message string, status, sysWrite, sysExit uint32,
) error {
	e.MovEdiImm32(2)
	address := e.LeaRsiRipDisp()
	e.MovEdxImm32(uint32(len(message)))
	if sysWrite == darwinLibraryCall {
		e.CallSysVImport("_write")
	} else {
		e.MovEaxImm32(sysWrite)
		e.Syscall()
	}
	e.MovEdiImm32(status)
	emitActorExitCall(e, sysExit)
	e.Emit(0x0f, 0x0b)
	if err := x64.PatchRel32(e.Buf, address, len(e.Buf)); err != nil {
		return err
	}
	e.Buf = append(e.Buf, message...)
	return nil
}
