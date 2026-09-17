//go:build linux && amd64

package memrt

import (
	"os/exec"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64LifecycleInitAbortSealsAuthority(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	candidate := addLifecycleAuthorityProbeForTest(addLifecycleRootProbeForTest(full))
	runWorkerNativeMainForTest(
		t, candidate, lifecycleInitAbortObjectForTest(), "lifecycle-init-abort",
	)
}

func TestLinuxX64LifecycleAuthorityViolationIsFatal(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(full),
		lifecycleAuthorityViolationObjectForTest(),
		"lifecycle-authority-fatal",
	)
	output, runErr := exec.Command(path).CombinedOutput()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
		t.Fatalf("fatal run = %v, output=%q", runErr, output)
	}
	want, _ := runtimeabi.MemoryRuntimeV2LifecycleFatalMessage(
		runtimeabi.MemoryRuntimeV2LifecycleAuthorityFatalDiagnosticCode,
	)
	if string(output) != want {
		t.Fatalf("fatal output = %q, want %q", output, want)
	}
}

// emitLifecycleR13QwordCheckForTest compares [r13+offset] with want.
func emitLifecycleR13QwordCheckForTest(
	e *x64.Emitter,
	offset int,
	want uint64,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x8b, 0x85) // mov rax, [r13+disp32]
	emitRootDisp32ForTest(e, offset)
	e.Emit(0x48, 0xb9) // movabs rcx, want
	emitWorkerUint64ForTest(e, want)
	e.Emit(0x48, 0x39, 0xc8) // cmp rax, rcx
	ok := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, ok)
}

// emitLifecycleR13DwordCheckForTest compares dword [r13+offset] with want.
func emitLifecycleR13DwordCheckForTest(
	e *x64.Emitter,
	offset int,
	want uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x41, 0x8b, 0x85) // mov eax, [r13+disp32]
	emitRootDisp32ForTest(e, offset)
	e.Emit(0x3d) // cmp eax, imm32
	emitRootDisp32ForTest(e, int(want))
	ok := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, ok)
}

func emitLifecycleTrimCallForTest(e *x64.Emitter, relocs *[]tobj.Reloc) {
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeTrimV2Symbol)
}

// lifecycleInitAbortObjectForTest drives init into the allocator-authority
// arena mmap failure and checks the INIT_ABORTED terminal authority state.
func lifecycleInitAbortObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 8)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, lifecycleAuthorityProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc5)                   // mov r13, rax
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0x00, 0x00) // test rax, 4095
	aligned := e.JzRel32()
	emitLifecycleFailureForTest(e, 140, &doneJumps)
	patchRuntimeJumpForTest(e, aligned)
	emitLifecycleR13QwordCheckForTest(
		e,
		linuxX64MemoryLifecycleAuthorityControlOffset,
		linuxX64MemoryLifecycleControlUnclaimed,
		141,
		&doneJumps,
	)
	emitLifecycleTrimCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusNotInitialized, 142, &doneJumps,
	)
	e.Emit(0x48, 0xc7, 0x04, 0x24, 0, 0, 0, 0)       // rlim_cur = 0
	e.Emit(0x48, 0xc7, 0x44, 0x24, 0x08, 0, 0, 0, 0) // rlim_max = 0
	e.MovEdiImm32(linuxRLimitASForTest)
	e.Emit(0x48, 0x89, 0xe6) // mov rsi, rsp
	e.MovEaxImm32(linuxSetrlimitSyscallForTest)
	e.Syscall()
	e.TestRaxRax()
	limitSetAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 143, &doneJumps)
	patchRuntimeJumpForTest(e, limitSetAt)
	emitInitCallForTest(e, &relocs)
	const packedENOMEM = uint64(12)<<32 |
		uint64(runtimeabi.MemoryRuntimeV2StatusOSError)
	emitWorkerPackedStatusCheckForTest(e, packedENOMEM, 144, &doneJumps)
	e.Emit(0x48, 0x85, 0xd2) // test rdx, rdx
	zeroHandle := e.JzRel32()
	emitLifecycleFailureForTest(e, 145, &doneJumps)
	patchRuntimeJumpForTest(e, zeroHandle)
	emitLifecycleStateCheckForTest(e, linuxX64MemoryLifecycleUninitialized, 146, &doneJumps)
	emitLifecycleR13QwordCheckForTest(
		e,
		linuxX64MemoryLifecycleAuthorityControlOffset,
		linuxX64MemoryLifecycleControlInitAborted,
		147,
		&doneJumps,
	)
	emitLifecycleR13DwordCheckForTest(
		e,
		linuxX64MemoryLifecycleAuthorityLastStatusOffset,
		uint32(runtimeabi.MemoryRuntimeV2StatusOSError),
		148,
		&doneJumps,
	)
	emitLifecycleR13DwordCheckForTest(
		e, linuxX64MemoryLifecycleAuthorityExternalErrnoOffset, 12, 149, &doneJumps,
	)
	emitLifecycleR13DwordCheckForTest(
		e,
		linuxX64MemoryLifecycleAuthorityProfileOffset,
		linuxX64MemoryLifecycleProfileStandalone,
		150,
		&doneJumps,
	)
	e.MovEaxImm32(linuxSysGettid)
	e.Syscall()
	e.Emit(0x89, 0xc1)       // mov ecx, eax
	e.Emit(0x41, 0x8b, 0x85) // mov eax, [r13+main_tid]
	emitRootDisp32ForTest(e, linuxX64MemoryLifecycleAuthorityMainTIDOffset)
	e.Emit(0x39, 0xc8) // cmp eax, ecx
	tidMatched := e.JzRel32()
	emitLifecycleFailureForTest(e, 151, &doneJumps)
	patchRuntimeJumpForTest(e, tidMatched)
	emitLifecycleR13QwordCheckForTest(
		e,
		linuxX64MemoryLifecycleAuthorityRootGenerationOffset,
		linuxX64MemoryLifecycleAuthorityRootGenerationInitial,
		152,
		&doneJumps,
	)
	e.Emit(0x49, 0x8d, 0x8d) // lea rcx, [r13+mutable]
	emitRootDisp32ForTest(e, linuxX64MemoryLifecycleMutableOffset)
	e.Emit(0x49, 0x8b, 0x85) // mov rax, [r13+storage_base]
	emitRootDisp32ForTest(e, linuxX64MemoryLifecycleAuthorityStorageBaseOffset)
	e.Emit(0x48, 0x39, 0xc8) // cmp rax, rcx
	baseMatched := e.JzRel32()
	emitLifecycleFailureForTest(e, 153, &doneJumps)
	patchRuntimeJumpForTest(e, baseMatched)
	emitLifecycleR13QwordCheckForTest(
		e,
		linuxX64MemoryLifecycleAuthorityStorageBytesOffset,
		linuxX64MemoryLifecycleMutableBytes,
		154,
		&doneJumps,
	)
	emitLifecycleR13QwordCheckForTest(
		e, linuxX64MemoryLifecycleAuthorityKernelHandleOffset, 0, 155, &doneJumps,
	)

	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusShutDown, 156, &doneJumps)
	e.Emit(0x48, 0x85, 0xd2) // test rdx, rdx
	zeroRetry := e.JzRel32()
	emitLifecycleFailureForTest(e, 157, &doneJumps)
	patchRuntimeJumpForTest(e, zeroRetry)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusShutDown, 158, &doneJumps)
	emitLifecycleTrimCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusShutDown, 159, &doneJumps)
	emitLifecycleStateCheckForTest(e, linuxX64MemoryLifecycleUninitialized, 160, &doneJumps)
	emitLifecycleR13QwordCheckForTest(
		e,
		linuxX64MemoryLifecycleAuthorityControlOffset,
		linuxX64MemoryLifecycleControlInitAborted,
		161,
		&doneJumps,
	)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

// lifecycleAuthorityViolationObjectForTest corrupts the authority control
// after init and expects the next gated entry to exit fatally.
func lifecycleAuthorityViolationObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 4)
	doneJumps := make([]int, 0, 4)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 170, &doneJumps)
	emitRootLoadRaxForTest(e, linuxX64MemoryRootLifecycleAuthorityPtrOffset)
	// mov qword [rax], ACTIVE tuple with generation 2 (reserved-free, but
	// unknown to the gate): the entry contract requires fatal70.
	e.Emit(0x48, 0xc7, 0x00)
	emitRootDisp32ForTest(e, int(
		linuxX64MemoryLifecycleStateAuthorityActive|
			uint64(2)<<linuxX64MemoryLifecycleAuthorityGenerationShift,
	))
	emitLifecycleTrimCallForTest(e, &relocs)
	emitLifecycleFailureForTest(e, 171, &doneJumps)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}
