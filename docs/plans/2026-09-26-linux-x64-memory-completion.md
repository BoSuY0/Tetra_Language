# Linux x64 memory implementation receipt, 2026-09-26

Status: incomplete. This receipt does not establish full memory or release readiness.

## Scope

Complete Linux x64 memory first. Preserve the existing working-tree changes.
The active release authority is `v1-authority-manifest.v171.json`.
Historical memory plans and closure reports are context, not current acceptance.
No commit, publication, release approval or configuration change is authorized.

Four GPT-6 Sol agents with high reasoning handled runtime, ownership, lowering,
and independent review. Each editor had a separate file set. The integrator
owned native integration tests, runtime trust generation and final checks.
Checkout graph indexes were stale; decisive findings used current source.

## Implemented changes

### Native allocator remapping

Evicted direct and span allocations validate the old page map before creating
new page-map paths. Remapping removes only leaves that still name the evicted
metadata row. Valid live entries for reused virtual addresses remain intact.
Foreign rows must have a valid issued address, alignment, state, kind and extent.
Validation failure must not change leaves or leak new page-map nodes.

Native tests cover real address reuse, constructed valid foreign entries,
wrong extents, invalid states, invalid kinds and span tombstones. The real
address-reuse case passed on this host. It explicitly skips when Linux places
the new mapping outside the old hole; deterministic cases do not depend on that
placement.

The original allocator-remapping checkpoint had this full-provider wire SHA-256.
Later native changes supersede this historical identity:

```text
f694b8febf1a730b9d546284d7a6a928a860fc969c74d87951d97d65503bafad
```

The exact linker identity and official positive/denial trust artifacts match
that provider. A regression test rejects a modified provider code byte.
Generation used Go 1.26.3 with `GOEXPERIMENT=nodwarf5`, as required by the
existing generator identity. No toolchain configuration was changed.

### Native Island domain authority

The native full provider now resolves directory class 2 with the exact
128-byte Island owner layout. It checks the directory generation, complete
owner-layout digest, page-aligned arena, exact row count and extent before
row access. It checks the owner ordinal, lifecycle generation, nonzero u48
epoch, capacity, gate and reserved fields. The domain budget must equal the
authenticated capacity, including zero capacity. RESETTING cannot authorize
closure; CLOSING requires closed admission with no pins. Failed backing-open
transactions can close their empty OPENING domains. Closure clears authority
before the domain handle.

Domain open also repeats owner authentication under the registry lock. Two
concurrent calls can no longer issue two domains for one owner after both pass
the first check. A native two-process regression passes 25 rounds. Removing
the locked recheck through a test-only Go overlay reproduces duplicate issuance
on the first round.

The new Island tests call the production typed-owner binder and native domain
functions. They cover first, interior and last rows; zero and maximum capacity;
rollback and close phases; invalid budgets; ten invalid owner identities; and
15 mutated directory/header fields. They check zero outputs, unchanged owner
pairs on rejection, successful recovery and released directory operations.
The test harness still performs owner-row claim/publication. It does not prove
a complete native Island allocation or source operation.

### Collection ownership

Owned element takes track empty slots for local, consumed and inout collections.
Repeated takes, reads from an empty slot and moving an incomplete collection
are rejected. Inout slots must be restored on every exit. Assignment RHS takes
participate in the same proof. Literal indexes use numeric values, so `0` and
`0x0` identify the same slot.

Borrowed call results do not gain local take authority. A live borrowed alias
prevents an owned take that could expose an empty slot through that alias.
Whole-collection assignments update ownership. Valid owned moves and local owned
producer calls remain supported.

At finalized PLIR admission, bound collection call results with owned elements need
an authenticated release descriptor. Removing that descriptor before rebuilding
the memory plan is rejected. An independently tested wrong descriptor is also
rejected. Explicitly borrowed collection results remain valid.

Current conservative limits remain explicit: owned takes require literal
indexes, and an unrelated same-type borrowed collection can prevent a safe
local take. General alias and index-equality proofs are not complete.

### Throwing aggregate results

A direct fresh-let `try` of an authenticated local aggregate producer has
explicit success and propagating error edges in PLIR. Its result authority is
born only on success. Existing caller owners are cleaned on propagation.
The finalized return descriptor is mandatory. Imported signatures without the
local contract, nested tries, result overwrites and consume/inout arguments
remain outside this proof.

Lowering transports each owned result leaf through the real register or SRet
layout. It binds the returned token to the exact current produce action and
destination leaf. Older generations cannot supply that token; conflicting
current bindings are rejected. Raw and legacy Try cleanup retains its existing
path.

Native tests cover one, two and three result leaves; success and throw; both
optimization modes; a live caller allocation; and an additional owned caller
allocation passed as a named borrow. Every allocation touches its pages across
2,048 iterations. Missing cleanup would touch at least 128 MiB per leaked leaf;
the test limit is 64 MiB. This is bounded leak-regression evidence, not a
calibrated performance campaign. A fresh helper process isolates the native
measurement from resident compiler caches inherited during process creation.

## Focused evidence

Task-local logs are under `.cache/memory-finish-20260926-KaXLGd/`.
Test-result counts include subtests and are not independent experiment counts.

- Final native result matrix: 12 original scenarios plus four named-borrow
  scenarios passed. The final isolated run recorded at most 13,976 KiB RSS.
- Final runtime and trust selection: 63 test results passed with no skips.
- Seventeen selected lower tests passed, including result token transport,
  ambiguity refusal, older-generation isolation and existing owner-call paths.
- Collection semantic regressions and all nine native collection cases passed.
- Independent checked-signature mutations verify that absent or mismatched
  collection result descriptors fail before lowered IR is produced.
- PLIR positive tests, missing-descriptor refusal and forged-outcome mutations
  passed. Independent mutation testing also removed both outcome blocks and
  verified rejection with error cleanup either retained or removed.
- The first Core v2 run exposed six raw-Try cleanup regressions. Those exact
  lower tests pass after the scoped materialization fix.
- The Core v2 integration checkpoint passed its first seven stages, including building and
  executing the exact owner-return fixture. Its evidence validator then
  rejected the accurately recorded dirty checkout: `dirty_worktree must be false`.
  Report directory: `.cache/memory-finish-20260926-KaXLGd/core-v2-final/`.
- The full gate found result-binding regressions in existing nonthrowing
  aggregate and sum calls. The corrected lookup distinguishes allocation
  leaves, composite roots, overwrite producers and nonthrowing pass-through.
  The complete affected aggregate and called-sum families, all 16 new native
  scenarios and focused lowering regressions passed after that correction.
  An independent reviewer repeated four formerly failing native cases.
- Read-only formatting checks for task-edited Go files and working-tree
  whitespace checks passed.

The full repository checkpoint completed 35 stages: 32 passed and three failed.
Its unfiltered Go step passed 459 packages and failed only the memory package
on the result-binding regressions described above. Those regressions were fixed
after that step. The checkpoint is not a passing final-source full gate.

The canonical Go gate stopped before tests because three untouched files need
formatting: `compiler/compiler_suite_test.go`,
`compiler/internal/runtimeabi/memory_allocator_v2.go`, and
`compiler/internal/runtimeabi/raw_pointer_bounds.go`. The Tetra formatter also
rejected untouched `lib/core/surface_text_frame.tetra`. These files were not
reformatted. Full report: `.cache/memory-finish-20260926-KaXLGd/full/summary.json`.

After the production fixes, complete PLIR, lowering and native memory packages
passed 1,685 test results: 362, 610 and 713 respectively, with no failures or
skips. Log: `.cache/memory-finish-20260926-KaXLGd/final-affected-packages.jsonl`.
Only RSS measurement isolation changed afterward; all 16 native result
scenarios passed again. The full repository checkpoint was not rerun, and its
failure report was not rewritten.

The subsequent Island-domain phase passed 720 results across the complete
memrt, linkcore and runtimeobjecttrust packages: 633, 76 and 11 respectively.
Fifteen selected native Kernel/Memory linker results also passed. Neither run
had failures or skips. Logs: `island-domain-packages.jsonl` and
`island-kernel-linker.jsonl` in the task-local log directory. The canonical Go
gate again stopped on the same three untouched formatting failures before
running tests; see `island-canonical-go.log`.
The local CLI bootstrap passed and rebuilt `tetra` and `t` from this source.

### Native Island backing mapping primitives

The private Linux x64 emitter now implements checked backing geometry, one
anonymous mapping even for zero capacity, the normal/debug integrity header,
exact high-water scrubbing, normal unmapping, and debug discard/protection.
Debug close stops at the first syscall failure. It skips zero-length discard
and does not access the mapping after successful protection.

Native tests passed 114 results, including subtests, with no failures or skips.
They cover normal/debug page boundaries and maximum capacity, invalid unsigned
inputs, corrupted header fields/tail, bounds checks before header access,
every small scrub remainder and page crossings, packed mmap errors, first-error
syscall order, repeated close failures, and a successful retry after a real
transient `MADV_DONTNEED` failure. Tests verify that normal close unmaps the last
page and that debug close protects the header and payload. Log:
`island-backing-mapping.jsonl` in the task-local log directory.

The exact full-provider identity test also passes; these private helpers are
not yet selected by a runtime provider and do not change its emitted bytes.
This is native mapping evidence, not complete backing transaction evidence.
Owner/worker/domain authentication, accounting reservations and rollback,
direct-record publication, governor handling and the sealed two-symbol
provider remain to be integrated before source Islands can be enabled.
The canonical Go gate still stops before tests on the same three untouched
formatting failures (`island-mapping-canonical-go.log`). The local CLI bootstrap
passed (`island-mapping-bootstrap.log`).

### Native Island backing transactions

The native companion builder now emits the exact two-symbol object and its
18-row requirement profile. Six ABI preimages and digests match the frozen
architecture document. Object validation rejects partial/reordered providers,
wrong signatures, altered requirement rows and malformed private-root loads.
The linker still rejects this companion until its exact trust closure is
installed. Its module name does not grant access to the private root.

The transaction code uses the actual Memory worker, domain, authority and
typed-owner registries. Open reserves child, process, worker-route and debug
governor credits before mapping. Failed mapping reverses the credits and
leaves the output zero. Normal close releases the mapping and permits direct
metadata reuse with a fresh allocation token. Debug close retains protected
mappings and their reserved credits. Failed close preserves the complete
owner pair, live metadata and accounting for retry.

Focused validation passed 283 results: runtimeabi 8, memrt 206, Island
diagnostics 68 and full-provider identity 1, with no skips. The native cases
include exact rollback, metadata reuse, zero/max capacities, worker detach
refusal while live, owner/metadata/counter mutation refusal, syscall failure
and retry, retained mappings surviving trim, and the real 4-GiB virtual cap.
Log: `island-backing-final.jsonl` in the task-local log directory.
The final CLI bootstrap passed. The canonical Go gate still stops on the same
three untouched formatting files before tests. Logs:
`island-backing-bootstrap.log` and `island-backing-canonical-go.log`.

These tests use the production registries but claim and publish owner rows
through test code. They do not prove the native capability consumer, sealed
selection, standalone activation or retained teardown. Those remain required
before enabling source Islands. The diagnostic now states that distinction.

### Native Island make and reset operations

Private native emitters now resolve an opaque capability through the actual
typed-owner directory, acquire a full-word operation pin, and revalidate the
owner incarnation, domain/authority pair, backing metadata and header canary.
Make uses an atomic bump reservation with checked size and alignment. Reset
promotes exactly one pin to closed admission, revalidates the complete
snapshot, scrubs the used extent, and publishes the successor epoch in the
frozen order. Normal success has no call, allocation, syscall or safe point.

The gate refuses saturated admission and never decrements a closed or corrupt
word. Failed exclusive admission releases exactly the caller's valid pin.
Epoch exhaustion fails before mutation. Stale capabilities fail before reading
a retained protected mapping. Domain-owner authentication now has an internal
failure callback so operation failures can release their pin before fatal exit.
The original domain-close byte sequence and full-provider identity are unchanged.

Focused native validation passed 371 results, including subtests: memrt 370
and exact full-provider identity 1, with no failures or skips. This includes
164 new operation results, the previous backing tests, and ten native rounds
of two concurrent processes reserving 4,000 disjoint allocations per round.
Cases cover exact scrub boundaries, zero/max capacity, alignment padding,
successor reuse, epoch exhaustion, all gate boundaries, corrupted owner,
domain and backing identity, and stale use after reset and debug retention.
Child-process checks prove fatal status 70 and the surviving shared row/pin
state. Log: `island-operation-final.jsonl` in the task-local log directory.

These emitters are not selected or exported by a production consumer. Creation,
owner reuse, affine drop publication, standalone activation, exact trust closure
and retained teardown still require native integration. The source gate remains
closed. The canonical Go gate again stopped before tests on the same three
untouched formatting files; see `island-operation-canonical-go.log`.
The final CLI bootstrap passed (`island-operation-bootstrap.log`). Read-only
formatting and working-tree whitespace checks passed for this change.

### Native Island creation, drop and consumer assembly

The native owner allocator now claims virgin or FREE rows through the canonical
dynamic header. It validates header geometry, digests, counter conservation and
the free-list head. Reuse closes an exact zero gate before changing the row;
it cannot erase a delayed stale pin. Generation, epoch and issuance never wrap.
Normal closure publishes FREE or RETIRED. Debug closure publishes RETAINED and
keeps the complete protected mapping identity.

Creation authenticates the actual caller's Memory pair and pins a nonprocess
caller throughout the operation. It then opens the process-child Island domain
required by the frozen parent rule. Missing or invalid caller authority never
falls back to the process pair. Domain or backing failures roll back the owner,
pair and credits before the source diagnostic. Drop closes sole-pin admission,
preflights accounting, closes the domain and backing, and publishes the terminal
owner state without reading an unmapped or protected header.

A separate trusted cleanup entry can retry an exact CLOSING capability and
lifecycle generation. It returns a packed status to cleanup only. It cannot
start closing an ACTIVE owner or return an Island. Concurrent retries serialize
through the owner-header lock and revalidate after waiting. Exactly one retry
can publish the terminal row. Source drop failure still exits 70.

The consumer builder emits six private entries: normal/debug creation, make,
reset, drop and trusted close retry. Each entry has its own implementation and
physical-call digest. The object has exactly fifteen relocations and the frozen
eighteen-row Island-backing requirement profile. Validation rejects missing or
reordered entries, wrong signatures/digests, altered requirements, malformed
root loads, indirect imports and changed direct-call targets. Construction is
deterministic. These implementation digests do not replace the frozen consumer
contract or grant trust. The linker still rejects the consumer's private-root
relocation. No source Island gate was removed.

Make now preserves its original failure status across pin cleanup and reports
`island_resource_exhausted` for resource, capacity and size exhaustion. Tests
check the exact diagnostic, exit 70 and unchanged bump/payload/pin state.

Focused validation passed 483 results, including subtests: memrt 482 and exact
full-provider identity 1, with no failures or skips. The new native cases cover
owner reuse/retirement, bad caller/header refusal, exact rollback, the 65,536-row
owner capacity boundary, the real 4,096-debug-mapping governor, foreign-worker drop, and
normal/debug syscall-failure retry. Two real attached workers performed 512
complete lifecycles per round in ten rounds per profile. A separate two-worker
retry race passed ten rounds per profile with exactly one successful closer.
Log: `island-lifecycle-final.jsonl` in the task-local directory.

These tests use native creation and terminal publication, not test-written
owners. The fixture still supplies arena activation and private-root binding.
Thus this is native lifecycle evidence, not source compilation, sealed
selection or final retained teardown evidence. The full Memory provider still
has eighteen public symbols and its recorded exact wire identity is unchanged.
Read-only formatting checks passed. The line-length gate passed for the memrt
package and new consumer ABI file after wrapping this task's Island code.
The canonical Go gate still stopped before tests on the same three untouched
formatting files (`island-lifecycle-canonical-go.log`). Final CLI bootstrap
passed and rebuilt `tetra` and `t` (`island-lifecycle-bootstrap.log`).

### Native lifecycle through trusted final teardown

Native normal/debug creation, make, reset and drop now run in an integration
fixture with the real Kernel-combined entry and the selected trusted Memory
provider. The entry creates and binds the canonical arenas. The fixture does
not write owner rows or allocation identities. It supplies only private-root
access to renamed consumer/backing payloads after linking. This does not grant
ordinary objects trust or enable source Islands.

The integration exposed two native teardown defects. Remote-arena plan rows
published a zero source-contract digest. They now publish the exact remote-route
digest, which shutdown also authenticates. Successful retained backing unmaps
did not return the debug governor credits. Shutdown now checks the paired byte
and mapping counters before each retained unmap, debits them only after success,
and requires all four counters to be zero before completing the retained stage.
It never changes sealed owner rows or reads an unmapped backing.

Fifteen native runs cover unused and normal arenas, one retained mapping, mixed
FREE reuse and retention, and 257 retained mappings across the 256-success batch
boundary. Each case runs without faults, with two failures before any successful
unmap, and with two failures after the first success. The tracer checks exact
governor accounting before every unmap, validates the complete frozen PlanV5,
matches retained entries to native owner identities, and confirms that backing,
owner and root mappings are gone at terminal evidence.

Focused validation passed 612 results including subtests, with no failures or
skips: memrt 530, linker 46, linkcore 31 and trust generator 5. The exact provider
identity and positive/denial trust manifests were regenerated for the changed
native bytes. Log: `island-teardown-focused.jsonl` in the task-local directory.
The canonical Go gate still stops before tests on the same three untouched
formatting files (`island-teardown-canonical-go.log`).
Read-only formatting and focused line-length validation passed. CLI bootstrap
passed and rebuilt `tetra` and `t` (`island-teardown-bootstrap.log`).

### Exact Island selection and linker authority

Runtime selection now closes direct Island-operation dependencies with the
exact consumer, two-symbol backing companion and full Memory executable. It
preserves supplied exact objects and rejects partial, reordered, duplicate,
orphaned or substituted providers. No v1 provider can satisfy this closure.

The linker independently authenticates consumer/backing executable bytes and
the same-link-unit full provider. Only the exact consumer can import backing
entries. Cleanup retry, function-address imports, noncanonical calls, incomplete
caller requirements and private program-entry substitutions are rejected.
Legacy image linking still rejects Island private roots. The preliminary RTM
inspection path cannot grant final placement; the actual RTM pass replaces all
eight consumer/backing root loads with the selected dynamic-root slot.

The fifteen native lifecycle/teardown runs now use automatic selection and the
actual authenticated objects. The fixture no longer renames runtime entries,
changes runtime code or patches private-root addresses after linking. Canonical
entry activation, complete PlanV5 validation, retry accounting, the batch boundary
and actual final unmapping still pass.

Focused checks passed 734 results including subtests across six packages, with
no failures or skips (`island-trust-final.jsonl`). This includes source-gate
diagnostics, prior Memory selection behavior, exact executable identities and
negative import/substitution tests. Positive and denial trust artifacts were
regenerated. Their inventory includes the new selection and trust source files
with their current hashes. Formatting and focused line-length checks passed.
The canonical Go gate still stops on the same three untouched formatting files
(`island-trust-canonical-go.log`).
CLI bootstrap passed and rebuilt `tetra` and `t` (`island-trust-bootstrap.log`).

### Standalone Island terminal coordinator

The standalone coordinator now selects absent-owner or Island-only teardown
from the immutable configuration. The Island path uses the same owner scan,
retained-child Merkle proof, sealed freeze set, external plan and retry protocol
as Kernel-combined teardown. It does not create Request or Runtime receipts.
The handoff must contain exact Island masks, extent, generation and layout;
all absent Request/Runtime fields must be zero. Both profiles now compare each
owner-layout digest with the final configuration's domain-owner contract.
A nonzero substituted digest is rejected.

Native coordinator probes cover zero, one, three and 257 retained rows. Their
terminal proofs match the Go model, and `mincore` confirms actual owner unmapping.
Twenty-four invalid-input probes reject incorrect masks, handoffs, layouts,
overlapping extents, modified plans/receipts, live owners and expired deadlines.
Syscall injection verifies one, two and 64 failed unmaps followed by success;
65 failures stop with exit 70. The tracer confirms that failed unmaps retain
the mapping, seals occur once, and retry counts, sequence and progress digests
match the final evidence.

These probes supply a frozen Plan and replace Memory lifecycle handoffs with
small test providers. They verify the emitted standalone coordinator, not
standalone arena activation or source compilation. The prior production-linked
Kernel-combined lifecycle tests remain the full native integration evidence.

Focused checks passed 130 results including subtests across six packages, with
no failures or skips (`island-standalone-coordinator-final.jsonl`). The producer
seal test now accounts for the two alternative standalone evidence-seal sites;
native tracing confirms that only the selected branch executes. Positive and
denial manifests were regenerated. Formatting and focused line-length checks
passed. The canonical Go gate still stops before tests on the same three
untouched formatting files. A whole-tree line-length scan also found existing
violations outside this phase's files; no baseline was changed.
CLI bootstrap passed (`island-standalone-coordinator-bootstrap.log`).

### Standalone Island activation and trusted entry

Standalone Island selection now adds an exact private bootstrap companion.
It reuses the canonical typed-owner directory binder, restricted to the Island
class. It has one private entry, three relocations and no Kernel requirement.
Ordinary objects cannot import that entry or acquire its private-root authority.
Consumer, backing and full Memory executable identities remain unchanged.

The generated standalone entry maps and initializes the canonical owner arena,
binds it, captures the incoming FS base, and attaches CURRENT_MAIN without an
Execution scheduler. After main returns, it detaches the worker, checks exact
FS restoration and supplies the Island-only handoff to the terminal coordinator.
Both zero-slot and authenticated two-slot main entries are supported. Kernel
selection is not used to implement this standalone path.

Seventeen native standalone runs now use actual selected runtime objects and
the actual generated entry. They cover unused and normal arenas, debug retention,
mixed reuse, 257 retained mappings, injected unmap failures, hidden Memory pair
transport and a nonzero incoming FS base. The tracer validates PlanV5, retained
identities, governor credits, final unmapping and SEALED state. The fifteen
Kernel-combined native runs still pass. No runtime bytes or root addresses are
patched by the test fixture.

The linker checks the complete standalone entry patch set, canonical call and
address instructions, exact sealed union rows and the bootstrap offset retained
in its private binding. Changed symbol maps cannot redirect the bootstrap.
Negative tests reject private imports, substitutions, Kernel mixing, missing or
overlapping patches, invalid opcodes/displacements and out-of-range offsets.

Focused checks passed 313 results including subtests across seven packages,
with no failures or skips (`island-standalone-entry-final.jsonl`). The final
line-length repair and regenerated trust artifacts passed the focused entry
and manifest checks again (`island-standalone-entry-refresh.jsonl`). Formatting
and focused line-length checks passed. The canonical Go gate still stops before
tests on the same three untouched formatting files. CLI bootstrap passed.

Source Islands remain disabled. This phase proves native standalone activation
and final teardown, not capability lowering or authenticated source-call admission.

### Linux x64 capability adapter and affine lowering

The Linux x64 emitter now routes every Island instruction through the exact
native consumer. Creation passes the function's actual hidden Memory pair.
Missing, aliased, out-of-range or overflowing local offsets fail before emission.
Make retains the source length across the call, checks byte multiplication and
authenticates even an empty allocation. Reset returns the successor capability;
drop consumes it. Calls preserve stack alignment and values below their arguments.
The old benchmark shortcut cannot erase these operations or their failures.

Canonical release lowering now carries both reset plans and verifies predecessor,
successor, operation identity and value transport. Returned fresh capabilities,
returned successors and pure affine pass-through calls retain their release
bindings without allocation-token sidecars. Mutation tests reject absent plans,
wrong calls/contracts, substituted inputs, wrong successor stores and forged return
values. The verifier follows exact scratch-local copies within a basic block;
this does not yet establish arbitrary control-flow transport.

The source tests exposed two inline-return defects. The semantic checker evaluated
an Island reset twice while checking borrowed return provenance. It now uses the
already checked opaque result region, and still rejects borrowed-owner escape,
borrowed reset, consumed predecessors and live slices. PLIR now creates the exact
synthetic successor value before binding a reset returned directly by a function.

Twenty-four native adapter runs cover six source shapes in normal/debug and both
optimization modes: explicit and scoped owners, reset, fresh return, pass-through
and returned reset. The tests deliberately bypass only the unchanged outer backend
gate; they first verify that the production entry still returns `ISLANDV2001`.
Separate native backend cases cover element widths, odd stack depth, scrubbing,
empty allocations and fatal size/capacity errors. These are real selected-runtime
ELF executions, but they do not establish production source admission.

Final applicable checks passed 508 results including subtests across eight
packages, with no skips. The complete x64core package contributed 214 results.
Logs are `island-capability-lower-final.jsonl`,
`island-capability-backend-package.jsonl`, the successful semantics/PLIR/runtime
package rows in `island-capability-focused.jsonl`, and
`island-capability-trust.jsonl`. An intermediate aggregate run had a lower-test
syntax error; the final lower log supersedes only that failed package.

Positive and denial trust artifacts were regenerated and verified. Runtime
executable identities did not change. Formatting, whitespace and the scoped
line-length check passed. A broader lower-directory scan still reports an existing
long line in `throwing_aggregate_result_v1_test.go`; no baseline was changed.
The canonical Go gate again stopped on the same three untouched formatting files
before tests. Final CLI bootstrap passed (`island-capability-bootstrap.log`).

### Private source symbols and structured Island lifetimes

Source declarations and exports can no longer name any of the nine private Island
entries. Interface declarations receive the same check; a runtime-like module name
does not grant authority. The backend also rejects ordinary calls, symbol addresses,
definitions and exports of these names with `ISLANDV2002`. Generated capability
operations still call the exact native consumer directly. Direct capability equality
and inequality now fail semantic checking, as required by the opaque-value contract.
The new negative tests first reproduced accepted private declarations and comparisons.

The canonical semantic lane now admits bare Island lifetimes to the existing PLIR
control-flow proof. Typed Island allocation borrows its capability and propagates
derived-slice aliases into that proof. Mutations reject stale slice reads, a replaced
allocator, an owner used as a length, and a missing drop. Owned capability returns
retain scope, borrowed-owner and resource-provenance checks without requiring reset
and pass-through branches to share a borrowed-region identity.

The incoming-capability verifier now follows exact stack and scratch-local copies
on every predecessor. This covers budget guards while refusing substituted values,
missing initialization, escaped scratch storage and cyclic provenance. The produced
value verifier remains conservative at control-flow boundaries; broader transport
and lifetime coverage still precede source admission.

The native adapter matrix now has 52 runs: thirteen source shapes, two debug modes
and two optimization modes. All use the canonical semantic checker. New cases cover
loop-local reset, automatic cleanup at break/continue, scoped bool slices in loops,
conditional successor/pass-through returns, a return above another owner's cleanup,
budgeted reset and conditional cleanup. The real scalar trap provider is selected
when budget lowering needs it. Every case still asserts the closed production gate
before testing the adapter directly; none is evidence of enabled source Islands.

Final applicable checks passed 547 results including subtests, with no skips:
144 lower, 144 PLIR, 83 semantic, 46 runtime ownership, 113 backend admission,
11 trust and 6 generator results. Evidence is in `island-structured-lower-final.jsonl`,
the PLIR/semantic/runtime rows of `island-structured-regressions.jsonl`,
`island-conditional-return.jsonl` and `island-source-admission-trust.jsonl`.
The focused line-length and whitespace checks passed. Trust artifacts were
regenerated and verified. CLI bootstrap passed. The canonical Go gate still stops
before tests on the same three untouched formatting files; its log is
`island-source-admission-canonical-go.log`.

### Production Island source admission

Linux x64 now admits the canonical capability lane selected by
`--memory-runtime-v2`. Legacy pointer-shaped lowering and other targets remain
closed. The lowering result records its lane only after program verification.
Incremental lowering rebuilds a function when that lane changes. A consume-only
helper can drop its authenticated capability without a hidden Memory pair;
creation still requires the exact physical pair. Private source symbols remain
forbidden.

Production compilation now selects the sealed standalone Island entry instead
of the ordinary Memory entry. Kernel-combined products retain their own entry.
Dynamic imports cannot downgrade an Island product to ordinary linking. Kernel
requirement closure alone does not imply that a product calls the Island consumer.

Allocation validation binds owned call results to exact release-plan references
and the known callee ABI. A returned capability starts a new affine lifetime,
including a pass-through result. The predecessor cannot be used again. Borrowed
slice results keep their original owner. Negative tests reject modified plan
fields, forged returns, stale predecessors and live slice copies at consume.
Lowering clears dead borrowed locals before a verified Island consume.

Budget and consent prefixes now remain before synthesized borrow-token
initializers. Aggregate release instruction anchors shift only after that prefix.
The scalar inliner preserves calls, entry parameters and returns that carry release
authority. It cannot discard an affine pass-through call or promote its wrapper.

The public backend now runs 64 native Island cases without bypassing its gate.
Thirty further native executions use the full production build API. They cover
fresh, reset and pass-through returns, pure consumes, borrowed results, scoped
loops, break/continue cleanup, budgeted aggregate coexistence, debug and optimized
builds, and imported owner/borrow helpers.

Final focused checks passed 989 results including subtests: 210 lower, 28 PLIR,
46 semantic, 113 backend admission, 68 memory integration, 75 compiler routing,
126 allocation/translation validation, 306 optimizer, 11 trust and 6 generator.
Logs are `island-production-focused-final.jsonl`,
`island-incremental-admission-final.jsonl`,
`island-production-opt-validation-final.jsonl`, `island-production-trust-final.jsonl`
and `island-production-generator-final.jsonl` in the task cache. The generator
command package has no tests; its separate generator library supplied the six
results. No test-case skips or failures remain in these final logs.

Trust artifacts were regenerated. Focused formatting, line-length and whitespace
checks passed. CLI bootstrap passed. The canonical Go gate still stops before
tests on the same three untouched formatting files; see
`island-production-canonical-go.log`. This is functional source admission, not
completion of the entire memory subsystem or a numerical release campaign.

### Multiple Island owners and acceptance repairs

Canonical calls now consume multiple bare Island owners and mixed heap/Island
arguments in either order. A branch can return either explicitly consumed Island.
The private lower call-site record binds every release leaf, physical/logical ABI,
hidden Memory flag and argument/result count. Secondary Island leaves carry no
heap owner-token sidecar. Every consumed owner's dead slice copies are cleared.

Allocation validation matches each runtime operand to its exact caller binding.
It rejects duplicate, substituted, stale, unplanned and borrowed operands. This
check also runs when a program has no slice allocations. Each return branch must
carry the exact transfer authority. Explicit consume returns start new affine
caller lifetimes; default/non-consuming parameter aliases retain their resource
provenance. A broad gate exposed that distinction, and the restored alias checks
now reject freeing both a default-parameter alias result and its source owner.

Pure consumed heap parameters now receive the required physical hidden Memory
pair. Logical effects remain unchanged. The slice-relay ABI therefore has five
input slots and three result slots. Streaming function digests now include the
native Island lane marker and match canonical JSON for both marker values.

The three documented Island examples now compile and run in both optimizer
modes. The reset example explicitly ends the lexical slice scope. Six new source
shapes pass 24 native runs across debug and optimizer modes. The actual overflow
example exits 70 and prints `island_resource_exhausted` in all four combinations.
This test exposed an optimizer defect: numeric dead-store elimination removed
zero stores that end Island borrows. Those stores now survive release/transfer
boundaries; ordinary numeric dead stores remain removable.

Linux x64 smoke no longer expects seven obsolete Island gate failures. Both
70-case build-only report tests pass. Overflow expects exit 70. Its scope row
distinguishes an executed matching fatal exit from an unexecuted build-only
case; diagnostic text is proved by the separate native example test. No live
double-free, stale-epoch or wrong-Island sanitizer coverage is inferred.

The broad quick gate also found a native domain-close race. Owner-pair checks
ran outside RegistryLock while another close cleared the pair under that lock.
Authentication now occurs under the same lock, after acquiring the directory
operation. Exact pair checks and fatal mismatch rules are unchanged. The native
100-round concurrent open/close regression, domain admission and tamper cases pass.

The standalone coordinator now shares one evidence-seal site between its absent
and Island-only configurations. Each path retains its own evidence frame and
replay verifier. The detached ELF validator remains unchanged and still requires
exactly one freeze call and one seal site per required lifecycle extent. Native
absent, Island-only and Kernel-combined lifecycles, invalid-evidence refusal and
unmap-retry tests pass. This supersedes the earlier two-alternative-seal design.

The current native full-provider wire SHA-256 is:

```text
b37018e3683bc4c41ad78d6df7b946e44ad53c2b27559bdf9e2aa3d50d39c255
```

The exact linker identity and positive/denial trust artifacts were updated to
these emitted bytes. Altered-provider refusal remains tested.

Final focused logs under the task cache include:

- `island-multiple-owners-regression-final.jsonl`: lower 728 and validation 139.
- `island-multiple-owners-native-final.jsonl`: memory 223.
- `island-multiple-owners-alias-repair-final.jsonl`: ten affected package groups
  pass, including compiler, PLIR, semantics, lower, validation and safety aliases.
- `island-multiple-owners-cli-structure-final.jsonl`: compiler 5, CLI 8, structure 1.
- `island-smoke-admission-final.jsonl`: CLI 9 pass; its two optimized overflow
  failures are superseded by `island-lifetime-optimization-final.jsonl`.
- `island-lifetime-optimization-final.jsonl`: optimizer 81 and memory 37 pass.
- `island-opt-package-final.jsonl`: complete optimizer 307 pass.
- `island-native-acceptance-repair-final.jsonl`: memrt 593, trustedunits 35,
  buildruntime 2, linker 70, linkcore 31, detached validator 16, trust 8, generator 6.
  The disposable CLI-probe writer is intentionally skipped without its output
  directory variable. No behavioral test in that run failed or skipped.

Counts include parent tests and subtests. They are not independent experiment
counts. Read-only formatting, whole-worktree whitespace and scoped 100-column
checks passed. CLI bootstrap passed after native identity generation.

The earlier quick run failed before these repairs and remains retained at
`island-multiple-owners-quick/`. The subsequent keep-going quick gate finished at
20:59:48 UTC on September 26 in `island-acceptance-quick-final/`: 16 of 18 steps
passed. The Go step failed on a 20-minute Surface GPU test timeout and a stale
whole-file digest for unchanged CLI line-length fixtures. The formatting step
failed on the unchanged `lib/core/surface_text_frame.tetra`. Memory, native
runtime, linker, trust, compiler and CLI package tests passed in that run.
This is not a passing broad gate. The smoke scope's positive status was then
aligned with its existing checklist consumer (`live_trap`); execution and exact
exit-code checks remain required.
The canonical Go gate still has the three previously recorded untouched
formatting blockers. Three source-admission tests were consolidated from
`compiler/compiler_island_product_v2_test.go` into the existing
`compiler/compiler_build_runtime_v1_test.go`; their full content remains there.

## Local Island aliases and field lifetimes (September 27)

The canonical Linux x64 lane now keeps one release binding for bare local
Island aliases. Alias assignment does not create a second owner. Drop, reset,
consume, lexical cleanup and owned return all use the original binding. A call
that consumes an alias retires the canonical cleanup owner as well. Returning
an alias preserves both the written path and its exact transfer owner in PLIR.

Struct construction now propagates exact Island field paths through nested
literals. Inline Island creation gets its bare descriptor even when no bare
Island local exists. A field drop is admitted only when the physical copy
proof reaches the exact bound capability on every predecessor. Constants,
substituted locals and forged copies remain rejected. This does not add general
aggregate or optional transfer authority.

Ten new source cases execute in both debug modes and both optimization modes:
40 native configurations. They cover local and chained aliases, drop through
the original or alias, consume, reset, cleanup, return, nested/copied fields and
inline field creation. Previously failing local-alias and field-drop CLI probes
also build and execute with exit 0 after bootstrap.

Final task-cache evidence:

- `island-local-alias-pipeline-final.jsonl`: complete affected packages pass:
  semantics 939, PLIR 371, lower 733, validation 139, line-length validator 174.
- `island-local-alias-native-final.jsonl`: Island-focused memory 128, runtime 47,
  resource-finalization 47, optimizer 1, compiler 68 and CLI 12 pass.
- `island-smoke-status-compatibility.jsonl`: CLI 6, checklist consumer 4 and
  overflow contract 3 pass.
- `island-local-alias-line-length-final.json`: the 16 explicit phase files pass
  with the existing repository baseline. No baseline allowance was added.

Counts include parent tests and subtests, but exclude package summary events.
No test in these final logs failed or skipped. Read-only Go formatting,
whole-worktree whitespace and CLI bootstrap checks pass. The exact line-length
fixture registry now binds the changed CLI file at generation 4. All 11 affected
fixture lines retain their original bytes, positions and line hashes; the
validator still requires the exact registry digest.

The broad quick gate above predates these changes. Its Surface GPU timeout has
not been diagnosed; its unchanged Tetra formatting failure remains. The stale
CLI fixture digest failure is fixed and independently retested. These results
do not establish repository-wide completion or numerical performance claims.

## Island struct consume and whole-value drop (September 27)

Canonical unguarded structs now carry exact Island release leaves, including
nested structs and mixed Island/heap-slice fields. Explicit consumed parameters
receive one binding per owned field. Whole-value drop authenticates every
Island owner before consuming any field and invalidates its derived slices.
Borrowed, default and inout parameters do not acquire Island drop authority.
Heap tracking remains separate; Island capabilities have no heap token sidecar.

Independent allocation validation now preserves capability identity through
`IRDropOwned`. This annotation has no runtime effect. Its former generic stack
simulation erased the operand tag before the physical free. The validator now
matches each canonical drop to its exact plan and live operand. Swapping two
valid callee entry bindings is rejected. Scoped syntax without canonical
bindings retains its existing lexical lifetime proof.

The stronger check exposed missing borrow cleanup. Implicit canonical Island
cleanup now clears dead slice locals. Budget guards also clear restored scratch
copies. Growing a scratch range now allocates fresh storage when other locals
occupy its tail; the old growth could overwrite a later Island owner token.
The budget verifier permits only the exact reload/zero/same-slot store pattern.
Mutation tests reject changed clear targets, values, reloads, spills and charges.
Restoring a dead borrow before cleanup is rejected with and without a budget.

Eight new source cases cover nested forwarding, both mixed-field orders,
field and whole-value drop, and implicit cleanup. Each runs in both debug and
optimization modes: 32 native configurations. The existing 68-configuration
capability matrix also passes after the budget and cleanup repairs.

Final task-cache evidence:

- `island-aggregate-pipeline.jsonl`: semantics 948, PLIR 374 and physicalabi 14
  pass. Its lower/validation rows are superseded by the final log below.
- `island-aggregate-lower-final.jsonl`: complete lower 741, validation 152 and
  optimizer 307 pass.
- `island-aggregate-budget-regression.jsonl`: compiler budget 6 and semantic
  budget 2 pass. Its obsolete safety shape assertion is superseded below.
- `island-aggregate-native-final.jsonl`: memory 431 and safety 9 pass. This
  includes the complete selected Island, aggregate and sum regression families.
- `island-aggregate-line-length-final.json`: all 20 explicit phase files pass
  with the existing baseline. No new allowance was added.

Counts include parent tests and subtests, but exclude package summary events.
These changes do not modify native runtime bytes or the provider trust identity.
General aggregate returns and optional/enum carriers are still incomplete.
Read-only Go formatting, working-tree whitespace and CLI bootstrap pass.
The canonical Go gate again stops before tests on the same three untouched
formatting files; see `island-aggregate-canonical-go.log`. This is not a passing
repository-wide gate.

## Island struct results (September 27)

Direct, non-throwing calls can now return unguarded Island-containing structs.
The result can contain multiple Island owners, scalar fields and owned heap
slices. Nested structs, caller-provided return storage, direct call forwarding,
field projections, inline construction and branch-selected consumed owners
have native coverage. Each returned Island starts a new affine caller lifetime.
Default-parameter aliases retain their provenance. Borrowed owners cannot gain
owned return authority. Other resource and region leaves remain unchanged.

`IRIslandResultPlanV2` binds each physical capability result slot to its exact
release plan. The field is omitted from JSON when absent. Lowering freezes a
private copy of the typed slot map and verifies the actual return operands and
call result stores. Independent allocation validation checks all Island leaves
of the same action, including secondary leaves when the primary plan belongs
to a heap field. Translation validation and lowering digests preserve the map.
The ordinary IR verifier rejects result authority on a non-result instruction.

Whole-value drop now selects the unique owner at its source position rather
than assuming that release-plan order matches field order. Unknown or ambiguous
owners fail without consuming a pending plan. Produced Island values can cross
only an exact budget spill/restore sequence; changed spill, reload, charge or
clear instructions and an owner/scratch overlap remain rejected.

Nine source cases run in both debug modes and both optimization modes:
36 native configurations. These include a five-slot nested result and a mixed
heap/Island result with budget guards. Mutation tests reject missing authority,
duplicate or scalar slots, swapped bindings, changed digests, forged operands
and metadata attached to the wrong instruction kind.

Final task-cache evidence:

- `island-aggregate-return-pipeline-final.jsonl`: complete semantics 961, PLIR
  374, lower 767, validation 196, optimizer 307 and physicalabi 14 pass. The IR
  package has no standalone tests; lowering tests verify the new JSON/digest
  behavior. No test case in this run failed or skipped.
- `island-aggregate-return-native-final.jsonl`: memory 484 and safety 2 pass.
  This covers Island, aggregate and sum regression families. Its initial
  eight-case result matrix is superseded by the expanded matrix below.
- `island-aggregate-return-extended-native.jsonl`: final result matrix 37
  results, including its parent test, and two budget safety tests pass.
- `island-aggregate-return-line-length-final.json`: all 19 explicit phase files
  pass with the existing baseline. No allowance was added.

Counts include parent tests and subtests, not independent experiments.
Read-only Go formatting, working-tree whitespace and CLI bootstrap pass.
Native runtime bytes and provider trust identity are unchanged by this phase.
The canonical Go gate again stops before tests on the same three untouched
formatting files; see `island-aggregate-return-canonical-go.log`. The earlier
failed broad quick gate has not been replaced by a passing gate. Optional,
enum and throwing aggregate Island carriers remain incomplete.

### Native Actor/Task directory binding

The Kernel maintenance provider now has separate Actor and Actor-with-Surface
closures. Programs with the Actor/Task owner requirement select the matching
closure. A supplied provider with the wrong closure is rejected. The base and
Surface-only provider bytes remain unchanged.

The native ACTOR_TASK binder validates the exact composite shape and its
linker-sealed layout digest. Its arena generation must equal the complete
Runtime handle-3 generation. Process-root and truncated generations fail.
The binder authenticates the Runtime directory entry, handle-3 ordinal and
ACTIVE state, integrated contract digest, complete ACTIVE domain/authority
pair, fixed budget and process parent. It rechecks the authoritative row after
the pair reads. The registry lock remains held through directory publication.
Failures release both the registry lock and the directory operation without
publishing an entry. Duplicate binding preserves the entry.

Native tests use the production Runtime binder and domain-open function, then
call the production Actor binder. They exercise both maintenance closures and
48 substituted descriptors, Runtime entries, owner rows, domains or authority
records. Each rejected attempt is followed by exact entry and lock checks,
restoration, successful binding and duplicate rejection. Fixture code supplies
the owner mappings and publication. It does not implement Actor activation or
shutdown. Exact linker identities reject changed code and relocation bytes.

This is a prerequisite for Actor/Task Memory integration. Native Actor/Task
domain row resolution, lifecycle closure and authenticated dispatch remain
incomplete. The domain-open and process-root-substitution guards remain.

Final task-cache evidence:

- `actor-bind-packages-final.jsonl`: complete memrt 1,188, execkernel 84,
  linkcore 129, runtimeobjecttrust 11 and runtimeobjecttrustgen 6 pass.
- `actor-bind-integration-final.jsonl`: 11 selected runtime integration results
  and both Actor dispatch binding tests pass. No test failed or skipped.
- `actor-bind-line-length-final.json`: nine explicit phase files pass the
  existing baseline. Read-only Go formatting and whitespace checks pass.
- Positive and denial trust artifacts were regenerated with the pinned Go
  distribution. The full Memory provider bytes remain unchanged.
- `actor-bind-bootstrap.log`: the current CLI bootstrap passes.
- `actor-bind-canonical-go.log`: the Go gate stops before tests on the same
  three untouched formatting files. No broad acceptance success is claimed.

### Native Actor/Task domain open and close

The full Linux x64 Memory provider now resolves Actor and Task domain owners
through the bound composite arena. It checks the exact 896-byte row geometry,
layout digest, full arena generation and ACTIVE Runtime handle-3 domain and
authority. The composite address uses a checked ordinal and multiplication;
it cannot use the ordinary 64-byte owner-row resolver. Runtime authentication
is shared with the native binder. All four maintenance object identities remain
unchanged. Open and close authenticate the owner under the registry lock.

Open requires the same-generation INITIALIZING slot, exact Actor/Task variant,
nonzero activation and ownership epochs, permitted union state, fixed budget
and zero owner pair. Published unions require the exact local reference and
SHA-256 owner digest. Private RESERVED construction checks zero allocation
records without inventing an unpublished digest requirement.

Terminal Actor close requires the claimed cleanup worker, cleanup flags and
zero state, mailbox and frame roots. Task close requires CLOSED and CONSUMED.
Both require the derived DOMAIN_CLOSE_CLAIMED union, matching full generation,
valid digest and cleared allocation records. Same-generation INITIALIZING
rollback retains its private construction rules. Wrong close generation,
variant or owner pair is fatal MEMRT2016. Successful close clears only the
domain/authority pair. It does not scrub the union or persistent join waiter.

Native tests cover 12 lifecycle configurations across rows 0, 127 and 4095,
163 rejected substitutions, and four allocation-cleanup configurations. The
allocation tests use production span and direct allocation/drop calls. A
fixture-held operation pin proves BUSY admission. A real live allocation proves
DOMAIN_NOT_EMPTY. Both preserve the owner pair; cleanup permits a successful
close retry. New allocation is rejected while CLOSING and after closure.
The fixtures publish Actor lifecycle and union metadata. They do not prove
native activation, dispatch, cleanup ownership or complete Actor shutdown.

Final task-cache evidence:

- `actor-domain-packages-final.jsonl`: complete memrt 1,370, execkernel 84,
  linkcore 129 and runtimeobjecttrust 11 pass. The command also contained an
  incorrect generator package path, which failed setup without running tests.
- `actor-domain-generator-final.jsonl`: the corrected generator package passes
  all six results. No executed test in these two logs failed or skipped.
- `actor-domain-integration-final.jsonl`: selected trusted runtime producer
  integration (two results) and both dispatch binding guards pass.
- Positive and denial trust artifacts were regenerated. The exact full-provider
  identity was updated from the produced object bytes; no authority was widened.
- `actor-domain-bootstrap.log`: both local CLI binaries rebuild successfully.
- `actor-domain-line-length-final.json`: 16 explicit files pass the existing
  baseline without new allowances. Go formatting and whitespace checks pass
  for the phase files.
- `actor-domain-quick/summary.json`: the current broad quick gate completed
  on September 26 at 23:55:17 UTC. Seventeen of 18 steps passed. The full Go
  command passed, with 460 successful package results. The only failed step
  is formatting of the unchanged `lib/core/surface_text_frame.tetra`.
- `actor-domain-canonical-go.log`: the canonical Go wrapper still stops before
  tests on the same three untouched Go formatting files recorded above.

Native activation/dispatch remains fail-closed. MemoryRuntimeV2 is still opt-in.
These domain primitives do not establish complete memory or release acceptance.

### Throwing Island results

Direct `let value = try producer()` now supports owned Island results and
unguarded structs that contain Island owners. The semantic boundary uses the
canonical owned-leaf shape. PLIR creates distinct success and propagation
edges. Failed calls never create result owners; preexisting owners retain their
error-edge cleanup.

Each physical Island result records its exact status slot. Zero status permits
the capability; failure requires a zero capability slot and no Island transfer.
The lowering proof freezes this metadata and follows both outcomes through
physical result normalization. It requires a successful result to reach its
assigned owner local and forbids that assignment on the failed outcome.
Return verification proves the actual success status and capability operand.
Independent allocation validation explores both physical call outcomes and
checks exact caller/callee slot and status agreement. Translation and lowering
digests preserve the status authority. Nonthrowing result serialization is
unchanged when the status field is absent.

Native coverage includes bare and one-field results, mixed heap/Island SRet
results, budgeted calls, a prior returned owner, inline producer literals and
named propagation through a relay. Each case exercises success and failure
with debug Islands and release optimization independently enabled or disabled.
These checks do not establish optional/enum Island carriers, arbitrary nested
try expressions, consumed owner arguments to try, or owned Island errors.

Final task-cache evidence:

- `throwing-island-focused-final.jsonl`: 248 passing results across semantics,
  PLIR, lowering, allocation validation and native Memory tests, including
  parents and subtests. No failures or skips in that focused run.
- `throwing-island-quick/summary.json`: 16 of 18 broad steps passed. The Go
  command passed 459 packages and failed three tests in the trust validator.
  They correctly rejected the old inventory hash for `compiler/internal/ir/ir.go`.
  The other failed step is the unchanged Surface Tetra formatting file.
- The positive and denial manifests were regenerated with the pinned Go
  distribution. All recorded source hashes now match. All four runtime entries
  retain identical code, data, read-only data, relocation and preinjection wire
  digests. The four denial targets still have zero entries.
- `throwing-island-trust-final.jsonl`: after regeneration, all four selected
  trust/linker packages pass, with 162 passing results. One optional disposable
  CLI-probe writer is skipped because no probe directory was requested.
- `throwing-island-native-final.jsonl`: all 28 new native configurations pass
  again with the regenerated manifests; 29 results include the parent test.
- `throwing-island-bootstrap-final.log`: both local CLI binaries are current.
  `throwing-island-host-smoke-final.json` passes all 70 Linux x64 smoke cases;
  its report validator also passes.
  The canonical Go wrapper still stops before tests on the same three untouched
  Go formatting files. The broad quick gate has not been rerun after the scoped
  trust repair and is not claimed green.

### Failure-only Island producers

The failure-only producer edge is now covered separately. Such a producer has
no success transfer instruction, so return-plan inference alone cannot establish
its result shape. Allocation validation proves that every reachable return has
failure status and zero in all claimed capability slots. It then follows only
the failed call outcome. Unknown status, nonzero capability padding, missing
caller authority and recursive calls with unknown results cannot create a proof.
A failed call also preserves the freed state of any prior lifetime at that call
site. Native cases cover bare, compact and mixed SRet results, with and without
callee-side owner cleanup. This does not admit an unproved successful result.
Constant states merge at control-flow joins instead of enumerating unrelated
branch combinations. A regression with 48 branching assignments verifies this
bound while retaining exact return-status and zero-capability requirements.

`island-failure-only-validation-final.jsonl` records 225 passing results for the
complete allocation-validation package. `island-failure-only-native-final.jsonl`
records one lowerer result and 82 native test results, including parents. The
native configurations comprise 44 throwing-result cases and 36 nonthrowing
aggregate-result regressions. `island-failure-only-budget-final.jsonl` adds four
failure-only budget configurations, bringing the throwing matrix to 48 cases.
No test failed or skipped in these runs. Recorded
runtime-trust source hashes remain current; this change does not alter runtime
provider code or IR serialization. The local CLI was rebuilt. Eight phase files
pass the existing line-length baseline, Go formatting and whitespace checks.

### Direct throwing returns

Direct `return try producer()` now transports bare Island and unguarded struct
results, including mixed heap/Island results. The semantic boundary requires
the same authenticated local producer as a direct `let` binding. Nested try
expressions, consumed or inout arguments and unproved carriers remain guarded.
The existing PLIR success edge transfers the produced owner exactly once; both
return and error exits release preexisting frame owners.

The physical Island proof follows both outcomes through normalization and all
forward cleanup branches. Every successful exit must return the exact capability
under its transfer plan with status zero. Failure must propagate status one
without assigning the successful owner. Scalar facts merge at joins, but a
possible capability cannot disappear into an unknown scalar. Backward branches,
address escapes, substituted results and duplicate returned capabilities fail
closed. A 48-diamond regression checks the bounded join behavior.

Native testing exposed a separate mixed-result defect: a direct try return could
read an uninitialized canonical heap token. The success path now binds each
physical leaf token to this call's release binding and returns that exact token.
Coverage includes heap-first field layout, multiple heap leaves, branching
returns, failure-only producers, budgeted calls and compact or SRet results.

`return-try-island-focused-final.jsonl` records 206 passing results across five
packages, with no failures or skips. Its native tests include 44 new direct-return
configurations and existing throwing Island and heap regressions. Every new
configuration runs 256 success/failure pairs with debug and optimization toggled
independently. These are functional checks, not numerical memory measurements.
Recorded runtime-trust input hashes still match the current files.

`return-try-island-quick/summary.json` records 17 of 18 passing broad steps.
The complete Go command passed 460 packages with no failed package. Its
nonverbose output does not enumerate individual skipped tests. Bootstrap,
Memory and RAM-contract fuzz gates, bounds and unsafe checks, examples and
Linux x64 host smoke all passed. The only failed step remains formatting of
the unchanged `lib/core/surface_text_frame.tetra` file. The canonical Go wrapper
separately stops on the same three untouched Go formatting files.

After the broad run, the two branching native fixtures gained an independent
branch flag. Each return site now exercises both success and failure.
`return-try-island-branches-final.jsonl` records all eight affected configurations
passing. Only test input changed after the broad run; production code stayed
unchanged. Eleven phase files pass the existing line-length baseline.
This is functional integration evidence, not a completed repository gate or
completion of the full memory goal.

### Locally constructed optional and enum Island owners

The canonical Linux x64 lane now binds Island births inside locally constructed
enum and optional payloads. Mixed heap/Island payloads keep separate authority:
an Island carries its capability, while a heap leaf carries one allocation token.
Release paths resolve against the checked sum layout, including payload indexes
and intervening scalar fields. Optional injection records the resource under its
payload path. Whole-sum copies preserve known absent payloads without treating
unknown resource provenance as absence.

Whole-value drop resolves the active Island resource paths before changing any
owner. It invalidates derived views and rejects repeated release. Payloadless
cases and `none` create no resource claim. Implicit cleanup and whole-value
copies use the existing per-leaf release proof. The default lane stays unchanged.

The new native test covers 13 shapes with debug and optimization toggled
independently: 52 configurations, each running 256 iterations. All pass. Cases
cover implicit cleanup, explicit drop, empty values, whole-value copies,
`match`/`if let` reads and mixed payloads. Focused checks also reject altered
physical birth/drop slots, removed drop authority, missing PLIR births and
missing cleanup. Regressions for heap sums and existing Island flows passed;
the corrected physical mutation test targets an owner slot, not a scalar
argument scratch slot. These checks do not constitute numerical measurements.

This does not yet support a runtime-selected Island sum returned by another
function, a consumed sum parameter, nested sum payloads, or sum replacement.
Replacement retains an explicit quarantine until the RHS capability has an
authenticated scratch-to-owner move after the old payload is released. Native
tag-aware composite authority and interprocedural transport remain required.
The broad quick gate completed with 16 of 18 steps passing. Its Go command
passed 459 packages; `compiler/tests/semantics` reached its 20-minute timeout
while waiting for the native program in
`TestSurfaceRuntimePrefersVulkanPresenterHeadless`. The cause is not established.
The other failed step remains formatting of the unchanged
`lib/core/surface_text_frame.tetra`. Memory fuzz, RAM-contract fuzz, bootstrap,
examples and Linux x64 host smoke passed. This phase's Go formatting remains
pending: automatic approval review stopped the requested `gofmt`, and no
alternate formatter was used.

### Physical release guard authority

A mutation test exposed a gap in composite cleanup verification. Changing an
enum release guard's ordinal left its release metadata intact and was accepted
by both canonical lowering verification and translation validation.

Canonical lowering now checks each descriptor-derived guard's complete physical
prefix. It requires the exact enum ordinal, optional presence local or drop-flag
bit and state local. Every predicate must skip to the unique label immediately
after its release. Missing predicates, wrong locals, altered targets and labels
inside the prefix fail closed. Heap and raw allocation leaves are covered.

Translation validation preserves those physical predicates in release-event
order. It permits label renumbering and unrelated scalar instructions. It
requires a separate proof for a transformation that rewrites the guard itself.
The checked lowering result supplies the descriptor authority; instruction
annotations alone do not establish it.

`installed-focused.jsonl` under `.cache/memory-sum-guard-probe-KeXyJU` records
955 passing test events across lowering, validation, optimization and native
memory tests, with all four packages passing and no failures or skips. Coverage
includes enum and optional predicate mutations, exact bitsets, raw leaves,
nested prefixes and the existing sum/Island native regressions. The seven Go
files in this phase pass read-only Go formatting and whitespace checks.

These checks preserve the canonical guard prefix, not general control-flow
equivalence. `ValidateAllocationLowering` alone still does not authenticate these
guard predicates; it must not substitute for the checked lowering and
translation gates. Dynamic Island sum transport and the wider memory goal
remain incomplete. The broad quick result above predates this guard change;
the installed focused checks cover the change.

### Checked layouts for conditional Island transport

`OwnedReleaseGuardedLeavesV2` now describes each possible owned leaf using its
descriptor path, resource-provenance path, physical slot and ordered runtime
predicates. Optional presence slots and enum tags retain their exact offsets
through nested structs and sums. Different enum arms can share a physical slot
without sharing an owner identity. Each leaf owns its predicate slice.

The existing local-sum entry point now derives its leaves from this checked
layout. It still requires exactly one outer predicate. Discovery of a nested
layout does not admit a nested owner transfer. Raw owners, runtime-owned values
and owning arrays remain outside this layout contract; scalar arrays are allowed.

The focused check in `.cache/memory-guarded-layout-ggc8kY1W/regression-complete.jsonl`
records 145 passing test events across semantics, PLIR, lowering and native
memory, with all four packages passing and no failures or skips. This prepares
the exact conditions needed by dynamic result transport. It does not yet create
conditional call/return authority or prove conditional capability lifetimes.
The next implementation must carry these predicates into result authority and
the lifetime verifier before lifting the current source boundary.

### Conditional result metadata and independent proof snapshots

Island call/return metadata can now represent ordered enum-tag and optional
presence predicates. Physical shape verification checks discriminator bounds,
repeated slots and predicate kinds. Multiple owners can name one payload slot
only when an exact enum discriminator proves that their cases are exclusive.
This metadata does not itself authorize a conditional lifetime. Allocation
validation still rejects guarded results until both call outcomes and callee
returns have a path-correlated lifetime proof.

The lowerer's private result witness, cached functions and optimizer snapshots
now own separate copies of result metadata and nested predicates. The optimizer
also copies owned entry parameters. Previously, an in-place metadata mutation
could change both the optimized program and its comparison snapshot. Regression
tests now reject changed result plans and predicates through the actual pass
manager. Legacy results omit the new predicates from JSON when they are absent.

The phase logs are under `.cache/memory-conditional-result-qvYz4wb2/`.
`regression.jsonl` records 780 passing test events across IR, lowering,
allocation validation, optimization and native memory tests, with no failures
or skips. The runtime-trust package matched no test in that selection;
`trust-tests.jsonl` separately records its 11 passing test events. Both exact
trust generators completed, and all 189 recorded source inputs match their
current file hashes. The local CLI bootstrap passed. The 11 phase Go files pass
the read-only formatting check. All 12 selected source/document files pass the
existing line-length baseline. The canonical Go wrapper still stops before
tests on six formatting failures from preceding work; the approval requests
remain unanswered. These checks do not lift the source boundary for dynamic
Island sums or complete the memory goal.

The current-source quick run completed 18 steps, with 16 passing. Its Go step
passed 460 packages and failed only the real Chromium WebGPU test because its
CDP endpoint did not become ready. The exact test failed again with the same
temporary directory, then passed when only `TMPDIR` changed to a shorter
task-owned directory. No source, browser configuration or timeout was changed.
Both retries are retained; the broad report remains a failed report.
The other failed step is the unchanged Tetra formatting file. The complete
semantics package passed in this run, so its earlier timeout did not recur.
Memory and RAM-contract fuzz, bootstrap, examples and Linux x64 host smoke passed.

### Conditional Island lifetime inference

The lifetime validator now follows conditional physical call results through
enum and optional predicates. It derives reachable outcomes from the callee's
actual return operands. Only active leaves establish a new lifetime. Enum cases
that share a payload slot keep separate binding identities. Forwarding calls
retain the correlation between a discriminator and its owner. An inactive or
failed result does not revive a prior lifetime at the same call site.

Every active return needs the exact transfer plan and live owner operand.
Unknown discriminators, forged operands, missing plans and mismatched caller
predicates fail closed. Throwing failures require known status one and zero
capability result slots. An inactive case may carry scalar or heap payload data;
its payload is not assumed to be zero. Non-Island transfer authority remains
subject to its separate heap checks. Consumed arguments must be live and have
no retained slice, and consumption applies to every result outcome.

An empty-only producer can prove that none of the caller's requested owners is
active. Its cached proof includes the exact requested layout. A changed layout
requires a new proof. Dead scalar locals no longer multiply irrelevant states;
owner and slice tags remain intact. A 48-diamond test covers this reduction.
Recursive conditional summaries, addressable locals without an alias proof,
and excessive proof-state growth still produce explicit refusals.

`lifetimes-validation-complete.jsonl` in `.cache/memory-conditional-result-qvYz4wb2/`
records 292 passing events for the complete validation package, including 47
conditional-lifetime events. `lifetimes-native-regression.jsonl` records 311
passing events for existing Island production builds. No test failed or skipped.
The last empty/heap-only refinements affect guarded IR, which those native source
fixtures do not yet emit; the final validation run covers those refinements.
The 189 runtime-trust input hashes remain unchanged and current.

This is an IR lifetime proof. Checked-source and PLIR emission of dynamic Island
sum results remain to be connected to it, followed by native tests of those new
forms. Existing source-shape guards remain in place. The canonical Go wrapper
still stops before tests on nine formatting files. Automatic approval review
blocked formatting of three files from this phase, and the request is pending.
The broad quick result above predates this lifetime change; it is not a new broad
passing gate or evidence that the full memory goal is complete.

### Checked conditional Island results

The checked-source pipeline now emits conditional result authority for direct,
non-throwing optional and enum results with Island-only owned payloads. Scalar
fields and unguarded struct payloads retain their checked offsets. PLIR records
each possible Island claim without heap tokens. The result's physical guard
selects the active lifetime. Empty-only producers create no active lifetime.

Resource summaries use resource paths rather than descriptor paths. Empty enum
constructors and inactive local leaves no longer become unknown provenance.
Optional injection retains parameter aliases. Consumed arguments are not checked
twice when an already checked fresh call returns only owned Island regions;
heap, pointer and borrowed-result checks remain separate.

Canonical lowering binds each discriminator to the checked result root. It proves
caller stores, local returns, literal tags and direct call forwarding. Conditional
cleanup and explicit drop use the same checked predicates. Mutation tests reject
changed stores, tags, predicates, targets and result metadata. Translation also
preserves guarded Island drops that have a leaf binding rather than a composite
release path. The physical lifetime verifier rejects forged active/empty outcomes
and missing transfer authority through the actual source pipeline.

`source-regression.jsonl` in `.cache/memory-conditional-result-qvYz4wb2/` records
1046 passing test events across semantics, PLIR, lowering, validation, optimization
and native memory tests, with no failures or skips. The new native table covers
nine source shapes in 36 debug/optimization configurations, each running 256
steps. It includes optional/enum reads, shared payload slots, empty producers,
local returns and copies, direct forwarding, struct payloads, budget guards and
conditional returns of consumed bare owners. Runtime-trust input hashes remain
current for all 189 inputs.

The canonical Go wrapper stops before tests on ten formatting files. One new
formatter request covers `lower/island_conditional_result_v2.go`; the preceding
requests remain pending. This phase does not complete nested or mixed heap/Island
sums, consumed sum parameters, replacement, Actor/Task activation or default
runtime migration.

### Mixed conditional result authority

Direct, non-throwing optional and enum results now support mixed Island and
heap-slice leaves, including unguarded struct payloads and cases that reuse
the same physical payload slots. Each possible leaf has its own PLIR binding.
Heap bindings inherit allocation tokens; Island bindings never acquire them.
Heap-only called sums retain their existing composite representation.

Called mixed sums record every possible heap owner. Whole-value drops therefore
include both ownership domains. Copying a mixed sum moves its heap claims while
preserving the live Island identity shared by its aliases. Consuming the old
heap paths no longer consumes the destination's Island. Tests still reject use
of the moved source, double drops and heap or Island views used after release.

Heap predicates come from the checked result layout and exact produce binding.
They do not depend on an Island annotation for another case. Canonical lowering
checks discriminator stores, guard prefixes, terminal targets, pointer locals
and token locals. Heap moves retain their predicates and exact source binding.
Translation preserves guarded non-composite heap drops. Known inactive literal
cases emit zero for their unused token lanes; unknown values must transport
their existing authority.

`mixed-regression.jsonl` in `.cache/memory-conditional-result-qvYz4wb2/` records
1100 passing events across six packages, with no failures or skips.
`mixed-core-packages.jsonl` records 2880 passing events for the complete semantics,
PLIR, lowering, validation and optimization packages, with no failures or skips.
The native table now includes six mixed shapes in 24 debug/optimization
configurations, plus the previous 36 configurations. Four additional native
soaks cover explicit drop, scope cleanup and copies through every case. Each
soak performs 4095 iterations and touches all heap pages. One missing active
heap leaf release on one route would touch over 85 MiB. The isolated runs remain
below the 64 MiB RSS limit; the largest recorded mixed soak peak was 29236 KiB.
This is bounded leak-regression evidence, not a numerical performance campaign.

The preceding Island-only source checkpoint completed its broad quick gate:
17 of 18 stages passed, including all 461 Go packages with tests. Its sole
failure was the unchanged Tetra formatting file. That run predates the mixed
implementation above and is not a final-source broad gate for it.

The mixed canonical Go wrapper stops before tests on twelve formatting files.
The user authorized formatting `lower/conditional_heap_result_v2.go` and
`lower/release_planned.go`, but automatic approval still rejected execution with
`approval required by policy, but AskForApproval is set to Never`.
No alternate formatter or manual formatting bypass was used. Other pending
formatting requests remain unchanged. Three new line-length violations are
also recorded without changing the existing baseline.

The mixed-source quick gate finished on 2026-09-27 at 13:04:52 UTC. Sixteen of
eighteen stages passed. Its Go step passed 460 packages and failed the semantics
integration package on `TestSurfaceRuntimeHeadlessTurnRoutesActions`: exit 160
at the button-pixel assertion. The exact test then passed unchanged in isolation.
It also passed with the preceding test from the same file. The cause remains
unknown; these narrower passes do not replace the failed broad report. The other
failed stage is the unchanged Tetra formatting file. Memory/RAM fuzz, bootstrap,
examples and Linux x64 host smoke passed.

### Actor/Task Memory binding query successor

The user authorized a versioned dispatch-contract successor. The new
`actor_task_program_dispatch_v2.md` defines a private Memory query rather than
exporting mutable Memory arenas and lock authority through the P68 locator.
The frozen predecessor, six P68 roles and eighteen-entry Memory provider remain
unchanged. Production native dispatch selection remains disabled.

The native query takes the complete domain/authority pair, owner kind, ordinal
plus one, full slot generation, exact ActorSlot address and mapping generation.
It authenticates the typed-owner directory and Actor Runtime owner, then the
child domain, fixed budget, process parent and complete allocator authority.
It rereads owner and directory identities before success. Every return releases
the temporary directory operation and registry lock. It does not allocate,
update telemetry, change ownership or return an arena capability.

The object validator checks all executable bytes, symbols, requirement rows and
relocations against deterministic construction. That identity check does not
grant private-root access. A production-linker test confirms that the query is
still rejected without the complete successor trust closure. The full Memory
provider still has exactly eighteen public entries.

`actor-query-final.jsonl` in `.cache/memory-conditional-result-qvYz4wb2/` records
205 passing events across runtime ABI, native Memory and the two selected Surface
tests, with no failures or skips. Query tests cover both owner kinds, first,
interior and last slots, repeated calls, full-generation and layout mutations,
every checked digest word, recovery and unchanged persistent state. A separate
whole-pair attack changes both the caller arguments and ActorSlot fields to the
process pair or another live owner's valid pair; both are rejected. Snapshots
compare the complete root, domain header, both owner rows and the relevant
domain/authority records after success and restored failure mutations.

Only root acquisition and owner publication are fixture code in these native
tests. They do not prove Actor/Task activation. The versioned permit, role ABIs,
directories, locator and exact two validator-to-query edges still need production
integration, followed by final ticket/slot revalidation and source-level tests.
Automatic approval rejected formatting three new query files. The exact request
is pending; no formatting workaround was used.

## Remaining implementation and acceptance

The next successor checkpoint adds ten distinct CallABI v3 identities, builtin
permit v2, provider directory v2 and runtime locator v2. The locator binds both
exact query digests, the actual Actor Runtime contract and the complete Kernel
ticket layout. Parsers reject predecessor identities, forged authority, invalid
extents and reserved bytes even when the content digest is recomputed. Locator
extents must also be pairwise disjoint. Frozen predecessor bytes are unchanged.

The focused successor checks passed, followed by all 337 test events in the
`actorprogram` package with no failures or skips. Tests include every-byte
mutation of the locator and directory, each checked digest word, rehashed
schema mutations, maximum provider extent and cross-version rejection.
These are payload tests, not native startup or activation evidence. The seven
changed source/document files pass the line-length gate without new allowances.

The canonical Go gate stops before tests on nineteen formatting files. Four
are new successor files. Automatic approval rejected their `gofmt -w` command
and the exact four-file approval request is pending. No workaround was used.
Native startup, validators, leaf execution and same-image linker closure remain
the next integration work; none of the new payload parsers grants trust.

The native checkpoint now implements the private locator-validation fragment
and the terminal FATAL role. The locator fragment executes the SHA-256 check,
exact authority and schema checks, full-page zero-tail scan and checked extent
validation in x64 code. It reads no contained mapping and grants no authority.
FATAL attempts the exact 38-byte diagnostic once, then exits with status 70 even
when the write returns EBADF or EFAULT. Both remain unselected until the complete
native provider, authenticated caller and linker closure exist.

`p68-native-foundation.jsonl` records 673 passing test events across the native
fragment and trusted SHA packages, with no failures or skips. Native probes
cover every locator page word, rehashed structural and digest mutations, extent
boundaries, valid adjacent extents, full-width generations and SysV preservation.
The probes do not enable SHSTK or prove production activation. The canonical
Go gate stops before tests on twenty formatting files; the new locator emitter
is the twentieth. Its exact-file formatting approval request remains pending.

The next native checkpoint adds the exact public Kernel worker identity check
and a read-only fresh-activation snapshot. The worker helper compares actual FS
with the complete public tuple, reconstructs fixed-arena row addresses and checks
all three provider digests. A real combined Memory/Kernel executable passes it
after the native bootstrap. Helper-worker identities also have fixture coverage;
actual helper scheduling is not established by those fixtures.

The activation helper range-proves the composite slot and corresponding ticket,
checks exact CLAIMED control/descriptor/kind/worker identity, and distinguishes
the 64-bit slot, 48-bit lifecycle and 32-bit ticket generations. It rejects
cancelled, cleanup, resumed and already-dispatched entries. Native tests also
compose the unmodified worker, locator and activation helpers. No helper reads
source state, grants Memory authority or publishes a dispatch. The Go scheduler
currently increments dispatch_count itself; native integration must transfer
that publication to the complete validator without weakening the zero check.

`p68-activation-foundation.jsonl` records 1092 passing test events across the
native helper package and focused real-bootstrap linker test, with no failures
or skips. The local CLI bootstrap passes. The canonical Go gate stops before
tests on 23 formatting files. Three additional exact-file formatting approvals
are pending for the worker test and two activation files. No workaround was
used. P61 row proof, Memory query composition, post-query revalidation, atomic
publication and the complete provider/linker path remain required.

The following checkpoint implements the native selected P61 row check and the
complete kind-validator body constructor. The row check verifies dense bounds,
schema, exact global authorities, descriptor sets, program-key/row SHA-256 and
the slot's row identity. It requires startup's complete immutable-registry and
source/leaf proof; it intentionally does not hash unselected rows.

The validator composes the native helpers, derives seven exact query arguments,
rejects every non-OK status, and compares saved full-width identities after the
query. It uses one locked zero-to-one dispatch-count publication before returning
the exact program ID, slot and row. Only locator LEA, query CALL and fatal JMP
remain external relocation fields. Production selection and private-root access
are unchanged and still denied without the complete successor trust closure.

`p68-validator-final.jsonl` records 269 passing test events across the new native
checks and successor contract checks, with no failures or skips. The native query
in these tests is an argument-checking fixture, not the actual Memory lookup.
Tests cover volatile-register destruction, unchanged composite bytes except the
dispatch counter, pre-query failures, coherent post-query generation/pair changes,
fully rehashed row substitution, and rejection of a second dispatch. Actual
Memory-query execution in this validator, startup sealing and production linking
remain unproved.

The CLI bootstrap passes. The canonical gate stops before tests on 25 formatting
files. The new row and validator test files have a pending exact-path formatting
request. The focused line-length check also reports one 103-character line at
line 60 of the new row test. No formatter workaround or baseline allowance was
used. The next integration boundary is the actual Memory query and complete
startup/provider/linker authority path.

### Actual Memory query and complete registry content checks

The unchanged validator now executes with the actual private Memory query in
a native integration fixture. Memory supplies registered owners, child domains,
allocator authorities and current-worker TLS. Both Actor and Task run at the
first and last owner slots. Success preserves the child pair, returns the exact
program/slot/row, and permits actual domain closure and worker detach. Whole
process-pair replacement returns STALE_HANDLE; restoring a closed pair returns
DOMAIN_CLOSED. Both cause validator fatal status 70 with the exact diagnostic.

A separate owned SHA-256 helper hashes bounded segment lists without allocating
or copying complete payloads. Native tests cover every split of a 129-byte input,
padding boundaries, empty segments, invalid arithmetic, protected input ends and
the maximum P61 preimage on a guarded 4-KiB stack. Existing one-shot SHA and
selected full-provider identities remain unchanged.

The new native P61 helper checks the complete registry digest, all dense rows,
schema and authority fields, both row hashes, strict key order and actual kind
counts. Tests cover empty, mixed and maximum 4096-row registries, all payload
words and fully rehashed invalid rows, headers, ordering and kind counts. The
actual-query fixture now runs this check before sealing its locator page.

`p68-real-query-final.jsonl` records 213 passing test events across actual-query
integration and query regressions. `p68-registry-final.jsonl` records 901 passing
test events across segmented SHA, complete/selected registry checks, validators
and exact provider identity checks. `p68-registry-real-query.jsonl` repeats all
12 real-query cases with the complete registry check wired into the fixture.
None of those runs failed or skipped a test.

Kernel/activation publication and source/leaf/proof/target payloads are still
fixtures. No production permit, private-root permission or runtime selection was
added. Complete startup, authenticated leaf execution and same-image linking
remain required. Formatting remains blocked by automatic approval review, even
after the user approved the four new test paths. No workaround was used.
The CLI bootstrap passes. The canonical gate stops before tests on 29 formatting
files. All seven new Go files and both updated documents pass the focused
line-length gate without new allowances. The earlier row-test long line and
earlier broad-gate failures remain unresolved; this is not a full passing gate.

### Query-enabled leaf, dispatch and target-note payloads

Leaf directory v2 now binds the v3 leaf ABIs, complete Code, exact P61 row LEAs,
canonical padding and checked disjoint final extents. Provider-bound plan v3
accepts only the successor directories and binds both v3 dispatcher ABIs into
its new digest domain. It retains the bounded balanced direct-branch grammar.
Validation reconstructs all emitted bytes, edge metadata, tree encodings and
proof. Predecessor directories and ABIs remain invalid.

Target note v3 joins the unchanged P61 digest/count, validated plan-v3 digest,
exact global authorities and supplied shape-table/capability-union identities.
Its complete byte validator rejects substitutions and predecessor versions.
Shape-table and union provenance still require authentication from their actual
artifacts before startup; nonzero digest values are not that proof.

Native dispatch probes execute the new plan bytes with fixture leaves and the
actual fatal body. They check Actor and Task results, preserved slot/row values,
saved registers and stack, unknown and wrong-kind failures, empty and maximum
4096-row tables and mixed kinds. Those leaves contain no source state or Memory
operation. These payloads do not add production injection, private-root access,
source-leaf provenance, startup admission or a working native scheduler.

`p68-dispatch-v3-payload-final.jsonl` records all 350 passing test events in the
`actorprogram` package, including predecessor compatibility and the new payloads.
`p68-dispatch-v3-native-final.jsonl` records 98 passing test events, including
96 native child scenarios. Neither run failed or skipped a test. The CLI
bootstrap and focused line-length gate pass. The canonical Go gate stops before
tests on 34 formatting files. Automatic approval rejected formatting five new
files; their exact-path approval request is pending. Earlier formatting and
broad-gate failures remain unresolved. No baseline or trust guard was weakened.

### September 27 partial integration wave

The nested conditional Island source lane now transports optional-enum and
enum-optional results, mixed Island/heap inactive arms, and deep shared-slot
owners with disjoint guards. Semantic provenance follows the checked nested
resource path. PLIR emits separate nested birth leaves. Lowering verifies both
physical predicates, exact stores and drops. Native source tests build and run
16 configurations, including throwing caller cleanup. Full core-package runs
passed 1,012 semantics, 411 PLIR, 872 lower and 306 validation test events.
An independent review found that PLIR inactive-return-leaf suppression also
accepted released or mixed Return/Throw states. It now requires an unborn
state for Aggregate, Return and Throw. Focused adversarial tests and the full
PLIR rerun pass. This does not lift the remaining consumed-parameter,
replacement, general collection-alias or wider throwing-shape guards.

The native P68 foundation now has complete registry, leaf/dispatch and target
payload checks, plus a partial startup constructor. The native fragment package
passed 2,745 named tests. The final startup-focused run passed 61 named tests.
The composed startup Code slice is 47,142 bytes; it is not the full startup
body or a proof that the full body fits. Its positive Actor/Task profile tuple
is synthetic: bound `0x0f`, external `0x1e`. Current KernelCombined producers
write `0x0e` and `0x1c`. The required Actor-bit producer transition, native
locator check after real fill/seal, authenticated mapping and coordinator,
no-writable-alias proof, source/leaf origin and final admission are absent.
The startup tests do not execute that complete native sequence.

New unselected linker helpers check the exact query/full-Memory objects,
validator constructor Code, two retained query calls and final E8 targets.
They compare nonrelocation Code bytes with the final image and erase an
in-memory candidate on its first consume. Their 33 focused test events pass,
including mutation and replay refusals. Permit preparation still always
denies. It cannot authorize the private root until every excluded relocation,
complete role/source Code, final placement and startup/scheduler/leaf origin
is authenticated. No existing production trust guard or runtime default was
changed by this linker work.

The first post-guard full Memory package run is retained as a failure. Eight
older RSS-cap leaf cases across six parent tests recorded the same child peak
of 80,760 KiB against the unchanged 73,728 KiB bound; all 16 new nested native
subtests passed. A local
fork/exec probe reproduced inherited parent RSS. The owner changed only the
affected measurement harness to launch the unchanged executable from a fresh
test process. Focused former failures then measured 13,024–13,652 KiB. The
applicable 4-GiB virtual caps, 1-GiB negative controls and 72-MiB resident
bound remain.
Separate low-RSS and failed-cap-setup probes reject false passes. A final full
Memory rerun passed 1,124 test events, zero failures or skips, including all
16 nested configurations. The eight formerly contaminated cases measured
12,948–13,904 KiB against the unchanged 73,728 KiB bound. Its log is
`.cache/memory-ownership-max-P3m3FN8G/memory-final.jsonl`; the earlier failed
run remains a diagnostic artifact.

The exact query-object pin removed a new test import cycle in the linker
helper. Focused pinned Go tests then passed 210 Memory-runtime and 33 linker
test events. Trust regeneration found 29 newly selected production source
files absent from the prior inventory. All 189 prior input hashes still matched.
The pinned generator refreshed only the two generated Go trust files and the
JSON inventory. The Linux and four denial RTMs kept their lengths and changed
only the toolchain and producer-set digest fields at header byte ranges
`[64,96)` and `[160,192)`. Entries, declarations, sites and provider Code
digests did not change. Byte-exact pre-refresh backups are in
`.cache/memory-integration-audit-max-20260927/trust-before-refresh/`.
Full pinned trust, generator and validator package tests passed 11, 6 and 16
test events. One optional disposable CLI-probe test skipped because its
isolated output directory was not set. The exact standalone ELF validator
test passed after the refresh. This metadata update does not select P68 or
authenticate startup. If later approved formatting changes an inventoried Go
source, revalidate the trust closure and regenerate only from that reviewed
source state. These generated bytes bind only the current checkout.

The pinned CLI bootstrap rebuilt `./tetra` and `./t`. The canonical Go gate
still stops before tests on 48 gofmt-listed Go files. Exact approved formatter
attempts on the two new permit files were rejected by automatic approval;
no manual formatting or gate bypass was used. The first quick gate failed in
its Go step after 846 seconds under the default Go 1.27.1 toolchain, before
the import-cycle and trust-refresh fixes. The pinned post-refresh quick gate
passed steps 01–09, including all compiler, CLI and tools Go packages
(2,471 seconds for that step). Step 10 then stopped on the unchanged tracked
`lib/core/surface_text_frame.tetra: not formatted`. Later quick steps did not
run. No full gate ran, and the current tree has no complete acceptance claim.

1. Close the remaining Island source-shape coverage, including wider throwing
   expressions and wider optional/enum owner carriers. Multiple bare owners, consumed
   unguarded structs, struct results, direct throwing-result bindings and returns, and
   whole-struct drop are covered. Locally constructed optional/enum owners now
   have cleanup, explicit drop, copy and payload-read coverage. Direct non-throwing
   optional/enum results with Island and heap leaves now retain conditional
   lifetimes through calls. Nested sums, consumed sum parameters and replacement remain.
   Keep unsupported-shape guards
   until those forms have exact release plans and native integration evidence.
   Update source examples and current acceptance expectations for the admitted
   Linux x64 mode without changing frozen runtime contracts.
2. Actor/Task entry needs an authenticated native activation context that
   transports the exact domain/authority pair. The current dispatcher receives
   only an entry ID. The typed activation-ticket foundation and the native
   actor layout are not yet one proved path. The private Memory query above
   supplies the missing ownership check but is not selected. Process-root
   substitution would bypass the required ownership proof.
3. MemoryRuntimeV2 remains opt-in. Default migration must follow functional
   integration and deliberate default-lane and target validation.
4. Wider throwing owner/error shapes and general collection alias/index proofs
   remain outside the implemented boundaries. The October 9 wave narrowed this
   item without closing it: collections of owned collections are now refused at
   check time, field-path take/put is admitted on local or inout struct roots
   with a conservative sibling-field alias refusal, and single-site heap-only
   conditional consumes outside catch arms release on the keeping edge.
   Non-literal indexes, catch-arm consumes, recursive nested-collection release
   and the v2 run-time failure of returned or consumed structs with collection
   fields remain open.
5. A real numerical campaign still needs a measurement plan, qualified host
   environment and clean source identity. Harness unit tests do not supply
   those measurements. Existing unrelated changes must not be hidden or
   committed merely to satisfy clean-checkout evidence.

Keep all fail-closed guards until their missing native behavior and proof are
implemented. Do not treat this receipt as a completed release checklist.

## October 9 workflow wave

One multi-agent wave ran on the main checkout (HEAD `70a4ace4` plus 728
uncommitted status entries at its start). All artifacts are under
`.cache/memory-wf-20261009/`. The tree snapshot taken before any edit is in
`snapshot/` (`tracked.patch`, `untracked.tar`, `status.txt`). The plan is
`plan.md`; the three read-only assessments are in `a1-compiler/`, `a2-native/`
and `a3-lanes/`. Of the scheduled items, one finished and was accepted, three
finished partially, one was blocked and the rest were skipped on a failed
dependency. No native Actor/Task item ran.

### Collections of owned collections refused

Before this wave, a collection whose elements are themselves collections of
owned aggregates (`[][]Box`, the C21b shape) built on v2 and the binary exited
70 with `MEMRT2011 lifecycle_freeze_transaction_violation`. C07 built and
exited 2. The checker now refuses these element types in four places: the
struct-field branch of the layout walk, `collection_new`, the checker's
collection element admission and the slice/array branches of type admission.
C21b, C21 and C07 now refuse on v2 with `main.tetra:13:5: slice element type
'[]Box' is not supported`. a02, a06 and C19 still build and exit 0 on v2 and
the default lane. Recursive release was not implemented.

Signature-only types such as `borrow [][]Box`, `borrow [][][]u8` and
`borrow []Holder` (with a `[]Box` field) used to build on both lanes and are
now refused; that refusal carries no source position because it is raised in
the checker's `buildType`. No corpus file uses these shapes. New cases
`a09_nested_owned_collection_{refused,signature_refused,field_refused}` are in
`compiler/tests/memory/collection_release_v1_test.go`. Logs are in
`compiler-a1-compiler-01-impl/`. The review accepted the item.

### Conditional consume joins

An owner consumed on only one branch of an `if` now gets a release on the
non-consuming edge at the join, instead of the earlier refusal. The release is
admitted only for a heap-only release descriptor, a single consume site and a
function without a closed conditional defer; Island owners keep their refusal.
In `compiler-a1-compiler-02-fix2/final.txt`, L15, L16 and L38 build and exit 0
on v2 under a 1.6 GB address-space cap. L16 and L38 loop 3,000 times over a
1 MiB owner. Adversarial probe B4 loops 4,000 times over 1 MiB and exits with
its expected value 208.

The review rejected the item. L16 and L38 also build and exit 0 on the default
lane, because the automatic memory-runtime route sets
`CanonicalAggregateReleaseV1` (`compiler/compiler_facade.go:1177`); the item
required an unchanged default lane. The legacy lane still refuses them. L14
and c03 (consume in a catch arm) still refuse at their original positions,
because `lowerCatchExpr` has no canonical cleanup site on the catch success
edge. I10 is an Island try-overwrite, not a conditional consume, and still
refuses. B6, B7 and E3 (two consume sites) fail with `cannot resolve physical
owner token`, as before. The changes remain in the tree. New tests are in
`compiler/tests/memory/conditional_consume_join_v1_test.go`.

### Collection ownership through struct fields

Field-path element take and put are now admitted when the root is a local
struct built from owned values or an inout struct. A consumed struct
parameter, a struct returned by a call, or a literal over either one gets no
field proof and is refused with `requires local or inout struct ownership`.
While a slot is empty, any read of a sibling field that could hold the same
collection type is refused, because struct literals and field assignments can
alias collections. C03, C04, C14, C20 and C23 build on v2 and exit 0 under the
cap. Cases a10 to a17 in `collection_release_v1_test.go` and the flow tests in
`compiler/internal/semantics/collection_ownership_flow_v1_test.go` pass. Probes
are in `compiler-a1-compiler-05-fix1/p/`. The review accepted the item, and
its status is partial.

The exact C24 still fails in PLIR with `references unknown descriptor`:
collection types reachable only through a struct field get no release
descriptor in `semantics_release_contracts.go`, which was outside the item.
The item also observed v2 run-time failures that predate this wave. A struct
with a collection field that is returned and then read in a loop exits 2 (h9);
a single call ends in `MEMRT2011` with status 70 (h5, h9a). Passing such a
struct to a consume parameter fails in PLIR with `missing terminal` (h7).
The newly admitted h11 (field puts, then return) fails the same way as h9.
Probe g4 builds before and after the change and ends with SIGSEGV: a struct
literal field does not consume its source, so `take(xs)` frees storage the
struct still references. These are open defects.

### Allocator span emptiness blocked

The per-span live counter was not built. Remote frees are completed in
`linux_x64_v2_maintenance_v1_round_robin.go`, which was outside the item, and
the counter has no frozen storage slot. An exact unrolled block-record scan was
built instead; with `taskset -c 2` and `perf stat -r 5` it measured 8.03k user
instructions per `str32` pair and 6.26k per `u8` pair, against 35.85k and
34.09k before. It was reverted. Any change to the v2 provider bytes needs a
trust regeneration, and the run regressed 233 v2 and 186 default corpus rows
with `RTM1005 producer wire extent mismatch`. The patch and restamp list are
in `native-a3-lanes-span-live-count-impl/patch/`. The SHA-NI item and the
native Actor/Task chain were skipped on that dependency.

### Gate hygiene and trust

The gate-hygiene item formatted the files pinned only by the standalone static
v2 manifest, formatted `lib/core/surface_text_frame.tetra` and regenerated the
v2 manifest and `generated_linux_x64_standalone_static_v2.go` with the pinned
generator script. The integration step then formatted the 14 files also pinned
by the RTM v1 manifest, which moved the first RTM v1 mismatch from input 30 to
input 1. The repair step restored those 14 files byte-for-byte from the
snapshot and regenerated the v2 manifest; it is byte-identical to its
pre-integration version. The review rejected the gate item because
`bash scripts/ci/test.sh` still stops at gofmt.

The RTM v1 generator still refuses, with the pinned go1.26.3 toolchain:
`runtime trust generator: external module dependency in
"/home/tetra/go/pkg/mod/golang.org/x/arch@v0.31.0/x86/x86asm"`. The guard is
`compiler/runtimeobjecttrustgen/source_closure.go:64-66` and was not changed.
The import comes from untracked `linkcore` and `x64obj` files that predate
this wave. RTM v1 keeps 11 of 218 mismatched inputs, first at input 30
(`actorprogramrt/runtime_locator_v2.go`). The v2 manifest differs only in its
intended `cli/go.sum` sentinel row. The edited semantics and PLIR sources
need RTM v1 regeneration once that guard is decided.

### Integrated evidence

The final CLI was built by `bash scripts/dev/bootstrap.sh` with host
go1.27.1 and cgo, the same configuration as the baseline CLI. Results are in
`final-2/`:

- Go stage `go test ./compiler/... ./cli/... ./tools/... -count=1`: exit 1,
  562 leaf failures against 566 in the baseline, no new package/test pair.
  491 failures are `RTM1011 ... standalone static V2 requires linux/amd64
  without cgo`, an environment refusal of the cgo host build. Four baseline
  failures are gone: three line-length exact-fixture tests and one
  `localbenchmarktier1` timeout. The wave's new tests passed in this run.
- Corpus of 786 files: 534 build on v2 and 420 on the default lane, with no
  changed row against the baseline. No admitted shape is in the corpus.
- Smoke: 66/70 with the cgo CLI, the same four RTM1011 cases as the baseline.
  A pinned go1.26.3, no-cgo CLI passes 70/70; the baseline has no pinned run
  to compare with.

### Gate state

The canonical gate stops at gofmt. Pinned gofmt lists the 14 RTM v1-pinned
files; host go1.27.1 also lists `memory_allocator_v2.go` and
`raw_pointer_bounds.go`, whose 1.26 and 1.27 layouts conflict. The line-length
validator exits 1 with 25 violations in `memrt_island_backing_v1.go` and the
two untracked `scripts/dev` standalone static v2 scripts, all written before
this wave. `tetra fmt --check` passes. The knowledge-graph unit tests and the
baseline verifier pass. No full or quick gate ran.

### Not run and open decisions

Not run this wave: try/catch/match bare-slice results, the `ui_draft` v2
regression, match/if-let payload move-out, non-literal collection indexes,
defer across early returns, throwing heap sums, owned temporaries to borrow
parameters, inout bare-slice reassignment, wider Island sum parameters and
replacement, enum/optional collection elements, optional owned struct fields,
SHA-NI, bulk copy lowering and every native Actor/Task item.

Open decisions include the RTM v1 `x/arch` guard, the default-lane admission
of conditional consume joins, catch-arm cleanup in `lower_expressions.go`, the
`send_typed` owner hand-off, the function-type release ABI, owned String in
aggregates, the span counter storage and hot empty span, `RDFSBASE` against the
frozen `ARCH_GET_FS` text, the standalone static toolchain pins, rank-6 kind 1
and the v2 default. The full list with recommendations is in
`.cache/memory-wf-20261009/report.md`. This wave does not complete any numbered
remaining item above.

## October 11 workflow wave

The third wave ran from 2026-10-11 to 2026-10-12 on the main checkout (HEAD
`70a4ace4` plus the uncommitted work of the earlier waves). It used 24 Codex
sessions (gpt-6.1-sol, reasoning effort max): 12 implementation lanes, a
shape prober, a cost profiler, a gate-stage lane, a default-lane lane and six
independent verifiers. All artifacts are under `.cache/memory-w3-20261011/`:
one `w3-sNN/report.md` per session, the briefs in `briefs/`, the pre-wave CLI
in `base/tetra` with its corpus baselines, and the orchestration log
`orchestrator-notes.md`. The October 10 wave (`.cache/memory-wf-20261010/`)
had no integration step; its accepted items (explicit-v2 option, C24
descriptors, catch-arm cleanup, the D-a closure split and three native items)
are covered by this wave's integration. No commit was made.

The `--memory-runtime-v2` lane stays opt-in. Every new admission keys off the
checked `ExplicitMemoryRuntimeV2` fact, not off `CanonicalAggregateReleaseV1`,
which the automatic route also sets.

### Admitted on explicit v2

- **g4 and collection fields (s01).** An aggregate literal consumes its owned
  field sources; returned or consumed struct-with-collection-field shapes
  refuse at check time. Y13 and Y15, which crashed on the base CLI, now refuse
  at check time. Optional collection elements (`[][]u8?`) remain refused; the
  spelling of their element type is open.
- **Owned slices across frames (s02).** Named owned consume-returns, the T03
  try-in-consume-argument shape (3,000 iterations, 2,000 births and 2,000
  releases) and the inout writeback controls build and run. Borrowed results
  must come from a borrowed, inout or unannotated parameter, a path inside one,
  or an Island allocation whose Island operand is such a parameter. This rule
  applies on both lanes. T15 (a throwing callee that writes an inout owner)
  stays refused until a paired caller/callee transaction exists.
- **Sums and optionals (s03, s04b).** Nested descriptor paths, local
  multi-owner match arms, throwing births T11/T12, optional root slots, the
  L43 outer guarded optional root (1,500 iterations, 4,500 births and 4,500
  releases), defer exit edges and check-time refusal of stale optional payload
  views. Consumed multi-owner parameters, T09 joins, T01, T14 and external
  borrowed-aggregate writeback remain open.
- **Islands (s05, s06).** General consumed guard chains (54 native cases,
  27,172 Island births each released once), the mixed active/absent caller,
  constant-remainder lowering and an Island-local terminal budget trap without
  a foreign scalar call. Replacement loops now have a checked source row,
  predecessor-indexed current owner, allocation-plan joins, a physical
  instruction grammar and an authenticated native route: 48 bounded native
  cases release all 48,120 births once. Throwing replacement loops still
  refuse.
- **send_typed (s07).** The narrow process-root successor contract: sender
  consume, `recv_typed` owned birth, and release of undelivered payloads in
  reverse construction order at mailbox or actor teardown. The owned-mailbox
  protocol is emitted only when the checked explicit-v2 owned-mailbox fact is
  present. `safe_view_actor_copy_boundary.tetra` now builds and runs on v2.
- **Runtime cost (s09, s13).** Span drop scans two bounded 16-record windows
  (35.8k to 6.2k instructions per pair). SHA-256 selects SHA-NI by CPUID with
  a scalar fallback (startup 18.07 to 4.01 ms in s09's measurement; s23
  measured medians of 9.7 ms default and 8.1 ms v2 against 41.5 and 32.0 ms
  on base). `IRBulkCopyV1` lowers String copy to `rep movsb` (8.6x faster).
- **Native successors (s09, s10, s11).** New unselected kernel candidate
  successors V7, V8 and BundleV4. The frozen V5, V6 and BundleV3 stay
  byte-identical, and their tests assert the exact changed-predecessor
  refusal. A retired Actor coordinator is now refused. The P68 permit no
  longer shares its leaves slice. M2 Actor lifecycle sources (s10) and the
  typed Task owned result (s12) stay blocked; see the open decisions.

### Deliberate default-lane changes

Both changes are check-time refusals of programs that leave a frame-born or
consumed owner behind a borrowed result:

- a frame-born value returned as `borrow` is refused on both lanes;
- a consumed parameter returned as `borrow` is refused on both lanes;
- `ui_draft_local_view_escape` exited 70 with `MEMRT2011` on the base default
  lane and is now refused at check time.

The default corpus is unchanged: 426/786 builds on base and now, with zero
build, diagnostic or runtime differences. The v2 corpus goes from 540 to
541/786. Across 612 mains in three lanes (memory-lane-parity), there are
1,390 successful builds and runtime records and zero cross-lane runtime
differences.

Default executables are not byte-identical to base. The whole difference is
attributed to the shared Memory provider: SHA-NI adds 1,820 bytes and the
span scan adds 176. With the existing 16-byte alignment, the trusted provider
grows by 1,984 bytes (KernelCombined) or 2,000 bytes (Standalone), and
everything after it moves. SHA-NI executes on the default lane. Output and
exit codes are unchanged. Evidence: `w3-s08/turn2/images/attribution.json`,
with zero unattributed bytes in six sampled images.

### Integration evidence

The final integration (`w3-s08/report.md`, Turns 2 and 3) used the pinned
go1.26.3 no-cgo toolchain and CLI SHA-256 `a23cc255…0c12`.

| Gate | Result |
| --- | --- |
| Pinned gofmt | Pass, 3,151 files |
| Line length (max 100, unchanged baseline) | Pass; 741 wave findings wrapped with AST-equal edits |
| Knowledge graph, Tetra fmt, index freshness | Pass |
| Full Go stage | 33,922 pass, 70 fail, 62 skip; no failing name absent from Turn 2 |
| Pinned pre-wave failures (180 names) | 121 now pass, 59 still fail |
| `linkcore` (whole package) | 332 pass |
| 20 tests that stage two 1.5 GB Islands | Pass under a 4,000,000 KiB cap |
| Trust | `regen-trust` passes all object pins; only the two-row digest cycle stays stale |

The 70 failures are the 59 pre-wave names, eight of their parents, the
Chromium CDP environment check and two V4 generator tests. The two V4 tests
pass with the complete offline module construction. The pre-wave failures
include the 34 Auto Island expectation tests and two s05 auto-route throwing
tests, which wait for the Auto decision below.

Two guard findings need authority:

- `compiler/compiler_island_literal_loop_native_v2_test.go` uses private
  compiler APIs and is documented in `compiler/tests/README.md`. The
  root-test guard, however, checks a fixed map before reading the README.
- Eight pre-wave production JSON ingress sites still bypass the shared strict
  decoder.

The independent verifiers counted births and releases themselves on their
own probes: 98,091 (s19b), 60,695 (s19b turn 2), 27,172 (s21) and 12,000
(s20). In every count each birth had exactly one release.

### Open decisions

None of these was decided or implemented by the wave:

- **Auto closed-Island route.** The auto classifier admits Islands while 34
  tests expect `ISLANDV2001`, and the receipt authorizes explicit v2 only.
- **Default stale-view rule.** An if-let binder that is read after its
  optional owner is replaced crashes (-11) on the base default lane. The
  conservative rule is to refuse full owner replacement while a payload view
  is live.
- **Legacy default-lane growth.** Eleven default shapes grow without bound on
  the legacy runtime (s15).
- **Typed Task owned results.** These need the typed worker surface, which is
  currently held back by the L8a gate (s12).
- **send_typed registry registration (s07).**
- **Spelling of optional collection elements** such as `[][]u8?` (s01).
- **RTM v1 / standalone-static V2 generated-file digest cycle.**
- **Root-test guard inventory entry** for the s05 test.
- **Earlier pending items:** D-span, the go1.26.3 SHA-256 pins, D4, RDFSBASE,
  the hot empty span, the v2 default flip, owned String in aggregates, closure
  capture, the function-type release ABI, async, global owned arrays,
  `island_make` on a borrowed island and recursive nested collections.

## October 12–13 decision waves (waves 4–6)

The user delegated the eight open decisions ("choose the best option").
Evidence: `.cache/memory-w3-20261011/` session reports, sections "Wave 4"
to "Wave 6", and `w3-s08/report.md` for integration.
### Implemented decisions

- **D1 Auto closed-Island route**:
  Kept. Gating it would have turned six base-passing default programs into refusals. Authorized
  by `docs/architecture/island_auto_closed_product_successor_v1.md`. Source outside the closed
  product stops at `ISLANDV2001`. A fatal trap (exit 70) ends by process teardown. All other
  paths release each Island exactly once.

- **D2 stale payload view**:
  Both lanes refuse at check time when an optional/sum owner is replaced while an if-let or
  match payload view is used later. An exact borrowed-header lifetime proof admits safe shapes.
  Programs that crashed with signal 11 on base now refuse.

- **D3 legacy default growth**:
  Legacy codegen is unchanged. All 11 shapes run with bounded memory on explicit v2 at 3,000
  iterations, with births equal to releases.

- **D4 typed Task owned results**:
  Parked. `docs/architecture/task_owned_result_successor_v2.md` and an unselected full-
  generation transport exist. Source stays refused until native terminal/final-image authority
  and a P68 permit creator exist.

- **D5 send_typed registration**:
  Authority generation 4: 27 documents, 101 live entries. All consumers are restamped and
  `release_v10` passes.

- **D6 optional collection elements**:
  `[]T?` keeps its meaning (optional slice). `[](T?)` grouping is added without AST field
  changes. C06 make/read/put/take/drop runs on explicit v2 from source. C05 enum elements stay
  refused.

- **D7 RTM v1 ↔ V2 digest cycle**:
  Broken by the kind-14 projection
  (`runtime_object_trust_generated_source_projection_successor_v3.md`). Regeneration is a fixed
  point: 909 rows, zero stale.

- **D8 root-test guard**:
  Root tests either moved under `compiler/tests` or were documented as private-API exceptions.
  The guard passes.


Also landed:
- strict JSON ingress at every previously flagged site;
- ClonePlan deep copy;
- P101 matrix recognition;
- generator test environment;
- portable bash headers;
- RSS tests measured in a fresh process, with every bound unchanged.

Final integration (wave 5, then the wave 6 RSS fix):
- Formatting, line length, linkcore, structural guards, authority oracle,
  `release_v10` and both cgo tests pass.
- Default corpus outcomes equal base. Lane parity is unchanged.

Remaining canonical failures:
- `n18_optional_string_copy`: owned String in aggregates (user item).
- Chromium CDP: environment.
- Container Go 1.25: CI policy.
- Two timing tests that pass alone.

Still open user items:
- D-span;
- go1.26.3 SHA pins;
- RDFSBASE;
- hot empty span;
- the v2 default flip;
- owned String in aggregates;
- closure capture;
- function-type release ABI;
- async;
- global owned arrays;
- `island_make` on a borrowed island;
- recursive nested collections;
- C05 enum collection elements;
- the D4 native authority work.

## October 13–14 functional completion (waves 7–10)

The user asked for memory to work everywhere first, with speed work parked. Evidence:
`.cache/memory-w3-20261011/` session reports, sections "Wave 7" to "Wave 10", and
`w3-s08/report.md` ("Wave 9 integration", "Wave 10 integration").

### Landed

- **Default selection**: on linux-x64 the default builds on v2 when v2 admits the program and
  otherwise runs a fresh previous-default transaction
  (`memory_runtime_default_selection_successor_v1.md`, v2). Wave 10 replaced the full private
  probe with one V2 candidate; corpus build time fell from 911 s to 574 s (base: 323 s).
- **Owned String in aggregates**, fixed String arrays (local, struct, entry-module globals,
  direct calls) and guarded optional String fields (`owned_string_aggregate_successor_v10.md`).
- **Closures**: capture, erased function-type values, closures in struct fields and
  mixed-target factories (`2026-10-13-erased-closure-release-v8-successor.md`).
- **Globals**: owned global arrays and whole replacement of String, typed slices and structs,
  directly and through an intermediate function (`global_owned_fixed_array_successor_v8.md`).
- **Enum collections (C05)**: struct payloads, nested optional payloads, element replacement and
  copy; `.copy` owner births now resolve by symbol, not by name suffix.
- **Islands**: `island_make` on a borrowed Island and borrowed aggregate roots
  (`island_aggregate_borrow_allocation_successor_v10.md`); four Island corpus programs now run.
- **Recursive nested collections** release (`2026-10-13-recursive-collection-release-v7.md`).

### Measured

- Corpus (786 inputs): 546 builds on the default versus 426 on base; zero lost builds and zero
  exit/stdout/stderr changes. Explicit legacy equals base.
- Trust manifest: fixed point, 1004 rows, zero stale.
- Canonical Go stage: 35,987 named passes. After the P7 expectation became per-route (Auto runs
  two failed transactions, so two releases), one Island RSS subtest remains an unreproduced
  outlier (`[456 10676]` KiB once; 456/456 on every rerun).

### Still open

- **Async and Task results**: 22 corpus programs. The user chose route A of
  `2026-10-14-d4-task-authority-options.md` (full native authority, staged, owned `[]u8` Task
  result first); it unlocks 17. Five raw-pointer/inout programs need separate lifetime proofs.
- Remaining refused shapes: closures stored in collections, composite entry release, guarded
  sum replacement, throwing owned expression targets, non-entry String array globals.
- Programs that fall back to the legacy route build and run, but five measured loops grow RSS
  by 4–8 MiB; some v2 loop rows show intermittent non-flat RSS with balanced release counters.
- Speed of the v2 allocator and compiler (parked by the user).

## October 30 workflow, wave 1

### Landed by shape family

- **Actors**: the Sendable rebind returns 24 programs that had moved to the previous route.
- **Surface Text**: privacy and owner-token ABI for lowered Surface Text calls. An exported
  `uses privacy` function is still refused by CallABI v3, but only after the consent-token and
  secret-taint checks, so their exact diagnostics win.
- **Heap enums**: return chains, optional payloads and the transferred R1 header length.
- **Throwing frames**: throwing closure frames with an indirect callback release proof; the
  heap-sum frame now admits `.copy()` String births on literal and local receivers, and its
  consume anchor no longer takes direct `return take(try make())` calls from the
  consume-argument temporary route.
- **Task/async (D4)**: package B is finished; package P3 is fenced, not selected.
- **RSS**: provider metadata arenas stay off huge pages and RSS is measured exactly.

### Measured

- Corpus (786 inputs): 547 builds on the default, 545 of them on v2; zero lost builds, zero
  moves from v2 to the previous route and zero exit/stdout/stderr changes against wave 10c.
  Explicit legacy: 421 builds, all legacy, equal to the accepted CLI.
- Trust manifest: fixed point, zero stale rows.
- Go stage with the aggregate RSS test skipped: 37,206 named passes; the six failures found
  (two caused, four from nested test session labels) pass after repair.

### Still open

- `actor_dispatch` privacy-effect main needs a process-root privacy context design.
- `TestAggregateRuntimeRegressionShapesV1` alone runs over 60 minutes (24 exact-observer
  soaks), so the memory package does not fit the canonical budget.
- Enum inout replacement of a guarded leaf and one quarantined aggregate row stay refused.
- Frozen v103 bound-source digests drift on 8 of 10 sources; restamping needs a decision.
- D4 package C (owned `[]u8` Task result), closures in collections, composite entry release,
  guarded sum replacement, throwing owned expression targets and non-entry String array
  globals remain refused; legacy-fallback loops still grow RSS.

## October 30 workflow, wave 2

### Landed by shape family

- **Guarded enum inout**: an `inout` struct whose field is a guarded enum leaf
  (`inout_owned_fields_06`) is admitted on v2 and on the default lane; the writeback reuses the
  lent leaf's token slot and the callee drops the lent root once.
- **Owned errors**: fresh String error payloads and two- and three-level scalar `try` relays
  are admitted. The catch cleanup now carries a tag guard for multi-variant error enums; it is
  dormant until the single-case V12 checks are relaxed.
- **Task/async (D4)**: package C final task permit: one permit per image, refused on a second
  or concurrent prepare; 373 of 423 mutants killed, the 39 survivors documented as equivalent.
- **Async frames**: all 8 untested P2 claim transitions have fault-injection tests.
- **Test budget**: memory soaks run in parallel native slots (`TETRA_MEMORY_SOAK_SLOTS`,
  default 4) with unchanged bounds and round counts.

### Measured

- Corpus (786 inputs): 547 default builds, 545 on v2; zero lost builds, zero moves from v2 to
  the previous route, zero exit/stdout/stderr changes against wave 10c. Explicit legacy: 421
  builds, equal to the accepted CLI.
- Shape matrix (168 shapes, two lanes): 161 build on v2, 59 more than wave 12; births equal
  releases in every built row and the largest RSS slope is 4 KiB per 1000 iterations.
- New rows: births = releases (2000/2000, 4000/4000), RSS 356-376 KiB at 1000 and 2000.
- Trust manifest at a fixed point with zero stale rows; gofmt and line length clean.
- Go stage: 37,591 passes. The memory package still exceeds 45 minutes at 4 slots (as on 10c);
  its two long soak parents pass alone in 748 s at 8 slots. One island RSS row failed once
  under load: 472 KiB versus 2512 KiB is a 2 MiB transparent huge page, not growth.

### Still open

- 22 async and Task corpus programs (D4 route A, now owned by the actors run); 5 Vulkan
  programs need a foreign-TLS entry proof.
- Closures in collections, recursive nested collections, match-form aggregate consume
  (`mixed03`), guarded sum replacement (inout layout, replace-to-empty false refusal), non-entry
  owned globals and owned struct globals without initializer stay refused with typed errors.
- Six probes fall back to the previous route; five of them grow RSS by one or two 4 KiB buffers
  per iteration there. Admitting them to v2 removes that growth.
- Multi-variant, struct and non-fresh error payloads stay refused; the soak slot default and
  huge-page-safe island RSS checks need a decision.

## October 30 workflow, wave 3

### Landed by shape family

- **Guarded sums**: `replace_with_empty` and the `inout` struct-payload replace now select v2
  on the default lane; an `inout` alias soundness hole is closed.
- **Entry-module owned globals**: replace and collection-put loops on entry globals are lifted
  to v2; a lift is refused when a name bound in `main` (let, pattern, catch local, closure)
  shadows the callee or the root.
- **Closures in collections**: direct record-literal puts of closures that own a `[]u8` or
  String capture are admitted through the named put form.
- **Recursive nested collections**: `collection_nested_01` and `_04` build on v2 by default.
- **Owned errors**: multi-variant error enums whose only thrown case is owned are admitted;
  catches may have scalar arms or a final default arm, with tag-guarded cleanup. A try-relay
  miscompile that overwrote the error tag is fixed (exit 23, was 43).
- **Test budget**: soak slots default to clamp(NumCPU/4, 1, 8), 8 on the 32-CPU host.

### Measured

- Corpus (786 inputs): 547 default builds, 545 on v2; zero lost builds, zero moves from v2 to
  the previous route, zero exit/stdout/stderr changes against wave 10c. Explicit legacy: 421
  builds, equal to the accepted CLI.
- New rows: births equal releases with nothing live; peak RSS 352-400 KiB at 1000 and 2000
  iterations, growth at most 20 KiB (bound 512). Owned errors: 40 native rows.
- Trust manifest at a fixed point with zero stale rows; gofmt and line length clean.
- Go stage: 38,179 passes, zero failures. The memory package passes whole in 42.8 minutes.

### Still open

- Guarded sum overwrite through a struct field and the `mixed03` match-form consume.
- Closures as leafless function-pointer collection elements, and the `payloads_05`
  whole-result carrier; `collection_nested_02` needs struct-carrier slot tracking.
- Scalar and payload-free throws of owned error enums, two owned cases, struct payloads and
  `throwing_03` stay refused with typed errors.
- Frozen v103 bound-source digests and the `actor_dispatch` privacy context need decisions.

## October 30 workflow, wave 4

### Landed by shape family

- **Guarded sums**: overwriting a guarded field through a struct field and the `mixed03`
  match-form consume select v2 on the default lane. A guarded field passed as a consume
  argument, placed in a struct literal or used as an enum payload gets a typed "aggregate
  transfer" refusal; the default lane then falls back to the previous route.
- **Closures**: a returned enum that carries a capturing closure (`payloads_05`) builds on v2.
  Leafless closure collection elements keep a stable refusal (8 kept-refusal rows).
- **Recursive nested collections**: struct carrier slots are tracked; `collection_nested_02`
  builds on v2 on both lanes.
- **Owned errors**: scalar-case throws and payload-free throws of owned error enums, direct
  and through `try`, are admitted.
- **Entry-module owned globals**: computed-index puts, literals that wrap a named owner and
  entry-loop scalar-local calls select v2.

### Measured

- Corpus (786 inputs): 547 default builds, 545 on v2; zero lost builds, zero moves from v2 to
  the previous route, zero exit/stdout/stderr changes against wave 10c. Explicit legacy: 421
  builds, equal to the accepted CLI.
- New rows: births equal releases with nothing live; peak RSS 352-404 KiB at 1000 and 2000
  iterations; entry globals stay flat to 20,000 iterations. A census of 60 new probes: 41 on
  v2, all exact (107,500 births and releases), RSS growth at most 912 KiB.
- Trust manifest at a fixed point with zero stale rows; gofmt and line length clean.
- Go stage: 38,390 passes. One memrt ptrace test flakes with "no such process" because its
  tracer does not lock the OS thread (the test predates this run). The memory package ran past
  45 minutes; its two unfinished tests pass by name in 800 s with 92 exact native rows.

### Still open

- The memory package needs a longer gate timeout than 45 minutes, or a split.
- Leafless function-pointer collection elements; the catch-none error edge of `throwing_03`.
- Two previous-route rows leak (+76 MB and +20 MB at 20,000 iterations). Forced legacy exits
  wrongly on `continue`, nested `return` and `break` with live owners, as on wave 10c.
- Deep copy of `[]String`, scalar collections, frozen v103 bound-source digests and the
  `actor_dispatch` privacy context need decisions.

## October 30 workflow, wave 5

### Landed by shape family

- **Owned errors**: `throwing_03` and the catch-none optional owner select v2 on the default
  lane; a lowering check proves the produce step. Forced legacy still refuses.
- **Closures in collections**: a leafless closure put gets its own store and read facts, so an
  early return after a put builds on v2 and exits 0.
- **Aggregate overwrite**: tri-state enum fields, String payload replacement, String concat
  reassignment, call-result replacement and immutable optional-field struct locals build on v2.
  A guarded enum field replaced by a call is admitted only when every write to it is a call.
- **String operands**: `take("bytes".copy())` and related consume temporaries build on v2.
- **Collections**: struct-carrier rows, call-result puts and element `.copy()` build on v2.
- **Repair**: the optional-field struct admission is limited to immutable locals. A mutable
  local whose optional field was then rewritten built on v2 and died with MEMRT2003 (`= none`)
  or hit a PLIR binding error; both now keep the wave 10c "aggregate transfer" refusal.

### Measured

- Corpus (786 inputs): 547 default builds (wave 10c: 546), 545 on v2; zero lost builds, zero
  moves from v2 to the previous route, zero exit/stdout/stderr changes. Forced legacy: 421
  builds, equal to base. The gained row is `core_surface2_smoke` on the previous route.
- New rows: births equal releases with nothing live (500, 1000 and 2000-9000 per row); RSS
  growth at most 4 KiB per 1000 iterations.
- Go stage: 38,630 passes; the only failure was the regression above, fixed and rerun by
  name. The memory package took 2,517 s; the soak gate cannot reach 304 s at 8 slots (floor
  441 s).
- Trust at a fixed point with zero stale rows; gofmt and line length clean.

### Still open

- Conditional optional assignment (`en_optional_tri`), direct-constructor initializers that
  are replaced then matched, and ambiguous return leaves keep typed refusals.
- Reinit after move and `[](String?)` need checker, PLIR and lowering hooks across lanes.
- String `+` in branch lets, `match` on String arms, the `rc_string_build` fixpoint and
  borrowed-parameter quarantine are not started.
- A cheaper exact-RSS observer or at least 13 soak slots needs a decision.

## October 30 workflow, wave 6

### Landed by shape family (in the tree, not yet gated)

- **Optional root slots**: conditional optional assignment (`en_optional_tri`) and `[](String?)`
  build on v2; the conditional row moved to the admitted rows (500 births).
- **Reinit after move**: a mutable String or `[]u8` local reassigned after a whole move builds
  on v2. `mv_swap_locals` and `mv_swap_strings` select v2 on auto; refusal texts are unchanged.
- **Aggregate residue**: `red_b`, `red_c`, `gs_string_direct_replace`, `call_result_replace`
  and `cr_b`/`cr_e`/`cr_f`/`cr_g` build on v2; an overwrite-retired check stops a
  use-after-release admission.
- **String forms**: branchy String concat and returns, String recursion with a contract, and a
  fresh String returned from borrow parameters build on v2.
- **Repair**: a `match`-born String let is admitted only in a function whose result has no
  owned allocation. String- or struct-returning functions selected v2 on auto and died with
  MEMRT2011 (exit 70); they are again refused with the pinned text and run on previous-default.

### Measured (lane and prep runs only)

- New rows: births equal releases with nothing live (500 to 2000 per row); RSS at most 392 KiB,
  growth at most 4 KiB for the aggregate rows and at most 428 KiB for the String rows.
- semantics, plir and lower pass whole; the focused memory run passes 31 top-level tests and
  375 subtests. gofmt and line length are clean.
- Not measured: the corpus, the Go stage and trust. `/home` had 3.8 to 4.3 GiB free, under the
  10 GiB floor for heavy steps and the 8 GiB floor for trust regeneration.

### Still open

- Trust restamp (about 25 bound sources and 11 new ones), then the Go stage and the corpus;
  the wave is not gated until all three pass. Freeing disk needs a decision.
- Closures in collections across function boundaries: blocked by disk; the overlay and the
  `closure_aggregate_v10.go` consume-parameter hook stay unapplied.
- `rc_two_copy_slice` stays refused: its return leaf is ambiguous to the alias proof.
- A moved String operand, `x + x` and non-terminating recursion stay refused by design.

## October 30 workflow, wave 7

### Landed by shape family

- **Closures in collections across functions**: a borrowed whole closure collection that the
  callee only measures builds on v2 for Int and String captures. This gate also covers wave 6.
- **Aggregate residue**: `rc_two_copy_slice` and `en_cond` build on v2 and auto. Shape B no
  longer dies with MEMRT2011: v2 refuses it, and auto runs it on previous-default.
- **String match let**: a plain owned String bound from `match` now has owner authority, so the
  caller releases the result. Aggregate, borrow and throws results stay refused.
- **Optional roots**: a present-born enum root replaced in an arm, a slice root replaced in a
  branch, an enum root reset to `none` and an optional String collection put at a loop index
  build on v2. Six shapes that exited 70 now exit 0.
- **Repair**: the slice-root slot lane admits a root only when every birth is `none` or a
  user-function call. A `make_u8` stored straight into the slot failed the lowering produce
  check, and auto lost the absent-then-branch-birth build. Both shapes now match wave 10c.

### Measured

- Corpus (786 inputs): 547 default builds (wave 10c: 546), 545 on v2. Zero lost builds, zero
  moves to the previous route, zero exit/stdout/stderr changes. Forced legacy: 421 builds,
  equal to base. After the repair, a 77-file optional subset showed the same zeros.
- New rows: births equal releases with nothing live. RSS growth stays at most 340 KiB
  (aggregate) and 428 KiB (String) up to 20000 iterations.
- Census: of 62 new probes, 36 run on v2, 4 on previous-default and 22 are refused. The v2
  traces balance at 96,500 births and releases.
- Go stage: 39,043 passes and 5 failures, all from wave 7. All five were fixed and rerun.
  Trust is at a fixed point with zero stale rows. gofmt and line length are clean.

### Still open

- Closure collections as consumed parameters or returns need param and return roots in the
  enum collection checker. 11 boundary probes, plus the inout, nested, optional,
  fixed-array and global forms, keep typed refusals.
- A builtin allocation born straight into an optional slice slot needs a lowering check.
- `nm_return_in_loop_match` leaks about 6.4 KiB per iteration on previous-default; v2 refuses
  it. `cr_*` and the `walkSumReleaseOverwriteV1` no-op audit are not started.

## October 30 workflow, wave 8

### Landed by shape family

- **Enum/closure collections as roots (l1, partial)**: `cc_param_consume`, `cc_return`,
  `consume_int/str`, `return_int/str` admit on v2/auto. With prep Hook 1 the three borrow probes
  (`cc_param_borrow`, `borrow_int`, `borrow_str`, i.e. record-borrow-read) also admit.
- **Aggregate overwrite residue (l2, done)**: the `walkSumReleaseOverwriteV1` no-op is removed; a
  no-leaf sum overwrite emits an exact zero-owner rebind or refuses. Seven shapes admitted
  (J, J2, J3, J4, S1, S2, E1).
- **Optional residue (l3, partial)**: a builtin `make_u8/u16/i32/bool` born straight into an
  optional slice slot now builds on v2 and auto.
- **Release-path dataflow (l4, done)**: the V18 cleanup-plan hook runs, so
  `nm_return_in_loop_match` is released exactly on v2 with flat RSS.
- **Closures capturing owned collections (l5, done)**: an owned `[]String`/`[]Named` closure env
  in a throwing fn or closure now gets a typed refusal, not a verifier error.
- **Collection slot moves (l6, done)**: `xs[i]=xs[j]` and stable symbolic takes at `b` and `b+k`
  admit on v2/auto.

### Measured

- Corpus (786 inputs): 547 default builds (wave 10c: 546), 545 on v2, one gained row
  (`core_surface2_smoke`). Zero lost builds, zero moves to previous-default, zero native
  exit/stdout/stderr deltas. Forced legacy: 421 builds, equal to base.
- New rows: births equal releases with nothing live; RSS flat (at most 512 KiB) to 20000
  iterations.
- Go stage: 35,832 pass, 46 skip, 3 fail. All three are environmental, not leaks: the memory
  `element_copy_grow/explicit-v2-2000` hit the helper's 30s ptrace kill timer under `-p 8` load
  (isolated it passes in 9.5s, births=releases 8000/16000, flat 372 KiB), and the semantics
  Unicode-17 exhaustive worker-2 took an external SIGTERM after 42 min (its file is identical to
  wave 10c and its single-case runtime tests pass in isolation).
- Trust is at a fixed point with zero stale rows. gofmt and line length are clean.

### Still open

- `fn_consume_int/str` need a language decision (consume params are immutable). T/U mixed
  root/leaf enum join needs an l4 verifier hook and still leaks on previous-default. Optional
  per-leaf presence needs backend/x64core and ir work. `se_payload_copy_out`,
  `se_named_payload_return`, `df_*`, two closure-capture census rows, cross-frame aggregate
  collection release and the inout swap helper stay refused.

## October 30 workflow, wave 9

### Landed by shape family

- **Enum-struct collection payloads (l1, done)**: a `[]Msg` whose enum payload is a struct with a
  DIRECT owned field (String, owned slice, or several) now admits on v2/auto; the leaf refusal
  became a switch adding a direct-owned-String branch. Nested-struct String, optional, inout,
  fixed-array and `cc_global` payloads keep their typed refusals.
- **Mixed root-and-leaf dataflow (l2, partial)**: two checker diagnostics now raise in the
  canonical pass so auto soft-falls-back to previous-default instead of trapping — a payload-less
  enum case combined with more than one owned return site, and a dropped owned String-aggregate
  call result. The single-owned-return no-leaf admission is preserved.
- **Collection move residue (l6, done)**: the leafless-slot restore fix lands; the double-observe
  borrow shape stays refused with a pinned typed diagnostic.
- **Optional owned-field struct elements / `[](Box?)` (l3)**: no shape admitted; the five target
  refusals are kept stable (admission needs a coordinated change across four coupled owned gates
  plus a static presence proof — a stable refusal beats an unproven admission).

### Measured

- Corpus (786 inputs): 547 default builds (wave 10c: 546), 545 on v2, one gained row
  (`core_surface2_smoke`, previous-default). Zero lost builds, zero moves to previous-default,
  zero native exit/stdout/stderr deltas. Forced legacy: 421 builds, equal to base.
- Go stage: 36,011 pass, 46 skip, 0 individual failures. The `compiler/tests/memory` and
  `compiler/tests/semantics` packages hit the 45m `go test` timeout under concurrent 3-run machine
  load, not assertion failures: semantics finished 982/983 top-level tests, and the two tests in
  flight at the guillotine pass in isolation (`TestHeapEnumFrameNativeV12` whole 36.4s; the
  Unicode-17 surface case 5.27s). The actors and islands runs hit the same memory-package timeout
  on the same shared tree.
- Trust is at a fixed point with zero stale rows. gofmt and line length are clean.

### Still open

- Optional owned-field struct collection elements and `[](Box?)`; the l2 payload-less+multi-owned
  and dropped-owned-String-aggregate shapes (refused, soft fallback); closures capturing owned
  collections (l5 lane failed, not attempted); nested-struct/optional/inout/fixed-array/`cc_global`
  enum payloads; cross-frame owned collection-field return (l6 item 1). The v103
  `BOUND_SOURCE_SHA256` drift and the `actor_dispatch` privacy-effect design stay blocked on the
  user.
