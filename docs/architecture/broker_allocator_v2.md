# Broker allocator v2

Status: `DECIDED`.

Implementation state: `PLANNED_NOT_IMPLEMENTED`.

Decision ID: `ADR-BROKER-ALLOCATOR-V2`.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

This document supersedes only the arena allocator v1 subsection of the
Linux-x64 control-flow security profile. Stack, seccomp, SHSTK and image rules
remain governed by their own versioned contracts.

## 1. Problem

The v1 primitives require an arena handle for `free`, `realloc` and
`usable_size`. Standard Rust `GlobalAlloc`, C allocation APIs and AWS-LC hooks
receive only a pointer. The v1 physical-worker owner also conflicts with a TLS
session whose logical state moves reactor to worker and back. An implementation
would otherwise have to invent a pointer-to-handle bridge and ownership model.

## 2. Alternatives and decision

The council compared a fixed pointer map, an in-band header, a capability-only
public ABI and a logical-domain lease with direct descriptor lookup.

| Design | Weighted score / 1000 | Disposition |
| --- | ---: | --- |
| Fixed pointer-to-handle table | 689 | Rejected |
| Authenticated in-band header | 658 | Rejected |
| Capability-only ABI | 730 | Rejected for Rust/C compatibility |
| Domain lease plus page descriptor | **930** | Selected |

The selected design preserves explicit capabilities for native transfer while
providing a pointer-native compatibility membrane. It uses the existing
page-indexed descriptor geometry, no hash table, no in-band user header and no
allocation during lookup.

## 3. Parent layout

The network/TLS arena remains exactly 268,435,456 bytes, or 65,536 pages.

| Offset | Bytes | Purpose |
| ---: | ---: | --- |
| 0 | 4,096 | allocator header |
| 4,096 | 151,552 | 2,306 domain rows plus zero tail |
| 155,648 | 4,128,768 | 64,489 page descriptors |
| 4,284,416 | 4,096 | `PROT_NONE` zero-size sentinel |
| 4,288,512 | 264,146,944 | 64,489 payload pages |

The partition sums exactly to 268,435,456. Metadata is fully mapped and
prefaulted before the first allocator call. No post-READY mapping growth is
allowed.

The deterministic initial buddy roots are:

```text
order11 pages2048 count31 bases=2048*n,n=0..30
order9  pages512  count1  base=63488
order8  pages256  count1  base=64000
order7  pages128  count1  base=64256
order6  pages64   count1  base=64384
order5  pages32   count1  base=64448
order3  pages8    count1  base=64480
order0  pages1    count1  base=64488
```

They cover page indices 0 through 64,488 exactly once.

`ArenaHeaderV2` is exactly 4,096 bytes and aligned to 64 bytes:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 8 | magic `T4ARNV2\0` |
| 8 | 4 | `abi_version=2` |
| 12 | 4 | `struct_bytes=4096` |
| 16 | 8 | atomic allocator state |
| 24 | 8 | arena base |
| 32 | 8 | arena bytes, 268,435,456 |
| 40 | 4 | page bytes, 4,096 |
| 44 | 4 | payload page count, 64,489 |
| 48 | 8 | domain base |
| 56 | 8 | domain mapping bytes, 151,552 |
| 64 | 4 | domain count, 2,306 |
| 68 | 4 | domain-row bytes, 64 |
| 72 | 8 | descriptor base |
| 80 | 8 | descriptor mapping bytes, 4,128,768 |
| 88 | 4 | descriptor count, 64,489 |
| 92 | 4 | descriptor-row bytes, 64 |
| 96 | 8 | zero-sentinel base |
| 104 | 8 | zero-sentinel bytes, 4,096 |
| 112 | 8 | payload base |
| 120 | 8 | payload bytes, 264,146,944 |
| 128 | 8 | atomic `next_ticket` |
| 136 | 8 | atomic `serving_ticket` |
| 144 | 8 | atomic next allocation generation, initial one |
| 152 | 8 | live allocation count |
| 160 | 8 | live requested bytes |
| 168 | 8 | live actual bytes |
| 176 | 8 | high-water requested bytes |
| 184 | 8 | high-water actual bytes |
| 192 | 8 | seal generation, exactly one |
| 200 | 4 | maximum buddy order, 11 |
| 204 | 4 | maximum ticket participants, five |
| 208 | 48 | `free_heads[12]`, `UINT32_MAX` means none |
| 256 | 48 | `free_counts[12]` |
| 304 | 32 | layout digest |
| 336 | 32 | domain-registry digest |
| 368 | 32 | selected-symbol digest |
| 400 | 32 | allocator projection digest |
| 432 | 32 | adapter-edge-manifest digest |
| 464 | 32 | class-limit-policy digest |
| 496 | 3,600 | required zero |

Allocator state is `UNINITIALIZED=0`, `RAW_MAPPED=1`, `ACTIVE_TLS=2`,
`READY=3`, `DRAINING=4`, `ZEROIZED=5` or `FAILED=15`. Every other value is
invalid. No allocator primitive reads TLS before `ACTIVE_TLS`.
`_dl_early_allocate` is outside this allocator and may consume only the exact
`GLIBC_MAIN_TLS` construction slice.

## 4. Logical domain registry

There are exactly 2,306 64-byte rows:

- row 0: `BROKER_ROOT`;
- row 1: `BOOTSTRAP`, terminally closed at READY;
- rows 2 through 2,049: 2,048 peer-session domains;
- rows 2,050 through 2,305: 256 local-session domains.

Fixed tables charge `BROKER_ROOT`. Peer streams, delivery, monitor, spawn and
TLS allocations charge their peer-session row. Local-session work charges its
local row. The eight launcher/control sessions use fixed typed extents and are
allocator-ineligible; they do not silently charge `BROKER_ROOT`. A domain slot
is never inferred from a physical worker.

`ArenaDomainRowV2` is 64-byte aligned and exactly 64 bytes:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 8 | atomic state/owner/phase word |
| 8 | 8 | nonzero, nonwrapping domain generation |
| 16 | 8 | nonzero, nonwrapping lease generation |
| 24 | 8 | nonzero, nonwrapping handoff generation |
| 32 | 8 | live requested bytes |
| 40 | 8 | live actual bytes |
| 48 | 4 | live allocation count |
| 52 | 4 | domain flags |
| 56 | 8 | keyed integrity tag |

The control word uses bits 0..3 for state, 4..6 for executor, bit 7 for
`ALLOCATION_DISABLED`, bits 8..15 for domain class and bits 16..63 as required
zero. States are `FREE=0`, `ROOT_OWNED=1`, `BOOTSTRAP_OWNED=2`,
`REACTOR_OWNED=3`, `WORK_PUBLISHED=4`, `WORKER_OWNED=5`,
`RESULT_PUBLISHED=6`, `DRAINING=7` and `RETIRED=8`. Executors are `NONE=0`,
`REACTOR=1` and `WORKER_0..WORKER_3=2..5`; 6 and 7 are invalid. Classes are
root 1, bootstrap 2, peer 3 and local 4. Domain flags are bit 0
`SENSITIVE_DOMAIN` and bit 1 `ZERO_ON_RELEASE`; all other bits are zero.

The exact per-domain ceilings are:

| Class | Live allocations | Requested bytes | Actual bytes |
| --- | ---: | ---: | ---: |
| root | 4,096 | 16 MiB | 32 MiB |
| bootstrap | 1,024 | 8 MiB | 16 MiB |
| peer | 512 | 8 MiB | 32 MiB |
| local | 512 | 8 MiB | 32 MiB |

The fixed global payload and allocation-count ceilings remain additional hard
limits. Charging is checked before reserving a descriptor or mutating a
counter.

## 5. Domain lifecycle and memory ordering

Session lifecycle is:

```text
FREE
-> REACTOR_OWNED
-> WORK_PUBLISHED
-> WORKER_OWNED
-> RESULT_PUBLISHED
-> REACTOR_OWNED
-> DRAINING
-> FREE
```

The reactor release-publishes slot, domain generation, lease generation,
handoff generation and reserved result credit before the ring link. A worker
acquires the link and wins the exact `WORK_PUBLISHED -> WORKER_OWNED` full-word
CAS before allocator access. It release-publishes exactly one result. The
reactor acquire-validates it and wins `RESULT_PUBLISHED -> REACTOR_OWNED`.

Claiming a FREE session row checked-increments its domain generation. Every
transition into an owned state checked-increments lease generation. Every work
or result publication checked-increments handoff generation. None resets on
reuse. A would-wrap FREE row becomes `RETIRED`; would-wrap in an active row is
fatal before mutation. `BROKER_ROOT` persists until shutdown. `BOOTSTRAP` must
have zero live allocations and becomes `RETIRED` immediately before READY.

Every transition runs under the sole five-participant FIFO allocator lock.
The producer builds immutable ring payload, updates row generations and tag,
release-stores domain control last, then release-publishes the ring sequence.
The consumer acquire-loads the ring sequence, acquires the allocator lock,
validates the complete ticket and row, writes new TLS authority bytes/tag and
release-stores TLS phase last. Pointer primitives acquire-load header state and
TLS phase before metadata access. A state-only CAS is forbidden because the
generation is stored in another word and would admit row-reuse ABA.

Worker death while owning a domain terminates the Broker. Two owners, stale
handoff, allocation after draining, result without credit, generation mismatch
or counter/tag corruption is process-fatal. A row returns to FREE only after
every allocation is gone and all handoff/result generations are terminally
observed.

## 6. ArenaPageDescriptorV2

Every payload page has one 64-byte descriptor.

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 8 | atomic state/order/flags |
| 8 | 8 | nonzero allocation generation |
| 16 | 8 | requested bytes |
| 24 | 8 | domain generation |
| 32 | 4 | domain slot |
| 36 | 4 | alignment bytes |
| 40 | 4 | head index or next-free index |
| 44 | 4 | span pages |
| 48 | 8 | actual bytes |
| 56 | 8 | keyed integrity tag |

The control word uses bits 0..3 for state, 4..7 for buddy order, bit 8 for
`SENSITIVE`, bit 9 for `ZEROED`, bit 10 for `TRANSFER_PENDING`, bit 11 for
`REALLOCATING` and bits 12..63 as required zero. States are
`UNINITIALIZED=0`, `FREE_HEAD=1`, `FREE_TAIL=2`, `RESERVED_HEAD=3`,
`RESERVED_TAIL=4`, `LIVE_HEAD=5`, `LIVE_TAIL=6` and `QUARANTINED=7`.

Base derives from descriptor index. Actual bytes derive independently from
order and must match the stored redundancy. Tail rows mirror generation,
domain and layout fields and point to the head, so a page-aligned tail pointer
deterministically rejects as `LIVE_TAIL`. Free heads use the link as the sorted
next-free index.

The three deterministic integrity keys are:

```text
K_desc   = first16(SHA256("tetra.arena.desc-key.v2\0"   || projection_digest))
K_domain = first16(SHA256("tetra.arena.domain-key.v2\0" || projection_digest))
K_ticket = first16(SHA256("tetra.arena.ticket-key.v2\0" || projection_digest))
```

Descriptor tags are SipHash-2-4 over domain bytes, descriptor index, control
and bytes 8..55. Domain and ticket tags use the analogous slot plus bytes
0..55 preimage. Tagging detects accidental corruption; it is not a security
boundary against arbitrary same-process code execution.

## 7. ArenaHandleV2

Native flat-buffer transfer uses an exact 40-byte affine handle:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 8 | base pointer value |
| 8 | 8 | requested bytes |
| 16 | 8 | allocation generation |
| 24 | 8 | domain generation |
| 32 | 4 | domain slot |
| 36 | 2 | buddy order |
| 38 | 2 | flags |

The handle is move-only. A raw heap pointer or Rust object graph never crosses
domains. A flat buffer changes domains only through the reactor-only transfer
primitive below while both domain rows are `REACTOR_OWNED` and generation-
authenticated. Under the sole lock it performs
`LIVE(source) -> TRANSFER_PENDING -> LIVE(destination)`, charges destination
before releasing source credit and makes the old handle stale. General object
transfer is allocate, copy, zero-if-sensitive and free.

## 8. TLS authority

`ArenaDomainAuthorityV2` is 64 bytes:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 4 | ABI, 2 |
| 4 | 4 | bytes, 64 |
| 8 | 4 | domain slot |
| 12 | 4 | physical executor |
| 16 | 8 | domain generation |
| 24 | 8 | lease generation |
| 32 | 8 | TLS substate generation |
| 40 | 8 | handoff generation |
| 48 | 16 | authority tag |

`AllocatorTLSV2` is 128 bytes. Bytes 0..63 hold the authority, byte 64 is the
recursion guard, byte 65 is lifecycle phase and bytes 66..127 are zero. Phase
is `UNBOUND=0`, `IDLE=1`, `ROOT=2`, `DOMAIN=3`, `TRANSITION=4` or
`DRAINING=5`. Worker `IDLE` uses slot `UINT32_MAX` and zero domain generations;
pointer allocation is illegal in that phase. The authority is installed only
from authenticated raw-entry, stack-receipt or domain-ticket state.

No pointer allocator call is legal before this TLS exists. The patched loader
uses only the exact one-shot `GLIBC_MAIN_TLS` construction slice. Rust and
AWS-LC have no pre-TLS allocation edge. A second early allocation, size drift
or fallback is fatal.

`ArenaDomainTicketV2` is exactly 64 bytes:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 4 | ABI, 2 |
| 4 | 4 | bytes, 64 |
| 8 | 4 | slot |
| 12 | 4 | kind: `SCOPE=1`, `WORK=2`, `RESULT=3` |
| 16 | 8 | domain generation |
| 24 | 8 | lease generation |
| 32 | 8 | handoff generation |
| 40 | 8 | TLS substate generation |
| 48 | 8 | job generation |
| 56 | 8 | integrity tag |

The hidden C SysV AMD64 lifecycle ABI is exact:

```c
int32_t tetra_arena_bind_reactor_tls_v2(void);
int32_t tetra_arena_bind_worker_tls_v2(
    uint32_t worker_ordinal,
    const struct tetra_broker_stack_entry_receipt_v1 *receipt);
int32_t tetra_arena_domain_claim_v2(
    uint32_t slot,
    uint64_t expected_previous_domain_generation,
    uint64_t next_domain_generation);
int32_t tetra_arena_domain_enter_v2(
    uint32_t slot,
    uint64_t domain_generation,
    uint64_t lease_generation,
    struct tetra_arena_domain_ticket_v2 *out_scope);
int32_t tetra_arena_domain_leave_v2(
    const struct tetra_arena_domain_ticket_v2 *scope);
int32_t tetra_arena_domain_handoff_work_v2(
    const struct tetra_arena_domain_ticket_v2 *scope,
    uint64_t tls_substate_generation,
    uint64_t job_generation,
    struct tetra_arena_domain_ticket_v2 *out_work);
int32_t tetra_arena_domain_accept_work_v2(
    const struct tetra_arena_domain_ticket_v2 *work);
int32_t tetra_arena_domain_handoff_result_v2(
    const struct tetra_arena_domain_ticket_v2 *work,
    uint64_t job_generation,
    struct tetra_arena_domain_ticket_v2 *out_result);
int32_t tetra_arena_domain_reacquire_v2(
    const struct tetra_arena_domain_ticket_v2 *result);
int32_t tetra_arena_domain_release_v2(
    uint32_t slot,
    uint64_t domain_generation,
    uint64_t lease_generation);
int32_t tetra_arena_close_bootstrap_v2(void);
```

Each out-ticket is a caller-owned authenticated stack/scratch object, zeroed
before lock acquisition and left zero on non-OK. Same-domain reactor/worker
handoff transfers the logical lease; it never rewrites descriptor ownership.

## 9. Pointer-native ABI

All functions are hidden C SysV AMD64, no-unwind and no-panic:

```c
int32_t tetra_arena_alloc_v2(
    uint64_t size, uint64_t align, uint32_t flags, void **out_ptr);
int32_t tetra_arena_alloc_zeroed_v2(
    uint64_t size, uint64_t align, uint32_t flags, void **out_ptr);
int32_t tetra_arena_realloc_v2(
    void *old_ptr,
    uint64_t expected_old_size,
    uint64_t expected_old_align,
    uint64_t new_size,
    uint64_t new_align_or_zero_preserve,
    uint32_t flags,
    void **out_ptr);
int32_t tetra_arena_free_v2(
    void *ptr,
    uint64_t expected_size_or_zero,
    uint64_t expected_align_or_zero,
    uint32_t expected_flags_mask,
    uint32_t expected_flags_value);
int32_t tetra_arena_usable_size_v2(void *ptr, uint64_t *out_bytes);
int32_t tetra_arena_export_handle_v2(
    void *ptr, struct tetra_arena_handle_v2 *out_handle);
int32_t tetra_arena_transfer_v2(
    const struct tetra_arena_handle_v2 *source_handle,
    uint32_t destination_slot,
    uint32_t flags,
    uint64_t destination_domain_generation,
    uint64_t destination_lease_generation,
    struct tetra_arena_handle_v2 *out_handle);
```

The domain authority always comes from sealed TLS. Rust supplies exact old
`Layout` values. C and AWS-LC use zero only where their ABI lacks old layout.
A zero new alignment preserves the recorded alignment.

`tetra_arena_transfer_v2` requires flags zero, reactor executor, source TLS
authority and both source/destination rows in `REACTOR_OWNED`. It validates
both quota sets before mutation. `tetra_arena_export_handle_v2` and transfer
outputs are zero before locking and remain zero on failure. Raw pointers and
Rust object graphs never cross a domain boundary.

Status values are OK 0, invalid argument 1, resource exhausted 2, domain
mismatch 3, stale generation 4 and invalid state 5. Metadata corruption,
recursion, double free, counter wrap or reserved bits terminate exit group 70.

## 10. Pointer resolution

Resolution order is fixed:

1. Apply null and zero-size sentinel rules.
2. Checked-subtract pointer from payload base.
3. Require arena bounds, page alignment and exact base address.
4. Derive the descriptor index without allocation or table search.
5. Set the TLS recursion guard.
6. Validate current domain slot, generation, lease and physical executor.
7. Acquire the sole five-participant FIFO ticket lock.
8. Require a valid `LIVE_HEAD`, tag, generation, domain and layout.
9. Perform the operation and update all checked counters/tags.
10. Release the ticket, then clear recursion guard.

An interior, tail, metadata, foreign, freed or cross-domain pointer is fatal.
For `free` and `usable_size`, only the exact base pointer is accepted.

## 11. Allocation policy

Orders range from 4,096 through 8,388,608 bytes. Maximum alignment is 4,096.
The allocator selects the smallest sufficient order and lowest base, splits
lower halves first and coalesces in ascending order.

Size zero returns the `PROT_NONE` sentinel without state mutation. Freeing null
or that exact sentinel is a no-op. `calloc` uses checked multiplication.
`realloc(ptr,0)` scrubs/frees and returns the sentinel. Failure leaves the old
extent live. Shrink scrubs released bytes; move reserves first, copies, scrubs
and frees.

The FIFO ticket protocol retains the current five-participant bounded design.
Recursion, wrap, backward counters or a sixth outstanding ticket is fatal.

## 12. Adapter closure

Rust `GlobalAlloc` maps only resource exhaustion to null. Invalid Rust layout
or any allocator-state error is fatal. Every alignment 1 through 4,096 that is
a power of two is supported; a larger alignment is rejected before mutation.

Glibc `malloc`, `calloc`, `realloc`, `free`, `aligned_alloc`,
`posix_memalign` and `malloc_usable_size` terminate at the v2 primitives.
`posix_memalign` preserves caller output on failure. Ptmalloc, tcache, morecore,
`sbrk` and allocator-backed `mmap` are absent from the selected closure.

AWS-LC direct-calls one definition each of its four strong allocation hooks.
Mutable callback dispatch is removed. Rustls reaches only Rust `GlobalAlloc`.
No selected path reaches a host allocator.

## 13. Honest raw-pointer boundary

A standard raw pointer cannot distinguish an old allocation from a later
allocation at the same virtual address after complete reuse. Claiming otherwise
would be false ABA acceptance.

The contract guarantees stale detection for explicit handles, domain leases,
handoff tickets, double free before reuse and every foreign/interior/tail
pointer. Safe Rust closure, delayed reuse, patched C consumers and sensitive
fixed lanes reduce raw-pointer UAF risk, but absolute post-reuse raw-pointer
detection is a residual nonclaim.

## 14. Evidence and negative tests

The implementation must compile, link and execute real Rust `GlobalAlloc`,
glibc and AWS-LC hook probes. It must reject foreign/interior/tail pointers,
double free, domain replay, TLS generation substitution, worker death at each
handoff edge, recursion, descriptor/tag corruption, counter wrap, `calloc`
overflow, alignment plus one and partial realloc.

The arena-layout generator independently proves the partition, 64,489 unique
pages, 38 buddy roots and every descriptor/domain-row offset. A second
implementation decodes the binary metadata and replays every transition.

Any layout, descriptor, TLS, domain, hook, adapter, toolchain, stack geometry
or source change invalidates the allocator receipt, P75, P92, P93 and all
Broker/release evidence descendants.

## 15. Provenance and change control

The selected design integrates independent findings from
`/root/p109_p75_ideal_review`, `/root/p111_broker_surface_ideal_review` and
`/root/p118_allocator_trace_cross_rebuttal`.
Their identifiers are internal AI review records, not human signatures.

The rejected v1 canonical allocator digest is
`9c91802e60da43e87592cd7af56c38d6f313c4fafbda29e78b5c6c82d8629636`.
It is not a valid implementation authority.

The exact normative byte count and SHA-256 are declared after the projection.

Any ABI, layout, state, owner, memory ordering, limit or raw-pointer boundary
change requires a versioned successor, fresh independent review and transitive
invalidation.

## 16. Normative projection

<!-- BEGIN BROKER_ALLOCATOR_V2 -->
```text
schema=tetra.broker.arena-allocator.v2
parent_bytes=268435456
header_bytes=4096
header_align=64
header_magic=T4ARNV2_NUL
header_abi=2
header_state=UNINITIALIZED0,RAW_MAPPED1,ACTIVE_TLS2,READY3,DRAINING4,ZEROIZED5,FAILED15
header_offsets=state16,base24,bytes32,page40,pages44,domain48,descriptor72,sentinel96,payload112
header_offsets=tickets128,allocgen144,live152,highwater176,seal192,free_heads208,free_counts256
header_digests=layout304,domains336,symbols368,projection400,edges432,class_limits464
header_zero_tail=496..4095
domain_mapping_bytes=151552
domain_rows=2306
domain_row_bytes=64
domain_slots=ROOT0,BOOTSTRAP1,PEER2..2049,LOCAL2050..2305
domain_control_bits=state0..3,executor4..6,allocation_disabled7,class8..15,reserved16..63_zero
domain_states=FREE0,ROOT1,BOOTSTRAP2,REACTOR3,WORK_PUBLISHED4,WORKER5,RESULT6,DRAINING7,RETIRED8
domain_executors=NONE0,REACTOR1,WORKER0_2,WORKER1_3,WORKER2_4,WORKER3_5
domain_classes=ROOT1,BOOTSTRAP2,PEER3,LOCAL4
domain_flags=SENSITIVE_DOMAIN1,ZERO_ON_RELEASE2
domain_row_offsets=control0,domgen8,leasegen16,handoffgen24,requested32,actual40,count48,flags52,tag56
domain_limits_root=count4096,requested16777216,actual33554432
domain_limits_bootstrap=count1024,requested8388608,actual16777216
domain_limits_peer=count512,requested8388608,actual33554432
domain_limits_local=count512,requested8388608,actual33554432
domain_lifecycle=FREE_REACTOR_WORKPUB_WORKER_RESULT_REACTOR_DRAINING_FREE
domain_generation=NONZERO_NONWRAPPING_INCREMENT_ON_CLAIM
lease_generation=NONZERO_NONWRAPPING_INCREMENT_ON_OWNED_TRANSITION
handoff_generation=NONZERO_NONWRAPPING_INCREMENT_ON_PUBLICATION
domain_wrap=FREE_TO_RETIRED_ACTIVE_FATAL_BEFORE_MUTATION
bootstrap_close=ZERO_LIVE_THEN_RETIRED_BEFORE_READY
control_sessions=FIXED_TYPED_EXTENTS_ALLOCATOR_INELIGIBLE
descriptor_mapping_bytes=4128768
descriptor_count=64489
descriptor_bytes=64
descriptor_control_bits=state0..3,order4..7,sensitive8,zeroed9,transfer10,realloc11,reserved12..63_zero
descriptor_states=UNINITIALIZED0,FREE_HEAD1,FREE_TAIL2,RESERVED_HEAD3,RESERVED_TAIL4,LIVE_HEAD5,LIVE_TAIL6,QUARANTINED7
descriptor_offsets=control0,allocgen8,requested16,domgen24,slot32,align36,head40,span44,actual48,tag56
descriptor_tail=MIRROR_GENERATION_DOMAIN_LAYOUT_AND_POINT_TO_HEAD
initial_buddy_roots=order11x31,order9x1,order8x1,order7x1,order6x1,order5x1,order3x1,order0x1
initial_buddy_cover=PAGE0..64488_EXACTLY_ONCE
zero_sentinel_bytes=4096
payload_bytes=264146944
page_bytes=4096
max_allocation_bytes=8388608
max_alignment_bytes=4096
owner=LOGICAL_DOMAIN_LEASE
pointer_resolution=CHECKED_DIRECT_PAGE_INDEX
native_transfer=ARENA_HANDLE_V2_40_BYTES
pointer_abi=RUST_C_AWS_COMPATIBILITY_MEMBRANE
tls_authority=ARENA_DOMAIN_AUTHORITY_V2_64_BYTES
allocator_tls=128_BYTES
allocator_tls_phase=UNBOUND0,IDLE1,ROOT2,DOMAIN3,TRANSITION4,DRAINING5
worker_idle=UINT32_MAX_SLOT_ZERO_GENERATIONS_NO_POINTER_ALLOCATION
domain_ticket=64_BYTES_ABI2_SLOT_KIND_DOMGEN_LEASEGEN_HANDOFFGEN_TLSGEN_JOBGEN_TAG
lifecycle_bind_reactor_v2=void
lifecycle_bind_worker_v2=worker_ordinal,stack_entry_receipt
lifecycle_claim_v2=slot,expected_previous_domgen,next_domgen
lifecycle_enter_v2=slot,domgen,leasegen,out_scope
lifecycle_leave_v2=scope
lifecycle_handoff_work_v2=scope,tlsgen,jobgen,out_work
lifecycle_accept_work_v2=work
lifecycle_handoff_result_v2=work,jobgen,out_result
lifecycle_reacquire_v2=result
lifecycle_release_v2=slot,domgen,leasegen
lifecycle_close_bootstrap_v2=void
ticket_participants_max=5
ticket_lock=SOLE_FIFO_ALL_DOMAIN_AND_DESCRIPTOR_TRANSITIONS
ticket_protocol=SERVING_ACQUIRE_NEXT_RELAXED_CAS_RESERVE_WAIT_ACQUIRE_RELEASE_SERVING
ticket_failure=WRAP_BACKWARD_SIXTH_RECURSIVE_EXIT_GROUP_70
memory_order=PAYLOAD_BUILD_LOCK_GENERATIONS_TAG_CONTROL_RELEASE_RING_RELEASE_RING_ACQUIRE_LOCK_VALIDATE_TLS_RELEASE
pre_tls_allocator=FORBIDDEN_EXCEPT_FIXED_GLIBC_MAIN_TLS_SLICE
raw_pointer_post_reuse_stale_detection=NONCLAIM
handle_v2=40_BYTES_BASE_REQUESTED_ALLOCGEN_DOMGEN_SLOT_ORDER_FLAGS
integrity_keys=SHA256_DOMAIN_SEPARATED_FROM_PROJECTION_DIGEST
integrity_tags=SIPHASH24_CORRUPTION_DETECTION_NOT_SECURITY_BOUNDARY
tls_authority_v2=64_BYTES_SLOT_EXECUTOR_DOMGEN_LEASEGEN_TLSGEN_HANDOFFGEN_TAG
pointer_alloc_v2=size,align,flags,out_ptr
pointer_realloc_v2=ptr,old_size,old_align,new_size,new_align_or_zero,flags,out_ptr
pointer_free_v2=ptr,expected_size,expected_align,flags_mask,flags_value
pointer_usable_size_v2=ptr,out_bytes
pointer_export_handle_v2=ptr,out_handle
pointer_transfer_v2=handle,destination_slot,zero_flags,destination_domgen,destination_leasegen,out_handle
transfer_authority=REACTOR_ONLY_BOTH_DOMAINS_REACTOR_OWNED_SOURCE_TLS_AUTHENTICATED
primitive_status=OK0,INVALID_ARGUMENT1,RESOURCE_EXHAUSTED2,DOMAIN_MISMATCH3,STALE_GENERATION4,INVALID_STATE5
primitive_corruption=EXIT_GROUP_70_NO_RETURN
resolver=NULL_RULES,BOUNDS,ALIGN,INDEX,TLS,LEASE,TICKET,LIVE_HEAD,TAG,LAYOUT
allocation_state=FREE_TO_RESERVED_TO_LIVE
free_state=LIVE_TO_QUARANTINED_TO_FREE
transfer_state=LIVE_TO_TRANSFER_PENDING_TO_LIVE_NEW_DOMAIN
realloc_state=LIVE_TO_REALLOCATING_TO_LIVE
adapter_rust=EXACT_LAYOUT_ALL_CALLS
adapter_c_aws=ZERO_EXPECTED_LAYOUT_ONLY_IN_FIXED_ADAPTERS
global_allocator=TetraBrokerGlobalAllocV2
selected_edge_manifest=tetra.broker.allocator-selected-edge-manifest.v2
selected_edge_roots=rust_global,glibc,rustls,aws_lc,native_handle
selected_edge_closure=ALL_ROOTS_TO_EXACT_SEVEN_PRIMITIVES
indirect_allocator_edge=FORBIDDEN
host_allocator_fallback=FORBIDDEN
```
<!-- END BROKER_ALLOCATOR_V2 -->

Allocator v2 projection bytes: `5,449`.

Allocator v2 projection SHA-256:
`d85098285b8c82e90079eafda1d94cf1a66fa9e6463ebe7310a27cb81b84d3be`.
