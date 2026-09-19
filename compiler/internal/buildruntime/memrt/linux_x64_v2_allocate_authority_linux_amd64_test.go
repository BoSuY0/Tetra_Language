//go:build linux && amd64

package memrt

import (
	"fmt"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

type authorityRecordMutationForTest struct {
	name   string
	offset int
	mask   uint64
}

func authorityRecordMutationsForTest() []authorityRecordMutationForTest {
	return []authorityRecordMutationForTest{
		{"generation", linuxX64MemoryAllocatorAuthorityControlOffset, 1 << 32},
		{"reserved-control", linuxX64MemoryAllocatorAuthorityControlOffset, 1 << 3},
		{"provider", linuxX64MemoryAllocatorAuthorityProviderIDOffset, 1},
		{"abi-major", linuxX64MemoryAllocatorAuthorityProviderIDOffset, 1 << 32},
		{"flags", linuxX64MemoryAllocatorAuthorityProviderIDOffset, 1 << 48},
		{"issuer-epoch", linuxX64MemoryAllocatorAuthorityIssuerEpochOffset, 1},
		{"digest-first", linuxX64MemoryAllocatorAuthorityDigestOffset, 1},
		{"digest-second", linuxX64MemoryAllocatorAuthorityDigestOffset + 8, 1},
		{"digest-third", linuxX64MemoryAllocatorAuthorityDigestOffset + 16, 1},
		{"digest-last", linuxX64MemoryAllocatorAuthorityDigestOffset + 24, 1 << 63},
	}
}

func TestLinuxX64AllocateAuthenticatesCompleteAuthorityBeforeMetadata(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	provider := addLifecycleRootProbeForTest(full)
	for _, requested := range []uint32{17, 4097, 32769} {
		for _, mutation := range authorityRecordMutationsForTest() {
			t.Run(fmt.Sprintf("%d/%s", requested, mutation.name), func(t *testing.T) {
				runWorkerNativeMainForTest(
					t, provider,
					allocationAuthorityMutationObjectForTest(
						requested, mutation.offset, mutation.mask, false,
					),
					"allocation-authority-authentication",
				)
			})
		}
	}
}

func TestLinuxX64AllocateRejectsAuthorityBeforeUnmappedMetadata(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	provider := addLifecycleRootProbeForTest(full)
	for _, requested := range []uint32{17, 32769} {
		t.Run(fmt.Sprint(requested), func(t *testing.T) {
			runWorkerNativeMainForTest(t, provider,
				allocationAuthorityMutationObjectForTest(requested,
					linuxX64MemoryAllocatorAuthorityProviderIDOffset, 1, true),
				"allocate-authority-before-metadata")
		})
	}
}

func allocationAuthorityMutationObjectForTest(
	requested uint32, fieldOffset int, mask uint64, unmappedMetadata bool,
) *tobj.Object {
	e := &x64.Emitter{}
	var relocs []tobj.Reloc
	var done []int
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32) // Together with the prologue, reserves 48 bytes for out40.
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &done)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax: root
	emitWorkerAttachForTest(e, &relocs, 7101, 0, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 2, &done)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx: TLS

	// Keep a valid issued handle and domain; change only its authority record.
	// The provider must reject before it allocates metadata or publishes an owner.
	offset := linuxX64MemoryRootProcessAuthorityRecordOffset + fieldOffset
	e.Emit(0x4d, 0x8b, 0xb4, 0x24) // mov r14, [r12+offset]
	emitWorkerUint32ForTest(e, uint32(offset))
	e.Emit(0x48, 0xb8) // movabs rax, mask
	emitWorkerUint64ForTest(e, mask)
	e.Emit(0x49, 0x31, 0x84, 0x24) // xor [r12+offset], rax
	emitWorkerUint32ForTest(e, uint32(offset))
	emitDirectAllocationRecordSentinelForTest(e)
	if unmappedMetadata {
		emitAuthorityMetadataSentinelForTest(e, 1)
	}
	emitDirectAllocateForTest(e, &relocs, requested, 16)
	e.Emit(0x4d, 0x89, 0xb4, 0x24) // mov [r12+offset], r14; preserves status in rax
	emitWorkerUint32ForTest(e, uint32(offset))
	if unmappedMetadata {
		emitAuthorityMetadataSentinelForTest(e, 0)
	}
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 3, &done)
	emitDirectAllocationZeroRecordCheckForTest(e, 4, &done)
	for _, rootOffset := range []int{
		linuxX64MemoryRootLiveCountOffset,
		linuxX64MemoryRootDirectIssuedOffset,
		linuxX64MemoryRootDirectMetadataOffset,
		linuxX64MemoryRootSpanIssuedOffset,
		linuxX64MemoryRootSpanBlockArenaOffset,
		linuxX64MemoryRootPageMapArenaOffset,
	} {
		emitLifecycleRootQwordCheckForTest(e, rootOffset, 0, 5, &done)
	}
	emitDirectDetachAndShutdownForTest(e, &relocs, 6, &done)
	emitDirectAllocationTestEpilogue(e, done)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

// r12 holds the root. Immediate stores preserve the provider's status in rax.
func emitAuthorityMetadataSentinelForTest(e *x64.Emitter, value uint32) {
	for _, offset := range []int{
		linuxX64MemoryRootDirectMetadataOffset,
		linuxX64MemoryRootSpanBlockArenaOffset,
		linuxX64MemoryRootPageMapArenaOffset,
	} {
		e.Emit(0x49, 0xc7, 0x84, 0x24) // mov qword [r12+offset], sign-extended imm32
		emitWorkerUint32ForTest(e, uint32(offset))
		emitWorkerUint32ForTest(e, value)
	}
}
