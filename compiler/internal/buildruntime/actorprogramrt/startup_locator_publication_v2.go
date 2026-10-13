package actorprogramrt

import (
	"encoding/binary"

	"tetra_language/compiler/internal/actorprogram"
)

const (
	startupPublicationDescriptorBytesV2 = 896
	startupPublicationTemplateOffsetV2  = 64
	startupPublicationRootV2            = 0
	startupPublicationTicketV2          = 8
	startupPublicationLocatorV2         = 16
	startupPublicationProfileV2         = 24
	startupPublicationDescriptorV2      = 32
	startupPublicationActorV2           = 40
	startupPublicationGenerationV2      = 48
	startupPublicationDigestV2          = 56
	startupPublicationZerosV2           = 88
	startupPublicationSegmentsV2        = 120
	startupPublicationDomainV2          = 184
	startupPublicationFrameV2           = (startupPublicationDomainV2 +
		len(actorprogram.RuntimeLocatorContentDomainV2) + 15) &^ 15
)

// BuildStartupLocatorPublicationV2 emits one private, sequenced pre-admission
// helper. The outer STARTUP_VERIFIER must acquire RDI (Memory root), RSI
// (Kernel ticket arena), and RDX (virgin locator) through its three exact
// manifest-authenticated Code LEAs. RCX is authenticated RTM profile RData;
// R8 is the authenticated ordinary descriptor RData; R15 is WorkerLocal.
//
// The 896-byte, 64-aligned descriptor has ABI 2, extent 896, target 1 and
// flags zero in its first 16 bytes. Bytes 16..47 hold the final provider Code
// base/extent and leaf Code base/extent as four u64 values. Bytes 48..63 are
// zero. Bytes 64..895 are an 832-byte locator template. Its Actor base and
// generation, ticket base, and content digest must be zero. The helper derives
// those fields from authenticated capabilities and the Memory owner entry.
// The descriptor never carries the three privileged capability pointers.
//
// This helper checks bytes and seals one locator page with mprotect(R--/NX).
// It then proves that the sealed page and the ticket arena are each mapped
// only by private anonymous memory, so neither has a writable alias in this
// address space, and rehashes the page. It cannot prove the input origins,
// read-only file-backed descriptor/directory/payload mappings, later mapping
// changes, actual dispatch/source edges, or coordinator call provenance.
// Those are mandatory nonserialized linker permit proofs.
// On success EAX=0 and RDX is the sealed locator. Any failure returns EAX=1
// and clears RDX/R8; the outer verifier must take its fatal edge, never admit.
func BuildStartupLocatorPublicationV2() ([]byte, error) {
	authority, err := buildStartupAuthorityFragmentV2()
	if err != nil {
		return nil, err
	}
	locator, err := buildRuntimeLocatorFragmentV2()
	if err != nil {
		return nil, err
	}
	join, err := buildStartupImmutableJoinFragmentV2()
	if err != nil {
		return nil, err
	}
	e := &nativeEmitterV2{}
	e.emit(0x55) // push rbp; calls retain SysV 16-byte alignment
	e.arithmetic(5, regSP, int32(startupPublicationFrameV2))
	e.mov(regBP, regSP)
	e.emit(0xfc) // cld for template and SHA copies
	for _, input := range []struct{ offset, reg int }{
		{startupPublicationRootV2, regDI},
		{startupPublicationTicketV2, regSI},
		{startupPublicationLocatorV2, regDX},
		{startupPublicationProfileV2, regCX},
		{startupPublicationDescriptorV2, regR8},
	} {
		e.store(regBP, input.offset, input.reg)
	}
	e.branch("authority", 0xe8)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	e.store(regBP, startupPublicationActorV2, regDX)
	e.store(regBP, startupPublicationGenerationV2, regR8)
	emitStartupPublicationDescriptorV2(e)
	emitStartupPublicationCopyV2(e)
	emitStartupPublicationHashV2(e)
	e.load(regDI, regBP, startupPublicationLocatorV2)
	e.branch("locator", 0xe8)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	e.load(regR8, regBP, startupPublicationDescriptorV2)
	e.load(regDI, regBP, startupPublicationLocatorV2)
	e.load(regSI, regR8, 16)
	e.load(regDX, regR8, 24)
	e.load(regCX, regR8, 32)
	e.load(regR8, regR8, 40)
	e.branch("join", 0xe8)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	// mprotect is exact: one checked page, PROT_READ, no execute or write.
	e.imm32(regAX, 10)
	e.load(regDI, regBP, startupPublicationLocatorV2)
	e.imm32(regSI, actorprogram.RuntimeLocatorPageBytesV2)
	e.imm32(regDX, 1)
	e.emit(0x0f, 0x05)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	emitStartupPublicationNoWritableAliasV2(e)
	// The locator checker hashes 832 logical bytes and checks the full page
	// tail, then validates schema, authority digests, extents and overlap.
	e.load(regDI, regBP, startupPublicationLocatorV2)
	e.branch("locator", 0xe8)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	e.load(regDX, regBP, startupPublicationLocatorV2)
	e.imm32(regR8, 0)
	e.imm32(regAX, 0)
	e.branch("return", 0xe9)
	e.label("invalid")
	e.imm32(regDX, 0)
	e.imm32(regR8, 0)
	e.imm32(regAX, 1)
	e.label("return")
	e.arithmetic(0, regSP, int32(startupPublicationFrameV2))
	e.emit(0x5d, 0xc3)
	appendPayloadFragmentV2(e, "authority", authority)
	appendPayloadFragmentV2(e, "locator", locator)
	appendPayloadFragmentV2(e, "join", join)
	return finishOwnedPayloadChecksV2(e)
}

// Linux accepts MADV_WIPEONFORK only when every page of the range is mapped by
// a private anonymous VMA. It refuses file-backed, shared (including shared
// anonymous and memfd) and unmapped ranges. A private anonymous page has no
// second VMA in this address space: mremap cannot duplicate a private mapping.
// The page and ticket arena therefore have no writable alias at this point.
// MADV_KEEPONFORK restores the ordinary fork state after each accepted proof.
// Later mprotect/mremap/munmap call sites, /proc/self/mem and tracers remain
// linker permit and process-policy obligations, never proved here.
func emitStartupPublicationNoWritableAliasV2(e *nativeEmitterV2) {
	for _, extent := range []struct {
		local int
		bytes uint32
	}{
		{startupPublicationLocatorV2, actorprogram.RuntimeLocatorPageBytesV2},
		{startupPublicationTicketV2, 1_572_864},
	} {
		for _, advice := range []uint32{18, 19} { // MADV_WIPEONFORK, MADV_KEEPONFORK
			e.imm32(regAX, 28) // madvise
			e.load(regDI, regBP, extent.local)
			e.imm32(regSI, extent.bytes)
			e.imm32(regDX, advice)
			e.emit(0x0f, 0x05)
			emitLocatorEqualLiteralV2(e, regAX, 0)
		}
	}
}

func emitStartupPublicationDescriptorV2(e *nativeEmitterV2) {
	e.load(regR8, regBP, startupPublicationDescriptorV2)
	emitWorkerPointerV2(e, regR8, 64, startupPublicationDescriptorBytesV2)
	for _, extent := range []struct{ offset, bytes int }{
		{startupPublicationRootV2, 16384},
		{startupPublicationTicketV2, 1_572_864},
		{startupPublicationLocatorV2, actorprogram.RuntimeLocatorPageBytesV2},
		{startupPublicationActorV2, 3_670_016},
		{startupPublicationProfileV2, 256},
	} {
		emitStartupDisjointV2(e, startupPublicationDescriptorV2,
			startupPublicationDescriptorBytesV2, extent.offset, extent.bytes)
	}
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{0, uint64(startupPublicationDescriptorBytesV2)<<32 | 2},
		{8, actorprogram.TargetIDV1},
		{48, 0}, {56, 0},
	} {
		e.load(regAX, regR8, field.offset)
		emitLocatorEqualLiteralV2(e, regAX, field.value)
	}
	for _, offset := range []int{16, 40, 160, 688, 696, 704, 712} {
		e.load(regAX, regR8, startupPublicationTemplateOffsetV2+offset)
		emitLocatorEqualLiteralV2(e, regAX, 0)
	}
}

func emitStartupPublicationCopyV2(e *nativeEmitterV2) {
	e.load(regR8, regBP, startupPublicationDescriptorV2)
	e.lea(regSI, regR8, startupPublicationTemplateOffsetV2)
	e.load(regDI, regBP, startupPublicationLocatorV2)
	e.imm32(regCX, actorprogram.RuntimeLocatorBytesV2)
	e.emit(0xf3, 0xa4) // rep movsb
	e.load(regDI, regBP, startupPublicationLocatorV2)
	e.lea(regDI, regDI, actorprogram.RuntimeLocatorBytesV2)
	e.imm32(regCX, (actorprogram.RuntimeLocatorPageBytesV2-
		actorprogram.RuntimeLocatorBytesV2)/8)
	e.imm32(regAX, 0)
	e.emit(0xf3, 0x48, 0xab) // rep stosq, zero all tail bytes
	e.load(regR8, regBP, startupPublicationLocatorV2)
	for _, field := range []struct{ page, local int }{
		{16, startupPublicationActorV2},
		{40, startupPublicationGenerationV2},
		{160, startupPublicationTicketV2},
	} {
		e.load(regAX, regBP, field.local)
		e.store(regR8, field.page, regAX)
	}
}

func emitStartupPublicationHashV2(e *nativeEmitterV2) {
	domain := []byte(actorprogram.RuntimeLocatorContentDomainV2)
	for at := 0; at < len(domain); at += 8 {
		var word [8]byte
		copy(word[:], domain[at:])
		e.imm64(regAX, binary.LittleEndian.Uint64(word[:]))
		e.store(regBP, startupPublicationDomainV2+at, regAX)
	}
	e.imm32(regAX, 0)
	for at := 0; at < 32; at += 8 {
		e.store(regBP, startupPublicationZerosV2+at, regAX)
	}
	for _, segment := range []struct{ index, source, bytes int }{
		{0, startupPublicationDomainV2, len(domain)},
		{2, startupPublicationZerosV2, 32},
	} {
		e.lea(regAX, regBP, segment.source)
		e.store(regBP, startupPublicationSegmentsV2+segment.index*16, regAX)
		e.imm32(regAX, uint32(segment.bytes))
		e.store(regBP, startupPublicationSegmentsV2+segment.index*16+8, regAX)
	}
	e.load(regR8, regBP, startupPublicationLocatorV2)
	for _, segment := range []struct{ index, page, bytes int }{
		{1, 0, 688}, {3, 720, actorprogram.RuntimeLocatorBytesV2 - 720},
	} {
		e.lea(regAX, regR8, segment.page)
		e.store(regBP, startupPublicationSegmentsV2+segment.index*16, regAX)
		e.imm32(regAX, uint32(segment.bytes))
		e.store(regBP, startupPublicationSegmentsV2+segment.index*16+8, regAX)
	}
	e.lea(regDI, regBP, startupPublicationSegmentsV2)
	e.imm32(regSI, 4)
	e.lea(regDX, regBP, startupPublicationDigestV2)
	e.branch("sha_segments", 0xe8)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	e.load(regR8, regBP, startupPublicationLocatorV2)
	for at := 0; at < 32; at += 8 {
		e.load(regAX, regBP, startupPublicationDigestV2+at)
		e.store(regR8, 688+at, regAX)
	}
}
