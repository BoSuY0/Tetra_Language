package runtimeabi

import "crypto/sha256"

// The backing companion is separate from the frozen eighteen-symbol Memory
// provider. These are the exact TD-004-I leaves, not selection permissions.
const (
	MemoryRuntimeIslandBackingModuleV1      = "tetra.memrt.island-backing.v1"
	MemoryRuntimeIslandConsumerModuleV2     = "tetra.runtime.island.v2"
	MemoryRuntimeIslandBackingOpenV1Symbol  = "__tetra_memrt_island_backing_open_v1"
	MemoryRuntimeIslandBackingCloseV1Symbol = "__tetra_memrt_island_backing_close_v1"
)

const MemoryRuntimeIslandBackingOpenContractDigestV1Hex = "" +
	"e2e5bd70f090ad1b634f0093f0b8f5eee5c20e6a31d5009c94ead7e93c364649"

const memoryRuntimeIslandBackingOpenContractPreimageV1 = "" +
	"schema=tetra.memrt.island-backing-open.symbol-contract.v1\n" +
	"target=linux-x64\n" +
	"module=tetra.memrt.island-backing.v1\n" +
	"name=__tetra_memrt_island_backing_open_v1\n" +
	"param_slots=9\n" +
	"return_slots=1\n" +
	"parameters=domain,authority,owner_handle,owner_generation,capability_token,cap" +
	"acity_bytes,header_bytes,flags,out32\n" +
	"island_layout_sha256=aaa5757729f33dcdf1d33a88e735364d91da88e4239d9e0564fd629b3" +
	"93cf993\n" +
	"owner=exact_ISLAND_OPENING_row_generation_epoch_token_and_complete_ACTIVE_doma" +
	"in_pair\n" +
	"capacity=0_to_2147483631_and_exact_domain_budget\n" +
	"header=32_when_flags_zero_or_4096_when_flags_DEBUG_one\n" +
	"mapping=one_private_anonymous_dedicated_mapping_even_for_zero_capacity\n" +
	"backing_bytes=checked_capacity_plus_header\n" +
	"mapped_bytes=checked_round_up_backing_bytes_to_4096\n" +
	"domain_accounting=reserve_one_live_block_and_exact_capacity_bytes_before_mmap\n" +
	"header_accounting=process_root_trusted_internal_overhead_not_domain_child\n" +
	"process_accounting=reserve_checked_capacity_plus_header_bytes_before_mmap\n" +
	"debug_governor=reserve_mapped_bytes_and_one_mapping_before_mmap\n" +
	"publication=zero_out32_then_validate_reserve_mmap_write_header_publish_direct_" +
	"metadata_write_complete_out32\n" +
	"success_suffix=caller_copies_complete_out32_then_release_publishes_owner_ACTIV" +
	"E_without_failure\n" +
	"recoverable_failure=all_zero_out32_and_exact_reverse_credit_rollback_before_st" +
	"atus\n" +
	"source_wrapper_failure=non_OK_status_after_complete_rollback_emits_island_reso" +
	"urce_exhausted_or_island_os_error_then_exit_group_70|never_returns_Island\n" +
	"post_mmap_failure=none_recoverable|integrity_fault_exit_group_70\n" +
	"status=MemoryRuntimeV2_Pack_code_low32_detail_rule\n" +
	"thread=current_attached_memrt_worker\n" +
	"callback=none\n" +
	"heap_allocation=none\n"

const MemoryRuntimeIslandBackingCloseContractDigestV1Hex = "" +
	"d6483d31e15660e237aa5199f48438e24807158962a35114f46a9982149a3056"

const memoryRuntimeIslandBackingCloseContractPreimageV1 = "" +
	"schema=tetra.memrt.island-backing-close.symbol-contract.v1\n" +
	"target=linux-x64\n" +
	"module=tetra.memrt.island-backing.v1\n" +
	"name=__tetra_memrt_island_backing_close_v1\n" +
	"param_slots=8\n" +
	"return_slots=1\n" +
	"parameters=domain,authority,owner_handle,owner_generation,capability_token,bac" +
	"king_base,allocation_token,flags\n" +
	"island_layout_sha256=aaa5757729f33dcdf1d33a88e735364d91da88e4239d9e0564fd629b3" +
	"93cf993\n" +
	"owner=exact_ISLAND_CLOSING_row_generation_epoch_token_and_complete_CLOSING_dom" +
	"ain_pair\n" +
	"preflight=validate_row_header_direct_metadata_backing_logical_mapped_used_clos" +
	"ed_gate_children_counters_and_governors_before_mutation\n" +
	"normal_step=munmap_complete_mapped_bytes\n" +
	"debug_step_1=scrub_exact_used_high_water_with_frozen_no_call_primitive\n" +
	"debug_step_2=MADV_DONTNEED_at_backing_plus_4096_length_mapped_minus_4096|skip_" +
	"length_zero\n" +
	"debug_step_3=mprotect_backing_mapped_PROT_NONE\n" +
	"failure_order=stop_at_first_failed_syscall|keep_owner_and_domain_CLOSING_autho" +
	"rity_counters_metadata_and_governor_for_same_call_retry\n" +
	"failure_visibility=trusted_cleanup_status_only|never_resume_user_code_or_retur" +
	"n_consumed_owner\n" +
	"success_suffix=after_last_syscall_no_fallible_action|debit_Island_live_block_a" +
	"nd_capacity_bytes|debit_process_capacity_plus_header_bytes|revoke_authority|pu" +
	"blish_domain_CLOSED|return_OK\n" +
	"caller_pair_clear=after_raw_OK_release_clear_authority_then_domain_acquire_ver" +
	"ify_pair_zero|before_OK_keep_complete_pair|mixed_zero_fatal\n" +
	"caller_suffix=NORMAL_clear_other_nonidentity_to_FREE_or_RETIRED|DEBUG_preserve" +
	"_mapping_identity_to_RETAINED|without_mapping_read_or_failure\n" +
	"retained_mapping=entire_mapping_PROT_NONE|header_unreadable|final_teardown_onl" +
	"y\n" +
	"status=MemoryRuntimeV2_Pack_code_low32_detail_rule\n" +
	"thread=current_attached_memrt_worker\n" +
	"callback=none\n" +
	"heap_allocation=none\n"

const MemoryRuntimeIslandBackingOpenPhysicalDigestV1Hex = "" +
	"e7ec2eff0b026dd4d81875eac09aab6d8eaa255c4317735bff545f34bce1b273"

const memoryRuntimeIslandBackingOpenPhysicalPreimageV1 = "" +
	"tetra.memrt.island-backing-open.physical-abi.v1\n" +
	"target=linux-x64-sysv\n" +
	"parameters=rdi:domain_u64,rsi:authority_u64,rdx:owner_handle_u64,rcx:owner_gen" +
	"eration_u64,r8:capability_token_u64,r9:capacity_bytes_u64,rsp_plus_8_on_entry:" +
	"header_bytes_u64,rsp_plus_16_on_entry:flags_u64,rsp_plus_24_on_entry:out32_ptr" +
	"\n" +
	"results=rax:status_u64\n" +
	"status=MemoryRuntimeV2_Pack_rax_low32_detail_rule\n" +
	"caller_rsp_mod16_before_call=0\n" +
	"callee_rsp_mod16_on_entry=8\n" +
	"direction_flag=clear_on_entry_and_return\n" +
	"red_zone=forbidden_in_runtime\n" +
	"fs_base=unchanged\n" +
	"r15=unchanged_opaque_not_authority\n" +
	"caller_saved=rax,rcx,rdx,rsi,rdi,r8,r9,r10,r11\n" +
	"callee_saved=rbx,rbp,r12,r13,r14,r15\n"

const MemoryRuntimeIslandBackingClosePhysicalDigestV1Hex = "" +
	"7820822f8fc8a9478617b625b6b292ff94d96d47e839d449c1b51db089c7ee66"

const memoryRuntimeIslandBackingClosePhysicalPreimageV1 = "" +
	"tetra.memrt.island-backing-close.physical-abi.v1\n" +
	"target=linux-x64-sysv\n" +
	"parameters=rdi:domain_u64,rsi:authority_u64,rdx:owner_handle_u64,rcx:owner_gen" +
	"eration_u64,r8:capability_token_u64,r9:backing_base_u64,rsp_plus_8_on_entry:al" +
	"location_token_u64,rsp_plus_16_on_entry:flags_u64\n" +
	"results=rax:status_u64\n" +
	"status=MemoryRuntimeV2_Pack_rax_low32_detail_rule\n" +
	"caller_rsp_mod16_before_call=0\n" +
	"callee_rsp_mod16_on_entry=8\n" +
	"direction_flag=clear_on_entry_and_return\n" +
	"red_zone=forbidden_in_runtime\n" +
	"fs_base=unchanged\n" +
	"r15=unchanged_opaque_not_authority\n" +
	"caller_saved=rax,rcx,rdx,rsi,rdi,r8,r9,r10,r11\n" +
	"callee_saved=rbx,rbp,r12,r13,r14,r15\n"

const MemoryRuntimeIslandBackingProviderDigestV1Hex = "" +
	"560b491822f05ba21e95e2b4b3d142c78ebb3f3002a9afce23a6c9522e325641"

const memoryRuntimeIslandBackingProviderPreimageV1 = "" +
	"schema=tetra.memrt.island-backing.provider-contract.v1\n" +
	"target=linux-x64\n" +
	"module=tetra.memrt.island-backing.v1\n" +
	"symbol_count=2\n" +
	"symbol_1_name=__tetra_memrt_island_backing_open_v1\n" +
	"symbol_1_contract_sha256=e2e5bd70f090ad1b634f0093f0b8f5eee5c20e6a31d5009c94ead" +
	"7e93c364649\n" +
	"symbol_1_physical_sha256=e7ec2eff0b026dd4d81875eac09aab6d8eaa255c4317735bff545" +
	"f34bce1b273\n" +
	"symbol_2_name=__tetra_memrt_island_backing_close_v1\n" +
	"symbol_2_contract_sha256=d6483d31e15660e237aa5199f48438e24807158962a35114f46a9" +
	"982149a3056\n" +
	"symbol_2_physical_sha256=7820822f8fc8a9478617b625b6b292ff94d96d47e839d449c1b51" +
	"db089c7ee66\n" +
	"island_layout_sha256=aaa5757729f33dcdf1d33a88e735364d91da88e4239d9e0564fd629b3" +
	"93cf993\n" +
	"import_authority=compiler_generated_tetra_runtime_island_v2_only\n" +
	"dynamic_lookup=forbidden\n" +
	"language_visibility=none\n" +
	"kernel_extension_membership=forbidden\n" +
	"memory_full_provider_membership=forbidden\n" +
	"dependency_rule=exact_same_link_unit_ObjectContractDigestTableV1_18_row_ISLAND" +
	"_BACKING_closure\n"

const MemoryRuntimeIslandBackingConsumerDigestV1Hex = "" +
	"ffbabbefae316b7ffa5b3b785951f54cabad54ae6b139622f81a991a4bfd2afa"

const memoryRuntimeIslandBackingConsumerPreimageV1 = "" +
	"schema=tetra.memrt.island-backing.consumer-contract.v1\n" +
	"target=linux-x64\n" +
	"consumer=tetra.runtime.island.v2\n" +
	"requirements=USES_MEMORY,OWNER_ISLAND,ISLAND_BACKING\n" +
	"required_row_count=18\n" +
	"required_exact_rows=SCALAR_SOURCE,SCALAR_PHYSICAL,SCALAR_TRAP_ABI,OBJECT_CONTR" +
	"ACT_REGISTRY_SCHEMA,MEMORY_SOURCE,MEMORY_PHYSICAL,MEMORY_CALL_ABI,MEMORY_FULL_" +
	"PROVIDER,MEMORY_DOMAIN_BINDING,MEMORY_DOMAIN_OWNER,MEMORY_ALLOCATOR_AUTHORITY," +
	"MEMORY_PROCESS_ROOT,MEMORY_TYPED_OWNER_DIRECTORY,ISLAND_OWNER_LAYOUT,ISLAND_LA" +
	"YOUT,ISLAND_BACKING_PROVIDER,ISLAND_BACKING_OPEN_PHYSICAL,ISLAND_BACKING_CLOSE" +
	"_PHYSICAL\n" +
	"selection=V2_FULL_plus_ISLAND_BACKING_V1\n" +
	"import_rule=only_two_named_symbols_from_exact_provider_digest\n" +
	"forbidden=source_import,dynamic_lookup,partial_provider,reordered_provider,Ker" +
	"nel_extension_substitution,Memory_full_symbol_19_or_20\n"

type MemoryRuntimeIslandBackingSymbolContractV1 struct {
	Target         string
	Module         string
	Name           string
	ParamSlots     int
	ReturnSlots    int
	Digest         [32]byte
	PhysicalDigest [32]byte
}

func MemoryRuntimeIslandBackingSymbolContractsV1() []MemoryRuntimeIslandBackingSymbolContractV1 {
	return []MemoryRuntimeIslandBackingSymbolContractV1{
		{
			Target: "linux-x64", Module: MemoryRuntimeIslandBackingModuleV1,
			Name: MemoryRuntimeIslandBackingOpenV1Symbol, ParamSlots: 9, ReturnSlots: 1,
			Digest:         sha256.Sum256([]byte(memoryRuntimeIslandBackingOpenContractPreimageV1)),
			PhysicalDigest: sha256.Sum256([]byte(memoryRuntimeIslandBackingOpenPhysicalPreimageV1)),
		},
		{
			Target: "linux-x64", Module: MemoryRuntimeIslandBackingModuleV1,
			Name: MemoryRuntimeIslandBackingCloseV1Symbol, ParamSlots: 8, ReturnSlots: 1,
			Digest:         sha256.Sum256([]byte(memoryRuntimeIslandBackingCloseContractPreimageV1)),
			PhysicalDigest: sha256.Sum256([]byte(memoryRuntimeIslandBackingClosePhysicalPreimageV1)),
		},
	}
}

func (contract MemoryRuntimeIslandBackingSymbolContractV1) HasExactABI() bool {
	for _, expected := range MemoryRuntimeIslandBackingSymbolContractsV1() {
		if contract == expected {
			return true
		}
	}
	return false
}

func MemoryRuntimeIslandBackingProviderDigestV1() [32]byte {
	return sha256.Sum256([]byte(memoryRuntimeIslandBackingProviderPreimageV1))
}

func MemoryRuntimeIslandBackingConsumerDigestV1() [32]byte {
	return sha256.Sum256([]byte(memoryRuntimeIslandBackingConsumerPreimageV1))
}
