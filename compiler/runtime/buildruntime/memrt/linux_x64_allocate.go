package memrt

import (
	"encoding/binary"
	"fmt"
	"math"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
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
	// Fourth table of the 128-KiB block slot: the exact allocator authority
	// of each span block. Three tables of 4096 eight-byte records end at
	// 98,304, so the authority table closes the slot exactly.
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
	linuxX64MemoryDirectControlOffset        int32 = 0
	linuxX64MemoryDirectTokenOffset                = 8
	linuxX64MemoryDirectPayloadOffset              = 16
	linuxX64MemoryDirectMappingBytesOffset         = 24
	linuxX64MemoryDirectRequestedBytesOffset       = 32
	linuxX64MemoryDirectUsableBytesOffset          = 40
	linuxX64MemoryDirectDomainOffset               = 48
	// Direct rows reuse word three for the exact allocator authority; span
	// headers keep the same word as their mapping extent and carry the
	// authority in the span block's fourth table instead.
	linuxX64MemoryDirectAuthorityOffset        = linuxX64MemoryDirectMappingBytesOffset
	linuxX64MemoryDirectOwnerRouteHandleOffset = 56
)

const (
	linuxX64MemoryDirectStateFree uint32 = iota
	linuxX64MemoryDirectStateLive
	linuxX64MemoryDirectStateDropping
	linuxX64MemoryDirectStateRemotePending
	linuxX64MemoryDirectStateDecommitted
	linuxX64MemoryDirectStateEvicted
)

// A remote-leased row is a live row whose payload has been handed to the owner
// worker's remote lane; the bit rides above the state enum so both survive one
// full-word compare-exchange.
const linuxX64MemoryDirectStateRemoteLeased uint32 = 1 << 16

const (
	allocateLocalRequested int32 = -8 * (iota + 1)
	allocateLocalAlignment
	allocateLocalDomain
	allocateLocalAuthority
	allocateLocalOutput
	allocateLocalRoot
	allocateLocalWorkerTLS
	allocateLocalOwnerRouteHandle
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
	allocateLocalSpanFreeIndex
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
	allocateLocalDomainOrdinal
	allocateLocalDomainPage
	allocateLocalRemoteDomain
	// These three locals retain the authenticated child slot through remote
	// draining and cache lookup. Those paths use the older domain locals for
	// their own allocation records.
	allocateLocalRequestDomainArena
	allocateLocalRequestDomainSlot
	allocateLocalRequestDomainOrdinal
	// Remote-route scratch owned by the maintenance lane.
	allocateLocalRemoteAuthority
	allocateLocalSpanIndexCursor
	allocateLocalSpanReader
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
	obj.Relocs = append(obj.Relocs, emitMemoryRuntimeAllocateV2(emitter, false, false, false)...)
	obj.Code = emitter.Buf
	return obj, nil
}

func (b memoryProviderBuilder) addAllocationCandidate(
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
		Name: contract.Name, Offset: uint32(len(emitter.Buf)),
		Section:      tobj.SymbolSectionCodeV1,
		HasSignature: true, ParamSlots: contract.ParamSlots,
		ReturnSlots: contract.ReturnSlots, HasContractDigest: true,
		ContractDigest: contract.Digest,
	})
	obj.Relocs = append(
		obj.Relocs,
		emitMemoryRuntimeAllocateV2(emitter, spanEnabled, remoteEnabled, b.hosted)...,
	)
	obj.Code = emitter.Buf
	return obj, nil
}

func emitMemoryRuntimeAllocateV2(
	e *x64.Emitter,
	spanEnabled bool,
	remoteEnabled bool,
	hosted bool,
) []tobj.Reloc {
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(allocateFrameBytes)
	e.MovMem64RbpDispRdi(allocateLocalRequested)
	e.MovMem64RbpDispRsi(allocateLocalAlignment)
	e.MovMem64RbpDispRdx(allocateLocalDomain)
	e.MovMem64RbpDispRcx(allocateLocalAuthority)
	e.MovMem64RbpDispR8(allocateLocalOutput)
	e.XorEaxEax()
	e.MovMem64RbpDispRax(allocateLocalSpanReader)
	relocs := []tobj.Reloc{{
		Kind: tobj.RelocDataDisp32, At: uint32(emitLinuxX64MemoryRootAddress(e)),
	}}
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(allocateLocalRoot)

	// out40 is validated without dereference, the hidden lifecycle control is
	// acquired before the first output access (QUIESCING or later zeroes the
	// record and returns SHUT_DOWN), then the record is prezeroed exactly.
	emitAllocateValidateOutputPointer(e)
	emitMemoryRuntimeLifecycleGate(
		e, &relocs, func(status runtimeabi.MemoryRuntimeV2StatusCode) {
			emitAllocateZeroOutput(e)
			emitAllocateReturn(e, status)
		},
	)
	emitAllocateZeroOutput(e)
	emitWorkerRequireActiveLifecycle(e, allocateLocalRoot, false, false, nil)
	emitAllocateValidateRequest(e)

	e.MovRaxFromRbpDisp(allocateLocalRequested)
	e.TestRaxRax()
	nonzeroAt := e.JnzRel32()
	emitAllocateReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)
	patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))

	e.MovRaxFromRbpDisp(allocateLocalRequested)
	e.CmpRaxImm32(int32(runtimeabi.WorkerSpanHeapV2SpanMaxBytes))
	directAt := emitAllocateJaRel32(e)
	if spanEnabled {
		emitAllocateSpanV2(e, &relocs, remoteEnabled, hosted)
	} else {
		emitAllocateReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	}
	patchMemoryRuntimeJump(e, directAt, len(e.Buf))

	emitAllocatePrepareUsableBytes(e)
	emitAllocateValidatePageBound(e)
	emitAllocateReadCurrentWorker(e, hosted)
	emitWorkerAcquireRegistryLock(e, allocateLocalRoot)
	emitWorkerRequireActiveLifecycle(e, allocateLocalRoot, true, false, nil)
	emitAllocateValidateCurrentWorkerLocked(e)
	emitAllocateValidateWorkerProcessDomainLocked(e)
	emitAllocateValidateRequestedDomainAuthorityLocked(e)
	emitAllocatePreflightCurrentChildDomainLocked(e, allocateLocalUsable)
	emitAllocateEnsurePageMapArenaLocked(e)
	emitAllocateEnsureMetadataArenaLocked(e)
	if remoteEnabled {
		emitAllocateEnsureRemoteArenaLocked(e)
		emitAllocateDrainRemoteLocked(e, &relocs, allocateLocalWorkerTLS)
		emitAllocateTryReuseDirectLocked(e)
	}
	emitAllocatePrepareIdentityLocked(e)
	emitAllocateMapPayloadLocked(e)
	emitAllocateEnsurePageMapPathsLocked(e)
	emitAllocateValidatePageMapLeavesLocked(e)
	emitAllocateCommitLocked(e, remoteEnabled)
	return relocs
}

func emitAllocateValidateOutputPointer(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalOutput)
	e.TestRaxRax()
	nonzeroAt := e.JnzRel32()
	emitAllocateReturn(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	e.Emit(0x48, 0xf7, 0xc0, 0x07, 0, 0, 0) // test rax, 7
	alignedAt := e.JzRel32()
	emitAllocateReturn(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
}

// emitAllocateZeroOutput prezeroes the exact 40-byte MemoryRawAllocationV1.
func emitAllocateZeroOutput(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalOutput)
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
	// A zero allocator authority never names an ACTIVE pair.
	e.MovRaxFromRbpDisp(allocateLocalAuthority)
	e.TestRaxRax()
	authorityAt := e.JnzRel32()
	emitAllocateReturn(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, authorityAt, len(e.Buf))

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

func emitAllocateReadCurrentWorker(e *x64.Emitter, hosted bool) {
	emitWorkerReadBinding(e, allocateLocalRoot, allocateLocalWorkerTLS, hosted)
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
	// Authenticate the complete control word before reading self or any
	// other worker field. A detached slot is terminal and is never consumed.
	emitWorkerValidateTLSControlAtRdi(e, func() {
		emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	})
	e.MovEdxEax()
	e.Emit(0x81, 0xe2)
	emitWorkerUint32(e, int(linuxX64MemoryWorkerControlStateMask))
	e.CmpEdxImm32(int32(linuxX64MemoryWorkerStateActive))
	activeAt := e.JzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
	e.MovRaxFromRbpDisp(allocateLocalWorkerTLS)
	e.MovRdxFromRdiDisp(linuxX64MemoryWorkerSelfOffset)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	selfAt := e.JzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, selfAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerIDOffset)
	e.TestRaxRax()
	idAt := e.JnzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, idAt, len(e.Buf))
	// Allocation metadata word seven carries owner_route_handle, not a physical
	// worker ID, so the attached worker must already own a published route.
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerOwnerRouteHandleOffset)
	e.TestRaxRax()
	routeAt := e.JnzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, routeAt, len(e.Buf))
	e.MovMem64RbpDispRax(allocateLocalOwnerRouteHandle)
}

func emitAllocateValidateWorkerProcessDomainLocked(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalWorkerTLS)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerDomainOffset)
	emitAllocateMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	workerDomainAt := e.JzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
	patchMemoryRuntimeJump(e, workerDomainAt, len(e.Buf))
}

// emitAllocateValidateProcessAuthorityLocked proves the caller's allocator
// authority is the exact ACTIVE process authority before any metadata is
// touched: the handle must equal the root record and the process authority
// slot must have the exact generation, ACTIVE control, issuer epoch and
// provider identity. A matching handle alone does not authenticate the record.
func emitAllocateValidateProcessAuthorityLocked(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRbpDisp(allocateLocalAuthority)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalRoot)
	e.Emit(0x48, 0x8b, 0x92) // mov rdx, [rdx+process_allocator_authority]
	emitWorkerUint32(e, int(linuxX64MemoryRootProcessAllocatorAuthorityOffset))
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	handleAt := e.JzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, handleAt, len(e.Buf))
	// The process authority record is embedded in the root, not in the arena.
	e.AddRdiImm32(linuxX64MemoryRootProcessAuthorityRecordOffset)
	e.MovEaxFromRdiDisp(linuxX64MemoryAllocatorAuthorityControlOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryAllocatorAuthorityStateActive))
	activeAt := e.JzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryAllocatorAuthorityDomainHandleOffset)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalDomain)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	boundAt := e.JzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, boundAt, len(e.Buf))
	invalid := emitAllocatorAuthorityIdentityChecks(e, allocateLocalRoot, allocateLocalAuthority)
	validAt := e.JmpRel32()
	for _, at := range invalid {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, validAt, len(e.Buf))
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
	e.SparseMetadataNoHugePagesV10c()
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
		{linuxX64MemoryDirectOwnerRouteHandleOffset, allocateLocalOwnerRouteHandle},
	} {
		e.MovRaxFromRbpDisp(field.local)
		e.MovMem64RdiDispRax(field.offset)
	}
	emitAllocatePublishPageMapLocked(e)
	// No per-allocation route publication: MemrtRemoteRouteV1 is 64 bytes and
	// is published once per worker by emitWorkerEnsureRemoteRoute. The row
	// above already stored this worker's owner_route_handle at word seven.

	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRbpDisp(allocateLocalEpoch)
	e.MovMem64RdiDispRax(linuxX64MemoryRootDirectEpochOffset)
	emitAllocateIncrementRootQword(e, linuxX64MemoryRootDirectIssuedOffset)
	emitAllocateCreditOwnerLiveLocked(e, allocateLocalRequested)
	emitAllocateCreditCurrentChildDomainLocked(e, allocateLocalUsable)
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
	emitAllocateReleaseAdmission(e)
	emitAllocateReturn(e, status)
}

func emitAllocateReleaseAdmission(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalSpanReader)
	e.TestRaxRax()
	writer := e.JzRel32()
	emitReleaseRegistryReader(e, allocateLocalRoot)
	done := e.JmpRel32()
	patchMemoryRuntimeJump(e, writer, len(e.Buf))
	emitWorkerReleaseRegistryLock(e, allocateLocalRoot)
	patchMemoryRuntimeJump(e, done, len(e.Buf))
}

func emitAllocateLockedOSError(e *x64.Emitter) {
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
