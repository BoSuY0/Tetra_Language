package memrt

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

const (
	linuxSysArchPrctl = 158
	linuxArchSetFS    = 0x1002
	linuxArchGetFS    = 0x1003
)

const (
	linuxX64MemoryWorkerStatePrepared uint32 = iota + 1
	linuxX64MemoryWorkerStateActive
	linuxX64MemoryWorkerStateDetached
)

// The worker control word is the private runtime ABI. Keep the emitter-side
// literals tied to the generated ABI instead of duplicating the frozen masks.
const (
	linuxX64MemoryWorkerControlStateMask       = uint32(runtimeabi.MemrtTLSControlStateMaskV1)
	linuxX64MemoryWorkerControlReservedMask    = uint32(runtimeabi.MemrtTLSControlReservedMaskV1)
	linuxX64MemoryWorkerControlGenerationMax   = uint32(runtimeabi.MemrtTLSSlotCountV1)
	linuxX64MemoryWorkerControlFatalDiagnostic = "MEMRT2008"
)

const (
	workerAttachLocalWorkerID    int32 = -8
	workerAttachLocalDomain            = -16
	workerAttachLocalScheduler         = -24
	workerAttachLocalExistingTLS       = -32
	workerAttachLocalMode              = -40
	workerAttachLocalRoot              = -48
	workerAttachLocalCurrentFS         = -56
	workerAttachLocalSlot              = -64
	workerAttachLocalErrno             = -72
	workerAttachLocalAuthority         = -80
	// Remote-route publication scratch. The successor lane owns -8..-80; these
	// four words belong to the maintenance and remote-route lane.
	workerAttachLocalRemoteArena = -88
	workerAttachLocalRoute       = -96
	workerAttachLocalRemoteShard = -104
	workerAttachLocalRouteHandle = -112
	workerAttachFrameBytes       = 128
)

const (
	// Keep detach locals outside the allocation/remote-drain scratch window.
	// Detach drains remote work before it restores FS and publishes DETACHED.
	workerDetachLocalTLS   int32 = -456
	workerDetachLocalMode        = -464
	workerDetachLocalRoot        = -472
	workerDetachLocalFS          = -480
	workerDetachLocalErrno       = -488
	workerDetachFrameBytes       = allocateFrameBytes
)

// buildLinuxX64WorkerCandidateObject remains package-private and intentionally
// fails full-provider validation until the remaining frozen v2 symbols exist.
func buildLinuxX64WorkerCandidateObject() (*tobj.Object, error) {
	return (memoryProviderBuilder{}).buildWorkerCandidateObject()
}

func (b memoryProviderBuilder) buildWorkerCandidateObject() (*tobj.Object, error) {
	obj, err := b.buildLifecycleCandidateObject()
	if err != nil {
		return nil, err
	}
	// Allocation, trim and the maintenance entry all reclaim remote work
	// through the private drain, so it must already be defined in this object.
	obj, err = b.addRemoteDrainThunk(obj)
	if err != nil {
		return nil, err
	}
	emitter := &x64.Emitter{Buf: append([]byte(nil), obj.Code...)}
	obj.Symbols = append([]tobj.Symbol(nil), obj.Symbols...)
	obj.Relocs = append([]tobj.Reloc(nil), obj.Relocs...)
	contracts := runtimeabi.MemoryRuntimeV2SymbolContracts()
	if len(contracts) < 4 ||
		contracts[2].Name != runtimeabi.MemoryRuntimeWorkerAttachV2Symbol ||
		contracts[3].Name != runtimeabi.MemoryRuntimeWorkerDetachV2Symbol {
		return nil, fmt.Errorf("memory runtime v2 worker contract order changed")
	}
	for _, contract := range contracts[2:4] {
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
		case runtimeabi.MemoryRuntimeWorkerAttachV2Symbol:
			relocs = emitMemoryRuntimeWorkerAttachV2(emitter, b.hosted)
		case runtimeabi.MemoryRuntimeWorkerDetachV2Symbol:
			relocs = emitMemoryRuntimeWorkerDetachV2(emitter, b.hosted)
		default:
			return nil, fmt.Errorf(
				"unsupported memory runtime worker symbol %q",
				contract.Name,
			)
		}
		obj.Relocs = append(obj.Relocs, relocs...)
	}
	obj.Code = emitter.Buf
	return obj, nil
}

func emitMemoryRuntimeWorkerAttachV2(e *x64.Emitter, hosted bool) []tobj.Reloc {
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(workerAttachFrameBytes)
	e.MovMem64RbpDispRdi(workerAttachLocalWorkerID)
	e.MovMem64RbpDispRsi(workerAttachLocalDomain)
	e.MovMem64RbpDispRdx(workerAttachLocalScheduler)
	e.MovMem64RbpDispRcx(workerAttachLocalExistingTLS)
	e.MovMem64RbpDispR8(workerAttachLocalMode)
	relocs := []tobj.Reloc{{
		Kind: tobj.RelocDataDisp32, At: uint32(emitLinuxX64MemoryRootAddress(e)),
	}}
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(workerAttachLocalRoot)
	emitWorkerRequireActiveLifecycle(e, workerAttachLocalRoot, false, true, &relocs)

	e.MovRaxFromRbpDisp(workerAttachLocalWorkerID)
	e.TestRaxRax()
	workerIDValidAt := e.JnzRel32()
	emitWorkerAttachReturn(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, workerIDValidAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerAttachLocalDomain)
	emitWorkerMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	domainValidAt := e.JzRel32()
	emitWorkerAttachReturn(e, runtimeabi.MemoryRuntimeV2StatusDomainMismatch)
	patchMemoryRuntimeJump(e, domainValidAt, len(e.Buf))
	emitWorkerAttachRequireProcessAuthorityHandle(e)

	e.MovRaxFromRbpDisp(workerAttachLocalMode)
	e.CmpRaxImm32(int32(runtimeabi.MemoryWorkerAttachCurrentMainV2))
	modeMainAt := e.JzRel32()
	if hosted {
		emitWorkerAttachReturn(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
		patchMemoryRuntimeJump(e, modeMainAt, len(e.Buf))
		emitMemoryRuntimeWorkerAttachMain(e, true)
		return relocs
	}
	e.CmpRaxImm32(int32(runtimeabi.MemoryWorkerAttachPrepareCloneV2))
	modePrepareAt := e.JzRel32()
	e.CmpRaxImm32(int32(runtimeabi.MemoryWorkerAttachActivateCloneV2))
	modeActivateAt := e.JzRel32()
	emitWorkerAttachReturn(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)

	modeMainTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, modeMainAt, modeMainTarget)
	emitMemoryRuntimeWorkerAttachMain(e, false)

	modePrepareTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, modePrepareAt, modePrepareTarget)
	emitMemoryRuntimeWorkerPrepareClone(e)

	modeActivateTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, modeActivateAt, modeActivateTarget)
	emitMemoryRuntimeWorkerActivateClone(e)
	return relocs
}

func emitMemoryRuntimeWorkerAttachMain(e *x64.Emitter, hosted bool) {
	emitWorkerAcquireRegistryLock(e, workerAttachLocalRoot)
	emitWorkerRequireActiveLifecycle(e, workerAttachLocalRoot, true, true, nil)
	emitWorkerAttachRequireProcessAuthorityLocked(e)
	if hosted {
		emitHostedMainAttachCheck(e)
	} else {
		emitWorkerCapturePreviousFS(e)
	}
	emitWorkerAllocateTLSRecord(
		e,
		linuxX64MemoryWorkerStatePrepared,
		workerAttachLocalCurrentFS,
	)
	// Allocate the worker's remote route before the first managed allocation.
	emitWorkerEnsureRemoteRoute(e)
	if !hosted {
		emitWorkerInstallFS(e)
	}
	emitWorkerPublishTLSState(
		e,
		linuxX64MemoryWorkerStatePrepared,
		linuxX64MemoryWorkerStateActive,
	)
	emitWorkerAtomicRootCount(e, workerAttachLocalRoot, 1)
	emitWorkerRecheckMainPublication(e, hosted)
	emitWorkerPublishRemoteRouteOpen(e)
	emitWorkerAttachLockedSuccess(e)
}

func emitHostedMainAttachCheck(e *x64.Emitter) {
	emitHostedMainMatch(e, workerAttachLocalRoot)
	main := e.JzRel32()
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, main, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryRootWorkerGenerationOffset)
	e.TestRaxRax()
	fresh := e.JzRel32()
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusWorkerAlreadyAttached)
	patchMemoryRuntimeJump(e, fresh, len(e.Buf))
	e.MovMem64RbpDispRax(workerAttachLocalCurrentFS) // Hosted Memory never replaces FS.
}

func emitWorkerCapturePreviousFS(e *x64.Emitter) {
	emitWorkerArchGetFS(e, workerAttachLocalCurrentFS)
	fsReadAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(workerAttachLocalErrno)
	emitWorkerAttachLockedOSError(e)
	patchMemoryRuntimeJump(e, fsReadAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerAttachLocalCurrentFS)
	emitWorkerMovRdxFromRbpDisp(e, workerAttachLocalExistingTLS)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	existingMatchesAt := e.JzRel32()
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, existingMatchesAt, len(e.Buf))
	emitWorkerRejectNestedRuntimeFS(e)
}

func emitWorkerInstallFS(e *x64.Emitter) {
	e.MovEdiImm32(linuxArchSetFS)
	e.MovRaxFromRbpDisp(workerAttachLocalSlot)
	e.MovRsiRax()
	e.MovEaxImm32(linuxSysArchPrctl)
	e.Syscall()
	e.TestRaxRax()
	fsSetAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(workerAttachLocalErrno)
	emitWorkerPublishTLSState(
		e,
		linuxX64MemoryWorkerStatePrepared,
		linuxX64MemoryWorkerStateDetached,
	)
	emitWorkerAttachLockedOSError(e)
	patchMemoryRuntimeJump(e, fsSetAt, len(e.Buf))
}

func emitMemoryRuntimeWorkerPrepareClone(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(workerAttachLocalExistingTLS)
	e.TestRaxRax()
	existingZeroAt := e.JzRel32()
	emitWorkerAttachReturn(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, existingZeroAt, len(e.Buf))
	emitWorkerAcquireRegistryLock(e, workerAttachLocalRoot)
	emitWorkerRequireActiveLifecycle(e, workerAttachLocalRoot, true, true, nil)
	emitWorkerAttachRequireProcessAuthorityLocked(e)
	e.XorEaxEax()
	e.MovMem64RbpDispRax(workerAttachLocalCurrentFS)
	emitWorkerAllocateTLSRecord(
		e,
		linuxX64MemoryWorkerStatePrepared,
		workerAttachLocalCurrentFS,
	)
	// The never-reused slot must own a MemrtRemoteRouteV1 before it can
	// allocate: every allocation record stores the worker's owner_route_handle
	// at word seven. The route is published once here, under the registry lock.
	emitWorkerEnsureRemoteRoute(e)
	emitWorkerAtomicRootCount(e, workerAttachLocalRoot, 1)
	emitWorkerRecheckAfterPreparedPublication(e)
	emitWorkerAttachLockedSuccess(e)
}

func emitMemoryRuntimeWorkerActivateClone(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(workerAttachLocalExistingTLS)
	e.TestRaxRax()
	existingNonzeroAt := e.JnzRel32()
	emitWorkerAttachReturn(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, existingNonzeroAt, len(e.Buf))
	emitWorkerAcquireRegistryLock(e, workerAttachLocalRoot)
	emitWorkerRequireActiveLifecycle(e, workerAttachLocalRoot, true, true, nil)
	emitWorkerAttachRequireProcessAuthorityLocked(e)
	emitWorkerValidateTLSPointer(
		e,
		workerAttachLocalRoot,
		workerAttachLocalExistingTLS,
		true,
	)
	emitWorkerRequireTLSStateForActivate(e)
	emitWorkerRequirePreparedFields(e)
	emitWorkerArchGetFS(e, workerAttachLocalCurrentFS)
	fsReadAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(workerAttachLocalErrno)
	emitWorkerAttachLockedOSError(e)
	patchMemoryRuntimeJump(e, fsReadAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerAttachLocalCurrentFS)
	emitWorkerMovRdxFromRbpDisp(e, workerAttachLocalExistingTLS)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	fsMatchesAt := e.JzRel32()
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, fsMatchesAt, len(e.Buf))
	emitWorkerLoadFSQword(e, linuxX64MemoryWorkerSelfOffset)
	emitWorkerMovRdxFromRbpDisp(e, workerAttachLocalExistingTLS)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	selfMatchesAt := e.JzRel32()
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, selfMatchesAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerAttachLocalExistingTLS)
	e.MovMem64RbpDispRax(workerAttachLocalSlot)
	emitWorkerPublishTLSState(
		e,
		linuxX64MemoryWorkerStatePrepared,
		linuxX64MemoryWorkerStateActive,
	)
	emitWorkerRecheckAfterActivation(e)
	emitWorkerPublishRemoteRouteOpen(e)
	emitWorkerAttachLockedSuccess(e)
}

func emitWorkerRecheckAfterMainPublication(e *x64.Emitter) {
	emitWorkerRecheckMainPublication(e, false)
}

func emitWorkerRecheckMainPublication(e *x64.Emitter, hosted bool) {
	emitWorkerLoadRootToRdi(e, workerAttachLocalRoot)
	e.MovEaxFromRdiDisp(linuxX64MemoryRootStateOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleActive))
	activeAt := e.JzRel32()
	if !hosted {
		emitWorkerRestoreFSOnAttachFailure(e)
	}
	emitWorkerPublishTLSState(
		e,
		linuxX64MemoryWorkerStateActive,
		linuxX64MemoryWorkerStateDetached,
	)
	emitWorkerAtomicRootCount(e, workerAttachLocalRoot, -1)
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
}

func emitWorkerRestoreFSOnAttachFailure(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(workerAttachLocalSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerPreviousFSOffset)
	e.MovRsiRax()
	e.MovEdiImm32(linuxArchSetFS)
	e.MovEaxImm32(linuxSysArchPrctl)
	e.Syscall()
	e.TestRaxRax()
	fsRestoredAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(workerAttachLocalErrno)
	emitWorkerFatalFSRestoreFailure(e)
	patchMemoryRuntimeJump(e, fsRestoredAt, len(e.Buf))
}

func emitWorkerRecheckAfterPreparedPublication(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, workerAttachLocalRoot)
	e.MovEaxFromRdiDisp(linuxX64MemoryRootStateOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleActive))
	activeAt := e.JzRel32()
	emitWorkerPublishTLSState(
		e,
		linuxX64MemoryWorkerStatePrepared,
		linuxX64MemoryWorkerStateDetached,
	)
	emitWorkerAtomicRootCount(e, workerAttachLocalRoot, -1)
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
}

func emitWorkerRecheckAfterActivation(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, workerAttachLocalRoot)
	e.MovEaxFromRdiDisp(linuxX64MemoryRootStateOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleActive))
	activeAt := e.JzRel32()
	// Activation has already published ACTIVE. The only legal rollback is
	// ACTIVE -> DETACHED after restoring the inherited FS value.
	e.MovRaxFromRbpDisp(workerAttachLocalExistingTLS)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerPreviousFSOffset)
	e.MovRsiRax()
	e.MovEdiImm32(linuxArchSetFS)
	e.MovEaxImm32(linuxSysArchPrctl)
	e.Syscall()
	e.TestRaxRax()
	fsRestoredAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(workerAttachLocalErrno)
	emitWorkerFatalFSRestoreFailure(e)
	patchMemoryRuntimeJump(e, fsRestoredAt, len(e.Buf))
	emitWorkerPublishTLSState(
		e,
		linuxX64MemoryWorkerStateActive,
		linuxX64MemoryWorkerStateDetached,
	)
	// PrepareClone already admitted this worker into the root count. The
	// terminal rollback must retire that admission after DETACHED publication.
	emitWorkerAtomicRootCount(e, workerAttachLocalRoot, -1)
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
}

func emitMemoryRuntimeWorkerDetachV2(e *x64.Emitter, hosted bool) []tobj.Reloc {
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(workerDetachFrameBytes)
	e.MovMem64RbpDispRdi(workerDetachLocalTLS)
	e.MovMem64RbpDispRsi(workerDetachLocalMode)
	relocs := []tobj.Reloc{{
		Kind: tobj.RelocDataDisp32, At: uint32(emitLinuxX64MemoryRootAddress(e)),
	}}
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(workerDetachLocalRoot)
	emitWorkerRequireActiveLifecycle(e, workerDetachLocalRoot, false, false, &relocs)
	e.MovRaxFromRbpDisp(workerDetachLocalMode)
	e.CmpRaxImm32(int32(runtimeabi.MemoryWorkerDetachCurrentV2))
	modeCurrentAt := e.JzRel32()
	if hosted {
		emitWorkerDetachReturn(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
		patchMemoryRuntimeJump(e, modeCurrentAt, len(e.Buf))
		emitMemoryRuntimeWorkerDetachCurrent(e, true)
		return relocs
	}
	e.CmpRaxImm32(int32(runtimeabi.MemoryWorkerDetachAbortPreparedV2))
	modeAbortAt := e.JzRel32()
	emitWorkerDetachReturn(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)

	modeCurrentTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, modeCurrentAt, modeCurrentTarget)
	emitMemoryRuntimeWorkerDetachCurrent(e, false)

	modeAbortTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, modeAbortAt, modeAbortTarget)
	emitMemoryRuntimeWorkerAbortPrepared(e)
	return relocs
}

func emitMemoryRuntimeWorkerDetachCurrent(e *x64.Emitter, hosted bool) {
	emitWorkerAcquireRegistryLock(e, workerDetachLocalRoot)
	emitWorkerRequireActiveLifecycle(e, workerDetachLocalRoot, true, false, nil)
	emitWorkerValidateTLSPointer(
		e,
		workerDetachLocalRoot,
		workerDetachLocalTLS,
		false,
	)
	emitWorkerRequireTLSStateForDetach(e, linuxX64MemoryWorkerStateActive, false)
	emitWorkerReadBinding(e, workerDetachLocalRoot, workerDetachLocalFS, hosted)
	fsReadAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(workerDetachLocalErrno)
	emitWorkerDetachLockedOSError(e)
	patchMemoryRuntimeJump(e, fsReadAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerDetachLocalFS)
	emitWorkerMovRdxFromRbpDisp(e, workerDetachLocalTLS)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	fsMatchesAt := e.JzRel32()
	emitWorkerDetachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, fsMatchesAt, len(e.Buf))
	if hosted {
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(linuxX64MemoryWorkerSelfOffset)
	} else {
		emitWorkerLoadFSQword(e, linuxX64MemoryWorkerSelfOffset)
	}
	emitWorkerMovRdxFromRbpDisp(e, workerDetachLocalTLS)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	selfMatchesAt := e.JzRel32()
	emitWorkerDetachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, selfMatchesAt, len(e.Buf))
	// Teardown order is frozen by the binding contract: route OPEN -> CLOSING,
	// then a successful FS restore, then the absolute ACTIVE -> DETACHED
	// publication, then terminal route CLOSING -> REVOKED.
	emitWorkerCloseRemoteRoute(e)
	if !hosted {
		emitWorkerRestoreFSOnDetach(e)
	}
	emitWorkerPublishDetachedTLSState(e, linuxX64MemoryWorkerStateActive)
	emitWorkerPublishRemoteRouteRevoked(e, false)
	emitWorkerAtomicRootCount(e, workerDetachLocalRoot, -1)
	emitWorkerDetachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)
}

func emitWorkerRestoreFSOnDetach(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(workerDetachLocalTLS)
	e.MovRdiRax()
	e.MovRsiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerPreviousFSOffset)
	e.MovRsiRax()
	e.MovEdiImm32(linuxArchSetFS)
	e.MovEaxImm32(linuxSysArchPrctl)
	e.Syscall()
	e.TestRaxRax()
	fsRestoredAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(workerDetachLocalErrno)
	emitWorkerDetachLockedOSError(e)
	patchMemoryRuntimeJump(e, fsRestoredAt, len(e.Buf))
}

func emitMemoryRuntimeWorkerAbortPrepared(e *x64.Emitter) {
	emitWorkerAcquireRegistryLock(e, workerDetachLocalRoot)
	emitWorkerRequireActiveLifecycle(e, workerDetachLocalRoot, true, false, nil)
	emitWorkerValidateTLSPointer(
		e,
		workerDetachLocalRoot,
		workerDetachLocalTLS,
		false,
	)
	emitWorkerRequireTLSStateForDetach(e, linuxX64MemoryWorkerStatePrepared, true)
	emitWorkerArchGetFS(e, workerDetachLocalFS)
	fsReadAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(workerDetachLocalErrno)
	emitWorkerDetachLockedOSError(e)
	patchMemoryRuntimeJump(e, fsReadAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerDetachLocalFS)
	emitWorkerMovRdxFromRbpDisp(e, workerDetachLocalTLS)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	notCurrentAt := e.JnzRel32()
	emitWorkerDetachLockedReturn(
		e,
		runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached,
	)
	patchMemoryRuntimeJump(e, notCurrentAt, len(e.Buf))
	// A PREPARED slot never opened its route, so revocation is direct.
	emitWorkerPublishRemoteRouteRevoked(e, true)
	emitWorkerPublishDetachedTLSState(e, linuxX64MemoryWorkerStatePrepared)
	emitWorkerAtomicRootCount(e, workerDetachLocalRoot, -1)
	emitWorkerDetachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)
}

// emitWorkerRequireActiveLifecycle gates a worker-class entry on the root
// state. A non-nil relocs sink marks the unlocked entry check, which first
// performs the hidden lifecycle authority gate.
func emitWorkerRequireActiveLifecycle(
	e *x64.Emitter,
	rootLocal int32,
	locked bool,
	attach bool,
	relocs *[]tobj.Reloc,
) {
	if relocs != nil {
		emitMemoryRuntimeLifecycleGate(
			e, relocs, func(status runtimeabi.MemoryRuntimeV2StatusCode) {
				emitWorkerStatusReturn(e, rootLocal, locked, attach, status)
			},
		)
	}
	retryAt := len(e.Buf)
	emitWorkerLoadRootToRdi(e, rootLocal)
	e.MovEaxFromRdiDisp(linuxX64MemoryRootStateOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleActive))
	activeAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleUninitialized))
	notUninitializedAt := e.JnzRel32()
	emitWorkerStatusReturn(e, rootLocal, locked, attach,
		runtimeabi.MemoryRuntimeV2StatusNotInitialized)
	patchMemoryRuntimeJump(e, notUninitializedAt, len(e.Buf))
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleShutDown))
	notShutDownAt := e.JnzRel32()
	emitWorkerStatusReturn(e, rootLocal, locked, attach,
		runtimeabi.MemoryRuntimeV2StatusShutDown)
	patchMemoryRuntimeJump(e, notShutDownAt, len(e.Buf))
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleShutdownPending))
	notPendingAt := e.JnzRel32()
	emitWorkerStatusReturn(e, rootLocal, locked, attach,
		runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, notPendingAt, len(e.Buf))
	if locked {
		emitWorkerStatusReturn(e, rootLocal, true, attach,
			runtimeabi.MemoryRuntimeV2StatusBusy)
	} else {
		e.Emit(0xf3, 0x90) // pause until init or shutdown publishes its state
		retryJumpAt := e.JmpRel32()
		patchMemoryRuntimeJump(e, retryJumpAt, retryAt)
	}
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
}

func emitWorkerStatusReturn(
	e *x64.Emitter,
	rootLocal int32,
	locked bool,
	attach bool,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	if locked {
		emitWorkerReleaseRegistryLock(e, rootLocal)
	}
	emitMemoryRuntimeV2Status(e, status)
	if attach {
		e.XorEdxEdx()
	}
	e.Leave()
	e.Ret()
}

// emitWorkerAttachRequireProcessAuthorityHandle rejects a stale process
// authority handle before mode dispatch. The complete authority record is
// checked after each mode has acquired the registry lock.
func emitWorkerAttachRequireProcessAuthorityHandle(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, workerAttachLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootProcessAllocatorAuthorityOffset)
	e.MovMem64RbpDispRax(workerAttachLocalAuthority)
	emitWorkerMovRdxImm64(e, linuxX64MemoryProcessAllocatorAuthorityHandle)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	handleAt := e.JzRel32()
	emitWorkerAttachReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, handleAt, len(e.Buf))
}

// emitWorkerAttachRequireProcessAuthorityLocked reloads and authenticates the
// complete process authority after the worker registry lock is held. This
// closes the interval between mode admission and every TLS or worker-registry
// mutation; failures release the lock through the locked return path.
func emitWorkerAttachRequireProcessAuthorityLocked(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, workerAttachLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootProcessAllocatorAuthorityOffset)
	e.MovMem64RbpDispRax(workerAttachLocalAuthority)
	emitWorkerMovRdxImm64(e, linuxX64MemoryProcessAllocatorAuthorityHandle)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	handleAt := e.JzRel32()
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, handleAt, len(e.Buf))
	e.AddRdiImm32(linuxX64MemoryRootProcessAuthorityRecordOffset)
	e.MovEaxFromRdiDisp(linuxX64MemoryAllocatorAuthorityControlOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryAllocatorAuthorityStateActive))
	activeAt := e.JzRel32()
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryAllocatorAuthorityDomainHandleOffset)
	emitWorkerMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	boundAt := e.JzRel32()
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, boundAt, len(e.Buf))
	invalid := emitAllocatorAuthorityIdentityChecks(
		e, workerAttachLocalRoot, workerAttachLocalAuthority,
	)
	validAt := e.JmpRel32()
	for _, at := range invalid {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, validAt, len(e.Buf))
}

func emitWorkerAttachReturn(
	e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	emitWorkerStatusReturn(e, workerAttachLocalRoot, false, true, status)
}

func emitWorkerAttachLockedReturn(
	e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	emitWorkerStatusReturn(e, workerAttachLocalRoot, true, true, status)
}

func emitWorkerDetachReturn(
	e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	emitWorkerStatusReturn(e, workerDetachLocalRoot, false, false, status)
}

func emitWorkerDetachLockedReturn(
	e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	emitWorkerStatusReturn(e, workerDetachLocalRoot, true, false, status)
}

func emitWorkerAttachLockedSuccess(e *x64.Emitter) {
	emitWorkerReleaseRegistryLock(e, workerAttachLocalRoot)
	emitMemoryRuntimeV2Status(e, runtimeabi.MemoryRuntimeV2StatusOK)
	emitWorkerMovRdxFromRbpDisp(e, workerAttachLocalSlot)
	e.Leave()
	e.Ret()
}

func emitWorkerAttachLockedOSError(e *x64.Emitter) {
	emitWorkerReleaseRegistryLock(e, workerAttachLocalRoot)
	emitWorkerPackedOSError(e, workerAttachLocalErrno, true)
}

func emitWorkerDetachLockedOSError(e *x64.Emitter) {
	emitWorkerReleaseRegistryLock(e, workerDetachLocalRoot)
	emitWorkerPackedOSError(e, workerDetachLocalErrno, false)
}

func emitWorkerPackedOSError(e *x64.Emitter, errnoLocal int32, attach bool) {
	e.MovEaxFromRbpDisp(errnoLocal)
	e.MovEcxEax()
	e.MovRaxRcx()
	e.ShlRaxImm8(32)
	e.MovEcxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusOSError))
	e.Emit(0x48, 0x09, 0xc8) // or rax, rcx
	if attach {
		e.XorEdxEdx()
	}
	e.Leave()
	e.Ret()
}

func emitWorkerLoadRootToRdi(e *x64.Emitter, rootLocal int32) {
	e.MovRaxFromRbpDisp(rootLocal)
	e.MovRdiRax()
}

func emitWorkerAcquireRegistryLock(e *x64.Emitter, rootLocal int32) {
	emitWorkerLoadRootToRdi(e, rootLocal)
	e.AddRdiImm32(linuxX64MemoryRootWorkerRegistryLockOffset)
	retryAt := len(e.Buf)
	e.MovEaxFromRdiDisp(0)
	e.Emit(0xa9, 0xfd, 0xff, 0xff, 0xff) // test eax, ~2: writer held or readers active
	busyAt := e.JnzRel32()
	e.MovR8dImm32(1)
	e.LockCmpxchgMem32RdiPtrR8d()
	acquiredAt := e.JzRel32()
	patchMemoryRuntimeJump(e, busyAt, len(e.Buf))
	e.Emit(0xf0, 0x83, 0x0f, 2) // lock or dword [rdi], 2: stop admitting readers
	e.Emit(0xf3, 0x90)          // pause
	retryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryJumpAt, retryAt)
	patchMemoryRuntimeJump(e, acquiredAt, len(e.Buf))
}

// A reader can touch its worker's existing spans while the registry stays
// mapped and immutable. A structural writer closes admission before it waits.
func emitTryRegistryReader(e *x64.Emitter, rootLocal int32) int {
	emitWorkerLoadRootToRdi(e, rootLocal)
	e.AddRdiImm32(linuxX64MemoryRootWorkerRegistryLockOffset)
	retryAt := len(e.Buf)
	e.MovEaxFromRdiDisp(0)
	e.Emit(0xa9, 3, 0, 0, 0) // test eax, 3: writer held or waiting
	closedAt := e.JnzRel32()
	e.Emit(0x44, 0x8d, 0x40, 4) // lea r8d, [rax + 4]: one more reader
	e.LockCmpxchgMem32RdiPtrR8d()
	patchMemoryRuntimeJump(e, e.JnzRel32(), retryAt)
	return closedAt
}

func emitReleaseRegistryReader(e *x64.Emitter, rootLocal int32) {
	emitWorkerLoadRootToRdi(e, rootLocal)
	e.AddRdiImm32(linuxX64MemoryRootWorkerRegistryLockOffset)
	e.Emit(0xf0, 0x83, 0x2f, 4) // lock sub dword [rdi], 4
}

func emitWorkerReleaseRegistryLock(e *x64.Emitter, rootLocal int32) {
	emitWorkerLoadRootToRdi(e, rootLocal)
	e.AddRdiImm32(linuxX64MemoryRootWorkerRegistryLockOffset)
	e.Emit(0x45, 0x31, 0xc0) // xor r8d, r8d
	e.XchgMem32RdiPtrR8d()
}

func emitWorkerArchGetFS(e *x64.Emitter, outputLocal int32) {
	e.MovEdiImm32(linuxArchGetFS)
	emitWorkerLeaRsiRbpDisp(e, outputLocal)
	e.MovEaxImm32(linuxSysArchPrctl)
	e.Syscall()
	e.TestRaxRax()
	// The caller branches on the signed syscall result before using outputLocal.
}

func emitWorkerRejectNestedRuntimeFS(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(workerAttachLocalCurrentFS)
	e.TestRaxRax()
	foreignOrZeroAt := e.JzRel32()
	emitWorkerLoadRootToRdi(e, workerAttachLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	e.Emit(0x48, 0x85, 0xd2) // test rdx, rdx
	foreignNoArenaAt := e.JzRel32()
	e.MovRaxFromRbpDisp(workerAttachLocalCurrentFS)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	foreignBelowAt := emitWorkerJbRel32(e)
	e.Emit(0x48, 0x29, 0xd0) // sub rax, rdx
	e.CmpRaxImm32(linuxX64MemoryWorkerArenaBytes)
	foreignAboveAt := e.JaeRel32()
	e.Emit(0x48, 0xf7, 0xc0)
	emitWorkerUint32(e, linuxX64MemoryWorkerSlotBytes-1)
	alignedAt := e.JzRel32()
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	e.Emit(0x48, 0xc1, 0xe8, byte(linuxX64MemoryWorkerSlotShift))
	e.AddRaxImm32(1)
	e.MovR8Rax()
	e.MovRaxFromRbpDisp(workerAttachLocalCurrentFS)
	e.MovRdiRax()
	emitWorkerValidateTLSControlAtRdi(e, func() {
		emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	})
	e.MovEdxEax()
	e.Emit(0x81, 0xe2)
	emitWorkerUint32(e, int(linuxX64MemoryWorkerControlStateMask))
	e.CmpEdxImm32(int32(linuxX64MemoryWorkerStateActive))
	activeAt := e.JzRel32()
	e.CmpEdxImm32(int32(linuxX64MemoryWorkerStateDetached))
	detachedAt := e.JzRel32()
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	detachedTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, detachedAt, detachedTarget)
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	activeTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, activeAt, activeTarget)
	e.MovRdxFromRdiDisp(linuxX64MemoryWorkerSelfOffset)
	e.MovRaxFromRbpDisp(workerAttachLocalCurrentFS)
	e.Emit(0x48, 0x39, 0xd0) // cmp self, current FS
	selfAt := e.JzRel32()
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, selfAt, len(e.Buf))
	emitWorkerAttachLockedReturn(
		e,
		runtimeabi.MemoryRuntimeV2StatusWorkerAlreadyAttached,
	)
	foreignTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, foreignOrZeroAt, foreignTarget)
	patchMemoryRuntimeJump(e, foreignNoArenaAt, foreignTarget)
	patchMemoryRuntimeJump(e, foreignBelowAt, foreignTarget)
	patchMemoryRuntimeJump(e, foreignAboveAt, foreignTarget)
}

func emitWorkerAllocateTLSRecord(
	e *x64.Emitter,
	state uint32,
	previousFSLocal int32,
) {
	emitWorkerEnsureArena(e)
	emitWorkerLoadRootToRdi(e, workerAttachLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootWorkerGenerationOffset)
	e.CmpRaxImm32(linuxX64MemoryWorkerSlotCount)
	hasCapacityAt := emitWorkerJbRel32(e)
	emitWorkerAttachLockedReturn(
		e,
		runtimeabi.MemoryRuntimeV2StatusResourceExhausted,
	)
	patchMemoryRuntimeJump(e, hasCapacityAt, len(e.Buf))
	emitWorkerLoadRootToRdi(e, workerAttachLocalRoot)
	e.AddRdiImm32(linuxX64MemoryRootWorkerGenerationOffset)
	e.MovR8dImm32(1)
	e.LockXaddMem64RdiPtrR8()
	e.MovR9R8()
	e.Emit(0x49, 0xc1, 0xe0, byte(linuxX64MemoryWorkerSlotShift))
	emitWorkerLoadRootToRdi(e, workerAttachLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	e.Emit(0x4c, 0x01, 0xc0) // add rax, r8
	e.MovMem64RbpDispRax(workerAttachLocalSlot)
	e.AddR9Imm32(1)
	e.Emit(0x49, 0xc1, 0xe1, 0x20)        // shl r9, 32
	e.Emit(0x49, 0x83, 0xc9, byte(state)) // or r9, state

	e.MovRdiRax()
	e.MovMem64RdiDispRax(linuxX64MemoryWorkerSelfOffset)
	e.AddRaxImm32(linuxX64MemoryWorkerShardStorageOffset)
	e.MovMem64RdiDispRax(linuxX64MemoryWorkerShardOffset)
	e.MovRaxFromRbpDisp(workerAttachLocalWorkerID)
	e.MovMem64RdiDispRax(linuxX64MemoryWorkerIDOffset)
	e.MovRaxFromRbpDisp(workerAttachLocalDomain)
	e.MovMem64RdiDispRax(linuxX64MemoryWorkerDomainOffset)
	e.MovRaxFromRbpDisp(workerAttachLocalScheduler)
	e.MovMem64RdiDispRax(linuxX64MemoryWorkerSchedulerOffset)
	e.MovRaxFromRbpDisp(workerAttachLocalSlot)
	e.AddRaxImm32(linuxX64MemoryWorkerTelemetryStorageOffset)
	e.MovMem64RdiDispRax(linuxX64MemoryWorkerTelemetryOffset)
	e.MovRaxFromRbpDisp(previousFSLocal)
	e.MovMem64RdiDispRax(linuxX64MemoryWorkerPreviousFSOffset)
	e.MovRaxR9()
	e.MovR8Rax()
	e.AddRdiImm32(linuxX64MemoryWorkerControlOffset)
	e.XorEaxEax()
	e.LockCmpxchgMem64RdiPtrR8()
	constructorAt := e.JzRel32()
	emitWorkerFatalTLSControl(e)
	patchMemoryRuntimeJump(e, constructorAt, len(e.Buf))
}

func emitWorkerEnsureArena(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, workerAttachLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	e.TestRaxRax()
	arenaReadyAt := e.JnzRel32()
	e.Emit(0x31, 0xff) // xor edi, edi
	e.Emit(0xbe)
	emitWorkerUint32(e, linuxX64MemoryWorkerArenaBytes)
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
	e.MovMem32RbpDispEax(workerAttachLocalErrno)
	emitWorkerAttachLockedOSError(e)
	patchMemoryRuntimeJump(e, mappedAt, len(e.Buf))
	e.MovRdxRax()
	emitWorkerLoadRootToRdi(e, workerAttachLocalRoot)
	e.MovMem64RdiDispRdx(linuxX64MemoryRootWorkerArenaOffset)
	patchMemoryRuntimeJump(e, arenaReadyAt, len(e.Buf))
}

func emitWorkerPublishTLSState(e *x64.Emitter, from, to uint32) {
	emitWorkerLoadRootToRdi(e, workerAttachLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	e.MovRaxFromRbpDisp(workerAttachLocalSlot)
	e.Emit(0x48, 0x29, 0xd0) // sub slot, arena
	e.Emit(0x48, 0xc1, 0xe8, byte(linuxX64MemoryWorkerSlotShift))
	e.AddRaxImm32(1)
	e.MovR8Rax()
	e.MovRaxFromRbpDisp(workerAttachLocalSlot)
	e.MovRdiRax()
	emitWorkerPublishStateAtRdi(e, from, to)
}

func emitWorkerPublishDetachedTLSState(e *x64.Emitter, from uint32) {
	emitWorkerLoadRootToRdi(e, workerDetachLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	e.MovRaxFromRbpDisp(workerDetachLocalTLS)
	e.Emit(0x48, 0x29, 0xd0) // sub slot, arena
	e.Emit(0x48, 0xc1, 0xe8, byte(linuxX64MemoryWorkerSlotShift))
	e.AddRaxImm32(1)
	e.MovR8Rax()
	e.MovRaxFromRbpDisp(workerDetachLocalTLS)
	e.MovRdiRax()
	emitWorkerPublishStateAtRdi(e, from, linuxX64MemoryWorkerStateDetached)
}

func emitWorkerPublishStateAtRdi(e *x64.Emitter, from, to uint32) {
	// Load the complete word. Reserved-bit corruption is authenticated
	// runtime corruption, not a public stale-handle result.
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerControlOffset)
	// R8 contains the exact ordinal generation for this slot. Validate the
	// complete word before constructing the desired transition word.
	emitWorkerValidateTLSControlAtRdi(e, func() {
		emitWorkerFatalTLSControl(e)
	})
	e.MovEdxEax()
	e.Emit(0x81, 0xe2)
	emitWorkerUint32(e, int(linuxX64MemoryWorkerControlStateMask))
	e.CmpEdxImm32(int32(from))
	fromAt := e.JzRel32()
	emitWorkerFatalTLSControl(e)
	patchMemoryRuntimeJump(e, fromAt, len(e.Buf))
	// RAX remains the complete expected word. Build the complete desired
	// word from it, then compare-exchange the whole atomic u64.
	e.MovR8Rax()
	e.Emit(0x49, 0x83, 0xe0, 0xfc)     // and r8, ^state_mask
	e.Emit(0x49, 0x83, 0xc8, byte(to)) // or r8, to
	e.AddRdiImm32(linuxX64MemoryWorkerControlOffset)
	e.LockCmpxchgMem64RdiPtrR8()
	successAt := e.JzRel32()
	emitWorkerFatalTLSControl(e)
	patchMemoryRuntimeJump(e, successAt, len(e.Buf))
}

func emitWorkerAtomicRootCount(e *x64.Emitter, rootLocal int32, delta int) {
	emitWorkerLoadRootToRdi(e, rootLocal)
	e.AddRdiImm32(linuxX64MemoryRootWorkerCountOffset)
	if delta > 0 {
		e.MovR8dImm32(uint32(delta))
	} else {
		e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff) // mov r8, -1
	}
	e.LockXaddMem64RdiPtrR8()
}

func emitWorkerValidateTLSPointer(
	e *x64.Emitter,
	rootLocal int32,
	tlsLocal int32,
	attach bool,
) {
	emitWorkerLoadRootToRdi(e, rootLocal)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	e.Emit(0x48, 0x85, 0xd2) // test rdx, rdx
	arenaExistsAt := e.JnzRel32()
	emitWorkerStaleLockedReturn(e, attach)
	patchMemoryRuntimeJump(e, arenaExistsAt, len(e.Buf))
	e.MovRaxFromRbpDisp(tlsLocal)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	inRangeStartAt := e.JaeRel32()
	emitWorkerStaleLockedReturn(e, attach)
	patchMemoryRuntimeJump(e, inRangeStartAt, len(e.Buf))
	e.Emit(0x48, 0x29, 0xd0) // sub rax, rdx
	e.CmpRaxImm32(linuxX64MemoryWorkerArenaBytes)
	inRangeEndAt := emitWorkerJbRel32(e)
	emitWorkerStaleLockedReturn(e, attach)
	patchMemoryRuntimeJump(e, inRangeEndAt, len(e.Buf))
	e.Emit(0x48, 0xf7, 0xc0)
	emitWorkerUint32(e, linuxX64MemoryWorkerSlotBytes-1)
	alignedAt := e.JzRel32()
	emitWorkerStaleLockedReturn(e, attach)
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	e.Emit(0x48, 0xc1, 0xe8, byte(linuxX64MemoryWorkerSlotShift))
	e.AddRaxImm32(1)
	e.MovR8Rax()
	e.MovRaxFromRbpDisp(tlsLocal)
	e.MovRdiRax()
	emitWorkerValidateTLSControlAtRdi(e, func() {
		emitWorkerStaleLockedReturn(e, attach)
	})
	e.MovEdxEax()
	e.Emit(0x81, 0xe2)
	emitWorkerUint32(e, int(linuxX64MemoryWorkerControlStateMask))
	e.CmpEdxImm32(0)
	emptyAt := e.JzRel32()
	e.CmpEdxImm32(int32(linuxX64MemoryWorkerStateDetached))
	detachedAt := e.JzRel32()
	stateValidAt := e.JmpRel32()
	stateRejectAt := len(e.Buf)
	emitWorkerStaleLockedReturn(e, attach)
	stateReadyAt := len(e.Buf)
	patchMemoryRuntimeJump(e, emptyAt, stateRejectAt)
	patchMemoryRuntimeJump(e, detachedAt, stateRejectAt)
	patchMemoryRuntimeJump(e, stateValidAt, stateReadyAt)
	// Control validation must complete before reading self or any other
	// non-control field.
	e.MovRdxFromRdiDisp(linuxX64MemoryWorkerSelfOffset)
	e.MovRaxFromRbpDisp(tlsLocal)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	selfAt := e.JzRel32()
	emitWorkerStaleLockedReturn(e, attach)
	patchMemoryRuntimeJump(e, selfAt, len(e.Buf))
}

// emitWorkerValidateTLSControlAtRdi performs the acquire control-word load
// required before any non-control slot field. R8 contains the exact ordinal
// generation derived from the authenticated slot base. A generation mismatch
// is a stable stale-handle result for the public caller; reserved-bit
// corruption is an authenticated fatal70 condition.
func emitWorkerValidateTLSControlAtRdi(e *x64.Emitter, invalid func()) {
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerControlOffset)
	e.MovRdxRax()
	e.Emit(0x81, 0xe2)
	emitWorkerUint32(e, int(linuxX64MemoryWorkerControlReservedMask))
	reservedAt := e.JzRel32()
	emitWorkerFatalTLSControl(e)
	patchMemoryRuntimeJump(e, reservedAt, len(e.Buf))
	e.MovRdxRax()
	e.Emit(0x48, 0xc1, 0xea, 0x20)
	e.Emit(0x4c, 0x39, 0xc2) // cmp rdx, r8
	generationAt := e.JzRel32()
	invalid()
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
}

func emitWorkerFatalTLSControl(e *x64.Emitter) {
	emitWorkerFatalDiagnostic(
		e,
		linuxX64MemoryWorkerControlFatalDiagnostic,
		runtimeabi.MemoryRuntimeV2FatalMessage,
	)
}

func emitWorkerFatalFSRestoreFailure(e *x64.Emitter) {
	emitWorkerFatalDiagnostic(
		e,
		runtimeabi.MemoryRuntimeV2WorkerFSRestoreFatalDiagnosticCode,
		runtimeabi.MemoryRuntimeV2WorkerFatalMessage,
	)
}

func emitWorkerFatalDiagnostic(
	e *x64.Emitter,
	code string,
	lookup func(string) (string, bool),
) {
	message, ok := lookup(code)
	if !ok {
		panic("missing worker fatal diagnostic")
	}
	e.MovEdiImm32(uint32(runtimeabi.MemoryRuntimeV2FatalRawWriteFD))
	leaAt := e.LeaRsiRipDisp()
	e.MovEdxImm32(uint32(len(message)))
	e.MovEaxImm32(linuxSysWrite)
	e.Syscall()
	e.MovEdiImm32(uint32(runtimeabi.MemoryRuntimeV2FatalExitCode))
	e.MovEaxImm32(linuxSysExitGroup)
	e.Syscall()
	e.Emit(0x0f, 0x0b)
	messageAt := len(e.Buf)
	e.Emit([]byte(message)...)
	if err := x64.PatchRel32(e.Buf, leaAt, messageAt); err != nil {
		panic(err)
	}
}

func emitWorkerStaleLockedReturn(e *x64.Emitter, attach bool) {
	if attach {
		emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	} else {
		emitWorkerDetachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	}
}

func emitWorkerRequireTLSStateForActivate(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(workerAttachLocalExistingTLS)
	e.MovRdiRax()
	emitWorkerValidateTLSControlAtRdi(e, func() {
		emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	})
	e.MovEdxEax()
	e.Emit(0x81, 0xe2)
	emitWorkerUint32(e, int(linuxX64MemoryWorkerControlStateMask))
	e.CmpEdxImm32(int32(linuxX64MemoryWorkerStatePrepared))
	preparedAt := e.JzRel32()
	e.CmpEdxImm32(int32(linuxX64MemoryWorkerStateActive))
	notActiveAt := e.JnzRel32()
	emitWorkerAttachLockedReturn(
		e,
		runtimeabi.MemoryRuntimeV2StatusWorkerAlreadyAttached,
	)
	patchMemoryRuntimeJump(e, notActiveAt, len(e.Buf))
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, preparedAt, len(e.Buf))
}

func emitWorkerRequirePreparedFields(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(workerAttachLocalExistingTLS)
	e.MovRdiRax()
	checks := []struct {
		slotOffset int32
		local      int32
	}{
		{linuxX64MemoryWorkerIDOffset, workerAttachLocalWorkerID},
		{linuxX64MemoryWorkerDomainOffset, workerAttachLocalDomain},
		{linuxX64MemoryWorkerSchedulerOffset, workerAttachLocalScheduler},
	}
	for _, check := range checks {
		e.MovRaxFromRdiDisp(check.slotOffset)
		emitWorkerMovRdxFromRbpDisp(e, check.local)
		e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
		matchedAt := e.JzRel32()
		emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, matchedAt, len(e.Buf))
	}
}

func emitWorkerRequireTLSStateForDetach(
	e *x64.Emitter,
	want uint32,
	abort bool,
) {
	e.MovRaxFromRbpDisp(workerDetachLocalTLS)
	e.MovRdiRax()
	emitWorkerValidateTLSControlAtRdi(e, func() {
		emitWorkerDetachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	})
	e.MovEdxEax()
	e.Emit(0x81, 0xe2)
	emitWorkerUint32(e, int(linuxX64MemoryWorkerControlStateMask))
	e.CmpEdxImm32(int32(want))
	wantedAt := e.JzRel32()
	e.CmpEdxImm32(int32(linuxX64MemoryWorkerStateDetached))
	notDetachedAt := e.JnzRel32()
	emitWorkerDetachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, notDetachedAt, len(e.Buf))
	if abort {
		emitWorkerDetachLockedReturn(
			e,
			runtimeabi.MemoryRuntimeV2StatusWorkerAlreadyAttached,
		)
	} else {
		emitWorkerDetachLockedReturn(
			e,
			runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached,
		)
	}
	patchMemoryRuntimeJump(e, wantedAt, len(e.Buf))
}

func emitWorkerLoadFSQword(e *x64.Emitter, offset int) {
	e.Emit(0x64, 0x48, 0x8b, 0x04, 0x25)
	emitWorkerUint32(e, offset)
}

func emitWorkerJbRel32(e *x64.Emitter) int {
	e.Emit(0x0f, 0x82, 0, 0, 0, 0)
	return len(e.Buf) - 4
}

func emitWorkerMovRdxImm64(e *x64.Emitter, value uint64) {
	e.Emit(0x48, 0xba)
	emitWorkerUint64(e, value)
}

func emitWorkerMovRdxFromRbpDisp(e *x64.Emitter, disp int32) {
	e.Emit(0x48, 0x8b, 0x95)
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], uint32(disp))
	e.Emit(raw[:]...)
}

func emitWorkerLeaRsiRbpDisp(e *x64.Emitter, disp int32) {
	e.Emit(0x48, 0x8d, 0xb5)
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], uint32(disp))
	e.Emit(raw[:]...)
}

func emitWorkerUint32(e *x64.Emitter, value int) {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], uint32(value))
	e.Emit(raw[:]...)
}

func emitWorkerUint64(e *x64.Emitter, value uint64) {
	var raw [8]byte
	binary.LittleEndian.PutUint64(raw[:], value)
	e.Emit(raw[:]...)
}
