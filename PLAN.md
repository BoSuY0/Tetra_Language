# Tetra Memory + IslandKernel Production Plan Tracker

External plan: `/home/tetra/Downloads/tetra-memory-islands-production-plan.md`

## Current Strategy

1. Treat current code/tests/validators as authoritative; the external plan's
   dump-era observations must be rechecked against this live worktree.
2. Preserve the completed memory-production baseline from
   `.workflow/memory-production-ready-v1/final-report.md`; do not redo closed
   `MEM-D04`, `MEM-E02`, `MEM-E05`, `MEM-F02`, `MEM-F04`, or `MEM-G04` unless
   current evidence contradicts them.
3. Close P0 blockers first: host broker lifecycle leak, IslandKernel skeleton,
   IslandID/Epoch facts, linear token semantics, independent proof verifier,
   and leak/soak gate.
4. Keep docs conservative until code/test/validator/release evidence exists.

## Packet Matrix

| Packet | Status | Acceptance Evidence |
| --- | --- | --- |
| `MEM-ISLAND-P00` truth audit | done | live inventory, Graphify-first audit, tracker reset, focused core/validator gates |
| `MEM-ISLAND-P01` vocabulary/claim contract | done | island claim vocab, docs overclaim RED/GREEN, report validator island proof gate, real docs/manifest validators |
| `MEM-ISLAND-P02` IslandKernel skeleton | done | `go test ./compiler/internal/islandkernel -count=1`; pure API only, no compiler integration yet |
| `MEM-ISLAND-P03` IslandID/Epoch facts | done | memoryfacts/plir/report schema fields, projection mutation tests, CLI schema guard |
| `MEM-ISLAND-P04` linear IslandToken | done_narrow | `core.island_reset` RED/GREEN, stale token/slice semantics, PLIR epoch advancement, validation/backend/report projection sweeps |
| `MEM-ISLAND-P05` typed proof IR | done_narrow | BCE `ProofTerm` RED/GREEN, PLIR/validation typed proof mismatch rejection, memoryfacts/report typed proof projection, focused P05 gates |
| `MEM-ISLAND-P06` storage/lowering truth | done_narrow | typed storage proof fields, allocplan projection, memory report/CLI target-artifact linkage, compiler linux-x64 emission regression |
| `MEM-ISLAND-P07` ExternalUnsafeIsland quarantine | done_narrow | `external_unsafe_island` vocabulary, graph/report/CLI quarantine rules, FFI/external PLIR projection, unsafe/external focused gates |
| `MEM-ISLAND-P08` actor/task/request island boundaries | done_existing | existing actorsafety/semantics/memoryfacts/request-region gates passed live |
| `MEM-ISLAND-P09` runtime island allocator metadata | done_narrow | runtime island metadata ABI, row/access/scope checks, explicit-island report hooks, backend debug-header offset contract |
| `MEM-ISLAND-P10` debug/sanitize mode | done_narrow | runtimeabi island sanitizer policy/checks, proof/storage mismatch decisions, islands-debug smoke validator rows, memory-production smoke rows |
| `MEM-ISLAND-P11` independent island verifier | done_narrow | `validate-island-proof` CLI, strict `tetra.island.proof.v1` validator, fake-proof negative fixtures, valid generated-like fixture |
| `MEM-ISLAND-P12` adversarial proof fuzzing | done_narrow | island proof mutation blocking cases, Tier 1 oracle rows, short nightly mutation step, validated fuzz artifacts |
| `MEM-ISLAND-P13` host Go leak audit/tests | done_narrow | close-without-cancel RED/GREEN, focused/race actornet gates, quick host leak blocker summary |
| `MEM-ISLAND-P15` benchmarks/CI gates | done_narrow | strict leak/latency gate validator, post-v0.4 gate scripts, PR/nightly CI jobs, release smoke manifest wiring, local gate artifacts |
| `MEM-ISLAND-P16` release gate/artifact attestation | done_narrow | linux-x64 release smoke binds island proof/sanitizer/leak/fuzz/target artifacts and hash manifest |
| `MEM-ISLAND-P17` docs correction | done_narrow | docs/manifest overclaim gates, claim-tier audit, `verify-docs`, `validate-manifest` |
| `MEM-ISLAND-P18` final production audit | done | no unresolved P0/P1, final audit doc, full final gate stack, diff/graph/cache closeout |

## Current Iteration

1. Establish new goal/tracker state for IslandKernel plan. Done: `GOAL.md`,
   `PLAN.md`, `ATTEMPTS.md`, `NOTES.md`, and `CONTROL.md` now describe
   `MEM-ISLAND-P00..P18`; previous memory-production evidence remains anchored
   in `.workflow/memory-production-ready-v1/final-report.md`.
2. Live P0 audit. Done: `compiler/internal/islandkernel`,
   `tools/cmd/validate-island-proof`, and `tools/validators/islandproof` were
   missing then; `go.sum` contains `go.uber.org/goleak` but `go.mod` does not
   require it, so P13 used a local pprof-stack regression without a dependency
   change.
3. First implementation packet. Done narrow: `MEM-ISLAND-P13` fixed
   `Broker.Close()` without context cancellation, added the required regression
   and wired `host leak blocker suite` into quick `test-all`; fresh evidence is
   in `reports/memory-islands-production/test-all-quick-p13-20260608_091350Z/`.
4. `MEM-ISLAND-P02` IslandKernel skeleton. Done: new isolated package exposes
   pure decisions for all section 9.2 questions with table-driven tests; no
   compiler integration or production proof claim yet. Evidence:
   `go test ./compiler/internal/islandkernel -count=1`, focused
   islandkernel/memorymodel run, `git diff --check`, and `graphify update .`
   with `21866 nodes`, `68112 edges`, `1203 communities`.
5. `MEM-ISLAND-P01` claim vocabulary/docs overclaim guard. Done: shared
   vocabulary now registers `island_kernel_model_only`,
   `island_epoch_validated`, `island_sanitize_runtime_checked`, and
   `island_proof_verified`; memory report validation rejects validated island
   proof claims unless `validator_name` is `validate-island-proof`; docs
   validation rejects `Memory 100%`, `IslandKernel complete`, leak-free, and
   arbitrary unsafe pointer-safety wording outside explicit nonclaim context.
   Evidence includes RED/GREEN focused tests, real `verify-docs --manifest`,
   `validate-manifest`, `git diff --check`, and `graphify update .` with
   `21876 nodes`, `68139 edges`, `1198 communities`.
6. `MEM-ISLAND-P03` IslandID/Epoch facts. Done: `Fact`, `ReportRow`, PLIR
   `Fact`, and standalone `validate-memory-report` rows now carry
   `island_id`, `epoch`, and `base_id`; projection rejects `island_id`
   mutation, island-backed rows without positive epoch, and reports that
   rewrite invalidated/stale epoch facts as validated; PLIR island allocation
   facts and `FromPLIRAndAllocPlan` preserve memory-ref identity. Evidence:
   RED/GREEN schema, CLI, PLIR, and PLIR→memoryfacts tests; focused package
   sweep; combined P01-P03 sweep; `git diff --check`; `graphify update .` with
   `21888 nodes`, `68174 edges`, `1189 communities`.
7. `MEM-ISLAND-P04` linear IslandToken/free/reset semantics. Done narrow:
   `core.island_reset` is now a consuming builtin with alias/effects metadata,
   lowering emits `IRIslandReset`, validation treats reset as epoch/lifetime
   invalidation, PLIR records `island_epoch_advanced` and carries reset epoch
   onto later island allocations, and linux/x64 plus wasm build-only backends
   handle the IR instruction. Evidence includes RED/GREEN reset tests,
   memoryfacts vocabulary/projection coverage, focused package sweeps,
   `git diff --check`, and `graphify update .` with `21910 nodes`,
   `68253 edges`, `1202 communities`. P10/P11/P16 still own sanitizer traps,
   independent proof validation, and release attestation.
8. `MEM-ISLAND-P05` typed proof IR. Done narrow: BCE proof IDs now carry
   compiler-owned `ProofTerm` metadata with subject base, index value,
   operation, range, optional island epoch/base, and derivation source; PLIR
   verifier rejects missing/mismatched typed bounds proof terms; validation
   propagates the typed term into `ProofReport`; memoryfacts and
   `validate-memory-report` project and require structured typed proof fields
   for validated bounds-proof rows. Evidence: P05 RED compile/mismatch tests,
   focused package sweeps over PLIR/lower/validation/memoryfacts/report
   validator, compiler report sweep, `git diff --check`, and `graphify update
   .` with `21934 nodes`, `68314 edges`, `1191 communities`. Remaining P05
   broad scope: noalias, storage, and island-move proof terms/invalidation
   rules; continue through P06-P08/P11 rather than claiming full proof IR.
9. `MEM-ISLAND-P14` scope excision. Done: external plan P14 is conditional on
   persistent object memory packages being present; repo-local searches found no
   `internal/todium`, `internal/memoryfield`, `internal/memoryruntime`,
   `internal/memoryeval`, `internal/agent`,
   `scripts/memory_persistent_bench_gate.sh`, or
   `tools/cmd/validate-memory-persistent` paths, and no non-tracker P14
   residues. Keep persistent memory subsystem invention behind the decision
   gate in `CONTROL.md`.
10. `MEM-ISLAND-P06` storage/lowering truth. Done narrow: validated trusted
    storage rows now require typed storage proof metadata linking proof id,
    storage kind, allocation subject, lowering artifact, and proof target;
    standalone memory report validation checks the same fields and paired
    allocation-report validation rejects target mismatches; compiler emission
    produces linux-x64 storage proof rows whose `proof_target` matches the
    allocation report target.
11. `MEM-ISLAND-P07` ExternalUnsafeIsland quarantine. Done narrow:
    `external_unsafe_island` is now a first-class unsafe class in shared
    vocabulary and memory facts; graph/report/standalone memory-report
    validators treat it as unsafe_unknown for safe-provenance promotion,
    noalias, bounds, zero-cost, and trusted-storage rejection; PLIR→memoryfacts
    projection marks FFI/external pointer roots, external-provenance views, and
    wrapper-promotion rejections with the new class while keeping conservative
    claim levels.
12. `MEM-ISLAND-P08` actor/task/request island boundaries. Done existing:
    live audit found `compiler/internal/actorsafety`, semantic actor/task
    boundary diagnostics, PLIR moved facts, memoryfacts boundary rows, typed
    actor transfer coverage, and request-region lifetime/reset evidence already
    present. The P08 plan command passed, as did focused request-region package
    tests for `httprt`, `stdlibrt`, and `jsonrt`.
13. `MEM-ISLAND-P09` runtime island allocator metadata. Done narrow: added
    `RuntimeIslandMetadataABI("linux-x64")` with island table schema, epoch,
    base/bounds, live-state, accounting/quota, sanitizer, scope-leak, and
    debug-header hooks; explicit-island allocation contracts now expose
    island-specific report hooks; metadata row/access/scope-end checks reject
    missing island id, stale epoch, bounds/quota violations, non-live access,
    and live islands at scope end; x64/x86 debug island freed/live-state offset
    now comes from `runtimeabi.IslandDebugHeaderLiveStateOffset`. Evidence:
    P09 RED compile failure on missing ABI/hooks, P09 plan command over
    `runtimeabi`, `compiler`, and `compiler/tests/runtime`, focused
    runtime/backend sweep, touched package sweep, `git diff --check`, and
    `graphify update .` (`16061 nodes`, `39816 edges`, `600 communities`).
    One residual full `./compiler` sweep failure remains unrelated to P09
    (`TestMicroserviceExamplesAndBugLedger` allocation-name row plus P23 typed
    proof term failures). Sanitizer trap fixtures remain P10.
14. `MEM-ISLAND-P10` debug/sanitize runtime mode. Done narrow: added
    `RuntimeIslandSanitizerPolicy`, `SanitizeIslandAccess`,
    `DecideIslandRuntimeCheckErasure`, and `SanitizeIslandStorageProof` so
    debug/sanitize metadata catches wrong island id, stale epoch, bounds,
    use-after-reset, cross-island pointer, proof mismatch, missing proof before
    release erasure, and storage mismatch. `smoke-report-to-checklist` now
    rejects `linux-x64` reports with `islands_debug: true` unless the required
    sanitizer rows ran and trapped with exit `2`; `memory-production-smoke`
    now records those P10 rows after running
    `go test ./compiler/internal/runtimeabi -run IslandSanitizer -count=1`.
    Evidence: P10 RED compile/validator failures, storage mismatch RED,
    memory-production smoke RED, P10 plan command over compiler/cli/smoke
    checklist, touched runtimeabi/smoke package sweep, `git diff --check`, and
    `graphify update .` (`16090 nodes`, `39881 edges`, `591 communities`).
    This remains debug/sanitize evidence only; no normal-mode arbitrary
    external-memory sanitizer or full backend trap lowering claim is made.
15. `MEM-ISLAND-P11` independent island verifier. Done narrow: added
    `tools/validators/islandproof` with strict `tetra.island.proof.v1` JSON
    validation and `tools/cmd/validate-island-proof` CLI. The verifier
    cross-checks memory report rows, source island fact identity, proof id/kind
    and typed proof fields, island id, epoch, base id, sanitizer rows, and
    artifact hashes; negative fixtures reject missing source fact, proof id
    mismatch, island id mismatch, epoch mismatch, fake sanitizer pass, unknown
    fields, and trailing JSON. Evidence: P11 RED compile failure on missing
    API/CLI, P11 GREEN plan command, `git diff --check`, and
    `graphify update .` (`16124 nodes`, `39937 edges`, `585 communities`).
16. `MEM-ISLAND-P12` adversarial proof fuzzing. Done narrow: the memory fuzz
    oracle now records `island_proof_mutations` coverage, invariant
    `no_island_proof_reuse_across_identity_or_epoch`, five release-blocking
    forged-proof cases, and corpus/reducer artifact metadata.
    `memory-fuzz-short` emits 13 coverage rows and 17 Tier 1 cases, while
    `scripts/dev/fuzz-nightly.sh --short` records an
    `island-proof-mutation-regressions` step. Evidence: P12 RED compile/static
    failures on missing island proof mutation constants and nightly step, exact
    P12 plan command passed, short nightly passed at
    `reports/memory-island-fuzz-short/summary.md`, Tier 1 oracle bundle
    validated at `reports/memory-island-fuzz-tier1-p12/`, `git diff --check`
    passed, and `graphify update .` rebuilt `16129 nodes`, `39952 edges`,
    `584 communities`.
17. `MEM-ISLAND-P15` benchmarks/CI gates. Done narrow: added
    `tools/cmd/validate-memory-gates` for strict
    `tetra.memory.leak-soak.v1` and `tetra.memory.runtime-latency.v1` reports,
    canonical post-v0.4 scripts
    `scripts/release/post_v0_4/memory-leak-soak-gate.sh` and
    `scripts/release/post_v0_4/memory-runtime-latency-gate.sh`, CI PR/schedule
    jobs with separate leak-soak and latency artifacts, and release smoke
    manifest/hash requirements for leak pprof/FD/RSS plus latency summary
    artifacts. Evidence: P15 RED failed on missing validator/scripts/workflow;
    focused P15 GREEN command passed; `validate-memory-production` release
    manifest tests passed; both local gate scripts produced fresh reports under
    `reports/memory-islands-production/p15-leak-soak-20260608_130021Z/` and
    `reports/memory-islands-production/p15-runtime-latency-20260608_130027Z/`;
    shell syntax, `git diff --check`, and `graphify update .` passed
    (`16152 nodes`, `40002 edges`, `574 communities`). The latency canary has
    `blocks_release: false` and explicit nonclaims; it is not leak proof or an
    official performance claim.
18. `MEM-ISLAND-P16` release gate/artifact attestation. Done narrow: added
    `scripts/release/post_v0_4/memory-island-proof-gate.sh`, release smoke
    island-proof execution and manifest entries, and
    `validate-memory-production` checks for island proof, embedded memory
    report, standalone sanitizer report, proof artifact hash, leak/pprof/FD/RSS,
    latency, fuzz, target, and `artifact-hashes.json` evidence. Live full smoke
    first exposed stale memory-production smoke assumptions about
    `external_unsafe_island` conservative rows and an invalid process kind for
    island sanitizer metadata; both were fixed and reverified. Evidence: P16 RED
    focused tests failed on missing island proof requirements; focused P16 GREEN
    command passed; standalone island proof gate passed at
    `reports/memory-islands-production/p16-island-proof-20260608-verify1/`;
    full release smoke passed at
    `reports/memory-islands-production/p16-linux-x64-20260608-verify2/`;
    explicit `validate-artifact-hashes`, `validate-island-proof`, and
    `validate-memory-production --manifest` commands passed; shell syntax,
    `git diff --check`, and `graphify update .` passed (`16171 nodes`,
    `40060 edges`, `568 communities`). This is Linux-x64 release attestation,
    not full formal proof or cross-target parity.
19. `MEM-ISLAND-P17` docs correction. Done narrow: added
    `verifyMemoryIslandProductionDocs` to require IslandKernel-specific
    claim-tier evidence in `docs/spec/current_supported_surface.md`,
    `docs/release/post_v0_4_linux_x64_memory_parallel_ui_scope.md`,
    `.github/workflows/release-packages.yml`, and
    `docs/audits/memory-islands-production-claim-tiers.md`. The overclaim
    scanner now rejects full formal proof, cross-target memory production, and
    runtime-wide memory safety claims while preserving explicit nonclaim
    contexts. Docs now describe P16 island proof, leak, latency, Tier 1 fuzz,
    target, manifest, and hash evidence without promoting model-only
    IslandKernel decisions to a broader production compiler surface. Evidence:
    P17 RED real `verify-docs` failure on missing claim-tier artifacts;
    focused P17 docs/manifest test passed; `verify-docs --manifest
    docs/generated/manifest.json` passed; `validate-manifest --manifest
    docs/generated/manifest.json` passed; `git diff --check` passed; and
    `graphify update .` rebuilt `16177 nodes`, `40076 edges`,
    `591 communities`.
20. `MEM-ISLAND-P18` final production audit. Done: added
    `docs/audits/tetra-memory-islands-production-final.md` with DOD-01..DOD-23,
    live `.git`/HEAD evidence, P14 exclusion, Linux-x64 artifact paths, exact
    final commands, and conservative nonclaims. Final focused compiler and
    validator gates, broad package sweep, `scripts/ci/test.sh`, release smoke,
    short fuzz, `verify-docs`, and `validate-manifest` have passed after the
    latest fuzz-gate stabilization. Final `git diff --check`,
    `graphify update .`, cache cleanup, and completion audit also passed.

## Open Decisions

- None for the current batch. `MEM-ISLAND-P14` is outside repository scope under
  the active user objective.
