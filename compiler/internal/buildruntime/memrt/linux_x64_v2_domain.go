package memrt

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	linuxX64MemoryDomainHeaderBytes         = 4096
	linuxX64MemoryDomainRetiredBitmapOffset = 0
	linuxX64MemoryDomainRetiredBitmapBytes  = 256
	linuxX64MemoryDomainOpenCountOffset     = 256
	linuxX64MemoryDomainOpenCountBytes      = 2048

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
	linuxX64MemoryDomainControlOffset        = 0
	linuxX64MemoryDomainHandleOffset         = 8
	linuxX64MemoryDomainParentOffset         = 16
	linuxX64MemoryDomainKindOffset           = 24
	linuxX64MemoryDomainOwnerKindOffset      = 32
	linuxX64MemoryDomainOwnerIDOffset        = 40
	linuxX64MemoryDomainBudgetOffset         = 48
	linuxX64MemoryDomainOperationPinsOffset  = 56
	linuxX64MemoryDomainLiveBlocksOffset     = 64
	linuxX64MemoryDomainLiveBytesOffset      = 72
	linuxX64MemoryDomainRemotePendingOffset  = 80
	linuxX64MemoryDomainChildCountOffset     = 88
	linuxX64MemoryDomainRequestedBytesOffset = 96
	linuxX64MemoryDomainUsableBytesOffset    = 104
	linuxX64MemoryDomainPeakLiveBytesOffset  = 112
	linuxX64MemoryDomainParentBindingOffset  = 120
)

const (
	linuxX64MemoryDomainStateUnused uint32 = iota
	linuxX64MemoryDomainStateOpening
	linuxX64MemoryDomainStateOpen
	linuxX64MemoryDomainStateClosing
	linuxX64MemoryDomainStateClosed
)

const (
	domainOpenLocalParent     int32 = -8
	domainOpenLocalKind             = -16
	domainOpenLocalOwnerKind        = -24
	domainOpenLocalOwnerID          = -32
	domainOpenLocalBudget           = -40
	domainOpenLocalRoot             = -48
	domainOpenLocalArena            = -56
	domainOpenLocalSlot             = -64
	domainOpenLocalHandle           = -72
	domainOpenLocalOrdinal          = -80
	domainOpenLocalPage             = -88
	domainOpenLocalParentSlot       = -96
	domainOpenLocalErrno            = -104
	domainOpenFrameBytes            = 112
)

const (
	domainCloseLocalHandle        int32 = -8
	domainCloseLocalRoot                = -16
	domainCloseLocalArena               = -24
	domainCloseLocalSlot                = -32
	domainCloseLocalOrdinal             = -40
	domainCloseLocalPage                = -48
	domainCloseLocalParent              = -56
	domainCloseLocalParentSlot          = -64
	domainCloseLocalErrno               = -72
	domainCloseLocalParentOrdinal       = -80
	domainCloseLocalParentPage          = -88
	domainCloseFrameBytes               = 96
)

type domainHandleLocals struct {
	handle            int32
	root              int32
	arena             int32
	slot              int32
	ordinal           int32
	page              int32
	openAPI           bool
	releaseRemoteLane bool
}

func validateLinuxX64MemoryDomainLayout() error {
	if linuxX64MemoryDomainHeaderBytes != 4096 ||
		linuxX64MemoryDomainSlotBytes != 1<<linuxX64MemoryDomainSlotShift ||
		linuxX64MemoryDomainSlotsPerPage !=
			1<<linuxX64MemoryDomainSlotPageShift ||
		linuxX64MemoryDomainSlotsPerPage*linuxX64MemoryDomainSlotBytes != 4096 ||
		linuxX64MemoryDomainPageCount*linuxX64MemoryDomainSlotsPerPage !=
			linuxX64MemoryDomainSlotCount ||
		linuxX64MemoryDomainRetiredBitmapBytes*8 !=
			linuxX64MemoryDomainPageCount ||
		linuxX64MemoryDomainOpenCountBytes != linuxX64MemoryDomainPageCount ||
		linuxX64MemoryDomainOpenCountOffset !=
			linuxX64MemoryDomainRetiredBitmapBytes ||
		linuxX64MemoryDomainOpenCountOffset+
			linuxX64MemoryDomainOpenCountBytes > linuxX64MemoryDomainHeaderBytes ||
		linuxX64MemoryDomainArenaBytes != 8_392_704 {
		return fmt.Errorf("memory runtime domain arena layout is inconsistent")
	}
	fields := []int{
		linuxX64MemoryDomainControlOffset,
		linuxX64MemoryDomainHandleOffset,
		linuxX64MemoryDomainParentOffset,
		linuxX64MemoryDomainKindOffset,
		linuxX64MemoryDomainOwnerKindOffset,
		linuxX64MemoryDomainOwnerIDOffset,
		linuxX64MemoryDomainBudgetOffset,
		linuxX64MemoryDomainOperationPinsOffset,
		linuxX64MemoryDomainLiveBlocksOffset,
		linuxX64MemoryDomainLiveBytesOffset,
		linuxX64MemoryDomainRemotePendingOffset,
		linuxX64MemoryDomainChildCountOffset,
		linuxX64MemoryDomainRequestedBytesOffset,
		linuxX64MemoryDomainUsableBytesOffset,
		linuxX64MemoryDomainPeakLiveBytesOffset,
		linuxX64MemoryDomainParentBindingOffset,
	}
	for index, offset := range fields {
		if offset != index*8 {
			return fmt.Errorf("memory runtime domain slot layout is inconsistent")
		}
	}
	return nil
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
	contracts := runtimeabi.MemoryRuntimeV2SymbolContracts()
	if len(contracts) < 10 ||
		contracts[7].Name != runtimeabi.MemoryRuntimeDomainOpenV2Symbol ||
		contracts[9].Name != runtimeabi.MemoryRuntimeDomainCloseV2Symbol {
		return nil, fmt.Errorf("memory runtime v2 domain contract order changed")
	}
	for _, contract := range []runtimeabi.MemoryRuntimeV2SymbolContract{
		contracts[7],
		contracts[9],
	} {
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
		var rootRelocAt int
		switch contract.Name {
		case runtimeabi.MemoryRuntimeDomainOpenV2Symbol:
			rootRelocAt = emitMemoryRuntimeDomainOpenV2(emitter)
		case runtimeabi.MemoryRuntimeDomainCloseV2Symbol:
			rootRelocAt = emitMemoryRuntimeDomainCloseV2(emitter)
		default:
			return nil, fmt.Errorf("unsupported memory runtime domain symbol %q", contract.Name)
		}
		obj.Relocs = append(obj.Relocs, tobj.Reloc{
			Kind: tobj.RelocDataDisp32,
			At:   uint32(rootRelocAt),
		})
	}
	obj.Code = emitter.Buf
	return obj, nil
}

func emitMemoryRuntimeDomainOpenV2(e *x64.Emitter) int {
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(domainOpenFrameBytes)
	e.MovMem64RbpDispRdi(domainOpenLocalParent)
	e.MovMem64RbpDispRsi(domainOpenLocalKind)
	e.MovMem64RbpDispRdx(domainOpenLocalOwnerKind)
	e.MovMem64RbpDispRcx(domainOpenLocalOwnerID)
	e.MovMem64RbpDispR8(domainOpenLocalBudget)
	rootRelocAt := emitLinuxX64MemoryRootAddress(e)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(domainOpenLocalRoot)
	emitDomainRequireActiveLifecycle(e, domainOpenLocalRoot, false, true)
	emitDomainValidateOpenEnums(e)
	emitWorkerAcquireRegistryLock(e, domainOpenLocalRoot)
	emitDomainRequireActiveLifecycle(e, domainOpenLocalRoot, true, true)

	e.MovRaxFromRbpDisp(domainOpenLocalParent)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	rootParentAt := e.JzRel32()
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle:  domainOpenLocalParent,
		root:    domainOpenLocalRoot,
		arena:   domainOpenLocalArena,
		slot:    domainOpenLocalParentSlot,
		ordinal: domainOpenLocalOrdinal,
		page:    domainOpenLocalPage,
		openAPI: true,
	})
	parentReadyAt := e.JmpRel32()

	patchMemoryRuntimeJump(e, rootParentAt, len(e.Buf))
	e.XorEaxEax()
	e.MovMem64RbpDispRax(domainOpenLocalParentSlot)
	emitDomainLoadRootToRdi(e, domainOpenLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDomainArenaOffset)
	e.MovMem64RbpDispRax(domainOpenLocalArena)
	patchMemoryRuntimeJump(e, parentReadyAt, len(e.Buf))

	emitDomainLoadRootToRdi(e, domainOpenLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDomainIssuedOffset)
	e.CmpRaxImm32(linuxX64MemoryDomainSlotCount)
	hasCapacityAt := emitWorkerJbRel32(e)
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, hasCapacityAt, len(e.Buf))
	e.MovMem64RbpDispRax(domainOpenLocalOrdinal)
	emitDomainEnsureArena(e)
	emitDomainPrepareOpenIdentity(e)
	emitDomainCommitOpen(e)
	emitDomainLockedSuccessOpen(e)
	return rootRelocAt
}

func emitDomainValidateOpenEnums(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(domainOpenLocalKind)
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainTaskV2))
	kindTooSmallAt := emitWorkerJbRel32(e)
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainExternalV2))
	kindTooLargeAt := e.JaRel32()
	e.MovRaxFromRbpDisp(domainOpenLocalOwnerKind)
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerProcessV2))
	ownerTooSmallAt := emitWorkerJbRel32(e)
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerRuntimeV2))
	ownerOKAt := emitDomainJbeRel32(e)
	invalidTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, kindTooSmallAt, invalidTarget)
	patchMemoryRuntimeJump(e, kindTooLargeAt, invalidTarget)
	patchMemoryRuntimeJump(e, ownerTooSmallAt, invalidTarget)
	emitDomainReturn(e, true, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, ownerOKAt, len(e.Buf))
}

func emitDomainEnsureArena(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(domainOpenLocalArena)
	e.TestRaxRax()
	arenaReadyAt := e.JnzRel32()
	e.Emit(0x31, 0xff) // xor edi, edi
	e.Emit(0xbe)
	emitWorkerUint32(e, linuxX64MemoryDomainArenaBytes)
	e.MovEdxImm32(3)                                 // PROT_READ | PROT_WRITE
	e.MovR10dImm32(0x22)                             // MAP_PRIVATE | MAP_ANONYMOUS
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff) // mov r8, -1
	e.Emit(0x45, 0x31, 0xc9)                         // xor r9d, r9d
	e.MovEaxImm32(linuxSysMmap)
	e.Syscall()
	e.TestRaxRax()
	mappedAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(domainOpenLocalErrno)
	emitDomainLockedOSError(e, domainOpenLocalRoot, domainOpenLocalErrno, true)
	patchMemoryRuntimeJump(e, mappedAt, len(e.Buf))
	e.MovMem64RbpDispRax(domainOpenLocalArena)
	e.MovRdxRax()
	emitDomainLoadRootToRdi(e, domainOpenLocalRoot)
	e.MovMem64RdiDispRdx(linuxX64MemoryRootDomainArenaOffset)
	patchMemoryRuntimeJump(e, arenaReadyAt, len(e.Buf))
}

func emitDomainPrepareOpenIdentity(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(domainOpenLocalOrdinal)
	e.Emit(0x48, 0x89, 0xc1) // mov rcx, rax
	e.Emit(0x48, 0xc1, 0xe9, byte(linuxX64MemoryDomainSlotPageShift))
	e.MovRaxRcx()
	e.MovMem64RbpDispRax(domainOpenLocalPage)
	emitDomainRetiredBitTest(e, domainOpenLocalArena, domainOpenLocalPage)
	pageAvailableAt := e.JaeRel32()
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, pageAvailableAt, len(e.Buf))

	e.MovRaxFromRbpDisp(domainOpenLocalOrdinal)
	e.ShlRaxImm8(linuxX64MemoryDomainSlotShift)
	e.AddRaxImm32(linuxX64MemoryDomainHeaderBytes)
	emitDomainMovRdxFromRbp(e, domainOpenLocalArena)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(domainOpenLocalSlot)

	e.MovRaxFromRbpDisp(domainOpenLocalOrdinal)
	e.Emit(0x48, 0x89, 0xc1) // mov rcx, rax
	e.AddRaxImm32(1)
	emitDomainAddRcxImm32(e, 2)
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x09, 0xc8) // or rax, rcx
	e.MovMem64RbpDispRax(domainOpenLocalHandle)

	emitDomainLoadOpenCount(e, domainOpenLocalArena, domainOpenLocalPage)
	e.CmpEaxImm32(linuxX64MemoryDomainSlotsPerPage)
	countAvailableAt := emitWorkerJbRel32(e)
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, countAvailableAt, len(e.Buf))

	e.MovRaxFromRbpDisp(domainOpenLocalParentSlot)
	e.TestRaxRax()
	rootParentAt := e.JzRel32()
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainChildCountOffset)
	e.Emit(0x48, 0x83, 0xf8, 0xff) // cmp rax, -1
	parentCountOKAt := e.JnzRel32()
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, parentCountOKAt, len(e.Buf))
	patchMemoryRuntimeJump(e, rootParentAt, len(e.Buf))

	emitDomainLoadRootToRdi(e, domainOpenLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootNonprocessCountOffset)
	e.Emit(0x48, 0x83, 0xf8, 0xff) // cmp rax, -1
	rootCountOKAt := e.JnzRel32()
	emitDomainLockedReturn(e, domainOpenLocalRoot, true,
		runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, rootCountOKAt, len(e.Buf))
}

func emitDomainCommitOpen(e *x64.Emitter) {
	emitDomainPublishOpeningIdentity(e)
	e.MovRaxFromRbpDisp(domainOpenLocalSlot)
	e.MovRdiRax()
	for _, field := range []struct {
		offset int32
		local  int32
	}{
		{linuxX64MemoryDomainHandleOffset, domainOpenLocalHandle},
		{linuxX64MemoryDomainParentOffset, domainOpenLocalParent},
		{linuxX64MemoryDomainKindOffset, domainOpenLocalKind},
		{linuxX64MemoryDomainOwnerKindOffset, domainOpenLocalOwnerKind},
		{linuxX64MemoryDomainOwnerIDOffset, domainOpenLocalOwnerID},
		{linuxX64MemoryDomainBudgetOffset, domainOpenLocalBudget},
		{linuxX64MemoryDomainParentBindingOffset, domainOpenLocalParent},
	} {
		e.MovRaxFromRbpDisp(field.local)
		e.MovMem64RdiDispRax(field.offset)
	}
	e.MovRaxFromRbpDisp(domainOpenLocalParentSlot)
	e.TestRaxRax()
	rootParentAt := e.JzRel32()
	e.MovRdiRax()
	emitDomainAddQwordAtRdi(e, linuxX64MemoryDomainChildCountOffset, 1)
	patchMemoryRuntimeJump(e, rootParentAt, len(e.Buf))
	emitDomainLoadRootToRdi(e, domainOpenLocalRoot)
	emitDomainAddQwordAtRdi(e, linuxX64MemoryRootNonprocessCountOffset, 1)
	emitDomainIncrementOpenCount(e, domainOpenLocalArena, domainOpenLocalPage)
	emitDomainLoadRootToRdi(e, domainOpenLocalRoot)
	emitDomainAddQwordAtRdi(e, linuxX64MemoryRootDomainIssuedOffset, 1)
	emitDomainPublishState(e, domainOpenLocalSlot, linuxX64MemoryDomainStateOpen)
}

func emitDomainPublishOpeningIdentity(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(domainOpenLocalHandle)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.Emit(0x48, 0xc1, 0xe0, 0x20)
	e.Emit(0x48, 0x83, 0xc8, byte(linuxX64MemoryDomainStateOpening))
	emitDomainMovRdxFromRbp(e, domainOpenLocalSlot)
	e.MovRdiRdx()
	e.MovMem64RdiDispRax(linuxX64MemoryDomainControlOffset)
}

func emitMemoryRuntimeDomainCloseV2(e *x64.Emitter) int {
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(domainCloseFrameBytes)
	e.MovMem64RbpDispRdi(domainCloseLocalHandle)
	rootRelocAt := emitLinuxX64MemoryRootAddress(e)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(domainCloseLocalRoot)
	emitDomainRequireActiveLifecycle(e, domainCloseLocalRoot, false, false)
	e.MovRaxFromRbpDisp(domainCloseLocalHandle)
	e.TestRaxRax()
	nonzeroAt := e.JnzRel32()
	emitDomainReturn(e, false, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.MovRaxFromRbpDisp(domainCloseLocalHandle)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	notRootAt := e.JnzRel32()
	emitDomainReturn(e, false, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, notRootAt, len(e.Buf))
	emitWorkerAcquireRegistryLock(e, domainCloseLocalRoot)
	emitDomainRequireActiveLifecycle(e, domainCloseLocalRoot, true, false)
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle:  domainCloseLocalHandle,
		root:    domainCloseLocalRoot,
		arena:   domainCloseLocalArena,
		slot:    domainCloseLocalSlot,
		ordinal: domainCloseLocalOrdinal,
		page:    domainCloseLocalPage,
		openAPI: false,
	})
	emitDomainPrepareClose(e)
	emitDomainCommitClose(e)
	emitDomainLockedReturn(e, domainCloseLocalRoot, false,
		runtimeabi.MemoryRuntimeV2StatusOK)
	return rootRelocAt
}

func emitDomainPrepareClose(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(domainCloseLocalSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainOperationPinsOffset)
	e.TestRaxRax()
	noPinsAt := e.JzRel32()
	emitDomainRestoreOpenAndReturn(e, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, noPinsAt, len(e.Buf))
	for _, offset := range []int32{
		linuxX64MemoryDomainLiveBlocksOffset,
		linuxX64MemoryDomainLiveBytesOffset,
		linuxX64MemoryDomainRemotePendingOffset,
		linuxX64MemoryDomainChildCountOffset,
	} {
		e.MovRaxFromRbpDisp(domainCloseLocalSlot)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(offset)
		e.TestRaxRax()
		emptyAt := e.JzRel32()
		emitDomainRestoreOpenAndReturn(
			e,
			runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty,
		)
		patchMemoryRuntimeJump(e, emptyAt, len(e.Buf))
	}
	e.MovRaxFromRbpDisp(domainCloseLocalSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainParentOffset)
	e.MovMem64RbpDispRax(domainCloseLocalParent)
	emitDomainMovRdxFromRbp(e, domainCloseLocalParent)
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainParentBindingOffset)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	parentBoundAt := e.JzRel32()
	emitDomainRestoreOpenAndReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, parentBoundAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainCloseLocalParent)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	rootParentAt := e.JzRel32()
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle:  domainCloseLocalParent,
		root:    domainCloseLocalRoot,
		arena:   domainCloseLocalArena,
		slot:    domainCloseLocalParentSlot,
		ordinal: domainCloseLocalParentOrdinal,
		page:    domainCloseLocalParentPage,
		openAPI: false,
	})
	e.MovRaxFromRbpDisp(domainCloseLocalParentSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainChildCountOffset)
	e.TestRaxRax()
	parentCountAt := e.JnzRel32()
	emitDomainRestoreOpenAndReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, parentCountAt, len(e.Buf))
	parentReadyAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, rootParentAt, len(e.Buf))
	e.XorEaxEax()
	e.MovMem64RbpDispRax(domainCloseLocalParentSlot)
	patchMemoryRuntimeJump(e, parentReadyAt, len(e.Buf))
	emitDomainLoadRootToRdi(e, domainCloseLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootNonprocessCountOffset)
	e.TestRaxRax()
	rootCountAt := e.JnzRel32()
	emitDomainRestoreOpenAndReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, rootCountAt, len(e.Buf))
	emitDomainLoadOpenCount(e, domainCloseLocalArena, domainCloseLocalPage)
	e.TestEaxEax()
	pageCountAt := e.JnzRel32()
	emitDomainRestoreOpenAndReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, pageCountAt, len(e.Buf))
	emitDomainPublishState(e, domainCloseLocalSlot, linuxX64MemoryDomainStateClosing)
}

func emitDomainCommitClose(e *x64.Emitter) {
	emitDomainLoadRootToRdi(e, domainCloseLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDomainIssuedOffset)
	emitDomainMovRdxFromRbp(e, domainCloseLocalPage)
	e.AddRdxImm32(1)
	e.ShlRdxImm8(linuxX64MemoryDomainSlotPageShift)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	pageNotFullAt := emitWorkerJbRel32(e)
	emitDomainLoadOpenCount(e, domainCloseLocalArena, domainCloseLocalPage)
	e.CmpEaxImm32(1)
	pageNotLastAt := e.JnzRel32()
	emitDomainVerifyRetirablePage(e)
	emitDomainRetirePage(e)
	finishedAt := e.JmpRel32()

	pageNormalTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, pageNotFullAt, pageNormalTarget)
	patchMemoryRuntimeJump(e, pageNotLastAt, pageNormalTarget)
	emitDomainDecrementParentAndRoot(e)
	emitDomainDecrementOpenCount(e, domainCloseLocalArena, domainCloseLocalPage)
	emitDomainPublishState(e, domainCloseLocalSlot, linuxX64MemoryDomainStateClosed)
	patchMemoryRuntimeJump(e, finishedAt, len(e.Buf))
}

func emitDomainVerifyRetirablePage(e *x64.Emitter) {
	// r8 = first slot in the page, rcx = remaining slot count.
	e.MovRaxFromRbpDisp(domainCloseLocalPage)
	e.ShlRaxImm8(12)
	e.AddRaxImm32(linuxX64MemoryDomainHeaderBytes)
	emitDomainMovRdxFromRbp(e, domainCloseLocalArena)
	e.AddRaxRdx()
	e.MovR8Rax()
	e.MovEcxImm32(linuxX64MemoryDomainSlotsPerPage)
	loopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(domainCloseLocalSlot)
	e.Emit(0x49, 0x39, 0xc0) // cmp r8, rax
	currentAt := e.JzRel32()
	e.Emit(0x49, 0x8b, 0x00) // mov rax, [r8]
	e.CmpEaxImm32(int32(linuxX64MemoryDomainStateClosed))
	closedAt := e.JzRel32()
	emitDomainRestoreOpenAndReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, closedAt, len(e.Buf))
	patchMemoryRuntimeJump(e, currentAt, len(e.Buf))
	e.Emit(0x49, 0x81, 0xc0) // add r8, 128
	emitWorkerUint32(e, linuxX64MemoryDomainSlotBytes)
	e.Emit(0x48, 0x83, 0xe9, 0x01) // sub rcx, 1
	loopJumpAt := e.JnzRel32()
	patchMemoryRuntimeJump(e, loopJumpAt, loopAt)
}

func emitDomainRetirePage(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(domainCloseLocalPage)
	e.ShlRaxImm8(12)
	e.AddRaxImm32(linuxX64MemoryDomainHeaderBytes)
	emitDomainMovRdxFromRbp(e, domainCloseLocalArena)
	e.AddRaxRdx()
	e.MovRdiRax()
	e.Emit(0xbe)
	emitWorkerUint32(e, 4096)
	e.MovEdxImm32(4) // MADV_DONTNEED
	e.MovEaxImm32(linuxSysMadvise)
	e.Syscall()
	e.TestRaxRax()
	decommittedAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(domainCloseLocalErrno)
	emitDomainPublishState(e, domainCloseLocalSlot, linuxX64MemoryDomainStateOpen)
	emitDomainLockedOSError(e, domainCloseLocalRoot, domainCloseLocalErrno, false)
	patchMemoryRuntimeJump(e, decommittedAt, len(e.Buf))
	emitDomainDecrementParentAndRoot(e)
	emitDomainDecrementOpenCount(e, domainCloseLocalArena, domainCloseLocalPage)
	emitDomainRetiredBitSet(e, domainCloseLocalArena, domainCloseLocalPage)
}

func emitDomainDecrementParentAndRoot(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(domainCloseLocalParentSlot)
	e.TestRaxRax()
	rootParentAt := e.JzRel32()
	e.MovRdiRax()
	emitDomainAddQwordAtRdi(e, linuxX64MemoryDomainChildCountOffset, -1)
	patchMemoryRuntimeJump(e, rootParentAt, len(e.Buf))
	emitDomainLoadRootToRdi(e, domainCloseLocalRoot)
	emitDomainAddQwordAtRdi(e, linuxX64MemoryRootNonprocessCountOffset, -1)
}

func emitDomainResolveOpenHandle(e *x64.Emitter, locals domainHandleLocals) {
	e.MovRaxFromRbpDisp(locals.handle)
	e.TestRaxRax()
	nonzeroAt := e.JnzRel32()
	emitDomainHandleLockedReturn(e, locals,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	e.Emit(0x48, 0x89, 0xc1)       // mov rcx, rax
	e.Emit(0x48, 0xc1, 0xe9, 0x20) // shr rcx, 32
	e.TestRcxRcx()
	epochAt := e.JnzRel32()
	emitDomainHandleLockedReturn(e, locals,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, epochAt, len(e.Buf))
	e.MovEdxEax()
	e.TestEdxEdx()
	indexAt := e.JnzRel32()
	emitDomainHandleLockedReturn(e, locals,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, indexAt, len(e.Buf))
	e.Emit(0x83, 0xfa, 0x02) // cmp edx, 2
	nonRootAt := e.JaeRel32()
	emitDomainHandleLockedReturn(e, locals,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, nonRootAt, len(e.Buf))
	e.Emit(0x83, 0xea, 0x02) // sub edx, 2
	e.MovRaxRdx()
	e.MovMem64RbpDispRax(locals.ordinal)
	e.MovR8Rax()
	e.AddR8Imm32(1)
	e.Emit(0x4c, 0x39, 0xc1) // cmp rcx, r8
	epochMatchesAt := e.JzRel32()
	emitDomainHandleLockedReturn(e, locals,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, epochMatchesAt, len(e.Buf))
	emitDomainLoadRootToRdi(e, locals.root)
	e.MovR8FromRdiDisp(linuxX64MemoryRootDomainIssuedOffset)
	e.MovRaxFromRbpDisp(locals.ordinal)
	e.Emit(0x4c, 0x39, 0xc0) // cmp rax, r8
	issuedAt := emitWorkerJbRel32(e)
	emitDomainHandleLockedReturn(e, locals,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, issuedAt, len(e.Buf))
	emitDomainLoadRootToRdi(e, locals.root)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDomainArenaOffset)
	e.TestRaxRax()
	arenaAt := e.JnzRel32()
	emitDomainHandleLockedReturn(e, locals,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, arenaAt, len(e.Buf))
	e.MovMem64RbpDispRax(locals.arena)
	e.MovRaxFromRbpDisp(locals.ordinal)
	e.Emit(0x48, 0x89, 0xc1) // mov rcx, rax
	e.Emit(0x48, 0xc1, 0xe9, byte(linuxX64MemoryDomainSlotPageShift))
	e.MovRaxRcx()
	e.MovMem64RbpDispRax(locals.page)
	emitDomainRetiredBitTest(e, locals.arena, locals.page)
	notRetiredAt := e.JaeRel32()
	emitDomainHandleLockedReturn(e, locals,
		runtimeabi.MemoryRuntimeV2StatusDomainClosed)
	patchMemoryRuntimeJump(e, notRetiredAt, len(e.Buf))
	e.MovRaxFromRbpDisp(locals.ordinal)
	e.ShlRaxImm8(linuxX64MemoryDomainSlotShift)
	e.AddRaxImm32(linuxX64MemoryDomainHeaderBytes)
	emitDomainMovRdxFromRbp(e, locals.arena)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(locals.slot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainHandleOffset)
	emitDomainMovRdxFromRbp(e, locals.handle)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	handleAt := e.JzRel32()
	emitDomainHandleLockedReturn(e, locals,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, handleAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainControlOffset)
	e.Emit(0x48, 0x89, 0xc1)       // mov rcx, rax
	e.Emit(0x48, 0xc1, 0xe9, 0x20) // shr rcx, 32
	emitDomainMovRdxFromRbp(e, locals.ordinal)
	e.AddRdxImm32(1)
	e.Emit(0x48, 0x39, 0xd1) // cmp rcx, rdx
	controlAt := e.JzRel32()
	emitDomainHandleLockedReturn(e, locals,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, controlAt, len(e.Buf))
	e.CmpEaxImm32(int32(linuxX64MemoryDomainStateOpen))
	openAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemoryDomainStateClosed))
	notClosedAt := e.JnzRel32()
	emitDomainHandleLockedReturn(e, locals,
		runtimeabi.MemoryRuntimeV2StatusDomainClosed)
	patchMemoryRuntimeJump(e, notClosedAt, len(e.Buf))
	emitDomainHandleLockedReturn(e, locals,
		runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, openAt, len(e.Buf))
}

func emitDomainRequireActiveLifecycle(
	e *x64.Emitter,
	rootLocal int32,
	locked bool,
	openAPI bool,
) {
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
	emitDomainStatusReturn(e, rootLocal, locked, openAPI,
		runtimeabi.MemoryRuntimeV2StatusShutDown)
	patchMemoryRuntimeJump(e, notShutDownAt, len(e.Buf))
	if locked {
		emitDomainStatusReturn(e, rootLocal, true, openAPI,
			runtimeabi.MemoryRuntimeV2StatusBusy)
	} else {
		e.Emit(0xf3, 0x90) // pause until init or shutdown publishes its state
		retryJumpAt := e.JmpRel32()
		patchMemoryRuntimeJump(e, retryJumpAt, retryAt)
	}
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
}

func emitDomainStatusReturn(
	e *x64.Emitter,
	rootLocal int32,
	locked bool,
	openAPI bool,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	if locked {
		emitWorkerReleaseRegistryLock(e, rootLocal)
	}
	emitDomainReturn(e, openAPI, status)
}

func emitDomainReturn(
	e *x64.Emitter,
	openAPI bool,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	emitMemoryRuntimeV2Status(e, status)
	if openAPI {
		e.XorEdxEdx()
	}
	e.Leave()
	e.Ret()
}

func emitDomainLockedReturn(
	e *x64.Emitter,
	rootLocal int32,
	openAPI bool,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	emitWorkerReleaseRegistryLock(e, rootLocal)
	emitDomainReturn(e, openAPI, status)
}

func emitDomainHandleLockedReturn(
	e *x64.Emitter,
	locals domainHandleLocals,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	if locals.releaseRemoteLane {
		emitAllocateReleaseRemoteLane(e)
	}
	emitDomainLockedReturn(e, locals.root, locals.openAPI, status)
}

func emitDomainLockedSuccessOpen(e *x64.Emitter) {
	emitWorkerReleaseRegistryLock(e, domainOpenLocalRoot)
	emitMemoryRuntimeV2Status(e, runtimeabi.MemoryRuntimeV2StatusOK)
	emitDomainMovRdxFromRbp(e, domainOpenLocalHandle)
	e.Leave()
	e.Ret()
}

func emitDomainLockedOSError(
	e *x64.Emitter,
	rootLocal int32,
	errnoLocal int32,
	openAPI bool,
) {
	emitWorkerReleaseRegistryLock(e, rootLocal)
	emitWorkerPackedOSError(e, errnoLocal, openAPI)
}

func emitDomainRestoreOpenAndReturn(
	e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	emitDomainPublishState(e, domainCloseLocalSlot, linuxX64MemoryDomainStateOpen)
	emitDomainLockedReturn(e, domainCloseLocalRoot, false, status)
}

func emitDomainPublishState(e *x64.Emitter, slotLocal int32, state uint32) {
	e.MovRaxFromRbpDisp(slotLocal)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.Emit(0x48, 0xc1, 0xe0, 0x20)
	e.Emit(0x48, 0x83, 0xc8, byte(state))
	e.MovMem64RdiDispRax(linuxX64MemoryDomainControlOffset)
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

func emitDomainRetiredBitTest(e *x64.Emitter, arenaLocal, pageLocal int32) {
	e.MovRaxFromRbpDisp(arenaLocal)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(pageLocal)
	e.MovRcxRax()
	e.Emit(0x48, 0x0f, 0xa3, 0x0f) // bt qword [rdi], rcx
}

func emitDomainRetiredBitSet(e *x64.Emitter, arenaLocal, pageLocal int32) {
	e.MovRaxFromRbpDisp(arenaLocal)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(pageLocal)
	e.MovRcxRax()
	e.Emit(0x48, 0x0f, 0xab, 0x0f) // bts qword [rdi], rcx
}

func emitDomainLoadOpenCount(e *x64.Emitter, arenaLocal, pageLocal int32) {
	e.MovRaxFromRbpDisp(arenaLocal)
	e.AddRaxImm32(linuxX64MemoryDomainOpenCountOffset)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(pageLocal)
	e.MovRcxRax()
	e.Emit(0x0f, 0xb6, 0x04, 0x0f) // movzx eax, byte [rdi+rcx]
}

func emitDomainIncrementOpenCount(e *x64.Emitter, arenaLocal, pageLocal int32) {
	emitDomainLoadOpenCount(e, arenaLocal, pageLocal)
	e.AddEaxImm32(1)
	emitDomainStoreOpenCount(e, arenaLocal, pageLocal)
}

func emitDomainDecrementOpenCount(e *x64.Emitter, arenaLocal, pageLocal int32) {
	emitDomainLoadOpenCount(e, arenaLocal, pageLocal)
	e.SubEaxImm32(1)
	emitDomainStoreOpenCount(e, arenaLocal, pageLocal)
}

func emitDomainStoreOpenCount(e *x64.Emitter, arenaLocal, pageLocal int32) {
	e.Emit(0x41, 0x89, 0xc0) // mov r8d, eax
	e.MovRaxFromRbpDisp(arenaLocal)
	e.AddRaxImm32(linuxX64MemoryDomainOpenCountOffset)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(pageLocal)
	e.MovRcxRax()
	e.Emit(0x44, 0x88, 0x04, 0x0f) // mov byte [rdi+rcx], r8b
}

func emitDomainAddQwordAtRdi(e *x64.Emitter, offset int32, delta int) {
	if delta > 0 {
		e.Emit(0x48, 0x83, 0x47, byte(offset), 0x01)
	} else {
		e.Emit(0x48, 0x83, 0x6f, byte(offset), 0x01)
	}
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
