# Actors Runtime v1

> Some scripts that this document names left the repository with the reference compiler.
> See the [list and the present checks](../policy/reference_names.md).

Actors are an isolation + message-passing concurrency model built on top of Tetra’s existing
foundations: Islands (region memory), and the explicit safe/unsafe boundary.

This document specifies the actor runtime and language surface included in the v1 profile.

## Supported Targets

Actors are supported on x64 targets:

- `linux-x64`
- `macos-x64`
- `windows-x64`

**Build vs run:** the toolchain can always _build_ these targets, but executing produced binaries is
only supported when `host == target` (for example, `windows-x64` binaries are run only on Windows
hosts).

The scoped production foundation claim below is narrower than the build matrix: it is Linux-x64
actor/task runtime foundation evidence. It excludes production support for Windows and macOS
and distributed execution outside Linux.

## Goals

- Provide a simple concurrency story without GC or shared mutable state.
- Keep the user-facing API safe by default.
- Make the implementation small and auditable.

## Non-goals

- Broad zero-copy message passing of arbitrary region-backed data.
- Arbitrary generic actor mailboxes or reference-carrying typed messages.
- Shared mutable actor state across OS threads.

## Model

- An **actor** is an isolated unit of execution with a **mailbox** (FIFO queue).
- Actors run under a **single-thread cooperative scheduler**.
- An actor can:
  - spawn new actors,
  - send messages,
  - receive messages (blocking, but implemented cooperatively).

## Types

- `actor` — an opaque handle identifying an actor (current profile: small integer handle).

## Actor Declarations (Current Subset)

Actor declarations are supported in the current language surface:

```tetra
actor Counter:
    var count: Int = 0
    val step: UInt8 = 1
    const boost: UInt16 = 2
    var err: task.error = 0

    func run() -> Int:
        count = count + step
        return count + boost + err
```

Current actor-state field constraints:

- field declarations may use `var`, `val`, or `const`;
- supported scalar field types are `Int`, `Bool`, `UInt8`, `UInt16`, and `task.error`;
- field initializers are required and must be compile-time constants;
- each actor supports at most 8 state slots; the checker rejects actor declarations that exceed this
  budget before lowering or runtime execution;
- pointer/resource/aggregate actor-state field types are rejected by the current actor-state field
  contract.

## Core Builtins

All actor builtins are **safe** (do not require `unsafe`), but functions that call actor builtins or
actor-using helpers must declare `uses actors`.

### `core.spawn(name: str) -> actor`

Spawns a new actor that executes the function named by `name`.

Current constraints:

- `name` must be a string literal known at compile time.
- The target function must exist and have the shape `func <name>() -> Int`.
- The target must be synchronous, non-throwing, and must not touch mutable global state.
- x64 targets are supported for v1.

### `core.send(to: actor, v: i32) -> i32`

Appends a message `(sender=self, value=v)` to `to`’s mailbox.

Returns `v` (current convenience).

### `core.recv() -> i32`

Receives a message from the current actor’s mailbox.

If the mailbox is empty, the actor **blocks** and yields to the scheduler until a message arrives.

### `core.sender() -> actor`

Returns the sender of the most recently received message in the current actor.

Valid only after a successful `core.recv()` (current profile: unspecified value otherwise).

### `core.self() -> actor`

Returns the handle of the current actor.

## Lifecycle Matrix

The current built-in x64 actor runtime has a narrow lifecycle model:

- `ready`: the actor is runnable.
- `blocked`: the actor is waiting in `core.recv()`, `core.recv_until(...)`, or
  `core.recv_msg_until(...)`.
- `sleeping`: the actor is waiting for a runtime timer.
- `waiting`: the actor is waiting on a task join.
- `done`: the actor function returned; the runtime does not schedule that actor again. Zero and
  nonzero actor entry returns become the same user-visible `done` state.

When the actor table is full, `core.spawn(...)` returns the raw invalid handle value `-1`; later
local sends to that handle return checked failure `-3`. Once an actor reaches `done`, later local
legacy, tagged, or typed sends to that actor return checked failure `-4` before allocating a message
node. A message already queued in another actor's mailbox remains receivable after the sender is
done, and `core.sender()` for that receive may name a done actor. Pending mailbox entries are
drained into the runtime message-pool free list when the actor reaches `done`; they are not
delivered after completion. This is a bounded local completion state, not a shutdown API. Other
blocked, sleeping, or waiting actors continue according to ordinary message, timer, and task-wait
readiness rules when one actor exits. In particular, nonzero actor entry returns become the same
user-visible `done` state as zero returns: later local sends return `-4`, and there is no separate
actor failure channel.
In one line: message already queued in another actor's mailbox remains receivable after the sender
is done.
In one line: Pending mailbox entries are drained into the runtime message-pool free list when the
actor reaches `done`; they are not delivered after completion.

The raw core lifecycle ABI exposes `core.actor_status`,
`core.actor_status_raw`, `core.actor_wait`, `core.actor_wait_until`,
`core.actor_stop`, `core.actor_exit_reason`, `core.actor_link`,
`core.actor_unlink`, `core.actor_monitor`, `core.actor_demonitor`, and
`core.actor_set_trap_exit`. `core.actor_status_raw` returns the runtime-owned
`actor.status_result_raw` bridge with `status_code` and `result` slots so
`lib.core.actors.status` can distinguish `ok`, `invalid`, and `stale` without
treating invalid actor refs as enum values. User code should prefer the stable
`lib.core.actors` wrappers: `ActorStatus`, `StatusResult`, `WaitResult`,
`StopResult`, `LinkResult`, `MonitorResult`, `status`, `wait`, `wait_until`,
`stop`, `link`, `unlink`, `monitor`, `demonitor`, and `set_trap_exit`.
Current Linux-x64 evidence covers local lifecycle status observations,
wait/wait-until done and timeout results, invalid/stale wait refs mapping to
public `dead` status plus `WaitResult.invalid` / `WaitResult.stale` taxonomy,
`StatusResult.invalid` and `StatusResult.stale` for local actor status queries,
invalid/stale preflight taxonomy for `StopResult`,
`LinkResult`, and `MonitorResult`, local stop requests, bounded link/unlink propagation,
monitor/demonitor
cleanup, and trap-exit toggling. These wrappers do not provide remote lifecycle
or OTP compatibility. The sealed local supervisor runtime below owns restart
semantics.
An active monitor holds one message row, and its last event uses the same row.
The number of monitors of one actor and of the whole program has no limit. If no
memory is left, `monitor` returns `MonitorResult.resource_exhausted` and creates
no monitor. Receiving an event gives its row back. `demonitor(reference, true)`
also removes the event that the monitor has already queued.
In one line: local lifecycle wrappers now exist, and local restart ownership is
defined by the separate sealed supervisor contract.

### TD-005-RS relation ABI

The generated Linux-x64 relation ABI (`runtimeabi`) binds physical digest
`2f6799bd477f351a531f97122f9869141313a87db690dd0ed9e73e201cf7aee4`.
The generated schema is
`docs/contracts/actors/system-message-schema.v1.json`.
The package `actorsrt` implements the bounded relation
control model. It uses full-word CAS transitions, symmetric link claims,
ordered admission, prepublication credits, exact-handle index removal, and a
private sequence ring. The completion-owner model also binds exact node-watch
tables, route heads, NODE_DOWN fanout, and suppression. Generated interface
blocks bind the same physical and source-API digests. EXIT, DOWN, and NODE_DOWN
are runtime-owned events. An internal terminal intent never crosses the source
boundary. Suppression changes only the exact queued credit; it never deletes an
arbitrary ring cell.

TD-005-D remains the owner of authenticated remote monitor and node-watch
production.

### TD-005-RS local supervisor runtime

The generated schema of the supervisor factory ABI is
`docs/contracts/actors/supervisor-factory-registry.v1.json`.
Factories use dense IDs `0x1000..0x1fff` after unsigned key-digest sorting.
Generated init and drop switches use direct rel32 calls only. Immutable config
and specification bytes stay in RData.

Runtime handle 5 owns the supervisor-factory subsystem under the process pair
with a 512 MiB budget. Child state stays in its own process-child Memory
domain. The runtime validates the exact ActorRef, monitor handle, and immutable
incarnation before it consumes a DOWN event. Stale events cannot mutate child
rows or restart bitmaps. `ONE_FOR_ONE` restarts the failed ordinal;
`REST_FOR_ONE` restarts its nonretired suffix. Stops run high-to-low and starts
run low-to-high.

The restart ring allows five committed replacement starts in a half-open
ten-second window. The sixth escalates before construction. Backoff is the
authenticated deterministic 100..5,000ms schedule. Each published child has
exactly 5,000ms to close after shutdown intent. Deadline failure publishes the
fixed diagnostic and exits with status 70. Live storage remains pinned; force
reclamation and false readiness are forbidden.

## Scheduling semantics

- In a standalone Linux x64 builtin image, the first child actor can start a pool of OS workers.
  The pool grows with actor demand up to the available CPU count and a limit of 64 workers.
  Use `--actor-workers` to set a lower limit, including the primary worker.
- Tetra code queues fresh actors by worker. The local worker takes the oldest entry. An idle
  worker can take a fresh actor from the other end of a peer's queue. While the pool has a
  worker without actors, only that worker takes fresh ones. A worker with a waiting actor stays
  free for it, because the new actor could block the thread. After an actor starts,
  its saved stack and worker-local state stay on that worker. The scheduler alternates fresh
  and resumed actors when both queues contain work.
- A busy worker never delays an event of another worker. An idle worker sleeps until the next
  deadline of its own actors, and it also watches their descriptors. One idle worker watches the
  relay of a connected node for all actors. If it takes a turn, another idle worker takes over at
  once. An idle worker without a deadline does not wake up on its own, except once for the rule
  below.
- A deep call leaves pages of the stack below the frames that wait. If the program has no work for
  100 ms, these pages of all stacks that had a turn go back to the system, once for each such
  pause. This holds on Linux x64 and x86 with the builtin runtime. Under load nothing goes back.
- Cooperative: actors yield only when:
  - explicitly calling `core.yield()`,
  - entering a direct `await` or parking in `core.wait_fd()` on Linux x64,
  - blocked in `core.recv()`, `core.recv_until(deadline)`, or `core.recv_msg_until(deadline)`,
  - waiting in `core.task_join_i32()`, `core.task_join_result_i32()`,
    `core.task_join_until_i32(task, deadline)`, or `core.select2_i32(task, deadline)`,
  - sleeping in `core.sleep_ms()` or `core.sleep_until(deadline)`,
  - finished execution.
- Deterministic-clock, host-bound, dynamic, and explicit owned-mailbox images use one worker.
  The single-worker policy selects runnable actors in round-robin order.
- If no actor is ready but one or more actors have timed sleep, receive, or join deadlines, the
  Linux builtin runtime waits for the earliest one and wakes the due actors. A program with one
  worker has one thread. In a standalone static image, a signal handler of the runtime ends the
  program at SIGINT and SIGTERM with status 130 or 143, also if an actor never yields. Use
  `--deterministic-clock` with `tetra build` or `tetra run` to advance a virtual clock
  instead. Tests that check exact logical deadlines use this option.
- On the standalone Linux reactor (x64 or x86), the primary actor can call `core.shutdown_fd(cap)`
  once to opt into graceful shutdown. The runtime still owns both signals.
  The first SIGINT or SIGTERM makes the returned nonblocking eventfd readable. Its counter
  is the signal number. The caller owns that descriptor. Close it after removing its watch.
  A second signal exits immediately. A second subscription returns -16. The subscription
  belongs to its process: a signal of a forked child ends the child. An unrelated program
  retains the default behavior. `core.live_tasks(cap)` counts live scheduler slots including
  the primary actor. Both calls require `cap.io` and `uses io, runtime`. System linking and
  logical clocks cannot select this reactor.
- Current executable tests check overlapping actor turns on distinct Linux thread IDs, bounded
  cooperative progress, real clock delays, and deterministic deadline order. An actor must yield
  before another actor can use the same worker.
- A deadline or a sleep limits only the caller's own wait. It never promises that another actor
  gets a turn within this time. With the real clock the operating system can start a worker
  thread late, so a wait for 5 ms can time out before a ready actor ran at all. To depend on
  another actor, wait for the event itself: a message, `core.actor_wait()` or a task join. With
  `--deterministic-clock` time stands still while an actor is ready, so a deadline expires only
  after every ready actor had its turn. A message that comes after a timeout stays in the mailbox.
- `core.send()` wakes actors blocked in `core.recv()`; sleeping actors wake only through their
  deadline or task-group cancellation.
- In a standalone Linux or macOS x64 builtin image, `lib.core.net.wait_ready(fd, interests,
  deadline, cap)` parks the actor until `epoll` or `kqueue` reports I/O. Set `interests` to `1`
  for read, `4` for write, or `5` for both. The descriptor must be nonblocking. Keep it open
  until the call returns. The deadline uses the monotonic actor clock. Use `-1` to wait without
  a deadline. The result includes readiness bits: read (`1`), write (`4`), error (`8`), and
  hangup (`16`). System errors return negative error numbers for the target. A timeout returns
  `-110`. Cancellation returns `-125`.
- In a standalone Linux or macOS x64 builtin image, `await f(args)` suspends the calling actor
  before it enters `f`. On resume, the call uses the same actor stack and preserves the usual
  argument and result layout. If `f` waits for I/O, another actor can use that worker. A direct
  `await` does not start a separate task. The compiler still rejects suspension with live release
  authority that needs a task scope.
- `core.task_scope_open(deadline)` opens one `TaskScope` for the current actor. Use `-1` for no
  deadline or pass a deadline from `core.deadline_ms()`. A task in that scope can open its own
  scope. An ancestor's cancellation or deadline also applies to its descendants.
- `core.start_async(scope, f(args))` starts a separate task and returns `Future<T>`. The compiler
  copies sendable value arguments to a nonthrowing task. On Linux, a worker can steal the task
  before it starts. macOS runs the reactor and the scheduler on one thread.
  `await future` returns `FutureResult<T>`: `ready(value)`, `canceled`, `timed_out`, or
  `unavailable`. A refused start or a stale handle returns `unavailable`. The same actor can
  await a ready future again while its scope is open.
  On Linux x64, eligible scalar tasks use a compact frame and share the worker stack. At a
  yield, the compiler stores only values needed after the yield. Tasks with blocking calls or
  Actor-local state keep their own stacks. A fixed array can store future tickets; it does
  not extend their lifetime. Each wait still checks the owner and scope.
- `core.select(first, second, ...)` parks the actor and returns the zero-based index of a future
  that can complete its wait. If several can complete together, it returns the lowest index.
  Use `await` on that future to get its result. `core.join_all(first, second, ...)` waits for all
  its futures and returns a tuple of results in argument order. Start the tasks before joining.
- `core.task_scope_cancel(scope)` requests cooperative cancellation. A task can check
  `core.task_is_canceled()`. Cancellation wakes a task from sleep or an I/O readiness wait.
  `core.task_scope_close(scope)` waits for its children to exit and releases their result
  storage. When an owner exits or stops, the runtime cancels and drains its open scope.
  An actor cannot await a future from another actor's scope.

On the self-hosted Linux x64 scheduler, each open scope retains its completed results.
Close short child scopes promptly. Closing one returns its slots without waiting for unrelated
scopes. The scheduler admits at most 128 scopes and 131072 jobs (queued, executing or retained)
at once. Wide argument and result packets share a 64 MiB limit, charged in 4 KiB pages.
Excess starts return unavailable. Runners claim jobs in FIFO order and offer a scheduler turn
after 64 calls. A call still has to cooperate. Canceling a scope also interrupts its child scopes.

The native Linux x64 reactor stores admitted timers in 64-bit monotonic milliseconds. Public
`Int` timestamps wrap every 2147483646 ms. Use `core.timer_ready` or a timed wait, not a signed
comparison of public timestamps. Use `core.deadline_ms` for delays up to 1073741821 ms and
consume the deadline within half a cycle. Larger requests saturate to 2147483646 (end of
cycle). For long relative sleeps use `core.sleep_ms`, which takes the full positive Int range.
Zero remains immediate. Where supported, -1 still means no deadline. The deterministic clock
does not wrap.

To test a wrap with real descriptor waits, use `build --clock-offset-ms N`.
This adds N elapsed milliseconds at startup to a standalone Linux x64 reactor.
It still samples the monotonic clock and does not change the OS clock. The default
offset is zero. Use one to ten decimal digits. A nonzero offset is incompatible
with the deterministic clock.

- Task-group cancellation has a scoped cooperative wake matrix: `core.recv_until(deadline)` returns
  `actor.recv_result_i32 { value: 0, error: 1 }`; `core.recv_msg_until(deadline)` returns
  `actor.recv_msg_result { value: 0, tag: 0, error: 1 }`; `core.task_join_result_i32(task)`,
  `core.task_join_until_i32(task, deadline)`, and `core.select2_i32(task, deadline)` return
  `task.result_i32 { value: 0, error: 1 }` when a task-group cancellation is observed while the
  caller is already waiting. Raw `core.task_join_i32(task)` has no error field, so its cancellation
  wake is exposed as raw value `0`; use the result or timed join APIs when code needs a checked
  cancellation status. Cancellation changes nothing for an actor that was stopped or has already
  returned: it keeps its exit reason, also while its last futures end. Non-timed actor receives such
  as `core.recv()` and `core.recv_msg()` do not expose a cancellation result in the current profile;
  they remain message-oriented blocking APIs. This is not full actor supervision or a full
  structured-concurrency model for every blocking API.
- Successful `core.task_join_i32(task)`, `core.task_join_result_i32(task)`,
  `core.task_join_until_i32(task, deadline)`, and typed task joins consume the completed task result
  and then mark the target actor slot `reclaimable`. This lets sequential task lifetimes exceed the
  configured actor limit after each result is joined. `core.task_poll_i32(task)` is
  non-consuming: it treats `done`/`reclaimable` task actors as terminal readiness but does not
  reclaim
  a completed task actor slot by itself. `core.task_group_close(group)` treats joined
  `reclaimable` task actors as terminal for group-close completion, matching already-`done` group
  actors.
- Successful typed task joins copy or return the target actor's typed result payload and then clear
  that target actor's task result count and result slots before marking the target actor slot
  `reclaimable`. Staged typed joins may still stage the copied payload in the current actor until
  the
  caller reads it through the generated result getters; each generated getter clears the current
  actor's staged slot after reading it.
- Task join, timed join, poll, and typed task join observers treat both `done` and waited
  `reclaimable` target actor slots as terminal result states. This is observer readiness for already
  completed task actors, not a production mailbox payload-destructor ABI or a claim that
  non-consuming
  poll drops payloads or reclaims task slots.

### Actors and tasks that end early

`core.actor_stop(peer, reason)`, the exit of a linked actor and the cancellation of a task that
waits in `core.recv_typed` end their target from inside. The target wakes at its wait, or stops at
its next one. Each function on its stack then runs its `defer` blocks and releases what it holds,
destructors included, as after an error that nobody catches. No `catch` runs.

- An actor that computes goes on until its next wait. `core.yield()` is a wait.
- A `defer` block can still wait. A stop that comes during a `defer` block takes effect behind it.
- The cleanups end before anybody learns of the end: monitors, links and `core.actor_wait` come
  after them. There is no time limit. `lib.core.actors.supervisor` has `shutdown_ms` for that.
- A second stop changes nothing: the first reason stays. An actor that had no turn yet ends at once.
- The join of a task that was canceled in `core.recv_typed` reports the cancellation.
- Mail of another type ends only its receiver and prints a line with the expected type to stderr.
  An actor then has the exit reason 70, and the join of a task reports a cancellation. The program
  ends with status 70 only if its main actor or a `defer` block receives such mail.

### macOS reactor validation

The native `kqueue` test is **external CI pending**. Use `runs-on: macos-15-intel`
from the [GitHub-hosted runner list][github-runners].
From the checkout on that runner, run:

```bash
mkdir -p .cache
cache="$(mktemp -d "$PWD/.cache/kqueue.XXXXXXXX")"
mkdir "$cache/build" "$cache/gotmp" "$cache/tmp"
```

Cross-compilation and the Mach-O and call ABI checks can run on Linux x64.

[github-runners]: https://docs.github.com/en/actions/reference/runners/github-hosted-runners

## Message Model

Current messages are `i32` values plus an implicit sender handle. Tagged messages are available
through `core.send_msg(to, value, tag)` and `core.recv_msg()`, which returns
`actor.msg { value, tag }`. Timed receive is available through `core.recv_until(deadline)`, which
returns `actor.recv_result_i32 { value, error }` and uses error `2` for timeout. Nonblocking receive
is available through `core.recv_poll()` with the same result shape and timeout code. Tagged timed
receive is available through `core.recv_msg_until(deadline)`, which returns
`actor.recv_msg_result { value, tag, error }`.

Typed actor messages are supported as an enum-only current profile:

- `core.send_typed(to, msg)` sends an enum message value to another actor and returns `i32`.
- `core.recv_typed<MessageEnum>()` receives the next typed enum message from the current actor
  mailbox.
- `send_typed` does not take explicit type arguments; `recv_typed` requires exactly one explicit
  enum type argument.
- The message type must be an enum. The enum payload is limited to value-only data that the checker
  can lower into actor message slots: current scalar payloads such as `Int`, `Bool`, and `UInt8`,
  nested structs/enums built only from supported value-only payloads, explicit owned copies of
  `String`/slice views, checked `island` transfer payloads, and the local P6.1 owned island-backed
  slice move form described below.
- Typed actor message payloads support at most 8 value slots. The enum tag is carried separately
  from those payload slots.
- Distributed typed actor frames carry `hash(enum type name) + case ordinal` as their wire tag. This
  keeps `send_typed` and `recv_typed<MessageEnum>()` aligned when messages cross the actor network
  boundary.
- Borrowed reference-shaped payloads such as borrowed `String` or slice views are rejected unless
  the payload expression explicitly uses `.copy()`. Raw pointer payloads, actor/task handles, and
  unrelated runtime handles are still rejected by the current value-only payload rule.
- `island` payload transfer is checked as a move and consumes the sent source (including nested
  struct/enum construction sources).
- P6.1 adds a narrow local zero-copy move for owned region-backed slices: a non-`.copy()` slice
  payload is accepted only when the checker knows it was created by `core.island_make_*` and the
  same typed message payload also carries the owning `island` value, for example
  `MoveMsg.region(region, xs)`. The sender loses access to both the island and the sent slice after
  `send_typed`; receiver-side pattern bindings own the received values.
- P6.2 adds typed mailbox metadata to `<output>.actor-transfer.json`. The report has `mailboxes[]`
  rows with the enum message schema, fixed local message capacity, explicit backpressure hook, max
  payload slots, slot width, and ownership metadata status. Its `sends[]` rows classify scalar
  payload copies, island moves, explicit view copies, and zero-copy island-backed slice moves with
  `ownership`, `transfer_mode`, `runtime_path`, `bytes_copied`, and `zero_copy` fields.
- Actor/task handle transfer in typed actor payloads is outside the current transfer contract and
  remains a stable rejection boundary under the same value-only payload rule.
- The race-safety rejection matrix is conservative: local immutable payloads copy, owned moved
  payloads consume sender access, borrowed views require an explicit `.copy()`, mutable global
  targets are rejected across actor/task boundaries, unsafe pointer payloads require an audited
  unsafe contract and remain rejected in safe typed actor payloads, and island region transfer is
  handled by the scoped actor/island proof track. The matrix does not prove freedom from races
  or define a shared-memory model for locks and atomics.
- Linux-x64 parallel production evidence requires an `actor island boundary proof` case. That case
  exercises the Memory/Island handoff facts for actor/task/island boundaries and is validator-gated
  by `parallelprod`; it is not a request-island production claim.
- The same Linux-x64 parallel production report emits top-level `diagnostics[]` evidence for every
  negative actor/task case. Each row carries stable machine fields `case`, `code`, `severity`,
  `category`, `position`, and `expected_error`; the stable contract is the machine taxonomy and
  presence of scoped substring evidence, not frozen human diagnostic prose.
- Actor benchmark rows in the same report remain Tier 0/Tier 1 readiness evidence only. They make no
  benchmark superiority, no C++/Rust parity, and no official benchmark claim; higher-tier
  reproducibility requires a separate environment and artifact gate.
- Distributed typed actor frames still serialize fixed wire values. The P6.1 zero-copy region-slice
  path is a local typed mailbox guarantee, not a cross-node pointer transfer guarantee.

Typed actor messages currently provide blocking send/receive only. There is no typed equivalent of
`recv_poll`, `recv_until`, or `recv_msg_until`, and there is no per-actor generic mailbox type
beyond the enum message type used at each `send_typed`/`recv_typed` call site.

## Runtime Capacity Limits

These limits apply to the local runtime. They do not guarantee distributed delivery
or resource isolation.

- The Linux x64 builtin runtime has no limit on the number of actors. Only the memory of the
  computer bounds them. The state of actors lives in blocks of 64 actors. The first block is part
  of the image, and the runtime maps another one when all slots are in use. A living actor needs
  about 4 KiB. `--actor-limit` sets a limit, including the main actor, for a program that wants
  one.
  Each normal stack has two inaccessible guard pages. Linux 6.13 and later keep them inside one
  mapping. On an earlier Linux each stack needs two mappings, and the setting
  `vm.max_map_count` then bounds the actors, to about 32,000 with its default value.
  The standalone scheduler reserves 128 KiB per stack. The scheduler for dynamically linked
  Linux executables reserves 2 MiB per stack for calls into native libraries. If a stack
  reservation fails or a limit that the program set is reached,
  `__tetra_actor_spawn` returns the raw handle value `-1` without issuing a slot.
  A completed actor remains `done` until
  `__tetra_actor_wait` or `__tetra_actor_wait_until` observes its result; only then does the runtime
  mark that slot reclaimable for future spawn reuse. Waited reclaimable actor slots reset stored
  initial stack frames when a stack is retained; raw unobserved `done` slots are not reused.
  A Linux x64 native test keeps 70,000 actors alive at once. The current builtin runtime also tests
  more than 10,000 lifetime spawns under the concurrent actor cap. Successful consuming task joins
  have matching smoke evidence for more than 10,000 sequential task lifetimes under the same
  concurrent cap. Group close treats joined reclaimable task actors as terminal for completion.
  The public `actor` type is still opaque. A
  local legacy, tagged, or typed send to an invalid actor handle returns checked failure `-3` before
  allocating a message node.
- Built-in x64 done actor send behavior: once a local actor has completed and its runtime status is
  `done`, later local legacy, tagged, or typed sends to that actor return checked failure `-4`
  before allocating a message node. The completed actor drains any pending mailbox nodes into the
  runtime message-pool free list before publishing `done`; those messages are not delivered. This is
  a bounded shutdown diagnostic. The public `lib.core.actors` lifecycle wrapper surface is present
  for status, wait, stop, link, unlink, monitor, demonitor, and trap-exit operations, with local
  runtime evidence for the current P01 slice. It is not supervision, restart, remote lifecycle
  completion, OTP lifecycle behavior, or a general production shutdown framework.
- Linux x64 builtin mailboxes default to 4,096 messages per actor. Use `--actor-mailbox-depth`
  to change this limit. A local send to a full mailbox
  returns checked backpressure `-2` before allocating a message node. Receiving a message decrements
  the mailbox depth, so this backpressure is recoverable when the receiver drains messages. The same
  checked `-2` contract applies to local legacy, tagged, and typed sends; a failed typed send does
  not enqueue a partial typed payload and does not enqueue an overflow message. This is a bounded
  local mailbox policy, not a generic
  unbounded mailbox, automatic retry, or distributed delivery guarantee.
  In short: a failed typed send does not enqueue a partial typed payload.
- The Linux x64 builtin runtime has no total budget for messages. Use
  `--actor-mailbox-bytes` to set one from 4 KiB to 64 MiB.
  The runtime maps message nodes in groups of 1,024 and reuses drained nodes from a free list.
  The message node size is 96 bytes because typed mailbox payload slots are
  stored as local 64-bit slots and the node carries a runtime-only system-message kind; this gives
  room for pointer-like local slice fields while keeping typed payloads capped at 8 value slots by
  the checker. With a 64 KiB budget, 682 single-slot live messages fit in the pool before
  reclamation. When a later local send would exceed the pool while those messages remain live, the
  built-in runtime returns checked failure `-1` and does not enqueue an overflow message.
  Drained message nodes are reclaimed after receive or actor completion, and scrub their runtime
  system kind and payload slots before entering the free list.
- Actor memory-domain accounting is evidence-only in `parallelrt`:
  `tetra.actors.memory-domain.v1` records per-actor mailbox byte capacity, queued bytes, peak queued
  bytes, reclaimed bytes, message-pool/slab bytes, byte-aware backpressure status, and local
  owned-region domain moves. This model explains byte budgets for actor memory; it does not turn the
  fixed x64 runtime into a production resource-isolation system and it does not claim
  runtime-measured RSS.
- Built-in x64 runtime actor state: 8 state slots per actor, each one `i32` storage cell. The
  checker enforces this limit for actor declarations and rejects programs that require more than 8
  actor-state slots before lowering or runtime execution.
  In one line: rejects programs that require more than 8 actor-state slots before lowering.
- The self-host actor runtime is a compatibility/smoke path for the current self-hosted ABI surface.
  It uses a smaller fixed actor/mailbox model and a different actor-state backing store, so the
  built-in x64 capacities above are the release evidence for capacity-sensitive behavior.

## Runtime sources

### Linux x64 failure diagnostics

Linux x64 executable builds report invalid memory access, bus errors, aborts, and
actor stack guard faults on standard error. Bounds checks and failed mandatory
allocations also report the cause. `core.panic("message")` reports the message
and terminates the process with status 101. Use the allocator's fallible API
when the program can continue after an allocation fails.

The reporter reads a mapped index built from the linker symbols and frame rules.
It prints function names and offsets without allocating memory. The compiler copies small
functions into their callers. The report names such a copy like a call, with the offset from the
start of the copy. With `-g`, the same linker input also produces `.symtab` and `.eh_frame` for a
debugger. The report stops if the next frame is unreadable or uses an unsupported layout.
On Linux a program with timers or descriptor waits handles `SIGINT` and `SIGTERM` on its
alternate signal stack. A system call that the first signal interrupts starts again, if Linux
can do this.
Frozen Island images retain their separate entry and link contract.

### Native scheduler and platform adapters

`tetra-compiler/runtime/actors.t4` defines the scheduler. The compiler embeds it and adds the parts
from `tetra-compiler/runtime/actors.parts` that the target needs: `workers.t4` for parallel workers
on Linux x64, `reactor.t4` and `descriptors.t4` for descriptors on Linux, `desktop.t4` for Windows
x64 and macOS x64, and `futures.t4` for async functions. These directories have the only copies.
On Linux, workers attach to the selected `memrt` allocator. Each worker uses the allocator bound to
its runtime domain.

The `auto` and `builtin` modes use this runtime. `selfhost` still checks its historical feature
limits and uses the same scheduler for programs in its native scope.

Future extensions:

- Copy-based passing of `[]u8` into a receiver-owned island.
- Distributed serialization contracts for owned-region payloads.
- Typed nonblocking/timed receive helpers if promoted by a future runtime profile.
- Generic actor mailbox APIs beyond the current enum-only message calls.
- Cancellation or structured-concurrency guarantees beyond the scoped cooperative task-group wake
  matrix above.
- Non-Linux-x64 distributed actor runtime targets and production
  broker deployments beyond the current loopback TCP smoke envelope.

## Distributed Runtime Promotion Surface

### Authenticated Linux x64 nodes

The relay is the program [actor-net](../../../tools/actor_net/README.md), not a command of the
compiler. Use `actor-net` with a TLS certificate, private key, client CA, and signed client CRL.
Use `actor-net node` to start each compiled Linux x64 node with its own certificate and
verify the broker's name, CA, and signed CRL. The node ID comes from the client certificate.
Inside the program, call `core.actor_node_connect(node_id, 0)` to adopt the authenticated
sequence-packet socket. This route has no plaintext fallback. Use `core.actor_export("worker")`
to allow remote spawn of a synchronous zero-argument actor entry.

Build the [receiver](../../../examples/actors/distributed/receiver.tetra) and
[sender](../../../examples/actors/distributed/sender.tetra) before running the receiver first:

```sh
./tetra build examples/actors/distributed/receiver.tetra -o receiver --target linux-x64
./tetra build examples/actors/distributed/sender.tetra -o sender --target linux-x64
./tetra build -I tetra-compiler -I . -l ssl -l crypto -o actor-net \
  tools/actor_net/main.t4
./actor-net --addr 127.0.0.1:9443 --tls-cert broker.pem --tls-key broker.key \
  --client-ca client-ca.pem --client-crl client-crl.pem
./actor-net node --addr 127.0.0.1:9443 --server-name broker.example \
  --tls-cert node-2.pem --tls-key node-2.key --broker-ca broker-ca.pem \
  --broker-crl broker-crl.pem -- ./receiver
./actor-net node --addr 127.0.0.1:9443 --server-name broker.example \
  --tls-cert node-1.pem --tls-key node-1.key --broker-ca broker-ca.pem \
  --broker-crl broker-crl.pem -- ./sender
```

`core.actor_node_status(id)` reports `0` for an active member and `1` for an unavailable member.
Departures notify registered remote links and monitors. The relay reconnects to the same broker
with a delay from 100 ms to 5 s. It does not replay a delivery it has already attempted. Session
epochs are local to the broker process; if a reconnect does not advance the epoch, restart the
node. This also invalidates its old actor references. Send success reports local queue admission.
The receiving node checks the epoch and actor generation and enforces its mailbox limits.

The current wire supports node IDs up to 127, actor slots of 24 bits, up to eight
32-bit scalar payload slots, and one in-flight remote spawn per node. Typed messages with
references, owned data, or other local payloads stay in the local mailbox. Remote links and
monitors observe node departure; they do not subscribe to the exit of an individual remote actor
on a live node.

### Local supervision

`lib.core.actors.supervisor.run(settings, factory, policy)` runs a restart tree in a compiled
Linux x64 program. The factory starts the child at the supplied ordinal. The policy returns
`permanent`, `transient`, or `temporary` for that ordinal. The settings specify a restart
strategy, restart limit and window, shutdown deadline, and parent actor. Pass `core.self()` for
the root supervisor.
[The example](../../../examples/actors/supervision/restart_tree.tetra) runs all three strategies
and a nested supervisor.

### Release compatibility evidence

The legacy `actors.distributed-runtime` gate uses the builtin Linux-x64 actor runtime plus the
`actornet` loopback TCP broker to exercise distributed node
identity, remote actor handles, network mailbox send/receive for i32, tagged, and typed messages,
missing-node failure/status propagation, and compatibility with existing cooperative task
cancel/join handles.

### Distributed Runtime Target Matrix

- **Target:** `linux-x64`
  - **Distributed actor runtime status:** current scoped
  - **Current evidence:** executable `tetra.actors.distributed-runtime.v1` smoke plus actor
    foundation gate
  - **Promotion requirement:** keep same-commit distributed smoke, artifact hashes, and foundation
    validator green

- **Target:** `macos-x64`
  - **Distributed actor runtime status:** unsupported / nonclaim
  - **Current evidence:** no distributed actor symbols; actor net pump is no-op
  - **Promotion requirement:** add target runtime, smoke, validator, docs, and package gate before
    any support claim

- **Target:** `windows-x64`
  - **Distributed actor runtime status:** unsupported / nonclaim
  - **Current evidence:** no distributed actor symbols; actor net pump is no-op
  - **Promotion requirement:** add target runtime, smoke, validator, docs, and package gate before
    any support claim

- **Target:** `wasm32-wasi`
  - **Distributed actor runtime status:** unsupported / nonclaim
  - **Current evidence:** no distributed actor runtime gate
  - **Promotion requirement:** add target runtime, smoke, validator, docs, and package gate before
    any support claim

- **Target:** `wasm32-web`
  - **Distributed actor runtime status:** unsupported / nonclaim
  - **Current evidence:** no distributed actor runtime gate
  - **Promotion requirement:** add target runtime, smoke, validator, docs, and package gate before
    any support claim

In the legacy positive-port route, missing-node/node_down is status/failure evidence only.
When the loopback broker reports a missing
destination with `node_down`, the Linux-x64 runtime can surface that as
`core.actor_node_status(...) == 1` after the network pump observes the frame. This does not imply
automatic retry, reconnect, restart, supervision, or delivery retry; later delivery attempts are
user-driven sends against the same bounded distributed status surface.
In one line: does not imply automatic retry, reconnect, restart, supervision, or delivery retry.

Promotion evidence is executable, not report-only:
`scripts/release/v0_4_0/distributed-actors-linux-x64-smoke.sh` builds a fresh CLI, starts
`actor-net`, compiles Linux-x64 actor nodes, runs cross-node send/receive and failure cases
over TCP, writes `tetra.actors.distributed-runtime.v1`, and validates it through
`validate-distributed-actor-runtime`. The report records `git_head`, `artifact_hashes`,
and `frame_order`, and the release script writes and validates `artifact-hashes.json` for the same
report directory. Negative evidence rejects transport-only, fake, stale-metadata, bad-frame-order,
incomplete, and docs-only reports.

Actor-runtime foundation leak/race evidence is scoped and release-gated by the Linux-x64 actor
slice: a race-enabled run covers `actornet`, `actorsrt`, `parallelrt`, and `actorsafety`, and
parallel
production evidence requires the `actor broker leak cleanup` case. This is bounded cleanup/soak
evidence, not an exhaustive liveness proof.

## Actor Runtime Foundation Gate

Actor runtime foundation scoped release truth is `tetra.actor.production_foundation.v1`, produced by
`scripts/release/post_v0_4/actor-runtime-foundation-linux-x64-gate.sh`. The gate composes the
Linux-x64 distributed actor runtime smoke, the Linux-x64 parallel production smoke, focused
actor/task tests, a race-enabled actor slice, docs verification, artifact hash validation, and the
`validate-actor-runtime-foundation` validator.

CI and package publishing must keep that gate in front of actor foundation claims.
`.github/workflows/ci.yml` runs `actor-runtime-foundation-linux` and uploads
`reports/actor-runtime-foundation/final/actor-runtime-foundation-manifest.json`,
`reports/actor-runtime-foundation/final/artifact-hashes.json`,
`distributed-actors-linux-x64/distributed-actors-linux-x64.json`, and
`parallel-production-linux-x64/parallel-production-linux-x64.json`.
`.github/workflows/release-packages.yml` runs the same gate before package artifact upload, GitHub
Release publishing, container publishing, and Homebrew tap updates.

Foundation nonclaims are part of the contract:

- no full Erlang/OTP actor runtime claim;
- no cluster membership or reconnect/retry production claim;
- no non-Linux distributed actor runtime support claim;
- no distributed zero-copy pointer or region transfer claim;
- no formal race proof claim.

The current claim is deliberately platform-bounded. Non-Linux-x64 distributed actor runtimes,
multi-threaded actor scheduling, and broader structured concurrency guarantees beyond the current
cooperative task group handles require separate promotion evidence. The distributed runtime report
also records the exclusions listed above. Validators reject positive claims for these capabilities.

## Transport Evidence Contract

`validate-actor-transport` validates the current `tetra.actors.transport.v1` JSON evidence
contract for future distributed actor runtime work. The report records a single message envelope, a
deterministic `message_sha256`, source/destination node names, a transport label, and an ordered
trace that must contain a source `send` followed by a destination `receive` for the same message id.

This validator is release-gate evidence for transport artifact shape and integrity only. It is not a
distributed runtime implementation, network mailbox ABI, retry protocol, or ordering guarantee
beyond the single recorded envelope. It does not define how nodes join or leave a cluster.

## Runtime ABI surface (internal)

Actors are implemented by linking a runtime object that exports a small set of reserved symbols
(e.g. `__tetra_entry`, `__tetra_actor_*`). Tagged message builtins are part of that ABI through
`__tetra_actor_send_msg` and `__tetra_actor_recv_msg`. Typed message builtins lower to the
multi-slot actor message transaction ABI (`__tetra_actor_send_begin`, `__tetra_actor_send_slot`,
`__tetra_actor_send_commit`, `__tetra_actor_recv_begin`, `__tetra_actor_recv_slot`, and
`__tetra_actor_recv_count`). The exact symbol list and calling conventions are documented in
`docs/spec/runtime/runtime_abi.md`.
