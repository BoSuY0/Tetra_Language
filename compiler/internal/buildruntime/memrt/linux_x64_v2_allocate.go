package memrt

import (
	"encoding/binary"
	"fmt"
	"math"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	linuxX64MemoryDirectMetadataSlotBytes  = 64
	linuxX64MemoryDirectMetadataSlotShift  = 6
	linuxX64MemoryDirectMetadataSlotCount  = 65536
	linuxX64MemoryDirectMetadataArenaBytes = linuxX64MemoryDirectMetadataSlotBytes *
		linuxX64MemoryDirectMetadataSlotCount
)

const (
	linuxX64MemorySpanBlockRecordBytes     = 8
	linuxX64MemorySpanBlockRecordShift     = 3
	linuxX64MemorySpanBlockRecordsPerSpan  = 4096
	linuxX64MemorySpanRequestedTableOffset = linuxX64MemorySpanBlockRecordBytes *
		linuxX64MemorySpanBlockRecordsPerSpan
	linuxX64MemorySpanDomainTableOffset = linuxX64MemorySpanRequestedTableOffset +
		linuxX64MemorySpanBlockRecordBytes*linuxX64MemorySpanBlockRecordsPerSpan
	linuxX64MemorySpanAuthorityTableOffset = linuxX64MemorySpanDomainTableOffset +
		linuxX64MemorySpanBlockRecordBytes*linuxX64MemorySpanBlockRecordsPerSpan
	linuxX64MemorySpanBlockSlotBytes  = 131072
	linuxX64MemorySpanBlockSlotShift  = 17
	linuxX64MemorySpanCount           = 4096
	linuxX64MemorySpanBlockArenaBytes = linuxX64MemorySpanBlockSlotBytes *
		linuxX64MemorySpanCount

	linuxX64MemoryMetadataStateMask  uint32 = 0x00ff
	linuxX64MemoryMetadataKindMask   uint32 = 0xff00
	linuxX64MemoryMetadataKindDirect uint32 = 0
	linuxX64MemoryMetadataKindSpan   uint32 = 0x0100
)

const (
	linuxX64MemoryDirectControlOffset      int32 = 0
	linuxX64MemoryDirectTokenOffset              = 8
	linuxX64MemoryDirectPayloadOffset            = 16
	linuxX64MemoryDirectMappingBytesOffset       = 24
	// Direct rows use word three for the exact allocator authority. Span
	// headers retain the same word as their mapping extent; each span block
	// carries its authority in the fourth table of the 128-KiB block slot.
	linuxX64MemoryDirectAuthorityOffset      = 24
	linuxX64MemoryDirectRequestedBytesOffset = 32
	linuxX64MemoryDirectUsableBytesOffset    = 40
	linuxX64MemoryDirectDomainOffset         = 48
	linuxX64MemoryDirectWorkerIDOffset       = 56
)

const (
	linuxX64MemoryDirectStateFree uint32 = iota
	linuxX64MemoryDirectStateLive
	linuxX64MemoryDirectStateDropping
	linuxX64MemoryDirectStateRemotePending
	linuxX64MemoryDirectStateDecommitted
	linuxX64MemoryDirectStateEvicted
)

const (
	allocateLocalRequested int32 = -8 * (iota + 1)
	allocateLocalAlignment
	allocateLocalDomain
	allocateLocalAuthority
	allocateLocalOutput
	allocateLocalRoot
	allocateLocalWorkerTLS
	allocateLocalWorkerID
	allocateLocalMetadataArena
	allocateLocalMetadataSlot
	allocateLocalPayload
	allocateLocalUsable
	allocateLocalToken
	allocateLocalEpoch
	allocateLocalErrno
	allocateLocalPageMapArena
	allocateLocalPageCurrent
	allocateLocalPageEnd
	allocateLocalPageLeaf
	allocateLocalPageNode
	allocateLocalSpanBytes
	allocateLocalSpanBlockSize
	allocateLocalSpanStride
	allocateLocalSpanBlockCount
	allocateLocalSpanClassIndex
	allocateLocalSpanReuseState
	allocateLocalSpanBlockArena
	allocateLocalSpanBlockSlot
	allocateLocalSpanMetadataCursor
	allocateLocalSpanMetadataEnd
	allocateLocalSpanBlockCursor
	allocateLocalSpanBlockEnd
	allocateLocalSpanReusePayload
	allocateLocalRemoteArena
	allocateLocalRemoteShard
	allocateLocalRemoteLane
	allocateLocalRemoteLaneIndex
	allocateLocalRemoteNode
	allocateLocalRemoteNext
	allocateLocalRemoteMetadata
	allocateLocalRemoteBlockTable
	allocateLocalRemoteRecord
	allocateLocalRemoteBlockCount
	allocateLocalRemoteCursor
	allocateLocalRemoteEnd
	allocateLocalRemoteMapping
	allocateLocalRemoteBase
	allocateLocalRemoteStride
	allocateLocalRemoteNextDepth
	allocateLocalRemoteNextLogical
	allocateLocalTelemetryRequested
	allocateLocalDomainArena
	allocateLocalDomainSlot
	allocateLocalAuthorityArena
	allocateLocalAuthoritySlot
	allocateLocalDomainOrdinal
	allocateLocalDomainPage
	allocateLocalDomainOperationAcquired
	allocateLocalRemoteDomain
	allocateLocalRemoteAuthority
	allocateLocalRemoteDomainArena
	allocateLocalRemoteAuthorityArena
	allocateLocalRemoteDomainSlot
	allocateLocalRemoteAuthoritySlot
	allocateLocalRemoteDomainOrdinal
	allocateLocalRemoteDomainPage
	allocateLocalTrimKind
	allocateFrameBytes = 624
)

// buildLinuxX64DirectAllocationCandidateObject remains package-private. Small
// and medium requests fail closed until the span allocator lands, and the
// object cannot satisfy full-provider validation or production selection.
func buildLinuxX64DirectAllocationCandidateObject() (*tobj.Object, error) {
	obj, err := buildLinuxX64DomainCandidateObject()
	if err != nil {
		return nil, err
	}
	contract, ok := runtimeabi.MemoryRuntimeV2SymbolContractForName(
		runtimeabi.MemoryRuntimeAllocateV2Symbol,
	)
	if !ok || contract.ParamSlots != 5 || contract.ReturnSlots != 1 {
		return nil, fmt.Errorf("memory runtime v2 allocation contract changed")
	}
	emitter := &x64.Emitter{Buf: append([]byte(nil), obj.Code...)}
	obj.Symbols = append([]tobj.Symbol(nil), obj.Symbols...)
	obj.Relocs = append([]tobj.Reloc(nil), obj.Relocs...)
	obj.Symbols = append(obj.Symbols, tobj.Symbol{
		Name:              contract.Name,
		Section:           tobj.SymbolSectionCodeV1,
		Offset:            uint32(len(emitter.Buf)),
		HasSignature:      true,
		ParamSlots:        contract.ParamSlots,
		ReturnSlots:       contract.ReturnSlots,
		HasContractDigest: true,
		ContractDigest:    contract.Digest,
	})
	rootRelocAt := emitMemoryRuntimeAllocateV2(emitter, false, false)
	obj.Relocs = append(obj.Relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32,
		At:   uint32(rootRelocAt),
	})
	obj.Code = emitter.Buf
	return obj, nil
}

func addLinuxX64AllocationCandidate(
	obj *tobj.Object,
	spanEnabled bool,
	remoteEnabled bool,
) (*tobj.Object, error) {
	contract, ok := runtimeabi.MemoryRuntimeV2SymbolContractForName(
		runtimeabi.MemoryRuntimeAllocateV2Symbol,
	)
	if !ok || contract.ParamSlots != 5 || contract.ReturnSlots != 1 {
		return nil, fmt.Errorf("memory runtime v2 allocation contract changed")
	}
	emitter := &x64.Emitter{Buf: append([]byte(nil), obj.Code...)}
	obj.Symbols = append([]tobj.Symbol(nil), obj.Symbols...)
	obj.Relocs = append([]tobj.Reloc(nil), obj.Relocs...)
	obj.Symbols = append(obj.Symbols, tobj.Symbol{
		Name: contract.Name, Section: tobj.SymbolSectionCodeV1,
		Offset:       uint32(len(emitter.Buf)),
		HasSignature: true, ParamSlots: contract.ParamSlots,
		ReturnSlots: contract.ReturnSlots, HasContractDigest: true,
		ContractDigest: contract.Digest,
	})
	rootRelocAt := emitMemoryRuntimeAllocateV2(
		emitter,
		spanEnabled,
		remoteEnabled,
	)
	obj.Relocs = append(obj.Relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: uint32(rootRelocAt),
	})
	obj.Code = emitter.Buf
	return obj, nil
}

func emitMemoryRuntimeAllocateV2(
	e *x64.Emitter,
	spanEnabled bool,
	remoteEnabled bool,
) int {
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(allocateFrameBytes)
	e.MovMem64RbpDispRdi(allocateLocalRequested)
	e.MovMem64RbpDispRsi(allocateLocalAlignment)
	e.MovMem64RbpDispRdx(allocateLocalDomain)
	e.MovMem64RbpDispRcx(allocateLocalAuthority)
	e.MovMem64RbpDispR8(allocateLocalOutput)
	e.XorEaxEax()
	e.MovMem64RbpDispRax(allocateLocalDomainOperationAcquired)
	rootRelocAt := emitLinuxX64MemoryRootAddress(e)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(allocateLocalRoot)

	emitAllocateValidateAndZeroOutput(e)
	emitWorkerRequireActiveLifecycle(e, allocateLocalRoot, false, false)
	emitAllocateValidateRequest(e)

	e.MovRaxFromRbpDisp(allocateLocalRequested)
	e.TestRaxRax()
	nonzeroAt := e.JnzRel32()
	emitWorkerAcquireRegistryLock(e, allocateLocalRoot)
	emitWorkerRequireActiveLifecycle(e, allocateLocalRoot, true, false)
	emitAllocateValidateProcessDomainLocked(e)
	emitAllocateReleaseDomainOperation(e)
	emitWorkerReleaseRegistryLock(e, allocateLocalRoot)
	emitAllocateReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)
	patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))

	e.MovRaxFromRbpDisp(allocateLocalRequested)
	e.CmpRaxImm32(int32(runtimeabi.WorkerSpanHeapV2SpanMaxBytes))
	directAt := emitAllocateJaRel32(e)
	if spanEnabled {
		emitAllocateSpanV2(e, remoteEnabled)
	} else {
		emitAllocateReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	}
	patchMemoryRuntimeJump(e, directAt, len(e.Buf))

	emitAllocatePrepareUsableBytes(e)
	emitAllocateValidatePageBound(e)
	emitAllocateReadCurrentWorker(e)
	emitWorkerAcquireRegistryLock(e, allocateLocalRoot)
	emitWorkerRequireActiveLifecycle(e, allocateLocalRoot, true, false)
	emitAllocateValidateCurrentWorkerLocked(e)
	emitAllocateValidateProcessDomainLocked(e)
	emitAllocateEnsurePageMapArenaLocked(e)
	emitAllocateEnsureMetadataArenaLocked(e)
	if remoteEnabled {
		emitAllocateEnsureRemoteArenaLocked(e)
		emitAllocateDrainRemoteSpansLocked(e)
		emitAllocateDrainRemoteDirectLocked(e)
		emitAllocateTryReuseDirectLocked(e)
	}
	emitAllocatePrepareIdentityLocked(e)
	emitAllocateMapPayloadLocked(e)
	emitAllocateEnsurePageMapPathsLocked(e)
	emitAllocateValidatePageMapLeavesLocked(e)
	emitAllocateCommitLocked(e, remoteEnabled)
	return rootRelocAt
}

func emitAllocateValidateAndZeroOutput(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalOutput)
	e.TestRaxRax()
	nonzeroAt := e.JnzRel32()
	emitAllocateReturn(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	e.Emit(0x48, 0xf7, 0xc0, 0x07, 0, 0, 0) // test rax, 7
	alignedAt := e.JzRel32()
	emitAllocateReturn(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	e.MovRdiRax()
	e.XorEaxEax()
	for _, offset := range []int32{
		runtimeabi.MemoryAllocationRecordV2PayloadOffset,
		runtimeabi.MemoryAllocationRecordV2TokenOffset,
		runtimeabi.MemoryAllocationRecordV2UsableBytesOffset,
		runtimeabi.MemoryAllocationRecordV2DomainOffset,
		runtimeabi.MemoryAllocationRecordV2AuthorityOffset,
	} {
		e.MovMem64RdiDispRax(offset)
	}
}

func emitAllocateValidateRequest(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalAlignment)
	e.TestRaxRax()
	alignmentNonzeroAt := e.JnzRel32()
	emitAllocateReturn(e, runtimeabi.MemoryRuntimeV2StatusUnsupportedAlignment)
	patchMemoryRuntimeJump(e, alignmentNonzeroAt, len(e.Buf))
	e.CmpRaxImm32(int32(runtimeabi.WorkerSpanHeapV2Alignment))
	alignmentBoundedAt := emitAllocateJbeRel32(e)
	emitAllocateReturn(e, runtimeabi.MemoryRuntimeV2StatusUnsupportedAlignment)
	patchMemoryRuntimeJump(e, alignmentBoundedAt, len(e.Buf))
	e.Emit(0x48, 0x89, 0xc1)       // mov rcx, rax
	e.Emit(0x48, 0x83, 0xe9, 0x01) // sub rcx, 1
	e.Emit(0x48, 0x85, 0xc8)       // test rax, rcx
	alignmentPowerAt := e.JzRel32()
	emitAllocateReturn(e, runtimeabi.MemoryRuntimeV2StatusUnsupportedAlignment)
	patchMemoryRuntimeJump(e, alignmentPowerAt, len(e.Buf))

	e.MovRaxFromRbpDisp(allocateLocalRequested)
	emitAllocateMovRdxImm64(e, uint64(math.MaxInt64)-15)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	sizeOKAt := emitAllocateJbeRel32(e)
	emitAllocateReturn(e, runtimeabi.MemoryRuntimeV2StatusSizeOverflow)
	patchMemoryRuntimeJump(e, sizeOKAt, len(e.Buf))
}

func emitAllocatePrepareUsableBytes(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalRequested)
	e.AddRaxImm32(15)
	e.Emit(0x48, 0x83, 0xe0, 0xf0) // and rax, -16
	e.MovMem64RbpDispRax(allocateLocalUsable)
}

func emitAllocateValidatePageBound(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalUsable)
	e.AddRaxImm32((1 << linuxX64MemoryPageShift) - 1)
	e.Emit(0x48, 0xc1, 0xe8, byte(linuxX64MemoryPageShift))
	e.CmpRaxImm32(linuxX64MemoryPageMapMaxExtentPages)
	boundedAt := emitAllocateJbeRel32(e)
	emitAllocateReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, boundedAt, len(e.Buf))
}

func emitAllocateReadCurrentWorker(e *x64.Emitter) {
	emitWorkerArchGetFS(e, allocateLocalWorkerTLS)
	fsReadAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(allocateLocalErrno)
	emitWorkerPackedOSError(e, allocateLocalErrno, false)
	patchMemoryRuntimeJump(e, fsReadAt, len(e.Buf))
	e.MovRaxFromRbpDisp(allocateLocalWorkerTLS)
	e.TestRaxRax()
	attachedAt := e.JnzRel32()
	emitAllocateReturn(e, runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, attachedAt, len(e.Buf))
}

func emitAllocateValidateCurrentWorkerLocked(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	e.Emit(0x48, 0x85, 0xd2) // test rdx, rdx
	arenaAt := e.JnzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, arenaAt, len(e.Buf))

	e.MovRaxFromRbpDisp(allocateLocalWorkerTLS)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	startAt := e.JaeRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, startAt, len(e.Buf))
	e.Emit(0x48, 0x29, 0xd0) // sub rax, rdx
	e.CmpRaxImm32(linuxX64MemoryWorkerArenaBytes)
	endAt := emitWorkerJbRel32(e)
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, endAt, len(e.Buf))
	e.Emit(0x48, 0xf7, 0xc0)
	emitWorkerUint32(e, linuxX64MemoryWorkerSlotBytes-1)
	alignedAt := e.JzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	e.Emit(0x48, 0xc1, 0xe8, byte(linuxX64MemoryWorkerSlotShift))
	e.AddRaxImm32(1)
	e.Emit(0x49, 0x89, 0xc0) // mov r8, rax

	e.MovRaxFromRbpDisp(allocateLocalWorkerTLS)
	e.MovRdiRax()
	e.MovRdxFromRdiDisp(linuxX64MemoryWorkerSelfOffset)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	selfAt := e.JzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, selfAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerControlOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryWorkerStateActive))
	activeAt := e.JzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
	e.Emit(0x48, 0xc1, 0xe8, 0x20) // shr rax, 32
	e.Emit(0x4c, 0x39, 0xc0)       // cmp rax, r8
	generationAt := e.JzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerIDOffset)
	e.TestRaxRax()
	idAt := e.JnzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, idAt, len(e.Buf))
	e.MovMem64RbpDispRax(allocateLocalWorkerID)
}

func emitAllocateValidateProcessDomainLocked(e *x64.Emitter) {
	e.XorEaxEax()
	e.MovMem64RbpDispRax(allocateLocalDomainSlot)
	e.MovMem64RbpDispRax(allocateLocalAuthoritySlot)
	emitDomainLoadArenas(
		e,
		allocateLocalRoot,
		allocateLocalDomainArena,
		allocateLocalAuthorityArena,
		false,
	)
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle:         allocateLocalDomain,
		authority:      allocateLocalAuthority,
		root:           allocateLocalRoot,
		arena:          allocateLocalDomainArena,
		authorityArena: allocateLocalAuthorityArena,
		slot:           allocateLocalDomainSlot,
		authoritySlot:  allocateLocalAuthoritySlot,
		ordinal:        allocateLocalDomainOrdinal,
		page:           allocateLocalDomainPage,
	})
	e.MovRaxFromRbpDisp(allocateLocalDomainSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainOperationPinsOffset)
	e.TestRaxRax()
	lockClearAt := e.JgeRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, lockClearAt, len(e.Buf))
	emitAllocateMovRdxImm64(e, math.MaxInt64)
	e.Emit(0x48, 0x39, 0xd0)
	pinsAt := emitWorkerJbRel32(e)
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, pinsAt, len(e.Buf))
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainOperationPinsOffset)
	e.MovEaxImm32(1)
	e.MovMem64RbpDispRax(allocateLocalDomainOperationAcquired)
	emitAllocateValidateDomainBudgetLocked(e)
}

func emitAllocateValidateDomainBudgetLocked(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalRequested)
	e.TestRaxRax()
	nonzeroAt := e.JnzRel32()
	doneAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	e.MovRaxFromRbpDisp(allocateLocalDomainSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainLiveBytesOffset)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalRequested)
	e.AddRaxRdx()
	logicalAt := e.JaeRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, logicalAt, len(e.Buf))
	e.Emit(0x49, 0x89, 0xc0) // mov r8, rax
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainKindOwnerOffset)
	e.CmpEaxImm32(int32(runtimeabi.MemoryDomainProcessV2))
	nonprocessAt := e.JnzRel32()
	emitAllocateMovRdxImm64(e, runtimeabi.MemoryProcessLiveCapBytesV2)
	budgetReadyAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, nonprocessAt, len(e.Buf))
	e.MovRdxFromRdiDisp(linuxX64MemoryDomainBudgetOffset)
	patchMemoryRuntimeJump(e, budgetReadyAt, len(e.Buf))
	e.Emit(0x4c, 0x39, 0xc2) // cmp rdx, r8
	budgetAt := e.JaeRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusBudgetExceeded)
	patchMemoryRuntimeJump(e, budgetAt, len(e.Buf))

	e.MovRaxFromRdiDisp(linuxX64MemoryDomainRequestedBytesOffset)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalRequested)
	e.AddRaxRdx()
	requestedAt := e.JaeRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, requestedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(allocateLocalRequested)
	e.CmpRaxImm32(int32(runtimeabi.WorkerSpanHeapV2SpanMaxBytes))
	directAt := emitAllocateJaRel32(e)
	e.MovRaxFromRbpDisp(allocateLocalSpanBlockSize)
	usableReadyAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, directAt, len(e.Buf))
	e.MovRaxFromRbpDisp(allocateLocalUsable)
	patchMemoryRuntimeJump(e, usableReadyAt, len(e.Buf))
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalDomainSlot)
	e.MovRdiRdx()
	e.MovRdxFromRdiDisp(linuxX64MemoryDomainUsableBytesOffset)
	e.AddRaxRdx()
	usableAt := e.JaeRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, usableAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainLiveBlocksOffset)
	e.CmpRaxImm32(-1)
	blocksAt := e.JnzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, blocksAt, len(e.Buf))
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

func emitAllocateCreditDomainLocked(e *x64.Emitter, usableLocal int32) {
	e.MovRaxFromRbpDisp(allocateLocalDomainSlot)
	e.MovRdiRax()
	for _, field := range []struct {
		offset int32
		local  int32
	}{
		{linuxX64MemoryDomainLiveBytesOffset, allocateLocalRequested},
		{linuxX64MemoryDomainRequestedBytesOffset, allocateLocalRequested},
		{linuxX64MemoryDomainUsableBytesOffset, usableLocal},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		emitWorkerMovRdxFromRbpDisp(e, field.local)
		e.AddRaxRdx()
		e.MovMem64RdiDispRax(field.offset)
	}
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainLiveBlocksOffset)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainLiveBlocksOffset)
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainLiveBytesOffset)
	e.MovRdxFromRdiDisp(linuxX64MemoryDomainPeakLiveBytesOffset)
	e.Emit(0x48, 0x39, 0xd0)
	notPeakAt := emitAllocateJbeRel32(e)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainPeakLiveBytesOffset)
	patchMemoryRuntimeJump(e, notPeakAt, len(e.Buf))
}

func emitAllocateReleaseDomainOperation(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalDomainOperationAcquired)
	e.TestRaxRax()
	missingAt := e.JzRel32()
	e.XorEaxEax()
	e.MovMem64RbpDispRax(allocateLocalDomainOperationAcquired)
	e.MovRaxFromRbpDisp(allocateLocalDomainSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainOperationPinsOffset)
	e.TestRaxRax()
	nonzeroAt := e.JnzRel32()
	// A missing operation pin is committed allocator corruption.
	e.MovEaxImm32(uint32(runtimeabi.MemoryRuntimeV2FatalExitCode))
	e.MovEdiEax()
	e.MovEaxImm32(linuxSysExitGroup)
	e.Syscall()
	patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	e.Emit(0x48, 0x83, 0xe8, 0x01)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainOperationPinsOffset)
	patchMemoryRuntimeJump(e, missingAt, len(e.Buf))
}

func emitAllocatePrepareIdentityLocked(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDirectIssuedOffset)
	e.CmpRaxImm32(linuxX64MemoryDirectMetadataSlotCount)
	capacityAt := emitWorkerJbRel32(e)
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, capacityAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDirectEpochOffset)
	e.CmpEaxImm32(-1)
	epochAt := e.JnzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, epochAt, len(e.Buf))
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(allocateLocalEpoch)
}

func emitAllocateEnsureMetadataArenaLocked(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDirectMetadataOffset)
	e.TestRaxRax()
	readyAt := e.JnzRel32()
	e.XorEaxEax()
	e.MovRdiRax()
	e.Emit(0xbe)
	emitWorkerUint32(e, linuxX64MemoryDirectMetadataArenaBytes)
	e.MovEdxImm32(3) // PROT_READ | PROT_WRITE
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
	e.MovMem64RbpDispRax(allocateLocalMetadataArena)
	e.MovRdxRax()
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovMem64RdiDispRdx(linuxX64MemoryRootDirectMetadataOffset)
	installedAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, readyAt, len(e.Buf))
	e.MovMem64RbpDispRax(allocateLocalMetadataArena)
	patchMemoryRuntimeJump(e, installedAt, len(e.Buf))

	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDirectIssuedOffset)
	e.ShlRaxImm8(linuxX64MemoryDirectMetadataSlotShift)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalMetadataArena)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(allocateLocalMetadataSlot)
}

func emitAllocateMapPayloadLocked(e *x64.Emitter) {
	e.XorEaxEax()
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(allocateLocalUsable)
	e.MovRsiRax()
	e.XorEdxEdx() // PROT_NONE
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
	e.MovMem64RbpDispRax(allocateLocalPayload)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(allocateLocalUsable)
	e.MovRsiRax()
	e.MovEdxImm32(3) // PROT_READ | PROT_WRITE
	e.MovEaxImm32(linuxSysMprotect)
	e.Syscall()
	e.TestRaxRax()
	committedAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(allocateLocalErrno)
	e.MovRaxFromRbpDisp(allocateLocalPayload)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(allocateLocalUsable)
	e.MovRsiRax()
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	emitAllocateLockedOSError(e)
	patchMemoryRuntimeJump(e, committedAt, len(e.Buf))
}

func emitAllocateCommitLocked(e *x64.Emitter, remoteEnabled bool) {
	e.MovRaxFromRbpDisp(allocateLocalEpoch)
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x83, 0xc8, 0x01) // or rax, 1
	e.MovMem64RbpDispRax(allocateLocalToken)
	e.MovRaxFromRbpDisp(allocateLocalMetadataSlot)
	e.Emit(0x48, 0x89, 0xc7) // mov rdi, rax
	e.MovRaxFromRbpDisp(allocateLocalEpoch)
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x83, 0xc8, byte(linuxX64MemoryDirectStateLive))
	e.MovMem64RdiDispRax(linuxX64MemoryDirectControlOffset)
	e.MovRaxFromRbpDisp(allocateLocalToken)
	e.MovMem64RdiDispRax(linuxX64MemoryDirectTokenOffset)
	for _, field := range []struct {
		offset int32
		local  int32
	}{
		{linuxX64MemoryDirectPayloadOffset, allocateLocalPayload},
		{linuxX64MemoryDirectAuthorityOffset, allocateLocalAuthority},
		{linuxX64MemoryDirectRequestedBytesOffset, allocateLocalRequested},
		{linuxX64MemoryDirectUsableBytesOffset, allocateLocalUsable},
		{linuxX64MemoryDirectDomainOffset, allocateLocalDomain},
		{linuxX64MemoryDirectWorkerIDOffset, allocateLocalWorkerID},
	} {
		e.MovRaxFromRbpDisp(field.local)
		e.MovMem64RdiDispRax(field.offset)
	}
	emitAllocatePublishPageMapLocked(e)
	if remoteEnabled {
		emitAllocatePublishOwnerRouteLocked(e)
	}
	emitAllocateCreditDomainLocked(e, allocateLocalUsable)

	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRbpDisp(allocateLocalEpoch)
	e.MovMem64RdiDispRax(linuxX64MemoryRootDirectEpochOffset)
	emitAllocateIncrementRootQword(e, linuxX64MemoryRootDirectIssuedOffset)
	emitAllocateIncrementRootQword(e, linuxX64MemoryRootLiveCountOffset)
	emitTelemetryDirectAllocationCommitted(e, false, true, false)

	e.MovRaxFromRbpDisp(allocateLocalOutput)
	e.MovRdiRax()
	for _, field := range []struct {
		offset int32
		local  int32
	}{
		{runtimeabi.MemoryAllocationRecordV2PayloadOffset, allocateLocalPayload},
		{runtimeabi.MemoryAllocationRecordV2TokenOffset, allocateLocalToken},
		{runtimeabi.MemoryAllocationRecordV2UsableBytesOffset, allocateLocalUsable},
		{runtimeabi.MemoryAllocationRecordV2DomainOffset, allocateLocalDomain},
		{runtimeabi.MemoryAllocationRecordV2AuthorityOffset, allocateLocalAuthority},
	} {
		e.MovRaxFromRbpDisp(field.local)
		e.MovMem64RdiDispRax(field.offset)
	}
	emitAllocateReleaseDomainOperation(e)
	emitWorkerReleaseRegistryLock(e, allocateLocalRoot)
	emitAllocateReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)
}

func emitAllocateIncrementRootQword(e *x64.Emitter, offset int32) {
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRdiDisp(offset)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(offset)
}

func emitAllocateReturn(
	e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	emitMemoryRuntimeV2Status(e, status)
	e.Leave()
	e.Ret()
}

func emitAllocateLockedReturn(
	e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	emitAllocateReleaseDomainOperation(e)
	emitWorkerReleaseRegistryLock(e, allocateLocalRoot)
	emitAllocateReturn(e, status)
}

func emitAllocateLockedOSError(e *x64.Emitter) {
	emitAllocateReleaseDomainOperation(e)
	emitWorkerReleaseRegistryLock(e, allocateLocalRoot)
	emitWorkerPackedOSError(e, allocateLocalErrno, false)
}

func emitAllocateMovRdxImm64(e *x64.Emitter, value uint64) {
	e.Emit(0x48, 0xba)
	var raw [8]byte
	binary.LittleEndian.PutUint64(raw[:], value)
	e.Emit(raw[:]...)
}

func emitAllocateJbeRel32(e *x64.Emitter) int {
	e.Emit(0x0f, 0x86, 0, 0, 0, 0)
	return len(e.Buf) - 4
}

func emitAllocateJaRel32(e *x64.Emitter) int {
	e.Emit(0x0f, 0x87, 0, 0, 0, 0)
	return len(e.Buf) - 4
}
