// Memory runtime v2 contract-artifact generator and validator.
//
// The successor contract table lives in memory_runtime_v2_contract_gen.go.
// This file keeps the artifact projection of the same authority document that
// compiler/cmd/validate-memory-report replays: it renders each contract block
// twice through independent code paths and fails when the two disagree or when
// a checked-in artifact drifts from either.

package runtimeabi

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

const memoryRuntimeV2ContractAuthoritySource = "docs/architecture/" +
	"execution_kernel_memrt_binding_v1.md"

const memoryRuntimeV2ProjectionSchema = "tetra.memory.contract-projection.v1"

const memoryRuntimeV2ProjectionTarget = "linux-x64"

const memoryRuntimeV2TaskDomainPrefix = "urn:tetra:task-domain-json:v1:V1-023A:"

// MemoryRuntimeV2OrderedProviderRegistryDigestHex is the SHA-256 of the
// ordered-provider-symbol-registry block as the authority document spells it.
// It gates both the block extracted from the document and the copy embedded
// below, so the two can never drift apart unnoticed.
const MemoryRuntimeV2OrderedProviderRegistryDigestHex = "a88b4189dc1a2e04" +
	"498235d4659e76739b13c5a1b8b87084d1d819745ff56419"

// line-length: ignore-next-line
const memoryRuntimeV2OrderedProviderRegistryCanonical = `schema=tetra.memrt.ordered-provider-symbol-registry.v1
symbol|tetra.memrt.symbol-contract.v1|linux-x64|__memrt|__tetra_memory_reserve_v1|1|1|mmap(NULL,size,PROT_NONE,MAP_PRIVATE|MAP_ANONYMOUS,-1,0);return=raw_syscall_result|sha256:f05acdec46f4c8ac65de443177422dd1f9b3195faa4ee1bc0818bfd051c5a5d9
symbol|tetra.memrt.symbol-contract.v1|linux-x64|__memrt|__tetra_memory_commit_v1|2|1|mprotect(base,size,PROT_READ|PROT_WRITE);return=raw_syscall_status|sha256:5db85405821f40762538339a11b263c903b649b551391e5246fc2262050c84ba
symbol|tetra.memrt.symbol-contract.v1|linux-x64|__memrt|__tetra_memory_decommit_v1|2|1|madvise(base,size,MADV_DONTNEED);always=mprotect(base,size,PROT_NONE);return=first_raw_failure_or_zero|sha256:706a5c85e9e5529820aa6e89654eda903df49b05df7f4d8c3359ded5d2740dd3
symbol|tetra.memrt.symbol-contract.v1|linux-x64|__memrt|__tetra_memory_release_v1|2|1|munmap(base,size);return=raw_syscall_status|sha256:bce22d2fbb3bba7a33c32fa2e400397b766c98d79ffabc405e6d71502f980b62
symbol|tetra.memrt.symbol-contract.v1|linux-x64|__memrt|__tetra_memory_trim_v1|0|1|drain_pending_runtime_frees;decommit_or_unmap_all_memrt_owned_caches;return=zero_or_first_stable_negative_failure|sha256:2e7d2c66640583b1bd24479dd5ef92a2e3d5439c505ce3a1fea9a016227e9a9c
symbol|tetra.memrt.symbol-contract.v1|linux-x64|__memrt|__tetra_memory_footprint_v1|0|2|read(/proc/self/status);parse(VmRSS,VmHWM)_kib_to_bytes;failure=(0,0)|sha256:83c7a813e4fec6542323a1bd266aa47884dcd308de21192c5716ec94b540347f
symbol|tetra.memrt.symbol-contract.v2|linux-x64|__memrt|__tetra_memory_init_v2|1|1|lifecycle=sha256:8732b91f5bdbbeb2bb5ed82ae86d5355139fc76729b5d0713bcd7dde0b834b4a;lifecycle_first=acquire_hidden_control_before_out16_or_root_TLS_object;UNCLAIMED=sole_claim_generation1_then_prezero_exact16_and_init;CLAIMING_or_MEMRT_INITIALIZING_reentrant=fatal70;ACTIVE=same_profile_identity_only_returns_original_binding;QUIESCING_or_later=SHUT_DOWN_zero_exact16_no_root_TLS_access;failure=memrt_reverse_cleanup_then_coordinator_revoke_then_INIT_ABORTED_original_caller_status_no_retry;success_write_exact16;no_implicit_worker_attach|sha256:fbf11399b2c958f2efc5c62fcd4f56bbff9cb54e3a3ab17a07eae09dbc0449e7
symbol|tetra.memrt.symbol-contract.v2|linux-x64|__memrt|__tetra_memory_shutdown_v2|0|1|lifecycle=sha256:8732b91f5bdbbeb2bb5ed82ae86d5355139fc76729b5d0713bcd7dde0b834b4a;lifecycle_first=acquire_hidden_control_before_root_TLS_object;only=one_FROZEN_COORDINATOR_generation1_generated_call_CAS_to_MEMRT_TEARDOWN_MEMRT;UNCLAIMED=NOT_INITIALIZED;ACTIVE_direct_or_wrong_tuple=fatal70;duplicate_signal_or_reentry=fatal70;terminal=SHUT_DOWN;authenticate_manifest_plan_target_before_each_unmap;bounded_internal_batches=at_most256_successes_each_at_most17_productive;retry=one_30s_deadline_combined_failures_at_most64_reseal_and_revalidate_after_each_batch_or_failure;never_return_BUSY_or_transfer_writer;root_last_then_register_only_ROOT_GONE;post_root=coordinator_external_plan_EVIDENCE_SEALED;return=OK_at_ROOT_GONE_register_only;coordinator_public_return_only_after_SEALED|sha256:58a45303b75c3a1130dedd09f3dfa4bd0d9fe6f65df0435999956d051d76fcd9
symbol|tetra.memrt.symbol-contract.v2|linux-x64|__memrt|__tetra_memory_worker_attach_v2|5|2|lifecycle=sha256:8732b91f5bdbbeb2bb5ed82ae86d5355139fc76729b5d0713bcd7dde0b834b4a;lifecycle_first=acquire_hidden_control_before_inputs_or_root_TLS_object;UNCLAIMED=NOT_INITIALIZED_tls0;CLAIMING_or_MEMRT_INITIALIZING=fatal70;QUIESCING_or_later=SHUT_DOWN_tls0;ACTIVE=worker_attach(worker_id,initial_process_domain,scheduler,existing_tls,mode);require=exact_process_root_domain+ACTIVE_same_ordinal_process_authority_before_TLS_or_registry_mutation;modes=1_current_main,2_prepare_clone,3_activate_clone;return=(status,tls_base)|sha256:e947f9d158651645fcfbbb815e1ced3a88f743aea2c972779a9ff1ec86d6bb86
symbol|tetra.memrt.symbol-contract.v2|linux-x64|__memrt|__tetra_memory_worker_detach_v2|2|1|lifecycle=sha256:8732b91f5bdbbeb2bb5ed82ae86d5355139fc76729b5d0713bcd7dde0b834b4a;lifecycle_first=acquire_hidden_control_before_inputs_or_root_TLS_object;UNCLAIMED=NOT_INITIALIZED;CLAIMING_or_MEMRT_INITIALIZING=fatal70;QUIESCING_or_later=SHUT_DOWN_no_TLS_access;ACTIVE=worker_detach(tls_base,mode);modes=1_current,2_abort_prepared;flush_and_drain_before_detach;return=status|sha256:4ed8b7c10415bd6dd6a4987e5ac2954b03677eceac530807945917639baae27b
symbol|tetra.memrt.symbol-contract.v2|linux-x64|__memrt|__tetra_memory_allocate_v2|5|1|lifecycle=sha256:8732b91f5bdbbeb2bb5ed82ae86d5355139fc76729b5d0713bcd7dde0b834b4a;lifecycle_first=acquire_hidden_control_before_out40_or_root_TLS_object;UNCLAIMED=NOT_INITIALIZED_no_out_access;CLAIMING_or_MEMRT_INITIALIZING=fatal70;QUIESCING_or_later=SHUT_DOWN_zero_exact40_no_root_TLS_access;ACTIVE=prezero_exact40_then_allocate(requested,alignment,domain,allocator_authority);alignment=power_of_two_1_to_16;zero_request=OK_all_zero;validate_domain_authority_before_metadata;zero_full_usable_before_publish;success_write_exact40;failure_all_zero;return=status|sha256:c2f0746b3dd8bb166f2dcaa45f23947e90c3efca9aec63b2388f3abc56628f97
symbol|tetra.memrt.symbol-contract.v2|linux-x64|__memrt|__tetra_memory_drop_begin_v2|4|1|lifecycle=sha256:8732b91f5bdbbeb2bb5ed82ae86d5355139fc76729b5d0713bcd7dde0b834b4a;lifecycle_first=acquire_hidden_control_before_inputs_or_root_TLS_object;UNCLAIMED=NOT_INITIALIZED;CLAIMING_or_MEMRT_INITIALIZING=fatal70;QUIESCING_or_later=SHUT_DOWN_no_mutation;ACTIVE=drop_begin(ptr,token,expected_domain,expected_authority);empty_pair=noop;validate_page_map_domain_authority_before_metadata;LIVE_to_DROPPING;memory_faults=raw_write_fd2+stable_MEMRT2xxx_line+exit_group_70;return=status|sha256:41d492f671c837735279a41a62c920de89978c771ff454983d6b8e3a7359c423
symbol|tetra.memrt.symbol-contract.v2|linux-x64|__memrt|__tetra_memory_drop_finish_v2|4|1|lifecycle=sha256:8732b91f5bdbbeb2bb5ed82ae86d5355139fc76729b5d0713bcd7dde0b834b4a;lifecycle_first=acquire_hidden_control_before_inputs_or_root_TLS_object;UNCLAIMED=NOT_INITIALIZED;CLAIMING_or_MEMRT_INITIALIZING=fatal70;QUIESCING_or_later=SHUT_DOWN_no_mutation;ACTIVE=drop_finish(ptr,token,expected_domain,expected_authority);DROPPING_to_FREE_or_REMOTE_PENDING;exactly_once;validate_committed_domain_authority;remote_enqueue_noblock;memory_faults=raw_write_fd2+stable_MEMRT2xxx_line+exit_group_70;return=status|sha256:de3fbc2eba183460570e0e8ac7b74d6190a5d87f076e2ebac76a7d9eb53323ec
symbol|tetra.memrt.symbol-contract.v2|linux-x64|__memrt|__tetra_memory_domain_open_v2|8|1|lifecycle=sha256:8732b91f5bdbbeb2bb5ed82ae86d5355139fc76729b5d0713bcd7dde0b834b4a;lifecycle_first=acquire_hidden_control_before_out16_or_inputs_or_root_TLS_object;UNCLAIMED=NOT_INITIALIZED_no_out_access;CLAIMING_or_MEMRT_INITIALIZING=fatal70;QUIESCING_or_later=SHUT_DOWN_zero_exact16_no_mutation;ACTIVE=domain_open(parent_domain,parent_authority,kind,owner_kind,owner_handle,owner_generation,budget,out16);domain_kind=1_process,2_task,3_actor,4_island,5_request,6_external,7_surface_render,8_surface_text;owner_kind=1_process,2_task,3_actor,4_request,5_island,6_runtime,7_surface_render,8_surface_text;hold_directory_operation+parent_pin;exact_typed_owner;checked_parent_child_and_root_nonprocess;success_write_exact16;failure_zero_exact16_and_rollback;return=status|sha256:0b134adf1d5af73426588b95d77dc8d9f552c703f91a010239fa1698095f5dbb
symbol|tetra.memrt.symbol-contract.v2|linux-x64|__memrt|__tetra_memory_domain_move_v2|7|1|lifecycle=sha256:8732b91f5bdbbeb2bb5ed82ae86d5355139fc76729b5d0713bcd7dde0b834b4a;lifecycle_first=acquire_hidden_control_before_entries_or_root_TLS_object;UNCLAIMED=NOT_INITIALIZED_no_entries_access;CLAIMING_or_MEMRT_INITIALIZING=fatal70;QUIESCING_or_later=SHUT_DOWN_no_mutation;ACTIVE=domain_move(entries32,count,destination_domain,destination_authority,transfer_kind,logical_bytes,flags);entry=ptr,token,source_domain,source_authority;flags=0;validate_all_ACTIVE_source_pairs_and_destination_before_metadata;preflight_all_then_atomic_commit;recoverable_failure=no_mutation;token_fault=raw_write_fd2+stable_MEMRT2xxx_line+exit_group_70;return=status|sha256:0ee78c3f5c1b13442bffd4b2ef173ff5420177244fb1f39ebda429282d907688
symbol|tetra.memrt.symbol-contract.v2|linux-x64|__memrt|__tetra_memory_domain_close_v2|5|1|lifecycle=sha256:8732b91f5bdbbeb2bb5ed82ae86d5355139fc76729b5d0713bcd7dde0b834b4a;lifecycle_first=acquire_hidden_control_before_inputs_or_root_TLS_object;UNCLAIMED=NOT_INITIALIZED;CLAIMING_or_MEMRT_INITIALIZING=fatal70;QUIESCING_or_later=SHUT_DOWN_no_mutation;ACTIVE=domain_close(domain,authority,owner_kind,owner_handle,owner_generation);validate_exact_ACTIVE_pair_and_typed_owner_CLOSING_or_OPENING_rollback;close_admission_then_drain_pending;require=zero_live+zero_pending+zero_children+zero_pins;release_CLOSED_then_checked_decrement_parent_child_and_root_nonprocess_once;process_root=forbidden;return=status|sha256:dab602fe857c984f5d851d638a44d9df845c10ca57e0d21a9bfd9ffe96c8c741
symbol|tetra.memrt.symbol-contract.v2|linux-x64|__memrt|__tetra_memory_trim_v2|0|1|lifecycle=sha256:8732b91f5bdbbeb2bb5ed82ae86d5355139fc76729b5d0713bcd7dde0b834b4a;lifecycle_first=acquire_hidden_control_before_root_TLS_object;UNCLAIMED=NOT_INITIALIZED;CLAIMING_or_MEMRT_INITIALIZING=fatal70;QUIESCING_or_later=SHUT_DOWN_no_root_TLS_access;ACTIVE=process_trim;quiesce_workers+drain_remote+unmap_caches+clear_page_map;preserve_live;idempotent;return=status|sha256:a6a320e2587d665fe0fd8326c37fcb35b9cab9486f6cb295935dde6890930cd4
symbol|tetra.memrt.symbol-contract.v2|linux-x64|__memrt|__tetra_memory_telemetry_snapshot_v2|3|2|lifecycle=sha256:8732b91f5bdbbeb2bb5ed82ae86d5355139fc76729b5d0713bcd7dde0b834b4a;lifecycle_first=acquire_hidden_control_before_dst_or_root_TLS_object;UNCLAIMED=NOT_INITIALIZED_written0_no_dst_access;CLAIMING_or_MEMRT_INITIALIZING=fatal70;QUIESCING_or_later=SHUT_DOWN_written0_no_dst_write_or_root_TLS_access;ACTIVE=telemetry_snapshot(dst,capacity,flags);schema=tetra.runtime.memory.v4;flags=0;query=(null,0);wire_digest=sha256:5ae596c4784f72e92890609337c6ce392fe086809243ef73a026ad3da3697d65;insufficient=no_partial_write;noalloc;return=(status,written_or_required)|sha256:f4325ddb22b7908d0291f11445ec83eb0b023f04bcce752fe8de68f8d1531cdf
`

type memoryRuntimeV2ContractDescriptor struct {
	locator string
	schema  string
	digest  string
	// entryID is the authority-tag entry that frames the leaf in the source
	// document, and taskDomain is the frozen task-domain JSON digest the
	// projection schema requires. Both are identity, not content: they are
	// checked against the document instead of being derived from it.
	entryID    string
	taskDomain string
}

var memoryRuntimeV2ContractDescriptors = []memoryRuntimeV2ContractDescriptor{
	{
		locator:    "docs/contracts/memory/memory-domain-binding-layout.v1.json",
		schema:     "tetra.memory.domain-binding.v1",
		digest:     "6d939bb4dc0bd3e41fd4c0c9b8c28c21fa6d564f93f9c0f427c7d78750a9d3df",
		entryID:    "8aa2eb2a6adb0c5c13bf456b0d14f73c5660bff7aeb09f8809ef0ae6da23584f",
		taskDomain: "59f6ebe19dac57e9fff060514069cbee45b58e25b8cc608a78fbcfd779e77669",
	},
	{
		locator:    "docs/contracts/memory/memory-domain-owner-layout.v1.json",
		schema:     "tetra.memory.domain-owner-layout.v1",
		digest:     "c5551d50ec52a00dc65061a69325e450d9b17918bd66bd817996b3818919396d",
		entryID:    "bb4d8db5b0e4bb1293c857178eb0a29e72fbea5fbbbfb5291113f247b153946d",
		taskDomain: "27396249c17a01a0af3d41f2d283936990f38147096c80c465479a4b987ddcd2",
	},
	{
		locator:    "docs/contracts/memory/memory-runtime-v2-full-provider.v1.json",
		schema:     MemoryRuntimeV2FullProviderSchema,
		digest:     MemoryRuntimeV2FullProviderDigestHex,
		entryID:    "1745fbbf1bc58535a23b411ebbedc85e6e0a9ffe39ce7b80ce9108acea5fa948",
		taskDomain: "520702f00eb361b0aa1f4505836c7e6c7c4708e62f5f900f6132800754d70cea",
	},
	{
		locator:    "docs/contracts/memory/memrt-allocator-authority-layout.v1.json",
		schema:     "tetra.memrt.allocator-authority-layout.v1",
		digest:     "c0f3f64bee3187b08918adfec21ffc12f3c069e8dbfcb96850a06fff6f53b273",
		entryID:    "a87d35b021f24087ce6513ba667a78df2cb96d89a3baf48bd2a443713df358b9",
		taskDomain: "7cd08e5e06549b135873572e6931a0dcee2b0b8217d7f90f4be099002a329a0e",
	},
	{
		locator:    "docs/contracts/memory/memrt-lifecycle-binding.v1.json",
		schema:     "tetra.memrt.lifecycle-binding.v1",
		digest:     MemoryRuntimeV2LifecycleBindingDigestHex,
		entryID:    "9b00e7d1c0820c371eb136864a841786e29e2f09fb68eeef72d01090fcaefd18",
		taskDomain: "6106def6bae82ac234fb8f1f7b577c570a485d4134b1c11ab69b9489d3e022d6",
	},
	{
		locator:    "docs/contracts/memory/memrt-process-root-layout.v2.json",
		schema:     "tetra.memrt.process-root-layout.v2",
		digest:     "c0af2b45eb58f91707dfda21e31ccaa0f128fad658b0a2e3e3b585d0dfb6aa33",
		entryID:    "6b4c7e075ec09d5a1e66be086587ae7562c14684b9aa6f8a94636b95f87f3189",
		taskDomain: "fe95a3be2a5e8a9565e343e0cdd2f49f1043b4a37c35baeae144dddb46e9f69b",
	},
	{
		locator:    "docs/contracts/memory/memrt-typed-owner-directory-layout.v2.json",
		schema:     "tetra.memrt.typed-owner-directory-layout.v2",
		digest:     "91baf082ea2cf652bf8bb26c8254469ea360f6afdddbe0498a1bfec2f1ff6ab0",
		entryID:    "894f2c4674965d3f28e485dd9bbb7071b49e9f1e5754c33d94ca1fc1eea02b70",
		taskDomain: "38a8e5146409f4578ae6169db0eb1b3952a6d4e3dc9b0d350e49b1844454cb35",
	},
}

type memoryRuntimeV2ProviderSymbol struct {
	ContractSHA256 string `json:"contract_sha256"`
	Module         string `json:"module"`
	Name           string `json:"name"`
	ParamSlots     int    `json:"param_slots"`
	ReturnSlots    int    `json:"return_slots"`
	Schema         string `json:"schema"`
	Semantics      string `json:"semantics"`
	Target         string `json:"target"`
}

type memoryRuntimeV2ProviderProjection struct {
	ExtensionSymbolCount   int                             `json:"extension_symbol_count"`
	FullProviderSHA256     string                          `json:"full_provider_sha256"`
	LifecycleBindingSHA256 string                          `json:"lifecycle_binding_sha256"`
	OrderedRegistrySHA256  string                          `json:"ordered_registry_sha256"`
	PrefixSymbolCount      int                             `json:"prefix_symbol_count"`
	StatusABISHA256        string                          `json:"status_abi_sha256"`
	SymbolCount            int                             `json:"symbol_count"`
	Symbols                []memoryRuntimeV2ProviderSymbol `json:"symbols"`
}

// The rendered shape is closed by
// docs/contracts/memory/memory-contract-projection.v1.schema.json: the fields
// below are the whole document, in the JCS key order the schema fixes.

type memoryRuntimeV2ArtifactAuthority struct {
	Document      string `json:"document"`
	EntryIDSHA256 string `json:"entry_id_sha256"`
	Selector      string `json:"selector"`
}

type memoryRuntimeV2ArtifactLeaf struct {
	Schema      string   `json:"schema"`
	SHA256      string   `json:"sha256"`
	SourceLines []string `json:"source_lines"`
}

type memoryRuntimeV2ArtifactDocument struct {
	Artifact           string                           `json:"artifact"`
	Authority          memoryRuntimeV2ArtifactAuthority `json:"authority"`
	CanonicalLeaf      memoryRuntimeV2ArtifactLeaf      `json:"canonical_leaf"`
	Schema             string                           `json:"schema"`
	SchemaVersion      int                              `json:"schema_version"`
	Target             string                           `json:"target"`
	TaskDomainSchemaID string                           `json:"task_domain_schema_id"`
}

func MemoryRuntimeV2ContractArtifactLocators() []string {
	out := make([]string, len(memoryRuntimeV2ContractDescriptors))
	for index, descriptor := range memoryRuntimeV2ContractDescriptors {
		out[index] = descriptor.locator
	}
	return out
}

func GenerateMemoryRuntimeV2ContractArtifacts(
	architecture []byte,
) (map[string][]byte, error) {
	return generateMemoryRuntimeV2ContractArtifacts(
		architecture,
		extractMemoryRuntimeV2CanonicalBlock,
		renderMemoryRuntimeV2Artifact,
	)
}

func IndependentlyGenerateMemoryRuntimeV2ContractArtifacts(
	architecture []byte,
) (map[string][]byte, error) {
	blocks, err := independentlyExtractMemoryRuntimeV2CanonicalBlocks(architecture)
	if err != nil {
		return nil, err
	}
	extract := func(_ []byte, schema string) ([]string, []byte, error) {
		canonical, ok := blocks[schema]
		if !ok {
			return nil, nil, fmt.Errorf("memrt contract generator B: missing schema %q", schema)
		}
		lines := strings.Split(strings.TrimSuffix(string(canonical), "\n"), "\n")
		return lines, append([]byte(nil), canonical...), nil
	}
	return generateMemoryRuntimeV2ContractArtifacts(
		architecture,
		extract,
		independentlyRenderMemoryRuntimeV2Artifact,
	)
}

func ValidateMemoryRuntimeV2ContractArtifacts(
	architecture []byte,
	artifacts map[string][]byte,
) error {
	primary, err := GenerateMemoryRuntimeV2ContractArtifacts(architecture)
	if err != nil {
		return fmt.Errorf("validate memrt contract artifacts: primary: %w", err)
	}
	independent, err := IndependentlyGenerateMemoryRuntimeV2ContractArtifacts(architecture)
	if err != nil {
		return fmt.Errorf("validate memrt contract artifacts: independent: %w", err)
	}
	if len(primary) != len(independent) || len(artifacts) != len(primary) {
		return fmt.Errorf(
			"validate memrt contract artifacts: artifact count = %d, want %d",
			len(artifacts), len(primary),
		)
	}
	for _, locator := range MemoryRuntimeV2ContractArtifactLocators() {
		want := primary[locator]
		if !bytes.Equal(want, independent[locator]) {
			return fmt.Errorf(
				"validate memrt contract artifacts: independent bytes differ for %s",
				locator,
			)
		}
		got, ok := artifacts[locator]
		if !ok {
			return fmt.Errorf("validate memrt contract artifacts: missing %s", locator)
		}
		if !bytes.Equal(got, want) {
			return fmt.Errorf("validate memrt contract artifacts: stale or mutated %s", locator)
		}
	}
	for locator := range artifacts {
		if _, ok := primary[locator]; !ok {
			return fmt.Errorf("validate memrt contract artifacts: unexpected %s", locator)
		}
	}
	return nil
}

func ValidateMemoryRuntimeV2ProviderOrder(
	contracts []MemoryRuntimeV2SymbolContract,
) error {
	registry, err := parseMemoryRuntimeV2OrderedProviderRegistry(
		[]byte(memoryRuntimeV2OrderedProviderRegistryCanonical),
	)
	if err != nil {
		return err
	}
	want := make([]memoryRuntimeV2ProviderSymbol, 0, 12)
	for _, symbol := range registry {
		if symbol.Schema == MemoryRuntimeV2ContractSchema {
			want = append(want, symbol)
		}
	}
	if len(contracts) != len(want) {
		return fmt.Errorf(
			"memory runtime v2 provider order: extension count %d, want %d",
			len(contracts), len(want),
		)
	}
	for index, expected := range want {
		contract := contracts[index]
		if contract.Schema != expected.Schema || contract.Target != expected.Target ||
			contract.Module != expected.Module || contract.Name != expected.Name ||
			contract.ParamSlots != expected.ParamSlots ||
			contract.ReturnSlots != expected.ReturnSlots ||
			contract.Semantics != expected.Semantics ||
			hex.EncodeToString(contract.Digest[:]) != expected.ContractSHA256 {
			return fmt.Errorf(
				"memory runtime v2 provider order: slot %d does not match %s",
				index, expected.Name,
			)
		}
		if strings.Count(contract.Semantics,
			"lifecycle=sha256:"+MemoryRuntimeV2LifecycleBindingDigestHex) != 1 ||
			!strings.Contains(contract.Semantics, "lifecycle_first=") {
			return fmt.Errorf(
				"memory runtime v2 provider order: %s lacks exact lifecycle-first binding",
				contract.Name,
			)
		}
	}
	return nil
}

func ValidateMemoryRuntimeV2CallSignature(name string, signature Signature) error {
	contract, ok := MemoryRuntimeV2SymbolContractForName(name)
	if !ok {
		return fmt.Errorf("memory runtime v2 call signature: unknown symbol %q", name)
	}
	if signature.ParamSlots != contract.ParamSlots ||
		signature.ReturnSlots != contract.ReturnSlots {
		return fmt.Errorf(
			"memory runtime v2 call signature: %s has %d/%d slots, want %d/%d",
			name,
			signature.ParamSlots,
			signature.ReturnSlots,
			contract.ParamSlots,
			contract.ReturnSlots,
		)
	}
	return nil
}

func mustMemoryRuntimeV2ExtensionContracts() []MemoryRuntimeV2SymbolContract {
	registry, err := parseMemoryRuntimeV2OrderedProviderRegistry(
		[]byte(memoryRuntimeV2OrderedProviderRegistryCanonical),
	)
	if err != nil {
		panic(err)
	}
	contracts := make([]MemoryRuntimeV2SymbolContract, 0, 12)
	for _, symbol := range registry {
		if symbol.Schema != MemoryRuntimeV2ContractSchema {
			continue
		}
		contract := MemoryRuntimeV2SymbolContract{
			Schema:      symbol.Schema,
			Target:      symbol.Target,
			Module:      symbol.Module,
			Name:        symbol.Name,
			ParamSlots:  symbol.ParamSlots,
			ReturnSlots: symbol.ReturnSlots,
			Semantics:   symbol.Semantics,
			Digest:      mustMemoryRuntimeV2DigestHex(symbol.ContractSHA256),
		}
		if computed := memoryRuntimeV2ContractDigest(contract); computed != contract.Digest {
			panic(fmt.Sprintf("memory runtime v2 contract digest drift for %s", contract.Name))
		}
		contracts = append(contracts, contract)
	}
	if len(contracts) != 12 {
		panic(fmt.Sprintf("memory runtime v2 extension count %d, want 12", len(contracts)))
	}
	return contracts
}

type memoryRuntimeV2CanonicalExtractor func(
	architecture []byte,
	schema string,
) ([]string, []byte, error)

type memoryRuntimeV2ArtifactRenderer func(
	descriptor memoryRuntimeV2ContractDescriptor,
	lines []string,
	provider *memoryRuntimeV2ProviderProjection,
) ([]byte, error)

func generateMemoryRuntimeV2ContractArtifacts(
	architecture []byte,
	extract memoryRuntimeV2CanonicalExtractor,
	render memoryRuntimeV2ArtifactRenderer,
) (map[string][]byte, error) {
	if len(architecture) == 0 || !utf8.Valid(architecture) ||
		bytes.Contains(architecture, []byte{'\r'}) {
		return nil, fmt.Errorf(
			"memrt contract generator: architecture must be nonempty UTF-8 LF bytes",
		)
	}
	if err := validateMemoryRuntimeV2GeneratorAuthorities(architecture, extract); err != nil {
		return nil, err
	}
	provider, err := buildMemoryRuntimeV2ProviderProjection()
	if err != nil {
		return nil, err
	}
	artifacts := make(map[string][]byte, len(memoryRuntimeV2ContractDescriptors))
	for _, descriptor := range memoryRuntimeV2ContractDescriptors {
		lines, canonical, err := extract(architecture, descriptor.schema)
		if err != nil {
			return nil, err
		}
		if err := validateMemoryRuntimeV2CanonicalDigest(
			descriptor.schema,
			canonical,
			descriptor.digest,
		); err != nil {
			return nil, err
		}
		var projection *memoryRuntimeV2ProviderProjection
		if descriptor.schema == MemoryRuntimeV2FullProviderSchema {
			projection = provider
		}
		raw, err := render(descriptor, lines, projection)
		if err != nil {
			return nil, err
		}
		artifacts[descriptor.locator] = raw
	}
	return artifacts, nil
}

func validateMemoryRuntimeV2GeneratorAuthorities(
	architecture []byte,
	extract memoryRuntimeV2CanonicalExtractor,
) error {
	extra := []struct {
		schema string
		digest string
	}{
		{"tetra.memrt.status-abi.v2", MemoryRuntimeV2StatusABIDigestHex},
		{
			"tetra.memrt.ordered-provider-symbol-registry.v1",
			MemoryRuntimeV2OrderedProviderRegistryDigestHex,
		},
	}
	for _, authority := range extra {
		_, canonical, err := extract(architecture, authority.schema)
		if err != nil {
			return err
		}
		if err := validateMemoryRuntimeV2CanonicalDigest(
			authority.schema,
			canonical,
			authority.digest,
		); err != nil {
			return err
		}
		if authority.schema == "tetra.memrt.ordered-provider-symbol-registry.v1" &&
			!bytes.Equal(canonical, []byte(memoryRuntimeV2OrderedProviderRegistryCanonical)) {
			return fmt.Errorf(
				"memrt contract generator: production registry differs from authority",
			)
		}
	}
	if err := ValidateMemoryRuntimeV2ProviderOrder(MemoryRuntimeV2SymbolContracts()); err != nil {
		return err
	}
	full := MemoryRuntimeV2FullProviderDigest()
	if hex.EncodeToString(full[:]) != MemoryRuntimeV2FullProviderDigestHex {
		return fmt.Errorf("memrt contract generator: full-provider digest drift: %x", full)
	}
	return nil
}

func extractMemoryRuntimeV2CanonicalBlock(
	architecture []byte,
	schema string,
) ([]string, []byte, error) {
	marker := []byte("```text\nschema=" + schema + "\n")
	markerAt := bytes.Index(architecture, marker)
	if markerAt < 0 {
		return nil, nil, fmt.Errorf("memrt contract generator A: missing schema %q", schema)
	}
	if bytes.Index(architecture[markerAt+len(marker):], marker) >= 0 {
		return nil, nil, fmt.Errorf("memrt contract generator A: duplicate schema %q", schema)
	}
	start := markerAt + len("```text\n")
	endRelative := bytes.Index(architecture[start:], []byte("\n```\n"))
	if endRelative < 0 {
		return nil, nil, fmt.Errorf("memrt contract generator A: unclosed schema %q", schema)
	}
	canonical := append([]byte(nil), architecture[start:start+endRelative+1]...)
	lines := strings.Split(strings.TrimSuffix(string(canonical), "\n"), "\n")
	return lines, canonical, nil
}

func independentlyExtractMemoryRuntimeV2CanonicalBlocks(
	architecture []byte,
) (map[string][]byte, error) {
	if !bytes.HasSuffix(architecture, []byte("\n")) {
		return nil, fmt.Errorf("memrt contract generator B: architecture lacks terminal LF")
	}
	wanted := make(map[string]bool, len(memoryRuntimeV2ContractDescriptors)+2)
	for _, descriptor := range memoryRuntimeV2ContractDescriptors {
		wanted[descriptor.schema] = true
	}
	wanted["tetra.memrt.status-abi.v2"] = true
	wanted["tetra.memrt.ordered-provider-symbol-registry.v1"] = true
	blocks := make(map[string][]byte, len(wanted))
	scanner := bufio.NewScanner(bytes.NewReader(architecture))
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	inText := false
	var lines []string
	for scanner.Scan() {
		line := scanner.Text()
		if !inText {
			if line == "```text" {
				inText = true
				lines = nil
			}
			continue
		}
		if line != "```" {
			lines = append(lines, line)
			continue
		}
		inText = false
		if len(lines) == 0 || !strings.HasPrefix(lines[0], "schema=") {
			continue
		}
		schema := strings.TrimPrefix(lines[0], "schema=")
		if !wanted[schema] {
			continue
		}
		if _, duplicate := blocks[schema]; duplicate {
			return nil, fmt.Errorf("memrt contract generator B: duplicate schema %q", schema)
		}
		blocks[schema] = []byte(strings.Join(append(lines, ""), "\n"))
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("memrt contract generator B: scan architecture: %w", err)
	}
	if inText {
		return nil, fmt.Errorf("memrt contract generator B: unclosed text block")
	}
	for schema := range wanted {
		if _, ok := blocks[schema]; !ok {
			return nil, fmt.Errorf("memrt contract generator B: missing schema %q", schema)
		}
	}
	return blocks, nil
}

func renderMemoryRuntimeV2Artifact(
	descriptor memoryRuntimeV2ContractDescriptor,
	lines []string,
	_ *memoryRuntimeV2ProviderProjection,
) ([]byte, error) {
	document := memoryRuntimeV2ArtifactDocument{
		Artifact: descriptor.locator,
		Authority: memoryRuntimeV2ArtifactAuthority{
			Document:      memoryRuntimeV2ContractAuthoritySource,
			EntryIDSHA256: descriptor.entryID,
			Selector:      "schema=" + descriptor.schema,
		},
		CanonicalLeaf: memoryRuntimeV2ArtifactLeaf{
			Schema:      descriptor.schema,
			SHA256:      descriptor.digest,
			SourceLines: append([]string(nil), lines...),
		},
		Schema:             memoryRuntimeV2ProjectionSchema,
		SchemaVersion:      1,
		Target:             memoryRuntimeV2ProjectionTarget,
		TaskDomainSchemaID: memoryRuntimeV2TaskDomainPrefix + descriptor.taskDomain,
	}
	raw, err := marshalMemoryRuntimeV2Canonical(document)
	if err != nil {
		return nil, fmt.Errorf(
			"memrt contract generator A: marshal %s: %w",
			descriptor.locator,
			err,
		)
	}
	return raw, nil
}

func independentlyRenderMemoryRuntimeV2Artifact(
	descriptor memoryRuntimeV2ContractDescriptor,
	lines []string,
	_ *memoryRuntimeV2ProviderProjection,
) ([]byte, error) {
	document := map[string]any{
		"artifact": descriptor.locator,
		"authority": map[string]any{
			"document":        memoryRuntimeV2ContractAuthoritySource,
			"entry_id_sha256": descriptor.entryID,
			"selector":        "schema=" + descriptor.schema,
		},
		"canonical_leaf": map[string]any{
			"schema":       descriptor.schema,
			"sha256":       descriptor.digest,
			"source_lines": append([]string(nil), lines...),
		},
		"schema":                memoryRuntimeV2ProjectionSchema,
		"schema_version":        1,
		"target":                memoryRuntimeV2ProjectionTarget,
		"task_domain_schema_id": memoryRuntimeV2TaskDomainPrefix + descriptor.taskDomain,
	}
	raw, err := marshalMemoryRuntimeV2Canonical(document)
	if err != nil {
		return nil, fmt.Errorf(
			"memrt contract generator B: marshal %s: %w",
			descriptor.locator,
			err,
		)
	}
	return raw, nil
}

// marshalMemoryRuntimeV2Canonical writes one JCS object per artifact: sorted
// keys, no HTML escaping and exactly one terminal LF.
func marshalMemoryRuntimeV2Canonical(document any) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(document); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func buildMemoryRuntimeV2ProviderProjection() (*memoryRuntimeV2ProviderProjection, error) {
	symbols, err := parseMemoryRuntimeV2OrderedProviderRegistry(
		[]byte(memoryRuntimeV2OrderedProviderRegistryCanonical),
	)
	if err != nil {
		return nil, err
	}
	if len(symbols) != 18 {
		return nil, fmt.Errorf(
			"memrt contract generator: provider symbol count %d, want 18",
			len(symbols),
		)
	}
	return &memoryRuntimeV2ProviderProjection{
		ExtensionSymbolCount:   12,
		FullProviderSHA256:     MemoryRuntimeV2FullProviderDigestHex,
		LifecycleBindingSHA256: MemoryRuntimeV2LifecycleBindingDigestHex,
		OrderedRegistrySHA256:  MemoryRuntimeV2OrderedProviderRegistryDigestHex,
		PrefixSymbolCount:      6,
		StatusABISHA256:        MemoryRuntimeV2StatusABIDigestHex,
		SymbolCount:            18,
		Symbols:                symbols,
	}, nil
}

func parseMemoryRuntimeV2OrderedProviderRegistry(
	canonical []byte,
) ([]memoryRuntimeV2ProviderSymbol, error) {
	if !bytes.HasSuffix(canonical, []byte("\n")) || bytes.Contains(canonical, []byte{'\r'}) {
		return nil, fmt.Errorf("memory runtime v2 provider registry is not exact LF text")
	}
	lines := strings.Split(strings.TrimSuffix(string(canonical), "\n"), "\n")
	if len(lines) != 19 ||
		lines[0] != "schema=tetra.memrt.ordered-provider-symbol-registry.v1" {
		return nil, fmt.Errorf("memory runtime v2 provider registry shape is invalid")
	}
	out := make([]memoryRuntimeV2ProviderSymbol, 0, 18)
	for index, line := range lines[1:] {
		if !strings.HasPrefix(line, "symbol|") {
			return nil, fmt.Errorf(
				"memory runtime v2 provider registry row %d lacks symbol prefix",
				index,
			)
		}
		digestAt := strings.LastIndex(line, "|sha256:")
		if digestAt < 0 {
			return nil, fmt.Errorf("memory runtime v2 provider registry row %d lacks digest", index)
		}
		fields := strings.SplitN(strings.TrimPrefix(line[:digestAt], "symbol|"), "|", 7)
		if len(fields) != 7 {
			return nil, fmt.Errorf(
				"memory runtime v2 provider registry row %d has %d fields",
				index,
				len(fields),
			)
		}
		params, err := strconv.Atoi(fields[4])
		if err != nil || params < 0 {
			return nil, fmt.Errorf(
				"memory runtime v2 provider registry row %d has invalid params",
				index,
			)
		}
		returns, err := strconv.Atoi(fields[5])
		if err != nil || returns < 0 {
			return nil, fmt.Errorf(
				"memory runtime v2 provider registry row %d has invalid returns",
				index,
			)
		}
		digest := line[digestAt+len("|sha256:"):]
		if _, err := decodeMemoryRuntimeV2DigestHex(digest); err != nil {
			return nil, fmt.Errorf("memory runtime v2 provider registry row %d: %w", index, err)
		}
		symbol := memoryRuntimeV2ProviderSymbol{
			ContractSHA256: digest,
			Module:         fields[2],
			Name:           fields[3],
			ParamSlots:     params,
			ReturnSlots:    returns,
			Schema:         fields[0],
			Semantics:      fields[6],
			Target:         fields[1],
		}
		contract := MemoryRuntimeV2SymbolContract{
			Schema:      symbol.Schema,
			Target:      symbol.Target,
			Module:      symbol.Module,
			Name:        symbol.Name,
			ParamSlots:  symbol.ParamSlots,
			ReturnSlots: symbol.ReturnSlots,
			Semantics:   symbol.Semantics,
		}
		computed := memoryRuntimeV2ContractDigest(contract)
		if hex.EncodeToString(computed[:]) != digest {
			return nil, fmt.Errorf(
				"memory runtime v2 provider registry row %d digest mismatch",
				index,
			)
		}
		out = append(out, symbol)
	}
	return out, nil
}

func validateMemoryRuntimeV2CanonicalDigest(
	schema string,
	canonical []byte,
	want string,
) error {
	if !bytes.HasSuffix(canonical, []byte("\n")) || bytes.Contains(canonical, []byte{'\r'}) {
		return fmt.Errorf("memrt contract generator: schema %q is not LF terminated", schema)
	}
	digest := sha256.Sum256(canonical)
	if hex.EncodeToString(digest[:]) != want {
		return fmt.Errorf(
			"memrt contract generator: schema %q digest = %x, want %s",
			schema, digest, want,
		)
	}
	return nil
}
