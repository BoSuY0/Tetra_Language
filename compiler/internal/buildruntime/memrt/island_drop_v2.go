package memrt

import "tetra_language/compiler/internal/runtimeabi"

func emitIslandOperationDropV2(c islandBackingEmitterV1, gate islandOperationGateEmitterV2,
	corruptAt int, call func(string)) {
	e := c.e
	gate.promote()
	emitIslandOperationRevalidateExclusiveV2(c, corruptAt)
	// The sole backing block is the complete Island domain charge. Require
	// it before domain_close; otherwise an empty corrupted domain could be
	// revoked before the backing provider gets to reject its accounting.
	e.MovRdiFromRbpDisp(domainCloseLocalSlot)
	for _, offset := range []int32{linuxX64MemoryDomainOperationPinsOffset,
		linuxX64MemoryDomainRemotePendingOffset, linuxX64MemoryDomainChildCountOffset} {
		emitDomainCmpQwordZeroAtRdi(e, offset)
		islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusBusy)
	}
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainLiveBlocksOffset)
	e.CmpRaxImm32(1)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	for _, offset := range []int32{linuxX64MemoryDomainLiveBytesOffset,
		linuxX64MemoryDomainRequestedBytesOffset, linuxX64MemoryDomainUsableBytesOffset,
		linuxX64MemoryDomainPeakLiveBytesOffset} {
		islandBackingEqualLocalV1(c, offset, islandLocalCapacity)
	}
	c.closing = true
	emitIslandOwnerPrepareFinishV2(c)
	e.MovRdiFromRbpDisp(c.ownerRow)
	e.MovEaxImm32(2)
	e.MovR8dImm32(4)
	e.LockCmpxchgMem32RdiPtrR8d() // ACTIVE -> CLOSING
	patchMemoryRuntimeJump(e, e.JnzRel32(), corruptAt)
	emitIslandLifecycleDomainCloseV2(c, call)
	e.CmpRaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty))
	closedAdmission := e.JzRel32()
	patchMemoryRuntimeJump(e, e.JmpRel32(), c.failAt)
	patchMemoryRuntimeJump(e, closedAdmission, len(e.Buf))
	emitIslandLifecycleBackingCloseV2(c, call)
	e.TestRaxRax()
	patchMemoryRuntimeJump(e, e.JnzRel32(), c.failAt)
	c.failAt = corruptAt
	emitIslandLifecycleFinishV2(c)
	emitDomainClearFlag(e, islandOperationResultLocal)
}

func emitIslandLifecycleBackingCloseV2(c islandBackingEmitterV1, call func(string)) {
	e := c.e
	e.SubRspImm32(16)
	e.MovRaxFromRbpDisp(islandLocalAllocationToken)
	e.MovMem64RspDispRax(0)
	e.MovRaxFromRbpDisp(islandLocalFlags)
	e.MovMem64RspDispRax(8)
	emitIslandLifecyclePairArgumentsV2(c)
	e.MovRaxFromRbpDisp(islandLocalCapability)
	e.MovR8Rax()
	e.MovRaxFromRbpDisp(islandLocalBase)
	e.MovR9Rax()
	call(runtimeabi.MemoryRuntimeIslandBackingCloseV1Symbol)
	e.AddRspImm32(16)
}

func emitIslandLifecycleFinishV2(c islandBackingEmitterV1) {
	e := c.e
	e.MovRaxFromRbpDisp(islandLocalFlags)
	e.TestRaxRax()
	retained := e.JnzRel32()
	emitIslandOwnerFinishNormalV2(c)
	done := e.JmpRel32()
	patchMemoryRuntimeJump(e, retained, len(e.Buf))
	emitIslandOwnerFinishRetainedV2(c)
	patchMemoryRuntimeJump(e, done, len(e.Buf))
}
