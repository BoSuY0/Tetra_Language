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
	linuxX64MemoryDomainHeaderBytes               = 4096
	linuxX64MemoryDomainHeaderABIVersionOffset    = 0
	linuxX64MemoryDomainHeaderBytesOffset         = 4
	linuxX64MemoryDomainHeaderSlotBytesOffset     = 8
	linuxX64MemoryDomainHeaderSlotCountOffset     = 12
	linuxX64MemoryDomainHeaderVirginCursorOffset  = 16
	linuxX64MemoryDomainHeaderFreeHeadOffset      = 20
	linuxX64MemoryDomainHeaderFreeCountOffset     = 24
	linuxX64MemoryDomainHeaderRetiredCountOffset  = 28
	linuxX64MemoryDomainHeaderLiveCountOffset     = 32
	linuxX64MemoryDomainHeaderRegistryLockOffset  = 36
	linuxX64MemoryDomainHeaderIssueSequenceOffset = 40
	linuxX64MemoryDomainHeaderGenerationOffset    = 48
	linuxX64MemoryDomainHeaderLayoutDigestOffset  = 56

	linuxX64MemoryDomainSlotBytes     = 128
	linuxX64MemoryDomainSlotShift     = 7
	linuxX64MemoryDomainSlotCount     = 65536
	linuxX64MemoryDomainSlotsPerPage  = 32
	linuxX64MemoryDomainSlotPageShift = 5
	linuxX64MemoryDomainPageCount     = 2048
	linuxX64MemoryDomainArenaBytes    = linuxX64MemoryDomainHeaderBytes +
		linuxX64MemoryDomainSlotCount*linuxX64MemoryDomainSlotBytes
)

const (
	linuxX64MemoryAuthoritySlotBytes  = 64
	linuxX64MemoryAuthoritySlotShift  = 6
	linuxX64MemoryAuthoritySlotCount  = 65536
	linuxX64MemoryAuthorityArenaBytes = linuxX64MemoryAuthoritySlotBytes *
		linuxX64MemoryAuthoritySlotCount

	linuxX64MemoryAuthorityControlOffset        = 0
	linuxX64MemoryAuthorityDomainOffset         = 8
	linuxX64MemoryAuthorityProviderABIOffset    = 16
	linuxX64MemoryAuthorityIssuerEpochOffset    = 24
	linuxX64MemoryAuthorityProviderDigestOffset = 32
)

const (
	linuxX64MemoryDomainControlOffset         = 0
	linuxX64MemoryDomainHandleOffset          = 8
	linuxX64MemoryDomainParentOffset          = 16
	linuxX64MemoryDomainParentAuthorityOffset = 24
	linuxX64MemoryDomainKindOwnerOffset       = 32
	linuxX64MemoryDomainOwnerHandleOffset     = 40
	linuxX64MemoryDomainOwnerGenerationOffset = 48
	linuxX64MemoryDomainBudgetOffset          = 56
	linuxX64MemoryDomainOperationPinsOffset   = 64
	linuxX64MemoryDomainLiveBlocksOffset      = 72
	linuxX64MemoryDomainLiveBytesOffset       = 80
	linuxX64MemoryDomainRemotePendingOffset   = 88
	linuxX64MemoryDomainChildCountOffset      = 96
	linuxX64MemoryDomainRequestedBytesOffset  = 104
	linuxX64MemoryDomainUsableBytesOffset     = 112
	linuxX64MemoryDomainPeakLiveBytesOffset   = 120
)

const (
	linuxX64MemoryDomainStateUnused uint32 = iota
	linuxX64MemoryDomainStateOpening
	linuxX64MemoryDomainStateOpen
	linuxX64MemoryDomainStateClosing
	linuxX64MemoryDomainStateClosed
	linuxX64MemoryDomainStateRetired
)

const (
	linuxX64MemoryAuthorityStateEmpty uint32 = iota
	linuxX64MemoryAuthorityStateIssuing
	linuxX64MemoryAuthorityStateActive
	linuxX64MemoryAuthorityStateRevoking
	linuxX64MemoryAuthorityStateRevoked
	linuxX64MemoryAuthorityStateRetired
)

const (
	linuxX64MemoryTypedDirectoryABIOffset        int32 = 0
	linuxX64MemoryTypedDirectoryBytesOffset            = 4
	linuxX64MemoryTypedDirectoryControlOffset          = 8
	linuxX64MemoryTypedDirectoryEntryCountOffset       = 16
	linuxX64MemoryTypedDirectoryEntryBytesOffset       = 20
	linuxX64MemoryTypedDirectoryBoundMaskOffset        = 24
	linuxX64MemoryTypedDirectoryEntriesOffset          = 128
	linuxX64MemoryTypedDirectoryBytes                  = 704
	linuxX64MemoryTypedDirectoryEntryBytes             = 96
	linuxX64MemoryTypedDirectoryEntryCount             = 6

	linuxX64MemoryTypedEntryControlOffset          int32 = 0
	linuxX64MemoryTypedEntryResolverClassOffset          = 8
	linuxX64MemoryTypedEntryOwnerKindMaskOffset          = 12
	linuxX64MemoryTypedEntryArenaBaseOffset              = 16
	linuxX64MemoryTypedEntryArenaGenerationOffset        = 24
	linuxX64MemoryTypedEntryArenaBytesOffset             = 32
	linuxX64MemoryTypedEntryRowBytesOffset               = 36
	linuxX64MemoryTypedEntryRowCountOffset               = 40
	linuxX64MemoryTypedEntryStateOffsetOffset            = 44
	linuxX64MemoryTypedEntryGenerationOffsetOffset       = 48
	linuxX64MemoryTypedEntryDomainOffsetOffset           = 52
	linuxX64MemoryTypedEntryAuthorityOffsetOffset        = 56
	linuxX64MemoryTypedEntryResolverProfileOffset        = 60
	linuxX64MemoryTypedEntryLayoutDigestOffset           = 64
)

const (
	domainOpenLocalParentDomain int32 = -8 * (iota + 1)
	domainOpenLocalParentAuthority
	domainOpenLocalKind
	domainOpenLocalOwnerKind
	domainOpenLocalOwnerHandle
	domainOpenLocalOwnerGeneration
	domainOpenLocalBudget
	domainOpenLocalOutput
	domainOpenLocalRoot
	domainOpenLocalArena
	domainOpenLocalAuthorityArena
	domainOpenLocalParentSlot
	domainOpenLocalParentAuthoritySlot
	domainOpenLocalParentOrdinal
	domainOpenLocalParentPage
	domainOpenLocalSlot
	domainOpenLocalAuthoritySlot
	domainOpenLocalOrdinal
	domainOpenLocalPage
	domainOpenLocalDomainGeneration
	domainOpenLocalAuthorityGeneration
	domainOpenLocalDomainHandle
	domainOpenLocalAuthorityHandle
	domainOpenLocalOwnerEntry
	domainOpenLocalOwnerRow
	domainOpenFrameBytes = 208
)

const (
	domainCloseLocalHandle int32 = -8 * (iota + 1)
	domainCloseLocalAuthority
	domainCloseLocalOwnerKind
	domainCloseLocalOwnerHandle
	domainCloseLocalOwnerGeneration
	domainCloseLocalRoot
	domainCloseLocalArena
	domainCloseLocalAuthorityArena
	domainCloseLocalSlot
	domainCloseLocalAuthoritySlot
	domainCloseLocalOrdinal
	domainCloseLocalPage
	domainCloseLocalParent
	domainCloseLocalParentAuthority
	domainCloseLocalParentSlot
	domainCloseLocalParentAuthoritySlot
	domainCloseLocalParentOrdinal
	domainCloseLocalParentPage
	domainCloseLocalOwnerEntry
	domainCloseLocalOwnerRow
	domainCloseFrameBytes = 160
)

type domainHandleLocals struct {
	handle            int32
	authority         int32
	root              int32
	arena             int32
	authorityArena    int32
	slot              int32
	authoritySlot     int32
	ordinal           int32
	page              int32
	openAPI           bool
	allowClosing      bool
	releaseRemoteLane bool
	releaseDirectory  bool
}

type domainOwnerShape struct {
	ownerKind  runtimeabi.MemoryDomainOwnerKindV2
	class      runtimeabi.MemoryTypedOwnerResolverClassV2
	ordinal    uint32
	descriptor runtimeabi.MemoryTypedOwnerArenaDescriptorV2
}

func validateLinuxX64MemoryDomainLayout() error {
	if linuxX64MemoryDomainHeaderBytes != 4096 ||
		linuxX64MemoryDomainSlotBytes != 1<<linuxX64MemoryDomainSlotShift ||
		linuxX64MemoryDomainSlotsPerPage != 1<<linuxX64MemoryDomainSlotPageShift ||
		linuxX64MemoryDomainSlotsPerPage*linuxX64MemoryDomainSlotBytes != 4096 ||
		linuxX64MemoryDomainPageCount*linuxX64MemoryDomainSlotsPerPage !=
			linuxX64MemoryDomainSlotCount ||
		linuxX64MemoryDomainArenaBytes != 8_392_704 ||
		linuxX64MemoryAuthoritySlotBytes != 1<<linuxX64MemoryAuthoritySlotShift ||
		linuxX64MemoryAuthoritySlotCount != linuxX64MemoryDomainSlotCount ||
		linuxX64MemoryAuthorityArenaBytes != 4_194_304 {
		return fmt.Errorf("memory runtime domain arena layout is inconsistent")
	}
	fields := []int{
		linuxX64MemoryDomainControlOffset,
		linuxX64MemoryDomainHandleOffset,
		linuxX64MemoryDomainParentOffset,
		linuxX64MemoryDomainParentAuthorityOffset,
		linuxX64MemoryDomainKindOwnerOffset,
		linuxX64MemoryDomainOwnerHandleOffset,
		linuxX64MemoryDomainOwnerGenerationOffset,
		linuxX64MemoryDomainBudgetOffset,
		linuxX64MemoryDomainOperationPinsOffset,
		linuxX64MemoryDomainLiveBlocksOffset,
		linuxX64MemoryDomainLiveBytesOffset,
		linuxX64MemoryDomainRemotePendingOffset,
		linuxX64MemoryDomainChildCountOffset,
		linuxX64MemoryDomainRequestedBytesOffset,
		linuxX64MemoryDomainUsableBytesOffset,
		linuxX64MemoryDomainPeakLiveBytesOffset,
	}
	for index, offset := range fields {
		if offset != index*8 {
			return fmt.Errorf("memory runtime domain slot layout is inconsistent")
		}
	}
	if linuxX64MemoryTypedDirectoryEntriesOffset+
		linuxX64MemoryTypedDirectoryEntryCount*linuxX64MemoryTypedDirectoryEntryBytes !=
		linuxX64MemoryTypedDirectoryBytes {
		return fmt.Errorf("memory runtime typed-owner directory layout is inconsistent")
	}
	return nil
}

func domainOwnerShapes() []domainOwnerShape {
	rows := []struct {
		kind    runtimeabi.MemoryDomainOwnerKindV2
		class   runtimeabi.MemoryTypedOwnerResolverClassV2
		ordinal uint32
	}{
		{runtimeabi.MemoryDomainOwnerTaskV2, runtimeabi.MemoryTypedOwnerResolverActorTaskV2, 0},
		{runtimeabi.MemoryDomainOwnerActorV2, runtimeabi.MemoryTypedOwnerResolverActorTaskV2, 0},
		{runtimeabi.MemoryDomainOwnerRequestV2, runtimeabi.MemoryTypedOwnerResolverRequestV2, 1},
		{runtimeabi.MemoryDomainOwnerIslandV2, runtimeabi.MemoryTypedOwnerResolverIslandV2, 2},
		{runtimeabi.MemoryDomainOwnerRuntimeV2, runtimeabi.MemoryTypedOwnerResolverRuntimeV2, 3},
		{
			runtimeabi.MemoryDomainOwnerSurfaceRenderV2,
			runtimeabi.MemoryTypedOwnerResolverSurfaceRenderV2,
			4,
		},
		{
			runtimeabi.MemoryDomainOwnerSurfaceTextV2,
			runtimeabi.MemoryTypedOwnerResolverSurfaceTextV2,
			5,
		},
	}
	result := make([]domainOwnerShape, 0, len(rows))
	for _, row := range rows {
		descriptor, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(row.class, 1)
		if !ok {
			panic("memory runtime typed-owner descriptor is unavailable")
		}
		result = append(result, domainOwnerShape{
			ownerKind:  row.kind,
			class:      row.class,
			ordinal:    row.ordinal,
			descriptor: descriptor,
		})
	}
	return result
}

// buildLinuxX64DomainCandidateObject is package-private and remains a partial
// provider until every frozen v2 symbol has executable behavior.
func buildLinuxX64DomainCandidateObject() (*tobj.Object, error) {
	obj, err := buildLinuxX64WorkerCandidateObject()
	if err != nil {
		return nil, err
	}
	emitter := &x64.Emitter{Buf: append([]byte(nil), obj.Code...)}
	obj.Symbols = append([]tobj.Symbol(nil), obj.Symbols...)
	obj.Relocs = append([]tobj.Reloc(nil), obj.Relocs...)
	obj.Data = append([]byte(nil), obj.Data...)
	fatalOffsets := appendMemoryRuntimeFatalMessages(&obj.Data)
	contracts := runtimeabi.MemoryRuntimeV2SymbolContracts()
	if len(contracts) < 10 ||
		contracts[7].Name != runtimeabi.MemoryRuntimeDomainOpenV2Symbol ||
		contracts[9].Name != runtimeabi.MemoryRuntimeDomainCloseV2Symbol {
		return nil, fmt.Errorf("memory runtime v2 domain contract order changed")
	}
	for _, contract := range []runtimeabi.MemoryRuntimeV2SymbolContract{
		contracts[7], contracts[9],
	} {
		obj.Symbols = append(obj.Symbols, tobj.Symbol{
			Name: contract.Name, Section: tobj.SymbolSectionCodeV1,
			Offset: uint32(len(emitter.Buf)), HasSignature: true,
			ParamSlots: contract.ParamSlots, ReturnSlots: contract.ReturnSlots,
			HasContractDigest: true, ContractDigest: contract.Digest,
		})
		var rootRelocAt int
		switch contract.Name {
		case runtimeabi.MemoryRuntimeDomainOpenV2Symbol:
			rootRelocAt = emitMemoryRuntimeDomainOpenV2(emitter)
		case runtimeabi.MemoryRuntimeDomainCloseV2Symbol:
			rootRelocAt = emitMemoryRuntimeDomainCloseV2(memoryRuntimeDropEmitter{
				e: emitter, relocs: &obj.Relocs, fatalOffsets: fatalOffsets,
			})
		default:
			return nil, fmt.Errorf("unsupported memory runtime domain symbol %q", contract.Name)
		}
		obj.Relocs = append(obj.Relocs, tobj.Reloc{
			Kind: tobj.RelocDataDisp32, At: uint32(rootRelocAt),
		})
	}
	obj.Code = emitter.Buf
	return obj, nil
}

func emitMemoryRuntimeDomainOpenV2(e *x64.Emitter) int {
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(domainOpenFrameBytes)
	e.MovMem64RbpDispRdi(domainOpenLocalParentDomain)
	e.MovMem64RbpDispRsi(domainOpenLocalParentAuthority)
	e.MovMem64RbpDispRdx(domainOpenLocalKind)
	e.MovMem64RbpDispRcx(domainOpenLocalOwnerKind)
	e.MovMem64RbpDispR8(domainOpenLocalOwnerHandle)
	e.MovMem64RbpDispR9(domainOpenLocalOwnerGeneration)
	e.MovRaxFromRbpDisp(16)
	e.MovMem64RbpDispRax(domainOpenLocalBudget)
	e.MovRaxFromRbpDisp(24)
	e.MovMem64RbpDispRax(domainOpenLocalOutput)
	rootRelocAt := emitLinuxX64MemoryRootAddress(e)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(domainOpenLocalRoot)
	emitDomainRequireAndZeroOpenOutput(e)
	emitDomainValidateOpenKindOwner(e)
	emitDomainAcquireDirectoryOperation(e, domainOpenLocalRoot, true)
	emitDomainRequireActiveLifecycleWithDirectoryOperation(
		e, domainOpenLocalRoot, false, true,
	)
	emitWorkerAcquireRegistryLock(e, domainOpenLocalRoot)
	emitDomainRequireActiveLifecycleWithDirectoryOperation(
		e, domainOpenLocalRoot, true, true,
	)
	emitDomainLoadArenas(e, domainOpenLocalRoot, domainOpenLocalArena,
		domainOpenLocalAuthorityArena, true)
	emitDomainValidateTypedOwner(e, true, domainOpenLocalOwnerKind,
		domainOpenLocalOwnerHandle, domainOpenLocalOwnerGeneration,
		domainOpenLocalBudget, domainOpenLocalOwnerEntry, domainOpenLocalOwnerRow,
		domainOpenLocalRoot)
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle:    domainOpenLocalParentDomain,
		authority: domainOpenLocalParentAuthority,
		root:      domainOpenLocalRoot, arena: domainOpenLocalArena,
		authorityArena: domainOpenLocalAuthorityArena,
		slot:           domainOpenLocalParentSlot,
		authoritySlot:  domainOpenLocalParentAuthoritySlot,
		ordinal:        domainOpenLocalParentOrdinal, page: domainOpenLocalParentPage,
		openAPI: true,
	})
	emitDomainValidateOwnerParent(e)
	emitDomainPreflightOpenCounts(e)
	emitDomainSelectOpenSlot(e)
	emitDomainCommitOpen(e)
	emitDomainReleaseDirectoryOperation(e, domainOpenLocalRoot, true)
	emitDomainLockedSuccessOpen(e)
	return rootRelocAt
}

func emitDomainRequireAndZeroOpenOutput(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(domainOpenLocalOutput)
	e.TestRaxRax()
	nonzeroAt := e.JnzRel32()
	emitDomainReturn(e, true, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	e.Emit(0x48, 0xf7, 0xc0, 0x07, 0, 0, 0)
	alignedAt := e.JzRel32()
	emitDomainReturn(e, true, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	e.MovRdiRax()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(runtimeabi.MemoryDomainBindingV1DomainOffset)
	e.MovMem64RdiDispRax(runtimeabi.MemoryDomainBindingV1AuthorityOffset)
}

func emitDomainZeroOpenOutputIfSafe(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(domainOpenLocalOutput)
	e.TestRaxRax()
	doneAt := e.JzRel32()
	e.Emit(0x48, 0xf7, 0xc0, 0x07, 0, 0, 0)
	unalignedAt := e.JnzRel32()
	e.MovRdiRax()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(runtimeabi.MemoryDomainBindingV1DomainOffset)
	e.MovMem64RdiDispRax(runtimeabi.MemoryDomainBindingV1AuthorityOffset)
	target := len(e.Buf)
	patchMemoryRuntimeJump(e, doneAt, target)
	patchMemoryRuntimeJump(e, unalignedAt, target)
}

func emitDomainValidateOpenKindOwner(e *x64.Emitter) {
	validJumps := make([]int, 0, 7)
	for _, row := range []struct {
		kind  runtimeabi.MemoryDomainKindV2
		owner runtimeabi.MemoryDomainOwnerKindV2
	}{
		{runtimeabi.MemoryDomainTaskV2, runtimeabi.MemoryDomainOwnerTaskV2},
		{runtimeabi.MemoryDomainActorV2, runtimeabi.MemoryDomainOwnerActorV2},
		{runtimeabi.MemoryDomainIslandV2, runtimeabi.MemoryDomainOwnerIslandV2},
		{runtimeabi.MemoryDomainRequestV2, runtimeabi.MemoryDomainOwnerRequestV2},
		{runtimeabi.MemoryDomainExternalV2, runtimeabi.MemoryDomainOwnerRuntimeV2},
		{runtimeabi.MemoryDomainSurfaceRenderV2, runtimeabi.MemoryDomainOwnerSurfaceRenderV2},
		{runtimeabi.MemoryDomainSurfaceTextV2, runtimeabi.MemoryDomainOwnerSurfaceTextV2},
	} {
		e.MovRaxFromRbpDisp(domainOpenLocalKind)
		e.CmpRaxImm32(int32(row.kind))
		nextAt := e.JnzRel32()
		e.MovRaxFromRbpDisp(domainOpenLocalOwnerKind)
		e.CmpRaxImm32(int32(row.owner))
		validJumps = append(validJumps, e.JzRel32())
		patchMemoryRuntimeJump(e, nextAt, len(e.Buf))
	}
	emitDomainReturn(e, true, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	validAt := len(e.Buf)
	for _, jump := range validJumps {
		patchMemoryRuntimeJump(e, jump, validAt)
	}
	for _, local := range []int32{domainOpenLocalOwnerHandle, domainOpenLocalOwnerGeneration} {
		e.MovRaxFromRbpDisp(local)
		e.TestRaxRax()
		nonzeroAt := e.JnzRel32()
		emitDomainReturn(e, true, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
		patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	}
}

func emitDomainLoadArenas(e *x64.Emitter, rootLocal, arenaLocal,
	authorityArenaLocal int32, openAPI bool) {
	emitDomainLoadRootToRdi(e, rootLocal)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDomainArenaOffset)
	e.TestRaxRax()
	domainAt := e.JnzRel32()
	emitDomainLockedReturn(e, rootLocal, openAPI, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, domainAt, len(e.Buf))
	e.MovMem64RbpDispRax(arenaLocal)
	emitDomainLoadRootToRdi(e, rootLocal)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootAuthorityArenaOffset)
	e.TestRaxRax()
	authorityAt := e.JnzRel32()
	emitDomainLockedReturn(e, rootLocal, openAPI, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, authorityAt, len(e.Buf))
	e.MovMem64RbpDispRax(authorityArenaLocal)
}

func emitDomainValidateTypedOwner(e *x64.Emitter, opening bool,
	ownerKindLocal, ownerHandleLocal, ownerGenerationLocal, budgetLocal,
	entryLocal, rowLocal, rootLocal int32) {
	emitDomainLoadRootToRdi(e, rootLocal)
	e.AddRdiImm32(linuxX64MemoryRootTypedOwnerDirectoryOffset)
	e.MovEaxFromRdiDisp(linuxX64MemoryTypedDirectoryABIOffset)
	e.CmpEaxImm32(2)
	abiAt := e.JzRel32()
	emitDomainTypedOwnerLockedReturn(
		e,
		rootLocal,
		opening,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
	)
	patchMemoryRuntimeJump(e, abiAt, len(e.Buf))
	e.MovEaxFromRdiDisp(linuxX64MemoryTypedDirectoryBytesOffset)
	e.CmpEaxImm32(linuxX64MemoryTypedDirectoryBytes)
	bytesAt := e.JzRel32()
	emitDomainTypedOwnerLockedReturn(
		e,
		rootLocal,
		opening,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
	)
	patchMemoryRuntimeJump(e, bytesAt, len(e.Buf))
	e.MovEaxFromRdiDisp(linuxX64MemoryTypedDirectoryEntryCountOffset)
	e.CmpEaxImm32(linuxX64MemoryTypedDirectoryEntryCount)
	countAt := e.JzRel32()
	emitDomainTypedOwnerLockedReturn(
		e,
		rootLocal,
		opening,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
	)
	patchMemoryRuntimeJump(e, countAt, len(e.Buf))
	e.MovEaxFromRdiDisp(linuxX64MemoryTypedDirectoryEntryBytesOffset)
	e.CmpEaxImm32(linuxX64MemoryTypedDirectoryEntryBytes)
	entryBytesAt := e.JzRel32()
	emitDomainTypedOwnerLockedReturn(
		e,
		rootLocal,
		opening,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
	)
	patchMemoryRuntimeJump(e, entryBytesAt, len(e.Buf))
	for offset := int32(32); offset < linuxX64MemoryTypedDirectoryEntriesOffset; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		e.TestRaxRax()
		zeroAt := e.JzRel32()
		emitDomainTypedOwnerLockedReturn(
			e, rootLocal, opening, runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		)
		patchMemoryRuntimeJump(e, zeroAt, len(e.Buf))
	}
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedDirectoryControlOffset)
	e.MovRdxRax()
	e.Emit(0x48, 0xc1, 0xea, 0x20)
	e.CmpEdxImm32(1)
	generationAt := e.JzRel32()
	emitDomainTypedOwnerLockedReturn(
		e,
		rootLocal,
		opening,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
	)
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
	e.Emit(0xa9, 0x00, 0xfc, 0xff, 0xff) // test eax, reserved bits 10..31
	reservedAt := e.JzRel32()
	emitDomainTypedOwnerLockedReturn(
		e,
		rootLocal,
		opening,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
	)
	patchMemoryRuntimeJump(e, reservedAt, len(e.Buf))
	e.MovEdxEax()
	e.Emit(0xc1, 0xea, 0x02)
	e.Emit(0x81, 0xe2, 0xff, 0, 0, 0)
	e.TestEdxEdx()
	operationAt := e.JnzRel32()
	emitDomainTypedOwnerLockedReturn(
		e,
		rootLocal,
		opening,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
	)
	patchMemoryRuntimeJump(e, operationAt, len(e.Buf))
	e.Emit(0x25, 0x03, 0, 0, 0)
	e.CmpEaxImm32(1)
	activeAt := e.JzRel32()
	emitDomainTypedOwnerLockedReturn(e, rootLocal, opening, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))

	selectedJumps := make([]int, 0, len(domainOwnerShapes()))
	for _, shape := range domainOwnerShapes() {
		e.MovRaxFromRbpDisp(ownerKindLocal)
		e.CmpRaxImm32(int32(shape.ownerKind))
		nextAt := e.JnzRel32()
		emitDomainLoadRootToRdi(e, rootLocal)
		e.AddRdiImm32(linuxX64MemoryRootTypedOwnerDirectoryOffset)
		e.MovRaxFromRdiDisp(linuxX64MemoryTypedDirectoryBoundMaskOffset)
		e.MovRdxRax()
		e.Emit(0x48, 0xc1, 0xea, 0x06)
		e.TestRdxRdx()
		maskAt := e.JzRel32()
		emitDomainTypedOwnerLockedReturn(
			e, rootLocal, opening, runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		)
		patchMemoryRuntimeJump(e, maskAt, len(e.Buf))
		e.Emit(0x48, 0xf7, 0xc0)
		emitWorkerUint32(e, 1<<shape.ordinal)
		boundAt := e.JnzRel32()
		emitDomainTypedOwnerLockedReturn(
			e,
			rootLocal,
			opening,
			runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		)
		patchMemoryRuntimeJump(e, boundAt, len(e.Buf))
		e.AddRdiImm32(linuxX64MemoryTypedDirectoryEntriesOffset +
			int32(shape.ordinal)*linuxX64MemoryTypedDirectoryEntryBytes)
		e.MovRaxRdi()
		e.MovMem64RbpDispRax(entryLocal)
		emitDomainValidateTypedOwnerEntry(e, shape, opening, rootLocal)
		selectedJumps = append(selectedJumps, e.JmpRel32())
		patchMemoryRuntimeJump(e, nextAt, len(e.Buf))
	}
	emitDomainTypedOwnerLockedReturn(
		e,
		rootLocal,
		opening,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
	)
	selectedAt := len(e.Buf)
	for _, jump := range selectedJumps {
		patchMemoryRuntimeJump(e, jump, selectedAt)
	}

	e.MovRaxFromRbpDisp(entryLocal)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryTypedEntryRowCountOffset)
	e.MovEdxEax()
	e.MovRaxFromRbpDisp(ownerHandleLocal)
	e.TestRaxRax()
	handleAt := e.JnzRel32()
	emitDomainTypedOwnerLockedReturn(
		e,
		rootLocal,
		opening,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
	)
	patchMemoryRuntimeJump(e, handleAt, len(e.Buf))
	e.Emit(0x48, 0x39, 0xd0)
	handleBoundAt := emitDomainJbeRel32(e)
	emitDomainTypedOwnerLockedReturn(
		e,
		rootLocal,
		opening,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
	)
	patchMemoryRuntimeJump(e, handleBoundAt, len(e.Buf))
	e.Emit(0x48, 0x83, 0xe8, 0x01)
	e.MovRcxRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryTypedEntryRowBytesOffset)
	e.Emit(0x48, 0x0f, 0xaf, 0xc1)
	e.MovRdxFromRdiDisp(linuxX64MemoryTypedEntryArenaBaseOffset)
	e.AddRaxRdx()
	rowAt := e.JaeRel32()
	emitDomainTypedOwnerLockedReturn(
		e, rootLocal, opening, runtimeabi.MemoryRuntimeV2StatusStaleHandle,
	)
	patchMemoryRuntimeJump(e, rowAt, len(e.Buf))
	e.MovMem64RbpDispRax(rowLocal)
	e.MovRdxRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryTypedEntryGenerationOffsetOffset)
	e.AddRaxRdx()
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	emitDomainMovRdxFromRbp(e, ownerGenerationLocal)
	e.Emit(0x48, 0x39, 0xd0)
	ownerGenerationAt := e.JzRel32()
	emitDomainTypedOwnerLockedReturn(
		e,
		rootLocal,
		opening,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
	)
	patchMemoryRuntimeJump(e, ownerGenerationAt, len(e.Buf))

	e.MovRaxFromRbpDisp(entryLocal)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryTypedEntryStateOffsetOffset)
	emitDomainMovRdxFromRbp(e, rowLocal)
	e.AddRaxRdx()
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(0)
	if opening {
		e.CmpEaxImm32(1)
		stateAt := e.JzRel32()
		emitDomainTypedOwnerLockedReturn(
			e,
			rootLocal,
			true,
			runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		)
		patchMemoryRuntimeJump(e, stateAt, len(e.Buf))
	} else {
		e.CmpEaxImm32(1)
		openingAt := e.JzRel32()
		e.CmpEaxImm32(3)
		closingAt := e.JzRel32()
		e.CmpEaxImm32(7)
		actorClosingAt := e.JzRel32()
		e.CmpEaxImm32(8)
		taskClosingAt := e.JzRel32()
		emitDomainTypedOwnerLockedReturn(e, rootLocal, false, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		stateAt := len(e.Buf)
		for _, jump := range []int{openingAt, closingAt, actorClosingAt, taskClosingAt} {
			patchMemoryRuntimeJump(e, jump, stateAt)
		}
	}

	// Every non-composite owner row carries its exact zero-based ordinal.
	e.MovRaxFromRbpDisp(ownerKindLocal)
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerTaskV2))
	compositeTaskAt := e.JzRel32()
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerActorV2))
	compositeActorAt := e.JzRel32()
	e.MovRaxFromRbpDisp(rowLocal)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(4)
	e.MovEdxEax()
	e.MovRaxFromRbpDisp(ownerHandleLocal)
	e.Emit(0x48, 0x83, 0xe8, 0x01)
	e.Emit(0x48, 0x39, 0xd0)
	ordinalAt := e.JzRel32()
	emitDomainTypedOwnerLockedReturn(e, rootLocal, opening,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, ordinalAt, len(e.Buf))
	nonCompositeDoneAt := e.JmpRel32()
	compositeTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, compositeTaskAt, compositeTarget)
	patchMemoryRuntimeJump(e, compositeActorAt, compositeTarget)
	patchMemoryRuntimeJump(e, nonCompositeDoneAt, len(e.Buf))

	// Request rows must carry a nonzero authoritative request sequence.
	e.MovRaxFromRbpDisp(ownerKindLocal)
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerRequestV2))
	notRequestAt := e.JnzRel32()
	e.MovRaxFromRbpDisp(rowLocal)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(40)
	e.TestRaxRax()
	sequenceAt := e.JnzRel32()
	emitDomainTypedOwnerLockedReturn(e, rootLocal, opening,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, sequenceAt, len(e.Buf))
	patchMemoryRuntimeJump(e, notRequestAt, len(e.Buf))

	if opening {
		emitDomainValidateTypedOwnerOpenBinding(e, ownerKindLocal, budgetLocal,
			entryLocal, rowLocal, rootLocal)
	} else {
		emitDomainValidateTypedOwnerCloseBinding(e, entryLocal, rowLocal, rootLocal)
	}
	emitDomainRevalidateTypedOwnerEntry(e, entryLocal, rootLocal, opening)
}

func emitDomainValidateTypedOwnerEntry(e *x64.Emitter, shape domainOwnerShape,
	openAPI bool, rootLocal int32) {
	emitDomainValidateTypedOwnerEntryCore(e, shape, openAPI, rootLocal, true)
}

func emitDomainTypedOwnerLockedReturn(
	e *x64.Emitter,
	rootLocal int32,
	openAPI bool,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	if openAPI {
		emitDomainLockedReturn(e, rootLocal, true, status)
		return
	}
	emitDomainReleaseDirectoryOperation(e, rootLocal, false)
	emitWorkerReleaseRegistryLock(e, rootLocal)
	emitDomainReturn(e, false, status)
}

func emitDomainValidateTypedOwnerEntryCore(e *x64.Emitter, shape domainOwnerShape,
	openAPI bool, rootLocal int32, validateSurfacePeer bool) {
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedEntryControlOffset)
	emitDomainMovRdxImm64(e, uint64(1)<<32|2)
	e.Emit(0x48, 0x39, 0xd0)
	activeAt := e.JzRel32()
	for _, pending := range []uint64{uint64(1) << 32, uint64(1)<<32 | 1} {
		emitDomainMovRdxImm64(e, pending)
		e.Emit(0x48, 0x39, 0xd0)
		notPendingAt := e.JnzRel32()
		emitDomainTypedOwnerLockedReturn(
			e, rootLocal, openAPI, runtimeabi.MemoryRuntimeV2StatusBusy,
		)
		patchMemoryRuntimeJump(e, notPendingAt, len(e.Buf))
	}
	emitDomainTypedOwnerLockedReturn(
		e,
		rootLocal,
		openAPI,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
	)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
	checks := []struct {
		offset int32
		value  uint32
	}{
		{linuxX64MemoryTypedEntryResolverClassOffset, uint32(shape.class)},
		{linuxX64MemoryTypedEntryOwnerKindMaskOffset, shape.descriptor.OwnerKindMask},
		{linuxX64MemoryTypedEntryArenaBytesOffset, shape.descriptor.ArenaBytes},
		{linuxX64MemoryTypedEntryRowBytesOffset, shape.descriptor.RowBytes},
		{linuxX64MemoryTypedEntryRowCountOffset, shape.descriptor.RowCount},
		{linuxX64MemoryTypedEntryStateOffsetOffset, shape.descriptor.StateOffset},
		{linuxX64MemoryTypedEntryGenerationOffsetOffset, shape.descriptor.GenerationOffset},
		{linuxX64MemoryTypedEntryDomainOffsetOffset, shape.descriptor.DomainOffset},
		{linuxX64MemoryTypedEntryAuthorityOffsetOffset, shape.descriptor.AuthorityOffset},
		{linuxX64MemoryTypedEntryResolverProfileOffset, shape.descriptor.ResolverProfile},
	}
	for _, check := range checks {
		e.MovEaxFromRdiDisp(check.offset)
		e.CmpEaxImm32(int32(check.value))
		matchedAt := e.JzRel32()
		emitDomainTypedOwnerLockedReturn(
			e,
			rootLocal,
			openAPI,
			runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		)
		patchMemoryRuntimeJump(e, matchedAt, len(e.Buf))
	}
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedEntryArenaBaseOffset)
	e.TestRaxRax()
	baseAt := e.JnzRel32()
	emitDomainTypedOwnerLockedReturn(
		e,
		rootLocal,
		openAPI,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
	)
	patchMemoryRuntimeJump(e, baseAt, len(e.Buf))
	e.Emit(0x48, 0xf7, 0xc0, 0x3f, 0, 0, 0)
	alignedAt := e.JzRel32()
	emitDomainTypedOwnerLockedReturn(
		e,
		rootLocal,
		openAPI,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
	)
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedEntryArenaGenerationOffset)
	e.CmpRaxImm32(1)
	arenaGenerationAt := e.JzRel32()
	emitDomainTypedOwnerLockedReturn(
		e,
		rootLocal,
		openAPI,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
	)
	patchMemoryRuntimeJump(e, arenaGenerationAt, len(e.Buf))
	for word := 0; word < 4; word++ {
		e.MovRaxFromRdiDisp(linuxX64MemoryTypedEntryLayoutDigestOffset + int32(word*8))
		emitDomainMovRdxImm64(e, binary.LittleEndian.Uint64(shape.descriptor.LayoutDigest[word*8:]))
		e.Emit(0x48, 0x39, 0xd0)
		digestAt := e.JzRel32()
		emitDomainTypedOwnerLockedReturn(
			e,
			rootLocal,
			openAPI,
			runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		)
		patchMemoryRuntimeJump(e, digestAt, len(e.Buf))
	}
	if !validateSurfacePeer ||
		(shape.class != runtimeabi.MemoryTypedOwnerResolverSurfaceRenderV2 &&
			shape.class != runtimeabi.MemoryTypedOwnerResolverSurfaceTextV2) {
		return
	}
	var peer domainOwnerShape
	peerFound := false
	for _, candidate := range domainOwnerShapes() {
		if candidate.class != shape.class &&
			(candidate.class == runtimeabi.MemoryTypedOwnerResolverSurfaceRenderV2 ||
				candidate.class == runtimeabi.MemoryTypedOwnerResolverSurfaceTextV2) {
			peer = candidate
			peerFound = true
			break
		}
	}
	if !peerFound {
		panic("memory runtime Surface owner peer shape is unavailable")
	}
	emitDomainLoadRootToRdi(e, rootLocal)
	e.AddRdiImm32(linuxX64MemoryRootTypedOwnerDirectoryOffset)
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedDirectoryBoundMaskOffset)
	e.Emit(0x48, 0xf7, 0xc0)
	emitWorkerUint32(e, 1<<peer.ordinal)
	boundAt := e.JnzRel32()
	emitDomainTypedOwnerLockedReturn(e, rootLocal, openAPI,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, boundAt, len(e.Buf))
	e.AddRdiImm32(linuxX64MemoryTypedDirectoryEntriesOffset +
		int32(peer.ordinal)*linuxX64MemoryTypedDirectoryEntryBytes)
	emitDomainValidateTypedOwnerEntryCore(e, peer, openAPI, rootLocal, false)
	e.Emit(0x4c, 0x8b, 0x87)
	emitWorkerUint32(e, int(linuxX64MemoryTypedEntryArenaBaseOffset))
	e.Emit(0x4c, 0x8b, 0x8f)
	emitWorkerUint32(e, int(linuxX64MemoryTypedEntryArenaGenerationOffset))
	emitDomainLoadRootToRdi(e, rootLocal)
	e.AddRdiImm32(linuxX64MemoryRootTypedOwnerDirectoryOffset +
		linuxX64MemoryTypedDirectoryEntriesOffset +
		int32(shape.ordinal)*linuxX64MemoryTypedDirectoryEntryBytes)
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedEntryArenaBaseOffset)
	e.Emit(0x4c, 0x39, 0xc0) // cmp rax, r8
	baseMatchAt := e.JzRel32()
	emitDomainTypedOwnerLockedReturn(e, rootLocal, openAPI,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, baseMatchAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedEntryArenaGenerationOffset)
	e.Emit(0x4c, 0x39, 0xc8) // cmp rax, r9
	generationMatchAt := e.JzRel32()
	emitDomainTypedOwnerLockedReturn(e, rootLocal, openAPI,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, generationMatchAt, len(e.Buf))
}

func emitDomainValidateTypedOwnerOpenBinding(e *x64.Emitter,
	ownerKindLocal, budgetLocal, entryLocal, rowLocal, rootLocal int32) {
	e.MovRaxFromRbpDisp(entryLocal)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryTypedEntryDomainOffsetOffset)
	emitDomainMovRdxFromRbp(e, rowLocal)
	e.AddRaxRdx()
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.MovRdxFromRdiDisp(8)
	e.Emit(0x48, 0x09, 0xd0)
	emptyAt := e.JzRel32()
	emitDomainLockedReturn(e, rootLocal, true, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, emptyAt, len(e.Buf))

	e.MovRaxFromRbpDisp(ownerKindLocal)
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerSurfaceRenderV2))
	notRenderAt := e.JnzRel32()
	e.MovRaxFromRbpDisp(rowLocal)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(32)
	e.MovRdxFromRdiDisp(40)
	e.Emit(0x48, 0x09, 0xd0)
	textEmptyAt := e.JzRel32()
	emitDomainLockedReturn(e, rootLocal, true,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, textEmptyAt, len(e.Buf))
	patchMemoryRuntimeJump(e, notRenderAt, len(e.Buf))
	e.MovRaxFromRbpDisp(ownerKindLocal)
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerSurfaceTextV2))
	notTextAt := e.JnzRel32()
	e.MovRaxFromRbpDisp(rowLocal)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(16)
	e.MovRdxFromRdiDisp(24)
	e.Emit(0x48, 0x09, 0xd0)
	renderPresentAt := e.JnzRel32()
	emitDomainLockedReturn(e, rootLocal, true,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, renderPresentAt, len(e.Buf))
	emitDomainValidateSurfaceTextRenderBinding(e, rowLocal, rootLocal)
	patchMemoryRuntimeJump(e, notTextAt, len(e.Buf))

	validBudgetJumps := make([]int, 0, 7)
	for _, row := range []struct {
		owner  runtimeabi.MemoryDomainOwnerKindV2
		budget uint64
	}{
		{runtimeabi.MemoryDomainOwnerTaskV2, runtimeabi.MemoryTaskBudgetBytesV2},
		{runtimeabi.MemoryDomainOwnerActorV2, runtimeabi.MemoryActorBudgetBytesV2},
		{runtimeabi.MemoryDomainOwnerRequestV2, runtimeabi.MemoryRequestBudgetBytesV2},
		{runtimeabi.MemoryDomainOwnerSurfaceRenderV2, runtimeabi.MemorySurfaceRenderBudgetBytesV2},
		{runtimeabi.MemoryDomainOwnerSurfaceTextV2, runtimeabi.MemorySurfaceTextBudgetBytesV2},
	} {
		e.MovRaxFromRbpDisp(ownerKindLocal)
		e.CmpRaxImm32(int32(row.owner))
		nextAt := e.JnzRel32()
		e.MovRaxFromRbpDisp(budgetLocal)
		emitDomainMovRdxImm64(e, row.budget)
		e.Emit(0x48, 0x39, 0xd0)
		validBudgetJumps = append(validBudgetJumps, e.JzRel32())
		patchMemoryRuntimeJump(e, nextAt, len(e.Buf))
	}

	e.MovRaxFromRbpDisp(ownerKindLocal)
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerIslandV2))
	notIslandAt := e.JnzRel32()
	e.MovRaxFromRbpDisp(rowLocal)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(24)
	emitDomainMovRdxFromRbp(e, budgetLocal)
	e.Emit(0x48, 0x39, 0xd0)
	islandBudgetAt := e.JzRel32()
	emitDomainLockedReturn(e, rootLocal, true, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, islandBudgetAt, len(e.Buf))
	e.CmpRaxImm32(int32(runtimeabi.MemoryIslandCapacityMaxBytesV2))
	validBudgetJumps = append(validBudgetJumps, emitDomainJbeRel32(e))
	patchMemoryRuntimeJump(e, notIslandAt, len(e.Buf))

	e.MovRaxFromRbpDisp(ownerKindLocal)
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerRuntimeV2))
	notRuntimeAt := e.JnzRel32()
	for _, row := range []struct {
		handle uint32
		budget uint64
	}{
		{1, runtimeabi.MemoryRuntimeKernelBudgetBytesV2},
		{2, runtimeabi.MemoryRuntimeSurfaceBudgetBytesV2},
		{3, runtimeabi.MemoryRuntimeActorBudgetBytesV2},
		{4, runtimeabi.MemoryRuntimeActorNetworkBudgetBytesV2},
		{5, runtimeabi.MemoryRuntimeSupervisorFactoryBudgetBytesV2},
	} {
		e.MovRaxFromRbpDisp(domainOpenLocalOwnerHandle)
		e.CmpRaxImm32(int32(row.handle))
		nextAt := e.JnzRel32()
		e.MovRaxFromRbpDisp(budgetLocal)
		emitDomainMovRdxImm64(e, row.budget)
		e.Emit(0x48, 0x39, 0xd0)
		budgetMismatchAt := e.JnzRel32()
		expectedDigest, ok := runtimeabi.MemoryRuntimeOwnerContractDigestV2(
			uint64(row.handle),
		)
		if !ok {
			panic("memory runtime owner contract digest is unavailable")
		}
		e.MovRaxFromRbpDisp(rowLocal)
		e.MovRdiRax()
		for word := 0; word < 4; word++ {
			e.MovRaxFromRdiDisp(32 + int32(word*8))
			emitDomainMovRdxImm64(e, binary.LittleEndian.Uint64(
				expectedDigest[word*8:(word+1)*8],
			))
			e.Emit(0x48, 0x39, 0xd0)
			digestAt := e.JzRel32()
			emitDomainLockedReturn(e, rootLocal, true,
				runtimeabi.MemoryRuntimeV2StatusStaleHandle)
			patchMemoryRuntimeJump(e, digestAt, len(e.Buf))
		}
		validBudgetJumps = append(validBudgetJumps, e.JmpRel32())
		patchMemoryRuntimeJump(e, budgetMismatchAt, len(e.Buf))
		patchMemoryRuntimeJump(e, nextAt, len(e.Buf))
	}
	patchMemoryRuntimeJump(e, notRuntimeAt, len(e.Buf))
	emitDomainLockedReturn(e, rootLocal, true, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	validAt := len(e.Buf)
	for _, jump := range validBudgetJumps {
		patchMemoryRuntimeJump(e, jump, validAt)
	}

	// The Actor/Task composite distinguishes Task through the frozen flag.
	e.MovRaxFromRbpDisp(ownerKindLocal)
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerTaskV2))
	taskAt := e.JzRel32()
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerActorV2))
	doneAt := e.JnzRel32()
	e.XorEdxEdx()
	checkAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, taskAt, len(e.Buf))
	e.MovEdxImm32(1)
	patchMemoryRuntimeJump(e, checkAt, len(e.Buf))
	e.MovRaxFromRbpDisp(rowLocal)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(280)
	e.Emit(0x39, 0xd0)
	flagAt := e.JzRel32()
	emitDomainLockedReturn(e, rootLocal, true, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, flagAt, len(e.Buf))
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

func emitDomainValidateSurfaceTextRenderBinding(
	e *x64.Emitter,
	rowLocal int32,
	rootLocal int32,
) {
	e.MovRaxFromRbpDisp(rowLocal)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(16)
	e.MovMem64RbpDispRax(domainOpenLocalDomainHandle)
	e.MovRaxFromRdiDisp(24)
	e.MovMem64RbpDispRax(domainOpenLocalAuthorityHandle)
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle: domainOpenLocalDomainHandle, authority: domainOpenLocalAuthorityHandle,
		root: rootLocal, arena: domainOpenLocalArena,
		authorityArena: domainOpenLocalAuthorityArena,
		slot:           domainOpenLocalSlot, authoritySlot: domainOpenLocalAuthoritySlot,
		ordinal: domainOpenLocalOrdinal, page: domainOpenLocalPage,
		openAPI: true,
	})
	e.MovRaxFromRbpDisp(domainOpenLocalSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainKindOwnerOffset)
	emitDomainMovRdxImm64(e, uint64(runtimeabi.MemoryDomainOwnerSurfaceRenderV2)<<32|
		uint64(runtimeabi.MemoryDomainSurfaceRenderV2))
	e.Emit(0x48, 0x39, 0xd0)
	kindAt := e.JzRel32()
	emitDomainLockedReturn(e, rootLocal, true,
		runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
	patchMemoryRuntimeJump(e, kindAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainOwnerHandleOffset)
	emitDomainMovRdxFromRbp(e, domainOpenLocalOwnerHandle)
	e.Emit(0x48, 0x39, 0xd0)
	handleAt := e.JzRel32()
	emitDomainLockedReturn(e, rootLocal, true,
		runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
	patchMemoryRuntimeJump(e, handleAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainOwnerGenerationOffset)
	emitDomainMovRdxFromRbp(e, domainOpenLocalOwnerGeneration)
	e.Emit(0x48, 0x39, 0xd0)
	generationAt := e.JzRel32()
	emitDomainLockedReturn(e, rootLocal, true,
		runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
}

func emitDomainRevalidateTypedOwnerEntry(
	e *x64.Emitter,
	entryLocal int32,
	rootLocal int32,
	openAPI bool,
) {
	e.MovRaxFromRbpDisp(entryLocal)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedEntryControlOffset)
	emitDomainMovRdxImm64(e, uint64(1)<<32|2)
	e.Emit(0x48, 0x39, 0xd0)
	controlAt := e.JzRel32()
	emitDomainTypedOwnerLockedReturn(
		e, rootLocal, openAPI, runtimeabi.MemoryRuntimeV2StatusStaleHandle,
	)
	patchMemoryRuntimeJump(e, controlAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedEntryArenaGenerationOffset)
	e.CmpRaxImm32(1)
	generationAt := e.JzRel32()
	emitDomainTypedOwnerLockedReturn(
		e, rootLocal, openAPI, runtimeabi.MemoryRuntimeV2StatusStaleHandle,
	)
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
}

func emitDomainValidateTypedOwnerCloseBinding(e *x64.Emitter,
	entryLocal, rowLocal, rootLocal int32) {
	e.MovRaxFromRbpDisp(entryLocal)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryTypedEntryDomainOffsetOffset)
	emitDomainMovRdxFromRbp(e, rowLocal)
	e.AddRaxRdx()
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	emitDomainMovRdxFromRbp(e, domainCloseLocalHandle)
	e.Emit(0x48, 0x39, 0xd0)
	domainAt := e.JzRel32()
	emitDomainTypedOwnerLockedReturn(
		e,
		rootLocal,
		false,
		runtimeabi.MemoryRuntimeV2StatusDomainMismatch,
	)
	patchMemoryRuntimeJump(e, domainAt, len(e.Buf))
	e.MovRaxFromRdiDisp(8)
	emitDomainMovRdxFromRbp(e, domainCloseLocalAuthority)
	e.Emit(0x48, 0x39, 0xd0)
	authorityAt := e.JzRel32()
	emitDomainTypedOwnerLockedReturn(
		e,
		rootLocal,
		false,
		runtimeabi.MemoryRuntimeV2StatusDomainMismatch,
	)
	patchMemoryRuntimeJump(e, authorityAt, len(e.Buf))
}

func emitDomainValidateOwnerParent(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(domainOpenLocalOwnerKind)
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerRequestV2))
	requestAt := e.JzRel32()
	emitDomainRequireProcessParent(e)
	doneAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, requestAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainOpenLocalOwnerRow)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(16)
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerProcessV2))
	processAt := e.JzRel32()
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerRuntimeV2))
	runtimeAt := e.JzRel32()
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerTaskV2))
	typedAt := e.JzRel32()
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerActorV2))
	typedActorAt := e.JzRel32()
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	processTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, processAt, processTarget)
	emitDomainRequireProcessParent(e)
	emitDomainValidateRequestProcessIdentity(e)
	requestProcessDoneAt := e.JmpRel32()
	runtimeTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, runtimeAt, runtimeTarget)
	emitDomainRequireProcessParent(e)
	emitDomainValidateRequestRuntimeParent(e)
	requestRuntimeDoneAt := e.JmpRel32()
	typedTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, typedAt, typedTarget)
	patchMemoryRuntimeJump(e, typedActorAt, typedTarget)
	e.MovRaxFromRbpDisp(domainOpenLocalParentSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainKindOwnerOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	emitDomainMovRdxFromRbp(e, domainOpenLocalOwnerRow)
	e.MovRdiRdx()
	e.MovRdxFromRdiDisp(16)
	e.Emit(0x48, 0x39, 0xd0)
	kindAt := e.JzRel32()
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
	patchMemoryRuntimeJump(e, kindAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainOpenLocalParentSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainOwnerHandleOffset)
	emitDomainMovRdxFromRbp(e, domainOpenLocalOwnerRow)
	e.MovRdiRdx()
	e.MovRdxFromRdiDisp(24)
	e.Emit(0x48, 0x39, 0xd0)
	handleAt := e.JzRel32()
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
	patchMemoryRuntimeJump(e, handleAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainOpenLocalParentSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainOwnerGenerationOffset)
	emitDomainMovRdxFromRbp(e, domainOpenLocalOwnerRow)
	e.MovRdiRdx()
	e.MovRdxFromRdiDisp(32)
	e.Emit(0x48, 0x39, 0xd0)
	generationAt := e.JzRel32()
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
	target := len(e.Buf)
	patchMemoryRuntimeJump(e, requestProcessDoneAt, target)
	patchMemoryRuntimeJump(e, requestRuntimeDoneAt, target)
	patchMemoryRuntimeJump(e, doneAt, target)
}

func emitDomainValidateRequestProcessIdentity(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(domainOpenLocalOwnerRow)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(24)
	e.CmpRaxImm32(1)
	handleAt := e.JzRel32()
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
	patchMemoryRuntimeJump(e, handleAt, len(e.Buf))
	e.MovRaxFromRdiDisp(32)
	e.CmpRaxImm32(1)
	generationAt := e.JzRel32()
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
}

func emitDomainValidateRequestRuntimeParent(e *x64.Emitter) {
	var shape domainOwnerShape
	found := false
	for _, candidate := range domainOwnerShapes() {
		if candidate.ownerKind == runtimeabi.MemoryDomainOwnerRuntimeV2 {
			shape = candidate
			found = true
			break
		}
	}
	if !found {
		panic("memory runtime Runtime owner shape is unavailable")
	}

	emitDomainLoadRootToRdi(e, domainOpenLocalRoot)
	e.AddRdiImm32(linuxX64MemoryRootTypedOwnerDirectoryOffset)
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedDirectoryBoundMaskOffset)
	e.Emit(0x48, 0xf7, 0xc0)
	emitWorkerUint32(e, 1<<shape.ordinal)
	boundAt := e.JnzRel32()
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, boundAt, len(e.Buf))
	e.AddRdiImm32(linuxX64MemoryTypedDirectoryEntriesOffset +
		int32(shape.ordinal)*linuxX64MemoryTypedDirectoryEntryBytes)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(domainOpenLocalOwnerEntry)
	emitDomainValidateTypedOwnerEntry(e, shape, true, domainOpenLocalRoot)

	// Resolve the exact Runtime owner row named by the Request owner. The
	// Request's parent pair remains the process pair; this separate row proves
	// which ACTIVE runtime subsystem owns the request.
	e.MovRaxFromRbpDisp(domainOpenLocalOwnerRow)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(24)
	e.TestRaxRax()
	handleAt := e.JnzRel32()
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, handleAt, len(e.Buf))
	e.CmpRaxImm32(int32(shape.descriptor.RowCount))
	handleBoundAt := emitDomainJbeRel32(e)
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, handleBoundAt, len(e.Buf))
	e.Emit(0x48, 0x83, 0xe8, 0x01)
	e.MovRcxRax()
	e.MovRaxFromRbpDisp(domainOpenLocalOwnerEntry)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryTypedEntryRowBytesOffset)
	e.Emit(0x48, 0x0f, 0xaf, 0xc1)
	e.MovRdxFromRdiDisp(linuxX64MemoryTypedEntryArenaBaseOffset)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(domainOpenLocalOwnerEntry)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(4)
	e.Emit(0x48, 0x39, 0xc8) // cmp rax, rcx
	ordinalAt := e.JzRel32()
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, ordinalAt, len(e.Buf))
	e.MovRaxFromRdiDisp(8)
	emitDomainMovRdxFromRbp(e, domainOpenLocalOwnerRow)
	e.Emit(0x48, 0x8b, 0x52, 0x20) // mov rdx, [rdx+32]
	e.Emit(0x48, 0x39, 0xd0)
	generationAt := e.JzRel32()
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
	e.MovEaxFromRdiDisp(0)
	e.CmpEaxImm32(2)
	activeAt := e.JzRel32()
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
	validDigestJumps := make([]int, 0, 5)
	for handle := uint64(1); handle <= 5; handle++ {
		expectedDigest, ok := runtimeabi.MemoryRuntimeOwnerContractDigestV2(handle)
		if !ok {
			panic("memory runtime owner contract digest is unavailable")
		}
		e.MovRaxFromRbpDisp(domainOpenLocalOwnerRow)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(24)
		e.CmpRaxImm32(int32(handle))
		nextAt := e.JnzRel32()
		e.MovRaxFromRbpDisp(domainOpenLocalOwnerEntry)
		e.MovRdiRax()
		for word := 0; word < 4; word++ {
			e.MovRaxFromRdiDisp(32 + int32(word*8))
			emitDomainMovRdxImm64(e, binary.LittleEndian.Uint64(
				expectedDigest[word*8:(word+1)*8],
			))
			e.Emit(0x48, 0x39, 0xd0)
			digestAt := e.JzRel32()
			emitDomainLockedReturn(e, domainOpenLocalRoot, true,
				runtimeabi.MemoryRuntimeV2StatusStaleHandle)
			patchMemoryRuntimeJump(e, digestAt, len(e.Buf))
		}
		validDigestJumps = append(validDigestJumps, e.JmpRel32())
		patchMemoryRuntimeJump(e, nextAt, len(e.Buf))
	}
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	digestValidAt := len(e.Buf)
	for _, jump := range validDigestJumps {
		patchMemoryRuntimeJump(e, jump, digestValidAt)
	}
	e.MovRaxFromRbpDisp(domainOpenLocalOwnerEntry)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(16)
	e.MovMem64RbpDispRax(domainOpenLocalDomainHandle)
	e.MovRaxFromRdiDisp(24)
	e.MovMem64RbpDispRax(domainOpenLocalAuthorityHandle)
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle: domainOpenLocalDomainHandle, authority: domainOpenLocalAuthorityHandle,
		root: domainOpenLocalRoot, arena: domainOpenLocalArena,
		authorityArena: domainOpenLocalAuthorityArena,
		slot:           domainOpenLocalSlot, authoritySlot: domainOpenLocalAuthoritySlot,
		ordinal: domainOpenLocalOrdinal, page: domainOpenLocalPage,
		openAPI: true,
	})
	e.MovRaxFromRbpDisp(domainOpenLocalSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainKindOwnerOffset)
	emitDomainMovRdxImm64(e, uint64(runtimeabi.MemoryDomainOwnerRuntimeV2)<<32|
		uint64(runtimeabi.MemoryDomainExternalV2))
	e.Emit(0x48, 0x39, 0xd0)
	kindAt := e.JzRel32()
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
	patchMemoryRuntimeJump(e, kindAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainOwnerHandleOffset)
	emitDomainMovRdxFromRbp(e, domainOpenLocalOwnerRow)
	e.Emit(0x48, 0x8b, 0x52, 0x18) // mov rdx, [rdx+24]
	e.Emit(0x48, 0x39, 0xd0)
	ownerHandleAt := e.JzRel32()
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
	patchMemoryRuntimeJump(e, ownerHandleAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainOwnerGenerationOffset)
	emitDomainMovRdxFromRbp(e, domainOpenLocalOwnerRow)
	e.Emit(0x48, 0x8b, 0x52, 0x20) // mov rdx, [rdx+32]
	e.Emit(0x48, 0x39, 0xd0)
	ownerGenerationAt := e.JzRel32()
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
	patchMemoryRuntimeJump(e, ownerGenerationAt, len(e.Buf))
}

func emitDomainRequireProcessParent(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(domainOpenLocalParentDomain)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0)
	domainAt := e.JzRel32()
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
	patchMemoryRuntimeJump(e, domainAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainOpenLocalParentAuthority)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	e.Emit(0x48, 0x39, 0xd0)
	authorityAt := e.JzRel32()
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
	patchMemoryRuntimeJump(e, authorityAt, len(e.Buf))
}

func emitDomainPreflightOpenCounts(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(domainOpenLocalParentSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainOperationPinsOffset)
	e.TestRaxRax()
	lockClearAt := e.JgeRel32()
	emitDomainLockedReturn(e, domainOpenLocalRoot, true, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, lockClearAt, len(e.Buf))
	emitDomainMovRdxImm64(e, math.MaxInt64)
	e.Emit(0x48, 0x39, 0xd0)
	pinsAt := emitWorkerJbRel32(e)
	emitDomainLockedReturn(e, domainOpenLocalRoot, true, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, pinsAt, len(e.Buf))
	for _, check := range []struct {
		baseLocal int32
		offset    int32
	}{
		{domainOpenLocalParentSlot, linuxX64MemoryDomainChildCountOffset},
		{domainOpenLocalRoot, linuxX64MemoryRootNonprocessCountOffset},
	} {
		e.MovRaxFromRbpDisp(check.baseLocal)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(check.offset)
		emitDomainMovRdxImm64(e, math.MaxUint64)
		e.Emit(0x48, 0x39, 0xd0)
		availableAt := e.JnzRel32()
		emitDomainLockedReturn(e, domainOpenLocalRoot, true,
			runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
		patchMemoryRuntimeJump(e, availableAt, len(e.Buf))
	}
	e.MovRaxFromRbpDisp(domainOpenLocalArena)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainHeaderIssueSequenceOffset)
	emitDomainMovRdxImm64(e, math.MaxUint64)
	e.Emit(0x48, 0x39, 0xd0)
	sequenceAt := e.JnzRel32()
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, sequenceAt, len(e.Buf))
}

func emitDomainAcquireDirectoryOperation(e *x64.Emitter, rootLocal int32, openAPI bool) {
	emitDomainLoadRootToRdi(e, rootLocal)
	e.AddRdiImm32(linuxX64MemoryRootTypedOwnerDirectoryOffset +
		linuxX64MemoryTypedDirectoryControlOffset)
	retryAt := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	e.MovRdxRax()
	e.Emit(0x48, 0xc1, 0xea, 0x20)
	e.CmpEdxImm32(1)
	generationAt := e.JzRel32()
	emitDomainDirectoryAcquireFailure(
		e, rootLocal, openAPI, runtimeabi.MemoryRuntimeV2StatusStaleHandle,
	)
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
	e.Emit(0xa9, 0x00, 0xfc, 0xff, 0xff) // test eax, reserved bits 10..31
	reservedAt := e.JzRel32()
	emitDomainDirectoryAcquireFailure(
		e, rootLocal, openAPI, runtimeabi.MemoryRuntimeV2StatusStaleHandle,
	)
	patchMemoryRuntimeJump(e, reservedAt, len(e.Buf))
	e.MovEdxEax()
	e.Emit(0x48, 0x81, 0xe2, 0x03, 0, 0, 0)
	e.CmpEdxImm32(1)
	activeAt := e.JzRel32()
	emitDomainDirectoryAcquireFailure(
		e, rootLocal, openAPI, runtimeabi.MemoryRuntimeV2StatusShutDown,
	)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
	e.MovEdxEax()
	e.MovRdxRax()
	e.Emit(0x48, 0xc1, 0xea, 0x02)
	e.Emit(0x81, 0xe2, 0xff, 0, 0, 0)
	e.CmpEdxImm32(255)
	capacityAt := e.JnzRel32()
	emitDomainDirectoryAcquireFailure(
		e, rootLocal, openAPI, runtimeabi.MemoryRuntimeV2StatusBusy,
	)
	patchMemoryRuntimeJump(e, capacityAt, len(e.Buf))
	e.MovR8Rax()
	e.AddR8Imm32(4)
	e.LockCmpxchgMem64RdiPtrR8()
	acquiredAt := e.JzRel32()
	e.Emit(0xf3, 0x90)
	retryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryJumpAt, retryAt)
	patchMemoryRuntimeJump(e, acquiredAt, len(e.Buf))
}

func emitDomainReleaseDirectoryOperation(e *x64.Emitter, rootLocal int32, openAPI bool) {
	_ = openAPI
	emitDomainLoadRootToRdi(e, rootLocal)
	e.AddRdiImm32(linuxX64MemoryRootTypedOwnerDirectoryOffset +
		linuxX64MemoryTypedDirectoryControlOffset)
	retryAt := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	e.MovR8Rax()
	e.AddR8Imm32(-4)
	e.LockCmpxchgMem64RdiPtrR8()
	releasedAt := e.JzRel32()
	e.Emit(0xf3, 0x90)
	retryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryJumpAt, retryAt)
	patchMemoryRuntimeJump(e, releasedAt, len(e.Buf))
}

func emitDomainSelectOpenSlot(e *x64.Emitter) {
	loopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(domainOpenLocalArena)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderFreeHeadOffset)
	e.TestEaxEax()
	virginAt := e.JzRel32()
	e.MovEdxEax()
	e.SubEaxImm32(1)
	e.MovMem64RbpDispRax(domainOpenLocalOrdinal)
	e.MovRcxRax()
	e.ShlRaxImm8(linuxX64MemoryDomainSlotShift)
	e.AddRaxImm32(linuxX64MemoryDomainHeaderBytes)
	emitDomainMovRdxFromRbp(e, domainOpenLocalArena)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(domainOpenLocalSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainOwnerHandleOffset)
	e.MovRdxRax()
	e.Emit(0x48, 0xc1, 0xea, 0x20)
	e.Emit(0x48, 0x85, 0xd2) // test rdx, rdx
	nextShapeAt := e.JzRel32()
	emitDomainDirectoryFailureReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, nextShapeAt, len(e.Buf))
	e.CmpRaxImm32(linuxX64MemoryDomainSlotCount)
	nextBoundAt := emitDomainJbeRel32(e)
	emitDomainDirectoryFailureReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, nextBoundAt, len(e.Buf))
	e.MovRdxRax()
	e.MovRaxFromRbpDisp(domainOpenLocalArena)
	e.MovRdiRax()
	e.MovEaxEdx()
	e.MovMem32RdiDispEax(linuxX64MemoryDomainHeaderFreeHeadOffset)
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderFreeCountOffset)
	e.TestEaxEax()
	freeCountAt := e.JnzRel32()
	emitDomainDirectoryFailureReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, freeCountAt, len(e.Buf))
	e.SubEaxImm32(1)
	e.MovMem32RdiDispEax(linuxX64MemoryDomainHeaderFreeCountOffset)
	emitDomainPrepareAuthoritySlot(e)
	e.MovRaxFromRbpDisp(domainOpenLocalSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainControlOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryDomainStateClosed))
	domainClosedAt := e.JzRel32()
	emitDomainDirectoryFailureReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, domainClosedAt, len(e.Buf))
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.MovMem64RbpDispRax(domainOpenLocalDomainGeneration)
	e.MovRdxRax()
	e.MovRaxFromRbpDisp(domainOpenLocalAuthoritySlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryAuthorityControlOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryAuthorityStateRevoked))
	authorityRevokedAt := e.JzRel32()
	emitDomainDirectoryFailureReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, authorityRevokedAt, len(e.Buf))
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.MovMem64RbpDispRax(domainOpenLocalAuthorityGeneration)
	emitDomainMovRdxImm64(e, math.MaxUint32)
	e.Emit(0x48, 0x39, 0xd0)
	authorityRetireAt := e.JzRel32()
	e.MovRaxFromRbpDisp(domainOpenLocalDomainGeneration)
	e.Emit(0x48, 0x39, 0xd0)
	domainRetireAt := e.JzRel32()
	emitDomainIncrementOpenGenerations(e)
	reuseReadyAt := e.JmpRel32()
	retireAt := len(e.Buf)
	patchMemoryRuntimeJump(e, authorityRetireAt, retireAt)
	patchMemoryRuntimeJump(e, domainRetireAt, retireAt)
	emitDomainRetireSelectedSlot(e)
	backAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, backAt, loopAt)

	patchMemoryRuntimeJump(e, virginAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainOpenLocalArena)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderVirginCursorOffset)
	e.CmpEaxImm32(linuxX64MemoryDomainSlotCount)
	capacityAt := emitWorkerJbRel32(e)
	emitDomainDirectoryFailureReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, capacityAt, len(e.Buf))
	e.MovMem64RbpDispRax(domainOpenLocalOrdinal)
	e.AddEaxImm32(1)
	e.MovMem32RdiDispEax(linuxX64MemoryDomainHeaderVirginCursorOffset)
	e.MovRaxFromRbpDisp(domainOpenLocalOrdinal)
	e.ShlRaxImm8(linuxX64MemoryDomainSlotShift)
	e.AddRaxImm32(linuxX64MemoryDomainHeaderBytes)
	emitDomainMovRdxFromRbp(e, domainOpenLocalArena)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(domainOpenLocalSlot)
	emitDomainPrepareAuthoritySlot(e)
	e.MovEaxImm32(1)
	e.MovMem64RbpDispRax(domainOpenLocalDomainGeneration)
	e.MovMem64RbpDispRax(domainOpenLocalAuthorityGeneration)
	patchMemoryRuntimeJump(e, reuseReadyAt, len(e.Buf))
	emitDomainPrepareOpenHandles(e)
}

func emitDomainPrepareAuthoritySlot(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(domainOpenLocalOrdinal)
	e.ShlRaxImm8(linuxX64MemoryAuthoritySlotShift)
	emitDomainMovRdxFromRbp(e, domainOpenLocalAuthorityArena)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(domainOpenLocalAuthoritySlot)
}

func emitDomainIncrementOpenGenerations(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(domainOpenLocalDomainGeneration)
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(domainOpenLocalDomainGeneration)
	e.MovRaxFromRbpDisp(domainOpenLocalAuthorityGeneration)
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(domainOpenLocalAuthorityGeneration)
}

func emitDomainRetireSelectedSlot(e *x64.Emitter) {
	for _, row := range []struct {
		local  int32
		offset int32
		state  uint32
	}{
		{domainOpenLocalSlot, linuxX64MemoryDomainControlOffset, linuxX64MemoryDomainStateRetired},
		{domainOpenLocalAuthoritySlot, linuxX64MemoryAuthorityControlOffset, linuxX64MemoryAuthorityStateRetired},
	} {
		e.MovRaxFromRbpDisp(row.local)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(row.offset)
		e.Emit(0x48, 0x25, 0, 0, 0, 0xff)
		e.Emit(0x48, 0x83, 0xc8, byte(row.state))
		e.MovMem64RdiDispRax(row.offset)
	}
	e.MovRaxFromRbpDisp(domainOpenLocalArena)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderRetiredCountOffset)
	e.AddEaxImm32(1)
	e.MovMem32RdiDispEax(linuxX64MemoryDomainHeaderRetiredCountOffset)
}

func emitDomainPrepareOpenHandles(e *x64.Emitter) {
	for _, row := range []struct {
		generation int32
		handle     int32
	}{
		{domainOpenLocalDomainGeneration, domainOpenLocalDomainHandle},
		{domainOpenLocalAuthorityGeneration, domainOpenLocalAuthorityHandle},
	} {
		e.MovRaxFromRbpDisp(row.generation)
		e.ShlRaxImm8(32)
		emitDomainMovRdxFromRbp(e, domainOpenLocalOrdinal)
		e.AddRdxImm32(1)
		e.Emit(0x48, 0x09, 0xd0)
		e.MovMem64RbpDispRax(row.handle)
	}
	e.MovRaxFromRbpDisp(domainOpenLocalOrdinal)
	e.Emit(0x48, 0xc1, 0xe8, byte(linuxX64MemoryDomainSlotPageShift))
	e.MovMem64RbpDispRax(domainOpenLocalPage)
}

func emitDomainDirectoryFailureReturn(e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode) {
	emitDomainReleaseDirectoryOperation(e, domainOpenLocalRoot, true)
	emitDomainLockedReturn(e, domainOpenLocalRoot, true, status)
}

func emitDomainCommitOpen(e *x64.Emitter) {
	// Publish complete domain and authority identities while both remain private.
	e.MovRaxFromRbpDisp(domainOpenLocalSlot)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(domainOpenLocalDomainGeneration)
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x83, 0xc8, byte(linuxX64MemoryDomainStateOpening))
	e.MovMem64RdiDispRax(linuxX64MemoryDomainControlOffset)
	for _, field := range []struct {
		offset int32
		local  int32
	}{
		{linuxX64MemoryDomainHandleOffset, domainOpenLocalDomainHandle},
		{linuxX64MemoryDomainParentOffset, domainOpenLocalParentDomain},
		{linuxX64MemoryDomainParentAuthorityOffset, domainOpenLocalParentAuthority},
		{linuxX64MemoryDomainOwnerHandleOffset, domainOpenLocalOwnerHandle},
		{linuxX64MemoryDomainOwnerGenerationOffset, domainOpenLocalOwnerGeneration},
		{linuxX64MemoryDomainBudgetOffset, domainOpenLocalBudget},
	} {
		e.MovRaxFromRbpDisp(field.local)
		e.MovMem64RdiDispRax(field.offset)
	}
	e.MovRaxFromRbpDisp(domainOpenLocalOwnerKind)
	e.ShlRaxImm8(32)
	emitDomainMovRdxFromRbp(e, domainOpenLocalKind)
	e.Emit(0x48, 0x09, 0xd0)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainKindOwnerOffset)
	e.XorEaxEax()
	for _, offset := range []int32{
		linuxX64MemoryDomainOperationPinsOffset,
		linuxX64MemoryDomainLiveBlocksOffset,
		linuxX64MemoryDomainLiveBytesOffset,
		linuxX64MemoryDomainRemotePendingOffset,
		linuxX64MemoryDomainChildCountOffset,
		linuxX64MemoryDomainRequestedBytesOffset,
		linuxX64MemoryDomainUsableBytesOffset,
		linuxX64MemoryDomainPeakLiveBytesOffset,
	} {
		e.MovMem64RdiDispRax(offset)
	}

	e.MovRaxFromRbpDisp(domainOpenLocalAuthoritySlot)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(domainOpenLocalAuthorityGeneration)
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x83, 0xc8, byte(linuxX64MemoryAuthorityStateIssuing))
	e.MovMem64RdiDispRax(linuxX64MemoryAuthorityControlOffset)
	e.MovRaxFromRbpDisp(domainOpenLocalDomainHandle)
	e.MovMem64RdiDispRax(linuxX64MemoryAuthorityDomainOffset)
	e.MovRaxImm64(uint64(2)<<32 | 2)
	e.MovMem64RdiDispRax(linuxX64MemoryAuthorityProviderABIOffset)
	e.MovRaxFromRbpDisp(domainOpenLocalArena)
	e.MovRdxRax()
	e.MovRdiRdx()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainHeaderIssueSequenceOffset)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainHeaderIssueSequenceOffset)
	e.MovRdxRax()
	e.MovRaxFromRbpDisp(domainOpenLocalAuthoritySlot)
	e.MovRdiRax()
	e.MovMem64RdiDispRdx(linuxX64MemoryAuthorityIssuerEpochOffset)
	emitMemoryRuntimeDigestAtRdi(e, runtimeabi.MemoryRuntimeV2FullProviderDigest(),
		linuxX64MemoryAuthorityProviderDigestOffset)
	emitDomainPublishState(e, domainOpenLocalAuthoritySlot, linuxX64MemoryAuthorityStateActive)

	// The registry lock linearizes parent admission and the two checked counts.
	e.MovRaxFromRbpDisp(domainOpenLocalParentSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainOperationPinsOffset)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainOperationPinsOffset)
	emitDomainAddQwordAtRdi(e, linuxX64MemoryDomainChildCountOffset, 1)
	emitDomainLoadRootToRdi(e, domainOpenLocalRoot)
	emitDomainAddQwordAtRdi(e, linuxX64MemoryRootNonprocessCountOffset, 1)
	e.MovRaxFromRbpDisp(domainOpenLocalArena)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderLiveCountOffset)
	e.AddEaxImm32(1)
	e.MovMem32RdiDispEax(linuxX64MemoryDomainHeaderLiveCountOffset)
	emitDomainPublishState(e, domainOpenLocalSlot, linuxX64MemoryDomainStateOpen)
	e.MovRaxFromRbpDisp(domainOpenLocalParentSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainOperationPinsOffset)
	e.Emit(0x48, 0x83, 0xe8, 0x01) // sub rax, 1
	e.MovMem64RdiDispRax(linuxX64MemoryDomainOperationPinsOffset)
}

func emitMemoryRuntimeDomainCloseV2(ctx memoryRuntimeDropEmitter) int {
	e := ctx.e
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(domainCloseFrameBytes)
	e.MovMem64RbpDispRdi(domainCloseLocalHandle)
	e.MovMem64RbpDispRsi(domainCloseLocalAuthority)
	e.MovMem64RbpDispRdx(domainCloseLocalOwnerKind)
	e.MovMem64RbpDispRcx(domainCloseLocalOwnerHandle)
	e.MovMem64RbpDispR8(domainCloseLocalOwnerGeneration)
	rootRelocAt := emitLinuxX64MemoryRootAddress(e)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(domainCloseLocalRoot)
	emitDomainRequireActiveLifecycle(e, domainCloseLocalRoot, false, false)
	for _, local := range []int32{domainCloseLocalHandle, domainCloseLocalAuthority,
		domainCloseLocalOwnerKind, domainCloseLocalOwnerHandle,
		domainCloseLocalOwnerGeneration} {
		e.MovRaxFromRbpDisp(local)
		e.TestRaxRax()
		nonzeroAt := e.JnzRel32()
		emitDomainReturn(e, false, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
		patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	}
	e.MovRaxFromRbpDisp(domainCloseLocalHandle)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0)
	notRootAt := e.JnzRel32()
	emitDomainReturn(e, false, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, notRootAt, len(e.Buf))
	emitWorkerAcquireRegistryLock(e, domainCloseLocalRoot)
	emitDomainRequireActiveLifecycle(e, domainCloseLocalRoot, true, false)
	emitDomainLoadArenas(e, domainCloseLocalRoot, domainCloseLocalArena,
		domainCloseLocalAuthorityArena, false)
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle: domainCloseLocalHandle, authority: domainCloseLocalAuthority,
		root: domainCloseLocalRoot, arena: domainCloseLocalArena,
		authorityArena: domainCloseLocalAuthorityArena,
		slot:           domainCloseLocalSlot, authoritySlot: domainCloseLocalAuthoritySlot,
		ordinal: domainCloseLocalOrdinal, page: domainCloseLocalPage,
		allowClosing: true,
	})
	emitDomainValidateCloseSlotOwner(ctx)
	emitDomainAcquireDirectoryOperation(e, domainCloseLocalRoot, false)
	emitDomainRequireActiveLifecycleWithDirectoryOperation(
		e, domainCloseLocalRoot, true, false,
	)
	emitDomainValidateTypedOwner(e, false, domainCloseLocalOwnerKind,
		domainCloseLocalOwnerHandle, domainCloseLocalOwnerGeneration, 0,
		domainCloseLocalOwnerEntry, domainCloseLocalOwnerRow,
		domainCloseLocalRoot)
	emitDomainPrepareClose(ctx)
	emitDomainCommitClose(ctx)
	emitDomainReleaseDirectoryOperation(e, domainCloseLocalRoot, false)
	emitDomainLockedReturn(e, domainCloseLocalRoot, false, runtimeabi.MemoryRuntimeV2StatusOK)
	return rootRelocAt
}

func emitDomainValidateCloseSlotOwner(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(domainCloseLocalSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainKindOwnerOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	emitDomainMovRdxFromRbp(e, domainCloseLocalOwnerKind)
	e.Emit(0x48, 0x39, 0xd0)
	kindAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2007")
	patchMemoryRuntimeJump(e, kindAt, len(e.Buf))
	for _, check := range []struct {
		offset int32
		local  int32
	}{
		{linuxX64MemoryDomainOwnerHandleOffset, domainCloseLocalOwnerHandle},
		{linuxX64MemoryDomainOwnerGenerationOffset, domainCloseLocalOwnerGeneration},
	} {
		e.MovRaxFromRdiDisp(check.offset)
		emitDomainMovRdxFromRbp(e, check.local)
		e.Emit(0x48, 0x39, 0xd0)
		matchedAt := e.JzRel32()
		emitDropFatal(ctx, "MEMRT2007")
		patchMemoryRuntimeJump(e, matchedAt, len(e.Buf))
	}
}

func emitDomainPrepareClose(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(domainCloseLocalSlot)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainControlOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryDomainStateClosing))
	alreadyClosingAt := e.JzRel32()
	emitDomainPublishState(e, domainCloseLocalSlot, linuxX64MemoryDomainStateClosing)
	patchMemoryRuntimeJump(e, alreadyClosingAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainCloseLocalSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainOperationPinsOffset)
	e.TestRaxRax()
	noPinsAt := e.JzRel32()
	emitDomainCloseDirectoryReturn(e, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, noPinsAt, len(e.Buf))
	for _, offset := range []int32{
		linuxX64MemoryDomainLiveBlocksOffset,
		linuxX64MemoryDomainLiveBytesOffset,
		linuxX64MemoryDomainRemotePendingOffset,
		linuxX64MemoryDomainChildCountOffset,
		linuxX64MemoryDomainRequestedBytesOffset,
		linuxX64MemoryDomainUsableBytesOffset,
	} {
		e.MovRaxFromRbpDisp(domainCloseLocalSlot)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(offset)
		e.TestRaxRax()
		emptyAt := e.JzRel32()
		emitDomainCloseDirectoryReturn(e, runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty)
		patchMemoryRuntimeJump(e, emptyAt, len(e.Buf))
	}
	e.MovRaxFromRbpDisp(domainCloseLocalSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainParentOffset)
	e.MovMem64RbpDispRax(domainCloseLocalParent)
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainParentAuthorityOffset)
	e.MovMem64RbpDispRax(domainCloseLocalParentAuthority)
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle: domainCloseLocalParent, authority: domainCloseLocalParentAuthority,
		root: domainCloseLocalRoot, arena: domainCloseLocalArena,
		authorityArena: domainCloseLocalAuthorityArena,
		slot:           domainCloseLocalParentSlot,
		authoritySlot:  domainCloseLocalParentAuthoritySlot,
		ordinal:        domainCloseLocalParentOrdinal, page: domainCloseLocalParentPage,
		allowClosing: true, releaseDirectory: true,
	})
	e.MovRaxFromRbpDisp(domainCloseLocalParentSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainChildCountOffset)
	e.TestRaxRax()
	parentCountAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, parentCountAt, len(e.Buf))
	emitDomainLoadRootToRdi(e, domainCloseLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootNonprocessCountOffset)
	e.TestRaxRax()
	rootCountAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, rootCountAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainCloseLocalArena)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderLiveCountOffset)
	e.TestEaxEax()
	liveCountAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, liveCountAt, len(e.Buf))
}

func emitDomainCommitClose(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	emitDomainPublishState(e, domainCloseLocalAuthoritySlot,
		linuxX64MemoryAuthorityStateRevoking)
	emitDomainPublishState(e, domainCloseLocalAuthoritySlot,
		linuxX64MemoryAuthorityStateRevoked)
	emitDomainPublishState(e, domainCloseLocalSlot, linuxX64MemoryDomainStateClosed)
	e.MovRaxFromRbpDisp(domainCloseLocalParentSlot)
	e.MovRdiRax()
	emitDomainAddQwordAtRdi(e, linuxX64MemoryDomainChildCountOffset, -1)
	emitDomainLoadRootToRdi(e, domainCloseLocalRoot)
	emitDomainAddQwordAtRdi(e, linuxX64MemoryRootNonprocessCountOffset, -1)
	e.MovRaxFromRbpDisp(domainCloseLocalArena)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderLiveCountOffset)
	e.SubEaxImm32(1)
	e.MovMem32RdiDispEax(linuxX64MemoryDomainHeaderLiveCountOffset)

	// A maximum generation can never be reissued; retire both same-ordinal rows.
	e.MovRaxFromRbpDisp(domainCloseLocalSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	emitDomainMovRdxImm64(e, math.MaxUint32)
	e.Emit(0x48, 0x39, 0xd0)
	retireAt := e.JzRel32()
	e.MovRaxFromRbpDisp(domainCloseLocalAuthoritySlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryAuthorityControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.Emit(0x48, 0x39, 0xd0)
	authorityRetireAt := e.JzRel32()
	emitDomainPushFreeSlot(e)
	doneAt := e.JmpRel32()
	retireTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, retireAt, retireTarget)
	patchMemoryRuntimeJump(e, authorityRetireAt, retireTarget)
	emitDomainPublishState(e, domainCloseLocalSlot, linuxX64MemoryDomainStateRetired)
	emitDomainPublishState(e, domainCloseLocalAuthoritySlot,
		linuxX64MemoryAuthorityStateRetired)
	e.MovRaxFromRbpDisp(domainCloseLocalArena)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderRetiredCountOffset)
	e.AddEaxImm32(1)
	e.MovMem32RdiDispEax(linuxX64MemoryDomainHeaderRetiredCountOffset)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

func emitDomainPushFreeSlot(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(domainCloseLocalArena)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderFreeHeadOffset)
	e.MovRdxRax()
	e.MovRaxFromRbpDisp(domainCloseLocalSlot)
	e.MovRdiRax()
	e.MovMem64RdiDispRdx(linuxX64MemoryDomainOwnerHandleOffset)
	e.MovRaxFromRbpDisp(domainCloseLocalArena)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(domainCloseLocalOrdinal)
	e.AddRaxImm32(1)
	e.MovMem32RdiDispEax(linuxX64MemoryDomainHeaderFreeHeadOffset)
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderFreeCountOffset)
	e.AddEaxImm32(1)
	e.MovMem32RdiDispEax(linuxX64MemoryDomainHeaderFreeCountOffset)
}

func emitDomainCloseDirectoryReturn(e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode) {
	emitDomainReleaseDirectoryOperation(e, domainCloseLocalRoot, false)
	emitDomainLockedReturn(e, domainCloseLocalRoot, false, status)
}

func emitDomainResolveOpenHandle(e *x64.Emitter, locals domainHandleLocals) {
	for _, local := range []int32{locals.handle, locals.authority} {
		e.MovRaxFromRbpDisp(local)
		e.TestRaxRax()
		nonzeroAt := e.JnzRel32()
		emitDomainHandleLockedReturn(e, locals, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
		patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	}
	e.MovRaxFromRbpDisp(locals.handle)
	e.MovEdxEax()
	e.MovRaxFromRbpDisp(locals.authority)
	e.MovEcxEax()
	e.Emit(0x39, 0xca)
	indexAt := e.JzRel32()
	emitDomainHandleLockedReturn(e, locals, runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
	patchMemoryRuntimeJump(e, indexAt, len(e.Buf))
	e.TestEdxEdx()
	nonzeroIndexAt := e.JnzRel32()
	emitDomainHandleLockedReturn(e, locals, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, nonzeroIndexAt, len(e.Buf))
	e.MovEaxEdx()
	e.SubEaxImm32(1)
	e.CmpEaxImm32(linuxX64MemoryDomainSlotCount - 1)
	boundedAt := emitDomainJbeRel32(e)
	emitDomainHandleLockedReturn(e, locals, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, boundedAt, len(e.Buf))
	e.MovMem64RbpDispRax(locals.ordinal)
	e.Emit(0x48, 0xc1, 0xe8, byte(linuxX64MemoryDomainSlotPageShift))
	e.MovMem64RbpDispRax(locals.page)
	e.MovRaxFromRbpDisp(locals.ordinal)
	e.TestRaxRax()
	nonprocessAt := e.JnzRel32()
	emitDomainResolveProcessBinding(e, locals)
	recordsReadyAt := e.JmpRel32()

	patchMemoryRuntimeJump(e, nonprocessAt, len(e.Buf))
	e.MovRaxFromRbpDisp(locals.arena)
	e.TestRaxRax()
	arenaAt := e.JnzRel32()
	emitDomainHandleLockedReturn(e, locals, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, arenaAt, len(e.Buf))
	e.MovRaxFromRbpDisp(locals.authorityArena)
	e.TestRaxRax()
	authorityArenaAt := e.JnzRel32()
	emitDomainHandleLockedReturn(e, locals, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, authorityArenaAt, len(e.Buf))
	e.MovRaxFromRbpDisp(locals.ordinal)
	e.ShlRaxImm8(linuxX64MemoryDomainSlotShift)
	e.AddRaxImm32(linuxX64MemoryDomainHeaderBytes)
	emitDomainMovRdxFromRbp(e, locals.arena)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(locals.slot)
	e.MovRaxFromRbpDisp(locals.ordinal)
	e.ShlRaxImm8(linuxX64MemoryAuthoritySlotShift)
	emitDomainMovRdxFromRbp(e, locals.authorityArena)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(locals.authoritySlot)
	patchMemoryRuntimeJump(e, recordsReadyAt, len(e.Buf))

	e.MovRaxFromRbpDisp(locals.slot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainHandleOffset)
	emitDomainMovRdxFromRbp(e, locals.handle)
	e.Emit(0x48, 0x39, 0xd0)
	handleAt := e.JzRel32()
	emitDomainHandleLockedReturn(e, locals, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, handleAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainControlOffset)
	e.MovRdxRax()
	e.Emit(0x48, 0xc1, 0xea, 0x20)
	e.MovRaxFromRbpDisp(locals.handle)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.Emit(0x48, 0x39, 0xd0)
	domainGenerationAt := e.JzRel32()
	emitDomainHandleLockedReturn(e, locals, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, domainGenerationAt, len(e.Buf))

	e.MovRaxFromRbpDisp(locals.authoritySlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryAuthorityControlOffset)
	e.MovRdxRax()
	e.Emit(0x48, 0xc1, 0xea, 0x20)
	e.MovRaxFromRbpDisp(locals.authority)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.Emit(0x48, 0x39, 0xd0)
	authorityGenerationAt := e.JzRel32()
	emitDomainHandleLockedReturn(e, locals, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, authorityGenerationAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryAuthorityDomainOffset)
	emitDomainMovRdxFromRbp(e, locals.handle)
	e.Emit(0x48, 0x39, 0xd0)
	authorityDomainAt := e.JzRel32()
	emitDomainHandleLockedReturn(e, locals, runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
	patchMemoryRuntimeJump(e, authorityDomainAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryAuthorityProviderABIOffset)
	emitDomainMovRdxImm64(e, uint64(2)<<32|2)
	e.Emit(0x48, 0x39, 0xd0)
	providerAt := e.JzRel32()
	emitDomainHandleLockedReturn(e, locals, runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
	patchMemoryRuntimeJump(e, providerAt, len(e.Buf))
	providerDigest := runtimeabi.MemoryRuntimeV2FullProviderDigest()
	for word := 0; word < 4; word++ {
		e.MovRaxFromRdiDisp(linuxX64MemoryAuthorityProviderDigestOffset + int32(word*8))
		emitDomainMovRdxImm64(e, binary.LittleEndian.Uint64(providerDigest[word*8:]))
		e.Emit(0x48, 0x39, 0xd0)
		digestAt := e.JzRel32()
		emitDomainHandleLockedReturn(e, locals, runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
		patchMemoryRuntimeJump(e, digestAt, len(e.Buf))
	}
	e.MovRaxFromRdiDisp(linuxX64MemoryAuthorityControlOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryAuthorityStateActive))
	authorityActiveAt := e.JzRel32()
	emitDomainHandleLockedReturn(e, locals, runtimeabi.MemoryRuntimeV2StatusDomainClosed)
	patchMemoryRuntimeJump(e, authorityActiveAt, len(e.Buf))

	e.MovRaxFromRbpDisp(locals.slot)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainControlOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryDomainStateOpen))
	openAt := e.JzRel32()
	if locals.allowClosing {
		e.CmpEaxImm32(int32(linuxX64MemoryDomainStateClosing))
		closingAt := e.JzRel32()
		e.CmpEaxImm32(int32(linuxX64MemoryDomainStateClosed))
		closedAt := e.JzRel32()
		emitDomainHandleLockedReturn(e, locals, runtimeabi.MemoryRuntimeV2StatusBusy)
		closedTarget := len(e.Buf)
		patchMemoryRuntimeJump(e, closedAt, closedTarget)
		emitDomainHandleLockedReturn(e, locals, runtimeabi.MemoryRuntimeV2StatusDomainClosed)
		readyAt := len(e.Buf)
		patchMemoryRuntimeJump(e, openAt, readyAt)
		patchMemoryRuntimeJump(e, closingAt, readyAt)
	} else {
		e.CmpEaxImm32(int32(linuxX64MemoryDomainStateClosed))
		closedAt := e.JzRel32()
		emitDomainHandleLockedReturn(e, locals, runtimeabi.MemoryRuntimeV2StatusBusy)
		closedTarget := len(e.Buf)
		patchMemoryRuntimeJump(e, closedAt, closedTarget)
		emitDomainHandleLockedReturn(e, locals, runtimeabi.MemoryRuntimeV2StatusDomainClosed)
		patchMemoryRuntimeJump(e, openAt, len(e.Buf))
	}
}

func emitDomainResolveProcessBinding(e *x64.Emitter, locals domainHandleLocals) {
	e.MovRaxFromRbpDisp(locals.handle)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0)
	domainAt := e.JzRel32()
	emitDomainHandleLockedReturn(e, locals, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, domainAt, len(e.Buf))
	e.MovRaxFromRbpDisp(locals.authority)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	e.Emit(0x48, 0x39, 0xd0)
	authorityAt := e.JzRel32()
	emitDomainHandleLockedReturn(e, locals, runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
	patchMemoryRuntimeJump(e, authorityAt, len(e.Buf))
	emitDomainLoadRootToRdi(e, locals.root)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootProcessHandleOffset)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0)
	rootDomainAt := e.JzRel32()
	emitDomainHandleLockedReturn(e, locals, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, rootDomainAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryRootProcessAuthorityOffset)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	e.Emit(0x48, 0x39, 0xd0)
	rootAuthorityAt := e.JzRel32()
	emitDomainHandleLockedReturn(e, locals, runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
	patchMemoryRuntimeJump(e, rootAuthorityAt, len(e.Buf))
	e.MovRaxFromRbpDisp(locals.arena)
	e.TestRaxRax()
	arenaAt := e.JnzRel32()
	emitDomainHandleLockedReturn(e, locals, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, arenaAt, len(e.Buf))
	e.AddRaxImm32(linuxX64MemoryDomainHeaderBytes)
	e.MovMem64RbpDispRax(locals.slot)
	emitDomainLoadRootToRdi(e, locals.root)
	e.AddRdiImm32(linuxX64MemoryRootProcessAuthorityRecordOffset)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(locals.authoritySlot)
}

func emitDomainRequireActiveLifecycle(e *x64.Emitter, rootLocal int32,
	locked, openAPI bool) {
	retryAt := len(e.Buf)
	emitDomainLoadRootToRdi(e, rootLocal)
	e.MovEaxFromRdiDisp(linuxX64MemoryRootStateOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleActive))
	activeAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleUninitialized))
	notUninitializedAt := e.JnzRel32()
	emitDomainStatusReturn(e, rootLocal, locked, openAPI,
		runtimeabi.MemoryRuntimeV2StatusNotInitialized)
	patchMemoryRuntimeJump(e, notUninitializedAt, len(e.Buf))
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleShutDown))
	notShutDownAt := e.JnzRel32()
	if openAPI {
		emitDomainZeroOpenOutputIfSafe(e)
	}
	emitDomainStatusReturn(e, rootLocal, locked, openAPI,
		runtimeabi.MemoryRuntimeV2StatusShutDown)
	patchMemoryRuntimeJump(e, notShutDownAt, len(e.Buf))
	if locked {
		emitDomainStatusReturn(e, rootLocal, true, openAPI,
			runtimeabi.MemoryRuntimeV2StatusBusy)
	} else {
		e.Emit(0xf3, 0x90)
		retryJumpAt := e.JmpRel32()
		patchMemoryRuntimeJump(e, retryJumpAt, retryAt)
	}
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
}

func emitDomainRequireActiveLifecycleWithDirectoryOperation(
	e *x64.Emitter,
	rootLocal int32,
	locked bool,
	openAPI bool,
) {
	emitDomainLoadRootToRdi(e, rootLocal)
	e.MovEaxFromRdiDisp(linuxX64MemoryRootStateOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleActive))
	activeAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleUninitialized))
	notUninitializedAt := e.JnzRel32()
	emitDomainDirectoryStatusReturn(
		e,
		rootLocal,
		locked,
		openAPI,
		runtimeabi.MemoryRuntimeV2StatusNotInitialized,
	)
	patchMemoryRuntimeJump(e, notUninitializedAt, len(e.Buf))
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleShutDown))
	notShutDownAt := e.JnzRel32()
	emitDomainDirectoryStatusReturn(
		e,
		rootLocal,
		locked,
		openAPI,
		runtimeabi.MemoryRuntimeV2StatusShutDown,
	)
	patchMemoryRuntimeJump(e, notShutDownAt, len(e.Buf))
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleShuttingDown))
	notShuttingDownAt := e.JnzRel32()
	emitDomainDirectoryStatusReturn(
		e,
		rootLocal,
		locked,
		openAPI,
		runtimeabi.MemoryRuntimeV2StatusShutDown,
	)
	patchMemoryRuntimeJump(e, notShuttingDownAt, len(e.Buf))
	emitDomainDirectoryStatusReturn(
		e,
		rootLocal,
		locked,
		openAPI,
		runtimeabi.MemoryRuntimeV2StatusBusy,
	)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
}

func emitDomainDirectoryAcquireFailure(
	e *x64.Emitter,
	rootLocal int32,
	openAPI bool,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	if !openAPI {
		emitDomainLockedReturn(e, rootLocal, false, status)
		return
	}
	emitDomainLoadRootToRdi(e, rootLocal)
	e.MovEaxFromRdiDisp(linuxX64MemoryRootStateOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleUninitialized))
	notUninitializedAt := e.JnzRel32()
	emitDomainReturn(e, true, runtimeabi.MemoryRuntimeV2StatusNotInitialized)
	patchMemoryRuntimeJump(e, notUninitializedAt, len(e.Buf))
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleShutDown))
	notShutDownAt := e.JnzRel32()
	emitDomainReturn(e, true, runtimeabi.MemoryRuntimeV2StatusShutDown)
	patchMemoryRuntimeJump(e, notShutDownAt, len(e.Buf))
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleInitializing))
	initializingAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleShuttingDown))
	shuttingDownAt := e.JzRel32()
	emitDomainReturn(e, true, status)
	patchMemoryRuntimeJump(e, shuttingDownAt, len(e.Buf))
	emitDomainReturn(e, true, runtimeabi.MemoryRuntimeV2StatusShutDown)
	patchMemoryRuntimeJump(e, initializingAt, len(e.Buf))
	emitDomainReturn(e, true, runtimeabi.MemoryRuntimeV2StatusBusy)
}

func emitDomainDirectoryStatusReturn(
	e *x64.Emitter,
	rootLocal int32,
	locked bool,
	openAPI bool,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	emitDomainReleaseDirectoryOperation(e, rootLocal, openAPI)
	if locked {
		emitWorkerReleaseRegistryLock(e, rootLocal)
	}
	emitDomainReturn(e, openAPI, status)
}

func emitDomainStatusReturn(e *x64.Emitter, rootLocal int32, locked,
	openAPI bool, status runtimeabi.MemoryRuntimeV2StatusCode) {
	if locked {
		emitWorkerReleaseRegistryLock(e, rootLocal)
	}
	emitDomainReturn(e, openAPI, status)
}

func emitDomainReturn(e *x64.Emitter, _ bool,
	status runtimeabi.MemoryRuntimeV2StatusCode) {
	emitMemoryRuntimeV2Status(e, status)
	e.Leave()
	e.Ret()
}

func emitDomainLockedReturn(e *x64.Emitter, rootLocal int32, openAPI bool,
	status runtimeabi.MemoryRuntimeV2StatusCode) {
	if openAPI {
		emitDomainReleaseDirectoryOperation(e, rootLocal, true)
	}
	emitWorkerReleaseRegistryLock(e, rootLocal)
	emitDomainReturn(e, openAPI, status)
}

func emitDomainHandleLockedReturn(e *x64.Emitter, locals domainHandleLocals,
	status runtimeabi.MemoryRuntimeV2StatusCode) {
	if locals.releaseRemoteLane {
		emitAllocateReleaseRemoteLane(e)
	}
	if locals.releaseDirectory {
		emitDomainReleaseDirectoryOperation(e, locals.root, false)
	}
	emitDomainLockedReturn(e, locals.root, locals.openAPI, status)
}

func emitDomainLockedSuccessOpen(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(domainOpenLocalOutput)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(domainOpenLocalDomainHandle)
	e.MovMem64RdiDispRax(runtimeabi.MemoryDomainBindingV1DomainOffset)
	e.MovRaxFromRbpDisp(domainOpenLocalAuthorityHandle)
	e.MovMem64RdiDispRax(runtimeabi.MemoryDomainBindingV1AuthorityOffset)
	emitWorkerReleaseRegistryLock(e, domainOpenLocalRoot)
	emitDomainReturn(e, true, runtimeabi.MemoryRuntimeV2StatusOK)
}

func emitDomainLockedOSError(e *x64.Emitter, rootLocal, errnoLocal int32,
	openAPI bool) {
	emitWorkerReleaseRegistryLock(e, rootLocal)
	emitWorkerPackedOSError(e, errnoLocal, openAPI)
}

func emitDomainRestoreOpenAndReturn(e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode) {
	// Close admission is irreversible. Recoverable drain failures retain
	// CLOSING so allocation, moves, and child opens remain closed.
	emitDomainLockedReturn(e, domainCloseLocalRoot, false, status)
}

func emitDomainPublishState(e *x64.Emitter, slotLocal int32, state uint32) {
	e.MovRaxFromRbpDisp(slotLocal)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.Emit(0x48, 0xc1, 0xe0, 0x20)
	e.Emit(0x48, 0x83, 0xc8, byte(state))
	e.MovMem64RdiDispRax(0)
}

func emitDomainLoadRootToRdi(e *x64.Emitter, rootLocal int32) {
	e.MovRaxFromRbpDisp(rootLocal)
	e.MovRdiRax()
}

func emitDomainMovRdxFromRbp(e *x64.Emitter, local int32) {
	e.Emit(0x48, 0x8b, 0x95)
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], uint32(local))
	e.Emit(raw[:]...)
}

func emitDomainMovRdxImm64(e *x64.Emitter, value uint64) {
	e.Emit(0x48, 0xba)
	var raw [8]byte
	binary.LittleEndian.PutUint64(raw[:], value)
	e.Emit(raw[:]...)
}

func emitDomainAddQwordAtRdi(e *x64.Emitter, offset int32, delta int) {
	if delta > 0 {
		e.Emit(0x48, 0x83, 0x87)
	} else {
		e.Emit(0x48, 0x83, 0xaf)
	}
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], uint32(offset))
	e.Emit(raw[:]...)
	e.Emit(0x01)
}

func emitDomainJbeRel32(e *x64.Emitter) int {
	e.Emit(0x0f, 0x86, 0, 0, 0, 0)
	return len(e.Buf) - 4
}

func emitDomainAddRcxImm32(e *x64.Emitter, value int32) {
	e.Emit(0x48, 0x81, 0xc1)
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], uint32(value))
	e.Emit(raw[:]...)
}
