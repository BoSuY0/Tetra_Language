//go:build linux && amd64

package memrt

import (
	"os/exec"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64DomainMoveZeroEntryIsMutationFree(t *testing.T) {
	candidate, err := buildLinuxX64DomainMoveCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DomainMoveCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		domainMoveZeroMainObjectForTest(),
		"domain-move-zero",
	)
	output, err := exec.Command(path).Output()
	if err != nil {
		t.Fatalf("domain move zero child: %v", err)
	}
	if err := runtimeabi.ValidateMemoryTelemetryV4Snapshot(output); err != nil {
		t.Fatalf("ValidateMemoryTelemetryV4Snapshot: %v", err)
	}
	counters := telemetryCountersForScopeForTest(
		t,
		output,
		runtimeabi.MemoryTelemetryV4ScopeProcess,
		runtimeabi.MemoryProcessRootDomainHandleV2,
	)
	if counters[runtimeabi.MemoryTelemetryV4CounterActorMovedBytes] != 0 ||
		counters[runtimeabi.MemoryTelemetryV4CounterActorLogicalPayloadBytes] != 0 {
		t.Fatalf("zero-entry actor transfer counters = %+v", counters)
	}
}

func TestLinuxX64DomainMoveDirectRoundTripClosesSourceDomain(t *testing.T) {
	candidate, err := buildLinuxX64DomainMoveCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DomainMoveCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		domainMoveRoundTripMainObjectForTest(65536, 5501, false),
		"domain-move-direct-round-trip",
	)
	output, err := exec.Command(path).Output()
	if err != nil {
		t.Fatalf("domain move direct child: %v", err)
	}
	if err := runtimeabi.ValidateMemoryTelemetryV4Snapshot(output); err != nil {
		t.Fatalf("ValidateMemoryTelemetryV4Snapshot: %v", err)
	}
	counters := telemetryCountersForScopeForTest(
		t,
		output,
		runtimeabi.MemoryTelemetryV4ScopeProcess,
		runtimeabi.MemoryProcessRootDomainHandleV2,
	)
	if counters[runtimeabi.MemoryTelemetryV4CounterTaskMovedBytes] != 2*65536 ||
		counters[runtimeabi.MemoryTelemetryV4CounterTaskLogicalPayloadBytes] != 2*65536 {
		t.Fatalf("direct round-trip transfer counters = %+v", counters)
	}
}

func TestLinuxX64DomainMoveSpanRoundTripClosesSourceDomain(t *testing.T) {
	candidate, err := buildLinuxX64DomainMoveCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DomainMoveCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		domainMoveRoundTripMainObjectForTest(17, 5503, false),
		"domain-move-span-round-trip",
	)
	output, err := exec.Command(path).Output()
	if err != nil {
		t.Fatalf("domain move span child: %v", err)
	}
	if err := runtimeabi.ValidateMemoryTelemetryV4Snapshot(output); err != nil {
		t.Fatalf("ValidateMemoryTelemetryV4Snapshot: %v", err)
	}
	counters := telemetryCountersForScopeForTest(
		t,
		output,
		runtimeabi.MemoryTelemetryV4ScopeProcess,
		runtimeabi.MemoryProcessRootDomainHandleV2,
	)
	if counters[runtimeabi.MemoryTelemetryV4CounterTaskMovedBytes] != 40 ||
		counters[runtimeabi.MemoryTelemetryV4CounterTaskLogicalPayloadBytes] != 34 {
		t.Fatalf("span round-trip transfer counters = %+v", counters)
	}
}

func TestLinuxX64DomainMoveWithinSameDomainDoesNotReapplyBudget(t *testing.T) {
	candidate, err := buildLinuxX64DomainMoveCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DomainMoveCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		domainMoveRoundTripMainObjectForTest(65536, 5504, true),
		"domain-move-same-domain",
	)
	if output, err := exec.Command(path).CombinedOutput(); err != nil {
		t.Fatalf("same-domain move child: %v; output=%q", err, output)
	}
}

func TestLinuxX64DomainMoveDuplicateBatchIsMutationFree(t *testing.T) {
	candidate, err := buildLinuxX64DomainMoveCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DomainMoveCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		domainMoveDuplicateMainObjectForTest(),
		"domain-move-duplicate",
	)
	if output, err := exec.Command(path).CombinedOutput(); err != nil {
		t.Fatalf("domain move duplicate child: %v; output=%q", err, output)
	}
}

func TestLinuxX64DomainMoveDropDebitsDestinationDomain(t *testing.T) {
	for _, requested := range []uint32{17, 65536} {
		requested := requested
		name := "span"
		if requested > 32768 {
			name = "direct"
		}
		t.Run(name, func(t *testing.T) {
			candidate, err := buildLinuxX64DomainMoveCandidateObject()
			if err != nil {
				t.Fatalf("buildLinuxX64DomainMoveCandidateObject: %v", err)
			}
			path := linkLifecycleConcurrentBinaryForTest(
				t,
				addLifecycleRootProbeForTest(candidate),
				domainMoveDropDestinationMainObjectForTest(requested),
				"domain-move-drop-"+name,
			)
			if output, err := exec.Command(path).CombinedOutput(); err != nil {
				t.Fatalf("domain move drop child: %v; output=%q", err, output)
			}
		})
	}
}

func TestLinuxX64DomainMoveBudgetFailureIsMutationFree(t *testing.T) {
	candidate, err := buildLinuxX64DomainMoveCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DomainMoveCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		domainMoveBudgetFailureMainObjectForTest(),
		"domain-move-budget-failure",
	)
	output, err := exec.Command(path).Output()
	if err != nil {
		t.Fatalf("domain move budget child: %v; output=%q", err, output)
	}
	if err := runtimeabi.ValidateMemoryTelemetryV4Snapshot(output); err != nil {
		t.Fatalf("ValidateMemoryTelemetryV4Snapshot: %v", err)
	}
	counters := telemetryCountersForScopeForTest(
		t,
		output,
		runtimeabi.MemoryTelemetryV4ScopeProcess,
		runtimeabi.MemoryProcessRootDomainHandleV2,
	)
	if counters[runtimeabi.MemoryTelemetryV4CounterTaskMovedBytes] != 0 ||
		counters[runtimeabi.MemoryTelemetryV4CounterTaskLogicalPayloadBytes] != 0 {
		t.Fatalf("failed transfer published telemetry = %+v", counters)
	}
}

func TestLinuxX64DomainMoveMixedBatchCommitsAtomically(t *testing.T) {
	candidate, err := buildLinuxX64DomainMoveCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DomainMoveCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		domainMoveMixedBatchMainObjectForTest(),
		"domain-move-mixed-batch",
	)
	if output, err := exec.Command(path).CombinedOutput(); err != nil {
		t.Fatalf("domain move mixed child: %v; output=%q", err, output)
	}
}

func TestLinuxX64DomainMoveRemoteFreeDrainsDestinationDomain(t *testing.T) {
	for _, row := range []struct {
		name      string
		requested uint32
	}{
		{name: "span", requested: 17},
		{name: "direct", requested: 65536},
	} {
		row := row
		t.Run(row.name, func(t *testing.T) {
			path := linkRemoteMaintenanceRootProbeBinaryForTest(
				t,
				func(rootProbe maintenanceRootProbeForTest) *tobj.Object {
					return domainMoveRemoteFreeMainObjectForTest(
						row.requested,
						rootProbe,
					)
				},
				"domain-move-remote-free-"+row.name,
			)
			if output, err := exec.Command(path).CombinedOutput(); err != nil {
				t.Fatalf("domain move remote child: %v; output=%q", err, output)
			}
		})
	}
}

func TestLinuxX64DomainMoveArgumentsAndLifecycleFailClosed(t *testing.T) {
	candidate, err := buildLinuxX64DomainMoveCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DomainMoveCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		domainMoveArgumentsMainObjectForTest(),
		"domain-move-arguments",
	)
	if output, err := exec.Command(path).CombinedOutput(); err != nil {
		t.Fatalf("domain move arguments child: %v; output=%q", err, output)
	}
}

func TestLinuxX64DomainMoveIdentityFaultsAreStable(t *testing.T) {
	candidate, err := buildLinuxX64DomainMoveCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DomainMoveCandidateObject: %v", err)
	}
	for _, row := range []struct {
		name string
		code string
	}{
		{"foreign-pointer", "MEMRT2001"},
		{"offset-pointer", "MEMRT2002"},
		{"malformed-token", "MEMRT2003"},
		{"epoch", "MEMRT2004"},
		{"generation", "MEMRT2005"},
		{"stale-allocation", "MEMRT2006"},
		{"source-domain", "MEMRT2007"},
	} {
		row := row
		t.Run(row.name, func(t *testing.T) {
			path := linkLifecycleConcurrentBinaryForTest(
				t,
				addLifecycleRootProbeForTest(candidate),
				domainMoveFatalMainObjectForTest(row.name),
				"domain-move-fatal-"+row.name,
			)
			output, runErr := exec.Command(path).CombinedOutput()
			exitErr, ok := runErr.(*exec.ExitError)
			if !ok || exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
				t.Fatalf("fatal run = %v, output=%q", runErr, output)
			}
			want, _ := runtimeabi.MemoryRuntimeV2FatalMessage(row.code)
			if string(output) != want {
				t.Fatalf("fatal output = %q, want %q", output, want)
			}
		})
	}
}

func TestLinuxX64DomainMoveBetweenNonprocessDomains(t *testing.T) {
	candidate, err := buildLinuxX64DomainMoveCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DomainMoveCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		domainMoveBetweenDomainsMainObjectForTest(),
		"domain-move-between-domains",
	)
	if output, err := exec.Command(path).CombinedOutput(); err != nil {
		t.Fatalf("domain move between domains child: %v; output=%q", err, output)
	}
}

func domainMoveZeroMainObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 8)
	doneJumps := make([]int, 0, 16)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &doneJumps,
	)
	e.Emit(0x31, 0xff) // xor edi, edi
	e.Emit(0x31, 0xf6) // xor esi, esi
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	emitDomainMovRcxImm64ForTest(e, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	e.MovR8dImm32(uint32(runtimeabi.MemoryTransferActorMessageV2))
	e.Emit(0x45, 0x31, 0xc9) // xor r9d, r9d (logical bytes)
	e.SubRspImm32(8)
	e.XorEaxEax()
	e.MovMem64RspDispRax(0)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDomainMoveV2Symbol)
	e.AddRspImm32(8)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 2, &doneJumps,
	)
	emitTelemetrySnapshotWriteForTest(e, &relocs, 3, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 8, &doneJumps,
	)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func domainMoveRoundTripMainObjectForTest(
	requested, workerID uint32,
	sameDomain bool,
) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 24)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(64)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 20, &doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, workerID, 0xa1a1, 0, 1)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 21, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx
	emitDirectAllocateForTest(e, &relocs, requested, 16, 0)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 22, &doneJumps,
	)
	e.Emit(0x48, 0x8b, 0x04, 0x24)
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x18) // entry.pointer
	e.Emit(0x48, 0x8b, 0x44, 0x24, 0x08)
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x20) // entry.token
	emitDomainStoreRspQwordForTest(
		e, 0x28, runtimeabi.MemoryProcessRootDomainHandleV2,
	)
	budget := uint64(0)
	if sameDomain {
		budget = uint64(requested)
	}
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainTaskV2,
		runtimeabi.MemoryDomainOwnerTaskV2,
		1001,
		budget,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 23, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7)             // mov r15, rdx
	e.Emit(0x48, 0x89, 0x54, 0x24, 0x30) // preserve domain handle
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitDomainSetSlotQwordForTest(
		e, 0, linuxX64MemoryDomainOperationPinsOffset, uint64(1)<<63|1,
	)
	e.SubRspImm32(48)
	emitDirectAllocateForTest(e, &relocs, 1, 1, 0)
	e.AddRspImm32(48)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusBusy, 36, &doneJumps,
	)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	emitWorkerUint32ForTest(e, linuxX64MemoryRootDomainArenaOffset)
	e.AddRaxImm32(
		linuxX64MemoryDomainHeaderBytes + linuxX64MemoryDomainOperationPinsOffset,
	)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	emitDomainMovRdxImm64(e, uint64(1)<<63|1)
	e.Emit(0x48, 0x39, 0xd0)
	lockRetainedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 39, &doneJumps)
	patchMemoryRuntimeJump(e, lockRetainedAt, len(e.Buf))
	e.Emit(0x4c, 0x8b, 0x6c, 0x24, 0x18)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x20)
	emitDirectDropCallForTest(
		e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusBusy, 37, &doneJumps,
	)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitDomainSetSlotQwordForTest(
		e, 0, linuxX64MemoryDomainOperationPinsOffset, 0,
	)
	emitDomainSetSlotQwordForTest(
		e, 0, linuxX64MemoryDomainOperationPinsOffset, 1,
	)
	emitDomainMoveCallForTest(e, &relocs, 0x30, requested)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusBusy, 38, &doneJumps,
	)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitDomainSetSlotQwordForTest(
		e, 0, linuxX64MemoryDomainOperationPinsOffset, 0,
	)
	emitDomainMoveCallForTest(e, &relocs, 0x30, requested)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 24, &doneJumps,
	)
	e.Emit(0x4c, 0x89, 0x7c, 0x24, 0x28) // entry.source = domain
	if sameDomain {
		emitDomainMoveCallForTest(e, &relocs, 0x30, requested)
		emitLifecycleStatusCheckForTest(
			e, runtimeabi.MemoryRuntimeV2StatusOK, 35, &doneJumps,
		)
	}
	emitDomainMoveCallForTest(e, &relocs, -1, requested)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 25, &doneJumps,
	)
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 26, &doneJumps,
	)
	emitTelemetrySnapshotWriteForTest(e, &relocs, 27, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x6c, 0x24, 0x18)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x20)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 32, &doneJumps,
	)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 33, &doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 34, &doneJumps)
	e.XorEaxEax()
	doneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, doneAt)
	}
	e.AddRspImm32(64)
	emitWorkerTestRestoreAndReturn(e)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitDomainMoveCallForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	destinationStackOffset int,
	logicalBytes uint32,
) {
	e.Emit(0x48, 0x8d, 0x7c, 0x24, 0x18) // lea rdi, [rsp+24]
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, 1)
	if destinationStackOffset >= 0 {
		e.Emit(0x48, 0x8b, 0x54, 0x24, byte(destinationStackOffset))
	} else {
		emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	}
	e.Emit(0x48, 0x89, 0xd1)       // mov rcx, rdx (destination authority)
	e.Emit(0x48, 0x8b, 0x47, 0x10) // mov rax, [rdi+16]
	e.Emit(0x48, 0x89, 0x47, 0x18) // mov [rdi+24], rax
	e.MovR8dImm32(uint32(runtimeabi.MemoryTransferTaskPayloadV2))
	e.MovR9dImm32(logicalBytes)
	e.SubRspImm32(16)
	e.XorEaxEax()
	e.MovMem64RspDispRax(0)
	if destinationStackOffset >= 0 {
		e.MovRaxRdx()
		e.MovMem64RspDispRax(8)
	}
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainMoveV2Symbol)
	if destinationStackOffset >= 0 {
		e.MovR10Rax()
		e.MovRaxFromRspDisp(8)
		e.AddRspImm32(16)
		e.MovMem64RspDispRax(int32(destinationStackOffset))
		e.Emit(0x4c, 0x89, 0xd0) // mov rax, r10
	} else {
		e.AddRspImm32(16)
	}
}

func domainMoveDuplicateMainObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 20)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(96)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 40, &doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 5502, 0xa2a2, 0, 1)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 41, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, 65536, 16, 0)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 42, &doneJumps,
	)
	for entryOffset := byte(24); entryOffset <= 56; entryOffset += byte(runtimeabi.MemoryMoveEntryV2Size) {
		e.Emit(0x48, 0x8b, 0x04, 0x24)
		e.Emit(0x48, 0x89, 0x44, 0x24, entryOffset)
		e.Emit(0x48, 0x8b, 0x44, 0x24, 0x08)
		e.Emit(0x48, 0x89, 0x44, 0x24, entryOffset+8)
		emitDomainStoreRspQwordForTest(
			e,
			entryOffset+16,
			runtimeabi.MemoryProcessRootDomainHandleV2,
		)
		emitDomainStoreRspQwordForTest(
			e,
			entryOffset+24,
			runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
		)
	}
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainTaskV2,
		runtimeabi.MemoryDomainOwnerTaskV2,
		1002,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 43, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7)
	emitDuplicateMove := func(failureCode uint32) {
		e.Emit(0x48, 0x8d, 0x7c, 0x24, 0x18)
		e.Emit(0xbe)
		emitWorkerUint32ForTest(e, 2)
		e.Emit(0x4c, 0x89, 0xfa)
		e.Emit(0x4c, 0x89, 0xf9)
		e.MovR8dImm32(uint32(runtimeabi.MemoryTransferTaskPayloadV2))
		e.MovR9dImm32(2 * 65536)
		e.SubRspImm32(8)
		e.XorEaxEax()
		e.MovMem64RspDispRax(0)
		emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDomainMoveV2Symbol)
		e.AddRspImm32(8)
		emitLifecycleStatusCheckForTest(
			e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
			failureCode, &doneJumps,
		)
	}
	emitDuplicateMove(44)
	// The contract rejects either repeated identity component, not only an
	// exact repeated pair. Keep the pointer and perturb only the second token.
	e.MovRaxFromRspDisp(64)
	e.AddRaxImm32(1)
	e.MovMem64RspDispRax(64)
	emitDuplicateMove(45)
	e.MovRaxFromRspDisp(64)
	e.AddRaxImm32(-1)
	e.MovMem64RspDispRax(64)
	// Keep the token and perturb only the second pointer.
	e.MovRaxFromRspDisp(56)
	e.AddRaxImm32(16)
	e.MovMem64RspDispRax(56)
	emitDuplicateMove(46)
	e.MovRaxFromRspDisp(56)
	e.AddRaxImm32(-16)
	e.MovMem64RspDispRax(56)
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 47, &doneJumps,
	)
	e.Emit(0x4c, 0x8b, 0x6c, 0x24, 0x18)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x20)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 48, &doneJumps,
	)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 49, &doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 50, &doneJumps)
	e.XorEaxEax()
	doneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, doneAt)
	}
	e.AddRspImm32(96)
	emitWorkerTestRestoreAndReturn(e)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func domainMoveDropDestinationMainObjectForTest(requested uint32) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 20)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(64)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 60, &doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 5504+requested%2, 0xa3a3, 0, 1)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 61, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, requested, 16, 0)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 62, &doneJumps,
	)
	e.Emit(0x48, 0x8b, 0x04, 0x24)
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x18)
	e.Emit(0x48, 0x8b, 0x44, 0x24, 0x08)
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x20)
	emitDomainStoreRspQwordForTest(
		e, 0x28, runtimeabi.MemoryProcessRootDomainHandleV2,
	)
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainTaskV2,
		runtimeabi.MemoryDomainOwnerTaskV2,
		1003,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 63, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7)
	e.Emit(0x48, 0x89, 0x54, 0x24, 0x30)
	emitDomainMoveCallForTest(e, &relocs, 0x30, requested)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 64, &doneJumps,
	)
	e.Emit(0x4c, 0x8b, 0x6c, 0x24, 0x18)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x20)
	emitDirectDropRegisterDomainForTest(
		e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 65, &doneJumps,
	)
	emitDirectDropRegisterDomainForTest(
		e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 66, &doneJumps,
	)
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 67, &doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 68, &doneJumps)
	e.XorEaxEax()
	doneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, doneAt)
	}
	e.AddRspImm32(64)
	emitWorkerTestRestoreAndReturn(e)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitDirectDropRegisterDomainForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	symbol string,
) {
	e.Emit(0x4c, 0x89, 0xef)
	e.Emit(0x4c, 0x89, 0xf6)
	e.Emit(0x4c, 0x89, 0xfa) // mov rdx, r15
	e.Emit(0x4c, 0x89, 0xf9) // mov rcx, r15
	emitRuntimeCallForTest(e, relocs, symbol)
}

func domainMoveBudgetFailureMainObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 20)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(64)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 80, &doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 5506, 0xa4a4, 0, 1)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 81, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, 65536, 16, 0)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 82, &doneJumps,
	)
	e.Emit(0x48, 0x8b, 0x04, 0x24)
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x18)
	e.Emit(0x48, 0x8b, 0x44, 0x24, 0x08)
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x20)
	emitDomainStoreRspQwordForTest(
		e, 0x28, runtimeabi.MemoryProcessRootDomainHandleV2,
	)
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainIslandV2,
		runtimeabi.MemoryDomainOwnerIslandV2,
		1004,
		1,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 83, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7)
	e.Emit(0x48, 0x89, 0x54, 0x24, 0x30)
	emitDomainMoveCallForTest(e, &relocs, 0x30, 65536)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusBudgetExceeded, 84, &doneJumps,
	)
	emitTelemetrySnapshotWriteForTest(e, &relocs, 89, &doneJumps)
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 85, &doneJumps,
	)
	e.Emit(0x4c, 0x8b, 0x6c, 0x24, 0x18)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x20)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 86, &doneJumps,
	)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 87, &doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 88, &doneJumps)
	e.XorEaxEax()
	doneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, doneAt)
	}
	e.AddRspImm32(64)
	emitWorkerTestRestoreAndReturn(e)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func domainMoveMixedBatchMainObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 24)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(160)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 100, &doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 5507, 0xa5a5, 0, 1)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 101, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3)
	for index, requested := range []uint32{17, 65536} {
		emitDirectAllocateForTest(e, &relocs, requested, 16, 0)
		emitLifecycleStatusCheckForTest(
			e, runtimeabi.MemoryRuntimeV2StatusOK, uint32(102+index), &doneJumps,
		)
		base := byte(0x30 + index*16)
		e.Emit(0x48, 0x8b, 0x04, 0x24)
		e.Emit(0x48, 0x89, 0x44, 0x24, base)
		e.Emit(0x48, 0x8b, 0x44, 0x24, 0x08)
		e.Emit(0x48, 0x89, 0x44, 0x24, base+8)
	}
	for index := byte(0); index < 2; index++ {
		entry := byte(0x50 + index*runtimeabi.MemoryMoveEntryV2Size)
		saved := byte(0x30 + index*16)
		e.Emit(0x48, 0x8b, 0x44, 0x24, saved)
		e.Emit(0x48, 0x89, 0x44, 0x24, entry)
		e.Emit(0x48, 0x8b, 0x44, 0x24, saved+8)
		e.Emit(0x48, 0x89, 0x44, 0x24, entry+8)
		emitDomainStoreRspQwordForTest(
			e, entry+16, runtimeabi.MemoryProcessRootDomainHandleV2,
		)
		emitDomainStoreRspQwordForTest(
			e, entry+24, runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
		)
	}
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainTaskV2,
		runtimeabi.MemoryDomainOwnerTaskV2,
		1005,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 104, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7)
	e.Emit(0x48, 0x8d, 0x7c, 0x24, 0x50)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, 2)
	e.Emit(0x4c, 0x89, 0xfa)
	e.Emit(0x4c, 0x89, 0xf9)
	e.MovR8dImm32(uint32(runtimeabi.MemoryTransferTaskPayloadV2))
	e.MovR9dImm32(17 + 65536)
	e.SubRspImm32(8)
	e.XorEaxEax()
	e.MovMem64RspDispRax(0)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDomainMoveV2Symbol)
	e.AddRspImm32(8)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 105, &doneJumps,
	)
	for index := byte(0); index < 2; index++ {
		entry := int32(0x50 + index*runtimeabi.MemoryMoveEntryV2Size)
		emitDomainStoreRspR15ForTest(e, entry+16)
		emitDomainStoreRspR15ForTest(e, entry+24)
	}
	e.Emit(0x48, 0x8d, 0x7c, 0x24, 0x50)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, 2)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	emitDomainMovRcxImm64ForTest(e, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	e.MovR8dImm32(uint32(runtimeabi.MemoryTransferTaskPayloadV2))
	e.MovR9dImm32(17 + 65536)
	e.SubRspImm32(8)
	e.XorEaxEax()
	e.MovMem64RspDispRax(0)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDomainMoveV2Symbol)
	e.AddRspImm32(8)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 112, &doneJumps,
	)
	emitDirectMetadataProcessPairCheckForTest(
		e, &relocs, 0x40, 114, &doneJumps,
	)
	for _, index := range []byte{1, 0} {
		saved := byte(0x30 + index*16)
		e.Emit(0x4c, 0x8b, 0x6c, 0x24, saved)
		e.Emit(0x4c, 0x8b, 0x74, 0x24, saved+8)
		emitDirectDropCallForTest(
			e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol,
		)
		emitLifecycleStatusCheckForTest(
			e, runtimeabi.MemoryRuntimeV2StatusOK,
			uint32(106+index*2), &doneJumps,
		)
		emitDirectDropCallForTest(
			e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol,
		)
		emitLifecycleStatusCheckForTest(
			e, runtimeabi.MemoryRuntimeV2StatusOK,
			uint32(107+index*2), &doneJumps,
		)
	}
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 113, &doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 111, &doneJumps)
	e.XorEaxEax()
	doneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, doneAt)
	}
	e.AddRspImm32(160)
	emitWorkerTestRestoreAndReturn(e)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitDomainStoreRspR15ForTest(e *x64.Emitter, offset int32) {
	e.Emit(0x4c, 0x89, 0xbc, 0x24) // mov [rsp+offset], r15
	emitWorkerUint32ForTest(e, uint32(offset))
}

func emitDirectMetadataProcessPairCheckForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	pointerStackOffset byte,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitRuntimeCallForTest(e, relocs, lifecycleRootProbeSymbolForTest)
	e.MovRdiRax()
	e.MovRdxFromRdiDisp(linuxX64MemoryRootPageMapArenaOffset)
	e.Emit(0x48, 0x8b, 0x4c, 0x24, pointerStackOffset) // mov rcx, [rsp+offset]
	for _, shift := range []byte{36, 24} {
		e.MovRaxRcx()
		e.Emit(0x48, 0xc1, 0xe8, shift)
		e.Emit(0x48, 0x25, 0xff, 0x0f, 0, 0)
		e.ShlRaxImm8(3)
		e.AddRaxRdx()
		e.MovRdiRax()
		e.MovRdxFromRdiDisp(0)
	}
	e.MovRaxRcx()
	e.Emit(0x48, 0xc1, 0xe8, 12)
	e.Emit(0x48, 0x25, 0xff, 0x0f, 0, 0)
	e.ShlRaxImm8(3)
	e.AddRaxRdx()
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectDomainOffset)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0)
	domainAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchMemoryRuntimeJump(e, domainAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectAuthorityOffset)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	e.Emit(0x48, 0x39, 0xd0)
	authorityAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode+1, doneJumps)
	patchMemoryRuntimeJump(e, authorityAt, len(e.Buf))
}

func domainMoveRemoteFreeMainObjectForTest(
	requested uint32,
	rootProbe maintenanceRootProbeForTest,
) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 40)
	doneJumps := make([]int, 0, 48)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(64)
	emitMaintenanceLoadExactRootForTest(e, &relocs, rootProbe)
	e.Emit(0x49, 0x89, 0xc4)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 120, &doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 5601, 0xb1b1, 0, 1)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 121, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, requested, 16, 0)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 122, &doneJumps,
	)
	e.Emit(0x48, 0x8b, 0x04, 0x24)
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x18)
	e.Emit(0x48, 0x8b, 0x44, 0x24, 0x08)
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x20)
	emitDomainStoreRspQwordForTest(
		e, 0x28, runtimeabi.MemoryProcessRootDomainHandleV2,
	)
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainTaskV2,
		runtimeabi.MemoryDomainOwnerTaskV2,
		1101,
		0,
		rootProbe,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 123, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0x54, 0x24, 0x30)
	emitDomainMoveCallForTest(e, &relocs, 0x30, requested)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 124, &doneJumps,
	)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 125, &doneJumps)
	e.MovR15Rax()
	for index, stackOffset := range []byte{0x18, 0x20, 0x30, 0x30} {
		e.Emit(0x48, 0x8b, 0x44, 0x24, stackOffset)
		if index == 0 {
			e.Emit(0x49, 0x89, 0x07)
		} else {
			e.Emit(0x49, 0x89, 0x47, byte(index*8))
		}
	}
	emitWorkerAttachForTest(e, &relocs, 5602, 0xb2b2, 0, 2)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 126, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5)
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 127, &doneJumps)
	e.Emit(0x49, 0x89, 0xc6)
	childAt := emitWorkerCloneSetTLSForTest(e, 128, &doneJumps)
	e.Emit(0x41, 0xc7, 0x47, 0x20, 1, 0, 0, 0)
	emitRemoteWaitChildForTest(e, 129, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootRemoteCountOffset), 1, 130, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xdf) // mov rdi, owner TLS
	e.MovEsiImm32(1)
	e.MovEdxImm32(1)
	emitRuntimeCallForTest(
		e,
		&relocs,
		runtimeabi.MemoryRuntimeWorkerMaintenanceV1Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 131, &doneJumps,
	)
	e.CmpRdxImm32(1)
	maintenanceProgressAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 132, &doneJumps)
	patchRuntimeJumpForTest(e, maintenanceProgressAt)
	emitDirectAllocateForTest(e, &relocs, requested, 16, 0)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 133, &doneJumps,
	)
	e.Emit(0x4c, 0x8b, 0x6c, 0x24, 0x18)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x20)
	e.Emit(0x4c, 0x8b, 0x6c, 0x24, 0x30)
	emitDomainCloseRegisterForTest(e, &relocs, 13, rootProbe)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 134, &doneJumps,
	)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 135, &doneJumps,
	)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 136, &doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 137, &doneJumps)
	e.XorEaxEax()
	parentDoneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, parentDoneAt)
	}
	e.Emit(0x89, 0xc3)
	emitDirectMunmapSharedPointerForTest(e, 0x38, lifecycleChildStackBytes)
	e.MovRdiR15()
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, lifecycleSharedBytes)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.Emit(0x89, 0xd8)
	e.AddRspImm32(64)
	emitWorkerTestRestoreAndReturn(e)

	patchMemoryRuntimeJump(e, childAt, len(e.Buf))
	waitAt := len(e.Buf)
	e.Emit(0x41, 0x83, 0x7f, 0x20, 0)
	startedAt := e.JnzRel32()
	e.Emit(0xf3, 0x90)
	waitJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, waitJumpAt, waitAt)
	patchMemoryRuntimeJump(e, startedAt, len(e.Buf))
	emitWorkerAttachForTest(e, &relocs, 5602, 0xb2b2, 13, 3)
	emitWorkerChildStatusOrExitForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 140,
	)
	e.Emit(0x4c, 0x89, 0xeb)
	e.Emit(0x4d, 0x8b, 0x2f)
	e.Emit(0x4d, 0x8b, 0x77, 0x08)
	emitDirectDropSharedDomainForTest(
		e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol,
	)
	emitWorkerChildStatusOrExitForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 141,
	)
	emitDirectDropSharedDomainForTest(
		e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	)
	emitWorkerChildStatusOrExitForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 142,
	)
	e.Emit(0x48, 0x89, 0xdf)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitWorkerChildStatusOrExitForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 143,
	)
	emitWorkerChildExitForTest(e, 0)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitDirectDropSharedDomainForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	symbol string,
) {
	e.Emit(0x4c, 0x89, 0xef)
	e.Emit(0x4c, 0x89, 0xf6)
	e.Emit(0x49, 0x8b, 0x57, 0x10) // mov rdx, [r15+16]
	e.Emit(0x49, 0x8b, 0x4f, 0x18) // mov rcx, [r15+24]
	emitRuntimeCallForTest(e, relocs, symbol)
}

func domainMoveArgumentsMainObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 12)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	emitDomainMoveImmediateForTest(e, &relocs, 0, 0,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryTransferActorMessageV2, 0, 0)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusNotInitialized, 160, &doneJumps,
	)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 161, &doneJumps,
	)
	emitDomainMoveImmediateForTest(e, &relocs, 0, 0,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryTransferActorMessageV2, 0, 1)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument, 162, &doneJumps,
	)
	emitDomainMoveImmediateForTest(e, &relocs, 0, 0,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryTransferInvalidV2, 0, 0)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument, 163, &doneJumps,
	)
	emitDomainMoveImmediateForTest(e, &relocs, 0, 257,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryTransferActorMessageV2, 0, 0)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument, 164, &doneJumps,
	)
	emitDomainMoveImmediateForTest(e, &relocs, 0, 1,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryTransferActorMessageV2, 0, 0)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument, 165, &doneJumps,
	)
	emitDomainMoveImmediateForTest(e, &relocs, ^uint64(7), 1,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryTransferActorMessageV2, 0, 0)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusSizeOverflow, 169, &doneJumps,
	)
	emitDomainMoveImmediateForTest(e, &relocs, 0, 0,
		0x0000000100000002,
		runtimeabi.MemoryTransferActorMessageV2, 0, 0)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 166, &doneJumps,
	)
	emitDomainOpenImmediateForTest(
		e, &relocs, runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainTaskV2,
		runtimeabi.MemoryDomainOwnerTaskV2, 1301, 0,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 170, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 171, &doneJumps,
	)
	e.Emit(0x31, 0xff)       // xor edi, edi
	e.Emit(0x31, 0xf6)       // xor esi, esi
	e.Emit(0x4c, 0x89, 0xfa) // mov rdx, r15
	e.Emit(0x4c, 0x89, 0xf9) // mov rcx, r15
	e.MovR8dImm32(uint32(runtimeabi.MemoryTransferActorMessageV2))
	e.Emit(0x45, 0x31, 0xc9) // xor r9d, r9d
	e.SubRspImm32(8)
	e.XorEaxEax()
	e.MovMem64RspDispRax(0)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDomainMoveV2Symbol)
	e.AddRspImm32(8)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusDomainClosed, 172, &doneJumps,
	)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 167, &doneJumps,
	)
	emitDomainMoveImmediateForTest(e, &relocs, 0, 0,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryTransferActorMessageV2, 0, 0)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusShutDown, 168, &doneJumps,
	)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitDomainMoveImmediateForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	entries uint64,
	count uint32,
	destination uint64,
	transferKind runtimeabi.MemoryTransferKindV2,
	logicalBytes uint32,
	flags uint32,
) {
	emitDomainMovRdiImm64ForTest(e, entries)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, count)
	emitDomainMovRdxImm64(e, destination)
	if destination == runtimeabi.MemoryProcessRootDomainHandleV2 {
		emitDomainMovRcxImm64ForTest(e, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	} else {
		emitDomainMovRcxImm64ForTest(e, destination)
	}
	e.MovR8dImm32(uint32(transferKind))
	e.MovR9dImm32(logicalBytes)
	e.SubRspImm32(8)
	e.MovRaxImm64(uint64(flags))
	e.MovMem64RspDispRax(0)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainMoveV2Symbol)
	e.AddRspImm32(8)
}

func domainMoveFatalMainObjectForTest(kind string) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 12)
	doneJumps := make([]int, 0, 16)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(64)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 180, &doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 5701, 0xc1c1, 0, 1)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 181, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, 65536, 16, 0)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 182, &doneJumps,
	)
	e.Emit(0x48, 0x8b, 0x04, 0x24)
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x18)
	e.Emit(0x48, 0x8b, 0x44, 0x24, 0x08)
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x20)
	emitDomainStoreRspQwordForTest(
		e, 0x28, runtimeabi.MemoryProcessRootDomainHandleV2,
	)
	emitDomainStoreRspQwordForTest(
		e, 0x30, runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
	)
	switch kind {
	case "foreign-pointer":
		emitDomainStoreRspQwordForTest(e, 0x18, 0x1000)
	case "offset-pointer":
		e.Emit(0x48, 0x83, 0x44, 0x24, 0x18, 0x01)
	case "malformed-token":
		emitDomainStoreRspQwordForTest(e, 0x20, 0)
	case "epoch":
		e.Emit(0x48, 0xb8)
		emitWorkerUint64ForTest(e, 1<<32)
		e.Emit(0x48, 0x01, 0x44, 0x24, 0x20)
	case "generation":
		e.Emit(0x48, 0x83, 0x44, 0x24, 0x20, 0x01)
	case "stale-allocation":
		e.Emit(0x4c, 0x8b, 0x6c, 0x24, 0x18)
		e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x20)
		emitDirectDropCallForTest(
			e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol,
		)
		emitWorkerChildStatusOrExitForTest(
			e, runtimeabi.MemoryRuntimeV2StatusOK, 184,
		)
		emitDirectDropCallForTest(
			e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol,
		)
		emitWorkerChildStatusOrExitForTest(
			e, runtimeabi.MemoryRuntimeV2StatusOK, 185,
		)
	case "source-domain":
		emitDomainOpenImmediateForTest(
			e, &relocs, runtimeabi.MemoryProcessRootDomainHandleV2,
			runtimeabi.MemoryDomainTaskV2,
			runtimeabi.MemoryDomainOwnerTaskV2, 1302, 0,
		)
		emitWorkerChildStatusOrExitForTest(
			e, runtimeabi.MemoryRuntimeV2StatusOK, 186,
		)
		e.MovRaxRdx()
		e.MovMem64RspDispRax(0x28)
		e.Emit(0x4c, 0x89, 0x9c, 0x24) // mov [rsp+48], r11
		emitWorkerUint32ForTest(e, 0x30)
	default:
		panic("unknown domain move fatal kind")
	}
	e.Emit(0x48, 0x8d, 0x7c, 0x24, 0x18)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, 1)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	emitDomainMovRcxImm64ForTest(e, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	e.MovR8dImm32(uint32(runtimeabi.MemoryTransferActorMessageV2))
	e.MovR9dImm32(65536)
	e.SubRspImm32(8)
	e.XorEaxEax()
	e.MovMem64RspDispRax(0)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDomainMoveV2Symbol)
	emitLifecycleFailureForTest(e, 183, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func domainMoveBetweenDomainsMainObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 24)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(96)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 200, &doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 5801, 0xd1d1, 0, 1)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 201, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, 65536, 16, 0)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 202, &doneJumps,
	)
	e.Emit(0x48, 0x8b, 0x04, 0x24)
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x18)
	e.Emit(0x48, 0x8b, 0x44, 0x24, 0x08)
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x20)
	emitDomainStoreRspQwordForTest(
		e, 0x28, runtimeabi.MemoryProcessRootDomainHandleV2,
	)
	emitDomainOpenImmediateForTest(
		e, &relocs, runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainTaskV2,
		runtimeabi.MemoryDomainOwnerTaskV2, 1201, 0,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 203, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5)
	e.Emit(0x48, 0x89, 0x54, 0x24, 0x30)
	emitDomainOpenImmediateForTest(
		e, &relocs, runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainActorV2,
		runtimeabi.MemoryDomainOwnerActorV2, 1202, 0,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 204, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7)
	e.Emit(0x48, 0x89, 0x54, 0x24, 0x38)
	emitDomainMoveCallForTest(e, &relocs, 0x30, 65536)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 205, &doneJumps,
	)
	e.Emit(0x4c, 0x89, 0x6c, 0x24, 0x28)
	emitDomainMoveCallForTest(e, &relocs, 0x38, 65536)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 206, &doneJumps,
	)
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 207, &doneJumps,
	)
	e.Emit(0x4c, 0x8b, 0x6c, 0x24, 0x18)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x20)
	emitDirectDropRegisterDomainForTest(
		e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 208, &doneJumps,
	)
	emitDirectDropRegisterDomainForTest(
		e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 209, &doneJumps,
	)
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 210, &doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 211, &doneJumps)
	e.XorEaxEax()
	doneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, doneAt)
	}
	e.AddRspImm32(96)
	emitWorkerTestRestoreAndReturn(e)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}
