package actorprogramrt

import (
	"encoding/binary"

	"tetra_language/compiler/internal/actorprogram"
)

const leafRegistryV2 = 64
const leafCountV2 = 80
const leafIndexV2 = 96
const leafRegistryRowV2 = 104
const leafOwnedEndV2 = 112
const leafAlignedEndV2 = 120

// BuildLeafDirectoryCheckV2 checks the complete successor leaf payload.
// RDI is an authenticated locator view, RSI the final leaf Code base, and RDX
// its exact extent. The caller must already have checked the complete P61
// registry and proved immutable readable mappings and the locator's digest.
// EAX returns 0 for valid bytes and 1 otherwise. The helper preserves all SysV
// saved registers and clears DF.
//
// This checks every row's P61 binding, exact v3 leaf ABI, Code hash, canonical
// padding, whole-directory digest, and first LEA R11 relocation. It does not
// prove source body semantics, relocation manifest contents, compiler origin,
// or a link permit. It creates no mapping or dispatch authority.
func BuildLeafDirectoryCheckV2() ([]byte, error) {
	fragment, err := buildLeafDirectoryFragmentV2()
	if err != nil {
		return nil, err
	}
	e := &nativeEmitterV2{}
	appendPayloadFragmentV2(e, "leaf_directory", fragment)
	return finishOwnedPayloadChecksV2(e)
}

func buildLeafDirectoryFragmentV2() (payloadFragmentV2, error) {
	actorABI, err := actorprogram.DispatchRoleCallABIDigestV3(
		actorprogram.DispatchRoleActorLeafV3,
	)
	if err != nil {
		return payloadFragmentV2{}, err
	}
	taskABI, err := actorprogram.DispatchRoleCallABIDigestV3(
		actorprogram.DispatchRoleTaskLeafV3,
	)
	if err != nil {
		return payloadFragmentV2{}, err
	}
	e := &nativeEmitterV2{}
	e.emit(0x55)
	e.arithmetic(5, regSP, directoryFrameV2)
	e.mov(regBP, regSP)
	e.emit(0xfc)
	e.store(regBP, directoryLocatorV2, regDI)
	e.store(regBP, directoryCodeV2, regSI)
	e.store(regBP, directoryCodeBytesV2, regDX)
	emitLeafDirectoryBoundsV2(e)
	emitLeafDirectoryHeaderV2(e)
	emitDirectoryHashV2(e, actorprogram.LeafDirectoryContentDomainV2, 48, 0, 392, 400)
	e.imm32(regAX, 0)
	e.store(regBP, leafIndexV2, regAX)
	e.store(regBP, directoryPreviousEndV2, regAX)
	e.label("next_leaf")
	e.load(regAX, regBP, leafIndexV2)
	e.load(regDX, regBP, leafCountV2)
	e.cmp(regAX, regDX)
	e.branch("leaf_tail", 0x0f, 0x84)
	emitLeafDirectoryRowV2(e, actorABI, taskABI)
	e.load(regAX, regBP, leafIndexV2)
	e.arithmetic(0, regAX, 1)
	e.store(regBP, leafIndexV2, regAX)
	e.branch("next_leaf", 0xe9)
	e.label("leaf_tail")
	e.load(regAX, regBP, directoryPreviousEndV2)
	e.load(regDX, regBP, directoryCodeBytesV2)
	emitWorkerEqualV2(e, regAX, regDX)
	emitDirectoryReturnV2(e)
	return finishPayloadFragmentV2(e)
}

func emitLeafDirectoryBoundsV2(e *nativeEmitterV2) {
	e.load(regR8, regDI, 288)
	emitWorkerPointerV2(e, regR8, 64, actorprogram.HeaderBytesV1)
	e.store(regBP, leafRegistryV2, regR8)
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
	e.arithmetic(7, regAX, 4096)
	e.branch("invalid", 0x0f, 0x87)
	e.store(regBP, leafCountV2, regAX)

	e.load(regDI, regBP, directoryLocatorV2)
	e.load(regR8, regDI, 384)
	emitWorkerPointerV2(e, regR8, 64, actorprogram.LeafDirectoryHeaderBytesV2)
	e.store(regBP, directoryBaseV2, regR8)
	e.load(regAX, regBP, leafCountV2)
	e.emit(0x48, 0x69, 0xc0)
	e.u32(actorprogram.LeafDirectoryRowBytesV2)
	e.arithmetic(0, regAX, actorprogram.LeafDirectoryHeaderBytesV2)
	e.load(regDX, regDI, 392)
	emitWorkerEqualV2(e, regAX, regDX)
	e.register(0x01, true, regAX, regR8)
	e.branch("invalid", 0x0f, 0x82)

	e.load(regR8, regBP, directoryCodeV2)
	emitWorkerPointerV2(e, regR8, 16, 1)
	e.load(regAX, regBP, directoryCodeBytesV2)
	e.arithmetic(7, regAX, actorprogram.LeafMaxSectionBytesV2)
	e.branch("invalid", 0x0f, 0x87)
	e.register(0x01, true, regAX, regR8)
	e.branch("invalid", 0x0f, 0x82)
	e.load(regDX, regBP, directoryCodeBytesV2)
	e.arithmetic(7, regDX, 0)
	e.branch("leaf_bounds_done", 0x0f, 0x84)
	e.load(regDX, regBP, leafRegistryV2)
	e.cmp(regAX, regDX)
	e.branch("leaf_registry_disjoint", 0x0f, 0x86)
	e.load(regDI, regBP, directoryLocatorV2)
	e.load(regCX, regDI, 296)
	e.register(0x01, true, regDX, regCX)
	e.cmp(regDX, regR8)
	e.branch("invalid", 0x0f, 0x87)
	e.label("leaf_registry_disjoint")
	e.load(regDX, regBP, directoryBaseV2)
	e.cmp(regAX, regDX)
	e.branch("leaf_bounds_done", 0x0f, 0x86)
	e.load(regDI, regBP, directoryLocatorV2)
	e.load(regCX, regDI, 392)
	e.register(0x01, true, regDX, regCX)
	e.cmp(regDX, regR8)
	e.branch("invalid", 0x0f, 0x87)
	e.label("leaf_bounds_done")
}

func emitLeafDirectoryHeaderV2(e *nativeEmitterV2) {
	e.load(regR8, regBP, directoryBaseV2)
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{0, binary.LittleEndian.Uint64([]byte("TATPLD2\x00"))},
		{8, 128<<32 | 2}, {40, actorprogram.TargetIDV1},
		{80, 0}, {88, 0}, {96, 0}, {104, 0}, {112, 0}, {120, 0},
	} {
		e.load(regAX, regR8, field.offset)
		emitLocatorEqualLiteralV2(e, regAX, field.value)
	}
	e.memory(0x8b, false, regAX, regR8, 16)
	emitLocatorEqualLiteralV2(e, regAX, actorprogram.LeafDirectoryRowBytesV2)
	e.memory(0x8b, false, regAX, regR8, 20)
	e.load(regDX, regBP, leafCountV2)
	emitWorkerEqualV2(e, regAX, regDX)
	e.load(regAX, regR8, 24)
	e.load(regDI, regBP, leafRegistryV2)
	e.load(regDX, regDI, 24)
	emitWorkerEqualV2(e, regAX, regDX)
	e.load(regAX, regR8, 32)
	e.load(regDX, regBP, directoryCodeBytesV2)
	emitWorkerEqualV2(e, regAX, regDX)
}

func emitLeafDirectoryRowV2(
	e *nativeEmitterV2, actorABI, taskABI actorprogram.DigestV1,
) {
	e.load(regAX, regBP, leafIndexV2)
	e.emit(0x48, 0x69, 0xc0)
	e.u32(actorprogram.LeafDirectoryRowBytesV2)
	e.arithmetic(0, regAX, actorprogram.LeafDirectoryHeaderBytesV2)
	e.load(regR8, regBP, directoryBaseV2)
	e.register(0x01, true, regR8, regAX)
	e.store(regBP, directoryRowV2, regR8)
	e.load(regAX, regBP, leafIndexV2)
	e.emit(0x48, 0x69, 0xc0)
	e.u32(actorprogram.RowBytesV1)
	e.arithmetic(0, regAX, actorprogram.HeaderBytesV1)
	e.load(regSI, regBP, leafRegistryV2)
	e.register(0x01, true, regSI, regAX)
	e.store(regBP, leafRegistryRowV2, regSI)
	e.memory(0x8b, false, regAX, regR8, 0)
	e.load(regDX, regBP, leafIndexV2)
	e.arithmetic(0, regDX, actorprogram.FirstEntryIDV1)
	emitWorkerEqualV2(e, regAX, regDX)
	e.memory(0x8b, false, regAX, regSI, 0)
	emitWorkerEqualV2(e, regAX, regDX)
	e.memory(0x8b, false, regAX, regSI, 4)
	e.arithmetic(7, regAX, 1<<16|actorprogram.RowVersionV1)
	e.branch("actor_leaf", 0x0f, 0x84)
	emitLocatorEqualLiteralV2(e, regAX, 2<<16|actorprogram.RowVersionV1)
	emitLeafKindV2(e, actorprogram.EntryKindTaskV1,
		actorprogram.SpawnOperationTaskV1, taskABI)
	e.branch("leaf_kind_done", 0xe9)
	e.label("actor_leaf")
	emitLeafKindV2(e, actorprogram.EntryKindActorV1,
		actorprogram.SpawnOperationActorV1, actorABI)
	e.label("leaf_kind_done")
	for word := 0; word < 4; word++ {
		e.load(regAX, regR8, 32+word*8)
		e.load(regDX, regSI, 416+word*8)
		emitWorkerEqualV2(e, regAX, regDX)
		e.load(regAX, regR8, 64+word*8)
		e.load(regDX, regSI, 32+word*8)
		emitWorkerEqualV2(e, regAX, regDX)
	}
	e.load(regAX, regR8, 24)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	emitDirectoryNonzeroDigestV2(e, 128)
	emitDirectoryNonzeroDigestV2(e, 160)
	emitLeafCodeV2(e)
}

func emitLeafKindV2(
	e *nativeEmitterV2, kind actorprogram.EntryKindV1, operation uint16,
	abi actorprogram.DigestV1,
) {
	e.load(regSI, regBP, leafRegistryRowV2)
	e.memory(0x8b, false, regAX, regSI, 12)
	emitLocatorEqualLiteralV2(e, regAX, uint64(operation))
	e.load(regR8, regBP, directoryRowV2)
	e.memory(0x8b, false, regAX, regR8, 4)
	emitLocatorEqualLiteralV2(e, regAX, uint64(operation)<<16|uint64(kind))
	for word := 0; word < 4; word++ {
		e.load(regAX, regR8, 96+word*8)
		emitLocatorEqualLiteralV2(e, regAX, binary.LittleEndian.Uint64(abi[word*8:]))
	}
}

func emitLeafCodeV2(e *nativeEmitterV2) {
	e.load(regR8, regBP, directoryRowV2)
	e.load(regAX, regR8, 8)
	e.load(regDX, regBP, directoryPreviousEndV2)
	emitWorkerEqualV2(e, regAX, regDX)
	e.memory(0x8b, false, regCX, regR8, 16)
	e.arithmetic(7, regCX, 7)
	e.branch("invalid", 0x0f, 0x82)
	e.arithmetic(7, regCX, actorprogram.LeafMaxOwnedCodeBytesV2)
	e.branch("invalid", 0x0f, 0x87)
	e.mov(regAX, regCX)
	e.arithmetic(0, regAX, 15)
	e.arithmetic(4, regAX, -16)
	e.memory(0x8b, false, regDX, regR8, 20)
	emitWorkerEqualV2(e, regAX, regDX)
	e.load(regAX, regR8, 8)
	e.register(0x01, true, regAX, regCX)
	e.branch("invalid", 0x0f, 0x82)
	e.store(regBP, leafOwnedEndV2, regAX)
	e.load(regDX, regR8, 8)
	e.memory(0x8b, false, regCX, regR8, 20)
	e.register(0x01, true, regDX, regCX)
	e.branch("invalid", 0x0f, 0x82)
	e.load(regCX, regBP, directoryCodeBytesV2)
	e.cmp(regDX, regCX)
	e.branch("invalid", 0x0f, 0x87)
	e.store(regBP, directoryPreviousEndV2, regDX)
	e.store(regBP, leafAlignedEndV2, regDX)
	emitLeafPaddingV2(e)
	e.load(regR8, regBP, directoryRowV2)
	e.load(regDI, regBP, directoryCodeV2)
	e.load(regAX, regR8, 8)
	e.register(0x01, true, regDI, regAX)
	emitLeafFirstLEAV2(e)
	e.memory(0x8b, false, regSI, regR8, 16)
	e.lea(regDX, regBP, directoryDigestV2)
	e.branch("sha256", 0xe8)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	e.load(regR8, regBP, directoryRowV2)
	for word := 0; word < 4; word++ {
		e.load(regAX, regBP, directoryDigestV2+word*8)
		e.load(regDX, regR8, 128+word*8)
		emitWorkerEqualV2(e, regAX, regDX)
	}
}

func emitLeafPaddingV2(e *nativeEmitterV2) {
	e.load(regSI, regBP, directoryCodeV2)
	e.load(regAX, regBP, leafOwnedEndV2)
	e.register(0x01, true, regSI, regAX)
	e.load(regDI, regBP, directoryCodeV2)
	e.load(regAX, regBP, leafAlignedEndV2)
	e.register(0x01, true, regDI, regAX)
	e.label("leaf_padding")
	e.cmp(regSI, regDI)
	e.branch("leaf_padding_done", 0x0f, 0x84)
	e.imm32(regAX, 0)
	e.memory(0x8a, false, regAX, regSI, 0)
	e.arithmetic(7, regAX, 0x90)
	e.branch("invalid", 0x0f, 0x85)
	e.arithmetic(0, regSI, 1)
	e.branch("leaf_padding", 0xe9)
	e.label("leaf_padding_done")
}

// Compare the encoded displacement with DirectRel32V2 semantics. Ordering
// checks prevent a modulo-2^64 address wrap from appearing as a valid rel32.
func emitLeafFirstLEAV2(e *nativeEmitterV2) {
	e.memory(0x8b, false, regAX, regDI, 0)
	e.arithmetic(4, regAX, 0x00ff_ffff)
	emitLocatorEqualLiteralV2(e, regAX, 0x001d_8d4c)
	e.lea(regAX, regDI, 7)
	e.load(regSI, regBP, leafRegistryRowV2)
	e.cmp(regSI, regAX)
	e.branch("leaf_forward", 0x0f, 0x83)
	e.mov(regCX, regAX)
	e.register(0x29, true, regCX, regSI)
	e.imm64(regDX, 1<<31)
	e.cmp(regCX, regDX)
	e.branch("invalid", 0x0f, 0x87)
	e.mov(regDX, regSI)
	e.register(0x29, true, regDX, regAX)
	e.branch("leaf_displacement", 0xe9)
	e.label("leaf_forward")
	e.mov(regDX, regSI)
	e.register(0x29, true, regDX, regAX)
	e.imm64(regCX, 1<<31-1)
	e.cmp(regDX, regCX)
	e.branch("invalid", 0x0f, 0x87)
	e.label("leaf_displacement")
	e.memory(0x63, true, regAX, regDI, 3)
	emitWorkerEqualV2(e, regAX, regDX)
}
