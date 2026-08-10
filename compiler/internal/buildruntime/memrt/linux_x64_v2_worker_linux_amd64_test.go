//go:build linux && amd64

package memrt

import (
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	linuxArchPrctlSyscallForTest = 158
	linuxSetrlimitSyscallForTest = 160
	linuxArchGetFSForTest        = 0x1003
	linuxRLimitASForTest         = 9
	linuxCloneSetTLSForTest      = 0x00080000
)

func TestLinuxX64WorkerCandidateExecutesMainTLSLifecycle(t *testing.T) {
	candidate := workerNativeCandidateForTest(t)
	mainObject := workerMainTLSLifecycleObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "main-tls")
}

func TestLinuxX64WorkerCandidateExecutesPreparedCloneTLSLifecycle(t *testing.T) {
	candidate := workerNativeCandidateForTest(t)
	mainObject := workerPreparedCloneObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "prepared-clone")
}

func TestLinuxX64WorkerCandidatePreservesForeignMainFS(t *testing.T) {
	candidate := workerNativeCandidateForTest(t)
	mainObject := workerForeignFSLifecycleObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "foreign-main-fs")
}

func TestLinuxX64WorkerCandidateReturnsPackedMmapOSErrorWithoutPartialAttach(
	t *testing.T,
) {
	candidate := workerNativeCandidateForTest(t)
	mainObject := workerMmapFailureObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "mmap-failure")
}

func TestLinuxX64WorkerCandidateKeepsRuntimeActiveOnShutdownUnmapError(
	t *testing.T,
) {
	candidate := workerNativeCandidateForTest(t)
	mainObject := workerShutdownUnmapFailureObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "shutdown-unmap-failure")
}

func TestLinuxX64WorkerCandidateRetiresAllBoundedTLSHandles(t *testing.T) {
	candidate := workerNativeCandidateForTest(t)
	mainObject := workerHandleRetirementObjectForTest()
	runWorkerNativeMainForTest(t, candidate, mainObject, "handle-retirement")
}

func TestLinuxX64WorkerCandidateSerializesAttachAgainstShutdown(t *testing.T) {
	candidate := workerNativeCandidateForTest(t)
	mainObject := workerAttachShutdownRaceObjectForTest()
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		candidate,
		mainObject,
		"attach-shutdown-race",
	)
	for round := 0; round < 100; round++ {
		runLifecycleConcurrentRoundForTest(t, path, round)
	}
}

func TestLinuxX64WorkerCandidateSerializesConcurrentPreparedWorkers(t *testing.T) {
	candidate := workerNativeCandidateForTest(t)
	mainObject := workerConcurrentPrepareObjectForTest()
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		candidate,
		mainObject,
		"concurrent-worker-prepare",
	)
	for round := 0; round < 100; round++ {
		runLifecycleConcurrentRoundForTest(t, path, round)
	}
}

func workerNativeCandidateForTest(t *testing.T) *tobj.Object {
	t.Helper()
	candidate, err := buildLinuxX64WorkerCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64WorkerCandidateObject: %v", err)
	}
	return addLifecycleRootProbeForTest(candidate)
}

func runWorkerNativeMainForTest(
	t *testing.T,
	candidate *tobj.Object,
	mainObject *tobj.Object,
	name string,
) {
	t.Helper()
	path := linkLifecycleConcurrentBinaryForTest(t, candidate, mainObject, name)
	runLifecycleConcurrentRoundForTest(t, path, 0)
}

func workerMainTLSLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 16)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitWorkerArchGetFSForTest(e, 101, &doneJumps)
	e.TestRaxRax()
	initialFSZero := e.JzRel32()
	emitLifecycleFailureForTest(e, 102, &doneJumps)
	patchRuntimeJumpForTest(e, initialFSZero)

	emitWorkerAttachForTest(e, &relocs, 101, 0x12345678, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusNotInitialized,
		103,
		&doneJumps,
	)
	emitWorkerZeroSecondResultForTest(e, 104, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		105,
		&doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 101, 0x12345678, 0, 1<<32|1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
		80,
		&doneJumps,
	)
	emitWorkerZeroSecondResultForTest(e, 81, &doneJumps)
	emitWorkerArchGetFSForTest(e, 82, &doneJumps)
	e.TestRaxRax()
	highAttachPreservedFSAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 83, &doneJumps)
	patchRuntimeJumpForTest(e, highAttachPreservedFSAt)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerCountOffset,
		0,
		84,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerGenerationOffset,
		0,
		85,
		&doneJumps,
	)
	emitWorkerDetachImmediateForTest(e, &relocs, 1, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		106,
		&doneJumps,
	)
	emitWorkerDetachImmediateForTest(e, &relocs, ^uint64(0), 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		107,
		&doneJumps,
	)

	emitWorkerAttachForTest(e, &relocs, 101, 0x12345678, -1, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
		108,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerGenerationOffset,
		0,
		109,
		&doneJumps,
	)

	emitWorkerAttachForTest(e, &relocs, 101, 0x12345678, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		110,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
	emitWorkerTLSLayoutCheckForTest(e, 101, 0x12345678, 111, &doneJumps)
	emitWorkerDetachForTest(e, &relocs, 13, 0, 1<<32|1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
		86,
		&doneJumps,
	)
	emitWorkerFSSelfCheckForTest(e, 90, &doneJumps)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerCountOffset,
		1,
		97,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerGenerationOffset,
		1,
		98,
		&doneJumps,
	)
	emitWorkerSetControlForTest(
		e,
		2,
		linuxX64MemoryWorkerStateActive,
	)
	emitWorkerAttachForTest(e, &relocs, 101, 0x12345678, 13, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		87,
		&doneJumps,
	)
	emitWorkerZeroSecondResultForTest(e, 88, &doneJumps)
	emitWorkerFSSelfCheckForTest(e, 89, &doneJumps)
	emitWorkerDetachForTest(e, &relocs, 13, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		91,
		&doneJumps,
	)
	emitWorkerFSSelfCheckForTest(e, 92, &doneJumps)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerCountOffset,
		1,
		93,
		&doneJumps,
	)
	emitWorkerSetControlForTest(
		e,
		1,
		linuxX64MemoryWorkerStateActive,
	)
	emitWorkerSetPreviousFSForTest(e, ^uint64(0))
	emitWorkerDetachForTest(e, &relocs, 13, 0, 1)
	const packedEPERM = uint64(1)<<32 |
		uint64(runtimeabi.MemoryRuntimeV2StatusOSError)
	emitWorkerPackedStatusCheckForTest(e, packedEPERM, 94, &doneJumps)
	emitWorkerFSSelfCheckForTest(e, 95, &doneJumps)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerCountOffset,
		1,
		96,
		&doneJumps,
	)
	emitWorkerSetPreviousFSForTest(e, 0)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerCountOffset,
		1,
		115,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerGenerationOffset,
		1,
		116,
		&doneJumps,
	)

	emitWorkerAttachForTest(e, &relocs, 101, 0x12345678, 13, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusWorkerAlreadyAttached,
		117,
		&doneJumps,
	)
	emitWorkerZeroSecondResultForTest(e, 118, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusBusy,
		119,
		&doneJumps,
	)

	emitWorkerDetachForTest(e, &relocs, 13, 8, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		120,
		&doneJumps,
	)
	emitWorkerFSSelfCheckForTest(e, 121, &doneJumps)
	emitWorkerDetachForTest(e, &relocs, 13, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		122,
		&doneJumps,
	)
	emitWorkerArchGetFSForTest(e, 123, &doneJumps)
	e.TestRaxRax()
	restoredFS := e.JzRel32()
	emitLifecycleFailureForTest(e, 124, &doneJumps)
	patchRuntimeJumpForTest(e, restoredFS)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerCountOffset,
		0,
		125,
		&doneJumps,
	)

	emitWorkerDetachForTest(e, &relocs, 13, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		126,
		&doneJumps,
	)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		127,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerArenaOffset,
		0,
		128,
		&doneJumps,
	)
	emitWorkerDetachForTest(e, &relocs, 13, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusShutDown,
		129,
		&doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 102, 0, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusShutDown,
		130,
		&doneJumps,
	)
	emitWorkerZeroSecondResultForTest(e, 131, &doneJumps)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func workerPreparedCloneObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 16)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		141,
		&doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 202, 0xabcdef, 0, 2)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		142,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerCountOffset,
		1,
		143,
		&doneJumps,
	)
	emitWorkerArchGetFSForTest(e, 144, &doneJumps)
	e.TestRaxRax()
	parentFSZero := e.JzRel32()
	emitLifecycleFailureForTest(e, 145, &doneJumps)
	patchRuntimeJumpForTest(e, parentFSZero)
	emitWorkerSetControlForTest(
		e,
		2,
		linuxX64MemoryWorkerStatePrepared,
	)
	emitWorkerAttachForTest(e, &relocs, 202, 0xabcdef, 13, 3)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		137,
		&doneJumps,
	)
	emitWorkerZeroSecondResultForTest(e, 138, &doneJumps)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerCountOffset,
		1,
		139,
		&doneJumps,
	)
	emitWorkerSetControlForTest(
		e,
		1,
		linuxX64MemoryWorkerStatePrepared,
	)
	emitWorkerAttachForTest(e, &relocs, 202, 0xabcdef, 13, 3)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached,
		132,
		&doneJumps,
	)
	emitWorkerZeroSecondResultForTest(e, 133, &doneJumps)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerCountOffset,
		1,
		134,
		&doneJumps,
	)
	emitWorkerDetachForTest(e, &relocs, 13, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached,
		135,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerCountOffset,
		1,
		136,
		&doneJumps,
	)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusBusy,
		140,
		&doneJumps,
	)

	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 146, &doneJumps)
	e.Emit(0x49, 0x89, 0xc6) // mov r14, rax
	childAt := emitWorkerCloneSetTLSForTest(e, 147, &doneJumps)
	emitLifecycleWaitChildForTest(e, 148, &doneJumps)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerCountOffset,
		0,
		149,
		&doneJumps,
	)

	emitWorkerAttachForTest(e, &relocs, 203, 0x1234, 0, 2)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		150,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx
	e.Emit(0x4d, 0x39, 0xef) // cmp r15, r13
	uniqueTLS := e.JnzRel32()
	emitLifecycleFailureForTest(e, 151, &doneJumps)
	patchRuntimeJumpForTest(e, uniqueTLS)
	emitWorkerDetachForTest(e, &relocs, 15, 0, 2)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		152,
		&doneJumps,
	)
	emitWorkerDetachForTest(e, &relocs, 15, 0, 2)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		153,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerGenerationOffset,
		2,
		154,
		&doneJumps,
	)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		155,
		&doneJumps,
	)

	e.XorEaxEax()
	parentDoneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, parentDoneAt)
	}
	e.Emit(0x89, 0xc3) // mov ebx, eax
	emitLifecycleMunmapIfMappedForTest(e, 14, lifecycleChildStackBytes)
	e.Emit(0x89, 0xd8) // mov eax, ebx
	emitWorkerTestRestoreAndReturn(e)

	childTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, childAt, childTarget)
	emitWorkerFSSelfCheckForChildForTest(e, 156)
	emitWorkerDetachForTest(e, &relocs, 13, 0, 2)
	emitWorkerChildStatusOrExitForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached,
		157,
	)
	emitWorkerFSSelfCheckForChildForTest(e, 158)
	emitWorkerAttachForTest(e, &relocs, 202, 0xabcdef, 13, 3)
	emitWorkerChildStatusOrExitForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		159,
	)
	e.Emit(0x4c, 0x39, 0xea) // cmp rdx, r13
	childTLSMatched := e.JzRel32()
	emitWorkerChildExitForTest(e, 160)
	patchRuntimeJumpForTest(e, childTLSMatched)
	emitWorkerTLSLayoutCheckForChildForTest(e, 202, 0xabcdef, 161)
	emitWorkerDetachForTest(e, &relocs, 13, 0, 1)
	emitWorkerChildStatusOrExitForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		167,
	)
	emitWorkerArchGetFSForChildForTest(e, 168)
	e.TestRaxRax()
	childFSRestored := e.JzRel32()
	emitWorkerChildExitForTest(e, 169)
	patchRuntimeJumpForTest(e, childFSRestored)
	emitWorkerChildExitForTest(e, 0)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func workerForeignFSLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 6)
	doneJumps := make([]int, 0, 16)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		170,
		&doneJumps,
	)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 171, &doneJumps)
	e.Emit(0x49, 0x89, 0xc6) // mov r14, rax
	emitWorkerArchSetFSRegisterForTest(e, 14, 172, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 250, 0x7777, 14, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		173,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
	emitWorkerFSSelfCheckForTest(e, 174, &doneJumps)
	emitWorkerDetachForTest(e, &relocs, 13, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		175,
		&doneJumps,
	)
	emitWorkerArchGetFSForTest(e, 176, &doneJumps)
	e.Emit(0x4c, 0x39, 0xf0) // cmp rax, r14
	foreignRestoredAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 177, &doneJumps)
	patchRuntimeJumpForTest(e, foreignRestoredAt)
	emitWorkerArchSetFSRegisterForTest(e, 0, 178, &doneJumps)
	emitWorkerMunmapIfMappedForTest(e, 14, lifecycleSharedBytes)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		179,
		&doneJumps,
	)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func workerMmapFailureObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 4)
	doneJumps := make([]int, 0, 12)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		171,
		&doneJumps,
	)
	e.Emit(0x48, 0xc7, 0x04, 0x24, 0, 0, 0, 0)       // rlim_cur = 0
	e.Emit(0x48, 0xc7, 0x44, 0x24, 0x08, 0, 0, 0, 0) // rlim_max = 0
	e.MovEdiImm32(linuxRLimitASForTest)
	e.Emit(0x48, 0x89, 0xe6) // mov rsi, rsp
	e.MovEaxImm32(linuxSetrlimitSyscallForTest)
	e.Syscall()
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		172,
		&doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 301, 0, 0, 1)
	const packedENOMEM = uint64(12)<<32 |
		uint64(runtimeabi.MemoryRuntimeV2StatusOSError)
	emitWorkerPackedStatusCheckForTest(e, packedENOMEM, 173, &doneJumps)
	emitWorkerZeroSecondResultForTest(e, 174, &doneJumps)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerCountOffset,
		0,
		175,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerGenerationOffset,
		0,
		176,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerArenaOffset,
		0,
		177,
		&doneJumps,
	)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		178,
		&doneJumps,
	)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func workerHandleRetirementObjectForTest() *tobj.Object {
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
		181,
		&doneJumps,
	)
	e.Emit(0x45, 0x31, 0xf6) // xor r14d, r14d
	e.Emit(0x45, 0x31, 0xff) // xor r15d, r15d
	loopAt := len(e.Buf)
	emitWorkerAttachDynamicForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		182,
		&doneJumps,
	)
	e.Emit(0x4c, 0x39, 0xfa) // cmp rdx, r15
	uniqueAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, 183, &doneJumps)
	patchRuntimeJumpForTest(e, uniqueAt)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
	e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx
	emitWorkerDetachForTest(e, &relocs, 13, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		184,
		&doneJumps,
	)
	e.Emit(0x49, 0x83, 0xc6, 0x01) // inc r14
	e.Emit(0x49, 0x81, 0xfe)
	emitWorkerUint32ForTest(e, linuxX64MemoryWorkerSlotCount)
	loopJumpAt := e.JnzRel32()
	patchMemoryRuntimeJump(e, loopJumpAt, loopAt)

	emitWorkerAttachForTest(e, &relocs, 999, 0, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusResourceExhausted,
		185,
		&doneJumps,
	)
	emitWorkerZeroSecondResultForTest(e, 186, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 1000, 0, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusResourceExhausted,
		187,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerCountOffset,
		0,
		188,
		&doneJumps,
	)
	emitWorkerRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerGenerationOffset,
		linuxX64MemoryWorkerSlotCount,
		189,
		&doneJumps,
	)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		190,
		&doneJumps,
	)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func workerShutdownUnmapFailureObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 3)
	doneJumps := make([]int, 0, 12)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		191,
		&doneJumps,
	)
	e.Emit(0x49, 0xc7, 0x84, 0x24) // mov qword [r12+worker_arena], 1
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootWorkerArenaOffset))
	emitWorkerUint32ForTest(e, 1)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	const packedEINVAL = uint64(22)<<32 |
		uint64(runtimeabi.MemoryRuntimeV2StatusOSError)
	emitWorkerPackedStatusCheckForTest(e, packedEINVAL, 192, &doneJumps)
	emitLifecycleStateCheckForTest(
		e,
		linuxX64MemoryLifecycleActive,
		193,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerArenaOffset,
		1,
		194,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerRegistryLockOffset,
		0,
		195,
		&doneJumps,
	)
	e.Emit(0x49, 0xc7, 0x84, 0x24) // clear test-only invalid arena
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootWorkerArenaOffset))
	emitWorkerUint32ForTest(e, 0)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		196,
		&doneJumps,
	)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func workerAttachShutdownRaceObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 10)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		201,
		&doneJumps,
	)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 202, &doneJumps)
	e.MovR13Rax()
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 203, &doneJumps)
	e.Emit(0x49, 0x89, 0xc6) // mov r14, rax
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 204, &doneJumps)
	e.MovR15Rax()
	attachChildAt := emitWorkerRaceCloneForTest(e, 14, 205, &doneJumps)
	shutdownChildAt := emitWorkerRaceCloneForTest(e, 15, 206, &doneJumps)
	emitWorkerReleaseRaceChildrenForTest(e)
	emitLifecycleWaitChildForTest(e, 207, &doneJumps)
	emitLifecycleWaitChildForTest(e, 208, &doneJumps)
	emitWorkerAttachShutdownOutcomeCheckForTest(e, &relocs, &doneJumps)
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

	attachChildTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, attachChildAt, attachChildTarget)
	emitWorkerRaceChildWaitForTest(e)
	emitWorkerAttachForTest(e, &relocs, 401, 0x55aa, 0, 2)
	e.Emit(0x49, 0x89, 0x45, 0x08) // mov [r13+8], rax
	e.Emit(0x49, 0x89, 0x55, 0x10) // mov [r13+16], rdx
	emitWorkerChildExitForTest(e, 0)

	shutdownChildTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, shutdownChildAt, shutdownChildTarget)
	emitWorkerRaceChildWaitForTest(e)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	e.Emit(0x49, 0x89, 0x45, 0x18) // mov [r13+24], rax
	emitWorkerChildExitForTest(e, 0)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func workerConcurrentPrepareObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 10)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		217,
		&doneJumps,
	)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 218, &doneJumps)
	e.MovR13Rax()
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 219, &doneJumps)
	e.Emit(0x49, 0x89, 0xc6) // mov r14, rax
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 220, &doneJumps)
	e.MovR15Rax()
	firstChildAt := emitWorkerRaceCloneForTest(e, 14, 221, &doneJumps)
	secondChildAt := emitWorkerRaceCloneForTest(e, 15, 222, &doneJumps)
	emitWorkerReleaseRaceChildrenForTest(e)
	emitLifecycleWaitChildForTest(e, 223, &doneJumps)
	emitLifecycleWaitChildForTest(e, 224, &doneJumps)
	e.Emit(0x49, 0x8b, 0x45, 0x08) // mov rax, [r13+8]
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		225,
		&doneJumps,
	)
	e.Emit(0x49, 0x8b, 0x45, 0x18) // mov rax, [r13+24]
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		226,
		&doneJumps,
	)
	e.Emit(0x49, 0x8b, 0x5d, 0x10) // mov rbx, [r13+16]
	e.Emit(0x48, 0x85, 0xdb)       // test rbx, rbx
	firstTLSNonzeroAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, 227, &doneJumps)
	patchRuntimeJumpForTest(e, firstTLSNonzeroAt)
	e.Emit(0x49, 0x8b, 0x45, 0x20) // mov rax, [r13+32]
	e.TestRaxRax()
	secondTLSNonzeroAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, 228, &doneJumps)
	patchRuntimeJumpForTest(e, secondTLSNonzeroAt)
	e.Emit(0x48, 0x39, 0xd8) // cmp rax, rbx
	uniqueAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, 229, &doneJumps)
	patchRuntimeJumpForTest(e, uniqueAt)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerCountOffset,
		2,
		230,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerGenerationOffset,
		2,
		231,
		&doneJumps,
	)
	e.Emit(0x48, 0x89, 0xdf) // mov rdi, rbx
	e.Emit(0xbe)             // mov esi, abort_prepared
	emitWorkerUint32ForTest(
		e,
		uint32(runtimeabi.MemoryWorkerDetachAbortPreparedV2),
	)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		232,
		&doneJumps,
	)
	e.Emit(0x49, 0x8b, 0x7d, 0x20) // mov rdi, [r13+32]
	e.Emit(0xbe)                   // mov esi, abort_prepared
	emitWorkerUint32ForTest(
		e,
		uint32(runtimeabi.MemoryWorkerDetachAbortPreparedV2),
	)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		233,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerCountOffset,
		0,
		234,
		&doneJumps,
	)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		235,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerArenaOffset,
		0,
		236,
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

	firstChildTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, firstChildAt, firstChildTarget)
	emitWorkerRaceChildWaitForTest(e)
	emitWorkerAttachForTest(e, &relocs, 501, 0x1111, 0, 2)
	e.Emit(0x49, 0x89, 0x45, 0x08) // mov [r13+8], rax
	e.Emit(0x49, 0x89, 0x55, 0x10) // mov [r13+16], rdx
	emitWorkerChildExitForTest(e, 0)

	secondChildTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, secondChildAt, secondChildTarget)
	emitWorkerRaceChildWaitForTest(e)
	emitWorkerAttachForTest(e, &relocs, 502, 0x2222, 0, 2)
	e.Emit(0x49, 0x89, 0x45, 0x18) // mov [r13+24], rax
	e.Emit(0x49, 0x89, 0x55, 0x20) // mov [r13+32], rdx
	emitWorkerChildExitForTest(e, 0)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitWorkerRaceCloneForTest(
	e *x64.Emitter,
	stackRegister int,
	failureCode uint32,
	doneJumps *[]int,
) int {
	switch stackRegister {
	case 14:
		e.Emit(0x4c, 0x89, 0xf6) // mov rsi, r14
	case 15:
		e.Emit(0x4c, 0x89, 0xfe) // mov rsi, r15
	default:
		panic("unsupported worker race stack register")
	}
	e.AddRsiImm32(lifecycleChildStackBytes)
	e.MovEdiImm32(linuxCloneVMForTest | linuxSIGCHLDForTest)
	e.XorEdxEdx()
	e.Emit(0x45, 0x31, 0xd2) // xor r10d, r10d
	e.Emit(0x45, 0x31, 0xc0) // xor r8d, r8d
	e.MovEaxImm32(linuxCloneSyscallForTest)
	e.Syscall()
	e.TestRaxRax()
	cloneReturned := e.JgeRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, cloneReturned)
	return e.JzRel32()
}

func emitWorkerMunmapIfMappedForTest(
	e *x64.Emitter,
	register int,
	bytes uint32,
) {
	switch register {
	case 13:
		e.Emit(0x4d, 0x85, 0xed) // test r13, r13
	case 14:
		e.Emit(0x4d, 0x85, 0xf6) // test r14, r14
	case 15:
		e.Emit(0x4d, 0x85, 0xff) // test r15, r15
	default:
		panic("unsupported worker mapping register")
	}
	notMappedAt := e.JzRel32()
	switch register {
	case 13:
		e.Emit(0x4c, 0x89, 0xef) // mov rdi, r13
	case 14:
		e.Emit(0x4c, 0x89, 0xf7) // mov rdi, r14
	case 15:
		e.Emit(0x4c, 0x89, 0xff) // mov rdi, r15
	}
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, bytes)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	patchRuntimeJumpForTest(e, notMappedAt)
}

func emitWorkerReleaseRaceChildrenForTest(e *x64.Emitter) {
	e.Emit(0x4c, 0x89, 0xef) // mov rdi, r13
	e.MovR8dImm32(1)
	e.XchgMem32RdiPtrR8d()
}

func emitWorkerRaceChildWaitForTest(e *x64.Emitter) {
	waitAt := len(e.Buf)
	e.Emit(0x41, 0x83, 0x7d, 0x00, 0x00) // cmp dword [r13], 0
	startedAt := e.JnzRel32()
	e.Emit(0xf3, 0x90) // pause
	waitJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, waitJumpAt, waitAt)
	patchRuntimeJumpForTest(e, startedAt)
}

func emitWorkerAttachShutdownOutcomeCheckForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x8b, 0x45, 0x08) // mov rax, [r13+8]
	e.TestRaxRax()
	attachSucceededAt := e.JzRel32()
	e.CmpRaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusShutDown))
	attachLostAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 209, doneJumps)

	attachSucceededTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, attachSucceededAt, attachSucceededTarget)
	e.Emit(0x49, 0x8b, 0x45, 0x18) // mov rax, [r13+24]
	e.CmpRaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusBusy))
	shutdownBusyAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 210, doneJumps)
	patchRuntimeJumpForTest(e, shutdownBusyAt)
	e.Emit(0x49, 0x8b, 0x7d, 0x10)       // mov rdi, [r13+16]
	e.Emit(0xbe, 0x02, 0x00, 0x00, 0x00) // mov esi, abort_prepared
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		211,
		doneJumps,
	)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		212,
		doneJumps,
	)
	doneAt := e.JmpRel32()

	attachLostTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, attachLostAt, attachLostTarget)
	e.Emit(0x49, 0x8b, 0x45, 0x18) // mov rax, [r13+24]
	e.TestRaxRax()
	shutdownSucceededAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 213, doneJumps)
	patchRuntimeJumpForTest(e, shutdownSucceededAt)
	e.Emit(0x49, 0x83, 0x7d, 0x10, 0x00) // cmp qword [r13+16], 0
	zeroTLSAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 214, doneJumps)
	patchRuntimeJumpForTest(e, zeroTLSAt)

	finishedTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, doneAt, finishedTarget)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerCountOffset,
		0,
		215,
		doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerArenaOffset,
		0,
		216,
		doneJumps,
	)
}

func emitWorkerTestPrologue(e *x64.Emitter) {
	e.PushRbx()
	e.PushR12()
	e.PushR13()
	e.PushR14()
	e.PushR15()
	e.SubRspImm32(16)
}

func emitWorkerTestEpilogue(e *x64.Emitter, doneJumps []int) {
	e.XorEaxEax()
	doneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, doneAt)
	}
	emitWorkerTestRestoreAndReturn(e)
}

func emitWorkerTestRestoreAndReturn(e *x64.Emitter) {
	e.AddRspImm32(16)
	e.PopR15()
	e.PopR14()
	e.PopR13()
	e.PopR12()
	e.PopRbx()
	e.Ret()
}

func emitWorkerAttachForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	workerID uint32,
	scheduler uint32,
	existingRegister int,
	mode uint64,
) {
	e.MovEdiImm32(workerID)
	emitWorkerMovRsiImm64ForTest(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.MovEdxImm32(scheduler)
	switch existingRegister {
	case -1:
		e.MovEcxImm32(1)
	case 0:
		e.XorEcxEcx()
	case 13:
		e.Emit(0x4c, 0x89, 0xe9) // mov rcx, r13
	case 14:
		e.Emit(0x4c, 0x89, 0xf1) // mov rcx, r14
	default:
		panic("unsupported worker existing TLS register")
	}
	if mode <= uint64(^uint32(0)) {
		e.MovR8dImm32(uint32(mode))
	} else {
		e.Emit(0x49, 0xb8) // movabs r8, mode
		emitWorkerUint64ForTest(e, mode)
	}
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeWorkerAttachV2Symbol)
}

func emitWorkerArchSetFSRegisterForTest(
	e *x64.Emitter,
	register int,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.MovEdiImm32(0x1002)
	switch register {
	case 0:
		e.Emit(0x31, 0xf6) // xor esi, esi
	case 14:
		e.Emit(0x4c, 0x89, 0xf6) // mov rsi, r14
	default:
		panic("unsupported worker FS register")
	}
	e.MovEaxImm32(linuxArchPrctlSyscallForTest)
	e.Syscall()
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		failureCode,
		doneJumps,
	)
}

func emitWorkerAttachDynamicForTest(e *x64.Emitter, relocs *[]tobj.Reloc) {
	e.Emit(0x4c, 0x89, 0xf7) // mov rdi, r14
	e.AddRdiImm32(1)
	emitWorkerMovRsiImm64ForTest(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x4c, 0x89, 0xf2) // mov rdx, r14
	e.XorEcxEcx()
	e.MovR8dImm32(uint32(runtimeabi.MemoryWorkerAttachCurrentMainV2))
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeWorkerAttachV2Symbol)
}

func emitWorkerSetControlForTest(
	e *x64.Emitter,
	generation uint32,
	state uint32,
) {
	e.Emit(0x48, 0xb8) // movabs rax, generation|state
	emitWorkerUint64ForTest(e, uint64(generation)<<32|uint64(state))
	e.Emit(
		0x49,
		0x89,
		0x45,
		byte(linuxX64MemoryWorkerControlOffset),
	) // mov [r13+control], rax
}

func emitWorkerSetPreviousFSForTest(e *x64.Emitter, previousFS uint64) {
	e.Emit(0x48, 0xb8) // movabs rax, previous FS
	emitWorkerUint64ForTest(e, previousFS)
	e.Emit(
		0x49,
		0x89,
		0x45,
		byte(linuxX64MemoryWorkerPreviousFSOffset),
	) // mov [r13+previous_fs], rax
}

func emitWorkerDetachForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	tlsRegister int,
	addend int32,
	mode uint64,
) {
	switch tlsRegister {
	case 13:
		e.Emit(0x4c, 0x89, 0xef) // mov rdi, r13
	case 15:
		e.Emit(0x4c, 0x89, 0xff) // mov rdi, r15
	default:
		panic("unsupported worker TLS register")
	}
	if addend != 0 {
		e.AddRdiImm32(addend)
	}
	if mode <= uint64(^uint32(0)) {
		e.Emit(0xbe) // mov esi, mode
		emitWorkerUint32ForTest(e, uint32(mode))
	} else {
		e.Emit(0x48, 0xbe) // movabs rsi, mode
		emitWorkerUint64ForTest(e, mode)
	}
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
}

func emitWorkerDetachImmediateForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	tls uint64,
	mode uint64,
) {
	e.Emit(0x48, 0xbf) // movabs rdi, tls
	emitWorkerUint64ForTest(e, tls)
	if mode <= uint64(^uint32(0)) {
		e.Emit(0xbe) // mov esi, mode
		emitWorkerUint32ForTest(e, uint32(mode))
	} else {
		e.Emit(0x48, 0xbe) // movabs rsi, mode
		emitWorkerUint64ForTest(e, mode)
	}
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
}

func emitWorkerArchGetFSForTest(
	e *x64.Emitter,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.MovEdiImm32(linuxArchGetFSForTest)
	e.Emit(0x48, 0x89, 0xe6) // mov rsi, rsp
	e.MovEaxImm32(linuxArchPrctlSyscallForTest)
	e.Syscall()
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		failureCode,
		doneJumps,
	)
	e.MovRaxFromRspDisp(0)
}

func emitWorkerFSSelfCheckForTest(
	e *x64.Emitter,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitWorkerLoadFSForTest(e, linuxX64MemoryWorkerSelfOffset)
	e.Emit(0x4c, 0x39, 0xe8) // cmp rax, r13
	matched := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, matched)
}

func emitWorkerTLSLayoutCheckForTest(
	e *x64.Emitter,
	workerID uint32,
	scheduler uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitWorkerFSSelfCheckForTest(e, failureCode, doneJumps)
	emitWorkerLoadFSForTest(e, linuxX64MemoryWorkerShardOffset)
	e.Emit(0x4c, 0x89, 0xea) // mov rdx, r13
	e.AddRdxImm32(linuxX64MemoryWorkerShardStorageOffset)
	emitWorkerRaxRdxCheckForTest(e, failureCode+1, doneJumps)
	emitWorkerWritableStorageCheckForTest(e, failureCode+1, doneJumps)
	emitWorkerLoadFSForTest(e, linuxX64MemoryWorkerIDOffset)
	e.CmpRaxImm32(int32(workerID))
	emitWorkerCurrentFlagsCheckForTest(e, failureCode+2, doneJumps)
	emitWorkerLoadFSForTest(e, linuxX64MemoryWorkerDomainOffset)
	emitWorkerMovRdxImm64ForTest(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	emitWorkerRaxRdxCheckForTest(e, failureCode+3, doneJumps)
	emitWorkerLoadFSForTest(e, linuxX64MemoryWorkerSchedulerOffset)
	e.CmpRaxImm32(int32(scheduler))
	emitWorkerCurrentFlagsCheckForTest(e, failureCode+4, doneJumps)
	emitWorkerLoadFSForTest(e, linuxX64MemoryWorkerTelemetryOffset)
	e.Emit(0x4c, 0x89, 0xea) // mov rdx, r13
	e.AddRdxImm32(linuxX64MemoryWorkerTelemetryStorageOffset)
	emitWorkerRaxRdxCheckForTest(e, failureCode+5, doneJumps)
	emitWorkerWritableStorageCheckForTest(e, failureCode+5, doneJumps)
}

func emitWorkerWritableStorageCheckForTest(
	e *x64.Emitter,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x48, 0xb9) // movabs rcx, sentinel
	emitWorkerUint64ForTest(e, 0xa55a5aa50ff0f00f)
	e.Emit(0x48, 0x89, 0x08) // mov [rax], rcx
	e.Emit(0x48, 0x8b, 0x10) // mov rdx, [rax]
	e.Emit(0x48, 0x39, 0xca) // cmp rdx, rcx
	emitWorkerCurrentFlagsCheckForTest(e, failureCode, doneJumps)
}

func emitWorkerLoadFSForTest(e *x64.Emitter, offset int) {
	e.Emit(0x64, 0x48, 0x8b, 0x04, 0x25)
	emitWorkerUint32ForTest(e, uint32(offset))
}

func emitWorkerRaxRdxCheckForTest(
	e *x64.Emitter,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	emitWorkerCurrentFlagsCheckForTest(e, failureCode, doneJumps)
}

func emitWorkerCurrentFlagsCheckForTest(
	e *x64.Emitter,
	failureCode uint32,
	doneJumps *[]int,
) {
	matched := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, matched)
}

func emitWorkerZeroSecondResultForTest(
	e *x64.Emitter,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x48, 0x85, 0xd2) // test rdx, rdx
	zero := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, zero)
}

func emitWorkerRootQwordCheckForTest(
	e *x64.Emitter,
	offset int,
	want int32,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x8b, 0x84, 0x24) // mov rax, [r12+disp32]
	emitWorkerUint32ForTest(e, uint32(offset))
	e.CmpRaxImm32(want)
	matched := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, matched)
}

func emitWorkerPackedStatusCheckForTest(
	e *x64.Emitter,
	status uint64,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x48, 0xb9) // movabs rcx, packed status
	emitWorkerUint64ForTest(e, status)
	e.Emit(0x48, 0x39, 0xc8) // cmp rax, rcx
	emitWorkerCurrentFlagsCheckForTest(e, failureCode, doneJumps)
}

func emitWorkerCloneSetTLSForTest(
	e *x64.Emitter,
	failureCode uint32,
	doneJumps *[]int,
) int {
	e.Emit(0x4c, 0x89, 0xf6) // mov rsi, r14
	e.AddRsiImm32(lifecycleChildStackBytes)
	e.MovEdiImm32(
		linuxCloneVMForTest | linuxCloneSetTLSForTest | linuxSIGCHLDForTest,
	)
	e.XorEdxEdx()
	e.Emit(0x45, 0x31, 0xd2) // xor r10d, r10d
	e.Emit(0x4d, 0x89, 0xe8) // mov r8, r13
	e.MovEaxImm32(linuxCloneSyscallForTest)
	e.Syscall()
	e.TestRaxRax()
	cloneReturned := e.JgeRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, cloneReturned)
	return e.JzRel32()
}

func emitWorkerFSSelfCheckForChildForTest(e *x64.Emitter, failureCode uint32) {
	emitWorkerLoadFSForTest(e, linuxX64MemoryWorkerSelfOffset)
	e.Emit(0x4c, 0x39, 0xe8) // cmp rax, r13
	matched := e.JzRel32()
	emitWorkerChildExitForTest(e, failureCode)
	patchRuntimeJumpForTest(e, matched)
}

func emitWorkerTLSLayoutCheckForChildForTest(
	e *x64.Emitter,
	workerID uint32,
	scheduler uint32,
	failureCode uint32,
) {
	for index, check := range []struct {
		offset int
		kind   int
		value  uint64
	}{
		{linuxX64MemoryWorkerSelfOffset, 1, 0},
		{linuxX64MemoryWorkerShardOffset, 2, linuxX64MemoryWorkerShardStorageOffset},
		{linuxX64MemoryWorkerIDOffset, 0, uint64(workerID)},
		{linuxX64MemoryWorkerDomainOffset, 0, runtimeabi.MemoryProcessRootDomainHandleV2},
		{linuxX64MemoryWorkerSchedulerOffset, 0, uint64(scheduler)},
		{linuxX64MemoryWorkerTelemetryOffset, 2,
			linuxX64MemoryWorkerTelemetryStorageOffset},
	} {
		emitWorkerLoadFSForTest(e, check.offset)
		switch check.kind {
		case 0:
			emitWorkerMovRdxImm64ForTest(e, check.value)
		case 1:
			e.Emit(0x4c, 0x89, 0xea) // mov rdx, r13
		case 2:
			e.Emit(0x4c, 0x89, 0xea) // mov rdx, r13
			e.AddRdxImm32(int32(check.value))
		}
		e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
		matched := e.JzRel32()
		emitWorkerChildExitForTest(e, failureCode+uint32(index))
		patchRuntimeJumpForTest(e, matched)
		if check.kind == 2 {
			e.Emit(0x48, 0xb9) // movabs rcx, sentinel
			emitWorkerUint64ForTest(e, 0xa55a5aa50ff0f00f)
			e.Emit(0x48, 0x89, 0x08) // mov [rax], rcx
			e.Emit(0x48, 0x8b, 0x10) // mov rdx, [rax]
			e.Emit(0x48, 0x39, 0xca) // cmp rdx, rcx
			writable := e.JzRel32()
			emitWorkerChildExitForTest(e, failureCode+uint32(index))
			patchRuntimeJumpForTest(e, writable)
		}
	}
}

func emitWorkerArchGetFSForChildForTest(e *x64.Emitter, failureCode uint32) {
	e.SubRspImm32(16)
	e.MovEdiImm32(linuxArchGetFSForTest)
	e.Emit(0x48, 0x89, 0xe6) // mov rsi, rsp
	e.MovEaxImm32(linuxArchPrctlSyscallForTest)
	e.Syscall()
	e.TestRaxRax()
	ok := e.JzRel32()
	emitWorkerChildExitForTest(e, failureCode)
	patchRuntimeJumpForTest(e, ok)
	e.MovRaxFromRspDisp(0)
	e.AddRspImm32(16)
}

func emitWorkerChildStatusOrExitForTest(
	e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode,
	failureCode uint32,
) {
	e.CmpRaxImm32(int32(status))
	matched := e.JzRel32()
	emitWorkerChildExitForTest(e, failureCode)
	patchRuntimeJumpForTest(e, matched)
}

func emitWorkerChildExitForTest(e *x64.Emitter, code uint32) {
	e.MovEdiImm32(code)
	e.MovEaxImm32(linuxExitSyscallForTest)
	e.Syscall()
	e.Emit(0x0f, 0x0b)
}

func emitWorkerMovRsiImm64ForTest(e *x64.Emitter, value uint64) {
	e.Emit(0x48, 0xbe)
	emitWorkerUint64ForTest(e, value)
}

func emitWorkerMovRdxImm64ForTest(e *x64.Emitter, value uint64) {
	e.Emit(0x48, 0xba)
	emitWorkerUint64ForTest(e, value)
}

func emitWorkerUint32ForTest(e *x64.Emitter, value uint32) {
	e.Emit(byte(value), byte(value>>8), byte(value>>16), byte(value>>24))
}

func emitWorkerUint64ForTest(e *x64.Emitter, value uint64) {
	for shift := uint(0); shift < 64; shift += 8 {
		e.Emit(byte(value >> shift))
	}
}
