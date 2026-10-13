//go:build linux && amd64

package memrt

import (
	"encoding/binary"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func emitP68StoreLiteralV2(e *x64.Emitter, offset int32, value uint64) {
	e.MovRaxImm64(value)
	e.MovMem64RdiDispRax(offset)
}

func emitP68StoreLocalV2(e *x64.Emitter, offset, saved int32) {
	e.MovRaxFromRspDisp(saved)
	e.MovMem64RdiDispRax(offset)
}

// The Kernel rows and activation publication below are fixture producers.
// Worker TLS, owner registration, child domain/authority, query and detach are
// actual Memory runtime operations. No production P68 authority is granted.
func emitP68FixtureWorkerV2(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
	emitLifecycleMmapForTest(e, runtimeabi.KernelRuntimeGlobalBytesV1)
	emitLifecycleMmapCheckForTest(e, 100, done)
	e.MovMem64RspDispRax(p68KernelLocalV2)
	e.MovRdiRax()
	emitP68StoreLiteralV2(e, 0, 2)
	emitP68StoreLiteralV2(e, 8, 1)
	e.MovRaxFromRspDisp(p68KernelLocalV2)
	e.AddRaxImm32(runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1)
	e.MovMem64RspDispRax(p68BindingLocalV2)
	e.MovRaxFromRspDisp(p68KernelLocalV2)
	e.AddRaxImm32(runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1)
	e.MovMem64RspDispRax(p68WorkerLocalV2)
	e.MovRdiRax()
	emitP68StoreLocalV2(e, 0, p68WorkerLocalV2)
	emitP68StoreLocalV2(e, 8, p68KernelLocalV2)
	emitP68StoreLocalV2(e, 16, p68BindingLocalV2)
	emitP68StoreLiteralV2(e, 24, 1)
	emitP68StoreLocalV2(e, 40, p68SlotLocalV2)
	emitP68StoreLiteralV2(e, 64, 1)
	e.MovMem32RdiDispImm32(76, 1)
	emitP68StoreLiteralV2(e, 80, 192)
	emitP68StoreLiteralV2(e, 88, runtimeabi.MemoryProcessRootDomainHandleV2)
	emitTestMovRegRsp(e, testRegRdi, p68BindingLocalV2)
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{0, 192<<32 | 1}, {8, 1<<32 | 1}, {24, 1}, {32, 1},
		{64, runtimeabi.MemoryProcessRootDomainHandleV2}, {72, 1},
	} {
		emitP68StoreLiteralV2(e, field.offset, field.value)
	}
	emitP68StoreLocalV2(e, 56, p68WorkerLocalV2)
	emitMemoryRuntimeDigestAtRdi(e, runtimeabi.MemoryRuntimeV2FullProviderDigest(), 80)
	emitMemoryRuntimeDigestAtRdi(e, runtimeabi.MemoryRuntimeMaintenanceProviderDigestV1(), 112)
	emitMemoryRuntimeDigestAtRdi(e, runtimeabi.ExecutionKernelCombinedDigestBytesV1(), 144)
	e.MovEdiImm32(1)
	emitTestMovRegImm64(e, testRegRsi, runtimeabi.MemoryProcessRootDomainHandleV2)
	emitTestMovRegRsp(e, testRegRdx, p68WorkerLocalV2)
	e.XorEcxEcx()
	e.MovR8dImm32(uint32(runtimeabi.MemoryWorkerAttachCurrentMainV2))
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeWorkerAttachV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 101, done)
	emitP68SaveRegV2(e, p68TLSLocalV2, testRegRdx)
	emitTestMovRegRsp(e, testRegRdi, p68BindingLocalV2)
	emitP68StoreLocalV2(e, 40, p68TLSLocalV2)
	emitTestMovRegRsp(e, testRegRdi, p68TLSLocalV2)
	e.MovRaxFromRdiDisp(8) // real public Memory allocator shard
	emitTestMovRegRsp(e, testRegRdi, p68WorkerLocalV2)
	e.MovMem64RdiDispRax(56)
	emitTestMovRegRsp(e, testRegRdi, p68BindingLocalV2)
	e.MovMem64RdiDispRax(48)
	// The existing Kernel bootstrap also records the private route at TLS368.
	// This fixture producer mirrors it; the P68 validator never reads TLS368.
	emitTestMovRegRsp(e, testRegRdi, p68TLSLocalV2)
	e.MovRaxFromRdiDisp(368)
	emitTestMovRegRsp(e, testRegRdi, p68BindingLocalV2)
	e.MovMem64RdiDispRax(176)
	e.MovMem32RdiDispImm32(8, int32(runtimeabi.WorkerBindingReadyV1))
}

func emitP68FixtureActivationV2(
	e *x64.Emitter, ordinal uint32, rdata []byte, attack string, done *[]int,
) {
	emitLifecycleMmapForTest(e, runtimeabi.MaximumTicketsV1*runtimeabi.KernelTicketSlotBytesV1)
	emitLifecycleMmapCheckForTest(e, 110, done)
	e.MovMem64RspDispRax(p68TicketArenaLocalV2)
	e.AddRaxImm32(int32(ordinal) * 192)
	e.MovMem64RspDispRax(p68TicketLocalV2)
	emitTestMovRegRsp(e, testRegRdi, p68SlotLocalV2)
	ticketHandle := uint64(77)<<32 | uint64(ordinal+1)
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{8, 42<<16 | 1<<9 | 4}, {16, 0}, {176, ticketHandle},
		{200, uint64(ordinal+1)<<32 | 7}, {216, 0x1000}, {264, 0}, {448, 0},
	} {
		emitP68StoreLiteralV2(e, field.offset, field.value)
	}
	// closed_pair restores a stale pair only in the Actor row; real Memory
	// remains closed. process_pair replaces both values, not just one half.
	if attack == "process_pair" {
		emitP68StoreLiteralV2(e, 464, runtimeabi.MemoryProcessRootDomainHandleV2)
		emitP68StoreLiteralV2(e, 472, linuxX64MemoryProcessAllocatorAuthorityHandle)
	} else {
		emitP68StoreLocalV2(e, 464, p68DomainLocalV2)
		emitP68StoreLocalV2(e, 472, p68AuthorityLocalV2)
	}
	var rowDigest [32]byte
	copy(rowDigest[:], rdata[128+416:128+448])
	emitMemoryRuntimeDigestAtRdi(e, rowDigest, 400)
	e.MovRaxFromRdiDisp(464)
	emitTestMovRegRsp(e, testRegRdi, p68TicketLocalV2)
	e.MovMem64RdiDispRax(16)
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{0, 77<<32 | 4<<16 | 1}, {24, actorDomainGenerationForTest},
		{64, 64<<32 | 1}, {80, actorDomainGenerationForTest}, {88, 41},
		{96, ticketHandle}, {112, 0x1000<<32 | 1}, {120, 77}, {168, 77 << 32},
	} {
		emitP68StoreLiteralV2(e, field.offset, field.value)
	}
	emitP68StoreLocalV2(e, 72, p68SlotLocalV2)
	emitMemoryRuntimeDigestAtRdi(e, runtimeabi.ActivationDescriptorDigestBytesV1(), 32)
}

func emitP68FixtureLocatorV2(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
	emitP68AddressV2(e, relocs, p68LocatorSymbolV2, 0, testRegRdi)
	emitP68SaveRegV2(e, p68LocatorLocalV2, testRegRdi)
	emitP68AddressV2(e, relocs, p68RDataSymbolV2, p68TemplateOffsetV2, testRegRsi)
	e.MovEcxImm32(4096)
	e.Emit(0xfc, 0xf3, 0xa4)
	emitTestMovRegRsp(e, testRegRdi, p68LocatorLocalV2)
	emitP68StoreLocalV2(e, 16, p68ActorBaseLocalV2)
	emitP68StoreLocalV2(e, 160, p68TicketArenaLocalV2)
	for _, field := range []struct {
		offset int32
		addend uint32
	}{
		{288, 0}, {336, p68ProviderOffsetV2}, {384, p68LeafOffsetV2},
		{432, p68ProofOffsetV2}, {480, p68TargetOffsetV2},
	} {
		emitP68AddressV2(e, relocs, p68RDataSymbolV2, field.addend, testRegRax)
		e.MovMem64RdiDispRax(field.offset)
	}
	// The real complete-P61 checker runs before this fixture seals the page.
	// Other startup payloads below remain placeholders, not dispatch authority.
	emitRuntimeCallForTest(e, relocs, p68RegistrySymbolV2)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 122, done)
	prefix := []byte(actorprogram.RuntimeLocatorContentDomainV2)
	const scratch = 256
	for offset := 0; offset < len(prefix); offset += 8 {
		var word [8]byte
		copy(word[:], prefix[offset:])
		e.MovRaxImm64(binary.LittleEndian.Uint64(word[:]))
		e.MovMem64RspDispRax(scratch + int32(offset))
	}
	emitTestMovRegRsp(e, testRegRsi, p68LocatorLocalV2)
	e.LeaRdiRspDisp(scratch + int32(len(prefix)))
	e.MovEcxImm32(actorprogram.RuntimeLocatorBytesV2)
	e.Emit(0xf3, 0xa4)
	e.XorEaxEax()
	for offset := 688; offset < 720; offset += 8 {
		e.MovMem64RspDispRax(scratch + int32(len(prefix)+offset))
	}
	e.LeaRdiRspDisp(scratch)
	e.MovEsiImm32(uint32(len(prefix) + actorprogram.RuntimeLocatorBytesV2))
	emitTestMovRegRsp(e, testRegRdx, p68LocatorLocalV2)
	e.Emit(0x48, 0x81, 0xc2) // add rdx,688
	emitLifecycleUint32ForTest(e, 688)
	emitRuntimeCallForTest(e, relocs, p68SHA256SymbolV2)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 120, done)
	emitTestMovRegRsp(e, testRegRdi, p68LocatorLocalV2)
	e.MovEsiImm32(4096)
	e.MovEdxImm32(1) // PROT_READ, never writable/executable after fixture publication
	e.MovEaxImm32(10)
	e.Syscall()
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 121, done)
}
