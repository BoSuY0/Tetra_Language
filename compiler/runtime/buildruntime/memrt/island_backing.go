package memrt

import (
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/runtime/runtimeabi"
)

// Selection still requires the exact two-symbol provider/consumer trust closure.
const (
	// The first 144 bytes share the domain_close frame. The worker preflight
	// temporarily uses -56/-64 before the domain resolver overwrites them.
	islandLocalCapability int32 = -160 - 8*iota
	islandLocalCapacity
	islandLocalHeader
	islandLocalFlags
	islandLocalBase
	islandLocalLogical
	islandLocalMapped
	islandLocalUsed
	islandLocalOutput
	islandLocalMetadata
	islandLocalAllocationToken
	islandLocalRouteHandle
	islandLocalRoute
	islandLocalEpoch
	islandLocalNewSlot
	islandLocalMetadataArena
	islandLocalStatus
	islandLocalHeld
	islandLocalLocked
	islandLocalReserved
	islandLocalRowLogical
	islandLocalRowMapped
	islandLocalRetentionSequence
	islandLocalScratch
	islandBackingFrameBytes = 384
)

type islandBackingEmitterV1 struct {
	e        *x64.Emitter
	loadRoot func()
	closing  bool
	hosted   bool
	failAt   int
	ownerRow int32
}

func (c islandBackingEmitterV1) mapping() islandBackingMappingLocalsV1 {
	return islandBackingMappingLocalsV1{
		capacity: islandLocalCapacity, header: islandLocalHeader, flags: islandLocalFlags,
		capability: islandLocalCapability, generation: domainCloseLocalOwnerGeneration,
		base: islandLocalBase, logical: islandLocalLogical, mapped: islandLocalMapped,
		used: islandLocalUsed, failAt: c.failAt,
	}
}

func emitIslandBackingV1(c islandBackingEmitterV1) {
	e := c.e
	e.Emit(0xfc)
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(islandBackingFrameBytes)
	e.MovMem64RbpDispRdi(domainCloseLocalDomain)
	e.MovMem64RbpDispRsi(domainCloseLocalAuthority)
	e.MovMem64RbpDispRdx(domainCloseLocalOwnerHandle)
	e.MovMem64RbpDispRcx(domainCloseLocalOwnerGeneration)
	e.MovMem64RbpDispR8(islandLocalCapability)
	e.MovEaxImm32(uint32(runtimeabi.MemoryDomainOwnerIslandV2))
	e.MovMem64RbpDispRax(domainCloseLocalOwnerKind)
	e.XorEaxEax()
	for _, local := range []int32{islandLocalHeld, islandLocalLocked, islandLocalReserved,
		islandLocalNewSlot, domainCloseLocalParentSlot} {
		e.MovMem64RbpDispRax(local)
	}
	if c.closing {
		e.MovMem64RbpDispR9(islandLocalBase)
		e.MovRaxFromRbpDisp(16)
		e.MovMem64RbpDispRax(islandLocalAllocationToken)
	} else {
		e.MovMem64RbpDispR9(islandLocalCapacity)
		e.MovRaxFromRbpDisp(16)
		e.MovMem64RbpDispRax(islandLocalHeader)
		e.MovRaxFromRbpDisp(32)
		e.MovMem64RbpDispRax(islandLocalOutput)
	}
	e.MovRaxFromRbpDisp(24)
	e.MovMem64RbpDispRax(islandLocalFlags)
	c.loadRoot()
	e.MovMem64RbpDispRdi(domainCloseLocalRoot)
	bodyAt := e.JmpRel32()
	c.failAt = len(e.Buf)
	c.ownerRow = domainCloseLocalOwnerRow
	emitIslandBackingEpilogueV1(c)
	patchMemoryRuntimeJump(e, bodyAt, len(e.Buf))
	if !c.closing {
		e.MovRdiFromRbpDisp(islandLocalOutput)
		e.TestRdiRdi()
		bad := []int{e.JzRel32()}
		e.Emit(0x48, 0xf7, 0xc7, 7, 0, 0, 0)
		bad = append(bad, e.JnzRel32())
		e.MovRaxRdi()
		e.AddRaxImm32(32)
		bad = append(bad, emitWorkerJbRel32(e))
		valid := e.JmpRel32()
		for _, at := range bad {
			patchMemoryRuntimeJump(e, at, len(e.Buf))
		}
		emitDomainFail(e, c.failAt, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
		patchMemoryRuntimeJump(e, valid, len(e.Buf))
		e.XorEaxEax()
		for offset := int32(0); offset < 32; offset += 8 {
			e.MovMem64RdiDispRax(offset)
		}
		emitIslandBackingGeometryV1(e, c.mapping())
	}
	emitDomainCloseValidateInputs(e, c.failAt)
	emitDomainRequireActiveLifecycle(e, domainCloseLocalRoot, false, c.failAt, nil)
	emitAllocateReadCurrentWorker(e, c.hosted)
	emitWorkerAcquireRegistryLock(e, domainCloseLocalRoot)
	emitDomainSetFlag(e, islandLocalLocked)
	emitDomainRequireActiveLifecycle(e, domainCloseLocalRoot, true, c.failAt, nil)
	// These helpers can return directly after releasing the registry lock.
	// No directory pin or reservation exists until both have succeeded.
	emitAllocateValidateCurrentWorkerLocked(e)
	emitAllocateValidateWorkerProcessDomainLocked(e)
	e.MovRaxFromRbpDisp(allocateLocalOwnerRouteHandle)
	e.MovMem64RbpDispRax(islandLocalRouteHandle)
	emitDomainDirectoryOperationAcquire(e, domainCloseLocalRoot, c.failAt)
	emitDomainSetFlag(e, islandLocalHeld)
	emitIslandBackingOwnerV1(c)
	emitIslandBackingDomainV1(c)
	if c.closing {
		emitIslandBackingFindMetadataV1(c)
		emitIslandBackingRouteV1(c)
		emitIslandBackingPreflightCloseV1(c)
		emitIslandBackingValidateMappingV1(e, c.mapping())
		emitIslandBackingCloseMappingV1(e, c.mapping())
		emitIslandBackingCommitCloseV1(c)
	} else {
		emitIslandBackingRouteV1(c)
		emitIslandBackingPrepareMetadataV1(c)
		emitIslandBackingReserveV1(c)
		emitIslandBackingMapV1(e, c.mapping())
		emitIslandBackingCommitOpenV1(c)
	}
	emitDomainFail(e, c.failAt, runtimeabi.MemoryRuntimeV2StatusOK)
}

func emitIslandBackingEpilogueV1(c islandBackingEmitterV1) {
	e := c.e
	e.MovMem64RbpDispRax(islandLocalStatus)
	if !c.closing {
		e.MovRaxFromRbpDisp(islandLocalReserved)
		e.TestRaxRax()
		noneAt := e.JzRel32()
		emitIslandBackingRollbackV1(c)
		patchMemoryRuntimeJump(e, noneAt, len(e.Buf))
	}
	e.MovRaxFromRbpDisp(islandLocalLocked)
	e.TestRaxRax()
	unlockedAt := e.JzRel32()
	emitWorkerReleaseRegistryLock(e, domainCloseLocalRoot)
	patchMemoryRuntimeJump(e, unlockedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(islandLocalHeld)
	e.TestRaxRax()
	releasedAt := e.JzRel32()
	emitDomainDirectoryOperationRelease(e, domainCloseLocalRoot)
	patchMemoryRuntimeJump(e, releasedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(islandLocalStatus)
	e.Leave()
	e.Ret()
}

func islandBackingRequireV1(c islandBackingEmitterV1, validAt int,
	status runtimeabi.MemoryRuntimeV2StatusCode) {
	emitDomainFail(c.e, c.failAt, status)
	patchMemoryRuntimeJump(c.e, validAt, len(c.e.Buf))
}

func islandBackingEqualLocalV1(c islandBackingEmitterV1, offset, local int32) {
	c.e.MovRaxFromRdiDisp(offset)
	emitDomainMovRdxFromRbp(c.e, local)
	c.e.Emit(0x48, 0x39, 0xd0)
	islandBackingRequireV1(c, c.e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
}
