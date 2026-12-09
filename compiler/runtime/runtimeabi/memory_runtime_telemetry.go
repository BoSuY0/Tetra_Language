package runtimeabi

import (
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"
)

const (
	MemoryRuntimeDebugIslandVirtualCapV4 = uint64(4 * 1024 * 1024 * 1024)
	MemoryRuntimeDebugIslandMappingCapV4 = uint64(4096)
)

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
