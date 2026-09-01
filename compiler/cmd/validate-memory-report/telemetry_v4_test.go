package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestValidateMemoryTelemetrySnapshotAcceptsCurrentV4(t *testing.T) {
	path := filepath.Join(t.TempDir(), "telemetry-v4.bin")
	if err := os.WriteFile(path, validMemoryTelemetryV4ForTest(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := validateMemoryTelemetrySnapshot(path); err != nil {
		t.Fatalf("validateMemoryTelemetrySnapshot: %v", err)
	}
}

func TestValidateMemoryTelemetrySnapshotRejectsStaleV3(t *testing.T) {
	snapshot := validMemoryTelemetryV4ForTest()
	copy(snapshot[runtimeabi.MemoryTelemetryV4HeaderMagicOffset:], "TETMEM3\x00")
	binary.LittleEndian.PutUint16(
		snapshot[runtimeabi.MemoryTelemetryV4HeaderVersionOffset:], 3,
	)
	path := filepath.Join(t.TempDir(), "telemetry-v3.bin")
	if err := os.WriteFile(path, snapshot, 0o600); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryTelemetrySnapshot(path)
	if err == nil || !strings.Contains(err.Error(), "structure") {
		t.Fatalf("stale telemetry error = %v, want structural rejection", err)
	}
}

func TestValidateMemoryTelemetrySnapshotRejectsCounterInvariant(t *testing.T) {
	snapshot := validMemoryTelemetryV4ForTest()
	recordsOffset := runtimeabi.MemoryRuntimeTelemetryHeaderBytesV4 +
		runtimeabi.MemoryRuntimeTelemetryDirectoryEntryBytesV4
	allocSuccessOffset := recordsOffset +
		int(runtimeabi.MemoryTelemetryV4CounterAllocSuccess-1)*
			runtimeabi.MemoryRuntimeTelemetryCounterRecordBytesV4
	binary.LittleEndian.PutUint64(
		snapshot[allocSuccessOffset+runtimeabi.MemoryTelemetryV4CounterValueOffset:], 1,
	)
	path := filepath.Join(t.TempDir(), "telemetry-invalid.bin")
	if err := os.WriteFile(path, snapshot, 0o600); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryTelemetrySnapshot(path)
	if err == nil || !strings.Contains(err.Error(), "invariant") {
		t.Fatalf("counter invariant error = %v, want invariant rejection", err)
	}
}

func validMemoryTelemetryV4ForTest() []byte {
	const directoryCount = 1
	const recordCount = 36
	recordsOffset := runtimeabi.MemoryRuntimeTelemetryHeaderBytesV4 +
		directoryCount*runtimeabi.MemoryRuntimeTelemetryDirectoryEntryBytesV4
	totalBytes := recordsOffset +
		recordCount*runtimeabi.MemoryRuntimeTelemetryCounterRecordBytesV4
	snapshot := make([]byte, totalBytes)
	copy(
		snapshot[runtimeabi.MemoryTelemetryV4HeaderMagicOffset:],
		runtimeabi.MemoryRuntimeTelemetryMagicV4,
	)
	binary.LittleEndian.PutUint16(
		snapshot[runtimeabi.MemoryTelemetryV4HeaderVersionOffset:],
		runtimeabi.MemoryRuntimeTelemetryVersionV4,
	)
	binary.LittleEndian.PutUint16(
		snapshot[runtimeabi.MemoryTelemetryV4HeaderBytesOffset:],
		runtimeabi.MemoryRuntimeTelemetryHeaderBytesV4,
	)
	snapshot[runtimeabi.MemoryTelemetryV4HeaderEndianOffset] =
		runtimeabi.MemoryRuntimeTelemetryEndianLittleV4
	snapshot[runtimeabi.MemoryTelemetryV4HeaderPointerBytesOffset] =
		runtimeabi.MemoryRuntimeTelemetryPointerBytesV4
	binary.LittleEndian.PutUint16(
		snapshot[runtimeabi.MemoryTelemetryV4HeaderDirectoryEntryBytesOffset:],
		runtimeabi.MemoryRuntimeTelemetryDirectoryEntryBytesV4,
	)
	binary.LittleEndian.PutUint64(
		snapshot[runtimeabi.MemoryTelemetryV4HeaderTotalBytesOffset:], uint64(totalBytes),
	)
	binary.LittleEndian.PutUint64(
		snapshot[runtimeabi.MemoryTelemetryV4HeaderSnapshotSequenceOffset:], 1,
	)
	binary.LittleEndian.PutUint64(
		snapshot[runtimeabi.MemoryTelemetryV4HeaderDirectoryOffset:],
		runtimeabi.MemoryRuntimeTelemetryHeaderBytesV4,
	)
	binary.LittleEndian.PutUint32(
		snapshot[runtimeabi.MemoryTelemetryV4HeaderDirectoryCountOffset:], directoryCount,
	)
	binary.LittleEndian.PutUint16(
		snapshot[runtimeabi.MemoryTelemetryV4HeaderCounterRecordBytesOffset:],
		runtimeabi.MemoryRuntimeTelemetryCounterRecordBytesV4,
	)
	binary.LittleEndian.PutUint64(
		snapshot[runtimeabi.MemoryTelemetryV4HeaderCounterRecordCountOffset:], recordCount,
	)
	providerDigest := runtimeabi.MemoryRuntimeV2FullProviderDigest()
	copy(snapshot[runtimeabi.MemoryTelemetryV4HeaderProviderDigestOffset:], providerDigest[:])

	directoryOffset := runtimeabi.MemoryRuntimeTelemetryHeaderBytesV4
	binary.LittleEndian.PutUint16(
		snapshot[directoryOffset+runtimeabi.MemoryTelemetryV4DirectoryScopeKindOffset:],
		uint16(runtimeabi.MemoryTelemetryV4ScopeProcess),
	)
	binary.LittleEndian.PutUint64(
		snapshot[directoryOffset+runtimeabi.MemoryTelemetryV4DirectoryScopeIDOffset:],
		runtimeabi.MemoryProcessRootDomainHandleV2,
	)
	binary.LittleEndian.PutUint64(
		snapshot[directoryOffset+runtimeabi.MemoryTelemetryV4DirectoryRecordsOffsetOffset:],
		uint64(recordsOffset),
	)
	binary.LittleEndian.PutUint32(
		snapshot[directoryOffset+runtimeabi.MemoryTelemetryV4DirectoryRecordCountOffset:],
		recordCount,
	)
	binary.LittleEndian.PutUint16(
		snapshot[directoryOffset+runtimeabi.MemoryTelemetryV4DirectoryRecordBytesOffset:],
		runtimeabi.MemoryRuntimeTelemetryCounterRecordBytesV4,
	)
	snapshot[directoryOffset+runtimeabi.MemoryTelemetryV4DirectoryBudgetModeOffset] =
		byte(runtimeabi.MemoryTelemetryV4BudgetUnlimited)

	for index := 0; index < recordCount; index++ {
		offset := recordsOffset +
			index*runtimeabi.MemoryRuntimeTelemetryCounterRecordBytesV4
		counter := runtimeabi.MemoryTelemetryV4CounterID(index + 1)
		binary.LittleEndian.PutUint32(
			snapshot[offset+runtimeabi.MemoryTelemetryV4CounterIDOffset:], uint32(counter),
		)
		var value uint64
		switch counter {
		case runtimeabi.MemoryTelemetryV4CounterDebugIslandVirtualCap:
			value = runtimeabi.MemoryRuntimeDebugIslandVirtualCapV4
		case runtimeabi.MemoryTelemetryV4CounterDebugIslandMappingCap:
			value = runtimeabi.MemoryRuntimeDebugIslandMappingCapV4
		}
		binary.LittleEndian.PutUint64(
			snapshot[offset+runtimeabi.MemoryTelemetryV4CounterValueOffset:], value,
		)
	}
	return snapshot
}
