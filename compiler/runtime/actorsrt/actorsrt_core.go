package actorsrt

import (
	"fmt"
	"sort"
	"strings"
	"tetra_language/compiler/actorwire"
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/backend/x64abi"
	"tetra_language/compiler/ir/format/tobj"
	buildactors "tetra_language/compiler/runtime/buildruntime/actors"
	"tetra_language/compiler/runtime/runtimeabi"
)

const (
	schedActorsPtrOff                  = 0   // u64
	schedCapacityOff                   = 8   // u32
	schedCountOff                      = 12  // u32
	schedRspOff                        = 16  // u64
	schedCurrentIdxOff                 = 24  // u32
	schedMsgBaseOff                    = 32  // u64
	schedMsgBumpOff                    = 40  // u64
	schedMsgEndOff                     = 48  // u64
	schedPendingMsgOff                 = 56  // u64
	schedGroupCountOff                 = 64  // u32
	schedGroupState0Off                = 68  // u32[maxTaskGroups]
	schedCloseGroupOff                 = 100 // u32
	schedCurrentGroupOff               = 104 // u32
	schedSpawnGroupOff                 = 108 // u32
	schedTimeMsOff                     = 112 // u32
	schedNetFDOff                      = 116 // i32
	schedNodeIDOff                     = 120 // u32
	schedNetStatusOff                  = 124 // u32
	schedNetRelayOff                   = 444 // u32
	schedMsgFreeOff                    = 128 // u64
	schedMsgPoolCapacityBytesOff       = 224 // u64
	schedMsgPoolLiveBytesOff           = 232 // u64
	schedMsgPoolReclaimedBytesOff      = 240 // u64
	schedMsgPoolAllocFailuresOff       = 248 // u64
	maxActors                          = 128
	schedRecvScratchOff                = 256  // msgSize bytes for typed receive
	schedTurnLockOff                   = 352  // u32 futex word
	schedWorkerEpochOff                = 356  // u32 futex notification word
	schedTurnTableOff                  = 360  // u64
	schedActorWakeAt0Off               = 768  // u32[maxActors]
	schedActorWait0Off                 = 1280 // u32[maxActors]
	schedRemoteGeneration0Off          = 1792 // u32[maxActors]
	schedNodeEpoch0Off                 = 2304 // u32[maxActors], keyed by node id
	schedMonitorNextIDOff              = 2816 // u32
	schedMonitorCountOff               = 2820 // u32
	schedMonitorID0Off                 = 2824 // u32[maxActorMonitors]
	schedMonitorOwnerRef0Off           = 3336 // u32[maxActorMonitors], local ref low words
	schedMonitorTargetRef0Off          = 3848 // u32[maxActorMonitors], local ref low words
	schedMonitorTargetHigh0Off         = 4360 // u32[maxActorMonitors], v2 target high words
	schedSystemEventBaseOff            = 4872 // u64
	schedSystemEventBumpOff            = 4880 // u64
	schedSystemEventEndOff             = 4888 // u64
	schedSystemEventFreeOff            = 4896 // u64
	schedSystemEventCapacityBytesOff   = 4904 // u64
	schedSystemEventLiveBytesOff       = 4912 // u64
	schedSystemEventPeakBytesOff       = 4920 // u64
	schedSystemEventReclaimedBytesOff  = 4928 // u64
	schedSystemEventAllocFailuresOff   = 4936 // u64
	schedSystemEventReservedCreditsOff = 4944 // u64
	schedRuntimeClosingOff             = 4952 // u32
	schedShadowTokenOff                = 4960 // u64
	schedSize                          = 4968
	actorSizeShift                     = 9 // 512 bytes
	actorSize                          = 1 << actorSizeShift
	actorRspOff                        = 0   // u64
	actorStatusOff                     = 8   // u32
	actorEntryIDOff                    = 12  // u32
	actorMailboxHeadOff                = 16  // u64
	actorMailboxTailOff                = 24  // u64
	actorLastSenderOff                 = 32  // u32
	actorExitCodeOff                   = 36  // u32
	actorTaskCountOff                  = 40  // u32
	actorTaskSlot0Off                  = 44  // u32[8]
	actorTaskGroupOff                  = 76  // u32
	actorStateSlot0Off                 = 80  // i32[8]
	actorMailboxCountOff               = 112 // u32
	actorMailboxBytesOff               = 120 // u64
	actorMailboxPeakBytesOff           = 128 // u64
	actorReclaimedBytesOff             = 136 // u64
	actorBytesCopiedOff                = 144 // u64
	actorCopyCountOff                  = 152 // u64
	actorByteBudgetOff                 = 160 // u64
	actorOverBudgetCountOff            = 168 // u64
	actorBackpressureEventsOff         = 176 // u64
	actorGenerationOff                 = 184 // u32
	actorTrapExitOff                   = 188 // u32
	actorStackInitRspOff               = 192 // u64
	actorLinkCountOff                  = 200 // u32
	actorLinkRef0Off                   = 204 // u32[maxActorLinks], v2 ref low words
	maxActorStateSlots                 = 8
	maxActorLinks                      = 8
	actorLinkHigh0Off                  = actorLinkRef0Off +
		maxActorLinks*
			4 // u32[maxActorLinks], v2 ref high words
	actorSupervisorActiveOff              = 268 // u32
	actorSystemMailboxHeadOff             = 272 // u64
	actorSystemMailboxTailOff             = 280 // u64
	actorSystemMailboxCountOff            = 288 // u32
	actorSystemMailboxReservedCreditsOff  = 292 // u32
	actorSystemMailboxBytesOff            = 296 // u64
	actorSystemMailboxPeakBytesOff        = 304 // u64
	actorSystemMailboxReclaimedBytesOff   = 312 // u64
	actorSystemMailboxOverflowAttemptsOff = 320 // u64
	actorSystemRecvScratch0Off            = 328 // u64[7]
	actorSystemRecvScratchCountOff        = 384 // u32
	actorSystemRecvScratchStatusOff       = 388 // u32
	actorWaitKindOff                      = 392 // u32
	actorTerminalReasonKindOff            = 396 // u32
	actorTerminalReasonCodeOff            = 400 // u32
	actorShadowStackBaseOff               = 408 // u64
	actorShadowTokenOff                   = 416 // u64
	actorWakeAtOff                        = 424 // u32
	actorWaitTargetOff                    = 428 // u32
	actorExecutingOff                     = 432 // u32; the saved stack is off-limits when set
	actorWorkerOff                        = 436 // u32; 0=unclaimed, otherwise 1-based worker
	maxActorMonitors                      = 128
	maxActorMailboxMsgs                   = 256

	actorGenerationInitial = 1
	actorGenerationMax     = 0xFFFF
	actorRefLocalHighSlot  = actorwire.LocalActorRefHigh
	actorRefRemoteHighMask = 0xF8000000
	actorRefRemoteHighBase = 0x18000000
	actorNodeEpochInitial  = 1

	statusFree        = 0
	statusReady       = 1
	statusBlocked     = 2
	statusDone        = 3
	statusSleeping    = 4
	statusWaiting     = 5
	statusRunning     = 6
	statusStarting    = 7
	statusStopping    = 8
	statusReclaimable = 9

	actorLifecycleStatusStarting     = 0
	actorLifecycleStatusReady        = 1
	actorLifecycleStatusRunning      = 2
	actorLifecycleStatusBlocked      = 3
	actorLifecycleStatusSleeping     = 4
	actorLifecycleStatusWaiting      = 5
	actorLifecycleStatusStopping     = 6
	actorLifecycleStatusExitedNormal = 7
	actorLifecycleStatusExitedError  = 8
	actorLifecycleStatusCanceled     = 9
	actorLifecycleStatusRestarting   = 10
	actorLifecycleStatusDead         = 11

	maxTaskGroups     = 8
	taskGroupFree     = 0
	taskGroupOpen     = 1
	taskGroupCanceled = 2
	taskGroupClosed   = 3

	actorWaitKindNone   = 0
	actorWaitKindUser   = 1
	actorWaitKindSystem = 2
)

const (
	stackSize                  = 128 * 1024
	linuxDynamicStackSize      = 2 * 1024 * 1024
	maxRetainedDoneActorStacks = 8
	maxLinuxActorSlots         = 1 << 16 // One 16-bit slot in a local actor reference.
	msgPoolSize                = 64 * 1024
	systemEventPoolSize        = 64 * 1024
	schedAllocSize             = schedSize + maxActors*actorSize
)

const (
	actorMemorySnapshotRecordSize                 = 104
	actorMemorySnapshotActorIDOffset        int32 = 0
	actorMemorySnapshotCurrentOffset        int32 = 8
	actorMemorySnapshotPeakOffset           int32 = 16
	actorMemorySnapshotBytesCopiedOffset    int32 = 24
	actorMemorySnapshotByteBudgetOffset     int32 = 32
	actorMemorySnapshotOverBudgetOffset     int32 = 40
	actorMemorySnapshotBackpressureOffset   int32 = 48
	actorMemorySnapshotMailboxCurrentOffset int32 = 56
	actorMemorySnapshotMailboxPeakOffset    int32 = 64
	actorMemorySnapshotStackLiveOffset      int32 = 72
	actorMemorySnapshotStackReservedOffset  int32 = 80
	actorMemorySnapshotStackRetainedOffset  int32 = 88
	actorMemorySnapshotStackReleasedOffset  int32 = 96
)

// BuildLinuxX64 returns a runtime object that provides:
// - __tetra_entry
// - __tetra_actor_spawn / send / recv / self / sender
// - __tetra_actor_send_msg / __tetra_actor_recv_msg
//
// entries[0] must be the program entry symbol (main).
// Actor entry IDs are computed as FNV-1a 32-bit hashes of the string literals used in
// `core.spawn(...)`.
func BuildLinuxX64(entries []string) (*tobj.Object, error) {
	return cachedActorObject(linuxActorObjects, entries, buildLinuxX64)
}

func buildLinuxX64(entries []string) (*tobj.Object, error) {
	abi := x64abi.LinuxSysV()
	const linuxMapPrivateAnon = 0x22
	object, err := buildSysVUnixX64(
		entries,
		abi.SysMmap,
		abi.SysMunmap,
		linuxMapPrivateAnon,
		true,
		true,
		SurfaceHostIPCOptions{},
	)
	if err != nil {
		return nil, err
	}
	if err := buildactors.AppendActorSwitchV2LinuxX64(object); err != nil {
		return nil, err
	}
	return object, nil
}

// BuildLinuxX64OrdinaryDynamic returns the non-promotion Actor runtime used by
// ordinary Linux dynamic/FFI development images. It deliberately emits no CET
// pivot and acquires no integrated-runtime requirement. Production linux-x64
// images must use BuildLinuxX64 and the sealed runtime-trust link path.
func BuildLinuxX64OrdinaryDynamic(entries []string) (*tobj.Object, error) {
	abi := x64abi.LinuxSysV()
	const linuxMapPrivateAnon = 0x22
	return buildSysVUnixX64(
		entries,
		abi.SysMmap,
		abi.SysMunmap,
		linuxMapPrivateAnon,
		false,
		true,
		SurfaceHostIPCOptions{},
	)
}

type SurfaceHostIPCOptions struct {
	SocketPath string
}

func (opt SurfaceHostIPCOptions) enabled() bool {
	return strings.TrimSpace(opt.SocketPath) != ""
}

func BuildLinuxX64WithSurfaceHostIPC(
	entries []string,
	opt SurfaceHostIPCOptions,
) (*tobj.Object, error) {
	if strings.TrimSpace(opt.SocketPath) == "" {
		return nil, fmt.Errorf("surface host IPC socket path is required")
	}
	abi := x64abi.LinuxSysV()
	const linuxMapPrivateAnon = 0x22
	object, err := buildSysVUnixX64(
		entries,
		abi.SysMmap,
		abi.SysMunmap,
		linuxMapPrivateAnon,
		true,
		true,
		opt,
	)
	if err != nil {
		return nil, err
	}
	if err := buildactors.AppendActorSwitchV2LinuxX64(object); err != nil {
		return nil, err
	}
	return object, nil
}

// BuildLinuxX64OrdinaryDynamicWithSurfaceHostIPC is the explicit non-promotion
// counterpart of BuildLinuxX64WithSurfaceHostIPC for ordinary dynamic tests.
func BuildLinuxX64OrdinaryDynamicWithSurfaceHostIPC(
	entries []string,
	opt SurfaceHostIPCOptions,
) (*tobj.Object, error) {
	if strings.TrimSpace(opt.SocketPath) == "" {
		return nil, fmt.Errorf("surface host IPC socket path is required")
	}
	abi := x64abi.LinuxSysV()
	const linuxMapPrivateAnon = 0x22
	return buildSysVUnixX64(
		entries,
		abi.SysMmap,
		abi.SysMunmap,
		linuxMapPrivateAnon,
		false,
		true,
		opt,
	)
}

func buildSysVUnixX64(
	entries []string,
	sysMmap uint32,
	sysMunmap uint32,
	mapFlags uint32,
	shadowStackSwitch bool,
	distributedActorNet bool,
	surfaceHost SurfaceHostIPCOptions,
	ownedMailboxNeedV2 ...bool,
) (*tobj.Object, error) {
	actorLimit := int32(maxActors)
	if sysMmap == x64abi.LinuxSysV().SysMmap {
		actorLimit = maxLinuxActorSlots
	}
	return buildSysVUnixX64WithOptions(
		entries, sysMmap, sysMunmap, mapFlags, shadowStackSwitch, distributedActorNet,
		surfaceHost, false, actorClockDisabled, len(ownedMailboxNeedV2) == 1 && ownedMailboxNeedV2[0],
		msgPoolSize, maxActorMailboxMsgs, actorLimit, linuxActorWorkers{},
	)
}

func buildSysVUnixX64WithOptions(
	entries []string,
	sysMmap uint32,
	sysMunmap uint32,
	mapFlags uint32,
	shadowStackSwitch bool,
	distributedActorNet bool,
	surfaceHost SurfaceHostIPCOptions,
	nativePolicy bool,
	clockMode actorClockMode,
	ownedMailbox bool,
	mailboxBytes uint32,
	mailboxDepth uint32,
	actorLimit int32,
	workers linuxActorWorkers,
) (*tobj.Object, error) {
	if err := validateRuntimeEntrySymbols(entries); err != nil {
		return nil, err
	}

	realClock := clockMode == actorClockMonotonic
	darwin := sysMmap == darwinLibraryCall
	sysExit := actorProcessExitSyscall(darwin)
	workerLocal := nativePolicy && shadowStackSwitch
	stackBytes := int32(stackSize)
	if nativePolicy && !darwin && !shadowStackSwitch {
		// Dynamic libraries and large aggregate calls share the actor stack.
		stackBytes = linuxDynamicStackSize
	}
	turnLock := workerLocal && !ownedMailbox
	e := &x64.Emitter{}
	funcOffsets := make(map[string]int)
	var callPatches []callPatch
	var leaPatches []leaPatch
	if turnLock && (workers.limit != 1 || workers.waitIO) {
		linuxActorQueueEmitters.Store(e, &callPatches)
		defer linuxActorQueueEmitters.Delete(e)
	}
	ownedMailboxV2 := newOwnedMailboxEmitterV2(e, sysMmap, &callPatches, ownedMailbox, mailboxBytes)
	defer ownedMailboxV2.close()
	var stackFault *actorStackFault
	if !darwin && (shadowStackSwitch || nativePolicy) {
		stackFault = &actorStackFault{
			e: e, workerLocal: workerLocal, trace: workers.faultTrace,
			stackBytes: stackBytes, frameBytes: actorInitialFrameBytes(shadowStackSwitch),
		}
		stackFault.patches = &callPatches
	}

	emitFunc := func(name string, fn func() error) error {
		if _, exists := funcOffsets[name]; exists {
			return fmt.Errorf("duplicate runtime function '%s'", name)
		}
		funcOffsets[name] = len(e.Buf)
		return fn()
	}

	if err := emitFunc(

		"__tetra_entry",

		func() error {
			return emitEntry(
				e,
				entries[0],
				sysMmap,
				sysMunmap,
				mapFlags,
				shadowStackSwitch,
				stackBytes,
				nativePolicy,
				clockMode,
				mailboxBytes,
				mailboxDepth,
				actorLimit,
				workers.limit,
				ownedMailboxV2,
				stackFault,
				&callPatches,
				&leaPatches,
			)
		},
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_switch_to",
		func() error { return emitSwitchTo(e, shadowStackSwitch) },
	); err != nil {
		return nil, err
	}
	if nativePolicy {
		if err := emitActorSchedulerBridges(
			e, emitFunc, sysMunmap, shadowStackSwitch, stackBytes, workerLocal, turnLock, &callPatches,
		); err != nil {
			return nil, err
		}
		if darwin {
			err := emitFunc(actorDarwinSyscall, func() error { return emitDarwinActorSyscall(e) })
			if err != nil {
				return nil, err
			}
		} else if err := emitLinuxActorWorkerBootstrap(e, emitFunc, workers, &callPatches); err != nil {
			return nil, err
		}
		if err := emitLinuxActorIO(e, emitFunc, workers.waitIO, &callPatches); err != nil {
			return nil, err
		}
		if err := emitLinuxActorFutures(
			e, emitFunc, workers.scopedFutures, !darwin, &callPatches,
		); err != nil {
			return nil, err
		}
		if workers.scopedThreads {
			if err := emitFunc(runtimeabi.ActorThreadStartSymbol, func() error {
				return emitScopedThreadStart(e, &callPatches)
			}); err != nil {
				return nil, err
			}
			if err := emitFunc(runtimeabi.ActorThreadJoinSymbol, func() error {
				emitScopedThreadJoin(e, &callPatches)
				return nil
			}); err != nil {
				return nil, err
			}
		}
		if workers.scopedChannels {
			if err := emitScopedChannelBridges(e, emitFunc, &callPatches); err != nil {
				return nil, err
			}
		}
	}
	if err := emitFunc(
		"__tetra_actor_yield",
		func() error { return emitActorYield(e, shadowStackSwitch, workerLocal, &callPatches) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_actor_yield_now",
		func() error { return emitActorYieldNow(e, &callPatches) },
	); err != nil {
		return nil, err
	}
	if workers.stackfulAwait {
		// Publish the suspended continuation on the current actor's ready queue.
		// The public entry acquires the scheduler turn lock before switching.
		if err := emitFunc(runtimeabi.ActorAwaitTurnSymbol, func() error {
			return emitActorYieldNow(e, &callPatches)
		}); err != nil {
			return nil, err
		}
	}
	if err := emitFunc(
		"__tetra_actor_memory_snapshot",
		func() error { return emitActorMemorySnapshot(e, stackBytes) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_actor_exit",
		func() error {
			return emitActorExit(
				e, nativePolicy, workers.scopedFutures, workers.scopedChannels, &callPatches,
			)
		},
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_actor_trampoline",
		func() error { return emitActorTrampoline(e, turnLock, workers, &callPatches) },
	); err != nil {
		return nil, err
	}

	if err := emitFunc(
		"__tetra_actor_spawn",
		func() error {
			return emitSpawn(
				e,
				sysMmap,
				sysMunmap,
				mapFlags,
				shadowStackSwitch,
				stackBytes,
				actorLimit,
				mailboxDepth,
				&callPatches,
				&leaPatches,
			)
		},
	); err != nil {
		return nil, err
	}
	if err := emitFunc("__tetra_actor_send", func() error {
		return emitSend(e, mailboxDepth)
	}); err != nil {
		return nil, err
	}
	if err := emitFunc("__tetra_actor_send_msg", func() error {
		return emitSendMsg(e, mailboxDepth)
	}); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_actor_send_begin",
		func() error { return emitSendBegin(e, mailboxDepth) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_actor_send_slot",
		func() error { return emitSendSlot(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_actor_send_commit",
		func() error { return emitSendCommit(e) },
	); err != nil {
		return nil, err
	}
	if distributedActorNet {
		if err := emitFunc(
			"__tetra_actor_net_pump",
			func() error { return emitActorNetPump(e, nativePolicy, mailboxDepth, &callPatches) },
		); err != nil {
			return nil, err
		}
	} else {
		if err := emitFunc(
			"__tetra_actor_net_pump",
			func() error { return emitActorNetPumpNoop(e) },
		); err != nil {
			return nil, err
		}
	}
	if err := emitFunc(
		"__tetra_actor_recv",
		func() error { return emitRecv(e, &callPatches) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_actor_recv_msg",
		func() error { return emitRecvMsg(e, &callPatches) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_actor_recv_poll",
		func() error { return emitRecvPoll(e, &callPatches) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_actor_recv_until",
		func() error { return emitRecvUntil(e, &callPatches) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_actor_recv_msg_until",
		func() error { return emitRecvMsgUntil(e, &callPatches) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_actor_recv_begin",
		func() error { return emitRecvBegin(e, &callPatches) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_actor_recv_slot",
		func() error { return emitRecvSlot(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_actor_recv_count",
		func() error { return emitRecvCount(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_actor_recv_system_begin",
		func() error { return emitRecvSystemBegin(e, &callPatches) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_actor_recv_system_slot",
		func() error { return emitRecvSystemSlot(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_actor_recv_system_count",
		func() error { return emitRecvSystemCount(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc("__tetra_actor_self", func() error { return emitSelf(e) }); err != nil {
		return nil, err
	}
	if err := emitFunc("__tetra_actor_sender", func() error { return emitSender(e) }); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_actor_status",
		func() error {
			return emitActorStatus(
				e,
			)
		},
	); err !=
		nil {
		return nil, err
	}
	if err := emitFunc(("__tetra_actor_status_r" +
		"aw"), func() error { return emitActorStatusRaw(e) }); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_actor_wait",
		func() error {
			return emitActorWait(
				e,
				&callPatches,
			)
		},
	); err !=
		nil {
		return nil, err
	}
	if err := emitFunc(("__tetra_actor_wait_unt" +
		"il"), func() error { return emitActorWaitUntil(e, &callPatches) }); err != nil {
		return nil, err
	}
	if err := emitFunc("__tetra_actor_stop", func() error { return emitActorStop(e) }); err != nil {
		return nil, err
	}
	if err := emitFunc("__tetra_actor_reap", func() error { return emitActorReap(e) }); err != nil {
		return nil, err
	}
	if err := emitFunc(("__tetra_actor_exit_rea" +
		"son"), func() error { return emitActorExitReason(e) }); err != nil {
		return nil, err
	}
	if err := emitFunc("__tetra_actor_link", func() error {
		return emitActorLink(e, nativePolicy, &callPatches)
	}); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_actor_unlink",
		func() error {
			return emitActorUnlink(
				e,
			)
		},
	); err !=
		nil {
		return nil, err
	}
	remoteMonitoring := nativePolicy && distributedActorNet
	if remoteMonitoring {
		if err := emitFunc(actorQueueMonitor, func() error {
			return emitQueueMonitorDown(e)
		}); err != nil {
			return nil, err
		}
	}
	if err := emitFunc("__tetra_actor_monitor", func() error {
		return emitActorMonitor(e, remoteMonitoring, &callPatches)
	}); err != nil {
		return nil, err
	}
	if err := emitFunc("__tetra_actor_demonitor", func() error {
		return emitActorDemonitor(e, remoteMonitoring, &callPatches)
	}); err != nil {
		return nil, err
	}
	if err := emitFunc(("__tetra_actor_set_trap" +
		"_exit"), func() error { return emitActorSetTrapExit(e) }); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_actor_state_load",
		func() error { return emitActorStateLoad(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_actor_state_store",
		func() error { return emitActorStateStore(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_task_spawn_i32",
		func() error {
			return emitTaskSpawnI32(
				e,
				actorSavedGroupFrameOffset(shadowStackSwitch),
				&callPatches,
			)
		},
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_task_group_open",
		func() error { return emitTaskGroupOpen(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_task_group_close",
		func() error { return emitTaskGroupClose(e, &callPatches) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_task_group_cancel",
		func() error { return emitTaskGroupCancel(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_task_group_current",
		func() error { return emitTaskGroupCurrent(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_task_group_status",
		func() error { return emitTaskGroupStatus(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_task_is_canceled",
		func() error { return emitTaskIsCanceled(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_task_checkpoint",
		func() error { return emitTaskCheckpoint(e) },
	); err != nil {
		return nil, err
	}
	emitClocked := func(name string, body func() error) error {
		return emitFunc(name, func() error {
			if realClock {
				if err := emitActorClockCall(e, actorClockRead, sysExit, &callPatches); err != nil {
					return err
				}
			}
			return body()
		})
	}
	if err := emitClocked(
		"__tetra_time_now_ms",
		func() error { return emitTimeNowMs(e) },
	); err != nil {
		return nil, err
	}
	if err := emitClocked(
		"__tetra_sleep_ms",
		func() error { return emitSleepMs(e, &callPatches, realClock) },
	); err != nil {
		return nil, err
	}
	if err := emitClocked(
		"__tetra_sleep_until_ms",
		func() error { return emitSleepUntilMs(e, &callPatches) },
	); err != nil {
		return nil, err
	}
	if err := emitClocked(
		"__tetra_deadline_ms", func() error { return emitDeadlineMs(e, realClock) },
	); err != nil {
		return nil, err
	}
	if err := emitClocked(
		"__tetra_timer_ready_ms",
		func() error { return emitTimerReadyMs(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_fs_exists",
		func() error { return emitFilesystemExists(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_net_socket_tcp4",
		func() error { return emitNetSocketTCP4(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_net_bind_tcp4_loopback",
		func() error { return emitNetBindTCP4Loopback(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_net_connect_tcp4_loopback",
		func() error { return emitNetConnectTCP4Loopback(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc("__tetra_net_listen", func() error { return emitNetListen(e) }); err != nil {
		return nil, err
	}
	if err := emitFunc("__tetra_net_accept4", func() error { return emitNetAccept4(e) }); err != nil {
		return nil, err
	}
	if err := emitFunc("__tetra_net_read", func() error { return emitNetRead(e) }); err != nil {
		return nil, err
	}
	if err := emitFunc("__tetra_net_recv", func() error { return emitNetRecv(e) }); err != nil {
		return nil, err
	}
	if err := emitFunc("__tetra_net_write", func() error { return emitNetWrite(e) }); err != nil {
		return nil, err
	}
	if err := emitFunc("__tetra_net_send", func() error { return emitNetSend(e) }); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_net_epoll_create",
		func() error { return emitNetEpollCreate(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_net_epoll_ctl_add_read",
		func() error { return emitNetEpollCtlAddRead(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_net_epoll_ctl_add_read_write",
		func() error { return emitNetEpollCtlAddReadWrite(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_net_epoll_ctl_mod_read",
		func() error { return emitNetEpollCtlModRead(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_net_epoll_ctl_mod_read_write",
		func() error { return emitNetEpollCtlModReadWrite(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_net_epoll_ctl_delete",
		func() error { return emitNetEpollCtlDelete(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_net_epoll_wait_one",
		func() error { return emitNetEpollWaitOne(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_net_epoll_wait_one_into",
		func() error { return emitNetEpollWaitOneInto(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_net_set_nonblocking",
		func() error { return emitNetSetNonblocking(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_net_set_reuseport",
		func() error { return emitNetSetReusePort(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_net_set_tcp_nodelay",
		func() error { return emitNetSetTCPNoDelay(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc("__tetra_net_close", func() error { return emitNetClose(e) }); err != nil {
		return nil, err
	}
	if err := emitFunc("__tetra_surface_open", func() error {
		if surfaceHost.enabled() {
			return emitSurfaceOpenHostIPC(e, surfaceHost)
		}
		return emitSurfaceOpen(e)
	}); err != nil {
		return nil, err
	}
	if err := emitFunc("__tetra_surface_close", func() error {
		if surfaceHost.enabled() {
			return emitSurfaceCloseHostIPC(e)
		}
		return emitSurfaceClose(e)
	}); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_surface_poll_event_kind",
		func() error {
			if surfaceHost.enabled() {
				return emitSurfacePollEventSlotHostIPC(e, 0)
			}
			return emitSurfaceConst(e, 5)
		},
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_surface_poll_event_x",
		func() error {
			if surfaceHost.enabled() {
				return emitSurfacePollEventSlotHostIPC(e, 1)
			}
			return emitSurfaceConst(e, 48)
		},
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_surface_poll_event_y",
		func() error {
			if surfaceHost.enabled() {
				return emitSurfacePollEventSlotHostIPC(e, 2)
			}
			return emitSurfaceConst(e, 96)
		},
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_surface_poll_event_button",
		func() error {
			if surfaceHost.enabled() {
				return emitSurfacePollEventSlotHostIPC(e, 3)
			}
			return emitSurfaceConst(e, 1)
		},
	); err != nil {
		return nil, err
	}
	if err := emitFunc("__tetra_surface_poll_event_into", func() error {
		if surfaceHost.enabled() {
			return emitSurfacePollEventIntoHostIPC(e)
		}
		return emitSurfacePollEventInto(e)
	}); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_surface_poll_event_text_len",
		func() error {
			if surfaceHost.enabled() {
				return emitSurfacePollEventTextLenHostIPC(e)
			}
			return emitSurfaceConst(e, 2)
		},
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_surface_poll_event_text_into",
		func() error {
			if surfaceHost.enabled() {
				return emitSurfacePayloadIntoHostIPC(e, surfaceHostOpPollEventTextInto, 0)
			}
			return emitSurfacePollEventTextInto(e)
		},
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_surface_clipboard_write_text",
		func() error {
			if surfaceHost.enabled() {
				return emitSurfaceClipboardWriteTextHostIPC(e)
			}
			return emitSurfaceClipboardWriteText(e)
		},
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_surface_clipboard_read_text_into",
		func() error {
			if surfaceHost.enabled() {
				return emitSurfacePayloadIntoHostIPC(e, surfaceHostOpClipboardReadText, 0)
			}
			return emitSurfaceClipboardReadTextInto(e)
		},
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_surface_poll_composition_into",
		func() error {
			if surfaceHost.enabled() {
				return emitSurfacePollCompositionIntoHostIPC(e)
			}
			return emitSurfacePollCompositionInto(e)
		},
	); err != nil {
		return nil, err
	}
	if err := emitFunc("__tetra_surface_begin_frame", func() error {
		if surfaceHost.enabled() {
			return emitSurfaceOK(e)
		}
		return emitSurfaceOK(e)
	}); err != nil {
		return nil, err
	}
	if err := emitFunc("__tetra_surface_present_rgba", func() error {
		if surfaceHost.enabled() {
			return emitSurfacePresentRGBAHostIPC(e)
		}
		return emitSurfacePresentRGBA(e)
	}); err != nil {
		return nil, err
	}
	if err := emitFunc(runtimeabi.SurfaceNowMSSymbol, func() error {
		if surfaceHost.enabled() {
			return emitSurfaceNowMSHostIPC(e)
		}
		return emitSurfaceMonotonicNowMS(e)
	}); err != nil {
		return nil, err
	}
	if err := emitFunc("__tetra_surface_request_redraw", func() error {
		if surfaceHost.enabled() {
			return emitSurfaceSimpleHostIPC(e, surfaceHostOpRequestRedraw)
		}
		return emitSurfaceOK(e)
	}); err != nil {
		return nil, err
	}
	if distributedActorNet {
		if nativePolicy {
			if err := emitFunc(runtimeabi.ActorExportNodeEntry, func() error {
				emitLinuxActorSchedulerCall(e, actorExportNode, 1, &callPatches)
				e.Ret()
				return nil
			}); err != nil {
				return nil, err
			}
		}
		if err := emitFunc(
			"__tetra_actor_node_connect",
			func() error { return emitActorNodeConnect(e, nativePolicy, &callPatches) },
		); err != nil {
			return nil, err
		}
		if err := emitFunc(
			"__tetra_actor_spawn_remote",
			func() error { return emitActorSpawnRemote(e, nativePolicy, &callPatches) },
		); err != nil {
			return nil, err
		}
		if err := emitFunc(
			"__tetra_actor_node_status",
			func() error { return emitActorNodeStatus(e) },
		); err != nil {
			return nil, err
		}
	}
	if err := emitFunc(
		"__tetra_task_spawn_group_i32",
		func() error {
			return emitTaskSpawnGroupI32(
				e,
				"__tetra_actor_spawn",
				actorSavedGroupFrameOffset(shadowStackSwitch),
				&callPatches,
			)
		},
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_task_join_i32",
		func() error { return emitTaskJoinI32(e, false, &callPatches) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_task_join_result_i32",
		func() error { return emitTaskJoinI32(e, true, &callPatches) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_task_join_until_i32",
		func() error { return emitTaskJoinUntilI32(e, &callPatches) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_task_poll_i32",
		func() error { return emitTaskPollI32(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_task_result_begin",
		func() error { return emitTaskResultBegin(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_task_result_slot",
		func() error { return emitTaskResultSlot(e) },
	); err != nil {
		return nil, err
	}
	if err := emitFunc(
		"__tetra_task_result_get",
		func() error { return emitTaskResultGet(e) },
	); err != nil {
		return nil, err
	}
	for slots := 2; slots <= 8; slots++ {
		name := fmt.Sprintf("__tetra_task_join_typed_%d", slots)
		slotCount := slots
		if err := emitFunc(
			name,
			func() error { return emitTaskJoinTyped(e, slotCount, &callPatches) },
		); err != nil {
			return nil, err
		}
	}

	if err := ownedMailboxV2.appendFunctions(emitFunc); err != nil {
		return nil, err
	}
	if nativePolicy && !darwin {
		if err := emitFunc(actorReactorStart, func() error {
			return emitActorStartReactor(e, workerLocal, &callPatches)
		}); err != nil {
			return nil, err
		}
		if workerLocal {
			if err := emitFunc(actorReactorBoot, func() error {
				return emitLinuxActorReactorBoot(e, &callPatches)
			}); err != nil {
				return nil, err
			}
		}
	}
	if stackFault != nil {
		if err := emitFunc(actorStackHandler, stackFault.handler); err != nil {
			return nil, err
		}
		if err := emitFunc(actorStackRestorer, func() error {
			e.MovEaxImm32(15) // rt_sigreturn
			e.Syscall()
			e.Emit(0x0f, 0x0b)
			return nil
		}); err != nil {
			return nil, err
		}
	}
	var publicOffsets map[string]int
	if turnLock {
		var err error
		publicOffsets, err = emitLinuxActorEntryWrappers(e, funcOffsets, &callPatches)
		if err != nil {
			return nil, err
		}
	}
	code := e.Buf
	for _, patch := range leaPatches {
		target, ok := funcOffsets[patch.name]
		if !ok {
			return nil, fmt.Errorf("unknown lea target '%s'", patch.name)
		}
		if err := x64.PatchRel32(code, patch.at, target); err != nil {
			return nil, err
		}
	}
	var relocs []tobj.Reloc
	var data []byte
	for _, patch := range e.ImportPatches {
		relocs = append(relocs, patch.ObjectReloc())
	}
	if stackFault != nil && len(stackFault.relocs) != 0 {
		data = make([]byte, 8)
		relocs = append(relocs, stackFault.relocs...)
	}
	for _, patch := range callPatches {
		target, ok := funcOffsets[patch.name]
		if ok {
			if err := x64.PatchRel32(code, patch.at, target); err != nil {
				return nil, err
			}
			continue
		}
		relocs = append(
			relocs,
			tobj.Reloc{
				Kind:   tobj.RelocCallRel32,
				At:     uint32(patch.at),
				Name:   patch.name,
				Addend: 0,
			},
		)
	}

	names := make([]string, 0, len(funcOffsets))
	for name := range funcOffsets {
		names = append(names, name)
	}
	sort.Strings(names)
	symbols := make([]tobj.Symbol, 0, len(names))
	for _, name := range names {
		offset := funcOffsets[name]
		if wrapper, ok := publicOffsets[name]; ok {
			offset = wrapper
		}
		symbols = append(
			symbols,
			tobj.Symbol{Name: name, Offset: uint32(offset)},
		)
	}

	return ownedMailboxV2.object(&tobj.Object{
		Code: code, Data: data, Symbols: symbols, Relocs: relocs,
	}), nil
}

func validateRuntimeEntrySymbols(entries []string) error {
	if len(entries) == 0 || entries[0] == "" {
		return fmt.Errorf("missing entry symbols (need main at index 0)")
	}
	seen := make(map[string]struct{}, len(entries))
	for i, name := range entries {
		if name == "" {
			return fmt.Errorf("empty runtime entry symbol at index %d", i)
		}
		if _, exists := seen[name]; exists {
			return fmt.Errorf("duplicate runtime entry symbol '%s'", name)
		}
		seen[name] = struct{}{}
	}
	return nil
}

type callPatch struct {
	at   int
	name string
}

type leaPatch struct {
	at   int
	name string
}
