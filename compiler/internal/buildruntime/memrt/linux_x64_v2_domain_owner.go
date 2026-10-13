package memrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// domainOwnerClass describes one typed-owner resolver class that the
// standalone linux-x64 provider authenticates through the typed-owner
// directory (tetra.memory.domain-owner-layout.v1). Ordinary classes store
// the row state at 0 and the row generation at 8. The (domain, authority)
// pair lives at the class-specific offsets. The
// PROCESS owner is embedded in the root and is never resolved here. The
// Actor/Task rows use a separate composite and lifecycle resolver.
// Island rows use their distinct 128-byte
// layout and CLOSING state; RESETTING never authorizes domain closure.
type domainOwnerClass struct {
	ordinal         int32
	ownerKind       runtimeabi.MemoryDomainOwnerKindV2
	kind            runtimeabi.MemoryDomainKindV2
	rowCountMax     int32
	domainOffset    int32
	authorityOffset int32
	dynamic         bool
	parentFields    bool
	budget          uint64
	island          bool
	actorTask       bool
}

const (
	domainOwnerRowBytes            = 64
	domainOwnerRowShift            = 6
	domainOwnerRowStateOffset      = 0
	domainOwnerRowGenerationOffset = 8
	// Row states shared by RequestOwnerSlotV1 (OPENING/CLOSING),
	// RuntimeDomainOwnerSlotV1 (INITIALIZING/QUIESCING) and
	// SurfaceDomainOwnerSlotV1 (OPENING/CLOSING).
	domainOwnerRowStateOpening = 1
	domainOwnerRowStateActive  = 2
	domainOwnerRowStateClosing = 3
	// RequestOwnerSlotV1 parent identity fields.
	domainOwnerRequestParentKindOffset       = 16
	domainOwnerRequestParentHandleOffset     = 24
	domainOwnerRequestParentGenerationOffset = 32
)

var domainOwnerClasses = []domainOwnerClass{
	{
		ordinal:         1,
		ownerKind:       runtimeabi.MemoryDomainOwnerRequestV2,
		kind:            runtimeabi.MemoryDomainRequestV2,
		rowCountMax:     65536,
		domainOffset:    48,
		authorityOffset: 56,
		dynamic:         true,
		parentFields:    true,
		budget:          runtimeabi.MemoryDomainBudgetRequestV2,
	},
	{
		ordinal:         3,
		ownerKind:       runtimeabi.MemoryDomainOwnerRuntimeV2,
		kind:            runtimeabi.MemoryDomainExternalV2,
		rowCountMax:     5,
		domainOffset:    16,
		authorityOffset: 24,
	},
	{
		ordinal:         4,
		ownerKind:       runtimeabi.MemoryDomainOwnerSurfaceRenderV2,
		kind:            runtimeabi.MemoryDomainSurfaceRenderV2,
		rowCountMax:     14,
		domainOffset:    16,
		authorityOffset: 24,
		budget:          runtimeabi.MemoryDomainBudgetSurfaceRenderV2,
	},
	{
		ordinal:         5,
		ownerKind:       runtimeabi.MemoryDomainOwnerSurfaceTextV2,
		kind:            runtimeabi.MemoryDomainSurfaceTextV2,
		rowCountMax:     14,
		domainOffset:    32,
		authorityOffset: 40,
		budget:          runtimeabi.MemoryDomainBudgetSurfaceTextV2,
	},
	{
		ordinal:         linuxX64MemoryIslandOwnerClassOrdinal,
		ownerKind:       runtimeabi.MemoryDomainOwnerIslandV2,
		kind:            runtimeabi.MemoryDomainIslandV2,
		rowCountMax:     linuxX64MemoryIslandRowCapacity,
		domainOffset:    32,
		authorityOffset: 40,
		dynamic:         true,
		island:          true,
	},
	{
		ordinal: 0, ownerKind: runtimeabi.MemoryDomainOwnerActorV2,
		kind: runtimeabi.MemoryDomainActorV2, rowCountMax: 4096,
		domainOffset: 464, authorityOffset: 472,
		budget: runtimeabi.MemoryActorBudgetBytesV2, actorTask: true,
	},
	{
		ordinal: 0, ownerKind: runtimeabi.MemoryDomainOwnerTaskV2,
		kind: runtimeabi.MemoryDomainTaskV2, rowCountMax: 4096,
		domainOffset: 464, authorityOffset: 472,
		budget: runtimeabi.MemoryTaskBudgetBytesV2, actorTask: true,
	},
}

func (class domainOwnerClass) rowShift() byte {
	if class.island {
		return 7
	}
	return domainOwnerRowShift
}

func (class domainOwnerClass) rowBytes() int32 {
	if class.actorTask {
		return 896
	}
	return 1 << class.rowShift()
}

func (class domainOwnerClass) closingState() int32 {
	if class.island {
		return 4
	}
	return domainOwnerRowStateClosing
}

func (class domainOwnerClass) ownerKindMask() int32 {
	if class.actorTask {
		return 6
	}
	return 1 << (int32(class.ownerKind) - 1)
}

func (class domainOwnerClass) entryOffset() int32 {
	return linuxX64MemoryRootTypedOwnerDirectoryOffset +
		linuxX64MemoryTypedOwnerDirectoryEntriesOffset +
		class.ordinal*linuxX64MemoryTypedOwnerDirectoryEntryBytes
}

// domainOwnerLocals names the frame slots the typed-owner resolver reads
// and writes. failAt is the epilogue that receives the status in eax.
type domainOwnerLocals struct {
	root                  int32
	ownerKind             int32
	ownerHandle           int32
	ownerGeneration       int32
	domain                int32
	authority             int32
	row                   int32
	parentOwnerKind       int32
	parentOwnerHandle     int32
	parentOwnerGeneration int32
	failAt                int
	closing               bool
	relocs                *[]tobj.Reloc
}

// emitDomainFail loads a zero-detail status word and jumps to the entry
// epilogue, which releases whatever the entry still holds.
func emitDomainFail(
	e *x64.Emitter,
	failAt int,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	emitMemoryRuntimeV2Status(e, status)
	patchMemoryRuntimeJump(e, e.JmpRel32(), failAt)
}

func emitDomainFatal(e *x64.Emitter, code string) {
	emitWorkerFatalDiagnostic(e, code, runtimeabi.MemoryRuntimeV2DomainFatalMessage)
}

func emitDomainDirectoryControlToRdi(e *x64.Emitter, rootLocal int32) {
	emitDomainLoadRootToRdi(e, rootLocal)
	e.AddRdiImm32(
		linuxX64MemoryRootTypedOwnerDirectoryOffset +
			linuxX64MemoryTypedOwnerDirectoryControlOffset,
	)
}

// emitDomainDirectoryOperationAcquire holds one typed-owner directory
// operation: CAS (ACTIVE, p, g) -> (ACTIVE, p+1, g). A directory that is
// QUIESCING or later reports SHUT_DOWN; a saturated count reports BUSY.
func emitDomainDirectoryOperationAcquire(e *x64.Emitter, rootLocal int32, failAt int) {
	emitDomainDirectoryControlToRdi(e, rootLocal)
	retryAt := len(e.Buf)
	e.Emit(0x48, 0x8b, 0x07) // mov rax, [rdi]
	e.MovRcxRax()
	e.Emit(0x83, 0xe1, byte(linuxX64MemoryTypedOwnerDirectoryStateMask)) // and ecx, 3
	e.Emit(0x83, 0xf9, byte(linuxX64MemoryTypedOwnerDirectoryStateActive))
	activeAt := e.JzRel32()
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusShutDown)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
	e.MovRcxRax()
	e.Emit(0x81, 0xe1) // and ecx, imm32
	emitDomainUint32(e, linuxX64MemoryTypedOwnerDirectoryOperationMask)
	e.Emit(0x81, 0xf9) // cmp ecx, imm32
	emitDomainUint32(
		e, linuxX64MemoryTypedOwnerDirectoryOperationMax<<
			linuxX64MemoryTypedOwnerDirectoryOperationShift,
	)
	spaceAt := e.JnzRel32()
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, spaceAt, len(e.Buf))
	e.MovR8Rax()
	e.Emit(0x49, 0x83, 0xc0, 1<<linuxX64MemoryTypedOwnerDirectoryOperationShift)
	e.LockCmpxchgMem64RdiPtrR8()
	heldAt := e.JzRel32()
	e.Emit(0xf3, 0x90) // pause
	patchMemoryRuntimeJump(e, e.JmpRel32(), retryAt)
	patchMemoryRuntimeJump(e, heldAt, len(e.Buf))
}

// emitDomainDirectoryOperationRelease drops one held directory operation.
// A directory that is not ACTIVE or whose count is already zero cannot be
// the one this entry acquired: fatal MEMRT2018.
func emitDomainDirectoryOperationRelease(e *x64.Emitter, rootLocal int32) {
	emitDomainDirectoryControlToRdi(e, rootLocal)
	retryAt := len(e.Buf)
	e.Emit(0x48, 0x8b, 0x07) // mov rax, [rdi]
	e.MovRcxRax()
	e.Emit(0x83, 0xe1, byte(linuxX64MemoryTypedOwnerDirectoryStateMask))
	e.Emit(0x83, 0xf9, byte(linuxX64MemoryTypedOwnerDirectoryStateActive))
	activeAt := e.JzRel32()
	emitDomainFatal(e, runtimeabi.MemoryRuntimeV2DomainDirectoryFatalDiagnosticCode)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
	e.MovRcxRax()
	e.Emit(0x81, 0xe1)
	emitDomainUint32(e, linuxX64MemoryTypedOwnerDirectoryOperationMask)
	e.TestEcxEcx()
	countedAt := e.JnzRel32()
	emitDomainFatal(e, runtimeabi.MemoryRuntimeV2DomainDirectoryFatalDiagnosticCode)
	patchMemoryRuntimeJump(e, countedAt, len(e.Buf))
	e.MovR8Rax()
	e.Emit(0x49, 0x83, 0xe8, 1<<linuxX64MemoryTypedOwnerDirectoryOperationShift)
	e.LockCmpxchgMem64RdiPtrR8()
	releasedAt := e.JzRel32()
	e.Emit(0xf3, 0x90)
	patchMemoryRuntimeJump(e, e.JmpRel32(), retryAt)
	patchMemoryRuntimeJump(e, releasedAt, len(e.Buf))
}

// emitDomainResolveTypedOwner dispatches on owner_kind and authenticates
// the typed owner row named by (owner_kind, owner_handle, owner_generation)
// through its ACTIVE directory entry. The row address is left in
// locals.row. In open mode the row must be OPENING with a zero pair; in
// close mode the row must be CLOSING (or still OPENING for a rollback) and
// its pair must equal the arguments or be zero.
func emitDomainResolveTypedOwner(e *x64.Emitter, locals domainOwnerLocals) {
	e.MovRaxFromRbpDisp(locals.ownerKind)
	classAts := make([]int, len(domainOwnerClasses))
	for index, class := range domainOwnerClasses {
		e.CmpRaxImm32(int32(class.ownerKind))
		classAts[index] = e.JzRel32()
	}
	emitDomainFail(e, locals.failAt, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	doneAts := make([]int, len(domainOwnerClasses))
	for index, class := range domainOwnerClasses {
		patchMemoryRuntimeJump(e, classAts[index], len(e.Buf))
		if class.actorTask {
			emitDomainResolveActorTaskOwner(e, class, locals)
		} else {
			emitDomainResolveOwnerEntry(e, class, locals)
			emitDomainResolveOwnerRow(e, class, locals)
		}
		doneAts[index] = e.JmpRel32()
	}
	for _, at := range doneAts {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
}

// emitDomainResolveOwnerEntry validates the directory entry of one class
// and computes the authoritative row address into locals.row.
func emitDomainResolveOwnerEntry(
	e *x64.Emitter,
	class domainOwnerClass,
	locals domainOwnerLocals,
) {
	emitDomainLoadRootToRdi(e, locals.root)
	e.MovRaxFromRdiDisp(
		linuxX64MemoryRootTypedOwnerDirectoryOffset +
			linuxX64MemoryTypedOwnerDirectoryBoundMaskOffset,
	)
	e.Emit(0x48, 0xc1, 0xe8, byte(class.ordinal)) // shr rax, ordinal
	e.Emit(0xa8, 0x01)                            // test al, 1
	var staleAts []int
	staleAts = append(staleAts, e.JzRel32())
	e.AddRdiImm32(class.entryOffset())
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedOwnerEntryControlOffset)
	e.Emit(0x83, 0xe0, byte(linuxX64MemoryTypedOwnerEntryStateMask)) // and eax, 7
	e.CmpEaxImm32(int32(linuxX64MemoryTypedOwnerEntryStateActive))
	staleAts = append(staleAts, e.JnzRel32())
	for _, field := range []struct {
		offset int32
		value  int32
	}{
		{linuxX64MemoryTypedOwnerEntryResolverClassOffset, class.ordinal + 1},
		{linuxX64MemoryTypedOwnerEntryOwnerKindMaskOffset, class.ownerKindMask()},
		{linuxX64MemoryTypedOwnerEntryRowBytesOffset, class.rowBytes()},
		{linuxX64MemoryTypedOwnerEntryStateOffsetOffset, domainOwnerRowStateOffset},
		{linuxX64MemoryTypedOwnerEntryGenerationOffsetOffset,
			domainOwnerRowGenerationOffset},
		{linuxX64MemoryTypedOwnerEntryDomainOffsetOffset, class.domainOffset},
		{linuxX64MemoryTypedOwnerEntryAuthorityOffsetOffset, class.authorityOffset},
		{linuxX64MemoryTypedOwnerEntryResolverProfileOffset, class.ordinal + 1},
	} {
		emitDomainCmpDwordAtRdi(e, field.offset, field.value)
		staleAts = append(staleAts, e.JnzRel32())
	}
	e.MovRdxFromRdiDisp(linuxX64MemoryTypedOwnerEntryArenaBaseOffset)
	e.Emit(0x48, 0x85, 0xd2) // test rdx, rdx
	staleAts = append(staleAts, e.JzRel32())
	e.Emit(0xf6, 0xc2, 0x07) // test dl, 7
	staleAts = append(staleAts, e.JnzRel32())
	e.MovEaxFromRdiDisp(linuxX64MemoryTypedOwnerEntryRowCountOffset)
	e.TestEaxEax()
	staleAts = append(staleAts, e.JzRel32())
	e.CmpEaxImm32(class.rowCountMax)
	staleAts = append(staleAts, e.JaRel32())
	e.MovEcxEax()
	e.Emit(0xc1, 0xe1, class.rowShift()) // shl ecx, row shift
	e.Emit(0x3b, 0x8f)                   // cmp ecx, [rdi+disp32]
	emitDomainUint32(e, uint32(linuxX64MemoryTypedOwnerEntryArenaBytesOffset))
	staleAts = append(staleAts, e.JnzRel32())
	e.Emit(0x48, 0x8b, 0x8f) // mov rcx, [rdi+disp32]
	emitDomainUint32(e, uint32(linuxX64MemoryTypedOwnerEntryArenaGenerationOffset))
	e.TestRcxRcx()
	staleAts = append(staleAts, e.JzRel32())
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedOwnerEntryLayoutDigestOffset)
	for word := 1; word < 4; word++ {
		e.Emit(0x48, 0x0b, 0x87) // or rax, [rdi+disp32]
		emitDomainUint32(
			e, uint32(linuxX64MemoryTypedOwnerEntryLayoutDigestOffset+word*8),
		)
	}
	e.TestRaxRax()
	staleAts = append(staleAts, e.JzRel32())
	if class.island {
		staleAts = append(staleAts, emitDomainIslandEntryChecks(e, locals)...)
	}

	e.MovRaxFromRbpDisp(locals.ownerHandle)
	e.Emit(0x48, 0x83, 0xe8, 0x01) // sub rax, 1
	e.MovR8dFromRdiDisp(linuxX64MemoryTypedOwnerEntryRowCountOffset)
	e.CmpRaxR8()
	rangeAt := emitWorkerJbRel32(e)
	emitDomainFail(e, locals.failAt, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, rangeAt, len(e.Buf))
	e.ShlRaxImm8(class.rowShift())
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(locals.row)
	if class.dynamic {
		// MemoryDynamicOwnerArenaHeaderV1 precedes the rows; its arena
		// generation must still equal the directory entry generation.
		e.Emit(0x48, 0x8b, 0x82) // mov rax, [rdx+disp32]
		headerDisp := int32(linuxX64MemoryDynamicOwnerHeaderArenaGenerationOffset) -
			int32(linuxX64MemoryDynamicOwnerHeaderBytes)
		emitDomainUint32(e, uint32(headerDisp))
		e.Emit(0x48, 0x39, 0xc8) // cmp rax, rcx
		staleAts = append(staleAts, e.JnzRel32())
	}
	validAt := e.JmpRel32()
	for _, at := range staleAts {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	emitDomainFail(e, locals.failAt, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, validAt, len(e.Buf))
}

// emitDomainResolveOwnerRow authenticates the row phase, generation and
// pair for the requested mode.
func emitDomainResolveOwnerRow(
	e *x64.Emitter,
	class domainOwnerClass,
	locals domainOwnerLocals,
) {
	e.MovRdiFromRbpDisp(locals.row)
	e.MovEaxFromRdiDisp(domainOwnerRowStateOffset)
	if locals.closing {
		e.CmpEaxImm32(class.closingState())
		closingAt := e.JzRel32()
		e.CmpEaxImm32(domainOwnerRowStateOpening)
		rollbackAt := e.JzRel32()
		e.CmpEaxImm32(domainOwnerRowStateActive)
		notActiveAt := e.JnzRel32()
		emitDomainFail(e, locals.failAt, runtimeabi.MemoryRuntimeV2StatusBusy)
		patchMemoryRuntimeJump(e, notActiveAt, len(e.Buf))
		emitDomainFail(e, locals.failAt, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, closingAt, len(e.Buf))
		patchMemoryRuntimeJump(e, rollbackAt, len(e.Buf))
	} else {
		e.CmpEaxImm32(domainOwnerRowStateOpening)
		openingAt := e.JzRel32()
		emitDomainFail(e, locals.failAt, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, openingAt, len(e.Buf))
	}
	e.MovRaxFromRdiDisp(domainOwnerRowGenerationOffset)
	emitDomainMovRdxFromRbp(e, locals.ownerGeneration)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	generationAt := e.JzRel32()
	if locals.closing {
		emitDomainFatal(e, runtimeabi.MemoryRuntimeV2DomainCloseOwnerFatalDiagnosticCode)
	} else {
		emitDomainFail(e, locals.failAt, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	}
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
	if class.island {
		emitDomainIslandRowChecks(e, locals)
	}
	emitDomainOwnerPairAndParent(e, class, locals)
}

func emitDomainOwnerPairAndParent(
	e *x64.Emitter, class domainOwnerClass, locals domainOwnerLocals,
) {
	if locals.closing {
		e.MovRaxFromRdiDisp(class.domainOffset)
		emitDomainMovRdxFromRbp(e, locals.domain)
		e.Emit(0x48, 0x39, 0xd0)
		pairAt := e.JzRel32()
		e.TestRaxRax()
		boundAt := e.JnzRel32()
		emitDomainCmpQwordZeroAtRdi(e, class.authorityOffset)
		zeroAt := e.JzRel32()
		patchMemoryRuntimeJump(e, boundAt, len(e.Buf))
		emitDomainFatal(e, runtimeabi.MemoryRuntimeV2DomainCloseOwnerFatalDiagnosticCode)
		patchMemoryRuntimeJump(e, pairAt, len(e.Buf))
		e.MovRaxFromRdiDisp(class.authorityOffset)
		emitDomainMovRdxFromRbp(e, locals.authority)
		e.Emit(0x48, 0x39, 0xd0)
		authorityAt := e.JzRel32()
		emitDomainFatal(e, runtimeabi.MemoryRuntimeV2DomainCloseOwnerFatalDiagnosticCode)
		patchMemoryRuntimeJump(e, authorityAt, len(e.Buf))
		patchMemoryRuntimeJump(e, zeroAt, len(e.Buf))
		return
	}
	emitDomainCmpQwordZeroAtRdi(e, class.domainOffset)
	domainFreeAt := e.JzRel32()
	emitDomainFail(e, locals.failAt, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, domainFreeAt, len(e.Buf))
	emitDomainCmpQwordZeroAtRdi(e, class.authorityOffset)
	authorityFreeAt := e.JzRel32()
	emitDomainFail(e, locals.failAt, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, authorityFreeAt, len(e.Buf))
	if class.parentFields {
		for _, field := range []struct {
			offset int32
			local  int32
		}{
			{domainOwnerRequestParentKindOffset, locals.parentOwnerKind},
			{domainOwnerRequestParentHandleOffset, locals.parentOwnerHandle},
			{domainOwnerRequestParentGenerationOffset, locals.parentOwnerGeneration},
		} {
			e.MovRaxFromRdiDisp(field.offset)
			e.MovMem64RbpDispRax(field.local)
		}
		return
	}
	e.MovEaxImm32(uint32(runtimeabi.MemoryDomainOwnerProcessV2))
	e.MovMem64RbpDispRax(locals.parentOwnerKind)
	e.XorEaxEax()
	e.MovMem64RbpDispRax(locals.parentOwnerHandle)
	e.MovMem64RbpDispRax(locals.parentOwnerGeneration)
}

// emitDomainRecordOwnerPair publishes the issued (domain, authority) pair
// into the typed owner row after a successful open.
func emitDomainRecordOwnerPair(
	e *x64.Emitter,
	ownerKindLocal, rowLocal, domainLocal, authorityLocal int32,
) {
	e.MovRaxFromRbpDisp(ownerKindLocal)
	classAts := make([]int, len(domainOwnerClasses))
	for index, class := range domainOwnerClasses {
		e.CmpRaxImm32(int32(class.ownerKind))
		classAts[index] = e.JzRel32()
	}
	doneAts := make([]int, 0, len(domainOwnerClasses)+1)
	doneAts = append(doneAts, e.JmpRel32())
	for index, class := range domainOwnerClasses {
		patchMemoryRuntimeJump(e, classAts[index], len(e.Buf))
		e.MovRdiFromRbpDisp(rowLocal)
		e.MovRaxFromRbpDisp(domainLocal)
		e.MovMem64RdiDispRax(class.domainOffset)
		e.MovRaxFromRbpDisp(authorityLocal)
		e.MovMem64RdiDispRax(class.authorityOffset)
		doneAts = append(doneAts, e.JmpRel32())
	}
	for _, at := range doneAts {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
}

// emitDomainClearOwnerPair zeroes the pair of the typed owner row after a
// successful close so the row can be retired by its owner runtime.
func emitDomainClearOwnerPair(e *x64.Emitter, ownerKindLocal, rowLocal int32) {
	e.MovRaxFromRbpDisp(ownerKindLocal)
	classAts := make([]int, len(domainOwnerClasses))
	for index, class := range domainOwnerClasses {
		e.CmpRaxImm32(int32(class.ownerKind))
		classAts[index] = e.JzRel32()
	}
	doneAts := make([]int, 0, len(domainOwnerClasses)+1)
	doneAts = append(doneAts, e.JmpRel32())
	for index, class := range domainOwnerClasses {
		patchMemoryRuntimeJump(e, classAts[index], len(e.Buf))
		e.MovRdiFromRbpDisp(rowLocal)
		e.XorEaxEax()
		e.MovMem64RdiDispRax(class.authorityOffset)
		e.MovMem64RdiDispRax(class.domainOffset)
		doneAts = append(doneAts, e.JmpRel32())
	}
	for _, at := range doneAts {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
}

func emitDomainCmpDwordAtRdi(e *x64.Emitter, offset int32, value int32) {
	e.Emit(0x81, 0xbf) // cmp dword [rdi+disp32], imm32
	emitDomainUint32(e, uint32(offset))
	emitDomainUint32(e, uint32(value))
}

func emitDomainCmpQwordZeroAtRdi(e *x64.Emitter, offset int32) {
	e.Emit(0x48, 0x83, 0xbf) // cmp qword [rdi+disp32], imm8
	emitDomainUint32(e, uint32(offset))
	e.Emit(0x00)
}

// emitDomainParentPinAcquire increments the operation pin count of the
// parent slot unless the transfer lock (bit 63) is held, in which case the
// entry reports BUSY.
func emitDomainParentPinAcquire(e *x64.Emitter, parentSlotLocal int32, failAt int) {
	e.MovRdiFromRbpDisp(parentSlotLocal)
	e.AddRdiImm32(linuxX64MemoryDomainOperationPinsOffset)
	retryAt := len(e.Buf)
	e.Emit(0x48, 0x8b, 0x07) // mov rax, [rdi]
	e.MovRcxRax()
	e.Emit(0x48, 0xc1, 0xe9, 0x3f) // shr rcx, 63
	e.TestRcxRcx()
	unlockedAt := e.JzRel32()
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, unlockedAt, len(e.Buf))
	e.MovR8Rax()
	e.Emit(0x49, 0x83, 0xc0, 0x01) // add r8, 1
	e.LockCmpxchgMem64RdiPtrR8()
	pinnedAt := e.JzRel32()
	e.Emit(0xf3, 0x90)
	patchMemoryRuntimeJump(e, e.JmpRel32(), retryAt)
	patchMemoryRuntimeJump(e, pinnedAt, len(e.Buf))
}

func emitDomainParentPinRelease(e *x64.Emitter, parentSlotLocal int32) {
	e.MovRdiFromRbpDisp(parentSlotLocal)
	e.AddRdiImm32(linuxX64MemoryDomainOperationPinsOffset)
	e.Emit(0xf0, 0x48, 0x83, 0x2f, 0x01) // lock sub qword [rdi], 1
}

func emitDomainUint32(e *x64.Emitter, value uint32) {
	e.Emit(byte(value), byte(value>>8), byte(value>>16), byte(value>>24))
}
