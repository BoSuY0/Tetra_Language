package memrt

import (
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/runtime/runtimeabi"
)

func emitIslandOperationResetV2(c islandBackingEmitterV1,
	gate islandOperationGateEmitterV2, corruptAt int) {
	e := c.e
	e.MovRaxFromRbpDisp(islandLocalEpoch)
	emitDomainMovRdxImm64(e, (uint64(1)<<48)-1)
	e.Emit(0x48, 0x39, 0xd0)
	islandBackingRequireV1(c, e.JnzRel32(), runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	gate.promote()
	emitIslandOperationRevalidateExclusiveV2(c, corruptAt)
	e.MovEaxImm32(2)
	e.MovR8dImm32(3)
	e.LockCmpxchgMem32RdiPtrR8d() // ACTIVE -> RESETTING
	patchMemoryRuntimeJump(e, e.JnzRel32(), corruptAt)
	emitIslandBackingScrubV1(e, c.mapping())
	emitIslandReturnUsedPages(e, c.mapping())
	e.MovRdiFromRbpDisp(c.ownerRow)
	e.MovRaxFromRbpDisp(islandLocalEpoch)
	e.MovMem64RdiDispRax(120)
	e.XorEaxEax()
	e.MovMem64RdiDispRax(72)
	e.MovRaxFromRbpDisp(islandLocalCapability)
	e.AddRaxImm32(1 << 16)
	e.MovMem64RbpDispRax(islandOperationResultLocal)
	e.MovRdiFromRbpDisp(islandLocalBase)
	e.MovMem64RdiDispRax(8)
	e.MovRdiFromRbpDisp(c.ownerRow)
	e.MovRaxFromRbpDisp(islandLocalEpoch)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(16)
	e.MovEaxImm32(2)
	e.MovMem32RdiDispEax(0)
	e.XorEaxEax()
	e.MovMem64RdiDispRax(80)
}

// The scrub preserves the header and any bytes after the used range. Return
// only whole pages in that range, after scrubbing. If the kernel declines the
// advice, the same reset still succeeds with the pages cleared.
func emitIslandReturnUsedPages(e *x64.Emitter, l islandBackingMappingLocalsV1) {
	const pageBytes = 1 << linuxX64MemoryPageShift
	e.MovRaxFromRbpDisp(l.used)
	emitWorkerMovRdxFromRbpDisp(e, l.header)
	e.AddRaxRdx()
	e.Emit(0x48, 0x25) // and rax, -pageBytes
	emitWorkerUint32(e, -pageBytes)
	// The normal and debug headers both occupy the first page of the mapping.
	e.AddRaxImm32(-pageBytes)
	e.TestRaxRax()
	empty := e.JleRel32()
	e.MovRsiRax()
	e.MovRaxFromRbpDisp(l.base)
	e.AddRaxImm32(pageBytes)
	e.MovRdiRax()
	e.MovEdxImm32(4) // MADV_DONTNEED
	e.MovEaxImm32(linuxSysMadvise)
	e.Syscall()
	patchMemoryRuntimeJump(e, empty, len(e.Buf))
}

func emitIslandOperationRevalidateExclusiveV2(c islandBackingEmitterV1, corruptAt int) {
	e := c.e
	// After promotion any discrepancy is internal fatal and keeps admission
	// closed. Every field from the pinned snapshot is checked before mutation.
	c.failAt = corruptAt
	e.MovRdiFromRbpDisp(c.ownerRow)
	emitIslandOperationTokenV2(c)
	islandBackingEqualLocalV1(c, 8, domainCloseLocalOwnerGeneration)
	for _, field := range islandOperationSnapshotFieldsV2 {
		islandBackingEqualLocalV1(c, field.offset, field.local)
	}
	for _, field := range []struct{ offset, local int32 }{
		{88, islandLocalHeader}, {92, islandLocalFlags},
	} {
		e.MovEaxFromRdiDisp(field.offset)
		emitDomainMovRdxFromRbp(e, field.local)
		e.Emit(0x48, 0x39, 0xd0)
		islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	}
	for _, offset := range []int32{96, 104} {
		emitDomainCmpQwordZeroAtRdi(e, offset)
		islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	}
	e.MovRaxImm64(uint64(1) << 63)
	e.MovRdxRax()
	e.MovRaxFromRdiDisp(80)
	e.Emit(0x48, 0x39, 0xd0)
	patchMemoryRuntimeJump(e, e.JnzRel32(), corruptAt)
	emitIslandBackingValidateMappingV1(e, c.mapping())
	e.MovRdiFromRbpDisp(c.ownerRow)
}

func emitIslandOperationMakeV2(c islandBackingEmitterV1) {
	e := c.e
	e.MovRaxFromRbpDisp(islandOperationAlignmentLocal)
	e.TestRaxRax()
	islandBackingRequireV1(c, e.JnzRel32(), runtimeabi.MemoryRuntimeV2StatusUnsupportedAlignment)
	e.CmpRaxImm32(int32(runtimeabi.WorkerSpanHeapV2Alignment))
	islandBackingRequireV1(c, emitAllocateJbeRel32(e),
		runtimeabi.MemoryRuntimeV2StatusUnsupportedAlignment)
	e.MovRdxRax()
	e.AddRdxImm32(-1)
	e.Emit(0x48, 0x85, 0xd0) // test rax, rdx: power of two
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusUnsupportedAlignment)
	// Align the absolute payload address. Padding is part of the used extent.
	e.MovRaxFromRbpDisp(islandLocalBase)
	emitDomainMovRdxFromRbp(e, islandLocalHeader)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(islandLocalOutput) // payload base, not an output pointer
	e.MovRdiFromRbpDisp(c.ownerRow)
	e.AddRdiImm32(72)
	retry := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	e.MovMem64RbpDispRax(islandLocalUsed)
	emitDomainMovRdxFromRbp(e, islandLocalCapacity)
	e.Emit(0x48, 0x39, 0xd0)
	islandBackingRequireV1(c, emitAllocateJbeRel32(e), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	emitDomainMovRdxFromRbp(e, islandLocalOutput)
	e.AddRaxRdx()
	islandBackingRequireV1(c, e.JaeRel32(), runtimeabi.MemoryRuntimeV2StatusSizeOverflow)
	emitDomainMovRdxFromRbp(e, islandOperationAlignmentLocal)
	e.AddRdxImm32(-1)
	e.AddRaxRdx()
	islandBackingRequireV1(c, e.JaeRel32(), runtimeabi.MemoryRuntimeV2StatusSizeOverflow)
	e.Emit(0x48, 0xf7, 0xd2, 0x48, 0x21, 0xd0) // not rdx; and rax, rdx
	e.MovMem64RbpDispRax(islandOperationResultLocal)
	emitDomainMovRdxFromRbp(e, islandLocalOutput)
	e.Emit(0x48, 0x29, 0xd0) // sub rax, rdx
	emitDomainMovRdxFromRbp(e, islandOperationSizeLocal)
	e.AddRaxRdx()
	islandBackingRequireV1(c, e.JaeRel32(), runtimeabi.MemoryRuntimeV2StatusSizeOverflow)
	emitDomainMovRdxFromRbp(e, islandLocalCapacity)
	e.Emit(0x48, 0x39, 0xd0)
	islandBackingRequireV1(c, emitAllocateJbeRel32(e), runtimeabi.MemoryRuntimeV2StatusBudgetExceeded)
	e.MovR8Rax()
	e.MovRaxFromRbpDisp(islandLocalUsed)
	e.LockCmpxchgMem64RdiPtrR8()
	patchMemoryRuntimeJump(e, e.JnzRel32(), retry)
}
