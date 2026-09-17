//go:build linux && amd64

package memrt

import (
	"os/exec"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64ChildCloseAllowsLocalDropThenRetry(t *testing.T) {
	candidate, err := buildLinuxX64DomainMoveCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DomainMoveCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		childClosingLocalDropMainObjectForTest(),
		"child-closing-local-drop",
	)
	if output, err := exec.Command(path).CombinedOutput(); err != nil {
		t.Fatalf("child closing local drop: %v; output=%q", err, output)
	}
}

func TestLinuxX64ChildCloseAllowsRemoteCleanupThenRetry(t *testing.T) {
	candidate, err := buildLinuxX64DomainMoveCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DomainMoveCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		childClosingRemoteDrainMainObjectForTest(),
		"child-closing-remote-drain",
	)
	if output, err := exec.Command(path).CombinedOutput(); err != nil {
		t.Fatalf("child closing remote drain: %v; output=%q", err, output)
	}
}

// childClosingLocalDropMainObjectForTest moves a live process allocation into
// a REQUEST child, starts close (which leaves the child CLOSING), then proves
// the recorded child pair can finish its existing drop and close on retry.
func childClosingLocalDropMainObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 20)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(64)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &doneJumps)
	emitDomainBindRequestOwnerForTest(e, &relocs)
	emitWorkerAttachForTest(e, &relocs, 6901, 0xd101, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 2, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx

	emitDirectAllocateForTest(e, &relocs, 65536, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 3, &doneJumps)
	e.Emit(0x48, 0x8b, 0x04, 0x24)
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x18)
	e.Emit(0x48, 0x8b, 0x44, 0x24, 0x08)
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x20)
	emitDomainStoreRspQwordForTest(e, 0x28, runtimeabi.MemoryProcessRootDomainHandleV2)

	emitDomainOpenImmediateForTest(
		e, &relocs, runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainRequestV2, runtimeabi.MemoryDomainOwnerRequestV2,
		8901, runtimeabi.MemoryDomainBudgetRequestV2,
	)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 4, &doneJumps)
	e.Emit(0x49, 0x89, 0xd7)             // mov r15, rdx
	e.Emit(0x48, 0x89, 0x54, 0x24, 0x38) // save child handle
	emitDomainMoveCallForTest(e, &relocs, 0x38, 5)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 5, &doneJumps)

	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty, 6, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x6c, 0x24, 0x18)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x20)
	emitDirectDropRegisterDomainForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 7, &doneJumps)
	emitDirectDropRegisterDomainForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 8, &doneJumps)
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 9, &doneJumps)

	emitDirectDetachAndShutdownForTest(e, &relocs, 10, &doneJumps)
	e.XorEaxEax()
	doneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchRuntimeJumpForTest(e, jump)
	}
	_ = doneAt
	e.AddRspImm32(64)
	emitWorkerTestRestoreAndReturn(e)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

// childClosingRemoteDrainMainObjectForTest closes the child before a second
// worker finishes the moved allocation remotely. The remote publish and the
// owner-worker drain must both settle CLOSING child accounting.
func childClosingRemoteDrainMainObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 40)
	doneJumps := make([]int, 0, 48)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(80)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // root -> r12
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 20, &doneJumps)
	emitDomainBindRequestOwnerForTest(e, &relocs)
	emitWorkerAttachForTest(e, &relocs, 6902, 0xd102, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 21, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3) // TLS -> rbx

	emitDirectAllocateForTest(e, &relocs, 65536, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 22, &doneJumps)
	e.Emit(0x48, 0x8b, 0x04, 0x24)
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x18)
	e.Emit(0x48, 0x8b, 0x44, 0x24, 0x08)
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x20)
	emitDomainStoreRspQwordForTest(e, 0x28, runtimeabi.MemoryProcessRootDomainHandleV2)
	emitDomainOpenImmediateForTest(
		e, &relocs, runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainRequestV2, runtimeabi.MemoryDomainOwnerRequestV2,
		8902, runtimeabi.MemoryDomainBudgetRequestV2,
	)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 23, &doneJumps)
	e.Emit(0x48, 0x89, 0x54, 0x24, 0x40) // child domain
	emitDomainMoveCallForTest(e, &relocs, 0x40, 24)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 24, &doneJumps)

	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 25, &doneJumps)
	e.MovR15Rax()
	for index, stackOffset := range []byte{0x18, 0x20, 0x40} {
		e.Emit(0x48, 0x8b, 0x44, 0x24, stackOffset)
		if index == 0 {
			e.Emit(0x49, 0x89, 0x07)
		} else {
			e.Emit(0x49, 0x89, 0x47, byte(index*8))
		}
	}
	emitWorkerAttachForTest(e, &relocs, 6903, 0xd103, 0, 2)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 26, &doneJumps)
	e.MovR13Rdx()
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 27, &doneJumps)
	e.Emit(0x49, 0x89, 0xc6) // mov r14, rax
	childAt := emitWorkerCloneSetTLSForTest(e, 28, &doneJumps)

	// Close before releasing the remote worker. This makes the queued finish
	// and the subsequent owner drain exercise the CLOSING-only cleanup path.
	e.Emit(0x4c, 0x8b, 0x6c, 0x24, 0x40) // child domain -> r13
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty, 29, &doneJumps)
	e.Emit(0x41, 0xc7, 0x47, 0x20, 1, 0, 0, 0)
	emitRemoteWaitChildForTest(e, 30, &doneJumps)
	emitDirectRootQwordCheckForTest(e, uint32(linuxX64MemoryRootRemoteCountOffset), 1, 31, &doneJumps)

	// A process allocation drains the owner shard. Its own record then stays
	// in the normal out40 area for the final process-domain drop below.
	emitDirectAllocateForTest(e, &relocs, 65536, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 32, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x6c, 0x24, 0x40)
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 33, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 34, &doneJumps)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 35, &doneJumps)
	emitDirectDetachAndShutdownForTest(e, &relocs, 36, &doneJumps)
	e.XorEaxEax()
	parentDoneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, parentDoneAt)
	}
	e.Emit(0x89, 0xc3)
	emitDirectMunmapSharedPointerForTest(e, 0x38, lifecycleChildStackBytes)
	e.MovRdiR15()
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, lifecycleSharedBytes)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.Emit(0x89, 0xd8)
	e.AddRspImm32(80)
	emitWorkerTestRestoreAndReturn(e)

	patchMemoryRuntimeJump(e, childAt, len(e.Buf))
	waitAt := len(e.Buf)
	e.Emit(0x41, 0x83, 0x7f, 0x20, 0)
	startedAt := e.JnzRel32()
	e.Emit(0xf3, 0x90)
	waitJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, waitJumpAt, waitAt)
	patchMemoryRuntimeJump(e, startedAt, len(e.Buf))
	emitWorkerAttachForTest(e, &relocs, 6903, 0xd103, 13, 3)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 40)
	e.Emit(0x4c, 0x89, 0xeb)
	e.Emit(0x4d, 0x8b, 0x2f)
	e.Emit(0x4d, 0x8b, 0x77, 0x08)
	emitDirectDropSharedDomainForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 41)
	emitDirectDropSharedDomainForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 42)
	e.Emit(0x48, 0x89, 0xdf)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 43)
	emitWorkerChildExitForTest(e, 0)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}
