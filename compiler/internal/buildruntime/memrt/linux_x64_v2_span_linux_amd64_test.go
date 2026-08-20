//go:build linux && amd64

package memrt

import (
	"os/exec"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64SpanCandidateRejectsOffsetStaleAndDoubleDrop(t *testing.T) {
	candidate, err := buildLinuxX64SpanCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64SpanCandidateObject: %v", err)
	}
	for _, code := range []string{"MEMRT2002", "MEMRT2004", "MEMRT2005", "MEMRT2006"} {
		code := code
		t.Run(code, func(t *testing.T) {
			path := linkLifecycleConcurrentBinaryForTest(
				t,
				addLifecycleRootProbeForTest(candidate),
				spanFatalObjectForTest(code),
				"span-fatal-"+code,
			)
			output, runErr := exec.Command(path).CombinedOutput()
			exitErr, ok := runErr.(*exec.ExitError)
			if !ok || exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
				t.Fatalf("fatal run = %v, output=%q", runErr, output)
			}
			want, _ := runtimeabi.MemoryRuntimeV2FatalMessage(code)
			if string(output) != want {
				t.Fatalf("fatal output = %q, want %q", output, want)
			}
		})
	}
}

func spanFatalObjectForTest(code string) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 16)
	doneJumps := make([]int, 0, 16)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 201, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 1301, 0x9911, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 202, &doneJumps)
	emitDirectAllocateForTest(e, &relocs, 17, 16, 0)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 203, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	switch code {
	case "MEMRT2002":
		e.Emit(0x49, 0x83, 0xc5, 0x01)
	case "MEMRT2004":
		emitWorkerMovRdxImm64(e, 1<<32)
		e.Emit(0x49, 0x01, 0xd6) // add r14, rdx
	case "MEMRT2005":
		e.Emit(0x4d, 0x89, 0xf7) // old token -> r15
		emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 204, &doneJumps)
		emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 205, &doneJumps)
		emitDirectAllocateForTest(e, &relocs, 17, 16, 0)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 206, &doneJumps)
		e.Emit(0x4c, 0x8b, 0x2c, 0x24)
		e.Emit(0x4d, 0x89, 0xfe) // stale token -> r14
	case "MEMRT2006":
		emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 207, &doneJumps)
		emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 208, &doneJumps)
	}
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	// Fatal paths cannot return. This epilogue only makes setup failures
	// deterministic and ensures an unexpected return is never mistaken for one.
	emitLifecycleFailureForTest(e, 209, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func TestLinuxX64SpanCandidateAllocatesAndDropsBoundaryClasses(t *testing.T) {
	candidate, err := buildLinuxX64SpanCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64SpanCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		spanBoundaryLifecycleObjectForTest(),
		"span-boundary-classes",
	)
}

func TestLinuxX64SpanCandidateReusesAndRecommitsLocalSpan(t *testing.T) {
	candidate, err := buildLinuxX64SpanCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64SpanCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		spanReuseLifecycleObjectForTest(),
		"span-local-reuse-recommit",
	)
}

func TestLinuxX64SpanCandidateRetriesMadviseFailure(t *testing.T) {
	candidate, err := buildLinuxX64SpanCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64SpanCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		spanDecommitRetryObjectForTest(linuxSysMadvise),
		"span-madvise-retry",
	)
}

func TestLinuxX64SpanCandidateRetriesMprotectFailure(t *testing.T) {
	candidate, err := buildLinuxX64SpanCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64SpanCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		spanDecommitRetryObjectForTest(linuxSysMprotect),
		"span-mprotect-retry",
	)
}

func TestLinuxX64SpanCandidateChurnsWithoutRetainedMappings(t *testing.T) {
	candidate, err := buildLinuxX64SpanCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64SpanCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		spanChurnObjectForTest(10_000),
		"span-10000-churn",
	)
}

func spanChurnObjectForTest(rounds uint32) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 16)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 90, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 1501, 0xbb33, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 91, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	e.Emit(0x45, 0x31, 0xff)
	loopAt := len(e.Buf)
	emitDirectAllocateForTest(e, &relocs, 17, 16, 0)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 92, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 93, &doneJumps)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 94, &doneJumps)
	e.Emit(0x49, 0x83, 0xc7, 0x01)
	e.Emit(0x49, 0x81, 0xff)
	emitWorkerUint32ForTest(e, rounds)
	loopJumpAt := e.JnzRel32()
	patchMemoryRuntimeJump(e, loopJumpAt, loopAt)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootSpanIssuedOffset), 1, 95, &doneJumps,
	)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootDirectIssuedOffset), 1, 96, &doneJumps,
	)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootLiveCountOffset), 0, 97, &doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 98, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func spanDecommitRetryObjectForTest(failingSyscall uint32) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 16)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 70, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 1401, 0xaa22, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 71, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, 17, 16, 0)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 72, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 73, &doneJumps)
	e.MovEaxImm32(57) // fork; child installs a process-local seccomp filter
	e.Syscall()
	e.TestRaxRax()
	forkedAt := e.JgeRel32()
	emitLifecycleFailureForTest(e, 74, &doneJumps)
	patchRuntimeJumpForTest(e, forkedAt)
	childAt := e.JzRel32()
	emitLifecycleWaitChildForTest(e, 75, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootLiveCountOffset), 1, 76, &doneJumps,
	)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 77, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootLiveCountOffset), 0, 78, &doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 79, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)

	childTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, childAt, childTarget)
	emitDirectInstallSyscallErrnoFilterForTest(e, failingSyscall, 5, 81)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	const packedEIO = uint64(5)<<32 |
		uint64(runtimeabi.MemoryRuntimeV2StatusOSError)
	e.Emit(0x48, 0xb9)
	emitWorkerUint64ForTest(e, packedEIO)
	e.Emit(0x48, 0x39, 0xc8)
	statusAt := e.JzRel32()
	emitWorkerChildExitForTest(e, 83)
	patchRuntimeJumpForTest(e, statusAt)
	emitWorkerChildExitForTest(e, 0)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func spanReuseLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 24)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(64)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 1201, 0x8899, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 2, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3) // preserve worker handle

	emitDirectAllocateForTest(e, &relocs, 17, 16, 0)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 3, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)       // first payload -> r13
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08) // first token -> r14
	e.Emit(0x4c, 0x89, 0x6c, 0x24, 0x30) // preserve first payload
	emitSpanPublishedMetadataCheckForTest(e, 51, &doneJumps)
	emitDirectAllocateForTest(e, &relocs, 17, 16, 0)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 4, &doneJumps)
	e.Emit(0x48, 0x8b, 0x04, 0x24)
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x20) // save second payload
	e.Emit(0x4c, 0x89, 0xea)
	e.AddRdxImm32(32)
	e.Emit(0x48, 0x39, 0xd0)
	neighborAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 60, &doneJumps)
	patchRuntimeJumpForTest(e, neighborAt)
	e.Emit(0x48, 0x8b, 0x44, 0x24, 0x08)
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x28) // save second token
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootSpanIssuedOffset), 1, 5, &doneJumps,
	)

	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 6, &doneJumps)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 7, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x6c, 0x24, 0x20)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x28)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 8, &doneJumps)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 9, &doneJumps)
	emitSpanRequireProtectedPagesForTest(e, 61, &doneJumps)

	emitDirectAllocateForTest(e, &relocs, 17, 16, 0)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 10, &doneJumps)
	e.Emit(0x48, 0x8b, 0x04, 0x24)
	e.Emit(0x48, 0x3b, 0x44, 0x24, 0x30) // cmp rax, original first payload
	reusedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 11, &doneJumps)
	patchRuntimeJumpForTest(e, reusedAt)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootSpanIssuedOffset), 1, 12, &doneJumps,
	)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 13, &doneJumps)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 14, &doneJumps)
	emitDirectDetachAndShutdownForTest(e, &relocs, 15, &doneJumps)
	e.XorEaxEax()
	doneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, doneAt)
	}
	e.AddRspImm32(64)
	emitWorkerTestRestoreAndReturn(e)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitSpanRequireProtectedPagesForTest(
	e *x64.Emitter,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.XorEaxEax()
	e.Emit(0x48, 0x89, 0x04, 0x24)       // rlim_cur = 0
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x08) // rlim_max = 0
	e.MovEdiImm32(4)                     // RLIMIT_CORE
	e.Emit(0x48, 0x89, 0xe6)             // mov rsi, rsp
	e.MovEaxImm32(linuxSetrlimitSyscallForTest)
	e.Syscall()
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, failureCode, doneJumps,
	)
	failureCode++
	e.MovEaxImm32(57) // fork
	e.Syscall()
	e.TestRaxRax()
	forkedAt := e.JgeRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, forkedAt)
	childAt := e.JzRel32()
	emitLifecycleWait4ForTest(e)
	e.TestRaxRax()
	waitedAt := e.JgRel32()
	emitLifecycleFailureForTest(e, failureCode+1, doneJumps)
	patchRuntimeJumpForTest(e, waitedAt)
	e.MovEaxFromRspDisp(0)
	e.Emit(0x25, 0x7f, 0, 0, 0)
	e.CmpEaxImm32(11) // SIGSEGV
	signaledAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode+2, doneJumps)
	patchRuntimeJumpForTest(e, signaledAt)
	parentDoneAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, childAt, len(e.Buf))
	e.Emit(0x49, 0x8b, 0x45, 0x00) // touch decommitted span
	e.MovEdiImm32(99)
	e.MovEaxImm32(linuxSysExitGroup)
	e.Syscall()
	patchMemoryRuntimeJump(e, parentDoneAt, len(e.Buf))
}

func emitSpanPublishedMetadataCheckForTest(
	e *x64.Emitter,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDirectMetadataOffset))
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryMetadataKindSpan | linuxX64MemorySpanStateActive))
	controlAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, controlAt)
	failureCode++
	for _, check := range []struct {
		offset int32
		want   int32
	}{
		{linuxX64MemoryDirectRequestedBytesOffset, 20},
		{linuxX64MemoryDirectUsableBytesOffset, int32(runtimeabi.WorkerSpanHeapV2SmallSpanBytes / 32)},
	} {
		e.MovRaxFromRdiDisp(check.offset)
		e.CmpRaxImm32(check.want)
		matchedAt := e.JzRel32()
		emitLifecycleFailureForTest(e, failureCode, doneJumps)
		patchRuntimeJumpForTest(e, matchedAt)
		failureCode++
	}
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectOwnerRouteHandleOffset)
	e.MovRdxRax()
	emitWorkerLoadFSForTest(e, linuxX64MemoryWorkerOwnerRouteHandleOffset)
	e.Emit(0x48, 0x39, 0xd0)
	ownerRouteAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, ownerRouteAt)
	failureCode++
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectTokenOffset)
	e.TestRaxRax()
	tableAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, tableAt)
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectTokenOffset)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemorySpanBlockRecordBytes)
	e.TestRaxRax()
	freeAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode+1, doneJumps)
	patchRuntimeJumpForTest(e, freeAt)
}

func spanBoundaryLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 32)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		1,
		&doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 1101, 0x8899, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		2,
		&doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3)
	rows := []struct {
		requested uint32
		usable    uint32
	}{{1, 16}}
	for _, sizeClass := range runtimeabi.WorkerSpanHeapV2SizeClasses() {
		rows = append(rows, struct {
			requested uint32
			usable    uint32
		}{uint32(sizeClass), uint32(sizeClass)})
	}
	for index, row := range rows {
		emitDirectAllocateForTest(e, &relocs, row.requested, 16, 0)
		emitLifecycleStatusCheckForTest(
			e,
			runtimeabi.MemoryRuntimeV2StatusOK,
			uint32(10+index),
			&doneJumps,
		)
		emitSpanAllocationRecordCheckForTest(
			e,
			row.usable,
			uint32(20+index),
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
			uint32(30+index),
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
			uint32(40+index),
			&doneJumps,
		)
	}
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootLiveCountOffset,
		0,
		50,
		&doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 51, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitSpanAllocationRecordCheckForTest(
	e *x64.Emitter,
	usable uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitDirectAllocationNonzeroRecordCheckForTest(
		e,
		usable,
		failureCode,
		doneJumps,
	)
}
