package execkernel

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// ActorSlot V1 native operations (V1-063A).
//
// This Code is unselected. No object, linker, startup or provider path
// selects it. It mirrors the generated Go model of actorsrt ActorSlotV1:
// the lifecycle full-word CAS with the exact transition predicate, closed
// ACTOR_TASK slot recycle with generation retirement before wrap, the
// waiter_word ARM/PARK/NOTIFY/CLEAR protocol with kind and target checks,
// and the single completion_word READY publication. Every entry is a SysV
// leaf that touches only RAX, RCX, RDX, RSI, RDI and R8-R11, never the
// stack, and returns RAX = status and RDX = word:
//
//   - REFUSED (0): a precondition failed before any store; RDX = 0.
//   - APPLIED (1): the CAS won; RDX = the published word.
//   - LOST (2): the full-word CAS lost; RDX = the observed word.
//
// Refusal always precedes the first store. Only ARM (the wait target) and
// the recycle route (the slot generation) store before their CAS, exactly
// as the Go model does, and a lost CAS keeps those stores as the model does.
//
// Entry arguments:
//
//	LIFECYCLE_CAS(RDI slot, RSI from, RDX to)
//	RETIRE(RDI 896-byte ACTOR_TASK record, RSI slot generation)
//	ARM(RDI slot, RSI kind, RDX plus_one|target_kind<<32, RCX target_gen,
//	    R8 waiter_gen, R9 observed_epoch)
//	PARK, NOTIFY, CLEAR(RDI slot, RSI expected waiter_word, RDX..R9 target)
//	PUBLISH(RDI slot, RSI task generation)
//
// RDI must be nonzero, 64-byte aligned and must not wrap over the extent.
const (
	ActorSlotNativeRefusedV1 = 0
	ActorSlotNativeAppliedV1 = 1
	ActorSlotNativeLostV1    = 2

	ActorSlotNativeSlotBytesV1   = 512
	ActorSlotNativeRecordBytesV1 = 896

	// ActorSlotNativeCodeSHA256V1 pins the closed constructor output.
	ActorSlotNativeCodeSHA256V1 = "a71babfb71e7aaf7015c251745ce0e00" +
		"23a4a39d9927daf547b9723dcab79937"
)

// Slot and ACTOR_TASK record geometry. The actorsrt differential test proves
// these equal the generated Go layout.
const (
	asnGenerationV1 = 0
	asnLifecycleV1  = 8
	asnWaiterV1     = 96
	asnCompletionV1 = 360
	asnTargetV1     = 480
	asnJoinV1       = 512
	asnOwnedV1      = 640

	asnLifecycleGenerationMaxV1 = uint64(1)<<48 - 1
	asnWaiterGenerationMaxV1    = uint64(1)<<60 - 1
)

// Lifecycle transition intent rules over the C|T intent bits (0xc0).
const (
	asnIntentAnyV1 = iota
	asnIntentNoneV1
	asnIntentCleanupV1
	asnIntentPreserveV1
	asnIntentToCleanupV1
	asnIntentToNoneV1
	asnIntentRunningReleaseV1
)

type asnLifecycleRuleV1 struct {
	from, to uint8
	next     bool
	intent   uint8
}

// asnLifecycleRulesV1 is every cross-state edge of
// validActorLifecycleTransitionV1. Every other cross-state pair refuses.
var asnLifecycleRulesV1 = [...]asnLifecycleRuleV1{
	{0, 1, false, asnIntentAnyV1},
	{0, 9, false, asnIntentAnyV1},
	{1, 2, false, asnIntentAnyV1},
	{1, 0, false, asnIntentAnyV1},
	{1, 9, false, asnIntentAnyV1},
	{2, 3, false, asnIntentToNoneV1},
	{2, 8, false, asnIntentAnyV1},
	{3, 4, true, asnIntentNoneV1},
	{3, 7, true, asnIntentCleanupV1},
	{3, 12, true, asnIntentCleanupV1},
	{4, 5, false, asnIntentNoneV1},
	{4, 3, false, asnIntentNoneV1},
	{4, 6, false, asnIntentCleanupV1},
	{4, 12, false, asnIntentRunningReleaseV1},
	{5, 3, false, asnIntentNoneV1},
	{5, 6, false, asnIntentToCleanupV1},
	{6, 7, true, asnIntentPreserveV1},
	{7, 6, false, asnIntentPreserveV1},
	{7, 8, false, asnIntentAnyV1},
	{8, 0, true, asnIntentAnyV1},
	{8, 9, false, asnIntentAnyV1},
	{12, 11, false, asnIntentPreserveV1},
	{11, 10, true, asnIntentPreserveV1},
	{10, 8, false, asnIntentAnyV1},
}

// asnLifecycleGroupV1 holds the Q|P|C|T|L (bits 4..8) rule of a state set.
type asnLifecycleGroupV1 struct {
	states, mask, value int32
}

var asnLifecycleGroupsV1 = [...]asnLifecycleGroupV1{
	{0x0307, 0x1f0, 0x000}, // FREE INITIALIZING READY CLOSED RETIRED
	{0x0008, 0x130, 0x010}, // SCHEDULED: Q, C/T free
	{0x0010, 0x110, 0x000}, // RUNNING: P/C/T free
	{0x0020, 0x130, 0x000}, // WAITING: C/T free
	{0x0040, 0x1f0, 0x0d0}, // CLEANUP_SCHEDULED: Q|C|T
	{0x0080, 0x1f0, 0x1c0}, // CLEANUP_RUNNING: C|T|L
	{0x1c00, 0x1b0, 0x080}, // TASK_FINALIZING..RELEASING: T, C free
}

// asnWorkerOwnedV1 is RUNNING, CLEANUP_RUNNING, TASK_FINALIZING and
// TASK_FINALIZE_RELEASING, which need worker 1..64; the rest need worker 0.
const asnWorkerOwnedV1 = 0x1490

// ActorSlotNativeCodeV1 is position-independent Code with label-relative
// rel32 branches only. It has no symbol, import, relocation, call or
// indirect branch.
type ActorSlotNativeCodeV1 struct {
	Code               []byte
	LifecycleCASOffset uint32
	RetireOffset       uint32
	ArmOffset          uint32
	ParkOffset         uint32
	NotifyOffset       uint32
	ClearOffset        uint32
	PublishOffset      uint32
}

// BuildActorSlotNativeCodeV1 is the closed constructor.
func BuildActorSlotNativeCodeV1() (ActorSlotNativeCodeV1, error) {
	if len(asnLifecycleRulesV1) != 24 || asnTargetV1+32 != ActorSlotNativeSlotBytesV1 ||
		asnOwnedV1+256 != ActorSlotNativeRecordBytesV1 {
		return ActorSlotNativeCodeV1{}, fmt.Errorf("ActorSlot native: closed geometry changed")
	}
	e := &kernelTurnEmitterV2{}
	result := ActorSlotNativeCodeV1{}
	entry := func(offset *uint32, emit func(*kernelTurnEmitterV2)) {
		e.align16()
		*offset = uint32(len(e.code))
		emit(e)
	}
	entry(&result.LifecycleCASOffset, emitActorSlotLifecycleCASV1)
	entry(&result.RetireOffset, emitActorSlotRetireV1)
	entry(&result.ArmOffset, emitActorSlotArmV1)
	entry(&result.ParkOffset, func(e *kernelTurnEmitterV2) { emitActorSlotWaitStepV1(e, 0) })
	entry(&result.NotifyOffset, func(e *kernelTurnEmitterV2) { emitActorSlotWaitStepV1(e, 1) })
	entry(&result.ClearOffset, func(e *kernelTurnEmitterV2) { emitActorSlotWaitStepV1(e, 2) })
	entry(&result.PublishOffset, emitActorSlotPublishV1)
	e.align16()
	e.label("asn.refuse")
	asnXor32(e, tRAX)
	asnXor32(e, tRDX)
	asnRet(e)
	e.label("asn.lost")
	e.movRR(tRDX, tRAX)
	e.imm32(tRAX, ActorSlotNativeLostV1)
	asnRet(e)
	code, err := e.finish()
	if err != nil {
		return ActorSlotNativeCodeV1{}, err
	}
	result.Code = code
	return result, nil
}

// ValidateActorSlotNativeCodeV1 compares every byte and offset with the
// closed constructor and the pinned digest. Selection stays refused.
func ValidateActorSlotNativeCodeV1(candidate ActorSlotNativeCodeV1) error {
	want, err := BuildActorSlotNativeCodeV1()
	if err != nil {
		return err
	}
	sum := sha256.Sum256(want.Code)
	if hex.EncodeToString(sum[:]) != ActorSlotNativeCodeSHA256V1 {
		return fmt.Errorf("ActorSlot native Code digest differs from the pinned digest")
	}
	if !bytes.Equal(candidate.Code, want.Code) ||
		candidate.LifecycleCASOffset != want.LifecycleCASOffset ||
		candidate.RetireOffset != want.RetireOffset ||
		candidate.ArmOffset != want.ArmOffset ||
		candidate.ParkOffset != want.ParkOffset ||
		candidate.NotifyOffset != want.NotifyOffset ||
		candidate.ClearOffset != want.ClearOffset ||
		candidate.PublishOffset != want.PublishOffset {
		return fmt.Errorf("ActorSlot native Code differs from the closed constructor")
	}
	return nil
}

func asnRet(e *kernelTurnEmitterV2) { e.emit(0xc3) }

func asnXor32(e *kernelTurnEmitterV2, reg int) { e.regOp(0x31, false, reg, reg) }

func asnTest(e *kernelTurnEmitterV2, reg int) { e.regOp(0x85, true, reg, reg) }

func asnOr(e *kernelTurnEmitterV2, dst, src int) { e.regOp(0x09, true, dst, src) }

func asnAnd(e *kernelTurnEmitterV2, dst, src int) { e.regOp(0x21, true, dst, src) }

func asnXor(e *kernelTurnEmitterV2, dst, src int) { e.regOp(0x31, true, dst, src) }

func asnCmp(e *kernelTurnEmitterV2, dst, src int) { e.regOp(0x39, true, dst, src) }

func asnNot(e *kernelTurnEmitterV2, reg int) {
	e.rex(true, 0, reg)
	e.emit(0xf7, byte(0xd0|reg&7))
}

// asnBitEAX emits mov eax,bitmap; bt eax,ecx. CF is the ECX bit.
func asnBitEAX(e *kernelTurnEmitterV2, bitmap int32) {
	e.imm32(tRAX, uint32(bitmap))
	e.emit(0x0f, 0xa3, 0xc8)
}

// asnApplied returns APPLIED with RDX = reg.
func asnApplied(e *kernelTurnEmitterV2, reg int) {
	if reg != tRDX {
		e.movRR(tRDX, reg)
	}
	e.imm32(tRAX, ActorSlotNativeAppliedV1)
	asnRet(e)
}

// asnBaseCheckV1 refuses RDI == 0, a base off 64-byte alignment, or an
// extent that wraps the address space. It clobbers RAX.
func asnBaseCheckV1(e *kernelTurnEmitterV2, extent int32) {
	asnTest(e, tRDI)
	e.jcc(ccE, "asn.refuse")
	e.movRR(tRAX, tRDI)
	e.arith(4, true, tRAX, 63)
	e.jcc(ccNE, "asn.refuse")
	e.movRR(tRAX, tRDI)
	e.arith(0, true, tRAX, extent)
	e.jcc(ccB, "asn.refuse")
}

// asnLifecycleWordCheckV1 refuses unless word is validActorLifecycleWordV1.
// It clobbers RAX, RCX and R11 and leaves the state in RCX.
func asnLifecycleWordCheckV1(e *kernelTurnEmitterV2, prefix string, word int) {
	e.movRR(tR11, word)
	e.shift(5, tR11, 16)
	e.jcc(ccE, "asn.refuse")
	e.movRR(tRCX, word)
	e.arith(4, true, tRCX, 15)
	e.arith(7, true, tRCX, 12)
	e.jcc(ccA, "asn.refuse")
	for index, group := range asnLifecycleGroupsV1 {
		next := fmt.Sprintf("%s.group%d", prefix, index)
		asnBitEAX(e, group.states)
		e.jcc(ccAE, next)
		e.movRR(tRAX, word)
		e.arith(4, true, tRAX, group.mask)
		e.arith(7, true, tRAX, group.value)
		e.jcc(ccNE, "asn.refuse")
		e.jmp(prefix + ".worker")
		e.label(next)
	}
	e.jmp("asn.refuse")
	e.label(prefix + ".worker")
	e.movRR(tR11, word)
	e.shift(5, tR11, 9)
	e.arith(4, true, tR11, 0x7f)
	asnBitEAX(e, asnWorkerOwnedV1)
	e.jcc(ccAE, prefix+".unowned")
	e.arith(5, true, tR11, 1)
	e.arith(7, true, tR11, 63)
	e.jcc(ccA, "asn.refuse")
	e.jmp(prefix + ".valid")
	e.label(prefix + ".unowned")
	asnTest(e, tR11)
	e.jcc(ccNE, "asn.refuse")
	e.label(prefix + ".valid")
}

// emitActorSlotLifecycleCASV1 is CompareAndSwapLifecycleV1.
func emitActorSlotLifecycleCASV1(e *kernelTurnEmitterV2) {
	asnBaseCheckV1(e, ActorSlotNativeSlotBytesV1)
	asnLifecycleWordCheckV1(e, "lc.from", tRSI)
	asnLifecycleWordCheckV1(e, "lc.to", tRDX)
	e.movRR(tR8, tRSI)
	e.shift(5, tR8, 16)
	e.movRR(tR9, tRDX)
	e.shift(5, tR9, 16)
	e.movRR(tR10, tRSI)
	e.arith(4, true, tR10, 0xc0)
	e.movRR(tR11, tRDX)
	e.arith(4, true, tR11, 0xc0)
	e.movRR(tRAX, tRSI)
	e.arith(4, true, tRAX, 15)
	e.movRR(tRCX, tRDX)
	e.arith(4, true, tRCX, 15)
	asnCmp(e, tRAX, tRCX)
	e.jcc(ccNE, "lc.cross")
	// Same state: only P|C|T may change, and only from clear to set.
	e.movRR(tRAX, tRSI)
	asnXor(e, tRAX, tRDX)
	e.arith(4, true, tRAX, ^int32(0xe0))
	e.jcc(ccNE, "asn.refuse")
	e.movRR(tRAX, tRDX)
	asnNot(e, tRAX)
	asnAnd(e, tRAX, tRSI)
	e.arith(4, true, tRAX, 0xe0)
	e.jcc(ccNE, "asn.refuse")
	e.jmp("lc.cas")
	e.label("lc.cross")
	e.shift(4, tRCX, 4)
	asnOr(e, tRAX, tRCX)
	for index, rule := range asnLifecycleRulesV1 {
		next := fmt.Sprintf("lc.rule%d", index)
		e.arith(7, true, tRAX, int32(rule.from)|int32(rule.to)<<4)
		e.jcc(ccNE, next)
		if rule.next {
			e.movRR(tRCX, tR8)
			e.arith(0, true, tRCX, 1)
			asnCmp(e, tRCX, tR9)
		} else {
			asnCmp(e, tR8, tR9)
		}
		e.jcc(ccNE, "asn.refuse")
		emitActorSlotIntentV1(e, rule.intent)
		e.jmp("lc.cas")
		e.label(next)
	}
	e.jmp("asn.refuse")
	e.label("lc.cas")
	e.movRR(tRAX, tRSI)
	e.lockCmpxchg(true, tRDI, asnLifecycleV1, tRDX)
	e.jcc(ccNE, "asn.lost")
	asnApplied(e, tRDX)
}

// emitActorSlotIntentV1 checks R10 = from&0xc0 and R11 = to&0xc0.
func emitActorSlotIntentV1(e *kernelTurnEmitterV2, intent uint8) {
	switch intent {
	case asnIntentAnyV1:
	case asnIntentNoneV1:
		e.movRR(tRCX, tR10)
		asnOr(e, tRCX, tR11)
		e.jcc(ccNE, "asn.refuse")
	case asnIntentCleanupV1:
		e.arith(7, true, tR10, 0xc0)
		e.jcc(ccNE, "asn.refuse")
		e.arith(7, true, tR11, 0xc0)
		e.jcc(ccNE, "asn.refuse")
	case asnIntentPreserveV1:
		asnCmp(e, tR10, tR11)
		e.jcc(ccNE, "asn.refuse")
	case asnIntentToCleanupV1:
		e.arith(7, true, tR11, 0xc0)
		e.jcc(ccNE, "asn.refuse")
	case asnIntentToNoneV1:
		asnTest(e, tR11)
		e.jcc(ccNE, "asn.refuse")
	case asnIntentRunningReleaseV1:
		// T set in to; C and the worker equal in from and to.
		e.movRR(tRCX, tRDX)
		e.arith(4, true, tRCX, 0x80)
		e.jcc(ccE, "asn.refuse")
		e.movRR(tRCX, tRSI)
		asnXor(e, tRCX, tRDX)
		e.arith(4, true, tRCX, 0xfe40)
		e.jcc(ccNE, "asn.refuse")
	default:
		panic("ActorSlot native: unknown lifecycle intent rule")
	}
}

// emitActorSlotRetireV1 is recycleClosedSlotV1 on one record: a canonical
// CLOSED row with no flags and a reusable payload either retires (slot
// generation MaxUint64 or activation 2^48-1) or stores generation+1 and
// recycles to FREE with activation+1.
func emitActorSlotRetireV1(e *kernelTurnEmitterV2) {
	asnBaseCheckV1(e, ActorSlotNativeRecordBytesV1)
	asnTest(e, tRSI)
	e.jcc(ccE, "asn.refuse")
	e.cmpRegMem(tRSI, tRDI, asnGenerationV1)
	e.jcc(ccNE, "asn.refuse")
	e.load(tRAX, tRDI, asnLifecycleV1)
	e.movRR(tR10, tRAX)
	e.arith(4, true, tR10, 0xffff)
	e.arith(7, true, tR10, 8)
	e.jcc(ccNE, "asn.refuse")
	e.movRR(tR10, tRAX)
	e.shift(5, tR10, 16)
	e.jcc(ccE, "asn.refuse")
	// waiter_word IDLE/NONE with a live generation.
	e.load(tR11, tRDI, asnWaiterV1)
	e.movRR(tRCX, tR11)
	e.arith(4, true, tRCX, 0xf)
	e.jcc(ccNE, "asn.refuse")
	e.shift(5, tR11, 4)
	e.jcc(ccE, "asn.refuse")
	// completion_word EMPTY/IDLE with a live epoch.
	e.load(tR11, tRDI, asnCompletionV1)
	e.movRR(tRCX, tR11)
	e.arith(4, true, tRCX, 0xff)
	e.jcc(ccNE, "asn.refuse")
	e.shift(5, tR11, 8)
	e.jcc(ccE, "asn.refuse")
	e.cmpMemZero(tRDI, asnJoinV1)
	e.jcc(ccE, "asn.refuse")
	e.load(tR11, tRDI, asnOwnedV1)
	e.arith(4, true, tR11, 0xff)
	e.jcc(ccNE, "asn.refuse")
	// Every other quadword of the record is zero.
	e.imm32(tR11, 0)
	for offset := 0; offset < ActorSlotNativeRecordBytesV1; offset += 8 {
		switch offset {
		case asnGenerationV1, asnLifecycleV1, asnWaiterV1, asnCompletionV1,
			asnJoinV1, asnOwnedV1:
			continue
		}
		e.orRegMem(tR11, tRDI, offset)
	}
	asnTest(e, tR11)
	e.jcc(ccNE, "asn.refuse")
	e.arith(7, true, tRSI, -1)
	e.jcc(ccE, "rt.retire")
	e.imm64(tR11, asnLifecycleGenerationMaxV1)
	asnCmp(e, tR10, tR11)
	e.jcc(ccE, "rt.retire")
	e.movRR(tR11, tRSI)
	e.arith(0, true, tR11, 1)
	e.store(tRDI, asnGenerationV1, tR11)
	e.movRR(tR10, tRAX)
	e.arith(0, true, tR10, 0x10000-8)
	e.jmp("rt.cas")
	e.label("rt.retire")
	e.movRR(tR10, tRAX)
	e.arith(0, true, tR10, 1)
	e.label("rt.cas")
	e.lockCmpxchg(true, tRDI, asnLifecycleV1, tR10)
	e.jcc(ccNE, "asn.lost")
	asnApplied(e, tR10)
}

// asnWaitTargetCheckV1 is validateActorWaitTargetV1 for kind in 1..3 and the
// target in RDX (plus_one|kind<<32), RCX, R8 and R9. It clobbers tmp.
func asnWaitTargetCheckV1(e *kernelTurnEmitterV2, prefix string, kind, generation, tmp int) {
	e.arith(7, true, kind, 1)
	e.jcc(ccNE, prefix+".task")
	e.movRR(tmp, tRDX)
	asnOr(e, tmp, tRCX)
	asnOr(e, tmp, tR8)
	asnOr(e, tmp, tR9)
	e.jcc(ccNE, "asn.refuse")
	e.jmp(prefix + ".ok")
	e.label(prefix + ".task")
	e.regOp(0x85, false, tRDX, tRDX)
	e.jcc(ccE, "asn.refuse")
	e.movRR(tmp, tRDX)
	e.shift(5, tmp, 32)
	asnCmp(e, tmp, kind)
	e.jcc(ccNE, "asn.refuse")
	asnTest(e, tRCX)
	e.jcc(ccE, "asn.refuse")
	asnCmp(e, tR8, generation)
	e.jcc(ccNE, "asn.refuse")
	asnTest(e, tR9)
	e.jcc(ccE, "asn.refuse")
	e.label(prefix + ".ok")
}

// emitActorSlotArmV1 is ArmActorWaitV1: IDLE/NONE generation g becomes
// ARMING kind g+1 after the target is stored.
func emitActorSlotArmV1(e *kernelTurnEmitterV2) {
	asnBaseCheckV1(e, ActorSlotNativeSlotBytesV1)
	e.movRR(tRAX, tRSI)
	e.arith(5, true, tRAX, 1)
	e.arith(7, true, tRAX, 2)
	e.jcc(ccA, "asn.refuse")
	e.load(tRAX, tRDI, asnWaiterV1)
	e.movRR(tR10, tRAX)
	e.arith(4, true, tR10, 0xf)
	e.jcc(ccNE, "asn.refuse")
	e.movRR(tR10, tRAX)
	e.shift(5, tR10, 4)
	e.jcc(ccE, "asn.refuse")
	e.imm64(tR11, asnWaiterGenerationMaxV1)
	asnCmp(e, tR10, tR11)
	e.jcc(ccE, "asn.refuse")
	e.arith(0, true, tR10, 1)
	asnWaitTargetCheckV1(e, "arm.target", tRSI, tR10, tR11)
	e.store(tRDI, asnTargetV1, tRDX)
	e.store(tRDI, asnTargetV1+8, tRCX)
	e.store(tRDI, asnTargetV1+16, tR8)
	e.store(tRDI, asnTargetV1+24, tR9)
	e.movRR(tR11, tR10)
	e.shift(4, tR11, 4)
	e.movRR(tRCX, tRSI)
	e.shift(4, tRCX, 2)
	asnOr(e, tR11, tRCX)
	e.arith(1, true, tR11, 1)
	e.lockCmpxchg(true, tRDI, asnWaiterV1, tR11)
	e.jcc(ccNE, "asn.lost")
	asnApplied(e, tR11)
}

// emitActorSlotWaitStepV1 is ParkActorWaitV1 (0), NotifyActorWaitV1 (1) and
// ClearActorWaitV1 (2). The caller's expected word and target must equal
// the slot before the state, kind and target rules run.
func emitActorSlotWaitStepV1(e *kernelTurnEmitterV2, step int) {
	prefix := fmt.Sprintf("wait%d", step)
	asnBaseCheckV1(e, ActorSlotNativeSlotBytesV1)
	e.cmpRegMem(tRSI, tRDI, asnWaiterV1)
	e.jcc(ccNE, "asn.refuse")
	for index, reg := range []int{tRDX, tRCX, tR8, tR9} {
		e.cmpRegMem(reg, tRDI, asnTargetV1+8*index)
		e.jcc(ccNE, "asn.refuse")
	}
	e.movRR(tRAX, tRSI)
	e.arith(4, true, tRAX, 3)
	switch step {
	case 0:
		e.arith(7, true, tRAX, 1)
		e.jcc(ccNE, "asn.refuse")
	case 1:
		e.arith(5, true, tRAX, 1)
		e.arith(7, true, tRAX, 1)
		e.jcc(ccA, "asn.refuse")
	default:
		e.arith(7, true, tRAX, 3)
		e.jcc(ccNE, "asn.refuse")
	}
	// A non-IDLE state needs a kind; the generation must be live.
	e.movRR(tR10, tRSI)
	e.shift(5, tR10, 2)
	e.arith(4, true, tR10, 3)
	e.jcc(ccE, "asn.refuse")
	e.movRR(tR11, tRSI)
	e.shift(5, tR11, 4)
	e.jcc(ccE, "asn.refuse")
	asnWaitTargetCheckV1(e, prefix+".target", tR10, tR11, tRAX)
	e.movRR(tR10, tRSI)
	switch step {
	case 0:
		e.arith(4, true, tR10, -4)
		e.arith(1, true, tR10, 2)
	case 1:
		e.arith(1, true, tR10, 3)
	default:
		e.arith(4, true, tR10, -16)
	}
	e.movRR(tRAX, tRSI)
	e.lockCmpxchg(true, tRDI, asnWaiterV1, tR10)
	e.jcc(ccNE, "asn.lost")
	if step == 2 {
		for offset := 0; offset < 32; offset += 8 {
			e.storeImm(true, tRDI, asnTargetV1+offset, 0)
		}
	}
	asnApplied(e, tR10)
}

// emitActorSlotPublishV1 is the ActorSlot part of PublishTaskResultReadyV1:
// BUILDING becomes READY once, and a PARKED waiter becomes SNAPSHOTTING.
// Builder authority and the resultPublished latch stay in the Go owner.
func emitActorSlotPublishV1(e *kernelTurnEmitterV2) {
	asnBaseCheckV1(e, ActorSlotNativeSlotBytesV1)
	asnTest(e, tRSI)
	e.jcc(ccE, "asn.refuse")
	e.cmpRegMem(tRSI, tRDI, asnGenerationV1)
	e.jcc(ccNE, "asn.refuse")
	e.load(tRAX, tRDI, asnCompletionV1)
	e.movRR(tR10, tRAX)
	e.arith(4, true, tR10, 0xc7)
	e.arith(7, true, tR10, 1)
	e.jcc(ccNE, "asn.refuse")
	e.movRR(tR10, tRAX)
	e.shift(5, tR10, 8)
	e.jcc(ccE, "asn.refuse")
	e.movRR(tR10, tRAX)
	e.arith(4, true, tR10, -8)
	e.arith(1, true, tR10, 2)
	e.movRR(tR11, tRAX)
	e.arith(4, true, tR11, 0x38)
	e.arith(7, true, tR11, 0x10)
	e.jcc(ccNE, "pub.cas")
	e.arith(1, true, tR10, 0x20)
	e.label("pub.cas")
	e.lockCmpxchg(true, tRDI, asnCompletionV1, tR10)
	e.jcc(ccNE, "asn.lost")
	asnApplied(e, tR10)
}
