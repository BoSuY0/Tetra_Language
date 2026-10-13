package memrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// Successor domain_open frame. The SysV arguments are parent_domain (rdi),
// parent_authority (rsi), kind (rdx), owner_kind (rcx), owner_handle (r8),
// owner_generation (r9), budget ([rbp+16]) and out16 ([rbp+24]). The
// status word is returned in rax; the (domain, authority) pair is written
// to out16 on success and zeroed on every failure that reaches out16.
const (
	domainOpenLocalParent                 int32 = -8
	domainOpenLocalParentAuthority              = -16
	domainOpenLocalKind                         = -24
	domainOpenLocalOwnerKind                    = -32
	domainOpenLocalOwnerHandle                  = -40
	domainOpenLocalOwnerGeneration              = -48
	domainOpenLocalBudget                       = -56
	domainOpenLocalOut                          = -64
	domainOpenLocalRoot                         = -72
	domainOpenLocalArena                        = -80
	domainOpenLocalSlot                         = -88
	domainOpenLocalHandle                       = -96
	domainOpenLocalOrdinal                      = -104
	domainOpenLocalGeneration                   = -112
	domainOpenLocalParentSlot                   = -120
	domainOpenLocalParentOrdinal                = -128
	domainOpenLocalParentAuthorityCurrent       = -136
	domainOpenLocalAuthoritySlot                = -144
	domainOpenLocalErrno                        = -152
	domainOpenLocalStatus                       = -160
	domainOpenLocalOutValid                     = -168
	domainOpenLocalHeld                         = -176
	domainOpenLocalPinned                       = -184
	domainOpenLocalLocked                       = -192
	domainOpenLocalOwnerRow                     = -200
	domainOpenLocalParentOwnerKind              = -208
	domainOpenLocalParentOwnerHandle            = -216
	domainOpenLocalParentOwnerGeneration        = -224
	domainOpenLocalAuthority                    = -232
	domainOpenFrameBytes                        = domainActorFrameBytes
	domainOpenStackBudget                       = 16
	domainOpenStackOut                          = 24
)

// emitMemoryRuntimeDomainOpenV2 implements the successor domain_open
// (tetra.memory.domain-owner-layout.v1): lifecycle gate first, exact
// kind/owner pair with the fixed budget, a held directory operation, the
// authenticated typed owner row, the checked parent pair with a parent
// pin, then the registry-locked slot issue. Every failure after out16 is
// validated zeroes the 16 output bytes and rolls back what was held.
func emitMemoryRuntimeDomainOpenV2(e *x64.Emitter) []tobj.Reloc {
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(domainOpenFrameBytes)
	e.MovMem64RbpDispRdi(domainOpenLocalParent)
	e.MovMem64RbpDispRsi(domainOpenLocalParentAuthority)
	e.MovMem64RbpDispRdx(domainOpenLocalKind)
	e.MovMem64RbpDispRcx(domainOpenLocalOwnerKind)
	e.MovMem64RbpDispR8(domainOpenLocalOwnerHandle)
	e.MovMem64RbpDispR9(domainOpenLocalOwnerGeneration)
	e.MovRaxFromRbpDisp(domainOpenStackBudget)
	e.MovMem64RbpDispRax(domainOpenLocalBudget)
	e.MovRaxFromRbpDisp(domainOpenStackOut)
	e.MovMem64RbpDispRax(domainOpenLocalOut)
	e.XorEaxEax()
	for _, local := range []int32{
		domainOpenLocalStatus, domainOpenLocalOutValid, domainOpenLocalHeld,
		domainOpenLocalPinned, domainOpenLocalLocked, domainOpenLocalParentSlot,
		domainOpenLocalOwnerRow,
	} {
		e.MovMem64RbpDispRax(local)
	}
	relocs := []tobj.Reloc{{
		Kind: tobj.RelocDataDisp32, At: uint32(emitLinuxX64MemoryRootAddress(e)),
	}}
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(domainOpenLocalRoot)
	bodyAt := e.JmpRel32()
	failAt := len(e.Buf)
	emitDomainOpenEpilogue(e)
	patchMemoryRuntimeJump(e, bodyAt, len(e.Buf))

	emitMemoryRuntimeLifecycleGate(
		e, &relocs, func(status runtimeabi.MemoryRuntimeV2StatusCode) {
			if status == runtimeabi.MemoryRuntimeV2StatusShutDown {
				emitDomainOpenRequireOut(e, failAt)
			}
			emitDomainFail(e, failAt, status)
		},
	)
	emitDomainOpenRequireOut(e, failAt)
	emitDomainRequireActiveLifecycle(e, domainOpenLocalRoot, false, failAt, nil)
	emitDomainOpenValidateInputs(e, failAt)
	emitDomainDirectoryOperationAcquire(e, domainOpenLocalRoot, failAt)
	emitDomainSetFlag(e, domainOpenLocalHeld)
	ownerLocals := domainOwnerLocals{
		root:                  domainOpenLocalRoot,
		ownerKind:             domainOpenLocalOwnerKind,
		ownerHandle:           domainOpenLocalOwnerHandle,
		ownerGeneration:       domainOpenLocalOwnerGeneration,
		row:                   domainOpenLocalOwnerRow,
		parentOwnerKind:       domainOpenLocalParentOwnerKind,
		parentOwnerHandle:     domainOpenLocalParentOwnerHandle,
		parentOwnerGeneration: domainOpenLocalParentOwnerGeneration,
		failAt:                failAt,
		relocs:                &relocs,
	}
	emitWorkerAcquireRegistryLock(e, domainOpenLocalRoot)
	emitDomainSetFlag(e, domainOpenLocalLocked)
	emitDomainRequireActiveLifecycle(e, domainOpenLocalRoot, true, failAt, nil)
	// Resolve the owner and its complete pair only under the registry lock.
	// Two openers cannot both observe an unbound row and issue separate domains.
	emitDomainResolveTypedOwner(e, ownerLocals)
	emitDomainOpenResolveParent(e, failAt)
	emitDomainEnsureArena(e, failAt)
	emitDomainReserveSlot(e, failAt)
	emitDomainPrepareOpenIdentity(e)
	emitDomainCommitOpen(e)
	emitDomainOpenPublishPair(e)
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusOK)
	return relocs
}

func emitDomainSetFlag(e *x64.Emitter, local int32) {
	e.MovEaxImm32(1)
	e.MovMem64RbpDispRax(local)
}

func emitDomainClearFlag(e *x64.Emitter, local int32) {
	e.XorEaxEax()
	e.MovMem64RbpDispRax(local)
}

// emitDomainOpenEpilogue receives the status word in rax and unwinds in
// reverse acquisition order: registry lock, parent pin, directory
// operation, then the out16 zero fill for a failed open.
func emitDomainOpenEpilogue(e *x64.Emitter) {
	e.MovMem64RbpDispRax(domainOpenLocalStatus)
	e.MovRaxFromRbpDisp(domainOpenLocalLocked)
	e.TestRaxRax()
	unlockedAt := e.JzRel32()
	emitWorkerReleaseRegistryLock(e, domainOpenLocalRoot)
	patchMemoryRuntimeJump(e, unlockedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainOpenLocalPinned)
	e.TestRaxRax()
	unpinnedAt := e.JzRel32()
	emitDomainParentPinRelease(e, domainOpenLocalParentSlot)
	patchMemoryRuntimeJump(e, unpinnedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainOpenLocalHeld)
	e.TestRaxRax()
	releasedAt := e.JzRel32()
	emitDomainDirectoryOperationRelease(e, domainOpenLocalRoot)
	patchMemoryRuntimeJump(e, releasedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainOpenLocalOutValid)
	e.TestRaxRax()
	keepAt := e.JzRel32()
	e.MovRdiFromRbpDisp(domainOpenLocalOut)
	e.XorEaxEax()
	e.MovMem64RdiDispRax(0)
	e.MovMem64RdiDispRax(8)
	patchMemoryRuntimeJump(e, keepAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainOpenLocalStatus)
	e.Leave()
	e.Ret()
}

// emitDomainOpenRequireOut validates out16 (nonzero, 8-aligned) and marks
// it writable so every later failure zeroes it.
func emitDomainOpenRequireOut(e *x64.Emitter, failAt int) {
	e.MovRaxFromRbpDisp(domainOpenLocalOutValid)
	e.TestRaxRax()
	checkedAt := e.JnzRel32()
	e.MovRaxFromRbpDisp(domainOpenLocalOut)
	e.TestRaxRax()
	invalidAt := e.JzRel32()
	e.Emit(0xa8, 0x07) // test al, 7
	alignedAt := e.JzRel32()
	patchMemoryRuntimeJump(e, invalidAt, len(e.Buf))
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	emitDomainSetFlag(e, domainOpenLocalOutValid)
	patchMemoryRuntimeJump(e, checkedAt, len(e.Buf))
}

// emitDomainOpenValidateInputs enforces the exact kind/owner pairs, the
// nonzero owner identity and the per-class budget. Island capacity is checked
// again against the authenticated row before any domain slot is reserved.
// PROCESS is the embedded root and cannot be opened as a child domain.
func emitDomainOpenValidateInputs(e *x64.Emitter, failAt int) {
	for _, local := range []int32{
		domainOpenLocalParent, domainOpenLocalParentAuthority,
		domainOpenLocalOwnerHandle, domainOpenLocalOwnerGeneration,
	} {
		e.MovRaxFromRbpDisp(local)
		e.TestRaxRax()
		nonzeroAt := e.JnzRel32()
		emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
		patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	}
	e.MovRaxFromRbpDisp(domainOpenLocalKind)
	classAts := make([]int, len(domainOwnerClasses))
	for index, class := range domainOwnerClasses {
		e.CmpRaxImm32(int32(class.kind))
		classAts[index] = e.JzRel32()
	}
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	var invalidAts, doneAts []int
	for index, class := range domainOwnerClasses {
		patchMemoryRuntimeJump(e, classAts[index], len(e.Buf))
		e.MovRaxFromRbpDisp(domainOpenLocalOwnerKind)
		e.CmpRaxImm32(int32(class.ownerKind))
		invalidAts = append(invalidAts, e.JnzRel32())
		if class.ownerKind == runtimeabi.MemoryDomainOwnerRuntimeV2 {
			invalidAts = append(invalidAts, emitDomainOpenRuntimeBudget(e)...)
		} else if class.island {
			e.MovRaxFromRbpDisp(domainOpenLocalBudget)
			e.CmpRaxImm32(int32(runtimeabi.MemoryIslandCapacityMaxBytesV2))
			invalidAts = append(invalidAts, e.JaRel32())
		} else {
			emitDomainMovRdxImm64(e, class.budget)
			e.MovRaxFromRbpDisp(domainOpenLocalBudget)
			e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
			invalidAts = append(invalidAts, e.JnzRel32())
		}
		doneAts = append(doneAts, e.JmpRel32())
	}
	for _, at := range invalidAts {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	for _, at := range doneAts {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
}

// emitDomainOpenRuntimeBudget checks the RUNTIME budget fixed per owner
// handle (kernel execution, surface runtime, actor runtime, actor network
// broker and supervisor factory roots). It returns the jumps that must land on the INVALID_ARGUMENT
// return.
func emitDomainOpenRuntimeBudget(e *x64.Emitter) []int {
	e.MovRaxFromRbpDisp(domainOpenLocalOwnerHandle)
	var invalidAts, checkAts []int
	handles := []uint64{
		runtimeabi.MemoryRuntimeOwnerKernelExecutionRootV2,
		runtimeabi.MemoryRuntimeOwnerSurfaceRuntimeRootV2,
		runtimeabi.MemoryRuntimeOwnerActorRuntimeRootV2,
		runtimeabi.MemoryRuntimeOwnerActorNetworkBrokerV2,
		runtimeabi.MemoryRuntimeOwnerSupervisorFactoryRootV2,
	}
	handleAts := make([]int, len(handles))
	for index, handle := range handles {
		e.CmpRaxImm32(int32(handle))
		handleAts[index] = e.JzRel32()
	}
	invalidAts = append(invalidAts, e.JmpRel32())
	for index, handle := range handles {
		budget, ok := runtimeabi.MemoryDomainRuntimeRootBudgetV2(handle)
		if !ok {
			panic("memory runtime v2 runtime root budget missing")
		}
		patchMemoryRuntimeJump(e, handleAts[index], len(e.Buf))
		emitDomainMovRdxImm64(e, budget)
		checkAts = append(checkAts, e.JmpRel32())
	}
	for _, at := range checkAts {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	e.MovRaxFromRbpDisp(domainOpenLocalBudget)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	invalidAts = append(invalidAts, e.JnzRel32())
	return invalidAts
}

// emitDomainOpenResolveParent applies the successor parent rule. Every
// class except REQUEST requires the exact process pair. A REQUEST row whose
// parent owner is PROCESS or RUNTIME also requires the process pair; a row
// whose parent owner is TASK or ACTOR requires the exact OPEN child domain
// carrying that typed owner, which is pinned for the rest of the open.
func emitDomainOpenResolveParent(e *x64.Emitter, failAt int) {
	e.MovRaxFromRbpDisp(domainOpenLocalParent)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	processAt := e.JzRel32()

	e.MovRaxFromRbpDisp(domainOpenLocalParentOwnerKind)
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerTaskV2))
	taskAt := e.JzRel32()
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerActorV2))
	actorAt := e.JzRel32()
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
	patchMemoryRuntimeJump(e, taskAt, len(e.Buf))
	patchMemoryRuntimeJump(e, actorAt, len(e.Buf))
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle:  domainOpenLocalParent,
		root:    domainOpenLocalRoot,
		arena:   domainOpenLocalArena,
		slot:    domainOpenLocalParentSlot,
		ordinal: domainOpenLocalParentOrdinal,
		failAt:  failAt,
	})
	emitDomainLoadParentAuthority(
		e, domainOpenLocalRoot, domainOpenLocalParent, domainOpenLocalParentAuthority,
		domainOpenLocalParentOrdinal,
		domainOpenLocalParentAuthorityCurrent, failAt,
	)
	e.MovRaxFromRbpDisp(domainOpenLocalParentAuthority)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	authorityAt := e.JzRel32()
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, authorityAt, len(e.Buf))
	e.MovRdiFromRbpDisp(domainOpenLocalParentSlot)
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainKindOwnerOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20) // shr rax, 32
	emitDomainMovRdxFromRbp(e, domainOpenLocalParentOwnerKind)
	e.Emit(0x48, 0x39, 0xd0)
	var mismatchAts []int
	mismatchAts = append(mismatchAts, e.JnzRel32())
	for _, field := range []struct {
		offset int32
		local  int32
	}{
		{linuxX64MemoryDomainOwnerHandleOffset, domainOpenLocalParentOwnerHandle},
		{linuxX64MemoryDomainOwnerGenerationOffset, domainOpenLocalParentOwnerGeneration},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		emitDomainMovRdxFromRbp(e, field.local)
		e.Emit(0x48, 0x39, 0xd0)
		mismatchAts = append(mismatchAts, e.JnzRel32())
	}
	matchedAt := e.JmpRel32()
	for _, at := range mismatchAts {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
	patchMemoryRuntimeJump(e, matchedAt, len(e.Buf))
	emitDomainParentPinAcquire(e, domainOpenLocalParentSlot, failAt)
	emitDomainSetFlag(e, domainOpenLocalPinned)
	// Acquire recheck: the parent must still be OPEN with the same
	// generation now that the pin blocks its close.
	e.MovRdiFromRbpDisp(domainOpenLocalParentSlot)
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainControlOffset)
	emitDomainMovRdxFromRbp(e, domainOpenLocalParent)
	e.Emit(0x48, 0xc1, 0xea, 0x20) // shr rdx, 32
	e.Emit(0x48, 0xc1, 0xe2, 0x20) // shl rdx, 32
	e.Emit(0x48, 0x83, 0xca, byte(linuxX64MemoryDomainStateOpen))
	e.Emit(0x48, 0x39, 0xd0)
	stillOpenAt := e.JzRel32()
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusDomainClosed)
	patchMemoryRuntimeJump(e, stillOpenAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainChildCountOffset)
	e.CmpRaxImm32(-1)
	capacityAt := e.JnzRel32()
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, capacityAt, len(e.Buf))
	parentReadyAt := e.JmpRel32()

	patchMemoryRuntimeJump(e, processAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainOpenLocalParentOwnerKind)
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerProcessV2))
	processOwnerAt := e.JzRel32()
	e.CmpRaxImm32(int32(runtimeabi.MemoryDomainOwnerRuntimeV2))
	runtimeOwnerAt := e.JzRel32()
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
	patchMemoryRuntimeJump(e, processOwnerAt, len(e.Buf))
	patchMemoryRuntimeJump(e, runtimeOwnerAt, len(e.Buf))
	emitDomainRequireProcessAuthority(
		e, domainOpenLocalRoot, domainOpenLocalParentAuthority, failAt,
	)
	e.MovMem64RbpDispRax(domainOpenLocalParentAuthorityCurrent)
	e.XorEaxEax()
	e.MovMem64RbpDispRax(domainOpenLocalParentSlot)
	emitDomainLoadRootToRdi(e, domainOpenLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDomainArenaOffset)
	e.MovMem64RbpDispRax(domainOpenLocalArena)
	patchMemoryRuntimeJump(e, parentReadyAt, len(e.Buf))
}

// emitDomainRequireProcessAuthority checks that authorityLocal names the
// process allocator authority and that the embedded process record is
// ACTIVE and bound to the process domain; otherwise STALE_HANDLE. The
// authority handle is left in rax.
func emitDomainRequireProcessAuthority(
	e *x64.Emitter,
	rootLocal int32,
	authorityLocal int32,
	failAt int,
) {
	emitDomainLoadRootToRdi(e, rootLocal)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootProcessAllocatorAuthorityOffset)
	emitDomainMovRdxFromRbp(e, authorityLocal)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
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
	invalid := emitAllocatorAuthorityIdentityChecks(e, rootLocal, authorityLocal)
	e.MovRaxFromRbpDisp(authorityLocal)
	validAt := e.JmpRel32()
	for _, at := range staleAts {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	for _, at := range invalid {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, validAt, len(e.Buf))
}

// emitDomainOpenPublishPair releases the registry lock, records the pair
// in the typed owner row, writes out16 and marks it delivered.
func emitDomainOpenPublishPair(e *x64.Emitter) {
	e.MovRdiFromRbpDisp(domainOpenLocalAuthoritySlot)
	e.MovRaxFromRdiDisp(linuxX64MemoryAllocatorAuthorityControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20) // shr rax, 32
	e.Emit(0x48, 0xc1, 0xe0, 0x20) // shl rax, 32
	emitDomainMovRdxFromRbp(e, domainOpenLocalOrdinal)
	e.AddRdxImm32(1)
	e.Emit(0x48, 0x09, 0xd0) // or rax, rdx
	e.MovMem64RbpDispRax(domainOpenLocalAuthority)
	emitDomainRecordOwnerPair(
		e, domainOpenLocalOwnerKind, domainOpenLocalOwnerRow,
		domainOpenLocalHandle, domainOpenLocalAuthority,
	)
	emitWorkerReleaseRegistryLock(e, domainOpenLocalRoot)
	emitDomainClearFlag(e, domainOpenLocalLocked)
	e.MovRdiFromRbpDisp(domainOpenLocalOut)
	e.MovRaxFromRbpDisp(domainOpenLocalHandle)
	e.MovMem64RdiDispRax(0)
	e.MovRaxFromRbpDisp(domainOpenLocalAuthority)
	e.MovMem64RdiDispRax(8)
	emitDomainClearFlag(e, domainOpenLocalOutValid)
}
