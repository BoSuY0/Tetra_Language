package memrt

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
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
	workerAttachLocalRemoteArena       = -80
	workerAttachLocalRoute             = -88
	workerAttachLocalRemoteShard       = -96
	workerAttachLocalRouteHandle       = -104
	workerAttachFrameBytes             = 112
)

const (
	workerDetachLocalTLS   int32 = -8
	workerDetachLocalMode        = -16
	workerDetachLocalRoot        = -24
	workerDetachLocalFS          = -32
	workerDetachLocalErrno       = -40
	workerDetachFrameBytes       = allocateFrameBytes
)

// buildLinuxX64WorkerCandidateObject remains package-private and intentionally
// fails full-provider validation until the remaining frozen v2 symbols exist.
func buildLinuxX64WorkerCandidateObject() (*tobj.Object, error) {
	obj, err := buildLinuxX64LifecycleCandidateObject()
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
		var rootRelocAt int
		switch contract.Name {
		case runtimeabi.MemoryRuntimeWorkerAttachV2Symbol:
			rootRelocAt = emitMemoryRuntimeWorkerAttachV2(emitter)
		case runtimeabi.MemoryRuntimeWorkerDetachV2Symbol:
			rootRelocAt = emitMemoryRuntimeWorkerDetachV2(emitter)
		default:
			return nil, fmt.Errorf(
				"unsupported memory runtime worker symbol %q",
				contract.Name,
			)
		}
		obj.Relocs = append(obj.Relocs, tobj.Reloc{
			Kind: tobj.RelocDataDisp32,
			At:   uint32(rootRelocAt),
		})
	}
	obj.Code = emitter.Buf
	return obj, nil
}

func emitMemoryRuntimeWorkerAttachV2(e *x64.Emitter) int {
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(workerAttachFrameBytes)
	e.MovMem64RbpDispRdi(workerAttachLocalWorkerID)
	e.MovMem64RbpDispRsi(workerAttachLocalDomain)
	e.MovMem64RbpDispRdx(workerAttachLocalScheduler)
	e.MovMem64RbpDispRcx(workerAttachLocalExistingTLS)
	e.MovMem64RbpDispR8(workerAttachLocalMode)
	rootRelocAt := emitLinuxX64MemoryRootAddress(e)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(workerAttachLocalRoot)
	emitWorkerRequireActiveLifecycle(e, workerAttachLocalRoot, false, true)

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

	e.MovRaxFromRbpDisp(workerAttachLocalMode)
	e.CmpRaxImm32(int32(runtimeabi.MemoryWorkerAttachCurrentMainV2))
	modeMainAt := e.JzRel32()
	e.CmpRaxImm32(int32(runtimeabi.MemoryWorkerAttachPrepareCloneV2))
	modePrepareAt := e.JzRel32()
	e.CmpRaxImm32(int32(runtimeabi.MemoryWorkerAttachActivateCloneV2))
	modeActivateAt := e.JzRel32()
	emitWorkerAttachReturn(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)

	modeMainTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, modeMainAt, modeMainTarget)
	emitMemoryRuntimeWorkerAttachMain(e)

	modePrepareTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, modePrepareAt, modePrepareTarget)
	emitMemoryRuntimeWorkerPrepareClone(e)

	modeActivateTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, modeActivateAt, modeActivateTarget)
	emitMemoryRuntimeWorkerActivateClone(e)
	return rootRelocAt
}

func emitMemoryRuntimeWorkerAttachMain(e *x64.Emitter) {
	emitWorkerAcquireRegistryLock(e, workerAttachLocalRoot)
	emitWorkerRequireActiveLifecycle(e, workerAttachLocalRoot, true, true)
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
	emitWorkerAllocateTLSRecord(
		e,
		linuxX64MemoryWorkerStatePrepared,
		workerAttachLocalCurrentFS,
	)
	emitWorkerEnsureRemoteRoute(e)

	e.MovEdiImm32(linuxArchSetFS)
	e.MovRaxFromRbpDisp(workerAttachLocalSlot)
	e.MovRsiRax()
	e.MovEaxImm32(linuxSysArchPrctl)
	e.Syscall()
	e.TestRaxRax()
	fsSetAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(workerAttachLocalErrno)
	emitWorkerPublishTLSState(e, linuxX64MemoryWorkerStateDetached)
	emitWorkerAttachLockedOSError(e)
	patchMemoryRuntimeJump(e, fsSetAt, len(e.Buf))
	emitWorkerPublishTLSState(e, linuxX64MemoryWorkerStateActive)
	emitWorkerAtomicRootCount(e, workerAttachLocalRoot, 1)
	emitWorkerRecheckAfterMainPublication(e)
	emitWorkerPublishRemoteRouteOpen(e)
	emitWorkerAttachLockedSuccess(e)
}

func emitMemoryRuntimeWorkerPrepareClone(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(workerAttachLocalExistingTLS)
	e.TestRaxRax()
	existingZeroAt := e.JzRel32()
	emitWorkerAttachReturn(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, existingZeroAt, len(e.Buf))
	emitWorkerAcquireRegistryLock(e, workerAttachLocalRoot)
	emitWorkerRequireActiveLifecycle(e, workerAttachLocalRoot, true, true)
	e.XorEaxEax()
	e.MovMem64RbpDispRax(workerAttachLocalCurrentFS)
	emitWorkerAllocateTLSRecord(
		e,
		linuxX64MemoryWorkerStatePrepared,
		workerAttachLocalCurrentFS,
	)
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
	emitWorkerRequireActiveLifecycle(e, workerAttachLocalRoot, true, true)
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
	emitWorkerPublishTLSState(e, linuxX64MemoryWorkerStateActive)
	emitWorkerRecheckAfterActivation(e)
	emitWorkerPublishRemoteRouteOpen(e)
	emitWorkerAttachLockedSuccess(e)
}

func emitWorkerRecheckAfterMainPublication(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, workerAttachLocalRoot)
	e.MovEaxFromRdiDisp(linuxX64MemoryRootStateOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleActive))
	activeAt := e.JzRel32()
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
	emitWorkerAttachLockedOSError(e)
	patchMemoryRuntimeJump(e, fsRestoredAt, len(e.Buf))
	emitWorkerPublishTLSState(e, linuxX64MemoryWorkerStateDetached)
	emitWorkerAtomicRootCount(e, workerAttachLocalRoot, -1)
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
}

func emitWorkerRecheckAfterPreparedPublication(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, workerAttachLocalRoot)
	e.MovEaxFromRdiDisp(linuxX64MemoryRootStateOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleActive))
	activeAt := e.JzRel32()
	emitWorkerPublishTLSState(e, linuxX64MemoryWorkerStateDetached)
	emitWorkerAtomicRootCount(e, workerAttachLocalRoot, -1)
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
}

func emitWorkerRecheckAfterActivation(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, workerAttachLocalRoot)
	e.MovEaxFromRdiDisp(linuxX64MemoryRootStateOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleActive))
	activeAt := e.JzRel32()
	emitWorkerPublishTLSState(e, linuxX64MemoryWorkerStatePrepared)
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
}

func emitMemoryRuntimeWorkerDetachV2(e *x64.Emitter) int {
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(workerDetachFrameBytes)
	e.MovMem64RbpDispRdi(workerDetachLocalTLS)
	e.MovMem64RbpDispRsi(workerDetachLocalMode)
	rootRelocAt := emitLinuxX64MemoryRootAddress(e)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(workerDetachLocalRoot)
	emitWorkerRequireActiveLifecycle(e, workerDetachLocalRoot, false, false)
	e.MovRaxFromRbpDisp(workerDetachLocalMode)
	e.CmpRaxImm32(int32(runtimeabi.MemoryWorkerDetachCurrentV2))
	modeCurrentAt := e.JzRel32()
	e.CmpRaxImm32(int32(runtimeabi.MemoryWorkerDetachAbortPreparedV2))
	modeAbortAt := e.JzRel32()
	emitWorkerDetachReturn(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)

	modeCurrentTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, modeCurrentAt, modeCurrentTarget)
	emitMemoryRuntimeWorkerDetachCurrent(e)

	modeAbortTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, modeAbortAt, modeAbortTarget)
	emitMemoryRuntimeWorkerAbortPrepared(e)
	return rootRelocAt
}

func emitMemoryRuntimeWorkerDetachCurrent(e *x64.Emitter) {
	emitWorkerAcquireRegistryLock(e, workerDetachLocalRoot)
	emitWorkerRequireActiveLifecycle(e, workerDetachLocalRoot, true, false)
	emitWorkerValidateTLSPointer(
		e,
		workerDetachLocalRoot,
		workerDetachLocalTLS,
		false,
	)
	emitWorkerRequireTLSStateForDetach(e, linuxX64MemoryWorkerStateActive, false)
	emitWorkerArchGetFS(e, workerDetachLocalFS)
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
	emitWorkerLoadFSQword(e, linuxX64MemoryWorkerSelfOffset)
	emitWorkerMovRdxFromRbpDisp(e, workerDetachLocalTLS)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	selfMatchesAt := e.JzRel32()
	emitWorkerDetachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, selfMatchesAt, len(e.Buf))
	emitWorkerCloseRemoteRoute(e)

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
	emitWorkerPublishDetachedTLSState(e)
	emitWorkerPublishRemoteRouteRevoked(e, false)
	emitWorkerAtomicRootCount(e, workerDetachLocalRoot, -1)
	emitWorkerDetachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)
}

func emitMemoryRuntimeWorkerAbortPrepared(e *x64.Emitter) {
	emitWorkerAcquireRegistryLock(e, workerDetachLocalRoot)
	emitWorkerRequireActiveLifecycle(e, workerDetachLocalRoot, true, false)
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
	emitWorkerPublishRemoteRouteRevoked(e, true)
	emitWorkerPublishDetachedTLSState(e)
	emitWorkerAtomicRootCount(e, workerDetachLocalRoot, -1)
	emitWorkerDetachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)
}

func emitWorkerRequireActiveLifecycle(
	e *x64.Emitter,
	rootLocal int32,
	locked bool,
	attach bool,
) {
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
	e.XorEaxEax()
	e.MovR8dImm32(1)
	e.LockCmpxchgMem32RdiPtrR8d()
	acquiredAt := e.JzRel32()
	e.Emit(0xf3, 0x90) // pause
	retryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryJumpAt, retryAt)
	patchMemoryRuntimeJump(e, acquiredAt, len(e.Buf))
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
	e.MovRdxFromRdiDisp(linuxX64MemoryWorkerSelfOffset)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	selfAt := e.JzRel32()
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, selfAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerControlOffset)
	e.MovRdxRax()
	e.Emit(0x48, 0xc1, 0xea, 0x20) // shr rdx, 32
	e.Emit(0x4c, 0x39, 0xc2)       // cmp rdx, r8
	generationAt := e.JzRel32()
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
	e.MovEdxEax()
	e.CmpEdxImm32(int32(linuxX64MemoryWorkerStateActive))
	notActiveAt := e.JnzRel32()
	emitWorkerAttachLockedReturn(
		e,
		runtimeabi.MemoryRuntimeV2StatusWorkerAlreadyAttached,
	)
	patchMemoryRuntimeJump(e, notActiveAt, len(e.Buf))
	e.CmpEdxImm32(int32(linuxX64MemoryWorkerStateDetached))
	notDetachedAt := e.JnzRel32()
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, notDetachedAt, len(e.Buf))
	emitWorkerAttachLockedReturn(
		e,
		runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached,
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
	e.MovMem64RdiDispRax(linuxX64MemoryWorkerControlOffset)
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

func emitWorkerPublishTLSState(e *x64.Emitter, state uint32) {
	e.MovRaxFromRbpDisp(workerAttachLocalSlot)
	e.MovRdiRax()
	emitWorkerPublishStateAtRdi(e, state)
}

func emitWorkerPublishDetachedTLSState(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(workerDetachLocalTLS)
	e.MovRdiRax()
	emitWorkerPublishStateAtRdi(e, linuxX64MemoryWorkerStateDetached)
}

func emitWorkerPublishStateAtRdi(e *x64.Emitter, state uint32) {
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)        // shr rax, 32
	e.Emit(0x48, 0xc1, 0xe0, 0x20)        // shl rax, 32
	e.Emit(0x48, 0x83, 0xc8, byte(state)) // or rax, state
	e.MovR8Rax()
	e.AddRdiImm32(linuxX64MemoryWorkerControlOffset)
	e.XchgMem64RdiPtrR8()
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
	e.MovRdxFromRdiDisp(linuxX64MemoryWorkerSelfOffset)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	selfAt := e.JzRel32()
	emitWorkerStaleLockedReturn(e, attach)
	patchMemoryRuntimeJump(e, selfAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20) // shr rax, 32
	e.Emit(0x4c, 0x39, 0xc0)       // cmp rax, r8
	generationAt := e.JzRel32()
	emitWorkerStaleLockedReturn(e, attach)
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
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
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerControlOffset)
	e.Emit(0x48, 0x89, 0xc2)       // mov rdx, rax
	e.Emit(0x48, 0xc1, 0xea, 0x20) // shr rdx, 32
	e.Emit(0x48, 0x85, 0xd2)       // test rdx, rdx
	generationAt := e.JnzRel32()
	emitWorkerAttachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
	e.CmpEaxImm32(int32(linuxX64MemoryWorkerStatePrepared))
	preparedAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemoryWorkerStateActive))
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
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerControlOffset)
	e.Emit(0x48, 0x89, 0xc2)       // mov rdx, rax
	e.Emit(0x48, 0xc1, 0xea, 0x20) // shr rdx, 32
	e.Emit(0x48, 0x85, 0xd2)       // test rdx, rdx
	generationAt := e.JnzRel32()
	emitWorkerDetachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
	e.CmpEaxImm32(int32(want))
	wantedAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemoryWorkerStateDetached))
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
