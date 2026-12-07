package actorsrt

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
)

const actorDarwinSyscall = "tetra_actor_darwin_syscall_abi"

// A zero selector routes the shared Unix emitter to libSystem. The remaining
// selectors belong to the private self-hosted scheduler bridge, not Darwin.
const darwinLibraryCall = 0

func BuildMacOSX64Scheduler(
	entries []string, deterministic, waitIO, stackfulAwait, scopedFutures bool,
) (*tobj.Object, error) {
	if deterministic && waitIO {
		return nil, fmt.Errorf("I/O readiness requires a monotonic actor clock")
	}
	clock := actorClockMonotonic
	if deterministic {
		clock = actorClockDeterministic
	}
	return buildSysVUnixX64WithOptions(
		entries, darwinLibraryCall, darwinLibraryCall, 0x1002, false, false,
		SurfaceHostIPCOptions{}, true, clock, false,
		defaultMailboxBytes, defaultMailboxDepth, maxLinuxActorSlots,
		linuxActorWorkers{
			limit: 1, waitIO: waitIO, stackfulAwait: stackfulAwait, scopedFutures: scopedFutures,
		},
	)
}

func emitDarwinActorSyscall(e *x64.Emitter) error {
	// Remove the selector from the seven-argument System V call.
	e.MovEaxEdi()
	e.MovRdiRsi()
	e.Emit(0x48, 0x89, 0xd6) // mov rsi, rdx
	e.Emit(0x48, 0x89, 0xca) // mov rdx, rcx
	e.Emit(0x4c, 0x89, 0xc1) // mov rcx, r8
	e.Emit(0x4d, 0x89, 0xc8) // mov r8, r9
	e.MovR9FromRspDisp(8)
	calls := []struct {
		symbol string
		wide   bool
	}{
		{"_exit", false},
		{"_close", false},
		{"_munmap", false},
		{"_fcntl", false},
		{"_clock_gettime_nsec_np", true},
		{"_mmap", true},
		{"_kqueue", false},
		{"_kevent", false},
	}
	var failures []int
	for i, call := range calls {
		e.CmpEaxImm32(int32(i + 1))
		next := e.JnzRel32()
		e.XorEaxEax() // no vector arguments to variadic fcntl
		e.CallSysVImport(call.symbol)
		switch call.symbol {
		case "_exit":
			e.Emit(0x0f, 0x0b)
		case "_clock_gettime_nsec_np":
			e.Ret()
		default:
			if !call.wide {
				e.MovsxdRaxEax()
			}
			e.TestRaxRax()
			failures = append(failures, e.JlRel32())
			e.Ret()
		}
		if err := x64.PatchRel32(e.Buf, next, len(e.Buf)); err != nil {
			return err
		}
	}
	e.Emit(0x0f, 0x0b) // fail closed on an unknown selector
	errnoOffset := len(e.Buf)
	for _, failure := range failures {
		if err := x64.PatchRel32(e.Buf, failure, errnoOffset); err != nil {
			return err
		}
	}
	e.CallSysVImport("___error")
	e.Emit(0x8b, 0x00) // mov eax, dword ptr [rax]
	e.NegRax()
	e.Ret()
	return nil
}

// Keep the registers that the Unix actor emitter expects a syscall to preserve.
func emitDarwinActorMemoryCall(e *x64.Emitter, name string) {
	e.Emit(0x57, 0x56, 0x52, 0x41, 0x50, 0x41, 0x51, 0x41, 0x52)
	e.CallSysVImport(name)
	e.Emit(0x41, 0x5a, 0x41, 0x59, 0x41, 0x58, 0x5a, 0x5e, 0x5f)
}

func emitActorExitCall(e *x64.Emitter, sysExit uint32) {
	if sysExit == darwinLibraryCall {
		e.CallSysVImport("_exit")
		return
	}
	e.MovEaxImm32(sysExit)
	e.Syscall()
}
