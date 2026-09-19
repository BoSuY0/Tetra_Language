//go:build linux && amd64

package memrt

import (
	"os/exec"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64DirectDropCandidateReclaimsExecutableExtent(t *testing.T) {
	candidate, err := buildLinuxX64DirectDropCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DirectDropCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		directDropLifecycleObjectForTest(),
		"direct-drop-reclaim",
	)
}

func TestLinuxX64DirectDropCandidateEmitsExactFatalDiagnostics(t *testing.T) {
	candidate, err := buildLinuxX64DirectDropCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DirectDropCandidateObject: %v", err)
	}
	for _, diagnostic := range runtimeabi.MemoryRuntimeV2FatalDiagnostics() {
		diagnostic := diagnostic
		t.Run(diagnostic.Code, func(t *testing.T) {
			mainObject := directDropFatalObjectForTest(diagnostic.Code)
			path := linkLifecycleConcurrentBinaryForTest(
				t,
				addLifecycleRootProbeForTest(candidate),
				mainObject,
				"direct-drop-fatal-"+diagnostic.Code,
			)
			output, runErr := exec.Command(path).CombinedOutput()
			exitErr, ok := runErr.(*exec.ExitError)
			if !ok || exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
				t.Fatalf("fatal run = %v, output=%q", runErr, output)
			}
			want, _ := runtimeabi.MemoryRuntimeV2FatalMessage(diagnostic.Code)
			if string(output) != want {
				t.Fatalf("fatal output = %q, want %q", output, want)
			}
		})
	}
}

func TestLinuxX64DirectDropCandidateRejectsCorruptPageMapNode(t *testing.T) {
	candidate, err := buildLinuxX64DirectDropCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DirectDropCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		directDropNodeCorruptionObjectForTest(),
		"direct-drop-node-corruption",
	)
	output, runErr := exec.Command(path).CombinedOutput()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
		t.Fatalf("node corruption run = %v, output=%q", runErr, output)
	}
	want, _ := runtimeabi.MemoryRuntimeV2FatalMessage("MEMRT2008")
	if string(output) != want {
		t.Fatalf("node corruption output = %q, want %q", output, want)
	}
}

func TestLinuxX64DirectDropCandidateRejectsCorruptExtentShape(t *testing.T) {
	candidate, err := buildLinuxX64DirectDropCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DirectDropCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		directDropShapeCorruptionObjectForTest(),
		"direct-drop-shape-corruption",
	)
	output, runErr := exec.Command(path).CombinedOutput()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
		t.Fatalf("shape corruption run = %v, output=%q", runErr, output)
	}
	want, _ := runtimeabi.MemoryRuntimeV2FatalMessage("MEMRT2008")
	if string(output) != want {
		t.Fatalf("shape corruption output = %q, want %q", output, want)
	}
}

func TestLinuxX64DirectDropCandidateChurnsWithoutLiveRetention(t *testing.T) {
	candidate, err := buildLinuxX64DirectDropCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DirectDropCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		directDropChurnObjectForTest(1000),
		"direct-drop-churn",
	)
}

func TestLinuxX64DirectDropCandidateRetriesMunmapFailure(t *testing.T) {
	candidate, err := buildLinuxX64DirectDropCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DirectDropCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		directDropMunmapRetryObjectForTest(),
		"direct-drop-munmap-retry",
	)
}

func TestLinuxX64DirectDropCandidateBeginsExactlyOnceConcurrently(t *testing.T) {
	candidate, err := buildLinuxX64DirectDropCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DirectDropCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		directDropConcurrentBeginObjectForTest(),
		"direct-drop-concurrent-begin",
	)
	for round := 0; round < 100; round++ {
		runLifecycleConcurrentRoundForTest(t, path, round)
	}
}

func directDropLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 12)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	e.Emit(0x45, 0x31, 0xed) // xor r13d, r13d
	e.Emit(0x45, 0x31, 0xf6) // xor r14d, r14d
	// The hidden lifecycle gate precedes every input check: before init even
	// the empty pair answers NOT_INITIALIZED.
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusNotInitialized, 20, &doneJumps,
	)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusNotInitialized, 21, &doneJumps,
	)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		1,
		&doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 601, 0x3344, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		2,
		&doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx
	// ACTIVE: the empty pair is a no-op for both drop phases.
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 22, &doneJumps)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 23, &doneJumps)
	emitDirectAllocationRecordSentinelForTest(e)
	emitDirectAllocateForTest(e, &relocs, 32769, 16)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		3,
		&doneJumps,
	)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)       // mov r13, [rsp]
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08) // mov r14, [rsp+8]
	emitDirectDropCallForTest(
		e,
		&relocs,
		runtimeabi.MemoryRuntimeDropBeginV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		4,
		&doneJumps,
	)
	emitDirectMetadataStateCheckForTest(
		e,
		linuxX64MemoryDirectStateDropping,
		5,
		&doneJumps,
	)
	emitDirectDropCallForTest(
		e,
		&relocs,
		runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		6,
		&doneJumps,
	)
	emitDirectMetadataStateCheckForTest(
		e,
		linuxX64MemoryDirectStateFree,
		7,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootLiveCountOffset,
		0,
		8,
		&doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 9, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func directDropFatalObjectForTest(code string) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 12)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitInitCallForTest(e, &relocs)
	emitWorkerChildStatusOrExitForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		90,
	)
	emitDomainBindRequestOwnerForTest(e, &relocs)
	if code == "MEMRT2003" {
		// The hidden lifecycle gate runs first, so a malformed pair is only
		// fatal once the runtime is ACTIVE.
		emitDirectMovR13Imm64ForTest(e, 1)
		emitDirectMovR14Imm64ForTest(e, 0)
		emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
		emitWorkerChildExitForTest(e, 99)
		return memoryRuntimeMainObjectForTest(e.Buf, relocs)
	}
	if code == "MEMRT2001" {
		emitDirectMovR13Imm64ForTest(e, 0x1000)
		emitDirectMovR14Imm64ForTest(e, 0x0000000100000001)
		emitDirectDropCallForTest(
			e,
			&relocs,
			runtimeabi.MemoryRuntimeDropBeginV2Symbol,
		)
		emitWorkerChildExitForTest(e, 99)
		return memoryRuntimeMainObjectForTest(e.Buf, relocs)
	}
	emitWorkerAttachForTest(e, &relocs, 701, 0x4455, 0, 1)
	emitWorkerChildStatusOrExitForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		91,
	)
	emitDirectAllocationRecordSentinelForTest(e)
	emitDirectAllocateForTest(e, &relocs, 32769, 16)
	emitWorkerChildStatusOrExitForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		92,
	)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	switch code {
	case "MEMRT2002":
		e.Emit(0x49, 0x83, 0xc5, 0x01) // add r13, 1
	case "MEMRT2004":
		e.Emit(0x48, 0xb8)
		emitWorkerUint64ForTest(e, 1<<32)
		e.Emit(0x49, 0x01, 0xc6) // add r14, rax
	case "MEMRT2005":
		e.Emit(0x49, 0x83, 0xc6, 0x01) // add r14, 1
	case "MEMRT2006":
		emitDirectDropCallForTest(
			e,
			&relocs,
			runtimeabi.MemoryRuntimeDropBeginV2Symbol,
		)
		emitWorkerChildStatusOrExitForTest(
			e,
			runtimeabi.MemoryRuntimeV2StatusOK,
			93,
		)
		emitDirectDropCallForTest(
			e,
			&relocs,
			runtimeabi.MemoryRuntimeDropFinishV2Symbol,
		)
		emitWorkerChildStatusOrExitForTest(
			e,
			runtimeabi.MemoryRuntimeV2StatusOK,
			94,
		)
	case "MEMRT2008":
		emitDirectCorruptPageMapLeafForTest(e)
	}
	switch code {
	case "MEMRT2007":
		// A live foreign pair: the first child domain and its issued authority.
		emitDomainOpenImmediateForTest(
			e, &relocs, runtimeabi.MemoryProcessRootDomainHandleV2,
			runtimeabi.MemoryDomainRequestV2, runtimeabi.MemoryDomainOwnerRequestV2,
			17, runtimeabi.MemoryDomainBudgetRequestV2)
		emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 95)
		emitDirectDropCallDomainForTest(
			e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol,
			directDropFirstChildDomainForTest, directDropFirstChildDomainForTest,
		)
	case "MEMRT2015":
		// The process domain with an authority whose arena slot is EMPTY.
		emitDirectDropCallDomainForTest(
			e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol,
			runtimeabi.MemoryProcessRootDomainHandleV2, 0x0000000100000002,
		)
	default:
		emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	}
	emitWorkerChildExitForTest(e, 99)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func directDropNodeCorruptionObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 8)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitWorkerChildStatusOrExitForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		95,
	)
	emitWorkerAttachForTest(e, &relocs, 702, 0x4466, 0, 1)
	emitWorkerChildStatusOrExitForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		96,
	)
	emitDirectAllocateForTest(e, &relocs, 32769, 16)
	emitWorkerChildStatusOrExitForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		97,
	)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectCorruptPageMapNodeForTest(e)
	emitDirectDropCallForTest(
		e,
		&relocs,
		runtimeabi.MemoryRuntimeDropBeginV2Symbol,
	)
	emitWorkerChildExitForTest(e, 99)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func directDropShapeCorruptionObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 8)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitWorkerChildStatusOrExitForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		98,
	)
	emitWorkerAttachForTest(e, &relocs, 703, 0x4477, 0, 1)
	emitWorkerChildStatusOrExitForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		99,
	)
	emitDirectAllocateForTest(e, &relocs, 32769, 16)
	emitWorkerChildStatusOrExitForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		100,
	)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectSetMetadataQwordForTest(
		e,
		linuxX64MemoryDirectUsableBytesOffset,
		0,
	)
	emitDirectDropCallForTest(
		e,
		&relocs,
		runtimeabi.MemoryRuntimeDropBeginV2Symbol,
	)
	emitWorkerChildExitForTest(e, 99)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func directDropChurnObjectForTest(rounds uint32) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, int(rounds)*3+8)
	doneJumps := make([]int, 0, 16)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		100,
		&doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 801, 0x5566, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		101,
		&doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3)
	e.Emit(0x45, 0x31, 0xff) // xor r15d, r15d
	loopAt := len(e.Buf)
	emitDirectAllocateForTest(e, &relocs, 32769, 16)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		102,
		&doneJumps,
	)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectDropCallForTest(
		e,
		&relocs,
		runtimeabi.MemoryRuntimeDropBeginV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		103,
		&doneJumps,
	)
	emitDirectDropCallForTest(
		e,
		&relocs,
		runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		104,
		&doneJumps,
	)
	e.Emit(0x49, 0x83, 0xc7, 0x01)
	e.Emit(0x49, 0x81, 0xff)
	emitWorkerUint32ForTest(e, rounds)
	loopJumpAt := e.JnzRel32()
	patchMemoryRuntimeJump(e, loopJumpAt, loopAt)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootLiveCountOffset,
		0,
		105,
		&doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 106, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func directDropMunmapRetryObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 16)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		110,
		&doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 901, 0x6677, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		111,
		&doneJumps,
	)
	e.Emit(0x48, 0x89, 0x54, 0x24, 0x28) // save main TLS
	emitDirectAllocateForTest(e, &relocs, 32769, 16)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		112,
		&doneJumps,
	)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectDropCallForTest(
		e,
		&relocs,
		runtimeabi.MemoryRuntimeDropBeginV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		113,
		&doneJumps,
	)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 114, &doneJumps)
	e.Emit(0x48, 0x89, 0xc3) // mov rbx, rax
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 115, &doneJumps)
	e.MovR15Rax()
	childAt := emitWorkerRaceCloneForTest(e, 15, 116, &doneJumps)
	emitLifecycleWaitChildForTest(e, 117, &doneJumps)
	const packedEIO = uint64(5)<<32 |
		uint64(runtimeabi.MemoryRuntimeV2StatusOSError)
	e.Emit(0x48, 0x8b, 0x03) // mov rax, [rbx]
	emitWorkerPackedStatusCheckForTest(e, packedEIO, 118, &doneJumps)
	emitDirectMetadataStateCheckForTest(
		e,
		linuxX64MemoryDirectStateDropping,
		119,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootLiveCountOffset,
		1,
		120,
		&doneJumps,
	)
	emitDirectDropCallForTest(
		e,
		&relocs,
		runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		121,
		&doneJumps,
	)
	e.Emit(0x48, 0x8b, 0x7c, 0x24, 0x28)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		122,
		&doneJumps,
	)
	emitLifecycleExitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		123,
		&doneJumps,
	)
	e.XorEaxEax()
	parentDoneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, parentDoneAt)
	}
	e.Emit(0x41, 0x89, 0xc4) // mov r12d, eax
	emitWorkerMunmapIfMappedForTest(e, 15, lifecycleChildStackBytes)
	e.Emit(0x48, 0x85, 0xdb) // test rbx, rbx
	noSharedAt := e.JzRel32()
	e.Emit(0x48, 0x89, 0xdf)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, lifecycleSharedBytes)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	patchRuntimeJumpForTest(e, noSharedAt)
	e.MovEaxR12d()
	e.AddRspImm32(32)
	emitWorkerTestRestoreAndReturn(e)

	childTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, childAt, childTarget)
	emitDirectInstallSyscallErrnoFilterForTest(e, linuxSysMunmap, 5, 124)
	emitDirectDropCallForTest(
		e,
		&relocs,
		runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	)
	e.Emit(0x48, 0x89, 0x03) // mov [rbx], rax
	emitWorkerChildExitForTest(e, 0)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func directDropConcurrentBeginObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 16)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		130,
		&doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 1001, 0x7788, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		131,
		&doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx
	emitDirectAllocateForTest(e, &relocs, 32769, 16)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		132,
		&doneJumps,
	)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 133, &doneJumps)
	e.MovR13Rax()
	e.Emit(0x48, 0x8b, 0x04, 0x24)
	e.Emit(0x49, 0x89, 0x45, 0x00)
	e.Emit(0x48, 0x8b, 0x44, 0x24, 0x08)
	e.Emit(0x49, 0x89, 0x45, 0x08)
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 134, &doneJumps)
	e.Emit(0x49, 0x89, 0xc6)
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 135, &doneJumps)
	e.MovR15Rax()
	firstChildAt := emitWorkerRaceCloneForTest(e, 14, 136, &doneJumps)
	secondChildAt := emitWorkerRaceCloneForTest(e, 15, 137, &doneJumps)
	e.Emit(0x41, 0xc7, 0x45, 0x10, 1, 0, 0, 0)
	e.Emit(0x48, 0xc7, 0x44, 0x24, 0x08, 0, 0, 0, 0)
	emitDirectWaitAndAccumulateExitForTest(e, 138, &doneJumps)
	emitDirectWaitAndAccumulateExitForTest(e, 139, &doneJumps)
	e.Emit(0x48, 0x83, 0x7c, 0x24, 0x08, 70)
	outcomesAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 140, &doneJumps)
	patchRuntimeJumpForTest(e, outcomesAt)
	e.XorEaxEax()
	parentDoneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, parentDoneAt)
	}
	e.Emit(0x89, 0xc3)
	emitWorkerMunmapIfMappedForTest(e, 14, lifecycleChildStackBytes)
	emitWorkerMunmapIfMappedForTest(e, 15, lifecycleChildStackBytes)
	emitWorkerMunmapIfMappedForTest(e, 13, lifecycleSharedBytes)
	e.Emit(0x89, 0xd8)
	e.AddRspImm32(32)
	emitWorkerTestRestoreAndReturn(e)

	firstChildTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, firstChildAt, firstChildTarget)
	emitDirectConcurrentBeginChildForTest(e, &relocs)
	secondChildTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, secondChildAt, secondChildTarget)
	emitDirectConcurrentBeginChildForTest(e, &relocs)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitDirectConcurrentBeginChildForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
) {
	waitAt := len(e.Buf)
	e.Emit(0x41, 0x83, 0x7d, 0x10, 0x00)
	startedAt := e.JnzRel32()
	e.Emit(0xf3, 0x90)
	waitJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, waitJumpAt, waitAt)
	patchRuntimeJumpForTest(e, startedAt)
	e.Emit(0x49, 0x8b, 0x7d, 0x00)
	e.Emit(0x49, 0x8b, 0x75, 0x08)
	emitWorkerMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0xb9) // movabs rcx, process allocator authority
	emitWorkerUint64ForTest(e, linuxX64MemoryProcessAllocatorAuthorityHandle)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	e.TestRaxRax()
	okAt := e.JzRel32()
	emitWorkerChildExitForTest(e, 98)
	patchRuntimeJumpForTest(e, okAt)
	emitWorkerChildExitForTest(e, 0)
}

func emitDirectWaitAndAccumulateExitForTest(
	e *x64.Emitter,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitLifecycleWait4ForTest(e)
	e.TestRaxRax()
	waitAt := e.JgRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, waitAt)
	e.MovEaxFromRspDisp(0)
	e.Emit(0xc1, 0xe8, 0x08)
	e.Emit(0x25, 0xff, 0, 0, 0)
	e.TestEaxEax()
	zeroAt := e.JzRel32()
	e.CmpEaxImm32(70)
	seventyAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, zeroAt)
	addAt := e.JmpRel32()
	patchRuntimeJumpForTest(e, seventyAt)
	patchMemoryRuntimeJump(e, addAt, len(e.Buf))
	e.Emit(0x48, 0x01, 0x44, 0x24, 0x08)
}

// directDropFirstChildDomainForTest is the first child domain handle; its
// issued allocator authority carries the same generation and ordinal.
const directDropFirstChildDomainForTest = 0x0000000200000001

func emitDirectDropCallForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	symbol string,
) {
	emitDirectDropCallDomainForTest(
		e, relocs, symbol,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		linuxX64MemoryProcessAllocatorAuthorityHandle,
	)
}

// emitDirectDropCallDomainForTest drops (r13, r14) with an explicit expected
// (domain, authority) pair.
func emitDirectDropCallDomainForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	symbol string,
	domain uint64,
	authority uint64,
) {
	e.Emit(0x4c, 0x89, 0xef) // mov rdi, r13
	e.Emit(0x4c, 0x89, 0xf6) // mov rsi, r14
	emitWorkerMovRdxImm64(e, domain)
	e.Emit(0x48, 0xb9) // movabs rcx, expected allocator authority
	emitWorkerUint64ForTest(e, authority)
	emitRuntimeCallForTest(e, relocs, symbol)
}

func emitDirectMovR13Imm64ForTest(e *x64.Emitter, value uint64) {
	e.Emit(0x49, 0xbd)
	emitWorkerUint64ForTest(e, value)
}

func emitDirectMovR14Imm64ForTest(e *x64.Emitter, value uint64) {
	e.Emit(0x49, 0xbe)
	emitWorkerUint64ForTest(e, value)
}

func emitDirectCorruptPageMapLeafForTest(e *x64.Emitter) {
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootPageMapArenaOffset))
	e.Emit(0x4c, 0x89, 0xe9)
	e.Emit(0x48, 0xc1, 0xe9, 36)
	e.Emit(0x48, 0x81, 0xe1, 0xff, 0x0f, 0, 0)
	e.Emit(0x48, 0x8b, 0x14, 0xc8)
	e.Emit(0x4c, 0x89, 0xe9)
	e.Emit(0x48, 0xc1, 0xe9, 24)
	e.Emit(0x48, 0x81, 0xe1, 0xff, 0x0f, 0, 0)
	e.Emit(0x48, 0x8b, 0x04, 0xca)
	e.Emit(0x4c, 0x89, 0xe9)
	e.Emit(0x48, 0xc1, 0xe9, 12)
	e.Emit(0x48, 0x81, 0xe1, 0xff, 0x0f, 0, 0)
	e.Emit(0x48, 0x8d, 0x04, 0xc8)
	e.Emit(0x48, 0xc7, 0x00, 1, 0, 0, 0)
}

func emitDirectCorruptPageMapNodeForTest(e *x64.Emitter) {
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootPageMapArenaOffset))
	e.Emit(0x4c, 0x89, 0xe9)
	e.Emit(0x48, 0xc1, 0xe9, 36)
	e.Emit(0x48, 0x81, 0xe1, 0xff, 0x0f, 0, 0)
	e.Emit(0x48, 0x8d, 0x04, 0xc8)
	e.Emit(0x48, 0xc7, 0x00, 1, 0, 0, 0)
}

func emitDirectSetMetadataQwordForTest(
	e *x64.Emitter,
	offset int32,
	value uint32,
) {
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDirectMetadataOffset))
	e.MovRdiRax()
	e.MovEaxImm32(value)
	e.MovMem64RdiDispRax(offset)
}

func emitDirectMetadataStateCheckForTest(
	e *x64.Emitter,
	state uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDirectMetadataOffset))
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(0)
	e.CmpEaxImm32(int32(state))
	matchedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, matchedAt)
}
