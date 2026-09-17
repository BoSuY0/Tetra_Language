//go:build linux && amd64

package memrt

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"os/exec"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// teardownDumpBytes: [root, authority] frame, control page, evidence, plan.
// The root is unmapped by then and is deliberately not dumped.
const teardownDumpBytes = 16 + linuxX64MemoryLifecycleControlPageBytes +
	linuxX64MemoryLifecycleEvidenceBytes + linuxX64MemoryLifecyclePlanBytes

func TestLinuxX64PlanTeardownUnmapsRootAndReachesRootGone(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	output := teardownDumpForTest(t, full)
	rootBase := binary.LittleEndian.Uint64(output[0:])
	page := output[16:][:linuxX64MemoryLifecycleControlPageBytes]
	authority := page[:linuxX64MemoryLifecycleAuthorityBytes]
	mutable := page[linuxX64MemoryLifecycleMutableOffset:][:linuxX64MemoryLifecycleMutableBytes]
	evidence := output[16+linuxX64MemoryLifecycleControlPageBytes:]
	evidence = evidence[:linuxX64MemoryLifecycleEvidenceBytes]
	plan := output[len(output)-linuxX64MemoryLifecyclePlanBytes:]
	u32 := func(b []byte, off int) uint32 { return binary.LittleEndian.Uint32(b[off:]) }
	u64 := func(b []byte, off int) uint64 { return binary.LittleEndian.Uint64(b[off:]) }
	if rootBase == 0 || rootBase%uint64(linuxX64MemoryLifecycleEvidencePageBytes) != 0 {
		t.Fatalf("root base %#x is not page aligned", rootBase)
	}
	if got := u64(authority, linuxX64MemoryLifecycleAuthorityControlOffset); got !=
		linuxX64MemoryLifecycleControlRootGone {
		t.Fatalf("authority control = %#x, want ROOT_GONE_COORDINATOR1", got)
	}
	// The plan is immutable: header and digest still match the receipt.
	planDigest := sha256.Sum256(plan)
	entryCount := u32(plan, linuxX64MemoryPlanHeaderEntryCountOffset)
	if entryCount < linuxX64MemoryPlanMandatoryEntryCount ||
		entryCount > linuxX64MemoryLifecycleConfigurationPlanCapacity {
		t.Fatalf("plan entry count = %d", entryCount)
	}
	if !bytes.Equal(evidence[linuxX64MemoryFreezeReceiptPlanDigestOffset:][:32], planDigest[:]) ||
		u64(evidence, linuxX64MemoryFreezeReceiptPlanBaseOffset) !=
			binary.LittleEndian.Uint64(output[8:])+linuxX64MemoryLifecyclePlanOffset {
		t.Fatal("freeze receipt no longer matches the plan")
	}
	for row := 0; row < int(entryCount); row++ {
		entry := plan[linuxX64MemoryPlanHeaderBytes+row*linuxX64MemoryPlanEntryBytes:]
		base := u64(entry, linuxX64MemoryPlanEntryBaseOffset)
		if base == 0 || base%uint64(linuxX64MemoryLifecycleEvidencePageBytes) != 0 {
			t.Fatalf("row %d base %#x is not a page-aligned mapping", row, base)
		}
		if row == int(entryCount)-1 && (base != rootBase ||
			u64(entry, linuxX64MemoryPlanEntryLengthOffset) != linuxX64MemoryRootBytes ||
			u32(entry, linuxX64MemoryPlanEntryStageOffset) != linuxX64MemoryTeardownStageRoot) {
			t.Fatalf("last row is not the root mapping: %x", entry[:48])
		}
	}
	// Terminal MemoryTeardownManifestV5 (teardown_manifest_cross_invariant).
	presentStages := int(entryCount)
	emptyStages := linuxX64MemoryTeardownStageRoot + 1 - presentStages
	wantGeneration := uint64(linuxX64MemoryManifestGenerationInitial +
		emptyStages + 2*presentStages)
	if u32(mutable, linuxX64MemoryManifestABIOffset) != linuxX64MemoryManifestABIVersion ||
		u32(mutable, linuxX64MemoryManifestBytesOffset) != linuxX64MemoryManifestBytes ||
		u64(mutable, linuxX64MemoryManifestLifecycleGenOffset) != 1 ||
		u64(mutable, linuxX64MemoryManifestGenerationOffset) != wantGeneration ||
		u32(mutable, linuxX64MemoryManifestMainTIDOffset) !=
			u32(authority, linuxX64MemoryLifecycleAuthorityMainTIDOffset) ||
		u32(mutable, linuxX64MemoryManifestProfileOffset) != linuxX64MemoryLifecycleProfileStandalone ||
		u64(mutable, linuxX64MemoryManifestKernelHandleOffset) != 0 ||
		u64(mutable, linuxX64MemoryManifestRootGenOffset) != 1 ||
		!bytes.Equal(mutable[linuxX64MemoryManifestPlanDigestOffset:][:32], planDigest[:]) ||
		u64(mutable, linuxX64MemoryManifestStageBitmapOffset) !=
			linuxX64MemoryManifestStageBitmapTerminal ||
		u64(mutable, linuxX64MemoryManifestCursorOffset) != 0 ||
		u64(mutable, linuxX64MemoryManifestUnmapCountOffset) != uint64(entryCount) ||
		u32(mutable, linuxX64MemoryManifestLastErrnoOffset) != 0 ||
		u32(mutable, linuxX64MemoryManifestStageOffset) != linuxX64MemoryTeardownStageRoot ||
		u32(mutable, linuxX64MemoryManifestCursorKindOffset) != linuxX64MemoryTeardownCursorKindNone ||
		u32(mutable, linuxX64MemoryManifestEntryCountOffset) != entryCount ||
		!bytes.Equal(mutable[linuxX64MemoryManifestReservedOffset:][:8], make([]byte, 8)) {
		t.Fatalf("terminal manifest = %x (want generation %d)", mutable[:160], wantGeneration)
	}
	manifestDigest := sha256.Sum256(mutable[:linuxX64MemoryManifestBytes])
	if !bytes.Equal(mutable[linuxX64MemoryManifestDigestMutableOffset:][:32], manifestDigest[:]) ||
		!bytes.Equal(authority[linuxX64MemoryLifecycleAuthorityManifestDigestOffset:][:32],
			manifestDigest[:]) {
		t.Fatal("manifest digest chain is broken after the root unmap")
	}
	// No retry was consumed; the freeze deadline window is untouched.
	if u32(authority, linuxX64MemoryLifecycleAuthorityPreRetryCountOffset) != 0 ||
		u32(authority, linuxX64MemoryLifecycleAuthorityPostRetryCountOffset) != 0 ||
		u32(authority, linuxX64MemoryLifecycleAuthorityPreRetryMaxOffset) !=
			linuxX64MemoryLifecycleRetryMax ||
		u64(authority, linuxX64MemoryLifecycleAuthorityPreDeadlineOffset) !=
			u64(authority, linuxX64MemoryLifecycleAuthorityLastClockOffset)+
				linuxX64MemoryLifecycleDeadlineNanoseconds ||
		u32(authority, linuxX64MemoryLifecycleAuthorityLastStatusOffset) != 0 {
		t.Fatalf("retry/deadline fields = %x", authority[200:244])
	}
	// The coordinator's external progress is untouched by the memrt half.
	if u32(authority, linuxX64MemoryLifecycleAuthorityExternalStateOffset) !=
		linuxX64MemoryExternalStateFrozen ||
		u64(authority, linuxX64MemoryLifecycleAuthorityEvidenceSequenceOffset) !=
			linuxX64MemoryEvidenceSequenceFrozen {
		t.Fatalf("external progress changed: %x", authority[176:200])
	}
}

func TestLinuxX64PlanTeardownWithoutFreezeIsFatal(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleAuthorityProbeForTest(addLifecycleRootProbeForTest(full)),
		teardownWithoutFreezeObjectForTest(),
		"lifecycle-teardown-fatal",
	)
	output, runErr := exec.Command(path).CombinedOutput()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
		t.Fatalf("fatal run = %v, output=%q", runErr, output)
	}
	if string(output) != runtimeabi.MemoryRuntimeV2LifecycleTeardownFatalMessage {
		t.Fatalf("fatal output = %q", output)
	}
}

func teardownDumpForTest(t *testing.T, full *tobj.Object) []byte {
	t.Helper()
	const name = "lifecycle-teardown-dump"
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleAuthorityProbeForTest(addLifecycleRootProbeForTest(full)),
		teardownDumpObjectForTest(),
		name,
	)
	output, runErr := exec.Command(path).Output()
	if runErr != nil {
		t.Fatalf("%s run = %v (exit code is the native failure code)", name, runErr)
	}
	if len(output) != teardownDumpBytes {
		t.Fatalf("dump = %d bytes, want %d", len(output), teardownDumpBytes)
	}
	return output
}

// teardownDumpObjectForTest inits, trims, freezes, runs the coordinator,
// shuts down through the plan, proves the root pages are gone (madvise on
// the root extent answers ENOMEM), checks every provider entry answers
// SHUT_DOWN and dumps the control page, the evidence and the plan.
func teardownDumpObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 8)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, lifecycleAuthorityProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc5) // mov r13, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 210, &doneJumps)
	emitLifecycleTrimCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 211, &doneJumps)
	emitFreezeCoordinatorCASForTest(e, 212, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, linuxX64MemoryFreezeTeardownPlanSymbol)
	emitWorkerPackedStatusCheckForTest(e, 0, 213, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, linuxX64MemoryFreezeCoordinatorSymbol)
	emitWorkerPackedStatusCheckForTest(e, 0, 214, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 215, &doneJumps)
	emitLifecycleR13QwordCheckForTest(
		e, linuxX64MemoryLifecycleAuthorityControlOffset,
		linuxX64MemoryLifecycleControlRootGone, 216, &doneJumps,
	)
	// madvise(root, 16384, MADV_NORMAL) == -ENOMEM: the extent is unmapped.
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.MovEsiImm32(linuxX64MemoryRootBytes)
	e.Emit(0x31, 0xd2) // xor edx, edx
	e.MovEaxImm32(linuxSysMadvise)
	e.Syscall()
	e.Emit(0x48, 0x83, 0xf8, 0xf4) // cmp rax, -ENOMEM
	emitWorkerCurrentFlagsCheckForTest(e, 217, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusShutDown, 218, &doneJumps)
	emitLifecycleTrimCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusShutDown, 219, &doneJumps)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusShutDown, 220, &doneJumps)
	e.Emit(0x4c, 0x89, 0x24, 0x24)       // mov [rsp], r12
	e.Emit(0x4c, 0x89, 0x6c, 0x24, 0x08) // mov [rsp+8], r13
	emitFreezeDumpRegionForTest(e, func() {
		e.Emit(0x48, 0x89, 0xe3) // mov rbx, rsp
	}, 16, 221, &doneJumps)
	emitFreezeDumpRegionForTest(e, func() {
		e.Emit(0x4c, 0x89, 0xeb) // mov rbx, r13
	}, linuxX64MemoryLifecycleControlPageBytes, 222, &doneJumps)
	emitFreezeDumpRegionForTest(e, func() {
		e.Emit(0x49, 0x8d, 0x9d) // lea rbx, [r13+evidence]
		emitRootDisp32ForTest(e, linuxX64MemoryLifecycleEvidenceOffset)
	}, linuxX64MemoryLifecycleEvidenceBytes, 223, &doneJumps)
	emitFreezeDumpRegionForTest(e, func() {
		e.Emit(0x49, 0x8d, 0x9d) // lea rbx, [r13+plan]
		emitRootDisp32ForTest(e, linuxX64MemoryLifecyclePlanOffset)
	}, linuxX64MemoryLifecyclePlanBytes, 224, &doneJumps)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

// teardownWithoutFreezeObjectForTest forges FROZEN_COORDINATOR1 on the
// authority without the freeze transaction: the plan-driven shutdown claims
// TEARDOWN_MEMRT1, fails authentication and dies with MEMRT2013.
func teardownWithoutFreezeObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 4)
	doneJumps := make([]int, 0, 4)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, lifecycleAuthorityProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc5) // mov r13, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 230, &doneJumps)
	emitLifecycleTrimCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 231, &doneJumps)
	e.Emit(0x48, 0xb8) // movabs rax, active
	emitWorkerUint64ForTest(e, linuxX64MemoryLifecycleControlActive)
	e.Emit(0x48, 0xb9) // movabs rcx, frozen
	emitWorkerUint64ForTest(e, linuxX64MemoryLifecycleControlFrozen)
	e.Emit(0xf0, 0x49, 0x0f, 0xb1, 0x4d, 0x00) // lock cmpxchg [r13], rcx
	emitWorkerCurrentFlagsCheckForTest(e, 232, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleFailureForTest(e, 233, &doneJumps)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

// TestLinuxX64DirectShutdownFromActiveIsFatal proves the successor refuses a
// raw __tetra_memory_shutdown_v2 from ACTIVE_NONE1: only the exit coordinator
// may reach FROZEN_COORDINATOR1, so a direct shutdown without the frozen
// proof is fatal70 (MEMRT2013) instead of tearing the process down.
func TestLinuxX64DirectShutdownFromActiveIsFatal(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleAuthorityProbeForTest(addLifecycleRootProbeForTest(full)),
		directShutdownFromActiveObjectForTest(),
		"lifecycle-direct-shutdown-active",
	)
	output, runErr := exec.Command(path).CombinedOutput()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
		t.Fatalf("fatal run = %v, output=%q", runErr, output)
	}
	if string(output) != runtimeabi.MemoryRuntimeV2LifecycleTeardownFatalMessage {
		t.Fatalf("fatal output = %q", output)
	}
}

// directShutdownFromActiveObjectForTest inits to ACTIVE_NONE1 and calls the
// raw shutdown symbol with no freeze and no forged control. The gate finds
// ACTIVE (neither UNCLAIMED, FROZEN nor terminal) and dies.
func directShutdownFromActiveObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 4)
	doneJumps := make([]int, 0, 4)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, lifecycleAuthorityProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc5) // mov r13, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 240, &doneJumps)
	emitLifecycleR13QwordCheckForTest(
		e, linuxX64MemoryLifecycleAuthorityControlOffset,
		linuxX64MemoryLifecycleControlActive, 241, &doneJumps,
	)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleFailureForTest(e, 242, &doneJumps)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}
