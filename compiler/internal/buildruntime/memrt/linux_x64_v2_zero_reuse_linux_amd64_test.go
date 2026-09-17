//go:build linux && amd64

package memrt

import (
	"fmt"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64MemoryFullProviderZeroesReusedLiveSpanBlocks(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	provider := addLifecycleRootProbeForTest(full)
	for _, size := range runtimeabi.WorkerSpanHeapV2SizeClasses() {
		for _, requested := range []uint64{size - 1, size} {
			t.Run(fmt.Sprint(requested), func(t *testing.T) {
				runWorkerNativeMainForTest(
					t, provider, zeroReusedSpanObjectForTest(uint32(requested)),
					"zero-reused-span",
				)
			})
		}
	}
}

func zeroReusedSpanObjectForTest(requested uint32) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 16)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(96)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 6101, 0x9191, 0, 1)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 2, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx: worker TLS
	emitDirectAllocateForTest(e, &relocs, requested, 16)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 3, &doneJumps,
	)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)       // mov r13, [rsp]: victim
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08) // mov r14, [rsp+8]: token
	emitFillAllocationOutputForTest(e, 0xa5)

	// Keep a neighbor live so dropping the victim cannot decommit its span.
	// OS zero-fill must not hide stale bytes in a reused live span block.
	emitDirectAllocateForTest(e, &relocs, requested, 16)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 4, &doneJumps,
	)
	e.MovRaxFromRspDisp(0)
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x40) // mov [rsp+64], rax
	e.MovRaxFromRspDisp(8)
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x48) // mov [rsp+72], rax
	e.MovRaxFromRspDisp(16)
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x50) // mov [rsp+80], rax
	emitFillAllocationOutputForTest(e, 0x5a)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 5, &doneJumps,
	)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 6, &doneJumps,
	)
	emitDirectAllocateForTest(e, &relocs, requested, 16)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 7, &doneJumps,
	)
	e.MovRaxFromRspDisp(0)
	e.Emit(0x4c, 0x39, 0xe8) // cmp rax, r13
	reusedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 8, &doneJumps)
	patchMemoryRuntimeJump(e, reusedAt, len(e.Buf))
	emitCheckAllocationBytesForTest(e, 0, 0, 9, &doneJumps)
	emitCheckAllocationBytesForTest(e, 64, 0x5a, 10, &doneJumps)

	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08) // replacement token
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 11, &doneJumps,
	)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 12, &doneJumps,
	)
	e.Emit(0x4c, 0x8b, 0x6c, 0x24, 0x40) // neighbor pointer
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x48) // neighbor token
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 13, &doneJumps,
	)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 14, &doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 15, &doneJumps)
	e.XorEaxEax()
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, len(e.Buf))
	}
	e.AddRspImm32(96)
	emitWorkerTestRestoreAndReturn(e)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitFillAllocationOutputForTest(e *x64.Emitter, value uint32) {
	e.MovRaxFromRspDisp(0)
	e.MovRdiRax()
	e.MovRaxFromRspDisp(16)
	e.MovRcxRax()
	e.MovEaxImm32(value)
	e.Emit(0xfc, 0xf3, 0xaa) // cld; rep stosb
}

func emitCheckAllocationBytesForTest(
	e *x64.Emitter, offset int32, value uint32, failure uint32, jumps *[]int,
) {
	e.MovRaxFromRspDisp(offset)
	e.MovRdiRax()
	e.MovRaxFromRspDisp(offset + 16)
	e.MovRcxRax()
	e.MovEaxImm32(value)
	e.Emit(0xfc, 0xf3, 0xae) // cld; repe scasb
	matchedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failure, jumps)
	patchMemoryRuntimeJump(e, matchedAt, len(e.Buf))
}
