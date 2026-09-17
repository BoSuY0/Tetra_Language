//go:build linux && amd64

package memrt

import (
	"os/exec"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64DomainMoveZeroEntryCommitsLogicalTelemetry(t *testing.T) {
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
		counters[runtimeabi.MemoryTelemetryV4CounterActorLogicalPayloadBytes] != 123 {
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
		counters[runtimeabi.MemoryTelemetryV4CounterTaskLogicalPayloadBytes] != 21 {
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
		counters[runtimeabi.MemoryTelemetryV4CounterTaskLogicalPayloadBytes] != 21 {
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
			candidate, err := buildLinuxX64DomainMoveCandidateObject()
			if err != nil {
				t.Fatalf("buildLinuxX64DomainMoveCandidateObject: %v", err)
			}
			path := linkLifecycleConcurrentBinaryForTest(
				t,
				addLifecycleRootProbeForTest(candidate),
				domainMoveRemoteFreeMainObjectForTest(row.requested),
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
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &doneJumps,
	)
	emitDomainMoveImmediateForTest(
		e, &relocs, 0, 0, runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryTransferActorMessageV2, 123, 0,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 2, &doneJumps,
	)
	emitTelemetrySnapshotWriteForTest(e, &relocs, 3, &doneJumps)
	emitLifecycleExitCallForTest(e, &relocs)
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
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 20, &doneJumps,
	)
	emitDomainBindRequestOwnerForTest(e, &relocs)
	emitWorkerAttachForTest(e, &relocs, workerID, 0xa1a1, 0, 1)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 21, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx
	emitDirectAllocateForTest(e, &relocs, requested, 16)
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
	// REQUEST domains carry the fixed contract budget; the same-domain
	// round trip keeps its allocation at most that large.
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		8001,
		runtimeabi.MemoryDomainBudgetRequestV2)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 23, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7)             // mov r15, rdx
	e.Emit(0x48, 0x89, 0x54, 0x24, 0x38) // preserve domain handle
	emitDomainMoveCallForTest(e, &relocs, 0x38, 10)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 24, &doneJumps,
	)
	e.Emit(0x4c, 0x89, 0x7c, 0x24, 0x28) // entry.source = domain
	if sameDomain {
		emitDomainMoveCallForTest(e, &relocs, 0x38, 12)
		emitLifecycleStatusCheckForTest(
			e, runtimeabi.MemoryRuntimeV2StatusOK, 35, &doneJumps,
		)
	}
	emitDomainMoveCallForTest(e, &relocs, -1, 11)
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

func domainMoveDuplicateMainObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 20)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(96)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 40, &doneJumps,
	)
	emitDomainBindRequestOwnerForTest(e, &relocs)
	emitWorkerAttachForTest(e, &relocs, 5502, 0xa2a2, 0, 1)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 41, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, 65536, 16)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 42, &doneJumps,
	)
	for entryOffset := byte(24); entryOffset <= 56; entryOffset += 32 {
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
			runtimeabi.MemoryProcessRootDomainHandleV2,
		)
	}
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		8002,
		runtimeabi.MemoryDomainBudgetRequestV2)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 43, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7)
	e.Emit(0x4c, 0x89, 0xfa) // mov rdx, r15
	emitDomainMoveStackCallForTest(
		e, &relocs, 0x18, 2, runtimeabi.MemoryTransferTaskPayloadV2, 20,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument, 44, &doneJumps,
	)
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 45, &doneJumps,
	)
	e.Emit(0x4c, 0x8b, 0x6c, 0x24, 0x18)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x20)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 46, &doneJumps,
	)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 47, &doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 48, &doneJumps)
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
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 60, &doneJumps,
	)
	emitDomainBindRequestOwnerForTest(e, &relocs)
	emitWorkerAttachForTest(e, &relocs, 5504+requested%2, 0xa3a3, 0, 1)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 61, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, requested, 16)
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
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		8003,
		runtimeabi.MemoryDomainBudgetRequestV2)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 63, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7)
	e.Emit(0x48, 0x89, 0x54, 0x24, 0x38)
	emitDomainMoveCallForTest(e, &relocs, 0x38, 30)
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
	e.Emit(0x4c, 0x89, 0xf9) // mov rcx, r15: the issued authority mirrors the handle
	emitRuntimeCallForTest(e, relocs, symbol)
}

func domainMoveBudgetFailureMainObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 20)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(64)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 80, &doneJumps,
	)
	emitDomainBindRequestOwnerForTest(e, &relocs)
	emitWorkerAttachForTest(e, &relocs, 5506, 0xa4a4, 0, 1)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 81, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, 2*1048576, 16)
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
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		8004,
		runtimeabi.MemoryDomainBudgetRequestV2)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 83, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7)
	e.Emit(0x48, 0x89, 0x54, 0x24, 0x38)
	emitDomainMoveCallForTest(e, &relocs, 0x38, 40)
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

// domainMoveMixedBatchMainObjectForTest keeps the allocate out block at
// [rsp, rsp+40), the two move entries at rsp+0x10 and rsp+0x30 (filled after
// both allocations) and the saved (pointer, token) records at rsp+0x50 and
// rsp+0x60, so every stack displacement fits a positive 8-bit encoding.
func domainMoveMixedBatchMainObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 24)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(160)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 100, &doneJumps,
	)
	emitDomainBindRequestOwnerForTest(e, &relocs)
	emitWorkerAttachForTest(e, &relocs, 5507, 0xa5a5, 0, 1)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 101, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3)
	for index, requested := range []uint32{17, 65536} {
		emitDirectAllocateForTest(e, &relocs, requested, 16)
		emitLifecycleStatusCheckForTest(
			e, runtimeabi.MemoryRuntimeV2StatusOK, uint32(102+index), &doneJumps,
		)
		base := byte(0x50 + index*16)
		e.Emit(0x48, 0x8b, 0x04, 0x24)
		e.Emit(0x48, 0x89, 0x44, 0x24, base)
		e.Emit(0x48, 0x8b, 0x44, 0x24, 0x08)
		e.Emit(0x48, 0x89, 0x44, 0x24, base+8)
	}
	for index := byte(0); index < 2; index++ {
		entry := byte(0x10 + index*32)
		saved := byte(0x50 + index*16)
		e.Emit(0x48, 0x8b, 0x44, 0x24, saved)
		e.Emit(0x48, 0x89, 0x44, 0x24, entry)
		e.Emit(0x48, 0x8b, 0x44, 0x24, saved+8)
		e.Emit(0x48, 0x89, 0x44, 0x24, entry+8)
		emitDomainStoreRspQwordForTest(
			e, entry+16, runtimeabi.MemoryProcessRootDomainHandleV2,
		)
		emitDomainStoreRspQwordForTest(
			e, entry+24, runtimeabi.MemoryProcessRootDomainHandleV2,
		)
	}
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		8005,
		runtimeabi.MemoryDomainBudgetRequestV2)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 104, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7)
	e.Emit(0x4c, 0x89, 0xfa) // mov rdx, r15
	emitDomainMoveStackCallForTest(
		e, &relocs, 0x10, 2, runtimeabi.MemoryTransferTaskPayloadV2, 50,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 105, &doneJumps,
	)
	for index := byte(0); index < 2; index++ {
		entry := byte(0x10 + index*32)
		e.Emit(0x4c, 0x89, 0x7c, 0x24, entry+16)
		e.Emit(0x4c, 0x89, 0x7c, 0x24, entry+24)
	}
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	emitDomainMoveStackCallForTest(
		e, &relocs, 0x10, 2, runtimeabi.MemoryTransferTaskPayloadV2, 51,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 112, &doneJumps,
	)
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 113, &doneJumps,
	)
	for index := byte(0); index < 2; index++ {
		saved := byte(0x50 + index*16)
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

func domainMoveRemoteFreeMainObjectForTest(requested uint32) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 40)
	doneJumps := make([]int, 0, 48)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(80)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 120, &doneJumps,
	)
	emitDomainBindRequestOwnerForTest(e, &relocs)
	emitWorkerAttachForTest(e, &relocs, 5601, 0xb1b1, 0, 1)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 121, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, requested, 16)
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
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		8101,
		runtimeabi.MemoryDomainBudgetRequestV2)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 123, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0x54, 0x24, 0x40)
	emitDomainMoveCallForTest(e, &relocs, 0x40, 60)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 124, &doneJumps,
	)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 125, &doneJumps)
	e.MovR15Rax()
	for index, stackOffset := range []byte{0x18, 0x20, 0x40} {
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
	emitDirectAllocateForTest(e, &relocs, requested, 16)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 131, &doneJumps,
	)
	e.Emit(0x4c, 0x8b, 0x6c, 0x24, 0x18)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x20)
	e.Emit(0x4c, 0x8b, 0x6c, 0x24, 0x40)
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 132, &doneJumps,
	)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 133, &doneJumps,
	)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 134, &doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 135, &doneJumps)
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
	e.AddRspImm32(80)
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
	e.Emit(0x49, 0x8b, 0x4f, 0x10) // mov rcx, [r15+16]: authority mirrors the handle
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
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 161, &doneJumps,
	)
	emitDomainBindRequestOwnerForTest(e, &relocs)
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
		e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted, 164, &doneJumps,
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
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2, 8301, runtimeabi.MemoryDomainBudgetRequestV2)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 170, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7) // mov r15, rdx
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 171, &doneJumps,
	)
	e.Emit(0x4c, 0x89, 0xfa) // mov rdx, r15
	emitDomainMoveEmptyBatchToRdxForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusDomainClosed, 172, &doneJumps,
	)
	emitDomainUnbindForgedOwnersForTest(e, &relocs)
	emitLifecycleExitCallForTest(e, &relocs)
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

func domainMoveFatalMainObjectForTest(kind string) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 12)
	doneJumps := make([]int, 0, 16)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(64)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 180, &doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 5701, 0xc1c1, 0, 1)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 181, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, 65536, 16)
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
		e, 0x30, runtimeabi.MemoryProcessRootDomainHandleV2,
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
		emitDomainStoreRspQwordForTest(e, 0x28, 0x0000000100000002)
	default:
		panic("unknown domain move fatal kind")
	}
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	emitDomainMoveStackCallForTest(
		e, &relocs, 0x18, 1, runtimeabi.MemoryTransferActorMessageV2, 0,
	)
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
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 200, &doneJumps,
	)
	emitDomainBindRequestOwnerForTest(e, &relocs)
	emitWorkerAttachForTest(e, &relocs, 5801, 0xd1d1, 0, 1)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 201, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, 65536, 16)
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
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2, 8201, runtimeabi.MemoryDomainBudgetRequestV2)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 203, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5)
	e.Emit(0x48, 0x89, 0x54, 0x24, 0x38)
	emitDomainOpenImmediateForTest(
		e, &relocs, runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2, 8202, runtimeabi.MemoryDomainBudgetRequestV2)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 204, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd7)
	e.Emit(0x48, 0x89, 0x54, 0x24, 0x40)
	emitDomainMoveCallForTest(e, &relocs, 0x38, 70)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 205, &doneJumps,
	)
	e.Emit(0x4c, 0x89, 0x6c, 0x24, 0x28)
	emitDomainMoveCallForTest(e, &relocs, 0x40, 71)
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
