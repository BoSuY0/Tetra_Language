package memrt

import (
	"encoding/binary"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	islandOwnerArenaLocal int32 = -400 - 8*iota
	islandOwnerArenaLockedLocal
	islandOwnerNextLocal
	islandOwnerVirginLocal
	islandOwnerClaimedLocal
	islandCallerDomainLocal
	islandCallerAuthorityLocal
	islandLifecycleStatusLocal
	islandLifecycleOutput32Local = -496
	islandLifecycleOutput16Local = -512
	islandOwnerIssueLocal        = -520
	islandCallerSlotLocal        = -528
	islandCallerPinnedLocal      = -536
	islandLifecycleFrameBytes    = 544
)

// These helpers use the canonical dynamic-owner header and its own registry
// lock. The caller holds a directory operation. Never acquire this lock while
// holding the Memory root registry lock: close holds this lock across its
// backing transaction, which acquires the root registry lock internally.
func emitIslandOwnerArenaAddressV2(c islandBackingEmitterV1) {
	e := c.e
	e.MovEaxImm32(1)
	e.MovMem64RbpDispRax(domainCloseLocalOwnerHandle)
	for _, class := range domainOwnerClasses {
		if class.island {
			emitDomainResolveOwnerEntry(e, class, domainOwnerLocals{
				root: domainCloseLocalRoot, ownerHandle: domainCloseLocalOwnerHandle,
				row: c.ownerRow, failAt: c.failAt,
			})
		}
	}
	e.MovRaxFromRbpDisp(c.ownerRow)
	e.AddRaxImm32(-4096)
	e.MovMem64RbpDispRax(islandOwnerArenaLocal)
}

func emitIslandOwnerArenaLockV2(c islandBackingEmitterV1) {
	e := c.e
	e.MovRdiFromRbpDisp(islandOwnerArenaLocal)
	e.AddRdiImm32(44)
	retry := len(e.Buf)
	e.XorEaxEax()
	e.MovR8dImm32(1)
	e.LockCmpxchgMem32RdiPtrR8d()
	held := e.JzRel32()
	e.CmpEaxImm32(1)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.Emit(0xf3, 0x90)
	patchMemoryRuntimeJump(e, e.JmpRel32(), retry)
	patchMemoryRuntimeJump(e, held, len(e.Buf))
	emitDomainSetFlag(e, islandOwnerArenaLockedLocal)
}

func emitIslandOwnerArenaUnlockV2(c islandBackingEmitterV1) {
	c.e.MovRdiFromRbpDisp(islandOwnerArenaLocal)
	c.e.MovMem32RdiDispImm32(44, 0)
	emitDomainClearFlag(c.e, islandOwnerArenaLockedLocal)
}

func emitIslandOwnerArenaValidateV2(c islandBackingEmitterV1) {
	e := c.e
	e.MovRdiFromRbpDisp(islandOwnerArenaLocal)
	for _, field := range []struct{ offset, want int32 }{
		{0, 1}, {4, 4096}, {8, 3}, {12, 128}, {16, 65536}, {44, 1}, {64, 96}, {68, 0},
	} {
		emitDomainCmpDwordAtRdi(e, field.offset, field.want)
		islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	}
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64",
		tobj.ObjectRequirementIslandBackingV1)
	if err != nil {
		panic(err)
	}
	for _, row := range profile.Rows {
		if row.Kind == tobj.ObjectContractIslandLayoutV1 {
			for word := 0; word < 4; word++ {
				e.MovRaxFromRdiDisp(int32(72 + word*8))
				emitDomainMovRdxImm64(e, binary.LittleEndian.Uint64(row.Digest[word*8:word*8+8]))
				e.Emit(0x48, 0x39, 0xd0)
				islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
			}
		}
	}
	// The resolver has already checked the generation against the directory.
	// Check the reserved tail with a bounded loop, not a second owner table.
	e.AddRdiImm32(104)
	e.MovEcxImm32((4096 - 104) / 8)
	tail := len(e.Buf)
	emitDomainCmpQwordZeroAtRdi(e, 0)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.AddRdiImm32(8)
	e.DecEcx()
	patchMemoryRuntimeJump(e, e.JnzRel32(), tail)
	e.MovRdiFromRbpDisp(islandOwnerArenaLocal)
	e.MovEaxFromRdiDisp(20)
	e.CmpRaxImm32(65536)
	islandBackingRequireV1(c, emitAllocateJbeRel32(e), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.MovMem64RbpDispRax(islandOwnerVirginLocal)
	e.MovRdxRax()
	e.MovEaxFromRdiDisp(24)
	e.Emit(0x48, 0x39, 0xd0)
	islandBackingRequireV1(c, emitAllocateJbeRel32(e), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.MovMem64RbpDispRax(islandOwnerNextLocal)
	e.TestRaxRax()
	head := e.JnzRel32()
	emitDomainCmpDwordAtRdi(e, 28, 0)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	counted := e.JmpRel32()
	patchMemoryRuntimeJump(e, head, len(e.Buf))
	emitDomainCmpDwordAtRdi(e, 28, 0)
	islandBackingRequireV1(c, e.JnzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, counted, len(e.Buf))
	e.Emit(0x45, 0x31, 0xc0) // xor r8d, r8d: conservation sum
	for _, offset := range []int32{28, 32, 36, 40} {
		e.MovEaxFromRdiDisp(offset)
		limit := int32(65536)
		if offset == 40 {
			limit = 4096
		}
		e.CmpRaxImm32(limit)
		islandBackingRequireV1(c, emitAllocateJbeRel32(e), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		e.Emit(0x49, 0x01, 0xc0) // add r8, rax
	}
	e.MovRaxFromRbpDisp(islandOwnerVirginLocal)
	e.CmpRaxR8()
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.MovRaxFromRdiDisp(48)
	emitDomainMovRdxFromRbp(e, islandOwnerVirginLocal)
	e.Emit(0x48, 0x39, 0xd0)
	islandBackingRequireV1(c, e.JaeRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.MovMem64RbpDispRax(islandOwnerIssueLocal)
}

func emitIslandOwnerClaimV2(c islandBackingEmitterV1) {
	e := c.e
	emitIslandOwnerArenaAddressV2(c)
	emitIslandOwnerArenaLockV2(c)
	emitIslandOwnerArenaValidateV2(c)
	e.MovRaxFromRbpDisp(islandOwnerIssueLocal)
	e.CmpRaxImm32(-1)
	islandBackingRequireV1(c, e.JnzRel32(), runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	e.MovRaxFromRbpDisp(islandOwnerNextLocal)
	e.TestRaxRax()
	virgin := e.JzRel32()
	e.MovMem64RbpDispRax(domainCloseLocalOwnerHandle)
	e.AddRaxImm32(-1)
	emitIslandOwnerRowFromOrdinalV2(c)
	// A free row already contains the next incarnation, installed at close.
	emitDomainCmpDwordAtRdi(e, 0, 0)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.MovEaxFromRdiDisp(4)
	emitDomainMovRdxFromRbp(e, domainCloseLocalOwnerHandle)
	e.AddRdxImm32(-1)
	e.Emit(0x48, 0x39, 0xd0)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	for _, field := range []struct{ offset, local int32 }{
		{8, domainCloseLocalOwnerGeneration}, {16, islandLocalEpoch},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		e.TestRaxRax()
		islandBackingRequireV1(c, e.JnzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		e.MovMem64RbpDispRax(field.local)
	}
	e.Emit(0x48, 0xc1, 0xe8, 48)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	for _, offset := range []int32{24, 32, 40, 48, 56, 64, 72, 88, 104, 112, 120} {
		emitDomainCmpQwordZeroAtRdi(e, offset)
		islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	}
	emitDomainCmpDwordAtRdi(e, 100, 0)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.MovEaxFromRdiDisp(96)
	emitDomainMovRdxFromRbp(e, islandOwnerVirginLocal)
	e.Emit(0x48, 0x39, 0xd0)
	islandBackingRequireV1(c, emitAllocateJbeRel32(e), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	emitDomainMovRdxFromRbp(e, domainCloseLocalOwnerHandle)
	e.Emit(0x48, 0x39, 0xd0)
	islandBackingRequireV1(c, e.JnzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.MovMem64RbpDispRax(islandOwnerNextLocal)
	e.TestRaxRax()
	next := e.JnzRel32()
	e.MovRdiFromRbpDisp(islandOwnerArenaLocal)
	emitDomainCmpDwordAtRdi(e, 28, 1)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	nextValid := e.JmpRel32()
	patchMemoryRuntimeJump(e, next, len(e.Buf))
	e.MovRdiFromRbpDisp(islandOwnerArenaLocal)
	e.MovEaxFromRdiDisp(28)
	e.CmpEaxImm32(1)
	islandBackingRequireV1(c, e.JaRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, nextValid, len(e.Buf))
	e.MovRdiFromRbpDisp(c.ownerRow)
	// A delayed stale resolver can own a pin on a just-freed row. Never clear
	// that pin. Reserve closed-zero admission atomically or leave the list intact.
	e.AddRdiImm32(80)
	e.XorEaxEax()
	e.MovR8Rax()
	e.Emit(0x49, 0x0f, 0xba, 0xe8, 63) // bts r8, 63
	e.LockCmpxchgMem64RdiPtrR8()
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusBusy)
	e.MovRdiFromRbpDisp(islandOwnerArenaLocal)
	e.MovRaxFromRbpDisp(islandOwnerNextLocal)
	e.MovMem32RdiDispEax(24)
	emitDomainAddHeaderDword(e, islandOwnerArenaLocal, 28, -1)
	claimed := e.JmpRel32()
	patchMemoryRuntimeJump(e, virgin, len(e.Buf))
	e.MovRaxFromRbpDisp(islandOwnerVirginLocal)
	e.CmpRaxImm32(65536)
	islandBackingRequireV1(c, emitWorkerJbRel32(e), runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(domainCloseLocalOwnerHandle)
	e.AddRaxImm32(-1)
	emitIslandOwnerRowFromOrdinalV2(c)
	for offset := int32(0); offset < 128; offset += 8 {
		emitDomainCmpQwordZeroAtRdi(e, offset)
		islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	}
	e.MovEaxImm32(1)
	e.MovMem64RbpDispRax(domainCloseLocalOwnerGeneration)
	e.MovMem64RbpDispRax(islandLocalEpoch)
	emitDomainAddHeaderDword(e, islandOwnerArenaLocal, 20, 1)
	patchMemoryRuntimeJump(e, claimed, len(e.Buf))
	// No fallible operation follows reservation while the header is locked.
	emitDomainAddHeaderDword(e, islandOwnerArenaLocal, 36, 1)
	e.MovRdiFromRbpDisp(islandOwnerArenaLocal)
	e.MovRaxFromRbpDisp(islandOwnerIssueLocal)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(48)
	e.MovRdiFromRbpDisp(c.ownerRow)
	e.MovRaxFromRbpDisp(domainCloseLocalOwnerHandle)
	e.AddRaxImm32(-1)
	e.MovMem32RdiDispEax(4)
	for _, field := range []struct{ offset, local int32 }{
		{8, domainCloseLocalOwnerGeneration}, {16, islandLocalEpoch}, {24, islandLocalCapacity},
	} {
		e.MovRaxFromRbpDisp(field.local)
		e.MovMem64RdiDispRax(field.offset)
	}
	e.MovRaxFromRbpDisp(islandLocalHeader)
	e.MovMem32RdiDispEax(88)
	e.MovRaxFromRbpDisp(islandLocalFlags)
	e.MovMem32RdiDispEax(92)
	e.XorEaxEax()
	e.MovMem64RdiDispRax(96)
	e.MovMem64RdiDispRax(80)
	e.MovEaxImm32(1)
	e.MovMem32RdiDispEax(0)
	emitDomainSetFlag(e, islandOwnerClaimedLocal)
	e.MovRaxFromRbpDisp(islandLocalEpoch)
	e.ShlRaxImm8(16)
	emitDomainMovRdxFromRbp(e, domainCloseLocalOwnerHandle)
	e.AddRdxImm32(-1)
	e.Emit(0x48, 0x09, 0xd0)
	e.MovMem64RbpDispRax(islandLocalCapability)
	emitIslandOwnerArenaUnlockV2(c)
}

func emitIslandOwnerRowFromOrdinalV2(c islandBackingEmitterV1) {
	c.e.ShlRaxImm8(7)
	emitDomainMovRdxFromRbp(c.e, islandOwnerArenaLocal)
	c.e.AddRaxRdx()
	c.e.AddRaxImm32(4096)
	c.e.MovMem64RbpDispRax(c.ownerRow)
	c.e.MovRdiRax()
}
