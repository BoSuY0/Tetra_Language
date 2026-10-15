package memrt

import "tetra_language/compiler/internal/runtimeabi"

// RETAINED is neither a reusable direct cache state nor a span state. The
// mapping is absent from the generic pointer page map and belongs exclusively
// to the authenticated Island owner until its final teardown plan unmaps it.
const islandBackingMetadataRetainedV1 = 6

func emitIslandBackingPrepareMetadataV1(c islandBackingEmitterV1) {
	e := c.e
	emitDomainLoadRootToRdi(e, domainCloseLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDirectEpochOffset)
	e.MovRdxRax()
	e.Emit(0x48, 0xc1, 0xea, 0x20)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.CmpEaxImm32(-1)
	islandBackingRequireV1(c, e.JnzRel32(), runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(islandLocalEpoch)
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x83, 0xc8, 1)
	e.MovMem64RbpDispRax(islandLocalAllocationToken)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDirectMetadataOffset)
	e.TestRaxRax()
	readyAt := e.JnzRel32()
	e.MovEdiImm32(0)
	e.MovEsiImm32(linuxX64MemoryDirectMetadataArenaBytes)
	e.MovEdxImm32(3)
	e.MovR10dImm32(34)
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff, 0x45, 0x31, 0xc9)
	e.MovEaxImm32(linuxSysMmap)
	e.Syscall()
	e.SparseMetadataNoHugePagesV10c()
	emitIslandBackingSyscallResultV1(e, c.failAt)
	e.MovRdxRax()
	emitDomainLoadRootToRdi(e, domainCloseLocalRoot)
	e.MovMem64RdiDispRdx(linuxX64MemoryRootDirectMetadataOffset)
	e.MovRaxRdx()
	patchMemoryRuntimeJump(e, readyAt, len(e.Buf))
	e.MovMem64RbpDispRax(islandLocalMetadataArena)
	emitIslandBackingMetadataExtentV1(c)
	e.MovRdiFromRbpDisp(islandLocalMetadataArena)
	loopAt := len(e.Buf)
	emitDomainMovRdxFromRbp(e, islandLocalScratch) // issued end
	e.Emit(0x48, 0x39, 0xd7)                       // cmp rdi, rdx
	virginAt := e.JaeRel32()
	e.MovEaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.TestEaxEax() // exact FREE direct control, no kind or lease bits
	freeAt := e.JzRel32()
	e.AddRdiImm32(linuxX64MemoryDirectMetadataSlotBytes)
	patchMemoryRuntimeJump(e, e.JmpRel32(), loopAt)
	patchMemoryRuntimeJump(e, virginAt, len(e.Buf))
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(islandLocalMetadata)
	emitDomainLoadRootToRdi(e, domainCloseLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDirectIssuedOffset)
	e.CmpRaxImm32(linuxX64MemoryDirectMetadataSlotCount)
	islandBackingRequireV1(c, emitWorkerJbRel32(e), runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	emitDomainSetFlag(e, islandLocalNewSlot)
	e.MovRdiFromRbpDisp(islandLocalMetadata)
	patchMemoryRuntimeJump(e, freeAt, len(e.Buf))
	e.MovMem64RbpDispRdi(islandLocalMetadata)
	for offset := int32(8); offset < 64; offset += 8 {
		emitDomainCmpQwordZeroAtRdi(e, offset)
		islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	}
}

func emitIslandBackingMetadataExtentV1(c islandBackingEmitterV1) {
	e := c.e
	e.MovRaxFromRbpDisp(islandLocalMetadataArena)
	e.TestRaxRax()
	islandBackingRequireV1(c, e.JnzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.AddRaxImm32(linuxX64MemoryDirectMetadataArenaBytes)
	islandBackingRequireV1(c, e.JaeRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	emitDomainLoadRootToRdi(e, domainCloseLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDirectIssuedOffset)
	e.CmpRaxImm32(linuxX64MemoryDirectMetadataSlotCount)
	islandBackingRequireV1(c, emitAllocateJbeRel32(e), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.ShlRaxImm8(linuxX64MemoryDirectMetadataSlotShift)
	emitDomainMovRdxFromRbp(e, islandLocalMetadataArena)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(islandLocalScratch)
}

func emitIslandBackingFindMetadataV1(c islandBackingEmitterV1) {
	e := c.e
	e.MovRaxFromRbpDisp(islandLocalAllocationToken)
	e.CmpEaxImm32(1)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.TestRaxRax()
	islandBackingRequireV1(c, e.JnzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	emitDomainLoadRootToRdi(e, domainCloseLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDirectMetadataOffset)
	e.MovMem64RbpDispRax(islandLocalMetadataArena)
	emitIslandBackingMetadataExtentV1(c)
	e.MovRdiFromRbpDisp(islandLocalMetadataArena)
	loopAt := len(e.Buf)
	emitDomainMovRdxFromRbp(e, islandLocalScratch)
	e.Emit(0x48, 0x39, 0xd7)
	islandBackingRequireV1(c, emitWorkerJbRel32(e), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectTokenOffset)
	emitDomainMovRdxFromRbp(e, islandLocalAllocationToken)
	e.Emit(0x48, 0x39, 0xd0)
	foundAt := e.JzRel32()
	e.AddRdiImm32(linuxX64MemoryDirectMetadataSlotBytes)
	patchMemoryRuntimeJump(e, e.JmpRel32(), loopAt)
	patchMemoryRuntimeJump(e, foundAt, len(e.Buf))
	e.MovMem64RbpDispRdi(islandLocalMetadata)
	for _, field := range []struct{ offset, local int32 }{
		{linuxX64MemoryDirectControlOffset, islandLocalAllocationToken}, // epoch<<32 | LIVE
		{linuxX64MemoryDirectPayloadOffset, islandLocalBase},
		{linuxX64MemoryDirectAuthorityOffset, domainCloseLocalAuthority},
		{linuxX64MemoryDirectDomainOffset, domainCloseLocalDomain},
		{linuxX64MemoryDirectRequestedBytesOffset, islandLocalCapacity},
		{linuxX64MemoryDirectUsableBytesOffset, islandLocalLogical},
	} {
		islandBackingEqualLocalV1(c, field.offset, field.local)
	}
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectOwnerRouteHandleOffset)
	e.MovMem64RbpDispRax(islandLocalRouteHandle)
}

func emitIslandBackingCommitOpenV1(c islandBackingEmitterV1) {
	e := c.e
	emitIslandBackingPublishRootDigestsV1(c)
	e.MovRdiFromRbpDisp(islandLocalMetadata)
	for _, field := range []struct{ offset, local int32 }{
		{8, islandLocalAllocationToken}, {16, islandLocalBase},
		{24, domainCloseLocalAuthority}, {32, islandLocalCapacity},
		{40, islandLocalLogical}, {48, domainCloseLocalDomain}, {56, islandLocalRouteHandle},
	} {
		e.MovRaxFromRbpDisp(field.local)
		e.MovMem64RdiDispRax(field.offset)
	}
	e.MovRaxFromRbpDisp(islandLocalAllocationToken)
	e.MovMem64RdiDispRax(0)
	emitDomainLoadRootToRdi(e, domainCloseLocalRoot)
	e.MovRaxFromRbpDisp(islandLocalEpoch)
	e.MovMem64RdiDispRax(linuxX64MemoryRootDirectEpochOffset)
	e.MovRaxFromRbpDisp(islandLocalNewSlot)
	e.TestRaxRax()
	reusedAt := e.JzRel32()
	emitDomainAddQwordAtRdi(e, linuxX64MemoryRootDirectIssuedOffset, 1)
	patchMemoryRuntimeJump(e, reusedAt, len(e.Buf))
	e.MovRdiFromRbpDisp(domainCloseLocalSlot)
	e.MovRaxFromRbpDisp(islandLocalCapacity)
	for _, offset := range []int32{linuxX64MemoryDomainRequestedBytesOffset,
		linuxX64MemoryDomainUsableBytesOffset, linuxX64MemoryDomainPeakLiveBytesOffset} {
		e.MovMem64RdiDispRax(offset)
	}
	e.MovRdiFromRbpDisp(islandLocalOutput)
	for _, field := range []struct{ offset, local int32 }{
		{0, islandLocalBase}, {8, islandLocalLogical},
		{16, islandLocalAllocationToken}, {24, islandLocalMapped},
	} {
		e.MovRaxFromRbpDisp(field.local)
		e.MovMem64RdiDispRax(field.offset)
	}
	emitDomainClearFlag(e, islandLocalReserved)
}

func emitIslandBackingCommitCloseV1(c islandBackingEmitterV1) {
	e := c.e
	emitIslandBackingDebitLiveV1(c)
	e.MovRaxFromRbpDisp(islandLocalFlags)
	e.TestRaxRax()
	normalAt := e.JzRel32()
	emitDomainLoadRootToRdi(e, domainCloseLocalRoot)
	emitAllocateAddChildCounterLocked(e,
		linuxX64MemoryRootIslandDebugRetainedVirtualBytesOffset, islandLocalMapped)
	emitDomainAddQwordAtRdi(e, linuxX64MemoryRootIslandDebugRetainedMappingCountOffset, 1)
	e.MovRaxFromRbpDisp(islandLocalRetentionSequence)
	e.MovMem64RdiDispRax(linuxX64MemoryRootIslandDebugRetentionSequenceOffset)
	e.MovRdiFromRbpDisp(c.ownerRow)
	e.MovMem64RdiDispRax(104)
	e.MovRdiFromRbpDisp(islandLocalMetadata)
	e.MovRaxFromRbpDisp(islandLocalAllocationToken)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x83, 0xc8, islandBackingMetadataRetainedV1)
	e.MovMem64RdiDispRax(0)
	metadataDoneAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, normalAt, len(e.Buf))
	e.MovRdiFromRbpDisp(islandLocalMetadata)
	e.XorEaxEax()
	for offset := int32(8); offset < 64; offset += 8 {
		e.MovMem64RdiDispRax(offset)
	}
	e.MovRaxFromRbpDisp(islandLocalAllocationToken)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.ShlRaxImm8(32)
	e.MovMem64RdiDispRax(0)
	patchMemoryRuntimeJump(e, metadataDoneAt, len(e.Buf))
	emitDomainCommitClose(e)
	// The caller release-clears authority then domain, and publishes FREE or
	// RETAINED. Raw close deliberately leaves the complete owner pair intact.
}
