//go:build linux && amd64

package memrt

import (
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64SpanCacheEvictsThirdSpanAndReusesMetadata(t *testing.T) {
	candidate, err := buildLinuxX64RemoteCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64RemoteCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		spanCacheThreeSpanLifecycleObjectForTest(),
		"span-cache-third-eviction-reuse",
	)
}

func TestLinuxX64SpanCacheRemapClearsEvictedOldLeaves(t *testing.T) {
	candidate, err := buildLinuxX64RemoteCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64RemoteCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		spanCacheOldLeafRemapLifecycleObjectForTest(),
		"span-cache-old-leaf-remap",
	)
}

func spanCacheOldLeafRemapLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 160)
	doneJumps := make([]int, 0, 56)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(64)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 160, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 2102, 0x5506, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 161, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 162, &doneJumps)
	e.MovR15Rax()
	e.MovMem64RspDispRax(48)
	emitSpanCacheBurstForTest(e, &relocs, 163, &doneJumps)
	emitSpanCacheDropBurstForTest(e, &relocs, 180, &doneJumps)
	emitSpanCacheEvictedHeaderCheckForTest(e, 181, &doneJumps)
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDirectMetadataOffset))
	e.AddRaxImm32(2*linuxX64MemoryDirectMetadataSlotBytes + linuxX64MemoryDirectPayloadOffset)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.MovMem64RspDispRax(40) // old payload of the evicted third span
	e.MovRdiRax()
	e.MovEsiImm32(1 << linuxX64MemoryPageShift)
	e.XorEdxEdx()
	e.MovR10dImm32(0x100022) // MAP_FIXED_NOREPLACE | PRIVATE | ANONYMOUS
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff)
	e.Emit(0x45, 0x31, 0xc9)
	e.MovEaxImm32(linuxSysMmap)
	e.Syscall()
	e.MovRdxFromRspDisp(40)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, old payload
	reservedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 182, &doneJumps)
	patchMemoryRuntimeJump(e, reservedAt, len(e.Buf))
	emitSpanCacheBurstForTest(e, &relocs, 183, &doneJumps)
	e.MovRaxFromRspDisp(40)
	e.MovR15Rax()
	emitLargeCacheOldLeafAddressForTest(e)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.TestRaxRax()
	clearedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 200, &doneJumps)
	patchMemoryRuntimeJump(e, clearedAt, len(e.Buf))
	e.MovRaxFromRspDisp(48)
	e.MovR15Rax()
	e.MovRaxFromRspDisp(40)
	e.MovRdiRax()
	e.MovEsiImm32(1 << linuxX64MemoryPageShift)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	unmappedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 201, &doneJumps)
	patchMemoryRuntimeJump(e, unmappedAt, len(e.Buf))
	emitSpanCacheDropBurstForTest(e, &relocs, 202, &doneJumps)
	emitDirectDetachAndShutdownForTest(e, &relocs, 203, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps, 64)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func TestLinuxX64SpanCacheEnforcesEightMiBShardBound(t *testing.T) {
	candidate, err := buildLinuxX64RemoteCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64RemoteCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		spanCacheEightMiBLifecycleObjectForTest(),
		"span-cache-eight-mib-bound",
	)
}

func TestLinuxX64SpanCacheRecommitFailurePreservesAccounting(t *testing.T) {
	candidate, err := buildLinuxX64RemoteCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64RemoteCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		spanCacheRecommitFailureObjectForTest(),
		"span-cache-recommit-failure",
	)
}

func TestLinuxX64SpanCacheEvictionFailurePreservesAccounting(t *testing.T) {
	candidate, err := buildLinuxX64RemoteCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64RemoteCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		spanCacheEvictionFailureObjectForTest(),
		"span-cache-eviction-failure",
	)
}

func TestLinuxX64SpanCacheBoundsRemoteDrain(t *testing.T) {
	// Active detach proves pending remote work zero; it never drains. The
	// owner therefore reclaims its own route through the public maintenance
	// entry first, so this binary links the maintenance object.
	path := linkRemoteMaintenanceRootProbeBinaryForTest(
		t,
		spanCacheRemoteDrainObjectForTest,
		"span-cache-remote-drain-bound",
	)
	runLifecycleConcurrentRoundForTest(t, path, 0)
}

func TestLinuxX64SpanCacheDoesNotCrossDetachedWorkerShard(t *testing.T) {
	candidate, err := buildLinuxX64RemoteCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64RemoteCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		spanCacheDetachedWorkerObjectForTest(),
		"span-cache-detached-worker-shard",
	)
}

func spanCacheDetachedWorkerObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 48)
	doneJumps := make([]int, 0, 48)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 180, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 2601, 0xbb0b, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 181, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, 32768, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 182, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 183, &doneJumps)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 184, &doneJumps)
	emitSpanCacheShardAtIndexCheckForTest(
		e, 0, 44, 1, runtimeabi.WorkerSpanHeapV2MediumSpanBytes, 185, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xdf)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 187, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 2601, 0xcc0c, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 188, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, 32768, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 189, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootSpanIssuedOffset), 2, 190, &doneJumps,
	)
	emitSpanCacheShardAtIndexCheckForTest(
		e, 0, 44, 1, runtimeabi.WorkerSpanHeapV2MediumSpanBytes, 191, &doneJumps,
	)
	emitSpanCacheShardAtIndexCheckForTest(e, 1, 44, 0, 0, 193, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 195, &doneJumps)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 196, &doneJumps)
	emitSpanCacheShardAtIndexCheckForTest(
		e, 1, 44, 1, runtimeabi.WorkerSpanHeapV2MediumSpanBytes, 197, &doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 199, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func spanCacheRemoteDrainObjectForTest(
	rootProbe maintenanceRootProbeForTest,
) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 128)
	doneJumps := make([]int, 0, 64)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitMaintenanceLoadExactRootForTest(e, &relocs, rootProbe)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 120, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 2501, 0x9909, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 121, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 122, &doneJumps)
	e.MovR15Rax()
	emitSpanCacheBurstForTest(e, &relocs, 123, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 2502, 0xaa0a, 0, 2)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 141, &doneJumps)
	e.Emit(0x49, 0x89, 0xd5)
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 142, &doneJumps)
	e.Emit(0x49, 0x89, 0xc6)
	childAt := emitWorkerCloneSetTLSForTest(e, 143, &doneJumps)
	e.Emit(0x41, 0xc7, 0x87, 0x00, 0x08, 0x00, 0x00, 1, 0, 0, 0)
	emitRemoteWaitChildForTest(e, 144, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootRemoteCountOffset), 17, 145, &doneJumps,
	)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootLiveCountOffset), 17, 146, &doneJumps,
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
		e, runtimeabi.MemoryRuntimeV2StatusOK, 154, &doneJumps,
	)
	e.CmpRdxImm32(17)
	maintenanceProgressAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 155, &doneJumps)
	patchRuntimeJumpForTest(e, maintenanceProgressAt)
	e.Emit(0x48, 0x89, 0xdf)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 147, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootRemoteCountOffset), 0, 148, &doneJumps,
	)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootLiveCountOffset), 0, 149, &doneJumps,
	)
	emitSpanCacheBoundChecksForTest(e, 150, &doneJumps)
	emitSpanCacheEvictedHeaderCheckForTest(e, 152, &doneJumps)
	emitLifecycleExitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 153, &doneJumps)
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
	emitWorkerAttachForTest(e, &relocs, 2502, 0xaa0a, 13, 3)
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

func spanCacheRecommitFailureObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 32)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 50, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 2301, 0x7707, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 51, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, 32768, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 52, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 53, &doneJumps)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 54, &doneJumps)
	e.MovEaxImm32(57)
	e.Syscall()
	e.TestRaxRax()
	forkedAt := e.JgeRel32()
	emitLifecycleFailureForTest(e, 55, &doneJumps)
	patchRuntimeJumpForTest(e, forkedAt)
	childAt := e.JzRel32()
	emitLifecycleWaitChildForTest(e, 56, &doneJumps)
	emitSpanCacheShardCheckForTest(
		e, 44, 1, runtimeabi.WorkerSpanHeapV2MediumSpanBytes, 57, &doneJumps,
	)
	emitDirectAllocateForTest(e, &relocs, 32768, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 58, &doneJumps)
	emitSpanCacheShardCheckForTest(e, 44, 0, 0, 59, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 60, &doneJumps)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 61, &doneJumps)
	emitDirectDetachAndShutdownForTest(e, &relocs, 62, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)

	patchMemoryRuntimeJump(e, childAt, len(e.Buf))
	emitDirectInstallSyscallErrnoFilterForTest(e, linuxSysMprotect, 5, 64)
	emitDirectAllocateForTest(e, &relocs, 32768, 16)
	emitSpanCacheChildRequirePackedEIOForTest(e, 66)
	emitSpanCacheChildShardCheckForTest(
		e, 44, 1, runtimeabi.WorkerSpanHeapV2MediumSpanBytes, 67,
	)
	emitSpanCacheChildMetadataStateCheckForTest(
		e, 0, linuxX64MemorySpanStateDecommitted, 69,
	)
	emitWorkerChildExitForTest(e, 0)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func spanCacheEvictionFailureObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 128)
	doneJumps := make([]int, 0, 64)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 80, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 2401, 0x8808, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 81, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 82, &doneJumps)
	e.MovR15Rax()
	emitSpanCacheBurstForTest(e, &relocs, 83, &doneJumps)
	for index := 0; index < 16; index++ {
		emitRemoteLoadSharedRecordForTest(e, index)
		emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 100, &doneJumps)
		emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 101, &doneJumps)
	}
	emitRemoteLoadSharedRecordForTest(e, 16)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 102, &doneJumps)
	e.MovEaxImm32(57)
	e.Syscall()
	e.TestRaxRax()
	forkedAt := e.JgeRel32()
	emitLifecycleFailureForTest(e, 103, &doneJumps)
	patchRuntimeJumpForTest(e, forkedAt)
	childAt := e.JzRel32()
	emitLifecycleWaitChildForTest(e, 104, &doneJumps)
	emitSpanCacheShardCheckForTest(
		e, 44, 2, 2*runtimeabi.WorkerSpanHeapV2MediumSpanBytes, 105, &doneJumps,
	)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootLiveCountOffset), 1, 107, &doneJumps,
	)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 108, &doneJumps)
	emitSpanCacheEvictedHeaderCheckForTest(e, 109, &doneJumps)
	emitDirectDetachAndShutdownForTest(e, &relocs, 110, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)

	patchMemoryRuntimeJump(e, childAt, len(e.Buf))
	emitDirectInstallSyscallErrnoFilterForTest(e, linuxSysMunmap, 5, 112)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitSpanCacheChildRequirePackedEIOForTest(e, 114)
	emitSpanCacheChildShardCheckForTest(
		e, 44, 2, 2*runtimeabi.WorkerSpanHeapV2MediumSpanBytes, 115,
	)
	emitSpanCacheChildMetadataStateCheckForTest(
		e, 2, linuxX64MemorySpanStateActive, 117,
	)
	emitWorkerChildExitForTest(e, 0)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func spanCacheEightMiBLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 5000)
	doneJumps := make([]int, 0, 64)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 30, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 2201, 0x6606, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 31, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 32, &doneJumps)
	e.MovR15Rax()
	classes := runtimeabi.WorkerSpanHeapV2SizeClasses()
	for _, classIndex := range append(indexRangeForTest(17, 33), indexRangeForTest(33, 45)...) {
		sizeClass := classes[classIndex]
		spanBytes := runtimeabi.WorkerSpanHeapV2SmallSpanBytes
		if sizeClass > runtimeabi.WorkerSpanHeapV2SmallMaxBytes {
			spanBytes = runtimeabi.WorkerSpanHeapV2MediumSpanBytes
		}
		stride := (sizeClass + 15) &^ 15
		allocations := int(spanBytes/stride) + 1
		emitSpanCacheClassCycleForTest(
			e,
			&relocs,
			uint32(sizeClass),
			allocations,
			33,
			&doneJumps,
		)
	}
	emitSpanCacheShardForTest(e)
	e.MovRaxFromRdiDisp(linuxX64MemorySpanCacheBytesOffset)
	e.CmpRaxImm32(linuxX64MemorySpanCacheMaxBytes)
	bytesAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 34, &doneJumps)
	patchRuntimeJumpForTest(e, bytesAt)

	emitDirectAllocateForTest(e, &relocs, 256, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 35, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 36, &doneJumps)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 37, &doneJumps)
	emitSpanCacheShardForTest(e)
	e.MovRaxFromRdiDisp(linuxX64MemorySpanCacheBytesOffset)
	e.CmpRaxImm32(linuxX64MemorySpanCacheMaxBytes)
	stillBoundedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 38, &doneJumps)
	patchRuntimeJumpForTest(e, stillBoundedAt)
	e.MovEaxFromRdiDisp(linuxX64MemorySpanCacheCountsOffset + 16*4)
	e.TestEaxEax()
	zeroAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 39, &doneJumps)
	patchRuntimeJumpForTest(e, zeroAt)
	e.Emit(0x48, 0x89, 0xdf)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 40, &doneJumps)
	emitLifecycleExitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 41, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func indexRangeForTest(start int, end int) []int {
	result := make([]int, 0, end-start)
	for index := start; index < end; index++ {
		result = append(result, index)
	}
	return result
}

func emitSpanCacheClassCycleForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	sizeClass uint32,
	allocations int,
	failureCode uint32,
	doneJumps *[]int,
) {
	for index := 0; index < allocations; index++ {
		emitDirectAllocateForTest(e, relocs, sizeClass, 16)
		emitLifecycleStatusCheckForTest(
			e, runtimeabi.MemoryRuntimeV2StatusOK, failureCode, doneJumps,
		)
		emitRemoteStoreSharedRecordForTest(e, index)
	}
	for index := 0; index < allocations; index++ {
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

func spanCacheThreeSpanLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 128)
	doneJumps := make([]int, 0, 48)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 2101, 0x5505, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 2, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 3, &doneJumps)
	e.MovR15Rax()
	emitSpanCacheBurstForTest(e, &relocs, 4, &doneJumps)
	emitSpanCacheRootCountsForTest(e, 3, 3, 17, 5, &doneJumps)
	emitSpanCacheDropBurstForTest(e, &relocs, 6, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootLiveCountOffset), 0, 7, &doneJumps,
	)
	emitSpanCacheBoundChecksForTest(e, 8, &doneJumps)
	emitSpanCacheEvictedHeaderCheckForTest(e, 10, &doneJumps)

	emitSpanCacheBurstForTest(e, &relocs, 11, &doneJumps)
	emitSpanCacheRootCountsForTest(e, 3, 3, 17, 12, &doneJumps)
	emitSpanCacheDropBurstForTest(e, &relocs, 13, &doneJumps)
	emitSpanCacheBoundChecksForTest(e, 14, &doneJumps)
	e.Emit(0x48, 0x89, 0xdf)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 16, &doneJumps)
	emitLifecycleExitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 17, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitSpanCacheBurstForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	failureCode uint32,
	doneJumps *[]int,
) {
	for index := 0; index < 17; index++ {
		emitDirectAllocateForTest(e, relocs, 32768, 16)
		emitLifecycleStatusCheckForTest(
			e,
			runtimeabi.MemoryRuntimeV2StatusOK,
			failureCode+uint32(index),
			doneJumps,
		)
		emitRemoteStoreSharedRecordForTest(e, index)
	}
}

func emitSpanCacheDropBurstForTest(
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

func emitSpanCacheRootCountsForTest(
	e *x64.Emitter,
	spanIssued uint32,
	directIssued uint32,
	live uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	for _, check := range []struct {
		offset int
		want   uint32
	}{
		{linuxX64MemoryRootSpanIssuedOffset, spanIssued},
		{linuxX64MemoryRootDirectIssuedOffset, directIssued},
		{linuxX64MemoryRootLiveCountOffset, live},
	} {
		emitDirectRootQwordCheckForTest(
			e, uint32(check.offset), check.want, failureCode, doneJumps,
		)
	}
}

func emitSpanCacheBoundChecksForTest(
	e *x64.Emitter,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitSpanCacheShardForTest(e)
	e.MovEaxFromRdiDisp(
		linuxX64MemorySpanCacheCountsOffset + 44*4,
	)
	e.CmpEaxImm32(2)
	countAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, countAt)
	e.MovRaxFromRdiDisp(linuxX64MemorySpanCacheBytesOffset)
	e.CmpRaxImm32(2 * int32(runtimeabi.WorkerSpanHeapV2MediumSpanBytes))
	bytesAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode+1, doneJumps)
	patchRuntimeJumpForTest(e, bytesAt)
}

func emitSpanCacheEvictedHeaderCheckForTest(
	e *x64.Emitter,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDirectMetadataOffset))
	e.AddRaxImm32(2 * linuxX64MemoryDirectMetadataSlotBytes)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryMetadataKindSpan | linuxX64MemorySpanStateEvicted))
	evictedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, evictedAt)
}

func emitSpanCacheShardForTest(e *x64.Emitter) {
	emitSpanCacheShardAtIndexForTest(e, 0)
}

func emitSpanCacheShardAtIndexForTest(e *x64.Emitter, workerIndex int32) {
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootRemoteArenaOffset))
	e.AddRaxImm32(
		linuxX64MemoryRemoteOwnerRouteBytes +
			workerIndex*linuxX64MemoryRemoteShardBytes,
	)
	e.MovRdiRax()
}

func emitSpanCacheShardAtIndexCheckForTest(
	e *x64.Emitter,
	workerIndex int32,
	classIndex int32,
	wantCount uint32,
	wantBytes uint64,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitSpanCacheShardAtIndexForTest(e, workerIndex)
	e.MovEaxFromRdiDisp(linuxX64MemorySpanCacheCountsOffset + classIndex*4)
	e.CmpEaxImm32(int32(wantCount))
	countAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, countAt)
	e.MovRaxFromRdiDisp(linuxX64MemorySpanCacheBytesOffset)
	e.CmpRaxImm32(int32(wantBytes))
	bytesAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode+1, doneJumps)
	patchRuntimeJumpForTest(e, bytesAt)
}

func emitSpanCacheShardCheckForTest(
	e *x64.Emitter,
	classIndex int32,
	wantCount uint32,
	wantBytes uint64,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitSpanCacheShardForTest(e)
	e.MovEaxFromRdiDisp(linuxX64MemorySpanCacheCountsOffset + classIndex*4)
	e.CmpEaxImm32(int32(wantCount))
	countAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, countAt)
	e.MovRaxFromRdiDisp(linuxX64MemorySpanCacheBytesOffset)
	e.CmpRaxImm32(int32(wantBytes))
	bytesAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode+1, doneJumps)
	patchRuntimeJumpForTest(e, bytesAt)
}

func emitSpanCacheChildRequirePackedEIOForTest(e *x64.Emitter, failureCode uint32) {
	const packedEIO = uint64(5)<<32 |
		uint64(runtimeabi.MemoryRuntimeV2StatusOSError)
	e.Emit(0x48, 0xb9)
	emitWorkerUint64ForTest(e, packedEIO)
	e.Emit(0x48, 0x39, 0xc8)
	statusAt := e.JzRel32()
	emitWorkerChildExitForTest(e, failureCode)
	patchRuntimeJumpForTest(e, statusAt)
}

func emitSpanCacheChildShardCheckForTest(
	e *x64.Emitter,
	classIndex int32,
	wantCount uint32,
	wantBytes uint64,
	failureCode uint32,
) {
	emitSpanCacheShardForTest(e)
	e.MovEaxFromRdiDisp(linuxX64MemorySpanCacheCountsOffset + classIndex*4)
	e.CmpEaxImm32(int32(wantCount))
	countAt := e.JzRel32()
	emitWorkerChildExitForTest(e, failureCode)
	patchRuntimeJumpForTest(e, countAt)
	e.MovRaxFromRdiDisp(linuxX64MemorySpanCacheBytesOffset)
	e.CmpRaxImm32(int32(wantBytes))
	bytesAt := e.JzRel32()
	emitWorkerChildExitForTest(e, failureCode+1)
	patchRuntimeJumpForTest(e, bytesAt)
}

func emitSpanCacheChildMetadataStateCheckForTest(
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
	e.Emit(0x25)
	emitWorkerUint32ForTest(e, linuxX64MemoryMetadataStateMask)
	e.CmpEaxImm32(int32(wantState))
	stateAt := e.JzRel32()
	emitWorkerChildExitForTest(e, failureCode)
	patchRuntimeJumpForTest(e, stateAt)
}
