package actorprogram

import (
	"crypto/sha256"
	"fmt"
)

// DispatchRoleV3 identifies one physical ABI in the query-enabled successor.
// These identities describe bytes. They do not confer linker or runtime trust.
type DispatchRoleV3 uint16

const (
	DispatchRoleActorLeafV3 DispatchRoleV3 = iota + 1
	DispatchRoleTaskLeafV3
	DispatchRoleActorDispatchV3
	DispatchRoleTaskDispatchV3
	DispatchRoleActorValidatorV3
	DispatchRoleTaskValidatorV3
	DispatchRoleFatalV3
	DispatchRoleActorTrampolineV3
	DispatchRoleTaskTrampolineV3
	DispatchRoleStartupVerifierV3
)

const dispatchRoleDomainV3 = "tetra.actor-task.program-dispatch-callabi-role.linux-x64.v3\x00"

const dispatchCallABICommonPreimageV3 = "" +
	"schema=tetra.actor-task.program-dispatch-callabi.linux-x64.v3\n" +
	"target=linux-x64-sysv-lp64\n" +
	"endian=little\n" +
	"role_count=10\n" +
	"entry_rsp_mod16=8\n" +
	"call_site_rsp_mod16=0\n" +
	"callee_saved=RBX,RBP,R12,R13,R14,R15,RSP\n" +
	"volatile=RAX,RCX,RDX,RSI,RDI,R8,R9,R10,R11,XMM0_to_XMM15,FLAGS\n" +
	"red_zone=not_authority\n" +
	"unwind=forbidden\n" +
	"df=clear_on_return_or_noreturn\n" +
	"r15=authenticated_current_WorkerLocal_or_coordinator_profile\n" +
	"hidden_memory=none_means_no_hidden_source_Memory_argument\n" +
	"authority=each_role_block_defines_its_complete_runtime_authority\n"

const dispatchActorLeafPreimageV3 = "role=ACTOR_LEAF\n" +
	"symbol=__tetra_actor_program_leaf_v2_l<64-lowercase-hex-logical-digest>\n" +
	"args=EDI_entry_id,R10_exact_ActorSlot,R11_exact_P61_row,R15_WorkerLocal\n" +
	"row=first_instruction_LEA_R11_exact_row_before_other_use_or_call\n" +
	"memory=load_and_authenticate_current_ActorSlot_pair_in_leaf\n" +
	"return=EAX_source_Int_bits,RAX_high_zero\n" +
	"failure=direct_P68_fatal_noreturn\n"

const dispatchTaskLeafPreimageV3 = "role=TASK_LEAF\n" +
	"symbol=__tetra_task_program_leaf_v2_l<64-lowercase-hex-logical-digest>\n" +
	"args=EDI_entry_id,R10_exact_ActorSlot,R11_exact_P61_row,R15_WorkerLocal\n" +
	"row=first_instruction_LEA_R11_exact_row_before_other_use_or_call\n" +
	"memory=load_and_authenticate_current_Task_ActorSlot_pair_in_leaf\n" +
	"return=EAX_READY0,RAX_high_zero,complete_candidate_already_materialized\n" +
	"failure=direct_P68_fatal_noreturn\n"

const dispatchActorDispatchPreimageV3 = "role=ACTOR_DISPATCH\n" +
	"symbol=__tetra_actor_program_dispatch_v2\n" +
	"args=EDI_entry_id,R10_exact_ActorSlot,R11_exact_P61_row,R15_WorkerLocal\n" +
	"input=ACTOR_VALIDATOR_authenticated_context_only\n" +
	"preserve=R10,R11_until_selected_leaf\n" +
	"return=EAX_source_Int_bits,RAX_high_zero\n" +
	"failure=tree_to_P68_fatal_noreturn\n"

const dispatchTaskDispatchPreimageV3 = "role=TASK_DISPATCH\n" +
	"symbol=__tetra_task_program_dispatch_v2\n" +
	"args=EDI_entry_id,R10_exact_ActorSlot,R11_exact_P61_row,R15_WorkerLocal\n" +
	"input=TASK_VALIDATOR_authenticated_context_only\n" +
	"preserve=R10,R11_until_selected_leaf\n" +
	"return=EAX_READY0,RAX_high_zero\n" +
	"failure=tree_to_P68_fatal_noreturn\n"

const dispatchActorValidatorPreimageV3 = "role=ACTOR_VALIDATOR\n" +
	"symbol=__tetra_actor_program_validate_v2\n" +
	"args=none,R15_exact_current_WorkerLocal\n" +
	"authority=sealed_P68RuntimeLocatorV2_and_exact_Memory_query_companion\n" +
	"query=one_direct_query_v1_call_with_seven_exact_arguments_and_saved_R10_R11\n" +
	"query_result=only_OK_then_repeat_terminal_ticket_slot_row_checks\n" +
	"return=EAX_entry_id_high_zero,R10_exact_ActorSlot,R11_exact_P61_row\n" +
	"side_effect=exclusive_dispatch_count_0_to_1_after_full_revalidation\n" +
	"failure=direct_P68_fatal_noreturn\n"

const dispatchTaskValidatorPreimageV3 = "role=TASK_VALIDATOR\n" +
	"symbol=__tetra_task_program_validate_v2\n" +
	"args=none,R15_exact_current_WorkerLocal\n" +
	"authority=sealed_P68RuntimeLocatorV2_and_exact_Memory_query_companion\n" +
	"query=one_direct_query_v1_call_with_seven_exact_arguments_and_saved_R10_R11\n" +
	"query_result=only_OK_then_repeat_terminal_ticket_slot_row_checks\n" +
	"return=EAX_entry_id_high_zero,R10_exact_ActorSlot,R11_exact_P61_row\n" +
	"side_effect=exclusive_dispatch_count_0_to_1_after_full_revalidation\n" +
	"failure=direct_P68_fatal_noreturn\n"

const dispatchFatalPreimageV3 = "role=FATAL\n" +
	"symbol=__tetra_actor_task_program_dispatch_corrupt_v2\n" +
	"args=none,R15_only_for_evidence_classification\n" +
	"hidden_memory=none\n" +
	"return=noreturn\n" +
	"effect=one_raw_write_fd2_exact38_then_raw_exit_group70\n" +
	"failure=exit_group70_is_unconditional\n"

const dispatchActorTrampolinePreimageV3 = "role=ACTOR_TRAMPOLINE\n" +
	"symbol=__tetra_actor_program_entry_trampoline_v2\n" +
	"args=none,R15_exact_current_WorkerLocal\n" +
	"code=exact_22_byte_trampoline_v2\n" +
	"return=EAX_source_Int_bits,RAX_high_zero\n" +
	"failure=validator_or_dispatch_P68_fatal_noreturn\n"

const dispatchTaskTrampolinePreimageV3 = "role=TASK_TRAMPOLINE\n" +
	"symbol=__tetra_task_program_entry_trampoline_v2\n" +
	"args=none,R15_exact_current_WorkerLocal\n" +
	"code=exact_22_byte_trampoline_v2\n" +
	"return=EAX_READY0,RAX_high_zero\n" +
	"failure=validator_or_dispatch_P68_fatal_noreturn\n"

const dispatchStartupVerifierPreimageV3 = "role=STARTUP_VERIFIER\n" +
	"symbol=__tetra_actor_task_program_startup_verify_v2\n" +
	"args=none,R15_exact_LIFECYCLE_COORDINATOR_WorkerLocal\n" +
	"authority=RTM_v1_authenticated_coordinator_R15_and_three_manifest_capabilities" +
	"\n" +
	"provenance=P68BuiltinObjectPermitV2\n" +
	"query=authenticate_exact_companion_Code_ABI_and_both_validator_edges\n" +
	"return=EAX0,RAX_high_zero\n" +
	"side_effect=sole_locator_fill_hash_seal_rehash_before_Actor_admission\n" +
	"failure=direct_P68_fatal_noreturn\n"

const builtinPermitPreimageV2 = "schema=tetra.actor-task.p68-builtin-object-permit.linux-x64.v2\n" +
	"target=linux-x64-sysv-lp64\n" +
	"creation=after_ordinary_object_validation_requirement_closure_and_complete_LTO" +
	"\n" +
	"serialization=forbidden\n" +
	"lifetime=single_link_transaction_consume_once_then_erase\n" +
	"unit_count=1\n" +
	"role_count=6\n" +
	"role1=ACTOR_TRAMPOLINE\n" +
	"role2=TASK_TRAMPOLINE\n" +
	"role3=ACTOR_VALIDATOR\n" +
	"role4=TASK_VALIDATOR\n" +
	"role5=FATAL\n" +
	"role6=STARTUP_VERIFIER\n" +
	"input=toolchain_embedded_preinjection_object_section_SymbolV8_relocation_diges" +
	"ts\n" +
	"output=one_in_memory_TOBJv8_derived_trusted_unit\n" +
	"ordinary_provider=reject\n" +
	"duplicate_provider=reject\n" +
	"reserved_name_substitution=reject\n" +
	"terminal_sentinel=one_unowned_0xCC_after_last_Code_end_marker\n" +
	"query_companion_count=1\n" +
	"query_symbol=__tetra_memrt_actor_task_binding_query_v1\n" +
	"query_contract_sha256=c52f667218e3310232983aaa5f4b7366b9596f248cc2c6761a81e554" +
	"3b4b0504\n" +
	"query_physical_sha256=36db95a39cca89fca24fa871556cc75bcc91e7ebb8b886ff3d450851" +
	"762b5a14\n" +
	"outgoing_inter_role_calls=two_per_trampoline_and_one_query_call_per_validator\n" +
	"private_query_root_sites=one_in_exact_companion_none_in_validators\n" +
	"startup_privileged_capability_sites=exactly_three_unchanged\n" +
	"local_helpers=owned_Code_only_no_symbol_no_import_exact_redecoded_direct_edges" +
	"\n" +
	"old_permit_or_role_abi=reject\n"

const runtimeLocatorLayoutPreimageV2 = "schema=tetra.actor.p68-runtime-locator-layout.v2\n" +
	"target=linux-x64\n" +
	"P68RuntimeLocatorV2|size=832|align=64|page_extent=4096|tail_zero=3312\n" +
	"0|abi_version|u32=2\n" +
	"4|locator_bytes|u32=832\n" +
	"8|target_id|u32=1\n" +
	"12|flags|u32=0\n" +
	"16|actor_mapping_base|u64_page_aligned_nonzero\n" +
	"24|actor_mapping_bytes|u64=3670016\n" +
	"32|actor_row_bytes|u32=896\n" +
	"36|actor_row_count|u32=4096\n" +
	"40|actor_mapping_generation|u64_nonzero_nonwrapping\n" +
	"48|composite_layout_digest|bytes32_exact_kind13\n" +
	"80|integrated_runtime_digest|bytes32_exact_kind32\n" +
	"112|directory_control_generation|u64=1\n" +
	"120|actor_entry_control_generation|u64=1\n" +
	"128|typed_owner_directory_layout_digest|bytes32_nonzero\n" +
	"160|ticket_arena_base|u64_page_aligned_nonzero\n" +
	"168|ticket_arena_bytes|u64=1572864\n" +
	"176|ticket_row_bytes|u32=192\n" +
	"180|ticket_row_count|u32=8192\n" +
	"184|activation_ticket_count|u32=4096\n" +
	"188|reserved_zero0|u32=0\n" +
	"192|ticket_layout_digest|bytes32_exact_ExecutionKernelLayoutV1\n" +
	"224|activation_descriptor_digest|bytes32_nonzero\n" +
	"256|execution_kernel_combined_digest|bytes32_nonzero\n" +
	"288|program_registry_base|u64_aligned64_nonzero\n" +
	"296|program_registry_bytes|u64=128_plus_row_count_times448\n" +
	"304|program_registry_digest|bytes32_exact_P61\n" +
	"336|provider_directory_base|u64_aligned64_nonzero\n" +
	"344|provider_directory_bytes|u64=1280\n" +
	"352|provider_directory_digest|bytes32_nonzero\n" +
	"384|leaf_directory_base|u64_aligned64_nonzero\n" +
	"392|leaf_directory_bytes|u64=128_plus_row_count_times192\n" +
	"400|leaf_directory_digest|bytes32_nonzero\n" +
	"432|dispatch_proof_base|u64_aligned64_nonzero\n" +
	"440|dispatch_proof_bytes|u64=64\n" +
	"448|dispatch_proof_digest|bytes32_sha256_exact64\n" +
	"480|target_note_v3_base|u64_aligned64_nonzero\n" +
	"488|target_note_v3_bytes|u64=224\n" +
	"496|target_note_v3_digest|bytes32_nonzero\n" +
	"528|provider_bound_plan_v3_digest|bytes32_nonzero\n" +
	"560|capability_union_digest|bytes32_nonzero\n" +
	"592|call_shape_table_digest|bytes32_nonzero\n" +
	"624|actor_entry_abi_digest|bytes32_exact_kind31\n" +
	"656|actor_runtime_integrated_digest|bytes32_exact_kind32\n" +
	"688|locator_digest|bytes32_self_zero\n" +
	"720|query_contract_digest|bytes32_exact_query_v1\n" +
	"752|query_physical_digest|bytes32_exact_query_v1\n" +
	"784|reserved_zero1|bytes48_zero\n" +
	"content_domain|tetra.actor-task-program-runtime-locator.linux-x64.v2_NUL\n" +
	"lifecycle|startup_verifier_fill_hash_mprotect_R_NX_rehash_before_admission\n" +
	"lifetime|never_reopen_rebind_or_unmap_before_process_exit\n" +
	"authority|startup_verifier_three_manifest_capabilities_and_validators_read_onl" +
	"y\n"

// DispatchRoleCallABIDigestV3 rejects unassigned roles, including zero.
func DispatchRoleCallABIDigestV3(role DispatchRoleV3) (DigestV1, error) {
	block, err := dispatchRolePreimageV3(role)
	if err != nil {
		return DigestV1{}, err
	}
	return sha256.Sum256([]byte(
		dispatchRoleDomainV3 + dispatchCallABICommonPreimageV3 + block,
	)), nil
}

func dispatchRolePreimageV3(role DispatchRoleV3) (string, error) {
	switch role {
	case DispatchRoleActorLeafV3:
		return dispatchActorLeafPreimageV3, nil
	case DispatchRoleTaskLeafV3:
		return dispatchTaskLeafPreimageV3, nil
	case DispatchRoleActorDispatchV3:
		return dispatchActorDispatchPreimageV3, nil
	case DispatchRoleTaskDispatchV3:
		return dispatchTaskDispatchPreimageV3, nil
	case DispatchRoleActorValidatorV3:
		return dispatchActorValidatorPreimageV3, nil
	case DispatchRoleTaskValidatorV3:
		return dispatchTaskValidatorPreimageV3, nil
	case DispatchRoleFatalV3:
		return dispatchFatalPreimageV3, nil
	case DispatchRoleActorTrampolineV3:
		return dispatchActorTrampolinePreimageV3, nil
	case DispatchRoleTaskTrampolineV3:
		return dispatchTaskTrampolinePreimageV3, nil
	case DispatchRoleStartupVerifierV3:
		return dispatchStartupVerifierPreimageV3, nil
	default:
		return "", fmt.Errorf("Actor program dispatch v3: unassigned role %d", role)
	}
}

func BuiltinPermitContractDigestV2() DigestV1 {
	return sha256.Sum256([]byte(builtinPermitPreimageV2))
}

func RuntimeLocatorLayoutDigestV2() DigestV1 {
	return sha256.Sum256([]byte(runtimeLocatorLayoutPreimageV2))
}
