//go:build linux && amd64

package memrt

import (
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64DomainCandidateExecutesNestedLifecycle(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainNestedLifecycleObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "domain-nested-lifecycle")
}

func TestLinuxX64DomainOwnerExactTypedPublisherFixture(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 8)
	doneJumps := make([]int, 0, 8)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &doneJumps,
	)
	emitDomainPrepareTypedOwnerForTest(
		e, &relocs, runtimeabi.MemoryDomainOwnerTaskV2, 1, 0,
	)
	e.TestRaxRax()
	preparedAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, 2, &doneJumps)
	patchMemoryRuntimeJump(e, preparedAt, len(e.Buf))
	emitWorkerTestEpilogue(e, doneJumps)
	runWorkerNativeMainForTest(
		t, candidate, memoryRuntimeMainObjectForTest(e.Buf, relocs),
		"domain-owner-typed-publisher",
	)
}

func TestLinuxX64DomainOwnerExactOpenPair(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 8)
	doneJumps := make([]int, 0, 8)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &doneJumps,
	)
	emitDomainOpenImmediateForTest(
		e, &relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainTaskV2,
		runtimeabi.MemoryDomainOwnerTaskV2,
		1,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 2, &doneJumps,
	)
	e.Emit(0x48, 0x85, 0xd2) // test rdx, rdx
	domainAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, 3, &doneJumps)
	patchMemoryRuntimeJump(e, domainAt, len(e.Buf))
	e.Emit(0x4d, 0x85, 0xdb) // test r11, r11
	authorityAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, 4, &doneJumps)
	patchMemoryRuntimeJump(e, authorityAt, len(e.Buf))
	emitWorkerTestEpilogue(e, doneJumps)
	runWorkerNativeMainForTest(
		t, candidate, memoryRuntimeMainObjectForTest(e.Buf, relocs),
		"domain-owner-open-pair",
	)
}

func TestLinuxX64DomainOwnerRequestRuntimeParentRequiresActiveRow(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainRequestRuntimeParentObjectForTest()
	runWorkerNativeMainForTest(
		t, candidate, mainObject, "domain-request-runtime-parent",
	)
}

func TestLinuxX64DomainOwnerSurfaceUsesOneArenaAndRenderFirst(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainSurfaceOwnerLifecycleObjectForTest()
	runWorkerNativeMainForTest(
		t, candidate, mainObject, "domain-surface-owner-lifecycle",
	)
}

func TestLinuxX64DomainCandidateReusesClosedPairedRows(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainPairedRowReuseObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "domain-paired-row-reuse")
}

func TestLinuxX64DomainCandidateRejectsBusyAndTamperedDomains(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainBusyTamperedObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "domain-busy-tampered")
}

func TestLinuxX64DomainCandidateClosesChildAcrossSlotPages(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainCrossPageChildObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "domain-cross-page-child")
}

func TestLinuxX64DomainCandidateRetiresMaxGenerationPair(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainMaxGenerationRetirementObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "domain-max-generation-retirement")
}

func TestLinuxX64DomainCandidateRejectsUnavailableTypedOwnerWithoutMutation(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainUnavailableTypedOwnerObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "domain-unavailable-typed-owner")
}

func TestLinuxX64DomainCandidateRollsBackShutdownUnmapError(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainShutdownUnmapFailureObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "domain-shutdown-unmap-failure")
}

func TestLinuxX64DomainCandidateCloseIsIndependentOfMadvise(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainMadviseIndependentCloseObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "domain-madvise-independent")
}

func TestLinuxX64DomainCandidateSerializesConcurrentOpenAndClose(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainConcurrentOpenCloseObjectForTest()
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		candidate,
		mainObject,
		"domain-concurrent-open-close",
	)
	for round := 0; round < 100; round++ {
		runLifecycleConcurrentRoundForTest(t, path, round)
	}
}

func TestLinuxX64DomainCandidateSerializesOpenAgainstShutdown(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainOpenShutdownRaceObjectForTest()
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		candidate,
		mainObject,
		"domain-open-shutdown-race",
	)
	for round := 0; round < 100; round++ {
		runLifecycleConcurrentRoundForTest(t, path, round)
	}
}

func TestLinuxX64DomainCandidateSerializesCloseAgainstShutdown(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainCloseShutdownRaceObjectForTest()
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		candidate,
		mainObject,
		"domain-close-shutdown-race",
	)
	for round := 0; round < 100; round++ {
		runLifecycleConcurrentRoundForTest(t, path, round)
	}
}

func TestLinuxX64DomainCandidateRestoresChildAfterParentTamper(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainParentTamperObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "domain-parent-tamper")
}

func domainNativeCandidateForTest(t *testing.T) *tobj.Object {
	t.Helper()
	candidate, err := buildLinuxX64DomainCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DomainCandidateObject: %v", err)
	}
	return addLifecycleRootProbeForTest(candidate)
}

func domainRequestRuntimeParentObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 24)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(64)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 5, &doneJumps,
	)
	// A Process parent identity is exact, not merely a Process kind tag.
	emitDomainPrepareTypedOwnerForTest(
		e, &relocs, runtimeabi.MemoryDomainOwnerRequestV2, 2,
		runtimeabi.MemoryRequestBudgetBytesV2,
	)
	e.MovMem64RspDispRax(48)
	e.MovRdiRax()
	e.MovMem32RdiDispImm32(4, 1)
	e.MovRaxImm64(2)
	e.MovMem64RdiDispRax(24)
	e.MovRaxImm64(1)
	e.MovMem64RdiDispRax(40)
	e.MovRaxFromRspDisp(48)
	emitDomainMovRdiImm64ForTest(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	emitDomainMovRsiImm64ForTest(e, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	emitDomainOpenTailForTest(
		e, &relocs, runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2, 2,
		runtimeabi.MemoryRequestBudgetBytesV2,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusDomainMismatch, 6, &doneJumps,
	)
	e.MovRaxFromRspDisp(48)
	e.MovRdiRax()
	e.MovMem32RdiDispImm32(0, 0)

	// Publish a Request OPENING row whose recorded parent is Runtime handle 1.
	// The first open must fail because that exact Runtime row is not ACTIVE yet.
	emitDomainPrepareTypedOwnerForTest(
		e, &relocs, runtimeabi.MemoryDomainOwnerRequestV2, 1,
		runtimeabi.MemoryRequestBudgetBytesV2,
	)
	e.MovMem64RspDispRax(0)
	e.MovRdiRax()
	e.MovMem32RdiDispImm32(4, 0)
	e.MovRaxImm64(uint64(runtimeabi.MemoryDomainOwnerRuntimeV2))
	e.MovMem64RdiDispRax(16)
	e.MovRaxImm64(1)
	e.MovMem64RdiDispRax(24)
	e.MovMem64RdiDispRax(32)
	e.MovMem64RdiDispRax(40)
	e.MovRaxFromRspDisp(0)
	emitDomainMovRdiImm64ForTest(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	emitDomainMovRsiImm64ForTest(e, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	emitDomainOpenTailForTest(
		e, &relocs, runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2, 1,
		runtimeabi.MemoryRequestBudgetBytesV2,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 7, &doneJumps,
	)

	// Open and activate the exact Runtime parent row.
	emitDomainPrepareTypedOwnerForTest(
		e, &relocs, runtimeabi.MemoryDomainOwnerRuntimeV2, 1,
		runtimeabi.MemoryRuntimeKernelBudgetBytesV2,
	)
	e.MovMem64RspDispRax(8)
	e.MovRdiRax()
	e.MovMem32RdiDispImm32(4, 0)
	e.MovRaxFromRdiDisp(32)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(32)
	e.MovRaxFromRspDisp(8)
	emitDomainMovRdiImm64ForTest(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	emitDomainMovRsiImm64ForTest(e, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	emitDomainOpenTailForTest(
		e, &relocs, runtimeabi.MemoryDomainExternalV2,
		runtimeabi.MemoryDomainOwnerRuntimeV2, 1,
		runtimeabi.MemoryRuntimeKernelBudgetBytesV2,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 8, &doneJumps,
	)
	runtimeDigest, ok := runtimeabi.MemoryRuntimeOwnerContractDigestV2(1)
	if !ok {
		panic("test Runtime owner contract digest is unavailable")
	}
	e.MovRaxFromRspDisp(8)
	e.MovRdiRax()
	e.MovRaxImm64(binary.LittleEndian.Uint64(runtimeDigest[:8]))
	e.MovMem64RdiDispRax(32)
	e.MovRaxFromRspDisp(8)
	emitDomainMovRdiImm64ForTest(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	emitDomainMovRsiImm64ForTest(e, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	emitDomainOpenTailForTest(
		e, &relocs, runtimeabi.MemoryDomainExternalV2,
		runtimeabi.MemoryDomainOwnerRuntimeV2, 1,
		runtimeabi.MemoryRuntimeKernelBudgetBytesV2,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 9, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0x54, 0x24, 0x10) // mov [rsp+16], rdx
	e.Emit(0x4c, 0x89, 0x5c, 0x24, 0x18) // mov [rsp+24], r11
	e.MovRaxFromRspDisp(8)
	e.MovRdiRax()
	e.MovMem32RdiDispImm32(0, 2)

	// ACTIVE alone is insufficient when the Runtime row's sealed subsystem
	// contract identity has drifted.
	e.MovRaxFromRdiDisp(32)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(32)
	e.MovRaxFromRspDisp(0)
	emitDomainMovRdiImm64ForTest(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	emitDomainMovRsiImm64ForTest(e, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	emitDomainOpenTailForTest(
		e, &relocs, runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2, 1,
		runtimeabi.MemoryRequestBudgetBytesV2,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 10, &doneJumps,
	)
	e.MovRaxFromRspDisp(8)
	e.MovRdiRax()
	e.MovRaxImm64(binary.LittleEndian.Uint64(runtimeDigest[:8]))
	e.MovMem64RdiDispRax(32)

	// The same Request row now authenticates and opens under the process pair.
	e.MovRaxFromRspDisp(0)
	emitDomainMovRdiImm64ForTest(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	emitDomainMovRsiImm64ForTest(e, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	emitDomainOpenTailForTest(
		e, &relocs, runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2, 1,
		runtimeabi.MemoryRequestBudgetBytesV2,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 11, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0x54, 0x24, 0x20) // mov [rsp+32], rdx
	e.Emit(0x4c, 0x89, 0x5c, 0x24, 0x28) // mov [rsp+40], r11
	e.MovRaxFromRspDisp(0)
	e.MovRdiRax()
	e.MovMem32RdiDispImm32(0, 3)

	e.Emit(0x48, 0x8b, 0x7c, 0x24, 0x20) // mov rdi, [rsp+32]
	e.MovRsiFromRspDisp(40)
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerRequestV2))
	emitDomainMovRcxImm64ForTest(e, 1)
	e.MovR8dImm32(1)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 12, &doneJumps,
	)
	e.MovRaxFromRspDisp(0)
	e.MovRdiRax()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(48)
	e.MovMem64RdiDispRax(56)
	e.MovMem32RdiDispImm32(0, 0)

	e.MovRaxFromRspDisp(8)
	e.MovRdiRax()
	e.MovMem32RdiDispImm32(0, 3)
	e.Emit(0x48, 0x8b, 0x7c, 0x24, 0x10) // mov rdi, [rsp+16]
	e.MovRsiFromRspDisp(24)
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerRuntimeV2))
	emitDomainMovRcxImm64ForTest(e, 1)
	e.MovR8dImm32(1)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 13, &doneJumps,
	)
	e.MovRaxFromRspDisp(8)
	e.MovRdiRax()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(16)
	e.MovMem64RdiDispRax(24)
	e.MovMem32RdiDispImm32(0, 4)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 14, &doneJumps,
	)
	e.XorEaxEax()
	doneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, doneAt)
	}
	e.AddRspImm32(64)
	emitWorkerTestRestoreAndReturn(e)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func domainSurfaceOwnerLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 24)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(64)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 20, &doneJumps,
	)

	// Both directory entries are bound to one arena, but Text cannot open
	// until the matching Render pair is ACTIVE.
	emitDomainPrepareTypedOwnerForTest(
		e, &relocs, runtimeabi.MemoryDomainOwnerSurfaceTextV2, 1,
		runtimeabi.MemorySurfaceTextBudgetBytesV2,
	)
	e.MovMem64RspDispRax(0)
	emitDomainMovRdiImm64ForTest(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	emitDomainMovRsiImm64ForTest(e, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	emitDomainOpenTailForTest(
		e, &relocs, runtimeabi.MemoryDomainSurfaceTextV2,
		runtimeabi.MemoryDomainOwnerSurfaceTextV2, 1,
		runtimeabi.MemorySurfaceTextBudgetBytesV2,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 21, &doneJumps,
	)

	emitDomainPrepareTypedOwnerForTest(
		e, &relocs, runtimeabi.MemoryDomainOwnerSurfaceRenderV2, 1,
		runtimeabi.MemorySurfaceRenderBudgetBytesV2,
	)
	e.MovMem64RspDispRax(0)
	emitDomainMovRdiImm64ForTest(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	emitDomainMovRsiImm64ForTest(e, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	emitDomainOpenTailForTest(
		e, &relocs, runtimeabi.MemoryDomainSurfaceRenderV2,
		runtimeabi.MemoryDomainOwnerSurfaceRenderV2, 1,
		runtimeabi.MemorySurfaceRenderBudgetBytesV2,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 22, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0x54, 0x24, 0x08) // mov [rsp+8], rdx
	e.Emit(0x4c, 0x89, 0x5c, 0x24, 0x10) // mov [rsp+16], r11

	emitDomainPrepareTypedOwnerForTest(
		e, &relocs, runtimeabi.MemoryDomainOwnerSurfaceTextV2, 1,
		runtimeabi.MemorySurfaceTextBudgetBytesV2,
	)
	e.MovMem64RspDispRax(0)
	emitDomainMovRdiImm64ForTest(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	emitDomainMovRsiImm64ForTest(e, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	emitDomainOpenTailForTest(
		e, &relocs, runtimeabi.MemoryDomainSurfaceTextV2,
		runtimeabi.MemoryDomainOwnerSurfaceTextV2, 1,
		runtimeabi.MemorySurfaceTextBudgetBytesV2,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 23, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0x54, 0x24, 0x18) // mov [rsp+24], rdx
	e.Emit(0x4c, 0x89, 0x5c, 0x24, 0x20) // mov [rsp+32], r11
	e.MovRaxFromRspDisp(0)
	e.MovRdiRax()
	e.MovMem32RdiDispImm32(0, 3)

	e.Emit(0x48, 0x8b, 0x7c, 0x24, 0x18) // mov rdi, [rsp+24]
	e.MovRsiFromRspDisp(32)
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerSurfaceTextV2))
	emitDomainMovRcxImm64ForTest(e, 1)
	e.MovR8dImm32(1)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 24, &doneJumps,
	)
	e.MovRaxFromRspDisp(0)
	e.MovRdiRax()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(32)
	e.MovMem64RdiDispRax(40)

	e.Emit(0x48, 0x8b, 0x7c, 0x24, 0x08) // mov rdi, [rsp+8]
	e.MovRsiFromRspDisp(16)
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerSurfaceRenderV2))
	emitDomainMovRcxImm64ForTest(e, 1)
	e.MovR8dImm32(1)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 25, &doneJumps,
	)
	e.MovRaxFromRspDisp(0)
	e.MovRdiRax()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(16)
	e.MovMem64RdiDispRax(24)
	e.MovMem32RdiDispImm32(0, 4)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 26, &doneJumps,
	)
	e.XorEaxEax()
	doneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, doneAt)
	}
	e.AddRspImm32(64)
	emitWorkerTestRestoreAndReturn(e)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func domainNestedLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 24)
	doneJumps := make([]int, 0, 48)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax

	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainTaskV2,
		runtimeabi.MemoryDomainOwnerTaskV2,
		11,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusNotInitialized,
		20,
		&doneJumps,
	)
	emitWorkerZeroSecondResultForTest(e, 21, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		22,
		&doneJumps,
	)

	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		0,
		runtimeabi.MemoryDomainTaskV2,
		runtimeabi.MemoryDomainOwnerTaskV2,
		11,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
		23,
		&doneJumps,
	)
	emitWorkerZeroSecondResultForTest(e, 24, &doneJumps)
	emitDomainRootCountsForTest(e, 0, 0, 25, &doneJumps)
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainKindV2(
			uint64(runtimeabi.MemoryDomainTaskV2)|1<<32,
		),
		runtimeabi.MemoryDomainOwnerTaskV2,
		11,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
		26,
		&doneJumps,
	)
	emitWorkerZeroSecondResultForTest(e, 26, &doneJumps)
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainTaskV2,
		runtimeabi.MemoryDomainOwnerKindV2(
			uint64(runtimeabi.MemoryDomainOwnerTaskV2)|1<<32,
		),
		11,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
		26,
		&doneJumps,
	)
	emitWorkerZeroSecondResultForTest(e, 26, &doneJumps)
	emitDomainRootCountsForTest(e, 0, 0, 26, &doneJumps)

	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainProcessV2,
		runtimeabi.MemoryDomainOwnerProcessV2,
		0,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
		27,
		&doneJumps,
	)
	emitDomainRootCountsForTest(e, 0, 0, 28, &doneJumps)

	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainTaskV2,
		runtimeabi.MemoryDomainOwnerTaskV2,
		11,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		30,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
	e.Emit(0x4c, 0x89, 0xdb) // mov rbx, r11
	emitDomainHandleCheckForTest(e, 13, 0x0000000100000002, 31, &doneJumps)
	emitDomainRootCountsForTest(e, 1, 1, 32, &doneJumps)
	emitDomainFirstSlotDwordForTest(
		e,
		linuxX64MemoryDomainKindOwnerOffset,
		uint32(runtimeabi.MemoryDomainTaskV2),
		132,
		&doneJumps,
	)
	emitDomainFirstSlotDwordForTest(
		e,
		linuxX64MemoryDomainKindOwnerOffset+4,
		uint32(runtimeabi.MemoryDomainOwnerTaskV2),
		133,
		&doneJumps,
	)
	emitDomainFirstSlotQwordForTest(
		e,
		linuxX64MemoryDomainOwnerHandleOffset,
		11,
		134,
		&doneJumps,
	)
	emitDomainFirstSlotQwordValueForTest(
		e,
		linuxX64MemoryDomainBudgetOffset,
		runtimeabi.MemoryTaskBudgetBytesV2,
		135,
		&doneJumps,
	)
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		0x0000000200000003,
		runtimeabi.MemoryDomainActorV2,
		runtimeabi.MemoryDomainOwnerActorV2,
		22,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		33,
		&doneJumps,
	)
	emitWorkerZeroSecondResultForTest(e, 33, &doneJumps)
	emitDomainRootCountsForTest(e, 1, 1, 33, &doneJumps)

	emitDomainOpenRegisterForTest(
		e,
		&relocs,
		13,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		22,
		^uint64(0),
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		34,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx
	e.Emit(0x4d, 0x89, 0xde) // mov r14, r11
	emitDomainHandleCheckForTest(e, 15, 0x0000000100000003, 35, &doneJumps)
	emitDomainRootCountsForTest(e, 2, 2, 36, &doneJumps)
	emitDomainFirstSlotQwordForTest(
		e,
		linuxX64MemoryDomainChildCountOffset,
		1,
		38,
		&doneJumps,
	)

	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty,
		39,
		&doneJumps,
	)
	emitDomainRootCountsForTest(e, 2, 2, 40, &doneJumps)
	e.Emit(0x4c, 0x89, 0xff) // mov rdi, r15
	e.Emit(0x4c, 0x89, 0xf6) // mov rsi, r14
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerRequestV2))
	emitDomainMovRcxImm64ForTest(e, 22)
	e.MovR8dImm32(1)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		42,
		&doneJumps,
	)
	emitDomainRootCountsForTest(e, 2, 1, 43, &doneJumps)
	emitDomainFirstSlotQwordForTest(
		e,
		linuxX64MemoryDomainChildCountOffset,
		0,
		45,
		&doneJumps,
	)
	e.Emit(0x4c, 0x89, 0xff) // mov rdi, r15
	e.Emit(0x4c, 0x89, 0xf6) // mov rsi, r14
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerRequestV2))
	emitDomainMovRcxImm64ForTest(e, 22)
	e.MovR8dImm32(1)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusDomainClosed,
		46,
		&doneJumps,
	)
	e.Emit(0x4c, 0x89, 0xef) // mov rdi, r13
	e.Emit(0x48, 0x89, 0xde) // mov rsi, rbx
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerTaskV2))
	emitDomainMovRcxImm64ForTest(e, 11)
	e.MovR8dImm32(1)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		47,
		&doneJumps,
	)
	emitDomainRootCountsForTest(e, 2, 0, 48, &doneJumps)
	emitDomainOpenRegisterForTest(
		e,
		&relocs,
		13,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		33,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusDomainClosed,
		49,
		&doneJumps,
	)
	emitWorkerZeroSecondResultForTest(e, 49, &doneJumps)
	emitDomainRootCountsForTest(e, 2, 0, 49, &doneJumps)
	e.Emit(0x4c, 0x89, 0xef) // mov rdi, r13
	e.Emit(0x48, 0x89, 0xde) // mov rsi, rbx
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerTaskV2))
	emitDomainMovRcxImm64ForTest(e, 11)
	e.MovR8dImm32(1)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusDomainClosed,
		50,
		&doneJumps,
	)

	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		51,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootDomainArenaOffset,
		0,
		52,
		&doneJumps,
	)
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusShutDown,
		53,
		&doneJumps,
	)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func domainPairedRowReuseObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 80)
	doneJumps := make([]int, 0, 96)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		60,
		&doneJumps,
	)
	for index := 0; index < linuxX64MemoryDomainSlotsPerPage; index++ {
		emitDomainOpenImmediateForTest(
			e,
			&relocs,
			runtimeabi.MemoryProcessRootDomainHandleV2,
			runtimeabi.MemoryDomainTaskV2,
			runtimeabi.MemoryDomainOwnerTaskV2,
			uint64(index+1),
			0,
		)
		emitLifecycleStatusCheckForTest(
			e,
			runtimeabi.MemoryRuntimeV2StatusOK,
			61,
			&doneJumps,
		)
		if index == 0 {
			e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
			e.Emit(0x4c, 0x89, 0xdb) // mov rbx, r11
		}
		e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx
		emitDomainCloseRegisterForTest(e, &relocs, 15)
		emitLifecycleStatusCheckForTest(
			e,
			runtimeabi.MemoryRuntimeV2StatusOK,
			62,
			&doneJumps,
		)
	}
	emitDomainRootCountsForTest(
		e,
		linuxX64MemoryDomainSlotsPerPage,
		0,
		63,
		&doneJumps,
	)
	e.Emit(0x4d, 0x8b, 0xb4, 0x24) // mov r14, [r12+domain_arena]
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDomainArenaOffset))
	emitDomainHeaderDwordCheckForTest(
		e, 14, linuxX64MemoryDomainHeaderABIVersionOffset, 2, 65, &doneJumps,
	)
	emitDomainHeaderDwordCheckForTest(
		e, 14, linuxX64MemoryDomainHeaderVirginCursorOffset, 2, 66, &doneJumps,
	)
	emitDomainHeaderDwordCheckForTest(
		e, 14, linuxX64MemoryDomainHeaderFreeCountOffset, 1, 67, &doneJumps,
	)
	emitDomainHeaderDwordCheckForTest(
		e, 14, linuxX64MemoryDomainHeaderRetiredCountOffset, 0, 68, &doneJumps,
	)
	emitDomainHeaderDwordCheckForTest(
		e, 14, linuxX64MemoryDomainHeaderLiveCountOffset, 1, 69, &doneJumps,
	)
	e.Emit(0x4c, 0x89, 0xef) // mov rdi, r13
	e.Emit(0x48, 0x89, 0xde) // mov rsi, rbx
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerTaskV2))
	emitDomainMovRcxImm64ForTest(e, 1)
	e.MovR8dImm32(1)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		173,
		&doneJumps,
	)
	emitDomainOpenRegisterForTest(
		e,
		&relocs,
		13,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		33,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		174,
		&doneJumps,
	)
	emitWorkerZeroSecondResultForTest(e, 175, &doneJumps)
	emitDomainRootCountsForTest(
		e,
		linuxX64MemoryDomainSlotsPerPage,
		0,
		176,
		&doneJumps,
	)

	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		33,
		^uint64(0),
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		69,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx
	emitDomainHandleCheckForTest(e, 15, 0x0000002100000002, 70, &doneJumps)
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		71,
		&doneJumps,
	)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		72,
		&doneJumps,
	)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func domainBusyTamperedObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 24)
	doneJumps := make([]int, 0, 48)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		73,
		&doneJumps,
	)
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainIslandV2,
		runtimeabi.MemoryDomainOwnerIslandV2,
		44,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		74,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx

	emitDomainSetFirstSlotQwordForTest(
		e,
		linuxX64MemoryDomainOperationPinsOffset,
		1,
	)
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusBusy,
		75,
		&doneJumps,
	)
	emitDomainRootCountsForTest(e, 1, 1, 76, &doneJumps)
	emitDomainSetFirstSlotQwordForTest(
		e,
		linuxX64MemoryDomainOperationPinsOffset,
		0,
	)
	emitDomainSetFirstSlotQwordForTest(
		e,
		linuxX64MemoryDomainLiveBlocksOffset,
		1,
	)
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty,
		77,
		&doneJumps,
	)
	emitDomainRootCountsForTest(e, 1, 1, 77, &doneJumps)
	emitDomainSetFirstSlotQwordForTest(
		e,
		linuxX64MemoryDomainLiveBlocksOffset,
		0,
	)
	emitDomainSetFirstSlotQwordForTest(
		e,
		linuxX64MemoryDomainRemotePendingOffset,
		1,
	)
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty,
		78,
		&doneJumps,
	)
	emitDomainRootCountsForTest(e, 1, 1, 79, &doneJumps)
	emitDomainSetFirstSlotQwordForTest(
		e,
		linuxX64MemoryDomainRemotePendingOffset,
		0,
	)

	emitDomainSetFirstSlotQwordForTest(
		e,
		linuxX64MemoryDomainHandleOffset,
		0x0000000200000002,
	)
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		81,
		&doneJumps,
	)
	emitDomainRootCountsForTest(e, 1, 1, 82, &doneJumps)
	emitDomainSetFirstSlotQwordForTest(
		e,
		linuxX64MemoryDomainHandleOffset,
		0x0000000100000002,
	)
	emitDomainCloseImmediateForTest(e, &relocs, 0x0000000200000002)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		84,
		&doneJumps,
	)
	emitDomainCloseImmediateForTest(e, &relocs, 0x0000000200000003)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		85,
		&doneJumps,
	)
	emitDomainCloseImmediateForTest(e, &relocs, 2)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		86,
		&doneJumps,
	)
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		87,
		&doneJumps,
	)
	emitDomainRootCountsForTest(e, 1, 0, 88, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		90,
		&doneJumps,
	)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func domainCrossPageChildObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 80)
	doneJumps := make([]int, 0, 96)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		91,
		&doneJumps,
	)
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainTaskV2,
		runtimeabi.MemoryDomainOwnerTaskV2,
		1,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		92,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
	for index := 1; index < linuxX64MemoryDomainSlotsPerPage; index++ {
		emitDomainOpenImmediateForTest(
			e,
			&relocs,
			runtimeabi.MemoryProcessRootDomainHandleV2,
			runtimeabi.MemoryDomainTaskV2,
			runtimeabi.MemoryDomainOwnerTaskV2,
			uint64(index+1),
			0,
		)
		emitLifecycleStatusCheckForTest(
			e,
			runtimeabi.MemoryRuntimeV2StatusOK,
			93,
			&doneJumps,
		)
	}
	emitDomainOpenRegisterForTest(
		e,
		&relocs,
		13,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		33,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		95,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx
	emitDomainHandleCheckForTest(e, 15, 0x0000000100000022, 95, &doneJumps)
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		96,
		&doneJumps,
	)
	for index := linuxX64MemoryDomainSlotsPerPage - 1; index >= 1; index-- {
		emitDomainCloseExactImmediateForTest(
			e,
			&relocs,
			uint64(1)<<32|uint64(index+2),
			runtimeabi.MemoryDomainOwnerTaskV2,
			uint64(index+1),
		)
		emitLifecycleStatusCheckForTest(
			e,
			runtimeabi.MemoryRuntimeV2StatusOK,
			96,
			&doneJumps,
		)
	}
	emitDomainFirstSlotQwordForTest(
		e,
		linuxX64MemoryDomainChildCountOffset,
		0,
		97,
		&doneJumps,
	)
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		98,
		&doneJumps,
	)
	emitDomainRootCountsForTest(e, 33, 0, 99, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		101,
		&doneJumps,
	)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func domainMaxGenerationRetirementObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 8)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		102,
		&doneJumps,
	)
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainTaskV2,
		runtimeabi.MemoryDomainOwnerTaskV2,
		1,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		103,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		105,
		&doneJumps,
	)
	emitDomainSetFirstSlotQwordForTest(
		e, linuxX64MemoryDomainControlOffset, 0xffffffff00000004,
	)
	emitDomainSetAuthoritySlotQwordForTest(
		e, 0, linuxX64MemoryAuthorityControlOffset, 0xffffffff00000004,
	)

	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainTaskV2,
		runtimeabi.MemoryDomainOwnerTaskV2,
		2,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		106,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx
	emitDomainHandleCheckForTest(e, 15, 0x0000000100000003, 107, &doneJumps)
	emitDomainRootCountsForTest(e, 2, 1, 108, &doneJumps)
	e.Emit(0x4d, 0x8b, 0xb4, 0x24) // mov r14, [r12+domain_arena]
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDomainArenaOffset))
	emitDomainHeaderDwordCheckForTest(
		e, 14, linuxX64MemoryDomainHeaderVirginCursorOffset, 3, 109, &doneJumps,
	)
	emitDomainHeaderDwordCheckForTest(
		e, 14, linuxX64MemoryDomainHeaderRetiredCountOffset, 1, 110, &doneJumps,
	)
	emitDomainHeaderDwordCheckForTest(
		e, 14, linuxX64MemoryDomainHeaderLiveCountOffset, 2, 111, &doneJumps,
	)
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 112, &doneJumps,
	)
	emitDomainRootCountsForTest(e, 2, 0, 113, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		115,
		&doneJumps,
	)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func domainUnavailableTypedOwnerObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 4)
	doneJumps := make([]int, 0, 16)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		111,
		&doneJumps,
	)
	e.Emit(0x48, 0xc7, 0x04, 0x24, 0, 0, 0, 0)       // rlim_cur = 0
	e.Emit(0x48, 0xc7, 0x44, 0x24, 0x08, 0, 0, 0, 0) // rlim_max = 0
	e.MovEdiImm32(linuxRLimitASForTest)
	e.Emit(0x48, 0x89, 0xe6) // mov rsi, rsp
	e.MovEaxImm32(linuxSetrlimitSyscallForTest)
	e.Syscall()
	e.TestRaxRax()
	limitSetAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 112, &doneJumps)
	patchRuntimeJumpForTest(e, limitSetAt)
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainTaskV2,
		runtimeabi.MemoryDomainOwnerTaskV2,
		1,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 113, &doneJumps,
	)
	emitWorkerZeroSecondResultForTest(e, 114, &doneJumps)
	emitDomainRootCountsForTest(e, 0, 0, 115, &doneJumps)
	emitDirectRootNonzeroCheckForTest(
		e, linuxX64MemoryRootDomainArenaOffset, 117, &doneJumps,
	)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		118,
		&doneJumps,
	)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func domainShutdownUnmapFailureObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 8)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		119,
		&doneJumps,
	)
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainTaskV2,
		runtimeabi.MemoryDomainOwnerTaskV2,
		1,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		119,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
	e.Emit(0x4c, 0x89, 0xdb) // mov rbx, r11
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		119,
		&doneJumps,
	)
	e.Emit(0x4d, 0x8b, 0xb4, 0x24) // mov r14, [r12+domain_arena]
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDomainArenaOffset))
	emitDomainSetRootQwordForTest(e, linuxX64MemoryRootDomainArenaOffset, 1)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	const packedEINVAL = uint64(22)<<32 |
		uint64(runtimeabi.MemoryRuntimeV2StatusOSError)
	emitWorkerPackedStatusCheckForTest(e, packedEINVAL, 120, &doneJumps)
	emitLifecycleStateCheckForTest(
		e,
		linuxX64MemoryLifecycleActive,
		121,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootDomainArenaOffset,
		1,
		122,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerRegistryLockOffset,
		0,
		123,
		&doneJumps,
	)
	e.Emit(0x4d, 0x89, 0xb4, 0x24) // mov [r12+domain_arena], r14
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDomainArenaOffset))
	e.Emit(0x4c, 0x89, 0xef) // mov rdi, r13
	e.Emit(0x48, 0x89, 0xde) // mov rsi, rbx
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerTaskV2))
	emitDomainMovRcxImm64ForTest(e, 1)
	e.MovR8dImm32(1)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusDomainClosed,
		124,
		&doneJumps,
	)
	emitDomainRootCountsForTest(e, 1, 0, 124, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		124,
		&doneJumps,
	)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func domainMadviseIndependentCloseObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 8)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		190,
		&doneJumps,
	)
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainTaskV2,
		runtimeabi.MemoryDomainOwnerTaskV2,
		1,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 191, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
	e.Emit(0x4c, 0x89, 0xdb) // mov rbx, r11
	emitDomainInstallMadviseErrnoFilterForTest(e, 192)
	e.Emit(0x4c, 0x89, 0xef) // mov rdi, r13
	e.Emit(0x48, 0x89, 0xde) // mov rsi, rbx
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerTaskV2))
	emitDomainMovRcxImm64ForTest(e, 1)
	e.MovR8dImm32(1)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 194, &doneJumps,
	)
	emitDomainRootCountsForTest(e, 1, 0, 195, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 197, &doneJumps,
	)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func domainConcurrentOpenCloseObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 24)
	doneJumps := make([]int, 0, 64)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		125,
		&doneJumps,
	)
	for ownerID := uint64(1); ownerID <= 2; ownerID++ {
		emitDomainPrepareTypedOwnerForTest(
			e, &relocs, runtimeabi.MemoryDomainOwnerTaskV2, ownerID, 0,
		)
		e.TestRaxRax()
		publishedAt := e.JnzRel32()
		emitLifecycleFailureForTest(e, 126, &doneJumps)
		patchRuntimeJumpForTest(e, publishedAt)
	}
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 126, &doneJumps)
	e.MovR13Rax()
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 127, &doneJumps)
	e.Emit(0x49, 0x89, 0xc6) // mov r14, rax
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 128, &doneJumps)
	e.MovR15Rax()

	openChild0At := emitWorkerRaceCloneForTest(e, 14, 129, &doneJumps)
	openChild1At := emitWorkerRaceCloneForTest(e, 15, 130, &doneJumps)
	emitWorkerReleaseRaceChildrenForTest(e)
	emitLifecycleWaitChildForTest(e, 131, &doneJumps)
	emitLifecycleWaitChildForTest(e, 132, &doneJumps)
	emitDomainValidateConcurrentOpenForTest(e, &relocs, &doneJumps)

	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainActorV2,
		runtimeabi.MemoryDomainOwnerActorV2,
		3,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		139,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0x55, 0x28) // mov [r13+40], rdx
	e.Emit(0x4d, 0x89, 0x5d, 0x30) // mov [r13+48], r11
	emitDomainResetRaceSharedForTest(e)
	closeChild0At := emitWorkerRaceCloneForTest(e, 14, 140, &doneJumps)
	closeChild1At := emitWorkerRaceCloneForTest(e, 15, 141, &doneJumps)
	emitWorkerReleaseRaceChildrenForTest(e)
	emitLifecycleWaitChildForTest(e, 142, &doneJumps)
	emitLifecycleWaitChildForTest(e, 143, &doneJumps)
	emitDomainValidateConcurrentCloseForTest(e, &doneJumps)
	emitDomainRootCountsForTest(e, 3, 0, 147, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		149,
		&doneJumps,
	)
	e.XorEaxEax()

	parentDoneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, parentDoneAt)
	}
	e.Emit(0x89, 0xc3) // mov ebx, eax
	emitWorkerMunmapIfMappedForTest(e, 14, lifecycleChildStackBytes)
	emitWorkerMunmapIfMappedForTest(e, 15, lifecycleChildStackBytes)
	emitWorkerMunmapIfMappedForTest(e, 13, lifecycleSharedBytes)
	e.Emit(0x89, 0xd8) // mov eax, ebx
	emitWorkerTestRestoreAndReturn(e)

	patchMemoryRuntimeJump(e, openChild0At, len(e.Buf))
	emitDomainRaceChildOpenForTest(e, &relocs, 8, 16, 48, 1)
	patchMemoryRuntimeJump(e, openChild1At, len(e.Buf))
	emitDomainRaceChildOpenForTest(e, &relocs, 24, 32, 56, 2)
	patchMemoryRuntimeJump(e, closeChild0At, len(e.Buf))
	emitDomainRaceChildCloseForTest(
		e, &relocs, 8, runtimeabi.MemoryDomainOwnerActorV2, 3,
	)
	patchMemoryRuntimeJump(e, closeChild1At, len(e.Buf))
	emitDomainRaceChildCloseForTest(
		e, &relocs, 24, runtimeabi.MemoryDomainOwnerActorV2, 3,
	)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func domainOpenShutdownRaceObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 16)
	doneJumps := make([]int, 0, 40)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		150,
		&doneJumps,
	)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 151, &doneJumps)
	e.MovR13Rax()
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 152, &doneJumps)
	e.Emit(0x49, 0x89, 0xc6) // mov r14, rax
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 153, &doneJumps)
	e.MovR15Rax()
	openChildAt := emitWorkerRaceCloneForTest(e, 14, 154, &doneJumps)
	shutdownChildAt := emitWorkerRaceCloneForTest(e, 15, 155, &doneJumps)
	emitWorkerReleaseRaceChildrenForTest(e)
	emitLifecycleWaitChildForTest(e, 156, &doneJumps)
	emitLifecycleWaitChildForTest(e, 157, &doneJumps)
	emitDomainValidateOpenShutdownRaceForTest(e, &relocs, &doneJumps)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootNonprocessCountOffset,
		0,
		163,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootDomainArenaOffset,
		0,
		165,
		&doneJumps,
	)
	e.XorEaxEax()
	parentDoneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, parentDoneAt)
	}
	e.Emit(0x89, 0xc3) // mov ebx, eax
	emitWorkerMunmapIfMappedForTest(e, 14, lifecycleChildStackBytes)
	emitWorkerMunmapIfMappedForTest(e, 15, lifecycleChildStackBytes)
	emitWorkerMunmapIfMappedForTest(e, 13, lifecycleSharedBytes)
	e.Emit(0x89, 0xd8) // mov eax, ebx
	emitWorkerTestRestoreAndReturn(e)

	patchMemoryRuntimeJump(e, openChildAt, len(e.Buf))
	emitWorkerRaceChildWaitForTest(e)
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		1,
		0,
	)
	e.Emit(0x49, 0x89, 0x45, 0x08) // mov [r13+8], rax
	e.Emit(0x49, 0x89, 0x55, 0x10) // mov [r13+16], rdx
	e.Emit(0x4d, 0x89, 0x5d, 0x20) // mov [r13+32], r11
	emitWorkerChildExitForTest(e, 0)
	patchMemoryRuntimeJump(e, shutdownChildAt, len(e.Buf))
	emitWorkerRaceChildWaitForTest(e)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	e.Emit(0x49, 0x89, 0x45, 0x18) // mov [r13+24], rax
	emitWorkerChildExitForTest(e, 0)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func domainCloseShutdownRaceObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 16)
	doneJumps := make([]int, 0, 40)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		175,
		&doneJumps,
	)
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainTaskV2,
		runtimeabi.MemoryDomainOwnerTaskV2,
		1,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		176,
		&doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3)       // mov rbx, rdx
	e.Emit(0x4c, 0x89, 0x1c, 0x24) // mov [rsp], r11
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 177, &doneJumps)
	e.MovR13Rax()
	e.Emit(0x49, 0x89, 0x5d, 0x28) // mov [r13+40], rbx
	e.Emit(0x4c, 0x8b, 0x1c, 0x24) // mov r11, [rsp]
	e.Emit(0x4d, 0x89, 0x5d, 0x30) // mov [r13+48], r11
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 178, &doneJumps)
	e.Emit(0x49, 0x89, 0xc6) // mov r14, rax
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 179, &doneJumps)
	e.MovR15Rax()
	closeChildAt := emitWorkerRaceCloneForTest(e, 14, 180, &doneJumps)
	shutdownChildAt := emitWorkerRaceCloneForTest(e, 15, 181, &doneJumps)
	emitWorkerReleaseRaceChildrenForTest(e)
	emitLifecycleWaitChildForTest(e, 182, &doneJumps)
	emitLifecycleWaitChildForTest(e, 183, &doneJumps)
	emitDomainValidateCloseShutdownRaceForTest(e, &relocs, &doneJumps)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootNonprocessCountOffset,
		0,
		188,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootDomainArenaOffset,
		0,
		189,
		&doneJumps,
	)
	e.XorEaxEax()
	parentDoneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, parentDoneAt)
	}
	e.Emit(0x89, 0xc3) // mov ebx, eax
	emitWorkerMunmapIfMappedForTest(e, 14, lifecycleChildStackBytes)
	emitWorkerMunmapIfMappedForTest(e, 15, lifecycleChildStackBytes)
	emitWorkerMunmapIfMappedForTest(e, 13, lifecycleSharedBytes)
	e.Emit(0x89, 0xd8) // mov eax, ebx
	emitWorkerTestRestoreAndReturn(e)

	patchMemoryRuntimeJump(e, closeChildAt, len(e.Buf))
	emitDomainRaceChildCloseForTest(
		e, &relocs, 8, runtimeabi.MemoryDomainOwnerTaskV2, 1,
	)
	patchMemoryRuntimeJump(e, shutdownChildAt, len(e.Buf))
	emitWorkerRaceChildWaitForTest(e)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	e.Emit(0x49, 0x89, 0x45, 0x18) // mov [r13+24], rax
	emitWorkerChildExitForTest(e, 0)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitDomainValidateCloseShutdownRaceForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x8b, 0x45, 0x08) // mov rax, [r13+8]
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		184,
		doneJumps,
	)
	e.Emit(0x49, 0x8b, 0x45, 0x18) // mov rax, [r13+24]
	e.TestRaxRax()
	shutdownAt := e.JzRel32()
	e.CmpRaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty))
	retryAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 185, doneJumps)
	patchMemoryRuntimeJump(e, retryAt, len(e.Buf))
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		186,
		doneJumps,
	)
	finishedAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, shutdownAt, len(e.Buf))
	emitLifecycleStateCheckForTest(
		e,
		linuxX64MemoryLifecycleShutDown,
		187,
		doneJumps,
	)
	patchMemoryRuntimeJump(e, finishedAt, len(e.Buf))
}

func domainParentTamperObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 12)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		166,
		&doneJumps,
	)
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainTaskV2,
		runtimeabi.MemoryDomainOwnerTaskV2,
		1,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		167,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
	emitDomainOpenRegisterForTest(
		e,
		&relocs,
		13,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		2,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		168,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx
	emitDomainSetSlotQwordForTest(
		e,
		2,
		linuxX64MemoryDomainParentOffset,
		runtimeabi.MemoryProcessRootDomainHandleV2,
	)
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusDomainMismatch,
		169,
		&doneJumps,
	)
	emitDomainRootCountsForTest(e, 2, 2, 170, &doneJumps)
	emitDomainSetSlotQwordForTest(
		e,
		2,
		linuxX64MemoryDomainParentOffset,
		0x0000000100000002,
	)
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		172,
		&doneJumps,
	)
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		173,
		&doneJumps,
	)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		174,
		&doneJumps,
	)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitDomainValidateOpenShutdownRaceForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x8b, 0x45, 0x08) // mov rax, [r13+8]
	e.TestRaxRax()
	openWonAt := e.JzRel32()
	e.CmpRaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusShutDown))
	shutdownWonAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 158, doneJumps)

	patchMemoryRuntimeJump(e, openWonAt, len(e.Buf))
	e.Emit(0x49, 0x8b, 0x45, 0x18) // mov rax, [r13+24]
	e.CmpRaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty))
	shutdownBlockedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 159, doneJumps)
	patchMemoryRuntimeJump(e, shutdownBlockedAt, len(e.Buf))
	e.Emit(0x49, 0x8b, 0x7d, 0x10) // mov rdi, [r13+16]
	e.Emit(0x49, 0x8b, 0x75, 0x20) // mov rsi, [r13+32]
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerRequestV2))
	emitDomainMovRcxImm64ForTest(e, 1)
	e.MovR8dImm32(1)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		160,
		doneJumps,
	)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		161,
		doneJumps,
	)
	finishedAt := e.JmpRel32()

	patchMemoryRuntimeJump(e, shutdownWonAt, len(e.Buf))
	e.Emit(0x49, 0x8b, 0x45, 0x18) // mov rax, [r13+24]
	e.TestRaxRax()
	shutdownOKAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 162, doneJumps)
	patchMemoryRuntimeJump(e, shutdownOKAt, len(e.Buf))
	e.Emit(0x49, 0x83, 0x7d, 0x10, 0x00) // cmp qword [r13+16], 0
	handleZeroAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 162, doneJumps)
	patchMemoryRuntimeJump(e, handleZeroAt, len(e.Buf))
	e.Emit(0x49, 0x83, 0x7d, 0x20, 0x00) // cmp qword [r13+32], 0
	authorityZeroAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 162, doneJumps)
	patchMemoryRuntimeJump(e, authorityZeroAt, len(e.Buf))
	patchMemoryRuntimeJump(e, finishedAt, len(e.Buf))
}

func emitDomainValidateConcurrentOpenForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x8b, 0x45, 0x08) // mov rax, [r13+8]
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		133,
		doneJumps,
	)
	e.Emit(0x49, 0x8b, 0x45, 0x18) // mov rax, [r13+24]
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		134,
		doneJumps,
	)
	e.Emit(0x49, 0x8b, 0x5d, 0x10) // mov rbx, [r13+16]
	e.Emit(0x48, 0x85, 0xdb)       // test rbx, rbx
	firstNonzeroAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, 135, doneJumps)
	patchRuntimeJumpForTest(e, firstNonzeroAt)
	e.Emit(0x49, 0x8b, 0x45, 0x20) // mov rax, [r13+32]
	e.TestRaxRax()
	secondNonzeroAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, 136, doneJumps)
	patchRuntimeJumpForTest(e, secondNonzeroAt)
	e.Emit(0x48, 0x39, 0xd8) // cmp rax, rbx
	uniqueAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, 137, doneJumps)
	patchRuntimeJumpForTest(e, uniqueAt)
	e.Emit(0x48, 0x89, 0xdf)       // mov rdi, rbx
	e.Emit(0x49, 0x8b, 0x75, 0x30) // mov rsi, [r13+48]
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerTaskV2))
	emitDomainMovRcxImm64ForTest(e, 1)
	e.MovR8dImm32(1)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		138,
		doneJumps,
	)
	e.Emit(0x49, 0x8b, 0x7d, 0x20) // mov rdi, [r13+32]
	e.Emit(0x49, 0x8b, 0x75, 0x38) // mov rsi, [r13+56]
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerTaskV2))
	emitDomainMovRcxImm64ForTest(e, 2)
	e.MovR8dImm32(1)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		138,
		doneJumps,
	)
}

func emitDomainResetRaceSharedForTest(e *x64.Emitter) {
	e.Emit(0x49, 0xc7, 0x45, 0x00, 0, 0, 0, 0) // start = 0
	e.Emit(0x49, 0xc7, 0x45, 0x08, 0, 0, 0, 0) // status0 = 0
	e.Emit(0x49, 0xc7, 0x45, 0x18, 0, 0, 0, 0) // status1 = 0
}

func emitDomainValidateConcurrentCloseForTest(
	e *x64.Emitter,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x8b, 0x45, 0x08) // mov rax, [r13+8]
	e.TestRaxRax()
	firstOKAt := e.JzRel32()
	e.CmpRaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusDomainClosed))
	firstClosedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 144, doneJumps)
	patchMemoryRuntimeJump(e, firstOKAt, len(e.Buf))
	e.Emit(0x49, 0x8b, 0x45, 0x18) // mov rax, [r13+24]
	e.CmpRaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusDomainClosed))
	secondClosedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 145, doneJumps)
	firstDoneAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, firstClosedAt, len(e.Buf))
	e.Emit(0x49, 0x8b, 0x45, 0x18) // mov rax, [r13+24]
	e.TestRaxRax()
	secondOKAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 146, doneJumps)
	patchMemoryRuntimeJump(e, secondOKAt, len(e.Buf))
	patchMemoryRuntimeJump(e, secondClosedAt, len(e.Buf))
	patchMemoryRuntimeJump(e, firstDoneAt, len(e.Buf))
}

func emitDomainRaceChildOpenForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	statusOffset byte,
	handleOffset byte,
	authorityOffset byte,
	ownerID uint64,
) {
	emitWorkerRaceChildWaitForTest(e)
	emitDomainOpenImmediateForTest(
		e,
		relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainTaskV2,
		runtimeabi.MemoryDomainOwnerTaskV2,
		ownerID,
		0,
	)
	e.Emit(0x49, 0x89, 0x45, statusOffset)    // mov [r13+offset], rax
	e.Emit(0x49, 0x89, 0x55, handleOffset)    // mov [r13+offset], rdx
	e.Emit(0x4d, 0x89, 0x5d, authorityOffset) // mov [r13+offset], r11
	emitWorkerChildExitForTest(e, 0)
}

func emitDomainRaceChildCloseForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	statusOffset byte,
	ownerKind runtimeabi.MemoryDomainOwnerKindV2,
	ownerID uint64,
) {
	emitWorkerRaceChildWaitForTest(e)
	e.Emit(0x49, 0x8b, 0x7d, 0x28) // mov rdi, [r13+40]
	e.Emit(0x49, 0x8b, 0x75, 0x30) // mov rsi, [r13+48]
	e.MovEdxImm32(uint32(ownerKind))
	emitDomainMovRcxImm64ForTest(e, ownerID)
	e.MovR8dImm32(1)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
	e.Emit(0x49, 0x89, 0x45, statusOffset) // mov [r13+offset], rax
	emitWorkerChildExitForTest(e, 0)
}

func emitDomainOpenImmediateForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	parent uint64,
	kind runtimeabi.MemoryDomainKindV2,
	ownerKind runtimeabi.MemoryDomainOwnerKindV2,
	ownerID uint64,
	budget uint64,
	rootProbe ...maintenanceRootProbeForTest,
) {
	emitDomainPrepareTypedOwnerForTest(
		e, relocs, ownerKind, ownerID, budget, rootProbe...,
	)
	emitDomainMovRdiImm64ForTest(e, parent)
	parentAuthority := parent
	if parent == runtimeabi.MemoryProcessRootDomainHandleV2 {
		parentAuthority = runtimeabi.MemoryProcessRootAllocatorAuthorityV1
	}
	emitDomainMovRsiImm64ForTest(e, parentAuthority)
	emitDomainOpenTailForTest(e, relocs, kind, ownerKind, ownerID, budget)
}

func emitDomainOpenRegisterForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	parentRegister int,
	kind runtimeabi.MemoryDomainKindV2,
	ownerKind runtimeabi.MemoryDomainOwnerKindV2,
	ownerID uint64,
	budget uint64,
) {
	emitDomainPrepareTypedOwnerForTest(e, relocs, ownerKind, ownerID, budget)
	if ownerKind == runtimeabi.MemoryDomainOwnerRequestV2 {
		// Publish the request row's exact parent-owner binding from the live
		// parent slot before invoking open8.
		e.SubRspImm32(16)
		e.MovMem64RspDispRax(0)
		emitRuntimeCallForTest(e, relocs, lifecycleRootProbeSymbolForTest)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(linuxX64MemoryRootDomainArenaOffset)
		e.Emit(0x49, 0x89, 0xc2) // mov r10, rax (domain arena)
		e.MovRaxFromRspDisp(0)
		e.Emit(0x49, 0x89, 0xc1) // mov r9, rax (request owner row)
		e.Emit(0x4c, 0x89, 0xd0) // mov rax, r10 (domain arena)
		e.AddRspImm32(16)
		e.Emit(0x44, 0x89, 0xea) // mov edx, r13d
		e.Emit(0x83, 0xea, 0x01) // sub edx, 1
		e.Emit(0x48, 0x89, 0xd1) // mov rcx, rdx
		e.Emit(0x48, 0xc1, 0xe1, byte(linuxX64MemoryDomainSlotShift))
		e.Emit(0x48, 0x01, 0xc8) // add rax, rcx
		e.AddRaxImm32(linuxX64MemoryDomainHeaderBytes)
		e.Emit(0x49, 0x89, 0xc2) // mov r10, rax (parent slot)
		for _, field := range []struct {
			source int32
			target int32
			kind   bool
		}{
			{linuxX64MemoryDomainKindOwnerOffset, 16, true},
			{linuxX64MemoryDomainOwnerHandleOffset, 24, false},
			{linuxX64MemoryDomainOwnerGenerationOffset, 32, false},
		} {
			e.Emit(0x4c, 0x89, 0xd7) // mov rdi, r10
			e.MovRaxFromRdiDisp(field.source)
			if field.kind {
				e.Emit(0x48, 0xc1, 0xe8, 0x20)
			}
			e.Emit(0x4c, 0x89, 0xcf) // mov rdi, r9
			e.MovMem64RdiDispRax(field.target)
		}
		e.Emit(0x4c, 0x89, 0xc8) // mov rax, r9 (request owner row)
	}
	switch parentRegister {
	case 13:
		e.Emit(0x4c, 0x89, 0xef) // mov rdi, r13
	default:
		panic("unsupported domain parent register")
	}
	e.Emit(0x48, 0x89, 0xfe) // mov rsi, rdi
	emitDomainOpenTailForTest(e, relocs, kind, ownerKind, ownerID, budget)
}

func emitDomainOpenTailForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	kind runtimeabi.MemoryDomainKindV2,
	ownerKind runtimeabi.MemoryDomainOwnerKindV2,
	ownerID uint64,
	budget uint64,
) {
	// Preserve the publisher-owned row while supplying the exact open8 ABI:
	// parent pair, kind, owner identity, budget, and an explicit out16 record.
	e.SubRspImm32(48)
	e.MovMem64RspDispRax(32)
	e.MovRaxImm64(domainExpectedBudgetForTest(ownerKind, ownerID, budget))
	e.MovMem64RspDispRax(0)
	e.Emit(0x48, 0x8d, 0x44, 0x24, 0x10) // lea rax, [rsp+16]
	e.MovMem64RspDispRax(8)
	e.Emit(0x48, 0xba) // movabs rdx, kind
	emitWorkerUint64ForTest(e, uint64(kind))
	e.Emit(0x48, 0xb9) // movabs rcx, owner kind
	emitWorkerUint64ForTest(e, uint64(ownerKind))
	e.Emit(0x49, 0xb8) // movabs r8, owner id
	emitWorkerUint64ForTest(e, ownerID)
	e.Emit(0x49, 0xb9) // movabs r9, owner generation
	emitWorkerUint64ForTest(e, 1)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainOpenV2Symbol)
	e.MovRdxFromRspDisp(16)
	e.Emit(0x4c, 0x8b, 0x5c, 0x24, 0x18) // mov r11, [rsp+24]
	e.TestRaxRax()
	failedAt := e.JnzRel32()
	e.MovRaxFromRspDisp(32)
	e.TestRaxRax()
	noRowAt := e.JzRel32()
	e.MovRdiRax()
	e.MovMem64RdiDispRdx(domainOwnerBindingDomainOffsetForTest(ownerKind))
	e.Emit(0x4c, 0x89, 0x9f)
	emitWorkerUint32ForTest(e, uint32(domainOwnerBindingAuthorityOffsetForTest(ownerKind)))
	e.XorEaxEax()
	finishedAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, noRowAt, len(e.Buf))
	e.XorEaxEax()
	patchMemoryRuntimeJump(e, failedAt, len(e.Buf))
	patchMemoryRuntimeJump(e, finishedAt, len(e.Buf))
	e.AddRspImm32(48)
}

func emitDomainPrepareTypedOwnerForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	ownerKind runtimeabi.MemoryDomainOwnerKindV2,
	ownerID uint64,
	budget uint64,
	rootProbe ...maintenanceRootProbeForTest,
) {
	if len(rootProbe) > 1 {
		panic("typed-owner test accepts at most one exact root probe")
	}
	var shape domainOwnerShape
	found := false
	for _, candidate := range domainOwnerShapes() {
		if candidate.ownerKind == ownerKind {
			shape = candidate
			found = true
			break
		}
	}
	if !found || ownerID == 0 || ownerID > uint64(shape.descriptor.RowCount) {
		e.XorEaxEax()
		return
	}

	if len(rootProbe) == 1 {
		emitMaintenanceLoadExactRootForTest(e, relocs, rootProbe[0])
	} else {
		emitRuntimeCallForTest(e, relocs, lifecycleRootProbeSymbolForTest)
	}
	e.MovRdiRax()
	e.AddRdiImm32(linuxX64MemoryRootTypedOwnerDirectoryOffset)
	e.MovEaxFromRdiDisp(linuxX64MemoryTypedDirectoryABIOffset)
	e.CmpEaxImm32(2)
	inactiveAt := e.JnzRel32()
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedDirectoryBoundMaskOffset)
	e.Emit(0x48, 0xf7, 0xc0)
	emitWorkerUint32(e, 1<<shape.ordinal)
	boundAt := e.JnzRel32()

	e.PushRdi()
	emitLifecycleMmapForTest(e, shape.descriptor.ArenaBytes)
	e.MovRdxRax()
	e.PopRdi()
	e.TestRaxRax()
	mappedAt := e.JgeRel32()
	mapFailedAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, mappedAt, len(e.Buf))
	bindShapes := []domainOwnerShape{shape}
	boundMask := uint32(1 << shape.ordinal)
	if shape.class == runtimeabi.MemoryTypedOwnerResolverSurfaceRenderV2 ||
		shape.class == runtimeabi.MemoryTypedOwnerResolverSurfaceTextV2 {
		bindShapes = bindShapes[:0]
		boundMask = 0
		for _, candidate := range domainOwnerShapes() {
			if candidate.class == runtimeabi.MemoryTypedOwnerResolverSurfaceRenderV2 ||
				candidate.class == runtimeabi.MemoryTypedOwnerResolverSurfaceTextV2 {
				bindShapes = append(bindShapes, candidate)
				boundMask |= 1 << candidate.ordinal
			}
		}
	}
	for _, bindShape := range bindShapes {
		emitDomainBindTypedEntryForTest(e, bindShape)
	}
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedDirectoryBoundMaskOffset)
	e.Emit(0x48, 0x0d)
	emitWorkerUint32(e, int(boundMask))
	e.MovMem64RdiDispRax(linuxX64MemoryTypedDirectoryBoundMaskOffset)
	e.AddRdiImm32(linuxX64MemoryTypedDirectoryEntriesOffset +
		int32(shape.ordinal)*linuxX64MemoryTypedDirectoryEntryBytes)
	entryReadyAt := e.JmpRel32()

	patchMemoryRuntimeJump(e, boundAt, len(e.Buf))
	e.AddRdiImm32(linuxX64MemoryTypedDirectoryEntriesOffset +
		int32(shape.ordinal)*linuxX64MemoryTypedDirectoryEntryBytes)
	e.MovRdxFromRdiDisp(linuxX64MemoryTypedEntryArenaBaseOffset)
	patchMemoryRuntimeJump(e, entryReadyAt, len(e.Buf))
	e.MovRaxRdx()
	e.AddRaxImm32(int32((ownerID - 1) * uint64(shape.descriptor.RowBytes)))
	e.MovRdiRax()
	e.MovRaxImm64(1)
	e.MovMem64RdiDispRax(int32(shape.descriptor.GenerationOffset))
	e.MovMem64RdiDispRax(int32(shape.descriptor.StateOffset))
	if shape.class != runtimeabi.MemoryTypedOwnerResolverActorTaskV2 {
		e.MovMem32RdiDispImm32(4, int32(ownerID-1))
	}
	e.XorEaxEax()
	e.MovMem64RdiDispRax(int32(shape.descriptor.DomainOffset))
	e.MovMem64RdiDispRax(int32(shape.descriptor.AuthorityOffset))
	if shape.class == runtimeabi.MemoryTypedOwnerResolverActorTaskV2 {
		flag := int32(0)
		if ownerKind == runtimeabi.MemoryDomainOwnerTaskV2 {
			flag = 1
		}
		e.MovMem32RdiDispImm32(280, flag)
	}
	if ownerKind == runtimeabi.MemoryDomainOwnerRequestV2 {
		e.MovRaxImm64(uint64(runtimeabi.MemoryDomainOwnerProcessV2))
		e.MovMem64RdiDispRax(16)
		e.MovRaxImm64(1)
		e.MovMem64RdiDispRax(24)
		e.MovMem64RdiDispRax(32)
		e.MovMem64RdiDispRax(40)
	}
	if ownerKind == runtimeabi.MemoryDomainOwnerIslandV2 {
		e.MovRaxImm64(budget)
		e.MovMem64RdiDispRax(24)
	}
	if ownerKind == runtimeabi.MemoryDomainOwnerRuntimeV2 {
		digest, ok := runtimeabi.MemoryRuntimeOwnerContractDigestV2(ownerID)
		if !ok {
			panic("test Runtime owner contract digest is unavailable")
		}
		for word := 0; word < 4; word++ {
			e.MovRaxImm64(binary.LittleEndian.Uint64(
				digest[word*8 : (word+1)*8],
			))
			e.MovMem64RdiDispRax(32 + int32(word*8))
		}
	}
	e.MovRaxRdi()
	doneAt := e.JmpRel32()

	zeroAt := len(e.Buf)
	patchMemoryRuntimeJump(e, inactiveAt, zeroAt)
	patchMemoryRuntimeJump(e, mapFailedAt, zeroAt)
	e.XorEaxEax()
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

func emitDomainBindTypedEntryForTest(e *x64.Emitter, shape domainOwnerShape) {
	entryOffset := linuxX64MemoryTypedDirectoryEntriesOffset +
		int32(shape.ordinal)*linuxX64MemoryTypedDirectoryEntryBytes
	e.AddRdiImm32(entryOffset)
	e.MovRaxImm64(uint64(1)<<32 | 2)
	e.MovMem64RdiDispRax(linuxX64MemoryTypedEntryControlOffset)
	e.MovMem32RdiDispImm32(linuxX64MemoryTypedEntryResolverClassOffset,
		int32(shape.class))
	e.MovMem32RdiDispImm32(linuxX64MemoryTypedEntryOwnerKindMaskOffset,
		int32(shape.descriptor.OwnerKindMask))
	e.MovMem64RdiDispRdx(linuxX64MemoryTypedEntryArenaBaseOffset)
	e.MovRaxImm64(1)
	e.MovMem64RdiDispRax(linuxX64MemoryTypedEntryArenaGenerationOffset)
	for _, field := range []struct {
		offset int32
		value  uint32
	}{
		{linuxX64MemoryTypedEntryArenaBytesOffset, shape.descriptor.ArenaBytes},
		{linuxX64MemoryTypedEntryRowBytesOffset, shape.descriptor.RowBytes},
		{linuxX64MemoryTypedEntryRowCountOffset, shape.descriptor.RowCount},
		{linuxX64MemoryTypedEntryStateOffsetOffset, shape.descriptor.StateOffset},
		{linuxX64MemoryTypedEntryGenerationOffsetOffset, shape.descriptor.GenerationOffset},
		{linuxX64MemoryTypedEntryDomainOffsetOffset, shape.descriptor.DomainOffset},
		{linuxX64MemoryTypedEntryAuthorityOffsetOffset, shape.descriptor.AuthorityOffset},
		{linuxX64MemoryTypedEntryResolverProfileOffset, shape.descriptor.ResolverProfile},
	} {
		e.MovMem32RdiDispImm32(field.offset, int32(field.value))
	}
	for word := 0; word < 4; word++ {
		e.MovRaxImm64(binary.LittleEndian.Uint64(
			shape.descriptor.LayoutDigest[word*8 : (word+1)*8],
		))
		e.MovMem64RdiDispRax(linuxX64MemoryTypedEntryLayoutDigestOffset + int32(word*8))
	}
	e.AddRdiImm32(-entryOffset)
}

func domainExpectedBudgetForTest(
	ownerKind runtimeabi.MemoryDomainOwnerKindV2,
	ownerID uint64,
	budget uint64,
) uint64 {
	switch ownerKind {
	case runtimeabi.MemoryDomainOwnerTaskV2:
		return runtimeabi.MemoryTaskBudgetBytesV2
	case runtimeabi.MemoryDomainOwnerActorV2:
		return runtimeabi.MemoryActorBudgetBytesV2
	case runtimeabi.MemoryDomainOwnerRequestV2:
		return runtimeabi.MemoryRequestBudgetBytesV2
	case runtimeabi.MemoryDomainOwnerIslandV2:
		return budget
	case runtimeabi.MemoryDomainOwnerSurfaceRenderV2:
		return runtimeabi.MemorySurfaceRenderBudgetBytesV2
	case runtimeabi.MemoryDomainOwnerSurfaceTextV2:
		return runtimeabi.MemorySurfaceTextBudgetBytesV2
	case runtimeabi.MemoryDomainOwnerRuntimeV2:
		switch ownerID {
		case 1:
			return runtimeabi.MemoryRuntimeKernelBudgetBytesV2
		case 2:
			return runtimeabi.MemoryRuntimeSurfaceBudgetBytesV2
		case 3:
			return runtimeabi.MemoryRuntimeActorBudgetBytesV2
		case 4:
			return runtimeabi.MemoryRuntimeActorNetworkBudgetBytesV2
		case 5:
			return runtimeabi.MemoryRuntimeSupervisorFactoryBudgetBytesV2
		}
	}
	return budget
}

func domainOwnerBindingDomainOffsetForTest(
	ownerKind runtimeabi.MemoryDomainOwnerKindV2,
) int32 {
	for _, shape := range domainOwnerShapes() {
		if shape.ownerKind == ownerKind {
			return int32(shape.descriptor.DomainOffset)
		}
	}
	return 0
}

func domainOwnerBindingAuthorityOffsetForTest(
	ownerKind runtimeabi.MemoryDomainOwnerKindV2,
) int32 {
	for _, shape := range domainOwnerShapes() {
		if shape.ownerKind == ownerKind {
			return int32(shape.descriptor.AuthorityOffset)
		}
	}
	return 8
}

func emitDomainMovRsiImm64ForTest(e *x64.Emitter, value uint64) {
	e.Emit(0x48, 0xbe)
	emitWorkerUint64ForTest(e, value)
}

func emitDomainCloseRegisterForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	register int,
	rootProbe ...maintenanceRootProbeForTest,
) {
	switch register {
	case 13:
		e.Emit(0x4c, 0x89, 0xef) // mov rdi, r13
	case 15:
		e.Emit(0x4c, 0x89, 0xff) // mov rdi, r15
	default:
		panic("unsupported domain handle register")
	}
	emitDomainCloseArgumentsForTest(e, relocs, rootProbe...)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
}

func emitDomainCloseImmediateForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	handle uint64,
) {
	emitDomainMovRdiImm64ForTest(e, handle)
	emitDomainMovRsiImm64ForTest(e, handle)
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerTaskV2))
	emitDomainMovRcxImm64ForTest(e, 1)
	e.MovR8dImm32(1)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
}

func emitDomainCloseExactImmediateForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	handle uint64,
	ownerKind runtimeabi.MemoryDomainOwnerKindV2,
	ownerHandle uint64,
) {
	emitDomainMovRdiImm64ForTest(e, handle)
	emitDomainMovRsiImm64ForTest(e, handle)
	e.MovEdxImm32(uint32(ownerKind))
	emitDomainMovRcxImm64ForTest(e, ownerHandle)
	e.MovR8dImm32(1)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
}

func emitDomainCloseArgumentsForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	rootProbe ...maintenanceRootProbeForTest,
) {
	if len(rootProbe) > 1 {
		panic("domain-close test accepts at most one exact root probe")
	}
	e.SubRspImm32(32)
	e.MovRaxRdi()
	e.MovMem64RspDispRax(0)
	if len(rootProbe) == 1 {
		emitMaintenanceLoadExactRootForTest(e, relocs, rootProbe[0])
	} else {
		emitRuntimeCallForTest(e, relocs, lifecycleRootProbeSymbolForTest)
	}
	e.MovMem64RspDispRax(8)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDomainArenaOffset)
	e.TestRaxRax()
	missingArenaAt := e.JzRel32()
	e.MovRdxRax()
	e.MovEcxFromRspDisp(0)
	e.Emit(0x83, 0xe9, 0x01) // sub ecx, 1
	e.Emit(0x48, 0x89, 0xc8) // mov rax, rcx
	e.MovMem64RspDispRax(24)
	e.ShlRaxImm8(linuxX64MemoryDomainSlotShift)
	e.AddRaxRdx()
	e.AddRaxImm32(linuxX64MemoryDomainHeaderBytes)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainKindOwnerOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.MovRdxRax()
	e.Emit(0x48, 0x8b, 0x8f)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryDomainOwnerHandleOffset))
	e.MovR8FromRdiDisp(linuxX64MemoryDomainOwnerGenerationOffset)

	e.MovRaxFromRspDisp(8)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRootAuthorityArenaOffset)
	e.MovR9FromRspDisp(24)
	e.Emit(0x49, 0xc1, 0xe1, byte(linuxX64MemoryAuthoritySlotShift))
	e.Emit(0x4c, 0x01, 0xc8) // add rax, r9
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryAuthorityControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.ShlRaxImm8(32)
	e.MovR9FromRspDisp(24)
	e.Emit(0x49, 0x83, 0xc1, 0x01) // add r9, 1
	e.Emit(0x4c, 0x09, 0xc8)       // or rax, r9
	e.MovRsiRax()
	e.MovRaxFromRspDisp(0)
	e.MovRdiRax()
	readyAt := e.JmpRel32()

	patchMemoryRuntimeJump(e, missingArenaAt, len(e.Buf))
	e.MovRaxFromRspDisp(0)
	e.MovRdiRax()
	e.MovRsiRax()
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerTaskV2))
	emitDomainMovRcxImm64ForTest(e, 1)
	e.MovR8dImm32(1)
	patchMemoryRuntimeJump(e, readyAt, len(e.Buf))
	e.AddRspImm32(32)
}

func emitDomainInstallMadviseErrnoFilterForTest(
	e *x64.Emitter,
	failureCode uint32,
) {
	const (
		prctlSyscall       = 157
		prSetSeccomp       = 22
		prSetNoNewPrivs    = 38
		seccompModeFilter  = 2
		bpfLoadWordAbs     = 0x20
		bpfJumpEqual       = 0x15
		bpfReturn          = 0x06
		seccompReturnEIO   = 0x00050005
		seccompReturnAllow = 0x7fff0000
	)
	filters := []uint64{
		bpfLoadWordAbs,
		uint64(linuxSysMadvise)<<32 | 1<<24 | bpfJumpEqual,
		uint64(seccompReturnEIO)<<32 | bpfReturn,
		uint64(seccompReturnAllow)<<32 | bpfReturn,
	}
	e.SubRspImm32(48)
	for index, filter := range filters {
		emitDomainStoreRspQwordForTest(e, byte(index*8), filter)
	}
	emitDomainStoreRspQwordForTest(e, 32, uint64(len(filters)))
	e.Emit(0x48, 0x8d, 0x04, 0x24)       // lea rax, [rsp]
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x28) // mov [rsp+40], rax

	e.MovEdiImm32(prSetNoNewPrivs)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, 1)
	e.XorEdxEdx()
	e.Emit(0x45, 0x31, 0xd2) // xor r10d, r10d
	e.Emit(0x45, 0x31, 0xc0) // xor r8d, r8d
	e.MovEaxImm32(prctlSyscall)
	e.Syscall()
	emitDomainChildRequireZeroForTest(e, failureCode)

	e.MovEdiImm32(prSetSeccomp)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, seccompModeFilter)
	e.Emit(0x48, 0x8d, 0x54, 0x24, 0x20) // lea rdx, [rsp+32]
	e.Emit(0x45, 0x31, 0xd2)             // xor r10d, r10d
	e.Emit(0x45, 0x31, 0xc0)             // xor r8d, r8d
	e.MovEaxImm32(prctlSyscall)
	e.Syscall()
	emitDomainChildRequireZeroForTest(e, failureCode+1)
	e.AddRspImm32(48)
}

func emitDomainStoreRspQwordForTest(e *x64.Emitter, offset byte, value uint64) {
	e.Emit(0x48, 0xb8) // movabs rax, value
	emitWorkerUint64ForTest(e, value)
	e.MovMem64RspDispRax(int32(offset))
}

func emitDomainChildRequireZeroForTest(e *x64.Emitter, failureCode uint32) {
	e.TestRaxRax()
	okAt := e.JzRel32()
	emitWorkerChildExitForTest(e, failureCode)
	patchMemoryRuntimeJump(e, okAt, len(e.Buf))
}

func emitDomainFirstPageHeaderCheckForTest(
	e *x64.Emitter,
	retired bool,
	openCount byte,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x8b, 0x84, 0x24) // mov rax, [r12+domain_arena]
	emitWorkerUint32ForTest(e, linuxX64MemoryRootDomainArenaOffset)
	e.Emit(0xf6, 0x00, 0x01) // test byte [rax], 1
	var retiredAt int
	if retired {
		retiredAt = e.JnzRel32()
	} else {
		retiredAt = e.JzRel32()
	}
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, retiredAt)
	e.Emit(0x80, 0xb8) // cmp byte [rax+open_count], value
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryDomainHeaderLiveCountOffset))
	e.Emit(openCount)
	countAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode+1, doneJumps)
	patchRuntimeJumpForTest(e, countAt)
}

func emitDomainHeaderDwordCheckForTest(
	e *x64.Emitter,
	baseRegister int,
	offset int,
	want uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	switch baseRegister {
	case 14:
		e.Emit(0x41, 0x81, 0xbe) // cmp dword [r14+disp32], imm32
	default:
		panic("unsupported domain header base register")
	}
	emitWorkerUint32ForTest(e, uint32(offset))
	emitWorkerUint32ForTest(e, want)
	matchedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, matchedAt)
}

func emitDomainRootCountsForTest(
	e *x64.Emitter,
	issued int,
	nonprocess int,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x8b, 0x84, 0x24) // mov rax, [r12+domain_arena]
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDomainArenaOffset))
	e.TestRaxRax()
	arenaAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, arenaAt)
	e.Emit(0x48, 0x81, 0x78, byte(linuxX64MemoryDomainHeaderIssueSequenceOffset))
	emitWorkerUint32ForTest(e, uint32(issued+1)) // includes the process binding
	issuedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, issuedAt)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootNonprocessCountOffset,
		uint32(nonprocess),
		int(failureCode+1),
		doneJumps,
	)
}

func emitDomainFirstSlotQwordForTest(
	e *x64.Emitter,
	offset int,
	want uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x8b, 0x84, 0x24) // mov rax, [r12+domain_arena]
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDomainArenaOffset))
	e.AddRaxImm32(int32(
		linuxX64MemoryDomainHeaderBytes + linuxX64MemoryDomainSlotBytes + offset,
	))
	e.Emit(0x48, 0x83, 0x38, byte(want)) // cmp qword [rax], want
	okAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, okAt)
}

func emitDomainFirstSlotDwordForTest(
	e *x64.Emitter,
	offset int,
	want uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x8b, 0x84, 0x24) // mov rax, [r12+domain_arena]
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDomainArenaOffset))
	e.Emit(0x81, 0xb8) // cmp dword [rax+disp32], imm32
	emitWorkerUint32ForTest(e, uint32(
		linuxX64MemoryDomainHeaderBytes+linuxX64MemoryDomainSlotBytes+offset,
	))
	emitWorkerUint32ForTest(e, want)
	okAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, okAt)
}

func emitDomainFirstSlotQwordValueForTest(
	e *x64.Emitter,
	offset int,
	want uint64,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x8b, 0x84, 0x24) // mov rax, [r12+domain_arena]
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDomainArenaOffset))
	e.AddRaxImm32(int32(
		linuxX64MemoryDomainHeaderBytes + linuxX64MemoryDomainSlotBytes + offset,
	))
	e.Emit(0x48, 0xb9) // movabs rcx, expected
	emitWorkerUint64ForTest(e, want)
	e.Emit(0x48, 0x39, 0x08) // cmp [rax], rcx
	okAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, okAt)
}

func emitDomainSetFirstSlotQwordForTest(e *x64.Emitter, offset int, value uint64) {
	emitDomainSetSlotQwordForTest(e, 1, offset, value)
}

func emitDomainSetSlotQwordForTest(
	e *x64.Emitter,
	ordinal int,
	offset int,
	value uint64,
) {
	e.Emit(0x49, 0x8b, 0x84, 0x24) // mov rax, [r12+domain_arena]
	emitWorkerUint32ForTest(e, linuxX64MemoryRootDomainArenaOffset)
	e.AddRaxImm32(int32(
		linuxX64MemoryDomainHeaderBytes +
			ordinal*linuxX64MemoryDomainSlotBytes +
			offset,
	))
	e.Emit(0x48, 0xb9) // movabs rcx, value
	emitWorkerUint64ForTest(e, value)
	e.Emit(0x48, 0x89, 0x08) // mov [rax], rcx
}

func emitDomainSetAuthoritySlotQwordForTest(
	e *x64.Emitter,
	ordinal int,
	offset int,
	value uint64,
) {
	e.Emit(0x49, 0x8b, 0x84, 0x24) // mov rax, [r12+authority_arena]
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootAuthorityArenaOffset))
	e.AddRaxImm32(int32((ordinal+1)*linuxX64MemoryAuthoritySlotBytes + offset))
	e.Emit(0x48, 0xb9) // movabs rcx, value
	emitWorkerUint64ForTest(e, value)
	e.Emit(0x48, 0x89, 0x08) // mov [rax], rcx
}

func emitDomainSetRootQwordForTest(e *x64.Emitter, offset int, value uint32) {
	e.Emit(0x49, 0xc7, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(offset))
	emitWorkerUint32ForTest(e, value)
}

func emitDomainHandleCheckForTest(
	e *x64.Emitter,
	register int,
	want uint64,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x48, 0xb8) // movabs rax, expected handle
	emitWorkerUint64ForTest(e, want)
	switch register {
	case 13:
		e.Emit(0x49, 0x39, 0xc5) // cmp r13, rax
	case 15:
		e.Emit(0x49, 0x39, 0xc7) // cmp r15, rax
	default:
		panic("unsupported domain handle register")
	}
	okAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, okAt)
}

func emitDomainMovRdiImm64ForTest(e *x64.Emitter, value uint64) {
	e.Emit(0x48, 0xbf)
	emitWorkerUint64ForTest(e, value)
}
