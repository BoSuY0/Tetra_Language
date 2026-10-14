# D4: Task authority and async options

**Recommendation: choose A, in stages, with owned `[]u8` Task results first.** It addresses both
async and the blocked Task lifetime. B can deliver a smaller async subset sooner, but leaves Task
results and Actor/Task teardown blocked. C delivers no new memory support.

This is a decision paper, dated 2026-10-14. It does not approve a route or change admission.
No allocator performance work is proposed. All frozen contracts remain unchanged.

## What is verified now

The checkout HEAD is `f1c1350a720bf575bb87d9c91da5f2fda93d837e`.
The accepted CLI is `.cache/memory-w3-20261011/w3-s08/wave9/tetra-accepted`.
Its measured SHA-256 matches the accepted parity receipt:

```text
47acdd3c423f1f7bcc4d6a825f28d994693a2ef5ff7858be36e6b6a0caeee5c7
```

The current default tries the complete v2 route and falls back on refusal. An explicit v2 build
does not fall back. The old wording that v2 is opt-in in the Task and async notes predates this
policy. The default-selection successor is authoritative for selection. [S1]

The accepted parity receipt contains 612 executable examples. Exactly 21 have `ASYNCV2001` as
their first forced-v2 refusal. `compiler_async_optional_generic_string_pack` is the additional
async-dependent program. Its first forced-v2 refusal is:

```text
nested throwing String birth requires a direct try with read-only arguments
```

The source location is `lib/async_string_shapes.tetra:37` within that pack. Its `try await` needs
a proved throwing-result birth path, not just removal of the async gate. All 22 programs also
failed to build on the accepted default route. Thus their admission would be new coverage, not
a permitted regression in a currently successful default program. [S2]

The 22 root source hashes still match the parity receipt. Their 18 pack libraries and
`lib/core/async/async.tetra` also match both final corpus source snapshots: 41 files in total.
The counts below use executable roots, not the separate 786-file source corpus. No corpus or
native program was rerun for this paper.

All 22 entrypoints execute synchronous paths. The pack entrypoints call synchronous fallback
functions; the other four also do not enter their async functions. Building these examples is
necessary coverage, but cannot prove that suspension, result ownership or cancellation works.

### The four native gaps are still present

1. **Protected source leaf:** `BuildSourceEntryPlanV3` produces source and ABI metadata, not
   executable protected Code. The Task leaf must receive EDI entry ID, R10 exact ActorSlot,
   R11 exact P61 row and R15 authenticated WorkerLocal. Its first instruction loads the exact
   row. It returns READY only after materializing the candidate. An ordinary call adapter
   cannot replace this convention. [S3]
2. **Authenticated execution owner:** the ported owner emitter loads a scheduler from a
   private Data cell. The transport component remains unselected. It does not construct the
   scheduler, current record, owner arena, activation ticket and retained cleanup scope as
   one authenticated execution context. Main still refuses process-root substitution for
   non-main Memory entries and legacy R15 reinterpretation. [S4]
3. **Native terminal join:** the public terminal producer returns BUSY unconditionally.
   Its private scans do not establish joined workers, drained queues, frozen mappings or
   the six terminal receipt chains. [S5]
4. **Final-image permit:** the linker has no production creator for the complete source,
   runtime roles, startup, scheduler, leaves and call edges. Its final denial remains.
   Static final-Code observations explicitly leave returns, indirect targets, syscalls and
   cross-role ABI proof unresolved. [S6]

The ordinary successor object set is not sufficient. Its validator expressly waits for the
terminal and final-image joins; the selected main route still uses the V1 selector. [S7]

Async also needs a real frame and terminal cleanup transaction. Current lowering marks call
instructions with suspension metadata. It does not supply a native suspend/resume adapter.
The backend refuses synchronous await substitution with `ASYNCV1001`. Semantic release
dataflow excludes async functions, and several release-descriptor paths exclude async too.
Completing the four authority proofs alone therefore unlocks **zero** async programs. [S8]

## Coverage by program

These are **planned coverage counts after the listed work and proofs**, not observed build
successes. A targets 17 of the 22; B targets 11; C targets zero. Five pointer/inout programs
remain refused under each base option. A separate lifetime extension could increase either
async route's coverage, but is not included in those counts.

| Class | Meaning | A | B | C |
| --- | --- | ---: | ---: | ---: |
| S | Scalar async, including optional/generic scalar calls | 6 | 6 | 0 |
| V | Slice/String values, wrappers and throwing calls | 5 | 5 | 0 |
| R | Actor, Task or Task-group handles through async | 6 | 0 | 0 |
| P | Raw pointer/capability or inout lifetime needs a separate proof | 0 | 0 | 0 |
| Total | Distinct executable roots | 17 | 11 | 0 |

Every program is named below. A includes S, V and R. B includes S and V. C includes none.
The first four names are files in the listed directories. Each pack name denotes
`examples/microservices/<name>/app/main.tetra`, including its imported library.

| Program | Directory for standalone files | Class |
| --- | --- | --- |
| `async_smoke.tetra` | `examples/async` | S |
| `core_async_smoke.tetra` | `examples/async` | S |
| `flow_grammar_surface_smoke.tetra` | `examples/flow` | S |
| `backend_sync_async_status_service.tetra` | `examples/microservices/backend/misc` | S |
| `compiler_async_interface_pack` | pack | S |
| `compiler_async_optional_pack` | pack | S |
| `compiler_async_slice_memory_pack` | pack | V |
| `compiler_async_slice_lane_memory_pack` | pack | V |
| `compiler_async_slice_shape_pack` | pack | V |
| `compiler_async_string_memory_pack` | pack | V |
| `compiler_async_optional_generic_string_pack` | pack | V |
| `compiler_async_resource_pack` | pack | R |
| `compiler_async_resource_wrapper_pack` | pack | R |
| `compiler_async_generic_resource_pack` | pack | R |
| `compiler_async_throw_resource_pack` | pack | R |
| `compiler_async_throw_resource_wrapper_pack` | pack | R |
| `compiler_async_throw_generic_resource_pack` | pack | R |
| `compiler_async_memory_pack` | pack | P |
| `compiler_async_throw_memory_ptr_pack` | pack | P |
| `compiler_async_optional_memory_ptr_pack` | pack | P |
| `compiler_async_generic_memory_ptr_pack` | pack | P |
| `compiler_async_enum_memory_ptr_pack` | pack | P |

The V count includes more than bare `[]u8`. It needs `[]i32`, `[]u16`, borrowed `[]bool`,
String views, owned results, optional/enum/struct payloads and monomorphized generic carriers.
For example, `slice_shape` consumes a slice across `await`; `slice_memory` copies a borrowed
input; `slice_lane_memory` also returns a borrowed boolean slice. Neither an allocation token
nor caller proximity proves those borrow lifetimes. Both options need an explicit retained
source proof for the admitted typed views. [S9]

The R count needs exact handle lifetime and cleanup plans, including wrappers and errors.
Those packs use legacy `task.i32`, `actor` and `task.group`. A must preserve their contracts;
it must not treat an i32 handle as the full-generation owned-result Task capability. Their
sync raw-allocation fallbacks do not prove that these resources are safe inside async frames.

The P class is a material limit. `compiler_async_memory_pack` has an `inout Int` across await.
The other four pass raw pointers through await, optional, enum, generic or throwing results,
then dereference them with `cap.mem`. Unknown pointer sources and caller-borrowed parameters
are not existing lifetime proofs. The raw Allocator/Allocation async-storage bans remain.
Removing an authority refusal must not silently admit these forms. [S9, S10]

There can also be later unrelated refusals. In particular, `flow_grammar_surface_smoke` mixes
async declarations with raw Memory, closure and Island code. Its accepted default first
refusal was `memrt_allocator requires canonical release lowering`. Its first v2 refusal was
async. No post-async build result has been measured. The 17/11 counts are source-shape targets,
not a claim that the first guard is the only remaining build failure.

## A. Complete the native authority chain

**Unlocks:** the planned 17 S/V/R programs, owned Task results, and the native Actor/Task
execution and teardown path. Land the owned `[]u8` Task carrier first. String and aggregates
of owned leaves need their own checked carriers before Task admission widens. The five P
programs stay refused unless a separate approved lifetime extension proves them.

Work, in dependency order:

1. Produce protected, result-parameterized source leaves from checked source. Bind exact
   source identity, physical ABI, result descriptors, owner tokens and all outgoing edges.
2. Construct scheduler, WorkerLocal, current record, composite arena, owner mapping, tickets
   and retained scope together. Authenticate each activation and revalidate the full Task
   generation and Memory pair before entering or resuming user code. Keep one scheduler.
3. Implement the genuine joined/drained/frozen terminal getter and every required receipt
   chain. Preserve physical domain close, unmap order, budget return and the evidence DAG.
4. Create and consume the final-image permit from those constructors and the unchanged
   linked image. Join actual source/runtime Code, relocations, startup and every role edge.
   Matching names, hashes, ordinary objects or a ready flag are insufficient.
5. Connect source type/resource facts, PLIR ownership and spawn/entry/publish/join/drop.
   Keep the full-generation affine handle and physical result token. Create caller ownership
   only after committed join. Keep BUSY/budget retries owner-preserving. Lift L8a only for a
   fully proved admitted worker carrier. Add typed failure and cancellation outcomes.
6. Add real async frames, suspension/resume code and compiler release dataflow. Cover live
   owner capture, consume arguments, result adoption, guarded reverse cleanup, frame release
   and exact resource carriers. Add typed-view lifetime proofs. Unproved forms keep refusing.
7. Validate real compiled source, then widen result shapes and publish only measured coverage.

**Rough size: 8-12 coordinated waves.** Estimate 4-6 for the native construction/terminal/permit
chain, 2-3 for the first Task result and async frames, and 2-3 for wider carriers, resource
lifetimes and acceptance. Some review can overlap. These are engineering estimates, not
measured throughput or dates. A wave means a bounded implementation, review and integration
round with the relevant owners available. Pointer/inout extensions are excluded.

**Contract successors needed:**

- Complete the result-parameterized Task successor, naming the frozen program registry
  section 3, Actor Language API sections 6/8, Task entry ABI, and Actor runtime result/close
  protocol as predecessors. Existing `task_owned_result_successor_v2.md` covers the first
  slice plan; a further successor must define native source outcomes and wider carriers.
  Do not change the predecessor's Int result header or use its legacy handle as the new one.
- Write a native async admission/lifetime successor to `async_owned_suspension_successor_v2.md`.
  Name Memory Language API sections 4/7/8, Task entry ABI and the integrated Actor runtime as
  predecessors. Define actual frame/claim/borrow proofs, not a readiness exception.
- The exact P68 dispatch/query, Kernel WorkerLocal and six terminal receipt contracts can be
  implemented unchanged. If a new continuation role, layout or digest edge is required,
  define a named successor to dispatch v2, Execution Kernel v1 and the applicable trust
  contracts before selecting it. Do not make an implicit profile change.

**Main risks:** this crosses compiler, scheduler, Memory, terminal receipts and linker trust.
A partial selection can run user code on the wrong owner, publish a partial result, release
twice, or tear down a mapping that a reader still uses. Receipt dependencies must remain
acyclic. Resource wrappers and borrowed views add compiler work beyond the four native gaps.
The longest risk is proving the whole selected route, not porting the existing transport.

## B. Process-owned, single-thread async frames without Task authority

**Unlocks:** the planned 11 S/V programs. It does not unlock the six R programs, the five P
programs, owned Task results or Actor/Task teardown. This is a proposed new route, not a route
that the current contracts already admit.

The caller owns a bounded frame chain in the process Memory owner. A compiler-generated main
driver can enter it and run continuations on the same authenticated main thread. It uses no
Task, ActorSlot, P61 row, helper pool or second scheduler. The frames cannot escape to another
execution owner. Main stays synchronous; the successor must define a checked driver call
that reaches async code for native tests. These 22 existing mains alone cannot test it.

The runtime must perform genuine frame-based suspension and resume, even when a child is
immediately ready. Lowering `await` to an ordinary call remains forbidden. Process ownership
is valid only for this separate process route. It cannot be substituted for a Task owner.

Work:

1. Define the process-only source/ABI profile, driver, bounds, owner identity, and exact
   allowed shapes. Reject calls from Actor/Task workers, escaping frames, foreign-thread
   completion, raw owner/capability capture, inout storage and resource-handle frames.
2. Build a closed native frame constructor and main-thread continuation driver. Store full
   owner and continuation identities, not reusable Memory authority in the frame. Reacquire
   and authenticate the active process pair before resumed user code. The existing Go model
   supports a process identity, but is not a native adapter or permission. [S11]
3. Prove constructor origin, actual continuation edges and final-image selection under an
   independent exact trust profile. No P68 or Task permit may be forged or reused. If the
   ordinary-image trust path cannot prove this family, keep it refused.
4. Add compiler release dataflow and exact native frame carriers. Start with the six S
   targets, then the five V targets. A caller-retained typed borrow needs a checked lifetime
   token: parent storage stays live and unchanged until every dependent frame has finished.
   An unwound parent must first stop all children and release each owner once. A String view
   must not become an invented String owner. Add the missing throwing `try await` birth proof.
5. Serialize resume, failure, cancellation and destroy through one native claim protocol.
   Drain the frame chain before process Memory teardown. Release unobserved results and the
   frames themselves. Prove the terminal scan sees zero live frames and allocations.
6. Run native acceptance for this profile and retain existing refusals for all other routes.

**Rough size: 4-6 coordinated waves:** 1-2 for contracts/native driver/trust origin, 1-2 for
owned/borrowed carriers and compiler plans, and 1-2 for terminal paths and native acceptance.
This excludes IO, timers, cross-thread readiness, concurrent execution and Task support.
Support for the five P programs would need a separate policy and lifetime work; it is not
counted. If parent lifetime proof or independent final-image trust fails, reduce admission
and report the reduced count. Do not report all 11 merely because scalar frames work.

**Contract successors needed:**

- A process-async successor must name `async_owned_suspension_successor_v2.md` and its Memory
  Language API/Task-entry/integrated-runtime predecessors. It defines a different execution
  family. The predecessor Task rules remain mandatory wherever Tasks are used.
- A main-continuation profile must name `execution_kernel_v1.md` and the Memory hidden-binding
  contract as predecessors. It must authenticate retained main identity and process lifetime
  without introducing a scheduler or treating saved user data as Memory authority.
- The applicable runtime-object/native-origin trust contracts need an exact construction and
  final-image binding for this new profile. The P68 private-query contract remains restricted
  to Actor/Task owners. Task registry and Int-result contracts remain unchanged and closed.

**Main risks:** a smaller route still needs new native authority, compiler ownership and
cleanup proofs. Holding the caller alive does not by itself prove all nested borrows safe.
It may hide missing native coverage behind examples whose mains never suspend. It establishes
a second async execution profile to maintain; some frame/compiler work can be reused for A,
but process-route authority cannot discharge Task-route authority. Users may mistake its
limited single-thread behavior for general Task/IO async support.

## C. Keep D4 and async parked

**Unlocks:** zero of the 22. Owned Task results and Actor/Task teardown also remain blocked.

Work is limited to retaining exact refusals, recording the four native gaps and classifying
new corpus failures. Keep `ASYNCV2001`, the synchronous-fallback guard and all owner/permit
checks. Do not add a bypass, dead-code exception or synthetic success receipt.

**Rough size: zero implementation waves.** A short evidence update is needed when related
source changes. There are no new contracts or successor documents to implement.

**Main risks:** the memory-everywhere objective remains incomplete. Default fallback does not
solve these 22 failures. The staged transport can be mistaken for a working source feature,
and later changes may keep rediscovering the same authority gap.

## Acceptance and decision

For A or B, count only compiled source that enters the selected native route on the real
provider. Run at least 1,000 cycles with flat RSS measured by a fresh-process helper under
the 1,600,000 KiB cap. Trace allocation births, transfers and releases; each allocation must
be released exactly once and nothing may remain live at exit. Transfer or caller adoption
is not a second allocation birth. Also verify one committed caller owner per successful
join/adoption, and none on failure or cancellation.

Test unobserved results, construction failure, cancellation before/after publication,
resume/cancel races, retry pressure and stale/double handle use. For A, include physical Task
domain close and all terminal receipts. For B, include parent unwind and whole-frame-chain
drain. Resume only the test process's evidence-stop checkpoints with SIGCONT. Recording
providers, Go models and private terminal scans are supporting tests, not native acceptance.

After runtime-object changes, run approved regen-trust and exact trust/oracle checks. Preserve
all successful accepted-CLI default build/exit/stdout/stderr rows. Newly proved admissions are
allowed under the current default-selection successor. No intended default observable change
is proposed for programs that already build.

**User decision requested:** A for one complete Task/async authority route; B for the bounded
11-program async subset while Tasks remain parked; or C to retain all current refusals.
The recommendation is A because the stated goal includes Task memory and teardown everywhere.
Choosing A does not authorize unproved pointer/inout suspension or performance work.

## Source anchors

Paths below are repository-relative. Line numbers describe the source inspected for this paper.

- **S1:** `docs/architecture/memory_runtime_default_selection_successor_v1.md`, policy and
  compatibility sections.
- **S2:** `.cache/memory-w3-20261011/w3-s08/wave9/parity-accepted.json`, `examples` array;
  `.cache/memory-w3-20261011/w3-s08/wave9/corpus-final-source-snapshot.json`, both snapshots.
- **S3:** `compiler/internal/buildruntime/actors/p68_source_entry_plan_v3.go:14-16,80-89`;
  `compiler/internal/actorprogram/dispatch_contract_v3.go:51-57`.
- **S4:** `compiler/internal/actorsrt/task_result_owner_port_v2.go:1120`;
  `compiler/internal/actorsrt/task_result_component_v2.go:13-15,39-64`;
  `compiler/internal/buildruntime/actors/actor_dispatch.go:166-172,201-204`.
- **S5:**
  `compiler/internal/buildruntime/trustedunits/actor_task_terminal_producer_candidate_v3.go`,
  lines 282-291 and 614-622.
- **S6:** `compiler/internal/linker/linkcore/p68_permit_v2.go:23-26,62-65,110-112`;
  `compiler/internal/linker/linkcore/p68_final_rx_static_v3.go:80-83`.
- **S7:** `compiler/internal/buildruntime/execkernel/actor_task_binding_v2.go:100-104`;
  `compiler/compiler_build_runtime.go:1301-1309`.
- **S8:** `compiler/internal/semantics/async_owned_suspension_v2.go:9-24,116-120`;
  `compiler/internal/lower/lower_expressions.go:1708-1749`;
  `compiler/internal/ir/ir.go:18-35`;
  `compiler/internal/semantics/release_lifecycle_dataflow_v1.go:12-19`;
  `compiler/internal/semantics/semantics_release_contracts.go:120-125,171-174`.
- **S9:** `docs/architecture/async_owned_suspension_successor_v2.md`, ownership, borrow and
  native-admission sections; pack `lib/*.tetra` files named in the coverage table.
- **S10:** `docs/architecture/memory_language_api_v1.md:192-220,392-430`;
  `docs/architecture/actor_language_api_v1.md:450-489,535-538`;
  `docs/architecture/actor_task_program_registry_v1.md:97-99`;
  `docs/architecture/actor_task_entry_abi_v1.md:175-187,680-706`;
  `docs/architecture/actor_runtime_v1.md:455-482`;
  `docs/architecture/actor_runtime_integrated_v1.md:599-624,701-745`;
  `docs/architecture/execution_kernel_v1.md:813-880`;
  `docs/architecture/actor_task_program_dispatch_v2.md:23-43,45-68`;
  `docs/architecture/task_owned_result_successor_v2.md:19-35,52-75,153-182`.
- **S11:** `compiler/internal/runtimeabi/async_resume_v1.go:30-39,95-100,122-138`;
  `compiler/internal/buildruntime/memrt/linux_x64_v2_domain_owner.go:9-15`.
