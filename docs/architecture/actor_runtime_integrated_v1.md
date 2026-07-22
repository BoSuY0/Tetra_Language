# Actor Runtime Integrated Contract v1

Status: `DECIDED`

Decision ID: `TD-005-I`

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

Terminal successor: `TD-008C-ACTOR-TERMINAL-PROOF-V1`, autonomously
adjudicated in `P181-actor-terminal-successor.md` at SHA-256
`5f4781834d0973840c51516dc9322c038efb7390636f020de4a2b0bf8ce3d6d6`.
Independent terminal reviewers were `/root/p174_memory_kernel`,
`/root/p178_actor_concurrency_oracle` and `/root/p176_surface_toolchain`;
their agent IDs are internal technical evidence, not human signatures.

## 1. Problem and decision boundary

Tetra v1 needs one static identity for the complete local Actor and Task
runtime. The existing Actor base, Actor/Task composite layout, entry ABI,
structured-scope runtime, relation/supervision runtime and supervisor factory
are separately versioned contracts. Runtime owner handle 3 cannot safely bind
only one of those leaves, and it cannot bind a program-dependent digest.

This decision creates object-contract kind 32,
`ACTOR_RUNTIME_INTEGRATED`. It is the immutable Linux-x64 aggregate for the
complete local Actor runtime. It is consumed by Runtime owner handle 3 and by
every Actor or Task semantic operation.

The aggregate does not consume the static kind-24 `ACTOR_DISTRIBUTION`
contract digest. Kind 32 and D24 are independently versioned sibling leaves:
Runtime handle 3 owns kind 32, while Runtime handle 4 remains the separate
optional D24 lifecycle owner. Neither static preimage consumes the other. The
final 224-byte `ActorProgramTargetNoteV2` is their sole program-identity join:
D24 remains transitively bound through the final capability union, while P61
logical registry and P68 physical dispatch plan occupy distinct fields.

The aggregate deliberately excludes:

- the per-run Runtime handle-4 mapping tuple and terminal receipt;
- the static kind-24 D24 contract digest;
- concrete per-program Actor call-shape rows and their table digest;
- the concrete per-program Actor descriptor registry;
- concrete supervisor-factory image contents; and
- every per-run terminal receipt or mapping-content digest.

The concrete program and per-run values consume kind 32 downstream. Static D24
independently consumes Actor base, Wire, relations, Kernel, Security and its own
predecessor leaves. Kind 32 consumes neither D24 nor any D24 runtime receipt,
and D24 consumes neither kind 32 nor any kind-32 runtime receipt. This sibling
boundary keeps Runtime handle 3 stable across programs and keeps the canonical
digest graph acyclic.

## 2. Provenance and observed state

The repository baseline for this decision is HEAD
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09` on branch `main`. The worktree
was dirty. The six user-owned deleted `dumps/*` files and all other user-owned
changes were left untouched.

Repository source digest: `compiler/internal/actorsrt/actorsrt_core.go` =
`09e155e55a1e3b1a0f1ac2f533538f7e1191138194faaf756addbb083338bf40`.

The source snapshot used to construct this decision was:

- `docs/architecture/actor_runtime_v1.md`
  SHA-256: `2a6da7ada1f26aa7604b97f7d4bd6693fd7d7039d3bafee138da7e193e69d944`.
- `docs/architecture/actor_task_composite_layout_v1.md`
  SHA-256: `5c7663992d2c29c743f5af3b42b0c18ce02a7b174765eeaf2e79c7b3d6275cc9`.
- `docs/architecture/actor_task_entry_abi_v1.md`
  SHA-256: `b4d25e234c7ff4ff4251a6e38f342ff39dc64bdc8a5e6bc2dfcb5b1d42b49869`.
- `docs/architecture/actor_language_api_v1.md`
  SHA-256: `74952218f937fb27dc5c358b75f77c5126e539c565d625b998b6a95ada37db2a`.
- `docs/architecture/actor_structured_scope_v1.md`
  SHA-256: `376bfc8057b999102bbf15f48ffcb9f174beeb2c0acc751c84e05d0b2af4c550`.
- `docs/architecture/actor_relations_supervision_v1.md`
  SHA-256: `8f399a835a2020615b2088e2f0a1eb3632b5ae498841c4583707c2c01d9ae139`.
- `docs/architecture/supervisor_factory_registry_v1.md`
  SHA-256: `177c83bd276ce81b56dd426cd577787097ef56ec916a920775722da1cb0d984a`.
- `docs/architecture/object_contract_digest_table_v1.md`
  SHA-256: `ceaea59b21d8c6941bf7255f746af969c00a487e1f757d426d1e9b96a1ae439b`.
- `docs/architecture/execution_kernel_v1.md`
  SHA-256: `9c06275bff45f5e74710304ccb151b198d5bfaa6a6847090c44aa51b24b9600f`.
- `docs/architecture/execution_kernel_memrt_binding_v1.md`
  SHA-256: `45d11b71987659d88d021e39171911e755cd9bbfbaf559d2a39f8511933803d6`.
- `docs/architecture/memory_language_api_v1.md`
  SHA-256: `6ca502f40fa4b8fadefb150ab83e7fff1fb074793e64dbd1c53fd64ef1482c6a`.

Full-file hashes are provenance, not canonical dependency edges. The exact
canonical block digests named below are the dependency edges. A producer
change invalidates this review until all changed blocks and downstream
digests are replayed from the same repository state.

At the snapshot, several upstream documents had newly edited canonical blocks
whose nearby declared digest had not yet been cascaded. This decision consumes
the computed SHA-256 of the exact current canonical bytes. The integration
owner must repeat the cascade after upstream bytes stabilize; a stale literal
is never accepted as compatibility evidence.

Independent contributors to the underlying decisions include
`/root/p06_actor_runtime`, `/root/p04_memory_tls_abi`,
`/root/structured_scope_architect`, `/root/actor_ideal_adjudication`,
`/root/actor_layout_integration_review`,
`/root/lifecycle_authority_adjudication`,
`/root/memory_digest_cascade_review` and
`/root/actor_contract_consistency_review`. These are internal agent reviews,
not human approvals or signatures.

## 3. Hard constraints

The selected design obeys the adjudication order below:

1. memory safety and exact affine ownership;
2. fail-closed lifecycle and stale-object rejection;
3. complete local v1 Actor and Task semantics;
4. one Kernel thread, TLS, scheduler and lifecycle authority;
5. bounded mappings, scans, queues and evidence;
6. exact ABI and migration boundaries;
7. machine-replayable proofs;
8. predictable hot-path cost;
9. maintainable dependency ownership; and
10. implementation cost only after the preceding constraints.

Kind 13 remains the sole `ACTOR_TASK` mapping-layout authority. Kind 32 is the
full local semantic aggregate. Neither may substitute for the other.

Affected modules and contracts are the Actor compiler lowering and target
notes, the Actor runtime and its structured/relation/factory children,
Execution Kernel Actor scheduling, Memory typed-owner directory and Runtime
owner handle 3, Actor Wire, sibling static D24 distribution, Security trust
contracts, Runtime handle 4, the object-contract table, linker cache/LTO
identity, shutdown evidence and release validators.

## 4. Alternatives and weighted adjudication

Scores are 1 to 5. Weights are correctness 25, security 13, semantics 13,
ownership 12, boundedness 10, ABI 8, proof 7, performance 5,
maintainability 4 and cost 3.

| Alternative | C | S | Sem | Own | B | ABI | Proof | Perf | M | Cost | Weighted |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| A. Program mega-digest | 3 | 3 | 5 | 3 | 3 | 1 | 2 | 3 | 2 | 2 | 296 |
| B. Reuse kind 13 as Runtime handle-3 identity | 1 | 2 | 1 | 2 | 4 | 1 | 2 | 5 | 4 | 5 | 206 |
| C. Static layered kind 32 | 5 | 5 | 5 | 5 | 5 | 5 | 5 | 4 | 4 | 3 | 485 |
| D. Runtime registration of Actor subcontracts | 3 | 2 | 4 | 1 | 1 | 2 | 1 | 2 | 2 | 2 | 222 |

Alternative C is selected. A makes handle 3 program-dependent and creates a
distribution/local-runtime cycle. B proves bytes but not semantics. D creates
a mutable second contract registry and a bootstrap race.

Selected design and invariants: the static graph is one-way and layered. Actor
base feeds Wire and supervisor factory; base plus factory feeds relations. D24
consumes base, Wire, relations, Kernel and Security. Kind 32 independently
consumes the local leaves, including structured scope, but excludes D24. Neither
sibling consumes the other. Runtime handles 3 and 4 remain distinct lifecycle
owners, and only final TargetNoteV2 joins their digests.

Concurrency and memory ordering remain owned by child contracts. Kind 32 is
immutable RData published before runtime handles become ACTIVE; startup and
linker consumers acquire-validate every complete child digest before exposing a
registry or execution identity. No mutable registration can race this closure.

Rejected alternatives remain forbidden implementation shortcuts. In
particular, implementation cost cannot justify collapsing kinds 13 and 32,
placing D24 in handle 3, registering child digests at runtime, or hashing a
concrete program registry into the static aggregate.

## 5. Static dependency graph

The canonical direction is:

```text
Actor language + Task result + entry ABI + kind13 + Kernel/Memory leaves
    -> Actor runtime base
Actor runtime base -> Actor Wire
Actor runtime base -> supervisor-factory -> relations/supervision
Actor runtime base -> structured scope
Actor runtime base + Actor Wire + relations + Kernel + Security
    -> static D24 distribution
inventory schema -> six terminal-group leaf contracts
base + scope + factory + relations + Wire + other static/terminal leaves
    excluding D24
    -> kind32 ACTOR_RUNTIME_INTEGRATED
kind32 -> Runtime handle 3
D24 -> Runtime handle 4
object-contract schema/registry digest -> kind32
kind32 + selected final object rows including optional D24
    -> final capability union
P61 logical registry + P68 provider-bound physical plan v2
    + kind31 + kind32 + call-shape table + capability union
    -> final 224-byte ActorProgramTargetNoteV2
kind32 receipt + optional per-run handle-4 D24 receipt -> full release evidence
```

The relation/supervision canonical block consumes the Actor runtime base, not
kind 32. Actor Wire consumes the base, and static D24 consumes base, Wire,
relations, Kernel and Security; none consumes kind 32. Kind 32 excludes D24.
The supervisor-factory leaf does not consume kind 32. The
`object_contract_registry_schema_sha256` dependency is the stable TOBJ
schema, closed
kind registry, bit closure and row-projection contract. It is not an input
table hash and is not the concrete linker-union hash. The linker computes the
distinct `capability_union_digest` only after kind 32 exists. Symbolic kind
names and the shared Kernel lifecycle contract are not digest edges. The exact
direction keeps kind 32, D24, P61 logical registry, P68 physical plan and the
capability union independent until TargetNoteV2. No one of those leaves
consumes a sibling. The nomenclature split is normative and the static digest
DAG has no cycle.

Runtime handle 4 remains a distinct optional D24 terminal mapping. A missing
required local kind-32 leaf, either `D24 -> kind32` or `kind32 -> D24`, a
kind32-to-local-predecessor backedge, or collapsing handles 3 and 4 is ABI
corruption, not a compatibility mode.

## 6. Canonical terminal-inventory entry

Every Actor terminal group commits an ordered, fixed-schema inventory. Mapping
receipts and logical censuses use the same 128-byte envelope, so the verifier
does not infer a class-specific byte shape.

The exact LF-terminated canonical preimage is:

```text
schema=tetra.actor.terminal-inventory-entry.v1
target=linux-x64
endian=little
ActorTerminalInventoryEntryV1|size=128|align=8
0|abi_version|u32=1
4|entry_bytes|u32=128
8|group_rank|u32=1_to6
12|entry_kind|u32_nonzero_closed_by_group_contract
16|ordinal|u32_zero_based_within_entry_kind
20|flags|u32_exactly_one_of_SEALED_MAPPING1_UNMAP_RECEIPT2_LOGICAL_CENSUS4_STATIC_IMAGE8
24|generation|u64_nonzero_except_STATIC_IMAGE_exact_zero
32|base|u64
40|extent|u64
48|layout_digest|bytes32_nonzero
80|terminal_census_digest|bytes32_nonzero
112|live_count|u32=0
116|pending_count|u32=0
120|nonzero_pair_count|u32=0
124|terminal_state|u32=FROZEN1
ActorTerminalCensusRecordV1|size=128|align=8
0|abi_version|u32=1
4|record_bytes|u32=128
8|group_rank|u32=1_to6
12|entry_kind|u32_exact_inventory_row
16|source_ordinal|u64_zero_to_record_count_minus1
24|source_record_bytes|u32_exact_group_row_value
28|terminal_variant|u32=entry_kind
32|source_layout_digest|bytes32_exact_group_contract_digest
64|source_record_digest|bytes32_sha256_exact_stable_source_record_bytes
96|snapshot_generation|u64_exact_inventory_generation_nonzero
104|live_count|u64=0
112|pending_count|u64=0
120|nonzero_pair_count|u64=0
entry_identity|entry_kind_equals_inventory_row_numeric_index|ordinal_zero_unless_group_row_declares_fixed_multiplicity
ActorTerminalUnmapReceiptV1|size=128|align=8
unmap_receipt|0|abi_version|u32=1
unmap_receipt|4|receipt_bytes|u32=128
unmap_receipt|8|group_rank|u32=1_to6
unmap_receipt|12|entry_kind|u32_exact_inventory_row
unmap_receipt|16|lifecycle_generation|u64_exact_group_receipt
unmap_receipt|24|mapping_generation|u64_nonzero_exact_source_mapping
unmap_receipt|32|original_base|u64_page_aligned_nonzero
unmap_receipt|40|original_extent|u64_page_multiple_nonzero
unmap_receipt|48|layout_digest|bytes32_exact_mapping_contract
unmap_receipt|80|terminal_content_digest|bytes32_sha256_exact_frozen_mapping_bytes_before_unmap
unmap_receipt|112|live_count|u32=0
unmap_receipt|116|pending_count|u32=0
unmap_receipt|120|nonzero_pair_count|u32=0
unmap_receipt|124|terminal_state|u32=UNMAPPED2
unmap_receipt_protocol|all_six_slots_initial_terminal_state0_invalid_unpublished|retain_authenticated_tuple_and_pre_unmap_hash|raw_munmap_exactly_once|only_success_writes_bytes0_to123_then_UNMAPPED2_last|acquire_copy_recheck_hash_then_release_publish|receipt_publish_before_exact_charge_release_before_group|error_or_crash_no_retry_no_group_no_charge_release
entry_mode|SEALED_MAPPING=base_page_aligned_extent_original_mapping_bytes_generation_exact_source_mapping|layout_digest_exact_mapping_contract|terminal_census_digest_sha256_exact_frozen_bytes_after_PROT_READ
entry_mode|UNMAP_RECEIPT=base_extent_generation_layout_and_terminal_census_digest_exact_unmap_receipt_fields24_32_40_48_80|receipt_group_entry_lifecycle_and_zero_counts_exact|no_arbitrary_receipt_bytes
entry_mode|LOGICAL_CENSUS=base_zero_extent_exact_scanned_record_count_generation_exact_group_receipt_parent_mapping_generation|layout_digest_exact_group_contract|terminal_census_digest_exact_census_frame
entry_mode|STATIC_IMAGE=base_nonzero_extent_exact_RData_bytes_generation_zero|layout_digest_exact_image_contract|terminal_census_digest_sha256_exact_readonly_RData_bytes
entry_validation|wrong_flag_combo_zero_digest_extent_overflow_alias_generation_or_counts_reject
source_serialization|group_inventory_row_names_exact_source_type_bytes_and_physical_ordinal_order|projection_requires_exact_group_declared_bytes
census_binding|LOGICAL_inventory_layout_digest_equals_exact_group_contract_digest|every_census_source_layout_digest_equals_inventory_layout_digest|every_snapshot_generation_equals_inventory_generation
generation_source|SEALED_and_UNMAP_exact_source_mapping_generation|LOGICAL_exact_group_receipt_parent_mapping_generation|STATIC_exact_zero
census_frame|sha256_ASCII_tetra.actor.census.v1_NUL_plus_LE32_group_rank_plus_LE32_entry_kind_plus_LE64_record_count_plus_exact_128_byte_census_records_in_source_ordinal_order
census_validation|record_count_equals_inventory_extent|record_identity_layout_source_hash_generation_and_zero_counts_all_exact
inventory_order|strict_unsigned_entry_kind_then_ordinal|no_gap_duplicate_or_extra_entry
inventory_leaf|sha256_ASCII_tetra.actor.inventory.leaf.v1_NUL_plus_LE32_group_rank_plus_LE32_position_plus_exact_entry128
inventory_node|sha256_ASCII_tetra.actor.inventory.node.v1_NUL_plus_left32_plus_right32
inventory_tree|odd_last_promoted_unchanged|empty_forbidden|root_bytes32
inventory_receipt_count|exact_group_contract_count|scanned_record_count_equals_checked_sum_LOGICAL_CENSUS_extents
evidence_privacy|raw_inventory_census_and_source_bytes_local_0600_restricted_nonpromotable|validate_before_redaction|public_only_digests_counts_and_verdict
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=5679e732991ebf448b8e7ee5a476a7f253d62a39d4c7c0b7c99ac954bd225e2f
payload_sha256=f260351010a4f36f0718448eed8aaa60fa98767a3e3d666bdd4bc96862630363
-->

Canonical SHA-256:
`f260351010a4f36f0718448eed8aaa60fa98767a3e3d666bdd4bc96862630363`.

The digest is a leaf. It contains no kind-32 digest and no per-run value.

## 7. Six independent terminal-group contracts

Each block below is an independent canonical leaf. The per-run 128-byte
`ExternalOwnerTerminalGroupReceiptV1` stores the matching leaf digest at
offset 96. A group leaf never embeds kind 32, so kind 32 can consume all six
without a self-hash.

### 7.1 Core local Actor/Task group

```text
schema=tetra.actor.terminal-group.core-local.v1
target=linux-x64
group_rank=1
inventory_schema_sha256=61ea9f8bd140ec2d5f10ddda82f087f9b74f853338fcd38d1f390b1518fb5e30
actor_runtime_base_sha256=b5ce0e2a76a2020b7ef1dd0dd55e3e8291f8e69ed6649ba0923b09fc3ea6076c
actor_task_composite_layout_sha256=5ffd186a6b202c7de1b7792b340dfbabcc556d929c7a5b7d712f6f2b81f03461
actor_shadow_context_sidecar_sha256=89ca6d4fb28f06094bbe4d51ae0c21eed412d39953e4368e719189de1cbffba8
task_result_header_sha256=cb0820dcc35ca7e9dac240c189bdcf65296c137bcf2091bd97593e49636a021b
ActorResourceGovernorTerminalProjectionV1|size=128|align=8
governor_projection|0|abi_version|u32=1
governor_projection|4|projection_bytes|u32=128
governor_projection|8|terminal_state|u32=FROZEN1
governor_projection|12|flags|u32=0
governor_projection|16|lifecycle_generation|u64_exact_group_receipt
governor_projection|24|committed_parent_bytes|u64=3670016
governor_projection|32|reserved_virtual_parent_bytes|u64=3670016
governor_projection|40|actor_runtime_root_bytes|u64=2621440
governor_projection|48|resource_class_charges|u64[8]|index1_STATE_TASK_REGION=1048576_all_others_zero
governor_projection|112|live_actor_task_count|u64=0
governor_projection|120|retained_mapping_count|u64=1
governor_conservation|committed_parent_equals_actor_runtime_root_plus_checked_sum_resource_class_charges
governor_post_proof|external_ACTOR_TASK_unmap_releases_index1_then_actor_root_then_both_parents_to_zero_before_Runtime_unmap
inventory_count=7
inventory|1=ACTOR_TASK_MAPPING|mode=SEALED_MAPPING|extent=3670016|rows=4096|layout=kind13|content_digest=parent_proof_mapping_content
inventory|2=ACTOR_SHADOW_CONTEXT_MAPPING|mode=UNMAP_RECEIPT|extent=262144|receipt=ActorTerminalUnmapReceiptV1|layout=actor_shadow_context_sidecar_sha256|content=sha256_exact_frozen_mapping_before_single_unmap
inventory|3=ACTOR_SHADOW_CONTEXT_ROWS|mode=LOGICAL_CENSUS|records=4096|source=ActorShadowContextV1|source_bytes=64|all_FREE_or_CLOSED_no_live_range_or_token
inventory|4=ACTOR_MAILBOX_OWNERSHIP|mode=LOGICAL_CENSUS|records=4096|source=ActorTaskSlotRecordV1|source_bytes=896|user_and_system_mailboxes_empty
inventory|5=TASK_RESULT_OWNERSHIP|mode=LOGICAL_CENSUS|records=4096|source=ActorTaskSlotRecordV1|source_bytes=896|no_unconsumed_result_or_transfer
inventory|6=MEMORY_OWNER_CLOSURE|mode=LOGICAL_CENSUS|records=4096|source=ActorTaskSlotRecordV1|source_bytes=896|every_domain_pair_zero_and_owner_terminal
inventory|7=ACTOR_RESOURCE_GOVERNOR|mode=LOGICAL_CENSUS|records=1|source=ActorResourceGovernorTerminalProjectionV1|source_bytes=128|exact_retained_ACTOR_TASK_only_after_sidecar_charge_release
group_scanned_record_count=16385
actor_slot_terminal|generation_u64_at0_retained_nonzero
actor_slot_terminal|lifecycle_at8_state_FREE0_or_RETIRED9_bits4_to15_zero_activation_generation_nonzero
actor_slot_terminal|waiter_at96_low4_IDLE_NONE_zero_waiter_generation_nonzero
actor_slot_terminal|completion_at360_low8_zero_completion_epoch_nonzero
actor_slot_terminal|all_bytes16_to95_104_to359_368_to511_exact_zero
task_join_waiter_terminal|join_generation_at0_nonzero|bytes8_to127_zero
owned_region_terminal|control_state_EMPTY0_with_epoch_zero_only_if_never_used_or_RETIRED15_at_max_epoch|bytes8_to255_zero
cross_component|FREE_slot_requires_EMPTY_owned_region|RETIRED_owned_region_requires_RETIRED_slot
actor_shadow_terminal|state_FREE_or_CLOSED|slot_and_map_generations_nonzero|context_generation0|base_extent_saved_ssp_token_zero
actor_shadow_terminal|layout_digest_exact|content_digest_exact|no_hardware_ssp_in_any_former_range|retained_main_single_unmap_before_main_memrt_detach_and_composite
actor_shadow_teardown|control64_at_scratch13504|tail2816_zero|EMPTY0_PREPARED1_SYSCALL_INFLIGHT2_UNMAPPED3_RECEIPT_FINALIZED4_CHARGE_RELEASED5
actor_shadow_teardown|receipt_invalid_until_munmap_success|no_retry|receipt_finalize_before_exact_charge_release|group_publication_after_CHARGE_RELEASED
forbidden|whole_record_zero_copy_compare_or_CAS|generation_substitution|dirty_wait_target|live_pair|sidecar_omission_alias_or_live_token
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=c5e65fde1a7e78df9a8f3970dd16d70b85b77a6eb09f70cb8410bb6c58b22077
payload_sha256=d5b0dca3d8dbf32a4bb9514adf1fb0c8f1115f02eba964b2103ad349b4db5a66
-->

Canonical SHA-256:
`d5b0dca3d8dbf32a4bb9514adf1fb0c8f1115f02eba964b2103ad349b4db5a66`.

### 7.2 Structured-scope group

```text
schema=tetra.actor.terminal-group.structured-scope.v1
target=linux-x64
group_rank=2
inventory_schema_sha256=61ea9f8bd140ec2d5f10ddda82f087f9b74f853338fcd38d1f390b1518fb5e30
structured_scope_sha256=bbe8a09823bb2b0d4588099fd72329bf375210347451774498629809eeace462
inventory_count=5
inventory|1=STRUCTURED_MAPPING|mode=UNMAP_RECEIPT|extent=46153728|receipt=ActorTerminalUnmapReceiptV1|layout=structured_scope_sha256|content=sha256_exact_frozen_mapping_before_unmap
inventory|2=SCOPE_OWNER_ROWS|mode=LOGICAL_CENSUS|records=4097|source=ScopeOwnerV1|source_bytes=256|all_CLOSED_or_RETIRED_no_wait_target
inventory|3=SCOPE_ROWS|mode=LOGICAL_CENSUS|records=131104|source=ScopeRowV1|source_bytes=320|all_FREE_or_RETIRED_no_admission_child_or_obligation
inventory|4=SCOPE_MEMBERSHIP_ROWS|mode=LOGICAL_CENSUS|records=4096|source=ScopeMembershipV1|source_bytes=192|all_EMPTY_or_RETIRED_no_result_owner
inventory|5=COMPLETION_INDEX_ROWS|mode=LOGICAL_CENSUS|records=4097|source=ScopeCompletionIndexV1|source_bytes=576|all_empty_no_pending_completion
group_scanned_record_count=143394
terminal|coordinator_owner_CLOSED_retained_until_mapping_receipt|all_deadline_and_IO_bindings_absent
terminal|no_live_scope_membership_result_transfer_waiter_timer_or_reactor_registration
forbidden|second_waiter_second_pool_detached_task_scope_TLS_or_mapping_double_unmap
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=30c3255fce6c1de1bf82cecdc067bb1ee3b9c45e52e9bd845e1bc9a6faf85ede
payload_sha256=0a8f824b968890c1940997f07e946b55d5dfe5d6fe4a7cf4e44cb927bee60c51
-->

Canonical SHA-256:
`0a8f824b968890c1940997f07e946b55d5dfe5d6fe4a7cf4e44cb927bee60c51`.

### 7.3 Relations and registry group

```text
schema=tetra.actor.terminal-group.relations-registry.v1
target=linux-x64
group_rank=3
inventory_schema_sha256=61ea9f8bd140ec2d5f10ddda82f087f9b74f853338fcd38d1f390b1518fb5e30
relations_supervision_sha256=f6cf13a0bfaa446e13209be0f9312269723dd025b1cf4cc77a17e9a20bcf16ee
inventory_count=10
inventory|1=RELATION_METADATA_ARENA|mode=UNMAP_RECEIPT|extent=67108864|receipt=ActorTerminalUnmapReceiptV1|layout=relations_supervision_sha256|content=sha256_exact_frozen_mapping_before_unmap
inventory|2=SYSTEM_EVENT_MAPPING|mode=UNMAP_RECEIPT|extent=16777216|receipt=ActorTerminalUnmapReceiptV1|layout=relations_supervision_sha256|content=sha256_exact_frozen_mapping_before_unmap
inventory|3=ACTOR_RELATION_ROOTS|mode=LOGICAL_CENSUS|records=4096|source=ActorRelationsRootV1|source_bytes=128|all_admission_closed_counts_zero
inventory|4=LINK_PAIRS|mode=LOGICAL_CENSUS|records=32768|source=LinkPairV1|source_bytes=128|all_FREE_or_RETIRED
inventory|5=MONITORS|mode=LOGICAL_CENSUS|records=131072|source=MonitorRecordV1|source_bytes=128|all_FREE_or_RETIRED
inventory|6=NODE_WATCHES|mode=LOGICAL_CENSUS|records=32768|source=NodeWatchRecordV1|source_bytes=128|all_FREE_or_RETIRED
inventory|7=SYSTEM_CREDITS|mode=LOGICAL_CENSUS|records=262144|source=SystemCreditMetaV1|source_bytes=32|all_FREE_or_RETIRED
inventory|8=LINK_CLAIMS|mode=LOGICAL_CENSUS|records=65536|source=LinkPairClaimV1|source_bytes=64|all_TOMBSTONE_FREE_or_RETIRED_no_LIVE
inventory|9=REGISTRY_RECORDS|mode=LOGICAL_CENSUS|records=4096|source=ActorRegistryRecordV1|source_bytes=192|all_UNBOUND_FREE_or_RETIRED
inventory|10=SYSTEM_EVENT_NODES|mode=LOGICAL_CENSUS|records=262144|source=SystemEventV1|source_bytes=64|all_empty_no_reserved_or_queued_credit
group_scanned_record_count=794624
terminal|all_relation_pairs_claims_remote_halves_registry_names_and_terminal_events_closed
terminal|D24_remote_proof_is_prior_external_evidence_and_not_a_group_dependency
forbidden|lost_terminal_event_live_pair_registry_name_or_relation_reopen_after_group_freeze
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=e8b3e8a90f983505c0d4df1acbfe9ca0a72d8fc13988884d6a970617f97a80e7
payload_sha256=ef171655c76f3b48ba906cf541c6d622bf7b6ee18c2a1d4a41f8235e5c4e9227
-->

Canonical SHA-256:
`ef171655c76f3b48ba906cf541c6d622bf7b6ee18c2a1d4a41f8235e5c4e9227`.

### 7.4 Kernel Actor execution group

```text
schema=tetra.actor.terminal-group.kernel-actor-execution.v1
target=linux-x64
group_rank=4
inventory_schema_sha256=61ea9f8bd140ec2d5f10ddda82f087f9b74f853338fcd38d1f390b1518fb5e30
execution_kernel_combined_sha256=377b5544bbb6d24e6ff783af57a438a0f72bd1795239c4cffea7d0d2bb5f03af
ActorExecDomainTerminalProjectionV1|size=128|align=8
projection|0|abi_version|u32=1
projection|4|projection_bytes|u32=128
projection|8|terminal_state|u32=FROZEN1
projection|12|flags|u32=0
projection|16|lifecycle_generation|u64_nonzero
projection|24|domain_generation|u64_nonzero
projection|32|domain_handle|u64=0
projection|40|owner_generation|u64_retained_nonzero
projection|48|contract_digest|bytes32=exact_execution_kernel_combined
projection|80|live_tickets|u64=0
projection|88|queue_credits|u64=0
projection|96|active_workers|u64=0
projection|104|safe_point_epoch|u64_retained_nonzero
projection|112|reserved_zero|bytes16
KernelActorGlobalQueueCellV1|size=16|align=8
queue_cell|0|sequence|u64_retained_nonzero
queue_cell|8|ticket_handle|u64=0
inventory_count=6
inventory|1=ACTOR_EXEC_DOMAIN|mode=LOGICAL_CENSUS|records=1|source=ActorExecDomainTerminalProjectionV1|source_bytes=128|JOINED_no_admission
inventory|2=ACTIVATION_TICKETS|mode=LOGICAL_CENSUS|records=4096|source=KernelTicketSlotV1|source_bytes=192|all_DORMANT_UNBOUND_or_RETIRED_no_published_claimed
inventory|3=CPU_WORKER_ACTOR_STATE|mode=LOGICAL_CENSUS|records=64|source=WorkerLocalV1|source_bytes=192|current_actor_zero_handoff_zero
inventory|4=LOCAL_READY_DEQUE_CELLS|mode=LOGICAL_CENSUS|records=65536|source=activation_ticket_handle_u64|source_bytes=8|all_empty_credits_zero
inventory|5=GLOBAL_READY_RING_CELLS|mode=LOGICAL_CENSUS|records=4096|source=KernelActorGlobalQueueCellV1|source_bytes=16|all_empty_credits_zero
inventory|6=DISPATCH_HANDOFF_ROWS|mode=LOGICAL_CENSUS|records=64|source=WorkerLocalV1|source_bytes=192|no_actor_dispatch_or_pending_handoff
group_scanned_record_count=73857
terminal|no_actor_running_on_any_worker|no_second_worker_identity|all_actor_safe_points_acknowledged
terminal|Kernel_main_identity_retained_for_coordinator_but_has_no_Actor_ticket_or_handoff
forbidden|lost_wakeup_second_ticket_queue_alias_late_dispatch_or_worker_reactivation
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=5cc890c92b16b1d643d9ec00c39d287591ac24b92d5df68b67bbce05d2df385b
payload_sha256=8a1912413d9fce0891630563e9777f5439818bc8b681f190740f780743493361
-->

Canonical SHA-256:
`8a1912413d9fce0891630563e9777f5439818bc8b681f190740f780743493361`.

### 7.5 Kernel scope/deadline group

```text
schema=tetra.actor.terminal-group.kernel-scope-deadline.v1
target=linux-x64
group_rank=5
inventory_schema_sha256=61ea9f8bd140ec2d5f10ddda82f087f9b74f853338fcd38d1f390b1518fb5e30
structured_scope_sha256=bbe8a09823bb2b0d4588099fd72329bf375210347451774498629809eeace462
execution_kernel_combined_sha256=377b5544bbb6d24e6ff783af57a438a0f72bd1795239c4cffea7d0d2bb5f03af
inventory_count=6
inventory|1=KERNEL_SCOPE_BINDING_MAPPING|mode=UNMAP_RECEIPT|extent=2113536|receipt=ActorTerminalUnmapReceiptV1|layout=execution_kernel_combined_sha256|content=sha256_exact_frozen_mapping_before_unmap
inventory|2=KERNEL_DEADLINE_MAPPING|mode=UNMAP_RECEIPT|extent=548864|receipt=ActorTerminalUnmapReceiptV1|layout=execution_kernel_combined_sha256|content=sha256_exact_frozen_mapping_before_unmap
inventory|3=KERNEL_SCOPE_BINDINGS|mode=LOGICAL_CENSUS|records=33024|source=KernelScopeOperationBindingV1|source_bytes=64|all_FREE_or_RETIRED
inventory|4=KERNEL_DEADLINE_OWNER_NODES|mode=LOGICAL_CENSUS|records=4097|source=KernelDeadlineOwnerNodeV1|source_bytes=128|all_UNBOUND_or_RETIRED
inventory|5=KERNEL_DEADLINE_HEAP_STORAGE|mode=LOGICAL_CENSUS|records=4112|source=deadline_heap_ordinal_u32|source_bytes=4|all_zero
inventory|6=KERNEL_DEADLINE_SERVICE|mode=LOGICAL_CENSUS|records=1|source=KernelDeadlineServiceHeaderV1|source_bytes=4096|CLOSED_no_timerfd_or_reactor_registration
group_scanned_record_count=41234
terminal|all4097_nodes_UNBOUND_or_RETIRED|heap_count_zero_storage_zero|dirty_ready_bits_zero|completion_EMPTY_or_RETIRED|event_bits_zero
terminal|desired_equals_applied_disarmed|heap_index0|reactor_OUT|no_FIRED_CONSUMED_ACK_QUIESCE_ACK|timerfd_unregistered_closed_once
forbidden|second_timerfd_second_deadline_thread_scope_pointer_public_descriptor_force_unbind_fabricated_ACK_or_mapping_reopen
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=e7151ebd6f84c05cb50cbdbf8898228ed57e719116f7ab86959078006bdd4d4a
payload_sha256=a6c7b94180961bcdc1662f8f9c547084ec0a1bc5da6874de6f1f1aedfef89dce
-->

Canonical SHA-256:
`a6c7b94180961bcdc1662f8f9c547084ec0a1bc5da6874de6f1f1aedfef89dce`.

### 7.6 Supervision and factory group

```text
schema=tetra.actor.terminal-group.supervision-factory.v1
target=linux-x64
group_rank=6
inventory_schema_sha256=61ea9f8bd140ec2d5f10ddda82f087f9b74f853338fcd38d1f390b1518fb5e30
supervisor_factory_sha256=58fe0a00e80baf84fb7b0cc4f50921321503a9b7d121c98611ad78c3c4b4b109
relations_supervision_sha256=f6cf13a0bfaa446e13209be0f9312269723dd025b1cf4cc77a17e9a20bcf16ee
inventory_count=3
inventory|1=FACTORY_PROGRAM_IMAGE|mode=STATIC_IMAGE|extent=exact_linked_RData_bytes_le270008512|source=SupervisorFactoryStaticImageV1|image=header_sorted_registry_rows_config_extents_INIT_DROP_direct_switches|digest_exact_image
inventory|2=SUPERVISOR_RUNTIMES|mode=LOGICAL_CENSUS|records=1024|source=SupervisorRuntimeV1|source_bytes=256|all_CLOSED_or_RETIRED
inventory|3=OWNED_REGION_FACTORY_CLOSURE|mode=LOGICAL_CENSUS|records=4096|source=ActorTaskOwnedRegionV1|source_bytes=256|no_initializer_drop_or_state_owner_inflight
group_scanned_record_count=5120
terminal|factory_call_sequence_retained_nonwrapping|all_invocation_result_and_owned_region_pairs_terminal
terminal|all_supervisor_runtime_rows_CLOSED_or_RETIRED_and_no_restart_timer_or_child_admission
terminal|STATIC_IMAGE_covers_every_registry_row_config_extent_and_both_direct_dispatch_switches_with_no_unhashed_factory_byte
terminal|concrete_program_image_digest_is_per_run_inventory_value_not_kind32_dependency
forbidden|late_INIT_DROP_dispatch_mutable_RData_factory_ID_alias_or_live_state_allocation
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=88bf76acf307493c9151f9b129af7a7f79d60b04f765d8891dfbd899b1b1b703
payload_sha256=c071fee43c2ad3d082c319495ef56fbb22222d54b557f3da78b01dbed09a9c84
-->

Canonical SHA-256:
`c071fee43c2ad3d082c319495ef56fbb22222d54b557f3da78b01dbed09a9c84`.

## 8. Runtime-handle terminal receipt

Runtime owner handle receipts bind the actual 64-byte
`RuntimeDomainOwnerSlotV1` fields. They do not invent an owner base or owner
extent that the slot does not contain.

```text
schema=tetra.runtime-handle.terminal-receipt.v1
target=linux-x64
endian=little
RuntimeHandleTerminalReceiptV1|size=128|align=8
0|abi_version|u32=1
4|receipt_bytes|u32=128
8|handle_ordinal|u32=1_to5
12|object_kind|u32
16|lifecycle_generation|u64=exact_MemrtLifecycleAuthority_generation
24|runtime_mapping_generation|u64=exact_RUNTIME_external_mapping_generation
32|slot_generation|u64=exact_RuntimeDomainOwnerSlot_generation_nonzero
40|state|u32=QUIESCING3
44|flags|u32=0
48|domain_handle|u64=0
56|allocator_authority|u64=0
64|subsystem_contract_digest|bytes32=exact_slot_digest
96|terminal_proof_digest|bytes32=exact_upstream_subsystem_terminal_proof
handle_profile|1=KERNEL_COMBINED_kind22_required
handle_profile|2=SURFACE_EXECUTION_kind23_optional_if_linked
handle_profile|3=ACTOR_RUNTIME_INTEGRATED_kind32_required_for_Actor
handle_profile|4=ACTOR_DISTRIBUTION_kind24_optional_if_linked
handle_profile|5=SUPERVISOR_FACTORY_kind25_required_for_Actor
receipt_order|numeric_present_handle_ordinal|count_popcount_exact_used_handle_mask
base_actor_profile|required_handles=1_3_5|optional_handles=2_4
validation|slot_ordinal_kind_generation_state_pair_and_contract_exact_equality
validation|missing_extra_duplicate_out_of_order_ACTIVE_RETIRED_or_nonzero_pair_reject
evidence_dag|Actor_terminal_proof_precedes_handle3_receipt|handle3_receipt_may_hash_Actor_proof
evidence_dag|Actor_proof_may_read_handle3_tuple_but_must_not_hash_Runtime_receipt_or_Runtime_proof
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=17f7d07e2cbe22126ec73ae088a70c9e94f7e4c76218f4ba0eb5badb9bd3ff8c
payload_sha256=54591d015f5b7ba943a5c1a2c04d2449280788978f6f954263eaade450c04c96
-->

Canonical SHA-256:
`54591d015f5b7ba943a5c1a2c04d2449280788978f6f954263eaade450c04c96`.

## 9. Selected ABI and exact runtime profile

The per-run group envelope is exactly:

| Offset | Field |
| ---: | --- |
| 0 | `abi_version:u32 = 1` |
| 4 | `receipt_bytes:u32 = 128` |
| 8 | `owner_class:u32 = ACTOR_TASK(2)` |
| 12 | `group_rank:u32 = 1..6` |
| 16 | `lifecycle_generation:u64` |
| 24 | `mapping_generation:u64` |
| 32 | `scanned_record_count:u32` |
| 36 | `terminal_state:u32 = FROZEN(1)` |
| 40 | `live_count:u64 = 0` |
| 48 | `pending_count:u64 = 0` |
| 56 | `nonzero_pair_count:u64 = 0` |
| 64 | `inventory_root[32]` |
| 96 | `group_contract_digest[32]` |

For every rank, `lifecycle_generation` is the one common lifecycle generation
and `mapping_generation` is the parent `ACTOR_TASK` external-mapping
generation from the eventual 192-byte proof. Every `LOGICAL_CENSUS` inventory
entry copies that parent generation at offset 24, and every census record
copies it as `snapshot_generation` at offset 96. A child mapping's distinct
generation appears only in its exact `ActorTerminalUnmapReceiptV1` and the
matching `UNMAP_RECEIPT` inventory entry. No implementation selects a
generation source per row.

All six ranks are present exactly once. Their Merkle leaves use the shared
Memory lifecycle domain:

```text
leaf = SHA256("tetra.memrt.child.v1\0" ||
              LE32(ACTOR_TASK) || LE32(group_rank) ||
              LE32(128) || SHA256(exact_group_receipt_128))
node = SHA256("tetra.memrt.node.v1\0" || left32 || right32)
```

Leaves are in rank order 1 through 6. An odd last node is promoted unchanged.
Digest sorting, missing groups, duplicate ranks and implementation-selected
order are fatal.

The shared 192-byte `MemrtExternalOwnerTerminalProofV1` is consumed without a
second representation:

| Offset | Actor requirement |
| ---: | --- |
| 0..47 | exact ABI, class, flags, lifecycle and mapping tuple |
| 48 | kind-13 `ACTOR_TASK_COMPOSITE_LAYOUT` digest |
| 80 | SHA-256 of exact 3,670,016 mapping bytes after whole-VMA `PROT_READ` |
| 112 | Merkle root of the exact six group receipts |
| 144 | kind-32 `ACTOR_RUNTIME_INTEGRATED` digest |
| 176..187 | live, pending and nonzero-pair counts, all zero |
| 188 | child receipt count, exactly 6 |

The raw 128-byte subsystem receipt repeats the class, generation, mapping,
layout and zero counts and stores `SHA256(exact terminal proof 192)`. Tuple
inequality is fatal before Memory-root teardown.

## 10. Lifecycle, ownership and evidence ordering

The generated Kernel coordinator is the only proof assembler. Actor workers
produce no receipts. The order is fixed:

1. stop D24 remote admission and obtain its independent handle-4 proof if D24
   is linked;
2. close local Actor/Task admission while the Kernel scheduler and Memory
   runtime are still live;
3. join the reactor and blocking workers after their completions and pins are
   zero, then drain mailboxes, Tasks, scopes, relations, supervisors, every
   Kernel Actor ticket and every Actor-owned descriptor, then close Actor,
   Surface and Blocking domains in that order;
4. every helper drains bounded memrt maintenance, retains its absolute memrt
   TLS base, restores FS to zero, performs the memrt-owned full-word detach CAS,
   clears `r15`, publishes release-exit and exits; the
   retained physical-ID-1 main acquire-joins all helpers, proves no Actor
   executes on any worker, freezes the Kernel Actor sources and streams rank-4
   census records through fixed coordinator scratch; `P=1` has zero helpers
   and follows the same retained-main path;
5. retained main applies whole-VMA `PROT_READ` to the 262,144-byte Actor shadow
   sidecar, scans all 4,096 rows and captures their rank-1 census and exact
   content digest. It alone drives `ActorSidecarTeardownControlV1` through
   PREPARED and SYSCALL_INFLIGHT, invokes raw `munmap` exactly once, leaves the
   receipt invalid on any error, and on success publishes UNMAPPED, finalizes
   exact receipt bytes 0..123, writes UNMAPPED2 last, acquire-copies, rechecks
   and hashes it, publishes RECEIPT_FINALIZED, releases the exact sidecar charges
   and publishes CHARGE_RELEASED. No dependent group may
   publish before that state, and main has not performed ordinary memrt detach;
6. apply whole-VMA `PROT_READ` to the structured-scope mapping, scan every
   rank-2 source in physical ordinal order, hash and retain its authenticated
   tuple with receipt terminal state zero, then unmap it once. Only successful
   return permits bytes 0..123 followed by UNMAPPED2 last; acquire-copy,
   recheck and hash precede release-publication;
7. apply whole-VMA `PROT_READ` to relation metadata and SystemEvent mappings;
   scan all rank-3 rows and the rank-6 `SupervisorRuntimeV1` rows while those
   bytes still exist, hash both mappings, retain both receipt states as invalid
   zero, and unmap each once in declared order. Each successful return alone
   permits that receipt's UNMAPPED2-last finalization and release-publication;
8. apply whole-VMA `PROT_READ` to the Kernel scope-binding and deadline
   mappings, scan every rank-5 source, hash both mappings, retain both receipt
   states as invalid zero, and unmap each once in declared order. Each
   successful return alone permits that receipt's UNMAPPED2-last finalization
   and release-publication. For steps 6 through 8, error or a crash window
   preserves an invalid receipt, publishes no dependent group, releases no
   charge and permits no retry by a successor process or thread. Each successful
   receipt is acquire-copied, rechecked, hashed and release-published before its
   exact mapping charge is released; the dependent group remains unpublished
   until after that release;
9. hash the already immutable supervisor-factory RData image, including its
   registry rows, config extents and both dispatch switches, without copying
   program bytes into kind 32;
10. close every remaining nonprocess Memory domain. Retained main then performs
    its ordinary memrt-owned absolute-base detach; Actor never reads `%fs:56`;
11. perform the final Memory trim while lifecycle authority is still `ACTIVE`
   and reject any unfinished maintenance, live cache owner or pending remote
   work;
12. release-CAS the profile-neutral lifecycle authority from
    `ACTIVE/NONE/1` to `QUIESCING/COORDINATOR/1` on the retained main worker;
13. invoke exactly once the no-argument private
    `__tetra_memrt_freeze_teardown_plan_v5` transaction. It authenticates the
    same main identity, configuration and private root, places the typed-owner
    directory and Memory root in `QUIESCING`, revalidates final-trim state,
    builds the Memory-only `PlanV5` from every retained Island mapping, the
    mandatory allocator/root mappings and each actually present lazy arena,
    seals its 528,384-byte VMA read-only, and writes the exact 128-byte plan
    receipt. Capacity is 4,104 rows of 128 bytes, logical bytes are 525,376,
    live rows are 2..4,104 and productive unmap batches are at most 17. Cached
    span/direct mappings and all top-level external mappings are forbidden.
    The earlier child scans are immutable semantic-join receipt producers, not
    `PlanV5` inputs;
14. apply whole-VMA `PROT_READ` to `ACTOR_TASK` and Runtime, scan the 4,096
    composite rows for ranks 1 and 6 without allocation or callback and hash
    the exact 3,670,016 frozen `ACTOR_TASK` bytes into rank-1 inventory; the
    sidecar bytes are already inaccessible and only its finalized receipt and
    pre-unmap census/digest remain readable;
15. freeze the resource-governor projection at the exact retained
    `ACTOR_TASK`-only charge and finish every inventory/census digest; no child
    mapping may be read after its unmap receipt;
16. validate ranks 1 through 6, including sidecar control CHARGE_RELEASED, then
    and only then publish all six group
    receipts in numeric order into coordinator-owned fixed storage;
17. revalidate the already computed rank-1 mapping digest against the frozen
    bytes, hash the six group receipts and publish the Actor proof/raw receipt
    into the fixed `ACTOR_TASK` raw slot reserved for
    `KernelExternalOwnerFreezeSetV1`, without mutating `PlanV5` or its receipt;
18. create Runtime handle receipts in numeric order; handle 3 consumes the
    already published Actor proof digest;
19. publish the Runtime terminal proof;
20. construct immutable `KernelExternalOwnerFreezeSetV1` at evidence-page
    offset 128 from the sealed Memory `PlanV5` digest and receipt, exact root
    generation and every exact external proof/raw slot, including
    `ACTOR_TASK`; no Memory-root external-proof mirror exists;
21. construct immutable `KernelExternalOwnerPlanV1` at evidence-page offset
    960 from the `KernelExternalOwnerFreezeSetV1` digest and every present
    top-level external mapping tuple/rank; neither plan is mutated by this
    composition;
22. seal the complete 4,096-byte evidence VMA read-only, rehash the plan
    receipt, freeze set and external plan, publish lifecycle `FROZEN`, then
    invoke exactly one Memory shutdown call; the coordinator never reopens the
    evidence VMA, retries or issues a second call; and
23. after that call transfers teardown authority, allow Memory-root teardown;
    the retained main is already memrt-detached from step 10. The external plan
    unmaps `ACTOR_TASK`, releases the retained state-class/root/parent charges
    to zero and only then unmaps Runtime. The already unmapped sidecar is
    represented only by its finalized child receipt and is not a sixth
    top-level plan entry.

This is an evidence DAG, not a mutual attestation. Actor proof reads the exact
handle-3 tuple but does not consume the Runtime receipt digest. Runtime handle
3 consumes the Actor proof. A reverse edge is forbidden.

Writer publication uses release order after complete bytes and digests are
written. Verifiers acquire-load, copy, acquire-load again and accept only
identical generation and sequence snapshots. A worker join is the
happens-before edge for non-atomic Actor state. No mutable mapping is reopened
after `PROT_READ`.

## 11. Resource limits and deterministic failure

The static limits are:

- `ACTOR_TASK`: 4,096 records x 896 bytes = 3,670,016 bytes;
- structured mapping: 46,153,728 bytes;
- relations metadata: 67,108,864 bytes;
- SystemEvent mapping: 16,777,216 bytes;
- fixed state/task charge: 114,311,168 bytes;
- dynamic state/task budget after fixed charge: 422,559,744 bytes;
- six unmap receipts: 768 bytes;
- six group receipts: 768 bytes;
- thirty-seven inventory entries at 128 bytes: 4,736 bytes;
- 1,074,614 logical census records at 128 bytes: 137,550,592 bytes;
- three to five Runtime handle receipts at 128 bytes, with five used for the
  payload cap; and
- one 192-byte Actor proof plus one 128-byte raw receipt.

Proof creation uses one 16,384-byte `ActorTerminalProofScratchV1` owned by the
generated coordinator. It contains the 37 inventory entries, six unmap
receipts, six group receipts, proof/receipt output, one 4,096-byte source-row
scratch, one 128-byte census scratch and SHA-256 states. Bytes 13,504..13,567
are one 64-byte, 64-aligned `ActorSidecarTeardownControlV1`; bytes
13,568..16,383 are a required-zero 2,816-byte tail.

The teardown control has atomic `u64 control` at 0 relative to its region,
with state bits 0..7 and teardown-generation bits 8..63; `sidecar_base:u64` at
8, `sidecar_extent:u64=262144` at 16, nonzero
`mapping_generation:u64` at 24 and exact `layout_digest[32]` at 32. States are
EMPTY=0, PREPARED=1, SYSCALL_INFLIGHT=2, UNMAPPED=3,
RECEIPT_FINALIZED=4 and CHARGE_RELEASED=5; values 6..255 are corruption. Only
retained main may strong-CAS the complete word, with acquire-release success
and acquire failure, and every post-PREPARED transition preserves the same
nonzero generation. Unpublished scratch is EMPTY/generation zero with the
remaining control bytes zero. This scratch is single-use in v1. After
completing and authenticating the tuple, retained main alone strong-CASes
exactly EMPTY/0 to PREPARED/1. One is the sole legal published teardown
generation and every later state preserves it. Zero after PREPARED, any other
v1 value, scratch reuse or a second PREPARED is corruption. Reusable scratch or
a counter requires a versioned successor. The typed constant is not a mapping,
memrt TLS, WorkerBinding, ActorSlot, TaskJoin, route, domain or lifecycle
generation.

Each source row is hashed, projected to one census record and fed to the
domain hash before the scratch is reused. Production therefore retains no
unbounded census vector. It allocates no Memory object, grows no container,
recurses, invokes user code or enqueues work. Every count and byte sum is
checked in `u64` before conversion to an address or `u32` field.

A promotion run additionally receives pre-opened, pre-sized local evidence
outputs. Their Actor-packet binary payload is bounded by exactly 275,580,992
bytes: 136,634,368 exact frozen mapping bytes, 1,388,800 supplemental Kernel/
governor source bytes, 137,550,592 census bytes and 7,232 fixed record bytes.
The fixed term is exactly `37*128 + 6*128 + 6*128 + 5*128 + 192 + 128 =
7,232`; the complete sum is `136,634,368 + 1,388,800 + 137,550,592 + 7,232 =
275,580,992`.
The 64 physical `WorkerLocalV1` rows are captured once (12,288 bytes) and that
one source identity drives both Kernel Actor inventory kinds 3 and 6; their
census records remain distinct. No producer duplicates those source bytes when
claiming the bound.
The manifest is separately bounded to 1,048,576 bytes. The supervisor static
image is not duplicated; the exact linked binary is a separately hashed input.
An evidence write or size failure makes that run non-promotable but never
reopens a mapping or prevents the runtime from finishing its terminal proof.

A stale digest, mismatched group, nonterminal row, live pair, failed whole-VMA
protection, alias, scan overflow, child receipt failure or proof-cycle attempt
uses the fixed ABI-corruption diagnostic and `exit_group(70)` before
Memory-root teardown. No failure creates a partial receipt, substitutes a
zero digest, skips a group or falls back to kind 13.

## 12. Canonical integrated preimage

The exact LF-terminated static kind-32 preimage is:

```text
schema=tetra.actor.runtime.integrated.v1
target=linux-x64
target_id=1
endian=little
decision=TD-005-I
actor_runtime_base_sha256=b5ce0e2a76a2020b7ef1dd0dd55e3e8291f8e69ed6649ba0923b09fc3ea6076c
actor_task_composite_layout_sha256=5ffd186a6b202c7de1b7792b340dfbabcc556d929c7a5b7d712f6f2b81f03461
actor_shadow_context_sidecar_sha256=89ca6d4fb28f06094bbe4d51ae0c21eed412d39953e4368e719189de1cbffba8
actor_entry_abi_sha256=3779b2d5506eec219ac5930b2e6c765efc60d8d56fd6589c12c429b58e32c7d6
task_result_header_sha256=cb0820dcc35ca7e9dac240c189bdcf65296c137bcf2091bd97593e49636a021b
actor_structured_scope_sha256=bbe8a09823bb2b0d4588099fd72329bf375210347451774498629809eeace462
actor_relations_supervision_sha256=f6cf13a0bfaa446e13209be0f9312269723dd025b1cf4cc77a17e9a20bcf16ee
supervisor_factory_sha256=58fe0a00e80baf84fb7b0cc4f50921321503a9b7d121c98611ad78c3c4b4b109
actor_wire_sha256=445b80b3222433a66280f3a30b8530d9c6209d9dd1e685acd69b891e92c20dd9
security_sp1_source_sha256=3ce71a57246be3d6167dca06dd2738d44be6512a8fa400244eb20aa20c105403
security_trust_bootstrap_source_sha256=4eb64b38656b1fe558587427fbb290cad04f88a9a452bff6107908ea1e184289
security_credential_profile_sha256=a946a47c28c9f5903a754656054e323b53100660c187e1529658fc12368d3fec
execution_kernel_combined_sha256=377b5544bbb6d24e6ff783af57a438a0f72bd1795239c4cffea7d0d2bb5f03af
memory_callabi_v3_sha256=b20981d996e1cae64c91e0fdb9a17f7aadcb07addae7e01eccc4990eaee9075e
memory_full_provider_sha256=7388830e6fa9f9604bf27fcd935db87bb25f2e93cbc1f536717709b7d8a05c61
memory_lifecycle_binding_sha256=70716c0b6f3a6f646e5e0471961a7240d34730108bdc909f1174c805e2295952
memory_process_root_sha256=1e7c3311b2e6ae01d2c091178ce67f1926c12d6cba0e43010b3b231b8b1776d6
memory_typed_owner_directory_sha256=91baf082ea2cf652bf8bb26c8254469ea360f6afdddbe0498a1bfec2f1ff6ab0
memory_domain_owner_layout_sha256=c5551d50ec52a00dc65061a69325e450d9b17918bd66bd817996b3818919396d
memory_kernel_companion_sha256=b2b37268d87a8bc0f9af0cf1624420a40edca650b3b8038e45f7f4ec38b590d9
memory_typed_owner_bind_physical_sha256=ee98f479344bd81bc262eb922dd7354928886ce7d8455b467988d2dcc7e4b2d7
object_contract_registry_schema_sha256=16c0c2948fb7d6516c199d191320ed2968419c5c559d4329462202ca42cc9ba7
terminal_inventory_schema_sha256=61ea9f8bd140ec2d5f10ddda82f087f9b74f853338fcd38d1f390b1518fb5e30
terminal_group_core_sha256=240a50c24537d12d0b975704415ab860afb6bedddedbb1dcf945728dcf256597
terminal_group_structured_sha256=0a8f824b968890c1940997f07e946b55d5dfe5d6fe4a7cf4e44cb927bee60c51
terminal_group_relations_registry_sha256=ef171655c76f3b48ba906cf541c6d622bf7b6ee18c2a1d4a41f8235e5c4e9227
terminal_group_kernel_actor_sha256=8a1912413d9fce0891630563e9777f5439818bc8b681f190740f780743493361
terminal_group_kernel_scope_sha256=a6c7b94180961bcdc1662f8f9c547084ec0a1bc5da6874de6f1f1aedfef89dce
terminal_group_supervision_factory_sha256=c071fee43c2ad3d082c319495ef56fbb22222d54b557f3da78b01dbed09a9c84
runtime_handle_terminal_receipt_sha256=54591d015f5b7ba943a5c1a2c04d2449280788978f6f954263eaade450c04c96
object_contract|kind=32|name=ACTOR_RUNTIME_INTEGRATED|static_RData_digest=true
runtime_owner|handle=3|kind=32|state_ACTIVE_for_lookup|state_QUIESCING_pair_zero_for_terminal
runtime_profile|required_handles=1_KERNEL_3_ACTOR_5_SUPERVISOR|optional=2_SURFACE_4_DISTRIBUTION
requirement_closure|local_Actor_or_Task_operation_implies_kind31_kind32_kind13_kind25_kind26_kind3_kind22_and_Memory_closure|remote_operation_additionally_implies_kind24
local_scope|Actor_Task_scheduler_mailboxes_results_scopes_relations_supervision_registry_factory_and_Kernel_Actor_services
distribution_boundary|kind24_D24_and_kind32_independent_sibling_leaves|handle4_D24_mapping_optional|sole_join_final_192byte_P59_note
dependency_orientation|base_to_Wire|base_to_factory_to_relations|base_plus_Wire_relations_Kernel_Security_to_D24|base_scope_factory_relations_Wire_and_local_static_leaves_excluding_D24_to_kind32
dependency_backedge|D24_to_kind32_forbidden|kind32_to_D24_forbidden|kind32_to_local_predecessor_forbidden|handle3_handle4_collapse_forbidden
program_boundary|call_shape_table_descriptor_registry_factory_image_content_and_program_note_excluded
terminal_group_receipt|size128_align8|ACTOR_TASK_class2|ranks1_to6_all_present|counts_zero
terminal_group_order|CORE_LOCAL1|STRUCTURED_SCOPE2|RELATIONS_REGISTRY3|KERNEL_ACTOR_EXECUTION4|KERNEL_SCOPE_DEADLINE5|SUPERVISION_FACTORY6
terminal_group_merkle|domain_tetra.memrt.child.v1_NUL_and_tetra.memrt.node.v1_NUL|fixed_rank_order|odd_promote
actor_terminal_proof|MemrtExternalOwnerTerminalProofV1_bytes192|layout_at48_kind13|content_at80_exact3670016|children_at112_six_groups|semantic_at144_sha256_this_preimage|counts0|child_count6
runtime_handle3_receipt|RuntimeHandleTerminalReceiptV1_bytes128|QUIESCING3|pair0|contract_sha256_this_preimage|terminal_proof_digest_exact_Actor_proof
evidence_dag|D24_terminal_evidence_independent|local_join_then_six_groups_then_Actor_proof_then_Runtime_handle3_then_Runtime_proof|release_join_only
evidence_cycle_forbidden|Actor_proof_reads_handle3_tuple_but_never_Runtime_receipt_or_proof_digest
evidence_scan_order|reactor_and_blocking_join_then_Actor_drain|helpers_memrt_detach_clear_r15_release_exit_then_retained_main_acquire_join_and_rank4|retained_main_freeze_scan_hash_ACTOR_SHADOW_then_exact_once_munmap_UNMAPPED2_last_receipt_finalize_charge_release_before_group|freeze_scan_hash_exact_once_munmap_UNMAPPED2_last_rank2|freeze_scan_rank3_and_rank6_runtime_hash_exact_once_munmap_UNMAPPED2_last_relations|freeze_scan_hash_exact_once_munmap_UNMAPPED2_last_rank5|all_six_error_or_crash_no_retry_no_valid_receipt_no_group_no_charge_release|hash_factory_RData|close_remaining_nonprocess_domains_then_main_memrt_owned_absolute_base_detach|final_Memory_trim_ACTIVE|authority_QUIESCING_COORDINATOR|exact_once_private_freeze_transaction_places_directory_and_root_QUIESCING_builds_seals_Memory_only_PlanV5_and_writes_receipt|freeze_scan_hash_ACTOR_TASK_ranks1_and6|publish_ranks1_to6_only_after_sidecar_CHARGE_RELEASED|revalidate_rank1_digests_then_publish_Actor_proof_to_ACTOR_TASK_raw_slot|KernelExternalOwnerFreezeSetV1_at_evidence128_binds_PlanV5_digest_receipt_root_generation_and_external_proofs|KernelExternalOwnerPlanV1_at_evidence960_binds_freeze_set_and_top_level_mapping_ranks|seal_evidence_page_R_NX|publish_FROZEN|exactly_one_Memory_shutdown_call
task_join_terminal|wait_states_IDLE0_ARMING1_PARKED2_NOTIFIED3_TIMED_OUT4_CANCELED5_SNAPSHOTTING6_CLEARING7|all4096_bootstrap_generation1_first_arm2_zero_CORRUPT
task_join_terminal|strong_fullword_terminal_to_CLEARING_sole_cleanup_lease|winner_clear_target_and_bytes8_to127_then_release_IDLE_last|loser_no_write|generation_no_wrap_decrement_reuse
task_join_terminal|compatible_result_whitelist_EMPTY_to_BUILDING_to_RESULT_READY_only|max2_compatible_CAS_losses|max3_cleanup_CAS_attempts|skip_rollback_transfer_join_drop_third_loss_wait_epoch_or_reserved_change_CORRUPT
sidecar_teardown|control64_scratch13504_to13567|tail13568_to16383_zero|retained_physical1_main_only|initial_EMPTY_generation0_other_bytes_zero|EMPTY0_PREPARED1_SYSCALL_INFLIGHT2_UNMAPPED3_RECEIPT_FINALIZED4_CHARGE_RELEASED5
sidecar_teardown|v1_single_use_generation_exact1|strong_CAS_EMPTY0_to_PREPARED1|later_states_preserve1|zero_after_PREPARED_other_value_scratch_reuse_second_PREPARED_CORRUPT|future_counter_requires_versioned_successor
sidecar_teardown|terminal_receipt_invalid_before_successful_exact_once_munmap|no_retry|charge_after_receipt|group_after_charge|Actor_never_reads_copies_serializes_memrt_fs56
unmap_receipts|all6_initial_terminal_state0_invalid_unpublished|success_only_write_bytes0_to123_then_UNMAPPED2_last|acquire_copy_recheck_hash_before_release_publish|receipt_publish_before_exact_charge_release_before_group|error_or_crash_no_retry_no_valid_receipt_no_group_no_charge_release
digest_dag|D24_and_kind32_are_sibling_object_rows|neither_static_preimage_consumes_other|final_192byte_P59_note_is_sole_final_program_join
resource|actor_task_mapping_bytes=3670016|records=4096|record_bytes=896
resource|actor_shadow_sidecar_bytes=262144|records=4096|record_bytes=64|separate_from_kind13
resource|Actor_STACK_usable_bytes=536870912|normal=268435456|shadow=268435456|guards_separate_reserved_virtual
resource|fixed_state_task_bytes=114311168|dynamic_state_task_bytes=422559744
resource|unmap_receipts=6x128|group_receipts=6x128|inventory_entries=37x128|census_records=1074614x128|runtime_receipts=3_to5x128|max_runtime_receipts_for_cap=5|proof_bytes=192|raw_receipt=128
resource|proof_scratch_bytes=16384|sidecar_control_offset=13504_bytes64|required_zero_tail_offset=13568_bytes2816|promotion_binary_payload_max=275580992|promotion_manifest_max=1048576|static_image_external_not_duplicated
resource_arithmetic|raw_frozen=136634368|supplemental=1388800|census=137550592|fixed=7232|sum=275580992
evidence_source_dedup|WorkerLocalV1_64x192_captured_once|inventory_kinds3_and6_distinct_census_records_same_source_identity
evidence_privacy|raw_inventory_census_source_bytes_and_ASLR_local0600_restricted_nonpromotable|validate_before_redaction|public_only_digests_counts_verdict
failure|wrong_dependency_group_order_mapping_tuple_generation_state_pair_digest_count_or_protection=exit_group70_before_Memory_root
compatibility|kind13_kind24_old_integrated_digest_per_program_digest_and_mutable_registry_cannot_substitute
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=88f797a9e5c3451eb5e99c4c8ae981105803fc7c8d8a6ee4f370e086ded99ba2
payload_sha256=b6c761cb61a5201f11af220e773386311123b77c2d05512e68e62a6535b85048
-->

The two literal canonical tokens containing `final_192byte_P59_note` are frozen
legacy labels inside the already published static kind-32 v1 preimage. They are
not a wire-schema authority and must not cause emission or acceptance of a v1
program note. Their only semantic contribution is the acyclic assertion that
kind 32 and D24 meet at one downstream program-identity join. P68's exact
224-byte TargetNoteV2 supersedes the old join without changing kind 32 because
all concrete program-note bytes are explicitly excluded from this static
preimage. Altering those two opaque labels would create an unnecessary kind-32
ABI cascade and is therefore rejected.

Canonical kind-32 SHA-256:
`b6c761cb61a5201f11af220e773386311123b77c2d05512e68e62a6535b85048`.

The canonical preimage contains only static dependency digests and schemas.
`sha256_this_preimage` denotes this computed kind-32 digest when written into a
runtime object or receipt; it does not place the digest inside its own input.

## 13. Static and per-program notes

Every implementation object that provides the static local runtime carries a
96-byte `.note.tetra.actor.integrated.v1`:

| Offset | Field |
| ---: | --- |
| 0 | `abi_version:u32 = 1` |
| 4 | `note_bytes:u32 = 96` |
| 8 | `target_id:u32 = 1` |
| 12 | `flags:u32 = 0` |
| 16 | kind-32 digest `[32]` |
| 48 | Actor runtime base digest `[32]` |
| 80 | `reserved_zero[16]` |

The downstream linker emits exactly one `ActorProgramTargetNoteV2` at reserved
symbol `__tetra_actor_program_target_note_v2` in reserved RData section
`.note.tetra.actor.program.v2`. It is 224 bytes, 64-aligned, little-endian and
immutable after link. The exact wire authority is P68
`actor_task_program_dispatch_v1.md`; the repeated layout here is a consistency
projection:

| Offset | Bytes | Field | Exact rule |
| ---: | ---: | --- | --- |
| 0 | 4 | `abi_version` | u32 little-endian, value 2 |
| 4 | 4 | `note_bytes` | u32 little-endian, value 224 |
| 8 | 4 | `target_id` | u32 little-endian, value 1 |
| 12 | 4 | `flags` | u32 zero |
| 16 | 32 | `actor_entry_abi_digest` | exact kind-31 digest |
| 48 | 32 | `actor_runtime_integrated_digest` | exact kind-32 digest |
| 80 | 32 | `call_shape_table_digest` | exact concrete table digest |
| 112 | 32 | `program_registry_digest` | exact concrete registry digest |
| 144 | 32 | `p68_provider_bound_plan_v2_digest` | exact physical-plan digest |
| 176 | 32 | `capability_union_digest` | exact final-union digest |
| 208 | 4 | `call_shape_row_count` | u32, 1 through 65,535 |
| 212 | 4 | `program_registry_row_count` | u32, 0 through 4,096 |
| 216 | 8 | `reserved_zero` | exact zero |

The linker computes the note digest as
`SHA256(UTF8("tetra.actor-program-target-note.linux-x64.v2\0") ||
exact_note_bytes_0_through_223)`. The digest is not embedded in the record.
D24 has no dedicated field: its optional exact kind-24 row and requirement bit
12 are transitively bound by `capability_union_digest`. Kind 32 excludes D24,
the concrete tables, P68 plan and the union; TargetNoteV2 is the sole final
program-identity join. P61 remains the logical program authority; P68 remains
the provider/Code/layout authority. Neither digest substitutes for the other.

A TargetNoteV2 with a correct kind-32 value but stale P61, P68, shape or union
value rejects that program. A static runtime object with any program digest in
its integrated note rejects before section merge.

## 14. Roadmap ownership and deterministic assembly

The roadmap has one implementation owner for each group leaf, inventory
producer and scanner. The named owner may consume predecessor layouts, but it
alone publishes that group's generated contract and implementation evidence.
The runtime coordinator later emits the per-run receipt through the generated
producer.

| Rank | Group | Contract/scanner owner | Required predecessor consumed |
| ---: | --- | --- | --- |
| 1 | Core local Actor/Task | `V1-063B` | `V1-063A` slot, waiter and composite mapping |
| 2 | Structured scope | `V1-066E` | `V1-066A` through `V1-066D` |
| 3 | Relations/registry | `V1-067` | `V1-065` and the local relation ABI |
| 4 | Kernel Actor execution | `V1-064` | `V1-063A` and `V1-045` |
| 5 | Kernel scope/deadline | `V1-066E` | the `V1-066D` Kernel binding/deadline implementation |
| 6 | Supervision/factory | `V1-068` | `V1-066E` and `V1-067` |

`V1-068` generates rank 6 and the complete local predecessor bundle, but it
does not emit kind 32. V1-068T is the separate terminal implementation and
outcome producer: it owns the closed terminal schemas, independent arithmetic
parser, cap-minus/exact/plus vectors, exhaustive TaskJoin and sidecar state-
machine schedules, fault/race/crash harnesses and one real required-handle
`0x15` run. That run is always `DEVELOPMENT_NONPROMOTABLE`; synthetic `0x1f`
is a boundary fixture only. Static V1-068 and terminal V1-068T remain distinct
direct inputs to V1-078, V1-080 and V1-085.

`V1-071` and `V1-072` consume the necessary shared
predecessors to implement sibling Wire/security-bound D24. `V1-074` is the sole
kind-32 assembler: it validates ranks 1 through 6 in numeric order, proves D24
is absent from the preimage, computes the static kind-32 digest and emits the
integrated note. Concrete call-shape rows, program-registry rows, D24 and
program bytes are not assembler inputs. Runtime handle 4 remains separately
bound to D24. The P68 linker step later binds kind 32, unchanged P61 registry,
provider-bound P68 plan v2 and final capability union, which transitively
authenticates optional D24, into the 224-byte TargetNoteV2.

V1-078 is the first producer permitted to create a real full-mask `0x1f`
software-promotion candidate. Its task input must name and digest the exact
V1-073E D24 executable-closure/terminal artifacts plus Surface, filesystem,
broker, security, static-Actor and terminal-Actor outputs; graph ancestry alone
is insufficient. V1-080 and V1-084H replay the same producer generation.
V1-085 binds exactly fifteen ordered report rows, with
`actor-terminal-proof.json` at row 9 as `IMPLEMENTATION_PRODUCER_REQUIRED` and
`DEVELOPMENT_NONPROMOTABLE` until the matching V1-078/V1-080/V1-084H real
`0x1f` outcomes exist. A fourteen-row registry or hidden support registry is
incompatible.

## 15. Migration and implementation order

Implementation proceeds in this exact order:

1. regenerate stable Actor base, Kernel and Memory leaves;
2. generate Wire from Actor base;
3. generate supervisor factory from Actor base, then relations from both;
4. in parallel where predecessors permit, generate D24 from Actor base, Wire,
   relations, Kernel and Security with no kind-32 input;
5. generate and replay the inventory and six local terminal-group contracts;
6. generate the Runtime-handle receipt layout and vectors;
7. regenerate the object-contract schema/registry digest S;
8. regenerate this kind-32 preimage from Base, Scope, factory, relations, Wire
   and every declared local static leaf while proving D24 absent, then emit the
   static note;
9. emit object-contract kind 32 and requirement bit 17 from typed IR;
10. validate the concrete linker rows and compute downstream
   `capability_union_digest` U with kind 32 present;
11. bind Runtime handle 3 to kind 32 and handle 4 only to D24;
12. implement fixed-storage group scanners and receipts in rank order;
13. implement the Actor-to-Runtime evidence DAG and external unmap order;
14. generate and independently reparse exact 224-byte TargetNoteV2; bind P61
    logical registry and P68 physical plan separately and optional D24 only
    through its final-union row and bit 12; and
15. run stale-object, proof-vector and shutdown adversarial tests before any
    release evidence is promotion-eligible.

The old integrated digest
`f268eaaf7eefa673298cb9dcbe0756443a47bb763525b625a8a90ae242b0d8fa`
has no compatibility adapter. Objects containing it fail with
`actor_runtime_v1_stale_object_rebuild`.

## 16. Negative tests

Static/link tests must reject:

- kind 13, D24 or a per-program digest substituted for kind 32;
- a missing local leaf, duplicate kind-32 row or different digest for kind 32;
- relation/supervision consuming kind 32 and creating a digest cycle;
- Wire, factory, relations or D24 consuming kind 32; D24 omitting Base, Wire,
  relations, Kernel or Security; kind 32 consuming or embedding static D24;
  either sibling digest nested in the other's preimage; a kind-32 backedge into
  a local predecessor; and Runtime handles 3 and 4 collapsed;
- object-contract schema digest S replaced by concrete capability union U, or
  any edge from kind 32 back to U;
- a concrete factory image, call-shape table or descriptor registry placed in
  the static preimage;
- stale cache/LTO objects, an old integrated note or a target-note collision;
- any group leaf containing `sha256_this_preimage`; and
- a wrong group, inventory or Runtime-receipt canonical hash.

Runtime/model tests must reject:

- one Actor executing on two workers or a second worker identity;
- TaskJoin generation zero, first arm other than two, direct terminal-to-IDLE
  cleanup, cleanup from PARKED/SNAPSHOTTING, two cleanup writers, a cleanup
  loser writing bytes, result publication dropping CLEARING, an old-owner
  store after IDLE, cleanup-owner death treated as recoverable, or generation
  wrap/decrement/reuse;
- Task finalization without TASK_FINALIZE_READY=11, READY with nonzero worker,
  direct RUNNING/SCHEDULED to TASK_FINALIZING, wrong-owner READY claim or worker
  death before READY followed by substitute finalization, WorkerLocal retained
  across READY, candidate construction after READY, missing monotone Task bit,
  CAUSE_PUBLISHING lease bypass, lifecycle claim before membership freeze,
  stranded WAITING Task or second cancel ticket;
- a published/claimed activation ticket, nonempty ready queue or lost wakeup;
- deadline dirty-bit loss, unselected-mask clear, mixed desired lanes, duplicate
  heap owner, epoll sleep with dirty/due backlog, returned-old ready loser
  notifying, READY overwrite, FIRED without CONSUMED_ACK, QUIESCE_ACK used as a
  fire ACK, reactor access after QUIESCED, terminal generation wrap, more than
  one timerfd or public deadline descriptor;
- mailbox ABA, a live Task result, scope obligation, relation pair, registry
  name, restart timer or factory call;
- a whole-record zero/copy/CAS that destroys retained generations;
- a FREE slot with non-EMPTY owned region or a RETIRED owned region with a
  non-RETIRED slot;
- swapped, missing, duplicated or digest-sorted terminal groups;
- a `SupervisorRuntimeV1` census in rank 3, its absence from rank 6, or the
  same physical supervisor row counted by both groups;
- reordered, duplicated, gapped or mode-invalid inventory entries;
- an unmap receipt with a wrong group, entry, lifecycle/mapping generation,
  original base/extent, layout, frozen-content digest, zero count or state;
- for any of the six receipts, UNMAPPED2 before that mapping's successful raw
  `munmap`, publication before acquire-copy/recheck/hash, retry after error or
  crash, charge release from an invalid receipt or dependent group publication;
- sidecar `munmap` by a helper, a second syscall attempt, a valid receipt before
  successful return, syscall failure followed by retry/receipt/charge/group,
  charge release before receipt finalization, group publication before
  CHARGE_RELEASED, wrong 64-byte teardown control, nonzero 2,816-byte tail or
  Actor access to memrt `%fs:56`;
- sidecar teardown generation zero after PREPARED, any v1 value other than one,
  a second PREPARED, scratch reuse or main detach before all six receipt
  transactions are terminal;
- a cleanup transition outside `EMPTY -> BUILDING -> RESULT_READY`, a third
  compatible CAS loss, fourth cleanup attempt, result rollback/skip, or a
  transfer/join/drop state while CLEARING;
- a logical census whose inventory generation differs from the parent group
  mapping generation, whose record snapshot differs from the inventory
  generation or whose source-layout digest differs from the group digest;
- wrong mapping extent, partial `mprotect`, writable alias or post-freeze
  mutation;
- a resource governor projection with any nonzero dynamic class, a retained
  charge other than the exact `ACTOR_TASK` split, a failed conservation
  equation or nonzero charge after its external unmap;
- a supervisor static image digest that omits a registry row, config extent,
  INIT switch or DROP switch;
- handle 3 ACTIVE/RETIRED, wrong generation, nonzero pair or kind13 digest;
- handle-3 receipt built before Actor proof or Actor proof hashing Runtime
  receipt/proof;
- D24 shutdown after local Actor proof when handle 4 is present;
- report reuse after any producer, schema, ABI, runtime or dependency change;
- a 14-row, reordered, duplicate or hidden-support V1-085 registry, V1-068T
  promoted from real `0x15` or synthetic `0x1f`, or V1-078 real `0x1f` without
  every exact D24/Surface/filesystem/broker/security/static/terminal input;
- a raw inventory, census, source row, ASLR address or retained generation in a
  public promotion envelope; and
- Memory-root teardown with an incomplete Actor or Runtime proof.

## 17. Evidence gates

Promotion evidence must contain:

- the V1-068T closed terminal schemas, independent arithmetic parser,
  cap-minus/exact/plus fixtures, exhaustive TaskJoin/sidecar model schedules,
  fault/race/crash outcomes and its real `0x15`
  `DEVELOPMENT_NONPROMOTABLE` boundary packet;
- every exact canonical preimage in this document and a recomputed digest;
- the same-commit upstream canonical blocks and file hashes;
- the exact object-contract schema/registry digest S and the downstream
  concrete capability union U proving kinds 3, 13, 22, 25, 26, 31 and 32 plus
  required Memory rows;
- the exact six group receipts, all inventory entries and both Merkle trees;
- the 192-byte Actor terminal proof and 128-byte raw receipt;
- Runtime handle receipts in numeric order and the Runtime proof;
- the whole-VMA protection maps and content hashes;
- model traces for worker join, ticket drain, row scan and evidence ordering;
- all negative vectors from section 16; and
- a manifest envelope that binds HEAD, dirty-state policy, toolchain digests,
  producer identity, schema versions and raw-input hashes.

Software promotion additionally requires the first real `0x1f` generation from
V1-078 with exact D24, Surface, filesystem, broker, security, static Actor and
terminal Actor input digests. V1-080 and V1-084H must replay that generation,
and V1-085 must bind `actor-terminal-proof.json` as ordered row 9 of exactly
fifteen. Synthetic full-mask evidence never promotes.

Raw inventory entries, census records and source rows contain ASLR addresses,
retained generations and internal state. They remain local files with mode
`0600`, restricted retention and `promotion_eligible=false`. The domain
validator reads them before redaction. A public promotion envelope contains
only contract/content digests, bounded counts and the validator verdict.

The domain validator independently reconstructs each preimage and Merkle root.
The seal verifier runs from a fresh checkout and may not consume the producer's
verdict. Historical reports, templates and generated files are inputs only;
they are not approvals.

## 18. Compatibility and change control

Compatibility requires exact equality of the kind-32 digest, every required
leaf, object-contract schema digest S, downstream capability union U and
target profile. There is no field-wise
compatibility mode, runtime negotiation or digest alias.

Any change to a canonical byte, dependency digest, group inventory, scanner
predicate, layout, count, state, Merkle domain/order, note, Runtime-handle
profile or failure rule requires:

1. a new autonomous decision record or explicit revision of TD-005-I;
2. canonical digest regeneration from exact LF-terminated bytes;
3. downstream object, note, manifest, cache and release-evidence invalidation;
4. all negative tests and evidence replay; and
5. independent Actor↔Kernel↔Memory review before promotion.

Residual risks are bounded but nonzero: the upstream digest cascade was still
in progress at this packet snapshot; the terminal scanners and linker support
are specified but not yet implemented; and release claims still require
same-commit runtime/model evidence on the final toolchain. These are explicit
implementation and evidence obligations. They are not open architecture
choices and do not authorize a fallback design.

Decision status: `DECIDED`.
