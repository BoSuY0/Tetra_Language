# Tetra Actor Structured Scope v1

Status: `DECIDED`

Decision ID: `TD-005-SS`

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

This contract freezes the complete v1 structured-concurrency architecture.
It is an implementation contract, not a claim that the compiler or runtime
already implements it.

Terminal successor: `TD-008C-ACTOR-TERMINAL-PROOF-V1`, autonomously
adjudicated in `P181-actor-terminal-successor.md` at SHA-256
`5f4781834d0973840c51516dc9322c038efb7390636f020de4a2b0bf8ce3d6d6`.
Independent terminal reviewers were `/root/p174_memory_kernel`,
`/root/p178_actor_concurrency_oracle` and `/root/p176_surface_toolchain`;
their agent IDs are internal technical evidence, not human signatures.

## 1. Provenance and observed state

The decision was adjudicated on branch `main` at repository baseline
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09`. The worktree was dirty. Existing
user-owned changes and six deleted `dumps/*` paths were treated as inputs and
were not restored or promoted as release evidence.

Repository navigation used Graphify first, then direct file inspection. The
historical architecture map and its `DRAFT` consensus were inputs, not
approvals. Same-commit code and contracts remain the source of truth.

Relevant source authorities and snapshot digests:

- `compiler/internal/actorsrt/actorsrt_core.go`:
  `09e155e55a1e3b1a0f1ac2f533538f7e1191138194faaf756addbb083338bf40`;
- `compiler/internal/buildruntime/memrt/linux_x64_v2_domain_move.go`:
  `d3fc1cf29f4f97027c16073696c13ceb49a47c7415255694aaf568aa514032ca`;
- Actor language source API:
  `0fd516062ea487887cfbf2e5482d90b27158c43478272b373cc4b391edb09bb9`;
- Actor language physical ABI:
  `a536a7feab89dfe02984051ad76ac15e546a69f6b219b919dc57c15bede5a211`;
- Task-result-header physical ABI:
  `cb0820dcc35ca7e9dac240c189bdcf65296c137bcf2091bd97593e49636a021b`;
- Actor runtime base physical ABI:
  `cee83f38e9fd6df2f832147a9650e276d3b0cc3908ed73a1e4ef8e3fb0d13e6f`;
- Kernel layout:
  `9652b99c1c466914594bcf4572031b456b19d1c9a882f81136e72b6bfe5b739e`;
- Memory full-provider contract:
  `c1841aee2c1ab03cfb9e1af55e57f3bef112595e056a305bac62dcad8edfd698`;
- Memory domain binding:
  `b0a530765d19bc75f220b658c5952c81be54554d9bbda58f7e93595af0bc52f9`.

The baseline implementation provides unscoped scalar Tasks and a partial
single-process Actor runtime. It does not provide lexical Task lifetimes,
nested scopes, typed Task errors, bounded result ownership transfer, a safe
M:N join waiter, Kernel-owned scope I/O bindings or a singleton deadline
service. Historical task-group reports cannot prove this successor contract.

Independent architecture evidence:

- `/root/structured_scope_architect` and `/root/structured_scope_independent`;
- `/root/actor_scope_kernel_memory_review`;
- `/root/actor_ideal_adjudication` and `/root/actor_join_api_adjudication`;
- `/root/actor_layout_integration_review`;
- `/root/actor_state_machine_critic`;
- `/root/actor_contract_consistency_review`.

Agent reviews are technical evidence, not human signatures.

## 2. Problem and hard constraints

Full v1 needs structured Tasks that may return an allocation-owning typed
error, migrate across CPU workers, use bounded external I/O and finish
deterministically under cancellation, deadline, backpressure and shutdown.
The architecture must not introduce a second scheduler, waiter, TLS identity,
thread pool, result owner or cleanup authority.

Hard constraints, in adjudication order:

1. memory safety and exactly one affine owner on every path;
2. fail-closed corruption handling and authenticated generations;
3. complete v1 semantics, including heterogeneous typed Task results;
4. one owner for lifecycle, lists, threads, TLS and each wait authority;
5. bounded resources and deterministic failure;
6. explicit ABI and stale-object rejection;
7. machine-checkable state, byte and schedule evidence;
8. exact monotonic deadlines without descriptor explosion;
9. maintainable ownership boundaries; and
10. implementation cost only after the preceding constraints.

There is no detached Task, hidden current scope, scope TLS, recursive
unbounded cancellation, implicit result loss or user-selected limit.

Affected modules and contracts are Actor/Task lowering, the Actor runtime base,
the 4,097-owner scope registry, Kernel scope-operation bindings and deadline
service, Memory Task-result transfer, TOBJ kind 26, linker notes, shutdown and
release evidence.

## 3. Alternatives and weighted adjudication

Weights are correctness 25, security 13, semantics 13, ownership 12,
boundedness 10, ABI 8, proof 7, performance 5, maintainability 4 and cost 3.
Scores are one through five; totals are weighted percentages.

| Design | C | S | V1 | O | B | ABI | Proof | Perf | M | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Owner-local rows, dual axes, Kernel binds | 5 | 5 | 5 | 5 | 5 | 4 | 5 | 5 | 5 | 4 | **98.0** |
| Global 8,192-row pool with per-scope I/O sidecars | 4 | 4 | 5 | 3 | 3 | 3 | 3 | 3 | 2 | 2 | 72.8 |
| Heap scopes plus detached futures | 2 | 2 | 4 | 2 | 1 | 2 | 1 | 3 | 3 | 4 | 48.0 |
| One scope per nesting depth | 4 | 4 | 2 | 4 | 5 | 4 | 4 | 5 | 3 | 5 | 76.8 |

The first design is selected. It is not selected for being smallest. It is the
only candidate that preserves sibling scopes, typed affine results, one wait
authority and exact shutdown while keeping every mapping and scan bounded.

Rejected alternatives and simplifications:

- the global pool adds cross-owner allocation and proof without more useful
  per-owner capacity;
- heap scopes and detached futures make cancellation and shutdown unbounded;
- one row per depth forbids live siblings and encodes topology as identity;
- a combined terminal state makes event observation contend with result claim;
- a per-owner or per-scope timerfd consumes reactor capacity;
- fatal destination backpressure converts ordinary bounded pressure into DoS;
- a second waiter or `WAIT_SCOPE` creates another lost-wakeup state machine.

## 4. Selected topology and complete byte accounting

Selected design and invariants: one owner-major registry gives every one of
4,097 execution owners exactly 32 nonborrowable rows; one retained-receipt
protocol protects every admitted producer; independent event/result axes and
the exact-owner finalizer preserve affine results; descriptor-indexed Kernel
bindings and the singleton deadline service remain separate authorities.

Owner ordinals 0..4095 correspond to the shared Actor/Task slots. Ordinal 4096
is the coordinator. Each owner has 32 arbitrary nested scope rows, producing
131,104 rows. The 4,096 Task slots each have one membership row. Every owner
has one 4,096-bit completion index.

The Actor-owned structured mapping is one page-aligned reservation:

| Region | Count x stride | Offset | Bytes |
| --- | ---: | ---: | ---: |
| Registry | fixed | 0 | 4,096 |
| `ActorScopeOwnerV1` | 4,097 x 256 | 4,096 | 1,048,832 |
| `TaskScopeRowV1` | 131,104 x 320 | 1,052,928 | 41,953,280 |
| `TaskScopeMembershipV1` | 4,096 x 192 | 43,006,208 | 786,432 |
| `TaskCompletionIndexV1` | 4,097 x 576 | 43,792,640 | 2,359,872 |
| Required-zero tail | fixed | 46,152,512 | 1,216 |
| **Total** | | | **46,153,728** |

The pre-structured fixed state is 68,157,440 bytes: 67,108,864 relation bytes
plus the 1,048,576-byte `ActorTaskOwnedRegionV1[4096]` component of the
composite arena. The complete fixed Actor-owned charge
is 114,311,168 bytes. Exactly 422,559,744 bytes remain in the fixed
536,870,912-byte state/Task class for bounded dynamic state, payload and
results.

Kernel owns and separately charges:

| Kernel mapping | Bytes |
| --- | ---: |
| `KernelScopeOperationBindingV1[33024]` | 2,113,536 |
| `KernelDeadlineServiceV1` | 548,864 |
| **Execution-root addition** | **2,662,400** |

Neither mapping may be hidden in Actor dynamic memory. The structured mapping
contains no physical waiter, timerfd or per-scope descriptor array.

## 5. Shared `ScopeRefV1` identity

Actor and Kernel use one byte-identical 16-byte reference. The all-zero value
is null only where a field permits null. Nonzero validation occurs before any
subtraction or address arithmetic.

```text
schema=tetra.actor.scope-ref.physical-abi.v1
target=linux-x64
endian=little
ScopeRefV1|size=16|align=8
ScopeRefV1|0|owner_major_row_ordinal_plus_one|u32|range=1..131104
ScopeRefV1|4|reserved_zero|u32=0
ScopeRefV1|8|scope_generation|u64|nonzero_nonwrapping
ScopeRefV1|null=all_zero_16
ScopeRefV1|owner_major_row_ordinal=owner_ordinal_mul32_plus_local_index|range=0..131103
ScopeRefV1|owner_ordinal=(owner_major_row_ordinal_plus_one_minus1_shift5)|range=0..4096
ScopeRefV1|local_index=(owner_major_row_ordinal_plus_one_minus1_and31)|range=0..31
ScopeRefV1|flattened_ordinal_is_addressing_only|ownership_fixed_by_upper_owner_major_bits
ScopeRefV1|no_shared_pool_free_list_cross_owner_allocation_or_reassignment
ScopeRefV1|TaskScopeRefV1_and_KernelScopeRefV1_are_exact_ABI_aliases
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=f45998e394200b762c70039aad4b30387c2bf836c5d82bbe35b31f6d0a315992
payload_sha256=2911bd27be13c5ab40a0d7240aec8221af5bdec5fd90e9b1a9da555d85bcee44
-->

The canonical ScopeRef physical-ABI SHA-256 is
2911bd27be13c5ab40a0d7240aec8221af5bdec5fd90e9b1a9da555d85bcee44.

Validation order is exact:

1. accept only the complete all-zero null where permitted;
2. require reserved zero, row range and nonzero generation;
3. authenticate mapping header, ABI and ScopeRef digest;
4. derive owner ordinal and local row by shift and mask;
5. authenticate the derived owner row and owner generation;
6. derive the 320-byte row address with checked arithmetic;
7. require legal row state, exact generation and byte-identical `self_ref`;
8. require the lexical owner or an already retained admission receipt and
   repeat steps 3..7 before mutation.

A lookup never manufactures a lifetime pin. Every cross-owner or asynchronous
path carries the exact receipt reserved before its record became reachable.
The receipt remains counted through terminal publication and owner-only
unlink, so close cannot prove zero and recycle a row while a late publisher is
still authorized.

The generic Actor wait target also stores the process-unique owner-major row
ordinal. It additionally requires the derived owner to equal the enclosing
Actor/Task owner. The flattened form is addressing only; it has the same
footprint and loads as a local locator, avoids a second identity dialect and
gives wrong-owner substitution a deterministic reject. Ownership is fixed by
the upper owner-major bits; no shared/global pool, free list, cross-owner
allocation or reassignment exists.

## 6. Frozen layouts and ownership

### 6.1 `ActorScopeRegistryV1`

The 4,096-byte registry begins with:

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | `runtime_root_generation:u64` |
| 16 | `owner_rows_base:u64` |
| 24 | `scope_rows_base:u64` |
| 32 | `membership_rows_base:u64` |
| 40 | `completion_index_base:u64` |
| 48 | `mapping_bytes:u64 = 46153728` |
| 56 | `runtime_domain_handle:u64` |
| 64 | `allocator_authority:u64` |
| 72 | `kernel_binding_base:u64` |
| 80 | `kernel_binding_bytes:u64 = 2113536` |
| 88 | `deadline_service_base:u64` |
| 96 | `deadline_service_bytes:u64 = 548864` |
| 104..139 | counts, strides and alignment |
| 144 | `source_api_digest[32]` |
| 176 | `physical_layout_digest[32]` |
| 208 | `actor_runtime_base_digest[32]` |
| 240 | `kernel_layout_digest[32]` |
| 272 | `memory_provider_digest[32]` |
| 304 | `transfer_plan_schema_digest[32]` |
| 336 | `reserved_zero[3760]` |

Control state is bits 0..7, bits 8..15 are zero and generation is bits
16..63. States are UNINITIALIZED, INITIALIZING, ACTIVE, QUIESCING, CLOSED and
RETIRED with numeric values 0..5. Only the coordinator changes registry state.

### 6.2 `ActorScopeOwnerV1`

Each 256-byte, 64-aligned owner row contains:

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | `owner_identity:u64`, owner ordinal plus one |
| 16 | `owner_generation:u64` |
| 24 | `live_scope_bitmap:atomic_u64` |
| 32 | `retired_scope_bitmap:atomic_u64` |
| 40, 44 | root head/tail local row plus one |
| 48 | `live_scope_count:u32` |
| 52 | `linked_task_count:u32` |
| 56 | `pending_task_event_count:atomic_u32` |
| 60 | `wake_reason_bits:atomic_u32` |
| 64, 68 | completion scan word and bit |
| 72, 76 | cleanup scope cursor and productive turns |
| 80..111 | coordinator-only `ActorWaitTargetV1` |
| 112 | `issue_sequence:u64` |
| 120 | `owner_kind:u32` |
| 124, 128 | coordinator reactor and blocking counts |
| 136 | `desired_deadline_ns:atomic_u64` |
| 144 | `deadline_request_generation:atomic_u64` |
| 152 | `deadline_fired_generation:atomic_u64` |
| 160 | `deadline_fire_epoch:atomic_u64` |
| 168 | `coordinator_wait_word:atomic_u64` |
| 176 | `coordinator_worker_handle:u64` |
| 184 | `coordinator_observed_park_epoch:u64` |
| 192 | `owner_contract_digest[32]` |
| 224, 228 | cleanup phase and deadline scan cursor |
| 232 | `reserved_zero[24]` |

Actor/Task owners require bytes 80..111 zero because their generic target is
embedded in ActorSlot. Only the coordinator uses these bytes. Its target has
the same contiguous 32-byte `ActorWaitTargetV1` layout as ActorSlot: target
plus one and kind at 80/84, complete target generation at 88, complete
waiter-or-join generation at 96 and observed completion/scope epoch at 104.
This deliberate shape identity permits one generated validator without
coupling a full 64-bit Task join generation to the coordinator wait word's
60-bit generation namespace. Bitmap high 32 bits are zero. Live and retired
bits are disjoint. Generation exhaustion retires the local row permanently.

`owner_identity` is the closed nonpointer value `owner_ordinal + 1` in
`1..4097` and equals the physical row index plus one. Ordinals 0..4095 bind the
complete corresponding ActorSlot generation; ordinal 4096 binds the complete
coordinator generation. ActorSlot address derivation is permitted only after
registry, ordinal, kind and generation authentication. No stored pointer is an
owner identity.

Owner control has state in bits 0..7, required-zero bits 8..15 and a nonzero
48-bit binding epoch in bits 16..63. States are EMPTY=0, BINDING=1, ACTIVE=2,
QUIESCING=3, CLOSED=4 and RETIRED=5. The epoch is an independent checked ABA
counter: `EMPTY(e)` binds only as `BINDING(e+1)`. Zero, repetition or increment
past `2^48-1` publishes RETIRED and permanently retires this owner row before
identity or completion-index mutation. Every owner CAS validates the complete
`owner_generation` before the CAS and acquire-revalidates it after success;
the full generation is never inferred from the 48-bit epoch. Bind writes the
complete identity and a zero matching completion index, release-publishes
the immutable owner contract digest defined below, then ACTIVE, and only then
lets ActorSlot publish `scope_owner_root`. Failure
reverses the index and owner before slot publication. Unbind requires zero
root list, receipts, Kernel bindings, deadline ACK, waiter target, pending
count and completion bits; it publishes QUIESCING then CLOSED, clears the
authenticated slot pointer, clears cleanup phase/cursor and the digest for an
Actor/Task owner, scrubs index and payload, and publishes EMPTY at the same
epoch or RETIRED. The process-lifetime coordinator exception below retains its
identity, generation, digest and IDLE wait generation through CLOSED. Slot
reuse before unbind completes is forbidden.

The coordinator row at ordinal 4096 is a process-lifetime exception to row
reuse. Its one BINDING initializes `coordinator_wait_word` to `IDLE(1)` with a
zero target and publishes one nonzero full owner generation. The first arm is
therefore exactly `IDLE(1) -> ARMING(2)`. It never returns to EMPTY and cannot
rebind: orderly shutdown proves zero scopes, bindings, deadline events, hints
and target, zeroes mutable counters, hints, cleanup phase and cursors, then
publishes QUIESCING and CLOSED. It retains immutable identity, generation,
contract digest and `IDLE(g)` wait word until the complete structured mapping
is unmapped. A stale producer must validate
both the full owner control and generation before reading the wait word. Wait
generation exhaustion publishes RETIRED and fail-stops before another arm.

`owner_contract_digest` is a bind-time immutable checkpoint, never a hash of
mutable row bytes. After authenticating the process-lifetime registry ACTIVE
generation, BINDING computes exactly:

```text
SHA-256(
  UTF8("tetra.actor.scope-owner-contract.v1\0") ||
  LE64(registry_generation_48_zero_extended) ||
  LE64(owner_identity) || LE64(owner_generation) ||
  LE64(owner_binding_epoch_48_zero_extended) ||
  LE32(owner_kind) || LE32(0) ||
  source_api_digest[32] || physical_layout_digest[32] ||
  registry.actor_runtime_base_digest[32] || kernel_layout_digest[32] ||
  memory_provider_digest[32] || transfer_plan_schema_digest[32]
)
```

It publishes the digest before ACTIVE, byte-compares it on every authenticated
CPU scope access, keeps it unchanged through QUIESCING and CLOSED, and clears
it only during final unbind. A foreign auxiliary thread never reads or writes
the row. The instance digest does not feed the static physical-layout preimage,
so the dependency graph is acyclic. A mismatch fail-stops before any list,
cursor, target or pointer access.

`coordinator_wait_word` is a publication protocol, not a scheduler. It stores
IDLE=0, ARMING=1, PARKED=2 or NOTIFIED=3 in bits 0..1, zero in bits 2..3 and a
nonzero nonwrapping generation in bits 4..63. Coordinator target kinds are
NONE=0, TASK_JOIN=2 and TASK_SCOPE=3; MAILBOX=1 and every other value are
corruption. Stable NONE requires bytes 80..111 zero. The sole owner may enter
one bounded, no-safepoint `PREARM_FILL` transient while the exact word is
IDLE(g): it clears any old target, fills the complete next target, worker and
park snapshot, and must immediately release-CAS IDLE(g) to ARMING(g+1).
Producers ignore payload while the word is IDLE. A safe point, owner death,
unbind or abandonment in `PREARM_FILL` is fatal corruption before external
publication. TASK_JOIN names the target Task
slot plus one, complete Task generation, the full 64-bit generation of that
Task's embedded `TaskJoinWaiterV1`, and the completion epoch observed before
arming. TASK_SCOPE names the process-unique owner-major physical scope-row
ordinal plus one, complete scope generation, the zero-extended next coordinator
wait-word generation and the scope completion epoch observed before arming. It
never names or allocates from a shared global scope pool.

Each arm checked-increments the 60-bit generation. Exhaustion fail-stops and
retires the coordinator owner before a new wait can be exposed. After
`PREARM_FILL`, the coordinator release-publishes ARMING, then rechecks the named
Task completion or scope completion predicate and the complete target. A
satisfied predicate changes the same generation to NOTIFIED without parking;
otherwise it may publish PARKED and yield the sole Kernel WAIT action. A Task
finalizer authenticates TASK_JOIN through retained membership and the target
Task's join generation; a scope producer authenticates TASK_SCOPE through the
complete ScopeRef and coordinator wait generation. Neither substitutes the
other branch or reads a caller Actor's embedded target. A producer
acquire-reads the word, validates the immutable target, rechecks the same word,
publishes its reason and NOTIFIED, then increments the sole Kernel
`park_epoch`. The resumed coordinator changes the matching generation to
IDLE before clearing bytes 80..111; the interval until clear is the only other
bounded owner-only IDLE transient. A target mismatch, predicate
substitution, generation truncation or clear-before-IDLE is fail-stop
corruption.
`wake_reason_bits.TASK_DOMAIN_CLOSE=0x00000100` is the coordinator's coalesced
runnable hint for Task-domain close work. While set, the coordinator cannot
enter ARMING or PARKED; a producer that sets it executes the same recheck and
NOTIFIED/park-epoch wake protocol. Only a complete generation-checked scan
that finds no close obligation may clear it. The bit is never a close lease,
membership state or allocation owner.

### 6.3 `TaskScopeRowV1`

Each 320-byte, 64-aligned row contains:

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | `scope_generation:u64` |
| 16 | `admission:atomic_u64` |
| 24 | `depth:u32` |
| 28 | `immutable_flags:u32` |
| 32 | `self_ref:ScopeRefV1` |
| 48 | `parent_ref:ScopeRefV1` |
| 64 | `tree_root_ref:ScopeRefV1` |
| 80, 96 | previous and next sibling refs |
| 112, 128 | child head and tail refs |
| 144, 148 | Task head and tail slot plus one |
| 152 | `member_task_count:u32` |
| 156 | `live_task_count:u32`, owner-only |
| 160 | `direct_scope_count:u32` |
| 164 | `tree_credit_word:atomic_u32` |
| 168 | `result_reservation_count:u32` |
| 172 | `inflight_scope_io_count:u32` |
| 176 | `completion_epoch:atomic_u64` |
| 184 | `issue_sequence:u64` |
| 192, 200 | deadline nanoseconds and generation |
| 208, 212 | cancellation Task and scope cursors |
| 216, 224, 232 | Kernel-binding head, tail and cursor handles |
| 240 | `child_payload_reserved:u64` |
| 248 | `child_result_reserved:u64` |
| 256 | `io_pinned_bytes:u64` |
| 264 | `terminal_epoch:u64` |
| 272, 276 | cleanup phase and productive turns |
| 280 | `trace_id[16]` |
| 296 | `task_domain_cleanup_cursor:u32` |
| 300 | `reserved_zero[20]` |

Control uses state bits 0..3, cause bits 4..7 and epoch bits 8..63. States are
FREE=0, OPENING=1, OPEN=2, CANCELING=3, DRAINING=4, CLOSED=5,
RECYCLING=6 and RETIRED=7. Admission uses publisher count bits 0..15 and a
CLOSED bit at 63; all other bits are zero.

The 56-bit control epoch is nonzero and equals the low 56 bits of
`scope_generation`; the generation high byte is zero in v1. Allocation
increments both before OPENING. `completion_epoch` starts at zero and is a
distinct predicate epoch. It checked-increments for direct Task terminal,
direct child terminal, scoped-I/O completion, first cancel, deadline fire and
scope terminal publication; the maximum is 4,130 changes per generation.

The tree-credit word has count in bits 0..30 and CLOSED at bit 31. A Task-owned
source root may update the authenticated foreign tree-root credit while holding
its retained parent/root receipts, but it never mutates a foreign parent list.
Lists, `live_task_count` and ordinary counters have exactly one writer: the
authenticated scope owner. Cross-owner scope borrow and arbitrary cross-owner
child open are compiler errors.

Admission is an exact retained-receipt census. An owner-local source root holds
no receipt and never increments itself. A Task, same-owner child or Task-owned
source root holds the immediate-parent receipt and a distinct tree-root receipt;
identical refs coalesce to one receipt. Scoped I/O holds exactly one immediate
receipt and never a root receipt. A row therefore has at most 4,095 direct or
tree records plus 32 own I/O receipts: 4,127; the 4,128th rejects before
publication. Multiple refs are acquired by ascending owner-major physical row
ordinal, with reverse
rollback and no wait.

Close changes control OPEN/CANCELING to DRAINING, atomically closes admission,
forces racing provisional admissions to recheck and roll back, actively drains
published records, and publishes CLOSED only after the receipt census and all
structural counters agree at zero. Task/child unlink reverses credits, then the
distinct root receipt and parent receipt, or the single coalesced receipt. I/O
releases its immediate receipt once. No ad-hoc or foreign-finalizer release is
legal.

### 6.4 `TaskScopeMembershipV1`

Each shared Actor/Task slot has one 192-byte, 64-aligned membership row. A Task
incarnation may own its payload; an Actor incarnation requires bytes 8..191
zero and control in EMPTY or RETIRED, so the independent epoch can persist:

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | `task_generation:u64` |
| 16 | `parent_scope_ref:ScopeRefV1` |
| 32, 36 | previous and next Task slot plus one |
| 40 | `structured_depth:u32` |
| 44 | `reserved_zero:u32` |
| 48 | `spawn_sequence:u64` |
| 56 | `completion_event_epoch:u64` |
| 64 | `task_payload_reserved:u64` |
| 72 | `task_result_reserved:u64` |
| 80 | `task_entry_digest[32]` |
| 112 | `result_descriptor_digest[32]` |
| 144 | `transfer_plan_digest[32]` |
| 176 | `tree_root_ref:ScopeRefV1` |

Control has state bits 0..3, flags 4..7, cause 8..11 and epoch 12..63.
States are EMPTY=0, LINKING=1, LIVE=2, TERMINAL_PUBLISHING=3,
EVENT_READY=4, EVENT_CONSUMING=5, EVENT_OBSERVED=6, UNLINKING=7 and
RETIRED=8. Values 9..15 are corruption.

The 52-bit epoch is an independent checked ABA counter. Task membership
allocation full-word-CASes `EMPTY(e)` to `LINKING(e+1)` only when the result is
nonzero and has never appeared for that row. If `e=2^52-1`, it publishes
RETIRED and permanently retires the shared ActorSlot before parent receipts,
credits or payload ownership are mutated. Every membership transition first
validates the exact stored `task_generation` against the authenticated
ActorSlot and acquire-revalidates that complete u64 after its successful CAS.
No consumer reconstructs or authenticates a Task generation from the epoch.
Thus a stale full-word publisher cannot revive at a `2^52` boundary.

Flags are HANDLE_LIVE=1, AUTO_DROP=2, CAUSE_PUBLISHING=4 and
RESULT_RESERVATION_LIVE=8. Exactly one of HANDLE_LIVE/AUTO_DROP holds from
LIVE through result claim; EVENT_OBSERVED may retain that one mode while result
ownership remains unclaimed. CONSUMED may have neither mode while event
observation or physical domain close remains pending. A normal scope finish
converts every still-live
subordinate handle to AUTO_DROP as part of consuming the lexical lifetime; it
does not install HANDLE_DROPPED. An explicit earlier Task destructor installs
that cancellation cause exactly once.

### 6.5 `TaskCompletionIndexV1`

Each 576-byte, 64-aligned owner index has owner generation at 0, atomic ready
epoch at 8, 64 atomic u64 words at 16 and 48 zero bytes at 528. All 4,096 bits
are valid. Each Task bit is the one monotone `TASK_WORK_PENDING` locator from
first terminal work through structural event observation. While authenticated
membership is LIVE, the bit is a count-free terminal-work latch; with lifecycle
TASK_FINALIZE_RELEASING it retains publisher-tail work; with lifecycle
TASK_FINALIZE_READY it names owner-claimable finalization work; with membership
EVENT_READY or EVENT_CONSUMING it is the same structural event bit. It remains
one across those meanings and is not reused until membership is EMPTY.

`pending_task_event_count` equals only the number of set bits whose
authenticated memberships are EVENT_READY or EVENT_CONSUMING. Set bits in
LIVE, TASK_FINALIZE_RELEASING, TASK_FINALIZE_READY or TASK_FINALIZING are
intentionally excluded. A
bitmap popcount alone is therefore never a count invariant. Owner fields
`completion_scan_word` and `completion_scan_bit` are the persistent next
lexicographic locator in 0..63 x 0..63. One activation examines at most 64 set
bits, persists the successor after each examination and wraps modulo 4,096.

After CAUSE_PUBLISHING clears with a nonzero cause, the exact owner converts
the latch into progress through the existing generation-authenticated
CANCEL|TERMINAL wake bridge. It reads the sole waiter, authenticates the exact
kind-specific target and rechecks the waiter. RUNNING converts matching ARMING
or PARKED to NOTIFIED, accepts matching NOTIFIED and leaves IDLE unchanged,
then keeps worker/generation and adds CANCEL|TERMINAL_OWED|PENDING without a
ticket. SCHEDULED+QUEUED adds CANCEL|TERMINAL_OWED to the existing ticket.

WAITING first reserves the sole DORMANT ticket and one queue credit,
reauthenticates exact PARKED(kind,g)/target and wins PARKED-to-NOTIFIED, or
accepts matching NOTIFIED, then CASes to
SCHEDULED+QUEUED+CANCEL+TERMINAL_OWED at the same generation and publishes
exactly that TURN. A still-WAITING CAS change retries under the same reservation;
a successor state rolls back unclaimed reservation and reauthenticates. If
another compatible waker already owns the ticket, this owner only installs
terminal flags on WAITING; the unique publisher's mandatory reload preserves
them. Stable WAITING with ARMING, an unmatched waiter/target or two tickets is
corruption, and no waiter remains ARMING/PARKED behind a terminal TURN.
RELEASING is left unchanged and cannot be helped. READY is claimed by the
owner only with nonzero cause, clear cause lease, set bit and DORMANT ticket;
TASK_FINALIZING remains owned. Cause zero or a set publication lease leaves
RUNNING/SCHEDULED/WAITING unchanged. Any other
state fails closed. The CLAIMED consumer reload closes every publication race;
there is no second cancel ticket, foreign list mutation or Task self-poll.

`ready_epoch` is an owner-wide unique Task event sequence, not a wait predicate.
Only the exact scope-owner finalizer assigns it. After the admission-margin
proof, that finalizer executes
`old=fetch_add(1, acq_rel)`, rejects `old=UINT64_MAX`, computes checked
`event_sequence=old+1` and stores that nonzero new value in
`membership.completion_event_epoch`. The initial epoch is zero, so the first
event stores one, never zero. Task admission requires the current epoch at most
`UINT64_MAX - 4095`; after that horizon is reserved, no admitted batch can
wrap. The per-scope
`completion_epoch`, ActorSlot completion-word incarnation epoch and this event
sequence are distinct namespaces and may never substitute for one another.

### 6.6 `KernelScopeOperationBindingV1`

Kernel owns 33,024 fixed 64-byte rows. Rows 0..32767 correspond to reactor
descriptors; rows 32768..33023 correspond to blocking descriptors.

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | `descriptor_handle:u64` |
| 16 | `operation_cookie:u64` |
| 24 | `owner_generation:u64` |
| 32 | `scope_ref:ScopeRefV1` |
| 48 | `prev_handle:u64` |
| 56 | `next_handle:u64` |

Control state is bits 0..7, bits 8..15 are zero and its nonzero 48-bit
generation is bits 16..63. A handle is
`generation:u48 << 16 | row_plus_one:u16`. States are FREE=0, BINDING=1,
BOUND=2, COMPLETION_READY=3, CONSUMING=4, UNBINDING=5 and RETIRED=6.

Auxiliary threads authenticate and mutate only Kernel bytes. The authenticated
CPU submitter reserves and revalidates one immediate-scope receipt before
BINDING; the CPU completion owner consumes that retained receipt before Actor
scope access and releases it only after owner unlink. A higher binding
generation proves prior release but never authorizes successor access.

## 7. Source semantics and lexical ownership

`actor_language_api_v1.md` is the sole source API authority. Its essential
shapes are `TaskScope<'scope>`, `Task<'scope,E>` and `TaskEntry<P,E>`.
TaskScope is intentionally not parameterized by E, so one scope can contain
heterogeneous Tasks.

Root and child opens create a fresh hidden lifetime. The compiler rejects
escape through return, storage, closure, message, FFI, erasure, generic
projection or owner substitution. Spawn consumes a payload and returns either
one subordinate Task or the exact payload owner.

`task_scope_finish(consume scope)` consumes the entire hidden lifetime region.
It statically invalidates all subordinate Task values. Runtime changes their
membership ownership from HANDLE_LIVE to AUTO_DROP, waits, preserves true
success/error/cancel outcomes and drops unobserved results. Normal finish does
not cancel work because the lexical region ends. Explicit cancellation,
deadline, abnormal unwind, parent cancellation/exit, runtime shutdown or an
earlier explicit Task destructor may install the first cancellation cause.

Use after finish, double finish, subordinate Task use after lifetime consume
and implicit destructor insertion before finish are compiler errors.

## 8. Scope allocation, nesting and admission

Only the authenticated owner allocates one of its 32 rows:

1. start at `issue_sequence mod 32` and scan exactly 32 bits;
2. skip live and retired bits;
3. reserve the chosen live bit and validate FREE with next generation;
4. enter OPENING and reserve exact receipts, depth, owner and tree credits;
5. initialize every byte, self/parent/root identity and deadline;
6. link the row into the owner root or exact parent child list;
7. publish OPEN only after every reservation and digest is complete.

Failure before OPEN reverses links and credits, scrubs the row and releases the
bit. Generation exhaustion publishes RETIRED and leaves the retired bit set.
There is no fallback to another owner's rows.

Actor/coordinator source-root depth is one. A same-owner child is parent depth
plus one; Task membership is parent-scope depth plus one; a Task-owned source
root is membership depth plus one. A computed depth above 32 rejects before
any receipt, credit, row, Task slot or list mutation. Owner-local roots link to
the owner root list, same-owner children to the parent child list, and a
Task-owned source root to the Task owner's root list while retaining foreign
parent/tree receipts. It never writes the foreign parent's list.

Limits are: 32 live scopes per owner, nesting depth 32, 4,095 combined direct
Tasks and child scopes, 4,095 tree descendants and 32 combined external I/O
operations per scope. Exceeding a limit returns its frozen typed failure before
publication and without partial ownership transfer.

## 9. Task spawn and terminal publication

Spawn reserves Task slot, Task domain, stack, payload, maximum result credit,
membership row, scope/tree credits and Kernel activation before publishing the
Task. The program registry binds entry, payload descriptor, result descriptor,
transfer plan, source API and CallABI digests. No closure or function pointer
is stored in runtime metadata.

The Task stack writes its immutable candidate into the precharged Task-owned
result allocation and switches to the scheduler with completion still EMPTY.
WorkerLocal carries only a redundant validation pointer/range. The stack never
claims BUILDING or constructs the public result. On the scheduler stack, only
the same target worker validates Task slot/full generation, owned-region state,
result allocation/range, candidate kind, completion epoch and handoff epoch. It
authenticates membership, parent owner and both full generations and release-
ORs its one publisher-role parent `TASK_WORK_PENDING` bit after first-cause
arbitration. It strong-CASes RUNNING(old worker,g) to
TASK_FINALIZE_RELEASING(old worker,g). At most three legal flag-only losses are
reauthenticated before retry; no authority is cleared on loss. Success is the
final payload, candidate, membership and owned-region access. It clears every
WorkerLocal handoff byte and `current_actor`, one-CASes the cached lifecycle
atomic from RELEASING to READY(worker zero,g), then unconditionally publishes
only the cached exact-owner wake.

Natural RELEASING preserves activation generation `g`, authenticated CANCEL,
sets TERMINAL_OWED and clears QUEUED, PENDING and CLEANUP_STARTED. Its source
requires `g <= 2^48-2`. Pre-entry changes SCHEDULED+QUEUED(g) to
RELEASING(consumer,g+1), with `g <= 2^48-3`, then releases cell/credit,
publishes ticket DORMANT(tg+1), updates `ready_ticket` and clears WorkerLocal
before its one nonretrying READY CAS. Every reserved bit is rejected. The
owner claim is the sole
READY(h) to TASK_FINALIZING(owner_worker,h+1) full-word CAS; READY is never at
the maximum generation.

Cancellation, deadline and Kernel-shutdown producers authenticate LIVE
membership, parent owner and both full generations. The sole cause winner
full-word acq_rel-CASes
`LIVE(cause=0,CAUSE_PUBLISHING=0,e)` to
`LIVE(cause=selected,CAUSE_PUBLISHING=1,e)`, preserving HANDLE_LIVE/AUTO_DROP,
RESULT_RESERVATION_LIVE, epoch and every reserved bit. While that flag is one,
the exact finalizer may not leave LIVE. The cause winner performs its one
release-OR before lease clear. Returned-old one requires a cross-role witness
of the same Task/owner/membership/activation generation in RELEASING or READY;
RUNNING, SCHEDULED or WAITING is not yet sufficient and retains the lease. The
Task publisher separately performs its one role OR before RELEASING;
returned-old one requires the same-incarnation nonzero foreign cause witness.
The cause winner then release-CASes only CAUSE_PUBLISHING to zero and publishes
the compatible wake unconditionally. A duplicate or losing producer never
writes the bit. At most those two distinct roles OR, there is one lifetime
zero-to-one, and no publisher touches the bit after READY. A producer stall at any point
holds LIVE through the lease; worker death is process-fatal with state pinned.
The early latch increments no count and assigns no event sequence. These
producers cannot publish RELEASING or READY, claim stack abandonment or write
completion,
result, scope counters, predicate epoch or Task lifecycle. An early owner wake
before READY is non-mutating. After all capacity, receipt, counter,
epoch-headroom and candidate validation, the exact authenticated scope owner on
its owner worker is the sole scheduler-stack finalizer and performs:

1. authenticate parent owner ordinal, complete owner generation, owner-row
   epoch, owner kind, ACTIVE lifecycle, WorkerBinding, physical worker,
   spawn-retained receipts and all precharged capacity;
2. full-word acq_rel-CAS membership LIVE with CAUSE_PUBLISHING clear to
   TERMINAL_PUBLISHING; if the flag is set, claim nothing, leave READY/bit and
   return for the publisher's mandatory post-clear wake;
3. in the same no-safe-point/nonfailing section, full-word acq_rel-CAS lifecycle
   TASK_FINALIZE_READY(worker zero,h) to TASK_FINALIZING(owner worker,h+1), with
   failure fatal and no membership rollback;
4. acquire-revalidate every authority and receipt, then freeze the resulting
   cause, mode, result reservation and candidate choice;
5. CAS the derived owned-region union TASK_OWNED to TASK_FINALIZING, then CAS
   completion EMPTY to BUILDING exactly once while preserving its wait bits and
   incarnation epoch;
6. construct the typed result selected by the frozen cause, generated-drop the
   unselected candidate, exact-drop the payload envelope and publish the owned
   region as TASK_RESULT_OWNED;
7. checked-increment the owner event sequence and scope predicate epoch and
   store `completion_event_epoch`;
8. checked-increment pending count immediately before release-publishing
   EVENT_READY, while the existing Task bit remains one;
9. release-publish RESULT_READY through join-wait arbitration;
10. release-publish Task lifecycle CLOSED as the final lifecycle mutation; and
11. publish one coalesced compatible wake.

Step 2 is the sole cancel-versus-terminal-outcome linearization. Cancellation
may change first cause only through the LIVE CAUSE_PUBLISHING lease. The transient
TERMINAL_PUBLISHING+EMPTY is legal; LIVE+BUILDING is corruption. After step 2
there is no user code, allocation, safe point, blocking syscall, recoverable
failure or rollback to LIVE. A completion CAS failure after that point is fatal
with evidence retained. Owner death between membership and lifecycle CAS is
process-fatal with both words pinned, never migrated or recovered. A foreign
producer never performs any step in this
sequence, releases a receipt, reads `TaskJoinWaiterV1`, or mutates
`live_task_count`; a fixture that grants it READY, membership, result or
lifecycle write authority is rejected. Unexpected target-worker death before
READY is fatal with state retained; no foreign recovery finalizer exists. Only
BUILDING|PARKED may become
RESULT_READY|SNAPSHOTTING; BUILDING|ARMING becomes RESULT_READY|ARMING, while
IDLE, NOTIFIED, TIMED_OUT, CANCELED and CLEARING preserve their wait state.
EMPTY|PARKED is legal
only for timeout/cancel arbitration, never for finalizer publication.

A claimed terminal TURN that proves the Task stack was never entered first
constructs/validates the generated candidate in the Task-owned allocation,
authenticates/caches the parent locator and wake, closes first cause and
completes its publisher-role Task-bit OR. Its SCHEDULED+QUEUED(g) to
TASK_FINALIZE_RELEASING(consumer,g+1) CAS is its final payload, candidate,
membership and owned-region access. It then releases cell and credit,
full-control-CASes ticket CLAIMED(tg) to DORMANT(tg+1), updates `ready_ticket`,
clears WorkerLocal and one-CASes the cached lifecycle atomic to READY. It then
publishes only the cached unconditional owner wake. The exact scope owner still
performs the READY claim and every scope-owned mutation.
Direct RUNNING or SCHEDULED to TASK_FINALIZING is forbidden.

## 10. Independent event and result axes

The membership event axis is:

```text
EMPTY -> LINKING -> LIVE -> TERMINAL_PUBLISHING -> EVENT_READY
EVENT_READY -> EVENT_CONSUMING -> EVENT_OBSERVED
EVENT_OBSERVED -> UNLINKING -> EMPTY
```

The Task completion result axis is:

```text
EMPTY -> BUILDING -> RESULT_READY
RESULT_READY -> TRANSFER_PREPARING -> RESULT_READY    recoverable pressure
RESULT_READY -> JOIN_CLAIMED -> CONSUMED             explicit join
RESULT_READY -> DROP_CLAIMED -> CONSUMED             auto-drop
```

The exact scope owner CASes EVENT_READY to EVENT_CONSUMING only with the exact
bit one and result state RESULT_READY, TRANSFER_PREPARING, JOIN_CLAIMED,
DROP_CLAIMED or CONSUMED. BUILDING leaves the bit and membership unchanged for
bounded retry; every other pair is corruption. In one no-safe-point section the
owner executes exactly `old=ready_word.fetch_and(~task_bit, acq_rel)` and
accepts only returned-old bit one as the sole event-consumption winner. Zero is
retained-state corruption and performs no decrement. The winner decrements
pending count exactly once, checked-decrements `live_task_count`, subtracts and
zeros the logical payload reservation, and publishes EVENT_OBSERVED. It does
not release the retained admission receipt or claim result bytes. No READY
claimant or cause publisher clears the bit.

Join is eligible with exact identity and digests when Task lifecycle is CLOSED,
completion is RESULT_READY and either EVENT_READY has the exact bit one or
EVENT_OBSERVED has it zero. EVENT_CONSUMING causes bounded retry. Result claim
never consumes notification. Successful join/drop clears
RESULT_RESERVATION_LIVE and reverses the logical result reservation exactly
once; event drain never changes it.

`CONSUMED` means logical result ownership has been transferred or dropped. It
may precede physical Task-domain CLOSED when Memory has authenticated remote
frees pending. Before publishing CONSUMED, the irreversible winner clears both
envelope allocation records and ActorSlot result roots, recomputes the Task
owned-region digest, publishes `DOMAIN_CLOSE_REQUESTED`, and sets the parent
close-work hint. For Actor/Task owners that hint is
`ActorSlot.cleanup_pending.TASK_RESULT`; for the coordinator it is
`ActorScopeOwnerV1.wake_reason_bits.TASK_DOMAIN_CLOSE`. The exact affine scope
owner is the only process that may claim and retry the owned-region close
lease. No event bit is re-published for domain cleanup.

Final unlink requires EVENT_OBSERVED, CONSUMED, the owned-region row EMPTY,
Task Memory domain CLOSED with its pair zero, and the retained parent/root
receipts still valid. An owner-wide close-work hint is never an individual
Task predicate. The owner CASes UNLINKING,
reverses member/tree credits, then releases the distinct root receipt followed
by parent receipt, or their one coalesced receipt, before publishing EMPTY.

At stable boundaries:

```text
live_task_count = count(membership in LIVE, TERMINAL_PUBLISHING, EVENT_READY)
```

Task slot reuse additionally requires bit zero, result root zero, Task domain
CLOSED and pair zero, owned-region EMPTY, idle TaskJoinWaiter payload,
quiescent Kernel bindings and ticket state. A pending unrelated Task close
cannot delay this per-Task proof.

## 11. Join, timeout and the single waiter authority

ActorSlot has one waiter word with kinds NONE=0, MAILBOX=1, TASK_JOIN=2 and
TASK_SCOPE=3. Kernel has one `WorkerHandoffActionV1.WAIT`. No scope row contains
a waiter and no second Actor ticket exists.

ActorSlot bytes 480..511 are immutable `ActorWaitTargetV1` payload while the
waiter is armed. MAILBOX uses zero. TASK_JOIN names the target Task slot,
generation, join generation and completion epoch. TASK_SCOPE names the
process-unique owner-major physical scope-row ordinal, generation, waiter
generation and scope epoch. Scheduler and waker
acquire the waiter, read payload, then recheck the same complete waiter word.
The owner clears payload only after publishing matching IDLE/NONE.

`TaskJoinWaiterV1[4096]` is indexed by target Task slot. Its 128-byte row has
persistent atomic join generation at 0, Task pointer/generation at 8/16,
completion epoch at 24, deadline at 32, caller Actor pointer/generation at
40/48, coordinator worker handle at 56, output pointer/bytes at 64/72 and
48 zero bytes at 80. Before admission, every one of the 4,096 rows has
generation one and bytes 8..127 zero. Zero is corruption; idle preserves
generation and zeros bytes 8..127, and the first arm publishes generation two.

Join first full-word-CASes the target Task completion wait state IDLE to ARMING
before writing any embedded component or Actor/coordinator target byte. A failed
CAS writes nothing. The winner then advances and fills the embedded waiter-
component generation and the caller's one Actor wait target. It release-
publishes both, rechecks the result predicate and only then may publish PARKED.
An ARMING abort never publishes IDLE directly; it competes for the sole cleanup
lease below. A current generation in 1..`UINT64_MAX-2` may be checked-
incremented for a recoverable/timed arm. When the current generation is
`UINT64_MAX-1`, a nonterminal timed arm that could return the same
Task returns typed `wait_resource_exhausted(Task)` before ARMING with completion,
component, target and Task bytes unchanged. `UINT64_MAX` is reserved for one
non-timeout terminal blocking wait. At `UINT64_MAX-1` the persistent component
remains bound to the current Task and cannot be reused for a successor; it
retires after the current Task teardown. `UINT64_MAX` with a nonterminal result
or an outcome that could return the same Task is corruption. After
RESULT_READY, transfer BUSY/BUDGET
retries never rearm or consume another generation; the shared slot retires
after the final wait and all result/event/domain obligations complete.
A foreign finalizer, timer or cancel path
never reads the component. A finalizer winning PARKED to SNAPSHOTTING derives
the parent owner
from the retained membership, validates that owner's immutable TASK_JOIN wait
target against Task slot/full generation, join generation and ActorSlot
completion incarnation epoch, then publishes RESULT_READY|NOTIFIED and the
one owner notification/wake. A finalizer observing ARMING publishes readiness
without reading either payload.

The resumed exact owner or its authenticated scheduler must reauthenticate the
Task, completion epoch, join generation, owner identity and complete target,
then win a strong full-word CAS from exact ARMING, NOTIFIED, TIMED_OUT or
CANCELED to CLEARING. This acquire-release CAS is the sole cleanup lease;
PARKED and SNAPSHOTTING cannot enter cleanup and every loser writes nothing.
The winner normalizes the exact Actor waiter to IDLE/NONE while retaining its
Actor lifecycle lease, commits or copies the source outcome, clears the target
and zeros TaskJoin bytes 8..127. It acquire-revalidates CLEARING, epoch and
reserved bits, then release-publishes IDLE last. A legal monotone result-axis
advance may cause a retry only while wait remains CLEARING and the epoch and
reserved bits match. The only compatible producer sequence is
`EMPTY -> BUILDING -> RESULT_READY`; cleanup permits at most two compatible CAS
losses and at most three total cleanup CAS attempts. A skipped state, rollback,
transfer/join/drop state, third loss, wait/epoch change or reserved-bit change
is corruption. Result publishers preserve CLEARING and never read the
component; after IDLE publication the cleanup winner performs no target or
component write. A timed-out operation returns the byte-identical Task.
Cleanup-owner death in CLEARING is fatal, never recoverable.

Park/wait wake-reason latch bits are TASK_EVENT=1, CHILD_SCOPE=2, SCOPE_IO=4,
DEADLINE=8, CANCEL=16, TERMINAL=32, DEFERRED_USER_MAIL=64 and
DEFERRED_SYSTEM_MAIL=128. The coordinator additionally owns
TASK_DOMAIN_CLOSE=256; while set it cannot arm or park until the exact
no-obligation wrap clears it. DEADLINE, CANCEL and TERMINAL wake every waiter
kind. User mail wakes MAILBOX only and is otherwise deferred into lifecycle
PENDING before WAIT returns.

## 12. Task-result transfer plan

A compiler-generated plan is a canonical, bounded field-path walk over whole
Memory allocations. Runtime uses one 256-entry stack buffer and invokes
`domain_move_v2(TASK_RESULT)` once.

```text
schema=tetra.actor.task-result-transfer-plan.v1
source_api_sha256=0fd516062ea487887cfbf2e5482d90b27158c43478272b373cc4b391edb09bb9
transfer_kind=TASK_RESULT_3
entry_layout=DomainMoveEntryV2_32
max_unique_entries=256
max_logical_bytes=8388608
plan_identity=sha256_result_descriptor_plus_canonical_field_path_steps
step_order=preorder_static_field_ordinal_then_dynamic_element_index
step_identity=whole_allocation_payload_ptr_token_source_domain_source_authority
duplicate_or_interior_allocation=reject_before_provider
logical_bytes=checked_sum_authenticated_requested_bytes
runtime_storage=stack_DomainMoveEntryV2_256_no_heap_no_function_pointer
destination=coordinator_PROCESS_pair_or_exact_current_Actor_Task_pair
envelopes=Task_payload_and_result_envelopes_never_transfer_entries
output_preflight=capacity_alignment_and_nonalias_before_result_claim
alias_reject=raw_borrowed_interior_or_either_envelope_range
zero_entry=skip_provider_and_destination_capacity_then_claim
success=one_atomic_nested_domain_move_then_inline_copy_then_result_envelope_drop
BUDGET_EXCEEDED=destination_budget_required_logical_bytes_same_Task_no_mutation
BUSY=destination_busy_zero_same_Task_no_mutation
RESOURCE_EXHAUSTED_for_count_le256=raw_contract_fault_exit70
other_non_OK=raw_contract_or_lifecycle_fault_exit70
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=96fc1dd86caa8b1a3967377a9bf699f6d0e86b6b1b47f25ce1ae8b66fa62f5fd
payload_sha256=95c141978ce84dbd869dcfd70cbd4a3ed28e6786d759e7e4e8890b832ebd0b20
-->

The Task-result transfer-plan schema SHA-256 is
95c141978ce84dbd869dcfd70cbd4a3ed28e6786d759e7e4e8890b832ebd0b20.

Before TRANSFER_PREPARING, runtime validates complete Task/scope/membership
identity, descriptor and plan digests, entry uniqueness, byte sum, source
domain, destination pair, output alignment/capacity and nonaliasing. Raw,
borrowed, interior, self-envelope or overlapping output is rejected before
claim. A zero-entry result CASes directly to JOIN_CLAIMED without provider or
destination-capacity access. BUDGET_EXCEEDED and BUSY restore RESULT_READY and
return the same affine Task without changing any source, result, reservation or
destination byte. RESOURCE_EXHAUSTED for a valid capped plan and every other
non-OK result are raw corruption and exit 70.

Successful join moves only nested allocations, copies the inline value, then
exact-drops the result envelope. Auto-drop generated-drops nested fields before
the same envelope drop and needs no destination capacity. Both install the
durable physical-domain-close continuation described in section 10 before
publishing CONSUMED; neither assumes `drop_finish` made remote reclamation
synchronous.

## 13. Kernel I/O binding and deadlines

A scoped descriptor binds its Kernel row before nonfailing prepared submit.
The authenticated CPU submitter reserves and revalidates one immediate-scope
receipt, enters BINDING, fills the row, owner-links its complete handle, then
release-publishes BOUND before the prepared nonfailing descriptor submit. Any
pre-BOUND failure reverses link, row and receipt. Failure after BOUND is a
contract violation: it fail-stops with the row and receipt retained for
evidence.

Auxiliary completion validates only Kernel-owned descriptor and binding bytes,
writes the complete result and release-CASes BOUND to COMPLETION_READY. The
CPU owner CASes CONSUMING, authenticates the retained receipt, publishes the
logical result, owner-unlinks the scope list, reverses counts/pins and that one
receipt, then enters UNBINDING, scrubs the row and publishes FREE at the next
generation or RETIRED. Descriptor reuse is legal only after this sequence.
Cancellation arbitrates on the same full state word. A foreign worker never
dereferences Actor scope memory or releases a receipt.

The singleton deadline service owns one candidate per 4,097 owners and one
private nonblocking `CLOCK_MONOTONIC` timerfd. Its 548,864-byte mapping has a
4,096-byte header, 4,097 128-byte nodes, a 4,097-entry u32 binary heap inside a
4,112-entry 64-byte-rounded region, and 3,904 zero tail bytes. Heap slots
4,097..4,111 are permanently zero. Equal deadlines order by owner ordinal.
Heap height is 13 and an
update performs at most 25 key comparisons.

Dirty and ready bitmaps have 65 words; only bit zero is valid in the last word.
The CPU owner scans at most 33 candidates. An elapsed candidate executes
locally. Equal timestamps order supervisor child stop, then scope local index,
then its one other active wait. It fills the inactive atomic desired pair,
release-publishes the toggled selector, ARMED bit and checked request sequence,
then release-`fetch_or`s its durable dirty bit. Only a zero-to-one result writes
the existing Kernel control eventfd; saturated-readable `EAGAIN` is the sole
legal nonfatal write result.

The reactor acquire-loads dirty words, chooses at most 64 lowest candidates and
uses one `old=word.fetch_and(~selected, acq_rel)` per selected word, processing
only `old & selected`. It never CAS-spins, exchanges a whole word or clears an
unselected bit. Word 64 rejects bits 1..63 on every load/RMW. For each owner it
acquire-reads node and desired controls, reads the selected atomic pair and
acquire-rechecks both controls. A mismatch re-sets dirty and applies nothing.
A selection in FIRED/BUILDING/READY/CLAIMED/CONSUMED before ACK is re-dirtied.
The reactor alone mutates heap and reverse index, release-publishes applied
state and re-sets dirty after a final desired recheck if a newer request exists.

One deadline quantum has separate apply64 and fire64 budgets and fires due work
first. After every quantum and every control-eventfd read, the reactor scans all
65 dirty words and compares fresh monotonic time with the heap minimum. Dirty or
due work forbids epoll sleep; after at most one other already-ready reactor
class it runs the next deadline quantum. Thus 4,097 equal due entries close in
at most 65 productive fire quanta despite unrelated dirty churn. It programs
the one timerfd once per quantum with `TFD_TIMER_ABSTIME` or disarms it. A read
is exactly eight bytes; short/zero is fatal and `EAGAIN` is legal only for stale
readiness after that same reactor reprogrammed or disarmed the fd.

One fired generation follows:

1. validate desired equals applied and completion is EMPTY;
2. full-word-CAS completion EMPTY to BUILDING, remove the heap node and fill
   owner generation, applied request control and observed monotonic time;
3. set reactor state FIRED and release-publish completion READY;
4. release-OR event FIRED and publish the owner ready bit last;
5. each CPU selector executes `old=ready.fetch_and(~bit, acq_rel)`; only the
   returned-old bit-one winner reads/rechecks event, node and owner, reserves
   the existing one owner ticket/latch or one coordinator park increment, and
   notifies; old bit zero performs no event read, ticket, park increment or wake.
   Legal delivery is exact FIRED with READY and BOUND/QUIESCING, or exact
   QUIESCE_ACK with QUIESCED; CONSUMED_ACK is never a delivery event;
6. the exact owner CASes READY to CLAIMED and revalidates node and owner
   generations;
7. owner rescans current sources, performs only the source first-cause CAS,
   release-publishes completion CONSUMED and release-ORs CONSUMED_ACK;
8. owner publishes its next minimum through the inactive lane, dirty bit and
   zero-to-one eventfd protocol;
9. reactor validates identical fire/completion/owner generations, clears only
   FIRED plus CONSUMED_ACK, sets OUT and publishes completion EMPTY at the next
   generation, or RETIRED at the final generation, before any queued request.

No request is reinserted while FIRED or its completion is unconsumed. The
service stores no scope pointer. CPU rescans at most 33 logical deadline
sources and installs the first cancellation cause.

QUIESCE_ACK is separate. The owner closes admission, release-CASes BOUND to
QUIESCING, then uses the reserved final request sequence only for disarm. FIRE
is preserved. After desired/applied disarmed, heap index zero, OUT, completion
EMPTY or RETIRED, no FIRED/CONSUMED_ACK, both bitmap bits zero, no candidate and
no deferred dirty request, only the reactor release-CASes QUIESCING to
QUIESCED. ACK and ready are its final writes for that generation; it never
touches the node again. The returned-old ready winner clears ACK, reauthenticates
QUIESCED and full owner generation, clears payload and CASes to next-epoch
UNBOUND or RETIRED. Dirty publication against QUIESCED is corruption.

Ordinary request sequence stops at `REQUEST_MAX-1`; `REQUEST_MAX` is the final
QUIESCING disarm only. Final-generation completion retires after CONSUMED/ACK
instead of publishing another EMPTY. Node epoch retires only after QUIESCED.
Coordinator exhaustion fail-stops with mappings live; same-generation reuse,
wrap or generation-namespace substitution is corruption. Shutdown
keeps CPU scheduling live until every owner is disarmed, ACKed and zero, both
bitmaps and heap are empty, and only then lets the sole reactor close the one
timerfd before joining. Timeout retains mappings and fail-stops; it never
fabricates ACK or adds a timer, reactor, poller or thread.

## 14. Bounded cancellation, cleanup and failure

Cancellation installs the first cause, closes admission, publishes the
frontier and performs iterative owner-only scans. A closed scope can still
receive already-authorized Task and I/O completions through their retained
receipts. It cannot admit new work, mint a new receipt or reuse a row.

One scope has at most 4,095 Task/descendant metadata units and 32 I/O-binding
units: 4,127 units, or 65 quanta at 64 units. Cancellation and proof need
130 productive quanta. Four fixed phases produce the exact metadata limit 134:

1. close admission and latch the first cause;
2. publish cancellation frontier;
3. enter proof scan; and
4. seal terminal evidence and unlink.

The 134 limit does not include generated allocation traversal. Every result
move/drop is independently bounded to 256 entries and 8,388,608 bytes, and one
scope may process up to 4,095 such results.

One owner has 4,095 linked Tasks, 32 scopes, eight general reactor operations
and 32 blocking operations: 4,167 units or 66 quanta. Cancellation and proof
need 132. Eight named phase turns produce exact owner limit 140: close roots,
publish cause, disarm deadline, drain Task latch, enter I/O cancellation, enter
proof, unbind owner and seal evidence.

Waiting for an already-canceled external operation is nonproductive and does
not spend productive quota. Exceeding 134 or 140 is fatal corruption with live
state retained for evidence.

Task-domain close retries share the existing owner cleanup lane but not its
ownership. `ActorTaskOwnedRegionV1.control` is the sole per-Task close lease;
an owner-wide hint only makes work runnable. Actor/Task parents use
`cleanup_pending.TASK_RESULT`; the coordinator uses
`wake_reason_bits.TASK_DOMAIN_CLOSE`.

The exact scan is a two-level lexicographic round robin. Owner field
`cleanup_scope_cursor` uses bits 0..4 for the next local scope index, bit 5 for
`obligation_seen_since_wrap` and zero in bits 6..31. Each scope field
`task_domain_cleanup_cursor` is zero for that scope's current Task-list head or
the next Task slot plus one in 1..4096. A new REQUESTED close sets the owner
seen bit before its runnable hint. One activation visits at most 64 complete,
generation-matching memberships total, persists the next Task cursor after
every visit and advances the owner cursor only after reaching that scope's
validated list end. It performs at most one close attempt per claimed row.

On the 31-to-0 owner-cursor wrap, a zero seen bit after the complete
generation-checked traversal clears the owner-specific hint. A set bit is
cleared for the next proof pass while the hint remains set. Thus a close
published behind the current cursor forces another complete wrap and cannot be
starved or mistaken for a per-Task authority. Raw OK clears authority
then domain handle in one no-safe-point section, scrubs union bytes 8..255 and
publishes EMPTY. BUSY or DOMAIN_NOT_EMPTY full-word-CASes CLAIMED back to
REQUESTED without changing the pair, owner digest or lease epoch, then yields
so Kernel Memory maintenance can run. STALE_HANDLE is always corruption: the
unique CLAIMED owner never calls close again after OK, and accepting a stale
generation would hide an ABA or duplicate-close fault. INVALID_ARGUMENT,
SIZE_OVERFLOW, UNSUPPORTED_ALIGNMENT, RESOURCE_EXHAUSTED, BUDGET_EXCEEDED,
NOT_INITIALIZED, SHUT_DOWN, worker-status codes, DOMAIN_CLOSED,
DOMAIN_MISMATCH, BUFFER_TOO_SMALL, OS_ERROR, an unrecognized code/detail or a
mixed-zero pair are fatal `exit_group(70)` with evidence state retained. No
recoverable source result remains after CLAIMED.

A complete zero-seen wrap clears its owner-specific hint only after finding no
REQUESTED/CLAIMED row and no close-obligated pair. An Actor/Task owner cannot
park while its TASK_RESULT bit is set; the coordinator cannot park while its
TASK_DOMAIN_CLOSE wake reason is set. Neither hint participates in individual
unlink/reuse. No second queue, ticket, waiter, thread or Memory symbol exists.

## 15. Shutdown and teardown

Shutdown order is exact:

1. close Actor, Task and scope admission;
2. drain waiters, Task events, result claims and auto-drop;
3. cancel and consume every Kernel scope binding;
4. disarm all deadline owners;
5. drain deadline dirty/ready, FIRED, CONSUMED_ACK and QUIESCE_ACK state;
6. close every pending Actor/Task Memory domain and prove every owned-region
   union row EMPTY or RETIRED;
7. prove every owner, scope, membership and completion index terminal;
8. unmap the 2,113,536-byte Kernel scope-binding mapping;
9. unmap the 548,864-byte Kernel deadline-service mapping;
10. unmap the 46,153,728-byte structured mapping;
11. retain the 3,670,016-byte Actor/Task composite arena for the external
    teardown plan;
12. execute Memory root teardown through the Kernel authority;
13. unmap external mappings once in the frozen order; and
14. persist evidence and seal process-lifetime authorities.

The main WorkerBinding remains authenticated through SEALED. A retired bitmap
equals the rows actually in RETIRED and is not forced to zero. No auxiliary
thread touches Actor scope memory after step 6. The Actor/Task arena is not
unmapped twice.

## 16. Canonical structured-scope physical ABI

The following UTF-8 bytes include the final LF and contain no CR.

```text
schema=tetra.actor.structured-scope.physical-abi.v1
target=linux-x64
endian=little
source_api_sha256=0fd516062ea487887cfbf2e5482d90b27158c43478272b373cc4b391edb09bb9
actor_language_physical_sha256=a536a7feab89dfe02984051ad76ac15e546a69f6b219b919dc57c15bede5a211
task_result_header_sha256=cb0820dcc35ca7e9dac240c189bdcf65296c137bcf2091bd97593e49636a021b
actor_entry_abi_sha256=3779b2d5506eec219ac5930b2e6c765efc60d8d56fd6589c12c429b58e32c7d6
actor_task_composite_layout_sha256=5ffd186a6b202c7de1b7792b340dfbabcc556d929c7a5b7d712f6f2b81f03461
actor_runtime_base_sha256=b5ce0e2a76a2020b7ef1dd0dd55e3e8291f8e69ed6649ba0923b09fc3ea6076c
kernel_layout_sha256=8acc2776af02eb2a294ae9527de82b3cffee54ffd103c5bfef84894e24794384
memory_provider_full_sha256=c1841aee2c1ab03cfb9e1af55e57f3bef112595e056a305bac62dcad8edfd698
memory_domain_binding_sha256=6d939bb4dc0bd3e41fd4c0c9b8c28c21fa6d564f93f9c0f427c7d78750a9d3df
memory_domain_owner_sha256=3fe03a53c2a723b5325b3a06b3ec963880cbd613974702bff9a159e406e8d42f
object_contract_registry_schema_sha256=19949f8745317b4f996512c92198aa2b98c4260d51a1e9991927869877de5607
dependency_boundary|excludes_factory_relations_distribution_and_integrated_runtime
scope_ref_sha256=be7df5a9f43b62dedec1eaadd0dd0f3d0af7c027dbe2f47b3ea5d666cfc019d3
transfer_plan_sha256=95c141978ce84dbd869dcfd70cbd4a3ed28e6786d759e7e4e8890b832ebd0b20
ScopeRefV1|size=16|align=8|owner_major_row_ordinal_plus_one_u32_at0|zero_u32_at4|generation_u64_at8
scope_registry|size=4096|align=4096
scope_registry|0|control|atomic_u64
scope_registry|8|runtime_root_generation|u64
scope_registry|16|owner_rows_base|u64
scope_registry|24|scope_rows_base|u64
scope_registry|32|membership_rows_base|u64
scope_registry|40|completion_index_base|u64
scope_registry|48|mapping_bytes|u64=46153728
scope_registry|56|runtime_domain_handle|u64
scope_registry|64|allocator_authority|u64
scope_registry|72|kernel_binding_base|u64
scope_registry|80|kernel_binding_bytes|u64=2113536
scope_registry|88|deadline_service_base|u64
scope_registry|96|deadline_service_bytes|u64=548864
scope_registry|104|owner_count|u32=4097
scope_registry|108|scopes_per_owner|u32=32
scope_registry|112|scope_row_count|u32=131104
scope_registry|116|owner_row_bytes|u32=256
scope_registry|120|scope_row_bytes|u32=320
scope_registry|124|membership_count|u32=4096
scope_registry|128|membership_row_bytes|u32=192
scope_registry|132|completion_row_bytes|u32=576
scope_registry|136|mapping_alignment|u32=4096
scope_registry|140|reserved_zero0|u32
scope_registry|144|source_api_digest|bytes32
scope_registry|176|physical_layout_digest|bytes32
scope_registry|208|actor_runtime_base_digest|bytes32|byte_identical_to_actor_runtime_base_sha256
scope_registry|240|kernel_layout_digest|bytes32
scope_registry|272|memory_provider_digest|bytes32
scope_registry|304|transfer_plan_schema_digest|bytes32
scope_registry|336|reserved_zero1|bytes3760
scope_registry_control|state_bits=0..7|reserved_zero_bits=8..15|generation_bits=16..63
scope_registry_state|UNINITIALIZED=0|INITIALIZING=1|ACTIVE=2|QUIESCING=3
scope_registry_state|CLOSED=4|RETIRED=5
scope_owner|size=256|align=64|count=4097
scope_owner|0|control|atomic_u64
scope_owner|8|owner_identity|u64_owner_ordinal_plus_one_1_to4097
scope_owner|16|owner_generation|u64
scope_owner|24|live_scope_bitmap|atomic_u64
scope_owner|32|retired_scope_bitmap|atomic_u64
scope_owner|40|root_head_local_plus_one|u32
scope_owner|44|root_tail_local_plus_one|u32
scope_owner|48|live_scope_count|u32
scope_owner|52|linked_task_count|u32
scope_owner|56|pending_task_event_count|atomic_u32
scope_owner|60|wake_reason_bits|atomic_u32
scope_owner|64|completion_scan_word|u32
scope_owner|68|completion_scan_bit|u32
scope_owner|72|cleanup_scope_cursor|u32
scope_owner|76|cleanup_turns|u32
scope_owner_cleanup_cursor|scope_index_bits0_to4|obligation_seen_since_wrap_bit5
scope_owner_cleanup_cursor|bits6_to31_zero|initial_scope0_seen0
scope_owner|80|coordinator_wait_target_plus_one|u32
scope_owner|84|coordinator_wait_target_kind|u32
scope_owner|88|coordinator_wait_target_generation|u64
scope_owner|96|coordinator_wait_target_waiter_generation|u64
scope_owner|104|coordinator_wait_target_observed_epoch|u64
scope_owner|112|issue_sequence|u64
scope_owner|120|owner_kind|u32
scope_owner|124|coordinator_reactor_count|u32
scope_owner|128|coordinator_blocking_count|u32
scope_owner|132|reserved_zero0|u32
scope_owner|136|desired_deadline_ns|atomic_u64
scope_owner|144|deadline_request_generation|atomic_u64
scope_owner|152|deadline_fired_generation|atomic_u64
scope_owner|160|deadline_fire_epoch|atomic_u64
scope_owner|168|coordinator_wait_word|atomic_u64
scope_owner|176|coordinator_worker_handle|u64
scope_owner|184|coordinator_observed_park_epoch|u64
scope_owner|192|owner_contract_digest|bytes32
scope_owner|224|cleanup_phase|u32
scope_owner|228|deadline_scan_cursor|u32
scope_owner|232|reserved_zero1|bytes24
scope_owner_kind|ACTOR=1|TASK=2|COORDINATOR=3
scope_owner_state|EMPTY=0|BINDING=1|ACTIVE=2|QUIESCING=3|CLOSED=4|RETIRED=5
scope_owner_control|state_bits=0..7|zero_bits=8..15|binding_epoch_bits=16..63
scope_owner_control|independent_epoch_EMPTYe_to_BINDINGeplus1|max48_RETIRED_before_mutation
scope_owner_control|validate_full_owner_generation_before_CAS_and_acquire_revalidate_after
scope_owner_control|full_generation_never_inferred_from_epoch|full_word_CAS_only
scope_owner_identity|row_index_plus_one|Actor_Task_generation=full_ActorSlot_u64
scope_owner_identity|coordinator_generation=full_binding_u64|stored_pointer_forbidden
scope_owner_bind|EMPTY_to_BINDING_initialize_matching_zero_completion_index_then_ACTIVE
scope_owner_bind|publish_ActorSlot_scope_owner_root_only_after_ACTIVE|rollback_reverse
scope_owner_unbind|ACTIVE_to_QUIESCING_drain_then_CLOSED_clear_slot_pointer
scope_owner_unbind|zero_cleanup_phase_cursor_and_digest_scrub_index_and_owner_then_EMPTY_same_epoch_or_RETIRED
coordinator_owner|ordinal4096_process_lifetime_single_bind|wait_word_ID1_target_zero_before_ACTIVE|first_arm_generation2
coordinator_owner|no_rebind_no_EMPTY_after_ACTIVE|shutdown_QUIESCING_to_CLOSED_retain_until_mapping_unmap|wait_wrap_RETIRED_fail_stop
scope_owner_contract_digest|sha256_domain=tetra.actor.scope-owner-contract.v1_NUL|bind_time_immutable_not_mutable_row_hash
scope_owner_contract_digest|preimage=registry_generation48_owner_identity_owner_generation_binding_epoch48_owner_kind_zero_source_api_physical_runtime_base_kernel_memory_transfer_plan_digests
scope_owner_contract_digest|publish_before_ACTIVE|compare_before_every_CPU_scope_access|immutable_through_CLOSED|clear_before_EMPTY_or_RETIRED
coordinator_wait_word|state_bits0_to1_IDLE0_ARMING1_PARKED2_NOTIFIED3
coordinator_wait_word|zero_bits2_to3|generation_bits4_to63_nonzero_nonwrapping_increment_per_arm
coordinator_wait_target|same_ActorWaitTargetV1_32_byte_shape|NONE0_TASK_JOIN2_TASK_SCOPE3|MAILBOX1_invalid
coordinator_wait_target|TASK_JOIN=Task_slot_plus_one_full_Task_generation_full_u64_join_generation_completion_epoch
coordinator_wait_target|TASK_SCOPE=owner_major_scope_row_ordinal_plus_one_full_scope_generation_next_wait_word_generation_scope_epoch
coordinator_wait_word|stable_IDLE_target_zero|owner_only_no_safepoint_PREARM_FILL_before_ARMING|producer_ignores_IDLE_payload
coordinator_wait_word|fill_complete_target_then_ARMING_recheck_exact_predicate_then_PARKED_Kernel_WAIT
coordinator_wait_word|producer_acquire_target_recheck_same_word_then_NOTIFIED_and_park_epoch
coordinator_wait_word|owner_IDLE_matching_generation_then_clear_target|no_second_scheduler|substitution_fail_stop
scope_row|size=320|align=64|count=131104
scope_row|0|control|atomic_u64
scope_row|8|scope_generation|u64
scope_row|16|admission|atomic_u64
scope_row|24|depth|u32
scope_row|28|immutable_flags|u32
scope_row|32|self_ref|ScopeRefV1
scope_row|48|parent_ref|ScopeRefV1
scope_row|64|tree_root_ref|ScopeRefV1
scope_row|80|prev_sibling_ref|ScopeRefV1
scope_row|96|next_sibling_ref|ScopeRefV1
scope_row|112|child_head_ref|ScopeRefV1
scope_row|128|child_tail_ref|ScopeRefV1
scope_row|144|task_head_slot_plus_one|u32
scope_row|148|task_tail_slot_plus_one|u32
scope_row|152|member_task_count|u32
scope_row|156|live_task_count|u32_owner_only
scope_row|160|direct_scope_count|u32
scope_row|164|tree_credit_word|atomic_u32_closed_bit31_count_low31
scope_row|168|result_reservation_count|u32
scope_row|172|inflight_scope_io_count|u32
scope_row|176|completion_epoch|atomic_u64
scope_row|184|issue_sequence|u64
scope_row|192|deadline_ns|u64
scope_row|200|deadline_generation|u64
scope_row|208|cancel_task_cursor|u32
scope_row|212|cancel_scope_cursor|u32
scope_row|216|io_binding_head|u64
scope_row|224|io_binding_tail|u64
scope_row|232|io_binding_cursor|u64
scope_row|240|child_payload_reserved|u64
scope_row|248|child_result_reserved|u64
scope_row|256|io_pinned_bytes|u64
scope_row|264|terminal_epoch|u64
scope_row|272|cleanup_phase|u32
scope_row|276|cleanup_turns|u32
scope_row|280|trace_id|bytes16
scope_row|296|task_domain_cleanup_cursor|u32
scope_row|300|reserved_zero|bytes20
task_domain_cleanup_cursor|0=current_scope_Task_head|1_to4096=next_Task_slot_plus_one
scope_control|state_bits=0..3|cause_bits=4..7|epoch_bits=8..63
scope_control|epoch_nonzero_equals_scope_generation_low56|generation_high8_zero
scope_control|allocation_increments_epoch|wrap_RETIRED|full_word_CAS_only
scope_completion_epoch|per_scope_generation_initial0|checked_nonwrapping_increment
scope_completion_epoch|Task_child_IO_cancel_deadline_terminal_changes_max4130
scope_completion_epoch|retained_receipt_or_lexical_owner_required|no_ad_hoc_pin
scope_state|FREE=0|OPENING=1|OPEN=2|CANCELING=3|DRAINING=4
scope_state|CLOSED=5|RECYCLING=6|RETIRED=7
scope_admission|publisher_count_bits=0..15|reserved_zero_bits=16..62|closed_bit=63
scope_admission|Task_child_parent_plus_distinct_tree_root_receipts|same_ref_coalesces
scope_admission|owner_local_source_root_holds_no_receipt_and_never_self_increments
scope_admission|IO_exactly_one_immediate_scope_receipt|never_tree_root_receipt
scope_admission|per_row_direct_or_tree_records4095_plus_own_IO32|max4127
scope_admission|close_blocks_new_then_actively_drains_before_final_zero_proof
scope_admission|distinct_receipts_acquire_ascending_owner_major_row_ordinal_rollback_without_wait
scope_admission|count_equals_provisionals_plus_all_durable_records_holding_this_row_receipt
scope_admission|Task_child_unlink_root_then_parent_or_one_coalesced|IO_immediate_once
scope_admission|owner_unlink_reverse_credits_then_decrement_receipts_then_publish_EMPTY
scope_link|local_root_to_owner_root_list|same_owner_child_to_parent_child_list
scope_link|Task_owned_root_to_Task_owner_root_list|foreign_parent_list_write_forbidden
scope_link|cross_owner_scope_borrow_and_arbitrary_child_open_forbidden
structured_depth|Actor_or_coordinator_root=1|same_owner_child=parent_scope_plus1
structured_depth|Task_membership=parent_scope_plus1|Task_owned_root=membership_plus1
structured_depth|computed_above32_rejects_before_any_receipt_credit_row_or_slot_mutation
scope_flags|OWNER_ROOT=1|HAS_DEADLINE=2
scope_membership|size=192|align=64|count=4096
scope_membership|Actor_incarnation_control_EMPTY_or_RETIRED|bytes8_to191_zero
scope_membership|0|control|atomic_u64
scope_membership|8|task_generation|u64
scope_membership|16|parent_scope_ref|ScopeRefV1
scope_membership|32|prev_task_slot_plus_one|u32
scope_membership|36|next_task_slot_plus_one|u32
scope_membership|40|structured_depth|u32
scope_membership|44|reserved_zero0|u32
scope_membership|48|spawn_sequence|u64
scope_membership|56|completion_event_epoch|u64
scope_membership|64|task_payload_reserved|u64
scope_membership|72|task_result_reserved|u64
scope_membership|80|task_entry_digest|bytes32
scope_membership|112|result_descriptor_digest|bytes32
scope_membership|144|transfer_plan_digest|bytes32
scope_membership|176|tree_root_ref|ScopeRefV1
membership_control|state_bits=0..3|flags_bits=4..7|cause_bits=8..11|epoch_bits=12..63
membership_control|independent_epoch_EMPTYe_to_LINKINGeplus1|max52_RETIRED_and_slot_retires
membership_control|validate_full_task_generation_before_CAS_and_acquire_revalidate_after
membership_control|full_generation_never_inferred_from_epoch|stale_2pow52_publisher_reject
membership_state|EMPTY=0|LINKING=1|LIVE=2|TERMINAL_PUBLISHING=3
membership_state|EVENT_READY=4|EVENT_CONSUMING=5|EVENT_OBSERVED=6
membership_state|UNLINKING=7|RETIRED=8|values9_to15_CORRUPT
membership_flags|HANDLE_LIVE=1|AUTO_DROP=2|CAUSE_PUBLISHING=4
membership_flags|RESULT_RESERVATION_LIVE=8
membership_mode|preclaim_exactly_one_HANDLE_LIVE_or_AUTO_DROP
membership_mode|JOIN_CLAIMED_clears_HANDLE|DROP_CLAIMED_clears_AUTO
membership_mode|CONSUMED_may_have_neither_while_event_or_domain_close_pending
result_reservation|created_at_spawn_in_Task_STATE_TASK_capacity_not_destination
result_reservation|released_once_by_successful_join_or_drop|event_drain_never_changes
completion_index|size=576|align=64|count=4097
completion_index|0|owner_generation|u64
completion_index|8|ready_epoch|atomic_u64
completion_index|16|ready_bits|atomic_u64[64]
completion_index|528|reserved_zero|bytes48
completion_index|ready_epoch_owner_wide_unique_Task_event_sequence_initial0
completion_index|Task_admission_requires_ready_epoch_le_UINT64_MAX_minus4095
completion_index|publisher_old_fetch_add1_acq_rel|event_sequence_checked_old_plus1_nonzero
completion_index|first_event_sequence1|old_UINT64_MAX_reject|admitted_batch_never_wraps
completion_index|ready_epoch_evidence_not_bitmap_or_wake_authority
completion_index|Task_bit_is_TASK_WORK_PENDING_monotone_LIVE_terminal_latch_then_RELEASING_then_READY_finalization_then_EVENT_READY_structural_event
completion_index|pending_count_equals_set_bits_with_authenticated_EVENT_READY_or_EVENT_CONSUMING_only|LIVE_RELEASING_READY_FINALIZING_bits_excluded
completion_index|owner_completion_scan_word_bit_lexicographic_mod4096|max64_set_bits_per_activation|persist_after_each
completion_index|cause0_or_CAUSE_PUBLISHING1_leaves_RUNNING_SCHEDULED_WAITING|nonzero_cause_clear_flag_state_action
completion_index|CANCEL_TERMINAL_bridge_acquire_waiter_auth_kind_target_recheck|RUNNING_ARMING_or_PARKED_to_NOTIFIED_then_same_worker_generation_set_CANCEL_TERMINAL_PENDING
completion_index|SCHEDULED_QUEUED_set_CANCEL_TERMINAL_preserve_existing_ticket_waiter|CLAIMED_consumer_reload
completion_index|WAITING_reserve_DORMANT_ticket_credit_auth_PARKED_target_then_NOTIFIED_or_accept_NOTIFIED|same_generation_SCHEDULED_QUEUED_CANCEL_TERMINAL_one_TURN
completion_index|WAITING_change_retry_same_reservation_if_still_WAITING_else_rollback_reauth|ticket_loser_flags_only_unique_publisher_reload|no_waiter_behind_turn
completion_index|RUNNING_SCHEDULED_WAITING_RELEASING_leave|READY_requires_bit_cause_lease0_ticket_DORMANT_then_owner_claim|FINALIZING_leave|other_CORRUPT|CLAIMED_reload_closes_race
mapping|registry_offset=0|owner_offset=4096|scope_offset=1052928
mapping|membership_offset=43006208|completion_offset=43792640
mapping|zero_tail_offset=46152512|zero_tail_bytes=1216|total=46153728
limit|owners=4097|scopes_per_owner=32|scope_rows=131104|depth=32
limit|owner_tasks=4095|scope_direct_combined=4095|tree_descendants=4095
limit|scope_io=32|owner_reactor=8|owner_blocking=32|deadline_candidates=33
limit|event_quantum=64|scope_metadata_cleanup=134|owner_metadata_cleanup=140
limit|result_transfer_entries=256|result_transfer_bytes=8388608
limit|result_plans=4095|result_entry_visits=1048320|sealed_R0_bytes=422559744
limit|scope_productive_activations=4229|owner_productive_activations=4235
task_terminal|event_axis0=LIVE_TERMINAL_PUBLISHING_EVENT_READY_EVENT_CONSUMING
task_terminal|event_axis1=EVENT_OBSERVED_UNLINKING
task_terminal|result_axis0=EMPTY_BUILDING_RESULT_READY_TRANSFER_PREPARING_JOIN_CLAIMED
task_terminal|result_axis1=DROP_CLAIMED_CONSUMED
task_terminal|Task_stack_immutable_handoff_only|completion_remains_EMPTY
task_terminal|candidate_durable_Task_result_allocation|publisher_OR_before_RELEASING|RELEASING_final_payload_membership_owned_access
task_terminal|natural_RUNNING_worker_g_to_RELEASING_worker_g_max3_flag_losses|clear_WorkerLocal|one_cached_RELEASING_to_READY|post_READY_cached_wake_only
task_terminal|preentry_build_validate_candidate_cache_parent_close_cause_OR_bit_then_SCHEDULED_QUEUED_g_to_RELEASING_worker_g_plus1|max2_flag_losses|release_cell_credit|ticket_CLAIMED_tg_to_DORMANT_tg_plus1|ready_ticket_update|clear_WorkerLocal|one_cached_RELEASING_to_READY|post_READY_cached_wake_only
task_terminal|cause_winner_LIVE_cause0_CAUSE_PUBLISHING0_to_LIVE_selected_CAUSE_PUBLISHING1|finalizer_cannot_leave_LIVE
task_terminal|publisher_role_and_cause_winner_only_OR_roles|old_one_requires_cross_role_same_generation_witness|publisher_last_OR_before_RELEASING|cause_OR_before_lease_clear|no_bit_access_after_READY
task_terminal|exact_owner_full_auth_then_membership_LIVE_CAUSE_PUBLISHING0_to_TERMINAL_PUBLISHING|flag1_claims_nothing_leaves_READY_bit_for_postclear_wake
task_terminal|same_nosafepoint_READY_h_to_FINALIZING_owner_h_plus1|failure_fatal_no_membership_rollback|READY_never_max_generation
task_terminal|owned_region_TASK_OWNED_to_TASK_FINALIZING_before_completion_EMPTY_to_BUILDING
task_terminal|no_direct_RUNNING_or_SCHEDULED_to_READY_or_TASK_FINALIZING|no_help_migration_in_RELEASING|worker_death_before_or_after_READY_fatal_no_foreign_recovery
task_terminal|membership_LIVE_to_TERMINAL_PUBLISHING_before_lifecycle_FINALIZING_is_cancel_outcome_linearization
task_terminal|freeze_cause_mode_reservation_candidate_before_completion_BUILDING
task_terminal|TERMINAL_PUBLISHING_plus_EMPTY_legal|LIVE_plus_BUILDING_CORRUPT
task_terminal|after_membership_freeze_no_safe_point_allocation_fallible_or_rollback
task_terminal|lifecycle_CLOSED_after_EVENT_READY_and_RESULT_READY
task_terminal|exact_scope_owner_assigns_event_epochs_then_increments_pending_immediately_before_EVENT_READY|existing_bit_stays1
task_terminal|EVENT_CONSUMING_old_equals_fetch_and_not_bit_acq_rel|returned_old_bit1_only_clear_and_decrement_winner
task_terminal|foreign_terminal_producer_only_CAUSE_PUBLISHING_lease_Task_bit_existing_owner_wake|no_result_scope_lifecycle
task_terminal|foreign_publisher_never_reads_TaskJoinWaiter_or_releases_receipt
task_terminal|plain_scope_counts_owner_only_under_EVENT_CONSUMING
task_join_arm|bootstrap_all4096_generation1_bytes8_to127_zero|zero_CORRUPT|first_arm_generation2
task_join_arm|completion_wait_IDLE_to_ARMING_full_word_CAS_before_any_component_or_target_write|failed_CAS_writes_nothing
task_join_arm|current_generation1_to_UINT64_MAX_minus2_recoverable_timed_arm|current_MAX_minus1_nonterminal_timed_arm_wait_resource_exhausted_same_Task_before_ARMING
task_join_arm|UINT64_MAX_one_terminal_non_timeout_blocking_wait|MAX_nonterminal_or_same_Task_return_CORRUPT|post_READY_BUSY_BUDGET_never_rearm
task_join_arm|persistent_MAX_minus1_bound_current_Task_no_successor_reuse|retire_after_current_Task_teardown_and_obligations|generation_never_wrap_decrement_reuse
task_join_cleanup|wait_states_IDLE0_ARMING1_PARKED2_NOTIFIED3_TIMED_OUT4_CANCELED5_SNAPSHOTTING6_CLEARING7
task_join_cleanup|strong_fullword_ARMING_or_NOTIFIED_or_TIMED_OUT_or_CANCELED_to_CLEARING_CAS_sole_writer|PARKED_SNAPSHOTTING_forbidden|loser_no_write
task_join_cleanup|winner_normalize_exact_Actor_waiter_commit_outcome_clear_target_zero_bytes8_to127_release_CLEARING_to_IDLE_last|no_post_IDLE_write
task_join_cleanup|result_publisher_preserves_CLEARING|compatible_result_whitelist_EMPTY_to_BUILDING_to_RESULT_READY_only|max2_compatible_CAS_losses|max3_cleanup_CAS_attempts|skip_rollback_transfer_join_drop_third_loss_wait_epoch_or_reserved_change_CORRUPT|owner_death_fatal
deadline_owner|inactive_atomic_pair_then_release_desired_selector_armed_sequence|dirty_release_fetch_or|eventfd_only_zero_to_one
deadline_reactor|one_acq_rel_fetch_and_selected_max64_lowest_process_returned_old|never_unselected_or_CAS_spin|double_read_mismatch_re_set
deadline_reactor|selected_FIRED_BUILDING_READY_CLAIMED_CONSUMED_re_dirty|apply64_fire64_separate_due_first
deadline_reactor|after_quantum_or_eventfd_read_scan65_and_now_vs_heap_min|dirty_or_due_forbids_epoll|one_other_ready_class_max
deadline_reactor|sole_heap_reverse_index_timerfd_owner|TFD_TIMER_ABSTIME_once_per_quantum|read_exact8|only_stale_reprogram_EAGAIN
deadline_fire|EMPTY_BUILDING_READY_FIRED_ready_bit|returned_old_fetch_and_bit1_sole_notifier|exact_owner_READY_CLAIMED_rescan_first_cause
deadline_fire|delivery_exact_FIRED_READY_BOUND_or_QUIESCING_or_QUIESCE_ACK_QUIESCED|CONSUMED_ACK_never_delivery
deadline_ack|owner_CONSUMED_then_CONSUMED_ACK_next_minimum|reactor_clear_exact_FIRE_ACK_OUT_next_generation_EMPTY_or_RETIRED_before_apply
deadline_quiesce|BOUND_QUIESCING_reserved_final_disarm|reactor_zero_proof_CAS_QUIESCED_then_ACK_ready_final_writes
deadline_quiesce|ready_winner_clear_ACK_reauth_QUIESCED_clear_payload_then_UNBOUND_next_epoch_or_RETIRED|dirty_against_QUIESCED_CORRUPT
deadline_generation|request_MAX_final_disarm_only|completion_final_ACK_RETIRED|node_epoch_RETIRED_after_QUIESCED|coordinator_exhaustion_fatal
deadline_shutdown|keep_CPU_live_all4097_disarm_ACK_zero|bitmaps_heap0|sole_reactor_close_one_timerfd_before_join|failure_retains_mapping
task_event_consume|requires_bit1_and_result_READY_or_TRANSFER_or_CLAIMED_or_CONSUMED
task_event_consume|BUILDING_retry|other_pair_CORRUPT|event_never_republishes_for_close
task_result_transfer|zero_entry_skips_provider|nonzero_nested_only|max256_max8388608
task_result_transfer|output_capacity_alignment_nonalias_preflight_before_claim
task_result_transfer|envelopes_never_transfer_entries|inline_copy_then_envelope_drop
task_domain_close|union_DOMAIN_CLOSE_REQUESTED_to_DOMAIN_CLOSE_CLAIMED_sole_lease
task_domain_close|BUSY_or_DOMAIN_NOT_EMPTY_back_to_REQUESTED_and_yield
task_domain_close|OK_zero_authority_then_domain_scrub_union_EMPTY
task_domain_close|STALE_always_fatal70_no_second_call_after_OK|all_other_status_or_mixed_pair_fatal70
task_domain_close|Actor_Task_hint_TASK_RESULT|coordinator_hint_TASK_DOMAIN_CLOSE
task_domain_close|hints_ready_only|owner_scan64|no_new_queue|hint_never_individual_authority
task_domain_close|two_level_round_robin_owner_scope_cursor_then_scope_Task_cursor
task_domain_close|new_REQUESTED_sets_seen_before_hint|scan64_total_memberships_per_activation
task_domain_close|zero_seen_full_wrap_clears_hint|seen_wrap_retains_hint_for_next_proof
task_unlink|EVENT_OBSERVED_CONSUMED_union_EMPTY_domain_CLOSED_pair0
task_reuse|CLOSED_CONSUMED_membership_EMPTY_bit0_result_root0_union_EMPTY_domain_CLOSED_pair0
scope_io_binding|reserve_receipt_revalidate_BINDING_fill_link_BOUND_then_submit
scope_io_binding|pre_BOUND_failure_reverse|post_BOUND_submit_failure_fatal_retain
scope_io_binding|auxiliary_result_then_COMPLETION_READY_Kernel_bytes_only
scope_io_binding|CPU_CONSUMING_validate_receipt_publish_unlink_reverse_UNBINDING_FREE
scope_io_binding|descriptor_reuse_only_after_binding_FREE_or_RETIRED
wake_reason|TASK_EVENT=1|CHILD_SCOPE=2|SCOPE_IO=4|DEADLINE=8
wake_reason|CANCEL=16|TERMINAL=32|DEFERRED_USER_MAIL=64|DEFERRED_SYSTEM_MAIL=128
wake_reason|TASK_DOMAIN_CLOSE=256|coordinator_nonparkable_until_full_no_obligation_scan
compatibility|global_8192_scope_pool=false|scope_waiter=false|WAIT_SCOPE=false
compatibility|TaskScope_typed_E=false|detached_Task=false|scope_TLS=false
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=5a280c59ac5ec7b661a3c9c71570e7f0d4db86e04e2b2835272c64943c0e6731
payload_sha256=3a887690bf41c20123d46afec8f1dfdf10dc9885705dbbe63a28d6233d077c7d
-->

The canonical structured-scope physical-ABI SHA-256 is
3a887690bf41c20123d46afec8f1dfdf10dc9885705dbbe63a28d6233d077c7d.

TOBJ kind 26 `ACTOR_STRUCTURED_SCOPE` contains this exact structured-scope
physical digest. Kind 13 is the Actor/Task composite layout leaf. The complete
local runtime aggregate is owned separately by TD-005-I in
`actor_runtime_integrated_v1.md`; moving that authority out of this child
prevents a child-to-parent digest cycle.

## 17. Negative tests and evidence gates

Compiler negatives:

- scope or Task escape, erasure, wrong lifetime and owner substitution;
- use after finish, double finish and implicit subordinate destructor;
- detached spawn, implicit scope and `TaskScope<'scope,E>`;
- stale source, physical, TOBJ, cache, LTO or target-note digest.

Runtime/model negatives:

- first and last owner-major physical row plus every owner boundary and
  mixed-zero ref;
- row 33, 33rd owner scope, depth 33 and descendant 4,096;
- retained receipt versus close/reuse, 4,128th receipt, provisional rollback,
  ad-hoc pin attempt, stale parent, wrong self ref and retired reuse;
- duplicate terminal publisher and BUILDING before scheduler finalizer;
- cancel immediately before/after Task stack switch, early owner wake while the
  old worker is stalled, stall before/after WorkerLocal clear, any old-worker
  Task/composite/candidate access after READY, duplicate READY publisher/finalizer, direct
  RUNNING/SCHEDULED to TASK_FINALIZING, claimed terminal TURN on a non-owner
  worker, wrong owner generation/worker/scope receipt claiming READY, worker
  death before/after READY and after owner claim, state 11 on Actor or nonzero
  worker, and exhaustive CAS-boundary proof against two-worker execution;
- natural and pre-entry complete READY words at every flag/generation boundary,
  READY at max generation, missing owner-claim reserve, pre-entry candidate
  construction after READY, post-READY wake before ticket DORMANT, lifecycle
  FINALIZING before membership TERMINAL_PUBLISHING, claim with
  CAUSE_PUBLISHING set, or rollback to LIVE after lifecycle-CAS failure;
- cause publisher stalled before/after its lease CAS, Task-bit OR and lease
  clear while finalizer attempts EVENT_CONSUMING/UNLINKING; delayed bit OR after
  structural clear; duplicate cause producer writing the bit; finalizer leaving
  LIVE with CAUSE_PUBLISHING one; or producer death treated as recoverable;
- cause-ready completion scan of RUNNING, SCHEDULED+QUEUED and WAITING at every
  CAS/ticket/credit edge; WAITING stranded, second ticket, claimed consumer
  missing reload, reservation leak on CAS loss, foreign finalization or
  Task-self-poll substitution;
- cause-ready bridge racing matching ARMING/PARKED/NOTIFIED for every waiter
  kind and concurrent mailbox/Task/scope/deadline producers; unmatched target,
  duplicate notification, stable WAITING+ARMING, or waiter left behind a
  terminal TURN;
- stale membership publisher at the `2^52` boundary, full Task-generation
  substitution around a successful CAS, and owner bind at the `2^48` limit;
- first terminal event stores sequence one, never zero; final admitted batch
  near `UINT64_MAX` closes admission without wrapping;
- every event/result interleaving, including event-before-join and join-before-event;
- bit visible in LIVE/READY/FINALIZING before EVENT_READY/RESULT_READY, bitmap
  popcount substituted for event count, lost unconditional post-READY wake,
  result consumed with bit set, or a zero-old event clearer decrementing count;
- duplicate join, ARMING/PARKED timeout races and stale embedded-component
  generation; timed join at `UINT64_MAX-1` that writes bytes or fails to return
  typed `wait_resource_exhausted`; generation zero or first arm other than two;
  direct terminal-to-IDLE cleanup; cleanup from PARKED/SNAPSHOTTING; two
  cleanup writers; loser payload/target mutation; result publication dropping
  CLEARING; post-IDLE old-owner store; cleanup-owner death treated as
  recoverable; missing final blocking reserve; nonterminal state at
  `UINT64_MAX`; successor Task reuse at persistent `UINT64_MAX-1`;
  BUSY/BUDGET rearm or generation wrap/decrement/reuse;
- coordinator TASK_JOIN/TASK_SCOPE predicate substitution, MAILBOX kind,
  truncated full-u64 join generation, noncontiguous target interpretation,
  target clear without the CLEARING lease or any target/component write after
  the same wait-word generation returns IDLE;
- mailbox storm during TASK_JOIN/TASK_SCOPE and deadline at every waiter kind;
- transfer BUSY/BUDGET at every boundary with byte-identical rollback;
- 257 plan entries, duplicate/interior/self-envelope allocation, aliased output
  and 8 MiB plus one;
- event-first and join-first async close; REMOTE_PENDING, BUSY and
  DOMAIN_NOT_EMPTY across turns; two close claimers; stale close epoch;
- every close STALE_HANDLE, every other raw
  status, mixed-zero pair and an aggregate hint held by an unrelated Task;
- coordinator-spawned Task close pending across coordinator ARMING/PARKED,
  including the producer-before-arm and producer-after-park lost-wakeup cuts;
  source result returned while close is pending but slot/scope reuse blocked;
- Task close never republishes an event bit and never exposes raw domain or
  authority through handle, membership, waiter, ticket or result bytes;
- binding handle rows 1 and 33,024, stale links and generation exhaustion;
- auxiliary scope dereference, second waiter, second pool or second worker owner;
- selective bitmap clear with 65 bits, invalid final-word bit, FIRED overwrite
  and stale desired fire;
- dirty publication before/during/after selected `fetch_and`, selector toggles
  during double-read, unselected-bit loss, selected busy completion not re-dirtied,
  eventfd drain followed by epoll with backlog, ready returned-old loser reading
  events or notifying, completion overwrite, two owner claimers,
  heap/reverse-index mismatch, all 4,097 expiries under dirty churn in 65
  productive fire quanta, short/stale timerfd readiness;
- quiesce racing each fire/consume state, transient ACK used as ownership,
  reactor access after QUIESCED, dirty publication against QUIESCED, request
  final reserve misuse, final completion attempting EMPTY, node retirement
  before QUIESCED, generation substitution, and shutdown at every service cut;
- cleanup 134/135 and owner 140/141 with result-plan counters separate;
- shutdown with any live bit, binding, deadline event or mapping reference;
- Actor/Task arena double unmap and Memory teardown before structured unmap.

Evidence artifacts must contain canonical preimages, layout arithmetic, exact
old/new control words, generation tuples, schedule traces, bounded-turn and
result-plan counters, provider before/after ownership counters, authority
manifest digest and same-commit source digests. Producer booleans, prose review
or historical reports are insufficient.

Any producer, schema, ABI, layout, state graph, bound, toolchain or runtime
change invalidates all dependent Actor, Kernel, Memory, performance and release
evidence. Reuse requires byte-identical inputs and authority-manifest root.

## 18. Migration, compatibility and change control

The baseline unscoped Task API, global 8,192-row scope draft,
legacy terminal join predicate, per-scope I/O helper records, local-only cross-owner
refs and separate Task shutdown result are incompatible. Migration is a clean
rebuild of T4, TOBJ v8, cache/LTO, generated layouts and runtime objects. There
is no adapter because old objects cannot prove lifetime, ownership or wait
authority.

Changing a declaration, field, state, limit, publication order, transfer map,
wait kind, mapping byte count or dependency digest requires:

1. a successor autonomous decision record with at least three alternatives;
2. regenerated canonical preimages and dependent digests;
3. exact compatibility boundary and migration path;
4. negative model and runtime tests;
5. same-commit evidence with invalidation closure; and
6. two independent internal architecture reviews.

Residual risks are formal-model state coverage, compiler lifetime lowering,
deadline FIRED/ACK interleavings and shutdown evidence attribution. They are
implementation proof obligations, not open architecture questions.

No technical or architectural decision in this contract is delegated to the
user or implementation agent.
