# Tetra Actor Runtime v1 Architecture and Release Profile

Status: `DECIDED`

Decision ID: `TD-005`

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

This contract freezes Actor identity, scheduling, mailbox, delivery, network,
resource, shutdown and evidence semantics for the complete Tetra v1 scope. It
is an implementation contract, not evidence that the missing production
runtime is already implemented.

Terminal successor: `TD-008C-ACTOR-TERMINAL-PROOF-V1`, autonomously
adjudicated in `P181-actor-terminal-successor.md` at SHA-256
`5f4781834d0973840c51516dc9322c038efb7390636f020de4a2b0bf8ce3d6d6`.
Its independent terminal reviewers were `/root/p174_memory_kernel`,
`/root/p178_actor_concurrency_oracle` and `/root/p176_surface_toolchain`;
agent identities are technical evidence, not human signatures.

## 1. Provenance

The decision was produced against branch `main` at source commit
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09`. The worktree was dirty; existing
user-owned changes, including six deleted `dumps/*` paths, were treated as
inputs and were neither restored nor promoted as release evidence.

- Current runtime: `compiler/internal/actorsrt/actorsrt_core.go`.
  SHA-256: `09e155e55a1e3b1a0f1ac2f533538f7e1191138194faaf756addbb083338bf40`.
- Current wire identity: `compiler/actorwire/frame.go`.
  SHA-256: `1b543c2610ca83fcc3911ae44517b52b2d7ac166ea12f9672c7d851c0bf1123e`.
- Frozen wire contract: `docs/architecture/actor_wire_v1.md`.
  Physical ABI SHA-256:
  `445b80b3222433a66280f3a30b8530d9c6209d9dd1e685acd69b891e92c20dd9`.
- Frozen source-language contract:
  `docs/architecture/actor_language_api_v1.md`. Its canonical source-API
  SHA-256 is
  `0fd516062ea487887cfbf2e5482d90b27158c43478272b373cc4b391edb09bb9`;
  its canonical physical ABI SHA-256 is
  `a536a7feab89dfe02984051ad76ac15e546a69f6b219b919dc57c15bede5a211`.
- Frozen scalar physical contract:
  `8211f85401d37de51375a81e1bfcd9b936f566b25660af352f804f1e8e234521`.
- Frozen Memory physical and hidden CallABI contracts:
  `6e0a017a221991f6e9a8a1fc1b2cffce13d732c2403f5cf7417519f0d3daa952`
  and
  `b20981d996e1cae64c91e0fdb9a17f7aadcb07addae7e01eccc4990eaee9075e`.
  The transitive full-provider, domain-binding and domain-owner-layout
  authorities are respectively
  `c1841aee2c1ab03cfb9e1af55e57f3bef112595e056a305bac62dcad8edfd698`,
  `b0a530765d19bc75f220b658c5952c81be54554d9bbda58f7e93595af0bc52f9`
  and
  `61b543a8915c53d8942166c17ed38aa0bd01aad76005ea0b1ccf6694261e3b49`.
  The allocator-authority layout and process-root digests are
  `c0f3f64bee3187b08918adfec21ffc12f3c069e8dbfcb96850a06fff6f53b273`
  and
  `b870600b1bac5dc45e73d4e5ca5add00cdc59c5c838ff53d3a60e08aab42b256`.
- Memory language source: `docs/architecture/memory_language_api_v1.md`.
  SHA-256: `a05f575d397a7136bfc3b6d0ed8d400dd64eafc47e964f215e01c4e8c3b749e3`.
- Current broker: `cli/internal/actornet/broker.go`.
  SHA-256: `038d41d6f93afa9a3452865996bfdcc5bcb33efafa8a53100ae9db92ab8edeec`.
- Required claims: `docs/contracts/actors/actor-capability-manifest.v1.json`.
  SHA-256: `9c2061da8904ac8082b225274a15f8a9818be40f22e437034875f61943264e77`.
- Thread owner: `docs/architecture/execution_kernel_v1.md`.
  SHA-256: `5efa35f80855f81d10549c97ca2a60749c970e479d4a010bf90f99a39095c6d6`.
- TLS owner: `docs/architecture/execution_kernel_memrt_binding_v1.md`.
  SHA-256: `7a36581337a0db6c15b0de9aa59e3c05eefea1800af0a9055988254a7e61b7d0`.

The last two digests identify the integrated drafts used for this decision.
Their final source digests are recorded by the decision ledger after all
cross-reviews. Any digest change invokes the invalidation rule in section 17.

Independent primary reviewer: `/root/p06_actor_runtime`.

Required cross-reviewers: `/root/p03_execution_kernel`,
`/root/p04_memory_tls_abi`, `/root/p09_security_privacy`,
`/root/p10_performance_ram`, and `/root/p11_ci_evidence`.

## 2. Observed state and problem

The current runtime is a single-threaded foundation. It stores a Scheduler
pointer in r15 and saves r15 in Actor context frames. Its native network pump
performs partial frame checks and then appends directly to a mailbox. The
mailbox and wakeup paths use plain loads and stores, so they are not a safe M:N
contract. Filesystem operations and Surface Host IPC can block an Actor worker.

The v1 contract requires M:N scheduling, typed state, bounded mailboxes,
structured concurrency, supervision, distribution, authenticated transport,
direct Surface integration, application packaging and machine-verifiable
performance and stability claims. Extending the current single-threaded paths
without replacing their ownership and concurrency contracts is forbidden.

## 3. Hard constraints

1. Execution Kernel is the only owner of runtime-created threads, physical
   worker identity, parking, reactor ownership and shutdown joins.
2. memrt owns `%fs`; Kernel owns r15 as `WorkerLocalV1*`; Actor frames never
   save or restore r15.
3. An Actor executes on at most one physical worker at a time.
4. All queues, state, relations, network buffers, retries and evidence runs are
   bounded before mutation.
5. User-visible `ActorRef` remains opaque but uses the compiler-owned
   two-slot `actor-ref-v2` ABI; one-slot objects are stale and reject.
6. Stale generation, route or node epoch is rejected before allocation or
   mailbox mutation.
7. Remote delivery does not claim exactly-once execution.
8. System terminal events cannot be forged by user code or silently dropped.
9. Release evidence is accepted only from the candidate source commit and the
   exact contract, profile, toolchain and environment digests.

## 4. Alternatives and adjudication

| Alternative | Safety 30 | v1 fit 20 | ABI 15 | Evidence 15 | Perf 10 | Cost 10 | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Kernel M:N, tagged state, bounded acceptance | 30 | 20 | 14 | 15 | 9 | 6 | **94** |
| Preserve current Actor-owned scheduler and add locks | 9 | 10 | 13 | 5 | 5 | 8 | 50 |
| One OS thread per Actor | 8 | 8 | 9 | 6 | 2 | 5 | 38 |
| Compiler-owned two-slot opaque ActorRef | 30 | 20 | 15 | 15 | 8 | 5 | **93** |
| Preserve the legacy one-slot ActorRef | 8 | 7 | 15 | 4 | 6 | 8 | 48 |
| Bounded sequence-ring mailbox | 30 | 20 | 15 | 15 | 9 | 6 | **95** |
| Permanent-stub intrusive MPSC queue | 18 | 20 | 14 | 12 | 10 | 7 | 81 |
| Per-mailbox transactional lock | 26 | 18 | 15 | 14 | 4 | 8 | 85 |

The Kernel M:N alternative and compiler-owned two-slot reference are selected.
The Actor-owned scheduler leaves dual thread/TLS owners and lost-wakeup proof
gaps. One OS thread per Actor violates bounded ownership. The legacy one-slot
reference contradicts `runtimeabi.ActorHandleABI()` and cannot carry the v1
incarnation without ABA-prone truncation.

The bounded sequence ring is selected for both mailboxes. It removes
producer-held node reclamation and address-reuse ABA while retaining bounded
MPSC publication. The intrusive permanent-stub queue is rejected because its
safe reclamation epoch would add another runtime owner. A transactional lock is
correct but violates the Actor throughput/fairness target under many producers.

## 5. ActorRef and route identity

The source-visible `ActorRef` has the exact two-slot Linux-x64 physical layout
already required by `compiler/internal/runtimeabi/runtimeabi.go`:

| Slot | Field | Contract |
| ---: | --- | --- |
| 0 high 32 | `route_index:u32` | zero local; 1..131071 immutable remote route |
| 0 low 32 | `actor_slot:u32` | 1..4096 for the frozen v1 profile |
| 1 | `actor_generation:u64` | nonzero; a would-wrap slot retires permanently |

`kind` is derived from `route_index`. The local process identity or immutable
remote route entry supplies `node_id:u32`, `node_epoch:u64` and
`cluster_id:[16]u8`. The cluster value is a nonzero RFC 9562 UUIDv4 in network
byte order; its sole text form is the 36-byte lowercase hyphenated UUID used in
the authenticated URI SAN. Parsing rejects upper case, omitted hyphens,
non-v4/non-RFC-variant bits, nil UUIDs and any noncanonical round trip. A route
index is never rebound during the process lifetime. The process supports
131,071 remote entries. Exhaustion rejects
before publication. A generation increment that would wrap retires the Actor
slot permanently. A round-robin free list prevents hot first-slot reuse.

Wire messages carry complete source and destination identities, including the
64-bit node epoch. A process-local route index is never serialized and an
`ActorRef` alone is never accepted as authenticated wire identity. Objects with
one return/parameter slot, a mismatched `actor-ref-v2` digest, zero generation,
out-of-range route/slot or rebound route fail before mailbox reservation.

## 6. ActorSlot and lifecycle

`ActorSlotV1` is 512 bytes aligned to 64. This table is the physical authority;
V1-063A generates ActorSlot code from it and does not choose offsets. V1-062
generates ActorRef, route, frame and dispatch-registry ABI only:

| Offset | Field |
| ---: | --- |
| 0 | `generation:u64` |
| 8 | `lifecycle_word:atomic_u64` |
| 16 | `context_rsp:u64` |
| 24 | `stack_base:u64` |
| 32 | `stack_bytes:u64` |
| 40 | `typed_state_root:u64` |
| 48 | `state_type_digest[32]` |
| 80 | `user_mailbox:u64` |
| 88 | `system_mailbox:u64` |
| 96 | `waiter_word:atomic_u64` — sole mailbox/join/scope wait authority |
| 104 | `scope_owner_root:u64` |
| 112 | `supervision_root:u64` |
| 120 | `links_root:u64` |
| 128 | `monitors_root:u64` |
| 136 | `watches_root:u64` |
| 144 | `reactor_ops_root:u64` |
| 152 | `owned_regions_reserved_zero:u64` |
| 160 | `committed_charge:u64` |
| 168 | `reserved_virtual_charge:u64` |
| 176 | `ready_ticket:u64` Kernel generation handle |
| 184 | `registry_name_handle:u64` generation handle |
| 192 | `deadline_owner_node:u64` |
| 200 | `route_index:u32`, `actor_slot:u32` |
| 208 | `terminal_reason:u32`, `restart_count:u32` |
| 216 | `program_entry_id:u32` — immutable live P61 ID `0x1000..0x1fff` |
| 220 | `mailbox_count_reserved_zero[12]` |
| 232 | `link_count:u32` |
| 236 | `monitor_count:u32` |
| 240 | `watch_count:u32` |
| 244 | `structured_child_count_reserved_zero:u32` |
| 248 | `reactor_count:u32` |
| 252 | `blocking_count:u32` |
| 256 | `safe_point_count:u64` |
| 264 | `dispatch_count:u64` |
| 272 | `last_run_sequence:u64` |
| 280 | `slot_flags:u64` — immutable kind; TASK=1, all other bits zero |
| 288 | `resource_class_charges[8]u64` |
| 352 | `cleanup_pending:atomic_u64` |
| 360 | `completion_word:atomic_u64` |
| 368 | `node_epoch:u64` |
| 376 | `created_sequence:u64` |
| 384 | `trace_id[16]` |
| 400 | `actor_type_digest[32]` |
| 432 | `ready_sequence:u64` |
| 440 | `ready_age:atomic_u32` |
| 444 | `ready_queue_kind:atomic_u32` |
| 448 | `context_generation:u64` |
| 456 | `cleanup_epoch:u64` |
| 464 | `memory_domain_handle:u64` |
| 472 | `allocator_authority:u64` |
| 480 | `wait_target_plus_one:u32` |
| 484 | `wait_target_kind:u32` |
| 488 | `wait_target_generation:u64` |
| 496 | `wait_target_waiter_generation:u64` |
| 504 | `wait_target_observed_epoch:u64` |

`program_entry_id` is the durable dispatch identity assigned by P61 and bound
by P68. Construction writes it together with `actor_type_digest=row_digest`
before publishing the slot. Actor rows require Actor kind and operation 1;
Task rows require Task kind and operation 14. The ID and row digest are
immutable for the complete live ActorSlot generation, including migration,
resume, waiting, cancellation and Task finalization. Only the exclusive close
owner may clear them during terminal zeroing immediately before slot reuse.
Every activation descriptor copies the same ID and every consumer compares
descriptor ID, slot ID, row ID, row digest and slot kind before RUNNING,
CLEANUP_RUNNING, terminal redirect or user access. Bytes 220..231 are zero.
Reverse lookup from a digest, hidden-register identity, ticket-only identity
and context-pointer inference are forbidden substitutes.

Offsets 480 through 511 are one `ActorWaitTargetV1`. They are immutable
payload authenticated by `waiter_word`, never a second waiter. MAILBOX uses
an all-zero target. TASK_JOIN stores target Task slot-plus-one, complete Task
generation, waiter generation and completion epoch. TASK_SCOPE stores the
process-unique owner-major physical scope-row ordinal plus one, complete scope
generation, waiter generation and observed scope epoch. It never names a row
from a shared global scope pool. The target kind equals the non-NONE waiter
kind.
The owner release-fills the target before the waiter CAS and clears it only
after acq_rel returning that same generation to IDLE/NONE. Scheduler and
producer acquire the waiter, read the target and recheck the full waiter word
before using it.

`scope_owner_root` is zero before the structured runtime binds the stable
owner row and otherwise points to that exact row, not to a public scope or list
head. `deadline_owner_node` is zero before Kernel deadline binding and
otherwise points to the matching process-lifetime Kernel owner node. Neither
pointer is serialized. Structured Tasks never use the ActorSlot field at
offset 244; the sole owner aggregate is
`ActorScopeOwnerV1.linked_task_count`.

`ActorTaskSlotRecordV1` is the one physical, process-lifetime registry mapping
for Actor and Task slot state. There are exactly 4,096 records, each 896 bytes
aligned to 64, for a sealed 3,670,016-byte `ACTOR_TASK` mapping. One record is:

| Offset | Component | Bytes |
| ---: | --- | ---: |
| 0 | `ActorSlotV1` | 512 |
| 512 | `TaskJoinWaiterV1` | 128 |
| 640 | `ActorTaskOwnedRegionV1` | 256 |

The three components have independent lifecycles. No operation may copy,
compare, CAS, zero or scrub the complete 896-byte record. In particular,
`TaskJoinWaiterV1.join_generation` persists across Actor/Task incarnations,
while the owned-region bytes 8..255 are scrubbed at the end of each ownership
lifecycle. Given an authenticated slot ordinal `i`, all consumers derive the
only legal addresses as `base + i*896`, `record + 512` and `record + 640` with
checked arithmetic. A legacy 512-byte stride, an `owned_regions_root` value,
a caller-supplied sidecar pointer or an adjacent record can never authorize
access. `ActorSlotV1` remains size 512; the registry is not an
`ActorSlotV1[4096]` array.

Linux-x64 SHSTK adds one distinct, fixed 262,144-byte
`ActorShadowContextV1[4096]` sidecar before Actor admission. It is indexed only
by the checked composite ordinal and acquire-reauthenticated against the full
slot generation, sidecar map-instance generation and context generation.
ActorSlot offset 152 stays zero; a token pointer there, in TLS, in a global
scan table or in a second sidecar is corruption. The exact 64-byte row,
state/token rules and companion digest
`89ca6d4fb28f06094bbe4d51ae0c21eed412d39953e4368e719189de1cbffba8`
are frozen by `actor_task_composite_layout_v1.md` and the complete pivot
protocol is frozen by `linux_x64_control_flow_security_profile_v1.md`.

`ActorTaskOwnedRegionV1` is the sole raw-allocation and Memory-domain close
authority for the authenticated record. Its immutable variant is selected by
`ActorSlot.slot_flags`: zero is Actor, exactly TASK=1 is Task. The common
control word stores state in bits 0..7 and a 56-bit nonwrapping ownership epoch
in bits 8..63. The 256-byte variant union is:

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | Actor: `actor_generation:u64`; Task: `task_generation:u64` |
| 16 | Actor: `actor_ref:ActorRefV1`; Task: `task_handle:TaskHandleV1` |
| 32 | Actor: `factory_registry_id:u32`; Task: `payload_bytes:u64` |
| 36 | Actor: `state_align:u32` |
| 40 | Actor: `call_sequence:u64`; Task: `result_bytes:u64` |
| 48 | Actor: `state_bytes:u64`; Task: `payload_allocation:MemoryRawAllocationV1` |
| 56 | Actor: `allocation:MemoryRawAllocationV1` |
| 88 | Task: `result_allocation:MemoryRawAllocationV1` |
| 96 | Actor: `factory_digest[32]` |
| 128 | Actor: `state_descriptor_digest[32]`; Task: `payload_descriptor_digest[32]` |
| 160 | Actor: `call_abi_digest[32]`; Task: `result_descriptor_digest[32]` |
| 192 | Actor: `owner_digest[32]`; Task: `transfer_plan_digest[32]` |
| 224 | Actor: `reserved_zero[32]`; Task: `owner_digest[32]` |

Task offsets 36..39 are the high four bytes of `payload_bytes`, and offsets
40..47 contain `result_bytes`; the table lists semantic fields, not overlapping
storage. The Actor allocation occupies offsets 56..95. The Task payload and
result allocations occupy 48..87 and 88..127 respectively.

The complete state values are EMPTY=0, ACTOR_RESERVED=1, ACTOR_ALLOCATED=2,
ACTOR_INITIALIZING=3, ACTOR_INITIALIZED=4, ACTOR_OWNED=5, TASK_RESERVED=6,
TASK_BOTH_ALLOCATED=7, TASK_OWNED=8, TASK_FINALIZING=9,
TASK_RESULT_OWNED=10, DROPPING=11, ROLLING_BACK=12,
DOMAIN_CLOSE_REQUESTED=13, DOMAIN_CLOSE_CLAIMED=14 and RETIRED=15.
Bootstrap initializes every union to `EMPTY(0)`. Reservation full-word-CASes
`EMPTY(e)` to its variant's RESERVED state at `e+1`; wrap writes RETIRED and
permanently retires the matching ActorSlot. Every later CAS preserves the
complete epoch. The only legal high-level transitions are:

```text
EMPTY -> ACTOR_RESERVED -> ACTOR_ALLOCATED -> ACTOR_INITIALIZING
      -> ACTOR_INITIALIZED -> ACTOR_OWNED -> DROPPING
      -> DOMAIN_CLOSE_REQUESTED -> DOMAIN_CLOSE_CLAIMED -> EMPTY
ACTOR_RESERVED -> EMPTY
ACTOR_ALLOCATED|ACTOR_INITIALIZING|ACTOR_INITIALIZED -> ROLLING_BACK -> EMPTY

EMPTY -> TASK_RESERVED -> TASK_BOTH_ALLOCATED -> TASK_OWNED
      -> TASK_FINALIZING -> TASK_RESULT_OWNED -> DROPPING
      -> DOMAIN_CLOSE_REQUESTED -> DOMAIN_CLOSE_CLAIMED -> EMPTY
TASK_RESERVED -> EMPTY
EMPTY(max_epoch) -> RETIRED
```

Actor states on a Task record, Task states on an Actor record and every
unlisted edge are fatal corruption. `DOMAIN_CLOSE_CLAIMED` is the unique close
lease. A zero-allocation RESERVED rollback scrubs only union bytes 8..255 and
returns to EMPTY at the same epoch. EMPTY requires every union byte 8..255 to
be zero.

An owned-region union is private while RESERVED. The construction owner writes
the complete generation and handle, immutable descriptor metadata and every
provider-returned allocation record before publishing an allocated state. An
Actor union authenticates itself as:

```text
SHA-256(
  UTF8("tetra.actor.actor-owned-region.v1\0") ||
  row_bytes[0..255] with control[0..7] and owner_digest[192..223] zero
)
```

The Task variant uses domain `tetra.actor.task-owned-region.v1\0`, zeroes the
same control bytes and zeroes `owner_digest[224..255]`. Each digest covers the
allocation records. Only the exclusive construction, TASK_FINALIZING or
DROPPING owner may mutate an allocation record; that owner clears the record
whose provider ownership ended and recomputes the digest before release-
publishing the next externally visible state. REQUESTED to CLAIMED and the
BUSY/DOMAIN_NOT_EMPTY retry back to REQUESTED change only `control`, so one digest
remains valid throughout physical close.

Actor reserved bytes are zero. `state_align` is a power of two in 1..16,
`state_bytes<=8388608`, `allocation.payload_ptr` is nonzero and
`allocation.usable_bytes>=max(1,state_bytes)`. A zero-sized state therefore
owns one allocated byte at the type's alignment, has zero logical fields and
is never a null or shared sentinel. Both Task allocation records are nonzero;
`payload_bytes` and `result_bytes` are each at most 8,388,608 and each usable
extent covers `max(1,logical_bytes)`. Every allocation's domain and authority
equal the authenticated ActorSlot fields at offsets 464 and 472. Those fields
are checked against the Memory directory before any payload pointer access.

Prepublication Actor rollback is synchronous and has no cleanup-ticket handoff.
The same bound worker CASes ALLOCATED, INITIALIZING or INITIALIZED to
ROLLING_BACK, applies the exact construction-specific initialized-prefix proof,
calls `drop_begin`,
scrubs `max(1,state_bytes)`, calls `drop_finish` and clears the allocation
record. Because this allocation has never migrated, crossed a domain, reached
another worker or acquired a remote lease, `drop_finish` must reclaim locally.
The construction owner then closes the unpublished zero-child/zero-pin domain;
only raw OK is legal. It clears authority then domain, scrubs union bytes
8..255 and publishes EMPTY at the same epoch before returning failure. A
direct spawn has not moved caller-owned `S`, so it returns the byte-identical
source. A supervisor-factory rollback retains its private factory owner until
the same proof completes. Any unexpected provider/close status is fatal with
the private row retained; REQUESTED is never published for an unpublished
Actor. A RESERVED row with no allocation may be scrubbed directly to EMPTY
only while both ActorSlot Memory-binding fields are still zero. If the
unpublished child domain was already opened, the same owner instead calls
`domain_close_v2` while RESERVED; only local raw OK with zero children, pins
and allocations is legal. It then clears authority before domain, scrubs union
bytes 8..255 and publishes EMPTY. No path publishes EMPTY while an allocation,
Memory-domain close, remote
reclamation or Task result obligation remains live.

For a supervisor-factory Actor, `factory_registry_id` is in
`0x1000..0x1fff`, `factory_digest` is nonzero and `call_sequence` is copied
from the owning `SupervisorRuntimeV1`. A direct Actor uses ID zero, an all-zero
factory digest and its nonzero `ActorSlot.created_sequence`. Direct
`actor_spawn` completes every fallible reservation before the nonfailing move
of caller-owned `S`, so a pre-commit failure returns the byte-identical source
owner required by TD-005-L. Before publication, the runtime writes the exact
allocation pointer to `typed_state_root` and descriptor to
`state_type_digest`; ActorSlot offset 152 remains zero. It then release-CASes
ACTOR_INITIALIZED to ACTOR_OWNED. Consumers derive the union only from the
ACTOR_TASK base and require handle, complete generation, variant, digest and
ActorSlot to agree before pointer access. Evidence may record a derived address
but runtime state never stores a duplicate union pointer.

Actor terminal cleanup closes every producer, acquire-validates ACTOR_OWNED
and invokes the compiler-generated direct drop coordinator. Its selected leaf
CASes to DROPPING, calls `drop_begin` with the exact allocation four-tuple,
drops initialized fields in reverse order, scrubs `max(1,state_bytes)`, calls
`drop_finish`, clears the allocation record and ActorSlot state aliases, and
recomputes the owner digest. It then release-publishes
DOMAIN_CLOSE_REQUESTED. The record is not reusable merely because the typed
state allocation is gone.

Task construction remains private in TASK_RESERVED and keeps the source payload
caller-owned. Its exact fallible order is: parent/process and class credit;
shared slot; runtime-root stack; unpublished Kernel ticket; Task-domain pair;
payload envelope; result envelope. It then fills both allocation records, the
payload/result descriptor digests and transfer-plan digest and release-
publishes TASK_BOTH_ALLOCATED. Only the following nonfailing move into the
payload envelope permits TASK_OWNED, membership LIVE, ticket publication and
Task-handle publication.

Any failure before TASK_BOTH_ALLOCATED rolls back in exact reverse ownership
order while still TASK_RESERVED: drop/scrub/finish and clear a result envelope
if present, then payload envelope if present; close the unpublished Task pair;
clear authority then domain; release ticket, stack, slot/class and parent
credits; scrub union bytes 8..255; publish EMPTY at the unchanged epoch. These
envelopes cannot be REMOTE_PENDING because no move, migration, publication or
foreign worker access is possible in construction; both `drop_finish` calls
and domain close must prove local OK. Any other raw status is fatal with the
private owner retained. Failure injection after ticket reservation, pair open
and each allocation must prove no membership, ticket cell or handle appeared
and the caller payload stayed byte-identical.

Payload and result envelopes are never transfer-plan entries: the generated
plan covers at most 256 distinct nested allocations and 8,388,608 logical
bytes. The result envelope stays allocated but uninitialized until terminal
finalization.

The scheduler-stack finalizer alone CASes TASK_OWNED to TASK_FINALIZING. It
constructs the result in the preallocated result envelope, reverse-drops and
scrubs the payload, calls `drop_finish` for the payload allocation, clears its
record, updates the ActorSlot root alias to the result allocation and writes a
fresh owner digest. Only then may it release-publish TASK_RESULT_OWNED and
completion RESULT_READY. A construction failure creates the generated typed
terminal error in the same envelope; it never exposes a partial result.

The irreversible join/drop owner CASes TASK_RESULT_OWNED to DROPPING only
after output span capacity, alignment, descriptor, nonalias and destination
budget have been preflighted. A zero-entry transfer plan skips the Memory move
provider. Join moves only the declared nested allocations, then copies the
result value; drop runs the generated reverse release plan. Both paths drop
and scrub the source result envelope, call `drop_finish`, clear the result
allocation and root aliases, recompute `owner_digest`, publish
DOMAIN_CLOSE_REQUESTED and only then release-publish completion CONSUMED. The
source result value may already have been returned while physical Task-domain
close remains pending; the slot and membership remain retained.

The unique authenticated cleanup owner handles physical close. Actor close is
owned by its CLEANUP_RUNNING worker. Task close is owned by the exact retained
structured-scope owner, which accepts only Task ordinal plus complete
generation, derives `record+640`, revalidates membership and ActorSlot, and
CASes DOMAIN_CLOSE_REQUESTED to DOMAIN_CLOSE_CLAIMED. It calls
`__tetra_memory_domain_close_v2` with the stored pair. Raw BUSY or
DOMAIN_NOT_EMPTY, including a still-live REMOTE_PENDING allocation, restores
REQUESTED without changing pair, digest or epoch and reschedules the existing
cleanup ticket. Raw OK first clears authority then domain in ActorSlot, scrubs
union bytes 8..255 and release-publishes EMPTY. Raw STALE_HANDLE is always
fatal: the unique CLAIMED close owner never issues a second call after OK, so
there is no reachable same-generation prior-OK retry to accept. Every other
raw code/detail, unrecognized status value or mixed-zero pair is likewise fatal
`exit_group(70)` with evidence retained. No
recoverable source result exists after CLAIMED. No raw pair appears in a
handle, membership, waiter, ticket, result or continuation. No second queue,
waiter, thread, ticket or provider symbol is introduced.

For Actor close, a retry keeps lifecycle CLEANUP_RUNNING, OWNED_REGIONS and
the unique cleanup ticket live; CLOSED is impossible before domain OK, pair
zero and union EMPTY. For Task close, Actor/Task parents use the owner-wide
`cleanup_pending.TASK_RESULT` scheduling hint; the coordinator uses
`ActorScopeOwnerV1.wake_reason_bits.TASK_DOMAIN_CLOSE`. An owner scans no more
than 64 retained Task memberships per turn from
`task_domain_cleanup_cursor`; it clears its hint only after a complete scan
proves no REQUESTED or CLAIMED obligation. Either hint prevents its owner from
parking but is never an individual Task authority. Membership
unlink independently requires EVENT_OBSERVED, CONSUMED, union EMPTY and the
domain CLOSED with pair zero. An unrelated pending Task cannot block a closed
Task's unlink or reuse.

No descriptor function pointer, TLS-derived domain, interior pointer, copied
owner or second drop authority exists. A failure after `drop_begin`, an
ambiguous initialized prefix, an owner-digest mismatch, whole-record scrub,
generation substitution or contradictory state calls `exit_group(70)`.

Linux-x64 representation is little-endian. Every root u64 is zero or an
8-aligned process-local pointer and is never serialized. `ready_ticket` is the
Kernel handle `generation:u32 << 32 | slot_plus_one:u32`; registry-name handle
uses the same encoding in a distinct type namespace.

`terminal_reason` is zero while no terminal intent exists, then exactly one of
NORMAL=1, ERROR=2, CANCELED=3, SHUTDOWN=4, SUPERVISOR_STOP=5, NODE_DOWN=6 or
RESOURCE_LIMIT=7; the first nonzero value is immutable. The eight
`resource_class_charges` has this immutable index/cap map: 0 STACK 512 MiB;
1 STATE_TASK_REGION 512 MiB; 2 USER_MAILBOX 256 MiB; 3 NETWORK_BROKER
256 MiB; 4 DEDUP 64 MiB; 5 SYSTEM_LANE 16 MiB; 6 BLOCKING_IO 256 MiB; and
7 REACTOR_PAYLOAD 64 MiB. Each value equals the governor's live charge for
that slot and is zero before publication and after final cleanup. Admission
CAS-reserves the parent aggregate before the child class; child failure rolls
the parent back. Release decrements child before parent. Every observable state
satisfies parent charge greater than or equal to the checked sum of children.

`cleanup_pending` is a closed bitset: USER_MAILBOX=1, SYSTEM_MAILBOX=2,
CHILDREN=4, LINKS=8, MONITORS=16, WATCHES=32, REACTOR=64, BLOCKING_IO=128,
OWNED_REGIONS=256, DEADLINE_TIMER=512 and TASK_RESULT=1024. A bit remains set
until its complete bounded class is empty; bits 11..63 are always zero.
Task terminal work does not add a `cleanup_pending` bit. Its sole locator is the
existing parent-owner `TaskCompletionIndexV1` bit for that Task slot, named
`TASK_WORK_PENDING` from first terminal work through structural event
observation. The same bit changes meaning with authenticated membership and
lifecycle state; it is never copied into ActorSlot.
`ready_queue_kind` is NONE=0, LOCAL=1 or GLOBAL=2. Publication sets one nonzero
kind with the unique ticket, and successful claim acquire-exchanges it to NONE.
Age is Actor-slot metadata, not a third queue or duplicate ticket;
`ready_age` saturates at 64. The closed transients are a RESERVING publisher
with reserved credit but no cell, and a CLAIMED consumer with kind NONE while
it still owns the consumed cell/credit and CAS-loops the QUEUED lifecycle.
Outside those transients, QUEUED names exactly one reserved, PUBLISHED or
CLAIMED activation plus its one credit/cell ownership. Any other
kind/ticket/QUEUED disagreement, or an unrecognized terminal, charge or cleanup
value, is fatal corruption before pointer access.

The following UTF-8 bytes, including the final LF and no CR, are the canonical
physical-ABI preimage. Decimal offsets and sizes have no leading zero:

```text
schema=tetra.actor.runtime.base-physical-abi.v1
target=linux-x64
target_id=1
endian=little
actor_language_source_sha256=0fd516062ea487887cfbf2e5482d90b27158c43478272b373cc4b391edb09bb9
actor_language_physical_sha256=a536a7feab89dfe02984051ad76ac15e546a69f6b219b919dc57c15bede5a211
scalar_physical_sha256=8211f85401d37de51375a81e1bfcd9b936f566b25660af352f804f1e8e234521
task_result_header_sha256=cb0820dcc35ca7e9dac240c189bdcf65296c137bcf2091bd97593e49636a021b
actor_entry_abi_sha256=3779b2d5506eec219ac5930b2e6c765efc60d8d56fd6589c12c429b58e32c7d6
execution_kernel_combined_sha256=65f45aa3bda51a9df3daa76d398e729e71acdab78cb5e35aa32c49986a09405c
memory_value_physical_sha256=ff8383db607e7469528706d73eff60f491ed13ad5f8a55cae3f9cdbb10ecb867
memory_callabi_sha256=b20981d996e1cae64c91e0fdb9a17f7aadcb07addae7e01eccc4990eaee9075e
memory_provider_full_sha256=c1841aee2c1ab03cfb9e1af55e57f3bef112595e056a305bac62dcad8edfd698
memory_domain_binding_sha256=6d939bb4dc0bd3e41fd4c0c9b8c28c21fa6d564f93f9c0f427c7d78750a9d3df
memory_typed_owner_directory_sha256=91baf082ea2cf652bf8bb26c8254469ea360f6afdddbe0498a1bfec2f1ff6ab0
actor_task_composite_layout_sha256=5ffd186a6b202c7de1b7792b340dfbabcc556d929c7a5b7d712f6f2b81f03461
actor_shadow_context_sidecar_sha256=89ca6d4fb28f06094bbe4d51ae0c21eed412d39953e4368e719189de1cbffba8
memory_domain_owner_layout_sha256=3fe03a53c2a723b5325b3a06b3ec963880cbd613974702bff9a159e406e8d42f
memory_allocator_authority_layout_sha256=c0f3f64bee3187b08918adfec21ffc12f3c069e8dbfcb96850a06fff6f53b273
memory_process_root_sha256=91990a71b1b9e50dcf6327ce5bd2e8372b8980236913d4b4af4cf0babc4ea54c
memory_kernel_companion_sha256=b2b37268d87a8bc0f9af0cf1624420a40edca650b3b8038e45f7f4ec38b590d9
object_contract_registry_schema_sha256=19949f8745317b4f996512c92198aa2b98c4260d51a1e9991927869877de5607
dependency_boundary|local_base_excludes_structured_factory_relations_distribution_and_final_union_values
actor_ref|size=16|align=8|kind=actor-ref-v2
actor_ref|0|actor_slot|u32
actor_ref|4|route_index|u32
actor_ref|8|actor_generation|u64
actor_ref|legacy_one_slot_accepted=false
actor_slot_projection|generated_from_TD_005_C_kind13|byte_mismatch_or_stale_digest_reject
actor_slot|size=512|align=64
actor_slot|0|generation|u64
actor_slot|8|lifecycle_word|atomic_u64
actor_slot|16|context_rsp|u64
actor_slot|24|stack_base|u64
actor_slot|32|stack_bytes|u64
actor_slot|40|typed_state_root|u64
actor_slot|48|state_type_digest|u8[32]
actor_slot|80|user_mailbox|u64
actor_slot|88|system_mailbox|u64
actor_slot|96|waiter_word|atomic_u64
actor_slot|104|scope_owner_root|u64
actor_slot|112|supervision_root|u64
actor_slot|120|links_root|u64
actor_slot|128|monitors_root|u64
actor_slot|136|watches_root|u64
actor_slot|144|reactor_ops_root|u64
actor_slot|152|owned_regions_reserved_zero|u64=0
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
actor_slot|220|mailbox_count_reserved_zero|u8[12]
actor_slot|232|link_count|u32
actor_slot|236|monitor_count|u32
actor_slot|240|watch_count|u32
actor_slot|244|structured_child_count_reserved_zero|u32
actor_slot|248|reactor_count|u32
actor_slot|252|blocking_count|u32
actor_slot|256|safe_point_count|u64
actor_slot|264|dispatch_count|u64
actor_slot|272|last_run_sequence|u64
actor_slot|280|slot_flags|u64
actor_slot|288|resource_class_charges|u64[8]
actor_slot|352|cleanup_pending|atomic_u64
actor_slot|360|completion_word|atomic_u64
actor_slot|368|node_epoch|u64
actor_slot|376|created_sequence|u64
actor_slot|384|trace_id|u8[16]
actor_slot|400|actor_type_digest|u8[32]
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
actor_wait_target|size=32|align=8|embedded_at=480
actor_wait_target|unbound=all_zero
actor_wait_target|MAILBOX=all_zero
actor_wait_target|TASK_JOIN=target_Task_slot_generation_join_generation_completion_epoch
actor_wait_target|TASK_SCOPE=owner_major_scope_row_ordinal_generation_waiter_generation_scope_epoch
actor_wait_target|kind_byte_equals_waiter_kind|payload_never_second_wait_authority
memory_domain|ActorSlot_ACTOR=direct_PROCESS_child|budget=8650752|typed_state_max=8388608|user_payload_max=262144
memory_domain|ActorSlot_TASK=direct_PROCESS_child|budget=16777216|payload_max=8388608|result_max=8388608
memory_charge|Actor_or_Task_Kernel_stack_ticket_waiter_component_system_cells_events=ACTOR_RUNTIME_root_not_slot_pair
namespace|Kernel_ActorDomain_is_ExecDomain|ActorSlot_memory_domain_handle_is_MemoryDomain|numeric_substitution_forbidden
actor_task_composite_projection|generated_from_TD_005_C_kind13|sole_physical_layout_authority=TD_005_C
actor_task_mapping|bytes=3670016|records=4096|record_bytes=896|align=64|process_lifetime
actor_task_record|0|ActorSlotV1|bytes512
actor_task_record|512|TaskJoinWaiterV1|bytes128
actor_task_record|640|ActorTaskOwnedRegionV1|bytes256
actor_task_record|derive=base_plus_checked_ordinal_times896|waiter_plus512|owned_plus640
actor_task_record|ActorSlot_size512_not_array_stride|legacy_stride512_reject
actor_task_record|components_independent_lifecycle|whole_record_copy_CAS_zero_scrub_forbidden
actor_task_record|join_generation_persists_across_incarnations|owned_bytes8_to255_scrub
actor_task_mapping_charge|ActorSlot2097152_plus_TaskJoinWaiter524288=ACTOR_RUNTIME_root
actor_task_mapping_charge|owned_region_union1048576=STATE_TASK_REGION
actor_shadow_sidecar|bytes=262144|rows=4096|row_bytes=64|align=64|ACTOR_RUNTIME_root
actor_shadow_sidecar|slot_generation@0|map_instance_generation@8|context_generation@16|shadow_base@24|shadow_extent@32|saved_ssp@40|restore_token_addr@48|state_flags@56
actor_shadow_sidecar|FREE0_PREPARING1_TOKEN_READY2_ACTIVE_NO_TOKEN3_CLOSING4_CLOSED5|high_bits_zero
actor_shadow_sidecar|index=checked_authenticated_composite_ordinal|offset152_remains_zero|stored_pointer_scan_TLS_second_table_forbidden
actor_shadow_sidecar|TOKEN_READY=extent65536_saved_ssp_aligned_restore_token_saved_ssp_minus8_word_saved_ssp_or1_bit1zero|ACTIVE_NO_TOKEN=token0_hardware_ssp_in_range
owned_region|size=256|align=64|index=authenticated_ActorSlot_ordinal
owned_region|0|control|atomic_u64
owned_region|8|Actor_actor_generation_or_Task_task_generation|u64
owned_region|16|Actor_actor_ref_or_Task_task_handle|bytes16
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
owned_region_control|state_bits=0..7|epoch_bits=8..63|nonzero_nonwrapping
owned_region_state|EMPTY=0|ACTOR_RESERVED=1|ACTOR_ALLOCATED=2
owned_region_state|ACTOR_INITIALIZING=3|ACTOR_INITIALIZED=4|ACTOR_OWNED=5
owned_region_state|TASK_RESERVED=6|TASK_BOTH_ALLOCATED=7|TASK_OWNED=8
owned_region_state|TASK_FINALIZING=9|TASK_RESULT_OWNED=10|DROPPING=11
owned_region_state|ROLLING_BACK=12|DOMAIN_CLOSE_REQUESTED=13
owned_region_state|DOMAIN_CLOSE_CLAIMED=14|RETIRED=15
owned_region_epoch|EMPTYe_to_variant_RESERVEDeplus1|max56_RETIRED_and_slot_retires
owned_region_variant|Actor_slot_flags0|Task_slot_flags1|wrong_variant_state_fatal70
owned_region_EMPTY|bytes8_to255_zero|no_live_allocation_pair_close_or_result
owned_region_actor_digest|domain=tetra.actor.actor-owned-region.v1_NUL
owned_region_actor_digest|row256_control_zero_owner_digest192_zero
owned_region_task_digest|domain=tetra.actor.task-owned-region.v1_NUL
owned_region_task_digest|row256_control_zero_owner_digest224_zero
owned_region_digest|covers_allocation_records|exclusive_mutator_recomputes_before_publish
owned_region_binding|derive_only_base_ordinal_stride_plus640|stored_or_caller_pointer_forbidden
owned_region_binding|full_handle_generation_variant_digest_pair_and_ActorSlot_exact
owned_region_actor_publish|ACTOR_INITIALIZED_to_ACTOR_OWNED_then_ActorRef
owned_region_actor_rollback|pair_zero_RESERVED_direct_scrub_EMPTY|live_pair_no_allocation_RESERVED_domain_close_local_OK_clear_pair_scrub_EMPTY
owned_region_actor_rollback|allocated_prepublication_to_ROLLING_BACK_exact_once_prefix_proof_local_drop_domain_OK_EMPTY
owned_region_task_reserve|credit_slot_stack_ticket_pair_payload_then_result
owned_region_task_rollback|result_then_payload_pair_ticket_stack_credit_slot_reverse
owned_region_task_rollback|same_worker_no_move_no_remote|drop_and_close_raw_OK_only
owned_region_task_publish|TASK_BOTH_ALLOCATED_nofail_payload_move_TASK_OWNED_then_handle
owned_region_task_finalize|TASK_OWNED_to_TASK_FINALIZING_drop_payload
owned_region_task_finalize|construct_result_recompute_digest_TASK_RESULT_OWNED
owned_region_task_consume|preflight_then_DROPPING_nested_move_or_drop_envelope
owned_region_task_consume|clear_result_recompute_REQUESTED_then_completion_CONSUMED
owned_region_close|REQUESTED_to_CLAIMED_unique_authenticated_cleanup_owner
owned_region_close|BUSY_or_DOMAIN_NOT_EMPTY_to_REQUESTED_pair_digest_epoch_unchanged
owned_region_close|OK_clear_authority_then_domain_scrub_bytes8_to255_EMPTY
owned_region_close|STALE_always_fatal70_no_second_call_after_OK|other_or_mixed_fatal70
owned_region_close|Task_hint_ownerwide_not_authority|scan64|no_new_queue_waiter_thread
terminal_reason|NONE=0|NORMAL=1|ERROR=2|CANCELED=3|SHUTDOWN=4|SUPERVISOR_STOP=5|NODE_DOWN=6|RESOURCE_LIMIT=7
resource_charge_index|0=STACK|1=STATE_TASK_REGION|2=USER_MAILBOX|3=NETWORK_BROKER|4=DEDUP|5=SYSTEM_LANE|6=BLOCKING_IO|7=REACTOR_PAYLOAD
resource_charge_cap|STACK=536870912|STATE_TASK_REGION=536870912|USER_MAILBOX=268435456|NETWORK_BROKER=268435456|DEDUP=67108864|SYSTEM_LANE=16777216|BLOCKING_IO=268435456|REACTOR_PAYLOAD=67108864
state_task_fixed_charge|relation_metadata=67108864|owned_region_union=1048576
state_task_fixed_charge|structured_scope_mapping=46153728
state_task_fixed_charge|fixed_total=114311168|dynamic_available=422559744
state_task_subledger_order|relation_then_owned_region_union_then_scope_before_publication
state_task_subledger_rollback|scope_then_owned_region_union_then_relation|release_reverse
scope_metadata_charge|inside_STATE_TASK_REGION_index1|no_ninth_charge_index
structured_scope|sole_layout_and_state_authority=actor_structured_scope_v1
structured_scope|owner_major_scope_rows=131104|rows_per_owner=32|owners=4097
structured_scope|flattened_row_ordinal_addressing_only|owner_bits_fixed|no_shared_pool_free_list_cross_owner_allocation_or_reassignment
structured_scope|Kernel_bindings_and_deadline_mapping_charged_to_execution_root
deadline_consumer|one_KernelDeadlineOwnerNodeV1_per4097_owner|bind_before_execution_identity|no_scope_or_waiter_pointer_in_Kernel
deadline_consumer|candidate_set_scope32_plus_exactly_one_active_wait|max33|equal_child_stop_then_scope_index_then_other_wait
deadline_consumer|CPU_inactive_lane_release_publish_dirty_fetch_or_zero_to_one_wake|reactor_one_selected_fetch_and_apply64_double_read_sole_heap_timerfd
deadline_consumer|ready_returned_old_fetch_and_winner_only|exact_owner_READY_to_CLAIMED_rescan_first_cause|CONSUMED_then_CONSUMED_ACK_then_next_minimum
deadline_consumer|separate_apply64_fire64_due_first|dirty_or_due_forbids_epoll|max65_productive_fire_quanta
deadline_consumer|reactor_exact_FIRED_ACK_clear_then_next_generation_EMPTY_or_RETIRED|QUIESCING_reactor_to_QUIESCED_then_ACK_final_writes
deadline_consumer|request_MAX_final_disarm_only|completion_final_ACK_to_RETIRED|node_epoch_RETIRED_after_QUIESCED
resource_charge_order|admit_parent_then_child_rollback_parent_on_child_failure|release_child_then_parent|parent_ge_checked_sum_children
cleanup_order|close_admission;cancel_children;close_relations;drain_async_io_with_pins;drop_system_lane;drop_user_mailbox;drop_state_regions_domain;release_name;unmap_stack_last
cleanup_pending|USER_MAILBOX=1|SYSTEM_MAILBOX=2|CHILDREN=4|LINKS=8|MONITORS=16|WATCHES=32|REACTOR=64|BLOCKING_IO=128|OWNED_REGIONS=256|DEADLINE_TIMER=512|TASK_RESULT=1024
ready_queue_kind|NONE=0|LOCAL=1|GLOBAL=2
ready_queue_storage|LOCAL=bound_worker_chase_lev_1024|GLOBAL=sequence_ring_4096|no_aged_queue
ready_queue_publish|external_GLOBAL|reschedule_LOCAL_else_GLOBAL|reserve_credit_then_ticket_RESERVING_then_kind_then_lifecycle_then_ticket_and_one_cell
ready_queue_claim|pop_steal_or_dequeue_one_cell_then_ticket_CLAIMED_then_kind_NONE|never_republish
ready_age|max=64|saturating=true
context_frame|size=48|align=8
context_frame|0|r14|u64
context_frame|8|r13|u64
context_frame|16|r12|u64
context_frame|24|rbp|u64
context_frame|32|rbx|u64
context_frame|40|resume_rip|u64
entry_discriminator|fresh=context_rsp0_context_generation0_dispatch_count_equals_restart_count
entry_discriminator|resume=context_rsp_nonzero_context_generation_nonzero_dispatch_count_equals_restart_count_plus1
entry_discriminator|replacement=fresh_slot_generation_fresh_sidecar_map_generation_inherited_nonwrapping_restart_ordinal
entry_discriminator|same_incarnation_restart_or_live_context_reset=forbidden
shadow_pivot|only_worker_scheduler_to_Actor_or_Actor_to_worker_scheduler
shadow_pivot|Actor_to_Actor_cross_worker_scheduler_token_second_table=forbidden
shadow_pivot|acquire_exact_slot_map_context_range_token_then_ACTIVE_NO_TOKEN_CAS_then_adjacent_RSTORSSP_SAVEPREVSSP_then_normal_RSP_switch
shadow_handoff|normal_RSP_and_shadow_SSP_same_context_generation|lifecycle_release_is_publication_barrier|wrap_fatal
mailbox_ring|size=64|align=64
mailbox_ring|0|enqueue_position|atomic_u64
mailbox_ring|8|dequeue_position|u64
mailbox_ring|16|reservation_word|atomic_u64
mailbox_ring|24|reserved_zero0|u64
mailbox_ring|32|capacity|u32
mailbox_ring|36|mask|u32
mailbox_ring|40|cells|u64
mailbox_ring|48|generation|u64
mailbox_ring|56|reserved_zero|u64
mailbox_cell|size=16|align=16
mailbox_cell|0|sequence|atomic_u64
mailbox_cell|8|node|u64
mailbox_publish_order|reserve_counts;allocate_node;CAS_reserve_exact_position_with_capacity_guard;owner_commit;publish_cell;notify;release_producer
mailbox_position_guard|p_le_UINT64_MAX_minus_capacity|capacity_user_256_system_512
mailbox_consume_order|acquire_cell;MOVE_or_DROP;clear_node;release_cell_p_plus_capacity;release_message_and_byte_credits
message_node|size=128|align=16
message_node|0|abi_version|u32=1
message_node|4|struct_bytes|u32=128
message_node|8|type_digest|u8[32]
message_node|40|payload_bytes|u32
message_node|44|payload_units_16|u32
message_node|48|flags|u32
message_node|52|reserved_zero|u32
message_node|56|sender_ref_slot0|u64
message_node|64|sender_generation|u64
message_node|72|destination_generation|u64
message_node|80|ownership_descriptor_digest|u8[32]
message_node|112|payload_ptr|u64
message_node|120|allocation_bytes|u64
message_node|flags|COPY=1|MOVE=2|SYSTEM=4|REMOTE=8
ready_ticket|size=8|align=8
ready_ticket|0|slot_plus_one|u32
ready_ticket|4|generation|u32
activation_descriptor|size=64|align=16
activation_descriptor|0|abi_version|u32=1
activation_descriptor|4|struct_bytes|u32=64
activation_descriptor|8|actor_slot_ptr|u64
activation_descriptor|16|actor_generation|u64
activation_descriptor|24|preclaim_activation_generation|u64_low48_high16_zero
activation_descriptor|32|kernel_ticket_handle|u64
activation_descriptor|40|actor_ref_slot0|u64
activation_descriptor|48|flags|u32
activation_descriptor|52|program_entry_id|u32_range0x1000_to0x1fff
activation_descriptor|56|descriptor_generation|u64
activation_descriptor|flags|TURN=1|CLEANUP=2|SYSTEM=4
activation_descriptor|allowed_flag_words|TURN|TURN_SYSTEM|CLEANUP_SYSTEM
activation_descriptor|generation_binding|kernel_ticket_handle_generation_equals_zero_extended_descriptor_generation;KernelTicket.owner_generation_equals_full_ActorSlot_generation;preclaim_generation_equals_lifecycle_low48
activation_descriptor|program_binding|descriptor_entry_id_equals_slot_entry_id_equals_P61_row_id|slot_actor_type_digest_equals_row_digest|kind_operation_match
activation_descriptor|claim_loop|while_CLAIMED_reload_same_slot_and_activation_generation_and_full_word_CAS_until_one_closed_transition_wins|CAS_loss_to_close_cancel_shutdown_retries|generation_or_kind_or_missing_QUEUED_is_CORRUPT_no_recycle
activation_descriptor|claim_normal|TURN_and_no_terminal_intent:SCHEDULED_g_to_RUNNING_g_plus_1
activation_descriptor|claim_terminal_actor|Actor_TURN_and_CANCEL_TERMINAL_OWED:SCHEDULED_g_to_CLEANUP_RUNNING_g_plus_1_set_CLEANUP_STARTED_no_frame_read
activation_descriptor|claim_terminal_task|Task_TURN_terminal:build_validate_candidate_cache_parent_close_cause_OR_Task_bit_then_SCHEDULED_QUEUED_g_to_RELEASING_worker_g_plus1|release_cell_credit|CLAIMED_tg_to_DORMANT_tg_plus1|ready_ticket_update|clear_WorkerLocal|one_cached_RELEASING_to_READY_CAS|post_READY_cached_wake_only
activation_descriptor|claim_cleanup|Actor_only_CLEANUP_SYSTEM:CLEANUP_SCHEDULED_g_to_CLEANUP_RUNNING_g_plus_1_set_CLEANUP_STARTED
cluster_id|size=16|encoding=rfc9562-uuidv4-network-order
cluster_id|san_text=lowercase-hyphenated-36
lifecycle|state|bits=0..3
lifecycle|queued|bit=4
lifecycle|pending|bit=5
lifecycle|cancel|bit=6
lifecycle|terminal_owed|bit=7
lifecycle|cleanup_started|bit=8
lifecycle|worker_id|bits=9..15
lifecycle|activation_generation|bits=16..63
lifecycle|worker_owner|RUNNING_or_CLEANUP_RUNNING_or_TASK_FINALIZING_or_TASK_FINALIZE_RELEASING=1..64|all_other_zero|TASK_FINALIZE_READY_worker0|TASK_FINALIZING_exact_scope_owner_scheduler_stack|RELEASING_exact_publisher_tail
lifecycle_state|FREE=0|INITIALIZING=1|READY=2|SCHEDULED=3|RUNNING=4|WAITING=5|CLEANUP_SCHEDULED=6|CLEANUP_RUNNING=7|CLOSED=8|RETIRED=9|TASK_FINALIZING=10|TASK_FINALIZE_READY=11|TASK_FINALIZE_RELEASING=12|13_to15_reserved
lifecycle_task_handoff|candidate_durable|Task_bit_and_cause_closed_before_RELEASING|RELEASING_final_payload_membership_owned_access
lifecycle_task_handoff|natural_RUNNING_p_g_to_RELEASING_p_g|max3_reauthenticated_flag_losses|clear_WorkerLocal_then_one_cached_RELEASING_to_READY|post_READY_cached_wake_only
lifecycle_task_preexecution|SCHEDULED_QUEUED_g_to_RELEASING_p_g_plus1|max2_reauthenticated_flag_losses|release_cell_credit|ticket_CLAIMED_tg_to_DORMANT_tg_plus1|ready_ticket_update|clear_WorkerLocal|one_cached_RELEASING_to_READY|post_READY_cached_wake_only
lifecycle_task_owner_claim|only_after_membership_LIVE_CAUSE_PUBLISHING0_to_TERMINAL_PUBLISHING|then_same_nosafepoint_READY_g_to_FINALIZING_owner_g_plus1|full_auth_after
lifecycle_task_generation|natural_requires_g_le_2pow48_minus2|preexecution_requires_g_le_2pow48_minus3|READY_never_max|owner_claim_increment_reserved
lifecycle_task_forbidden|no_direct_RUNNING_or_SCHEDULED_to_READY_or_FINALIZING|no_help_or_migration_in_RELEASING|worker_death_before_or_after_READY_fatal_state_retained|states13_to15_corrupt
actor_completion|state|bits=0..1|PENDING=0|COMPLETE=1
actor_completion|reserved_zero|bits=2..7
actor_completion|epoch|bits=8..63|nonzero_nonwrapping
task_completion|state_bits=0..2|EMPTY=0|BUILDING=1|RESULT_READY=2
task_completion|state_bits=0..2|JOIN_CLAIMED=3|CONSUMED=4
task_completion|state_bits=0..2|TRANSFER_PREPARING=5|DROP_CLAIMED=6|value7_CORRUPT
task_completion|wait_bits=3..5|IDLE=0|ARMING=1|PARKED=2|NOTIFIED=3
task_completion|wait_bits=3..5|TIMED_OUT=4|CANCELED=5|SNAPSHOTTING=6|CLEARING=7
task_completion|reserved_zero_bits=6..7|epoch_bits=8..63_nonzero_nonwrapping
task_completion|state_and_wait_axes_share_one_full_word_CAS_authority
task_completion|result_publisher_preserves_every_wait_state_including_CLEARING
task_completion|recoverable_transfer_only_RESULT_READY_to_TRANSFER_PREPARING_to_RESULT_READY
task_completion|irreversible_join_RESULT_READY_to_JOIN_CLAIMED_to_CONSUMED
task_completion|irreversible_drop_RESULT_READY_to_DROP_CLAIMED_to_CONSUMED
task_completion|Task_stack_handoff_only_never_claims_BUILDING
task_completion|membership_TERMINAL_PUBLISHING_freezes_cause_before_BUILDING
task_completion|TERMINAL_PUBLISHING_plus_EMPTY_legal|LIVE_plus_BUILDING_CORRUPT
task_completion|after_membership_freeze_no_safe_point_allocation_failure_or_rollback
task_completion|exact_scope_owner_claims_membership_TERMINAL_PUBLISHING_before_lifecycle_FINALIZING|lifecycle_failure_fatal_no_LIVE_rollback
task_completion|then_owned_region_BUILDING_event_result_and_lifecycle_CLOSED_last
task_completion|TASK_WORK_PENDING_is_existing_parent_completion_index_bit|LIVE_terminal_work_RELEASING_READY_finalize_EVENT_READY_structural_event|one_monotone_bit
task_completion|cause_winner_LIVE_cause0_CAUSE_PUBLISHING0_to_LIVE_selected_cause_CAUSE_PUBLISHING1_acq_rel_preserve_mode_result_epoch
task_completion|CAUSE_PUBLISHING1_blocks_finalizer_leave_LIVE|winner_release_OR_Task_bit_then_release_clear_flag_then_unconditional_wake
task_completion|duplicate_or_loser_never_writes_Task_bit|publisher_role_and_cause_winner_are_only_possible_OR_roles|old_one_requires_cross_role_same_generation_witness
task_completion|publisher_completes_last_OR_before_RELEASING|cause_winner_completes_OR_before_lease_clear|zero_Task_bit_access_after_READY
task_completion|successful_READY_unconditional_cached_post_wake|cause_lease_clear_unconditional_wake|owner_scan_stale_generation_leaves_bit_count_and_fail_stops
task_completion_scan|cause0_or_CAUSE_PUBLISHING1_leaves_RUNNING_SCHEDULED_WAITING|nonzero_cause_clear_flag_state_specific_action
task_completion_scan|CANCEL_TERMINAL_bridge_acquire_waiter_auth_kind_target_recheck|RUNNING_ARMING_or_PARKED_to_NOTIFIED_then_same_worker_g_set_CANCEL_TERMINAL_PENDING_no_ticket
task_completion_scan|SCHEDULED_QUEUED_set_CANCEL_TERMINAL_preserve_existing_ticket_waiter|CLAIMED_consumer_mandatory_reload
task_completion_scan|WAITING_reserve_DORMANT_ticket_credit_auth_PARKED_target_then_PARKED_to_NOTIFIED_or_accept_NOTIFIED|same_g_SCHEDULED_QUEUED_CANCEL_TERMINAL_publish_one_TURN
task_completion_scan|WAITING_CAS_change_retry_same_reservation_if_still_WAITING_else_rollback_reauth|ticket_loser_sets_flags_unique_publisher_reload|no_waiter_behind_turn
task_completion_scan|RUNNING_SCHEDULED_WAITING_RELEASING_leave|READY_requires_bit_cause_lease0_ticket_DORMANT_then_owner_claim|FINALIZING_leave|other_CORRUPT|CLAIMED_consumer_reload_closes_race
task_completion|exact_finalizer_count_increment_immediately_before_EVENT_READY|EVENT_CONSUMING_returned_old_bit1_winner_only_clears_and_decrements
task_completion|cancel_deadline_shutdown_only_first_cause_Task_work_bit_existing_owner_wake|never_publish_RELEASING_or_READY_or_read_TaskJoinWaiter_or_write_result_lifecycle
task_completion|owner_only_consumes_plain_scope_counters_under_EVENT_CONSUMING
task_completion|reuse_requires_CONSUMED_membership_EMPTY_event_bit_zero_domain_CLOSED
actor_slot_waiter|state_bits=0..1|IDLE=0|ARMING=1|PARKED=2|NOTIFIED=3
actor_slot_waiter|kind_bits=2..3|NONE=0|MAILBOX=1|TASK_JOIN=2|TASK_SCOPE=3
actor_slot_waiter|generation_bits=4..63|nonzero_nonwrapping
actor_slot_waiter|IDLE_requires_NONE|bound_states_require_exact_nonzero_generation
actor_slot_waiter|owner_fills_target_before_arm_and_clears_after_same_generation_IDLE
actor_slot_waiter|scheduler_and_waker_recheck_full_word_after_target_acquire
actor_slot_waiter|DEADLINE_CANCEL_TERMINAL_compatible_with_every_kind
actor_slot_waiter|user_mail_wakes_MAILBOX_only|otherwise_sets_deferred_user_mail
actor_slot_waiter|task_event_wakes_exact_TASK_JOIN_target_only
actor_slot_waiter|scope_event_wakes_exact_TASK_SCOPE_target_only
actor_slot_waiter|one_waiter_one_Kernel_WAIT_ticket_no_WAIT_SCOPE_action
task_join_waiter_component|count=4096|index=target_Task_slot
task_join_waiter_component|record_stride=896|component_offset=512|size=128|align=64
task_join_waiter_component|one_ACTOR_TASK_mapping|separate_mapping=false
task_join_waiter|0|join_generation|atomic_u64
task_join_waiter|8|task_slot_ptr|u64
task_join_waiter|16|task_generation|u64
task_join_waiter|24|completion_epoch|u64
task_join_waiter|32|deadline_ns|u64
task_join_waiter|40|owner_actor_slot_ptr|u64
task_join_waiter|48|owner_actor_generation|u64
task_join_waiter|56|owner_worker_handle|u64
task_join_waiter|64|result_ptr|u64
task_join_waiter|72|result_bytes|u64
task_join_waiter|80|reserved_zero|u8[48]
task_join_waiter|idle=join_generation_persists_offsets8_to127_zero
terminal_actor_task_mapping|all_4096_records_scanned_after_semantic_joins_and_before_PROT_READ|whole_mapping_digest_after_PROT_READ|no_whole_record_zero_copy_or_compare
terminal_actor_shadow_mapping|all_4096_rows_scanned_after_terminal_pivots_before_PROT_READ|whole_mapping_digest_after_PROT_READ|bind_base_extent_map_instance_and_sidecar_layout_digest
terminal_actor_shadow_row|state_FREE_or_CLOSED|slot_generation_and_map_instance_generation_retained_nonzero|context_generation0|base_extent_saved_ssp_token_zero
terminal_actor_shadow_row|no_hardware_ssp_in_any_range|no_PREPARING_TOKEN_READY_ACTIVE_NO_TOKEN_or_CLOSING|one_mapping_one_unmap_external_plan
terminal_actor_slot|generation_u64_nonzero@0|lifecycle_state_FREE_or_RETIRED@8|queued_pending_cancel_terminal_owed_cleanup_started_and_worker_id_zero|activation_generation_retained_nonzero
terminal_actor_slot|waiter_IDLENONE_low4_zero_generation_retained@96|completion_low8_zero_epoch_retained@360|bytes16_to95_zero|bytes104_to359_zero|bytes368_to511_zero_including_slot_flags_charges_roots_counts_tickets_descriptors_ready_sequence_context_generation_cleanup_epoch_Memory_pair_and_wait_target
terminal_actor_slot|ready_sequence_context_generation_cleanup_epoch_are_per_incarnation_and_must_be_zero|no_stale_descriptor_ticket_route_scope_relation_mailbox_stack_state_or_charge
terminal_task_join_waiter|join_generation_nonzero_retained_generation1_if_never_armed|bytes8_to127_zero|foreign_finalizer_never_reads_component
terminal_owned_region|EMPTY_with_epoch_zero_only_if_never_reserved_or_retained_nonzero_else_RETIRED_at_max_epoch|bytes8_to255_zero|no_allocation_result_pair_or_close_obligation
terminal_actor_task_counts|live0|pending0|nonzero_Memory_pairs0|Kernel_tickets0|scope_deadline_bindings0|child_receipts_exact_six
task_join_waiter|bootstrap_all4096_generation1_bytes8_to127_zero|zero_CORRUPT|first_arm_generation2
task_join_waiter|arm=completion_wait_IDLE_to_ARMING_full_word_CAS_before_any_component_or_target_write|then_checked_increment_component_generation_fill_both_payloads_release_recheck
task_join_waiter|cleanup=strong_fullword_ARMING_or_NOTIFIED_or_TIMED_OUT_or_CANCELED_to_CLEARING_CAS_sole_writer|PARKED_SNAPSHOTTING_forbidden|loser_no_write
task_join_waiter|cleanup_winner_normalize_exact_Actor_waiter_then_commit_outcome_clear_target_zero_bytes8_to127_then_release_CLEARING_to_IDLE_last|no_post_IDLE_write
task_join_waiter|CLEARING_final_CAS_compatible_result_whitelist_EMPTY_to_BUILDING_to_RESULT_READY_only|max2_compatible_CAS_losses|max3_cleanup_CAS_attempts|skip_rollback_transfer_join_drop_third_loss_wait_epoch_or_reserved_change_CORRUPT
task_join_waiter|foreign_finalizer_timer_cancel_never_read_or_dereference_component
task_join_waiter|producer_reads_only_authenticated_membership_and_ActorWaitTarget
task_join_waiter|resumed_owner_or_authenticated_scheduler_sole_payload_reader_clearer
task_join_waiter|PARKED_to_SNAPSHOTTING_then_NOTIFIED_and_exact_owner_wake
task_join_waiter|timeout_or_cancel_winner_owns_matching_generation_transition
task_join_waiter|current_generation1_to_UINT64_MAX_minus2_recoverable_timed_arm_admissible|at_MAX_minus1_nonterminal_timed_arm_reject_before_ARMING_bytes_unchanged
task_join_waiter|UINT64_MAX_reserved_one_non_timeout_terminal_blocking_wait|MAX_nonterminal_or_same_Task_return_CORRUPT|BUSY_BUDGET_transfer_retry_never_rearms
task_join_waiter|persistent_MAX_minus1_bound_to_current_Task_no_successor_reuse|retire_after_current_Task_teardown_and_obligations|generation_never_wrap_decrement_reuse
activation_ticket_state|UNBOUND=0|DORMANT=1|RESERVING=2|PUBLISHED=3|CLAIMED=4|RETIRED=5|BINDING=6|UNBINDING=7
activation_ticket_generation|bits=32|first=1|terminal_reserve_first=0xffe00000|last=0xffffffff|terminal_reserve_count=2097152
activation_ticket_terminal_rule|generation_lt_0xffe00000=ordinary_or_terminal|generation_ge_0xffe00000=terminal_only_RESOURCE_LIMIT
terminal_cleanup_quantum|exactly_min_1024_remaining_records_in_first_nonwaiting_class|no_early_requeue_or_safe_point|waiting_stays_unqueued
terminal_cleanup_record_bound|parent_bytes=1073741824|min_charge_bytes=1|max_records=1073741824|records_per_activation=1024|max_activations=1048576
terminal_cleanup_count_cap|children=4095|links=32|monitors=128|node_watches=32|user_mailbox=256|system_mailbox=512
terminal_cleanup_count_cap|reactor_ops=8|blocking_ops=32|delivery_streams=64|inflight_delivery_rows=4096|dedup_rows_per_actor=262144|filesystem_watches=8192
terminal_cleanup_count_cap|cleanup_classes=11|registry_name=1|deadline_timer=1|task_result=1|sum=279605
terminal_cleanup_bound|derived_required=1328181|watchdog=1400000|watchdog_slack=71819|reserved=2097152|reserve_headroom=697152|live_at_watchdog_is_CORRUPT_exit_group_70
terminal_ticket_retire|closed_Actor_or_consumed_Task_in_reserve:DORMANT_g_to_UNBINDING_g_to_RETIRED_g|never_reuse
slot_flags|TASK=1
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=d6a3b74c20b7ce2c405edee2e3632deac2801223fb928e0802651965dd4755b2
payload_sha256=39bb0d75e6a7b5ae7f2df6a373fc0ede999636e15186af2698d55522f15bbc37
-->

`actor_runtime_base_physical_abi_sha256` is
`39bb0d75e6a7b5ae7f2df6a373fc0ede999636e15186af2698d55522f15bbc37`. Every
runtime implementation object that owns this intermediate base carries an
80-byte little-endian `.note.tetra.actor.base.v1`: version u32 at 0, note size u32 at 4,
Linux-x64 target ID u32 at 8, zero u32 at 12, this digest at 16 and the exact
Execution Kernel combined-contract digest
`65f45aa3bda51a9df3daa76d398e729e71acdab78cb5e35aa32c49986a09405c`
at 48. The linker rejects a missing,
duplicate or mismatched note with `actor_runtime_v1_stale_object_rebuild` before
reading any Actor descriptor. Startup repeats the comparison before registry or
slot access. Program objects bind kind 32 and the final local-integrated note
defined by TD-005-I; the generated program descriptor-registry digest consumes this
physical digest and every actor-type descriptor digest.

State values are FREE=0, INITIALIZING=1, READY=2, SCHEDULED=3, RUNNING=4,
WAITING=5, CLEANUP_SCHEDULED=6, CLEANUP_RUNNING=7, CLOSED=8, RETIRED=9,
TASK_FINALIZING=10, TASK_FINALIZE_READY=11 and Task-only
TASK_FINALIZE_RELEASING=12. States 13 through 15 remain reserved.
RELEASING names the exact old worker's nonmigratable publisher-tail lease;
READY is the sole atomic proof that the Task stack no longer executes and all
lane-specific WorkerLocal, cell, credit and ticket authority was released.
READY has worker ID zero. TASK_FINALIZING is legal only after the exact scope
owner first claims membership and then CASes READY on its owner worker.
The lifecycle word stores state in bits 0..3; QUEUED, PENDING, CANCEL,
TERMINAL_OWED and CLEANUP_STARTED in bits 4..8; physical running worker ID in
bits 9..15; and a nonzero nonwrapping 48-bit activation generation in bits
16..63. Worker ID is 1..64 only in RUNNING, CLEANUP_RUNNING or
TASK_FINALIZING; the last is Task-only and names its exact scope-owner
scheduler-stack finalizer. TASK_FINALIZE_READY requires worker ID zero. QUEUED is set
only in SCHEDULED or CLEANUP_SCHEDULED and means exactly one reserved or
published Kernel ticket. CLEANUP_STARTED is set only in CLEANUP_RUNNING.
PENDING records work arriving during RUNNING and never creates a second ticket.
For a natural Task handoff, the complete source word is RUNNING(p,g).
After candidate, first-cause and Task-bit publication, the same worker strong-
CASes it to RELEASING(p,g), preserving CANCEL, clearing QUEUED, PENDING and
CLEANUP_STARTED, and setting TERMINAL_OWED. At most three reauthenticated
flag-only losses are legal before that CAS: PENDING, CANCEL and TERMINAL_OWED
zero-to-one. After success, only the closed publisher-tail whitelist is
accessible. The worker clears its handoff and `current_actor`, then performs
one nonretrying acq_rel CAS through the cached lifecycle atomic from exact
RELEASING(p,g) to READY(worker0,g). Any mismatch is fatal.

For a claimed pre-entry terminal TURN, the complete source is
SCHEDULED+QUEUED(g). The physical consumer p first closes candidate, cause and
Task-bit publication, then strong-CASes to RELEASING(p,g+1). At most two
reauthenticated flag-only losses are legal: CANCEL and TERMINAL_OWED. It then
releases the consumed cell and credit, full-control-CASes ticket CLAIMED(tg)
to DORMANT(tg+1), stores the same new handle in `ready_ticket`, clears its
WorkerLocal authority and performs one nonretrying RELEASING-to-READY CAS.
The exact owner claim is the only full-word acq_rel CAS from READY(h) to
TASK_FINALIZING(owner_worker,h+1), preserving CANCEL/TERMINAL_OWED and all
required-zero bits. Natural publication requires `g <= 2^48-2`; pre-entry
publication requires `g <= 2^48-3`. READY is never published at the maximum
generation, so the owner-claim increment is reserved before READY can appear.
State 12 for an Actor, worker zero in state 12, nonzero worker in state 11,
QUEUED, PENDING or CLEANUP_STARTED in states 10..12, zero generation or any
reserved bit is fatal corruption.
The last 2,097,152 ticket generations are an exact terminal-only reserve.
Generation `0xffe00000` or above forbids a new ordinary TURN, sets terminal
reason RESOURCE_LIMIT plus CANCEL and TERMINAL_OWED, and admits only Actor
cleanup or Task typed-terminal finalization. Exhaustion therefore begins a
bounded terminal drain before wrap and retires the slot only after cleanup.

READY is a construction-complete but registry-unpublished transient. It never
denotes runnable unqueued work. Spawn constructs INITIALIZING, reserves the
generation's DORMANT ticket and queue credit, release-publishes READY, CASes
READY to SCHEDULED+QUEUED and fills the immutable initial descriptor while the
ticket is RESERVING. Every fallible operation ends before registry publication.
It then release-publishes the ActorRef in the registry and, in one no-safe-point
nonfailing section, claims the already credited cell, changes the ticket to
PUBLISHED and release-publishes the cell. A worker can therefore never execute,
close, free or reuse the slot before the registry entry is visible. A send that
sees the registry during the final interval sees SCHEDULED+QUEUED and cannot
publish a second ticket. Queue-capacity failure rolls back before READY; an
unexpected death after registry publication is process-fatal rather than a
stale registry rollback. A running yield with work goes directly to
SCHEDULED+QUEUED and a yield without work goes to WAITING; it never returns to
READY.

Public lookup can never observe READY. Cancellation during INITIALIZING or the
registry-unpublished READY interval is an internal spawn rollback: it revokes
the reserved ticket and credit, drops constructed state, clears the slot and
returns a spawn failure without publishing an ActorRef. A registry row that
resolves to READY proves publication corruption and invokes `exit_group(70)`;
public close never treats READY as a recoverable lifecycle.

Lifecycle is:

```text
FREE -> INITIALIZING -> READY(unpublished) -> SCHEDULED -> RUNNING(worker_id)
RUNNING -> SCHEDULED | WAITING | CLEANUP_SCHEDULED
WAITING -> SCHEDULED | CLEANUP_SCHEDULED
SCHEDULED+terminal-intent -> CLEANUP_RUNNING(worker_id)
CLEANUP_SCHEDULED -> CLEANUP_RUNNING(worker_id)
CLEANUP_RUNNING -> CLEANUP_SCHEDULED | CLOSED -> FREE or RETIRED
Task RUNNING(old_worker) -> TASK_FINALIZE_RELEASING(old_worker)
     -> TASK_FINALIZE_READY(worker0)
Task SCHEDULED+QUEUED -> TASK_FINALIZE_RELEASING(consumer_worker)
     -> TASK_FINALIZE_READY(worker0)
Task TASK_FINALIZE_READY(worker0) -> TASK_FINALIZING(owner_worker) -> CLOSED
```

Only one compare-exchange over the complete lifecycle word may enter
`RUNNING(worker_id)`, `CLEANUP_RUNNING(worker_id)`, Task-only
`TASK_FINALIZE_RELEASING(worker_id)`, Task-only
`TASK_FINALIZE_READY(worker_id=0)` or Task-only
`TASK_FINALIZING(worker_id)`. No direct RUNNING or SCHEDULED transition to
TASK_FINALIZING exists. A ticket contains Actor
slot generation plus the expected activation generation. A normal dequeue
acq_rel-CASes SCHEDULED+QUEUED without terminal intent to RUNNING, clears
QUEUED/PENDING, sets worker ID and increments activation generation. If that
same queued Actor word has CANCEL and TERMINAL_OWED, the sole existing TURN
consumer instead CASes directly to CLEANUP_RUNNING+CLEANUP_STARTED and never
reads or resumes the Actor stack. If it is a Task word, the claimed TURN proves
the Task stack was never entered. It first constructs and validates the
immutable terminal candidate in the precharged Task-owned result allocation,
authenticates and caches the parent locator/wake, release-ORs the exact
`TASK_WORK_PENDING` bit. Its strong CAS from SCHEDULED+QUEUED(g) to
TASK_FINALIZE_RELEASING(worker,g+1) is its final payload, candidate,
membership and owned-region access. It then releases the claimed cell and
credit, publishes the ticket DORMANT at its next generation, updates
`ready_ticket`, clears WorkerLocal authority and one-CASes RELEASING to READY.
Only the cached compatible owner wake is accessible afterward. A
CLEANUP ticket CASes CLEANUP_SCHEDULED+QUEUED to
CLEANUP_RUNNING+CLEANUP_STARTED. A stale ticket cannot mutate the word.
Notification during RUNNING CAS-sets PENDING and does not enqueue.

No Actor lifecycle is released while the old worker still uses its Actor
stack. On yield or wait, the generated switch code writes every 48-byte frame
field and `context_rsp`, fills the owning `WorkerLocalV1` handoff record and
switches `rsp` to `scheduler_rsp` while lifecycle is still RUNNING and
`current_actor` is still set. No call, allocation, safe point or publication is
reachable between frame save and stack switch. Only the scheduler-stack
handoff trampoline may reserve credit, release-CAS RUNNING to SCHEDULED,
WAITING or CLEANUP_SCHEDULED, publish the unique ticket, then clear the handoff
record and `current_actor`. An acquirer therefore cannot resume a stack still
used by the prior worker.

Task completion is stricter. Its immutable candidate is durable in the
precharged Task result allocation; WorkerLocal holds only an exact redundant
pointer/range for trampoline validation. After the stack switch, the target
trampoline authenticates Task slot/full generation, membership and parent
owner/full generation, owned-region state, result allocation/range, candidate
kind, completion epoch and handoff epoch. It completes first-cause arbitration
and its sole publisher-role Task-bit OR before strong-CASing RUNNING to
TASK_FINALIZE_RELEASING. On one of at most three legal flag-only losses it
retains every source authority, acquire-reloads and reauthenticates before
retry. RELEASING success is the final payload, candidate, membership,
completion and owned-region access. It then clears every handoff byte and
`current_actor` and one-CASes the cached lifecycle atomic to READY; there is no
legal loss and no retry. After READY it may publish only the cached mandatory
owner wake. No worker may help, steal or migrate this publisher-tail lease.

Close never writes CLOSED and never destroys state. Close of WAITING first
reserves the generation's sole ticket and queue credit, then CASes the exact
word to CLEANUP_SCHEDULED+QUEUED+CANCEL+TERMINAL_OWED and publishes CLEANUP.
Close of RUNNING only CAS-sets CANCEL+TERMINAL_OWED; the current worker's next
safe point performs a TERMINATE handoff on the scheduler stack and publishes
the sole cleanup ticket. Close of SCHEDULED sets those flags on the existing
queued word; its already-reserved TURN ticket performs the terminal redirect
above, so a second ticket is forbidden. Duplicate cleanup publication,
simultaneous execution or a second worker identity in any RUNNING state writes
the fixed diagnostic and calls `exit_group(70)` in every build. Local Actor
termination is forbidden because the observation proves possible concurrent
memory corruption.

Immediately after the successful RUNNING CAS and before reading a frame, the
worker validates descriptor slot, Actor generation and activation generation,
then writes the stable ActorSlot address to `WorkerLocalV1.current_actor`.
Immediately after a successful CLEANUP_RUNNING CAS, the consumer performs the
same identity checks and sets `current_actor` before invoking cleanup, but never
reads or resumes the Actor frame. The field is zero outside Actor dispatch or
Actor cleanup. A RUNNING worker release-publishes the complete frame and
lifecycle result before clearing `current_actor`; a CLEANUP_RUNNING worker
publishes its cleanup result before clearing it. Detach, worker join and memrt
detach reject a nonzero field. A stale slot or generation therefore cannot
inherit worker identity.

Actor state is typed and owned. `ActorEntry<S,M>` consumes one `S` for its
whole lifetime; v1 has no runtime state-root replacement API. Ordinary field
assignment applies the language's local ownership rule and drops an overwritten
field only after its replacement is fully constructed. Terminal cleanup runs
only on a Kernel scheduler stack in CLEANUP_RUNNING; it never resumes the Actor
stack.
Generated cleanup glue is no-throw, no-allocation and nonblocking. The frozen
order is: close admission; cancel children; close links/monitors/watches;
cancel and drain reactor/blocking operations while their pins remain live;
DROP the system lane; DROP the user mailbox; drop typed state, owned regions
and the memory domain; release the registry name; unmap the Actor stack last.
Each turn advances bounded cursors and cannot skip a nonempty earlier class. If
an asynchronous completion is still owed, the worker reserves the
same ticket and CASes CLEANUP_RUNNING to CLEANUP_SCHEDULED+QUEUED before
publication. Only a worker in CLEANUP_RUNNING may unmap the Actor stack, and it
does so last after every root, producer, ticket, descriptor, count and byte is
zero. It release-CASes the Actor-kind completion word from PENDING(epoch) to
COMPLETE(epoch), then may one release-CAS publish CLOSED. Foreign producers,
supervisors and close paths may set terminal intent and arrange the unique
cleanup ticket, but may not set CLEANUP_STARTED, CLOSED or destroy state.

Actors and Tasks share this one slot table and generation space. `slot_flags`
is zero for an Actor and exactly TASK=1 for a Task; it is written before READY
and immutable until CLOSED. Resolution checks the source type namespace, kind,
slot and complete u64 generation before dereferencing any root. A Task handle
has the same 16-byte shape as ActorRef with route zero; the two types never
convert. There is no TaskSlot, second scheduler, second ticket table or
truncated generation.

An Actor-kind pair is a direct process child with an exact 8,650,752-byte
budget: at most 8 MiB typed state plus 256 KiB user-message payload. Kernel
stack, ticket, the ActorSlot/TaskJoinWaiter composite components,
system-mailbox cells and terminal events are Actor-runtime-root charges, never
direct Actor-domain charges. The Kernel
`ActorDomain` scheduler object is an `ExecDomain`; it is not the per-slot
Memory domain. Equal numeric handles across these namespaces never substitute.

A Task slot has zero user/system mailbox pointers and reserved count bytes. Its
`typed_state_root` first owns the payload execution region and then the bounded
terminal `TaskResult` region; `state_type_digest` binds the corresponding
generated result descriptor and `actor_type_digest` binds the Task entry row.
Payload and result ownership closures are each at most 8,388,608 bytes. A Task
reserves its slot, stack, payload, maximum result charge and unique Kernel
ticket before publication. Its `memory_domain_handle` and
`allocator_authority` are created and validated as one nonzero ACTIVE pair
before READY. That binding owns only payload and result allocations and is
closed only after the result has been consumed or dropped and every Task-domain
allocation is zero. Each envelope is at most 8 MiB,
under its exact 16 MiB budget. Its Kernel stack, ticket, completion component and
system cells are Actor-runtime-root charges. Entry and every post-migration
resume reacquire the pair
from the authenticated slot and inject it through hidden Memory CallABI v3;
worker TLS and `WorkerLocal.default_domain` are forbidden substitutes.
Any failure before publication returns the original payload. Before execution
`completion_word` is `EMPTY(epoch)`. The Task stack writes only immutable
candidate/outcome bytes into the precharged Task-owned result allocation and
switches to `scheduler_rsp`; it never claims BUILDING, constructs the public
result or publishes CLOSED. WorkerLocal carries only a redundant validation
pointer/range. On the scheduler stack the same target worker validates the
complete Task and owner identities, owned-region allocation and candidate, then
closes first cause and release-ORs its one publisher-role parent Task bit. It
strong-CASes exact `RUNNING(old_worker,g)` to
`TASK_FINALIZE_RELEASING(old_worker,g)`. That CAS is its final payload,
candidate, membership, completion and owned-region access. It next clears the
complete WorkerLocal handoff and `current_actor`, then one-CASes only the
cached lifecycle atomic from exact RELEASING to
`TASK_FINALIZE_READY(worker0,g)`. READY is the release/acquire certificate of
stack abandonment and old-worker authority release. The publisher then emits
only the cached scope-owner wake unconditionally.

A cancellation, deadline or Kernel-shutdown producer authenticates LIVE
membership, parent owner and both full generations. The sole cause winner
full-word acq_rel-CASes membership
`LIVE(cause=0,CAUSE_PUBLISHING=0,e)` to
`LIVE(cause=selected,CAUSE_PUBLISHING=1,e)` while preserving ownership mode,
result-reservation flag, epoch and reserved bits. The exact finalizer cannot
leave LIVE while CAUSE_PUBLISHING is one. The winner release-ORs
`TASK_WORK_PENDING`, release-CASes only CAUSE_PUBLISHING to zero while
preserving the immutable cause/mode/epoch, and then emits the unconditional
compatible owner wake. Duplicate or losing producers never write the Task bit;
they reauthenticate, publish at most the compatible wake and return. A stall at
any boundary holds LIVE through the lease; worker death is process-fatal with
state pinned. The early latch allocates no event sequence and increments no
pending count. It cannot publish TASK_FINALIZE_RELEASING or
TASK_FINALIZE_READY, claim stack abandonment,
or mutate completion, result, scope counters, predicate epoch or lifecycle.

After READY and all capacity, receipt, counter, epoch-headroom and candidate
validation, the exact scope owner on its owner worker becomes the sole
scheduler-stack finalizer. It authenticates parent owner ordinal, complete
owner generation, owner-row epoch, owner kind, ACTIVE owner lifecycle,
WorkerBinding, physical worker ID, receipts and all precharged capacity before
claiming anything. Its exact nonblocking protocol is:

1. Full-word acq_rel-CAS membership
   `LIVE(CAUSE_PUBLISHING=0)` to TERMINAL_PUBLISHING. A set lease claims nothing:
   the owner leaves READY and the Task bit unchanged, returns, and relies on the
   cause publisher's mandatory post-clear wake. A legal ownership-mode CAS loss
   is reauthenticated before another membership attempt.
2. After membership wins, in the same no-safe-point/nonfailing section,
   full-word acq_rel-CAS `TASK_FINALIZE_READY(worker_id=0,h)` to
   `TASK_FINALIZING(owner_worker_id,h+1)`. Failure is fatal with both words
   pinned; there is no rollback to LIVE.
3. Acquire-revalidate the owner, WorkerBinding, physical worker and retained
   parent/root receipts, then freeze cause, mode, result reservation and
   candidate choice.
4. CAS the derived owned-region union TASK_OWNED to TASK_FINALIZING, then CAS
   completion EMPTY to BUILDING while preserving wait bits and incarnation.
5. Construct the typed result selected by the frozen cause, generated-drop the
   unselected candidate, exact-drop the payload and release-publish the union
   as TASK_RESULT_OWNED.
6. Checked-increment the owner event sequence and atomic scope completion
   epoch and store `completion_event_epoch`; only the exact finalizer assigns
   these values.
7. Checked-increment `pending_task_event_count` immediately before release-CAS
   of membership TERMINAL_PUBLISHING to EVENT_READY. The existing Task bit must
   remain one; no READY claimant clears or re-ORs it as a new event.
8. Publish RESULT_READY through the existing completion-word arbitration.
9. Release-publish Task lifecycle CLOSED as the final lifecycle write, then
   publish one coalesced wake.

Step 1 is the sole cancel-versus-terminal-outcome linearization. Cancellation
may change first cause only while membership is LIVE. The transient
TERMINAL_PUBLISHING+EMPTY is legal; LIVE+BUILDING is corruption. After step 1
there is no user code, allocation, safe point, blocking syscall, recoverable
failure or rollback to LIVE. A union/completion CAS failure after that point is
fatal with evidence retained. Owner-worker death between membership and
lifecycle CAS is process-fatal with both words pinned; it never authorizes a
resume, migration or substitute owner.

No foreign producer executes any step in this sequence, mutates a plain scope
list or count, releases a receipt, or reads `TaskJoinWaiterV1`; a foreign READY,
membership, result or lifecycle write is corruption. Unexpected target-worker
death before READY is fatal with the RUNNING state and diagnostic evidence
retained. Death after READY or after owner claim is also process-fatal with
state pinned; neither edge authorizes a foreign or substitute finalizer. For PARKED,
step 8 CASes BUILDING|PARKED to RESULT_READY|SNAPSHOTTING, derives the exact
parent owner from retained membership, validates that owner's immutable
TASK_JOIN target and publishes RESULT_READY|NOTIFIED plus one wake. ARMING
becomes RESULT_READY|ARMING without payload access. IDLE, TIMED_OUT and CANCELED
are preserved. A consumer that sees the event bit before EVENT_READY or
RESULT_READY leaves it set.

The pre-execution terminal redirect never enters the Task stack and never uses
Actor CLEANUP_RUNNING. The claimed terminal TURN first constructs and validates
a generated canceled(runtime_shutdown or inherited first cause) candidate in
the precharged Task-owned result allocation, authenticates/caches the parent
locator and wake, closes first cause and completes its publisher-role Task-bit
OR. It strong-CASes exact SCHEDULED+QUEUED(g) to
TASK_FINALIZE_RELEASING(consumer_worker,g+1); this is its final payload,
candidate, membership and owned-region access. It then releases its cell and
credit, full-control-CASes the exact ticket CLAIMED(tg) to DORMANT(tg+1),
stores the new handle in `ready_ticket`, clears WorkerLocal authority and
one-CASes only the cached lifecycle atomic to READY. It then publishes only the
cached unconditional owner wake. It does not construct a public result or
mutate scope-owned membership or counts.
The owner later runs the same READY-claim and membership-first protocol, drops
the unentered payload and unmaps the unused stack.
Malformed membership, wait state, descriptor or ownership count is fatal.

The owner locates terminal work only through its existing
`TaskCompletionIndexV1`. `completion_scan_word` and `completion_scan_bit` name
the next lexicographic `(word,bit)` in 0..63 x 0..63; one activation examines at
most 64 set bits and persists the successor after every examination. At each
bit it authenticates the completion index owner generation, membership parent,
complete Task generation and complete owner generation before lifecycle access.
LIVE with RUNNING, SCHEDULED or WAITING is an early terminal latch and remains set with
no count change while cause is zero or CAUSE_PUBLISHING is one. Once an
immutable nonzero cause is visible with CAUSE_PUBLISHING clear, the exact scope
owner invokes the existing generation-authenticated CANCEL|TERMINAL wake bridge
before one state-specific lifecycle action. It acquire-reads the sole waiter,
authenticates its kind-specific immutable target, then rechecks the same word.
For RUNNING, matching ARMING or PARKED CASes to NOTIFIED; matching NOTIFIED is
already latched and IDLE needs no waiter mutation. The owner then preserves
worker/generation and CAS-sets CANCEL|TERMINAL_OWED|PENDING without a ticket.
If lifecycle changes, it reauthenticates and follows the successor branch.

SCHEDULED+QUEUED preserves its existing ticket and matching waiter state and
CAS-sets CANCEL|TERMINAL_OWED. For WAITING, the bridge reserves the one DORMANT
ticket and one queue credit, reauthenticates the exact PARKED(kind,g) plus
target, and is the sole PARKED-to-NOTIFIED RMW winner; preexisting matching
NOTIFIED is accepted without another notification. It then CASes exact WAITING
to SCHEDULED+QUEUED+CANCEL+TERMINAL_OWED at the same generation and publishes
exactly that TURN. CAS changes that leave the lifecycle WAITING are retried with
the same reservation; a successor state rolls back an unclaimed reservation
and is reauthenticated. If ticket reservation loses to another compatible
waker, the cause owner only CAS-sets terminal flags on the still-WAITING word;
that unique publisher's mandatory reload preserves them and publishes the one
ticket. ARMING cannot coexist with stable WAITING; an unmatched target/kind/
generation is corruption. No waiter remains ARMING/PARKED behind a terminal
TURN.

READY permits the exact owner claim above. TASK_FINALIZING means the unique
finalizer already owns progress and remains set. Every other state is
corruption. A claimed TURN race is closed by its mandatory lifecycle reload:
it observes terminal flags or the owner observes the successor state. A
mismatched full generation fail-stops before mutation with bit/count retained.
The cursor wraps modulo 4,096; an unresolved bit is revisited without a second
queue, unindexed scan, safe-point poll or busy loop.

A CLOSED Task remains allocated and resolvable through both monotone terminal
axes. It is never placed on the free list before completion CONSUMED,
membership EMPTY, its event bit zero and its Memory domain closed.

Exactly one consuming join validates Task kind, full generations, descriptor
and transfer-plan digests, HANDLE_LIVE without AUTO_DROP, lifecycle CLOSED and
completion RESULT_READY. Its structural predicate is either EVENT_READY with
the exact bit one or EVENT_OBSERVED with the bit zero. EVENT_CONSUMING is a
bounded retry, not corruption.

Only RESULT_READY|IDLE may acq_rel-CAS to TRANSFER_PREPARING|IDLE,
JOIN_CLAIMED|IDLE or DROP_CLAIMED|IDLE. Before transfer, generated code
preflights at most 256 unique whole allocations and at most 8,388,608 logical
bytes against the exact destination pair. Provider BUDGET_EXCEEDED restores
RESULT_READY and returns destination_budget(required bytes) plus the same
Task. BUSY restores RESULT_READY and returns destination_busy(0) plus the same
Task. RESOURCE_EXHAUSTED for a capped plan and every other non-OK status are
raw contract faults. Recoverable failure changes no result, membership,
reservation, source Task or destination byte.

JOIN_CLAIMED and DROP_CLAIMED are irreversible. Success moves or drops the
complete result ownership transaction, clears the result allocation and root,
recomputes the union digest, publishes DOMAIN_CLOSE_REQUESTED and the exact
owner runnable hint, then release-publishes CONSUMED. Physical close may finish
later through the union's unique close lease. Auto-drop needs no destination
capacity.

Event and result axes join only at final unlink:

- EVENT_READY to EVENT_CONSUMING is owned only by the exact scope owner.
- After winning EVENT_CONSUMING, the owner executes exactly
  `old=ready_word.fetch_and(~task_bit, acq_rel)`. Only returned-old bit one is
  the event-consumption winner; zero is retained-state corruption and performs
  no decrement. The winner decrements `pending_task_event_count` exactly once,
  then decrements live count, subtracts and zeros the logical payload
  reservation and publishes EVENT_OBSERVED.
- Event drain never creates, increments, decrements or releases the result
  reservation and never releases an admission receipt.
- Successful result move/drop clears RESULT_RESERVATION_LIVE and reverses the
  result reservation exactly once.
- EVENT_OBSERVED plus CONSUMED, union EMPTY and closed zero domain CASes to
  UNLINKING. The owner unlinks membership, reverses member/tree credits and
  only then releases the distinct root then parent receipts, or their one
  coalesced receipt, before scrub and EMPTY.

Only an acquire proof of CLOSED, CONSUMED, EMPTY, bit zero, zero result root,
closed zero Task domain, idle waiter payload, quiescent ticket and zero Kernel
bindings permits ActorSlot FREE or RETIRED.

Timed-out join returns the unchanged handle. Its resumed owner must win the
matching full-word TIMED_OUT-to-CLEARING cleanup lease before it can clear any
component or target byte; it release-publishes IDLE only after all cleanup
writes. A concurrent compatible RESULT_READY advance is preserved. Poll
returns pending for LIVE, TERMINAL_PUBLISHING, BUILDING or EVENT_CONSUMING and
never spins.

Each composite record contains one stable `TaskJoinWaiterV1` component at
offset 512. Its fixed 128-byte, 64-aligned bytes are therefore indexed by the
target Task slot, never by the waiting owner and never through a separate
mapping. Actor-kind target entries remain idle. The component is bounded
continuation storage, not a second wait state, Task slot, scheduler, ticket or
completion authority.

A join full-word-CASes the target Task `completion_word` wait bits IDLE to
ARMING before writing any component or owner target byte, checked-increments
that component's persistent `join_generation`, then fills the complete Task
slot/generation/completion epoch, absolute monotonic deadline, exact output
span and caller identity. Before admission opens, all 4,096 components are
published with generation one and bytes 8..127 zero; generation zero is
corruption and the first arm publishes generation two. A failed CAS writes
nothing. A current generation in 1..`UINT64_MAX-2` admits a recoverable/timed
arm. If the current component generation is `UINT64_MAX-1`, a nonterminal timed
arm that could return the same Task returns
the typed `wait_resource_exhausted(Task)` result before ARMING with completion,
component, target and Task bytes unchanged. `UINT64_MAX` is reserved for one
non-timeout terminal blocking wait. A persistent component at
`UINT64_MAX-1` remains bound to the current Task and cannot be reused by a
successor Task; after that Task's teardown it retires. A component at
`UINT64_MAX` with a nonterminal result, or any operation that could return the
same Task again, is corruption. An Actor owner fills its
single `ActorWaitTargetV1`; the coordinator fills its own immutable target and
coordinator wait word. The owner release-publishes both, rechecks the result
predicate and only then may publish PARKED. If readiness already won while
ARMING, the owner never parks and competes for the same cleanup lease described
below; no ARMING path publishes IDLE directly.

A foreign finalizer, timer or cancel path never reads or dereferences the
TaskJoinWaiter component. A finalizer winning PARKED to SNAPSHOTTING derives
the exact parent owner from the retained membership, authenticates its complete
generation and validates that owner's immutable TASK_JOIN target against the
Task slot, full generation, join generation and completion incarnation epoch.
It then release-publishes RESULT_READY|NOTIFIED and the one compatible wake.
An ARMING observer publishes RESULT_READY|ARMING and leaves the owner's recheck
to complete. Timer and cancel publishers use the same target authentication and
single completion-word arbitration without reading the component.

Only the resumed exact join owner or its authenticated scheduler may compete
for cleanup after reauthenticating the Task, completion epoch, join generation,
owner identity and complete target. A strong full-word CAS from exact ARMING,
NOTIFIED, TIMED_OUT or CANCELED to CLEARING, with acquire-release success and
acquire failure, is the sole cleanup lease. PARKED and SNAPSHOTTING cannot enter
cleanup. Every loser writes nothing. The winner normalizes the matching Actor
waiter to IDLE/NONE while retaining its Actor lifecycle lease, commits or
copies the source outcome, clears the exact target and zeros TaskJoin bytes
8..127. Offset-zero `join_generation` persists. It then acquire-revalidates
CLEARING, epoch and reserved bits and release-CASes CLEARING to IDLE last. A
legal monotone result-axis advance may cause a bounded reload/CAS retry only
while CLEARING and the epoch and reserved bits remain unchanged. The complete
compatible whitelist is `EMPTY -> BUILDING -> RESULT_READY`. Cleanup permits
at most two compatible CAS losses and at most three total cleanup CAS attempts.
A skipped state, rollback, transfer/join/drop state, third loss, wait/epoch
change or reserved-bit change is corruption. After IDLE publication the winner
performs no target or component write. A result publisher preserves CLEARING
and never reads the component. Cleanup-owner death in CLEARING is fatal; no
successor, timeout path or restarted Actor may reset the row. The wake bridge
makes work runnable but never authorizes a component read or clear.
Any raw ABI, handle, generation or digest mismatch is detected before ownership
mutation; the generated entry trampoline then invokes `exit_group(70)` and
exposes no partial source result.

Actor cancellation and Kernel shutdown cancel the owned Task/scope through its
normal generation-checked terminal path. That publisher selects `canceled` or
`shutdown`, publishes RESULT_READY and competes on the same completion word.
A blocking join consumes the handle only after a terminal source outcome;
timed join returns the unchanged handle only when TIMED_OUT wins first. Cleanup
keeps the system lane and Task-result class live until the winning terminal
path is consumed or dropped. Once readiness has won, later destination BUSY or
BUDGET_EXCEEDED transfer retries start from RESULT_READY and never ARM or
consume another join generation. After the reserved final blocking generation,
the shared slot retires once terminal result, event and physical-domain
obligations are resolved; it never wraps or silently drops the affine result.

The program registry contains at most 4,096 collision-free rows in
`0x1000..0x1fff`, shared by Actor and Task entries. Every row binds kind, entry
symbol, logical ABI digest, the static Actor/Task entry-ABI digest and exact
state/message or payload/error descriptor digests. Actor rows additionally bind
the generated Sendable schema registry digest. A mismatched kind, static entry
ABI, concrete call-shape row or registry digest is `ABI_MISMATCH` before slot,
span or payload access.

`actor_task_entry_abi_v1.md` is the sole physical entry authority. Runtime
exports exactly its 21 distinct symbols; there is no tag-only dispatcher,
single scope-open alias or variable direct signature. Every call copies and
validates the exact 128-byte `ActorTaskRuntimeCallV1` frame and immutable
256-byte, 64-aligned call-shape row before ownership mutation. The external
symbol, redundant operation code, row digest, source signature, layout/token
digests and exact presence matrix must agree. The concrete linker-sealed shape
table is capability-conditional and exact-sized.

Only the ownership-crossing symbol set receives the two hidden Memory CallABI
v3 slots. They must equal the authenticated current process or Actor/Task pair;
TLS bytes, `WorkerLocal.default_domain`, a stale slot and either value alone
reject. A raw non-OK status writes no output and changes no ownership or
runtime state. After response commit or ownership linearization, the operation
must finish with raw OK and a complete source outcome or fail-stop; it cannot
return a late INTERNAL status with partially moved ownership.

## 7. Scheduler and context ABI

Each Kernel worker owns one 1,024-entry Chase-Lev deque. The one global Actor
injection sequence ring contains 4,096 entries. A queue cell stores only the
unique Kernel activation-ticket handle; its immutable descriptor remains in
that ticket. There is no aged queue, forwarding cell or duplicate ticket.
External wake, reactor completion and nonrunning cleanup publish GLOBAL.
Scheduler-stack RESCHEDULE reserves the current worker's LOCAL bottom; if that
deque is full, it reserves GLOBAL before changing Actor lifecycle. Stealing
claims a victim's LOCAL top directly and never republishes the entry.

The deterministic sampler observes the current worker's LOCAL bottom, the
GLOBAL head and one victim LOCAL top selected by a monotonic round-robin cursor
over live worker IDs. A candidate with saturated `ready_age=64` wins; ties use
ready sequence, Actor slot and Actor generation. Otherwise at most eight
consecutive GLOBAL candidates may win before an available LOCAL or steal
candidate. Every compatible sampled loser increments its saturating age; claim
resets age to zero. Victim round robin and the eight-entry global bound feed the
generated proof that a continuously ready Actor runs within 8,192 successful
dispatches. The 100 ms alarm is diagnostic only.

A safe point occurs at every loop back-edge, call, await and receive edge, and
at least every 4,096 Machine-IR instructions. A turn yields after 1,024 safe
points. Kernel exclusively owns tickets, both queue storages, queue credits,
ready sequence, age and dispatch sequence. Each shared Actor/Task slot has one
activation ticket. Startup is UNBOUND generation one. Actor/Task construction
full-control-CASes UNBOUND to exclusive BINDING, writes the exact domain handle
and allocator authority pair, full owner generation and activation-contract
digest, proves descriptor/result storage zero, initializes
`cancel_word=(generation,0)`, and release-CASes
BINDING to DORMANT before READY. Descriptor storage is filled only after
DORMANT-to-RESERVING. Final cleanup full-control-CASes DORMANT to exclusive
UNBINDING, verifies descriptor/result storage and queue ownership zero, clears
the owner fields, initializes the next cancel word, and release-CASes
UNBINDING to UNBOUND at the next generation or RETIRED at generation
exhaustion. No field is written before the exclusive-state CAS.

An activation ticket has the states UNBOUND, DORMANT, RESERVING, PUBLISHED,
CLAIMED, RETIRED, BINDING and UNBINDING. Producers accept only DORMANT;
RETIRED is terminal. Generations `1..0xffdfffff` admit ordinary or terminal
work. Generations `0xffe00000..0xffffffff` are terminal-only and provide
exactly 2,097,152 activation claims. When a consumer recycles to the first
reserved generation, a RUNNING Actor or Task may finish only the turn already
claimed below the threshold; its next scheduler-stack handoff atomically sets
RESOURCE_LIMIT/CANCEL/TERMINAL_OWED and publishes the kind-specific terminal
descriptor. A WAITING target that is next woken at the threshold takes the
same terminal path without entering user code. No producer may encode an
ordinary TURN against a reserved generation.

The terminal bound is conservative and machine checked. Each cleanup
activation processes exactly `min(1024, remaining_records)` in the first
nonwaiting cleanup class, with no early requeue or safe point; an Actor awaiting
an already-counted asynchronous completion stays unqueued and consumes no
ticket generation. The one-GiB Actor parent permits at
most 1,073,741,824 one-byte charged records, hence at most 1,048,576 record
quanta. The remaining closed maxima for children, relations, mailbox cells,
system events, reactor/blocking operations, delivery streams/in-flight rows,
per-Actor dedup rows, watches and cleanup classes are respectively: children 4,095;
links 32; monitors 128; node watches 32; user/system mailbox cells 256/512;
reactor/blocking operations 8/32; delivery streams 64; in-flight delivery rows
4,096; dedup rows 262,144; filesystem watches 8,192; cleanup classes 11; and
one each for registry name, deadline timer and Task result. Their exact sum is
279,605, so the derived maximum is 1,328,181 activations. The watchdog is
1,400,000, leaving 71,819 proof slack; the terminal reserve leaves another
697,152 generations after the watchdog. Count-only classes cannot masquerade
as byte-backed records. Configuration validation recomputes every displayed
term and rejects any term or sum above the canonical table. Cleanup never
busy-requeues while waiting for external completion.

A valid drain therefore never claims generation `0xffffffff`. If terminal
activation count reaches 1,400,000 with live work, the bound itself is corrupt:
the worker invokes `exit_group(70)` without freeing live state. Final Actor
cleanup, or Task result consumption, instead leaves the ticket DORMANT at its
current reserved generation and full-control-CASes DORMANT to UNBINDING,
clears the closed owner bytes, then release-selects RETIRED at that same
generation. It never publishes UNBOUND or reuses the slot after entering the
reserve. The ticket never wraps, is never replaced and cannot execute user
code in the reserve.
The exact wake-to-queue protocol is:

1. the producer validates Actor slot/generation and either the complete WAITING
   word for GLOBAL or the current RUNNING handoff word for LOCAL;
2. it selects one queue by the frozen source rule and CAS-reserves that queue's
   credit without claiming a cell or deque position;
3. it full-control-CASes the sole ticket DORMANT to RESERVING and CASes
   `ready_queue_kind` NONE to the selected LOCAL or GLOBAL value;
4. it CASes the exact lifecycle word to SCHEDULED+QUEUED without changing the
   activation generation;
5. on success, a no-safe-point path fills the immutable descriptor,
   release-changes RESERVING to PUBLISHED, publishes exactly one reserved local
   deque cell or global sequence-ring cell, then releases producer credit;
6. on a failed lifecycle CAS, it restores kind NONE, advances the packed ticket
   generation back to DORMANT, releases the unclaimed queue credit and retries
   only from a newly observed lifecycle word.

The RESERVING publisher and CLAIMED consumer described above are the sole
permitted kind/ticket/lifecycle transients. Reservation makes every operation after a
successful lifecycle CAS nonfailing; unexpected worker death there is fatal.
If LOCAL is full, internal reschedule selects GLOBAL before step 3. If GLOBAL
also lacks credit, or if an external wake of a nonqueued target finds GLOBAL
full, the one-ticket-per-slot and 4,096-slot/4,096-cell invariant has been
violated and the process fail-stops before lifecycle mutation. Neither path
waits, allocates another queue or publishes a duplicate ticket.

A consumer pop, steal or global dequeue acquire-consumes the cell, which
guarantees PUBLISHED. It validates ticket, descriptor and lifecycle generations,
full-control-CASes PUBLISHED to CLAIMED and acquire-exchanges the exact queue
kind to NONE. While it owns CLAIMED it acquire-reloads the same slot and
activation generation and CAS-loops on the complete lifecycle word. A CAS loss
to close, cancel or shutdown is a required reload, never a stale exit. For an
Actor, the only accepted current words select normal TURN SCHEDULED to RUNNING,
terminal-intent TURN SCHEDULED to CLEANUP_RUNNING, or CLEANUP_SCHEDULED to
CLEANUP_RUNNING. For a Task, the only accepted current words select normal TURN
SCHEDULED to RUNNING or a queued terminal-intent TURN to
TASK_FINALIZE_RELEASING with the physical consumer worker after proving the Task stack was never
entered. Before that terminal CAS, the CLAIMED consumer constructs and
validates the immutable candidate in the Task-owned allocation, caches the
authenticated parent locator/wake, closes first cause and completes its one
publisher-role Task-bit OR. The RELEASING CAS clears QUEUED and is its final
payload, candidate, membership and owned-region access. A
generation change, missing QUEUED, incompatible state, kind mismatch or
terminal combination outside those closed cases is fatal `CORRUPT`; it may not
recycle CLAIMED.

Only after RELEASING wins does the terminal Task consumer release the physical
cell and queue credit and change CLAIMED to DORMANT at the next packed ticket
generation. Before that increment, reserve accounting rejects an ordinary
descriptor at `0xffe00000` and the 1,400,000-activation watchdog fail-stops
while live state is still pinned, so a valid CLAIMED recycle never wraps or
directly selects RETIRED. The terminal consumer stores the new handle in
`ready_ticket`, clears WorkerLocal authority, one-CASes the cached lifecycle
atomic from exact RELEASING to READY and then publishes only the cached
unconditional owner wake. Nonterminal work follows the existing user or Actor
scheduler-stack release path. Task
terminal finalization runs only after the exact scope owner independently
claims READY.
Thus no path can leave SCHEDULED+QUEUED without its cell, and no claimed
activation is lost when close races claim. A wake during RUNNING only sets
PENDING and cannot reserve that dormant ticket. No normal stale-lifecycle exit
exists after CLAIMED. Shutdown bounded-scans the 4,096 activation controls and
queue reservations until none are RESERVING, PUBLISHED, CLAIMED, BINDING or
UNBINDING. The packed ticket control is the sole authority; no publisher or
claimed-consumer counter exists.
No tombstone is ever published. Outside the documented RESERVING publisher and
CLAIMED consumer transients, every SCHEDULED+QUEUED Actor has exactly one cell
in the queue named by its kind and one PUBLISHED ticket; two producers cannot
publish two activations for one Actor generation.

`ActorActivationDescriptorV1` lives in the Kernel ticket slot and is 64 bytes,
aligned to 16: ABI version/bytes u32 at 0/4, ActorSlot pointer u64 at 8, Actor
generation u64 at 16, preclaim activation generation `g` in low 48 bits at 24
with the high 16 bits required zero,
Kernel ticket handle u64 at 32, ActorRef slot zero u64 at 40, flags u32 at 48,
`program_entry_id:u32` at 52 and descriptor generation u64 at 56. Descriptor
generation is the zero-extended u32 generation from the packed Kernel ticket
control and must equal the generation in `kernel_ticket_handle`. Flags are TURN=1,
CLEANUP=2 and SYSTEM=4; the only admitted complete values are TURN,
TURN|SYSTEM and CLEANUP|SYSTEM. While CLAIMED, every path uses the closed CAS
loop above. Every path first requires descriptor `program_entry_id` equal to
the immutable live slot ID and authenticated P61 row ID, with matching row
digest, operation and slot kind. A normal TURN with no terminal intent accepts
only `SCHEDULED(g) -> RUNNING(g+1)`. For an Actor, a TURN that acquire-observes both
CANCEL and TERMINAL_OWED instead CASes
`SCHEDULED(g) -> CLEANUP_RUNNING(g+1)`, sets CLEANUP_STARTED, and never reads
the Actor frame or user state. For a Task, terminal intent instead CASes
`SCHEDULED+QUEUED(g) -> TASK_FINALIZE_RELEASING(worker,g+1)`, but first
constructs and validates the candidate, closes first cause and completes its
publisher-role Task-bit OR. RELEASING success ends payload/candidate/membership
authority. The consumer releases cell and credit, publishes its ticket
DORMANT(tg+1), updates `ready_ticket`, clears WorkerLocal and one-CASes only the
cached lifecycle atomic to READY. It never enters the Task stack and after
READY publishes only the cached scope-owner wake. It neither constructs the
typed public result nor mutates scope-owned state. CLEANUP|SYSTEM is Actor-only and accepts
only `CLEANUP_SCHEDULED(g) -> CLEANUP_RUNNING(g+1)` while setting
CLEANUP_STARTED. The descriptor never contains the post-claim generation. The
sole descriptor-digest preimage is the following
UTF-8 text with a final LF. The enclosing physical-ABI rows are its normative
projection, not a second digest preimage:

```text
tetra.actor.activation-descriptor.v1
size=64
alignment=16
0|abi_version|u32=1
4|struct_bytes|u32=64
8|actor_slot_ptr|u64
16|actor_generation|u64
24|preclaim_activation_generation|u64_low48_high16_zero
32|kernel_ticket_handle|u64
40|actor_ref_slot0|u64
48|flags|u32
52|program_entry_id|u32_range0x1000_to0x1fff_equal_slot_and_P61_row
56|descriptor_generation|u64
flags|TURN=1|CLEANUP=2|SYSTEM=4
allowed_flag_words|TURN|TURN_SYSTEM|CLEANUP_SYSTEM
generation_binding|kernel_ticket_handle_generation_equals_zero_extended_descriptor_generation;KernelTicket.owner_generation_equals_full_ActorSlot_generation;preclaim_generation_equals_lifecycle_low48
program_binding|descriptor_program_entry_id_equals_immutable_ActorSlot_program_entry_id_equals_authenticated_P61_row_entry_id;ActorSlot_actor_type_digest_equals_row_digest;row_kind_operation_equal_slot_kind
claim_loop|while_CLAIMED_reload_same_slot_and_activation_generation_and_full_word_CAS_until_one_closed_transition_wins|CAS_loss_to_close_cancel_shutdown_retries|generation_kind_or_missing_QUEUED_is_CORRUPT_no_recycle
claim_normal|TURN_and_no_terminal_intent:SCHEDULED_g_to_RUNNING_g_plus_1
claim_terminal_actor|Actor_TURN_and_CANCEL_TERMINAL_OWED:SCHEDULED_g_to_CLEANUP_RUNNING_g_plus_1_set_CLEANUP_STARTED_no_frame_read
claim_terminal_task|Task_TURN_terminal:build_validate_candidate_cache_parent_close_cause_OR_Task_bit_then_SCHEDULED_QUEUED_g_to_RELEASING_worker_g_plus1_as_final_payload_access|release_cell_credit|CLAIMED_tg_to_DORMANT_tg_plus1|ready_ticket_update|clear_WorkerLocal|one_cached_RELEASING_to_READY_CAS|post_READY_cached_wake_only
claim_cleanup_actor|Actor_only_CLEANUP_SYSTEM:CLEANUP_SCHEDULED_g_to_CLEANUP_RUNNING_g_plus_1_set_CLEANUP_STARTED
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=85dbfba51aa5de9b39b61ecaf683f8fc878e70563d4e9ade5cad848ad34cda29
payload_sha256=11abc5c35ba10b80cca68f2f51876c5aceb7e66a0b8707665a7c1fc9b11b61cb
-->

Its SHA-256 is
`11abc5c35ba10b80cca68f2f51876c5aceb7e66a0b8707665a7c1fc9b11b61cb`.

The claimed TURN uses one closed fresh-incarnation-versus-resume discriminator
while it exclusively owns RUNNING. The first incarnation has
`restart_count=0`, `dispatch_count=0`, `context_rsp=0` and
`context_generation=0`. A supervised replacement writes its inherited
nonwrapping replacement ordinal `r` to both `restart_count` and
`dispatch_count` in a fresh slot generation before publication; it never
rearms an old live generation.

```text
FRESH_INCARNATION_ENTRY_PENDING:
  context_rsp == 0
  context_generation == 0
  dispatch_count == u64(restart_count)

RESUME_OR_MIGRATION:
  context_rsp != 0
  context_generation != 0
  dispatch_count == u64(restart_count) + 1
```

For `FRESH_INCARNATION_ENTRY_PENDING`, the exact runtime trampoline first validates
the descriptor/slot/P61 identity, checked-increments `dispatch_count` to
`u64(restart_count)+1`, then calls the kind-specific P68 dispatcher exactly
once. For `RESUME_OR_MIGRATION`, it restores the authenticated saved context
and never calls a P68 dispatcher or re-executes source entry effects. Every
other combination, arithmetic overflow or counter decrease is fatal before
user access. Supervision first completes the old incarnation's terminal pivot,
cleanup, sidecar close/unmap, monitor evidence and slot closure. It may then
construct the replacement with a fresh nonzero slot generation and a fresh
sidecar map-instance generation, copy only the authenticated immutable
program-entry identity selected by the supervision specification and inherit
the checked replacement ordinal. No same-incarnation restart, context reset,
live-generation reuse, identity mutation or resume-as-entry synthesis exists.

The worker validates `%fs:32 == r15 == WorkerLocalV1*` before and after Actor
dispatch. The switch frame is exactly 48 bytes at saved RSP: r14, r13, r12,
rbp, rbx and resume RIP at offsets 0, 8, 16, 24, 32 and 40. It contains no r15
slot. Migration uses the scheduler-stack handoff and single release lifecycle
CAS above; the acquiring worker cannot read the frame before its successful
acq_rel RUNNING CAS.

The 48-byte frame is the runtime callee-saved frame, not permission to discard
live caller-saved values. At every compiler-emitted migration safe point,
liveness analysis spills every live `rax`, `rcx`, `rdx`, `rsi`, `rdi`,
`r8..r11` and `xmm0..xmm15` value into typed stack-frame slots before entering
the runtime switch sequence. The stack-map row binds each slot type, offset and
ownership state. Reload occurs only after a generation-checked resume. A safe
point with an unspilled live caller-saved GPR or SIMD value is rejected by
Machine-IR verification; the runtime may not grow the 48-byte frame as a
fallback.

Normal stack state and hardware shadow-stack state are one generation-bound
handoff. Each Actor/Task receives exactly one 65,536-byte normal stack with two
4 KiB guards and one 65,536-byte `map_shadow_stack(0,65536,1)` mapping. The
scheduler is the only map/unmap caller. All pivots are scheduler-to-Actor or
Actor-to-scheduler; Actor-to-Actor and cross-worker scheduler-token pivots are
forbidden.

Before entering a context, the worker acquire-validates RUNNING ownership, the
normal saved RSP/frame/stack-map/RIP, the sidecar TOKEN_READY row, full slot and
map generations, equal ActorSlot/sidecar context generation, range and exact
`saved_ssp|1` token. It acq_rel-CASes the Actor sidecar to ACTIVE_NO_TOKEN,
executes adjacent call-free `RSTORSSP`/`SAVEPREVSSP`, publishes the old worker
scheduler token in that worker's sole Kernel `WorkerShadowContextV1`, switches
normal RSP and only then CALLs a fresh-entry wrapper or JMPs an authenticated
resume RIP. No CALL/RET crosses the pivot.

At a safe point the exclusive worker first materializes the normal frame and
typed spills, reads SSP, checked-increments context generation, consumes only
its own TOKEN_READY scheduler token with the same adjacent instruction pair,
switches to scheduler RSP, release-publishes the Actor restore token and the
matching normal RSP/context pair, and only then releases RUNNING. Lifecycle is
the atomic publication barrier. A claimant reads neither half before its
successful acquire claim. Any split generation, stale token, lost pivot state,
token bit 1, SSP outside the authenticated range or wrap is fatal before user
access. Natural return, cancellation and failure pivot to the scheduler before
teardown; unmap is legal only from scheduler shadow with no hardware SSP in
the Actor range.

## 8. Mailbox algorithm

User and system mailboxes are physically separate bounded sequence rings. User
capacity is 256 cells; system capacity is 512 cells. `MailboxRingV1` is 64
bytes aligned to 64: enqueue position atomic u64 at offset 0, single-consumer
dequeue position u64 at 8, reservation word atomic u64 at 16, reserved-zero u64
at 24, capacity/mask u32 at 32/36, cells pointer u64 at 40, nonzero
nonwrapping queue generation u64 at 48 and reserved-zero u64 at 56.

Each `MailboxCellV1` is 16 bytes aligned to 16: atomic u64 sequence at offset
0 and immutable node pointer u64 at 8. Initial sequence equals the cell index.
For logical position `p`, a producer may claim the cell only when sequence is
`p`; it writes the complete node pointer and release-stores `p+1`. The consumer
acquire-loads sequence `p+1`, consumes and clears the pointer, then
release-stores `p+capacity`. Enqueue/dequeue positions and cell sequences never
wrap; exhaustion closes and terminates the Actor after deterministic cleanup.
No producer retains a cell or node pointer after publication, so address reuse
cannot create mailbox ABA and no reclamation epoch/stub node exists.

`MailboxMessageNodeV1` is the exact 128-byte layout in the canonical ABI block.
Its payload pointer names a separately allocated immutable payload owned by the
same reservation; it is zero only for a zero-byte payload. COPY and MOVE are
mutually exclusive and exactly one is set; SYSTEM and REMOTE are orthogonal.
`allocation_bytes` includes the node, rounded payload and allocator metadata and
must equal the governor charge. Type and ownership descriptors select the sole
generated decode/drop plan. Reserved bytes, undeclared flags, charge mismatch or
a payload outside the reservation-owned allocation fail before ring publication.

The compiler-generated RFC 8785
`docs/contracts/actors/generated-sendable-registry.v1.json` is the sole type
universe for local mailbox construction and wire encoding. Its digest binds
each ReleaseDescriptor, serializer and local transfer mode. Recursive
admissibility is exactly TD-005-L `SendableV1`: depth 32, 4,096 visited items
and 65,536 encoded bytes. Each row also carries the separately generated
`RemoteCopySafeV1` flag. Local scalar-only immutable values use COPY; ownership
closures use MOVE. A remote route accepts only RemoteCopySafeV1 and always
uses an independent encoded copy.
ActorRef, Task, capability, pointer, closure or unregistered opaque values fail
before credit reservation. The compiler, mailbox runtime and wire generator
must consume the byte-identical registry; independently inferred type sets are
forbidden.

The reservation word is the sole mutable count/admission authority for its
mailbox. The ActorSlot mailbox-count area remains reserved-zero; diagnostics
derive read-only snapshots from both ring words after acquire loads and never
maintain mirrored counters. The reservation word uses CLOSED at bit 0,
producer count in bits 1..7,
message count in bits 8..17 and 16-byte payload units in bits 18..63. Producer
count is at most 64; message/byte limits are checked with overflow-safe CAS
before allocation. Enqueue order is exact:

1. validate ActorRef, generation and destination lifecycle;
2. validate payload type, size, sendability and ownership plan;
3. CAS-reserve producer, message and byte credits before allocation;
4. allocate and construct an unpublished node while source ownership remains
   provisional;
5. CAS-reserve the exact enqueue position `p`, accepting only
   `p <= UINT64_MAX - capacity`, where capacity is 256 for user and 512 for
   system mailboxes; the successful CAS writes `p+1` and is the sole position
   reservation, so concurrent producers repeat the capacity-specific guard;
6. complete the non-failing copy or consuming ownership commit into the
   reservation-owned node; the sender can no longer access a moved value;
7. in the same no-safe-point section, write the pointer and release-store the
   cell sequence for `p`, publish notification state, then release the producer
   reservation.

Allocation, construction, position exhaustion or ownership-plan failure rolls
back every count credit before owner commit; a position is reserved only after
allocation and before the generated nonfailing commit. Unexpected worker death
between position reservation and cell publication is process-fatal, and no
Actor safe point is reachable. The consumer acquire-loads a published cell. A
normal receive MOVE-transfers the payload into the non-Sendable `received`
owner and clears node ownership; cleanup, poison or terminal drain instead runs
the generated DROP plan exactly once. It then clears the cell pointer,
release-stores sequence `p+capacity`, and only afterward release-CAS-decrements
the exact message and byte credits. Thus a producer cannot reuse logical credit
before the physical cell is reusable. The empty node is reclaimed last; no
producer can still name it.

The sole `ActorSlotV1.waiter_word` stores IDLE/ARMING/PARKED/NOTIFIED in bits
0..1, kind NONE/MAILBOX/TASK_JOIN/TASK_SCOPE in bits 2..3, and a nonzero
nonwrapping 60-bit generation in bits 4..63. `ActorWaitTargetV1` occupies slot
bytes 480..511. MAILBOX keeps all target bytes zero. TASK_JOIN names the target
Task slot, complete generation, join generation and completion incarnation;
TASK_SCOPE names the process-unique owner-major physical scope-row ordinal,
complete generation, waiter generation and observed scope epoch. The target
kind and waiter kind must agree; no shared global scope pool exists.

The owner fills and release-publishes a non-MAILBOX target before CASing exact
IDLE/NONE to the fresh ARMING kind. It then acquire-rechecks the corresponding
mailbox, Task-result or scope predicate, saves context, fills the one generic
Kernel WAIT handoff and switches to the scheduler stack. The trampoline
rechecks the same complete predicate and target. If work already exists it
selects RESCHEDULE or TERMINATE; otherwise it CASes matching ARMING to PARKED
and exact RUNNING to WAITING. No scope row, join component or Kernel object is
a second waiter.

User mail wakes only MAILBOX. During TASK_JOIN or TASK_SCOPE it publishes the
cell, latches DEFERRED_USER_MAIL/PENDING and cannot create a second ticket; the
owner transfers that latch before WAIT returns. A Task event may notify only
the exact TASK_JOIN target. A scope event may notify only the exact TASK_SCOPE
target. DEADLINE, CANCEL and TERMINAL are compatible with every waiter kind,
but must first install and authenticate their generation-bound cause. Other
nonterminal system work queues without substituting the current predicate.

A producer racing while lifecycle is RUNNING sets PENDING and matching
NOTIFIED, forcing the scheduler lifecycle CAS to fail. A producer observing
release-published WAITING uses the existing unique wake ticket; SCHEDULED
already owns it. After successful RUNNING acquisition, the owner acquire-
changes matching NOTIFIED to IDLE/NONE and only then clears the immutable
target in one no-safe-point section. Ticket publication increments the target
Kernel worker's complete `park_epoch`; it never creates a second Actor waiter.
A stale generation, mixed target or failed authority recheck is corruption
before target access. Waiter-generation exhaustion retires the Actor.

For a Task whose membership cause lease has closed, the exact scope owner is
the CANCEL|TERMINAL producer. It uses these same waiter and ticket RMWs before
setting Task lifecycle terminal flags. ARMING/PARKED is converted to NOTIFIED,
NOTIFIED is coalesced, RUNNING receives PENDING, SCHEDULED keeps its ticket and
WAITING is scheduled by the sole reserved ticket. Concurrent mailbox, Task,
scope and deadline producers arbitrate on the same waiter and ticket words; no
direct WAITING shortcut, second terminal ticket or safe-point polling exists.

Cleanup CAS-sets each mailbox reservation CLOSED, rejects new reservations and
waits through bounded cleanup turns for producer count zero. It consumes until
dequeue equals enqueue and message/byte counts are zero, clears each pointer
and advances each sequence before dropping ring storage. Queue generation
increments only after the closed ring is empty and no producer exists; wrap
retires the Actor. Only final CLEANUP_RUNNING may publish Actor CLOSED. Mailbox
ABA, stub reclamation, mirrored count authorities, untagged waiter state and
plain shared loads/stores are forbidden.

## 9. System events and supervision

The normative relation, system-event, local-registry and supervisor design is
`docs/architecture/actor_relations_supervision_v1.md`, decision TD-005-RS.
Its canonical physical ABI SHA-256 is
`f6cf13a0bfaa446e13209be0f9312269723dd025b1cf4cc77a17e9a20bcf16ee`.
This section supplies parent limits only; an implementation cannot infer a
different lifecycle, layout, race rule, restart order or escalation policy.

Relation creation reserves terminal-event credit before activation. System
credit is released only by system-lane head consumption of the corresponding
EXIT, DOWN, NODE_DOWN or INTERNAL_TERMINAL_INTENT event, or by the
pre-publication relation-cancellation path that wins RESERVED to CONSUMING.
User code cannot name or construct system envelopes.

The system pool is 16 MiB or 262,144 events, whichever binds first. It contains
4,096 emergency terminal credits. At most 512 system events may queue per
Actor. Exhaustion rejects relation creation; it never drops an already owed
terminal event.

An Actor has at most 32 links, 128 monitors and 32 node watches. Process-wide
caps are 65,536 link endpoints, 131,072 monitors and 32,768 node watches.
Supervision allows five restarts in ten seconds, resets after 60 stable
seconds, and applies full-jitter exponential backoff from 100 ms to five
seconds. Child shutdown is bounded to five seconds before escalation. The
deadline outcome is fail-stop `exit_group(70)` with live state pinned until
process exit; force reclaim, slot reuse and replacement before proven CLOSED
are forbidden.

## 10. Remote delivery semantics

Local FIFO ordering is per sender-to-destination stream. Remote ordering is per
`{source_ref, destination_ref, stream_epoch}`. The sender allocates a stable
message ID and retains it across retries.

The receiver performs authentication, frame, route, node-epoch, schema,
payload, decode-allocation and mailbox reservations before commit. ACK is sent
only after receiver allocation and mailbox commit. A duplicate committed ID is
not enqueued again and receives the same ACK. NACK before commit is definite
failure and sender ownership remains unchanged.

If a timeout occurs after commit might have happened, the result is
`delivery_indeterminate`. This outcome is possible only for a descriptor whose
registry row is RemoteCopySafeV1. The sender retains its source value while the
independently copied receiver value may have been processed. The guarantee is bounded
at-most-once mailbox acceptance within the deduplication window. Exactly-once
execution and exactly-once side effects are explicit nonclaims.

Before remote encode or credit reservation, the compiler and runtime both
require the exact RemoteCopySafeV1 registry flag. Islands/regions,
capabilities, external handles, unsafe provenance and unflagged opaque types
return `protocol_mismatch` with the original owner. The source `send_typed`
call waits for the definite ACK/NACK outcome only by
cooperatively parking its current Actor frame through the Kernel ticket
protocol; the reactor and CPU completion path resume it, and no OS worker
blocks. A non-Actor caller may send locally but a remote route returns `invalid`
before encode. Cancellation or shutdown observed before reactor handoff returns
`canceled` or `shutdown` with the original owner. After handoff, ACK loss,
cancellation, shutdown or the fixed 30-second delivery deadline returns
`delivery_indeterminate` with that original owner and no automatic retry after
return. An authenticated pre-commit NACK maps to its definite status. The
receiver can own only its independently decoded copy.

## 11. Network bounds and failure behavior

- active nodes: 1,024;
- immutable routes: 131,071;
- connections: two per node, 2,048 total;
- local node-agent sessions: 256;
- canonical frame header: exactly 256 bytes;
- payload: at most 65,536 bytes;
- decoded frame: at most 65,792 bytes; stream record: at most 65,796 bytes;
- rounded frame allocation credit: at most 66,048 bytes;
- connection queue: 256 frames and 8 MiB;
- broker buffers: 256 MiB process-wide;
- active delivery streams: 64 per Actor, 1,024 per route and 65,536 total
  inbound plus outbound;
- stream table entry: 128 bytes; table storage is at most 8 MiB;
- in-flight messages: 64 per stream;
- retry: 100 ms, factor two, five-second cap, full jitter, ten attempts and
  30-second elapsed cap;
- delivery TTL: 30 seconds;
- deduplication: 120 seconds, 64 MiB or 524,288 entries globally, and 4,096 per
  stream;
- reorder window: 64; a five-second gap fails the stream;
- heartbeat: two seconds; suspect at six; down at ten.

A stream entry carries a nonzero nonwrapping u64 epoch, both Actor generations,
route/node epoch, sequence window, in-flight/retry counts, last activity and
dedup parent. A stream with zero in-flight/retry/reorder/dedup references is
reclaimed after 120 seconds of monotonic inactivity. Route down closes all its
streams after deterministic failure delivery; a tombstone remains for the
120-second dedup window. Count/byte/table credit is reserved before entry
allocation. Epoch exhaustion permanently retires the stream key. The 65,537th
stream, premature reclamation and a stream resurrected with an old epoch fail
before frame allocation.

Every bound is checked before mutation. Overflow closes or rejects the narrowest
affected stream/connection/operation with a typed error. Authentication,
identity, schema or epoch mismatch is fail-closed and must not allocate an
Actor payload or mutate a mailbox.

## 12. TLS identity and revocation

Inter-node transport uses TLS 1.3 with mutual authentication and exact ALPN
`tetra-actor-v1`. TLS 1.2 or older, plaintext, 0-RTT, resumption tickets and
fallback are forbidden. Each leaf has exactly one URI SAN:

```text
spiffe://tetra/cluster/<canonical-lowercase-uuidv4>/node/<canonical-u32>
```

DNS, IP and additional URI SANs reject. The canonical SAN bytes, signed
membership row, route mapping and HELLO cluster/node identity must all match
before Actor traffic is admitted. The offline cluster-authority key, TLS root,
membership key and revocation key are distinct Ed25519 authorities; equal key
IDs, public bytes or epochs reject.

The TLS root is a path-length-one CA with at most ten-year lifetime, its online
intermediate is path-length zero with at most 30-day lifetime, and non-CA
client/server leaves live at most 24 hours with at most five minutes skew. RSA,
P-256 and mixed-algorithm chains reject. Private key material is exposed only
through the opaque locked signer contract in `trust_bootstrap_v1.md`; it never
enters argv, environment, a generic key API, report or log. Handshake timeout
is five seconds.

Cluster authority, membership and revocation inputs are strict RFC 8785 JSON
with detached Ed25519 signatures and the exact schemas in
`security_privacy_v1.md`. Membership and revocation versions are independent,
strictly increasing nonwrapping u64 values; equal version requires byte-
identical canonical JSON and signature. Each snapshot is at most 1 MiB and
10,000 rows, and valid at most 24 hours. Invalid or rollback input never
replaces last-good and makes readiness false. Expired last-good state rejects
new sessions and closes existing ones. Recheck occurs at least every 60 seconds
and on each HELLO; a newly revoked peer closes immediately and emits one
NODE_DOWN per connection epoch.

Wire schema identity is a 128-bit SHA-256 prefix backed by a negotiated full
256-bit registry digest. Prefix collision or a missing full-digest row fails
before allocation. `security_privacy_v1.md`, `trust_bootstrap_v1.md` and
`actor_distribution_v1.md` are the versioned authorities for the complete
manifest, credential and peer-session preimages; this runtime cannot weaken
them.

## 13. Reactor, filesystem and Surface Host

Exactly one Kernel reactor owns socket readiness, timers and watch readiness.
It has 32,768 operation and 32,768 completion slots. An Actor may own at most
eight outstanding reactor operations.

Regular-file operations use the four persistent Kernel blocking workers. Their
queue has 256 descriptors and a structured scope may own at most 32. File paths
are at most 4,095 bytes. A whole-file operation is limited to 64 MiB. There are
at most 8,192 watches and 65,536 pending watch events. Capability, traversal,
symlink and embedded-NUL validation occurs before submission.

Blocking threads have zero FS/r15, no WorkerBinding and no memrt access. A CPU
worker allocates and pins each bounded descriptor buffer before submission and
consumes the completion after return.

The Kernel descriptor owns `PinnedBufferLeaseV1` from successful submission
until a CPU completion handler acquire-consumes the completion and releases the
pin. An Actor scope owns only the logical operation handle. Reactor and blocking
threads may access the prevalidated buffer but cannot release, resize or
reallocate it. Descriptor storage, CPU owners, memrt and pins remain live until
descriptor, completion and pin counters are all zero. The 30-second timeout wins
only through the atomic shutdown latch and immediately invokes the fail-stop
path; no destructor, unpin, detach or unmap follows a winning timeout.

Kernel owns one fixed `KernelScopeOperationBindingV1[33024]` mapping. Rows
0..32767 correspond to reactor descriptors and rows 32768..33023 to blocking
descriptors. Each 64-byte, 64-aligned row stores its independent 48-bit
generation, exact descriptor handle, operation cookie, complete owner
generation, process-unique owner-major `ScopeRefV1` and full previous/next
binding handles. Its
handle is `generation:u48 << 16 | row_plus_one:u16`; control bits 8..15 are
zero. The exact mapping is 2,113,536 bytes and is charged to the Kernel root,
never Actor scope storage.

The authenticated CPU submitter reserves the spawn-retained immediate-scope
receipt, binds the row before nonfailing prepared submit and owner-links the
complete handle. A scope owns at most 32 combined reactor/blocking operations.
Auxiliary completion validates and mutates only Kernel-owned descriptor and
binding bytes. The CPU completion owner CASes CONSUMING, authenticates the
retained receipt and complete authenticated owner-major `ScopeRefV1`, publishes
the logical result,
owner-unlinks, releases counts, pins and that receipt, then scrubs and frees or
retires the binding. Descriptor reuse is legal only afterward. A higher row
generation proves old-lifecycle release but grants no successor access; lower,
wrapped, zero or same-generation illegal state is fatal corruption.

Kernel also owns one fixed 548,864-byte `KernelDeadlineServiceV1`. Each of the
4,097 execution owners binds one generation-tagged 128-byte node before its
execution identity is published. The owner reduces its 32 scopes plus exactly
one active wait to a maximum 33-candidate minimum. Supervisor child stop wins
an equal timestamp, followed by ascending scope local index and then timed
receive, Task join or supervisor backoff. An elapsed candidate executes locally.

The CPU owner fills an inactive desired lane, release-publishes the checked
selector and request sequence, release-sets its dirty bit and wakes the existing
Kernel control eventfd only on zero-to-one. The sole reactor uses one returned-
old `fetch_and` per selected dirty word, applies at most 64 owners, fires at most
64 due owners separately, double-reads controls around the atomic payload and
alone mutates the heap, reverse index and one absolute timerfd. Selected busy
completion is re-dirtied. After every quantum/eventfd read it scans all 65 words
and compares fresh time with the minimum; dirty or due work forbids epoll sleep.
It publishes READY, FIRED and the ready bit in order.

A CPU selector uses returned-old `ready.fetch_and(~bit, acq_rel)`; only the
bit-one winner reads/rechecks events and notifies. The exact owner claims READY,
revalidates full generations, rescans current sources and performs only the
first-cause CAS. It then publishes CONSUMED, CONSUMED_ACK and a new desired
minimum. Only the reactor clears matching FIRED/ACK and advances to next-
generation EMPTY or terminal RETIRED. Unbind requires reactor publication of
QUIESCED before final ACK/ready and owner payload clear; the reactor never
touches that generation afterward. Request maximum is final disarm only. No
Actor path allocates a per-scope timer, public descriptor, second timerfd,
polling clock, scheduler, reactor, waiter or thread.

Surface Host IPC uses the same reactor and bounded descriptors. Actor workers
never perform connect, read, write, poll or busy retry directly. Host crash,
partial frame, slow consumer and event storm resolve through typed completion,
cancellation or bounded backpressure.

## 14. Process resource limits

`ActorResourceGovernorV1` first reserves a one-GiB committed process parent and
then a child class. The Actor-owned reserved-virtual parent is two GiB. Child
rollback/release precedes parent rollback/release. Child caps are intentionally
oversubscribed; simultaneous committed bytes can never exceed one GiB.

Child committed caps are stacks 512 MiB usable, state/Task regions 512 MiB, user
mailboxes 256 MiB, network/broker 256 MiB, deduplication 64 MiB, system lanes
16 MiB, pending external I/O 256 MiB and reactor payload 64 MiB. The state/Task
class seals, in order, the exact 67,108,864-byte relation-metadata subledger,
the 1,048,576-byte `ActorTaskOwnedRegionV1[4096]` component of the composite
arena and the 46,153,728-byte structured-scope mapping. The immutable fixed
reservation is 114,311,168 bytes and leaves 422,559,744 bytes for dynamic
Actor state, Task payload and Task results. Failure releases scope,
owned-region and relation reservations in reverse order before parent rollback.
All three are inside charge index 1; no ninth charge entry exists.
Admission failure returns `E_ACTOR_RESOURCE_COUNT`,
`E_ACTOR_RESOURCE_CLASS_LIMIT` or `E_ACTOR_RESOURCE_PROCESS_LIMIT` before
allocation or queue publication.

The parent includes Actor/Task mutable mappings, stacks, state, Task payload and
result regions, mailboxes, network/reactor/file payload, allocator metadata and
pre-transfer staging. It
excludes readonly code/libraries, separately governed memrt caches, transferred
Surface Host memory and GPU device memory. Full process/cgroup RSS evidence
still includes all exclusions.

Mailbox ring metadata is a separate fixed 50,855,936-byte (48.5 MiB) maximum:
16,777,216 bytes for 4,096 user rings, 33,554,432 bytes for 4,096 system rings
and 524,288 bytes for their two 64-byte ring headers. It is charged to the
one-GiB parent before Actor publication and is not counted as message payload.
Active stream table storage is charged to the network child and parent.

The physical Actor/Task registry is one 3,670,016-byte mapping of 4,096
`ActorTaskSlotRecordV1` rows. Accounting assigns its 2,097,152 ActorSlot bytes
and 524,288 TaskJoinWaiter bytes to the Actor runtime root, and its 1,048,576
owned-region bytes to STATE_TASK_REGION. The mapping is reserved and mapped
once, never grows or relocates and is unmapped once by the external teardown
plan; the accounting split never permits a second mapping or second unmap.

The separate 262,144-byte `ActorShadowContextV1` sidecar is charged to the
Actor runtime root before admission. Its 268,435,456 usable shadow-stack bytes
and 16,777,216 kernel shadow-guard bytes are charged together with the
268,435,456 usable normal-stack bytes and 33,554,432 explicit normal guards.
Per-Actor admission reserves both 65,536-byte usable stacks plus all guards as
one rollback unit before either mapping; it cannot publish a normal-only
context. The STACK class caps usable Actor bytes at 536,870,912. Guards are
separate reserved-virtual charges under the one-GiB stack parent and the two-
GiB virtual parent; neither may be hidden in metadata or borrowed by another
class.

TD-005-SS adds one exact 46,153,728-byte structured mapping after the
owned-region reservation: 4,096 registry bytes, 1,048,832 owner-row bytes,
41,953,280 scope-row bytes, 786,432 membership bytes, 2,359,872 completion-
index bytes and 1,216 required-zero tail bytes. Kernel separately charges the
2,113,536-byte scope-operation binding mapping and 548,864-byte deadline
service to its execution root. None of these fixed bytes is borrowable by
dynamic state or another class.

TD-005-RS adds one exact 67,108,864-byte relation-metadata subledger inside
STATE_TASK_REGION. It uses 65,667,072 bytes of fixed records, pages, route heads
and allocator indexes and keeps 1,441,792 bytes as permanently unavailable zero
tail. Relative to the initial child contract, 2,048-byte child-runtime pages add
1,048,576 bytes and NodeWatchRouteHeadsV1 adds another exact 1,048,576 bytes.
The separate 16,777,216-byte SystemEvent pool remains charged only to
SYSTEM_LANE. These charges are reserved before Actor publication and cannot be
borrowed across subledgers.

- live Actors plus Tasks: 4,096 shared slots; no independent Task allowance;
- ActorTaskSlotRecord: 896 bytes, alignment 64, 4,096 stable composite rows;
- ActorSlot: 512 bytes at composite offset 0, ordinary Actor or TASK kind;
- TaskJoinWaiter: 128 bytes at composite offset 512, never a separate mapping;
- ActorTaskOwnedRegion: 256 bytes at composite offset 640, one variant union;
- per Actor/Task stack pair: 65,536 normal bytes, two 4,096-byte normal guards,
  65,536 shadow bytes and the kernel shadow guard; admitted atomically;
- state/Task dynamic storage: 8 MiB per object and 422,559,744 bytes
  process-wide after all three fixed subledgers;
- Task payload: 8 MiB; terminal result region: 8 MiB; both charged to state;
- user mailbox: 256 messages and 262,144 bytes per Actor;
- user mailbox storage: 256 MiB process-wide;
- payload: 65,536 bytes, charged with 16-byte rounding;
- serializer: 4,096 items, nesting depth 32 and 262,144 decode bytes;
- activation tickets: 4,096 shared by Actors and Tasks;
- total runtime-created threads: `P + 5`, where `P <= 64` Kernel CPU workers,
  four blocking workers and one reactor.

A lower configured cap is allowed only where the schema marks it adjustable.
Raising a frozen cap requires a new decision version plus capacity, RSS,
fairness, failure and compatibility evidence.

## 15. Shutdown and stuck I/O

Shutdown first acq_rel-CASes the structured-scope registry from ACTIVE to
QUIESCING. That transition closes scope-open, Task-spawn and scope-I/O
admission, but preserves every row, generation and wake authority. The
coordinator then walks only generation-checked `ActorSlotV1.scope_owner_root`
and coordinator owner-root heads. For every live Actor, Task and coordinator
root it
installs `RUNTIME_SHUTDOWN` through the normal first-cause CAS before waking
the exact TASK_SCOPE target. Each awakened owner performs its bounded tree
drain and walks only the complete Kernel binding handles in each scope's
owner-linked list, at most 32 per scope. Every handle authenticates the
33,024-row Kernel table and retained immediate-scope receipt before cancel or
consume. No global descriptor, binding or ActorSlot scan is a cancellation
algorithm.

After every owner root is gone, the scope proof is exact: `live_scope_count`
and every `live_scope_bitmap` is zero; each `retired_scope_bitmap` equals the
mask derived from rows whose state is RETIRED; every other row is FREE.
Memberships, parent/owner lists, completion indexes and retained receipts are
zero; every owned-region union is EMPTY or RETIRED; every Actor wait target is
zero and the coordinator wait word is IDLE with zero payload. Retired rows are
not recycled to make evidence pass.

Shutdown then joins Surface and Actor turns, closes network admission,
cancels and consumes every Kernel scope binding, then disarms all 4,097 deadline
owners and drains dirty/ready bits, heap entries, FIRED, CONSUMED_ACK and
QUIESCE_ACK. CPU completion owners, memrt, receipts, pins and buffers remain
live until the Kernel proves zero external descriptor, completion and pin
references. The reactor removes and closes the singleton deadline timerfd only
after that proof; blocking workers quiesce and join afterward.

The exact cross-runtime teardown order is fixed. After the reactor and blocking
workers join and all Actor turns, tickets and descriptors drain, the coordinator
closes Actor, Surface and Blocking domains in that order. Each CPU helper drains
bounded memrt maintenance, retains its absolute memrt TLS base, restores
FS to zero, performs the memrt-owned full-word detach CAS, clears `r15` and
release-exits. The retained physical-ID-1 main acquire-joins every helper
clear-tid word. `P=1` follows the same sequence with zero helpers. Main then
proves every sidecar row FREE or CLOSED with retained nonzero slot/map
generation, zero context/range/token payload and no hardware SSP in a former
Actor range. It freezes, scans and singly unmaps the 262,144-byte sidecar,
finalizes its receipt, releases its exact charges and publishes
CHARGE_RELEASED. Only afterward does main freeze, scan and singly unmap, in
declared order, the 46,153,728-byte structured mapping, the relation metadata
and SystemEvent mappings, and the 2,113,536-byte Kernel binding and 548,864-byte
deadline-service mappings. The 3,670,016-byte Actor/Task composite mapping
remains bound for the external teardown plan. Main then closes every remaining
nonprocess Memory domain, performs its ordinary memrt-owned absolute-base
detach, and continues final trim, freeze, root and external teardown. Actor
never reads, copies or serializes memrt `%fs:56`; no auxiliary replacement or
joined-main continuation is legal.

The retained main is the sole writer of the 64-byte, 64-aligned
`ActorSidecarTeardownControlV1` at terminal-proof scratch bytes 13,504..13,567.
Offset 0 is one atomic `u64` with state in bits 0..7 and a nonzero,
nonwrapping teardown generation in bits 8..63; offsets 8, 16 and 24 hold the
authenticated sidecar base, exact extent 262,144 and nonzero mapping
generation; offset 32 holds the exact 32-byte sidecar-layout digest. Scratch
bytes 13,568..16,383 are a required-zero 2,816-byte tail. States are EMPTY=0,
PREPARED=1, SYSCALL_INFLIGHT=2, UNMAPPED=3, RECEIPT_FINALIZED=4 and
CHARGE_RELEASED=5; values 6..255 are corruption. Every transition is a strong
full-word CAS with acquire-release success and acquire failure.

Unpublished scratch starts EMPTY/generation zero with every other control byte
zero. V1 is single-use: retained main must write and authenticate the tuple and
strong-CAS exactly `EMPTY/0 -> PREPARED/1`. Teardown generation one is the only
legal published v1 value and every later transition preserves it. Zero after
PREPARED, any value other than one, scratch reuse and a second PREPARED
transition are corruption. A future reusable scratch or generation counter
requires a versioned successor ABI. This typed constant is not substituted
from mapping, memrt TLS, WorkerBinding, ActorSlot, TaskJoin, route, domain or
lifecycle generations.

The main publishes PREPARED and then
SYSCALL_INFLIGHT, leaves the terminal receipt state zero, and invokes raw
`munmap(base,262144)` exactly once. Syscall error or interruption is terminal:
there is no retry, valid receipt, charge release or group publication. Only
successful return permits UNMAPPED, after which the main writes the exact
unmap receipt bytes 0..123, writes its UNMAPPED2 terminal state last,
acquire-copies, revalidates and hashes the receipt, publishes
RECEIPT_FINALIZED, releases the exact sidecar charges,
publishes CHARGE_RELEASED and only then permits the dependent group receipt.
No receipt may claim success before the syscall and no charge may be released
before receipt finalization. Memory-root teardown continues through the Kernel
authority; the immutable external plan then owns the remaining top-level
mappings, including the composite. The main WorkerBinding remains
authenticated through SEALED. Each
non-blocking stage has five seconds; blocking I/O receives 30 seconds; total
evidence budget is 60 seconds.

Regular-file syscalls are cooperatively cancellable only before entry and after
return. If a syscall does not quiesce within 30 seconds, the coordinator writes
the async-signal-safe diagnostic `blocking_io_quiescence_timeout` and invokes
`exit_group(70)`. It does not free the auxiliary thread's Kernel domain, stack
or referenced buffers. Replacing the thread or pretending it joined is
forbidden.

Bounded destruction of an OS task stuck in an uninterruptible kernel/device
state is not claimed. Release calibration must demonstrate the supported
environment behavior while the fail-stop rule preserves runtime memory safety.

## 16. Required negative evidence

The release suite must reject or expose all of the following:

- saved or poisoned r15, `%fs:32` mismatch and migration with stale context;
- two workers running one Actor, duplicate ticket and steal during exit;
- close from READY, SCHEDULED, RUNNING, WAITING, CLEANUP_SCHEDULED and
  CLEANUP_RUNNING; close racing dequeue, claim, safe-point handoff and cleanup;
- lifecycle publication while the old worker is still on the Actor stack,
  duplicate cleanup, ordinary TURN redirect without terminal intent, cleanup
  on an Actor stack and stack unmap before all roots/counters reach zero;
- count/byte saturation, allocation rollback and close during producer publish;
- nonzero ActorSlot mailbox-count reserved bytes and any mirrored count update;
- untagged waiter, lost notification, mailbox ABA and stale generation;
- forged system event and exhausted relation credit;
- oversized, partial, unrecognized-version or slot-count-nine frame;
- stale route or node epoch, closed destination, 65,537th stream, premature
  stream reclamation and schema mismatch;
- uppercase/noncanonical/nil/wrong-version cluster UUID, SAN-to-wire cluster
  mismatch and route cluster substitution;
- CLAIMED ticket leak, stale-close CLAIMED transition, wake during RUNNING and
  foreign cleanup ownership;
- ordinary TURN at ticket generation `0xffe00000`, a configured terminal-work
  term above its canonical cap, count sum other than 279,605, derived bound
  other than 1,328,181, watchdog above 1,400,000, cleanup early/busy requeue
  without progress, terminal ticket wrap/replacement and live state at the
  watchdog;
- first activation without a published ticket, runnable READY, close during
  initial publication, a registry-visible READY row, rollback after ActorRef
  publication, and user/system notification against different waiters;
- ACK loss, duplicate message, expired TTL and reorder gap;
- revoked, expired, wrong-node or plaintext transport;
- blocking Actor syscall, Host partial IPC and renderer backpressure;
- filesystem traversal, symlink, NUL, oversize, queue and stuck-I/O cases;
- a fifth blocking worker, second reactor or any second scheduler pool;
- stale SHA, profile, schema, toolchain or environment evidence;
- unrecognized terminal reason, nonconserving resource charge, reserved cleanup bit,
  ready-queue kind/ticket mismatch and ready age above 64;
- ActorRef used as Task or Task used as ActorRef, a nonzero Task route, u32
  generation truncation, second Task table/ticket pool and double join;
- Task payload/result at 8 MiB + 1, timed join claiming a result, ordinary
  Actor with TASK kind, Task with mailbox storage and slot-kind mutation;
- zero, mixed, stale or cross-domain ActorSlot allocator authority; READY
  without both ACTIVE Memory binding fields; TLS/default-domain substitution
  after migration; hidden Memory CallABI v2; and i64 Task result widening;
- owned-region union wrong slot/ref/full generation, stale ownership epoch,
  copied owner, forged owner digest, state alignment above 16, null zero-state root,
  allocation domain/authority substitution and usable extent below
  `max(1,state_bytes)`;
- publication before ACTOR_OWNED, pointer access outside an acquire-validated
  owner state, generated drop through a function pointer, repeated
  `drop_begin`, recoverable failure after drop begin, and row reuse before
  `drop_finish` plus complete scrub;
- ACTOR_RESERVED direct EMPTY with a nonzero child-domain pair, local close
  returning non-OK, and a supervisor repeating a prefix drop already completed
  by the factory RESOURCE_EXHAUSTED leaf;
- compiler/runtime/wire Sendable registry mismatch, forbidden handle in a
  message, depth 33, item 4,097 and payload 65,537;
- RemoteCopySafe flag mismatch, nested island/capability/external resource on a
  remote route, and indeterminate delivery for an unflagged descriptor;
- two concurrent Task joins as raw corruption, timed join racing RESULT_READY,
  stale Task slot, wrong component index/generation, Actor-kind waiter payload,
  missing Actor/coordinator wake bridge, RESULT_READY without complete result,
  second claim, premature component reset and free-list admission before CONSUMED;
- Actor TASK_SCOPE arm racing an ordinary mailbox enqueue before and after
  ARMING, ordinary user mail waking PARKED/TASK_SCOPE, a target cleared before matching
  IDLE/NONE, a mixed scope/waiter generation, and any second scope waiter;
- preemption at every Task terminal publication boundary, including LIVE before
  TERMINAL_PUBLISHING, the legal TERMINAL_PUBLISHING+EMPTY transient, result
  BUILDING, EVENT_READY, RESULT_READY, lifecycle CLOSED and wait NOTIFIED;
  claim without the complete event/result/domain predicate, clearing a bit seen
  before RESULT_READY, LIVE+BUILDING and row reuse while terminal publication;
- cancel immediately before and after Task stack switch; an owner wake while
  the old worker is stalled before switch; stall before/after WorkerLocal clear;
  any old-worker Task/composite/candidate access after READY; natural-return
  READY exactly once; pre-execution READY on a worker different from the scope owner;
  pre-entry candidate construction after READY or wake before ticket DORMANT; wrong worker,
  stale owner generation or wrong scope receipt claiming READY; duplicate READY
  publisher or finalizer; direct RUNNING/SCHEDULED to TASK_FINALIZING; worker
  death before READY, after READY and after owner claim; state 11 on an Actor or
  with nonzero worker ID; and exhaustive CAS-boundary interleavings proving no
  Task executes or finalizes on two workers;
- every natural/pre-entry/owner-claim full READY word and generation boundary;
  READY at maximum generation, missing owner-claim increment reserve, lifecycle
  FINALIZING before membership TERMINAL_PUBLISHING, owner claim while
  CAUSE_PUBLISHING is one, or rollback to LIVE after lifecycle-CAS failure;
- cause publisher stall before/after CAUSE_PUBLISHING lease CAS, Task-bit OR and
  flag clear while finalizer reaches EVENT_CONSUMING/UNLINKING; finalizer leaving
  LIVE with the flag set; duplicate producer bit write; post-clear stale OR; or
  producer death treated as recoverable;
- cause-ready owner scan of RUNNING, SCHEDULED+QUEUED and WAITING at every CAS,
  ticket and credit boundary; WAITING stranded without publication; a second
  ticket; claimed TURN missing its lifecycle reload; reservation leak on CAS
  loss; foreign direct finalization; or reliance on Task self-poll;
- cause-ready wake versus matching ARMING/PARKED/NOTIFIED for MAILBOX, TASK_JOIN
  and TASK_SCOPE, plus concurrent mailbox, Task, scope and deadline producers;
  unmatched target acceptance, duplicate notification, stable WAITING+ARMING or
  any ARMING/PARKED waiter left behind a terminal TURN;
- TERMINAL_PUBLISHING CAS loss against cancel/handle-drop flag mutation, illegal
  HANDLE_LIVE/AUTO_DROP modes, every forbidden membership predecessor, and
  transfer retry that changes membership, counters or the bit;
- preemption after JOIN_CLAIMED or DROP_CLAIMED, EVENT_OBSERVED, CONSUMED,
  Task-domain close, reservation release, UNLINKING, bit clear and EMPTY;
  counter mismatch or slot reuse before CONSUMED+EMPTY+bit-zero+idle-component;
- timed join at current `UINT64_MAX-1`, final blocking wait at `UINT64_MAX`,
  generation zero or first arm other than two, pre-arm byte mutation, direct
  terminal-to-IDLE cleanup, cleanup from PARKED/SNAPSHOTTING, two cleanup
  writers, a loser writing target/component bytes, result publication that
  drops CLEARING, a post-IDLE old-owner store, cleanup-owner death treated as
  recoverable, transfer BUSY/BUDGET rearm and wait-generation wrap/decrement/
  reuse;
- a scope I/O completion whose descriptor names a sibling scope with the same
  row generation, stale Kernel binding handle or binding-generation reuse,
  33rd live binding in one scope, completion after scope recycle, and Kernel
  operation-cookie substitution;
- structured shutdown with one retired row or binding, a literal-zero bitmap
  assertion instead of the row-derived retired mask, nonzero deadline-service/
  binding/wait-target state, dirty mapping release and a late Kernel
  completion;
- deadline publication before/during/after selected `fetch_and`; two desired
  selector toggles during snapshot; unselected dirty-bit loss; selected busy
  state not re-dirtied; eventfd drain followed by epoll with backlog/due work;
  ready returned-old loser reading/notifying; READY overwrite or two delivery
  claimers; heap duplicate/reverse-index mismatch; 4,097 simultaneous expiry
  under dirty churn in 65 productive fire quanta; stale timer readiness, exact
  legal EAGAIN, short read and settime fault; stale owner generation;
- QUIESCING at every fire state, reactor write after QUIESCED, dirty against
  QUIESCED, request final reserve misuse, completion final ACK attempting EMPTY,
  node retirement before QUIESCED, generation substitution, and shutdown at
  each service state while proving one timerfd and zero public descriptors;
- a remote send blocking its OS worker, non-Actor remote send, cancellation or
  shutdown on both sides of reactor handoff, and 30-second ACK loss.
- sidecar unmap by a helper or replacement thread, a second raw `munmap`, a
  valid-looking receipt before successful syscall return, retry after syscall
  error or crash, charge release before RECEIPT_FINALIZED, group publication
  before CHARGE_RELEASED, a nonzero byte in the 2,816-byte scratch tail, or any
  Actor access to memrt `%fs:56`;
- a cleanup result transition other than `EMPTY -> BUILDING` or
  `BUILDING -> RESULT_READY`, a third compatible CAS loss, a fourth cleanup CAS
  attempt, or a transfer/join/drop state while CLEARING;
- teardown generation zero after PREPARED, any v1 teardown generation other
  than one, generation reuse, a second PREPARED, main detach before all six
  unmap transactions finish, or a helper/auxiliary successor performing one;
- for each of the six Actor unmap receipts: terminal state UNMAPPED2 before a
  successful raw `munmap`, publication before acquire-copy/recheck/hash,
  release of charges before receipt finalization, retry after error/crash or
  dependent group publication from an invalid receipt.

Race suites run three times. Every declared fuzz target runs for at least 30
minutes. The mixed 4,096-Actor campaign runs two hours and injects each defined
fault at least once per ten-minute epoch. `/proc/self/task` must never exceed
`P+5` for the runtime process.

## 17. Evidence and invalidation

The V1-085 capability report registry has exactly fifteen ordered JSON rows;
there is no fourteen-row compatibility mode and no hidden supporting-input
registry. Row 9 is the V1-068T implementation producer:

1. `actor-broker-deployment.json`;
2. `actor-cluster-membership.json`;
3. `actor-distributed-runtime-v2.json`;
4. `actor-mailbox-memory.json`;
5. `actor-runtime-integrated.json`;
6. `actor-scheduler-linux-x64.json`;
7. `actor-structured-concurrency.json`;
8. `actor-supervision.json`;
9. `actor-terminal-proof.json`;
10. `actor-transport-security.json`;
11. `benchmark-rust-c-parity.json`;
12. `flagship-native-app.json`;
13. `linux-x64-cet-product-closure.json`;
14. `surface-native-host.json`; and
15. `surface-text-filesystem-app.json`.

Every row records schema version, producer and validator digests, source commit
and tree state, decision/profile digests, toolchain and environment profile,
command argv, input digests, monotonic timestamps, exit status, measured values
and artifact digest. V1-086 consumes all fifteen artifact hashes and readiness
states. Markdown summaries, historical reports, templates and synthetic
fixtures are not rows or approvals.

V1-068T owns the terminal implementation, closed schemas, independent
arithmetic parser, cap-minus/exact/plus fixtures, exhaustive state-machine
schedules, fault/race/crash harnesses and a real required-handle `0x15` run
marked `DEVELOPMENT_NONPROMOTABLE`; synthetic `0x1f` is boundary evidence only.
V1-078 is the first real `0x1f` software-promotion producer and must consume
the exact D24, Surface, filesystem, broker, security, static-Actor and terminal-
Actor inputs. V1-080 and V1-084H replay that same producer generation. Static
V1-068 remains a direct input to V1-078, V1-080 and V1-085; V1-068T is a
separate direct outcome input to those same consumers.

Changing any producer, validator, schema, ABI, ActorRef layout, node identity,
mailbox algorithm, memory ordering, resource limit, runtime source, command,
toolchain or environment profile invalidates the affected row and every
transitive aggregate. A final row may be regenerated only from the candidate
commit in a clean tree. Copying or renaming an old report never refreshes it.

## 18. Migration order

1. Freeze generated two-slot ActorRef/Task handles, shared slot kinds, route,
   frame, Sendable registry and report schemas.
2. Replace context ownership at one worker and prove r15 invariants.
3. Implement the shared composite Actor/Task rows, their embedded owned-region
   union and generated direct cleanup, then M:N exclusivity at two workers and the
   exactly-one Task result claim.
4. Add bounded sequence-ring mailboxes and rerun memrt conservation evidence.
5. Add structured concurrency, relations and local supervision.
6. Generate the wire schema before integrating the native decoder.
7. Build node agent, membership, delivery and authenticated transport.
8. Move filesystem and Surface Host blocking paths into Kernel domains.
9. Run incremental adversarial checkpoints after scheduler, mailbox,
   supervision, transport, application and packaging integrations.
10. Promote only same-commit P20, P21, P22 and P23 aggregates.

Compatibility preserves the opaque source type and the compiler-owned
two-slot `actor-ref-v2` representation. One-slot objects, existing 16-bit wire
identity, old frames and objects that preserve r15 are stale ABI objects and
must fail version/digest checks; they are never adapted silently.

## 19. Change control and residual nonclaims

This document may change only through a successor decision record with a new
source digest, compatibility boundary, migration plan, negative tests and two
independent internal architecture reviews. Such reviews are agent evidence,
not human approvals or signatures.

Residual nonclaims are exactly: production M:N and authenticated distribution
do not exist at the source commit above; remote delivery is not exactly-once
execution; OS uninterruptible-task destruction is not bounded; release claims
do not exist until their same-commit evidence rows pass. None of these
nonclaims delegates an architectural choice to the user.
