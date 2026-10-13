package actorprogramrt

import (
	"encoding/binary"

	"tetra_language/compiler/internal/actorprogram"
)

const (
	startupJoinLocatorV2       = 0
	startupJoinProviderCodeV2  = 8
	startupJoinProviderBytesV2 = 16
	startupJoinLeafCodeV2      = 24
	startupJoinLeafBytesV2     = 32
	startupJoinProofV2         = 40
	startupJoinNoteV2          = 48
	startupJoinDigestV2        = 56
	startupJoinPreimageV2      = 88
	startupJoinFrameV2         = 416
)

// BuildStartupImmutableJoinCheckV2 composes complete P61, provider and leaf
// content checks, then authenticates the 64-byte proof and 224-byte v3 note
// against their exact locator fields. RDI is an authenticated locator view;
// RSI/RDX are the final provider Code base/extent; RCX/R8 are the final leaf
// Code base/extent. EAX is zero only after all five checks. The caller must
// prove these immutable readable mappings, actual plan/tree bytes and edges,
// source leaf semantics, call-shape/capability-union artifacts and origins.
// This helper does not fill, seal, publish or grant authority to the locator.
func BuildStartupImmutableJoinCheckV2() ([]byte, error) {
	fragment, err := buildStartupImmutableJoinFragmentV2()
	if err != nil {
		return nil, err
	}
	e := &nativeEmitterV2{}
	appendPayloadFragmentV2(e, "startup_join", fragment)
	return finishOwnedPayloadChecksV2(e)
}

func buildStartupImmutableJoinFragmentV2() (payloadFragmentV2, error) {
	registry, err := buildProgramRegistryFragmentV2()
	if err != nil {
		return payloadFragmentV2{}, err
	}
	provider, err := buildProviderDirectoryFragmentV2()
	if err != nil {
		return payloadFragmentV2{}, err
	}
	leaf, err := buildLeafDirectoryFragmentV2()
	if err != nil {
		return payloadFragmentV2{}, err
	}
	e := &nativeEmitterV2{}
	e.emit(0x55)
	e.arithmetic(5, regSP, startupJoinFrameV2)
	e.mov(regBP, regSP)
	e.emit(0xfc)
	for _, input := range []struct{ offset, reg int }{
		{startupJoinLocatorV2, regDI},
		{startupJoinProviderCodeV2, regSI}, {startupJoinProviderBytesV2, regDX},
		{startupJoinLeafCodeV2, regCX}, {startupJoinLeafBytesV2, regR8},
	} {
		e.store(regBP, input.offset, input.reg)
	}
	e.branch("registry", 0xe8)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	for _, step := range []struct {
		label      string
		code, size int
	}{
		{"provider_directory", startupJoinProviderCodeV2, startupJoinProviderBytesV2},
		{"leaf_directory", startupJoinLeafCodeV2, startupJoinLeafBytesV2},
	} {
		e.load(regDI, regBP, startupJoinLocatorV2)
		e.load(regSI, regBP, step.code)
		e.load(regDX, regBP, step.size)
		e.branch(step.label, 0xe8)
		emitLocatorEqualLiteralV2(e, regAX, 0)
	}
	emitStartupProofJoinV2(e)
	emitStartupTargetNoteJoinV2(e)
	e.imm32(regAX, 0)
	e.branch("return", 0xe9)
	e.label("invalid")
	e.imm32(regAX, 1)
	e.label("return")
	e.arithmetic(0, regSP, startupJoinFrameV2)
	e.emit(0x5d, 0xc3)
	appendPayloadFragmentV2(e, "registry", registry)
	appendPayloadFragmentV2(e, "provider_directory", provider)
	appendPayloadFragmentV2(e, "leaf_directory", leaf)
	return finishPayloadFragmentV2(e)
}

// BuildStartupPreAdmissionChecksV2 places the authority and immutable-payload
// checks in one bounded owned Code slice with one SHA helper pair. It returns
// the byte offset of the second private entry. Neither entry is published or
// called by this constructor. The future startup verifier must acquire exact
// permit capabilities, fill the locator between phases, authenticate the
// remaining artifacts, then seal and recheck before admission.
func BuildStartupPreAdmissionChecksV2() ([]byte, uint32, error) {
	authority, err := buildStartupAuthorityFragmentV2()
	if err != nil {
		return nil, 0, err
	}
	join, err := buildStartupImmutableJoinFragmentV2()
	if err != nil {
		return nil, 0, err
	}
	e := &nativeEmitterV2{}
	appendPayloadFragmentV2(e, "startup_authority", authority)
	joinAt := uint32(len(e.code))
	appendPayloadFragmentV2(e, "startup_join", join)
	code, err := finishOwnedPayloadChecksV2(e)
	if err != nil {
		return nil, 0, err
	}
	return code, joinAt, nil
}

func emitStartupProofJoinV2(e *nativeEmitterV2) {
	e.load(regR8, regBP, startupJoinLocatorV2)
	e.load(regAX, regR8, 432)
	emitWorkerPointerV2(e, regAX, 64, 64)
	e.store(regBP, startupJoinProofV2, regAX)
	for word := 0; word < 4; word++ {
		e.load(regDX, regAX, word*8)
		e.load(regCX, regR8, 528+word*8)
		emitWorkerEqualV2(e, regDX, regCX)
		e.load(regDX, regAX, 32+word*8)
		e.load(regCX, regR8, 304+word*8)
		emitWorkerEqualV2(e, regDX, regCX)
	}
	e.mov(regDI, regAX)
	e.imm32(regSI, 64)
	e.lea(regDX, regBP, startupJoinDigestV2)
	e.branch("sha256", 0xe8)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	e.load(regR8, regBP, startupJoinLocatorV2)
	for word := 0; word < 4; word++ {
		e.load(regAX, regBP, startupJoinDigestV2+word*8)
		e.load(regDX, regR8, 448+word*8)
		emitWorkerEqualV2(e, regAX, regDX)
	}
}

func emitStartupTargetNoteJoinV2(e *nativeEmitterV2) {
	e.load(regR8, regBP, startupJoinLocatorV2)
	e.load(regAX, regR8, 480)
	emitWorkerPointerV2(e, regAX, 64, 224)
	e.store(regBP, startupJoinNoteV2, regAX)
	e.load(regAX, regAX, 0)
	emitLocatorEqualLiteralV2(e, regAX, uint64(224)<<32|3)
	e.load(regDX, regBP, startupJoinNoteV2)
	e.load(regAX, regDX, 8)
	emitLocatorEqualLiteralV2(e, regAX, actorprogram.TargetIDV1)
	for _, field := range []struct{ note, locator int }{
		{16, 624}, {48, 656}, {80, 592}, {112, 304},
		{144, 528}, {176, 560},
	} {
		for word := 0; word < 4; word++ {
			e.load(regAX, regDX, field.note+word*8)
			e.load(regCX, regR8, field.locator+word*8)
			emitWorkerEqualV2(e, regAX, regCX)
		}
	}
	e.memory(0x8b, false, regAX, regDX, 208)
	emitLocatorNonzeroV2(e, regAX)
	e.arithmetic(7, regAX, 65535)
	e.branch("invalid", 0x0f, 0x87)
	e.memory(0x8b, false, regAX, regDX, 212)
	e.load(regCX, regR8, 288)
	e.memory(0x8b, false, regCX, regCX, 20)
	emitWorkerEqualV2(e, regAX, regCX)
	e.load(regAX, regDX, 216)
	emitLocatorEqualLiteralV2(e, regAX, 0)

	// The note digest has an external domain. Hash exact domain || note bytes.
	domain := []byte(actorprogram.ActorProgramTargetNoteDomainV3)
	for at := 0; at < len(domain); at += 8 {
		var word [8]byte
		copy(word[:], domain[at:])
		e.imm64(regAX, binary.LittleEndian.Uint64(word[:]))
		e.store(regBP, startupJoinPreimageV2+at, regAX)
	}
	e.load(regSI, regBP, startupJoinNoteV2)
	e.lea(regDI, regBP, startupJoinPreimageV2+len(domain))
	e.imm32(regCX, 224)
	e.emit(0xfc, 0xf3, 0xa4)
	e.lea(regDI, regBP, startupJoinPreimageV2)
	e.imm32(regSI, uint32(len(domain)+224))
	e.lea(regDX, regBP, startupJoinDigestV2)
	e.branch("sha256", 0xe8)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	e.load(regR8, regBP, startupJoinLocatorV2)
	for word := 0; word < 4; word++ {
		e.load(regAX, regBP, startupJoinDigestV2+word*8)
		e.load(regDX, regR8, 496+word*8)
		emitWorkerEqualV2(e, regAX, regDX)
	}
}
