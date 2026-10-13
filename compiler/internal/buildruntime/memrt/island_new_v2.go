package memrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

// Private consumer emission only. Named calls are supplied by the consumer's
// compile-time relocation builder, never by a runtime function pointer.
// rdi/rsi are the exact caller Memory pair, rdx is the unsigned capacity.
// The profile is fixed by the selected consumer. Source return is a capability
// in rax; failed construction rolls back before its fatal source diagnostic.
type islandNewEmitterV2 struct {
	e        *x64.Emitter
	loadRoot func()
	call     func(string)
	debug    bool
}

func emitIslandNewV2(n islandNewEmitterV2) {
	e := n.e
	e.Emit(0xfc)
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(islandLifecycleFrameBytes)
	e.MovMem64RbpDispRdi(islandCallerDomainLocal)
	e.MovMem64RbpDispRsi(islandCallerAuthorityLocal)
	e.MovMem64RbpDispRdx(islandLocalCapacity)
	for _, local := range []int32{islandLocalHeld, islandLocalLocked, islandOwnerArenaLockedLocal,
		islandOwnerClaimedLocal, islandCallerPinnedLocal, islandCallerSlotLocal, islandLocalUsed,
		domainCloseLocalDomain, domainCloseLocalAuthority} {
		emitDomainClearFlag(e, local)
	}
	header, flags := uint32(32), uint32(0)
	if n.debug {
		header, flags = 4096, 1
	}
	e.MovEaxImm32(header)
	e.MovMem64RbpDispRax(islandLocalHeader)
	e.MovEaxImm32(flags)
	e.MovMem64RbpDispRax(islandLocalFlags)
	e.MovEaxImm32(uint32(runtimeabi.MemoryDomainOwnerIslandV2))
	e.MovMem64RbpDispRax(domainCloseLocalOwnerKind)
	n.loadRoot()
	e.MovMem64RbpDispRdi(domainCloseLocalRoot)
	body := e.JmpRel32()
	corruptAt := len(e.Buf)
	emitIslandOperationFatalV2(e, "island_internal_invalid")
	failAt := len(e.Buf)
	c := islandBackingEmitterV1{e: e, ownerRow: domainCloseLocalOwnerRow, failAt: failAt}
	emitIslandNewFailureV2(n, c, corruptAt)
	patchMemoryRuntimeJump(e, body, len(e.Buf))
	emitIslandBackingGeometryV1(e, c.mapping())
	emitDomainRequireActiveLifecycle(e, domainCloseLocalRoot, false, failAt, nil)
	emitDomainDirectoryOperationAcquire(e, domainCloseLocalRoot, failAt)
	emitDomainSetFlag(e, islandLocalHeld)
	emitIslandNewCallerV2(c)
	emitIslandOwnerClaimV2(c)
	// ISLAND is a process child under the frozen domain-parent rule. This is
	// a deliberate trusted parent after caller authentication, not fallback
	// from an absent, stale or mismatched caller Memory binding.
	e.SubRspImm32(16)
	e.MovRaxFromRbpDisp(islandLocalCapacity)
	e.MovMem64RspDispRax(0)
	emitIslandLifecycleOutAddressV2(e, islandLifecycleOutput16Local)
	e.MovMem64RspDispRax(8)
	e.MovRaxImm64(runtimeabi.MemoryProcessRootDomainHandleV2)
	e.MovRdiRax()
	e.MovRsiRax()
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainIslandV2))
	e.MovEcxImm32(uint32(runtimeabi.MemoryDomainOwnerIslandV2))
	e.MovRaxFromRbpDisp(domainCloseLocalOwnerHandle)
	e.MovR8Rax()
	e.MovRaxFromRbpDisp(domainCloseLocalOwnerGeneration)
	e.MovR9Rax()
	n.call(runtimeabi.MemoryRuntimeDomainOpenV2Symbol)
	e.AddRspImm32(16)
	e.TestRaxRax()
	patchMemoryRuntimeJump(e, e.JnzRel32(), failAt)
	e.MovRaxFromRbpDisp(islandLifecycleOutput16Local)
	e.MovMem64RbpDispRax(domainCloseLocalDomain)
	e.MovRaxFromRbpDisp(islandLifecycleOutput16Local + 8)
	e.MovMem64RbpDispRax(domainCloseLocalAuthority)
	e.SubRspImm32(32)
	e.MovRaxFromRbpDisp(islandLocalHeader)
	e.MovMem64RspDispRax(0)
	e.MovRaxFromRbpDisp(islandLocalFlags)
	e.MovMem64RspDispRax(8)
	emitIslandLifecycleOutAddressV2(e, islandLifecycleOutput32Local)
	e.MovMem64RspDispRax(16)
	emitIslandLifecyclePairArgumentsV2(c)
	e.MovRaxFromRbpDisp(islandLocalCapability)
	e.MovR8Rax()
	e.MovRaxFromRbpDisp(islandLocalCapacity)
	e.MovR9Rax()
	n.call(runtimeabi.MemoryRuntimeIslandBackingOpenV1Symbol)
	e.AddRspImm32(32)
	e.TestRaxRax()
	patchMemoryRuntimeJump(e, e.JnzRel32(), failAt)
	// The backing transaction is now committed. Any disagreement is internal
	// corruption, never a recoverable resource failure or empty-domain rollback.
	c.failAt = corruptAt
	e.MovRdiFromRbpDisp(c.ownerRow)
	for _, field := range []struct{ out, row, local int32 }{
		{0, 48, islandLocalBase}, {8, 56, islandLocalRowLogical},
		{16, 64, islandLocalAllocationToken}, {24, 112, islandLocalRowMapped},
	} {
		e.MovRaxFromRbpDisp(islandLifecycleOutput32Local + field.out)
		e.MovMem64RbpDispRax(field.local)
		e.MovMem64RdiDispRax(field.row)
	}
	for _, field := range []struct{ offset, local int32 }{
		{8, domainCloseLocalOwnerGeneration}, {16, islandLocalEpoch},
		{32, domainCloseLocalDomain}, {40, domainCloseLocalAuthority},
		{56, islandLocalLogical}, {112, islandLocalMapped},
	} {
		islandBackingEqualLocalV1(c, field.offset, field.local)
	}
	emitDomainCmpDwordAtRdi(e, 0, 1)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	emitDomainCmpQwordZeroAtRdi(e, 80)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	emitIslandBackingValidateMappingV1(e, c.mapping())
	e.MovRdiFromRbpDisp(c.ownerRow)
	e.MovEaxImm32(2)
	e.MovMem32RdiDispEax(0)
	emitIslandNewReleaseCallerV2(c)
	emitDomainDirectoryOperationRelease(e, domainCloseLocalRoot)
	e.MovRaxFromRbpDisp(islandLocalCapability)
	e.Leave()
	e.Ret()
}

func emitIslandLifecycleOutAddressV2(e *x64.Emitter, local int32) {
	e.Emit(0x48, 0x8d, 0x85) // lea rax, [rbp+disp32]
	emitDomainUint32(e, uint32(local))
}

func emitIslandLifecyclePairArgumentsV2(c islandBackingEmitterV1) {
	e := c.e
	e.MovRdiFromRbpDisp(domainCloseLocalDomain)
	e.MovRaxFromRbpDisp(domainCloseLocalAuthority)
	e.MovRsiRax()
	emitDomainMovRdxFromRbp(e, domainCloseLocalOwnerHandle)
	e.MovRaxFromRbpDisp(domainCloseLocalOwnerGeneration)
	e.MovRcxRax()
}

func emitIslandNewFailureV2(n islandNewEmitterV2, c islandBackingEmitterV1, corruptAt int) {
	e := c.e
	e.MovMem64RbpDispRax(islandLifecycleStatusLocal)
	for _, lock := range []struct {
		local   int32
		release func()
	}{
		{islandLocalLocked, func() { emitWorkerReleaseRegistryLock(e, domainCloseLocalRoot) }},
		{islandOwnerArenaLockedLocal, func() { emitIslandOwnerArenaUnlockV2(c) }},
	} {
		e.MovRaxFromRbpDisp(lock.local)
		e.TestRaxRax()
		free := e.JzRel32()
		lock.release()
		patchMemoryRuntimeJump(e, free, len(e.Buf))
	}
	c.failAt = corruptAt
	e.MovRaxFromRbpDisp(islandOwnerClaimedLocal)
	e.TestRaxRax()
	unclaimed := e.JzRel32()
	e.MovRaxFromRbpDisp(domainCloseLocalDomain)
	e.TestRaxRax()
	noDomain := e.JzRel32()
	emitIslandLifecycleDomainCloseV2(c, n.call)
	e.TestRaxRax()
	patchMemoryRuntimeJump(e, e.JnzRel32(), corruptAt)
	patchMemoryRuntimeJump(e, noDomain, len(e.Buf))
	// OPENING rollback must have no mapping and no residual domain pair.
	e.MovRdiFromRbpDisp(c.ownerRow)
	emitDomainCmpDwordAtRdi(e, 0, 1)
	patchMemoryRuntimeJump(e, e.JnzRel32(), corruptAt)
	islandBackingEqualLocalV1(c, 8, domainCloseLocalOwnerGeneration)
	islandBackingEqualLocalV1(c, 16, islandLocalEpoch)
	for _, offset := range []int32{32, 40, 48, 56, 64, 72, 104, 112} {
		emitDomainCmpQwordZeroAtRdi(e, offset)
		patchMemoryRuntimeJump(e, e.JnzRel32(), corruptAt)
	}
	e.AddRdiImm32(80)
	e.MovRaxImm64(1 << 63)
	e.MovR8Rax()
	e.XorEaxEax()
	e.LockCmpxchgMem64RdiPtrR8()
	patchMemoryRuntimeJump(e, e.JnzRel32(), corruptAt)
	emitIslandOwnerPrepareFinishV2(c)
	emitIslandOwnerFinishNormalV2(c)
	patchMemoryRuntimeJump(e, unclaimed, len(e.Buf))
	emitIslandNewReleaseCallerV2(c)
	e.MovRaxFromRbpDisp(islandLocalHeld)
	e.TestRaxRax()
	unheld := e.JzRel32()
	emitDomainDirectoryOperationRelease(e, domainCloseLocalRoot)
	patchMemoryRuntimeJump(e, unheld, len(e.Buf))
	e.MovRaxFromRbpDisp(islandLifecycleStatusLocal)
	var resource []int
	for _, status := range []runtimeabi.MemoryRuntimeV2StatusCode{
		runtimeabi.MemoryRuntimeV2StatusResourceExhausted, runtimeabi.MemoryRuntimeV2StatusBudgetExceeded,
		runtimeabi.MemoryRuntimeV2StatusSizeOverflow, runtimeabi.MemoryRuntimeV2StatusOSError,
	} {
		e.CmpEaxImm32(int32(status))
		resource = append(resource, e.JzRel32())
	}
	emitIslandOperationFatalV2(e, "island_new_invalid")
	for _, at := range resource {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	emitIslandOperationFatalV2(e, "island_resource_exhausted")
}

func emitIslandLifecycleDomainCloseV2(c islandBackingEmitterV1, call func(string)) {
	e := c.e
	e.MovRdiFromRbpDisp(domainCloseLocalDomain)
	e.MovRaxFromRbpDisp(domainCloseLocalAuthority)
	e.MovRsiRax()
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerIslandV2))
	e.MovRaxFromRbpDisp(domainCloseLocalOwnerHandle)
	e.MovRcxRax()
	e.MovRaxFromRbpDisp(domainCloseLocalOwnerGeneration)
	e.MovR8Rax()
	call(runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
}
