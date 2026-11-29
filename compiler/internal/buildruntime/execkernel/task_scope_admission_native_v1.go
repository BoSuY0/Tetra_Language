package execkernel

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// Task scope admission V1 native operations (V1-066C narrow).
//
// This Code is unselected. No object, linker, startup or provider path
// selects it. It mirrors three operations of the actorsrt Go model
// StructuredConcurrencyRuntimeV1 over the generated structured scope mapping:
//
//   - ADMISSION_ACQUIRE is AcquireScopeAdmissionV1: OPEN, count < 4127 and
//     not closed become count+1.
//   - ADMISSION_RELEASE is ReleaseScopeAdmissionV1: OPEN, CANCELING or
//     DRAINING with count > 0 become count-1, and the closed bit is kept.
//   - CLOSE_BEGIN is BeginScopeCloseV1: OPEN or CANCELING set the admission
//     closed bit, the tree credit closed bit and DRAINING with the merged
//     cause, and advance CompletionEpoch once when a cause opens a cancel.
//
// The admission word is the linearization point. Every entry changes it with
// one LOCK CMPXCHG, and CLOSE_BEGIN stores CompletionEpoch, the tree credit
// word and the control word only after its CAS won. Every refusal precedes
// the first store.
//
// The Go model checks the owner contract digest with SHA-256. Native Code
// cannot hash, so the caller passes a 264-byte owner authority block that the
// Go owner built at bind time (owner control, kind, identity, generation, the
// contract digest and copies of the registry root generation and the six
// registry digests), which are every input of that digest. The Code requires
// the mapped rows to equal that block. The block is trust-bound caller input.
//
// Go-private state stays with the Go owner and is caller-asserted: the
// receipt map and nextReceipt (ACQUIRE and RELEASE), and the bound scope row
// pointer table.
//
// Every entry is a SysV leaf that touches only RAX, RCX, RDX, RSI, RDI and
// R8-R11, never the stack. Entry arguments:
//
//	ACQUIRE, RELEASE(RDI mapping, RSI plus_one|reserved<<32, RDX generation,
//	    RCX owner generation, R8 authority block)
//	CLOSE_BEGIN(the same, R9 cause)
//
// Returns RAX = status and RDX = word:
//
//   - REFUSED (0): RDX = the refusal reason, the Go model error class.
//   - APPLIED (1): the CAS won; RDX = the published admission word.
//   - LOST (2): the admission CAS lost; RDX = the observed admission word.
//     CLOSE_BEGIN also reports LOST without a store when an OPEN or
//     CANCELING row already holds a closed admission word: a peer close is
//     between its CAS and its DRAINING store. The Go model mutex hides that
//     state, so the model never observes it.
const (
	TaskScopeAdmissionNativeRefusedV1 = 0
	TaskScopeAdmissionNativeAppliedV1 = 1
	TaskScopeAdmissionNativeLostV1    = 2

	TaskScopeAdmissionNativeReasonInvalidV1   = 1
	TaskScopeAdmissionNativeReasonStaleV1     = 2
	TaskScopeAdmissionNativeReasonCorruptV1   = 3
	TaskScopeAdmissionNativeReasonClosedV1    = 4
	TaskScopeAdmissionNativeReasonExhaustedV1 = 5

	TaskScopeAdmissionNativeMappingBytesV1   = 46153728
	TaskScopeAdmissionNativeOwnerOffsetV1    = 4096
	TaskScopeAdmissionNativeScopeOffsetV1    = 1052928
	TaskScopeAdmissionNativeOwnerRowBytesV1  = 256
	TaskScopeAdmissionNativeScopeRowBytesV1  = 320
	TaskScopeAdmissionNativeAuthorityBytesV1 = 264
	TaskScopeAdmissionNativeMaxCountV1       = 4127
	TaskScopeAdmissionNativeOwnerCountV1     = 4097
	TaskScopeAdmissionNativeRowsPerOwnerV1   = 32
	TaskScopeAdmissionNativeScopeRowCountV1  = 131104

	// TaskScopeAdmissionNativeCodeSHA256V1 pins the closed constructor output.
	TaskScopeAdmissionNativeCodeSHA256V1 = "7bf865294bac6a99df6031457b4c8d86" +
		"dad0a4351dbe09dcb6a7d269685c505e"
)

// Registry, owner, scope row and authority block field offsets. The actorsrt
// differential test proves them equal to the generated Go layout.
const (
	tsaxRegControlV1      = 0
	tsaxRegRootV1         = 8
	tsaxRegMappingBytesV1 = 48
	tsaxRegOwnerCountV1   = 104
	tsaxRegPerOwnerV1     = 108
	tsaxRegRowCountV1     = 112
	tsaxRegDigestsV1      = 144

	tsaxOwnControlV1    = 0
	tsaxOwnIdentityV1   = 8
	tsaxOwnGenerationV1 = 16
	tsaxOwnKindV1       = 120
	tsaxOwnDigestV1     = 192

	tsaxRowControlV1    = 0
	tsaxRowGenerationV1 = 8
	tsaxRowAdmissionV1  = 16
	tsaxRowSelfRefV1    = 32
	tsaxRowCreditV1     = 164
	tsaxRowEpochV1      = 176

	tsaxAuthControlV1    = 0
	tsaxAuthKindV1       = 8
	tsaxAuthRootV1       = 16
	tsaxAuthIdentityV1   = 24
	tsaxAuthGenerationV1 = 32
	tsaxAuthDigestV1     = 40
	tsaxAuthRegistryV1   = 72

	tsaxGenerationMaxV1 = uint64(1)<<56 - 1
)

// TaskScopeAdmissionNativeGeometryV1 names every offset the Code reads or
// writes so a test can compare it with the generated layout.
type TaskScopeAdmissionNativeGeometryV1 struct {
	RegistryControl, RegistryRoot, RegistryMappingBytes       int
	RegistryOwnerCount, RegistryPerOwner, RegistryRowCount    int
	RegistryDigests                                           int
	OwnerControl, OwnerIdentity, OwnerGeneration, OwnerKind   int
	OwnerDigest                                               int
	RowControl, RowGeneration, RowAdmission, RowSelfRef       int
	RowCredit, RowCompletionEpoch                             int
	AuthControl, AuthKind, AuthRoot, AuthIdentity, AuthDigest int
	AuthGeneration, AuthRegistryDigests                       int
}

func TaskScopeAdmissionNativeLayoutV1() TaskScopeAdmissionNativeGeometryV1 {
	return TaskScopeAdmissionNativeGeometryV1{
		RegistryControl: tsaxRegControlV1, RegistryRoot: tsaxRegRootV1,
		RegistryMappingBytes: tsaxRegMappingBytesV1, RegistryOwnerCount: tsaxRegOwnerCountV1,
		RegistryPerOwner: tsaxRegPerOwnerV1, RegistryRowCount: tsaxRegRowCountV1,
		RegistryDigests: tsaxRegDigestsV1,
		OwnerControl:    tsaxOwnControlV1, OwnerIdentity: tsaxOwnIdentityV1,
		OwnerGeneration: tsaxOwnGenerationV1, OwnerKind: tsaxOwnKindV1,
		OwnerDigest: tsaxOwnDigestV1,
		RowControl:  tsaxRowControlV1, RowGeneration: tsaxRowGenerationV1,
		RowAdmission: tsaxRowAdmissionV1, RowSelfRef: tsaxRowSelfRefV1,
		RowCredit: tsaxRowCreditV1, RowCompletionEpoch: tsaxRowEpochV1,
		AuthControl: tsaxAuthControlV1, AuthKind: tsaxAuthKindV1, AuthRoot: tsaxAuthRootV1,
		AuthIdentity: tsaxAuthIdentityV1, AuthDigest: tsaxAuthDigestV1,
		AuthGeneration:      tsaxAuthGenerationV1,
		AuthRegistryDigests: tsaxAuthRegistryV1,
	}
}

// TaskScopeAdmissionNativeCodeV1 is position-independent Code with
// label-relative rel32 branches only. It has no symbol, import, relocation,
// call or indirect branch.
type TaskScopeAdmissionNativeCodeV1 struct {
	Code             []byte
	AcquireOffset    uint32
	ReleaseOffset    uint32
	CloseBeginOffset uint32
}

// BuildTaskScopeAdmissionNativeCodeV1 is the closed constructor.
func BuildTaskScopeAdmissionNativeCodeV1() (TaskScopeAdmissionNativeCodeV1, error) {
	if tsaxRegDigestsV1+192 != 336 || tsaxOwnDigestV1+32+32 !=
		TaskScopeAdmissionNativeOwnerRowBytesV1 ||
		tsaxAuthRegistryV1+192 != TaskScopeAdmissionNativeAuthorityBytesV1 ||
		TaskScopeAdmissionNativeOwnerOffsetV1+TaskScopeAdmissionNativeOwnerCountV1*
			TaskScopeAdmissionNativeOwnerRowBytesV1 != TaskScopeAdmissionNativeScopeOffsetV1 ||
		TaskScopeAdmissionNativeOwnerCountV1*TaskScopeAdmissionNativeRowsPerOwnerV1 !=
			TaskScopeAdmissionNativeScopeRowCountV1 {
		return TaskScopeAdmissionNativeCodeV1{}, fmt.Errorf(
			"task scope admission native: closed geometry changed")
	}
	e := &kernelTurnEmitterV2{}
	result := TaskScopeAdmissionNativeCodeV1{}
	entry := func(offset *uint32, emit func(*kernelTurnEmitterV2)) {
		e.align16()
		*offset = uint32(len(e.code))
		emit(e)
	}
	entry(&result.AcquireOffset, emitTaskScopeAdmissionNativeAcquireV1)
	entry(&result.ReleaseOffset, emitTaskScopeAdmissionNativeReleaseV1)
	entry(&result.CloseBeginOffset, emitTaskScopeAdmissionNativeCloseBeginV1)
	e.align16()
	for _, tail := range []struct {
		label  string
		reason uint32
	}{
		{"tsax.invalid", TaskScopeAdmissionNativeReasonInvalidV1},
		{"tsax.stale", TaskScopeAdmissionNativeReasonStaleV1},
		{"tsax.corrupt", TaskScopeAdmissionNativeReasonCorruptV1},
		{"tsax.closed", TaskScopeAdmissionNativeReasonClosedV1},
		{"tsax.exhausted", TaskScopeAdmissionNativeReasonExhaustedV1},
	} {
		e.label(tail.label)
		e.imm32(tRDX, tail.reason)
		asnXor32(e, tRAX)
		asnRet(e)
	}
	e.label("tsax.lost")
	e.movRR(tRDX, tRAX)
	e.imm32(tRAX, TaskScopeAdmissionNativeLostV1)
	asnRet(e)
	code, err := e.finish()
	if err != nil {
		return TaskScopeAdmissionNativeCodeV1{}, err
	}
	result.Code = code
	return result, nil
}

// ValidateTaskScopeAdmissionNativeCodeV1 compares every byte and offset with
// the closed constructor and the pinned digest. Selection stays refused.
func ValidateTaskScopeAdmissionNativeCodeV1(candidate TaskScopeAdmissionNativeCodeV1) error {
	want, err := BuildTaskScopeAdmissionNativeCodeV1()
	if err != nil {
		return err
	}
	sum := sha256.Sum256(want.Code)
	if hex.EncodeToString(sum[:]) != TaskScopeAdmissionNativeCodeSHA256V1 {
		return fmt.Errorf("task scope admission native Code digest differs from the pin")
	}
	if !bytes.Equal(candidate.Code, want.Code) ||
		candidate.AcquireOffset != want.AcquireOffset ||
		candidate.ReleaseOffset != want.ReleaseOffset ||
		candidate.CloseBeginOffset != want.CloseBeginOffset {
		return fmt.Errorf("task scope admission native Code differs from the closed constructor")
	}
	return nil
}

func tsaxAddV1(e *kernelTurnEmitterV2, dst, src int) { e.regOp(0x01, true, dst, src) }

// tsaxAppliedV1 returns APPLIED with RDX = reg.
func tsaxAppliedV1(e *kernelTurnEmitterV2, reg int) {
	e.movRR(tRDX, reg)
	e.imm32(tRAX, TaskScopeAdmissionNativeAppliedV1)
	asnRet(e)
}

// tsaxCmpMem32ImmV1 emits cmp dword [base+disp], imm32.
func tsaxCmpMem32ImmV1(e *kernelTurnEmitterV2, base, disp int, value int32) {
	e.memory(0, false, []byte{0x81}, 7, base, disp)
	e.u32(uint32(value))
}

// tsaxPointerCheckV1 refuses reg == 0, reg off the alignment, or an extent
// that wraps the address space. It clobbers RAX.
func tsaxPointerCheckV1(e *kernelTurnEmitterV2, reg int, align, extent int32) {
	asnTest(e, reg)
	e.jcc(ccE, "tsax.invalid")
	e.movRR(tRAX, reg)
	e.arith(4, true, tRAX, align-1)
	e.jcc(ccNE, "tsax.invalid")
	e.movRR(tRAX, reg)
	e.arith(0, true, tRAX, extent)
	e.jcc(ccB, "tsax.invalid")
}

// emitTaskScopeAdmissionNativeAuthV1 is decodeScopeRefV1 plus
// authScopeLockedV1 with the owner digest replaced by the authority block.
// States first..first+count-1 are allowed (OPEN is 2). On success R11 is
// RDI + ordinal*320, RAX is the scope control word, RCX is state-2, and RDI,
// R8 and R9 are unchanged. It clobbers RSI, RDX and R10.
func emitTaskScopeAdmissionNativeAuthV1(e *kernelTurnEmitterV2, count int32) {
	tsaxPointerCheckV1(e, tRDI, 4096, TaskScopeAdmissionNativeMappingBytesV1)
	tsaxPointerCheckV1(e, tR8, 64, TaskScopeAdmissionNativeAuthorityBytesV1)
	// decodeScopeRefV1: reserved zero, plus_one 1..131104, generation 1..2^56-1.
	e.movRR(tRAX, tRSI)
	e.shift(5, tRAX, 32)
	e.jcc(ccNE, "tsax.invalid")
	e.movRR(tRAX, tRSI)
	e.arith(5, true, tRAX, 1)
	e.arith(7, true, tRAX, TaskScopeAdmissionNativeScopeRowCountV1-1)
	e.jcc(ccA, "tsax.invalid")
	e.movRR(tR10, tRAX)
	e.movRR(tRAX, tRDX)
	e.arith(5, true, tRAX, 1)
	e.imm64(tR11, tsaxGenerationMaxV1-1)
	asnCmp(e, tRAX, tR11)
	e.jcc(ccA, "tsax.invalid")
	// validateRegistryLockedV1 and the registry inputs of the owner digest.
	e.load(tRAX, tRDI, tsaxRegControlV1)
	e.mov32RR(tR11, tRAX)
	e.arith(4, false, tR11, 0xffff)
	e.arith(7, false, tR11, 2)
	e.jcc(ccNE, "tsax.stale")
	e.shift(5, tRAX, 16)
	e.jcc(ccE, "tsax.stale")
	e.cmpRegMem(tRAX, tRDI, tsaxRegRootV1)
	e.jcc(ccNE, "tsax.stale")
	e.cmpRegMem(tRAX, tR8, tsaxAuthRootV1)
	e.jcc(ccNE, "tsax.stale")
	e.cmpMemImm(tRDI, tsaxRegMappingBytesV1, TaskScopeAdmissionNativeMappingBytesV1)
	e.jcc(ccNE, "tsax.stale")
	for _, check := range [][2]int32{
		{tsaxRegOwnerCountV1, TaskScopeAdmissionNativeOwnerCountV1},
		{tsaxRegPerOwnerV1, TaskScopeAdmissionNativeRowsPerOwnerV1},
		{tsaxRegRowCountV1, TaskScopeAdmissionNativeScopeRowCountV1},
	} {
		tsaxCmpMem32ImmV1(e, tRDI, int(check[0]), check[1])
		e.jcc(ccNE, "tsax.stale")
	}
	for digest := 0; digest < 2; digest++ {
		base := tsaxRegDigestsV1 + 32*digest
		e.load(tRAX, tRDI, base)
		for word := 1; word < 4; word++ {
			e.orRegMem(tRAX, tRDI, base+8*word)
		}
		e.jcc(ccE, "tsax.stale")
	}
	for word := 0; word < 24; word++ {
		e.load(tRAX, tRDI, tsaxRegDigestsV1+8*word)
		e.cmpRegMem(tRAX, tR8, tsaxAuthRegistryV1+8*word)
		e.jcc(ccNE, "tsax.stale")
	}
	// authOwnerLockedV1: R11 = RDI + owner*256, the owner row at disp 4096.
	e.movRR(tR11, tR10)
	e.shift(5, tR11, 5)
	e.shift(4, tR11, 8)
	tsaxAddV1(e, tR11, tRDI)
	own := TaskScopeAdmissionNativeOwnerOffsetV1
	asnTest(e, tRCX)
	e.jcc(ccE, "tsax.stale")
	e.cmpRegMem(tRCX, tR11, own+tsaxOwnGenerationV1)
	e.jcc(ccNE, "tsax.stale")
	e.cmpRegMem(tRCX, tR8, tsaxAuthGenerationV1)
	e.jcc(ccNE, "tsax.stale")
	e.load(tRCX, tR11, own+tsaxOwnControlV1)
	e.cmpRegMem(tRCX, tR8, tsaxAuthControlV1)
	e.jcc(ccNE, "tsax.stale")
	e.mov32RR(tRAX, tRCX)
	e.arith(4, false, tRAX, 0xffff)
	e.arith(7, false, tRAX, 2)
	e.jcc(ccNE, "tsax.stale")
	e.shift(5, tRCX, 16)
	e.jcc(ccE, "tsax.stale")
	e.movRR(tRCX, tR10)
	e.shift(5, tRCX, 5)
	e.arith(0, true, tRCX, 1)
	e.cmpRegMem(tRCX, tR11, own+tsaxOwnIdentityV1)
	e.jcc(ccNE, "tsax.stale")
	e.cmpRegMem(tRCX, tR8, tsaxAuthIdentityV1)
	e.jcc(ccNE, "tsax.stale")
	e.load32(tRCX, tR11, own+tsaxOwnKindV1)
	asnTest(e, tRCX)
	e.jcc(ccE, "tsax.stale")
	e.cmpRegMem(tRCX, tR8, tsaxAuthKindV1)
	e.jcc(ccNE, "tsax.stale")
	for word := 0; word < 4; word++ {
		e.load(tRCX, tR11, own+tsaxOwnDigestV1+8*word)
		e.cmpRegMem(tRCX, tR8, tsaxAuthDigestV1+8*word)
		e.jcc(ccNE, "tsax.stale")
	}
	// The scope row: R11 = RDI + ordinal*320, the row at disp 1052928.
	e.imul(tR11, tR10, TaskScopeAdmissionNativeScopeRowBytesV1)
	tsaxAddV1(e, tR11, tRDI)
	row := TaskScopeAdmissionNativeScopeOffsetV1
	e.load(tRAX, tR11, row+tsaxRowControlV1)
	e.movRR(tRCX, tRAX)
	e.shift(5, tRCX, 8)
	asnCmp(e, tRCX, tRDX)
	e.jcc(ccNE, "tsax.stale")
	e.cmpRegMem(tRDX, tR11, row+tsaxRowGenerationV1)
	e.jcc(ccNE, "tsax.stale")
	e.cmpRegMem(tRSI, tR11, row+tsaxRowSelfRefV1)
	e.jcc(ccNE, "tsax.stale")
	e.cmpRegMem(tRDX, tR11, row+tsaxRowSelfRefV1+8)
	e.jcc(ccNE, "tsax.stale")
	e.mov32RR(tRCX, tRAX)
	e.arith(4, false, tRCX, 0xf)
	e.arith(5, false, tRCX, 2)
	e.arith(7, false, tRCX, count-1)
	e.jcc(ccA, "tsax.stale")
}

// tsaxAdmissionCheckV1 loads the admission word into RAX and refuses
// CORRUPT unless only bit 63 and the low 16 bits may be set. It clobbers R10.
func tsaxAdmissionCheckV1(e *kernelTurnEmitterV2) {
	e.load(tRAX, tR11, TaskScopeAdmissionNativeScopeOffsetV1+tsaxRowAdmissionV1)
	e.movRR(tR10, tRAX)
	e.shift(4, tR10, 1)
	e.shift(5, tR10, 17)
	e.jcc(ccNE, "tsax.corrupt")
}

func tsaxAdmissionCASV1(e *kernelTurnEmitterV2, next int) {
	e.lockCmpxchg(true, tR11, TaskScopeAdmissionNativeScopeOffsetV1+tsaxRowAdmissionV1, next)
	e.jcc(ccNE, "tsax.lost")
}

// emitTaskScopeAdmissionNativeAcquireV1 is acquireAdmissionLockedV1 with the
// receipt record left to the Go owner.
func emitTaskScopeAdmissionNativeAcquireV1(e *kernelTurnEmitterV2) {
	emitTaskScopeAdmissionNativeAuthV1(e, 1)
	tsaxAdmissionCheckV1(e)
	e.movRR(tR10, tRAX)
	e.shift(5, tR10, 63)
	e.jcc(ccNE, "tsax.closed")
	e.arith(7, true, tRAX, TaskScopeAdmissionNativeMaxCountV1)
	e.jcc(ccAE, "tsax.exhausted")
	e.movRR(tR10, tRAX)
	e.arith(0, true, tR10, 1)
	tsaxAdmissionCASV1(e, tR10)
	tsaxAppliedV1(e, tR10)
}

// emitTaskScopeAdmissionNativeReleaseV1 is releaseAdmissionLockedV1 after
// the Go owner matched the receipt.
func emitTaskScopeAdmissionNativeReleaseV1(e *kernelTurnEmitterV2) {
	emitTaskScopeAdmissionNativeAuthV1(e, 3)
	tsaxAdmissionCheckV1(e)
	e.mov32RR(tR10, tRAX)
	e.arith(4, false, tR10, 0xffff)
	e.jcc(ccE, "tsax.corrupt")
	e.movRR(tR10, tRAX)
	e.arith(5, true, tR10, 1)
	tsaxAdmissionCASV1(e, tR10)
	tsaxAppliedV1(e, tR10)
}

// emitTaskScopeAdmissionNativeCloseBeginV1 is BeginScopeCloseV1. The model's
// transient CANCELING store is overwritten by DRAINING in the same locked
// call, so the Code stores only the final control word.
func emitTaskScopeAdmissionNativeCloseBeginV1(e *kernelTurnEmitterV2) {
	e.movRR(tRAX, tR9)
	e.arith(7, true, tRAX, 15)
	e.jcc(ccA, "tsax.invalid")
	emitTaskScopeAdmissionNativeAuthV1(e, 2)
	row := TaskScopeAdmissionNativeScopeOffsetV1
	// cause = old cause when nonzero, else the argument.
	e.movRR(tRSI, tRAX)
	e.movRR(tRDX, tRAX)
	e.shift(5, tRDX, 4)
	e.arith(4, true, tRDX, 0xf)
	e.jcc(ccE, "close.cause")
	e.movRR(tR9, tRDX)
	e.label("close.cause")
	tsaxAdmissionCheckV1(e)
	// RDX = 1 when a cause cancels an OPEN row and CompletionEpoch advances.
	e.load(tR8, tR11, row+tsaxRowEpochV1)
	asnXor32(e, tRDX)
	asnTest(e, tR9)
	e.jcc(ccE, "close.epoch")
	asnTest(e, tRCX)
	e.jcc(ccNE, "close.epoch")
	e.movRR(tR10, tR8)
	e.arith(7, true, tR10, -1)
	e.jcc(ccE, "tsax.exhausted")
	e.imm32(tRDX, 1)
	e.label("close.epoch")
	e.movRR(tR10, tRAX)
	e.shift(5, tR10, 63)
	e.jcc(ccNE, "tsax.lost")
	e.imm32(tR10, 1)
	e.shift(4, tR10, 63)
	asnOr(e, tR10, tRAX)
	tsaxAdmissionCASV1(e, tR10)
	asnTest(e, tRDX)
	e.jcc(ccE, "close.credit")
	e.arith(0, true, tR8, 1)
	e.store(tR11, row+tsaxRowEpochV1, tR8)
	e.label("close.credit")
	e.load32(tRAX, tR11, row+tsaxRowCreditV1)
	e.arith(1, false, tRAX, -1<<31)
	e.store32(tR11, row+tsaxRowCreditV1, tRAX)
	e.arith(4, true, tRSI, -256)
	e.movRR(tRCX, tR9)
	e.shift(4, tRCX, 4)
	asnOr(e, tRSI, tRCX)
	e.arith(1, true, tRSI, 4)
	e.store(tR11, row+tsaxRowControlV1, tRSI)
	tsaxAppliedV1(e, tR10)
}
