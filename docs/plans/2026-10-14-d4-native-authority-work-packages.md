# D4 route A: native authority work packages after Wave 11 stage 1

Work packages A, B and C can start in parallel. Selection and source admission remain closed
until their outputs join in one retained compiler/linker transaction. No package can certify
another by accepting a name, hash, caller flag or synthetic receipt.

The controlling successors are `task_owned_result_native_source_successor_v3.md` and
`async_native_admission_lifetime_successor_v3.md` in `docs/architecture`. Their frozen
predecessors remain authoritative for unchanged layouts, worker/ticket conventions and
terminal order. No allocator performance work is included.

## Stage-1 interface and limits

`BuildTaskOwnedSourceLeafV3` in `compiler/internal/buildruntime/actors` produces an unselected
artifact from checked source, verified PLIR, named logical identity and the physical owner-token
ABI. It directly compiles one positive-constant `return core.make_u8(N)` body. Other bodies
remain refused. The code begins with the exact row LEA, repeats native context checks and writes
an immutable native candidate before READY. It never calls an ordinary source-body adapter or
the public v2 transport publisher from the user stack.

The artifact retains its complete object, source/PLIR/physical identities, external edge
bindings, relocation manifest and a deferred locator Code LEA. Getters return copies.
`VerifyReplayV3` recompiles and compares the complete artifact. It is necessary replay evidence;
it is not proof that an arbitrary caller supplied authentic compiler-owned checked source.

The first artifact has one Task P61 row. General registry batching needs a source-owner
extension that proves the full canonical input set and each exact row placement. Do not copy
or relabel the single-row object to join a different registry.

The startup locator page has no public symbol. Its deferred leaf reference must bind to the
same constructor-owned page that startup fills, seals and rehashes. It cannot resolve through
a named RData exception. The source's existing Memory query remains upstream in the exact Task
validator; the leaf does not add a third private-query edge.

## A. One authenticated Task owner construction

**Owner to assign:** one runtime/scheduler editor. This package owns native construction and
activation. It does not own source-leaf emission, terminal receipt publication or permit creation.

**Exclusive new files:**

- `compiler/internal/buildruntime/actors/task_owner_constructor_v3.go` and its tests.
- `compiler/internal/buildruntime/execkernel/task_owner_binding_v3.go` and its tests.
- `compiler/internal/actorsrt/task_owner_scheduler_v3.go` and its tests.
- `compiler/internal/runtimeabi/task_owner_construction_v3.go` and its tests.

**Existing regions assigned to A only:** protected successor entry/dispatch regions in
`compiler/internal/buildruntime/actors/actor_dispatch.go`; the new-route portion of
`compiler/internal/buildruntime/execkernel/actor_task_binding_v2.go`. Keep predecessor builders
and `SelectKernelMemrtBindingV1` unchanged. Do not edit stage-1 leaf files or legacy port cells.

Deliverables:

1. A closed native constructor for Runtime owner 3, the exact composite mapping, Task owner
   rows, one scheduler, WorkerLocal/current record, ticket arena, activation descriptors and
   retained scope cleanup owner. Bind complete physical/mapping/lifecycle generations and
   budgets. Derive addresses with checked arithmetic before dereference.
2. A protected fresh-entry caller in the exact P68/P61 convention. Fresh entry presents
   dispatch count zero to the validator; that validator alone commits zero to one. The
   current model's early increment cannot be repaired by accepting or decrementing one.
   Resumption uses its authenticated saved continuation rather than invoking a fresh leaf.
3. Exact private-query/context joins and Task-slot pair creation before execution. Never
   load the scheduler from the port's private Data cell or reinterpret legacy R15 as
   WorkerLocal. Do not substitute a process/default pair for a Task binding.
4. Precharge payload and candidate/public-result capacity, write the owned-region variant
   and digest, and preserve full scope/Task identities. Use the 128-byte candidate and
   136-byte first-carrier reserve. The user-stack leaf writes only the candidate. Implement
   the Kernel handoff and retained-scope scheduler finalizer as separate ownership phases.
5. Native claim/lease operations that B can consume for scope drain, worker join, domain
   close and immutable census access. A model snapshot cannot replace these native endpoints.

**Output to B/C:** constructor-owned object set, exact object/Code identities and call-edge
inventory; owner/mapping/ticket geometry; native lease/getter ABI; retained scope/worker shutdown
transaction; complete source-artifact/P61 input set. No exported `ready bool` is an authority.
Use opaque, unforgeable in-process construction state; serial digests are comparison inputs.

**Acceptance:** real native construction and activation; wrong worker, row, ticket, generation,
pair, mapping and duplicate entry all fail before source allocation. Record every native
allocation and rollback. Prove cancellation and handoff stop old-reader authority. Until B/C
join, this evidence is isolated construction evidence and cannot admit a Tetra Task program.

**Approximate size:** 2-3 coordinated waves, dependent on current Kernel/owner constructors.

## B. Genuine native terminal join and six receipt chains

**Owner to assign:** one teardown/terminal editor. B owns native terminal operations and
receipts. It does not mutate A's scheduler construction or C's final-image permit logic.

**Exclusive new files:**

- `compiler/internal/buildruntime/trustedunits/task_terminal_producer_v4.go` and its tests.
- `compiler/internal/buildruntime/execkernel/task_terminal_join_v3.go` and its tests.
- `compiler/internal/runtimeabi/task_terminal_join_v3.go` and its tests.
- `compiler/internal/actorsrt/task_candidate_finalize_v3.go` and its tests.

Keep `actor_task_terminal_producer_candidate_v3.go` unselected and its public BUSY gate intact.
Keep the development coordinator's synthetic boundary and `PromotionVerdict=false`. Implement
a distinct production constructor instead of turning either candidate/model into authority.

Deliverables:

1. Native joined/drained/frozen getter derived from A's exact retained shutdown transaction,
   including same worker/mapping/lifecycle generations and the actual happens-before join.
   Reject caller-provided flags, detached scans and arbitrary source-address lists.
2. The scheduler-stack scope-owner claim sequence and candidate choice. Authenticate the
   complete candidate, freeze the cause, and drop an unselected success on failure/cancel.
   Preserve physical tokens. Drop unobserved results once; never drop caller-moved results.
3. Exact Task-domain close, pending-release drain, ticket/scope retention and budget return.
   BUSY/nonempty must keep the same pair and lease protocol. Never force reclaim to pass close.
4. All six integrated-runtime terminal groups and required child unmap/charge receipts in
   numeric order. Bind source extents before reads; never read a child mapping after unmap.
   Preserve the Actor proof -> Runtime-handle-3 -> Runtime proof evidence DAG.
5. Freeze the exact mappings and counters before producing the native proofs. Bind whole-VMA
   permissions, absence of writable aliases and final Memory/external teardown order.

**Output to A/C:** closed native producer object/Code and edges; native terminal getter ABI;
exact six group receipts, mapping generations, inventory roots and external proofs; a retained
single-use terminal transaction. Native ownership proves them; receipt hashes alone do not.

**Acceptance:** successful drain and all six groups; unjoined, allocation-failed and cancelled
Task candidates; duplicate cleanup, live/pending/nonzero-pair and wrong-generation refusal.
Count births/releases for candidates, envelopes, payloads, scopes and runtime allocations.
Native private census helpers or the former public BUSY test are not terminal success evidence.

**Approximate size:** 2-3 coordinated waves. B can implement exact receipt builders and failure
tests first; its positive native getter/join tests depend on A's native operations.

## C. Closed compiler origin and final-image permit

**Owner to assign:** one linker/trust integrator. Coordinate generator/registry changes with
their existing exclusive owners. C does not edit A/B files or trust generators owned elsewhere.

**Exclusive new files:**

- `compiler/internal/linker/linkcore/task_source_leaf_origin_v3.go` and its tests.
- `compiler/internal/linker/linkcore/task_authority_permit_v3.go` and its tests.
- `compiler/compiler_task_authority_origin_v3.go` and its tests.

**Existing region assigned to C only:** the final production-creator join in
`compiler/internal/linker/linkcore/p68_permit_v2.go`. Preserve every preceding check and retain
the denial for any incomplete input. Only the closed creator can produce ready single-use state.
The compiler runtime-selection hook is reserved for final integration, not A or B independently.

Deliverables:

1. Bind actual compiler-owned checked source, release/PLIR/physical evidence and stage-1
   replay to each emitted leaf. Authenticate every P61 row and source constant, token lane,
   result/transfer descriptor, Code extent and actual outgoing edge. A public builder or
   arbitrary checked-model value cannot create source-origin permission.
2. Close the same-image object set: all six provider roles, exact validators/query and both
   query call sites, startup, A's scheduler/callers, source leaves, tickets/arena, locator page
   and B's native terminal objects. Prove exact target bytes and every decoded edge, including
   returns, indirect targets, syscalls, local helpers and cross-role ABI. Observations are not
   replacements for these proofs.
3. Bind all ordinary/private/NOBITS placements and permissions through one retained link
   transaction. Patch each source's first row LEA and deferred locator LEA to its exact final
   target. Reject extra, missing, overlapping, interior, stale or substituted fixups. Prove
   loader origin, immutable page lifetime and no writable aliases.
4. Consume a final-image permit once, including failure, and reject changed objects/image
   bytes afterward. Join B's terminal construction; do not infer native join from byte hashes.
   Preserve acyclic digest construction and all current trust/registry/pin boundaries.

**Needs from existing owners:** closed exact trust-generator registration and any new authority
schema/registry rows, through their approved constructors and restamping workflow. Request the
specific source/identity/edge inputs, not a generic allowlist or weakened oracle expectation.

**Acceptance:** complete closed image can produce one permit; missing/foreign source, role,
owner constructor, terminal getter, edge, mapping or permission must deny. Mutate bytes and
placements before/after retention and prove refusal. Stale/second permit use must deny. Full
source admission tests wait for A/B and the later checker/PLIR/caller-consume integration.

**Approximate size:** 2-3 coordinated waves. Source replay, edge/placement and negative tests
can start now. Positive permit creation depends on both A and B.

## Join and later source admission

Dependencies are A -> B's positive native join, and A+B+stage 1 -> C's positive final permit.
Each editor can prepare its constructors and negative tests independently. Keep private types
and explicit receiver ABIs at those joins; publish immutable interface receipts before shared
hook edits. Serialize those edits and generated trust work through the assigned owners.

Only a later integration assignment may select the combined route and connect checker/PLIR
conditional births and affine consumption, spawn/join/drop lowering, typed source outcomes and
the carrier-specific L8a lift. It must preserve accepted default build/exit/stdout/stderr rows.
No package above may broaden unsupported source bodies or async/pointer/inout admission.

Before admission, run the complete real-provider source acceptance: 1,000 cycles with flat RSS,
unjoined/failed/cancelled results, births = releases, zero live owners at exit, physical close,
all terminal receipts, the 1,600,000 KiB cap and own-PID SIGCONT evidence-stop handling. Run
approved regen-trust after runtime changes and exact trust/oracle checks. No partial package
can label that acceptance complete.
