package memrt

import (
	"fmt"
	"math"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const linuxX64MemoryDomainMoveMaxEntries = 256

const (
	linuxX64MemoryDomainMoveMaxUniqueSlots            = linuxX64MemoryDomainMoveMaxEntries + 1
	linuxX64MemoryDomainMovePreparedRecordBytes int32 = 40

	domainMovePreparedDomainFieldOffset int32 = 8 * iota
	domainMovePreparedAuthorityFieldOffset
	domainMovePreparedSourceSlotOffset
	domainMovePreparedRequestedOffset
	domainMovePreparedUsableOffset
)

const (
	domainMoveLocalEntries int32 = dropLocalDomainOperationAcquired - 8*(iota+1)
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
	domainMoveLocalDestinationAuthorityArena
	domainMoveLocalDestinationSlot
	domainMoveLocalDestinationAuthoritySlot
	domainMoveLocalDestinationOrdinal
	domainMoveLocalDestinationPage
	domainMoveLocalSourceArena
	domainMoveLocalSourceSlot
	domainMoveLocalSourceOrdinal
	domainMoveLocalSourcePage
	domainMoveLocalDuplicateCursor
	domainMoveLocalIsSpan
	domainMoveLocalDestinationMovedBytes
	domainMoveLocalDestinationMovedRequested
	domainMoveLocalSourceHandle
	domainMoveLocalSourceAuthority
	domainMoveLocalSourceAuthoritySlot
	domainMoveLocalSourceScanCursor
	domainMoveLocalSourceTotalRequested
	domainMoveLocalSourceTotalUsable
	domainMoveLocalSourceTotalCount
	domainMoveLocalDestinationMovedCount
	domainMoveLocalUniqueCount
	domainMoveLocalPinnedCount
	domainMoveLocalLockedCount
	domainMoveLocalInsertIndex
	domainMoveLocalShiftIndex
	domainMoveLocalPreparedCursor
	domainMoveLocalPreparedOuter
	domainMoveLocalPreparedInner

	domainMoveUniqueSlotsBase     int32 = -2720
	domainMovePreparedRecordsBase       = domainMoveUniqueSlotsBase -
		linuxX64MemoryDomainMoveMaxEntries*linuxX64MemoryDomainMovePreparedRecordBytes
	domainMoveFrameBytes = -domainMovePreparedRecordsBase
)

func buildLinuxX64DomainMoveCandidateObject() (*tobj.Object, error) {
	obj, err := buildLinuxX64TelemetryCandidateObject()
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
		Name: contract.Name, Section: tobj.SymbolSectionCodeV1,
		Offset:       uint32(len(emitter.Buf)),
		HasSignature: true, ParamSlots: contract.ParamSlots,
		ReturnSlots: contract.ReturnSlots, HasContractDigest: true,
		ContractDigest: contract.Digest,
	})
	rootRelocAt := emitMemoryRuntimeDomainMoveV2(memoryRuntimeDropEmitter{
		e: emitter, relocs: &obj.Relocs, fatalOffsets: fatalOffsets,
	})
	obj.Relocs = append(obj.Relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: uint32(rootRelocAt),
	})
	obj.Code = emitter.Buf
	orderLinuxX64MemorySymbols(obj)
	return obj, nil
}

func BuildLinuxX64V2FullObject() (*tobj.Object, error) {
	object, err := buildLinuxX64DomainMoveCandidateObject()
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
	e.MovRaxFromRbpDisp(16)
	e.MovMem64RbpDispRax(domainMoveLocalFlags)
	e.XorEaxEax()
	e.MovMem64RbpDispRax(domainMoveLocalMovedBytes)
	rootRelocAt := emitLinuxX64MemoryRootAddress(e)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(domainMoveLocalRoot)
	emitDomainRequireActiveLifecycle(e, domainMoveLocalRoot, false, false)
	emitDomainMoveValidateArguments(e)
	emitWorkerAcquireRegistryLock(e, domainMoveLocalRoot)
	emitDomainRequireActiveLifecycle(e, domainMoveLocalRoot, true, false)
	emitDomainLoadArenas(
		e,
		domainMoveLocalRoot,
		domainMoveLocalDestinationArena,
		domainMoveLocalDestinationAuthorityArena,
		false,
	)
	emitDomainMoveResolveDestination(e)
	e.MovRaxFromRbpDisp(domainMoveLocalCount)
	e.TestRaxRax()
	emptyAt := e.JzRel32()
	emitDomainMovePrepareTransferSet(ctx)
	emitDomainMovePreflightAllocations(ctx)
	e.MovRaxFromRbpDisp(domainMoveLocalMovedRequested)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalLogicalBytes)
	e.Emit(0x48, 0x39, 0xd0)
	logicalAt := e.JzRel32()
	emitDomainMoveGuardedReturn(
		ctx,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
	)
	patchMemoryRuntimeJump(e, logicalAt, len(e.Buf))
	emitDomainMoveValidateSourceAggregates(ctx)
	emitDomainMoveValidateDestinationBudget(ctx)
	e.MovRaxFromRbpDisp(domainMoveLocalCount)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalDestinationMovedCount)
	e.Emit(0x48, 0x39, 0xd0)
	commitAt := e.JnzRel32()
	emitDomainMoveGuardedReturn(ctx, runtimeabi.MemoryRuntimeV2StatusOK)
	patchMemoryRuntimeJump(e, commitAt, len(e.Buf))
	emitDomainMoveCommitPrepared(ctx)
	emitTelemetryDomainMoveCommit(e)
	emitDomainMoveGuardedReturn(ctx, runtimeabi.MemoryRuntimeV2StatusOK)
	patchMemoryRuntimeJump(e, emptyAt, len(e.Buf))
	emitDomainLockedReturn(
		e, domainMoveLocalRoot, false, runtimeabi.MemoryRuntimeV2StatusOK,
	)
	return rootRelocAt
}

func emitDomainMoveValidateArguments(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(domainMoveLocalFlags)
	e.TestRaxRax()
	flagsAt := e.JzRel32()
	emitDomainReturn(e, false, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, flagsAt, len(e.Buf))

	e.MovRaxFromRbpDisp(domainMoveLocalTransferKind)
	e.CmpRaxImm32(int32(runtimeabi.MemoryTransferActorMessageV2))
	kindLowAt := e.JaeRel32()
	emitDomainReturn(e, false, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, kindLowAt, len(e.Buf))
	e.CmpRaxImm32(int32(runtimeabi.MemoryTransferTaskResultV2))
	kindHighAt := emitAllocateJbeRel32(e)
	emitDomainReturn(e, false, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, kindHighAt, len(e.Buf))

	e.MovRaxFromRbpDisp(domainMoveLocalCount)
	e.CmpRaxImm32(linuxX64MemoryDomainMoveMaxEntries)
	countAt := emitAllocateJbeRel32(e)
	emitDomainReturn(e, false, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, countAt, len(e.Buf))
	e.TestRaxRax()
	emptyAt := e.JzRel32()
	e.MovRaxFromRbpDisp(domainMoveLocalEntries)
	e.TestRaxRax()
	entriesAt := e.JnzRel32()
	emitDomainReturn(e, false, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, entriesAt, len(e.Buf))
	e.Emit(0x48, 0xf7, 0xc0, 0x07, 0, 0, 0)
	alignedAt := e.JzRel32()
	emitDomainReturn(e, false, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainMoveLocalCount)
	e.Emit(0x48, 0x6b, 0xd0, byte(runtimeabi.MemoryMoveEntryV2Size))
	e.MovRaxFromRbpDisp(domainMoveLocalEntries)
	e.AddRaxRdx()
	rangeAt := e.JaeRel32()
	emitDomainReturn(e, false, runtimeabi.MemoryRuntimeV2StatusSizeOverflow)
	patchMemoryRuntimeJump(e, rangeAt, len(e.Buf))
	doneAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, emptyAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainMoveLocalEntries)
	e.TestRaxRax()
	emptyEntriesAt := e.JzRel32()
	emitDomainReturn(e, false, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, emptyEntriesAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainMoveLocalLogicalBytes)
	e.TestRaxRax()
	emptyLogicalAt := e.JzRel32()
	emitDomainReturn(e, false, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, emptyLogicalAt, len(e.Buf))
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

func emitDomainMoveResolveDestination(e *x64.Emitter) {
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle:         domainMoveLocalDestination,
		authority:      domainMoveLocalDestinationAuthority,
		root:           domainMoveLocalRoot,
		arena:          domainMoveLocalDestinationArena,
		authorityArena: domainMoveLocalDestinationAuthorityArena,
		slot:           domainMoveLocalDestinationSlot,
		authoritySlot:  domainMoveLocalDestinationAuthoritySlot,
		ordinal:        domainMoveLocalDestinationOrdinal,
		page:           domainMoveLocalDestinationPage,
	})
}

func emitDomainMovePrepareTransferSet(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.XorEaxEax()
	for _, local := range []int32{
		domainMoveLocalUniqueCount,
		domainMoveLocalPinnedCount,
		domainMoveLocalLockedCount,
	} {
		e.MovMem64RbpDispRax(local)
	}
	emitDomainMoveInsertUniqueSlot(e, domainMoveLocalDestinationSlot)
	e.MovRaxFromRbpDisp(domainMoveLocalEntries)
	e.MovMem64RbpDispRax(domainMoveLocalCursor)
	e.MovRaxFromRbpDisp(domainMoveLocalCount)
	e.MovMem64RbpDispRax(domainMoveLocalRemaining)
	pairLoopAt := len(e.Buf)
	emitDomainMoveLoadCurrentEntry(e)
	emitDomainMoveRejectDuplicate(e)
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle:         dropLocalDomain,
		authority:      dropLocalAuthority,
		root:           domainMoveLocalRoot,
		arena:          domainMoveLocalDestinationArena,
		authorityArena: domainMoveLocalDestinationAuthorityArena,
		slot:           domainMoveLocalSourceSlot,
		authoritySlot:  domainMoveLocalSourceAuthoritySlot,
		ordinal:        domainMoveLocalSourceOrdinal,
		page:           domainMoveLocalSourcePage,
	})
	emitDomainMoveInsertUniqueSlot(e, domainMoveLocalSourceSlot)
	emitDomainMoveAdvanceLoop(e, pairLoopAt)

	pinLoopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(domainMoveLocalPinnedCount)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalUniqueCount)
	e.Emit(0x48, 0x39, 0xd0)
	pinsDoneAt := e.JzRel32()
	emitDomainMoveLoadUniqueAt(e, domainMoveLocalPinnedCount)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainOperationPinsOffset)
	e.TestRaxRax()
	lockClearAt := e.JgeRel32()
	emitDomainMoveGuardedReturn(ctx, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, lockClearAt, len(e.Buf))
	emitDomainMovRdxImm64(e, math.MaxInt64)
	e.Emit(0x48, 0x39, 0xd0)
	pinAvailableAt := emitWorkerJbRel32(e)
	emitDomainMoveGuardedReturn(ctx, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, pinAvailableAt, len(e.Buf))
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainOperationPinsOffset)
	e.MovRaxFromRbpDisp(domainMoveLocalPinnedCount)
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(domainMoveLocalPinnedCount)
	pinBackAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, pinBackAt, pinLoopAt)
	patchMemoryRuntimeJump(e, pinsDoneAt, len(e.Buf))

	lockLoopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(domainMoveLocalLockedCount)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalUniqueCount)
	e.Emit(0x48, 0x39, 0xd0)
	locksDoneAt := e.JzRel32()
	emitDomainMoveLoadUniqueAt(e, domainMoveLocalLockedCount)
	e.AddRaxImm32(linuxX64MemoryDomainOperationPinsOffset)
	e.MovRdiRax()
	emitDomainMovRdxImm64(e, uint64(1)<<63|1)
	e.MovRaxRdx()
	e.MovR8Rax()
	e.MovEaxImm32(1)
	e.LockCmpxchgMem64RdiPtrR8()
	lockedAt := e.JzRel32()
	emitDomainMoveGuardedReturn(ctx, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, lockedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainMoveLocalLockedCount)
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(domainMoveLocalLockedCount)
	lockBackAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, lockBackAt, lockLoopAt)
	patchMemoryRuntimeJump(e, locksDoneAt, len(e.Buf))
}

func emitDomainMoveInsertUniqueSlot(e *x64.Emitter, slotLocal int32) {
	e.XorEaxEax()
	e.MovMem64RbpDispRax(domainMoveLocalInsertIndex)
	scanAt := len(e.Buf)
	e.MovRaxFromRbpDisp(domainMoveLocalInsertIndex)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalUniqueCount)
	e.Emit(0x48, 0x39, 0xd0)
	atEndAt := e.JzRel32()
	emitDomainMoveLoadUniqueAt(e, domainMoveLocalInsertIndex)
	emitWorkerMovRdxFromRbpDisp(e, slotLocal)
	e.Emit(0x48, 0x39, 0xd0)
	alreadyPresentAt := e.JzRel32()
	insertBeforeAt := emitAllocateJaRel32(e)
	e.MovRaxFromRbpDisp(domainMoveLocalInsertIndex)
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(domainMoveLocalInsertIndex)
	scanBackAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, scanBackAt, scanAt)

	insertAt := len(e.Buf)
	patchMemoryRuntimeJump(e, atEndAt, insertAt)
	patchMemoryRuntimeJump(e, insertBeforeAt, insertAt)
	e.MovRaxFromRbpDisp(domainMoveLocalUniqueCount)
	e.MovMem64RbpDispRax(domainMoveLocalShiftIndex)
	shiftAt := len(e.Buf)
	e.MovRaxFromRbpDisp(domainMoveLocalShiftIndex)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalInsertIndex)
	e.Emit(0x48, 0x39, 0xd0)
	storeAt := e.JzRel32()
	e.Emit(0x48, 0x83, 0xe8, 0x01)
	e.MovMem64RbpDispRax(domainMoveLocalShiftIndex)
	emitDomainMoveLoadUniqueAt(e, domainMoveLocalShiftIndex)
	e.MovRdxRax()
	e.MovRaxFromRbpDisp(domainMoveLocalShiftIndex)
	e.AddRaxImm32(1)
	e.MovRcxRax()
	emitDomainMoveStoreUniqueRdxAtRcx(e)
	shiftBackAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, shiftBackAt, shiftAt)
	patchMemoryRuntimeJump(e, storeAt, len(e.Buf))
	emitWorkerMovRdxFromRbpDisp(e, slotLocal)
	e.MovRaxFromRbpDisp(domainMoveLocalInsertIndex)
	e.MovRcxRax()
	emitDomainMoveStoreUniqueRdxAtRcx(e)
	e.MovRaxFromRbpDisp(domainMoveLocalUniqueCount)
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(domainMoveLocalUniqueCount)
	patchMemoryRuntimeJump(e, alreadyPresentAt, len(e.Buf))
}

func emitDomainMoveLoadUniqueAt(e *x64.Emitter, indexLocal int32) {
	e.LeaRaxRbpDisp(domainMoveUniqueSlotsBase)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(indexLocal)
	e.MovRcxRax()
	e.Emit(0x48, 0x8b, 0x04, 0xcf) // mov rax, [rdi+rcx*8]
}

func emitDomainMoveStoreUniqueRdxAtRcx(e *x64.Emitter) {
	e.LeaRaxRbpDisp(domainMoveUniqueSlotsBase)
	e.MovRdiRax()
	e.Emit(0x48, 0x89, 0x14, 0xcf) // mov [rdi+rcx*8], rdx
}

func emitDomainMovePreflightAllocations(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(domainMoveLocalEntries)
	e.MovMem64RbpDispRax(domainMoveLocalCursor)
	e.MovRaxFromRbpDisp(domainMoveLocalCount)
	e.MovMem64RbpDispRax(domainMoveLocalRemaining)
	e.XorEaxEax()
	e.MovMem64RbpDispRax(domainMoveLocalMovedBytes)
	e.MovMem64RbpDispRax(domainMoveLocalMovedRequested)
	e.MovMem64RbpDispRax(domainMoveLocalDestinationMovedBytes)
	e.MovMem64RbpDispRax(domainMoveLocalDestinationMovedRequested)
	e.MovMem64RbpDispRax(domainMoveLocalDestinationMovedCount)
	e.LeaRaxRbpDisp(domainMovePreparedRecordsBase)
	e.MovMem64RbpDispRax(domainMoveLocalPreparedCursor)
	loopAt := len(e.Buf)
	emitDomainMoveLoadCurrentEntry(e)
	emitDomainMoveResolveStableSourceSlot(e)
	emitDomainMoveValidateCurrentAllocation(ctx)
	e.MovRaxFromRbpDisp(dropLocalUsable)
	emitDomainMoveAccumulate(ctx, domainMoveLocalMovedBytes)
	emitDomainMoveAccumulateDestinationDebit(ctx)
	e.MovRaxFromRbpDisp(dropLocalRequested)
	emitDomainMoveAccumulate(ctx, domainMoveLocalMovedRequested)
	emitDomainMoveStorePreparedRecord(e)
	emitDomainMoveAdvanceLoop(e, loopAt)
}

func emitDomainMoveResolveStableSourceSlot(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(dropLocalDomain)
	e.MovEdxEax()
	e.Emit(0x83, 0xea, 0x01) // sub edx, 1
	e.ShlRdxImm8(linuxX64MemoryDomainSlotShift)
	e.MovRaxFromRbpDisp(domainMoveLocalDestinationArena)
	e.AddRaxImm32(linuxX64MemoryDomainHeaderBytes)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(domainMoveLocalSourceSlot)
}

func emitDomainMoveStorePreparedRecord(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(domainMoveLocalPreparedCursor)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(domainMoveLocalIsSpan)
	e.TestRaxRax()
	spanAt := e.JnzRel32()
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.AddRaxImm32(linuxX64MemoryDirectDomainOffset)
	e.MovMem64RdiDispRax(domainMovePreparedDomainFieldOffset)
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.AddRaxImm32(linuxX64MemoryDirectAuthorityOffset)
	e.MovMem64RdiDispRax(domainMovePreparedAuthorityFieldOffset)
	fieldsReadyAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, spanAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalSpanBlockRecord)
	e.AddRaxImm32(linuxX64MemorySpanDomainTableOffset)
	e.MovMem64RdiDispRax(domainMovePreparedDomainFieldOffset)
	e.MovRaxFromRbpDisp(dropLocalSpanBlockRecord)
	e.AddRaxImm32(linuxX64MemorySpanAuthorityTableOffset)
	e.MovMem64RdiDispRax(domainMovePreparedAuthorityFieldOffset)
	patchMemoryRuntimeJump(e, fieldsReadyAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainMoveLocalSourceSlot)
	e.MovMem64RdiDispRax(domainMovePreparedSourceSlotOffset)
	e.MovRaxFromRbpDisp(dropLocalRequested)
	e.MovMem64RdiDispRax(domainMovePreparedRequestedOffset)
	e.MovRaxFromRbpDisp(dropLocalUsable)
	e.MovMem64RdiDispRax(domainMovePreparedUsableOffset)
	e.MovRaxFromRbpDisp(domainMoveLocalPreparedCursor)
	e.AddRaxImm32(linuxX64MemoryDomainMovePreparedRecordBytes)
	e.MovMem64RbpDispRax(domainMoveLocalPreparedCursor)
}

func emitDomainMoveAccumulateDestinationDebit(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalDomain)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalDestination)
	e.Emit(0x48, 0x39, 0xd0)
	differentAt := e.JnzRel32()
	e.MovRaxFromRbpDisp(dropLocalAuthority)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalDestinationAuthority)
	e.Emit(0x48, 0x39, 0xd0)
	differentAuthorityAt := e.JnzRel32()
	e.MovRaxFromRbpDisp(dropLocalUsable)
	emitDomainMoveAccumulate(ctx, domainMoveLocalDestinationMovedBytes)
	e.MovRaxFromRbpDisp(dropLocalRequested)
	emitDomainMoveAccumulate(ctx, domainMoveLocalDestinationMovedRequested)
	e.MovRaxFromRbpDisp(domainMoveLocalDestinationMovedCount)
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(domainMoveLocalDestinationMovedCount)
	patchMemoryRuntimeJump(e, differentAuthorityAt, len(e.Buf))
	patchMemoryRuntimeJump(e, differentAt, len(e.Buf))
}

func emitDomainMoveValidateSourceAggregates(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.LeaRaxRbpDisp(domainMovePreparedRecordsBase)
	e.MovMem64RbpDispRax(domainMoveLocalPreparedOuter)
	outerLoopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(domainMoveLocalPreparedOuter)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalPreparedCursor)
	e.Emit(0x48, 0x39, 0xd0)
	doneAt := e.JzRel32()
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(domainMovePreparedSourceSlotOffset)
	e.MovMem64RbpDispRax(domainMoveLocalSourceSlot)
	e.LeaRaxRbpDisp(domainMovePreparedRecordsBase)
	e.MovMem64RbpDispRax(domainMoveLocalPreparedInner)
	priorLoopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(domainMoveLocalPreparedInner)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalPreparedOuter)
	e.Emit(0x48, 0x39, 0xd0)
	firstSourceAt := e.JzRel32()
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(domainMovePreparedSourceSlotOffset)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalSourceSlot)
	e.Emit(0x48, 0x39, 0xd0)
	alreadyCheckedAt := e.JzRel32()
	e.MovRaxFromRbpDisp(domainMoveLocalPreparedInner)
	e.AddRaxImm32(linuxX64MemoryDomainMovePreparedRecordBytes)
	e.MovMem64RbpDispRax(domainMoveLocalPreparedInner)
	priorBackAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, priorBackAt, priorLoopAt)
	patchMemoryRuntimeJump(e, firstSourceAt, len(e.Buf))

	e.XorEaxEax()
	e.MovMem64RbpDispRax(domainMoveLocalSourceTotalRequested)
	e.MovMem64RbpDispRax(domainMoveLocalSourceTotalUsable)
	e.MovMem64RbpDispRax(domainMoveLocalSourceTotalCount)
	e.LeaRaxRbpDisp(domainMovePreparedRecordsBase)
	e.MovMem64RbpDispRax(domainMoveLocalPreparedInner)
	aggregateLoopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(domainMoveLocalPreparedInner)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalPreparedCursor)
	e.Emit(0x48, 0x39, 0xd0)
	aggregateDoneAt := e.JzRel32()
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(domainMovePreparedSourceSlotOffset)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalSourceSlot)
	e.Emit(0x48, 0x39, 0xd0)
	differentAt := e.JnzRel32()
	e.MovRaxFromRdiDisp(domainMovePreparedRequestedOffset)
	emitDomainMoveAccumulate(ctx, domainMoveLocalSourceTotalRequested)
	e.MovRaxFromRdiDisp(domainMovePreparedUsableOffset)
	emitDomainMoveAccumulate(ctx, domainMoveLocalSourceTotalUsable)
	e.MovRaxFromRbpDisp(domainMoveLocalSourceTotalCount)
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(domainMoveLocalSourceTotalCount)
	patchMemoryRuntimeJump(e, differentAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainMoveLocalPreparedInner)
	e.AddRaxImm32(linuxX64MemoryDomainMovePreparedRecordBytes)
	e.MovMem64RbpDispRax(domainMoveLocalPreparedInner)
	aggregateBackAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, aggregateBackAt, aggregateLoopAt)
	patchMemoryRuntimeJump(e, aggregateDoneAt, len(e.Buf))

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
			domainMoveLocalSourceTotalRequested},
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
	advanceAt := len(e.Buf)
	patchMemoryRuntimeJump(e, alreadyCheckedAt, advanceAt)
	e.MovRaxFromRbpDisp(domainMoveLocalPreparedOuter)
	e.AddRaxImm32(linuxX64MemoryDomainMovePreparedRecordBytes)
	e.MovMem64RbpDispRax(domainMoveLocalPreparedOuter)
	outerBackAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, outerBackAt, outerLoopAt)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

func emitDomainMoveValidateCurrentAllocation(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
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

func emitDomainMoveRejectDuplicate(e *x64.Emitter) {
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
	pointerDiffersAt := e.JnzRel32()
	emitDomainLockedReturn(
		e, domainMoveLocalRoot, false,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
	)
	patchMemoryRuntimeJump(e, pointerDiffersAt, len(e.Buf))
	e.MovRaxFromRdiDisp(runtimeabi.MemoryMoveEntryV2TokenOffset)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalToken)
	e.Emit(0x48, 0x39, 0xd0)
	nextAt := e.JnzRel32()
	emitDomainLockedReturn(
		e, domainMoveLocalRoot, false,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
	)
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
	e.MovMem64RbpDispRax(dropLocalAuthority)
}

func emitDomainMoveAccumulate(ctx memoryRuntimeDropEmitter, totalLocal int32) {
	e := ctx.e
	emitWorkerMovRdxFromRbpDisp(e, totalLocal)
	e.AddRaxRdx()
	noOverflowAt := e.JaeRel32()
	emitDomainMoveGuardedReturn(ctx, runtimeabi.MemoryRuntimeV2StatusSizeOverflow)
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

func emitDomainMoveValidateDestinationBudget(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(domainMoveLocalDestinationSlot)
	e.MovRdiRax()
	for _, check := range []struct {
		offset     int32
		totalLocal int32
		sameLocal  int32
	}{
		{linuxX64MemoryDomainLiveBytesOffset,
			domainMoveLocalMovedRequested,
			domainMoveLocalDestinationMovedRequested},
		{linuxX64MemoryDomainRequestedBytesOffset,
			domainMoveLocalMovedRequested,
			domainMoveLocalDestinationMovedRequested},
		{linuxX64MemoryDomainUsableBytesOffset,
			domainMoveLocalMovedBytes,
			domainMoveLocalDestinationMovedBytes},
		{linuxX64MemoryDomainLiveBlocksOffset,
			domainMoveLocalCount,
			domainMoveLocalDestinationMovedCount},
	} {
		emitDomainMoveNetValue(ctx, check.totalLocal, check.sameLocal)
		e.MovRdxRax()
		e.MovRaxFromRbpDisp(domainMoveLocalDestinationSlot)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(check.offset)
		e.AddRaxRdx()
		noOverflowAt := e.JaeRel32()
		emitDomainMoveGuardedReturn(
			ctx, runtimeabi.MemoryRuntimeV2StatusResourceExhausted,
		)
		patchMemoryRuntimeJump(e, noOverflowAt, len(e.Buf))
	}
	emitDomainMoveNetValue(
		ctx,
		domainMoveLocalMovedRequested,
		domainMoveLocalDestinationMovedRequested,
	)
	e.MovRdxRax()
	e.MovRaxFromRbpDisp(domainMoveLocalDestinationSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainLiveBytesOffset)
	e.AddRaxRdx()
	e.MovR8Rax()
	e.MovRdxFromRdiDisp(linuxX64MemoryDomainBudgetOffset)
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainKindOwnerOffset)
	e.CmpEaxImm32(int32(runtimeabi.MemoryDomainProcessV2))
	nonprocessAt := e.JnzRel32()
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessLiveCapBytesV2)
	patchMemoryRuntimeJump(e, nonprocessAt, len(e.Buf))
	e.Emit(0x4c, 0x89, 0xc0) // mov rax, r8
	e.Emit(0x48, 0x39, 0xd0)
	budgetAt := emitAllocateJbeRel32(e)
	emitDomainMoveGuardedReturn(ctx, runtimeabi.MemoryRuntimeV2StatusBudgetExceeded)
	patchMemoryRuntimeJump(e, budgetAt, len(e.Buf))
}

func emitDomainMoveNetValue(
	ctx memoryRuntimeDropEmitter,
	totalLocal, sameLocal int32,
) {
	e := ctx.e
	e.MovRaxFromRbpDisp(totalLocal)
	emitWorkerMovRdxFromRbpDisp(e, sameLocal)
	e.Emit(0x48, 0x29, 0xd0) // sub rax, rdx
	validAt := e.JaeRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, validAt, len(e.Buf))
}

func emitDomainMoveCommitPrepared(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.LeaRaxRbpDisp(domainMovePreparedRecordsBase)
	e.MovMem64RbpDispRax(domainMoveLocalCursor)
	e.MovRaxFromRbpDisp(domainMoveLocalCount)
	e.MovMem64RbpDispRax(domainMoveLocalRemaining)
	loopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(domainMoveLocalCursor)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(domainMovePreparedSourceSlotOffset)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalDestinationSlot)
	e.Emit(0x48, 0x39, 0xd0)
	sameAt := e.JzRel32()
	for _, counter := range []struct {
		offset       int32
		recordOffset int32
	}{
		{linuxX64MemoryDomainRequestedBytesOffset,
			domainMovePreparedRequestedOffset},
		{linuxX64MemoryDomainUsableBytesOffset,
			domainMovePreparedUsableOffset},
		{linuxX64MemoryDomainLiveBytesOffset,
			domainMovePreparedRequestedOffset},
	} {
		e.MovRaxFromRbpDisp(domainMoveLocalCursor)
		e.MovRdiRax()
		e.MovRdxFromRdiDisp(counter.recordOffset)
		e.MovRaxFromRdiDisp(domainMovePreparedSourceSlotOffset)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(counter.offset)
		e.Emit(0x48, 0x29, 0xd0) // sub rax, rdx
		e.MovMem64RdiDispRax(counter.offset)
	}
	e.MovRaxFromRbpDisp(domainMoveLocalCursor)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(domainMovePreparedSourceSlotOffset)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainLiveBlocksOffset)
	e.Emit(0x48, 0x83, 0xe8, 0x01)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainLiveBlocksOffset)
	e.MovRaxFromRbpDisp(domainMoveLocalCursor)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(domainMovePreparedDomainFieldOffset)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(domainMoveLocalDestination)
	e.MovMem64RdiDispRax(0)
	e.MovRaxFromRbpDisp(domainMoveLocalCursor)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(domainMovePreparedAuthorityFieldOffset)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(domainMoveLocalDestinationAuthority)
	e.MovMem64RdiDispRax(0)
	patchMemoryRuntimeJump(e, sameAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainMoveLocalCursor)
	e.AddRaxImm32(linuxX64MemoryDomainMovePreparedRecordBytes)
	e.MovMem64RbpDispRax(domainMoveLocalCursor)
	e.MovRaxFromRbpDisp(domainMoveLocalRemaining)
	e.Emit(0x48, 0x83, 0xe8, 0x01)
	e.MovMem64RbpDispRax(domainMoveLocalRemaining)
	backAt := e.JnzRel32()
	patchMemoryRuntimeJump(e, backAt, loopAt)
	emitDomainMoveCreditDestination(e)
}

func emitDomainMoveCreditDestination(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(domainMoveLocalDestinationSlot)
	e.MovRdiRax()
	emitDomainMoveAddNetCounter(
		e, linuxX64MemoryDomainRequestedBytesOffset,
		domainMoveLocalMovedRequested,
		domainMoveLocalDestinationMovedRequested,
	)
	emitDomainMoveAddNetCounter(
		e, linuxX64MemoryDomainUsableBytesOffset,
		domainMoveLocalMovedBytes,
		domainMoveLocalDestinationMovedBytes,
	)
	emitDomainMoveAddNetCounter(
		e, linuxX64MemoryDomainLiveBytesOffset,
		domainMoveLocalMovedRequested,
		domainMoveLocalDestinationMovedRequested,
	)
	e.MovRaxFromRbpDisp(domainMoveLocalCount)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalDestinationMovedCount)
	e.Emit(0x48, 0x29, 0xd0) // sub rax, rdx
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
}

func emitDomainMoveAddNetCounter(
	e *x64.Emitter,
	offset, totalLocal, sameLocal int32,
) {
	e.MovRaxFromRbpDisp(totalLocal)
	emitWorkerMovRdxFromRbpDisp(e, sameLocal)
	e.Emit(0x48, 0x29, 0xd0) // sub rax, rdx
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

func emitDomainMoveGuardedReturn(
	ctx memoryRuntimeDropEmitter,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	emitDomainMoveReleaseTransferSet(ctx)
	emitDomainLockedReturn(ctx.e, domainMoveLocalRoot, false, status)
}

func emitDomainMoveReleaseTransferSet(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	unlockLoopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(domainMoveLocalLockedCount)
	e.TestRaxRax()
	unlocksDoneAt := e.JzRel32()
	e.Emit(0x48, 0x83, 0xe8, 0x01)
	e.MovMem64RbpDispRax(domainMoveLocalLockedCount)
	emitDomainMoveLoadUniqueAt(e, domainMoveLocalLockedCount)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainOperationPinsOffset)
	emitDomainMovRdxImm64(e, uint64(1)<<63|1)
	e.Emit(0x48, 0x39, 0xd0)
	lockValidAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, lockValidAt, len(e.Buf))
	e.MovEaxImm32(1)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainOperationPinsOffset)
	unlockBackAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, unlockBackAt, unlockLoopAt)
	patchMemoryRuntimeJump(e, unlocksDoneAt, len(e.Buf))

	unpinLoopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(domainMoveLocalPinnedCount)
	e.TestRaxRax()
	unpinsDoneAt := e.JzRel32()
	e.Emit(0x48, 0x83, 0xe8, 0x01)
	e.MovMem64RbpDispRax(domainMoveLocalPinnedCount)
	emitDomainMoveLoadUniqueAt(e, domainMoveLocalPinnedCount)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainOperationPinsOffset)
	e.TestRaxRax()
	nonnegativeAt := e.JgeRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, nonnegativeAt, len(e.Buf))
	e.TestRaxRax()
	nonzeroAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	e.Emit(0x48, 0x83, 0xe8, 0x01)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainOperationPinsOffset)
	unpinBackAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, unpinBackAt, unpinLoopAt)
	patchMemoryRuntimeJump(e, unpinsDoneAt, len(e.Buf))
}

func emitDropIncrementCurrentDomainPending(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalDomainSlot)
	e.MovRdiRax()
	emitDomainAddQwordAtRdi(e, linuxX64MemoryDomainRemotePendingOffset, 1)
}

func emitAllocateDebitRemoteDomain(e *x64.Emitter, span bool) {
	emitDomainLoadArenas(
		e,
		allocateLocalRoot,
		allocateLocalRemoteDomainArena,
		allocateLocalRemoteAuthorityArena,
		false,
	)
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle:            allocateLocalRemoteDomain,
		authority:         allocateLocalRemoteAuthority,
		root:              allocateLocalRoot,
		arena:             allocateLocalRemoteDomainArena,
		authorityArena:    allocateLocalRemoteAuthorityArena,
		slot:              allocateLocalRemoteDomainSlot,
		authoritySlot:     allocateLocalRemoteAuthoritySlot,
		ordinal:           allocateLocalRemoteDomainOrdinal,
		page:              allocateLocalRemoteDomainPage,
		allowClosing:      true,
		releaseRemoteLane: true,
	})
	e.MovRaxFromRbpDisp(allocateLocalRemoteDomainSlot)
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
		e, linuxX64MemoryDomainLiveBytesOffset,
		allocateLocalTelemetryRequested,
	)
	for _, offset := range []int32{
		linuxX64MemoryDomainLiveBlocksOffset,
		linuxX64MemoryDomainRemotePendingOffset,
	} {
		e.MovRaxFromRbpDisp(allocateLocalRemoteDomainSlot)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(offset)
		e.TestRaxRax()
		nonzeroAt := e.JnzRel32()
		emitAllocateRemoteCorruptReturn(e)
		patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
		e.Emit(0x48, 0x83, 0xe8, 0x01)
		e.MovMem64RdiDispRax(offset)
	}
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
