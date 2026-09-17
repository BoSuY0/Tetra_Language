package memrt

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const linuxSysFutex = 202

const (
	linuxX64MemoryRemoteOwnerRouteCount = linuxX64MemoryDirectMetadataSlotCount
	linuxX64MemoryRemoteOwnerRouteBytes = linuxX64MemoryRemoteOwnerRouteCount * 8
	linuxX64MemoryRemoteLaneCount       = 9
	linuxX64MemoryRemoteLaneBytes       = 32
	linuxX64MemoryRemoteShardBytes      = 1024
	linuxX64MemoryRemoteShardShift      = 10
	linuxX64MemoryRemoteArenaBytes      = 17 * 1024 * 1024
)

const (
	linuxX64MemoryRemoteLaneLockOffset         int32 = 0
	linuxX64MemoryRemoteLaneDepthOffset              = 4
	linuxX64MemoryRemoteLaneHeadOffset               = 8
	linuxX64MemoryRemoteLaneTailOffset               = 16
	linuxX64MemoryRemoteLaneLogicalBytesOffset       = 24
)

func validateLinuxX64RemoteLayout() error {
	if linuxX64MemoryRemoteOwnerRouteBytes+
		linuxX64MemoryWorkerSlotCount*linuxX64MemoryRemoteShardBytes >
		linuxX64MemoryRemoteArenaBytes {
		return fmt.Errorf("memory runtime remote arena is undersized")
	}
	if linuxX64MemoryRemoteLaneCount*linuxX64MemoryRemoteLaneBytes >
		linuxX64MemoryRemoteShardBytes {
		return fmt.Errorf("memory runtime remote shard is undersized")
	}
	return nil
}

func buildLinuxX64RemoteCandidateObject() (*tobj.Object, error) {
	if err := validateLinuxX64RemoteLayout(); err != nil {
		return nil, err
	}
	obj, err := buildLinuxX64DomainCandidateObject()
	if err != nil {
		return nil, err
	}
	obj, err = addLinuxX64AllocationCandidate(obj, true, true)
	if err != nil {
		return nil, err
	}
	return addLinuxX64DropCandidate(obj, true, true)
}

func emitAllocateEnsureRemoteArenaLocked(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootRemoteArenaOffset)
	e.TestRaxRax()
	readyAt := e.JnzRel32()
	e.XorEaxEax()
	e.MovRdiRax()
	e.Emit(0xbe)
	emitWorkerUint32(e, linuxX64MemoryRemoteArenaBytes)
	e.MovEdxImm32(3)
	e.MovR10dImm32(0x22)
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff)
	e.Emit(0x45, 0x31, 0xc9)
	e.MovEaxImm32(linuxSysMmap)
	e.Syscall()
	e.TestRaxRax()
	mappedAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(allocateLocalErrno)
	emitAllocateLockedOSError(e)
	patchMemoryRuntimeJump(e, mappedAt, len(e.Buf))
	e.MovMem64RbpDispRax(allocateLocalRemoteArena)
	e.MovRdxRax()
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovMem64RdiDispRdx(linuxX64MemoryRootRemoteArenaOffset)
	installedAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, readyAt, len(e.Buf))
	e.MovMem64RbpDispRax(allocateLocalRemoteArena)
	patchMemoryRuntimeJump(e, installedAt, len(e.Buf))
}

func emitAllocatePublishOwnerRouteLocked(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalMetadataSlot)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalMetadataArena)
	e.Emit(0x48, 0x29, 0xd0)
	e.Emit(0x48, 0xc1, 0xe8, byte(linuxX64MemoryDirectMetadataSlotShift))
	e.ShlRaxImm8(3)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalRemoteArena)
	e.AddRaxRdx()
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(allocateLocalWorkerTLS)
	e.MovMem64RdiDispRax(0)
}

func emitWorkerDrainRemoteIfPresent(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(workerDetachLocalRoot)
	e.MovMem64RbpDispRax(allocateLocalRoot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRootRemoteArenaOffset)
	e.TestRaxRax()
	noRemoteAt := e.JzRel32()
	e.MovMem64RbpDispRax(allocateLocalRemoteArena)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootPageMapArenaOffset)
	e.MovMem64RbpDispRax(allocateLocalPageMapArena)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDirectMetadataOffset)
	e.MovMem64RbpDispRax(allocateLocalMetadataArena)
	e.MovRaxFromRbpDisp(workerDetachLocalTLS)
	e.MovMem64RbpDispRax(allocateLocalWorkerTLS)
	emitAllocateDrainRemoteSpansLocked(e)
	emitAllocateDrainRemoteDirectLocked(e)
	patchMemoryRuntimeJump(e, noRemoteAt, len(e.Buf))
}

func emitDropMaybeRemote(ctx memoryRuntimeDropEmitter, span bool) {
	e := ctx.e
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootRemoteArenaOffset)
	e.TestRaxRax()
	arenaAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, arenaAt, len(e.Buf))
	e.MovMem64RbpDispRax(dropLocalRemoteArena)
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootDirectMetadataOffset)
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.Emit(0x48, 0x29, 0xd0)
	e.Emit(0x48, 0xc1, 0xe8, byte(linuxX64MemoryDirectMetadataSlotShift))
	e.ShlRaxImm8(3)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalRemoteArena)
	e.AddRaxRdx()
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.TestRaxRax()
	ownerAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, ownerAt, len(e.Buf))
	e.MovMem64RbpDispRax(dropLocalOwnerTLS)

	emitWorkerArchGetFS(e, dropLocalCurrentTLS)
	fsAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(dropLocalErrno)
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)
	emitWorkerPackedOSError(e, dropLocalErrno, false)
	patchMemoryRuntimeJump(e, fsAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalCurrentTLS)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalOwnerTLS)
	e.Emit(0x48, 0x39, 0xd0)
	localAt := e.JzRel32()
	e.TestRaxRax()
	currentAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, currentAt, len(e.Buf))
	emitDropValidateRemoteCurrent(ctx)
	emitDropValidateRemoteOwner(ctx)
	emitDropSelectRemoteLane(ctx, span)
	if span {
		emitDropSelectSpanCacheClass(ctx)
	}
	emitDropAcquireRemoteLane(ctx)
	emitDropPublishRemoteNode(ctx, span)
	emitDropReleaseRemoteLane(ctx)
	emitDropIncrementCurrentDomainPending(ctx)
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)
	emitDropReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)
	patchMemoryRuntimeJump(e, localAt, len(e.Buf))
}

func emitDropValidateRemoteCurrent(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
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
	e.Emit(0x48, 0xc1, 0xe8, byte(linuxX64MemoryWorkerSlotShift))
	e.AddRaxImm32(1)
	e.MovR8Rax()
	e.MovRaxFromRbpDisp(dropLocalCurrentTLS)
	e.MovRdiRax()
	// Authenticate the full worker control word before touching self. A
	// detached owner is terminal and cannot be used for a remote publication.
	emitWorkerValidateTLSControlAtRdi(e, func() {
		emitDropFatal(ctx, "MEMRT2008")
	})
	e.MovEdxEax()
	e.Emit(0x81, 0xe2)
	emitWorkerUint32(e, int(linuxX64MemoryWorkerControlStateMask))
	e.CmpEdxImm32(int32(linuxX64MemoryWorkerStateActive))
	activeAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
	e.MovRdxFromRdiDisp(linuxX64MemoryWorkerSelfOffset)
	e.MovRaxFromRbpDisp(dropLocalCurrentTLS)
	e.Emit(0x48, 0x39, 0xd0)
	selfAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, selfAt, len(e.Buf))
}

func emitDropValidateRemoteOwner(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	e.Emit(0x48, 0x85, 0xd2)
	arenaAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, arenaAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalOwnerTLS)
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
	e.Emit(0x48, 0xc1, 0xe8, byte(linuxX64MemoryWorkerSlotShift))
	e.AddRaxImm32(1)
	e.MovR8Rax()
	e.MovRaxFromRbpDisp(dropLocalOwnerTLS)
	e.MovRdiRax()
	// The route may outlive its producer metadata, but it must never read a
	// worker slot after DETACHED publication.
	emitWorkerValidateTLSControlAtRdi(e, func() {
		emitDropFatal(ctx, "MEMRT2008")
	})
	e.MovEdxEax()
	e.Emit(0x81, 0xe2)
	emitWorkerUint32(e, int(linuxX64MemoryWorkerControlStateMask))
	e.CmpEdxImm32(int32(linuxX64MemoryWorkerStateActive))
	activeAt := e.JzRel32()
	e.CmpEdxImm32(int32(linuxX64MemoryWorkerStateDetached))
	detachedAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	activeTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, activeAt, activeTarget)
	e.MovRdxFromRdiDisp(linuxX64MemoryWorkerSelfOffset)
	e.MovRaxFromRbpDisp(dropLocalOwnerTLS)
	e.Emit(0x48, 0x39, 0xd0)
	selfAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, selfAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerIDOffset)
	e.Emit(0x49, 0x89, 0xc0)
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectWorkerIDOffset)
	e.Emit(0x4c, 0x39, 0xc0)
	workerIDAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, workerIDAt, len(e.Buf))
	// A detached owner may retain live metadata until another active worker
	// drains its route. The control word authenticates the slot generation;
	// no detached slot identity field is read after terminal publication.
	patchMemoryRuntimeJump(e, detachedAt, len(e.Buf))
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	e.MovRaxFromRbpDisp(dropLocalOwnerTLS)
	e.Emit(0x48, 0x29, 0xd0)
	e.Emit(0x48, 0xc1, 0xe8, byte(linuxX64MemoryWorkerSlotShift))
	e.AddRaxImm32(1)
	e.Emit(0x49, 0x89, 0xc0)
	e.MovRaxFromRbpDisp(dropLocalOwnerTLS)
	e.MovRdiRax()
}

func emitDropSelectRemoteLane(ctx memoryRuntimeDropEmitter, span bool) {
	e := ctx.e
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	e.MovRaxFromRbpDisp(dropLocalOwnerTLS)
	e.Emit(0x48, 0x29, 0xd0)
	e.Emit(0x48, 0xc1, 0xe8, byte(linuxX64MemoryWorkerSlotShift))
	e.Emit(0x48, 0xc1, 0xe0, byte(linuxX64MemoryRemoteShardShift))
	e.AddRaxImm32(linuxX64MemoryRemoteOwnerRouteBytes)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalRemoteArena)
	e.AddRaxRdx()
	if span {
		emitWorkerMovRdxFromRbpDisp(e, dropLocalSpanBlockSize)
		e.Emit(0x48, 0xc1, 0xea, 0x04)
		e.Emit(0x48, 0x83, 0xea, 0x01)
		e.Emit(0x48, 0x83, 0xe2, 0x07)
		e.Emit(0x48, 0xc1, 0xe2, 0x05)
		e.AddRaxRdx()
		emitWorkerMovRdxFromRbpDisp(e, dropLocalSpanBlockSize)
	} else {
		e.AddRaxImm32(8 * linuxX64MemoryRemoteLaneBytes)
		emitWorkerMovRdxFromRbpDisp(e, dropLocalMetadata)
		e.MovRdiRdx()
		e.MovRdxFromRdiDisp(linuxX64MemoryDirectUsableBytesOffset)
	}
	e.MovMem64RbpDispRax(dropLocalRemoteLane)
	e.MovMem64RbpDispRdx(dropLocalRemoteLogical)
}

func emitDropAcquireRemoteLane(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	retryAt := len(e.Buf)
	e.MovRaxFromRbpDisp(dropLocalRemoteLane)
	e.MovRdiRax()
	e.XorEaxEax()
	e.MovR8dImm32(1)
	e.LockCmpxchgMem32RdiPtrR8d()
	acquiredAt := e.JzRel32()
	e.Emit(0xbe)
	emitWorkerUint32(e, 128) // FUTEX_WAIT_PRIVATE
	e.MovEdxImm32(1)
	e.Emit(0x45, 0x31, 0xd2)
	e.Emit(0x45, 0x31, 0xc0)
	e.Emit(0x45, 0x31, 0xc9)
	e.MovEaxImm32(linuxSysFutex)
	e.Syscall()
	retryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryJumpAt, retryAt)
	patchMemoryRuntimeJump(e, acquiredAt, len(e.Buf))
}

func emitDropPublishRemoteNode(ctx memoryRuntimeDropEmitter, span bool) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalPointer)
	e.MovRdiRax()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(0)
	if span {
		e.MovRaxFromRbpDisp(dropLocalSpanBlockRecord)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(0)
		e.Emit(0x48, 0xc1, 0xe8, 0x20)
		e.ShlRaxImm8(32)
		e.Emit(0x48, 0x83, 0xc8, byte(linuxX64MemoryDirectStateRemotePending))
		e.MovMem64RdiDispRax(0)
	} else {
		e.MovRaxFromRbpDisp(dropLocalMetadata)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
		e.Emit(0x48, 0xc1, 0xe8, 0x20)
		e.ShlRaxImm8(32)
		e.Emit(0x48, 0x83, 0xc8, byte(linuxX64MemoryDirectStateRemotePending))
		e.MovMem64RdiDispRax(linuxX64MemoryDirectControlOffset)
	}
	e.MovRaxFromRbpDisp(dropLocalRemoteLane)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteLaneTailOffset)
	e.TestRaxRax()
	emptyAt := e.JzRel32()
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(dropLocalPointer)
	e.MovMem64RdiDispRax(0)
	linkedAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, emptyAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalRemoteLane)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(dropLocalPointer)
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteLaneHeadOffset)
	patchMemoryRuntimeJump(e, linkedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalRemoteLane)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(dropLocalPointer)
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteLaneTailOffset)
	e.MovEaxFromRdiDisp(linuxX64MemoryRemoteLaneDepthOffset)
	e.AddRaxImm32(1)
	e.MovMem32RdiDispEax(linuxX64MemoryRemoteLaneDepthOffset)
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteLaneLogicalBytesOffset)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalRemoteLogical)
	e.AddRaxRdx()
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteLaneLogicalBytesOffset)
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootRemoteCountOffset)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(linuxX64MemoryRootRemoteCountOffset)
	emitTelemetryRemoteEnqueue(ctx, span)
}

func emitDropReleaseRemoteLane(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalRemoteLane)
	e.MovRdiRax()
	e.XorEaxEax()
	e.Emit(0x87, 0x07) // xchg [rdi], eax
	e.Emit(0xbe)
	emitWorkerUint32(e, 129) // FUTEX_WAKE_PRIVATE
	e.MovEdxImm32(1)
	e.Emit(0x45, 0x31, 0xd2)
	e.Emit(0x45, 0x31, 0xc0)
	e.Emit(0x45, 0x31, 0xc9)
	e.MovEaxImm32(linuxSysFutex)
	e.Syscall()
}
