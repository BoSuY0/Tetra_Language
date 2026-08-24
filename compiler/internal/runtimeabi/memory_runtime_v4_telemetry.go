package runtimeabi

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
)

const (
	MemoryRuntimeTelemetryMagicV4                      = "TETMEM4\x00"
	MemoryRuntimeTelemetryVersionV4             uint16 = 4
	MemoryRuntimeTelemetryEndianLittleV4        uint8  = 1
	MemoryRuntimeTelemetryPointerBytesV4        uint8  = 8
	MemoryRuntimeTelemetryHeaderBytesV4                = 96
	MemoryRuntimeTelemetryDirectoryEntryBytesV4        = 48
	MemoryRuntimeTelemetryCounterRecordBytesV4         = 16
)

const (
	MemoryTelemetryV4HeaderMagicOffset               = 0
	MemoryTelemetryV4HeaderVersionOffset             = 8
	MemoryTelemetryV4HeaderBytesOffset               = 10
	MemoryTelemetryV4HeaderEndianOffset              = 12
	MemoryTelemetryV4HeaderPointerBytesOffset        = 13
	MemoryTelemetryV4HeaderDirectoryEntryBytesOffset = 14
	MemoryTelemetryV4HeaderTotalBytesOffset          = 16
	MemoryTelemetryV4HeaderSnapshotSequenceOffset    = 24
	MemoryTelemetryV4HeaderDirectoryOffset           = 32
	MemoryTelemetryV4HeaderDirectoryCountOffset      = 40
	MemoryTelemetryV4HeaderCounterRecordBytesOffset  = 44
	MemoryTelemetryV4HeaderFlagsOffset               = 46
	MemoryTelemetryV4HeaderCounterRecordCountOffset  = 48
	MemoryTelemetryV4HeaderProviderDigestOffset      = 56
	MemoryTelemetryV4HeaderReservedOffset            = 88
)

const (
	MemoryTelemetryV4DirectoryScopeKindOffset     = 0
	MemoryTelemetryV4DirectoryFlagsOffset         = 2
	MemoryTelemetryV4DirectoryReserved0Offset     = 4
	MemoryTelemetryV4DirectoryScopeIDOffset       = 8
	MemoryTelemetryV4DirectoryParentScopeIDOffset = 16
	MemoryTelemetryV4DirectoryRecordsOffsetOffset = 24
	MemoryTelemetryV4DirectoryRecordCountOffset   = 32
	MemoryTelemetryV4DirectoryRecordBytesOffset   = 36
	MemoryTelemetryV4DirectoryBudgetModeOffset    = 38
	MemoryTelemetryV4DirectoryReserved1Offset     = 39
	MemoryTelemetryV4DirectoryBudgetBytesOffset   = 40
)

const (
	MemoryTelemetryV4CounterIDOffset    = 0
	MemoryTelemetryV4CounterFlagsOffset = 4
	MemoryTelemetryV4CounterValueOffset = 8
)

const (
	MemoryRuntimeDebugIslandVirtualCapV4 = uint64(4 * 1024 * 1024 * 1024)
	MemoryRuntimeDebugIslandMappingCapV4 = uint64(4096)
)

type MemoryTelemetryV4Header struct {
	Magic               [8]byte
	Version             uint16
	HeaderBytes         uint16
	Endian              uint8
	PointerBytes        uint8
	DirectoryEntryBytes uint16
	TotalBytes          uint64
	SnapshotSequence    uint64
	DirectoryOffset     uint64
	DirectoryCount      uint32
	CounterRecordBytes  uint16
	Flags               uint16
	CounterRecordCount  uint64
	FullProviderDigest  [32]byte
	Reserved            uint64
}

type MemoryTelemetryV4ScopeKind uint16

const (
	MemoryTelemetryV4ScopeInvalid MemoryTelemetryV4ScopeKind = iota
	MemoryTelemetryV4ScopeProcess
	MemoryTelemetryV4ScopeShard
	MemoryTelemetryV4ScopeDomain
	MemoryTelemetryV4ScopeClass
)

const MemoryTelemetryV4DirectClassID uint64 = 45
const MemoryTelemetryV4ClassScopeCount uint64 = 46

type MemoryTelemetryV4BudgetMode uint8

const (
	MemoryTelemetryV4BudgetNA MemoryTelemetryV4BudgetMode = iota
	MemoryTelemetryV4BudgetFinite
	MemoryTelemetryV4BudgetUnlimited
)

type MemoryTelemetryV4DirectoryEntry struct {
	ScopeKind     MemoryTelemetryV4ScopeKind
	Flags         uint16
	Reserved0     uint32
	ScopeID       uint64
	ParentScopeID uint64
	RecordsOffset uint64
	RecordCount   uint32
	RecordBytes   uint16
	BudgetMode    MemoryTelemetryV4BudgetMode
	Reserved1     uint8
	BudgetBytes   uint64
}

type MemoryTelemetryV4CounterID uint32

const (
	MemoryTelemetryV4CounterInvalid MemoryTelemetryV4CounterID = iota
	MemoryTelemetryV4CounterRequestedBytes
	MemoryTelemetryV4CounterUsableBytes
	MemoryTelemetryV4CounterLiveBytes
	MemoryTelemetryV4CounterPeakLiveBytes
	MemoryTelemetryV4CounterLiveAllocations
	MemoryTelemetryV4CounterAllocSuccess
	MemoryTelemetryV4CounterFreeComplete
	MemoryTelemetryV4CounterLocalFree
	MemoryTelemetryV4CounterRemoteEnqueue
	MemoryTelemetryV4CounterRemoteDrain
	MemoryTelemetryV4CounterRemotePending
	MemoryTelemetryV4CounterReuse
	MemoryTelemetryV4CounterReservedBytes
	MemoryTelemetryV4CounterCommittedBytes
	MemoryTelemetryV4CounterDecommittedBytes
	MemoryTelemetryV4CounterReleasedBytes
	MemoryTelemetryV4CounterCommittedEmptyBytes
	MemoryTelemetryV4CounterDecommittedCacheBytes
	MemoryTelemetryV4CounterDropBegin
	MemoryTelemetryV4CounterDropComplete
	MemoryTelemetryV4CounterDropFatal
	MemoryTelemetryV4CounterQueueDepth
	MemoryTelemetryV4CounterWorkerCount
	MemoryTelemetryV4CounterAllocatorMode
	MemoryTelemetryV4CounterActorMovedBytes
	MemoryTelemetryV4CounterActorCopiedBytes
	MemoryTelemetryV4CounterActorLogicalPayloadBytes
	MemoryTelemetryV4CounterTaskMovedBytes
	MemoryTelemetryV4CounterTaskCopiedBytes
	MemoryTelemetryV4CounterTaskLogicalPayloadBytes
	MemoryTelemetryV4CounterDebugIslandReservedVirtualBytes
	MemoryTelemetryV4CounterDebugIslandReservedMappingCount
	MemoryTelemetryV4CounterDebugIslandRetainedVirtualBytes
	MemoryTelemetryV4CounterDebugIslandRetainedMappingCount
	MemoryTelemetryV4CounterDebugIslandVirtualCap
	MemoryTelemetryV4CounterDebugIslandMappingCap
)

type MemoryTelemetryV4CounterRecord struct {
	CounterID MemoryTelemetryV4CounterID
	Flags     uint32
	Value     uint64
}

type MemoryTelemetryV4CounterSpec struct {
	ID   MemoryTelemetryV4CounterID
	Name string
}

type MemoryTelemetryV4ScopeSnapshot struct {
	Directory MemoryTelemetryV4DirectoryEntry
	Counters  map[MemoryTelemetryV4CounterID]uint64
}

var memoryTelemetryV4CounterSpecs = []MemoryTelemetryV4CounterSpec{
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
	{MemoryTelemetryV4CounterActorLogicalPayloadBytes, "actor_logical_payload_bytes"},
	{MemoryTelemetryV4CounterTaskMovedBytes, "task_moved_bytes"},
	{MemoryTelemetryV4CounterTaskCopiedBytes, "task_copied_bytes"},
	{MemoryTelemetryV4CounterTaskLogicalPayloadBytes, "task_logical_payload_bytes"},
	{
		MemoryTelemetryV4CounterDebugIslandReservedVirtualBytes,
		"debug_island_reserved_virtual_bytes",
	},
	{
		MemoryTelemetryV4CounterDebugIslandReservedMappingCount,
		"debug_island_reserved_mapping_count",
	},
	{
		MemoryTelemetryV4CounterDebugIslandRetainedVirtualBytes,
		"debug_island_retained_virtual_bytes",
	},
	{
		MemoryTelemetryV4CounterDebugIslandRetainedMappingCount,
		"debug_island_retained_mapping_count",
	},
	{MemoryTelemetryV4CounterDebugIslandVirtualCap, "debug_island_virtual_cap"},
	{MemoryTelemetryV4CounterDebugIslandMappingCap, "debug_island_mapping_cap"},
}

func MemoryTelemetryV4DynamicCounterSpecs() []MemoryTelemetryV4CounterSpec {
	return append([]MemoryTelemetryV4CounterSpec(nil), memoryTelemetryV4CounterSpecs[:30]...)
}

func MemoryTelemetryV4ProcessCounterSpecs() []MemoryTelemetryV4CounterSpec {
	return append([]MemoryTelemetryV4CounterSpec(nil), memoryTelemetryV4CounterSpecs...)
}

func MemoryRuntimeTelemetryWirePreimageV4() []byte {
	rows := []string{
		"schema=" + MemoryRuntimeTelemetrySchemaV4,
		"byte_order=little",
		"magic_hex=5445544d454d3400",
		"version=4",
		"pointer_bytes=8",
		"header_bytes=96",
		"header=magic@0:bytes8,version@8:u16,header_bytes@10:u16,endian@12:u8,pointer_bytes@13:u8,directory_entry_bytes@14:u16,total_bytes@16:u64,snapshot_sequence@24:u64,directory_offset@32:u64,directory_count@40:u32,counter_record_bytes@44:u16,flags@46:u16,counter_record_count@48:u64,full_provider_digest@56:bytes32,reserved@88:u64",
		"directory_bytes=48",
		"directory=scope_kind@0:u16,flags@2:u16,reserved0@4:u32,scope_id@8:u64,parent_scope_id@16:u64,records_offset@24:u64,record_count@32:u32,record_bytes@36:u16,budget_mode@38:u8,reserved1@39:u8,budget_bytes@40:u64",
		"budget_mode.0=NA",
		"budget_mode.1=FINITE",
		"budget_mode.2=UNLIMITED",
		"budget_scope=process:UNLIMITED:0|domain:FINITE:exact_slot_budget_including_zero|shard_or_class:NA:0",
		"counter_bytes=16",
		"counter=counter_id@0:u32,flags@4:u32,value@8:u64",
		"scope.1=process:id=process_root_domain_handle:parent=0",
		"scope.2=shard:id=nonzero:parent=process_root_domain_handle",
		"scope.3=domain:id=valid_nonprocess_domain_handle:parent=process_or_present_domain_handle",
		"scope.4=class:id=class_index_0_to_45:direct=45:parent=process_root_domain_handle",
		"directory_order=strict_lexicographic_scope_kind_scope_id",
		"domain_parent_graph=non_sparse_acyclic_forest_terminating_at_process_root_domain_handle",
		"counter_order=strict_counter_id",
		"counter_set=process_exact_1_to_36|shard_domain_class_exact_1_to_30",
		"counter_scope=31_to_36_process_only",
		"records_layout=tightly_packed_in_directory_order",
		"reserved_and_flags=zero",
		"provider_digest=memory_runtime_v2_full_provider_digest",
		"accounting=total_bytes_exact+counter_record_count_exact+one_process_scope",
	}
	for _, spec := range memoryTelemetryV4CounterSpecs {
		rows = append(rows, "counter."+strconv.FormatUint(uint64(spec.ID), 10)+"="+spec.Name)
	}
	return []byte(strings.Join(rows, "\n") + "\n")
}

func ComputeMemoryRuntimeTelemetryWireDigestV4() [32]byte {
	return sha256.Sum256(MemoryRuntimeTelemetryWirePreimageV4())
}

func DecodeMemoryTelemetryV4Header(data []byte) (MemoryTelemetryV4Header, error) {
	var header MemoryTelemetryV4Header
	if len(data) < MemoryRuntimeTelemetryHeaderBytesV4 {
		return header, fmt.Errorf("memory telemetry v4 header is truncated")
	}
	copy(
		header.Magic[:],
		data[MemoryTelemetryV4HeaderMagicOffset:MemoryTelemetryV4HeaderVersionOffset],
	)
	header.Version = binary.LittleEndian.Uint16(data[MemoryTelemetryV4HeaderVersionOffset:])
	header.HeaderBytes = binary.LittleEndian.Uint16(data[MemoryTelemetryV4HeaderBytesOffset:])
	header.Endian = data[MemoryTelemetryV4HeaderEndianOffset]
	header.PointerBytes = data[MemoryTelemetryV4HeaderPointerBytesOffset]
	header.DirectoryEntryBytes = binary.LittleEndian.Uint16(
		data[MemoryTelemetryV4HeaderDirectoryEntryBytesOffset:],
	)
	header.TotalBytes = binary.LittleEndian.Uint64(data[MemoryTelemetryV4HeaderTotalBytesOffset:])
	header.SnapshotSequence = binary.LittleEndian.Uint64(
		data[MemoryTelemetryV4HeaderSnapshotSequenceOffset:],
	)
	header.DirectoryOffset = binary.LittleEndian.Uint64(
		data[MemoryTelemetryV4HeaderDirectoryOffset:],
	)
	header.DirectoryCount = binary.LittleEndian.Uint32(
		data[MemoryTelemetryV4HeaderDirectoryCountOffset:],
	)
	header.CounterRecordBytes = binary.LittleEndian.Uint16(
		data[MemoryTelemetryV4HeaderCounterRecordBytesOffset:],
	)
	header.Flags = binary.LittleEndian.Uint16(data[MemoryTelemetryV4HeaderFlagsOffset:])
	header.CounterRecordCount = binary.LittleEndian.Uint64(
		data[MemoryTelemetryV4HeaderCounterRecordCountOffset:],
	)
	copy(
		header.FullProviderDigest[:],
		data[MemoryTelemetryV4HeaderProviderDigestOffset:MemoryTelemetryV4HeaderReservedOffset],
	)
	header.Reserved = binary.LittleEndian.Uint64(data[MemoryTelemetryV4HeaderReservedOffset:])
	return header, nil
}

func DecodeMemoryTelemetryV4DirectoryEntry(data []byte) (MemoryTelemetryV4DirectoryEntry, error) {
	var entry MemoryTelemetryV4DirectoryEntry
	if len(data) < MemoryRuntimeTelemetryDirectoryEntryBytesV4 {
		return entry, fmt.Errorf("memory telemetry v4 directory entry is truncated")
	}
	entry.ScopeKind = MemoryTelemetryV4ScopeKind(
		binary.LittleEndian.Uint16(data[MemoryTelemetryV4DirectoryScopeKindOffset:]),
	)
	entry.Flags = binary.LittleEndian.Uint16(data[MemoryTelemetryV4DirectoryFlagsOffset:])
	entry.Reserved0 = binary.LittleEndian.Uint32(data[MemoryTelemetryV4DirectoryReserved0Offset:])
	entry.ScopeID = binary.LittleEndian.Uint64(data[MemoryTelemetryV4DirectoryScopeIDOffset:])
	entry.ParentScopeID = binary.LittleEndian.Uint64(
		data[MemoryTelemetryV4DirectoryParentScopeIDOffset:],
	)
	entry.RecordsOffset = binary.LittleEndian.Uint64(
		data[MemoryTelemetryV4DirectoryRecordsOffsetOffset:],
	)
	entry.RecordCount = binary.LittleEndian.Uint32(
		data[MemoryTelemetryV4DirectoryRecordCountOffset:],
	)
	entry.RecordBytes = binary.LittleEndian.Uint16(
		data[MemoryTelemetryV4DirectoryRecordBytesOffset:],
	)
	entry.BudgetMode = MemoryTelemetryV4BudgetMode(data[MemoryTelemetryV4DirectoryBudgetModeOffset])
	entry.Reserved1 = data[MemoryTelemetryV4DirectoryReserved1Offset]
	entry.BudgetBytes = binary.LittleEndian.Uint64(
		data[MemoryTelemetryV4DirectoryBudgetBytesOffset:],
	)
	return entry, nil
}

func DecodeMemoryTelemetryV4CounterRecord(data []byte) (MemoryTelemetryV4CounterRecord, error) {
	var record MemoryTelemetryV4CounterRecord
	if len(data) < MemoryRuntimeTelemetryCounterRecordBytesV4 {
		return record, fmt.Errorf("memory telemetry v4 counter record is truncated")
	}
	record.CounterID = MemoryTelemetryV4CounterID(
		binary.LittleEndian.Uint32(data[MemoryTelemetryV4CounterIDOffset:]),
	)
	record.Flags = binary.LittleEndian.Uint32(data[MemoryTelemetryV4CounterFlagsOffset:])
	record.Value = binary.LittleEndian.Uint64(data[MemoryTelemetryV4CounterValueOffset:])
	return record, nil
}

func ValidateMemoryTelemetryV4Snapshot(data []byte) error {
	header, err := DecodeMemoryTelemetryV4Header(data)
	if err != nil {
		return err
	}
	if string(header.Magic[:]) != MemoryRuntimeTelemetryMagicV4 ||
		header.Version != MemoryRuntimeTelemetryVersionV4 ||
		header.HeaderBytes != MemoryRuntimeTelemetryHeaderBytesV4 ||
		header.Endian != MemoryRuntimeTelemetryEndianLittleV4 ||
		header.PointerBytes != MemoryRuntimeTelemetryPointerBytesV4 ||
		header.DirectoryEntryBytes != MemoryRuntimeTelemetryDirectoryEntryBytesV4 ||
		header.CounterRecordBytes != MemoryRuntimeTelemetryCounterRecordBytesV4 ||
		header.Flags != 0 || header.Reserved != 0 {
		return fmt.Errorf("memory telemetry v4 header contract mismatch")
	}
	if header.TotalBytes != uint64(len(data)) ||
		header.DirectoryOffset != MemoryRuntimeTelemetryHeaderBytesV4 {
		return fmt.Errorf("memory telemetry v4 total or directory offset mismatch")
	}
	if header.FullProviderDigest != MemoryRuntimeV2FullProviderDigest() {
		return fmt.Errorf("memory telemetry v4 provider digest mismatch")
	}
	if header.DirectoryCount == 0 ||
		uint64(header.DirectoryCount) >
			(header.TotalBytes-header.DirectoryOffset)/MemoryRuntimeTelemetryDirectoryEntryBytesV4 {
		return fmt.Errorf("memory telemetry v4 directory is out of bounds")
	}
	expectedRecordsOffset := header.DirectoryOffset +
		uint64(header.DirectoryCount)*MemoryRuntimeTelemetryDirectoryEntryBytesV4
	var recordCount uint64
	var processScopes int
	domainParents := make(map[uint64]uint64)
	previousScope := MemoryTelemetryV4ScopeInvalid
	var previousScopeID uint64
	havePreviousScope := false
	for index := uint32(0); index < header.DirectoryCount; index++ {
		offset := header.DirectoryOffset + uint64(index)*MemoryRuntimeTelemetryDirectoryEntryBytesV4
		entry, err := DecodeMemoryTelemetryV4DirectoryEntry(data[int(offset):])
		if err != nil {
			return err
		}
		if entry.ScopeKind < MemoryTelemetryV4ScopeProcess ||
			entry.ScopeKind > MemoryTelemetryV4ScopeClass || entry.Flags != 0 ||
			entry.Reserved0 != 0 || entry.Reserved1 != 0 ||
			entry.RecordBytes != MemoryRuntimeTelemetryCounterRecordBytesV4 {
			return fmt.Errorf("memory telemetry v4 directory contract mismatch")
		}
		if havePreviousScope && (entry.ScopeKind < previousScope ||
			(entry.ScopeKind == previousScope && entry.ScopeID <= previousScopeID)) {
			return fmt.Errorf("memory telemetry v4 scope order or identity mismatch")
		}
		previousScope, previousScopeID, havePreviousScope = entry.ScopeKind, entry.ScopeID, true
		expectedCounterCount := uint32(30)
		switch entry.ScopeKind {
		case MemoryTelemetryV4ScopeProcess:
			processScopes++
			expectedCounterCount = 36
			if entry.ScopeID != MemoryProcessRootDomainHandleV2 || entry.ParentScopeID != 0 ||
				entry.BudgetMode != MemoryTelemetryV4BudgetUnlimited || entry.BudgetBytes != 0 {
				return fmt.Errorf("memory telemetry v4 process scope mismatch")
			}
		case MemoryTelemetryV4ScopeShard:
			if entry.ScopeID == 0 || entry.ParentScopeID != MemoryProcessRootDomainHandleV2 ||
				entry.BudgetMode != MemoryTelemetryV4BudgetNA || entry.BudgetBytes != 0 {
				return fmt.Errorf("memory telemetry v4 shard scope mismatch")
			}
		case MemoryTelemetryV4ScopeDomain:
			if _, _, err := UnpackMemoryDomainHandleV2(entry.ScopeID); err != nil ||
				entry.ScopeID == MemoryProcessRootDomainHandleV2 {
				return fmt.Errorf("memory telemetry v4 domain scope mismatch")
			}
			if _, _, err := UnpackMemoryDomainHandleV2(entry.ParentScopeID); err != nil ||
				entry.ScopeID == entry.ParentScopeID || entry.BudgetMode != MemoryTelemetryV4BudgetFinite {
				return fmt.Errorf("memory telemetry v4 domain parent or budget mismatch")
			}
			domainParents[entry.ScopeID] = entry.ParentScopeID
		case MemoryTelemetryV4ScopeClass:
			if entry.ScopeID >= MemoryTelemetryV4ClassScopeCount ||
				entry.ParentScopeID != MemoryProcessRootDomainHandleV2 ||
				entry.BudgetMode != MemoryTelemetryV4BudgetNA || entry.BudgetBytes != 0 {
				return fmt.Errorf("memory telemetry v4 class scope mismatch")
			}
		}
		if entry.RecordCount != expectedCounterCount ||
			entry.RecordsOffset != expectedRecordsOffset {
			return fmt.Errorf("memory telemetry v4 counter set or records layout mismatch")
		}
		entryBytes := uint64(entry.RecordCount) * MemoryRuntimeTelemetryCounterRecordBytesV4
		if entry.RecordsOffset > header.TotalBytes ||
			entryBytes > header.TotalBytes-entry.RecordsOffset {
			return fmt.Errorf("memory telemetry v4 records are out of bounds")
		}
		for recordIndex := uint32(0); recordIndex < entry.RecordCount; recordIndex++ {
			recordOffset := entry.RecordsOffset + uint64(
				recordIndex,
			)*MemoryRuntimeTelemetryCounterRecordBytesV4
			record, err := DecodeMemoryTelemetryV4CounterRecord(data[int(recordOffset):])
			if err != nil {
				return err
			}
			if record.CounterID != MemoryTelemetryV4CounterID(recordIndex+1) || record.Flags != 0 {
				return fmt.Errorf("memory telemetry v4 counter contract mismatch")
			}
		}
		recordCount += uint64(entry.RecordCount)
		expectedRecordsOffset += entryBytes
	}
	if err := validateMemoryTelemetryV4DomainForest(domainParents); err != nil {
		return err
	}
	if processScopes != 1 || recordCount != header.CounterRecordCount ||
		expectedRecordsOffset != header.TotalBytes {
		return fmt.Errorf("memory telemetry v4 record accounting mismatch")
	}
	return nil
}

func MemoryTelemetryV4SnapshotScopes(data []byte) ([]MemoryTelemetryV4ScopeSnapshot, error) {
	if err := ValidateMemoryTelemetryV4Snapshot(data); err != nil {
		return nil, err
	}
	header, _ := DecodeMemoryTelemetryV4Header(data)
	out := make([]MemoryTelemetryV4ScopeSnapshot, 0, header.DirectoryCount)
	for index := uint32(0); index < header.DirectoryCount; index++ {
		offset := header.DirectoryOffset + uint64(index)*MemoryRuntimeTelemetryDirectoryEntryBytesV4
		entry, _ := DecodeMemoryTelemetryV4DirectoryEntry(data[int(offset):])
		scope := MemoryTelemetryV4ScopeSnapshot{
			Directory: entry,
			Counters:  make(map[MemoryTelemetryV4CounterID]uint64, entry.RecordCount),
		}
		for recordIndex := uint32(0); recordIndex < entry.RecordCount; recordIndex++ {
			recordOffset := entry.RecordsOffset + uint64(
				recordIndex,
			)*MemoryRuntimeTelemetryCounterRecordBytesV4
			record, _ := DecodeMemoryTelemetryV4CounterRecord(data[int(recordOffset):])
			scope.Counters[record.CounterID] = record.Value
		}
		out = append(out, scope)
	}
	return out, nil
}

func ValidateMemoryTelemetryV4FunctionalInvariants(data []byte) error {
	scopes, err := MemoryTelemetryV4SnapshotScopes(data)
	if err != nil {
		return err
	}
	for _, scope := range scopes {
		counters := scope.Counters
		if counters[MemoryTelemetryV4CounterLiveBytes] > counters[MemoryTelemetryV4CounterPeakLiveBytes] {
			return fmt.Errorf(
				"memory telemetry v4 live bytes exceed peak for scope %d/%d",
				scope.Directory.ScopeKind,
				scope.Directory.ScopeID,
			)
		}
		if counters[MemoryTelemetryV4CounterRemotePending] > counters[MemoryTelemetryV4CounterLiveAllocations] {
			return fmt.Errorf(
				"memory telemetry v4 remote pending exceeds live allocations for scope %d/%d",
				scope.Directory.ScopeKind,
				scope.Directory.ScopeID,
			)
		}
		if scope.Directory.ScopeKind != MemoryTelemetryV4ScopeDomain {
			if !memoryTelemetryV4SumEqual(
				counters[MemoryTelemetryV4CounterFreeComplete],
				counters[MemoryTelemetryV4CounterLiveAllocations],
				counters[MemoryTelemetryV4CounterAllocSuccess],
			) {
				return fmt.Errorf(
					"memory telemetry v4 allocation invariant failed for scope %d/%d",
					scope.Directory.ScopeKind,
					scope.Directory.ScopeID,
				)
			}
			if !memoryTelemetryV4SumEqual(
				counters[MemoryTelemetryV4CounterRemoteDrain],
				counters[MemoryTelemetryV4CounterRemotePending],
				counters[MemoryTelemetryV4CounterRemoteEnqueue],
			) {
				return fmt.Errorf(
					"memory telemetry v4 remote invariant failed for scope %d/%d",
					scope.Directory.ScopeKind,
					scope.Directory.ScopeID,
				)
			}
		}
		if scope.Directory.ScopeKind != MemoryTelemetryV4ScopeProcess {
			continue
		}
		reservedVirtual := counters[MemoryTelemetryV4CounterDebugIslandReservedVirtualBytes]
		reservedMappings := counters[MemoryTelemetryV4CounterDebugIslandReservedMappingCount]
		retainedVirtual := counters[MemoryTelemetryV4CounterDebugIslandRetainedVirtualBytes]
		retainedMappings := counters[MemoryTelemetryV4CounterDebugIslandRetainedMappingCount]
		if counters[MemoryTelemetryV4CounterDebugIslandVirtualCap] != MemoryRuntimeDebugIslandVirtualCapV4 ||
			counters[MemoryTelemetryV4CounterDebugIslandMappingCap] != MemoryRuntimeDebugIslandMappingCapV4 ||
			reservedVirtual > MemoryRuntimeDebugIslandVirtualCapV4 ||
			reservedMappings > MemoryRuntimeDebugIslandMappingCapV4 ||
			retainedVirtual > reservedVirtual ||
			retainedMappings > reservedMappings {
			return fmt.Errorf("memory telemetry v4 debug Island governor invariant failed")
		}
	}
	return nil
}

func memoryTelemetryV4SumEqual(a, b, want uint64) bool {
	return a <= ^uint64(0)-b && a+b == want
}

func validateMemoryTelemetryV4DomainForest(parents map[uint64]uint64) error {
	const (
		domainVisiting uint8 = iota + 1
		domainRooted
	)
	states := make(map[uint64]uint8, len(parents))
	for domain := range parents {
		if states[domain] == domainRooted {
			continue
		}
		path := make([]uint64, 0, 1)
		current := domain
		for current != MemoryProcessRootDomainHandleV2 {
			switch states[current] {
			case domainVisiting:
				return fmt.Errorf("memory telemetry v4 domain parent cycle")
			case domainRooted:
				current = MemoryProcessRootDomainHandleV2
				continue
			}
			parent, ok := parents[current]
			if !ok {
				return fmt.Errorf("memory telemetry v4 domain parent is absent")
			}
			states[current] = domainVisiting
			path = append(path, current)
			current = parent
		}
		for _, member := range path {
			states[member] = domainRooted
		}
	}
	return nil
}
