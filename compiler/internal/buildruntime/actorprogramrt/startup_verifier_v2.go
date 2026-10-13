package actorprogramrt

import (
	"fmt"

	"tetra_language/compiler/internal/actorprogram"
)

// StartupVerifierCodeV2 has exactly six unresolved external PC-relative fields.
// Five load the privileged startup capabilities and the two authenticated RData
// inputs: the Memory process root, the Kernel ticket arena, the virgin locator,
// the RTM profile and the ordinary descriptor. The sixth is the direct jump to
// the terminal fatal role. Each offset names a four-byte displacement relative
// to its following byte. These are constructor outputs, not a linker permit,
// manifest capability grant or provenance proof.
type StartupVerifierCodeV2 struct {
	Code            []byte
	RootRel32       uint32
	TicketRel32     uint32
	LocatorRel32    uint32
	ProfileRel32    uint32
	DescriptorRel32 uint32
	FatalRel32      uint32
}

// BuildStartupVerifierV2 constructs the CallABI v3 STARTUP_VERIFIER body. It
// takes no source arguments; R15 is the authenticated LIFECYCLE_COORDINATOR
// WorkerLocal, passed through unchanged to the sealed publication helper. The
// five capability LEAs name the three privileged capability sites plus the
// profile and descriptor RData; the linker patches their displacements from the
// post-LTO permit manifest. The verifier fills, hashes and seals the locator
// page, proves the page and ticket arena have no writable alias, rehashes, and
// confirms the publication helper returned the same sealed locator before it
// returns EAX=0 with RAX high zero. Any refusal takes the direct fatal edge and
// never returns success, so the coordinator never admits an Actor or Task.
//
// The owning provider/linker must authenticate every byte, the five capability
// origins, the profile and descriptor mappings, the fatal target, the RTM
// coordinator edge and complete P61/provider/leaf closure before selecting it.
// No object, import, private-root permission or production selection is created.
func BuildStartupVerifierV2() (StartupVerifierCodeV2, error) {
	publication, err := BuildStartupLocatorPublicationV2()
	if err != nil {
		return StartupVerifierCodeV2{}, err
	}
	e := &nativeEmitterV2{}
	e.emit(0x55) // push rbp; the following call retains SysV 16-byte alignment
	e.emit(0xfc) // cld; the sealed publication must not inherit an adversarial DF
	result := StartupVerifierCodeV2{}
	for _, capability := range []struct {
		opcode []byte
		field  *uint32
	}{
		{[]byte{0x48, 0x8d, 0x3d}, &result.RootRel32},       // lea rdi,[rip+root]
		{[]byte{0x48, 0x8d, 0x35}, &result.TicketRel32},     // lea rsi,[rip+ticket]
		{[]byte{0x48, 0x8d, 0x15}, &result.LocatorRel32},    // lea rdx,[rip+locator]
		{[]byte{0x48, 0x8d, 0x0d}, &result.ProfileRel32},    // lea rcx,[rip+profile]
		{[]byte{0x4c, 0x8d, 0x05}, &result.DescriptorRel32}, // lea r8,[rip+descriptor]
	} {
		e.emit(capability.opcode...)
		*capability.field = uint32(len(e.code))
		e.u32(0)
	}
	// Retain the virgin locator address across the call in a callee-saved
	// register, so the published result can be checked against it on return.
	e.mov(regBP, regDX)
	e.branch("publication", 0xe8)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	e.cmp(regDX, regBP) // the helper must return the exact sealed locator
	e.branch("invalid", 0x0f, 0x85)
	e.emit(0x5d)       // pop rbp; restore the caller's callee-saved frame
	e.emit(0x31, 0xc0) // xor eax,eax; EAX=0 with RAX high zero
	e.emit(0xc3)       // ret
	e.label("invalid")
	e.emit(0xfc, 0xe9) // cld; the fatal role exits unconditionally, never returns
	result.FatalRel32 = uint32(len(e.code))
	e.u32(0)
	for len(e.code)%16 != 0 {
		e.emit(0x90)
	}
	e.label("publication")
	e.code = append(e.code, publication...)
	if len(e.code) > actorprogram.ProviderMaxOwnedCodeBytesV2 {
		return StartupVerifierCodeV2{}, fmt.Errorf(
			"P68 startup verifier: owned Code exceeds provider bound: %d", len(e.code))
	}
	result.Code, err = e.finish()
	if err != nil {
		return StartupVerifierCodeV2{}, err
	}
	return result, nil
}
