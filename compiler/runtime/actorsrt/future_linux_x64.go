package actorsrt

import (
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/runtime/runtimeabi"
)

const (
	actorSpawnFutureABI    = "tetra_actor_spawn_future_abi"
	actorCompactResumeABI  = "tetra_actor_compact_resume_abi"
	actorScopeExitLinux    = "__tetra_actor_scope_exit_linux"
	actorFutureWaitSetOff  = 472
	actorFutureFrameOff    = 480
	actorScopeFieldsOff    = 488
	actorScopeFieldsTail   = 496
	actorFutureCanceledOff = 504
	actorLastSenderHighOff = 508
	actorFutureEntryOff    = 32
)

func emitLinuxActorFutures(
	e *x64.Emitter, emitFunc func(string, func() error) error, enabled, linux bool,
	patches *[]callPatch,
) error {
	if linux {
		if err := emitFunc(actorCompactResumeABI, func() error {
			e.MovRaxRdi()
			e.MovRdiRsi()
			e.Emit(0xff, 0xe0) // jmp rax: resume on the scheduler's stack
			return nil
		}); err != nil {
			return err
		}
	}
	if err := emitFunc(actorSpawnFutureABI, func() error {
		// The scheduler holds the turn lock until it installs the capture frame.
		e.PushRbx()
		e.PushR12()
		e.PushR13()
		e.MovEdiImm32(0) // A future uses a continuation instead of an entry ID.
		*patches = append(*patches, callPatch{at: e.CallRel32(), name: "__tetra_actor_spawn"})
		e.PopR13()
		e.PopR12()
		e.PopRbx()
		e.Ret()
		return nil
	}); err != nil || !enabled {
		return err
	}
	type futureBridge struct {
		name string
		args int
	}
	bridges := []futureBridge{
		{runtimeabi.ActorScopeOpenSymbol, 1},
		{runtimeabi.ActorScopeCancelSymbol, 1},
		{runtimeabi.ActorScopeCloseSymbol, 1},
		{runtimeabi.ActorFutureStartSymbol, 1},
		{runtimeabi.ActorFutureArgumentSymbol, 1},
		{runtimeabi.ActorFutureCompleteSymbol, 2},
		{runtimeabi.ActorFutureWaitSymbol, 3},
		{runtimeabi.ActorFutureSelectSymbol, 1},
	}
	if linux {
		bridges = append(bridges, futureBridge{runtimeabi.ActorCompactFutureStartSymbol, 2})
	}
	for _, bridge := range bridges {
		if err := emitFunc(bridge.name, func() error {
			if bridge.name == runtimeabi.ActorScopeCloseSymbol ||
				bridge.name == runtimeabi.ActorScopeCancelSymbol {
				e.Emit(0x89, 0xff)             // mov edi, edi
				e.Emit(0x48, 0xc1, 0xe6, 0x20) // shl rsi, 32
				e.Emit(0x48, 0x09, 0xf7)       // or rdi, rsi
			}
			emitLinuxActorSchedulerCall(e, bridge.name+"_linux", bridge.args, patches)
			if bridge.name == runtimeabi.ActorScopeOpenSymbol {
				e.MovRdxRax()
				e.Emit(0x48, 0xc1, 0xea, 0x20) // shr rdx, 32
				e.Emit(0x89, 0xc0)             // mov eax, eax
			}
			e.Ret()
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

func emitLinuxActorSchedulerCall(
	e *x64.Emitter, target string, args int, patches *[]callPatch,
) {
	if args >= 4 {
		e.Emit(0x49, 0x89, 0xc8) // mov r8, rcx
	}
	if args >= 3 {
		e.Emit(0x48, 0x89, 0xd1) // mov rcx, rdx
	}
	if args >= 2 {
		e.Emit(0x48, 0x89, 0xf2) // mov rdx, rsi
	}
	if args >= 1 {
		e.MovRsiRdi()
	}
	e.MovRdiR15()
	e.PushRbx()
	*patches = append(*patches, callPatch{at: e.CallRel32(), name: target})
	e.PopRbx()
}

// Tetra updates this bit while taking or resuming the turn lock. Read the
// current actor's bit without clobbering the mailbox and wait arguments.
func emitCurrentFutureCancellation(e *x64.Emitter) {
	e.PushRbx()
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedCurrentIdxOff)
	e.Emit(0x48, 0x89, 0xc3) // mov rbx, rax
	e.ShlRbxImm8(actorSizeShift)
	e.MovRaxFromRdiDisp(schedActorsPtrOff)
	e.AddRaxRbx()
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(actorFutureCanceledOff)
	e.PopRbx()
	e.TestEaxEax()
}
