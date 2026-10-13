package memrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// This query proves Memory ownership only. It does not authenticate a ticket,
// a worker, a program row or an activation. Its caller must prove that context
// and repeat the P68 terminal checks after the query returns.
const (
	actorQueryDomain int32 = -8 - 8*iota
	actorQueryAuthority
	actorQueryOwnerKind
	actorQueryOwnerHandle
	actorQueryOwnerGeneration
	actorQueryExpectedRow
	actorQueryExpectedMapping
	actorQueryRoot
	actorQueryRow
	actorQueryArena
	actorQuerySlot
	actorQueryOrdinal
	actorQueryHeld
	actorQueryLocked
	actorQueryStatus
	actorQueryParentAuthority
)

type actorBindingQueryEmitterV1 struct {
	e        *x64.Emitter
	loadRoot func()
	failAt   int
	staleAt  int
}

func emitActorBindingQueryV1(c actorBindingQueryEmitterV1) {
	e := c.e
	e.Emit(0xfc)
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(domainActorFrameBytes)
	e.MovMem64RbpDispRdi(actorQueryDomain)
	e.MovMem64RbpDispRsi(actorQueryAuthority)
	e.MovMem64RbpDispRdx(actorQueryOwnerKind)
	e.MovMem64RbpDispRcx(actorQueryOwnerHandle)
	e.MovMem64RbpDispR8(actorQueryOwnerGeneration)
	e.MovMem64RbpDispR9(actorQueryExpectedRow)
	e.MovRaxFromRbpDisp(16)
	e.MovMem64RbpDispRax(actorQueryExpectedMapping)
	e.XorEaxEax()
	e.MovMem64RbpDispRax(actorQueryHeld)
	e.MovMem64RbpDispRax(actorQueryLocked)
	c.loadRoot()
	e.MovMem64RbpDispRdi(actorQueryRoot)
	body := e.JmpRel32()
	c.failAt = len(e.Buf)
	emitActorBindingQueryEpilogueV1(c)
	c.staleAt = len(e.Buf)
	emitDomainFail(e, c.failAt, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, body, len(e.Buf))

	emitActorBindingQueryInputsV1(c)
	emitDomainRequireActiveLifecycle(e, actorQueryRoot, false, c.failAt, nil)
	emitActorBindingQueryDirectoryV1(c)
	emitDomainDirectoryOperationAcquire(e, actorQueryRoot, c.failAt)
	emitDomainSetFlag(e, actorQueryHeld)
	emitWorkerAcquireRegistryLock(e, actorQueryRoot)
	emitDomainSetFlag(e, actorQueryLocked)
	emitDomainRequireActiveLifecycle(e, actorQueryRoot, true, c.failAt, nil)
	emitActorBindingQueryDirectoryV1(c)
	emitActorBindingQueryArenasV1(c)

	emitDomainActorEntry(e, domainOwnerLocals{
		root: actorQueryRoot, ownerHandle: actorQueryOwnerHandle,
		row: actorQueryRow, failAt: c.failAt,
	}, c.staleAt)
	e.MovRaxFromRbpDisp(actorQueryRow)
	emitActorBindingQueryEqualV1(c, actorQueryExpectedRow)
	e.MovRaxFromRbpDisp(domainActorArenaGeneration)
	emitActorBindingQueryEqualV1(c, actorQueryExpectedMapping)
	locals := actorRuntimeAuthLocals{
		root: actorQueryRoot, directory: domainActorDirectory,
		generation: domainActorArenaGeneration,
		entry:      domainActorRuntimeEntry, row: domainActorRuntimeRow,
		domain: domainActorRuntimeDomain, authority: domainActorRuntimeAuthority,
		arena: domainActorRuntimeArena, slot: domainActorRuntimeSlot,
		ordinal: domainActorRuntimeOrdinal, failAt: c.staleAt,
	}
	emitActorRuntimeAuthentication(e, locals,
		func(kind tobj.ObjectContractKindV1, offset int32, invalid *[]int) {
			var digest [32]byte
			if kind == tobj.ObjectContractRuntimeOwnerLayoutV1 {
				shape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
					runtimeabi.MemoryTypedOwnerResolverRuntimeV2, 1,
				)
				if !ok {
					panic("missing Runtime owner layout")
				}
				digest = shape.LayoutDigest
			} else {
				var ok bool
				digest, ok = runtimeabi.MemoryRuntimeOwnerContractDigestV2(3)
				if kind != tobj.ObjectContractActorRuntimeIntegratedV1 || !ok {
					panic("missing Actor Runtime contract")
				}
			}
			emitDomainActorDigestLiteral(e, offset, digest, invalid)
		})
	emitActorBindingQueryRowV1(c)
	emitActorBindingQueryDomainV1(c)

	// Re-read the complete owner identity after the independent Memory proof.
	emitActorBindingQueryRowV1(c)
	var invalid []int
	e.MovRdiFromRbpDisp(domainActorRuntimeRow)
	emitActorRuntimeRow(e, locals, &invalid, true)
	e.MovRdiFromRbpDisp(domainActorRuntimeEntry)
	emitActorRuntimeEntryGeneration(e, locals, &invalid)
	e.MovRdiFromRbpDisp(domainActorEntry)
	emitDomainActorEntryControl(e, &invalid)
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedOwnerEntryArenaGenerationOffset)
	emitActorBindingQueryEqualV1(c, actorQueryExpectedMapping)
	for _, at := range invalid {
		patchMemoryRuntimeJump(e, at, c.staleAt)
	}
	emitActorBindingQueryDirectoryV1(c)
	emitDomainRequireActiveLifecycle(e, actorQueryRoot, true, c.failAt, nil)
	emitDomainFail(e, c.failAt, runtimeabi.MemoryRuntimeV2StatusOK)
}

func emitActorBindingQueryEpilogueV1(c actorBindingQueryEmitterV1) {
	e := c.e
	e.MovMem64RbpDispRax(actorQueryStatus)
	e.MovRaxFromRbpDisp(actorQueryLocked)
	e.TestRaxRax()
	unlocked := e.JzRel32()
	emitWorkerReleaseRegistryLock(e, actorQueryRoot)
	patchMemoryRuntimeJump(e, unlocked, len(e.Buf))
	e.MovRaxFromRbpDisp(actorQueryHeld)
	e.TestRaxRax()
	released := e.JzRel32()
	emitDomainDirectoryOperationRelease(e, actorQueryRoot)
	patchMemoryRuntimeJump(e, released, len(e.Buf))
	e.MovRaxFromRbpDisp(actorQueryStatus)
	e.Leave()
	e.Ret()
}

func emitActorBindingQueryInputsV1(c actorBindingQueryEmitterV1) {
	e := c.e
	var invalid []int
	for _, local := range []int32{
		actorQueryDomain, actorQueryAuthority, actorQueryOwnerGeneration,
		actorQueryExpectedRow, actorQueryExpectedMapping,
	} {
		e.MovRaxFromRbpDisp(local)
		e.TestRaxRax()
		invalid = append(invalid, e.JzRel32())
	}
	e.MovRaxFromRbpDisp(actorQueryExpectedMapping)
	e.CmpRaxImm32(-1)
	invalid = append(invalid, e.JzRel32())
	e.MovRaxFromRbpDisp(actorQueryOwnerHandle)
	e.SubRaxImm32(1)
	e.CmpRaxImm32(4095)
	invalid = append(invalid, e.JaRel32())
	e.MovRaxFromRbpDisp(actorQueryOwnerKind)
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerActorV2))
	actor := e.JzRel32()
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerTaskV2))
	invalid = append(invalid, e.JnzRel32())
	valid := e.JmpRel32()
	for _, at := range invalid {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	emitDomainFail(e, c.failAt, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, actor, len(e.Buf))
	patchMemoryRuntimeJump(e, valid, len(e.Buf))
}

func emitActorBindingQueryEqualV1(c actorBindingQueryEmitterV1, local int32) {
	emitDomainMovRdxFromRbp(c.e, local)
	c.e.Emit(0x48, 0x39, 0xd0)
	patchMemoryRuntimeJump(c.e, c.e.JnzRel32(), c.staleAt)
}

func emitActorBindingQueryLiteralV1(c actorBindingQueryEmitterV1, value uint64) {
	emitDomainMovRdxImm64(c.e, value)
	c.e.Emit(0x48, 0x39, 0xd0)
	patchMemoryRuntimeJump(c.e, c.e.JnzRel32(), c.staleAt)
}

func emitActorBindingQueryRowV1(c actorBindingQueryEmitterV1) {
	e := c.e
	e.MovRdiFromRbpDisp(actorQueryRow)
	for _, field := range []struct{ offset, local int32 }{
		{0, actorQueryOwnerGeneration}, {464, actorQueryDomain}, {472, actorQueryAuthority},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		emitActorBindingQueryEqualV1(c, field.local)
	}
	e.MovRaxFromRbpDisp(actorQueryOwnerKind)
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerActorV2))
	task := e.JnzRel32()
	e.MovRaxFromRdiDisp(280)
	emitActorBindingQueryLiteralV1(c, 0)
	done := e.JmpRel32()
	patchMemoryRuntimeJump(e, task, len(e.Buf))
	e.MovRaxFromRdiDisp(280)
	emitActorBindingQueryLiteralV1(c, 1)
	patchMemoryRuntimeJump(e, done, len(e.Buf))
}

func emitActorBindingQueryDomainV1(c actorBindingQueryEmitterV1) {
	e := c.e
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle: actorQueryDomain, root: actorQueryRoot, arena: actorQueryArena,
		slot: actorQuerySlot, ordinal: actorQueryOrdinal, failAt: c.failAt,
	})
	e.MovRdiFromRbpDisp(actorQuerySlot)
	for _, field := range []struct{ offset, local int32 }{
		{linuxX64MemoryDomainOwnerHandleOffset, actorQueryOwnerHandle},
		{linuxX64MemoryDomainOwnerGenerationOffset, actorQueryOwnerGeneration},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		emitActorBindingQueryEqualV1(c, field.local)
	}
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{linuxX64MemoryDomainParentOffset, runtimeabi.MemoryProcessRootDomainHandleV2},
		{linuxX64MemoryDomainParentAuthorityOffset, linuxX64MemoryProcessAllocatorAuthorityHandle},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		emitActorBindingQueryLiteralV1(c, field.value)
	}
	e.MovRaxFromRbpDisp(actorQueryOwnerKind)
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerActorV2))
	task := e.JnzRel32()
	emitActorBindingQueryDomainClassV1(c, runtimeabi.MemoryDomainActorV2,
		runtimeabi.MemoryDomainOwnerActorV2, runtimeabi.MemoryActorBudgetBytesV2)
	done := e.JmpRel32()
	patchMemoryRuntimeJump(e, task, len(e.Buf))
	emitActorBindingQueryDomainClassV1(c, runtimeabi.MemoryDomainTaskV2,
		runtimeabi.MemoryDomainOwnerTaskV2, runtimeabi.MemoryTaskBudgetBytesV2)
	patchMemoryRuntimeJump(e, done, len(e.Buf))
	emitDomainLoadParentAuthority(e, actorQueryRoot, actorQueryDomain, actorQueryAuthority,
		actorQueryOrdinal, 0, c.failAt)
	e.MovRaxFromRbpDisp(actorQueryAuthority)
	e.Emit(0x48, 0x39, 0xd0)
	patchMemoryRuntimeJump(e, e.JnzRel32(), c.staleAt)
	e.MovRaxImm64(linuxX64MemoryProcessAllocatorAuthorityHandle)
	e.MovMem64RbpDispRax(actorQueryParentAuthority)
	emitDomainRequireProcessAuthority(e, actorQueryRoot, actorQueryParentAuthority, c.failAt)
}

func emitActorBindingQueryDomainClassV1(
	c actorBindingQueryEmitterV1, kind runtimeabi.MemoryDomainKindV2,
	owner runtimeabi.MemoryDomainOwnerKindV2, budget uint64,
) {
	c.e.MovRaxFromRdiDisp(linuxX64MemoryDomainKindOwnerOffset)
	emitActorBindingQueryLiteralV1(c, uint64(kind)|uint64(owner)<<32)
	c.e.MovRaxFromRdiDisp(linuxX64MemoryDomainBudgetOffset)
	emitActorBindingQueryLiteralV1(c, budget)
}
