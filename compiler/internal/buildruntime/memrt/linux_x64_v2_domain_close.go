package memrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// Successor domain_close frame: domain (rdi), authority (rsi), owner_kind
// (rdx), owner_handle (rcx), owner_generation (r8) -> status.
const (
	domainCloseLocalDomain          int32 = -8
	domainCloseLocalAuthority             = -16
	domainCloseLocalOwnerKind             = -24
	domainCloseLocalOwnerHandle           = -32
	domainCloseLocalOwnerGeneration       = -40
	domainCloseLocalRoot                  = -48
	domainCloseLocalArena                 = -56
	domainCloseLocalSlot                  = -64
	domainCloseLocalOrdinal               = -72
	domainCloseLocalAuthoritySlot         = -80
	domainCloseLocalParent                = -88
	domainCloseLocalParentSlot            = -96
	domainCloseLocalParentOrdinal         = -104
	domainCloseLocalStatus                = -112
	domainCloseLocalHeld                  = -120
	domainCloseLocalLocked                = -128
	domainCloseLocalOwnerRow              = -136
	domainCloseFrameBytes                 = domainActorFrameBytes
)

// emitMemoryRuntimeDomainCloseV2 implements the successor domain_close:
// lifecycle gate, argument shape, a held directory operation, the
// registry lock, then the authenticated typed owner row in its CLOSING (or
// rolled-back OPENING) phase and the exact pair and typed owner of the slot
// (mismatch is fatal MEMRT2016), close-first publication of
// CLOSING, the BUSY and DOMAIN_NOT_EMPTY admissions that keep CLOSING, and
// the checked release of the parent, root and arena counts (violations are
// fatal MEMRT2017).
func emitMemoryRuntimeDomainCloseV2(e *x64.Emitter) []tobj.Reloc {
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(domainCloseFrameBytes)
	e.MovMem64RbpDispRdi(domainCloseLocalDomain)
	e.MovMem64RbpDispRsi(domainCloseLocalAuthority)
	e.MovMem64RbpDispRdx(domainCloseLocalOwnerKind)
	e.MovMem64RbpDispRcx(domainCloseLocalOwnerHandle)
	e.MovMem64RbpDispR8(domainCloseLocalOwnerGeneration)
	e.XorEaxEax()
	for _, local := range []int32{
		domainCloseLocalStatus, domainCloseLocalHeld, domainCloseLocalLocked,
		domainCloseLocalOwnerRow, domainCloseLocalParentSlot,
	} {
		e.MovMem64RbpDispRax(local)
	}
	relocs := []tobj.Reloc{{
		Kind: tobj.RelocDataDisp32, At: uint32(emitLinuxX64MemoryRootAddress(e)),
	}}
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(domainCloseLocalRoot)
	bodyAt := e.JmpRel32()
	failAt := len(e.Buf)
	emitDomainCloseEpilogue(e)
	patchMemoryRuntimeJump(e, bodyAt, len(e.Buf))

	emitMemoryRuntimeLifecycleGate(
		e, &relocs, func(status runtimeabi.MemoryRuntimeV2StatusCode) {
			emitDomainFail(e, failAt, status)
		},
	)
	emitDomainCloseValidateInputs(e, failAt)
	emitDomainRequireActiveLifecycle(e, domainCloseLocalRoot, false, failAt, nil)
	emitDomainDirectoryOperationAcquire(e, domainCloseLocalRoot, failAt)
	emitDomainSetFlag(e, domainCloseLocalHeld)
	emitWorkerAcquireRegistryLock(e, domainCloseLocalRoot)
	emitDomainSetFlag(e, domainCloseLocalLocked)
	emitDomainRequireActiveLifecycle(e, domainCloseLocalRoot, true, failAt, nil)
	// Pair authentication and clearing share this lock. Another close must
	// never observe the two-word owner pair halfway through its zeroing.
	emitDomainResolveTypedOwner(e, domainOwnerLocals{
		root:            domainCloseLocalRoot,
		ownerKind:       domainCloseLocalOwnerKind,
		ownerHandle:     domainCloseLocalOwnerHandle,
		ownerGeneration: domainCloseLocalOwnerGeneration,
		domain:          domainCloseLocalDomain,
		authority:       domainCloseLocalAuthority,
		row:             domainCloseLocalOwnerRow,
		failAt:          failAt,
		closing:         true,
		relocs:          &relocs,
	})
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle:       domainCloseLocalDomain,
		root:         domainCloseLocalRoot,
		arena:        domainCloseLocalArena,
		slot:         domainCloseLocalSlot,
		ordinal:      domainCloseLocalOrdinal,
		failAt:       failAt,
		allowClosing: true,
	})
	emitDomainCloseAuthenticate(e, failAt)
	emitDomainCloseAdmit(e, failAt)
	emitDomainCloseCheckParent(e)
	emitDomainCommitClose(e)
	emitDomainClearOwnerPair(e, domainCloseLocalOwnerKind, domainCloseLocalOwnerRow)
	emitWorkerReleaseRegistryLock(e, domainCloseLocalRoot)
	emitDomainClearFlag(e, domainCloseLocalLocked)
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusOK)
	return relocs
}

func emitDomainCloseEpilogue(e *x64.Emitter) {
	e.MovMem64RbpDispRax(domainCloseLocalStatus)
	e.MovRaxFromRbpDisp(domainCloseLocalLocked)
	e.TestRaxRax()
	unlockedAt := e.JzRel32()
	emitWorkerReleaseRegistryLock(e, domainCloseLocalRoot)
	patchMemoryRuntimeJump(e, unlockedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainCloseLocalHeld)
	e.TestRaxRax()
	releasedAt := e.JzRel32()
	emitDomainDirectoryOperationRelease(e, domainCloseLocalRoot)
	patchMemoryRuntimeJump(e, releasedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainCloseLocalStatus)
	e.Leave()
	e.Ret()
}

func emitDomainCloseValidateInputs(e *x64.Emitter, failAt int) {
	for _, local := range []int32{
		domainCloseLocalDomain, domainCloseLocalAuthority,
		domainCloseLocalOwnerHandle, domainCloseLocalOwnerGeneration,
	} {
		e.MovRaxFromRbpDisp(local)
		e.TestRaxRax()
		nonzeroAt := e.JnzRel32()
		emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
		patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	}
	e.MovRaxFromRbpDisp(domainCloseLocalDomain)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	notProcessAt := e.JnzRel32()
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, notProcessAt, len(e.Buf))
}

// emitDomainCloseAuthenticate requires the ACTIVE authority record bound
// to the domain (else STALE_HANDLE) and then the exact authority and typed
// owner recorded in the slot; any disagreement is fatal MEMRT2016.
func emitDomainCloseAuthenticate(e *x64.Emitter, failAt int) {
	emitDomainCloseAuthenticateWithOwnerFailure(e, failAt, func() {
		emitDomainFatal(e, runtimeabi.MemoryRuntimeV2DomainCloseOwnerFatalDiagnosticCode)
	})
}

// Capability operations must release their valid operation pin before their
// own fatal diagnostic. Domain close retains its original MEMRT2016 suffix.
func emitDomainCloseAuthenticateWithOwnerFailure(e *x64.Emitter, failAt int, ownerFailure func()) {
	emitDomainAuthoritySlotAddressToRax(e, domainCloseLocalRoot, domainCloseLocalOrdinal)
	e.MovMem64RbpDispRax(domainCloseLocalAuthoritySlot)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryAllocatorAuthorityControlOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryAllocatorAuthorityStateActive))
	activeAt := e.JzRel32()
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryAllocatorAuthorityDomainHandleOffset)
	emitDomainMovRdxFromRbp(e, domainCloseLocalDomain)
	e.Emit(0x48, 0x39, 0xd0)
	boundAt := e.JzRel32()
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, boundAt, len(e.Buf))
	invalid := emitAllocatorAuthorityIdentityChecks(
		e, domainCloseLocalRoot, domainCloseLocalAuthority,
	)
	validAt := e.JmpRel32()
	for _, at := range invalid {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, validAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryAllocatorAuthorityControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20) // shr rax, 32
	e.Emit(0x48, 0xc1, 0xe0, 0x20) // shl rax, 32
	emitDomainMovRdxFromRbp(e, domainCloseLocalOrdinal)
	e.AddRdxImm32(1)
	e.Emit(0x48, 0x09, 0xd0) // or rax, rdx
	emitDomainMovRdxFromRbp(e, domainCloseLocalAuthority)
	e.Emit(0x48, 0x39, 0xd0)
	var fatalAts []int
	fatalAts = append(fatalAts, e.JnzRel32())
	e.MovRdiFromRbpDisp(domainCloseLocalSlot)
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainKindOwnerOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20) // shr rax, 32
	emitDomainMovRdxFromRbp(e, domainCloseLocalOwnerKind)
	e.Emit(0x48, 0x39, 0xd0)
	fatalAts = append(fatalAts, e.JnzRel32())
	for _, field := range []struct {
		offset int32
		local  int32
	}{
		{linuxX64MemoryDomainOwnerHandleOffset, domainCloseLocalOwnerHandle},
		{linuxX64MemoryDomainOwnerGenerationOffset, domainCloseLocalOwnerGeneration},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		emitDomainMovRdxFromRbp(e, field.local)
		e.Emit(0x48, 0x39, 0xd0)
		fatalAts = append(fatalAts, e.JnzRel32())
	}
	matchedAt := e.JmpRel32()
	for _, at := range fatalAts {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	ownerFailure()
	patchMemoryRuntimeJump(e, matchedAt, len(e.Buf))
}

// emitDomainCloseAdmit publishes CLOSING first (a CLOSING slot keeps its
// state), then rejects held pins with BUSY and live blocks, bytes, remote
// pending drops or children with DOMAIN_NOT_EMPTY.
func emitDomainCloseAdmit(e *x64.Emitter, failAt int) {
	e.MovRdiFromRbpDisp(domainCloseLocalSlot)
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainControlOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryDomainStateClosing))
	closingAt := e.JzRel32()
	emitDomainPublishState(e, domainCloseLocalSlot, linuxX64MemoryDomainStateClosing)
	patchMemoryRuntimeJump(e, closingAt, len(e.Buf))
	e.MovRdiFromRbpDisp(domainCloseLocalSlot)
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainOperationPinsOffset)
	e.TestRaxRax()
	noPinsAt := e.JzRel32()
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, noPinsAt, len(e.Buf))
	for _, offset := range []int32{
		linuxX64MemoryDomainLiveBlocksOffset,
		linuxX64MemoryDomainLiveBytesOffset,
		linuxX64MemoryDomainRemotePendingOffset,
		linuxX64MemoryDomainChildCountOffset,
	} {
		e.MovRdiFromRbpDisp(domainCloseLocalSlot)
		e.MovRaxFromRdiDisp(offset)
		e.TestRaxRax()
		emptyAt := e.JzRel32()
		emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty)
		patchMemoryRuntimeJump(e, emptyAt, len(e.Buf))
	}
}

// emitDomainCloseCheckParent resolves the parent recorded at open and
// proves that every release decrement is well formed: the parent still
// carries the same generation (OPEN or CLOSING) with a nonzero child
// count, its ACTIVE authority equals the recorded parent authority, and the
// root nonprocess and arena live counts are nonzero. A violation is fatal
// MEMRT2017 because the accounting can no longer be trusted.
func emitDomainCloseCheckParent(e *x64.Emitter) {
	var fatalAts []int
	e.MovRdiFromRbpDisp(domainCloseLocalSlot)
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainParentOffset)
	e.MovMem64RbpDispRax(domainCloseLocalParent)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0)
	processAt := e.JzRel32()

	e.MovEdxEax()
	e.TestEdxEdx()
	fatalAts = append(fatalAts, e.JzRel32())
	e.Emit(0x83, 0xea, 0x01) // sub edx, 1
	e.MovRaxRdx()
	e.MovMem64RbpDispRax(domainCloseLocalParentOrdinal)
	e.MovRdiFromRbpDisp(domainCloseLocalArena)
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderVirginCursorOffset)
	e.CmpRdxRax()
	fatalAts = append(fatalAts, e.JaeRel32())
	emitDomainSlotAddressToRax(e, domainCloseLocalArena, domainCloseLocalParentOrdinal)
	e.MovMem64RbpDispRax(domainCloseLocalParentSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainHandleOffset)
	emitDomainMovRdxFromRbp(e, domainCloseLocalParent)
	e.Emit(0x48, 0x39, 0xd0)
	fatalAts = append(fatalAts, e.JnzRel32())
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainControlOffset)
	e.MovRcxRax()
	e.Emit(0x48, 0xc1, 0xe9, 0x20) // shr rcx, 32
	e.Emit(0x48, 0xc1, 0xea, 0x20) // shr rdx, 32
	e.Emit(0x48, 0x39, 0xd1)       // cmp rcx, rdx
	fatalAts = append(fatalAts, e.JnzRel32())
	e.CmpEaxImm32(int32(linuxX64MemoryDomainStateOpen))
	parentOpenAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemoryDomainStateClosing))
	fatalAts = append(fatalAts, e.JnzRel32())
	patchMemoryRuntimeJump(e, parentOpenAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainChildCountOffset)
	e.TestRaxRax()
	fatalAts = append(fatalAts, e.JzRel32())
	emitDomainAuthoritySlotAddressToRax(e, domainCloseLocalRoot, domainCloseLocalParentOrdinal)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryAllocatorAuthorityControlOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryAllocatorAuthorityStateActive))
	fatalAts = append(fatalAts, e.JnzRel32())
	e.MovRaxFromRdiDisp(linuxX64MemoryAllocatorAuthorityControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.Emit(0x48, 0xc1, 0xe0, 0x20)
	emitDomainMovRdxFromRbp(e, domainCloseLocalParentOrdinal)
	e.AddRdxImm32(1)
	e.Emit(0x48, 0x09, 0xc2) // or rdx, rax
	parentReadyAt := e.JmpRel32()

	patchMemoryRuntimeJump(e, processAt, len(e.Buf))
	e.XorEaxEax()
	e.MovMem64RbpDispRax(domainCloseLocalParentSlot)
	emitDomainLoadRootToRdi(e, domainCloseLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootProcessAllocatorAuthorityOffset)
	patchMemoryRuntimeJump(e, parentReadyAt, len(e.Buf))
	e.MovRdiFromRbpDisp(domainCloseLocalSlot)
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainParentAuthorityOffset)
	e.Emit(0x48, 0x39, 0xd0)
	fatalAts = append(fatalAts, e.JnzRel32())
	emitDomainLoadRootToRdi(e, domainCloseLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootNonprocessCountOffset)
	e.TestRaxRax()
	fatalAts = append(fatalAts, e.JzRel32())
	e.MovRdiFromRbpDisp(domainCloseLocalArena)
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderLiveSlotCountOffset)
	e.TestEaxEax()
	fatalAts = append(fatalAts, e.JzRel32())
	consistentAt := e.JmpRel32()
	for _, at := range fatalAts {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	emitDomainFatal(e, runtimeabi.MemoryRuntimeV2DomainCloseAccountingFatalDiagnosticCode)
	patchMemoryRuntimeJump(e, consistentAt, len(e.Buf))
}
