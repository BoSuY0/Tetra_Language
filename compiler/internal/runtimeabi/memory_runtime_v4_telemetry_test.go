package runtimeabi

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"strings"
	"testing"
	"unsafe"
)

func TestMemoryTelemetryV4SchemaDigestBindsCurrentAuthority(t *testing.T) {
	const want = "5ae596c4784f72e92890609337c6ce392fe086809243ef73a026ad3da3697d65"
	preimage := MemoryRuntimeTelemetryWirePreimageV4()
	digest := sha256.Sum256(preimage)
	if got := hex.EncodeToString(digest[:]); got != want {
		t.Fatalf("telemetry v4 preimage digest = %s, want %s", got, want)
	}
	if got := MemoryRuntimeTelemetryWireDigestV4(); got != digest {
		t.Fatalf("telemetry v4 authority digest = %x, computed %x", got, digest)
	}
	if !strings.HasPrefix(string(preimage), "schema=tetra.runtime.memory.v4\n") ||
		!strings.HasSuffix(string(preimage), "counter.36=debug_island_mapping_cap\n") {
		t.Fatalf("telemetry v4 canonical preimage boundary changed")
	}
}

func TestMemoryTelemetryV4WirePreimageIsStable(t *testing.T) {
	if MemoryRuntimeTelemetryMagicV4 != "TETMEM4\x00" ||
		MemoryRuntimeTelemetryVersionV4 != 4 ||
		MemoryRuntimeTelemetryHeaderBytesV4 != 96 ||
		MemoryRuntimeTelemetryDirectoryEntryBytesV4 != 48 ||
		MemoryRuntimeTelemetryCounterRecordBytesV4 != 16 {
		t.Fatal("telemetry v4 wire constants changed")
	}
	if unsafe.Sizeof(MemoryTelemetryV4Header{}) != 96 ||
		unsafe.Sizeof(MemoryTelemetryV4DirectoryEntry{}) != 48 ||
		unsafe.Sizeof(MemoryTelemetryV4CounterRecord{}) != 16 {
		t.Fatal("telemetry v4 Go wire layout changed")
	}
	if MemoryTelemetryV4CounterTaskLogicalPayloadBytes != 30 ||
		MemoryTelemetryV4CounterDebugIslandReservedVirtualBytes != 31 ||
		MemoryTelemetryV4CounterDebugIslandMappingCap != 36 {
		t.Fatal("telemetry v4 counter IDs changed")
	}
	if len(MemoryTelemetryV4DynamicCounterSpecs()) != 30 ||
		len(MemoryTelemetryV4ProcessCounterSpecs()) != 36 {
		t.Fatal("telemetry v4 counter set changed")
	}
}

func TestMemoryTelemetryV4SnapshotAcceptsExactScopesBudgetsAndCounters(t *testing.T) {
	domain, err := PackMemoryDomainHandleV2(2, 3)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := memoryTelemetryV4WireSnapshotForTest(t, []memoryTelemetryV4WireEntryForTest{
		memoryTelemetryV4WireProcessEntryForTest(),
		{
			kind:       MemoryTelemetryV4ScopeShard,
			id:         7,
			parent:     MemoryProcessRootDomainHandleV2,
			budgetMode: MemoryTelemetryV4BudgetNA,
		},
		{
			kind:       MemoryTelemetryV4ScopeDomain,
			id:         domain,
			parent:     MemoryProcessRootDomainHandleV2,
			budgetMode: MemoryTelemetryV4BudgetFinite,
			budget:     0,
		},
		{
			kind:       MemoryTelemetryV4ScopeClass,
			id:         MemoryTelemetryV4DirectClassID,
			parent:     MemoryProcessRootDomainHandleV2,
			budgetMode: MemoryTelemetryV4BudgetNA,
		},
	})
	if err := ValidateMemoryTelemetryV4Snapshot(snapshot); err != nil {
		t.Fatalf("ValidateMemoryTelemetryV4Snapshot: %v", err)
	}
	if err := ValidateMemoryTelemetryV4FunctionalInvariants(snapshot); err != nil {
		t.Fatalf("ValidateMemoryTelemetryV4FunctionalInvariants: %v", err)
	}
	header, err := DecodeMemoryTelemetryV4Header(snapshot)
	if err != nil || header.DirectoryCount != 4 || header.CounterRecordCount != 126 {
		t.Fatalf("telemetry v4 header = %+v, %v", header, err)
	}
}

func TestMemoryTelemetryV4SnapshotRejectsStaleV3AndWireDrift(t *testing.T) {
	tests := []struct {
		name   string
		mutate func([]byte)
	}{
		{
			name: "v3 identity",
			mutate: func(snapshot []byte) {
				copy(snapshot[MemoryTelemetryV4HeaderMagicOffset:], "TETMEM3\x00")
				binary.LittleEndian.PutUint16(
					snapshot[MemoryTelemetryV4HeaderVersionOffset:], 3,
				)
			},
		},
		{
			name: "stale provider digest",
			mutate: func(snapshot []byte) {
				snapshot[MemoryTelemetryV4HeaderProviderDigestOffset] ^= 0xff
			},
		},
		{
			name: "sparse process counters",
			mutate: func(snapshot []byte) {
				binary.LittleEndian.PutUint32(
					snapshot[MemoryRuntimeTelemetryHeaderBytesV4+
						MemoryTelemetryV4DirectoryRecordCountOffset:], 35,
				)
			},
		},
		{
			name: "process finite budget",
			mutate: func(snapshot []byte) {
				snapshot[MemoryRuntimeTelemetryHeaderBytesV4+
					MemoryTelemetryV4DirectoryBudgetModeOffset] =
					byte(MemoryTelemetryV4BudgetFinite)
			},
		},
		{
			name: "counter gap",
			mutate: func(snapshot []byte) {
				offset := memoryTelemetryV4RecordOffsetForTest(t, snapshot, 0, 4)
				binary.LittleEndian.PutUint32(snapshot[offset:], 6)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			snapshot := memoryTelemetryV4WireSnapshotForTest(
				t,
				[]memoryTelemetryV4WireEntryForTest{memoryTelemetryV4WireProcessEntryForTest()},
			)
			test.mutate(snapshot)
			if err := ValidateMemoryTelemetryV4Snapshot(snapshot); err == nil {
				t.Fatal("mutated telemetry v4 snapshot accepted")
			}
		})
	}
}

func TestMemoryTelemetryV4FunctionalInvariantsRejectFabricatedCounts(t *testing.T) {
	tests := []struct {
		name    string
		counter MemoryTelemetryV4CounterID
		value   uint64
	}{
		{name: "allocation equality", counter: MemoryTelemetryV4CounterAllocSuccess, value: 1},
		{name: "remote equality", counter: MemoryTelemetryV4CounterRemoteEnqueue, value: 1},
		{
			name:    "island retained virtual",
			counter: MemoryTelemetryV4CounterDebugIslandRetainedVirtualBytes,
			value:   1,
		},
		{
			name:    "island virtual cap",
			counter: MemoryTelemetryV4CounterDebugIslandVirtualCap,
			value:   MemoryRuntimeDebugIslandVirtualCapV4 - 1,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			snapshot := memoryTelemetryV4WireSnapshotForTest(
				t,
				[]memoryTelemetryV4WireEntryForTest{memoryTelemetryV4WireProcessEntryForTest()},
			)
			offset := memoryTelemetryV4RecordOffsetForTest(
				t,
				snapshot,
				0,
				int(test.counter-1),
			)
			binary.LittleEndian.PutUint64(
				snapshot[offset+MemoryTelemetryV4CounterValueOffset:],
				test.value,
			)
			if err := ValidateMemoryTelemetryV4Snapshot(snapshot); err != nil {
				t.Fatalf("structural validation failed before invariant: %v", err)
			}
			if err := ValidateMemoryTelemetryV4FunctionalInvariants(snapshot); err == nil {
				t.Fatal("fabricated or inconsistent telemetry counts accepted")
			}
		})
	}
}

type memoryTelemetryV4WireEntryForTest struct {
	kind       MemoryTelemetryV4ScopeKind
	id         uint64
	parent     uint64
	budgetMode MemoryTelemetryV4BudgetMode
	budget     uint64
	counters   map[MemoryTelemetryV4CounterID]uint64
}

func memoryTelemetryV4WireProcessEntryForTest() memoryTelemetryV4WireEntryForTest {
	return memoryTelemetryV4WireEntryForTest{
		kind:       MemoryTelemetryV4ScopeProcess,
		id:         MemoryProcessRootDomainHandleV2,
		budgetMode: MemoryTelemetryV4BudgetUnlimited,
		counters: map[MemoryTelemetryV4CounterID]uint64{
			MemoryTelemetryV4CounterDebugIslandVirtualCap: MemoryRuntimeDebugIslandVirtualCapV4,
			MemoryTelemetryV4CounterDebugIslandMappingCap: MemoryRuntimeDebugIslandMappingCapV4,
		},
	}
}

func memoryTelemetryV4WireSnapshotForTest(
	t *testing.T,
	entries []memoryTelemetryV4WireEntryForTest,
) []byte {
	t.Helper()
	directoryBytes := len(entries) * MemoryRuntimeTelemetryDirectoryEntryBytesV4
	recordCount := 0
	for _, entry := range entries {
		if entry.kind == MemoryTelemetryV4ScopeProcess {
			recordCount += len(MemoryTelemetryV4ProcessCounterSpecs())
		} else {
			recordCount += len(MemoryTelemetryV4DynamicCounterSpecs())
		}
	}
	recordsOffset := MemoryRuntimeTelemetryHeaderBytesV4 + directoryBytes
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
	snapshot[MemoryTelemetryV4HeaderPointerBytesOffset] = MemoryRuntimeTelemetryPointerBytesV4
	binary.LittleEndian.PutUint16(
		snapshot[MemoryTelemetryV4HeaderDirectoryEntryBytesOffset:],
		MemoryRuntimeTelemetryDirectoryEntryBytesV4,
	)
	binary.LittleEndian.PutUint64(
		snapshot[MemoryTelemetryV4HeaderTotalBytesOffset:], uint64(totalBytes),
	)
	binary.LittleEndian.PutUint64(
		snapshot[MemoryTelemetryV4HeaderSnapshotSequenceOffset:], 1,
	)
	binary.LittleEndian.PutUint64(
		snapshot[MemoryTelemetryV4HeaderDirectoryOffset:],
		MemoryRuntimeTelemetryHeaderBytesV4,
	)
	binary.LittleEndian.PutUint32(
		snapshot[MemoryTelemetryV4HeaderDirectoryCountOffset:], uint32(len(entries)),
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

	recordCursor := recordsOffset
	for index, entry := range entries {
		directoryOffset := MemoryRuntimeTelemetryHeaderBytesV4 +
			index*MemoryRuntimeTelemetryDirectoryEntryBytesV4
		binary.LittleEndian.PutUint16(
			snapshot[directoryOffset+MemoryTelemetryV4DirectoryScopeKindOffset:],
			uint16(entry.kind),
		)
		binary.LittleEndian.PutUint64(
			snapshot[directoryOffset+MemoryTelemetryV4DirectoryScopeIDOffset:], entry.id,
		)
		binary.LittleEndian.PutUint64(
			snapshot[directoryOffset+MemoryTelemetryV4DirectoryParentScopeIDOffset:],
			entry.parent,
		)
		binary.LittleEndian.PutUint64(
			snapshot[directoryOffset+MemoryTelemetryV4DirectoryRecordsOffsetOffset:],
			uint64(recordCursor),
		)
		specs := MemoryTelemetryV4DynamicCounterSpecs()
		if entry.kind == MemoryTelemetryV4ScopeProcess {
			specs = MemoryTelemetryV4ProcessCounterSpecs()
		}
		binary.LittleEndian.PutUint32(
			snapshot[directoryOffset+MemoryTelemetryV4DirectoryRecordCountOffset:],
			uint32(len(specs)),
		)
		binary.LittleEndian.PutUint16(
			snapshot[directoryOffset+MemoryTelemetryV4DirectoryRecordBytesOffset:],
			MemoryRuntimeTelemetryCounterRecordBytesV4,
		)
		snapshot[directoryOffset+MemoryTelemetryV4DirectoryBudgetModeOffset] =
			byte(entry.budgetMode)
		binary.LittleEndian.PutUint64(
			snapshot[directoryOffset+MemoryTelemetryV4DirectoryBudgetBytesOffset:],
			entry.budget,
		)
		for _, spec := range specs {
			binary.LittleEndian.PutUint32(
				snapshot[recordCursor+MemoryTelemetryV4CounterIDOffset:],
				uint32(spec.ID),
			)
			binary.LittleEndian.PutUint64(
				snapshot[recordCursor+MemoryTelemetryV4CounterValueOffset:],
				entry.counters[spec.ID],
			)
			recordCursor += MemoryRuntimeTelemetryCounterRecordBytesV4
		}
	}
	return snapshot
}

func memoryTelemetryV4RecordOffsetForTest(
	t *testing.T,
	snapshot []byte,
	entryIndex int,
	recordIndex int,
) int {
	t.Helper()
	directoryOffset := MemoryRuntimeTelemetryHeaderBytesV4 +
		entryIndex*MemoryRuntimeTelemetryDirectoryEntryBytesV4
	recordsOffset := binary.LittleEndian.Uint64(
		snapshot[directoryOffset+MemoryTelemetryV4DirectoryRecordsOffsetOffset:],
	)
	return int(recordsOffset) + recordIndex*MemoryRuntimeTelemetryCounterRecordBytesV4
}
