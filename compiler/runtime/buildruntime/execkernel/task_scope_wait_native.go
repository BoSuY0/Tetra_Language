package execkernel

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// TaskScopeWaitNativeCodeV1 is an unselected SysV leaf for the ActorSlot
// TASK_SCOPE waiter. No production path selects this code.
//
// RDI is the structured scope mapping, RSI is the ActorSlot, RDX is the ARM
// scope plus-one and reserved word, RCX is the ARM scope generation, R8 is
// the owner authority, and R9 is the operation argument block. PARK and
// NOTIFY take the scope identity from the target in R9. CLEAR ignores RDI,
// RDX, RCX, and R8. R9 contains owner generation, actor generation, expected
// word, and a 32-byte target at offsets 0, 8, 16, and 24.
//
// The 264-byte authority holds the owner control, kind, registry root, owner
// identity, owner generation, owner digest, and six registry digests. The
// caller attests that it was created at bind time and that the private Go
// scopeRows binding is the generated row. The code compares these values; it
// does not compute a digest. It rejects any nonzero high byte of OwnerKind,
// even though the Go digest hashes only its low byte.
//
// REFUSED always precedes this call's first store. POSTWRITE_CORRUPT preserves
// ARM's target stores and represents the Go model's CORRUPT after publication.
// APPLIED returns the resulting waiter word, including for NOTIFY and CLEAR.
//
// The caller provides accessible, nonoverlapping mapping, slot, authority and
// argument ranges. It keeps scope identity, state and authority stable during
// each call. CompletionEpoch may change atomically. ARM and CLEAR do not
// overlap another operation on the slot. Its target remains stable after ARM
// until all PARK and NOTIFY calls finish. A NOTIFY retries at most once when a
// concurrent PARK changes the same ARMING word to PARKED. The model's mutex
// serializes that interleaving. This is not a scheduler or futex park.
const (
	TaskScopeWaitNativeRefusedV1          = 0
	TaskScopeWaitNativeAppliedV1          = 1
	TaskScopeWaitNativePostwriteCorruptV1 = 2

	TaskScopeWaitNativeReasonInvalidV1   = 1
	TaskScopeWaitNativeReasonStaleV1     = 2
	TaskScopeWaitNativeReasonCorruptV1   = 3
	TaskScopeWaitNativeReasonNotReadyV1  = 4
	TaskScopeWaitNativeReasonExhaustedV1 = 5

	TaskScopeWaitNativeMappingBytesV1   = 46153728
	TaskScopeWaitNativeOwnerOffsetV1    = 4096
	TaskScopeWaitNativeScopeOffsetV1    = 1052928
	TaskScopeWaitNativeOwnerRowBytesV1  = 256
	TaskScopeWaitNativeScopeRowBytesV1  = 320
	TaskScopeWaitNativeSlotBytesV1      = 512
	TaskScopeWaitNativeAuthorityBytesV1 = 264
	TaskScopeWaitNativeArgumentsBytesV1 = 56
	TaskScopeWaitNativeOwnerCountV1     = 4097
	TaskScopeWaitNativeRowsPerOwnerV1   = 32
	TaskScopeWaitNativeScopeRowCountV1  = 131104

	// TaskScopeWaitNativeCodeSHA256V1 pins the closed constructor output.
	TaskScopeWaitNativeCodeSHA256V1 = "8af75015a0fb724bf4dd9167c8bd8f84" +
		"1e1418bdfc6a5a28b09eff9044368823"
)

const (
	tswRegControlV1 = 0
	tswRegRootV1    = 8
	tswRegBytesV1   = 48
	tswRegOwnersV1  = 104
	tswRegPerV1     = 108
	tswRegRowsV1    = 112
	tswRegDigestsV1 = 144

	tswOwnControlV1 = 0
	tswOwnIDV1      = 8
	tswOwnGenV1     = 16
	tswOwnKindV1    = 120
	tswOwnDigestV1  = 192

	tswRowControlV1 = 0
	tswRowGenV1     = 8
	tswRowRefV1     = 32
	tswRowEpochV1   = 176

	tswSlotGenV1    = 0
	tswSlotWaitV1   = 96
	tswSlotFlagsV1  = 280
	tswSlotTargetV1 = 480

	tswAuthControlV1 = 0
	tswAuthKindV1    = 8
	tswAuthRootV1    = 16
	tswAuthIDV1      = 24
	tswAuthGenV1     = 32
	tswAuthDigestV1  = 40
	tswAuthRegsV1    = 72

	tswArgOwnerGenV1  = 0
	tswArgActorGenV1  = 8
	tswArgExpectedV1  = 16
	tswArgTargetV1    = 24
	tswArgTargetGenV1 = 32
	tswArgWaitGenV1   = 40
	tswArgEpochV1     = 48
)

// TaskScopeWaitNativeGeometryV1 exposes the offsets checked against actorsrt.
type TaskScopeWaitNativeGeometryV1 struct {
	RegistryControl, RegistryRoot, RegistryBytes, RegistryOwners   int
	RegistryPerOwner, RegistryRows, RegistryDigests                int
	OwnerControl, OwnerIdentity, OwnerGeneration, OwnerKind        int
	OwnerDigest, RowControl, RowGeneration, RowRef, RowEpoch       int
	SlotGeneration, SlotWaiter, SlotFlags, SlotTarget              int
	AuthControl, AuthKind, AuthRoot, AuthIdentity, AuthGeneration  int
	AuthDigest, AuthRegistryDigests                                int
	ArgOwnerGeneration, ArgActorGeneration, ArgExpected, ArgTarget int
}

// TaskScopeWaitNativeLayoutV1 returns the closed geometry.
func TaskScopeWaitNativeLayoutV1() TaskScopeWaitNativeGeometryV1 {
	return TaskScopeWaitNativeGeometryV1{
		RegistryControl: tswRegControlV1, RegistryRoot: tswRegRootV1,
		RegistryBytes: tswRegBytesV1, RegistryOwners: tswRegOwnersV1,
		RegistryPerOwner: tswRegPerV1, RegistryRows: tswRegRowsV1,
		RegistryDigests: tswRegDigestsV1, OwnerControl: tswOwnControlV1,
		OwnerIdentity: tswOwnIDV1, OwnerGeneration: tswOwnGenV1,
		OwnerKind: tswOwnKindV1, OwnerDigest: tswOwnDigestV1,
		RowControl: tswRowControlV1, RowGeneration: tswRowGenV1,
		RowRef: tswRowRefV1, RowEpoch: tswRowEpochV1,
		SlotGeneration: tswSlotGenV1, SlotWaiter: tswSlotWaitV1,
		SlotFlags: tswSlotFlagsV1, SlotTarget: tswSlotTargetV1,
		AuthControl: tswAuthControlV1, AuthKind: tswAuthKindV1,
		AuthRoot: tswAuthRootV1, AuthIdentity: tswAuthIDV1,
		AuthGeneration: tswAuthGenV1, AuthDigest: tswAuthDigestV1,
		AuthRegistryDigests: tswAuthRegsV1, ArgOwnerGeneration: tswArgOwnerGenV1,
		ArgActorGeneration: tswArgActorGenV1, ArgExpected: tswArgExpectedV1,
		ArgTarget: tswArgTargetV1,
	}
}

// TaskScopeWaitNativeCodeV1 has four 16-byte-aligned entry offsets.
type TaskScopeWaitNativeCodeV1 struct {
	Code         []byte
	ArmOffset    uint32
	ParkOffset   uint32
	NotifyOffset uint32
	ClearOffset  uint32
}

// BuildTaskScopeWaitNativeCodeV1 builds position-independent, closed code.
func BuildTaskScopeWaitNativeCodeV1() (TaskScopeWaitNativeCodeV1, error) {
	if tswAuthRegsV1+192 != TaskScopeWaitNativeAuthorityBytesV1 ||
		tswArgTargetV1+32 != TaskScopeWaitNativeArgumentsBytesV1 ||
		tswSlotTargetV1+32 != TaskScopeWaitNativeSlotBytesV1 ||
		TaskScopeWaitNativeOwnerCountV1*TaskScopeWaitNativeRowsPerOwnerV1 !=
			TaskScopeWaitNativeScopeRowCountV1 ||
		TaskScopeWaitNativeOwnerOffsetV1+TaskScopeWaitNativeOwnerCountV1*
			TaskScopeWaitNativeOwnerRowBytesV1 != TaskScopeWaitNativeScopeOffsetV1 {
		return TaskScopeWaitNativeCodeV1{}, fmt.Errorf("task scope wait: geometry changed")
	}
	e := &kernelTurnEmitterV2{}
	out := TaskScopeWaitNativeCodeV1{}
	for _, entry := range []struct {
		offset *uint32
		emit   func(*kernelTurnEmitterV2)
	}{
		{&out.ArmOffset, emitTaskScopeWaitNativeArmV1},
		{&out.ParkOffset, emitTaskScopeWaitNativeParkV1},
		{&out.NotifyOffset, emitTaskScopeWaitNativeNotifyV1},
		{&out.ClearOffset, emitTaskScopeWaitNativeClearV1},
	} {
		e.align16()
		*entry.offset = uint32(len(e.code))
		entry.emit(e)
	}
	for _, tail := range []struct {
		name   string
		reason uint32
	}{
		{"tsw.invalid", TaskScopeWaitNativeReasonInvalidV1},
		{"tsw.stale", TaskScopeWaitNativeReasonStaleV1},
		{"tsw.corrupt", TaskScopeWaitNativeReasonCorruptV1},
		{"tsw.notready", TaskScopeWaitNativeReasonNotReadyV1},
		{"tsw.exhausted", TaskScopeWaitNativeReasonExhaustedV1},
	} {
		e.label(tail.name)
		e.imm32(tRDX, tail.reason)
		asnXor32(e, tRAX)
		asnRet(e)
	}
	e.label("tsw.postwrite")
	e.imm32(tRDX, TaskScopeWaitNativeReasonCorruptV1)
	e.imm32(tRAX, TaskScopeWaitNativePostwriteCorruptV1)
	asnRet(e)
	code, err := e.finish()
	if err != nil {
		return TaskScopeWaitNativeCodeV1{}, err
	}
	out.Code = code
	return out, nil
}

// ValidateTaskScopeWaitNativeCodeV1 refuses altered bytes or entry offsets.
func ValidateTaskScopeWaitNativeCodeV1(candidate TaskScopeWaitNativeCodeV1) error {
	want, err := BuildTaskScopeWaitNativeCodeV1()
	if err != nil {
		return err
	}
	sum := sha256.Sum256(want.Code)
	if hex.EncodeToString(sum[:]) != TaskScopeWaitNativeCodeSHA256V1 {
		return fmt.Errorf("task scope wait: constructor digest differs from pin")
	}
	if !bytes.Equal(candidate.Code, want.Code) || candidate.ArmOffset != want.ArmOffset ||
		candidate.ParkOffset != want.ParkOffset ||
		candidate.NotifyOffset != want.NotifyOffset ||
		candidate.ClearOffset != want.ClearOffset {
		return fmt.Errorf("task scope wait: code or entry differs from constructor")
	}
	return nil
}

func tswPointerV1(e *kernelTurnEmitterV2, reg int, align, size int32) {
	asnTest(e, reg)
	e.jcc(ccE, "tsw.invalid")
	e.movRR(tRAX, reg)
	e.arith(4, true, tRAX, align-1)
	e.jcc(ccNE, "tsw.invalid")
	e.movRR(tRAX, reg)
	e.arith(0, true, tRAX, size)
	e.jcc(ccB, "tsw.invalid")
}

func tswPointersV1(e *kernelTurnEmitterV2, scope bool) {
	tswPointerV1(e, tRSI, 64, TaskScopeWaitNativeSlotBytesV1)
	tswPointerV1(e, tR9, 8, TaskScopeWaitNativeArgumentsBytesV1)
	if scope {
		tswPointerV1(e, tRDI, 4096, TaskScopeWaitNativeMappingBytesV1)
		tswPointerV1(e, tR8, 64, TaskScopeWaitNativeAuthorityBytesV1)
	}
}

func tswCmp32ImmV1(e *kernelTurnEmitterV2, base, disp int, value int32) {
	e.memory(0, false, []byte{0x81}, 7, base, disp)
	e.u32(uint32(value))
}

// On success R11 addresses the scope row. RDX and RCX retain the reference.
func emitTaskScopeWaitNativeAuthV1(e *kernelTurnEmitterV2, invalid, stale string) {
	e.movRR(tRAX, tRDX)
	e.shift(5, tRAX, 32)
	e.jcc(ccNE, invalid)
	e.movRR(tR10, tRDX)
	e.arith(5, true, tR10, 1)
	e.arith(7, true, tR10, TaskScopeWaitNativeScopeRowCountV1-1)
	e.jcc(ccA, invalid)
	e.movRR(tRAX, tRCX)
	e.arith(5, true, tRAX, 1)
	e.imm64(tR11, (uint64(1)<<56)-2)
	asnCmp(e, tRAX, tR11)
	e.jcc(ccA, invalid)

	e.load(tRAX, tRDI, tswRegControlV1)
	e.movRR(tR10, tRAX)
	e.arith(4, true, tR10, 0xffff)
	e.arith(7, true, tR10, 2)
	e.jcc(ccNE, stale)
	e.shift(5, tRAX, 16)
	e.jcc(ccE, stale)
	e.cmpRegMem(tRAX, tRDI, tswRegRootV1)
	e.jcc(ccNE, stale)
	e.cmpRegMem(tRAX, tR8, tswAuthRootV1)
	e.jcc(ccNE, stale)
	e.cmpMemImm(tRDI, tswRegBytesV1, TaskScopeWaitNativeMappingBytesV1)
	e.jcc(ccNE, stale)
	for _, pair := range [][2]int32{
		{tswRegOwnersV1, TaskScopeWaitNativeOwnerCountV1},
		{tswRegPerV1, TaskScopeWaitNativeRowsPerOwnerV1},
		{tswRegRowsV1, TaskScopeWaitNativeScopeRowCountV1},
	} {
		tswCmp32ImmV1(e, tRDI, int(pair[0]), pair[1])
		e.jcc(ccNE, stale)
	}
	for digest := 0; digest < 2; digest++ {
		base := tswRegDigestsV1 + 32*digest
		e.load(tRAX, tRDI, base)
		for word := 1; word < 4; word++ {
			e.orRegMem(tRAX, tRDI, base+8*word)
		}
		e.jcc(ccE, stale)
	}
	for word := 0; word < 24; word++ {
		e.load(tRAX, tRDI, tswRegDigestsV1+8*word)
		e.cmpRegMem(tRAX, tR8, tswAuthRegsV1+8*word)
		e.jcc(ccNE, stale)
	}

	// R10 is the zero-based owner ordinal; R11 addresses its owner record.
	e.movRR(tR10, tRDX)
	e.arith(5, true, tR10, 1)
	e.shift(5, tR10, 5)
	e.movRR(tR11, tR10)
	e.shift(4, tR11, 8)
	e.regOp(0x01, true, tR11, tRDI)
	e.arith(0, true, tR11, TaskScopeWaitNativeOwnerOffsetV1)
	e.load(tRAX, tR9, tswArgOwnerGenV1)
	asnTest(e, tRAX)
	e.jcc(ccE, stale)
	e.cmpRegMem(tRAX, tR11, tswOwnGenV1)
	e.jcc(ccNE, stale)
	e.cmpRegMem(tRAX, tR8, tswAuthGenV1)
	e.jcc(ccNE, stale)
	e.load(tRAX, tR11, tswOwnControlV1)
	e.cmpRegMem(tRAX, tR8, tswAuthControlV1)
	e.jcc(ccNE, stale)
	e.movRR(tR10, tRAX)
	e.arith(4, true, tR10, 0xffff)
	e.arith(7, true, tR10, 2)
	e.jcc(ccNE, stale)
	e.shift(5, tRAX, 16)
	e.jcc(ccE, stale)
	e.movRR(tRAX, tRDX)
	e.arith(5, true, tRAX, 1)
	e.shift(5, tRAX, 5)
	e.arith(0, true, tRAX, 1)
	e.cmpRegMem(tRAX, tR11, tswOwnIDV1)
	e.jcc(ccNE, stale)
	e.cmpRegMem(tRAX, tR8, tswAuthIDV1)
	e.jcc(ccNE, stale)
	e.load32(tRAX, tR11, tswOwnKindV1)
	asnTest(e, tRAX)
	e.jcc(ccE, stale)
	e.movRR(tR10, tRAX)
	e.shift(5, tR10, 8)
	e.jcc(ccNE, "tsw.stale")
	e.cmpRegMem(tRAX, tR8, tswAuthKindV1)
	e.jcc(ccNE, stale)
	for word := 0; word < 4; word++ {
		e.load(tRAX, tR11, tswOwnDigestV1+8*word)
		e.cmpRegMem(tRAX, tR8, tswAuthDigestV1+8*word)
		e.jcc(ccNE, stale)
	}

	e.movRR(tR10, tRDX)
	e.arith(5, true, tR10, 1)
	e.imul(tR11, tR10, TaskScopeWaitNativeScopeRowBytesV1)
	e.regOp(0x01, true, tR11, tRDI)
	e.arith(0, true, tR11, TaskScopeWaitNativeScopeOffsetV1)
	e.load(tRAX, tR11, tswRowControlV1)
	e.movRR(tR10, tRAX)
	e.shift(5, tR10, 8)
	asnCmp(e, tR10, tRCX)
	e.jcc(ccNE, stale)
	e.cmpRegMem(tRCX, tR11, tswRowGenV1)
	e.jcc(ccNE, stale)
	e.cmpRegMem(tRDX, tR11, tswRowRefV1)
	e.jcc(ccNE, stale)
	e.cmpRegMem(tRCX, tR11, tswRowRefV1+8)
	e.jcc(ccNE, stale)
	e.arith(4, true, tRAX, 0xf)
	e.arith(5, true, tRAX, 2)
	e.arith(7, true, tRAX, 2)
	e.jcc(ccA, stale)
}

func tswAppliedV1(e *kernelTurnEmitterV2, word int) {
	e.movRR(tRDX, word)
	e.imm32(tRAX, TaskScopeWaitNativeAppliedV1)
	asnRet(e)
}

// tswTargetEqualV1 compares all four target words without changing RDX/R11.
func tswTargetEqualV1(e *kernelTurnEmitterV2, failure string) {
	for offset := 0; offset < 32; offset += 8 {
		e.load(tRAX, tR9, tswArgTargetV1+offset)
		e.cmpRegMem(tRAX, tRSI, tswSlotTargetV1+offset)
		e.jcc(ccNE, failure)
	}
}

// tswExpectedV1 checks the low nibble and target waiter generation in RDX.
func tswExpectedV1(e *kernelTurnEmitterV2, low int32, failure string) {
	e.movRR(tRAX, tRDX)
	e.arith(4, true, tRAX, 0xf)
	e.arith(7, true, tRAX, low)
	e.jcc(ccNE, failure)
	e.movRR(tRAX, tRDX)
	e.shift(5, tRAX, 4)
	e.jcc(ccE, failure)
	e.cmpRegMem(tRAX, tR9, tswArgWaitGenV1)
	e.jcc(ccNE, failure)
}

// tswNotifyShapeV1 checks the model's helper, including a zero epoch allowance.
func tswNotifyShapeV1(e *kernelTurnEmitterV2, failure string) {
	tswTargetEqualV1(e, failure)
	e.cmpMem32Zero(tR9, tswArgTargetV1)
	e.jcc(ccE, failure)
	tswCmp32ImmV1(e, tR9, tswArgTargetV1+4, 3)
	e.jcc(ccNE, failure)
	e.cmpMemZero(tR9, tswArgTargetGenV1)
	e.jcc(ccE, failure)
	e.movRR(tRAX, tRDX)
	e.arith(4, true, tRAX, 0xf)
	e.arith(5, true, tRAX, 0xd)
	e.arith(7, true, tRAX, 1)
	e.jcc(ccA, failure)
	e.movRR(tRAX, tRDX)
	e.shift(5, tRAX, 4)
	e.jcc(ccE, failure)
	e.cmpRegMem(tRAX, tR9, tswArgWaitGenV1)
	e.jcc(ccNE, failure)
}

func tswNotifyCASV1(e *kernelTurnEmitterV2, failure string) {
	e.movRR(tR10, tRDX)
	e.arith(4, true, tR10, -4)
	e.arith(1, true, tR10, 3)
	e.movRR(tRAX, tRDX)
	e.lockCmpxchg(true, tRSI, tswSlotWaitV1, tR10)
	e.jcc(ccNE, failure)
	tswAppliedV1(e, tR10)
}

func emitTaskScopeWaitNativeArmV1(e *kernelTurnEmitterV2) {
	tswPointersV1(e, true)
	e.load(tRAX, tR9, tswArgActorGenV1)
	e.cmpRegMem(tRAX, tRSI, tswSlotGenV1)
	e.jcc(ccNE, "tsw.invalid")
	e.cmpMemZero(tRSI, tswSlotFlagsV1)
	e.jcc(ccNE, "tsw.invalid")
	emitTaskScopeWaitNativeAuthV1(e, "tsw.invalid", "tsw.stale")
	e.load(tRAX, tRSI, tswSlotWaitV1)
	asnTest(e, tRAX)
	e.jcc(ccE, "tsw.exhausted")
	e.movRR(tR10, tRAX)
	e.arith(4, true, tR10, 0xf)
	e.jcc(ccNE, "tsw.exhausted")
	e.movRR(tR10, tRAX)
	e.arith(0, true, tR10, 16)
	e.jcc(ccE, "tsw.exhausted")

	e.imm64(tR10, uint64(3)<<32)
	asnOr(e, tR10, tRDX)
	e.store(tRSI, tswSlotTargetV1, tR10)
	e.store(tRSI, tswSlotTargetV1+8, tRCX)
	e.movRR(tR10, tRAX)
	e.shift(5, tR10, 4)
	e.arith(0, true, tR10, 1)
	e.store(tRSI, tswSlotTargetV1+16, tR10)
	e.load(tR10, tR11, tswRowEpochV1)
	e.store(tRSI, tswSlotTargetV1+24, tR10)
	e.movRR(tR10, tRAX)
	e.arith(0, true, tR10, 0x1d)
	e.lockCmpxchg(true, tRSI, tswSlotWaitV1, tR10)
	e.jcc(ccNE, "tsw.postwrite")
	e.load(tRAX, tR11, tswRowEpochV1)
	e.cmpRegMem(tRAX, tRSI, tswSlotTargetV1+24)
	e.jcc(ccNE, "tsw.arm.changed")
	tswAppliedV1(e, tR10)
	e.label("tsw.arm.changed")
	e.movRR(tRAX, tR10)
	e.arith(1, true, tR10, 3)
	e.lockCmpxchg(true, tRSI, tswSlotWaitV1, tR10)
	e.jcc(ccNE, "tsw.postwrite")
	tswAppliedV1(e, tR10)
}

func emitTaskScopeWaitNativeParkV1(e *kernelTurnEmitterV2) {
	tswPointersV1(e, true)
	e.load32(tRDX, tR9, tswArgTargetV1)
	e.load(tRCX, tR9, tswArgTargetGenV1)
	emitTaskScopeWaitNativeAuthV1(e, "tsw.invalid", "tsw.stale")
	e.load(tRDX, tR9, tswArgExpectedV1)
	e.load(tRAX, tR11, tswRowEpochV1)
	e.cmpRegMem(tRAX, tR9, tswArgEpochV1)
	e.jcc(ccNE, "tsw.park.changed")
	tswExpectedV1(e, 0xd, "tsw.stale")
	e.cmpRegMem(tRDX, tRSI, tswSlotWaitV1)
	e.jcc(ccNE, "tsw.park.recheck")
	tswTargetEqualV1(e, "tsw.stale")
	e.movRR(tR10, tRDX)
	e.arith(4, true, tR10, -4)
	e.arith(1, true, tR10, 2)
	e.movRR(tRAX, tRDX)
	e.lockCmpxchg(true, tRSI, tswSlotWaitV1, tR10)
	e.jcc(ccNE, "tsw.corrupt")
	tswAppliedV1(e, tR10)
	e.label("tsw.park.recheck")
	e.load(tRAX, tR11, tswRowEpochV1)
	e.cmpRegMem(tRAX, tR9, tswArgEpochV1)
	e.jcc(ccE, "tsw.stale")
	e.label("tsw.park.changed")
	e.cmpRegMem(tRDX, tRSI, tswSlotWaitV1)
	e.jcc(ccNE, "tsw.corrupt")
	tswNotifyShapeV1(e, "tsw.corrupt")
	tswNotifyCASV1(e, "tsw.corrupt")
}

func emitTaskScopeWaitNativeNotifyV1(e *kernelTurnEmitterV2) {
	tswPointersV1(e, true)
	e.load32(tRDX, tR9, tswArgTargetV1)
	e.load(tRCX, tR9, tswArgTargetGenV1)
	emitTaskScopeWaitNativeAuthV1(e, "tsw.notready", "tsw.notready")
	e.load(tRAX, tR11, tswRowEpochV1)
	e.cmpRegMem(tRAX, tR9, tswArgEpochV1)
	e.jcc(ccE, "tsw.notready")
	e.load(tRDX, tRSI, tswSlotWaitV1)
	tswNotifyShapeV1(e, "tsw.stale")
	tswNotifyCASV1(e, "tsw.notify.retry")
	e.label("tsw.notify.retry")
	// Only the same generation's ARMING-to-PARKED edge is retryable.
	e.movRR(tR10, tRDX)
	e.arith(4, true, tR10, 0xf)
	e.arith(7, true, tR10, 0xd)
	e.jcc(ccNE, "tsw.stale")
	e.movRR(tR10, tRDX)
	e.arith(0, true, tR10, 1)
	asnCmp(e, tRAX, tR10)
	e.jcc(ccNE, "tsw.stale")
	e.movRR(tRDX, tRAX)
	tswNotifyShapeV1(e, "tsw.stale")
	e.load(tRAX, tR11, tswRowEpochV1)
	e.cmpRegMem(tRAX, tR9, tswArgEpochV1)
	e.jcc(ccE, "tsw.notready")
	tswNotifyCASV1(e, "tsw.stale")
}

func emitTaskScopeWaitNativeClearV1(e *kernelTurnEmitterV2) {
	tswPointersV1(e, false)
	e.load(tRDX, tR9, tswArgExpectedV1)
	e.cmpRegMem(tRDX, tRSI, tswSlotWaitV1)
	e.jcc(ccNE, "tsw.invalid")
	tswTargetEqualV1(e, "tsw.invalid")
	tswExpectedV1(e, 0xf, "tsw.stale")
	e.movRR(tR10, tRDX)
	e.arith(4, true, tR10, -16)
	e.movRR(tRAX, tRDX)
	e.lockCmpxchg(true, tRSI, tswSlotWaitV1, tR10)
	e.jcc(ccNE, "tsw.corrupt")
	for offset := 0; offset < 32; offset += 8 {
		e.storeImm(true, tRSI, tswSlotTargetV1+offset, 0)
	}
	tswAppliedV1(e, tR10)
}
