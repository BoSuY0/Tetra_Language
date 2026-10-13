package actorprogramrt

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"

	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	startupRootV2         = 0
	startupTicketV2       = 8
	startupLocatorV2      = 16
	startupProfileV2      = 24
	startupAuthorityV2    = 32
	startupActorV2        = 40
	startupGenerationV2   = 48
	startupMainTIDV2      = 56
	startupDigestV2       = 64
	startupFrameBytesV2   = 96
	startupCounterV2      = 9
	startupBoundMaskV2    = 0x0f
	startupExternalMaskV2 = 0x1e
)

// BuildStartupAuthorityCheckV2 emits a private pre-admission native helper.
// RDI, RSI, RDX are the exact permit-origin Memory root, Kernel ticket arena,
// and virgin locator capabilities. RCX is the authenticated RTM profile RData;
// R15 is the current Kernel WorkerLocal. EAX is zero only if the producer
// identities and Actor typed-owner mapping agree. Success also returns the
// complete Actor mapping base in RDX and generation in R8. Failure clears both.
// The helper never writes a
// locator or publishes admission. Its caller must independently authenticate
// all four input origins, the incoming RTM coordinator edge, complete Kernel
// ticket-arena ownership, and mapping protections. A self-consistent fixture
// cannot supply that provenance.
func BuildStartupAuthorityCheckV2() ([]byte, error) {
	fragment, err := buildStartupAuthorityFragmentV2()
	if err != nil {
		return nil, err
	}
	sha, err := trustedunits.BuildOwnedSHA256CodeV1()
	if err != nil {
		return nil, err
	}
	e := &nativeEmitterV2{}
	appendPayloadFragmentV2(e, "startup_authority", fragment)
	e.label("sha256")
	e.code = append(e.code, sha...)
	if len(e.code) > 65536 {
		return nil, fmt.Errorf("P68 startup authority helper exceeds owned Code bound")
	}
	return e.finish()
}

func buildStartupAuthorityFragmentV2() (payloadFragmentV2, error) {
	worker, err := BuildWorkerIdentityCheckV2()
	if err != nil {
		return payloadFragmentV2{}, err
	}
	shape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2, 1)
	if !ok {
		return payloadFragmentV2{}, fmt.Errorf("P68 startup: Actor typed-owner descriptor is absent")
	}
	profileDigests := []struct {
		offset int
		value  [32]byte
	}{
		{16, startupDigestHexV2(runtimeabi.MemoryRuntimeV2LifecycleBindingDigestHex)},
		{48, runtimeabi.MemoryRuntimeV2FullProviderDigest()},
		{80, runtimeabi.MemoryRuntimeMaintenanceProviderDigestV1()},
		{112, runtimeabi.ExecutionKernelCombinedDigestBytesV1()},
		{176, startupDigestHexV2(tobj.ObjectContractRegistrySchemaDigestV1)},
		{216, startupDigestHexV2(runtimeabi.MemoryRuntimeV2StatusABIDigestHex)},
	}
	e := &nativeEmitterV2{}
	e.emit(0x55) // push rbp; the next call sites are 16-aligned
	e.arithmetic(5, regSP, startupFrameBytesV2)
	e.mov(regBP, regSP)
	e.emit(0xfc) // cld; owned SHA must not inherit an adversarial DF
	for _, input := range []struct{ offset, reg int }{
		{startupRootV2, regDI}, {startupTicketV2, regSI},
		{startupLocatorV2, regDX}, {startupProfileV2, regCX},
	} {
		e.store(regBP, input.offset, input.reg)
	}
	// A READY main CPU tuple is necessary but not coordinator authority.
	e.branch("worker", 0xe8)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	e.load(regAX, workerRegisterV2, 24)
	emitLocatorEqualLiteralV2(e, regAX, 1)
	e.load(regR8, workerRegisterV2, 16)
	e.memory(0x8b, false, regAX, regR8, 12)
	emitLocatorEqualLiteralV2(e, regAX, uint64(runtimeabi.WorkerKindMainCPUV1))
	e.load(regAX, workerRegisterV2, 40)
	emitLocatorEqualLiteralV2(e, regAX, 0) // no Actor is admitted yet
	// The RTM authority identifies the retained main thread, not merely CPU 1.
	e.imm32(regAX, 39) // getpid
	e.emit(0x0f, 0x05)
	emitStartupPositiveV2(e, regAX)
	e.store(regBP, startupMainTIDV2, regAX)
	e.imm32(regAX, 186) // gettid
	e.emit(0x0f, 0x05)
	e.load(regDX, regBP, startupMainTIDV2)
	emitWorkerEqualV2(e, regAX, regDX)

	for _, extent := range []struct {
		offset, alignment int
		bytes             int32
	}{
		{startupRootV2, 4096, 16384},
		{startupTicketV2, 4096, 1_572_864},
		{startupLocatorV2, 4096, 4096},
		{startupProfileV2, 64, 256},
	} {
		e.load(regR8, regBP, extent.offset)
		emitWorkerPointerV2(e, regR8, int32(extent.alignment), extent.bytes)
	}
	emitStartupDisjointV2(e, startupRootV2, 16384, startupTicketV2, 1_572_864)
	emitStartupDisjointV2(e, startupRootV2, 16384, startupLocatorV2, 4096)
	emitStartupDisjointV2(e, startupTicketV2, 1_572_864, startupLocatorV2, 4096)
	e.load(regR8, regBP, startupProfileV2)
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{0, uint64(256)<<32 | 1}, {8, 2}, {248, 0},
	} {
		e.load(regAX, regR8, field.offset)
		emitLocatorEqualLiteralV2(e, regAX, field.value)
	}
	for _, field := range profileDigests {
		emitStartupDigestLiteralV2(e, regR8, field.offset, field.value)
	}
	e.load(regAX, regR8, 144)
	emitLocatorNonzeroV2(e, regAX)
	// Profile offsets 208 and 212 are separate u32 masks. The current
	// KernelCombined linker publishes bound 0x0e and external 0x1c. Adding
	// Actor/Task bit 0 to REQUEST/ISLAND/RUNTIME gives bound 0x0f; the
	// linker's runtimeLifecycleMasksV1 maps that bit to external bit 1, so
	// the required external mask is 0x1e. Current producers must reject.
	e.memory(0x8b, false, regAX, regR8, 208)
	emitLocatorEqualLiteralV2(e, regAX, startupBoundMaskV2)
	e.memory(0x8b, false, regAX, regR8, 212)
	emitLocatorEqualLiteralV2(e, regAX, startupExternalMaskV2)
	// Hash the actual immutable profile. The root mirror must name these bytes.
	e.mov(regDI, regR8)
	e.imm32(regSI, 256)
	e.lea(regDX, regBP, startupDigestV2)
	e.branch("sha256", 0xe8)
	emitLocatorEqualLiteralV2(e, regAX, 0)

	e.load(regR8, regBP, startupRootV2)
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{0, uint64(16384)<<32 | 2},
		{16, runtimeabi.MemoryProcessRootDomainHandleV2}, {120, 1},
		{12024, uint64(192)<<32 | 256},
	} {
		e.load(regAX, regR8, field.offset)
		emitLocatorEqualLiteralV2(e, regAX, field.value)
	}
	e.memory(0x8b, false, regAX, regR8, 8)
	emitLocatorEqualLiteralV2(e, regAX, 2)
	e.memory(0x8b, false, regAX, regR8, 12)
	e.arithmetic(4, regAX, 0x39) // Kernel/authority/directory ready; no freeze
	emitLocatorEqualLiteralV2(e, regAX, 0x29)
	for _, field := range []struct {
		offset int
		value  [32]byte
	}{
		{24, runtimeabi.MemoryRuntimeV2FullProviderDigest()},
		{56, runtimeabi.MemoryRuntimeMaintenanceProviderDigestV1()},
		{88, runtimeabi.ExecutionKernelCombinedDigestBytesV1()},
	} {
		emitStartupDigestLiteralV2(e, regR8, field.offset, field.value)
	}
	for word := 0; word < 4; word++ {
		e.load(regAX, regR8, 12152+word*8)
		e.load(regDX, regBP, startupDigestV2+word*8)
		emitWorkerEqualV2(e, regAX, regDX)
	}
	e.load(regAX, regR8, 12200)
	e.load(regDX, regBP, startupMainTIDV2)
	emitWorkerEqualV2(e, regAX, regDX)
	e.load(regAX, regR8, 12208)
	emitLocatorEqualLiteralV2(e, regAX, 1)
	for _, field := range []struct{ root, profile int }{
		{12184, 208}, {12192, 212},
	} {
		e.load(regAX, regR8, field.root)
		e.load(regDX, regBP, startupProfileV2)
		e.memory(0x8b, false, regDX, regDX, field.profile)
		emitWorkerEqualV2(e, regAX, regDX)
	}
	e.load(regAX, regR8, 12016)
	emitWorkerPointerV2(e, regAX, 64, 256)
	e.store(regBP, startupAuthorityV2, regAX)
	emitStartupDisjointV2(e, startupRootV2, 16384, startupAuthorityV2, 256)

	e.load(regR8, regBP, startupAuthorityV2)
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{0, 1<<16 | 3}, {16, 192}, {32, 1}, {40, 1},
	} {
		e.load(regAX, regR8, field.offset)
		emitLocatorEqualLiteralV2(e, regAX, field.value)
	}
	e.memory(0x8b, false, regAX, regR8, 24)
	emitLocatorEqualLiteralV2(e, regAX, 2)
	e.load(regAX, regR8, 8)
	e.mov(regDX, regR8)
	e.arithmetic(0, regDX, 256)
	e.branch("invalid", 0x0f, 0x82)
	emitWorkerEqualV2(e, regAX, regDX)
	e.memory(0x8b, false, regAX, regR8, 28)
	e.load(regDX, regBP, startupMainTIDV2)
	emitWorkerEqualV2(e, regAX, regDX)

	emitStartupActorDirectoryV2(e, shape)
	emitStartupVirginLocatorV2(e)
	// Recheck mutable RTM and directory controls at the return edge.
	e.load(regR8, regBP, startupAuthorityV2)
	e.load(regAX, regR8, 0)
	emitLocatorEqualLiteralV2(e, regAX, 1<<16|3)
	e.load(regR8, regBP, startupRootV2)
	e.load(regAX, regR8, 12296)
	emitLocatorEqualLiteralV2(e, regAX, 1<<32|1)
	e.lea(regR8, regR8, 12416)
	e.load(regAX, regR8, 0)
	emitLocatorEqualLiteralV2(e, regAX, 1<<32|2)
	e.load(regAX, regR8, 16)
	e.load(regDX, regBP, startupActorV2)
	emitWorkerEqualV2(e, regAX, regDX)
	e.load(regAX, regR8, 24)
	e.load(regDX, regBP, startupGenerationV2)
	emitWorkerEqualV2(e, regAX, regDX)
	e.load(regDX, regBP, startupActorV2)
	e.load(regR8, regBP, startupGenerationV2)
	e.imm32(regAX, 0)
	e.branch("return", 0xe9)
	e.label("invalid")
	e.imm32(regDX, 0)
	e.imm32(regR8, 0)
	e.imm32(regAX, 1)
	e.label("return")
	e.arithmetic(0, regSP, startupFrameBytesV2)
	e.emit(0x5d, 0xc3)
	for len(e.code)%16 != 0 {
		e.emit(0x90)
	}
	e.label("worker")
	e.code = append(e.code, worker...)
	return finishPayloadFragmentV2(e)
}

func startupDigestHexV2(value string) [32]byte {
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != 32 {
		panic("invalid compiled P68 digest")
	}
	var out [32]byte
	copy(out[:], raw)
	return out
}

func emitStartupDigestLiteralV2(e *nativeEmitterV2, base, offset int, digest [32]byte) {
	for word := 0; word < 4; word++ {
		e.load(regAX, base, offset+word*8)
		emitLocatorEqualLiteralV2(e, regAX,
			binary.LittleEndian.Uint64(digest[word*8:word*8+8]))
	}
}

func emitStartupPositiveV2(e *nativeEmitterV2, reg int) {
	e.register(0x85, true, reg, reg)
	e.branch("invalid", 0x0f, 0x8e) // jle
}

func emitStartupDisjointV2(e *nativeEmitterV2, left, leftBytes, right, rightBytes int) {
	e.load(regAX, regBP, left)
	e.load(regDX, regBP, right)
	e.mov(regCX, regAX)
	e.arithmetic(0, regCX, int32(leftBytes))
	e.branch("invalid", 0x0f, 0x82)
	e.cmp(regCX, regDX)
	skip := fmt.Sprintf("disjoint_startup_%d_%d", left, right)
	e.branch(skip, 0x0f, 0x86)
	e.arithmetic(0, regDX, int32(rightBytes))
	e.branch("invalid", 0x0f, 0x82)
	e.cmp(regDX, regAX)
	e.branch("invalid", 0x0f, 0x87)
	e.label(skip)
}

func emitStartupActorDirectoryV2(
	e *nativeEmitterV2, shape runtimeabi.MemoryTypedOwnerArenaDescriptorV2,
) {
	e.load(regR8, regBP, startupRootV2)
	e.lea(regR8, regR8, 12288)
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{0, uint64(704)<<32 | 2}, {8, 1<<32 | 1},
		{16, uint64(96)<<32 | 6},
	} {
		e.load(regAX, regR8, field.offset)
		emitLocatorEqualLiteralV2(e, regAX, field.value)
	}
	e.load(regAX, regR8, 24)
	e.load(regDX, regBP, startupRootV2)
	e.load(regDX, regDX, 12184)
	emitWorkerEqualV2(e, regAX, regDX)
	e.lea(regR8, regR8, 128) // exact Actor/Task directory entry
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{0, 1<<32 | 2},
		{8, uint64(shape.OwnerKindMask)<<32 | uint64(shape.ResolverClass)},
		{32, uint64(shape.RowBytes)<<32 | uint64(shape.ArenaBytes)},
		{40, uint64(shape.StateOffset)<<32 | uint64(shape.RowCount)},
		{48, uint64(shape.DomainOffset)<<32 | uint64(shape.GenerationOffset)},
		{56, uint64(shape.ResolverProfile)<<32 | uint64(shape.AuthorityOffset)},
	} {
		e.load(regAX, regR8, field.offset)
		emitLocatorEqualLiteralV2(e, regAX, field.value)
	}
	emitStartupDigestLiteralV2(e, regR8, 64, shape.LayoutDigest)
	e.load(regAX, regR8, 16)
	emitWorkerPointerV2(e, regAX, 4096, 3_670_016)
	e.store(regBP, startupActorV2, regAX)
	e.load(regAX, regR8, 24)
	emitLocatorNonzeroV2(e, regAX)
	e.arithmetic(7, regAX, -1)
	e.branch("invalid", 0x0f, 0x84)
	e.store(regBP, startupGenerationV2, regAX)
	emitStartupDisjointV2(e, startupActorV2, 3_670_016,
		startupRootV2, 16384)
	emitStartupDisjointV2(e, startupActorV2, 3_670_016,
		startupTicketV2, 1_572_864)
	emitStartupDisjointV2(e, startupActorV2, 3_670_016,
		startupLocatorV2, 4096)
}

func emitStartupVirginLocatorV2(e *nativeEmitterV2) {
	e.load(regR8, regBP, startupLocatorV2)
	e.imm32(startupCounterV2, 512)
	e.label("startup_zero_page")
	e.load(regAX, regR8, 0)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	e.arithmetic(0, regR8, 8)
	e.arithmetic(5, startupCounterV2, 1)
	e.branch("startup_zero_page", 0x0f, 0x85)
}
