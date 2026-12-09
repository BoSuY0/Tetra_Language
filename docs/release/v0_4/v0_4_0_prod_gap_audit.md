# Tetra v0.4.0 Production Gap Audit

Status: final audit for the scoped Linux-x64 `v0.4.0` production objective.

This document does not tag the repository. It records the selected production
claim and the release evidence that closes it.

Machine-readable gap matrix:
`docs/release/v0_4_0_prod_gap_matrix.json`.

Production backlog:
`docs/release/v0_4_0_prod_backlog.md`.

Scope decision files:
`docs/release/v0_4_0_scope_decisions.md` and
`docs/release/v0_4_0_scope_decisions.json`.

Scope decision status: Linux-x64 production scope selected. EcoNet, full v1.0
language guarantees, WASM production runtime targets, Windows, and macOS are
excluded from the scoped `v0.4.0` production claim.

## Objective

Finish Tetra as production-grade `0.4.0` for Linux x64 first, with all selected
behavior implemented as real production behavior and no mock/fake claims.

Concrete completion means:

- `./tetra version` and `./t version` print `v0.4.0`.
- The feature registry has no production-claimed selected feature left as
  `experimental`, `planned`, or `post-v1`.
- `linux-x64` runtime execution is proven by fresh smoke evidence.
- Memory, parallelism, and compiler production cores are proven by executable
  Linux-x64 smoke artifacts and validators.
- Docs no longer market placeholder, metadata-only, build-only, preview, or
  excluded behavior as scoped `v0.4.0` production.
- Production gates prove every promoted feature through implementation, runtime
  execution where applicable, docs verification, security review, artifact
  hashes, and clean worktree.
- Excluded features are named out-of-scope for `v0.4.0`.

## Current Evidence

- **Requirement:** Version is `v0.4.0`
  - **Current evidence:** local version metadata and generated manifest report `v0.4.0`.
  - **Status:** pass

- **Requirement:** Feature registry is `v0.4.0`
  - **Current evidence:** `reports/v0.4.0/features.json` reports `v0.4.0`; selected scoped features
    are current.
  - **Status:** pass

- **Requirement:** Target matrix includes runnable Linux
  - **Current evidence:** `reports/v0.4.0/targets.json` reports `linux-x64` as supported and
    runnable on the current host.
  - **Status:** pass

- **Requirement:** Linux host runtime smoke
  - **Current evidence:** `reports/v0.4.0/linux-host-smoke.json` passes 64/64 cases.
  - **Status:** pass

- **Requirement:** Memory production core
  - **Current evidence:** Canonical gate requires `artifacts/memory-production-linux-x64.json` with
    schema `tetra.memory.production.v1`.
  - **Status:** pass in expanded gate

- **Requirement:** Parallel production core
  - **Current evidence:** Canonical gate requires `artifacts/parallel-production-linux-x64.json`
    with schema `tetra.parallel.production.v1`.
  - **Status:** pass in expanded gate

- **Requirement:** Compiler production core
  - **Current evidence:** Canonical gate requires `artifacts/compiler-production-linux-x64.json`
    with schema `tetra.compiler.production.v1`.
  - **Status:** pass in expanded gate

- **Requirement:** Linux distributed actors
  - **Current evidence:** `reports/v0.4.0/distributed-actors-linux-x64.json`.
  - **Status:** pass

- **Requirement:** Linux native UI runtime
  - **Current evidence:** `reports/v0.4.0/native-ui-linux-x64.json`.
  - **Status:** pass

- **Requirement:** Readiness preflight
  - **Current evidence:** `go run ./tools/cmd/repo validate-v0-4-readiness --expected-version v0.4.0
    --features reports/v0.4.0/features.json --targets reports/v0.4.0/targets.json --manifest
    docs/generated/manifest.json --scope-decisions docs/release/v0_4_0_scope_decisions.json` exits
    0.
  - **Status:** pass

- **Requirement:** Final release gate
  - **Current evidence:** `bash scripts/release/v0_4_0/gate.sh --report-dir
    /tmp/tetra-v0.4.0-final-production-gate --require-clean` validates the expanded scoped gate from
    the clean candidate branch.
  - **Status:** pass for clean candidate gate

- **Requirement:** Security signoff
  - **Current evidence:** `reports/v0.4.0/security-review.md` validates with
    `scripts/release/v0_4_0/security-review.sh`.
  - **Status:** pass

- **Requirement:** Worktree can be tagged
  - **Current evidence:** The final gate runs with `--require-clean` and writes a release-state
    artifact with `git.clean: true`.
  - **Status:** pass for clean candidate gate

## Selected Production Surface

- **Feature/target:** `language.callable-level1`
  - **Status:** selected/current

- **Feature/target:** `language.callable-level2`
  - **Status:** selected/current

- **Feature/target:** `language.full-first-class-callables`
  - **Status:** selected/current

- **Feature/target:** `language.lifetime-ssa`
  - **Status:** selected/current

- **Feature/target:** `memory.production-core`
  - **Status:** selected; canonical gate evidence required

- **Feature/target:** `parallel.production-core`
  - **Status:** selected; canonical gate evidence required

- **Feature/target:** `compiler.production-core`
  - **Status:** selected; canonical gate evidence required

- **Feature/target:** `stdlib.experimental-mirrors`
  - **Status:** selected/current

- **Feature/target:** `ui.metadata-v1`
  - **Status:** selected/current

- **Feature/target:** `actors.distributed-runtime`
  - **Status:** selected/current for Linux-x64

- **Feature/target:** `ui.native-runtime`
  - **Status:** selected/current for Linux-x64

- **Feature/target:** `linux-x64`
  - **Status:** selected/supported/runnable

## Excluded From v0.4.0 Production

- `eco.distributed-network`
- `language.full-v1-guarantees`
- `wasm.runtime-execution`
- `windows-x64`
- `macos-x64`
- `wasm32-wasi`
- `wasm32-web`

These may exist as future, supported, experimental, or non-production surfaces,
but they are not part of the scoped `v0.4.0` production claim.

## Current Conclusion

The old all-platform/all-feature objective is no longer the release contract.
The active contract is Linux-x64 production without EcoNet. The scoped
readiness, runtime/security evidence, memory production, parallel production,
compiler production, artifact hashes, and clean release-state evidence are all
required by the expanded canonical gate.
