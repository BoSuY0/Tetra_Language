package memrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	linuxX64MemoryPageShift             = 12
	linuxX64MemoryPageMapLevels         = 3
	linuxX64MemoryPageMapIndexBits      = 12
	linuxX64MemoryPageMapEntriesPerNode = 1 << linuxX64MemoryPageMapIndexBits
	linuxX64MemoryPageMapNodeBytes      = linuxX64MemoryPageMapEntriesPerNode * 8
	linuxX64MemoryPageMapNodeShift      = 15
	linuxX64MemoryPageMapNodeCount      = 16384
	linuxX64MemoryPageMapArenaBytes     = linuxX64MemoryPageMapNodeBytes *
		linuxX64MemoryPageMapNodeCount
	linuxX64MemoryPageMapMaxExtentPages = 1 << 20
)

func emitAllocateEnsurePageMapArenaLocked(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootPageMapArenaOffset)
	e.TestRaxRax()
	readyAt := e.JnzRel32()
	e.XorEaxEax()
	e.MovRdiRax()
	e.Emit(0xbe)
	emitWorkerUint32(e, linuxX64MemoryPageMapArenaBytes)
	e.MovEdxImm32(3) // PROT_READ | PROT_WRITE
	e.MovR10dImm32(0x22)
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff)
	e.Emit(0x45, 0x31, 0xc9)
	e.MovEaxImm32(linuxSysMmap)
	e.Syscall()
	e.SparseMetadataNoHugePagesV10c()
	e.TestRaxRax()
	mappedAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(allocateLocalErrno)
	emitAllocateLockedOSError(e)
	patchMemoryRuntimeJump(e, mappedAt, len(e.Buf))
	e.MovMem64RbpDispRax(allocateLocalPageMapArena)
	e.MovRdxRax()
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovMem64RdiDispRdx(linuxX64MemoryRootPageMapArenaOffset)
	e.MovEaxImm32(1)
	e.MovMem64RdiDispRax(linuxX64MemoryRootPageMapNodeCountOffset)
	installedAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, readyAt, len(e.Buf))
	e.MovMem64RbpDispRax(allocateLocalPageMapArena)
	patchMemoryRuntimeJump(e, installedAt, len(e.Buf))
}

func emitAllocateEnsurePageMapPathsLocked(e *x64.Emitter) {
	emitAllocatePreparePageRange(e)
	loopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(allocateLocalPageCurrent)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalPageEnd)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	doneAt := e.JaeRel32()
	emitAllocateEnsurePageMapLeafLocked(e)
	e.MovRaxFromRbpDisp(allocateLocalPageCurrent)
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(allocateLocalPageCurrent)
	loopJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, loopJumpAt, loopAt)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

func emitAllocateValidatePageMapLeavesLocked(e *x64.Emitter) {
	emitAllocatePreparePageRange(e)
	loopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(allocateLocalPageCurrent)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalPageEnd)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	doneAt := e.JaeRel32()
	emitAllocateLookupPageMapLeafLocked(e)
	e.MovRaxFromRbpDisp(allocateLocalPageLeaf)
	e.MovRdiRax()
	e.MovRdxFromRdiDisp(0)
	e.Emit(0x48, 0x85, 0xd2) // test rdx, rdx
	emptyAt := e.JzRel32()
	emitAllocateValidateFreeTombstoneLocked(e)
	patchMemoryRuntimeJump(e, emptyAt, len(e.Buf))
	e.MovRaxFromRbpDisp(allocateLocalPageCurrent)
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(allocateLocalPageCurrent)
	loopJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, loopJumpAt, loopAt)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

func emitAllocatePublishPageMapLocked(e *x64.Emitter) {
	emitAllocatePreparePageRange(e)
	loopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(allocateLocalPageCurrent)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalPageEnd)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	doneAt := e.JaeRel32()
	emitAllocateLookupPageMapLeafLocked(e)
	e.MovRaxFromRbpDisp(allocateLocalPageLeaf)
	e.MovRdiRax()
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalMetadataSlot)
	e.MovMem64RdiDispRdx(0)
	e.MovRaxFromRbpDisp(allocateLocalPageCurrent)
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(allocateLocalPageCurrent)
	loopJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, loopJumpAt, loopAt)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

// An evicted direct row can be remapped at a different virtual address. Another
// allocation can meanwhile occupy some of its old pages. Validate every old
// leaf before removing only tombstones that still belong to the evicted row.
func emitAllocateValidateEvictedPageMapLocked(e *x64.Emitter) {
	emitAllocatePreparePageRangeFromBase(e, allocateLocalSpanReusePayload)
	loopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(allocateLocalPageCurrent)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalPageEnd)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	doneAt := e.JaeRel32()
	emitAllocateLookupPageMapLeafLocked(e)
	e.MovRaxFromRbpDisp(allocateLocalPageLeaf)
	e.MovRdiRax()
	e.MovRdxFromRdiDisp(0)
	e.TestRdxRdx()
	clearedAt := e.JzRel32()
	e.MovRaxFromRbpDisp(allocateLocalMetadataSlot)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	selfAt := e.JzRel32()
	emitAllocateValidatePageMapMetadataPointerLocked(e)
	emitAllocateValidateForeignOldPageOwnerLocked(e)
	patchMemoryRuntimeJump(e, clearedAt, len(e.Buf))
	patchMemoryRuntimeJump(e, selfAt, len(e.Buf))
	e.MovRaxFromRbpDisp(allocateLocalPageCurrent)
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(allocateLocalPageCurrent)
	loopJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, loopJumpAt, loopAt)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

// A foreign row may own a live mapping or a free/evicted tombstone. Its entry
// is valid only if its issued metadata still describes this exact page.
func emitAllocateValidateForeignOldPageOwnerLocked(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalPageLeaf)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x25)
	emitWorkerUint32(e, int(linuxX64MemoryMetadataKindMask))
	e.TestEaxEax()
	directAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemoryMetadataKindSpan))
	spanAt := e.JzRel32()
	emitAllocateRollbackPayloadLocked(
		e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted,
	)
	patchMemoryRuntimeJump(e, directAt, len(e.Buf))
	e.MovEaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x25)
	emitWorkerUint32(e, int(linuxX64MemoryMetadataStateMask))
	e.CmpEaxImm32(int32(linuxX64MemoryDirectStateEvicted))
	directStateAt := emitAllocateJbeRel32(e)
	emitAllocateRollbackPayloadLocked(
		e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted,
	)
	patchMemoryRuntimeJump(e, directStateAt, len(e.Buf))
	e.MovRdxFromRdiDisp(linuxX64MemoryDirectUsableBytesOffset)
	sizeReadyAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, spanAt, len(e.Buf))
	e.MovEaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x25)
	emitWorkerUint32(e, int(linuxX64MemoryMetadataStateMask))
	e.TestEaxEax()
	spanNonzeroAt := e.JnzRel32()
	emitAllocateRollbackPayloadLocked(
		e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted,
	)
	patchMemoryRuntimeJump(e, spanNonzeroAt, len(e.Buf))
	e.CmpEaxImm32(int32(linuxX64MemorySpanStateEvicted))
	spanStateAt := emitAllocateJbeRel32(e)
	emitAllocateRollbackPayloadLocked(
		e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted,
	)
	patchMemoryRuntimeJump(e, spanStateAt, len(e.Buf))
	e.MovRdxFromRdiDisp(linuxX64MemoryDirectMappingBytesOffset)
	patchMemoryRuntimeJump(e, sizeReadyAt, len(e.Buf))
	e.MovRaxFromRbpDisp(allocateLocalPageCurrent)
	e.ShlRaxImm8(linuxX64MemoryPageShift)
	e.MovRcxRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectPayloadOffset)
	e.Emit(0x48, 0x29, 0xc1) // sub rcx, rax
	e.Emit(0x48, 0x39, 0xd1) // cmp rcx, rdx
	inExtentAt := emitWorkerJbRel32(e)
	emitAllocateRollbackPayloadLocked(
		e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted,
	)
	patchMemoryRuntimeJump(e, inExtentAt, len(e.Buf))
}

func emitAllocateClearEvictedPageMapLocked(e *x64.Emitter) {
	emitAllocatePreparePageRangeFromBase(e, allocateLocalSpanReusePayload)
	loopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(allocateLocalPageCurrent)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalPageEnd)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	doneAt := e.JaeRel32()
	emitAllocateLookupPageMapLeafLocked(e)
	e.MovRaxFromRbpDisp(allocateLocalPageLeaf)
	e.MovRdiRax()
	e.MovRdxFromRdiDisp(0)
	e.MovRaxFromRbpDisp(allocateLocalMetadataSlot)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	foreignAt := e.JnzRel32()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(0)
	patchMemoryRuntimeJump(e, foreignAt, len(e.Buf))
	e.MovRaxFromRbpDisp(allocateLocalPageCurrent)
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(allocateLocalPageCurrent)
	loopJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, loopJumpAt, loopAt)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

func emitAllocatePreparePageRange(e *x64.Emitter) {
	emitAllocatePreparePageRangeFromBase(e, allocateLocalPayload)
}

func emitAllocatePreparePageRangeFromBase(e *x64.Emitter, baseLocal int32) {
	e.MovRaxFromRbpDisp(baseLocal)
	e.Emit(0x48, 0xc1, 0xe8, byte(linuxX64MemoryPageShift))
	e.MovMem64RbpDispRax(allocateLocalPageCurrent)
	e.MovRaxFromRbpDisp(baseLocal)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalUsable)
	e.AddRaxRdx()
	e.AddRaxImm32((1 << linuxX64MemoryPageShift) - 1)
	e.Emit(0x48, 0xc1, 0xe8, byte(linuxX64MemoryPageShift))
	e.MovMem64RbpDispRax(allocateLocalPageEnd)
}

func emitAllocateEnsurePageMapLeafLocked(e *x64.Emitter) {
	emitAllocatePageMapEntryAddress(e, 24, allocateLocalPageMapArena)
	e.MovRaxFromRbpDisp(allocateLocalPageLeaf)
	e.MovRdiRax()
	e.MovRdxFromRdiDisp(0)
	e.Emit(0x48, 0x85, 0xd2)
	levelTwoAt := e.JnzRel32()
	emitAllocateNewPageMapNodeLocked(e)
	e.MovRaxFromRbpDisp(allocateLocalPageLeaf)
	e.MovRdiRax()
	e.MovMem64RdiDispRdx(0)
	patchMemoryRuntimeJump(e, levelTwoAt, len(e.Buf))
	emitAllocatePageMapEntryAddressFromNode(e, 12)
	e.MovRaxFromRbpDisp(allocateLocalPageLeaf)
	e.MovRdiRax()
	e.MovRdxFromRdiDisp(0)
	e.Emit(0x48, 0x85, 0xd2)
	levelThreeAt := e.JnzRel32()
	emitAllocateNewPageMapNodeLocked(e)
	e.MovRaxFromRbpDisp(allocateLocalPageLeaf)
	e.MovRdiRax()
	e.MovMem64RdiDispRdx(0)
	patchMemoryRuntimeJump(e, levelThreeAt, len(e.Buf))
	emitAllocatePageMapLeafAddressFromNode(e)
}

func emitAllocateLookupPageMapLeafLocked(e *x64.Emitter) {
	emitAllocatePageMapEntryAddress(e, 24, allocateLocalPageMapArena)
	e.MovRaxFromRbpDisp(allocateLocalPageLeaf)
	e.MovRdiRax()
	e.MovRdxFromRdiDisp(0)
	emitAllocatePageMapEntryAddressFromNode(e, 12)
	e.MovRaxFromRbpDisp(allocateLocalPageLeaf)
	e.MovRdiRax()
	e.MovRdxFromRdiDisp(0)
	emitAllocatePageMapLeafAddressFromNode(e)
}

func emitAllocatePageMapEntryAddress(
	e *x64.Emitter,
	shift byte,
	baseLocal int32,
) {
	e.MovRaxFromRbpDisp(allocateLocalPageCurrent)
	e.Emit(0x48, 0xc1, 0xe8, shift)
	e.Emit(0x48, 0x25, 0xff, 0x0f, 0, 0)
	e.ShlRaxImm8(3)
	emitWorkerMovRdxFromRbpDisp(e, baseLocal)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(allocateLocalPageLeaf)
}

func emitAllocatePageMapEntryAddressFromNode(e *x64.Emitter, shift byte) {
	e.MovMem64RbpDispRdx(allocateLocalPageNode)
	emitAllocatePageMapEntryAddress(e, shift, allocateLocalPageNode)
}

func emitAllocatePageMapLeafAddressFromNode(e *x64.Emitter) {
	e.MovMem64RbpDispRdx(allocateLocalPageNode)
	emitAllocatePageMapEntryAddress(e, 0, allocateLocalPageNode)
}

func emitAllocateNewPageMapNodeLocked(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootPageMapNodeCountOffset)
	e.CmpRaxImm32(linuxX64MemoryPageMapNodeCount)
	capacityAt := emitWorkerJbRel32(e)
	emitAllocateRollbackPayloadLocked(
		e,
		runtimeabi.MemoryRuntimeV2StatusResourceExhausted,
	)
	patchMemoryRuntimeJump(e, capacityAt, len(e.Buf))
	e.Emit(0x48, 0x89, 0xc1) // mov rcx, rax
	e.Emit(0x48, 0xc1, 0xe1, byte(linuxX64MemoryPageMapNodeShift))
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalPageMapArena)
	e.Emit(0x48, 0x01, 0xca) // add rdx, rcx
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(linuxX64MemoryRootPageMapNodeCountOffset)
}

func emitAllocateValidateFreeTombstoneLocked(e *x64.Emitter) {
	emitAllocateValidatePageMapMetadataPointerLocked(e)
	e.MovRaxFromRbpDisp(allocateLocalPageLeaf)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryDirectStateFree))
	freeAt := e.JzRel32()
	e.CmpEaxImm32(
		int32(linuxX64MemoryMetadataKindSpan | linuxX64MemorySpanStateEvicted),
	)
	spanEvictedAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemoryDirectStateEvicted))
	directEvictedAt := e.JzRel32()
	emitAllocateRollbackPayloadLocked(
		e,
		runtimeabi.MemoryRuntimeV2StatusResourceExhausted,
	)
	patchMemoryRuntimeJump(e, freeAt, len(e.Buf))
	patchMemoryRuntimeJump(e, spanEvictedAt, len(e.Buf))
	patchMemoryRuntimeJump(e, directEvictedAt, len(e.Buf))
}

// Check a leaf pointer before dereferencing it. Both direct and span records
// occupy issued slots in the shared metadata arena.
func emitAllocateValidatePageMapMetadataPointerLocked(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalPageLeaf)
	e.MovRdiRax()
	e.MovRdxFromRdiDisp(0)
	e.MovRaxRdx()
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalMetadataArena)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	inRangeStartAt := e.JaeRel32()
	emitAllocateRollbackPayloadLocked(
		e,
		runtimeabi.MemoryRuntimeV2StatusResourceExhausted,
	)
	patchMemoryRuntimeJump(e, inRangeStartAt, len(e.Buf))
	e.Emit(0x48, 0x29, 0xd0) // sub rax, rdx
	e.Emit(0x48, 0xf7, 0xc0, 0x3f, 0, 0, 0)
	alignedAt := e.JzRel32()
	emitAllocateRollbackPayloadLocked(
		e,
		runtimeabi.MemoryRuntimeV2StatusResourceExhausted,
	)
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	e.Emit(0x48, 0x89, 0xc1) // mov rcx, rax
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootDirectIssuedOffset)
	e.Emit(0x48, 0xc1, 0xe2, byte(linuxX64MemoryDirectMetadataSlotShift))
	e.Emit(0x48, 0x39, 0xd1) // cmp rcx, rdx
	inRangeEndAt := emitWorkerJbRel32(e)
	emitAllocateRollbackPayloadLocked(
		e,
		runtimeabi.MemoryRuntimeV2StatusResourceExhausted,
	)
	patchMemoryRuntimeJump(e, inRangeEndAt, len(e.Buf))
}

func emitAllocateRollbackPayloadLocked(
	e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	e.MovRaxFromRbpDisp(allocateLocalPayload)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(allocateLocalUsable)
	e.MovRsiRax()
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	emitAllocateLockedReturn(e, status)
}
