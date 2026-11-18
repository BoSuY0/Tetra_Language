# Async pointer-borrow suspension successor v4

## Status and selection boundary

This contract is the mandatory predecessor for package P9 in
`2026-10-15-d4-async-source-admission-packages.md`. It defines one narrow
raw-pointer suspension lease for explicit Memory Runtime v2 on linux-x64.
It selects no compiler path, runtime object, provider, corpus root, or default route.

`ASYNCV3P1109`, `ASYNCV2001`, `ASYNCV2002`, and `ASYNCV1001` remain active until
the complete native authority, implementation, final-image permit, and evidence exist.
Documentation, a matching layout, or a lease digest is not admission authority.

## Frozen authority chain

This document succeeds `async_native_admission_lifetime_successor_v3.md`.
Its exact clauses **Exact admitted continuation**, **Frame ownership transaction**,
**Claim and terminal paths**, **Borrow lifetime proof**,
**Compiler and runtime integration**, and **Required evidence** remain unchanged.
This document replaces only that successor's pointer/inout refusal for a proved P9 shape.

The following predecessor clauses also remain frozen:

- `async_owned_suspension_successor_v2.md`: **Ownership at suspension**,
  **Completion, failure and cancellation**, **Borrow proof**, and
  **Required native acceptance**.
- `memory_language_api_v1.md`: section 4 **Safe ownership and destruction**;
  section 5 **Frozen raw source API**; section 7 **Hidden Memory CallABI v3**;
  section 8 **Provider terminology and authority lifecycle**.
- `actor_task_entry_abi_v1.md`: sections 6.2-6.6, 7, 8, 10, 11, and 12.
  These are the physical signatures, fixed call shape, spans, validation,
  ordering, Task semantics, and digest graph clauses.
- `actor_task_program_registry_v1.md`: sections 3, 8-15, 18, and 19.
  These are source eligibility, code identity, digests, linker construction,
  cross-validation, lifecycle, negative tests, and evidence.
- `actor_task_program_dispatch_v1.md`: **Closed CallABI derivation**,
  **Exact execution-context authentication**, **Sealed P68 runtime locator**,
  **Full byte-bound leaf directory**, **Ownership and lifecycle**, and
  **Evidence gates**.
- `actor_task_program_dispatch_v2.md`: **CallABI v3**, **Builtin permit v2**,
  **Runtime locator v2**, **Provider directory v2**, **Leaf directory v2**,
  **Provider-bound dispatch plan v3**, and **Remaining acceptance**.
- `actor_language_api_v1.md`: sections 4, 6, 8, and 10.
  The frozen source API, affine rules, physical ABI, and Task-result transfer stay intact.
- `actor_runtime_v1.md`: sections 6, 7, 15, 16, and 17.
  ActorSlot lifecycle, scheduler context, shutdown, negative evidence, and
  invalidation stay intact.
- `actor_runtime_integrated_v1.md`: sections 6-10, 16, and 17.
  Terminal inventory, six terminal groups, handle receipt, selected ABI,
  lifecycle ordering, negative tests, and evidence gates stay intact.
- `execution_kernel_v1.md`: sections 5-7, 8.5-8.8A, 9-11, 15, and 16.
  One scheduler, tickets, WorkerLocal, handoff, failure, thread lifecycle,
  negative examples, and evidence gates stay intact.
- `task_owned_result_successor_v2.md`: **Entry and ownership proofs**,
  **Publication and teardown**, **Native owner-route proof boundary**, and
  **Required acceptance before source admission**.
- `task_owned_result_native_source_successor_v3.md`: **Source and result identities**,
  **Protected leaf convention**, **Immutable native candidate**,
  **Handoff, finalization, join and teardown**, and **Admission and acceptance**.
- `runtime_object_trust_manifest_v1.md`: sections 7-11, 15, 16, 20-22, and 29;
  `runtime_object_trust_native_origin_successor_v2.md`: **Source ownership and root**,
  **Finite native-origin sites**, **Genuine main attach and entry phases**,
  **Two-stage private transformation**, **Witness and live authority boundary**,
  and **Refusal and required evidence**.
- `memory_runtime_default_selection_successor_v1.md`: **Policy**,
  **Output and reporting**, and **Observable compatibility and acceptance**.

The pointer proof also consumes `memory_callabi_raw_bounds_successor_v1.md`,
clauses **Successor rule** and **Canonical successor preimage**. Its exact
`allocation_base:u64, usable_bytes:u64` pair, leaf identity, order, and V103
CallABI digest are required. This contract does not restamp or reinterpret them.

## Admitted pointer proof

An admitted leaf starts at `core.borrow_raw` on one live `raw.Allocation`, or at a
checked `core.ptr_add` derivation from that leaf. The originating synchronous or
separately authorized owner frame keeps the complete 40-byte allocation owner.
No async frame stores that owner. The child receives no owner and no release right.
External, foreign, symbol, integer-derived, unknown, or interior-adopted pointers refuse.

The compiler certificate binds all of these facts:

1. the checked function, source body, await node, continuation, and frame layout;
2. the source parameter index and flattened value slot from the raw-bounds CallABI;
3. the parent allocation owner, pointer, allocation base, usable bytes, and token;
4. a checked nonnegative offset and exclusive limit with no arithmetic overflow;
5. every read, write, derivation, wrapper, result, and terminal use of the leaf;
6. the parent and child frame generations and the full Task identity;
7. the release plan that keeps the parent owner live until lease close; and
8. the exact outer typed-carrier digest when a wrapper or typed error is present.

For every access, checked arithmetic must prove
`0 <= offset <= access_start` and `access_start + width <= limit <= usable_bytes`.
The runtime repeats the pointer/base/offset equality and the actual access-width check.
An overflow, zero width, one-past-end access, sibling bounds, or changed wrapper path refuses.

The allocation token supplies the provider allocation epoch and generation.
The lease has a separate nonzero, nonwrapping generation. A retired allocation,
lease slot, parent frame, child frame, or Task generation can never be reused as current.
This lease is the only replacement for capture: async frames store the proved leaf
and lease key, while the raw owner and reusable authorities stay outside the frame.

## Exact layouts

`AsyncPointerFrameLeafV4` is 96 bytes, aligned to 8:

| Offset | Field |
| ---: | --- |
| 0 | `lease_handle:u64` |
| 8 | `lease_generation:u64` |
| 16 | `pointer_value:u64` |
| 24 | `allocation_base:u64` |
| 32 | `usable_bytes:u64` |
| 40 | `allocation_token:u64` |
| 48 | `offset_bytes:u64` |
| 56 | `limit_offset_exclusive:u64` |
| 64 | `source_leaf_digest:u8[32]` |

The leaf contains no Memory domain, allocator authority, `cap.mem`, raw allocator,
or raw allocation owner. Zero, mixed-generation, malformed, or padded variants refuse.
Its pointer, bounds, and token tuple is validation evidence only. It cannot construct,
free, drop, move, or adopt a `raw.Allocation`, even after the Task pair is reacquired.

`AsyncPointerParentLeaseV4` is a private runtime record of 192 bytes, aligned to 8:

| Offset | Field |
| ---: | --- |
| 0 | `state:u32` |
| 4 | `access_flags:u32` |
| 8 | `lease_handle:u64` |
| 16 | `lease_generation:u64` |
| 24 | `parent_frame_handle:u64` |
| 32 | `parent_frame_generation:u64` |
| 40 | `child_frame_handle:u64` |
| 48 | `child_frame_generation:u64` |
| 56 | `allocation_base:u64` |
| 64 | `usable_bytes:u64` |
| 72 | `allocation_token:u64` |
| 80 | `claim_sequence:u64` |
| 88 | `reserved_zero:u64` |
| 96 | `source_leaf_digest:u8[32]` |
| 128 | `task_identity_digest:u8[32]` |
| 160 | `continuation_layout_digest:u8[32]` |

Access flags are `READ=1`, `WRITE=2`, and `RESULT_TRANSFER=4`; other bits refuse.
The state values are `EMPTY=0`, `PREPARED=1`, `ACTIVE=2`, `TRANSFERRED=3`,
`CLOSING=4`, and `CLOSED=5`. Each transition is one compare-and-exchange with
acquire-release success and acquire failure:

```text
EMPTY -> PREPARED -> ACTIVE -> CLOSING -> CLOSED
                         \-> TRANSFERRED -> CLOSING -> CLOSED
```

## Prepare, resume, and terminal protocol

Prepare validates the complete parent owner, raw-bounds pair, allocation token,
Task, frames, source digest, layout, access set, and available lease slot.
It changes no source state. Commit installs the frame leaf, publishes `ACTIVE`,
and only then publishes suspension. The owner remains in its retained origin frame.

While the lease is active, the parent cannot consume, free, drop, overwrite, move,
return, or end the scope of that allocation. A second mutable lease, an unknown alias,
or an overlapping write lease refuses. Immutable sibling reads require a separately
proved disjoint range; absence of that proof refuses.

No reusable `cap.mem` value or Memory pair is stored in either layout. After every
entry, the source `cap.mem` proves only the checked unsafe use set; it is not pointer
provenance, owner identity, or lifetime authority. Suspension prepare omits that value.
After every resume claim, the runtime authenticates the exact Task, current record,
WorkerLocal, ticket, and P61 row. It then reacquires and validates that Task's current
domain/authority pair before user code. Lowering materializes a fresh resume-local
`cap.mem` authorization only for the checked unsafe operations in that segment.
It cannot be spilled into the frame, returned, wrapped, or used after another suspension.

A successful pointer result forwards the same live lease leaf with the exact typed
carrier. It creates no allocation or lease birth and does not move the origin owner.
The adopting continuation becomes the sole reader before `TRANSFERRED` is published.
An unobserved result is closed by its producer. The pointer cannot outlive its owner.

Failure publishes no pointer result. Cancellation, failure, and parent unwind first
win the v3 claim, exclude all continuation readers, clean any outer carrier, and move
the lease through `CLOSING` to `CLOSED`. Only then can the parent release the allocation.
A success/cancel race has one claimant; the loser cannot close or transfer again.

A stale token, generation, Task, frame, bounds tuple, source digest, claim sequence,
or resume pair refuses before resumed user code. Static escape is a compiler refusal.
A mutated native leaf, early parent release, post-close access, or double close is a
fatal ownership contradiction with evidence retained; it cannot retry with ambient authority.

## Typed carriers

`async_task_typed_carriers_successor_v4.md` is `PROPOSED_UNSELECTED`. Its exact
sections 2 **Canonical source slots and carrier sidecars**, 3 **Typed candidate and
publication**, 4 **Scalar, optional, Box, generic, and typed-error carriers**,
8 **Common terminal ordering**, 9 **Corpus mapping and required evidence**, and
10 **Exact projection** remain unchanged for sets 6-17.

P9 consumes its 8-byte source slots, tag rules, ABI-v4 candidate header, typed-error
outcome, and terminal order. A raw pointer is not a `ViewProofV4` and cannot use that
document's 64-byte immutable view-lease row. Let `P` be the number of possible raw
pointer leaves. For sets 19-22, one 96-byte `AsyncPointerFrameLeafV4` sidecar follows
all owned, view, and affine sidecar groups for each possible pointer leaf:

```text
pointer_carrier_bytes = 8*S + 8*O + 24*V + 24*A + 96*P
pointer_carrier_align = 8
```

Inactive optional or enum paths have an all-zero pointer sidecar. Direct and generic
`ptr` carriers are 104 bytes. `ptr?` and one-case `PtrRoute` carriers are 112 bytes.
An active sidecar's `pointer_value` must equal its exact source-span pointer slot.
The carrier-layout digest binds every pointer sidecar and guard. The v4 candidate
header is unchanged. Its typed `lease_row_count` excludes P9 records because those
192-byte records remain private runtime state referenced by the pointer sidecar.

This contract owns every live pointer leaf inside a typed wrapper. A wrapper cannot
hide, copy, merge, or extend a lease. Both layout digests must match before transfer.
A typed failure contains no success pointer leaf and follows the failure-close protocol.

## Corpus roots and required native evidence

The following observations were checked against the current root sources:

- Set 19: `compiler_async_throw_memory_ptr_pack/lib/async_throw_memory.tetra`.
  `derive` returns a pointer or `MemoryAsyncErr`; `load_local` uses `try await`.
- Set 20: `compiler_async_optional_memory_ptr_pack/lib/async_optional_memory.tetra`.
  `maybe_base` and its throwing peer return `ptr?`; the load unwraps after await.
- Set 21: `compiler_async_generic_memory_ptr_pack/lib/async_generic_memory.tetra`.
  `id<T>` and `id_throw<T>` carry the exact pointer through generic instantiation.
- Set 22: `compiler_async_enum_memory_ptr_pack/lib/async_enum_memory.tetra`.
  `PtrRoute.raw(ptr)` and its throwing peer carry one discriminated pointer leaf.
- Set 18: `compiler_async_memory_pack/lib/async_memory.tetra` needs the same pointer
  lease twice, but remains closed until the inout successor also proves `relay_sum`.

Each corresponding `app/main.tetra` calls only `fallback()`. It does not execute an
async path. Acceptance therefore needs companion compiled Tetra fixtures that allocate
the raw parent, enter the real native provider, suspend, resume, and use the pointer.

For sets 19-22, run success, typed failure, cancellation, unobserved result, and
resume/cancel race fixtures for at least 1,000 and 2,000 cycles. Trace parent allocation,
lease, frame, candidate, carrier, and Task births, moves, claims, closes, and releases.
Every allocation birth must have one release, and nothing can remain live at exit.
Use exact-smaps fresh-process measurements, the 1,600,000 KiB cap, and a maximum
512 KiB increase from 1,000 to 2,000 cycles. Preserve all candidate-default observables.

Negative tests must mutate each layout field and state edge. They must also cover wrong
or missing bounds, offset/width overflow, sibling provenance, stale allocation and lease
generations, wrong parent/child/Task identities, escaped pointer, active parent release,
stored `cap.mem`, stored Memory pair, result without a lease, failure with a success leaf,
double transfer, double close, and stale resume authority. Unit models are supporting
evidence only; native tests must reach the real provider and final-image route.

## Exact projection

The exact UTF-8/LF bytes inside this block, including one final LF, are the projection:

```text
schema=tetra.async-pointer-borrow-successor.v4
status=CONTRACT_ONLY
target=linux-x64-memory-runtime-v2
predecessor=async_native_admission_lifetime_successor_v3
typed_carrier_peer=async_task_typed_carriers_successor_v4
source=verified_raw_Allocation_borrow_or_checked_derivation
bounds=allocation_base_plus_usable_bytes_plus_checked_offset_and_width
provenance=source_parameter_plus_flattened_slot_plus_allocation_token
generation=allocation_token_plus_nonwrapping_parent_lease_generation
frame_leaf=AsyncPointerFrameLeafV4_size96_align8
parent_lease=AsyncPointerParentLeaseV4_size192_align8
typed_pointer_carrier=8*S+8*O+24*V+24*A+96*P
typed_view_lease_substitution=FORBIDDEN
parent_owner=retained_until_terminal_lease_close
cap_mem_frame_storage=FORBIDDEN
memory_pair_frame_storage=FORBIDDEN
resume_pair=REACQUIRE_EXACT_TASK_PAIR_BEFORE_USER_CODE
success=TRANSFER_SAME_LEASE_WITH_LIVE_POINTER_LEAF
failure=NO_SUCCESS_POINTER_AND_CLOSE_AFTER_READER_EXCLUSION
cancellation=ONE_CLAIM_AND_CLOSE_BEFORE_PARENT_RELEASE
stale=REFUSE_BEFORE_USER_CODE
escape=COMPILE_REFUSAL
native_mutation_or_early_release=FATAL_WITH_EVIDENCE
corpus_unlock=19,20,21,22
corpus_prerequisite_only=18
native_evidence=REAL_PROVIDER_1000_2000_BALANCED_FLAT_RSS
selection=NONE
```
