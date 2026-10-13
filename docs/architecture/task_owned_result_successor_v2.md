# Task owned-result successor v2

## Status and predecessors

This is the explicit `--memory-runtime-v2`, linux-x64 successor for a Task
whose named, zero-capture entry returns one owned value. Its predecessors are
`actor_task_program_registry_v1.md:97-99` (Task entries return `Int`) and
`actor_runtime_v1.md:455-482` (result publication, transfer and physical close).
Their bytes and their existing Task APIs remain unchanged.

The native transport, full-generation handle adapters, slice entry adapter and
construction-failure finalizer are implemented as unselected components. Their
tests use a recording Memory provider. The successor is **not selected for
source programs**. These components and their fixtures do not grant Task entry
authority. Source admission stays refused until the complete route is proved.

## First carrier

The first lowering plan supports one owned `[]u8`. The logical value has two
64-bit words: pointer and length. The physical carrier has a third 64-bit word,
the allocation token. Its private envelope has a 64-byte header, one 48-byte
transfer entry, and 24 result bytes: 136 bytes in total. The token must stay
paired with the pointer throughout publication, join, drop and caller release.

The length is bounded by the generated plan and the Task's actual budget.
An empty slice needs its allocator's exact physical allocation and logical
charge proof; inventing a token or a zero-byte transfer entry is forbidden.
The transport bounds are 256 entries and 8,388,608 logical bytes. Those bounds
do not admit wider result shapes.

Owned `String`, aggregates of owned leaves, other slice element types,
recursive nested collections, borrowed results, captured closures, async
entries and owned error payloads remain refused until their exact physical
carrier and release plans exist. The shape planner reports the unsupported
result type. No default-lane admission changes are intended.

## Entry and ownership proofs

The successor needs a result-parameterized Task entry ABI, distinct from the
predecessor's `TaskEntry<P,E>` ABI. It must bind the entry, result descriptor,
transfer plan and complete Task generation. An ordinary call, a string name,
a constructor snapshot or a process-root pair cannot supply that proof.

`TaskOwnedEntryABIV2` binds the result and transfer descriptors independently.
The internal entry adapter takes four full words: the Task domain, allocator
authority, slot and generation. Its ordinary worker call passes the first two
words and receives pointer in RAX, length in RDX and token in R8. The checked
plan refuses a missing token lane, a borrowed result, a throwing entry or a
worker with effects beyond `alloc, mem`. A throwing entry's source outcome
carrier remains unbound; a failed native publication is handled separately.

The successor handle occupies 16 bytes: slot and complete generation. It is an
opaque, compiler-owned, scope-subordinate affine type parameterized by `[]u8`.
The native adapters validate both words before any result claim. They never
return the legacy packed i32 reference as a successor handle. Committed join
or drop clears both words; a refusal keeps them intact. The source resource
classifier and conditional birth facts are not yet connected.

The internal adapter is not the protected P68 source leaf. The P68 role still
requires its exact row, ActorSlot and authenticated WorkerLocal convention.
Its source-origin and entry-permit joins must be complete before selecting the
ordinary worker call or admitting the result-parameterized source operations.
The unselected names are `task_spawn_owned_v2<[]u8>`,
`task_join_owned_v2<[]u8>` and `task_drop_owned_v2<[]u8>` in `core`.

The worker runs with the Task's authenticated owner pair. The result remains
Task-owned until join commits the declared Memory domain move. Join uses the
awaiting caller's exact owner pair and creates one source-language result
owner only after a successful move. It returns the same physical token; it
does not create a second allocation. BUSY and BUDGET restore READY without
publishing a caller owner. A second join or drop refuses the consumed handle.

The default-lane L8a allocation guard stays. Explicit v2 can lift that guard
only for a successor entry with the admitted result shape and complete owner,
carrier and release proofs. The current component does not lift it.

The internal acquire adapter returns `(pointer, length, token, status)` in
RAX, RDX, R8 and R9. It reads its private output only after committed join.
Every refusal returns zero in all three value words and retains the handle.
This physical result is not a source birth. The checker and PLIR must attach
the caller's release plan only on the status-zero path, and must keep or return
the affine handle on a retry. Failed/cancelled source outcomes still need their
own terminal carrier and handle-consumption proof.

## Publication and teardown

The scheduler-stack finalizer authenticates the full generation and claims
TASK_OWNED to TASK_FINALIZING. Begin refuses malformed bounds, stale identities
and an undersized envelope before any claim. Entries must be ordered, distinct
and non-interior; neither envelope is a transfer entry. The finalizer constructs
the value, reverse-releases payload owners, scrubs and finishes the payload
envelope, clears that allocation record, updates the result root and owner
digest, then publishes TASK_RESULT_OWNED and READY.

Join preflights identity, capacity, alignment, nonalias and destination budget.
It moves the declared owned allocations before copying the physical carrier.
Drop releases the entries in reverse order. Both release the result envelope,
clear its record and root, update the digest, publish DOMAIN_CLOSE_REQUESTED,
and publish CONSUMED last.

A Task that is never joined, cancelled or failed cannot leave a live result
behind at teardown. The retained scope owner drops an unobserved published
result. A failed or cancelled finalizer must release any constructed result
before it publishes a terminal outcome that carries no successful result.
An entry failure is not permission to reclaim an allocation already moved
to the caller. Exactly one result owner must win join or teardown.

`task_result_abort_v2` claims the current full-generation Task's OPEN,
PUBLISHED or not-yet-started result. It reverse-releases only registered
entries, drops any retained payload, scrubs and drops the result envelope, and
publishes DOMAIN_CLOSE_REQUESTED and CONSUMED. The entry adapter separately owns a
value until entry registration succeeds. If begin or entry refuses, it drops
that value through its exact Task pair before aborting the envelopes. An empty
constructed allocation is released, but is refused as a successful carrier.
Raw release contradictions are owner-fatal and retain the teardown evidence.

The unselected terminal hook invokes abort for a cancelled or failed successor
Task before publishing CLOSED. It recognizes a prior abort without interpreting
the cleared result as legacy slots. A 40-byte predecessor envelope keeps the
predecessor path. Result release and physical domain close remain separate.

Physical close remains separate. The exact retained scope owner authenticates
the Task generation and takes the close lease. Raw BUSY or DOMAIN_NOT_EMPTY
restores REQUESTED at the same epoch, releases the lease, and leaves pair,
digest, slot and child reference intact for a retry. It must not reclaim live
allocations to force close. Only raw OK clears authority, then domain, scrubs
the owned region, and publishes EMPTY. STALE and unknown statuses are fatal
with evidence retained.

## Native component boundary

`BuildTaskResultTransportComponentV2` emits begin, entry, publish, join, drop,
the sized-spawn wrapper and the owner-side activation/terminal/consume adapter.
It also emits the full-handle adapters, current-Task pair guard, bounded slice
publication adapter, abort and unregistered-value release helper.
It checks the main canonical ActorSlot/composite layout. Its private legacy
scheduler adapter is not the canonical ActorSlot and does not change its fields.
The ordinary main Actor builders do not select it. External scheduler, shadow,
ticket and current-record suppliers still need constructor-bound integration.

The component preserves the legacy 40-byte result gate. Header value 2 alone
does not identify a v2 envelope: size must also be at least 64 bytes. Legacy
JOIN cannot copy a v2 carrier. Legacy DROP delegates to transport drop, and a
later authenticated DROP performs physical close without releasing the result
a second time.

The constructor's byte validator is a construction check. It does not extend
an RTM trust root, issue a native entry permit, or authenticate a caller.
Fixture Memory stubs test emitted control flow and argument transport. They
do not prove the real Memory provider, a scheduled source worker or the source
release lifecycle.

## Native owner-route proof boundary

The protected source leaf must enter with EDI as the entry ID, R10 as the
exact ActorSlot, R11 as the exact P61 row, and R15 as the authenticated
WorkerLocal. Its first instruction must load the exact P61 row into R11.
The leaf must authenticate and load the Task pair before source allocation.
It must materialize the complete physical result before returning READY0.
The four-argument ordinary entry adapter is not this source leaf.

One constructor must bind the source leaf, scheduler, current-record lookup,
composite arena, activation ticket and retained-scope cleanup owner. Separate
byte-equality checks on these objects cannot bind their execution contexts.
The private scheduler cell in the transport component is not proof of the
current WorkerLocal, and a legacy R15 scheduler pointer cannot replace it.

The current terminal candidate deliberately returns BUSY before reading a
source. Its private scans check byte predicates; they cannot prove that
workers joined, queues drained, mappings froze or every cleanup owner finished.
Only a native constructor-owned terminal getter can supply those facts. Its
complete receipt chains must remain joined to the exact final image.

The current P68 permit preparation rejects the incomplete source, role Code,
scheduler, startup, leaf and edge closure. The retained ordinary placement and
final RX observations do not create that permit. A successor selector must
consume the complete terminal and final-image joins before accepting the
successor objects. No selector may replace these joins with names, digests,
caller flags or the development terminal model.

These joins are not implemented. Source admission remains refused. The native
transport fixture evidence does not discharge this boundary.

## Required acceptance before source admission

1. Connect the successor Task entry/checker facts without changing frontend AST
   fields, and carry the full physical token through spawn, publication and join.
2. Bind the selected native owner runtime to main's current constructor/permit
   route, with no unproved process-root substitution or legacy r15 reinterpretation.
3. Run 1,000 compiled Task spawn/join cycles under the 1.6 GB cap. Trace every
   allocation birth, move and release, including Task envelopes and caller cleanup.
4. Run unjoined, cancelled and failed Tasks. Each born result must be released
   exactly once before Task teardown; moved results belong only to the caller.
5. Resume only the test's own SIGSTOP evidence checkpoints with SIGCONT. Verify
   no read after release, no growth, and an unchanged default-lane baseline.
