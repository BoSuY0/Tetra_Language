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

const (
	initLocalOutput int32 = -8 * (iota + 1)
	initLocalRoot
	initLocalDomainArena
	initLocalAuthorityArena
	initLocalErrno
	initFrameBytes = 48
)

// emitMemoryRuntimeInitV2 implements the frozen SysV 1/1 contract. The sole
// output is the caller-owned 16-byte MemoryDomainBindingV1 at rdi; rax is the
// packed status word. No binding is returned in registers.
func emitMemoryRuntimeInitV2(e *x64.Emitter) int {
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(initFrameBytes)
	e.MovMem64RbpDispRdi(initLocalOutput)
	rootRelocAt := emitLinuxX64MemoryRootAddress(e)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(initLocalRoot)
	e.AddRdiImm32(linuxX64MemoryRootStateOffset)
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

	emitMemoryRuntimeInitZeroOutput(e, false, false)
	emitMemoryRuntimeInitReturn(e, runtimeabi.MemoryRuntimeV2StatusShutDown)

	waitAt := len(e.Buf)
	patchMemoryRuntimeJump(e, waitInitializingAt, waitAt)
	patchMemoryRuntimeJump(e, waitShutdownAt, waitAt)
	e.Emit(0xf3, 0x90) // pause
	e.MovRaxFromRbpDisp(initLocalRoot)
	e.MovRdiRax()
	e.AddRdiImm32(linuxX64MemoryRootStateOffset)
	retryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryJumpAt, retryAt)

	initializeTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, initializeAt, initializeTarget)
	emitMemoryRuntimeInitZeroOutput(e, true, true)
	emitMemoryRuntimeInitStaticRoot(e)
	emitMemoryRuntimeInitMapDomainArena(e)
	emitMemoryRuntimeInitMapAuthorityArena(e)
	emitMemoryRuntimeInitDomainArena(e)
	emitMemoryRuntimeInitAuthorityState(e)
	emitWorkerLoadRootToRdi(e, initLocalRoot)
	emitMemoryRuntimeAtomicState(e, linuxX64MemoryLifecycleActive)

	activeTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, activeAt, activeTarget)
	emitMemoryRuntimeInitZeroOutput(e, true, false)
	e.MovRaxFromRbpDisp(initLocalOutput)
	e.MovRdiRax()
	emitMemoryRuntimeProcessHandle(e)
	e.MovMem64RdiDispRax(runtimeabi.MemoryDomainBindingV1DomainOffset)
	e.MovRaxImm64(runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	e.MovMem64RdiDispRax(runtimeabi.MemoryDomainBindingV1AuthorityOffset)
	emitMemoryRuntimeInitReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)
	return rootRelocAt
}

func emitMemoryRuntimeInitZeroOutput(e *x64.Emitter, required, abort bool) {
	e.MovRaxFromRbpDisp(initLocalOutput)
	e.TestRaxRax()
	nonzeroAt := e.JnzRel32()
	if required {
		if abort {
			emitWorkerLoadRootToRdi(e, initLocalRoot)
			emitMemoryRuntimeAtomicState(e, linuxX64MemoryLifecycleShutDown)
		}
		emitMemoryRuntimeInitReturn(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	}
	doneAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	e.Emit(0x48, 0xf7, 0xc0, 0x07, 0, 0, 0) // test rax, 7
	alignedAt := e.JzRel32()
	if abort {
		emitWorkerLoadRootToRdi(e, initLocalRoot)
		emitMemoryRuntimeAtomicState(e, linuxX64MemoryLifecycleShutDown)
	}
	emitMemoryRuntimeInitReturn(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	e.MovRdiRax()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(0)
	e.MovMem64RdiDispRax(8)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

func emitMemoryRuntimeInitStaticRoot(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, initLocalRoot)
	e.MovMem32RdiDispImm32(linuxX64MemoryRootABIVersionOffset, 2)
	e.MovMem32RdiDispImm32(linuxX64MemoryRootBytesOffset, linuxX64MemoryRootBytes)
	e.MovMem32RdiDispImm32(linuxX64MemoryRootFlagsOffset, 0)
	emitMemoryRuntimeProcessHandle(e)
	e.MovMem64RdiDispRax(linuxX64MemoryRootProcessHandleOffset)
	e.MovRaxImm64(1)
	e.MovMem64RdiDispRax(linuxX64MemoryRootGenerationOffset)
	e.MovMem64RdiDispRax(linuxX64MemoryRootDomainArenaGenerationOffset)
	e.MovMem64RdiDispRax(linuxX64MemoryRootAuthorityGenerationOffset)
	e.MovRaxImm64(runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	e.MovMem64RdiDispRax(linuxX64MemoryRootProcessAuthorityOffset)
	e.MovRaxImm64(linuxX64MemoryRemoteArenaBytes)
	e.MovMem64RdiDispRax(linuxX64MemoryRootRemoteArenaBytesOffset)
	emitMemoryRuntimeDigestAtRdi(
		e,
		runtimeabi.MemoryRuntimeRemoteRouteLayoutDigestV1(),
		linuxX64MemoryRootRemoteRouteDigestOffset,
	)
	// The standalone profile has one execution worker, so P=1.
	e.MovRaxImm64(linuxX64MemoryProcessCacheVirtualPerWorker)
	e.MovMem64RdiDispRax(linuxX64MemoryRootCachedVirtualCapOffset)
	e.MovRaxImm64(4 * 1024 * 1024 * 1024)
	e.MovMem64RdiDispRax(linuxX64MemoryRootMaxLiveLogicalBytesOffset)
	e.MovRaxImm64(linuxX64MemoryProcessCacheMappingPerWorker)
	e.MovMem64RdiDispRax(linuxX64MemoryRootCachedMappingCapOffset)
	e.MovRaxImm64(16_842_752)
	e.MovMem64RdiDispRax(linuxX64MemoryRootMaxLiveCountOffset)
	e.MovRaxImm64(4 * 1024 * 1024 * 1024)
	e.MovMem64RdiDispRax(linuxX64MemoryRootIslandVirtualCapOffset)
	e.MovRaxImm64(4096)
	e.MovMem64RdiDispRax(linuxX64MemoryRootIslandMappingCapOffset)
	e.MovRaxImm64(linuxX64MemoryAuthorityArenaBytes)
	e.MovMem64RdiDispRax(linuxX64MemoryRootAuthorityArenaBytesOffset)
	e.MovRaxImm64(linuxX64MemoryDomainArenaBytes)
	e.MovMem64RdiDispRax(linuxX64MemoryRootDomainArenaBytesOffset)
	e.MovMem32RdiDispImm32(
		linuxX64MemoryRootAuthorityCountOffset,
		linuxX64MemoryAuthoritySlotCount,
	)
	emitMemoryRuntimeDigestAtRdi(
		e, runtimeabi.MemoryRuntimeV2FullProviderDigest(),
		linuxX64MemoryRootProviderDigestOffset,
	)
}

func emitMemoryRuntimeInitMapDomainArena(e *x64.Emitter) {
	emitMemoryRuntimeInitMapAnonymous(e, linuxX64MemoryDomainArenaBytes)
	e.TestRaxRax()
	mappedAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(initLocalErrno)
	emitMemoryRuntimeInitAbort(e, false)
	patchMemoryRuntimeJump(e, mappedAt, len(e.Buf))
	e.MovMem64RbpDispRax(initLocalDomainArena)
	e.MovRdxRax()
	emitWorkerLoadRootToRdi(e, initLocalRoot)
	e.MovMem64RdiDispRdx(linuxX64MemoryRootDomainArenaOffset)
}

func emitMemoryRuntimeInitMapAuthorityArena(e *x64.Emitter) {
	emitMemoryRuntimeInitMapAnonymous(e, linuxX64MemoryAuthorityArenaBytes)
	e.TestRaxRax()
	mappedAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(initLocalErrno)
	emitMemoryRuntimeInitAbort(e, true)
	patchMemoryRuntimeJump(e, mappedAt, len(e.Buf))
	e.MovMem64RbpDispRax(initLocalAuthorityArena)
	e.MovRdxRax()
	emitWorkerLoadRootToRdi(e, initLocalRoot)
	e.MovMem64RdiDispRdx(linuxX64MemoryRootAuthorityArenaOffset)
}

func emitMemoryRuntimeInitMapAnonymous(e *x64.Emitter, bytes int) {
	e.XorEaxEax()
	e.MovRdiRax()
	e.MovRaxImm64(uint64(bytes))
	e.MovRsiRax()
	e.MovEdxImm32(3)
	e.MovR10dImm32(0x22)
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff)
	e.Emit(0x45, 0x31, 0xc9)
	e.MovEaxImm32(linuxSysMmap)
	e.Syscall()
}

func emitMemoryRuntimeInitDomainArena(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(initLocalDomainArena)
	e.MovRdiRax()
	for _, field := range []struct {
		offset int32
		value  int32
	}{
		{linuxX64MemoryDomainHeaderABIVersionOffset, 2},
		{linuxX64MemoryDomainHeaderBytesOffset, linuxX64MemoryDomainHeaderBytes},
		{linuxX64MemoryDomainHeaderSlotBytesOffset, linuxX64MemoryDomainSlotBytes},
		{linuxX64MemoryDomainHeaderSlotCountOffset, linuxX64MemoryDomainSlotCount},
		{linuxX64MemoryDomainHeaderVirginCursorOffset, 1},
		{linuxX64MemoryDomainHeaderLiveCountOffset, 1},
	} {
		e.MovMem32RdiDispImm32(field.offset, field.value)
	}
	e.MovRaxImm64(1)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainHeaderIssueSequenceOffset)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainHeaderGenerationOffset)
	emitMemoryRuntimeDigestAtRdi(
		e, runtimeabi.MemoryRuntimeDomainOwnerLayoutDigest(),
		linuxX64MemoryDomainHeaderLayoutDigestOffset,
	)
	e.AddRdiImm32(linuxX64MemoryDomainHeaderBytes)
	e.MovRaxImm64(uint64(1)<<32 | uint64(linuxX64MemoryDomainStateOpen))
	e.MovMem64RdiDispRax(linuxX64MemoryDomainControlOffset)
	e.MovRaxImm64(runtimeabi.MemoryProcessRootDomainHandleV2)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainHandleOffset)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainKindOwnerOffset)
	e.MovRaxImm64(1)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainOwnerHandleOffset)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainOwnerGenerationOffset)
	e.MovRaxImm64(runtimeabi.MemoryDomainUnlimitedBudgetV2)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainBudgetOffset)
}

func emitMemoryRuntimeInitAuthorityState(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, initLocalRoot)
	e.AddRdiImm32(linuxX64MemoryRootTypedOwnerDirectoryOffset)
	e.MovMem32RdiDispImm32(0, 2)
	e.MovMem32RdiDispImm32(4, 704)
	e.MovRaxImm64(uint64(1)<<32 | 1)
	e.MovMem64RdiDispRax(8)
	e.MovMem32RdiDispImm32(16, 6)
	e.MovMem32RdiDispImm32(20, 96)
	e.MovRaxImm64(uint64(1) << 32)
	for ordinal := int32(0); ordinal < linuxX64MemoryTypedDirectoryEntryCount; ordinal++ {
		e.MovMem64RdiDispRax(
			linuxX64MemoryTypedDirectoryEntriesOffset +
				ordinal*linuxX64MemoryTypedDirectoryEntryBytes,
		)
	}

	emitWorkerLoadRootToRdi(e, initLocalRoot)
	e.AddRdiImm32(linuxX64MemoryRootProcessAuthorityRecordOffset)
	e.MovRaxImm64(uint64(1)<<32 | uint64(linuxX64MemoryAuthorityStateActive))
	e.MovMem64RdiDispRax(linuxX64MemoryAuthorityControlOffset)
	e.MovRaxImm64(runtimeabi.MemoryProcessRootDomainHandleV2)
	e.MovMem64RdiDispRax(linuxX64MemoryAuthorityDomainOffset)
	e.MovRaxImm64(uint64(2)<<32 | 2)
	e.MovMem64RdiDispRax(linuxX64MemoryAuthorityProviderABIOffset)
	e.MovRaxImm64(1)
	e.MovMem64RdiDispRax(linuxX64MemoryAuthorityIssuerEpochOffset)
	emitMemoryRuntimeDigestAtRdi(
		e, runtimeabi.MemoryRuntimeV2FullProviderDigest(),
		linuxX64MemoryAuthorityProviderDigestOffset,
	)
	emitWorkerLoadRootToRdi(e, initLocalRoot)
	e.MovMem32RdiDispImm32(linuxX64MemoryRootFlagsOffset, 8|32)
}

func emitMemoryRuntimeInitAbort(e *x64.Emitter, unmapDomain bool) {
	if unmapDomain {
		e.MovRaxFromRbpDisp(initLocalDomainArena)
		e.MovRdiRax()
		e.MovRaxImm64(linuxX64MemoryDomainArenaBytes)
		e.MovRsiRax()
		e.MovEaxImm32(linuxSysMunmap)
		e.Syscall()
	}
	emitWorkerLoadRootToRdi(e, initLocalRoot)
	e.XorEaxEax()
	e.MovMem64RdiDispRax(linuxX64MemoryRootDomainArenaOffset)
	e.MovMem64RdiDispRax(linuxX64MemoryRootAuthorityArenaOffset)
	emitMemoryRuntimeAtomicState(e, linuxX64MemoryLifecycleShutDown)
	emitWorkerPackedOSError(e, initLocalErrno, false)
}

func emitMemoryRuntimeInitReturn(
	e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	emitMemoryRuntimeV2Status(e, status)
	e.Leave()
	e.Ret()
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
	if offset >= -128 && offset <= 127 {
		e.Emit(0x48, 0x83, 0x7f, byte(offset), 0x00)
	} else {
		e.Emit(0x48, 0x83, 0xbf)
		var raw [4]byte
		binary.LittleEndian.PutUint32(raw[:], uint32(int32(offset)))
		e.Emit(raw[:]...)
		e.Emit(0x00)
	}
	return e.JnzRel32()
}

func emitMemoryRuntimeAtomicState(e *x64.Emitter, state uint32) {
	e.AddRdiImm32(linuxX64MemoryRootStateOffset)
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
	emitMemoryRuntimeDigestAtRdi(
		e,
		runtimeabi.MemoryRuntimeV2FullProviderDigest(),
		linuxX64MemoryRootProviderDigestOffset,
	)
}

func emitMemoryRuntimeDigestAtRdi(
	e *x64.Emitter,
	digest [32]byte,
	offset int,
) {
	for word := 0; word < len(digest)/8; word++ {
		e.Emit(0x48, 0xb8) // movabs rax, provider digest word
		var raw [8]byte
		binary.LittleEndian.PutUint64(
			raw[:],
			binary.LittleEndian.Uint64(digest[word*8:]),
		)
		e.Emit(raw[:]...)
		e.MovMem64RdiDispRax(
			int32(offset + word*8),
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
