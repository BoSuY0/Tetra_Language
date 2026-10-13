package memrt

import "tetra_language/compiler/internal/runtimeabi"

func emitIslandNewCallerV2(c islandBackingEmitterV1) {
	e := c.e
	emitWorkerAcquireRegistryLock(e, domainCloseLocalRoot)
	emitDomainSetFlag(e, islandLocalLocked)
	emitDomainRequireActiveLifecycle(e, domainCloseLocalRoot, true, c.failAt, nil)
	e.MovRaxFromRbpDisp(islandCallerDomainLocal)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0)
	process := e.JzRel32()
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle: islandCallerDomainLocal, root: domainCloseLocalRoot, arena: domainCloseLocalArena,
		slot: islandCallerSlotLocal, ordinal: domainCloseLocalOrdinal, failAt: c.failAt,
	})
	emitDomainLoadParentAuthority(e, domainCloseLocalRoot, islandCallerDomainLocal,
		islandCallerAuthorityLocal, domainCloseLocalOrdinal, 0, c.failAt)
	e.MovRaxFromRbpDisp(islandCallerAuthorityLocal)
	e.Emit(0x48, 0x39, 0xd0)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.MovRdiFromRbpDisp(islandCallerSlotLocal)
	e.AddRdiImm32(linuxX64MemoryDomainOperationPinsOffset)
	retry := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	e.TestRaxRax()
	islandBackingRequireV1(c, e.JgeRel32(), runtimeabi.MemoryRuntimeV2StatusBusy)
	emitDomainMovRdxImm64(e, 1<<63-1)
	e.Emit(0x48, 0x39, 0xd0)
	islandBackingRequireV1(c, e.JnzRel32(), runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	e.MovR8Rax()
	e.Emit(0x49, 0x83, 0xc0, 1)
	e.LockCmpxchgMem64RdiPtrR8()
	patchMemoryRuntimeJump(e, e.JnzRel32(), retry)
	emitDomainSetFlag(e, islandCallerPinnedLocal)
	validated := e.JmpRel32()
	patchMemoryRuntimeJump(e, process, len(e.Buf))
	emitDomainRequireProcessAuthority(e, domainCloseLocalRoot, islandCallerAuthorityLocal, c.failAt)
	patchMemoryRuntimeJump(e, validated, len(e.Buf))
	emitWorkerReleaseRegistryLock(e, domainCloseLocalRoot)
	emitDomainClearFlag(e, islandLocalLocked)
}

func emitIslandNewReleaseCallerV2(c islandBackingEmitterV1) {
	e := c.e
	e.MovRaxFromRbpDisp(islandCallerPinnedLocal)
	e.TestRaxRax()
	none := e.JzRel32()
	e.MovRdiFromRbpDisp(islandCallerSlotLocal)
	e.AddRdiImm32(linuxX64MemoryDomainOperationPinsOffset)
	retry := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	e.TestRaxRax()
	valid := e.JgRel32()
	emitIslandOperationFatalV2(e, "island_internal_invalid")
	patchMemoryRuntimeJump(e, valid, len(e.Buf))
	e.MovR8Rax()
	e.Emit(0x49, 0x83, 0xe8, 1)
	e.LockCmpxchgMem64RdiPtrR8()
	patchMemoryRuntimeJump(e, e.JnzRel32(), retry)
	emitDomainClearFlag(e, islandCallerPinnedLocal)
	patchMemoryRuntimeJump(e, none, len(e.Buf))
}
