package actorsrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

func emitScopedChannelBridges(
	e *x64.Emitter, emitFunc func(string, func() error) error, patches *[]callPatch,
) error {
	for _, bridge := range []struct {
		name string
		args int
	}{
		{runtimeabi.ActorChannelOpenSymbol, 1},
		{runtimeabi.ActorChannelControlSymbol, 3},
		{runtimeabi.ActorChannelSlotSymbol, 4},
	} {
		if err := emitFunc(bridge.name, func() error {
			emitLinuxActorSchedulerCall(e, bridge.name+"_linux", bridge.args, patches)
			e.Ret()
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

func emitScopedChannelTrim(e *x64.Emitter, patches *[]callPatch) error {
	// Root has dropped its values and drained scoped workers. Use the full
	// Memory provider's process trim to drain releases before they detach.
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedCurrentIdxOff)
	e.TestEaxEax()
	skip := e.JnzRel32()
	e.SubRspImm32(8) // The caller saved the actor's exit code on its stack.
	*patches = append(*patches, callPatch{
		at: e.CallRel32(), name: runtimeabi.MemoryRuntimeTrimV2Symbol,
	})
	e.AddRspImm32(8)
	e.TestEaxEax()
	ok := e.JzRel32()
	if err := emitFatalActorDiagnostic(
		e, "tetra: native channel remote release drain failed\n", 70,
	); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, ok, len(e.Buf)); err != nil {
		return err
	}
	return x64.PatchRel32(e.Buf, skip, len(e.Buf))
}
