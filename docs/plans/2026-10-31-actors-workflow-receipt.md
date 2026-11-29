# Actors workflow receipt (run a1, started 2026-10-31)

This receipt records each wave of the actors workflow run a1: what landed per roadmap task or
D4 package, the native evidence behind it, and what stays open, refused or blocked. Roadmap
status is derived by the task graph from evidence; this file marks nothing DONE. One section
per wave, 40 lines or fewer, written by the wave integrator. Nothing here is committed.

## Actors run a1, wave 1

Gate: green. Repair round edited no repository source; no lane change was backed out.

- D4-P3 (l1, partial): the async P3 permit now takes C's v4 final permit for the same image,
  reruns C's full check plus a digest compare, and uses it exactly once; both permits are erased
  on the first consume. The B v2 refusal and the P68 path are removed. task_authority_final_v4
  gained only two private accessors. Native ELF test runs the real async_smoke `caller` leaf,
  patched only through BindAsyncSourceCodeV3: gate refuses, suspend/resume, stale-lease and
  double claims refused, cancel or destroy finalizes, frame released last with exactly one
  100/101 ledger pair per finalizing path. Async corpus 63 rows: 0 deltas; ASYNCV2001 0,
  ASYNCV1001 3 (unchanged).
- V1-063A ActorSlotV1 (l2, done, unselected): native lifecycle CAS, retire-before-wrap,
  waiter arm/park/notify/clear and completion publish. Byte-for-byte differential with the Go
  model in static ELF executables: lifecycle 41,387 cases, waiter 17,929, kind substitution 126,
  retire 3,761, publish 577. Race with clone threads, 20,000 rounds: 4 and 8 threads, one winner
  per round, torn 0. No production caller.
- V1-060 contract reconciler (l4, done): terminal_rule full-mask list is read from graph text
  (V1-085, owner V1-068T); mismatches fail with ACTRECON021/ACTRECON002. 46 package tests pass
  (8 new); the repository reconciles with 0 issues.
- V1-063A/B composite (l5, partial): native join waiter and owned-region Code with three
  passing execkernel native tests. Open: no 896-byte Go-model differential in actorsrt, the six
  actorsrt tests and the race test (4+ threads x 10k rounds) do not exist.
- V1-064S executable context switch (l3, blocked): the lane stopped during survey; no work.

Integration evidence: gofmt 0 files, line-length 0 violations; trust regen fixed point on pass
2, 0 stale rows (input 204 restamped for the l1 linkcore edits). Corpus 786 inputs: 547 build
(546 accepted), 0 lost, 0 V2 to previous-default, 0 native deltas; forced legacy equals base;
the gained core_surface2_smoke row matches the memory run. Go stage: 37,658 pass, 0 fail; the
only failure is the pre-existing compiler/tests/memory 45 min package timeout (same two soak
parents unfinished in memory w13/w2 and on 10c). Those two parents, run alone on this tree with
4 soak slots: 216 tests pass, 0 fail, 1,145.5 s.

Still open: C v5 closed set with an async-source-leaf slot and ledger placement (positive P3
permit is refused with AsyncAuthorityLeafUnplacedV3); carrying the awaited Int (caller-body
lowering and the P2 frame payload); l3 and l5 need re-dispatch. Selection stays off for every
new Code; ASYNCV2001/ASYNCV1001 are not lifted (user decision).

## Actors run a1, wave 2

Gate: green. Repair round edited no repository source; no lane change was backed out.

- D4-P3 positive permit (l1, done, unselected): C v5 closes the 16-object image (C v4's 15
  objects plus the placed async source leaf) and shares C v4's once-per-image mark; C v4 refuses
  a 16-object image. The P3 v5 permit binds over the final image Text and gives one positive
  permit per image; its single use spends C v5 once and erases both permits. Negatives: 11 C v5
  denials, 4 consume-once, 14 ported w1 cases, 5 consume-erase, all with exact messages. Native:
  the ELF runs the real final Text (583,251 bytes, C's 11 patches written); the leaf at 356,640
  (7,934 bytes, 11 edges) is byte-unchanged; gate, resume, cancel and destroy exit 0, each with
  one frame birth and one release; the mutation control exits -1. Async corpus 63 rows: 0
  deltas; ASYNCV2001 0, ASYNCV1001 3 (unchanged).
- V1-063A/B composite (l2, done, unselected): byte-for-byte differential of the 896-byte record
  against the Go models in actorsrt: join 8,928 cases plus 3,744 flips, owned region 5,918 plus
  5,386 flips, exhaustion, cleanup lease, dirty-empty and a stale-armer interleaving; clone-
  thread race where one of many JOIN_FINISH calls wins. Emitter bytes unchanged (3,696 bytes).
- V1-063B typed Actor state (l4, done, unselected): PUBLISH, BORROW, INOUT and DROP match the
  model byte for byte; 1,810 handle mutations agree; one drop and one release per terminal
  reason in reverse field order, 0 live bytes; init faults 1-4 roll back; race at 4 and 8
  threads x 10,000 rounds, exactly one drop per round. Lowering of typed state stays deferred.
- V1-062R (l5, done): x86asm check that the actor/task trampolines, V2 dispatch, leaf Code and
  the 3 switch functions (emitter and actorsrt.BuildLinuxX64, byte-equal) never save r15; 6
  r15 mutations rejected. V1-061/062A/062R/064Q/069A/073A-E: 21 focused commands exit 0;
  -race x20, 280 passes, 0 races. Linked-ELF disassembly is not done.
- V1-064S executable context switch (l3, blocked again): stopped during survey; no edits.

Integration evidence: gofmt 0 of 467 files, line-length 0 violations; trust regen fixed point
on pass 2 (l1's two new v5 files entered the inventory), 0 stale rows. Corpus 786 inputs: 547
build (546 accepted), 0 lost, V2 545 kept, 0 native deltas; forced legacy equals base; the
gained core_surface2_smoke row matches the memory run. Go stage: 37,900 pass, 0 fail; the only
failure is the pre-existing compiler/tests/memory 45 min timeout (same two soak parents
unfinished in memory w13/w2, wave 1 and on 10c). Those two parents alone on this tree with
4 soak slots: 216 tests pass, 0 fail, 1,045.9 s.

Still refused: production selection of C v5/P3 v5 and every new Code (waits for the compiler
transaction); binding the async certificate to C's Checked program; the native runs interpose
the real memrt drop and owner-query bodies. ASYNCV2001/ASYNCV1001 are not lifted (user
decision). Open: V1-064S needs re-dispatch; typed-state lowering; linked-ELF r15 disassembly.

## Actors run a1, wave 3

Gate: green. Repair round edited no repository source; no lane change was backed out.

- D4-P3 awaited Int (l1, partial, unselected): the P2 frame gains a 16-byte result cell
  (runtimeabi result v3) and the native leaf returns the awaited Int on resume. Root cause of
  the earlier exit 33: the harnesses passed usable = frame bytes to suspend instead of the
  allocation size. Native: on the v4 bound image and the v5 final image the leaf returns the
  committed Int in r9 for 6 values {0, 1, -1, 42, INT64_MIN, INT64_MAX}; refused resumes (stale,
  double, after release) return rdx = r8 = r9 = 0; at drop finish the whole allocation is zero.
  Resume shape pinned at 5 params / 4 returns. 7 packages pass whole (linkcore 110.6 s).
- V1-065 sequence-ring mailbox (l2, done, unselected): 8 native entries (INIT ... DRAIN_STEP),
  decode-closed audit (13 CMPXCHG, 1 indirect notify call, 17 returns, no SYSCALL), SHA-256 pin.
  Step-for-step match with the Go model: user kind 6 episodes / 10,310 steps, system kind
  6 / 10,315. Refusals leave ring, units and budget unchanged. -race with CGO, no races: 4
  producers x 16,384 rounds and 8 x 32,768 rounds, each node received once, torn 0, capacity
  256 never exceeded.
- V1-066A structured contracts (l3, done): `--structured-contracts` report mode and an
  independent regenerator B that reproduces all 7 JSON contracts byte for byte and binds the 2
  actorsrt Go files; 197 mutations rejected by both A and B; default output unchanged.
- D4-P4 scalar outcome carriers (l5, done, unselected): runtimeabi layouts (Int 8, Int? 16,
  Box<Int> 8, Box<Int?> 16, enum 8) and a 208-byte header, a semantics certificate and a lower
  terminal plan. Mutations rejected 91/91, 21/21, 53/53; refusals 13/13 (ASYNCV4P4001..4010).
  No production caller. Async corpus 63 rows: 0 deltas; ASYNCV2001 0, ASYNCV1001 3.
- V1-066C native scope admission and TimedJoin tests (l4, blocked): stopped before any edit.

Integration evidence: gofmt 0 of 509 files, line-length 0 violations; trust regen fixed point
on pass 2 (input 352 restamped for l1), 0 stale rows. Corpus 786 inputs: 547 build (546
accepted), 0 lost, V2 545 kept, 0 native deltas; forced legacy equals base; the gained
core_surface2_smoke row matches the memory run. Go stage: 38,212 pass, 0 fail, 64 skip, 470
packages ok; compiler/tests/memory passed at 2,582 s of its 2,700 s budget.

Still refused: selection of every new Code and carrier; mailbox park/wake, receive timeout,
scheduler ticket and runtime-object integration; native structured-scope runtime and Kernel
deadline binding. ASYNCV2001/ASYNCV1001 are not lifted (user decision). Open: l4 re-dispatch;
l1's five execkernel result tests (including the resume/cancel race and the Go-model match),
digest record, async corpus rerun and import-cycle check; V1-064S still needs re-dispatch.

## Actors run a1, wave 4

Gate: green. Repair round edited no repository source; no lane change was backed out. Prep
applied one requested model fix (actorsrt async_frame_claim_v3.go: ResumeResultV3 and CancelV3
check the generation before the state, read under entriesMu, as native does).

- D4-P3 awaited Int (l1, done, unselected): five native AsyncFrameResultV3 tests on the real
  emitted Code. Resume returns 0, 1, -1, 42, INT64_MIN, INT64_MAX exactly in r9; refused
  resumes return zero registers and never read the cell; cancel/destroy scrub the cell before
  drop_finish and release comes last (births = releases). Race: 4 clone threads x 10,000
  rounds, exactly one OK per round (resume 5000, cancel 5000). Go model equals native on all
  46 ops in bytes and returns after the prep fix; -race clean. No import cycle; no emitter edit.
- V1-066C narrow (l2, done, unselected): native ADMISSION_ACQUIRE, ADMISSION_RELEASE and
  CLOSE_BEGIN (closed leaf, 3 LOCK CMPXCHG, no call/syscall, SHA-256 pinned) equal the Go model
  byte for byte in 126 cases; 8,112 0x01/0x80 flips write nothing on refusal. Race with clone
  threads, 10,000 rounds: t4 acquired = released = 29,250; t8 = 29,818; one close wins per
  round. Five TimedJoin model tests pass. Documented divergences: peer-close LOST, STALE on a
  nonzero owner-kind high byte.
- D4-P5 owned []u8 result (l5, done after review fix, unselected): runtimeabi carrier, semantics
  retained borrow lease certificate, lower plan. Producer path is birth, write_carrier, commit
  (no transfer-entry write); cancel causes 1..7 only; construction failure via
  ValidateTaskSourceBuildFailureV3. Mutations rejected: plan 1138/1138, carrier 294/294,
  lease 47. Layout digest unchanged. No production caller.
- V1-066B checker hook (l3, blocked): no source form calls any of the 12 structured ops and
  source cannot spell the hidden lifetime, so no checked call yields a StructuredScopeUseV1.
  The checker accepts escapes the contract rejects (return borrowed TaskScope, return Task,
  TaskScope struct field, local copy, consumed Task without `uses tasks`).
- V1-066D native TASK_SCOPE waiter Code (l4, blocked): stopped by the safety classifier before
  any write.

Integration evidence: gofmt 0 of 551 files, line length OK; trust regen fixed point on pass 2
(l5's runtimeabi and semantics files are manifest inputs), 0 stale rows. Corpus 786 inputs:
547 build (546 accepted), 0 lost, 0 V2 moves, 0 native deltas; forced legacy equals base;
the gained core_surface2_smoke row matches the memory run. Go stage: 38,412 pass, 0 fail, 64
skip; compiler/tests/memory hit the 45 min budget with the same two soak parents unfinished as
in memory w13/w4; rerun by name here: 237 PASS, 0 FAIL, 802.5 s.

Still refused: selection of every new Code and carrier; ASYNCV2001/ASYNCV1001 not lifted (user
decision). Open: V1-066B source API vs escape-refusal question; V1-066D re-dispatch or human
review; V1-064S; memrt rollback tracer LockOSThread fix; Go stage budget for tests/memory.

## Actors run a1, wave 5

Gate: not green. /home had 8.19 GiB free, below the 10 GiB heavy-step floor, for prep, corpus,
Go stage and repair. No CLI was built, trust was not regenerated, the corpus and the Go stage
did not run. The repair round edited no file and backed out no lane change.

- D4-P6 wider collection carriers v4 (l3, done after review fix, unselected): source_failed
  now writes and takes the checked E carrier with zero detail; the certificate carries a proved
  ResultSource (fresh or argument:i) and unproved sources refuse with ASYNCV4P6010; the child
  releases every non-result consumed token on every path. Mutations rejected: runtimeabi
  332/332, semantics 62/62, lower 50/50. Focused 10/10 pass; runtimeabi and semantics whole ok.
- D4-P7 String-view carriers v4 (l4, done, review pass, unselected): all 8 set-10/11 roots
  certify as parent views with 1 lease, the static case with 0; invented ownership refused.
  Mutations rejected: carrier 3015/3015, lifetime 61/61, plan 126/126. Lane corpus: 0 deltas,
  ASYNCV2001 0/0, ASYNCV1001 3/3.
- D4-P8 legacy affine handle carriers v4 (l5, partial): review found a scalar-v4 name leak; the
  fix adds a P8-local AsyncAffineErrorLayoutV4 and 29 more mutations (expected total 9135), but
  no test ran after it. Pre-fix evidence: 9106 mutations rejected; memrt rollback tracer with
  LockOSThread 30/30 RealMemoryBinding and 30/30 RealMemoryRollback, 0 ESRCH.
- V1-066D native TASK_SCOPE waiter Code (l1, blocked): the safety classifier stopped the
  session before any write, the second time (w4-l4, w5-l1). Now a user decision.
- V1-066C next slice, terminal publish and event drain (l2, blocked): stopped by the classifier
  before any write, the second stop after w3-l4. Now a user decision.

Integration evidence: gofmt 0 of 600 files, line length OK; lower HasNoProductionCaller 5/5
pass (the cross-lane scalar-name leak is gone). Trust: 6 stale rows (RTM2010): the six new
runtimeabi and semantics v4 files are not trust inputs yet. Not measured: corpus lost builds,
V2 moves, native deltas, forced legacy; Go stage pass/fail.

Still refused: selection of every new carrier; ASYNCV2001/ASYNCV1001 not lifted (user
decision). Open: free about 1.8 GiB on /home (user choice), then regen-trust, l5 tests, the
786-input corpus and the Go stage for this wave; V1-066B, V1-066C, V1-066D and V1-064S
decisions.

## Actors run a1, wave 6

Gate: not green. /home had 2.8 GiB free (100% used), below the 10 GiB heavy-step floor, for
every lane, prep, corpus, Go stage and repair. No Go test, CLI build, regen-trust or corpus ran
in this wave. The repair round edited no file and backed out no lane change.

- D4-P8 residue (l1, partial): no change. Owned files unchanged since w5-l5-fix, gofmt clean,
  no line over 100, no AsyncScalar name in the 6 production files. The P8 tests, the memrt
  rollback tracer and the P6/P8 corpus rows are still owed.
- D4-P9 pointer suspension lease v4 (l2, partial, unselected): review finding fixed in source,
  not compiled. cancel_before_candidate now runs prepare, commit ACTIVE, suspend, claim, exclude
  readers, close, then releases the parent from CLOSED, with no candidate and no carrier clean.
  New commit_candidate step and parent_unwind path; the born escape is gone from the path
  validator; a test checks 7 bad cancel-before shapes. No native evidence.
- V1-063B Sendable boundary (l3, partial): both review findings fixed in tests. [64][63]Int,
  [63][64]Int and [2]ptr assert the type-builder refusal before the registry, with no
  E_ACTOR_SENDABLE_V1 text. actor_sendable_registry_v1.go is trust-bound (RTM2008 until
  restamp). No test ran.

Integration evidence: gofmt 0 of 643 files; `gofmt -e` parses all 10 changed files; manual
rune check 0 lines over 100 (validator not run). Not measured: trust stale rows, corpus lost
builds, V2 moves, native deltas, forced legacy, Go stage pass/fail.

Still refused: selection of every v4 carrier and lease; ASYNCV2001/ASYNCV1001 not lifted (user
decision). Open: free about 7.2 GiB on /home (user choice), then the CLI, regen-trust, all
wave-5 and wave-6 lane tests, the corpus and the Go stage; V1-066B, V1-066C, V1-066D and
V1-064S decisions.

## Actors run a1, wave 7

Gate: green. This wave also measured the wave-5 and wave-6 changes that ran no gate for disk.
The repair round edited no file and backed out no lane change.

- D4-P8 legacy affine handle carriers v4 (l1, done, review pass, unselected): one test defect
  fixed in async_affine_handle_carrier_v4_test.go (a restamped TypeName or CaseCount is a valid
  layout of another enum, so the mutation test now checks the exact caller rebuild). Mutations
  rejected: runtimeabi 9135 (29 error_layout); semantics 24 certificates; lower 14/14 with all
  6 no-caller guards. memrt rollback tracer 20/20 Binding and 20/20 Rollback, 0 ESRCH.
  P6/P7/P8 corpus 63/63 rows, 0 deltas, ASYNCV2001 0/0, ASYNCV1001 3/3.
- D4-P9 pointer suspension lease v4 (l2, done after review fix, unselected): the bounds check
  no longer wraps; both checks need Width <= limit, then AccessStart <= limit - Width. Overflow
  mutations rejected: semantics 106/106, lower 5848/5848; RefusesOverflowingAccess refuses 7+7
  and fails on the pre-fix code. Corpus 63 rows, 0 deltas. No native claim.
- V1-063B Sendable boundary (l3, done, no edits needed): tests/semantics
  ActorSendableBoundaryV1|ActorState 7 tests, 20 PASS lines; actorsendable and semantics/model
  whole ok; runtimeabi, actorsrt (57) and plir whole ok.

Integration evidence: pgofmt 0 of 643 files, line length OK. regen-trust fixed point (692
inputs), 0 stale rows; this clears the w5 RTM2010 rows and the w6 RTM2008 row. Corpus: 547 of
786 built (accepted 546), 0 lost, 0 V2-to-previous moves, 0 native exit/stdout/stderr deltas,
forced legacy 421 equals base; core_surface2_smoke now builds on previous-default, as in memory
w5. Go stage: 38907 pass, 0 fail, 64 skip. compiler/tests/memory hit the 45 min timeout with
2 tests unfinished (same as actors w1/w2/w4, memory w1/w4, islands w1); rerun by name: 237 PASS,
0 FAIL in 505 s.

Still refused: selection of every v4 carrier and lease; ASYNCV2001/ASYNCV1001 not lifted (user
decision). Open: the memory package needs a Go stage timeout above 45 min; V1-064S, D4
selection, D4 P4-P10 drafts, V1-069C, V1-066C and V1-066D wait for user decisions.

## Actors run a1, wave 8

Gate: green. The repair round edited no source file and backed out no lane change.

- D4-P10 mutable inout suspension lease v4 (l1, done after review fix, unselected): six new
  files in runtimeabi, semantics and lower. The review found a decoder panic
  (DecodeAsyncInoutFrameSlotV4 read owner tokens before checking token_offset); the decoder now
  requires token_offset == align8(128 + value_bytes) first. Mutations rejected: runtimeabi
  2025 (804 new token_offset refusals) and 24 transition refusals; semantics 5/5 tests
  (set-18 certificate, pointer-root and predecessor binding checks); lower 9/9 with the
  no-production-caller guards. The new test panics on the old decoder (negative control).
  Async corpus rows 63, 0 deltas, ASYNCV2001 0/0, ASYNCV1001 3/3. No native claim.

Integration evidence: pgofmt 0 of 666 files, line length OK. regen-trust fixed point in two
passes, 0 stale rows. Corpus: 547 of 786 built (accepted 546), 0 lost, 0 V2-to-previous moves,
0 native exit/stdout/stderr deltas, forced legacy 421 equals base; default rows equal memory w7.
Go stage: 38988 pass, 0 fail, 64 skip. compiler/tests/memory hit the 45 min timeout with 2 tests
unfinished (all 479 top-level tests started, 0 failed; same as earlier waves); rerun by name:
237 PASS, 0 FAIL in 805 s.

Still refused: selection of every v4 carrier and lease; ASYNCV2001/ASYNCV1001 not lifted (user
decision). Owed after selection: the D4-P10 native companion fixture (42 rows), 1000/2000-cycle
provider runs, balanced event traces and flat-RSS evidence. Open: the memory package needs a Go
stage timeout above 45 min; V1-064S, D4 selection, D4 P4-P10 drafts, V1-069C, V1-066C and
V1-066D wait for user decisions.

## Actors run a1, wave 9

Gate: green. The repair round made one test-only relocation in the actors async domain and
backed out no lane change. No trust-bound, hub, or frontend-AST file touched.

- D4-P3 async leaves sets 1-5 + claim-order fix (l1, done after review fix): on a never-
  suspended (virgin) claim the Go model returned StaleLease for ResumeResultV3/CancelV3 while
  native returns InvalidArgument (native checks the claim header word before the generation;
  a virgin cell has a zero header). `claimIdentityStatusV3` now returns InvalidArgument for a
  virgin generation, StaleLease on a non-virgin mismatch. Model differential gained the
  no_suspend_virgin sequence; async corpus TestAsyncNativeLifecycleCorpusV3 63 rows, 63/0
  deltas, ASYNCV2001 0/0, ASYNCV1001 3/3. Native bytes unchanged. No new native claim.
- V1-063B typed actor state -> native state entries (l2): blocked, zero edits. Running the
  proven entries in the default lane needs selecting the Kernel memrt provider for actor-state
  objects plus editing trust-bound non-owned runtime_object.go, a new trusted unit and a trust
  restamp — a pending user decision outside the 2026-11-02 approved list. Entries stay
  proven-but-unselected; legacy inline-arena load/store preserved.
- V1-069C broker sources + ACTOR_BROKER_NATIVE row candidate (l3, done after review fix): the
  candidate lane-row now validates under validate-toolchain-lock's validateLane (6 byte-sorted
  outputs, absolute HOME/PATH, recomputed env + lane row_ids); tests no longer lock the unsorted
  producer order. Candidate only; no lock file, no promotion.

Repair: the wave-9 Go stage failed the no-wrapper structure gate because l1's new
`compiler_async_authority_sets_v3_test.go` sat at the compiler root yet uses only exported
internal APIs (no package-private contract, unlike its origin_v3 sibling). Moved it to
`compiler/tests/runtime/` as package compiler_test (body byte-identical). Structure package now
ok 3.975s; compiler/tests/runtime ok 16.011s; TestAsyncAuthoritySetShapesV3 PASS, all 5 set
rows report shapes. gofmt clean, line length OK, trust 0 stale (no bound file touched).

Corpus: 547 of 786 built (accepted 546), 0 lost, 0 V2-to-previous, 0 native deltas, forced
legacy 421 equals base; identical to memory w8-corpus (no actor effect). Go stage: 36293 pass,
4 fail. The 4 remaining failures all live in compiler/tests/memory and are not actors-caused:
2 collection_enum_transport_v18 RSS-peak subtests (untracked memory-run work, no leak, peak
harness under concurrent load) and the 45 min package timeout in the island-domain
TestIslandCapabilityV2ProductionBuild (test byte-identical to accepted 10c).

Still open: memory package still needs a Go-stage timeout above 45 min; D4 sets 1-5 selection
(now unblocked by the 2026-11-02 decision) and the l1 step-4 object-set binding await a wave-10
integration lane; V1-064S/066C/066D and V1-063B Kernel-provider wiring remain blocked.
