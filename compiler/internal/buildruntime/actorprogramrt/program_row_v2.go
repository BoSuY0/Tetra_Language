package actorprogramrt

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
)

const programRowFrameV2 = 640
const programRowDigestV2 = 0
const programRowLocatorV2 = 32
const programRowSlotV2 = 40
const programRowIDV2 = 48
const programRowRegistryV2 = 56
const programRowPointerV2 = 64
const programRowCountV2 = 72
const programRowPreimageV2 = 128

// BuildProgramRowCheckV2 emits the selected-row check for an authenticated P68
// caller. RDI is the sealed locator, R10 the range-proven slot, and RAX the full
// entry ID. Startup must have authenticated the complete immutable registry,
// its mapping and all source/leaf bindings. This helper cannot establish them.
//
// Success returns EAX=entry ID, R10=slot, R11=row. Failure clears those outputs.
// The row key/hash, kind, global authority and ActorSlot row identity are checked
// without source-state access or shared mutation. All SysV saved registers stay
// unchanged. SHA and its direct calls are owned local Code, never imports.
func BuildProgramRowCheckV2(kind actorprogram.EntryKindV1) ([]byte, error) {
	if kind != actorprogram.EntryKindActorV1 && kind != actorprogram.EntryKindTaskV1 {
		return nil, fmt.Errorf("P68 program row: invalid kind %d", kind)
	}
	authority, err := actorprogram.CurrentAuthorityV1()
	if err != nil {
		return nil, err
	}
	sha, err := trustedunits.BuildOwnedSHA256CodeV1()
	if err != nil {
		return nil, err
	}
	e := &nativeEmitterV2{}
	e.emit(0x55)
	e.arithmetic(5, regSP, programRowFrameV2)
	e.mov(regBP, regSP)
	e.store(regBP, programRowLocatorV2, regDI)
	e.store(regBP, programRowSlotV2, 10)
	e.store(regBP, programRowIDV2, regAX)
	e.arithmetic(7, regAX, actorprogram.FirstEntryIDV1)
	e.branch("invalid", 0x0f, 0x82)
	e.arithmetic(7, regAX, actorprogram.LastEntryIDV1)
	e.branch("invalid", 0x0f, 0x87)
	e.emit(0xfc)
	emitProgramRowAddressV2(e)
	emitProgramRegistryHeaderV2(e, authority)
	emitProgramRowFieldsV2(e, kind, authority)
	emitProgramRowHashV2(e, actorprogram.ProgramKeyDigestDomainV1, 4, 380, 384)
	emitProgramRowHashV2(e, actorprogram.ProgramRowDigestDomainV1, 0, 416, 416)
	e.load(10, regBP, programRowSlotV2)
	e.load(11, regBP, programRowPointerV2)
	for word := 0; word < 4; word++ {
		e.load(regAX, 10, 400+word*8)
		e.load(regDX, 11, 416+word*8)
		emitWorkerEqualV2(e, regAX, regDX)
	}
	e.memory(0x8b, false, regAX, 10, 216)
	e.load(regDX, regBP, programRowIDV2)
	emitWorkerEqualV2(e, regAX, regDX)
	e.load(regAX, 10, 280)
	emitLocatorEqualLiteralV2(e, regAX, uint64(kind-1))
	e.load(regAX, regBP, programRowIDV2)
	e.branch("return", 0xe9)
	e.label("invalid")
	for _, reg := range []int{regAX, 10, 11} {
		e.imm32(reg, 0)
	}
	e.label("return")
	e.arithmetic(0, regSP, programRowFrameV2)
	e.emit(0x5d, 0xc3)
	for len(e.code)%16 != 0 {
		e.emit(0x90)
	}
	e.label("sha256")
	e.code = append(e.code, sha...)
	if len(e.code) > actorprogram.ProviderMaxOwnedCodeBytesV2 {
		return nil, fmt.Errorf("P68 program row: owned Code exceeds provider bound")
	}
	return e.finish()
}

func emitProgramRowAddressV2(e *nativeEmitterV2) {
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
	e.load(regDX, regBP, programRowIDV2)
	e.arithmetic(5, regDX, actorprogram.FirstEntryIDV1)
	e.cmp(regDX, regAX)
	e.branch("invalid", 0x0f, 0x83)
	e.emit(0x48, 0x69, 0xd2) // imul rdx,rdx,448; bounded index
	e.u32(actorprogram.RowBytesV1)
	e.arithmetic(0, regDX, actorprogram.HeaderBytesV1)
	e.register(0x01, true, regDX, regR8)
	e.branch("invalid", 0x0f, 0x82)
	e.store(regBP, programRowPointerV2, regDX)
}

func emitProgramRegistryHeaderV2(e *nativeEmitterV2, authority actorprogram.AuthorityV1) {
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{0, binary.LittleEndian.Uint64([]byte(actorprogram.RegistryMagicV1))},
		{8, uint64(actorprogram.HeaderBytesV1)<<32 | actorprogram.HeaderVersionV1},
		{32, actorprogram.TargetIDV1}, {112, 0}, {120, 0},
	} {
		e.load(regAX, regR8, field.offset)
		emitLocatorEqualLiteralV2(e, regAX, field.value)
	}
	e.memory(0x8b, false, regAX, regR8, 16)
	emitLocatorEqualLiteralV2(e, regAX, actorprogram.RowBytesV1)
	e.memory(0x8b, false, regAX, regR8, 20)
	e.load(regDX, regBP, programRowCountV2)
	emitWorkerEqualV2(e, regAX, regDX)
	e.memory(0x8b, false, regAX, regR8, 24)
	e.cmp(regAX, regDX)
	e.branch("invalid", 0x0f, 0x87)
	e.memory(0x8b, false, regCX, regR8, 28)
	e.cmp(regCX, regDX)
	e.branch("invalid", 0x0f, 0x87)
	e.register(0x01, true, regAX, regCX)
	emitWorkerEqualV2(e, regAX, regDX)
	e.emit(0x48, 0x69, 0xd2)
	e.u32(actorprogram.RowBytesV1)
	e.load(regAX, regR8, 40)
	emitWorkerEqualV2(e, regAX, regDX)
	e.load(regDI, regBP, programRowLocatorV2)
	for word := 0; word < 4; word++ {
		e.load(regAX, regR8, 48+word*8)
		e.load(regDX, regDI, 304+word*8)
		emitWorkerEqualV2(e, regAX, regDX)
		e.load(regAX, regR8, 80+word*8)
		emitLocatorEqualLiteralV2(e, regAX,
			binary.LittleEndian.Uint64(authority.ActorEntryABIDigest[word*8:word*8+8]))
	}
}

func emitProgramRowFieldsV2(
	e *nativeEmitterV2, kind actorprogram.EntryKindV1, authority actorprogram.AuthorityV1,
) {
	e.load(regR8, regBP, programRowPointerV2)
	e.memory(0x8b, false, regAX, regR8, 0)
	e.load(regDX, regBP, programRowIDV2)
	emitWorkerEqualV2(e, regAX, regDX)
	e.memory(0x8b, false, regAX, regR8, 4)
	emitLocatorEqualLiteralV2(e, regAX, uint64(kind)<<16|actorprogram.RowVersionV1)
	operation := actorprogram.SpawnOperationActorV1
	mask := actorprogram.BindingMaskActorV1
	nonzero := []int{32, 64, 96, 128, 256}
	zeroStart, zeroEnd := 160, 224
	if kind == actorprogram.EntryKindTaskV1 {
		operation = actorprogram.SpawnOperationTaskV1
		mask = actorprogram.BindingMaskTaskV1
		nonzero = append(nonzero, 160, 192)
		zeroStart, zeroEnd = 224, 256
	} else {
		nonzero = append(nonzero, 224)
	}
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{8, uint64(operation)<<32 | actorprogram.RowBytesV1},
		{16, uint64(tobj.SymbolSectionCodeV1)<<32 | uint64(mask)}, {24, 0},
	} {
		e.load(regAX, regR8, field.offset)
		emitLocatorEqualLiteralV2(e, regAX, field.value)
	}
	for _, offset := range nonzero {
		e.imm32(regAX, 0)
		for word := 0; word < 4; word++ {
			e.load(regDX, regR8, offset+word*8)
			e.register(0x09, true, regAX, regDX)
		}
		emitLocatorNonzeroV2(e, regAX)
	}
	for offset := zeroStart; offset < zeroEnd; offset += 8 {
		e.load(regAX, regR8, offset)
		emitLocatorEqualLiteralV2(e, regAX, 0)
	}
	for _, field := range []struct {
		offset int
		digest [32]byte
	}{
		{288, authority.ActorEntryABIDigest}, {320, authority.ActorSourceAPIDigest},
		{352, authority.MemoryCallABIDigest},
	} {
		for word := 0; word < 4; word++ {
			e.load(regAX, regR8, field.offset+word*8)
			emitLocatorEqualLiteralV2(e, regAX,
				binary.LittleEndian.Uint64(field.digest[word*8:word*8+8]))
		}
	}
}

func emitProgramRowHashV2(e *nativeEmitterV2, domain string, start, size, digest int) {
	prefix := []byte(domain)
	for offset := 0; offset < len(prefix); offset += 8 {
		var word [8]byte
		copy(word[:], prefix[offset:])
		e.imm64(regAX, binary.LittleEndian.Uint64(word[:]))
		e.store(regBP, programRowPreimageV2+offset, regAX)
	}
	e.load(regSI, regBP, programRowPointerV2)
	e.arithmetic(0, regSI, int32(start))
	e.lea(regDI, regBP, programRowPreimageV2+len(prefix))
	e.imm32(regCX, uint32(size))
	e.emit(0xf3, 0xa4)
	e.lea(regDI, regBP, programRowPreimageV2)
	e.imm32(regSI, uint32(len(prefix)+size))
	e.lea(regDX, regBP, programRowDigestV2)
	e.branch("sha256", 0xe8)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	e.load(regR8, regBP, programRowPointerV2)
	for word := 0; word < 4; word++ {
		e.load(regAX, regBP, programRowDigestV2+word*8)
		e.load(regDX, regR8, digest+word*8)
		emitWorkerEqualV2(e, regAX, regDX)
	}
}
