package actorprogramrt

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/actorprogram"
)

const directoryFrameV2 = 384
const directoryDigestV2 = 0
const directoryLocatorV2 = 32
const directoryBaseV2 = 40
const directoryCodeV2 = 48
const directoryCodeBytesV2 = 56
const directoryPreviousEndV2 = 72
const directoryRowV2 = 88
const directoryDescriptorsV2 = 160
const directoryPrefixV2 = 224
const directoryZerosV2 = 320

const providerDirectoryHashDomainV2 = "" +
	"tetra.actor-task-program-provider-directory.byte-bound.linux-x64.v2\x00"

// BuildProviderDirectoryCheckV2 checks the complete successor provider payload.
// RDI is an authenticated locator view, RSI the final provider Code base and RDX
// its exact extent. The caller must prove these immutable readable mappings and
// the expected locator digest before calling. EAX returns0 for valid bytes,1
// otherwise. The helper preserves all SysV saved registers and clears DF.
//
// This checks the six role ABIs, permit identity, shared unit, canonical Code
// extents/padding and every owned Code hash. It does not decode actual edges or
// prove that symbol, unit or edge digests have trusted provenance. It creates no
// permit, mapping capability or dispatch authority, and remains unselected.
func BuildProviderDirectoryCheckV2() ([]byte, error) {
	fragment, err := buildProviderDirectoryFragmentV2()
	if err != nil {
		return nil, err
	}
	e := &nativeEmitterV2{}
	appendPayloadFragmentV2(e, "provider_directory", fragment)
	return finishOwnedPayloadChecksV2(e)
}

func buildProviderDirectoryFragmentV2() (payloadFragmentV2, error) {
	e := &nativeEmitterV2{}
	e.emit(0x55)
	e.arithmetic(5, regSP, directoryFrameV2)
	e.mov(regBP, regSP)
	e.emit(0xfc)
	e.store(regBP, directoryLocatorV2, regDI)
	e.store(regBP, directoryCodeV2, regSI)
	e.store(regBP, directoryCodeBytesV2, regDX)
	emitProviderDirectoryBoundsV2(e)
	emitProviderDirectoryHeaderV2(e)
	emitDirectoryHashV2(e, providerDirectoryHashDomainV2,
		40, actorprogram.ProviderDirectoryBytesV2, 0, 352)
	e.imm32(regAX, 0)
	e.store(regBP, directoryPreviousEndV2, regAX)
	for index, role := range []actorprogram.DispatchRoleV3{
		actorprogram.DispatchRoleActorTrampolineV3, actorprogram.DispatchRoleTaskTrampolineV3,
		actorprogram.DispatchRoleActorValidatorV3, actorprogram.DispatchRoleTaskValidatorV3,
		actorprogram.DispatchRoleFatalV3, actorprogram.DispatchRoleStartupVerifierV3,
	} {
		abi, err := actorprogram.DispatchRoleCallABIDigestV3(role)
		if err != nil {
			return payloadFragmentV2{}, err
		}
		kind, operation := uint64(0), uint64(0)
		if index < 4 {
			kind, operation = 1, actorprogram.SpawnOperationActorV1
			if index%2 == 1 {
				kind, operation = 2, actorprogram.SpawnOperationTaskV1
			}
		}
		e.load(regR8, regBP, directoryBaseV2)
		e.arithmetic(0, regR8, int32(128+index*192))
		e.store(regBP, directoryRowV2, regR8)
		e.load(regAX, regR8, 0)
		emitLocatorEqualLiteralV2(e, regAX, uint64(index+1)|kind<<16|operation<<32)
		e.memory(0x8b, false, regAX, regR8, 20)
		emitLocatorEqualLiteralV2(e, regAX, actorprogram.ProviderCodeAlignmentBytesV2)
		e.memory(0x8b, false, regAX, regR8, 188)
		emitLocatorEqualLiteralV2(e, regAX, 0)
		for _, offset := range []int{24, 88, 120, 152} {
			emitDirectoryNonzeroDigestV2(e, offset)
		}
		e.load(regDI, regBP, directoryBaseV2)
		for word := 0; word < 4; word++ {
			e.load(regAX, regR8, 56+word*8)
			emitLocatorEqualLiteralV2(e, regAX, binary.LittleEndian.Uint64(abi[word*8:]))
			e.load(regAX, regR8, 88+word*8)
			e.load(regDX, regDI, 128+88+word*8)
			emitWorkerEqualV2(e, regAX, regDX)
		}
		emitDirectoryCodeV2(e, fmt.Sprintf("role%d", index), 8, 16, 120, 1)
	}
	e.load(regAX, regBP, directoryPreviousEndV2)
	e.load(regDX, regBP, directoryCodeBytesV2)
	emitWorkerEqualV2(e, regAX, regDX)
	emitDirectoryReturnV2(e)
	return finishPayloadFragmentV2(e)
}

func emitProviderDirectoryBoundsV2(e *nativeEmitterV2) {
	e.load(regR8, regDI, 336)
	emitWorkerPointerV2(e, regR8, 64, actorprogram.ProviderDirectoryBytesV2)
	e.store(regBP, directoryBaseV2, regR8)
	e.load(regAX, regDI, 344)
	emitLocatorEqualLiteralV2(e, regAX, actorprogram.ProviderDirectoryBytesV2)
	e.load(regR8, regBP, directoryCodeV2)
	emitWorkerPointerV2(e, regR8, actorprogram.ProviderCodeAlignmentBytesV2, 1)
	e.load(regAX, regBP, directoryCodeBytesV2)
	emitLocatorNonzeroV2(e, regAX)
	e.arithmetic(7, regAX, actorprogram.ProviderMaxSectionBytesV2)
	e.branch("invalid", 0x0f, 0x87)
	e.register(0x01, true, regAX, regR8)
	e.branch("invalid", 0x0f, 0x82)
	e.load(regDX, regBP, directoryBaseV2)
	e.cmp(regAX, regDX)
	e.branch("disjoint", 0x0f, 0x86)
	e.arithmetic(0, regDX, actorprogram.ProviderDirectoryBytesV2)
	e.cmp(regDX, regR8)
	e.branch("invalid", 0x0f, 0x87)
	e.label("disjoint")
}

func emitProviderDirectoryHeaderV2(e *nativeEmitterV2) {
	e.load(regR8, regBP, directoryBaseV2)
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{0, binary.LittleEndian.Uint64([]byte("TATPVD3\x00"))},
		{8, 128<<32 | 2}, {16, 6<<32 | 192}, {24, actorprogram.TargetIDV1},
		{104, 0}, {112, 0}, {120, 0},
	} {
		e.load(regAX, regR8, field.offset)
		emitLocatorEqualLiteralV2(e, regAX, field.value)
	}
	e.load(regAX, regR8, 32)
	e.load(regDX, regBP, directoryCodeBytesV2)
	emitWorkerEqualV2(e, regAX, regDX)
	permit := actorprogram.BuiltinPermitContractDigestV2()
	for word := 0; word < 4; word++ {
		e.load(regAX, regR8, 72+word*8)
		emitLocatorEqualLiteralV2(e, regAX, binary.LittleEndian.Uint64(permit[word*8:]))
	}
}

// Both inputs are trusted immutable extents. The digest uses four segments so
// it never copies a size-dependent payload onto the native stack.
func emitDirectoryHashV2(
	e *nativeEmitterV2, domain string, digest, size, sizeAt, expected int,
) {
	for offset := 0; offset < len(domain); offset += 8 {
		var word [8]byte
		copy(word[:], domain[offset:])
		e.imm64(regAX, binary.LittleEndian.Uint64(word[:]))
		e.store(regBP, directoryPrefixV2+offset, regAX)
	}
	e.imm32(regAX, 0)
	for offset := 0; offset < 32; offset += 8 {
		e.store(regBP, directoryZerosV2+offset, regAX)
	}
	e.lea(regAX, regBP, directoryPrefixV2)
	e.store(regBP, directoryDescriptorsV2, regAX)
	e.imm32(regAX, uint32(len(domain)))
	e.store(regBP, directoryDescriptorsV2+8, regAX)
	e.load(regAX, regBP, directoryBaseV2)
	e.store(regBP, directoryDescriptorsV2+16, regAX)
	e.imm32(regAX, uint32(digest))
	e.store(regBP, directoryDescriptorsV2+24, regAX)
	e.lea(regAX, regBP, directoryZerosV2)
	e.store(regBP, directoryDescriptorsV2+32, regAX)
	e.imm32(regAX, 32)
	e.store(regBP, directoryDescriptorsV2+40, regAX)
	e.load(regAX, regBP, directoryBaseV2)
	e.arithmetic(0, regAX, int32(digest+32))
	e.store(regBP, directoryDescriptorsV2+48, regAX)
	if sizeAt == 0 {
		e.imm32(regAX, uint32(size-digest-32))
	} else {
		e.load(regDI, regBP, directoryLocatorV2)
		e.load(regAX, regDI, sizeAt)
		e.arithmetic(5, regAX, int32(digest+32))
	}
	e.store(regBP, directoryDescriptorsV2+56, regAX)
	e.lea(regDI, regBP, directoryDescriptorsV2)
	e.imm32(regSI, 4)
	e.lea(regDX, regBP, directoryDigestV2)
	e.branch("sha_segments", 0xe8)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	e.load(regR8, regBP, directoryBaseV2)
	e.load(regDI, regBP, directoryLocatorV2)
	for word := 0; word < 4; word++ {
		e.load(regAX, regBP, directoryDigestV2+word*8)
		e.load(regDX, regR8, digest+word*8)
		emitWorkerEqualV2(e, regAX, regDX)
		e.load(regDX, regDI, expected+word*8)
		emitWorkerEqualV2(e, regAX, regDX)
	}
}

func emitDirectoryNonzeroDigestV2(e *nativeEmitterV2, offset int) {
	e.imm32(regAX, 0)
	for word := 0; word < 4; word++ {
		e.load(regDX, regR8, offset+word*8)
		e.register(0x09, true, regAX, regDX)
	}
	emitLocatorNonzeroV2(e, regAX)
}

// R8 names a checked directory row. Code bounds are checked before any Code
// byte is read. PreviousEnd is then advanced to the end of this owned slice.
func emitDirectoryCodeV2(
	e *nativeEmitterV2, label string, offsetAt, bytesAt, hashAt, minBytes int,
) {
	e.load(regDX, regBP, directoryPreviousEndV2)
	e.arithmetic(0, regDX, 15)
	e.arithmetic(4, regDX, -16)
	e.load(regAX, regR8, offsetAt)
	emitWorkerEqualV2(e, regAX, regDX)
	e.memory(0x8b, false, regCX, regR8, bytesAt)
	e.arithmetic(7, regCX, int32(minBytes))
	e.branch("invalid", 0x0f, 0x82)
	e.arithmetic(7, regCX, actorprogram.ProviderMaxOwnedCodeBytesV2)
	e.branch("invalid", 0x0f, 0x87)
	e.register(0x01, true, regDX, regCX)
	e.branch("invalid", 0x0f, 0x82)
	e.load(regCX, regBP, directoryCodeBytesV2)
	e.cmp(regDX, regCX)
	e.branch("invalid", 0x0f, 0x87)
	e.load(regSI, regBP, directoryPreviousEndV2)
	e.store(regBP, directoryPreviousEndV2, regDX)
	e.load(regDI, regBP, directoryCodeV2)
	e.register(0x01, true, regDI, regSI)
	e.mov(regCX, regAX)
	e.register(0x29, true, regCX, regSI)
	e.label(label + "_padding")
	e.arithmetic(7, regCX, 0)
	e.branch(label+"_hash", 0x0f, 0x84)
	e.imm32(regAX, 0)
	e.memory(0x8a, false, regAX, regDI, 0)
	e.arithmetic(7, regAX, 0x90)
	e.branch("invalid", 0x0f, 0x85)
	e.arithmetic(0, regDI, 1)
	e.arithmetic(5, regCX, 1)
	e.branch(label+"_padding", 0xe9)
	e.label(label + "_hash")
	e.memory(0x8b, false, regSI, regR8, bytesAt)
	e.lea(regDX, regBP, directoryDigestV2)
	e.branch("sha256", 0xe8)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	e.load(regR8, regBP, directoryRowV2)
	for word := 0; word < 4; word++ {
		e.load(regAX, regBP, directoryDigestV2+word*8)
		e.load(regDX, regR8, hashAt+word*8)
		emitWorkerEqualV2(e, regAX, regDX)
	}
}

func emitDirectoryReturnV2(e *nativeEmitterV2) {
	e.imm32(regAX, 0)
	e.branch("return", 0xe9)
	e.label("invalid")
	e.imm32(regAX, 1)
	e.label("return")
	e.arithmetic(0, regSP, directoryFrameV2)
	e.emit(0x5d, 0xc3)
}
