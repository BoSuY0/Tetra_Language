package execkernel

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"

	"tetra_language/compiler/internal/runtimeabi"
)

// Publication sources of the native activation-ticket producer. They mirror
// SchedulerQueueSourceV1 of the Go model. RunningCleanup is the Go
// publishRunningCleanupLockedV2 route, which publishes a cleanup descriptor
// for a terminal RUNNING Actor on the worker that still owns it.
const (
	KernelActorPublishInitialReadyV2      = 1
	KernelActorPublishExternalWakeV2      = 2
	KernelActorPublishReactorWakeV2       = 3
	KernelActorPublishRescheduleV2        = 4
	KernelActorPublishNonRunningCleanupV2 = 5
	KernelActorPublishRunningCleanupV2    = 6
)

// Queue kinds stored in ActorSlot.ReadyQueueKind.
const (
	KernelActorQueueLocalV2  = 1
	KernelActorQueueGlobalV2 = 2
)

// Routes returned in EAX by the native claim. Zero is a refusal that changed
// no slot, ticket or WorkerLocal byte.
const (
	KernelActorTurnRefusedV2  = 0
	KernelActorTurnFreshV2    = 1
	KernelActorTurnResumeV2   = 2
	KernelActorTurnCleanupV2  = 3
	KernelActorTurnRedirectV2 = 4
)

// KernelActorTurnCodeV2 is raw private Kernel Code with two SysV entries and
// exactly one unresolved external rel32. FatalRel32 names the four-byte
// displacement of the only JMP to the exact P68 FATAL role, relative to its
// following byte. These are constructor outputs, not a linker permit,
// provenance proof or production selection.
type KernelActorTurnCodeV2 struct {
	Code          []byte
	PublishOffset uint32
	ClaimOffset   uint32
	FatalRel32    uint32
}

const (
	kernelActorMappingExtentV2 = 4096 * 896
	kernelActorArenaExtentV2   = runtimeabi.MaximumTicketsV1 * runtimeabi.KernelTicketSlotBytesV1
	kernelActorGenerationMaxV2 = uint64(1)<<48 - 1
	kernelActorTerminalLimitV2 = uint64(runtimeabi.ActivationTerminalFirstV1) + 1_400_000
	kernelActorStackBytesV2    = 65_536
	kernelActorFrameBytesV2    = 48
	kernelActorDescriptorHdrV2 = uint64(64)<<32 | 1
)

// BuildKernelActorTurnCodeV2 ports the Go-model V2 scheduler producer and the
// P68 claim (claimActorTurnP68V3) to native Code. No current object, linker
// or startup path selects it.
//
// PUBLISH(RDI=Actor mapping base, RSI=ticket arena base, RDX=ordinal,
// RCX=nonzero ready sequence, R8=source|queue_kind<<8, R9=worker) publishes the
// slot's DORMANT activation ticket in the Go-model order: ticket RESERVING,
// queue kind, lifecycle, ready sequence, exact descriptor, then PUBLISHED. It
// returns RAX=handle. A refusal returns RAX=0 and RDX=0 without a write. A
// lost queue-kind or lifecycle CAS rolls the ticket to DORMANT(g+1) and
// returns RAX=0 and RDX=the new handle. The caller owns the queue cell.
// INITIAL_READY publishes dispatch_count zero. Only the validator owns 0->1.
//
// CLAIM(RDI=WorkerLocal, RSI=handle, RDX=Actor mapping base, RCX=ticket
// arena base, R8=queue kind, R9=nonzero run sequence, [RSP+8]=nonzero ready
// sequence for a redirect) consumes one popped handle. Before the PUBLISHED to
// CLAIMED CAS it refuses with EAX=0 and no write. After it, every failure takes
// the FATAL role. Routes:
//   - FRESH: RUNNING, current_actor set, ticket held CLAIMED for the validator.
//   - RESUME: RUNNING, current_actor set, ticket recycled, RDX=saved RIP.
//   - CLEANUP: CLEANUP_RUNNING, ticket recycled, WorkerLocal cleanup handoff.
//   - REDIRECT: ticket recycled, RUNNING terminal intent, and a new GLOBAL
//     cleanup ticket published. RDX=that handle.
//
// The coordinator still owns the queue cells, the shadow token and the
// HandoffPayload fields, which have no frozen native placement.
func BuildKernelActorTurnCodeV2() (KernelActorTurnCodeV2, error) {
	if kernelActorArenaExtentV2 != 1_572_864 ||
		runtimeabi.KernelTicketSlotBytesV1 != 192 ||
		runtimeabi.ActivationTerminalFirstV1 != 0xffe00000 {
		return KernelActorTurnCodeV2{}, fmt.Errorf("Kernel Actor turn: closed geometry changed")
	}
	e := &kernelTurnEmitterV2{}
	result := KernelActorTurnCodeV2{}
	result.PublishOffset = uint32(len(e.code))
	emitKernelActorPublishV2(e)
	e.align16()
	result.ClaimOffset = uint32(len(e.code))
	emitKernelActorClaimV2(e)
	e.align16()
	emitKernelActorClaimHelpersV2(e)
	e.label("fatal")
	e.emit(0xfc, 0xe9) // fatal exits unconditionally, even with a frame live
	result.FatalRel32 = uint32(len(e.code))
	e.u32(0)
	code, err := e.finish()
	if err != nil {
		return KernelActorTurnCodeV2{}, err
	}
	result.Code = code
	return result, nil
}

// ValidateKernelActorTurnCodeV2 compares every byte and offset with the closed
// constructor. Placement, provider provenance and FATAL binding stay separate.
func ValidateKernelActorTurnCodeV2(candidate KernelActorTurnCodeV2) error {
	want, err := BuildKernelActorTurnCodeV2()
	if err != nil {
		return err
	}
	if !bytes.Equal(candidate.Code, want.Code) ||
		candidate.PublishOffset != want.PublishOffset ||
		candidate.ClaimOffset != want.ClaimOffset ||
		candidate.FatalRel32 != want.FatalRel32 {
		return fmt.Errorf("Kernel Actor turn Code differs from the closed constructor")
	}
	return nil
}

// Publication frame, RBP-relative.
const (
	pubRouteV2     = 0
	pubWorkerV2    = 8
	pubSequenceV2  = 16
	pubSlotOneV2   = 24
	pubTicketGenV2 = 32
	pubFromV2      = 40
	pubToV2        = 48
	pubFlagsV2     = 56
	pubFrameV2     = 64
)

func emitKernelActorPublishV2(e *kernelTurnEmitterV2) {
	e.label("publish")
	e.emit(0x55) // push rbp
	e.arith(5, true, tRSP, pubFrameV2)
	e.movRR(tRBP, tRSP)
	emitKernelActorBaseCheckV2(e, tRDI, kernelActorMappingExtentV2, "p_refuse")
	emitKernelActorBaseCheckV2(e, tRSI, kernelActorArenaExtentV2, "p_refuse")
	e.arith(7, true, tRDX, 4096)
	e.jcc(ccAE, "p_refuse")
	e.regOp(0x85, true, tRCX, tRCX)
	e.jcc(ccE, "p_refuse")
	e.store(tRBP, pubSequenceV2, tRCX)
	e.store(tRBP, pubRouteV2, tR8)
	e.store(tRBP, pubWorkerV2, tR9)
	e.imul(tRAX, tRDX, 896)
	e.regOp(0x01, true, tRAX, tRDI)
	e.movRR(tR10, tRAX)
	e.imul(tRAX, tRDX, runtimeabi.KernelTicketSlotBytesV1)
	e.regOp(0x01, true, tRAX, tRSI)
	e.movRR(tR11, tRAX)
	e.movRR(tRAX, tRDX)
	e.arith(0, true, tRAX, 1)
	e.store(tRBP, pubSlotOneV2, tRAX)

	// Each source loads RSI=lifecycle low16 mask, RDI=required low16,
	// RCX=target low16, RDX=descriptor flags and R8=exclusive ticket bound.
	for _, route := range []struct {
		word  int32
		label string
	}{
		{KernelActorPublishInitialReadyV2 | KernelActorQueueGlobalV2<<8, "p_initial"},
		{KernelActorPublishExternalWakeV2 | KernelActorQueueGlobalV2<<8, "p_wake"},
		{KernelActorPublishReactorWakeV2 | KernelActorQueueGlobalV2<<8, "p_wake"},
		{KernelActorPublishRescheduleV2 | KernelActorQueueLocalV2<<8, "p_reschedule"},
		{KernelActorPublishRescheduleV2 | KernelActorQueueGlobalV2<<8, "p_reschedule"},
		{KernelActorPublishNonRunningCleanupV2 | KernelActorQueueGlobalV2<<8, "p_waiting_cleanup"},
		{KernelActorPublishRunningCleanupV2 | KernelActorQueueGlobalV2<<8, "p_running_cleanup"},
	} {
		e.arith(7, true, tR8, route.word)
		e.jcc(ccE, route.label)
	}
	e.jmp("p_refuse")
	for _, source := range []struct {
		label                  string
		owned                  bool
		mask, required, target uint32
		flags, bound           uint32
	}{
		{"p_initial", false, 0xffff, 0x0002, 0x13, 1, runtimeabi.ActivationTerminalFirstV1},
		{"p_wake", false, 0xffff, 0x0005, 0x13, 5, runtimeabi.ActivationTerminalFirstV1},
		{"p_reschedule", true, 0xffdf, 0x0004, 0x13, 1, runtimeabi.ActivationTerminalFirstV1},
		{"p_waiting_cleanup", false, 0xffff, 0x00c5, 0xd6, 6, math.MaxUint32},
		{"p_running_cleanup", true, 0xffdf, 0x00c4, 0xd6, 6, uint32(kernelActorTerminalLimitV2)},
	} {
		e.label(source.label)
		e.imm32(tRDI, source.required)
		if source.owned {
			// RUNNING owner: worker 1..64 in lifecycle bits 9..15.
			e.regOp(0x85, true, tR9, tR9)
			e.jcc(ccE, "p_refuse")
			e.arith(7, true, tR9, 64)
			e.jcc(ccA, "p_refuse")
			e.movRR(tRAX, tR9)
			e.shift(4, tRAX, 9)
			e.regOp(0x09, true, tRDI, tRAX)
		} else {
			e.regOp(0x85, true, tR9, tR9)
			e.jcc(ccNE, "p_refuse")
		}
		e.imm32(tRSI, source.mask)
		e.imm32(tRCX, source.target)
		e.imm32(tRDX, source.flags)
		e.imm32(tR8, source.bound)
		e.jmp("p_common")
	}

	e.label("p_common")
	e.store(tRBP, pubFlagsV2, tRDX)
	e.load(tRAX, tR10, 8)
	e.store(tRBP, pubFromV2, tRAX)
	e.shift(5, tRAX, 16)
	e.regOp(0x85, true, tRAX, tRAX)
	e.jcc(ccE, "p_refuse")
	e.shift(4, tRAX, 16)
	e.regOp(0x09, true, tRAX, tRCX)
	e.store(tRBP, pubToV2, tRAX)
	e.load(tRAX, tRBP, pubFromV2)
	e.regOp(0x21, true, tRAX, tRSI)
	e.regOp(0x39, true, tRAX, tRDI)
	e.jcc(ccNE, "p_refuse")
	// Ticket handle: generation g in [1, bound), slot plus one.
	e.load(tRAX, tR10, 176)
	e.mov32RR(tRDX, tRAX)
	e.cmpRegMem(tRDX, tRBP, pubSlotOneV2)
	e.jcc(ccNE, "p_refuse")
	e.movRR(tRCX, tRAX)
	e.shift(5, tRCX, 32)
	e.jcc(ccE, "p_refuse")
	e.regOp(0x39, true, tRCX, tR8)
	e.jcc(ccAE, "p_refuse")
	e.store(tRBP, pubTicketGenV2, tRCX)
	emitKernelActorSlotIdentityV2(e, pubSlotOneV2, "p_refuse")
	e.cmpMem32Zero(tR10, 444)
	e.jcc(ccNE, "p_refuse")
	// Exact DORMANT(g) ticket with an empty descriptor.
	emitKernelTicketControlV2(e, tRAX, pubTicketGenV2, runtimeabi.ActivationTicketDormantV1)
	e.cmpRegMem(tRAX, tR11, 0)
	e.jcc(ccNE, "p_refuse")
	emitKernelTicketIdentityV2(e, pubTicketGenV2, "p_refuse")
	for offset := 64; offset < 160; offset += 8 {
		e.cmpMemZero(tR11, offset)
		e.jcc(ccNE, "p_refuse")
	}

	emitKernelTicketControlV2(e, tRAX, pubTicketGenV2, runtimeabi.ActivationTicketDormantV1)
	e.movRR(tRCX, tRAX)
	e.arith(0, true, tRCX, 1<<16)
	e.lockCmpxchg(true, tR11, 0, tRCX)
	e.jcc(ccNE, "p_refuse")
	e.load(tRCX, tRBP, pubRouteV2)
	e.shift(5, tRCX, 8)
	e.regOp(0x31, false, tRAX, tRAX) // comparand: ReadyQueueKind NONE
	e.lockCmpxchg(false, tR10, 444, tRCX)
	e.jcc(ccNE, "p_rollback_ticket")
	e.load(tRAX, tRBP, pubFromV2)
	e.load(tRCX, tRBP, pubToV2)
	e.lockCmpxchg(true, tR10, 8, tRCX)
	e.jcc(ccNE, "p_rollback_kind")
	e.load(tRAX, tRBP, pubSequenceV2)
	e.store(tR10, 432, tRAX)
	e.storeImm(false, tR10, 440, 0)
	e.imm64(tRAX, kernelActorDescriptorHdrV2)
	e.store(tR11, 64, tRAX)
	e.store(tR11, 72, tR10)
	e.load(tRAX, tR10, 0)
	e.store(tR11, 80, tRAX)
	e.load(tRAX, tRBP, pubFromV2)
	e.shift(5, tRAX, 16)
	e.store(tR11, 88, tRAX)
	e.load(tRAX, tR10, 176)
	e.store(tR11, 96, tRAX)
	e.load(tRAX, tRBP, pubFlagsV2)
	e.store32(tR11, 112, tRAX)
	e.load32(tRAX, tR10, 216)
	e.store32(tR11, 116, tRAX)
	e.load(tRAX, tRBP, pubTicketGenV2)
	e.store(tR11, 120, tRAX)
	emitKernelTicketControlV2(e, tRAX, pubTicketGenV2, runtimeabi.ActivationTicketReservingV1)
	e.movRR(tRCX, tRAX)
	e.arith(0, true, tRCX, 1<<16)
	e.lockCmpxchg(true, tR11, 0, tRCX)
	e.jcc(ccNE, "fatal")
	e.load(tRAX, tR10, 176)
	e.regOp(0x31, false, tRDX, tRDX)
	e.label("p_return")
	e.arith(0, true, tRSP, pubFrameV2)
	e.emit(0x5d, 0xc3) // pop rbp; ret

	e.label("p_rollback_kind")
	e.load(tRAX, tRBP, pubRouteV2)
	e.shift(5, tRAX, 8)
	e.regOp(0x31, false, tRCX, tRCX)
	e.lockCmpxchg(false, tR10, 444, tRCX)
	e.jcc(ccNE, "fatal")
	e.label("p_rollback_ticket")
	e.load(tRAX, tRBP, pubTicketGenV2)
	e.arith(0, true, tRAX, 1)
	e.shift(4, tRAX, 32)
	e.store(tR11, 168, tRAX)
	e.movRR(tRCX, tRAX)
	e.arith(1, true, tRCX, kernelTicketControlLowV2(runtimeabi.ActivationTicketDormantV1))
	emitKernelTicketControlV2(e, tRAX, pubTicketGenV2, runtimeabi.ActivationTicketReservingV1)
	e.lockCmpxchg(true, tR11, 0, tRCX)
	e.jcc(ccNE, "fatal")
	e.load(tRAX, tRBP, pubTicketGenV2)
	e.arith(0, true, tRAX, 1)
	e.shift(4, tRAX, 32)
	e.orRegMem(tRAX, tRBP, pubSlotOneV2)
	e.store(tR10, 176, tRAX)
	e.movRR(tRDX, tRAX)
	e.regOp(0x31, false, tRAX, tRAX)
	e.jmp("p_return")
	e.label("p_refuse")
	e.regOp(0x31, false, tRAX, tRAX)
	e.regOp(0x31, false, tRDX, tRDX)
	e.jmp("p_return")
}

// Claim frame, RBP-relative. The seventh SysV argument is at RBP+frame+16.
const (
	clmWorkerV2    = 0
	clmHandleV2    = 8
	clmMappingV2   = 16
	clmArenaV2     = 24
	clmKindV2      = 32
	clmRunV2       = 40
	clmReadyV2     = 48
	clmSlotOneV2   = 56
	clmTicketGenV2 = 64
	clmFromV2      = 72
	clmToV2        = 80
	clmRouteV2     = 88
	clmPhysicalV2  = 96
	clmResumeV2    = 104
	clmPreclaimV2  = 112
	clmFrameV2     = 128

	clmTerminalRouteV2 = 5 // private: CLEANUP after the terminal-ticket bound
)

func emitKernelActorClaimV2(e *kernelTurnEmitterV2) {
	e.emit(0x55)
	e.arith(5, true, tRSP, clmFrameV2)
	e.movRR(tRBP, tRSP)
	for _, saved := range []struct{ offset, reg int }{
		{clmWorkerV2, tRDI}, {clmHandleV2, tRSI}, {clmMappingV2, tRDX},
		{clmArenaV2, tRCX}, {clmKindV2, tR8}, {clmRunV2, tR9},
	} {
		e.store(tRBP, saved.offset, saved.reg)
	}
	e.load(tRAX, tRBP, clmFrameV2+16)
	e.store(tRBP, clmReadyV2, tRAX)
	// WorkerLocal: self, physical worker 1..64, no current turn or handoff.
	e.regOp(0x85, true, tRDI, tRDI)
	e.jcc(ccE, "c_refuse")
	e.movRR(tRAX, tRDI)
	e.arith(4, true, tRAX, 63)
	e.jcc(ccNE, "c_refuse")
	e.cmpRegMem(tRDI, tRDI, 0)
	e.jcc(ccNE, "c_refuse")
	e.load(tRAX, tRDI, 24)
	e.regOp(0x85, true, tRAX, tRAX)
	e.jcc(ccE, "c_refuse")
	e.arith(7, true, tRAX, 64)
	e.jcc(ccA, "c_refuse")
	e.store(tRBP, clmPhysicalV2, tRAX)
	e.cmpMemZero(tRDI, 40)
	e.jcc(ccNE, "c_refuse")
	e.cmpMemZero(tRDI, 112)
	e.jcc(ccNE, "c_refuse")
	e.regOp(0x85, true, tR9, tR9)
	e.jcc(ccE, "c_refuse")
	e.cmpMemZero(tRBP, clmReadyV2)
	e.jcc(ccE, "c_refuse")
	e.arith(7, true, tR8, KernelActorQueueLocalV2)
	e.jcc(ccE, "c_kind")
	e.arith(7, true, tR8, KernelActorQueueGlobalV2)
	e.jcc(ccNE, "c_refuse")
	e.label("c_kind")
	emitKernelActorBaseCheckV2(e, tRDX, kernelActorMappingExtentV2, "c_refuse")
	emitKernelActorBaseCheckV2(e, tRCX, kernelActorArenaExtentV2, "c_refuse")
	// Handle: slot plus one 1..4096, ticket generation 1..max-1.
	e.mov32RR(tRAX, tRSI)
	e.regOp(0x85, true, tRAX, tRAX)
	e.jcc(ccE, "c_refuse")
	e.arith(7, true, tRAX, 4096)
	e.jcc(ccA, "c_refuse")
	e.store(tRBP, clmSlotOneV2, tRAX)
	e.movRR(tRAX, tRSI)
	e.shift(5, tRAX, 32)
	e.jcc(ccE, "c_refuse")
	e.imm32(tRCX, math.MaxUint32)
	e.regOp(0x39, true, tRAX, tRCX)
	e.jcc(ccAE, "c_refuse")
	e.store(tRBP, clmTicketGenV2, tRAX)
	e.load(tRAX, tRBP, clmSlotOneV2)
	e.arith(5, true, tRAX, 1)
	e.imul(tRCX, tRAX, 896)
	e.load(tRDX, tRBP, clmMappingV2)
	e.regOp(0x01, true, tRCX, tRDX)
	e.movRR(tR10, tRCX)
	e.imul(tRCX, tRAX, runtimeabi.KernelTicketSlotBytesV1)
	e.load(tRDX, tRBP, clmArenaV2)
	e.regOp(0x01, true, tRCX, tRDX)
	e.movRR(tR11, tRCX)

	emitKernelActorSlotIdentityV2(e, clmSlotOneV2, "c_refuse")
	e.load(tRAX, tRBP, clmHandleV2)
	e.cmpRegMem(tRAX, tR10, 176)
	e.jcc(ccNE, "c_refuse")
	e.load32(tRAX, tR10, 444)
	e.cmpRegMem(tRAX, tRBP, clmKindV2)
	e.jcc(ccNE, "c_refuse")
	emitKernelTicketControlV2(e, tRAX, clmTicketGenV2, runtimeabi.ActivationTicketPublishedV1)
	e.cmpRegMem(tRAX, tR11, 0)
	e.jcc(ccNE, "c_refuse")
	emitKernelTicketIdentityV2(e, clmTicketGenV2, "c_refuse")
	// The exact executable descriptor written by PUBLISH.
	e.imm64(tRAX, kernelActorDescriptorHdrV2)
	e.cmpRegMem(tRAX, tR11, 64)
	e.jcc(ccNE, "c_refuse")
	e.cmpRegMem(tR10, tR11, 72)
	e.jcc(ccNE, "c_refuse")
	e.load(tRAX, tR10, 0)
	e.cmpRegMem(tRAX, tR11, 80)
	e.jcc(ccNE, "c_refuse")
	e.load(tRAX, tR11, 88)
	e.regOp(0x85, true, tRAX, tRAX)
	e.jcc(ccE, "c_refuse")
	e.imm64(tRCX, kernelActorGenerationMaxV2)
	e.regOp(0x39, true, tRAX, tRCX)
	e.jcc(ccAE, "c_refuse")
	e.store(tRBP, clmPreclaimV2, tRAX)
	e.load(tRAX, tRBP, clmHandleV2)
	e.cmpRegMem(tRAX, tR11, 96)
	e.jcc(ccNE, "c_refuse")
	e.cmpMemZero(tR11, 104)
	e.jcc(ccNE, "c_refuse")
	e.load32(tRAX, tR11, 116)
	e.cmpReg32Mem(tRAX, tR10, 216)
	e.jcc(ccNE, "c_refuse")
	e.load(tRAX, tRBP, clmTicketGenV2)
	e.cmpRegMem(tRAX, tR11, 120)
	e.jcc(ccNE, "c_refuse")
	for offset := 128; offset < 160; offset += 8 {
		e.cmpMemZero(tR11, offset)
		e.jcc(ccNE, "c_refuse")
	}
	// Lifecycle generation must equal the descriptor preclaim generation.
	e.load(tRCX, tR10, 8)
	e.store(tRBP, clmFromV2, tRCX)
	e.movRR(tRDX, tRCX)
	e.shift(5, tRDX, 16)
	e.cmpRegMem(tRDX, tRBP, clmPreclaimV2)
	e.jcc(ccNE, "c_refuse")
	e.arith(4, true, tRCX, 0xffff)
	e.load32(tRAX, tR11, 112)
	e.arith(7, false, tRAX, 6)
	e.jcc(ccE, "c_cleanup_source")
	e.arith(7, false, tRAX, 1)
	e.jcc(ccE, "c_turn_source")
	e.arith(7, false, tRAX, 5)
	e.jcc(ccNE, "c_refuse")
	e.label("c_turn_source")
	e.arith(7, true, tRCX, 0xd3)
	e.jcc(ccE, "c_terminal")
	e.arith(7, true, tRCX, 0x13)
	e.jcc(ccNE, "c_refuse")
	e.call("c_context")
	e.regOp(0x85, true, tRAX, tRAX)
	e.jcc(ccE, "c_refuse")
	e.store(tRBP, clmRouteV2, tRAX)
	e.store(tRBP, clmResumeV2, tRDX)
	e.load(tRAX, tRBP, clmPhysicalV2)
	e.shift(4, tRAX, 9)
	e.arith(1, true, tRAX, 4) // RUNNING
	e.jmp("c_target")
	e.label("c_cleanup_source")
	e.arith(7, true, tRCX, 0xd6)
	e.jcc(ccNE, "c_refuse")
	e.storeImm(true, tRBP, clmRouteV2, KernelActorTurnCleanupV2)
	e.jmp("c_cleanup_word")
	e.label("c_terminal")
	e.storeImm(true, tRBP, clmRouteV2, clmTerminalRouteV2)
	e.label("c_cleanup_word")
	e.load(tRAX, tRBP, clmPhysicalV2)
	e.shift(4, tRAX, 9)
	e.arith(1, true, tRAX, 0x1c7) // CLEANUP_RUNNING|CANCEL|TERMINAL|CLEANUP
	e.label("c_target")
	e.load(tRCX, tRBP, clmPreclaimV2)
	e.arith(0, true, tRCX, 1)
	e.shift(4, tRCX, 16)
	e.regOp(0x09, true, tRAX, tRCX)
	e.store(tRBP, clmToV2, tRAX)

	// The sole consuming CAS. Every later failure is FATAL.
	emitKernelTicketControlV2(e, tRAX, clmTicketGenV2, runtimeabi.ActivationTicketPublishedV1)
	e.movRR(tRCX, tRAX)
	e.arith(0, true, tRCX, 1<<16)
	e.lockCmpxchg(true, tR11, 0, tRCX)
	e.jcc(ccNE, "c_refuse")
	e.load(tRAX, tRBP, clmKindV2)
	e.regOp(0x31, false, tRCX, tRCX)
	e.lockCmpxchg(false, tR10, 444, tRCX)
	e.jcc(ccNE, "fatal")
	e.storeImm(false, tR10, 440, 0)
	e.cmpMemImm(tRBP, clmRouteV2, clmTerminalRouteV2)
	e.jcc(ccNE, "c_bounded")
	e.load(tRAX, tRBP, clmTicketGenV2)
	e.imm32(tRCX, uint32(kernelActorTerminalLimitV2))
	e.regOp(0x39, true, tRAX, tRCX)
	e.jcc(ccAE, "fatal")
	e.storeImm(true, tRBP, clmRouteV2, KernelActorTurnCleanupV2)
	e.label("c_bounded")
	e.load(tRAX, tRBP, clmFromV2)
	e.load(tRCX, tRBP, clmToV2)
	e.lockCmpxchg(true, tR10, 8, tRCX)
	e.jcc(ccNE, "fatal")
	e.cmpMemImm(tRBP, clmRouteV2, KernelActorTurnCleanupV2)
	e.jcc(ccNE, "c_normal")
	e.call("c_complete")
	e.load(tRDI, tRBP, clmWorkerV2)
	e.store(tRDI, 112, tR10)
	e.load(tRAX, tRBP, clmToV2)
	e.store(tRDI, 120, tRAX)
	e.storeImm(false, tRDI, 128, 4) // ActorHandoffCleanupV2
	e.lockInc(tRDI, 136)
	e.imm32(tRAX, KernelActorTurnCleanupV2)
	e.regOp(0x31, false, tRDX, tRDX)
	e.jmp("c_return")

	e.label("c_normal")
	e.cmpMemZero(tR10, 352)
	e.jcc(ccE, "c_turn")
	emitKernelActorRedirectV2(e)

	e.label("c_turn")
	e.call("c_context")
	e.cmpRegMem(tRAX, tRBP, clmRouteV2)
	e.jcc(ccNE, "fatal")
	e.cmpRegMem(tRDX, tRBP, clmResumeV2)
	e.jcc(ccNE, "fatal")
	e.storeImm(true, tR10, 256, 0)
	e.load(tRAX, tRBP, clmRunV2)
	e.store(tR10, 272, tRAX)
	e.load(tRDI, tRBP, clmWorkerV2)
	e.store(tRDI, 40, tR10)
	e.cmpMemImm(tRBP, clmRouteV2, KernelActorTurnFreshV2)
	e.jcc(ccE, "c_fresh")
	e.call("c_complete")
	e.imm32(tRAX, KernelActorTurnResumeV2)
	e.load(tRDX, tRBP, clmResumeV2)
	e.jmp("c_return")
	e.label("c_fresh")
	// The fresh ticket stays CLAIMED until the first handoff completes it.
	e.imm32(tRAX, KernelActorTurnFreshV2)
	e.regOp(0x31, false, tRDX, tRDX)
	e.label("c_return")
	e.arith(0, true, tRSP, clmFrameV2)
	e.emit(0x5d, 0xc3)
	e.label("c_refuse")
	e.regOp(0x31, false, tRAX, tRAX)
	e.regOp(0x31, false, tRDX, tRDX)
	e.jmp("c_return")
}

// emitKernelActorRedirectV2 mirrors the P68 bridge for a normal claim whose
// slot already has CleanupPending: complete the claim, add RUNNING terminal
// intent, then publish a GLOBAL cleanup ticket on the same worker.
func emitKernelActorRedirectV2(e *kernelTurnEmitterV2) {
	e.call("c_complete")
	e.load32(tRAX, tR10, 208)
	e.regOp(0x85, false, tRAX, tRAX)
	e.jcc(ccNE, "c_reason")
	e.imm32(tRAX, 1) // ActorTerminalNormalV2
	e.label("c_reason")
	e.arith(7, false, tRAX, 7) // ActorTerminalResourceLimitV2
	e.jcc(ccA, "fatal")
	e.store(tRBP, clmResumeV2, tRAX)
	e.imm32(tRDX, 4) // bounded CAS retry; exhaustion is FATAL
	e.label("c_mark")
	e.load(tRAX, tR10, 8)
	e.movRR(tRCX, tRAX)
	e.arith(4, true, tRCX, 0xf)
	e.arith(7, true, tRCX, 4)
	e.jcc(ccNE, "fatal")
	e.movRR(tRCX, tRAX)
	e.shift(5, tRCX, 9)
	e.arith(4, true, tRCX, 0x7f)
	e.cmpRegMem(tRCX, tRBP, clmPhysicalV2)
	e.jcc(ccNE, "fatal")
	e.movRR(tRCX, tRAX)
	e.arith(4, true, tRCX, 0xe0)
	e.arith(7, true, tRCX, 0xe0)
	e.jcc(ccE, "c_marked")
	e.movRR(tRCX, tRAX)
	e.arith(1, true, tRCX, 0xe0) // PENDING|CANCEL|TERMINAL
	e.lockCmpxchg(true, tR10, 8, tRCX)
	e.jcc(ccE, "c_marked")
	e.arith(5, true, tRDX, 1)
	e.jcc(ccNE, "c_mark")
	e.jmp("fatal")
	e.label("c_marked")
	e.storeImm(true, tR10, 352, 1)
	e.load(tRAX, tRBP, clmResumeV2)
	e.store32(tR10, 208, tRAX)
	e.load(tRDI, tRBP, clmMappingV2)
	e.load(tRSI, tRBP, clmArenaV2)
	e.load(tRDX, tRBP, clmSlotOneV2)
	e.arith(5, true, tRDX, 1)
	e.load(tRCX, tRBP, clmReadyV2)
	e.imm32(tR8, KernelActorPublishRunningCleanupV2|KernelActorQueueGlobalV2<<8)
	e.load(tR9, tRBP, clmPhysicalV2)
	e.call("publish")
	e.regOp(0x85, true, tRAX, tRAX)
	e.jcc(ccE, "fatal")
	e.movRR(tRDX, tRAX)
	e.imm32(tRAX, KernelActorTurnRedirectV2)
	e.jmp("c_return")
}

func emitKernelActorClaimHelpersV2(e *kernelTurnEmitterV2) {
	// c_context returns RAX=FRESH or RESUME and RDX=saved RIP, or RAX=0. It
	// reads only R10 and the claim frame.
	e.label("c_context")
	e.cmpMemImm(tR10, 32, kernelActorStackBytesV2)
	e.jcc(ccNE, "c_context_bad")
	e.load(tRAX, tR10, 16)
	e.orRegMem(tRAX, tR10, 448)
	e.jcc(ccNE, "c_context_resume")
	e.cmpMemZero(tR10, 264)
	e.jcc(ccNE, "c_context_bad")
	e.imm32(tRAX, KernelActorTurnFreshV2)
	e.regOp(0x31, false, tRDX, tRDX)
	e.emit(0xc3)
	e.label("c_context_resume")
	e.load(tRAX, tR10, 16)
	e.regOp(0x85, true, tRAX, tRAX)
	e.jcc(ccE, "c_context_bad")
	e.load(tRCX, tR10, 448)
	e.regOp(0x85, true, tRCX, tRCX)
	e.jcc(ccE, "c_context_bad")
	e.cmpRegMem(tRCX, tRBP, clmPreclaimV2) // context generation + 1 == running
	e.jcc(ccNE, "c_context_bad")
	e.cmpMemImm(tR10, 264, 1)
	e.jcc(ccNE, "c_context_bad")
	e.movRR(tRCX, tRAX)
	e.arith(4, true, tRCX, 7)
	e.jcc(ccNE, "c_context_bad")
	e.load(tRCX, tR10, 24)
	e.regOp(0x39, true, tRAX, tRCX)
	e.jcc(ccB, "c_context_bad")
	e.arith(0, true, tRCX, kernelActorStackBytesV2)
	e.jcc(ccB, "c_context_bad") // carry: base+bytes overflows
	e.arith(5, true, tRCX, kernelActorFrameBytesV2)
	e.regOp(0x39, true, tRAX, tRCX)
	e.jcc(ccA, "c_context_bad")
	e.load(tRDX, tRAX, 40) // context_frame.resume_rip
	e.regOp(0x85, true, tRDX, tRDX)
	e.jcc(ccE, "c_context_bad")
	e.imm32(tRAX, KernelActorTurnResumeV2)
	e.emit(0xc3)
	e.label("c_context_bad")
	e.regOp(0x31, false, tRAX, tRAX)
	e.regOp(0x31, false, tRDX, tRDX)
	e.emit(0xc3)

	// c_complete recycles the CLAIMED ticket after an exact successor check.
	e.label("c_complete")
	e.load(tRAX, tR10, 8)
	e.cmpRegMem(tRAX, tRBP, clmToV2)
	e.jcc(ccNE, "fatal")
	e.cmpMem32Zero(tR10, 444)
	e.jcc(ccNE, "fatal")
	for offset := 64; offset < 160; offset += 8 {
		e.storeImm(true, tR11, offset, 0)
	}
	e.load(tRAX, tRBP, clmTicketGenV2)
	e.arith(0, true, tRAX, 1)
	e.shift(4, tRAX, 32)
	e.store(tR11, 168, tRAX)
	e.movRR(tRCX, tRAX)
	e.arith(1, true, tRCX, kernelTicketControlLowV2(runtimeabi.ActivationTicketDormantV1))
	emitKernelTicketControlV2(e, tRAX, clmTicketGenV2, runtimeabi.ActivationTicketClaimedV1)
	e.lockCmpxchg(true, tR11, 0, tRCX)
	e.jcc(ccNE, "fatal")
	e.movRR(tRAX, tRCX)
	e.shift(5, tRAX, 32)
	e.shift(4, tRAX, 32)
	e.orRegMem(tRAX, tRBP, clmSlotOneV2)
	e.store(tR10, 176, tRAX)
	e.emit(0xc3)
}

func emitKernelActorBaseCheckV2(e *kernelTurnEmitterV2, reg int, extent int32, refuse string) {
	e.regOp(0x85, true, reg, reg)
	e.jcc(ccE, refuse)
	e.movRR(tRAX, reg)
	e.arith(4, true, tRAX, 4095)
	e.jcc(ccNE, refuse)
	e.movRR(tRAX, reg)
	e.arith(0, true, tRAX, extent)
	e.jcc(ccB, refuse)
}

// emitKernelActorSlotIdentityV2 checks R10: live generation, ActorSlot equal
// to the saved slot plus one and a bound P68 program entry.
func emitKernelActorSlotIdentityV2(e *kernelTurnEmitterV2, slotOne int, refuse string) {
	e.cmpMemZero(tR10, 0)
	e.jcc(ccE, refuse)
	e.load32(tRAX, tR10, 204)
	e.cmpRegMem(tRAX, tRBP, slotOne)
	e.jcc(ccNE, refuse)
	e.load32(tRAX, tR10, 216)
	e.arith(7, false, tRAX, 0x1000)
	e.jcc(ccB, refuse)
	e.arith(7, false, tRAX, 0x1fff)
	e.jcc(ccA, refuse)
}

// emitKernelTicketIdentityV2 checks the R11 ticket fields that never change
// between DORMANT and CLAIMED.
func emitKernelTicketIdentityV2(e *kernelTurnEmitterV2, generation int, refuse string) {
	e.cmpMemZero(tR11, 8)
	e.jcc(ccNE, refuse)
	e.load(tRAX, tR11, 16)
	e.regOp(0x85, true, tRAX, tRAX)
	e.jcc(ccE, refuse)
	e.cmpRegMem(tRAX, tR10, 464)
	e.jcc(ccNE, refuse)
	e.load(tRAX, tR11, 24)
	e.cmpRegMem(tRAX, tR10, 0)
	e.jcc(ccNE, refuse)
	digest := runtimeabi.ActivationDescriptorDigestBytesV1()
	for word := 0; word < 4; word++ {
		e.imm64(tRAX, binary.LittleEndian.Uint64(digest[word*8:]))
		e.cmpRegMem(tRAX, tR11, 32+word*8)
		e.jcc(ccNE, refuse)
	}
	e.cmpMemZero(tR11, 160)
	e.jcc(ccNE, refuse)
	e.load(tRAX, tRBP, generation)
	e.shift(4, tRAX, 32)
	e.cmpRegMem(tRAX, tR11, 168)
	e.jcc(ccNE, refuse)
	e.cmpMemZero(tR11, 176)
	e.jcc(ccNE, refuse)
	e.cmpMemZero(tR11, 184)
	e.jcc(ccNE, refuse)
}

func kernelTicketControlLowV2(state runtimeabi.ActivationTicketStateV1) int32 {
	return int32(state)<<16 | int32(runtimeabi.TicketKindActivationV1)
}

func emitKernelTicketControlV2(
	e *kernelTurnEmitterV2, reg, generation int, state runtimeabi.ActivationTicketStateV1,
) {
	e.load(reg, tRBP, generation)
	e.shift(4, reg, 32)
	e.arith(1, true, reg, kernelTicketControlLowV2(state))
}

const (
	tRAX = 0
	tRCX = 1
	tRDX = 2
	tRSP = 4
	tRBP = 5
	tRSI = 6
	tRDI = 7
	tR8  = 8
	tR9  = 9
	tR10 = 10
	tR11 = 11

	ccB  = 0x82
	ccAE = 0x83
	ccE  = 0x84
	ccNE = 0x85
	ccA  = 0x87
)

type kernelTurnPatchV2 struct {
	offset int
	label  string
}

// kernelTurnEmitterV2 emits only private bytes with label-relative rel32
// branches. It creates no symbol, import, relocation or indirect branch.
type kernelTurnEmitterV2 struct {
	code    []byte
	labels  map[string]int
	patches []kernelTurnPatchV2
}

func (e *kernelTurnEmitterV2) emit(raw ...byte) { e.code = append(e.code, raw...) }

func (e *kernelTurnEmitterV2) u32(value uint32) {
	e.code = binary.LittleEndian.AppendUint32(e.code, value)
}

func (e *kernelTurnEmitterV2) align16() {
	for len(e.code)%16 != 0 {
		e.emit(0xcc)
	}
}

func (e *kernelTurnEmitterV2) rex(wide bool, reg, base int) {
	value := byte(0x40 | ((reg >> 3) << 2) | (base >> 3))
	if wide {
		value |= 8
	}
	if value != 0x40 {
		e.emit(value)
	}
}

// memory emits [prefix] [REX] opcode modrm(disp32) [SIB] disp32.
func (e *kernelTurnEmitterV2) memory(prefix byte, wide bool, opcode []byte, reg, base, disp int) {
	if prefix != 0 {
		e.emit(prefix)
	}
	e.rex(wide, reg, base)
	e.emit(opcode...)
	e.emit(byte(0x80 | (reg&7)<<3 | base&7))
	if base&7 == tRSP {
		e.emit(0x24)
	}
	e.u32(uint32(int32(disp)))
}

func (e *kernelTurnEmitterV2) load(dst, base, disp int) {
	e.memory(0, true, []byte{0x8b}, dst, base, disp)
}

func (e *kernelTurnEmitterV2) load32(dst, base, disp int) {
	e.memory(0, false, []byte{0x8b}, dst, base, disp)
}

func (e *kernelTurnEmitterV2) store(base, disp, src int) {
	e.memory(0, true, []byte{0x89}, src, base, disp)
}

func (e *kernelTurnEmitterV2) store32(base, disp, src int) {
	e.memory(0, false, []byte{0x89}, src, base, disp)
}

func (e *kernelTurnEmitterV2) cmpRegMem(reg, base, disp int) {
	e.memory(0, true, []byte{0x3b}, reg, base, disp)
}

func (e *kernelTurnEmitterV2) cmpReg32Mem(reg, base, disp int) {
	e.memory(0, false, []byte{0x3b}, reg, base, disp)
}

func (e *kernelTurnEmitterV2) orRegMem(reg, base, disp int) {
	e.memory(0, true, []byte{0x0b}, reg, base, disp)
}

func (e *kernelTurnEmitterV2) cmpMemZero(base, disp int) {
	e.memory(0, true, []byte{0x83}, 7, base, disp)
	e.emit(0)
}

func (e *kernelTurnEmitterV2) cmpMem32Zero(base, disp int) {
	e.memory(0, false, []byte{0x83}, 7, base, disp)
	e.emit(0)
}

func (e *kernelTurnEmitterV2) cmpMemImm(base, disp int, value int32) {
	e.memory(0, true, []byte{0x81}, 7, base, disp)
	e.u32(uint32(value))
}

func (e *kernelTurnEmitterV2) storeImm(wide bool, base, disp int, value int32) {
	e.memory(0, wide, []byte{0xc7}, 0, base, disp)
	e.u32(uint32(value))
}

func (e *kernelTurnEmitterV2) lockCmpxchg(wide bool, base, disp, src int) {
	e.memory(0xf0, wide, []byte{0x0f, 0xb1}, src, base, disp)
}

func (e *kernelTurnEmitterV2) lockInc(base, disp int) {
	e.memory(0xf0, true, []byte{0xff}, 0, base, disp)
}

// regOp emits a two-register ALU form with modrm reg=src and rm=dst.
func (e *kernelTurnEmitterV2) regOp(opcode byte, wide bool, dst, src int) {
	e.rex(wide, src, dst)
	e.emit(opcode, byte(0xc0|(src&7)<<3|dst&7))
}

func (e *kernelTurnEmitterV2) movRR(dst, src int) { e.regOp(0x89, true, dst, src) }

func (e *kernelTurnEmitterV2) mov32RR(dst, src int) { e.regOp(0x89, false, dst, src) }

func (e *kernelTurnEmitterV2) arith(group int, wide bool, reg int, value int32) {
	e.rex(wide, 0, reg)
	e.emit(0x81, byte(0xc0|group<<3|reg&7))
	e.u32(uint32(value))
}

// shift emits SHL (4) or SHR (5) by an immediate. Both set ZF from the result.
func (e *kernelTurnEmitterV2) shift(group, reg int, count byte) {
	e.rex(true, 0, reg)
	e.emit(0xc1, byte(0xc0|group<<3|reg&7), count)
}

func (e *kernelTurnEmitterV2) imul(dst, src int, value int32) {
	e.rex(true, dst, src)
	e.emit(0x69, byte(0xc0|(dst&7)<<3|src&7))
	e.u32(uint32(value))
}

func (e *kernelTurnEmitterV2) imm64(dst int, value uint64) {
	e.rex(true, 0, dst)
	e.emit(byte(0xb8 | dst&7))
	e.code = binary.LittleEndian.AppendUint64(e.code, value)
}

// imm32 zero-extends into the full register.
func (e *kernelTurnEmitterV2) imm32(dst int, value uint32) {
	e.rex(false, 0, dst)
	e.emit(byte(0xb8 | dst&7))
	e.u32(value)
}

func (e *kernelTurnEmitterV2) label(name string) {
	if e.labels == nil {
		e.labels = make(map[string]int)
	}
	if _, exists := e.labels[name]; exists {
		panic("duplicate private Kernel turn label: " + name)
	}
	e.labels[name] = len(e.code)
}

func (e *kernelTurnEmitterV2) branch(label string, opcode ...byte) {
	e.emit(opcode...)
	e.patches = append(e.patches, kernelTurnPatchV2{offset: len(e.code), label: label})
	e.u32(0)
}

func (e *kernelTurnEmitterV2) jcc(cc byte, label string) { e.branch(label, 0x0f, cc) }

func (e *kernelTurnEmitterV2) jmp(label string) { e.branch(label, 0xe9) }

func (e *kernelTurnEmitterV2) call(label string) { e.branch(label, 0xe8) }

func (e *kernelTurnEmitterV2) finish() ([]byte, error) {
	for _, patch := range e.patches {
		target, ok := e.labels[patch.label]
		if !ok {
			return nil, fmt.Errorf("Kernel Actor turn: missing label %q", patch.label)
		}
		delta := int64(target) - int64(patch.offset+4)
		if delta < math.MinInt32 || delta > math.MaxInt32 {
			return nil, fmt.Errorf("Kernel Actor turn: rel32 exceeds signed range")
		}
		binary.LittleEndian.PutUint32(e.code[patch.offset:], uint32(int32(delta)))
	}
	return append([]byte(nil), e.code...), nil
}
