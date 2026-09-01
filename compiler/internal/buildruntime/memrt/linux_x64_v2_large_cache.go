package memrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	linuxX64MemoryLargeCacheCountOffset = 832
	linuxX64MemoryLargeCacheBytesOffset = 840
	linuxX64MemoryLargeCacheMaxCount    = 16
	linuxX64MemoryLargeCacheMaxBytes    = 32 * 1024 * 1024
)

func emitDropFinishCachedDirect(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectPayloadOffset)
	e.MovMem64RbpDispRax(dropLocalPayload)
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectUsableBytesOffset)
	e.MovMem64RbpDispRax(dropLocalUsable)
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectRequestedBytesOffset)
	e.MovMem64RbpDispRax(dropLocalSpanBlockSize)
	e.MovMem64RbpDispRax(dropLocalRequested)
	emitDropSelectSpanCacheShard(ctx)

	e.MovRaxFromRbpDisp(dropLocalPayload)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(dropLocalUsable)
	e.MovRsiRax()
	e.MovEdxImm32(4)
	e.MovEaxImm32(linuxSysMadvise)
	e.Syscall()
	e.TestRaxRax()
	advisedAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(dropLocalErrno)
	emitDropReleaseDomainOperation(ctx)
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)
	emitWorkerPackedOSError(e, dropLocalErrno, false)
	patchMemoryRuntimeJump(e, advisedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalPayload)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(dropLocalUsable)
	e.MovRsiRax()
	e.XorEdxEdx()
	e.MovEaxImm32(linuxSysMprotect)
	e.Syscall()
	e.TestRaxRax()
	protectedAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(dropLocalErrno)
	emitDropReleaseDomainOperation(ctx)
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)
	emitWorkerPackedOSError(e, dropLocalErrno, false)
	patchMemoryRuntimeJump(e, protectedAt, len(e.Buf))

	e.MovRaxFromRbpDisp(dropLocalUsable)
	e.CmpRaxImm32(linuxX64MemoryLargeCacheMaxBytes)
	evictPatches := []int{emitAllocateJaRel32(e)}
	e.MovRaxFromRbpDisp(dropLocalSpanCacheShard)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryLargeCacheCountOffset)
	e.CmpRaxImm32(linuxX64MemoryLargeCacheMaxCount)
	evictPatches = append(evictPatches, e.JaeRel32())
	e.MovRaxFromRdiDisp(linuxX64MemoryLargeCacheBytesOffset)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalUsable)
	e.AddRaxRdx()
	evictPatches = append(evictPatches, e.JbRel32())
	e.CmpRaxImm32(linuxX64MemoryLargeCacheMaxBytes)
	evictPatches = append(evictPatches, emitAllocateJaRel32(e))
	e.MovMem64RbpDispRax(dropLocalSpanClassIndex)
	evictPatches = append(
		evictPatches,
		emitMemoryCacheTryAdmit(
			e,
			dropLocalRoot,
			dropLocalUsable,
			dropLocalCacheBytesNew,
			dropLocalCacheMappingsNew,
			func() { emitDropFatal(ctx, "MEMRT2008") },
		)...,
	)

	e.MovRaxFromRbpDisp(dropLocalSpanCacheShard)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(dropLocalSpanClassIndex)
	e.MovMem64RdiDispRax(linuxX64MemoryLargeCacheBytesOffset)
	e.MovRaxFromRdiDisp(linuxX64MemoryLargeCacheCountOffset)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(linuxX64MemoryLargeCacheCountOffset)
	emitDropPublishDirectState(ctx, linuxX64MemoryDirectStateDecommitted)
	emitTelemetryDirectDropComplete(e, true)
	emitDropDebitCurrentDomain(ctx, false)
	finishedAt := e.JmpRel32()

	evictAt := len(e.Buf)
	for _, at := range evictPatches {
		patchMemoryRuntimeJump(e, at, evictAt)
	}
	emitMemoryCacheRecordRejection(e, dropLocalRoot)
	e.MovRaxFromRbpDisp(dropLocalPayload)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(dropLocalUsable)
	e.MovRsiRax()
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	unmappedAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(dropLocalErrno)
	emitDropReleaseDomainOperation(ctx)
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)
	emitWorkerPackedOSError(e, dropLocalErrno, false)
	patchMemoryRuntimeJump(e, unmappedAt, len(e.Buf))
	emitMemoryCacheRecordEviction(e, dropLocalRoot)
	emitDropPublishDirectState(ctx, linuxX64MemoryDirectStateEvicted)
	emitTelemetryDirectDropComplete(e, false)
	emitDropDebitCurrentDomain(ctx, false)
	patchMemoryRuntimeJump(e, finishedAt, len(e.Buf))
	emitDropDecrementLiveAndReturn(ctx)
}

func emitDropPublishDirectState(ctx memoryRuntimeDropEmitter, state uint32) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x83, 0xc8, byte(state))
	e.MovMem64RdiDispRax(linuxX64MemoryDirectControlOffset)
}

func emitDropDecrementLiveAndReturn(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	emitDropDebitOwnerLive(ctx)
	emitDropReleaseDomainOperation(ctx)
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)
	emitDropReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)
}

func emitAllocateReclaimRemoteDirectCachedLocked(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalRemoteMapping)
	e.CmpRaxImm32(linuxX64MemoryLargeCacheMaxBytes)
	evictSizeAt := emitAllocateJaRel32(e)
	e.MovRaxFromRbpDisp(allocateLocalRemoteShard)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryLargeCacheCountOffset)
	e.CmpRaxImm32(linuxX64MemoryLargeCacheMaxCount)
	evictCountAt := e.JaeRel32()
	e.MovRaxFromRdiDisp(linuxX64MemoryLargeCacheBytesOffset)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalRemoteMapping)
	e.AddRaxRdx()
	e.CmpRaxImm32(linuxX64MemoryLargeCacheMaxBytes)
	evictBytesAt := emitAllocateJaRel32(e)
	e.MovMem64RbpDispRax(allocateLocalRemoteStride)

	e.MovRaxFromRbpDisp(allocateLocalRemoteNode)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(allocateLocalRemoteMapping)
	e.MovRsiRax()
	e.MovEdxImm32(4)
	e.MovEaxImm32(linuxSysMadvise)
	e.Syscall()
	e.TestRaxRax()
	advisedAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(allocateLocalErrno)
	emitAllocateRemoteLockedOSError(e)
	patchMemoryRuntimeJump(e, advisedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(allocateLocalRemoteNode)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(allocateLocalRemoteMapping)
	e.MovRsiRax()
	e.XorEdxEdx()
	e.MovEaxImm32(linuxSysMprotect)
	e.Syscall()
	e.TestRaxRax()
	protectedAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(allocateLocalErrno)
	emitAllocateRemoteLockedOSError(e)
	patchMemoryRuntimeJump(e, protectedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(allocateLocalRemoteShard)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(allocateLocalRemoteStride)
	e.MovMem64RdiDispRax(linuxX64MemoryLargeCacheBytesOffset)
	e.MovRaxFromRdiDisp(linuxX64MemoryLargeCacheCountOffset)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(linuxX64MemoryLargeCacheCountOffset)
	emitAllocatePublishRemoteDirectStateLocked(
		e, linuxX64MemoryDirectStateDecommitted,
	)
	emitTelemetryRemoteMappingTransition(e, false, true)
	finishedAt := e.JmpRel32()

	evictAt := len(e.Buf)
	patchMemoryRuntimeJump(e, evictSizeAt, evictAt)
	patchMemoryRuntimeJump(e, evictCountAt, evictAt)
	patchMemoryRuntimeJump(e, evictBytesAt, evictAt)
	e.MovRaxFromRbpDisp(allocateLocalRemoteNode)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(allocateLocalRemoteMapping)
	e.MovRsiRax()
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	unmappedAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(allocateLocalErrno)
	emitAllocateRemoteLockedOSError(e)
	patchMemoryRuntimeJump(e, unmappedAt, len(e.Buf))
	emitAllocatePublishRemoteDirectStateLocked(
		e, linuxX64MemoryDirectStateEvicted,
	)
	emitTelemetryRemoteMappingTransition(e, false, false)
	patchMemoryRuntimeJump(e, finishedAt, len(e.Buf))
}

func emitAllocatePublishRemoteDirectStateLocked(e *x64.Emitter, state uint32) {
	e.MovRaxFromRbpDisp(allocateLocalRemoteMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x83, 0xc8, byte(state))
	e.MovMem64RdiDispRax(linuxX64MemoryDirectControlOffset)
}

func emitAllocateTryReuseDirectLocked(e *x64.Emitter) {
	emitAllocateSelectCurrentCacheShard(e)
	e.MovRaxFromRbpDisp(allocateLocalMetadataArena)
	e.MovMem64RbpDispRax(allocateLocalSpanMetadataCursor)
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDirectIssuedOffset)
	e.ShlRaxImm8(linuxX64MemoryDirectMetadataSlotShift)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalMetadataArena)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(allocateLocalSpanMetadataEnd)

	loopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalSpanMetadataEnd)
	e.Emit(0x48, 0x39, 0xd0)
	doneAt := e.JaeRel32()
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.MovEdxEax()
	e.Emit(0x81, 0xe2)
	emitWorkerUint32(e, int(linuxX64MemoryMetadataKindMask))
	e.TestEdxEdx()
	nextKindAt := e.JnzRel32()
	e.Emit(0x25)
	emitWorkerUint32(e, int(linuxX64MemoryMetadataStateMask))
	e.MovMem64RbpDispRax(allocateLocalSpanReuseState)
	e.CmpEaxImm32(int32(linuxX64MemoryDirectStateDecommitted))
	decommittedAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemoryDirectStateEvicted))
	nextStateAt := e.JnzRel32()
	stateReadyAt := len(e.Buf)
	patchMemoryRuntimeJump(e, decommittedAt, stateReadyAt)

	emitAllocateRequireCurrentDirectOwnerLocked(e)
	nextOwnerAt := e.JnzRel32()
	e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectUsableBytesOffset)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalUsable)
	e.Emit(0x48, 0x39, 0xd0)
	nextSizeAt := e.JnzRel32()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectOwnerRouteHandleOffset)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalOwnerRouteHandle)
	e.Emit(0x48, 0x39, 0xd0)
	nextWorkerAt := e.JnzRel32()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectDomainOffset)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalDomain)
	e.Emit(0x48, 0x39, 0xd0)
	nextDomainAt := e.JnzRel32()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectAuthorityOffset)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalAuthority)
	e.Emit(0x48, 0x39, 0xd0)
	nextAuthorityAt := e.JnzRel32()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectTokenOffset)
	e.CmpEaxImm32(-1)
	nextGenerationAt := e.JzRel32()
	e.AddRaxImm32(1)
	e.MovEdxEax()
	e.MovRaxRdx()
	e.MovMem64RbpDispRax(allocateLocalToken)
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDirectEpochOffset)
	e.CmpEaxImm32(-1)
	epochAt := e.JnzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, epochAt, len(e.Buf))
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(allocateLocalEpoch)

	e.MovRaxFromRbpDisp(allocateLocalSpanReuseState)
	e.CmpEaxImm32(int32(linuxX64MemoryDirectStateEvicted))
	evictedAt := e.JzRel32()
	emitAllocatePrepareLargeCacheRemovalLocked(e)
	e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectPayloadOffset)
	e.MovMem64RbpDispRax(allocateLocalPayload)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(allocateLocalUsable)
	e.MovRsiRax()
	e.MovEdxImm32(3)
	e.MovEaxImm32(linuxSysMprotect)
	e.Syscall()
	e.TestRaxRax()
	committedAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(allocateLocalErrno)
	emitAllocateLockedOSError(e)
	patchMemoryRuntimeJump(e, committedAt, len(e.Buf))
	emitAllocateCommitLargeCacheRemovalLocked(e)
	reuseReadyAt := e.JmpRel32()

	patchMemoryRuntimeJump(e, evictedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
	e.MovMem64RbpDispRax(allocateLocalMetadataSlot)
	emitAllocateMapPayloadLocked(e)
	emitAllocateEnsurePageMapPathsLocked(e)
	emitAllocateValidatePageMapLeavesLocked(e)
	patchMemoryRuntimeJump(e, reuseReadyAt, len(e.Buf))
	emitAllocateCommitReusedDirectLocked(e)

	nextTarget := len(e.Buf)
	for _, jump := range []int{
		nextKindAt,
		nextStateAt,
		nextOwnerAt,
		nextSizeAt,
		nextWorkerAt,
		nextDomainAt,
		nextAuthorityAt,
		nextGenerationAt,
	} {
		patchMemoryRuntimeJump(e, jump, nextTarget)
	}
	e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
	e.AddRaxImm32(linuxX64MemoryDirectMetadataSlotBytes)
	e.MovMem64RbpDispRax(allocateLocalSpanMetadataCursor)
	nextAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, nextAt, loopAt)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

func emitAllocateRequireCurrentDirectOwnerLocked(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectOwnerRouteHandleOffset)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalOwnerRouteHandle)
	e.Emit(0x48, 0x39, 0xd0)
}

func emitAllocatePrepareLargeCacheRemovalLocked(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalRemoteShard)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryLargeCacheCountOffset)
	e.TestRaxRax()
	countAt := e.JnzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, countAt, len(e.Buf))
	e.Emit(0x48, 0x83, 0xe8, 0x01)
	e.MovMem64RbpDispRax(allocateLocalSpanBlockCount)
	e.MovRaxFromRdiDisp(linuxX64MemoryLargeCacheBytesOffset)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalUsable)
	e.Emit(0x48, 0x39, 0xd0)
	bytesAt := e.JaeRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, bytesAt, len(e.Buf))
	e.Emit(0x48, 0x29, 0xd0)
	e.MovMem64RbpDispRax(allocateLocalSpanBytes)
}

func emitAllocateCommitLargeCacheRemovalLocked(e *x64.Emitter) {
	emitMemoryCacheRemoveMapping(
		e,
		allocateLocalRoot,
		allocateLocalUsable,
		func() { emitWorkerRemoteFatal(e) },
	)
	e.MovRaxFromRbpDisp(allocateLocalRemoteShard)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(allocateLocalSpanBlockCount)
	e.MovMem64RdiDispRax(linuxX64MemoryLargeCacheCountOffset)
	e.MovRaxFromRbpDisp(allocateLocalSpanBytes)
	e.MovMem64RdiDispRax(linuxX64MemoryLargeCacheBytesOffset)
}

func emitAllocateCommitReusedDirectLocked(e *x64.Emitter) {
	emitAllocateCreditOwnerLiveLocked(e, allocateLocalRequested)
	e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
	e.MovMem64RbpDispRax(allocateLocalMetadataSlot)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(allocateLocalEpoch)
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x83, 0xc8, byte(linuxX64MemoryDirectStateLive))
	e.MovMem64RdiDispRax(linuxX64MemoryDirectControlOffset)
	e.MovRaxFromRbpDisp(allocateLocalEpoch)
	e.ShlRaxImm8(32)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalToken)
	e.Emit(0x48, 0x09, 0xd0)
	e.MovMem64RbpDispRax(allocateLocalToken)
	e.MovMem64RdiDispRax(linuxX64MemoryDirectTokenOffset)
	for _, field := range []struct {
		offset int32
		local  int32
	}{
		{linuxX64MemoryDirectPayloadOffset, allocateLocalPayload},
		{linuxX64MemoryDirectAuthorityOffset, allocateLocalAuthority},
		{linuxX64MemoryDirectRequestedBytesOffset, allocateLocalRequested},
		{linuxX64MemoryDirectUsableBytesOffset, allocateLocalUsable},
		{linuxX64MemoryDirectDomainOffset, allocateLocalDomain},
		{linuxX64MemoryDirectOwnerRouteHandleOffset, allocateLocalOwnerRouteHandle},
	} {
		e.MovRaxFromRbpDisp(field.local)
		e.MovMem64RdiDispRax(field.offset)
	}
	e.MovRaxFromRbpDisp(allocateLocalSpanReuseState)
	e.CmpEaxImm32(int32(linuxX64MemoryDirectStateEvicted))
	notRemappedAt := e.JnzRel32()
	emitAllocatePublishPageMapLocked(e)
	patchMemoryRuntimeJump(e, notRemappedAt, len(e.Buf))
	emitAllocateCreditDomainLocked(e, allocateLocalUsable)
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRbpDisp(allocateLocalEpoch)
	e.MovMem64RdiDispRax(linuxX64MemoryRootDirectEpochOffset)
	e.MovRaxFromRbpDisp(allocateLocalSpanReuseState)
	e.CmpEaxImm32(int32(linuxX64MemoryDirectStateDecommitted))
	decommittedAt := e.JzRel32()
	emitTelemetryDirectAllocationCommitted(e, true, true, false)
	telemetryDoneAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, decommittedAt, len(e.Buf))
	emitTelemetryDirectAllocationCommitted(e, true, false, true)
	patchMemoryRuntimeJump(e, telemetryDoneAt, len(e.Buf))
	e.MovRaxFromRbpDisp(allocateLocalOutput)
	e.MovRdiRax()
	for _, field := range []struct {
		offset int32
		local  int32
	}{
		{runtimeabi.MemoryAllocationRecordV2PayloadOffset, allocateLocalPayload},
		{runtimeabi.MemoryAllocationRecordV2TokenOffset, allocateLocalToken},
		{runtimeabi.MemoryAllocationRecordV2UsableBytesOffset, allocateLocalUsable},
		{runtimeabi.MemoryAllocationRecordV2DomainOffset, allocateLocalDomain},
		{runtimeabi.MemoryAllocationRecordV2AuthorityOffset, allocateLocalAuthority},
	} {
		e.MovRaxFromRbpDisp(field.local)
		e.MovMem64RdiDispRax(field.offset)
	}
	emitWorkerReleaseRegistryLock(e, allocateLocalRoot)
	emitAllocateReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)
}

func emitMemoryRuntimeShutdownLargeCacheStorage(e *x64.Emitter) {
	e.Emit(0x4c, 0x89, 0xe7)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDirectMetadataOffset)
	e.TestRaxRax()
	noMetadataAt := e.JzRel32()
	e.Emit(0x49, 0x89, 0xc0)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDirectIssuedOffset)
	e.Emit(0x49, 0x89, 0xc1)
	loopAt := len(e.Buf)
	e.Emit(0x4d, 0x85, 0xc9)
	doneAt := e.JzRel32()
	e.Emit(0x41, 0x8b, 0x00)
	e.MovEdxEax()
	e.Emit(0x81, 0xe2)
	emitWorkerUint32(e, int(linuxX64MemoryMetadataKindMask))
	e.TestEdxEdx()
	nextKindAt := e.JnzRel32()
	e.Emit(0x25)
	emitWorkerUint32(e, int(linuxX64MemoryMetadataStateMask))
	e.CmpEaxImm32(int32(linuxX64MemoryDirectStateDecommitted))
	nextStateAt := e.JnzRel32()
	e.Emit(0x49, 0x8b, 0x78, byte(linuxX64MemoryDirectPayloadOffset))
	e.Emit(0x49, 0x8b, 0x70, byte(linuxX64MemoryDirectUsableBytesOffset))
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	unmappedAt := e.JgeRel32()
	e.NegEax()
	e.Emit(0x41, 0x89, 0xc5)
	e.Emit(0x4c, 0x89, 0xe7)
	emitMemoryRuntimeAtomicState(e, linuxX64MemoryLifecycleActive)
	emitMemoryRuntimeShutdownReleaseWorkerLock(e)
	emitMemoryRuntimeShutdownOSError(e)
	patchMemoryRuntimeJump(e, unmappedAt, len(e.Buf))
	e.Emit(0x49, 0x8b, 0x00)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x83, 0xc8, byte(linuxX64MemoryDirectStateEvicted))
	e.Emit(0x49, 0x89, 0x00)
	nextTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, nextKindAt, nextTarget)
	patchMemoryRuntimeJump(e, nextStateAt, nextTarget)
	e.Emit(0x49, 0x83, 0xc0, byte(linuxX64MemoryDirectMetadataSlotBytes))
	e.Emit(0x49, 0x83, 0xe9, 0x01)
	nextAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, nextAt, loopAt)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
	patchMemoryRuntimeJump(e, noMetadataAt, len(e.Buf))
}
