# Memory release completion

Status: active; release readiness is not yet verified.

## Authority and baseline

The user requested complete memory implementation and an active Goal. The user
also authorized extending existing changes while preserving unrelated work.
No commit, tag, publication, deployment, or human approval is authorized.

Initial checkout: `/home/tetra/Desktop/Projects/Tetra_Language`.
Initial HEAD: `4eee4152fd1ab43b72fbb00caec443f8c4887645`.
Initial state: 395 dirty paths (200 modified, 25 deleted, 170 untracked).

Todium task: `establish-the-complete-current-memory-subsystem-d5ebb7c33565`.
Initial receipt:
`d9dd31e547f639357126d10d222e1c981c31c41baa89c14ed081e85af377775f`.
Task-local Go and evidence directories are under
`.cache/memory-release-01a0708a/`. Do not delete other tasks' caches.

## Scope receipt

The current implementation includes canonical memory facts and plans, release
descriptors, ownership checking, native allocation and drop lowering, the
Linux-x64 worker-span provider, domains, remote frees, trimming, and telemetry.
The exhaustive source inventory must include tests and compiler integration;
the two standard-library memory helper files are not the complete subsystem.

The relevant requirements are:

- `docs/spec/memory/memory_core_v2.md`: canonical decisions, proof lifecycle,
  reporting parity, and target-specific evidence.
- `docs/plans/2026-07-09-memory-closure-v2-design.md` and its implementation
  plan: native ownership, reclamation, concurrency, RSS, and performance gates.
- `docs/architecture/memory_language_api_v1.md`: successor raw ownership,
  authenticated domain/allocator pairs, full allocation zeroing, and hidden ABI.
- `docs/release/memory/memory-core-v2-release-boundary.md`: implementation
  evidence does not approve a release; human review belongs to the final RC.

Observed gaps: the current provider still uses a 24-byte allocation record and
three-argument drop calls. The successor contract requires a complete 40-byte
record and authenticated four-argument drop calls. Aggregate source lifecycle
integration remains quarantined in the existing actor work. These gaps cannot
be closed by changing report labels or treating historical audits as current.

No all-target or universal safety claim is permitted. Linux x64 is the current
native closure target. Other targets require their own executable evidence.

## Delivery phases

1. Verify native allocator safety, reuse, failure recovery, and telemetry.
   Add failing executable regressions before fixes.
2. Complete raw ownership and authenticated binding contracts across compiler,
   runtime, and cache boundaries without a compatibility ownership fallback.
3. Complete source cleanup and domain/region lifecycle integration. Preserve
   the existing actor work and its fail-closed checks.
4. Run numerical concurrency, reclamation, RSS, and performance acceptance.
5. Run canonical Go and full release checks against the final source. Keep
   clean-commit and human RC review requirements separate from local evidence.

## Phase 1 handoff

The baseline Memory Core v2 gate passed its focused packages, then failed in
`TestInoutCallTransfersWholeAggregateOwnersWithSiblingPrecision` with
`aggregate consume parameter requires owned allocation authority`. This failure
predates this task's edits and needs source-backed adjudication; do not weaken
the ownership guard merely to make an older test pass.

### MEM-001: stale bytes on live-span reuse

Severity: HIGH. Outcome: fixed and verified for the tested Linux-x64 provider.

Before the fix, all 45 class cases failed native execution at the zero-byte
oracle (exit 9). A live neighbor prevented decommit, and the replacement owner
received the previous owner's contents. Single-allocation churn had hidden this
case because kernel decommit cleared the complete span.

The provider now clears the full usable block before publishing the new
generation, domain, or allocation record. The change does not alter public
symbol signatures or invent a successor ABI digest.

Changed files owned by this task:

- `compiler/internal/buildruntime/memrt/linux_x64_v2_span.go`: zero reused blocks.
- `compiler/internal/buildruntime/memrt/linux_x64_v2_zero_reuse_linux_amd64_test.go`:
  all 45 classes, exact and rounded request sizes, full usable-byte checks,
  live-neighbor preservation, and successful final release.
- `compiler/memory_reuse_e2e_test.go`: source-to-native slice reuse checks for
  `u8`, `u16`, and `i32`, with and without release optimization.
- This completion receipt.

Verified checks:

- All 90 native class/request cases pass after the fix.
- All six source-to-native cases pass after the fix.
- Unfiltered `compiler/internal/buildruntime/memrt` and `runtimeabi/...` pass.
- Compiler tests selected by `MemoryRuntimeV2|MemoryCore` pass.
- Gofmt, task-file line lengths, and scoped diff whitespace pass.
- All 18 `test-all.sh --quick` checks pass. The bootstrap step rebuilt the local
  CLI. Summary: `.cache/memory-release-01a0708a/evidence/quick-phase1/summary.json`.

The first source probe also exposed an existing boundary: a loop in the owned
allocation function is rejected with `unsupported release lifecycle: control
flow` (with additional diagnostic context). The committed reuse regression
therefore uses supported straight-line ownership and scalar-only helper control
flow. It does not claim CFG cleanup completion. That requirement remains open.

Canonical validation is not green. Todium command `canonical-go` failed before
checks with `find: '.': Permission denied` (receipt below). Running the canonical
script directly reached its line-length validator, which failed on unrelated
PLIR and roadmap files. None of this task's files appeared in that failure.
Do not repeat unchanged failing gates or weaken their baselines.

Todium failed-command receipt:
`ae9296464ec8729f5a958a3ee443842146c5292911d1b535d1990f74782b4742`.

Other work is changing actor/lowering files in this checkout during the task.
Those changes are not owned by this task and are not allocator-fix evidence.

## Release decision and next slice

Decision: `INSUFFICIENT_EVIDENCE`. This is an implementation task, not a web
application audit; an ASVS application level is not applicable to this bounded
native allocator change. No universal memory-safety or release approval claim
is made.

## Phase 2: shutdown recovery

The previous Goal turn made implementation progress. Current source and targeted
status checks confirmed its files before this phase began.

### MEM-002: retry unmaps a new owner's address

Severity: HIGH. Outcome: fixed and verified in the bounded native fault matrix.

A cloned process shared the provider's address space and installed its own
seccomp filter. Shutdown released the span, then received a real `EIO` on the
span metadata-arena unmap. The unfiltered parent mapped new memory at the old
span address with `MAP_FIXED_NOREPLACE`, then retried shutdown. Before the fix,
the retry removed that new mapping; the `mincore` oracle failed with exit 12.

The span teardown loop now marks each successfully released span evicted before
continuing. Direct extents already had an eviction record. Both loops preserve
their metadata cursor while publishing teardown progress.

### MEM-003: partial teardown reopens admission

Severity: HIGH. Outcome: fixed and verified in the bounded native fault matrix.

Before the fix, initialization returned success after worker/domain/remote
metadata had already been unmapped. The admission regression failed at exit 40.
Such a provider cannot safely resume normal allocation or domain work.

The first successful unmap now commits shutdown. Later failures preserve a
private retry-only state. Normal admission returns `BUSY`; it does not spin
waiting for an absent retry. A new shutdown call resumes cleanup under the
registry lock. Failures before the first successful unmap retain the existing
active-state rollback behavior and its regression coverage.

Additional task-owned files:

- `compiler/internal/buildruntime/memrt/linux_x64_v2.go`;
- `compiler/internal/buildruntime/memrt/linux_x64_v2_domain.go`;
- `compiler/internal/buildruntime/memrt/linux_x64_v2_worker.go`;
- `compiler/internal/buildruntime/memrt/linux_x64_v2_remote.go`;
- `compiler/internal/buildruntime/memrt/linux_x64_v2_large_cache.go`;
- `compiler/internal/buildruntime/memrt/linux_x64_v2_shutdown_retry_linux_amd64_test.go`;
- `docs/spec/memory/memory_core_v2.md`.

The existing task-owned span implementation and this receipt also changed.
No frozen public symbol signature or successor ABI digest was replaced.

The native regression covers small and medium span addresses, five late arena
failure points, two consecutive failed shutdown attempts, admission rejection,
empty allocation results, unchanged live counters, and eventual successful
retry. Unfiltered `buildruntime/...` and `runtimeabi/...` tests pass. Compiler
tests selected by `MemoryRuntimeV2|MemoryCore` also pass.

The final native JSON report contains 515 passing test results and no failures
or skips. It includes parent tests and subtests; it is not a count of independent
experiments. Report: `.cache/memory-release-01a0708a/evidence/phase2-native.jsonl`.
All 18 quick checks pass in
`.cache/memory-release-01a0708a/evidence/quick-phase2/summary.json`.
The quick gate preceded final test-only assertions; the native report includes
those assertions. Production code was unchanged between the two runs.

The address-preservation matrix now also includes two direct cached extent
sizes (32,769 and 1,048,577 requested bytes). All 15 shutdown-retry subcases
pass after this expansion. The two parent tests also pass. These four added
cases extend branch coverage; they are not additional failing-before defects.
Each probe now keeps two different allocation classes or extents live together
before release. This forces teardown to visit multiple metadata rows and checks
the preserved cursor across progress publication. All 15 subcases still pass.

Independent shutdown review found no production recovery defect. It identified
a fault-oracle gap: span and page-map arenas share the same length, so the
original length filter duplicated the span fault in some cases. The filter now
matches the complete arena address plus length. Page-map faults are distinct
from span faults. The earlier results remain bounded by the original oracle.

The review's remaining concurrent-retry gap now has two cases with 20 native
rounds each. A ready/start handshake releases two unfiltered shutdown callers
after partial cleanup. Both return only `OK` or `SHUT_DOWN`, and exactly one
returns `OK`. The replacement mapping survives both calls. The reviewer
independently verified the address filter, handshake, stack layout, and status
oracle. All 20 targeted test results pass, including the 40 concurrent rounds.
The concurrent fault point is the page-map arena; serial cases cover the other
late arenas. This remains bounded native v2 evidence.

This phase is not the Memory v1 successor lifecycle review or a release approval.
The successor ABI and its required source-bound reviews remain separate work.

Next phase: map the exact Memory v1 source and runtime binding requirements to
the current implementation, then implement their missing end-to-end behavior.

The user authorized bounded subagent reviews and parallel implementation, with
separate file ownership, and requested Luna 5.6 Max where available. Two
read-only Luna Max reviews are active: shutdown recovery and the successor
binding dependency map. These are technical reviews of the dirty checkout;
they do not replace the required clean same-commit release reviews.

## Phase 3: successor foundations

The binding audit confirmed a generated-input boundary. The current checkout
has the pure generated TLS control leaf and projection. It lacks the successor
binding/provider/CallABI contract artifacts and final shared digest cascade.
The old executable v2 provider cannot be labeled as the successor or silently
adapted to it. A separate bounded audit is locating the cascade prerequisites
and supported tooling before any generated authority data changes.

Added task-owned files:

- `compiler/internal/runtimeabi/memory_values_v1.go`;
- `compiler/internal/runtimeabi/memory_values_v1_test.go`.

These files define the frozen 16-byte binding, 40-byte allocation, 16-byte raw
layout, and 48-byte free-result value shapes. Layout construction checks signed
32-bit source `Int` bounds before widening. Tests cover exact little-endian
field order, full-width identities, empty and incomplete tuples, complete token
bytes, invalid alignment, reserved bytes, and rejected-result shapes.
The initial unfiltered `runtimeabi/...` run passed with 271 test results.

Independent review found that the value contract does not prescribe initial
token-half counter values. The pure shape validator now checks the nonzero
whole token and leaves half validation to the successor provider. It does not
inherit an unapproved counter rule from v2. Tests cover that boundary.
The final unfiltered `runtimeabi/...` run passes with 269 test results after
removing two tests that imposed the unsupported counter rule.

Shape checks do not authenticate a domain, authority, allocation, or pointer.
They do not prove source move flow, opacity, lexical borrowing, exact rejected
owner return, provider execution, hidden ABI propagation, or release readiness.
No provider selection or frozen digest changed. A Luna Max reviewer is checking
this bounded foundation against the source contracts.

A Luna Max implementation agent owns the native TLS control slice: worker,
allocation, trim, remote, span, large cache, shared Linux-x64 layouts, and worker
tests. It must preserve the earlier zero-reuse and shutdown changes. Root
retains the shutdown retry tests, lifecycle/domain shutdown files, memory value
files, and this receipt.

Before accepting that in-progress TLS slice, root flagged three checks for the
editor: empty/detached rejection branches must precede noncontrol reads;
activation rollback to terminal DETACHED must balance the prepared-worker
count; and retired-owner handling must preserve valid trim/remote-drop behavior.
The source has not yet received final integration acceptance. Focused shutdown
tests passing during these edits are not full TLS or release evidence.

### Shared contract prerequisite receipt

The checked v27 task graph names `V1-023A` as the generated memrt ABI task. Its
direct implementation predecessors are `V1-021` and `V1-022`; declared generated
inputs include `reports/v1_0/compiler/object-format-v8.json` and
`reports/v1_0/memory/language-api.json`. These input reports and the complete
successor generated Memory contract outputs are absent. The task requires two
independent generators and exact reproduction before runtime work. A roadmap
literal is not a substitute for the pending shared digest cascade.

`compiler/cmd/validate-memory-report` now implements the roadmap's
`--contracts-only` integration command (see
`docs/plans/2026-09-05-memory-contract-projections-v1.md`). It validates a
V1-023A evidence envelope against the compiler-owned contract tables and the
on-disk products. The envelope itself is still absent because it requires a
clean worktree and the predecessor evidence. No report, verdict, seal, or task
result was fabricated to bypass this requirement.

Implementation work may prepare the frozen layouts and missing generators.
Accepted evidence still needs the prescribed predecessor checks and clean
integration. The roadmap's commit step does not supply user authority to commit.

Remaining work includes successor ABI implementation, source CFG and aggregate
lifecycle integration, numerical gates, a clean same-commit full gate, and final
release review. Clean commit creation and human approval require separate user
authority. The Goal remains active.

### CallABI v3 derivation and input validation

Added the v3 logical slot model and semantic-signature derivation:

- `compiler/internal/callabi/linux_x64_v3.go` and adjacent tests;
- `compiler/internal/callabi/linux_x64_v3_json.go` and adjacent tests;
- `compiler/internal/physicalabi/linux_x64_v3.go` and adjacent tests.

`physicalabi/linux_x64.go` now shares its existing release-lane classification
with v3. Its v2 entry point retains its prior behavior. V3 always derives a
contract, including functions with no owner-token lanes. It takes `mem` from
the validated normalized effect set. Explicit FFI import/export linkage rejects
that effect; public Tetra visibility does not imply FFI. Owned signatures require
their complete descriptor pool. No missing pool is replaced with a slice guess.

The physical input order is sret, domain, authority, source values, owner tokens.
Both hidden slots count toward checked physical limits. The per-function digest
binds the frozen section-7 rule digest and all concrete layout fields. Validation
re-derives the contract, so rehashing a malformed pair does not make it valid.
The serialized reader also checks exact field presence and names throughout the
object. It rejects duplicate keys, stale schemas, unknown fields, case aliases,
missing zero-valued fields, malformed numbers and partial output. Object-key
order and whitespace do not affect the decoded contract.

The initial independent Luna Max review found no concrete defect in the bounded
model and signature derivation. It identified missing rule-preimage and raw-JSON
tests. Those boundaries now have implementations and tests. Follow-up review
accepted the rule digest, strict decoder and aggregate semantic test correction.
It identified a bounded allocation-hardening gap before typed JSON decoding.
The reader now bounds arrays, depth and object keys during preflight and checks
each ABI array's own limit before typed decoding. Boundary tests cover exact
limits and one-over rejection; final review of that hardening is pending.

The latest completed package run passed 114 test results across `callabi` and
`physicalabi`, including a real checked-source signature and four fuzz seeds.
A five-second, two-worker decoder fuzz run also passed after the hardening.
All root-owned changed Go files pass the 100-column check. No production
pipeline consumes the new v3 API yet. This is not
evidence for `.t4i`, TOBJ, PLIR, indirect dispatch, cache/LTO, entry bindings or
successor provider execution.

### Aggregate consume test contract correction

The previous canonical Memory gate failure was an outdated positive fixture.
It passed two Island-backed borrowed slices in a `consume Pair`. The current
aggregate consume guard requires owning allocation authority, consistent with
the existing exact-slice rejection tests. The fixture now requires that error.
The guard was not changed. Separate positive tests retain genuinely owned Pair
transfer and borrowed-view propagation through `inout Pair`. A negative sibling
check rejects the left view after its Island is dropped while the right view
remains usable. All three focused test functions pass.

Additional root-owned test file: `compiler/tests/semantics/semantics_drop_test.go`.
The first attempted positive `borrow Pair` copy correctly failed because the
borrow would escape into the output. The positive fixture uses `inout` instead;
no borrow-escape rule was relaxed. These are semantic checks, not proof that
the quarantined aggregate cleanup path can execute in native code.

### Current source digest check

An exact-byte read recomputed the three tagged text leaves in the language API
and 18 in the Kernel/memrt binding document. All 21 match their adjacent SHA-256
tags, including the full-provider literal `7388830e...`. Thus that literal is
self-consistent with its current source preimage. This does not resolve the
document's `PENDING_SHARED_DIGEST_CASCADE` status, missing generated artifacts,
predecessor reports or downstream acceptance. No authority data was rewritten.

Todium checkpoint revision 13 records the new ABI and semantic-test scope.
A subsequent exact-path context request failed with `INSPECT_INTERNAL_FAILURE`.
The required scope inspection still returned the older selected paths; it did
not cover the new ABI files. Direct source inspection and focused test results
remain the evidence for this slice. This tool failure does not complete any
criterion or supply a substitute release verdict.

### Raw prelude and native TLS integration handoff

The raw semantic editor delivered `semantics/memory_raw_v1.go` and its tests,
plus hooks in the agreed semantic files and `model.TypeInfo`. The editor reports
425 semantic package test results and 36 model test results passing. A focused
28-result raw rerun passes after line-length fixes. Independent source review is
active. Imported/external FFI integration and native execution remain gaps.

Root connected the new raw physical-width metadata to V3 signature derivation.
`raw.FreeResult` keeps seven semantic slots for pattern paths but uses six
physical qwords. All four intrinsic signatures derive from the real checked
prelude. Physical derivation rejects missing or inconsistent raw metadata and
unimplemented composite packing instead of using the semantic width as a wire
layout. The focused `physicalabi` run passes with 27 test results. This does not
activate native intrinsic lowering or remove the composite limitation.

The native TLS editor delivered full-word control transitions, control-first
validation, balanced activation rollback and detached-owner cache/drop handling.
It reports four focused TLS tests and 416 test results across unfiltered `memrt`
and `runtimeabi` passing. Independent native review is active, including the
remaining FS-restore failure path that retains ACTIVE state and worker count.
This handoff does not establish the successor route/coordinator lifecycle.

The canonical Memory Core v2 gate used report directory
`.cache/memory-release-01a0708a/evidence/core-phase3-abi-20260905`. Steps 1 through
3 passed, including the compiler integration step that previously failed on the
aggregate fixture. Step 4 then failed to build because a concurrent compiler
edit added a call to undefined `admitCanonicalAggregateReleaseV1` at
`semantics_checker.go:2271`. Exact source search found the call and no definition.
That call is outside this task's edits and was not removed or replaced. The gate
is failed, and its earlier steps are not a stable-source full-gate result.
The Goal remains active.

The missing helper later appeared in
`semantics/canonical_aggregate_admission_v1.go`, confirming concurrent edits
during the gate. The focused optimizer-step retry passed with 50 test results
across its two packages. This cannot convert
the earlier whole-gate failure into a stable-source pass.

The generator-schema audit found no closed per-output JSON schemas for the
seven non-TLS V1-023A projections. Their per-locator task-domain IDs resolve to
`PRODUCT_TASK_DOMAIN_VALIDATOR` with no schema document or fragment. The report
uses the closed evidence-envelope schema. Existing domain validation checks
capture identity, digest, size and canonical JSON, rather than each product
projection's structure. Exact source text preimages can support a pure generator;
accepted product JSON, generated API shape and cascade evidence still need
their contract boundary resolved. No new schema or acceptance field was invented.

Root found and corrected an additional raw source-contract error through the
editor: invalid constant layouts must throw `invalid_layout` before metadata
access, rather than fail semantic checking. The static rejection hook and
helper were removed. A typed `try`/`catch` acceptance test now preserves that
source behavior. The raw editor reports 28 focused and 425 unfiltered semantic
test results passing after the fix. Actual native exception delivery still
requires the missing lowering/provider implementation.

### Independent review corrections in progress

The independent raw review found three semantic gaps: a rejected owner could
escape its originating frame, a borrowed pointer could be passed after its raw
owner was consumed, and an exported FFI function with ordinary types could
declare `uses mem`. The semantic editor owns those corrections and their
regressions. Its earlier passing tests did not cover these paths.

The review also found that raw intrinsics could become ordinary `IRCall`
instructions despite missing native support. Root added a temporary explicit
lowering boundary in `lower/lower_memory_raw_v1.go`, its adjacent tests, and
small hooks in `lower_core.go` and `lower_expressions.go`. It rejects raw
intrinsics before argument emission, raw function signatures and locals,
recursive raw-containing types, and raw function aliases. Ordinary code still
lowers when the unused raw prelude is present. All eight focused lower tests
pass across the default, Linux-x64 and WASI options. Independent review is
pending. This boundary prevents unsupported execution; it does not implement
the raw API or count as release completion.

Physical ABI review found that absent return metadata could bypass the raw
result-width check. V3 now rejects every unresolved nonempty return type and
includes slice elements in packed-raw traversal. Tests cover missing raw and
composite result metadata and stale metadata for every raw type. The focused
physical ABI run passes with 27 test results after these corrections.

The six-package integration run passed 998 test results across `memrt`,
`runtimeabi`, `callabi`, `physicalabi`, `semantics` and `semantics/model`.
That run preceded the later review corrections and lower boundary. It is
bounded intermediate evidence, rather than the final integrated gate.

Independent TLS review verified full-word control ordering and detached-owner
handling and reproduced the 416-result package pass. It found a defensive
rollback gap: if FS restoration fails after ACTIVE publication, normal error
return hides a retained ACTIVE slot and worker count. The registry lock makes
the lifecycle recheck failure unreachable during normal transitions, but its
failure handling still needs a precise contract-compatible regression and
correction. The successful-restoration test does not cover that failure.

A separate editor is preparing a read-only exact-preimage verifier for the
21 tagged Memory source leaves. It will check completeness, identity and
digest composition without inventing product JSON, generated authority data,
accepted envelopes or release evidence. The shared cascade boundary remains
open.

### Review follow-up and bounded concurrency evidence

The complete lower package passed 678 test results after the first raw guard.
Independent review then found missing imported-callee and indirect callable
metadata checks. The lower editor now owns those corrections. A full package
pass did not establish that those untested paths rejected safely.

The raw editor's first correction passed 35 focused, 433 semantic and 36 model
test results. Root then added a failing source regression in
`semantics/memory_raw_v1_review_test.go`: matching `FreeResult.rejected` and
dropping its recovered owner in the same frame succeeds, but passing that
recovered owner to another function also succeeds. The restriction must follow
owner provenance after pattern extraction, rather than only the FreeResult
container type. That correction remains in progress. Borrowed pointer arithmetic
is currently rejected at `core.ptr_add`'s non-borrow parameter; no arithmetic
use-after-free was demonstrated by the rejected positive probe.

The user explicitly approved a dedicated local V2 diagnostic and affected
contract updates for failed FS restoration after ACTIVE publication. The worker
editor added `MEMRT2009 worker_tls_fs_restore_failure`, two native fatal
regressions, and attach/provider digest updates. Root requested one final
hardening: freeze the exact diagnostic bytes in literal golden expectations
and bind them into the attach digest. Ordinary detach OS-error retry remains
unchanged. Successor architecture symbol digests bind a different lifecycle
contract and must not be replaced with the old V2 provider's new digest.

Root added `memrt/linux_x64_v2_remote_churn_linux_amd64_test.go`. It holds four
OS workers active with distinct kernel TIDs and TLS bases. Each worker publishes
an allocation to its neighbor through two monotonic phase barriers per round.
Sizes 17, 513, 4,097 and 32,769 exercise small, medium and direct allocations.
Every allocation is checked for complete usable-byte zeroing, poisoned, checked
by the receiving worker, scrubbed after drop-begin, then remotely finished.
Final cleanup checks zero live and pending counts after trim and successful
shutdown. The harness kills its complete child process group on failure.

The default 64-round check and an explicit 10,000-round run passed. The larger
833,334-round run passed in 55.15 seconds: 3,333,336 allocations and 10,000,008
churn provider calls, excluding setup and final cleanup. Its JSON result is
`.cache/memory-release-01a0708a/evidence/remote-churn-v2-10m.jsonl`.
Independent oracle review is pending. This is an old V2 remote-ring workload;
it does not establish the successor ABI, the separate 20-by-million RSS gate,
performance ratios, source CFG integration or release acceptance.

Todium checkpoint revision 15 retains the active incomplete criteria and these
bounded results. No complete criterion or release verdict was asserted.

The FS-restore diagnostic now has exact literal golden bytes. Its exact stderr
hex encoding is bound into the worker-attach contract. Final old V2 digests are
attach `63814b7f9280cc56ebced2f1f72ecc24da55d35eaf7f83bdb88c1e42e054a79d`
and full provider
`cdd90cb410d16996728d8c55233e08aa44b4f501c3a59cb34c516bb1f3754dce`.
The old V2 closure design now cites that provider digest and records the prior
value as superseded. The successor architecture preimages remain unchanged.

The post-review four-package JSON run passes with 540 test results: memrt 292,
runtimeabi 128, callabi 93 and physicalabi 27. It contains no failures or skips.
Report: `.cache/memory-release-01a0708a/evidence/phase3-native-abi-final.jsonl`.
This run precedes the additional native test-oracle mutations below.

Native oracle review initially alleged that failure cleanup zeroed child status
and used an uninitialized shared pointer. Exact generated jump targets skip
both cleanup and success zeroing on failure. New executable mutations verify
the boundary: pre-mapping parent failure returns 91, child failure returns 93,
and child SIGILL returns 4. All five focused churn test results pass, including
the normal workload. The signal probe disables core dumps only in its own
generated process. These checks do not establish RSS or performance acceptance.

The user also explicitly approved defining the seven missing Memory v1 JSON
formats, documenting them, and implementing generators and validators. This
authorizes the next local contract-generation phase. It does not approve
fabricated predecessor evidence, commits, seals or release publication.
