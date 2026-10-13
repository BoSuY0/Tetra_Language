package memrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	linuxX64MemorySpanCacheClassCount   = 45
	linuxX64MemorySpanCacheCountsOffset = 640
	linuxX64MemorySpanCacheBytesOffset  = 824
	linuxX64MemorySpanCacheMaxPerClass  = 2
	linuxX64MemorySpanCacheMaxBytes     = 8 * 1024 * 1024
)

func emitDropPublishBoundedSpanCache(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	emitDropSelectSpanCacheClass(ctx)
	emitDropSelectSpanCacheShard(ctx)
	e.MovRaxFromRbpDisp(dropLocalSpanClassIndex)
	e.ShlRaxImm8(2)
	e.AddRaxImm32(linuxX64MemorySpanCacheCountsOffset)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalSpanCacheShard)
	e.AddRaxRdx()
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(0)
	e.CmpEaxImm32(linuxX64MemorySpanCacheMaxPerClass)
	evictCountAt := e.JaeRel32()
	e.MovRaxFromRbpDisp(dropLocalSpanCacheShard)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemorySpanCacheBytesOffset)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalSpanMapping)
	e.AddRaxRdx()
	e.CmpRaxImm32(linuxX64MemorySpanCacheMaxBytes)
	evictBytesAt := emitAllocateJaRel32(e)
	e.MovMem64RdiDispRax(linuxX64MemorySpanCacheBytesOffset)
	e.MovRaxFromRbpDisp(dropLocalSpanClassIndex)
	e.ShlRaxImm8(2)
	e.AddRaxImm32(linuxX64MemorySpanCacheCountsOffset)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalSpanCacheShard)
	e.AddRaxRdx()
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(0)
	e.AddRaxImm32(1)
	e.MovMem32RdiDispEax(0)
	emitDropPublishSpanState(ctx, linuxX64MemorySpanStateDecommitted)
	emitTelemetrySpanMappingDecommitted(e, true)
	doneAt := e.JmpRel32()
	evictAt := len(e.Buf)
	patchMemoryRuntimeJump(e, evictCountAt, evictAt)
	patchMemoryRuntimeJump(e, evictBytesAt, evictAt)
	e.MovRaxFromRbpDisp(dropLocalPayload)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(dropLocalSpanMapping)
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
	emitDropPublishSpanState(ctx, linuxX64MemorySpanStateEvicted)
	emitTelemetrySpanMappingReleased(e)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

func emitDropSelectSpanCacheClass(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	matched := make([]int, 0, linuxX64MemorySpanCacheClassCount)
	for index, sizeClass := range runtimeabi.WorkerSpanHeapV2SizeClasses() {
		e.MovRaxFromRbpDisp(dropLocalSpanBlockSize)
		e.CmpRaxImm32(int32(sizeClass))
		nextAt := e.JnzRel32()
		e.MovEaxImm32(uint32(index))
		e.MovMem64RbpDispRax(dropLocalSpanClassIndex)
		matched = append(matched, e.JmpRel32())
		patchMemoryRuntimeJump(e, nextAt, len(e.Buf))
	}
	emitDropFatal(ctx, "MEMRT2008")
	doneAt := len(e.Buf)
	for _, jump := range matched {
		patchMemoryRuntimeJump(e, jump, doneAt)
	}
}

func emitDropSelectSpanCacheShard(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	// The cache shard belongs to the worker that performs the release. A
	// foreign drop never reaches here: it is queued to the owner instead.
	e.MovRaxFromRbpDisp(dropLocalCurrentTLS)
	e.Emit(0x48, 0x29, 0xd0)
	e.Emit(0x48, 0xc1, 0xe8, byte(linuxX64MemoryWorkerSlotShift))
	e.Emit(0x48, 0xc1, 0xe0, byte(linuxX64MemoryRemoteShardShift))
	e.AddRaxImm32(linuxX64MemoryRemoteOwnerRouteBytes)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalRemoteArena)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(dropLocalSpanCacheShard)
}

func emitDropPublishSpanState(
	ctx memoryRuntimeDropEmitter,
	state uint32,
) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x0d)
	emitWorkerUint32(e, int(linuxX64MemoryMetadataKindSpan|state))
	e.MovMem64RdiDispRax(linuxX64MemoryDirectControlOffset)
}

// emitAllocatePrepareSpanCacheRemovalLocked debits the span-cache class of the
// shard already resolved into allocateLocalRemoteShard. The allocate path
// selects the current worker's shard; trim keeps the shard of the route that
// owns the cached row, which is not the worker the trim loop happened to visit
// last.
func emitAllocatePrepareSpanCacheRemovalLocked(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalSpanClassIndex)
	e.ShlRaxImm8(2)
	e.AddRaxImm32(linuxX64MemorySpanCacheCountsOffset)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalRemoteShard)
	e.AddRaxRdx()
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(0)
	e.TestEaxEax()
	countAt := e.JnzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, countAt, len(e.Buf))
	e.Emit(0x83, 0xe8, 0x01)
	e.MovMem64RbpDispRax(allocateLocalSpanReuseState)
	e.MovRaxFromRbpDisp(allocateLocalRemoteShard)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemorySpanCacheBytesOffset)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalSpanBytes)
	e.Emit(0x48, 0x39, 0xd0)
	bytesAt := e.JaeRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, bytesAt, len(e.Buf))
	e.Emit(0x48, 0x29, 0xd0)
	e.MovMem64RbpDispRax(allocateLocalUsable)
}

func emitAllocateCommitSpanCacheRemovalLocked(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalRemoteShard)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(allocateLocalUsable)
	e.MovMem64RdiDispRax(linuxX64MemorySpanCacheBytesOffset)
	e.MovRaxFromRbpDisp(allocateLocalSpanClassIndex)
	e.ShlRaxImm8(2)
	e.AddRaxImm32(linuxX64MemorySpanCacheCountsOffset)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalRemoteShard)
	e.AddRaxRdx()
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(allocateLocalSpanReuseState)
	e.MovMem32RdiDispEax(0)
}

func emitAllocateRemapEvictedSpanLocked(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDirectEpochOffset)
	e.CmpEaxImm32(-1)
	epochAt := e.JnzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, epochAt, len(e.Buf))
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(allocateLocalEpoch)
	e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
	e.MovMem64RbpDispRax(allocateLocalMetadataSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectPayloadOffset)
	e.MovMem64RbpDispRax(allocateLocalSpanReusePayload)
	emitAllocateMapPayloadLocked(e)
	emitAllocateValidateEvictedPageMapLocked(e)
	emitAllocateEnsurePageMapPathsLocked(e)
	emitAllocateValidatePageMapLeavesLocked(e)
	emitAllocateClearEvictedPageMapLocked(e)
	e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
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
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRbpDisp(allocateLocalEpoch)
	e.MovMem64RdiDispRax(linuxX64MemoryRootDirectEpochOffset)
	e.MovEaxImm32(linuxX64MemorySpanStateActive)
	e.MovMem64RbpDispRax(allocateLocalSpanReuseState)
}

func emitAllocateSelectCurrentCacheShard(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	e.MovRaxFromRbpDisp(allocateLocalWorkerTLS)
	e.Emit(0x48, 0x29, 0xd0)
	e.Emit(0x48, 0xc1, 0xe8, byte(linuxX64MemoryWorkerSlotShift))
	e.Emit(0x48, 0xc1, 0xe0, byte(linuxX64MemoryRemoteShardShift))
	e.AddRaxImm32(linuxX64MemoryRemoteOwnerRouteBytes)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalRemoteArena)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(allocateLocalRemoteShard)
}

func emitAllocatePublishBoundedRemoteSpanCacheLocked(e *x64.Emitter) {
	emitAllocateSelectRemoteCacheClassLocked(e)
	e.MovRaxFromRbpDisp(allocateLocalSpanClassIndex)
	e.ShlRaxImm8(2)
	e.AddRaxImm32(linuxX64MemorySpanCacheCountsOffset)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalRemoteShard)
	e.AddRaxRdx()
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(0)
	e.CmpEaxImm32(linuxX64MemorySpanCacheMaxPerClass)
	evictCountAt := e.JaeRel32()
	e.MovRaxFromRbpDisp(allocateLocalRemoteShard)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemorySpanCacheBytesOffset)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalRemoteMapping)
	e.AddRaxRdx()
	e.CmpRaxImm32(linuxX64MemorySpanCacheMaxBytes)
	evictBytesAt := emitAllocateJaRel32(e)
	e.MovMem64RdiDispRax(linuxX64MemorySpanCacheBytesOffset)
	e.MovRaxFromRbpDisp(allocateLocalSpanClassIndex)
	e.ShlRaxImm8(2)
	e.AddRaxImm32(linuxX64MemorySpanCacheCountsOffset)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalRemoteShard)
	e.AddRaxRdx()
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(0)
	e.AddRaxImm32(1)
	e.MovMem32RdiDispEax(0)
	emitAllocatePublishRemoteSpanStateLocked(
		e,
		linuxX64MemorySpanStateDecommitted,
	)
	emitTelemetryRemoteMappingTransition(e, true, true)
	doneAt := e.JmpRel32()
	evictAt := len(e.Buf)
	patchMemoryRuntimeJump(e, evictCountAt, evictAt)
	patchMemoryRuntimeJump(e, evictBytesAt, evictAt)
	e.MovRaxFromRbpDisp(allocateLocalRemoteBase)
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
	emitAllocatePublishRemoteSpanStateLocked(
		e,
		linuxX64MemorySpanStateEvicted,
	)
	emitTelemetryRemoteMappingTransition(e, true, false)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

func emitAllocateSelectRemoteCacheClassLocked(e *x64.Emitter) {
	matched := make([]int, 0, linuxX64MemorySpanCacheClassCount)
	for index, sizeClass := range runtimeabi.WorkerSpanHeapV2SizeClasses() {
		e.MovRaxFromRbpDisp(allocateLocalRemoteMetadata)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(linuxX64MemoryDirectRequestedBytesOffset)
		e.CmpRaxImm32(int32(sizeClass))
		nextAt := e.JnzRel32()
		e.MovEaxImm32(uint32(index))
		e.MovMem64RbpDispRax(allocateLocalSpanClassIndex)
		matched = append(matched, e.JmpRel32())
		patchMemoryRuntimeJump(e, nextAt, len(e.Buf))
	}
	emitAllocateRemoteCorruptReturn(e)
	doneAt := len(e.Buf)
	for _, jump := range matched {
		patchMemoryRuntimeJump(e, jump, doneAt)
	}
}

func emitAllocatePublishRemoteSpanStateLocked(e *x64.Emitter, state uint32) {
	e.MovRaxFromRbpDisp(allocateLocalRemoteMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x0d)
	emitWorkerUint32(e, int(linuxX64MemoryMetadataKindSpan|state))
	e.MovMem64RdiDispRax(linuxX64MemoryDirectControlOffset)
}
