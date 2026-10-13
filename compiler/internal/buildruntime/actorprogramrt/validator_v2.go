package actorprogramrt

import (
	"fmt"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/runtimeabi"
)

const validatorFrameV2 = 160
const validatorLocatorV2 = 8
const validatorSlotV2 = 16
const validatorTicketV2 = 24
const validatorControlV2 = 32
const validatorLifecycleV2 = 40
const validatorGenerationV2 = 48
const validatorProgramV2 = 56
const validatorRowV2 = 64
const validatorDomainV2 = 72
const validatorAuthorityV2 = 80
const validatorMappingV2 = 88
const validatorOwnerHandleV2 = 96
const validatorRowDigestV2 = 112

// ValidatorCodeV2 has exactly three unresolved external PC-relative fields.
// Each offset names a four-byte displacement relative to its following byte.
// These are constructor outputs, not a linker permit or provenance proof.
type ValidatorCodeV2 struct {
	Code         []byte
	LocatorRel32 uint32
	QueryRel32   uint32
	FatalRel32   uint32
}

// BuildValidatorV2 constructs the successor kind-validator body. The owning
// provider/linker must authenticate all bytes, the read-only locator reference,
// the sole exact Memory-query CALL and the fatal JMP before selecting it.
// Startup must authenticate and seal the locator and complete P61/leaf closure.
// No object, import, private-root permission or production selection is created.
//
// It takes no source arguments. It validates the current worker/activation/row,
// queries Memory once, revalidates the saved identities and publishes exactly
// dispatch_count 0->1. Only then does it return EAX=ID,R10=slot,R11=row.
func BuildValidatorV2(kind actorprogram.EntryKindV1) (ValidatorCodeV2, error) {
	worker, err := BuildWorkerIdentityCheckV2()
	if err != nil {
		return ValidatorCodeV2{}, err
	}
	locator, err := BuildRuntimeLocatorCheckV2()
	if err != nil {
		return ValidatorCodeV2{}, err
	}
	activation, err := BuildActivationSnapshotV2(kind)
	if err != nil {
		return ValidatorCodeV2{}, err
	}
	row, err := BuildProgramRowCheckV2(kind)
	if err != nil {
		return ValidatorCodeV2{}, err
	}
	e := &nativeEmitterV2{}
	e.emit(0x55)
	e.arithmetic(5, regSP, validatorFrameV2)
	e.mov(regBP, regSP)
	e.emit(0xfc)
	e.branch("worker", 0xe8)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	e.emit(0x48, 0x8d, 0x3d) // one manifest-bound read-only locator LEA
	result := ValidatorCodeV2{LocatorRel32: uint32(len(e.code))}
	e.u32(0)
	e.store(regBP, validatorLocatorV2, regDI)
	e.branch("locator", 0xe8)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	e.load(regDI, regBP, validatorLocatorV2)
	e.branch("activation", 0xe8)
	emitLocatorNonzeroV2(e, regAX)
	for _, field := range validatorSnapshotFieldsV2() {
		e.store(regBP, field.offset, field.reg)
	}
	e.load(regDI, regBP, validatorLocatorV2)
	e.branch("row", 0xe8)
	emitLocatorNonzeroV2(e, regAX)
	e.store(regBP, validatorRowV2, 11)
	for word := 0; word < 4; word++ {
		e.load(regAX, 11, 416+word*8)
		e.store(regBP, validatorRowDigestV2+word*8, regAX)
	}
	emitValidatorQueryArgumentsV2(e, kind)
	e.emit(0xe8)
	result.QueryRel32 = uint32(len(e.code))
	e.u32(0)
	emitLocatorEqualLiteralV2(e, regAX, uint64(runtimeabi.MemoryRuntimeV2StatusOK))
	emitValidatorAfterQueryV2(e)
	emitValidatorTerminalV2(e, kind)
	e.imm32(regAX, 0)
	e.imm32(regCX, 1)
	e.emit(0xf0, 0x49, 0x0f, 0xb1, 0x8a) // lock cmpxchg qword [r10+264],rcx
	e.u32(264)
	e.branch("invalid", 0x0f, 0x85)
	e.load(regAX, regBP, validatorProgramV2)
	e.load(11, regBP, validatorRowV2)
	e.arithmetic(0, regSP, validatorFrameV2)
	e.emit(0x5d, 0xc3)
	e.label("invalid")
	e.emit(0xfc, 0xe9) // fatal exits unconditionally, even with this frame live
	result.FatalRel32 = uint32(len(e.code))
	e.u32(0)
	for _, fragment := range []struct {
		name string
		code []byte
	}{
		{"worker", worker}, {"locator", locator}, {"activation", activation}, {"row", row},
	} {
		for len(e.code)%16 != 0 {
			e.emit(0x90)
		}
		e.label(fragment.name)
		e.code = append(e.code, fragment.code...)
	}
	if len(e.code) > actorprogram.ProviderMaxOwnedCodeBytesV2 {
		return ValidatorCodeV2{}, fmt.Errorf("P68 validator: owned Code exceeds provider bound: %d",
			len(e.code))
	}
	result.Code, err = e.finish()
	if err != nil {
		return ValidatorCodeV2{}, err
	}
	return result, nil
}

func validatorSnapshotFieldsV2() []struct{ offset, reg int } {
	return []struct{ offset, reg int }{
		{validatorProgramV2, regAX}, {validatorSlotV2, 10}, {validatorTicketV2, 11},
		{validatorControlV2, regR8}, {validatorLifecycleV2, 9}, {validatorGenerationV2, regDX},
	}
}

func emitValidatorQueryArgumentsV2(e *nativeEmitterV2, kind actorprogram.EntryKindV1) {
	e.load(10, regBP, validatorSlotV2)
	e.load(regAX, 10, 464)
	e.store(regBP, validatorDomainV2, regAX)
	e.load(regAX, 10, 472)
	e.store(regBP, validatorAuthorityV2, regAX)
	e.load(regDI, regBP, validatorLocatorV2)
	e.load(regAX, regDI, 40)
	e.store(regBP, validatorMappingV2, regAX)
	e.store(regSP, 0, regAX) // seventh SysV argument; callee observes [entry RSP+8]
	e.load(regDX, regDI, 16)
	e.mov(regAX, 10)
	e.register(0x29, true, regAX, regDX)
	e.branch("invalid", 0x0f, 0x82)
	e.imm32(regDX, 0)
	e.imm32(regCX, 896)
	e.emit(0x48, 0xf7, 0xf1)
	emitLocatorEqualLiteralV2(e, regDX, 0)
	e.arithmetic(0, regAX, 1)
	e.store(regBP, validatorOwnerHandleV2, regAX)
	e.mov(regCX, regAX)
	ownerKind := runtimeabi.MemoryDomainOwnerActorV2
	if kind == actorprogram.EntryKindTaskV1 {
		ownerKind = runtimeabi.MemoryDomainOwnerTaskV2
	}
	e.imm64(regDX, uint64(ownerKind))
	e.load(regDI, regBP, validatorDomainV2)
	e.load(regSI, regBP, validatorAuthorityV2)
	e.load(regR8, regBP, validatorGenerationV2)
	e.load(9, regBP, validatorSlotV2)
}

func emitValidatorAfterQueryV2(e *nativeEmitterV2) {
	// Treat every volatile register as destroyed by the private SysV query.
	// Recheck the worker as well, including actual FS, before using its current_actor.
	e.branch("worker", 0xe8)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	e.load(regDI, regBP, validatorLocatorV2)
	e.branch("activation", 0xe8)
	for _, field := range validatorSnapshotFieldsV2() {
		e.load(regCX, regBP, field.offset)
		emitWorkerEqualV2(e, field.reg, regCX)
	}
	e.load(regDI, regBP, validatorLocatorV2)
	e.branch("row", 0xe8)
	e.load(regCX, regBP, validatorProgramV2)
	emitWorkerEqualV2(e, regAX, regCX)
	e.load(regCX, regBP, validatorRowV2)
	emitWorkerEqualV2(e, 11, regCX)
}

func emitValidatorTerminalV2(e *nativeEmitterV2, kind actorprogram.EntryKindV1) {
	e.load(10, regBP, validatorSlotV2)
	e.load(11, regBP, validatorRowV2)
	e.load(regAX, workerRegisterV2, 40)
	emitWorkerEqualV2(e, regAX, 10)
	e.load(regAX, regBP, validatorOwnerHandleV2)
	e.arithmetic(5, regAX, 1)
	e.emit(0x48, 0x69, 0xc0)
	e.u32(896)
	e.load(regDX, regBP, validatorLocatorV2)
	e.load(regDX, regDX, 16)
	e.register(0x01, true, regAX, regDX)
	e.branch("invalid", 0x0f, 0x82)
	emitWorkerEqualV2(e, regAX, 10)
	for _, field := range []struct{ offset, saved int }{
		{0, validatorGenerationV2}, {8, validatorLifecycleV2},
		{464, validatorDomainV2}, {472, validatorAuthorityV2},
	} {
		e.load(regAX, 10, field.offset)
		e.load(regDX, regBP, field.saved)
		emitWorkerEqualV2(e, regAX, regDX)
	}
	e.load(regR8, regBP, validatorLocatorV2)
	e.load(regAX, regR8, 40)
	e.load(regDX, regBP, validatorMappingV2)
	emitWorkerEqualV2(e, regAX, regDX)
	e.load(regR8, regBP, validatorTicketV2)
	e.load(regAX, regR8, 0)
	e.load(regDX, regBP, validatorControlV2)
	emitWorkerEqualV2(e, regAX, regDX)
	e.emit(0x48, 0xc1, 0xea, 32, 0x48, 0xc1, 0xe2, 32)
	e.load(regAX, regR8, 168)
	emitWorkerEqualV2(e, regAX, regDX)
	e.load(regCX, regBP, validatorOwnerHandleV2)
	e.register(0x09, true, regDX, regCX)
	e.load(regAX, 10, 176)
	emitWorkerEqualV2(e, regAX, regDX)
	e.memory(0x8b, false, regAX, 10, 216)
	e.load(regDX, regBP, validatorProgramV2)
	emitWorkerEqualV2(e, regAX, regDX)
	e.load(regAX, 10, 280)
	emitLocatorEqualLiteralV2(e, regAX, uint64(kind-1))
	for word := 0; word < 4; word++ {
		e.load(regAX, 11, 416+word*8)
		e.load(regDX, regBP, validatorRowDigestV2+word*8)
		emitWorkerEqualV2(e, regAX, regDX)
		e.load(regAX, 10, 400+word*8)
		emitWorkerEqualV2(e, regAX, regDX)
	}
}
