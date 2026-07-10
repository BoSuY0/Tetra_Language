//go:build linux && amd64

package memrt

import (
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

func TestLinuxX64DomainCandidateRetiresFullSlotPages(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainRetiredPageObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "domain-retired-page")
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

func TestLinuxX64DomainCandidateRetiresBoundedHandleTable(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainHandleLimitObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "domain-handle-limit")
}

func TestLinuxX64DomainCandidateReturnsMmapErrorWithoutMutation(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainMmapFailureObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "domain-mmap-failure")
}

func TestLinuxX64DomainCandidateRollsBackShutdownUnmapError(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainShutdownUnmapFailureObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "domain-shutdown-unmap-failure")
}

func TestLinuxX64DomainCandidateRollsBackMadviseError(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainMadviseFailureObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "domain-madvise-failure")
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
	emitDomainHandleCheckForTest(e, 13, 0x0000000100000002, 31, &doneJumps)
	emitDomainRootCountsForTest(e, 1, 1, 32, &doneJumps)
	emitDomainFirstSlotQwordForTest(
		e,
		linuxX64MemoryDomainKindOffset,
		uint32(runtimeabi.MemoryDomainTaskV2),
		32,
		&doneJumps,
	)
	emitDomainFirstSlotQwordForTest(
		e,
		linuxX64MemoryDomainOwnerKindOffset,
		uint32(runtimeabi.MemoryDomainOwnerTaskV2),
		32,
		&doneJumps,
	)
	emitDomainFirstSlotQwordForTest(
		e,
		linuxX64MemoryDomainOwnerIDOffset,
		11,
		32,
		&doneJumps,
	)
	emitDomainFirstSlotQwordForTest(
		e,
		linuxX64MemoryDomainBudgetOffset,
		0,
		32,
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
		runtimeabi.MemoryDomainActorV2,
		runtimeabi.MemoryDomainOwnerActorV2,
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
	emitDomainHandleCheckForTest(e, 15, 0x0000000200000003, 35, &doneJumps)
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
	emitDomainCloseRegisterForTest(e, &relocs, 15)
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
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusDomainClosed,
		46,
		&doneJumps,
	)
	emitDomainCloseRegisterForTest(e, &relocs, 13)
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
	emitDomainCloseRegisterForTest(e, &relocs, 13)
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

func domainRetiredPageObjectForTest() *tobj.Object {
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
	e.Emit(
		0x4d,
		0x8b,
		0x74,
		0x24,
		byte(linuxX64MemoryRootDomainArenaOffset),
	) // mov r14, [r12+domain_arena]
	e.Emit(0x41, 0xf6, 0x06, 0x01) // test byte [r14], 1
	retiredAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, 65, &doneJumps)
	patchRuntimeJumpForTest(e, retiredAt)
	e.Emit(
		0x41,
		0x80,
		0xbe,
	) // cmp byte [r14+open_count], 0
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryDomainOpenCountOffset))
	e.Emit(0x00)
	openCountZeroAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 66, &doneJumps)
	patchRuntimeJumpForTest(e, openCountZeroAt)

	e.Emit(0x4c, 0x89, 0xf7) // mov rdi, r14
	e.AddRdiImm32(linuxX64MemoryDomainHeaderBytes)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, 4096)
	e.XorEdxEdx() // PROT_NONE
	e.MovEaxImm32(linuxSysMprotect)
	e.Syscall()
	e.TestRaxRax()
	protectedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 67, &doneJumps)
	patchRuntimeJumpForTest(e, protectedAt)
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusDomainClosed,
		68,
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
		runtimeabi.MemoryRuntimeV2StatusDomainClosed,
		68,
		&doneJumps,
	)
	emitWorkerZeroSecondResultForTest(e, 68, &doneJumps)
	emitDomainRootCountsForTest(
		e,
		linuxX64MemoryDomainSlotsPerPage,
		0,
		68,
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
	emitDomainHandleCheckForTest(e, 15, 0x0000002100000022, 70, &doneJumps)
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
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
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
			runtimeabi.MemoryDomainExternalV2,
			runtimeabi.MemoryDomainOwnerRuntimeV2,
			uint64(index+1),
			0,
		)
		emitLifecycleStatusCheckForTest(
			e,
			runtimeabi.MemoryRuntimeV2StatusOK,
			93,
			&doneJumps,
		)
		e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx
		emitDomainCloseRegisterForTest(e, &relocs, 15)
		emitLifecycleStatusCheckForTest(
			e,
			runtimeabi.MemoryRuntimeV2StatusOK,
			94,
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
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		96,
		&doneJumps,
	)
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

func domainHandleLimitObjectForTest() *tobj.Object {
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
		102,
		&doneJumps,
	)
	e.Emit(0x45, 0x31, 0xf6) // xor r14d, r14d
	e.Emit(0x45, 0x31, 0xff) // xor r15d, r15d
	loopAt := len(e.Buf)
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
	e.Emit(0x4c, 0x39, 0xfa) // cmp rdx, r15
	uniqueAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, 104, &doneJumps)
	patchRuntimeJumpForTest(e, uniqueAt)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
	e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		105,
		&doneJumps,
	)
	e.Emit(0x49, 0x83, 0xc6, 0x01) // inc r14
	e.Emit(0x49, 0x81, 0xfe)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryDomainSlotCount))
	loopJumpAt := e.JnzRel32()
	patchMemoryRuntimeJump(e, loopJumpAt, loopAt)
	emitDomainHandleCheckForTest(
		e,
		15,
		0x0001000000010001,
		106,
		&doneJumps,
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
		runtimeabi.MemoryRuntimeV2StatusResourceExhausted,
		106,
		&doneJumps,
	)
	emitWorkerZeroSecondResultForTest(e, 107, &doneJumps)
	emitDomainRootCountsForTest(e, linuxX64MemoryDomainSlotCount, 0, 108, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		110,
		&doneJumps,
	)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func domainMmapFailureObjectForTest() *tobj.Object {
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
	const packedENOMEM = uint64(12)<<32 |
		uint64(runtimeabi.MemoryRuntimeV2StatusOSError)
	emitWorkerPackedStatusCheckForTest(e, packedENOMEM, 113, &doneJumps)
	emitWorkerZeroSecondResultForTest(e, 114, &doneJumps)
	emitDomainRootCountsForTest(e, 0, 0, 115, &doneJumps)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootDomainArenaOffset,
		0,
		117,
		&doneJumps,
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
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		119,
		&doneJumps,
	)
	e.Emit(
		0x4d,
		0x8b,
		0x74,
		0x24,
		byte(linuxX64MemoryRootDomainArenaOffset),
	) // mov r14, [r12+domain_arena]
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
	e.Emit(
		0x4d,
		0x89,
		0x74,
		0x24,
		byte(linuxX64MemoryRootDomainArenaOffset),
	) // mov [r12+domain_arena], r14
	emitDomainCloseRegisterForTest(e, &relocs, 13)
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

func domainMadviseFailureObjectForTest() *tobj.Object {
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
		190,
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
			191,
			&doneJumps,
		)
		if index == linuxX64MemoryDomainSlotsPerPage-1 {
			e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx
			continue
		}
		e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx
		emitDomainCloseRegisterForTest(e, &relocs, 15)
		emitLifecycleStatusCheckForTest(
			e,
			runtimeabi.MemoryRuntimeV2StatusOK,
			192,
			&doneJumps,
		)
	}
	emitDomainRootCountsForTest(
		e,
		linuxX64MemoryDomainSlotsPerPage,
		1,
		193,
		&doneJumps,
	)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 194, &doneJumps)
	e.MovR13Rax()
	e.Emit(0x49, 0x89, 0x5d, 0x28) // mov [r13+40], rbx
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 195, &doneJumps)
	e.Emit(0x49, 0x89, 0xc6) // mov r14, rax
	childAt := emitWorkerRaceCloneForTest(e, 14, 196, &doneJumps)
	emitWorkerReleaseRaceChildrenForTest(e)
	emitLifecycleWaitChildForTest(e, 197, &doneJumps)
	e.Emit(0x49, 0x8b, 0x45, 0x08) // mov rax, [r13+8]
	const packedEIO = uint64(5)<<32 |
		uint64(runtimeabi.MemoryRuntimeV2StatusOSError)
	emitWorkerPackedStatusCheckForTest(e, packedEIO, 198, &doneJumps)
	emitDomainRootCountsForTest(
		e,
		linuxX64MemoryDomainSlotsPerPage,
		1,
		199,
		&doneJumps,
	)
	emitDomainFirstPageHeaderCheckForTest(e, false, 1, 201, &doneJumps)
	e.Emit(0x49, 0x8b, 0x7d, 0x28) // mov rdi, [r13+40]
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		203,
		&doneJumps,
	)
	emitDomainRootCountsForTest(
		e,
		linuxX64MemoryDomainSlotsPerPage,
		0,
		204,
		&doneJumps,
	)
	emitDomainFirstPageHeaderCheckForTest(e, true, 0, 206, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		208,
		&doneJumps,
	)
	e.XorEaxEax()
	parentDoneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, parentDoneAt)
	}
	e.Emit(0x89, 0xc3) // mov ebx, eax
	emitWorkerMunmapIfMappedForTest(e, 14, lifecycleChildStackBytes)
	emitWorkerMunmapIfMappedForTest(e, 13, lifecycleSharedBytes)
	e.Emit(0x89, 0xd8) // mov eax, ebx
	emitWorkerTestRestoreAndReturn(e)

	patchMemoryRuntimeJump(e, childAt, len(e.Buf))
	emitWorkerRaceChildWaitForTest(e)
	emitDomainInstallMadviseErrnoFilterForTest(e, 209)
	e.Emit(0x49, 0x8b, 0x7d, 0x28) // mov rdi, [r13+40]
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
	e.Emit(0x49, 0x89, 0x45, 0x08) // mov [r13+8], rax
	emitWorkerChildExitForTest(e, 0)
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
	emitDomainRaceChildOpenForTest(e, &relocs, 8, 16, 1)
	patchMemoryRuntimeJump(e, openChild1At, len(e.Buf))
	emitDomainRaceChildOpenForTest(e, &relocs, 24, 32, 2)
	patchMemoryRuntimeJump(e, closeChild0At, len(e.Buf))
	emitDomainRaceChildCloseForTest(e, &relocs, 8)
	patchMemoryRuntimeJump(e, closeChild1At, len(e.Buf))
	emitDomainRaceChildCloseForTest(e, &relocs, 24)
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
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 177, &doneJumps)
	e.MovR13Rax()
	e.Emit(0x49, 0x89, 0x5d, 0x28) // mov [r13+40], rbx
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
	emitDomainRaceChildCloseForTest(e, &relocs, 8)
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
		1,
		linuxX64MemoryDomainParentOffset,
		runtimeabi.MemoryProcessRootDomainHandleV2,
	)
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		169,
		&doneJumps,
	)
	emitDomainRootCountsForTest(e, 2, 2, 170, &doneJumps)
	emitDomainSetSlotQwordForTest(
		e,
		1,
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
	e.Emit(0x48, 0x89, 0xdf) // mov rdi, rbx
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		138,
		doneJumps,
	)
	e.Emit(0x49, 0x8b, 0x7d, 0x20) // mov rdi, [r13+32]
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
	e.Emit(0x49, 0x89, 0x45, statusOffset) // mov [r13+offset], rax
	e.Emit(0x49, 0x89, 0x55, handleOffset) // mov [r13+offset], rdx
	emitWorkerChildExitForTest(e, 0)
}

func emitDomainRaceChildCloseForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	statusOffset byte,
) {
	emitWorkerRaceChildWaitForTest(e)
	e.Emit(0x49, 0x8b, 0x7d, 0x28) // mov rdi, [r13+40]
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
) {
	emitDomainMovRdiImm64ForTest(e, parent)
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
	switch parentRegister {
	case 13:
		e.Emit(0x4c, 0x89, 0xef) // mov rdi, r13
	default:
		panic("unsupported domain parent register")
	}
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
	e.Emit(0x48, 0xbe) // movabs rsi, kind
	emitWorkerUint64ForTest(e, uint64(kind))
	e.Emit(0x48, 0xba) // movabs rdx, owner kind
	emitWorkerUint64ForTest(e, uint64(ownerKind))
	e.Emit(0x48, 0xb9) // movabs rcx, owner id
	emitWorkerUint64ForTest(e, ownerID)
	e.Emit(0x49, 0xb8) // movabs r8, budget
	emitWorkerUint64ForTest(e, budget)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainOpenV2Symbol)
}

func emitDomainCloseRegisterForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	register int,
) {
	switch register {
	case 13:
		e.Emit(0x4c, 0x89, 0xef) // mov rdi, r13
	case 15:
		e.Emit(0x4c, 0x89, 0xff) // mov rdi, r15
	default:
		panic("unsupported domain handle register")
	}
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
}

func emitDomainCloseImmediateForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	handle uint64,
) {
	emitDomainMovRdiImm64ForTest(e, handle)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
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
	if offset == 0 {
		e.Emit(0x48, 0x89, 0x04, 0x24) // mov [rsp], rax
		return
	}
	e.Emit(0x48, 0x89, 0x44, 0x24, offset) // mov [rsp+offset], rax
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
	e.Emit(
		0x49,
		0x8b,
		0x44,
		0x24,
		byte(linuxX64MemoryRootDomainArenaOffset),
	) // mov rax, [r12+domain_arena]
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
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryDomainOpenCountOffset))
	e.Emit(openCount)
	countAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode+1, doneJumps)
	patchRuntimeJumpForTest(e, countAt)
}

func emitDomainRootCountsForTest(
	e *x64.Emitter,
	issued int,
	nonprocess int,
	failureCode uint32,
	doneJumps *[]int,
) {
	if issued <= 255 {
		emitLifecycleRootQwordCheckForTest(
			e,
			linuxX64MemoryRootDomainIssuedOffset,
			uint32(issued),
			int(failureCode),
			doneJumps,
		)
	} else {
		emitWorkerRootQwordCheckForTest(
			e,
			linuxX64MemoryRootDomainIssuedOffset,
			int32(issued),
			failureCode,
			doneJumps,
		)
	}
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
	e.Emit(
		0x49,
		0x8b,
		0x44,
		0x24,
		byte(linuxX64MemoryRootDomainArenaOffset),
	) // mov rax, [r12+domain_arena]
	e.AddRaxImm32(int32(linuxX64MemoryDomainHeaderBytes + offset))
	e.Emit(0x48, 0x83, 0x38, byte(want)) // cmp qword [rax], want
	okAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, okAt)
}

func emitDomainSetFirstSlotQwordForTest(e *x64.Emitter, offset int, value uint64) {
	emitDomainSetSlotQwordForTest(e, 0, offset, value)
}

func emitDomainSetSlotQwordForTest(
	e *x64.Emitter,
	ordinal int,
	offset int,
	value uint64,
) {
	e.Emit(
		0x49,
		0x8b,
		0x44,
		0x24,
		byte(linuxX64MemoryRootDomainArenaOffset),
	) // mov rax, [r12+domain_arena]
	e.AddRaxImm32(int32(
		linuxX64MemoryDomainHeaderBytes +
			ordinal*linuxX64MemoryDomainSlotBytes +
			offset,
	))
	e.Emit(0x48, 0xb9) // movabs rcx, value
	emitWorkerUint64ForTest(e, value)
	e.Emit(0x48, 0x89, 0x08) // mov [rax], rcx
}

func emitDomainSetRootQwordForTest(e *x64.Emitter, offset int, value uint32) {
	e.Emit(0x49, 0xc7, 0x44, 0x24, byte(offset))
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
