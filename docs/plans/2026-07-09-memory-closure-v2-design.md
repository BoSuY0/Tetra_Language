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
