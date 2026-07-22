# Tetra Actor Relations and Supervision v1

Status: `DECIDED`

Decision ID: `TD-005-RS`

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

This document freezes the source API, physical ABI, ownership, lifecycle,
limits and failure semantics for v1 links, local/remote monitor records, node
watches, local names and local supervision. It is a normative child of TD-005
and TD-005-L and an ABI peer of TD-005-D. It specifies work to implement; it is
not evidence that the production implementation exists.

TD-005-SF is the normative child authority for restart-factory configuration,
the immutable program registry, direct dispatch, construction ownership and
the TOBJ v8 readonly image. Where the earlier factory prose in this document
was less specific, TD-005-SF supersedes it without changing relation or
supervisor scheduling ownership.

## 1. Problem and observed state

The repository has local lifecycle wrappers and a single-threaded model for
links, monitors and terminal events. That model has no symmetric-link
linearization authority, no generation-safe relation ABI, no complete
`demonitor` versus death rule, no registry revocation model and no exact
supervisor child ownership contract. The Actor v1 roadmap requires these
features on the M:N runtime, where an Actor can terminate concurrently with
relation removal, restart and registry lookup.

Extending the current arrays or wrappers without a new authority would allow
duplicate links, dropped terminal events, stale monitor substitution, a monitor
created after its target escaped terminal scanning, forced reclamation of a live
child or registry rebinding to an old ActorRef.

## 2. Provenance and review evidence

The decision was produced on branch `main` at source commit
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09`. The worktree was dirty; the six
deleted `dumps/*` files and all other user-owned changes were left untouched.

- `compiler/internal/actorsrt/supervision_model.go`:
  `3b5c80732b60d8285e5ff0de22cbd4a1a8e580b3f0bd065fc698b4ad2f8939cc`.
- `compiler/internal/actorsrt/actorsrt_core.go`:
  `09e155e55a1e3b1a0f1ac2f533538f7e1191138194faaf756addbb083338bf40`.
- `docs/spec/runtime/actors.md`:
  `c20ef687c2b6078b7d84e8f3e7510f19197f5bb5de3418a357c3dc641b2ace45`.
- `lib/core/actors/actors.tetra`:
  `e3d811ffe82728532f802ed2f870c3d965d05ccdc58c3b0d44abe23c5c27a6a4`.

Parent authorities are `docs/architecture/actor_runtime_v1.md` and
`docs/architecture/actor_language_api_v1.md`. The Actor runtime base physical
ABI digest is
`b5ce0e2a76a2020b7ef1dd0dd55e3e8291f8e69ed6649ba0923b09fc3ea6076c`,
and the independent kind-13 composite-layout digest is
`5ffd186a6b202c7de1b7792b340dfbabcc556d929c7a5b7d712f6f2b81f03461`.
The Actor language canonical source-API digest is
`0fd516062ea487887cfbf2e5482d90b27158c43478272b373cc4b391edb09bb9`;
its canonical physical ABI digest is
`a536a7feab89dfe02984051ad76ac15e546a69f6b219b919dc57c15bede5a211`.
Canonical parent digests, rather than full parent file hashes, keep the digest
DAG acyclic. Neither the Actor runtime base nor kind 13 consumes this
downstream relation digest. The final static kind-32 integrated contract joins
base, kind 13 and this relation digest later; the runtime document's normative
prose reference is not a canonical-hash edge. The authority manifest and
technical ledger bind full file bytes separately. A parent canonical digest
change invalidates this decision and all V1-067/V1-068 evidence.

The normative supervisor-factory child is
`docs/architecture/supervisor_factory_registry_v1.md`; its canonical contract
SHA-256 is
`58fe0a00e80baf84fb7b0cc4f50921321503a9b7d121c98611ad78c3c4b4b109`.
That digest is a leaf dependency of this physical ABI preimage. TD-005-SF does
not embed this parent digest, preventing a digest cycle.

TD-005-RS is the upstream canonical leaf for NodeIdentity bridge bytes,
NodeDownReason values, RemoteLeaseRootHandle encoding and remote-monitor record
shapes. TD-005-D consumes this canonical digest and owns authenticated network
lifecycle; RS does not embed the downstream D file/canonical digest. Full file
bytes are joined only by the authority manifest and ledger, avoiding a peer
digest cycle.

Independent evidence contributors and reviewers are `/root/p06_actor_runtime`,
`/root/p04_memory_tls_abi`, `/root/p09_security_privacy`,
`/root/p15_feasibility_critic`, `/root/cross_contract_finalizer_audit` and
`/root/ledger_workflow_editor`. These are internal swarm reviews, not human
signatures.

## 3. Hard constraints

1. A relation has one generation-tagged control word that linearizes create,
   terminal delivery and cancellation.
2. A symmetric link has one pair authority and one unordered-pair claim.
3. Monitor creation participates in both owner and subject admission. A target
   cannot escape the monitor scan between validation and ACTIVE publication.
4. Every locally delivered relation reserves one global event node and one
   destination-ring credit before visibility. A REMOTE_SUBJECT monitor instead
   proves TD-005-D network terminal credit before ACTIVE. Owed outcomes cannot
   be dropped.
5. User code cannot construct a system envelope, relation handle, registry
   handle, restart factory or terminal reason representation.
6. Every lookup validates the complete u64 ActorRef generation.
7. Actor cleanup closes relation admission and waits for all in-flight creators
   before terminalizing or cancelling records.
8. Restart never reuses live state. A replacement starts only after the old
   Actor reached CLOSED and every owned cleanup class completed.
9. A child that does not close by the shutdown deadline is never force-freed.
10. All tables, queues, histories, names, retries and restart timers have exact
    count and byte bounds reserved before publication.
11. No relation or supervisor operation blocks or spins an OS worker.
12. The Actor runtime system-ring position is the sole event-order authority.

## 4. Affected modules/contracts

The decision is consumed by the ActorSlot producer, scheduler, system mailbox,
compiler prelude and lowering, generated runtime ABI, local registry, linker
application-spec segment, stdlib wrappers, Actor evidence producers and release
validators. The normative consumers are:

- `docs/architecture/actor_runtime_v1.md`;
- `docs/architecture/actor_language_api_v1.md`;
- `compiler/internal/actorsrt/`;
- `compiler/internal/runtimeabi/`;
- `lib/core/actors/`;
- `docs/architecture/supervisor_factory_registry_v1.md`;
- V1-067 relation/system-event work and V1-068 supervision/registry work.

TD-005-D remains the authority for authenticated remote monitoring and
node-watch delivery. This document owns only route-zero link and monitor
creation plus the local endpoint of a TD-005-D node watch.

## 5. Alternatives and weighted decision matrix

Weights are correctness 30, memory safety 25, deterministic failure 15,
machine verification 10, performance 10 and implementation cost 10.

| Alternative | Correct | Safety | Failure | Verify | Perf | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Tagged pair/monitor tables plus dual admission | 30 | 25 | 15 | 10 | 8 | 6 | **94** |
| Independent endpoint records with repair | 16 | 14 | 7 | 4 | 9 | 8 | 58 |
| One process-global relation mutex and heap | 26 | 22 | 9 | 8 | 2 | 8 | 75 |
| Precredited sequence ring with head suppression | 30 | 25 | 15 | 10 | 9 | 6 | **95** |
| Search and remove an arbitrary ring cell | 10 | 12 | 5 | 3 | 4 | 8 | 42 |
| Compiler images and config-borrow direct factories | 30 | 25 | 15 | 10 | 8 | 5 | **93** |
| Capturing restart closures and dynamic maps | 12 | 8 | 4 | 3 | 7 | 9 | 43 |
| Parent-owned monitor per direct child | 30 | 25 | 15 | 10 | 8 | 6 | **94** |
| Symmetric link per supervisor child | 18 | 20 | 8 | 7 | 8 | 8 | 69 |
| Child also monitors structural parent | 22 | 21 | 9 | 6 | 6 | 5 | 69 |
| Fixed route-head table plus intrusive watches | 30 | 25 | 15 | 10 | 9 | 6 | **95** |
| Bounded global watch-table scan per route event | 24 | 22 | 11 | 8 | 2 | 8 | 75 |
| Separate remote-monitor relation table | 22 | 18 | 10 | 6 | 7 | 4 | 67 |

The tagged bounded design is selected. A per-process mutex is rejected because
unrelated Actors would share one contention and failure domain. Endpoint repair
is rejected because death and cancellation can each win one half. Arbitrary
ring deletion is rejected because it breaks sequence-cell ownership. Compiler
image specs are selected because a captured closure would become a second owner
of state across restart. Parent-owned monitors are selected because 64 children
cannot fit the public 32-link cap and a child-side parent monitor duplicates
hierarchical shutdown ownership. Fixed route heads avoid an O(131,072) scan and
keep one completion owner. Remote monitoring reuses the MONITOR table because a
second table would duplicate cancellation, suppression and handle validation.

## 6. Selected design and exact invariants

All physical records are Linux-x64 little-endian. Atomics are naturally
aligned. Process-local pointers are zero or 8-aligned and are never serialized.
Reserved bytes and bits are zero and checked before use.

### 6.1 Closed handles and control words

`RelationHandleV1` is an opaque u64 with a physically encoded kind:

```text
bits 0..17  = slot_plus_one, 1..kind-specific table capacity
bits 18..19 = kind, LINK_PAIR=1, MONITOR=2 or NODE_WATCH=3
bits 20..31 = zero
bits 32..63 = generation, 1..0xffffffff
```

The slot mask is `0x0003ffff`. LINK_PAIR and NODE_WATCH accept at most 32,768;
MONITOR accepts at most 131,072. Kind zero, a slot above the selected cap or any
reserved bit rejects before selecting a table. The decoded kind must also match
`RelationControlV1.kind` after generation validation.

`SystemCreditHandleV1` and `RegistryNameV1` remain distinct opaque u64
namespaces. Their low 32 bits are slot_plus_one and high 32 bits are generation.
Credit slots accept 1..262,144 and registry slots accept 1..4,096. No namespace
substitutes for another. Any generation increment from `0xffffffff` retires the
slot permanently.

The consuming intrinsic or event kind must match the encoded relation kind
before table selection. EXIT and INTERNAL_TERMINAL_INTENT require LINK_PAIR,
DOWN requires MONITOR and NODE_DOWN requires NODE_WATCH. A cross-kind handle is
INVALID for source input and fatal in a runtime-owned event.

`RelationControlV1` is atomic u64. Bits 0..3 are state, bits 4..7 are kind,
bits 8..31 are zero and bits 32..63 are generation. States are FREE=0,
RESERVING=1, ACTIVE=2, TERMINAL_CLAIMED=3, TERMINAL_READY=4, CANCELING=5,
CLOSED=6 and RETIRED=7. Kinds are LINK_PAIR=1, MONITOR=2 and NODE_WATCH=3.
Every other state, kind or reserved-bit value is fatal before pointer access.

Every relation-record index field is u32. `NONE=0xffffffff`; otherwise the
value is a zero-based slot below that index page's exact capacity. Reservation
initializes every index field to NONE. Successful insertion writes the selected
slot before ACTIVE publication. The terminal or cancellation owner writes NONE
only after its exact-handle removal CAS wins. No path indexes a page with NONE.

The complete transition sets are:

```text
FREE(g) -> RESERVING(g) -> ACTIVE(g)
RESERVING(g) -> CLOSED(g) -> FREE(g+1) | RETIRED(g)
ACTIVE(g) -> TERMINAL_CLAIMED(g) -> TERMINAL_READY(g)
TERMINAL_READY(g) -> CLOSED(g) -> FREE(g+1) | RETIRED(g)
ACTIVE(g) -> CANCELING(g) -> CLOSED(g) -> FREE(g+1) | RETIRED(g)
```

The acq_rel `ACTIVE -> TERMINAL_CLAIMED` or `ACTIVE -> CANCELING` CAS is the
terminal-versus-cancel linearization. Only its winner may write terminal fields.
It fills every terminal field before release-publishing TERMINAL_READY. Readers
never read terminal fields from TERMINAL_CLAIMED.

### 6.2 Actor relation root and bounded indexes

Each ordinary Actor owns one 128-byte, 64-aligned `ActorRelationsRootV1`:

| Offset | Field |
| ---: | --- |
| 0 | `admission_word:atomic_u64` |
| 8 | `actor_generation:u64` |
| 16 | `relation_count_word:atomic_u64` |
| 24 | `system_credit_word:atomic_u64` |
| 32 | `system_queue_generation:u64` |
| 40 | `supervisor_runtime:u64` |
| 48 | `incoming_monitors_root:u64` |
| 56 | `trap_exit_word:atomic_u64` |
| 64 | `creation_epoch:u64` |
| 72 | `relation_wait_epoch:atomic_u64` |
| 80 | `remote_lease_root:atomic_u64` |
| 88 | `reserved_zero[40]` |

`admission_word` bits 0..1 are OPEN=0, CLOSING=1 or CLOSED=2; bits 2..31
are the in-flight creator count and bits 32..63 are a nonwrapping admission
epoch. `actor_generation` is the complete immutable u64 generation. No low-bit
generation mirror is an authority.

An admission epoch at `0xffffffff` permits its current incarnation but forbids
another OPEN incarnation. Its cleanup retires the ActorSlot after CLOSED; the
allocator skips it and reports ordinary bounded slot exhaustion if no other slot
exists. It never rewrites the closed Actor's terminal reason. Epoch zero is
valid only before the first Actor publication.

The ActorSlot allocation owner is the sole root-incarnation initializer. For
the first incarnation it owns the unpublished zero root, fills all non-admission
fields, verifies zero counts/pages and release-CASes word zero to OPEN at epoch
one. Reuse requires the prior complete Actor CLOSED, relation counts, system
credits and remote lease root zero, every page entry zero and admission CLOSED
at epoch `e`. The owner fills the new full Actor generation, queue generation,
creation epoch and wait epoch one, resets trap-exit and supervisor fields, then
release-CASes
CLOSED(e) to OPEN(e+1) before ActorSlot publication. OPEN changes only to
CLOSING at the immutable epoch; after creators and relations drain, cleanup
release-publishes CLOSED at that epoch. A CAS mismatch is fatal. Epoch wrap
retires the ActorSlot; no published Actor ever has epoch zero.

`relation_count_word` stores link count in bits 0..5, owned-monitor count in
bits 6..13, incoming-monitor count in bits 14..23 and node-watch count in bits
24..29. Bits 30..63 are zero. The respective maxima are 32, 128, 512 and 32.

`system_credit_word` stores RESERVED in bits 0..9 and QUEUED in bits 10..19;
bits 20..63 are zero. Each count is at most 512 and their checked sum is at most
512 in every state. The word belongs to the system mailbox named by the complete
`system_queue_generation`.

`creation_epoch` equals the immutable ActorSlot `created_sequence` for this
incarnation and is checked whenever a stable page pointer is installed.
`relation_wait_epoch` starts at one, release-increments on a creator-count
transition to zero while CLOSING and never wraps. Exhaustion terminalizes the
Actor with RESOURCE_LIMIT rather than substituting an earlier wake epoch.

`remote_lease_root` is zero or one RemoteLeaseRootHandleV1; it is never a raw
pointer. Its low 32 bits are slot_plus_one 1..4,096 and high 32 bits are
generation 1..0xffffffff. A would-wrap slot retires. The TD-005-D application
completion owner is the sole writer and table/lifecycle owner. Remote-spawn
creation holds Actor relation admission while it initializes an OPEN root and
its zero handle page, release-CASes zero to the complete root handle, initializes
a RESERVING RemoteLeaseSupervisorV1, inserts that handle in the root page and
increments its count. Only after this complete ordered sequence may TD-005-D
allocate a spawn ID, quarantine source ownership, encode state or perform the
first DATA
handoff. A pre-handoff failure removes the exact supervisor handle/count and,
if empty, closes and clears the exact root before releasing relation admission.
Cleanup therefore either waits for that creator or sees the complete pending
supervisor. Source-owner or sealed destination-child cleanup closes lease
admission and requests stop-renew plus authenticated detach; the completion
owner clears only the exact generation after every pending or ACTIVE supervisor
detaches and notifies the complete ActorRef. Actor cleanup arm-rechecks and
cannot publish CLOSED while the field is nonzero. Stale substitution, a second
root, hidden pending spawn or clear-before-detach is fatal.

ActorSlot `links_root`, `monitors_root` and `watches_root` point to stable pages
of 32, 128 and 32 atomic u64 handles. `incoming_monitors_root` points to a
stable page of 512 atomic u64 handles. Their byte sizes are 256, 1,024, 256 and
4,096, all aligned to 64. Pages are zeroed and charged before Actor publication.

Index insertion scans slot zero upward and release-CASes the first observed zero
to the complete handle. A lost CAS continues upward, then restarts at zero only
after the corresponding count reservation still proves capacity. Failure to
find a slot with a reserved count is fatal count/index corruption. The selected
slot is stored in the record; removal CASes that exact handle without compacting
the index.

A creator acquire-CAS increments every participating root only while OPEN,
then validates the complete `actor_generation`. Multi-root acquisition follows
lexicographic ActorRef order and releases in reverse order. Cleanup CASes OPEN
to CLOSING, then the root-owning Actor captures `relation_wait_epoch`, arms its
sole ActorSlot waiter and rechecks both values before parking. The final creator
release-increments the epoch and notifies that root's complete ActorRef. Thus
the waiter identity is intrinsic rather than stored in a second list. No worker
spins.

### 6.3 Relation and unordered-pair records

There are exactly 32,768 `LinkPairV1`, 131,072 `MonitorRecordV1` and 32,768
`NodeWatchRecordV1` records. Every record is 128 bytes aligned to 64.

`LinkPairV1` layout:

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | `pair_sequence:u64` |
| 16 | `left_ref:ActorRefV1` |
| 32 | `right_ref:ActorRefV1` |
| 48 | `left_creation_epoch:u64` |
| 56 | `right_creation_epoch:u64` |
| 64 | `left_credit:SystemCreditHandleV1` |
| 72 | `right_credit:SystemCreditHandleV1` |
| 80 | `terminal_subject:ActorRefV1` |
| 96 | `terminal_reason_kind:u32` |
| 100 | `terminal_reason_code:i32` |
| 104 | `claim_bucket:u32` |
| 108 | `claim_generation:u32` |
| 112 | `left_index_slot:u32` |
| 116 | `right_index_slot:u32` |
| 120 | `reserved_zero[8]` |

`MonitorRecordV1` layout:

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | `relation_sequence:u64` |
| 16 | `owner_ref:ActorRefV1` |
| 32 | `subject_ref:ActorRefV1` |
| 48 | `owner_creation_epoch:u64` |
| 56 | `subject_creation_epoch:u64` |
| 64 | `reserved_credit:SystemCreditHandleV1` |
| 72 | `terminal_reason_kind:u32` |
| 76 | `terminal_reason_code:i32` |
| 80 | `owner_index_slot:u32` |
| 84 | `subject_index_slot:u32` |
| 88 | `remote_monitor_token[32]` |
| 120 | `reserved_zero[8]` |

`NodeWatchRecordV1` layout:

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | `relation_sequence:u64` |
| 16 | `owner_ref:ActorRefV1` |
| 32 | `node_identity:NodeIdentityV1[24]` |
| 56 | `owner_creation_epoch:u64` |
| 64 | `reserved_credit:SystemCreditHandleV1` |
| 72 | `terminal_reason_kind:u32` |
| 76 | `terminal_reason_code:i32` |
| 80 | `owner_index_slot:u32` |
| 84 | `reserved_zero_u32:u32` |
| 88 | `route_prev:RelationHandleV1` |
| 96 | `route_next:RelationHandleV1` |
| 104 | `terminal_outage_generation:u64` |
| 112 | `route_state_sequence:u64` |
| 120 | `reserved_zero[8]` |

Creation-epoch fields copy the corresponding local or authenticated remote
ActorRelationsRootV1 `creation_epoch` and are validated together with the
complete ActorRef generation. Published and terminal-capable monitor shapes
are closed:

- LOCAL has route-zero owner and subject, both nonzero creation epochs, nonzero
  credit, valid owner and subject indexes and an all-zero remote token;
- LOCAL_OWNER_ONLY has route-zero owner/subject, both nonzero epochs, nonzero
  credit, valid owner index, subject index NONE and a zero token; it is legal
  only for an already terminal target and immediately terminal-claims;
- REMOTE_OWNER has route-zero owner, nonzero-route subject, both nonzero
  creation epochs, nonzero credit, a valid owner index, subject index NONE and
  a nonzero TD-005-D token;
- REMOTE_SUBJECT has nonzero-route owner, route-zero subject, the authenticated
  remote owner creation epoch, a nonzero local subject creation epoch, credit
  zero, owner index NONE, a valid subject index and the paired nonzero token.

REMOTE_OWNER alone has one prepublication shape. While control is RESERVING it
has the complete remote subject ActorRef and local owner creation epoch, but
subject creation epoch and token are zero; credit and owner index are already
reserved and subject index is NONE. A matching authenticated MONITOR_ACK copies
the nonzero subject creation epoch and token before release-publishing ACTIVE or
publishing an already-terminal outcome. No zero-token REMOTE_OWNER is ACTIVE,
terminal-capable or visible to demonitor. Every other
route/epoch/credit/index/token combination is fatal. REMOTE_OWNER and
REMOTE_SUBJECT are distinct process-local records joined only by TD-005-D's
authenticated token and network state machine; neither process shares a pointer
or relation handle.

Local link and monitor operations require route_index zero. A nonzero route is
returned as REMOTE_TARGET before reservation and is delegated only through the
TD-005-D remote API. A node-watch record requires owner route zero and an exact
nonzero TD-005-D NodeIdentity. Its route generation, node ID and epoch are
revalidated before ACTIVE and terminal publication. Route links are zero or
same-kind complete handles; cross-kind, self-link or stale-generation values
are fatal.

`NodeWatchRouteHeadsV1` is a fixed 131,072-entry array of atomic u64 complete
NODE_WATCH handles, exactly 1,048,576 bytes aligned to 64. Entry zero is always
zero; entries 1..131,071 correspond to TD-005-D application route mirrors. The
application completion owner is the sole writer. ACTIVE records form a bounded
doubly linked list through `route_prev` and `route_next`; the head has zero prev.
There are at most 32,768 records globally, so a corrupt traversal beyond that
count is fatal rather than cyclic.

Duplicate local links are prevented by a 65,536-entry process-wide
`LinkClaimV1` table. Each 64-byte, 64-aligned row contains control atomic u64 at
0, canonical left and right ActorRefV1 at 8 and 24, pair handle u64 at 40,
claim sequence u64 at 48 and reserved-zero u64 at 56. Control states are
FREE=0, CLAIMING=1, LIVE=2, TOMBSTONE=3 and RETIRED=4 in bits 0..3; bits 4..31
are zero and bits 32..63 are generation.

Initial FREE generation is one. FREE(g) CASes to CLAIMING(g); a successful
owner release-publishes LIVE(g), and construction failure publishes
TOMBSTONE(g). Pair close changes LIVE(g) to TOMBSTONE(g). Reuse CASes
TOMBSTONE(g) to CLAIMING(g+1), or to RETIRED(g) when increment would wrap.
Only LIVE permits reading `pair_handle`.

The start bucket is the first u64 in big-endian order of
`SHA-256("tetra.actor.link-pair.v1\0" || left_le16 || right_le16)`, masked by
65,535. Equality always compares both complete ActorRefs. Linear probing is
bounded to 65,536 rows. CLAIMING begins a bounded no-safepoint section that must
publish LIVE or TOMBSTONE. A scanner that encounters it ends its current Actor
turn and requeues one internal retry; it never waits an OS worker or continues
past an unresolved row. Tombstone reuse occurs only after a full same-key scan;
a failed CAS restarts at the start bucket. Thus two creators cannot publish
distinct pairs for one unordered key.

### 6.4 System credits and events

The 16 MiB `SystemEventV1` pool contains 262,144 64-byte, 64-aligned nodes.
A parallel 262,144-entry `SystemCreditMetaV1` table is relation metadata, not
system payload. Each 32-byte, 8-aligned metadata row contains control atomic u64
at 0, destination ActorRefV1 at 8 and system queue generation u64 at 24.

Credit control state is bits 0..3 and generation is bits 32..63; bits 4..31 are
zero. States are FREE=0, CLAIMING=1, RESERVED=2, PUBLISHING=3, QUEUED=4,
SUPPRESSED=5, CONSUMING=6 and RETIRED=7. The event node and metadata row have
the same slot index and generation.

The complete credit transitions are FREE to CLAIMING to RESERVED; RESERVED to
PUBLISHING to QUEUED to CONSUMING; QUEUED to SUPPRESSED to CONSUMING; and
RESERVED to CONSUMING for cancellation. After scrubbing, CONSUMING publishes
FREE at generation plus one, or RETIRED when increment would wrap. No other
transition is recoverable.

`SystemEventV1` layout:

| Offset | Field |
| ---: | --- |
| 0 | `credit_handle:SystemCreditHandleV1` |
| 8 | `kind:u32` |
| 12 | `flags:u32` |
| 16 | `relation_handle:RelationHandleV1` |
| 24 | `subject_ref:ActorRefV1` |
| 40 | `node_id:u32` |
| 44 | `reason_kind:u32` |
| 48 | `node_epoch:u64` |
| 56 | `reason_code:i32` |
| 60 | `reserved_zero:u32` |

Kinds are EXIT=1, DOWN=2, NODE_DOWN=3 and INTERNAL_TERMINAL_INTENT=4. Flags
are TRAPPED=1, REMOTE=2 and INTERNAL=4. INTERNAL is required only on kind 4
and forbidden on kinds 1..3. Kind 4 is never source-visible.

The kind fixes every variant field before publication. Local EXIT has flags
TRAPPED, a LINK_PAIR handle, the complete route-zero terminated endpoint in
`subject_ref`, zero node fields and a mapped local reason. Local DOWN has flags
zero, a MONITOR handle, the complete route-zero monitored endpoint, zero node
fields and a mapped local reason. Remote DOWN has flags REMOTE, a MONITOR
handle, the complete nonzero-route endpoint, authenticated nonzero node fields
and the TD-005-D terminal reason. NODE_DOWN has flags REMOTE, a NODE_WATCH
handle, zero `subject_ref`, authenticated nonzero node ID and epoch and the
TD-005-D node reason. INTERNAL_TERMINAL_INTENT has flags INTERNAL, a LINK_PAIR
handle, the complete terminal endpoint in `subject_ref`, zero node fields and a
mapped local reason. Any other flag or field combination is fatal before source
construction.

Reason kinds are NORMAL=0, SHUTDOWN=1, ERROR=2, CANCELED=3, KILLED=4,
NODE_DOWN=5, PROTOCOL_ERROR=6 and RUNTIME_ERROR=7. NORMAL, CANCELED and KILLED
require code zero. For local EXIT/DOWN, node ID and epoch are zero. TD-005-D
owns and authenticates nonzero node fields for remote DOWN and NODE_DOWN.

Credit reservation first claims one global slot, then acquire-CAS increments
the destination root RESERVED count only if RESERVED+QUEUED is below 512. It
writes the complete destination and queue generation before release-publishing
RESERVED. Failure reverses the unpublished steps. A locally delivered relation
cannot become ACTIVE until all credits are RESERVED; REMOTE_SUBJECT requires
the paired TD-005-D network terminal reservation instead.

Publication CASes RESERVED to PUBLISHING, claims exactly one position from the
Actor runtime system ring, fills the event, publishes relation TERMINAL_READY,
atomically converts one root count from RESERVED to QUEUED, release-publishes
credit QUEUED and finally release-publishes the ring cell. Total root credit is
unchanged by that conversion. Because every system producer uses this protocol,
the ring claim cannot fail after a valid reservation; disagreement is fatal.

The ring cell position and its cell sequence are the sole order authority.
`creation_epoch`, `pair_sequence`, `relation_sequence` and diagnostic counters
never reserve, skip or override a ring position.

The head consumer acquire-claims the ring cell and CASes credit QUEUED or
SUPPRESSED to CONSUMING. QUEUED exposes kinds 1..3 to the source result;
SUPPRESSED drops the exact DOWN; kind 4 is consumed by the scheduler control
path. The consumer then performs the record's close ownership, releases the
credit node, releases the ring cell and decrements root QUEUED in that order.
The conservative counter cannot admit a producer before the physical cell is
released.

Cancellation CASes RESERVED to CONSUMING, decrements destination RESERVED,
scrubs the event and metadata, publishes next-generation FREE and only then
sets the allocator leaf. If that CAS observes PUBLISHING or later, terminal
publication won and cancellation cannot reclaim the credit.

The relation maximum debt is 229,376 nodes: 65,536 link-endpoint credits,
131,072 monitor credits and 32,768 node-watch credits. There are 4,096
emergency control credits and 28,672 bounded working credits. Emergency and
working producers use the same per-target 512-credit word; no reserve bypasses
the invariant. Slots 0..229,375 are relation credits, 229,376..233,471 are
emergency credits and 233,472..262,143 are working credits. An allocator cannot
borrow across these ranges.

## 7. Ownership and lifecycle

### 7.1 Link creation, cancellation and terminal delivery

Link creation orders route-zero ActorRefs lexicographically, acquires both
admissions, reserves one pair record, claims the unordered-pair row, then
reserves both relation counts and both destination credits. It installs the same
handle in both atomic index pages and release-publishes ACTIVE. Every failure
rolls back in exact reverse order before returning. A same-key LIVE row returns
ALREADY_LINKED after validating its complete pair generation. CLAIMING follows
the internal retry rule and cannot produce a source result. Self-link returns
INVALID before reservation.

If either admission is already CLOSING or CLOSED, link creation validates the
complete generation and nonzero terminal reason and returns TARGET_EXITED
without a count, credit, claim or pair record. A generation mismatch returns
STALE. CLOSING with reason NONE is fatal parent-order corruption.

If unlink wins `ACTIVE -> CANCELING`, it owns close: remove both exact index
slots, decrement both counts, cancel and release both RESERVED credits,
tombstone the exact claim generation, publish CLOSED, scrub the record and
publish FREE at the next generation. No event is owed.

If endpoint terminalization wins `ACTIVE -> TERMINAL_CLAIMED`, it owns terminal
publication: record the immutable subject and mapped reason, remove both index
slots, decrement both counts and cancel the subject's unused credit. It samples
the peer's `trap_exit_word` with acquire ordering. A true value publishes EXIT;
a false value publishes INTERNAL_TERMINAL_INTENT with the peer credit. It then
publishes TERMINAL_READY and the cell as specified in section 6.4.

The system-lane head consumer is the sole terminal close owner. For EXIT it
copies the closed source value; for internal intent it validates the complete
peer generation, CASes the peer terminal reason from NONE to the total mapping
below, sets CANCEL and TERMINAL_OWED, and schedules cleanup before another user
turn. It then closes the pair, tombstones the claim and releases the event
credit. A stale peer makes intent consumption idempotent but does not expose a
user event. A later unlink returns TERMINAL_WON.

### 7.2 Local monitor target handshake and demonitor

LOCAL monitor creation rejects self-monitor and nonzero route before
reservation. It
first validates the complete target generation and acquire-loads target
admission. For an observed OPEN target it acquires owner and subject admissions
in ActorRef order, revalidates both complete generations, reserves one owned
and one incoming count, an owner event credit and a monitor record, then inserts
the same handle into the owner's 128-entry page and subject's 512-entry page.
It release-publishes ACTIVE before releasing either admission. If target
admission closes during ordered acquisition, it unwinds every acquired live-path
resource in reverse order and enters the owner-only path below. Subject cleanup
cannot pass its creator-count wait without seeing an ACTIVE live-path record.

The owner-only path acquires only owner admission, then revalidates target
generation, CLOSING or CLOSED admission and the immutable nonzero terminal
reason. It reserves one owned count, one owner event credit and one monitor
record, leaving `subject_index_slot=NONE`. It inserts the owner index, publishes
ACTIVE, immediately wins ACTIVE to TERMINAL_CLAIMED, removes that exact index,
decrements the owned count, records the target reason and publishes DOWN and
TERMINAL_READY before returning `target_exited`. Every pre-ACTIVE failure rolls
back in reverse order. A target generation mismatch returns STALE. OPEN on the
recheck restarts the live path; CLOSING with reason NONE is fatal. No subject
index or incoming count is installed on the owner-only path.

Actor terminal entry release-publishes its nonzero ActorSlot terminal reason
before CAS-closing relation admission. Seeing CLOSING with reason NONE is fatal
parent-order corruption rather than a synthesized DOWN.

Subject cleanup closes admission and waits for all creators, then visits each
incoming handle. Its winning `ACTIVE -> TERMINAL_CLAIMED` CAS removes both
exact indexes and counts, writes the terminal reason and publishes one DOWN.
Owner cleanup instead cancels every owned ACTIVE monitor; it cannot leave an
event targeted at the dying owner. If owner and subject cleanup race, the one
control-word winner defines the outcome.

If demonitor wins `ACTIVE -> CANCELING`, it removes both indexes and counts,
releases the RESERVED credit and closes the record. If it observes
TERMINAL_CLAIMED it arms its own system waiter, rechecks the control word and
parks for the producer's destination notification. For TERMINAL_READY with
`flush=false`, it returns TERMINAL_WON and leaves DOWN queued.

`actor_demonitor` consumes its affine MonitorRef on every result arm. The
runtime validates the complete handle kind, generation and LOCAL shape before
mutation; INVALID, STALE and NOT_FOUND still consume the caller's authority so
the same logical monitor cannot be canceled twice. The DOWN event's
AnyMonitorRef is only an erased identity for matching and diagnostics. It cannot
authorize demonitor, reconstruct a consumed MonitorRef or select a record table.

For `flush=true`, demonitor CASes the exact credit generation from QUEUED to
SUPPRESSED. A winning CAS returns SUPPRESSED immediately; after that return the
DOWN cannot become user-visible. The ring head later consumes the tombstone,
closes the record and releases credit. If the producer is still PUBLISHING,
demonitor parks and retries; if the head already changed QUEUED to CONSUMING,
it returns TERMINAL_WON. It never removes, compacts or skips a non-head cell.

### 7.3 Authenticated remote monitor bridge

TD-005-D owns `actor_monitor_remote`, `actor_demonitor_remote`, their closed
source outcomes and the authenticated CREATE/ACK/CANCEL/QUERY protocol. They
reuse MonitorRef, RelationHandle kind MONITOR and the local suppression rule;
there is no RemoteMonitorRef, second relation table or second event queue.
`actor_demonitor` accepts only LOCAL shape; a REMOTE_OWNER handle returns
INVALID without mutation. `actor_demonitor_remote` accepts only REMOTE_OWNER;
a LOCAL or REMOTE_SUBJECT handle returns INVALID before D traffic.

Source CREATE holds owner admission and reserves a RESERVING REMOTE_OWNER
record, owner count/index and terminal-event credit before sending. Its token
and subject creation epoch remain zero. Destination CREATE validates the full
watcher and target identities, reserves the generation-bound D terminal proxy,
installs the REMOTE_SUBJECT record in the target incoming page and only then
returns MONITOR_ACK as attach-commit proof. Target cleanup can therefore never
escape an admitted remote monitor. The source completion owner validates every
bound identity, copies the nonzero subject creation epoch and paired token, and
release-publishes ACTIVE before a retained DOWN may be applied. A target that
closes before ACK produces a retained terminal receipt; ACK carries the same
nonzero epoch/token, which the source installs before local terminal publication
and `target_exited`. Authenticated CANCEL is the only preterminal cancellation
operation. A lost ACK is resolved by QUERY or bounded lease expiry; it never
creates a ghost
third protocol phase. The source call cannot return `monitoring` before the
matching ACK.

MONITOR_ACK precedes MONITOR_DOWN on the ordered CONTROL session and on local
completion-owner delivery. DOWN never applies to a zero-token RESERVING record.
An ordering gap or source CONTROL loss closes the runtime-owner session. Each
ACTIVE token-bound source half publishes exactly one BROKER_SESSION_LOSS DOWN;
each zero-token RESERVING half resolves `revoked_indeterminate` without DOWN.
Neither path fabricates a token, creation epoch or terminal reason.

Remote target cleanup terminal-claims REMOTE_SUBJECT, removes the exact subject
index/count and hands one immutable MONITOR_DOWN command to D using the already
reserved network terminal resource. It never allocates a local SystemEvent or
credit. D delivers the paired outcome to the source application completion
owner, which races the REMOTE_OWNER control against CANCEL and publishes one
REMOTE DOWN through its precredited local system ring. Remote demonitor returns
only the D-owned closed result; `flush=true` additionally uses the same exact
QUEUED-to-SUPPRESSED CAS. Timeout or transport loss cannot synthesize successful
revocation or a terminal reason; D's bounded state machine returns its explicit
indeterminate/failure outcome and keeps ownership until resolved or fail-stop.

Resolution deadlines are absolute CLOCK_MONOTONIC Instants. A deadline before
the ticket's absolute 120-second ambiguity horizon returns `pending` with the
same logical generation. At that horizon, monitor creation stops renewal,
enqueues CANCEL, closes its local pending record/credit and returns
`revoked_indeterminate`; it does not claim the receiver never attached.
`not_created` requires authenticated proof that remote ACTIVE never occurred.
Remote demonitor at the horizon may return `removed` only after the local record
cannot expose another DOWN and renewal stopped; an unconfirmed remote subject
half expires within ten seconds under TD-005-D. `target_exited` owns the same
MonitorRef as its already reserved/queued DOWN and remains flushable.

### 7.4 Node watches and cleanup

Only the TD-005-D application completion owner writes node-watch control words,
route lists or route heads. The calling Actor acquires its relation admission,
submits one bounded immutable command and parks cooperatively; cleanup submits
the same owner commands. This keeps signed mirror state, watch-list mutation and
DOWN fanout under one writer without a second scheduler.

For a matching LIVE or DRAINING NodeIdentity, `actor_watch_node` reserves one
owner watch count, local terminal-event credit and NodeWatch record. It fills
identity and owner epoch, inserts the complete handle in the owner's 32-entry
page, links it at the validated route head and release-publishes ACTIVE before
returning `watching`. List insertion writes new prev zero and next old head,
updates the old head's exact prev and release-stores the new head. Every failure
rolls back in reverse order. A route-generation or node-epoch mismatch returns
`stale`; an invalid capability, zero route or malformed reserved field returns
`invalid`; runtime closure returns `shutdown`. Resource exhaustion returns
`resource_exhausted` before publication. These closed outcomes create no record.

If the exact identity becomes DOWN or REVOKED before ACTIVE publication,
creation takes an immediate owner-only path: reserve count/credit/record, leave
both route links zero, install the owner index, publish ACTIVE and immediately
terminal-claim it with the mirror's immutable reason, outage generation and
state sequence. It removes the owner index/count, publishes NODE_DOWN and
returns `already_down` with the same NodeWatchRef. The queued SystemEvent carries
the frozen NodeIdentity and exact NodeDownReason and remains flushable. A later
node epoch never reuses this handle or identity.

DOWN or REVOKED mirror publication release-exchanges the exact route head to
zero and stores the detached handle as cursor in the already reserved immutable
TD-005-D route-event command. The owner processes at most 1,024 records per
activation and cannot apply a later state event for that route until the cursor
is zero. For each row it captures and validates next/prev and full identity. An
exact nonzero next must name a row whose prev equals the current handle; the
owner writes that prev to zero before advancing the command cursor. An
ACTIVE row terminal-claims, records reason kind NODE_DOWN=5, code 1..8 plus
outage/state sequence, removes the owner index/count and publishes one
precredited event. A
CANCELING tombstone closes without an event. Cursor traversal beyond 32,768,
wrong back-links or a route mismatch fail-stops. A reconnect therefore cannot
overtake an old-epoch fanout.

On a LIVE/DRAINING route, `actor_unwatch_node` wins ACTIVE to CANCELING, unlinks
the exact prev/next/head under the completion owner, removes owner index/count,
cancels credit, closes and frees the record, then returns `removed`. After a
route list is detached, it instead marks CANCELING, removes index/count and
cancels credit but leaves links and storage for the fanout cursor to close; its
source result is still `removed`. If terminal publication won, `flush=false`
returns `terminal_won`; `flush=true` uses the exact QUEUED-to-SUPPRESSED rule and
returns `suppressed` only on that CAS winner. No arbitrary list or ring cell is
reclaimed by a caller. If the exact record is still terminal-capable, unwatch
returns `terminal_won`; after close/reuse its generation mismatch is `stale`.
A wrong kind or malformed handle is `invalid`, and runtime closure is
`shutdown`. Every arm consumes NodeWatchRef; no separate absence result exists.

The NODE_DOWN head consumer validates event node ID/epoch/reason against the
terminal record, copies its frozen 24-byte NodeIdentity, constructs the same
non-authoritative AnyNodeWatchRef identity and NodeDownReason, closes the record
and releases credit. It then returns `SystemEvent.node_down`; no second
NodeWatchRef authority, broker pointer, route index or forged reason crosses the
source boundary.

Actor cleanup processes relation classes in parent order and in chunks of at
most 1,024 records per activation. It does not drop the system lane until every
TERMINAL_READY record targeted to that lane is consumed or suppressed and all
root credits and the remote lease root are zero. A corrupt count, missing index,
duplicate close owner, list disagreement or credit generation mismatch invokes
`exit_group(70)`.

## 8. Concurrency and memory ordering

All state transitions are full-word CAS. Reservation field writes happen before
release ACTIVE. Terminal fields happen after TERMINAL_CLAIMED ownership and
before release TERMINAL_READY. A terminal reader acquire-loads TERMINAL_READY
before reading fields. Event node initialization happens before release cell
publication; dequeue acquires that cell before reading the node.

Index insertion is release CAS from zero to a complete handle. Lookup acquire
loads the handle and then acquire-validates record control and generation.
Removal CASes only the expected complete handle to zero. A reused record cannot
substitute because the index, record and credit generations are all checked.

`trap_exit_word` is FALSE=0 or TRUE=1. `actor_set_trap_exit` performs an acq_rel
exchange and returns the previous value. The terminal winner's acquire load
after its control CAS determines EXIT versus internal intent.

Root cleanup and demonitor waits follow arm-then-recheck on their own ActorSlot
waiter. The last creator notifies the root Actor; system publication notifies
the destination Actor. CLAIMING table transients instead force one bounded
internal yield because their owners cannot safepoint before resolution. A lost
wakeup, OS-thread wait, unbounded same-turn retry and second scheduler are
forbidden.

The total mapping from ActorSlot terminal reason to `ExitReasonV1` is:

| ActorSlot reason | Event reason | Code |
| --- | --- | ---: |
| NORMAL=1 | NORMAL=0 | 0 |
| ERROR=2 | ERROR=2 | 0 |
| CANCELED=3 | CANCELED=3 | 0 |
| SHUTDOWN=4 | SHUTDOWN=1 | 0 |
| SUPERVISOR_STOP=5 | SHUTDOWN=1 | 1 |
| NODE_DOWN=6 | NODE_DOWN=5 | 0 |
| RESOURCE_LIMIT=7 | RUNTIME_ERROR=7 | 1 |

NONE=0 is never terminalized. Explicit TD-005-D protocol errors may carry their
authenticated bounded i32 code. Every other local reason/code pair rejects.

## 9. Frozen source API and compiler lowering

The following are compiler-owned prelude declarations. `AnyActorRef`,
`AnyMonitorRef` and `AnyNodeWatchRef` are lifecycle identities, not message or
cancellation capabilities. They have the same 16-byte ActorRefV1 or 8-byte
RelationHandleV1 representations as their typed counterparts, but cannot be
sent to, serialized, cast from integers or converted into typed authority.

```tetra
pub opaque struct MonitorRef<M>
pub opaque struct AnyActorRef
pub opaque struct AnyMonitorRef
pub opaque struct NodeWatchRef
pub opaque struct AnyNodeWatchRef
pub opaque struct NodeIdentity
pub opaque struct RemoteMonitorResolution<M>
pub opaque struct RemoteDemonitorResolution
pub opaque struct RegistryName
pub opaque struct RestartFactory<S, M>
pub opaque struct SupervisorSpec
pub opaque struct SupervisorRef

pub enum LinkStatus:
    case linked
    case already_linked
    case target_exited(ExitReason)
    case remote_target
    case resource_exhausted
    case invalid
    case stale

pub enum UnlinkStatus:
    case unlinked
    case not_linked
    case terminal_won
    case remote_target
    case invalid
    case stale

pub enum MonitorStatus<M>:
    case monitoring(MonitorRef<M>)
    case target_exited(MonitorRef<M>)
    case remote_target
    case resource_exhausted
    case invalid
    case stale

pub enum DemonitorStatus:
    case removed
    case not_found
    case terminal_won
    case suppressed
    case invalid
    case stale

pub enum RemoteMonitorFailure:
    case resource_exhausted
    case invalid
    case stale
    case revoked
    case shutdown
    case runtime_error

pub enum RemoteMonitorStatus<M>:
    case monitoring(MonitorRef<M>)
    case target_exited(MonitorRef<M>)
    case not_created(RemoteMonitorFailure)
    case pending(RemoteMonitorResolution<M>)
    case revoked_indeterminate

pub enum RemoteDemonitorStatus:
    case removed
    case terminal_won
    case suppressed
    case pending(RemoteDemonitorResolution)
    case invalid
    case stale
    case shutdown

pub enum NodeWatchStatus:
    case watching(NodeWatchRef)
    case already_down(NodeWatchRef)
    case resource_exhausted
    case invalid
    case stale
    case shutdown

pub enum NodeUnwatchStatus:
    case removed
    case terminal_won
    case suppressed
    case invalid
    case stale
    case shutdown

pub enum NodeDownReason:
    case heartbeat_timeout
    case control_loss
    case self_node_down
    case signed_drain
    case membership_removed
    case revocation
    case protocol
    case broker_session_loss

pub enum SystemEvent:
    case exit(AnyActorRef, ExitReason)
    case down(AnyMonitorRef, AnyActorRef, ExitReason)
    case node_down(AnyNodeWatchRef, NodeIdentity, NodeDownReason)

pub enum SystemReceiveResult:
    case event(SystemEvent)
    case canceled
    case shutdown
    case timed_out
    case runtime_closed

pub enum CheckedActorRef<M>:
    case matched(ActorRef<M>)
    case not_equal

pub enum CheckedMonitorRef:
    case matched
    case not_equal

pub enum CheckedNodeWatchRef:
    case matched
    case not_equal

pub enum SupervisorStartStatus:
    case started(SupervisorRef)
    case invalid_spec
    case depth_limit
    case supervisor_limit
    case resource_exhausted
    case runtime_error

pub enum RegistryLookupStatus<M>:
    case found(ActorRef<M>)
    case absent
    case type_mismatch
    case invalid_name

pub func actor_link<M>(target: ActorRef<M>) -> LinkStatus
pub func actor_unlink<M>(target: ActorRef<M>) -> UnlinkStatus
pub func actor_monitor<M>(target: ActorRef<M>) -> MonitorStatus<M>
pub func actor_demonitor<M>(monitor: consume MonitorRef<M>, flush: Bool)
    -> DemonitorStatus
pub func actor_monitor_remote<M>(target: ActorRef<M>)
    -> RemoteMonitorStatus<M>
pub func actor_monitor_remote_resolve<M>(
    resolution: consume RemoteMonitorResolution<M>,
    deadline: Instant
) -> RemoteMonitorStatus<M>
pub func actor_demonitor_remote<M>(
    monitor: consume MonitorRef<M>,
    flush: Bool
) -> RemoteDemonitorStatus
pub func actor_demonitor_remote_resolve(
    resolution: consume RemoteDemonitorResolution,
    deadline: Instant
) -> RemoteDemonitorStatus
pub func actor_watch_node(node: NodeIdentity) -> NodeWatchStatus
pub func actor_unwatch_node(watch: consume NodeWatchRef, flush: Bool)
    -> NodeUnwatchStatus
pub func actor_set_trap_exit(enabled: Bool) -> Bool
pub func actor_receive_system() -> SystemReceiveResult
pub func actor_receive_system_until(deadline: Instant)
    -> SystemReceiveResult
pub func any_actor_ref_checked<M>(value: AnyActorRef, witness: ActorRef<M>)
    -> CheckedActorRef<M>
pub func any_monitor_ref_checked<M>(
    value: AnyMonitorRef,
    witness: borrow MonitorRef<M>
) -> CheckedMonitorRef
pub func any_node_watch_ref_checked(
    value: AnyNodeWatchRef,
    witness: borrow NodeWatchRef
) -> CheckedNodeWatchRef
pub func supervisor_start(spec: SupervisorSpec) -> SupervisorStartStatus
pub func registry_name(value: StaticString) -> RegistryName
pub func actor_registry_lookup<M>(name: RegistryName)
    -> RegistryLookupStatus<M>
```

TD-005-D owns the 24-byte opaque NodeIdentity representation and is the only
producer. Its bytes are route index u32, node ID u32, route generation u32,
reserved-zero u32 and node epoch u64 at offsets 0, 4, 8, 12 and 16. It is
process-local Sendable, never serialized or RemoteCopySafe and cannot be forged
from integers. Every consumer revalidates all identity fields and signed mirror
state. Node ID is nonzero u32. `NodeDownReason` has the closed numeric mapping
HEARTBEAT_TIMEOUT=1, CONTROL_LOSS=2, SELF_NODE_DOWN=3, SIGNED_DRAIN=4,
MEMBERSHIP_REMOVED=5, REVOCATION=6, PROTOCOL=7 and
BROKER_SESSION_LOSS=8; TD-005-D owns when each reason is produced.

Every source enum above uses its zero-based declaration-order case ordinal and
the ordinary generated Tetra enum payload ABI; no runtime C enum substitutes
for it. Reordering, inserting or renumbering a case changes the generated source
contract digest and invalidates all callers and evidence.

`any_actor_ref_checked` compares every physical identity bit and returns its
already typed ActorRef witness only on equality. `any_monitor_ref_checked`
borrows an independently owned typed MonitorRef, compares every handle bit and
returns only `matched` or `not_equal`; it never constructs, returns or consumes
a MonitorRef. `any_node_watch_ref_checked` applies the same borrowed equality
rule to NodeWatchRef and never constructs, returns, consumes or authorizes one.
None of these functions assigns message or cancellation authority to an erased
identity. Equality and diagnostic formatting are the only other legal
operations on erased identities.

MonitorRef, NodeWatchRef and both remote resolution types are affine, non-Copy
compiler capabilities: they cannot be copied, captured, stored globally,
serialized or converted from an integer. A SystemEvent moves its freshly
constructed AnyNodeWatchRef identity to the receiver; it does not create or
alias NodeWatchRef authority. Local and remote `consume MonitorRef` APIs
invalidate the source value on every result arm. AnyMonitorRef and
AnyNodeWatchRef never carry cancellation authority and cannot resurrect an
invalidated typed value.

Link, unlink, monitor, demonitor, node watch/unwatch, trap-exit and system-receive
intrinsics require the matching current Actor entry context. Calling them from
a Task, ordinary function without Actor context or foreign thread is the
compile-time diagnostic `E_ACTOR_RELATION_CONTEXT`. The runtime supervisor entry
uses a separate sealed internal capability and does not expose it to source
code.

`actor_watch_node` consumes no identity ownership; it copies and revalidates all
24 bytes in a completion-owner command. `actor_unwatch_node` consumes its
NodeWatchRef on every result arm. Both calls are cooperative safepoints. Their
lowering contains the current complete ActorRef, root admission epoch, identity
bytes and generated RS/D contract digests; no raw pointer crosses the command
queue. Integer construction, a generic relation cast or direct NodeWatchRef
construction is the diagnostic `E_ACTOR_NODE_WATCH_CAPABILITY`.

`supervisor_start(SPEC_NAME)` is legal exactly once as a direct call in the
compiler-recognized application bootstrap entry. The operand is one static
top-level `ActorSupervisorDecl`; indirect calls, Actor/Task calls, a second root
call or a spec referenced as another spec's child produce
`E_SUPERVISOR_BOOTSTRAP_CONTEXT`. The intrinsic receives the sealed bootstrap
capability and creates the zero-parent application root. Nested supervisors are
constructed only by their declared parent and never by another source call.

`actor_receive_system` and its timed form are cooperative safepoints. The
untimed form never returns timed_out. Cancellation wins only before acquire
claim of the head cell. The scheduler consumes every
INTERNAL_TERMINAL_INTENT before constructing a source result, so kind 4 cannot
cross the prelude boundary.

Registry lookup resolves the complete route-zero ActorRef, reads its immutable
Actor entry row and compares that row's full message descriptor digest with the
compiler-supplied digest for `M`. It returns TYPE_MISMATCH before producing a
typed ActorRef. A caller-selected generic parameter is never trusted by itself.

### 9.1 Exact supervision declaration grammar

`RestartFactory` and `SupervisorSpec` are compile-time-only symbols. They cannot
be stored, returned, captured, compared or serialized. V1 adds exactly these
declarations to the module grammar:

```text
ActorRestartFactoryDecl :=
  "actor_restart_factory" IDENT "<" TYPE "," TYPE ">" "="
  IDENT "," IDENT "," StaticBytesLiteral ";"

ActorSupervisorDecl :=
  "actor_supervisor" IDENT "{"
    "application" StaticStringLiteral ";"
    "strategy" ("one_for_one" | "rest_for_one") ";"
    "root_name" StaticStringLiteral ";"
    ActorChildDecl+
  "}"

ActorChildDecl :=
  "child" IDENT "ordinal" UIntLiteral
  ActorChildTarget
  "policy" ("permanent" | "transient" | "temporary")
  "shutdown_ms" UIntLiteral
  "max_state_bytes" UIntLiteral
  "max_mailbox_bytes" UIntLiteral
  ("name" StaticStringLiteral)? ";"

ActorChildTarget :=
  "factory" IDENT | "supervisor" IDENT

StaticBytesLiteral :=
  "hex" DQUOTE (LowercaseHexDigit LowercaseHexDigit)* DQUOTE
```

`DQUOTE` is the single ASCII byte 0x22. The literal contains an even number of
lowercase hexadecimal digits and decodes left to right without whitespace.

The first factory identifier is a named top-level monomorphic
`(config: borrow []UInt8) -> S` initializer; the second is a named
`ActorEntry<S,M>`. The initializer is synchronous, non-throwing and
zero-capture. Its configuration borrow cannot escape; an owned copy is required
if `S` retains bytes. StaticBytesLiteral is packaged immutable configuration,
at most 65,536 bytes. TD-005-SF defines its allowed construction effects and
rejects generic, async, capturing, ambient-state, I/O, Actor, Surface, network,
clock, random and unsafe factories. This declaration additionally rejects a
duplicate child ID or ordinal, non-dense ordinal, child count outside 1..64,
shutdown other than 5,000, state above 8,388,608, mailbox above 262,144,
duplicate registry name, cyclic supervisor reference or computed depth above
32.

Application and root-name literals obey the registry-name grammar in section
12. Child IDs are the exact ASCII identifier token bytes; case is significant
and no normalization is applied. Factory and supervisor symbols resolve in the
declaring module after ordinary import qualification and are digest-bound to
their fully qualified symbol IDs.

The compiler emits one collision-free TD-005-SF program-registry row per
factory and one readonly supervisor image per spec. It binds initializer,
entry, state/message/release descriptors, packaged configuration, direct-switch
case, call ABI and logical digests. A use of
`supervisor_start(SPEC_NAME)` lowers directly to hidden image offset, length and
spec digest operands. No runtime constructor or implementer-selected builder
exists.

The compiler uses these exact digest domains:

Throughout this document, `\0` in a digest expression denotes one byte 0x00,
not two printable characters.

```text
application_id_digest =
  SHA-256(UTF8("tetra.supervisor.application-id.v1\0") || application_bytes)
root_name_digest =
  SHA-256(UTF8("tetra.supervisor.root-name.v1\0") || root_name_bytes)
child_id_digest =
  SHA-256(UTF8("tetra.supervisor.child-id.v1\0") || child_id_bytes)
packaged_config_digest =
  SHA-256(UTF8("tetra.supervisor.packaged-config.v1\0") || LE32(config_len)
  || config_bytes)
factory_key_digest =
  SHA-256(UTF8("tetra.supervisor.factory-key.v1\0")
  || initializer_logical_digest[32] || entry_logical_digest[32]
  || state_descriptor_digest[32] || message_descriptor_digest[32]
  || packaged_config_digest[32])
factory_digest =
  SHA-256(UTF8("tetra.supervisor.factory.v1\0") || LE32(factory_registry_id)
  || factory_key_digest[32])
```

The spec digest is SHA-256 of this exact byte preimage:

```text
UTF8("tetra.supervisor.spec.v1\0")
|| LE32(1)
|| application_id_digest[32]
|| LE32(strategy)
|| LE32(child_count)
|| LE32(tree_depth)
|| LE32(0)
|| root_name_digest[32]
|| child_spec[0..child_count-1] in ordinal order, 384 bytes each
```

The relocatable image offset and the header's `spec_digest` field are excluded.
Linker validation repeats uniqueness, density, descriptor, acyclicity, depth
and digest checks after relocation and before emitting the final image.

Factory IDs occupy `0x1000..0x1fff`. The linker deduplicates identical
160-byte factory-key preimages, sorts their key digests as unsigned bytes,
assigns `0x1000+ordinal`, and only then computes the final digest. An equal key
digest with a different preimage is a link error. The final digest never feeds
ID assignment.

`SupervisorChildSpecV1.factory_registry_id` selects one of at most 4,096
immutable rows. TD-005-SF exclusively defines the 384-byte INIT/DROP
invocation, 256-byte non-owning result, the Actor variant of the embedded
`ActorTaskOwnedRegionV1`, exact Memory binding and two compiler-generated
direct compare trees. The runtime
calls `__tetra_supervisor_factory_dispatch_v1` for construction and
`__tetra_supervisor_factory_drop_v1` for rollback or terminal destruction;
neither path uses a function pointer. ABI mismatch, corruption or ambiguous
partial ownership fail-stops status 70. Only RESOURCE_EXHAUSTED with the
complete private composite row, union epoch, allocation and owner digest
acquire-proven in the exact prepublication Actor state enters the bounded
restart policy.

A `supervisor IDENT` child sets IS_SUPERVISOR, binds the referenced child spec
digest as `packaged_config_digest`, and sets `factory_digest` to
`SHA-256(UTF8("tetra.supervisor.child-spec.v1\0") || child_spec_digest[32])`.
It binds the one compiler-owned supervisor Actor entry plus its fixed
state/message descriptors. Spec digests are computed from leaves to root. A
back edge, self edge, duplicate spec symbol, child with multiple parents,
application-ID mismatch, unreachable emitted spec or depth above 32 rejects
before image emission. The one bootstrap operand has in-degree zero; every
other emitted spec has in-degree one and is reachable from that root.

The linker then traverses the unique tree in preorder, visiting child ordinals
ascending, with checked u64 counters. It rejects more than 1,024 reachable
supervisor instances or more than 4,096 initial Actor instances, where the
latter is every supervisor Actor plus every ordinary child row exactly once.
Counter overflow rejects. This happens before image emission or runtime
reservation. Therefore the static tree has at most 4,095 parent-owned child
monitors; restart never overlaps old and replacement monitors, and the bound is
well below the global 131,072 MonitorRecord cap.

## 10. Supervisor specification and ownership

Strategies are ONE_FOR_ONE=1 and REST_FOR_ONE=2. Restart policies are
PERMANENT=1, TRANSIENT=2 and TEMPORARY=3. Transient restarts for every reason
except NORMAL; permanent always restarts; temporary never restarts.

A required ordinal is every permanent child plus every transient or temporary
child whose `child_retired_bitmap` bit is zero. Readiness, suffix selection and
shutdown use this same definition; an implementer cannot treat a zero reference
as optional unless the policy's no-restart transition set that exact bit.

A no-restart outcome clears the exact child row and live bit only after the old
Actor is CLOSED, its child monitor is closed and its name is UNBOUND, then sets
the exact `child_retired_bitmap` bit. That ordinal is retired for the current
supervisor incarnation. A later REST_FOR_ONE suffix skips it; it never
resurrects a transient normal completion or a temporary child. Permanent
ordinals cannot set a retired bit before supervisor shutdown.

`SupervisorSpecHeaderV1` is 128 bytes aligned to 64:

| Offset | Field |
| ---: | --- |
| 0 | `spec_digest[32]` |
| 32 | `application_id_digest[32]` |
| 64 | `strategy:u32` |
| 68 | `child_count:u32` |
| 72 | `tree_depth:u32` |
| 76 | `flags:u32 = 0` |
| 80 | `child_specs_image_offset:u64` |
| 88 | `child_specs_bytes:u64` |
| 96 | `root_name_digest[32]` |

The child offset is relative to the readonly application-spec segment. Checked
addition remains within that segment, is 64-aligned and names exactly
`child_count * 384` bytes.

`SupervisorChildSpecV1` is 384 bytes aligned to 64:

| Offset | Field |
| ---: | --- |
| 0 | `child_id_digest[32]` |
| 32 | `factory_digest[32]` |
| 64 | `entry_digest[32]` |
| 96 | `state_descriptor_digest[32]` |
| 128 | `message_descriptor_digest[32]` |
| 160 | `packaged_config_digest[32]` |
| 192 | `registry_name_digest[32]` |
| 224 | `ordinal:u32` |
| 228 | `restart_policy:u32` |
| 232 | `shutdown_timeout_ms:u32 = 5000` |
| 236 | `flags:u32` |
| 240 | `max_state_bytes:u64` |
| 248 | `max_mailbox_bytes:u64` |
| 256 | `registry_name_len:u32` |
| 260 | `factory_registry_id:u32` |
| 264 | `registry_name_bytes[64]` |
| 328 | `reserved_zero[56]` |

Flags are HAS_REGISTRY_NAME=1 and IS_SUPERVISOR=2. All other bits reject. When
HAS_REGISTRY_NAME is clear, name length, bytes and digest are zero. When set,
length is 1..63, unused bytes are zero and the digest is over exact used
canonical bytes. IS_SUPERVISOR applies the child-spec binding rule in section
9.1; when clear the target must be an Actor restart factory and
`factory_registry_id` is in `0x1000..0x1fff`. When set,
`factory_registry_id` is zero.

`SupervisorRuntimeV1` is 256 bytes aligned to 64:

| Offset | Field |
| ---: | --- |
| 0 | `lifecycle:u64` |
| 8 | `supervisor_ref:ActorRefV1` |
| 24 | `parent_ref:ActorRefV1` |
| 40 | `spec_digest[32]` |
| 72 | `strategy:u32` |
| 76 | `child_count:u32` |
| 80 | `current_ordinal:u32` |
| 84 | `restart_count:u32` |
| 88 | `restart_timestamps_ns[5]u64` |
| 128 | `stable_since_ns:u64` |
| 136 | `restart_sequence:u64` |
| 144 | `backoff_ticket:u64` |
| 152 | `child_live_bitmap:u64` |
| 160 | `child_restart_bitmap:u64` |
| 168 | `child_runtime_page:u64` |
| 176 | `generation:u64` |
| 184 | `diagnostic_state:u64` |
| 192 | `batch_epoch:u64` |
| 200 | `pending_failure_bitmap:u64` |
| 208 | `stopping_bitmap:u64` |
| 216 | `waiting_bitmap:u64` |
| 224 | `restarted_bitmap:u64` |
| 232 | `child_retired_bitmap:u64` |
| 240 | `batch_drain_position:u64` |
| 248 | `factory_call_sequence:u64` |

`factory_call_sequence` starts at zero and is owned only by the sealed
supervisor turn. Before every ordinary-child construction attempt it is
checked-incremented and the nonzero result is copied into the invocation,
embedded owned-region Actor variant and factory result. Rollback never
decrements or reuses it.
An increment from `UINT64_MAX` enters deterministic RESOURCE_LIMIT escalation
before reserving a child. Nested-supervisor child construction does not consume
this counter because it does not enter the factory registry.

The stable child-runtime page is 2,048 bytes aligned to 64 and contains 64
fixed `SupervisorChildRuntimeSlotV1` rows of 32 bytes:

| Offset | Field |
| ---: | --- |
| 0 | `child_ref:ActorRefV1` |
| 16 | `monitor_handle:RelationHandleV1` |
| 24 | `incarnation:u64` |

An empty child row is all zero. `child_retired_bitmap` distinguishes a
policy-retired empty ordinal from a required empty ordinal awaiting first start
or replacement. A live row has a complete nonzero ref, a MONITOR-kind handle,
the matching live bit and `incarnation` equal to the child's immutable nonzero
ActorSlot `created_sequence`. That sequence is the nonwrapping committed-child
publication identity. The monitor record's captured subject creation epoch must
equal it. Any partial combination, retired/live overlap or created-sequence
mismatch is fatal.

For child_count 64 the valid bitmap mask is all u64 bits; otherwise it is
`(u64(1) << child_count) - 1`. Every child bitmap is masked by that value and
all upper bits are zero. Retired and live are disjoint. An ordinal outside the
mask cannot appear in pending, restart, stopping, waiting or restarted state.

Lifecycle is FREE=0, STARTING=1, RUNNING=2,
STOPPING_CHILDREN=3, WAITING_CHILDREN=4, BACKING_OFF=5, RESTARTING=6,
ESCALATING=7, CLOSED=8 or RETIRED=9. Only the allocator changes FREE to
STARTING. Only the supervisor Actor turn changes a live lifecycle or its
bitmaps. The close owner changes CLOSED to next-generation FREE before allocator
release. Supervisor time is the one active-wait candidate of its authenticated
Actor/coordinator owner in `KernelDeadlineServiceV1`; it allocates no timerfd,
public TIMER descriptor or scope-I/O binding. A matching FIRED delivery may only
install the generation-tagged supervisor cause and enqueue one system event
after the sole returned-old ready-bit winner rechecks event/node/owner, and the
CPU owner claims, revalidates and rescans the singleton completion. A dirty or
due deadline backlog cannot sleep in epoll; no supervisor path clears ACK or
creates another notifier.

There are exactly 1,024 runtime rows and one child page per row. The allocator
leaf is the sole reuse authority. Initial rows are FREE at generation one.
Release requires lifecycle CLOSED, zero child and timer ownership and a scrubbed
2,048-byte page; it scrubs `factory_call_sequence` with the rest of the runtime
row, writes generation plus one, release-publishes FREE and only then sets the
allocator bit. A would-wrap generation publishes RETIRED and never returns its
bitmap bit. Allocation clears that bit before acquire-CASing FREE to STARTING,
sets the new row's sequence to zero and never changes generation itself.

`diagnostic_state` is the closed operation mode IDLE=0, STARTUP=1, RESTART=2,
SHUTDOWN=3 or ESCALATE=4. Every other value is fatal. Legal lifecycle paths are
STARTING to RESTARTING to RUNNING for initial construction; RUNNING to
STOPPING_CHILDREN to WAITING_CHILDREN to BACKING_OFF to RESTARTING to RUNNING
for a restart batch; RUNNING to STOPPING_CHILDREN to WAITING_CHILDREN to CLOSED
for supervisor shutdown; and any nonterminal state to ESCALATING for an
intensity or child-deadline failure. RESTARTING may return to STOPPING_CHILDREN
only when a merged failure expands over an already restarted child. CLOSED goes
to next-generation FREE after complete release, or RETIRED when its generation
would wrap. A parent shutdown in STARTING, BACKING_OFF or RESTARTING cancels the
backoff ticket, sets SHUTDOWN, marks every live child affected and enters
STOPPING_CHILDREN, or CLOSED when none is live. No other backward edge exists.

Supervision uses parent-owned MONITOR relations and never LINK relations. Before
publishing any direct child, the sealed parent turn reserves one owned-monitor
count, one terminal-event credit and one MonitorRecord, installs the monitor in
the parent's page and the unpublished child's incoming page, and publishes it
ACTIVE. It then writes the complete child ActorRef, monitor handle and next
incarnation into the exact child-runtime row, publishes any child name and only
then publishes the already reserved activation ticket and child-live bit. The
row incarnation is that child's ActorSlot `created_sequence`. Every
pre-ticket failure cancels the exact monitor and rolls back in reverse order.
The child cannot execute before this transaction completes.

A child DOWN is accepted only when both its complete ActorRef and MONITOR-kind
handle equal the live child-runtime row and the terminal MonitorRecord captured
subject creation epoch equals row incarnation. Before closing the record, the
system-lane head consumer passes that triple to the sealed supervisor handler;
no source SystemEvent is constructed. The handler closes the monitor, clears
the live bit and zeroes the exact row before policy evaluation. A stale ref,
stale handle, wrong kind/incarnation or second event cannot mutate the row.
Restart reserves a fresh monitor generation before replacement activation.
Supervisor entries expose no ordinary user receive, link, monitor or spawn
capability. Their sole owned monitors are direct-child monitors; reserved,
ACTIVE and terminal-pending rows together never exceed `child_count`, at most
64 and within the sealed owner cap 128. Global monitor exhaustion is a typed
prepublication construction failure. No supervision path allocates a LinkPair
or touches a link page.

The shared sealed constructor validates the complete readonly image and reserves
the SupervisorRuntime row, supervisor ActorSlot, activation ticket, mailbox
storage, backoff timer and every permanent registry-name row before external
publication. A nested supervisor records its complete structural `parent_ref`,
but does not link to or monitor that parent. The application root has zero
`parent_ref` and is created only by authenticated runtime bootstrap. Every
fallible operation precedes each monitor/name/ticket nonfailing interval and
rolls reservations back in reverse order.

Supervisor entries are sealed: they close only through hierarchical shutdown or
completed escalation. Parent shutdown stops every direct child in frozen order;
a nested supervisor must close all descendants before it publishes its own
CLOSED. An invariant violation with uncertain parent ownership fail-stops the
process instead of synthesizing a child-side parent monitor.

STARTED means the supervisor Actor durably owns the accepted spec and the first
bootstrap turn is queued; it does not claim that every child has run. That turn
constructs children from lowest to highest ordinal. For every ordinary child,
it advances `factory_call_sequence`, reserves the exact composite Actor/Task
row, CASes its derived owned region at `record+640` from EMPTY to
ACTOR_RESERVED, reserves the child Memory binding, and executes TD-005-SF's
INIT transaction before monitor,
name, ticket or child-ref publication. A reservation failure before domain open
has a zero pair and returns ACTOR_RESERVED directly to EMPTY after scrub. A root
allocation failure after domain open has a live pair: the same owner closes the
unpublished zero-child/zero-pin domain with local raw OK, clears authority then
domain, scrubs and only then publishes EMPTY. A factory
RESOURCE_EXHAUSTED result is retryable only after the supervisor
acquire-validates the same full union epoch, ACTOR_INITIALIZING state, raw
allocation, call sequence and owner digest; it then CASes ROLLING_BACK. The
factory leaf has already reverse-dropped the initialized prefix exactly once;
the supervisor never calls the generated DROP leaf on this path. It performs
only provider drop, scrub and local domain-close proof before EMPTY, then rolls
back the remaining provisional
child reservations in reverse order, records
RESOURCE_LIMIT and applies its restart policy. Factory ABI mismatch,
corruption, trap or uncertain union ownership fail-stops and cannot become
RUNTIME_ERROR. The
failed initial attempt does not consume restart history; every subsequent
committed replacement does. The application root becomes release READY only
after every required descendant is RUNNING and every registry binding is
visible. No partial tree is release readiness evidence.

## 11. Deterministic restart and escalation

A valid child terminal event must match the exact ActorRef currently stored at
its ordinal. A stale generation is consumed and diagnosed but never changes a
bitmap. A current failure sets its bit in `pending_failure_bitmap` in the sole
supervisor turn.

At RUNNING entry and before every stop or restart selection, pending bits merge
deterministically. ONE_FOR_ONE ORs the bits into `child_restart_bitmap`.
REST_FOR_ONE selects the least ordinal in the union and sets its complete suffix.
The pending bitmap is then cleared and `batch_epoch` increments. Expansion that
includes a child already set in `restarted_bitmap` schedules that child for a
second high-to-low stop before any additional start. Thus simultaneous failures
cannot be lost or double-start one incarnation.

At each merge the supervisor copies the system ring's current enqueue position
to `batch_drain_position`. It may close the batch only after the single consumer
has passed that position and acquire-validation proves every required current
child ActorRef is RUNNING with its complete generation. An event published later
starts the next batch; a stale prior-incarnation event cannot mutate either one.

Affected live children stop serially from highest ordinal to lowest. The
supervisor sets `current_ordinal`, commits shutdown for only that child and arms
its sole generation-tagged active-wait candidate for exactly 5,000ms. The owner
publishes that minimum through the inactive desired lane and dirty-bit protocol;
child-stop wins equal-time scope and other-wait candidates. It does not commit the
next lower shutdown until the current child is CLOSED or is already proven
CLOSED by its exact queued event. Out-of-order child failures may set pending
bits, but cannot advance or reorder this stop cursor. Current-child closure
cancels and republishes the matching minimum before the cursor advances; its
generation-matching deadline fires the fixed fail-stop path only after the CPU
owner's READY-to-CLAIMED rescan. Replacements are constructed serially from
lowest ordinal to highest only after all affected old children are CLOSED.
`stopping_bitmap` names sent shutdowns, `waiting_bitmap` names incomplete joins
and `restarted_bitmap` names successful replacement publications. A batch
completes only when pending is zero, all affected bits are live, every other
batch bitmap is zero and the system lane was drained through the position
captured at the last merge.

The five-entry timestamp ring records every replacement start in Kernel
monotonic nanoseconds. Five starts in any half-open ten-second window are
allowed. A sixth with its oldest retained start less than ten seconds old
transitions to ESCALATING before state construction. Sixty continuous seconds
with every required child RUNNING clears timestamps and restart sequence.

At a committed replacement start, `n=restart_sequence` and ring index is
`n mod 5`. When `restart_count` is below five, the supervisor stores `now_ns` at
that index and increments the count. At count five, that index is the oldest;
`now_ns` earlier than it is fatal monotonic-clock corruption, a difference below
10,000,000,000ns escalates without overwrite, and a difference equal to or
above the boundary overwrites it with count still five. A permitted store then
checked-increments `restart_sequence`; u64 exhaustion escalates RESOURCE_LIMIT.
Any required-child failure clears `stable_since_ns`. The sole supervisor turn
sets it when all required children first become RUNNING; an uninterrupted
60,000,000,000ns interval zeroes all five timestamps, count and sequence.

Initial STARTUP constructs children immediately and does not consume restart
history. A restart batch uses the single `backoff_ticket` serially from the
lowest affected ordinal upward. For each ordinal it computes one delay, waits
for the generation-matching active-wait event, records the committed replacement
start, increments `restart_sequence`, constructs that child and only then moves
to the next ordinal. A stale timer generation is consumed without mutation.

A post-commit reservation/root-allocation resource failure with no allocation,
or a factory resource failure whose complete private owned-region Actor
variant is acquire-proven in the exact TD-005-SF prepublication state before
replacement publication, runs the same synchronous ROLLING_BACK-to-EMPTY proof,
rolls back every other provisional child resource in reverse order, records
RESOURCE_LIMIT for that ordinal and merges the same bit into the next batch. A
factory ABI, corruption or uncertain-union failure is fail-stop instead. It
already counts as the committed replacement start. Permanent and transient
policies retry it through the same bounded history; temporary policy retires the
ordinal. Registry/name invariant failure is corruption and fail-stops instead
of entering this retry path.

For restart sequence `n` from zero, `cap_ms` is
`min(5000, 100 << min(n, 6))`. The exact jitter preimage is:

```text
UTF8("tetra.supervisor.backoff.v1\0")
|| ActorRefV1(supervisor_ref) as 16 physical little-endian bytes
|| LE32(child_ordinal)
|| LE32(0)
|| LE64(n)
|| spec_digest[32]
```

Let `r` be the first eight SHA-256 output bytes interpreted big-endian. Delay is
`100 + (r mod (cap_ms - 99))` milliseconds, an inclusive range 100..cap_ms.

Each child has exactly 5,000ms from committed shutdown intent to CLOSED. At the
deadline, the supervisor CAS-claims the preallocated fatal record, fills
`SupervisorFailStopDiagnosticV1`, release-publishes READY and invokes
`exit_group(70)` without fallible I/O. Live slots, stacks, domains, I/O pins and
relations remain pinned until process exit. Force reclamation and restart are
forbidden because execution cessation is unproved.

The 128-byte diagnostic has magic `0x31534654` at 0, version u32 1 at 4, reason
u32 at 8, affected ordinal u32 at 12, supervisor ActorRefV1 at 16, child
ActorRefV1 at 32, deadline/observed ns u64 at 48/56, spec digest at 64 and Actor
runtime physical ABI digest at 96. Reasons are CHILD_TIMEOUT=1,
RESTART_INTENSITY=2 and ROOT_ESCALATION=3. Atomic state is EMPTY=0, WRITING=1 or
READY=2. A losing fatal path exits 70 without overwriting the winner.

An exhausted non-root supervisor first enters ESCALATING, cancels restart timers
and drains every descendant through the same high-to-low hierarchical shutdown.
Only after all direct children are CLOSED, monitors closed and names UNBOUND
does it terminalize itself with RESOURCE_LIMIT. Its parent's exact child monitor
then publishes DOWN and the parent applies its own frozen child policy. An
application-root escalation records ROOT_ESCALATION and exits 70 without
freeing live state. No supervisor drops a required child, orphans a descendant
or reports READY while escalating.

## 12. Local registry

`ActorSlotV1.registry_name_handle` is the sole Actor-to-name ownership field.
`ActorRelationsRootV1` contains no duplicate binding. `RegistryName` uses the
opaque u64 handle from section 6.1; `SupervisorRef` uses ActorRefV1 bits in a
distinct source namespace.

Names are 1..63 ASCII bytes matching
`[a-z][a-z0-9]*(?:[._-][a-z0-9]+)*`. Uppercase, empty segments, leading or
trailing separators and non-ASCII bytes reject. No locale normalization exists.
The full name digest is
`SHA-256(UTF8("tetra.actor.registry-name.v1\0") || LE32(name_len) ||
name_bytes)`. `registry_name` accepts only a canonical static literal and lowers
to a linker-assigned permanent record handle; runtime strings and interpolation
reject. The linker collects every registry literal and supervised-child name,
sorts them by unsigned canonical bytes and assigns slots 1..N at generation one.
Two distinct canonical byte strings with the same full digest are a hard link
error; digest equality never substitutes for byte equality during construction.
The loader builds all name records and buckets before any Actor or Kernel worker
is published. More than 4,096 distinct names is a link/load failure.

The process admits 4,096 permanent name records. An 8,192-entry bucket table
contains atomic u64 words. Bucket bits 0..3 are EMPTY=0, CLAIMING=1 or
OCCUPIED=2; bits 4..31 contain record_slot_plus_one and bits 32..63 contain the
record generation. Other values reject. The first 64 SHA-256 bits interpreted
big-endian select the start bucket; equality compares length, all bytes and the
full digest. Probing is bounded to 8,192. CLAIMING exists only during the
single-owner loader transaction. Workers start only after every assigned bucket
is OCCUPIED; observing CLAIMING at runtime is fatal publication corruption. A
bucket never names another string.

The sealed supervisor constructor resolves `root_name_digest` by the same start
bucket and bounded probe, requires one OCCUPIED row with equal full digest and
uses that row's complete RegistryNameV1 handle. The linker's distinct-name
collision rejection makes this lookup unique. Absence, a second equal digest or
byte/digest disagreement aborts construction before Actor publication.

`RegistryRecordV1` is 192 bytes aligned to 64:

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | `binding_generation:u64` |
| 16 | `actor_ref:ActorRefV1` |
| 32 | `name_digest[32]` |
| 64 | `name_len:u32` |
| 68 | `bucket_index:u32` |
| 72 | `name_bytes[64]` |
| 136 | `owner_supervisor_ref:ActorRefV1` |
| 152 | `binding_claim:u64` |
| 160 | `bind_sequence:u64` |
| 168 | `reserved_zero[24]` |

Record control state is bits 0..3 and generation is bits 32..63; bits 4..31 are
zero. States are FREE=0, RESERVING_NAME=1, UNBOUND=2, BINDING=3, BOUND=4,
UNBINDING=5 and RETIRED=6.

Loader insertion reserves the assigned FREE record, fills the permanent name
and CAS-claims an EMPTY bucket with the complete handle. It release-publishes
record UNBOUND first and bucket OCCUPIED second. After bucket claim, a loader
failure keeps the row unpublished and aborts process startup; it never starts a
worker with partial buckets. Duplicate canonical names share one assigned row.

Binding CASes UNBOUND to BINDING and sets `binding_claim` to checked
`binding_generation + 1`. Only that claim owner may write ActorRef and owner
supervisor; `bind_sequence` is set to the identical claim value.
A prepublication failure validates the same claim, clears provisional fields
and release-CASes BINDING to UNBOUND. It cannot strand BINDING. Successful
publication copies the claim to binding generation, clears `binding_claim` and
release-publishes BOUND. Lookup
acquires BOUND, copies ActorRef, then rechecks the complete control word.

A binding-generation increment that would wrap publishes
RETIRED before a new ActorRef exists and escalates the owning supervisor with
RESOURCE_LIMIT. It never reuses zero or an old value.

Lookup returns ABSENT for UNBOUND, BINDING or UNBINDING without reading
provisional ActorRef fields. BOUND with a mismatched message descriptor returns
TYPE_MISMATCH; a matching row returns the complete ActorRef. RESERVING_NAME
after worker startup is fatal loader-publication corruption.

Named child construction reserves its activation ticket and queue credit,
reaches registry-unpublished READY and completes every fallible step. It then
writes the complete ActorRef into the name record, writes the RegistryNameV1
handle into ActorSlot, and release-publishes BOUND. In the parent's required
nonfailing no-safepoint interval it next changes the already reserved activation
ticket to PUBLISHED and release-publishes its queue cell. The Actor cannot run,
close or reuse before the name is visible.

Cleanup CASes BOUND to UNBINDING only for the matching complete ActorRef and
owner supervisor. It clears ActorRef and owner and publishes UNBOUND before slot
reuse, then clears only the matching ActorSlot handle. Replacement binding is
legal only after old CLOSED and UNBOUND. A
cached old ActorRef remains stale forever.

## 13. Resource limits

The SystemEvent pool is exactly 16,777,216 bytes and remains charged to the
existing SYSTEM_LANE 16 MiB class. Relation and supervision metadata use a
sealed 67,108,864-byte subledger inside the existing STATE_TASK_REGION 512 MiB
class. The 4,096 embedded 256-byte `ActorTaskOwnedRegionV1` components account
for exactly 1,048,576 bytes of that class; they are part of the one 3,670,016-
byte composite Actor/Task mapping, never a side mapping or second allocation.
The structured runtime additionally seals 46,153,728 bytes in the same class.
No ninth ActorSlot charge is added. Initialization reserves the one-GiB parent,
then the relation subledger, owned-region component charge and structured
mapping in that order; it commits and zeroes every fixed byte and publishes no
Actor until all three layouts validate. Failure rolls those reservations back
in exact reverse order without unmapping any component independently.

The metadata layout is exact:

| Storage | Bytes |
| --- | ---: |
| 4,096 roots | 524,288 |
| link/owned-monitor/incoming-monitor/watch pages | 23,068,672 |
| 32,768 link pairs | 4,194,304 |
| 131,072 monitors | 16,777,216 |
| 32,768 node watches | 4,194,304 |
| 262,144 credit metadata rows | 8,388,608 |
| 65,536 unordered-pair claims | 4,194,304 |
| 4,096 registry records plus 8,192 buckets | 851,968 |
| 1,024 supervisor runtimes plus child pages | 2,359,296 |
| 131,072 node-watch route heads | 1,048,576 |
| hierarchical allocator index | 65,536 |
| **Used fixed metadata** | **65,667,072** |
| Permanently unavailable zero tail | 1,441,792 |
| **Subledger total** | **67,108,864** |

`RelationMetadataArenaV1` uses these immutable byte ranges from its 64-aligned
base:

| Range | Storage |
| --- | --- |
| 0..524,287 | Actor relation roots |
| 524,288..1,572,863 | link pages |
| 1,572,864..5,767,167 | owned-monitor pages |
| 5,767,168..22,544,383 | incoming-monitor pages |
| 22,544,384..23,592,959 | node-watch pages |
| 23,592,960..27,787,263 | link-pair records |
| 27,787,264..44,564,479 | monitor records |
| 44,564,480..48,758,783 | node-watch records |
| 48,758,784..57,147,391 | system-credit metadata |
| 57,147,392..61,341,695 | unordered-pair claims |
| 61,341,696..62,128,127 | registry records |
| 62,128,128..62,193,663 | registry buckets |
| 62,193,664..62,455,807 | supervisor runtimes |
| 62,455,808..64,552,959 | supervisor child-runtime pages |
| 64,552,960..65,601,535 | node-watch route heads |
| 65,601,536..65,667,071 | allocator index |
| 65,667,072..67,108,863 | unavailable zero tail |

`RelationAllocatorIndexV1` is 65,536 bytes aligned to 64. Its first 64 bytes
are eight atomic u64 round-robin cursors for relation credit, emergency credit,
working credit, monitor, link pair, node watch, registry record and supervisor.
The remaining allocator ranges are:

| Range | Bitmap |
| --- | --- |
| 64..32,831 | credit leaf, 262,144 bits |
| 32,832..33,343 | credit level 1, 4,096 bits |
| 33,344..33,407 | credit level 2, 64 bits |
| 33,408..49,791 | monitor leaf, 131,072 bits |
| 49,792..50,047 | monitor level 1, 2,048 bits |
| 50,048..50,111 | monitor level 2, 32 used bits |
| 50,112..54,207 | link-pair leaf, 32,768 bits |
| 54,208..54,271 | link-pair level 1, 512 used bits |
| 54,272..58,367 | node-watch leaf, 32,768 bits |
| 58,368..58,431 | node-watch level 1, 512 used bits |
| 58,432..58,943 | registry leaf, 4,096 bits |
| 58,944..59,007 | registry level 1, 64 used bits |
| 59,008..59,135 | supervisor leaf, 1,024 bits |
| 59,136..59,199 | supervisor level 1, 16 used bits |
| 59,200..65,535 | reserved zero |

Bootstrap zeroes all non-control bytes, all roots and index pages, every event
node, every registry bucket and the unavailable tail. It then writes these
exact initial authorities before any allocator or worker is published:

```text
LinkPair control       = (u64(1) << 32) | (u64(LINK_PAIR) << 4) | FREE
Monitor control        = (u64(1) << 32) | (u64(MONITOR) << 4) | FREE
NodeWatch control      = (u64(1) << 32) | (u64(NODE_WATCH) << 4) | FREE
SystemCredit control   = (u64(1) << 32) | FREE
LinkClaim control      = (u64(1) << 32) | FREE
RegistryRecord control = (u64(1) << 32) | FREE
Supervisor lifecycle   = FREE
Supervisor generation  = 1
```

Generation zero is invalid in every published handle or runtime row. Reuse
preserves the relation table's fixed kind while incrementing its generation.
All eight allocator cursors start at zero. Every valid leaf bit starts one; a
level-1 bit is one exactly when its corresponding 64-bit leaf word is nonzero,
and a level-2 bit is one exactly when its corresponding 64-bit level-1 word is
nonzero. Unused upper bits in monitor level 2 and supervisor level 1 are zero.
The registry loader clears the exact assigned-record leaves while claiming
them; every unassigned registry leaf remains one. Initialization mismatch is a
startup fatal error before a worker exists.

One leaf bit means the matching control word is FREE. Allocation uses the pool
cursor, acquire-loads summaries, CAS-clears exactly one leaf bit and repairs a
summary only after observing the child word zero. The leaf winner then
full-control-CASes the expected FREE generation to the pool's reservation state;
any disagreement is fatal bitmap corruption. Release first scrubs and
release-publishes the next-generation FREE control, then release-sets its leaf
and summary bits. A stale summary can cause a bounded retry but never duplicate
an allocation. Credit cursors are confined to their three slot ranges.

The zero tail is never allocated and must remain zero. The subledger cannot be
borrowed by ordinary state, Task results or mailboxes even though it is charged
under the same parent class. Relation metadata, the embedded owned-region
components and structured mapping consume exactly 114,311,168 fixed bytes and
leave exactly 422,559,744 dynamic bytes for Actor state, Task payload and Task
results while preserving the 8 MiB per-object cap. Any reservation or
arithmetic mismatch fails before Actor publication. Full RSS evidence includes
the relation subledger, complete composite Actor/Task mapping, structured
mapping and event pool; accounting evidence proves the 1 MiB owned-region
component is charged once, not mapped or charged twice.

## 14. Canonical physical ABI preimage

The following UTF-8 bytes, including the final LF and no CR, are the canonical
preimage. The declared SHA-256 is recorded immediately after the block.

```text
schema=tetra.actor.relations-supervision.physical-abi.v1
target=linux-x64
endian=little
actor_runtime_dependency|base_physical_sha256=b5ce0e2a76a2020b7ef1dd0dd55e3e8291f8e69ed6649ba0923b09fc3ea6076c|kind13_composite_sha256=5ffd186a6b202c7de1b7792b340dfbabcc556d929c7a5b7d712f6f2b81f03461|actor_task_composite_bytes=3670016|record_bytes=896|owned_region_offset=640|owned_region_component_bytes=1048576|rows=4096
supervisor_factory_registry_dependency|decision=TD-005-SF|canonical_sha256=58fe0a00e80baf84fb7b0cc4f50921321503a9b7d121c98611ad78c3c4b4b109|tobj=8|regions=RX,R--,RW-|dispatch=direct_init_drop_switches|rows=4096|invocation_bytes=384|result_bytes=256
relation_handle|size=8|slot_plus_one=bits0..17|kind=bits18..19|reserved_zero=bits20..31|generation=bits32..63|slot_mask=0x0003ffff
relation_handle_kind|LINK_PAIR=1|max32768|MONITOR=2|max131072|NODE_WATCH=3|max32768
opaque_generation_handle|size=8|slot_plus_one=u32@0|generation=u32@4|namespaces=system_credit,registry_name
relation_event_kind_map|EXIT=LINK_PAIR|DOWN=MONITOR|NODE_DOWN=NODE_WATCH|INTERNAL_TERMINAL_INTENT=LINK_PAIR
erased_actor_ref|size=16|same_bits=ActorRefV1|lifecycle_only=true|typed_conversion=equal_typed_witness
monitor_ref|size=8|same_bits=RelationHandleV1|kind=MONITOR|affine=true|copy=false|demonitor_consumes=true
erased_monitor_ref|size=8|same_bits=RelationHandleV1|lifecycle_only=true|authority_conversion=forbidden|identity_check=borrow_equal_typed_witness
node_watch_ref|size=8|same_bits=RelationHandleV1|kind=NODE_WATCH|source_constructible=false|affine=true|copy=false|unwatch_consumes=true
erased_node_watch_ref|size=8|same_bits=RelationHandleV1|kind=NODE_WATCH|lifecycle_only=true|authority_conversion=forbidden|identity_check=borrow_equal_typed_witness
node_identity_dependency|size=24|route_index=0|node_id=4|route_generation=8|reserved_zero=12|node_epoch=16|authority=TD-005-D
node_down_reason|HEARTBEAT_TIMEOUT=1|CONTROL_LOSS=2|SELF_NODE_DOWN=3|SIGNED_DRAIN=4|MEMBERSHIP_REMOVED=5|REVOCATION=6|PROTOCOL=7|BROKER_SESSION_LOSS=8|authority=TD-005-D
source_enum_ordinal|zero_based_declaration_order=true|payload_abi=generated_Tetra_enum
source_node_watch|watch_status=watching,already_down,resource_exhausted,invalid,stale,shutdown|unwatch_status=removed,terminal_won,suppressed,invalid,stale,shutdown|node_down_payload=AnyNodeWatchRef,NodeIdentity,NodeDownReason|checked_identity=borrow_equal_typed_witness
source_erased_identity_check|monitor=matched,not_equal|node_watch=matched,not_equal|borrow_witness=true|returns_authority=false
source_remote_monitor|failure=resource_exhausted,invalid,stale,revoked,shutdown,runtime_error|create_status=monitoring,target_exited,not_created,pending,revoked_indeterminate|demonitor_status=removed,terminal_won,suppressed,pending,invalid,stale,shutdown|resolution_deadline=CLOCK_MONOTONIC
relation_control|state=bits0..3|kind=bits4..7|reserved=bits8..31|generation=bits32..63
relation_state|FREE=0|RESERVING=1|ACTIVE=2|TERMINAL_CLAIMED=3|TERMINAL_READY=4|CANCELING=5|CLOSED=6|RETIRED=7
relation_kind|LINK_PAIR=1|MONITOR=2|NODE_WATCH=3
relation_index_slot|NONE=0xffffffff|valid=0..page_capacity_minus_one|initialize=NONE|remove_to=NONE_after_exact_handle_CAS
relation_transition|FREE-RESERVING-ACTIVE|RESERVING-CLOSED-FREE_OR_RETIRED|ACTIVE-TERMINAL_CLAIMED-TERMINAL_READY-CLOSED-FREE_OR_RETIRED|ACTIVE-CANCELING-CLOSED-FREE_OR_RETIRED
relations_root|size=128|align=64|admission_word=0|actor_generation=8|relation_count_word=16|system_credit_word=24|system_queue_generation=32|supervisor_runtime=40|incoming_monitors_root=48|trap_exit_word=56|creation_epoch=64|relation_wait_epoch=72|remote_lease_root=80|reserved_zero=88:40
remote_lease_root|size=8|zero=none|slot_plus_one=u32@0|max4096|generation=u32@4|wrap=retire|writer=TD005D_application_completion_owner|creation_holds_actor_relation_admission|publication_order=OPEN_root_then_root_CAS_then_RESERVING_supervisor_then_page_and_count|before=spawn_id_or_quarantine_or_encode_or_first_DATA|clear_after_all_authenticated_detach|actor_CLOSED_requires_zero
admission_word|state=bits0..1|creator_count=bits2..31|epoch=bits32..63
admission_transition|unpublished_zero-OPEN_epoch1|OPENe-CLOSINGe-CLOSEDe|CLOSEDe-OPEN_epoch_e_plus1|epoch_wrap=actor_slot_retired|published_epoch_zero=forbidden
relation_count_word|links=bits0..5|max32|owned_monitors=bits6..13|max128|incoming_monitors=bits14..23|max512|node_watches=bits24..29|max32|reserved=bits30..63
system_credit_word|reserved=bits0..9|queued=bits10..19|reserved_zero=bits20..63|reserved_plus_queued_le512
relation_page|links=256:64:32xatomic_u64|owned_monitors=1024:64:128xatomic_u64|incoming_monitors=4096:64:512xatomic_u64|watches=256:64:32xatomic_u64
link_pair|size=128|align=64|control=0|pair_sequence=8|left_ref=16|right_ref=32|left_creation_epoch=48|right_creation_epoch=56|left_credit=64|right_credit=72|terminal_subject=80|terminal_reason_kind=96|terminal_reason_code=100|claim_bucket=104|claim_generation=108|left_index_slot=112|right_index_slot=116|reserved_zero=120:8
monitor_record|size=128|align=64|control=0|relation_sequence=8|owner_ref=16|subject_ref=32|owner_creation_epoch=48|subject_creation_epoch=56|reserved_credit=64|terminal_reason_kind=72|terminal_reason_code=76|owner_index_slot=80|subject_index_slot=84|remote_monitor_token=88:32|reserved_zero=120:8
monitor_shape|LOCAL=owner_route0,subject_route0,owner_epoch_nonzero,subject_epoch_nonzero,credit_nonzero,owner_index_valid,subject_index_valid,token_zero|LOCAL_OWNER_ONLY=owner_route0,subject_route0,owner_epoch_nonzero,subject_epoch_nonzero,credit_nonzero,owner_index_valid,subject_index_NONE,token_zero,immediate_terminal_only|REMOTE_SUBJECT=owner_remote,subject_route0,owner_epoch_authenticated,subject_epoch_nonzero,credit_zero,owner_index_NONE,subject_index_valid,token_nonzero
monitor_owner_half|RESERVING=owner_route0,subject_remote,owner_epoch_nonzero,subject_epoch_zero,credit_nonzero,owner_index_valid,subject_index_NONE,token_zero
monitor_owner_half|ACTIVE_or_terminal=owner_route0,subject_remote,owner_epoch_nonzero,subject_epoch_nonzero,credit_nonzero,owner_index_valid,subject_index_NONE,token_nonzero
remote_monitor_source|one_MonitorRef_table=true|protocol=CREATE_ACK_CANCEL_QUERY|ACK_is_attach_commit=true|ACK_before_DOWN=true|create_horizon_ms=120000|subject_expiry_after_stop_renew_ms=10000|local_flush=QUEUED_to_SUPPRESSED
node_watch_record|size=128|align=64|control=0|relation_sequence=8|owner_ref=16|node_identity=32:24|owner_creation_epoch=56|reserved_credit=64|terminal_reason_kind=72|terminal_reason_code=76|owner_index_slot=80|reserved_zero_u32=84|route_prev=88|route_next=96|terminal_outage_generation=104|route_state_sequence=112|reserved_zero=120:8
node_watch_route_heads|size=1048576|align=64|entries=131072xatomic_u64|entry0_zero=true|writer=application_completion_owner|max_traversal=32768
link_claim|size=64|align=64|control=0|left_ref=8|right_ref=24|pair_handle=40|claim_sequence=48|reserved_zero=56
link_claim_control|FREE=0|CLAIMING=1|LIVE=2|TOMBSTONE=3|RETIRED=4|state_bits=0..3|generation_bits=32..63
link_claim_transition|FREEg-CLAIMINGg-LIVEg-TOMBSTONEg|CLAIMINGg-TOMBSTONEg|TOMBSTONEg-CLAIMINGgplus1|wrap=RETIRED
link_claim_hash|sha256_domain=tetra.actor.link-pair.v1_NUL|actor_refs=canonical_left_then_right_le16|start=be64_digest0_mask65535|probe_cap=65536
system_credit_meta|size=32|align=8|control=0|destination_ref=8|system_queue_generation=24
system_credit_state|FREE=0|CLAIMING=1|RESERVED=2|PUBLISHING=3|QUEUED=4|SUPPRESSED=5|CONSUMING=6|RETIRED=7|generation_bits=32..63
system_credit_transition|FREE-CLAIMING-RESERVED|RESERVED-PUBLISHING-QUEUED-CONSUMING|QUEUED-SUPPRESSED-CONSUMING|RESERVED-CONSUMING|CONSUMING-FREE_NEXT_OR_RETIRED
system_event|size=64|align=64|credit_handle=0|kind=8|flags=12|relation_handle=16|subject_ref=24|node_id=40|reason_kind=44|node_epoch=48|reason_code=56|reserved_zero=60
system_event_kind|EXIT=1|DOWN=2|NODE_DOWN=3|INTERNAL_TERMINAL_INTENT=4
system_event_flag|TRAPPED=1|REMOTE=2|INTERNAL=4
system_event_variant|EXIT=flagsTRAPPED,handleLINK_PAIR,subjectRouteZero,nodeZero,localReason|DOWN_LOCAL=flagsZero,handleMONITOR,subjectRouteZero,nodeZero,localReason|DOWN_REMOTE=flagsREMOTE,handleMONITOR,subjectRemote,nodeAuthenticatedNonzero,TD005DTerminalReason|NODE_DOWN=flagsREMOTE,handleNODE_WATCH,subjectZero,nodeAuthenticatedNonzero,TD005DNodeReason|INTERNAL_TERMINAL_INTENT=flagsINTERNAL,handleLINK_PAIR,subjectTerminal,nodeZero,localReason
reason_kind|NORMAL=0|SHUTDOWN=1|ERROR=2|CANCELED=3|KILLED=4|NODE_DOWN=5|PROTOCOL_ERROR=6|RUNTIME_ERROR=7
actor_terminal_mapping|NORMAL1=NORMAL0:0|ERROR2=ERROR2:0|CANCELED3=CANCELED3:0|SHUTDOWN4=SHUTDOWN1:0|SUPERVISOR_STOP5=SHUTDOWN1:1|NODE_DOWN6=NODE_DOWN5:0|RESOURCE_LIMIT7=RUNTIME_ERROR7:1
relation_cap|link_pairs=32768|monitors=131072|node_watches=32768|link_claims=65536
actor_relation_cap|links=32|owned_monitors=128|incoming_monitors=512|node_watches=32|system_queue=512
system_event_pool|bytes=16777216|nodes=262144|relation_slots=0..229375|emergency_slots=229376..233471|working_slots=233472..262143
supervisor_spec_header|size=128|align=64|spec_digest=0|application_id_digest=32|strategy=64|child_count=68|tree_depth=72|flags=76|child_specs_image_offset=80|child_specs_bytes=88|root_name_digest=96
supervisor_child_spec|size=384|align=64|child_id_digest=0|factory_digest=32|entry_digest=64|state_descriptor_digest=96|message_descriptor_digest=128|packaged_config_digest=160|registry_name_digest=192|ordinal=224|restart_policy=228|shutdown_timeout_ms=232|flags=236|max_state_bytes=240|max_mailbox_bytes=248|registry_name_len=256|factory_registry_id=260:u32|registry_name_bytes=264:64|reserved_zero=328:56
supervisor_child_flag|HAS_REGISTRY_NAME=1|IS_SUPERVISOR=2|all_other_bits_reject
supervisor_child_factory_id|ordinary=0x1000..0x1fff|nested_supervisor=0|registry_digest_and_full_factory_digest_validate_before_dispatch
supervisor_factory_identity|factory_key=SHA256_key_domain_plus_initializer_entry_state_message_config|id=0x1000_plus_unsigned_key_ordinal|factory_digest=SHA256_final_domain_plus_LE32id_plus_key|different_preimage_equal_key_digest=link_error
supervisor_required_child|permanent=always|transient=until_NORMAL_retirement|temporary=until_first_terminal_or_construction_failure|retirement_authority=child_retired_bitmap|required_empty_in_RUNNING=corruption
supervisor_runtime|size=256|align=64|lifecycle=0|supervisor_ref=8|parent_ref=24|spec_digest=40|strategy=72|child_count=76|current_ordinal=80|restart_count=84|restart_timestamps_ns=88:40|stable_since_ns=128|restart_sequence=136|backoff_ticket=144|child_live_bitmap=152|child_restart_bitmap=160|child_runtime_page=168|generation=176|diagnostic_state=184|batch_epoch=192|pending_failure_bitmap=200|stopping_bitmap=208|waiting_bitmap=216|restarted_bitmap=224|child_retired_bitmap=232|batch_drain_position=240|factory_call_sequence=248:u64
supervisor_factory_call_sequence|initial=0|ordinary_attempt=checked_increment_before_reservation|nonzero_nonwrapping|rollback_never_reuses|UINT64_MAX=RESOURCE_LIMIT_escalation|nested_supervisor=no_increment
supervisor_lifecycle|FREE=0|STARTING=1|RUNNING=2|STOPPING_CHILDREN=3|WAITING_CHILDREN=4|BACKING_OFF=5|RESTARTING=6|ESCALATING=7|CLOSED=8|RETIRED=9
supervisor_operation|IDLE=0|STARTUP=1|RESTART=2|SHUTDOWN=3|ESCALATE=4
supervisor_transition|allocate=FREE-STARTING|startup=STARTING-RESTARTING-RUNNING|restart=RUNNING-STOPPING-WAITING-BACKING_OFF-RESTARTING-RUNNING|shutdown=NONTERMINAL-STOPPING-WAITING-CLOSED|release=CLOSED-FREE_NEXT_OR_RETIRED|failure=NONTERMINAL-ESCALATING
supervisor_deadline_binding|one_active_wait_candidate_in_owner_KernelDeadlineServiceV1|no_timerfd_public_TIMER_descriptor_or_scope_IO_binding
supervisor_deadline_order|child_stop_first_equal|returned_old_ready_bit_winner_only|CPU_owner_READY_CLAIMED_rescan_first_cause|CONSUMED_ACK_before_next_minimum
supervisor_stop_order|serial_high_to_low|one_current_ordinal|one_generation_active_wait|deadline_ms=5000|advance_after_exact_CLOSED_and_republish_minimum
supervisor_restart_order|after_all_old_CLOSED|serial_low_to_high|pair_zero_RESERVED_direct_EMPTY|live_pair_no_allocation_domain_close_OK_then_EMPTY|proven_factory_resource_failure=leaf_prefix_drop_once_then_synchronous_ROLLING_BACK_to_EMPTY_then_remerge|factory_ABI_corruption_or_uncertain_union=fail_stop_70
supervisor_restart_window|index=restart_sequence_mod5|count=0..5|sixth_reject_if_now_minus_oldest_lt10000000000ns|equality_allowed=true|stable_reset_ns=60000000000|sequence_wrap=escalate_RESOURCE_LIMIT
supervisor_child_runtime_slot|size=32|align=8|child_ref=0|monitor_handle=16|incarnation=24
supervisor_child_runtime_page|size=2048|align=64|entries=64x32
supervisor_bitmap|valid_mask=child_count64_all_ones_else_one_shift_count_minus1|upper_bits_zero=true|retired_and_live_disjoint=true
supervisor_child_relation|kind=MONITOR|one_parent_owned_per_published_child|user_relations_on_supervisor=forbidden|max_owned=64|link_pairs_used=0|down_match=ref_and_handle_and_created_sequence
supervisor_fail_stop_diagnostic|size=128|align=64|magic=0|version=4|reason=8|affected_ordinal=12|supervisor_ref=16|child_ref=32|deadline_ns=48|observed_ns=56|spec_digest=64|actor_runtime_digest=96
supervisor_fail_stop_reason|CHILD_TIMEOUT=1|RESTART_INTENSITY=2|ROOT_ESCALATION=3
supervisor_cap|children=64|depth=32|process=1024|restarts=5|window_ms=10000|stable_reset_ms=60000|shutdown_ms=5000|config_bytes=65536
supervisor_static_tree|traversal=preorder_child_ordinal_ascending|reachable_supervisors_le1024|initial_actor_instances_le4096|checked_u64|internal_monitor_edges_le4095|reject_before_image
registry_bucket|size=8|align=8|state=bits0..3|record_slot_plus_one=bits4..31|generation=bits32..63|EMPTY=0|CLAIMING=1|OCCUPIED=2
registry_record|size=192|align=64|control=0|binding_generation=8|actor_ref=16|name_digest=32|name_len=64|bucket_index=68|name_bytes=72:64|owner_supervisor_ref=136|binding_claim=152|bind_sequence=160|reserved_zero=168:24
registry_state|FREE=0|RESERVING_NAME=1|UNBOUND=2|BINDING=3|BOUND=4|UNBINDING=5|RETIRED=6|generation_bits=32..63
registry_cap|distinct_names=4096|buckets=8192|name_bytes=63|probe_cap=8192
registry_initialization|linker_sort=unsigned_canonical_bytes|slots=1_to_N_generation1|distinct_bytes_equal_digest=link_error|sealed_root_lookup=full_digest_unique|loader_all_before_workers|runtime_claiming=fatal
relation_allocator_index|size=65536|align=64|cursor_header=0:64|credit_leaf=64:32768|credit_l1=32832:512|credit_l2=33344:64|monitor_leaf=33408:16384|monitor_l1=49792:256|monitor_l2=50048:64|link_leaf=50112:4096|link_l1=54208:64|watch_leaf=54272:4096|watch_l1=58368:64|registry_leaf=58432:512|registry_l1=58944:64|supervisor_leaf=59008:128|supervisor_l1=59136:64|reserved_zero=59200:6336
pool_initial_control|link_pair=0x0000000100000010|monitor=0x0000000100000020|node_watch=0x0000000100000030|credit=0x0000000100000000|link_claim=0x0000000100000000|registry=0x0000000100000000|supervisor_generation=1|supervisor_lifecycle=0|generation_zero_invalid=true
allocator_initialization|cursors_zero=true|valid_leaf_bits_one=true|l1_bit_iff_leaf_word_nonzero|l2_bit_iff_l1_word_nonzero|unused_upper_bits_zero=true|registry_assigned_leaf_cleared_by_loader
relation_metadata_arena|bytes=67108864|roots=0:524288|link_pages=524288:1048576|owned_monitor_pages=1572864:4194304|incoming_monitor_pages=5767168:16777216|watch_pages=22544384:1048576|link_pairs=23592960:4194304|monitors=27787264:16777216|node_watches=44564480:4194304|credit_meta=48758784:8388608|link_claims=57147392:4194304|registry_records=61341696:786432|registry_buckets=62128128:65536|supervisor_runtimes=62193664:262144|supervisor_child_runtime_pages=62455808:2097152|node_watch_route_heads=64552960:1048576|allocator_index=65601536:65536|zero_tail=65667072:1441792
relation_metadata_charge|state_task_region_subledger_bytes=67108864|embedded_owned_region_component_bytes=1048576|structured_mapping_bytes=46153728|fixed_total_bytes=114311168|dynamic_state_task_bytes=422559744|used_bytes=65667072|zero_tail_bytes=1441792|system_event_bytes_excluded=16777216
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=a777277fde8e94752487f91abb9e0cd2f172144213bbfda7809df167de870bc8
payload_sha256=f6cf13a0bfaa446e13209be0f9312269723dd025b1cf4cc77a17e9a20bcf16ee
-->

Canonical physical ABI SHA-256:
`f6cf13a0bfaa446e13209be0f9312269723dd025b1cf4cc77a17e9a20bcf16ee`.

## 15. Migration

V1-067 replaces current raw relation arrays and legacy system-event
interpretation in one atomic migration. It introduces dual-root monitor indexes,
the credit metadata table, unordered-pair claim table, internal terminal intent and
head suppression together; partial activation is forbidden. V1-068 then adds
the compiler image grammar, supervisor batch state and registry authority. Its
factory objects require the atomic TOBJ v8 Code/RData/Data migration in
TD-005-SF; mixed v7/v8 objects or a writable factory image reject.

Existing objects, single-slot ActorRefs, raw monitor integers, generic system
receive enums, a mismatched decision digest or another physical ABI fail before
relation reservation. There is no mixed M:N relation runtime.

## 16. Compatibility

Stable `lib.core.actors` spelling may be preserved only through generated
wrappers whose closed results match section 9. The existing untyped
`SystemMessage` becomes the non-generic `SystemEvent`; a wrapper cannot recover
a message capability from `AnyActorRef`. The old boolean demonitor wrapper maps
REMOVED and SUPPRESSED to true and all other nonfatal outcomes to false.

Compatibility does not permit truncated generations, arbitrary queue deletion,
user-constructible events, a second registry owner, dynamic restart closures or
ticket publication before registry visibility.

## 17. Failure behavior

Cap exhaustion, a terminal target, name conflict, remote target and restart
intensity return their closed typed outcomes before forbidden mutation. A stale
user handle returns STALE without reading recycled fields. Corrupt state or
reserved bits, bitmap/control disagreement, impossible credit arithmetic,
duplicate close ownership, post-reservation ring failure, forged system kind,
live child past deadline or ABI/digest mismatch invokes `exit_group(70)` after
publishing the preallocated diagnostic where that path defines one. No fatal
path retries an externally visible operation.

## 18. Negative tests

Required machine-checkable negatives include:

- two same-key link creators at every claim/table/index interleaving;
- unlink versus endpoint termination for every control CAS winner;
- monitor creation paused before and after each owner/subject insertion while
  target cleanup closes admission;
- target closure at each owner-only monitor branch, proving subject index NONE
  never reads or clears slot zero and every live-path reservation rolls back;
- owner and subject cleanup racing demonitor and event publication;
- LOCAL/REMOTE_OWNER/REMOTE_SUBJECT shape substitution, zero/nonzero token
  mismatch and local-versus-remote demonitor API confusion;
- MonitorRef copy, double demonitor and use after every consuming local or
  remote demonitor result, proving that all closed arms invalidate authority;
- AnyMonitorRef used as demonitor authority, conversion to MonitorRef or table
  selector, plus equal and unequal checked comparisons while the borrowed typed
  witness remains independently owned;
- AnyNodeWatchRef event identity used as unwatch authority, converted or cast to
  NodeWatchRef, copied as authority or used as a table selector, plus equal and
  unequal checked comparisons while the borrowed typed witness remains owned;
- remote target death before CREATE, before MONITOR_ACK and after ACK; lost ACK,
  CANCEL and QUERY plus the exact 120-second ambiguity horizon;
- paired remote monitor token reuse, subject ACTIVE without D terminal credit,
  zero-token or zero-subject-epoch ACTIVE/terminal owner and source monitoring
  result before the matching MONITOR_ACK;
- MONITOR_ACK/DOWN reordering, lost-ACK query/expiry resolution and DOWN
  attempted against a zero-token RESERVING owner;
- source CONTROL loss with both ACTIVE token-bound and zero-token RESERVING
  owners, proving exactly one BROKER_SESSION_LOSS DOWN only for the ACTIVE half
  and `revoked_indeterminate` without DOWN for the RESERVING half;
- per-target RESERVED+QUEUED values 511, 512 and attempted 513;
- global event slot exhaustion while an already reserved event remains owed;
- suppression before cell publication, at ring head and after CONSUMING;
- proof that suppression never mutates a non-head sequence cell;
- internal terminal intent forgery, source exposure and second user turn;
- every invalid SystemEvent kind/flag/handle/subject/node/reason combination;
- stale relation, credit, registry and Actor generations plus kind substitution;
- equal relation slot and generation encoded once as LINK_PAIR and once as
  MONITOR, proving that the mismatched kind rejects before either table access;
- full u64 Actor generation mismatch with equal low 32 bits;
- published admission epoch zero, root reuse before every page/count is empty,
  stale wait notification after Actor generation change and epoch wrap;
- stale/duplicate RemoteLeaseRootHandle, spawn-ID allocation/quarantine/encode/
  first DATA before OPEN-root CAS plus pending-supervisor page/count publication,
  cleanup during pending SPAWN_PREPARE and SPAWN_CLAIM, and Actor CLOSED before
  authenticated detach clears the exact handle;
- unordered-pair hash collision and full 65,536-row probe bound;
- nonzero route passed to local link/monitor and route-zero node watch;
- forged or stale 24-byte NodeIdentity, route generation/epoch replacement and
  every closed NodeWatchStatus/NodeUnwatchStatus result arm;
- node-watch unlink at route head/middle/tail, detached CANCELING tombstones,
  1,024-row fanout continuations and corrupt cycle at record 32,769;
- DOWN-to-reconnect ordering, immediate already-DOWN watch plus flush and one
  NODE_DOWN per outage generation with the original NodeWatchRef identity;
- invalid terminal reason mapping and every undeclared reason/code pair;
- duplicate registry literals, partial loader buckets, binder rollback before
  BOUND and binding-claim mismatch;
- injected distinct registry-name bytes with one full digest and missing or
  duplicate root-name digest resolution;
- Actor execution attempt before BOUND and stale name after replacement;
- malformed factory grammar, generic/async/capturing factory, mutable or
  escaping config borrow, ambient effect, descriptor/call-ABI mismatch,
  indirect dispatch, duplicate ordinal/name, cyclic tree and depth 33;
- circular final-digest ID assignment, key collision with different preimage,
  input-order-dependent IDs and wrong zero/one/two/three/4,096-row tree golden;
- factory ID/key/final-digest/config substitution, 384-byte invocation or
  256-byte result mismatch, wrong composite slot/union epoch/full
  generation/binding,
  injected construction/adoption failure, double drop and writable RData
  alias;
- zero-allocation failure with a still-live child-domain pair, direct EMPTY
  before local close, and supervisor repetition of the factory leaf's prefix
  drop;
- zero, reused or wrapping `factory_call_sequence`, sequence rollback after a
  failed attempt, nested-supervisor increment and ordinary-child construction
  without an increment;
- zero or two bootstrap roots, nested source start, shared child spec,
  unreachable spec and parent/child application-ID mismatch;
- static trees with 1,025 supervisor instances, 4,097 initial Actor instances
  and checked-counter overflow before image emission;
- simultaneous child failures in every supervisor lifecycle state;
- supervisor construction with exactly 64 child monitors and attempted child
  65, while proving every LinkPair/page/count remains byte-identical;
- child DOWN with stale ActorRef, monitor generation or created-sequence
  incarnation, plus a duplicate DOWN after exact row clear;
- parent shutdown across a depth-32 nested tree and non-root escalation while
  descendants are live, proving descendants close before their supervisor;
- out-of-order child closure while the serial high-to-low stop cursor owns one
  deadline, including stale and early timer generations;
- supervisor deadline allocated as a public TIMER/scope-I/O row, second
  timerfd, backoff and child-stop armed concurrently, child-stop losing an
  equal timestamp, FIRED consumed without exact owner READY claim/rescan,
  cursor advance before disarmed minimum publication, and QUIESCE_ACK used as
  the child-stop fire acknowledgment;
- REST_FOR_ONE expansion over a child already restarted in the same batch;
- sixth restart in ten seconds and reset at exactly sixty stable seconds;
- timestamp-ring indices across overwrite, backward monotonic time and
  restart-sequence u64 exhaustion;
- child closure at 4,999ms and fail-stop at 5,000ms;
- jitter vectors for n=0, n=6 and n above 6 with exact endian preimage;
- metadata byte sum, zero tail mutation and SYSTEM_LANE double charge;
- generation-zero controls, wrong fixed relation kind, malformed allocator
  summaries and supervisor FREE/CLOSED reuse at generation wrap;
- process termination during each construction and rollback step.

## 19. Evidence gates

V1-067 generates relation-layout, pair-uniqueness, admission-race, credit-state,
system-ring, suppression, node-watch-list and internal-intent reports. V1-068
generates source grammar/lowering, supervisor-monitor order,
simultaneous-failure, restart-window, registry-publication and fail-stop
reports. TD-005-D implementation evidence additionally proves paired remote
monitor handshake, resolution horizons, authenticated node reasons, route
fanout and RemoteLeaseRoot ownership against this exact canonical digest.

Each report binds source commit/tree, dirty-state policy, target, toolchain,
this document file digest, canonical ABI digest, Actor runtime file and physical
ABI digests, Actor language API digest, TD-005-SF canonical digest, generated
spec digest and exact producer executable digest. Validators independently
recompute layouts, table arithmetic, canonical preimages, state-transition
coverage and negative-case IDs. A producer verdict is not acceptance evidence.

Any change to a layout, cap, enum, transition, memory order, compiler grammar or
lowering, Actor parent authority, evidence producer, report schema or validator
invalidates both reports and every descendant release claim.

## 20. Rejected alternatives

Rejected designs are endpoint-local repair, one global blocking mutex,
heap-only relations, owner-only monitor indexing, post-terminal credit
allocation, arbitrary sequence-ring deletion, user-constructible or generic
system events, erased-to-typed casts without an equal witness, duplicate
registry ownership, ticket-before-name publication, capturing restart closures,
unbounded maps, child supervision through the 32-cap link page, child-owned
parent monitors, global route-event scans, a second remote-monitor table,
force-kill reclamation and restart before old cleanup. Each violates at least
one hard constraint even when it reduces implementation work.

## 21. Residual risks

The fixed metadata commitment reduces memory available to ordinary Actor state;
the one-GiB parent and 512 MiB class reject safely rather than overcommit.
Adversarial concentration of 512 incoming monitors on one subject requires a
bounded multi-turn cleanup but cannot drop an event or block a worker. Pair-table
collision attacks remain bounded to 65,536 probes and require performance
evidence before release.

Cluster-wide names, distributed consensus, partition healing, remote supervisor
trees, persistence across process restart and hard-killing arbitrary native code
are nonclaims. TD-005-D defines authenticated remote node-watch and delivery
integration without weakening the local invariants here.

## 22. Change control

Changing a normative field requires a new versioned decision, fresh independent
cross-review, a new canonical digest and regeneration of every consumer and
evidence report. An implementation task cannot edit this authority. The only
decision authority string is the autonomous technical adjudication recorded at
the top; internal reviewer IDs are evidence, not human approvals or signatures.
