//go:build linux && amd64

package memrt

import (
	"bytes"
	"errors"
	"os/exec"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64WorkerTLSControlUsesCompleteWordCAS(t *testing.T) {
	candidate, err := buildLinuxX64WorkerCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64WorkerCandidateObject: %v", err)
	}
	if !bytes.Contains(candidate.Code, []byte{0xf0, 0x4c, 0x0f, 0xb1, 0x07}) {
		t.Fatal("worker candidate has no locked complete-word control CAS")
	}
	// Only the worker entries are scanned: the object also carries the private
	// remote drain, whose single-consumer lane tail exchange is a queue
	// operation and never touches a worker control word.
	for _, name := range []string{
		runtimeabi.MemoryRuntimeWorkerAttachV2Symbol,
		runtimeabi.MemoryRuntimeWorkerDetachV2Symbol,
	} {
		body := workerSymbolBodyForTest(t, candidate, name)
		if bytes.Contains(body, []byte{0x4c, 0x87, 0x07}) {
			t.Fatalf("%s still emits unconditional 64-bit control exchange", name)
		}
	}
}

// workerSymbolBodyForTest returns the code of one symbol, ending at the next
// symbol that starts after it.
func workerSymbolBodyForTest(
	t *testing.T,
	object *tobj.Object,
	name string,
) []byte {
	t.Helper()
	start := -1
	for _, symbol := range object.Symbols {
		if symbol.Section == tobj.SymbolSectionCodeV1 && symbol.Name == name {
			start = int(symbol.Offset)
		}
	}
	if start < 0 {
		t.Fatalf("worker candidate has no %s symbol", name)
	}
	end := len(object.Code)
	for _, symbol := range object.Symbols {
		if symbol.Section != tobj.SymbolSectionCodeV1 {
			continue
		}
		if offset := int(symbol.Offset); offset > start && offset < end {
			end = offset
		}
	}
	return object.Code[start:end]
}

func TestLinuxX64WorkerTLSControlRejectsReservedBitsBeforeSlotRead(t *testing.T) {
	candidate := workerNativeCandidateForTest(t)
	mainObject := workerTLSReservedControlFatalObjectForTest()
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		candidate,
		mainObject,
		"tls-control-reserved-bits",
	)
	output, runErr := exec.Command(path).CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(runErr, &exitErr) ||
		exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
		t.Fatalf("reserved-bit corruption run = %v, output=%q", runErr, output)
	}
	want, _ := runtimeabi.MemoryRuntimeV2FatalMessage("MEMRT2008")
	if string(output) != want {
		t.Fatalf("reserved-bit corruption output = %q, want %q", output, want)
	}
}

func TestLinuxX64DetachedOwnerRoutesRemainTrimable(t *testing.T) {
	candidate, err := buildLinuxX64TrimCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64TrimCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		detachedOwnerTrimDropLifecycleObjectForTest(),
		"tls-control-detached-owner-trim-drop",
	)
}

func TestLinuxX64WorkerActivationRollbackRetiresPreparedCount(t *testing.T) {
	candidate := workerNativeCandidateForTest(t)
	runWorkerNativeMainForTest(
		t,
		candidate,
		workerActivationRollbackObjectForTest(),
		"tls-control-activation-rollback",
	)
}

func TestLinuxX64WorkerActivationRollbackRestoreFailureIsFatal(t *testing.T) {
	candidate := workerNativeCandidateForTest(t)
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		candidate,
		workerActivationRollbackRestoreFailureObjectForTest(),
		"tls-control-activation-rollback-restore-failure",
	)
	assertWorkerTLSRestoreFailureFatal(t, path)
}

func TestLinuxX64WorkerMainPublicationRollbackRestoreFailureIsFatal(t *testing.T) {
	candidate := workerNativeCandidateForTest(t)
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		candidate,
		workerMainPublicationRollbackRestoreFailureObjectForTest(),
		"tls-control-main-rollback-restore-failure",
	)
	assertWorkerTLSRestoreFailureFatal(t, path)
}

func assertWorkerTLSRestoreFailureFatal(t *testing.T, path string) {
	t.Helper()
	output, runErr := exec.Command(path).CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(runErr, &exitErr) ||
		exitErr.ExitCode() != 70 {
		t.Fatalf("TLS restore failure run = %v, output=%q", runErr, output)
	}
	const want = "tetra: fatal memory MEMRT2009 worker_tls_fs_restore_failure\n"
	if string(output) != want {
		t.Fatalf("TLS restore failure output = %q, want %q", output, want)
	}
}

func workerActivationRollbackObjectForTest() *tobj.Object {
	return workerActivationRollbackObjectWithPreviousFSForTest(0)
}

func workerActivationRollbackRestoreFailureObjectForTest() *tobj.Object {
	return workerActivationRollbackObjectWithPreviousFSForTest(^uint64(0))
}

func workerActivationRollbackObjectWithPreviousFSForTest(
	previousFS uint64,
) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 24)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 321, &doneJumps)

	// Prepare a second worker. This increments worker_count but leaves its FS
	// slot PREPARED, which is the state activation must roll back.
	emitWorkerAttachForTest(e, &relocs, 6101, 0x6101, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 322, &doneJumps)
	e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx: retained main TLS
	emitWorkerAttachForTest(e, &relocs, 6102, 0x6102, 0, 2)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 323, &doneJumps)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx: prepared clone TLS

	// Model the lifecycle transition after activation admission and before its
	// recheck. The probe below calls the provider rollback fragment with the
	// lock held, so this verifies the executable ACTIVE->DETACHED path.
	emitDirectSetRootDwordForTest(
		e,
		uint32(linuxX64MemoryRootStateOffset),
		linuxX64MemoryLifecycleShutdownPending,
	)
	emitWorkerSetControlForTest(e, 2, linuxX64MemoryWorkerStateActive)
	emitDirectSetRootQwordForTest(
		e,
		uint32(linuxX64MemoryRootWorkerRegistryLockOffset),
		1,
	)
	e.Emit(0x4d, 0x89, 0xee) // mov r14, r13
	emitWorkerSetPreviousFSForTest(e, previousFS)
	emitWorkerArchSetFSRegisterForTest(e, 14, 324, &doneJumps)
	rollbackCallAt := e.CallRel32()
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusBusy,
		325,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerCountOffset,
		1,
		326,
		&doneJumps,
	)

	// The rollback must publish DETACHED before retiring the count.
	e.Emit(0x49, 0x8b, 0x45, byte(linuxX64MemoryWorkerControlOffset))
	e.Emit(0x48, 0xba)
	emitWorkerUint64ForTest(
		e,
		uint64(2)<<32|uint64(linuxX64MemoryWorkerStateDetached),
	)
	e.Emit(0x48, 0x39, 0xd0)
	detachedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 327, &doneJumps)
	patchRuntimeJumpForTest(e, detachedAt)

	// Restore the main worker's FS, reopen the test lifecycle, and complete
	// normal teardown. A missing rollback decrement leaves shutdown BUSY.
	emitDirectSetRootDwordForTest(
		e,
		uint32(linuxX64MemoryRootStateOffset),
		linuxX64MemoryLifecycleActive,
	)
	e.Emit(0x4d, 0x89, 0xfe) // mov r14, r15
	emitWorkerArchSetFSRegisterForTest(e, 14, 328, &doneJumps)
	emitWorkerDetachForTest(
		e,
		&relocs,
		15,
		0,
		uint64(runtimeabi.MemoryWorkerDetachCurrentV2),
	)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 329, &doneJumps)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerCountOffset,
		0,
		330,
		&doneJumps,
	)
	emitLifecycleExitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 331, &doneJumps)
	emitWorkerTestEpilogue(e, doneJumps)

	// The production fragment uses the attach frame locals and returns with
	// its own frame. Call it as a normal nested function from the probe.
	rollbackTarget := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, rollbackCallAt, rollbackTarget); err != nil {
		panic(err)
	}
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(workerAttachFrameBytes)
	e.Emit(0x4c, 0x89, 0xe0) // mov rax, r12
	e.MovMem64RbpDispRax(workerAttachLocalRoot)
	e.Emit(0x4c, 0x89, 0xe8) // mov rax, r13
	e.MovMem64RbpDispRax(workerAttachLocalExistingTLS)
	e.MovMem64RbpDispRax(workerAttachLocalSlot)
	e.MovMem64RbpDispImm(workerAttachLocalErrno, 0)
	emitWorkerRecheckAfterActivation(e)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func workerMainPublicationRollbackRestoreFailureObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 16)
	doneJumps := make([]int, 0, 8)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 341, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 6201, 0x6201, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 342, &doneJumps)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx: main TLS
	emitWorkerSetPreviousFSForTest(e, ^uint64(0))
	emitDirectSetRootDwordForTest(
		e,
		uint32(linuxX64MemoryRootStateOffset),
		linuxX64MemoryLifecycleShutdownPending,
	)
	emitWorkerSetControlForTest(e, 1, linuxX64MemoryWorkerStateActive)
	emitDirectSetRootQwordForTest(
		e,
		uint32(linuxX64MemoryRootWorkerRegistryLockOffset),
		1,
	)
	rollbackCallAt := e.CallRel32()
	emitLifecycleFailureForTest(e, 343, &doneJumps)
	emitWorkerTestEpilogue(e, doneJumps)

	rollbackTarget := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, rollbackCallAt, rollbackTarget); err != nil {
		panic(err)
	}
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(workerAttachFrameBytes)
	e.Emit(0x4c, 0x89, 0xe0) // mov rax, r12
	e.MovMem64RbpDispRax(workerAttachLocalRoot)
	e.Emit(0x4c, 0x89, 0xe8) // mov rax, r13
	e.MovMem64RbpDispRax(workerAttachLocalSlot)
	e.MovMem64RbpDispImm(workerAttachLocalErrno, 0)
	emitWorkerRecheckAfterMainPublication(e)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func detachedOwnerTrimDropLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 40)
	doneJumps := make([]int, 0, 40)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 301, &doneJumps)

	// Leave one cached mapping and one live mapping owned by the first worker.
	// The cached row is what must survive the owner's detach and reach trim.
	emitWorkerAttachForTest(e, &relocs, 6001, 0x6001, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 302, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx
	emitDirectAllocateForTest(e, &relocs, largeCacheTestExtentBytes, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 303, &doneJumps)
	emitLargeCacheDropCurrentForTest(e, &relocs, 304, &doneJumps)
	emitDirectAllocateForTest(e, &relocs, largeCacheTestExtentBytes, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 305, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)       // mov r13, [rsp]
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08) // mov r14, [rsp+8]

	// A remote publisher can never mutate a CLOSING or REVOKED route, so a live
	// allocation left behind by its owner would be unfreeable. Detach refuses
	// to close a route with a nonzero owner-live count.
	e.Emit(0x48, 0x89, 0xdf) // mov rdi, rbx
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusBusy, 306, &doneJumps)

	// The owner frees its own live mapping and only then publishes DETACHED.
	// Its cached row survives, still naming the now revoked route.
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 307, &doneJumps)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 308, &doneJumps)
	e.Emit(0x48, 0x89, 0xdf) // mov rdi, rbx
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 309, &doneJumps)

	// A different active worker now trims. Trim must authenticate the detached
	// control word and still release the cache the revoked route owns.
	emitWorkerAttachForTest(e, &relocs, 6002, 0x6002, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 310, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeTrimV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 311, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootRemoteCountOffset), 0, 312, &doneJumps,
	)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootLiveCountOffset), 0, 313, &doneJumps,
	)
	emitLargeCacheAccountingCheckForTest(e, 0, 0, 314, &doneJumps)

	emitDirectDetachAndShutdownForTest(e, &relocs, 315, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func workerTLSReservedControlFatalObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 8)
	doneJumps := make([]int, 0, 4)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		1,
		&doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 901, 0xface, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		2,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
	// Preserve the valid generation and ACTIVE state, then forge a reserved
	// bit. Detach must authenticate control before reading self or FS fields.
	e.Emit(0x48, 0xb8)
	emitWorkerUint64ForTest(
		e,
		uint64(1)<<32|uint64(linuxX64MemoryWorkerStateActive)|0x4,
	)
	e.Emit(0x49, 0x89, 0x45, byte(linuxX64MemoryWorkerControlOffset))
	emitWorkerDetachForTest(
		e,
		&relocs,
		13,
		0,
		uint64(runtimeabi.MemoryWorkerDetachCurrentV2),
	)
	// The call must terminate with fatal70. A return is a test failure.
	emitLifecycleFailureForTest(e, 3, &doneJumps)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}
