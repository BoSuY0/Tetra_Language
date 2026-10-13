# Actor/Task program dispatch v2: Memory binding authentication

Status: implementation in progress. Native dispatch selection remains disabled.
This successor was authorized on 2026-09-27. It does not promote release evidence
or change the active release authority.

## Predecessor and design choice

[Dispatch v1](actor_task_program_dispatch_v1.md) requires step 11 to authenticate
the ActorSlot Memory pair against the exact typed owner. Its sealed locator
contains no Memory lookup capability, and its permit allows only the four
trampoline calls. Nonzero pair checks cannot establish the required ownership.

This successor uses a private Memory query. Exposing Memory arenas through a
locator would also require synchronization authority over those mutable arenas.
Keeping the lookup and its lock inside Memory avoids exporting those capabilities.
The query returns a status. It never returns a root, arena pointer or new owner.

The predecessor's preimages, six provider roles, ten role ABIs, 768-byte locator,
22-byte trampolines and eighteen-symbol Memory provider remain unchanged.
A v1 object cannot gain the new edge by using the new symbol name.

## Successor integration boundary

Before native dispatch can select this path, it must have independently versioned
permit, role-ABI, provider-directory, plan and locator identities. The closed
permit-origin call set adds exactly two direct edges: ACTOR_VALIDATOR to this
query, and TASK_VALIDATOR to this query. There is no seventh P68 provider role,
new Kernel role, indirect query edge or source-visible Memory function.

The companion has one entry and one private-root relocation. The complete query
code, object fields, dependency rows and relocation must match its deterministic
constructor. The linker must additionally bind that object to the exact full
Memory provider and both exact successor validator call sites in the same image.
A module name, matching symbol digest, or ordinary object requirement profile is
insufficient. Until that closure exists, private-root resolution must fail.

Each validator derives all seven arguments from its authenticated locator and
activation context. It saves and restores its range-proven slot and P61 row
across the SysV call. Every non-OK status goes directly to P68 fatal. After OK,
the validator repeats step 12 before dispatch-count publication or source access.
The query does not replace ticket, WorkerLocal, lifecycle, program-row or leaf
validation. The existing leaf revalidation and SHSTK call/return rules still apply.

## Query proof

The query holds a typed-owner directory operation and the Memory registry lock.
It checks the directory schema, generation, reserved fields and bound classes.
It resolves the exact Actor/Task composite row from the bounded owner handle,
then compares the caller's expected row address and full mapping generation.
It authenticates the Actor Runtime owner through its independent Runtime row,
integrated digest, domain and allocator authority.

The child domain must be OPEN. Its kind, full owner identity, fixed budget and
process parent pair must match. Its allocator authority must be ACTIVE, carry
the exact ordinal and generation, name that domain, and match the provider,
issuer epoch and complete provider digest. The ActorSlot must contain the exact
full slot generation, kind and complete pair. Before success, the query rereads
the owner row, Runtime row and directory entry identities.

This is a Memory binding snapshot. It does not acquire activation ownership.
In particular, a successful query alone does not authorize an INITIALIZING,
closing, cancelled, stale-ticket or wrong-worker activation.

The query has no allocation, callbacks, telemetry update or persistent ownership
change. Its only shared writes are temporary synchronization. Every return
releases its registry lock and directory operation. It never calls domain_open,
domain_close, allocate or domain_move as a query substitute.

## Exact symbol contract v1

SHA-256: `c52f667218e3310232983aaa5f4b7366b9596f248cc2c6761a81e5543b4b0504`.

```text
schema=tetra.memrt.actor-task-binding-query.symbol-contract.v1
target=linux-x64
module=tetra.memrt.actor-task-binding-query.v1
name=__tetra_memrt_actor_task_binding_query_v1
param_slots=7
return_slots=1
parameters=domain,authority,owner_kind,owner_handle,owner_generation,actor_slot,mapping_generation
owner_kind=ACTOR_or_TASK_only
owner_handle=ActorSlot_ordinal_plus_one_in_1_to_4096
owner_generation=complete_nonzero_u64_not_truncated_lifecycle_generation
actor_slot=exact_range_checked_composite_base_for_owner_handle
mapping_generation=exact_nonzero_Actor_directory_and_Runtime_owner_generation
authority=exact_private_Memory_root_from_authenticated_same_image_companion
proof=ACTIVE_typed_directory_and_Runtime_owner_then_OPEN_domain_and_ACTIVE_allocator_authority
domain=exact_kind_owner_handle_owner_generation_fixed_budget_and_process_parent_pair
row=exact_ActorSlot_kind_full_generation_and_complete_domain_authority_pair
revalidation=owner_row_Runtime_row_and_directory_entries_before_success
locking=temporary_directory_operation_and_registry_lock_released_on_every_return
persistent_mutation=none
allocation=none
telemetry=unchanged
callbacks=none
result=MemoryRuntimeV2_status_only_no_pointer_or_owner_capability
activation_authority=none_requires_successor_P68_ticket_worker_row_and_final_revalidation
failure=non_OK_never_substitutes_process_binding
visibility=private_successor_P68_validators_only
selection=disabled_until_exact_same_image_query_and_successor_dispatch_trust_closure
memory_full_provider_membership=forbidden
kernel_extension_membership=forbidden
```

## Exact physical ABI v1

SHA-256: `36db95a39cca89fca24fa871556cc75bcc91e7ebb8b886ff3d450851762b5a14`.

```text
tetra.memrt.actor-task-binding-query.physical-abi.v1
target=linux-x64-sysv
rdi=domain_u64
rsi=authority_u64
rdx=owner_kind_u64
rcx=owner_handle_u64
r8=owner_generation_u64
r9=actor_slot_u64
rsp_plus_8_on_entry=mapping_generation_u64
results=rax:MemoryRuntimeV2_status_u64
hidden_memory=none
caller_rsp_mod16_before_call=0
callee_rsp_mod16_on_entry=8
direction_flag=clear_on_entry_and_return
red_zone=forbidden
fs_base=unchanged
r15=unchanged_opaque_not_authority
caller_saved=rax,rcx,rdx,rsi,rdi,r8,r9,r10,r11
callee_saved=rbx,rbp,r12,r13,r14,r15
```

## Versioned dispatch identities

The successor uses CallABI v3, builtin permit v2 and locator v2. The unchanged
22-byte trampoline grammar keeps its v2 name. P61, kind 31, kind 32 and RTM v1
retain their existing contracts. There is no RTM v2 extension.

The six provider roles keep their numeric values. Their physical ABI digests
come from the ten successor roles below. A predecessor ABI or permit is rejected.
These payload identities alone never confer linker provenance.

### CallABI v3

Common SHA-256: `e4e2dcd880e9a997048b9ceca9cd3ea8954048c4727a48adb6f37d31ce9d71f2`.

<!-- P68-V2-DIGEST callabi-common START -->
```text
schema=tetra.actor-task.program-dispatch-callabi.linux-x64.v3
target=linux-x64-sysv-lp64
endian=little
role_count=10
entry_rsp_mod16=8
call_site_rsp_mod16=0
callee_saved=RBX,RBP,R12,R13,R14,R15,RSP
volatile=RAX,RCX,RDX,RSI,RDI,R8,R9,R10,R11,XMM0_to_XMM15,FLAGS
red_zone=not_authority
unwind=forbidden
df=clear_on_return_or_noreturn
r15=authenticated_current_WorkerLocal_or_coordinator_profile
hidden_memory=none_means_no_hidden_source_Memory_argument
authority=each_role_block_defines_its_complete_runtime_authority
```
<!-- P68-V2-DIGEST callabi-common END -->

Each role digest is SHA-256 of the exact UTF-8 bytes of the domain
`tetra.actor-task.program-dispatch-callabi-role.linux-x64.v3\0`,
followed by the common block, then that role block. Each block ends with LF.

<!-- P68-V2-DIGEST callabi-roles START -->
```text
role=ACTOR_LEAF
symbol=__tetra_actor_program_leaf_v2_l<64-lowercase-hex-logical-digest>
args=EDI_entry_id,R10_exact_ActorSlot,R11_exact_P61_row,R15_WorkerLocal
row=first_instruction_LEA_R11_exact_row_before_other_use_or_call
memory=load_and_authenticate_current_ActorSlot_pair_in_leaf
return=EAX_source_Int_bits,RAX_high_zero
failure=direct_P68_fatal_noreturn

role=TASK_LEAF
symbol=__tetra_task_program_leaf_v2_l<64-lowercase-hex-logical-digest>
args=EDI_entry_id,R10_exact_ActorSlot,R11_exact_P61_row,R15_WorkerLocal
row=first_instruction_LEA_R11_exact_row_before_other_use_or_call
memory=load_and_authenticate_current_Task_ActorSlot_pair_in_leaf
return=EAX_READY0,RAX_high_zero,complete_candidate_already_materialized
failure=direct_P68_fatal_noreturn

role=ACTOR_DISPATCH
symbol=__tetra_actor_program_dispatch_v2
args=EDI_entry_id,R10_exact_ActorSlot,R11_exact_P61_row,R15_WorkerLocal
input=ACTOR_VALIDATOR_authenticated_context_only
preserve=R10,R11_until_selected_leaf
return=EAX_source_Int_bits,RAX_high_zero
failure=tree_to_P68_fatal_noreturn

role=TASK_DISPATCH
symbol=__tetra_task_program_dispatch_v2
args=EDI_entry_id,R10_exact_ActorSlot,R11_exact_P61_row,R15_WorkerLocal
input=TASK_VALIDATOR_authenticated_context_only
preserve=R10,R11_until_selected_leaf
return=EAX_READY0,RAX_high_zero
failure=tree_to_P68_fatal_noreturn

role=ACTOR_VALIDATOR
symbol=__tetra_actor_program_validate_v2
args=none,R15_exact_current_WorkerLocal
authority=sealed_P68RuntimeLocatorV2_and_exact_Memory_query_companion
query=one_direct_query_v1_call_with_seven_exact_arguments_and_saved_R10_R11
query_result=only_OK_then_repeat_terminal_ticket_slot_row_checks
return=EAX_entry_id_high_zero,R10_exact_ActorSlot,R11_exact_P61_row
side_effect=exclusive_dispatch_count_0_to_1_after_full_revalidation
failure=direct_P68_fatal_noreturn

role=TASK_VALIDATOR
symbol=__tetra_task_program_validate_v2
args=none,R15_exact_current_WorkerLocal
authority=sealed_P68RuntimeLocatorV2_and_exact_Memory_query_companion
query=one_direct_query_v1_call_with_seven_exact_arguments_and_saved_R10_R11
query_result=only_OK_then_repeat_terminal_ticket_slot_row_checks
return=EAX_entry_id_high_zero,R10_exact_ActorSlot,R11_exact_P61_row
side_effect=exclusive_dispatch_count_0_to_1_after_full_revalidation
failure=direct_P68_fatal_noreturn

role=FATAL
symbol=__tetra_actor_task_program_dispatch_corrupt_v2
args=none,R15_only_for_evidence_classification
hidden_memory=none
return=noreturn
effect=one_raw_write_fd2_exact38_then_raw_exit_group70
failure=exit_group70_is_unconditional

role=ACTOR_TRAMPOLINE
symbol=__tetra_actor_program_entry_trampoline_v2
args=none,R15_exact_current_WorkerLocal
code=exact_22_byte_trampoline_v2
return=EAX_source_Int_bits,RAX_high_zero
failure=validator_or_dispatch_P68_fatal_noreturn

role=TASK_TRAMPOLINE
symbol=__tetra_task_program_entry_trampoline_v2
args=none,R15_exact_current_WorkerLocal
code=exact_22_byte_trampoline_v2
return=EAX_READY0,RAX_high_zero
failure=validator_or_dispatch_P68_fatal_noreturn

role=STARTUP_VERIFIER
symbol=__tetra_actor_task_program_startup_verify_v2
args=none,R15_exact_LIFECYCLE_COORDINATOR_WorkerLocal
authority=RTM_v1_authenticated_coordinator_R15_and_three_manifest_capabilities
provenance=P68BuiltinObjectPermitV2
query=authenticate_exact_companion_Code_ABI_and_both_validator_edges
return=EAX0,RAX_high_zero
side_effect=sole_locator_fill_hash_seal_rehash_before_Actor_admission
failure=direct_P68_fatal_noreturn
```
<!-- P68-V2-DIGEST callabi-roles END -->

- `ACTOR_LEAF`: `29f4fce596c92e11429bb13acce9cdcbf7a09ea2e03012ea40e9536abaa58d01`.
- `TASK_LEAF`: `4d73866619ec028ade9e38739167e7fc5dffb4dcea0ecbce85246ff37813f38e`.
- `ACTOR_DISPATCH`: `c6f05bb07494bbb92e460b18f5b1ef15d89f337f0eff4a4344529d0a30bb27ee`.
- `TASK_DISPATCH`: `9178fb0d8bd25130a9acdeab3e72708f2df7b226422ec5455a5410f50d1dcb68`.
- `ACTOR_VALIDATOR`: `cf43ee714e5fcba5586621be2e9e682fff4d2e0f29aeda1b4233204812bd7ed5`.
- `TASK_VALIDATOR`: `edecc4e02d0e04e5ca2774f67e6c7b00116cc6e79958436b2bf544ca8c3443e8`.
- `FATAL`: `0c33d677d91236a9342793394a7f1933ac827723a6c36db3883343478002012b`.
- `ACTOR_TRAMPOLINE`: `cfaca81e0477e550b002dcbd5ba4537121bb484db0acd1078fd7f97a03d2e465`.
- `TASK_TRAMPOLINE`: `5575718d093c7475277e3062f73ea199c183c4f4850cd35c6b6bd1a5a433bb67`.
- `STARTUP_VERIFIER`: `c61a57ac92a86af4267773e6f4facd8f8b6a52bbac0e600be2cb5a3eab315c9b`.

### Builtin permit v2

SHA-256: `1778d26161f31173037bd55f8e56ce24cdeab99a132f7dd375c08d3a059b91f4`.

The four trampoline calls remain exact. Each validator adds exactly one query
call. The startup verifier retains exactly three privileged capability sites.
An owned local helper has no symbol, import or cross-slice target. Its direct
edges must be independently decoded inside the authenticated Code extent.
This does not allow another provider role or another imported call.
The query companion is authenticated separately and has one private-root site.

<!-- P68-V2-DIGEST builtin-permit START -->
```text
schema=tetra.actor-task.p68-builtin-object-permit.linux-x64.v2
target=linux-x64-sysv-lp64
creation=after_ordinary_object_validation_requirement_closure_and_complete_LTO
serialization=forbidden
lifetime=single_link_transaction_consume_once_then_erase
unit_count=1
role_count=6
role1=ACTOR_TRAMPOLINE
role2=TASK_TRAMPOLINE
role3=ACTOR_VALIDATOR
role4=TASK_VALIDATOR
role5=FATAL
role6=STARTUP_VERIFIER
input=toolchain_embedded_preinjection_object_section_SymbolV8_relocation_digests
output=one_in_memory_TOBJv8_derived_trusted_unit
ordinary_provider=reject
duplicate_provider=reject
reserved_name_substitution=reject
terminal_sentinel=one_unowned_0xCC_after_last_Code_end_marker
query_companion_count=1
query_symbol=__tetra_memrt_actor_task_binding_query_v1
query_contract_sha256=c52f667218e3310232983aaa5f4b7366b9596f248cc2c6761a81e5543b4b0504
query_physical_sha256=36db95a39cca89fca24fa871556cc75bcc91e7ebb8b886ff3d450851762b5a14
outgoing_inter_role_calls=two_per_trampoline_and_one_query_call_per_validator
private_query_root_sites=one_in_exact_companion_none_in_validators
startup_privileged_capability_sites=exactly_three_unchanged
local_helpers=owned_Code_only_no_symbol_no_import_exact_redecoded_direct_edges
old_permit_or_role_abi=reject
```
<!-- P68-V2-DIGEST builtin-permit END -->

### Runtime locator v2

Layout SHA-256: `c419997ad20c2aa2b399e07bc90d3ec80a80977c93f00b6956f4468685d6c315`.

The page remains 4096 bytes. The logical extent grows to 832 bytes. The content
digest covers the exact logical extent with bytes 688..719 zeroed. Bytes
784..4095 must remain zero, even when an attacker recomputes the digest.
The two query digests are exact constants. The ticket digest now binds the
whole ExecutionKernelLayoutV1, including KernelTicketSlotV1.
The integrated Actor Runtime digest must match the actual Runtime owner 3
contract. Both directory control generations are exactly 1, as required by
the native Memory query.
All named extents must be non-overflowing and pairwise disjoint.

The locator carries no Memory arena pointer, registry lock or allocation
capability. Its parser checks payload identity; only the authenticated native
startup verifier may establish that the page is sealed and usable as authority.
A self-consistent page built by ordinary code is never sufficient.

<!-- P68-V2-DIGEST locator-layout START -->
```text
schema=tetra.actor.p68-runtime-locator-layout.v2
target=linux-x64
P68RuntimeLocatorV2|size=832|align=64|page_extent=4096|tail_zero=3312
0|abi_version|u32=2
4|locator_bytes|u32=832
8|target_id|u32=1
12|flags|u32=0
16|actor_mapping_base|u64_page_aligned_nonzero
24|actor_mapping_bytes|u64=3670016
32|actor_row_bytes|u32=896
36|actor_row_count|u32=4096
40|actor_mapping_generation|u64_nonzero_nonwrapping
48|composite_layout_digest|bytes32_exact_kind13
80|integrated_runtime_digest|bytes32_exact_kind32
112|directory_control_generation|u64=1
120|actor_entry_control_generation|u64=1
128|typed_owner_directory_layout_digest|bytes32_nonzero
160|ticket_arena_base|u64_page_aligned_nonzero
168|ticket_arena_bytes|u64=1572864
176|ticket_row_bytes|u32=192
180|ticket_row_count|u32=8192
184|activation_ticket_count|u32=4096
188|reserved_zero0|u32=0
192|ticket_layout_digest|bytes32_exact_ExecutionKernelLayoutV1
224|activation_descriptor_digest|bytes32_nonzero
256|execution_kernel_combined_digest|bytes32_nonzero
288|program_registry_base|u64_aligned64_nonzero
296|program_registry_bytes|u64=128_plus_row_count_times448
304|program_registry_digest|bytes32_exact_P61
336|provider_directory_base|u64_aligned64_nonzero
344|provider_directory_bytes|u64=1280
352|provider_directory_digest|bytes32_nonzero
384|leaf_directory_base|u64_aligned64_nonzero
392|leaf_directory_bytes|u64=128_plus_row_count_times192
400|leaf_directory_digest|bytes32_nonzero
432|dispatch_proof_base|u64_aligned64_nonzero
440|dispatch_proof_bytes|u64=64
448|dispatch_proof_digest|bytes32_sha256_exact64
480|target_note_v3_base|u64_aligned64_nonzero
488|target_note_v3_bytes|u64=224
496|target_note_v3_digest|bytes32_nonzero
528|provider_bound_plan_v3_digest|bytes32_nonzero
560|capability_union_digest|bytes32_nonzero
592|call_shape_table_digest|bytes32_nonzero
624|actor_entry_abi_digest|bytes32_exact_kind31
656|actor_runtime_integrated_digest|bytes32_exact_kind32
688|locator_digest|bytes32_self_zero
720|query_contract_digest|bytes32_exact_query_v1
752|query_physical_digest|bytes32_exact_query_v1
784|reserved_zero1|bytes48_zero
content_domain|tetra.actor-task-program-runtime-locator.linux-x64.v2_NUL
lifecycle|startup_verifier_fill_hash_mprotect_R_NX_rehash_before_admission
lifetime|never_reopen_rebind_or_unmap_before_process_exit
authority|startup_verifier_three_manifest_capabilities_and_validators_read_only
```
<!-- P68-V2-DIGEST locator-layout END -->


### Provider directory v2

The successor retains the 128-byte header, six 192-byte rows, 16-byte Code
alignment and 65536-byte maximum owned Code slice. The magic is `TATPVD3\0`,
the header version is 2, and the permit field binds the exact v2 permit above.
The self-zeroed content domain is
`tetra.actor-task-program-provider-directory.byte-bound.linux-x64.v2\0`.
The six rows use the corresponding CallABI v3 digests. A v1 directory, old role
ABI or old permit remains invalid even after the content digest is recomputed.

The parser still checks ordered roles, exact geometry, complete Code digests,
canonical padding, nonzero identity digests and one shared pre-injection unit.
It does not prove that an edge-manifest digest describes the actual bytes.
The native provider constructor and production linker must independently decode
and authenticate those edges before they can use this payload as authority.

### Leaf directory v2

The query-enabled leaf directory has magic `TATPLD2\0`, header version 2,
a 128-byte header and one 192-byte row per unchanged P61 row. Its self-zeroed
content domain is
`tetra.actor-task-program-leaf-directory.byte-bound.linux-x64.v2\0`.
The digest field remains at bytes 48..79. Other header and row offsets retain
their predecessor meanings. Leaf role digests now use CallABI v3.

Every row binds the exact dense P61 ID, kind, operation, row digest, entry symbol
digest, leaf ABI, complete owned Code hash and relocation-manifest digest. Owned
Code is 7..65536 bytes, padded to 16 bytes with NOPs. The complete section is at
most 268435456 bytes. Each leaf begins with the exact seven-byte `LEA R11` whose
signed rel32 resolves to that leaf's P61 row at the supplied final placement.
The Code and registry extents must be aligned, nonzero, nonwrapping and disjoint.
There are no gaps between aligned leaves and no unowned section tail.

Parsing authenticates payload consistency only. A seven-byte LEA-only payload
can pass these checks; it does not implement a source body. The linker must
authenticate source constants, actual relocations, complete source semantics and
leaf origin separately. Old directory and role identities are rejected.

### Provider-bound dispatch plan v3

The balanced direct-branch grammar, median selection, 23-byte nodes, 11-byte
failure paths, 22-byte trampolines and maximum 13 comparisons remain unchanged.
The successor accepts only provider directory v2 and leaf directory v2. Its
Code and leaf sections are adjacent. Those sections, provider Code and P61 must
have checked, nonoverlapping extents. The common byte emitter receives only
validated IDs and leaf offsets; it does not apply predecessor identity rules.

The case digest domain is `tetra.actor-task-program-dispatch-case.v2\0`.
Its preimage remains the little-endian entry ID, kind and spawn operation,
followed by the entry-symbol digest, the v3 leaf ABI digest and P61 row digest.

The plan digest domain is
`tetra.actor-task-program-dispatch-plan.provider-bound.linux-x64.v3\0`.
Its preimage is the provider-directory digest, leaf-directory digest, Actor
dispatch CallABI v3 digest, Task dispatch CallABI v3 digest, Actor count as u32,
canonical Actor tree, Task count as u32 and canonical Task tree, in that order.
The 64-byte proof remains the plan digest followed by the unchanged P61 digest.
Validation reconstructs all Code bytes, direct-edge metadata, trees and proof.

### ActorProgramTargetNoteV3 join

The successor uses reserved symbol `__tetra_actor_program_target_note_v3` and
section `.note.tetra.actor.program.v3`. Its immutable, 64-aligned RData record
retains the predecessor's 224-byte geometry:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 4 | ABI version 3 |
| 4 | 4 | record bytes 224 |
| 8 | 4 | target ID 1 |
| 12 | 4 | zero flags |
| 16 | 32 | exact kind-31 Actor entry ABI digest |
| 48 | 32 | exact Actor integrated-runtime digest |
| 80 | 32 | concrete call-shape table digest |
| 112 | 32 | unchanged P61 registry digest |
| 144 | 32 | provider-bound plan-v3 digest |
| 176 | 32 | final capability-union digest |
| 208 | 4 | call-shape row count, 1..65535 |
| 212 | 4 | P61 row count, 0..4096 |
| 216 | 8 | zero reserved bytes |

The external note digest is SHA-256 of
`tetra.actor-program-target-note.linux-x64.v3\0` followed by all 224 bytes.
The constructor revalidates P61, the complete dispatch plan and its bound
directories. The full join validator compares every note byte against those
inputs and the supplied shape-table/union identities. The caller must prove
those identities from the actual immutable artifacts. Parsing a nonzero digest
does not prove that its corresponding artifact exists or has valid provenance.
Predecessor record versions are rejected. Production injection and stale-symbol
checks remain part of the unfinished linker/startup closure.

## Remaining acceptance

### Native implementation checkpoint

`buildruntime/actorprogramrt` now emits the private native locator check used by
the future validator/startup slices. Its input is a trusted readable locator-page
capability in RDI. It returns EAX zero only after native SHA-256 verification,
exact schema and authority checks, full-page reserved-zero checks, bounded
registry geometry, and non-overlapping extents. It preserves the SysV saved
registers and stack. It never dereferences a contained mapping base.

This helper has no TOBJ symbol, imported call or root relocation. Its SHA-256
code and direct helper calls stay inside the owned fragment. Embedding it does
not grant a permit. The authenticated caller must establish the read-only page
and must still prove the worker, ticket, row, Memory query and final revalidation.

The native FATAL constructor emits one `write(2, exact_message, 38)` followed by
unconditional `exit_group(70)`. It does not inspect TLS or source state. Its
message is a separate read-only payload with a checked direct RIP-relative LEA.
Native probes verify the exact diagnostic and exit status, including EBADF and
EFAULT from the write. No retry or alternate diagnostic path is emitted.

The probes use RX Code and separate read-only payloads. They check callee-saved
registers, stack balance, status zero extension, both digest and structural
mutation rejection, and adjacent non-overlapping extents. They do not enable
SHSTK, authenticate a complete provider or establish Actor/Task activation.

### Worker identity and fresh activation checkpoint

The private worker check requires the exact public READY Kernel CPU tuple. It
uses read-only `ARCH_GET_FS` to compare the actual FS base with FS:0 and the
binding row. FS:32, R15 and WorkerLocal.self must agree. The physical ID derives
the RuntimeGlobal and both fixed-arena rows before the binding pointer is read.
The complete Memory, maintenance and Kernel digests must match. This helper
does not read private Memory TLS fields or use FS:24 as an Actor binding.

Native fixture probes cover main/helper CPU identities, first/interior/last
workers, full-width identities and forged joint FS:0/binding substitutions.
A separate real linked executable runs this check after the unchanged native
Memory/Kernel bootstrap. It reaches the lifecycle evidence stop and exits zero
after continuation. This proves compatibility with the main-worker producer;
it does not prove native Actor/Task dispatch or helper-worker scheduling.

The fresh-activation snapshot helper takes an already authenticated worker and
sealed locator. It range-checks current_actor before reading the slot, accepts
only an exact 896-byte composite base, and derives the sole corresponding
192-byte activation ticket. It validates CLAIMED control, the complete owner
generation, descriptor digest and storage, kind, program ID, RUNNING worker,
cancel state and fresh-entry fields. It reads no program state or payload and
does not increment dispatch_count. Failure clears every private output.

The successor resolves two predecessor generation ambiguities against the
current Kernel ticket and scheduler producers:

- The locator has no ticket-map generation field. Mapping authority comes from
  the sealed locator and its non-rebinding lifetime. The per-row 32-bit ticket
  generation must be nonzero and below the activation terminal threshold. Its
  control, handle, descriptor and cancel word must agree exactly.
- The full 64-bit slot generation must equal the ticket owner generation and
  descriptor owner generation. The separate 48-bit RUNNING lifecycle generation
  must equal the nonzero descriptor preclaim generation plus one. Neither is
  truncated or substituted for the ticket generation.

RUNNING may contain the pending-work bit; cancel, terminal, queued and cleanup
bits cannot enter this path. TURN and SYSTEM|TURN descriptors are accepted.
Cleanup descriptors and saved continuations are rejected. The snapshot rereads
ticket control/cancellation, current_actor, slot generation, lifecycle and ready
handle before returning its private tuple. The complete validator must still
validate P61, query Memory, and repeat the terminal checks before publication.

Native probes test independent generation values, both kinds, mapping edges,
reserved fields, cancellation, kind/worker substitution and pre-read rejection.
A composed fixture calls the unmodified worker, locator and activation helpers
in order. Its rows remain read-only. It is not an actual scheduler or a permit.
Consistent forged Memory pairs deliberately pass the identity-only snapshot;
the private Memory query remains mandatory to reject those pairs.

The current Go scheduler model increments dispatch_count during
`ClaimActorTurnV2`. That completed model turn is not a valid input to this
pre-publication helper. Native integration must give the complete P68 validator
sole ownership of the specified zero-to-one publication, after all proofs.
Do not decrement the model counter or accept one to manufacture entry evidence.

### Selected-row and validator constructor checkpoint

The private selected-row check now derives the dense P61 row with checked
integer bounds. It verifies header geometry and the locator's registry identity,
row metadata and kind, required/forbidden descriptor digests, and complete
kind-31, source and Memory authority digests. Native SHA-256 checks the program
key and complete row digest. The row digest must equal ActorSlot.actor_type_digest.

This is a selected-row check. Startup must authenticate the whole registry hash,
every row, immutable mapping, source constants and leaf bindings. A test corrupts
an unselected row and confirms that the selected-row helper alone cannot detect
that corruption. It cannot substitute for whole-registry startup authentication.

The kind-validator constructor now composes worker, locator, activation and row
checks. Its only unresolved external fields are one read-only locator LEA, one
Memory-query CALL and one fatal JMP. The owning provider and production linker
must authenticate those fields and every owned helper edge before selection.
No object, private-root permission or linker permit is created by construction.

Before the query, the validator saves the full activation identity, row pointer,
row digest and Memory pair on its own frame. It derives all seven query arguments
from that context. Every non-OK status enters fatal. After OK, it authenticates
the worker again, repeats activation and row checks, compares the complete saved
identities, and rechecks the current slot, ticket, mapping generation and pair.
It then performs one locked compare-and-exchange from dispatch_count zero to one.
Only the successful publication path returns the entry ID, exact slot and P61 row.

Native tests execute these constructor bytes with a test query that checks all
seven arguments and stack alignment, destroys every volatile register and counts
calls. Positive tests allow exactly one query and only the dispatch word may
change in the complete composite slot. Failure tests cover pre-query rejection,
non-OK results, coherent generation/pair changes, a fully rehashed replacement
row, and a second dispatch attempt. They verify fatal status 70 and the exact
diagnostic. Those argument-checking tests do not perform a Memory lookup.

### Actual Memory query integration checkpoint

A separate native fixture executes the unchanged validator with the actual
private Memory query. Memory creates the registered Actor/Task owner mapping,
child domain, allocator authority and current-worker TLS. Successful validation
returns the exact program, slot and P61 row, publishes dispatch once and leaves
the Memory pair intact. Actual domain closure and worker detach then succeed.
Both kinds run at owner ordinals zero and 4095.

Replacing the complete child pair with the process pair makes the real query
return STALE_HANDLE. Restoring a closed child pair in the owner row makes it
return DOMAIN_CLOSED. The validator sends both cases to fatal status 70 with the
exact diagnostic. A separate direct query probe verifies those precise statuses;
the validator body still contains exactly one query call.

The fixture publishes Kernel rows, activation tickets, P61 payload and locator.
It runs the complete native P61 content check and seals the locator page, but
its unused provider/leaf/proof/target payloads are
placeholders. Root acquisition uses the existing exact-PC test instrumentation.
These tests do not grant private-root authority, prove native scheduler/startup
publication, or authenticate the complete production same-image closure.

### Complete P61 content checkpoint

A new owned SHA-256 helper streams up to eight immutable segments. It checks
descriptor count, pointer arithmetic and the total bit-length bound before
reading input bytes. Its frame and staging buffer have fixed sizes. It has no
allocation, syscall, imported call or external relocation. The existing one-shot
SHA implementation and selected runtime provider bytes remain unchanged.

The native whole-registry helper hashes the domain prefix, header with its
self-digest replaced by zeros, and every row. It then validates all dense IDs,
schemas, descriptor sets, global authorities, program keys, row hashes, strict
key order and actual kind counts. Empty, single-row, mixed-kind and maximum
4096-row payloads have native coverage. Native mutation tests include previously
unselected rows and fully rehashed schema, authority, ordering and count errors.

The caller must authenticate the locator view, expected registry digest and
complete immutable readable extent before invoking this helper. Byte checks do
not authenticate source constants, leaf bindings, mappings or provider origin.
The helper remains unselected; complete startup publication and sealing still
need the remaining proof objects and production linker closure.

### Successor payload and startup fragment checkpoint

The v2 provider and leaf directories bind complete Code, exact role ABIs and
bounded final extents. Dispatch plan v3 binds those directories and validates
its direct-branch grammar and proof. Target note v3 joins that plan with P61,
global authorities, shape-table identity and capability-union identity. Native
dispatch probes use fixture leaves; they do not execute source or Memory calls.
The focused payload run passed 350 `actorprogram` test events, and the native
fixture run passed 98 events. Neither run selected a production provider.

The partial startup constructor now composes native authority and immutable
payload checks. Its current Code slice is 47,142 bytes, below the 65,536-byte
Code limit for this slice only. Its 61 focused named tests pass. The positive
mask tuple in those tests is synthetic: bound `0x0f`, external `0x1e`. The
current KernelCombined producer writes bound `0x0e`, external `0x1c` after
initialization. `runtimeLifecycleMasksV1` maps the required Actor/Task bound
bit 0 to external bit 1. The current producer therefore cannot pass the new
startup check. This is an intended refusal until the Actor/Task producer and
linker transition are complete.

The startup tests parse a synthetic locator in Go. They do not execute the
complete native authority, fill, seal, native locator-check and immutable-join
sequence on an authenticated mapping. The RTM coordinator caller, final
mapping provenance, no-writable-alias proof, all excluded relocation targets,
complete source and role constructors, and final Actor admission remain absent.
The current slice size does not prove the complete startup body will fit.

### Fail-closed linker prerequisite

New unselected `linkcore` helpers compare the exact Memory query and full
provider objects, six role declarations, both complete validator constructor
bodies, retained validator-query calls, final E8 targets and nonrelocation Code
bytes. A private in-memory state erases its references on first consume. The
focused linker run passed 33 test events, including final-Code, call-boundary,
query-constructor identity, replay and mutation refusals. The preparation
function still always returns an error. It does not grant the private Memory
root or select P68.

Before a ready permit can exist, the linker must authenticate every excluded
relocation field, complete role and source Code, scheduler and coordinator
callers, actual leaves, final placement and startup origin. The current linked
image has private state that this preliminary digest deliberately refuses.

The pinned trust generator later selected 29 added source files in its
producer/linker closure. All 189 earlier inventory inputs retained their
hashes. Regeneration changed only the two digest fields in the Linux and four
denial RTM headers; entry, declaration, site and provider Code identities
stayed fixed. Pinned trust, generator and validator package tests passed.
This source-closure refresh does not prove the complete P68 constructor,
permit creation or startup admission.

### Integration still required

- Build source-derived Actor and Task leaves with actual child-Memory operations
  and an authenticated P61 registry, then build the full provider and caller
  objects from closed constructors.
- Change the scheduler bridge so fresh entry publishes dispatch count zero for
  the validator's sole zero-to-one update, while resume uses its saved RIP.
  The current Go claim increments before validation and cannot be patched by
  accepting one or decrementing afterward.
- Bind the exact query companion and both validator edges through a complete
  single-use same-image linker permit. Keep private-root denial until then.
- Complete the Actor/Task profile transition, native locator check, immutable
  mapping provenance, fill/seal and no-writable-alias proof before admission.
- Run actual Actor and Task source programs with their own Memory domains and
  prove teardown, cancellation, second-entry refusal and resume behavior.
- Retain legacy dispatch refusals and opt-in Memory selection until that proof passes.

The query constructor and isolated native tests are foundation evidence only.
They do not establish a working native Actor/Task scheduler or default migration.

The successor payload constructors now cover leaf directory, dispatch plan and
target-note joins. Native probes execute the actual v3 dispatch bytes against
fixture leaves and the exact fatal body. They cover both kinds, empty and maximum
tables, mixed tables, wrong-kind and unknown IDs, exact returned row/slot values,
and saved-register/stack preservation. Fixture leaves do not access source state
or Memory. Other provider roles remain placeholders in those dispatch probes.
