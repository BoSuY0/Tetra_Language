# Tetra Island Runtime v1

Status: `DECIDED`

Decision ID: `TD-004-I`

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

Target: Linux x86-64 full-v1 runtime. Other targets must preserve the source
semantics and capability invariants through their own physical contract; they
must not claim the Linux mapping or fault behavior without target evidence.

## 1. Problem and selected result

The current native Island value is a mapping-base pointer. Reusing a virtual
address can therefore make a stale value identify a different allocation, and
the current reset path publishes a fresh logical epoch without erasing bytes
from the previous epoch. The current binding draft also has no least-authority
provider for Island backing, no page-rounded mapping identity and no bounded
all-lifetime debug use-after-free profile.

The selected design is deliberately not the least-change implementation:

1. the source value is one affine 8-byte capability containing a stable owner
   ordinal and a nonzero 48-bit capability epoch, never a pointer;
2. one 128-byte owner row is the sole runtime identity and lifecycle authority;
3. reset consumes the old capability, scrubs the exact used high-water and
   returns a new epoch without changing the owner lifecycle generation;
4. a separate sealed two-symbol Island-backing provider owns the mapping
   transaction without granting Execution Kernel authority;
5. the debug profile permanently retains every successfully dropped mapping as
   `PROT_NONE` until final teardown, under exact 4 GiB and 4,096-mapping caps;
6. logical bytes and page-rounded mapped bytes are stored independently; and
7. retained mappings are frozen into the memrt teardown plan before any owner
   metadata is destroyed.

This contract replaces raw-pointer identity, `live_borrows`, rolling quarantine,
a readable retained header and membership in either the eighteen-symbol Memory
provider or the Kernel companion.

## 2. Provenance and observed state

The decision was produced on branch `main` at repository HEAD
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09`. The worktree was dirty. Existing
user-owned modifications and six deleted `dumps/*` paths were treated as inputs
and were neither restored nor promoted as evidence.

Graphify was used for navigation, then every critical claim was checked against
the following exact source bytes:

- `compiler/internal/backend/x64abi/sysv_unix.go`:
  `84f03454a9bbc05f36e0cd6a222483396b4218eefe2d1831594812e20bfb4d9d`;
- `compiler/internal/islandkernel/kernel.go`:
  `ddf724d09e1d7664038862826c824fc967e3b6f4f97e406e5ab79aec1a238094`;
- `compiler/internal/runtimeabi/region_allocator.go`:
  `b7e596cef988882464c34b8a4357f282d790e466cfd7854634f6452d01868719`;
- `compiler/internal/validation/validation_allocation_lifetimes.go`:
  `0f54a66bb6b7e2f95b8c4395997602e2b03013f052ab869b27cf8cf84f262f0a`;
- `compiler/internal/plir/plir_builder_walk.go`:
  `62bc24a74b87c88ed2abb37ae12c0c94382ba9430b233a90930efa808f8d4306`;
- `docs/spec/memory/islands.md`:
  `054e81de9fde89173e391901f4b2c760cc038127025cdd4b74efcb659b21b870`;
- `docs/design/runtime_allocation_contract.md`:
  `5aab4fa33b554a0de5adc8c8b62db0ce5f0a06112e8a1dda0e7e6dd86cc2db24`;
- reviewed Memory binding input:
  `7a36581337a0db6c15b0de9aa59e3c05eefea1800af0a9055988254a7e61b7d0`.

Observed repository facts:

- native Island creation currently writes a four-`u32` header and returns the
  mapping base;
- native reset currently changes only the bump and returns the same base;
- the compiler already consumes the old Island at reset, creates a successor
  lifetime tag and rejects reset while a derived safe slice is live;
- no borrow-end runtime ABI exists, so a runtime `live_borrows` counter cannot
  soundly prove lexical borrow closure;
- zero-capacity Island creation is a supported header-only mapping path; and
- the Kernel companion is independently selected for Kernel maintenance and
  typed-owner binding, not general Island backing authority.

Affected modules and contracts are Island source lowering, runtime allocation
and reset, the sealed backing provider, Memory typed-owner resolution, object
contract rows, PlanV5 teardown, Linux mapping protection, telemetry and release
evidence.

Independent review evidence:

- `/root/ipc_trust_integration_audit`, P21 and RB-P21;
- `/root/memory_r3_rebuttal`, P20 and RB-P20;
- `/root/scalar_memory_integration_audit`, P19; and
- coordinator adjudication after direct source inspection.

The structured memos are evidence inputs, not product authority. Historical
P20 provenance is invalidated because five displayed hashes were not the source
hashes they claimed to reproduce. No P20 conclusion is accepted by continuity.

## 3. Hard constraints

1. A safe stale Island token must never resolve a different owner lifetime.
2. Source code cannot forge, inspect, compare, serialize or cast a capability.
3. Reset consumes one owner and returns one successor owner.
4. The compiler owns lexical borrow proof; one atomic operation gate covers
   runtime operations and closes admission without a late-pin race.
5. An Island mapping, domain pair, allocator authority and owner row have one
   lifecycle and one close owner.
6. Every length addition, round-up, offset and counter uses checked arithmetic.
7. Zero capacity remains valid and still owns one dedicated mapping identity.
8. No reset or terminal publication invokes user code, allocation, a safe point
   or an unbounded retry.
9. Expected resource exhaustion rolls back before ownership or mapping
   publication; a no-status source wrapper then fail-stops deterministically.
10. Post-mutation integrity failure is fail-stop and never returns an owner.
11. The Memory full provider remains exactly eighteen symbols: six v1 prefix
    symbols followed by twelve v2 extension symbols.
12. The Kernel companion remains exactly two Kernel-specific symbols.
13. Debug use-after-free evidence must describe the whole retained mapping and
    the complete remaining user-code lifetime, not a best-effort time window.
14. Final teardown may not dereference an owner arena after unmapping it.

## 4. Alternatives and weighted adjudication

Weights follow the project order: correctness 24, security 14, full-v1
semantics 14, single ownership 14, bounded resources 10, ABI/migration 8,
machine proof 7, performance 4, maintainability 4 and cost 1. Scores are 1..5;
totals are normalized percentages.

| Alternative | C | S | V1 | O | B | ABI | Proof | Perf | Maint | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Raw base plus in-band generation | 2 | 2 | 3 | 3 | 4 | 5 | 2 | 5 | 3 | 5 | 55.8 |
| Wide handle with pointer and generation | 4 | 4 | 4 | 4 | 4 | 2 | 4 | 4 | 3 | 3 | 75.8 |
| Stable ordinal plus u48 capability epoch | 5 | 5 | 5 | 5 | 5 | 4 | 5 | 4 | 4 | 2 | **96.2** |

The stable ordinal design is selected. A raw base cannot prevent virtual-address
ABA. A wide pointer handle still lets physical address identity leak into source
ABI and increases migration surface without removing the owner table. One word
keeps the source slot count stable and forces every operation through the exact
owner resolver.

Separate matrices in the review record selected used-range scrubbing over full-
capacity scrubbing, a separate provider over either provider extension, and
permanent bounded debug retention over rolling quarantine. Each winning design
ranked higher on correctness and provability even when it cost more to build.

## 5. Source semantics and compiler authority

`island_new(capacity)` returns one affine Island value. Its physical source
payload is `IslandCapabilityV2`. The user-facing language keeps the established
`Island` spelling and one-slot width.

`island_make` borrows the exact current capability for the operation. Returned
slices carry a compiler-hidden region subordinate to that capability epoch.
`island_reset` consumes the old capability and returns a new capability with the
same owner ordinal and epoch plus one. `island_drop` consumes the capability.

The compiler rejects reset/drop/transfer while a safe derived slice is live.
It also rejects storing a derived slice beyond the capability region, erasing
the region through a generic, serializing the capability, integer conversion,
FFI projection, comparison and duplicate ownership.

The compiler proof is authoritative for lexical borrows. The runtime has no
`live_borrows` field. `operation_gate` uses its high bit to close admission and
its low 63 bits for transient resolver, make, transfer, reset or drop pins, but
the only valid open counts are 0 through 65,535. A nonconsuming acquisition at
65,535 reports resource exhaustion before acquiring a pin; a consuming owner
at that limit fail-stops because its affine result cannot carry the failure.
Any larger open count is corruption. A reset/drop owner first acquires one
ordinary pin, revalidates its complete identity, then promotes the exact
sole-pin value to closed admission in one CAS. If it observes valid open
contention, it releases exactly its own pin through a full-word CAS loop and
fail-stops without waiting. A closed, zero or corrupt observed value is fatal
without decrement. No path decrements a word whose closed bit is set.

The v1 source operations `island_new`, `island_make_*`, `island_reset` and
`island_drop` have no error carrier. An expected resource failure is still
rolled back completely before publication, but the generated source wrapper
then emits the fixed `island_resource_exhausted` diagnostic and calls
`exit_group(70)`; it never returns a zero/stale Island or slice. Only a trusted
physical helper whose signature explicitly returns `MemoryRuntimeStatusV2` may
return `RESOURCE_EXHAUSTED` to its generated caller. That status is an internal
transaction result, not a new source-visible alternative.

## 6. Canonical physical layout

The following LF-terminated block is the exact layout preimage:

```text
schema=tetra.memory.island-layout.v2
target=linux-x64
endian=little
page_bytes=4096
IslandCapabilityV2|size=8|align=8
capability|bits_0_15=owner_ordinal_u16
capability|bits_16_63=capability_epoch_u48_nonzero
capability|encoding=capability_epoch_shift_16_or_owner_ordinal
capability|all_zero=invalid
IslandOwnerSlotV2|size=128|align=64|count=65536
0|state|atomic_u32|FREE=0|OPENING=1|ACTIVE=2|RESETTING=3|CLOSING=4|RETAINED=5|RETIRED=6
4|ordinal|u32|0_to_65535
8|lifecycle_generation|atomic_u64|nonzero_nonwrapping_after_first_claim
16|capability_epoch|atomic_u64|low48_nonzero|high16_zero
24|capacity_bytes|u64|0_to_2147483631
32|domain_handle|u64|exact_ISLAND_pair_word0
40|allocator_authority|u64|exact_ISLAND_pair_word1
48|backing_base|u64|4096_aligned_while_mapping_exists
56|backing_bytes|u64|logical_capacity_plus_header
64|allocation_token|u64|exact_memrt_direct_mapping_token
72|bump_bytes|atomic_u64|payload_relative_high_water|0_to_capacity
80|operation_gate|atomic_u64|ADMISSION_CLOSED_bit63|pin_count_bits0_to62|pin_cap=65535
88|active_header_bytes|u32|NORMAL=32|DEBUG=4096
92|backing_flags|u32|DEBUG=1|RETAINED=2|other_bits_zero
96|free_next_ordinal_plus_one|u32|FREE_only|0_to_65536
100|reserved_zero0|u32
104|debug_retention_sequence|u64|nonzero_RETAINED_only
112|mapped_bytes|u64|round_up_backing_bytes_to_4096
120|last_scrubbed_epoch|u64|zero_or_exact_prior_low48_epoch
free_row|retain_state_ordinal_lifecycle_generation_capability_epoch_and_free_next_only
retained_row|never_reuse|mapping_PROT_NONE|domain_and_authority_zero|header_must_not_be_read
retired_row|never_reuse
IslandBackingHeaderV2|normal_bytes=32|debug_bytes=4096|align=16
0|magic|u8[8]=TETISL2_nul
8|capability_token|u64|exact_current_ACTIVE_token
16|lifecycle_generation|u64|exact_owner_row_generation
24|header_bytes|u32|32_or_4096
28|flags|u32|DEBUG=1|other_bits_zero
debug_header_tail|32_to_4095|zero
header_role|integrity_canary_only|never_identity_authority|unreadable_after_retention
IslandBackingOpenOutV1|size=32|align=8
0|backing_base|u64
8|backing_bytes|u64|logical
16|allocation_token|u64
24|mapped_bytes|u64|page_rounded
capacity_rule|0_to_2147483631
normal_backing|capacity_plus_32|max=2147483663_hex_8000000f
debug_backing|capacity_plus_4096|max=2147487727_hex_80000fef
mapped_rule|round_up_checked_u64_to_4096|minimum=4096|maximum=2147487744_hex_80001000
zero_capacity|normal_backing=32|debug_backing=4096|mapped=4096|one_dedicated_mapping
payload_base|backing_base_plus_active_header_bytes
domain_charge|exact_capacity_bytes_only|one_live_block
header_charge|process_root_trusted_internal_overhead_only|not_a_domain_child_charge
process_logical_charge|checked_capacity_plus_active_header_bytes|root_may_exceed_sum_domain_bytes_by_exact_live_trusted_headers
reset_scrub_range|payload_base_inclusive_to_payload_base_plus_snapshot_bump_exclusive
reset_scrub_primitive|cld_xor_eax_rep_stosq_then_rep_stosb|compiler_barrier|no_call_no_safe_point_no_allocation
operation_acquire|acquire_state_ACTIVE_and_token_then_CAS_gate_p_to_p_plus_1_if_open_p_0_to_65534_then_revalidate_complete_identity
operation_acquire_limit|open_p_65535=RESOURCE_EXHAUSTED_only_to_explicit_status_bearing_trusted_helper_else_source_no_status_fatal_70_before_pin|open_p_65536_to_2pow63_minus1=CORRUPT_fatal_without_decrement
operation_release|full_word_CAS_open_p_to_open_p_minus_1|p_nonzero|closed_bit_forbidden
exclusive_promote|after_exact_identity_revalidation_CAS_gate_exact_1_to_ADMISSION_CLOSED_with_zero_pins
exclusive_contention|observed_open_p_1_to_65535_full_word_CAS_loop_release_exact_one_owned_pin_then_fatal_70_before_owner_state_or_payload_mutation|observed_closed_or_open_zero_or_open_above_65535=fatal_without_decrement
reset_publication|scrub_then_last_scrubbed_epoch_then_bump_zero_then_header_token_then_release_epoch_then_release_ACTIVE_then_release_gate_open_zero
gate_terminal|normal_close_scrub_row_then_release_gate_open_zero_before_release_FREE|RETAINED_and_RETIRED_keep_ADMISSION_CLOSED_with_zero_pins|new_OPENING_starts_open_zero|new_ACTIVE_publishes_only_with_open_zero
reuse_retirement|if_next_u64_lifecycle_generation_or_next_nonzero_u48_capability_epoch_would_wrap_publish_RETIRED_closed_zero_pins|neither_identity_component_reused
debug_close|scrub_used_then_MADV_DONTNEED_complete_payload_pages_then_mprotect_complete_mapping_PROT_NONE
debug_close_zero_capacity|skip_zero_length_madvise_then_mprotect_4096
close_pair_clear|after_raw_OK_CLOSED_release_clear_authority_then_domain_then_acquire_verify_both_zero
close_pair_retry|before_raw_OK_keep_complete_nonzero_pair|mixed_zero_fatal
close_suffix|NORMAL_clear_other_nonidentity_then_FREE_or_RETIRED|DEBUG_preserve_mapping_identity_then_RETAINED_pair_zero
retention|permanent_until_process_teardown|reserved_virtual_cap=4294967296|mapping_cap=4096
retention_counters|live_virtual=reserved_virtual_minus_retained_virtual|live_mappings=reserved_mappings_minus_retained_mappings
retention_invariant|retained_virtual_le_reserved_virtual_le_4294967296|retained_mappings_le_reserved_mappings_le_4096
retention_claim|every_access_to_any_retained_mapping_page_faults_after_successful_drop_until_no_user_code_remains
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=f376844168affb3eb1a3f1a0d7fc165e7282d47c18f771833991167baa474114
payload_sha256=aaa5757729f33dcdf1d33a88e735364d91da88e4239d9e0564fd629b393cf993
-->

Canonical layout SHA-256:
`aaa5757729f33dcdf1d33a88e735364d91da88e4239d9e0564fd629b393cf993`.

The in-band header is an integrity canary only. Identity is always the owner row
plus exact capability token and lifecycle generation. A retained row is resolved
without loading its protected header.

## 7. Ownership and lifecycle

### 7.1 Creation

Creation performs this exact order:

1. validate capacity, profile, compiler authority and caller Memory pair;
2. reserve a nonretired owner ordinal and publish `OPENING` with a fresh
   nonzero lifecycle generation and capability epoch;
3. open the exact ISLAND MemoryDomain and allocator authority using capacity as
   its complete logical budget;
4. reserve one backing provider transaction and, in debug mode, exact mapped
   bytes plus one governor mapping credit;
5. create one private anonymous mapping, including for zero capacity;
6. publish direct metadata and the complete 32-byte open result;
7. copy all result fields into the owner row, validate the header canary; and
8. release-publish `ACTIVE` before constructing the source capability.

Every recoverable failure occurs before step 8, zeroes the complete output,
rolls back in reverse order and returns no owner. There is no published partial
mapping or half-open domain.

### 7.2 Reset

The exact LF-terminated reset transaction is:

```text
schema=tetra.runtime.island-reset.transaction.v2
target=linux-x64
input=consume_exact_IslandCapabilityV2
output=fresh_IslandCapabilityV2
static_precondition=compiler_proves_zero_live_borrows_and_unique_affine_owner
step_01=decode_nonzero_token_and_acquire_snapshot_ACTIVE_exact_epoch_and_owner_ordinal
step_02=CAS_open_operation_gate_p_to_p_plus_1_then_acquire_revalidate_exact_epoch_generation_domain_authority_backing_logical_mapped_header_and_bump_le_capacity
step_03=reject_epoch_max_before_mutation_then_release_own_operation_pin
step_04=acq_rel_CAS_operation_gate_exact_1_to_ADMISSION_CLOSED_with_zero_pins
step_04_loss=observed_open_1_to_65535_release_exact_owned_pin_by_full_word_CAS_loop_then_fatal_70|observed_closed_or_open_zero_or_open_above_65535_fatal_without_decrement
step_05=acquire_revalidate_every_step_02_field_and_owner_state_ACTIVE
step_06=acq_rel_CAS_owner_state_ACTIVE_to_RESETTING
step_07=snapshot_old_epoch_and_used_bump
step_08=scrub_payload_base_through_payload_base_plus_used_with_cld_xor_eax_rep_stosq_then_rep_stosb_and_compiler_memory_barrier
step_09=store_last_scrubbed_epoch_equal_old_epoch
step_10=store_bump_bytes_zero
step_11=write_header_capability_token_equal_old_epoch_plus_one_with_unchanged_generation_header_and_flags
step_12=release_store_row_capability_epoch_equal_old_epoch_plus_one
step_13=release_store_owner_state_ACTIVE
step_14=release_store_operation_gate_zero_open
step_15=return_encoded_successor_token
ordering=release_ACTIVE_orders_all_payload_zero_stores_and_metadata_writes|no_mfence_on_x86_64
pre_exclusive_failure=apply_exact_step_04_loss_or_release_valid_open_owned_pin_for_epoch_exhaustion_then_stable_island_reset_invalid_exit_group_70|row_unchanged
post_exclusive_failure=stable_internal_fatal_exit_group_70|gate_remains_closed|never_return_owner
recoverable_status=none
callbacks=none
safe_points=none
allocation=none
syscalls=none
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=cdd95c22e76db6bb9a537f1dcd2d8252c5acf8eb53ff8ff500bdc612ea059c0b
payload_sha256=bfacf6c50db41fcecc633d4c420f7a74864600bec9a2e76e748f48914838606a
-->

Reset transaction SHA-256:
`bfacf6c50db41fcecc633d4c420f7a74864600bec9a2e76e748f48914838606a`.

The lifecycle generation is stable over reset. Row reuse changes both lifecycle
generation and capability epoch. Epoch would-wrap is fatal before mutation
because the affine reset result has no recoverable error carrier.

### 7.3 Normal drop

Drop validates the complete ACTIVE identity under one operation pin, promotes
the exact sole-pin gate value to closed admission, revalidates, requires zero
domain children and then enters `CLOSING`.
Normal close unmaps `mapped_bytes`, not `backing_bytes`. Only after successful
unmap may memrt debit the exact capacity bytes from the Island domain and their
checked sum with the active header from the process logical total, revoke
authority and publish the domain CLOSED. The header is trusted process-root
overhead, not a charge to an invented Runtime/Island child domain.
The caller then returns the row to FREE with a future lifecycle generation and
fresh nonzero capability epoch, or retires it if either the u64 generation or
u48 epoch would wrap. A reusable row clears its nonidentity payload,
release-clears allocator authority and then domain handle, acquire-verifies
both zero, release-stores gate open-zero and only then release-publishes FREE.
A retired
row keeps closed admission permanently. A later OPENING/ACTIVE incarnation is
published only with gate open-zero.

### 7.4 Debug drop and retention

After complete preflight and `CLOSING`, debug close:

1. scrubs exactly `[payload_base, payload_base + bump_bytes)`;
2. calls `madvise(base+4096, mapped_bytes-4096, MADV_DONTNEED)` when the
   data-page extent is nonzero;
3. calls `mprotect(base, mapped_bytes, PROT_NONE)` for the complete mapping;
4. performs the no-fail Island capacity debit, process capacity-plus-header
   debit, authority revocation, domain CLOSED and direct-metadata RETAINED
   publication; and
5. release-clears allocator authority then domain handle, acquire-verifies the
   complete pair is zero without reading the protected mapping, and publishes
   the owner row RETAINED with a nonzero retention sequence.

RETAINED preserves `ADMISSION_CLOSED` with zero pins. It never reopens the gate
and never transitions to FREE.

The first syscall failure preserves CLOSING, authority, metadata and all
governor credits for exact retry. User code never resumes from incomplete close.
After successful protection, no runtime path reads the mapping again. A second
drop resolves the RETAINED owner row and fails without header access.

Retained mappings are never reused. Their virtual and mapping credits return
only after final teardown successfully unmaps each exact entry.

## 8. Island-backing provider

### 8.1 Selection boundary

The selected module is `tetra.memrt.island-backing.v1` with exactly two symbols:

```text
__tetra_memrt_island_backing_open_v1
__tetra_memrt_island_backing_close_v1
```

Only compiler-generated object `tetra.runtime.island.v2` may import them.
Tetra source, arbitrary runtime objects, dynamic lookup and the Kernel companion
may not. `V2_FULL + ISLAND_BACKING_V1`, `V2_FULL + KERNEL_EXTENSION_V1` and
`V2_FULL + both` are independently valid. Island backing with `NONE` or the v1
prefix, partial/reordered providers and cross-provider substitution reject
before code selection.

### 8.2 Symbol contracts

Open contract SHA-256:
`e2e5bd70f090ad1b634f0093f0b8f5eee5c20e6a31d5009c94ead7e93c364649`.

```text
schema=tetra.memrt.island-backing-open.symbol-contract.v1
target=linux-x64
module=tetra.memrt.island-backing.v1
name=__tetra_memrt_island_backing_open_v1
param_slots=9
return_slots=1
parameters=domain,authority,owner_handle,owner_generation,capability_token,capacity_bytes,header_bytes,flags,out32
island_layout_sha256=aaa5757729f33dcdf1d33a88e735364d91da88e4239d9e0564fd629b393cf993
owner=exact_ISLAND_OPENING_row_generation_epoch_token_and_complete_ACTIVE_domain_pair
capacity=0_to_2147483631_and_exact_domain_budget
header=32_when_flags_zero_or_4096_when_flags_DEBUG_one
mapping=one_private_anonymous_dedicated_mapping_even_for_zero_capacity
backing_bytes=checked_capacity_plus_header
mapped_bytes=checked_round_up_backing_bytes_to_4096
domain_accounting=reserve_one_live_block_and_exact_capacity_bytes_before_mmap
header_accounting=process_root_trusted_internal_overhead_not_domain_child
process_accounting=reserve_checked_capacity_plus_header_bytes_before_mmap
debug_governor=reserve_mapped_bytes_and_one_mapping_before_mmap
publication=zero_out32_then_validate_reserve_mmap_write_header_publish_direct_metadata_write_complete_out32
success_suffix=caller_copies_complete_out32_then_release_publishes_owner_ACTIVE_without_failure
recoverable_failure=all_zero_out32_and_exact_reverse_credit_rollback_before_status
source_wrapper_failure=non_OK_status_after_complete_rollback_emits_island_resource_exhausted_or_island_os_error_then_exit_group_70|never_returns_Island
post_mmap_failure=none_recoverable|integrity_fault_exit_group_70
status=MemoryRuntimeV2_Pack_code_low32_detail_rule
thread=current_attached_memrt_worker
callback=none
heap_allocation=none
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=9054704fdac31925f7bfb8a1719ce76088c419d624488b0d0ac38fc2da32d504
payload_sha256=e2e5bd70f090ad1b634f0093f0b8f5eee5c20e6a31d5009c94ead7e93c364649
-->

The literal SHA-256 of the open-contract block is
`e2e5bd70f090ad1b634f0093f0b8f5eee5c20e6a31d5009c94ead7e93c364649`.

Close contract SHA-256:
`d6483d31e15660e237aa5199f48438e24807158962a35114f46a9982149a3056`.

```text
schema=tetra.memrt.island-backing-close.symbol-contract.v1
target=linux-x64
module=tetra.memrt.island-backing.v1
name=__tetra_memrt_island_backing_close_v1
param_slots=8
return_slots=1
parameters=domain,authority,owner_handle,owner_generation,capability_token,backing_base,allocation_token,flags
island_layout_sha256=aaa5757729f33dcdf1d33a88e735364d91da88e4239d9e0564fd629b393cf993
owner=exact_ISLAND_CLOSING_row_generation_epoch_token_and_complete_CLOSING_domain_pair
preflight=validate_row_header_direct_metadata_backing_logical_mapped_used_closed_gate_children_counters_and_governors_before_mutation
normal_step=munmap_complete_mapped_bytes
debug_step_1=scrub_exact_used_high_water_with_frozen_no_call_primitive
debug_step_2=MADV_DONTNEED_at_backing_plus_4096_length_mapped_minus_4096|skip_length_zero
debug_step_3=mprotect_backing_mapped_PROT_NONE
failure_order=stop_at_first_failed_syscall|keep_owner_and_domain_CLOSING_authority_counters_metadata_and_governor_for_same_call_retry
failure_visibility=trusted_cleanup_status_only|never_resume_user_code_or_return_consumed_owner
success_suffix=after_last_syscall_no_fallible_action|debit_Island_live_block_and_capacity_bytes|debit_process_capacity_plus_header_bytes|revoke_authority|publish_domain_CLOSED|return_OK
caller_pair_clear=after_raw_OK_release_clear_authority_then_domain_acquire_verify_pair_zero|before_OK_keep_complete_pair|mixed_zero_fatal
caller_suffix=NORMAL_clear_other_nonidentity_to_FREE_or_RETIRED|DEBUG_preserve_mapping_identity_to_RETAINED|without_mapping_read_or_failure
retained_mapping=entire_mapping_PROT_NONE|header_unreadable|final_teardown_only
status=MemoryRuntimeV2_Pack_code_low32_detail_rule
thread=current_attached_memrt_worker
callback=none
heap_allocation=none
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=730fabac42ddb64da49c0d27eaa159a8235645c3a93e1731350f6919b09034e8
payload_sha256=d6483d31e15660e237aa5199f48438e24807158962a35114f46a9982149a3056
-->

The literal SHA-256 of the close-contract block is
`d6483d31e15660e237aa5199f48438e24807158962a35114f46a9982149a3056`.

### 8.3 Physical call ABI

Open physical SHA-256:
`e7ec2eff0b026dd4d81875eac09aab6d8eaa255c4317735bff545f34bce1b273`.

```text
tetra.memrt.island-backing-open.physical-abi.v1
target=linux-x64-sysv
parameters=rdi:domain_u64,rsi:authority_u64,rdx:owner_handle_u64,rcx:owner_generation_u64,r8:capability_token_u64,r9:capacity_bytes_u64,rsp_plus_8_on_entry:header_bytes_u64,rsp_plus_16_on_entry:flags_u64,rsp_plus_24_on_entry:out32_ptr
results=rax:status_u64
status=MemoryRuntimeV2_Pack_rax_low32_detail_rule
caller_rsp_mod16_before_call=0
callee_rsp_mod16_on_entry=8
direction_flag=clear_on_entry_and_return
red_zone=forbidden_in_runtime
fs_base=unchanged
r15=unchanged_opaque_not_authority
caller_saved=rax,rcx,rdx,rsi,rdi,r8,r9,r10,r11
callee_saved=rbx,rbp,r12,r13,r14,r15
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=ef9eb12bc58c9920b3f34e42ad9bffd917e1c7f6ebc16c87db399e09981d33b5
payload_sha256=e7ec2eff0b026dd4d81875eac09aab6d8eaa255c4317735bff545f34bce1b273
-->

The literal SHA-256 of the open physical-ABI block is
`e7ec2eff0b026dd4d81875eac09aab6d8eaa255c4317735bff545f34bce1b273`.

Close physical SHA-256:
`7820822f8fc8a9478617b625b6b292ff94d96d47e839d449c1b51db089c7ee66`.

```text
tetra.memrt.island-backing-close.physical-abi.v1
target=linux-x64-sysv
parameters=rdi:domain_u64,rsi:authority_u64,rdx:owner_handle_u64,rcx:owner_generation_u64,r8:capability_token_u64,r9:backing_base_u64,rsp_plus_8_on_entry:allocation_token_u64,rsp_plus_16_on_entry:flags_u64
results=rax:status_u64
status=MemoryRuntimeV2_Pack_rax_low32_detail_rule
caller_rsp_mod16_before_call=0
callee_rsp_mod16_on_entry=8
direction_flag=clear_on_entry_and_return
red_zone=forbidden_in_runtime
fs_base=unchanged
r15=unchanged_opaque_not_authority
caller_saved=rax,rcx,rdx,rsi,rdi,r8,r9,r10,r11
callee_saved=rbx,rbp,r12,r13,r14,r15
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=520fdb69b020592506816eda9a843abf88e43072939c3f6be9eb69c6f735b982
payload_sha256=7820822f8fc8a9478617b625b6b292ff94d96d47e839d449c1b51db089c7ee66
-->

The literal SHA-256 of the close physical-ABI block is
`7820822f8fc8a9478617b625b6b292ff94d96d47e839d449c1b51db089c7ee66`.

### 8.4 Provider and consumer identities

The provider envelope SHA-256 is
`560b491822f05ba21e95e2b4b3d142c78ebb3f3002a9afce23a6c9522e325641`.

```text
schema=tetra.memrt.island-backing.provider-contract.v1
target=linux-x64
module=tetra.memrt.island-backing.v1
symbol_count=2
symbol_1_name=__tetra_memrt_island_backing_open_v1
symbol_1_contract_sha256=e2e5bd70f090ad1b634f0093f0b8f5eee5c20e6a31d5009c94ead7e93c364649
symbol_1_physical_sha256=e7ec2eff0b026dd4d81875eac09aab6d8eaa255c4317735bff545f34bce1b273
symbol_2_name=__tetra_memrt_island_backing_close_v1
symbol_2_contract_sha256=d6483d31e15660e237aa5199f48438e24807158962a35114f46a9982149a3056
symbol_2_physical_sha256=7820822f8fc8a9478617b625b6b292ff94d96d47e839d449c1b51db089c7ee66
island_layout_sha256=aaa5757729f33dcdf1d33a88e735364d91da88e4239d9e0564fd629b393cf993
import_authority=compiler_generated_tetra_runtime_island_v2_only
dynamic_lookup=forbidden
language_visibility=none
kernel_extension_membership=forbidden
memory_full_provider_membership=forbidden
dependency_rule=exact_same_link_unit_ObjectContractDigestTableV1_18_row_ISLAND_BACKING_closure
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=f2d155c984cda5753cc33c2c6cc80a112bc94d073943550cbe742e7d832b6660
payload_sha256=560b491822f05ba21e95e2b4b3d142c78ebb3f3002a9afce23a6c9522e325641
-->

The literal SHA-256 of the provider-contract block is
`560b491822f05ba21e95e2b4b3d142c78ebb3f3002a9afce23a6c9522e325641`.

The consumer contract SHA-256 is
`ffbabbefae316b7ffa5b3b785951f54cabad54ae6b139622f81a991a4bfd2afa`.

```text
schema=tetra.memrt.island-backing.consumer-contract.v1
target=linux-x64
consumer=tetra.runtime.island.v2
requirements=USES_MEMORY,OWNER_ISLAND,ISLAND_BACKING
required_row_count=18
required_exact_rows=SCALAR_SOURCE,SCALAR_PHYSICAL,SCALAR_TRAP_ABI,OBJECT_CONTRACT_REGISTRY_SCHEMA,MEMORY_SOURCE,MEMORY_PHYSICAL,MEMORY_CALL_ABI,MEMORY_FULL_PROVIDER,MEMORY_DOMAIN_BINDING,MEMORY_DOMAIN_OWNER,MEMORY_ALLOCATOR_AUTHORITY,MEMORY_PROCESS_ROOT,MEMORY_TYPED_OWNER_DIRECTORY,ISLAND_OWNER_LAYOUT,ISLAND_LAYOUT,ISLAND_BACKING_PROVIDER,ISLAND_BACKING_OPEN_PHYSICAL,ISLAND_BACKING_CLOSE_PHYSICAL
selection=V2_FULL_plus_ISLAND_BACKING_V1
import_rule=only_two_named_symbols_from_exact_provider_digest
forbidden=source_import,dynamic_lookup,partial_provider,reordered_provider,Kernel_extension_substitution,Memory_full_symbol_19_or_20
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=e102cacc3dca7801a51a246aa5f6914fc13e5e5829bb4cfc23c423758c29c372
payload_sha256=ffbabbefae316b7ffa5b3b785951f54cabad54ae6b139622f81a991a4bfd2afa
-->

The literal SHA-256 of the consumer-contract block is
`ffbabbefae316b7ffa5b3b785951f54cabad54ae6b139622f81a991a4bfd2afa`.

## 9. Resource limits and exact arithmetic

| Resource | Exact limit |
| --- | ---: |
| owner rows | 65,536 |
| logical capacity per Island | 2,147,483,631 |
| debug retained virtual bytes | 4,294,967,296 |
| debug live plus retained mappings | 4,096 |
| owner-row bytes | 8,388,608 |
| page size in this target contract | 4,096 |

Exact backing cases:

| Case | Logical backing | Page-rounded mapping |
| --- | ---: | ---: |
| normal zero | 32 | 4,096 |
| debug zero | 4,096 | 4,096 |
| normal maximum | 2,147,483,663 | 2,147,487,744 |
| debug maximum | 2,147,487,727 | 2,147,487,744 |

Two maximum mappings consume `4,294,975,488`, which exceeds the 4 GiB cap by
8,192 bytes. One maximum leaves `2,147,479,552` bytes. The mapping-count cap,
not the virtual-byte cap, rejects the 4,097th zero-capacity debug mapping.

Every governor addition reserves before `mmap`; failure leaves all counters and
ownership unchanged. Credits move from the live subset to the retained subset
on successful debug close and return only after successful final `munmap`.

## 10. Typed-owner and teardown integration

The Island owner arena has a nonzero nonwrapping `arena_generation`. The 96-byte
typed-owner directory entry stores it independently from the directory-entry
publication generation. The entry uses checked `u32 arena_bytes`; the Island
extent is exactly `65,536 * 128 = 8,388,608`.

The Memory domain header and process root bind the exact owner-arena generation,
layout digest, Island provider digest and debug-governor counters before any
owner row can resolve. Arena base reuse with a different generation rejects
before row arithmetic.

The teardown capacity preimage is:

```text
schema=tetra.memrt.teardown-plan-capacity.v5
target=linux-x64
header_bytes=64
entry_bytes=128
runtime_cache_admission_cap=8192
post_final_trim_cached_mapping_count=0
debug_retained_mapping_cap=4096
fixed_mapping_capacity=8
capacity_entries=4104
logical_capacity_bytes=525376
page_extent_bytes=528384
tail_zero_bytes=3008
max_live_entries=4104
max_serialized_bytes=525376
entry_count_rule=debug_retained_count_plus2_plus_popcount_present_optional_mask|range_2_to_4104|ALLOCATOR_AUTHORITY_ARENA_and_ROOT_MAPPING_mandatory
allocation_rule=hidden___tetra_memrt_teardown_plan_v5|dedicated_page_aligned_SHT_NOBITS|initial_RW_NX_exact_zero|sole_private_freeze_transaction_writer|whole_extent_R_NX_after_build|no_dynamic_allocation_or_writable_alias
unused_capacity_rule=every_unused_128_byte_entry_slot_exact_zero_and_in_full_capacity_digest
serialized_bytes_rule=header_bytes_plus_entry_count_times_128
digest_rule=sha256_exact_all_525376_logical_bytes_including_unused_zero_slots
stage_and_kind=0_RETAINED_ISLAND_kind1|1_ALLOCATOR_AUTHORITY_ARENA_kind2|2_REMOTE_ARENA_kind3|3_WORKER_ARENA_kind4|4_DOMAIN_ARENA_kind5|5_PAGE_MAP_ARENA_kind6|6_DIRECT_METADATA_ARENA_kind7|7_SPAN_BLOCK_ARENA_kind8|8_ROOT_MAPPING_kind9
stage_kind_rule=source_kind_equals_stage_plus1|every_kind_outside1_to9_forbidden|cached_span_or_direct_row_forbidden
retained_cardinality=exactly_one_stage0_row_per_RETAINED_owner|zero_to4096|no_duplicate_or_omission
fixed_cardinality=stage1_ALLOCATOR_AUTHORITY_ARENA_and_stage8_ROOT_MAPPING_exactly_one|stages2_to7_each_zero_or_one_iff_authenticated_root_pointer_shows_presence|every_present_fixed_row_ordinal0|mapped_zero-live-counter_arena_still_present|no_duplicate_omission_or_zero_base
optional_presence=freeze_time_root_pointer_only|generation_and_counters_validate_pointer_consistency_but_never_decide_membership|retry_uses_immutable_Plan_prefix_not_fresh_presence_scan
retained_order=retention_sequence_source_identity0_then_owner_ordinal
retained_identity=generation_equals_owner_row_mapping_generation|ordinal_equals_owner_ordinal|source_identity1_equals_capability_token
empty_stage_rule=absent_optional_stage_deterministically_marked_complete_without_cursor_or_unmap_increment
manifest_cursor=stage_local|unmap_count_global|nonterminal_bitmap_exact_completed_prefix|unmap_count_equals_prior_stage_count_plus_cursor|target_equals_Plan_at_unmap_count
terminal_manifest=stage8|stage_bitmap_bits0_to8_set|cursor0|cursor_kind_NONE|unmap_count_equals_entry_count|last_errno0
productive_batch_cap=17_at_most256_successes_each
metadata_lifetime=every_debug_mapping_unmapped_before_direct_metadata_and_owner_arena
retry=mark_each_mapping_UNMAPPED_and_reseal_cursor_immediately_after_success
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=e5377d9e5c2c435e87efb32e7784081d4b1b34b91ae0c7a31408e59c53c734ba
payload_sha256=e3bf306e15f73456cd4f0d94a1c13a40e554f513ce75f8158fb851b507afb246
-->

Teardown capacity SHA-256:
`e3bf306e15f73456cd4f0d94a1c13a40e554f513ce75f8158fb851b507afb246`.

The plan has exactly 4,104 entry slots and 525,376 logical bytes. Its live
serialized prefix is `64 + entry_count * 128`, but the authenticated digest
always covers the complete logical capacity and every unused slot is exact
zero. The dedicated page extent is 528,384 bytes; its 3,008-byte tail has no
symbol, relocation or legal access and remains exact zero.

External owner mappings are frozen separately and unmapped by the
profile-neutral lifecycle coordinator in exact rank order: Surface,
Actor/Task, Runtime, Island, Request. The compact five-entry external plan, the
full receipt set and the Memory-plan receipt occupy a dedicated 4,096-byte
evidence VMA that becomes read-only before `FROZEN`; none is a Memory-root
mirror and none may dereference the destroyed root. The Island receipt
authenticates the 8,392,704-byte dedicated owner mapping, its full read-only
content digest, the Island semantic contract digest and zero
OPENING/ACTIVE/CLOSING owners before root unmap.

## 11. Failure behavior and memory ordering

- stale/zero capability, wrong ordinal, epoch, generation, domain pair, header,
  direct metadata, token or extent rejects before pointer access or mutation;
- expected creation resource failure returns a typed status only to the trusted
  generated wrapper with complete output zero and exact credit rollback; the
  no-status source call then emits its stable diagnostic and exits 70;
- reset has no recoverable runtime status after the owner is consumed;
- close syscall failure leaves one CLOSING owner for deterministic trusted retry;
- integrity failure after publication begins exits 70 and never returns an
  owner, revives ACTIVE or aliases the failure to allocation exhaustion;
- state close uses `acq_rel` CAS; resolvers use acquire validation before and
  after row reads; ACTIVE release orders header and mapping publication;
- reset ACTIVE release orders every scrub store and successor metadata field;
- retained state release follows successful complete-map `mprotect` and all
  logical closure; and
- free-list publication follows successful mapping/domain closure and generation
  update, never the reverse.

No terminal producer waits for a pin, governor credit or syscall completion on
another user execution context. Bounded trusted retry belongs to shutdown/drop
cleanup and never resumes consumed source code.

## 12. Compatibility and migration

The source spelling and one-slot Island width remain stable, but the physical
meaning changes from raw base pointer to capability token. Every old Island
object, native lowering, layout digest, provider consumer, cache/LTO artifact
and report is stale and must be rebuilt. There is no pointer-token adapter.

The Memory full provider stays six plus twelve symbols. Island open/close are
not symbols 19 and 20. The Kernel extension stays two symbols. Object-contract
selection adds independent Island layout, provider and physical-call rows.

The debug claim is profile-specific. Normal mode guarantees safe token
resolution but makes no deterministic raw-pointer UAF claim after `munmap`.
Changing permanent retention to a rolling policy is a release-claim change,
not a performance tuning knob.

## 13. Negative tests and evidence gates

Required compiler tests reject capability comparison, serialization, integer or
pointer cast, duplicate ownership, scope escape, reset/drop with a live slice,
and unsafe target reuse without the exact physical contract.

Required runtime and model tests cover:

- reset secrets at used lengths 0, 1, 7, 8, 9, 15, 16, 17, page minus one,
  page, page plus one and maximum; every old used byte is zero before ACTIVE;
- old-token resolution before reset, during RESETTING and after successor
  ACTIVE; only the exact current token succeeds;
- reduced-width epoch and lifecycle exhaustion without wrap;
- operation-pin races independent from compiler borrow proof;
- zero, one, maximum and maximum-plus-one capacity arithmetic;
- 4,095, 4,096 and 4,097 mapping boundaries and one/two maximum mappings;
- read, write and execute faults for header and payload pages after debug drop;
- retry after every `madvise`, `mprotect` and `munmap` failure;
- second drop without loading a retained header;
- typed-owner base, generation, extent, stride, offset, class, kind and digest
  substitution before any row arithmetic;
- provider matrices for Island-only, Kernel-only and combined selection;
- source import, dynamic lookup, partial/reordered provider, provider
  substitution and Memory symbols 19/20 rejection;
- SysV disassembly of every register/stack argument and unchanged FS/r15;
- 4,104-entry PlanV5 full-capacity teardown plan, zero unused slots and page
  tail included in the required checks, dense kind/stage mismatch, duplicate or
  missing fixed row, stale cached row, wrong retained order, retry cursors and
  no metadata access after arena/root unmap; and
- final governor and domain/allocation counters exactly zero.

Evidence is valid only when layout, reset, provider, physical ABI, consumer,
typed-directory, Memory provider, object-contract, telemetry/report and teardown
digests are generated from one clean exact source state. A producer, schema,
ABI, provider, owner layout, runtime, toolchain, profile or limit change
invalidates every dependent artifact and release aggregate.

## 14. Rejected alternatives

- raw base pointer as source identity;
- pointer plus generation without a stable owner resolver;
- generation inferred only from the readable backing header;
- runtime `live_borrows` without a borrow-end ABI;
- reset without scrub or full-capacity scrub for every used-one-byte Island;
- `MADV_DONTNEED` as the sole reset erasure mechanism;
- adding Island symbols to the Memory full provider or Kernel companion;
- source-visible imports, dynamic lookup or a callback/function-pointer table;
- rolling debug quarantine as the v1 release profile;
- a retained readable header or protection of payload pages only;
- deriving mapped length repeatedly from logical length;
- post-root scans of the 65,536-row owner arena; and
- treating historical reports, draft memos or copied digest literals as current
  implementation evidence.

## 15. Change control and residual nonclaims

Any byte change to capability encoding, owner/header/open-result layout, reset
order, provider symbols, call ABI, selection matrix, retention claim, governor
limits, typed-owner identity, teardown capacity or stage order requires a
successor decision, clean rebuild and transitive evidence invalidation.

Review evidence for the final bytes must name independent agent IDs, findings
and dispositions. It is an internal swarm review, not a human signature.

Residual implementation risks are the no-call scrub code generation, complete-
map fault evidence, failure-injected close retry and exact linker capability
closure. Each has a closed test gate above. None is an open architecture choice
or a question for the implementation agent.

This document does not claim that the successor runtime is implemented at the
baseline commit. Implementation belongs to the roadmap tasks that consume
`TD-004-I`.
