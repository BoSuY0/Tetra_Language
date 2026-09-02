//go:build linux && amd64

package memrt

import (
	"os/exec"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64TelemetrySnapshotWireIsNativelyDecodable(t *testing.T) {
	candidate, err := buildLinuxX64TelemetryCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64TelemetryCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		telemetrySnapshotMainObjectForTest(),
		"telemetry-wire",
	)
	output, err := exec.Command(path).Output()
	if err != nil {
		t.Fatalf("telemetry child: %v", err)
	}
	header, err := runtimeabi.DecodeMemoryTelemetryV4Header(output)
	if err != nil {
		t.Fatalf("DecodeMemoryTelemetryV4Header: %v", err)
	}
	if err := runtimeabi.ValidateMemoryTelemetryV4Snapshot(output); err != nil {
		t.Fatalf("ValidateMemoryTelemetryV4Snapshot: %v; header=%+v", err, header)
	}
	if header.DirectoryCount != 47 || header.CounterRecordCount != 47*30+6 ||
		header.TotalBytes != uint64(len(output)) || header.SnapshotSequence != 1 {
		t.Fatalf("telemetry header = %+v, bytes=%d", header, len(output))
	}
}

func TestLinuxX64TelemetrySizingNoWriteAndLifecycleAreExact(t *testing.T) {
	candidate, err := buildLinuxX64TelemetryCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64TelemetryCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		telemetrySizingMainObjectForTest(),
		"telemetry-sizing",
	)
	output, err := exec.Command(path).Output()
	if err != nil {
		t.Fatalf("telemetry sizing child: %v", err)
	}
	if err := runtimeabi.ValidateMemoryTelemetryV4Snapshot(output); err != nil {
		t.Fatalf("ValidateMemoryTelemetryV4Snapshot: %v", err)
	}
	header, err := runtimeabi.DecodeMemoryTelemetryV4Header(output)
	if err != nil || header.SnapshotSequence != 1 {
		t.Fatalf("sizing snapshot header = %+v, %v", header, err)
	}
}

func TestLinuxX64TelemetryDirectLifecycleCountersAreAuthoritative(t *testing.T) {
	candidate, err := buildLinuxX64TelemetryCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64TelemetryCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		telemetryLifecycleMainObjectForTest(65536),
		"telemetry-direct-lifecycle",
	)
	output, err := exec.Command(path).Output()
	if err != nil {
		t.Fatalf("telemetry direct child: %v", err)
	}
	if err := runtimeabi.ValidateMemoryTelemetryV4Snapshot(output); err != nil {
		t.Fatalf("ValidateMemoryTelemetryV4Snapshot: %v", err)
	}
	for _, scope := range []struct {
		kind runtimeabi.MemoryTelemetryV4ScopeKind
		id   uint64
	}{
		{runtimeabi.MemoryTelemetryV4ScopeProcess,
			runtimeabi.MemoryProcessRootDomainHandleV2},
		{runtimeabi.MemoryTelemetryV4ScopeShard, 1},
		{runtimeabi.MemoryTelemetryV4ScopeClass,
			runtimeabi.MemoryTelemetryV4DirectClassID},
	} {
		counters := telemetryCountersForScopeForTest(
			t,
			output,
			scope.kind,
			scope.id,
		)
		want := map[runtimeabi.MemoryTelemetryV4CounterID]uint64{
			runtimeabi.MemoryTelemetryV4CounterRequestedBytes:        0,
			runtimeabi.MemoryTelemetryV4CounterUsableBytes:           0,
			runtimeabi.MemoryTelemetryV4CounterLiveBytes:             0,
			runtimeabi.MemoryTelemetryV4CounterPeakLiveBytes:         65536,
			runtimeabi.MemoryTelemetryV4CounterLiveAllocations:       0,
			runtimeabi.MemoryTelemetryV4CounterAllocSuccess:          1,
			runtimeabi.MemoryTelemetryV4CounterFreeComplete:          1,
			runtimeabi.MemoryTelemetryV4CounterLocalFree:             1,
			runtimeabi.MemoryTelemetryV4CounterRemoteEnqueue:         0,
			runtimeabi.MemoryTelemetryV4CounterRemoteDrain:           0,
			runtimeabi.MemoryTelemetryV4CounterRemotePending:         0,
			runtimeabi.MemoryTelemetryV4CounterReservedBytes:         65536,
			runtimeabi.MemoryTelemetryV4CounterCommittedBytes:        0,
			runtimeabi.MemoryTelemetryV4CounterDecommittedBytes:      65536,
			runtimeabi.MemoryTelemetryV4CounterReleasedBytes:         0,
			runtimeabi.MemoryTelemetryV4CounterDecommittedCacheBytes: 65536,
			runtimeabi.MemoryTelemetryV4CounterDropBegin:             1,
			runtimeabi.MemoryTelemetryV4CounterDropComplete:          1,
		}
		for counter, value := range want {
			if counters[counter] != value {
				t.Fatalf(
					"scope %d/%d counter %d = %d, want %d",
					scope.kind,
					scope.id,
					counter,
					counters[counter],
					value,
				)
			}
		}
		if counters[runtimeabi.MemoryTelemetryV4CounterAllocSuccess] !=
			counters[runtimeabi.MemoryTelemetryV4CounterFreeComplete]+
				counters[runtimeabi.MemoryTelemetryV4CounterLiveAllocations] {
			t.Fatalf("scope %d/%d allocation equality failed", scope.kind, scope.id)
		}
		if counters[runtimeabi.MemoryTelemetryV4CounterRemoteEnqueue] !=
			counters[runtimeabi.MemoryTelemetryV4CounterRemoteDrain]+
				counters[runtimeabi.MemoryTelemetryV4CounterRemotePending] {
			t.Fatalf("scope %d/%d remote equality failed", scope.kind, scope.id)
		}
	}
}

func TestLinuxX64TelemetrySpanLifecyclePreservesExactRequestedBytes(t *testing.T) {
	const requested = 17
	allocationClass, status := runtimeabi.MemoryAllocationClassForRequestV2(
		uint64(requested),
	)
	if status != runtimeabi.MemoryRuntimeV2StatusOK || allocationClass.ClassIndex < 0 {
		t.Fatalf("classify span = %+v/%v", allocationClass, status)
	}
	candidate, err := buildLinuxX64TelemetryCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64TelemetryCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		telemetryLifecycleMainObjectForTest(requested),
		"telemetry-span-lifecycle",
	)
	output, err := exec.Command(path).Output()
	if err != nil {
		t.Fatalf("telemetry span child: %v", err)
	}
	if err := runtimeabi.ValidateMemoryTelemetryV4Snapshot(output); err != nil {
		t.Fatalf("ValidateMemoryTelemetryV4Snapshot: %v", err)
	}
	for _, scope := range []struct {
		kind runtimeabi.MemoryTelemetryV4ScopeKind
		id   uint64
	}{
		{runtimeabi.MemoryTelemetryV4ScopeProcess,
			runtimeabi.MemoryProcessRootDomainHandleV2},
		{runtimeabi.MemoryTelemetryV4ScopeShard, 1},
		{runtimeabi.MemoryTelemetryV4ScopeClass,
			uint64(allocationClass.ClassIndex)},
	} {
		counters := telemetryCountersForScopeForTest(t, output, scope.kind, scope.id)
		want := map[runtimeabi.MemoryTelemetryV4CounterID]uint64{
			runtimeabi.MemoryTelemetryV4CounterRequestedBytes:        0,
			runtimeabi.MemoryTelemetryV4CounterUsableBytes:           0,
			runtimeabi.MemoryTelemetryV4CounterPeakLiveBytes:         allocationClass.UsableBytes,
			runtimeabi.MemoryTelemetryV4CounterAllocSuccess:          1,
			runtimeabi.MemoryTelemetryV4CounterFreeComplete:          1,
			runtimeabi.MemoryTelemetryV4CounterReservedBytes:         allocationClass.SpanBytes,
			runtimeabi.MemoryTelemetryV4CounterCommittedBytes:        0,
			runtimeabi.MemoryTelemetryV4CounterDecommittedBytes:      allocationClass.SpanBytes,
			runtimeabi.MemoryTelemetryV4CounterDecommittedCacheBytes: allocationClass.SpanBytes,
			runtimeabi.MemoryTelemetryV4CounterDropBegin:             1,
			runtimeabi.MemoryTelemetryV4CounterDropComplete:          1,
		}
		for counter, value := range want {
			if counters[counter] != value {
				t.Fatalf(
					"scope %d/%d counter %d = %d, want %d",
					scope.kind, scope.id, counter, counters[counter], value,
				)
			}
		}
	}
}

func TestLinuxX64TelemetryRemoteSpanEqualityAcrossOwnerAndForeignShards(
	t *testing.T,
) {
	testLinuxX64TelemetryRemoteEquality(t, 17, "span")
}

func TestLinuxX64TelemetryRemoteDirectEqualityAcrossOwnerAndForeignShards(
	t *testing.T,
) {
	testLinuxX64TelemetryRemoteEquality(t, 65536, "direct")
}

func testLinuxX64TelemetryRemoteEquality(
	t *testing.T,
	requested uint32,
	allocationKind string,
) {
	t.Helper()
	allocationClass, status := runtimeabi.MemoryAllocationClassForRequestV2(
		uint64(requested),
	)
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("classify span = %+v/%v", allocationClass, status)
	}
	classID := uint64(allocationClass.ClassIndex)
	if allocationClass.ClassIndex < 0 {
		classID = uint64(runtimeabi.MemoryTelemetryV4DirectClassID)
	}
	path := linkRemoteMaintenanceRootProbeBinaryForTest(
		t,
		func(rootProbe maintenanceRootProbeForTest) *tobj.Object {
			return telemetryRemoteSpanMainObjectForTest(requested, rootProbe)
		},
		"telemetry-remote-"+allocationKind,
	)
	output, err := exec.Command(path).Output()
	if err != nil {
		t.Fatalf("telemetry remote child: %v", err)
	}
	if err := runtimeabi.ValidateMemoryTelemetryV4Snapshot(output); err != nil {
		t.Fatalf("ValidateMemoryTelemetryV4Snapshot: %v", err)
	}
	for _, scope := range []struct {
		kind runtimeabi.MemoryTelemetryV4ScopeKind
		id   uint64
	}{
		{runtimeabi.MemoryTelemetryV4ScopeProcess,
			runtimeabi.MemoryProcessRootDomainHandleV2},
		{runtimeabi.MemoryTelemetryV4ScopeShard, 1},
		{runtimeabi.MemoryTelemetryV4ScopeClass, classID},
	} {
		counters := telemetryCountersForScopeForTest(t, output, scope.kind, scope.id)
		want := map[runtimeabi.MemoryTelemetryV4CounterID]uint64{
			runtimeabi.MemoryTelemetryV4CounterLiveAllocations: 1,
			runtimeabi.MemoryTelemetryV4CounterAllocSuccess:    2,
			runtimeabi.MemoryTelemetryV4CounterFreeComplete:    1,
			runtimeabi.MemoryTelemetryV4CounterRemoteEnqueue:   1,
			runtimeabi.MemoryTelemetryV4CounterRemoteDrain:     1,
			runtimeabi.MemoryTelemetryV4CounterRemotePending:   0,
			runtimeabi.MemoryTelemetryV4CounterQueueDepth:      0,
			runtimeabi.MemoryTelemetryV4CounterReuse:           1,
		}
		for counter, value := range want {
			if counters[counter] != value {
				t.Fatalf(
					"scope %d/%d counter %d = %d, want %d",
					scope.kind, scope.id, counter, counters[counter], value,
				)
			}
		}
	}
	foreign := telemetryCountersForScopeForTest(
		t, output, runtimeabi.MemoryTelemetryV4ScopeShard, 2,
	)
	if foreign[runtimeabi.MemoryTelemetryV4CounterRemoteEnqueue] != 0 ||
		foreign[runtimeabi.MemoryTelemetryV4CounterRemoteDrain] != 0 ||
		foreign[runtimeabi.MemoryTelemetryV4CounterDropComplete] != 1 {
		t.Fatalf("foreign shard counters = %+v", foreign)
	}
}

func TestLinuxX64TelemetryWorkerAndDomainScopesAreCanonical(t *testing.T) {
	candidate, err := buildLinuxX64TelemetryCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64TelemetryCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		telemetryWorkerDomainMainObjectForTest(),
		"telemetry-worker-domain",
	)
	output, err := exec.Command(path).Output()
	if err != nil {
		t.Fatalf("telemetry worker/domain child: %v", err)
	}
	if err := runtimeabi.ValidateMemoryTelemetryV4Snapshot(output); err != nil {
		t.Fatalf("ValidateMemoryTelemetryV4Snapshot: %v", err)
	}
	header, err := runtimeabi.DecodeMemoryTelemetryV4Header(output)
	if err != nil || header.DirectoryCount != 50 {
		t.Fatalf("worker/domain header = %+v, %v", header, err)
	}
	entries := telemetryDirectoryEntriesForTest(t, output)
	parentHandle := uint64(0x0000000100000002)
	childHandle := uint64(0x0000000100000003)
	wantPrefix := []runtimeabi.MemoryTelemetryV4DirectoryEntry{
		{
			ScopeKind: runtimeabi.MemoryTelemetryV4ScopeProcess,
			ScopeID:   runtimeabi.MemoryProcessRootDomainHandleV2,
		},
		{
			ScopeKind:     runtimeabi.MemoryTelemetryV4ScopeShard,
			ScopeID:       1,
			ParentScopeID: runtimeabi.MemoryProcessRootDomainHandleV2,
		},
		{
			ScopeKind:     runtimeabi.MemoryTelemetryV4ScopeDomain,
			ScopeID:       parentHandle,
			ParentScopeID: runtimeabi.MemoryProcessRootDomainHandleV2,
		},
		{
			ScopeKind:     runtimeabi.MemoryTelemetryV4ScopeDomain,
			ScopeID:       childHandle,
			ParentScopeID: parentHandle,
		},
	}
	for index, want := range wantPrefix {
		got := entries[index]
		if got.ScopeKind != want.ScopeKind || got.ScopeID != want.ScopeID ||
			got.ParentScopeID != want.ParentScopeID {
			t.Fatalf("directory[%d] = %+v, want identity %+v", index, got, want)
		}
	}
	process := telemetryCountersForScopeForTest(
		t,
		output,
		runtimeabi.MemoryTelemetryV4ScopeProcess,
		runtimeabi.MemoryProcessRootDomainHandleV2,
	)
	if process[runtimeabi.MemoryTelemetryV4CounterWorkerCount] != 1 ||
		process[runtimeabi.MemoryTelemetryV4CounterAllocatorMode] != 1 {
		t.Fatalf("process worker/mode counters = %+v", process)
	}
	shard := telemetryCountersForScopeForTest(
		t, output, runtimeabi.MemoryTelemetryV4ScopeShard, 1,
	)
	if shard[runtimeabi.MemoryTelemetryV4CounterAllocatorMode] != 1 {
		t.Fatalf("shard allocator mode = %+v", shard)
	}
	for _, handle := range []uint64{parentHandle, childHandle} {
		domain := telemetryCountersForScopeForTest(
			t, output, runtimeabi.MemoryTelemetryV4ScopeDomain, handle,
		)
		for counter, value := range domain {
			if value != 0 {
				t.Fatalf("domain %x counter %d = %d, want zero", handle, counter, value)
			}
		}
	}
}

func TestLinuxX64TelemetryFailedAllocationDoesNotAdvanceCounters(t *testing.T) {
	candidate, err := buildLinuxX64TelemetryCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64TelemetryCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		telemetryAllocationFaultMainObjectForTest(),
		"telemetry-allocation-fault",
	)
	output, err := exec.Command(path).Output()
	if err != nil {
		t.Fatalf("telemetry allocation fault child: %v", err)
	}
	if err := runtimeabi.ValidateMemoryTelemetryV4Snapshot(output); err != nil {
		t.Fatalf("ValidateMemoryTelemetryV4Snapshot: %v", err)
	}
	for _, scope := range []struct {
		kind runtimeabi.MemoryTelemetryV4ScopeKind
		id   uint64
	}{
		{runtimeabi.MemoryTelemetryV4ScopeProcess,
			runtimeabi.MemoryProcessRootDomainHandleV2},
		{runtimeabi.MemoryTelemetryV4ScopeShard, 1},
		{runtimeabi.MemoryTelemetryV4ScopeClass,
			uint64(runtimeabi.MemoryTelemetryV4DirectClassID)},
	} {
		counters := telemetryCountersForScopeForTest(t, output, scope.kind, scope.id)
		for _, counter := range []runtimeabi.MemoryTelemetryV4CounterID{
			runtimeabi.MemoryTelemetryV4CounterRequestedBytes,
			runtimeabi.MemoryTelemetryV4CounterUsableBytes,
			runtimeabi.MemoryTelemetryV4CounterLiveBytes,
			runtimeabi.MemoryTelemetryV4CounterPeakLiveBytes,
			runtimeabi.MemoryTelemetryV4CounterLiveAllocations,
			runtimeabi.MemoryTelemetryV4CounterAllocSuccess,
			runtimeabi.MemoryTelemetryV4CounterReservedBytes,
			runtimeabi.MemoryTelemetryV4CounterCommittedBytes,
		} {
			if counters[counter] != 0 {
				t.Fatalf(
					"scope %d/%d failed-allocation counter %d = %d",
					scope.kind, scope.id, counter, counters[counter],
				)
			}
		}
	}
}

func TestLinuxX64TelemetryTrimReleasesCachedMappingsExactly(t *testing.T) {
	for _, requested := range []uint32{17, 65536} {
		requested := requested
		name := "span"
		if requested > 32768 {
			name = "direct"
		}
		t.Run(name, func(t *testing.T) {
			allocationClass, status := runtimeabi.MemoryAllocationClassForRequestV2(
				uint64(requested),
			)
			if status != runtimeabi.MemoryRuntimeV2StatusOK {
				t.Fatalf("classify %d = %+v/%v", requested, allocationClass, status)
			}
			classID := uint64(allocationClass.ClassIndex)
			mappingBytes := allocationClass.SpanBytes
			if allocationClass.ClassIndex < 0 {
				classID = uint64(runtimeabi.MemoryTelemetryV4DirectClassID)
				mappingBytes = allocationClass.UsableBytes
			}
			candidate, err := buildLinuxX64TelemetryCandidateObject()
			if err != nil {
				t.Fatalf("buildLinuxX64TelemetryCandidateObject: %v", err)
			}
			path := linkLifecycleConcurrentBinaryForTest(
				t,
				addLifecycleRootProbeForTest(candidate),
				telemetryTrimMainObjectForTest(requested),
				"telemetry-trim",
			)
			output, err := exec.Command(path).Output()
			if err != nil {
				t.Fatalf("telemetry trim child: %v", err)
			}
			if err := runtimeabi.ValidateMemoryTelemetryV4Snapshot(output); err != nil {
				t.Fatalf("ValidateMemoryTelemetryV4Snapshot: %v", err)
			}
			for _, scope := range []struct {
				kind runtimeabi.MemoryTelemetryV4ScopeKind
				id   uint64
			}{
				{runtimeabi.MemoryTelemetryV4ScopeProcess,
					runtimeabi.MemoryProcessRootDomainHandleV2},
				{runtimeabi.MemoryTelemetryV4ScopeShard, 1},
				{runtimeabi.MemoryTelemetryV4ScopeClass, classID},
			} {
				counters := telemetryCountersForScopeForTest(
					t, output, scope.kind, scope.id,
				)
				want := map[runtimeabi.MemoryTelemetryV4CounterID]uint64{
					runtimeabi.MemoryTelemetryV4CounterReservedBytes:         0,
					runtimeabi.MemoryTelemetryV4CounterCommittedBytes:        0,
					runtimeabi.MemoryTelemetryV4CounterDecommittedBytes:      mappingBytes,
					runtimeabi.MemoryTelemetryV4CounterReleasedBytes:         mappingBytes,
					runtimeabi.MemoryTelemetryV4CounterDecommittedCacheBytes: 0,
					runtimeabi.MemoryTelemetryV4CounterLiveAllocations:       0,
					runtimeabi.MemoryTelemetryV4CounterAllocSuccess:          1,
					runtimeabi.MemoryTelemetryV4CounterFreeComplete:          1,
				}
				for counter, value := range want {
					if counters[counter] != value {
						t.Fatalf(
							"scope %d/%d trim counter %d = %d, want %d",
							scope.kind,
							scope.id,
							counter,
							counters[counter],
							value,
						)
					}
				}
			}
		})
	}
}

func telemetryDirectoryEntriesForTest(
	t *testing.T,
	snapshot []byte,
) []runtimeabi.MemoryTelemetryV4DirectoryEntry {
	t.Helper()
	header, err := runtimeabi.DecodeMemoryTelemetryV4Header(snapshot)
	if err != nil {
		t.Fatalf("DecodeMemoryTelemetryV4Header: %v", err)
	}
	entries := make([]runtimeabi.MemoryTelemetryV4DirectoryEntry, 0, header.DirectoryCount)
	for index := uint32(0); index < header.DirectoryCount; index++ {
		offset := int(header.DirectoryOffset) +
			int(index)*runtimeabi.MemoryRuntimeTelemetryDirectoryEntryBytesV4
		entry, err := runtimeabi.DecodeMemoryTelemetryV4DirectoryEntry(snapshot[offset:])
		if err != nil {
			t.Fatalf("DecodeMemoryTelemetryV4DirectoryEntry: %v", err)
		}
		entries = append(entries, entry)
	}
	return entries
}

func telemetryCountersForScopeForTest(
	t *testing.T,
	snapshot []byte,
	kind runtimeabi.MemoryTelemetryV4ScopeKind,
	id uint64,
) map[runtimeabi.MemoryTelemetryV4CounterID]uint64 {
	t.Helper()
	header, err := runtimeabi.DecodeMemoryTelemetryV4Header(snapshot)
	if err != nil {
		t.Fatalf("DecodeMemoryTelemetryV4Header: %v", err)
	}
	for index := uint32(0); index < header.DirectoryCount; index++ {
		offset := int(header.DirectoryOffset) +
			int(index)*runtimeabi.MemoryRuntimeTelemetryDirectoryEntryBytesV4
		entry, err := runtimeabi.DecodeMemoryTelemetryV4DirectoryEntry(
			snapshot[offset:],
		)
		if err != nil {
			t.Fatalf("DecodeMemoryTelemetryV4DirectoryEntry: %v", err)
		}
		if entry.ScopeKind != kind || entry.ScopeID != id {
			continue
		}
		out := make(map[runtimeabi.MemoryTelemetryV4CounterID]uint64)
		for recordIndex := uint32(0); recordIndex < entry.RecordCount; recordIndex++ {
			recordOffset := int(entry.RecordsOffset) +
				int(recordIndex)*runtimeabi.MemoryRuntimeTelemetryCounterRecordBytesV4
			record, err := runtimeabi.DecodeMemoryTelemetryV4CounterRecord(
				snapshot[recordOffset:],
			)
			if err != nil {
				t.Fatalf("DecodeMemoryTelemetryV4CounterRecord: %v", err)
			}
			out[record.CounterID] = record.Value
		}
		return out
	}
	t.Fatalf("telemetry scope %d/%d not found", kind, id)
	return nil
}

func telemetrySnapshotMainObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 4)
	doneJumps := make([]int, 0, 8)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		70,
		&doneJumps,
	)
	e.Emit(0x31, 0xff) // xor edi, edi
	e.Emit(0x31, 0xf6) // xor esi, esi
	e.XorEdxEdx()
	emitRuntimeCallForTest(
		e,
		&relocs,
		runtimeabi.MemoryRuntimeTelemetrySnapshotV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		71,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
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
	emitLifecycleFailureForTest(e, 72, &doneJumps)
	patchMemoryRuntimeJump(e, mappedAt, len(e.Buf))
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.Emit(0x4c, 0x89, 0xee) // mov rsi, r13
	e.XorEdxEdx()
	emitRuntimeCallForTest(
		e,
		&relocs,
		runtimeabi.MemoryRuntimeTelemetrySnapshotV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		73,
		&doneJumps,
	)
	e.MovEdiImm32(1)
	e.Emit(0x4c, 0x89, 0xe6) // mov rsi, r12
	e.Emit(0x4c, 0x89, 0xea) // mov rdx, r13
	e.MovEaxImm32(linuxSysWrite)
	e.Syscall()
	e.Emit(0x4c, 0x39, 0xe8) // cmp rax, r13
	writtenAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 74, &doneJumps)
	patchMemoryRuntimeJump(e, writtenAt, len(e.Buf))
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.Emit(0x4c, 0x89, 0xee) // mov rsi, r13
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	unmappedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 75, &doneJumps)
	patchMemoryRuntimeJump(e, unmappedAt, len(e.Buf))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		76,
		&doneJumps,
	)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func telemetrySizingMainObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 12)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)

	e.Emit(0x31, 0xff) // xor edi, edi
	e.Emit(0x31, 0xf6) // xor esi, esi
	e.XorEdxEdx()
	emitRuntimeCallForTest(
		e, &relocs, runtimeabi.MemoryRuntimeTelemetrySnapshotV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusNotInitialized, 140, &doneJumps,
	)
	e.Emit(0x48, 0x85, 0xd2) // test rdx, rdx
	preInitSizeZeroAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 141, &doneJumps)
	patchMemoryRuntimeJump(e, preInitSizeZeroAt, len(e.Buf))

	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 142, &doneJumps,
	)

	e.Emit(0x31, 0xff) // xor edi, edi
	e.Emit(0x31, 0xf6) // xor esi, esi
	e.MovEdxImm32(1)
	emitRuntimeCallForTest(
		e, &relocs, runtimeabi.MemoryRuntimeTelemetrySnapshotV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument, 143, &doneJumps,
	)
	e.Emit(0x48, 0x85, 0xd2) // test rdx, rdx
	invalidFlagsSizeZeroAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 144, &doneJumps)
	patchMemoryRuntimeJump(e, invalidFlagsSizeZeroAt, len(e.Buf))

	e.Emit(0x31, 0xff) // xor edi, edi
	e.Emit(0x31, 0xf6) // xor esi, esi
	e.XorEdxEdx()
	emitRuntimeCallForTest(
		e, &relocs, runtimeabi.MemoryRuntimeTelemetrySnapshotV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 145, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
	e.Emit(0x31, 0xff)       // xor edi, edi
	e.Emit(0x4c, 0x89, 0xee) // mov rsi, r13
	e.XorEdxEdx()
	emitRuntimeCallForTest(
		e, &relocs, runtimeabi.MemoryRuntimeTelemetrySnapshotV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument, 146, &doneJumps,
	)
	e.Emit(0x4c, 0x39, 0xea) // cmp rdx, r13
	invalidPairRequiredAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 147, &doneJumps)
	patchMemoryRuntimeJump(e, invalidPairRequiredAt, len(e.Buf))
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
	emitLifecycleFailureForTest(e, 148, &doneJumps)
	patchMemoryRuntimeJump(e, mappedAt, len(e.Buf))
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	e.MovEaxImm32(0x12345678)
	e.Emit(0x49, 0x89, 0x04, 0x24) // mov [r12], rax

	e.Emit(0x4c, 0x89, 0xe7)       // mov rdi, r12
	e.Emit(0x4c, 0x89, 0xee)       // mov rsi, r13
	e.Emit(0x48, 0x83, 0xee, 0x01) // sub rsi, 1
	e.XorEdxEdx()
	emitRuntimeCallForTest(
		e, &relocs, runtimeabi.MemoryRuntimeTelemetrySnapshotV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusBufferTooSmall, 149, &doneJumps,
	)
	e.Emit(0x4c, 0x39, 0xea) // cmp rdx, r13
	requiredAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 150, &doneJumps)
	patchMemoryRuntimeJump(e, requiredAt, len(e.Buf))
	e.Emit(0x49, 0x8b, 0x04, 0x24) // mov rax, [r12]
	e.CmpRaxImm32(0x12345678)
	unchangedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 151, &doneJumps)
	patchMemoryRuntimeJump(e, unchangedAt, len(e.Buf))
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.Emit(0x4c, 0x89, 0xee) // mov rsi, r13
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	undersizedUnmappedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 152, &doneJumps)
	patchMemoryRuntimeJump(e, undersizedUnmappedAt, len(e.Buf))

	emitTelemetrySnapshotWriteForTest(e, &relocs, 153, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 158, &doneJumps,
	)
	e.Emit(0x31, 0xff) // xor edi, edi
	e.Emit(0x31, 0xf6) // xor esi, esi
	e.XorEdxEdx()
	emitRuntimeCallForTest(
		e, &relocs, runtimeabi.MemoryRuntimeTelemetrySnapshotV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusShutDown, 159, &doneJumps,
	)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func telemetryLifecycleMainObjectForTest(requested uint32) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 12)
	doneJumps := make([]int, 0, 16)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(48)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		80,
		&doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 5001, 0x5151, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		81,
		&doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx
	emitDirectAllocateForTest(e, &relocs, requested, 16, 0)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		82,
		&doneJumps,
	)
	emitLargeCacheDropCurrentForTest(e, &relocs, 83, &doneJumps)

	e.Emit(0x31, 0xff) // xor edi, edi
	e.Emit(0x31, 0xf6) // xor esi, esi
	e.XorEdxEdx()
	emitRuntimeCallForTest(
		e,
		&relocs,
		runtimeabi.MemoryRuntimeTelemetrySnapshotV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		84,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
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
	emitLifecycleFailureForTest(e, 85, &doneJumps)
	patchMemoryRuntimeJump(e, mappedAt, len(e.Buf))
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.Emit(0x4c, 0x89, 0xee) // mov rsi, r13
	e.XorEdxEdx()
	emitRuntimeCallForTest(
		e,
		&relocs,
		runtimeabi.MemoryRuntimeTelemetrySnapshotV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		86,
		&doneJumps,
	)
	e.MovEdiImm32(1)
	e.Emit(0x4c, 0x89, 0xe6) // mov rsi, r12
	e.Emit(0x4c, 0x89, 0xea) // mov rdx, r13
	e.MovEaxImm32(linuxSysWrite)
	e.Syscall()
	e.Emit(0x4c, 0x39, 0xe8) // cmp rax, r13
	writtenAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 87, &doneJumps)
	patchMemoryRuntimeJump(e, writtenAt, len(e.Buf))
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.Emit(0x4c, 0x89, 0xee) // mov rsi, r13
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	unmappedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 88, &doneJumps)
	patchMemoryRuntimeJump(e, unmappedAt, len(e.Buf))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeTrimV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		89,
		&doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 90, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps, 48)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func telemetryRemoteSpanMainObjectForTest(
	requested uint32,
	rootProbe maintenanceRootProbeForTest,
) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 32)
	doneJumps := make([]int, 0, 40)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(48)
	emitMaintenanceLoadExactRootForTest(e, &relocs, rootProbe)
	e.Emit(0x49, 0x89, 0xc4)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 100, &doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 5101, 0x6161, 0, 1)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 101, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx
	emitDirectAllocateForTest(e, &relocs, requested, 16, 0)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 102, &doneJumps,
	)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 103, &doneJumps)
	e.MovR15Rax()
	e.Emit(0x48, 0x8b, 0x04, 0x24)
	e.Emit(0x49, 0x89, 0x07)
	e.Emit(0x48, 0x8b, 0x44, 0x24, 0x08)
	e.Emit(0x49, 0x89, 0x47, 0x08)
	emitWorkerAttachForTest(e, &relocs, 5102, 0x6262, 0, 2)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 104, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5)
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 105, &doneJumps)
	e.Emit(0x49, 0x89, 0xc6)
	childAt := emitWorkerCloneSetTLSForTest(e, 106, &doneJumps)
	e.Emit(0x41, 0xc7, 0x47, 0x20, 1, 0, 0, 0)
	emitRemoteWaitChildForTest(e, 107, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootRemoteCountOffset), 1, 108, &doneJumps,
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
		e, runtimeabi.MemoryRuntimeV2StatusOK, 109, &doneJumps,
	)
	e.CmpRdxImm32(1)
	maintenanceProgressAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 110, &doneJumps)
	patchRuntimeJumpForTest(e, maintenanceProgressAt)
	emitDirectAllocateForTest(e, &relocs, requested, 16, 0)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 111, &doneJumps,
	)
	emitTelemetrySnapshotWriteForTest(e, &relocs, 112, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 116, &doneJumps,
	)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 117, &doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 118, &doneJumps)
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
	e.AddRspImm32(48)
	emitWorkerTestRestoreAndReturn(e)

	patchMemoryRuntimeJump(e, childAt, len(e.Buf))
	waitAt := len(e.Buf)
	e.Emit(0x41, 0x83, 0x7f, 0x20, 0)
	startedAt := e.JnzRel32()
	e.Emit(0xf3, 0x90)
	waitJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, waitJumpAt, waitAt)
	patchMemoryRuntimeJump(e, startedAt, len(e.Buf))
	emitWorkerAttachForTest(e, &relocs, 5102, 0x6262, 13, 3)
	emitWorkerChildStatusOrExitForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 130,
	)
	e.Emit(0x4c, 0x89, 0xeb)
	e.Emit(0x4d, 0x8b, 0x2f)
	e.Emit(0x4d, 0x8b, 0x77, 0x08)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitWorkerChildStatusOrExitForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 131,
	)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitWorkerChildStatusOrExitForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 132,
	)
	e.Emit(0x48, 0x89, 0xdf)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitWorkerChildStatusOrExitForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 133,
	)
	emitWorkerChildExitForTest(e, 0)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func telemetryWorkerDomainMainObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 16)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(48)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 160, &doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 5201, 0x7171, 0, 1)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 161, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx
	emitDomainOpenImmediateForTest(
		e,
		&relocs,
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryDomainTaskV2,
		runtimeabi.MemoryDomainOwnerTaskV2,
		3001,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 162, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5)       // mov r13, rdx
	e.Emit(0x48, 0x89, 0x14, 0x24) // mov [rsp], rdx
	emitDomainOpenRegisterForTest(
		e,
		&relocs,
		13,
		runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2,
		7002,
		0,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 163, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd6)             // mov r14, rdx
	e.Emit(0x48, 0x89, 0x54, 0x24, 0x08) // mov [rsp+8], rdx
	emitTelemetrySnapshotWriteForTest(e, &relocs, 164, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x7c, 0x24, 0x08) // mov r15, [rsp+8]
	emitDomainCloseRegisterForTest(e, &relocs, 15)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 169, &doneJumps,
	)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24) // mov r13, [rsp]
	emitDomainCloseRegisterForTest(e, &relocs, 13)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 170, &doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 171, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps, 48)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func telemetryAllocationFaultMainObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 16)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(48)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 180, &doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 5301, 0x8181, 0, 1)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 181, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx
	e.Emit(0x31, 0xff)
	e.Emit(0x31, 0xf6)
	e.XorEdxEdx()
	emitRuntimeCallForTest(
		e, &relocs, runtimeabi.MemoryRuntimeTelemetrySnapshotV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 182, &doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5) // mov r13, rdx
	e.Emit(0x31, 0xff)
	e.Emit(0x4c, 0x89, 0xee) // mov rsi, r13
	e.MovEdxImm32(3)
	e.MovR10dImm32(0x22)
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff)
	e.Emit(0x45, 0x31, 0xc9)
	e.MovEaxImm32(linuxSysMmap)
	e.Syscall()
	e.TestRaxRax()
	mappedAt := e.JgeRel32()
	emitLifecycleFailureForTest(e, 183, &doneJumps)
	patchMemoryRuntimeJump(e, mappedAt, len(e.Buf))
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax

	emitDirectInstallSyscallErrnoFilterForTest(e, linuxSysMmap, 5, 184)
	emitDirectAllocateForTest(e, &relocs, 65536, 16, 0)
	const packedEIO = uint64(5)<<32 |
		uint64(runtimeabi.MemoryRuntimeV2StatusOSError)
	emitWorkerPackedStatusCheckForTest(e, packedEIO, 186, &doneJumps)

	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.Emit(0x4c, 0x89, 0xee) // mov rsi, r13
	e.XorEdxEdx()
	emitRuntimeCallForTest(
		e, &relocs, runtimeabi.MemoryRuntimeTelemetrySnapshotV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 187, &doneJumps,
	)
	e.MovEdiImm32(1)
	e.Emit(0x4c, 0x89, 0xe6) // mov rsi, r12
	e.Emit(0x4c, 0x89, 0xea) // mov rdx, r13
	e.MovEaxImm32(linuxSysWrite)
	e.Syscall()
	e.Emit(0x4c, 0x39, 0xe8) // cmp rax, r13
	writtenAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 188, &doneJumps)
	patchMemoryRuntimeJump(e, writtenAt, len(e.Buf))
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.Emit(0x4c, 0x89, 0xee) // mov rsi, r13
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	unmappedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 189, &doneJumps)
	patchMemoryRuntimeJump(e, unmappedAt, len(e.Buf))
	emitDirectDetachAndShutdownForTest(e, &relocs, 190, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps, 48)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func telemetryTrimMainObjectForTest(requested uint32) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 16)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(48)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 200, &doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 5401, 0x9191, 0, 1)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 201, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx
	emitDirectAllocateForTest(e, &relocs, requested, 16, 0)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 202, &doneJumps,
	)
	emitLargeCacheDropCurrentForTest(e, &relocs, 203, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeTrimV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, 204, &doneJumps,
	)
	emitTelemetrySnapshotWriteForTest(e, &relocs, 205, &doneJumps)
	emitDirectDetachAndShutdownForTest(e, &relocs, 210, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps, 48)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitTelemetrySnapshotWriteForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x31, 0xff)
	e.Emit(0x31, 0xf6)
	e.XorEdxEdx()
	emitRuntimeCallForTest(
		e, relocs, runtimeabi.MemoryRuntimeTelemetrySnapshotV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, failureCode, doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5)
	e.Emit(0x31, 0xff)
	e.Emit(0x4c, 0x89, 0xee)
	e.MovEdxImm32(3)
	e.MovR10dImm32(0x22)
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff)
	e.Emit(0x45, 0x31, 0xc9)
	e.MovEaxImm32(linuxSysMmap)
	e.Syscall()
	e.TestRaxRax()
	mappedAt := e.JgeRel32()
	emitLifecycleFailureForTest(e, failureCode+1, doneJumps)
	patchMemoryRuntimeJump(e, mappedAt, len(e.Buf))
	e.Emit(0x49, 0x89, 0xc4)
	e.Emit(0x4c, 0x89, 0xe7)
	e.Emit(0x4c, 0x89, 0xee)
	e.XorEdxEdx()
	emitRuntimeCallForTest(
		e, relocs, runtimeabi.MemoryRuntimeTelemetrySnapshotV2Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, failureCode+2, doneJumps,
	)
	e.MovEdiImm32(1)
	e.Emit(0x4c, 0x89, 0xe6)
	e.Emit(0x4c, 0x89, 0xea)
	e.MovEaxImm32(linuxSysWrite)
	e.Syscall()
	e.Emit(0x4c, 0x39, 0xe8)
	writtenAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode+3, doneJumps)
	patchMemoryRuntimeJump(e, writtenAt, len(e.Buf))
	e.Emit(0x4c, 0x89, 0xe7)
	e.Emit(0x4c, 0x89, 0xee)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	unmappedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode+4, doneJumps)
	patchMemoryRuntimeJump(e, unmappedAt, len(e.Buf))
}
