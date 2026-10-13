package memrt

import "tetra_language/compiler/internal/runtimeabi"

// Prepare holds the owner-header lock through the external close call. All
// fallible accounting checks precede unmap/protection. The finish suffix does
// not resolve a pointer through the now inaccessible backing header.
func emitIslandOwnerPrepareFinishV2(c islandBackingEmitterV1) {
	e := c.e
	e.MovRaxFromRbpDisp(domainCloseLocalOwnerHandle)
	e.AddRaxImm32(-1)
	e.ShlRaxImm8(7)
	e.MovRdxRax()
	e.MovRaxFromRbpDisp(c.ownerRow)
	e.Emit(0x48, 0x29, 0xd0)
	e.AddRaxImm32(-4096)
	e.MovMem64RbpDispRax(islandOwnerArenaLocal)
	emitIslandOwnerArenaLockV2(c)
	emitIslandOwnerArenaValidateV2(c)
	e.MovRdiFromRbpDisp(islandOwnerArenaLocal)
	e.MovEaxFromRdiDisp(36)
	e.TestRaxRax()
	islandBackingRequireV1(c, e.JnzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.MovRaxFromRbpDisp(domainCloseLocalOwnerHandle)
	emitDomainMovRdxFromRbp(e, islandOwnerVirginLocal)
	e.Emit(0x48, 0x39, 0xd0)
	islandBackingRequireV1(c, emitAllocateJbeRel32(e), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.MovRaxFromRbpDisp(islandOwnerNextLocal)
	emitDomainMovRdxFromRbp(e, domainCloseLocalOwnerHandle)
	e.Emit(0x48, 0x39, 0xd0)
	islandBackingRequireV1(c, e.JnzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.TestRaxRax()
	emptyHead := e.JzRel32()
	e.AddRaxImm32(-1)
	e.ShlRaxImm8(7)
	emitDomainMovRdxFromRbp(e, islandOwnerArenaLocal)
	e.AddRaxRdx()
	e.AddRaxImm32(4096)
	e.MovRdiRax()
	emitDomainCmpDwordAtRdi(e, 0, 0)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, emptyHead, len(e.Buf))
	e.MovRdiFromRbpDisp(islandOwnerArenaLocal)
	if c.closing {
		e.MovRaxFromRbpDisp(islandLocalFlags)
		e.TestRaxRax()
		normal := e.JzRel32()
		e.MovEaxFromRdiDisp(40)
		e.CmpEaxImm32(4096)
		islandBackingRequireV1(c, emitWorkerJbRel32(e), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, normal, len(e.Buf))
	}
}

// Pair clear is ordered authority then domain. These loads are from the owner
// arena, never the backing mapping, including after debug PROT_NONE.
func emitIslandOwnerClearPairV2(c islandBackingEmitterV1) {
	e := c.e
	e.MovRdiFromRbpDisp(c.ownerRow)
	e.XorEaxEax()
	e.MovMem64RdiDispRax(40)
	e.MovMem64RdiDispRax(32)
	for _, offset := range []int32{40, 32} {
		emitDomainCmpQwordZeroAtRdi(e, offset)
		islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	}
}

func emitIslandOwnerFinishNormalV2(c islandBackingEmitterV1) {
	e := c.e
	emitIslandOwnerClearPairV2(c)
	// Clear nonidentity fields while preserving permanently closed admission
	// until a reusable FREE row is complete. Never copy a saved open pin word.
	e.XorEaxEax()
	for _, offset := range []int32{24, 48, 56, 64, 72, 88, 96, 104, 112, 120} {
		e.MovMem64RdiDispRax(offset)
	}
	e.MovRaxFromRdiDisp(8)
	e.CmpRaxImm32(-1)
	retired := []int{e.JzRel32()}
	e.MovRaxFromRdiDisp(16)
	emitDomainMovRdxImm64(e, 1<<48-1)
	e.Emit(0x48, 0x39, 0xd0)
	retired = append(retired, e.JzRel32())
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(16)
	e.MovRaxFromRdiDisp(8)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(8)
	e.MovRaxFromRbpDisp(islandOwnerNextLocal)
	e.MovMem32RdiDispEax(96)
	e.MovRdiFromRbpDisp(islandOwnerArenaLocal)
	e.MovRaxFromRbpDisp(domainCloseLocalOwnerHandle)
	e.MovMem32RdiDispEax(24)
	emitDomainAddHeaderDword(e, islandOwnerArenaLocal, 28, 1)
	emitDomainAddHeaderDword(e, islandOwnerArenaLocal, 36, -1)
	e.MovRdiFromRbpDisp(c.ownerRow)
	e.XorEaxEax()
	e.MovMem64RdiDispRax(80)
	e.MovMem32RdiDispEax(0)
	done := e.JmpRel32()
	for _, at := range retired {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	emitDomainAddHeaderDword(e, islandOwnerArenaLocal, 32, 1)
	emitDomainAddHeaderDword(e, islandOwnerArenaLocal, 36, -1)
	e.MovRdiFromRbpDisp(c.ownerRow)
	e.MovEaxImm32(6)
	e.MovMem32RdiDispEax(0)
	patchMemoryRuntimeJump(e, done, len(e.Buf))
	emitDomainClearFlag(e, islandOwnerClaimedLocal)
	emitIslandOwnerArenaUnlockV2(c)
}

func emitIslandOwnerFinishRetainedV2(c islandBackingEmitterV1) {
	e := c.e
	emitIslandOwnerClearPairV2(c)
	e.MovEaxImm32(3)
	e.MovMem32RdiDispEax(92)
	emitDomainAddHeaderDword(e, islandOwnerArenaLocal, 40, 1)
	emitDomainAddHeaderDword(e, islandOwnerArenaLocal, 36, -1)
	e.MovRdiFromRbpDisp(c.ownerRow)
	e.MovEaxImm32(5)
	e.MovMem32RdiDispEax(0)
	emitDomainClearFlag(e, islandOwnerClaimedLocal)
	emitIslandOwnerArenaUnlockV2(c)
}
