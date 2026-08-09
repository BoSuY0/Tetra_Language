package memrt

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// Lifecycle state is the first aligned dword in the private root. Transitional
// states are admission barriers: later worker/domain/allocator operations must
// enter only while ACTIVE and recheck ACTIVE after publishing their counters.
const (
	linuxX64MemoryLifecycleUninitialized uint32 = iota
	linuxX64MemoryLifecycleInitializing
	linuxX64MemoryLifecycleActive
	linuxX64MemoryLifecycleShuttingDown
	linuxX64MemoryLifecycleShutDown
)

// buildLinuxX64LifecycleCandidateObject is deliberately package-private. It
// emits executable init_v2 and shutdown_v2 beside the exact v1 provider, but it
// remains an invalid partial provider until every frozen v2 function exists.
func buildLinuxX64LifecycleCandidateObject() (*tobj.Object, error) {
	obj, err := BuildLinuxX64Object()
	if err != nil {
		return nil, err
	}
	emitter := &x64.Emitter{Buf: append([]byte(nil), obj.Code...)}
	obj.Symbols = append([]tobj.Symbol(nil), obj.Symbols...)
	obj.Relocs = append([]tobj.Reloc(nil), obj.Relocs...)
	contracts := runtimeabi.MemoryRuntimeV2SymbolContracts()
	if len(contracts) < 2 ||
		contracts[0].Name != runtimeabi.MemoryRuntimeInitV2Symbol ||
		contracts[1].Name != runtimeabi.MemoryRuntimeShutdownV2Symbol {
		return nil, fmt.Errorf("memory runtime v2 lifecycle contract order changed")
	}
	for _, contract := range contracts[:2] {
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
		case runtimeabi.MemoryRuntimeInitV2Symbol:
			rootRelocAt = emitMemoryRuntimeInitV2(emitter)
		case runtimeabi.MemoryRuntimeShutdownV2Symbol:
			rootRelocAt = emitMemoryRuntimeShutdownV2(emitter)
		default:
			return nil, fmt.Errorf(
				"unsupported memory runtime lifecycle symbol %q",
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

func emitLinuxX64MemoryRootAddress(e *x64.Emitter) int {
	e.Emit(0x48, 0x8d, 0x3d, 0, 0, 0, 0) // lea rdi, [rip+object_data]
	relocAt := len(e.Buf) - 4
	e.AddRdiImm32(linuxX64MemoryRootAlignment - 1)
	e.AndRdiImm32(-linuxX64MemoryRootAlignment)
	return relocAt
}

// emitMemoryRuntimeInitV2 preserves the frozen SysV 0/2 contract:
// rax=status and rdx=process-root handle.
func emitMemoryRuntimeInitV2(e *x64.Emitter) int {
	rootRelocAt := emitLinuxX64MemoryRootAddress(e)
	retryAt := len(e.Buf)
	e.XorEaxEax()
	e.MovR8dImm32(linuxX64MemoryLifecycleInitializing)
	e.LockCmpxchgMem32RdiPtrR8d()
	initializeAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleActive))
	activeAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleInitializing))
	waitInitializingAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleShuttingDown))
	waitShutdownAt := e.JzRel32()

	emitMemoryRuntimeV2Status(e, runtimeabi.MemoryRuntimeV2StatusShutDown)
	e.XorEdxEdx()
	e.Ret()

	waitAt := len(e.Buf)
	patchMemoryRuntimeJump(e, waitInitializingAt, waitAt)
	patchMemoryRuntimeJump(e, waitShutdownAt, waitAt)
	e.Emit(0xf3, 0x90) // pause
	retryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryJumpAt, retryAt)

	initializeTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, initializeAt, initializeTarget)
	emitMemoryRuntimeProcessHandle(e)
	e.MovMem64RdiDispRax(linuxX64MemoryRootProcessHandleOffset)
	emitMemoryRuntimeProviderDigest(e)
	emitMemoryRuntimeAtomicState(e, linuxX64MemoryLifecycleActive)

	activeTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, activeAt, activeTarget)
	emitMemoryRuntimeV2Status(e, runtimeabi.MemoryRuntimeV2StatusOK)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootProcessHandleOffset)
	e.Ret()
	return rootRelocAt
}

// emitMemoryRuntimeShutdownV2 preserves the frozen SysV 0/1 contract. The
// worker registry lock and SHUTTING_DOWN publication close admission before
// counters are inspected.
func emitMemoryRuntimeShutdownV2(e *x64.Emitter) int {
	e.PushR12()
	e.PushR13()
	rootRelocAt := emitLinuxX64MemoryRootAddress(e)
	e.Emit(0x49, 0x89, 0xfc) // mov r12, rdi
	retryAt := len(e.Buf)
	emitMemoryRuntimeShutdownAcquireWorkerLock(e)
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.MovEaxFromRdiDisp(linuxX64MemoryRootStateOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleActive))
	claimedAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleUninitialized))
	notInitializedAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleShutDown))
	shutDownAt := e.JzRel32()
	emitMemoryRuntimeShutdownReleaseWorkerLock(e)
	e.Emit(0xf3, 0x90) // pause while init or another transition completes
	retryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryJumpAt, retryAt)

	notInitializedTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, notInitializedAt, notInitializedTarget)
	emitMemoryRuntimeShutdownReleaseWorkerLock(e)
	emitMemoryRuntimeShutdownReturn(
		e,
		runtimeabi.MemoryRuntimeV2StatusNotInitialized,
	)

	shutDownTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, shutDownAt, shutDownTarget)
	emitMemoryRuntimeShutdownReleaseWorkerLock(e)
	emitMemoryRuntimeShutdownReturn(e, runtimeabi.MemoryRuntimeV2StatusShutDown)

	claimedTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, claimedAt, claimedTarget)
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	emitMemoryRuntimeAtomicState(e, linuxX64MemoryLifecycleShuttingDown)
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	domainNotEmptyAt := emitMemoryRuntimeCounterNonzeroJump(
		e,
		linuxX64MemoryRootNonprocessCountOffset,
	)
	busyJumps := []int{
		emitMemoryRuntimeCounterNonzeroJump(
			e,
			linuxX64MemoryRootWorkerCountOffset,
		),
		emitMemoryRuntimeCounterNonzeroJump(
			e,
			linuxX64MemoryRootLiveCountOffset,
		),
		emitMemoryRuntimeCounterNonzeroJump(
			e,
			linuxX64MemoryRootRemoteCountOffset,
		),
	}
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.MovRaxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	e.TestRaxRax()
	noArenaAt := e.JzRel32()
	e.MovRdiRax()
	e.Emit(0xbe)
	emitWorkerUint32(e, linuxX64MemoryWorkerArenaBytes)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	unmappedAt := e.JgeRel32()
	e.NegEax()
	e.Emit(0x41, 0x89, 0xc5) // mov r13d, eax
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	emitMemoryRuntimeAtomicState(e, linuxX64MemoryLifecycleActive)
	emitMemoryRuntimeShutdownReleaseWorkerLock(e)
	emitMemoryRuntimeShutdownOSError(e)
	patchMemoryRuntimeJump(e, unmappedAt, len(e.Buf))
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.XorEaxEax()
	e.MovMem64RdiDispRax(linuxX64MemoryRootWorkerArenaOffset)
	patchMemoryRuntimeJump(e, noArenaAt, len(e.Buf))
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDomainArenaOffset)
	e.TestRaxRax()
	noDomainArenaAt := e.JzRel32()
	e.MovRdiRax()
	e.Emit(0xbe)
	emitWorkerUint32(e, linuxX64MemoryDomainArenaBytes)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	domainUnmappedAt := e.JgeRel32()
	e.NegEax()
	e.Emit(0x41, 0x89, 0xc5) // mov r13d, eax
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	emitMemoryRuntimeAtomicState(e, linuxX64MemoryLifecycleActive)
	emitMemoryRuntimeShutdownReleaseWorkerLock(e)
	emitMemoryRuntimeShutdownOSError(e)
	patchMemoryRuntimeJump(e, domainUnmappedAt, len(e.Buf))
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.XorEaxEax()
	e.MovMem64RdiDispRax(linuxX64MemoryRootDomainArenaOffset)
	patchMemoryRuntimeJump(e, noDomainArenaAt, len(e.Buf))
	emitMemoryRuntimeShutdownLargeCacheStorage(e)
	emitMemoryRuntimeShutdownRemoteArena(e)
	emitMemoryRuntimeShutdownSpanStorage(e)
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.MovRaxFromRdiDisp(linuxX64MemoryRootPageMapArenaOffset)
	e.TestRaxRax()
	noPageMapAt := e.JzRel32()
	e.MovRdiRax()
	e.Emit(0xbe)
	emitWorkerUint32(e, linuxX64MemoryPageMapArenaBytes)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	pageMapUnmappedAt := e.JgeRel32()
	e.NegEax()
	e.Emit(0x41, 0x89, 0xc5) // mov r13d, eax
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	emitMemoryRuntimeAtomicState(e, linuxX64MemoryLifecycleActive)
	emitMemoryRuntimeShutdownReleaseWorkerLock(e)
	emitMemoryRuntimeShutdownOSError(e)
	patchMemoryRuntimeJump(e, pageMapUnmappedAt, len(e.Buf))
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.XorEaxEax()
	e.MovMem64RdiDispRax(linuxX64MemoryRootPageMapArenaOffset)
	e.MovMem64RdiDispRax(linuxX64MemoryRootPageMapNodeCountOffset)
	patchMemoryRuntimeJump(e, noPageMapAt, len(e.Buf))
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDirectMetadataOffset)
	e.TestRaxRax()
	noDirectMetadataAt := e.JzRel32()
	e.MovRdiRax()
	e.Emit(0xbe)
	emitWorkerUint32(e, linuxX64MemoryDirectMetadataArenaBytes)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	directMetadataUnmappedAt := e.JgeRel32()
	e.NegEax()
	e.Emit(0x41, 0x89, 0xc5) // mov r13d, eax
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	emitMemoryRuntimeAtomicState(e, linuxX64MemoryLifecycleActive)
	emitMemoryRuntimeShutdownReleaseWorkerLock(e)
	emitMemoryRuntimeShutdownOSError(e)
	patchMemoryRuntimeJump(e, directMetadataUnmappedAt, len(e.Buf))
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.XorEaxEax()
	e.MovMem64RdiDispRax(linuxX64MemoryRootDirectMetadataOffset)
	patchMemoryRuntimeJump(e, noDirectMetadataAt, len(e.Buf))
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	emitMemoryRuntimeAtomicState(e, linuxX64MemoryLifecycleShutDown)
	emitMemoryRuntimeShutdownReleaseWorkerLock(e)
	emitMemoryRuntimeShutdownReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)

	domainNotEmptyTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, domainNotEmptyAt, domainNotEmptyTarget)
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	emitMemoryRuntimeAtomicState(e, linuxX64MemoryLifecycleActive)
	emitMemoryRuntimeShutdownReleaseWorkerLock(e)
	emitMemoryRuntimeShutdownReturn(
		e,
		runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty,
	)

	busyTarget := len(e.Buf)
	for _, jump := range busyJumps {
		patchMemoryRuntimeJump(e, jump, busyTarget)
	}
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	emitMemoryRuntimeAtomicState(e, linuxX64MemoryLifecycleActive)
	emitMemoryRuntimeShutdownReleaseWorkerLock(e)
	emitMemoryRuntimeShutdownReturn(e, runtimeabi.MemoryRuntimeV2StatusBusy)
	return rootRelocAt
}

func emitMemoryRuntimeShutdownAcquireWorkerLock(e *x64.Emitter) {
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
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

func emitMemoryRuntimeShutdownReleaseWorkerLock(e *x64.Emitter) {
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.AddRdiImm32(linuxX64MemoryRootWorkerRegistryLockOffset)
	e.Emit(0x45, 0x31, 0xc0) // xor r8d, r8d
	e.XchgMem32RdiPtrR8d()
}

func emitMemoryRuntimeShutdownReturn(
	e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	emitMemoryRuntimeV2Status(e, status)
	e.PopR13()
	e.PopR12()
	e.Ret()
}

func emitMemoryRuntimeShutdownOSError(e *x64.Emitter) {
	e.MovEaxR13d()
	e.MovEcxEax()
	e.MovRaxRcx()
	e.ShlRaxImm8(32)
	e.MovEcxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusOSError))
	e.Emit(0x48, 0x09, 0xc8) // or rax, rcx
	e.PopR13()
	e.PopR12()
	e.Ret()
}

func emitMemoryRuntimeCounterNonzeroJump(e *x64.Emitter, offset int) int {
	e.Emit(0x48, 0x83, 0x7f, byte(offset), 0x00) // cmp qword [rdi+offset], 0
	return e.JnzRel32()
}

func emitMemoryRuntimeAtomicState(e *x64.Emitter, state uint32) {
	e.MovR8dImm32(state)
	e.XchgMem32RdiPtrR8d()
}

func emitMemoryRuntimeV2Status(
	e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	word := runtimeabi.PackMemoryRuntimeV2Status(status, 0)
	if word > uint64(^uint32(0)) {
		panic("memory runtime v2 status does not fit the frozen zero-detail word")
	}
	e.MovEaxImm32(uint32(word))
}

func emitMemoryRuntimeProviderDigest(e *x64.Emitter) {
	digest := runtimeabi.MemoryRuntimeV2FullProviderDigest()
	for word := 0; word < len(digest)/8; word++ {
		e.Emit(0x48, 0xb8) // movabs rax, provider digest word
		var raw [8]byte
		binary.LittleEndian.PutUint64(
			raw[:],
			binary.LittleEndian.Uint64(digest[word*8:]),
		)
		e.Emit(raw[:]...)
		e.MovMem64RdiDispRax(
			int32(linuxX64MemoryRootProviderDigestOffset + word*8),
		)
	}
}

func emitMemoryRuntimeProcessHandle(e *x64.Emitter) {
	e.Emit(0x48, 0xb8) // movabs rax, frozen process root domain handle
	var raw [8]byte
	binary.LittleEndian.PutUint64(
		raw[:],
		runtimeabi.MemoryProcessRootDomainHandleV2,
	)
	e.Emit(raw[:]...)
}
