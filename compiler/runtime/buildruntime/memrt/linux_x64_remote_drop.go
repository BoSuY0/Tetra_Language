package memrt

import (
	"encoding/binary"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/runtime/runtimeabi"
)

// emitDropBeginRemoteOrContinue keeps the ordinary local drop path inline. A
// foreign drop reserves its exact route, publisher lease and accounting before
// the LIVE ownership CAS. It releases the registry lock but retains the domain
// operation pin for the adjacent drop_finish call.
func emitDropBeginRemoteOrContinue(ctx memoryRuntimeDropEmitter, span bool) {
	e := ctx.e
	emitDropLoadMetadataOwnerRoute(ctx)
	e.MovRaxFromRbpDisp(dropLocalCurrentTLS)
	emitRemoteMovRaxFromRaxDisp(e, linuxX64MemoryWorkerOwnerRouteHandleOffset)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalOwnerRouteHandle)
	e.Emit(0x48, 0x39, 0xd0) // cmp current route, owner route
	localAt := e.JzRel32()
	e.TestRaxRax()
	currentRouteAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, currentRouteAt, len(e.Buf))

	emitDropLoadOwnerRemoteRoute(ctx, true)
	emitDropAcquirePublisherSlot(ctx)
	emitDropAcquireRemotePublisherLease(ctx)
	emitDropLoadOwnerRemoteRoute(ctx, true)
	emitDropRevalidateRemoteAllocationAfterLease(ctx, span)
	emitDropCreditRemoteReservation(ctx)
	emitDropPublishRemoteLeasedState(ctx, span)
	emitDropIncrementCurrentDomainPending(ctx)
	if span {
		emitTelemetrySpanDropBegin(e)
	} else {
		emitTelemetryDirectDropBegin(e)
	}
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)
	emitDropReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)

	patchMemoryRuntimeJump(e, localAt, len(e.Buf))
	emitDropLoadOwnerRemoteRoute(ctx, false)
}

// emitDropMaybeRemote consumes only the state published by the matching
// foreign drop_begin. The queue path has no registry lock, wait, allocation or
// recoverable branch after the REMOTE_PENDING ownership CAS.
func emitDropMaybeRemote(ctx memoryRuntimeDropEmitter, span bool) {
	e := ctx.e
	emitDropLoadStateWordToRax(e, span)
	e.MovEdxEax()
	e.CmpEdxImm32(int32(
		linuxX64MemoryDirectStateDropping |
			linuxX64MemoryDirectStateRemoteLeased,
	))
	localAt := e.JnzRel32()

	emitWorkerReadBinding(e, dropLocalRoot, dropLocalCurrentTLS, ctx.hosted)
	fsAt := e.JgeRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, fsAt, len(e.Buf))
	emitDropValidateRemoteCurrent(ctx)
	emitDropLoadMetadataOwnerRoute(ctx)
	emitDropLoadOwnerRemoteRoute(ctx, true)
	emitDropRequirePublisherSlot(ctx)
	emitDropPublishRemotePendingState(ctx, span)
	// The matching begin pin plus this finish admission pin, but only when a
	// child domain was pinned at all: the process root domain keeps no
	// operation pin and has no resolved slot to release against.
	e.MovRaxFromRbpDisp(dropLocalDomainOperationAcquired)
	e.TestRaxRax()
	noDomainPinAt := e.JzRel32()
	e.MovEaxImm32(2)
	e.MovMem64RbpDispRax(dropLocalDomainOperationAcquired)
	patchMemoryRuntimeJump(e, noDomainPinAt, len(e.Buf))
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)

	emitDropSelectRemoteLane(ctx, span)
	emitDropEnqueueRemoteNode(ctx, span)
	emitDropReleaseRemotePublisherLease(ctx)
	emitDropClearPublisherSlotOrFatal(ctx)
	emitDropReleaseDomainOperation(ctx)
	emitDropReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)

	patchMemoryRuntimeJump(e, localAt, len(e.Buf))
	emitDropLoadMetadataOwnerRoute(ctx)
	emitDropLoadOwnerRemoteRoute(ctx, false)
}

func emitDropLoadMetadataOwnerRoute(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectOwnerRouteHandleOffset)
	e.TestRaxRax()
	handleAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, handleAt, len(e.Buf))
	e.MovMem64RbpDispRax(dropLocalOwnerRouteHandle)
}

func emitDropLoadOwnerRemoteRoute(
	ctx memoryRuntimeDropEmitter,
	requireForeign bool,
) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalOwnerRouteHandle)
	e.MovEdxEax()
	e.TestEdxEdx()
	handleAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, handleAt, len(e.Buf))
	e.CmpEdxImm32(linuxX64MemoryRemoteRouteCount)
	boundedAt := emitAllocateJbeRel32(e)
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, boundedAt, len(e.Buf))
	e.MovEaxEdx()
	e.AddRaxImm32(-1)
	e.ShlRaxImm8(linuxX64MemoryRemoteRouteShift)
	e.MovR8Rax()
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootRemoteArenaOffset)
	e.TestRdxRdx()
	arenaAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, arenaAt, len(e.Buf))
	e.MovMem64RbpDispRdx(dropLocalRemoteArena)
	e.Emit(0x4c, 0x89, 0xc0) // mov rax, route byte offset
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(dropLocalRemoteRoute)
	e.MovRdiRax()

	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteRouteWordOffset)
	emitDomainMovRdxImm64(e, linuxX64MemoryRemoteRouteReservedMask)
	e.Emit(0x48, 0x85, 0xd0)
	reservedAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, reservedAt, len(e.Buf))
	e.MovEdxEax()
	e.Emit(0x81, 0xe2)
	emitWorkerUint32(e, int(linuxX64MemoryRemoteRoutePublisherMask))
	e.CmpEdxImm32(63 << 2)
	publishersAt := emitAllocateJbeRel32(e)
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, publishersAt, len(e.Buf))
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalOwnerRouteHandle)
	e.Emit(0x48, 0xc1, 0xea, 0x20)
	e.Emit(0x48, 0x39, 0xd0)
	generationAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))

	e.MovRaxFromRbpDisp(dropLocalRemoteRoute)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteRouteOwnerTLSOffset)
	e.TestRaxRax()
	ownerTLSAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, ownerTLSAt, len(e.Buf))
	e.MovMem64RbpDispRax(dropLocalRemoteOwnerTLS)
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteRouteShardOffset)
	e.TestRaxRax()
	shardAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, shardAt, len(e.Buf))
	e.MovMem64RbpDispRax(dropLocalRemoteShard)

	// The route owns the sole shard selected by its slot ordinal.
	e.MovRaxFromRbpDisp(dropLocalOwnerRouteHandle)
	e.MovEdxEax()
	e.MovEaxEdx()
	e.AddRaxImm32(-1)
	e.ShlRaxImm8(linuxX64MemoryRemoteShardShift)
	e.AddRaxImm32(linuxX64MemoryRemoteOwnerRouteBytes)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalRemoteArena)
	e.AddRaxRdx()
	emitWorkerMovRdxFromRbpDisp(e, dropLocalRemoteShard)
	e.Emit(0x48, 0x39, 0xd0)
	shardIdentityAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, shardIdentityAt, len(e.Buf))

	e.MovRaxFromRbpDisp(dropLocalRemoteShard)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteShardRouteHandleOffset)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalOwnerRouteHandle)
	e.Emit(0x48, 0x39, 0xd0)
	shardHandleAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, shardHandleAt, len(e.Buf))
	digest := runtimeabi.MemoryRuntimeRemoteRouteLayoutDigestV1()
	for word := 0; word < 4; word++ {
		e.MovRaxFromRdiDisp(
			linuxX64MemoryRemoteShardDigestOffset + int32(word*8),
		)
		emitDomainMovRdxImm64(
			e,
			binary.LittleEndian.Uint64(digest[word*8:(word+1)*8]),
		)
		e.Emit(0x48, 0x39, 0xd0)
		digestAt := e.JzRel32()
		emitDropFatal(ctx, "MEMRT2008")
		patchMemoryRuntimeJump(e, digestAt, len(e.Buf))
	}

	// A foreign producer cannot acquire its own owner route.
	e.MovRaxFromRbpDisp(dropLocalCurrentTLS)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerIDOffset)
	e.TestRaxRax()
	producerAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, producerAt, len(e.Buf))
	e.MovR8Rax()
	e.MovRaxFromRbpDisp(dropLocalRemoteRoute)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteRoutePhysicalIDOffset)
	e.TestRaxRax()
	ownerAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, ownerAt, len(e.Buf))
	e.Emit(0x4c, 0x39, 0xc0)
	if requireForeign {
		foreignAt := e.JnzRel32()
		emitDropFatal(ctx, "MEMRT2008")
		patchMemoryRuntimeJump(e, foreignAt, len(e.Buf))
	} else {
		ownerAt := e.JzRel32()
		emitDropFatal(ctx, "MEMRT2008")
		patchMemoryRuntimeJump(e, ownerAt, len(e.Buf))
	}
}

func emitDropDebitOwnerLive(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	emitDropLoadMetadataOwnerRoute(ctx)
	emitDropLoadOwnerRemoteRoute(ctx, false)
	for _, field := range []struct {
		base   int32
		offset int32
		one    bool
	}{
		{dropLocalRemoteRoute, linuxX64MemoryRemoteRouteOwnerLiveLogicalOffset, false},
		{dropLocalRemoteRoute, linuxX64MemoryRemoteRouteOwnerLiveCountOffset, true},
		{dropLocalRoot, linuxX64MemoryRootLiveLogicalBytesOffset, false},
		{dropLocalRoot, linuxX64MemoryRootLiveCountOffset, true},
	} {
		e.MovRaxFromRbpDisp(field.base)
		e.MovRdiRax()
		e.AddRdiImm32(field.offset)
		if field.one {
			emitDropAtomicSubOneOrFatal(ctx)
		} else {
			emitDropAtomicSubLocalOrFatal(ctx, dropLocalRequested)
		}
	}
}

func emitDropAtomicSubOneOrFatal(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxImm64(^uint64(0))
	e.MovR8Rax()
	e.LockXaddMem64RdiPtrR8()
	e.Emit(0x4d, 0x85, 0xc0)
	nonzeroAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
}

func emitDropAtomicSubLocalOrFatal(
	ctx memoryRuntimeDropEmitter,
	local int32,
) {
	e := ctx.e
	e.MovRaxFromRbpDisp(local)
	e.TestRaxRax()
	nonzeroAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	e.MovRdxRax()
	e.Emit(0x48, 0xf7, 0xd8) // neg rax
	e.MovR8Rax()
	e.LockXaddMem64RdiPtrR8()
	e.Emit(0x49, 0x39, 0xd0) // cmp prior value, decrement
	enoughAt := e.JaeRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, enoughAt, len(e.Buf))
}

func emitDropAcquirePublisherSlot(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalCurrentTLS)
	e.MovRdiRax()
	e.AddRdiImm32(linuxX64MemoryWorkerPublisherRouteOffset)
	e.XorEaxEax()
	emitWorkerMovRdxFromRbpDisp(e, dropLocalOwnerRouteHandle)
	e.MovR8Rdx()
	e.LockCmpxchgMem64RdiPtrR8()
	acquiredAt := e.JzRel32()
	emitDropReleaseDomainOperation(ctx)
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)
	emitDropReturn(e, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, acquiredAt, len(e.Buf))
}

func emitDropAcquireRemotePublisherLease(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	retryAt := len(e.Buf)
	e.MovRaxFromRbpDisp(dropLocalRemoteRoute)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteRouteWordOffset)
	emitDomainMovRdxImm64(e, linuxX64MemoryRemoteRouteReservedMask)
	e.Emit(0x48, 0x85, 0xd0)
	reservedAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, reservedAt, len(e.Buf))
	e.MovEdxEax()
	e.Emit(0x83, 0xe2, 0x03)
	e.CmpEdxImm32(int32(linuxX64MemoryRemoteRouteStateOpen))
	openAt := e.JzRel32()
	emitDropClearPublisherSlotOrFatal(ctx)
	emitDropReleaseDomainOperation(ctx)
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)
	emitDropReturn(e, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, openAt, len(e.Buf))
	e.MovEdxEax()
	e.Emit(0x81, 0xe2, 0xfc, 0x01, 0x00, 0x00)
	e.CmpEdxImm32(63 << 2)
	validPublishersAt := emitAllocateJbeRel32(e)
	emitDropClearPublisherSlotOrFatal(ctx)
	emitDropReleaseDomainOperation(ctx)
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, validPublishersAt, len(e.Buf))
	e.CmpEdxImm32(63 << 2)
	capacityAt := e.JnzRel32()
	emitDropClearPublisherSlotOrFatal(ctx)
	emitDropReleaseDomainOperation(ctx)
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, capacityAt, len(e.Buf))
	e.MovR8Rax()
	e.AddR8Imm32(4)
	e.LockCmpxchgMem64RdiPtrR8()
	acquiredAt := e.JzRel32()
	e.Emit(0xf3, 0x90)
	retryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryJumpAt, retryAt)
	patchMemoryRuntimeJump(e, acquiredAt, len(e.Buf))
}

func emitDropCreditRemoteReservation(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	rootCountFailures := make([]int, 0, 2)
	rootBytesFailures := make([]int, 0, 2)
	routeCountFailures := make([]int, 0, 2)
	routeBytesFailures := make([]int, 0, 2)

	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.AddRdiImm32(linuxX64MemoryRootRemoteCountOffset)
	e.MovR8dImm32(1)
	e.LockXaddMem64RdiPtrR8()
	rootCountNoOverflowAt := e.JaeRel32()
	rootCountFailures = append(rootCountFailures, e.JmpRel32())
	patchMemoryRuntimeJump(e, rootCountNoOverflowAt, len(e.Buf))
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootLiveCountOffset)
	e.Emit(0x49, 0x39, 0xc0) // cmp prior remote count, live count
	rootCountBoundAt := emitWorkerJbRel32(e)
	rootCountFailures = append(rootCountFailures, e.JmpRel32())
	patchMemoryRuntimeJump(e, rootCountBoundAt, len(e.Buf))

	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.AddRdiImm32(linuxX64MemoryRootRemoteLogicalBytesOffset)
	emitDropCreditRemoteBytes(
		ctx,
		dropLocalRoot,
		linuxX64MemoryRootLiveLogicalBytesOffset,
		&rootBytesFailures,
	)

	e.MovRaxFromRbpDisp(dropLocalRemoteRoute)
	e.MovRdiRax()
	e.AddRdiImm32(linuxX64MemoryRemoteRoutePendingCountOffset)
	e.MovR8dImm32(1)
	e.LockXaddMem64RdiPtrR8()
	routeCountNoOverflowAt := e.JaeRel32()
	routeCountFailures = append(routeCountFailures, e.JmpRel32())
	patchMemoryRuntimeJump(e, routeCountNoOverflowAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalRemoteRoute)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteRouteOwnerLiveCountOffset)
	e.Emit(0x49, 0x39, 0xc0) // cmp prior remote count, owner-live count
	routeCountBoundAt := emitWorkerJbRel32(e)
	routeCountFailures = append(routeCountFailures, e.JmpRel32())
	patchMemoryRuntimeJump(e, routeCountBoundAt, len(e.Buf))

	e.MovRaxFromRbpDisp(dropLocalRemoteRoute)
	e.MovRdiRax()
	e.AddRdiImm32(linuxX64MemoryRemoteRoutePendingLogicalOffset)
	emitDropCreditRemoteBytes(
		ctx,
		dropLocalRemoteRoute,
		linuxX64MemoryRemoteRouteOwnerLiveLogicalOffset,
		&routeBytesFailures,
	)
	successAt := e.JmpRel32()

	routeBytesRollbackAt := len(e.Buf)
	for _, at := range routeBytesFailures {
		patchMemoryRuntimeJump(e, at, routeBytesRollbackAt)
	}
	emitDropRollbackRemoteBytes(
		ctx,
		dropLocalRemoteRoute,
		linuxX64MemoryRemoteRoutePendingLogicalOffset,
	)
	routeCountRollbackAt := len(e.Buf)
	for _, at := range routeCountFailures {
		patchMemoryRuntimeJump(e, at, routeCountRollbackAt)
	}
	emitDropRollbackRemoteCount(
		ctx,
		dropLocalRemoteRoute,
		linuxX64MemoryRemoteRoutePendingCountOffset,
	)
	rootBytesRollbackAt := len(e.Buf)
	for _, at := range rootBytesFailures {
		patchMemoryRuntimeJump(e, at, rootBytesRollbackAt)
	}
	emitDropRollbackRemoteBytes(ctx, dropLocalRoot, linuxX64MemoryRootRemoteLogicalBytesOffset)
	rootCountRollbackAt := len(e.Buf)
	for _, at := range rootCountFailures {
		patchMemoryRuntimeJump(e, at, rootCountRollbackAt)
	}
	emitDropRollbackRemoteCount(ctx, dropLocalRoot, linuxX64MemoryRootRemoteCountOffset)
	emitDropReleaseRemotePublisherLease(ctx)
	emitDropClearPublisherSlotOrFatal(ctx)
	emitDropReleaseDomainOperation(ctx)
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, successAt, len(e.Buf))
}

func emitDropCreditRemoteBytes(
	ctx memoryRuntimeDropEmitter,
	boundBase int32,
	boundOffset int32,
	failures *[]int,
) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalRequested)
	e.TestRaxRax()
	nonzeroAt := e.JnzRel32()
	*failures = append(*failures, e.JmpRel32())
	patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	e.MovR8Rax()
	e.LockXaddMem64RdiPtrR8()
	noOverflowAt := e.JaeRel32()
	*failures = append(*failures, e.JmpRel32())
	patchMemoryRuntimeJump(e, noOverflowAt, len(e.Buf))
	e.Emit(0x4c, 0x89, 0xc0) // mov rax, prior remote bytes
	emitWorkerMovRdxFromRbpDisp(e, dropLocalRequested)
	e.AddRaxRdx()
	e.MovR8Rax()
	e.MovRaxFromRbpDisp(boundBase)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(boundOffset)
	e.Emit(0x49, 0x39, 0xc0) // cmp new remote bytes, live bound
	boundAt := emitAllocateJbeRel32(e)
	*failures = append(*failures, e.JmpRel32())
	patchMemoryRuntimeJump(e, boundAt, len(e.Buf))
}

func emitDropRollbackRemoteBytes(
	ctx memoryRuntimeDropEmitter,
	base,
	offset int32,
) {
	e := ctx.e
	e.MovRaxFromRbpDisp(base)
	e.MovRdiRax()
	e.AddRdiImm32(offset)
	e.MovRaxFromRbpDisp(dropLocalRequested)
	e.TestRaxRax()
	nonzeroAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	e.MovRdxRax()
	e.Emit(0x48, 0xf7, 0xd8) // neg rax
	e.MovR8Rax()
	e.LockXaddMem64RdiPtrR8()
	e.Emit(0x49, 0x39, 0xd0) // cmp prior value, reserved bytes
	enoughAt := e.JaeRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, enoughAt, len(e.Buf))
}

func emitDropRollbackRemoteCount(
	ctx memoryRuntimeDropEmitter,
	base,
	offset int32,
) {
	e := ctx.e
	e.MovRaxFromRbpDisp(base)
	e.MovRdiRax()
	e.AddRdiImm32(offset)
	e.MovRaxImm64(^uint64(0))
	e.MovR8Rax()
	e.LockXaddMem64RdiPtrR8()
	e.Emit(0x4d, 0x85, 0xc0)
	nonzeroAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
}

func emitDropPublishRemoteLeasedState(
	ctx memoryRuntimeDropEmitter,
	span bool,
) {
	e := ctx.e
	emitDropLoadStatePointerToRdi(e, span)
	e.MovRaxFromRdiDisp(0)
	e.MovEdxEax()
	e.CmpEdxImm32(int32(linuxX64MemoryDirectStateLive))
	liveAt := e.JzRel32()
	failurePatches := []int{e.JmpRel32()}
	patchMemoryRuntimeJump(e, liveAt, len(e.Buf))
	e.MovR8Rax()
	e.Emit(0x49, 0xc1, 0xe8, 0x20)
	e.Emit(0x49, 0xc1, 0xe0, 0x20)
	e.AddR8Imm32(int32(
		linuxX64MemoryDirectStateDropping |
			linuxX64MemoryDirectStateRemoteLeased,
	))
	e.LockCmpxchgMem64RdiPtrR8()
	committedAt := e.JzRel32()
	failurePatches = append(failurePatches, e.JmpRel32())
	patchMemoryRuntimeJump(e, committedAt, len(e.Buf))
	successAt := e.JmpRel32()
	failureAt := len(e.Buf)
	for _, at := range failurePatches {
		patchMemoryRuntimeJump(e, at, failureAt)
	}
	emitDropRollbackRemoteBytes(
		ctx,
		dropLocalRemoteRoute,
		linuxX64MemoryRemoteRoutePendingLogicalOffset,
	)
	emitDropRollbackRemoteCount(
		ctx,
		dropLocalRemoteRoute,
		linuxX64MemoryRemoteRoutePendingCountOffset,
	)
	emitDropRollbackRemoteBytes(ctx, dropLocalRoot, linuxX64MemoryRootRemoteLogicalBytesOffset)
	emitDropRollbackRemoteCount(ctx, dropLocalRoot, linuxX64MemoryRootRemoteCountOffset)
	emitDropReleaseRemotePublisherLease(ctx)
	emitDropClearPublisherSlotOrFatal(ctx)
	emitDropReleaseDomainOperation(ctx)
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)
	emitDropFatal(ctx, "MEMRT2006")
	patchMemoryRuntimeJump(e, successAt, len(e.Buf))
}

func emitDropPublishRemotePendingState(
	ctx memoryRuntimeDropEmitter,
	span bool,
) {
	e := ctx.e
	emitDropLoadStatePointerToRdi(e, span)
	e.MovRaxFromRdiDisp(0)
	e.MovEdxEax()
	e.CmpEdxImm32(int32(
		linuxX64MemoryDirectStateDropping |
			linuxX64MemoryDirectStateRemoteLeased,
	))
	leasedAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2006")
	patchMemoryRuntimeJump(e, leasedAt, len(e.Buf))
	e.MovR8Rax()
	e.Emit(0x49, 0xc1, 0xe8, 0x20)
	e.Emit(0x49, 0xc1, 0xe0, 0x20)
	e.AddR8Imm32(int32(linuxX64MemoryDirectStateRemotePending))
	e.LockCmpxchgMem64RdiPtrR8()
	committedAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2006")
	patchMemoryRuntimeJump(e, committedAt, len(e.Buf))
}

func emitDropRevalidateRemoteAllocationAfterLease(
	ctx memoryRuntimeDropEmitter,
	span bool,
) {
	e := ctx.e
	failures := make([]int, 0, 8)
	requireEqual := func(leftBase, leftOffset, rightLocal int32) {
		e.MovRaxFromRbpDisp(leftBase)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(leftOffset)
		emitWorkerMovRdxFromRbpDisp(e, rightLocal)
		e.Emit(0x48, 0x39, 0xd0)
		matchedAt := e.JzRel32()
		failures = append(failures, e.JmpRel32())
		patchMemoryRuntimeJump(e, matchedAt, len(e.Buf))
	}

	requireEqual(
		dropLocalMetadata,
		linuxX64MemoryDirectOwnerRouteHandleOffset,
		dropLocalOwnerRouteHandle,
	)

	if span {
		requireEqual(
			dropLocalSpanBlockRecord,
			linuxX64MemorySpanDomainTableOffset,
			dropLocalDomain,
		)
		requireEqual(
			dropLocalSpanBlockRecord,
			linuxX64MemorySpanAuthorityTableOffset,
			dropLocalAuthority,
		)
		// A span token combines the span epoch in its high word and the
		// block generation in its low word.
		e.MovRaxFromRbpDisp(dropLocalMetadata)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
		e.Emit(0x48, 0xc1, 0xe8, 0x20)
		emitWorkerMovRdxFromRbpDisp(e, dropLocalToken)
		e.Emit(0x48, 0xc1, 0xea, 0x20)
		e.Emit(0x48, 0x39, 0xd0)
		epochAt := e.JzRel32()
		failures = append(failures, e.JmpRel32())
		patchMemoryRuntimeJump(e, epochAt, len(e.Buf))

		e.MovRaxFromRbpDisp(dropLocalSpanBlockRecord)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(0)
		e.MovEdxEax()
		e.CmpEdxImm32(int32(linuxX64MemoryDirectStateLive))
		stateAt := e.JzRel32()
		failures = append(failures, e.JmpRel32())
		patchMemoryRuntimeJump(e, stateAt, len(e.Buf))
		e.Emit(0x48, 0xc1, 0xe8, 0x20)
		emitWorkerMovRdxFromRbpDisp(e, dropLocalToken)
		e.MovEdxEdx()
		e.Emit(0x48, 0x39, 0xd0)
		generationAt := e.JzRel32()
		failures = append(failures, e.JmpRel32())
		patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
	} else {
		requireEqual(
			dropLocalMetadata,
			linuxX64MemoryDirectDomainOffset,
			dropLocalDomain,
		)
		requireEqual(
			dropLocalMetadata,
			linuxX64MemoryDirectAuthorityOffset,
			dropLocalAuthority,
		)
		requireEqual(
			dropLocalMetadata,
			linuxX64MemoryDirectTokenOffset,
			dropLocalToken,
		)
		e.MovRaxFromRbpDisp(dropLocalMetadata)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
		e.MovEdxEax()
		e.CmpEdxImm32(int32(linuxX64MemoryDirectStateLive))
		stateAt := e.JzRel32()
		failures = append(failures, e.JmpRel32())
		patchMemoryRuntimeJump(e, stateAt, len(e.Buf))
	}

	successAt := e.JmpRel32()
	failureAt := len(e.Buf)
	for _, at := range failures {
		patchMemoryRuntimeJump(e, at, failureAt)
	}
	emitDropReleaseRemotePublisherLease(ctx)
	emitDropClearPublisherSlotOrFatal(ctx)
	emitDropReleaseDomainOperation(ctx)
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)
	emitDropFatal(ctx, "MEMRT2006")
	patchMemoryRuntimeJump(e, successAt, len(e.Buf))
}

func emitDropLoadStateWordToRax(e *x64.Emitter, span bool) {
	emitDropLoadStatePointerToRdi(e, span)
	e.MovRaxFromRdiDisp(0)
}

func emitDropLoadStatePointerToRdi(e *x64.Emitter, span bool) {
	local := dropLocalMetadata
	offset := linuxX64MemoryDirectControlOffset
	if span {
		local = dropLocalSpanBlockRecord
		offset = 0
	}
	e.MovRaxFromRbpDisp(local)
	e.MovRdiRax()
	if offset != 0 {
		e.AddRdiImm32(offset)
	}
}

func emitDropValidateRemoteCurrent(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	e.TestRdxRdx()
	arenaAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, arenaAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalCurrentTLS)
	e.Emit(0x48, 0x39, 0xd0)
	startAt := e.JaeRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, startAt, len(e.Buf))
	e.Emit(0x48, 0x29, 0xd0)
	e.CmpRaxImm32(linuxX64MemoryWorkerArenaBytes)
	endAt := emitWorkerJbRel32(e)
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, endAt, len(e.Buf))
	e.Emit(0x48, 0xf7, 0xc0)
	emitWorkerUint32(e, linuxX64MemoryWorkerSlotBytes-1)
	alignedAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalCurrentTLS)
	e.MovRdiRax()
	e.MovRdxFromRdiDisp(linuxX64MemoryWorkerSelfOffset)
	e.Emit(0x48, 0x39, 0xd0)
	selfAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, selfAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerControlOffset)
	e.MovEdxEax()
	e.Emit(0x83, 0xe2, 0x03)
	e.CmpEdxImm32(int32(linuxX64MemoryWorkerStateActive))
	activeAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
}

func emitDropRequirePublisherSlot(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalCurrentTLS)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerPublisherRouteOffset)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalOwnerRouteHandle)
	e.Emit(0x48, 0x39, 0xd0)
	slotAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, slotAt, len(e.Buf))
}

func emitDropSelectRemoteLane(ctx memoryRuntimeDropEmitter, span bool) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalRemoteShard)
	e.AddRaxImm32(linuxX64MemoryRemoteShardLanesOffset)
	if span {
		emitWorkerMovRdxFromRbpDisp(e, dropLocalSpanBlockSize)
		e.Emit(0x48, 0xc1, 0xea, 0x04)
		e.Emit(0x48, 0x83, 0xea, 0x01)
		e.Emit(0x48, 0x83, 0xe2, 0x07)
		e.Emit(0x48, 0xc1, 0xe2, byte(linuxX64MemoryRemoteRouteShift))
		e.AddRaxRdx()
	} else {
		e.AddRaxImm32(8 * linuxX64MemoryRemoteLaneBytes)
	}
	e.MovMem64RbpDispRax(dropLocalRemoteLane)
	e.MovRaxFromRbpDisp(dropLocalRequested)
	e.MovMem64RbpDispRax(dropLocalRemoteLogical)
}

func emitDropEnqueueRemoteNode(ctx memoryRuntimeDropEmitter, span bool) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalPointer)
	e.MovRdiRax()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(0)

	e.MovRaxFromRbpDisp(dropLocalRemoteLane)
	e.MovRdiRax()
	e.AddRdiImm32(linuxX64MemoryRemoteLaneTailOffset)
	e.MovRaxFromRbpDisp(dropLocalPointer)
	e.MovR8Rax()
	e.XchgMem64RdiPtrR8()
	e.Emit(0x4d, 0x85, 0xc0)
	predecessorAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, predecessorAt, len(e.Buf))
	e.MovMem64RbpDispR8(dropLocalRemotePreviousTail)

	e.MovRaxFromRbpDisp(dropLocalRemoteLane)
	e.MovRdiRax()
	e.AddRdiImm32(linuxX64MemoryRemoteLaneCountOffset)
	emitRemoteAtomicAddOneOrFatal(e)
	emitDropRequireLaneCreditWithinRoute(
		ctx,
		linuxX64MemoryRemoteLaneCountOffset,
		linuxX64MemoryRemoteRoutePendingCountOffset,
		0,
	)
	e.MovRaxFromRbpDisp(dropLocalRemoteLane)
	e.MovRdiRax()
	e.AddRdiImm32(linuxX64MemoryRemoteLaneLogicalBytesOffset)
	emitRemoteAtomicAddLocalOrFatal(e, dropLocalRemoteLogical)
	emitDropRequireLaneCreditWithinRoute(
		ctx,
		linuxX64MemoryRemoteLaneLogicalBytesOffset,
		linuxX64MemoryRemoteRoutePendingLogicalOffset,
		dropLocalRemoteLogical,
	)

	e.MovRaxFromRbpDisp(dropLocalRemotePreviousTail)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(dropLocalPointer)
	e.MovMem64RdiDispRax(0)
	emitDropSignalOwnerMaintenance(ctx)
	emitTelemetryRemoteEnqueue(ctx, span)
}

func emitDropRequireLaneCreditWithinRoute(
	ctx memoryRuntimeDropEmitter,
	laneOffset,
	routeOffset,
	addedLocal int32,
) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalRemoteLane)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(laneOffset)
	if addedLocal == 0 {
		e.TestRaxRax()
		nonzeroAt := e.JnzRel32()
		emitDropFatal(ctx, "MEMRT2008")
		patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	}
	e.MovR8Rax()
	e.MovRaxFromRbpDisp(dropLocalRemoteRoute)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(routeOffset)
	e.Emit(0x4c, 0x39, 0xc0) // cmp route reservation, lane credit
	boundedAt := e.JaeRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, boundedAt, len(e.Buf))
}

func emitDropSignalOwnerMaintenance(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalRemoteOwnerTLS)
	e.MovRdiRax()
	e.AddRdiImm32(linuxX64MemoryWorkerMaintenanceFlagsOffset)
	retryAt := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	e.MovR8Rax()
	e.Emit(0x49, 0x83, 0xc8, 0x01) // or r8, MAINTENANCE_DUE
	e.LockCmpxchgMem64RdiPtrR8()
	flagAt := e.JzRel32()
	e.Emit(0xf3, 0x90)
	retryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryJumpAt, retryAt)
	patchMemoryRuntimeJump(e, flagAt, len(e.Buf))

	e.MovRaxFromRbpDisp(dropLocalRemoteOwnerTLS)
	e.MovRdiRax()
	e.AddRdiImm32(linuxX64MemoryWorkerParkEpochOffset)
	emitRemoteAtomicAddOneOrFatal(e)
	e.MovRaxFromRbpDisp(dropLocalRemoteOwnerTLS)
	e.MovRdiRax()
	e.AddRdiImm32(linuxX64MemoryWorkerParkEpochOffset)
	e.MovEsiImm32(129) // FUTEX_WAKE_PRIVATE
	e.MovEdxImm32(1)
	e.Emit(0x45, 0x31, 0xd2)
	e.Emit(0x45, 0x31, 0xc0)
	e.Emit(0x45, 0x31, 0xc9)
	e.MovEaxImm32(linuxSysFutex)
	e.Syscall()
}

func emitDropReleaseRemotePublisherLease(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	retryAt := len(e.Buf)
	e.MovRaxFromRbpDisp(dropLocalRemoteRoute)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteRouteWordOffset)
	emitDomainMovRdxImm64(e, linuxX64MemoryRemoteRouteReservedMask)
	e.Emit(0x48, 0x85, 0xd0)
	reservedAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, reservedAt, len(e.Buf))
	e.MovEdxEax()
	e.Emit(0x83, 0xe2, 0x03)
	e.CmpEdxImm32(int32(linuxX64MemoryRemoteRouteStateOpen))
	openAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, openAt, len(e.Buf))
	e.MovEdxEax()
	e.Emit(0x81, 0xe2, 0xfc, 0x01, 0x00, 0x00)
	e.CmpEdxImm32(63 << 2)
	validPublishersAt := emitAllocateJbeRel32(e)
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, validPublishersAt, len(e.Buf))
	e.TestEdxEdx()
	publisherAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, publisherAt, len(e.Buf))
	e.MovR8Rax()
	e.AddR8Imm32(-4)
	e.LockCmpxchgMem64RdiPtrR8()
	releasedAt := e.JzRel32()
	e.Emit(0xf3, 0x90)
	retryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryJumpAt, retryAt)
	patchMemoryRuntimeJump(e, releasedAt, len(e.Buf))
}

func emitDropClearPublisherSlotOrFatal(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalCurrentTLS)
	e.MovRdiRax()
	e.AddRdiImm32(linuxX64MemoryWorkerPublisherRouteOffset)
	e.MovRaxFromRbpDisp(dropLocalOwnerRouteHandle)
	e.Emit(0x45, 0x31, 0xc0) // xor r8d, r8d
	e.LockCmpxchgMem64RdiPtrR8()
	clearedAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, clearedAt, len(e.Buf))
}
