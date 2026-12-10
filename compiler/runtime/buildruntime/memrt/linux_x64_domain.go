package memrt

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

// MemoryDomainArenaHeaderV2 from tetra.memory.domain-owner-layout.v1. The
// header occupies the first page of the domain arena; slot rows begin at
// 4096. The free list is LIFO and is consumed before the virgin cursor
// advances. Conservation: free + retired + live == virgin_cursor.
const (
	linuxX64MemoryDomainHeaderBytes                 = 4096
	linuxX64MemoryDomainHeaderABIVersionOffset      = 0
	linuxX64MemoryDomainHeaderBytesOffset           = 4
	linuxX64MemoryDomainHeaderSlotBytesOffset       = 8
	linuxX64MemoryDomainHeaderSlotCountOffset       = 12
	linuxX64MemoryDomainHeaderVirginCursorOffset    = 16
	linuxX64MemoryDomainHeaderFreeHeadPlusOneOffset = 20
	linuxX64MemoryDomainHeaderFreeCountOffset       = 24
	linuxX64MemoryDomainHeaderRetiredCountOffset    = 28
	linuxX64MemoryDomainHeaderLiveSlotCountOffset   = 32
	linuxX64MemoryDomainHeaderRegistryLockOffset    = 36
	linuxX64MemoryDomainHeaderIssueSequenceOffset   = 40
	linuxX64MemoryDomainHeaderArenaGenerationOffset = 48
	linuxX64MemoryDomainHeaderLayoutDigestOffset    = 56
	linuxX64MemoryDomainHeaderReservedZeroOffset    = 88
	linuxX64MemoryDomainHeaderABIVersion            = 2
	// The process domain is epoch 1; every child domain draws the next
	// issue sequence value as its generation, so child generations start at 2
	// and no child handle can collide with the process handle.
	linuxX64MemoryDomainIssueSequenceInitial   = 1
	linuxX64MemoryDomainArenaGenerationInitial = 1
	linuxX64MemoryDomainGenerationMax          = 0xFFFFFFFF

	linuxX64MemoryDomainSlotBytes  = 128
	linuxX64MemoryDomainSlotShift  = 7
	linuxX64MemoryDomainSlotCount  = 65536
	linuxX64MemoryDomainArenaBytes = linuxX64MemoryDomainHeaderBytes +
		linuxX64MemoryDomainSlotCount*linuxX64MemoryDomainSlotBytes
)

// MemoryDomainSlotV2 from tetra.memory.domain-owner-layout.v1.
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
	linuxX64MemoryDomainGenerationShift       = 32
	// A CLOSED slot on the free list keeps its next-plus-one link in the
	// parent_domain qword, mirroring the REQUEST owner row convention
	// (free_next_offset=16). The link is cleared when the slot is reissued.
	linuxX64MemoryDomainFreeLinkOffset = linuxX64MemoryDomainParentOffset
)

const (
	linuxX64MemoryDomainStateUnused uint32 = iota
	linuxX64MemoryDomainStateOpening
	linuxX64MemoryDomainStateOpen
	linuxX64MemoryDomainStateClosing
	linuxX64MemoryDomainStateClosed
	linuxX64MemoryDomainStateRetired
)

// domainHandleLocals names the frame slots of a child handle resolution.
// failAt nonzero routes failures to the entry epilogue with the status in
// eax; zero releases the registry lock and returns directly. allowClosing
// accepts a CLOSING slot in addition to OPEN.
type domainHandleLocals struct {
	handle       int32
	root         int32
	arena        int32
	slot         int32
	ordinal      int32
	failAt       int
	allowClosing bool
}

func validateLinuxX64MemoryDomainLayout() error {
	if linuxX64MemoryDomainHeaderBytes != 4096 ||
		linuxX64MemoryDomainSlotBytes != 1<<linuxX64MemoryDomainSlotShift ||
		linuxX64MemoryDomainSlotCount != linuxX64MemoryRootAllocatorAuthorityCount ||
		linuxX64MemoryDomainArenaBytes != 8_392_704 ||
		linuxX64MemoryDomainHeaderReservedZeroOffset+4008 !=
			linuxX64MemoryDomainHeaderBytes {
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
	header := []int{
		linuxX64MemoryDomainHeaderABIVersionOffset,
		linuxX64MemoryDomainHeaderBytesOffset,
		linuxX64MemoryDomainHeaderSlotBytesOffset,
		linuxX64MemoryDomainHeaderSlotCountOffset,
		linuxX64MemoryDomainHeaderVirginCursorOffset,
		linuxX64MemoryDomainHeaderFreeHeadPlusOneOffset,
		linuxX64MemoryDomainHeaderFreeCountOffset,
		linuxX64MemoryDomainHeaderRetiredCountOffset,
		linuxX64MemoryDomainHeaderLiveSlotCountOffset,
		linuxX64MemoryDomainHeaderRegistryLockOffset,
	}
	for index, offset := range header {
		if offset != index*4 {
			return fmt.Errorf("memory runtime domain header layout is inconsistent")
		}
	}
	if linuxX64MemoryDomainHeaderIssueSequenceOffset != 40 ||
		linuxX64MemoryDomainHeaderArenaGenerationOffset != 48 ||
		linuxX64MemoryDomainHeaderLayoutDigestOffset != 56 {
		return fmt.Errorf("memory runtime domain header layout is inconsistent")
	}
	return nil
}

// buildLinuxX64DomainCandidateObject is package-private and remains a partial
// provider until every frozen v2 symbol has executable behavior.
func buildLinuxX64DomainCandidateObject() (*tobj.Object, error) {
	return (memoryProviderBuilder{}).buildDomainCandidateObject()
}

func (b memoryProviderBuilder) buildDomainCandidateObject() (*tobj.Object, error) {
	obj, err := b.buildWorkerCandidateObject()
	if err != nil {
		return nil, err
	}
	emitter := &x64.Emitter{Buf: append([]byte(nil), obj.Code...)}
	obj.Symbols = append([]tobj.Symbol(nil), obj.Symbols...)
	obj.Relocs = append([]tobj.Reloc(nil), obj.Relocs...)
	contracts := runtimeabi.MemoryRuntimeV2SymbolContracts()
	if len(contracts) < 10 ||
		contracts[7].Name != runtimeabi.MemoryRuntimeDomainOpenV2Symbol ||
		contracts[7].ParamSlots != 8 || contracts[7].ReturnSlots != 1 ||
		contracts[9].Name != runtimeabi.MemoryRuntimeDomainCloseV2Symbol ||
		contracts[9].ParamSlots != 5 || contracts[9].ReturnSlots != 1 {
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
		var relocs []tobj.Reloc
		switch contract.Name {
		case runtimeabi.MemoryRuntimeDomainOpenV2Symbol:
			relocs = emitMemoryRuntimeDomainOpenV2(emitter)
		case runtimeabi.MemoryRuntimeDomainCloseV2Symbol:
			relocs = emitMemoryRuntimeDomainCloseV2(emitter)
		default:
			return nil, fmt.Errorf("unsupported memory runtime domain symbol %q", contract.Name)
		}
		obj.Relocs = append(obj.Relocs, relocs...)
	}
	obj.Code = emitter.Buf
	return obj, nil
}

// emitDomainEnsureArena maps the domain arena on first use and initializes
// the MemoryDomainArenaHeaderV2 before the root pointer is published.
func emitDomainEnsureArena(e *x64.Emitter, failAt int) {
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
	e.SparseMetadataNoHugePagesV10c()
	e.TestRaxRax()
	mappedAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(domainOpenLocalErrno)
	emitDomainLockedOSError(e, domainOpenLocalRoot, domainOpenLocalErrno, failAt)
	patchMemoryRuntimeJump(e, mappedAt, len(e.Buf))
	e.MovMem64RbpDispRax(domainOpenLocalArena)
	e.MovRdiRax()
	e.MovMem32RdiDispImm32(
		linuxX64MemoryDomainHeaderABIVersionOffset, linuxX64MemoryDomainHeaderABIVersion,
	)
	e.MovMem32RdiDispImm32(
		linuxX64MemoryDomainHeaderBytesOffset, linuxX64MemoryDomainHeaderBytes,
	)
	e.MovMem32RdiDispImm32(
		linuxX64MemoryDomainHeaderSlotBytesOffset, linuxX64MemoryDomainSlotBytes,
	)
	e.MovMem32RdiDispImm32(
		linuxX64MemoryDomainHeaderSlotCountOffset, linuxX64MemoryDomainSlotCount,
	)
	e.MovEaxImm32(linuxX64MemoryDomainIssueSequenceInitial)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainHeaderIssueSequenceOffset)
	e.MovEaxImm32(linuxX64MemoryDomainArenaGenerationInitial)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainHeaderArenaGenerationOffset)
	for word := 0; word < 4; word++ {
		emitDomainLoadRootToRdi(e, domainOpenLocalRoot)
		e.MovRaxFromRdiDisp(
			int32(linuxX64MemoryRootDomainOwnerLayoutDigestOffset + word*8),
		)
		e.MovRdiFromRbpDisp(domainOpenLocalArena)
		e.MovMem64RdiDispRax(
			int32(linuxX64MemoryDomainHeaderLayoutDigestOffset + word*8),
		)
	}
	e.MovRaxFromRbpDisp(domainOpenLocalArena)
	e.MovRdxRax()
	emitDomainLoadRootToRdi(e, domainOpenLocalRoot)
	e.MovMem64RdiDispRdx(linuxX64MemoryRootDomainArenaOffset)
	e.MovEaxImm32(linuxX64MemoryDomainArenaGenerationInitial)
	e.MovMem64RdiDispRax(linuxX64MemoryRootDomainArenaGenerationOffset)
	patchMemoryRuntimeJump(e, arenaReadyAt, len(e.Buf))
}

// emitDomainReserveSlot picks the slot ordinal for a new domain: the free
// list head when one exists, else the virgin cursor. Capacity and the
// generation wrap are checked before any header mutation so a rejected open
// leaves the arena untouched.
func emitDomainReserveSlot(e *x64.Emitter, failAt int) {
	e.MovRdiFromRbpDisp(domainOpenLocalArena)
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderFreeCountOffset)
	e.TestEaxEax()
	freeCapacityAt := e.JnzRel32()
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderVirginCursorOffset)
	e.CmpEaxImm32(linuxX64MemoryDomainSlotCount)
	virginCapacityAt := emitWorkerJbRel32(e)
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, freeCapacityAt, len(e.Buf))
	patchMemoryRuntimeJump(e, virginCapacityAt, len(e.Buf))

	e.MovRaxFromRdiDisp(linuxX64MemoryDomainHeaderIssueSequenceOffset)
	e.MovRcxRax()
	e.Emit(0x48, 0x83, 0xc1, 0x01) // add rcx, 1
	emitDomainMovRdxImm64(e, linuxX64MemoryDomainGenerationMax)
	e.Emit(0x48, 0x39, 0xd1) // cmp rcx, rdx
	generationFitsAt := emitDomainJbeRel32(e)
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, generationFitsAt, len(e.Buf))
	e.MovMem64RbpDispRcx(domainOpenLocalGeneration)
	e.MovRaxRcx()
	e.MovMem64RdiDispRax(linuxX64MemoryDomainHeaderIssueSequenceOffset)

	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderFreeCountOffset)
	e.TestEaxEax()
	virginAt := e.JzRel32()
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderFreeHeadPlusOneOffset)
	e.SubEaxImm32(1)
	e.MovMem64RbpDispRax(domainOpenLocalOrdinal)
	emitDomainSlotAddressToRax(e, domainOpenLocalArena, domainOpenLocalOrdinal)
	e.MovRdiRax()
	e.MovRdxFromRdiDisp(linuxX64MemoryDomainFreeLinkOffset)
	e.MovRdiFromRbpDisp(domainOpenLocalArena)
	e.MovEaxEdx()
	e.MovMem32RdiDispEax(linuxX64MemoryDomainHeaderFreeHeadPlusOneOffset)
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderFreeCountOffset)
	e.SubEaxImm32(1)
	e.MovMem32RdiDispEax(linuxX64MemoryDomainHeaderFreeCountOffset)
	reservedAt := e.JmpRel32()

	patchMemoryRuntimeJump(e, virginAt, len(e.Buf))
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderVirginCursorOffset)
	e.MovMem64RbpDispRax(domainOpenLocalOrdinal)
	e.AddEaxImm32(1)
	e.MovMem32RdiDispEax(linuxX64MemoryDomainHeaderVirginCursorOffset)
	patchMemoryRuntimeJump(e, reservedAt, len(e.Buf))
}

func emitDomainPrepareOpenIdentity(e *x64.Emitter) {
	emitDomainSlotAddressToRax(e, domainOpenLocalArena, domainOpenLocalOrdinal)
	e.MovMem64RbpDispRax(domainOpenLocalSlot)
	emitDomainAuthoritySlotAddressToRax(e, domainOpenLocalRoot, domainOpenLocalOrdinal)
	e.MovMem64RbpDispRax(domainOpenLocalAuthoritySlot)
	e.MovRaxFromRbpDisp(domainOpenLocalGeneration)
	e.ShlRaxImm8(linuxX64MemoryDomainGenerationShift)
	emitDomainMovRdxFromRbp(e, domainOpenLocalOrdinal)
	e.AddRdxImm32(1)
	e.Emit(0x48, 0x09, 0xd0) // or rax, rdx
	e.MovMem64RbpDispRax(domainOpenLocalHandle)
}

// emitDomainCommitOpen initializes the complete slot and authority records
// under the registry lock, charges the parent and root counts, and releases
// the slot OPEN last.
func emitDomainCommitOpen(e *x64.Emitter) {
	emitDomainStoreControl(
		e, domainOpenLocalSlot, domainOpenLocalGeneration,
		linuxX64MemoryDomainStateOpening,
	)
	e.MovRdiFromRbpDisp(domainOpenLocalSlot)
	for _, field := range []struct {
		offset int32
		local  int32
	}{
		{linuxX64MemoryDomainHandleOffset, domainOpenLocalHandle},
		{linuxX64MemoryDomainParentOffset, domainOpenLocalParent},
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
	e.Emit(0x48, 0x09, 0xd0) // or rax, rdx
	e.MovMem64RdiDispRax(linuxX64MemoryDomainKindOwnerOffset)
	// Every counter starts at zero.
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
	emitDomainIssueAuthority(e)

	e.MovRaxFromRbpDisp(domainOpenLocalParentSlot)
	e.TestRaxRax()
	rootParentAt := e.JzRel32()
	e.MovRdiRax()
	emitDomainAddQwordAtRdi(e, linuxX64MemoryDomainChildCountOffset, 1)
	patchMemoryRuntimeJump(e, rootParentAt, len(e.Buf))
	emitDomainLoadRootToRdi(e, domainOpenLocalRoot)
	emitDomainAddQwordAtRdi(e, linuxX64MemoryRootNonprocessCountOffset, 1)
	emitDomainAddHeaderDword(e, domainOpenLocalArena,
		linuxX64MemoryDomainHeaderLiveSlotCountOffset, 1)
	emitDomainPublishState(e, domainOpenLocalSlot, linuxX64MemoryDomainStateOpen)
}

// emitDomainIssueAuthority fills the MemrtAllocatorAuthorityV1 record that
// shares the ordinal of the new domain slot: ISSUING with the domain
// generation, the domain handle, provider identity, the root generation as
// issuer epoch and the published provider digest, then ACTIVE.
func emitDomainIssueAuthority(e *x64.Emitter) {
	emitDomainStoreControl(
		e, domainOpenLocalAuthoritySlot, domainOpenLocalGeneration,
		linuxX64MemoryAllocatorAuthorityStateIssuing,
	)
	e.MovRdiFromRbpDisp(domainOpenLocalAuthoritySlot)
	e.MovRaxFromRbpDisp(domainOpenLocalHandle)
	e.MovMem64RdiDispRax(linuxX64MemoryAllocatorAuthorityDomainHandleOffset)
	e.MovMem32RdiDispImm32(
		linuxX64MemoryAllocatorAuthorityProviderIDOffset,
		linuxX64MemoryAllocatorAuthorityProviderID,
	)
	e.MovMem32RdiDispImm32(
		linuxX64MemoryAllocatorAuthorityABIMajorOffset,
		linuxX64MemoryAllocatorAuthorityABIMajor,
	)
	emitDomainLoadRootToRdi(e, domainOpenLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootGenerationOffset)
	e.MovRdiFromRbpDisp(domainOpenLocalAuthoritySlot)
	e.MovMem64RdiDispRax(linuxX64MemoryAllocatorAuthorityIssuerEpochOffset)
	for word := 0; word < 4; word++ {
		emitDomainLoadRootToRdi(e, domainOpenLocalRoot)
		e.MovRaxFromRdiDisp(int32(linuxX64MemoryRootProviderDigestOffset + word*8))
		e.MovRdiFromRbpDisp(domainOpenLocalAuthoritySlot)
		e.MovMem64RdiDispRax(
			int32(linuxX64MemoryAllocatorAuthorityDigestOffset + word*8),
		)
	}
	emitDomainStoreControl(
		e, domainOpenLocalAuthoritySlot, domainOpenLocalGeneration,
		linuxX64MemoryAllocatorAuthorityStateActive,
	)
}

// emitDomainCommitClose revokes the authority, releases the parent, root and
// header counts, pushes the slot on the LIFO free list and publishes CLOSED
// with the generation kept so a duplicate close reports DOMAIN_CLOSED until
// the slot is reissued.
func emitDomainCommitClose(e *x64.Emitter) {
	emitDomainPublishStateAt(
		e, domainCloseLocalAuthoritySlot, linuxX64MemoryAllocatorAuthorityStateRevoking,
	)
	emitDomainPublishStateAt(
		e, domainCloseLocalAuthoritySlot, linuxX64MemoryAllocatorAuthorityStateRevoked,
	)
	e.MovRaxFromRbpDisp(domainCloseLocalParentSlot)
	e.TestRaxRax()
	rootParentAt := e.JzRel32()
	e.MovRdiRax()
	emitDomainAddQwordAtRdi(e, linuxX64MemoryDomainChildCountOffset, -1)
	patchMemoryRuntimeJump(e, rootParentAt, len(e.Buf))
	emitDomainLoadRootToRdi(e, domainCloseLocalRoot)
	emitDomainAddQwordAtRdi(e, linuxX64MemoryRootNonprocessCountOffset, -1)
	emitDomainAddHeaderDword(e, domainCloseLocalArena,
		linuxX64MemoryDomainHeaderLiveSlotCountOffset, -1)

	e.MovRdiFromRbpDisp(domainCloseLocalArena)
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderFreeHeadPlusOneOffset)
	e.MovRdiFromRbpDisp(domainCloseLocalSlot)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainFreeLinkOffset)
	e.MovRaxFromRbpDisp(domainCloseLocalOrdinal)
	e.AddEaxImm32(1)
	e.MovRdiFromRbpDisp(domainCloseLocalArena)
	e.MovMem32RdiDispEax(linuxX64MemoryDomainHeaderFreeHeadPlusOneOffset)
	emitDomainAddHeaderDword(e, domainCloseLocalArena,
		linuxX64MemoryDomainHeaderFreeCountOffset, 1)
	emitDomainPublishState(e, domainCloseLocalSlot, linuxX64MemoryDomainStateClosed)
}

// emitDomainResolveOpenHandle validates a child domain handle against the
// arena and leaves the slot address, ordinal and arena in the locals. The
// handle must name an issued slot whose control generation matches; OPEN
// succeeds, CLOSED with the same generation reports DOMAIN_CLOSED, a slot in
// transition reports BUSY and every other mismatch reports STALE_HANDLE.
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
	generationAt := e.JnzRel32()
	emitDomainHandleLockedReturn(e, locals,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
	e.MovEdxEax()
	e.TestEdxEdx()
	indexAt := e.JnzRel32()
	emitDomainHandleLockedReturn(e, locals,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, indexAt, len(e.Buf))
	e.CmpEdxImm32(linuxX64MemoryDomainSlotCount)
	indexBoundedAt := emitDomainJbeRel32(e)
	emitDomainHandleLockedReturn(e, locals,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, indexBoundedAt, len(e.Buf))
	e.Emit(0x83, 0xea, 0x01) // sub edx, 1
	e.MovRaxRdx()
	e.MovMem64RbpDispRax(locals.ordinal)
	emitDomainLoadRootToRdi(e, locals.root)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDomainArenaOffset)
	e.TestRaxRax()
	arenaAt := e.JnzRel32()
	emitDomainHandleLockedReturn(e, locals,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, arenaAt, len(e.Buf))
	e.MovMem64RbpDispRax(locals.arena)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderVirginCursorOffset)
	emitDomainMovRdxFromRbp(e, locals.ordinal)
	e.CmpRdxRax()
	issuedAt := emitWorkerJbRel32(e)
	emitDomainHandleLockedReturn(e, locals,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, issuedAt, len(e.Buf))
	emitDomainSlotAddressToRax(e, locals.arena, locals.ordinal)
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
	e.Emit(0x48, 0xc1, 0xea, 0x20) // shr rdx, 32: handle generation
	e.Emit(0x48, 0x39, 0xd1)       // cmp rcx, rdx
	controlAt := e.JzRel32()
	emitDomainHandleLockedReturn(e, locals,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, controlAt, len(e.Buf))
	e.CmpEaxImm32(int32(linuxX64MemoryDomainStateOpen))
	openAt := e.JzRel32()
	closingAt := -1
	if locals.allowClosing {
		e.CmpEaxImm32(int32(linuxX64MemoryDomainStateClosing))
		closingAt = e.JzRel32()
	}
	e.CmpEaxImm32(int32(linuxX64MemoryDomainStateClosed))
	notClosedAt := e.JnzRel32()
	emitDomainHandleLockedReturn(e, locals,
		runtimeabi.MemoryRuntimeV2StatusDomainClosed)
	patchMemoryRuntimeJump(e, notClosedAt, len(e.Buf))
	e.CmpEaxImm32(int32(linuxX64MemoryDomainStateRetired))
	notRetiredAt := e.JnzRel32()
	emitDomainHandleLockedReturn(e, locals,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, notRetiredAt, len(e.Buf))
	emitDomainHandleLockedReturn(e, locals,
		runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, openAt, len(e.Buf))
	if closingAt >= 0 {
		patchMemoryRuntimeJump(e, closingAt, len(e.Buf))
	}
}

// emitDomainLoadParentAuthority derives the authority handle of the resolved
// parent domain from the authority record that shares its ordinal. The
// record must be ACTIVE and bound to the parent handle; otherwise the call
// returns STALE_HANDLE under the lock. The handle is left in rdx and, when
// outputLocal is nonzero, stored there.
func emitDomainLoadParentAuthority(
	e *x64.Emitter,
	rootLocal int32,
	parentLocal int32,
	authorityLocal int32,
	parentOrdinalLocal int32,
	outputLocal int32,
	failAt int,
) {
	emitDomainAuthoritySlotAddressToRax(e, rootLocal, parentOrdinalLocal)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryAllocatorAuthorityControlOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryAllocatorAuthorityStateActive))
	activeAt := e.JzRel32()
	emitDomainLockedReturn(e, rootLocal, failAt,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryAllocatorAuthorityDomainHandleOffset)
	emitDomainMovRdxFromRbp(e, parentLocal)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	boundAt := e.JzRel32()
	emitDomainLockedReturn(e, rootLocal, failAt,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, boundAt, len(e.Buf))
	invalid := emitAllocatorAuthorityIdentityChecks(e, rootLocal, authorityLocal)
	validAt := e.JmpRel32()
	for _, at := range invalid {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	emitDomainLockedReturn(e, rootLocal, failAt,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, validAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryAllocatorAuthorityControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20) // shr rax, 32
	e.Emit(0x48, 0xc1, 0xe0, 0x20) // shl rax, 32
	emitDomainMovRdxFromRbp(e, parentOrdinalLocal)
	e.AddRdxImm32(1)
	e.Emit(0x48, 0x09, 0xc2) // or rdx, rax
	if outputLocal != 0 {
		e.MovMem64RbpDispRdx(outputLocal)
	}
}

// emitDomainRequireActiveLifecycle gates a domain entry on the root state.
// A non-nil relocs sink marks the unlocked entry check, which first performs
// the hidden lifecycle authority gate.
func emitDomainRequireActiveLifecycle(
	e *x64.Emitter,
	rootLocal int32,
	locked bool,
	failAt int,
	relocs *[]tobj.Reloc,
) {
	if relocs != nil {
		emitMemoryRuntimeLifecycleGate(
			e, relocs, func(status runtimeabi.MemoryRuntimeV2StatusCode) {
				emitDomainStatusReturn(e, rootLocal, locked, failAt, status)
			},
		)
	}
	retryAt := len(e.Buf)
	emitDomainLoadRootToRdi(e, rootLocal)
	e.MovEaxFromRdiDisp(linuxX64MemoryRootStateOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleActive))
	activeAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleUninitialized))
	notUninitializedAt := e.JnzRel32()
	emitDomainStatusReturn(e, rootLocal, locked, failAt,
		runtimeabi.MemoryRuntimeV2StatusNotInitialized)
	patchMemoryRuntimeJump(e, notUninitializedAt, len(e.Buf))
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleShutDown))
	notShutDownAt := e.JnzRel32()
	emitDomainStatusReturn(e, rootLocal, locked, failAt,
		runtimeabi.MemoryRuntimeV2StatusShutDown)
	patchMemoryRuntimeJump(e, notShutDownAt, len(e.Buf))
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleShutdownPending))
	notPendingAt := e.JnzRel32()
	emitDomainStatusReturn(e, rootLocal, locked, failAt,
		runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, notPendingAt, len(e.Buf))
	if locked {
		emitDomainStatusReturn(e, rootLocal, true, failAt,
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
	failAt int,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	if failAt != 0 {
		emitDomainFail(e, failAt, status)
		return
	}
	if locked {
		emitWorkerReleaseRegistryLock(e, rootLocal)
	}
	emitDomainReturn(e, failAt, status)
}

// emitDomainReturn leaves with a zero-detail status, or with failAt
// nonzero jumps to the entry epilogue that owns the unwinding.
func emitDomainReturn(
	e *x64.Emitter,
	failAt int,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	if failAt != 0 {
		emitDomainFail(e, failAt, status)
		return
	}
	emitMemoryRuntimeV2Status(e, status)
	e.Leave()
	e.Ret()
}

func emitDomainLockedReturn(
	e *x64.Emitter,
	rootLocal int32,
	failAt int,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	if failAt != 0 {
		emitDomainFail(e, failAt, status)
		return
	}
	emitWorkerReleaseRegistryLock(e, rootLocal)
	emitDomainReturn(e, 0, status)
}

func emitDomainHandleLockedReturn(
	e *x64.Emitter,
	locals domainHandleLocals,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	emitDomainLockedReturn(e, locals.root, locals.failAt, status)
}

// emitDomainLockedOSError packs errno<<32 | OS_ERROR into rax. With failAt
// nonzero the entry epilogue unwinds; otherwise the registry lock is
// released here and the entry returns.
func emitDomainLockedOSError(
	e *x64.Emitter,
	rootLocal int32,
	errnoLocal int32,
	failAt int,
) {
	if failAt != 0 {
		e.MovEaxFromRbpDisp(errnoLocal)
		e.ShlRaxImm8(32)
		e.MovEcxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusOSError))
		e.Emit(0x48, 0x09, 0xc8) // or rax, rcx
		patchMemoryRuntimeJump(e, e.JmpRel32(), failAt)
		return
	}
	emitWorkerReleaseRegistryLock(e, rootLocal)
	emitWorkerPackedOSError(e, errnoLocal, false)
}

// emitDomainPublishState rewrites the state bits of a slot control word and
// keeps its generation.
func emitDomainPublishState(e *x64.Emitter, slotLocal int32, state uint32) {
	emitDomainPublishStateAt(e, slotLocal, state)
}

func emitDomainPublishStateAt(e *x64.Emitter, recordLocal int32, state uint32) {
	e.MovRdiFromRbpDisp(recordLocal)
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.Emit(0x48, 0xc1, 0xe0, 0x20)
	e.Emit(0x48, 0x83, 0xc8, byte(state))
	e.MovMem64RdiDispRax(linuxX64MemoryDomainControlOffset)
}

// emitDomainStoreControl publishes generation<<32 | state into the control
// word of the record named by recordLocal.
func emitDomainStoreControl(
	e *x64.Emitter,
	recordLocal int32,
	generationLocal int32,
	state uint32,
) {
	e.MovRaxFromRbpDisp(generationLocal)
	e.ShlRaxImm8(linuxX64MemoryDomainGenerationShift)
	e.Emit(0x48, 0x83, 0xc8, byte(state))
	e.MovRdiFromRbpDisp(recordLocal)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainControlOffset)
}

// emitDomainSlotAddressToRax computes arena + header + ordinal*slot_bytes.
func emitDomainSlotAddressToRax(e *x64.Emitter, arenaLocal, ordinalLocal int32) {
	e.MovRaxFromRbpDisp(ordinalLocal)
	e.ShlRaxImm8(linuxX64MemoryDomainSlotShift)
	e.AddRaxImm32(linuxX64MemoryDomainHeaderBytes)
	emitDomainMovRdxFromRbp(e, arenaLocal)
	e.AddRaxRdx()
}

// emitDomainAuthoritySlotAddressToRax computes the allocator authority
// record that shares the ordinal of a domain slot.
func emitDomainAuthoritySlotAddressToRax(e *x64.Emitter, rootLocal, ordinalLocal int32) {
	emitDomainLoadRootToRdi(e, rootLocal)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootAllocatorAuthorityArenaOffset)
	emitDomainMovRdxFromRbp(e, ordinalLocal)
	e.ShlRdxImm8(6)
	e.AddRaxRdx()
}

func emitDomainAddHeaderDword(e *x64.Emitter, arenaLocal int32, offset int32, delta int) {
	e.MovRdiFromRbpDisp(arenaLocal)
	e.MovEaxFromRdiDisp(offset)
	if delta >= 0 {
		e.AddEaxImm32(int32(delta))
	} else {
		e.SubEaxImm32(int32(-delta))
	}
	e.MovMem32RdiDispEax(offset)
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
	opcode := byte(0x47) // add qword [rdi+disp8], imm8
	if delta <= 0 {
		opcode = 0x6f // sub qword [rdi+disp8], imm8
	}
	if offset >= 0 && offset < 128 {
		e.Emit(0x48, 0x83, opcode, byte(offset), 0x01)
		return
	}
	e.Emit(0x48, 0x83, opcode+0x40) // mod=10: disp32 form of the same ModRM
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
