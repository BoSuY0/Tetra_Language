package actorsrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	actorSuspendIOABI = "tetra_actor_suspend_io_abi"
	actorWaitFDLinux  = "__tetra_actor_wait_fd_linux"
)

func emitLinuxActorIO(
	e *x64.Emitter, emitFunc func(string, func() error) error, enabled bool, patches *[]callPatch,
) error {
	if err := emitFunc(actorSuspendIOABI, func() error {
		e.PushRbx()
		*patches = append(*patches, callPatch{at: e.CallRel32(), name: "__tetra_actor_yield"})
		e.PopRbx()
		e.Ret()
		return nil
	}); err != nil || !enabled {
		return err
	}
	return emitFunc(runtimeabi.ActorWaitFDSymbol, func() error {
		// Prepend the scheduler to fd, interests, and deadline. The capability
		// is checked at the source boundary and is not part of the private ABI.
		emitLinuxActorSchedulerCall(e, actorWaitFDLinux, 3, patches)
		e.Ret()
		return nil
	})
}
