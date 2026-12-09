package execkernel

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// Actor MailboxV2 native sequence-ring operations (V1-065).
//
// This Code is unselected. No object, linker, startup or provider path
// selects it. It mirrors the Go model of actorsrt MailboxV2: the 256-cell
// user and 512-cell system sequence ring, the full-word reservation CAS
// over closed|producers|messages|byte units, the process byte budget word,
// the exact enqueue-position CAS that refuses p > UINT64_MAX-capacity and
// closes the ring before any cell write, publication with release order
// (node, then sequence p+1), single-consumer receive that frees the cell
// with sequence p+capacity before it releases credits, close, and one
// closed-drain step with generation retirement before wrap.
//
// Every entry is a SysV function that returns RAX = status, RDX = value:
//
//   - REFUSED (0): a precondition failed before any store; RDX = 0.
//   - DONE (1): the operation applied; RDX = the documented value.
//   - CLOSED, FULL, BUDGET, EXHAUSTED, EMPTY, BUSY, CORRUPT (2..8):
//     RDX = 0. BUDGET has rolled its reservation back. EXHAUSTED from
//     POSITION has closed the ring. BUSY is a spin point of the Go model
//     (a lapped cell or live producers during drain) and writes nothing.
//   - FINISHED (9): the drain completed; RDX = the new ring generation.
//
// Entry arguments (RSI is always the 64-byte environment block):
//
//	INIT(RDI ring, RSI env, RDX cells)          RDX = 1
//	RESERVE(RDI ring, RSI env, RDX node)        RDX = process bytes in use
//	ABORT(RDI ring, RSI env, RDX node)          RDX = process bytes in use
//	POSITION(RDI ring, RSI env)                 RDX = reserved position
//	PUBLISH(RDI ring, RSI env, RDX node, RCX position, R8 terminal)
//	                                            RDX = notify decision
//	RECEIVE(RDI ring, RSI env)                  RDX = received node
//	CLOSE(RDI ring, RSI env)                    RDX = closed word
//	DRAIN_STEP(RDI ring, RSI env)               RDX = node or generation
//
// Only PUBLISH uses the stack: it saves RBX, R12 and R13 and calls the
// notify decision at env+40 with RDI = env, RSI = terminal, RDX = ring.
// That callback stands in for the ActorSlot waiter decision, which stays
// deferred, as do park/wake, receive timeout, the scheduler ticket and
// runtime-object integration. RECEIVE and DRAIN_STEP require one consumer.
const (
	ActorMailboxNativeRefusedV2   = 0
	ActorMailboxNativeDoneV2      = 1
	ActorMailboxNativeClosedV2    = 2
	ActorMailboxNativeFullV2      = 3
	ActorMailboxNativeBudgetV2    = 4
	ActorMailboxNativeExhaustedV2 = 5
	ActorMailboxNativeEmptyV2     = 6
	ActorMailboxNativeBusyV2      = 7
	ActorMailboxNativeCorruptV2   = 8
	ActorMailboxNativeFinishedV2  = 9

	ActorMailboxNativeRingBytesV2       = 64
	ActorMailboxNativeCellBytesV2       = 16
	ActorMailboxNativeNodeBytesV2       = 128
	ActorMailboxNativeEnvBytesV2        = 64
	ActorMailboxNativeUserCellsV2       = 256
	ActorMailboxNativeSystemCellsV2     = 512
	ActorMailboxNativeByteCapacityMaxV2 = 262_144
	ActorMailboxNativeMessageBytesMaxV2 = 65_536
	ActorMailboxNativeUserBudgetV2      = 268_435_456
	ActorMailboxNativeSystemBudgetV2    = 16_777_216

	// Environment block offsets. Kind is 1 (user) or 2 (system); the
	// budget limit must equal the kind's process limit; 48 and 56 are zero.
	ActorMailboxNativeEnvKindV2         = 0
	ActorMailboxNativeEnvByteCapacityV2 = 8
	ActorMailboxNativeEnvGenerationV2   = 16
	ActorMailboxNativeEnvBudgetWordV2   = 24
	ActorMailboxNativeEnvBudgetLimitV2  = 32
	ActorMailboxNativeEnvNotifyV2       = 40

	// ActorMailboxNativeCodeSHA256V2 pins the closed constructor output.
	ActorMailboxNativeCodeSHA256V2 = "534426daf0b868a7e9f9edd8dd516b98" +
		"41fb183e0b6752b59022bfec1298ebb3"
)

// Ring header geometry. The actorsrt differential test proves these equal
// MailboxRingLayoutV2 and MailboxMessageNodeLayoutV2.
const (
	amnEnqueueV2     = 0
	amnDequeueV2     = 8
	amnReservationV2 = 16
	amnReserved0V2   = 24
	amnCapacityV2    = 32
	amnMaskV2        = 36
	amnCellsV2       = 40
	amnGenerationV2  = 48
	amnReserved1V2   = 56

	amnNodeHeadV2      = 0x0000_0080_0000_0001 // ABI 1, 128 struct bytes
	amnNodeTypeV2      = 8
	amnNodeBytesV2     = 40
	amnNodeUnitsV2     = 44
	amnNodeFlagsV2     = 48
	amnNodeZeroV2      = 52
	amnNodeSenderV2    = 56
	amnNodeSenderGenV2 = 64
	amnNodeDestV2      = 72
	amnNodeOwnerV2     = 80
	amnNodePayloadV2   = 112
	amnNodeAllocV2     = 120

	amnProducerOneV2  = 2
	amnMessageOneV2   = 256
	amnProducerMaskV2 = 0xfe
	amnMessageMaskV2  = 0x3ff00
	amnUnitsShiftV2   = 18
)

// ActorMailboxNativeCodeV2 is position-independent Code with label-relative
// rel32 branches and one indirect call (PUBLISH's notify decision). It has
// no symbol, import, relocation or system call.
type ActorMailboxNativeCodeV2 struct {
	Code            []byte
	InitOffset      uint32
	ReserveOffset   uint32
	AbortOffset     uint32
	PositionOffset  uint32
	PublishOffset   uint32
	ReceiveOffset   uint32
	CloseOffset     uint32
	DrainStepOffset uint32
}

// BuildActorMailboxNativeCodeV2 is the closed constructor.
func BuildActorMailboxNativeCodeV2() (ActorMailboxNativeCodeV2, error) {
	if amnReserved1V2+8 != ActorMailboxNativeRingBytesV2 ||
		amnNodeAllocV2+8 != ActorMailboxNativeNodeBytesV2 ||
		ActorMailboxNativeSystemCellsV2 != 2*ActorMailboxNativeUserCellsV2 {
		return ActorMailboxNativeCodeV2{}, fmt.Errorf("Actor mailbox native: geometry changed")
	}
	e := &kernelTurnEmitterV2{}
	result := ActorMailboxNativeCodeV2{}
	entry := func(offset *uint32, emit func(*kernelTurnEmitterV2)) {
		e.align16()
		*offset = uint32(len(e.code))
		emit(e)
	}
	entry(&result.InitOffset, emitActorMailboxInitV2)
	entry(&result.ReserveOffset, emitActorMailboxReserveV2)
	entry(&result.AbortOffset, emitActorMailboxAbortV2)
	entry(&result.PositionOffset, emitActorMailboxPositionV2)
	entry(&result.PublishOffset, emitActorMailboxPublishV2)
	entry(&result.ReceiveOffset, emitActorMailboxReceiveV2)
	entry(&result.CloseOffset, emitActorMailboxCloseV2)
	entry(&result.DrainStepOffset, emitActorMailboxDrainStepV2)
	e.align16()
	e.label("amn.refuse")
	asnXor32(e, tRAX)
	asnXor32(e, tRDX)
	asnRet(e)
	tails := []struct {
		label  string
		status uint32
	}{
		{"amn.closed", ActorMailboxNativeClosedV2},
		{"amn.full", ActorMailboxNativeFullV2},
		{"amn.budget", ActorMailboxNativeBudgetV2},
		{"amn.exhausted", ActorMailboxNativeExhaustedV2},
		{"amn.empty", ActorMailboxNativeEmptyV2},
		{"amn.busy", ActorMailboxNativeBusyV2},
		{"amn.corrupt", ActorMailboxNativeCorruptV2},
	}
	for _, tail := range tails {
		e.label(tail.label)
		e.imm32(tRAX, tail.status)
		asnXor32(e, tRDX)
		asnRet(e)
	}
	code, err := e.finish()
	if err != nil {
		return ActorMailboxNativeCodeV2{}, err
	}
	result.Code = code
	return result, nil
}

// ValidateActorMailboxNativeCodeV2 compares every byte and offset with the
// closed constructor and the pinned digest. Selection stays refused.
func ValidateActorMailboxNativeCodeV2(candidate ActorMailboxNativeCodeV2) error {
	want, err := BuildActorMailboxNativeCodeV2()
	if err != nil {
		return err
	}
	sum := sha256.Sum256(want.Code)
	if hex.EncodeToString(sum[:]) != ActorMailboxNativeCodeSHA256V2 {
		return fmt.Errorf("Actor mailbox native Code digest differs from the pinned digest")
	}
	if !bytes.Equal(candidate.Code, want.Code) ||
		candidate.InitOffset != want.InitOffset ||
		candidate.ReserveOffset != want.ReserveOffset ||
		candidate.AbortOffset != want.AbortOffset ||
		candidate.PositionOffset != want.PositionOffset ||
		candidate.PublishOffset != want.PublishOffset ||
		candidate.ReceiveOffset != want.ReceiveOffset ||
		candidate.CloseOffset != want.CloseOffset ||
		candidate.DrainStepOffset != want.DrainStepOffset {
		return fmt.Errorf("Actor mailbox native Code differs from the closed constructor")
	}
	return nil
}

func amnAdd(e *kernelTurnEmitterV2, dst, src int) { e.regOp(0x01, true, dst, src) }

func amnSub(e *kernelTurnEmitterV2, dst, src int) { e.regOp(0x29, true, dst, src) }

// amnTestImm emits test reg, imm32 (sign-extended).
func amnTestImm(e *kernelTurnEmitterV2, reg int, value int32) {
	e.rex(true, 0, reg)
	e.emit(0xf7, byte(0xc0|reg&7))
	e.u32(uint32(value))
}

// amnDone returns DONE with RDX = reg.
func amnDone(e *kernelTurnEmitterV2, reg int) {
	if reg != tRDX {
		e.movRR(tRDX, reg)
	}
	e.imm32(tRAX, ActorMailboxNativeDoneV2)
	asnRet(e)
}

// amnEnvCheckV2 refuses an invalid environment block and leaves the ring
// capacity in R10. It clobbers RAX.
func amnEnvCheckV2(e *kernelTurnEmitterV2, prefix string) {
	asnTest(e, tRSI)
	e.jcc(ccE, "amn.refuse")
	e.movRR(tRAX, tRSI)
	e.arith(4, true, tRAX, 15)
	e.jcc(ccNE, "amn.refuse")
	e.movRR(tRAX, tRSI)
	e.arith(0, true, tRAX, ActorMailboxNativeEnvBytesV2)
	e.jcc(ccB, "amn.refuse")
	e.cmpMemZero(tRSI, 48)
	e.jcc(ccNE, "amn.refuse")
	e.cmpMemZero(tRSI, 56)
	e.jcc(ccNE, "amn.refuse")
	e.cmpMemZero(tRSI, ActorMailboxNativeEnvGenerationV2)
	e.jcc(ccE, "amn.refuse")
	e.cmpMemZero(tRSI, ActorMailboxNativeEnvNotifyV2)
	e.jcc(ccE, "amn.refuse")
	e.load(tRAX, tRSI, ActorMailboxNativeEnvByteCapacityV2)
	asnTest(e, tRAX)
	e.jcc(ccE, "amn.refuse")
	e.arith(7, true, tRAX, ActorMailboxNativeByteCapacityMaxV2)
	e.jcc(ccA, "amn.refuse")
	e.load(tRAX, tRSI, ActorMailboxNativeEnvBudgetWordV2)
	asnTest(e, tRAX)
	e.jcc(ccE, "amn.refuse")
	e.movRR(tR10, tRAX)
	e.arith(4, true, tR10, 7)
	e.jcc(ccNE, "amn.refuse")
	e.arith(0, true, tRAX, 8)
	e.jcc(ccB, "amn.refuse")
	e.load(tRAX, tRSI, ActorMailboxNativeEnvKindV2)
	e.arith(7, true, tRAX, 1)
	e.jcc(ccE, prefix+".user")
	e.arith(7, true, tRAX, 2)
	e.jcc(ccNE, "amn.refuse")
	e.imm32(tR10, ActorMailboxNativeSystemCellsV2)
	e.cmpMemImm(tRSI, ActorMailboxNativeEnvBudgetLimitV2, ActorMailboxNativeSystemBudgetV2)
	e.jcc(ccNE, "amn.refuse")
	e.jmp(prefix + ".env")
	e.label(prefix + ".user")
	e.imm32(tR10, ActorMailboxNativeUserCellsV2)
	e.cmpMemImm(tRSI, ActorMailboxNativeEnvBudgetLimitV2, ActorMailboxNativeUserBudgetV2)
	e.jcc(ccNE, "amn.refuse")
	e.label(prefix + ".env")
}

// amnHeaderCheckV2 refuses a ring whose base, capacity, mask, reserved
// words or cells extent differ from the environment. It leaves the cells
// base in R11 and clobbers RAX.
func amnHeaderCheckV2(e *kernelTurnEmitterV2) {
	asnTest(e, tRDI)
	e.jcc(ccE, "amn.refuse")
	e.movRR(tRAX, tRDI)
	e.arith(4, true, tRAX, 63)
	e.jcc(ccNE, "amn.refuse")
	e.movRR(tRAX, tRDI)
	e.arith(0, true, tRAX, ActorMailboxNativeRingBytesV2)
	e.jcc(ccB, "amn.refuse")
	e.cmpMemZero(tRDI, amnReserved0V2)
	e.jcc(ccNE, "amn.refuse")
	e.cmpMemZero(tRDI, amnReserved1V2)
	e.jcc(ccNE, "amn.refuse")
	e.cmpReg32Mem(tR10, tRDI, amnCapacityV2)
	e.jcc(ccNE, "amn.refuse")
	e.movRR(tRAX, tR10)
	e.arith(5, true, tRAX, 1)
	e.cmpReg32Mem(tRAX, tRDI, amnMaskV2)
	e.jcc(ccNE, "amn.refuse")
	e.load(tR11, tRDI, amnCellsV2)
	asnTest(e, tR11)
	e.jcc(ccE, "amn.refuse")
	e.movRR(tRAX, tR11)
	e.arith(4, true, tRAX, 15)
	e.jcc(ccNE, "amn.refuse")
	e.movRR(tRAX, tR10)
	e.shift(4, tRAX, 4)
	amnAdd(e, tRAX, tR11)
	e.jcc(ccB, "amn.refuse")
}

// amnNodeCheckV2 jumps to fail unless the 128-byte node at reg node is the
// validMessageNodeV2 shape for the environment kind and destination. The
// payload pointer is opaque: only its zero-ness is checked against the
// payload length. It clobbers t1 and t2.
func amnNodeCheckV2(e *kernelTurnEmitterV2, prefix, fail string, node, t1, t2 int) {
	asnTest(e, node)
	e.jcc(ccE, fail)
	e.movRR(t1, node)
	e.arith(4, true, t1, 15)
	e.jcc(ccNE, fail)
	e.movRR(t1, node)
	e.arith(0, true, t1, ActorMailboxNativeNodeBytesV2)
	e.jcc(ccB, fail)
	e.imm64(t2, amnNodeHeadV2)
	e.cmpRegMem(t2, node, 0)
	e.jcc(ccNE, fail)
	e.cmpMem32Zero(node, amnNodeZeroV2)
	e.jcc(ccNE, fail)
	for _, digest := range []int{amnNodeTypeV2, amnNodeOwnerV2} {
		e.load(t1, node, digest)
		for word := 8; word < 32; word += 8 {
			e.orRegMem(t1, node, digest+word)
		}
		e.jcc(ccE, fail)
	}
	e.load32(t1, node, amnNodeBytesV2)
	e.arith(7, true, t1, ActorMailboxNativeMessageBytesMaxV2)
	e.jcc(ccA, fail)
	e.movRR(t2, t1)
	e.arith(0, true, t2, 15)
	e.shift(5, t2, 4)
	e.cmpReg32Mem(t2, node, amnNodeUnitsV2)
	e.jcc(ccNE, fail)
	e.movRR(t2, t1)
	e.arith(0, true, t2, 15)
	e.arith(4, true, t2, -16)
	e.arith(0, true, t2, ActorMailboxNativeNodeBytesV2+16)
	e.cmpRegMem(t2, node, amnNodeAllocV2)
	e.jcc(ccNE, fail)
	pairs := []struct{ test, other int }{
		{amnNodeBytesV2, amnNodePayloadV2},
		{amnNodeSenderV2, amnNodeSenderGenV2},
	}
	for index, pair := range pairs {
		zero := fmt.Sprintf("%s.zero%d", prefix, index)
		next := fmt.Sprintf("%s.pair%d", prefix, index)
		if pair.test == amnNodeBytesV2 {
			asnTest(e, t1)
		} else {
			e.cmpMemZero(node, pair.test)
		}
		e.jcc(ccE, zero)
		e.cmpMemZero(node, pair.other)
		e.jcc(ccE, fail)
		e.jmp(next)
		e.label(zero)
		e.cmpMemZero(node, pair.other)
		e.jcc(ccNE, fail)
		e.label(next)
	}
	e.load(t1, node, amnNodeDestV2)
	e.cmpRegMem(t1, tRSI, ActorMailboxNativeEnvGenerationV2)
	e.jcc(ccNE, fail)
	e.load32(t1, node, amnNodeFlagsV2)
	e.movRR(t2, t1)
	e.arith(4, true, t2, -16)
	e.jcc(ccNE, fail)
	e.movRR(t2, t1)
	e.arith(4, true, t2, 3)
	e.arith(7, true, t2, 1)
	e.jcc(ccE, prefix+".mode")
	e.arith(7, true, t2, 2)
	e.jcc(ccNE, fail)
	e.label(prefix + ".mode")
	e.movRR(t2, t1)
	e.arith(4, true, t2, 9)
	e.arith(7, true, t2, 8)
	e.jcc(ccE, fail)
	e.movRR(t2, t1)
	e.arith(4, true, t2, 4)
	e.shift(5, t2, 2)
	e.arith(0, true, t2, 1)
	e.cmpRegMem(t2, tRSI, ActorMailboxNativeEnvKindV2)
	e.jcc(ccNE, fail)
}

func emitActorMailboxInitV2(e *kernelTurnEmitterV2) {
	amnEnvCheckV2(e, "init")
	asnTest(e, tRDI)
	e.jcc(ccE, "amn.refuse")
	e.movRR(tRAX, tRDI)
	e.arith(4, true, tRAX, 63)
	e.jcc(ccNE, "amn.refuse")
	e.movRR(tRAX, tRDI)
	e.arith(0, true, tRAX, ActorMailboxNativeRingBytesV2)
	e.jcc(ccB, "amn.refuse")
	e.load(tRAX, tRDI, 0)
	for disp := 8; disp < ActorMailboxNativeRingBytesV2; disp += 8 {
		e.orRegMem(tRAX, tRDI, disp)
	}
	e.jcc(ccNE, "amn.refuse")
	asnTest(e, tRDX)
	e.jcc(ccE, "amn.refuse")
	e.movRR(tRAX, tRDX)
	e.arith(4, true, tRAX, 15)
	e.jcc(ccNE, "amn.refuse")
	e.movRR(tR11, tR10)
	e.shift(4, tR11, 4)
	amnAdd(e, tR11, tRDX)
	e.jcc(ccB, "amn.refuse")
	e.movRR(tRAX, tRDI)
	e.arith(0, true, tRAX, ActorMailboxNativeRingBytesV2)
	asnCmp(e, tRDX, tRAX)
	e.jcc(ccAE, "init.apart")
	asnCmp(e, tRDI, tR11)
	e.jcc(ccB, "amn.refuse")
	e.label("init.apart")
	asnXor32(e, tRCX)
	e.label("init.cell")
	e.movRR(tR8, tRCX)
	e.shift(4, tR8, 4)
	amnAdd(e, tR8, tRDX)
	e.store(tR8, 0, tRCX)
	e.storeImm(true, tR8, 8, 0)
	e.arith(0, true, tRCX, 1)
	asnCmp(e, tRCX, tR10)
	e.jcc(ccB, "init.cell")
	e.store32(tRDI, amnCapacityV2, tR10)
	e.movRR(tRAX, tR10)
	e.arith(5, true, tRAX, 1)
	e.store32(tRDI, amnMaskV2, tRAX)
	e.store(tRDI, amnCellsV2, tRDX)
	e.storeImm(true, tRDI, amnGenerationV2, 1)
	e.imm32(tRDX, 1)
	amnDone(e, tRDX)
}

// RESERVE: R8 = units, R9 = allocation bytes.
func emitActorMailboxReserveV2(e *kernelTurnEmitterV2) {
	amnEnvCheckV2(e, "res")
	amnHeaderCheckV2(e)
	amnNodeCheckV2(e, "res.node", "amn.refuse", tRDX, tRAX, tRCX)
	e.load32(tR8, tRDX, amnNodeUnitsV2)
	e.load(tR9, tRDX, amnNodeAllocV2)
	e.label("res.retry")
	e.load(tRAX, tRDI, amnReservationV2)
	amnTestImm(e, tRAX, 1)
	e.jcc(ccNE, "amn.closed")
	e.movRR(tRCX, tRAX)
	e.shift(5, tRCX, 1)
	e.arith(4, true, tRCX, 127)
	e.arith(7, true, tRCX, 64)
	e.jcc(ccAE, "amn.full")
	e.movRR(tRCX, tRAX)
	e.shift(5, tRCX, 8)
	e.arith(4, true, tRCX, 1023)
	asnCmp(e, tRCX, tR10)
	e.jcc(ccAE, "amn.full")
	e.load(tRCX, tRSI, ActorMailboxNativeEnvByteCapacityV2)
	e.shift(5, tRCX, 4)
	e.movRR(tRDX, tRAX)
	e.shift(5, tRDX, amnUnitsShiftV2)
	asnCmp(e, tRDX, tRCX)
	e.jcc(ccA, "amn.full")
	amnSub(e, tRCX, tRDX)
	asnCmp(e, tR8, tRCX)
	e.jcc(ccA, "amn.full")
	e.movRR(tRCX, tR8)
	e.shift(4, tRCX, amnUnitsShiftV2)
	amnAdd(e, tRCX, tRAX)
	e.arith(0, true, tRCX, amnProducerOneV2+amnMessageOneV2)
	e.lockCmpxchg(true, tRDI, amnReservationV2, tRCX)
	e.jcc(ccNE, "res.retry")
	e.load(tRDX, tRSI, ActorMailboxNativeEnvBudgetWordV2)
	e.load(tR11, tRSI, ActorMailboxNativeEnvBudgetLimitV2)
	e.label("res.budget")
	e.load(tRAX, tRDX, 0)
	asnCmp(e, tRAX, tR11)
	e.jcc(ccA, "res.rollback")
	e.movRR(tRCX, tR11)
	amnSub(e, tRCX, tRAX)
	asnCmp(e, tR9, tRCX)
	e.jcc(ccA, "res.rollback")
	e.movRR(tRCX, tRAX)
	amnAdd(e, tRCX, tR9)
	e.lockCmpxchg(true, tRDX, 0, tRCX)
	e.jcc(ccNE, "res.budget")
	amnDone(e, tRCX)
	e.label("res.rollback")
	e.movRR(tR9, tR8)
	e.shift(4, tR9, amnUnitsShiftV2)
	e.arith(0, true, tR9, amnProducerOneV2+amnMessageOneV2)
	e.label("res.release")
	e.load(tRAX, tRDI, amnReservationV2)
	e.movRR(tRCX, tRAX)
	amnSub(e, tRCX, tR9)
	e.lockCmpxchg(true, tRDI, amnReservationV2, tRCX)
	e.jcc(ccNE, "res.release")
	e.jmp("amn.budget")
}

// ABORT releases one producer, one message and the node units, then the
// node allocation bytes. Underflow is CORRUPT and the budget word and the
// reservation word are both proven before the first CAS.
func emitActorMailboxAbortV2(e *kernelTurnEmitterV2) {
	amnEnvCheckV2(e, "abort")
	amnHeaderCheckV2(e)
	amnNodeCheckV2(e, "abort.node", "amn.refuse", tRDX, tRAX, tRCX)
	e.load32(tR8, tRDX, amnNodeUnitsV2)
	e.load(tR9, tRDX, amnNodeAllocV2)
	e.load(tR11, tRSI, ActorMailboxNativeEnvBudgetWordV2)
	e.cmpRegMem(tR9, tR11, 0)
	e.jcc(ccA, "amn.corrupt")
	e.movRR(tRDX, tR8)
	e.shift(4, tRDX, amnUnitsShiftV2)
	e.arith(0, true, tRDX, amnProducerOneV2+amnMessageOneV2)
	e.label("abort.retry")
	e.load(tRAX, tRDI, amnReservationV2)
	amnTestImm(e, tRAX, amnProducerMaskV2)
	e.jcc(ccE, "amn.corrupt")
	amnTestImm(e, tRAX, amnMessageMaskV2)
	e.jcc(ccE, "amn.corrupt")
	e.movRR(tRCX, tRAX)
	e.shift(5, tRCX, amnUnitsShiftV2)
	asnCmp(e, tRCX, tR8)
	e.jcc(ccB, "amn.corrupt")
	e.movRR(tRCX, tRAX)
	amnSub(e, tRCX, tRDX)
	e.lockCmpxchg(true, tRDI, amnReservationV2, tRCX)
	e.jcc(ccNE, "abort.retry")
	e.label("abort.budget")
	e.load(tRAX, tR11, 0)
	asnCmp(e, tRAX, tR9)
	e.jcc(ccB, "amn.corrupt")
	e.movRR(tRCX, tRAX)
	amnSub(e, tRCX, tR9)
	e.lockCmpxchg(true, tR11, 0, tRCX)
	e.jcc(ccNE, "abort.budget")
	amnDone(e, tRCX)
}

// amnCloseLoopV2 sets the closed bit and leaves the closed word in RCX.
func amnCloseLoopV2(e *kernelTurnEmitterV2, prefix string) {
	e.label(prefix + ".close")
	e.load(tRAX, tRDI, amnReservationV2)
	e.movRR(tRCX, tRAX)
	amnTestImm(e, tRAX, 1)
	e.jcc(ccNE, prefix+".closed")
	e.arith(1, true, tRCX, 1)
	e.lockCmpxchg(true, tRDI, amnReservationV2, tRCX)
	e.jcc(ccNE, prefix+".close")
	e.label(prefix + ".closed")
}

func emitActorMailboxPositionV2(e *kernelTurnEmitterV2) {
	amnEnvCheckV2(e, "pos")
	amnHeaderCheckV2(e)
	e.movRR(tR9, tR10)
	e.arith(5, true, tR9, 1)
	e.label("pos.retry")
	e.load(tRAX, tRDI, amnEnqueueV2)
	e.movRR(tRCX, tRAX)
	amnAdd(e, tRCX, tR10)
	e.jcc(ccB, "pos.exhausted")
	e.movRR(tRCX, tRAX)
	asnAnd(e, tRCX, tR9)
	e.shift(4, tRCX, 4)
	amnAdd(e, tRCX, tR11)
	e.load(tRDX, tRCX, 0)
	e.cmpRegMem(tRAX, tRDI, amnEnqueueV2)
	e.jcc(ccNE, "pos.retry")
	asnCmp(e, tRDX, tRAX)
	e.jcc(ccB, "amn.busy")
	e.jcc(ccA, "amn.corrupt")
	e.movRR(tR8, tRAX)
	e.arith(0, true, tR8, 1)
	e.lockCmpxchg(true, tRDI, amnEnqueueV2, tR8)
	e.jcc(ccNE, "pos.retry")
	amnDone(e, tRAX)
	e.label("pos.exhausted")
	amnCloseLoopV2(e, "pos")
	e.jmp("amn.exhausted")
}

func emitActorMailboxPublishV2(e *kernelTurnEmitterV2) {
	amnEnvCheckV2(e, "pub")
	amnHeaderCheckV2(e)
	e.arith(7, true, tR8, 1)
	e.jcc(ccA, "amn.refuse")
	asnTest(e, tR8)
	e.jcc(ccE, "pub.kind")
	e.cmpMemImm(tRSI, ActorMailboxNativeEnvKindV2, 1)
	e.jcc(ccE, "amn.refuse")
	e.label("pub.kind")
	amnNodeCheckV2(e, "pub.node", "amn.refuse", tRDX, tRAX, tR9)
	e.cmpRegMem(tRCX, tRDI, amnEnqueueV2)
	e.jcc(ccAE, "amn.refuse")
	e.movRR(tR9, tR10)
	e.arith(5, true, tR9, 1)
	asnAnd(e, tR9, tRCX)
	e.shift(4, tR9, 4)
	amnAdd(e, tR9, tR11)
	e.cmpRegMem(tRCX, tR9, 0)
	e.jcc(ccNE, "amn.refuse")
	e.cmpMemZero(tR9, 8)
	e.jcc(ccNE, "amn.refuse")
	e.load(tRAX, tRDI, amnReservationV2)
	amnTestImm(e, tRAX, amnProducerMaskV2)
	e.jcc(ccE, "amn.refuse")
	amnTestImm(e, tRAX, amnMessageMaskV2)
	e.jcc(ccE, "amn.refuse")
	e.store(tR9, 8, tRDX)
	e.movRR(tRAX, tRCX)
	e.arith(0, true, tRAX, 1)
	e.store(tR9, 0, tRAX)
	e.emit(0x53, 0x41, 0x54, 0x41, 0x55) // push rbx; push r12; push r13
	e.movRR(3, tRDI)
	e.movRR(tRDI, tRSI)
	e.movRR(tRSI, tR8)
	e.movRR(tRDX, 3)
	e.memory(0, false, []byte{0xff}, 2, tRDI, ActorMailboxNativeEnvNotifyV2)
	e.movRR(12, tRAX)
	e.label("pub.release")
	e.load(tRAX, 3, amnReservationV2)
	amnTestImm(e, tRAX, amnProducerMaskV2)
	e.jcc(ccE, "pub.corrupt")
	e.movRR(tRCX, tRAX)
	e.arith(5, true, tRCX, amnProducerOneV2)
	e.lockCmpxchg(true, 3, amnReservationV2, tRCX)
	e.jcc(ccNE, "pub.release")
	e.movRR(tRDX, 12)
	e.emit(0x41, 0x5d, 0x41, 0x5c, 0x5b) // pop r13; pop r12; pop rbx
	amnDone(e, tRDX)
	e.label("pub.corrupt")
	e.emit(0x41, 0x5d, 0x41, 0x5c, 0x5b)
	e.jmp("amn.corrupt")
}

// amnReceiveBodyV2 is the single-consumer receive after the env and header
// checks: R10 = capacity, R11 = cells. A published node that fails the node
// check or would underflow a credit is CORRUPT before any store.
func amnReceiveBodyV2(e *kernelTurnEmitterV2, prefix, empty string) {
	e.load(tRAX, tRDI, amnDequeueV2)
	e.movRR(tRCX, tR10)
	e.arith(5, true, tRCX, 1)
	asnAnd(e, tRCX, tRAX)
	e.shift(4, tRCX, 4)
	amnAdd(e, tRCX, tR11)
	e.movRR(tRDX, tRAX)
	e.arith(0, true, tRDX, 1)
	e.cmpRegMem(tRDX, tRCX, 0)
	e.jcc(ccNE, empty)
	e.movRR(tRDX, tRAX)
	amnAdd(e, tRDX, tR10)
	e.jcc(ccB, "amn.corrupt")
	e.load(tR8, tRCX, 8)
	amnNodeCheckV2(e, prefix+".node", "amn.corrupt", tR8, tRDX, tR9)
	e.load32(tR9, tR8, amnNodeUnitsV2)
	e.load(tRDX, tR8, amnNodeAllocV2)
	amnAdd(e, tR10, tRAX)
	e.load(tR11, tRDI, amnReservationV2)
	amnTestImm(e, tR11, amnMessageMaskV2)
	e.jcc(ccE, "amn.corrupt")
	e.shift(5, tR11, amnUnitsShiftV2)
	asnCmp(e, tR11, tR9)
	e.jcc(ccB, "amn.corrupt")
	e.load(tR11, tRSI, ActorMailboxNativeEnvBudgetWordV2)
	e.cmpRegMem(tRDX, tR11, 0)
	e.jcc(ccA, "amn.corrupt")
	e.storeImm(true, tRCX, 8, 0)
	e.store(tRCX, 0, tR10)
	e.arith(0, true, tRAX, 1)
	e.store(tRDI, amnDequeueV2, tRAX)
	e.movRR(tRCX, tR9)
	e.shift(4, tRCX, amnUnitsShiftV2)
	e.arith(0, true, tRCX, amnMessageOneV2)
	e.label(prefix + ".release")
	e.load(tRAX, tRDI, amnReservationV2)
	amnTestImm(e, tRAX, amnMessageMaskV2)
	e.jcc(ccE, "amn.corrupt")
	e.movRR(tR10, tRAX)
	e.shift(5, tR10, amnUnitsShiftV2)
	asnCmp(e, tR10, tR9)
	e.jcc(ccB, "amn.corrupt")
	e.movRR(tR10, tRAX)
	amnSub(e, tR10, tRCX)
	e.lockCmpxchg(true, tRDI, amnReservationV2, tR10)
	e.jcc(ccNE, prefix+".release")
	e.label(prefix + ".budget")
	e.load(tRAX, tR11, 0)
	asnCmp(e, tRAX, tRDX)
	e.jcc(ccB, "amn.corrupt")
	e.movRR(tR10, tRAX)
	amnSub(e, tR10, tRDX)
	e.lockCmpxchg(true, tR11, 0, tR10)
	e.jcc(ccNE, prefix+".budget")
	amnDone(e, tR8)
}

func emitActorMailboxReceiveV2(e *kernelTurnEmitterV2) {
	amnEnvCheckV2(e, "recv")
	amnHeaderCheckV2(e)
	amnReceiveBodyV2(e, "recv", "amn.empty")
}

func emitActorMailboxCloseV2(e *kernelTurnEmitterV2) {
	amnEnvCheckV2(e, "close")
	amnHeaderCheckV2(e)
	amnCloseLoopV2(e, "close")
	amnDone(e, tRCX)
}

// DRAIN_STEP is one turn of DrainClosedV2: REFUSED while open, BUSY while a
// producer holds a reservation, DONE with one received node, and on an
// empty ring CORRUPT, EXHAUSTED (generation would wrap) or FINISHED.
func emitActorMailboxDrainStepV2(e *kernelTurnEmitterV2) {
	amnEnvCheckV2(e, "drain")
	amnHeaderCheckV2(e)
	e.load(tRAX, tRDI, amnReservationV2)
	amnTestImm(e, tRAX, 1)
	e.jcc(ccE, "amn.refuse")
	amnTestImm(e, tRAX, amnProducerMaskV2)
	e.jcc(ccNE, "amn.busy")
	amnReceiveBodyV2(e, "drain", "drain.empty")
	e.label("drain.empty")
	e.load(tRAX, tRDI, amnReservationV2)
	e.shift(5, tRAX, 8)
	e.jcc(ccNE, "amn.corrupt")
	e.load(tRAX, tRDI, amnEnqueueV2)
	e.cmpRegMem(tRAX, tRDI, amnDequeueV2)
	e.jcc(ccNE, "amn.corrupt")
	e.load(tRAX, tRDI, amnGenerationV2)
	e.arith(0, true, tRAX, 1)
	e.jcc(ccE, "amn.exhausted")
	e.store(tRDI, amnGenerationV2, tRAX)
	e.movRR(tRDX, tRAX)
	e.imm32(tRAX, ActorMailboxNativeFinishedV2)
	asnRet(e)
}
