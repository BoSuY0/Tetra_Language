//go:build linux && amd64

package memrt

import (
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64DomainOpenSerializesOneOwner(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	path := linkLifecycleConcurrentBinaryForTest(
		t, candidate, domainSameOwnerRaceMainForTest(), "domain-same-owner",
	)
	for round := 0; round < 25; round++ {
		runLifecycleConcurrentRoundForTest(t, path, round)
	}
}

func domainSameOwnerRaceMainForTest() *tobj.Object {
	e := &x64.Emitter{}
	var relocs []tobj.Reloc
	var done []int
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax: root
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &done)
	emitDomainBindRequestOwnerForTest(e, &relocs)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 2, &done)
	e.MovR13Rax()
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 3, &done)
	e.Emit(0x49, 0x89, 0xc6) // mov r14, rax
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 4, &done)
	e.MovR15Rax()

	// Hold issuance until both calls acquired a directory operation. This
	// exercises concurrent admission before the locked owner check.
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.MovEaxImm32(1)
	e.MovMem32RdiDispEax(linuxX64MemoryRootWorkerRegistryLockOffset)
	child0 := emitWorkerRaceCloneForTest(e, 14, 5, &done)
	child1 := emitWorkerRaceCloneForTest(e, 15, 6, &done)
	emitWorkerReleaseRaceChildrenForTest(e)
	e.MovEcxImm32(10_000_000)
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	waitAt := len(e.Buf)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootTypedOwnerDirectoryOffset +
		linuxX64MemoryTypedOwnerDirectoryControlOffset)
	emitDomainMovRdxImm64(e, linuxX64MemoryTypedOwnerDirectoryActiveControl|2<<2)
	e.Emit(0x48, 0x39, 0xd0)
	bothAt := e.JzRel32()
	e.Emit(0xf3, 0x90) // pause
	e.DecEcx()
	patchMemoryRuntimeJump(e, e.JnzRel32(), waitAt)
	// Release the lock and join both children even if the admission wait expires.
	e.Emit(0xbb, 7, 0, 0, 0) // mov ebx, 7
	releaseAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, bothAt, len(e.Buf))
	e.Emit(0x31, 0xdb) // xor ebx, ebx
	e.MovEcxImm32(100_000)
	settleAt := len(e.Buf)
	e.Emit(0xf3, 0x90)
	e.DecEcx()
	patchMemoryRuntimeJump(e, e.JnzRel32(), settleAt)
	patchMemoryRuntimeJump(e, releaseAt, len(e.Buf))
	e.XorEaxEax()
	e.MovMem32RdiDispEax(linuxX64MemoryRootWorkerRegistryLockOffset)
	emitLifecycleWaitChildForTest(e, 8, &done)
	emitLifecycleWaitChildForTest(e, 9, &done)
	e.Emit(0x85, 0xdb) // test ebx, ebx
	admittedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 7, &done)
	patchRuntimeJumpForTest(e, admittedAt)

	// Exactly one opener owns the row. The losing call must return STALE_HANDLE
	// and a zero output, with no second domain slot or accounting credit.
	e.Emit(0x49, 0x8b, 0x45, 0x08) // mov rax, [r13+8]
	e.Emit(0x49, 0x8b, 0x55, 0x18) // mov rdx, [r13+24]
	e.MovRcxRax()
	e.AddRaxRdx()
	e.CmpRaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusStaleHandle))
	sumAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 10, &done)
	patchRuntimeJumpForTest(e, sumAt)
	e.Emit(0x48, 0x85, 0xd1) // test rcx, rdx
	oneOKAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 11, &done)
	patchRuntimeJumpForTest(e, oneOKAt)
	e.Emit(0x49, 0x8b, 0x45, 0x10) // mov rax, [r13+16]
	e.Emit(0x49, 0x8b, 0x55, 0x20) // mov rdx, [r13+32]
	e.Emit(0x48, 0x09, 0xd0)       // or rax, rdx
	emitDomainMovRdxImm64(e, domainFirstChildHandleForTest)
	e.Emit(0x48, 0x39, 0xd0)
	handleAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 12, &done)
	patchRuntimeJumpForTest(e, handleAt)
	emitDomainRootCountsForTest(e, 1, 1, 13, &done)
	emitDomainMovRdiImm64ForTest(e, domainFirstChildHandleForTest)
	emitDomainCloseTailForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 15, &done)
	emitDomainRootCountsForTest(e, 1, 0, 16, &done)
	emitDomainUnbindForgedOwnersForTest(e, &relocs)
	emitLifecycleExitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 18, &done)
	e.XorEaxEax()
	parentDoneAt := len(e.Buf)
	for _, jump := range done {
		patchMemoryRuntimeJump(e, jump, parentDoneAt)
	}
	e.Emit(0x89, 0xc3) // mov ebx, eax
	emitWorkerMunmapIfMappedForTest(e, 14, lifecycleChildStackBytes)
	emitWorkerMunmapIfMappedForTest(e, 15, lifecycleChildStackBytes)
	emitWorkerMunmapIfMappedForTest(e, 13, lifecycleSharedBytes)
	e.Emit(0x89, 0xd8) // mov eax, ebx
	emitWorkerTestRestoreAndReturn(e)

	patchMemoryRuntimeJump(e, child0, len(e.Buf))
	emitDomainRaceChildOpenForTest(e, &relocs, 8, 16, 1)
	patchMemoryRuntimeJump(e, child1, len(e.Buf))
	emitDomainRaceChildOpenForTest(e, &relocs, 24, 32, 1)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}
