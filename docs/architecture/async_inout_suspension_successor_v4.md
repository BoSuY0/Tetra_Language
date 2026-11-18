# Async inout suspension successor v4

## Status and selection boundary

This contract is the mandatory predecessor for package P10 in
`2026-10-15-d4-async-source-admission-packages.md`. It defines one transactional
`inout` suspension for explicit Memory Runtime v2 on linux-x64. It selects no
compiler path, runtime object, provider, corpus root, or default route.

`ASYNCV3P1110`, `ASYNCV2001`, `ASYNCV2002`, and `ASYNCV1001` remain active until
the complete native authority, implementation, final-image permit, and evidence exist.
Documentation, a matching layout, or a writeback digest is not admission authority.

## Frozen authority chain

This document succeeds `async_native_admission_lifetime_successor_v3.md`.
Its exact clauses **Exact admitted continuation**, **Frame ownership transaction**,
**Claim and terminal paths**, **Borrow lifetime proof**,
**Compiler and runtime integration**, and **Required evidence** remain unchanged.
This document replaces only that successor's `inout` refusal for a proved P10 shape.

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

This contract additionally requires `async_pointer_borrow_successor_v4.md`,
clauses **Admitted pointer proof**, **Exact layouts**, and
**Prepare, resume, and terminal protocol**, for each pointer leaf involved in
the call. It does not weaken that document's bounds, provenance, generation,
parent-release, `cap.mem`, or resume-pair rules.

## Inout proof boundary

The first P10 shape is one direct, nonaliased `inout Int` parameter. The caller
retains the parent slot and its frame. The child receives a private shadow value,
not an independently usable parent address. Owner-bearing, aggregate, optional,
generic, enum, collection, and nested `inout` values remain refused by this version.

The compiler certificate binds all of these facts:

1. the checked caller, callee, source body, call, awaits, and continuation layout;
2. the direct parent slot, exact type layout, frame identity, and slot generation;
3. the complete read/write set and proof that no live alias overlaps the slot;
4. one lease, one child frame, and one nonwrapping lease generation;
5. the initial shadow copy and all later shadow reads and writes;
6. one success writeback site and one failure/cancellation abort plan;
7. the parent unwind edge that waits for lease close before cleanup; and
8. every pointer lease and typed success or error carrier used by the call.

The caller cannot read, write, borrow, reborrow, consume, move, release, return,
or end the scope of the slot while the lease is active. Two `inout` ranges,
an `inout` range and pointer write range, or an unknown alias must be proved disjoint.
Equal base identities without exact nonoverlapping ranges are not a disjointness proof.

## Exact layouts

`AsyncInoutParentLeaseV4` is a private runtime record of 224 bytes, aligned to 8:

| Offset | Field |
| ---: | --- |
| 0 | `state:u32` |
| 4 | `flags:u32` |
| 8 | `lease_handle:u64` |
| 16 | `lease_generation:u64` |
| 24 | `parent_frame_handle:u64` |
| 32 | `parent_frame_generation:u64` |
| 40 | `child_frame_handle:u64` |
| 48 | `child_frame_generation:u64` |
| 56 | `parent_slot_address:u64` |
| 64 | `parent_slot_bytes:u64` |
| 72 | `parent_slot_generation:u64` |
| 80 | `commit_sequence:u64` |
| 88 | `reserved_zero:u64` |
| 96 | `source_slot_digest:u8[32]` |
| 128 | `value_layout_digest:u8[32]` |
| 160 | `owner_token_layout_digest:u8[32]` |
| 192 | `task_identity_digest:u8[32]` |

Flags are `SCALAR=1`, `HAS_OWNER_TOKENS=2`, and `HAS_POINTER_LEAVES=4`.
This version requires exactly `SCALAR`; all other bits and combinations refuse.
States are `EMPTY=0`, `PREPARED=1`, `ACTIVE=2`, `COMMITTING=3`,
`COMMITTED=4`, `ABORTING=5`, `ABORTED=6`, `CLOSING=7`, and `CLOSED=8`.

`AsyncInoutFrameSlotV4` has a 128-byte fixed header, aligned to 8:

| Offset | Field |
| ---: | --- |
| 0 | `lease_handle:u64` |
| 8 | `lease_generation:u64` |
| 16 | `value_bytes:u32` |
| 20 | `owner_token_count:u16` |
| 22 | `value_alignment:u8` |
| 23 | `flags:u8` |
| 24 | `payload_offset:u32`, exactly 128 |
| 28 | `token_offset:u32` |
| 32 | `source_slot_digest:u8[32]` |
| 64 | `value_layout_digest:u8[32]` |
| 96 | `cleanup_plan_digest:u8[32]` |

The value bytes start at 128. Zero padding extends to the next 8-byte boundary.
The owner-token tail then contains `owner_token_count` little-endian u64 lanes.
Thus `token_offset = align8(128 + value_bytes)` and total bytes are
`token_offset + 8 * owner_token_count`. This version requires zero owner tokens.
For set 18, `value_bytes=8`, `value_alignment=8`, `token_offset=136`, and total
bytes are 136. The signed `Int` is in the low 32 bits and the high 32 bits are zero.

Frame-slot flags are `INITIALIZED=1`, `DIRTY=2`, and `HAS_OWNER_TOKENS=4`.
The initial scalar copy publishes `INITIALIZED`; a child assignment also publishes
`DIRTY`. The child frame stores no parent slot address, `cap.mem`, Memory pair,
raw allocator, or reusable pointer authority. The private runtime lease alone
contains the parent address, and the retained parent frame keeps it mapped.

## Exclusive transaction and exactly-once writeback

Prepare validates both frames, the Task, slot range, layout, source digest,
initial value, all aliases, every pointer lease, and a zero shadow destination.
It changes no parent state. Commit copies the current scalar to the shadow,
publishes `ACTIVE`, removes caller access, and only then publishes suspension.

The child reads and writes only its shadow. A write never reaches the parent slot
before terminal arbitration. The v3 claimant chooses exactly one state path:

```text
EMPTY -> PREPARED -> ACTIVE -> COMMITTING -> COMMITTED -> CLOSING -> CLOSED
                         \-> ABORTING  -> ABORTED   -> CLOSING -> CLOSED
```

Every arrow is one compare-and-exchange with acquire-release success and acquire
failure. The winning terminal claim assigns one nonzero, nonwrapping
`commit_sequence`. Every later transition must carry that exact sequence.

On success, the claimant first validates the parent frame, slot generation,
layout, shadow flags, pointer leases, result carrier, and destination range.
For the admitted scalar, it performs one aligned store of the exact value and
then publishes `COMMITTED`. It clears the shadow before `CLOSED`. A cancellation
or failure that loses to `COMMITTING` cannot undo, repeat, or relabel the success.

On failure or cancellation before `COMMITTING`, the claimant publishes `ABORTING`,
cleans the shadow and every unselected success payload, and resolves the admitted
typed error or cancellation carrier under its own contract. It then publishes
`ABORTED`. The parent slot remains byte-for-byte unchanged. No failure path commits
a partial value. A success claim that loses to `ABORTING` publishes no success result.

Parent unwind requests cancellation and waits until the child has excluded readers,
committed or aborted, and closed the lease. Only then can the parent release its frame
or any allocation protected by the pointer successor. A stale parent generation,
early parent release, changed slot address, or fault after the first write is an
ownership-fatal contradiction with retained evidence. It cannot retry writeback.

Double commit, double abort, commit after abort, abort after commit, post-close access,
and lease-generation reuse refuse or terminate before unsafe continuation.
Generation or commit-sequence exhaustion retires the slot before reuse.

## Typed carriers

`async_task_typed_carriers_successor_v4.md` is `PROPOSED_UNSELECTED`. Its exact
sections 2 **Canonical source slots and carrier sidecars**, 3 **Typed candidate and
publication**, 4 **Scalar, optional, Box, generic, and typed-error carriers**,
8 **Common terminal ordering**, 9 **Corpus mapping and required evidence**, and
10 **Exact projection** remain unchanged.

P10 uses its canonical 8-byte `Int` slot, ABI-v4 candidate header, `source_failed`
carrier, and terminal order. It adds no typed sidecar and does not reinterpret the
candidate header. That document grants no mutable alias, parent-slot lifetime,
exclusive access, or writeback authority. This contract owns those four properties.

The exact carrier digest is an input to prepare and terminal validation. A typed
failure transfers its error by that successor and takes the abort path here.
An optional, aggregate, generic, enum, String-view, affine, or owner-bearing `inout`
does not become valid because an outcome carrier exists. Such a value needs a later
inout successor with an exact shadow, owner-token, cleanup, and rollback plan.

If an admitted `inout` value later contains pointer leaves, each live leaf must also
carry the exact pointer-successor lease. Neither the typed carrier nor this lease can
copy, merge, hide, or extend that pointer authority.

## Corpus root and required native evidence

Set 18 is
`compiler_async_memory_pack/lib/async_memory.tetra`. Its `relay_sum` takes two
raw pointers, one `cap.mem`, and `out: inout Int`; it awaits `read_offset` twice,
writes `out = left + right`, and returns `out`. The current
`compiler_async_memory_pack/app/main.tetra` calls only `fallback()` and does not
execute this async path. Sets 19-22 contain no `inout` parameter and remain the
pointer successor's roots.

Acceptance needs a companion compiled Tetra fixture on the real provider.
It must allocate distinct left and right parents, store 19 and 23, initialize an
`inout Int` sentinel, enter `relay_sum`, suspend twice, and verify result and slot are 42.
Run at least 1,000 and 2,000 cycles with success, failure before and after each await,
cancellation before write, cancellation after shadow write, success/cancel commit race,
parent unwind, and unobserved outcome variants.

Trace allocation, pointer lease, inout lease, frame, shadow, candidate, carrier,
claim, commit/abort, close, and release events. Every allocation birth must have
one release; every call must have exactly one commit or abort; nothing can remain
live at exit. Use exact-smaps fresh-process measurements, the 1,600,000 KiB cap,
and a maximum 512 KiB increase from 1,000 to 2,000 cycles. Preserve every
candidate-default build result, exit, stdout, and stderr.

Negative tests must mutate each layout field, digest, flag, and state edge.
They must also cover overlapping aliases, sibling slot substitution, stale parent,
child, Task, slot, pointer, and lease generations, parent access while active,
early parent release, wrong typed carrier, uninitialized or dirty-flag mismatch,
duplicate terminal claim, failure with writeback, success without writeback,
stored parent address in the child frame, and stored `cap.mem` or Memory pair.
Unit models are supporting evidence only; native tests must reach the real provider
and the consumed final-image route.

## Exact projection

The exact UTF-8/LF bytes inside this block, including one final LF, are the projection:

```text
schema=tetra.async-inout-suspension-successor.v4
status=CONTRACT_ONLY
target=linux-x64-memory-runtime-v2
predecessor=async_native_admission_lifetime_successor_v3
pointer_predecessor=async_pointer_borrow_successor_v4
typed_carrier_peer=async_task_typed_carriers_successor_v4
source=direct_nonaliased_inout_Int_parent_slot
exclusion=CALLER_ACCESS_FORBIDDEN_WHILE_LEASE_ACTIVE
parent_lease=AsyncInoutParentLeaseV4_size224_align8
frame_slot=AsyncInoutFrameSlotV4_header128_align8
shadow_Int=8_bytes_low_i32_high32_zero_total136
owner_token_count=0
success=ONE_VALIDATED_WRITEBACK_THEN_COMMITTED
failure=UNCHANGED_PARENT_SLOT_THEN_ABORTED
cancellation=ONE_CLAIM_COMMIT_OR_ABORT_NEVER_BOTH
parent_release=ONLY_AFTER_LEASE_CLOSED
pointer_leaves=REQUIRE_EXACT_POINTER_SUCCESSOR_LEASE
typed_outcome=REPRESENTATION_ONLY_NO_INOUT_AUTHORITY
corpus_unlock=18
corpus_unchanged=19,20,21,22
native_evidence=REAL_PROVIDER_1000_2000_BALANCED_FLAT_RSS
selection=NONE
```
