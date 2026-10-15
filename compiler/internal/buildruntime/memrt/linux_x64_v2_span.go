package memrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	linuxX64MemorySpanStateActive uint32 = iota + 1
	linuxX64MemorySpanStateDecommitted
	linuxX64MemorySpanStateEvicted
)

func buildLinuxX64SpanCandidateObject() (*tobj.Object, error) {
	obj, err := buildLinuxX64DomainCandidateObject()
	if err != nil {
		return nil, err
	}
	obj, err = addLinuxX64AllocationCandidate(obj, true, false)
	if err != nil {
		return nil, err
	}
	return addLinuxX64DropCandidate(obj, true, false)
}

func emitAllocateSpanV2(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	remoteEnabled bool,
) {
	emitAllocateSelectSpanClass(e)
	emitAllocateReadCurrentWorker(e)
	emitWorkerAcquireRegistryLock(e, allocateLocalRoot)
	emitWorkerRequireActiveLifecycle(e, allocateLocalRoot, true, false, nil)
	emitAllocateValidateCurrentWorkerLocked(e)
	emitAllocateValidateWorkerProcessDomainLocked(e)
	emitAllocateValidateRequestedDomainAuthorityLocked(e)
	emitAllocatePreflightCurrentChildDomainLocked(e, allocateLocalSpanBlockSize)
	emitAllocateEnsurePageMapArenaLocked(e)
	emitAllocateEnsureMetadataArenaLocked(e)
	emitAllocateEnsureSpanBlockArenaLocked(e)
	if remoteEnabled {
		emitAllocateEnsureRemoteArenaLocked(e)
		emitAllocateDrainRemoteLocked(e, relocs, allocateLocalWorkerTLS)
	}
	emitAllocateTryReuseSpanLocked(e, remoteEnabled)
	emitAllocatePrepareIdentityLocked(e)
	emitAllocatePrepareSpanSlotLocked(e)
	emitAllocateMapPayloadLocked(e)
	emitAllocateEnsurePageMapPathsLocked(e)
	emitAllocateValidatePageMapLeavesLocked(e)
	emitAllocateCommitSpanLocked(e, remoteEnabled)
}

func emitAllocateTryReuseSpanLocked(e *x64.Emitter, cacheEnabled bool) {
	e.MovRaxFromRbpDisp(allocateLocalMetadataArena)
	e.MovMem64RbpDispRax(allocateLocalSpanMetadataCursor)
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDirectIssuedOffset)
	e.ShlRaxImm8(linuxX64MemoryDirectMetadataSlotShift)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalMetadataArena)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(allocateLocalSpanMetadataEnd)

	metadataLoopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalSpanMetadataEnd)
	e.Emit(0x48, 0x39, 0xd0)
	doneAt := e.JaeRel32()
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x25)
	emitWorkerUint32(e, int(linuxX64MemoryMetadataKindMask))
	e.CmpEaxImm32(int32(linuxX64MemoryMetadataKindSpan))
	nextMetadataAt := e.JnzRel32()
	e.MovEaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x25)
	emitWorkerUint32(e, int(linuxX64MemoryMetadataStateMask))
	e.MovMem64RbpDispRax(allocateLocalSpanReuseState)
	e.CmpEaxImm32(int32(linuxX64MemorySpanStateActive))
	activeAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemorySpanStateDecommitted))
	decommittedAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemorySpanStateEvicted))
	nextStateAt := e.JnzRel32()
	stateReadyAt := len(e.Buf)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
	patchMemoryRuntimeJump(e, decommittedAt, stateReadyAt)
	// Ownership is proved by the row's owner_route_handle. The remote arena
	// holds 64-byte routes indexed by route handle, not one owner word per
	// metadata slot, so there is no per-slot owner row to read here.
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectOwnerRouteHandleOffset)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalOwnerRouteHandle)
	e.Emit(0x48, 0x39, 0xd0)
	nextWorkerAt := e.JnzRel32()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectDomainOffset)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalDomain)
	e.Emit(0x48, 0x39, 0xd0)
	nextDomainAt := e.JnzRel32()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectRequestedBytesOffset)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalSpanBlockSize)
	e.Emit(0x48, 0x39, 0xd0)
	nextClassAt := e.JnzRel32()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectTokenOffset)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalSpanBlockArena)
	e.Emit(0x48, 0x39, 0xd0)
	nextTableStartAt := emitWorkerJbRel32(e)
	e.Emit(0x48, 0x89, 0xc1)
	e.Emit(0x48, 0x29, 0xd1)
	e.Emit(0x48, 0xf7, 0xc1, 0xff, 0x7f, 0, 0)
	nextTableAlignedAt := e.JnzRel32()
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootSpanIssuedOffset)
	e.Emit(0x48, 0xc1, 0xe2, byte(linuxX64MemorySpanBlockSlotShift))
	e.Emit(0x48, 0x39, 0xd1)
	nextTableEndAt := e.JaeRel32()
	e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectUsableBytesOffset)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalSpanBlockCount)
	e.Emit(0x48, 0x39, 0xd0)
	nextCountAt := e.JnzRel32()
	e.MovRaxFromRbpDisp(allocateLocalSpanReuseState)
	e.CmpEaxImm32(int32(linuxX64MemorySpanStateEvicted))
	notEvictedAt := e.JnzRel32()
	emitAllocateRemapEvictedSpanLocked(e)
	patchMemoryRuntimeJump(e, notEvictedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectTokenOffset)
	e.MovMem64RbpDispRax(allocateLocalSpanBlockCursor)
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectUsableBytesOffset)
	e.ShlRaxImm8(linuxX64MemorySpanBlockRecordShift)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalSpanBlockCursor)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(allocateLocalSpanBlockEnd)
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectPayloadOffset)
	e.MovMem64RbpDispRax(allocateLocalSpanReusePayload)

	blockLoopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(allocateLocalSpanBlockCursor)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalSpanBlockEnd)
	e.Emit(0x48, 0x39, 0xd0)
	blocksDoneAt := e.JaeRel32()
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.MovEdxEax()
	e.Emit(0x81, 0xe2)
	emitWorkerUint32(e, int(linuxX64MemoryMetadataStateMask))
	e.TestEdxEdx()
	freeAt := e.JzRel32()

	e.MovRaxFromRbpDisp(allocateLocalSpanBlockCursor)
	e.AddRaxImm32(linuxX64MemorySpanBlockRecordBytes)
	e.MovMem64RbpDispRax(allocateLocalSpanBlockCursor)
	e.MovRaxFromRbpDisp(allocateLocalSpanReusePayload)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalSpanStride)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(allocateLocalSpanReusePayload)
	blockLoopJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, blockLoopJumpAt, blockLoopAt)

	patchMemoryRuntimeJump(e, freeAt, len(e.Buf))
	e.MovRaxFromRdiDisp(0)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.CmpEaxImm32(-1)
	retiredAt := e.JzRel32()
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(allocateLocalToken) // temporary generation
	emitAllocateRecommitSpanIfNeededLocked(e, cacheEnabled)
	emitAllocateCommitReusedSpanLocked(e)

	patchMemoryRuntimeJump(e, retiredAt, len(e.Buf))
	// A retired generation is permanently unavailable; continue the scan.
	e.MovRaxFromRbpDisp(allocateLocalSpanBlockCursor)
	e.AddRaxImm32(linuxX64MemorySpanBlockRecordBytes)
	e.MovMem64RbpDispRax(allocateLocalSpanBlockCursor)
	e.MovRaxFromRbpDisp(allocateLocalSpanReusePayload)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalSpanStride)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(allocateLocalSpanReusePayload)
	retiredLoopAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retiredLoopAt, blockLoopAt)

	metadataNextTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, blocksDoneAt, metadataNextTarget)
	patchMemoryRuntimeJump(e, nextMetadataAt, metadataNextTarget)
	patchMemoryRuntimeJump(e, nextStateAt, metadataNextTarget)
	patchMemoryRuntimeJump(e, nextWorkerAt, metadataNextTarget)
	patchMemoryRuntimeJump(e, nextDomainAt, metadataNextTarget)
	patchMemoryRuntimeJump(e, nextClassAt, metadataNextTarget)
	patchMemoryRuntimeJump(e, nextTableStartAt, metadataNextTarget)
	patchMemoryRuntimeJump(e, nextTableAlignedAt, metadataNextTarget)
	patchMemoryRuntimeJump(e, nextTableEndAt, metadataNextTarget)
	patchMemoryRuntimeJump(e, nextCountAt, metadataNextTarget)
	e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
	e.AddRaxImm32(linuxX64MemoryDirectMetadataSlotBytes)
	e.MovMem64RbpDispRax(allocateLocalSpanMetadataCursor)
	metadataLoopJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, metadataLoopJumpAt, metadataLoopAt)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

func emitAllocateRecommitSpanIfNeededLocked(
	e *x64.Emitter,
	cacheEnabled bool,
) {
	e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x25)
	emitWorkerUint32(e, int(linuxX64MemoryMetadataStateMask))
	e.CmpEaxImm32(int32(linuxX64MemorySpanStateDecommitted))
	activeAt := e.JnzRel32()
	if cacheEnabled {
		emitAllocateSelectCurrentCacheShard(e)
		emitAllocatePrepareSpanCacheRemovalLocked(e)
		e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
		e.MovRdiRax()
	}
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectPayloadOffset)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
	e.Emit(0x48, 0x8b, 0x70, byte(linuxX64MemoryDirectMappingBytesOffset))
	e.MovEdxImm32(3)
	e.MovEaxImm32(linuxSysMprotect)
	e.Syscall()
	e.TestRaxRax()
	committedAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(allocateLocalErrno)
	emitAllocateLockedOSError(e)
	patchMemoryRuntimeJump(e, committedAt, len(e.Buf))
	if cacheEnabled {
		emitAllocateCommitSpanCacheRemovalLocked(e)
	}
	e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x0d)
	emitWorkerUint32(
		e,
		int(linuxX64MemoryMetadataKindSpan|linuxX64MemorySpanStateActive),
	)
	e.MovMem64RdiDispRax(linuxX64MemoryDirectControlOffset)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
}

func emitAllocateCommitReusedSpanLocked(e *x64.Emitter) {
	// A live neighbor keeps the span committed, so reuse cannot rely on the
	// kernel to erase the previous owner's bytes. Clear the full usable block
	// before publishing its new generation, domain, or allocation record.
	e.MovRaxFromRbpDisp(allocateLocalSpanReusePayload)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(allocateLocalSpanBlockSize)
	e.MovRcxRax()
	e.XorEaxEax()
	e.Emit(0xfc, 0xf3, 0xaa) // cld; rep stosb

	// temporary token local currently contains the new 32-bit generation
	e.MovRaxFromRbpDisp(allocateLocalToken)
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x83, 0xc8, byte(linuxX64MemoryDirectStateLive))
	e.MovRdxRax()
	e.MovRaxFromRbpDisp(allocateLocalSpanBlockCursor)
	e.MovRdiRax()
	e.MovMem64RdiDispRdx(0)
	e.AddRdiImm32(linuxX64MemorySpanRequestedTableOffset)
	e.MovRaxFromRbpDisp(allocateLocalRequested)
	e.MovMem64RdiDispRax(0)
	e.MovRaxFromRbpDisp(allocateLocalSpanBlockCursor)
	e.AddRaxImm32(linuxX64MemorySpanDomainTableOffset)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(allocateLocalDomain)
	e.MovMem64RdiDispRax(0)
	// The foreign-drain and remote-lease lanes reconstruct the drop context
	// from the block record alone, so the owning authority is stored next to
	// the owning domain.
	e.MovRaxFromRbpDisp(allocateLocalSpanBlockCursor)
	e.AddRaxImm32(linuxX64MemorySpanAuthorityTableOffset)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(allocateLocalAuthority)
	e.MovMem64RdiDispRax(0)

	e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.ShlRaxImm8(32)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalToken)
	e.Emit(0x48, 0x09, 0xd0)
	e.MovMem64RbpDispRax(allocateLocalToken)

	emitAllocateCreditOwnerLiveLocked(e, allocateLocalRequested)
	emitAllocateCreditCurrentChildDomainLocked(e, allocateLocalSpanBlockSize)
	e.MovRaxFromRbpDisp(allocateLocalSpanReuseState)
	e.CmpEaxImm32(int32(linuxX64MemorySpanStateDecommitted))
	decommittedAt := e.JzRel32()
	emitTelemetrySpanAllocationCommitted(e, false, false, true, false)
	telemetryDoneAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, decommittedAt, len(e.Buf))
	emitTelemetrySpanAllocationCommitted(e, false, true, true, true)
	patchMemoryRuntimeJump(e, telemetryDoneAt, len(e.Buf))
	e.MovRaxFromRbpDisp(allocateLocalOutput)
	e.MovRdiRax()
	for _, field := range []struct {
		offset int32
		local  int32
	}{
		{runtimeabi.MemoryAllocationRecordV2PayloadOffset, allocateLocalSpanReusePayload},
		{runtimeabi.MemoryAllocationRecordV2TokenOffset, allocateLocalToken},
		{runtimeabi.MemoryAllocationRecordV2UsableBytesOffset, allocateLocalSpanBlockSize},
		{runtimeabi.MemoryAllocationRecordV2DomainOffset, allocateLocalDomain},
		{runtimeabi.MemoryAllocationRecordV2AuthorityOffset, allocateLocalAuthority},
	} {
		e.MovRaxFromRbpDisp(field.local)
		e.MovMem64RdiDispRax(field.offset)
	}
	emitWorkerReleaseRegistryLock(e, allocateLocalRoot)
	emitAllocateReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)
}

func emitAllocateSelectSpanClass(e *x64.Emitter) {
	requested := runtimeabi.WorkerSpanHeapV2SizeClasses()
	selectedJumps := make([]int, 0, len(requested))
	for classIndex, sizeClass := range requested {
		e.MovRaxFromRbpDisp(allocateLocalRequested)
		e.CmpRaxImm32(int32(sizeClass))
		nextAt := emitAllocateJaRel32(e)
		e.MovEaxImm32(uint32(sizeClass))
		e.MovMem64RbpDispRax(allocateLocalSpanBlockSize)
		e.MovEaxImm32(uint32(classIndex))
		e.MovMem64RbpDispRax(allocateLocalSpanClassIndex)
		stride := (sizeClass + runtimeabi.WorkerSpanHeapV2Alignment - 1) &
			^(runtimeabi.WorkerSpanHeapV2Alignment - 1)
		e.MovEaxImm32(uint32(stride))
		e.MovMem64RbpDispRax(allocateLocalSpanStride)
		spanBytes := runtimeabi.WorkerSpanHeapV2SmallSpanBytes
		if sizeClass > runtimeabi.WorkerSpanHeapV2SmallMaxBytes {
			spanBytes = runtimeabi.WorkerSpanHeapV2MediumSpanBytes
		}
		e.MovEaxImm32(uint32(spanBytes))
		e.MovMem64RbpDispRax(allocateLocalSpanBytes)
		e.MovMem64RbpDispRax(allocateLocalUsable)
		e.MovEaxImm32(uint32(spanBytes / stride))
		e.MovMem64RbpDispRax(allocateLocalSpanBlockCount)
		selectedJumps = append(selectedJumps, e.JmpRel32())
		patchMemoryRuntimeJump(e, nextAt, len(e.Buf))
	}
	// The caller has already bounded the request by the last frozen class.
	emitAllocateReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	selectedAt := len(e.Buf)
	for _, jump := range selectedJumps {
		patchMemoryRuntimeJump(e, jump, selectedAt)
	}
}

func emitAllocateEnsureSpanBlockArenaLocked(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootSpanBlockArenaOffset)
	e.TestRaxRax()
	readyAt := e.JnzRel32()
	e.XorEaxEax()
	e.MovRdiRax()
	e.Emit(0xbe)
	emitWorkerUint32(e, linuxX64MemorySpanBlockArenaBytes)
	e.MovEdxImm32(3)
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
	e.MovMem64RbpDispRax(allocateLocalSpanBlockArena)
	e.MovRdxRax()
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovMem64RdiDispRdx(linuxX64MemoryRootSpanBlockArenaOffset)
	installedAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, readyAt, len(e.Buf))
	e.MovMem64RbpDispRax(allocateLocalSpanBlockArena)
	patchMemoryRuntimeJump(e, installedAt, len(e.Buf))
}

func emitAllocatePrepareSpanSlotLocked(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootSpanIssuedOffset)
	e.CmpRaxImm32(linuxX64MemorySpanCount)
	capacityAt := emitWorkerJbRel32(e)
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, capacityAt, len(e.Buf))
	e.ShlRaxImm8(linuxX64MemorySpanBlockSlotShift)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalSpanBlockArena)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(allocateLocalSpanBlockSlot)
}

func emitAllocateCommitSpanLocked(e *x64.Emitter, remoteEnabled bool) {
	// First allocation in a fresh span always uses block zero, generation one.
	e.MovRaxFromRbpDisp(allocateLocalSpanBlockSlot)
	e.MovRdiRax()
	e.MovEaxImm32(1)
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x83, 0xc8, byte(linuxX64MemoryDirectStateLive))
	e.MovMem64RdiDispRax(0)
	e.AddRdiImm32(linuxX64MemorySpanRequestedTableOffset)
	e.MovRaxFromRbpDisp(allocateLocalRequested)
	e.MovMem64RdiDispRax(0)
	e.MovRaxFromRbpDisp(allocateLocalSpanBlockSlot)
	e.AddRaxImm32(linuxX64MemorySpanDomainTableOffset)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(allocateLocalDomain)
	e.MovMem64RdiDispRax(0)
	e.MovRaxFromRbpDisp(allocateLocalSpanBlockSlot)
	e.AddRaxImm32(linuxX64MemorySpanAuthorityTableOffset)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(allocateLocalAuthority)
	e.MovMem64RdiDispRax(0)

	e.MovRaxFromRbpDisp(allocateLocalEpoch)
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x83, 0xc8, 1)
	e.MovMem64RbpDispRax(allocateLocalToken)

	e.MovRaxFromRbpDisp(allocateLocalMetadataSlot)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(allocateLocalEpoch)
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x0d)
	emitWorkerUint32(
		e,
		int(linuxX64MemoryMetadataKindSpan|linuxX64MemorySpanStateActive),
	)
	e.MovMem64RdiDispRax(linuxX64MemoryDirectControlOffset)
	for _, field := range []struct {
		offset int32
		local  int32
	}{
		{linuxX64MemoryDirectTokenOffset, allocateLocalSpanBlockSlot},
		{linuxX64MemoryDirectPayloadOffset, allocateLocalPayload},
		{linuxX64MemoryDirectMappingBytesOffset, allocateLocalSpanBytes},
		{linuxX64MemoryDirectRequestedBytesOffset, allocateLocalSpanBlockSize},
		{linuxX64MemoryDirectUsableBytesOffset, allocateLocalSpanBlockCount},
		{linuxX64MemoryDirectDomainOffset, allocateLocalDomain},
		{linuxX64MemoryDirectOwnerRouteHandleOffset, allocateLocalOwnerRouteHandle},
	} {
		e.MovRaxFromRbpDisp(field.local)
		e.MovMem64RdiDispRax(field.offset)
	}
	emitAllocatePublishPageMapLocked(e)
	// No per-allocation route publication: MemrtRemoteRouteV1 is 64 bytes and
	// is published once per worker by emitWorkerEnsureRemoteRoute. The row
	// above already stored this worker's owner_route_handle at word seven.

	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRbpDisp(allocateLocalEpoch)
	e.MovMem64RdiDispRax(linuxX64MemoryRootDirectEpochOffset)
	emitAllocateIncrementRootQword(e, linuxX64MemoryRootDirectIssuedOffset)
	emitAllocateIncrementRootQword(e, linuxX64MemoryRootSpanIssuedOffset)
	emitAllocateCreditOwnerLiveLocked(e, allocateLocalRequested)
	emitAllocateCreditCurrentChildDomainLocked(e, allocateLocalSpanBlockSize)
	emitTelemetrySpanAllocationCommitted(e, true, true, false, false)

	e.MovRaxFromRbpDisp(allocateLocalOutput)
	e.MovRdiRax()
	for _, field := range []struct {
		offset int32
		local  int32
	}{
		{runtimeabi.MemoryAllocationRecordV2PayloadOffset, allocateLocalPayload},
		{runtimeabi.MemoryAllocationRecordV2TokenOffset, allocateLocalToken},
		{runtimeabi.MemoryAllocationRecordV2UsableBytesOffset, allocateLocalSpanBlockSize},
		{runtimeabi.MemoryAllocationRecordV2DomainOffset, allocateLocalDomain},
		{runtimeabi.MemoryAllocationRecordV2AuthorityOffset, allocateLocalAuthority},
	} {
		e.MovRaxFromRbpDisp(field.local)
		e.MovMem64RdiDispRax(field.offset)
	}
	emitWorkerReleaseRegistryLock(e, allocateLocalRoot)
	emitAllocateReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)
}
