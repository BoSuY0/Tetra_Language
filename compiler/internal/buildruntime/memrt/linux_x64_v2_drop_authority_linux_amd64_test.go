//go:build linux && amd64

package memrt

import (
	"context"
	"fmt"
	"os/exec"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64DropAuthenticatesCompleteAuthorityBeforeMetadata(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	provider := addLifecycleRootProbeForTest(full)
	for _, requested := range []uint32{17, 32769} {
		for _, finish := range []bool{false, true} {
			for _, mutation := range authorityRecordMutationsForTest() {
				t.Run(fmt.Sprintf("%d/finish-%t/%s", requested, finish, mutation.name),
					func(t *testing.T) {
						path := linkLifecycleConcurrentBinaryForTest(
							t, provider, dropAuthorityMutationObjectForTest(requested, finish, mutation),
							"drop-authority-authentication",
						)
						ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
						defer cancel()
						output, err := exec.CommandContext(ctx, path).CombinedOutput()
						exitErr, ok := err.(*exec.ExitError)
						if !ok || exitErr.ExitCode() != 70 {
							t.Fatalf("invalid authority drop: %v; output=%q", err, output)
						}
						const want = "tetra: fatal memory MEMRT2015 drop_authority_mismatch\n"
						if string(output) != want {
							t.Fatalf("fatal output = %q, want %q", output, want)
						}
					})
			}
		}
	}
}

func dropAuthorityMutationObjectForTest(
	requested uint32, finish bool, mutation authorityRecordMutationForTest,
) *tobj.Object {
	e := &x64.Emitter{}
	var relocs []tobj.Reloc
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitInitCallForTest(e, &relocs)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 90)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax: root
	emitWorkerAttachForTest(e, &relocs, 7102, 0, 0, 1)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 91)
	emitDirectAllocateForTest(e, &relocs, requested, 16)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 92)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)       // mov r13, [rsp]: payload
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08) // mov r14, [rsp+8]: token
	symbol := runtimeabi.MemoryRuntimeDropBeginV2Symbol
	if finish {
		emitDirectDropCallForTest(e, &relocs, symbol)
		emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 93)
		symbol = runtimeabi.MemoryRuntimeDropFinishV2Symbol
	}
	e.Emit(0x48, 0xb8) // movabs rax, mutation mask
	emitWorkerUint64ForTest(e, mutation.mask)
	e.Emit(0x49, 0x31, 0x84, 0x24) // xor [r12+authority_field], rax
	emitWorkerUint32ForTest(e,
		uint32(linuxX64MemoryRootProcessAuthorityRecordOffset+mutation.offset))
	// An authority rejection must win over an unreadable metadata pointer.
	// A misplaced authentication check would crash instead of reporting MEMRT2015.
	emitAuthorityMetadataSentinelForTest(e, 1)
	emitDirectDropCallForTest(e, &relocs, symbol)
	emitWorkerChildExitForTest(e, 99) // An invalid authority must never return to the caller.
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}
