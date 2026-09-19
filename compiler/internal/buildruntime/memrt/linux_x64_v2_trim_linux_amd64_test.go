//go:build linux && amd64

package memrt

import (
	"os/exec"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64TrimClearsEvictedPageMapLeaf(t *testing.T) {
	candidate, err := buildLinuxX64TrimCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64TrimCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		trimStaleDropLifecycleObjectForTest(),
		"trim-stale-page-map-leaf",
	)
	output, runErr := exec.Command(path).CombinedOutput()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
		t.Fatalf("trim stale drop = %v, output=%q", runErr, output)
	}
	want, _ := runtimeabi.MemoryRuntimeV2FatalMessage("MEMRT2001")
	if string(output) != want {
		t.Fatalf("trim stale output = %q, want %q", output, want)
	}
}

func TestLinuxX64TrimmedMetadataRemapsWithoutIssuedGrowth(t *testing.T) {
	candidate, err := buildLinuxX64TrimCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64TrimCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		trimReuseLifecycleObjectForTest(),
		"trim-metadata-remap",
	)
}

func trimReuseLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 32)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 90, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 4001, 0x2323, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 91, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	for _, size := range []uint32{largeCacheTestExtentBytes, 32768} {
		emitDirectAllocateForTest(e, &relocs, size, 16)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 92, &doneJumps)
		emitLargeCacheDropCurrentForTest(e, &relocs, 93, &doneJumps)
	}
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeTrimV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 94, &doneJumps)
	for _, size := range []uint32{largeCacheTestExtentBytes, 32768} {
		emitDirectAllocateForTest(e, &relocs, size, 16)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 95, &doneJumps)
		emitLargeCacheDropCurrentForTest(e, &relocs, 96, &doneJumps)
	}
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootDirectIssuedOffset), 2, 97, &doneJumps,
	)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootSpanIssuedOffset), 1, 98, &doneJumps,
	)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeTrimV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 99, &doneJumps)
	emitDirectDetachAndShutdownForTest(e, &relocs, 100, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func trimStaleDropLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 24)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 80, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 3901, 0x2222, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 81, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, largeCacheTestExtentBytes, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 82, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 83, &doneJumps)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 84, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeTrimV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 85, &doneJumps)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleFailureForTest(e, 86, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func TestLinuxX64TrimV1AndV2ReleaseCachesPreserveLiveAndAreIdempotent(t *testing.T) {
	candidate, err := buildLinuxX64TrimCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64TrimCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		trimCacheLifecycleObjectForTest(),
		"trim-v1-v2-cache-live-idempotent",
	)
}

func TestLinuxX64TrimDrainsRemoteAcrossIssuedWorkers(t *testing.T) {
	candidate, err := buildLinuxX64TrimCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64TrimCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		trimRemoteLifecycleObjectForTest(),
		"trim-global-remote-drain",
	)
}

func TestLinuxX64TrimV1AndV2MunmapFaultsAreExactAndRetryable(t *testing.T) {
	candidate, err := buildLinuxX64TrimCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64TrimCandidateObject: %v", err)
	}
	for _, v2 := range []bool{false, true} {
		runWorkerNativeMainForTest(
			t,
			addLifecycleRootProbeForTest(candidate),
			trimFaultLifecycleObjectForTest(v2),
			"trim-munmap-fault",
		)
	}
}

func TestLinuxX64TrimRejectsForgedCacheOwnerBeforeShardAccess(t *testing.T) {
	candidate, err := buildLinuxX64TrimCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64TrimCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		trimForgedOwnerLifecycleObjectForTest(),
		"trim-forged-cache-owner",
	)
}

func trimForgedOwnerLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 24)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	// Sixteen bytes past the shared record hold the saved owner route handle.
	e.SubRspImm32(48)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 110, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 4101, 0x2424, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 111, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, largeCacheTestExtentBytes, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 112, &doneJumps)
	emitLargeCacheDropCurrentForTest(e, &relocs, 113, &doneJumps)
	// The cached row names its owner route by handle. A forged handle must be
	// rejected before trim reaches the shard, and the original handle is kept
	// on the stack so the second trim can prove the rejection changed nothing.
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDirectMetadataOffset))
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectOwnerRouteHandleOffset)
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x20)
	e.MovEaxImm32(1)
	e.MovMem64RdiDispRax(linuxX64MemoryDirectOwnerRouteHandleOffset)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeTrimV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted, 114, &doneJumps,
	)
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDirectMetadataOffset))
	e.MovRdiRax()
	e.Emit(0x48, 0x8b, 0x44, 0x24, 0x20)
	e.MovMem64RdiDispRax(linuxX64MemoryDirectOwnerRouteHandleOffset)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeTrimV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 115, &doneJumps)
	emitDirectDetachAndShutdownForTest(e, &relocs, 116, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps, 48)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func trimFaultLifecycleObjectForTest(v2 bool) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 32)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 60, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 3801, 0x2121, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 61, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, largeCacheTestExtentBytes, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 62, &doneJumps)
	emitLargeCacheDropCurrentForTest(e, &relocs, 63, &doneJumps)
	e.MovEaxImm32(57)
	e.Syscall()
	e.TestRaxRax()
	forkedAt := e.JgeRel32()
	emitLifecycleFailureForTest(e, 64, &doneJumps)
	patchRuntimeJumpForTest(e, forkedAt)
	childAt := e.JzRel32()
	emitLifecycleWaitChildForTest(e, 65, &doneJumps)
	emitTrimCallForTest(e, &relocs, v2)
	if v2 {
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 66, &doneJumps)
	} else {
		emitZeroStatusCheckForTest(e, 66, &doneJumps)
	}
	emitLargeCacheAccountingCheckForTest(e, 0, 0, 67, &doneJumps)
	emitLargeCacheMetadataStateCheckForTest(
		e, 0, linuxX64MemoryDirectStateEvicted, 69, &doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 70, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)

	patchMemoryRuntimeJump(e, childAt, len(e.Buf))
	emitDirectInstallSyscallErrnoFilterForTest(e, linuxSysMunmap, 5, 72)
	emitTrimCallForTest(e, &relocs, v2)
	if v2 {
		emitSpanCacheChildRequirePackedEIOForTest(e, 74)
	} else {
		e.CmpRaxImm32(-5)
		statusAt := e.JzRel32()
		emitWorkerChildExitForTest(e, 74)
		patchRuntimeJumpForTest(e, statusAt)
	}
	emitLargeCacheChildAccountingCheckForTest(
		e, 1, largeCacheTestExtentBytes, 75,
	)
	emitLargeCacheChildMetadataStateCheckForTest(
		e, 0, linuxX64MemoryDirectStateDecommitted, 77,
	)
	emitWorkerChildExitForTest(e, 0)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitTrimCallForTest(e *x64.Emitter, relocs *[]tobj.Reloc, v2 bool) {
	symbol := runtimeabi.MemoryBackendTrimSymbol
	if v2 {
		symbol = runtimeabi.MemoryRuntimeTrimV2Symbol
	}
	emitRuntimeCallForTest(e, relocs, symbol)
}

func trimRemoteLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 40)
	doneJumps := make([]int, 0, 40)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 30, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 3701, 0x1919, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 31, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 32, &doneJumps)
	e.MovR15Rax()
	emitDirectAllocateForTest(e, &relocs, largeCacheTestExtentBytes, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 33, &doneJumps)
	emitRemoteStoreSharedRecordForTest(e, 0)
	emitWorkerAttachForTest(e, &relocs, 3702, 0x2020, 0, 2)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 34, &doneJumps)
	e.Emit(0x49, 0x89, 0xd5)
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 35, &doneJumps)
	e.Emit(0x49, 0x89, 0xc6)
	childAt := emitWorkerCloneSetTLSForTest(e, 36, &doneJumps)
	e.Emit(0x41, 0xc7, 0x47, 0x20, 1, 0, 0, 0)
	emitRemoteWaitChildForTest(e, 37, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootRemoteCountOffset), 1, 38, &doneJumps,
	)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeTrimV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 39, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootRemoteCountOffset), 0, 40, &doneJumps,
	)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootLiveCountOffset), 0, 41, &doneJumps,
	)
	emitLargeCacheAccountingCheckForTest(e, 0, 0, 42, &doneJumps)
	emitLargeCacheMetadataStateCheckForTest(
		e, 0, linuxX64MemoryDirectStateEvicted, 44, &doneJumps,
	)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeTrimV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 45, &doneJumps)
	e.Emit(0x48, 0x89, 0xdf)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 46, &doneJumps)
	emitLifecycleExitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 47, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)

	patchMemoryRuntimeJump(e, childAt, len(e.Buf))
	waitAt := len(e.Buf)
	e.Emit(0x41, 0x83, 0x7f, 0x20, 0)
	startedAt := e.JnzRel32()
	e.Emit(0xf3, 0x90)
	waitNextAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, waitNextAt, waitAt)
	patchRuntimeJumpForTest(e, startedAt)
	emitWorkerAttachForTest(e, &relocs, 3702, 0x2020, 13, 3)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 50)
	e.Emit(0x4c, 0x89, 0xeb)
	emitRemoteLoadSharedRecordForTest(e, 0)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 51)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 52)
	e.Emit(0x48, 0x89, 0xdf)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 53)
	emitWorkerChildExitForTest(e, 0)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func trimCacheLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 48)
	doneJumps := make([]int, 0, 48)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 3601, 0x1818, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 2, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 3, &doneJumps)
	e.MovR15Rax()

	emitDirectAllocateForTest(e, &relocs, 65536, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 4, &doneJumps)
	emitRemoteStoreSharedRecordForTest(e, 0)
	e.Emit(0x48, 0x8b, 0x04, 0x24)
	e.Emit(0xc6, 0x00, 0x5a)
	emitDirectAllocateForTest(e, &relocs, largeCacheTestExtentBytes, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 5, &doneJumps)
	emitRemoteStoreSharedRecordForTest(e, 1)
	emitLargeCacheDropCurrentForTest(e, &relocs, 6, &doneJumps)
	emitDirectAllocateForTest(e, &relocs, 32768, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 7, &doneJumps)
	emitRemoteStoreSharedRecordForTest(e, 2)
	emitLargeCacheDropCurrentForTest(e, &relocs, 8, &doneJumps)

	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryBackendTrimSymbol)
	emitZeroStatusCheckForTest(e, 9, &doneJumps)
	emitLargeCacheAccountingCheckForTest(e, 0, 0, 10, &doneJumps)
	emitSpanCacheShardForTest(e)
	e.MovRaxFromRdiDisp(linuxX64MemorySpanCacheBytesOffset)
	e.TestRaxRax()
	spanBytesAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 12, &doneJumps)
	patchRuntimeJumpForTest(e, spanBytesAt)
	emitLargeCacheMetadataStateCheckForTest(
		e, 1, linuxX64MemoryDirectStateEvicted, 13, &doneJumps,
	)
	emitLargeCacheMetadataStateCheckForTest(
		e, 2,
		linuxX64MemoryMetadataKindSpan|linuxX64MemorySpanStateEvicted,
		14, &doneJumps,
	)

	emitRemoteLoadSharedRecordForTest(e, 1)
	emitTrimRequireUnmappedForTest(e, largeCacheTestExtentBytes, 15, &doneJumps)
	emitRemoteLoadSharedRecordForTest(e, 2)
	emitTrimRequireUnmappedForTest(
		e, uint32(runtimeabi.WorkerSpanHeapV2MediumSpanBytes), 16, &doneJumps,
	)
	emitRemoteLoadSharedRecordForTest(e, 0)
	e.Emit(0x41, 0x80, 0x7d, 0x00, 0x5a)
	liveAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 17, &doneJumps)
	patchRuntimeJumpForTest(e, liveAt)

	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeTrimV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 18, &doneJumps)
	emitRemoteLoadSharedRecordForTest(e, 0)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 19, &doneJumps)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 20, &doneJumps)
	emitDirectDetachAndShutdownForTest(e, &relocs, 21, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitTrimRequireUnmappedForTest(
	e *x64.Emitter,
	bytes uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x4c, 0x89, 0xef)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, bytes)
	e.MovEdxImm32(3)
	e.MovEaxImm32(linuxSysMprotect)
	e.Syscall()
	e.CmpRaxImm32(-12)
	unmappedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, unmappedAt)
}
