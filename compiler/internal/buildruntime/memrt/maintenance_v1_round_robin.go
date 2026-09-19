package memrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

// emitMaintenanceDrainRoundRobin emits the owner-only bounded queue consumer.
// Every productive round visits each lane at most once. A zero-product round
// is the final sweep. Reaching the item cap starts one separate nonreclaiming
// nine-lane sweep from the persisted cursor.
func emitMaintenanceDrainRoundRobin(ctx maintenanceRuntimeEmitterV1) {
	e := ctx.e
	emitMaintenanceValidateShard(e)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalShard)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteShardDrainEpochOffset)
	e.MovMem64RbpDispRax(workerMaintenanceLocalStartDrainEpoch)
	e.XorEaxEax()
	e.MovMem64RbpDispRax(workerMaintenanceLocalDrained)

	normalRoundAt := len(e.Buf)
	emitMaintenanceBeginSweep(e)
	normalScanAt := len(e.Buf)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalLanesRemaining)
	e.TestRaxRax()
	normalDoneAt := e.JzRel32()
	emitMaintenanceSelectCurrentLane(e)
	nextPatches := emitMaintenanceClassifyLane(ctx, true)
	normalNextAt := len(e.Buf)
	for _, at := range nextPatches {
		patchMemoryRuntimeJump(e, at, normalNextAt)
	}
	e.MovRaxFromRbpDisp(workerMaintenanceLocalDrained)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalMaxItems)
	e.Emit(0x48, 0x39, 0xd0)
	capAt := e.JzRel32()
	normalNextJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, normalNextJumpAt, normalScanAt)

	patchMemoryRuntimeJump(e, normalDoneAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerMaintenanceLocalRoundDrained)
	e.TestRaxRax()
	zeroRoundAt := e.JzRel32()
	nextRoundAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, nextRoundAt, normalRoundAt)

	finalSweepAt := len(e.Buf)
	patchMemoryRuntimeJump(e, capAt, finalSweepAt)
	emitMaintenanceBeginSweep(e)
	finalScanAt := len(e.Buf)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalLanesRemaining)
	e.TestRaxRax()
	finalDoneAt := e.JzRel32()
	emitMaintenanceSelectCurrentLane(e)
	finalNextPatches := emitMaintenanceClassifyLane(ctx, false)
	finalNextAt := len(e.Buf)
	for _, at := range finalNextPatches {
		patchMemoryRuntimeJump(e, at, finalNextAt)
	}
	finalNextJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, finalNextJumpAt, finalScanAt)

	finishAt := len(e.Buf)
	patchMemoryRuntimeJump(e, zeroRoundAt, finishAt)
	patchMemoryRuntimeJump(e, finalDoneAt, finishAt)
	emitMaintenanceFinishSweep(e)
}

func emitMaintenanceBeginSweep(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(workerMaintenanceLocalTLS)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerParkEpochOffset)
	e.MovMem64RbpDispRax(workerMaintenanceLocalParkStart)
	e.XorEaxEax()
	e.MovMem64RbpDispRax(workerMaintenanceLocalSawMore)
	e.MovMem64RbpDispRax(workerMaintenanceLocalRoundDrained)
	e.MovEaxImm32(linuxX64MemoryRemoteLaneCount)
	e.MovMem64RbpDispRax(workerMaintenanceLocalLanesRemaining)
}

func emitMaintenanceSelectCurrentLane(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(workerMaintenanceLocalShard)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryRemoteShardDrainCursorOffset)
	e.CmpEaxImm32(linuxX64MemoryRemoteLaneCount - 1)
	cursorAt := emitAllocateJbeRel32(e)
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, cursorAt, len(e.Buf))
	e.MovMem64RbpDispRax(workerMaintenanceLocalCursor)
	e.ShlRaxImm8(linuxX64MemoryRemoteRouteShift)
	e.AddRaxImm32(linuxX64MemoryRemoteShardLanesOffset)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalShard)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(workerMaintenanceLocalLane)
	e.MovRdxRax()
	e.AddRaxImm32(linuxX64MemoryRemoteLaneStubOffset)
	e.MovMem64RbpDispRax(workerMaintenanceLocalStub)
	e.MovRdiRdx()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteLaneHeadOffset)
	e.TestRaxRax()
	headAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, headAt, len(e.Buf))
	e.MovMem64RbpDispRax(workerMaintenanceLocalHead)
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteLaneTailOffset)
	e.TestRaxRax()
	tailAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, tailAt, len(e.Buf))
	e.MovMem64RbpDispRax(workerMaintenanceLocalTail)
	for _, offset := range []int32{
		linuxX64MemoryRemoteLaneStubReservedOffset,
		linuxX64MemoryRemoteLaneStubReservedOffset + 8,
		linuxX64MemoryRemoteLaneStubReservedOffset + 16,
	} {
		e.MovRaxFromRdiDisp(offset)
		e.TestRaxRax()
		zeroAt := e.JzRel32()
		emitWorkerRemoteFatal(e)
		patchMemoryRuntimeJump(e, zeroAt, len(e.Buf))
	}

	e.MovRaxFromRbpDisp(workerMaintenanceLocalCursor)
	e.AddRaxImm32(1)
	e.CmpRaxImm32(linuxX64MemoryRemoteLaneCount)
	notWrappedAt := e.JnzRel32()
	e.XorEaxEax()
	patchMemoryRuntimeJump(e, notWrappedAt, len(e.Buf))
	e.MovRdxRax()
	e.MovRaxFromRbpDisp(workerMaintenanceLocalShard)
	e.MovRdiRax()
	e.Emit(0x89, 0x97)
	emitWorkerUint32(e, int(linuxX64MemoryRemoteShardDrainCursorOffset))
	e.MovRaxFromRbpDisp(workerMaintenanceLocalLanesRemaining)
	e.AddRaxImm32(-1)
	e.MovMem64RbpDispRax(workerMaintenanceLocalLanesRemaining)
}

func emitMaintenanceClassifyLane(
	ctx maintenanceRuntimeEmitterV1,
	reclaim bool,
) []int {
	e := ctx.e
	nextPatches := make([]int, 0, 8)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalHead)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalStub)
	e.Emit(0x48, 0x39, 0xd0)
	headIsStubAt := e.JzRel32()
	e.MovMem64RbpDispRax(workerMaintenanceLocalNode)
	nodeSelectedAt := e.JmpRel32()

	patchMemoryRuntimeJump(e, headIsStubAt, len(e.Buf))
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.MovMem64RbpDispRax(workerMaintenanceLocalNext)
	e.TestRaxRax()
	stubHasNodeAt := e.JnzRel32()
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalTail)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalHead)
	e.Emit(0x48, 0x39, 0xd0)
	stubGapAt := e.JnzRel32()
	emitMaintenanceRequireEmptyLaneCounters(e)
	nextPatches = append(nextPatches, e.JmpRel32())

	patchMemoryRuntimeJump(e, stubGapAt, len(e.Buf))
	emitMaintenanceMarkMore(e)
	nextPatches = append(nextPatches, e.JmpRel32())

	patchMemoryRuntimeJump(e, stubHasNodeAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerMaintenanceLocalNext)
	e.MovMem64RbpDispRax(workerMaintenanceLocalNode)
	patchMemoryRuntimeJump(e, nodeSelectedAt, len(e.Buf))

	if !reclaim {
		emitMaintenanceMarkMore(e)
		nextPatches = append(nextPatches, e.JmpRel32())
		return nextPatches
	}

	// The permanent stub can precede the current node. Move only that sentinel
	// out of the head position before reclamation so every later failure still
	// leaves the authenticated current node reachable as lane.head.
	e.MovRaxFromRbpDisp(workerMaintenanceLocalHead)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalStub)
	e.Emit(0x48, 0x39, 0xd0)
	headIsNodeAt := e.JnzRel32()
	e.MovRaxFromRbpDisp(workerMaintenanceLocalLane)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(workerMaintenanceLocalNode)
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteLaneHeadOffset)
	patchMemoryRuntimeJump(e, headIsNodeAt, len(e.Buf))

	emitMaintenanceLoadRemoteNode(e)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalNode)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.MovMem64RbpDispRax(workerMaintenanceLocalNext)
	e.TestRaxRax()
	hasSuccessorAt := e.JnzRel32()
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalTail)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalNode)
	e.Emit(0x48, 0x39, 0xd0)
	isTailAt := e.JzRel32()
	emitMaintenanceMarkMore(e)
	nextPatches = append(nextPatches, e.JmpRel32())

	patchMemoryRuntimeJump(e, isTailAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerMaintenanceLocalStub)
	e.MovRdiRax()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(0)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalLane)
	e.MovRdiRax()
	e.AddRdiImm32(linuxX64MemoryRemoteLaneTailOffset)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalStub)
	e.MovR8Rax()
	e.XchgMem64RdiPtrR8()
	e.Emit(0x4d, 0x85, 0xc0)
	previousAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, previousAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerMaintenanceLocalNode)
	e.Emit(0x4c, 0x39, 0xc0)
	soleTailAt := e.JzRel32()
	e.Emit(0x4c, 0x89, 0xc7)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalStub)
	e.MovMem64RdiDispRax(0)
	emitMaintenanceMarkMore(e)
	nextPatches = append(nextPatches, e.JmpRel32())

	patchMemoryRuntimeJump(e, soleTailAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerMaintenanceLocalNode)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(workerMaintenanceLocalStub)
	e.MovMem64RdiDispRax(0)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalStub)
	e.MovMem64RbpDispRax(workerMaintenanceLocalNext)

	patchMemoryRuntimeJump(e, hasSuccessorAt, len(e.Buf))
	emitMaintenanceReclaimLoadedNode(ctx)
	nextPatches = append(nextPatches, e.JmpRel32())
	return nextPatches
}

func emitMaintenanceRequireEmptyLaneCounters(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(workerMaintenanceLocalLane)
	e.MovRdiRax()
	for _, offset := range []int32{
		linuxX64MemoryRemoteLaneCountOffset,
		linuxX64MemoryRemoteLaneLogicalBytesOffset,
	} {
		e.MovRaxFromRdiDisp(offset)
		e.TestRaxRax()
		zeroAt := e.JzRel32()
		emitWorkerRemoteFatal(e)
		patchMemoryRuntimeJump(e, zeroAt, len(e.Buf))
	}
}

func emitMaintenanceMarkMore(e *x64.Emitter) {
	e.MovEaxImm32(1)
	e.MovMem64RbpDispRax(workerMaintenanceLocalSawMore)
}

func emitMaintenanceLoadRemoteNode(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(workerMaintenanceLocalCursor)
	e.CmpRaxImm32(linuxX64MemoryRemoteLaneCount - 1)
	directAt := e.JzRel32()
	emitMaintenanceLookupSpanNode(e)
	loadedAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, directAt, len(e.Buf))
	emitMaintenanceLookupDirectMetadata(e)
	patchMemoryRuntimeJump(e, loadedAt, len(e.Buf))
}

func emitMaintenanceReclaimLoadedNode(ctx maintenanceRuntimeEmitterV1) {
	e := ctx.e
	emitMaintenancePrepareLoadedNodeAccounting(e)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalCursor)
	e.CmpRaxImm32(linuxX64MemoryRemoteLaneCount - 1)
	directAt := e.JzRel32()
	emitMaintenanceReclaimSpanNode(ctx)
	spanDoneAt := e.JmpRel32()

	patchMemoryRuntimeJump(e, directAt, len(e.Buf))
	emitMaintenanceReclaimDirectMapping(ctx)
	emitMaintenanceCommitLoadedNode(e)
	emitMaintenanceDebitDomain(e)
	emitMaintenanceDebitRemoteCounters(e)
	emitTelemetryRemoteDrainAt(
		e,
		false,
		workerMaintenanceLocalRoot,
		workerMaintenanceLocalTLS,
		workerMaintenanceLocalRequested,
		workerMaintenanceLocalUsable,
		0,
	)
	patchMemoryRuntimeJump(e, spanDoneAt, len(e.Buf))

	emitMaintenanceIncrementDrainEpoch(e)
	for _, local := range []int32{
		workerMaintenanceLocalDrained,
		workerMaintenanceLocalRoundDrained,
	} {
		e.MovRaxFromRbpDisp(local)
		e.AddRaxImm32(1)
		e.MovMem64RbpDispRax(local)
	}
}

func emitMaintenanceCommitLoadedNode(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(workerMaintenanceLocalLane)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(workerMaintenanceLocalNext)
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteLaneHeadOffset)
}

func emitMaintenanceLookupSpanNode(e *x64.Emitter) {
	emitMaintenanceLookupMetadataForNode(e, true)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectPayloadOffset)
	e.TestRaxRax()
	baseAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, baseAt, len(e.Buf))
	e.Emit(0x48, 0xf7, 0xc0, 0xff, 0x0f, 0, 0)
	alignedAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	e.MovMem64RbpDispRax(workerMaintenanceLocalSpanBase)
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectMappingBytesOffset)
	e.CmpRaxImm32(int32(runtimeabi.WorkerSpanHeapV2SmallSpanBytes))
	smallAt := e.JzRel32()
	e.CmpRaxImm32(int32(runtimeabi.WorkerSpanHeapV2MediumSpanBytes))
	mediumAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	mappingAt := len(e.Buf)
	patchMemoryRuntimeJump(e, smallAt, mappingAt)
	patchMemoryRuntimeJump(e, mediumAt, mappingAt)
	e.MovMem64RbpDispRax(workerMaintenanceLocalSpanMapping)
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectRequestedBytesOffset)
	e.TestRaxRax()
	blockAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, blockAt, len(e.Buf))
	e.CmpRaxImm32(int32(runtimeabi.WorkerSpanHeapV2SpanMaxBytes))
	blockBoundAt := emitAllocateJbeRel32(e)
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, blockBoundAt, len(e.Buf))
	e.MovMem64RbpDispRax(workerMaintenanceLocalSpanBlockSize)
	e.AddRaxImm32(int32(runtimeabi.WorkerSpanHeapV2Alignment - 1))
	e.Emit(0x48, 0x83, 0xe0, 0xf0)
	e.MovMem64RbpDispRax(workerMaintenanceLocalSpanStride)
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectUsableBytesOffset)
	e.TestRaxRax()
	countAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, countAt, len(e.Buf))
	e.CmpRaxImm32(linuxX64MemorySpanBlockRecordsPerSpan)
	countBoundAt := emitAllocateJbeRel32(e)
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, countBoundAt, len(e.Buf))
	e.MovMem64RbpDispRax(workerMaintenanceLocalSpanBlockCount)
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectTokenOffset)
	e.MovMem64RbpDispRax(workerMaintenanceLocalSpanBlockTable)
	emitMaintenanceValidateSpanShape(e)
	emitMaintenanceValidateSpanTable(e)
	emitMaintenanceLocateSpanRecord(e)

	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanRecord)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.MovEdxEax()
	e.CmpEdxImm32(int32(linuxX64MemoryDirectStateRemotePending))
	stateAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, stateAt, len(e.Buf))
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	// The producer authenticated the exact span epoch and block generation
	// before its REMOTE_PENDING CAS. The queue record retains only the block
	// generation; it is independent of the span header epoch.
	e.TestRaxRax()
	generationAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))

	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanRecord)
	e.AddRaxImm32(linuxX64MemorySpanRequestedTableOffset)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.TestRaxRax()
	requestedAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, requestedAt, len(e.Buf))
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalSpanBlockSize)
	e.Emit(0x48, 0x39, 0xd0)
	requestedBoundAt := emitAllocateJbeRel32(e)
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, requestedBoundAt, len(e.Buf))
	e.MovMem64RbpDispRax(workerMaintenanceLocalRequested)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanBlockSize)
	e.MovMem64RbpDispRax(workerMaintenanceLocalUsable)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanRecord)
	e.AddRaxImm32(linuxX64MemorySpanDomainTableOffset)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.TestRaxRax()
	domainAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, domainAt, len(e.Buf))
	e.MovMem64RbpDispRax(workerMaintenanceLocalDomain)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanRecord)
	e.AddRaxImm32(linuxX64MemorySpanAuthorityTableOffset)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.TestRaxRax()
	authorityAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, authorityAt, len(e.Buf))
	e.MovMem64RbpDispRax(workerMaintenanceLocalAuthority)

	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanBlockSize)
	e.Emit(0x48, 0xc1, 0xe8, 0x04)
	e.AddRaxImm32(-1)
	e.Emit(0x48, 0x83, 0xe0, 0x07)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalCursor)
	e.Emit(0x48, 0x39, 0xd0)
	laneAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, laneAt, len(e.Buf))
	emitMaintenanceRequireLoadedNodeCounters(e)
}

func emitMaintenanceValidateSpanShape(e *x64.Emitter) {
	classPatches := make([]int, 0, len(runtimeabi.WorkerSpanHeapV2SizeClasses()))
	for index, sizeClass := range runtimeabi.WorkerSpanHeapV2SizeClasses() {
		e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanBlockSize)
		e.CmpRaxImm32(int32(sizeClass))
		nextAt := e.JnzRel32()
		e.MovEaxImm32(uint32(index))
		e.MovMem64RbpDispRax(workerMaintenanceLocalSpanClassIndex)
		classPatches = append(classPatches, e.JmpRel32())
		patchMemoryRuntimeJump(e, nextAt, len(e.Buf))
	}
	emitWorkerRemoteFatal(e)
	classAt := len(e.Buf)
	for _, at := range classPatches {
		patchMemoryRuntimeJump(e, at, classAt)
	}
	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanBlockSize)
	e.CmpRaxImm32(int32(runtimeabi.WorkerSpanHeapV2SmallMaxBytes))
	mediumAt := emitAllocateJaRel32(e)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanMapping)
	e.CmpRaxImm32(int32(runtimeabi.WorkerSpanHeapV2SmallSpanBytes))
	smallMappingAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, mediumAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanMapping)
	e.CmpRaxImm32(int32(runtimeabi.WorkerSpanHeapV2MediumSpanBytes))
	mediumMappingAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	mappingAt := len(e.Buf)
	patchMemoryRuntimeJump(e, smallMappingAt, mappingAt)
	patchMemoryRuntimeJump(e, mediumMappingAt, mappingAt)
	// A span holds floor(span_bytes / stride) blocks, exactly as the allocator
	// derives the count. Most classes leave a short unused tail (640-byte
	// blocks in a 64 KiB span leave 256 bytes), so the quotient is the whole
	// proof: demanding an exact division would make those classes unfreeable.
	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanMapping)
	e.Emit(0x4c, 0x8b, 0x8d)
	emitWorkerUint32(e, int(workerMaintenanceLocalSpanStride))
	e.XorEdxEdx()
	e.DivR9()
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalSpanBlockCount)
	e.Emit(0x48, 0x39, 0xd0)
	countAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, countAt, len(e.Buf))
}

func emitMaintenanceLookupMetadataForNode(e *x64.Emitter, span bool) {
	e.MovRaxFromRbpDisp(workerMaintenanceLocalRoot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRootPageMapArenaOffset)
	e.TestRaxRax()
	pageMapAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, pageMapAt, len(e.Buf))
	e.MovMem64RbpDispRax(workerMaintenanceLocalPageBase)
	for _, shift := range []byte{36, 24, 12} {
		e.MovRaxFromRbpDisp(workerMaintenanceLocalNode)
		e.Emit(0x48, 0xc1, 0xe8, shift)
		e.Emit(0x48, 0x25, 0xff, 0x0f, 0x00, 0x00)
		e.ShlRaxImm8(3)
		emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalPageBase)
		e.AddRaxRdx()
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(0)
		e.TestRaxRax()
		entryAt := e.JnzRel32()
		emitWorkerRemoteFatal(e)
		patchMemoryRuntimeJump(e, entryAt, len(e.Buf))
		e.MovMem64RbpDispRax(workerMaintenanceLocalPageBase)
	}
	e.MovRaxFromRbpDisp(workerMaintenanceLocalPageBase)
	e.MovMem64RbpDispRax(workerMaintenanceLocalMetadata)
	e.MovRdxRax()
	e.MovRaxFromRbpDisp(workerMaintenanceLocalRoot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDirectMetadataOffset)
	e.TestRaxRax()
	metadataArenaAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, metadataArenaAt, len(e.Buf))
	e.Emit(0x48, 0x39, 0xc2)
	metadataStartAt := e.JaeRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, metadataStartAt, len(e.Buf))
	e.Emit(0x48, 0x29, 0xc2)
	e.Emit(0x48, 0xf7, 0xc2, 0x3f, 0, 0, 0)
	metadataAlignedAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, metadataAlignedAt, len(e.Buf))
	e.Emit(0x48, 0x89, 0xd1)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalRoot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDirectIssuedOffset)
	e.ShlRaxImm8(linuxX64MemoryDirectMetadataSlotShift)
	e.Emit(0x48, 0x39, 0xc1)
	metadataEndAt := emitWorkerJbRel32(e)
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, metadataEndAt, len(e.Buf))

	e.MovRaxFromRbpDisp(workerMaintenanceLocalMetadata)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x25)
	emitWorkerUint32(
		e,
		int(linuxX64MemoryMetadataKindMask|linuxX64MemoryMetadataStateMask),
	)
	want := linuxX64MemoryDirectStateRemotePending
	if span {
		want = linuxX64MemoryMetadataKindSpan | linuxX64MemorySpanStateActive
	}
	e.CmpEaxImm32(int32(want))
	stateAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, stateAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectOwnerRouteHandleOffset)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalHandle)
	e.Emit(0x48, 0x39, 0xd0)
	ownerAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, ownerAt, len(e.Buf))
}

func emitMaintenanceValidateSpanTable(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(workerMaintenanceLocalRoot)
	e.MovRdiRax()
	e.MovRdxFromRdiDisp(linuxX64MemoryRootSpanBlockArenaOffset)
	e.TestRdxRdx()
	arenaAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, arenaAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanBlockTable)
	e.Emit(0x48, 0x39, 0xd0)
	startAt := e.JaeRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, startAt, len(e.Buf))
	e.Emit(0x48, 0x29, 0xd0)
	e.Emit(0x48, 0xf7, 0xc0, 0xff, 0x7f, 0, 0)
	alignedAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	e.MovRdxRax()
	e.MovRaxFromRbpDisp(workerMaintenanceLocalRoot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRootSpanIssuedOffset)
	e.ShlRaxImm8(linuxX64MemorySpanBlockSlotShift)
	e.Emit(0x48, 0x39, 0xc2)
	endAt := emitWorkerJbRel32(e)
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, endAt, len(e.Buf))
}

func emitMaintenanceLocateSpanRecord(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(workerMaintenanceLocalNode)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalSpanBase)
	e.Emit(0x48, 0x39, 0xd0)
	startAt := e.JaeRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, startAt, len(e.Buf))
	e.Emit(0x48, 0x29, 0xd0)
	e.MovRcxRax()
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalSpanMapping)
	e.Emit(0x48, 0x39, 0xd1)
	endAt := emitWorkerJbRel32(e)
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, endAt, len(e.Buf))
	e.Emit(0x4c, 0x8b, 0x8d)
	emitWorkerUint32(e, int(workerMaintenanceLocalSpanStride))
	e.XorEdxEdx()
	e.DivR9()
	e.TestEdxEdx()
	exactAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, exactAt, len(e.Buf))
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalSpanBlockCount)
	e.Emit(0x48, 0x39, 0xd0)
	indexAt := emitWorkerJbRel32(e)
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, indexAt, len(e.Buf))
	e.ShlRaxImm8(linuxX64MemorySpanBlockRecordShift)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalSpanBlockTable)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(workerMaintenanceLocalSpanRecord)
}

func emitMaintenanceRequireLoadedNodeCounters(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(workerMaintenanceLocalLane)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteLaneCountOffset)
	e.TestRaxRax()
	countAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, countAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteLaneLogicalBytesOffset)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalRequested)
	e.Emit(0x48, 0x39, 0xd0)
	bytesAt := e.JaeRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, bytesAt, len(e.Buf))
}

func emitMaintenanceReclaimSpanNode(ctx maintenanceRuntimeEmitterV1) {
	e := ctx.e
	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanBlockTable)
	e.MovMem64RbpDispRax(workerMaintenanceLocalSpanCursor)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanBlockCount)
	e.ShlRaxImm8(linuxX64MemorySpanBlockRecordShift)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalSpanBlockTable)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(workerMaintenanceLocalSpanEnd)
	loopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanCursor)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalSpanEnd)
	e.Emit(0x48, 0x39, 0xd0)
	emptyAt := e.JaeRel32()
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalSpanRecord)
	e.Emit(0x48, 0x39, 0xd0)
	skipAt := e.JzRel32()
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(0)
	e.TestEaxEax()
	occupiedAt := e.JnzRel32()
	patchMemoryRuntimeJump(e, skipAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanCursor)
	e.AddRaxImm32(linuxX64MemorySpanBlockRecordBytes)
	e.MovMem64RbpDispRax(workerMaintenanceLocalSpanCursor)
	loopNextAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, loopNextAt, loopAt)

	patchMemoryRuntimeJump(e, emptyAt, len(e.Buf))
	emitMaintenanceReclaimEmptySpan(ctx)
	spanReadyAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, occupiedAt, len(e.Buf))
	patchMemoryRuntimeJump(e, spanReadyAt, len(e.Buf))

	emitMaintenanceCommitLoadedNode(e)
	emitMaintenanceDebitDomain(e)
	emitMaintenanceDebitRemoteCounters(e)
	emitTelemetryRemoteDrainAt(
		e,
		true,
		workerMaintenanceLocalRoot,
		workerMaintenanceLocalTLS,
		workerMaintenanceLocalRequested,
		workerMaintenanceLocalSpanBlockSize,
		workerMaintenanceLocalSpanClassIndex,
	)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanRecord)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.ShlRaxImm8(32)
	e.MovMem64RdiDispRax(0)
	for _, offset := range []int32{
		linuxX64MemorySpanRequestedTableOffset,
		linuxX64MemorySpanDomainTableOffset,
		linuxX64MemorySpanAuthorityTableOffset,
	} {
		e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanRecord)
		e.AddRaxImm32(offset)
		e.MovRdiRax()
		e.XorEaxEax()
		e.MovMem64RdiDispRax(0)
	}
}

func emitMaintenanceReclaimEmptySpan(ctx maintenanceRuntimeEmitterV1) {
	e := ctx.e
	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanClassIndex)
	e.ShlRaxImm8(2)
	e.AddRaxImm32(linuxX64MemorySpanCacheCountsOffset)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalShard)
	e.AddRaxRdx()
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(0)
	e.CmpEaxImm32(linuxX64MemorySpanCacheMaxPerClass)
	rejected := []int{e.JaeRel32()}
	e.MovRaxFromRbpDisp(workerMaintenanceLocalShard)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemorySpanCacheBytesOffset)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalSpanMapping)
	e.AddRaxRdx()
	rejected = append(rejected, e.JbRel32())
	e.CmpRaxImm32(linuxX64MemorySpanCacheMaxBytes)
	rejected = append(rejected, emitAllocateJaRel32(e))
	e.MovMem64RbpDispRax(workerMaintenanceLocalCacheShardBytesNew)
	rejected = append(
		rejected,
		emitMemoryCacheTryReserve(
			e,
			workerMaintenanceLocalRoot,
			workerMaintenanceLocalSpanMapping,
			workerMaintenanceLocalCacheBytesNew,
			workerMaintenanceLocalCacheMappingsNew,
			func() { emitWorkerRemoteFatal(e) },
		)...,
	)

	emitMaintenanceSpanCacheSyscalls(ctx)
	emitMemoryCachePublishReservationPeaks(
		e,
		workerMaintenanceLocalRoot,
		workerMaintenanceLocalCacheBytesNew,
		workerMaintenanceLocalCacheMappingsNew,
	)

	e.MovRaxFromRbpDisp(workerMaintenanceLocalShard)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(workerMaintenanceLocalCacheShardBytesNew)
	e.MovMem64RdiDispRax(linuxX64MemorySpanCacheBytesOffset)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanClassIndex)
	e.ShlRaxImm8(2)
	e.AddRaxImm32(linuxX64MemorySpanCacheCountsOffset)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalShard)
	e.AddRaxRdx()
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(0)
	e.AddRaxImm32(1)
	e.MovMem32RdiDispEax(0)
	emitMaintenancePublishSpanState(e, linuxX64MemorySpanStateDecommitted)
	emitTelemetryRemoteMappingTransitionAt(
		e,
		true,
		true,
		workerMaintenanceLocalRoot,
		workerMaintenanceLocalTLS,
		workerMaintenanceLocalSpanMapping,
		workerMaintenanceLocalSpanClassIndex,
	)
	doneAt := e.JmpRel32()

	rejectedAt := len(e.Buf)
	for _, at := range rejected {
		patchMemoryRuntimeJump(e, at, rejectedAt)
	}
	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanBase)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanMapping)
	e.MovRsiRax()
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	unmappedAt := e.JgeRel32()
	emitMaintenanceOSErrorFatal(ctx)
	patchMemoryRuntimeJump(e, unmappedAt, len(e.Buf))
	emitMaintenanceCommitLoadedNode(e)
	emitMemoryCacheRecordRejection(e, workerMaintenanceLocalRoot)
	emitMemoryCacheRecordEviction(e, workerMaintenanceLocalRoot)
	emitMaintenancePublishSpanState(e, linuxX64MemorySpanStateEvicted)
	emitTelemetryRemoteMappingTransitionAt(
		e,
		true,
		false,
		workerMaintenanceLocalRoot,
		workerMaintenanceLocalTLS,
		workerMaintenanceLocalSpanMapping,
		workerMaintenanceLocalSpanClassIndex,
	)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

func emitMaintenanceSpanCacheSyscalls(ctx maintenanceRuntimeEmitterV1) {
	e := ctx.e
	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanBase)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanMapping)
	e.MovRsiRax()
	e.MovEdxImm32(4)
	e.MovEaxImm32(linuxSysMadvise)
	e.Syscall()
	e.TestRaxRax()
	advisedAt := e.JgeRel32()
	emitMaintenanceRollbackCacheReservation(
		e, workerMaintenanceLocalSpanMapping,
	)
	emitMaintenanceOSErrorFatal(ctx)
	patchMemoryRuntimeJump(e, advisedAt, len(e.Buf))

	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanBase)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(workerMaintenanceLocalSpanMapping)
	e.MovRsiRax()
	e.XorEdxEdx()
	e.MovEaxImm32(linuxSysMprotect)
	e.Syscall()
	e.TestRaxRax()
	protectedAt := e.JgeRel32()
	emitMaintenanceRestoreLoadedNodeNext(e)
	emitMaintenanceRollbackCacheReservation(
		e, workerMaintenanceLocalSpanMapping,
	)
	emitMaintenanceOSErrorFatal(ctx)
	patchMemoryRuntimeJump(e, protectedAt, len(e.Buf))
	emitMaintenanceCommitLoadedNode(e)
}

func emitMaintenancePublishSpanState(e *x64.Emitter, state uint32) {
	e.MovRaxFromRbpDisp(workerMaintenanceLocalMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x0d)
	emitWorkerUint32(e, int(linuxX64MemoryMetadataKindSpan|state))
	e.MovMem64RdiDispRax(linuxX64MemoryDirectControlOffset)
}

func emitMaintenanceFinishSweep(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(workerMaintenanceLocalTLS)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerParkEpochOffset)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalParkStart)
	e.Emit(0x48, 0x39, 0xd0)
	epochSameAt := e.JzRel32()
	emitMaintenanceMarkMore(e)
	patchMemoryRuntimeJump(e, epochSameAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerMaintenanceLocalRoute)
	e.MovRdiRax()
	for _, offset := range []int32{
		linuxX64MemoryRemoteRoutePendingCountOffset,
		linuxX64MemoryRemoteRoutePendingLogicalOffset,
	} {
		e.MovRaxFromRdiDisp(offset)
		e.TestRaxRax()
		zeroAt := e.JzRel32()
		emitMaintenanceMarkMore(e)
		patchMemoryRuntimeJump(e, zeroAt, len(e.Buf))
	}
	e.MovRaxFromRbpDisp(workerMaintenanceLocalSawMore)
	e.TestRaxRax()
	skipClearAt := e.JnzRel32()
	emitMaintenanceClearDueIfStillEmpty(e)
	patchMemoryRuntimeJump(e, skipClearAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerMaintenanceLocalShard)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteShardDrainEpochOffset)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalStartDrainEpoch)
	e.Emit(0x48, 0x29, 0xd0)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalDrained)
	e.Emit(0x48, 0x39, 0xd0)
	deltaAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, deltaAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerMaintenanceLocalSawMore)
	e.TestRaxRax()
	moreAt := e.JnzRel32()
	e.MovEaxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusOK))
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalDrained)
	e.Leave()
	e.Ret()
	patchMemoryRuntimeJump(e, moreAt, len(e.Buf))
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalDrained)
	e.MovRaxImm64(uint64(1) << 32)
	e.Emit(0x48, 0x09, 0xc2)
	e.MovEaxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusOK))
	e.Leave()
	e.Ret()
}

func emitMaintenanceClearDueIfStillEmpty(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(workerMaintenanceLocalTLS)
	e.MovRdiRax()
	e.AddRdiImm32(linuxX64MemoryWorkerMaintenanceFlagsOffset)
	clearRetryAt := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	e.MovR8Rax()
	e.Emit(0x49, 0x83, 0xe0, 0xfe) // and r8, ^MAINTENANCE_DUE
	e.LockCmpxchgMem64RdiPtrR8()
	clearedAt := e.JzRel32()
	e.Emit(0xf3, 0x90)
	clearRetryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, clearRetryJumpAt, clearRetryAt)
	patchMemoryRuntimeJump(e, clearedAt, len(e.Buf))

	racePatches := make([]int, 0, linuxX64MemoryRemoteLaneCount*5+4)
	for lane := int32(0); lane < linuxX64MemoryRemoteLaneCount; lane++ {
		e.MovRaxFromRbpDisp(workerMaintenanceLocalShard)
		e.AddRaxImm32(
			linuxX64MemoryRemoteShardLanesOffset +
				lane*linuxX64MemoryRemoteLaneBytes,
		)
		e.MovRdiRax()
		e.AddRaxImm32(linuxX64MemoryRemoteLaneStubOffset)
		e.MovR8Rax()
		for _, offset := range []int32{
			linuxX64MemoryRemoteLaneHeadOffset,
			linuxX64MemoryRemoteLaneTailOffset,
		} {
			e.MovRaxFromRdiDisp(offset)
			e.Emit(0x4c, 0x39, 0xc0)
			racePatches = append(racePatches, e.JnzRel32())
		}
		for _, offset := range []int32{
			linuxX64MemoryRemoteLaneCountOffset,
			linuxX64MemoryRemoteLaneLogicalBytesOffset,
			linuxX64MemoryRemoteLaneStubNextOffset,
		} {
			e.MovRaxFromRdiDisp(offset)
			e.TestRaxRax()
			racePatches = append(racePatches, e.JnzRel32())
		}
	}
	e.MovRaxFromRbpDisp(workerMaintenanceLocalRoute)
	e.MovRdiRax()
	for _, offset := range []int32{
		linuxX64MemoryRemoteRoutePendingCountOffset,
		linuxX64MemoryRemoteRoutePendingLogicalOffset,
	} {
		e.MovRaxFromRdiDisp(offset)
		e.TestRaxRax()
		racePatches = append(racePatches, e.JnzRel32())
	}
	e.MovRaxFromRbpDisp(workerMaintenanceLocalTLS)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerParkEpochOffset)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalParkStart)
	e.Emit(0x48, 0x39, 0xd0)
	racePatches = append(racePatches, e.JnzRel32())
	stableAt := e.JmpRel32()

	raceAt := len(e.Buf)
	for _, at := range racePatches {
		patchMemoryRuntimeJump(e, at, raceAt)
	}
	e.MovRaxFromRbpDisp(workerMaintenanceLocalTLS)
	e.MovRdiRax()
	e.AddRdiImm32(linuxX64MemoryWorkerMaintenanceFlagsOffset)
	restoreRetryAt := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	e.MovR8Rax()
	e.Emit(0x49, 0x83, 0xc8, 0x01) // or r8, MAINTENANCE_DUE
	e.LockCmpxchgMem64RdiPtrR8()
	restoredAt := e.JzRel32()
	e.Emit(0xf3, 0x90)
	restoreRetryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, restoreRetryJumpAt, restoreRetryAt)
	patchMemoryRuntimeJump(e, restoredAt, len(e.Buf))
	emitMaintenanceMarkMore(e)
	patchMemoryRuntimeJump(e, stableAt, len(e.Buf))
}
