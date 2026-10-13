package runtimeabi

import "crypto/sha256"

// This new private companion belongs to the P68 dispatch successor. It does
// not extend the frozen eighteen-symbol full Memory provider.
const (
	MemoryRuntimeActorBindingQueryModuleV1 = "tetra.memrt.actor-task-binding-query.v1"
	MemoryRuntimeActorBindingQuerySymbolV1 = "__tetra_memrt_actor_task_binding_query_v1"
)

const MemoryRuntimeActorBindingQueryContractDigestV1Hex = "" +
	"c52f667218e3310232983aaa5f4b7366b9596f248cc2c6761a81e5543b4b0504"

const MemoryRuntimeActorBindingQueryPhysicalDigestV1Hex = "" +
	"36db95a39cca89fca24fa871556cc75bcc91e7ebb8b886ff3d450851762b5a14"

const memoryRuntimeActorBindingQueryContractPreimageV1 = "" +
	"schema=tetra.memrt.actor-task-binding-query.symbol-contract.v1\n" +
	"target=linux-x64\n" +
	"module=tetra.memrt.actor-task-binding-query.v1\n" +
	"name=__tetra_memrt_actor_task_binding_query_v1\n" +
	"param_slots=7\n" +
	"return_slots=1\n" +
	"parameters=domain,authority,owner_kind,owner_handle,owner_generation,act" +
	"or_slot,mapping_generation\n" +
	"owner_kind=ACTOR_or_TASK_only\n" +
	"owner_handle=ActorSlot_ordinal_plus_one_in_1_to_4096\n" +
	"owner_generation=complete_nonzero_u64_not_truncated_lifecycle_generation\n" +
	"actor_slot=exact_range_checked_composite_base_for_owner_handle\n" +
	"mapping_generation=exact_nonzero_Actor_directory_and_Runtime_owner_gener" +
	"ation\n" +
	"authority=exact_private_Memory_root_from_authenticated_same_image_compan" +
	"ion\n" +
	"proof=ACTIVE_typed_directory_and_Runtime_owner_then_OPEN_domain_and_ACTI" +
	"VE_allocator_authority\n" +
	"domain=exact_kind_owner_handle_owner_generation_fixed_budget_and_process" +
	"_parent_pair\n" +
	"row=exact_ActorSlot_kind_full_generation_and_complete_domain_authority_p" +
	"air\n" +
	"revalidation=owner_row_Runtime_row_and_directory_entries_before_success\n" +
	"locking=temporary_directory_operation_and_registry_lock_released_on_ever" +
	"y_return\n" +
	"persistent_mutation=none\n" +
	"allocation=none\n" +
	"telemetry=unchanged\n" +
	"callbacks=none\n" +
	"result=MemoryRuntimeV2_status_only_no_pointer_or_owner_capability\n" +
	"activation_authority=none_requires_successor_P68_ticket_worker_row_and_f" +
	"inal_revalidation\n" +
	"failure=non_OK_never_substitutes_process_binding\n" +
	"visibility=private_successor_P68_validators_only\n" +
	"selection=disabled_until_exact_same_image_query_and_successor_dispatch_t" +
	"rust_closure\n" +
	"memory_full_provider_membership=forbidden\n" +
	"kernel_extension_membership=forbidden\n"

const memoryRuntimeActorBindingQueryPhysicalPreimageV1 = "" +
	"tetra.memrt.actor-task-binding-query.physical-abi.v1\n" +
	"target=linux-x64-sysv\n" +
	"rdi=domain_u64\n" +
	"rsi=authority_u64\n" +
	"rdx=owner_kind_u64\n" +
	"rcx=owner_handle_u64\n" +
	"r8=owner_generation_u64\n" +
	"r9=actor_slot_u64\n" +
	"rsp_plus_8_on_entry=mapping_generation_u64\n" +
	"results=rax:MemoryRuntimeV2_status_u64\n" +
	"hidden_memory=none\n" +
	"caller_rsp_mod16_before_call=0\n" +
	"callee_rsp_mod16_on_entry=8\n" +
	"direction_flag=clear_on_entry_and_return\n" +
	"red_zone=forbidden\n" +
	"fs_base=unchanged\n" +
	"r15=unchanged_opaque_not_authority\n" +
	"caller_saved=rax,rcx,rdx,rsi,rdi,r8,r9,r10,r11\n" +
	"callee_saved=rbx,rbp,r12,r13,r14,r15\n"

type MemoryRuntimeActorBindingQueryContractV1 struct {
	Target         string
	Module         string
	Name           string
	ParamSlots     int
	ReturnSlots    int
	Digest         [32]byte
	PhysicalDigest [32]byte
}

func MemoryRuntimeActorBindingQuerySymbolContractV1() MemoryRuntimeActorBindingQueryContractV1 {
	return MemoryRuntimeActorBindingQueryContractV1{
		Target: "linux-x64", Module: MemoryRuntimeActorBindingQueryModuleV1,
		Name: MemoryRuntimeActorBindingQuerySymbolV1, ParamSlots: 7, ReturnSlots: 1,
		Digest:         sha256.Sum256([]byte(memoryRuntimeActorBindingQueryContractPreimageV1)),
		PhysicalDigest: sha256.Sum256([]byte(memoryRuntimeActorBindingQueryPhysicalPreimageV1)),
	}
}

func (contract MemoryRuntimeActorBindingQueryContractV1) HasExactABI() bool {
	return contract == MemoryRuntimeActorBindingQuerySymbolContractV1()
}
