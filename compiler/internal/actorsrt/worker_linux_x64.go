package actorsrt

import (
	"sort"
	"strings"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	linuxMainWorkerOff         = (schedSize + actorClockStateBytes + 63) &^ 63
	linuxWorkerBytes           = 256
	linuxMaxActorWorkers       = runtimeabi.MaximumCPUWorkersV1
	linuxReactorWorkerOff      = linuxMainWorkerOff + linuxWorkerBytes*linuxMaxActorWorkers
	linuxActorWorkerStackBytes = 64 * 1024
	linuxActorTurnBytes        = 128

	workerSelfOff        = 0  // u64
	workerSchedulerOff   = 8  // u64
	workerSavedRspOff    = 16 // u64
	workerShadowTokenOff = 24 // u64
	workerActiveActorOff = 32 // u64; zero between turns
	workerActorIndexOff  = 40 // u32
	workerSendOpenOff    = 44 // u32; one while a typed send owns the lock
	workerPhysicalIDOff  = 48 // u32; zero for main
	workerTIDOff         = 52 // u32; kernel owns the word while a child lives
	workerMemoryTLSOff   = 56 // u64
	workerStackMapOff    = 64 // u64
	workerSignalStackOff = 72 // u64
	workerCloneArgsOff   = 96
)

type linuxActorWorkers struct {
	limit          int
	memory         bool
	waitIO         bool
	stackfulAwait  bool
	scopedFutures  bool
	scopedThreads  bool
	scopedChannels bool
	faultTrace     bool
}

func emitBindLinuxMainActorWorker(e *x64.Emitter) error {
	e.MovRaxR15()
	e.AddRaxImm32(linuxMainWorkerOff)
	e.MovRdiRax()
	e.MovMem64RdiDispRax(workerSelfOff)
	e.MovRaxR15()
	e.MovMem64RdiDispRax(workerSchedulerOff)
	e.MovRsiRdi()
	e.MovEdiImm32(0x1001) // ARCH_SET_GS; the allocator owns FS.
	e.MovEaxImm32(158)    // arch_prctl
	e.Syscall()
	return emitRequireActorMapping(e)
}

// These instructions access the calling thread's control record. The runtime
// installs GS before dispatch and does not use it to carry an actor's stack.
func emitLoadLinuxActorWorker(e *x64.Emitter) {
	e.Emit(0x65, 0x48, 0x8b, 0x04, 0x25, workerSelfOff, 0, 0, 0) // mov rax, gs:[self]
}

func emitLoadLinuxActiveActor(e *x64.Emitter) {
	e.Emit(0x65, 0x48, 0x8b, 0x04, 0x25, workerActiveActorOff, 0, 0, 0)
}

func emitClearLinuxActiveActor(e *x64.Emitter) {
	emitLoadLinuxActorWorker(e)
	e.MovRdiRax()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(workerActiveActorOff)
}

func emitLinuxActorWorkerHook(e *x64.Emitter, name string, patches *[]callPatch) {
	e.PushRbp()
	e.MovRbpRsp()
	e.Emit(0x48, 0x83, 0xe4, 0xf0) // and rsp, -16
	emitLoadLinuxActorWorker(e)
	e.MovRdiRax()
	*patches = append(*patches, callPatch{at: e.CallRel32(), name: name})
	e.Leave()
}

func emitLinuxActorLockTurn(e *x64.Emitter, patches *[]callPatch) error {
	emitLinuxActorWorkerHook(e, actorEnterRuntime, patches)
	e.TestEaxEax()
	entered := e.JzRel32()
	// A stop or linked exit can arrive while the actor runs user code. Park
	// the actor at this boundary without executing the requested operation.
	*patches = append(*patches, callPatch{at: e.CallRel32(), name: "__tetra_actor_yield"})
	e.Emit(0x0f, 0x0b)
	return x64.PatchRel32(e.Buf, entered, len(e.Buf))
}

func emitLinuxActorCheckSend(e *x64.Emitter, want int32) error {
	e.Emit(0x65, 0x8b, 0x04, 0x25, workerSendOpenOff, 0, 0, 0) // mov eax, gs:[send]
	e.CmpEaxImm32(want)
	valid := e.JzRel32()
	if err := emitFatalActorDiagnostic(e, "tetra: invalid typed message operation\n", 70); err != nil {
		return err
	}
	return x64.PatchRel32(e.Buf, valid, len(e.Buf))
}

func linuxActorEntrySlots(name string) (int, bool) {
	switch {
	case strings.HasPrefix(name, "__tetra_actor_"),
		strings.HasPrefix(name, "__tetra_task_"),
		strings.HasPrefix(name, "__tetra_time_"),
		strings.HasPrefix(name, "__tetra_sleep_"),
		strings.HasPrefix(name, "__tetra_deadline_"),
		strings.HasPrefix(name, "__tetra_timer_"):
		signature, ok := runtimeabi.SignatureForSymbol(name)
		if !ok {
			return 0, false // Private calls are made with the turn lock held.
		}
		slots := signature.ParamSlots
		if x64abi.UsesCallerReturnBuffer(signature.ReturnSlots) {
			slots++
		}
		return slots, true
	default:
		return 0, false
	}
}

// Only exported calls enter the turn lock. Relative calls within the native
// runtime still resolve to the original bodies, including after a park.
func emitLinuxActorEntryWrappers(
	e *x64.Emitter, internal map[string]int, patches *[]callPatch,
) (map[string]int, error) {
	var names []string
	for name := range internal {
		if _, wrapped := linuxActorEntrySlots(name); wrapped {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	public := make(map[string]int, len(names))
	for _, name := range names {
		public[name] = len(e.Buf)
		slots, _ := linuxActorEntrySlots(name)
		if err := emitLinuxActorEntryWrapper(e, name, slots, patches); err != nil {
			return nil, err
		}
	}
	return public, nil
}

func emitLinuxActorEntryWrapper(
	e *x64.Emitter, name string, slots int, patches *[]callPatch,
) error {
	begin := name == "__tetra_actor_send_begin"
	slot := name == "__tetra_actor_send_slot"
	commit := name == "__tetra_actor_send_commit"
	e.PushRbp()
	e.MovRbpRsp()
	e.Emit(0x48, 0x83, 0xe4, 0xf0) // and rsp, -16
	e.PushRax()
	e.PushRdi()
	e.PushRsi()
	e.PushRdx()
	e.PushRcx()
	e.PushR8()
	e.PushR9()
	if slot || commit {
		if err := emitLinuxActorCheckSend(e, 1); err != nil {
			return err
		}
	} else {
		if err := emitLinuxActorCheckSend(e, 0); err != nil {
			return err
		}
		if err := emitLinuxActorLockTurn(e, patches); err != nil {
			return err
		}
	}
	e.PopR9()
	e.PopR8()
	e.PopRcx()
	e.PopRdx()
	e.PopRsi()
	e.PopRdi()
	e.PopRax()

	// Preserve the SysV stack arguments used by wide typed joins.
	const registers = 6
	if onStack := slots - registers; onStack > 0 {
		e.SubRspImm32(int32(x64.AlignStackSize(onStack * 8)))
		for i := 0; i < onStack; i++ {
			e.MovRaxFromRbpDisp(16 + int32(i)*8)
			e.MovMem64RspDispRax(int32(i) * 8)
		}
	}
	*patches = append(*patches, callPatch{at: e.CallRel32(), name: name})
	if slot {
		e.Leave()
		e.Ret()
		return nil
	}
	if begin {
		e.TestEaxEax()
		rejected := e.JnzRel32()
		// The lowering evaluates every payload before begin. A successful
		// begin keeps the lock across slot writes until commit publishes it.
		emitLoadLinuxActorWorker(e)
		e.MovRdiRax()
		e.MovMem32RdiDispImm32(workerSendOpenOff, 1)
		e.XorEaxEax()
		e.Leave()
		e.Ret()
		if err := x64.PatchRel32(e.Buf, rejected, len(e.Buf)); err != nil {
			return err
		}
	}
	e.PushRax()
	e.PushRdx()
	e.PushR8()
	e.PushR9()
	if commit {
		emitLoadLinuxActorWorker(e)
		e.MovRdiRax()
		e.MovMem32RdiDispImm32(workerSendOpenOff, 0)
	}
	emitLinuxActorWorkerHook(e, actorLeaveRuntime, patches)
	e.PopR9()
	e.PopR8()
	e.PopRdx()
	e.PopRax()
	e.Leave()
	e.Ret()
	return nil
}
