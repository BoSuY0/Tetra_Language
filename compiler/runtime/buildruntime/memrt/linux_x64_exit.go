package memrt

import (
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

// linuxX64MemoryExitCoordinatorSymbol is the hidden standalone exit
// coordinator of tetra.memrt.lifecycle-binding.v1 (final_memory_trim,
// freeze_transaction_order, freeze_order, frozen_shutdown_entry, post_root):
// the generated process entry calls it exactly once on the retained main
// thread after the main worker detached. It performs the final trim, the
// release CAS ACTIVE_NONE1 -> QUIESCING_COORDINATOR1, then calls the freeze
// transaction, the freeze coordinator, the plan-driven shutdown and the seal
// coordinator in that fixed order. SysV, no arguments, rax = packed
// MemrtStatusV2: OK at SEALED_NONE1, NOT_INITIALIZED while UNCLAIMED,
// SHUT_DOWN on a terminal tuple. Every other entry tuple, a non-OK final trim,
// a lost quiesce CAS or a non-OK stage is fatal70 (MEMRT2019) because the
// process has closed admission and must never trim, freeze or unmap twice.
const linuxX64MemoryExitCoordinatorSymbol = runtimeabi.MemoryRuntimeV2ExitCoordinatorSymbol

// emitMemoryRuntimeExitCoordinatorV1 emits the exit coordinator body. rbx is
// pushed only to keep rsp 16-byte aligned at every stage call.
func emitMemoryRuntimeExitCoordinatorV1(ctx memoryRuntimeLifecycleEmitter) {
	e := ctx.e
	var fatal []int
	e.PushRbx()
	emitMemoryRuntimeLifecycleAuthorityToRax(e, ctx.relocs)
	e.Emit(0x48, 0x8b, 0x00) // mov rax, [rax]: acquire load of the control word
	e.CmpRaxImm32(int32(linuxX64MemoryLifecycleControlActive))
	activeAt := e.JzRel32()
	e.TestRaxRax()
	claimedAt := e.JnzRel32()
	emitMemoryRuntimeExitReturn(e, runtimeabi.MemoryRuntimeV2StatusNotInitialized)
	patchMemoryRuntimeJump(e, claimedAt, len(e.Buf))
	for _, control := range memoryRuntimeLifecycleTerminalControls() {
		e.CmpRaxImm32(int32(control))
		nextAt := e.JnzRel32()
		emitMemoryRuntimeExitReturn(e, runtimeabi.MemoryRuntimeV2StatusShutDown)
		patchMemoryRuntimeJump(e, nextAt, len(e.Buf))
	}
	fatal = append(fatal, e.JmpRel32())

	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
	// final_memory_trim: exactly one trim, OK with detail 0.
	emitMemoryRuntimeExitCall(e, ctx.relocs, runtimeabi.MemoryRuntimeTrimV2Symbol)
	e.TestRaxRax()
	fatal = append(fatal, e.JnzRel32())
	// Coordinator release CAS ACTIVE_NONE1 -> QUIESCING_COORDINATOR1.
	emitMemoryRuntimeLifecycleAuthorityToRsi(e, ctx.relocs)
	e.MovEaxImm32(uint32(linuxX64MemoryLifecycleControlActive))
	e.MovEcxImm32(uint32(linuxX64MemoryLifecycleControlQuiescing))
	emitMemoryRuntimeLifecycleLockCmpxchgRsi(e)
	fatal = append(fatal, e.JnzRel32())
	for _, stage := range []string{
		linuxX64MemoryFreezeTeardownPlanSymbol,
		linuxX64MemoryFreezeCoordinatorSymbol,
		runtimeabi.MemoryRuntimeShutdownV2Symbol,
		linuxX64MemorySealCoordinatorSymbol,
	} {
		emitMemoryRuntimeExitCall(e, ctx.relocs, stage)
		e.TestRaxRax()
		fatal = append(fatal, e.JnzRel32())
		if ctx.hostedIsland && stage == runtimeabi.MemoryRuntimeShutdownV2Symbol {
			emitHostedIslandArenaRelease(ctx)
			e.TestRaxRax()
			fatal = append(fatal, e.JnzRel32())
		}
	}
	emitMemoryRuntimeExitReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)

	fatalAt := len(e.Buf)
	for _, at := range fatal {
		patchMemoryRuntimeJump(e, at, fatalAt)
	}
	emitWorkerFatalDiagnostic(
		e,
		runtimeabi.MemoryRuntimeV2LifecycleExitFatalDiagnosticCode,
		runtimeabi.MemoryRuntimeV2LifecycleFatalMessage,
	)
}

func emitMemoryRuntimeExitCall(e *x64.Emitter, relocs *[]tobj.Reloc, symbol string) {
	at := e.CallRel32()
	*relocs = append(*relocs, tobj.Reloc{
		Kind: tobj.RelocCallRel32, At: uint32(at), Name: symbol,
	})
}

func emitMemoryRuntimeExitReturn(e *x64.Emitter, status runtimeabi.MemoryRuntimeV2StatusCode) {
	emitMemoryRuntimeV2Status(e, status)
	e.PopRbx()
	e.Ret()
}
