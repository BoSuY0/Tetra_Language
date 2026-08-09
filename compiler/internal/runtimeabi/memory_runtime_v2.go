package runtimeabi

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const MemoryRuntimeV2ContractSchema = "tetra.memrt.symbol-contract.v2"
const MemoryRuntimeV2FullProviderSchema = "tetra.memrt.full-provider-contract.v2"
const MemoryRuntimeV2Module = MemoryRuntimeV1Module
const MemoryRuntimeTelemetrySchemaV3 = "tetra.runtime.memory.v3"
const MemoryRuntimeTelemetryWireSchemaV3 = "tetra.runtime.memory.v3.wire.v1"

const (
	MemoryRuntimeInitV2Symbol              = "__tetra_memory_init_v2"
	MemoryRuntimeShutdownV2Symbol          = "__tetra_memory_shutdown_v2"
	MemoryRuntimeWorkerAttachV2Symbol      = "__tetra_memory_worker_attach_v2"
	MemoryRuntimeWorkerDetachV2Symbol      = "__tetra_memory_worker_detach_v2"
	MemoryRuntimeAllocateV2Symbol          = "__tetra_memory_allocate_v2"
	MemoryRuntimeDropBeginV2Symbol         = "__tetra_memory_drop_begin_v2"
	MemoryRuntimeDropFinishV2Symbol        = "__tetra_memory_drop_finish_v2"
	MemoryRuntimeDomainOpenV2Symbol        = "__tetra_memory_domain_open_v2"
	MemoryRuntimeDomainMoveV2Symbol        = "__tetra_memory_domain_move_v2"
	MemoryRuntimeDomainCloseV2Symbol       = "__tetra_memory_domain_close_v2"
	MemoryRuntimeTrimV2Symbol              = "__tetra_memory_trim_v2"
	MemoryRuntimeTelemetrySnapshotV2Symbol = "__tetra_memory_telemetry_snapshot_v2"
)

type MemoryRuntimeV2SymbolContract struct {
	Schema      string
	Target      string
	Module      string
	Name        string
	ParamSlots  int
	ReturnSlots int
	Semantics   string
	Digest      [32]byte
}

var memoryRuntimeV2SymbolContracts = buildMemoryRuntimeV2SymbolContracts()

func MemoryRuntimeV2SymbolContracts() []MemoryRuntimeV2SymbolContract {
	return append([]MemoryRuntimeV2SymbolContract(nil), memoryRuntimeV2SymbolContracts...)
}

func buildMemoryRuntimeV2SymbolContracts() []MemoryRuntimeV2SymbolContract {
	telemetryWireDigest := MemoryRuntimeTelemetryWireDigestV3()
	rows := []MemoryRuntimeV2SymbolContract{
		{
			Name: MemoryRuntimeInitV2Symbol, ParamSlots: 0, ReturnSlots: 2,
			Semantics: ("init_once;return=(status,process_domain_handle);" +
				"active_reentry=original_handle;post_shutdown=SHUT_DOWN;" +
				"no_implicit_worker_attach"),
		},
		{
			Name: MemoryRuntimeShutdownV2Symbol, ParamSlots: 0, ReturnSlots: 1,
			Semantics: ("graceful_shutdown;require=zero_workers+zero_live+" +
				"zero_remote_pending+closed_nonprocess_domains;drain_trim_unmap;" +
				"return=status"),
		},
		{
			Name: MemoryRuntimeWorkerAttachV2Symbol, ParamSlots: 5, ReturnSlots: 2,
			Semantics: ("worker_attach(worker_id,initial_domain,scheduler," +
				"existing_tls,mode);modes=1_current_main,2_prepare_clone," +
				"3_activate_clone;return=(status,tls_base)"),
		},
		{
			Name: MemoryRuntimeWorkerDetachV2Symbol, ParamSlots: 2, ReturnSlots: 1,
			Semantics: ("worker_detach(tls_base,mode);modes=1_current," +
				"2_abort_prepared;flush_and_drain_before_detach;return=status"),
		},
		{
			Name: MemoryRuntimeAllocateV2Symbol, ParamSlots: 5, ReturnSlots: 1,
			Semantics: ("allocate(requested,alignment,domain,flags,out24);flags=0;" +
				"alignment=power_of_two_1_to_16;zero=(0,0,0);" +
				"failure_zeroes_out;return=status"),
		},
		{
			Name: MemoryRuntimeDropBeginV2Symbol, ParamSlots: 3, ReturnSlots: 1,
			Semantics: ("drop_begin(ptr,token,expected_domain);empty_pair=noop;" +
				"validate_page_map_before_metadata;LIVE_to_DROPPING;" +
				"memory_faults=raw_write_fd2+stable_MEMRT2xxx_line+" +
				"exit_group_70;return=status"),
		},
		{
			Name: MemoryRuntimeDropFinishV2Symbol, ParamSlots: 3, ReturnSlots: 1,
			Semantics: ("drop_finish(ptr,token,expected_domain);" +
				"DROPPING_to_FREE_or_REMOTE_PENDING;exactly_once;" +
				"remote_enqueue_noblock;" +
				"memory_faults=raw_write_fd2+stable_MEMRT2xxx_line+" +
				"exit_group_70;return=status"),
		},
		{
			Name: MemoryRuntimeDomainOpenV2Symbol, ParamSlots: 5, ReturnSlots: 2,
			Semantics: ("domain_open(parent,kind,owner_kind,owner_id,budget);" +
				"owner_kind=1_process,2_task,3_actor,4_request,5_island," +
				"6_runtime;budget_max_uint64=unlimited;" +
				"return=(status,domain_handle)"),
		},
		{
			Name: MemoryRuntimeDomainMoveV2Symbol, ParamSlots: 6, ReturnSlots: 1,
			Semantics: ("domain_move(entries24,count,destination,transfer_kind," +
				"logical_bytes,flags);flags=0;preflight_all_then_atomic_commit;" +
				"recoverable_failure=no_mutation;" +
				"token_fault=raw_write_fd2+stable_MEMRT2xxx_line+" +
				"exit_group_70;return=status"),
		},
		{
			Name: MemoryRuntimeDomainCloseV2Symbol, ParamSlots: 1, ReturnSlots: 1,
			Semantics: ("domain_close(domain);drain_domain_pending;require=zero_live+" +
				"zero_pending+zero_children;process_root=forbidden;return=status"),
		},
		{
			Name: MemoryRuntimeTrimV2Symbol, ParamSlots: 0, ReturnSlots: 1,
			Semantics: ("process_trim;quiesce_workers+drain_remote+unmap_caches+" +
				"clear_page_map;preserve_live;idempotent;return=status"),
		},
		{
			Name:       MemoryRuntimeTelemetrySnapshotV2Symbol,
			ParamSlots: 3, ReturnSlots: 2,
			Semantics: ("telemetry_snapshot(dst,capacity,flags);" +
				"schema=tetra.runtime.memory.v3;flags=0;query=(null,0);" +
				"wire_digest=sha256:" +
				hex.EncodeToString(telemetryWireDigest[:]) + ";" +
				"insufficient=no_partial_write;noalloc;" +
				"return=(status,written_or_required)"),
		},
	}
	for i := range rows {
		rows[i].Schema = MemoryRuntimeV2ContractSchema
		rows[i].Target = "linux-x64"
		rows[i].Module = MemoryRuntimeV2Module
		rows[i].Digest = memoryRuntimeV2ContractDigest(rows[i])
	}
	return rows
}

func RequiredMemoryRuntimeV2Symbols() []string {
	contracts := MemoryRuntimeV2SymbolContracts()
	out := make([]string, 0, len(contracts))
	for _, contract := range contracts {
		out = append(out, contract.Name)
	}
	return out
}

func RequiredMemoryRuntimeV2FullProviderSymbols() []string {
	out := append([]string(nil), RequiredMemoryBackendSymbols()...)
	return append(out, RequiredMemoryRuntimeV2Symbols()...)
}

func MemoryRuntimeV2SymbolContractForName(
	name string,
) (MemoryRuntimeV2SymbolContract, bool) {
	for _, contract := range memoryRuntimeV2SymbolContracts {
		if contract.Name == name {
			return contract, true
		}
	}
	return MemoryRuntimeV2SymbolContract{}, false
}

func MemoryRuntimeV2FullProviderDigest() [32]byte {
	rows := []string{
		"schema=" + MemoryRuntimeV2FullProviderSchema,
		"target=linux-x64",
		"module=" + MemoryRuntimeV2Module,
		"symbol_count=" + strconv.Itoa(
			len(MemoryRuntimeV1SymbolContracts())+
				len(MemoryRuntimeV2SymbolContracts()),
		),
	}
	for _, contract := range MemoryRuntimeV1SymbolContracts() {
		rows = append(rows, "symbol="+contract.Name+"|sha256:"+
			hex.EncodeToString(contract.Digest[:]))
	}
	for _, contract := range MemoryRuntimeV2SymbolContracts() {
		rows = append(rows, "symbol="+contract.Name+"|sha256:"+
			hex.EncodeToString(contract.Digest[:]))
	}
	return sha256.Sum256([]byte(strings.Join(append(rows, ""), "\n")))
}

func memoryRuntimeV2ContractDigest(
	contract MemoryRuntimeV2SymbolContract,
) [32]byte {
	canonical := strings.Join([]string{
		"schema=" + contract.Schema,
		"target=" + contract.Target,
		"module=" + contract.Module,
		"name=" + contract.Name,
		"param_slots=" + strconv.Itoa(contract.ParamSlots),
		"return_slots=" + strconv.Itoa(contract.ReturnSlots),
		"semantics=" + contract.Semantics,
		"",
	}, "\n")
	return sha256.Sum256([]byte(canonical))
}

type MemoryRuntimeV2StatusCode uint32

const (
	MemoryRuntimeV2StatusOK MemoryRuntimeV2StatusCode = iota
	MemoryRuntimeV2StatusInvalidArgument
	MemoryRuntimeV2StatusSizeOverflow
	MemoryRuntimeV2StatusUnsupportedAlignment
	MemoryRuntimeV2StatusResourceExhausted
	MemoryRuntimeV2StatusBudgetExceeded
	MemoryRuntimeV2StatusNotInitialized
	MemoryRuntimeV2StatusShutDown
	MemoryRuntimeV2StatusWorkerAlreadyAttached
	MemoryRuntimeV2StatusWorkerNotAttached
	MemoryRuntimeV2StatusStaleHandle
	MemoryRuntimeV2StatusDomainClosed
	MemoryRuntimeV2StatusDomainNotEmpty
	MemoryRuntimeV2StatusDomainMismatch
	MemoryRuntimeV2StatusBufferTooSmall
	MemoryRuntimeV2StatusBusy
	MemoryRuntimeV2StatusOSError
)

func PackMemoryRuntimeV2Status(code MemoryRuntimeV2StatusCode, detail uint32) uint64 {
	return uint64(detail)<<32 | uint64(code)
}

func UnpackMemoryRuntimeV2Status(word uint64) (MemoryRuntimeV2StatusCode, uint32) {
	return MemoryRuntimeV2StatusCode(uint32(word)), uint32(word >> 32)
}

const (
	MemoryRuntimeTelemetryMagicV3                      = "TETMEM3\x00"
	MemoryRuntimeTelemetryVersionV3             uint16 = 3
	MemoryRuntimeTelemetryEndianLittleV3        uint8  = 1
	MemoryRuntimeTelemetryPointerBytesV3        uint8  = 8
	MemoryRuntimeTelemetryHeaderBytesV3                = 96
	MemoryRuntimeTelemetryDirectoryEntryBytesV3        = 40
	MemoryRuntimeTelemetryCounterRecordBytesV3         = 16
)

const (
	MemoryTelemetryV3HeaderMagicOffset               = 0
	MemoryTelemetryV3HeaderVersionOffset             = 8
	MemoryTelemetryV3HeaderBytesOffset               = 10
	MemoryTelemetryV3HeaderEndianOffset              = 12
	MemoryTelemetryV3HeaderPointerBytesOffset        = 13
	MemoryTelemetryV3HeaderDirectoryEntryBytesOffset = 14
	MemoryTelemetryV3HeaderTotalBytesOffset          = 16
	MemoryTelemetryV3HeaderSnapshotSequenceOffset    = 24
	MemoryTelemetryV3HeaderDirectoryOffset           = 32
	MemoryTelemetryV3HeaderDirectoryCountOffset      = 40
	MemoryTelemetryV3HeaderCounterRecordBytesOffset  = 44
	MemoryTelemetryV3HeaderFlagsOffset               = 46
	MemoryTelemetryV3HeaderCounterRecordCountOffset  = 48
	MemoryTelemetryV3HeaderProviderDigestOffset      = 56
	MemoryTelemetryV3HeaderReservedOffset            = 88
)

const (
	MemoryTelemetryV3DirectoryScopeKindOffset     = 0
	MemoryTelemetryV3DirectoryFlagsOffset         = 2
	MemoryTelemetryV3DirectoryReserved0Offset     = 4
	MemoryTelemetryV3DirectoryScopeIDOffset       = 8
	MemoryTelemetryV3DirectoryParentScopeIDOffset = 16
	MemoryTelemetryV3DirectoryRecordsOffsetOffset = 24
	MemoryTelemetryV3DirectoryRecordCountOffset   = 32
	MemoryTelemetryV3DirectoryRecordBytesOffset   = 36
	MemoryTelemetryV3DirectoryReserved1Offset     = 38
)

const (
	MemoryTelemetryV3CounterIDOffset    = 0
	MemoryTelemetryV3CounterFlagsOffset = 4
	MemoryTelemetryV3CounterValueOffset = 8
)

type MemoryTelemetryV3Header struct {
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

type MemoryTelemetryV3ScopeKind uint16

const (
	MemoryTelemetryV3ScopeInvalid MemoryTelemetryV3ScopeKind = iota
	MemoryTelemetryV3ScopeProcess
	MemoryTelemetryV3ScopeShard
	MemoryTelemetryV3ScopeDomain
	MemoryTelemetryV3ScopeClass
)

const MemoryTelemetryV3DirectClassID uint64 = 45
const MemoryTelemetryV3ClassScopeCount uint64 = 46

type MemoryTelemetryV3DirectoryEntry struct {
	ScopeKind     MemoryTelemetryV3ScopeKind
	Flags         uint16
	Reserved0     uint32
	ScopeID       uint64
	ParentScopeID uint64
	RecordsOffset uint64
	RecordCount   uint32
	RecordBytes   uint16
	Reserved1     uint16
}

type MemoryTelemetryV3CounterID uint32

const (
	MemoryTelemetryV3CounterInvalid MemoryTelemetryV3CounterID = iota
	MemoryTelemetryV3CounterRequestedBytes
	MemoryTelemetryV3CounterUsableBytes
	MemoryTelemetryV3CounterLiveBytes
	MemoryTelemetryV3CounterPeakLiveBytes
	MemoryTelemetryV3CounterLiveAllocations
	MemoryTelemetryV3CounterAllocSuccess
	MemoryTelemetryV3CounterFreeComplete
	MemoryTelemetryV3CounterLocalFree
	MemoryTelemetryV3CounterRemoteEnqueue
	MemoryTelemetryV3CounterRemoteDrain
	MemoryTelemetryV3CounterRemotePending
	MemoryTelemetryV3CounterReuse
	MemoryTelemetryV3CounterReservedBytes
	MemoryTelemetryV3CounterCommittedBytes
	MemoryTelemetryV3CounterDecommittedBytes
	MemoryTelemetryV3CounterReleasedBytes
	MemoryTelemetryV3CounterCommittedEmptyBytes
	MemoryTelemetryV3CounterDecommittedCacheBytes
	MemoryTelemetryV3CounterDropBegin
	MemoryTelemetryV3CounterDropComplete
	MemoryTelemetryV3CounterDropFatal
	MemoryTelemetryV3CounterQueueDepth
	MemoryTelemetryV3CounterWorkerCount
	MemoryTelemetryV3CounterAllocatorMode
	MemoryTelemetryV3CounterActorMovedBytes
	MemoryTelemetryV3CounterActorCopiedBytes
	MemoryTelemetryV3CounterActorLogicalPayloadBytes
	MemoryTelemetryV3CounterTaskMovedBytes
	MemoryTelemetryV3CounterTaskCopiedBytes
	MemoryTelemetryV3CounterTaskLogicalPayloadBytes
)

type MemoryTelemetryV3CounterRecord struct {
	CounterID MemoryTelemetryV3CounterID
	Flags     uint32
	Value     uint64
}

type MemoryTelemetryV3CounterSpec struct {
	ID   MemoryTelemetryV3CounterID
	Name string
}

func MemoryTelemetryV3CounterSpecs() []MemoryTelemetryV3CounterSpec {
	return []MemoryTelemetryV3CounterSpec{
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
}

func MemoryTelemetryV3CounterIDs() []MemoryTelemetryV3CounterID {
	specs := MemoryTelemetryV3CounterSpecs()
	out := make([]MemoryTelemetryV3CounterID, 0, len(specs))
	for _, spec := range specs {
		out = append(out, spec.ID)
	}
	return out
}

func MemoryRuntimeTelemetryWireDigestV3() [32]byte {
	rows := []string{
		"schema=" + MemoryRuntimeTelemetryWireSchemaV3,
		"byte_order=little",
		"magic_hex=5445544d454d3300",
		"version=3",
		"pointer_bytes=8",
		"header_bytes=96",
		("header=magic@0:bytes8,version@8:u16,header_bytes@10:u16," +
			"endian@12:u8,pointer_bytes@13:u8,directory_entry_bytes@14:u16," +
			"total_bytes@16:u64,snapshot_sequence@24:u64," +
			"directory_offset@32:u64,directory_count@40:u32," +
			"counter_record_bytes@44:u16,flags@46:u16," +
			"counter_record_count@48:u64,full_provider_digest@56:bytes32," +
			"reserved@88:u64"),
		"directory_bytes=40",
		("directory=scope_kind@0:u16,flags@2:u16,reserved0@4:u32," +
			"scope_id@8:u64,parent_scope_id@16:u64,records_offset@24:u64," +
			"record_count@32:u32,record_bytes@36:u16,reserved1@38:u16"),
		"counter_bytes=16",
		"counter=counter_id@0:u32,flags@4:u32,value@8:u64",
		"scope.1=process:id=process_root_domain_handle:parent=0",
		"scope.2=shard:id=nonzero:parent=process_root_domain_handle",
		("scope.3=domain:id=valid_nonprocess_domain_handle:" +
			"parent=process_or_present_domain_handle"),
		("scope.4=class:id=class_index_0_to_45:direct=45:" +
			"parent=process_root_domain_handle"),
		"directory_order=strict_lexicographic_scope_kind_scope_id",
		("domain_parent_graph=non_sparse_acyclic_forest_terminating_at_" +
			"process_root_domain_handle"),
		"counter_order=strict_counter_id",
		"records_layout=tightly_packed_in_directory_order",
		"reserved_and_flags=zero",
		"provider_digest=memory_runtime_v2_full_provider_digest",
		"accounting=total_bytes_exact+counter_record_count_exact+one_process_scope",
	}
	for _, spec := range MemoryTelemetryV3CounterSpecs() {
		rows = append(rows, "counter."+strconv.FormatUint(uint64(spec.ID), 10)+
			"="+spec.Name)
	}
	return sha256.Sum256([]byte(strings.Join(append(rows, ""), "\n")))
}

func DecodeMemoryTelemetryV3Header(data []byte) (MemoryTelemetryV3Header, error) {
	var header MemoryTelemetryV3Header
	if len(data) < MemoryRuntimeTelemetryHeaderBytesV3 {
		return header, fmt.Errorf("memory telemetry v3 header is truncated")
	}
	copy(header.Magic[:], data[MemoryTelemetryV3HeaderMagicOffset:])
	header.Version = binary.LittleEndian.Uint16(
		data[MemoryTelemetryV3HeaderVersionOffset:],
	)
	header.HeaderBytes = binary.LittleEndian.Uint16(
		data[MemoryTelemetryV3HeaderBytesOffset:],
	)
	header.Endian = data[MemoryTelemetryV3HeaderEndianOffset]
	header.PointerBytes = data[MemoryTelemetryV3HeaderPointerBytesOffset]
	header.DirectoryEntryBytes = binary.LittleEndian.Uint16(
		data[MemoryTelemetryV3HeaderDirectoryEntryBytesOffset:],
	)
	header.TotalBytes = binary.LittleEndian.Uint64(
		data[MemoryTelemetryV3HeaderTotalBytesOffset:],
	)
	header.SnapshotSequence = binary.LittleEndian.Uint64(
		data[MemoryTelemetryV3HeaderSnapshotSequenceOffset:],
	)
	header.DirectoryOffset = binary.LittleEndian.Uint64(
		data[MemoryTelemetryV3HeaderDirectoryOffset:],
	)
	header.DirectoryCount = binary.LittleEndian.Uint32(
		data[MemoryTelemetryV3HeaderDirectoryCountOffset:],
	)
	header.CounterRecordBytes = binary.LittleEndian.Uint16(
		data[MemoryTelemetryV3HeaderCounterRecordBytesOffset:],
	)
	header.Flags = binary.LittleEndian.Uint16(data[MemoryTelemetryV3HeaderFlagsOffset:])
	header.CounterRecordCount = binary.LittleEndian.Uint64(
		data[MemoryTelemetryV3HeaderCounterRecordCountOffset:],
	)
	copy(
		header.FullProviderDigest[:],
		data[MemoryTelemetryV3HeaderProviderDigestOffset:MemoryTelemetryV3HeaderReservedOffset],
	)
	header.Reserved = binary.LittleEndian.Uint64(
		data[MemoryTelemetryV3HeaderReservedOffset:],
	)
	return header, nil
}

func DecodeMemoryTelemetryV3DirectoryEntry(
	data []byte,
) (MemoryTelemetryV3DirectoryEntry, error) {
	var entry MemoryTelemetryV3DirectoryEntry
	if len(data) < MemoryRuntimeTelemetryDirectoryEntryBytesV3 {
		return entry, fmt.Errorf("memory telemetry v3 directory entry is truncated")
	}
	entry.ScopeKind = MemoryTelemetryV3ScopeKind(binary.LittleEndian.Uint16(
		data[MemoryTelemetryV3DirectoryScopeKindOffset:],
	))
	entry.Flags = binary.LittleEndian.Uint16(data[MemoryTelemetryV3DirectoryFlagsOffset:])
	entry.Reserved0 = binary.LittleEndian.Uint32(
		data[MemoryTelemetryV3DirectoryReserved0Offset:],
	)
	entry.ScopeID = binary.LittleEndian.Uint64(
		data[MemoryTelemetryV3DirectoryScopeIDOffset:],
	)
	entry.ParentScopeID = binary.LittleEndian.Uint64(
		data[MemoryTelemetryV3DirectoryParentScopeIDOffset:],
	)
	entry.RecordsOffset = binary.LittleEndian.Uint64(
		data[MemoryTelemetryV3DirectoryRecordsOffsetOffset:],
	)
	entry.RecordCount = binary.LittleEndian.Uint32(
		data[MemoryTelemetryV3DirectoryRecordCountOffset:],
	)
	entry.RecordBytes = binary.LittleEndian.Uint16(
		data[MemoryTelemetryV3DirectoryRecordBytesOffset:],
	)
	entry.Reserved1 = binary.LittleEndian.Uint16(
		data[MemoryTelemetryV3DirectoryReserved1Offset:],
	)
	return entry, nil
}

func DecodeMemoryTelemetryV3CounterRecord(
	data []byte,
) (MemoryTelemetryV3CounterRecord, error) {
	var record MemoryTelemetryV3CounterRecord
	if len(data) < MemoryRuntimeTelemetryCounterRecordBytesV3 {
		return record, fmt.Errorf("memory telemetry v3 counter record is truncated")
	}
	record.CounterID = MemoryTelemetryV3CounterID(binary.LittleEndian.Uint32(
		data[MemoryTelemetryV3CounterIDOffset:],
	))
	record.Flags = binary.LittleEndian.Uint32(data[MemoryTelemetryV3CounterFlagsOffset:])
	record.Value = binary.LittleEndian.Uint64(data[MemoryTelemetryV3CounterValueOffset:])
	return record, nil
}

func ValidateMemoryTelemetryV3Snapshot(data []byte) error {
	header, err := DecodeMemoryTelemetryV3Header(data)
	if err != nil {
		return err
	}
	if string(header.Magic[:]) != MemoryRuntimeTelemetryMagicV3 ||
		header.Version != MemoryRuntimeTelemetryVersionV3 ||
		header.HeaderBytes != MemoryRuntimeTelemetryHeaderBytesV3 ||
		header.Endian != MemoryRuntimeTelemetryEndianLittleV3 ||
		header.PointerBytes != MemoryRuntimeTelemetryPointerBytesV3 ||
		header.DirectoryEntryBytes != MemoryRuntimeTelemetryDirectoryEntryBytesV3 ||
		header.CounterRecordBytes != MemoryRuntimeTelemetryCounterRecordBytesV3 ||
		header.Flags != 0 || header.Reserved != 0 {
		return fmt.Errorf("memory telemetry v3 header contract mismatch")
	}
	if header.TotalBytes != uint64(len(data)) ||
		header.DirectoryOffset != MemoryRuntimeTelemetryHeaderBytesV3 {
		return fmt.Errorf("memory telemetry v3 total or directory offset mismatch")
	}
	if header.FullProviderDigest != MemoryRuntimeV2FullProviderDigest() {
		return fmt.Errorf("memory telemetry v3 provider digest mismatch")
	}
	directoryBytes := uint64(header.DirectoryCount) *
		MemoryRuntimeTelemetryDirectoryEntryBytesV3
	expectedRecordsOffset := header.DirectoryOffset + directoryBytes
	if expectedRecordsOffset > header.TotalBytes || header.DirectoryCount == 0 {
		return fmt.Errorf("memory telemetry v3 directory is out of bounds")
	}
	var recordCount uint64
	var processScopes int
	domainParents := make(map[uint64]uint64)
	previousScope := MemoryTelemetryV3ScopeInvalid
	var previousScopeID uint64
	havePreviousScope := false
	for index := uint32(0); index < header.DirectoryCount; index++ {
		offset := header.DirectoryOffset +
			uint64(index)*MemoryRuntimeTelemetryDirectoryEntryBytesV3
		entry, err := DecodeMemoryTelemetryV3DirectoryEntry(data[int(offset):])
		if err != nil {
			return err
		}
		if entry.ScopeKind < MemoryTelemetryV3ScopeProcess ||
			entry.ScopeKind > MemoryTelemetryV3ScopeClass ||
			entry.Flags != 0 ||
			entry.Reserved0 != 0 || entry.Reserved1 != 0 ||
			entry.RecordBytes != MemoryRuntimeTelemetryCounterRecordBytesV3 {
			return fmt.Errorf("memory telemetry v3 directory contract mismatch")
		}
		if havePreviousScope &&
			(entry.ScopeKind < previousScope ||
				(entry.ScopeKind == previousScope && entry.ScopeID <= previousScopeID)) {
			return fmt.Errorf("memory telemetry v3 scope order or identity mismatch")
		}
		previousScope = entry.ScopeKind
		previousScopeID = entry.ScopeID
		havePreviousScope = true
		switch entry.ScopeKind {
		case MemoryTelemetryV3ScopeProcess:
			processScopes++
			if entry.ScopeID != MemoryProcessRootDomainHandleV2 ||
				entry.ParentScopeID != 0 {
				return fmt.Errorf("memory telemetry v3 process scope mismatch")
			}
		case MemoryTelemetryV3ScopeShard:
			if entry.ScopeID == 0 ||
				entry.ParentScopeID != MemoryProcessRootDomainHandleV2 {
				return fmt.Errorf("memory telemetry v3 shard scope mismatch")
			}
		case MemoryTelemetryV3ScopeDomain:
			if _, _, err := UnpackMemoryDomainHandleV2(entry.ScopeID); err != nil ||
				entry.ScopeID == MemoryProcessRootDomainHandleV2 {
				return fmt.Errorf("memory telemetry v3 domain scope mismatch")
			}
			if _, _, err := UnpackMemoryDomainHandleV2(entry.ParentScopeID); err != nil ||
				entry.ScopeID == entry.ParentScopeID {
				return fmt.Errorf("memory telemetry v3 domain parent mismatch")
			}
			domainParents[entry.ScopeID] = entry.ParentScopeID
		case MemoryTelemetryV3ScopeClass:
			if entry.ScopeID >= MemoryTelemetryV3ClassScopeCount ||
				entry.ParentScopeID != MemoryProcessRootDomainHandleV2 {
				return fmt.Errorf("memory telemetry v3 class scope mismatch")
			}
		}
		if entry.RecordsOffset != expectedRecordsOffset {
			return fmt.Errorf("memory telemetry v3 records are not canonical")
		}
		entryBytes := uint64(entry.RecordCount) *
			MemoryRuntimeTelemetryCounterRecordBytesV3
		if entryBytes > header.TotalBytes-entry.RecordsOffset {
			return fmt.Errorf("memory telemetry v3 records are out of bounds")
		}
		previousCounter := MemoryTelemetryV3CounterInvalid
		for recordIndex := uint32(0); recordIndex < entry.RecordCount; recordIndex++ {
			recordOffset := entry.RecordsOffset +
				uint64(recordIndex)*MemoryRuntimeTelemetryCounterRecordBytesV3
			record, err := DecodeMemoryTelemetryV3CounterRecord(data[int(recordOffset):])
			if err != nil {
				return err
			}
			if record.CounterID <= previousCounter ||
				record.CounterID > MemoryTelemetryV3CounterTaskLogicalPayloadBytes ||
				record.Flags != 0 {
				return fmt.Errorf("memory telemetry v3 counter contract mismatch")
			}
			previousCounter = record.CounterID
		}
		recordCount += uint64(entry.RecordCount)
		expectedRecordsOffset += entryBytes
	}
	if err := validateMemoryTelemetryV3DomainForest(domainParents); err != nil {
		return err
	}
	if processScopes != 1 || recordCount != header.CounterRecordCount ||
		expectedRecordsOffset != header.TotalBytes {
		return fmt.Errorf("memory telemetry v3 record accounting mismatch")
	}
	return nil
}

func validateMemoryTelemetryV3DomainForest(parents map[uint64]uint64) error {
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
				return fmt.Errorf("memory telemetry v3 domain parent cycle")
			case domainRooted:
				current = MemoryProcessRootDomainHandleV2
				continue
			}
			parent, ok := parents[current]
			if !ok {
				return fmt.Errorf("memory telemetry v3 domain parent is absent")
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

const (
	MemoryAllocationRecordV2PayloadOffset     = 0
	MemoryAllocationRecordV2TokenOffset       = 8
	MemoryAllocationRecordV2UsableBytesOffset = 16
	MemoryAllocationRecordV2Size              = 24
	MemoryAllocationRecordV2Alignment         = 8
)

type MemoryAllocationRecordV2 struct {
	PayloadPtr  uint64
	Token       uint64
	UsableBytes uint64
}

const (
	MemoryMoveEntryV2PointerOffset      = 0
	MemoryMoveEntryV2TokenOffset        = 8
	MemoryMoveEntryV2SourceDomainOffset = 16
	MemoryMoveEntryV2Size               = 24
	MemoryMoveEntryV2Alignment          = 8
)

type MemoryMoveEntryV2 struct {
	Pointer              uint64
	Token                uint64
	ExpectedSourceDomain uint64
}

func PackMemoryAllocationTokenV2(epoch, generation uint32) (uint64, error) {
	if epoch == 0 || generation == 0 {
		return 0, fmt.Errorf("memory runtime v2 token halves must be nonzero")
	}
	return uint64(epoch)<<32 | uint64(generation), nil
}

func UnpackMemoryAllocationTokenV2(token uint64) (uint32, uint32, error) {
	epoch := uint32(token >> 32)
	generation := uint32(token)
	if epoch == 0 || generation == 0 {
		return 0, 0, fmt.Errorf("memory runtime v2 token is zero or malformed")
	}
	return epoch, generation, nil
}

func ValidateMemoryAllocationIdentityV2(pointer, token uint64) error {
	if pointer == 0 && token == 0 {
		return nil
	}
	if pointer == 0 || token == 0 {
		return fmt.Errorf("memory runtime v2 allocation identity is malformed")
	}
	_, _, err := UnpackMemoryAllocationTokenV2(token)
	return err
}

func NextMemoryAllocationGenerationV2(current uint32) (uint32, bool) {
	return nextMemoryRuntimeV2Epoch(current)
}

func NextMemorySpanOrExtentEpochV2(current uint32) (uint32, bool) {
	return nextMemoryRuntimeV2Epoch(current)
}

func nextMemoryRuntimeV2Epoch(current uint32) (uint32, bool) {
	if current == 0 || current == math.MaxUint32 {
		return 0, false
	}
	return current + 1, true
}

type MemoryDomainKindV2 uint64

const (
	MemoryDomainInvalidV2 MemoryDomainKindV2 = iota
	MemoryDomainProcessV2
	MemoryDomainTaskV2
	MemoryDomainActorV2
	MemoryDomainIslandV2
	MemoryDomainRequestV2
	MemoryDomainExternalV2
)

type MemoryDomainOwnerKindV2 uint64

const (
	MemoryDomainOwnerInvalidV2 MemoryDomainOwnerKindV2 = iota
	MemoryDomainOwnerProcessV2
	MemoryDomainOwnerTaskV2
	MemoryDomainOwnerActorV2
	MemoryDomainOwnerRequestV2
	MemoryDomainOwnerIslandV2
	MemoryDomainOwnerRuntimeV2
)

const MemoryDomainUnlimitedBudgetV2 uint64 = math.MaxUint64

const MemoryProcessRootDomainHandleV2 uint64 = 0x0000000100000001

// MemoryProcessRootAllocatorAuthorityV1 is the first nonwrapping generation
// in allocator-authority slot one. Domain and authority handles are separate
// namespaces even though their initial process-root wire values are equal.
const MemoryProcessRootAllocatorAuthorityV1 uint64 = 0x0000000100000001

func PackMemoryDomainHandleV2(epoch, index uint32) (uint64, error) {
	if epoch == 0 || index == 0 {
		return 0, fmt.Errorf("memory runtime v2 domain handle halves must be nonzero")
	}
	return uint64(epoch)<<32 | uint64(index), nil
}

func UnpackMemoryDomainHandleV2(handle uint64) (uint32, uint32, error) {
	epoch := uint32(handle >> 32)
	index := uint32(handle)
	if epoch == 0 || index == 0 {
		return 0, 0, fmt.Errorf("memory runtime v2 domain handle is zero or malformed")
	}
	return epoch, index, nil
}

func NextMemoryDomainEpochV2(current uint32) (uint32, bool) {
	return nextMemoryRuntimeV2Epoch(current)
}

type MemoryWorkerAttachModeV2 uint64

const (
	MemoryWorkerAttachInvalidV2 MemoryWorkerAttachModeV2 = iota
	MemoryWorkerAttachCurrentMainV2
	MemoryWorkerAttachPrepareCloneV2
	MemoryWorkerAttachActivateCloneV2
)

type MemoryWorkerDetachModeV2 uint64

const (
	MemoryWorkerDetachInvalidV2 MemoryWorkerDetachModeV2 = iota
	MemoryWorkerDetachCurrentV2
	MemoryWorkerDetachAbortPreparedV2
)

type MemoryTransferKindV2 uint64

const (
	MemoryTransferInvalidV2 MemoryTransferKindV2 = iota
	MemoryTransferActorMessageV2
	MemoryTransferTaskPayloadV2
	MemoryTransferTaskResultV2
)

type MemoryAllocateFlagsV2 uint64

const MemoryAllocateFlagsNoneV2 MemoryAllocateFlagsV2 = 0

const (
	WorkerSpanHeapV2Alignment       uint64 = 16
	WorkerSpanHeapV2SmallSpanBytes  uint64 = 64 * 1024
	WorkerSpanHeapV2MediumSpanBytes uint64 = 256 * 1024
	WorkerSpanHeapV2SmallMaxBytes   uint64 = 4096
	WorkerSpanHeapV2SpanMaxBytes    uint64 = 32768
)

var workerSpanHeapV2SizeClasses = [...]uint64{
	16, 20, 24, 28, 32, 40, 48, 56, 64, 80, 96, 112, 128,
	160, 192, 224, 256, 320, 384, 448, 512, 640, 768, 896,
	1024, 1280, 1536, 1792, 2048, 2560, 3072, 3584, 4096,
	5120, 6144, 7168, 8192, 10240, 12288, 14336, 16384,
	20480, 24576, 28672, 32768,
}

func WorkerSpanHeapV2SizeClasses() []uint64 {
	return append([]uint64(nil), workerSpanHeapV2SizeClasses[:]...)
}

type MemoryAllocationClassKindV2 uint8

const (
	MemoryAllocationClassEmptyV2 MemoryAllocationClassKindV2 = iota
	MemoryAllocationClassSmallSpanV2
	MemoryAllocationClassMediumSpanV2
	MemoryAllocationClassDirectV2
)

type MemoryAllocationClassV2 struct {
	Kind        MemoryAllocationClassKindV2
	UsableBytes uint64
	SpanBytes   uint64
	ClassIndex  int
}

func MemoryAllocationClassForRequestV2(
	requested uint64,
) (MemoryAllocationClassV2, MemoryRuntimeV2StatusCode) {
	if requested == 0 {
		return MemoryAllocationClassV2{ClassIndex: -1}, MemoryRuntimeV2StatusOK
	}
	for index, sizeClass := range workerSpanHeapV2SizeClasses {
		if requested > sizeClass {
			continue
		}
		spanBytes := WorkerSpanHeapV2SmallSpanBytes
		kind := MemoryAllocationClassSmallSpanV2
		if sizeClass > WorkerSpanHeapV2SmallMaxBytes {
			spanBytes = WorkerSpanHeapV2MediumSpanBytes
			kind = MemoryAllocationClassMediumSpanV2
		}
		return MemoryAllocationClassV2{
			Kind:        kind,
			UsableBytes: sizeClass,
			SpanBytes:   spanBytes,
			ClassIndex:  index,
		}, MemoryRuntimeV2StatusOK
	}
	if requested > uint64(math.MaxInt64) ||
		requested > uint64(math.MaxInt64)-(WorkerSpanHeapV2Alignment-1) {
		return MemoryAllocationClassV2{ClassIndex: -1},
			MemoryRuntimeV2StatusSizeOverflow
	}
	usable := (requested + WorkerSpanHeapV2Alignment - 1) &
		^(WorkerSpanHeapV2Alignment - 1)
	if usable > uint64(math.MaxInt64) {
		return MemoryAllocationClassV2{ClassIndex: -1},
			MemoryRuntimeV2StatusSizeOverflow
	}
	return MemoryAllocationClassV2{
		Kind:        MemoryAllocationClassDirectV2,
		UsableBytes: usable,
		ClassIndex:  -1,
	}, MemoryRuntimeV2StatusOK
}

func ValidateMemoryAllocationAlignmentV2(
	alignment uint64,
) MemoryRuntimeV2StatusCode {
	if alignment == 0 || alignment > WorkerSpanHeapV2Alignment ||
		alignment&(alignment-1) != 0 {
		return MemoryRuntimeV2StatusUnsupportedAlignment
	}
	return MemoryRuntimeV2StatusOK
}

func ValidateMemoryAllocationSizeV2(requested uint64) MemoryRuntimeV2StatusCode {
	_, status := MemoryAllocationClassForRequestV2(requested)
	return status
}

func ValidateMemoryAllocationRequestV2(
	requested uint64,
	alignment uint64,
) (MemoryAllocationClassV2, MemoryRuntimeV2StatusCode) {
	if status := ValidateMemoryAllocationAlignmentV2(alignment); status != MemoryRuntimeV2StatusOK {
		return MemoryAllocationClassV2{ClassIndex: -1}, status
	}
	return MemoryAllocationClassForRequestV2(requested)
}

type MemoryRuntimeV2FatalDiagnostic struct {
	Code string
	Slug string
}

const MemoryRuntimeV2FatalExitCode uint64 = 70
const MemoryRuntimeV2FatalRawWriteFD uint64 = 2
const MemoryRuntimeV2FatalMessagePrefix = "tetra: fatal memory "

func MemoryRuntimeV2FatalDiagnostics() []MemoryRuntimeV2FatalDiagnostic {
	return []MemoryRuntimeV2FatalDiagnostic{
		{Code: "MEMRT2001", Slug: "foreign_pointer"},
		{Code: "MEMRT2002", Slug: "offset_pointer"},
		{Code: "MEMRT2003", Slug: "zero_or_malformed_token"},
		{Code: "MEMRT2004", Slug: "stale_span_or_extent_epoch"},
		{Code: "MEMRT2005", Slug: "allocation_generation_mismatch"},
		{Code: "MEMRT2006", Slug: "double_drop_or_invalid_block_state"},
		{Code: "MEMRT2007", Slug: "drop_domain_mismatch"},
		{Code: "MEMRT2008", Slug: "page_map_or_metadata_corruption"},
	}
}

func MemoryRuntimeV2FatalMessage(code string) (string, bool) {
	for _, diagnostic := range MemoryRuntimeV2FatalDiagnostics() {
		if diagnostic.Code == code {
			return MemoryRuntimeV2FatalMessagePrefix + diagnostic.Code + " " +
				diagnostic.Slug + "\n", true
		}
	}
	return "", false
}
