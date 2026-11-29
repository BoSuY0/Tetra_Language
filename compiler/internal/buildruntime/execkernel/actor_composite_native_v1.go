package execkernel

import (
	"bytes"
	"fmt"
)

// Routes returned in EAX by the native composite components. REFUSED changed
// no row byte. CORRUPT means the operation wrote and then observed a rival
// change the contract calls corruption; the caller must fail-stop. RETIRED is
// the owned-region epoch exhaustion route: the control word now holds RETIRED.
const (
	KernelActorCompositeRefusedV1 = 0
	KernelActorCompositeDoneV1    = 1
	KernelActorCompositeCorruptV1 = 2
	KernelActorCompositeRetiredV1 = 3
)

// Join arm descriptor read by JOIN_ARM. Words 0..8 are the TaskJoinWaiterV1
// payload words 8..72 in order. Word 9 holds the flags.
const (
	KernelActorJoinArmDescriptorBytesV1 = 80
	KernelActorJoinArmRecoverableV1     = 1
	KernelActorJoinArmTerminalV1        = 2
)

// KernelActorCompositeCodeV1 is raw private Kernel Code with seven SysV
// entries for the TaskJoinWaiterV1 component (record offset 512) and the
// ActorTaskOwnedRegionV1 control word (record offset 640). It has no external
// branch, relocation, symbol or data. No object, linker or startup path
// selects it: these are constructor outputs, not a production route.
type KernelActorCompositeCodeV1 struct {
	Code                []byte
	JoinInitOffset      uint32
	JoinArmOffset       uint32
	JoinClaimOffset     uint32
	JoinFinishOffset    uint32
	OwnedReserveOffset  uint32
	OwnedRollbackOffset uint32
	OwnedStateOffset    uint32
}

const (
	compositeRecordBytesV1     = 896
	compositeCompletionWordV1  = 360
	compositeJoinOffsetV1      = 512
	compositeOwnedOffsetV1     = 640
	compositeOwnedEpochMaxV1   = uint64(1)<<56 - 1
	compositeOwnedRetiredV1    = 15
	compositeOwnedActorResV1   = 1
	compositeOwnedTaskResV1    = 6
	compositeCompletionWaitV1  = 0x38
	compositeCompletionResV1   = 0xc0
	compositeCompletionArmV1   = 0x08
	compositeCompletionStateV1 = 7
)

// compositeOwnedTransitionsV1 is validActorTaskOwnedTransitionV1 as one
// target bit mask per source state. EMPTY targets stay in the table, but the
// owned-state CAS refuses EMPTY before the lookup: only rollback scrubs and
// publishes EMPTY.
var compositeOwnedTransitionsV1 = [16]uint32{
	1:  1<<2 | 1<<0,
	2:  1<<3 | 1<<12,
	3:  1<<4 | 1<<12,
	4:  1<<5 | 1<<12,
	5:  1 << 11,
	6:  1<<7 | 1<<0,
	7:  1<<8 | 1<<12,
	8:  1 << 9,
	9:  1<<10 | 1<<11,
	10: 1 << 11,
	11: 1 << 13,
	12: 1 << 13,
	13: 1 << 14,
	14: 1 << 0,
}

// BuildKernelActorCompositeCodeV1 ports the Go models of TaskJoinWaiterV1
// (actorsrt/task_join_waiter_v1.go) and of the ActorTaskOwnedRegionV1 control
// word (actorsrt/actor_task_owned_region_v1.go) to native Code. Every entry
// takes RDI=4096-aligned 3,670,016-byte composite mapping base and RSI=record
// ordinal below 4096; no entry accepts a component pointer. Each returns
// RAX=route and RDX=the route value, and preserves RBX, RBP and R12..R15.
//
//   - JOIN_INIT(): bootstrap generation 0 -> 1 over a zero payload. RDX=1.
//   - JOIN_ARM(RDX=descriptor): validated arm, completion IDLE -> ARMING CAS,
//     checked generation increment, payload copy. RDX=new generation.
//   - JOIN_CLAIM(RDX=expected completion): the sole cleanup lease,
//     ARMING/NOTIFIED/TIMED_OUT/CANCELED -> CLEARING. RDX=CLEARING word.
//   - JOIN_FINISH(RDX=CLEARING word): scrub bytes 8..127, then publish IDLE
//     last, retrying only over EMPTY -> BUILDING -> READY. RDX=CAS attempts.
//   - OWNED_RESERVE(RDX=slot kind, RCX=generation): EMPTY(e) ->
//     ACTOR/TASK_RESERVED(e+1), then the generation. RDX=control.
//   - OWNED_ROLLBACK(RDX=slot kind): scrub bytes 8..255 of the reserved
//     variant, then publish EMPTY(e). RDX=control.
//   - OWNED_STATE(RDX=from, RCX=to, R8=epoch): full-control CAS with the exact
//     transition predicate; EMPTY is never a target. RDX=control.
func BuildKernelActorCompositeCodeV1() (KernelActorCompositeCodeV1, error) {
	if compositeRecordBytesV1*4096 != kernelActorMappingExtentV2 {
		return KernelActorCompositeCodeV1{}, fmt.Errorf(
			"Kernel Actor composite: closed geometry changed")
	}
	e := &kernelTurnEmitterV2{}
	result := KernelActorCompositeCodeV1{}
	for _, entry := range []struct {
		offset *uint32
		emit   func(*kernelTurnEmitterV2)
	}{
		{&result.JoinInitOffset, emitCompositeJoinInitV1},
		{&result.JoinArmOffset, emitCompositeJoinArmV1},
		{&result.JoinClaimOffset, emitCompositeJoinClaimV1},
		{&result.JoinFinishOffset, emitCompositeJoinFinishV1},
		{&result.OwnedReserveOffset, emitCompositeOwnedReserveV1},
		{&result.OwnedRollbackOffset, emitCompositeOwnedRollbackV1},
		{&result.OwnedStateOffset, emitCompositeOwnedStateV1},
	} {
		e.align16()
		*entry.offset = uint32(len(e.code))
		entry.emit(e)
	}
	e.align16()
	code, err := e.finish()
	if err != nil {
		return KernelActorCompositeCodeV1{}, err
	}
	result.Code = code
	return result, nil
}

// ValidateKernelActorCompositeCodeV1 compares every byte and offset with the
// closed constructor.
func ValidateKernelActorCompositeCodeV1(candidate KernelActorCompositeCodeV1) error {
	want, err := BuildKernelActorCompositeCodeV1()
	if err != nil {
		return err
	}
	if !bytes.Equal(candidate.Code, want.Code) ||
		candidate.JoinInitOffset != want.JoinInitOffset ||
		candidate.JoinArmOffset != want.JoinArmOffset ||
		candidate.JoinClaimOffset != want.JoinClaimOffset ||
		candidate.JoinFinishOffset != want.JoinFinishOffset ||
		candidate.OwnedReserveOffset != want.OwnedReserveOffset ||
		candidate.OwnedRollbackOffset != want.OwnedRollbackOffset ||
		candidate.OwnedStateOffset != want.OwnedStateOffset {
		return fmt.Errorf("Kernel Actor composite Code differs from the closed constructor")
	}
	return nil
}

// emitCompositeRecordV1 checks the mapping base and ordinal before address
// formation and leaves the record address in R10. It clobbers only RAX.
func emitCompositeRecordV1(e *kernelTurnEmitterV2, refuse string) {
	emitKernelActorBaseCheckV2(e, tRDI, kernelActorMappingExtentV2, refuse)
	e.arith(7, true, tRSI, 4096)
	e.jcc(ccAE, refuse)
	e.imul(tRAX, tRSI, compositeRecordBytesV1)
	e.regOp(0x01, true, tRAX, tRDI)
	e.movRR(tR10, tRAX)
}

func emitCompositeReturnV1(e *kernelTurnEmitterV2, route uint32, value int) {
	e.imm32(tRAX, route)
	if value < 0 {
		e.imm32(tRDX, 0)
	} else {
		e.movRR(tRDX, value)
	}
	e.emit(0xc3)
}

// emitCompositeZeroCheckV1 refuses unless every qword of [from, to) is zero.
func emitCompositeZeroCheckV1(e *kernelTurnEmitterV2, from, to int, refuse string) {
	for disp := from; disp < to; disp += 8 {
		e.cmpMemZero(tR10, disp)
		e.jcc(ccNE, refuse)
	}
}

func emitCompositeScrubV1(e *kernelTurnEmitterV2, from, to int) {
	for disp := from; disp < to; disp += 8 {
		e.storeImm(true, tR10, disp, 0)
	}
}

// emitCompletionValidV1 refuses unless reg holds a decodable completion word:
// result state at most DROP_CLAIMED, reserved bits 6..7 clear, epoch nonzero.
func emitCompletionValidV1(e *kernelTurnEmitterV2, reg, scratch int, refuse string) {
	e.movRR(scratch, reg)
	e.arith(4, true, scratch, compositeCompletionStateV1)
	e.arith(7, true, scratch, compositeCompletionStateV1)
	e.jcc(ccE, refuse)
	e.movRR(scratch, reg)
	e.arith(4, true, scratch, compositeCompletionResV1)
	e.jcc(ccNE, refuse)
	e.movRR(scratch, reg)
	e.shift(5, scratch, 8)
	e.jcc(ccE, refuse)
}

func emitCompositeJoinInitV1(e *kernelTurnEmitterV2) {
	emitCompositeRecordV1(e, "ji_refuse")
	emitCompositeZeroCheckV1(e, compositeJoinOffsetV1+8, compositeJoinOffsetV1+128, "ji_refuse")
	e.imm32(tRAX, 0)
	e.imm32(tRCX, 1)
	e.lockCmpxchg(true, tR10, compositeJoinOffsetV1, tRCX)
	e.jcc(ccNE, "ji_refuse")
	emitCompositeReturnV1(e, KernelActorCompositeDoneV1, tRCX)
	e.label("ji_refuse")
	emitCompositeReturnV1(e, KernelActorCompositeRefusedV1, -1)
}

// JOIN_ARM register use: R9=descriptor, R8=flags, RCX=generation.
func emitCompositeJoinArmV1(e *kernelTurnEmitterV2) {
	const refuse = "ja_refuse"
	join := compositeJoinOffsetV1
	e.movRR(tR9, tRDX)
	e.regOp(0x85, true, tR9, tR9)
	e.jcc(ccE, refuse)
	emitCompositeRecordV1(e, refuse)
	// validTaskJoinArmV1: identity words are nonzero.
	for _, disp := range []int{0, 8, 16, 32, 40, 48} {
		e.cmpMemZero(tR9, disp)
		e.jcc(ccE, refuse)
	}
	e.load(tRAX, tR9, 64)
	e.regOp(0x85, true, tRAX, tRAX)
	e.jcc(ccE, "ja_result_ok")
	e.cmpMemZero(tR9, 56)
	e.jcc(ccE, refuse)
	e.label("ja_result_ok")
	e.load(tR8, tR9, 72)
	e.movRR(tRAX, tR8)
	e.arith(4, true, tRAX, ^int32(KernelActorJoinArmRecoverableV1|KernelActorJoinArmTerminalV1))
	e.jcc(ccNE, refuse)
	e.movRR(tRAX, tR8)
	e.arith(4, true, tRAX, KernelActorJoinArmRecoverableV1)
	e.jcc(ccE, "ja_recoverable_ok")
	e.cmpMemZero(tR9, 24)
	e.jcc(ccE, refuse)
	e.label("ja_recoverable_ok")
	emitCompositeZeroCheckV1(e, join+8, join+128, refuse)
	// Generation 0 and MAX are corruption; MAX-1 admits only the one terminal
	// non-recoverable arm. Every refusal precedes the completion CAS.
	e.load(tRCX, tR10, join)
	e.regOp(0x85, true, tRCX, tRCX)
	e.jcc(ccE, refuse)
	e.arith(7, true, tRCX, -1)
	e.jcc(ccE, refuse)
	e.arith(7, true, tRCX, -2)
	e.jcc(ccNE, "ja_generation_ok")
	e.arith(7, true, tR8, KernelActorJoinArmTerminalV1)
	e.jcc(ccNE, refuse)
	e.label("ja_generation_ok")
	e.movRR(tRAX, tR8)
	e.arith(4, true, tRAX, KernelActorJoinArmTerminalV1)
	e.jcc(ccE, "ja_terminal_ok")
	e.arith(7, true, tR8, KernelActorJoinArmTerminalV1)
	e.jcc(ccNE, refuse)
	e.cmpMemZero(tR9, 24)
	e.jcc(ccNE, refuse)
	e.label("ja_terminal_ok")
	// The completion word must be a valid IDLE word at the arm epoch.
	e.load(tRAX, tR10, compositeCompletionWordV1)
	emitCompletionValidV1(e, tRAX, tR11, refuse)
	e.movRR(tR11, tRAX)
	e.arith(4, true, tR11, compositeCompletionWaitV1)
	e.jcc(ccNE, refuse)
	e.movRR(tR11, tRAX)
	e.shift(5, tR11, 8)
	e.cmpRegMem(tR11, tR9, 16)
	e.jcc(ccNE, refuse)
	e.movRR(tR11, tRAX)
	e.arith(0, true, tR11, compositeCompletionArmV1)
	e.lockCmpxchg(true, tR10, compositeCompletionWordV1, tR11)
	e.jcc(ccNE, refuse)
	e.arith(0, true, tRCX, 1)
	e.store(tR10, join, tRCX)
	for word := 0; word < 9; word++ {
		e.load(tRAX, tR9, word*8)
		e.store(tR10, join+8+word*8, tRAX)
	}
	emitCompositeReturnV1(e, KernelActorCompositeDoneV1, tRCX)
	e.label(refuse)
	emitCompositeReturnV1(e, KernelActorCompositeRefusedV1, -1)
}

func emitCompositeJoinClaimV1(e *kernelTurnEmitterV2) {
	const refuse = "jc_refuse"
	e.movRR(tR9, tRDX)
	emitCompositeRecordV1(e, refuse)
	e.cmpMemZero(tR10, compositeJoinOffsetV1)
	e.jcc(ccE, refuse)
	e.cmpRegMem(tR9, tR10, compositeCompletionWordV1)
	e.jcc(ccNE, refuse)
	emitCompletionValidV1(e, tR9, tRCX, refuse)
	e.movRR(tRCX, tR9)
	e.shift(5, tRCX, 3)
	e.arith(4, true, tRCX, 7)
	e.arith(7, true, tRCX, 1) // ARMING
	e.jcc(ccE, "jc_state_ok")
	e.arith(7, true, tRCX, 3) // NOTIFIED
	e.jcc(ccB, refuse)
	e.arith(7, true, tRCX, 5) // CANCELED
	e.jcc(ccA, refuse)
	e.label("jc_state_ok")
	e.movRR(tRAX, tR9)
	e.movRR(tR11, tR9)
	e.arith(1, true, tR11, compositeCompletionWaitV1)
	e.lockCmpxchg(true, tR10, compositeCompletionWordV1, tR11)
	e.jcc(ccNE, refuse)
	emitCompositeReturnV1(e, KernelActorCompositeDoneV1, tR11)
	e.label(refuse)
	emitCompositeReturnV1(e, KernelActorCompositeRefusedV1, -1)
}

// JOIN_FINISH register use: R9=current CLEARING word, R8=CAS attempts.
func emitCompositeJoinFinishV1(e *kernelTurnEmitterV2) {
	const refuse = "jf_refuse"
	join := compositeJoinOffsetV1
	e.movRR(tR9, tRDX)
	emitCompositeRecordV1(e, refuse)
	e.cmpMemZero(tR10, join)
	e.jcc(ccE, refuse)
	e.cmpRegMem(tR9, tR10, compositeCompletionWordV1)
	e.jcc(ccNE, refuse)
	emitCompletionValidV1(e, tR9, tRCX, refuse)
	e.movRR(tRCX, tR9)
	e.arith(4, true, tRCX, compositeCompletionWaitV1)
	e.arith(7, true, tRCX, compositeCompletionWaitV1)
	e.jcc(ccNE, refuse)
	emitCompositeScrubV1(e, join+8, join+128)
	e.imm32(tR8, 0)
	e.label("jf_attempt")
	e.arith(0, true, tR8, 1)
	e.movRR(tRAX, tR9)
	e.movRR(tR11, tR9)
	e.arith(4, true, tR11, ^int32(compositeCompletionWaitV1))
	e.lockCmpxchg(true, tR10, compositeCompletionWordV1, tR11)
	e.jcc(ccE, "jf_done")
	// RAX holds the observed word. The only compatible change keeps CLEARING,
	// the epoch and the reserved bits and advances EMPTY -> BUILDING or
	// BUILDING -> READY: observed == current + 1 with current result <= 1.
	e.movRR(tRCX, tR9)
	e.arith(0, true, tRCX, 1)
	e.regOp(0x39, true, tRAX, tRCX)
	e.jcc(ccNE, "jf_corrupt")
	e.movRR(tRCX, tR9)
	e.arith(4, true, tRCX, compositeCompletionStateV1)
	e.arith(7, true, tRCX, 1)
	e.jcc(ccA, "jf_corrupt")
	e.movRR(tR9, tRAX)
	e.arith(7, true, tR8, 3)
	e.jcc(ccB, "jf_attempt")
	e.label("jf_corrupt")
	emitCompositeReturnV1(e, KernelActorCompositeCorruptV1, tR8)
	e.label("jf_done")
	emitCompositeReturnV1(e, KernelActorCompositeDoneV1, tR8)
	e.label(refuse)
	emitCompositeReturnV1(e, KernelActorCompositeRefusedV1, -1)
}

// emitCompositeOwnedKindV1 maps RDX=ActorSlotKindV1 (0 Actor, 1 Task) to the
// reserved owned state in R8.
func emitCompositeOwnedKindV1(e *kernelTurnEmitterV2, prefix, refuse string) {
	e.imm32(tR8, compositeOwnedActorResV1)
	e.regOp(0x85, true, tRDX, tRDX)
	e.jcc(ccE, prefix+"_kind_ok")
	e.imm32(tR8, compositeOwnedTaskResV1)
	e.arith(7, true, tRDX, 1)
	e.jcc(ccNE, refuse)
	e.label(prefix + "_kind_ok")
}

func emitCompositeOwnedReserveV1(e *kernelTurnEmitterV2) {
	const refuse = "or_refuse"
	owned := compositeOwnedOffsetV1
	emitCompositeOwnedKindV1(e, "or", refuse)
	e.regOp(0x85, true, tRCX, tRCX)
	e.jcc(ccE, refuse)
	emitCompositeRecordV1(e, refuse)
	emitCompositeZeroCheckV1(e, owned+8, owned+256, refuse)
	e.load(tRAX, tR10, owned)
	e.movRR(tR11, tRAX)
	e.arith(4, true, tR11, 0xff)
	e.jcc(ccNE, refuse)
	e.movRR(tR11, tRAX)
	e.shift(5, tR11, 8)
	e.imm64(tR9, compositeOwnedEpochMaxV1)
	e.regOp(0x39, true, tR11, tR9)
	e.jcc(ccE, "or_retire")
	e.movRR(tR9, tRAX)
	e.arith(0, true, tR9, 0x100)
	e.regOp(0x09, true, tR9, tR8)
	e.lockCmpxchg(true, tR10, owned, tR9)
	e.jcc(ccNE, refuse)
	e.store(tR10, owned+8, tRCX)
	emitCompositeReturnV1(e, KernelActorCompositeDoneV1, tR9)
	e.label("or_retire")
	e.movRR(tR9, tRAX)
	e.arith(1, true, tR9, compositeOwnedRetiredV1)
	e.lockCmpxchg(true, tR10, owned, tR9)
	e.jcc(ccNE, refuse)
	emitCompositeReturnV1(e, KernelActorCompositeRetiredV1, tR9)
	e.label(refuse)
	emitCompositeReturnV1(e, KernelActorCompositeRefusedV1, -1)
}

// OWNED_ROLLBACK follows the Go model order: the reserved owner is exclusive,
// so it scrubs bytes 8..255 and then publishes EMPTY at the same epoch. A lost
// publication CAS after the scrub is CORRUPT.
func emitCompositeOwnedRollbackV1(e *kernelTurnEmitterV2) {
	const refuse = "ob_refuse"
	owned := compositeOwnedOffsetV1
	emitCompositeOwnedKindV1(e, "ob", refuse)
	emitCompositeRecordV1(e, refuse)
	e.load(tRAX, tR10, owned)
	e.movRR(tR11, tRAX)
	e.arith(4, true, tR11, 0xff)
	e.regOp(0x39, true, tR11, tR8)
	e.jcc(ccNE, refuse)
	e.movRR(tR11, tRAX)
	e.shift(5, tR11, 8)
	e.jcc(ccE, refuse)
	emitCompositeScrubV1(e, owned+8, owned+256)
	e.movRR(tR9, tRAX)
	e.arith(4, true, tR9, -256)
	e.lockCmpxchg(true, tR10, owned, tR9)
	e.jcc(ccNE, "ob_corrupt")
	emitCompositeReturnV1(e, KernelActorCompositeDoneV1, tR9)
	e.label("ob_corrupt")
	emitCompositeReturnV1(e, KernelActorCompositeCorruptV1, -1)
	e.label(refuse)
	emitCompositeReturnV1(e, KernelActorCompositeRefusedV1, -1)
}

// OWNED_STATE register use: R11=target mask of the source state, R9=new word.
func emitCompositeOwnedStateV1(e *kernelTurnEmitterV2) {
	const refuse = "os_refuse"
	e.regOp(0x85, true, tRCX, tRCX)
	e.jcc(ccE, refuse)
	e.arith(7, true, tRDX, compositeOwnedRetiredV1)
	e.jcc(ccA, refuse)
	e.arith(7, true, tRCX, compositeOwnedRetiredV1)
	e.jcc(ccA, refuse)
	e.imm32(tR11, 0)
	for from, mask := range compositeOwnedTransitionsV1 {
		if mask == 0 {
			continue
		}
		next := fmt.Sprintf("os_from_%d", from)
		e.arith(7, true, tRDX, int32(from))
		e.jcc(ccNE, next)
		e.imm32(tR11, mask)
		e.jmp("os_mask_done")
		e.label(next)
	}
	e.label("os_mask_done")
	e.emit(0x49, 0x0f, 0xa3, 0xcb) // bt r11,rcx
	e.jcc(ccAE, refuse)
	e.regOp(0x85, true, tR8, tR8)
	e.jcc(ccE, refuse)
	e.imm64(tR9, compositeOwnedEpochMaxV1)
	e.regOp(0x39, true, tR8, tR9)
	e.jcc(ccA, refuse)
	emitCompositeRecordV1(e, refuse)
	e.movRR(tRAX, tR8)
	e.shift(4, tRAX, 8)
	e.regOp(0x09, true, tRAX, tRDX)
	e.movRR(tR9, tR8)
	e.shift(4, tR9, 8)
	e.regOp(0x09, true, tR9, tRCX)
	e.lockCmpxchg(true, tR10, compositeOwnedOffsetV1, tR9)
	e.jcc(ccNE, refuse)
	emitCompositeReturnV1(e, KernelActorCompositeDoneV1, tR9)
	e.label(refuse)
	emitCompositeReturnV1(e, KernelActorCompositeRefusedV1, -1)
}
