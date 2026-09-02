package memrt

import (
	"tetra_language/compiler/internal/runtimeabi"
)

func emitDropSpanAware(
	ctx memoryRuntimeDropEmitter,
	finish bool,
	remoteEnabled bool,
) {
	e := ctx.e
	emitDropValidateMetadataPointer(ctx)
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x25)
	emitWorkerUint32(e, int(linuxX64MemoryMetadataKindMask))
	e.CmpEaxImm32(int32(linuxX64MemoryMetadataKindSpan))
	spanAt := e.JzRel32()
	emitDropValidateMetadata(ctx, finish, remoteEnabled)
	if finish {
		if remoteEnabled {
			emitDropMaybeRemote(ctx, false)
		}
		emitDropFinishCommit(ctx, remoteEnabled)
	} else {
		emitDropBeginCommit(ctx, remoteEnabled)
	}
	patchMemoryRuntimeJump(e, spanAt, len(e.Buf))
	emitDropValidateSpan(ctx, finish, remoteEnabled)
	emitDropSelectSpanCacheClass(ctx)
	if finish {
		if remoteEnabled {
			emitDropMaybeRemote(ctx, true)
		}
		emitDropFinishSpan(ctx, remoteEnabled)
	} else {
		emitDropBeginSpan(ctx, remoteEnabled)
	}
}

func emitDropValidateSpan(
	ctx memoryRuntimeDropEmitter,
	finish bool,
	remoteEnabled bool,
) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.MovEdxEax()
	e.Emit(0x81, 0xe2)
	emitWorkerUint32(
		e,
		int(linuxX64MemoryMetadataKindMask|linuxX64MemoryMetadataStateMask),
	)
	e.CmpEdxImm32(int32(linuxX64MemoryMetadataKindSpan | linuxX64MemorySpanStateActive))
	headerAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2006")
	patchMemoryRuntimeJump(e, headerAt, len(e.Buf))

	e.MovRaxFromRdiDisp(linuxX64MemoryDirectPayloadOffset)
	e.TestRaxRax()
	baseAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, baseAt, len(e.Buf))
	e.Emit(0x48, 0xf7, 0xc0, 0xff, 0x0f, 0, 0)
	alignedAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	e.MovMem64RbpDispRax(dropLocalPayload)

	e.MovRaxFromRdiDisp(linuxX64MemoryDirectMappingBytesOffset)
	e.CmpRaxImm32(int32(runtimeabi.WorkerSpanHeapV2SmallSpanBytes))
	smallAt := e.JzRel32()
	e.CmpRaxImm32(int32(runtimeabi.WorkerSpanHeapV2MediumSpanBytes))
	mediumAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	spanBytesAt := len(e.Buf)
	patchMemoryRuntimeJump(e, smallAt, spanBytesAt)
	patchMemoryRuntimeJump(e, mediumAt, spanBytesAt)
	e.MovMem64RbpDispRax(dropLocalSpanMapping)

	e.MovRaxFromRdiDisp(linuxX64MemoryDirectRequestedBytesOffset)
	e.TestRaxRax()
	blockNonzeroAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, blockNonzeroAt, len(e.Buf))
	e.CmpRaxImm32(int32(runtimeabi.WorkerSpanHeapV2SpanMaxBytes))
	blockBoundAt := emitAllocateJbeRel32(e)
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, blockBoundAt, len(e.Buf))
	e.MovMem64RbpDispRax(dropLocalSpanBlockSize)
	e.AddRaxImm32(int32(runtimeabi.WorkerSpanHeapV2Alignment - 1))
	e.Emit(0x48, 0x83, 0xe0, 0xf0)
	e.MovMem64RbpDispRax(dropLocalSpanStride)
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectUsableBytesOffset)
	e.TestRaxRax()
	countNonzeroAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, countNonzeroAt, len(e.Buf))
	e.CmpRaxImm32(linuxX64MemorySpanBlockRecordsPerSpan)
	countBoundAt := emitAllocateJbeRel32(e)
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, countBoundAt, len(e.Buf))
	e.MovMem64RbpDispRax(dropLocalSpanBlockCount)
	emitDropValidateSpanClassShape(ctx)

	e.MovRaxFromRdiDisp(linuxX64MemoryDirectTokenOffset)
	e.MovMem64RbpDispRax(dropLocalSpanBlockTable)
	emitDropValidateSpanBlockTable(ctx)
	emitDropLocateSpanBlock(ctx)
	e.MovRaxFromRbpDisp(dropLocalSpanBlockRecord)
	e.AddRaxImm32(linuxX64MemorySpanRequestedTableOffset)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.TestRaxRax()
	requestedAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, requestedAt, len(e.Buf))
	emitWorkerMovRdxFromRbpDisp(e, dropLocalSpanBlockSize)
	e.Emit(0x48, 0x39, 0xd0)
	requestedBoundAt := emitAllocateJbeRel32(e)
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, requestedBoundAt, len(e.Buf))
	e.MovMem64RbpDispRax(dropLocalRequested)
	emitDropValidateSpanTokenAndState(ctx, finish, remoteEnabled)

	e.MovRaxFromRbpDisp(dropLocalSpanBlockRecord)
	e.AddRaxImm32(linuxX64MemorySpanDomainTableOffset)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalDomain)
	e.Emit(0x48, 0x39, 0xd0)
	domainAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2007")
	patchMemoryRuntimeJump(e, domainAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalSpanBlockRecord)
	e.AddRaxImm32(linuxX64MemorySpanAuthorityTableOffset)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalAuthority)
	e.Emit(0x48, 0x39, 0xd0)
	authorityAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2007")
	patchMemoryRuntimeJump(e, authorityAt, len(e.Buf))
}

func emitDropValidateSpanClassShape(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	classJumps := make([]int, 0, len(runtimeabi.WorkerSpanHeapV2SizeClasses()))
	for _, sizeClass := range runtimeabi.WorkerSpanHeapV2SizeClasses() {
		e.MovRaxFromRbpDisp(dropLocalSpanBlockSize)
		e.CmpRaxImm32(int32(sizeClass))
		classJumps = append(classJumps, e.JzRel32())
	}
	emitDropFatal(ctx, "MEMRT2008")
	classAt := len(e.Buf)
	for _, jump := range classJumps {
		patchMemoryRuntimeJump(e, jump, classAt)
	}
	e.MovRaxFromRbpDisp(dropLocalSpanBlockSize)
	e.CmpRaxImm32(int32(runtimeabi.WorkerSpanHeapV2SmallMaxBytes))
	mediumAt := emitAllocateJaRel32(e)
	e.MovRaxFromRbpDisp(dropLocalSpanMapping)
	e.CmpRaxImm32(int32(runtimeabi.WorkerSpanHeapV2SmallSpanBytes))
	mappingAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, mediumAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalSpanMapping)
	e.CmpRaxImm32(int32(runtimeabi.WorkerSpanHeapV2MediumSpanBytes))
	mediumMappingAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	mappingDoneAt := len(e.Buf)
	patchMemoryRuntimeJump(e, mappingAt, mappingDoneAt)
	patchMemoryRuntimeJump(e, mediumMappingAt, mappingDoneAt)

	e.MovRaxFromRbpDisp(dropLocalSpanMapping)
	e.Emit(0x4c, 0x8b, 0x8d)
	emitWorkerUint32(e, int(dropLocalSpanStride))
	e.XorEdxEdx()
	e.DivR9()
	emitWorkerMovRdxFromRbpDisp(e, dropLocalSpanBlockCount)
	e.Emit(0x48, 0x39, 0xd0)
	countAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, countAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectOwnerRouteHandleOffset)
	e.TestRaxRax()
	workerAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, workerAt, len(e.Buf))
}

func emitDropValidateSpanBlockTable(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootSpanBlockArenaOffset)
	e.Emit(0x48, 0x85, 0xd2)
	arenaAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, arenaAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalSpanBlockTable)
	e.Emit(0x48, 0x39, 0xd0)
	startAt := e.JaeRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, startAt, len(e.Buf))
	e.Emit(0x48, 0x29, 0xd0)
	e.Emit(0x48, 0xf7, 0xc0, 0xff, 0x7f, 0, 0)
	alignedAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	e.Emit(0x48, 0x89, 0xc1)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootSpanIssuedOffset)
	e.Emit(0x48, 0xc1, 0xe0, byte(linuxX64MemorySpanBlockSlotShift))
	e.Emit(0x48, 0x39, 0xc1)
	endAt := emitWorkerJbRel32(e)
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, endAt, len(e.Buf))
}

func emitDropLocateSpanBlock(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalPointer)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalPayload)
	e.Emit(0x48, 0x39, 0xd0)
	startAt := e.JaeRel32()
	emitDropFatal(ctx, "MEMRT2002")
	patchMemoryRuntimeJump(e, startAt, len(e.Buf))
	e.Emit(0x48, 0x29, 0xd0)
	e.Emit(0x48, 0x89, 0xc1)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalSpanMapping)
	e.Emit(0x48, 0x39, 0xd1)
	endAt := emitWorkerJbRel32(e)
	emitDropFatal(ctx, "MEMRT2002")
	patchMemoryRuntimeJump(e, endAt, len(e.Buf))
	e.Emit(0x4c, 0x8b, 0x8d)
	emitWorkerUint32(e, int(dropLocalSpanStride))
	e.XorEdxEdx()
	e.DivR9()
	e.Emit(0x48, 0x85, 0xd2)
	exactAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2002")
	patchMemoryRuntimeJump(e, exactAt, len(e.Buf))
	emitWorkerMovRdxFromRbpDisp(e, dropLocalSpanBlockCount)
	e.Emit(0x48, 0x39, 0xd0)
	indexAt := emitWorkerJbRel32(e)
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, indexAt, len(e.Buf))
	e.ShlRaxImm8(linuxX64MemorySpanBlockRecordShift)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalSpanBlockTable)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(dropLocalSpanBlockRecord)
}

func emitDropValidateSpanTokenAndState(
	ctx memoryRuntimeDropEmitter,
	finish bool,
	remoteEnabled bool,
) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalToken)
	e.Emit(0x49, 0x89, 0xd0)
	e.Emit(0x49, 0xc1, 0xe8, 0x20)
	e.Emit(0x4c, 0x39, 0xc0)
	epochAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2004")
	patchMemoryRuntimeJump(e, epochAt, len(e.Buf))

	e.MovRaxFromRbpDisp(dropLocalSpanBlockRecord)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.Emit(0x48, 0x89, 0xc1)
	e.Emit(0x48, 0xc1, 0xe9, 0x20)
	e.Emit(0x39, 0xd1)
	generationAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2005")
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
	want := linuxX64MemoryDirectStateLive
	if finish {
		want = linuxX64MemoryDirectStateDropping
	}
	e.CmpEaxImm32(int32(want))
	statePatches := []int{e.JzRel32()}
	if finish && remoteEnabled {
		e.CmpEaxImm32(int32(want | linuxX64MemoryDirectStateRemoteLeased))
		statePatches = append(statePatches, e.JzRel32())
	}
	emitDropFatal(ctx, "MEMRT2006")
	for _, stateAt := range statePatches {
		patchMemoryRuntimeJump(e, stateAt, len(e.Buf))
	}
}

func emitDropBeginSpan(ctx memoryRuntimeDropEmitter, remoteEnabled bool) {
	e := ctx.e
	emitDropLoadCurrentTLSForTelemetry(ctx)
	if remoteEnabled {
		emitDropBeginRemoteOrContinue(ctx, true)
	}
	emitTelemetrySpanDropBegin(e)
	e.MovRaxFromRbpDisp(dropLocalSpanBlockRecord)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x83, 0xc8, byte(linuxX64MemoryDirectStateDropping))
	e.MovMem64RdiDispRax(0)
	emitDropReleaseDomainOperation(ctx)
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)
	emitDropReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)
}

func emitDropFinishSpan(ctx memoryRuntimeDropEmitter, cacheEnabled bool) {
	e := ctx.e
	emitDropLoadCurrentTLSForTelemetry(ctx)
	// Scan every block state before decommit so freeing one local block can
	// never revoke resident pages that still contain a live neighbor.
	e.MovRaxFromRbpDisp(dropLocalSpanBlockTable)
	e.MovMem64RbpDispRax(dropLocalSpanCursor)
	e.MovRaxFromRbpDisp(dropLocalSpanBlockCount)
	e.ShlRaxImm8(linuxX64MemorySpanBlockRecordShift)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalSpanBlockTable)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(dropLocalSpanEnd)
	loopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(dropLocalSpanCursor)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalSpanEnd)
	e.Emit(0x48, 0x39, 0xd0)
	emptyAt := e.JaeRel32()
	emitWorkerMovRdxFromRbpDisp(e, dropLocalSpanBlockRecord)
	e.Emit(0x48, 0x39, 0xd0)
	skipCurrentAt := e.JzRel32()
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(0)
	e.TestEaxEax()
	occupiedAt := e.JnzRel32()
	patchMemoryRuntimeJump(e, skipCurrentAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalSpanCursor)
	e.AddRaxImm32(linuxX64MemorySpanBlockRecordBytes)
	e.MovMem64RbpDispRax(dropLocalSpanCursor)
	loopJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, loopJumpAt, loopAt)

	patchMemoryRuntimeJump(e, emptyAt, len(e.Buf))
	emitDropDecommitEmptySpan(ctx, cacheEnabled)
	committedAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, occupiedAt, len(e.Buf))
	patchMemoryRuntimeJump(e, committedAt, len(e.Buf))
	emitDropFreeSpanBlockAndReturn(ctx)
}

func emitDropDecommitEmptySpan(
	ctx memoryRuntimeDropEmitter,
	cacheEnabled bool,
) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalPayload)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(dropLocalSpanMapping)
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
	e.MovRaxFromRbpDisp(dropLocalSpanMapping)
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
	if cacheEnabled {
		emitDropPublishBoundedSpanCache(ctx)
	} else {
		emitTelemetrySpanMappingDecommitted(e, false)
		emitDropPublishSpanState(ctx, linuxX64MemorySpanStateDecommitted)
	}
}

func emitDropFreeSpanBlockAndReturn(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	emitDropDebitCurrentDomain(ctx, true)
	e.MovRaxFromRbpDisp(dropLocalSpanBlockRecord)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.ShlRaxImm8(32)
	e.MovMem64RdiDispRax(0)
	e.MovRaxFromRbpDisp(dropLocalSpanBlockRecord)
	e.AddRaxImm32(linuxX64MemorySpanRequestedTableOffset)
	e.MovRdiRax()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(0)
	e.MovRaxFromRbpDisp(dropLocalSpanBlockRecord)
	e.AddRaxImm32(linuxX64MemorySpanDomainTableOffset)
	e.MovRdiRax()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(0)
	e.MovRaxFromRbpDisp(dropLocalSpanBlockRecord)
	e.AddRaxImm32(linuxX64MemorySpanAuthorityTableOffset)
	e.MovRdiRax()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(0)
	emitDropDebitOwnerLive(ctx)
	emitTelemetrySpanDropComplete(e)
	emitDropReleaseDomainOperation(ctx)
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)
	emitDropReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)
}
