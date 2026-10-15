# Native async admission and lifetime successor v3

## Status and predecessors

Wave 11 chooses route A: async uses the complete native Task execution authority. This is the
native admission and lifetime successor to `async_owned_suspension_successor_v2.md`.
It specifies proof obligations. Stage 1 admits no suspension and selects no async runtime.
`ASYNCV2001`, `ASYNCV2002` and `ASYNCV1001` remain for every unproved source/backend route.

Additional predecessors remain unchanged:

- `memory_language_api_v1.md`, sections 4/7/8: ownership, hidden pair and terminal lifecycle.
- `actor_task_entry_abi_v1.md`: validated invocation, span and ownership-commit rules.
- `actor_task_program_registry_v1.md`: checked named entry and registry identity.
- `actor_task_program_dispatch_v1.md` and `actor_task_program_dispatch_v2.md`: P68 entry,
  continuation origin, exact ActorSlot/P61/WorkerLocal context and private-query restrictions.
- `actor_language_api_v1.md`: affine scope/Task handles and cooperative outcomes.
- `actor_runtime_v1.md` and `actor_runtime_integrated_v1.md`: immutable candidates, physical
  close, joined workers and every terminal receipt.
- `execution_kernel_v1.md`: one scheduler, tickets, WorkerLocal, handoff and thread lifecycle.
- `task_owned_result_successor_v2.md` and `task_owned_result_native_source_successor_v3.md`:
  full-generation Task result identity, token carrier and committed caller adoption.
- `runtime_object_trust_manifest_v1.md` and `runtime_object_trust_native_origin_successor_v2.md`:
  closed producer origin and final-image proof.
- `memory_runtime_default_selection_successor_v1.md`: default tries the fully proved v2 route.

No process-only alternative, synchronous await substitution, second scheduler or thread pool
is introduced. No AST wire field changes or frozen ABI reinterpretations are permitted.

## Exact admitted continuation

Admission is per proved shape and continuation. Bind checked named source, source-body identity,
logical/physical CallABI, exact release and frame layouts, owner-token lanes, initialization
guards, native entry/resume/cancel/destroy Code and all source/runtime edges. Recompile and
compare the complete object and retained final-image transaction before creating permission.
Metadata or an unkeyed frame digest alone cannot supply code-origin or execution authority.

An async continuation runs only on its exact Task's authenticated execution context. Entry and
resume authenticate full Task/owner generations, P61 identity, activation ticket, current
record, WorkerLocal and lifecycle. The scheduler owns the readable mappings and claim state.
It must not convert a stale generation, different scope or different worker into a ready frame.

The frame retains full owner identity and authenticated continuation/layout identities. It
never stores reusable domain/allocator authority. Before resumed user code, resolve and validate
the Task's current exact pair through the approved owner route. A saved pair, process pair,
worker-default domain, TLS value, closure field or user integer cannot replace that proof.

## Frame ownership transaction

Each live owner has one entry with its value words, descriptor, physical allocation tokens,
guards and live state. Cleanup obligations remain live even if the continuation has no future
read. Borrowed aliases do not create owners or release entries. The frame allocation itself
has a separate owner and release obligation.

Prepare validates the complete context, layout, continuation and every entry, and reserves all
bounded resources before ownership changes. Refusal leaves the running function's owners and
arguments unchanged. Commit moves live entries into the retained frame and clears their source
live states before suspension is published. There is no partly suspended owner.

An awaited consume transfers only on committed child invocation. Successful results move and
are adopted only on committed transfer. Failure and cancellation create no success owner.
An unobserved child result stays with its producer until transferred or released.

## Claim and terminal paths

One authenticated native claim protocol controls resume, completion, failure, cancellation and
destroy. A claimant must exclude continuation readers before releasing storage. A cancellation
request by itself is not a release claim. Repeated terminal processing cannot repeat committed
payload release. Generation/epoch exhaustion refuses or retires before reuse.

Completion transfers the admitted result and reverse-releases all other initialized live
entries. Failure transfers only its admitted error carrier and cleans the rest. Cancellation
cleans all retained entries. A successful drop clears its live state; a release contradiction
is fatal with evidence retained. Release the frame only after transfer/cleanup completes and
no continuation or completion producer can access it.

The Task candidate, scope membership, public completion, physical domain close and final mapping
receipts remain separate phases. Neither frame destruction nor a successful result move proves
that workers joined, queues drained, all domains closed or mappings froze.

## Borrow lifetime proof

An admitted borrow must name its exact source and prove that source remains initialized and
unchanged until every possible continuation reader has finished. An immutable static source
can supply that proof. A retained owner can supply it only through a checked native lease that
prevents intervening consume, release, overwrite or result transfer.

For a typed caller view, the owning parent frame and its dependency chain must be retained.
Parent unwind first stops and claims dependent children, then cleans them before releasing
parent storage. Validate the same source token/generation on resume. The lease must not extend
an owner beyond its scope or produce another allocation owner. Apply these rules to fields,
aliases and borrowed results as well as direct locals.

A caller-borrowed parameter, raw pointer, inout reference or nearby live caller alone is not a
proof. Raw Allocator/Allocation, capability/consent capture, unsupported external resources,
unproved closures and recursive collection carriers keep their existing storage refusals.
Pointer/inout suspension needs a separate approved extension. Stage 1 lifts no borrow check.

## Compiler and runtime integration

The checker must produce conditional birth/consume facts keyed by existing nodes. PLIR must
verify complete frame transfer, cleanup, guarded result adoption and one winning claim. Extend
the release analysis to proved async functions; do not delete the current async exclusion and
assume ordinary synchronous cleanup suffices. Lowering must emit actual native frame operations
and suspend/resume edges. An async marker on an ordinary call is not an adapter.

New exact carriers can replace a refusal only when all native joins exist. Unknown AST forms,
layout/token mismatches, missing source authority and unsupported shapes remain precise
check-time refusals. Main stays synchronous. Typed Task entry/result admission is independent
and remains closed until its own successor chain is complete.

## Required evidence

Execute compiled Tetra that actually suspends/resumes on the real provider. Existing corpus
mains that use synchronous fallback functions cannot prove this path. Cover live-owner capture,
consume arguments, owned result adoption, typed errors, cancellation races, parent unwind,
unobserved results, frame destruction and stale/double claims.

Run at least 1,000 cycles with flat RSS in fresh-process measurements under 1,600,000 KiB.
Trace each allocation birth and release, distinguish moves from allocation births, prove one
release per allocation and nothing live at exit. Resume only the test's own evidence-stop PIDs
with SIGCONT. Require complete terminal and final-image joins and unchanged accepted default
observables. Go models, recording providers and byte scans are supporting evidence only.
