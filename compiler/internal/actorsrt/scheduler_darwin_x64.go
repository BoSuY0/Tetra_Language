package actorsrt

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/format/tobj"
)

const actorDarwinSyscall = "tetra_actor_darwin_syscall_abi"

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
	abi := x64abi.MacSysV()
	return buildSysVUnixX64WithOptions(
		entries, abi.SysMmap, abi.SysMunmap, 0x1002, false, false,
		SurfaceHostIPCOptions{}, true, clock, false,
		defaultMailboxBytes, defaultMailboxDepth, maxLinuxActorSlots,
		linuxActorWorkers{
			limit: 1, waitIO: waitIO, stackfulAwait: stackfulAwait, scopedFutures: scopedFutures,
		},
	)
}

func emitDarwinActorSyscall(e *x64.Emitter) error {
	// Move the six syscall arguments from the seven-argument SysV call.
	e.MovEaxEdi()
	e.MovRdiRsi()
	e.Emit(0x48, 0x89, 0xd6) // mov rsi, rdx
	e.Emit(0x48, 0x89, 0xca) // mov rdx, rcx
	e.Emit(0x4d, 0x89, 0xc2) // mov r10, r8
	e.Emit(0x4d, 0x89, 0xc8) // mov r8, r9
	e.MovR9FromRspDisp(8)
	e.Syscall()
	if err := emitNormalizeDarwinError(e); err != nil {
		return err
	}
	e.Ret()
	return nil
}

// XNU reports errors as positive errno values with the carry flag set.
func emitNormalizeDarwinError(e *x64.Emitter) error {
	success := e.JaeRel32()
	e.NegRax()
	return x64.PatchRel32(e.Buf, success, len(e.Buf))
}
