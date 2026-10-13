package memrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

// Only a trusted cleanup caller may use this status-bearing entry. It accepts
// the exact consumed capability and lifecycle generation, never an owner/root
// pointer. It cannot start a close, return an owner or resume source execution.
// Failed raw close preserves CLOSING and the complete pair for the same retry.
func emitIslandCloseRetryV2(e *x64.Emitter, loadRoot func(), call func(string)) {
	e.Emit(0xfc)
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(islandLifecycleFrameBytes)
	e.MovMem64RbpDispRdi(islandLocalCapability)
	e.MovMem64RbpDispRsi(domainCloseLocalOwnerGeneration)
	for _, local := range []int32{
		islandLocalHeld, islandOwnerArenaLockedLocal, islandOwnerClaimedLocal,
	} {
		emitDomainClearFlag(e, local)
	}
	loadRoot()
	e.MovMem64RbpDispRdi(domainCloseLocalRoot)
	body := e.JmpRel32()
	corruptAt := len(e.Buf)
	emitIslandOperationFatalV2(e, "island_internal_invalid")
	failAt := len(e.Buf)
	c := islandBackingEmitterV1{
		e: e, closing: true, ownerRow: domainCloseLocalOwnerRow, failAt: failAt,
	}
	e.MovMem64RbpDispRax(islandLifecycleStatusLocal)
	e.MovRaxFromRbpDisp(islandOwnerArenaLockedLocal)
	e.TestRaxRax()
	unlocked := e.JzRel32()
	emitIslandOwnerArenaUnlockV2(c)
	patchMemoryRuntimeJump(e, unlocked, len(e.Buf))
	e.MovRaxFromRbpDisp(islandLocalHeld)
	e.TestRaxRax()
	unheld := e.JzRel32()
	emitDomainDirectoryOperationRelease(e, domainCloseLocalRoot)
	patchMemoryRuntimeJump(e, unheld, len(e.Buf))
	e.MovRaxFromRbpDisp(islandLifecycleStatusLocal)
	e.Leave()
	e.Ret()
	patchMemoryRuntimeJump(e, body, len(e.Buf))
	e.MovRaxFromRbpDisp(domainCloseLocalOwnerGeneration)
	e.TestRaxRax()
	islandBackingRequireV1(c, e.JnzRel32(), runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	e.MovRaxFromRbpDisp(islandLocalCapability)
	e.MovRdxRax()
	e.Emit(0x48, 0xc1, 0xe8, 16)
	e.TestRaxRax()
	islandBackingRequireV1(c, e.JnzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.Emit(0x0f, 0xb7, 0xc2)
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(domainCloseLocalOwnerHandle)
	e.MovEaxImm32(uint32(runtimeabi.MemoryDomainOwnerIslandV2))
	e.MovMem64RbpDispRax(domainCloseLocalOwnerKind)
	emitDomainRequireActiveLifecycle(e, domainCloseLocalRoot, false, failAt, nil)
	emitDomainDirectoryOperationAcquire(e, domainCloseLocalRoot, failAt)
	emitDomainSetFlag(e, islandLocalHeld)
	emitDomainRequireActiveLifecycle(e, domainCloseLocalRoot, false, failAt, nil)
	for _, class := range domainOwnerClasses {
		if class.island {
			emitDomainResolveOwnerEntry(e, class, domainOwnerLocals{
				root: domainCloseLocalRoot, ownerHandle: domainCloseLocalOwnerHandle,
				row: c.ownerRow, failAt: failAt,
			})
		}
	}
	// Snapshot only owner-table fields. No backing header is read here. The
	// raw provider authenticates the exact domain, metadata and header later.
	e.MovRdiFromRbpDisp(c.ownerRow)
	for _, field := range []struct{ row, local int32 }{
		{32, domainCloseLocalDomain}, {40, domainCloseLocalAuthority},
		{48, islandLocalBase}, {64, islandLocalAllocationToken},
	} {
		e.MovRaxFromRdiDisp(field.row)
		e.MovMem64RbpDispRax(field.local)
	}
	e.MovEaxFromRdiDisp(92)
	e.MovMem64RbpDispRax(islandLocalFlags)
	emitIslandBackingOwnerV1(c)
	emitIslandOwnerPrepareFinishV2(c)
	// A prior retry may have finished while this caller waited for the arena
	// lock. Revalidate CLOSING, generation, token and the entire recorded pair
	// before calling a provider or reading any mapping through those fields.
	emitIslandBackingOwnerV1(c)
	emitIslandLifecycleBackingCloseV2(c, call)
	e.TestRaxRax()
	patchMemoryRuntimeJump(e, e.JnzRel32(), failAt)
	c.failAt = corruptAt
	emitIslandLifecycleFinishV2(c)
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusOK)
}
