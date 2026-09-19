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

// The worker remains process-attached. Only the explicit allocation pair names
// the child. Check both fresh and reused allocations, their exact accounting,
// zeroing, and cleanup after close publishes CLOSING.
func TestLinuxX64ChildDomainAllocatesAndReusesWithExplicitPair(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	provider := addLifecycleRootProbeForTest(full)
	for _, test := range []struct{ requested, usable uint32 }{
		{17, 20}, {4097, 5120}, {32769, 32784},
	} {
		t.Run(fmt.Sprint(test.requested), func(t *testing.T) {
			path := linkLifecycleConcurrentBinaryForTest(t, provider,
				childAllocationMainObjectForTest(test.requested, test.usable),
				"child-allocation-pair")
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			output, err := exec.CommandContext(ctx, path).CombinedOutput()
			if err != nil {
				t.Fatalf("child allocation: %v; output=%q", err, output)
			}
		})
	}
}

func TestLinuxX64ChildAllocationRejectsInvalidAuthorityBeforeMetadata(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	provider := addLifecycleRootProbeForTest(full)
	for _, requested := range []uint32{17, 4097, 32769} {
		for _, mutation := range authorityRecordMutationsForTest() {
			t.Run(fmt.Sprintf("%d/%s", requested, mutation.name), func(t *testing.T) {
				runChildAllocationFailureForTest(t, provider,
					childAllocationFailureObjectForTest(requested, &mutation, -1),
					"child-allocation-authority")
			})
		}
	}
}

func TestLinuxX64ChildAllocationBudgetFailurePrecedesMetadata(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	provider := addLifecycleRootProbeForTest(full)
	t.Run("budget", func(t *testing.T) {
		runChildAllocationFailureForTest(t, provider,
			childAllocationFailureObjectForTest(
				uint32(runtimeabi.MemoryDomainBudgetRequestV2)+1, nil, -1),
			"child-allocation-budget")
	})
	for _, test := range []struct {
		name   string
		offset int
	}{
		{"live-bytes-overflow", linuxX64MemoryDomainLiveBytesOffset},
		{"requested-bytes-overflow", linuxX64MemoryDomainRequestedBytesOffset},
		{"usable-bytes-overflow", linuxX64MemoryDomainUsableBytesOffset},
		{"live-blocks-overflow", linuxX64MemoryDomainLiveBlocksOffset},
	} {
		t.Run(test.name, func(t *testing.T) {
			runChildAllocationFailureForTest(t, provider,
				childAllocationFailureObjectForTest(17, nil, test.offset),
				"child-allocation-overflow")
		})
	}
}

func runChildAllocationFailureForTest(t *testing.T, provider, main *tobj.Object, name string) {
	t.Helper()
	path := linkLifecycleConcurrentBinaryForTest(t, provider, main, name)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if err != nil {
		t.Fatalf("child allocation failure probe: %v; output=%q", err, output)
	}
}

func childAllocationFailureObjectForTest(
	requested uint32, mutation *authorityRecordMutationForTest, overflowOffset int,
) *tobj.Object {
	e := &x64.Emitter{}
	var relocs []tobj.Reloc
	var done []int
	emitWorkerTestPrologue(e)
	e.SubRspImm32(64)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &done)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitDomainBindRequestOwnerForTest(e, &relocs)
	emitWorkerAttachForTest(e, &relocs, 7302, 0, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 2, &done)
	e.Emit(0x48, 0x89, 0xd3)
	emitDomainOpenImmediateForTest(e, &relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainRequestV2, runtimeabi.MemoryDomainOwnerRequestV2,
		8702, runtimeabi.MemoryDomainBudgetRequestV2)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 3, &done)
	e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx
	e.Emit(0x49, 0x89, 0xce) // mov r14, rcx
	want := runtimeabi.MemoryRuntimeV2StatusBudgetExceeded
	if mutation != nil {
		want = runtimeabi.MemoryRuntimeV2StatusStaleHandle
		emitRootLoadRaxForTest(e, linuxX64MemoryRootAllocatorAuthorityArenaOffset)
		e.AddRaxImm32(int32(mutation.offset)) // first child authority row
		e.Emit(0x49, 0x89, 0xc5)              // mov r13, rax: mutated field
		e.Emit(0x48, 0x8b, 0x08)              // mov rcx, [rax]
		e.Emit(0x48, 0x89, 0x4c, 0x24, 40)    // save original qword
		emitTestMovRegImm64(e, testRegRax, mutation.mask)
		e.Emit(0x49, 0x31, 0x45, 0x00) // xor [r13], rax
	} else if overflowOffset >= 0 {
		emitRootLoadRaxForTest(e, linuxX64MemoryRootDomainArenaOffset)
		e.AddRaxImm32(int32(linuxX64MemoryDomainHeaderBytes + overflowOffset))
		e.Emit(0x49, 0x89, 0xc5) // mov r13, rax: mutated child counter
		e.Emit(0x48, 0xc7, 0x00, 0xff, 0xff, 0xff, 0xff)
	}
	emitDirectAllocationRecordSentinelForTest(e)
	emitAuthorityMetadataSentinelForTest(e, 1)
	emitChildAllocatePairForTest(e, &relocs, requested)
	// Restore test corruption using instructions that preserve the status.
	emitAuthorityMetadataSentinelForTest(e, 0)
	if mutation != nil || overflowOffset >= 0 {
		e.Emit(0x49, 0x8b, 0x4d, 0x00)     // mov rcx, [r13]
		e.Emit(0x48, 0x89, 0x4c, 0x24, 56) // retain observed field before restore
	}
	if mutation != nil {
		e.Emit(0x48, 0x8b, 0x4c, 0x24, 40)
		e.Emit(0x49, 0x89, 0x4d, 0x00)
	} else if overflowOffset >= 0 {
		e.Emit(0x49, 0xc7, 0x45, 0x00, 0, 0, 0, 0)
	}
	emitLifecycleStatusCheckForTest(e, want, 4, &done)
	if mutation != nil {
		emitTestMovRegImm64(e, testRegRax, mutation.mask)
		e.Emit(0x48, 0x33, 0x44, 0x24, 40) // xor rax, original
		e.Emit(0x48, 0x3b, 0x44, 0x24, 56) // cmp rax, observed
		emitChildRequireEqualForTest(e, 10, &done)
	} else if overflowOffset >= 0 {
		e.Emit(0x48, 0x8b, 0x44, 0x24, 56)
		e.CmpRaxImm32(-1)
		emitChildRequireEqualForTest(e, 10, &done)
	}
	emitDirectAllocationZeroRecordCheckForTest(e, 5, &done)
	emitChildAllocationCountersForTest(e, 0, 0, 0, 6, &done)
	for _, offset := range []int{
		linuxX64MemoryRootLiveCountOffset,
		linuxX64MemoryRootDirectIssuedOffset,
		linuxX64MemoryRootSpanIssuedOffset,
		linuxX64MemoryRootDirectMetadataOffset,
		linuxX64MemoryRootSpanBlockArenaOffset,
		linuxX64MemoryRootPageMapArenaOffset,
	} {
		emitLifecycleRootQwordCheckForTest(e, offset, 0, 7, &done)
	}
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 8, &done)
	emitDirectDetachAndShutdownForTest(e, &relocs, 9, &done)
	e.XorEaxEax()
	doneAt := len(e.Buf)
	for _, at := range done {
		patchMemoryRuntimeJump(e, at, doneAt)
	}
	e.AddRspImm32(64)
	emitWorkerTestRestoreAndReturn(e)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func childAllocationMainObjectForTest(requested, usable uint32) *tobj.Object {
	e := &x64.Emitter{}
	var relocs []tobj.Reloc
	var done []int
	emitWorkerTestPrologue(e)
	e.SubRspImm32(64) // out40, saved pointer/token, and spare aligned storage
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &done)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax: root
	emitDomainBindRequestOwnerForTest(e, &relocs)
	emitWorkerAttachForTest(e, &relocs, 7301, 0, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 2, &done)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx: process-attached worker
	emitDomainOpenImmediateForTest(e, &relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainRequestV2, runtimeabi.MemoryDomainOwnerRequestV2,
		8701, runtimeabi.MemoryDomainBudgetRequestV2)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 3, &done)
	e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx: actual out16 domain
	e.Emit(0x49, 0x89, 0xce) // mov r14, rcx: actual out16 authority

	for iteration := 0; iteration < 2; iteration++ {
		emitChildAllocatePairForTest(e, &relocs, requested)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 4, &done)
		// The complete output pair must equal the returned child pair, rather
		// than a numerically assumed relationship between the two handles.
		for _, field := range []struct{ offset, compareModRM byte }{
			{24, 0xf8}, // cmp rax, r15
			{32, 0xf0}, // cmp rax, r14
		} {
			e.Emit(0x48, 0x8b, 0x44, 0x24, field.offset)
			e.Emit(0x4c, 0x39, field.compareModRM)
			emitChildRequireEqualForTest(e, 5, &done)
		}
		e.Emit(0x48, 0x8b, 0x44, 0x24, 16)
		e.CmpRaxImm32(int32(usable))
		emitChildRequireEqualForTest(e, 6, &done)
		emitChildAllocationCountersForTest(e, requested, usable, 1, 7, &done)
		e.Emit(0x48, 0x8b, 0x04, 0x24) // mov rax, [rsp]: pointer
		if iteration == 1 {
			e.Emit(0x48, 0x3b, 0x44, 0x24, 48) // cmp rax, [rsp+48]
			emitChildRequireEqualForTest(e, 8, &done)
		}
		e.Emit(0x48, 0x89, 0x44, 0x24, 48)
		// Check the entire usable range, including the class padding. A dirty
		// byte at either end from the first iteration must not survive reuse.
		e.MovRdiRax()
		e.MovEcxImm32(usable)
		zeroLoop := len(e.Buf)
		e.Emit(0x80, 0x3f, 0x00) // cmp byte [rdi], 0
		emitChildRequireEqualForTest(e, 9, &done)
		e.AddRdiImm32(1)
		e.Emit(0xff, 0xc9) // dec ecx
		back := e.JnzRel32()
		patchMemoryRuntimeJump(e, back, zeroLoop)
		e.Emit(0x48, 0x8b, 0x04, 0x24)
		e.Emit(0xc6, 0x00, 0xa5) // mov byte [rax], 0xa5
		e.Emit(0xc6, 0x80)       // mov byte [rax+usable-1], 0x5a
		emitWorkerUint32ForTest(e, usable-1)
		e.Emit(0x5a)
		if iteration == 1 {
			emitDomainCloseRegisterForTest(e, &relocs, 15)
			emitLifecycleStatusCheckForTest(e,
				runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty, 10, &done)
			// CLOSING permits cleanup of the existing allocation, but it must
			// reject a fresh allocation. Preserve the live tuple outside out40.
			e.Emit(0x48, 0x8b, 0x44, 0x24, 8)
			e.Emit(0x48, 0x89, 0x44, 0x24, 40)
			emitChildAllocatePairForTest(e, &relocs, requested)
			emitLifecycleStatusCheckForTest(e,
				runtimeabi.MemoryRuntimeV2StatusBusy, 16, &done)
			emitDirectAllocationZeroRecordCheckForTest(e, 17, &done)
			emitChildAllocationCountersForTest(e, requested, usable, 1, 18, &done)
			e.Emit(0x48, 0x8b, 0x44, 0x24, 48)
			e.Emit(0x48, 0x89, 0x04, 0x24)
			e.Emit(0x48, 0x8b, 0x44, 0x24, 40)
			e.Emit(0x48, 0x89, 0x44, 0x24, 8)
		}
		for _, symbol := range []string{
			runtimeabi.MemoryRuntimeDropBeginV2Symbol,
			runtimeabi.MemoryRuntimeDropFinishV2Symbol,
		} {
			emitTestMovRegRsp(e, testRegRdi, 0)
			emitTestMovRegRsp(e, testRegRsi, 8)
			e.Emit(0x4c, 0x89, 0xfa) // mov rdx, r15
			e.Emit(0x4c, 0x89, 0xf1) // mov rcx, r14
			emitRuntimeCallForTest(e, &relocs, symbol)
			emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 11, &done)
		}
		emitChildAllocationCountersForTest(e, 0, 0, 0, 12, &done)
	}
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 13, &done)
	emitChildAllocatePairForTest(e, &relocs, requested)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusDomainClosed, 19, &done)
	emitDirectAllocationZeroRecordCheckForTest(e, 20, &done)
	emitDirectDetachAndShutdownForTest(e, &relocs, 14, &done)
	e.XorEaxEax()
	doneAt := len(e.Buf)
	for _, at := range done {
		patchMemoryRuntimeJump(e, at, doneAt)
	}
	e.AddRspImm32(64)
	emitWorkerTestRestoreAndReturn(e)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitChildAllocatePairForTest(e *x64.Emitter, relocs *[]tobj.Reloc, requested uint32) {
	emitDomainMovRdiImm64ForTest(e, uint64(requested))
	emitWorkerMovRsiImm64ForTest(e, 16)
	e.Emit(0x4c, 0x89, 0xfa) // mov rdx, r15
	e.Emit(0x4c, 0x89, 0xf1) // mov rcx, r14
	e.Emit(0x49, 0x89, 0xe0) // mov r8, rsp
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeAllocateV2Symbol)
}

func emitChildRequireEqualForTest(e *x64.Emitter, failure uint32, done *[]int) {
	ok := e.JzRel32()
	e.MovEaxImm32(failure)
	*done = append(*done, e.JmpRel32())
	patchMemoryRuntimeJump(e, ok, len(e.Buf))
}

func emitChildAllocationCountersForTest(
	e *x64.Emitter, requested, usable, blocks, failure uint32, done *[]int,
) {
	for _, check := range []struct {
		offset int
		want   uint32
	}{
		{linuxX64MemoryDomainRequestedBytesOffset, requested},
		{linuxX64MemoryDomainUsableBytesOffset, usable},
		{linuxX64MemoryDomainLiveBytesOffset, usable},
		{linuxX64MemoryDomainLiveBlocksOffset, blocks},
		{linuxX64MemoryDomainRemotePendingOffset, 0},
	} {
		emitDomainSlotQwordCheckForTest(e, 0, check.offset, uint64(check.want), failure, done)
	}
}
