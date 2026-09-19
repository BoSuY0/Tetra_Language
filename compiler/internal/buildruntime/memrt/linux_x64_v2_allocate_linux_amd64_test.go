//go:build linux && amd64

package memrt

import (
	"encoding/binary"
	"math"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64DirectAllocationCandidateBirthsExecutableTokens(t *testing.T) {
	// The owner frees both mappings before it detaches, so the drop candidate
	// is the smallest object that carries every entry this main calls.
	candidate, err := buildLinuxX64DirectDropCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DirectDropCandidateObject: %v", err)
	}
	mainObject := directAllocationLifecycleObjectForTest()
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		mainObject,
		"direct-allocation-token-birth",
	)
}

func TestLinuxX64DirectAllocationCandidateRejectsWithoutMutation(t *testing.T) {
	candidate, err := buildLinuxX64DirectAllocationCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DirectAllocationCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		directAllocationValidationObjectForTest(),
		"direct-allocation-validation",
	)
}

func TestLinuxX64DirectAllocationCandidateRollsBackMmapFailure(t *testing.T) {
	candidate, err := buildLinuxX64DirectAllocationCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DirectAllocationCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		directAllocationMmapFailureObjectForTest(),
		"direct-allocation-mmap-failure",
	)
}

func TestLinuxX64DirectAllocationCandidateRollsBackMprotectFailure(t *testing.T) {
	candidate, err := buildLinuxX64DirectAllocationCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DirectAllocationCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		directAllocationMprotectFailureObjectForTest(),
		"direct-allocation-mprotect-failure",
	)
}

func TestLinuxX64DirectAllocationCandidateSerializesConcurrentTokenBirth(
	t *testing.T,
) {
	// Each child frees its mapping before it detaches, so the binary needs the
	// drop entries as well as allocate.
	candidate, err := buildLinuxX64DirectDropCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DirectDropCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		directAllocationConcurrentObjectForTest(),
		"direct-allocation-concurrent-token-birth",
	)
	for round := 0; round < 100; round++ {
		runLifecycleConcurrentRoundForTest(t, path, round)
	}
}

func directAllocationLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 12)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	// The allocation record spans five slots, so the frame is 48 bytes.
	e.SubRspImm32(48)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		1,
		&doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 101, 0x1234, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		2,
		&doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx

	emitDirectAllocationRecordSentinelForTest(e)
	emitDirectAllocateForTest(e, &relocs, 0, 16)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		3,
		&doneJumps,
	)
	emitDirectAllocationZeroRecordCheckForTest(e, 4, &doneJumps)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootLiveCountOffset,
		0,
		5,
		&doneJumps,
	)

	emitDirectAllocationRecordSentinelForTest(e)
	emitDirectAllocateForTest(e, &relocs, 32, 16)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusResourceExhausted,
		6,
		&doneJumps,
	)
	emitDirectAllocationZeroRecordCheckForTest(e, 7, &doneJumps)

	emitDirectAllocationRecordSentinelForTest(e)
	emitDirectAllocateForTest(e, &relocs, 32769, 16)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		8,
		&doneJumps,
	)
	emitDirectAllocationNonzeroRecordCheckForTest(e, 32784, 9, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)       // mov r13, [rsp]
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08) // mov r14, [rsp+8]
	e.Emit(0x41, 0xc6, 0x45, 0x00, 0x5a) // mov byte [r13], 0x5a
	e.Emit(0x41, 0x80, 0x7d, 0x00, 0x5a) // cmp byte [r13], 0x5a
	writableAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 10, &doneJumps)
	patchRuntimeJumpForTest(e, writableAt)
	emitDirectMetadataCheckForTest(e, 0, 11, &doneJumps)

	emitDirectAllocationRecordSentinelForTest(e)
	emitDirectAllocateForTest(e, &relocs, 32769, 16)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		12,
		&doneJumps,
	)
	emitDirectAllocationNonzeroRecordCheckForTest(e, 32784, 13, &doneJumps)
	e.Emit(0x4c, 0x39, 0x2c, 0x24) // cmp [rsp], r13
	pointerUniqueAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, 14, &doneJumps)
	patchRuntimeJumpForTest(e, pointerUniqueAt)
	e.Emit(0x4c, 0x39, 0x74, 0x24, 0x08) // cmp [rsp+8], r14
	tokenUniqueAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, 15, &doneJumps)
	patchRuntimeJumpForTest(e, tokenUniqueAt)
	emitDirectMetadataCheckForTest(e, 1, 16, &doneJumps)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootLiveCountOffset,
		2,
		17,
		&doneJumps,
	)
	emitDirectRootQwordCheckForTest(
		e,
		linuxX64MemoryRootDirectIssuedOffset,
		2,
		18,
		&doneJumps,
	)

	// Two mappings are still live, and a remote publisher can never mutate a
	// closed route: detach refuses to close a route with a nonzero owner-live
	// count. The owner frees both and only then detaches.
	e.Emit(0x48, 0x89, 0xdf) // mov rdi, rbx
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusBusy,
		19,
		&doneJumps,
	)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		20,
		&doneJumps,
	)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		21,
		&doneJumps,
	)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)       // mov r13, [rsp]
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08) // mov r14, [rsp+8]
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		22,
		&doneJumps,
	)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		23,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootLiveCountOffset,
		0,
		24,
		&doneJumps,
	)
	e.Emit(0x48, 0x89, 0xdf) // mov rdi, rbx
	e.MovEsiImm32(uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		25,
		&doneJumps,
	)
	emitDirectAllocationTestEpilogue(e, doneJumps, 48)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func directAllocationValidationObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 16)
	doneJumps := make([]int, 0, 48)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitDirectAllocateInvalidOutputForTest(e, &relocs, false)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
		28,
		&doneJumps,
	)
	emitDirectAllocateInvalidOutputForTest(e, &relocs, true)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
		29,
		&doneJumps,
	)

	emitDirectAllocationRecordSentinelForTest(e)
	emitDirectAllocateForTest(e, &relocs, 32769, 16)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusNotInitialized,
		30,
		&doneJumps,
	)
	emitDirectAllocationZeroRecordCheckForTest(e, 31, &doneJumps)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		32,
		&doneJumps,
	)

	emitDirectAllocationRecordSentinelForTest(e)
	emitDirectAllocateForTest(e, &relocs, 0, 16)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		33,
		&doneJumps,
	)
	emitDirectAllocationZeroRecordCheckForTest(e, 34, &doneJumps)

	emitDirectAllocationRecordSentinelForTest(e)
	emitDirectAllocateForTest(e, &relocs, 32769, 16)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached,
		35,
		&doneJumps,
	)
	emitDirectAllocationZeroRecordCheckForTest(e, 36, &doneJumps)

	emitWorkerAttachForTest(e, &relocs, 201, 0x5678, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		37,
		&doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
	emitWorkerSetControlForTest(e, 2, linuxX64MemoryWorkerStateActive)
	emitDirectAllocationRecordSentinelForTest(e)
	emitDirectAllocateForTest(e, &relocs, 32769, 16)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached,
		38,
		&doneJumps,
	)
	emitDirectAllocationZeroRecordCheckForTest(e, 39, &doneJumps)
	emitWorkerSetControlForTest(e, 1, linuxX64MemoryWorkerStateActive)

	const processAuthority = uint64(linuxX64MemoryProcessAllocatorAuthorityHandle)
	tests := []struct {
		requested uint64
		alignment uint64
		domain    uint64
		authority uint64
		status    runtimeabi.MemoryRuntimeV2StatusCode
	}{
		{32769, 16, runtimeabi.MemoryProcessRootDomainHandleV2, 0,
			runtimeabi.MemoryRuntimeV2StatusInvalidArgument},
		{32769, 0, runtimeabi.MemoryProcessRootDomainHandleV2, processAuthority,
			runtimeabi.MemoryRuntimeV2StatusUnsupportedAlignment},
		{32769, 3, runtimeabi.MemoryProcessRootDomainHandleV2, processAuthority,
			runtimeabi.MemoryRuntimeV2StatusUnsupportedAlignment},
		{32769, 32, runtimeabi.MemoryProcessRootDomainHandleV2, processAuthority,
			runtimeabi.MemoryRuntimeV2StatusUnsupportedAlignment},
		{uint64(math.MaxInt64) - 14, 16,
			runtimeabi.MemoryProcessRootDomainHandleV2, processAuthority,
			runtimeabi.MemoryRuntimeV2StatusSizeOverflow},
		// An unissued child handle is stale now that child allocation is supported.
		{32769, 16, 0x0000000100000002, processAuthority,
			runtimeabi.MemoryRuntimeV2StatusStaleHandle},
		// An authority whose arena slot is EMPTY is stale for the process domain.
		{32769, 16, runtimeabi.MemoryProcessRootDomainHandleV2, 0x0000000100000002,
			runtimeabi.MemoryRuntimeV2StatusStaleHandle},
	}
	for index, test := range tests {
		emitDirectAllocationRecordSentinelForTest(e)
		emitDirectAllocateValuesForTest(
			e,
			&relocs,
			test.requested,
			test.alignment,
			test.domain,
			test.authority,
		)
		emitLifecycleStatusCheckForTest(
			e,
			test.status,
			uint32(40+index),
			&doneJumps,
		)
		emitDirectAllocationZeroRecordCheckForTest(
			e,
			uint32(50+index),
			&doneJumps,
		)
	}
	emitDirectRootQwordCheckForTest(
		e,
		linuxX64MemoryRootDirectIssuedOffset,
		0,
		60,
		&doneJumps,
	)
	emitDirectRootQwordCheckForTest(
		e,
		linuxX64MemoryRootDirectMetadataOffset,
		0,
		61,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootLiveCountOffset,
		0,
		62,
		&doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 63, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func directAllocationMmapFailureObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 8)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		70,
		&doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 301, 0x9abc, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		71,
		&doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx
	e.Emit(0x48, 0xc7, 0x04, 0x24, 0, 0, 0, 0)
	e.Emit(0x48, 0xc7, 0x44, 0x24, 0x08, 0, 0, 0, 0)
	e.MovEdiImm32(linuxRLimitASForTest)
	e.Emit(0x48, 0x89, 0xe6) // mov rsi, rsp
	e.MovEaxImm32(linuxSetrlimitSyscallForTest)
	e.Syscall()
	e.TestRaxRax()
	limitAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 72, &doneJumps)
	patchRuntimeJumpForTest(e, limitAt)
	emitDirectAllocationRecordSentinelForTest(e)
	emitDirectAllocateForTest(e, &relocs, 32769, 16)
	const packedENOMEM = uint64(12)<<32 |
		uint64(runtimeabi.MemoryRuntimeV2StatusOSError)
	emitWorkerPackedStatusCheckForTest(e, packedENOMEM, 73, &doneJumps)
	emitDirectAllocationZeroRecordCheckForTest(e, 74, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e,
		linuxX64MemoryRootDirectIssuedOffset,
		0,
		75,
		&doneJumps,
	)
	emitDirectRootQwordCheckForTest(
		e,
		linuxX64MemoryRootDirectMetadataOffset,
		0,
		76,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootLiveCountOffset,
		0,
		77,
		&doneJumps,
	)
	e.Emit(0x48, 0x89, 0xdf) // mov rdi, rbx
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		78,
		&doneJumps,
	)
	emitLifecycleExitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		79,
		&doneJumps,
	)
	emitDirectAllocationTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func directAllocationMprotectFailureObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 8)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		80,
		&doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 401, 0xdef0, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		81,
		&doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx
	// Only the allocation commit (PROT_READ|PROT_WRITE) fails: the exit
	// coordinator's PROT_READ seals must still succeed afterwards.
	emitDirectInstallSyscallArgErrnoFilterForTest(e, linuxSysMprotect, 2, 3, 5, 82)
	emitDirectAllocationRecordSentinelForTest(e)
	emitDirectAllocateForTest(e, &relocs, 32769, 16)
	const packedEIO = uint64(5)<<32 |
		uint64(runtimeabi.MemoryRuntimeV2StatusOSError)
	emitWorkerPackedStatusCheckForTest(e, packedEIO, 84, &doneJumps)
	emitDirectAllocationZeroRecordCheckForTest(e, 85, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e,
		linuxX64MemoryRootDirectIssuedOffset,
		0,
		86,
		&doneJumps,
	)
	emitDirectRootQwordCheckForTest(
		e,
		linuxX64MemoryRootDirectEpochOffset,
		0,
		87,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootLiveCountOffset,
		0,
		88,
		&doneJumps,
	)
	emitDirectRootNonzeroCheckForTest(
		e,
		linuxX64MemoryRootDirectMetadataOffset,
		89,
		&doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 90, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func directAllocationConcurrentObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 20)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		110,
		&doneJumps,
	)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 111, &doneJumps)
	e.MovR15Rax()
	emitWorkerAttachForTest(e, &relocs, 501, 0x1111, 0, 2)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		112,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
	e.Emit(0x49, 0x89, 0x17) // mov [r15], rdx
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 113, &doneJumps)
	e.Emit(0x49, 0x89, 0xc6)       // mov r14, rax
	e.Emit(0x49, 0x89, 0x47, 0x08) // mov [r15+8], rax
	firstChildAt := emitWorkerCloneSetTLSForTest(e, 114, &doneJumps)

	emitWorkerAttachForTest(e, &relocs, 502, 0x2222, 0, 2)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		115,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5)       // mov r13, rdx
	e.Emit(0x49, 0x89, 0x57, 0x10) // mov [r15+16], rdx
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 116, &doneJumps)
	e.Emit(0x49, 0x89, 0xc6)       // mov r14, rax
	e.Emit(0x49, 0x89, 0x47, 0x18) // mov [r15+24], rax
	secondChildAt := emitWorkerCloneSetTLSForTest(e, 117, &doneJumps)
	e.Emit(0x41, 0xc7, 0x47, 0x20, 1, 0, 0, 0) // start = 1
	emitLifecycleWaitChildForTest(e, 118, &doneJumps)
	emitLifecycleWaitChildForTest(e, 119, &doneJumps)
	e.Emit(0x49, 0x8b, 0x47, 0x28) // mov rax, [r15+40]
	e.TestRaxRax()
	firstTokenAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, 120, &doneJumps)
	patchRuntimeJumpForTest(e, firstTokenAt)
	e.Emit(0x49, 0x8b, 0x57, 0x30) // mov rdx, [r15+48]
	e.Emit(0x48, 0x85, 0xd2)       // test rdx, rdx
	secondTokenAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, 121, &doneJumps)
	patchRuntimeJumpForTest(e, secondTokenAt)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	uniqueAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, 122, &doneJumps)
	patchRuntimeJumpForTest(e, uniqueAt)
	emitDirectRootQwordCheckForTest(
		e,
		linuxX64MemoryRootDirectIssuedOffset,
		2,
		123,
		&doneJumps,
	)
	// Both children freed their mapping before detaching.
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootLiveCountOffset,
		0,
		124,
		&doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		linuxX64MemoryRootWorkerCountOffset,
		0,
		125,
		&doneJumps,
	)
	e.XorEaxEax()
	parentDoneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, parentDoneAt)
	}
	e.Emit(0x89, 0xc3) // mov ebx, eax
	emitDirectMunmapSharedPointerForTest(e, 8, lifecycleChildStackBytes)
	emitDirectMunmapSharedPointerForTest(e, 24, lifecycleChildStackBytes)
	e.MovRdiR15()
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, lifecycleSharedBytes)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.Emit(0x89, 0xd8) // mov eax, ebx
	emitWorkerTestRestoreAndReturn(e)

	firstChildTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, firstChildAt, firstChildTarget)
	emitDirectConcurrentChildForTest(e, &relocs, 501, 0x1111, 0, 130)

	secondChildTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, secondChildAt, secondChildTarget)
	emitDirectConcurrentChildForTest(e, &relocs, 502, 0x2222, 8, 140)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitDirectConcurrentChildForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	workerID uint32,
	scheduler uint32,
	tokenOffset byte,
	failureCode uint32,
) {
	waitAt := len(e.Buf)
	e.Emit(0x41, 0x83, 0x7f, 0x20, 0x00) // cmp dword [r15+32], 0
	startedAt := e.JnzRel32()
	e.Emit(0xf3, 0x90)
	waitJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, waitJumpAt, waitAt)
	patchRuntimeJumpForTest(e, startedAt)
	emitWorkerAttachForTest(e, relocs, workerID, scheduler, 13, 3)
	emitWorkerChildStatusOrExitForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		failureCode,
	)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx (child TLS)
	e.SubRspImm32(48)        // out40 plus alignment padding
	emitDirectAllocateForTest(e, relocs, 32769, 16)
	emitWorkerChildStatusOrExitForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		failureCode+1,
	)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)       // mov r13, [rsp]
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08) // mov r14, [rsp+8]
	e.Emit(0x4c, 0x89, 0xf0)             // mov rax, r14
	e.Emit(0x49, 0x89, 0x47, 0x28+tokenOffset)
	e.AddRspImm32(48)
	// The token is already published, so the mapping has served its purpose.
	// The child frees it before detaching: detach cannot close a route whose
	// owner-live count is nonzero.
	emitDirectDropCallForTest(e, relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitWorkerChildStatusOrExitForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		failureCode+2,
	)
	emitDirectDropCallForTest(e, relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitWorkerChildStatusOrExitForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		failureCode+3,
	)
	e.Emit(0x48, 0x89, 0xdf) // mov rdi, rbx
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitWorkerChildStatusOrExitForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		failureCode+4,
	)
	emitWorkerChildExitForTest(e, 0)
}

func emitDirectMunmapSharedPointerForTest(
	e *x64.Emitter,
	offset byte,
	bytes uint32,
) {
	e.Emit(0x49, 0x8b, 0x7f, offset) // mov rdi, [r15+offset]
	e.Emit(0x48, 0x85, 0xff)         // test rdi, rdi
	notMappedAt := e.JzRel32()
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, bytes)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	patchRuntimeJumpForTest(e, notMappedAt)
}

// emitDirectAllocateForTest allocates from the process domain with the exact
// process allocator authority and out40 at rsp.
func emitDirectAllocateForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	requested uint32,
	alignment uint32,
	// The maintenance lane passes a fourth, unused selector; accepting it
	// variadically keeps both lanes' call sites compiling unchanged.
	_ ...uint32,
) {
	emitDirectAllocateValuesForTest(
		e,
		relocs,
		uint64(requested),
		uint64(alignment),
		runtimeabi.MemoryProcessRootDomainHandleV2,
		linuxX64MemoryProcessAllocatorAuthorityHandle,
	)
}

func emitDirectAllocateValuesForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	requested uint64,
	alignment uint64,
	domain uint64,
	authority uint64,
) {
	emitDomainMovRdiImm64ForTest(e, requested)
	emitWorkerMovRsiImm64ForTest(e, alignment)
	emitWorkerMovRdxImm64(e, domain)
	e.Emit(0x48, 0xb9) // movabs rcx, allocator authority
	emitWorkerUint64ForTest(e, authority)
	e.Emit(0x49, 0x89, 0xe0) // mov r8, rsp
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeAllocateV2Symbol)
}

func emitDirectAllocateInvalidOutputForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	misaligned bool,
) {
	emitDomainMovRdiImm64ForTest(e, 32769)
	emitWorkerMovRsiImm64ForTest(e, 16)
	emitWorkerMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0xb9) // movabs rcx, process allocator authority
	emitWorkerUint64ForTest(e, linuxX64MemoryProcessAllocatorAuthorityHandle)
	if misaligned {
		e.Emit(0x4c, 0x8d, 0x44, 0x24, 0x01) // lea r8, [rsp+1]
	} else {
		e.Emit(0x45, 0x31, 0xc0) // xor r8d, r8d
	}
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeAllocateV2Symbol)
}

func emitDirectDetachAndShutdownForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	failureCode uint32,
	doneJumps *[]int,
	rootProbe ...maintenanceRootProbeForTest,
) {
	e.Emit(0x48, 0x89, 0xdf) // mov rdi, rbx
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		failureCode,
		doneJumps,
	)
	emitDomainUnbindForgedOwnersForTest(e, relocs, rootProbe...)
	emitLifecycleExitCallForTest(e, relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		failureCode+1,
		doneJumps,
	)
}

func emitDirectAllocationRecordSentinelForTest(e *x64.Emitter) {
	for _, offset := range []byte{0, 8, 16, 24, 32} {
		e.Emit(0x48, 0xc7, 0x44, 0x24, offset, 0x7f, 0, 0, 0)
	}
}

func emitDirectAllocationZeroRecordCheckForTest(
	e *x64.Emitter,
	failureCode uint32,
	doneJumps *[]int,
) {
	for _, offset := range []byte{0, 8, 16, 24, 32} {
		e.Emit(0x48, 0x8b, 0x44, 0x24, offset) // mov rax, [rsp+offset]
		e.TestRaxRax()
		zeroAt := e.JzRel32()
		emitLifecycleFailureForTest(e, failureCode, doneJumps)
		patchRuntimeJumpForTest(e, zeroAt)
	}
}

func emitDirectAllocationNonzeroRecordCheckForTest(
	e *x64.Emitter,
	usable uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	for _, offset := range []byte{0, 8} {
		e.Emit(0x48, 0x8b, 0x44, 0x24, offset) // mov rax, [rsp+offset]
		e.TestRaxRax()
		nonzeroAt := e.JnzRel32()
		emitLifecycleFailureForTest(e, failureCode, doneJumps)
		patchRuntimeJumpForTest(e, nonzeroAt)
	}
	e.Emit(0x48, 0x8b, 0x44, 0x24, 0x10) // mov rax, [rsp+16]
	e.CmpRaxImm32(int32(usable))
	usableAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, usableAt)
	e.Emit(0x48, 0x8b, 0x04, 0x24)          // mov rax, [rsp]
	e.Emit(0x48, 0xf7, 0xc0, 0x0f, 0, 0, 0) // test rax, 15
	alignedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, alignedAt)
	e.Emit(0x48, 0x8b, 0x44, 0x24, 0x08) // mov rax, [rsp+8]
	e.Emit(0x89, 0xc2)                   // mov edx, eax
	e.Emit(0x48, 0xc1, 0xe8, 0x20)       // shr rax, 32
	e.TestRaxRax()
	epochAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, epochAt)
	e.Emit(0x85, 0xd2) // test edx, edx
	generationAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, generationAt)
}

func emitDirectMetadataCheckForTest(
	e *x64.Emitter,
	index uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], linuxX64MemoryRootDirectMetadataOffset)
	e.Emit(raw[:]...) // mov rax, [r12+metadata]
	e.TestRaxRax()
	metadataAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, metadataAt)
	if index != 0 {
		e.AddRaxImm32(int32(index * linuxX64MemoryDirectMetadataSlotBytes))
	}
	e.Emit(0x48, 0x8b, 0x50, byte(linuxX64MemoryDirectPayloadOffset))
	e.Emit(0x48, 0x3b, 0x14, 0x24) // cmp rdx, [rsp]
	payloadAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, payloadAt)
	e.Emit(0x48, 0x8b, 0x50, byte(linuxX64MemoryDirectTokenOffset))
	e.Emit(0x48, 0x3b, 0x54, 0x24, 0x08) // cmp rdx, [rsp+8]
	tokenAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, tokenAt)
}

func emitDirectRootQwordCheckForTest(
	e *x64.Emitter,
	offset uint32,
	want uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], offset)
	e.Emit(raw[:]...) // mov rax, [r12+offset]
	e.CmpRaxImm32(int32(want))
	matchedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, matchedAt)
}

func emitDirectRootNonzeroCheckForTest(
	e *x64.Emitter,
	offset uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], offset)
	e.Emit(raw[:]...) // mov rax, [r12+offset]
	e.TestRaxRax()
	nonzeroAt := e.JnzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, nonzeroAt)
}

// emitDirectSetRootDwordForTest stores a 32-bit root field without touching
// its neighbour: root.state shares a qword with root.flags.
func emitDirectSetRootDwordForTest(e *x64.Emitter, offset uint32, value uint32) {
	e.Emit(0x41, 0xc7, 0x84, 0x24) // mov dword [r12+disp32], imm32
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], offset)
	e.Emit(raw[:]...)
	emitWorkerUint32ForTest(e, value)
}

func emitDirectSetRootQwordForTest(e *x64.Emitter, offset uint32, value uint32) {
	e.Emit(0x49, 0xc7, 0x84, 0x24)
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], offset)
	e.Emit(raw[:]...)
	emitWorkerUint32ForTest(e, value)
}

func emitDirectInstallSyscallErrnoFilterForTest(
	e *x64.Emitter,
	syscall uint32,
	errno uint32,
	failureCode uint32,
) {
	emitDirectInstallSeccompFilterForTest(
		e, directSeccompErrnoFilterForTest(syscall, -1, 0, errno), failureCode,
	)
}

// emitDirectInstallSyscallArgErrnoFilterForTest fails the syscall with errno
// only when the low 32 bits of argument argIndex equal argValue. Fixtures
// that run the exit coordinator afterwards use it so the persistent filter
// does not also fail the lifecycle's own PROT_READ seals.
func emitDirectInstallSyscallArgErrnoFilterForTest(
	e *x64.Emitter,
	syscall uint32,
	argIndex int,
	argValue uint32,
	errno uint32,
	failureCode uint32,
) {
	emitDirectInstallSeccompFilterForTest(
		e, directSeccompErrnoFilterForTest(syscall, argIndex, argValue, errno), failureCode,
	)
}

// directSeccompErrnoFilterForTest builds the classic BPF program: return
// errno for the syscall (optionally only when args[argIndex] low dword ==
// argValue), allow everything else. Each word is a packed sock_filter.
func directSeccompErrnoFilterForTest(
	syscall uint32, argIndex int, argValue uint32, errno uint32,
) []uint64 {
	const (
		bpfLoadWordAbs     = 0x20
		bpfJumpEqual       = 0x15
		bpfReturn          = 0x06
		seccompReturnErrno = 0x00050000
		seccompReturnAllow = 0x7fff0000
		seccompDataArgs    = 16
	)
	if argIndex < 0 {
		return []uint64{
			bpfLoadWordAbs,
			uint64(syscall)<<32 | 1<<24 | bpfJumpEqual,
			uint64(seccompReturnErrno|errno)<<32 | bpfReturn,
			uint64(seccompReturnAllow)<<32 | bpfReturn,
		}
	}
	return []uint64{
		bpfLoadWordAbs,
		uint64(syscall)<<32 | 3<<24 | bpfJumpEqual,
		uint64(seccompDataArgs+8*argIndex)<<32 | bpfLoadWordAbs,
		uint64(argValue)<<32 | 1<<24 | bpfJumpEqual,
		uint64(seccompReturnErrno|errno)<<32 | bpfReturn,
		uint64(seccompReturnAllow)<<32 | bpfReturn,
	}
}

func emitDirectInstallSeccompFilterForTest(
	e *x64.Emitter,
	filters []uint64,
	failureCode uint32,
) {
	const (
		prctlSyscall      = 157
		prSetSeccomp      = 22
		prSetNoNewPrivs   = 38
		seccompModeFilter = 2
	)
	// [rsp] filters, then sock_fprog {len, filter} at the 16-byte tail.
	progAt := byte(len(filters) * 8)
	frameBytes := int32((int(progAt) + 16 + 15) &^ 15)
	e.SubRspImm32(frameBytes)
	for index, filter := range filters {
		emitDomainStoreRspQwordForTest(e, byte(index*8), filter)
	}
	emitDomainStoreRspQwordForTest(e, progAt, uint64(len(filters)))
	e.Emit(0x48, 0x8d, 0x04, 0x24)           // lea rax, [rsp]
	e.Emit(0x48, 0x89, 0x44, 0x24, progAt+8) // mov [rsp+prog+8], rax
	e.MovEdiImm32(prSetNoNewPrivs)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, 1)
	e.XorEdxEdx()
	e.Emit(0x45, 0x31, 0xd2)
	e.Emit(0x45, 0x31, 0xc0)
	e.MovEaxImm32(prctlSyscall)
	e.Syscall()
	emitDomainChildRequireZeroForTest(e, failureCode)
	e.MovEdiImm32(prSetSeccomp)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, seccompModeFilter)
	e.Emit(0x48, 0x8d, 0x54, 0x24, progAt) // lea rdx, [rsp+prog]
	e.Emit(0x45, 0x31, 0xd2)
	e.Emit(0x45, 0x31, 0xc0)
	e.MovEaxImm32(prctlSyscall)
	e.Syscall()
	emitDomainChildRequireZeroForTest(e, failureCode+1)
	e.AddRspImm32(frameBytes)
}

func emitDirectAllocationTestEpilogue(
	e *x64.Emitter,
	doneJumps []int,
	frameBytes ...uint32,
) {
	e.XorEaxEax()
	doneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, doneAt)
	}
	bytes := uint32(32)
	if len(frameBytes) != 0 {
		bytes = frameBytes[0]
	}
	e.AddRspImm32(int32(bytes))
	emitWorkerTestRestoreAndReturn(e)
}
