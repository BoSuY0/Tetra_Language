//go:build linux && amd64

package memrt

import (
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

type maintenanceBatchCallForTest struct {
	maxItems uint32
	progress uint64
}

type maintenanceCacheExpectationForTest struct {
	rootProbe maintenanceRootProbeForTest
	bytes     uint32
	mappings  uint32
}

func TestLinuxX64WorkerMaintenanceHonorsExactCapAndMore(t *testing.T) {
	runWorkerMaintenanceBatchForTest(
		t,
		"worker-maintenance-exact-cap",
		[]uint32{32769, 32785},
		[]maintenanceBatchCallForTest{
			{maxItems: 1, progress: uint64(1)<<32 | 1},
			{maxItems: 1, progress: 1},
		},
	)
}

func TestLinuxX64WorkerMaintenanceRoundRobinDrainsSpanAndDirect(t *testing.T) {
	runWorkerMaintenanceBatchForTest(
		t,
		"worker-maintenance-span-direct-round-robin",
		[]uint32{20, 32769},
		[]maintenanceBatchCallForTest{{maxItems: 2, progress: 2}},
	)
}

func TestLinuxX64WorkerMaintenanceUsesProcessCacheGovernor(t *testing.T) {
	runWorkerMaintenanceBatchForTest(
		t,
		"worker-maintenance-process-cache-governor",
		[]uint32{20, 32769},
		[]maintenanceBatchCallForTest{{maxItems: 2, progress: 2}},
		maintenanceCacheExpectationForTest{
			bytes:    uint32(runtimeabi.WorkerSpanHeapV2SmallSpanBytes) + 32784,
			mappings: 2,
		},
	)
}

func runWorkerMaintenanceBatchForTest(
	t *testing.T,
	name string,
	requests []uint32,
	calls []maintenanceBatchCallForTest,
	cacheExpectation ...maintenanceCacheExpectationForTest,
) {
	t.Helper()
	if len(cacheExpectation) > 1 {
		t.Fatal("worker maintenance test accepts at most one cache expectation")
	}
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	maintenance, err := BuildLinuxX64MaintenanceObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64MaintenanceObject: %v", err)
	}
	if len(cacheExpectation) == 1 {
		cacheExpectation[0].rootProbe = maintenanceExactRootProbeForTest(t, full)
	}
	mainObject := workerMaintenanceRemoteBatchMainForTest(
		t, requests, calls, cacheExpectation...,
	)
	path := linkMemoryRuntimeObjectsForTest(t, name, mainObject, full, maintenance)
	runLifecycleConcurrentRoundForTest(t, path, 0)
}

func workerMaintenanceRemoteBatchMainForTest(
	t *testing.T,
	requests []uint32,
	calls []maintenanceBatchCallForTest,
	cacheExpectation ...maintenanceCacheExpectationForTest,
) *tobj.Object {
	t.Helper()
	if len(cacheExpectation) > 1 {
		t.Fatal("worker maintenance main accepts at most one cache expectation")
	}
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 48)
	doneJumps := make([]int, 0, 64)
	emitMaintenanceTestPrologue(e)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 100, &doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 3301, 0x9911, 0, 1)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 101, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx (owner TLS)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 102, &doneJumps)
	e.MovR15Rax()
	for index, requested := range requests {
		emitDirectAllocateForTest(e, &relocs, requested, 16, 0)
		emitLifecycleStatusCheckForTest(
			e,
			runtimeabi.MemoryRuntimeV2StatusOK,
			uint32(103+index),
			&doneJumps,
		)
		emitRemoteStoreSharedRecordForTest(e, index)
	}

	emitWorkerAttachForTest(e, &relocs, 3302, 0x9922, 0, 2)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 110, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5) // prepared TLS
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 111, &doneJumps)
	e.Emit(0x49, 0x89, 0xc6)
	childAt := emitWorkerCloneSetTLSForTest(e, 112, &doneJumps)
	e.Emit(0x41, 0xc7, 0x47, 0x20, 1, 0, 0, 0)
	emitRemoteWaitChildForTest(e, 113, &doneJumps)

	for index, call := range calls {
		e.Emit(0x48, 0x89, 0xdf) // mov rdi, rbx
		e.MovEsiImm32(call.maxItems)
		e.MovEdxImm32(1)
		emitRuntimeCallForTest(
			e,
			&relocs,
			runtimeabi.MemoryRuntimeWorkerMaintenanceV1Symbol,
		)
		emitLifecycleStatusCheckForTest(
			e,
			runtimeabi.MemoryRuntimeV2StatusOK,
			uint32(120+index*2),
			&doneJumps,
		)
		e.MovRaxImm64(call.progress)
		e.Emit(0x48, 0x39, 0xc2) // cmp rdx, expected progress
		progressAt := e.JzRel32()
		emitLifecycleFailureForTest(e, uint32(121+index*2), &doneJumps)
		patchRuntimeJumpForTest(e, progressAt)
	}
	if len(cacheExpectation) == 1 {
		emitMaintenanceCacheGovernorCheckForTest(
			e, &relocs, cacheExpectation[0], 134, &doneJumps,
		)
	}
	emitMaintenanceRootCountersZeroViaTelemetryForTest(
		e, &relocs, 140, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xdf) // mov rdi, rbx
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerMaintenanceFlagsOffset)
	e.TestRaxRax()
	flagsAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 146, &doneJumps)
	patchRuntimeJumpForTest(e, flagsAt)

	e.Emit(0x48, 0x89, 0xdf)
	e.MovEsiImm32(uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 147, &doneJumps,
	)
	// Shutdown is reachable only from FROZEN; the exit coordinator runs the
	// whole trim/freeze/shutdown/seal sequence the binding contract requires.
	emitLifecycleExitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 148, &doneJumps,
	)
	e.XorEaxEax()
	parentDoneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, parentDoneAt)
	}
	e.Emit(0x89, 0xc3)
	emitDirectMunmapSharedPointerForTest(e, 0x18, lifecycleChildStackBytes)
	e.MovRdiR15()
	e.MovEsiImm32(lifecycleSharedBytes)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.Emit(0x89, 0xd8)
	e.AddRspImm32(112)
	e.PopR15()
	e.PopR14()
	e.PopR13()
	e.PopR12()
	e.PopRbx()
	e.Ret()

	patchMemoryRuntimeJump(e, childAt, len(e.Buf))
	waitAt := len(e.Buf)
	e.Emit(0x41, 0x83, 0x7f, 0x20, 0)
	startedAt := e.JnzRel32()
	e.Emit(0xf3, 0x90)
	waitJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, waitJumpAt, waitAt)
	patchRuntimeJumpForTest(e, startedAt)
	emitWorkerAttachForTest(e, &relocs, 3302, 0x9922, 13, 3)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 150)
	e.Emit(0x4c, 0x89, 0xeb) // preserve child TLS
	for index := range requests {
		emitRemoteLoadSharedRecordForTest(e, index)
		emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
		emitWorkerChildStatusOrExitForTest(
			e, runtimeabi.MemoryRuntimeV2StatusOK, uint32(151+index*2),
		)
		emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
		emitWorkerChildStatusOrExitForTest(
			e, runtimeabi.MemoryRuntimeV2StatusOK, uint32(152+index*2),
		)
	}
	e.Emit(0x48, 0x89, 0xdf)
	e.MovEsiImm32(uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 160)
	emitWorkerChildExitForTest(e, 0)

	mainObject := memoryRuntimeMainObjectForTest(e.Buf, relocs)
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementUsesMemoryV1|tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatalf("worker maintenance batch profile: %v", err)
	}
	mainObject.RequirementProfile = &profile
	return mainObject
}

func emitMaintenanceCacheGovernorCheckForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	expectation maintenanceCacheExpectationForTest,
	failureCode uint32,
	doneJumps *[]int,
) {
	for index, row := range []struct {
		offset int32
		want   uint32
	}{
		{linuxX64MemoryRootCachedVirtualBytesOffset, expectation.bytes},
		{linuxX64MemoryRootCachedMappingCountOffset, expectation.mappings},
		{linuxX64MemoryRootCachedVirtualPeakOffset, expectation.bytes},
		{linuxX64MemoryRootCachedMappingPeakOffset, expectation.mappings},
		{linuxX64MemoryRootCacheRejectionCountOffset, 0},
		{linuxX64MemoryRootCacheEvictionCountOffset, 0},
		{linuxX64MemoryRootCachedVirtualCapOffset, 40 * 1024 * 1024},
		{linuxX64MemoryRootCachedMappingCapOffset, 106},
	} {
		emitMaintenanceLoadExactRootForTest(e, relocs, expectation.rootProbe)
		e.MovRdiRax()
		e.MovRdxFromRdiDisp(row.offset)
		e.CmpRdxImm32(int32(row.want))
		matchedAt := e.JzRel32()
		emitLifecycleFailureForTest(e, failureCode+uint32(index), doneJumps)
		patchRuntimeJumpForTest(e, matchedAt)
	}
}

func emitMaintenanceRootCountersZeroViaTelemetryForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitMaintenanceRootCountersViaTelemetryForTest(
		e,
		relocs,
		0,
		0,
		failureCode,
		doneJumps,
	)
}

func emitMaintenanceRootCountersViaTelemetryForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	remotePending uint32,
	liveAllocations uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x31, 0xff) // xor edi, edi
	e.Emit(0x31, 0xf6) // xor esi, esi
	e.XorEdxEdx()
	emitRuntimeCallForTest(
		e, relocs, runtimeabi.MemoryRuntimeTelemetrySnapshotV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, failureCode, doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx (snapshot bytes)
	e.Emit(0x31, 0xff)       // xor edi, edi
	e.Emit(0x4c, 0x89, 0xee) // mov rsi, r13
	e.MovEdxImm32(3)
	e.MovR10dImm32(0x22)
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff)
	e.Emit(0x45, 0x31, 0xc9)
	e.MovEaxImm32(linuxSysMmap)
	e.Syscall()
	e.TestRaxRax()
	mappedAt := e.JgeRel32()
	emitLifecycleFailureForTest(e, failureCode+1, doneJumps)
	patchRuntimeJumpForTest(e, mappedAt)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax (snapshot)
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.Emit(0x4c, 0x89, 0xee) // mov rsi, r13
	e.XorEdxEdx()
	emitRuntimeCallForTest(
		e, relocs, runtimeabi.MemoryRuntimeTelemetrySnapshotV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, failureCode+2, doneJumps,
	)

	// The process directory entry is first. Resolve its record offset and
	// verify the root-backed counters exposed by the public snapshot ABI.
	e.Emit(0x49, 0x8b, 0x44, 0x24, 0x78) // mov rax, [r12+120]
	e.Emit(0x4c, 0x01, 0xe0)             // add rax, r12
	for index, row := range []struct {
		counter runtimeabi.MemoryTelemetryV4CounterID
		want    uint32
	}{
		{runtimeabi.MemoryTelemetryV4CounterRemotePending, remotePending},
		{runtimeabi.MemoryTelemetryV4CounterLiveAllocations, liveAllocations},
	} {
		e.Emit(0x48, 0x8b, 0x90) // mov rdx, [rax+counter value]
		emitWorkerUint32ForTest(
			e,
			uint32(row.counter-1)*linuxX64MemoryTelemetryRecordBytes+8,
		)
		e.CmpRdxImm32(int32(row.want))
		matchedAt := e.JzRel32()
		emitLifecycleFailureForTest(
			e, failureCode+3+uint32(index), doneJumps,
		)
		patchRuntimeJumpForTest(e, matchedAt)
	}

	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.Emit(0x4c, 0x89, 0xee) // mov rsi, r13
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	unmappedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode+5, doneJumps)
	patchRuntimeJumpForTest(e, unmappedAt)
}
