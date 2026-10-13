//go:build linux && amd64

package memrt

import (
	"context"
	"os/exec"
	"testing"
	"time"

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

func TestLinuxX64LargeCacheRemapPreservesReusedOldPages(t *testing.T) {
	candidate, err := buildLinuxX64RemoteCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64RemoteCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		largeCacheReusedOldPagesLifecycleObjectForTest(),
		"large-cache-reused-old-pages",
	)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	output, runErr := exec.CommandContext(ctx, path).CombinedOutput()
	if exitErr, ok := runErr.(*exec.ExitError); ok && exitErr.ExitCode() == 125 {
		t.Skip("kernel did not reuse the evicted virtual range")
	}
	if runErr != nil {
		t.Fatalf("real old-address reuse: %v; output=%q", runErr, output)
	}
}

func TestLinuxX64LargeCacheRemapRejectsCorruptOldLeafWithoutCommit(t *testing.T) {
	candidate, err := buildLinuxX64RemoteCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64RemoteCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		largeCacheCorruptOldLeafLifecycleObjectForTest(),
		"large-cache-corrupt-old-leaf",
	)
}

func TestLinuxX64LargeCacheRemapChecksForeignPageOwnership(t *testing.T) {
	candidate, err := buildLinuxX64RemoteCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64RemoteCandidateObject: %v", err)
	}
	for _, mode := range []string{
		"valid-foreign", "wrong-extent", "invalid-state", "invalid-kind",
	} {
		t.Run(mode, func(t *testing.T) {
			runWorkerNativeMainForTest(
				t,
				addLifecycleRootProbeForTest(candidate),
				largeCacheForeignRowLifecycleObjectForTest(mode),
				"large-cache-foreign-"+mode,
			)
		})
	}
}

// The smaller allocation occupies part of the extent just evicted by the
// larger allocation. Its live page-map leaves must survive the larger remap.
func largeCacheReusedOldPagesLifecycleObjectForTest() *tobj.Object {
	const oldBytes = linuxX64MemoryLargeCacheMaxBytes + 4096
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 40)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(64)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax: root
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 120, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 2911, 0xff11, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 121, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx: worker
	emitDirectAllocateForTest(e, &relocs, oldBytes, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 122, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x3c, 0x24) // mov r15, [rsp]: old payload
	emitLargeCacheDropCurrentForTest(e, &relocs, 123, &doneJumps)
	emitDirectAllocateForTest(e, &relocs, largeCacheTestExtentBytes, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 124, &doneJumps)
	e.Emit(0x48, 0x8b, 0x04, 0x24) // mov rax, [rsp]: foreign payload
	e.Emit(0x4c, 0x39, 0xf8)       // cmp rax, r15: foreign >= old start
	inOldStart := e.JaeRel32()
	emitLifecycleFailureForTest(e, 125, &doneJumps)
	patchMemoryRuntimeJump(e, inOldStart, len(e.Buf))
	e.Emit(0x4c, 0x89, 0xfa) // mov rdx, r15
	e.AddRdxImm32(oldBytes)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx: foreign < old end
	inOldEnd := emitWorkerJbRel32(e)
	emitLifecycleFailureForTest(e, 125, &doneJumps)
	patchMemoryRuntimeJump(e, inOldEnd, len(e.Buf))
	e.MovMem64RspDispRax(40)
	e.MovRaxFromRspDisp(8)
	e.MovMem64RspDispRax(48)
	emitDirectAllocateForTest(e, &relocs, oldBytes, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 127, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootDirectIssuedOffset), 2, 128, &doneJumps,
	)
	emitLargeCacheDropCurrentForTest(e, &relocs, 129, &doneJumps)
	e.MovRaxFromRspDisp(40)
	e.MovMem64RspDispRax(0)
	e.MovRaxFromRspDisp(48)
	e.MovMem64RspDispRax(8)
	emitLargeCacheDropCurrentForTest(e, &relocs, 130, &doneJumps)
	emitDirectDetachAndShutdownForTest(e, &relocs, 131, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps, 64)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func largeCacheCorruptOldLeafLifecycleObjectForTest() *tobj.Object {
	const oldBytes = linuxX64MemoryLargeCacheMaxBytes + 4096
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 32)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(64)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax: root
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 140, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 2912, 0xff12, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 141, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx: worker
	emitDirectAllocateForTest(e, &relocs, oldBytes, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 142, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x3c, 0x24) // mov r15, [rsp]: old payload
	emitLargeCacheDropCurrentForTest(e, &relocs, 143, &doneJumps)
	// Reserve the old virtual address so the remap must use a new address.
	e.Emit(0x4c, 0x89, 0xff) // mov rdi, r15
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, oldBytes)
	e.XorEdxEdx()            // PROT_NONE
	e.MovR10dImm32(0x100022) // MAP_FIXED_NOREPLACE | PRIVATE | ANONYMOUS
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff)
	e.Emit(0x45, 0x31, 0xc9)
	e.MovEaxImm32(linuxSysMmap)
	e.Syscall()
	e.Emit(0x4c, 0x39, 0xf8) // cmp rax, r15
	reservedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 144, &doneJumps)
	patchMemoryRuntimeJump(e, reservedAt, len(e.Buf))
	emitLargeCacheOldLeafAddressForTest(e)
	e.MovRdiRax()
	e.MovEaxImm32(1) // deliberately invalid metadata pointer
	e.MovMem64RdiDispRax(0)
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootPageMapNodeCountOffset))
	e.MovMem64RspDispRax(40)
	emitDirectAllocateForTest(e, &relocs, oldBytes, 16)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted, 145, &doneJumps,
	)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootDirectIssuedOffset), 1, 146, &doneJumps,
	)
	emitLargeCacheMetadataStateCheckForTest(
		e, 0, linuxX64MemoryDirectStateEvicted, 147, &doneJumps,
	)
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootPageMapNodeCountOffset))
	e.MovRdxFromRspDisp(40)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	nodesUnchangedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 155, &doneJumps)
	patchMemoryRuntimeJump(e, nodesUnchangedAt, len(e.Buf))
	emitLargeCacheOldLeafAddressForTest(e)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.CmpRaxImm32(1)
	unchangedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 154, &doneJumps)
	patchMemoryRuntimeJump(e, unchangedAt, len(e.Buf))
	// A failed remap must not remove the address reserved above.
	e.Emit(0x4c, 0x89, 0xff) // mov rdi, r15
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, oldBytes)
	e.MovEdxImm32(3)
	e.MovEaxImm32(linuxSysMprotect)
	e.Syscall()
	e.TestRaxRax()
	stillMappedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 148, &doneJumps)
	patchMemoryRuntimeJump(e, stillMappedAt, len(e.Buf))
	emitLargeCacheOldLeafAddressForTest(e)
	e.MovRdiRax()
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDirectMetadataOffset))
	e.MovMem64RdiDispRax(0) // restore the evicted row's tombstone
	emitDirectAllocateForTest(e, &relocs, oldBytes, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 149, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootDirectIssuedOffset), 1, 150, &doneJumps,
	)
	e.Emit(0x4c, 0x89, 0xff) // mov rdi, r15
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, oldBytes)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	unmappedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 151, &doneJumps)
	patchMemoryRuntimeJump(e, unmappedAt, len(e.Buf))
	emitLargeCacheDropCurrentForTest(e, &relocs, 152, &doneJumps)
	emitDirectDetachAndShutdownForTest(e, &relocs, 153, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps, 64)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func largeCacheForeignRowLifecycleObjectForTest(mode string) *tobj.Object {
	const oldBytes = linuxX64MemoryLargeCacheMaxBytes + 4096
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 40)
	doneJumps := make([]int, 0, 40)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(96)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax: root
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 210, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 2913, 0xff13, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 211, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx: worker
	emitDirectAllocateForTest(e, &relocs, oldBytes, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 212, &doneJumps)
	e.MovRaxFromRspDisp(0)
	e.MovR15Rax() // retain the evicted row's old payload
	e.MovMem64RspDispRax(40)
	e.MovRaxFromRspDisp(8)
	e.MovMem64RspDispRax(48)
	emitDirectAllocateForTest(e, &relocs, largeCacheTestExtentBytes, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 213, &doneJumps)
	e.MovRaxFromRspDisp(0)
	e.MovMem64RspDispRax(56) // foreign live payload
	e.MovRaxFromRspDisp(8)
	e.MovMem64RspDispRax(64) // foreign live token
	e.MovRaxFromRspDisp(40)
	e.MovMem64RspDispRax(0)
	e.MovRaxFromRspDisp(48)
	e.MovMem64RspDispRax(8)
	emitLargeCacheDropCurrentForTest(e, &relocs, 214, &doneJumps)
	// Keep the old range occupied so a remap cannot overwrite the poisoned leaf.
	e.Emit(0x4c, 0x89, 0xff) // mov rdi, r15
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, oldBytes)
	if mode == "valid-foreign" {
		e.MovEdxImm32(3) // constructed foreign page is mapped read/write
	} else {
		e.XorEdxEdx()
	}
	e.MovR10dImm32(0x100022) // MAP_FIXED_NOREPLACE | PRIVATE | ANONYMOUS
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff)
	e.Emit(0x45, 0x31, 0xc9)
	e.MovEaxImm32(linuxSysMmap)
	e.Syscall()
	e.Emit(0x4c, 0x39, 0xf8) // cmp rax, r15
	reservedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 215, &doneJumps)
	patchMemoryRuntimeJump(e, reservedAt, len(e.Buf))
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDirectMetadataOffset))
	e.AddRaxImm32(linuxX64MemoryDirectMetadataSlotBytes)
	e.MovMem64RspDispRax(80) // issued foreign row, not an arbitrary pointer
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.MovMem64RspDispRax(72)
	if mode != "wrong-extent" {
		e.Emit(0x4c, 0x89, 0xf8) // mov rax, r15
		e.MovMem64RdiDispRax(linuxX64MemoryDirectPayloadOffset)
		if mode != "valid-foreign" {
			control := uint32(0x7f)
			if mode == "invalid-kind" {
				control = 0x0201
			}
			e.MovEaxImm32(control)
			e.MovMem64RdiDispRax(linuxX64MemoryDirectControlOffset)
		}
	}
	if mode == "valid-foreign" {
		// Check the constructed row's exact state and extent before remap.
		e.MovEaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
		e.CmpEaxImm32(int32(linuxX64MemoryDirectStateLive))
		liveAt := e.JzRel32()
		emitLifecycleFailureForTest(e, 226, &doneJumps)
		patchMemoryRuntimeJump(e, liveAt, len(e.Buf))
		e.MovRaxFromRdiDisp(linuxX64MemoryDirectPayloadOffset)
		e.Emit(0x4c, 0x39, 0xf8) // cmp rax, r15
		payloadAt := e.JzRel32()
		emitLifecycleFailureForTest(e, 227, &doneJumps)
		patchMemoryRuntimeJump(e, payloadAt, len(e.Buf))
		e.MovRaxFromRdiDisp(linuxX64MemoryDirectUsableBytesOffset)
		e.CmpRaxImm32(largeCacheTestExtentBytes)
		sizeAt := e.JzRel32()
		emitLifecycleFailureForTest(e, 228, &doneJumps)
		patchMemoryRuntimeJump(e, sizeAt, len(e.Buf))
	}
	emitLargeCacheOldLeafAddressForTest(e)
	e.MovRdiRax()
	e.MovRaxFromRspDisp(80)
	e.MovMem64RdiDispRax(0)
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootPageMapNodeCountOffset))
	e.MovMem64RspDispRax(88)
	emitDirectAllocateForTest(e, &relocs, oldBytes, 16)
	if mode == "valid-foreign" {
		emitLifecycleStatusCheckForTest(
			e, runtimeabi.MemoryRuntimeV2StatusOK, 216, &doneJumps,
		)
		emitLargeCacheMetadataStateCheckForTest(
			e, 0, linuxX64MemoryDirectStateLive, 218, &doneJumps,
		)
	} else {
		emitLifecycleStatusCheckForTest(
			e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted, 216, &doneJumps,
		)
		emitLargeCacheMetadataStateCheckForTest(
			e, 0, linuxX64MemoryDirectStateEvicted, 218, &doneJumps,
		)
		e.Emit(0x49, 0x8b, 0x84, 0x24)
		emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootPageMapNodeCountOffset))
		e.MovRdxFromRspDisp(88)
		e.Emit(0x48, 0x39, 0xd0)
		nodesUnchangedAt := e.JzRel32()
		emitLifecycleFailureForTest(e, 219, &doneJumps)
		patchMemoryRuntimeJump(e, nodesUnchangedAt, len(e.Buf))
	}
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootDirectIssuedOffset), 2, 217, &doneJumps,
	)
	emitLargeCacheOldLeafAddressForTest(e)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.MovRdxFromRspDisp(80)
	e.Emit(0x48, 0x39, 0xd0)
	leafUnchangedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 220, &doneJumps)
	patchMemoryRuntimeJump(e, leafUnchangedAt, len(e.Buf))
	// Restore the foreign row before any operation that reads its live record.
	e.MovRaxFromRspDisp(80)
	e.MovRdiRax()
	e.MovRaxFromRspDisp(72)
	e.MovMem64RdiDispRax(linuxX64MemoryDirectControlOffset)
	e.MovRaxFromRspDisp(56)
	e.MovMem64RdiDispRax(linuxX64MemoryDirectPayloadOffset)
	emitLargeCacheOldLeafAddressForTest(e)
	e.MovRdiRax()
	if mode == "valid-foreign" {
		e.XorEaxEax()
		e.MovMem64RdiDispRax(0)
	} else {
		e.Emit(0x49, 0x8b, 0x84, 0x24)
		emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDirectMetadataOffset))
		e.MovMem64RdiDispRax(0)
		emitDirectAllocateForTest(e, &relocs, oldBytes, 16)
		emitLifecycleStatusCheckForTest(
			e, runtimeabi.MemoryRuntimeV2StatusOK, 221, &doneJumps,
		)
	}
	e.Emit(0x4c, 0x89, 0xff) // mov rdi, r15
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, oldBytes)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	unmappedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 222, &doneJumps)
	patchMemoryRuntimeJump(e, unmappedAt, len(e.Buf))
	emitLargeCacheDropCurrentForTest(e, &relocs, 223, &doneJumps)
	e.MovRaxFromRspDisp(56)
	e.MovMem64RspDispRax(0)
	e.MovRaxFromRspDisp(64)
	e.MovMem64RspDispRax(8)
	emitLargeCacheDropCurrentForTest(e, &relocs, 224, &doneJumps)
	emitDirectDetachAndShutdownForTest(e, &relocs, 225, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps, 96)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

// Return the page-map leaf for the evicted payload retained in r15.
func emitLargeCacheOldLeafAddressForTest(e *x64.Emitter) {
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootPageMapArenaOffset))
	e.Emit(0x4c, 0x89, 0xf9) // mov rcx, r15
	e.Emit(0x48, 0xc1, 0xe9, 36)
	e.Emit(0x48, 0x81, 0xe1, 0xff, 0x0f, 0, 0)
	e.Emit(0x48, 0x8b, 0x14, 0xc8)
	e.Emit(0x4c, 0x89, 0xf9)
	e.Emit(0x48, 0xc1, 0xe9, 24)
	e.Emit(0x48, 0x81, 0xe1, 0xff, 0x0f, 0, 0)
	e.Emit(0x48, 0x8b, 0x04, 0xca)
	e.Emit(0x4c, 0x89, 0xf9)
	e.Emit(0x48, 0xc1, 0xe9, 12)
	e.Emit(0x48, 0x81, 0xe1, 0xff, 0x0f, 0, 0)
	e.Emit(0x48, 0x8d, 0x04, 0xc8)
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
	// Oversize extents bypass retention but keep an evicted metadata row. Reuse
	// that row several times to prove its old page-map tombstones are retired.
	for index := uint32(0); index < 3; index++ {
		failureCode := uint32(94) + index*4
		emitDirectAllocateForTest(
			e, &relocs, linuxX64MemoryLargeCacheMaxBytes+4096, 16,
		)
		emitLifecycleStatusCheckForTest(
			e, runtimeabi.MemoryRuntimeV2StatusOK, failureCode, &doneJumps,
		)
		emitDirectRootQwordCheckForTest(
			e,
			uint32(linuxX64MemoryRootDirectIssuedOffset),
			1,
			failureCode+1,
			&doneJumps,
		)
		emitLargeCacheDropCurrentForTest(e, &relocs, failureCode+2, &doneJumps)
		emitLargeCacheMetadataStateCheckForTest(
			e,
			0,
			linuxX64MemoryDirectStateEvicted,
			failureCode+3,
			&doneJumps,
		)
	}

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
