package memrt

import (
	"fmt"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

const linuxX64MemoryDomainMoveMaxEntries = 256

// Successor domain_move frame: entries (rdi, 32-byte DomainMoveEntryV2),
// count (rsi), destination_domain (rdx), destination_authority (rcx),
// transfer_kind (r8), logical_bytes (r9) and flags ([rbp+16]). The locals
// continue below the drop locals that the shared drop validation uses.
const (
	domainMoveLocalEntries int32 = dropLocalAuthority - 8*(iota+1)
	domainMoveLocalCount
	domainMoveLocalDestination
	domainMoveLocalDestinationAuthority
	domainMoveLocalTransferKind
	domainMoveLocalLogicalBytes
	domainMoveLocalFlags
	domainMoveLocalRoot
	domainMoveLocalMovedBytes
	domainMoveLocalMovedRequested
	domainMoveLocalCursor
	domainMoveLocalRemaining
	domainMoveLocalDestinationArena
	domainMoveLocalDestinationSlot
	domainMoveLocalDestinationOrdinal
	domainMoveLocalDestinationPage
	domainMoveLocalSourceArena
	domainMoveLocalSourceSlot
	domainMoveLocalSourceOrdinal
	domainMoveLocalSourcePage
	domainMoveLocalDuplicateCursor
	domainMoveLocalIsSpan
	domainMoveLocalDestinationMovedBytes
	domainMoveLocalSourceHandle
	domainMoveLocalSourceScanCursor
	domainMoveLocalSourceTotalRequested
	domainMoveLocalSourceTotalUsable
	domainMoveLocalSourceTotalCount
	domainMoveLocalSourceAuthority
	domainMoveLocalEntryOrdinal
	domainMoveLocalStatus
	domainMoveLocalPinnedSlot
	domainMoveLocalLockedSlot
	domainMoveLocalSlotBound
	domainMoveLocalSameDomain
	domainMoveFrameBytes = 496
)

const domainMoveStackFlags = 16

func buildLinuxX64DomainMoveCandidateObject() (*tobj.Object, error) {
	return (memoryProviderBuilder{}).buildDomainMoveCandidateObject()
}

func (b memoryProviderBuilder) buildDomainMoveCandidateObject() (*tobj.Object, error) {
	obj, err := b.buildTelemetryCandidateObject()
	if err != nil {
		return nil, err
	}
	contract, ok := runtimeabi.MemoryRuntimeV2SymbolContractForName(
		runtimeabi.MemoryRuntimeDomainMoveV2Symbol,
	)
	if !ok || contract.ParamSlots != 7 || contract.ReturnSlots != 1 {
		return nil, fmt.Errorf("memory runtime v2 domain move contract changed")
	}
	emitter := &x64.Emitter{Buf: append([]byte(nil), obj.Code...)}
	obj.Symbols = append([]tobj.Symbol(nil), obj.Symbols...)
	obj.Relocs = append([]tobj.Reloc(nil), obj.Relocs...)
	obj.Data = append([]byte(nil), obj.Data...)
	fatalOffsets := appendMemoryRuntimeFatalMessages(&obj.Data)
	obj.Symbols = append(obj.Symbols, tobj.Symbol{
		Name: contract.Name, Offset: uint32(len(emitter.Buf)),
		Section:      tobj.SymbolSectionCodeV1,
		HasSignature: true, ParamSlots: contract.ParamSlots,
		ReturnSlots: contract.ReturnSlots, HasContractDigest: true,
		ContractDigest: contract.Digest,
	})
	rootRelocAt := emitMemoryRuntimeDomainMoveV2(memoryRuntimeDropEmitter{
		e: emitter, relocs: &obj.Relocs, fatalOffsets: fatalOffsets, hosted: b.hosted,
	})
	obj.Relocs = append(obj.Relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: uint32(rootRelocAt),
	})
	obj.Code = emitter.Buf
	orderLinuxX64MemorySymbols(obj)
	return obj, nil
}

func BuildLinuxX64V2FullObject() (*tobj.Object, error) {
	object, err := sharedLinuxX64DomainMoveCandidateObject()
	if err != nil {
		return nil, err
	}
	profile, err := ValidateProviderObject(object)
	if err != nil {
		return nil, err
	}
	if profile != MemoryRuntimeProviderProfileV2Full {
		return nil, fmt.Errorf("MEMRT1003 embedded memory runtime v2 is not full")
	}
	return object, nil
}

func emitMemoryRuntimeDomainMoveV2(ctx memoryRuntimeDropEmitter) int {
	e := ctx.e
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(domainMoveFrameBytes)
	e.MovMem64RbpDispRdi(domainMoveLocalEntries)
	e.MovMem64RbpDispRsi(domainMoveLocalCount)
	e.MovMem64RbpDispRdx(domainMoveLocalDestination)
	e.MovMem64RbpDispRcx(domainMoveLocalDestinationAuthority)
	e.MovMem64RbpDispR8(domainMoveLocalTransferKind)
	e.MovMem64RbpDispR9(domainMoveLocalLogicalBytes)
	e.MovRaxFromRbpDisp(domainMoveStackFlags)
	e.MovMem64RbpDispRax(domainMoveLocalFlags)
	e.XorEaxEax()
	e.MovMem64RbpDispRax(domainMoveLocalMovedBytes)
	// The frame is never zeroed: the release epilogue must see "nothing
	// pinned, nothing locked" until the acquisition phases record a slot.
	e.MovMem64RbpDispRax(domainMoveLocalPinnedSlot)
	e.MovMem64RbpDispRax(domainMoveLocalLockedSlot)
	rootRelocAt := emitLinuxX64MemoryRootAddress(e)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(domainMoveLocalRoot)
	emitDomainMoveValidateArguments(e)
	emitDomainRequireActiveLifecycle(e, domainMoveLocalRoot, false, 0, ctx.relocs)
	overEpilogueAt := e.JmpRel32()
	failAt := len(e.Buf)
	emitDomainMoveReleaseAndReturn(ctx)
	patchMemoryRuntimeJump(e, overEpilogueAt, len(e.Buf))
	emitWorkerAcquireRegistryLock(e, domainMoveLocalRoot)
	emitDomainRequireActiveLifecycle(e, domainMoveLocalRoot, true, failAt, nil)
	emitDomainMoveResolveDestination(e, failAt)
	emitDomainMoveValidateDestinationAuthority(e, failAt)
	e.MovRaxFromRbpDisp(domainMoveLocalCount)
	e.TestRaxRax()
	emptyAt := e.JzRel32()
	emitDomainMoveValidateSourcePairs(ctx, failAt)
	e.MovRaxFromRbpDisp(domainMoveLocalSameDomain)
	e.TestRaxRax()
	sameDomainLocksAt := e.JnzRel32()
	emitDomainMoveAcquireTransferLocks(ctx, failAt)
	patchMemoryRuntimeJump(e, sameDomainLocksAt, len(e.Buf))
	emitDomainMovePreflightDirect(ctx, failAt)
	emitDomainMoveValidateDestinationBudget(e, failAt)
	e.MovRaxFromRbpDisp(domainMoveLocalSameDomain)
	e.TestRaxRax()
	sameDomainCommitAt := e.JnzRel32()
	emitDomainMoveValidateDestinationCounters(e, failAt)
	emitDomainMoveCommitDirect(ctx, failAt)
	patchMemoryRuntimeJump(e, sameDomainCommitAt, len(e.Buf))
	patchMemoryRuntimeJump(e, emptyAt, len(e.Buf))
	emitTelemetryDomainMoveCommit(e)
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusOK)
	return rootRelocAt
}

func emitDomainMoveValidateArguments(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(domainMoveLocalFlags)
	e.TestRaxRax()
	flagsAt := e.JzRel32()
	emitDomainReturn(e, 0, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, flagsAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainMoveLocalDestinationAuthority)
	e.TestRaxRax()
	authorityAt := e.JnzRel32()
	emitDomainReturn(e, 0, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, authorityAt, len(e.Buf))

	e.MovRaxFromRbpDisp(domainMoveLocalTransferKind)
	e.CmpRaxImm32(int32(runtimeabi.MemoryTransferActorMessageV2))
	kindLowAt := e.JaeRel32()
	emitDomainReturn(e, 0, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, kindLowAt, len(e.Buf))
	e.CmpRaxImm32(int32(runtimeabi.MemoryTransferTaskResultV2))
	kindHighAt := emitAllocateJbeRel32(e)
	emitDomainReturn(e, 0, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, kindHighAt, len(e.Buf))

	e.MovRaxFromRbpDisp(domainMoveLocalCount)
	e.CmpRaxImm32(linuxX64MemoryDomainMoveMaxEntries)
	countAt := emitAllocateJbeRel32(e)
	emitDomainReturn(e, 0, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, countAt, len(e.Buf))
	e.TestRaxRax()
	emptyAt := e.JzRel32()
	e.MovRaxFromRbpDisp(domainMoveLocalEntries)
	e.TestRaxRax()
	entriesAt := e.JnzRel32()
	emitDomainReturn(e, 0, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, entriesAt, len(e.Buf))
	e.Emit(0x48, 0xf7, 0xc0, 0x07, 0, 0, 0)
	alignedAt := e.JzRel32()
	emitDomainReturn(e, 0, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainMoveLocalCount)
	e.Emit(0x48, 0x6b, 0xd0, byte(runtimeabi.MemoryMoveEntryV2Size))
	e.MovRaxFromRbpDisp(domainMoveLocalEntries)
	e.AddRaxRdx()
	rangeAt := e.JaeRel32()
	emitDomainReturn(e, 0, runtimeabi.MemoryRuntimeV2StatusSizeOverflow)
	patchMemoryRuntimeJump(e, rangeAt, len(e.Buf))
	patchMemoryRuntimeJump(e, emptyAt, len(e.Buf))
}

func emitDomainMoveResolveDestination(e *x64.Emitter, failAt int) {
	e.MovRaxFromRbpDisp(domainMoveLocalDestination)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0)
	processAt := e.JzRel32()
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle:  domainMoveLocalDestination,
		root:    domainMoveLocalRoot,
		arena:   domainMoveLocalDestinationArena,
		slot:    domainMoveLocalDestinationSlot,
		ordinal: domainMoveLocalDestinationOrdinal,
		failAt:  failAt,
	})
	doneAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, processAt, len(e.Buf))
	e.XorEaxEax()
	e.MovMem64RbpDispRax(domainMoveLocalDestinationSlot)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

// emitDomainMoveValidateDestinationAuthority requires the destination
// authority argument to be the ACTIVE authority of the resolved
// destination: the embedded process authority for the process domain, the
// record sharing the slot ordinal for a child domain.
func emitDomainMoveValidateDestinationAuthority(e *x64.Emitter, failAt int) {
	e.MovRaxFromRbpDisp(domainMoveLocalDestinationSlot)
	e.TestRaxRax()
	processAt := e.JzRel32()
	emitDomainLoadParentAuthority(
		e, domainMoveLocalRoot, domainMoveLocalDestination,
		domainMoveLocalDestinationAuthority, domainMoveLocalDestinationOrdinal, 0, failAt,
	)
	e.MovRaxFromRbpDisp(domainMoveLocalDestinationAuthority)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	childAt := e.JzRel32()
	emitDomainLockedReturn(
		e, domainMoveLocalRoot, failAt, runtimeabi.MemoryRuntimeV2StatusStaleHandle,
	)
	patchMemoryRuntimeJump(e, processAt, len(e.Buf))
	emitDomainMoveRequireProcessAuthority(e, domainMoveLocalDestinationAuthority, failAt)
	patchMemoryRuntimeJump(e, childAt, len(e.Buf))
}

// emitDomainMoveRequireProcessAuthority reports STALE_HANDLE under the
// lock unless authorityLocal is the ACTIVE embedded process authority.
func emitDomainMoveRequireProcessAuthority(
	e *x64.Emitter,
	authorityLocal int32,
	failAt int,
) {
	emitDomainLoadRootToRdi(e, domainMoveLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootProcessAllocatorAuthorityOffset)
	emitDomainMovRdxFromRbp(e, authorityLocal)
	e.Emit(0x48, 0x39, 0xd0)
	var staleAts []int
	staleAts = append(staleAts, e.JnzRel32())
	emitDomainMovRdxImm64(e, linuxX64MemoryProcessAllocatorAuthorityHandle)
	e.Emit(0x48, 0x39, 0xd0)
	staleAts = append(staleAts, e.JnzRel32())
	e.AddRdiImm32(linuxX64MemoryRootProcessAuthorityRecordOffset)
	e.MovEaxFromRdiDisp(linuxX64MemoryAllocatorAuthorityControlOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryAllocatorAuthorityStateActive))
	staleAts = append(staleAts, e.JnzRel32())
	e.MovRaxFromRdiDisp(linuxX64MemoryAllocatorAuthorityDomainHandleOffset)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0)
	staleAts = append(staleAts, e.JnzRel32())
	invalid := emitAllocatorAuthorityIdentityChecks(e, domainMoveLocalRoot, authorityLocal)
	validAt := e.JmpRel32()
	for _, at := range staleAts {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	for _, at := range invalid {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	emitDomainLockedReturn(
		e, domainMoveLocalRoot, failAt, runtimeabi.MemoryRuntimeV2StatusStaleHandle,
	)
	patchMemoryRuntimeJump(e, validAt, len(e.Buf))
}

// emitDomainMoveValidateSourceAuthority validates the source domain and its
// full authority before it dereferences allocation metadata. A malformed
// source domain is a broken allocation identity and stays MEMRT2007; a valid
// domain with a stale authority remains a recoverable STALE_HANDLE.
func emitDomainMoveValidateSourceAuthority(ctx memoryRuntimeDropEmitter, failAt int) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalDomain)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0)
	processAt := e.JzRel32()
	emitDomainMoveResolveSourceDomainBeforeMetadata(ctx)
	emitDomainLoadParentAuthority(
		e, domainMoveLocalRoot, dropLocalDomain, domainMoveLocalSourceAuthority,
		domainMoveLocalEntryOrdinal, 0, failAt,
	)
	e.MovRaxFromRbpDisp(domainMoveLocalSourceAuthority)
	e.Emit(0x48, 0x39, 0xd0)
	childAt := e.JzRel32()
	emitDomainLockedReturn(
		e, domainMoveLocalRoot, failAt, runtimeabi.MemoryRuntimeV2StatusStaleHandle,
	)
	patchMemoryRuntimeJump(e, processAt, len(e.Buf))
	emitDomainMoveRequireProcessAuthority(e, domainMoveLocalSourceAuthority, failAt)
	patchMemoryRuntimeJump(e, childAt, len(e.Buf))
}

// emitDomainMoveResolveSourceDomainBeforeMetadata bounds and resolves a
// nonprocess source handle without using allocation metadata. The later
// aggregate pass resolves it again into its normal scratch locals.
func emitDomainMoveResolveSourceDomainBeforeMetadata(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalDomain)
	e.TestRaxRax()
	nonzeroAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2007")
	patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	e.MovRcxRax()
	e.Emit(0x48, 0xc1, 0xe9, 0x20) // shr rcx, 32
	e.TestRcxRcx()
	generationAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2007")
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
	e.MovEdxEax()
	e.TestEdxEdx()
	indexAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2007")
	patchMemoryRuntimeJump(e, indexAt, len(e.Buf))
	e.CmpEdxImm32(linuxX64MemoryDomainSlotCount)
	boundedAt := emitDomainJbeRel32(e)
	emitDropFatal(ctx, "MEMRT2007")
	patchMemoryRuntimeJump(e, boundedAt, len(e.Buf))
	e.Emit(0x83, 0xea, 0x01) // sub edx, 1
	e.MovRaxRdx()
	e.MovMem64RbpDispRax(domainMoveLocalEntryOrdinal)

	emitDomainLoadRootToRdi(e, domainMoveLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDomainArenaOffset)
	e.TestRaxRax()
	arenaAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2007")
	patchMemoryRuntimeJump(e, arenaAt, len(e.Buf))
	e.MovMem64RbpDispRax(domainMoveLocalSourceArena)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderVirginCursorOffset)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalEntryOrdinal)
	e.CmpRdxRax()
	issuedAt := emitWorkerJbRel32(e)
	emitDropFatal(ctx, "MEMRT2007")
	patchMemoryRuntimeJump(e, issuedAt, len(e.Buf))
	emitDomainSlotAddressToRax(
		e, domainMoveLocalSourceArena, domainMoveLocalEntryOrdinal,
	)
	e.MovMem64RbpDispRax(domainMoveLocalSourceSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainHandleOffset)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalDomain)
	e.Emit(0x48, 0x39, 0xd0)
	handleAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2007")
	patchMemoryRuntimeJump(e, handleAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainControlOffset)
	e.MovRcxRax()
	e.Emit(0x48, 0xc1, 0xe9, 0x20) // shr rcx, 32
	e.Emit(0x48, 0xc1, 0xea, 0x20) // shr rdx, 32
	e.Emit(0x48, 0x39, 0xd1)       // cmp rcx, rdx
	controlAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2007")
	patchMemoryRuntimeJump(e, controlAt, len(e.Buf))
	e.CmpEaxImm32(int32(linuxX64MemoryDomainStateOpen))
	openAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2007")
	patchMemoryRuntimeJump(e, openAt, len(e.Buf))

	// The authority arena is mandatory after initialization. Check it before
	// the ordinal-derived record address is dereferenced below.
	emitDomainLoadRootToRdi(e, domainMoveLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootAllocatorAuthorityArenaOffset)
	e.TestRaxRax()
	authorityArenaAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2007")
	patchMemoryRuntimeJump(e, authorityArenaAt, len(e.Buf))
}

func emitDomainMovePreflightDirect(ctx memoryRuntimeDropEmitter, failAt int) {
	e := ctx.e
	e.MovRaxFromRbpDisp(domainMoveLocalEntries)
	e.MovMem64RbpDispRax(domainMoveLocalCursor)
	e.MovRaxFromRbpDisp(domainMoveLocalCount)
	e.MovMem64RbpDispRax(domainMoveLocalRemaining)
	e.XorEaxEax()
	e.MovMem64RbpDispRax(domainMoveLocalMovedBytes)
	e.MovMem64RbpDispRax(domainMoveLocalMovedRequested)
	e.MovMem64RbpDispRax(domainMoveLocalDestinationMovedBytes)
	loopAt := len(e.Buf)
	emitDomainMoveLoadCurrentEntry(e)
	emitDomainMoveRejectDuplicate(e, failAt)
	emitDomainMoveValidateCurrentAllocation(ctx, failAt)
	e.MovRaxFromRbpDisp(dropLocalUsable)
	emitDomainMoveAccumulate(e, domainMoveLocalMovedBytes, failAt)
	emitDomainMoveAccumulateDestinationDebit(e, failAt)
	e.MovRaxFromRbpDisp(dropLocalRequested)
	emitDomainMoveAccumulate(e, domainMoveLocalMovedRequested, failAt)
	emitDomainMovePreflightSourceAggregate(ctx, failAt)
	emitDomainMoveAdvanceLoop(e, loopAt)
}

func emitDomainMoveAccumulateDestinationDebit(e *x64.Emitter, failAt int) {
	e.MovRaxFromRbpDisp(dropLocalDomain)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalDestination)
	e.Emit(0x48, 0x39, 0xd0)
	differentAt := e.JnzRel32()
	e.MovRaxFromRbpDisp(dropLocalUsable)
	emitDomainMoveAccumulate(e, domainMoveLocalDestinationMovedBytes, failAt)
	patchMemoryRuntimeJump(e, differentAt, len(e.Buf))
}

func emitDomainMovePreflightSourceAggregate(ctx memoryRuntimeDropEmitter, failAt int) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalDomain)
	e.MovMem64RbpDispRax(domainMoveLocalSourceHandle)
	e.MovRaxFromRbpDisp(domainMoveLocalEntries)
	e.MovMem64RbpDispRax(domainMoveLocalSourceScanCursor)
	e.XorEaxEax()
	e.MovMem64RbpDispRax(domainMoveLocalSourceTotalRequested)
	e.MovMem64RbpDispRax(domainMoveLocalSourceTotalUsable)
	e.MovMem64RbpDispRax(domainMoveLocalSourceTotalCount)
	aggregateLoopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(domainMoveLocalSourceScanCursor)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(runtimeabi.MemoryMoveEntryV2SourceDomainOffset)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalSourceHandle)
	e.Emit(0x48, 0x39, 0xd0)
	differentAt := e.JnzRel32()
	emitDomainMoveLoadEntryAt(e, domainMoveLocalSourceScanCursor)
	emitDomainMoveValidateCurrentAllocation(ctx, failAt)
	e.MovRaxFromRbpDisp(dropLocalRequested)
	emitDomainMoveAccumulate(e, domainMoveLocalSourceTotalRequested, failAt)
	e.MovRaxFromRbpDisp(dropLocalUsable)
	emitDomainMoveAccumulate(e, domainMoveLocalSourceTotalUsable, failAt)
	e.MovRaxFromRbpDisp(domainMoveLocalSourceTotalCount)
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(domainMoveLocalSourceTotalCount)
	patchMemoryRuntimeJump(e, differentAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainMoveLocalSourceScanCursor)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalCursor)
	e.Emit(0x48, 0x39, 0xd0)
	aggregateDoneAt := e.JzRel32()
	e.AddRaxImm32(runtimeabi.MemoryMoveEntryV2Size)
	e.MovMem64RbpDispRax(domainMoveLocalSourceScanCursor)
	aggregateBackAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, aggregateBackAt, aggregateLoopAt)
	patchMemoryRuntimeJump(e, aggregateDoneAt, len(e.Buf))

	e.MovRaxFromRbpDisp(domainMoveLocalSourceHandle)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0)
	processAt := e.JzRel32()
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle:  domainMoveLocalSourceHandle,
		root:    domainMoveLocalRoot,
		arena:   domainMoveLocalSourceArena,
		slot:    domainMoveLocalSourceSlot,
		ordinal: domainMoveLocalSourceOrdinal,
		failAt:  failAt,
	})
	e.MovRaxFromRbpDisp(domainMoveLocalSourceSlot)
	e.MovRdiRax()
	for _, check := range []struct {
		offset int32
		value  int32
	}{
		{linuxX64MemoryDomainRequestedBytesOffset,
			domainMoveLocalSourceTotalRequested},
		{linuxX64MemoryDomainUsableBytesOffset,
			domainMoveLocalSourceTotalUsable},
		{linuxX64MemoryDomainLiveBytesOffset,
			domainMoveLocalSourceTotalUsable},
	} {
		e.MovRaxFromRdiDisp(check.offset)
		emitWorkerMovRdxFromRbpDisp(e, check.value)
		e.Emit(0x48, 0x39, 0xd0)
		enoughAt := e.JaeRel32()
		emitDropFatal(ctx, "MEMRT2008")
		patchMemoryRuntimeJump(e, enoughAt, len(e.Buf))
	}
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainLiveBlocksOffset)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalSourceTotalCount)
	e.Emit(0x48, 0x39, 0xd0)
	blocksAt := e.JaeRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, blocksAt, len(e.Buf))
	patchMemoryRuntimeJump(e, processAt, len(e.Buf))
}

func emitDomainMoveValidateCurrentAllocation(ctx memoryRuntimeDropEmitter, failAt int) {
	e := ctx.e
	// Every caller loads an entry into the shared drop locals. Authenticate its
	// source pair here so aggregate scans and the commit pass cannot look up
	// metadata from an unauthenticated entry.
	emitDomainMoveValidateSourceAuthority(ctx, failAt)
	emitDropLookupMetadata(ctx)
	emitDomainMoveValidateTokenShape(ctx)
	emitDropValidateMetadataPointer(ctx)
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x25)
	emitWorkerUint32(e, int(linuxX64MemoryMetadataKindMask))
	e.CmpEaxImm32(int32(linuxX64MemoryMetadataKindSpan))
	spanAt := e.JzRel32()
	emitDropValidateMetadata(ctx, false, false)
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectRequestedBytesOffset)
	e.MovMem64RbpDispRax(dropLocalRequested)
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectUsableBytesOffset)
	e.MovMem64RbpDispRax(dropLocalUsable)
	e.XorEaxEax()
	e.MovMem64RbpDispRax(domainMoveLocalIsSpan)
	doneAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, spanAt, len(e.Buf))
	emitDropValidateSpan(ctx, false, false)
	e.MovRaxFromRbpDisp(dropLocalSpanBlockSize)
	e.MovMem64RbpDispRax(dropLocalUsable)
	e.MovEaxImm32(1)
	e.MovMem64RbpDispRax(domainMoveLocalIsSpan)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

func emitDomainMoveValidateTokenShape(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalToken)
	e.TestRaxRax()
	nonzeroAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2003")
	patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	e.MovEdxEax()
	e.TestEdxEdx()
	generationAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2003")
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
	e.Emit(0x48, 0xc1, 0xe8, 0x20) // shr rax, 32
	e.TestRaxRax()
	epochAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2003")
	patchMemoryRuntimeJump(e, epochAt, len(e.Buf))
}

func emitDomainMoveRejectDuplicate(e *x64.Emitter, failAt int) {
	e.MovRaxFromRbpDisp(domainMoveLocalEntries)
	e.MovMem64RbpDispRax(domainMoveLocalDuplicateCursor)
	loopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(domainMoveLocalDuplicateCursor)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalCursor)
	e.Emit(0x48, 0x39, 0xd0)
	doneAt := e.JzRel32()
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(runtimeabi.MemoryMoveEntryV2PointerOffset)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalPointer)
	e.Emit(0x48, 0x39, 0xd0)
	nextAt := e.JnzRel32()
	e.MovRaxFromRdiDisp(runtimeabi.MemoryMoveEntryV2TokenOffset)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalToken)
	e.Emit(0x48, 0x39, 0xd0)
	notDuplicateAt := e.JnzRel32()
	emitDomainLockedReturn(
		e, domainMoveLocalRoot, failAt,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
	)
	patchMemoryRuntimeJump(e, notDuplicateAt, len(e.Buf))
	patchMemoryRuntimeJump(e, nextAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainMoveLocalDuplicateCursor)
	e.AddRaxImm32(runtimeabi.MemoryMoveEntryV2Size)
	e.MovMem64RbpDispRax(domainMoveLocalDuplicateCursor)
	backAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, backAt, loopAt)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

func emitDomainMoveLoadCurrentEntry(e *x64.Emitter) {
	emitDomainMoveLoadEntryAt(e, domainMoveLocalCursor)
}

func emitDomainMoveLoadEntryAt(e *x64.Emitter, cursorLocal int32) {
	e.MovRaxFromRbpDisp(domainMoveLocalRoot)
	e.MovMem64RbpDispRax(dropLocalRoot)
	e.MovRaxFromRbpDisp(cursorLocal)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(runtimeabi.MemoryMoveEntryV2PointerOffset)
	e.MovMem64RbpDispRax(dropLocalPointer)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryMoveEntryV2TokenOffset)
	e.MovMem64RbpDispRax(dropLocalToken)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryMoveEntryV2SourceDomainOffset)
	e.MovMem64RbpDispRax(dropLocalDomain)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryMoveEntryV2SourceAuthorityOffset)
	e.MovMem64RbpDispRax(domainMoveLocalSourceAuthority)
}

func emitDomainMoveAccumulate(e *x64.Emitter, totalLocal int32, failAt int) {
	emitWorkerMovRdxFromRbpDisp(e, totalLocal)
	e.AddRaxRdx()
	noOverflowAt := e.JaeRel32()
	emitDomainLockedReturn(
		e, domainMoveLocalRoot, failAt, runtimeabi.MemoryRuntimeV2StatusSizeOverflow,
	)
	patchMemoryRuntimeJump(e, noOverflowAt, len(e.Buf))
	e.MovMem64RbpDispRax(totalLocal)
}

func emitDomainMoveAdvanceLoop(e *x64.Emitter, loopAt int) {
	e.MovRaxFromRbpDisp(domainMoveLocalCursor)
	e.AddRaxImm32(runtimeabi.MemoryMoveEntryV2Size)
	e.MovMem64RbpDispRax(domainMoveLocalCursor)
	e.MovRaxFromRbpDisp(domainMoveLocalRemaining)
	e.Emit(0x48, 0x83, 0xe8, 0x01)
	e.MovMem64RbpDispRax(domainMoveLocalRemaining)
	backAt := e.JnzRel32()
	patchMemoryRuntimeJump(e, backAt, loopAt)
}

func emitDomainMoveValidateDestinationBudget(e *x64.Emitter, failAt int) {
	e.MovRaxFromRbpDisp(domainMoveLocalDestinationSlot)
	e.TestRaxRax()
	processAt := e.JzRel32()
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainLiveBytesOffset)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalMovedBytes)
	e.Emit(0x48, 0x8b, 0x8d) // mov rcx, [rbp+disp32]
	emitWorkerUint32(e, int(domainMoveLocalDestinationMovedBytes))
	e.Emit(0x48, 0x29, 0xca) // sub rdx, rcx
	e.AddRaxRdx()
	noOverflowAt := e.JaeRel32()
	emitDomainLockedReturn(
		e, domainMoveLocalRoot, failAt, runtimeabi.MemoryRuntimeV2StatusBudgetExceeded,
	)
	patchMemoryRuntimeJump(e, noOverflowAt, len(e.Buf))
	e.MovRdxFromRdiDisp(linuxX64MemoryDomainBudgetOffset)
	e.Emit(0x48, 0x85, 0xd2) // test rdx, rdx
	unlimitedAt := e.JzRel32()
	e.Emit(0x48, 0x39, 0xd0)
	budgetAt := emitAllocateJbeRel32(e)
	emitDomainLockedReturn(
		e, domainMoveLocalRoot, failAt, runtimeabi.MemoryRuntimeV2StatusBudgetExceeded,
	)
	patchMemoryRuntimeJump(e, budgetAt, len(e.Buf))
	patchMemoryRuntimeJump(e, unlimitedAt, len(e.Buf))
	patchMemoryRuntimeJump(e, processAt, len(e.Buf))
}

func emitDomainMoveCommitDirect(ctx memoryRuntimeDropEmitter, failAt int) {
	e := ctx.e
	e.MovRaxFromRbpDisp(domainMoveLocalEntries)
	e.MovMem64RbpDispRax(domainMoveLocalCursor)
	e.MovRaxFromRbpDisp(domainMoveLocalCount)
	e.MovMem64RbpDispRax(domainMoveLocalRemaining)
	loopAt := len(e.Buf)
	emitDomainMoveLoadCurrentEntry(e)
	emitDomainMoveValidateCurrentAllocation(ctx, failAt)
	emitDomainMoveDebitSourceDirect(ctx, failAt)
	emitDomainMoveCommitIdentityField(
		e,
		linuxX64MemoryDirectDomainOffset,
		linuxX64MemorySpanDomainTableOffset,
		domainMoveLocalDestination,
	)
	// The allocation identity is the (domain, authority) pair, so the move
	// must retire the source authority together with the source domain.
	// Every later drop revalidates both fields against the caller's pair,
	// and the destination authority was already proved ACTIVE and bound to
	// the destination domain under the registry lock.
	emitDomainMoveCommitIdentityField(
		e,
		linuxX64MemoryDirectAuthorityOffset,
		linuxX64MemorySpanAuthorityTableOffset,
		domainMoveLocalDestinationAuthority,
	)
	emitDomainMoveAdvanceLoop(e, loopAt)
	emitDomainMoveCreditDestination(e)
}

// emitDomainMoveCommitIdentityField stores valueLocal into one identity field
// of the current entry, choosing the direct metadata row or the span block
// record by the entry kind.
func emitDomainMoveCommitIdentityField(
	e *x64.Emitter,
	directOffset, spanOffset, valueLocal int32,
) {
	e.MovRaxFromRbpDisp(domainMoveLocalIsSpan)
	e.TestRaxRax()
	spanAt := e.JnzRel32()
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.AddRaxImm32(directOffset)
	fieldAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, spanAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalSpanBlockRecord)
	e.AddRaxImm32(spanOffset)
	patchMemoryRuntimeJump(e, fieldAt, len(e.Buf))
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(valueLocal)
	e.MovMem64RdiDispRax(0)
}

func emitDomainMoveDebitSourceDirect(ctx memoryRuntimeDropEmitter, failAt int) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalDomain)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0)
	processAt := e.JzRel32()
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle:  dropLocalDomain,
		root:    domainMoveLocalRoot,
		arena:   domainMoveLocalSourceArena,
		slot:    domainMoveLocalSourceSlot,
		ordinal: domainMoveLocalSourceOrdinal,
		failAt:  failAt,
	})
	e.MovRaxFromRbpDisp(domainMoveLocalSourceSlot)
	e.MovRdiRax()
	emitDomainMoveSubCounter(
		ctx, linuxX64MemoryDomainRequestedBytesOffset, dropLocalRequested,
	)
	emitDomainMoveSubCounter(
		ctx, linuxX64MemoryDomainUsableBytesOffset, dropLocalUsable,
	)
	emitDomainMoveSubCounter(
		ctx, linuxX64MemoryDomainLiveBytesOffset, dropLocalUsable,
	)
	e.MovRaxFromRbpDisp(domainMoveLocalSourceSlot)
	e.MovRdiRax()
	emitDomainAddQwordAtRdi(e, linuxX64MemoryDomainLiveBlocksOffset, -1)
	patchMemoryRuntimeJump(e, processAt, len(e.Buf))
}

func emitDomainMoveSubCounter(
	ctx memoryRuntimeDropEmitter,
	domainOffset, valueLocal int32,
) {
	e := ctx.e
	e.Emit(0x49, 0x89, 0xf8) // mov r8, rdi
	e.MovRaxFromRdiDisp(domainOffset)
	emitWorkerMovRdxFromRbpDisp(e, valueLocal)
	e.Emit(0x48, 0x39, 0xd0)
	enoughAt := e.JaeRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, enoughAt, len(e.Buf))
	e.Emit(0x48, 0x29, 0xd0)
	e.Emit(0x4c, 0x89, 0xc7) // mov rdi, r8
	e.MovMem64RdiDispRax(domainOffset)
}

func emitDomainMoveCreditDestination(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(domainMoveLocalDestinationSlot)
	e.TestRaxRax()
	processAt := e.JzRel32()
	e.MovRdiRax()
	emitDomainMoveAddCounter(
		e, linuxX64MemoryDomainRequestedBytesOffset,
		domainMoveLocalMovedRequested,
	)
	emitDomainMoveAddCounter(
		e, linuxX64MemoryDomainUsableBytesOffset, domainMoveLocalMovedBytes,
	)
	emitDomainMoveAddCounter(
		e, linuxX64MemoryDomainLiveBytesOffset, domainMoveLocalMovedBytes,
	)
	e.MovRaxFromRbpDisp(domainMoveLocalCount)
	emitDomainMoveAddCounterFromRax(
		e, linuxX64MemoryDomainLiveBlocksOffset,
	)
	e.MovRaxFromRbpDisp(domainMoveLocalDestinationSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainLiveBytesOffset)
	e.MovRdxFromRdiDisp(linuxX64MemoryDomainPeakLiveBytesOffset)
	e.Emit(0x48, 0x39, 0xd0)
	notPeakAt := emitAllocateJbeRel32(e)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainPeakLiveBytesOffset)
	patchMemoryRuntimeJump(e, notPeakAt, len(e.Buf))
	patchMemoryRuntimeJump(e, processAt, len(e.Buf))
}

func emitDomainMoveAddCounter(e *x64.Emitter, offset, valueLocal int32) {
	e.MovRaxFromRbpDisp(valueLocal)
	emitDomainMoveAddCounterFromRax(e, offset)
}

func emitDomainMoveAddCounterFromRax(e *x64.Emitter, offset int32) {
	e.MovRdxRax()
	e.MovRaxFromRbpDisp(domainMoveLocalDestinationSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(offset)
	e.AddRaxRdx()
	e.MovMem64RdiDispRax(offset)
}

func emitDropIncrementCurrentDomainPending(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalDomain)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0)
	processAt := e.JzRel32()
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle:  dropLocalDomain,
		root:    dropLocalRoot,
		arena:   dropLocalRemoteArena,
		slot:    dropLocalOwnerTLS,
		ordinal: dropLocalRemoteLane,
		// A remote finish is cleanup of a recorded live allocation. Permit it
		// to publish pending work after close admission has made the child
		// CLOSING; new allocation admission remains OPEN-only.
		allowClosing: true,
	})
	e.MovRaxFromRbpDisp(dropLocalOwnerTLS)
	e.MovRdiRax()
	emitDomainAddQwordAtRdi(e, linuxX64MemoryDomainRemotePendingOffset, 1)
	patchMemoryRuntimeJump(e, processAt, len(e.Buf))
}

func emitAllocateDebitRemoteDomain(e *x64.Emitter, span bool) {
	e.MovRaxFromRbpDisp(allocateLocalRemoteDomain)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0)
	processAt := e.JzRel32()
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle:  allocateLocalRemoteDomain,
		root:    allocateLocalRoot,
		arena:   allocateLocalDomainArena,
		slot:    allocateLocalDomainSlot,
		ordinal: allocateLocalDomainOrdinal,
		// The queued allocation predates close admission. Draining it must be
		// able to settle its child counters while the child is CLOSING.
		allowClosing: true,
	})
	e.MovRaxFromRbpDisp(allocateLocalDomainSlot)
	e.MovRdiRax()
	emitAllocateSubDomainCounter(
		e, linuxX64MemoryDomainRequestedBytesOffset,
		allocateLocalTelemetryRequested,
	)
	usableLocal := allocateLocalRemoteMapping
	if span {
		usableLocal = allocateLocalSpanBlockSize
	}
	emitAllocateSubDomainCounter(
		e, linuxX64MemoryDomainUsableBytesOffset, usableLocal,
	)
	emitAllocateSubDomainCounter(
		e, linuxX64MemoryDomainLiveBytesOffset, usableLocal,
	)
	for _, offset := range []int32{
		linuxX64MemoryDomainLiveBlocksOffset,
		linuxX64MemoryDomainRemotePendingOffset,
	} {
		e.MovRaxFromRbpDisp(allocateLocalDomainSlot)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(offset)
		e.TestRaxRax()
		nonzeroAt := e.JnzRel32()
		emitAllocateRemoteCorruptReturn(e)
		patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
		e.Emit(0x48, 0x83, 0xe8, 0x01)
		e.MovMem64RdiDispRax(offset)
	}
	patchMemoryRuntimeJump(e, processAt, len(e.Buf))
}

func emitAllocateSubDomainCounter(e *x64.Emitter, offset, valueLocal int32) {
	e.Emit(0x49, 0x89, 0xf8)
	e.MovRaxFromRdiDisp(offset)
	emitWorkerMovRdxFromRbpDisp(e, valueLocal)
	e.Emit(0x48, 0x39, 0xd0)
	enoughAt := e.JaeRel32()
	emitAllocateRemoteCorruptReturn(e)
	patchMemoryRuntimeJump(e, enoughAt, len(e.Buf))
	e.Emit(0x48, 0x29, 0xd0)
	e.Emit(0x4c, 0x89, 0xc7)
	e.MovMem64RdiDispRax(offset)
}
