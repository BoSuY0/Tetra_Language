package actorsrt

import (
	"encoding/binary"
	"hash/fnv"
	"tetra_language/compiler/actorwire"
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/backend/x64abi"
)

const (
	msgNextOff       = 0  // u64
	msgSenderOff     = 8  // u32
	msgValueOff      = 12 // u32
	msgTagOff        = 16 // u32
	msgCountOff      = 20 // u32
	msgSystemKindOff = 24 // u32, runtime-only lane; ordinary send paths write actorSystemKindUser
	msgSenderHighOff = 28 // u32, zero for a legacy sender index
	msgPayload0      = 32 // u64[8]
	msgSize          = 96
	msgSlotSize      = 8
)

const (
	systemEventNextOff       = 0  // u64
	systemEventKindOff       = 8  // u32
	systemEventFlagsOff      = 12 // u32
	systemEventSubjectOff    = 16 // u64, raw actor subject low word for P01-SM5
	systemEventMonitorRefOff = 24 // u64, actor.monitor-compatible raw slot
	systemEventNodeIDOff     = 32 // u64
	systemEventNodeEpochOff  = 40 // u64
	systemEventReasonKindOff = 48 // u32
	systemEventReasonCodeOff = 52 // u32
	systemEventDedupKeyOff   = 56 // u64
	systemEventSize          = 64

	maxSystemEventReservedCredits = systemEventPoolSize / systemEventSize
)

const (
	actorSystemKindUser     = 0
	actorSystemKindExit     = 1
	actorSystemKindDown     = 2
	actorSystemKindNodeDown = 3

	actorExitReasonKindNodeDown = 5

	actorSystemExitPayloadSlots     = 2
	actorSystemDownPayloadSlots     = 3
	actorSystemNodeDownPayloadSlots = 4

	actorSystemRecvStatusMessage       = 0
	actorSystemRecvStatusEmpty         = 1
	actorSystemRecvStatusTimeout       = 2
	actorSystemRecvStatusCanceled      = 3
	actorSystemRecvStatusRuntimeClosed = 4
	actorSystemRecvStatusInvalidState  = 5
)

const (
	linuxSysRead         = 0
	linuxSysWrite        = 1
	linuxSysClose        = 3
	linuxSysFcntl        = 72
	linuxSysPoll         = 7
	linuxSysLseek        = 8
	linuxSysSocket       = 41
	linuxSysConnect      = 42
	linuxSysSendto       = 44
	linuxSysRecvfrom     = 45
	linuxSysBind         = 49
	linuxSysListen       = 50
	linuxSysSetSockOpt   = 54
	linuxSysGetSockOpt   = 55
	linuxSysGeteuid      = 107
	linuxSysEpollCtl     = 233
	linuxSysEpollWait    = 232
	linuxSysAccept4      = 288
	linuxSysEpollCreate1 = 291
	linuxSysMemfdCreate  = 319

	actorWireMagic           = 0x52444154
	actorWireVersion         = 1
	actorWireFrameSize       = 60
	actorWireFrameHello      = 1
	actorWireFrameHelloAck   = 2
	actorWireFrameSpawn      = 3
	actorWireFrameSpawnAck   = 4
	actorWireFrameSendI32    = 5
	actorWireFrameSendMsg    = 6
	actorWireFrameSendTyped  = 7
	actorWireFrameNodeDown   = 8
	actorWireFrameError      = 9
	actorWireFrameMemberUp   = 10
	actorWireFrameMemberDown = 11
	actorWireMonitorCreate   = int32(actorwire.FrameMonitorCreate)
	actorWireMonitorCancel   = int32(actorwire.FrameMonitorCancel)
	actorWireMonitorDown     = int32(actorwire.FrameMonitorDown)
	actorWireStatusDown      = 1
	actorWireOffsetMagic     = 0
	actorWireOffsetVer       = 4
	actorWireOffsetType      = 6
	actorWireOffsetSrc       = 8
	actorWireOffsetDest      = 10
	actorWireOffsetSeq       = 12
	actorWireOffsetActor     = 16
	actorWireOffsetSlots     = 18
	actorWireOffsetTag       = 20
	actorWireOffsetStatus    = 24
	actorWireOffsetValue     = 28

	surfaceHostMagic                 = 0x31534854
	surfaceHostRequestHeaderSize     = 32
	surfaceHostResponseSize          = 36
	surfaceHostEventPayloadSize      = 36
	surfaceHostEventSlots            = 9
	surfaceHostOpOpen                = 1
	surfaceHostOpClose               = 2
	surfaceHostOpBeginFrame          = 3
	surfaceHostOpPresentRGBA         = 4
	surfaceHostOpPollEventInto       = 5
	surfaceHostOpPollEventTextInto   = 6
	surfaceHostOpClipboardWriteText  = 7
	surfaceHostOpClipboardReadText   = 8
	surfaceHostOpPollCompositionInto = 9
	surfaceHostOpNowMS               = 10
	surfaceHostOpRequestRedraw       = 11
)

func fnv1a32(s string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(s))
	return h.Sum32()
}

func emitMovMem32RspDispImm32(e *x64.Emitter, disp byte, val uint32) {
	e.Emit(0xC7, 0x44, 0x24, disp)
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], val)
	e.Emit(buf[:]...)
}

func emitMovMem16RspDispImm16(e *x64.Emitter, disp byte, val uint16) {
	e.Emit(0x66, 0xC7, 0x44, 0x24, disp)
	var buf [2]byte
	binary.LittleEndian.PutUint16(buf[:], val)
	e.Emit(buf[:]...)
}

func emitMovMem8RspDispImm8(e *x64.Emitter, disp byte, val byte) {
	e.Emit(0xC6, 0x44, 0x24, disp, val)
}

func emitMovMem16RspDispAx(e *x64.Emitter, disp byte) {
	e.Emit(0x66, 0x89, 0x44, 0x24, disp)
}

func emitMovMem32RspDispEax(e *x64.Emitter, disp byte) {
	e.Emit(0x89, 0x44, 0x24, disp)
}

func emitMovMem32RspDispEdi(e *x64.Emitter, disp int32) {
	e.Emit(0x89, 0xBC, 0x24)
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], uint32(disp))
	e.Emit(buf[:]...)
}

func emitMovMem32RspDispEcx(e *x64.Emitter, disp int32) {
	e.Emit(0x89, 0x8C, 0x24)
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], uint32(disp))
	e.Emit(buf[:]...)
}

func emitMovMem32RspDispEdx(e *x64.Emitter, disp int32) {
	e.Emit(0x89, 0x94, 0x24)
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], uint32(disp))
	e.Emit(buf[:]...)
}

func emitMovMem32RspDispR8d(e *x64.Emitter, disp int32) {
	e.Emit(0x44, 0x89, 0x84, 0x24)
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], uint32(disp))
	e.Emit(buf[:]...)
}

func emitMovMem32RspDispR9d(e *x64.Emitter, disp int32) {
	e.Emit(0x44, 0x89, 0x8C, 0x24)
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], uint32(disp))
	e.Emit(buf[:]...)
}

func emitMovMem64RspDispRdi(e *x64.Emitter, disp int32) {
	e.Emit(0x48, 0x89, 0xBC, 0x24)
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], uint32(disp))
	e.Emit(buf[:]...)
}

func emitMovMem64RspDispRsi(e *x64.Emitter, disp int32) {
	e.Emit(0x48, 0x89, 0xB4, 0x24)
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], uint32(disp))
	e.Emit(buf[:]...)
}

func emitMovMem64RspDispRdx(e *x64.Emitter, disp int32) {
	e.Emit(0x48, 0x89, 0x94, 0x24)
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], uint32(disp))
	e.Emit(buf[:]...)
}

func emitMovRdiFromRspDisp(e *x64.Emitter, disp int32) {
	e.Emit(0x48, 0x8B, 0xBC, 0x24)
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], uint32(disp))
	e.Emit(buf[:]...)
}

func emitMovRsiFromRspDisp(e *x64.Emitter, disp int32) {
	e.Emit(0x48, 0x8B, 0xB4, 0x24)
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], uint32(disp))
	e.Emit(buf[:]...)
}

func emitCheckedMessagePoolAlloc(e *x64.Emitter) int {
	// On success, rdx is the allocated message pointer. Reclaimed nodes are
	// reused before advancing sched.msg_bump. The returned jump targets a
	// caller-specific stack unwind path when no reclaimed or bump node exists.
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(schedMsgFreeOff)
	e.TestRaxRax()
	bumpAt := e.JzRel32()

	e.MovRdxRax()
	e.MovRdiRdx()
	e.MovRaxFromRdiDisp(msgNextOff)
	e.MovRdiR15()
	e.MovMem64RdiDispRax(schedMsgFreeOff)
	doneAt := e.JmpRel32()

	bumpTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, bumpAt, bumpTo); err != nil {
		panic(err)
	}
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(schedMsgBumpOff)
	e.MovRdxRax()
	e.AddRaxImm32(msgSize)
	e.MovR8FromRdiDisp(schedMsgEndOff)
	e.CmpRaxR8()
	overflowAt := e.JaRel32()
	e.MovMem64RdiDispRax(schedMsgBumpOff)
	doneTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, doneAt, doneTo); err != nil {
		panic(err)
	}
	emitAddSchedulerU64Counter(e, schedMsgPoolLiveBytesOff, msgSize)
	return overflowAt
}

func emitRecycleMessageNodeInRax(e *x64.Emitter) {
	// release private payload owners before predecessor accounting and scrub
	emitSendTypedOwnedRecycleV2(e)
	e.PushRax()
	emitAddSchedulerU64Counter(e, schedMsgPoolLiveBytesOff, -msgSize)
	emitAddSchedulerU64Counter(e, schedMsgPoolReclaimedBytesOff, msgSize)
	e.PopRax()
	emitScrubMessageNodeForRecycle(e)
	e.MovRdiR15()
	e.MovR8FromRdiDisp(schedMsgFreeOff)
	e.MovRdiRax()
	e.MovMem64RdiDispR8(msgNextOff)
	e.MovRdiR15()
	e.MovMem64RdiDispRax(schedMsgFreeOff)
}

func emitScrubMessageNodeForRecycle(e *x64.Emitter) {
	e.PushRax()
	e.MovRdiRax()
	e.XorEaxEax()
	for _, off := range []int32{
		msgSenderOff,
		msgValueOff,
		msgTagOff,
		msgCountOff,
		msgSystemKindOff,
	} {
		e.MovMem32RdiDispEax(off)
	}
	for slot := 0; slot < 8; slot++ {
		e.MovMem64RdiDispRax(msgPayload0 + int32(slot*msgSlotSize))
	}
	e.PopRax()
}

func emitRecycleMessageNodeFromRspDisp(e *x64.Emitter, disp int32) {
	e.MovRaxFromRspDisp(disp)
	emitRecycleMessageNodeInRax(e)
}

func emitCheckedSystemEventPoolAlloc(e *x64.Emitter) int {
	// On success, rdx is the allocated system-event pointer. This pool is
	// intentionally distinct from ordinary user message nodes.
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(schedSystemEventFreeOff)
	e.TestRaxRax()
	bumpAt := e.JzRel32()

	e.MovRdxRax()
	e.MovRdiRdx()
	e.MovRaxFromRdiDisp(systemEventNextOff)
	e.MovRdiR15()
	e.MovMem64RdiDispRax(schedSystemEventFreeOff)
	doneAt := e.JmpRel32()

	bumpTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, bumpAt, bumpTo); err != nil {
		panic(err)
	}
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(schedSystemEventBumpOff)
	e.MovRdxRax()
	e.AddRaxImm32(systemEventSize)
	e.MovR8FromRdiDisp(schedSystemEventEndOff)
	e.CmpRaxR8()
	overflowAt := e.JaRel32()
	e.MovMem64RdiDispRax(schedSystemEventBumpOff)
	doneTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, doneAt, doneTo); err != nil {
		panic(err)
	}
	emitAddSchedulerU64Counter(e, schedSystemEventLiveBytesOff, systemEventSize)
	emitUpdateSchedulerSystemEventPeak(e)
	return overflowAt
}

func emitUpdateSchedulerSystemEventPeak(e *x64.Emitter) {
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(schedSystemEventLiveBytesOff)
	e.MovR8FromRdiDisp(schedSystemEventPeakBytesOff)
	e.CmpRaxR8()
	updatePeakAt := e.JaRel32()
	afterPeakAt := e.JmpRel32()
	updatePeakTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, updatePeakAt, updatePeakTo); err != nil {
		panic(err)
	}
	e.MovMem64RdiDispRax(schedSystemEventPeakBytesOff)
	afterPeakTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, afterPeakAt, afterPeakTo); err != nil {
		panic(err)
	}
}

func emitRecycleSystemEventNodeInRax(e *x64.Emitter) {
	e.PushRax()
	emitAddSchedulerU64Counter(e, schedSystemEventLiveBytesOff, -systemEventSize)
	emitAddSchedulerU64Counter(e, schedSystemEventReclaimedBytesOff, systemEventSize)
	e.PopRax()
	emitScrubSystemEventNodeForRecycle(e)
	e.MovRdiR15()
	e.MovR8FromRdiDisp(schedSystemEventFreeOff)
	e.MovRdiRax()
	e.MovMem64RdiDispR8(systemEventNextOff)
	e.MovRdiR15()
	e.MovMem64RdiDispRax(schedSystemEventFreeOff)
}

func emitScrubSystemEventNodeForRecycle(e *x64.Emitter) {
	e.PushRax()
	e.MovRdiRax()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(systemEventNextOff)
	e.MovMem32RdiDispEax(systemEventKindOff)
	e.MovMem32RdiDispEax(systemEventFlagsOff)
	e.MovMem64RdiDispRax(systemEventSubjectOff)
	e.MovMem64RdiDispRax(systemEventMonitorRefOff)
	e.MovMem64RdiDispRax(systemEventNodeIDOff)
	e.MovMem64RdiDispRax(systemEventNodeEpochOff)
	e.MovMem32RdiDispEax(systemEventReasonKindOff)
	e.MovMem32RdiDispEax(systemEventReasonCodeOff)
	e.MovMem64RdiDispRax(systemEventDedupKeyOff)
	e.PopRax()
}

func emitRecycleSystemEventNodeFromRspDisp(e *x64.Emitter, disp int32) {
	e.MovRaxFromRspDisp(disp)
	emitRecycleSystemEventNodeInRax(e)
}

func emitCopyMessageNodeToRecvScratchFromRspDisp(e *x64.Emitter, disp int32) {
	for off := int32(0); off < msgSize; off += 8 {
		e.MovRaxFromRspDisp(disp)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(off)
		e.MovRdiR15()
		e.MovMem64RdiDispRax(schedRecvScratchOff + off)
	}

	e.MovRaxR15()
	e.AddRaxImm32(schedRecvScratchOff)
	e.MovRdiR15()
	e.MovMem64RdiDispRax(schedPendingMsgOff)
}

func emitInitSchedulerMessagePoolCounters(e *x64.Emitter, bytes uint32) {
	e.MovEaxImm32(bytes)
	e.MovMem64RdiDispRax(schedMsgPoolCapacityBytesOff)
	e.XorEaxEax()
	e.MovMem64RdiDispRax(schedMsgPoolLiveBytesOff)
	e.MovMem64RdiDispRax(schedMsgPoolReclaimedBytesOff)
	e.MovMem64RdiDispRax(schedMsgPoolAllocFailuresOff)
}

func emitInitSchedulerSystemEventPoolCounters(e *x64.Emitter) {
	e.MovEaxImm32(systemEventPoolSize)
	e.MovMem64RdiDispRax(schedSystemEventCapacityBytesOff)
	e.XorEaxEax()
	e.MovMem64RdiDispRax(schedSystemEventLiveBytesOff)
	e.MovMem64RdiDispRax(schedSystemEventPeakBytesOff)
	e.MovMem64RdiDispRax(schedSystemEventReclaimedBytesOff)
	e.MovMem64RdiDispRax(schedSystemEventAllocFailuresOff)
	e.MovMem64RdiDispRax(schedSystemEventReservedCreditsOff)
}

func emitInitActorByteCountersInRdi(e *x64.Emitter, mailboxDepth uint32) {
	e.XorEaxEax()
	e.MovMem64RdiDispRax(actorMailboxBytesOff)
	e.MovMem64RdiDispRax(actorMailboxPeakBytesOff)
	e.MovMem64RdiDispRax(actorReclaimedBytesOff)
	e.MovMem64RdiDispRax(actorBytesCopiedOff)
	e.MovMem64RdiDispRax(actorCopyCountOff)
	e.MovMem64RdiDispRax(actorOverBudgetCountOff)
	e.MovMem64RdiDispRax(actorBackpressureEventsOff)
	e.MovEaxImm32(mailboxDepth * msgSize)
	e.MovMem64RdiDispRax(actorByteBudgetOff)
}

func emitInitActorSystemMailboxInRdi(e *x64.Emitter) {
	e.MovMem32RdiDispImm32(actorSupervisorActiveOff, 0)
	e.MovMem32RdiDispImm32(actorLastSenderHighOff, 0)
	e.XorEaxEax()
	e.MovMem64RdiDispRax(actorSystemMailboxHeadOff)
	e.MovMem64RdiDispRax(actorSystemMailboxTailOff)
	e.MovMem32RdiDispImm32(actorSystemMailboxCountOff, 0)
	e.MovMem32RdiDispImm32(actorSystemMailboxReservedCreditsOff, 0)
	e.MovMem64RdiDispRax(actorSystemMailboxBytesOff)
	e.MovMem64RdiDispRax(actorSystemMailboxPeakBytesOff)
	e.MovMem64RdiDispRax(actorSystemMailboxReclaimedBytesOff)
	e.MovMem64RdiDispRax(actorSystemMailboxOverflowAttemptsOff)
	for slot := 0; slot < 7; slot++ {
		e.MovMem64RdiDispRax(actorSystemRecvScratch0Off + int32(slot*8))
	}
	e.MovMem32RdiDispImm32(actorSystemRecvScratchCountOff, 0)
	e.MovMem32RdiDispImm32(actorSystemRecvScratchStatusOff, actorSystemRecvStatusEmpty)
	e.MovMem32RdiDispImm32(actorWaitKindOff, actorWaitKindNone)
	e.MovMem32RdiDispImm32(actorTerminalReasonKindOff, 0)
	e.MovMem32RdiDispImm32(actorTerminalReasonCodeOff, 0)
}

func emitAddSchedulerU64Counter(e *x64.Emitter, off int32, delta int32) {
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(off)
	e.AddRaxImm32(delta)
	e.MovMem64RdiDispRax(off)
}

func emitMessagePoolAllocationFailure(e *x64.Emitter) {
	emitAddSchedulerU64Counter(e, schedMsgPoolAllocFailuresOff, 1)
}

func emitSystemEventPoolAllocationFailure(e *x64.Emitter) {
	emitAddSchedulerU64Counter(e, schedSystemEventAllocFailuresOff, 1)
}

func emitReserveSystemEventCreditForActorPtrInRdi(e *x64.Emitter) {
	e.PushRdi()
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(schedSystemEventReservedCreditsOff)
	e.CmpRaxImm32(maxSystemEventReservedCredits)
	fullAt := e.JaeRel32()
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(schedSystemEventReservedCreditsOff)
	e.PopRdi()
	e.MovEaxFromRdiDisp(actorSystemMailboxReservedCreditsOff)
	e.AddEaxImm32(1)
	e.MovMem32RdiDispEax(actorSystemMailboxReservedCreditsOff)
	e.XorEaxEax()
	doneAt := e.JmpRel32()

	fullTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, fullAt, fullTo); err != nil {
		panic(err)
	}
	e.PopRdi()
	e.MovEaxImm32(0xFFFFFFFE)

	doneTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, doneAt, doneTo); err != nil {
		panic(err)
	}
}

func emitReleaseSystemEventCreditForActorPtrInRdi(e *x64.Emitter) {
	e.MovEaxFromRdiDisp(actorSystemMailboxReservedCreditsOff)
	e.TestEaxEax()
	doneAt := e.JzRel32()
	e.AddEaxImm32(-1)
	e.MovMem32RdiDispEax(actorSystemMailboxReservedCreditsOff)

	e.PushRdi()
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(schedSystemEventReservedCreditsOff)
	e.TestRaxRax()
	noSchedulerCreditAt := e.JzRel32()
	e.AddRaxImm32(-1)
	e.MovMem64RdiDispRax(schedSystemEventReservedCreditsOff)
	noSchedulerCreditTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, noSchedulerCreditAt, noSchedulerCreditTo); err != nil {
		panic(err)
	}
	e.PopRdi()

	doneTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, doneAt, doneTo); err != nil {
		panic(err)
	}
}

func emitAccountMailboxEnqueueInRdi(e *x64.Emitter) {
	e.MovRaxFromRdiDisp(actorMailboxBytesOff)
	e.AddRaxImm32(msgSize)
	e.MovMem64RdiDispRax(actorMailboxBytesOff)

	e.MovR8FromRdiDisp(actorMailboxPeakBytesOff)
	e.CmpRaxR8()
	updatePeakAt := e.JaRel32()
	afterPeakAt := e.JmpRel32()
	updatePeakTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, updatePeakAt, updatePeakTo); err != nil {
		panic(err)
	}
	e.MovMem64RdiDispRax(actorMailboxPeakBytesOff)
	afterPeakTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, afterPeakAt, afterPeakTo); err != nil {
		panic(err)
	}

	e.MovRaxFromRdiDisp(actorBytesCopiedOff)
	e.AddRaxImm32(msgSize)
	e.MovMem64RdiDispRax(actorBytesCopiedOff)
	e.MovRaxFromRdiDisp(actorCopyCountOff)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(actorCopyCountOff)
}

func emitAccountActorByteBackpressureInRdi(e *x64.Emitter) {
	e.MovRaxFromRdiDisp(actorOverBudgetCountOff)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(actorOverBudgetCountOff)
	e.MovRaxFromRdiDisp(actorBackpressureEventsOff)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(actorBackpressureEventsOff)
}

func emitIncrementSystemMailboxCount(e *x64.Emitter) {
	e.MovEaxFromRdiDisp(actorSystemMailboxCountOff)
	e.AddEaxImm32(1)
	e.MovMem32RdiDispEax(actorSystemMailboxCountOff)
}

func emitDecrementSystemMailboxCount(e *x64.Emitter) {
	e.MovEaxFromRdiDisp(actorSystemMailboxCountOff)
	e.AddEaxImm32(-1)
	e.MovMem32RdiDispEax(actorSystemMailboxCountOff)
}

func emitAccountSystemMailboxEnqueueInRdi(e *x64.Emitter) {
	e.MovRaxFromRdiDisp(actorSystemMailboxBytesOff)
	e.AddRaxImm32(systemEventSize)
	e.MovMem64RdiDispRax(actorSystemMailboxBytesOff)

	e.MovR8FromRdiDisp(actorSystemMailboxPeakBytesOff)
	e.CmpRaxR8()
	updatePeakAt := e.JaRel32()
	afterPeakAt := e.JmpRel32()
	updatePeakTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, updatePeakAt, updatePeakTo); err != nil {
		panic(err)
	}
	e.MovMem64RdiDispRax(actorSystemMailboxPeakBytesOff)
	afterPeakTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, afterPeakAt, afterPeakTo); err != nil {
		panic(err)
	}
}

func emitAccountSystemMailboxDequeueInRdi(e *x64.Emitter) {
	e.MovRaxFromRdiDisp(actorSystemMailboxBytesOff)
	e.AddRaxImm32(-systemEventSize)
	e.MovMem64RdiDispRax(actorSystemMailboxBytesOff)
	e.MovRaxFromRdiDisp(actorSystemMailboxReclaimedBytesOff)
	e.AddRaxImm32(systemEventSize)
	e.MovMem64RdiDispRax(actorSystemMailboxReclaimedBytesOff)
	emitReleaseSystemEventCreditForActorPtrInRdi(e)
}

func emitWakeActorIfBlockedOnSystemMailboxInRdi(e *x64.Emitter) {
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusBlocked)
	notBlockedAt := e.JnzRel32()
	e.MovEaxFromRdiDisp(actorWaitKindOff)
	e.CmpEaxImm32(actorWaitKindSystem)
	notSystemAt := e.JnzRel32()
	e.MovMem32RdiDispImm32(actorStatusOff, statusReady)
	e.MovMem32RdiDispImm32(actorWaitKindOff, actorWaitKindNone)
	emitLinuxActorPublishSlot(e)
	doneTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notBlockedAt, doneTo); err != nil {
		panic(err)
	}
	if err := x64.PatchRel32(e.Buf, notSystemAt, doneTo); err != nil {
		panic(err)
	}
}

func emitWakeActorIfBlockedOnUserMailboxInRdi(e *x64.Emitter) {
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusBlocked)
	notBlockedAt := e.JnzRel32()
	e.MovEaxFromRdiDisp(actorWaitKindOff)
	e.CmpEaxImm32(actorWaitKindUser)
	notUserAt := e.JnzRel32()
	e.MovMem32RdiDispImm32(actorStatusOff, statusReady)
	e.MovMem32RdiDispImm32(actorWaitKindOff, actorWaitKindNone)
	emitLinuxActorPublishSlot(e)
	doneTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notBlockedAt, doneTo); err != nil {
		panic(err)
	}
	if err := x64.PatchRel32(e.Buf, notUserAt, doneTo); err != nil {
		panic(err)
	}
}

func emitEnqueueSystemEventForActorPtrInRdiNodeInRdx(e *x64.Emitter) {
	e.PushRdi() // actor pointer
	e.PushRdx() // system-event node

	e.MovRaxFromRdiDisp(actorSystemMailboxTailOff)
	e.TestRaxRax()
	emptyAt := e.JzRel32()
	e.MovRdiRax()
	e.MovRaxRdx()
	e.MovMem64RdiDispRax(systemEventNextOff)
	emitMovRdiFromRspDisp(e, 8)
	e.MovRaxRdx()
	e.MovMem64RdiDispRax(actorSystemMailboxTailOff)
	appendedAt := e.JmpRel32()

	emptyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, emptyAt, emptyTo); err != nil {
		panic(err)
	}
	emitMovRdiFromRspDisp(e, 8)
	e.MovRaxRdx()
	e.MovMem64RdiDispRax(actorSystemMailboxHeadOff)
	e.MovMem64RdiDispRax(actorSystemMailboxTailOff)

	appendedTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, appendedAt, appendedTo); err != nil {
		panic(err)
	}
	emitIncrementSystemMailboxCount(e)
	emitAccountSystemMailboxEnqueueInRdi(e)
	emitWakeActorIfBlockedOnSystemMailboxInRdi(e)
	e.AddRspImm32(16)
}

func emitAccountMailboxDequeueInRdi(e *x64.Emitter) {
	e.MovRaxFromRdiDisp(actorMailboxBytesOff)
	e.AddRaxImm32(-msgSize)
	e.MovMem64RdiDispRax(actorMailboxBytesOff)
	e.MovRaxFromRdiDisp(actorReclaimedBytesOff)
	e.AddRaxImm32(msgSize)
	e.MovMem64RdiDispRax(actorReclaimedBytesOff)
}

func emitActorMemorySnapshot(e *x64.Emitter, stackBytes int32) error {
	// Argument: rdi points at records of u64 fields:
	// actor_id, current_bytes, peak_bytes, bytes_copied, byte_budget,
	// over_budget_count, backpressure_events, mailbox_current_bytes,
	// mailbox_peak_bytes, stack_live_bytes, stack_reserved_bytes,
	// stack_retained_bytes, stack_released_bytes.
	// Returns the number of actor snapshot records in eax and the number of
	// currently live actor slots in edx. Done/reusable slots may still have
	// retained/released stack accounting records, but they are not live actors.
	e.MovRsiRdi()
	e.XorEcxEcx()
	e.MovR9dImm32(0)

	loopOff := len(e.Buf)
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedCountOff)
	e.CmpEaxEcx()
	bodyAt := e.JaRel32()
	doneAt := e.JmpRel32()

	bodyOff := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, bodyAt, bodyOff); err != nil {
		return err
	}
	e.MovEdxEcx()
	e.Emit(
		0x48,
		0x6B,
		0xD1,
		byte(actorMemorySnapshotRecordSize),
	) // imul rdx, rcx, record size
	e.AddRdxRsi()
	e.MovRaxRcx()
	emitMovMem64RdxDispRax(e, actorMemorySnapshotActorIDOffset)

	e.MovEaxEcx()
	actorPtrFromEaxToRdi(e)
	e.MovR8Rdi()

	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusDone)
	notLiveDoneAt := e.JzRel32()
	e.CmpEaxImm32(statusReclaimable)
	notLiveReclaimableAt := e.JzRel32()
	e.CmpEaxImm32(statusFree)
	notLiveFreeAt := e.JzRel32()
	e.AddR9Imm32(1)
	liveCountDoneOff := len(e.Buf)
	for _, at := range []int{notLiveDoneAt, notLiveReclaimableAt, notLiveFreeAt} {
		if err := x64.PatchRel32(e.Buf, at, liveCountDoneOff); err != nil {
			return err
		}
	}

	emitMovRaxFromR8Disp(e, actorMailboxBytesOff)
	emitMovMem64RdxDispRax(e, actorMemorySnapshotMailboxCurrentOffset)
	if err := emitStoreActorCounterPlusLiveStack(
		e,
		actorMailboxBytesOff,
		actorMemorySnapshotCurrentOffset,
		stackBytes,
	); err !=
		nil {
		return err
	}

	emitMovRaxFromR8Disp(e, actorMailboxPeakBytesOff)
	emitMovMem64RdxDispRax(e, actorMemorySnapshotMailboxPeakOffset)
	if err := emitStoreActorCounterPlusReservedStack(
		e,
		actorMailboxPeakBytesOff,
		actorMemorySnapshotPeakOffset,
		stackBytes,
	); err !=
		nil {
		return err
	}

	emitMovRaxFromR8Disp(e, actorBytesCopiedOff)
	emitMovMem64RdxDispRax(e, actorMemorySnapshotBytesCopiedOffset)
	if err := emitStoreActorCounterPlusReservedStack(
		e,
		actorByteBudgetOff,
		actorMemorySnapshotByteBudgetOffset,
		stackBytes,
	); err !=
		nil {
		return err
	}
	emitMovRaxFromR8Disp(e, actorOverBudgetCountOff)
	emitMovMem64RdxDispRax(e, actorMemorySnapshotOverBudgetOffset)
	emitMovRaxFromR8Disp(e, actorBackpressureEventsOff)
	emitMovMem64RdxDispRax(e, actorMemorySnapshotBackpressureOffset)
	if err := emitStoreActorLiveStackBytes(
		e, actorMemorySnapshotStackLiveOffset, stackBytes,
	); err != nil {
		return err
	}
	if err := emitStoreActorReservedStackBytes(
		e, actorMemorySnapshotStackReservedOffset, stackBytes,
	); err != nil {
		return err
	}
	if err := emitStoreActorRetainedStackBytes(
		e, actorMemorySnapshotStackRetainedOffset, stackBytes,
	); err != nil {
		return err
	}
	if err := emitStoreActorReleasedStackBytes(
		e, actorMemorySnapshotStackReleasedOffset, stackBytes,
	); err != nil {
		return err
	}

	e.AddEcxImm8(1)
	againAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, againAt, loopOff); err != nil {
		return err
	}

	doneOff := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, doneAt, doneOff); err != nil {
		return err
	}
	e.MovRdxR9()
	e.MovEaxEcx()
	e.Ret()
	return nil
}

func emitStoreActorCounterPlusLiveStack(
	e *x64.Emitter,
	counterOff int32,
	recordOff int32,
	stackBytes int32,
) error {
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusDone)
	noStackAt := e.JzRel32()
	e.CmpEaxImm32(statusReclaimable)
	noStackReclaimableAt := e.JzRel32()
	e.CmpEaxImm32(statusFree)
	noStackFreeAt := e.JzRel32()
	emitMovRaxFromR8Disp(e, actorStackInitRspOff)
	e.TestRaxRax()
	noStackReleasedAt := e.JzRel32()
	emitMovRaxFromR8Disp(e, counterOff)
	e.AddRaxImm32(stackBytes)
	emitMovMem64RdxDispRax(e, recordOff)
	doneAt := e.JmpRel32()

	noStackOff := len(e.Buf)
	for _, at := range []int{noStackAt, noStackReclaimableAt, noStackFreeAt, noStackReleasedAt} {
		if err := x64.PatchRel32(e.Buf, at, noStackOff); err != nil {
			return err
		}
	}
	emitMovRaxFromR8Disp(e, counterOff)
	emitMovMem64RdxDispRax(e, recordOff)

	doneOff := len(e.Buf)
	return x64.PatchRel32(e.Buf, doneAt, doneOff)
}

func emitStoreActorCounterPlusReservedStack(
	e *x64.Emitter,
	counterOff int32,
	recordOff int32,
	stackBytes int32,
) error {
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusFree)
	noStackAt := e.JzRel32()
	emitMovRaxFromR8Disp(e, actorStackInitRspOff)
	e.TestRaxRax()
	noStackReleasedAt := e.JzRel32()
	emitMovRaxFromR8Disp(e, counterOff)
	e.AddRaxImm32(stackBytes)
	emitMovMem64RdxDispRax(e, recordOff)
	doneAt := e.JmpRel32()

	noStackOff := len(e.Buf)
	for _, at := range []int{noStackAt, noStackReleasedAt} {
		if err := x64.PatchRel32(e.Buf, at, noStackOff); err != nil {
			return err
		}
	}
	emitMovRaxFromR8Disp(e, counterOff)
	emitMovMem64RdxDispRax(e, recordOff)

	doneOff := len(e.Buf)
	return x64.PatchRel32(e.Buf, doneAt, doneOff)
}

func emitStoreActorLiveStackBytes(e *x64.Emitter, recordOff, stackBytes int32) error {
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusDone)
	zeroDoneAt := e.JzRel32()
	e.CmpEaxImm32(statusReclaimable)
	zeroReclaimableAt := e.JzRel32()
	e.CmpEaxImm32(statusFree)
	zeroFreeAt := e.JzRel32()
	emitMovRaxFromR8Disp(e, actorStackInitRspOff)
	e.TestRaxRax()
	zeroReleasedAt := e.JzRel32()
	e.MovEaxImm32(uint32(stackBytes))
	emitMovMem64RdxDispRax(e, recordOff)
	doneAt := e.JmpRel32()

	zeroOff := len(e.Buf)
	for _, at := range []int{zeroDoneAt, zeroReclaimableAt, zeroFreeAt, zeroReleasedAt} {
		if err := x64.PatchRel32(e.Buf, at, zeroOff); err != nil {
			return err
		}
	}
	e.XorEaxEax()
	emitMovMem64RdxDispRax(e, recordOff)

	doneOff := len(e.Buf)
	return x64.PatchRel32(e.Buf, doneAt, doneOff)
}

func emitStoreActorReservedStackBytes(e *x64.Emitter, recordOff, stackBytes int32) error {
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusFree)
	zeroAt := e.JzRel32()
	emitMovRaxFromR8Disp(e, actorStackInitRspOff)
	e.TestRaxRax()
	zeroReleasedAt := e.JzRel32()
	e.MovEaxImm32(uint32(stackBytes))
	emitMovMem64RdxDispRax(e, recordOff)
	doneAt := e.JmpRel32()

	zeroOff := len(e.Buf)
	for _, at := range []int{zeroAt, zeroReleasedAt} {
		if err := x64.PatchRel32(e.Buf, at, zeroOff); err != nil {
			return err
		}
	}
	e.XorEaxEax()
	emitMovMem64RdxDispRax(e, recordOff)

	doneOff := len(e.Buf)
	return x64.PatchRel32(e.Buf, doneAt, doneOff)
}

func emitStoreActorRetainedStackBytes(e *x64.Emitter, recordOff, stackBytes int32) error {
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusDone)
	retainedAt := e.JzRel32()
	e.CmpEaxImm32(statusReclaimable)
	retainedReclaimableAt := e.JzRel32()
	e.XorEaxEax()
	emitMovMem64RdxDispRax(e, recordOff)
	doneAt := e.JmpRel32()

	retainedOff := len(e.Buf)
	for _, at := range []int{retainedAt, retainedReclaimableAt} {
		if err := x64.PatchRel32(e.Buf, at, retainedOff); err != nil {
			return err
		}
	}
	emitMovRaxFromR8Disp(e, actorStackInitRspOff)
	e.TestRaxRax()
	zeroReleasedAt := e.JzRel32()
	e.MovEaxImm32(uint32(stackBytes))
	emitMovMem64RdxDispRax(e, recordOff)
	retainedDoneAt := e.JmpRel32()

	zeroReleasedOff := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, zeroReleasedAt, zeroReleasedOff); err != nil {
		return err
	}
	e.XorEaxEax()
	emitMovMem64RdxDispRax(e, recordOff)

	doneOff := len(e.Buf)
	for _, at := range []int{doneAt, retainedDoneAt} {
		if err := x64.PatchRel32(e.Buf, at, doneOff); err != nil {
			return err
		}
	}
	return nil
}

func emitStoreActorReleasedStackBytes(e *x64.Emitter, recordOff, stackBytes int32) error {
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusDone)
	doneAt := e.JzRel32()
	e.CmpEaxImm32(statusReclaimable)
	reclaimableAt := e.JzRel32()
	nonDoneAt := e.JmpRel32()

	doneOff := len(e.Buf)
	for _, at := range []int{doneAt, reclaimableAt} {
		if err := x64.PatchRel32(e.Buf, at, doneOff); err != nil {
			return err
		}
	}
	emitMovRaxFromR8Disp(e, actorStackInitRspOff)
	e.TestRaxRax()
	releasedAt := e.JzRel32()
	e.XorEaxEax()
	emitMovMem64RdxDispRax(e, recordOff)
	doneStoreAt := e.JmpRel32()

	releasedOff := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, releasedAt, releasedOff); err != nil {
		return err
	}
	e.MovEaxImm32(uint32(stackBytes))
	emitMovMem64RdxDispRax(e, recordOff)
	releasedDoneAt := e.JmpRel32()

	nonDoneOff := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, nonDoneAt, nonDoneOff); err != nil {
		return err
	}
	e.XorEaxEax()
	emitMovMem64RdxDispRax(e, recordOff)

	finalDoneOff := len(e.Buf)
	for _, at := range []int{doneStoreAt, releasedDoneAt} {
		if err := x64.PatchRel32(e.Buf, at, finalDoneOff); err != nil {
			return err
		}
	}
	return nil
}

func emitMovRaxFromR8Disp(e *x64.Emitter, disp int32) {
	e.Emit(0x49, 0x8B, 0x80)
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], uint32(disp))
	e.Emit(buf[:]...)
}

func emitMovMem64RdxDispRax(e *x64.Emitter, disp int32) {
	if disp == 0 {
		e.Emit(0x48, 0x89, 0x02)
		return
	}
	e.Emit(0x48, 0x89, 0x82)
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], uint32(disp))
	e.Emit(buf[:]...)
}

func emitMessagePoolExhaustedReturn(e *x64.Emitter) {
	e.MovEaxImm32(0xFFFFFFFF)
	e.Ret()
}

func emitClearPendingMsg(e *x64.Emitter) {
	e.MovRdiR15()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(schedPendingMsgOff)
}

func emitMailboxFullCheckForReceiverInEcx(e *x64.Emitter, mailboxDepth uint32) int {
	e.MovEaxEcx()
	actorPtrFromEaxToRdi(e)
	e.MovEaxFromRdiDisp(actorMailboxCountOff)
	e.CmpEaxImm32(int32(mailboxDepth))
	return e.JaeRel32()
}

func emitMailboxByteBudgetCheckForReceiverInEcx(e *x64.Emitter) int {
	e.MovEaxEcx()
	actorPtrFromEaxToRdi(e)
	e.MovRaxFromRdiDisp(actorMailboxBytesOff)
	e.AddRaxImm32(msgSize)
	e.MovR8FromRdiDisp(actorByteBudgetOff)
	e.CmpRaxR8()
	return e.JaRel32()
}

func emitMailboxFullReturn(e *x64.Emitter) {
	e.MovEaxImm32(0xFFFFFFFE)
	e.Ret()
}

func emitInvalidActorHandleReturn(e *x64.Emitter) {
	e.MovEaxImm32(0xFFFFFFFD)
	e.Ret()
}

func emitActorDoneReturn(e *x64.Emitter) {
	e.MovEaxImm32(0xFFFFFFFC)
	e.Ret()
}

func emitDoneActorCheckForReceiverInEcx(e *x64.Emitter) []int {
	e.MovEaxEcx()
	actorPtrFromEaxToRdi(e)
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusDone)
	doneAt := e.JzRel32()
	e.CmpEaxImm32(statusReclaimable)
	reclaimableAt := e.JzRel32()
	e.CmpEaxImm32(statusStopping)
	stoppingAt := e.JzRel32()
	e.MovEaxFromRdiDisp(actorTaskGroupOff)
	e.TestEaxEax()
	noGroupAt := e.JzRel32()
	e.PushRcx()
	e.MovEdiEax()
	groupStatePtrFromEdi(e)
	e.MovEaxFromRdiDisp(0)
	e.CmpEaxImm32(taskGroupCanceled)
	notCanceledAt := e.JnzRel32()
	e.PopRcx()
	canceledAt := e.JmpRel32()

	notCanceledTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, notCanceledAt, notCanceledTo); err != nil {
		panic(err)
	}
	e.PopRcx()
	noGroupTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, noGroupAt, noGroupTo); err != nil {
		panic(err)
	}
	return []int{doneAt, reclaimableAt, stoppingAt, canceledAt}
}

func emitIncrementMailboxCount(e *x64.Emitter) {
	e.MovEaxFromRdiDisp(actorMailboxCountOff)
	e.AddEaxImm32(1)
	e.MovMem32RdiDispEax(actorMailboxCountOff)
}

func emitDecrementMailboxCount(e *x64.Emitter) {
	e.MovEaxFromRdiDisp(actorMailboxCountOff)
	e.SubEaxImm32(1)
	e.MovMem32RdiDispEax(actorMailboxCountOff)
}

func emitMovzxEaxWordRspDisp(e *x64.Emitter, disp byte) {
	e.Emit(0x0F, 0xB7, 0x44, 0x24, disp)
}

func emitMovEaxRspDisp(e *x64.Emitter, disp byte) {
	e.Emit(0x8B, 0x44, 0x24, disp)
}

func emitLeaRdiRspDisp(e *x64.Emitter, disp byte) {
	if disp == 0 {
		e.Emit(0x48, 0x8D, 0x3C, 0x24)
		return
	}
	e.Emit(0x48, 0x8D, 0x7C, 0x24, disp)
}

func emitLeaRsiRspDisp(e *x64.Emitter, disp byte) {
	if disp == 0 {
		e.Emit(0x48, 0x8D, 0x34, 0x24)
		return
	}
	e.Emit(0x48, 0x8D, 0x74, 0x24, disp)
}

func emitMmapAnon(e *x64.Emitter, length int32, sysMmap uint32, mapFlags uint32) {
	emitMmapAnonProtect(e, length, sysMmap, mapFlags, 3)
}

func emitMmapAnonProtect(
	e *x64.Emitter, length int32, sysMmap uint32, mapFlags, protection uint32,
) {
	// mmap(NULL, length, protection, flags, -1, 0)
	e.MovEdiImm32(0)
	e.MovEaxImm32(uint32(length))
	e.MovRsiRax()
	e.MovEdxImm32(protection)
	if sysMmap == darwinLibraryCall {
		e.MovEcxImm32(mapFlags)
		e.MovR8dImm32(0xFFFFFFFF)
		e.MovR9dImm32(0)
		emitDarwinActorMemoryCall(e, "_mmap")
		return
	}
	e.MovR10dImm32(mapFlags)
	e.MovR8dImm32(0xFFFFFFFF)
	e.MovR9dImm32(0)
	e.MovEaxImm32(sysMmap)
	e.Syscall()
}

func actorProcessExitSyscall(darwin bool) uint32 {
	if darwin {
		return darwinLibraryCall
	}
	return 231 // Linux exit_group.
}

func emitCheckUnixActorMapping(e *x64.Emitter, darwin bool) error {
	return emitRequireUnixActorMapping(e, darwin)
}

func emitTrimDoneActorStacks(
	e *x64.Emitter,
	sysMunmap uint32,
	shadowStackSwitch bool,
	stackBytes int32,
) error {
	e.XorEaxEax() // actor slot index
	e.XorEdxEdx() // retained done-stack count

	loopOff := len(e.Buf)
	e.MovRdiR15()
	e.MovEcxFromRdiDisp(schedCountOff)
	e.CmpEaxEcx()
	doneAt := e.JaeRel32()

	e.PushRax()
	e.PushRdx()
	actorPtrFromEaxToRdi(e)
	e.MovEaxFromRdiDisp(actorExecutingOff)
	e.TestEaxEax()
	activeAt := e.JnzRel32()
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusDone)
	doneStackAt := e.JzRel32()
	e.CmpEaxImm32(statusReclaimable)
	reclaimableStackAt := e.JzRel32()
	nextAts := []int{activeAt, e.JmpRel32()}

	stackCandidateOff := len(e.Buf)
	for _, at := range []int{doneStackAt, reclaimableStackAt} {
		if err := x64.PatchRel32(e.Buf, at, stackCandidateOff); err != nil {
			return err
		}
	}

	e.MovRaxFromRdiDisp(actorStackInitRspOff)
	e.TestRaxRax()
	nextAts = append(nextAts, e.JzRel32())

	e.MovEdxFromRspDisp(0)
	e.CmpEdxImm32(maxRetainedDoneActorStacks)
	releaseAt := e.JaeRel32()
	e.AddEdxImm32(1)
	e.MovEaxEdx()
	e.MovMem32RspDispEax(0)
	retainedAt := e.JmpRel32()

	releaseOff := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, releaseAt, releaseOff); err != nil {
		return err
	}
	if err := emitReleaseDoneActorStack(e, sysMunmap, shadowStackSwitch, stackBytes); err != nil {
		return err
	}

	retainedOff := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, retainedAt, retainedOff); err != nil {
		return err
	}
	for _, at := range nextAts {
		if err := x64.PatchRel32(e.Buf, at, retainedOff); err != nil {
			return err
		}
	}

	e.PopRdx()
	e.PopRax()
	e.AddEaxImm32(1)
	againAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, againAt, loopOff); err != nil {
		return err
	}

	doneOff := len(e.Buf)
	return x64.PatchRel32(e.Buf, doneAt, doneOff)
}

func emitReleaseDoneActorStack(
	e *x64.Emitter,
	sysMunmap uint32,
	shadowStackSwitch bool,
	stackBytes int32,
) error {
	e.PushRdi()
	frameBytes := actorInitialFrameBytes(shadowStackSwitch)
	guard := int32(0)
	if sysMunmap == x64abi.LinuxSysV().SysMunmap || sysMunmap == darwinLibraryCall {
		guard = actorGuardPageBytes
	}
	e.AddRaxImm32(-stackBytes - guard + frameBytes)
	e.MovRdiRax()
	emitUnmapActorExtent(e, sysMunmap, uint32(stackBytes+2*guard))
	e.TestRaxRax()
	failedAt := e.JnzRel32()

	e.PopRdi()
	if shadowStackSwitch {
		e.PushRdi()
		e.MovRaxFromRdiDisp(actorShadowStackBaseOff)
		e.MovRdiRax()
		e.MovEaxImm32(ActorShadowStackExtentBytesV1)
		e.MovRsiRax()
		e.MovEaxImm32(sysMunmap)
		e.Syscall()
		e.PopRdi()
	}
	e.XorEaxEax()
	e.MovMem64RdiDispRax(actorRspOff)
	e.MovMem64RdiDispRax(actorStackInitRspOff)
	if shadowStackSwitch {
		e.MovMem64RdiDispRax(actorShadowStackBaseOff)
		e.MovMem64RdiDispRax(actorShadowTokenOff)
	}
	doneAt := e.JmpRel32()

	failedOff := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, failedAt, failedOff); err != nil {
		return err
	}
	e.PopRdi()

	doneOff := len(e.Buf)
	return x64.PatchRel32(e.Buf, doneAt, doneOff)
}
