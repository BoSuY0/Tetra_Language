package memrt

import "tetra_language/compiler/internal/runtimeabi"

func emitActorBindingQueryDirectoryV1(c actorBindingQueryEmitterV1) {
	e := c.e
	e.MovRdiFromRbpDisp(actorQueryRoot)
	for _, field := range []struct{ offset, value int32 }{
		{linuxX64MemoryRootABIVersionOffset, 2},
		{linuxX64MemoryRootBytesOffset, linuxX64MemoryRootBytes},
	} {
		emitDomainCmpDwordAtRdi(e, field.offset, field.value)
		patchMemoryRuntimeJump(e, e.JnzRel32(), c.staleAt)
	}
	e.MovRaxFromRdiDisp(linuxX64MemoryRootGenerationOffset)
	e.TestRaxRax()
	patchMemoryRuntimeJump(e, e.JzRel32(), c.staleAt)
	e.AddRdiImm32(linuxX64MemoryRootTypedOwnerDirectoryOffset)
	for _, field := range []struct{ offset, value int32 }{
		{linuxX64MemoryTypedOwnerDirectoryABIVersionOffset, 2},
		{linuxX64MemoryTypedOwnerDirectoryBytesOffset, linuxX64MemoryRootTypedOwnerDirectoryBytes},
		{linuxX64MemoryTypedOwnerDirectoryEntryCountOffset, 6},
		{linuxX64MemoryTypedOwnerDirectoryEntryBytesOffset, 96},
	} {
		emitDomainCmpDwordAtRdi(e, field.offset, field.value)
		patchMemoryRuntimeJump(e, e.JnzRel32(), c.staleAt)
	}
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedOwnerDirectoryControlOffset)
	e.Emit(0x48, 0x25, 0x03, 0xfc, 0xff, 0xff) // ignore only operation count
	emitActorBindingQueryLiteralV1(c, uint64(1)<<32|1)
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedOwnerDirectoryBoundMaskOffset)
	e.ShrRaxImm8(6)
	e.TestRaxRax()
	patchMemoryRuntimeJump(e, e.JnzRel32(), c.staleAt)
	for offset := int32(32); offset < 128; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		emitActorBindingQueryLiteralV1(c, 0)
	}
}

// These arenas are owned by the authenticated Memory root. Reject null,
// misaligned and overflowing extents before the existing row resolvers read
// them. An arbitrary caller pointer is never used as an arena base.
func emitActorBindingQueryArenasV1(c actorBindingQueryEmitterV1) {
	e := c.e
	for _, field := range []struct{ offset, bytes int32 }{
		{linuxX64MemoryRootDomainArenaOffset, linuxX64MemoryDomainArenaBytes},
		{linuxX64MemoryRootAllocatorAuthorityArenaOffset,
			linuxX64MemoryRootAllocatorAuthorityArenaSize},
	} {
		e.MovRdiFromRbpDisp(actorQueryRoot)
		e.MovRaxFromRdiDisp(field.offset)
		e.TestRaxRax()
		patchMemoryRuntimeJump(e, e.JzRel32(), c.staleAt)
		e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
		patchMemoryRuntimeJump(e, e.JnzRel32(), c.staleAt)
		e.AddRaxImm32(field.bytes)
		patchMemoryRuntimeJump(e, emitWorkerJbRel32(e), c.staleAt)
	}
	e.MovRdiFromRbpDisp(actorQueryRoot)
	for _, offset := range []int32{
		linuxX64MemoryRootDomainArenaGenerationOffset,
		linuxX64MemoryRootAllocatorAuthorityArenaGenerationOffset,
	} {
		e.MovRaxFromRdiDisp(offset)
		emitActorBindingQueryLiteralV1(c, 1)
	}
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDomainArenaOffset)
	e.MovRdiRax()
	for _, field := range []struct{ offset, value int32 }{
		{linuxX64MemoryDomainHeaderABIVersionOffset, 2},
		{linuxX64MemoryDomainHeaderBytesOffset, linuxX64MemoryDomainHeaderBytes},
		{linuxX64MemoryDomainHeaderSlotBytesOffset, linuxX64MemoryDomainSlotBytes},
		{linuxX64MemoryDomainHeaderSlotCountOffset, linuxX64MemoryDomainSlotCount},
	} {
		emitDomainCmpDwordAtRdi(e, field.offset, field.value)
		patchMemoryRuntimeJump(e, e.JnzRel32(), c.staleAt)
	}
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderVirginCursorOffset)
	e.SubRaxImm32(1)
	e.CmpRaxImm32(linuxX64MemoryDomainSlotCount - 1)
	patchMemoryRuntimeJump(e, e.JaRel32(), c.staleAt)
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainHeaderArenaGenerationOffset)
	emitActorBindingQueryLiteralV1(c, 1)
	var invalid []int
	emitDomainActorDigestLiteral(e, linuxX64MemoryDomainHeaderLayoutDigestOffset,
		runtimeabi.MemoryRuntimeDomainOwnerLayoutDigest(), &invalid)
	for _, at := range invalid {
		patchMemoryRuntimeJump(e, at, c.staleAt)
	}
}
