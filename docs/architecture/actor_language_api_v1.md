# Tetra Actor and Task Language API v1

Status: `DECIDED`

Decision ID: `TD-005-L`

Decision authority:
user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra.

This document is the sole full-v1 source and lowering authority for typed
Actors, structured Tasks, affine ownership return, cancellation and Task-result
transfer. It is an implementation contract, not a claim that the implementation
already exists.

## 1. Problem, observed state and provenance

Repository baseline:
72d0c0f6646b8c0e08b45cac2852f735ffd28a09.

The repository baseline still contains untyped actor and task.i32 surfaces,
one-slot task groups and integer runtime statuses. Those inputs cannot express:

- a typed Actor mailbox and typed Actor state;
- an affine Task tied to one lexical scope;
- exact ownership on every send, spawn, join and timeout outcome;
- a typed Task error;
- recoverable Memory-domain pressure while preserving the same Task; or
- rejection of stale source, object and runtime ABI combinations.

The following inspected source bytes are provenance, not release evidence:

- `compiler/internal/semantics/semantics_core.go` =
  `0591cf443b16ab12dc72d23e7073b53b4f6c8e445046bd6cce26f03fc75a55fc`.
- `compiler/internal/semantics/semantics_expressions.go` =
  `f190a1b157dd56f50ea60eb6337c30fc0e146d6853fd2794ac2c7f2d5d3e7339`.
- `compiler/internal/lower/lower_expressions.go` =
  `80ac443ff9300a8c2709d0f1b633a276146696170d9ba1e6ff1a36126c1f371a`.
- `compiler/internal/actorsrt/actorsrt_core.go` =
  `09e155e55a1e3b1a0f1ac2f533538f7e1191138194faaf756addbb083338bf40`.
- `docs/spec/runtime/actors.md` =
  `c20ef687c2b6078b7d84e8f3e7510f19197f5bb5de3418a357c3dc641b2ace45`.

Affected modules and contracts are parser/prelude, semantic effects and ownership flow,
lowering, PLIR, T4, TOBJ, LTO, linker closure, program dispatch, Actor runtime,
Memory-domain transfer, stdlib Actor APIs and release evidence.

Independent reviewers:

- /root/p05_compiler_semantics;
- /root/p04_memory_tls_abi;
- /root/p06_actor_runtime;
- /root/p15_feasibility;
- /root/actor_ideal_adjudicator;
- /root/actor_state_machine_critic; and
- /root/actor_join_api_adjudication.

## 2. Hard constraints

1. ActorRef, ActorEntry, TaskScope, Task and TaskEntry are compiler-owned
   opaque types. User code cannot inspect, forge, cast or transmute them.
2. Every consuming operation has exactly one source owner on every outcome.
3. Pre-commit failure returns the byte-identical original value. Successful
   commit returns no source owner.
4. Task and TaskScope are affine. Task is subordinate to one hidden scope
   lifetime and one execution owner.
5. A timed or transfer-blocked Task operation returns the same complete Task
   handle, never a replacement and never a copy.
6. Task-result ownership remains in the Task Memory domain until an atomic
   domain_move_v2 transaction succeeds or generated drop glue destroys it.
7. All layouts and release plans derive from exact ReleaseDescriptorV1 and
   program-registry rows. A mismatch is rejected before ownership mutation.
8. Actors and Tasks share one 4,096-row ActorSlot table and one nontruncated
   u64 generation namespace. There is no TaskSlot or second scheduler.
9. Full-v1 Tasks are always scoped. A legacy task.group cannot silently create
   a root or cross the full-v1 object boundary.
10. Every source-visible failure is a reachable, recoverable condition.
    Contract corruption and impossible provider statuses fail closed.

## 3. Alternatives and weighted adjudication

Weights are correctness 30, ownership safety 25, complete v1 semantics 20,
machine proof 10, compatibility 10 and implementation cost 5.

| Alternative | Score | Result |
| --- | ---: | --- |
| Untyped handles plus integer status | 45.0 | rejected |
| Exception consumes source ownership on failure | 58.0 | rejected |
| Reserve every possible Task result in the parent at spawn | 70.2 | rejected |
| Put Task results directly in a parent-domain capsule | 80.4 | rejected |
| Phantom types plus explicit affine owner-return sums | 96.8 | selected |

Parent pre-reservation overcommits up to 8 MiB for every live Task and can
reject legal workloads long before the actual result exists. A parent-domain
capsule moves allocation authority into a foreign execution owner and still
needs a later ownership transaction. Fail-stop on ordinary destination budget
or transfer-lock contention is safe but violates complete v1 backpressure
semantics.

The selected design exposes the two genuine no-mutation provider outcomes:

- BUDGET_EXCEEDED becomes destination_budget with required logical bytes; and
- BUSY becomes destination_busy with detail zero.

For a generated plan capped at 256 entries, current memrt can return
RESOURCE_EXHAUSTED only for an invalid count above 256. It is therefore a raw
contract fault, not a public pressure case. No implementation may relabel it.

Selected design and invariants: opaque phantom-typed Actor/Task identities,
lexically affine TaskScope ownership and explicit owner-return sums preserve
exactly one owner on every outcome. A recoverable operation returns the same
byte-identical source owner; an irreversible commit returns no source owner.

Rejected alternatives are untyped handles, exception-based owner loss,
worst-case parent pre-reservation and foreign parent-domain result capsules.
They fail ownership safety, complete backpressure semantics or bounded useful
capacity even where their implementation is locally smaller.

## 4. Frozen source API

The declarations below are compiler-owned prelude declarations. User code
cannot redeclare them.

    pub opaque struct ActorRef<M>
    pub opaque struct ActorEntry<S, M>
    pub opaque struct TaskScope<'scope>
    pub opaque struct Task<'scope, E>
    pub opaque struct TaskEntry<P, E>
    pub opaque struct Instant

    pub enum ActorSpawnFailure:
        case actor_limit
        case state_too_large
        case invalid
        case resource_exhausted
        case runtime_error

    pub enum ActorSpawnResult<S, M>:
        case spawned(ActorRef<M>)
        case failed(ActorSpawnFailure, Int, S)

    pub enum ReceiveResult<M>:
        case received(M)
        case canceled
        case shutdown
        case timed_out

    pub enum SendFailure:
        case mailbox_full
        case message_too_large
        case target_exited
        case invalid
        case stale
        case protocol_mismatch
        case resource_exhausted
        case runtime_error
        case canceled
        case shutdown

    pub enum SendResult<M>:
        case sent
        case not_sent(SendFailure, Int, M)
        case delivery_indeterminate(M)

    pub enum TaskScopeOpenFailure:
        case owner_scope_limit
        case scope_closed
        case tree_descendant_limit
        case depth_limit
        case deadline_elapsed

    pub enum TaskScopeOpenResult<'scope>:
        case opened(TaskScope<'scope>)
        case failed(TaskScopeOpenFailure)

    pub enum TaskCancelCause:
        case requested
        case deadline
        case handle_dropped
        case parent_unwind
        case parent_canceled
        case parent_exit
        case runtime_shutdown

    pub enum TaskCancelRequestResult:
        case requested
        case already_requested(TaskCancelCause)
        case already_drained

    pub enum TaskCheckpoint:
        case active
        case canceled(TaskCancelCause)

    pub enum TaskScopeExit:
        case drained
        case canceled(TaskCancelCause)

    pub enum TaskSpawnFailure:
        case task_limit
        case payload_too_large
        case result_too_large
        case scope_closed
        case scope_child_limit
        case scope_tree_limit
        case scope_depth_limit
        case resource_exhausted
        case runtime_error

    pub enum TaskPayloadSpawnResult<'scope, P, E>:
        case spawned(Task<'scope, E>)
        case failed(TaskSpawnFailure, Int, P)

    pub enum TaskResult<E>:
        case success(Int)
        case error(Int, E)
        case canceled(TaskCancelCause)

    pub enum TaskTransferFailure:
        case destination_budget
        case destination_busy

    pub enum TaskJoinResult<'scope, E>:
        case completed(TaskResult<E>)
        case transfer_blocked(
            TaskTransferFailure,
            Int,
            Task<'scope, E>
        )

    pub enum TaskJoinUntilResult<'scope, E>:
        case completed(TaskResult<E>)
        case timed_out(Task<'scope, E>)
        case wait_resource_exhausted(Task<'scope, E>)
        case transfer_blocked(
            TaskTransferFailure,
            Int,
            Task<'scope, E>
        )

    pub enum TaskPollResult<'scope, E>:
        case completed(TaskResult<E>)
        case pending(Task<'scope, E>)
        case transfer_blocked(
            TaskTransferFailure,
            Int,
            Task<'scope, E>
        )

    pub func actor_spawn<S, M>(
        entry: ActorEntry<S, M>,
        state: consume S
    ) -> ActorSpawnResult<S, M>

    pub func actor_self<M>() -> ActorRef<M>

    pub func receive_typed<M>() -> ReceiveResult<M>

    pub func receive_typed_until<M>(
        deadline: Instant
    ) -> ReceiveResult<M>

    pub func send_typed<M>(
        target: ActorRef<M>,
        message: consume M
    ) -> SendResult<M>

    pub func task_scope_open() -> TaskScopeOpenResult<'fresh>

    pub func task_scope_open_until(
        deadline: Instant
    ) -> TaskScopeOpenResult<'fresh>

    pub func task_scope_open_child<'parent>(
        parent: borrow TaskScope<'parent>
    ) -> TaskScopeOpenResult<'fresh_child>

    pub func task_scope_open_child_until<'parent>(
        parent: borrow TaskScope<'parent>,
        deadline: Instant
    ) -> TaskScopeOpenResult<'fresh_child>

    pub func task_scope_cancel<'scope>(
        scope: borrow TaskScope<'scope>
    ) -> TaskCancelRequestResult

    pub func task_scope_finish<'scope>(
        scope: consume TaskScope<'scope>
    ) -> TaskScopeExit

    pub func task_scope_checkpoint<'scope>(
        scope: borrow TaskScope<'scope>
    ) -> TaskCheckpoint

    pub func task_spawn_with_payload<'scope, P, E>(
        scope: borrow TaskScope<'scope>,
        entry: TaskEntry<P, E>,
        payload: consume P
    ) -> TaskPayloadSpawnResult<'scope, P, E>

    pub func task_join<'scope, E>(
        scope: borrow TaskScope<'scope>,
        task: consume Task<'scope, E>
    ) -> TaskJoinResult<'scope, E>

    pub func task_join_until<'scope, E>(
        scope: borrow TaskScope<'scope>,
        task: consume Task<'scope, E>,
        deadline: Instant
    ) -> TaskJoinUntilResult<'scope, E>

    pub func task_poll<'scope, E>(
        scope: borrow TaskScope<'scope>,
        task: consume Task<'scope, E>
    ) -> TaskPollResult<'scope, E>

    pub func task_cancel<'scope, E>(
        scope: borrow TaskScope<'scope>,
        task: consume Task<'scope, E>
    ) -> TaskJoinResult<'scope, E>

    pub func task_checkpoint() -> TaskCheckpoint
    pub func monotonic_now() -> Instant
    pub func instant_after_ms(delay: Int) -> Instant?

TaskScope is deliberately not parameterized by E. A scope owns lifetime,
cancellation and drain, while each Task owns its exact E descriptor. One scope
may therefore contain heterogeneous Task result types without erasure.

There is no detached Task, current-scope lookup, implicit root adapter, scope
erasure, unsafe lifetime transmute or full-v1 alias to task.group.

## 5. Canonical source contract

The following UTF-8 bytes include the final LF and contain no CR.

```text
schema=tetra.actor.language.source-api.v1
scalar_source_sha256=c2b351cfd1e87f5bea6dfa312671d0a5b6fc09e0ac438df5d51d204ba5cde87e
opaque|ActorRef<M>|invariant_M|nonforgeable_noninspectable
opaque|ActorEntry<S,M>|invariant_S_M|compiler_named_zero_capture_only
opaque|TaskScope<'scope>|affine_owner_bound_hidden_lifetime
opaque|Task<'scope,E>|affine_scope_subordinate_invariant_E
opaque|TaskEntry<P,E>|invariant_P_E|compiler_named_zero_capture_only
opaque|Instant|CLOCK_MONOTONIC_absolute_ns|nonserializable
enum|ActorSpawnFailure|actor_limit|state_too_large|invalid|resource_exhausted|runtime_error
enum|ActorSpawnResult<S,M>|spawned(ActorRef<M>)
enum|ActorSpawnResult<S,M>|failed(ActorSpawnFailure,detail_Int,returned_S)
enum|ReceiveResult<M>|received(M)|canceled|shutdown|timed_out
enum|SendFailure|mailbox_full|message_too_large|target_exited|invalid|stale
enum|SendFailure|protocol_mismatch|resource_exhausted|runtime_error|canceled|shutdown
enum|SendResult<M>|sent|not_sent(SendFailure,detail_Int,returned_M)
enum|SendResult<M>|delivery_indeterminate(returned_M)
enum|TaskScopeOpenFailure|owner_scope_limit|scope_closed|tree_descendant_limit
enum|TaskScopeOpenFailure|depth_limit|deadline_elapsed
enum|TaskScopeOpenResult<'scope>|opened(TaskScope<'scope>)|failed(TaskScopeOpenFailure)
enum|TaskCancelCause|requested=1|deadline=2|handle_dropped=3|parent_unwind=4
enum|TaskCancelCause|parent_canceled=5|parent_exit=6|runtime_shutdown=7
enum|TaskCancelRequestResult|requested|already_requested(TaskCancelCause)|already_drained
enum|TaskCheckpoint|active|canceled(TaskCancelCause)
enum|TaskScopeExit|drained|canceled(TaskCancelCause)
enum|TaskSpawnFailure|task_limit|payload_too_large|result_too_large|scope_closed
enum|TaskSpawnFailure|scope_child_limit|scope_tree_limit|scope_depth_limit
enum|TaskSpawnFailure|resource_exhausted|runtime_error
enum|TaskPayloadSpawnResult<'scope,P,E>|spawned(Task<'scope,E>)
enum|TaskPayloadSpawnResult<'scope,P,E>|failed(TaskSpawnFailure,detail_Int,returned_P)
enum|TaskResult<E>|success(Int)|error(Int,E)|canceled(TaskCancelCause)
enum|TaskTransferFailure|destination_budget|destination_busy
enum|TaskJoinResult<'scope,E>|completed(TaskResult<E>)
enum|TaskJoinResult<'scope,E>|transfer_blocked(TaskTransferFailure,detail_Int,Task<'scope,E>)
enum|TaskJoinUntilResult<'scope,E>|completed(TaskResult<E>)|timed_out(Task<'scope,E>)
enum|TaskJoinUntilResult<'scope,E>|wait_resource_exhausted(Task<'scope,E>)
enum|TaskJoinUntilResult<'scope,E>|transfer_blocked(TaskTransferFailure,detail_Int,Task<'scope,E>)
enum|TaskPollResult<'scope,E>|completed(TaskResult<E>)|pending(Task<'scope,E>)
enum|TaskPollResult<'scope,E>|transfer_blocked(TaskTransferFailure,detail_Int,Task<'scope,E>)
func|actor_spawn<S,M>|ActorEntry<S,M>|consume_S|ActorSpawnResult<S,M>
func|actor_self<M>|Actor_entry_context_only|ActorRef<M>
func|receive_typed<M>|Actor_entry_context_only|ReceiveResult<M>
func|receive_typed_until<M>|Instant|Actor_entry_context_only|ReceiveResult<M>
func|send_typed<M>|ActorRef<M>|consume_M|SendResult<M>
func|task_scope_open|TaskScopeOpenResult<'fresh>
func|task_scope_open_until|Instant|TaskScopeOpenResult<'fresh>
func|task_scope_open_child<'parent>|borrow_TaskScope<'parent>|TaskScopeOpenResult<'fresh_child>
func|task_scope_open_child_until<'parent>|borrow_TaskScope<'parent>|Instant
func|task_scope_open_child_until<'parent>|returns_TaskScopeOpenResult<'fresh_child>
func|task_scope_cancel<'scope>|borrow_TaskScope<'scope>|TaskCancelRequestResult
func|task_scope_finish<'scope>|consume_TaskScope<'scope>|TaskScopeExit
func|task_scope_checkpoint<'scope>|borrow_TaskScope<'scope>|TaskCheckpoint
func|task_spawn_with_payload<'scope,P,E>|borrow_TaskScope<'scope>|TaskEntry<P,E>|consume_P
func|task_spawn_with_payload<'scope,P,E>|returns_TaskPayloadSpawnResult<'scope,P,E>
func|task_join<'scope,E>|borrow_TaskScope<'scope>|consume_Task<'scope,E>
func|task_join<'scope,E>|returns_TaskJoinResult<'scope,E>
func|task_join_until<'scope,E>|borrow_TaskScope<'scope>|consume_Task<'scope,E>|Instant
func|task_join_until<'scope,E>|returns_TaskJoinUntilResult<'scope,E>
func|task_poll<'scope,E>|borrow_TaskScope<'scope>|consume_Task<'scope,E>
func|task_poll<'scope,E>|returns_TaskPollResult<'scope,E>
func|task_cancel<'scope,E>|borrow_TaskScope<'scope>|consume_Task<'scope,E>
func|task_cancel<'scope,E>|returns_TaskJoinResult<'scope,E>
func|task_checkpoint|Task_entry_context_only|TaskCheckpoint
func|monotonic_now|Instant
func|instant_after_ms|Int|Instant_or_none|checked_nonnegative
owner_rule|spawned_owns_handle_only|failed_owns_exact_returned_source_only
owner_rule|sent_owns_no_message|not_sent_and_indeterminate_own_exact_returned_message
owner_rule|join_completed_owns_result_only|timed_pending_wait_resource_exhausted_or_blocked_owns_same_Task_only
task_join_generation|nonterminal_timed_arm_at_current_UINT64_MAX_minus1_rejects_before_ARMING_with_wait_resource_exhausted_same_Task|UINT64_MAX_one_terminal_blocking_wait_only
task_join_generation|post_ready_transfer_BUSY_or_BUDGET_retry_never_rearms_or_consumes_generation
owner_rule|TaskResult_success_owns_Int|error_owns_Int_and_E|canceled_owns_cause_only
scope_rule|root_has_no_implicit_parent|child_receives_exact_parent_borrow
scope_rule|TaskScope_untyped_E|heterogeneous_Task_E_allowed
scope_rule|normal_finish_waits_and_drops_only_unobserved_terminal_results
scope_rule|abnormal_unwind_cancel_then_drain|first_nonzero_cause_wins
scope_rule|no_detach_no_current_scope_no_erasure_no_legacy_alias
transfer_rule|domain_move_kind_TASK_RESULT|max_entries=256|max_bytes=8388608
transfer_rule|BUDGET_EXCEEDED=destination_budget_detail_logical_bytes_same_Task
transfer_rule|BUSY=destination_busy_detail_zero_same_Task
transfer_rule|RESOURCE_EXHAUSTED_or_other_status=raw_contract_fault
transfer_rule|recoverable_failure_byte_identical_Task_and_result_no_destination_mutation
entry_rule|shared_registry_ids=0x1000..0x1fff|max_rows=4096
sendable_rule|closed_recursive|depth=32|items=4096|encoded_bytes=65536
remote_copy_safe_rule|independent_storage|no_island_capability_pointer_external_handle
limit|actor_state=8388608|task_payload=8388608|task_result=8388608
time_rule|Instant_physical_u64_opaque|no_source_integer_cast
time_rule|delay_i32_0..2147483647|checked_zero_extend_mul_1000000_add_now_u64
effect|scope_open=runtime_tasks|spawn=alloc_tasks_plus_entry
effect|join_finish_cancel=runtime_tasks|poll_cancel_request_checkpoint=tasks
source_rule|public_status_plus_nullable_payload_structs_forbidden
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=d34622f48cb72a0e756136339bc9102e8bd75d06fa407cce197c486d9e621003
payload_sha256=fef7f0078340c658d53312ce1fbc96fe48bfb09e9e1fc390f6ca85d04cf41301
-->

The source-API SHA-256 is
fef7f0078340c658d53312ce1fbc96fe48bfb09e9e1fc390f6ca85d04cf41301.

The compiler records this complete digest in T4, TOBJ, LTO/cache identity,
program dispatch and the target note. A linker rejects a missing or unequal
digest before section merge or code selection.

## 6. Ownership and semantic rules

Concurrency and memory ordering are delegated only to the frozen physical
runtime contracts: one authenticated Kernel worker owns an Actor/Task turn;
release publication precedes a generation-checked acquire consumer; no source
operation creates a second waiter, worker identity, result owner or TLS
fallback. These source rules never weaken the runtime CAS order.

ActorEntry can be created only from a named, zero-capture function with
signature consume S to Int and declared actors effects. The entry fixes M.
actor_self and receive intrinsics are legal only inside that exact entry.

TaskEntry can be created only from a named, zero-capture function with
signature consume P to Int throws E. A program-registry Task row binds the
entry digest, payload descriptor, result descriptor and generated result
transfer plan. Integer IDs, closures and dynamic strings cannot construct an
entry.

TaskScope and Task are not SendableV1. The compiler rejects return beyond the
hidden lifetime, global or Actor-state storage, message/payload storage, an
escaping closure, a different-scope operation, owner substitution, child
reparenting and FFI or unsafe projection.

Root scope open has no source parent. Child scope open takes the exact parent
borrow. Multiple live siblings and recursive scope-opening call graphs are
legal within the frozen owner, tree and depth bounds.

Normal scope finish closes admission, waits cooperatively, retains the true
success, error or cancellation of every Task, and drops only unobserved
terminal results. It does not cancel work merely because a lexical handle is
ending. Explicit cancellation, deadline, Task-handle drop, abnormal unwind,
parent cancellation/exit and runtime shutdown install the first cause, then
cancel and drain.

Task join and cancel are blocking cooperative operations, never OS-thread
blocking operations. Poll never parks. Timed join returns the same Task only
when the timeout wins before result claim. Transfer pressure returns that same
Task after the completion state is restored to RESULT_READY. A nonterminal
timed join that would consume the generation reserved for the final non-timeout
blocking wait
returns `wait_resource_exhausted(the same Task)` before arming and changes no
Task,
waiter, target or completion byte. Once RESULT_READY exists, a later BUSY or
BUDGET_EXCEEDED retry never arms again and consumes no join generation.

## 7. Sendability and remote ownership

SendableV1 admits closed recursive owned values: scalars, finite floats, owned
String, owned slices, owned islands whose reachable closure is inside the
message, and structs or enums whose fields qualify. It rejects capabilities,
borrowed/raw pointers, functions, closures, mutable globals, recursive
reference graphs, ActorRef, TaskScope, Task, entries, Instant and every
unlisted opaque runtime handle.

RemoteCopySafeV1 is narrower. It admits only values whose generated serializer
creates independent storage. It rejects islands, capabilities, external
resources and opaque handles. delivery_indeterminate is legal only for a
remote route and this flag; the sender regains the original while a receiver
may own a separately encoded and decoded copy. Local delivery is never
indeterminate.

## 8. Frozen Linux-x64 physical ABI

All records are little-endian. Reserved bytes and absent dynamic offsets are
zero. Dynamic fields align to max(8, ReleaseDescriptorV1.align). Tetra Int is
signed i32; Linux-x64 call slots have zero high 32 bits. Opaque u64 identities
have no source Int projection.

```text
schema=tetra.actor.language.physical-abi.v1
target=linux-x64-sysv
endian=little
source_api_sha256=0fd516062ea487887cfbf2e5482d90b27158c43478272b373cc4b391edb09bb9
scalar_physical_sha256=8211f85401d37de51375a81e1bfcd9b936f566b25660af352f804f1e8e234521
actor_ref|size=16|align=8|actor_slot_u32_at0|route_index_u32_at4|generation_u64_at8
actor_entry|size=8|align=8|entry_id_u32_at0|reserved_zero_u32_at4
task_scope_ref|size=16|align=8|row_plus_one_u32_at0|reserved_zero_u32_at4|generation_u64_at8
task_handle|size=16|align=8|task_slot_u32_at0|route_zero_u32_at4|generation_u64_at8
task_entry|size=8|align=8|entry_id_u32_at0|reserved_zero_u32_at4
instant|size=8|align=8|monotonic_nanoseconds_u64_at0
actor_spawn_result_header|size=40|align=8
actor_spawn_result_header|0|status|u32|4|flags|u32|8|detail|i32
actor_spawn_result_header|12|returned_offset|u32|16|actor_ref|bytes16
actor_spawn_result_header|32|total_bytes|u32|36|reserved_zero|u32
receive_result_header|size=24|align=8
receive_result_header|0|status|u32|4|flags|u32|8|detail|i32
receive_result_header|12|message_offset|u32|16|total_bytes|u32|20|reserved_zero|u32
send_result_header|size=24|align=8
send_result_header|0|status|u32|4|flags|u32|8|detail|i32
send_result_header|12|returned_offset|u32|16|total_bytes|u32|20|reserved_zero|u32
task_scope_open_header|size=32|align=8
task_scope_open_header|0|status|u32|4|flags|u32|8|scope_ref|bytes16
task_scope_open_header|24|reserved_zero|bytes8
task_spawn_result_header|size=40|align=8
task_spawn_result_header|0|status|u32|4|flags|u32|8|detail|i32
task_spawn_result_header|12|returned_offset|u32|16|task_handle|bytes16
task_spawn_result_header|32|total_bytes|u32|36|reserved_zero|u32
task_result_header|size=32|align=8
task_result_header|0|terminal|u32|4|flags|u32|8|value|i32
task_result_header|12|cancel_cause|u32|16|error_offset|u32|20|total_bytes|u32
task_result_header|24|reserved_zero|bytes8
task_acquire_result_header|size=48|align=8
task_acquire_result_header|0|outcome|u32|4|flags|u32|8|detail|i32
task_acquire_result_header|12|transfer_failure|u32|16|task_handle|bytes16
task_acquire_result_header|32|result_offset|u32|36|total_bytes|u32
task_acquire_result_header|40|reserved_zero|bytes8
task_scope_state_header|size=16|align=8
task_scope_state_header|0|outcome|u32|4|cancel_cause|u32|8|reserved_zero|bytes8
ActorSpawnStatusV1|SPAWNED=0|ACTOR_LIMIT=1|STATE_TOO_LARGE=2|INVALID=3
ActorSpawnStatusV1|RESOURCE_EXHAUSTED=4|RUNTIME_ERROR=5
ReceiveStatusV1|RECEIVED=0|CANCELED=1|SHUTDOWN=2|TIMED_OUT=3
SendStatusV1|SENT=0|MAILBOX_FULL=1|MESSAGE_TOO_LARGE=2|TARGET_EXITED=3
SendStatusV1|INVALID=4|STALE=5|PROTOCOL_MISMATCH=6|RESOURCE_EXHAUSTED=7
SendStatusV1|DELIVERY_INDETERMINATE=8|RUNTIME_ERROR=9|CANCELED=10|SHUTDOWN=11
TaskScopeOpenStatusV1|OPENED=0|OWNER_SCOPE_LIMIT=1|SCOPE_CLOSED=2
TaskScopeOpenStatusV1|TREE_DESCENDANT_LIMIT=3|DEPTH_LIMIT=4|DEADLINE_ELAPSED=5
TaskSpawnStatusV1|SPAWNED=0|TASK_LIMIT=1|PAYLOAD_TOO_LARGE=2|RESULT_TOO_LARGE=3
TaskSpawnStatusV1|SCOPE_CLOSED=4|SCOPE_CHILD_LIMIT=5|SCOPE_TREE_LIMIT=6
TaskSpawnStatusV1|SCOPE_DEPTH_LIMIT=7|RESOURCE_EXHAUSTED=8|RUNTIME_ERROR=9
TaskTerminalV1|SUCCESS=0|ERROR=1|CANCELED=2
TaskCancelCauseV1|REQUESTED=1|DEADLINE=2|HANDLE_DROPPED=3|PARENT_UNWIND=4
TaskCancelCauseV1|PARENT_CANCELED=5|PARENT_EXIT=6|RUNTIME_SHUTDOWN=7
TaskTransferFailureV1|DESTINATION_BUDGET=1|DESTINATION_BUSY=2
TaskAcquireOutcomeV1|COMPLETED=0|PENDING=1|TIMED_OUT=2|TRANSFER_BLOCKED=3|WAIT_RESOURCE_EXHAUSTED=4
TaskScopeStateOutcomeV1|ACTIVE_OR_DRAINED=0|CANCELED_OR_ALREADY_REQUESTED=1
TaskScopeStateOutcomeV1|ALREADY_DRAINED=2
RawCallStatusV1|OK=0|ABI_MISMATCH=1|CORRUPT=2|RESULT_TOO_SMALL=3|INTERNAL=4
flags|actor_spawn_HAS_ACTOR=1_HAS_RETURNED=2|receive_HAS_MESSAGE=1
flags|send_HAS_RETURNED=1|task_spawn_HAS_TASK=1_HAS_RETURNED=2
flags|task_result_HAS_ERROR=1
flags|task_acquire_HAS_TASK=1_HAS_RESULT=2_HAS_TRANSFER_FAILURE=4
lowering|TaskResult_success|terminal0_flags0_value_Int_cause0_error_absent
lowering|TaskResult_error|terminal1_flags1_value_Int_cause0_error_present
lowering|TaskResult_canceled|terminal2_flags0_value0_cause1_to_7_error_absent
lowering|TaskAcquire_completed|outcome0_flags2_task_zero_result_present
lowering|TaskAcquire_pending|outcome1_flags1_same_Task_result_absent
lowering|TaskAcquire_timed_out|outcome2_flags1_same_Task_result_absent
lowering|TaskAcquire_transfer_blocked|outcome3_flags5_same_Task_failure1_or2_result_absent
lowering|TaskAcquire_wait_resource_exhausted|outcome4_flags1_detail0_transfer_failure0_same_Task_result_absent
task_acquire_allowed|task_join=COMPLETED_or_TRANSFER_BLOCKED|task_cancel=same
task_acquire_allowed|task_join_until=COMPLETED_TIMED_OUT_TRANSFER_BLOCKED_WAIT_RESOURCE_EXHAUSTED
task_acquire_allowed|task_poll=COMPLETED_PENDING_TRANSFER_BLOCKED
transfer_map|BUDGET_EXCEEDED=failure1_detail_logical_bytes
transfer_map|BUSY=failure2_detail_zero
transfer_map|RESOURCE_EXHAUSTED_or_other_non_OK=RawCallStatus_CORRUPT
layout_rule|present_offset=align_up_header_max8_descriptor|checked_total
layout_rule|absent_offset_and_handle_zero|unlisted_status_flags_CORRUPT
limit|slot_count=4096|scope_rows_per_owner=32|task_payload=8388608
limit|task_result=8388608|message=65536|sendable_depth=32|sendable_items=4096
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=b0377fe360302e4813d7dd78d55b691259484ff895d04b9521b8e68aec05b31b
payload_sha256=e070852f92905ade5bfc98712c18fa641eec2ebafd4d55c34d3255726428eb24
-->

The physical-ABI SHA-256 is
e070852f92905ade5bfc98712c18fa641eec2ebafd4d55c34d3255726428eb24.

### 8.1 Task-result object-contract preimage

TOBJ kind 3 authenticates the following narrower preimage, not an
implementer-selected subset of the complete Actor language physical ABI.
The UTF-8 bytes include the final LF and contain no CR.

```text
schema=tetra.actor.task-result-header.physical-abi.v1
target=linux-x64-sysv
endian=little
source_api_sha256=0fd516062ea487887cfbf2e5482d90b27158c43478272b373cc4b391edb09bb9
actor_language_physical_sha256=a536a7feab89dfe02984051ad76ac15e546a69f6b219b919dc57c15bede5a211
task_handle|size=16|align=8|task_slot_u32_at0|route_zero_u32_at4|generation_u64_at8
task_result_header|size=32|align=8
task_result_header|0|terminal|u32|4|flags|u32|8|value|i32
task_result_header|12|cancel_cause|u32|16|error_offset|u32|20|total_bytes|u32
task_result_header|24|reserved_zero|bytes8
task_acquire_result_header|size=48|align=8
task_acquire_result_header|0|outcome|u32|4|flags|u32|8|detail|i32
task_acquire_result_header|12|transfer_failure|u32|16|task_handle|bytes16
task_acquire_result_header|32|result_offset|u32|36|total_bytes|u32
task_acquire_result_header|40|reserved_zero|bytes8
TaskTerminalV1|SUCCESS=0|ERROR=1|CANCELED=2
TaskCancelCauseV1|REQUESTED=1|DEADLINE=2|HANDLE_DROPPED=3|PARENT_UNWIND=4
TaskCancelCauseV1|PARENT_CANCELED=5|PARENT_EXIT=6|RUNTIME_SHUTDOWN=7
TaskTransferFailureV1|DESTINATION_BUDGET=1|DESTINATION_BUSY=2
TaskAcquireOutcomeV1|COMPLETED=0|PENDING=1|TIMED_OUT=2|TRANSFER_BLOCKED=3|WAIT_RESOURCE_EXHAUSTED=4
flags|task_result_HAS_ERROR=1
flags|task_acquire_HAS_TASK=1_HAS_RESULT=2_HAS_TRANSFER_FAILURE=4
lowering|completed=outcome0_flags2_task_zero_result_present
lowering|pending=outcome1_flags1_same_Task_result_absent
lowering|timed_out=outcome2_flags1_same_Task_result_absent
lowering|transfer_blocked=outcome3_flags5_same_Task_failure1_or2_result_absent
lowering|wait_resource_exhausted=outcome4_flags1_detail0_failure0_same_Task_result_absent
transfer|BUDGET_EXCEEDED=failure1_detail_logical_bytes_same_Task_no_mutation
transfer|BUSY=failure2_detail_zero_same_Task_no_mutation
transfer|RESOURCE_EXHAUSTED_or_other_non_OK=RawCallStatus_CORRUPT
layout|present_offset=align_up_header_max8_descriptor|checked_total
layout|absent_offset_and_handle_zero|unlisted_status_flags_CORRUPT
ownership|completed_owns_result_only|other_outcomes_own_same_Task_only
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=33c929d8dd4f1a69f51f7f4d333cfd21f57a289d88b9075efc7d1fa2767c94b9
payload_sha256=591668f1d210e217c10f75cf769453a8b49746b8eceb10d17fc1d10831dcd4aa
-->

The canonical Task-result-header physical-ABI SHA-256 is
591668f1d210e217c10f75cf769453a8b49746b8eceb10d17fc1d10831dcd4aa.

## 9. Closed runtime entries

Generated lowering consumes this exact 21-row entry-ABI order. The source
operation, runtime symbol and operation code are a set-equal triple; no alias,
optional row or implementation-selected subset exists.

| Code | Source/generated operation | Runtime symbol |
| ---: | --- | --- |
| 1 | `actor_spawn` | `__tetra_actor_spawn_typed_v1` |
| 2 | `actor_self` | `__tetra_actor_self_typed_v1` |
| 3 | `receive_typed` | `__tetra_actor_receive_typed_v1` |
| 4 | `receive_typed_until` | `__tetra_actor_receive_typed_until_v1` |
| 5 | `send_typed` | `__tetra_actor_send_typed_v1` |
| 6 | `task_scope_open` | `__tetra_task_scope_open_root_v1` |
| 7 | `task_scope_open_until` | `__tetra_task_scope_open_root_until_v1` |
| 8 | `task_scope_open_child` | `__tetra_task_scope_open_child_v1` |
| 9 | `task_scope_open_child_until` | `__tetra_task_scope_open_child_until_v1` |
| 10 | `task_scope_cancel` | `__tetra_task_scope_cancel_v1` |
| 11 | `task_scope_checkpoint(scope)` | `__tetra_task_scope_checkpoint_v1` |
| 12 | `task_scope_finish` | `__tetra_task_scope_finish_v1` |
| 13 | generated abnormal-scope unwind | `__tetra_task_scope_unwind_v1` |
| 14 | `task_spawn_with_payload` | `__tetra_task_spawn_payload_scoped_v1` |
| 15 | `task_join` | `__tetra_task_join_scoped_v1` |
| 16 | `task_join_until` | `__tetra_task_join_until_scoped_v1` |
| 17 | `task_poll` | `__tetra_task_poll_scoped_v1` |
| 18 | `task_cancel` | `__tetra_task_cancel_scoped_v1` |
| 19 | `task_checkpoint()` | `__tetra_task_checkpoint_current_v1` |
| 20 | generated affine `Task` drop | `__tetra_task_drop_scoped_v1` |
| 21 | `monotonic_now` | `__tetra_monotonic_now_v1` |

`instant_after_ms` has no twenty-second entry. It lowers to operation 21 plus
the source contract's checked nonnegative millisecond conversion and checked
`u64` addition. Missing, extra, reordered, aliased or operation-code-substituted
rows fail before program-registry publication.

Each entry accepts exact descriptor, handle, scope and result spans frozen by
the generated CallABI row. Its i32 return is only RawCallStatusV1. Every legal
source outcome returns raw OK with exactly one initialized public variant.
ABI_MISMATCH, CORRUPT, RESULT_TOO_SMALL and INTERNAL call the generated stable
diagnostic and exit_group(70); they do not expose a partial source value.

## 10. Task-result transfer state

Before changing completion from RESULT_READY to TRANSFER_PREPARING, runtime
validates:

- exact Task, scope, membership and result generations;
- exact result descriptor and transfer-plan digests;
- at most 256 unique whole-allocation entries;
- at most 8,388,608 logical bytes;
- exact source Task domain and destination owner domain;
- output capacity and all no-alias requirements.

The destination is the process pair for the coordinator or the authenticated
current Actor/Task pair. WorkerLocal.default_domain, ambient TLS and an
implementer-selected fallback are forbidden.

On provider OK, ownership moves atomically, the result root clears and
completion advances irreversibly to CONSUMED. On BUDGET_EXCEEDED or BUSY,
completion returns to RESULT_READY and the same Task and result remain
byte-identical. No membership, result root, reservation or destination byte
changes. Every other provider result is a raw contract fault.

## 11. Compatibility and migration

The baseline untyped actor, task.i32, task.group and unscoped Task symbols are
legacy profile inputs. Full-v1 compilation emits a stable migration diagnostic
for new use. There is no implicit conversion or adapter.

Task physical handle size remains 16 bytes, but the hidden lifetime and source
digest change its logical ABI. TaskResult.shutdown migrates to
canceled(runtime_shutdown). Blocking task_join changes from a bare TaskResult
to TaskJoinResult because valid destination pressure must return the same
affine Task.

Old T4, TOBJ, cache entries and target notes lack the exact source/physical
digest pair and fail before code selection. No stale object reaches runtime.

## 12. Negative tests and evidence

Compiler negatives cover:

- wrong Actor message, state, payload or error phantom type;
- forged entry, ActorRef, TaskScope, Task, Instant or hidden lifetime;
- scope or Task escape, erasure, different-scope use and owner substitution;
- detached spawn, implicit current scope and full-v1 legacy alias;
- nonexhaustive result matching and illegal nullable status construction;
- timed join at the terminal generation without matching
  `wait_resource_exhausted(Task)`, or transfer retry that consumes another wait
  generation;
- Sendable and RemoteCopySafe depth, count, handle and ownership failures;
- stale source, physical, T4, TOBJ, cache and program-registry digests.

Runtime and model negatives cover:

- every legal and illegal status/flag/offset/handle combination;
- duplicate Task join, wrong Task generation and Actor/Task substitution;
- timeout before, during and after result publication;
- BUDGET and BUSY at every transfer preflight/commit boundary;
- provider RESOURCE_EXHAUSTED for a capped plan as raw corruption;
- returned Task differing by one bit, duplicate owner or missing owner;
- transfer failure with changed source/result/destination bytes;
- 257 plan entries, duplicate/interior allocation and 8 MiB plus one;
- result claim with wrong descriptor, plan, domain or authority;
- cancellation/shutdown racing timeout, transfer and finalization;
- source Int widening, opaque u64 projection and nonzero reserved bytes.

Evidence records source and physical preimages, generated declarations,
semantic/effect ownership traces, T4/TOBJ/LTO/link closure, runtime model
transition counts, Memory before/after counters and exact negative verdicts.
A producer boolean or historical report is insufficient.

## 13. Failure behavior and residual nonclaims

Recoverable source failures happen before ownership commit or return the exact
owner. Impossible state, mixed ABI, duplicated linear ownership, stale
descriptor, counter underflow or provider-status contradiction fails closed
with exit_group(70) before unsafe pointer access.

This decision does not claim the compiler or runtime implementation exists at
the baseline. It does not claim remote exactly-once execution. Those are
implementation and product nonclaims, not open architecture choices.

## 14. Change control

Changing a declaration, effect, enum, layout, symbol, status mapping, transfer
rule, limit or descriptor requires:

1. a successor autonomous decision record;
2. new source and physical digests;
3. an exact compatibility and migration boundary;
4. regenerated T4, TOBJ, cache, program-registry and target-note contracts;
5. negative tests and same-commit evidence; and
6. two independent internal architecture reviews.

Agent reviews are technical evidence, not human signatures. No technical
choice in this document is delegated to the user or implementation agent.
