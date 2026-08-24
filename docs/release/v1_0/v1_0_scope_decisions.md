# Tetra v1.0.0 Scope Decisions

Status: DECIDED

Decision: A0

Decision scope: full v1; no mandatory Memory, Surface, Actor, compiler,
tooling, target, security, packaging or release requirement is deferred.

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

Independent swarm-review evidence is recorded in
`docs/release/v1_0/technical_decision_ledger.md`. Agent reviews are not human
signatures or external publication authorizations.

Owner: architecture council under the delegated authority above

Reviewer: `/root/p13_docs_manifest_scope` and `/root/p15_feasibility`

Decision date: 2026-07-14

Authority evidence: the active requester fixed the complete v1 scope and
delegated internal technical adjudication for A1 through A12. This record does
not claim a human technical signature, RC publication permission, final
publication permission, legal authorization or access to credentials.

## Release baseline

- Production baseline: linux-x64
- Owner: release coordinator
- Claim boundary: one clean same-commit release evidence bundle is required.

## Surface target decisions

- Surface headless oracle: release evidence target
  - Owner: Surface evidence owner
  - Claim: deterministic oracle only; not an end-user platform.
- Surface linux-x64 real-window: production target
  - Owner: Surface Linux owner
  - Claim: real-window runtime evidence is mandatory.
- Surface wasm32-web browser-canvas: production target
  - Owner: Surface Web owner
  - Claim: browser runtime and canvas evidence are mandatory.
- Surface macOS: unsupported
  - Owner: release scope owner
  - Nonclaim: build evidence cannot promote Surface runtime support.
- Surface Windows: unsupported
  - Owner: release scope owner
  - Nonclaim: build evidence cannot promote Surface runtime support.
- Surface wasm32-wasi UI: unsupported
  - Owner: release scope owner
  - Nonclaim: the WASI runner does not provide Surface UI evidence.

## Compiler target tiers

- Compiler linux-x64: production
  - Owner: compiler/runtime owner
- Compiler macos-x64: build-only
  - Owner: target owner
- Compiler windows-x64: build-only
  - Owner: target owner
- Compiler wasm32-wasi: runner
  - Owner: WASI target owner
- Compiler wasm32-web: runner
  - Owner: Web target owner
- Compiler linux-x86: build-only
  - Owner: Linux target owner
- Compiler linux-x32: build-only
  - Owner: Linux target owner

The words `production`, `build-only`, `runner`, `release evidence target`, and
`unsupported` are the canonical target-tier vocabulary for this decision.

## Mandatory Actor scope

- Linux-x64 native Actor platform: mandatory
- Owner: Actor runtime and release owners
- Actor final report count: 16
- Required verdict:
  `TETRA_V1_NATIVE_ACTOR_PLATFORM_LINUX_X64_PROD_STABLE`

All capability IDs below remain mandatory for v1. Their current `blocked`
manifest status is implementation truth, not permission to remove them:

- `production_multithreaded_scheduler`
- `actor_lifecycle_supervision`
- `supervision_restart_tree`
- `cluster_membership`
- `reconnect_retry_tls_auth`
- `distributed_region_serialization`
- `full_structured_concurrency`
- `production_broker_deployment`
- `native_surface_host`
- `app_grade_text_filesystem_package`
- `flagship_native_reference_app`
- `benchmark_rust_c_parity`
- `runtime_stress_invariants`
- `strict_aggregate_release_gate`

The required final Actor report set is:

- `actor-runtime-integrated.json`
- `actor-scheduler-linux-x64.json`
- `actor-mailbox-memory.json`
- `actor-structured-concurrency.json`
- `actor-supervision.json`
- `actor-cluster-membership.json`
- `actor-distributed-runtime-v2.json`
- `actor-transport-security.json`
- `actor-broker-deployment.json`
- `surface-native-host.json`
- `surface-text-filesystem-app.json`
- `flagship-native-app.json`
- `benchmark-rust-c-parity.json`
- `runtime-stress-invariants.json`
- `artifact-hashes.json`
- `final-readiness.json`

The authoritative machine-readable list remains
`docs/contracts/actors/actor-capability-manifest.v1.json`. This record must
fail docs verification if the manifest and the mandatory list drift.

## Eco scope

- Eco local package lifecycle: required
  - Owner: Eco owner
- Eco distributed network: post-v1
  - Owner: Eco and release scope owners
  - Includes distributed EcoNet, production TetraHub publishing, global trust
    scoring, and proof-carrying capsules.

## Historical scope decisions

Every disputed current/historical scope source has an explicit disposition:

- Historical flow scope: adopt
  - Source: `docs/spec/flow/v1_scope.md`
  - Decision: canonical v1 scope after REL-0.
- Historical root scope duplicate: supersede
  - Source: `docs/spec/v1_scope.md`
  - Decision: migrate live callers, then remove in REL-0.3.
- Historical nested current Surface: adopt
  - Source: `docs/spec/core/current_supported_surface.md`
  - Decision: canonical current-support truth.
- Historical root current Surface duplicate: supersede
  - Source: `docs/spec/current_supported_surface.md`
  - Decision: migrate live callers, then remove in REL-0.3.
- Historical nested security review: adopt
  - Source: `docs/audits/security/security-review.md`
  - Decision: canonical security review path; V1-101 owns its TD-008-bound
    implementation update.
- Historical root security review: supersede
  - Source: `docs/audits/security-review.md`
  - Decision: historical duplicate, not release evidence.
- Historical nested threat model: adopt
  - Source: `docs/audits/security/threat-model.md`
  - Decision: canonical threat-model path; A5 is `DECIDED` by TD-008 and
    V1-101 owns the implementation update.
- Historical root threat model: supersede
  - Source: `docs/audits/threat-model.md`
  - Decision: historical duplicate, not release evidence.
- Historical pre-RC notes: adopt
  - Source: `docs/release-notes/drafts/v1_0_draft.md`
  - Decision: canonical mutable pre-RC notes.
- Historical root draft notes: supersede
  - Source: `docs/release_notes_v1_0_draft.md`
  - Decision: migrate live callers, then remove in REL-0.3.
- Historical final notes: adopt
  - Source: `docs/release-notes/v1_0.md`
  - Decision: final-only notes; they cannot claim release before REL-12.
- Historical distributed Eco claim: post-v1
  - Source: prior roadmaps and experimental Eco documents.
  - Decision: no distributed Eco release claim in v1.

## Forbidden v1 claims before final evidence

- No all-platform Surface or distributed Actor claim.
- No macOS, Windows, or wasm32-wasi Surface UI claim.
- No production claim from build-only, fixture, headless-only, old-commit, or
  dirty-worktree evidence.
- No full Erlang/OTP replacement, exactly-once messaging, distributed
  zero-copy pointers, formal race proof, or general C/Rust superiority claim.
- No `v1.0.0` readiness, RC, final, or published claim before the exact
  roadmap gate and external publication boundary is satisfied.

## Change control

Reducing this scope requires a separate versioned product decision and updated
contracts. Later implementation work may supply evidence for these decisions;
it may not silently rename tiers, remove mandatory rows, or weaken nonclaims.
