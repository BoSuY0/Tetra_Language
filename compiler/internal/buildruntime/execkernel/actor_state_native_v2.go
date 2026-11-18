package execkernel

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"

	"tetra_language/compiler/internal/buildruntime/trustedunits"
)

// Actor state V2 native operations (V1-063B).
//
// This Code is unselected. No object, linker, startup or provider path
// selects it. It ports the typed Actor state operations of the Go model
// actorsrt/actor_state_v2.go over the 896-byte ACTOR_TASK record: the
// STATE_PUBLISH construction with its rollback, the STATE_BORROW and
// STATE_INOUT handle validation, and the STATE_DROP terminal release in
// reverse field order. Owned-region control CASes go through the embedded
// composite OWNED_STATE and OWNED_ROLLBACK entries; the owner digest goes
// through the embedded owned SHA-256 Code.
//
// Every model step outside the record is an indirect call through the
// caller's environment stub table: the ledger charge and release, the
// allocator, the provider drop protocol, the arena and domain close, the
// activation ticket and the open-slot count. The Code never dereferences
// provider memory. Every entry is SysV:
//
//	PUBLISH(RDI mapping base, RSI ordinal, RDX publish block, RCX env)
//	BORROW(RDI, RSI, RDX borrow block, RCX env)
//	INOUT(RDI, RSI, RDX inout block, RCX env)
//	DROP(RDI, RSI, RDX drop block, RCX env)
//
// RAX returns the route and RDX the route value:
//
//   - REFUSED (0): a precondition failed before any record or stub write.
//   - DONE (1): PUBLISH, BORROW and INOUT return the state root; DROP
//     returns 1 when the injected AFTER_FIRST_FIELD fault fired, else 0.
//   - CORRUPT (2): a lost CAS, a stub failure inside rollback or a SHA-256
//     failure after a write. The caller must fail-stop.
//   - ROLLED_BACK (3): PUBLISH rolled the foundation back. RDX is the fault
//     point (1..4) or 0x10|stub for a ledger or capacity failure.
//   - FAILED (4): a provider stub failed where the model returns without
//     rollback. RDX is the stub index.
//
// RBX, RBP, R12..R15, RSP and DF are preserved.
const (
	ActorStateNativeRefusedV2    = 0
	ActorStateNativeDoneV2       = 1
	ActorStateNativeCorruptV2    = 2
	ActorStateNativeRolledBackV2 = 3
	ActorStateNativeFailedV2     = 4

	// ActorStateNativeCodeSHA256V2 pins the closed constructor output.
	ActorStateNativeCodeSHA256V2 = "f1b366a296c5497707fb9a607be8db71" +
		"0a961d4f6fad68ac3c6ad770356d2c14"
)

// Stub indices. Each stub is a SysV function returning RAX = 0 on success.
//
//	DOMAIN_CHECK(ordinal, generation, domain, authority)
//	CHARGE(requested)                     ledger ReserveDynamic
//	ALLOC(requested, alignment, domain, authority, out40) 0 OK, 1 capacity
//	WRITE(payload, token, offset, source, length)
//	DROP_BEGIN(payload, token, domain, authority)
//	ZERO_RANGE(payload, token, domain, authority, offset, bytes)
//	ZERO_ALL(payload, token, domain, authority, requested)
//	DROP_FINISH(payload, token, domain, authority)
//	RELEASE(requested)                    ledger ReleaseDynamic
//	CLOSE(ordinal, generation, domain, authority) arena and domain close
//	TICKET(ordinal, generation)           unbind a DORMANT activation ticket
//	SLOT_RELEASE(ordinal, generation)     open-slot count decrement
//	READ(payload, token, offset, destination, length)
const (
	ActorStateNativeStubDomainCheckV2 = iota
	ActorStateNativeStubChargeV2
	ActorStateNativeStubAllocV2
	ActorStateNativeStubWriteV2
	ActorStateNativeStubDropBeginV2
	ActorStateNativeStubZeroRangeV2
	ActorStateNativeStubZeroAllV2
	ActorStateNativeStubDropFinishV2
	ActorStateNativeStubReleaseV2
	ActorStateNativeStubCloseV2
	ActorStateNativeStubTicketV2
	ActorStateNativeStubSlotReleaseV2
	ActorStateNativeStubReadV2
	ActorStateNativeStubCountV2
)

// Environment block (RCX). It replaces the Go owner's descriptor map entry:
// the runtime descriptor digest is a JSON digest native Code cannot
// recompute, so the caller binds it statically here.
const (
	ActorStateNativeEnvRuntimeDigestV2 = 0
	ActorStateNativeEnvStateDigestV2   = 32
	ActorStateNativeEnvStateBytesV2    = 64
	ActorStateNativeEnvAlignmentV2     = 72
	ActorStateNativeEnvDropCountV2     = 80
	ActorStateNativeEnvDropFieldsV2    = 88 // pointer to {offset, bytes} pairs
	ActorStateNativeEnvStubsV2         = 96
	ActorStateNativeEnvBytesV2         = 200
	ActorStateNativeDropFieldMaxV2     = 64
)

// Handle (80 bytes) at offset 0 of the BORROW, INOUT and DROP blocks and at
// ActorStateNativePublishHandleV2 of the publish block.
const (
	ActorStateNativeHandleOrdinalV2    = 0
	ActorStateNativeHandleGenerationV2 = 8
	ActorStateNativeHandleRootV2       = 16
	ActorStateNativeHandleTokenV2      = 24
	ActorStateNativeHandleBytesV2      = 32
	ActorStateNativeHandleDigestV2     = 40
	ActorStateNativeHandleMoveCountV2  = 72
	ActorStateNativeHandleSizeV2       = 80
)

// Operation blocks (RDX).
const (
	ActorStateNativePublishGenerationV2 = 0
	ActorStateNativePublishDomainV2     = 8
	ActorStateNativePublishAuthorityV2  = 16
	ActorStateNativePublishFaultV2      = 24
	ActorStateNativePublishInitialV2    = 32
	ActorStateNativePublishAllocationV2 = 40
	ActorStateNativePublishHandleV2     = 80
	ActorStateNativePublishBytesV2      = 160

	ActorStateNativeBorrowDestinationV2 = 80
	ActorStateNativeBorrowBytesV2       = 88

	ActorStateNativeInoutOffsetV2 = 80
	ActorStateNativeInoutSourceV2 = 88
	ActorStateNativeInoutLengthV2 = 96
	ActorStateNativeInoutBytesV2  = 104

	ActorStateNativeDropReasonV2 = 80
	ActorStateNativeDropFaultV2  = 88
	ActorStateNativeDropBytesV2  = 96
)

// ActorStateNativeCodeV2 is position-independent Code. Its only branches
// outside label-relative rel32 are the environment stub calls.
type ActorStateNativeCodeV2 struct {
	Code            []byte
	PublishOffset   uint32
	BorrowOffset    uint32
	InoutOffset     uint32
	DropOffset      uint32
	CompositeOffset uint32
	SHA256Offset    uint32
}

// Record geometry, relative to the 896-byte ACTOR_TASK record. The actorsrt
// differential test proves these equal the Go layout.
const (
	snSlotGenerationV2 = 0
	snLifecycleV2      = 8
	snTypedRootV2      = 40
	snTypeDigestV2     = 48
	snSlotFlagsV2      = 280
	snCreatedV2        = 376
	snDomainV2         = 464
	snAuthorityV2      = 472
	snControlV2        = 640
	snPayloadV2        = 648

	snMetaGenerationV2 = snPayloadV2 + 0
	snMetaSlotV2       = snPayloadV2 + 8
	snMetaRouteV2      = snPayloadV2 + 12
	snMetaRefGenV2     = snPayloadV2 + 16
	snMetaFactoryIDV2  = snPayloadV2 + 24
	snMetaAlignV2      = snPayloadV2 + 28
	snMetaCallSeqV2    = snPayloadV2 + 32
	snMetaBytesV2      = snPayloadV2 + 40
	snMetaPayloadPtrV2 = snPayloadV2 + 48
	snMetaTokenV2      = snPayloadV2 + 56
	snMetaUsableV2     = snPayloadV2 + 64
	snMetaDomainV2     = snPayloadV2 + 72
	snMetaAuthorityV2  = snPayloadV2 + 80
	snMetaFactoryDigV2 = snPayloadV2 + 88
	snMetaStateDigV2   = snPayloadV2 + 120
	snMetaCallABIV2    = snPayloadV2 + 152
	snMetaOwnerDigV2   = snPayloadV2 + 184
	snMetaReservedV2   = snPayloadV2 + 216

	snPayloadBytesV2 = 248
	snStateMaxV2     = 8_388_608

	snOwnedActorReservedV2 = 1
	snOwnedAllocatedV2     = 2
	snOwnedInitializingV2  = 3
	snOwnedInitializedV2   = 4
	snOwnedActorOwnedV2    = 5
	snOwnedDroppingV2      = 11
	snOwnedRollingBackV2   = 12
	snOwnedCloseReqV2      = 13
)

// Frame: six pushes, then 392 bytes, so stub calls see a 16-byte aligned RSP.
const (
	snFrameV2     = 392
	snShaInV2     = 0
	snShaOutV2    = 304
	snBaseV2      = 336
	snEpochV2     = 344
	snRollFlagsV2 = 352
	snCauseV2     = 360
	snStateV2     = 368
	snInjectedV2  = 376

	snOwnerDomainV2 = "tetra.actor.actor-owned-region.v1\x00"
	snCallABIV2     = "tetra.actor.state-call-abi.v2\x00"

	tRBX = 3
	tR12 = 12
	tR13 = 13
	tR14 = 14
	tR15 = 15
)

var snCalleeV2 = []int{tRBX, tRBP, tR12, tR13, tR14, tR15}

// BuildActorStateNativeCodeV2 is the closed constructor.
func BuildActorStateNativeCodeV2() (ActorStateNativeCodeV2, error) {
	if snPayloadV2+snPayloadBytesV2 != compositeRecordBytesV1 ||
		snControlV2 != compositeOwnedOffsetV1 || len(snOwnerDomainV2)+256 != 290 ||
		ActorStateNativeEnvStubsV2+8*ActorStateNativeStubCountV2 > ActorStateNativeEnvBytesV2 {
		return ActorStateNativeCodeV2{}, fmt.Errorf("Actor state native: closed geometry changed")
	}
	composite, err := BuildKernelActorCompositeCodeV1()
	if err != nil {
		return ActorStateNativeCodeV2{}, err
	}
	sha, err := trustedunits.BuildOwnedSHA256CodeV1()
	if err != nil {
		return ActorStateNativeCodeV2{}, err
	}
	e := &kernelTurnEmitterV2{}
	result := ActorStateNativeCodeV2{}
	entry := func(offset *uint32, emit func(*kernelTurnEmitterV2)) {
		e.align16()
		*offset = uint32(len(e.code))
		emit(e)
	}
	entry(&result.PublishOffset, emitActorStatePublishV2)
	entry(&result.BorrowOffset, emitActorStateBorrowV2)
	entry(&result.InoutOffset, emitActorStateInoutV2)
	entry(&result.DropOffset, emitActorStateDropV2)
	e.align16()
	emitActorStateRollbackV2(e)
	emitActorStateExitsV2(e)
	e.align16()
	result.CompositeOffset = uint32(len(e.code))
	e.labels["sn.owned_state"] = len(e.code) + int(composite.OwnedStateOffset)
	e.labels["sn.owned_rollback"] = len(e.code) + int(composite.OwnedRollbackOffset)
	e.emit(composite.Code...)
	e.align16()
	result.SHA256Offset = uint32(len(e.code))
	e.labels["sn.sha256"] = len(e.code)
	e.emit(sha...)
	e.align16()
	code, err := e.finish()
	if err != nil {
		return ActorStateNativeCodeV2{}, err
	}
	result.Code = code
	return result, nil
}

// ValidateActorStateNativeCodeV2 compares every byte and offset with the
// closed constructor and the pinned digest. Selection stays refused.
func ValidateActorStateNativeCodeV2(candidate ActorStateNativeCodeV2) error {
	want, err := BuildActorStateNativeCodeV2()
	if err != nil {
		return err
	}
	sum := sha256.Sum256(want.Code)
	if hex.EncodeToString(sum[:]) != ActorStateNativeCodeSHA256V2 {
		return fmt.Errorf("Actor state native Code digest differs from the pinned digest")
	}
	if !bytes.Equal(candidate.Code, want.Code) ||
		candidate.PublishOffset != want.PublishOffset ||
		candidate.BorrowOffset != want.BorrowOffset ||
		candidate.InoutOffset != want.InoutOffset ||
		candidate.DropOffset != want.DropOffset ||
		candidate.CompositeOffset != want.CompositeOffset ||
		candidate.SHA256Offset != want.SHA256Offset {
		return fmt.Errorf("Actor state native Code differs from the closed constructor")
	}
	return nil
}

func snPush(e *kernelTurnEmitterV2, reg int) {
	if reg >= 8 {
		e.emit(0x41)
	}
	e.emit(byte(0x50 | reg&7))
}

func snPop(e *kernelTurnEmitterV2, reg int) {
	if reg >= 8 {
		e.emit(0x41)
	}
	e.emit(byte(0x58 | reg&7))
}

func snLea(e *kernelTurnEmitterV2, dst, base, disp int) {
	e.memory(0, true, []byte{0x8d}, dst, base, disp)
}

// snStub emits call qword [rbp+stub slot].
func snStub(e *kernelTurnEmitterV2, stub int) {
	e.memory(0, false, []byte{0xff}, 2, tRBP, ActorStateNativeEnvStubsV2+8*stub)
}

// snStubOK requires RAX == 0 after a stub, else jumps to target.
func snStubOK(e *kernelTurnEmitterV2, target string) {
	asnTest(e, tRAX)
	e.jcc(ccNE, target)
}

func snFailed(e *kernelTurnEmitterV2, cause int32) {
	e.storeImm(true, tRSP, snCauseV2, cause)
	e.jmp("sn.failed")
}

// snRollback jumps to the shared rollback with flags bit 0 = allocation
// present and bit 1 = ledger charged.
func snRollback(e *kernelTurnEmitterV2, allocated, charged bool, cause int32) {
	flags := int32(0)
	if allocated {
		flags |= 1
	}
	if charged {
		flags |= 2
	}
	e.storeImm(true, tRSP, snRollFlagsV2, flags)
	e.storeImm(true, tRSP, snCauseV2, cause)
	e.jmp("sn.rollback")
}

// snAllocationArgs loads RDI, RSI, RDX and RCX with the record metadata
// allocation PayloadPtr, Token, DomainHandle and AllocatorAuthority.
func snAllocationArgs(e *kernelTurnEmitterV2) {
	e.load(tRDI, tRBX, snMetaPayloadPtrV2)
	e.load(tRSI, tRBX, snMetaTokenV2)
	e.load(tRDX, tRBX, snMetaDomainV2)
	e.load(tRCX, tRBX, snMetaAuthorityV2)
}

// snOwnedCAS calls composite OWNED_STATE(from -> to) at the saved epoch.
// fromReg >= 0 takes the source state from that frame slot instead.
func snOwnedCAS(e *kernelTurnEmitterV2, from, to uint32, onLost string) {
	e.load(tRDI, tRSP, snBaseV2)
	e.movRR(tRSI, tR13)
	e.imm32(tRDX, from)
	e.imm32(tRCX, to)
	e.load(tR8, tRSP, snEpochV2)
	e.call("sn.owned_state")
	e.arith(7, true, tRAX, KernelActorCompositeDoneV1)
	e.jcc(ccNE, onLost)
}

func snZero(e *kernelTurnEmitterV2, from, to int) {
	for disp := from; disp < to; disp += 8 {
		e.storeImm(true, tRBX, disp, 0)
	}
}

func snCopy(e *kernelTurnEmitterV2, dst, dstDisp, src, srcDisp, bytes int) {
	for word := 0; word < bytes; word += 8 {
		e.load(tRAX, src, srcDisp+word)
		e.store(dst, dstDisp+word, tRAX)
	}
}

func snRequireZero(e *kernelTurnEmitterV2, base, from, to int) {
	for disp := from; disp < to; disp += 8 {
		e.cmpMemZero(base, disp)
		e.jcc(ccNE, "asn.refuse")
	}
}

func snCallABIWordsV2() [4]uint64 {
	sum := sha256.Sum256([]byte(snCallABIV2))
	var words [4]uint64
	for index := range words {
		words[index] = binary.LittleEndian.Uint64(sum[index*8:])
	}
	return words
}

// snPrologue saves the callee-saved registers, opens the frame, checks the
// mapping base, ordinal and environment, and leaves RBX = record, RBP = env,
// R12 = operation block and R13 = ordinal.
func snPrologue(e *kernelTurnEmitterV2, prefix string) {
	for _, reg := range snCalleeV2 {
		snPush(e, reg)
	}
	e.arith(5, true, tRSP, snFrameV2)
	e.store(tRSP, snBaseV2, tRDI)
	e.movRR(tRBP, tRCX)
	e.movRR(tR12, tRDX)
	e.movRR(tR13, tRSI)
	emitKernelActorBaseCheckV2(e, tRDI, kernelActorMappingExtentV2, "asn.refuse")
	e.arith(7, true, tRSI, 4096)
	e.jcc(ccAE, "asn.refuse")
	e.imul(tRBX, tRSI, compositeRecordBytesV1)
	e.regOp(0x01, true, tRBX, tRDI)
	asnTest(e, tR12)
	e.jcc(ccE, "asn.refuse")
	asnTest(e, tRBP)
	e.jcc(ccE, "asn.refuse")
	// The descriptor numbers validateActorStateRuntimeDescriptorV2 proves.
	e.load(tRAX, tRBP, ActorStateNativeEnvStateBytesV2)
	e.arith(7, true, tRAX, snStateMaxV2)
	e.jcc(ccA, "asn.refuse")
	e.load(tRCX, tRBP, ActorStateNativeEnvAlignmentV2)
	snPowerOfTwo16(e, tRCX, tRDX)
	e.load(tR8, tRBP, ActorStateNativeEnvDropCountV2)
	e.arith(7, true, tR8, ActorStateNativeDropFieldMaxV2)
	e.jcc(ccA, "asn.refuse")
	asnTest(e, tR8)
	e.jcc(ccE, prefix+".fields_ok")
	e.load(tR9, tRBP, ActorStateNativeEnvDropFieldsV2)
	asnTest(e, tR9)
	e.jcc(ccE, "asn.refuse")
	e.label(prefix + ".env_field")
	e.arith(5, true, tR8, 1)
	e.movRR(tR10, tR8)
	e.shift(4, tR10, 4)
	e.regOp(0x01, true, tR10, tR9)
	e.load(tR11, tR10, 0)
	asnCmp(e, tR11, tRAX)
	e.jcc(ccA, "asn.refuse")
	e.movRR(tRDX, tRAX)
	e.regOp(0x29, true, tRDX, tR11)
	e.cmpRegMem(tRDX, tR10, 8)
	e.jcc(ccB, "asn.refuse")
	asnTest(e, tR8)
	e.jcc(ccNE, prefix+".env_field")
	e.label(prefix + ".fields_ok")
	for stub := 0; stub < ActorStateNativeStubCountV2; stub++ {
		e.cmpMemZero(tRBP, ActorStateNativeEnvStubsV2+8*stub)
		e.jcc(ccE, "asn.refuse")
	}
}

// snPowerOfTwo16 refuses unless reg is a power of two in 1..16.
func snPowerOfTwo16(e *kernelTurnEmitterV2, reg, scratch int) {
	asnTest(e, reg)
	e.jcc(ccE, "asn.refuse")
	e.arith(7, true, reg, 16)
	e.jcc(ccA, "asn.refuse")
	e.movRR(scratch, reg)
	e.arith(5, true, scratch, 1)
	e.regOp(0x85, true, scratch, reg)
	e.jcc(ccNE, "asn.refuse")
}

// snOwnerDigest computes ActorTaskOwnedDigestV1(Actor) of the record payload
// into the frame: the domain, then the 256-byte row with bytes 0..8 and the
// owner digest field zero.
func snOwnerDigest(e *kernelTurnEmitterV2) {
	domain := make([]byte, 40)
	copy(domain, snOwnerDomainV2)
	for word := 0; word < 40; word += 8 {
		e.imm64(tRAX, binary.LittleEndian.Uint64(domain[word:]))
		e.store(tRSP, snShaInV2+word, tRAX)
	}
	row := snShaInV2 + len(snOwnerDomainV2)
	e.storeImm(true, tRSP, row, 0)
	for word := 0; word < snPayloadBytesV2; word += 8 {
		if word >= snMetaOwnerDigV2-snPayloadV2 && word < snMetaReservedV2-snPayloadV2 {
			e.storeImm(true, tRSP, row+8+word, 0)
			continue
		}
		e.load(tRAX, tRBX, snPayloadV2+word)
		e.store(tRSP, row+8+word, tRAX)
	}
	snLea(e, tRDI, tRSP, snShaInV2)
	e.imm32(tRSI, uint32(len(snOwnerDomainV2)+256))
	snLea(e, tRDX, tRSP, snShaOutV2)
	e.call("sn.sha256")
	e.regOp(0x85, false, tRAX, tRAX)
	e.jcc(ccNE, "sn.corrupt")
}

// snValidateHandle is validateActorStateHandleLockedV2 with the handle at
// R12+0. It saves the epoch in the frame and leaves R15 = requested bytes.
func snValidateHandle(e *kernelTurnEmitterV2, prefix string, requireCleanup bool) {
	e.load(tRAX, tR12, ActorStateNativeHandleOrdinalV2)
	asnCmp(e, tRAX, tR13)
	e.jcc(ccNE, "asn.refuse")
	for _, disp := range []int{
		ActorStateNativeHandleGenerationV2, ActorStateNativeHandleRootV2,
		ActorStateNativeHandleTokenV2,
	} {
		e.cmpMemZero(tR12, disp)
		e.jcc(ccE, "asn.refuse")
	}
	e.cmpMemImm(tR12, ActorStateNativeHandleMoveCountV2, 1)
	e.jcc(ccNE, "asn.refuse")
	e.load(tR9, tRBX, snLifecycleV2)
	asnLifecycleWordCheckV1(e, prefix+".life", tR9)
	if requireCleanup {
		e.arith(7, true, tRCX, 7)
		e.jcc(ccNE, "asn.refuse")
	}
	e.load(tRAX, tR12, ActorStateNativeHandleGenerationV2)
	e.cmpRegMem(tRAX, tRBX, snSlotGenerationV2)
	e.jcc(ccNE, "asn.refuse")
	e.cmpMemZero(tRBX, snSlotFlagsV2)
	e.jcc(ccNE, "asn.refuse")
	e.load(tRCX, tRBX, snControlV2)
	e.movRR(tRDX, tRCX)
	e.arith(4, true, tRDX, 0xff)
	e.arith(7, true, tRDX, snOwnedActorOwnedV2)
	e.jcc(ccNE, "asn.refuse")
	e.shift(5, tRCX, 8)
	e.jcc(ccE, "asn.refuse")
	e.store(tRSP, snEpochV2, tRCX)
	// validateActorStatePublicationLockedV2.
	e.cmpRegMem(tRAX, tRBX, snMetaGenerationV2)
	e.jcc(ccNE, "asn.refuse")
	e.cmpRegMem(tRAX, tRBX, snMetaRefGenV2)
	e.jcc(ccNE, "asn.refuse")
	e.movRR(tRAX, tR13)
	e.arith(0, true, tRAX, 1)
	e.cmpReg32Mem(tRAX, tRBX, snMetaSlotV2)
	e.jcc(ccNE, "asn.refuse")
	e.cmpMem32Zero(tRBX, snMetaRouteV2)
	e.jcc(ccNE, "asn.refuse")
	e.cmpMem32Zero(tRBX, snMetaFactoryIDV2)
	e.jcc(ccNE, "asn.refuse")
	snRequireZero(e, tRBX, snMetaFactoryDigV2, snMetaStateDigV2)
	e.load32(tRCX, tRBX, snMetaAlignV2)
	snPowerOfTwo16(e, tRCX, tRDX)
	e.load(tR15, tRBX, snMetaBytesV2)
	e.movRR(tRAX, tR15)
	e.arith(7, true, tRAX, snStateMaxV2)
	e.jcc(ccA, "asn.refuse")
	asnTest(e, tR15)
	e.jcc(ccNE, prefix+".requested")
	e.imm32(tR15, 1)
	e.label(prefix + ".requested")
	e.cmpMemZero(tRBX, snMetaPayloadPtrV2)
	e.jcc(ccE, "asn.refuse")
	e.cmpMemZero(tRBX, snMetaTokenV2)
	e.jcc(ccE, "asn.refuse")
	e.load(tRAX, tRBX, snMetaUsableV2)
	asnCmp(e, tRAX, tR15)
	e.jcc(ccB, "asn.refuse")
	for _, pair := range [][2]int{
		{snMetaDomainV2, snDomainV2}, {snMetaAuthorityV2, snAuthorityV2},
		{snMetaPayloadPtrV2, snTypedRootV2},
	} {
		e.load(tRAX, tRBX, pair[0])
		e.cmpRegMem(tRAX, tRBX, pair[1])
		e.jcc(ccNE, "asn.refuse")
	}
	for word := 0; word < 32; word += 8 {
		e.load(tRAX, tRBP, ActorStateNativeEnvStateDigestV2+word)
		e.cmpRegMem(tRAX, tRBX, snMetaStateDigV2+word)
		e.jcc(ccNE, "asn.refuse")
		e.cmpRegMem(tRAX, tRBX, snTypeDigestV2+word)
		e.jcc(ccNE, "asn.refuse")
	}
	for index, word := range snCallABIWordsV2() {
		e.imm64(tRAX, word)
		e.cmpRegMem(tRAX, tRBX, snMetaCallABIV2+index*8)
		e.jcc(ccNE, "asn.refuse")
	}
	e.cmpMemZero(tRBX, snCreatedV2)
	e.jcc(ccE, "asn.refuse")
	// The handle binding.
	for word := 0; word < 32; word += 8 {
		e.load(tRAX, tRBP, ActorStateNativeEnvRuntimeDigestV2+word)
		e.cmpRegMem(tRAX, tR12, ActorStateNativeHandleDigestV2+word)
		e.jcc(ccNE, "asn.refuse")
	}
	for _, pair := range [][2]int{
		{snMetaPayloadPtrV2, ActorStateNativeHandleRootV2},
		{snMetaTokenV2, ActorStateNativeHandleTokenV2},
		{snMetaBytesV2, ActorStateNativeHandleBytesV2},
	} {
		e.load(tRAX, tRBX, pair[0])
		e.cmpRegMem(tRAX, tR12, pair[1])
		e.jcc(ccNE, "asn.refuse")
	}
	snOwnerDigest(e)
	for word := 0; word < 32; word += 8 {
		e.load(tRAX, tRSP, snShaOutV2+word)
		e.cmpRegMem(tRAX, tRBX, snMetaOwnerDigV2+word)
		e.jcc(ccNE, "asn.refuse")
	}
}

// emitActorStatePublishV2 is InitializeActorStateV2 for one ACTOR_RESERVED
// foundation.
func emitActorStatePublishV2(e *kernelTurnEmitterV2) {
	snPrologue(e, "sp")
	e.cmpMemZero(tR12, ActorStateNativePublishGenerationV2)
	e.jcc(ccE, "asn.refuse")
	e.load(tRAX, tR12, ActorStateNativePublishDomainV2)
	e.orRegMem(tRAX, tR12, ActorStateNativePublishAuthorityV2)
	e.jcc(ccE, "asn.refuse")
	e.cmpMemImm(tR12, ActorStateNativePublishFaultV2, 4)
	e.jcc(ccA, "asn.refuse")
	// Lifecycle INITIALIZING with flags 0 and a live activation generation.
	e.load(tRAX, tRBX, snLifecycleV2)
	e.movRR(tRCX, tRAX)
	e.arith(4, true, tRCX, 0xffff)
	e.arith(7, true, tRCX, 1)
	e.jcc(ccNE, "asn.refuse")
	e.shift(5, tRAX, 16)
	e.jcc(ccE, "asn.refuse")
	e.load(tRAX, tR12, ActorStateNativePublishGenerationV2)
	e.cmpRegMem(tRAX, tRBX, snSlotGenerationV2)
	e.jcc(ccNE, "asn.refuse")
	e.cmpRegMem(tRAX, tRBX, snMetaGenerationV2)
	e.jcc(ccNE, "asn.refuse")
	e.cmpMemZero(tRBX, snSlotFlagsV2)
	e.jcc(ccNE, "asn.refuse")
	for _, pair := range [][2]int{
		{ActorStateNativePublishDomainV2, snDomainV2},
		{ActorStateNativePublishAuthorityV2, snAuthorityV2},
	} {
		e.load(tRAX, tR12, pair[0])
		e.cmpRegMem(tRAX, tRBX, pair[1])
		e.jcc(ccNE, "asn.refuse")
	}
	e.load(tRCX, tRBX, snControlV2)
	e.movRR(tRDX, tRCX)
	e.arith(4, true, tRDX, 0xff)
	e.arith(7, true, tRDX, snOwnedActorReservedV2)
	e.jcc(ccNE, "asn.refuse")
	e.shift(5, tRCX, 8)
	e.jcc(ccE, "asn.refuse")
	e.store(tRSP, snEpochV2, tRCX)
	snRequireZero(e, tRBX, snTypedRootV2, snTypeDigestV2+32)
	e.movRR(tRDI, tR13)
	e.load(tRSI, tR12, ActorStateNativePublishGenerationV2)
	e.load(tRDX, tR12, ActorStateNativePublishDomainV2)
	e.load(tRCX, tR12, ActorStateNativePublishAuthorityV2)
	snStub(e, ActorStateNativeStubDomainCheckV2)
	snStubOK(e, "asn.refuse")
	// The first record or stub write follows: refusal is over.
	e.load(tR15, tRBP, ActorStateNativeEnvStateBytesV2)
	asnTest(e, tR15)
	e.jcc(ccNE, "sp.requested")
	e.imm32(tR15, 1)
	e.label("sp.requested")
	snPublishFault(e, 1, "sp.charge")
	snRollback(e, false, false, 1)
	e.label("sp.charge")
	e.movRR(tRDI, tR15)
	snStub(e, ActorStateNativeStubChargeV2)
	asnTest(e, tRAX)
	e.jcc(ccE, "sp.charged")
	snRollback(e, false, false, 0x10|ActorStateNativeStubChargeV2)
	e.label("sp.charged")
	snPublishFault(e, 4, "sp.alloc")
	snRollback(e, false, true, 4)
	e.label("sp.alloc")
	e.movRR(tRDI, tR15)
	e.load(tRSI, tRBP, ActorStateNativeEnvAlignmentV2)
	e.load(tRDX, tR12, ActorStateNativePublishDomainV2)
	e.load(tRCX, tR12, ActorStateNativePublishAuthorityV2)
	snLea(e, tR8, tR12, ActorStateNativePublishAllocationV2)
	snStub(e, ActorStateNativeStubAllocV2)
	asnTest(e, tRAX)
	e.jcc(ccE, "sp.alloc_status_ok")
	e.arith(7, true, tRAX, 1)
	e.jcc(ccNE, "sp.alloc_failed")
	snRollback(e, false, true, 0x10|ActorStateNativeStubAllocV2)
	e.label("sp.alloc_status_ok")
	e.load(tRAX, tR12, ActorStateNativePublishAllocationV2)
	for word := 8; word < 40; word += 8 {
		e.orRegMem(tRAX, tR12, ActorStateNativePublishAllocationV2+word)
	}
	e.jcc(ccNE, "sp.metadata")
	e.label("sp.alloc_failed")
	snFailed(e, ActorStateNativeStubAllocV2)
	// writeActorStateMetadataV2.
	e.label("sp.metadata")
	e.load(tRAX, tR12, ActorStateNativePublishGenerationV2)
	e.store(tRBX, snMetaGenerationV2, tRAX)
	e.store(tRBX, snMetaRefGenV2, tRAX)
	e.movRR(tRAX, tR13)
	e.arith(0, true, tRAX, 1)
	e.store32(tRBX, snMetaSlotV2, tRAX)
	e.storeImm(false, tRBX, snMetaRouteV2, 0)
	e.storeImm(false, tRBX, snMetaFactoryIDV2, 0)
	e.load(tRAX, tRBP, ActorStateNativeEnvAlignmentV2)
	e.store32(tRBX, snMetaAlignV2, tRAX)
	e.storeImm(true, tRBX, snMetaCallSeqV2, 1)
	e.load(tRAX, tRBP, ActorStateNativeEnvStateBytesV2)
	e.store(tRBX, snMetaBytesV2, tRAX)
	snCopy(e, tRBX, snMetaPayloadPtrV2, tR12, ActorStateNativePublishAllocationV2, 40)
	snZero(e, snMetaFactoryDigV2, snMetaStateDigV2)
	snCopy(e, tRBX, snMetaStateDigV2, tRBP, ActorStateNativeEnvStateDigestV2, 32)
	for index, word := range snCallABIWordsV2() {
		e.imm64(tRAX, word)
		e.store(tRBX, snMetaCallABIV2+index*8, tRAX)
	}
	snZero(e, snMetaOwnerDigV2, snPayloadV2+snPayloadBytesV2)
	snOwnedCAS(e, snOwnedActorReservedV2, snOwnedAllocatedV2, "sn.corrupt")
	snPublishFault(e, 2, "sp.initializing")
	snRollback(e, true, true, 2)
	e.label("sp.initializing")
	snOwnedCAS(e, snOwnedAllocatedV2, snOwnedInitializingV2, "sn.corrupt")
	e.load(tRDI, tRBX, snMetaPayloadPtrV2)
	e.load(tRSI, tRBX, snMetaTokenV2)
	e.imm32(tRDX, 0)
	e.load(tRCX, tR12, ActorStateNativePublishInitialV2)
	e.load(tR8, tRBP, ActorStateNativeEnvStateBytesV2)
	snStub(e, ActorStateNativeStubWriteV2)
	asnTest(e, tRAX)
	e.jcc(ccE, "sp.written")
	snFailed(e, ActorStateNativeStubWriteV2)
	e.label("sp.written")
	snOwnedCAS(e, snOwnedInitializingV2, snOwnedInitializedV2, "sn.corrupt")
	snPublishFault(e, 3, "sp.publish")
	snRollback(e, true, true, 3)
	e.label("sp.publish")
	e.load(tRAX, tRBX, snMetaPayloadPtrV2)
	e.store(tRBX, snTypedRootV2, tRAX)
	snCopy(e, tRBX, snTypeDigestV2, tRBP, ActorStateNativeEnvStateDigestV2, 32)
	e.load(tRAX, tR12, ActorStateNativePublishGenerationV2)
	e.store(tRBX, snCreatedV2, tRAX)
	snOwnerDigest(e)
	snCopy(e, tRBX, snMetaOwnerDigV2, tRSP, snShaOutV2, 32)
	snOwnedCAS(e, snOwnedInitializedV2, snOwnedActorOwnedV2, "sn.corrupt")
	handle := ActorStateNativePublishHandleV2
	e.store(tR12, handle+ActorStateNativeHandleOrdinalV2, tR13)
	e.load(tRAX, tR12, ActorStateNativePublishGenerationV2)
	e.store(tR12, handle+ActorStateNativeHandleGenerationV2, tRAX)
	e.load(tRAX, tRBX, snMetaPayloadPtrV2)
	e.store(tR12, handle+ActorStateNativeHandleRootV2, tRAX)
	e.load(tRAX, tRBX, snMetaTokenV2)
	e.store(tR12, handle+ActorStateNativeHandleTokenV2, tRAX)
	e.load(tRAX, tRBP, ActorStateNativeEnvStateBytesV2)
	e.store(tR12, handle+ActorStateNativeHandleBytesV2, tRAX)
	snCopy(e, tR12, handle+ActorStateNativeHandleDigestV2, tRBP,
		ActorStateNativeEnvRuntimeDigestV2, 32)
	e.storeImm(true, tR12, handle+ActorStateNativeHandleMoveCountV2, 1)
	e.imm32(tRAX, ActorStateNativeDoneV2)
	e.load(tRDX, tRBX, snMetaPayloadPtrV2)
	e.jmp("sn.ret")
}

// snPublishFault falls through when the publish fault equals fault, else it
// jumps to next.
func snPublishFault(e *kernelTurnEmitterV2, fault int32, next string) {
	e.cmpMemImm(tR12, ActorStateNativePublishFaultV2, fault)
	e.jcc(ccNE, next)
}

func emitActorStateBorrowV2(e *kernelTurnEmitterV2) {
	snPrologue(e, "sb")
	snValidateHandle(e, "sb", false)
	e.load(tRDI, tRBX, snMetaPayloadPtrV2)
	e.load(tRSI, tRBX, snMetaTokenV2)
	e.imm32(tRDX, 0)
	e.load(tRCX, tR12, ActorStateNativeBorrowDestinationV2)
	e.load(tR8, tRBX, snMetaBytesV2)
	snStub(e, ActorStateNativeStubReadV2)
	asnTest(e, tRAX)
	e.jcc(ccE, "sb.done")
	snFailed(e, ActorStateNativeStubReadV2)
	e.label("sb.done")
	e.imm32(tRAX, ActorStateNativeDoneV2)
	e.load(tRDX, tRBX, snMetaPayloadPtrV2)
	e.jmp("sn.ret")
}

func emitActorStateInoutV2(e *kernelTurnEmitterV2) {
	snPrologue(e, "si")
	snValidateHandle(e, "si", false)
	e.load(tRAX, tR12, ActorStateNativeInoutOffsetV2)
	e.load(tRCX, tRBX, snMetaBytesV2)
	asnCmp(e, tRAX, tRCX)
	e.jcc(ccA, "asn.refuse")
	e.regOp(0x29, true, tRCX, tRAX)
	e.load(tRDX, tR12, ActorStateNativeInoutLengthV2)
	asnCmp(e, tRDX, tRCX)
	e.jcc(ccA, "asn.refuse")
	e.load(tRDI, tRBX, snMetaPayloadPtrV2)
	e.load(tRSI, tRBX, snMetaTokenV2)
	e.load(tRDX, tR12, ActorStateNativeInoutOffsetV2)
	e.load(tRCX, tR12, ActorStateNativeInoutSourceV2)
	e.load(tR8, tR12, ActorStateNativeInoutLengthV2)
	snStub(e, ActorStateNativeStubWriteV2)
	asnTest(e, tRAX)
	e.jcc(ccE, "si.done")
	snFailed(e, ActorStateNativeStubWriteV2)
	e.label("si.done")
	e.imm32(tRAX, ActorStateNativeDoneV2)
	e.load(tRDX, tRBX, snMetaPayloadPtrV2)
	e.jmp("sn.ret")
}

// emitActorStateDropV2 is DropActorStateV2. The terminal reason is
// validated but, as in the model, never written: every reason publishes
// DOMAIN_CLOSE_REQUESTED.
func emitActorStateDropV2(e *kernelTurnEmitterV2) {
	snPrologue(e, "sd")
	e.cmpMemZero(tR12, ActorStateNativeDropReasonV2)
	e.jcc(ccE, "asn.refuse")
	e.cmpMemImm(tR12, ActorStateNativeDropReasonV2, 4)
	e.jcc(ccA, "asn.refuse")
	e.cmpMemImm(tR12, ActorStateNativeDropFaultV2, 1)
	e.jcc(ccA, "asn.refuse")
	snValidateHandle(e, "sd", true)
	// A rival dropper that lost this CAS changed nothing.
	snOwnedCAS(e, snOwnedActorOwnedV2, snOwnedDroppingV2, "asn.refuse")
	snAllocationArgs(e)
	snStub(e, ActorStateNativeStubDropBeginV2)
	asnTest(e, tRAX)
	e.jcc(ccE, "sd.begun")
	snFailed(e, ActorStateNativeStubDropBeginV2)
	e.label("sd.begun")
	e.storeImm(true, tRSP, snInjectedV2, 0)
	e.load(tR14, tRBP, ActorStateNativeEnvDropCountV2)
	e.label("sd.field")
	asnTest(e, tR14)
	e.jcc(ccE, "sd.fields_done")
	e.arith(5, true, tR14, 1)
	e.movRR(tRAX, tR14)
	e.shift(4, tRAX, 4)
	e.load(tRCX, tRBP, ActorStateNativeEnvDropFieldsV2)
	e.regOp(0x01, true, tRAX, tRCX)
	e.load(tR8, tRAX, 0)
	e.load(tR9, tRAX, 8)
	snAllocationArgs(e)
	snStub(e, ActorStateNativeStubZeroRangeV2)
	asnTest(e, tRAX)
	e.jcc(ccE, "sd.field_zeroed")
	snFailed(e, ActorStateNativeStubZeroRangeV2)
	e.label("sd.field_zeroed")
	e.cmpMemImm(tR12, ActorStateNativeDropFaultV2, 1)
	e.jcc(ccNE, "sd.field")
	e.storeImm(true, tRSP, snInjectedV2, 1)
	e.jmp("sd.field")
	e.label("sd.fields_done")
	snAllocationArgs(e)
	e.movRR(tR8, tR15)
	snStub(e, ActorStateNativeStubZeroAllV2)
	asnTest(e, tRAX)
	e.jcc(ccE, "sd.scrubbed")
	snFailed(e, ActorStateNativeStubZeroAllV2)
	e.label("sd.scrubbed")
	snAllocationArgs(e)
	snStub(e, ActorStateNativeStubDropFinishV2)
	asnTest(e, tRAX)
	e.jcc(ccE, "sd.finished")
	snFailed(e, ActorStateNativeStubDropFinishV2)
	e.label("sd.finished")
	snZero(e, snMetaPayloadPtrV2, snMetaFactoryDigV2)
	snZero(e, snTypedRootV2, snTypeDigestV2+32)
	e.movRR(tRDI, tR15)
	snStub(e, ActorStateNativeStubReleaseV2)
	asnTest(e, tRAX)
	e.jcc(ccE, "sd.released")
	snFailed(e, ActorStateNativeStubReleaseV2)
	e.label("sd.released")
	snOwnerDigest(e)
	snCopy(e, tRBX, snMetaOwnerDigV2, tRSP, snShaOutV2, 32)
	snOwnedCAS(e, snOwnedDroppingV2, snOwnedCloseReqV2, "sn.corrupt")
	e.imm32(tRAX, ActorStateNativeDoneV2)
	e.load(tRDX, tRSP, snInjectedV2)
	e.jmp("sn.ret")
}

// emitActorStateRollbackV2 is rollbackActorStateConstructionLockedV2 plus
// rollbackInitialSlotReservationV1. Every failure after its first write is
// CORRUPT, as every model rollback error is fatal to the caller.
func emitActorStateRollbackV2(e *kernelTurnEmitterV2) {
	e.label("sn.rollback")
	e.load(tRAX, tRBX, snControlV2)
	e.movRR(tRCX, tRAX)
	e.arith(4, true, tRCX, 0xff)
	e.store(tRSP, snStateV2, tRCX)
	e.shift(5, tRAX, 8)
	e.cmpRegMem(tRAX, tRSP, snEpochV2)
	e.jcc(ccNE, "sn.corrupt")
	e.load(tRAX, tRSP, snRollFlagsV2)
	e.arith(4, true, tRAX, 1)
	e.jcc(ccE, "rb.unallocated")
	e.arith(7, true, tRCX, snOwnedAllocatedV2)
	e.jcc(ccB, "sn.corrupt")
	e.arith(7, true, tRCX, snOwnedInitializedV2)
	e.jcc(ccA, "sn.corrupt")
	e.load(tRDI, tRSP, snBaseV2)
	e.movRR(tRSI, tR13)
	e.load(tRDX, tRSP, snStateV2)
	e.imm32(tRCX, snOwnedRollingBackV2)
	e.load(tR8, tRSP, snEpochV2)
	e.call("sn.owned_state")
	e.arith(7, true, tRAX, KernelActorCompositeDoneV1)
	e.jcc(ccNE, "sn.corrupt")
	snAllocationArgs(e)
	snStub(e, ActorStateNativeStubDropBeginV2)
	snStubOK(e, "sn.corrupt")
	snAllocationArgs(e)
	e.movRR(tR8, tR15)
	snStub(e, ActorStateNativeStubZeroAllV2)
	snStubOK(e, "sn.corrupt")
	snAllocationArgs(e)
	snStub(e, ActorStateNativeStubDropFinishV2)
	snStubOK(e, "sn.corrupt")
	snZero(e, snMetaPayloadPtrV2, snMetaFactoryDigV2)
	e.label("rb.unallocated")
	e.load(tRAX, tRSP, snRollFlagsV2)
	e.arith(4, true, tRAX, 2)
	e.jcc(ccE, "rb.uncharged")
	e.movRR(tRDI, tR15)
	snStub(e, ActorStateNativeStubReleaseV2)
	snStubOK(e, "sn.corrupt")
	e.label("rb.uncharged")
	e.movRR(tRDI, tR13)
	e.load(tRSI, tR12, ActorStateNativePublishGenerationV2)
	e.load(tRDX, tR12, ActorStateNativePublishDomainV2)
	e.load(tRCX, tR12, ActorStateNativePublishAuthorityV2)
	snStub(e, ActorStateNativeStubCloseV2)
	snStubOK(e, "sn.corrupt")
	snZero(e, snTypedRootV2, snTypeDigestV2+32)
	snZero(e, snCreatedV2, snCreatedV2+8)
	snZero(e, snAuthorityV2, snAuthorityV2+8)
	snZero(e, snDomainV2, snDomainV2+8)
	e.movRR(tRDI, tR13)
	e.load(tRSI, tR12, ActorStateNativePublishGenerationV2)
	snStub(e, ActorStateNativeStubTicketV2)
	snStubOK(e, "sn.corrupt")
	e.cmpMemImm(tRSP, snStateV2, snOwnedActorReservedV2)
	e.jcc(ccNE, "rb.rolling")
	e.load(tRDI, tRSP, snBaseV2)
	e.movRR(tRSI, tR13)
	e.imm32(tRDX, 0)
	e.call("sn.owned_rollback")
	e.arith(7, true, tRAX, KernelActorCompositeDoneV1)
	e.jcc(ccNE, "sn.corrupt")
	e.jmp("rb.slot")
	e.label("rb.rolling")
	e.load(tRAX, tRSP, snEpochV2)
	e.shift(4, tRAX, 8)
	e.arith(1, true, tRAX, snOwnedRollingBackV2)
	e.cmpRegMem(tRAX, tRBX, snControlV2)
	e.jcc(ccNE, "sn.corrupt")
	snZero(e, snPayloadV2, snPayloadV2+snPayloadBytesV2)
	e.load(tRCX, tRSP, snEpochV2)
	e.shift(4, tRCX, 8)
	e.lockCmpxchg(true, tRBX, snControlV2, tRCX)
	e.jcc(ccNE, "sn.corrupt")
	e.label("rb.slot")
	e.load(tRAX, tRBX, snLifecycleV2)
	e.movRR(tRCX, tRAX)
	e.arith(4, true, tRCX, 0xffff)
	e.arith(7, true, tRCX, 1)
	e.jcc(ccNE, "sn.corrupt")
	e.movRR(tRCX, tRAX)
	e.shift(5, tRCX, 16)
	e.jcc(ccE, "sn.corrupt")
	e.load(tRDX, tR12, ActorStateNativePublishGenerationV2)
	e.cmpRegMem(tRDX, tRBX, snSlotGenerationV2)
	e.jcc(ccNE, "sn.corrupt")
	for _, disp := range []int{snSlotFlagsV2, snDomainV2, snAuthorityV2} {
		e.cmpMemZero(tRBX, disp)
		e.jcc(ccNE, "sn.corrupt")
	}
	e.storeImm(true, tRBX, snSlotFlagsV2, 0)
	e.shift(4, tRCX, 16)
	e.lockCmpxchg(true, tRBX, snLifecycleV2, tRCX)
	e.jcc(ccNE, "sn.corrupt")
	e.movRR(tRDI, tR13)
	e.load(tRSI, tR12, ActorStateNativePublishGenerationV2)
	snStub(e, ActorStateNativeStubSlotReleaseV2)
	snStubOK(e, "sn.corrupt")
	e.imm32(tRAX, ActorStateNativeRolledBackV2)
	e.load(tRDX, tRSP, snCauseV2)
	e.jmp("sn.ret")
}

func emitActorStateExitsV2(e *kernelTurnEmitterV2) {
	e.label("asn.refuse")
	asnXor32(e, tRAX)
	asnXor32(e, tRDX)
	e.jmp("sn.ret")
	e.label("sn.corrupt")
	e.imm32(tRAX, ActorStateNativeCorruptV2)
	asnXor32(e, tRDX)
	e.jmp("sn.ret")
	e.label("sn.failed")
	e.imm32(tRAX, ActorStateNativeFailedV2)
	e.load(tRDX, tRSP, snCauseV2)
	e.label("sn.ret")
	e.arith(0, true, tRSP, snFrameV2)
	for index := len(snCalleeV2) - 1; index >= 0; index-- {
		snPop(e, snCalleeV2[index])
	}
	asnRet(e)
}
