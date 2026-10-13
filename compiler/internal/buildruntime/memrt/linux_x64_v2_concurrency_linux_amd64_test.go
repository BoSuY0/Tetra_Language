//go:build linux && amd64

package memrt

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	linuxCloneSyscallForTest = 56
	linuxExitSyscallForTest  = 60
	linuxWait4SyscallForTest = 61

	linuxCloneVMForTest = 0x00000100
	linuxSIGCHLDForTest = 17

	lifecycleSharedStartOffset   = 0
	lifecycleSharedStatus0Offset = 8
	lifecycleSharedHandle0Offset = 16
	lifecycleSharedStatus1Offset = 24
	lifecycleSharedHandle1Offset = 32
	lifecycleSharedBytes         = 4096
	// lifecycleSharedStatusUnset marks a child that died before publishing
	// its status: a second init or a shutdown racing the bootstrap is
	// fatal70 under the successor lifecycle contract.
	lifecycleSharedStatusUnset = 0x7e7e
	lifecycleFatalWaitStatus   = uint32(runtimeabi.MemoryRuntimeV2FatalExitCode) << 8
	lifecycleChildStackBytes   = 64 * 1024
	lifecycleConcurrentRounds  = 100
)

type lifecycleConcurrentScenario uint8

const (
	lifecycleConcurrentInitInit lifecycleConcurrentScenario = iota
	lifecycleConcurrentShutdownShutdown
	lifecycleConcurrentInitShutdown
)

func TestLinuxX64LifecycleCandidateExecutesConcurrentNativeTransitions(
	t *testing.T,
) {
	candidate, err := buildLinuxX64LifecycleCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64LifecycleCandidateObject: %v", err)
	}
	candidate = addLifecycleRootProbeForTest(candidate)
	tests := []struct {
		name     string
		scenario lifecycleConcurrentScenario
	}{
		{"init_init", lifecycleConcurrentInitInit},
		{"shutdown_shutdown", lifecycleConcurrentShutdownShutdown},
		{"init_shutdown", lifecycleConcurrentInitShutdown},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mainObject := lifecycleConcurrentMainForTest(test.scenario)
			path := linkLifecycleConcurrentBinaryForTest(
				t,
				candidate,
				mainObject,
				test.name,
			)
			for round := 0; round < lifecycleConcurrentRounds; round++ {
				runLifecycleConcurrentRoundForTest(t, path, round)
			}
		})
	}
}

func lifecycleConcurrentMainForTest(
	scenario lifecycleConcurrentScenario,
) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 8)
	doneJumps := make([]int, 0, 24)
	e.PushRbx()
	e.PushR12()
	e.PushR13()
	e.PushR14()
	e.PushR15()
	e.SubRspImm32(16)
	e.Emit(0x45, 0x31, 0xe4) // xor r12d, r12d
	e.Emit(0x45, 0x31, 0xed) // xor r13d, r13d
	e.Emit(0x45, 0x31, 0xf6) // xor r14d, r14d

	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.MovR15Rax()

	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 83, &doneJumps)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitLifecycleSharedStatusUnsetForTest(e, lifecycleSharedStatus0Offset)
	emitLifecycleSharedStatusUnsetForTest(e, lifecycleSharedStatus1Offset)
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 84, &doneJumps)
	e.MovR13Rax()
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 85, &doneJumps)
	e.Emit(0x49, 0x89, 0xc6) // mov r14, rax

	child0At := emitLifecycleCloneForTest(e, 13, 86, &doneJumps)
	child1At := emitLifecycleCloneForTest(e, 14, 87, &doneJumps)
	emitLifecycleReleaseChildrenForTest(e)
	fatalAllowed := scenario != lifecycleConcurrentShutdownShutdown
	emitLifecycleWaitChildOrFatalForTest(e, 88, fatalAllowed, &doneJumps)
	emitLifecycleWaitChildOrFatalForTest(e, 89, fatalAllowed, &doneJumps)
	emitLifecycleConcurrentValidationForTest(e, scenario, &doneJumps)
	e.XorEaxEax()

	cleanupAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, cleanupAt)
	}
	e.Emit(0x89, 0xc3) // mov ebx, eax
	emitLifecycleReleaseChildrenIfMappedForTest(e)
	emitLifecycleWaitChildIgnoringErrorsForTest(e)
	emitLifecycleWaitChildIgnoringErrorsForTest(e)
	emitLifecycleMunmapIfMappedForTest(e, 13, lifecycleChildStackBytes)
	emitLifecycleMunmapIfMappedForTest(e, 14, lifecycleChildStackBytes)
	emitLifecycleMunmapIfMappedForTest(e, 12, lifecycleSharedBytes)
	e.Emit(0x89, 0xd8) // mov eax, ebx
	e.AddRspImm32(16)
	e.PopR15()
	e.PopR14()
	e.PopR13()
	e.PopR12()
	e.PopRbx()
	e.Ret()

	child0Target := len(e.Buf)
	patchMemoryRuntimeJump(e, child0At, child0Target)
	emitLifecycleChildForTest(
		e,
		&relocs,
		lifecycleChildOperationForTest(scenario, 0),
		lifecycleSharedStatus0Offset,
		lifecycleSharedHandle0Offset,
	)
	child1Target := len(e.Buf)
	patchMemoryRuntimeJump(e, child1At, child1Target)
	emitLifecycleChildForTest(
		e,
		&relocs,
		lifecycleChildOperationForTest(scenario, 1),
		lifecycleSharedStatus1Offset,
		lifecycleSharedHandle1Offset,
	)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func lifecycleChildOperationForTest(
	scenario lifecycleConcurrentScenario,
	child int,
) string {
	switch scenario {
	case lifecycleConcurrentInitInit:
		return runtimeabi.MemoryRuntimeInitV2Symbol
	case lifecycleConcurrentShutdownShutdown:
		return runtimeabi.MemoryRuntimeShutdownV2Symbol
	case lifecycleConcurrentInitShutdown:
		if child == 0 {
			return runtimeabi.MemoryRuntimeInitV2Symbol
		}
		return runtimeabi.MemoryRuntimeShutdownV2Symbol
	default:
		panic("unknown lifecycle concurrency scenario")
	}
}

func emitLifecycleMmapForTest(e *x64.Emitter, bytes uint32) {
	e.Emit(0x31, 0xff) // xor edi, edi
	e.Emit(0xbe)
	emitLifecycleUint32ForTest(e, bytes)
	e.MovEdxImm32(3)                                 // PROT_READ | PROT_WRITE
	e.MovR10dImm32(0x22)                             // MAP_PRIVATE | MAP_ANONYMOUS
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff) // mov r8, -1
	e.Emit(0x45, 0x31, 0xc9)                         // xor r9d, r9d
	e.MovEaxImm32(linuxSysMmap)
	e.Syscall()
}

func emitLifecycleMmapCheckForTest(
	e *x64.Emitter,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.TestRaxRax()
	ok := e.JgeRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, ok)
}

func emitLifecycleCloneForTest(
	e *x64.Emitter,
	stackRegister int,
	failureCode uint32,
	doneJumps *[]int,
) int {
	switch stackRegister {
	case 13:
		e.Emit(0x4c, 0x89, 0xee) // mov rsi, r13
	case 14:
		e.Emit(0x4c, 0x89, 0xf6) // mov rsi, r14
	default:
		panic("unsupported lifecycle child stack register")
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

func emitLifecycleReleaseChildrenForTest(e *x64.Emitter) {
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.MovR8dImm32(1)
	e.XchgMem32RdiPtrR8d()
}

func emitLifecycleReleaseChildrenIfMappedForTest(e *x64.Emitter) {
	e.Emit(0x4d, 0x85, 0xe4) // test r12, r12
	notMappedAt := e.JzRel32()
	emitLifecycleReleaseChildrenForTest(e)
	patchRuntimeJumpForTest(e, notMappedAt)
}

// emitLifecycleWaitChildForTest reaps one child and requires a clean exit.
func emitLifecycleWaitChildForTest(
	e *x64.Emitter,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitLifecycleWaitChildOrFatalForTest(e, failureCode, false, doneJumps)
}

// emitLifecycleWaitChildOrFatalForTest reaps one child. A clean exit is
// always accepted; when fatalAllowed is set, exit_group(70) from the
// lifecycle gate is accepted too and the child's shared status stays unset.
func emitLifecycleWaitChildOrFatalForTest(
	e *x64.Emitter,
	failureCode uint32,
	fatalAllowed bool,
	doneJumps *[]int,
) {
	emitLifecycleWait4ForTest(e)
	e.TestRaxRax()
	waitReturned := e.JgRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, waitReturned)
	e.Emit(0x83, 0x3c, 0x24, 0x00) // cmp dword [rsp], 0
	childSucceeded := e.JzRel32()
	var childFatal int
	if fatalAllowed {
		e.Emit(0x81, 0x3c, 0x24) // cmp dword [rsp], imm32
		emitLifecycleUint32ForTest(e, lifecycleFatalWaitStatus)
		childFatal = e.JzRel32()
	}
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, childSucceeded)
	if fatalAllowed {
		patchRuntimeJumpForTest(e, childFatal)
	}
}

func emitLifecycleSharedStatusUnsetForTest(e *x64.Emitter, offset int) {
	e.Emit(0x49, 0xc7, 0x44, 0x24, byte(offset)) // mov qword [r12+off], imm32
	emitLifecycleUint32ForTest(e, lifecycleSharedStatusUnset)
}

func emitLifecycleWaitChildIgnoringErrorsForTest(e *x64.Emitter) {
	emitLifecycleWait4ForTest(e)
}

func emitLifecycleWait4ForTest(e *x64.Emitter) {
	e.Emit(0x48, 0xc7, 0xc7, 0xff, 0xff, 0xff, 0xff) // mov rdi, -1
	e.Emit(0x48, 0x89, 0xe6)                         // mov rsi, rsp
	e.XorEdxEdx()
	e.Emit(0x45, 0x31, 0xd2) // xor r10d, r10d
	e.MovEaxImm32(linuxWait4SyscallForTest)
	e.Syscall()
}

func emitLifecycleChildForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	operation string,
	statusOffset int,
	handleOffset int,
) {
	waitAt := len(e.Buf)
	e.Emit(0x41, 0x83, 0x3c, 0x24, 0x00) // cmp dword [r12], 0
	startedAt := e.JnzRel32()
	e.Emit(0xf3, 0x90) // pause
	waitJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, waitJumpAt, waitAt)
	patchRuntimeJumpForTest(e, startedAt)
	if operation == runtimeabi.MemoryRuntimeInitV2Symbol {
		// init(out16): the handle is read back from the out record into rdx.
		emitInitCallForTest(e, relocs)
	} else {
		e.XorEdxEdx()
		emitRuntimeCallForTest(e, relocs, operation)
	}
	e.Emit(0x49, 0x89, 0x44, 0x24, byte(statusOffset)) // mov [r12+off], rax
	e.Emit(0x49, 0x89, 0x54, 0x24, byte(handleOffset)) // mov [r12+off], rdx
	e.Emit(0x31, 0xff)                                 // xor edi, edi
	e.MovEaxImm32(linuxExitSyscallForTest)
	e.Syscall()
	e.Emit(0x0f, 0x0b) // ud2: exit must not return
}

func emitLifecycleConcurrentValidationForTest(
	e *x64.Emitter,
	scenario lifecycleConcurrentScenario,
	doneJumps *[]int,
) {
	switch scenario {
	case lifecycleConcurrentInitInit:
		// Each init either wins (OK with the process handle) or observes the
		// other claim in flight and dies fatal70; the claimant always wins.
		emitLifecycleSharedInitOutcomeCheckForTest(
			e, lifecycleSharedStatus0Offset, lifecycleSharedHandle0Offset, 90, doneJumps,
		)
		emitLifecycleSharedInitOutcomeCheckForTest(
			e, lifecycleSharedStatus1Offset, lifecycleSharedHandle1Offset, 91, doneJumps,
		)
		emitLifecycleSharedAnyOKCheckForTest(e, 92, doneJumps)
		emitLifecycleR15StateCheckForTest(
			e,
			linuxX64MemoryLifecycleActive,
			94,
			doneJumps,
		)
	case lifecycleConcurrentShutdownShutdown:
		// Two shutdowns racing on an UNCLAIMED root both answer
		// NOT_INITIALIZED and neither claims or mutates the root.
		emitLifecycleShutdownPairCheckForTest(e, 95, doneJumps)
		emitLifecycleR15StateCheckForTest(
			e,
			linuxX64MemoryLifecycleUninitialized,
			96,
			doneJumps,
		)
	case lifecycleConcurrentInitShutdown:
		emitLifecycleSharedStatusCheckForTest(e, lifecycleSharedStatus0Offset, 97, doneJumps)
		emitLifecycleSharedHandleCheckForTest(e, lifecycleSharedHandle0Offset, 98, doneJumps)
		emitLifecycleInitShutdownPairCheckForTest(e, 99, doneJumps)
	default:
		panic("unknown lifecycle concurrency scenario")
	}
}

func emitLifecycleSharedStatusCheckForTest(
	e *x64.Emitter,
	offset int,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x8b, 0x44, 0x24, byte(offset)) // mov rax, [r12+off]
	e.CmpRaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusOK))
	matched := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, matched)
}

// emitLifecycleSharedInitOutcomeCheckForTest accepts an unset status (the
// child died fatal70 before publishing) or OK with a valid process handle.
func emitLifecycleSharedInitOutcomeCheckForTest(
	e *x64.Emitter,
	statusOffset int,
	handleOffset int,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x8b, 0x44, 0x24, byte(statusOffset)) // mov rax, [r12+off]
	e.CmpRaxImm32(lifecycleSharedStatusUnset)
	unsetAt := e.JzRel32()
	emitLifecycleSharedStatusCheckForTest(e, statusOffset, failureCode, doneJumps)
	emitLifecycleSharedHandleCheckForTest(e, handleOffset, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, unsetAt)
}

// emitLifecycleSharedAnyOKCheckForTest requires at least one child to have
// published OK: two racing inits can never both die.
func emitLifecycleSharedAnyOKCheckForTest(
	e *x64.Emitter,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x8b, 0x44, 0x24, lifecycleSharedStatus0Offset)
	e.CmpRaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusOK))
	firstOKAt := e.JzRel32()
	e.Emit(0x49, 0x8b, 0x44, 0x24, lifecycleSharedStatus1Offset)
	e.CmpRaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusOK))
	secondOKAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, firstOKAt)
	patchRuntimeJumpForTest(e, secondOKAt)
}

func emitLifecycleSharedHandleCheckForTest(
	e *x64.Emitter,
	offset int,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x8b, 0x54, 0x24, byte(offset)) // mov rdx, [r12+off]
	emitLifecycleReturnedHandleCheckForTest(e, failureCode, doneJumps)
}

func emitLifecycleShutdownPairCheckForTest(
	e *x64.Emitter,
	failureCode uint32,
	doneJumps *[]int,
) {
	for _, offset := range []int{lifecycleSharedStatus0Offset, lifecycleSharedStatus1Offset} {
		e.Emit(0x49, 0x8b, 0x44, 0x24, byte(offset)) // mov rax, [r12+off]
		e.CmpRaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusNotInitialized))
		matchedAt := e.JzRel32()
		emitLifecycleFailureForTest(e, failureCode, doneJumps)
		patchRuntimeJumpForTest(e, matchedAt)
	}
}

func emitLifecycleInitShutdownPairCheckForTest(
	e *x64.Emitter,
	failureCode uint32,
	doneJumps *[]int,
) {
	// The shutdown child answers NOT_INITIALIZED before the claim or dies
	// fatal70 once the claim is visible (status stays unset): a direct
	// shutdown never completes against a claimed root, so the init child's
	// ACTIVE root always survives.
	e.Emit(0x49, 0x8b, 0x44, 0x24, lifecycleSharedStatus1Offset)
	e.CmpRaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusNotInitialized))
	notInitializedAt := e.JzRel32()
	e.CmpRaxImm32(lifecycleSharedStatusUnset)
	unsetAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)

	notInitializedTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, notInitializedAt, notInitializedTarget)
	patchMemoryRuntimeJump(e, unsetAt, notInitializedTarget)
	emitLifecycleR15StateCheckForTest(
		e,
		linuxX64MemoryLifecycleActive,
		failureCode,
		doneJumps,
	)
}

func emitLifecycleR15StateCheckForTest(
	e *x64.Emitter,
	state uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(
		0x41, 0x83, 0x7f, linuxX64MemoryRootStateOffset, byte(state),
	) // cmp dword [r15+state], state
	matched := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, matched)
}

func emitLifecycleMunmapIfMappedForTest(
	e *x64.Emitter,
	register int,
	bytes uint32,
) {
	switch register {
	case 12:
		e.Emit(0x4d, 0x85, 0xe4) // test r12, r12
	case 13:
		e.Emit(0x4d, 0x85, 0xed) // test r13, r13
	case 14:
		e.Emit(0x4d, 0x85, 0xf6) // test r14, r14
	default:
		panic("unsupported lifecycle mapping register")
	}
	notMappedAt := e.JzRel32()
	switch register {
	case 12:
		e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	case 13:
		e.Emit(0x4c, 0x89, 0xef) // mov rdi, r13
	case 14:
		e.Emit(0x4c, 0x89, 0xf7) // mov rdi, r14
	}
	e.Emit(0xbe)
	emitLifecycleUint32ForTest(e, bytes)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	patchRuntimeJumpForTest(e, notMappedAt)
}

func emitLifecycleUint32ForTest(e *x64.Emitter, value uint32) {
	e.Emit(
		byte(value),
		byte(value>>8),
		byte(value>>16),
		byte(value>>24),
	)
}

func linkLifecycleConcurrentBinaryForTest(
	t *testing.T,
	candidate *tobj.Object,
	mainObject *tobj.Object,
	name string,
) string {
	t.Helper()
	image, err := linker.LinkLinuxX64(
		[]*tobj.Object{mainObject, candidate},
		"main",
	)
	if err != nil {
		t.Fatalf("LinkLinuxX64: %v", err)
	}
	path := filepath.Join(t.TempDir(), "memrt-concurrent-"+name)
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatalf("WriteELF64LinuxX64: %v", err)
	}
	return path
}

func runLifecycleConcurrentRoundForTest(t *testing.T, path string, round int) string {
	t.Helper()
	var output bytes.Buffer
	command := exec.Command(path)
	command.Stdout = &output
	command.Stderr = &output
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := command.Start(); err != nil {
		t.Fatalf("round %d start: %v", round, err)
	}
	done := make(chan error, 1)
	go func() {
		done <- command.Wait()
	}()
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("round %d failed: %v; output=%q", round, err, output.String())
		}
	case <-timer.C:
		_ = syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
		<-done
		t.Fatalf("round %d exceeded native lifecycle timeout", round)
	}
	return output.String()
}
