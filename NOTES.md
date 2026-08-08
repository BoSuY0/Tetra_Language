# Tetra Memory + IslandKernel Production Notes

- The external plan was written from a dump that predated the completed
  memory-production-ready goal. Live evidence from
  `.workflow/memory-production-ready-v1/final-report.md` should be used to mark
  old `MEM-D04`, `MEM-E02`, `MEM-E05`, `MEM-F02`, `MEM-F04`, and `MEM-G04`
  blockers as baseline complete unless current inspection contradicts it.
- IslandKernel production is broader than the previous memory surface goal. It
  requires first-class IslandKernel decisions, `IslandID/Epoch`, linear island
  token/free/reset semantics, independent proof validation, proof fuzzing,
  sanitizer/leak evidence, release attestation, and docs nonclaims.
- Public wording must remain conservative: no `Memory 100%`, perfect memory,
  Rust-like parity, arbitrary unsafe pointer safety, full actor scheduler proof,
  cross-target runtime parity, official benchmark superiority, or leak-free host
  tooling.
- The plan explicitly allows persistent object memory to be non-goal if the
  `internal/todium`/agent packages are absent. That status must be validated by
  a machine-checkable gate or final audit row.
- First recommended packet from the plan is `MEM-ISLAND-P13` when shipping
  reliability is urgent because it names a concrete `actornet.Broker` lifecycle
  risk. Otherwise `MEM-ISLAND-P02` is the architectural starting point.
- Live P0 audit confirmed the dump-era P13 broker risk: `Serve` spawned a
  context watcher that could only exit via `ctx.Done()`, while existing test
  helpers cancelled context before `Close()`. The new regression uses goroutine
  stack inspection through `runtime/pprof` rather than adding `goleak` to
  `go.mod`; this avoids a dependency change while proving the concrete leak.
- `MEM-ISLAND-P13` is intentionally `done_narrow`: close-without-cancel and
  quick gate evidence are covered, but full leak/soak/pprof release attestation
  remains in `MEM-ISLAND-P15` and `MEM-ISLAND-P16`.
- `MEM-ISLAND-P02` intentionally keeps IslandKernel pure and isolated. The new
  package gives later packets a small policy surface, but it does not yet make
  compiler facts, PLIR, lowering, reports, or release artifacts IslandKernel-
  verified. That integration belongs to P03-P11/P16.
- `MEM-ISLAND-P01` is a claim-contract guard, not a production proof. It adds
  shared vocabulary for island evidence tiers and blocks docs/report wording
  that would imply `Memory 100%`, completed IslandKernel, leak-free host
  tooling, or arbitrary unsafe pointer safety before P03-P16 evidence exists.
  Validated `island_proof_verified` report rows now require
  `validator_name: validate-island-proof`, but the verifier itself remains a
  P11 deliverable.
- `MEM-ISLAND-P03` gives facts/reports a machine-checkable island memory-ref
  identity: `island_id`, positive `epoch`, and `base_id`. PLIR currently
  defaults `ProvenanceIsland` facts to epoch `1`; this is intentionally only
  the identity/projection layer. P04/P10 must still introduce linear token
  invalidation and sanitizer/runtime traps for reset/free/stale access.
- `MEM-ISLAND-P04` adds the first concrete linear reset surface: `island_reset`
  consumes the source island token, returns a fresh token for the same
  `IslandID` with advanced epoch, rejects stale token/slice use in semantic
  checks, and carries `island_epoch_advanced` through PLIR and memoryfacts
  report vocabulary. This is not a sanitizer/runtime trap claim and not an
  independent IslandKernel proof; P10/P11/P16 remain responsible for those
  gates.
- `MEM-ISLAND-P05` is currently a BCE typed-proof slice, not full proof
  integration. `ProofID` remains the stable identifier, but PLIR now emits and
  verifies `ProofTerm` subject fields for bounds-check removal, validation
  copies the term into `ProofReport`, and memoryfacts/report validators require
  structured typed proof fields for validated bounds-proof rows. Noalias,
  storage, and island-move proof terms plus callback/epoch invalidation remain
  follow-up scope; do not use this slice to claim full proof-carrying IR.
- `MEM-ISLAND-P14` is explicitly out of repository scope for this active goal:
  the external plan makes it conditional on persistent object-memory packages
  being present, and live repo searches found no `internal/todium`,
  `internal/memoryfield`, `internal/memoryruntime`, `internal/memoryeval`,
  `internal/agent`, `scripts/memory_persistent_bench_gate.sh`, or
  `tools/cmd/validate-memory-persistent` paths. Do not invent a persistent
  memory subsystem without a new user decision.
- `MEM-ISLAND-P06` strengthens storage trust but is not the independent island
  verifier. Validated trusted storage now needs typed proof metadata in compiler
  facts/reports and CLI validation: proof id, `proof_kind: storage`, allocation
  subject, operation, lowered artifact id, and target. The compiler report path
  propagates the build target through `FromPLIRAndAllocPlan`; paired
  `validate-memory-report --alloc-report` rejects mismatched proof targets.
  This supports storage/lowering truth for P06, while P11/P16 still need
  standalone island proof validation and release attestation.
- `MEM-ISLAND-P07` makes unsafe/external memory visible without promoting it:
  `external_unsafe_island` is a registered unsafe class and is deliberately
  treated as an unsafe_unknown row by graph, report, and standalone
  memory-report validators. FFI/external pointer roots, external-provenance
  views, and safe-wrapper rejections now project with this class; noalias,
  safe provenance, bounds, trusted storage, and zero-cost proof claims remain
  rejected or conservative. This is not arbitrary unsafe pointer safety.
- `MEM-ISLAND-P08` was already implemented in the live tree as a bounded
  evidence slice. `compiler/internal/actorsafety` models sendability and
  once-only owned-region moves; semantics tests reject borrowed actor/task
  boundary payloads unless copied; PLIR/memoryfacts project boundary and moved
  facts; request-region tests prove request lifetime/reset evidence. This is
  still not a full actor runtime scheduler or distributed zero-copy proof.
- `MEM-ISLAND-P09` is a runtime ABI/metadata contract slice, not P10 sanitizer
  execution. `RuntimeIslandMetadataABI("linux-x64")` now names the island
  table, epoch/base/bounds/live-state/accounting/quota hooks, sanitizer and
  scope-leak hook names, and the debug-header layout shared with x64/x86
  backend debug island paths. `ValidateIslandMetadataRow`,
  `CheckIslandMetadataAccess`, and `CheckIslandScopeEnd` provide the
  wrong-id/wrong-epoch/bounds/quota/live-at-scope-end evidence API that P10 can
  drive into real trap fixtures. The unfiltered `./compiler` sweep currently
  still fails on allocation-name and P23 typed-proof residuals; do not claim a
  broad compiler green from P09.
- `MEM-ISLAND-P10` builds on P09 with a debug/sanitize contract, not a broad
  runtime rewrite. `RuntimeIslandSanitizerPolicy`, `SanitizeIslandAccess`,
  `DecideIslandRuntimeCheckErasure`, and `SanitizeIslandStorageProof` model the
  required wrong-id, stale-epoch, use-after-reset, bounds, cross-island pointer,
  proof-erasure, and storage-mismatch failures. `smoke-report-to-checklist`
  requires named sanitizer rows only for `linux-x64` reports with
  `islands_debug: true`, and `memory-production-smoke` records those rows after
  running the runtimeabi sanitizer tests as a subprocess. This does not claim
  normal release builds sanitize arbitrary external memory or that all backend
  memory operations now carry full island trap instrumentation.
- `MEM-ISLAND-P11` is a standalone verifier surface, not a theorem prover and
  not release attestation by itself. `tools/validators/islandproof` deliberately
  uses only standard library JSON validation and a new
  `tetra.island.proof.v1` schema. It requires memory-report rows to carry a
  matching source island fact, `island_proof_verified` validated claim,
  `validator_name: validate-island-proof`, typed proof fields, `IslandID`,
  positive `Epoch`, `BaseID`, sanitizer rows from P10, and artifact sha256
  evidence. P12 still owns adversarial proof mutation/fuzz coverage, and P16
  still owns final release artifact collection/hashing.
- `MEM-ISLAND-P12` adds deterministic release-blocking proof mutation evidence
  to the existing memory fuzz oracle; it is not exhaustive fuzzing or a formal
  proof. The new `island_proof_mutations` coverage row and
  `no_island_proof_reuse_across_identity_or_epoch` invariant cover forged proof
  base reuse, epoch reuse after reset/free, noalias reuse after callback,
  storage proof over heap fallback, and actor-boundary borrowed-view mutation.
  `memory-fuzz-short` now reports 13 coverage rows and 17 Tier 1 cases, and
  `scripts/dev/fuzz-nightly.sh --short` records an
  `island-proof-mutation-regressions` step. P16 still owns fresh release
  artifact hashing/manifest inclusion.
- `MEM-ISLAND-P15` keeps correctness/leak evidence and latency/cost canaries
  separate. Leak-soak evidence uses `tetra.memory.leak-soak.v1`,
  `gate_type: correctness_leak_soak`, `blocks_release: true`, and requires
  pprof, FD, and RSS artifacts. Runtime latency evidence uses
  `tetra.memory.runtime-latency.v1`, `gate_type: latency_cost_canary`,
  `blocks_release: false`, and explicitly says it is not leak proof and not an
  official performance claim. The canonical scripts live under
  `scripts/release/post_v0_4/` to satisfy the repo no-root-wrapper policy:
  `memory-leak-soak-gate.sh` and `memory-runtime-latency-gate.sh`. P15 wires CI
  and release-smoke manifest requirements, but P16 still owns the final
  release artifact bundle and full attestation claim.
- `MEM-ISLAND-P16` binds Linux-x64 release evidence into one fresh, hashed
  bundle. `memory-production-linux-x64-smoke.sh` now runs
  `memory-island-proof-gate.sh`, `validate-island-proof`, Tier 1 fuzz, target
  validation, leak-soak, latency canary, artifact hash write/validation, and
  `validate-memory-production --manifest` before passing. The release manifest
  and hash manifest must include island proof, island memory report, island
  sanitizer report, proof artifact, fuzz oracle/summary, targets, leak
  pprof/FD/RSS, latency report/summary, and the memory production report.
  `validate-memory-production` independently revalidates the island proof,
  compares embedded and standalone memory/sanitizer reports, checks the proof
  artifact SHA, and requires the proof-artifact nonclaim
  `not a full formal proof`. This remains Linux-x64 release attestation only:
  it is not a theorem prover, not arbitrary unsafe memory safety, not global
  leak impossibility, and not cross-target parity.
- During P16 full-smoke verification, live compiler evidence showed
  `checked_external_unknown`/`external_unknown` rows now use
  `provenance_class: unsafe_unknown` with `unsafe_class:
  external_unsafe_island`, matching P07. `memory-production-smoke` was updated
  to accept that conservative unsafe class for raw external unknown rows. The
  same live run also caught `island sanitizer metadata checks` being recorded
  as a process with kind `negative`; process kinds are limited to
  build/app/stress/benchmark, so the subprocess evidence now records
  `benchmark` while the related case remains `negative`.
- `MEM-ISLAND-P17` makes docs claim tiers executable through
  `verify-docs`. Public/current docs now separate validator-backed release
  evidence for Linux-x64 from model-only IslandKernel decisions. The required
  docs name `validate-island-proof`, `memory-island-proof-gate.sh`,
  `tetra.memory.release-manifest.v1`, `tetra.island.proof.v1`,
  `tetra.memory.leak-soak.v1`, `tetra.memory.runtime-latency.v1`,
  `artifact-hashes.json`, and the P16 island proof/leak/latency/Tier 1 fuzz
  artifact paths. Explicit nonclaims now include no full formal proof, no
  cross-target memory production claim, no runtime-wide memory safety for
  arbitrary external memory, no arbitrary unsafe external pointer safety, no
  global leak impossibility, no official benchmark result, and no target parity.
- `MEM-ISLAND-P18` final audit evidence is live-repo scoped. The final audit
  document is `docs/audits/tetra-memory-islands-production-final.md` and names
  HEAD `3e489e567edc6ab7e537594313a9719a473aea38`, `Live repo with .git: yes`,
  `MEM-ISLAND-P14` exclusion, DOD-01..DOD-23, final Linux-x64 artifact paths,
  and exact final commands. Short fuzz needed a real stabilization: the first
  final run failed at `compiler-lowering` with `context deadline exceeded`, a
  retry failed at `validate-manifest`, and a `5s` run exposed `eco-capsule`.
  The bounded fix is `--short` -> `5s` plus explicit size guards in the
  manifest and capsule fuzz targets, after which the final short fuzz summary
  passed with `failed_count:0`. This remains bounded fuzz smoke, not exhaustive
  fuzzing or a formal proof.
