package memrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	islandOperationSizeLocal int32 = -352 - 8*iota
	islandOperationAlignmentLocal
	islandOperationPinnedLocal
	islandOperationResultLocal
	islandOperationScrubbedLocal
	islandOperationStatusLocal
	islandOperationFrameBytes = 400
)

// This is an unselected native consumer building block, not a public Memory
// entry or an alternate root/row API. loadRoot is a compile-time relocation
// emitter. No runtime argument can supply a root or owner pointer. The final
// sealed consumer must bind the complete lifecycle before source selection.
//
// Private SysV convention: rdi=capability; make additionally takes rsi=bytes,
// rdx=alignment. rax is the payload pointer or reset successor. Every failure
// is fatal; source operations have no status carrier. Callee-saved registers
// and FS are unchanged. Make/reset success invokes no calls or syscalls.
type islandOperationEmitterV2 struct {
	e        *x64.Emitter
	loadRoot func()
	reset    bool
	drop     bool
	call     func(string)
}

func emitIslandOperationV2(op islandOperationEmitterV2) {
	e := op.e
	e.Emit(0xfc)
	e.PushRbp()
	e.MovRbpRsp()
	frameBytes := int32(islandOperationFrameBytes)
	if op.drop {
		frameBytes = islandLifecycleFrameBytes
	}
	e.SubRspImm32(frameBytes)
	e.MovMem64RbpDispRdi(islandLocalCapability)
	e.MovMem64RbpDispRsi(islandOperationSizeLocal)
	e.MovMem64RbpDispRdx(islandOperationAlignmentLocal)
	emitDomainClearFlag(e, islandLocalHeld)
	emitDomainClearFlag(e, islandOperationPinnedLocal)
	if op.drop {
		emitDomainClearFlag(e, islandOwnerArenaLockedLocal)
		emitDomainClearFlag(e, islandOwnerClaimedLocal)
	}
	body := e.JmpRel32()
	corruptAt := len(e.Buf)
	emitIslandOperationFatalV2(e, "island_internal_invalid")
	failAt := len(e.Buf)
	e.MovMem64RbpDispRax(islandOperationStatusLocal)
	gate := islandOperationGateEmitterV2{e: e, row: domainCloseLocalOwnerRow,
		pinned: islandOperationPinnedLocal, failAt: failAt, corruptAt: corruptAt}
	e.MovRaxFromRbpDisp(islandOperationPinnedLocal)
	e.TestRaxRax()
	unpinned := e.JzRel32()
	gate.release()
	patchMemoryRuntimeJump(e, unpinned, len(e.Buf))
	if op.drop {
		e.MovRaxFromRbpDisp(islandOwnerArenaLockedLocal)
		e.TestRaxRax()
		unlocked := e.JzRel32()
		emitIslandOwnerArenaUnlockV2(islandBackingEmitterV1{e: e})
		patchMemoryRuntimeJump(e, unlocked, len(e.Buf))
	}
	e.MovRaxFromRbpDisp(islandLocalHeld)
	e.TestRaxRax()
	unheld := e.JzRel32()
	emitDomainDirectoryOperationRelease(e, domainCloseLocalRoot)
	patchMemoryRuntimeJump(e, unheld, len(e.Buf))
	code := "island_make_invalid"
	if op.reset {
		code = "island_reset_invalid"
	} else if op.drop {
		code = "island_drop_invalid"
	}
	var resource []int
	if !op.reset && !op.drop {
		// Cleanup clobbers rax. Classify the original status only after the
		// owner and directory pins have been released.
		e.MovRaxFromRbpDisp(islandOperationStatusLocal)
		for _, status := range []runtimeabi.MemoryRuntimeV2StatusCode{
			runtimeabi.MemoryRuntimeV2StatusResourceExhausted,
			runtimeabi.MemoryRuntimeV2StatusBudgetExceeded,
			runtimeabi.MemoryRuntimeV2StatusSizeOverflow,
		} {
			e.CmpEaxImm32(int32(status))
			resource = append(resource, e.JzRel32())
		}
	}
	emitIslandOperationFatalV2(e, code)
	if len(resource) != 0 {
		for _, at := range resource {
			patchMemoryRuntimeJump(e, at, len(e.Buf))
		}
		emitIslandOperationFatalV2(e, "island_resource_exhausted")
	}
	patchMemoryRuntimeJump(e, body, len(e.Buf))
	c := islandBackingEmitterV1{e: e, failAt: failAt, ownerRow: domainCloseLocalOwnerRow}
	op.loadRoot()
	e.MovMem64RbpDispRdi(domainCloseLocalRoot)
	emitDomainRequireActiveLifecycle(e, domainCloseLocalRoot, false, failAt, nil)
	emitDomainDirectoryOperationAcquire(e, domainCloseLocalRoot, failAt)
	emitDomainSetFlag(e, islandLocalHeld)
	emitDomainRequireActiveLifecycle(e, domainCloseLocalRoot, false, failAt, nil)
	e.MovRaxFromRbpDisp(islandLocalCapability)
	e.MovRdxRax()
	e.Emit(0x48, 0xc1, 0xe8, 16)
	e.TestRaxRax()
	islandBackingRequireV1(c, e.JnzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.MovMem64RbpDispRax(islandLocalEpoch)
	e.Emit(0x0f, 0xb7, 0xc2) // movzx eax, dx: ordinal
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(domainCloseLocalOwnerHandle)
	e.MovEaxImm32(uint32(runtimeabi.MemoryDomainOwnerIslandV2))
	e.MovMem64RbpDispRax(domainCloseLocalOwnerKind)
	for _, class := range domainOwnerClasses {
		if class.island {
			emitDomainResolveOwnerEntry(e, class, domainOwnerLocals{
				root: domainCloseLocalRoot, ownerHandle: domainCloseLocalOwnerHandle,
				row: domainCloseLocalOwnerRow, failAt: failAt,
			})
		}
	}
	// Read no backing address until ACTIVE and token have been authenticated.
	e.MovRdiFromRbpDisp(c.ownerRow)
	emitIslandOperationTokenV2(c)
	e.MovRaxFromRdiDisp(8)
	e.TestRaxRax()
	islandBackingRequireV1(c, e.JnzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.MovMem64RbpDispRax(domainCloseLocalOwnerGeneration)
	gate.acquire()
	emitIslandOperationSnapshotV2(c)
	emitDomainCloseValidateInputs(e, failAt)
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle: domainCloseLocalDomain, root: domainCloseLocalRoot, arena: domainCloseLocalArena,
		slot: domainCloseLocalSlot, ordinal: domainCloseLocalOrdinal, failAt: failAt,
	})
	emitDomainCloseAuthenticateWithOwnerFailure(e, failAt, func() {
		emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	})
	e.MovRdiFromRbpDisp(domainCloseLocalSlot)
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainKindOwnerOffset)
	emitDomainMovRdxImm64(e, uint64(runtimeabi.MemoryDomainOwnerIslandV2)<<32|
		uint64(runtimeabi.MemoryDomainIslandV2))
	e.Emit(0x48, 0x39, 0xd0)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	islandBackingEqualLocalV1(c, linuxX64MemoryDomainBudgetOffset, islandLocalCapacity)
	emitIslandBackingFindMetadataV1(c)
	emitIslandBackingValidateMappingV1(e, c.mapping())
	if op.drop {
		emitIslandOperationDropV2(c, gate, corruptAt, op.call)
	} else if op.reset {
		emitIslandOperationResetV2(c, gate, corruptAt)
	} else {
		emitIslandOperationMakeV2(c)
		gate.release()
	}
	emitDomainDirectoryOperationRelease(e, domainCloseLocalRoot)
	e.MovRaxFromRbpDisp(islandOperationResultLocal)
	e.Leave()
	e.Ret()
}

func emitIslandOperationFatalV2(e *x64.Emitter, code string) {
	emitWorkerFatalDiagnostic(e, code, func(code string) (string, bool) {
		return code + "\n", true
	})
}

func emitIslandOperationTokenV2(c islandBackingEmitterV1) {
	e := c.e
	emitDomainCmpDwordAtRdi(e, 0, 2)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.MovEaxFromRdiDisp(4)
	emitDomainMovRdxFromRbp(e, domainCloseLocalOwnerHandle)
	e.AddRdxImm32(-1)
	e.Emit(0x48, 0x39, 0xd0)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	islandBackingEqualLocalV1(c, 16, islandLocalEpoch)
}

var islandOperationSnapshotFieldsV2 = []struct{ offset, local int32 }{
	{24, islandLocalCapacity}, {32, domainCloseLocalDomain}, {40, domainCloseLocalAuthority},
	{48, islandLocalBase}, {56, islandLocalRowLogical}, {64, islandLocalAllocationToken},
	{72, islandLocalUsed}, {112, islandLocalRowMapped}, {120, islandOperationScrubbedLocal},
}

func emitIslandOperationSnapshotV2(c islandBackingEmitterV1) {
	e := c.e
	e.MovRdiFromRbpDisp(c.ownerRow)
	emitIslandOperationTokenV2(c)
	islandBackingEqualLocalV1(c, 8, domainCloseLocalOwnerGeneration)
	for _, offset := range []int32{96, 104} {
		emitDomainCmpQwordZeroAtRdi(e, offset)
		islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	}
	for _, field := range islandOperationSnapshotFieldsV2 {
		e.MovRaxFromRdiDisp(field.offset)
		e.MovMem64RbpDispRax(field.local)
	}
	for _, field := range []struct{ offset, local int32 }{
		{88, islandLocalHeader}, {92, islandLocalFlags},
	} {
		e.MovEaxFromRdiDisp(field.offset)
		e.MovMem64RbpDispRax(field.local)
	}
	e.MovRaxFromRbpDisp(islandOperationScrubbedLocal)
	e.TestRaxRax()
	never := e.JzRel32()
	e.AddRaxImm32(1)
	emitDomainMovRdxFromRbp(e, islandLocalEpoch)
	e.Emit(0x48, 0x39, 0xd0)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, never, len(e.Buf))
	emitIslandBackingGeometryV1(e, c.mapping())
	for _, field := range []struct{ derived, recorded int32 }{
		{islandLocalLogical, islandLocalRowLogical}, {islandLocalMapped, islandLocalRowMapped},
	} {
		e.MovRaxFromRbpDisp(field.derived)
		emitDomainMovRdxFromRbp(e, field.recorded)
		e.Emit(0x48, 0x39, 0xd0)
		islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	}
}
