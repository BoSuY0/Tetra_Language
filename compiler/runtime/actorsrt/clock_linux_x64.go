package actorsrt

import (
	"fmt"
	"strings"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/backend/x64abi"
	"tetra_language/compiler/ir/format/tobj"
	buildactors "tetra_language/compiler/runtime/buildruntime/actors"
	"tetra_language/compiler/runtime/runtimeabi"
)

const (
	actorClockStateOff   = schedSize
	actorClockStateBytes = 344 + 64 + 64*12 // clock, monitor packet, inbound watches
	actorLastDeadlineMS  = 0x7ffffffe
	actorClockInit       = "__tetra_actor_clock_init"
	actorClockRead       = "__tetra_actor_clock_read"
	actorClockStop       = "__tetra_actor_clock_stop"
	actorAdoptNode       = "__tetra_actor_adopt_node"
	actorResumeNode      = "__tetra_actor_resume_node"
	actorDecodeSender    = "__tetra_actor_decode_node_sender"
	actorNodeMembership  = "__tetra_actor_node_membership"
	actorNodeDelivery    = "__tetra_actor_node_delivery_failed"
	actorMonitorRegister = "__tetra_actor_register_remote_monitor"
	actorMonitorCancel   = "__tetra_actor_cancel_remote_monitor"
	actorMonitorReceive  = "__tetra_actor_receive_monitor"
	actorQueueMonitor    = "tetra_actor_queue_monitor_down_abi"
	actorExportNode      = "__tetra_actor_export_node_entry"
	actorNodeRequest     = "__tetra_actor_spawn_node_request"
	actorNodeReply       = "__tetra_actor_spawn_node_reply"
	actorNodeSpawnAsync  = "__tetra_actor_spawn_node_async"
	actorSpawnNodeEntry  = "tetra_actor_spawn_node_entry_abi"
	actorReactorStart    = "tetra_actor_start_reactor_abi"
	actorReactorEntry    = "__tetra_actor_reactor_entry"
	actorReactorBoot     = "__tetra_actor_reactor_boot"
	actorMainStack       = "__tetra_actor_main_stack"
	actorSchedulerLoop   = "__tetra_actor_scheduler_loop"
	actorFinishLinks     = "__tetra_actor_finish_links"
	actorLinkLocal       = "__tetra_actor_link_local"
	actorSupervisorLocal = "__tetra_actor_supervisor_child_local"
	actorSupervisorStore = "__tetra_actor_supervisor_set_local"
	actorQueueLinkExit   = "tetra_actor_queue_link_exit_abi"
	actorReserveLink     = "tetra_actor_reserve_link_abi"
	actorSaveTurn        = "__tetra_actor_save_turn"
	actorEnterRuntime    = "__tetra_actor_enter_runtime"
	actorLeaveRuntime    = "__tetra_actor_leave_runtime"
	actorWorkerEntry     = "__tetra_actor_worker_entry"
	actorWorkerPrepare   = "tetra_actor_prepare_worker_abi"
	actorWorkerLaunch    = "tetra_actor_launch_worker_abi"
	actorWorkerAbort     = "tetra_actor_abort_worker_abi"
	actorRunABI          = "tetra_actor_run_abi"
	actorDrainStoppedABI = "tetra_actor_drain_stopped_abi"
	actorTrimStacksABI   = "tetra_actor_trim_stacks_abi"
	actorReleaseStackABI = "tetra_actor_release_stack_abi"
	actorPumpNetworkABI  = "tetra_actor_pump_network_abi"
	defaultMailboxBytes  = 16 * 1024 * 1024
	defaultMailboxDepth  = 4096
	maxMailboxBytes      = 64 * 1024 * 1024
)

type LinuxSchedulerOptions struct {
	SurfaceHost    SurfaceHostIPCOptions
	Integrated     bool
	Owned          bool
	Monotonic      bool
	Deterministic  bool
	Mailbox        int
	MailboxDepth   int
	ActorLimit     int
	Workers        int
	WorkerMemory   bool
	WaitIO         bool
	StackfulAwait  bool
	ScopedFutures  bool
	ScopedThreads  bool
	ScopedChannels bool
	FaultTrace     bool
}

type actorClockMode byte

const (
	actorClockDisabled actorClockMode = iota
	actorClockMonotonic
	actorClockDeterministic
)

// BindActorScheduler closes the compiler-owned scheduler bridges before placement.
func BindActorScheduler(scheduler *tobj.Object, input []*tobj.Object, target string) error {
	remaining := map[string]int{
		actorRunABI: 1, actorDrainStoppedABI: 1, actorQueueLinkExit: 2, actorReserveLink: 3,
		actorSuspendIOABI: 2, actorSpawnFutureABI: 1,
		actorTrimStacksABI: 2, actorReleaseStackABI: 1, actorPumpNetworkABI: 1,
	}
	switch target {
	case "linux-x64":
		remaining[actorReactorStart] = 1
		remaining[actorPumpNetworkABI] = 2
		remaining[actorSpawnNodeEntry] = 1
		remaining[actorQueueMonitor] = 1
		remaining[actorSuspendIOABI] = 3
		remaining[actorWorkerPrepare] = 1
		remaining[actorWorkerLaunch] = 1
		remaining[actorWorkerAbort] = 1
		remaining[actorCompactResumeABI] = 1
	case "macos-x64":
		remaining[actorDarwinSyscall] = 4
	default:
		return fmt.Errorf("no native actor scheduler for %s", target)
	}
	isPrivate := func(name string) bool {
		if runtimeabi.IsActorFutureSymbol(strings.TrimSuffix(name, "_linux")) &&
			strings.HasSuffix(name, "_linux") {
			return true
		}
		if _, ok := remaining[name]; ok {
			return true
		}
		switch name {
		case actorReactorStart, actorWorkerPrepare, actorWorkerLaunch, actorWorkerAbort,
			actorDarwinSyscall, actorSpawnNodeEntry:
			return true
		case actorReactorEntry, actorReactorBoot, actorMainStack,
			actorClockInit, actorClockRead, actorClockStop, actorAdoptNode, actorResumeNode,
			actorDecodeSender, actorExportNode, actorNodeRequest, actorNodeReply, actorNodeSpawnAsync,
			actorNodeMembership, actorNodeDelivery, actorMonitorRegister, actorMonitorCancel,
			actorMonitorReceive, actorQueueMonitor,
			actorSchedulerLoop, actorFinishLinks, actorLinkLocal,
			actorSupervisorLocal, actorSupervisorStore,
			actorSaveTurn, actorEnterRuntime, actorLeaveRuntime,
			actorWorkerEntry, actorPublishSlot, actorWaitFDLinux, actorScopeExitLinux:
			return true
		default:
			return false
		}
	}
	for _, object := range input {
		for _, reloc := range object.Relocs {
			if isPrivate(reloc.Name) {
				return fmt.Errorf("module %q refers to private scheduler symbol", object.Module)
			}
		}
		for _, symbol := range object.Symbols {
			if isPrivate(symbol.Name) {
				return fmt.Errorf("module %q defines private scheduler symbol", object.Module)
			}
		}
	}
	for index := range scheduler.Relocs {
		reloc := &scheduler.Relocs[index]
		count, ok := remaining[reloc.Name]
		if !ok {
			continue
		}
		if count == 0 || reloc.Kind != tobj.RelocCCallRel32 || reloc.Addend != 0 {
			return fmt.Errorf("invalid actor scheduler bridge relocation to %q", reloc.Name)
		}
		// These bridges only take scalar SysV arguments.
		reloc.Kind = tobj.RelocCallRel32
		remaining[reloc.Name]--
	}
	for name, count := range remaining {
		if count != 0 {
			return fmt.Errorf("actor scheduler bridge %q is missing", name)
		}
	}
	scheduler.Module = "__actor_scheduler"
	return nil
}

// clone3 returns on a different stack in the child. Enter Tetra before the
// child touches any of the caller's stack slots.
func emitActorStartReactor(e *x64.Emitter, workerLocal bool, patches *[]callPatch) error {
	// This C symbol is only a bridge from the embedded clock. Do not accept
	// caller-selected clone flags, TLS, or an independent launch record.
	e.MovRaxR15()
	e.AddRaxImm32(actorClockStateOff)
	e.CmpRaxRdx()
	reject := []int{e.JnzRel32()}
	e.AddRaxImm32(40)        // Clone arguments in the clock state.
	e.Emit(0x48, 0x39, 0xf8) // cmp rax, rdi
	reject = append(reject, e.JnzRel32())
	e.MovRaxRsi()
	e.CmpRaxImm32(88)
	reject = append(reject, e.JnzRel32())
	e.MovRaxFromRdiDisp(0)
	e.CmpRaxImm32(0x3d0f00)
	reject = append(reject, e.JnzRel32())
	e.MovRaxFromRdiDisp(56)
	e.TestRaxRax() // Null FS base for this auxiliary thread.
	reject = append(reject, e.JnzRel32())

	entry := actorReactorEntry
	if workerLocal {
		entry = actorReactorBoot
	}
	if err := emitLinuxActorClone(e, entry, patches); err != nil {
		return err
	}
	return emitLinuxActorRejectedClone(e, reject)
}

func emitLinuxActorClone(e *x64.Emitter, entry string, patches *[]callPatch) error {
	e.Emit(0x49, 0x89, 0xd0) // mov r8, rdx: child input, preserved by syscall
	e.MovEaxImm32(435)       // clone3
	e.Syscall()
	e.TestRaxRax()
	parent := e.JnzRel32()
	e.MovRaxR8()
	e.MovRdiRax()
	*patches = append(*patches, callPatch{at: e.CallRel32(), name: entry})
	e.MovEdiEax()
	e.MovEaxImm32(60) // exit only the reactor thread
	e.Syscall()
	e.Emit(0x0f, 0x0b)
	if err := x64.PatchRel32(e.Buf, parent, len(e.Buf)); err != nil {
		return err
	}
	e.Ret()
	return nil
}

func emitLinuxActorRejectedClone(e *x64.Emitter, reject []int) error {
	for _, jump := range reject {
		if err := x64.PatchRel32(e.Buf, jump, len(e.Buf)); err != nil {
			return err
		}
	}
	e.MovEaxImm32(0xffff_ffea) // -EINVAL
	e.Emit(0x48, 0x98)         // cdqe
	e.Ret()
	return nil
}

func BuildLinuxX64Scheduler(entries []string, opt LinuxSchedulerOptions) (*tobj.Object, error) {
	bytes := opt.Mailbox
	if bytes == 0 {
		bytes = defaultMailboxBytes
	}
	if bytes < 4096 || bytes > maxMailboxBytes {
		return nil, fmt.Errorf("actor mailbox budget must be 4096 to 67108864 bytes")
	}
	depth := opt.MailboxDepth
	if depth == 0 {
		depth = defaultMailboxDepth
	}
	if depth < 1 || depth > maxMailboxBytes/msgSize {
		return nil, fmt.Errorf("actor mailbox depth must be 1 to %d messages", maxMailboxBytes/msgSize)
	}
	actorLimit := opt.ActorLimit
	if actorLimit == 0 {
		actorLimit = maxLinuxActorSlots
	}
	if actorLimit < 1 || actorLimit > maxLinuxActorSlots {
		return nil, fmt.Errorf("actor limit must be 1 to %d slots", maxLinuxActorSlots)
	}
	if opt.Workers < 0 || opt.Workers > linuxMaxActorWorkers {
		return nil, fmt.Errorf("actor worker count must be 0 to %d", linuxMaxActorWorkers)
	}
	if opt.WaitIO && (!opt.Integrated || opt.Owned || opt.Deterministic || !opt.Monotonic) {
		return nil, fmt.Errorf("I/O readiness requires the standalone monotonic Linux actor runtime")
	}
	if (opt.StackfulAwait || opt.ScopedFutures) && (!opt.Integrated || opt.Owned) {
		return nil, fmt.Errorf("stackful await requires the standalone Linux actor runtime")
	}
	if opt.ScopedThreads && (!opt.Integrated || !opt.Monotonic || !opt.ScopedFutures ||
		!opt.WorkerMemory || opt.Workers == 1 || opt.Owned || opt.SurfaceHost.enabled()) {
		return nil, fmt.Errorf("scoped threads require standalone parallel Memory workers")
	}
	if opt.ScopedChannels && !opt.ScopedThreads {
		return nil, fmt.Errorf("scoped channels require scoped threads")
	}
	workers := linuxActorWorkers{limit: opt.Workers, memory: opt.WorkerMemory, waitIO: opt.WaitIO}
	if !opt.Integrated || opt.Deterministic || opt.Owned || opt.SurfaceHost.enabled() {
		if opt.Workers > 1 {
			return nil, fmt.Errorf("parallel actors require the standalone Linux actor runtime")
		}
		workers = linuxActorWorkers{limit: 1, waitIO: opt.WaitIO}
	}
	if workers.limit == 1 {
		workers.memory = false
	}
	workers.stackfulAwait = opt.StackfulAwait
	workers.scopedFutures = opt.ScopedFutures
	workers.scopedThreads = opt.ScopedThreads
	workers.scopedChannels = opt.ScopedChannels
	workers.faultTrace = opt.FaultTrace
	clock := actorClockDisabled
	if opt.Monotonic && opt.Deterministic {
		return nil, fmt.Errorf("actor scheduler cannot use both monotonic and deterministic time")
	}
	if opt.Monotonic {
		clock = actorClockMonotonic
	} else if opt.Deterministic {
		clock = actorClockDeterministic
	}
	abi := x64abi.LinuxSysV()
	object, err := buildSysVUnixX64WithOptions(
		entries, abi.SysMmap, abi.SysMunmap, 0x22, opt.Integrated, true,
		opt.SurfaceHost, true, clock, opt.Owned, uint32(bytes), uint32(depth), int32(actorLimit),
		workers,
	)
	if err != nil {
		return nil, err
	}
	if opt.Integrated {
		if err := buildactors.AppendActorSwitchV2LinuxX64(object); err != nil {
			return nil, err
		}
	}
	return object, nil
}

// The Tetra clock exports use SysV. The old scheduler also calls this shim
// from native contexts that do not keep the SysV stack alignment.
func emitActorClockCall(
	e *x64.Emitter, name string, sysExit uint32, patches *[]callPatch,
) error {
	e.PushRdi()
	e.PushRbp()
	e.MovRbpRsp()
	e.Emit(0x48, 0x83, 0xe4, 0xf0) // and rsp, -16
	e.MovRdiR15()
	e.AddRdiImm32(actorClockStateOff)
	*patches = append(*patches, callPatch{at: e.CallRel32(), name: name})
	e.Leave()
	if name == actorClockRead {
		e.MovRdiR15()
		e.MovMem32RdiDispEax(schedTimeMsOff)
	}
	e.PopRdi()
	e.TestEaxEax()
	ok := e.JgeRel32()
	// Kernel timer failures cannot fall back to virtual time.
	e.MovEdiImm32(70)
	emitActorExitCall(e, sysExit)
	e.Emit(0x0f, 0x0b)
	return x64.PatchRel32(e.Buf, ok, len(e.Buf))
}

func emitRelativeActorDeadline(e *x64.Emitter, real bool) error {
	e.AddEaxEcx()
	if !real {
		return nil
	}
	// The clock read rounds down. Give positive delays up to one extra
	// millisecond so a due check cannot wake the actor before its delay.
	e.TestEcxEcx()
	zero := e.JzRel32()
	e.AddEaxImm32(1)
	if err := x64.PatchRel32(e.Buf, zero, len(e.Buf)); err != nil {
		return err
	}
	e.CmpEaxImm32(actorLastDeadlineMS)
	e.Emit(0x0f, 0x86, 0, 0, 0, 0) // jbe rel32
	valid := len(e.Buf) - 4
	e.MovEaxImm32(actorLastDeadlineMS)
	return x64.PatchRel32(e.Buf, valid, len(e.Buf))
}
