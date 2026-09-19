package memrt

import (
	"encoding/binary"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func emitMemoryRuntimeWorkerMaintenanceDrainV1(ctx maintenanceRuntimeEmitterV1) {
	emitMaintenanceDrainRoundRobin(ctx)
}

func emitMaintenanceValidateShard(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(workerMaintenanceLocalShard)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryRemoteShardDrainCursorOffset)
	e.CmpEaxImm32(linuxX64MemoryRemoteLaneCount - 1)
	cursorAt := emitAllocateJbeRel32(e)
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, cursorAt, len(e.Buf))
	e.MovEaxFromRdiDisp(linuxX64MemoryRemoteShardReservedOffset)
	e.TestEaxEax()
	reservedAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, reservedAt, len(e.Buf))
}

func emitMaintenanceLookupDirectMetadata(e *x64.Emitter) {
	emitMaintenanceLookupMetadataForNode(e, false)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectPayloadOffset)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalNode)
	e.Emit(0x48, 0x39, 0xd0)
	payloadAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, payloadAt, len(e.Buf))
	e.Emit(0x48, 0xf7, 0xc0, 0xff, 0x0f, 0, 0)
	alignedAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectRequestedBytesOffset)
	e.CmpRaxImm32(int32(runtimeabi.WorkerSpanHeapV2SpanMaxBytes))
	directAt := emitAllocateJaRel32(e)
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, directAt, len(e.Buf))
	emitAllocateMovRdxImm64(e, uint64(^uint64(0)>>1)-15)
	e.Emit(0x48, 0x39, 0xd0)
	boundedAt := emitAllocateJbeRel32(e)
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, boundedAt, len(e.Buf))
	e.MovMem64RbpDispRax(workerMaintenanceLocalRequested)
	e.AddRaxImm32(15)
	e.Emit(0x48, 0x83, 0xe0, 0xf0)
	e.MovRdxRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectUsableBytesOffset)
	e.Emit(0x48, 0x39, 0xd0)
	usableAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, usableAt, len(e.Buf))
	e.MovMem64RbpDispRax(workerMaintenanceLocalUsable)
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectDomainOffset)
	e.MovMem64RbpDispRax(workerMaintenanceLocalDomain)
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectAuthorityOffset)
	e.MovMem64RbpDispRax(workerMaintenanceLocalAuthority)
	emitMaintenanceRequireLoadedNodeCounters(e)
}

func emitMaintenanceReclaimDirectMapping(ctx maintenanceRuntimeEmitterV1) {
	e := ctx.e
	e.MovRaxFromRbpDisp(workerMaintenanceLocalUsable)
	e.CmpRaxImm32(linuxX64MemoryLargeCacheMaxBytes)
	rejected := []int{emitAllocateJaRel32(e)}
	e.MovRaxFromRbpDisp(workerMaintenanceLocalShard)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryLargeCacheCountOffset)
	e.CmpRaxImm32(linuxX64MemoryLargeCacheMaxCount)
	rejected = append(rejected, e.JaeRel32())
	e.MovRaxFromRdiDisp(linuxX64MemoryLargeCacheBytesOffset)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalUsable)
	e.AddRaxRdx()
	rejected = append(rejected, e.JbRel32())
	e.CmpRaxImm32(linuxX64MemoryLargeCacheMaxBytes)
	rejected = append(rejected, emitAllocateJaRel32(e))
	e.MovMem64RbpDispRax(workerMaintenanceLocalCacheShardBytesNew)
	rejected = append(
		rejected,
		emitMemoryCacheTryReserve(
			e,
			workerMaintenanceLocalRoot,
			workerMaintenanceLocalUsable,
			workerMaintenanceLocalCacheBytesNew,
			workerMaintenanceLocalCacheMappingsNew,
			func() { emitWorkerRemoteFatal(e) },
		)...,
	)

	// Reserve admission before the first raw syscall. A failed syscall can now
	// roll back every cache-current mutation while the queue still owns node.
	emitMaintenanceDirectCacheSyscalls(ctx)
	emitMemoryCachePublishReservationPeaks(
		e,
		workerMaintenanceLocalRoot,
		workerMaintenanceLocalCacheBytesNew,
		workerMaintenanceLocalCacheMappingsNew,
	)

	e.MovRaxFromRbpDisp(workerMaintenanceLocalShard)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(workerMaintenanceLocalCacheShardBytesNew)
	e.MovMem64RdiDispRax(linuxX64MemoryLargeCacheBytesOffset)
	e.MovRaxFromRdiDisp(linuxX64MemoryLargeCacheCountOffset)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(linuxX64MemoryLargeCacheCountOffset)
	emitMaintenancePublishDirectState(e, linuxX64MemoryDirectStateDecommitted)
	emitTelemetryRemoteMappingTransitionAt(
		e,
		false,
		true,
		workerMaintenanceLocalRoot,
		workerMaintenanceLocalTLS,
		workerMaintenanceLocalUsable,
		0,
	)
	doneAt := e.JmpRel32()

	rejectedAt := len(e.Buf)
	for _, at := range rejected {
		patchMemoryRuntimeJump(e, at, rejectedAt)
	}
	e.MovRaxFromRbpDisp(workerMaintenanceLocalNode)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(workerMaintenanceLocalUsable)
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
	emitMaintenancePublishDirectState(e, linuxX64MemoryDirectStateEvicted)
	emitTelemetryRemoteMappingTransitionAt(
		e,
		false,
		false,
		workerMaintenanceLocalRoot,
		workerMaintenanceLocalTLS,
		workerMaintenanceLocalUsable,
		0,
	)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

func emitMaintenanceDirectCacheSyscalls(ctx maintenanceRuntimeEmitterV1) {
	e := ctx.e
	e.MovRaxFromRbpDisp(workerMaintenanceLocalNode)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(workerMaintenanceLocalUsable)
	e.MovRsiRax()
	e.MovEdxImm32(4)
	e.MovEaxImm32(linuxSysMadvise)
	e.Syscall()
	e.TestRaxRax()
	advisedAt := e.JgeRel32()
	emitMaintenanceRollbackCacheReservation(e, workerMaintenanceLocalUsable)
	emitMaintenanceOSErrorFatal(ctx)
	patchMemoryRuntimeJump(e, advisedAt, len(e.Buf))

	e.MovRaxFromRbpDisp(workerMaintenanceLocalNode)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(workerMaintenanceLocalUsable)
	e.MovRsiRax()
	e.XorEdxEdx()
	e.MovEaxImm32(linuxSysMprotect)
	e.Syscall()
	e.TestRaxRax()
	protectedAt := e.JgeRel32()
	emitMaintenanceRestoreLoadedNodeNext(e)
	emitMaintenanceRollbackCacheReservation(e, workerMaintenanceLocalUsable)
	emitMaintenanceOSErrorFatal(ctx)
	patchMemoryRuntimeJump(e, protectedAt, len(e.Buf))
	emitMaintenanceCommitLoadedNode(e)
}

func emitMaintenanceRollbackCacheReservation(e *x64.Emitter, mappingBytesLocal int32) {
	emitMemoryCacheRemoveMapping(
		e,
		workerMaintenanceLocalRoot,
		mappingBytesLocal,
		func() { emitWorkerRemoteFatal(e) },
	)
}

func emitMaintenanceRestoreLoadedNodeNext(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(workerMaintenanceLocalNode)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(workerMaintenanceLocalNext)
	e.MovMem64RdiDispRax(0)
}

func emitMaintenanceResolveDomainSlot(e *x64.Emitter) {
	for _, local := range []int32{
		workerMaintenanceLocalDomain,
		workerMaintenanceLocalAuthority,
	} {
		e.MovRaxFromRbpDisp(local)
		e.TestRaxRax()
		nonzeroAt := e.JnzRel32()
		emitWorkerRemoteFatal(e)
		patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	}
	e.MovRaxFromRbpDisp(workerMaintenanceLocalDomain)
	e.MovEdxEax()
	e.TestEdxEdx()
	handleAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, handleAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerMaintenanceLocalAuthority)
	e.MovEcxEax()
	e.Emit(0x39, 0xca) // cmp edx, ecx
	ordinalAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, ordinalAt, len(e.Buf))
	// The process root domain owns no arena slot: it shares the root record and
	// keeps its accounting on the root counters alone. Every other lane
	// short-circuits the handle before resolving a child slot, and the drain
	// lane must do the same or it dereferences a domain arena that a
	// root-only program never creates.
	e.MovRaxFromRbpDisp(workerMaintenanceLocalDomain)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	childDomainAt := e.JnzRel32()
	e.XorEaxEax()
	e.MovMem64RbpDispRax(workerMaintenanceLocalDomainSlot)
	processDomainAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, childDomainAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerMaintenanceLocalDomain)
	e.MovEdxEax()
	e.MovEaxEdx()
	e.AddRaxImm32(-1)
	e.CmpRaxImm32(linuxX64MemoryDomainSlotCount - 1)
	boundedAt := emitAllocateJbeRel32(e)
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, boundedAt, len(e.Buf))
	e.ShlRaxImm8(linuxX64MemoryDomainSlotShift)
	e.AddRaxImm32(linuxX64MemoryDomainHeaderBytes)
	e.MovR8Rax()
	e.MovRaxFromRbpDisp(workerMaintenanceLocalRoot)
	e.MovRdiRax()
	e.MovRdxFromRdiDisp(linuxX64MemoryRootDomainArenaOffset)
	e.TestRdxRdx()
	arenaAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, arenaAt, len(e.Buf))
	e.Emit(0x4c, 0x89, 0xc0)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(workerMaintenanceLocalDomainSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainHandleOffset)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalDomain)
	e.Emit(0x48, 0x39, 0xd0)
	domainAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, domainAt, len(e.Buf))

	e.MovRaxFromRbpDisp(workerMaintenanceLocalDomainSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainControlOffset)
	e.MovRdxRax()
	e.Emit(0x48, 0xc1, 0xea, 0x20)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalDomain)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.Emit(0x48, 0x39, 0xd0)
	domainGenerationAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, domainGenerationAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerMaintenanceLocalDomainSlot)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainControlOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryDomainStateOpen))
	domainOpenAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemoryDomainStateClosing))
	domainClosingAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	domainReadyAt := len(e.Buf)
	patchMemoryRuntimeJump(e, domainOpenAt, domainReadyAt)
	patchMemoryRuntimeJump(e, domainClosingAt, domainReadyAt)
	patchMemoryRuntimeJump(e, processDomainAt, len(e.Buf))

	// The process allocator authority is the embedded root record, and the
	// arena slot of the same ordinal belongs to a child domain of a later
	// generation. Only the exact root handle selects the embedded record, so
	// the ordinal alone can never be the discriminator.
	e.MovRaxFromRbpDisp(workerMaintenanceLocalAuthority)
	e.MovEdxEax()
	e.TestEdxEdx()
	authorityOrdinalAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, authorityOrdinalAt, len(e.Buf))
	e.MovEaxEdx()
	e.AddRaxImm32(-1)
	e.CmpRaxImm32(linuxX64MemoryDomainSlotCount - 1)
	authorityBoundAt := emitAllocateJbeRel32(e)
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, authorityBoundAt, len(e.Buf))
	e.ShlRaxImm8(linuxX64MemoryAuthoritySlotShift)
	e.MovR8Rax()
	e.MovRaxFromRbpDisp(workerMaintenanceLocalRoot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRootProcessAllocatorAuthorityOffset)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalAuthority)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	nonprocessAt := e.JnzRel32()
	e.AddRdiImm32(linuxX64MemoryRootProcessAuthorityRecordOffset)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(workerMaintenanceLocalAuthoritySlot)
	authorityReadyAt := e.JmpRel32()

	patchMemoryRuntimeJump(e, nonprocessAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerMaintenanceLocalRoot)
	e.MovRdiRax()
	e.MovRdxFromRdiDisp(linuxX64MemoryRootAllocatorAuthorityArenaOffset)
	e.TestRdxRdx()
	authorityArenaAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, authorityArenaAt, len(e.Buf))
	e.Emit(0x4c, 0x89, 0xc0) // mov rax, slot byte offset
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(workerMaintenanceLocalAuthoritySlot)
	patchMemoryRuntimeJump(e, authorityReadyAt, len(e.Buf))

	e.MovRaxFromRbpDisp(workerMaintenanceLocalAuthoritySlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryAuthorityControlOffset)
	e.MovRdxRax()
	e.Emit(0x48, 0xc1, 0xea, 0x20)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalAuthority)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.Emit(0x48, 0x39, 0xd0)
	authorityGenerationAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, authorityGenerationAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerMaintenanceLocalAuthoritySlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryAuthorityDomainOffset)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalDomain)
	e.Emit(0x48, 0x39, 0xd0)
	authorityDomainAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, authorityDomainAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryAuthorityProviderABIOffset)
	emitDomainMovRdxImm64(e, uint64(2)<<32|2)
	e.Emit(0x48, 0x39, 0xd0)
	providerABIAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, providerABIAt, len(e.Buf))
	providerDigest := runtimeabi.MemoryRuntimeV2FullProviderDigest()
	for word := 0; word < 4; word++ {
		e.MovRaxFromRdiDisp(
			linuxX64MemoryAuthorityProviderDigestOffset + int32(word*8),
		)
		emitDomainMovRdxImm64(
			e,
			binary.LittleEndian.Uint64(providerDigest[word*8:(word+1)*8]),
		)
		e.Emit(0x48, 0x39, 0xd0)
		digestAt := e.JzRel32()
		emitWorkerRemoteFatal(e)
		patchMemoryRuntimeJump(e, digestAt, len(e.Buf))
	}
	e.MovRaxFromRbpDisp(workerMaintenanceLocalAuthoritySlot)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryAuthorityControlOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryAuthorityStateActive))
	authorityActiveAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, authorityActiveAt, len(e.Buf))
}

func emitMaintenancePrepareLoadedNodeAccounting(e *x64.Emitter) {
	emitMaintenanceResolveDomainSlot(e)
	// A zero slot marks the process root domain, which keeps no per-domain
	// counters to validate or debit.
	e.MovRaxFromRbpDisp(workerMaintenanceLocalDomainSlot)
	e.TestRaxRax()
	noDomainSlotAt := e.JzRel32()
	for _, field := range []struct {
		base   int32
		offset int32
		local  int32
		one    bool
	}{
		{
			workerMaintenanceLocalDomainSlot,
			linuxX64MemoryDomainRequestedBytesOffset,
			workerMaintenanceLocalRequested,
			false,
		},
		{
			workerMaintenanceLocalDomainSlot,
			linuxX64MemoryDomainUsableBytesOffset,
			workerMaintenanceLocalUsable,
			false,
		},
		{
			// live_bytes carries usable, the same value allocate credited.
			workerMaintenanceLocalDomainSlot,
			linuxX64MemoryDomainLiveBytesOffset,
			workerMaintenanceLocalUsable,
			false,
		},
		{workerMaintenanceLocalDomainSlot, linuxX64MemoryDomainLiveBlocksOffset, 0, true},
		{workerMaintenanceLocalDomainSlot, linuxX64MemoryDomainRemotePendingOffset, 0, true},
	} {
		emitMaintenanceRequireCounterAtLeast(
			e, field.base, field.offset, field.local, field.one,
		)
	}
	patchMemoryRuntimeJump(e, noDomainSlotAt, len(e.Buf))
	for _, field := range []struct {
		base   int32
		offset int32
		local  int32
		one    bool
	}{
		{
			workerMaintenanceLocalLane,
			linuxX64MemoryRemoteLaneLogicalBytesOffset,
			workerMaintenanceLocalRequested,
			false,
		},
		{workerMaintenanceLocalLane, linuxX64MemoryRemoteLaneCountOffset, 0, true},
		{
			workerMaintenanceLocalRoute,
			linuxX64MemoryRemoteRoutePendingLogicalOffset,
			workerMaintenanceLocalRequested,
			false,
		},
		{workerMaintenanceLocalRoute, linuxX64MemoryRemoteRoutePendingCountOffset, 0, true},
		{
			workerMaintenanceLocalRoot,
			linuxX64MemoryRootRemoteLogicalBytesOffset,
			workerMaintenanceLocalRequested,
			false,
		},
		{workerMaintenanceLocalRoot, linuxX64MemoryRootRemoteCountOffset, 0, true},
		{
			workerMaintenanceLocalRoute,
			linuxX64MemoryRemoteRouteOwnerLiveLogicalOffset,
			workerMaintenanceLocalRequested,
			false,
		},
		{workerMaintenanceLocalRoute, linuxX64MemoryRemoteRouteOwnerLiveCountOffset, 0, true},
		{
			workerMaintenanceLocalRoot,
			linuxX64MemoryRootLiveLogicalBytesOffset,
			workerMaintenanceLocalRequested,
			false,
		},
		{workerMaintenanceLocalRoot, linuxX64MemoryRootLiveCountOffset, 0, true},
	} {
		emitMaintenanceRequireCounterAtLeast(
			e, field.base, field.offset, field.local, field.one,
		)
	}
	for _, local := range []int32{
		workerMaintenanceLocalDrained,
		workerMaintenanceLocalRoundDrained,
	} {
		e.MovRaxFromRbpDisp(local)
		e.CmpRaxImm32(-1)
		capacityAt := e.JnzRel32()
		emitWorkerRemoteFatal(e)
		patchMemoryRuntimeJump(e, capacityAt, len(e.Buf))
	}
	e.MovRaxFromRbpDisp(workerMaintenanceLocalShard)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteShardDrainEpochOffset)
	e.CmpRaxImm32(-1)
	epochAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, epochAt, len(e.Buf))
}

func emitMaintenanceRequireCounterAtLeast(
	e *x64.Emitter,
	baseLocal int32,
	offset int32,
	amountLocal int32,
	one bool,
) {
	e.MovRaxFromRbpDisp(baseLocal)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(offset)
	if one {
		e.MovEdxImm32(1)
	} else {
		emitWorkerMovRdxFromRbpDisp(e, amountLocal)
	}
	e.Emit(0x48, 0x39, 0xd0) // cmp current, decrement
	enoughAt := e.JaeRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, enoughAt, len(e.Buf))
}

func emitMaintenanceDebitDomain(e *x64.Emitter) {
	// The process root domain resolves to a zero slot and carries its
	// accounting on the root counters alone.
	e.MovRaxFromRbpDisp(workerMaintenanceLocalDomainSlot)
	e.TestRaxRax()
	noDomainSlotAt := e.JzRel32()
	for _, field := range []struct {
		offset int32
		local  int32
	}{
		{linuxX64MemoryDomainRequestedBytesOffset, workerMaintenanceLocalRequested},
		{linuxX64MemoryDomainUsableBytesOffset, workerMaintenanceLocalUsable},
		{linuxX64MemoryDomainLiveBytesOffset, workerMaintenanceLocalUsable},
	} {
		e.MovRaxFromRbpDisp(workerMaintenanceLocalDomainSlot)
		e.MovRdiRax()
		e.AddRdiImm32(field.offset)
		emitMaintenanceAtomicSubLocalOrFatal(e, field.local)
	}
	for _, offset := range []int32{
		linuxX64MemoryDomainLiveBlocksOffset,
		linuxX64MemoryDomainRemotePendingOffset,
	} {
		e.MovRaxFromRbpDisp(workerMaintenanceLocalDomainSlot)
		e.MovRdiRax()
		e.AddRdiImm32(offset)
		emitMaintenanceAtomicSubOneOrFatal(e)
	}
	patchMemoryRuntimeJump(e, noDomainSlotAt, len(e.Buf))
}

func emitMaintenanceDebitRemoteCounters(e *x64.Emitter) {
	for _, field := range []struct {
		base   int32
		offset int32
		local  int32
		one    bool
	}{
		{
			workerMaintenanceLocalLane,
			linuxX64MemoryRemoteLaneLogicalBytesOffset,
			workerMaintenanceLocalRequested,
			false,
		},
		{workerMaintenanceLocalLane, linuxX64MemoryRemoteLaneCountOffset, 0, true},
		{
			workerMaintenanceLocalRoute,
			linuxX64MemoryRemoteRoutePendingLogicalOffset,
			workerMaintenanceLocalRequested,
			false,
		},
		{workerMaintenanceLocalRoute, linuxX64MemoryRemoteRoutePendingCountOffset, 0, true},
		{
			workerMaintenanceLocalRoot,
			linuxX64MemoryRootRemoteLogicalBytesOffset,
			workerMaintenanceLocalRequested,
			false,
		},
		{workerMaintenanceLocalRoot, linuxX64MemoryRootRemoteCountOffset, 0, true},
		{
			workerMaintenanceLocalRoute,
			linuxX64MemoryRemoteRouteOwnerLiveLogicalOffset,
			workerMaintenanceLocalRequested,
			false,
		},
		{workerMaintenanceLocalRoute, linuxX64MemoryRemoteRouteOwnerLiveCountOffset, 0, true},
		{
			workerMaintenanceLocalRoot,
			linuxX64MemoryRootLiveLogicalBytesOffset,
			workerMaintenanceLocalRequested,
			false,
		},
		{workerMaintenanceLocalRoot, linuxX64MemoryRootLiveCountOffset, 0, true},
	} {
		e.MovRaxFromRbpDisp(field.base)
		e.MovRdiRax()
		e.AddRdiImm32(field.offset)
		if field.one {
			emitMaintenanceAtomicSubOneOrFatal(e)
		} else {
			emitMaintenanceAtomicSubLocalOrFatal(e, field.local)
		}
	}
}

func emitMaintenancePublishDirectEvicted(e *x64.Emitter) {
	emitMaintenancePublishDirectState(e, linuxX64MemoryDirectStateEvicted)
}

func emitMaintenancePublishDirectState(e *x64.Emitter, state uint32) {
	e.MovRaxFromRbpDisp(workerMaintenanceLocalMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.ShlRaxImm8(32)
	e.AddRaxImm32(int32(state))
	e.MovMem64RdiDispRax(linuxX64MemoryDirectControlOffset)
}

func emitMaintenanceIncrementDrainEpoch(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(workerMaintenanceLocalShard)
	e.MovRdiRax()
	e.AddRdiImm32(linuxX64MemoryRemoteShardDrainEpochOffset)
	emitRemoteAtomicAddOneOrFatal(e)
}

func emitMaintenanceAtomicSubOneOrFatal(e *x64.Emitter) {
	retryAt := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	e.TestRaxRax()
	nonzeroAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	e.MovR8Rax()
	e.AddR8Imm32(-1)
	e.LockCmpxchgMem64RdiPtrR8()
	removedAt := e.JzRel32()
	e.Emit(0xf3, 0x90)
	retryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryJumpAt, retryAt)
	patchMemoryRuntimeJump(e, removedAt, len(e.Buf))
}

func emitMaintenanceAtomicSubLocalOrFatal(e *x64.Emitter, local int32) {
	emitWorkerMovRdxFromRbpDisp(e, local)
	e.TestRdxRdx()
	nonzeroAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	retryAt := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	e.Emit(0x48, 0x39, 0xd0) // cmp current, decrement
	enoughAt := e.JaeRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, enoughAt, len(e.Buf))
	e.MovR8Rax()
	e.Emit(0x49, 0x29, 0xd0) // sub r8, rdx
	e.LockCmpxchgMem64RdiPtrR8()
	removedAt := e.JzRel32()
	e.Emit(0xf3, 0x90)
	retryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryJumpAt, retryAt)
	patchMemoryRuntimeJump(e, removedAt, len(e.Buf))
}

func emitMaintenanceOSErrorFatal(ctx maintenanceRuntimeEmitterV1) {
	e := ctx.e
	e.MovEdiImm32(uint32(runtimeabi.MemoryRuntimeV2FatalRawWriteFD))
	relocationAt := e.LeaRsiRipDisp()
	*ctx.relocations = append(*ctx.relocations, tobj.Reloc{
		Kind: tobj.RelocRDataDisp32,
		At:   uint32(relocationAt),
	})
	e.MovEdxImm32(uint32(len(maintenanceOSErrorDiagnosticV1)))
	e.MovEaxImm32(linuxSysWrite)
	e.Syscall()
	e.MovEdiImm32(uint32(runtimeabi.MemoryRuntimeV2FatalExitCode))
	e.MovEaxImm32(linuxSysExitGroup)
	e.Syscall()
	e.Emit(0x0f, 0x0b)
}

func emitMaintenanceReturnAfterSweep(e *x64.Emitter, drained uint32) {
	morePatches := make([]int, 0, linuxX64MemoryRemoteLaneCount*2+2)
	corruptPatches := make([]int, 0, linuxX64MemoryRemoteLaneCount*3)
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
			morePatches = append(morePatches, e.JnzRel32())
		}
		for _, offset := range []int32{
			linuxX64MemoryRemoteLaneCountOffset,
			linuxX64MemoryRemoteLaneLogicalBytesOffset,
			linuxX64MemoryRemoteLaneStubNextOffset,
		} {
			e.MovRaxFromRdiDisp(offset)
			e.TestRaxRax()
			corruptPatches = append(corruptPatches, e.JnzRel32())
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
		morePatches = append(morePatches, e.JnzRel32())
	}
	emitMemoryWorkerMaintenanceReturn(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		uint64(drained),
	)
	moreOff := len(e.Buf)
	emitMemoryWorkerMaintenanceReturn(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		uint64(drained)|uint64(1)<<32,
	)
	corruptOff := len(e.Buf)
	emitWorkerRemoteFatal(e)
	for _, at := range morePatches {
		patchMemoryRuntimeJump(e, at, moreOff)
	}
	for _, at := range corruptPatches {
		patchMemoryRuntimeJump(e, at, corruptOff)
	}
}
