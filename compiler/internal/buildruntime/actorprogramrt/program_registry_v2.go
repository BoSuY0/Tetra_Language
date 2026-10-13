package actorprogramrt

import (
	"encoding/binary"

	"tetra_language/compiler/internal/actorprogram"
)

const registryIndexV2 = 80
const registryActorsV2 = 88
const registryTasksV2 = 96

// BuildProgramRegistryCheckV2 emits the complete P61 content check needed by
// startup. RDI points to a trusted locator view. Its registry extent must be
// readable and immutable, and its expected digest must already be authenticated
// by the caller. This helper validates bytes, not mappings or source provenance.
// It does not publish or seal a locator and cannot grant dispatch authority.
//
// EAX is0 on success,1 on failure. All callee-saved registers are preserved.
// The complete registry digest is streamed with a zero self-digest field. Each
// dense row, key, row digest, global authority, kind count and strict key order
// is checked. Stack usage is bounded independently of the registry row count.
// Source constants, source-leaf bindings and final-image provenance still need
// their separate startup checks before this payload can authorize execution.
func BuildProgramRegistryCheckV2() ([]byte, error) {
	fragment, err := buildProgramRegistryFragmentV2()
	if err != nil {
		return nil, err
	}
	e := &nativeEmitterV2{}
	appendPayloadFragmentV2(e, "registry", fragment)
	return finishOwnedPayloadChecksV2(e)
}

func buildProgramRegistryFragmentV2() (payloadFragmentV2, error) {
	authority, err := actorprogram.CurrentAuthorityV1()
	if err != nil {
		return payloadFragmentV2{}, err
	}
	e := &nativeEmitterV2{}
	e.emit(0x55)
	e.arithmetic(5, regSP, programRowFrameV2)
	e.mov(regBP, regSP)
	e.emit(0xfc)
	e.store(regBP, programRowLocatorV2, regDI)
	emitWholeRegistryAddressV2(e)
	emitProgramRegistryHeaderV2(e, authority)
	emitWholeRegistryHashV2(e)
	e.imm32(regAX, 0)
	for _, offset := range []int{registryIndexV2, registryActorsV2, registryTasksV2} {
		e.store(regBP, offset, regAX)
	}
	e.label("next_row")
	e.load(regAX, regBP, registryIndexV2)
	e.load(regDX, regBP, programRowCountV2)
	e.cmp(regAX, regDX)
	e.branch("counts", 0x0f, 0x84)
	e.mov(regDX, regAX)
	e.arithmetic(0, regAX, actorprogram.FirstEntryIDV1)
	e.store(regBP, programRowIDV2, regAX)
	e.emit(0x48, 0x69, 0xd2)
	e.u32(actorprogram.RowBytesV1)
	e.arithmetic(0, regDX, actorprogram.HeaderBytesV1)
	e.load(regR8, regBP, programRowRegistryV2)
	e.register(0x01, true, regDX, regR8)
	e.store(regBP, programRowPointerV2, regDX)
	e.memory(0x8b, false, regAX, regDX, 4)
	e.arithmetic(7, regAX, 1<<16|actorprogram.RowVersionV1)
	e.branch("actor_row", 0x0f, 0x84)
	emitProgramRowFieldsV2(e, actorprogram.EntryKindTaskV1, authority)
	emitRegistryIncrementV2(e, registryTasksV2)
	e.branch("row_hash", 0xe9)
	e.label("actor_row")
	emitProgramRowFieldsV2(e, actorprogram.EntryKindActorV1, authority)
	emitRegistryIncrementV2(e, registryActorsV2)
	e.label("row_hash")
	emitProgramRowHashV2(e, actorprogram.ProgramKeyDigestDomainV1, 4, 380, 384)
	emitProgramRowHashV2(e, actorprogram.ProgramRowDigestDomainV1, 0, 416, 416)
	emitRegistryKeyOrderV2(e)
	e.label("ordered")
	emitRegistryIncrementV2(e, registryIndexV2)
	e.branch("next_row", 0xe9)
	e.label("counts")
	e.load(regR8, regBP, programRowRegistryV2)
	for _, field := range []struct{ offset, local int }{
		{24, registryActorsV2}, {28, registryTasksV2},
	} {
		e.memory(0x8b, false, regAX, regR8, field.offset)
		e.load(regDX, regBP, field.local)
		emitWorkerEqualV2(e, regAX, regDX)
	}
	e.imm32(regAX, 0)
	e.branch("return", 0xe9)
	e.label("invalid")
	e.imm32(regAX, 1)
	e.label("return")
	e.arithmetic(0, regSP, programRowFrameV2)
	e.emit(0x5d, 0xc3)
	return finishPayloadFragmentV2(e)
}

func emitWholeRegistryAddressV2(e *nativeEmitterV2) {
	e.load(regR8, regDI, 288)
	emitWorkerPointerV2(e, regR8, 64, actorprogram.HeaderBytesV1)
	e.store(regBP, programRowRegistryV2, regR8)
	e.load(regAX, regDI, 296)
	e.arithmetic(7, regAX, actorprogram.HeaderBytesV1)
	e.branch("invalid", 0x0f, 0x82)
	e.arithmetic(7, regAX, actorprogram.MaxRegistryExtentBytesV1)
	e.branch("invalid", 0x0f, 0x87)
	e.mov(regDX, regR8)
	e.register(0x01, true, regDX, regAX)
	e.branch("invalid", 0x0f, 0x82)
	e.arithmetic(5, regAX, actorprogram.HeaderBytesV1)
	e.imm32(regDX, 0)
	e.imm32(regCX, actorprogram.RowBytesV1)
	e.emit(0x48, 0xf7, 0xf1)
	emitLocatorEqualLiteralV2(e, regDX, 0)
	e.store(regBP, programRowCountV2, regAX)
}

func emitWholeRegistryHashV2(e *nativeEmitterV2) {
	const descriptors = 128
	const prefixAt = 192
	const zerosAt = 240
	prefix := []byte(actorprogram.RegistryDigestDomainV1)
	for offset := 0; offset < len(prefix); offset += 8 {
		var word [8]byte
		copy(word[:], prefix[offset:])
		e.imm64(regAX, binary.LittleEndian.Uint64(word[:]))
		e.store(regBP, prefixAt+offset, regAX)
	}
	e.imm32(regAX, 0)
	for offset := 0; offset < 32; offset += 8 {
		e.store(regBP, zerosAt+offset, regAX)
	}
	e.lea(regAX, regBP, prefixAt)
	e.store(regBP, descriptors, regAX)
	e.imm32(regAX, uint32(len(prefix)))
	e.store(regBP, descriptors+8, regAX)
	e.load(regAX, regBP, programRowRegistryV2)
	e.store(regBP, descriptors+16, regAX)
	e.imm32(regAX, 48)
	e.store(regBP, descriptors+24, regAX)
	e.lea(regAX, regBP, zerosAt)
	e.store(regBP, descriptors+32, regAX)
	e.imm32(regAX, 32)
	e.store(regBP, descriptors+40, regAX)
	e.load(regAX, regBP, programRowRegistryV2)
	e.arithmetic(0, regAX, 80)
	e.store(regBP, descriptors+48, regAX)
	e.load(regDI, regBP, programRowLocatorV2)
	e.load(regAX, regDI, 296)
	e.arithmetic(5, regAX, 80)
	e.store(regBP, descriptors+56, regAX)
	e.lea(regDI, regBP, descriptors)
	e.imm32(regSI, 4)
	e.lea(regDX, regBP, programRowDigestV2)
	e.branch("sha_segments", 0xe8)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	e.load(regR8, regBP, programRowRegistryV2)
	for word := 0; word < 4; word++ {
		e.load(regAX, regBP, programRowDigestV2+word*8)
		e.load(regDX, regR8, 48+word*8)
		emitWorkerEqualV2(e, regAX, regDX)
	}
}

func emitRegistryIncrementV2(e *nativeEmitterV2, offset int) {
	e.load(regAX, regBP, offset)
	e.arithmetic(0, regAX, 1)
	e.store(regBP, offset, regAX)
}

func emitRegistryKeyOrderV2(e *nativeEmitterV2) {
	e.load(regAX, regBP, registryIndexV2)
	e.arithmetic(7, regAX, 0)
	e.branch("ordered", 0x0f, 0x84)
	e.load(regR8, regBP, programRowPointerV2)
	for word := 0; word < 4; word++ {
		e.load(regAX, regR8, 384+word*8)
		e.load(regDX, regR8, 384-actorprogram.RowBytesV1+word*8)
		e.emit(0x48, 0x0f, 0xc8, 0x48, 0x0f, 0xca) // bswap rax; bswap rdx
		e.cmp(regAX, regDX)
		e.branch("invalid", 0x0f, 0x82)
		e.branch("ordered", 0x0f, 0x87)
	}
	e.branch("invalid", 0xe9)
}
