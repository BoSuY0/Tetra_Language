# Result-parameterized Task native source successor v3

## Status and predecessors

Route A was chosen for Wave 11. This successor defines the native source boundary for a named,
zero-capture Task that returns one owned value. Stage 1 produces unselected source leaves.
It does not admit a source Task, lift L8a, select a runtime or create a linker permit.

Predecessors, whose bytes and existing APIs remain unchanged:

- `task_owned_result_successor_v2.md`: first slice transport and full-generation adapters.
- `actor_task_program_registry_v1.md`, section 3: TaskEntry consumes P and returns Int.
- `actor_language_api_v1.md`, sections 6-8: Task scope, outcomes, sendability and physical ABI.
- `actor_task_entry_abi_v1.md`: invocation validation and ownership linearization.
- `actor_runtime_v1.md`: result transfer/close and immutable candidate handoff.
- `actor_runtime_integrated_v1.md`: terminal join and all six receipt chains.
- `actor_task_program_dispatch_v1.md` and `actor_task_program_dispatch_v2.md`: protected source
  leaves, exact execution context, private Memory query and same-image origin.
- `execution_kernel_v1.md`: WorkerLocal, tickets, stack handoff and thread join.
- `memory_language_api_v1.md`: exact hidden Memory pair, ownership and lifecycle.
- `runtime_object_trust_manifest_v1.md` and `runtime_object_trust_native_origin_successor_v2.md`:
  closed producer origin and final-image construction.
- `memory_runtime_default_selection_successor_v1.md`: selected-v2 admission and default fallback.

## Source and result identities

The successor entry is parameterized by payload, result and error. Its identity binds the
canonical named monomorphized FunctionContract, result ownership, logical and physical ABI,
release descriptors, transfer plan and exact source body. A signature digest alone does not
bind source constants or outgoing calls. Checked source, emitted bytes and their complete
edge/fixup inventory must be replayed together before final-image permission.

The first carrier is owned `[]u8`: pointer and length plus its physical allocation token.
It has 24 physical bytes. It uses one 48-byte transfer entry in the existing 136-byte public
transport envelope. The source token stays paired with its allocation. A join moves that
allocation; it does not allocate a replacement or invent a second allocation birth.

The first native leaf producer may refuse source bodies beyond its proved subset. Such a
refusal does not widen language admission. Empty allocations, other element types, String,
aggregates, owned errors, borrowed results, generic entries, captures and async entries need
their own exact carriers before admission. No default/legacy handle may substitute.

A successor handle contains an owner handle and the complete nonzero u64 Task generation.
The owner handle is the ActorSlot ordinal plus one, in 1..4096. The handle is affine and
subordinate to its scope. This v3 identity is distinct from the unselected v2 adapter's legacy
slot projection and from packed i32 handles. Join/drop consume it once, only on committed claim.

## Protected leaf convention

The leaf implements the existing P68 TASK_LEAF role exactly:

```text
EDI = dense P61 entry id
R10 = exact ActorSlot at composite offset zero
R11 = exact immutable P61 row
R15 = authenticated current WorkerLocal
first instruction = seven-byte RIP-relative LEA R11 of this leaf's exact P61 row
return = EAX READY(0), high RAX zero, only after a complete candidate exists
invariant failure = direct P68 fatal, no source value and no unwind
```

The specialized leaf is the named source body. It cannot call an ordinary version of that
body as an entry adapter. An ordinary callable copy, if needed later, has a separate symbol
and ABI. Local native verification helpers remain owned Code; they grant no independent entry.

Before source Memory work, repeat the worker, locator, range, ticket, full generation,
lifecycle and P61 checks required by the predecessors. Require the carried R10 to equal the
worker's current record and the reconstructed composite address. Validate the Task owned
region, its digest, result descriptor, precharged allocation and EMPTY completion. Load the
pair from the authenticated Task slot. The upstream kind validator's exact private query must
have proved that pair; process-root, worker-default, TLS-domain and user-pair substitution
remain forbidden. The leaf does not add a private-query call or change the provider roles.

Every source/runtime edge and every data reference must have an exact retained target identity
and patch site. A locator site is a deferred reference to the closed startup locator page,
not a public relocation that can resolve an arbitrary same-named object. Stage 4 must bind it
to the sealed page in the retained final image. An unpatched object is not executable authority.

## Immutable native candidate

`TaskSourceCandidateV3` occupies the first 128 bytes of the already precharged result allocation.
The first carrier still reserves 136 bytes. Its final eight bytes remain zero. The candidate
and public transport are different phases; the scheduler finalizer converts the candidate
only after authenticating and claiming the frozen ownership protocol.

| Offset | Field |
| ---: | --- |
| 0 | ABI u32 = 3 |
| 4 | candidate bytes u32 = 128 |
| 8 | outcome u32: success=1, source_failed=2, construction_failed=3, cancelled=4 |
| 12 | reserved u32 = 0 |
| 16 | owner handle u64, ActorSlot ordinal plus one |
| 24 | complete Task generation u64 |
| 32 | exact result descriptor digest, 32 bytes |
| 64 | exact transfer plan digest, 32 bytes |
| 96 | success pointer u64 |
| 104 | success logical length u64 |
| 112 | success allocation token u64 |
| 120 | typed failure/cancellation detail u64; zero on success |

Prepare proves capacity, nonalias, full owner identity and a zero candidate before any source
allocation. Source execution keeps each newly constructed owner until candidate commit.
Recheck the same owner, lifecycle, ticket, region and allocation tuple before candidate writes.
Write all fields, then write the outcome last. READY can return only after this commit.
The candidate is immutable after handoff. Its outcome word is not public completion authority.

On success, exactly one token-bearing result belongs to the Task candidate. On recoverable
allocation failure, the provider's complete output span must be zero and no owner is born;
materialize `construction_failed` with the exact bounded packed Memory status. Accept only
resource exhaustion, budget pressure and a valid positive OS detail. ABI, owner, status or
release contradictions remain fatal with evidence retained.

`source_failed` carries the entry's checked E representation. The first producer remains
nonthrowing until that error representation has a proved native path. `cancelled` carries the
closed cancellation cause. The stage-1 leaf does not arbitrate a racing cancellation or claim
scope membership; those are scope-owner operations. Unsupported error/cancel construction
must refuse rather than use an Int placeholder or a caller-provided status.

## Handoff, finalization, join and teardown

The running Task writes only immutable candidate bytes. It does not claim BUILDING, construct
the public result, publish CLOSED, or call the existing v2 public transport publish path from
its user stack. This preserves `actor_runtime_v1.md:1167-1182,1201-1228` and Kernel handoff.

The scheduler-stack scope owner validates the complete candidate and full generations, closes
the first cause, claims membership/lifecycle/owned region, and selects success, error or
cancellation. It drops an unselected constructed success before publishing a nonsuccess
outcome. It reverse-drops payload owners and preserves the existing release/receipt order.

Join preflights the caller's exact owner, capacity and budget before claim. Caller ownership
begins only after committed domain move and result copy. BUSY and budget refusal preserve the
same Task and candidate. Drop, scope finish, failure and cancellation release unobserved
results exactly once. They never release a result already moved to the caller.

Physical close remains separate. The retained cleanup owner must drain pending releases,
close the exact Task domain, clear authority before domain, and retain slot/scope membership
until that close succeeds. No forced reclaim may make a nonempty domain appear empty.

## Admission and acceptance

Admission requires all four joins: this protected source construction, one authenticated owner
runtime, a native joined/drained/frozen terminal producer, and a consumed final-image permit.
Source-leaf bytes, a hash, a unit-test fixture or an ordinary object requirement are not permits.
The current refusal remains until every join is complete. L8a lifts only for a proved carrier.

Then run compiled source on the real provider: at least 1,000 spawn/join cycles with flat RSS,
unjoined/failed/cancelled Tasks, allocation and ownership-transfer tracing, exactly one release
per allocation birth, and nothing live at exit. Use the 1,600,000 KiB cap and resume only each
test process's evidence-stop checkpoints with SIGCONT. Preserve accepted default observables.
Wider carriers require separate measured acceptance. Allocator performance is outside scope.
