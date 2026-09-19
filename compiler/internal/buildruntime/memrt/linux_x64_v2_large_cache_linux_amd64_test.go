//go:build linux && amd64

package memrt

import (
	"os/exec"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const largeCacheTestExtentBytes = 2 * 1024 * 1024

func TestLinuxX64LargeCacheBoundsAndReusesEvictedMetadata(t *testing.T) {
	candidate, err := buildLinuxX64RemoteCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64RemoteCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		largeCacheBoundLifecycleObjectForTest(),
		"large-cache-bound-reuse",
	)
}

func TestLinuxX64LargeCacheShutdownUnmapsRetainedExtent(t *testing.T) {
	// The exit coordinator releases retained extents through the final
	// trim, so this needs the trim candidate rather than the trim stub.
	candidate, err := buildLinuxX64TrimCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64TrimCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		largeCacheShutdownLifecycleObjectForTest(),
		"large-cache-shutdown-unmap",
	)
}

func TestLinuxX64LargeCacheBypassesOversizeAndReusesExactSize(t *testing.T) {
	candidate, err := buildLinuxX64RemoteCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64RemoteCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		largeCacheSizePolicyLifecycleObjectForTest(),
		"large-cache-size-policy",
	)
}

func TestLinuxX64LargeCacheDoesNotCrossDetachedWorkerShard(t *testing.T) {
	candidate, err := buildLinuxX64RemoteCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64RemoteCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		largeCacheDetachedWorkerLifecycleObjectForTest(),
		"large-cache-detached-worker-shard",
	)
}

func TestLinuxX64LargeCacheBoundsRemoteOwnerDrain(t *testing.T) {
	// Active detach proves pending remote work zero; it never drains. The
	// owner therefore reclaims its own route through the public maintenance
	// entry first, so this binary links the maintenance object.
	path := linkRemoteMaintenanceRootProbeBinaryForTest(
		t,
		largeCacheRemoteDrainLifecycleObjectForTest,
		"large-cache-remote-owner-drain",
	)
	runLifecycleConcurrentRoundForTest(t, path, 0)
}

func TestLinuxX64LargeCacheFinishFaultsPreserveAccounting(t *testing.T) {
	candidate, err := buildLinuxX64RemoteCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64RemoteCandidateObject: %v", err)
	}
	for _, syscall := range []uint32{linuxSysMadvise, linuxSysMprotect} {
		runWorkerNativeMainForTest(
			t,
			addLifecycleRootProbeForTest(candidate),
			largeCacheFinishFaultLifecycleObjectForTest(syscall),
			"large-cache-finish-fault",
		)
	}
}

func TestLinuxX64LargeCacheRecommitFaultPreservesAccounting(t *testing.T) {
	candidate, err := buildLinuxX64RemoteCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64RemoteCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		largeCacheRecommitFaultLifecycleObjectForTest(),
		"large-cache-recommit-fault",
	)
}

func TestLinuxX64LargeCacheEvictionFaultPreservesAccounting(t *testing.T) {
	candidate, err := buildLinuxX64RemoteCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64RemoteCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		largeCacheEvictionFaultLifecycleObjectForTest(),
		"large-cache-eviction-fault",
	)
}

// A remote lane that claims a pending item while its logical byte total is
// zero is not a recoverable state: the drain cannot debit what the lane does
// not account for, so the contract requires the fatal diagnostic rather than a
// partial commit. The maintenance entry owns the owner's remote-free work, so
// the forged lane is drained through it.
func TestLinuxX64WorkerMaintenanceRejectsRemoteLogicalCorruption(t *testing.T) {
	path := linkRemoteMaintenanceRootProbeBinaryForTest(
		t,
		largeCacheRemotePopCorruptionLifecycleObjectForTest,
		"large-cache-remote-pop-corruption",
	)
	output, runErr := exec.Command(path).CombinedOutput()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
		t.Fatalf("remote corruption run = %v, output=%q", runErr, output)
	}
	if len(output) != 0 {
		t.Fatalf("remote corruption output = %q, want empty", output)
	}
}

func largeCacheRemotePopCorruptionLifecycleObjectForTest(
	rootProbe maintenanceRootProbeForTest,
) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 32)
	doneJumps := make([]int, 0, 40)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(48)
	emitMaintenanceLoadExactRootForTest(e, &relocs, rootProbe)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 30, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 3501, 0x1717, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 31, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, largeCacheTestExtentBytes, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 32, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 33, &doneJumps)

	e.Emit(0x4c, 0x89, 0xef)
	e.XorEaxEax()
	e.MovMem64RdiDispRax(0)
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDirectMetadataOffset))
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x83, 0xc8, byte(linuxX64MemoryDirectStateRemotePending))
	e.MovMem64RdiDispRax(linuxX64MemoryDirectControlOffset)
	emitLargeCacheOwnerDirectLaneForTest(e)
	// A MemrtRemoteLaneV1 queue always keeps its stub at the head; the payload
	// is linked behind it, exactly as a real publisher would leave it. The
	// pending count is atomic_u64, so a 32-bit store would leave the upper
	// half of the word stale.
	e.MovRaxImm64(1)
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteLaneCountOffset)
	e.MovRaxRdi()
	e.AddRaxImm32(linuxX64MemoryRemoteLaneStubOffset)
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteLaneHeadOffset)
	e.Emit(0x4c, 0x89, 0xe8) // mov rax, r13 (the dropped payload)
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteLaneStubNextOffset)
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteLaneTailOffset)
	// The lane claims one pending item while accounting for no bytes at all.
	e.XorEaxEax()
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteLaneLogicalBytesOffset)
	emitDirectSetRootQwordForTest(e, uint32(linuxX64MemoryRootRemoteCountOffset), 1)

	e.Emit(0x48, 0x89, 0xdf) // mov rdi, owner TLS
	e.MovEsiImm32(1)
	e.MovEdxImm32(1)
	emitRuntimeCallForTest(
		e,
		&relocs,
		runtimeabi.MemoryRuntimeWorkerMaintenanceV1Symbol,
	)
	// The drain must not return at all.
	emitLifecycleFailureForTest(e, 34, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps, 48)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func largeCacheEvictionFaultLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 128)
	doneJumps := make([]int, 0, 48)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 221, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 3401, 0x1616, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 222, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 223, &doneJumps)
	e.MovR15Rax()
	emitLargeCacheBurstForTest(e, &relocs, 224, &doneJumps)
	for index := 0; index < 16; index++ {
		emitRemoteLoadSharedRecordForTest(e, index)
		emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 241, &doneJumps)
		emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 242, &doneJumps)
	}
	emitRemoteLoadSharedRecordForTest(e, 16)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 243, &doneJumps)
	e.MovEaxImm32(57)
	e.Syscall()
	e.TestRaxRax()
	forkedAt := e.JgeRel32()
	emitLifecycleFailureForTest(e, 244, &doneJumps)
	patchRuntimeJumpForTest(e, forkedAt)
	childAt := e.JzRel32()
	emitLifecycleWaitChildForTest(e, 245, &doneJumps)
	emitLargeCacheBoundCheckForTest(e, 246, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootLiveCountOffset), 1, 248, &doneJumps,
	)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 249, &doneJumps)
	emitLargeCacheMetadataStateCheckForTest(
		e, 16, linuxX64MemoryDirectStateEvicted, 250, &doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 251, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)

	patchMemoryRuntimeJump(e, childAt, len(e.Buf))
	emitDirectInstallSyscallErrnoFilterForTest(e, linuxSysMunmap, 5, 253)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitSpanCacheChildRequirePackedEIOForTest(e, 255)
	emitLargeCacheChildAccountingCheckForTest(
		e, 16, linuxX64MemoryLargeCacheMaxBytes, 199,
	)
	emitLargeCacheChildMetadataStateCheckForTest(
		e, 16, linuxX64MemoryDirectStateDropping, 201,
	)
	emitLargeCacheChildRootCheckForTest(
		e, linuxX64MemoryRootLiveCountOffset, 1, 202,
	)
	emitWorkerChildExitForTest(e, 0)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func largeCacheRecommitFaultLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 32)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 200, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 3301, 0x1515, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 201, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, largeCacheTestExtentBytes, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 202, &doneJumps)
	emitLargeCacheDropCurrentForTest(e, &relocs, 203, &doneJumps)
	e.MovEaxImm32(57)
	e.Syscall()
	e.TestRaxRax()
	forkedAt := e.JgeRel32()
	emitLifecycleFailureForTest(e, 204, &doneJumps)
	patchRuntimeJumpForTest(e, forkedAt)
	childAt := e.JzRel32()
	emitLifecycleWaitChildForTest(e, 205, &doneJumps)
	emitLargeCacheAccountingCheckForTest(
		e, 1, largeCacheTestExtentBytes, 206, &doneJumps,
	)
	emitDirectAllocateForTest(e, &relocs, largeCacheTestExtentBytes, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 208, &doneJumps)
	emitLargeCacheAccountingCheckForTest(e, 0, 0, 209, &doneJumps)
	emitLargeCacheDropCurrentForTest(e, &relocs, 211, &doneJumps)
	emitDirectDetachAndShutdownForTest(e, &relocs, 212, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)

	patchMemoryRuntimeJump(e, childAt, len(e.Buf))
	emitDirectInstallSyscallErrnoFilterForTest(e, linuxSysMprotect, 5, 214)
	emitDirectAllocateForTest(e, &relocs, largeCacheTestExtentBytes, 16)
	emitSpanCacheChildRequirePackedEIOForTest(e, 216)
	emitLargeCacheChildAccountingCheckForTest(
		e, 1, largeCacheTestExtentBytes, 217,
	)
	emitLargeCacheChildMetadataStateCheckForTest(
		e, 0, linuxX64MemoryDirectStateDecommitted, 219,
	)
	emitLargeCacheChildRootCheckForTest(
		e, linuxX64MemoryRootLiveCountOffset, 0, 220,
	)
	emitWorkerChildExitForTest(e, 0)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func largeCacheFinishFaultLifecycleObjectForTest(failingSyscall uint32) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 32)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 170, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 3201, 0x1414, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 171, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, largeCacheTestExtentBytes, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 172, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 173, &doneJumps)
	e.MovEaxImm32(57)
	e.Syscall()
	e.TestRaxRax()
	forkedAt := e.JgeRel32()
	emitLifecycleFailureForTest(e, 174, &doneJumps)
	patchRuntimeJumpForTest(e, forkedAt)
	childAt := e.JzRel32()
	emitLifecycleWaitChildForTest(e, 175, &doneJumps)
	emitLargeCacheAccountingCheckForTest(e, 0, 0, 176, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootLiveCountOffset), 1, 178, &doneJumps,
	)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 179, &doneJumps)
	emitLargeCacheAccountingCheckForTest(
		e, 1, largeCacheTestExtentBytes, 180, &doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 182, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)

	patchMemoryRuntimeJump(e, childAt, len(e.Buf))
	emitDirectInstallSyscallErrnoFilterForTest(e, failingSyscall, 5, 184)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitSpanCacheChildRequirePackedEIOForTest(e, 186)
	emitLargeCacheChildAccountingCheckForTest(e, 0, 0, 187)
	emitLargeCacheChildMetadataStateCheckForTest(
		e, 0, linuxX64MemoryDirectStateDropping, 189,
	)
	emitLargeCacheChildRootCheckForTest(
		e, linuxX64MemoryRootLiveCountOffset, 1, 190,
	)
	emitWorkerChildExitForTest(e, 0)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func largeCacheRemoteDrainLifecycleObjectForTest(
	rootProbe maintenanceRootProbeForTest,
) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 192)
	doneJumps := make([]int, 0, 64)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitMaintenanceLoadExactRootForTest(e, &relocs, rootProbe)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 120, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 3101, 0x1212, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 121, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 122, &doneJumps)
	e.MovR15Rax()
	emitLargeCacheBurstForTest(e, &relocs, 123, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 3102, 0x1313, 0, 2)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 140, &doneJumps)
	e.Emit(0x49, 0x89, 0xd5)
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 141, &doneJumps)
	e.Emit(0x49, 0x89, 0xc6)
	childAt := emitWorkerCloneSetTLSForTest(e, 142, &doneJumps)
	e.Emit(0x41, 0xc7, 0x87, 0x00, 0x08, 0x00, 0x00, 1, 0, 0, 0)
	emitRemoteWaitChildForTest(e, 143, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootRemoteCountOffset), 17, 144, &doneJumps,
	)
	// The owner drains its own route before it detaches: the whole burst is
	// one bounded quantum, so a single maintenance call reclaims all of it.
	e.Emit(0x48, 0x89, 0xdf) // mov rdi, owner TLS
	e.MovEsiImm32(17)
	e.MovEdxImm32(1)
	emitRuntimeCallForTest(
		e,
		&relocs,
		runtimeabi.MemoryRuntimeWorkerMaintenanceV1Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 149, &doneJumps,
	)
	e.CmpRdxImm32(17)
	maintenanceProgressAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 152, &doneJumps)
	patchRuntimeJumpForTest(e, maintenanceProgressAt)
	e.Emit(0x48, 0x89, 0xdf)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 145, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootRemoteCountOffset), 0, 146, &doneJumps,
	)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootLiveCountOffset), 0, 147, &doneJumps,
	)
	emitLargeCacheBoundCheckForTest(e, 148, &doneJumps)
	emitLargeCacheMetadataStateCheckForTest(
		e, 16, linuxX64MemoryDirectStateEvicted, 150, &doneJumps,
	)
	emitLifecycleExitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 151, &doneJumps)
	e.XorEaxEax()
	parentDoneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, parentDoneAt)
	}
	e.Emit(0x89, 0xc3)
	emitDirectMunmapSharedPointerForTest(e, 0x18, lifecycleChildStackBytes)
	e.MovRdiR15()
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, lifecycleSharedBytes)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.Emit(0x89, 0xd8)
	e.AddRspImm32(32)
	emitWorkerTestRestoreAndReturn(e)

	patchMemoryRuntimeJump(e, childAt, len(e.Buf))
	waitAt := len(e.Buf)
	e.Emit(0x41, 0x83, 0xbf, 0x00, 0x08, 0x00, 0x00, 0)
	startedAt := e.JnzRel32()
	e.Emit(0xf3, 0x90)
	waitJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, waitJumpAt, waitAt)
	patchRuntimeJumpForTest(e, startedAt)
	emitWorkerAttachForTest(e, &relocs, 3102, 0x1313, 13, 3)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 160)
	e.Emit(0x4c, 0x89, 0xeb)
	for index := 0; index < 17; index++ {
		emitRemoteLoadSharedRecordForTest(e, index)
		emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
		emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 161)
		emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
		emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 162)
	}
	e.Emit(0x48, 0x89, 0xdf)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 163)
	emitWorkerChildExitForTest(e, 0)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func largeCacheDetachedWorkerLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 32)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 100, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 3001, 0x1010, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 101, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, largeCacheTestExtentBytes, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 102, &doneJumps)
	emitLargeCacheDropCurrentForTest(e, &relocs, 103, &doneJumps)
	emitLargeCacheShardAtIndexCheckForTest(
		e, 0, 1, largeCacheTestExtentBytes, 104, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xdf)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 106, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 3001, 0x1111, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 107, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, largeCacheTestExtentBytes, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 108, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootDirectIssuedOffset), 2, 109, &doneJumps,
	)
	emitLargeCacheShardAtIndexCheckForTest(
		e, 0, 1, largeCacheTestExtentBytes, 110, &doneJumps,
	)
	emitLargeCacheShardAtIndexCheckForTest(e, 1, 0, 0, 112, &doneJumps)
	emitLargeCacheDropCurrentForTest(e, &relocs, 114, &doneJumps)
	emitLargeCacheShardAtIndexCheckForTest(
		e, 1, 1, largeCacheTestExtentBytes, 115, &doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 117, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func largeCacheSizePolicyLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 32)
	doneJumps := make([]int, 0, 40)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 70, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 2901, 0xff0f, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 71, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(
		e, &relocs, linuxX64MemoryLargeCacheMaxBytes+4096, 16,
	)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 72, &doneJumps)
	emitLargeCacheDropCurrentForTest(e, &relocs, 73, &doneJumps)
	emitLargeCacheAccountingCheckForTest(e, 0, 0, 74, &doneJumps)
	emitLargeCacheMetadataStateCheckForTest(
		e, 0, linuxX64MemoryDirectStateEvicted, 76, &doneJumps,
	)

	emitDirectAllocateForTest(e, &relocs, largeCacheTestExtentBytes, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 77, &doneJumps)
	emitLargeCacheDropCurrentForTest(e, &relocs, 78, &doneJumps)
	emitLargeCacheAccountingCheckForTest(
		e, 1, largeCacheTestExtentBytes, 79, &doneJumps,
	)
	emitDirectAllocateForTest(e, &relocs, largeCacheTestExtentBytes+16, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 81, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootDirectIssuedOffset), 3, 82, &doneJumps,
	)
	emitLargeCacheAccountingCheckForTest(
		e, 1, largeCacheTestExtentBytes, 83, &doneJumps,
	)
	emitLargeCacheDropCurrentForTest(e, &relocs, 85, &doneJumps)
	emitLargeCacheAccountingCheckForTest(
		e, 2, 2*largeCacheTestExtentBytes+16, 86, &doneJumps,
	)

	emitDirectAllocateForTest(e, &relocs, largeCacheTestExtentBytes, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 88, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootDirectIssuedOffset), 3, 89, &doneJumps,
	)
	emitLargeCacheAccountingCheckForTest(
		e, 1, largeCacheTestExtentBytes+16, 90, &doneJumps,
	)
	emitLargeCacheDropCurrentForTest(e, &relocs, 92, &doneJumps)
	emitDirectDetachAndShutdownForTest(e, &relocs, 93, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func largeCacheShutdownLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 24)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 60, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 2801, 0xee0e, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 61, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, largeCacheTestExtentBytes, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 62, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	e.Emit(0x4d, 0x89, 0xef)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 63, &doneJumps)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 64, &doneJumps)
	emitDirectDetachAndShutdownForTest(e, &relocs, 65, &doneJumps)
	e.MovRdiR15()
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, largeCacheTestExtentBytes)
	e.MovEdxImm32(3)
	e.MovEaxImm32(linuxSysMprotect)
	e.Syscall()
	e.CmpRaxImm32(-12)
	unmappedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 67, &doneJumps)
	patchRuntimeJumpForTest(e, unmappedAt)
	emitDirectAllocationTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func largeCacheBoundLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 192)
	doneJumps := make([]int, 0, 64)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 2701, 0xdd0d, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 2, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 3, &doneJumps)
	e.MovR15Rax()
	emitLargeCacheBurstForTest(e, &relocs, 4, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootDirectIssuedOffset), 17, 21, &doneJumps,
	)
	emitLargeCacheDropBurstForTest(e, &relocs, 22, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootLiveCountOffset), 0, 23, &doneJumps,
	)
	emitLargeCacheBoundCheckForTest(e, 24, &doneJumps)
	emitLargeCacheMetadataStateCheckForTest(
		e, 16, linuxX64MemoryDirectStateEvicted, 26, &doneJumps,
	)

	emitLargeCacheBurstForTest(e, &relocs, 27, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootDirectIssuedOffset), 17, 44, &doneJumps,
	)
	emitLargeCacheDropBurstForTest(e, &relocs, 45, &doneJumps)
	emitLargeCacheBoundCheckForTest(e, 46, &doneJumps)
	emitDirectDetachAndShutdownForTest(e, &relocs, 48, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitLargeCacheBurstForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	failureCode uint32,
	doneJumps *[]int,
) {
	for index := 0; index < 17; index++ {
		emitDirectAllocateForTest(e, relocs, largeCacheTestExtentBytes, 16)
		emitLifecycleStatusCheckForTest(
			e, runtimeabi.MemoryRuntimeV2StatusOK,
			failureCode+uint32(index), doneJumps,
		)
		emitRemoteStoreSharedRecordForTest(e, index)
	}
}

func emitLargeCacheDropBurstForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	failureCode uint32,
	doneJumps *[]int,
) {
	for index := 0; index < 17; index++ {
		emitRemoteLoadSharedRecordForTest(e, index)
		emitDirectDropCallForTest(e, relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
		emitLifecycleStatusCheckForTest(
			e, runtimeabi.MemoryRuntimeV2StatusOK, failureCode, doneJumps,
		)
		emitDirectDropCallForTest(e, relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
		emitLifecycleStatusCheckForTest(
			e, runtimeabi.MemoryRuntimeV2StatusOK, failureCode, doneJumps,
		)
	}
}

func emitLargeCacheDropCurrentForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectDropCallForTest(e, relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, failureCode, doneJumps,
	)
	emitDirectDropCallForTest(e, relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, failureCode, doneJumps,
	)
}

func emitLargeCacheAccountingCheckForTest(
	e *x64.Emitter,
	wantCount uint32,
	wantBytes uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitSpanCacheShardForTest(e)
	e.MovRaxFromRdiDisp(linuxX64MemoryLargeCacheCountOffset)
	e.CmpRaxImm32(int32(wantCount))
	countAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, countAt)
	e.MovRaxFromRdiDisp(linuxX64MemoryLargeCacheBytesOffset)
	e.CmpRaxImm32(int32(wantBytes))
	bytesAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode+1, doneJumps)
	patchRuntimeJumpForTest(e, bytesAt)
}

func emitLargeCacheShardAtIndexCheckForTest(
	e *x64.Emitter,
	workerIndex int32,
	wantCount uint32,
	wantBytes uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitSpanCacheShardAtIndexForTest(e, workerIndex)
	e.MovRaxFromRdiDisp(linuxX64MemoryLargeCacheCountOffset)
	e.CmpRaxImm32(int32(wantCount))
	countAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, countAt)
	e.MovRaxFromRdiDisp(linuxX64MemoryLargeCacheBytesOffset)
	e.CmpRaxImm32(int32(wantBytes))
	bytesAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode+1, doneJumps)
	patchRuntimeJumpForTest(e, bytesAt)
}

func emitLargeCacheBoundCheckForTest(
	e *x64.Emitter,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitSpanCacheShardForTest(e)
	e.MovRaxFromRdiDisp(linuxX64MemoryLargeCacheCountOffset)
	e.CmpRaxImm32(linuxX64MemoryLargeCacheMaxCount)
	countAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, countAt)
	e.MovRaxFromRdiDisp(linuxX64MemoryLargeCacheBytesOffset)
	e.CmpRaxImm32(linuxX64MemoryLargeCacheMaxBytes)
	bytesAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode+1, doneJumps)
	patchRuntimeJumpForTest(e, bytesAt)
}

func emitLargeCacheMetadataStateCheckForTest(
	e *x64.Emitter,
	metadataIndex int32,
	wantState uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDirectMetadataOffset))
	e.AddRaxImm32(metadataIndex * linuxX64MemoryDirectMetadataSlotBytes)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.CmpEaxImm32(int32(wantState))
	stateAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, stateAt)
}

func emitLargeCacheChildAccountingCheckForTest(
	e *x64.Emitter,
	wantCount uint32,
	wantBytes uint32,
	failureCode uint32,
) {
	emitSpanCacheShardForTest(e)
	e.MovRaxFromRdiDisp(linuxX64MemoryLargeCacheCountOffset)
	e.CmpRaxImm32(int32(wantCount))
	countAt := e.JzRel32()
	emitWorkerChildExitForTest(e, failureCode)
	patchRuntimeJumpForTest(e, countAt)
	e.MovRaxFromRdiDisp(linuxX64MemoryLargeCacheBytesOffset)
	e.CmpRaxImm32(int32(wantBytes))
	bytesAt := e.JzRel32()
	emitWorkerChildExitForTest(e, failureCode+1)
	patchRuntimeJumpForTest(e, bytesAt)
}

func emitLargeCacheChildMetadataStateCheckForTest(
	e *x64.Emitter,
	metadataIndex int32,
	wantState uint32,
	failureCode uint32,
) {
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDirectMetadataOffset))
	e.AddRaxImm32(metadataIndex * linuxX64MemoryDirectMetadataSlotBytes)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.CmpEaxImm32(int32(wantState))
	stateAt := e.JzRel32()
	emitWorkerChildExitForTest(e, failureCode)
	patchRuntimeJumpForTest(e, stateAt)
}

func emitLargeCacheChildRootCheckForTest(
	e *x64.Emitter,
	offset int32,
	want uint32,
	failureCode uint32,
) {
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(offset))
	e.CmpRaxImm32(int32(want))
	matchedAt := e.JzRel32()
	emitWorkerChildExitForTest(e, failureCode)
	patchRuntimeJumpForTest(e, matchedAt)
}

// emitLargeCacheOwnerDirectLaneForTest leaves the direct-class lane of the
// current worker's own route in rdi. Lanes do not live in the route table:
// the route names a shard, and the shard holds its nine lanes after a 64-byte
// header. Requires the owner TLS in rbx and the root in r12.
func emitLargeCacheOwnerDirectLaneForTest(e *x64.Emitter) {
	e.Emit(0x48, 0x8b, 0x83) // mov rax, [rbx+disp32]
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryWorkerOwnerRouteHandleOffset))
	e.Emit(0x89, 0xc0) // mov eax, eax (route ordinal is the low half)
	e.AddRaxImm32(-1)
	e.ShlRaxImm8(linuxX64MemoryRemoteRouteShift)
	e.Emit(0x49, 0x03, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootRemoteArenaOffset))
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteRouteShardOffset)
	e.AddRaxImm32(
		linuxX64MemoryRemoteShardHeaderBytes +
			(linuxX64MemoryRemoteLaneCount-1)*linuxX64MemoryRemoteLaneBytes,
	)
	e.MovRdiRax()
}
