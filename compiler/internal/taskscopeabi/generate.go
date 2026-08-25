// Command taskscopeabi generates the structured-scope ABI contracts.
//
//go:generate go run ./generate.go
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	actorSourceSelectorV1   = "schema=tetra.actor.language.source-api.v1"
	actorPhysicalSelectorV1 = "schema=tetra.actor.language.physical-abi.v1"
	structuredSelectorV1    = "schema=tetra.actor.structured-scope.physical-abi.v1"
	transferSelectorV1      = "schema=tetra.actor.task-result-transfer-plan.v1"
	kernelSelectorV1        = "tetra.exec.layout.v1"
	objectSelectorV1        = "schema=tetra.tobj.object-contract-registry-schema.v1"

	actorSourcePreimageSHA256V1 = "fef7f0078340c658d53312ce1fbc96fe" +
		"48bfb09e9e1fc390f6ca85d04cf41301"
	actorPhysicalPreimageSHA256V1 = "e070852f92905ade5bfc98712c18fa64" +
		"1eec2ebafd4d55c34d3255726428eb24"
	structuredAuthoredSHA256V1 = "3a887690bf41c20123d46afec8f1dfdf" +
		"10dc9885705dbbe63a28d6233d077c7d"
	structuredActiveSHA256V1 = "09bf882f9b35f6001fa138e33b21ab97" +
		"54c8fd8f11ce827e20e6d47ade253736"
	transferPreimageSHA256V1 = "95c141978ce84dbd869dcfd70cbd4a3e" +
		"d28e6786d759e7e4e8890b832ebd0b20"
	kernelAuthoredSHA256V1 = "1ef6d8dda30c488d5e88339bba826836" +
		"8f541f5add95f67d6d86d71f503cd9f0"
	kernelActiveSHA256V1 = "6353d7d351ad72e2d3c3311867f9fa66" +
		"576feb880d777c402aa116b155a91aa2"
	objectPreimageSHA256V1 = "c846939b1700003f0730eeb9baf1a4db" +
		"15ebaefa5050eaba4da3519523a26997"
	actorSourceRuntimeSHA256V1 = "0fd516062ea487887cfbf2e5482d90b27" +
		"158c43478272b373cc4b391edb09bb9"

	structuredMappingBytesV1  = 46_153_728
	kernelBindingRowsV1       = 33_024
	kernelBindingBytesV1      = 2_113_536
	kernelDeadlineBytesV1     = 548_864
	completeFixedStateBytesV1 = 114_311_168
	dynamicStateBytesV1       = 422_559_744
)

type authorityInputsV1 struct {
	ActorLanguage   []byte
	StructuredScope []byte
	ExecutionKernel []byte
	ObjectContract  []byte
	DigestSuccessor []byte
}

type fieldSpecV1 struct {
	GoName string
	GoType string
	Name   string
	Offset uint64
	Size   uint64
	Type   string
}

type recordSpecV1 struct {
	Align  uint64
	Count  uint64
	Fields []fieldSpecV1
	GoName string
	Name   string
	Size   uint64
}

type artifactsV1 struct {
	CompletionBitmap []byte
	DescriptorIndex  []byte
	IOBinding        []byte
	IOBindingGo      []byte
	Membership       []byte
	ResultTransfer   []byte
	ScopeLayout      []byte
	ScopeLayoutGo    []byte
	SourceAPI        []byte
}

var structuredRecordSpecsV1 = []recordSpecV1{
	{
		Name: "scope_registry", GoName: "ActorScopeRegistryV1",
		Size: 4096, Align: 4096, Count: 1,
		Fields: []fieldSpecV1{
			{"Control", "atomic.Uint64", "control", 0, 8, "atomic_u64"},
			{"RuntimeRootGeneration", "uint64", "runtime_root_generation", 8, 8, "u64"},
			{"OwnerRowsBase", "uint64", "owner_rows_base", 16, 8, "u64"},
			{"ScopeRowsBase", "uint64", "scope_rows_base", 24, 8, "u64"},
			{"MembershipRowsBase", "uint64", "membership_rows_base", 32, 8, "u64"},
			{"CompletionIndexBase", "uint64", "completion_index_base", 40, 8, "u64"},
			{"MappingBytes", "uint64", "mapping_bytes", 48, 8, "u64=46153728"},
			{"RuntimeDomainHandle", "uint64", "runtime_domain_handle", 56, 8, "u64"},
			{"AllocatorAuthority", "uint64", "allocator_authority", 64, 8, "u64"},
			{"KernelBindingBase", "uint64", "kernel_binding_base", 72, 8, "u64"},
			{"KernelBindingBytes", "uint64", "kernel_binding_bytes", 80, 8, "u64=2113536"},
			{"DeadlineServiceBase", "uint64", "deadline_service_base", 88, 8, "u64"},
			{"DeadlineServiceBytes", "uint64", "deadline_service_bytes", 96, 8, "u64=548864"},
			{"OwnerCount", "uint32", "owner_count", 104, 4, "u32=4097"},
			{"ScopesPerOwner", "uint32", "scopes_per_owner", 108, 4, "u32=32"},
			{"ScopeRowCount", "uint32", "scope_row_count", 112, 4, "u32=131104"},
			{"OwnerRowBytes", "uint32", "owner_row_bytes", 116, 4, "u32=256"},
			{"ScopeRowBytes", "uint32", "scope_row_bytes", 120, 4, "u32=320"},
			{"MembershipCount", "uint32", "membership_count", 124, 4, "u32=4096"},
			{"MembershipRowBytes", "uint32", "membership_row_bytes", 128, 4, "u32=192"},
			{"CompletionRowBytes", "uint32", "completion_row_bytes", 132, 4, "u32=576"},
			{"MappingAlignment", "uint32", "mapping_alignment", 136, 4, "u32=4096"},
			{"ReservedZero0", "uint32", "reserved_zero0", 140, 4, "u32"},
			{"SourceAPIDigest", "[32]byte", "source_api_digest", 144, 32, "bytes32"},
			{"PhysicalLayoutDigest", "[32]byte", "physical_layout_digest", 176, 32, "bytes32"},
			{
				"ActorRuntimeBaseDigest", "[32]byte", "actor_runtime_base_digest",
				208, 32, "bytes32|byte_identical_to_actor_runtime_base_sha256",
			},
			{"KernelLayoutDigest", "[32]byte", "kernel_layout_digest", 240, 32, "bytes32"},
			{"MemoryProviderDigest", "[32]byte", "memory_provider_digest", 272, 32, "bytes32"},
			{"TransferPlanSchemaDigest", "[32]byte", "transfer_plan_schema_digest", 304, 32, "bytes32"},
			{"ReservedZero1", "[3760]byte", "reserved_zero1", 336, 3760, "bytes3760"},
		},
	},
	{
		Name: "scope_owner", GoName: "ActorScopeOwnerV1",
		Size: 256, Align: 64, Count: 4097,
		Fields: []fieldSpecV1{
			{"Control", "atomic.Uint64", "control", 0, 8, "atomic_u64"},
			{"OwnerIdentity", "uint64", "owner_identity", 8, 8, "u64_owner_ordinal_plus_one_1_to4097"},
			{"OwnerGeneration", "uint64", "owner_generation", 16, 8, "u64"},
			{"LiveScopeBitmap", "atomic.Uint64", "live_scope_bitmap", 24, 8, "atomic_u64"},
			{"RetiredScopeBitmap", "atomic.Uint64", "retired_scope_bitmap", 32, 8, "atomic_u64"},
			{"RootHeadLocalPlusOne", "uint32", "root_head_local_plus_one", 40, 4, "u32"},
			{"RootTailLocalPlusOne", "uint32", "root_tail_local_plus_one", 44, 4, "u32"},
			{"LiveScopeCount", "uint32", "live_scope_count", 48, 4, "u32"},
			{"LinkedTaskCount", "uint32", "linked_task_count", 52, 4, "u32"},
			{"PendingTaskEventCount", "atomic.Uint32", "pending_task_event_count", 56, 4, "atomic_u32"},
			{"WakeReasonBits", "atomic.Uint32", "wake_reason_bits", 60, 4, "atomic_u32"},
			{"CompletionScanWord", "uint32", "completion_scan_word", 64, 4, "u32"},
			{"CompletionScanBit", "uint32", "completion_scan_bit", 68, 4, "u32"},
			{"CleanupScopeCursor", "uint32", "cleanup_scope_cursor", 72, 4, "u32"},
			{"CleanupTurns", "uint32", "cleanup_turns", 76, 4, "u32"},
			{"CoordinatorWaitTargetPlusOne", "uint32", "coordinator_wait_target_plus_one", 80, 4, "u32"},
			{"CoordinatorWaitTargetKind", "uint32", "coordinator_wait_target_kind", 84, 4, "u32"},
			{
				"CoordinatorWaitTargetGeneration", "uint64",
				"coordinator_wait_target_generation", 88, 8, "u64",
			},
			{
				"CoordinatorWaitTargetWaiterGeneration", "uint64",
				"coordinator_wait_target_waiter_generation", 96, 8, "u64",
			},
			{
				"CoordinatorWaitTargetObservedEpoch", "uint64",
				"coordinator_wait_target_observed_epoch", 104, 8, "u64",
			},
			{"IssueSequence", "uint64", "issue_sequence", 112, 8, "u64"},
			{"OwnerKind", "uint32", "owner_kind", 120, 4, "u32"},
			{"CoordinatorReactorCount", "uint32", "coordinator_reactor_count", 124, 4, "u32"},
			{"CoordinatorBlockingCount", "uint32", "coordinator_blocking_count", 128, 4, "u32"},
			{"ReservedZero0", "uint32", "reserved_zero0", 132, 4, "u32"},
			{"DesiredDeadlineNS", "atomic.Uint64", "desired_deadline_ns", 136, 8, "atomic_u64"},
			{
				"DeadlineRequestGeneration", "atomic.Uint64",
				"deadline_request_generation", 144, 8, "atomic_u64",
			},
			{"DeadlineFiredGeneration", "atomic.Uint64", "deadline_fired_generation", 152, 8, "atomic_u64"},
			{"DeadlineFireEpoch", "atomic.Uint64", "deadline_fire_epoch", 160, 8, "atomic_u64"},
			{"CoordinatorWaitWord", "atomic.Uint64", "coordinator_wait_word", 168, 8, "atomic_u64"},
			{"CoordinatorWorkerHandle", "uint64", "coordinator_worker_handle", 176, 8, "u64"},
			{"CoordinatorObservedParkEpoch", "uint64", "coordinator_observed_park_epoch", 184, 8, "u64"},
			{"OwnerContractDigest", "[32]byte", "owner_contract_digest", 192, 32, "bytes32"},
			{"CleanupPhase", "uint32", "cleanup_phase", 224, 4, "u32"},
			{"DeadlineScanCursor", "uint32", "deadline_scan_cursor", 228, 4, "u32"},
			{"ReservedZero1", "[24]byte", "reserved_zero1", 232, 24, "bytes24"},
		},
	},
	{
		Name: "scope_row", GoName: "TaskScopeRowV1",
		Size: 320, Align: 64, Count: 131104,
		Fields: []fieldSpecV1{
			{"Control", "atomic.Uint64", "control", 0, 8, "atomic_u64"},
			{"ScopeGeneration", "uint64", "scope_generation", 8, 8, "u64"},
			{"Admission", "atomic.Uint64", "admission", 16, 8, "atomic_u64"},
			{"Depth", "uint32", "depth", 24, 4, "u32"},
			{"ImmutableFlags", "uint32", "immutable_flags", 28, 4, "u32"},
			{"SelfRef", "ScopeRefV1", "self_ref", 32, 16, "ScopeRefV1"},
			{"ParentRef", "ScopeRefV1", "parent_ref", 48, 16, "ScopeRefV1"},
			{"TreeRootRef", "ScopeRefV1", "tree_root_ref", 64, 16, "ScopeRefV1"},
			{"PrevSiblingRef", "ScopeRefV1", "prev_sibling_ref", 80, 16, "ScopeRefV1"},
			{"NextSiblingRef", "ScopeRefV1", "next_sibling_ref", 96, 16, "ScopeRefV1"},
			{"ChildHeadRef", "ScopeRefV1", "child_head_ref", 112, 16, "ScopeRefV1"},
			{"ChildTailRef", "ScopeRefV1", "child_tail_ref", 128, 16, "ScopeRefV1"},
			{"TaskHeadSlotPlusOne", "uint32", "task_head_slot_plus_one", 144, 4, "u32"},
			{"TaskTailSlotPlusOne", "uint32", "task_tail_slot_plus_one", 148, 4, "u32"},
			{"MemberTaskCount", "uint32", "member_task_count", 152, 4, "u32"},
			{"LiveTaskCount", "uint32", "live_task_count", 156, 4, "u32_owner_only"},
			{"DirectScopeCount", "uint32", "direct_scope_count", 160, 4, "u32"},
			{
				"TreeCreditWord", "atomic.Uint32", "tree_credit_word",
				164, 4, "atomic_u32_closed_bit31_count_low31",
			},
			{"ResultReservationCount", "uint32", "result_reservation_count", 168, 4, "u32"},
			{"InflightScopeIOCount", "uint32", "inflight_scope_io_count", 172, 4, "u32"},
			{"CompletionEpoch", "atomic.Uint64", "completion_epoch", 176, 8, "atomic_u64"},
			{"IssueSequence", "uint64", "issue_sequence", 184, 8, "u64"},
			{"DeadlineNS", "uint64", "deadline_ns", 192, 8, "u64"},
			{"DeadlineGeneration", "uint64", "deadline_generation", 200, 8, "u64"},
			{"CancelTaskCursor", "uint32", "cancel_task_cursor", 208, 4, "u32"},
			{"CancelScopeCursor", "uint32", "cancel_scope_cursor", 212, 4, "u32"},
			{"IOBindingHead", "uint64", "io_binding_head", 216, 8, "u64"},
			{"IOBindingTail", "uint64", "io_binding_tail", 224, 8, "u64"},
			{"IOBindingCursor", "uint64", "io_binding_cursor", 232, 8, "u64"},
			{"ChildPayloadReserved", "uint64", "child_payload_reserved", 240, 8, "u64"},
			{"ChildResultReserved", "uint64", "child_result_reserved", 248, 8, "u64"},
			{"IOPinnedBytes", "uint64", "io_pinned_bytes", 256, 8, "u64"},
			{"TerminalEpoch", "uint64", "terminal_epoch", 264, 8, "u64"},
			{"CleanupPhase", "uint32", "cleanup_phase", 272, 4, "u32"},
			{"CleanupTurns", "uint32", "cleanup_turns", 276, 4, "u32"},
			{"TraceID", "[16]byte", "trace_id", 280, 16, "bytes16"},
			{"TaskDomainCleanupCursor", "uint32", "task_domain_cleanup_cursor", 296, 4, "u32"},
			{"ReservedZero", "[20]byte", "reserved_zero", 300, 20, "bytes20"},
		},
	},
	{
		Name: "scope_membership", GoName: "TaskScopeMembershipV1",
		Size: 192, Align: 64, Count: 4096,
		Fields: []fieldSpecV1{
			{"Control", "atomic.Uint64", "control", 0, 8, "atomic_u64"},
			{"TaskGeneration", "uint64", "task_generation", 8, 8, "u64"},
			{"ParentScopeRef", "ScopeRefV1", "parent_scope_ref", 16, 16, "ScopeRefV1"},
			{"PrevTaskSlotPlusOne", "uint32", "prev_task_slot_plus_one", 32, 4, "u32"},
			{"NextTaskSlotPlusOne", "uint32", "next_task_slot_plus_one", 36, 4, "u32"},
			{"StructuredDepth", "uint32", "structured_depth", 40, 4, "u32"},
			{"ReservedZero0", "uint32", "reserved_zero0", 44, 4, "u32"},
			{"SpawnSequence", "uint64", "spawn_sequence", 48, 8, "u64"},
			{"CompletionEventEpoch", "uint64", "completion_event_epoch", 56, 8, "u64"},
			{"TaskPayloadReserved", "uint64", "task_payload_reserved", 64, 8, "u64"},
			{"TaskResultReserved", "uint64", "task_result_reserved", 72, 8, "u64"},
			{"TaskEntryDigest", "[32]byte", "task_entry_digest", 80, 32, "bytes32"},
			{"ResultDescriptorDigest", "[32]byte", "result_descriptor_digest", 112, 32, "bytes32"},
			{"TransferPlanDigest", "[32]byte", "transfer_plan_digest", 144, 32, "bytes32"},
			{"TreeRootRef", "ScopeRefV1", "tree_root_ref", 176, 16, "ScopeRefV1"},
		},
	},
	{
		Name: "completion_index", GoName: "TaskCompletionIndexV1",
		Size: 576, Align: 64, Count: 4097,
		Fields: []fieldSpecV1{
			{"OwnerGeneration", "uint64", "owner_generation", 0, 8, "u64"},
			{"ReadyEpoch", "atomic.Uint64", "ready_epoch", 8, 8, "atomic_u64"},
			{"ReadyBits", "[64]atomic.Uint64", "ready_bits", 16, 512, "atomic_u64[64]"},
			{"ReservedZero", "[48]byte", "reserved_zero", 528, 48, "bytes48"},
		},
	},
}

var kernelBindingSpecV1 = recordSpecV1{
	Name: "KernelScopeOperationBindingV1", GoName: "KernelScopeOperationBindingV1",
	Size: 64, Align: 64, Count: kernelBindingRowsV1,
	Fields: []fieldSpecV1{
		{"Control", "atomic.Uint64", "control", 0, 8, "atomic_u64"},
		{"DescriptorHandle", "uint64", "descriptor_handle", 8, 8, "u64"},
		{"OperationCookie", "uint64", "operation_cookie", 16, 8, "u64"},
		{"OwnerGeneration", "uint64", "owner_generation", 24, 8, "u64"},
		{"ScopeRef", "ScopeRefV1", "scope_ref", 32, 16, "ScopeRefV1"},
		{"PreviousHandle", "uint64", "prev_handle", 48, 8, "u64"},
		{"NextHandle", "uint64", "next_handle", 56, 8, "u64"},
	},
}

var requiredStructuredRowsV1 = []string{
	"ScopeRefV1|size=16|align=8|owner_major_row_ordinal_plus_one_u32_at0|" +
		"zero_u32_at4|generation_u64_at8",
	"mapping|registry_offset=0|owner_offset=4096|scope_offset=1052928",
	"mapping|membership_offset=43006208|completion_offset=43792640",
	"mapping|zero_tail_offset=46152512|zero_tail_bytes=1216|total=46153728",
	"limit|owners=4097|scopes_per_owner=32|scope_rows=131104|depth=32",
	"limit|result_plans=4095|result_entry_visits=1048320|sealed_R0_bytes=422559744",
	"task_terminal|event_axis0=LIVE_TERMINAL_PUBLISHING_EVENT_READY_EVENT_CONSUMING",
	"task_terminal|event_axis1=EVENT_OBSERVED_UNLINKING",
	"task_terminal|result_axis0=EMPTY_BUILDING_RESULT_READY_TRANSFER_PREPARING_JOIN_CLAIMED",
	"task_terminal|result_axis1=DROP_CLAIMED_CONSUMED",
	"scope_io_binding|reserve_receipt_revalidate_BINDING_fill_link_BOUND_then_submit",
	"scope_io_binding|descriptor_reuse_only_after_binding_FREE_or_RETIRED",
	"compatibility|global_8192_scope_pool=false|scope_waiter=false|WAIT_SCOPE=false",
	"compatibility|TaskScope_typed_E=false|detached_Task=false|scope_TLS=false",
}

func loadAuthorityInputsV1(root string) (authorityInputsV1, error) {
	read := func(relative string) ([]byte, error) {
		return os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
	}
	actorLanguage, err := read("docs/architecture/actor_language_api_v1.md")
	if err != nil {
		return authorityInputsV1{}, err
	}
	structured, err := read("docs/architecture/actor_structured_scope_v1.md")
	if err != nil {
		return authorityInputsV1{}, err
	}
	kernel, err := read("docs/architecture/execution_kernel_v1.md")
	if err != nil {
		return authorityInputsV1{}, err
	}
	objectContract, err := read("docs/architecture/object_contract_digest_table_v1.md")
	if err != nil {
		return authorityInputsV1{}, err
	}
	successor, err := read(
		"docs/architecture/shared_runtime_digest_cascade_authority_successor_v1.md",
	)
	if err != nil {
		return authorityInputsV1{}, err
	}
	return authorityInputsV1{
		ActorLanguage: actorLanguage, StructuredScope: structured,
		ExecutionKernel: kernel, ObjectContract: objectContract,
		DigestSuccessor: successor,
	}, nil
}

func generateArtifactsV1(input authorityInputsV1) (artifactsV1, error) {
	blocks, err := validateAuthorityInputsV1(input)
	if err != nil {
		return artifactsV1{}, err
	}
	scopeGo, err := generateScopeLayoutGoV1()
	if err != nil {
		return artifactsV1{}, err
	}
	ioGo, err := generateIOBindingGoV1()
	if err != nil {
		return artifactsV1{}, err
	}
	structuredRows := parseRowsV1(blocks.structured)
	kernelRows := parseRowsV1(blocks.kernel)
	actorSourceRows := parseRowsV1(blocks.actorSource)
	actorPhysicalRows := parseRowsV1(blocks.actorPhysical)
	objectRows := parseRowsV1(blocks.object)
	transferRows := parseRowsV1(blocks.transfer)

	records := make([]any, 0, len(structuredRecordSpecsV1))
	for _, spec := range structuredRecordSpecsV1 {
		records = append(records, recordContractV1(spec))
	}
	regions := structuredRegionsV1()
	scopeContract := map[string]any{
		"abi_version":                1,
		"active_contract_sha256":     structuredActiveSHA256V1,
		"authored_preimage_sha256":   structuredAuthoredSHA256V1,
		"complete_fixed_state_bytes": completeFixedStateBytesV1,
		"dynamic_state_bytes":        dynamicStateBytesV1,
		"mapping": map[string]any{
			"alignment_bytes": 4096,
			"bytes":           structuredMappingBytesV1,
			"regions":         regions,
		},
		"physical_rows":     structuredRows,
		"records":           records[:3],
		"schema":            "tetra.actor.task-scope-layout.v1",
		"source_api_sha256": actorSourceRuntimeSHA256V1,
		"target":            "linux-x64",
	}
	membershipContract := map[string]any{
		"active_contract_sha256": structuredActiveSHA256V1,
		"event_axis": []string{
			"LIVE", "TERMINAL_PUBLISHING", "EVENT_READY", "EVENT_CONSUMING",
			"EVENT_OBSERVED", "UNLINKING",
		},
		"record": recordContractV1(structuredRecordSpecsV1[3]),
		"result_axis": []string{
			"EMPTY", "BUILDING", "RESULT_READY", "TRANSFER_PREPARING",
			"JOIN_CLAIMED", "DROP_CLAIMED", "CONSUMED",
		},
		"rows": rowsWithPrefixesV1(structuredRows, []string{
			"scope_membership|", "membership_", "result_reservation|",
			"task_terminal|",
		}),
		"schema": "tetra.actor.task-scope-membership-layout.v1",
	}
	completionContract := map[string]any{
		"active_contract_sha256": structuredActiveSHA256V1,
		"record":                 recordContractV1(structuredRecordSpecsV1[4]),
		"rows":                   rowsWithPrefixesV1(structuredRows, []string{"completion_index|"}),
		"schema":                 "tetra.actor.task-scope-completion-bitmap-layout.v1",
		"task_bits_per_owner":    4096,
	}
	kernelRowsSelected := rowsWithPrefixesV1(kernelRows, []string{
		"ScopeRefV1|", "ScopeRefOwnerMajorInvariantV1|",
		"KernelScopeOperationBindingV1|", "KernelScopeBinding",
		"KernelDeadline",
	})
	ioContract := map[string]any{
		"active_kernel_layout_sha256":   kernelActiveSHA256V1,
		"authored_kernel_layout_sha256": kernelAuthoredSHA256V1,
		"binding_mapping_bytes":         kernelBindingBytesV1,
		"binding_record":                recordContractV1(kernelBindingSpecV1),
		"deadline_service_bytes":        kernelDeadlineBytesV1,
		"kernel_rows":                   kernelRowsSelected,
		"schema":                        "tetra.actor.task-scope-io-binding-layout.v1",
		"structured_contract_sha256":    structuredActiveSHA256V1,
	}
	descriptorContract := map[string]any{
		"binding_count":         kernelBindingRowsV1,
		"binding_mapping_bytes": kernelBindingBytesV1,
		"entries":               descriptorIndexEntriesV1(),
		"formula": []string{
			"reactor_descriptor_ordinal=0..32767 -> binding_row=ordinal",
			"blocking_descriptor_ordinal=0..255 -> binding_row=32768+ordinal",
		},
		"schema": "tetra.actor.task-scope-kernel-descriptor-index.v1",
	}
	callABIRows := rowsWithPrefixesV1(actorPhysicalRows, []string{
		"task_scope_ref|", "task_handle|", "task_scope_open_header|",
		"task_spawn_result_header|", "task_result_header|",
		"task_acquire_result_header|", "task_scope_state_header|",
		"TaskScope", "TaskSpawn", "TaskTerminal", "TaskCancel",
		"TaskTransfer", "TaskAcquire", "task_acquire_", "transfer_map|",
	})
	objectContractRows := rowsWithPrefixesV1(objectRows, []string{
		"kind|26=", "structured_scope_digest_source|",
		"requirement_bit|14=", "requirement_emit|STRUCTURED_SCOPE=",
		"bit_closure|STRUCTURED_SCOPE=", "required_row_projection|STRUCTURED_SCOPE=",
	})
	sourceContract := map[string]any{
		"call_abi_rows":                      callABIRows,
		"declared_runtime_source_api_sha256": actorSourceRuntimeSHA256V1,
		"object_contract_rows":               objectContractRows,
		"object_contract_sha256":             structuredActiveSHA256V1,
		"object_kind":                        26,
		"requirement_bit":                    14,
		"schema":                             "tetra.actor.task-scope-source-api.v1",
		"source_contract_preimage_sha256":    actorSourcePreimageSHA256V1,
		"source_rows":                        actorSourceRows,
	}
	transferFields, err := keyValueRowsV1(transferRows)
	if err != nil {
		return artifactsV1{}, err
	}
	transferContract := map[string]any{
		"canonical_preimage_sha256": transferPreimageSHA256V1,
		"fields":                    transferFields,
		"rows":                      transferRows,
		"schema":                    "tetra.actor.task-result-transfer-plan.v1",
	}

	scopeRaw, err := canonicalJSONV1(scopeContract)
	if err != nil {
		return artifactsV1{}, err
	}
	membershipRaw, err := canonicalJSONV1(membershipContract)
	if err != nil {
		return artifactsV1{}, err
	}
	completionRaw, err := canonicalJSONV1(completionContract)
	if err != nil {
		return artifactsV1{}, err
	}
	ioRaw, err := canonicalJSONV1(ioContract)
	if err != nil {
		return artifactsV1{}, err
	}
	descriptorRaw, err := canonicalJSONV1(descriptorContract)
	if err != nil {
		return artifactsV1{}, err
	}
	sourceRaw, err := canonicalJSONV1(sourceContract)
	if err != nil {
		return artifactsV1{}, err
	}
	transferRaw, err := canonicalJSONV1(transferContract)
	if err != nil {
		return artifactsV1{}, err
	}
	return artifactsV1{
		CompletionBitmap: completionRaw, DescriptorIndex: descriptorRaw,
		IOBinding: ioRaw, IOBindingGo: ioGo, Membership: membershipRaw,
		ResultTransfer: transferRaw, ScopeLayout: scopeRaw,
		ScopeLayoutGo: scopeGo, SourceAPI: sourceRaw,
	}, nil
}

type authorityBlocksV1 struct {
	actorPhysical []byte
	actorSource   []byte
	kernel        []byte
	object        []byte
	structured    []byte
	transfer      []byte
}

func validateAuthorityInputsV1(input authorityInputsV1) (authorityBlocksV1, error) {
	actorSource, err := extractCanonicalPreimageV1(input.ActorLanguage, actorSourceSelectorV1)
	if err != nil {
		return authorityBlocksV1{}, err
	}
	actorPhysical, err := extractCanonicalPreimageV1(
		input.ActorLanguage,
		actorPhysicalSelectorV1,
	)
	if err != nil {
		return authorityBlocksV1{}, err
	}
	structured, err := extractCanonicalPreimageV1(input.StructuredScope, structuredSelectorV1)
	if err != nil {
		return authorityBlocksV1{}, err
	}
	transfer, err := extractCanonicalPreimageV1(input.StructuredScope, transferSelectorV1)
	if err != nil {
		return authorityBlocksV1{}, err
	}
	kernel, err := extractCanonicalPreimageV1(input.ExecutionKernel, kernelSelectorV1)
	if err != nil {
		return authorityBlocksV1{}, err
	}
	objectBlock, err := extractCanonicalPreimageV1(input.ObjectContract, objectSelectorV1)
	if err != nil {
		return authorityBlocksV1{}, err
	}
	checks := []struct {
		label string
		raw   []byte
		sha   string
	}{
		{"Actor source", actorSource, actorSourcePreimageSHA256V1},
		{"Actor physical", actorPhysical, actorPhysicalPreimageSHA256V1},
		{"structured scope", structured, structuredAuthoredSHA256V1},
		{"result transfer", transfer, transferPreimageSHA256V1},
		{"Kernel layout", kernel, kernelAuthoredSHA256V1},
		{"object table", objectBlock, objectPreimageSHA256V1},
	}
	for _, check := range checks {
		if err := verifySHA256V1(check.label, check.raw, check.sha); err != nil {
			return authorityBlocksV1{}, err
		}
	}
	if err := validateDigestSuccessorV1(input.DigestSuccessor); err != nil {
		return authorityBlocksV1{}, err
	}
	structuredRows := parseRowsV1(structured)
	if err := validateStructuredRowsV1(structuredRows); err != nil {
		return authorityBlocksV1{}, err
	}
	if err := validateKernelRowsV1(parseRowsV1(kernel)); err != nil {
		return authorityBlocksV1{}, err
	}
	if !bytes.Contains(actorPhysical, []byte(
		"source_api_sha256="+actorSourceRuntimeSHA256V1+"\n",
	)) {
		return authorityBlocksV1{}, errors.New("taskscopeabi: Actor source ABI digest drift")
	}
	objectRequired := []string{
		"kind|26=ACTOR_STRUCTURED_SCOPE|27=ISLAND_LAYOUT|28=ISLAND_BACKING_PROVIDER",
		"requirement_bit|14=STRUCTURED_SCOPE|15=ISLAND_BACKING|" +
			"16=ACTOR_ENTRY_ABI|17=ACTOR_RUNTIME_INTEGRATED|bits_18_to_63_zero",
		"structured_scope_digest_source|" +
			"ACTOR_STRUCTURED_SCOPE=TD_005_SS_CANONICAL_PHYSICAL",
	}
	if err := requireRowsV1(parseRowsV1(objectBlock), objectRequired); err != nil {
		return authorityBlocksV1{}, err
	}
	return authorityBlocksV1{
		actorPhysical: actorPhysical, actorSource: actorSource, kernel: kernel,
		object: objectBlock, structured: structured, transfer: transfer,
	}, nil
}

func validateDigestSuccessorV1(document []byte) error {
	rows := []string{
		"| Structured scope | `" + structuredAuthoredSHA256V1 + "` | `" +
			structuredActiveSHA256V1 + "` |",
		"| Kernel layout | `" + kernelAuthoredSHA256V1 + "` | `" +
			kernelActiveSHA256V1 + "` |",
	}
	for _, row := range rows {
		if bytes.Count(document, []byte(row)) != 1 {
			return fmt.Errorf("taskscopeabi: successor row %q is absent or duplicated", row)
		}
	}
	return nil
}

func validateStructuredRowsV1(rows []string) error {
	for _, spec := range structuredRecordSpecsV1 {
		if err := validateRecordRowsV1(rows, spec); err != nil {
			return err
		}
	}
	if err := requireRowsV1(rows, requiredStructuredRowsV1); err != nil {
		return err
	}
	regions := structuredRegionsV1()
	var end uint64
	for index, value := range regions {
		region := value.(map[string]any)
		offset := region["offset_bytes"].(uint64)
		bytesValue := region["bytes"].(uint64)
		if offset != end {
			return fmt.Errorf("taskscopeabi: region %d begins at %d, want %d", index, offset, end)
		}
		end += bytesValue
	}
	if end != structuredMappingBytesV1 ||
		68_157_440+structuredMappingBytesV1 != completeFixedStateBytesV1 ||
		536_870_912-completeFixedStateBytesV1 != dynamicStateBytesV1 {
		return errors.New("taskscopeabi: structured mapping arithmetic drift")
	}
	return nil
}

func validateKernelRowsV1(rows []string) error {
	if err := validateRecordRowsV1(rows, kernelBindingSpecV1); err != nil {
		return err
	}
	required := []string{
		"KernelScopeBindingControlV1|state_bits0_to7|reserved_zero_bits8_to15|" +
			"generation_bits16_to63",
		"KernelScopeBindingStateV1|FREE=0|BINDING=1|BOUND=2|COMPLETION_READY=3|" +
			"CONSUMING=4|UNBINDING=5|RETIRED=6",
		"KernelScopeBindingRangeV1|reactor_rows0_to32767|blocking_rows32768_to33023",
		"KernelDeadlineServiceV1|size=548864|align=4096|owner_count=4097|" +
			"one_timerfd_one_private_control_eventfd_two_internal_READ_registrations",
	}
	return requireRowsV1(rows, required)
}

func validateRecordRowsV1(rows []string, spec recordSpecV1) error {
	header := spec.Name + "|size=" + strconv.FormatUint(spec.Size, 10) +
		"|align=" + strconv.FormatUint(spec.Align, 10)
	if spec.Count > 1 {
		header += "|count=" + strconv.FormatUint(spec.Count, 10)
	}
	if spec.Name == "KernelScopeOperationBindingV1" {
		header += "|mapping_bytes=2113536"
	}
	if err := requireRowsV1(rows, []string{header}); err != nil {
		return err
	}
	var end uint64
	for _, field := range spec.Fields {
		row := spec.Name + "|" + strconv.FormatUint(field.Offset, 10) + "|" +
			field.Name + "|" + field.Type
		if err := requireRowsV1(rows, []string{row}); err != nil {
			return err
		}
		if field.Offset != end || field.Size == 0 {
			return fmt.Errorf("taskscopeabi: %s field %s is not contiguous", spec.Name, field.Name)
		}
		end += field.Size
	}
	if end != spec.Size {
		return fmt.Errorf("taskscopeabi: %s ends at %d, want %d", spec.Name, end, spec.Size)
	}
	return nil
}

func requireRowsV1(rows []string, required []string) error {
	counts := make(map[string]int, len(rows))
	for _, row := range rows {
		counts[row]++
	}
	for _, row := range required {
		if counts[row] != 1 {
			return fmt.Errorf("taskscopeabi: authority row %q count = %d", row, counts[row])
		}
	}
	return nil
}

func structuredRegionsV1() []any {
	return []any{
		map[string]any{"bytes": uint64(4096), "count": uint64(1),
			"name": "registry", "offset_bytes": uint64(0), "stride_bytes": uint64(4096)},
		map[string]any{"bytes": uint64(1_048_832), "count": uint64(4097),
			"name": "owners", "offset_bytes": uint64(4096), "stride_bytes": uint64(256)},
		map[string]any{"bytes": uint64(41_953_280), "count": uint64(131104),
			"name": "scopes", "offset_bytes": uint64(1_052_928), "stride_bytes": uint64(320)},
		map[string]any{"bytes": uint64(786_432), "count": uint64(4096),
			"name": "memberships", "offset_bytes": uint64(43_006_208), "stride_bytes": uint64(192)},
		map[string]any{"bytes": uint64(2_359_872), "count": uint64(4097),
			"name": "completion_indexes", "offset_bytes": uint64(43_792_640),
			"stride_bytes": uint64(576)},
		map[string]any{"bytes": uint64(1216), "count": uint64(1),
			"name": "required_zero_tail", "offset_bytes": uint64(46_152_512),
			"stride_bytes": uint64(1216)},
	}
}

func recordContractV1(spec recordSpecV1) map[string]any {
	fields := make([]any, 0, len(spec.Fields))
	for _, field := range spec.Fields {
		fields = append(fields, map[string]any{
			"name": field.Name, "offset_bytes": field.Offset,
			"size_bytes": field.Size, "type": field.Type,
		})
	}
	return map[string]any{
		"align_bytes": spec.Align, "count": spec.Count, "fields": fields,
		"name": spec.GoName, "physical_name": spec.Name, "size_bytes": spec.Size,
	}
}

func descriptorIndexEntriesV1() []any {
	entries := make([]any, 0, kernelBindingRowsV1)
	for ordinal := 0; ordinal < 32768; ordinal++ {
		entries = append(entries, map[string]any{
			"binding_row": ordinal, "descriptor_index": ordinal,
			"descriptor_kind": "reactor",
		})
	}
	for ordinal := 0; ordinal < 256; ordinal++ {
		entries = append(entries, map[string]any{
			"binding_row": 32768 + ordinal, "descriptor_index": ordinal,
			"descriptor_kind": "blocking",
		})
	}
	return entries
}

func generateScopeLayoutGoV1() ([]byte, error) {
	var source strings.Builder
	source.WriteString("// Code generated by compiler/internal/taskscopeabi/")
	source.WriteString("generate.go; DO NOT EDIT.\n")
	source.WriteString("package actorsrt\n\n")
	source.WriteString("import (\n\t\"sync/atomic\"\n\t\"unsafe\"\n\n")
	source.WriteString("\t\"tetra_language/compiler/internal/runtimeabi\"\n)\n\n")
	source.WriteString("const (\n")
	fmt.Fprintf(&source, "\tTaskScopeStructuredMappingBytesV1 = %d\n", structuredMappingBytesV1)
	fmt.Fprintf(&source, "\tTaskScopeOwnerCountV1 = %d\n", 4097)
	fmt.Fprintf(&source, "\tTaskScopeRowsPerOwnerV1 = %d\n", 32)
	fmt.Fprintf(&source, "\tTaskScopeRowCountV1 = %d\n", 131104)
	fmt.Fprintf(&source, "\tTaskScopeCompleteFixedStateBytesV1 = %d\n", completeFixedStateBytesV1)
	fmt.Fprintf(&source, "\tTaskScopeDynamicStateBytesV1 = %d\n", dynamicStateBytesV1)
	source.WriteString("\tTaskScopePhysicalContractSHA256V1 = \"")
	source.WriteString(structuredActiveSHA256V1[:32])
	source.WriteString("\" +\n\t\t\"")
	source.WriteString(structuredActiveSHA256V1[32:])
	source.WriteString("\"\n")
	source.WriteString("\tTaskScopeSourceAPISHA256V1 = \"")
	source.WriteString(actorSourceRuntimeSHA256V1[:32])
	source.WriteString("\" +\n\t\t\"")
	source.WriteString(actorSourceRuntimeSHA256V1[32:])
	source.WriteString("\"\n")
	for _, spec := range structuredRecordSpecsV1 {
		fmt.Fprintf(&source, "\t%sBytesV1 = %d\n", spec.GoName, spec.Size)
		fmt.Fprintf(&source, "\t%sAlignV1 = %d\n", spec.GoName, spec.Align)
		fmt.Fprintf(&source, "\t%sCountV1 = %d\n", spec.GoName, spec.Count)
		for _, field := range spec.Fields {
			fmt.Fprintf(
				&source,
				"\t%s%sOffsetV1 = %d\n",
				spec.GoName,
				field.GoName,
				field.Offset,
			)
		}
	}
	source.WriteString(")\n\n")
	source.WriteString("type ScopeRefV1 = runtimeabi.ScopeRefV1\n\n")
	for _, spec := range structuredRecordSpecsV1 {
		source.WriteString("type ")
		source.WriteString(spec.GoName)
		source.WriteString(" struct {\n")
		for _, field := range spec.Fields {
			fmt.Fprintf(&source, "\t%s %s\n", field.GoName, field.GoType)
		}
		source.WriteString("}\n\n")
	}
	source.WriteString(structuredEnumSourceV1)
	for recordIndex, spec := range structuredRecordSpecsV1 {
		fmt.Fprintf(
			&source,
			"type _taskScopeR%dV1 = %s\n",
			recordIndex,
			spec.GoName,
		)
	}
	source.WriteString("\n")
	source.WriteString("const (\n")
	for recordIndex, spec := range structuredRecordSpecsV1 {
		for fieldIndex, field := range spec.Fields {
			fmt.Fprintf(
				&source,
				"\t_taskScopeActualOffset%d_%d = int(\n"+
					"\t\tunsafe.Offsetof(_taskScopeR%dV1{}.%s),\n\t)\n",
				recordIndex,
				fieldIndex,
				recordIndex,
				field.GoName,
			)
		}
	}
	source.WriteString(")\n\n")
	source.WriteString("var (\n")
	for recordIndex, spec := range structuredRecordSpecsV1 {
		fmt.Fprintf(
			&source,
			"\t_ [%sBytesV1-int(unsafe.Sizeof(%s{}))]byte\n",
			spec.GoName,
			spec.GoName,
		)
		fmt.Fprintf(
			&source,
			"\t_ [int(unsafe.Sizeof(%s{}))-%sBytesV1]byte\n",
			spec.GoName,
			spec.GoName,
		)
		for fieldIndex, field := range spec.Fields {
			fmt.Fprintf(
				&source,
				"\t_ [%s%sOffsetV1-\n\t\t_taskScopeActualOffset%d_%d]byte\n",
				spec.GoName,
				field.GoName,
				recordIndex,
				fieldIndex,
			)
			fmt.Fprintf(
				&source,
				"\t_ [_taskScopeActualOffset%d_%d-\n\t\t%s%sOffsetV1]byte\n",
				recordIndex,
				fieldIndex,
				spec.GoName,
				field.GoName,
			)
		}
	}
	source.WriteString(")\n")
	formatted, err := format.Source([]byte(source.String()))
	if err != nil {
		return nil, fmt.Errorf("taskscopeabi: format scope layout Go: %w", err)
	}
	return formatted, nil
}

const structuredEnumSourceV1 = `
type ActorScopeRegistryStateV1 uint8

const (
	ActorScopeRegistryUninitializedV1 ActorScopeRegistryStateV1 = iota
	ActorScopeRegistryInitializingV1
	ActorScopeRegistryActiveV1
	ActorScopeRegistryQuiescingV1
	ActorScopeRegistryClosedV1
	ActorScopeRegistryRetiredV1
)

type ActorScopeOwnerKindV1 uint8

const (
	ActorScopeOwnerActorV1 ActorScopeOwnerKindV1 = iota + 1
	ActorScopeOwnerTaskV1
	ActorScopeOwnerCoordinatorV1
)

type ActorScopeOwnerStateV1 uint8

const (
	ActorScopeOwnerEmptyV1 ActorScopeOwnerStateV1 = iota
	ActorScopeOwnerBindingV1
	ActorScopeOwnerActiveV1
	ActorScopeOwnerQuiescingV1
	ActorScopeOwnerClosedV1
	ActorScopeOwnerRetiredV1
)

type TaskScopeStateV1 uint8

const (
	TaskScopeFreeV1 TaskScopeStateV1 = iota
	TaskScopeOpeningV1
	TaskScopeOpenV1
	TaskScopeCancelingV1
	TaskScopeDrainingV1
	TaskScopeClosedV1
	TaskScopeRecyclingV1
	TaskScopeRetiredV1
)

type TaskScopeMembershipStateV1 uint8

const (
	TaskScopeMembershipEmptyV1 TaskScopeMembershipStateV1 = iota
	TaskScopeMembershipLinkingV1
	TaskScopeMembershipLiveV1
	TaskScopeMembershipTerminalPublishingV1
	TaskScopeMembershipEventReadyV1
	TaskScopeMembershipEventConsumingV1
	TaskScopeMembershipEventObservedV1
	TaskScopeMembershipUnlinkingV1
	TaskScopeMembershipRetiredV1
)

type TaskScopeMembershipFlagsV1 uint8

const (
	TaskScopeMembershipHandleLiveV1 TaskScopeMembershipFlagsV1 = 1 << iota
	TaskScopeMembershipAutoDropV1
	TaskScopeMembershipCausePublishingV1
	TaskScopeMembershipResultReservationLiveV1
)

`

func generateIOBindingGoV1() ([]byte, error) {
	var source strings.Builder
	source.WriteString("// Code generated by compiler/internal/taskscopeabi/")
	source.WriteString("generate.go; DO NOT EDIT.\n")
	source.WriteString("package actorsrt\n\n")
	source.WriteString("import (\n\t\"encoding/json\"\n\t\"flag\"\n\t\"unsafe\"\n\n")
	source.WriteString("\t\"tetra_language/compiler/internal/runtimeabi\"\n)\n\n")
	source.WriteString("const (\n")
	fmt.Fprintf(&source, "\tKernelScopeOperationBindingCountV1 = %d\n", kernelBindingRowsV1)
	fmt.Fprintf(&source, "\tKernelScopeOperationBindingBytesV1 = %d\n", kernelBindingSpecV1.Size)
	fmt.Fprintf(&source, "\tKernelScopeOperationBindingMappingBytesV1 = %d\n", kernelBindingBytesV1)
	fmt.Fprintf(&source, "\tKernelDeadlineServiceBytesV1 = %d\n", kernelDeadlineBytesV1)
	source.WriteString("\tKernelScopeBindingReactorRowsV1 = 32768\n")
	source.WriteString("\tKernelScopeBindingBlockingRowsV1 = 256\n")
	source.WriteString(")\n\n")
	source.WriteString("type KernelScopeOperationBindingV1 = ")
	source.WriteString("runtimeabi.KernelScopeOperationBindingV1\n\n")
	source.WriteString("type _taskScopeBindingV1 = KernelScopeOperationBindingV1\n\n")
	source.WriteString(ioBindingReportSourceV1)
	source.WriteString("const (\n")
	for index, field := range kernelBindingSpecV1.Fields {
		fmt.Fprintf(
			&source,
			"\t_taskScopeBindingActualOffset%d =\n"+
				"\t\tint(unsafe.Offsetof(_taskScopeBindingV1{}.%s))\n",
			index,
			field.GoName,
		)
	}
	source.WriteString(")\n\n")
	source.WriteString("var (\n")
	source.WriteString("\t_ [KernelScopeOperationBindingBytesV1-\n")
	source.WriteString("\t\tint(unsafe.Sizeof(KernelScopeOperationBindingV1{}))]byte\n")
	source.WriteString("\t_ [int(unsafe.Sizeof(KernelScopeOperationBindingV1{}))-\n")
	source.WriteString("\t\tKernelScopeOperationBindingBytesV1]byte\n")
	for index, field := range kernelBindingSpecV1.Fields {
		fmt.Fprintf(
			&source,
			"\t_ [%d-_taskScopeBindingActualOffset%d]byte\n",
			field.Offset,
			index,
		)
		fmt.Fprintf(
			&source,
			"\t_ [_taskScopeBindingActualOffset%d-%d]byte\n",
			index,
			field.Offset,
		)
	}
	source.WriteString(")\n")
	formatted, err := format.Source([]byte(source.String()))
	if err != nil {
		return nil, fmt.Errorf("taskscopeabi: format I/O binding Go: %w", err)
	}
	return formatted, nil
}

const ioBindingReportSourceV1 = `
var structuredContractsReportV1 bool

func init() {
	flag.BoolVar(
		&structuredContractsReportV1,
		"structured-contracts",
		false,
		"report the frozen structured-scope contracts",
	)
}

type StructuredContractRecordV1 struct {
	Name       string ` + "`json:\"name\"`" + `
	Size       int    ` + "`json:\"size\"`" + `
	Alignment  int    ` + "`json:\"alignment\"`" + `
	Count      int    ` + "`json:\"count\"`" + `
	TotalBytes int    ` + "`json:\"total_bytes\"`" + `
}

type StructuredContractsReportV1 struct {
	Schema                 string                       ` + "`json:\"schema\"`" + `
	Target                 string                       ` + "`json:\"target\"`" + `
	PhysicalContractSHA256 string                       ` + "`json:\"physical_contract_sha256\"`" + `
	SourceAPISHA256        string                       ` + "`json:\"source_api_sha256\"`" + `
	StructuredMappingBytes int                          ` + "`json:\"structured_mapping_bytes\"`" + `
	KernelBindingBytes     int                          ` + "`json:\"kernel_binding_bytes\"`" + `
	KernelDeadlineBytes    int                          ` + "`json:\"kernel_deadline_bytes\"`" + `
	CompleteFixedBytes     int                          ` + "`json:\"complete_fixed_bytes\"`" + `
	DynamicStateBytes      int                          ` + "`json:\"dynamic_state_bytes\"`" + `
	Records                []StructuredContractRecordV1 ` + "`json:\"records\"`" + `
	Invariants             []LayoutInvariant            ` + "`json:\"invariants\"`" + `
}

func StructuredContractsLayoutReportV1() StructuredContractsReportV1 {
	return StructuredContractsReportV1{
		Schema:                 "tetra.actor.structured-contracts.v1",
		Target:                 "linux-x64",
		PhysicalContractSHA256: TaskScopePhysicalContractSHA256V1,
		SourceAPISHA256:        TaskScopeSourceAPISHA256V1,
		StructuredMappingBytes: TaskScopeStructuredMappingBytesV1,
		KernelBindingBytes:     KernelScopeOperationBindingMappingBytesV1,
		KernelDeadlineBytes:    KernelDeadlineServiceBytesV1,
		CompleteFixedBytes:     TaskScopeCompleteFixedStateBytesV1,
		DynamicStateBytes:      TaskScopeDynamicStateBytesV1,
		Records: []StructuredContractRecordV1{
			{"ActorScopeRegistryV1", 4096, 4096, 1, 4096},
			{"ActorScopeOwnerV1", 256, 64, 4097, 1048832},
			{"TaskScopeRowV1", 320, 64, 131104, 41953280},
			{"TaskScopeMembershipV1", 192, 64, 4096, 786432},
			{"TaskCompletionIndexV1", 576, 64, 4097, 2359872},
			{"KernelScopeOperationBindingV1", 64, 64, 33024, 2113536},
		},
		Invariants: []LayoutInvariant{
			{"owner_major_scope_rows", 4097*32 == 131104},
			{"structured_mapping_extent", 46152512+1216 == 46153728},
			{"kernel_binding_extent", 33024*64 == 2113536},
			{"complete_state_accounting", 68157440+46153728 == 114311168},
			{"dynamic_state_accounting", 536870912-114311168 == 422559744},
		},
	}
}

// MarshalJSON keeps the existing actor-system report unchanged unless the
// command explicitly selects --structured-contracts. The command directory
// remains a read-only authority input for V1-066A.
func (report ActorSystemLayout) MarshalJSON() ([]byte, error) {
	if structuredContractsReportV1 {
		return json.Marshal(StructuredContractsLayoutReportV1())
	}
	type actorSystemLayoutRawV1 ActorSystemLayout
	return json.Marshal(actorSystemLayoutRawV1(report))
}

`

func extractCanonicalPreimageV1(document []byte, selector string) ([]byte, error) {
	if len(document) == 0 || bytes.HasPrefix(document, []byte{0xef, 0xbb, 0xbf}) {
		return nil, errors.New("taskscopeabi: authority is empty or has a BOM")
	}
	if bytes.IndexByte(document, '\r') >= 0 {
		return nil, errors.New("taskscopeabi: authority contains CR")
	}
	opening := []byte("```text\n" + selector + "\n")
	first := bytes.Index(document, opening)
	if first < 0 || bytes.Index(document[first+len(opening):], opening) >= 0 {
		return nil, fmt.Errorf("taskscopeabi: selector %q is absent or duplicated", selector)
	}
	start := first + len("```text\n")
	closing := []byte("```\n<!-- TETRA-AUTHORITY-DIGEST-V1\n")
	relativeEnd := bytes.Index(document[start:], closing)
	if relativeEnd < 1 {
		return nil, fmt.Errorf("taskscopeabi: selector %q has no digest close", selector)
	}
	end := start + relativeEnd
	if document[end-1] != '\n' {
		return nil, fmt.Errorf("taskscopeabi: selector %q lacks final LF", selector)
	}
	return append([]byte(nil), document[start:end]...), nil
}

func parseRowsV1(preimage []byte) []string {
	trimmed := bytes.TrimSuffix(preimage, []byte{'\n'})
	if len(trimmed) == 0 {
		return nil
	}
	parts := bytes.Split(trimmed, []byte{'\n'})
	rows := make([]string, len(parts))
	for index, part := range parts {
		rows[index] = string(part)
	}
	return rows
}

func rowsWithPrefixesV1(rows []string, prefixes []string) []string {
	selected := make([]string, 0)
	for _, row := range rows {
		for _, prefix := range prefixes {
			if strings.HasPrefix(row, prefix) {
				selected = append(selected, row)
				break
			}
		}
	}
	return selected
}

func keyValueRowsV1(rows []string) (map[string]string, error) {
	fields := make(map[string]string, len(rows))
	for _, row := range rows {
		key, value, ok := strings.Cut(row, "=")
		if !ok || key == "" || value == "" {
			return nil, fmt.Errorf("taskscopeabi: transfer row %q is not key=value", row)
		}
		if _, duplicate := fields[key]; duplicate {
			return nil, fmt.Errorf("taskscopeabi: duplicate transfer key %q", key)
		}
		fields[key] = value
	}
	return fields, nil
}

func verifySHA256V1(label string, raw []byte, want string) error {
	digest := sha256.Sum256(raw)
	got := hex.EncodeToString(digest[:])
	if got != want {
		return fmt.Errorf("taskscopeabi: %s SHA-256 = %s, want %s", label, got, want)
	}
	return nil
}

func canonicalJSONV1(value any) ([]byte, error) {
	var output bytes.Buffer
	encoder := json.NewEncoder(&output)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(output.Bytes(), []byte{'\n'}), nil
}

func writeArtifactsV1(root string, artifacts artifactsV1) error {
	outputs := map[string][]byte{
		"compiler/internal/actorsrt/task_scope_layout_v1.go":                artifacts.ScopeLayoutGo,
		"compiler/internal/actorsrt/task_scope_io_binding_v1.go":            artifacts.IOBindingGo,
		"docs/contracts/actors/task-scope-layout.v1.json":                   artifacts.ScopeLayout,
		"docs/contracts/actors/task-scope-membership-layout.v1.json":        artifacts.Membership,
		"docs/contracts/actors/task-scope-completion-bitmap-layout.v1.json": artifacts.CompletionBitmap,
		"docs/contracts/actors/task-scope-io-binding-layout.v1.json":        artifacts.IOBinding,
		"docs/contracts/actors/task-scope-kernel-descriptor-index.v1.json":  artifacts.DescriptorIndex,
		"docs/contracts/actors/task-scope-source-api.v1.json":               artifacts.SourceAPI,
		"docs/contracts/actors/task-result-transfer-plan.v1.json":           artifacts.ResultTransfer,
	}
	paths := make([]string, 0, len(outputs))
	for path := range outputs {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, relative := range paths {
		path := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, outputs[relative], 0o644); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	root := flag.String("root", ".", "repository root and output root")
	flag.Parse()
	input, err := loadAuthorityInputsV1(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	artifacts, err := generateArtifactsV1(input)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := writeArtifactsV1(*root, artifacts); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
