package runtimeabi

import (
	"encoding/binary"
	"encoding/hex"
	"reflect"
	"testing"
	"unsafe"
)

func TestMemoryTelemetryV3SchemaDigestBindsFullWire(t *testing.T) {
	if MemoryRuntimeTelemetryWireSchemaV3 != "tetra.runtime.memory.v3.wire.v1" {
		t.Fatalf("telemetry wire schema = %q", MemoryRuntimeTelemetryWireSchemaV3)
	}
	const wantDigest = "7062af894dc7433d462853c862431af6655e3d7482e21a3182fa7bead24674cb"
	if got := MemoryRuntimeTelemetryWireDigestV3(); hex.EncodeToString(got[:]) != wantDigest {
		t.Fatalf("telemetry wire digest = %x, want %s", got, wantDigest)
	}
	wantSpecs := []MemoryTelemetryV3CounterSpec{
		{MemoryTelemetryV3CounterRequestedBytes, "requested_bytes"},
		{MemoryTelemetryV3CounterUsableBytes, "usable_bytes"},
		{MemoryTelemetryV3CounterLiveBytes, "live_bytes"},
		{MemoryTelemetryV3CounterPeakLiveBytes, "peak_live_bytes"},
		{MemoryTelemetryV3CounterLiveAllocations, "live_allocations"},
		{MemoryTelemetryV3CounterAllocSuccess, "alloc_success"},
		{MemoryTelemetryV3CounterFreeComplete, "free_complete"},
		{MemoryTelemetryV3CounterLocalFree, "local_free"},
		{MemoryTelemetryV3CounterRemoteEnqueue, "remote_enqueue"},
		{MemoryTelemetryV3CounterRemoteDrain, "remote_drain"},
		{MemoryTelemetryV3CounterRemotePending, "remote_pending"},
		{MemoryTelemetryV3CounterReuse, "reuse"},
		{MemoryTelemetryV3CounterReservedBytes, "reserved_bytes"},
		{MemoryTelemetryV3CounterCommittedBytes, "committed_bytes"},
		{MemoryTelemetryV3CounterDecommittedBytes, "decommitted_bytes"},
		{MemoryTelemetryV3CounterReleasedBytes, "released_bytes"},
		{MemoryTelemetryV3CounterCommittedEmptyBytes, "committed_empty_bytes"},
		{MemoryTelemetryV3CounterDecommittedCacheBytes, "decommitted_cache_bytes"},
		{MemoryTelemetryV3CounterDropBegin, "drop_begin"},
		{MemoryTelemetryV3CounterDropComplete, "drop_complete"},
		{MemoryTelemetryV3CounterDropFatal, "drop_fatal"},
		{MemoryTelemetryV3CounterQueueDepth, "queue_depth"},
		{MemoryTelemetryV3CounterWorkerCount, "worker_count"},
		{MemoryTelemetryV3CounterAllocatorMode, "allocator_mode"},
		{MemoryTelemetryV3CounterActorMovedBytes, "actor_moved_bytes"},
		{MemoryTelemetryV3CounterActorCopiedBytes, "actor_copied_bytes"},
		{MemoryTelemetryV3CounterActorLogicalPayloadBytes,
			"actor_logical_payload_bytes"},
		{MemoryTelemetryV3CounterTaskMovedBytes, "task_moved_bytes"},
		{MemoryTelemetryV3CounterTaskCopiedBytes, "task_copied_bytes"},
		{MemoryTelemetryV3CounterTaskLogicalPayloadBytes,
			"task_logical_payload_bytes"},
	}
	if got := MemoryTelemetryV3CounterSpecs(); !reflect.DeepEqual(got, wantSpecs) {
		t.Fatalf("telemetry counter specs = %#v, want %#v", got, wantSpecs)
	}
}

func TestMemoryTelemetryV3WireLayoutAndEnumsAreStable(t *testing.T) {
	if MemoryRuntimeTelemetryMagicV3 != "TETMEM3\x00" ||
		MemoryRuntimeTelemetryVersionV3 != 3 ||
		MemoryRuntimeTelemetryEndianLittleV3 != 1 ||
		MemoryRuntimeTelemetryHeaderBytesV3 != 96 ||
		MemoryRuntimeTelemetryDirectoryEntryBytesV3 != 40 ||
		MemoryRuntimeTelemetryCounterRecordBytesV3 != 16 {
		t.Fatalf("telemetry v3 wire constants changed")
	}
	if MemoryTelemetryV3DirectClassID != 45 ||
		MemoryTelemetryV3ClassScopeCount != 46 {
		t.Fatalf("telemetry v3 class scope constants changed")
	}
	header := MemoryTelemetryV3Header{}
	if unsafe.Sizeof(header) != MemoryRuntimeTelemetryHeaderBytesV3 ||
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
		t.Fatalf("telemetry v3 header Go layout changed")
	}
	directory := MemoryTelemetryV3DirectoryEntry{}
	if unsafe.Sizeof(directory) != MemoryRuntimeTelemetryDirectoryEntryBytesV3 ||
		unsafe.Offsetof(directory.ScopeKind) != 0 ||
		unsafe.Offsetof(directory.Flags) != 2 ||
		unsafe.Offsetof(directory.Reserved0) != 4 ||
		unsafe.Offsetof(directory.ScopeID) != 8 ||
		unsafe.Offsetof(directory.ParentScopeID) != 16 ||
		unsafe.Offsetof(directory.RecordsOffset) != 24 ||
		unsafe.Offsetof(directory.RecordCount) != 32 ||
		unsafe.Offsetof(directory.RecordBytes) != 36 ||
		unsafe.Offsetof(directory.Reserved1) != 38 {
		t.Fatalf("telemetry v3 directory Go layout changed")
	}
	record := MemoryTelemetryV3CounterRecord{}
	if unsafe.Sizeof(record) != MemoryRuntimeTelemetryCounterRecordBytesV3 ||
		unsafe.Offsetof(record.CounterID) != 0 ||
		unsafe.Offsetof(record.Flags) != 4 ||
		unsafe.Offsetof(record.Value) != 8 {
		t.Fatalf("telemetry v3 counter record Go layout changed")
	}

	scopes := []MemoryTelemetryV3ScopeKind{
		MemoryTelemetryV3ScopeInvalid,
		MemoryTelemetryV3ScopeProcess,
		MemoryTelemetryV3ScopeShard,
		MemoryTelemetryV3ScopeDomain,
		MemoryTelemetryV3ScopeClass,
	}
	for value, scope := range scopes {
		if scope != MemoryTelemetryV3ScopeKind(value) {
			t.Fatalf("scope[%d] = %d", value, scope)
		}
	}
	wantCounters := []MemoryTelemetryV3CounterID{
		MemoryTelemetryV3CounterRequestedBytes,
		MemoryTelemetryV3CounterUsableBytes,
		MemoryTelemetryV3CounterLiveBytes,
		MemoryTelemetryV3CounterPeakLiveBytes,
		MemoryTelemetryV3CounterLiveAllocations,
		MemoryTelemetryV3CounterAllocSuccess,
		MemoryTelemetryV3CounterFreeComplete,
		MemoryTelemetryV3CounterLocalFree,
		MemoryTelemetryV3CounterRemoteEnqueue,
		MemoryTelemetryV3CounterRemoteDrain,
		MemoryTelemetryV3CounterRemotePending,
		MemoryTelemetryV3CounterReuse,
		MemoryTelemetryV3CounterReservedBytes,
		MemoryTelemetryV3CounterCommittedBytes,
		MemoryTelemetryV3CounterDecommittedBytes,
		MemoryTelemetryV3CounterReleasedBytes,
		MemoryTelemetryV3CounterCommittedEmptyBytes,
		MemoryTelemetryV3CounterDecommittedCacheBytes,
		MemoryTelemetryV3CounterDropBegin,
		MemoryTelemetryV3CounterDropComplete,
		MemoryTelemetryV3CounterDropFatal,
		MemoryTelemetryV3CounterQueueDepth,
		MemoryTelemetryV3CounterWorkerCount,
		MemoryTelemetryV3CounterAllocatorMode,
		MemoryTelemetryV3CounterActorMovedBytes,
		MemoryTelemetryV3CounterActorCopiedBytes,
		MemoryTelemetryV3CounterActorLogicalPayloadBytes,
		MemoryTelemetryV3CounterTaskMovedBytes,
		MemoryTelemetryV3CounterTaskCopiedBytes,
		MemoryTelemetryV3CounterTaskLogicalPayloadBytes,
	}
	if got := MemoryTelemetryV3CounterIDs(); !reflect.DeepEqual(got, wantCounters) {
		t.Fatalf("counter IDs = %#v, want %#v", got, wantCounters)
	}
	for index, counter := range wantCounters {
		if counter != MemoryTelemetryV3CounterID(index+1) {
			t.Fatalf("counter[%d] = %d", index, counter)
		}
	}
}

func TestMemoryTelemetryV3SnapshotIsLittleEndianAndDecodable(t *testing.T) {
	snapshot := memoryTelemetryV3SnapshotForTest(t)
	if err := ValidateMemoryTelemetryV3Snapshot(snapshot); err != nil {
		t.Fatalf("ValidateMemoryTelemetryV3Snapshot: %v", err)
	}
	header, err := DecodeMemoryTelemetryV3Header(snapshot)
	if err != nil {
		t.Fatalf("DecodeMemoryTelemetryV3Header: %v", err)
	}
	if header.TotalBytes != uint64(len(snapshot)) || header.DirectoryCount != 1 ||
		header.CounterRecordCount != 1 || header.SnapshotSequence != 7 {
		t.Fatalf("decoded telemetry header = %+v", header)
	}
	directory, err := DecodeMemoryTelemetryV3DirectoryEntry(
		snapshot[MemoryRuntimeTelemetryHeaderBytesV3:],
	)
	if err != nil || directory.ScopeKind != MemoryTelemetryV3ScopeProcess ||
		directory.ScopeID != MemoryProcessRootDomainHandleV2 ||
		directory.RecordCount != 1 {
		t.Fatalf("decoded telemetry directory = %+v,%v", directory, err)
	}
	recordOffset := int(directory.RecordsOffset)
	record, err := DecodeMemoryTelemetryV3CounterRecord(snapshot[recordOffset:])
	if err != nil || record.CounterID != MemoryTelemetryV3CounterAllocSuccess ||
		record.Value != 11 {
		t.Fatalf("decoded telemetry counter = %+v,%v", record, err)
	}
}

func TestMemoryTelemetryV3SnapshotRejectsMalformedWire(t *testing.T) {
	tests := []struct {
		name   string
		mutate func([]byte)
	}{
		{
			name: "big endian marker",
			mutate: func(snapshot []byte) {
				snapshot[MemoryTelemetryV3HeaderEndianOffset] = 2
			},
		},
		{
			name: "wrong total bytes",
			mutate: func(snapshot []byte) {
				binary.LittleEndian.PutUint64(
					snapshot[MemoryTelemetryV3HeaderTotalBytesOffset:], 1,
				)
			},
		},
		{
			name: "wrong provider digest",
			mutate: func(snapshot []byte) {
				snapshot[MemoryTelemetryV3HeaderProviderDigestOffset] ^= 0xff
			},
		},
		{
			name: "nonzero header flags",
			mutate: func(snapshot []byte) {
				binary.LittleEndian.PutUint16(
					snapshot[MemoryTelemetryV3HeaderFlagsOffset:], 1,
				)
			},
		},
		{
			name: "nonzero header reserved",
			mutate: func(snapshot []byte) {
				binary.LittleEndian.PutUint64(
					snapshot[MemoryTelemetryV3HeaderReservedOffset:], 1,
				)
			},
		},
		{
			name: "unknown scope",
			mutate: func(snapshot []byte) {
				offset := MemoryRuntimeTelemetryHeaderBytesV3 +
					MemoryTelemetryV3DirectoryScopeKindOffset
				binary.LittleEndian.PutUint16(snapshot[offset:], 5)
			},
		},
		{
			name: "nonzero directory flags",
			mutate: func(snapshot []byte) {
				offset := MemoryRuntimeTelemetryHeaderBytesV3 +
					MemoryTelemetryV3DirectoryFlagsOffset
				binary.LittleEndian.PutUint16(snapshot[offset:], 1)
			},
		},
		{
			name: "nonzero directory reserved zero",
			mutate: func(snapshot []byte) {
				offset := MemoryRuntimeTelemetryHeaderBytesV3 +
					MemoryTelemetryV3DirectoryReserved0Offset
				binary.LittleEndian.PutUint32(snapshot[offset:], 1)
			},
		},
		{
			name: "nonzero directory reserved one",
			mutate: func(snapshot []byte) {
				offset := MemoryRuntimeTelemetryHeaderBytesV3 +
					MemoryTelemetryV3DirectoryReserved1Offset
				binary.LittleEndian.PutUint16(snapshot[offset:], 1)
			},
		},
		{
			name: "nonzero counter flags",
			mutate: func(snapshot []byte) {
				offset := MemoryRuntimeTelemetryHeaderBytesV3 +
					MemoryRuntimeTelemetryDirectoryEntryBytesV3 +
					MemoryTelemetryV3CounterFlagsOffset
				binary.LittleEndian.PutUint32(snapshot[offset:], 1)
			},
		},
		{
			name: "unknown counter",
			mutate: func(snapshot []byte) {
				offset := MemoryRuntimeTelemetryHeaderBytesV3 +
					MemoryRuntimeTelemetryDirectoryEntryBytesV3
				binary.LittleEndian.PutUint32(snapshot[offset:], 31)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			snapshot := memoryTelemetryV3SnapshotForTest(t)
			test.mutate(snapshot)
			if err := ValidateMemoryTelemetryV3Snapshot(snapshot); err == nil {
				t.Fatal("malformed telemetry snapshot accepted")
			}
		})
	}
}

func TestMemoryTelemetryV3SnapshotAcceptsAllScopeKinds(t *testing.T) {
	domain, err := PackMemoryDomainHandleV2(2, 3)
	if err != nil {
		t.Fatalf("PackMemoryDomainHandleV2: %v", err)
	}
	snapshot := memoryTelemetryV3SnapshotForEntries(t, []memoryTelemetryV3EntryForTest{
		{
			scope: MemoryTelemetryV3ScopeProcess,
			id:    MemoryProcessRootDomainHandleV2,
			counter: MemoryTelemetryV3CounterRecord{
				CounterID: MemoryTelemetryV3CounterAllocSuccess,
				Value:     11,
			},
		},
		{
			scope:  MemoryTelemetryV3ScopeShard,
			id:     11,
			parent: MemoryProcessRootDomainHandleV2,
			counter: MemoryTelemetryV3CounterRecord{
				CounterID: MemoryTelemetryV3CounterWorkerCount,
				Value:     4,
			},
		},
		{
			scope:  MemoryTelemetryV3ScopeDomain,
			id:     domain,
			parent: MemoryProcessRootDomainHandleV2,
			counter: MemoryTelemetryV3CounterRecord{
				CounterID: MemoryTelemetryV3CounterLiveBytes,
				Value:     64,
			},
		},
		{
			scope:  MemoryTelemetryV3ScopeClass,
			id:     0,
			parent: MemoryProcessRootDomainHandleV2,
			counter: MemoryTelemetryV3CounterRecord{
				CounterID: MemoryTelemetryV3CounterUsableBytes,
				Value:     16,
			},
		},
		{
			scope:  MemoryTelemetryV3ScopeClass,
			id:     MemoryTelemetryV3DirectClassID,
			parent: MemoryProcessRootDomainHandleV2,
			counter: MemoryTelemetryV3CounterRecord{
				CounterID: MemoryTelemetryV3CounterUsableBytes,
				Value:     32769,
			},
		},
	})
	if err := ValidateMemoryTelemetryV3Snapshot(snapshot); err != nil {
		t.Fatalf("all-scope telemetry snapshot: %v", err)
	}
}

func TestMemoryTelemetryV3SnapshotRejectsNonCanonicalScopeIdentity(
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
	process := memoryTelemetryV3EntryForTest{
		scope: MemoryTelemetryV3ScopeProcess,
		id:    MemoryProcessRootDomainHandleV2,
		counter: MemoryTelemetryV3CounterRecord{
			CounterID: MemoryTelemetryV3CounterAllocSuccess,
		},
	}
	tests := []struct {
		name    string
		entries []memoryTelemetryV3EntryForTest
	}{
		{
			name: "duplicate shard",
			entries: []memoryTelemetryV3EntryForTest{
				process,
				telemetryShardEntryForTest(11),
				telemetryShardEntryForTest(11),
			},
		},
		{
			name: "non-monotonic shard",
			entries: []memoryTelemetryV3EntryForTest{
				process,
				telemetryShardEntryForTest(12),
				telemetryShardEntryForTest(11),
			},
		},
		{
			name: "zero shard id",
			entries: []memoryTelemetryV3EntryForTest{
				process,
				telemetryShardEntryForTest(0),
			},
		},
		{
			name: "shard parent is not process",
			entries: []memoryTelemetryV3EntryForTest{
				process,
				{
					scope: MemoryTelemetryV3ScopeShard,
					id:    11,
					counter: MemoryTelemetryV3CounterRecord{
						CounterID: MemoryTelemetryV3CounterWorkerCount,
					},
				},
			},
		},
		{
			name: "zero domain id",
			entries: []memoryTelemetryV3EntryForTest{
				process,
				{
					scope:  MemoryTelemetryV3ScopeDomain,
					parent: MemoryProcessRootDomainHandleV2,
					counter: MemoryTelemetryV3CounterRecord{
						CounterID: MemoryTelemetryV3CounterLiveBytes,
					},
				},
			},
		},
		{
			name: "domain parent is zero",
			entries: []memoryTelemetryV3EntryForTest{
				process,
				{
					scope: MemoryTelemetryV3ScopeDomain,
					id:    domain,
					counter: MemoryTelemetryV3CounterRecord{
						CounterID: MemoryTelemetryV3CounterLiveBytes,
					},
				},
			},
		},
		{
			name: "domain duplicates process root",
			entries: []memoryTelemetryV3EntryForTest{
				process,
				{
					scope:  MemoryTelemetryV3ScopeDomain,
					id:     MemoryProcessRootDomainHandleV2,
					parent: MemoryProcessRootDomainHandleV2,
					counter: MemoryTelemetryV3CounterRecord{
						CounterID: MemoryTelemetryV3CounterLiveBytes,
					},
				},
			},
		},
		{
			name: "domain parent is absent",
			entries: []memoryTelemetryV3EntryForTest{
				process,
				{
					scope:  MemoryTelemetryV3ScopeDomain,
					id:     domain,
					parent: 0x0000000100000002,
					counter: MemoryTelemetryV3CounterRecord{
						CounterID: MemoryTelemetryV3CounterLiveBytes,
					},
				},
			},
		},
		{
			name: "domain is its own parent",
			entries: []memoryTelemetryV3EntryForTest{
				process,
				{
					scope:  MemoryTelemetryV3ScopeDomain,
					id:     domain,
					parent: domain,
					counter: MemoryTelemetryV3CounterRecord{
						CounterID: MemoryTelemetryV3CounterLiveBytes,
					},
				},
			},
		},
		{
			name: "domain parent cycle",
			entries: []memoryTelemetryV3EntryForTest{
				process,
				{
					scope:  MemoryTelemetryV3ScopeDomain,
					id:     domain,
					parent: cyclePeer,
					counter: MemoryTelemetryV3CounterRecord{
						CounterID: MemoryTelemetryV3CounterLiveBytes,
					},
				},
				{
					scope:  MemoryTelemetryV3ScopeDomain,
					id:     cyclePeer,
					parent: domain,
					counter: MemoryTelemetryV3CounterRecord{
						CounterID: MemoryTelemetryV3CounterLiveBytes,
					},
				},
			},
		},
		{
			name: "class index out of range",
			entries: []memoryTelemetryV3EntryForTest{
				process,
				{
					scope:  MemoryTelemetryV3ScopeClass,
					id:     46,
					parent: MemoryProcessRootDomainHandleV2,
					counter: MemoryTelemetryV3CounterRecord{
						CounterID: MemoryTelemetryV3CounterUsableBytes,
					},
				},
			},
		},
		{
			name: "class parent is not process",
			entries: []memoryTelemetryV3EntryForTest{
				process,
				{
					scope:  MemoryTelemetryV3ScopeClass,
					parent: 11,
					counter: MemoryTelemetryV3CounterRecord{
						CounterID: MemoryTelemetryV3CounterUsableBytes,
					},
				},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			snapshot := memoryTelemetryV3SnapshotForEntries(t, test.entries)
			if err := ValidateMemoryTelemetryV3Snapshot(snapshot); err == nil {
				t.Fatal("non-canonical scope identity accepted")
			}
		})
	}
}

func TestMemoryTelemetryV3SnapshotAcceptsPresentDomainParent(t *testing.T) {
	parent, err := PackMemoryDomainHandleV2(1, 2)
	if err != nil {
		t.Fatalf("parent domain handle: %v", err)
	}
	child, err := PackMemoryDomainHandleV2(2, 3)
	if err != nil {
		t.Fatalf("child domain handle: %v", err)
	}
	entries := []memoryTelemetryV3EntryForTest{
		{
			scope: MemoryTelemetryV3ScopeProcess,
			id:    MemoryProcessRootDomainHandleV2,
			counter: MemoryTelemetryV3CounterRecord{
				CounterID: MemoryTelemetryV3CounterLiveBytes,
			},
		},
		{
			scope:  MemoryTelemetryV3ScopeDomain,
			id:     parent,
			parent: MemoryProcessRootDomainHandleV2,
			counter: MemoryTelemetryV3CounterRecord{
				CounterID: MemoryTelemetryV3CounterLiveBytes,
			},
		},
		{
			scope:  MemoryTelemetryV3ScopeDomain,
			id:     child,
			parent: parent,
			counter: MemoryTelemetryV3CounterRecord{
				CounterID: MemoryTelemetryV3CounterLiveBytes,
			},
		},
	}
	snapshot := memoryTelemetryV3SnapshotForEntries(t, entries)
	if err := ValidateMemoryTelemetryV3Snapshot(snapshot); err != nil {
		t.Fatalf("present domain parent rejected: %v", err)
	}
}

func telemetryShardEntryForTest(id uint64) memoryTelemetryV3EntryForTest {
	return memoryTelemetryV3EntryForTest{
		scope:  MemoryTelemetryV3ScopeShard,
		id:     id,
		parent: MemoryProcessRootDomainHandleV2,
		counter: MemoryTelemetryV3CounterRecord{
			CounterID: MemoryTelemetryV3CounterWorkerCount,
		},
	}
}

type memoryTelemetryV3EntryForTest struct {
	scope   MemoryTelemetryV3ScopeKind
	id      uint64
	parent  uint64
	counter MemoryTelemetryV3CounterRecord
}

func memoryTelemetryV3SnapshotForTest(t *testing.T) []byte {
	t.Helper()
	return memoryTelemetryV3SnapshotForEntries(t, []memoryTelemetryV3EntryForTest{{
		scope: MemoryTelemetryV3ScopeProcess,
		id:    MemoryProcessRootDomainHandleV2,
		counter: MemoryTelemetryV3CounterRecord{
			CounterID: MemoryTelemetryV3CounterAllocSuccess,
			Value:     11,
		},
	}})
}

func memoryTelemetryV3SnapshotForEntries(
	t *testing.T,
	entries []memoryTelemetryV3EntryForTest,
) []byte {
	t.Helper()
	directoryCount := len(entries)
	recordCount := len(entries)
	recordsOffset := MemoryRuntimeTelemetryHeaderBytesV3 +
		directoryCount*MemoryRuntimeTelemetryDirectoryEntryBytesV3
	totalBytes := recordsOffset + recordCount*MemoryRuntimeTelemetryCounterRecordBytesV3
	snapshot := make([]byte, totalBytes)
	copy(snapshot[MemoryTelemetryV3HeaderMagicOffset:], MemoryRuntimeTelemetryMagicV3)
	binary.LittleEndian.PutUint16(
		snapshot[MemoryTelemetryV3HeaderVersionOffset:],
		MemoryRuntimeTelemetryVersionV3,
	)
	binary.LittleEndian.PutUint16(
		snapshot[MemoryTelemetryV3HeaderBytesOffset:],
		MemoryRuntimeTelemetryHeaderBytesV3,
	)
	snapshot[MemoryTelemetryV3HeaderEndianOffset] = MemoryRuntimeTelemetryEndianLittleV3
	snapshot[MemoryTelemetryV3HeaderPointerBytesOffset] = 8
	binary.LittleEndian.PutUint16(
		snapshot[MemoryTelemetryV3HeaderDirectoryEntryBytesOffset:],
		MemoryRuntimeTelemetryDirectoryEntryBytesV3,
	)
	binary.LittleEndian.PutUint64(
		snapshot[MemoryTelemetryV3HeaderTotalBytesOffset:], uint64(totalBytes),
	)
	binary.LittleEndian.PutUint64(
		snapshot[MemoryTelemetryV3HeaderSnapshotSequenceOffset:], 7,
	)
	binary.LittleEndian.PutUint64(
		snapshot[MemoryTelemetryV3HeaderDirectoryOffset:],
		MemoryRuntimeTelemetryHeaderBytesV3,
	)
	binary.LittleEndian.PutUint32(
		snapshot[MemoryTelemetryV3HeaderDirectoryCountOffset:], uint32(directoryCount),
	)
	binary.LittleEndian.PutUint16(
		snapshot[MemoryTelemetryV3HeaderCounterRecordBytesOffset:],
		MemoryRuntimeTelemetryCounterRecordBytesV3,
	)
	binary.LittleEndian.PutUint64(
		snapshot[MemoryTelemetryV3HeaderCounterRecordCountOffset:], uint64(recordCount),
	)
	digest := MemoryRuntimeV2FullProviderDigest()
	copy(snapshot[MemoryTelemetryV3HeaderProviderDigestOffset:], digest[:])

	for index, entry := range entries {
		directoryOffset := MemoryRuntimeTelemetryHeaderBytesV3 +
			index*MemoryRuntimeTelemetryDirectoryEntryBytesV3
		recordOffset := recordsOffset +
			index*MemoryRuntimeTelemetryCounterRecordBytesV3
		binary.LittleEndian.PutUint16(
			snapshot[directoryOffset+MemoryTelemetryV3DirectoryScopeKindOffset:],
			uint16(entry.scope),
		)
		binary.LittleEndian.PutUint64(
			snapshot[directoryOffset+MemoryTelemetryV3DirectoryScopeIDOffset:],
			entry.id,
		)
		binary.LittleEndian.PutUint64(
			snapshot[directoryOffset+MemoryTelemetryV3DirectoryParentScopeIDOffset:],
			entry.parent,
		)
		binary.LittleEndian.PutUint64(
			snapshot[directoryOffset+MemoryTelemetryV3DirectoryRecordsOffsetOffset:],
			uint64(recordOffset),
		)
		binary.LittleEndian.PutUint32(
			snapshot[directoryOffset+MemoryTelemetryV3DirectoryRecordCountOffset:], 1,
		)
		binary.LittleEndian.PutUint16(
			snapshot[directoryOffset+MemoryTelemetryV3DirectoryRecordBytesOffset:],
			MemoryRuntimeTelemetryCounterRecordBytesV3,
		)
		binary.LittleEndian.PutUint32(
			snapshot[recordOffset+MemoryTelemetryV3CounterIDOffset:],
			uint32(entry.counter.CounterID),
		)
		binary.LittleEndian.PutUint32(
			snapshot[recordOffset+MemoryTelemetryV3CounterFlagsOffset:],
			entry.counter.Flags,
		)
		binary.LittleEndian.PutUint64(
			snapshot[recordOffset+MemoryTelemetryV3CounterValueOffset:],
			entry.counter.Value,
		)
	}
	return snapshot
}
