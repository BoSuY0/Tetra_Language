package runtimeabi

import (
	"encoding/binary"
	"encoding/hex"
	"reflect"
	"testing"
	"unsafe"
)

func TestMemoryTelemetryV4SchemaDigestBindsFullWire(t *testing.T) {
	if MemoryRuntimeTelemetrySchemaV4 != "tetra.runtime.memory.v4" {
		t.Fatalf("telemetry schema = %q", MemoryRuntimeTelemetrySchemaV4)
	}
	// Exact payload_sha256 of the tetra.runtime.memory.v4 authority block in
	// docs/architecture/execution_kernel_memrt_binding_v1.md.
	const wantDigest = "5ae596c4784f72e92890609337c6ce392fe086809243ef73a026ad3da3697d65"
	if got := MemoryRuntimeTelemetryWireDigestV4(); hex.EncodeToString(got[:]) != wantDigest {
		t.Fatalf("telemetry wire digest = %x, want %s", got, wantDigest)
	}
	wantSpecs := []MemoryTelemetryV4CounterSpec{
		{MemoryTelemetryV4CounterRequestedBytes, "requested_bytes"},
		{MemoryTelemetryV4CounterUsableBytes, "usable_bytes"},
		{MemoryTelemetryV4CounterLiveBytes, "live_bytes"},
		{MemoryTelemetryV4CounterPeakLiveBytes, "peak_live_bytes"},
		{MemoryTelemetryV4CounterLiveAllocations, "live_allocations"},
		{MemoryTelemetryV4CounterAllocSuccess, "alloc_success"},
		{MemoryTelemetryV4CounterFreeComplete, "free_complete"},
		{MemoryTelemetryV4CounterLocalFree, "local_free"},
		{MemoryTelemetryV4CounterRemoteEnqueue, "remote_enqueue"},
		{MemoryTelemetryV4CounterRemoteDrain, "remote_drain"},
		{MemoryTelemetryV4CounterRemotePending, "remote_pending"},
		{MemoryTelemetryV4CounterReuse, "reuse"},
		{MemoryTelemetryV4CounterReservedBytes, "reserved_bytes"},
		{MemoryTelemetryV4CounterCommittedBytes, "committed_bytes"},
		{MemoryTelemetryV4CounterDecommittedBytes, "decommitted_bytes"},
		{MemoryTelemetryV4CounterReleasedBytes, "released_bytes"},
		{MemoryTelemetryV4CounterCommittedEmptyBytes, "committed_empty_bytes"},
		{MemoryTelemetryV4CounterDecommittedCacheBytes, "decommitted_cache_bytes"},
		{MemoryTelemetryV4CounterDropBegin, "drop_begin"},
		{MemoryTelemetryV4CounterDropComplete, "drop_complete"},
		{MemoryTelemetryV4CounterDropFatal, "drop_fatal"},
		{MemoryTelemetryV4CounterQueueDepth, "queue_depth"},
		{MemoryTelemetryV4CounterWorkerCount, "worker_count"},
		{MemoryTelemetryV4CounterAllocatorMode, "allocator_mode"},
		{MemoryTelemetryV4CounterActorMovedBytes, "actor_moved_bytes"},
		{MemoryTelemetryV4CounterActorCopiedBytes, "actor_copied_bytes"},
		{MemoryTelemetryV4CounterActorLogicalPayloadBytes,
			"actor_logical_payload_bytes"},
		{MemoryTelemetryV4CounterTaskMovedBytes, "task_moved_bytes"},
		{MemoryTelemetryV4CounterTaskCopiedBytes, "task_copied_bytes"},
		{MemoryTelemetryV4CounterTaskLogicalPayloadBytes,
			"task_logical_payload_bytes"},
		{MemoryTelemetryV4CounterDebugIslandReservedVirtualBytes,
			"debug_island_reserved_virtual_bytes"},
		{MemoryTelemetryV4CounterDebugIslandReservedMappingCount,
			"debug_island_reserved_mapping_count"},
		{MemoryTelemetryV4CounterDebugIslandRetainedVirtualBytes,
			"debug_island_retained_virtual_bytes"},
		{MemoryTelemetryV4CounterDebugIslandRetainedMappingCount,
			"debug_island_retained_mapping_count"},
		{MemoryTelemetryV4CounterDebugIslandVirtualCap,
			"debug_island_virtual_cap"},
		{MemoryTelemetryV4CounterDebugIslandMappingCap,
			"debug_island_mapping_cap"},
	}
	if got := MemoryTelemetryV4CounterSpecs(); !reflect.DeepEqual(got, wantSpecs) {
		t.Fatalf("telemetry counter specs = %#v, want %#v", got, wantSpecs)
	}
}

func TestMemoryTelemetryV4WireLayoutAndEnumsAreStable(t *testing.T) {
	if MemoryRuntimeTelemetryMagicV4 != "TETMEM4\x00" ||
		MemoryRuntimeTelemetryVersionV4 != 4 ||
		MemoryRuntimeTelemetryEndianLittleV4 != 1 ||
		MemoryRuntimeTelemetryHeaderBytesV4 != 96 ||
		MemoryRuntimeTelemetryDirectoryEntryBytesV4 != 48 ||
		MemoryRuntimeTelemetryCounterRecordBytesV4 != 16 {
		t.Fatalf("telemetry v4 wire constants changed")
	}
	if MemoryTelemetryV4DirectClassID != 45 ||
		MemoryTelemetryV4ClassScopeCount != 46 {
		t.Fatalf("telemetry v4 class scope constants changed")
	}
	header := MemoryTelemetryV4Header{}
	if unsafe.Sizeof(header) != MemoryRuntimeTelemetryHeaderBytesV4 ||
		unsafe.Offsetof(header.Magic) != 0 || unsafe.Offsetof(header.Version) != 8 ||
		unsafe.Offsetof(header.HeaderBytes) != 10 ||
		unsafe.Offsetof(header.Endian) != 12 ||
		unsafe.Offsetof(header.PointerBytes) != 13 ||
		unsafe.Offsetof(header.DirectoryEntryBytes) != 14 ||
		unsafe.Offsetof(header.TotalBytes) != 16 ||
		unsafe.Offsetof(header.SnapshotSequence) != 24 ||
		unsafe.Offsetof(header.DirectoryOffset) != 32 ||
		unsafe.Offsetof(header.DirectoryCount) != 40 ||
		unsafe.Offsetof(header.CounterRecordBytes) != 44 ||
		unsafe.Offsetof(header.Flags) != 46 ||
		unsafe.Offsetof(header.CounterRecordCount) != 48 ||
		unsafe.Offsetof(header.FullProviderDigest) != 56 ||
		unsafe.Offsetof(header.Reserved) != 88 {
		t.Fatalf("telemetry v4 header Go layout changed")
	}
	directory := MemoryTelemetryV4DirectoryEntry{}
	if unsafe.Sizeof(directory) != MemoryRuntimeTelemetryDirectoryEntryBytesV4 ||
		unsafe.Offsetof(directory.ScopeKind) != 0 ||
		unsafe.Offsetof(directory.Flags) != 2 ||
		unsafe.Offsetof(directory.Reserved0) != 4 ||
		unsafe.Offsetof(directory.ScopeID) != 8 ||
		unsafe.Offsetof(directory.ParentScopeID) != 16 ||
		unsafe.Offsetof(directory.RecordsOffset) != 24 ||
		unsafe.Offsetof(directory.RecordCount) != 32 ||
		unsafe.Offsetof(directory.RecordBytes) != 36 ||
		unsafe.Offsetof(directory.BudgetMode) != 38 ||
		unsafe.Offsetof(directory.Reserved1) != 39 ||
		unsafe.Offsetof(directory.BudgetBytes) != 40 {
		t.Fatalf("telemetry v4 directory Go layout changed")
	}
	if MemoryTelemetryV4BudgetNA != 0 || MemoryTelemetryV4BudgetFinite != 1 ||
		MemoryTelemetryV4BudgetUnlimited != 2 ||
		MemoryTelemetryV4SharedCounterCount != 30 ||
		MemoryTelemetryV4ProcessCounterCount != 36 ||
		MemoryTelemetryV4ScopeCounterCount(MemoryTelemetryV4ScopeProcess) != 36 ||
		MemoryTelemetryV4ScopeCounterCount(MemoryTelemetryV4ScopeDomain) != 30 {
		t.Fatalf("telemetry v4 budget or counter set constants changed")
	}
	record := MemoryTelemetryV4CounterRecord{}
	if unsafe.Sizeof(record) != MemoryRuntimeTelemetryCounterRecordBytesV4 ||
		unsafe.Offsetof(record.CounterID) != 0 ||
		unsafe.Offsetof(record.Flags) != 4 ||
		unsafe.Offsetof(record.Value) != 8 {
		t.Fatalf("telemetry v4 counter record Go layout changed")
	}

	scopes := []MemoryTelemetryV4ScopeKind{
		MemoryTelemetryV4ScopeInvalid,
		MemoryTelemetryV4ScopeProcess,
		MemoryTelemetryV4ScopeShard,
		MemoryTelemetryV4ScopeDomain,
		MemoryTelemetryV4ScopeClass,
	}
	for value, scope := range scopes {
		if scope != MemoryTelemetryV4ScopeKind(value) {
			t.Fatalf("scope[%d] = %d", value, scope)
		}
	}
	wantCounters := []MemoryTelemetryV4CounterID{
		MemoryTelemetryV4CounterRequestedBytes,
		MemoryTelemetryV4CounterUsableBytes,
		MemoryTelemetryV4CounterLiveBytes,
		MemoryTelemetryV4CounterPeakLiveBytes,
		MemoryTelemetryV4CounterLiveAllocations,
		MemoryTelemetryV4CounterAllocSuccess,
		MemoryTelemetryV4CounterFreeComplete,
		MemoryTelemetryV4CounterLocalFree,
		MemoryTelemetryV4CounterRemoteEnqueue,
		MemoryTelemetryV4CounterRemoteDrain,
		MemoryTelemetryV4CounterRemotePending,
		MemoryTelemetryV4CounterReuse,
		MemoryTelemetryV4CounterReservedBytes,
		MemoryTelemetryV4CounterCommittedBytes,
		MemoryTelemetryV4CounterDecommittedBytes,
		MemoryTelemetryV4CounterReleasedBytes,
		MemoryTelemetryV4CounterCommittedEmptyBytes,
		MemoryTelemetryV4CounterDecommittedCacheBytes,
		MemoryTelemetryV4CounterDropBegin,
		MemoryTelemetryV4CounterDropComplete,
		MemoryTelemetryV4CounterDropFatal,
		MemoryTelemetryV4CounterQueueDepth,
		MemoryTelemetryV4CounterWorkerCount,
		MemoryTelemetryV4CounterAllocatorMode,
		MemoryTelemetryV4CounterActorMovedBytes,
		MemoryTelemetryV4CounterActorCopiedBytes,
		MemoryTelemetryV4CounterActorLogicalPayloadBytes,
		MemoryTelemetryV4CounterTaskMovedBytes,
		MemoryTelemetryV4CounterTaskCopiedBytes,
		MemoryTelemetryV4CounterTaskLogicalPayloadBytes,
		MemoryTelemetryV4CounterDebugIslandReservedVirtualBytes,
		MemoryTelemetryV4CounterDebugIslandReservedMappingCount,
		MemoryTelemetryV4CounterDebugIslandRetainedVirtualBytes,
		MemoryTelemetryV4CounterDebugIslandRetainedMappingCount,
		MemoryTelemetryV4CounterDebugIslandVirtualCap,
		MemoryTelemetryV4CounterDebugIslandMappingCap,
	}
	if got := MemoryTelemetryV4CounterIDs(); !reflect.DeepEqual(got, wantCounters) {
		t.Fatalf("counter IDs = %#v, want %#v", got, wantCounters)
	}
	for index, counter := range wantCounters {
		if counter != MemoryTelemetryV4CounterID(index+1) {
			t.Fatalf("counter[%d] = %d", index, counter)
		}
	}
}

func TestMemoryTelemetryV4SnapshotIsLittleEndianAndDecodable(t *testing.T) {
	snapshot := memoryTelemetryV4SnapshotForTest(t)
	if err := ValidateMemoryTelemetryV4Snapshot(snapshot); err != nil {
		t.Fatalf("ValidateMemoryTelemetryV4Snapshot: %v", err)
	}
	header, err := DecodeMemoryTelemetryV4Header(snapshot)
	if err != nil {
		t.Fatalf("DecodeMemoryTelemetryV4Header: %v", err)
	}
	if header.TotalBytes != uint64(len(snapshot)) || header.DirectoryCount != 1 ||
		header.CounterRecordCount != MemoryTelemetryV4ProcessCounterCount ||
		header.SnapshotSequence != 7 {
		t.Fatalf("decoded telemetry header = %+v", header)
	}
	directory, err := DecodeMemoryTelemetryV4DirectoryEntry(
		snapshot[MemoryRuntimeTelemetryHeaderBytesV4:],
	)
	if err != nil || directory.ScopeKind != MemoryTelemetryV4ScopeProcess ||
		directory.ScopeID != MemoryProcessRootDomainHandleV2 ||
		directory.RecordCount != MemoryTelemetryV4ProcessCounterCount ||
		directory.BudgetMode != MemoryTelemetryV4BudgetUnlimited ||
		directory.BudgetBytes != 0 {
		t.Fatalf("decoded telemetry directory = %+v,%v", directory, err)
	}
	recordOffset := int(directory.RecordsOffset) +
		int(MemoryTelemetryV4CounterAllocSuccess-1)*
			MemoryRuntimeTelemetryCounterRecordBytesV4
	record, err := DecodeMemoryTelemetryV4CounterRecord(snapshot[recordOffset:])
	if err != nil || record.CounterID != MemoryTelemetryV4CounterAllocSuccess ||
		record.Value != 11 {
		t.Fatalf("decoded telemetry counter = %+v,%v", record, err)
	}
}

func TestMemoryTelemetryV4SnapshotRejectsMalformedWire(t *testing.T) {
	tests := []struct {
		name   string
		mutate func([]byte)
	}{
		{
			name: "big endian marker",
			mutate: func(snapshot []byte) {
				snapshot[MemoryTelemetryV4HeaderEndianOffset] = 2
			},
		},
		{
			name: "wrong total bytes",
			mutate: func(snapshot []byte) {
				binary.LittleEndian.PutUint64(
					snapshot[MemoryTelemetryV4HeaderTotalBytesOffset:], 1,
				)
			},
		},
		{
			name: "wrong provider digest",
			mutate: func(snapshot []byte) {
				snapshot[MemoryTelemetryV4HeaderProviderDigestOffset] ^= 0xff
			},
		},
		{
			name: "nonzero header flags",
			mutate: func(snapshot []byte) {
				binary.LittleEndian.PutUint16(
					snapshot[MemoryTelemetryV4HeaderFlagsOffset:], 1,
				)
			},
		},
		{
			name: "nonzero header reserved",
			mutate: func(snapshot []byte) {
				binary.LittleEndian.PutUint64(
					snapshot[MemoryTelemetryV4HeaderReservedOffset:], 1,
				)
			},
		},
		{
			name: "unknown scope",
			mutate: func(snapshot []byte) {
				offset := MemoryRuntimeTelemetryHeaderBytesV4 +
					MemoryTelemetryV4DirectoryScopeKindOffset
				binary.LittleEndian.PutUint16(snapshot[offset:], 5)
			},
		},
		{
			name: "nonzero directory flags",
			mutate: func(snapshot []byte) {
				offset := MemoryRuntimeTelemetryHeaderBytesV4 +
					MemoryTelemetryV4DirectoryFlagsOffset
				binary.LittleEndian.PutUint16(snapshot[offset:], 1)
			},
		},
		{
			name: "nonzero directory reserved zero",
			mutate: func(snapshot []byte) {
				offset := MemoryRuntimeTelemetryHeaderBytesV4 +
					MemoryTelemetryV4DirectoryReserved0Offset
				binary.LittleEndian.PutUint32(snapshot[offset:], 1)
			},
		},
		{
			name: "nonzero directory reserved one",
			mutate: func(snapshot []byte) {
				snapshot[MemoryRuntimeTelemetryHeaderBytesV4+
					MemoryTelemetryV4DirectoryReserved1Offset] = 1
			},
		},
		{
			name: "process budget mode not unlimited",
			mutate: func(snapshot []byte) {
				snapshot[MemoryRuntimeTelemetryHeaderBytesV4+
					MemoryTelemetryV4DirectoryBudgetModeOffset] =
					byte(MemoryTelemetryV4BudgetFinite)
			},
		},
		{
			name: "process budget bytes nonzero",
			mutate: func(snapshot []byte) {
				offset := MemoryRuntimeTelemetryHeaderBytesV4 +
					MemoryTelemetryV4DirectoryBudgetBytesOffset
				binary.LittleEndian.PutUint64(snapshot[offset:], 1)
			},
		},
		{
			name: "process counter set truncated to the shared set",
			mutate: func(snapshot []byte) {
				offset := MemoryRuntimeTelemetryHeaderBytesV4 +
					MemoryTelemetryV4DirectoryRecordCountOffset
				binary.LittleEndian.PutUint32(
					snapshot[offset:], MemoryTelemetryV4SharedCounterCount,
				)
			},
		},
		{
			name: "duplicate counter id",
			mutate: func(snapshot []byte) {
				offset := MemoryRuntimeTelemetryHeaderBytesV4 +
					MemoryRuntimeTelemetryDirectoryEntryBytesV4 +
					MemoryRuntimeTelemetryCounterRecordBytesV4
				binary.LittleEndian.PutUint32(snapshot[offset:], 1)
			},
		},
		{
			name: "nonzero counter flags",
			mutate: func(snapshot []byte) {
				offset := MemoryRuntimeTelemetryHeaderBytesV4 +
					MemoryRuntimeTelemetryDirectoryEntryBytesV4 +
					MemoryTelemetryV4CounterFlagsOffset
				binary.LittleEndian.PutUint32(snapshot[offset:], 1)
			},
		},
		{
			name: "process-only counter in first record",
			mutate: func(snapshot []byte) {
				offset := MemoryRuntimeTelemetryHeaderBytesV4 +
					MemoryRuntimeTelemetryDirectoryEntryBytesV4
				binary.LittleEndian.PutUint32(snapshot[offset:], 31)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			snapshot := memoryTelemetryV4SnapshotForTest(t)
			test.mutate(snapshot)
			if err := ValidateMemoryTelemetryV4Snapshot(snapshot); err == nil {
				t.Fatal("malformed telemetry snapshot accepted")
			}
		})
	}
}

func TestMemoryTelemetryV4SnapshotAcceptsAllScopeKinds(t *testing.T) {
	domain, err := PackMemoryDomainHandleV2(2, 3)
	if err != nil {
		t.Fatalf("PackMemoryDomainHandleV2: %v", err)
	}
	snapshot := memoryTelemetryV4SnapshotForEntries(t, []memoryTelemetryV4EntryForTest{
		{
			scope: MemoryTelemetryV4ScopeProcess,
			id:    MemoryProcessRootDomainHandleV2,
			counter: MemoryTelemetryV4CounterRecord{
				CounterID: MemoryTelemetryV4CounterAllocSuccess,
				Value:     11,
			},
		},
		{
			scope:  MemoryTelemetryV4ScopeShard,
			id:     11,
			parent: MemoryProcessRootDomainHandleV2,
			counter: MemoryTelemetryV4CounterRecord{
				CounterID: MemoryTelemetryV4CounterWorkerCount,
				Value:     4,
			},
		},
		{
			scope:  MemoryTelemetryV4ScopeDomain,
			id:     domain,
			parent: MemoryProcessRootDomainHandleV2,
			budget: MemoryDomainBudgetRequestV2,
			counter: MemoryTelemetryV4CounterRecord{
				CounterID: MemoryTelemetryV4CounterLiveBytes,
				Value:     64,
			},
		},
		{
			scope:  MemoryTelemetryV4ScopeClass,
			id:     0,
			parent: MemoryProcessRootDomainHandleV2,
			counter: MemoryTelemetryV4CounterRecord{
				CounterID: MemoryTelemetryV4CounterUsableBytes,
				Value:     16,
			},
		},
		{
			scope:  MemoryTelemetryV4ScopeClass,
			id:     MemoryTelemetryV4DirectClassID,
			parent: MemoryProcessRootDomainHandleV2,
			counter: MemoryTelemetryV4CounterRecord{
				CounterID: MemoryTelemetryV4CounterUsableBytes,
				Value:     32769,
			},
		},
	})
	if err := ValidateMemoryTelemetryV4Snapshot(snapshot); err != nil {
		t.Fatalf("all-scope telemetry snapshot: %v", err)
	}
}

func TestMemoryTelemetryV4SnapshotBindsBudgetIdentityToScopeKind(t *testing.T) {
	domain, err := PackMemoryDomainHandleV2(2, 3)
	if err != nil {
		t.Fatalf("PackMemoryDomainHandleV2: %v", err)
	}
	entries := []memoryTelemetryV4EntryForTest{
		{
			scope: MemoryTelemetryV4ScopeProcess,
			id:    MemoryProcessRootDomainHandleV2,
			counter: MemoryTelemetryV4CounterRecord{
				CounterID: MemoryTelemetryV4CounterLiveBytes,
			},
		},
		telemetryShardEntryForTest(1),
		{
			scope:  MemoryTelemetryV4ScopeDomain,
			id:     domain,
			parent: MemoryProcessRootDomainHandleV2,
			counter: MemoryTelemetryV4CounterRecord{
				CounterID: MemoryTelemetryV4CounterLiveBytes,
			},
		},
	}
	// A zero domain budget is a legal FINITE budget.
	if err := ValidateMemoryTelemetryV4Snapshot(
		memoryTelemetryV4SnapshotForEntries(t, entries),
	); err != nil {
		t.Fatalf("zero finite domain budget rejected: %v", err)
	}
	directoryAt := func(index int, field int) int {
		return MemoryRuntimeTelemetryHeaderBytesV4 +
			index*MemoryRuntimeTelemetryDirectoryEntryBytesV4 + field
	}
	tests := []struct {
		name   string
		mutate func([]byte)
	}{
		{
			name: "shard budget bytes nonzero",
			mutate: func(snapshot []byte) {
				binary.LittleEndian.PutUint64(
					snapshot[directoryAt(1, MemoryTelemetryV4DirectoryBudgetBytesOffset):],
					4096,
				)
			},
		},
		{
			name: "shard budget mode finite",
			mutate: func(snapshot []byte) {
				snapshot[directoryAt(1, MemoryTelemetryV4DirectoryBudgetModeOffset)] =
					byte(MemoryTelemetryV4BudgetFinite)
			},
		},
		{
			name: "domain budget mode unlimited",
			mutate: func(snapshot []byte) {
				snapshot[directoryAt(2, MemoryTelemetryV4DirectoryBudgetModeOffset)] =
					byte(MemoryTelemetryV4BudgetUnlimited)
			},
		},
		{
			name: "domain budget mode NA",
			mutate: func(snapshot []byte) {
				snapshot[directoryAt(2, MemoryTelemetryV4DirectoryBudgetModeOffset)] =
					byte(MemoryTelemetryV4BudgetNA)
			},
		},
		{
			name: "shard carries the process-only counters",
			mutate: func(snapshot []byte) {
				binary.LittleEndian.PutUint32(
					snapshot[directoryAt(1, MemoryTelemetryV4DirectoryRecordCountOffset):],
					MemoryTelemetryV4ProcessCounterCount,
				)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			snapshot := memoryTelemetryV4SnapshotForEntries(t, entries)
			test.mutate(snapshot)
			if err := ValidateMemoryTelemetryV4Snapshot(snapshot); err == nil {
				t.Fatal("budget identity violation accepted")
			}
		})
	}
}

func TestMemoryTelemetryV4SnapshotRejectsNonCanonicalScopeIdentity(
	t *testing.T,
) {
	domain, err := PackMemoryDomainHandleV2(2, 3)
	if err != nil {
		t.Fatalf("PackMemoryDomainHandleV2: %v", err)
	}
	cyclePeer, err := PackMemoryDomainHandleV2(3, 4)
	if err != nil {
		t.Fatalf("PackMemoryDomainHandleV2 cycle peer: %v", err)
	}
	process := memoryTelemetryV4EntryForTest{
		scope: MemoryTelemetryV4ScopeProcess,
		id:    MemoryProcessRootDomainHandleV2,
		counter: MemoryTelemetryV4CounterRecord{
			CounterID: MemoryTelemetryV4CounterAllocSuccess,
		},
	}
	tests := []struct {
		name    string
		entries []memoryTelemetryV4EntryForTest
	}{
		{
			name: "duplicate shard",
			entries: []memoryTelemetryV4EntryForTest{
				process,
				telemetryShardEntryForTest(11),
				telemetryShardEntryForTest(11),
			},
		},
		{
			name: "non-monotonic shard",
			entries: []memoryTelemetryV4EntryForTest{
				process,
				telemetryShardEntryForTest(12),
				telemetryShardEntryForTest(11),
			},
		},
		{
			name: "zero shard id",
			entries: []memoryTelemetryV4EntryForTest{
				process,
				telemetryShardEntryForTest(0),
			},
		},
		{
			name: "shard parent is not process",
			entries: []memoryTelemetryV4EntryForTest{
				process,
				{
					scope: MemoryTelemetryV4ScopeShard,
					id:    11,
					counter: MemoryTelemetryV4CounterRecord{
						CounterID: MemoryTelemetryV4CounterWorkerCount,
					},
				},
			},
		},
		{
			name: "zero domain id",
			entries: []memoryTelemetryV4EntryForTest{
				process,
				{
					scope:  MemoryTelemetryV4ScopeDomain,
					parent: MemoryProcessRootDomainHandleV2,
					counter: MemoryTelemetryV4CounterRecord{
						CounterID: MemoryTelemetryV4CounterLiveBytes,
					},
				},
			},
		},
		{
			name: "domain parent is zero",
			entries: []memoryTelemetryV4EntryForTest{
				process,
				{
					scope: MemoryTelemetryV4ScopeDomain,
					id:    domain,
					counter: MemoryTelemetryV4CounterRecord{
						CounterID: MemoryTelemetryV4CounterLiveBytes,
					},
				},
			},
		},
		{
			name: "domain duplicates process root",
			entries: []memoryTelemetryV4EntryForTest{
				process,
				{
					scope:  MemoryTelemetryV4ScopeDomain,
					id:     MemoryProcessRootDomainHandleV2,
					parent: MemoryProcessRootDomainHandleV2,
					counter: MemoryTelemetryV4CounterRecord{
						CounterID: MemoryTelemetryV4CounterLiveBytes,
					},
				},
			},
		},
		{
			name: "domain parent is absent",
			entries: []memoryTelemetryV4EntryForTest{
				process,
				{
					scope:  MemoryTelemetryV4ScopeDomain,
					id:     domain,
					parent: 0x0000000100000002,
					counter: MemoryTelemetryV4CounterRecord{
						CounterID: MemoryTelemetryV4CounterLiveBytes,
					},
				},
			},
		},
		{
			name: "domain is its own parent",
			entries: []memoryTelemetryV4EntryForTest{
				process,
				{
					scope:  MemoryTelemetryV4ScopeDomain,
					id:     domain,
					parent: domain,
					counter: MemoryTelemetryV4CounterRecord{
						CounterID: MemoryTelemetryV4CounterLiveBytes,
					},
				},
			},
		},
		{
			name: "domain parent cycle",
			entries: []memoryTelemetryV4EntryForTest{
				process,
				{
					scope:  MemoryTelemetryV4ScopeDomain,
					id:     domain,
					parent: cyclePeer,
					counter: MemoryTelemetryV4CounterRecord{
						CounterID: MemoryTelemetryV4CounterLiveBytes,
					},
				},
				{
					scope:  MemoryTelemetryV4ScopeDomain,
					id:     cyclePeer,
					parent: domain,
					counter: MemoryTelemetryV4CounterRecord{
						CounterID: MemoryTelemetryV4CounterLiveBytes,
					},
				},
			},
		},
		{
			name: "class index out of range",
			entries: []memoryTelemetryV4EntryForTest{
				process,
				{
					scope:  MemoryTelemetryV4ScopeClass,
					id:     46,
					parent: MemoryProcessRootDomainHandleV2,
					counter: MemoryTelemetryV4CounterRecord{
						CounterID: MemoryTelemetryV4CounterUsableBytes,
					},
				},
			},
		},
		{
			name: "class parent is not process",
			entries: []memoryTelemetryV4EntryForTest{
				process,
				{
					scope:  MemoryTelemetryV4ScopeClass,
					parent: 11,
					counter: MemoryTelemetryV4CounterRecord{
						CounterID: MemoryTelemetryV4CounterUsableBytes,
					},
				},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			snapshot := memoryTelemetryV4SnapshotForEntries(t, test.entries)
			if err := ValidateMemoryTelemetryV4Snapshot(snapshot); err == nil {
				t.Fatal("non-canonical scope identity accepted")
			}
		})
	}
}

func TestMemoryTelemetryV4SnapshotAcceptsPresentDomainParent(t *testing.T) {
	parent, err := PackMemoryDomainHandleV2(1, 2)
	if err != nil {
		t.Fatalf("parent domain handle: %v", err)
	}
	child, err := PackMemoryDomainHandleV2(2, 3)
	if err != nil {
		t.Fatalf("child domain handle: %v", err)
	}
	entries := []memoryTelemetryV4EntryForTest{
		{
			scope: MemoryTelemetryV4ScopeProcess,
			id:    MemoryProcessRootDomainHandleV2,
			counter: MemoryTelemetryV4CounterRecord{
				CounterID: MemoryTelemetryV4CounterLiveBytes,
			},
		},
		{
			scope:  MemoryTelemetryV4ScopeDomain,
			id:     parent,
			parent: MemoryProcessRootDomainHandleV2,
			counter: MemoryTelemetryV4CounterRecord{
				CounterID: MemoryTelemetryV4CounterLiveBytes,
			},
		},
		{
			scope:  MemoryTelemetryV4ScopeDomain,
			id:     child,
			parent: parent,
			counter: MemoryTelemetryV4CounterRecord{
				CounterID: MemoryTelemetryV4CounterLiveBytes,
			},
		},
	}
	snapshot := memoryTelemetryV4SnapshotForEntries(t, entries)
	if err := ValidateMemoryTelemetryV4Snapshot(snapshot); err != nil {
		t.Fatalf("present domain parent rejected: %v", err)
	}
}

func telemetryShardEntryForTest(id uint64) memoryTelemetryV4EntryForTest {
	return memoryTelemetryV4EntryForTest{
		scope:  MemoryTelemetryV4ScopeShard,
		id:     id,
		parent: MemoryProcessRootDomainHandleV2,
		counter: MemoryTelemetryV4CounterRecord{
			CounterID: MemoryTelemetryV4CounterWorkerCount,
		},
	}
}

// memoryTelemetryV4EntryForTest describes one directory row: the builder
// emits the exact counter set for the scope kind and stores counter.Value
// into the record named by counter.CounterID; budget is the FINITE domain
// budget and is ignored for every other scope kind.
type memoryTelemetryV4EntryForTest struct {
	scope   MemoryTelemetryV4ScopeKind
	id      uint64
	parent  uint64
	budget  uint64
	counter MemoryTelemetryV4CounterRecord
}

func memoryTelemetryV4SnapshotForTest(t *testing.T) []byte {
	t.Helper()
	return memoryTelemetryV4SnapshotForEntries(t, []memoryTelemetryV4EntryForTest{{
		scope: MemoryTelemetryV4ScopeProcess,
		id:    MemoryProcessRootDomainHandleV2,
		counter: MemoryTelemetryV4CounterRecord{
			CounterID: MemoryTelemetryV4CounterAllocSuccess,
			Value:     11,
		},
	}})
}

func memoryTelemetryV4SnapshotForEntries(
	t *testing.T,
	entries []memoryTelemetryV4EntryForTest,
) []byte {
	t.Helper()
	directoryCount := len(entries)
	recordCount := 0
	for _, entry := range entries {
		recordCount += int(MemoryTelemetryV4ScopeCounterCount(entry.scope))
	}
	recordsOffset := MemoryRuntimeTelemetryHeaderBytesV4 +
		directoryCount*MemoryRuntimeTelemetryDirectoryEntryBytesV4
	totalBytes := recordsOffset + recordCount*MemoryRuntimeTelemetryCounterRecordBytesV4
	snapshot := make([]byte, totalBytes)
	copy(snapshot[MemoryTelemetryV4HeaderMagicOffset:], MemoryRuntimeTelemetryMagicV4)
	binary.LittleEndian.PutUint16(
		snapshot[MemoryTelemetryV4HeaderVersionOffset:],
		MemoryRuntimeTelemetryVersionV4,
	)
	binary.LittleEndian.PutUint16(
		snapshot[MemoryTelemetryV4HeaderBytesOffset:],
		MemoryRuntimeTelemetryHeaderBytesV4,
	)
	snapshot[MemoryTelemetryV4HeaderEndianOffset] = MemoryRuntimeTelemetryEndianLittleV4
	snapshot[MemoryTelemetryV4HeaderPointerBytesOffset] = 8
	binary.LittleEndian.PutUint16(
		snapshot[MemoryTelemetryV4HeaderDirectoryEntryBytesOffset:],
		MemoryRuntimeTelemetryDirectoryEntryBytesV4,
	)
	binary.LittleEndian.PutUint64(
		snapshot[MemoryTelemetryV4HeaderTotalBytesOffset:], uint64(totalBytes),
	)
	binary.LittleEndian.PutUint64(
		snapshot[MemoryTelemetryV4HeaderSnapshotSequenceOffset:], 7,
	)
	binary.LittleEndian.PutUint64(
		snapshot[MemoryTelemetryV4HeaderDirectoryOffset:],
		MemoryRuntimeTelemetryHeaderBytesV4,
	)
	binary.LittleEndian.PutUint32(
		snapshot[MemoryTelemetryV4HeaderDirectoryCountOffset:], uint32(directoryCount),
	)
	binary.LittleEndian.PutUint16(
		snapshot[MemoryTelemetryV4HeaderCounterRecordBytesOffset:],
		MemoryRuntimeTelemetryCounterRecordBytesV4,
	)
	binary.LittleEndian.PutUint64(
		snapshot[MemoryTelemetryV4HeaderCounterRecordCountOffset:], uint64(recordCount),
	)
	digest := MemoryRuntimeV2FullProviderDigest()
	copy(snapshot[MemoryTelemetryV4HeaderProviderDigestOffset:], digest[:])

	recordOffset := recordsOffset
	for index, entry := range entries {
		directoryOffset := MemoryRuntimeTelemetryHeaderBytesV4 +
			index*MemoryRuntimeTelemetryDirectoryEntryBytesV4
		count := MemoryTelemetryV4ScopeCounterCount(entry.scope)
		binary.LittleEndian.PutUint16(
			snapshot[directoryOffset+MemoryTelemetryV4DirectoryScopeKindOffset:],
			uint16(entry.scope),
		)
		binary.LittleEndian.PutUint64(
			snapshot[directoryOffset+MemoryTelemetryV4DirectoryScopeIDOffset:],
			entry.id,
		)
		binary.LittleEndian.PutUint64(
			snapshot[directoryOffset+MemoryTelemetryV4DirectoryParentScopeIDOffset:],
			entry.parent,
		)
		binary.LittleEndian.PutUint64(
			snapshot[directoryOffset+MemoryTelemetryV4DirectoryRecordsOffsetOffset:],
			uint64(recordOffset),
		)
		binary.LittleEndian.PutUint32(
			snapshot[directoryOffset+MemoryTelemetryV4DirectoryRecordCountOffset:],
			count,
		)
		binary.LittleEndian.PutUint16(
			snapshot[directoryOffset+MemoryTelemetryV4DirectoryRecordBytesOffset:],
			MemoryRuntimeTelemetryCounterRecordBytesV4,
		)
		switch entry.scope {
		case MemoryTelemetryV4ScopeProcess:
			snapshot[directoryOffset+MemoryTelemetryV4DirectoryBudgetModeOffset] =
				byte(MemoryTelemetryV4BudgetUnlimited)
		case MemoryTelemetryV4ScopeDomain:
			snapshot[directoryOffset+MemoryTelemetryV4DirectoryBudgetModeOffset] =
				byte(MemoryTelemetryV4BudgetFinite)
			binary.LittleEndian.PutUint64(
				snapshot[directoryOffset+MemoryTelemetryV4DirectoryBudgetBytesOffset:],
				entry.budget,
			)
		}
		for counter := uint32(1); counter <= count; counter++ {
			binary.LittleEndian.PutUint32(
				snapshot[recordOffset+MemoryTelemetryV4CounterIDOffset:], counter,
			)
			if MemoryTelemetryV4CounterID(counter) == entry.counter.CounterID {
				binary.LittleEndian.PutUint32(
					snapshot[recordOffset+MemoryTelemetryV4CounterFlagsOffset:],
					entry.counter.Flags,
				)
				binary.LittleEndian.PutUint64(
					snapshot[recordOffset+MemoryTelemetryV4CounterValueOffset:],
					entry.counter.Value,
				)
			}
			recordOffset += MemoryRuntimeTelemetryCounterRecordBytesV4
		}
	}
	return snapshot
}
