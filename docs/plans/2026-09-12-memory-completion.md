# Memory completion, 2026-09-12

Status: implementation in progress. Full memory readiness is not established.

## Scope and authority

The user requested completion of the compiler/runtime memory subsystem and
approved extending the existing memory changes while preserving unrelated work.
The initial checkout contains 602 changed paths. This task does not authorize
commits, release seals, publication, deployment or human release approval.

Todium task: `memory-subsystem-completion-12783c803c2a`.
Initial checkout receipt:
`5141b18d5e80ab7b4e4684a73b890652ab2900462fbe479594027e96f720f73e`.
Task-local validation data is under `.cache/memory-completion-01a09457/`.

## Current acceptance set

The v27 task graph defines the memory dependency chain:

- V1-021 and V1-022: object and language prerequisites.
- V1-023A: independently generated and validated memory contracts.
- V1-023B: allocator, authority, typed owners and domain runtime.
- V1-023I: source memory API, hidden call ABI and runtime integration.
- V1-024: regions, islands and typed ownership transfer.
- V1-025: functional memory closure.
- V1-026 and V1-045: calibrated numerical harness and performance acceptance.

Source requirements come from `docs/architecture/memory_language_api_v1.md`,
`docs/architecture/execution_kernel_memrt_binding_v1.md`,
`docs/spec/memory/memory_core_v2.md`, and
`docs/plans/2026-07-09-memory-closure-v2-implementation-plan.md`.

The Memory Core v2 gate proves its bounded implementation checks. It does not
replace the complete numerical campaign, clean same-commit predecessor evidence
or final human release review. Linux x64 is the current native target; no
all-target or universal memory-safety claim is made.

## Verified starting state

The focused baseline passed 2,419 test results across 16 packages: buildruntime,
runtimeabi, callabi, physicalabi, semantics, semantics/model, lower, memory
contract projections and memory contract preimages. This count includes
subtests. It is not a count of independent experiments.

Current source still has these implementation gaps:

- Raw Memory v1 intrinsics and raw-valued functions stop at an explicit lowering
  guard. They are not executable source features.
- The default lowering/link path still uses CallABI v2. Internal opt-in V3
  transports scalars and plain inline records, including canonical SRet.
  Composite ownership and raw packing are not integrated.
- Memory v2 builds reject actor/task runtime integration. Native child-domain
  allocation is now implemented, but source context integration is incomplete.
- General owned allocation in loops remains quarantined. The current change
  admits one straight-line while body with explicit allocation/drop pairs.
  Its PLIR proof requires a unique entry, reciprocal edges, one header guard,
  no early body return, one operation membership, and no owner alias or escape.
- The calibrated numerical campaign tools and required memory evidence reports
  are absent. Historical reports do not establish current acceptance.
- Region-backed aggregate views cannot satisfy an owned-allocation `consume`
  contract. View copies use `inout`; their native sibling-lifetime test now
  passes. Owned aggregate consume-to-inout writeback now executes with the
  MemoryRuntimeV2 register-return and canonical SRet ABIs. The legacy/default
  path remains open. Destinations with borrowed-parameter view fields and their
  immutable aliases, or direct local island-backed slice fields, now execute
  through source lowering and native calls. Both can contain owned scalar
  allocation leaves. General region-alias and nested view paths remain open.

## Active implementation slices

Each editor owns a disjoint file set. Required checks include a failing
regression before a fix, focused checks after it, independent integration
review, the Memory Core v2 gate and the canonical full repository gate.

1. Reject opaque raw owners at both physical FFI linkage boundaries.
2. Validate teardown extent arithmetic and disjointness inside the native
   freeze transaction, before it publishes a usable teardown plan.
3. Authenticate all allocator-authority record fields before allocation
   metadata access.
4. Admit a narrowly proved loop-local allocation/drop lifecycle while retaining
   fail-closed behavior for unsupported control flow.
5. Permit cleanup while a child domain is CLOSING and authenticate explicit
   child allocation pairs on process-attached workers.
6. Develop an internal scalar inherited V3 binding slice without changing the
   default ABI or admitting unsupported raw/owner transport.

## Current implementation receipt

The following changes extend the pre-existing memory implementation:

- Physical CallABI v3 derivation rejects opaque raw owners at FFI import and
  export boundaries. Ordinary raw layouts and error enums remain permitted.
  Its cycle-safe traversal covers callable contracts, captures, nested callback
  effects and nested function type references. The full package passed 107
  test results after the callback fixes.
- Freeze rejects wrapped or overlapping teardown extents, including overlaps
  with the control, evidence and plan mappings. Half-open adjacency is valid.
  Its SHA-256 calls now use a correctly aligned native stack frame.
- Allocate and both drop stages validate authority generation, reserved bits,
  provider, ABI, issuer epoch and every provider digest word before metadata
  access. Native tests poison metadata pointers to check the access order.
- Domain and worker paths use the same identity checks. Worker attach repeats
  authentication under the registry lock in all three attach modes.
- Existing child allocations can complete local and remote cleanup after
  `domain_close` publishes CLOSING. Close can then be retried successfully.
- Native allocation accepts an exact OPEN child pair without changing worker
  attachment. Direct and span allocation/reuse check budget and accounting
  overflow before metadata access, then credit the child under the same lock.
  Span reuse requires the same domain. Closed-child cache entries are retained
  until normal trim; this change does not rebind them to another domain.
- The loop-local proof rejects missing or duplicate edges, entries, operation
  membership, guards and drops. It also rejects aliases, borrows, escapes and
  a body return that could bypass a drop.
- Internal `InheritedMemoryCallABIV3` builds forward the domain and authority
  as two hidden leading arguments. Source parameters and locals shift by two.
  Entry obtains one pair for worker attach and the memory-effect main function.
  A shared signature guard keeps imported and local functions within the same
  plain-value boundary. Inline records can use registers or canonical SRet;
  raw values and owner transport remain excluded. Cache identities separate
  this mode from V2. No public CLI switch enables it.
- V3 lowering now forwards its inherited pair into local worker-span allocation
  and cleanup. It rejects process-bound fallback operations, raw and owner
  transport, throwing functions and effects other than mem or alloc+mem.
  These are explicit implementation limits, not claims of full V3 support.
- Aggregate consume checks each release-descriptor leaf for a consumed prior
  generation before it accepts the allocation authority. Tests cover partial
  old generations, partial new generations and duplicate new generations.

Focused native regressions have confirmed the defects before the corresponding
fixes. The broad focused selection passed 2,870 test results in 25 packages.
The native loop probe observes 128 allocation calls, 128 drop-begin calls,
128 drop-finish calls and 127 consecutive pointer reuses. It also checks zero
iterations and rejects incorrect count/reuse expectations. Its four cases
passed. Test-only IR wrappers call the unchanged native provider.
Test-result counts include subtests.

The complete native memory runtime package subsequently passed 573 test results.
The child probes cover fresh and reused small, medium and direct allocations,
the exact returned pair, every usable byte after reuse, child counters, cleanup
while CLOSING, all ten authority mutations, and five budget/overflow failures.
The first three positive child cases failed at allocation before implementation.
Metadata-pointer poisoning checks that authority and budget failures precede
allocation metadata access.

The canonical `bash scripts/ci/test.sh` run passed formatting and stopped at
line-length validation. Existing violations include release manifests and
roadmap tooling. The user explicitly requested that those unrelated files stay
unchanged. New loop-verifier violations have been corrected in this task.

The Memory Core v2 gate passed its six test/scanner stages. Its seventh stage
rejected the report with `dirty_worktree must be false`. The gate was run with
the current dirty checkout accurately recorded; no report flag was changed to
hide that state. Artifacts are under
`.cache/memory-completion-01a09457/evidence/core-v2/`, and the log is
`.cache/memory-completion-01a09457/evidence/core-v2.log`.

The full repository gate completed with `--full --keep-going`: 30 of 34 stages
passed. Four failed: Go admission on line lengths, unrelated Tetra formatting,
the generated documentation manifest, and the region aggregate consume native
case described above. The four raw-memory prelude entries have since been added
to the generated manifest, and its validator now passes. No unrelated formatting
was changed. The raw Go suite is also being run separately because the canonical
Go gate stopped before executing Go tests. These results do not establish a
passing full gate for the final source state.

After the scalar V3 slice and generation checks, focused validation passed 3,050
test results in 28 packages. The native V3 probe forwards two distinct 64-bit
sentinels and a source argument through an unchanged lowered caller. Separate
negative controls change each value and must fail. Actual source-to-executable
V3 builds and separate cache identity tests also passed. Bootstrap succeeded.

The subsequent full gate at `evidence/full-final/` completed 30 of 34 stages.
Go admission still failed on unrelated line lengths; Tetra formatting still
failed on unrelated files. Safety readiness failed on the unsupported region
aggregate consume case. Documentation verification found four missing raw
intrinsic registry entries. Those entries are now documented with their current
lowering restriction, and the exact documentation verifier passes.

The subsequent Memory Core v2 run at `evidence/core-v2-final/` again passed all
six implementation stages and rejected its seventh report stage because
`dirty_worktree must be false`. The final focused log is
`evidence/focused-final.log`; these evidence paths are relative to the task-local
validation directory. The separate unfiltered Go run was interrupted, so its
completion is unknown and is not claimed as passing.

## Integration handoff receipt

Native authority, freeze, child allocation, CLOSING cleanup and the internal
scalar V3 binding slice are integrated and have focused evidence. The default
source ABI remains V2. Region aggregate consume stays rejected because its
release descriptor describes allocation cleanup. Inherited bindings now reach
local allocation and cleanup through the bounded V3 implementation below.
Raw owner packing, additional effects and
actor/task domain integration remain separate proof boundaries. No full memory
or release readiness claim is established.

## Evidence limitations

### 2026-09-13 continuation receipt

The inherited binding now reaches local worker-span allocation and both cleanup
stages. Source make-slice intrinsics are lowered within the caller frame rather
than classified as owner-returning V3 calls. Hidden domain and authority locals
are immutable to IR writes. The six focused implementation packages passed
1,797 test results. Seven native provider-transport cases passed (eight results
including the parent): exact independent 64-bit sentinels and one high-bit
mutation for each field at allocate, drop-begin and drop-finish. Test wrappers
then substitute the process pair and call the unchanged provider; this is not
source-level child-domain creation evidence.

The new positive branch-return test first exposed an independent CFG
release-proof gap. The bounded proof is now implemented and checked as described
in the following receipt. Passing straight-line tests alone did not close it.

The canonical Go gate first stopped on formatting in four changed files.
Direct `gofmt -w` was blocked by execution policy, including after user approval.
The approved formatting was applied through patches from read-only `gofmt -d`.
The subsequent canonical gate passed Go formatting and stopped on unrelated
line-length violations. New memory-scope line-length violations were corrected.

### 2026-09-13 early-return integration receipt

One local make-slice allocation can now precede a Boolean-parameter conditional
return and a final return. Results are restricted to constants and arithmetic
on that allocation's length. Aliases, indexed reads, added statements, explicit
branch drops and other control-flow shapes retain their previous quarantine.
All four owned slice element types are admitted within this exact shape.

The independent PLIR proof requires one allocation before the branch, exact
reciprocal edges, two terminal blocks without successors, unique operation
membership, a non-escaping owner and one authenticated cleanup per return.
Lowering requires both cleanup identities and emits one drop-begin/drop-finish
pair for each terminal. No general CFG lifetime support is claimed.

Evidence from this continuation:

- Ten affected implementation packages passed 2,616 test results, including
  semantics, PLIR, allocation planning, memory pipeline, lowering, physical ABI,
  build linking, both x64 backend packages and optimization.
- The compiler's inherited-memory selection passed 21 test results. The native
  observers check exact binding transport and exactly one allocation and both
  drop stages for each return path. Wrong zero/double-count expectations fail.
- Eight additional native cases passed (nine results with the parent): u8,
  u16, i32 and bool slices under default V2 and internal inherited V3, with both
  branch outcomes, nested length arithmetic and small/medium/direct sizes.
- After the line-length-only edits, the affected signature/source-boundary
  selection passed 20 test results. Counts include subtests and overlap; they
  must not be added as independent experiments.
- Bootstrap passed. The canonical Go gate passed formatting but stopped before
  Go execution on unrelated line lengths in the ELF test, release documents and
  roadmap tooling. These files remain unchanged by this continuation.
- The canonical cross-cutting quick gate passed 17 of 18 stages. Its only
  failure was existing Tetra formatting in seven unrelated example/library
  files. Go package compilation, memory/RAM oracles, host leak checks and native
  smoke passed. The script's report directory is
  `.cache/memory-completion-20260913-01a09457/quick-early-return/`.

This phase completes bounded local allocation/cleanup binding and early-return
integration. The next memory phase must resolve owned aggregate consume-to-inout
authority transport without treating region pointers as owned allocation
pointers. Full raw source lowering, composite V3 calls, actor/task
domain integration, general lifetimes and numerical/release acceptance remain
open. No full readiness or clean-checkout claim is made.

### 2026-09-13 owned inout investigation receipt

The user explicitly requested continued work until full completion. The active
goal retains the original authority boundary: no commit, deployment, external
data transfer, unrelated edits or fabricated acceptance evidence.

Current source corrects one earlier diagnosis. The historical native sibling
test passed region views into `consume Pair`. That conflicts with the current
owned-allocation consume contract and its explicit negative semantic test
`TestInoutCallRejectsBorrowedAggregateForOwnedConsume`. Region storage remains
owned by the caller's islands, so moving allocation cleanup authority is invalid.
The existing semantic positive uses `copy_views(src: inout Pair, out: inout Pair)`.
The native fixture now uses that same contract and retains its lifetime and
exactly-once finalization assertions. No consume-authority guard was relaxed.

A new native regression separates these two behaviors:
`TestLinuxX64AggregateInoutPreservesStorageAuthority`. The region-view case
checks nonzero bytes and length in the surviving sibling after the other island
is destroyed, and rejects access to the destroyed sibling. The owned-allocation
case remains a positive, failing regression for real consume-to-inout transfer.
It currently stops in PLIR with a missing `local:out` release binding. It is not
converted into an expected rejection or skipped.

The next implementation must preserve these boundaries:

1. Region views use their existing non-owning inout provenance path.
2. Owned inout parameters need authenticated entry and writeback release lanes,
   including each allocation token and aggregate live-state word.
3. Assignment must release the previous destination exactly once, move the
   source authority, and return the destination authority to its caller.
4. PLIR, allocation plans, physical ABI and final IR must agree on both incoming
   and outgoing generations. Existing one-consume-call and param-only entry
   metadata guards must stay closed until those proofs are implemented.

Relevant source boundaries are `semantics/actor_consume_release_v1.go`,
`semantics/canonical_aggregate_admission_v1.go`,
`plir/plir_release_materialize.go`, `lower/lower_owner_token_abi.go`,
`lower/aggregate_call_metadata_v1.go` and `lower/release_planned.go`, all under
`compiler/internal/`. The physical ABI already defines inout token lanes and
return slots; lowering currently rejects their transport.

Todium started through its installed compact MCP runtime. Its broad context
expansion failed with `INSPECT_INTERNAL_FAILURE`; the prescribed inspection
found no completion attempt. A later narrow expansion for this plan succeeded
at revision 5, receipt
`c76f4acdf2254c63a47b415f3017e48ee7e05dbb45e37841d9f82865d0ad0a3f`.
Direct current-source inspection supplies the remaining navigation. This does
not establish complete index coverage or a successful workflow verdict.

A later four-path test-coverage expansion succeeded at revision 7. The native
integration checkpoint is revision 8, receipt
`28a5ca4592fe31d31028e459f8da948aa2c7dfb067a658fded5b1b9a54c0f6b2`.
A further four-path scope expansion succeeded at revision 9, receipt
`a4e9795414a3a07ab4501996e4d5912550920918f37cc1ec60309190630008f1`.

Missing clean predecessor evidence and unrelated working-tree changes remain
separate acceptance gaps. No required result, authority digest or release
envelope will be fabricated to make those gaps appear closed.

### 2026-09-13 inline allocation and inout identity receipt

The consume-to-inout assignment now resolves the existing `param:out` value.
It no longer fabricates `local:out`. The focused PLIR regression preserves the
parameter identity while native inout transport remains quarantined.

The next failing owned fixture exposed an independent prerequisite: allocation
calls inside struct constructors lacked exact leaf producer bindings. That
source path is now implemented across semantics, PLIR, lowering and optimization:

- Referenced struct leaf types supply the allocation producer descriptors even
  when the source declares no separate slice local.
- Inline allocation bindings include their source position. Repeated overwrites
  keep separate generations instead of reusing a field's previous value ID.
- Construction retains each exact producer token through nested constructors,
  aggregate claims, local cleanup, consuming calls and repeated overwrites.
- Native lowering stages each inline header in distinct scratch storage. Copy
  builtins use that same exact destination storage during their generated loop.
- Mutable view-provenance bookkeeping uses separate token locals. It cannot
  zero an inline allocation's immutable producer token when binding a struct.
- The final verifier rejects explicit writes to those immutable token locals.
  The adversarial test failed before this guard and passes with it.
- Scalar optimization preserves the header stores required by the allocation
  birth proof. It does not remove the temporary merely because it is reloaded.

Evidence for this receipt:

- Seven affected packages passed 2,388 test results: semantics, PLIR, lowering,
  optimization, allocation planning, memory pipeline and physical ABI.
- The inline source/native, optimizer/cache and mutation selections passed 28
  results across lowering and optimization. The cases cover u8, u16, i32, bool,
  empty allocation, copy, nested constructor, local cleanup and repeated
  overwrite. The native harness retains the runtime freeze/leak checks.
- The compiler selection passed 167 results. Both owned consume-to-inout
  positives still fail with ACTV1098; together with their parent they account
  for its three failing results. Region-view sibling lifetime and exactly-once
  island finalization remain passing. Neither owned positive was skipped or
  converted into an expected rejection.
- Bootstrap passed. The canonical Go gate passes formatting and now reports
  only the existing unrelated line-length violations. It stops before Go test
  execution. No baseline or ignore rule was changed.
- The quick gate passed 17 of 18 stages. The remaining failure is formatting in
  the same seven unrelated example/library files. Its report directory is
  `.cache/memory-region-20260913-01a09457/quick-inline/`.

Counts include parent tests and overlapping selections; they are not additive.
The broad package run preceded only line-length refactoring in three files.
Focused PLIR/lowering checks were repeated after those edits.

Todium context calls using the opaque returned `checkout:` root failed
internally. Omitting the optional root lets the installed MCP runtime bind its
current checkout. Three narrow expansions then returned FRESH, ending at
revision 21, receipt
`d7b8e61157080840cc26ec2413178f6dc1eb4bea5c9c100e4793df375373939b`.
This workaround changes no runtime configuration or generated index by hand.

The next proof boundary is still owned inout transport: incoming destination
cleanup, consume-to-destination token transfer, outgoing token/state slots and
caller writeback must agree without giving region views allocation authority.
The current positive inout regressions use the default build options; add an
explicit MemoryRuntimeV2 variant when implementing that transport. Inline
constructor support does not establish full subsystem readiness. The original
raw source, composite V3, actor/task, general lifetime and acceptance gaps remain
open, and the user's completion goal remains active.

### 2026-09-13 owned inout contract and return-generation receipt

The previous goal turn made implementation progress. This continuation adds the
owned inout contract and PLIR return-generation proof without opening the native
aggregate quarantine prematurely.

- The authenticated inout provenance summary already identifies the exact
  source parameter and leaf for `out = src`. Semantics now supplies an inout
  aggregate release descriptor only when every outgoing allocation leaf has
  a unique consume-parameter source with the same leaf type.
- Missing, unknown, borrowed, duplicated or type-mismatched source authority
  cannot establish that descriptor. Two inout destinations cannot export the
  same source allocation. Imported signatures must already carry the canonical
  descriptor; the checker does not silently derive missing interface authority.
- This descriptor describes conditional incoming cleanup and outgoing
  replacement state. It does not turn incoming region views into allocations
  and does not add normal consume-parameter cleanup at function exit.
- The PLIR assignment retires the previous destination generation, transfers
  source tokens, and creates fresh destination drop-state values. Its return
  transfers the replacement through the inout parameter instead of cleaning it
  up before writeback. The raw PLIR test checks each transition and the absence
  of an erroneous exit cleanup.
- Assignment verification now checks drop-state continuity as well as token
  continuity: mode, leaf, bit and word mapping must agree, and the destination
  cannot reuse the source generation's state value or split a shared word.
- Physical entry metadata binding accepts a genuine inout ABI lane only for a
  declared inout parameter. The matrix test derives valid call ABIs and rejects
  both mismatched declaration/site combinations while retaining every leaf
  token and live-state word.

Validation: five affected packages passed 2,000 results before the entry-site
extension. The final focused selection passed 42 results across four packages,
including the entry-site matrix, semantic rejection cases, PLIR state mutations
and inline-constructor regressions. The canonical Go gate again stops before
Go test execution on existing unrelated line lengths. The quick gate passed
17 of 18 stages, including bootstrap, package compilation, memory/RAM oracles
and native smoke. Its only failure remains the same seven unrelated Tetra
formatting files. The report directory is
`.cache/memory-region-20260913-01a09457/quick-inout-contract/`.

The native inout regression now explicitly includes MemoryRuntimeV2 for both
inline and named allocation leaves. All four owned cases remain positive and
failing: default builds stop at ACTV1098; MemoryRuntimeV2 builds stop at the
canonical aggregate lifecycle quarantine. The region-view case still passes.
This is not native inout completion evidence.

Next implement the caller's incoming/outgoing generation plans, native copies
of token and drop-state words, outgoing ABI slots, and caller writeback. In
particular, assignment-born state must copy incoming live bits; the existing
aggregate-constructor state initializer must not set all bits for this path.
Generalized multi-binding call/return plans must be represented and verified
before admitting the source function. Keep the positive native tests and all
authority guards. The larger subsystem and acceptance gaps remain open.

Todium narrow scope expansions returned FRESH through revision 25, receipt
`89f3dce848474bd7f1cdc7e10d679d1f4aeaafa1ed0f2b5b6eee659e0795ceb6`.
No commit, publication, configuration change or unrelated source edit occurred.

### 2026-09-13 caller generations and multiple consuming arguments receipt

Caller PLIR now consumes the incoming owned inout destination and produces a
distinct returned generation. Its output ordinal follows any scalar result.
Cleanup retains only the final returned generation after repeated calls, and
handles two independent inout destinations. Mutation tests reject cleanup of
superseded generations. Cleanup call matching includes both source position
and resolved target. Adjacent aggregate claims retire their original leaf
cleanup only when the consuming call names the exact produced binding.

The next native prerequisite is implemented: a call can consume multiple owned
aggregates. Each argument has a separate release plan in `ReleaseConsumePlans`.
Single-argument calls retain their existing scalar plan field. Verification
rejects ambiguous representations, missing, duplicated or reordered plans,
forged digests, changed callees, changed result widths and non-call opcodes.

Physical call metadata now covers every argument's leaf tokens and live-state
words in ABI order. Constructor claims form an exact adjacent group before
those loads. Parameter and inout lane sites are checked against the callee
signature. Wrong sites fail before metadata emission. The source quarantine
still excludes native inout functions because outgoing metadata is unfinished.

Source admission now allows multiple consuming aggregate arguments. Native
execution passes for direct calls, forwarding through another function, empty
allocation leaves, scalar arguments between aggregates, and partial cleanup
inside the final callee. Forwarding a partly consumed whole source aggregate
remains prohibited by semantics. It was not used as a positive fixture.
The native harness retains freeze/leak checks. Compiler-level builds also pass
with optimization both disabled and enabled.

Optimizer authority detection includes the plan list. Optimizer snapshots and
source-bound final-IR snapshots own separate copies of that list. Tests check
alias isolation, every plan field's translation/hash binding, the registered
optimizer pipeline, and reuse of optimized source-bound IR.

Validation:

- Six affected packages passed 2,368 results before the final narrow test and
  copy-loop changes. The final focused selection passed 131 results across five
  packages. Counts include parent tests and overlap; they are not additive.
- The canonical Go gate passes gofmt and stops on the existing unrelated
  line-length violations before running Go tests. No baseline was weakened.
- The quick gate passed 17 of 18 stages, including bootstrap and native smoke.
  The remaining failure is formatting in the same seven unrelated Tetra files.
  The report directory is
  `.cache/memory-region-20260913-01a09457/quick-multiple-consume/`.

Next proof boundary: native aggregate assignment and outgoing inout metadata.
The lowerer still rejects assignment/call-born composite produce plans and
non-entry parameter generations. It must clean the old destination, copy the
source's actual live-state words into fresh destination state, emit outgoing
token/state lanes, and bind caller writeback to the returned generation.
Multiple produce/return-transfer plans still need an explicit verified native
representation. Incoming region views also need a proven inactive cleanup
state; the caller PLIR currently requires incoming allocation authority.
Do not open native inout admission until the four positive owned inout tests
execute successfully. Full raw source, composite V3, actor/task, general CFG
lifetime and acceptance work remain open. The completion goal remains active.

Todium scope expansion returned FRESH through revision 30, receipt
`4f3903c90ed398a7f86650b33d8f6b8280edb147a75a08bef205bd1e3c4b8e84`.
No commit, publication, configuration change or unrelated source edit occurred.

### 2026-09-13 native inout assignment and writeback receipt

The previous goal turn made implementation progress. Owned aggregate inout
transport now executes on the MemoryRuntimeV2 register-return path. Both
previously failing MemoryRuntimeV2 compiler positives pass, with inline
allocation constructors and with separately named allocation leaves.

- Semantic admission accepts an authenticated owned inout aggregate descriptor
  and a same-descriptor consume-parameter assignment. Incoming region views
  still cannot supply allocation authority.
- Native admission rechecks exact PLIR assignment birth, allocation authority
  and drop-state continuity. An inout parameter can have a new assignment-born
  or call-born generation without losing its parameter identity.
- Assignment stages source headers, destroys the previous destination, copies
  tokens into distinct destination locals, copies the actual incoming live
  words into fresh state locals, and installs the staged headers. It does not
  initialize replacement flags to an all-live constant.
- Return emits the destination headers and authenticated token/live-state
  lanes in physical ABI order. Caller capture stores those lanes and headers
  into the produced generation. Produce and transfer references stay attached
  to individual stores and loads inside an exact source-bound group.
- The final verifier checks the entire assignment, return and writeback groups,
  including header storage and drop guards. Mutation tests reject changed
  token, header and state locals and replacement of a copied live word by an
  all-live constant. Optimizer and cache verification retain the same groups.
- A returned generation can be passed through another call, overwritten by a
  second inout call, explicitly dropped or partially dropped before remaining
  cleanup. Its already executed birth replaces the constructor-claim path.
  A later partial drop does not turn a valid earlier birth into an escape;
  actual escape of a partially consumed aggregate remains rejected.

Twelve source variants execute through the native harness and the registered
optimizer/cache pipeline: ordinary and scalar-result calls, repeated calls,
whole and partial caller drops, empty source/destination allocations, indexed
reads, nested inout forwarding, and u8/u16/i32/bool allocation leaves. Native
freeze/leak checks remain enabled. A positive two-destination case was added;
it fails at the existing SRet transport guard instead of being skipped or
converted into an expected rejection.

The four-package run passed 2,025 results and failed four results, all from
the two-destination test and its two parent families. That run preceded the
partial-caller-drop fix. The final focused PLIR/lowering/compiler selection
passed 47 results and failed seven: four SRet results, plus the two unchanged
legacy/default compiler cases and their parent. These overlapping counts
include parent tests and are not additive. MemoryRuntimeV2 inline and named
compiler cases and the region-view fixture pass.

The canonical Go gate passes formatting and stops before Go tests on the
existing unrelated line-length violations. A new 101-character constructor
line was corrected; no baseline or unrelated file was changed.
The quick gate passed 17 of 18 stages, including bootstrap, compilation, memory
and RAM oracles, and native smoke. Its only failure remains formatting in the
same seven unrelated Tetra files. The report directory is
`.cache/memory-region-20260913-01a09457/quick-inout-native/`.

Next proof boundary: native SRet transport for large physical results. The
positive `two-destinations` fixture requires 15 result slots and currently
stops in `deriveLinuxX64OwnerTokenLoweringABI`. CallABI already derives a
16-byte-aligned frame and hidden parameter slot zero; lowering must implement
that contract, including shifted entry slots, caller frame lifetime, result
stores/loads and final source-bound verification. Do not raise the register
limit or remove the guard without transport. The default legacy path and
incoming view destination remain separate unfinished ownership cases.
Full raw source, composite V3, actor/task, general CFG lifetime and complete
acceptance work remain open. The completion goal stays active.

Todium scope expansion returned FRESH through revision 33, receipt
`a1b0360af947993e2fb0140c12d5fe272814aef777b71a8e94a03b36e37b3d1f`.
No commit, publication, configuration change or unrelated source edit occurred.

### 2026-09-13 canonical SRet transport receipt

The previous goal turn made implementation progress. Native canonical SRet
now carries large owned inout results, including headers, allocation tokens
and multiple live-state words. The positive two-destination fixture that
previously failed at the lowering guard now executes successfully.

The backend already had a legacy return buffer for more than ten slots. Its
reversed frame order and legacy alignment policy did not implement CallABI V2.
An explicit `UsesCanonicalSRetV2` flag now selects the canonical transport on
both the function and call. Legacy buffer behavior remains unchanged.

- The caller allocates the complete 16-byte-aligned return frame after outgoing
  stack arguments. Hidden physical slot zero carries its address. The callee
  writes logical result slot i at byte offset i*8.
- IR argument and parameter counts exclude the backend-owned pointer. Entry
  spill retains that pointer in a private local and shifts physical argument
  registers. Token/live-state IR locals subtract the implicit pointer slot.
- Caller capture first reads results below the frame, then performs an
  overlap-safe move into the ordinary evaluation stack. This preserves parent
  values and unread frame slots for both narrow and wide argument lists.
- Object symbols include the implicit pointer in their physical parameter
  counts. Internal names and exported aliases use the same rule. Local calls
  reject disagreement between canonical and legacy return transport.
- The source-bound final verifier, physical call metadata, optimizer authority
  events and translation evidence hashes bind the transport flag. Mutation
  tests reject removing it at either end of a source call.
- Non-Linux platforms, x32, narrow pointer/register options and out-of-contract
  slot counts fail closed. Invalid direct ABI calls leave the emitter, patches
  and tracked evaluation depth unchanged.

Independent native assembly writes ascending 64-bit sentinels and checks frame
alignment. Ninety combinations cover 0/1/5/6/12/28 arguments, 11/12/15/16/65
results and 0/1/3 parent values. Each runs with the independent assembly
producer and with a compiler-emitted callee. Caller/callee bugs cannot hide
behind a shared reversed frame convention in the assembly path.

Seventeen owned inout source variants now pass native execution and registered
optimizer/cache verification. The new variants include the eleven-slot
threshold, two inout destinations, repeated and forwarded SRet calls, and a
65-leaf aggregate with two live-state words. Freeze/leak checks remain enabled.
Compiler-level SRet builds also pass with optimization disabled and enabled.

Review found two additional object-boundary defects: symbols omitted the
implicit pointer, and local call checks ignored the transport flag. Both
regressions failed before their fixes. The object package then passed all 27
results. A source-lowered object now passes the existing interface signature
and digest validator; removing its implicit pointer count is rejected.

An eight-package run passed 2,941 results before the object-boundary fixes.
The final compiler inout selection passed six results and failed three: the
two unchanged default/legacy cases plus their parent. Both MemoryRuntimeV2
owned cases, the region-view case and optimized/unoptimized SRet builds pass.
Counts include parent tests and overlap; they are not additive.

The canonical Go gate passes formatting and still stops before Go tests on
the same fourteen unrelated paths with line-length violations. The first
quick run passed 17 of 18 stages; only unrelated Tetra formatting failed.
Its report is `.cache/memory-region-20260913-01a09457/quick-canonical-sret/`.
After the object fixes, all 1,396 results in the lowering, x64 object builder,
Linux x64 codegen and interface-link packages passed. The final quick run again
passed 17 of 18 stages, including bootstrap and native smoke. Its only failure
is the Tetra formatting stage. The report is
`.cache/memory-region-20260913-01a09457/quick-canonical-sret-final/`.

Next proof boundary: incoming view destinations need an authenticated inactive
allocation cleanup state before owned replacement. The legacy/default path
still deliberately quarantines aggregate allocation cleanup and must not be
opened by bypassing ACTV1098 or silently selecting a different runtime.
Mixed owned-result/error metadata, full raw source, composite V3, actor/task
integration, general CFG lifetime and complete acceptance remain unfinished.
The completion goal remains active; no full readiness claim is made.

Todium scope expansion returned FRESH through revision 39, receipt
`be25df19c1c72b6f3ea7ad0e591b344558c7a623e9c77d45f6d4cb86a95847b2`.
An earlier context request with a not-yet-created test path returned an internal
failure; it succeeded after that file existed. No commit, publication,
configuration change or unrelated source edit occurred.

### 2026-09-13 borrowed destination writeback receipt

This goal turn made implementation progress after the canonical SRet receipt.
An owned aggregate can now replace an inout destination whose fields are
direct immutable borrowed slice parameters. The caller does not invent an
incoming allocation binding for those views. It passes inert zero token lanes
and all-clear live-state words, then acquires the callee's returned generation.

PLIR records each view field's exact constructor input and an inactive inout
argument proof. The verifier requires complete allocation-leaf coverage,
immutable borrowed parameter provenance, no source allocation binding, the
exact earlier constructor in the same block, no intervening root/field write
or call use, and one exact call-born output. Duplicate operation identities,
field paths, input indices and mismatched births are rejected. Unsupported
nonlinear lowering clears these proofs with its other lifecycle metadata.

Native preparation rechecks the proof and the checked callee's inout release
descriptor. An ordinary consume parameter cannot accept inactive view metadata.
The native call verifier binds all zero metadata slots. Mutating either token
or the live-state word fails source-bound final verification. Caller capture
uses the existing owned writeback path, so later cleanup owns only the fresh
returned generation. The borrowed input retains no fabricated cleanup binding.

The initial positive PLIR regression failed because its destination lacked
allocation leaf bindings. After the PLIR change, the native regression exposed
missing physical metadata lanes. A partial-drop variant then found a separate
semantic defect: inout writeback retained the old destination's allocation
authority state and borrowed aliases. Exact consume-to-inout summaries now
publish fresh destination authority and detach old borrowed aliases/regions.
They preserve newly applied owner-summary provenance for further forwarding.
An initial attempt to clear the entire region tree broke forwarding; the
existing register-return and SRet forwarding tests detected it, and the
correction preserves those summaries.

Ten source variants execute with native freeze/leak checks and through the
registered optimizer plus optimized-cache reuse: ordinary and empty views,
partial and whole drops, consuming the returned aggregate, repeated calls,
the SRet threshold, and u8/u16/i32/bool leaves. The original borrowed slice is
read after replacement and after dropping returned fields. Fifteen PLIR
mutations test the inactive proof. Compiler builds pass with optimization
disabled and enabled; negative checks reject dropping the borrowed input and
dropping the returned field twice.

Validation:

- The complete semantics, PLIR, lowering, allocation-plan and memory-pipeline
  packages passed 2,177 results, including parent tests.
- The compiler inout selection passed seven results and failed the same three
  legacy/default results: two owned fixtures and their parent. The new borrowed
  destination fixture and all MemoryRuntimeV2 cases passed.
- Canonical Go admission passed formatting and stopped on the same fourteen
  unrelated paths with line-length violations, before Go tests.
- The quick gate passed 17 of 18 stages, including bootstrap and native smoke.
  Only Tetra formatting failed. Its report is
  `.cache/memory-region-20260913-01a09457/quick-inout-borrowed-view/`.
- The final narrow compiler check passed after strengthening both negative
  diagnostic matches. Production source did not change after the broad
  package and quick-gate runs.

Next proof boundary: destinations with both owned allocation leaves and view
leaves need per-leaf incoming authority and live-state transport. They must
release owned leaves exactly once without turning sibling views into owners.
Direct local region constructors, borrowed aliases, nested view aggregates and
general CFG lifetimes still need their own complete provenance paths. The
current proof is for direct immutable borrowed parameter fields; it is not a
claim that every region-view constructor is admitted. Full raw source,
composite V3, actor/task integration, the default runtime transition and full
acceptance remain open. The completion goal stays active.

Todium scope expansion returned FRESH through revision 43, receipt
`2dbcd9e3decb9da6a304a45438f38229f2d74a842d4303eac3fa43c9f33a27b9`.
No commit, publication, configuration change or unrelated source edit occurred.

### 2026-09-13 mixed destination writeback receipt

Mixed owned/view inout destinations now preserve per-leaf incoming authority.
The initial positive regression failed with "lacks exact allocation leaf
bindings". PLIR now admits complete flat constructor coverage split between
direct borrowed parameters and exact existing owned scalar bindings. The call
consumes each old owned binding independently and produces the replacement
aggregate generation. It never creates an incoming owner for a borrowed leaf.

The mixed proof checks constructor identity and input coverage, source token
and leaf descriptor, always-live source flags, source birth before construction,
one exact call consume, and no earlier terminal use of that binding. Existing
view provenance and no-intervening-write checks remain active. Cleanup retires
the precise consumed births, rather than retaining an old local cleanup or
consuming a borrowed sibling. Fourteen additional mutations reject forged
owned sources, descriptors, flags, inputs, field paths and consume records.

Native lowering uses that verified mapping to load each old owned token and
set only its canonical live-state bit. Borrowed token lanes remain zero with
clear live bits. Scalar consumes are admitted alongside composite consumes
only when the mixed proof and exact native metadata group authenticate them.
Final source verification rejects token-local, borrowed-token, live-mask and
consume-plan mutations. Returned metadata follows the existing owned writeback
path, including canonical SRet and optimized-cache reuse.

Twenty-eight source variants cover either owned field, named and empty owned
leaves, partial and whole returned drops, repeated calls, consuming the result,
scalar arguments, two old owned leaves, u8/u16/i32/bool, and wide SRet. Padded
field names make lexical flag order match numeric order in the 65-leaf cases;
these exercise live bits 0, 1, 63 and 64, including the u64 high bit and second
state word. All variants run with native freeze/leak checks and the registered
optimizer/cache pipeline.

A negative source test then exposed a semantic use-after-free admission:
the old named owned leaf remained usable after inout replacement. Writeback
now snapshots old owned identities, retires aliases to those allocations and
marks the original owned sources consumed before detaching the destination.
Borrowed siblings remain usable and cannot be dropped as owners. A focused
state test also confirms that rebinding the old source does not revive an old
alias. Existing forwarding and repeat tests still pass.

Validation after the final production changes:

- Complete semantics, PLIR, lower, allocation-plan and memory-pipeline packages:
  2,256 passing results, including parent tests.
- Compiler borrowed/mixed destination selection: four passing results. Each
  native variant builds with optimization disabled and enabled. Negative
  checks reject the stale owned source and dropping the borrowed sibling.
- Canonical Go admission: formatting passes; the same fourteen unrelated
  line-length paths stop the gate before Go tests.
- Quick gate: 17 of 18 stages pass, including bootstrap and native smoke. Only
  Tetra formatting fails. Report:
  `.cache/memory-region-20260913-01a09457/quick-inout-mixed-view/`.
- Formatting and targeted Git whitespace checks pass for this change.

Next proof boundary: direct local region-view constructors and borrowed aliases
need exact provenance before they can use inactive inout cleanup. Nested view
aggregates, conditional scalar source cleanup and general CFG lifetime are not
covered by this flat borrowed-parameter proof. Full raw source, composite V3,
actor/task integration, default-runtime transition, numerical acceptance and
complete readiness remain open. The completion goal remains active.

Todium checkpoint revision 48:
`011b98f9fab9df951d080ba5a85c47677f926b6d90cf8571bdedef988b39fa80`.
No commit, publication, configuration change or unrelated source edit occurred.

### 2026-09-13 immutable borrowed alias receipt

The next positive regression used `let alias = view` as the incoming inout
constructor fields. It initially failed with missing allocation leaf bindings.
Immutable local aliases now use the same inactive cleanup path as their
borrowed parameter source. No new native token or ownership representation
was needed.

PLIR proves the complete alias chain through earlier same-block assignments.
Every local must be immutable, non-owning, allocation-free and have exactly one
assignment of the same slice type. The chain must end at an immutable borrowed
parameter with entry lifetime and no earlier write or allocation binding.
Unknown provenance, mutable/rebound locals, cycles, ambiguous source identities,
cross-block assignments and ownership-bearing assignments are rejected.
The builder and verifier use the same bounded proof; stack provenance or slice
type alone cannot establish borrowing.

Sixteen variants exercise one- and two-assignment chains through pure borrowed,
mixed left/right, two-owned, partial-drop, SRet and 65-leaf destinations. The
partial-drop variant reads the alias after dropping a returned owned field.
All variants pass native freeze/leak checks, the registered optimizer and cache
reuse. Fourteen mutation cases reject broken alias provenance chains. Compiler
builds cover pure and mixed aliases with optimization disabled and enabled;
dropping the borrowed alias is rejected.

Validation after the alias production change:

- Complete PLIR, lower, allocation-plan and memory-pipeline packages: 1,811
  passing results. Semantics production source has not changed since its
  passing full package run in the preceding mixed-destination receipt.
- Compiler borrowed/mixed/alias destination selection: six passing results,
  including the parent. Each native variant runs with both optimization modes.
- Canonical Go formatting passes, then the same fourteen unrelated line-length
  paths block admission before Go tests.
- Quick gate: 17 of 18 stages pass. Only Tetra formatting fails. Report:
  `.cache/memory-region-20260913-01a09457/quick-inout-borrowed-alias/`.
- Formatting and targeted Git whitespace checks pass.

Next proof boundary: direct local region-backed view constructors. They need
their exact region authority and lifetime provenance, not the new immutable
parameter-alias proof. Mutable borrowed locals, nested view aggregates and
general CFG lifetime also remain outside this proof. The original full raw
source, composite V3, actor/task, default runtime and acceptance gaps remain
open. No full readiness claim is made; the goal remains active.

Todium scope revision 49:
`5bb56175d3dd5a19f14cb2e54fe49e16245c28cafca5b491c24e9ffda8c48a71`.
No commit, publication, configuration change or unrelated source edit occurred.

### 2026-09-13 direct local region destination receipt

Direct local island-backed slices now supply inactive inout fields, including
destinations mixed with owned scalar leaves. The positive regression first
failed for missing allocation leaf bindings. Its PLIR proof now authenticates
the exact region allocation intent, typed island-make builtin, original island
binding and producer, and the island's continuous lifetime through the call.
An island slice cannot acquire an independent allocation cleanup binding.
Seventeen mutations reject changed allocation or island provenance, missing
producer authority, intervening owner calls/writes and unsupported control flow.
The proof also rejects a drop between construction and the call.

Semantic admission now examines statements inside unsafe blocks using the same
straight-line checks. It admits direct island creation, typed region-slice
creation and region element writes without classifying region slices as owned
allocations. It still rejects unsupported expressions and control flow. PLIR
must separately prove each incoming region view and the island release plan.

Ten native variants cover pure/mixed fields, empty slices, two islands, typed
u8/u16/i32/bool slices, explicit/implicit owner cleanup and both destruction
orders. They execute with the full native provider's freeze checks and through
the registered optimizer and cache. A payload read after dropping the returned
owned aggregate confirms that the original region remains usable. Conversely,
returned owned fields remain usable after dropping the original island.

Compiler integration exposed three additional defects that the earlier native
harness did not cover:

1. Allocation lifetime analysis did not know the canonical u64 constant and
   live-bit instructions. Their exact stack effects are now represented.
2. The abstract lifetime checker erased an island handle at `IRDropOwned`,
   preventing its paired physical free from retiring that identity. The
   ownership check now preserves the handle tag until `IRIslandFree`.
3. Canonical implicit island cleanup omitted the borrow-header clearing used
   by explicit drop. It now uses that same lowering path before physical free.
   The corrected lifetime checker detected this missing cleanup.

Focused regressions failed before these fixes. Compiler builds now pass pure
and mixed region destinations, implicit owner cleanup and owned reads after
freeing the old island, with optimization disabled and enabled. Negative source
checks require the specific consumed-`out` diagnostic after early island drop
and the allocation-authority diagnostic when dropping a region slice. The early
drop case removes the later owner drop, so a duplicate-drop error cannot mask
the intended lifetime failure.

Validation after the production changes:

- Complete semantics, PLIR, lower, allocation-plan and memory-pipeline packages:
  2,345 passing results, including parent tests.
- Complete allocation validation package: 164 passing results.
- Compiler inout selection: 16 passing results and the same three legacy
  failures (two default-runtime owned fixtures and their parent). A final
  strengthened region selection passes five results, including the newly
  added owned-read-after-owner-drop case and both optimization modes.
- Canonical Go formatting passes; the same fourteen unrelated line-length
  paths stop admission before Go tests.
- Quick gate passes 17 of 18 stages; only Tetra formatting fails. Report:
  `.cache/memory-region-20260913-01a09457/quick-inout-local-region/`.
- Formatting and targeted Git whitespace checks pass for these changes.

The next original acceptance priority is full Raw Memory source lowering and
its composite call/return transport. Region aliases, nested view aggregates,
general CFG lifetime, composite V3, actor/task context integration, default
runtime transition and numerical/full acceptance also remain unfinished.
The bounded region proof does not establish full memory readiness.

Todium selected the region sources through revision 52. Later context expansion
for validation dependencies failed internally, including a one-path retry.
Task/scope inspection remained available and showed the existing active task.
Current source and tests supplied dependency evidence; no stale graph result
guided the fixes. Checkpoint revision 53 succeeded and records this coverage gap:
`d8d0ee2f7b6dfc015a5ba18acf844eb8dcb61c5a9c547fdf5bd70f4c29b99f5a`.
No commit, publication, configuration change or unrelated source edit occurred.

### 2026-09-13 inherited V3 plain composite transport receipt

The raw source contract still requires provider-owned allocation records,
packed FreeResult transport and trusted cleanup. Its explicit lowering guards
remain intact. This phase implemented a prerequisite: plain composite values
can now cross internal inherited-memory V3 calls and returns.

Local lowering and imported-object validation share the same extended signature
boundary. It recursively admits scalar fields in inline records, validates
exact field slots, offsets and field-map agreement, and rejects raw metadata,
owned values, callable metadata, cycles and unsupported types. Throwing and
inout signatures remain outside this implementation. The V3 contract and digest
remain authoritative; no V2 digest is substituted.

Canonical SRet now excludes its implicit frame pointer from V3 IR argument
slots, just as V2 does. The backend materializes the pointer before the hidden
domain and authority. Source locals still start after the two hidden values.
The first positive source regression failed at the previous scalar-only guard.
Native tests now pass records with 1, 2, 4, 10, 11, 16 and 65 fields, forwarding
through two calls. They check each returned field and both full 64-bit hidden
values. Flipping either hidden high bit produces the expected failure. Tests
run with backend optimization enabled and disabled. Source-generated object
tests verify register/SRet imports and reject a missing physical lane or changed
V3 digest.

Compiler integration covers nested Int/Bool records with 8, 12 and 66 slots,
including a local allocation and implicit cleanup inside the composite callee.
The 66-slot optimized build exposed a separate optimizer defect: basic-scalar
reported nonconvergence after sixteen rounds even while removing instructions
from a wide stack copy. Its convergence guard now recognizes strict instruction
count reduction. Sixteen consecutive non-shrinking rounds still fail, and any
growth fails immediately. A 66-slot copy regression failed before the fix and
now reaches its two-instruction fixed point through the registered pass manager.

Validation:

- Complete lower, physical ABI and build-link packages: 1,599 passing results.
- Complete optimizer package after the convergence fix: 326 passing results.
- Compiler inherited V3 selection: 11 passing results. Nested records run with
  both optimization modes and the initialized process memory binding.
- Canonical Go formatting passes. After correcting two new long lines, only
  the same fourteen unrelated line-length paths block the Go gate.
- Quick gate: 17 of 18 stages pass; only Tetra formatting fails. Report:
  `.cache/memory-region-20260913-01a09457/quick-inherited-composite-v3/`.
- Gofmt and targeted Git whitespace checks pass for this phase.

Next implement raw intrinsic lowering and its ownership/packing transport;
plain composite support is not raw API completion. Composite ownership in V3,
actor/task context, general lifetimes, the default runtime transition and the
numerical/full acceptance campaign also remain open. The goal remains active.

Todium context revision 54 succeeded for the source boundary and recorded
receipt `0877449804937e08048341cc3c3bec15ac048ee7edcaf531dc212b13fded7a7d`.
Expansion for the new validation paths again failed internally. Current source
and focused tests supplied that dependency evidence without stale graph use.
No commit, publication, configuration change or unrelated source edit occurred.

### 2026-09-13 raw ownership descriptor receipt

Raw owners now have canonical cleanup descriptors in checked source signatures.
Allocator zeroization, allocation destruction and conditional FreeResult cleanup
have distinct compiler-owned runtime actions. Their authority remains inside
the opaque values; descriptor derivation adds no separate allocation-token or
drop-state lanes. Programs that only contain the unused raw prelude keep the
same descriptor pool. Derivation checks the frozen prelude layout and rejects
an existing cleanup root that differs from its canonical descriptor.

Source-to-PLIR tests now verify allocator production/drop, consumed allocation
authority at free_raw, and implicit cleanup of the possibly rejected result.
The allocation plan retains the exact runtime action. Rehashing a plan after
replacing result destruction with allocator zeroization is rejected. Physical
V3 tests retain the exact intrinsic widths, including eight throwing allocation
result slots and six packed FreeResult slots, without duplicate owner lanes.

Discovery exposed a necessary exceptional-control-flow boundary. PLIR previously
walked only the inner expression of try. Raw owners require cleanup on the
failure edge, but that edge has no ownership proof yet. A try in a function with
raw owner locals now carries an unsupported control-flow marker instead of
receiving a false straight-line release proof. This is a temporary guard, not
completion of exception handling.

Validation: all six semantics, PLIR, physical ABI, lower, allocation-plan and
memory-pipeline packages pass 2,500 results. The subsequently added allocation
plan mutation test also passes. Gofmt and targeted whitespace checks pass.
The canonical Go gate still stops at the same fourteen unrelated line-length
paths. The quick gate passes 17 of 18 stages; only Tetra formatting fails.
Report: `.cache/memory-region-20260913-01a09457/quick-raw-release-descriptors/`.

Next implement executable raw intrinsic lowering and trusted native cleanup,
then the explicit success/failure ownership edges for throwing allocation.
Do not remove the raw lowering or try guards before their corresponding proof
exists. Anonymous raw temporaries, raw record packing and native tests remain
part of that integration. No raw source execution or full memory readiness is
claimed by this descriptor phase. The original full goal remains active.

Todium source scope revision 56:
`137a258b76c7e21409aad958fa6473e2f08866ba3cdfd387f0405ad7eb3a631b`.
No commit, publication, configuration change or unrelated source edit occurred.

### 2026-09-13 executable raw native protocol receipt

The Linux-x64 backend now executes three dedicated internal instructions:
raw allocation, trusted allocation destruction and capability-checked free.
Their static stack effects are explicit and covered by the exhaustive lowering
tables. Other targets and narrow pointer/register modes reject these operations
before emission. Source admission guards are unchanged.

Allocation validates positive source Int bounds and power-of-two alignment at
most sixteen before any provider call. It passes the full explicit borrowed
allocator pair, without TLS or current-binding substitution, and a caller-zeroed
40-byte result. The eight logical result words preserve all five provider owner
words on success. Resource and budget failures map to resource_exhausted.
Positive Int OS details map to os_error; malformed statuses, invalid capabilities
and provider authority failures terminate through exit_group(70). Provider size
overflow is unreachable for a checked positive source Int; it remains fatal
rather than becoming an authority-sensitive source error.

Trusted drop preserves the opaque record across both four-argument calls. After
successful begin it scrubs every usable byte, calls finish, zeroes the consumed
stack record and removes it. Provider failures use exit_group(70), with a terminal
instruction if the syscall returns. Accepted free embeds the byte-identical drop
sequence. Before begin, rejected free returns the six packed physical words with
the exact five-word owner intact, including high domain/authority/token bits.

Native probes cover real provider allocation, full usable-byte initialization,
dirty/release/reallocate cycles, rejected free followed by successful cleanup,
worker detach and leak-free freeze. A controlled native observer checks all 8193
dirty bytes before begin and all zero bytes at finish. It also checks exact
four-argument identity and fatal begin/finish failures. Error probes check the
zeroed output buffer, full explicit allocator pair, source layout bounds,
resource errors and valid/malformed OS details. Every native scenario runs with
backend optimization on and off. Separate byte tests verify identical accepted
free/drop glue, terminal process exits, target rejection and stack underflow.

The first native probes exposed a distinct source integration gap: existing
pointer-access instructions require legacy allocation headers and exit 2 on raw
provider memory and stack records. The tests now inspect those bytes through a
small native-only observer. Production pointer guards were not weakened. Raw
borrow access needs its own authenticated source/lifetime path; these native
instruction probes do not prove that source path or canonical optimizer facts.

Validation:

- Complete lower, x64core, optimizer and memory-pipeline packages: 2056 passing
  results. The only later test edit wrapped long lines without behavior changes.
- Gofmt and targeted whitespace checks pass.
- Canonical Go gate: formatting passes; the same fourteen unrelated line-length
  paths stop execution before the Go tests. New test long lines were corrected.
- Quick gate: 17 of 18 stages pass; only Tetra formatting fails. Report:
  `.cache/memory-region-20260913-01a09457/quick-raw-native-v1/`.

Next connect these instructions to source ownership plans and local zeroization,
implement FreeResult physical/logical packing and raw borrow access, and add
explicit success/failure ownership edges for throwing allocation. Keep the raw
source and try guards until those proofs exist. V3 composite ownership,
actor/task binding propagation, general CFG lifetime, default runtime transition
and numerical/full acceptance remain open. Full memory readiness is not claimed.

Todium context revision 59 selected the new native implementation and tests:
`25dce8e72217dc3258c2d6ecd1f2b9f66735f5bd80908f229d0ab9f5f954ec8b`.
No commit, publication, configuration change or unrelated source edit occurred.

### 2026-09-13 source raw allocator lifecycle receipt

Source core.memrt_allocator now executes in canonical Linux-x64 inherited-memory
V3 functions. A dedicated instruction consumes the exact memory capability and
copies hidden locals zero and one into the two-word opaque allocator. Its paired
destruction instruction zeroes and consumes the stack copy without a provider
call. Explicit drop and implicit exit cleanup also zero both source local words.
Neither operation revokes authority, closes a domain or changes the hidden pair.

Canonical release lowering accepts the allocator descriptor only when its
complete derived shape matches the compiler-owned descriptor. It admits direct
two-slot local births from core.memrt_allocator with no external owner tokens or
drop-state slots. The final verifier checks the birth instruction, destination
stores and complete load/drop/local-zeroization group. Mutations of roots,
operation kinds, target locals, zero words, cleanup presence and the hidden
binding marker are rejected. Unplanned native allocation/drop/free instructions
are rejected even when inserted in unreachable IR.

The V3 signature implementation now permits capability alongside mem and optional
alloc. The zero-argument core.cap_mem intrinsic emits its existing instruction
inside the current frame; it does not receive a fictitious physical source call.
The frozen hidden pair and CallABI digest remain unchanged. Other effects and
raw-bearing function boundaries remain outside this source admission path.

Native tests instrument source-generated birth and return boundaries to check
both complete 64-bit owner words, zeroed source locals and the unchanged hidden
binding. Explicit and implicit cleanup pass with both backend optimization modes.
Compiler integration also builds and executes a program that calls this source
function twice using the initialized process runtime, with optimization on and
off. These tests establish executable allocator creation and cleanup, not
source allocation/free or exceptional ownership completion.

Validation:

- Complete lower, semantics, x64core, physical ABI, build-link, optimizer and
  memory-pipeline packages: 2728 passing results.
- Compiler source allocator integration: three passing results, covering both
  explicit/implicit cleanup and optimized/unoptimized builds.
- After adding the unplanned-native-ownership rejection, the focused source
  allocator selection passes sixteen results.
- Gofmt and targeted whitespace checks pass. The canonical Go gate still stops
  at the same fourteen unrelated line-length paths.
- Quick gate: 17 of 18 stages pass; only Tetra formatting fails. Report:
  `.cache/memory-region-20260913-01a09457/quick-raw-allocator-source-v1/`.

Next implement source raw allocation success/failure ownership edges, raw
allocation cleanup storage and local zeroization, FreeResult packing/cleanup and
authenticated raw borrow access. The existing semantic caught-invalid-layout
example supplies a source acceptance case. Raw parameters, anonymous owners,
general CFG lifetimes and the other full-goal items remain unfinished. No raw
try guard or raw allocation/free function-boundary guard was removed here.

Todium source context revision 61 and test context revision 62 succeeded. The
first context request used a nonexistent guessed file name and failed; source
enumeration resolved it to release_planned.go before the successful retry.
Latest context receipt:
`d9d2037c780c62485950e10f50a45d50cff9eec491e52fa20522b54a9ced9037`.
No commit, publication, configuration change or unrelated source edit occurred.

### 2026-09-13 throwing value transport prerequisite receipt

Source raw allocation investigation exposed two independent result-transport
defects. The generic try failure branch saved the error tag and then overwrote
it while discarding inactive success words. It now discards into a distinct
local. A native regression first returned zero instead of the thrown detail 37;
both backend modes now preserve the tag and detail.

Checked source signatures count the complete throwing envelope in ReturnSlots,
including an older two-word compact scalar layout. The physical V3 derivation
expects the success value width and separately adds error and status lanes.
A strict checked-signature adapter now validates the cached source width and
normalizes it before derivation. Source lowering and interface validation both
use this adapter. The low-level value-normalized entry point remains available
for provider and synthetic signatures. No frozen prelude signature was changed.

The bounded V3 source path now admits unowned throwing values, plain enums and
the exact compiler-owned raw.AllocateError type. Enum payload layouts, case maps,
ordinals and non-callable metadata are checked recursively. Raw errors require
full frozen prelude equality. Result/error ownership, raw owners, callbacks and
inout parameters remain outside this admission path. The source raw allocation
and exceptional ownership guards remain closed.

Function bodies, calls, try and catch now use the separate V3 success/error/status
lanes, including the compact scalar case. The call reports the emitted physical
width instead of the old checked compact width. Native source tests exercise
success and all three raw error variants across one-, two-, eight- and twelve-word
results, through forwarding try and catch, with optimization on and off. The
matrix crosses the register/SRet boundary. ABI tests add the exact threshold and
reject stale checked widths; imported-symbol tests reject compact or doubled
error widths, missing hidden pairs, and absent or changed ABI digests.

Validation:

- Complete lower, semantics, physical ABI, build-link, x64core, optimizer and
  memory-pipeline packages: 2769 passing results.
- Compiler throwing-value and existing raw allocator integration: 20 passing
  results, each native scenario tested with optimization enabled and disabled.
- Gofmt and targeted whitespace checks pass.
- Canonical Go gate: the three new line-length issues were corrected. The gate
  now stops only at the same fourteen unrelated line-length paths, before Go tests.
- Quick gate: 17 of 18 stages pass; only Tetra formatting fails. Report:
  `.cache/memory-region-20260913-01a09457/quick-throwing-values-v3/`.

Next implement actual source raw allocation ownership on success and cleanup on
failure. PLIR currently has neither conditional owner birth nor the try failure
cleanup edge; its linear lifecycle verifier must not stand in for a CFG proof.
FreeResult logical/physical packing and cleanup, raw borrow access, raw owner
boundaries, general CFG lifetimes and the other full-goal items remain unfinished.
This prerequisite phase does not claim source raw allocation or full readiness.

Todium continue recovered revision 63. Two context requests for existing source
paths failed with INSPECT_INTERNAL_FAILURE. Current-source navigation was used
under the documented unavailable-index fallback; no stale graph was used.
No commit, publication, configuration change or unrelated source edit occurred.

### 2026-09-13 raw try exceptional ownership proof receipt

PLIR now represents raw allocation attempts with separate success and failure
blocks. CallOutcomeV1 binds the call to both blocks and the try source position.
The allocation's produce use applies only to the successful edge. Each failure
block ends in OpTryFailure. The cleanup planner records the live owners before
the enclosing let publishes the new result. OpScopeExit records cleanup points
for nested unsafe scopes; returns and failures are terminal blocks.

An independent path-local verifier checks the complete block/operation mapping,
exact frozen raw descriptors, unique births, live-owner reads, explicit drops,
reverse-order cleanup and terminal state. Failure receives the pre-result owner
state; success receives that state plus the new allocation. The proof accepts
sequential attempts and nested scope cleanup. It rejects joins, backedges,
unproved transfers, non-raw owners and unsupported operation metadata. A raw
allocation call cannot be downgraded to a straight-line proof by deleting its
outcome metadata and exceptional blocks.

Semantic quarantine now has a bounded source boundary for direct raw allocation
tries in let statements, ordinary data expressions, drops, nested unsafe scopes
and final returns. Other branches, loops, defer and unsupported expressions stay
quarantined. Raw-producing intrinsics are recognized as lifecycle materialization
before late descriptor population, so implicit-owner bodies also remain guarded.
This boundary only enables the PLIR proof. Native raw allocation admission and
the lowerer's throwing-function/CFG guards were not removed.

Tests verify first-attempt failure cleans only the allocator, second-attempt
failure cleans the first allocation then allocator, and successful exit cleans
both allocations then allocator. Explicit drops and inner scopes remove retired
owners from later failure cleanup. The allocation plan retains three produces
and all six edge-specific cleanup actions. Mutations cover missing or duplicate
cleanup, wrong order, failed-result publication, changed outcome edges/source,
missing birth, transfer, wrong call target, fallthrough, backedges, post-scope
owner reads and erasure of the entire exceptional graph.

The source tests also exposed a false no_heap_allocation fact: the raw allocation
API requires mem without alloc, but the effect-derived fact checked only alloc
and islands. The fact now also requires absence of mem. This conservative rule
covers direct calls and memory-capable callees without claiming source-body
knowledge from their effect sets. The regression failed before the change and
passes afterward; ordinary no-effect and I/O-only facts remain tested.

Validation:

- Complete PLIR, semantics, allocation-plan, memory-fact projection, memory
  pipeline, lower, layout optimizer and optimizer packages: 2831 passing results.
- Gofmt and targeted whitespace checks pass.
- Canonical Go gate still stops before Go tests at the same fourteen unrelated
  line-length paths; no new line-length failure remains.
- Final quick gate: 17 of 18 stages pass; only Tetra formatting fails. Report:
  `.cache/memory-region-20260913-01a09457/quick-raw-try-ownership-final-v1/`.

Next connect this verified PLIR graph to actual source lowering. Required pieces
are raw.Allocation canonical local storage, native allocation emission, owner
publication only after the successful status branch, trusted drop/local
zeroization and emitCanonicalReleaseCleanup on each try failure. The lowerer
must authenticate the actual conditional IR shape, not replace the CFG proof
with global terminal counts. Its current generic birth verifier assumes stores
immediately follow the call, which is unsuitable for conditional raw results.

Raw Layout locals and raw Allocation locals remain behind source guards. Borrowed
raw Allocator parameters and cap.mem parameter transport also need their exact
V3 admission. The core.allocate_raw prelude retains value-only ReturnSlots=5;
the new checked-source throwing adapter must not be applied to that intrinsic
as if it were an ordinary checked function. FreeResult packing/cleanup, raw
borrow access, general CFG lifetimes and all other full-goal items remain open.

Todium context requests at revision 64 still failed with INSPECT_INTERNAL_FAILURE
for existing source paths. Current-source fallback was used. The preceding
checkpoint receipt is
`43c333473a20f1c7757fea67a0482555f0249f115254b41808d1ca12a8407d6b`.
No commit, publication, configuration change or unrelated source edit occurred.

### 2026-09-13 raw source allocation native lowering receipt

Canonical lowering now connects the verified raw try graph to native allocation.
Only the exact frozen raw.Allocation local descriptor and the independently
proved exceptional graph enter this path. The dedicated intrinsic lowering
consumes Layout, borrowed Allocator and cap.mem, then branches on the native
status word. Failure saves both error words before discarding inactive owner
words, releases previously live owners and returns the separate V3 error lanes.
Success discards inactive error words and publishes the five owner locals.

Explicit and implicit allocation drop use the existing trusted native
begin/scrub/finish protocol and clear all five source owner words. Allocator
cleanup clears its two words. The final verifier checks exact outcome, publication
and cleanup instruction groups. An additional emitted-CFG proof tracks actual
owner publication and retirement, rejects inactive reads and unproved writes,
requires compatible merge state and prevents live owners reaching a return.
Mutation tests also invoke this CFG proof directly when moving an intact cleanup
after return, independently of the earlier whole-function authority shape check.

Source tests cover two allocations, first-attempt failure, second-attempt failure,
explicit and implicit cleanup, and both optimized and unoptimized native code.
A real-provider wrapper calls each case twice, checks zeroed source owner locals,
detaches its worker and requires successful coordinated exit. This checks runtime
live-owner accounting rather than relying on ordinary process teardown.

Validation:

- Complete semantics, PLIR, allocation-plan, layout optimizer, physical ABI,
  lower, build-link and x64core packages: 2885 passing results.
- Compiler source allocation integration: 7 passing results covering six source
  cases, each with optimization enabled and disabled.
- Gofmt passes. Canonical Go gate stops before Go tests at the same fourteen
  unrelated line-length paths; this phase adds no line-length failure.
- Quick gate: 17 of 18 stages pass; only Tetra formatting fails. Report:
  `.cache/memory-region-20260913-01a09457/quick-raw-allocation-source-final-v1/`.

Next extend internal V3 calls with authenticated borrowed raw.Allocator and
cap.mem parameters. Imported-object and callback boundaries must retain their
separate guards. FreeResult packing/cleanup, authenticated raw borrow access,
raw owner boundaries, general CFG lifetimes and the other full-goal items remain
unfinished. This receipt does not claim full readiness.

Todium continue recovered revision 65. Its existing source context failure remains
INSPECT_INTERNAL_FAILURE; current-source fallback was used. No commit,
publication, configuration change or unrelated source edit occurred.

### 2026-09-13 internal borrowed allocator transport receipt

Internal V3 source calls now admit exact borrowed raw.Allocator parameters and
the frozen cap.mem parameter shape. The source-only validator requires the
checked local-contract marker. Imported objects still use the stricter value
validator. Borrowed allocator parameters cannot carry release roots or callable
metadata. Results, owner transfers, indirect calls and imported raw boundaries
retain their existing guards.

The allocator occupies two inline parameter words after the hidden memory pair.
It is neither created nor dropped by the callee. Canonical IR verification rejects
writes to both borrowed parameter locals. The capability remains a one-word
parameter; changing its type kind cannot bypass validation through the ordinary
scalar rule.

Native tests pass an authentic explicit allocator pair with a deliberately
different high-bit hidden pair. Success, invalid-layout failure and another
success reuse the caller's allocator, followed by successful worker detach and
coordinated runtime exit. A complete source program also forwards the borrow
through a non-owning catch helper and returns to the same owning caller.

Validation:

- Complete semantics, PLIR, allocation-plan, layout optimizer, physical ABI,
  lower, build-link and x64core packages: 2909 passing results.
- Compiler raw allocation and borrowed allocator integration: 8 passing results;
  native scenarios run with optimization enabled and disabled.
- Gofmt passes. Canonical Go gate still stops before Go tests at the same fourteen
  unrelated line-length paths.
- Quick gate: 17 of 18 stages pass; only Tetra formatting fails. Report:
  `.cache/memory-region-20260913-01a09457/quick-raw-borrowed-allocator-v3/`.

The next source lifecycle gap is raw.FreeResult: its logical seven-word enum
must connect to the packed six-word native result, preserve rejected ownership,
and perform conditional trusted cleanup. Catch within an owning caller still
has an unmaterialized PLIR CFG; the tested catch helper owns no raw value.
Authenticated raw access, general CFG lifetimes and remaining full-goal items
are also unfinished. Full readiness is not claimed.

Todium context at revision 66 again returned INSPECT_INTERNAL_FAILURE for
existing paths. Current-source fallback was used. No commit, publication,
configuration change or unrelated source edit occurred.

### 2026-09-13 conditional FreeResult semantic drop receipt

The source checker now accepts explicit drop of a local raw.FreeResult. It checks
the frozen enum layout, consumption state and conditional payload provenance.
Borrowed or inout parameter payloads cannot be dropped, pending deferred payload
cleanup remains guarded, and the wrapper is consumed even when it contains the
freed variant. Reuse of the wrapper or its previously consumed input allocation
is rejected. FreeResult remains outside the opaque affine-type set.

A direct freed constructor now binds no resource leaf. Previously its qualified
variant name was treated as a resource path and copied as unknown provenance,
so even reading the initialized local failed. The fix applies only to the known
freed constructor; it does not assume that arbitrary values or CFG joins are
inactive. Descriptor population now includes raw.Allocation whenever FreeResult
cleanup is needed, including programs that only construct freed values.

A straight-line PLIR test confirms that explicit wrapper drop retains one input
consume, one result produce and one result drop, with no duplicate implicit
cleanup. This is semantic and PLIR evidence only. Source FreeResult native
lowering remains guarded until packing and conditional cleanup are implemented.

Validation:

- Complete semantics, PLIR, allocation-plan, memory-pipeline, physical ABI,
  lower, release-contract and descriptor-derivation packages: 2784 passing results.
- The focused semantic tests have 7 passing results; the new PLIR lifecycle test
  also passes. Gofmt and targeted whitespace checks pass.
- Canonical Go gate still stops before Go tests at the same fourteen unrelated
  line-length paths. Quick gate remains 17 of 18, with only Tetra formatting
  failing. Report:
  `.cache/memory-region-20260913-01a09457/quick-free-result-drop-semantics-v1/`.

Next extend the raw try ownership proof for core.free_raw's input consumption
and conditional result wrapper. Native lowering must convert its packed six-word
result into the seven-word source enum, clear the consumed allocation locals,
publish the wrapper and conditionally invoke trusted payload cleanup. Existing
IR already has ReleaseConsumePlan, but its verifier currently permits this field
only on IRCall; a native raw instruction needs its own exact group proof.
General owning-catch CFGs, authenticated raw access and full-goal items remain open.

Todium context at revision 67 returned INSPECT_INTERNAL_FAILURE for existing
paths. Current-source fallback was used. No commit, publication, configuration
change or unrelated source edit occurred.

### 2026-09-13 native FreeResult ownership lifecycle receipt

The raw try proof now includes core.free_raw. It consumes one live local
raw.Allocation and publishes one local raw.FreeResult wrapper. The wrapper is
tracked independently of whether its rejected payload is active. Later failure
cleanup releases the wrapper, rather than the consumed input allocation.
Explicit wrapper drop removes it from later cleanup. Call target, dispatch,
input identity, descriptor, publication and complete terminal cleanup are
independently checked. Forged consumes, missing results, escaped wrappers and
post-free allocation reads are rejected.

Canonical V3 Linux-x64 lowering now executes this lifecycle. The native free
instruction retains its existing packed six-word physical result. Lowering
converts that result into a seven-word source enum: tag, five owner words and
the source error ordinal. It clears the consumed allocation locals and all six
private transport words before publishing the wrapper. The accepted result has
seven zero words; capability rejection preserves the exact five owner words.

Wrapper cleanup tests its tag. The rejected branch invokes the existing trusted
raw allocation drop protocol; the freed branch skips it. Both branches clear
all seven wrapper locals. Exact instruction groups reject external branches into
the group. The emitted-CFG proof retires the wrapper only after the common
clearing sequence, so skipping payload cleanup or moving a group after return
cannot be justified by global instruction counts. Native free input consumption
uses its separately authenticated ReleaseConsumePlan alongside the result plan.

Tests check normal and upper-bit-invalid capabilities, explicit and implicit
wrapper cleanup, later allocation failure, repeated calls, and both optimizer
modes. A real-provider observer verifies the source tag and error ordinal, exact
rejected owner identity, cleared consumed locals, cleared transport scratch and
cleared wrapper locals. Worker detach and coordinated exit then check runtime
live-owner accounting. Full compiler tests also cover first-allocation failure,
where no FreeResult is created.

Validation:

- Complete semantics, PLIR, allocation-plan, memory-pipeline, physical ABI,
  lower, build-link and x64core packages: 2960 passing results.
- Compiler raw allocation, borrowed allocator and FreeResult integration:
  15 passing results; each native scenario runs with optimization on and off.
- Gofmt and targeted whitespace checks pass. Canonical Go gate still stops
  before Go tests at the same fourteen unrelated line-length paths.
- Quick gate remains 17 of 18, with only unrelated Tetra formatting failing.
  Report: `.cache/memory-region-20260913-01a09457/quick-free-result-source-native-v1/`.

The next FreeResult integration boundary is source pattern matching and
same-frame rejected-owner retry. Its semantic example already exists in
memory_raw_v1_review_test.go, but native owning-match CFGs and extracted payload
ownership are not proved yet. Standalone freed constructor lowering, raw owner
call boundaries, authenticated raw pointer access, general CFG lifetimes,
actor/task binding integration, default ABI migration and numerical/full clean
acceptance remain open. This receipt does not claim full memory readiness.

Todium context at revision 68 returned INSPECT_INTERNAL_FAILURE for existing
paths. Current-source fallback was used. No commit, publication, configuration
change or unrelated source edit occurred.

### 2026-09-13 terminal raw match and rejected-owner retry receipt

Canonical raw try functions now support exhaustive raw.FreeResult match
statements whose freed and rejected cases both terminate. Nested matches and
same-frame retries retain explicit ownership proof. Guarded/default cases,
nonterminal cases, match expressions and general joins remain outside this
proof. This does not admit raw owned parameters or extend the public call ABI.

PLIR records a raw_match operation with one wrapper input, an allocation/error
output pair and distinct freed/rejected edges. It consumes the wrapper before
both edges and publishes the returned allocation only on rejection. The source
builder restores incoming aliases separately for each sibling. Cleanup planning
retires the matched wrapper, introduces its payload only in the rejected case,
and keeps reverse initialization order on subsequent allocation failure. The
independent verifier checks exact descriptors, birth identity, output types,
edge membership, path-local reads and complete terminal cleanup. Metadata cannot
be erased to obtain the straight-line proof.

Linux-x64 V3 lowering seals the complete dispatch group. It copies the wrapper
into seven private words, clears all public wrapper words and records the single
consume event. Rejection extracts the exact five owner words and the separate
error word, clears the private record and then publishes the payload. The freed
case clears the private record without publishing an owner. External branches
into either prologue or case entry, and external access to transport locals,
invalidate the group. The IR CFG tracks the wrapper retirement and conditional
payload publication separately; instruction counts alone do not authorize them.

Native tests cover successful free, successful retry, repeated rejection,
upper-bit-invalid capabilities, explicit/implicit payload drop, reversed case
order and allocation failure inside the rejected case. Sizes 19 and 8193 cover
small and large provider allocations. Each scenario calls the source function
twice, runs both optimization modes and checks worker detach/coordinated exit.
Observers run only after canonical production verification. They compare all
five owner words as 64-bit values, check the separate error ordinal, and check
that wrapper and private transport words are cleared before either case body.

Validation:

- Full semantics, PLIR, allocation-plan, memory-pipeline, physical ABI, lower and
  build-link packages passed (2818 results). An eighth requested package path
  was misspelled; its failure was command routing, not a passing gate.
- The corrected x64core package and final PLIR/lower suites passed together:
  2189 results. All eight intended packages therefore have passing coverage.
- Compiler raw allocation, borrowed allocator, FreeResult and match integration:
  19 passing results, with native optimization enabled and disabled.
- Focused new match checks passed, including source quarantine and adversarial
  PLIR/IR mutations. Gofmt and targeted whitespace checks passed.
- Canonical Go gate still stops before Go tests at the same fourteen unrelated
  line-length paths. New line-length issues introduced during this phase were
  corrected; none remain in the phase's files.
- Quick gate: 17 of 18 stages pass. Only unrelated Tetra formatting fails.
  Report: `.cache/memory-region-20260913-01a09457/quick-raw-match-source-native-v1/`.

Next extend beyond terminal local matches: raw owner call boundaries, standalone
freed construction, nonterminal owning matches and match expressions still need
their own proof. Authenticated raw pointer access, general CFG lifetimes,
actor/task binding, default ABI migration and numerical/full clean acceptance
also remain unfinished. Full memory readiness is not claimed.

Todium continued at revision 69. Context expansion again returned
INSPECT_INTERNAL_FAILURE for existing source paths; current-source fallback was
used. No commit, publication, configuration change or unrelated edit occurred.

### 2026-09-13 standalone freed constructor receipt

Local raw.FreeResult.freed construction now has an explicit PLIR lifetime and
native lowering. Previously the checked source had no release binding for this
constructor and native lowering remained unavailable. A raw_freed operation now
publishes the exact frozen wrapper descriptor without an input owner. The closed
raw lifecycle proof also handles these constructors when no allocation attempt
exists. Allocation attempts still require the raw.AllocateError boundary.

Lowering initializes all seven words to zero and publishes the wrapper only
after the complete local store sequence. A binding proved to originate from
freed has a static seven-word clearing cleanup. This cleanup makes no provider
call and needs neither a mem effect nor hidden memory parameters. Conditional
wrappers from core.free_raw retain their existing tag check and trusted payload
cleanup; they cannot use the statically inactive cleanup proof.

The IR CFG continues to prove publication, reads and terminal cleanup, including
for ordinary functions whose locals start at zero rather than after hidden
memory parameters. Exact instruction checks reject nonzero values in every
constructor/cleanup word, wrong destinations, missing annotations, post-drop
reads and cleanup moved after return. PLIR mutations test forged inputs, types,
outputs, call metadata and missing lifecycle events. An inactive wrapper also
remains in later allocation-failure cleanup, preserving its logical lifetime.

Validation:

- Focused freed constructor PLIR/lower checks: 32 passing results. Native tests
  call the pure function twice without a runtime provider, in both optimization
  modes, and assert that no provider call or hidden memory parameter was added.
- Full semantics, PLIR, allocation-plan, memory-pipeline, physical ABI, lower,
  build-link and x64core packages: 3062 passing results.
- Compiler raw allocation, borrowed allocator, FreeResult, match and freed
  constructor integration: 22 passing results, both optimization modes.
- Gofmt and targeted whitespace checks pass. The canonical Go gate retains
  only the fourteen pre-existing unrelated line-length paths.
- Quick gate remains 17 of 18; only unrelated Tetra formatting fails. Report:
  `.cache/memory-region-20260913-01a09457/quick-raw-freed-source-v1/`.

This implements local construction and explicit/implicit cleanup within the
closed lifecycle. The compiler feature still uses the V3 opt-in build settings.
Raw owner parameters/results and constructor values passed across calls remain
part of the unfinished ABI phase. General owning CFGs, authenticated raw access,
actor/task binding, default ABI migration and numerical/full clean acceptance
also remain open; this receipt does not claim full memory readiness.

Todium context expansion at revision 70 again returned INSPECT_INTERNAL_FAILURE
for existing paths. Current-source fallback was used. No commit, publication,
configuration change or unrelated source edit occurred.

### 2026-09-13 incoming raw owner parameter receipt

Linux-x64 V3 source callees now accept consume raw.Allocator and raw.Allocation
parameters with exact compiler-frozen descriptors. The source signature adapter
authenticates local contracts, ownership, type layout and root identity. Imported
value signatures and raw.FreeResult parameters remain excluded. FreeResult needs
a separate seven-source-word to six-physical-word transport proof.

PLIR starts the closed raw lifecycle with incoming owners in parameter order.
Each entry binding must match the authenticated signature, parameter name, type,
descriptor and entry birth. Complete cleanup remains mandatory on every return
and allocation-failure edge. Removing binding metadata cannot select the weaker
straight-line proof. Nested terminal matches can consume the incoming allocation
and retry its rejected payload without repeating the original cleanup.

Native lowering maps these bindings after the two hidden memory words. Incoming
records retain their own authority and use no extra owner-token lane. Raw owned
parameter metadata includes exact layout, release kind and binding identity.
The verifier now also rejects duplicate owned-parameter records, preventing a
duplicate from hiding an omitted parameter. The emitted CFG starts these owners
live and permits only proved cleanup/free groups to clear their storage.

Validation:

- Focused PLIR entry and native callee checks: 26 passing results, including
  signature/binding forgery, erased metadata and nested match coverage.
- Ten full compiler/runtime packages passed: 4138 results. Allocation-plan,
  memory-pipeline and build-link packages added 145 passing results.
- Existing compiler raw source integration: 25 passing results.
- Native callee cases cover small/large allocations, invalid upper capability
  bits, later allocation success/failure and nested rejected-owner retries.
  Each executes twice in both optimization modes and checks entry clearing,
  worker detach and coordinated exit. Deliberately different hidden authority
  words cannot replace the explicit incoming records.
- Gofmt and targeted whitespace checks pass. Canonical Go validation stops at
  the same fourteen unrelated line-length paths before running Go tests.
- Quick validation passes 17 of 18 stages; unrelated Tetra formatting fails.
  Report: `.cache/memory-region-20260913-01a09457/quick-raw-owned-entry-v3/`.

This receipt proves callee entry and cleanup only. The native test caller uses
hand-authored IR; source caller ownership transfer is not yet implemented. Raw
owned results, FreeResult transport, general owning CFGs, authenticated raw
access, actor/task binding, default ABI migration and numerical/full clean
acceptance remain unfinished. Full memory readiness is not claimed.

Todium continued at revision 71. Context expansion returned
INSPECT_INTERNAL_FAILURE; current-source fallback was used. No commit,
publication, configuration change or unrelated source edit occurred.

### 2026-09-13 source raw owner call receipt

Source calls can now consume raw.Allocation and raw.Allocator through local
nonthrowing functions with scalar results. Named scalar/capability arguments
and borrowed allocator arguments share this transport. Single-owner calls,
multiple-owner calls and forwarding through another source function execute
with the inherited Linux-x64 V3 ABI. Imported functions, callbacks, throwing
callee outcomes, owned results and expression-valued arguments do not acquire
this new admission.

PLIR binds each call to an authenticated callee summary and ordered consume
events. Its program verifier requires the actual local callee definition and
the same complete lifecycle proof on both sides. Inputs must have matching
types and live ownership. A consumed record cannot also occur as a borrowed
argument. A borrowed allocator without a local owner binding must match an
authenticated borrowed entry parameter. Removing call metadata from a forwarder
cannot erase the requirement to bind the actual callee.

Native lowering loads the hidden pair and exact source argument words, clears
all consumed caller records, then makes the call. It creates no scratch owner
copies and adds no owner-token lanes. A frozen instruction group binds argument
order, source locals, zeroization, callee, physical widths and consume events.
The frozen multi-consume annotations do not share writable slice storage with
emitted IR. The CFG retires every transferred owner at the call and rejects
later reads/writes, skipped or unreachable calls and missing entry markers.

Validation:

- Focused PLIR/IR source-call proofs: 41 passing results. Mutations cover missing
  contracts/callees, roots, input types/order, output identity, duplicate or
  reordered consumption, forged borrowed entries, omitted clearing, hidden
  binding changes and post-call owner access.
- Ten full affected packages passed 3657 results. After final borrowed-entry
  and hidden-marker hardening, complete PLIR/lower suites passed 2112 results.
- Compiler raw integration passed 33 results before the final borrowed relay
  case. The final owner-call integration passed 9 results, with each of eight
  scenarios run twice in both optimization modes. Cases cover sizes 19/8193,
  allocation failure before/after transfer, consumed and borrowed allocators,
  allocator-only calls and direct/borrowed forwarding.
- Gofmt and targeted whitespace checks pass. Canonical Go validation retains
  fourteen unrelated line-length paths before Go tests. Quick validation passes
  17 of 18 stages; only unrelated Tetra formatting fails. Report:
  `.cache/memory-region-20260913-01a09457/quick-raw-owner-call-v3/`.

This is local process/domain-preserving consumption, not raw domain transfer.
Section 5 of the frozen memory API still prohibits raw cross-owner transfer and
permits only FreeResult.rejected to return the identical owner from free_raw.
Earlier references to unfinished raw owner results were not authorization to
add arbitrary raw owner-return APIs. Further ABI work must preserve that rule.
The explicitly required core.borrow_raw lexical projection and authenticated
raw access remain missing. General owning CFGs, permitted composite/result ABI
integration, actor/task bindings, default migration and numerical/full clean
acceptance also remain open. Full memory readiness is not claimed.

Todium context at revision 72 returned INSPECT_INTERNAL_FAILURE for existing
paths. Current-source fallback was used. No commit, publication, configuration
change or unrelated source edit occurred.

### 2026-09-13 recovered-owner and scalar-borrow contract receipt

A new adversarial test exposed a gap in the preceding raw-call PLIR proof:
replacing a recovered rejected payload's drop with an authenticated consuming
call was accepted. The source checker already rejected this escape, but the
independent proof did not retain the originating-frame restriction. The raw
lifecycle walk now marks every allocation published by a raw match as confined
to its originating frame. Local free/retry/drop remains valid; transfer through
a user call is rejected. The regression failed before the fix and now passes.

Investigation of core.borrow_raw found a separate source-contract mismatch.
The four scalar load/store intrinsics accepted pointer arguments through a
non-borrowing signature, so the checker rejected a live raw lexical pointer at
those calls. core.load_i32, core.store_i32, core.load_u8 and core.store_u8 now
declare the pointer argument borrowed. They retain no pointer and return only
their scalar value. Tests first reproduced all four failures, then proved
acceptance while the allocation is live and rejection after owner consumption.
Unsafe and cap.mem requirements are unchanged. Pointer arithmetic and other
non-borrowing calls retain their existing escape checks.

Validation:

- Raw call/match proof checks: 53 passing results.
- Raw semantic checks: 46 passing results, including all four scalar access
  contracts, post-drop failures and existing rejected-owner escape tests.
- Ten full affected packages: 3513 passing results, including semantic contract
  projection, PLIR, lowering, physical ABI and downstream memory proof stages.
- Existing native raw compiler integration: 34 passing results.
- Gofmt and targeted whitespace checks pass. The canonical Go gate still stops
  at fourteen unrelated line-length paths before Go tests. Quick validation is
  17 of 18; only unrelated Tetra formatting fails. Report:
  `.cache/memory-region-20260913-01a09457/quick-raw-borrow-contract-v1/`.

This receipt does not implement native core.borrow_raw or raw scalar access.
Their source functions remain outside the native closed-lifecycle admission.
The next proof must bind pointer projection and aliases to a live allocation,
preserve lexical lifetime on every CFG edge, and validate access against its
authenticated extent. Existing MemRead/MemWrite guards assume the legacy
allocation header and cannot be reused for provider allocations. No header
check was removed, no new runtime symbol was invented, and no unproved native
access path was admitted. Borrowed pointer call transport and arithmetic also
need explicit provenance and bounds proofs before their admission is extended.

Todium context at revision 73 returned INSPECT_INTERNAL_FAILURE. Current-source
fallback was used. No commit, publication, configuration change or unrelated
source edit occurred. The full memory goal remains unfinished.

### 2026-09-13 raw lexical loan PLIR receipt

The canonical raw lifecycle now materializes core.borrow_raw, local pointer
aliases and the four borrowed scalar load/store calls as explicit PLIR proof
operations. Each projection names its live raw.Allocation binding and lexical
scope. Each alias names a live parent loan. Each access names its exact loan.
This is a source/PLIR proof phase; native pointer projection and access remain
closed until their independent lowering and backend proof is implemented.

The independent verifier carries loan state separately on each raw CFG path.
It rejects projection before allocation success, use on a failure edge, alias
creation before its parent, use after owner drop, use after lexical scope exit,
unknown or erased metadata, pointer escape and overwriting owner storage. A
nested scope retires only its own aliases and leaves an outer loan usable.
Scalar accesses cannot smuggle an owner or another pointer through their value,
capability or result operands. Their capability must be a named cap.mem value;
stores accept a named scalar of the exact type or an in-range integer literal.
Compound store expressions need a later typed operand proof.

Legacy scalar access materialization attaches unknown external-pointer facts
and assumes a legacy allocation header. Proven raw loan accesses now have a
separate PLIR operation and do not reuse those facts. A downstream regression
checks that the memory pipeline accepts the PLIR proof while native lowering
still rejects core.borrow_raw explicitly. No provider allocation can silently
reach the legacy MemRead/MemWrite path through this change.

Validation:

- Focused raw lifecycle/source regression run: 216 passing results in three
  packages before the final projection-storage hardening.
- Final loan and native-admission regressions: 44 passing results in two
  packages, including 40 adversarial projection/access mutations.
- Ten full affected packages passed 3555 results. After final hardening, the
  entire PLIR package passed 456 results.
- Existing compiler raw integration: 41 passing results.
- Gofmt and targeted whitespace checks pass. The canonical Go gate still
  stops at fourteen unrelated line-length paths before running Go tests.
  Quick validation passes 17 of 18 stages; only unrelated Tetra formatting
  fails. Report: `.cache/memory-region-20260913-01a09457/quick-raw-borrow-plir-v1/`.

Native handoff: retain the exact owner base and usable extent as the source of
access authority. Bind pointer projection, aliases, accesses and lexical slot
clearing to immutable source-bound instruction groups. Check loan liveness and
owner liveness on the emitted CFG. Base-only scalar accesses need exact 64-bit
cap.mem, base identity and width/extent checks before dereference. Do not weaken
the legacy header guard or invent a runtime provider entry point. Pointer
arithmetic, borrowed-pointer call transport, permitted composite/result ABI,
general owning CFGs, actor/task bindings, default migration and numerical/full
clean acceptance remain separate unfinished work.

Todium continue retained revision 74; context again returned
INSPECT_INTERNAL_FAILURE. Current-source fallback was used. No commit,
publication, configuration change or unrelated source edit occurred. This
receipt closes only the PLIR loan proof phase, not the memory completion goal.

### 2026-09-13 native raw scalar instruction receipt

Added four internal IR instructions and Linux-x64 emission for base-only raw
i32/u8 loads and stores. Loads take owner base, owner usable extent, lexical
pointer and cap.mem. Stores also take the scalar. Each operation compares all
64 capability and pointer bits, rejects a null base, requires exact base
identity, rejects address wrap and checks the unsigned usable extent before
dereference. Invalid access takes exit_group(70). Successful stores return the
exact stored byte or 32-bit value. Every consumed evaluation-stack word is
cleared before publishing the scalar result.

These are native primitives, not complete source admission. Their owner base
and extent must come from a compiler-proven live opaque allocation. The machine
guard does not authenticate arbitrary foreign addresses. It makes no provider
call, assumes no legacy allocation header and changes no provider ABI. Native
core.borrow_raw and source-bound loan groups still need implementation. The
canonical lowering verifier therefore rejects all four new instructions until
that proof exists, and they carry optimizer authority protection independently
of optional release metadata.

Validation:

- 64 native executions passed: four real-provider runs at 19 and 8193 bytes
  and sixty pre-dereference rejection runs, all in both optimization modes.
  Real-provider runs check initial zeroes, exact store widths and results,
  byte/i32 readback, neighboring-byte preservation, an unrelated live stack
  word, drop, worker detach and coordinated runtime exit.
- Rejections cover zero and high-bit capabilities, null/mismatched bases,
  pointer high-bit mismatch, insufficient extents and address wrap. Invalid
  addresses would fault if a guard allowed dereference.
- Underflow leaves emission unchanged; scalar emission needs no provider patch
  sink. Unsupported platform and pointer/register-width checks cover all four
  instructions. The final focused backend checks passed.
- Eight full affected packages passed 2594 results, including exhaustive IR
  stack-effect/static-cost coverage. Compiler raw integration passed 41 results.
- Gofmt and targeted whitespace checks pass. The canonical Go gate retains
  fourteen unrelated line-length paths. Quick validation remains 17 of 18,
  with only unrelated Tetra formatting failing. Report:
  `.cache/memory-region-20260913-01a09457/quick-raw-access-native-v1/`.

Next, replace the deliberate source-lowering quarantine with immutable loan
projection/alias/access/clearing groups and an independent emitted-CFG loan
lifetime proof. Reuse these checked native primitives only after the group
proof binds the exact live owner base and usable slots. Keep pointer arithmetic
and borrowed-pointer call transport closed until their own proof is available.
The broader memory completion and clean full acceptance remain unfinished.

Todium context at revision 75 returned INSPECT_INTERNAL_FAILURE. Current-source
fallback was used. No commit, publication, configuration change or unrelated
source edit occurred.

### 2026-09-13 native source loan integration receipt

Native core.borrow_raw now lowers to the exact live allocation's base slot,
without a runtime call. Local pointer aliases and the four scalar access
intrinsics use immutable source-bound IR instruction groups. Each access group
loads the exact owner's base and usable extent, its exact lexical pointer,
and the checked scalar/capability operands before the native checked access.
Every instruction in a group carries RawLoanGroupV1 authority. Final validation
requires complete groups, exact operand slots/opcodes, unique coverage and
unchanged group order. It rejects unplanned pointer reads/writes and native
access instructions, including erased or forged authority markers.

The emitted CFG independently tracks live loans and owners. A pointer read
requires both states. Loan publication requires a live owner. Scope exits,
allocation failure, returns and owner retirement erase the affected pointer
locals. Explicit drop, free_raw and consuming owner calls clear every loan of
that owner before retirement or transfer. The verifier rejects a live loan at
owner cleanup, a consuming call or return, and rejects unreachable loan groups.
An adversarial test preserves every clearing group and their relative order,
but moves them after owner cleanup; the CFG proof rejects the mutation.

Recovered-owner testing exposed an old fallthrough classification mismatch:
canonical raw matches use their source owner directly, so the generic match's
synthetic scrutinee local is absent. Their exhaustive terminal bodies were
incorrectly treated as potentially falling through. The classifier now uses
the authenticated two-variant raw match shape while still requiring both
bodies to terminate. This removes unreachable loan clearing, without weakening
the CFG reachability check. Native tests exercise both free outcomes: old loans
are retired, and a rejected same-frame owner can establish a fresh loan, write
through it, and complete trusted cleanup. No recovered owner escapes its frame.

Validation:

- Native source integration passes ten scenarios, each called twice in both
  optimization modes: 19/8193-byte allocations, initial/later allocation
  failure, nested alias scope, consuming callee entry, negative i32 stores,
  explicit drop, free_raw and a consuming owner call after borrowed access.
- Four additional real-provider native runs cover fresh borrowing of rejected
  owners and the freed branch in both optimization modes.
- Eighteen forged-group mutations fail independent and final verification.
  Incremental lowering preserves valid cached IR and rejects a modified cached
  capability operand after reconstructing the witness from fresh source.
- Twelve full affected packages pass 3841 results. Compiler raw integration
  passes 52 results. Gofmt and targeted whitespace checks pass.
- The canonical Go gate still stops at fourteen unrelated line-length paths.
  Quick validation passes 17 of 18 stages, with only unrelated Tetra formatting
  failing. Report: `.cache/memory-region-20260913-01a09457/quick-raw-loan-source-v1/`.

This completes native base projection and the currently proved base-only
scalar access path under Linux-x64 inherited memory ABI v3. It does not admit
pointer arithmetic, borrowed-pointer call transport, compound store expressions
or arbitrary raw owner returns. Permitted composite/result ABI integration,
general owning CFGs, actor/task bindings, default migration and numerical/full
clean acceptance remain unfinished. Keep the full memory objective active.

Todium context at revision 76 returned INSPECT_INTERNAL_FAILURE. Current-source
fallback was used. No commit, publication, configuration change or unrelated
source edit occurred.

### 2026-09-13 inherited allocation-record consume/inout receipt

Checked local, nonthrowing memory-effect functions can now consume and replace
allocation-backed records through Linux-x64 CallABI v3. Admission authenticates
the current semantic release root separately from dense physical record layout,
canonical slice headers, field metadata and callable exclusions. The physical
ABI still validates the complete release descriptor pool. Imported ownership,
raw composites and owning results are not admitted through this source rule.

Lowering reads parameter tokens, result lanes and inout widths from the actual
V3 contract. It does not construct a replacement V2 digest. Source parameters
move past the two inherited words; body locals also move past the physical
owner-token lanes. Canonical entry bindings and their leaf storage use those
shifted parameters. Inout return and writeback retain exact authority tokens
and live-state words under both register and SRet transport.

Owning record calls currently require named local arguments. Their inherited
pair and source values use direct checked-local loads, without a header spill.
Every load belongs to a frozen lifecycle group immediately before the claim
and token transport. Independent verification binds the group to the same
callee, complete source argument layout and consume plans. It also authenticates
each inherited function's digest, hidden-binding marker and physical widths.
Existing final and incremental verification retain these additional witnesses.

Validation:

- Nineteen native inout scenarios and four consuming-record scenarios pass in
  both optimization modes. Coverage includes scalar body locals and allocation
  after owned entry, repeated replacement, forwarding, multiple destinations,
  empty allocations, partial final cleanup, u8/u16/i32/bool elements, SRet and
  65 allocation leaves with two live-state words.
- Thirty forged IR mutations fail independent and final verification. A fresh
  incremental witness accepts unchanged IR and rejects modified cached input.
  The focused inherited-aggregate suite passes 56 results.
- Source-signature admission passes 26 boundary results, including forged roots,
  widths, fields, element metadata, callable metadata and import exclusion.
- Full lower, physicalabi and semantics packages pass 2604 results. The added
  callee-body-local scenario subsequently passes the focused suite.
- Six complete compiler scenarios each call exercise twice in both optimization
  modes, using two- and three-leaf records and 0/19/8193-byte base lengths. That
  suite passes seven results. Existing compiler raw integration passes 45 results.
- Gofmt and targeted whitespace checks pass. The canonical gate still stops on
  fourteen unrelated line-length paths. Quick validation passes 17 of 18 stages;
  only the existing Tetra formatting stage fails. Report:
  `.cache/memory-region-20260913-01a09457/quick-inherited-aggregate-v3/`.

This phase does not complete memory acceptance. Owning results, throwing owner
calls, non-named owning-call arguments, general owning CFGs and partial-source
aggregate consumption still require separate proof. A conditional early-return
probe in the full compiler remains rejected as unsupported aggregate transfer;
passing a record after dropping a leaf remains rejected as use of a consumed
value. The linear positive tests do not weaken those boundaries. Raw pointer
arithmetic/call transport, actor/task bindings, default migration and numerical
and full clean acceptance also remain unfinished. Keep the memory goal active.

Todium context at revision 77 returned INSPECT_INTERNAL_FAILURE. Current-source
fallback was used. No commit, publication, configuration change or unrelated
source edit occurred. This receipt closes the record consume/inout proof phase
before discovery of the owning-result and general control-flow boundaries.

### 2026-09-13 inherited owned-slice result receipt

Nonthrowing checked local functions can now return owned u8/u16/i32/bool
slices through Linux-x64 CallABI v3. Admission requires the exact semantic
allocation release root, canonical two-word header layout, no return callable
metadata and an authenticated local source contract. The existing physical
layout supplies a separate third result word for authority. Imported owned
results, throwing owned results, raw owner results and composite owned results
remain outside this admission rule.

The source-bound IR witness now includes scalar allocation publication, moves
and result transfer statements in inherited memory functions. It freezes header
evaluation, argument preparation, token capture, header stores and return loads
together. Existing nested aggregate, claim and cleanup witnesses retain their
original instructions and are still checked independently. Slice statement
groups have a separate map, so they do not appear as duplicate aggregate births.
The final verifier rejects modified or missing groups and unbound installation
markers. A named result additionally requires the exact transferred owner's
two source header loads and token.

Native testing also exposed three existing lowering gaps. Direct builtin
allocation returns lacked synthetic header storage. Slice let moves lacked
their planned token transfer and produce instructions. Replacing a local with
a function result did not resolve the synthetic overwrite producer. Those
paths now authenticate synthetic storage against the checked source expression
and PLIR output, materialize inline return headers, and preserve exact token
continuity through let moves and live-destination replacement. The synthetic
overwrite resolver checks the destination type and width before using it.

Validation:

- Twenty-four source/native scenarios pass in both optimization modes: all four
  element types, named and inline allocation results, forwarding, unrelated
  callee cleanup, let moves, replacement and a scalar call argument.
- Thirteen mutations of allocation tokens, source/returned headers, call target
  and width, hidden binding, captured token, transfer plan and group membership
  fail independent and final verification. Fresh incremental witnesses accept
  unchanged IR and reject modified cached publication. Focused total: 40 results.
- Result-signature admission passes 61 results, including implicit/explicit
  ownership and forged roots, widths, elements, callable metadata and imports.
- Full lower, physicalabi and semantics packages pass 2706 results.
- Six compiler scenarios pass both optimization modes, each exercising repeated
  calls and replacement. They cover empty, 19- and 8193-element allocations,
  all four element types, alias return and unrelated callee cleanup. Nonempty
  integer cases write and read 37 across the call boundary. That suite passes
  seven results. Existing raw, inherited-memory and aggregate compiler tests
  pass 74 results.
- Gofmt and targeted whitespace checks pass. Canonical validation still stops
  on the same fourteen unrelated line-length paths. Quick validation passes
  17 of 18 stages; only existing Tetra formatting fails. Report:
  `.cache/memory-region-20260913-01a09457/quick-inherited-slice-result-v3/`.

This completes the proved local nonthrowing owned-slice result transport, not
the whole memory objective. Composite results, standalone slice consume/inout
parameter integration, throwing owners, general owning CFGs, raw pointer
arithmetic/call transport, actor/task domains, default migration and complete
numerical/full clean acceptance remain unfinished. Source revival after a move
and wider result-expression forms still need coverage before a general result
completion claim. Keep the full goal active.

Todium context at revision 78 returned INSPECT_INTERNAL_FAILURE. Current-source
fallback was used. No commit, publication, configuration change or unrelated
source edit occurred. This receipt closes the slice-result proof phase before
continuing the remaining ownership and memory integration.

### 2026-09-13 allocation-record result source-proof receipt

Checked local nonthrowing record functions can now establish a canonical owned
result contract before SCC analysis. Every return must prove the complete set
of uniquely owned allocation leaves. The checked descriptor pool contains the
exact result root. This rule does not infer ownership from a type name and does
not grant imported, borrowed, generic, async or raw result authority.

A function call can establish fresh result ownership only after the checker
observes that exact AST call and resolved target with a canonical result root.
This also fixes a false consumed-value error: a checked record-returning call's
arguments were being inspected again as positional record-constructor fields
after the call had consumed them. Proven owned record returns use allocation
authority checking rather than borrowed-result inference; region checks remain.

Canonical source admission and PLIR now cover complete named local record
results, named call-result forwarding, and consumed record parameters returned
as complete named roots. Local cleanup materializes the original allocation
leaves before the whole-root return transfer. The cleanup verifier recognizes
that terminal transfer only when its value, type and result descriptor agree.
Inline record returns, record aliases, field results and general owning CFGs
retain their source quarantine. A caller cannot outrun an unsupported callee.

Validation:

- Fifty-seven focused results pass. Semantic tests cover all four slice element
  types, descriptor-pool membership, constructors, aliases, nested records,
  forwarding, consumed entry, branches, result cleanup and partial cleanup.
  Negative cases cover borrowed, duplicate, dropped and consumed leaves, stale
  source aliases, invalid result contracts and absent or mismatched AST call
  observations. Mode and unplanned-source boundaries are tested explicitly.
- Four source-planning scenarios prove one exact whole-root return transfer per
  producer/forwarder. Fourteen mutations of the producer or forwarder return
  are rejected by independent PLIR verification, including erased, partial,
  duplicated, wrong-role, wrong-value, wrong-binding and wrong-root transfers.
- Complete semantics, PLIR, lower, physicalabi and memorypipeline packages pass
  3233 results. Existing raw, inherited-memory, record-inout and slice-result
  compiler integration passes 81 results.
- Gofmt and targeted whitespace checks pass. The canonical gate still stops on
  fourteen unrelated line-length paths. Quick validation passes 17 of 18 stages;
  only existing Tetra formatting fails. Report:
  `.cache/memory-region-20260913-01a09457/quick-aggregate-result-proof-v1/`.

This is source ownership and PLIR transfer proof, not native record-result
completion. The next phase must transport and authenticate all record headers,
authority tokens and live-state words through the real V3 result ABI, including
SRet. Lowering still distinguishes composite transfers as inout and only
captures one ordinary result token. Those restrictions must be replaced with
exact result-source witnesses, without weakening the existing inout proof.
Throwing owners, standalone slice parameters, general owning CFGs, raw pointer
arithmetic/call transport, actor/task bindings, default migration, numerical
campaigns and full clean acceptance also remain unfinished. Keep the goal active.

Todium context at revision 79 returned INSPECT_INTERNAL_FAILURE; completion
inspection reported no recorded completion attempt. Current-source fallback was
used. No commit, publication, configuration change or unrelated source edit
occurred. This receipt closes the result source-proof phase before native
record-result implementation and its separate proof boundary.
