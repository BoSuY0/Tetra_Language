//go:build linux && amd64

package memrt

import (
	"os/exec"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// Child domain handles are generation<<32 | slot_plus_one. The process domain
// holds generation 1, so the first child issued into slot 0 is generation 2.
const (
	domainFirstChildHandleForTest    = uint64(2)<<32 | 1
	domainSecondChildHandleForTest   = uint64(3)<<32 | 2
	domainFirstChildAuthorityForTest = uint64(2)<<32 | 1
)

func TestLinuxX64DomainCandidateExecutesNestedLifecycle(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainNestedLifecycleObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "domain-nested-lifecycle")
}

func TestLinuxX64DomainCandidateReusesFreedSlotsLIFO(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainSlotReuseObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "domain-slot-reuse")
}

func TestLinuxX64DomainCandidateRejectsBusyAndTamperedDomains(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainBusyTamperedObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "domain-busy-tampered")
}

func TestLinuxX64DomainCandidateClosesChildAcrossReusedSlots(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainReusedSlotChildObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "domain-reused-slot-child")
}

func TestLinuxX64DomainCandidateExhaustsAndReissuesHandleTable(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainHandleLimitObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "domain-handle-limit")
}

func TestLinuxX64DomainCandidateReturnsMmapErrorWithoutMutation(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	mainObject := domainMmapFailureObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "domain-mmap-failure")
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

// A child whose slot no longer names its live parent is an accounting
// violation: the successor close rule seals the process with MEMRT2017
// instead of reporting a recoverable status.
func TestLinuxX64DomainCandidateFatalOnTamperedChildParent(t *testing.T) {
	candidate := domainNativeCandidateForTest(t)
	for _, kind := range []string{"parent-handle", "parent-authority"} {
		kind := kind
		t.Run(kind, func(t *testing.T) {
			path := linkLifecycleConcurrentBinaryForTest(
				t, candidate, domainParentTamperObjectForTest(kind),
				"domain-parent-tamper-"+kind,
			)
			output, runErr := exec.Command(path).CombinedOutput()
			exitErr, ok := runErr.(*exec.ExitError)
			if !ok || exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
				t.Fatalf("tamper run = %v, output=%q", runErr, output)
			}
			want, _ := runtimeabi.MemoryRuntimeV2DomainFatalMessage(
				runtimeabi.MemoryRuntimeV2DomainCloseAccountingFatalDiagnosticCode,
			)
			if string(output) != want {
				t.Fatalf("tamper output = %q, want %q", output, want)
			}
		})
	}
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
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		11,
		runtimeabi.MemoryDomainBudgetRequestV2)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusNotInitialized,
		20,
		&doneJumps,
	)
	emitWorkerZeroSecondResultForTest(e, 21, &doneJumps)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		22,
		&doneJumps,
	)
	emitDomainBindRequestOwnerForTest(e, &relocs)

	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		0,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		11,
		runtimeabi.MemoryDomainBudgetRequestV2)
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
			uint64(runtimeabi.MemoryDomainRequestV2)|1<<32,
		),
		runtimeabi.MemoryDomainOwnerRequestV2,
		11,
		runtimeabi.MemoryDomainBudgetRequestV2)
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
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerKindV2(
			uint64(runtimeabi.MemoryDomainOwnerRequestV2)|1<<32,
		),
		11,
		runtimeabi.MemoryDomainBudgetRequestV2)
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
		runtimeabi.MemoryDomainBudgetRequestV2)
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
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		11,
		runtimeabi.MemoryDomainBudgetRequestV2)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		30,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
	emitDomainHandleCheckForTest(e, 13, domainFirstChildHandleForTest, 31, &doneJumps)
	emitDomainRootCountsForTest(e, 1, 1, 32, &doneJumps)
	emitDomainSlotQwordCheckForTest(
		e, 0, linuxX64MemoryDomainControlOffset,
		2<<32|uint64(linuxX64MemoryDomainStateOpen), 32, &doneJumps,
	)
	emitDomainSlotQwordCheckForTest(
		e, 0, linuxX64MemoryDomainKindOwnerOffset,
		uint64(runtimeabi.MemoryDomainRequestV2)|
			uint64(runtimeabi.MemoryDomainOwnerRequestV2)<<32,
		32, &doneJumps,
	)
	emitDomainFirstSlotQwordForTest(
		e,
		linuxX64MemoryDomainOwnerHandleOffset,
		11,
		32,
		&doneJumps,
	)
	emitDomainFirstSlotQwordForTest(
		e,
		linuxX64MemoryDomainOwnerGenerationOffset,
		1,
		32,
		&doneJumps,
	)
	emitDomainSlotQwordCheckForTest(
		e, 0, linuxX64MemoryDomainBudgetOffset,
		runtimeabi.MemoryDomainBudgetRequestV2, 32, &doneJumps,
	)
	emitDomainSlotQwordCheckForTest(
		e, 0, linuxX64MemoryDomainParentAuthorityOffset,
		uint64(linuxX64MemoryProcessAllocatorAuthorityHandle), 32, &doneJumps,
	)
	emitDomainAuthorityQwordCheckForTest(
		e, 0, linuxX64MemoryAllocatorAuthorityControlOffset,
		2<<32|uint64(linuxX64MemoryAllocatorAuthorityStateActive), 32, &doneJumps,
	)
	emitDomainAuthorityQwordCheckForTest(
		e, 0, linuxX64MemoryAllocatorAuthorityDomainHandleOffset,
		domainFirstChildHandleForTest, 32, &doneJumps,
	)
	emitDomainHeaderDwordCheckForTest(
		e, linuxX64MemoryDomainHeaderABIVersionOffset,
		linuxX64MemoryDomainHeaderABIVersion, 32, &doneJumps,
	)
	emitDomainHeaderDwordCheckForTest(
		e, linuxX64MemoryDomainHeaderLiveSlotCountOffset, 1, 32, &doneJumps,
	)
	emitDomainHeaderQwordCheckForTest(
		e, linuxX64MemoryDomainHeaderIssueSequenceOffset, 2, 32, &doneJumps,
	)
	emitDomainHeaderQwordCheckForTest(
		e, linuxX64MemoryDomainHeaderArenaGenerationOffset, 1, 32, &doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e, linuxX64MemoryRootDomainArenaGenerationOffset, 1, 32, &doneJumps,
	)
	// Owner 22 is a child of the first domain, which the harness presents
	// as a TASK-owned parent for the rest of the nested opens.
	emitDomainForgeNestedParentForTest(e, &relocs, 13, 11, 22)
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		0x0000000300000001,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		22,
		runtimeabi.MemoryDomainBudgetRequestV2)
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
		runtimeabi.MemoryDomainBudgetRequestV2)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		34,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx
	emitDomainHandleCheckForTest(e, 15, domainSecondChildHandleForTest, 35, &doneJumps)
	emitDomainRestoreNestedParentForTest(e, &relocs, 13)
	emitDomainRootCountsForTest(e, 2, 2, 36, &doneJumps)
	emitDomainSlotQwordCheckForTest(
		e, 1, linuxX64MemoryDomainParentAuthorityOffset,
		domainFirstChildAuthorityForTest, 37, &doneJumps,
	)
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
	emitDomainSetRequestRowParentForTest(
		e, &relocs, 33, domainOwnerTestForgedParentKind, 11,
	)
	emitDomainOpenRegisterForTest(
		e,
		&relocs,
		13,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		33,
		runtimeabi.MemoryDomainBudgetRequestV2)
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
	emitDomainAuthorityQwordCheckForTest(
		e, 0, linuxX64MemoryAllocatorAuthorityControlOffset,
		2<<32|uint64(linuxX64MemoryAllocatorAuthorityStateRevoked), 50, &doneJumps,
	)
	emitDomainHeaderDwordCheckForTest(
		e, linuxX64MemoryDomainHeaderFreeCountOffset, 2, 50, &doneJumps,
	)
	emitDomainHeaderDwordCheckForTest(
		e, linuxX64MemoryDomainHeaderFreeHeadPlusOneOffset, 1, 50, &doneJumps,
	)
	emitDomainHeaderDwordCheckForTest(
		e, linuxX64MemoryDomainHeaderLiveSlotCountOffset, 0, 50, &doneJumps,
	)
	emitDomainSlotQwordCheckForTest(
		e, 0, linuxX64MemoryDomainFreeLinkOffset, 2, 50, &doneJumps,
	)
	emitDomainSlotQwordCheckForTest(
		e, 1, linuxX64MemoryDomainFreeLinkOffset, 0, 50, &doneJumps,
	)

	// LIFO reuse: the slot closed last is reissued first with a fresh
	// generation, and the old handle of that slot becomes stale.
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		44,
		runtimeabi.MemoryDomainBudgetRequestV2)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		54,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx
	emitDomainHandleCheckForTest(e, 15, 0x0000000400000001, 55, &doneJumps)
	emitDomainRootCountsForTest(e, 2, 1, 56, &doneJumps)
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		58,
		&doneJumps,
	)
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		45,
		runtimeabi.MemoryDomainBudgetRequestV2)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		59,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
	emitDomainHandleCheckForTest(e, 13, 0x0000000500000002, 59, &doneJumps)
	emitDomainHeaderDwordCheckForTest(
		e, linuxX64MemoryDomainHeaderFreeCountOffset, 0, 59, &doneJumps,
	)
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		59,
		&doneJumps,
	)
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		59,
		&doneJumps,
	)
	emitDomainRootCountsForTest(e, 2, 0, 59, &doneJumps)

	emitDomainUnbindForgedOwnersForTest(e, &relocs)

	emitLifecycleExitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		51,
		&doneJumps,
	)
	emitDomainCloseAfterExitForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusShutDown,
		53,
		&doneJumps,
	)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func domainSlotReuseObjectForTest() *tobj.Object {
	const reuseRounds = 32
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 80)
	doneJumps := make([]int, 0, 96)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		60,
		&doneJumps,
	)
	emitDomainBindRequestOwnerForTest(e, &relocs)
	for index := 0; index < reuseRounds; index++ {
		emitDomainOpenImmediateForTest(
			e,
			&relocs,
			runtimeabi.MemoryProcessRootDomainHandleV2,
			runtimeabi.MemoryDomainRequestV2,
			runtimeabi.MemoryDomainOwnerRequestV2,
			uint64(index+1),
			runtimeabi.MemoryDomainBudgetRequestV2)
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
		emitDomainHandleCheckForTest(
			e, 15, uint64(index+2)<<32|1, 62, &doneJumps,
		)
		emitDomainCloseRegisterForTest(e, &relocs, 15)
		emitLifecycleStatusCheckForTest(
			e,
			runtimeabi.MemoryRuntimeV2StatusOK,
			63,
			&doneJumps,
		)
	}
	// Every round reused the single freed slot: the virgin cursor never
	// advanced while the issue sequence did.
	emitDomainRootCountsForTest(e, 1, 0, 64, &doneJumps)
	emitDomainHeaderDwordCheckForTest(
		e, linuxX64MemoryDomainHeaderFreeCountOffset, 1, 66, &doneJumps,
	)
	emitDomainHeaderDwordCheckForTest(
		e, linuxX64MemoryDomainHeaderFreeHeadPlusOneOffset, 1, 66, &doneJumps,
	)
	emitDomainHeaderDwordCheckForTest(
		e, linuxX64MemoryDomainHeaderLiveSlotCountOffset, 0, 66, &doneJumps,
	)
	emitDomainHeaderDwordCheckForTest(
		e, linuxX64MemoryDomainHeaderRetiredCountOffset, 0, 66, &doneJumps,
	)
	emitDomainHeaderQwordCheckForTest(
		e, linuxX64MemoryDomainHeaderIssueSequenceOffset, reuseRounds+1, 67,
		&doneJumps,
	)
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		68,
		&doneJumps,
	)
	emitDomainSetRequestRowParentForTest(
		e, &relocs, 33, domainOwnerTestForgedParentKind, 1,
	)
	emitDomainOpenRegisterForTest(
		e,
		&relocs,
		13,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		33,
		runtimeabi.MemoryDomainBudgetRequestV2)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		68,
		&doneJumps,
	)
	emitWorkerZeroSecondResultForTest(e, 68, &doneJumps)
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusDomainClosed,
		68,
		&doneJumps,
	)
	emitDomainRootCountsForTest(e, 1, 0, 68, &doneJumps)

	emitDomainSetRequestRowParentForTest(
		e, &relocs, 33, runtimeabi.MemoryDomainOwnerProcessV2, 1,
	)
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		33,
		runtimeabi.MemoryDomainBudgetRequestV2)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		69,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx
	emitDomainHandleCheckForTest(e, 15, (reuseRounds+2)<<32|1, 70, &doneJumps)
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		71,
		&doneJumps,
	)
	emitDomainUnbindForgedOwnersForTest(e, &relocs)
	emitLifecycleExitCallForTest(e, &relocs)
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
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		73,
		&doneJumps,
	)
	emitDomainBindRequestOwnerForTest(e, &relocs)
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		44,
		runtimeabi.MemoryDomainBudgetRequestV2)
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
		0x0000000300000001,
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
		domainFirstChildHandleForTest,
	)
	emitDomainSetFirstSlotQwordForTest(
		e,
		linuxX64MemoryDomainControlOffset,
		3<<32|uint64(linuxX64MemoryDomainStateOpen),
	)
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		83,
		&doneJumps,
	)
	emitDomainSetFirstSlotQwordForTest(
		e,
		linuxX64MemoryDomainControlOffset,
		2<<32|uint64(linuxX64MemoryDomainStateOpen),
	)
	emitDomainSetAuthorityQwordForTest(
		e,
		0,
		linuxX64MemoryAllocatorAuthorityControlOffset,
		2<<32|uint64(linuxX64MemoryAllocatorAuthorityStateRevoked),
	)
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		83,
		&doneJumps,
	)
	emitDomainSetAuthorityQwordForTest(
		e,
		0,
		linuxX64MemoryAllocatorAuthorityControlOffset,
		2<<32|uint64(linuxX64MemoryAllocatorAuthorityStateActive),
	)
	emitDomainCloseImmediateForTest(e, &relocs, 0x0000000300000001)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		84,
		&doneJumps,
	)
	emitDomainCloseImmediateForTest(e, &relocs, 0x0000000200000002)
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
	emitDomainCloseImmediateForTest(e, &relocs, 0x0000000200000000)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
		86,
		&doneJumps,
	)
	emitDomainCloseImmediateForTest(e, &relocs, 0x0000000200010001)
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
	emitDomainUnbindForgedOwnersForTest(e, &relocs)
	emitLifecycleExitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		90,
		&doneJumps,
	)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func domainReusedSlotChildObjectForTest() *tobj.Object {
	const siblingRounds = 32
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 80)
	doneJumps := make([]int, 0, 96)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		91,
		&doneJumps,
	)
	emitDomainBindRequestOwnerForTest(e, &relocs)
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		1,
		runtimeabi.MemoryDomainBudgetRequestV2)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		92,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
	for index := 1; index < siblingRounds; index++ {
		emitDomainOpenImmediateForTest(
			e,
			&relocs,
			runtimeabi.MemoryProcessRootDomainHandleV2,
			runtimeabi.MemoryDomainRequestV2,
			runtimeabi.MemoryDomainOwnerRequestV2,
			uint64(index+1),
			runtimeabi.MemoryDomainBudgetRequestV2)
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
	emitDomainForgeNestedParentForTest(e, &relocs, 13, 1, 33)
	emitDomainOpenRegisterForTest(
		e,
		&relocs,
		13,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		33,
		runtimeabi.MemoryDomainBudgetRequestV2)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		95,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx
	emitDomainHandleCheckForTest(
		e, 15, uint64(siblingRounds+2)<<32|2, 95, &doneJumps,
	)
	emitDomainRestoreNestedParentForTest(e, &relocs, 13)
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
	emitDomainRootCountsForTest(e, 2, 0, 99, &doneJumps)
	emitDomainUnbindForgedOwnersForTest(e, &relocs)
	emitLifecycleExitCallForTest(e, &relocs)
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
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		102,
		&doneJumps,
	)
	emitDomainBindRequestOwnerForTest(e, &relocs)
	emitDomainBindOwnerClassForTest(e, &relocs, domainOwnerTestClass(2))
	e.Emit(0x45, 0x31, 0xf6) // xor r14d, r14d
	e.Emit(0x45, 0x31, 0xff) // xor r15d, r15d
	openLoopAt := len(e.Buf)
	// Every REQUEST row owns one domain: owner r14+1 opens iteration r14.
	emitDomainMovRdiImm64ForTest(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.MovRsiRdi()
	emitTestMovRegImm64(e, testRegRdx, uint64(runtimeabi.MemoryDomainRequestV2))
	emitTestMovRegImm64(e, testRegRcx, uint64(runtimeabi.MemoryDomainOwnerRequestV2))
	e.Emit(0x4d, 0x8d, 0x46, 0x01) // lea r8, [r14+1]
	e.MovR9dImm32(1)
	emitDomainOpenStackTailForTest(e, &relocs, runtimeabi.MemoryDomainBudgetRequestV2)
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
	e.Emit(0x49, 0x89, 0xd7)       // mov r15, rdx
	e.Emit(0x49, 0x83, 0xc6, 0x01) // inc r14
	e.Emit(0x49, 0x81, 0xfe)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryDomainSlotCount))
	openLoopJumpAt := e.JnzRel32()
	patchMemoryRuntimeJump(e, openLoopJumpAt, openLoopAt)
	emitDomainHandleCheckForTest(
		e,
		15,
		uint64(linuxX64MemoryDomainSlotCount+1)<<32|linuxX64MemoryDomainSlotCount,
		105,
		&doneJumps,
	)

	// The REQUEST rows are all in use; a SURFACE_RENDER owner finds the
	// domain arena itself exhausted.
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainSurfaceRenderV2,
		runtimeabi.MemoryDomainOwnerSurfaceRenderV2,
		1,
		runtimeabi.MemoryDomainBudgetSurfaceRenderV2)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusResourceExhausted,
		106,
		&doneJumps,
	)
	emitWorkerZeroSecondResultForTest(e, 107, &doneJumps)
	emitDomainRootCountsForTest(
		e, linuxX64MemoryDomainSlotCount, linuxX64MemoryDomainSlotCount, 108,
		&doneJumps,
	)
	emitDomainHeaderQwordCheckForTest(
		e, linuxX64MemoryDomainHeaderIssueSequenceOffset,
		linuxX64MemoryDomainSlotCount+1, 110, &doneJumps,
	)

	// Close every domain in issue order: ordinal i carries generation i+2.
	e.Emit(0x45, 0x31, 0xf6) // xor r14d, r14d
	closeLoopAt := len(e.Buf)
	e.Emit(0x4c, 0x89, 0xf0)       // mov rax, r14
	e.Emit(0x48, 0x83, 0xc0, 0x02) // add rax, 2
	e.ShlRaxImm8(32)
	e.Emit(0x49, 0x8d, 0x56, 0x01) // lea rdx, [r14+1]
	e.Emit(0x48, 0x09, 0xd0)       // or rax, rdx
	e.MovRdiRax()
	emitDomainCloseTailForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		111,
		&doneJumps,
	)
	e.Emit(0x49, 0x83, 0xc6, 0x01) // inc r14
	e.Emit(0x49, 0x81, 0xfe)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryDomainSlotCount))
	closeLoopJumpAt := e.JnzRel32()
	patchMemoryRuntimeJump(e, closeLoopJumpAt, closeLoopAt)
	emitDomainRootCountsForTest(e, linuxX64MemoryDomainSlotCount, 0, 112, &doneJumps)
	emitDomainHeaderDwordCheckForTest(
		e, linuxX64MemoryDomainHeaderFreeCountOffset, linuxX64MemoryDomainSlotCount,
		114, &doneJumps,
	)
	emitDomainHeaderDwordCheckForTest(
		e, linuxX64MemoryDomainHeaderLiveSlotCountOffset, 0, 114, &doneJumps,
	)

	// The last closed slot is reissued first with the next generation.
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		3,
		runtimeabi.MemoryDomainBudgetRequestV2)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		115,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx
	emitDomainHandleCheckForTest(
		e,
		15,
		uint64(linuxX64MemoryDomainSlotCount+2)<<32|linuxX64MemoryDomainSlotCount,
		116,
		&doneJumps,
	)
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		117,
		&doneJumps,
	)
	emitDomainUnbindForgedOwnersForTest(e, &relocs)
	emitLifecycleExitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		118,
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
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		111,
		&doneJumps,
	)
	emitDomainBindRequestOwnerForTest(e, &relocs)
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
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		1,
		runtimeabi.MemoryDomainBudgetRequestV2)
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
	emitDomainUnbindForgedOwnersForTest(e, &relocs)
	emitLifecycleExitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		118,
		&doneJumps,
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
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		125,
		&doneJumps,
	)
	emitDomainBindRequestOwnerForTest(e, &relocs)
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
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		3,
		runtimeabi.MemoryDomainBudgetRequestV2)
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
	emitDomainRootCountsForTest(e, 2, 0, 147, &doneJumps)
	emitDomainUnbindForgedOwnersForTest(e, &relocs)
	emitLifecycleExitCallForTest(e, &relocs)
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

func domainParentTamperObjectForTest(kind string) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 16)
	doneJumps := make([]int, 0, 16)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		166,
		&doneJumps,
	)
	emitDomainBindRequestOwnerForTest(e, &relocs)
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		1,
		runtimeabi.MemoryDomainBudgetRequestV2,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		167,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
	emitDomainForgeNestedParentForTest(e, &relocs, 13, 1, 2)
	emitDomainOpenRegisterForTest(
		e,
		&relocs,
		13,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		2,
		runtimeabi.MemoryDomainBudgetRequestV2,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		168,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx
	emitDomainRestoreNestedParentForTest(e, &relocs, 13)
	switch kind {
	case "parent-handle":
		emitDomainSetSlotQwordForTest(
			e,
			1,
			linuxX64MemoryDomainParentOffset,
			runtimeabi.MemoryProcessRootDomainHandleV2,
		)
	case "parent-authority":
		emitDomainSetSlotQwordForTest(
			e,
			1,
			linuxX64MemoryDomainParentAuthorityOffset,
			uint64(linuxX64MemoryProcessAllocatorAuthorityHandle),
		)
	default:
		panic("unknown domain parent tamper kind")
	}
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleFailureForTest(e, 169, &doneJumps)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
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
	emitDomainCloseTailForTest(e, relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		138,
		doneJumps,
	)
	e.Emit(0x49, 0x8b, 0x7d, 0x20) // mov rdi, [r13+32]
	emitDomainCloseTailForTest(e, relocs)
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
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		ownerID,
		runtimeabi.MemoryDomainBudgetRequestV2)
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
	emitDomainCloseTailForTest(e, relocs)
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
	emitDomainCloseTailForTest(e, relocs)
}

// emitDomainCloseAfterExitForTest calls domain_close with the handle in
// the given register and an explicit REQUEST owner identity. The process
// root is unmapped after the exit coordinator, so unlike the close tail it
// reads nothing from the domain arena: the lifecycle gate answers first.
func emitDomainCloseAfterExitForTest(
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
	e.MovRsiRdi()
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerRequestV2))
	e.MovEcxImm32(1)
	e.MovR8dImm32(1)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
}

func emitDomainCloseImmediateForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	handle uint64,
) {
	emitDomainMovRdiImm64ForTest(e, handle)
	emitDomainCloseTailForTest(e, relocs)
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

// emitDomainRootCountsForTest checks the arena virgin cursor (issued slots)
// and the root nonprocess count. With no issued slot the arena must be
// unmapped.
func emitDomainRootCountsForTest(
	e *x64.Emitter,
	issued int,
	nonprocess int,
	failureCode uint32,
	doneJumps *[]int,
) {
	if issued == 0 {
		emitLifecycleRootQwordCheckForTest(
			e,
			linuxX64MemoryRootDomainArenaOffset,
			0,
			int(failureCode),
			doneJumps,
		)
	} else {
		emitDomainHeaderDwordCheckForTest(
			e,
			linuxX64MemoryDomainHeaderVirginCursorOffset,
			uint32(issued),
			failureCode,
			doneJumps,
		)
	}
	emitWorkerRootQwordCheckForTest(
		e,
		linuxX64MemoryRootNonprocessCountOffset,
		int32(nonprocess),
		failureCode+1,
		doneJumps,
	)
}

func emitDomainHeaderDwordCheckForTest(
	e *x64.Emitter,
	offset int,
	want uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitRootLoadRaxForTest(e, linuxX64MemoryRootDomainArenaOffset)
	e.Emit(0x81, 0xb8) // cmp dword [rax+disp32], imm32
	emitWorkerUint32ForTest(e, uint32(offset))
	emitWorkerUint32ForTest(e, want)
	okAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, okAt)
}

func emitDomainHeaderQwordCheckForTest(
	e *x64.Emitter,
	offset int,
	want uint64,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitRootLoadRaxForTest(e, linuxX64MemoryRootDomainArenaOffset)
	e.AddRaxImm32(int32(offset))
	emitDomainCompareRaxPointeeForTest(e, want, failureCode, doneJumps)
}

func emitDomainSlotQwordCheckForTest(
	e *x64.Emitter,
	ordinal int,
	offset int,
	want uint64,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitRootLoadRaxForTest(e, linuxX64MemoryRootDomainArenaOffset)
	e.AddRaxImm32(int32(
		linuxX64MemoryDomainHeaderBytes +
			ordinal*linuxX64MemoryDomainSlotBytes +
			offset,
	))
	emitDomainCompareRaxPointeeForTest(e, want, failureCode, doneJumps)
}

func emitDomainAuthorityQwordCheckForTest(
	e *x64.Emitter,
	ordinal int,
	offset int,
	want uint64,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitRootLoadRaxForTest(e, linuxX64MemoryRootAllocatorAuthorityArenaOffset)
	e.AddRaxImm32(int32(ordinal*linuxX64MemoryAllocatorAuthorityRecordBytes + offset))
	emitDomainCompareRaxPointeeForTest(e, want, failureCode, doneJumps)
}

func emitDomainSetAuthorityQwordForTest(
	e *x64.Emitter,
	ordinal int,
	offset int,
	value uint64,
) {
	emitRootLoadRaxForTest(e, linuxX64MemoryRootAllocatorAuthorityArenaOffset)
	e.AddRaxImm32(int32(ordinal*linuxX64MemoryAllocatorAuthorityRecordBytes + offset))
	e.Emit(0x48, 0xb9) // movabs rcx, value
	emitWorkerUint64ForTest(e, value)
	e.Emit(0x48, 0x89, 0x08) // mov [rax], rcx
}

func emitDomainCompareRaxPointeeForTest(
	e *x64.Emitter,
	want uint64,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x48, 0xb9) // movabs rcx, want
	emitWorkerUint64ForTest(e, want)
	e.Emit(0x48, 0x39, 0x08) // cmp qword [rax], rcx
	okAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, okAt)
}

func emitDomainFirstSlotQwordForTest(
	e *x64.Emitter,
	offset int,
	want uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitRootLoadRaxForTest(e, linuxX64MemoryRootDomainArenaOffset)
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
	emitRootLoadRaxForTest(e, linuxX64MemoryRootDomainArenaOffset)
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
	emitRootSetQwordForTest(e, offset, int32(value))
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
