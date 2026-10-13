package actorprogramrt

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/runtimeabi"
)

const locatorDigestOutputV2 = 0
const locatorPagePointerV2 = 32
const locatorExtentEndsV2 = 64
const locatorPreimageV2 = 128
const locatorFrameBytesV2 = (locatorPreimageV2 +
	len(actorprogram.RuntimeLocatorContentDomainV2) +
	actorprogram.RuntimeLocatorBytesV2 + 15) &^ 15

// BuildRuntimeLocatorCheckV2 returns a private, position-independent native
// helper: RDI is the trusted page-aligned locator address; EAX is zero only for
// the exact V2 payload. The caller must already own the readable page capability.
// This helper does not establish provenance, read-only permissions or activation
// ownership. It must stay inside the authenticated validator/startup Code slice.
// It has no public symbol, imported call, relocation or Memory-root access.
func BuildRuntimeLocatorCheckV2() ([]byte, error) {
	fragment, err := buildRuntimeLocatorFragmentV2()
	if err != nil {
		return nil, err
	}
	sha, err := trustedunits.BuildOwnedSHA256CodeV1()
	if err != nil {
		return nil, err
	}
	e := &nativeEmitterV2{}
	appendPayloadFragmentV2(e, "locator", fragment)
	e.label("sha256")
	e.code = append(e.code, sha...)
	if len(e.code) > actorprogram.ProviderMaxOwnedCodeBytesV2 {
		return nil, fmt.Errorf("P68 locator helper: owned Code exceeds provider bound")
	}
	return e.finish()
}

func buildRuntimeLocatorFragmentV2() (payloadFragmentV2, error) {
	authority, err := actorprogram.CurrentAuthorityV1()
	if err != nil {
		return payloadFragmentV2{}, err
	}
	actorRuntime, ok := runtimeabi.MemoryRuntimeOwnerContractDigestV2(3)
	if !ok {
		return payloadFragmentV2{}, fmt.Errorf("P68 locator helper: Actor Runtime contract is absent")
	}
	compositeBytes, err := hex.DecodeString(runtimeabi.MemoryActorTaskCompositeLayoutDigestV1Hex)
	if err != nil || len(compositeBytes) != 32 {
		return payloadFragmentV2{}, fmt.Errorf("P68 locator helper: composite layout digest is invalid")
	}
	var composite [32]byte
	copy(composite[:], compositeBytes)
	e := &nativeEmitterV2{}
	e.emit(0x55) // push rbp
	e.arithmetic(5, regSP, int32(locatorFrameBytesV2))
	e.mov(regBP, regSP)
	e.store(regBP, locatorPagePointerV2, regDI)
	e.mov(regAX, regDI)
	emitLocatorNonzeroV2(e, regAX)
	e.arithmetic(4, regAX, 4095)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	e.mov(regAX, regDI)
	e.arithmetic(0, regAX, 4096)
	e.branch("invalid", 0x0f, 0x82) // checked end before reading the page
	e.emit(0xfc)                    // cld; copies never depend on ambient DF

	emitLocatorHashV2(e)
	e.load(regR8, regBP, locatorPagePointerV2)
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{0, uint64(actorprogram.RuntimeLocatorBytesV2)<<32 | 2},
		{8, uint64(actorprogram.TargetIDV1)},
		{24, 3_670_016},
		{32, uint64(4096)<<32 | 896},
		{112, 1},
		{120, 1},
		{168, 1_572_864},
		{176, uint64(8192)<<32 | 192},
		{184, 4096},
		{344, actorprogram.ProviderDirectoryBytesV2},
		{440, 64},
		{488, 224},
	} {
		e.load(regAX, regR8, field.offset)
		emitLocatorEqualLiteralV2(e, regAX, field.value)
	}
	e.load(regAX, regR8, 40)
	emitLocatorNonzeroV2(e, regAX)
	e.arithmetic(7, regAX, -1)
	e.branch("invalid", 0x0f, 0x84)

	query := runtimeabi.MemoryRuntimeActorBindingQuerySymbolContractV1()
	for _, field := range []struct {
		offset int
		digest [32]byte
	}{
		{48, composite},
		{80, actorRuntime},
		{128, runtimeabi.MemoryRuntimeTypedOwnerDirectoryLayoutDigest()},
		{192, runtimeabi.ExecutionKernelLayoutDigestBytesV1()},
		{224, runtimeabi.ActivationDescriptorDigestBytesV1()},
		{256, runtimeabi.ExecutionKernelCombinedDigestBytesV1()},
		{624, authority.ActorEntryABIDigest},
		{656, actorRuntime},
		{720, query.Digest},
		{752, query.PhysicalDigest},
	} {
		for word := 0; word < 4; word++ {
			e.load(regAX, regR8, field.offset+word*8)
			emitLocatorEqualLiteralV2(e, regAX,
				binary.LittleEndian.Uint64(field.digest[word*8:word*8+8]))
		}
	}
	for _, offset := range []int{304, 352, 400, 448, 496, 528, 560, 592} {
		e.imm32(regAX, 0)
		for word := 0; word < 4; word++ {
			e.load(regDX, regR8, offset+word*8)
			e.register(0x09, true, regAX, regDX)
		}
		emitLocatorNonzeroV2(e, regAX)
	}

	emitLocatorGeometryV2(e)
	e.imm32(regAX, 0)
	e.branch("return", 0xe9)
	e.label("invalid")
	e.imm32(regAX, 1)
	e.label("return")
	e.arithmetic(0, regSP, int32(locatorFrameBytesV2))
	e.emit(0x5d, 0xc3) // pop rbp; ret
	for len(e.code)%16 != 0 {
		e.emit(0x90)
	}
	return finishPayloadFragmentV2(e)
}

func emitLocatorHashV2(e *nativeEmitterV2) {
	prefix := []byte(actorprogram.RuntimeLocatorContentDomainV2)
	for offset := 0; offset < len(prefix); offset += 8 {
		var word [8]byte
		copy(word[:], prefix[offset:])
		e.imm64(regAX, binary.LittleEndian.Uint64(word[:]))
		e.store(regBP, locatorPreimageV2+offset, regAX)
	}
	e.load(regSI, regBP, locatorPagePointerV2)
	e.lea(regDI, regBP, locatorPreimageV2+len(prefix))
	e.imm32(regCX, actorprogram.RuntimeLocatorBytesV2)
	e.emit(0xf3, 0xa4) // rep movsb
	e.imm32(regAX, 0)
	for offset := 688; offset < 720; offset += 8 {
		e.store(regBP, locatorPreimageV2+len(prefix)+offset, regAX)
	}
	e.lea(regDI, regBP, locatorPreimageV2)
	e.imm32(regSI, uint32(len(prefix)+actorprogram.RuntimeLocatorBytesV2))
	e.lea(regDX, regBP, locatorDigestOutputV2)
	e.branch("sha256", 0xe8)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	e.load(regR8, regBP, locatorPagePointerV2)
	for offset := 0; offset < 32; offset += 8 {
		e.load(regAX, regBP, locatorDigestOutputV2+offset)
		e.load(regDX, regR8, 688+offset)
		e.cmp(regAX, regDX)
		e.branch("invalid", 0x0f, 0x85)
	}
	// The hash covers the logical extent, but every page-tail byte is also
	// required zero. The bounded loop reads only the supplied locator page.
	e.lea(regSI, regR8, 784)
	e.lea(regDI, regR8, actorprogram.RuntimeLocatorPageBytesV2)
	e.label("zero_tail")
	e.load(regAX, regSI, 0)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	e.arithmetic(0, regSI, 8)
	e.cmp(regSI, regDI)
	e.branch("zero_tail", 0x0f, 0x82)
}

func emitLocatorGeometryV2(e *nativeEmitterV2) {
	e.load(regAX, regR8, 296)
	e.arithmetic(5, regAX, actorprogram.HeaderBytesV1)
	e.branch("invalid", 0x0f, 0x82)
	e.imm32(regDX, 0)
	e.imm32(regCX, actorprogram.RowBytesV1)
	e.emit(0x48, 0xf7, 0xf1) // div rcx
	emitLocatorEqualLiteralV2(e, regDX, 0)
	e.arithmetic(7, regAX, 4096)
	e.branch("invalid", 0x0f, 0x87)
	e.emit(0x48, 0x69, 0xc0) // imul rax,rax,192; count <=4096
	e.u32(actorprogram.LeafDirectoryRowBytesV1)
	e.arithmetic(0, regAX, actorprogram.LeafDirectoryHeaderBytesV1)
	e.load(regDX, regR8, 392)
	e.cmp(regAX, regDX)
	e.branch("invalid", 0x0f, 0x85)

	extents := []struct {
		baseOffset int
		alignment  int32
		fixedBytes uint64
		sizeOffset int
	}{
		{16, 4096, 3_670_016, 0},
		{160, 4096, 1_572_864, 0},
		{288, 64, 0, 296},
		{336, 64, actorprogram.ProviderDirectoryBytesV2, 0},
		{384, 64, 0, 392},
		{432, 64, 64, 0},
		{480, 64, 224, 0},
	}
	for index, extent := range extents {
		e.load(regAX, regR8, extent.baseOffset)
		emitLocatorNonzeroV2(e, regAX)
		e.mov(regCX, regAX)
		e.arithmetic(4, regCX, extent.alignment-1)
		emitLocatorEqualLiteralV2(e, regCX, 0)
		if extent.fixedBytes != 0 {
			e.imm64(regDX, extent.fixedBytes)
		} else {
			e.load(regDX, regR8, extent.sizeOffset)
		}
		e.register(0x01, true, regAX, regDX)
		e.branch("invalid", 0x0f, 0x82)
		e.store(regBP, locatorExtentEndsV2+index*8, regAX)
	}
	for left, a := range extents {
		for right := left + 1; right < len(extents); right++ {
			skip := fmt.Sprintf("disjoint_%d_%d", left, right)
			e.load(regAX, regR8, a.baseOffset)
			e.load(regDX, regBP, locatorExtentEndsV2+right*8)
			e.cmp(regAX, regDX)
			e.branch(skip, 0x0f, 0x83)
			e.load(regAX, regR8, extents[right].baseOffset)
			e.load(regDX, regBP, locatorExtentEndsV2+left*8)
			e.cmp(regAX, regDX)
			e.branch("invalid", 0x0f, 0x82)
			e.label(skip)
		}
	}
}

func emitLocatorEqualLiteralV2(e *nativeEmitterV2, reg int, value uint64) {
	// RCX is temporary, so comparing RCX uses RDX instead.
	temp := regCX
	if reg == regCX {
		temp = regDX
	}
	e.imm64(temp, value)
	e.cmp(reg, temp)
	e.branch("invalid", 0x0f, 0x85)
}

func emitLocatorNonzeroV2(e *nativeEmitterV2, reg int) {
	e.register(0x85, true, reg, reg)
	e.branch("invalid", 0x0f, 0x84)
}
