//go:build linux && amd64

package memrt

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// Successor teardown retry proofs (memory_shutdown retry_policy).
//
// The exit coordinator runs on the main thread. A cloned responder thread
// owns a seccomp user-notification listener for the munmap of one plan
// arena: it answers EIO a fixed number of times, then lets the real munmap
// continue. The provider must retry the same row in place, count every
// failure in pre_retry_count, reach SEALED_NONE1 and leave the arena
// address free. Endless EIO exhausts the 64-failure budget and is fatal70
// (MEMRT2013). While the main thread is parked inside the notified munmap,
// ordinary entry points answer SHUT_DOWN from the lifecycle gate.

type shutdownArenaFaultForTest struct {
	name       string
	rootOffset int32
	bytes      uint32
}

func shutdownArenaFaultsForTest() []shutdownArenaFaultForTest {
	return []shutdownArenaFaultForTest{
		{"domain", linuxX64MemoryRootDomainArenaOffset, linuxX64MemoryDomainArenaBytes},
		{"span", linuxX64MemoryRootSpanBlockArenaOffset, linuxX64MemorySpanBlockArenaBytes},
		{"page_map", linuxX64MemoryRootPageMapArenaOffset, linuxX64MemoryPageMapArenaBytes},
		{"direct", linuxX64MemoryRootDirectMetadataOffset, linuxX64MemoryDirectMetadataArenaBytes},
	}
}

// shutdownRetryScenarioForTest configures the responder thread.
type shutdownRetryScenarioForTest struct {
	// eioCount is how many notifications are answered with EIO before the
	// munmap is allowed to continue.
	eioCount uint32
	// probeGate makes the responder call ordinary entry points while the
	// main thread is parked inside the notified munmap.
	probeGate bool
	// endless never lets the munmap continue: the provider must exit
	// fatally, so the main object does not expect to return.
	endless bool
}

const (
	shutdownRetryTransientEIOs = 3
	shutdownRetryEndlessEIOs   = linuxX64MemoryLifecycleRetryMax + 8
)

func TestLinuxX64ExitRetriesTransientUnmapFailure(t *testing.T) {
	scenario := shutdownRetryScenarioForTest{eioCount: shutdownRetryTransientEIOs}
	for _, requested := range []uint32{17, 4097, 32769, 1024*1024 + 1} {
		for _, fault := range shutdownArenaFaultsForTest() {
			if fault.name == "span" && uint64(requested) > runtimeabi.WorkerSpanHeapV2SpanMaxBytes {
				continue // Direct allocations do not create the span arena.
			}
			if fault.name == "domain" && requested != 17 {
				continue // The domain arena does not depend on the allocation.
			}
			t.Run(fmt.Sprintf("%d/fault=%s", requested, fault.name), func(t *testing.T) {
				runShutdownRetryProbeForTest(t, scenario, requested, fault)
			})
		}
	}
}

func TestLinuxX64ExitEndlessUnmapFailureIsFatal(t *testing.T) {
	scenario := shutdownRetryScenarioForTest{
		eioCount: shutdownRetryEndlessEIOs, endless: true,
	}
	provider, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	fault := shutdownArenaFaultsForTest()[2]
	path := linkLifecycleConcurrentBinaryForTest(
		t, addLifecycleAuthorityProbeForTest(addLifecycleRootProbeForTest(provider)),
		shutdownRetryObjectForTest(scenario, 17, fault), "shutdown-retry-endless",
	)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	started := time.Now()
	output, runErr := exec.CommandContext(ctx, path).CombinedOutput()
	t.Logf("endless run took %s", time.Since(started))
	var exitErr *exec.ExitError
	if !errors.As(runErr, &exitErr) ||
		exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
		t.Fatalf("endless unmap failure run = %v, output=%q", runErr, output)
	}
	if string(output) != runtimeabi.MemoryRuntimeV2LifecycleTeardownFatalMessage {
		t.Fatalf("endless unmap failure output = %q", output)
	}
}

func TestLinuxX64OrdinaryCallsDuringTeardownAreShutDown(t *testing.T) {
	scenario := shutdownRetryScenarioForTest{eioCount: 1, probeGate: true}
	for _, fault := range shutdownArenaFaultsForTest() {
		t.Run(fault.name, func(t *testing.T) {
			runShutdownRetryProbeForTest(t, scenario, 17, fault)
		})
	}
}

func runShutdownRetryProbeForTest(
	t *testing.T,
	scenario shutdownRetryScenarioForTest,
	requested uint32,
	fault shutdownArenaFaultForTest,
) {
	t.Helper()
	provider, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	runWorkerNativeMainForTest(
		t, addLifecycleAuthorityProbeForTest(addLifecycleRootProbeForTest(provider)),
		shutdownRetryObjectForTest(scenario, requested, fault), "shutdown-retry",
	)
}

// Responder frame layout on the child stack: seccomp_notif (80 bytes),
// seccomp_notif_resp (24 bytes), pollfd (8 bytes).
const (
	shutdownRetryChildFrameBytes = 128
	shutdownRetryNotifOffset     = 0
	shutdownRetryNotifBytes      = 80
	shutdownRetryRespOffset      = 80
	shutdownRetryPollOffset      = 104
	shutdownRetryPollTimeoutMS   = 3_000

	linuxSysPollForTest    = 7
	linuxSysIoctlForTest   = 16
	linuxSysSeccompForTest = 317
	linuxCloneFilesForTest = 0x00000400

	seccompSetModeFilterForTest      = 1
	seccompFilterFlagNewListener     = 1 << 3
	seccompRetUserNotifForTest       = 0x7fc00000
	seccompIoctlNotifRecvForTest     = 0xc0502100
	seccompIoctlNotifSendForTest     = 0xc0182101
	seccompUserNotifFlagContinueTest = 1
	linuxEIOForTest                  = 5
)

// shutdownRetryObjectForTest builds the native main: a full lifecycle with
// a bound REQUEST owner, one closed child domain, one worker and two
// allocations of different classes, all released before the exit. The
// responder thread is cloned after the listener exists (CLONE_FILES shares
// the descriptor). Register roles: r12 root, r13 arena address, r14 child
// stack (word 0 holds the listener fd), rbx worker TLS.
func shutdownRetryObjectForTest(
	scenario shutdownRetryScenarioForTest,
	requested uint32,
	fault shutdownArenaFaultForTest,
) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 32)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(64)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax: provider root
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &doneJumps)
	emitDomainBindRequestOwnerForTest(e, &relocs)
	// The domain arena stays mapped after the child closes, so domain
	// teardown is exercised even though no domain is live at exit.
	emitDomainOpenImmediateForTest(
		e, &relocs, runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainRequestV2, runtimeabi.MemoryDomainOwnerRequestV2,
		6200, runtimeabi.MemoryDomainBudgetRequestV2)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 16, &doneJumps)
	e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 17, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 6201, 0x9292, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 2, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx: worker TLS
	emitDirectAllocateForTest(e, &relocs, requested, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 3, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)       // mov r13, [rsp]: first payload
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08) // mov r14, [rsp+8]: first token
	// Keep the first allocation live while making a different class or
	// extent, so teardown visits several metadata rows.
	companionRequested := uint32(17)
	if requested == 17 {
		companionRequested = 4097
	} else if uint64(requested) > runtimeabi.WorkerSpanHeapV2SpanMaxBytes {
		companionRequested = 32769
		if requested == companionRequested {
			companionRequested = 1024*1024 + 1
		}
	}
	e.Emit(0x4d, 0x89, 0xef)             // mov r15, r13
	e.Emit(0x4c, 0x89, 0x74, 0x24, 0x28) // mov [rsp+40], r14
	emitDirectAllocateForTest(e, &relocs, companionRequested, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 18, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 19, &doneJumps)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 20, &doneJumps)
	e.Emit(0x4d, 0x89, 0xfd)             // mov r13, r15
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x28) // mov r14, [rsp+40]
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 4, &doneJumps)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 5, &doneJumps)
	e.Emit(0x48, 0x89, 0xdf) // mov rdi, rbx
	e.MovEsiImm32(uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 6, &doneJumps)
	emitDomainUnbindForgedOwnersForTest(e, &relocs)

	// The faulted arena must exist before the plan is frozen.
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.MovRaxFromRdiDisp(fault.rootOffset)
	e.TestRaxRax()
	arenaExistsAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, 27, &doneJumps)
	patchRuntimeJumpForTest(e, arenaExistsAt)
	e.Emit(0x49, 0x89, 0xc5) // mov r13, rax: arena address

	// Child stack first: word 0 carries the listener fd to the responder.
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 7, &doneJumps)
	e.Emit(0x49, 0x89, 0xc6) // mov r14, rax
	emitShutdownRetryNotifyFilterForTest(e, fault.bytes, &doneJumps)
	e.Emit(0x49, 0x89, 0x06) // mov [r14], rax: listener fd
	childAt := emitShutdownRetryCloneForTest(e, 8, &doneJumps)

	emitLifecycleExitCallForTest(e, &relocs)
	if scenario.endless {
		// The provider exits fatally inside the call; returning is a failure.
		emitLifecycleFailureForTest(e, 11, &doneJumps)
	} else {
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 11, &doneJumps)
		emitLifecycleSealedCheckForTest(e, &relocs, 12, &doneJumps)
		emitShutdownRetryPreRetryCountCheckForTest(e, &relocs, scenario.eioCount, 13, &doneJumps)
		emitLifecycleWaitChildForTest(e, 9, &doneJumps)
		// The arena address is free again: NOREPLACE proves the retried
		// munmap really released the storage. One page avoids the filter.
		e.Emit(0x4c, 0x89, 0xef) // mov rdi, r13
		e.MovEsiImm32(4096)
		e.MovEdxImm32(3)
		e.MovR10dImm32(0x100022) // MAP_FIXED_NOREPLACE | PRIVATE | ANONYMOUS
		e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff)
		e.Emit(0x45, 0x31, 0xc9)
		e.MovEaxImm32(linuxSysMmap)
		e.Syscall()
		e.Emit(0x4c, 0x39, 0xe8) // cmp rax, r13
		mappedAt := e.JzRel32()
		emitLifecycleFailureForTest(e, 10, &doneJumps)
		patchRuntimeJumpForTest(e, mappedAt)
		e.MovRdiRax()
		e.MovEsiImm32(4096)
		e.MovEaxImm32(linuxSysMunmap)
		e.Syscall()
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 14, &doneJumps)
		e.Emit(0x41, 0x8b, 0x3e) // mov edi, [r14]
		e.MovEaxImm32(linuxSysClose)
		e.Syscall()
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 15, &doneJumps)
		e.Emit(0x4c, 0x89, 0xf7) // mov rdi, r14
		e.MovEsiImm32(lifecycleChildStackBytes)
		e.MovEaxImm32(linuxSysMunmap)
		e.Syscall()
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 21, &doneJumps)
	}
	e.XorEaxEax()
	doneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, doneAt)
	}
	e.AddRspImm32(64)
	emitWorkerTestRestoreAndReturn(e)

	patchMemoryRuntimeJump(e, childAt, len(e.Buf))
	emitShutdownRetryResponderForTest(e, &relocs, scenario)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

// emitShutdownRetryPreRetryCountCheckForTest reads pre_retry_count through
// the authority probe (the root is gone) and requires it to equal want.
func emitShutdownRetryPreRetryCountCheckForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	want uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitRuntimeCallForTest(e, relocs, lifecycleAuthorityProbeSymbolForTest)
	e.Emit(0x8b, 0x80) // mov eax, [rax+disp32]
	emitRootDisp32ForTest(e, int(linuxX64MemoryLifecycleAuthorityPreRetryCountOffset))
	e.CmpRaxImm32(int32(want))
	okAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, okAt)
}

// emitShutdownRetryCloneForTest clones the responder thread sharing memory
// and the descriptor table; its stack is the mapping at r14. Returns the
// jump taken by the child (rax == 0).
func emitShutdownRetryCloneForTest(e *x64.Emitter, failureCode uint32, doneJumps *[]int) int {
	e.Emit(0x4c, 0x89, 0xf6) // mov rsi, r14
	e.AddRsiImm32(lifecycleChildStackBytes)
	e.MovEdiImm32(linuxCloneVMForTest | linuxCloneFilesForTest | linuxSIGCHLDForTest)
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

// emitShutdownRetryNotifyFilterForTest installs a seccomp filter with a
// user-notification listener for munmap(r13, bytes): both address halves and
// the length must match; everything else is allowed. rax = listener fd.
// seccomp_data: nr at 0, args[0] at 16 (low 32 at 16, high 32 at 20),
// args[1] at 24.
func emitShutdownRetryNotifyFilterForTest(
	e *x64.Emitter, bytes uint32, doneJumps *[]int,
) {
	filters := []uint64{
		0x20,
		uint64(linuxSysMunmap)<<32 | 7<<24 | 0x15,
		uint64(16)<<32 | 0x20,
		5<<24 | 0x15, // Address low 32 patched below.
		uint64(20)<<32 | 0x20,
		3<<24 | 0x15, // Address high 32 patched below.
		uint64(24)<<32 | 0x20,
		uint64(bytes)<<32 | 1<<24 | 0x15,
		uint64(seccompRetUserNotifForTest)<<32 | 0x06,
		uint64(0x7fff0000)<<32 | 0x06, // SECCOMP_RET_ALLOW
	}
	e.SubRspImm32(96)
	for i, filter := range filters {
		emitDomainStoreRspQwordForTest(e, byte(i*8), filter)
	}
	e.Emit(0x4c, 0x89, 0xe8)       // mov rax, r13
	e.Emit(0x89, 0x44, 0x24, 0x1c) // mov [rsp+28], eax: low 32
	e.Emit(0x48, 0xc1, 0xe8, 0x20) // shr rax, 32
	e.Emit(0x89, 0x44, 0x24, 0x2c) // mov [rsp+44], eax: high 32
	emitDomainStoreRspQwordForTest(e, 80, uint64(len(filters)))
	e.Emit(0x48, 0x89, 0xe0)             // mov rax, rsp
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x58) // mov [rsp+88], rax
	e.MovEdiImm32(38)                    // PR_SET_NO_NEW_PRIVS
	e.MovEsiImm32(1)
	e.XorEdxEdx()
	e.MovR10dImm32(0)
	e.MovR8dImm32(0)
	e.MovEaxImm32(157)
	e.Syscall()
	e.TestRaxRax()
	privsAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 28, doneJumps)
	patchRuntimeJumpForTest(e, privsAt)
	e.MovEdiImm32(seccompSetModeFilterForTest)
	e.MovEsiImm32(seccompFilterFlagNewListener)
	e.Emit(0x48, 0x8d, 0x54, 0x24, 0x50) // lea rdx, [rsp+80]
	e.MovEaxImm32(linuxSysSeccompForTest)
	e.Syscall()
	e.TestRaxRax()
	listenerAt := e.JgeRel32()
	emitLifecycleFailureForTest(e, 29, doneJumps)
	patchRuntimeJumpForTest(e, listenerAt)
	e.AddRspImm32(96)
}

// emitShutdownRetryResponderForTest is the responder thread body. It
// receives every notification for the faulted munmap, answers EIO
// eioCount times, then CONTINUE, and exits 0. Each wait is bounded by
// poll so a missing notification fails instead of hanging. Exit codes:
// 31 poll, 32 recv, 33 send, 40.. gate probes.
func emitShutdownRetryResponderForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	scenario shutdownRetryScenarioForTest,
) {
	childJumps := make([]int, 0, 16)
	e.SubRspImm32(shutdownRetryChildFrameBytes)
	e.Emit(0x45, 0x31, 0xff) // xor r15d, r15d: answered notifications
	loopAt := len(e.Buf)
	for offset := 0; offset < shutdownRetryNotifBytes; offset += 8 {
		e.Emit(0x48, 0xc7, 0x44, 0x24, byte(shutdownRetryNotifOffset+offset), 0, 0, 0, 0)
	}
	// poll({fd, POLLIN}, 1, timeout) == 1
	e.Emit(0x41, 0x8b, 0x06)                                              // mov eax, [r14]
	e.Emit(0x89, 0x44, 0x24, byte(shutdownRetryPollOffset))               // mov [rsp+poll], eax
	e.Emit(0xc7, 0x44, 0x24, byte(shutdownRetryPollOffset+4), 1, 0, 0, 0) // POLLIN
	e.Emit(0x48, 0x8d, 0x7c, 0x24, byte(shutdownRetryPollOffset))         // lea rdi, [rsp+poll]
	e.MovEsiImm32(1)
	e.MovEdxImm32(shutdownRetryPollTimeoutMS)
	e.MovEaxImm32(linuxSysPollForTest)
	e.Syscall()
	e.CmpRaxImm32(1)
	polledAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 31, &childJumps)
	patchRuntimeJumpForTest(e, polledAt)
	// ioctl(fd, SECCOMP_IOCTL_NOTIF_RECV, &notif) == 0
	e.Emit(0x41, 0x8b, 0x3e) // mov edi, [r14]
	e.MovEsiImm32(seccompIoctlNotifRecvForTest)
	e.Emit(0x48, 0x8d, 0x54, 0x24, byte(shutdownRetryNotifOffset)) // lea rdx, [rsp+notif]
	e.MovEaxImm32(linuxSysIoctlForTest)
	e.Syscall()
	e.TestRaxRax()
	receivedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 32, &childJumps)
	patchRuntimeJumpForTest(e, receivedAt)
	e.Emit(0x4c, 0x8b, 0x6c, 0x24, byte(shutdownRetryNotifOffset)) // mov r13, [rsp]: id
	e.Emit(0x49, 0xff, 0xc7)                                       // inc r15
	if scenario.probeGate {
		emitShutdownRetryGateProbesForTest(e, relocs, &childJumps)
	}
	// Response: id, val 0, then EIO while r15 <= eioCount, else CONTINUE.
	e.Emit(0x4c, 0x89, 0x6c, 0x24, byte(shutdownRetryRespOffset))               // mov [rsp+resp], r13
	e.Emit(0x48, 0xc7, 0x44, 0x24, byte(shutdownRetryRespOffset+8), 0, 0, 0, 0) // val = 0
	e.Emit(0x49, 0x81, 0xff)                                                    // cmp r15, imm32
	emitWorkerUint32ForTest(e, scenario.eioCount)
	continueAt := e.JaRel32()
	e.Emit(0xc7, 0x44, 0x24, byte(shutdownRetryRespOffset+16)) // error = -EIO
	emitWorkerUint32ForTest(e, 0xffffffff-linuxEIOForTest+1)
	e.Emit(0xc7, 0x44, 0x24, byte(shutdownRetryRespOffset+20), 0, 0, 0, 0) // flags = 0
	sendAt := e.JmpRel32()
	patchRuntimeJumpForTest(e, continueAt)
	e.Emit(0xc7, 0x44, 0x24, byte(shutdownRetryRespOffset+16), 0, 0, 0, 0) // error = 0
	e.Emit(0xc7, 0x44, 0x24, byte(shutdownRetryRespOffset+20))             // flags
	emitWorkerUint32ForTest(e, seccompUserNotifFlagContinueTest)
	patchRuntimeJumpForTest(e, sendAt)
	// ioctl(fd, SECCOMP_IOCTL_NOTIF_SEND, &resp) == 0
	e.Emit(0x41, 0x8b, 0x3e) // mov edi, [r14]
	e.MovEsiImm32(seccompIoctlNotifSendForTest)
	e.Emit(0x48, 0x8d, 0x54, 0x24, byte(shutdownRetryRespOffset)) // lea rdx, [rsp+resp]
	e.MovEaxImm32(linuxSysIoctlForTest)
	e.Syscall()
	e.TestRaxRax()
	sentAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 33, &childJumps)
	patchRuntimeJumpForTest(e, sentAt)
	e.Emit(0x49, 0x81, 0xff) // cmp r15, imm32
	emitWorkerUint32ForTest(e, scenario.eioCount)
	e.Emit(0x0f, 0x86, 0, 0, 0, 0) // jbe rel32
	patchMemoryRuntimeJump(e, len(e.Buf)-4, loopAt)
	e.XorEaxEax()
	doneAt := len(e.Buf)
	for _, jump := range childJumps {
		patchMemoryRuntimeJump(e, jump, doneAt)
	}
	e.MovEdiEax()
	e.MovEaxImm32(linuxExitSyscallForTest)
	e.Syscall()
	e.Emit(0x0f, 0x0b)
}

// emitShutdownRetryGateProbesForTest calls ordinary entry points from the
// responder while the main thread is parked inside the teardown munmap.
// The authority reads TEARDOWN_MEMRT1, so each one must answer SHUT_DOWN
// before touching any provider state.
func emitShutdownRetryGateProbesForTest(
	e *x64.Emitter, relocs *[]tobj.Reloc, jumps *[]int,
) {
	emitInitCallForTest(e, relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusShutDown, 40, jumps)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeTrimV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusShutDown, 41, jumps)
	emitWorkerAttachForTest(e, relocs, 6202, 0x9393, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusShutDown, 42, jumps)
	emitDirectAllocateForTest(e, relocs, 17, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusShutDown, 43, jumps)
	e.MovEdiImm32(0)
	e.MovEsiImm32(0)
	e.MovEdxImm32(0)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeTelemetrySnapshotV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusShutDown, 44, jumps)
}
