# Tetra Actor/Task Composite Layout v1

Status: `DECIDED`

Decision ID: `TD-005-C`

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

This contract is the sole linker-sealed physical-layout leaf for the shared
Actor/Task owner arena. It specifies implementation work; it is not evidence
that the current runtime already implements the layout.

Terminal successor: `TD-008C-ACTOR-TERMINAL-PROOF-V1`, autonomously
adjudicated in `P181-actor-terminal-successor.md` at SHA-256
`5f4781834d0973840c51516dc9322c038efb7390636f020de4a2b0bf8ce3d6d6`.
Independent terminal reviewers were `/root/p174_memory_kernel`,
`/root/p178_actor_concurrency_oracle` and `/root/p176_surface_toolchain`;
their agent IDs are internal technical evidence, not human signatures.

## 1. Problem, current observed state, provenance and hard constraints

The decision was integrated on branch `main` at baseline commit
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09` in a dirty worktree. Existing
user-owned changes and six deleted `dumps/*` paths were not restored. Direct
authorities are `actor_language_api_v1.md`, `memory_language_api_v1.md`,
`actor_runtime_v1.md`, `actor_structured_scope_v1.md` and
`execution_kernel_memrt_binding_v1.md`.

The hard requirements are one mapping, one checked stride, one slot ordinal,
independent component lifecycles, a persistent join generation, one raw-
allocation/domain-close owner and no circular dependency on the integrated
Actor runtime digest.

Affected modules and contracts are Actor/Task lowering, runtime slot
resolution, Memory typed-owner directory ordinal 0, Runtime owner handle 3,
TOBJ kind 13, external teardown, linker notes and stale-object validation.

Independent reviewers are `/root/actor_contract_consistency_review` and
`/root/actor_contract_consistency_review/composite_union_redteam`. Their agent
IDs are internal technical evidence, not human signatures.

Source digest: `compiler/internal/actorsrt/actorsrt_core.go` =
`09e155e55a1e3b1a0f1ac2f533538f7e1191138194faaf756addbb083338bf40`.

## 2. Alternatives and weighted decision

Weights are correctness 30, security 20, ownership 20, ABI proof 15,
performance 10 and implementation cost 5.

| Alternative | Correct | Secure | Owner | ABI | Perf | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| ActorSlot-only 512-byte leaf | 8 | 8 | 5 | 5 | 10 | 5 | 41 |
| Full integrated Actor digest as layout | 25 | 17 | 18 | 7 | 8 | 4 | 79 |
| Dedicated complete composite leaf | 30 | 20 | 20 | 15 | 9 | 3 | **97** |

The dedicated complete leaf is selected. ActorSlot-only addressing omits the
join and ownership components. An integrated runtime digest is too broad for a
Memory row-layout resolver and would create avoidable digest coupling.

Rejected alternatives are the 512-byte ActorSlot-only leaf and reuse of the
integrated kind-32 digest as a row-layout identity. The former omits required
components; the latter creates semantic coupling and a digest-cycle hazard.

## 3. Selected design, invariants, ownership and lifecycle

There are exactly 4,096 process-lifetime records of 896 bytes, aligned to 64,
in one 3,670,016-byte mapping. Checked address derivation is
`base + ordinal * 896`; component addresses are record offsets 0, 512 and 640.
No component may be separately mapped, unmapped or addressed with a caller
pointer. No operation copies, compares, CASes, zeros or scrubs the whole row.

`ActorSlotV1` selects Actor with `slot_flags=0` and Task with `slot_flags=1`.
Offset 216 is the durable `program_entry_id:u32`, in `0x1000..0x1fff`, and
bytes 220..231 remain zero. Construction writes the ID and matching P61
`row_digest` at ActorSlot offset 400 before publication. Both values are
immutable for the complete live slot generation and are cleared only by the
exclusive terminal owner before reuse. Every activation descriptor carries
the same ID; mismatch among descriptor, slot and authenticated P61 row fails
before execution or terminal mutation.
`TaskJoinWaiterV1.join_generation` persists across slot incarnations. All 4,096
unpublished rows start at generation one with bytes 8..127 zero; zero is
corruption, and the first arm publishes generation two. Idle preserves offset
zero and zeros only bytes 8..127. A current generation in
1..`UINT64_MAX-2` may be checked-incremented for a recoverable/timed arm. At
`UINT64_MAX-1`, a nonterminal timed arm fails before the completion word,
component or target changes. Exactly one terminal non-timeout blocking arm may
advance `UINT64_MAX-1` to `UINT64_MAX`,
and post-ready transfer retries never rearm. At `UINT64_MAX-1` the persistent
component remains bound to the current Task and cannot serve a successor; it
retires after that Task's teardown. `UINT64_MAX` with a nonterminal result or
another same-Task-return path is corruption. Generation never wraps,
decrements or reuses.

The completion wait axis reserves value seven as `CLEARING`. A strong
full-word CAS from authenticated ARMING, NOTIFIED, TIMED_OUT or CANCELED to
CLEARING is the sole cleanup lease. PARKED and SNAPSHOTTING cannot enter
cleanup. The winner clears the exact owner target and bytes 8..127, then
release-publishes IDLE last; every loser writes nothing. A compatible monotone
result-axis advance may cause a bounded reload/CAS retry only while wait state
remains CLEARING and the epoch and reserved bits are unchanged. The complete
whitelist is `EMPTY -> BUILDING` followed by `BUILDING -> RESULT_READY`: at
most two compatible CAS losses and therefore at most three cleanup CAS
attempts are legal. A skipped state, rollback, transfer/join/drop state, third
loss, wait/epoch change or reserved-bit change is corruption. No cleanup write
is legal after IDLE publication.

`ActorTaskOwnedRegionV1` is the sole owner of raw
allocations and physical child-domain close. Its bytes 8..255 are scrubbed only
after the exact lifecycle reaches EMPTY. The control epoch never wraps; epoch
exhaustion retires the whole slot.

Concurrency and memory ordering are component-local. No operation CASes or
copies the 896-byte row. Actor lifecycle, join completion and owned-region
control are separate atomic authorities. The exact scope owner may CAS the
owned region `TASK_OWNED -> TASK_FINALIZING` only after it has claimed Actor
lifecycle `TASK_FINALIZE_READY(worker0) -> TASK_FINALIZING(owner_worker)`.
That lifecycle claim itself is legal only after membership has atomically moved
from LIVE with CAUSE_PUBLISHING clear to TERMINAL_PUBLISHING; lifecycle-first
finalization is forbidden.
Every payload write precedes its component's release state; every reader first
acquire-validates that same complete control word and full generation.

Resource limits are exactly 4,096 records, 896 bytes per record and one
3,670,016-byte mapping. No component mapping, overflow row, borrowed record or
dynamic extension exists.

### 3.1 Runtime shadow-context companion

The linux-x64 SHSTK profile does not consume ActorSlot offset 152 and does not
change the kind-13 composite-layout digest. `owned_regions_reserved_zero`
remains zero for every slot generation. V1-063A instead creates exactly one
separate, fixed `ActorShadowContextV1[4096]` sidecar mapping of 262,144 bytes,
aligned to 64, before Actor admission opens. The Actor runtime root owns that
mapping and its single unmap. It is neither a fourth composite component nor a
Memory typed-owner allocation.

The sole index is the checked ordinal first derived from the authenticated
3,670,016-byte composite mapping. A lookup then acquire-validates the complete
nonzero ActorSlot generation, the sidecar map-instance generation and the
context generation before it reads a range or token. A stored sidecar pointer,
ActorSlot scan, TLS-derived pointer, second token table or caller-selected
ordinal is forbidden.

Every row is 64 bytes aligned to 64. Its fields are `slot_generation:u64` at
0, `map_instance_generation:u64` at 8, `context_generation:u64` at 16,
`shadow_base:u64` at 24, `shadow_extent:u64` at 32, `saved_ssp:u64` at 40,
`restore_token_addr:u64` at 48 and `state_flags:atomic_u64` at 56. The low
state byte is exactly FREE=0, PREPARING=1, TOKEN_READY=2,
ACTIVE_NO_TOKEN=3, CLOSING=4 or CLOSED=5; high bits are zero. Successful state
CAS uses acquire-release ordering and failure uses acquire ordering. Payload
writes precede a release state publication; a consumer acquire-loads that
state and then rechecks it after reading the payload.

`TOKEN_READY` has one exact restore token: extent is 65,536, the page-aligned
base is at least 4 GiB, `saved_ssp` is eight-byte aligned in
`(base,base+extent]`, `restore_token_addr=saved_ssp-8`, and the 64-bit token
word is `saved_ssp|1` with bit 1 clear. `ACTIVE_NO_TOKEN` has token address
zero and current hardware SSP inside the same range. A new slot incarnation
may reuse the ordinal only after the preceding row reaches CLOSED, its shadow
mapping has been singly unmapped while no hardware SSP lies in it, all payload
bytes are scrubbed, and FREE is published with a checked-incremented nonzero
slot and map-instance generation. No generation wraps.

The ACTOR_TASK typed-owner directory entry uses this leaf digest. Its
`arena_generation` is the exact full generation of `RuntimeDomainOwnerSlotV1`
handle 3, whose owner-contract digest is the separate
`ACTOR_RUNTIME_INTEGRATED` kind. Bind and normal lookup require handle 3 ACTIVE.
Before Memory root teardown, the directory is QUIESCING with zero operations,
all Actor/Task child domains and unions are closed, handle 3 transitions to
QUIESCING, closes its domain and clears its pair without changing generation or
digest, and the Kernel freezes the external plan. After root unmap, teardown
authenticates only that immutable plan and never dereferences the directory,
root or handle row. A layout digest cannot substitute the integrated owner
digest, and numeric generation equality without both typed identities is not
authority. These bind/freeze/teardown rules are kind-9/kind-12/TD-005-I
integration contracts and are deliberately not inputs to this kind-13
physical-layout digest.

## 4. Canonical physical-layout preimage

The following exact UTF-8 bytes include the final LF and no CR.

```text
schema=tetra.actor-task.composite-layout.v1
target=linux-x64
endian=little
actor_language_physical_sha256=a536a7feab89dfe02984051ad76ac15e546a69f6b219b919dc57c15bede5a211
memory_value_physical_sha256=ff8383db607e7469528706d73eff60f491ed13ad5f8a55cae3f9cdbb10ecb867
dependency_boundary|CallABI_and_owner_topology_are_integrated_rows_not_composite_layout_inputs
mapping|bytes=3670016|align=64|records=4096|record_bytes=896|one_mapping=true
record|0|ActorSlotV1|bytes512
record|512|TaskJoinWaiterV1|bytes128
record|640|ActorTaskOwnedRegionV1|bytes256
record|derive=base_plus_checked_ordinal_times896|whole_record_operation=forbidden
actor_slot|size=512|align=64
actor_slot|0|generation|u64
actor_slot|8|lifecycle_word|atomic_u64
actor_slot|16|context_rsp|u64
actor_slot|24|stack_base|u64
actor_slot|32|stack_bytes|u64
actor_slot|40|typed_state_root|u64
actor_slot|48|state_type_digest|bytes32
actor_slot|80|user_mailbox|u64
actor_slot|88|system_mailbox|u64
actor_slot|96|waiter_word|atomic_u64
actor_slot|104|scope_owner_root|u64
actor_slot|112|supervision_root|u64
actor_slot|120|links_root|u64
actor_slot|128|monitors_root|u64
actor_slot|136|watches_root|u64
actor_slot|144|reactor_ops_root|u64
actor_slot|152|owned_regions_reserved_zero|u64
actor_slot|160|committed_charge|u64
actor_slot|168|reserved_virtual_charge|u64
actor_slot|176|ready_ticket|u64
actor_slot|184|registry_name_handle|u64
actor_slot|192|deadline_owner_node|u64
actor_slot|200|route_index|u32
actor_slot|204|actor_slot|u32
actor_slot|208|terminal_reason|u32
actor_slot|212|restart_count|u32
actor_slot|216|program_entry_id|u32_range0x1000_to0x1fff_immutable_while_live
actor_slot|220|mailbox_count_reserved_zero|bytes12
actor_slot|232|link_count|u32
actor_slot|236|monitor_count|u32
actor_slot|240|watch_count|u32
actor_slot|244|structured_child_count_reserved_zero|u32
actor_slot|248|reactor_count|u32
actor_slot|252|blocking_count|u32
actor_slot|256|safe_point_count|u64
actor_slot|264|dispatch_count|u64
actor_slot|272|last_run_sequence|u64
actor_slot|280|slot_flags|u64|Actor0_Task1
actor_slot|288|resource_class_charges|u64[8]
actor_slot|352|cleanup_pending|atomic_u64
actor_slot|360|completion_word|atomic_u64
actor_slot|368|node_epoch|u64
actor_slot|376|created_sequence|u64
actor_slot|384|trace_id|bytes16
actor_slot|400|actor_type_digest|bytes32
actor_slot|432|ready_sequence|u64
actor_slot|440|ready_age|atomic_u32
actor_slot|444|ready_queue_kind|atomic_u32
actor_slot|448|context_generation|u64
actor_slot|456|cleanup_epoch|u64
actor_slot|464|memory_domain_handle|u64
actor_slot|472|allocator_authority|u64
actor_slot|480|wait_target_plus_one|u32
actor_slot|484|wait_target_kind|u32
actor_slot|488|wait_target_generation|u64
actor_slot|496|wait_target_waiter_generation|u64
actor_slot|504|wait_target_observed_epoch|u64
wait_target|size=32|align=8|NONE0_MAILBOX1_TASK_JOIN2_TASK_SCOPE3
wait_target|TASK_JOIN=slot_plus_one_full_Task_generation_full_join_generation_completion_epoch
wait_target|TASK_SCOPE=owner_major_scope_row_ordinal_plus_one_full_scope_generation_waiter_generation_scope_epoch
task_join_waiter|size=128|align=64|component_offset=512
task_join_waiter|0|join_generation|atomic_u64_nonzero_nonwrapping_persistent
task_join_waiter|8|task_slot_ptr|u64
task_join_waiter|16|task_generation|u64
task_join_waiter|24|completion_epoch|u64
task_join_waiter|32|deadline_ns|u64
task_join_waiter|40|owner_actor_slot_ptr|u64
task_join_waiter|48|owner_actor_generation|u64
task_join_waiter|56|owner_worker_handle|u64
task_join_waiter|64|result_ptr|u64
task_join_waiter|72|result_bytes|u64
task_join_waiter|80|reserved_zero|bytes48
task_join_waiter|bootstrap_all4096_generation1_bytes8_to127_zero|zero_CORRUPT|first_arm_generation2
task_join_waiter|idle=preserve_join_generation_zero_bytes8_to127|generation_never_wrap_decrement_or_reuse
task_join_waiter|current_generation1_to_UINT64_MAX_minus2_recoverable_timed_arm_checked_increment|current_MAX_minus1_nonterminal_arm_reject_before_ARMING_no_byte_change
task_join_waiter|UINT64_MAX_one_terminal_non_timeout_blocking_wait|MAX_nonterminal_or_same_Task_return_CORRUPT|post_READY_transfer_retry_no_rearm
task_join_waiter|persistent_MAX_minus1_bound_current_Task_no_successor_reuse|retire_after_current_Task_teardown
task_join_cleanup|wait_states_IDLE0_ARMING1_PARKED2_NOTIFIED3_TIMED_OUT4_CANCELED5_SNAPSHOTTING6_CLEARING7
task_join_cleanup|strong_fullword_terminal_to_CLEARING_CAS_is_sole_cleanup_lease|PARKED_and_SNAPSHOTTING_forbidden
task_join_cleanup|winner_clear_exact_target_then_bytes8_to127_then_release_CLEARING_to_IDLE_last|loser_writes_nothing|no_post_IDLE_cleanup_write
task_join_cleanup|compatible_result_whitelist_EMPTY_to_BUILDING_to_RESULT_READY_only|max2_compatible_CAS_losses|max3_cleanup_CAS_attempts|skip_rollback_transfer_join_drop_third_loss_wait_epoch_or_reserved_change_CORRUPT
task_finalize_order|membership_LIVE_CAUSE_PUBLISHING0_to_TERMINAL_PUBLISHING_then_lifecycle_READY_to_FINALIZING_then_owned_TASK_OWNED_to_FINALIZING
owned_region|size=256|align=64|component_offset=640
owned_region|0|control|atomic_u64_state_bits0_to7_epoch_bits8_to63
owned_region|8|actor_generation_or_task_generation|u64
owned_region|16|actor_ref_or_task_handle|bytes16
owned_region|Actor32|factory_registry_id|u32
owned_region|Actor36|state_align|u32
owned_region|Actor40|call_sequence|u64
owned_region|Actor48|state_bytes|u64
owned_region|Actor56|allocation|MemoryRawAllocationV1_40
owned_region|Actor96|factory_digest|bytes32
owned_region|Actor128|state_descriptor_digest|bytes32
owned_region|Actor160|call_abi_digest|bytes32
owned_region|Actor192|owner_digest|bytes32
owned_region|Actor224|reserved_zero|bytes32
owned_region|Task32|payload_bytes|u64
owned_region|Task40|result_bytes|u64
owned_region|Task48|payload_allocation|MemoryRawAllocationV1_40
owned_region|Task88|result_allocation|MemoryRawAllocationV1_40
owned_region|Task128|payload_descriptor_digest|bytes32
owned_region|Task160|result_descriptor_digest|bytes32
owned_region|Task192|transfer_plan_digest|bytes32
owned_region|Task224|owner_digest|bytes32
owned_state|EMPTY=0|ACTOR_RESERVED=1|ACTOR_ALLOCATED=2|ACTOR_INITIALIZING=3
owned_state|ACTOR_INITIALIZED=4|ACTOR_OWNED=5|TASK_RESERVED=6
owned_state|TASK_BOTH_ALLOCATED=7|TASK_OWNED=8|TASK_FINALIZING=9
owned_state|TASK_RESULT_OWNED=10|DROPPING=11|ROLLING_BACK=12
owned_state|DOMAIN_CLOSE_REQUESTED=13|DOMAIN_CLOSE_CLAIMED=14|RETIRED=15
owned_epoch|EMPTYe_to_RESERVEDeplus1|nonzero_nonwrapping|max_RETIRED
owned_empty|bytes8_to255_zero|pair_zero|no_allocation_or_result_obligation
owned_retired|reachable_only_from_fully_zero_EMPTY_at_max_epoch|bytes8_to255_zero|no_allocation_result_pair_or_close_obligation
resolver|arena=3670016|row=896|count=4096|state_offset=8
resolver|generation_offset=0|domain_offset=464|authority_offset=472
resolver|derive_owned_region=record_plus640|caller_pointer=forbidden
resolver|layout_kind=ACTOR_TASK_COMPOSITE_LAYOUT|integrated_kind_substitution=reject
mapping_lifetime|dedicated_page_aligned_mmap|exact_original_length3670016|one_unmap_complete_mapping
mapping_lifetime|component_unmap_or_shared_page_or_alias=forbidden
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=770ebfdba763096337b11697c9978ff967cf671925c96f37be09afbbc2cb32b1
payload_sha256=ff1955e100fcdfecafe53c6154d6aa0cddadf400c2cc32ab6056c5d2beea4927
-->

The canonical composite-layout SHA-256 is
`ff1955e100fcdfecafe53c6154d6aa0cddadf400c2cc32ab6056c5d2beea4927`.

### 4.1 Canonical shadow-context sidecar preimage

The following exact UTF-8 bytes include the final LF and no CR. This digest is
a companion runtime-layout identity and never substitutes for the kind-13
composite-layout digest.

```text
schema=tetra.actor.shadow-context-sidecar.v1
target=linux-x64-shstk
mapping|bytes=262144|align=64|rows=4096|row_bytes=64|fixed_before_admission=true
index|checked_ordinal_from_authenticated_composite_mapping_only
row|0|slot_generation|u64_nonzero_nonwrapping
row|8|map_instance_generation|u64_nonzero_nonwrapping
row|16|context_generation|u64_nonwrapping_entry_zero
row|24|shadow_base|u64_page_aligned_at_least_4GiB
row|32|shadow_extent|u64_exact65536
row|40|saved_ssp|u64_aligned8_inside_open_closed_range
row|48|restore_token_addr|u64
row|56|state_flags|atomic_u64
state|FREE=0|PREPARING=1|TOKEN_READY=2|ACTIVE_NO_TOKEN=3|CLOSING=4|CLOSED=5|high_bits_zero
ordering|state_CAS_success_acq_rel_failure_acquire|payload_before_release|reader_acquire_and_recheck
token_ready|restore_token_addr=saved_ssp_minus8|word=saved_ssp_or1|bit1_zero
active_no_token|restore_token_addr=0|hardware_ssp_inside_same_range
binding|full_slot_generation_map_instance_generation_context_generation_range_and_state
slot_offset152|owned_regions_reserved_zero=0|token_pointer_forbidden
lifecycle|FREE_to_PREPARING_to_TOKEN_READY_to_ACTIVE_NO_TOKEN_to_TOKEN_READY
teardown|TOKEN_READY_to_CLOSING|no_hardware_ssp_in_range|single_munmap|scrub|CLOSED_to_FREE_successor_generation
lookup|stored_pointer_scan_TLS_substitution_second_table_caller_ordinal_forbidden
mapping_lifetime|one_fixed_sidecar_mapping|one_owner=ACTOR_RUNTIME_root|one_unmap
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=4c54b3313870d2b80b15725f11d8807eb15e2a15278d8e1a2d961b4e8429cb7a
payload_sha256=89ca6d4fb28f06094bbe4d51ae0c21eed412d39953e4368e719189de1cbffba8
-->

The canonical shadow-context sidecar SHA-256 is
`89ca6d4fb28f06094bbe4d51ae0c21eed412d39953e4368e719189de1cbffba8`.

## 5. Failure behavior, negative tests, migration and compatibility

Every extent, multiplication and addition is checked before address formation.
A wrong stride, offset, variant, full generation, epoch, owner digest, Memory
pair or layout kind fails before pointer access. An ambiguous live owner,
whole-row scrub, repeated drop, mixed-zero pair or stale generation fail-stops
with evidence retained.

Required negative tests cover record 0/4095 and one-past; legacy 512/640/768
strides; component overlap; whole-row memset/CAS/copy; join-generation loss,
generation zero, first arm other than two, timed arm at the reserved terminal
generation, wrap/decrement/reuse or transfer retry rearm; direct terminal-to-
IDLE cleanup, cleanup from PARKED/SNAPSHOTTING, two cleanup writers, a cleanup
loser writing bytes, result publication dropping CLEARING, or any post-IDLE
cleanup write;
Actor/Task variant substitution; every ownership state edge; generation wrap;
caller-supplied union pointers; kind-13 versus kind-32 substitution; mismatched
Runtime handle-3 generation; double mapping/unmap; and external teardown with a
nonempty component. They also reject owned-region TASK_FINALIZING before Actor
lifecycle TASK_FINALIZE_READY is claimed by the exact scope owner, or lifecycle
FINALIZING before membership TERMINAL_PUBLISHING.
They additionally cover sidecar row 0/4095/one-past, offset-152 substitution,
wrong slot/map/context generation, range below 4 GiB, wrong extent/alignment,
token bit 1, stale or duplicate token, token in ACTIVE_NO_TOKEN, sidecar lookup
without an authenticated composite ordinal, mapping growth/alias, generation
wrap, double unmap and reuse before CLOSED plus scrub.

Migration is a pre-v1 clean rebuild of Actor/Task objects, TOBJ rows, typed-
owner bindings, linker notes, caches and external-plan fixtures. Compatibility
requires exact kind-13 digest, stride, offsets, Runtime handle-3 generation and
component state rules; there is no field-wise or legacy-stride adapter.

Residual risks are implementation model coverage and hostile-row fuzz breadth.
They are verification obligations, not open architecture choices.

## 6. Change control

Any byte, state, offset, mapping bound or dependency change requires a
successor decision, a new affected digest, clean rebuild, negative tests,
transitive evidence invalidation and two independent internal reviews. The
kind-13 composite and shadow-context sidecar identities version independently,
but a runtime object binds both exact digests. There is no legacy stride
adapter, mixed mapping or sidecar omission on a linux-x64 SHSTK runtime.
