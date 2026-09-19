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

// MemoryRuntimeV2FullProviderSchema is the successor full-provider contract
// schema: the live aggregate binds the six v1 rows, the twelve v2 rows, the
// status ABI digest and the lifecycle-binding digest exactly like the
// generated MemrtSuccessorFullProviderDigestV3.
const MemoryRuntimeV2FullProviderSchema = MemrtSuccessorFullProviderSchemaV3
const MemoryRuntimeV2Module = MemoryRuntimeV1Module
const MemoryRuntimeTelemetrySchemaV4 = "tetra.runtime.memory.v4"

const (
	MemoryRuntimeInitV2Symbol         = "__tetra_memory_init_v2"
	MemoryRuntimeShutdownV2Symbol     = "__tetra_memory_shutdown_v2"
	MemoryRuntimeWorkerAttachV2Symbol = "__tetra_memory_worker_attach_v2"
	MemoryRuntimeWorkerDetachV2Symbol = "__tetra_memory_worker_detach_v2"
	MemoryRuntimeAllocateV2Symbol     = "__tetra_memory_allocate_v2"
	MemoryRuntimeDropBeginV2Symbol    = "__tetra_memory_drop_begin_v2"
	MemoryRuntimeDropFinishV2Symbol   = "__tetra_memory_drop_finish_v2"
	MemoryRuntimeDomainOpenV2Symbol   = "__tetra_memory_domain_open_v2"
	MemoryRuntimeDomainMoveV2Symbol   = "__tetra_memory_domain_move_v2"
	MemoryRuntimeDomainCloseV2Symbol  = "__tetra_memory_domain_close_v2"
	MemoryRuntimeTrimV2Symbol         = "__tetra_memory_trim_v2"

	// MemoryRuntimeFreezeTeardownPlanV5Symbol is the full Memory provider's
	// private freeze transaction. It is the one freeze helper a lifecycle
	// coordinator calls, so the producer that places the provider and the
	// producer that emits the coordinator's call site name it from here.
	MemoryRuntimeFreezeTeardownPlanV5Symbol = "__tetra_memrt_freeze_teardown_plan_v5"
	MemoryRuntimeTelemetrySnapshotV2Symbol  = "__tetra_memory_telemetry_snapshot_v2"
)

// MemoryRuntimeV2ExitCoordinatorSymbol is the hidden standalone exit
// coordinator exported by the linux-x64 provider object and called exactly
// once by the generated process entry after the main worker detached: final
// trim, ACTIVE_NONE1 -> QUIESCING_COORDINATOR1, freeze transaction, freeze
// coordinator, plan-driven shutdown and post-root seal (SysV, no arguments,
// rax = packed MemrtStatusV2). Any non-OK stage is fatal70.
const MemoryRuntimeV2ExitCoordinatorSymbol = "__tetra_memrt_exit_coordinator_v1"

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
	rows := []MemoryRuntimeV2SymbolContract{
		{
			// The live provider implements the successor init contract:
			// init(out16) writes the exact process (domain, authority) pair.
			Name: MemoryRuntimeInitV2Symbol, ParamSlots: 1, ReturnSlots: 1,
			Semantics: memrtSuccessorSemanticsV3(MemoryRuntimeInitV2Symbol),
		},
		{
			// shutdown is the plan-driven teardown entered exactly once from
			// FROZEN_COORDINATOR1 by the generated exit coordinator.
			Name: MemoryRuntimeShutdownV2Symbol, ParamSlots: 0, ReturnSlots: 1,
			Semantics: memrtSuccessorSemanticsV3(MemoryRuntimeShutdownV2Symbol),
		},
		{
			// worker_attach requires the ACTIVE same-ordinal process authority
			// before any TLS or registry mutation.
			Name:       MemoryRuntimeWorkerAttachV2Symbol,
			ParamSlots: 5, ReturnSlots: 2,
			Semantics: memrtSuccessorSemanticsV3(MemoryRuntimeWorkerAttachV2Symbol),
		},
		{
			Name:       MemoryRuntimeWorkerDetachV2Symbol,
			ParamSlots: 2, ReturnSlots: 1,
			Semantics: memrtSuccessorSemanticsV3(MemoryRuntimeWorkerDetachV2Symbol),
		},
		{
			// allocate(requested,alignment,domain,allocator_authority,out40).
			Name: MemoryRuntimeAllocateV2Symbol, ParamSlots: 5, ReturnSlots: 1,
			Semantics: memrtSuccessorSemanticsV3(MemoryRuntimeAllocateV2Symbol),
		},
		{
			// drop_begin(ptr,token,expected_domain,expected_authority).
			Name: MemoryRuntimeDropBeginV2Symbol, ParamSlots: 4, ReturnSlots: 1,
			Semantics: memrtSuccessorSemanticsV3(MemoryRuntimeDropBeginV2Symbol),
		},
		{
			// drop_finish(ptr,token,expected_domain,expected_authority).
			Name: MemoryRuntimeDropFinishV2Symbol, ParamSlots: 4, ReturnSlots: 1,
			Semantics: memrtSuccessorSemanticsV3(MemoryRuntimeDropFinishV2Symbol),
		},
		{
			// domain_open(parent_domain,parent_authority,kind,owner_kind,
			// owner_handle,owner_generation,budget,out16) resolves the exact
			// typed owner through the directory and writes the child pair.
			Name: MemoryRuntimeDomainOpenV2Symbol, ParamSlots: 8, ReturnSlots: 1,
			Semantics: memrtSuccessorSemanticsV3(MemoryRuntimeDomainOpenV2Symbol),
		},
		{
			// domain_move(entries32,count,destination_domain,
			// destination_authority,transfer_kind,logical_bytes,flags).
			Name: MemoryRuntimeDomainMoveV2Symbol, ParamSlots: 7, ReturnSlots: 1,
			Semantics: memrtSuccessorSemanticsV3(MemoryRuntimeDomainMoveV2Symbol),
		},
		{
			// domain_close(domain,authority,owner_kind,owner_handle,
			// owner_generation) authenticates the pair and the typed owner.
			Name: MemoryRuntimeDomainCloseV2Symbol, ParamSlots: 5, ReturnSlots: 1,
			Semantics: memrtSuccessorSemanticsV3(MemoryRuntimeDomainCloseV2Symbol),
		},
		{
			Name: MemoryRuntimeTrimV2Symbol, ParamSlots: 0, ReturnSlots: 1,
			Semantics: memrtSuccessorSemanticsV3(MemoryRuntimeTrimV2Symbol),
		},
		{
			Name: MemoryRuntimeTelemetrySnapshotV2Symbol, ParamSlots: 3, ReturnSlots: 2,
			Semantics: memrtSuccessorSemanticsV3(MemoryRuntimeTelemetrySnapshotV2Symbol),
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
		"status_abi_sha256=" + MemrtSuccessorStatusABISHA256V2,
		"lifecycle_binding_sha256=" + MemrtSuccessorLifecycleBindingSHA256V1,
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

// MemoryTelemetryV4BudgetMode carries the immutable budget identity of a
// directory row: the process scope is UNLIMITED with zero bytes, a domain
// scope is FINITE with its exact slot budget (zero included), and shard or
// class scopes carry NA with zero bytes.
type MemoryTelemetryV4BudgetMode uint8

const (
	MemoryTelemetryV4BudgetNA MemoryTelemetryV4BudgetMode = iota
	MemoryTelemetryV4BudgetFinite
	MemoryTelemetryV4BudgetUnlimited
)

const (
	MemoryTelemetryV4CounterIDOffset    = 0
	MemoryTelemetryV4CounterFlagsOffset = 4
	MemoryTelemetryV4CounterValueOffset = 8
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

// Every scope carries the shared counters 1..30 exactly once in id order;
// the process scope additionally carries the process-only debug Island
// governor counters 31..36.
const (
	MemoryTelemetryV4SharedCounterCount  = 30
	MemoryTelemetryV4ProcessCounterCount = 36
)

// MemoryTelemetryV4ScopeCounterCount returns the exact counter record count
// the wire requires for a directory row of the given scope kind.
func MemoryTelemetryV4ScopeCounterCount(kind MemoryTelemetryV4ScopeKind) uint32 {
	if kind == MemoryTelemetryV4ScopeProcess {
		return MemoryTelemetryV4ProcessCounterCount
	}
	return MemoryTelemetryV4SharedCounterCount
}

type MemoryTelemetryV4CounterRecord struct {
	CounterID MemoryTelemetryV4CounterID
	Flags     uint32
	Value     uint64
}

type MemoryTelemetryV4CounterSpec struct {
	ID   MemoryTelemetryV4CounterID
	Name string
}

func MemoryTelemetryV4CounterSpecs() []MemoryTelemetryV4CounterSpec {
	return []MemoryTelemetryV4CounterSpec{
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
}

func MemoryTelemetryV4CounterIDs() []MemoryTelemetryV4CounterID {
	specs := MemoryTelemetryV4CounterSpecs()
	out := make([]MemoryTelemetryV4CounterID, 0, len(specs))
	for _, spec := range specs {
		out = append(out, spec.ID)
	}
	return out
}

// MemoryRuntimeTelemetryWireDigestV4 hashes the exact LF-terminated
// tetra.runtime.memory.v4 wire preimage published by
// docs/architecture/execution_kernel_memrt_binding_v1.md.
func MemoryRuntimeTelemetryWireDigestV4() [32]byte {
	rows := []string{
		"schema=" + MemoryRuntimeTelemetrySchemaV4,
		"byte_order=little",
		"magic_hex=5445544d454d3400",
		"version=4",
		"pointer_bytes=8",
		"header_bytes=96",
		("header=magic@0:bytes8,version@8:u16,header_bytes@10:u16," +
			"endian@12:u8,pointer_bytes@13:u8,directory_entry_bytes@14:u16," +
			"total_bytes@16:u64,snapshot_sequence@24:u64," +
			"directory_offset@32:u64,directory_count@40:u32," +
			"counter_record_bytes@44:u16,flags@46:u16," +
			"counter_record_count@48:u64,full_provider_digest@56:bytes32," +
			"reserved@88:u64"),
		"directory_bytes=48",
		("directory=scope_kind@0:u16,flags@2:u16,reserved0@4:u32," +
			"scope_id@8:u64,parent_scope_id@16:u64,records_offset@24:u64," +
			"record_count@32:u32,record_bytes@36:u16,budget_mode@38:u8," +
			"reserved1@39:u8,budget_bytes@40:u64"),
		"budget_mode.0=NA",
		"budget_mode.1=FINITE",
		"budget_mode.2=UNLIMITED",
		("budget_scope=process:UNLIMITED:0|" +
			"domain:FINITE:exact_slot_budget_including_zero|shard_or_class:NA:0"),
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
		"counter_set=process_exact_1_to_36|shard_domain_class_exact_1_to_30",
		"counter_scope=31_to_36_process_only",
		"records_layout=tightly_packed_in_directory_order",
		"reserved_and_flags=zero",
		"provider_digest=memory_runtime_v2_full_provider_digest",
		"accounting=total_bytes_exact+counter_record_count_exact+one_process_scope",
	}
	for _, spec := range MemoryTelemetryV4CounterSpecs() {
		rows = append(rows, "counter."+strconv.FormatUint(uint64(spec.ID), 10)+
			"="+spec.Name)
	}
	return sha256.Sum256([]byte(strings.Join(append(rows, ""), "\n")))
}

func DecodeMemoryTelemetryV4Header(data []byte) (MemoryTelemetryV4Header, error) {
	var header MemoryTelemetryV4Header
	if len(data) < MemoryRuntimeTelemetryHeaderBytesV4 {
		return header, fmt.Errorf("memory telemetry v4 header is truncated")
	}
	copy(header.Magic[:], data[MemoryTelemetryV4HeaderMagicOffset:])
	header.Version = binary.LittleEndian.Uint16(
		data[MemoryTelemetryV4HeaderVersionOffset:],
	)
	header.HeaderBytes = binary.LittleEndian.Uint16(
		data[MemoryTelemetryV4HeaderBytesOffset:],
	)
	header.Endian = data[MemoryTelemetryV4HeaderEndianOffset]
	header.PointerBytes = data[MemoryTelemetryV4HeaderPointerBytesOffset]
	header.DirectoryEntryBytes = binary.LittleEndian.Uint16(
		data[MemoryTelemetryV4HeaderDirectoryEntryBytesOffset:],
	)
	header.TotalBytes = binary.LittleEndian.Uint64(
		data[MemoryTelemetryV4HeaderTotalBytesOffset:],
	)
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
	header.Reserved = binary.LittleEndian.Uint64(
		data[MemoryTelemetryV4HeaderReservedOffset:],
	)
	return header, nil
}

func DecodeMemoryTelemetryV4DirectoryEntry(
	data []byte,
) (MemoryTelemetryV4DirectoryEntry, error) {
	var entry MemoryTelemetryV4DirectoryEntry
	if len(data) < MemoryRuntimeTelemetryDirectoryEntryBytesV4 {
		return entry, fmt.Errorf("memory telemetry v4 directory entry is truncated")
	}
	entry.ScopeKind = MemoryTelemetryV4ScopeKind(binary.LittleEndian.Uint16(
		data[MemoryTelemetryV4DirectoryScopeKindOffset:],
	))
	entry.Flags = binary.LittleEndian.Uint16(data[MemoryTelemetryV4DirectoryFlagsOffset:])
	entry.Reserved0 = binary.LittleEndian.Uint32(
		data[MemoryTelemetryV4DirectoryReserved0Offset:],
	)
	entry.ScopeID = binary.LittleEndian.Uint64(
		data[MemoryTelemetryV4DirectoryScopeIDOffset:],
	)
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
	entry.BudgetMode = MemoryTelemetryV4BudgetMode(
		data[MemoryTelemetryV4DirectoryBudgetModeOffset],
	)
	entry.Reserved1 = data[MemoryTelemetryV4DirectoryReserved1Offset]
	entry.BudgetBytes = binary.LittleEndian.Uint64(
		data[MemoryTelemetryV4DirectoryBudgetBytesOffset:],
	)
	return entry, nil
}

func DecodeMemoryTelemetryV4CounterRecord(
	data []byte,
) (MemoryTelemetryV4CounterRecord, error) {
	var record MemoryTelemetryV4CounterRecord
	if len(data) < MemoryRuntimeTelemetryCounterRecordBytesV4 {
		return record, fmt.Errorf("memory telemetry v4 counter record is truncated")
	}
	record.CounterID = MemoryTelemetryV4CounterID(binary.LittleEndian.Uint32(
		data[MemoryTelemetryV4CounterIDOffset:],
	))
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
	directoryBytes := uint64(header.DirectoryCount) *
		MemoryRuntimeTelemetryDirectoryEntryBytesV4
	expectedRecordsOffset := header.DirectoryOffset + directoryBytes
	if expectedRecordsOffset > header.TotalBytes || header.DirectoryCount == 0 {
		return fmt.Errorf("memory telemetry v4 directory is out of bounds")
	}
	var recordCount uint64
	var processScopes int
	domainParents := make(map[uint64]uint64)
	previousScope := MemoryTelemetryV4ScopeInvalid
	var previousScopeID uint64
	havePreviousScope := false
	for index := uint32(0); index < header.DirectoryCount; index++ {
		offset := header.DirectoryOffset +
			uint64(index)*MemoryRuntimeTelemetryDirectoryEntryBytesV4
		entry, err := DecodeMemoryTelemetryV4DirectoryEntry(data[int(offset):])
		if err != nil {
			return err
		}
		if entry.ScopeKind < MemoryTelemetryV4ScopeProcess ||
			entry.ScopeKind > MemoryTelemetryV4ScopeClass ||
			entry.Flags != 0 ||
			entry.Reserved0 != 0 || entry.Reserved1 != 0 ||
			entry.RecordBytes != MemoryRuntimeTelemetryCounterRecordBytesV4 {
			return fmt.Errorf("memory telemetry v4 directory contract mismatch")
		}
		if havePreviousScope &&
			(entry.ScopeKind < previousScope ||
				(entry.ScopeKind == previousScope && entry.ScopeID <= previousScopeID)) {
			return fmt.Errorf("memory telemetry v4 scope order or identity mismatch")
		}
		previousScope = entry.ScopeKind
		previousScopeID = entry.ScopeID
		havePreviousScope = true
		if err := validateMemoryTelemetryV4Budget(entry); err != nil {
			return err
		}
		switch entry.ScopeKind {
		case MemoryTelemetryV4ScopeProcess:
			processScopes++
			if entry.ScopeID != MemoryProcessRootDomainHandleV2 ||
				entry.ParentScopeID != 0 {
				return fmt.Errorf("memory telemetry v4 process scope mismatch")
			}
		case MemoryTelemetryV4ScopeShard:
			if entry.ScopeID == 0 ||
				entry.ParentScopeID != MemoryProcessRootDomainHandleV2 {
				return fmt.Errorf("memory telemetry v4 shard scope mismatch")
			}
		case MemoryTelemetryV4ScopeDomain:
			if _, _, err := UnpackMemoryDomainHandleV2(entry.ScopeID); err != nil ||
				entry.ScopeID == MemoryProcessRootDomainHandleV2 {
				return fmt.Errorf("memory telemetry v4 domain scope mismatch")
			}
			if _, _, err := UnpackMemoryDomainHandleV2(entry.ParentScopeID); err != nil ||
				entry.ScopeID == entry.ParentScopeID {
				return fmt.Errorf("memory telemetry v4 domain parent mismatch")
			}
			domainParents[entry.ScopeID] = entry.ParentScopeID
		case MemoryTelemetryV4ScopeClass:
			if entry.ScopeID >= MemoryTelemetryV4ClassScopeCount ||
				entry.ParentScopeID != MemoryProcessRootDomainHandleV2 {
				return fmt.Errorf("memory telemetry v4 class scope mismatch")
			}
		}
		if entry.RecordsOffset != expectedRecordsOffset {
			return fmt.Errorf("memory telemetry v4 records are not canonical")
		}
		entryBytes := uint64(entry.RecordCount) *
			MemoryRuntimeTelemetryCounterRecordBytesV4
		if entryBytes > header.TotalBytes-entry.RecordsOffset {
			return fmt.Errorf("memory telemetry v4 records are out of bounds")
		}
		if entry.RecordCount != MemoryTelemetryV4ScopeCounterCount(entry.ScopeKind) {
			return fmt.Errorf("memory telemetry v4 counter set mismatch")
		}
		for recordIndex := uint32(0); recordIndex < entry.RecordCount; recordIndex++ {
			recordOffset := entry.RecordsOffset +
				uint64(recordIndex)*MemoryRuntimeTelemetryCounterRecordBytesV4
			record, err := DecodeMemoryTelemetryV4CounterRecord(data[int(recordOffset):])
			if err != nil {
				return err
			}
			if record.CounterID != MemoryTelemetryV4CounterID(recordIndex+1) ||
				record.Flags != 0 {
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

func validateMemoryTelemetryV4Budget(entry MemoryTelemetryV4DirectoryEntry) error {
	switch entry.ScopeKind {
	case MemoryTelemetryV4ScopeProcess:
		if entry.BudgetMode != MemoryTelemetryV4BudgetUnlimited || entry.BudgetBytes != 0 {
			return fmt.Errorf("memory telemetry v4 process budget mismatch")
		}
	case MemoryTelemetryV4ScopeDomain:
		if entry.BudgetMode != MemoryTelemetryV4BudgetFinite {
			return fmt.Errorf("memory telemetry v4 domain budget mismatch")
		}
	default:
		if entry.BudgetMode != MemoryTelemetryV4BudgetNA || entry.BudgetBytes != 0 {
			return fmt.Errorf("memory telemetry v4 scope budget mismatch")
		}
	}
	return nil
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

// MemoryAllocationRecordV2 is the successor MemoryRawAllocationV1 out40
// record: the allocate provider writes the payload identity plus the exact
// (domain, allocator_authority) pair the allocation is bound to.
const (
	MemoryAllocationRecordV2PayloadOffset     = MemoryRawAllocationPayloadOffsetV1
	MemoryAllocationRecordV2TokenOffset       = MemoryRawAllocationTokenOffsetV1
	MemoryAllocationRecordV2UsableBytesOffset = MemoryRawAllocationUsableOffsetV1
	MemoryAllocationRecordV2DomainOffset      = MemoryRawAllocationDomainOffsetV1
	MemoryAllocationRecordV2AuthorityOffset   = MemoryRawAllocationAuthorityOffsetV1
	MemoryAllocationRecordV2Size              = MemoryRawAllocationBytesV1
	MemoryAllocationRecordV2Alignment         = MemoryValueAlignmentV1
)

type MemoryAllocationRecordV2 struct {
	PayloadPtr         uint64
	Token              uint64
	UsableBytes        uint64
	DomainHandle       uint64
	AllocatorAuthority uint64
}

// MemoryRuntimeV2ProcessBindingSymbol names the generated accessor that the
// memory runtime v2 entry object exports. It returns the exact init out16
// pair as (domain_handle, allocator_authority) in (rax, rdx) so owned-slice
// code in other objects allocates and drops with the process binding.
const MemoryRuntimeV2ProcessBindingSymbol = "__tetra_memrt_process_binding_v1"

// memrtSuccessorSemanticsV3 returns the generated successor semantics for a
// live symbol whose provider already implements that successor contract.
func memrtSuccessorSemanticsV3(name string) string {
	for _, contract := range memrtSuccessorSymbolContractsV3 {
		if contract.Name == name {
			return contract.Semantics
		}
	}
	panic("memory runtime v2 successor contract is absent for " + name)
}

// DomainMoveEntryV2 from tetra.memory.domain-owner-layout.v1: every entry
// names the exact ACTIVE source pair of the allocation it moves.
const (
	MemoryMoveEntryV2PointerOffset         = 0
	MemoryMoveEntryV2TokenOffset           = 8
	MemoryMoveEntryV2SourceDomainOffset    = 16
	MemoryMoveEntryV2SourceAuthorityOffset = 24
	MemoryMoveEntryV2Size                  = 32
	MemoryMoveEntryV2Alignment             = 8
)

type MemoryMoveEntryV2 struct {
	Pointer         uint64
	Token           uint64
	SourceDomain    uint64
	SourceAuthority uint64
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
	MemoryDomainSurfaceRenderV2
	MemoryDomainSurfaceTextV2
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
	MemoryDomainOwnerSurfaceRenderV2
	MemoryDomainOwnerSurfaceTextV2
)

const MemoryDomainUnlimitedBudgetV2 uint64 = math.MaxUint64

// Fixed typed budgets from tetra.memory.domain-owner-layout.v1: the caller
// cannot choose a budget; domain_open rejects any other value before it
// reserves a slot. Runtime roots are keyed by the closed runtime owner
// handle (1..5).
const (
	MemoryDomainBudgetTaskV2          uint64 = 16777216
	MemoryDomainBudgetActorV2         uint64 = 8650752
	MemoryDomainBudgetRequestV2       uint64 = 1048576
	MemoryDomainBudgetSurfaceRenderV2 uint64 = 176160768
	MemoryDomainBudgetSurfaceTextV2   uint64 = 100663296
	MemoryDomainProcessLiveCapV2      uint64 = 4294967296

	MemoryRuntimeOwnerKernelExecutionRootV2   uint64 = 1
	MemoryRuntimeOwnerSurfaceRuntimeRootV2    uint64 = 2
	MemoryRuntimeOwnerActorRuntimeRootV2      uint64 = 3
	MemoryRuntimeOwnerActorNetworkBrokerV2    uint64 = 4
	MemoryRuntimeOwnerSupervisorFactoryRootV2 uint64 = 5
)

// MemoryDomainRuntimeRootBudgetV2 returns the exact budget of a runtime root
// domain owned by the closed runtime owner handle, or false for any other
// handle.
func MemoryDomainRuntimeRootBudgetV2(ownerHandle uint64) (uint64, bool) {
	switch ownerHandle {
	case MemoryRuntimeOwnerKernelExecutionRootV2:
		return 67108864, true
	case MemoryRuntimeOwnerSurfaceRuntimeRootV2:
		return 268435456, true
	case MemoryRuntimeOwnerActorRuntimeRootV2:
		return 536870912, true
	case MemoryRuntimeOwnerActorNetworkBrokerV2:
		return 268435456, true
	case MemoryRuntimeOwnerSupervisorFactoryRootV2:
		return 536870912, true
	}
	return 0, false
}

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

const MemoryRuntimeV2WorkerFSRestoreFatalDiagnosticCode = "MEMRT2009"
const MemoryRuntimeV2WorkerFSRestoreFatalDiagnosticSlug = "worker_tls_fs_restore_failure"
const MemoryRuntimeV2WorkerFSRestoreFatalMessage = MemoryRuntimeV2FatalMessagePrefix +
	MemoryRuntimeV2WorkerFSRestoreFatalDiagnosticCode + " " +
	MemoryRuntimeV2WorkerFSRestoreFatalDiagnosticSlug + "\n"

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
		{Code: "MEMRT2015", Slug: "drop_authority_mismatch"},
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

// Worker rollback diagnostics are separate from the generic allocation/drop
// fatal catalog because they are emitted only after ACTIVE TLS publication.
func MemoryRuntimeV2WorkerFatalDiagnostics() []MemoryRuntimeV2FatalDiagnostic {
	return []MemoryRuntimeV2FatalDiagnostic{
		{
			Code: MemoryRuntimeV2WorkerFSRestoreFatalDiagnosticCode,
			Slug: MemoryRuntimeV2WorkerFSRestoreFatalDiagnosticSlug,
		},
	}
}

func MemoryRuntimeV2WorkerFatalMessage(code string) (string, bool) {
	for _, diagnostic := range MemoryRuntimeV2WorkerFatalDiagnostics() {
		if diagnostic.Code == code {
			return MemoryRuntimeV2FatalMessagePrefix + diagnostic.Code + " " +
				diagnostic.Slug + "\n", true
		}
	}
	return "", false
}

// Lifecycle authority diagnostics are emitted by the entry gate of every v2
// extension symbol when the hidden lifecycle control word carries a tuple no
// caller may observe: wrong reserved bits, writer or generation, or a state
// that forbids the entry (tetra.memrt.lifecycle-binding.v1 fatal70).
const MemoryRuntimeV2LifecycleAuthorityFatalDiagnosticCode = "MEMRT2010"
const MemoryRuntimeV2LifecycleAuthorityFatalDiagnosticSlug = "lifecycle_authority_control_violation"
const MemoryRuntimeV2LifecycleAuthorityFatalMessage = MemoryRuntimeV2FatalMessagePrefix +
	MemoryRuntimeV2LifecycleAuthorityFatalDiagnosticCode + " " +
	MemoryRuntimeV2LifecycleAuthorityFatalDiagnosticSlug + "\n"

// MemoryRuntimeV2LifecycleFreezeFatalDiagnosticCode is raised by the hidden
// freeze transaction when its preflight, authentication, plan population,
// mprotect or receipt step fails (tetra.memrt.lifecycle-binding.v1
// freeze_transaction_order: any mismatch is fatal70 without rollback).
const MemoryRuntimeV2LifecycleFreezeFatalDiagnosticCode = "MEMRT2011"
const MemoryRuntimeV2LifecycleFreezeFatalDiagnosticSlug = "lifecycle_freeze_transaction_violation"
const MemoryRuntimeV2LifecycleFreezeFatalMessage = MemoryRuntimeV2FatalMessagePrefix +
	MemoryRuntimeV2LifecycleFreezeFatalDiagnosticCode + " " +
	MemoryRuntimeV2LifecycleFreezeFatalDiagnosticSlug + "\n"

// MemoryRuntimeV2LifecycleCoordinatorFatalDiagnosticCode is raised by the
// hidden standalone freeze coordinator (FREEZING to FROZEN): receipt replay,
// freeze set, external plan, evidence seal or progress publication failed.
const MemoryRuntimeV2LifecycleCoordinatorFatalDiagnosticCode = "MEMRT2012"
const MemoryRuntimeV2LifecycleCoordinatorFatalDiagnosticSlug = "lifecycle_freeze_" +
	"coordinator_violation"
const MemoryRuntimeV2LifecycleCoordinatorFatalMessage = MemoryRuntimeV2FatalMessagePrefix +
	MemoryRuntimeV2LifecycleCoordinatorFatalDiagnosticCode + " " +
	MemoryRuntimeV2LifecycleCoordinatorFatalDiagnosticSlug + "\n"

// MemoryRuntimeV2LifecycleTeardownFatalDiagnosticCode is raised by the
// plan-driven shutdown (FROZEN_COORDINATOR1 to ROOT_GONE_COORDINATOR1):
// reentry, plan or manifest authentication, root state, retry budget,
// deadline or the terminal control transitions failed.
const MemoryRuntimeV2LifecycleTeardownFatalDiagnosticCode = "MEMRT2013"
const MemoryRuntimeV2LifecycleTeardownFatalDiagnosticSlug = "lifecycle_teardown_plan_violation"
const MemoryRuntimeV2LifecycleTeardownFatalMessage = MemoryRuntimeV2FatalMessagePrefix +
	MemoryRuntimeV2LifecycleTeardownFatalDiagnosticCode + " " +
	MemoryRuntimeV2LifecycleTeardownFatalDiagnosticSlug + "\n"

// MemoryRuntimeV2LifecycleSealFatalDiagnosticCode is raised by the hidden
// standalone post-root coordinator (ROOT_GONE to SEALED): reentry, terminal
// state authentication, progress publication, snapshot mismatch, the control
// page mprotect or the post-seal rehash failed.
const MemoryRuntimeV2LifecycleSealFatalDiagnosticCode = "MEMRT2014"
const MemoryRuntimeV2LifecycleSealFatalDiagnosticSlug = "lifecycle_control_seal_violation"
const MemoryRuntimeV2LifecycleSealFatalMessage = MemoryRuntimeV2FatalMessagePrefix +
	MemoryRuntimeV2LifecycleSealFatalDiagnosticCode + " " +
	MemoryRuntimeV2LifecycleSealFatalDiagnosticSlug + "\n"

// MemoryRuntimeV2LifecycleExitFatalDiagnosticCode is raised by the hidden
// standalone exit coordinator when the authority is not ACTIVE_NONE1 at
// entry, the final trim is not OK with detail 0, the quiesce CAS is lost or
// any lifecycle stage returns a non-OK status (tetra.memrt.lifecycle-binding.v1
// final_memory_trim: failure is fatal70 before unsafe use, never trim again).
const MemoryRuntimeV2LifecycleExitFatalDiagnosticCode = "MEMRT2019"
const MemoryRuntimeV2LifecycleExitFatalDiagnosticSlug = "lifecycle_exit_coordinator_violation"
const MemoryRuntimeV2LifecycleExitFatalMessage = MemoryRuntimeV2FatalMessagePrefix +
	MemoryRuntimeV2LifecycleExitFatalDiagnosticCode + " " +
	MemoryRuntimeV2LifecycleExitFatalDiagnosticSlug + "\n"

// MemoryRuntimeV2DomainCloseOwnerFatalDiagnosticCode is raised by domain_close
// when the caller names a pair or typed owner that is not the one recorded
// for an issued domain: wrong authority, owner kind, owner handle or owner
// generation, or a typed-owner row that disagrees with the arguments
// (tetra.memory.domain-owner-layout.v1 close_mismatch fatal_70).
const MemoryRuntimeV2DomainCloseOwnerFatalDiagnosticCode = "MEMRT2016"
const MemoryRuntimeV2DomainCloseOwnerFatalDiagnosticSlug = "domain_close_owner_mismatch"
const MemoryRuntimeV2DomainCloseOwnerFatalMessage = MemoryRuntimeV2FatalMessagePrefix +
	MemoryRuntimeV2DomainCloseOwnerFatalDiagnosticCode + " " +
	MemoryRuntimeV2DomainCloseOwnerFatalDiagnosticSlug + "\n"

// MemoryRuntimeV2DomainCloseAccountingFatalDiagnosticCode is raised by
// domain_close when the release decrement of the parent child count, the
// root nonprocess count or the arena live count would underflow, or when
// the parent identity recorded at open no longer matches
// (tetra.memory.domain-owner-layout.v1 close_counts fatal_70).
const MemoryRuntimeV2DomainCloseAccountingFatalDiagnosticCode = "MEMRT2017"
const MemoryRuntimeV2DomainCloseAccountingFatalDiagnosticSlug = "domain_close_" +
	"accounting_violation"
const MemoryRuntimeV2DomainCloseAccountingFatalMessage = MemoryRuntimeV2FatalMessagePrefix +
	MemoryRuntimeV2DomainCloseAccountingFatalDiagnosticCode + " " +
	MemoryRuntimeV2DomainCloseAccountingFatalDiagnosticSlug + "\n"

// MemoryRuntimeV2DomainDirectoryFatalDiagnosticCode is raised when a domain
// entry releases a typed-owner directory operation it does not hold: the
// directory is not ACTIVE or its operation count is already zero
// (tetra.memory.domain-owner-layout.v1 directory_operation fatal_70).
const MemoryRuntimeV2DomainDirectoryFatalDiagnosticCode = "MEMRT2018"
const MemoryRuntimeV2DomainDirectoryFatalDiagnosticSlug = "domain_directory_" +
	"operation_violation"
const MemoryRuntimeV2DomainDirectoryFatalMessage = MemoryRuntimeV2FatalMessagePrefix +
	MemoryRuntimeV2DomainDirectoryFatalDiagnosticCode + " " +
	MemoryRuntimeV2DomainDirectoryFatalDiagnosticSlug + "\n"

func MemoryRuntimeV2DomainFatalDiagnostics() []MemoryRuntimeV2FatalDiagnostic {
	return []MemoryRuntimeV2FatalDiagnostic{
		{
			Code: MemoryRuntimeV2DomainCloseOwnerFatalDiagnosticCode,
			Slug: MemoryRuntimeV2DomainCloseOwnerFatalDiagnosticSlug,
		},
		{
			Code: MemoryRuntimeV2DomainCloseAccountingFatalDiagnosticCode,
			Slug: MemoryRuntimeV2DomainCloseAccountingFatalDiagnosticSlug,
		},
		{
			Code: MemoryRuntimeV2DomainDirectoryFatalDiagnosticCode,
			Slug: MemoryRuntimeV2DomainDirectoryFatalDiagnosticSlug,
		},
	}
}

func MemoryRuntimeV2DomainFatalMessage(code string) (string, bool) {
	for _, diagnostic := range MemoryRuntimeV2DomainFatalDiagnostics() {
		if diagnostic.Code == code {
			return MemoryRuntimeV2FatalMessagePrefix + diagnostic.Code + " " +
				diagnostic.Slug + "\n", true
		}
	}
	return "", false
}

func MemoryRuntimeV2LifecycleFatalDiagnostics() []MemoryRuntimeV2FatalDiagnostic {
	return []MemoryRuntimeV2FatalDiagnostic{
		{
			Code: MemoryRuntimeV2LifecycleAuthorityFatalDiagnosticCode,
			Slug: MemoryRuntimeV2LifecycleAuthorityFatalDiagnosticSlug,
		},
		{
			Code: MemoryRuntimeV2LifecycleFreezeFatalDiagnosticCode,
			Slug: MemoryRuntimeV2LifecycleFreezeFatalDiagnosticSlug,
		},
		{
			Code: MemoryRuntimeV2LifecycleCoordinatorFatalDiagnosticCode,
			Slug: MemoryRuntimeV2LifecycleCoordinatorFatalDiagnosticSlug,
		},
		{
			Code: MemoryRuntimeV2LifecycleTeardownFatalDiagnosticCode,
			Slug: MemoryRuntimeV2LifecycleTeardownFatalDiagnosticSlug,
		},
		{
			Code: MemoryRuntimeV2LifecycleSealFatalDiagnosticCode,
			Slug: MemoryRuntimeV2LifecycleSealFatalDiagnosticSlug,
		},
		{
			Code: MemoryRuntimeV2LifecycleExitFatalDiagnosticCode,
			Slug: MemoryRuntimeV2LifecycleExitFatalDiagnosticSlug,
		},
	}
}

func MemoryRuntimeV2LifecycleFatalMessage(code string) (string, bool) {
	for _, diagnostic := range MemoryRuntimeV2LifecycleFatalDiagnostics() {
		if diagnostic.Code == code {
			return MemoryRuntimeV2FatalMessagePrefix + diagnostic.Code + " " +
				diagnostic.Slug + "\n", true
		}
	}
	return "", false
}

// Successor contract table.

// Leaf schemas of the successor layout documents that the runtime binds to.
const (
	MemrtSuccessorAllocatorAuthorityLayoutSchemaV1 = "tetra.memrt.allocator-authority-layout.v1"
	MemrtSuccessorDomainBindingSchemaV1            = "tetra.memory.domain-binding.v1"
	MemrtSuccessorDomainOwnerLayoutSchemaV1        = "tetra.memory.domain-owner-layout.v1"
	MemrtSuccessorTypedOwnerDirectorySchemaV2      = "tetra.memrt.typed-owner-directory-layout.v2"
	MemrtSuccessorProcessRootLayoutSchemaV2        = "tetra.memrt.process-root-layout.v2"
	MemrtSuccessorLifecycleBindingSchemaV1         = "tetra.memrt.lifecycle-binding.v1"
	MemrtSuccessorStatusABISchemaV2                = "tetra.memrt.status-abi.v2"
)

//
// The generated file memory_runtime_v2_contract_gen.go carries the frozen
// successor Memory runtime contract (full-provider v3, status ABI v2 and the
// lifecycle binding) derived from the execution-kernel authority document by
// two independent generators. The executable provider above still implements
// the earlier v2 symbol contracts; the successor table is authoritative for
// object selection checks, stale-object rejection and the layout constants the
// successor provider must honour. Nothing here activates the successor.

type MemrtSuccessorSymbolContractV3 struct {
	Ordinal     int
	Schema      string
	Name        string
	ParamSlots  int
	ReturnSlots int
	Semantics   string
	SHA256      string
}

type MemrtContractLeafV1 struct {
	Schema           string
	LeafSHA256       string
	ProjectionFile   string
	ProjectionSHA256 string
	ProjectionBytes  int
	Lines            int
}

type MemrtStatusCodeV2 struct {
	Code uint32
	Name string
}

type MemrtContractRecordV1 struct {
	Leaf  string
	Name  string
	Size  int
	Align int
}

type MemrtContractFieldV1 struct {
	Leaf   string
	Record string
	Offset int
	Name   string
	Type   string
	Rest   string
}

type MemrtContractEnumV1 struct {
	Leaf  string
	Group string
	Name  string
	Value int
}

func MemrtSuccessorSymbolContractsV3() []MemrtSuccessorSymbolContractV3 {
	return append([]MemrtSuccessorSymbolContractV3(nil), memrtSuccessorSymbolContractsV3...)
}

func MemrtSuccessorContractLeavesV3() []MemrtContractLeafV1 {
	return append([]MemrtContractLeafV1(nil), memrtSuccessorContractLeavesV3...)
}

func MemrtSuccessorStatusCodesV2() []MemrtStatusCodeV2 {
	return append([]MemrtStatusCodeV2(nil), memrtSuccessorStatusCodesV2...)
}

func MemrtSuccessorRecordsV3() []MemrtContractRecordV1 {
	return append([]MemrtContractRecordV1(nil), memrtSuccessorRecordsV3...)
}

func MemrtSuccessorFieldsV3() []MemrtContractFieldV1 {
	return append([]MemrtContractFieldV1(nil), memrtSuccessorFieldsV3...)
}

func MemrtSuccessorEnumsV3() []MemrtContractEnumV1 {
	return append([]MemrtContractEnumV1(nil), memrtSuccessorEnumsV3...)
}

// MemrtSuccessorProviderOrderV3 returns the eighteen provider symbol names in
// their frozen order: the six v1 prefix symbols then the twelve v2 extension
// symbols.
func MemrtSuccessorProviderOrderV3() []string {
	out := make([]string, 0, len(memrtSuccessorSymbolContractsV3))
	for _, contract := range memrtSuccessorSymbolContractsV3 {
		out = append(out, contract.Name)
	}
	return out
}

// MemrtSuccessorSymbolContractV3ForName resolves one successor symbol.
func MemrtSuccessorSymbolContractV3ForName(name string) (MemrtSuccessorSymbolContractV3, bool) {
	for _, contract := range memrtSuccessorSymbolContractsV3 {
		if contract.Name == name {
			return contract, true
		}
	}
	return MemrtSuccessorSymbolContractV3{}, false
}

// MemrtSuccessorRecordV3 resolves one frozen record by leaf schema and name.
func MemrtSuccessorRecordV3(leaf, name string) (MemrtContractRecordV1, bool) {
	for _, record := range memrtSuccessorRecordsV3 {
		if record.Leaf == leaf && record.Name == name {
			return record, true
		}
	}
	return MemrtContractRecordV1{}, false
}

// MemrtSuccessorFieldV3 resolves one frozen field by leaf schema, record and
// field name. Top-level fields use an empty record.
func MemrtSuccessorFieldV3(leaf, record, name string) (MemrtContractFieldV1, bool) {
	for _, field := range memrtSuccessorFieldsV3 {
		if field.Leaf == leaf && field.Record == record && field.Name == name {
			return field, true
		}
	}
	return MemrtContractFieldV1{}, false
}

// MemrtSuccessorEnumV3 resolves one frozen enumeration value.
func MemrtSuccessorEnumV3(leaf, group, name string) (int, bool) {
	for _, enum := range memrtSuccessorEnumsV3 {
		if enum.Leaf == leaf && enum.Group == group && enum.Name == name {
			return enum.Value, true
		}
	}
	return 0, false
}

func memrtSuccessorSymbolDigest(contract MemrtSuccessorSymbolContractV3) [32]byte {
	canonical := strings.Join([]string{
		"schema=" + contract.Schema,
		"target=linux-x64",
		"module=" + MemoryRuntimeV2Module,
		"name=" + contract.Name,
		"param_slots=" + strconv.Itoa(contract.ParamSlots),
		"return_slots=" + strconv.Itoa(contract.ReturnSlots),
		"semantics=" + contract.Semantics,
		"",
	}, "\n")
	return sha256.Sum256([]byte(canonical))
}

// MemrtSuccessorFullProviderDigestV3 recomputes the full-provider v3 aggregate
// digest from the generated symbol table. It must equal
// MemrtSuccessorFullProviderSHA256V3.
func MemrtSuccessorFullProviderDigestV3() [32]byte {
	rows := []string{
		"schema=" + MemrtSuccessorFullProviderSchemaV3,
		"target=linux-x64",
		"module=" + MemoryRuntimeV2Module,
		"symbol_count=" + strconv.Itoa(len(memrtSuccessorSymbolContractsV3)),
		"status_abi_sha256=" + MemrtSuccessorStatusABISHA256V2,
		"lifecycle_binding_sha256=" + MemrtSuccessorLifecycleBindingSHA256V1,
	}
	for _, contract := range memrtSuccessorSymbolContractsV3 {
		rows = append(rows, "symbol="+contract.Name+"|sha256:"+contract.SHA256)
	}
	return sha256.Sum256([]byte(strings.Join(append(rows, ""), "\n")))
}

// ValidateMemrtSuccessorContractV3 proves the generated table is internally
// consistent: eighteen symbols in the frozen six-plus-twelve order, every
// symbol digest recomputed from its seven fields, every v2 symbol bound to the
// lifecycle digest, and the aggregate digest equal to the frozen constant.
func ValidateMemrtSuccessorContractV3() error {
	contracts := memrtSuccessorSymbolContractsV3
	if len(contracts) != MemrtSuccessorFullProviderSymbolCountV3 {
		return fmt.Errorf("MEMRT1008 successor table has %d symbols, want %d",
			len(contracts), MemrtSuccessorFullProviderSymbolCountV3)
	}
	prefix := RequiredMemoryBackendSymbols()
	if len(prefix) != MemrtSuccessorProviderV1PrefixSymbolCountV3 {
		return fmt.Errorf("MEMRT1008 v1 prefix has %d symbols, want %d",
			len(prefix), MemrtSuccessorProviderV1PrefixSymbolCountV3)
	}
	extension := RequiredMemoryRuntimeV2Symbols()
	if len(extension) != MemrtSuccessorProviderV2ExtensionSymbolCountV3 {
		return fmt.Errorf("MEMRT1008 v2 extension has %d symbols, want %d",
			len(extension), MemrtSuccessorProviderV2ExtensionSymbolCountV3)
	}
	seen := make(map[string]struct{}, len(contracts))
	for index, contract := range contracts {
		if contract.Ordinal != index+1 {
			return fmt.Errorf("MEMRT1008 successor symbol %q ordinal %d, want %d",
				contract.Name, contract.Ordinal, index+1)
		}
		wantName := ""
		wantSchema := "tetra.memrt.symbol-contract.v1"
		if index < len(prefix) {
			wantName = prefix[index]
		} else {
			wantName = extension[index-len(prefix)]
			wantSchema = MemoryRuntimeV2ContractSchema
		}
		if contract.Name != wantName || contract.Schema != wantSchema {
			return fmt.Errorf("MEMRT1008 successor symbol %d is %q/%q, want %q/%q",
				index+1, contract.Name, contract.Schema, wantName, wantSchema)
		}
		if _, duplicate := seen[contract.Name]; duplicate {
			return fmt.Errorf("MEMRT1008 duplicate successor symbol %q", contract.Name)
		}
		seen[contract.Name] = struct{}{}
		if index >= len(prefix) {
			lifecycle := "lifecycle=sha256:" + MemrtSuccessorLifecycleBindingSHA256V1 + ";"
			if !strings.HasPrefix(contract.Semantics, lifecycle) {
				return fmt.Errorf("MEMRT1008 successor symbol %q is not lifecycle-bound",
					contract.Name)
			}
		}
		digest := memrtSuccessorSymbolDigest(contract)
		if hex.EncodeToString(digest[:]) != contract.SHA256 {
			return fmt.Errorf("MEMRT1008 successor symbol %q digest mismatch", contract.Name)
		}
	}
	aggregate := MemrtSuccessorFullProviderDigestV3()
	if hex.EncodeToString(aggregate[:]) != MemrtSuccessorFullProviderSHA256V3 {
		return fmt.Errorf("MEMRT1008 successor full-provider digest mismatch")
	}
	if len(memrtSuccessorStatusCodesV2) != int(MemoryRuntimeV2StatusOSError)+1 {
		return fmt.Errorf("MEMRT1008 successor status ABI has %d codes, want %d",
			len(memrtSuccessorStatusCodesV2), int(MemoryRuntimeV2StatusOSError)+1)
	}
	for index, code := range memrtSuccessorStatusCodesV2 {
		if int(code.Code) != index {
			return fmt.Errorf("MEMRT1008 successor status code %q out of order", code.Name)
		}
	}
	return nil
}

// MemrtLiveProviderSuccessorDriftV3 reports every live v2 symbol contract
// whose digest differs from the successor table. An empty result means the
// executable provider already implements the successor contract.
func MemrtLiveProviderSuccessorDriftV3() []string {
	var drift []string
	for _, contract := range memoryRuntimeV2SymbolContracts {
		successor, ok := MemrtSuccessorSymbolContractV3ForName(contract.Name)
		if !ok {
			drift = append(drift, contract.Name+": missing from successor table")
			continue
		}
		if hex.EncodeToString(contract.Digest[:]) != successor.SHA256 {
			drift = append(drift, contract.Name+": live digest differs from successor")
		}
	}
	live := MemoryRuntimeV2FullProviderDigest()
	if hex.EncodeToString(live[:]) != MemrtSuccessorFullProviderSHA256V3 {
		drift = append(drift, "full provider: live digest differs from successor")
	}
	return drift
}
