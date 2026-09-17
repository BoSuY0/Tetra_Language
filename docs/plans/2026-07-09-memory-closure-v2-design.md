# Tetra Linux x64 Memory Closure v2 — approved design

Date: 2026-07-09
Status: approved
Claimed target: Linux x64 only

## Goal

Replace the unfinished bump-only memory path with a deterministic, no-GC
system that bounds resident memory and connects source ownership to concrete
runtime reclamation. The implementation may break source and runtime ABI, but
must not use reference counting, a tracing collector, an external allocator,
or a silent compatibility heap.

## Language ownership contract

### Safe destruction

```tetra
drop(value)
```

`drop` accepts a semantically owned or runtime-owned value. It consumes the
source before cleanup, rejects borrowed/external/offset values, and recursively
cleans only initialized leaves. Generated glue is exactly once, `nothrow`,
`noalloc`, and `noblock`.

Legacy `free(island)` is removed with a migration diagnostic to
`drop(island)`. Raw allocation release is tokenized and unsafe:

```tetra
unsafe:
    let allocation = core.adopt_raw(base, layout, allocator, mem)
    core.free_raw(consume allocation, mem)
```

`free_raw` accepts only opaque `raw.Allocation`. Safe public
`core.alloc_bytes() -> ptr` is removed.

### Aggregate ownership

Whole-value consume marks every owned leaf consumed. A leaf may be
reinitialized and used again, but the aggregate remains unavailable until all
leaves are initialized. Branch-dependent state uses hidden drop bits.

A partial aggregate cannot escape through return, throw, global storage,
actor send, or task spawn. Cleanup walks initialized leaves in reverse drop
order and diagnostics sort descendant paths deterministically.

User-defined `deinit` is reserved and receives a stable unsupported diagnostic.

## Actor API v2

```tetra
pub struct ActorRef<M>:
    raw: actor

pub enum SendStatus:
    case sent
    case mailbox_full
    case message_too_large(Int)
    case target_exited
    case invalid
    case stale
    case protocol_mismatch
    case resource_exhausted
    case runtime_error(Int)

pub struct SendResult<M>:
    status: SendStatus
    returned: M?

core.send_typed<M>(
    target: ActorRef<M>,
    message: consume M
) -> SendResult<M>
```

The invariant is strict:

- `sent` if and only if `returned == none`;
- every failure returns `some(original_message)`.

The source variable is consumed on all paths. Ignoring a failure result invokes
normal drop glue on the returned payload.

## Task API v2

```tetra
pub struct Task<E>:
    raw: task.i32

pub struct TaskPayloadSpawnResult<P, E>:
    status: SpawnStatus
    task: Task<E>?
    returned: P?

pub struct TaskResult<E>:
    terminal: TaskTerminal
    value: Int
    error: E?
```

Spawn success transfers payload ownership to the task. Pre-commit failure
returns the exact original payload. Blocking join consumes the handle. Timed
join returns either a terminal result or a still-owned handle. Success, error,
cancel, and shutdown close cleanup frames, payloads, and the task region before
publishing terminal state.

## Compiler memory contract

`ReleaseDescriptorV1` is target-neutral and contains:

- a stable digest ID;
- ownership class and layout shape;
- composite or leaf cleanup action;
- children in reverse drop order;
- enum, optional, and drop-flag guards;
- `EarlyReleaseSafe`.

`ReleaseBindingV1` connects a concrete value to its descriptor, drop state, and
allocation plan. The contract flows through:

```text
semantics -> .t4i -> PLIR v2 -> memoryfacts -> allocplan
-> lowering ReleasePlan -> IR drop/release -> runtime
```

Owned heap values carry a hidden token:

```text
span_or_extent_epoch:u32 | allocation_generation:u32
```

Borrowed, external, and unknown pointers do not receive a token. Old
interfaces, objects, caches, or runtime overrides without matching ABI and
descriptor digests are rejected.

Cleanup lowering traverses all owned leaves. There is no single-return-slot
heuristic and no inference that `consume ptr` implies Linux mmap ownership.
`TaskRegion` and `RequestRegion` are real storage classes.
`ActorMoveRegion` is a transfer kind over real backing storage, not storage.

Last-use cleanup is optional optimization and requires
`EarlyReleaseSafe=true`; correctness never depends on it.

## Central Linux memory runtime

One lazy-linked `__memrt` replaces module-local bump state. The existing v1
backend symbols become executable:

```text
__tetra_memory_reserve_v1
__tetra_memory_commit_v1
__tetra_memory_decommit_v1
__tetra_memory_release_v1
__tetra_memory_trim_v1
__tetra_memory_footprint_v1
```

The v2 ABI adds runtime init/shutdown, worker attach/detach, allocate,
begin/finish drop, domain open/move/close, and telemetry snapshot. A program
that requires no heap does not link `__memrt`.

### Frozen v2 symbol ABI

All arguments and results are 64-bit SysV slots. The first result in `RAX` is
the packed `detail:u32 | status:u32`; a second result uses `RDX`.

| Symbol | Params/results | Frozen purpose |
| --- | --- | --- |
| `__tetra_memory_init_v2` | `0/2` | init and process-domain handle |
| `__tetra_memory_shutdown_v2` | `0/1` | graceful final drain and shutdown |
| `__tetra_memory_worker_attach_v2` | `5/2` | main/prepare/activate TLS modes |
| `__tetra_memory_worker_detach_v2` | `2/1` | current or prepared-worker detach |
| `__tetra_memory_allocate_v2` | `5/1` | heap allocation into a 24-byte result |
| `__tetra_memory_drop_begin_v2` | `3/1` | validated `LIVE -> DROPPING` |
| `__tetra_memory_drop_finish_v2` | `3/1` | local free or remote-pending finish |
| `__tetra_memory_domain_open_v2` | `5/2` | open domain and return its handle |
| `__tetra_memory_domain_move_v2` | `6/1` | atomic batch ownership move |
| `__tetra_memory_domain_close_v2` | `1/1` | drain and close an empty domain |
| `__tetra_memory_trim_v2` | `0/1` | quiesce, drain, and unmap caches |
| `__tetra_memory_telemetry_snapshot_v2` | `3/2` | `tetra.runtime.memory.v3` snapshot |

The full v2 provider is the ordered six v1 symbols followed by these twelve
symbols. Its current executable v2 aggregate digest is
`cdd90cb410d16996728d8c55233e08aa44b4f501c3a59cb34c516bb1f3754dce`.
Per-symbol digests bind name, slots, target, module, and the declared executable
contract.

The worker-attach contract includes the fixed fatal diagnostic
`MEMRT2009 worker_tls_fs_restore_failure` for failed FS restoration after
ACTIVE publication. This supersedes the earlier aggregate digest
`12ce4a16fba04c57d037180fd62ed9d9ece88d1762c900bfac30149c0113aa10`.
It does not select the distinct Memory v1 successor lifecycle or ABI.

Allocation and move records are each 24 bytes with three 64-bit fields. Tokens
and domain handles use nonzero `epoch:u32 | generation_or_index:u32`; wrap
retires the corresponding slot rather than aliasing an old identity. Allocation
alignment is a power of two from 1 through 16. The exact 45-class table and
every transition are part of the runtime ABI contract. `MaxInt64-15` is the
largest accepted request; `MaxInt64-14` and larger requests fail with
`SIZE_OVERFLOW`.

Domain kind and domain owner kind are separate wire enums. Owner kinds are
exactly `0 invalid`, `1 process`, `2 task`, `3 actor`, `4 request`, `5 island`,
and `6 runtime`. A domain budget of `MaxUint64` is the only unlimited sentinel;
zero remains a zero-byte budget.

Fatal memory validation writes exactly
`tetra: fatal memory MEMRT2xxx <stable_slug>\n` through a raw write to file
descriptor 2 and then calls `exit_group(70)`. Packet 1 freezes that contract but
does not claim the provider emits it until the executable runtime packet lands.

### Frozen telemetry v3 wire

`tetra.runtime.memory.v3` is canonical little-endian data. Packet 1 provides
decoders and structural validation only; it does not claim that runtime counters
are emitted. Its full wire-schema digest is
`7062af894dc7433d462853c862431af6655e3d7482e21a3182fa7bead24674cb`;
that digest is part of the telemetry symbol contract and full-provider digest.
Records are tightly packed in directory order.

```text
header, 96 bytes
0   magic[8] = 54 45 54 4d 45 4d 33 00 (hex)
8   version:u16 = 3
10  header_bytes:u16 = 96
12  endian:u8 = 1 (little)
13  pointer_bytes:u8 = 8
14  directory_entry_bytes:u16 = 40
16  total_bytes:u64
24  snapshot_sequence:u64
32  directory_offset:u64 = 96
40  directory_count:u32
44  counter_record_bytes:u16 = 16
46  flags:u16 = 0
48  counter_record_count:u64
56  full_provider_digest[32]
88  reserved:u64 = 0

directory entry, 40 bytes
0   scope_kind:u16; 1 process, 2 shard, 3 domain, 4 class
2   flags:u16 = 0
4   reserved:u32 = 0
8   scope_id:u64
16  parent_scope_id:u64
24  records_offset:u64
32  record_count:u32
36  record_bytes:u16 = 16
38  reserved:u16 = 0

counter record, 16 bytes
0   counter_id:u32
4   flags:u32 = 0
8   value:u64
```

Directory entries are strictly ordered by `(scope_kind, scope_id)`; duplicate
or non-monotonic identities are invalid. Process uses the process-root domain
handle with parent zero. Shard IDs are nonzero and have the process root as
parent. Domain IDs are valid handles distinct from the process root; a domain
parent is either the process root or another domain present in the same
non-sparse snapshot. The resulting domain-parent graph must be an acyclic
forest in which every chain terminates at the process root. Class IDs `0..44`
name the 45 span size classes and ID `45` names direct extents; class parent is
the process root. Thus class ID zero is valid, while zero shard/domain IDs are
not.

Counter IDs are stable and ordered:

```text
1 requested_bytes             2 usable_bytes
3 live_bytes                  4 peak_live_bytes
5 live_allocations            6 alloc_success
7 free_complete               8 local_free
9 remote_enqueue             10 remote_drain
11 remote_pending            12 reuse
13 reserved_bytes            14 committed_bytes
15 decommitted_bytes         16 released_bytes
17 committed_empty_bytes     18 decommitted_cache_bytes
19 drop_begin                20 drop_complete
21 drop_fatal                22 queue_depth
23 worker_count              24 allocator_mode
25 actor_moved_bytes         26 actor_copied_bytes
27 actor_logical_payload_bytes
28 task_moved_bytes
29 task_copied_bytes         30 task_logical_payload_bytes
```

## Worker-sharded span heap

### Layout

- Alignment: 16 bytes.
- Up to 4 KiB: 64 KiB spans.
- Above 4 KiB through 32 KiB: 256 KiB spans.
- Above 32 KiB: direct mappings.
- Size classes: four uniform classes per doubling from 16 through 32768.
- Metadata is outside payload memory.

Block states are `FREE`, `LIVE`, `DROPPING`, and `REMOTE_PENDING`. A sparse
three-level page map validates an address before metadata access. Foreign,
double, stale, epoch-mismatched, or generation-mismatched release ends in a
stable fatal memory diagnostic.

### Worker TLS

```text
fs:0  self
fs:8  allocator shard
fs:16 worker ID
fs:24 current domain
fs:32 scheduler
fs:40 telemetry stripe
```

The main worker uses `arch_prctl`; native workers use
`clone(... CLONE_SETTLS ...)`.

### Remote free

Each shard has eight lanes plus a large-extent lane. Lanes use a futex mutex
and intrusive batch list, without a Treiber stack or `cmpxchg16b` dependency.
Drain occurs on local miss, yield/idle, depth 64, domain close, trim, and
shutdown.

## Decommit-first reclamation

An empty span has zero resident-empty budget and synchronously receives
`MADV_DONTNEED` plus `PROT_NONE`.

- Decommitted virtual cache: at most 8 MiB per shard and two spans per class.
- Large cache: at most 32 MiB or 16 extents.
- Larger mappings are unmapped immediately.

Trim drains remote queues, quiesces workers, unmaps all caches, and clears page
map entries. There is no resident warm cache, background scavenger, GC, or
legacy fallback.

## Regions and islands

- Function temp storage is a real multi-allocation arena.
- Production request wrappers open and close request regions on success,
  error, and disconnect.
- Each task has a hidden lazy arena closed on success, error, and cancel.
- Island reset decommits data pages; `drop(island)` unmaps the mapping.
- Nontrivial arena ownership records compiler-generated LIFO cleanup actions.
- Trivial allocations may bulk reset without a log.
- Escaping values are never planned into temporary arenas.

## Transactional actor/task ownership

```text
prepare -> fill -> commit
           \-> abort
```

Prepare validates target generation/state, capacity, digest, and budget, and
reserves the slot or node. Fill writes payload slots plus immutable drop-plan
ID. Commit atomically makes a message visible or a task runnable; only commit
changes the memory-domain owner. Abort returns the exact original payload.

Pending messages/results carry ownership mask, contract ID, epoch, and logical
bytes. Exit, cancellation, kill, and shutdown drop pending payloads exactly
once. Receive moves cleanup responsibility into the receiver frame. Hard task
kill stays unavailable until a complete cleanup unwind exists.

Moving a payload changes domain ownership, not backing storage class.

## Telemetry and invariants

`tetra.runtime.memory.v3` exposes process, shard, domain, and class counters for
requested/usable/live/peak bytes; allocation/free/remote/reuse operations;
reserve/commit/decommit/release; drop lifecycle; queue depth; worker count;
allocator mode; and actor/task moved/copied/logical payload bytes.

Required equalities:

```text
alloc_success = free_complete + live_allocations
remote_enqueue = remote_drain + remote_pending
domain_close => domain_live_blocks == 0
released_bytes = successful munmap only
```

## Release claim

Completion requires executed same-commit evidence, a clean checkout, all
correctness/release gates, bounded RSS, and the approved performance budget:
median macro geomean at most 1.10 times baseline and no Tier-1 row above 1.15.
