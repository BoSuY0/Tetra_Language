package memrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

// emitAllocateValidateRequestedDomainAuthorityLocked authenticates the exact
// caller-supplied (domain, authority) pair. Worker attachment remains process
// scoped; its TLS domain is checked separately before this function runs.
func emitAllocateValidateRequestedDomainAuthorityLocked(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalDomain)
	emitAllocateMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	processAt := e.JzRel32()

	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle:  allocateLocalDomain,
		root:    allocateLocalRoot,
		arena:   allocateLocalRequestDomainArena,
		slot:    allocateLocalRequestDomainSlot,
		ordinal: allocateLocalRequestDomainOrdinal,
	})
	emitDomainLoadParentAuthority(
		e,
		allocateLocalRoot,
		allocateLocalDomain,
		allocateLocalAuthority,
		allocateLocalRequestDomainOrdinal,
		0,
		0,
	)
	e.MovRaxFromRbpDisp(allocateLocalAuthority)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	childAt := e.JzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)

	patchMemoryRuntimeJump(e, processAt, len(e.Buf))
	emitAllocateValidateProcessAuthorityLocked(e)
	e.XorEaxEax()
	e.MovMem64RbpDispRax(allocateLocalRequestDomainSlot)
	patchMemoryRuntimeJump(e, childAt, len(e.Buf))
}

// emitAllocatePreflightCurrentChildDomainLocked proves every child accounting
// update can commit before allocation metadata, mappings, or cache state can
// change. A zero request slot denotes the process domain, which has no child
// accounting row.
func emitAllocatePreflightCurrentChildDomainLocked(e *x64.Emitter, usableLocal int32) {
	e.MovRaxFromRbpDisp(allocateLocalRequestDomainSlot)
	e.TestRaxRax()
	processAt := e.JzRel32()
	e.MovRdiRax()

	emitAllocateRequireChildCounterAddLocked(
		e, linuxX64MemoryDomainRequestedBytesOffset, allocateLocalRequested,
	)
	emitAllocateRequireChildCounterAddLocked(
		e, linuxX64MemoryDomainUsableBytesOffset, usableLocal,
	)

	// The budget limits live usable bytes. Check its increment and overflow
	// before the remaining counter updates.
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainLiveBytesOffset)
	emitWorkerMovRdxFromRbpDisp(e, usableLocal)
	e.AddRaxRdx()
	liveNoOverflowAt := e.JaeRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusBudgetExceeded)
	patchMemoryRuntimeJump(e, liveNoOverflowAt, len(e.Buf))
	e.MovRdxFromRdiDisp(linuxX64MemoryDomainBudgetOffset)
	e.Emit(0x48, 0x85, 0xd2) // test rdx, rdx
	unlimitedAt := e.JzRel32()
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	withinBudgetAt := emitAllocateJbeRel32(e)
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusBudgetExceeded)
	patchMemoryRuntimeJump(e, withinBudgetAt, len(e.Buf))
	patchMemoryRuntimeJump(e, unlimitedAt, len(e.Buf))

	e.MovRaxFromRdiDisp(linuxX64MemoryDomainLiveBlocksOffset)
	e.AddRaxImm32(1)
	blocksNoOverflowAt := e.JaeRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusBudgetExceeded)
	patchMemoryRuntimeJump(e, blocksNoOverflowAt, len(e.Buf))
	patchMemoryRuntimeJump(e, processAt, len(e.Buf))
}

func emitAllocateRequireChildCounterAddLocked(
	e *x64.Emitter,
	offset, valueLocal int32,
) {
	e.MovRaxFromRdiDisp(offset)
	emitWorkerMovRdxFromRbpDisp(e, valueLocal)
	e.AddRaxRdx()
	noOverflowAt := e.JaeRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusBudgetExceeded)
	patchMemoryRuntimeJump(e, noOverflowAt, len(e.Buf))
}

// emitAllocateCreditCurrentChildDomainLocked mirrors the preflight. The
// registry lock stays held from preflight through this commit, so the stored
// row remains the authenticated OPEN child row.
func emitAllocateCreditCurrentChildDomainLocked(e *x64.Emitter, usableLocal int32) {
	e.MovRaxFromRbpDisp(allocateLocalRequestDomainSlot)
	e.TestRaxRax()
	processAt := e.JzRel32()
	e.MovRdiRax()
	emitAllocateAddChildCounterLocked(
		e, linuxX64MemoryDomainRequestedBytesOffset, allocateLocalRequested,
	)
	emitAllocateAddChildCounterLocked(
		e, linuxX64MemoryDomainUsableBytesOffset, usableLocal,
	)
	emitAllocateAddChildCounterLocked(
		e, linuxX64MemoryDomainLiveBytesOffset, usableLocal,
	)
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainLiveBlocksOffset)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainLiveBlocksOffset)
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainLiveBytesOffset)
	e.MovRdxFromRdiDisp(linuxX64MemoryDomainPeakLiveBytesOffset)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	notPeakAt := emitAllocateJbeRel32(e)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainPeakLiveBytesOffset)
	patchMemoryRuntimeJump(e, notPeakAt, len(e.Buf))
	patchMemoryRuntimeJump(e, processAt, len(e.Buf))
}

func emitAllocateAddChildCounterLocked(e *x64.Emitter, offset, valueLocal int32) {
	e.MovRaxFromRdiDisp(offset)
	emitWorkerMovRdxFromRbpDisp(e, valueLocal)
	e.AddRaxRdx()
	e.MovMem64RdiDispRax(offset)
}
