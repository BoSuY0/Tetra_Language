# v1.0 Security Review Gate

Status: future v1.0 evidence checklist. This checklist is required before
`v1.0.0` signoff, but it is not a claim that the current `v0.4.0` baseline
satisfies the future v1.0 security signoff.

## Scope

Security review covers the release surfaces that can bypass normal safety,
touch host capabilities, or move package trust across boundaries:

- unsafe builtins and scoped `unsafe` usage
- capability tokens and effect declarations
- Eco/Capsule permission and trust metadata
- WASM/WASI/web host boundaries
- privacy, consent, and resource budget decisions

## Required Evidence

Each checked row must fill all evidence fields in the table. Empty cells,
template text, stale report directories, or command names without outcomes do
not close the row.

- **Item:** Unsafe builtins inventory is current
  - **Evidence source:** `docs/spec/runtime/unsafe.md`
  - **Command:** `go run ./tools/cmd/repo verify-docs --manifest docs/generated/manifest.json`
  - **Required evidence fields:** commit, command exit code, docs verifier output, reviewer/date

- **Item:** Capability boundary map is current
  - **Evidence source:** `docs/spec/runtime/capabilities.md`; `docs/spec/runtime/effects_capabilities_privacy_v1.md`
  - **Command:** `go run ./tools/cmd/repo verify-docs --manifest docs/generated/manifest.json`
  - **Required evidence fields:** commit, command exit code, cited docs paths, reviewer/date

- **Item:** Safe/unsafe boundary tests pass
  - **Evidence source:** compiler safety packages
  - **Command:** `go test ./compiler/... -run 'Unsafe|Capability|Effect|MMIO|Mem' -count=1`
  - **Required evidence fields:** commit, command exit code, package summary, failing test names if
    any

- **Item:** Capsule permission failure tests pass
  - **Evidence source:** CLI/tooling tests
  - **Command:** `go test ./cli/... ./tools/... -run 'Eco|Permission|Capsule|Trust' -count=1`
  - **Required evidence fields:** commit, command exit code, package summary, failing test names if
    any

- **Item:** Eco package trust threat model is reviewed
  - **Evidence source:** `docs/spec/policy/eco_publishing_v1.md`
  - **Command:** `go run ./tools/cmd/repo verify-docs --manifest docs/generated/manifest.json`
  - **Required evidence fields:** commit, command exit code, accepted trust boundary decision,
    reviewer/date

- **Item:** WASM/WASI/web host threat model is reviewed
  - **Evidence source:** `docs/backend/wasm_backend_plan.md`; `docs/user/wasm_ui_guide.md`
  - **Command:** `go run ./tools/cmd/repo verify-docs --manifest docs/generated/manifest.json`
  - **Required evidence fields:** commit, command exit code, WASI report path, web UI report path,
    reviewer/date

- **Item:** Privacy/consent/resource-budget release decision is reviewed
  - **Evidence source:** `docs/spec/runtime/effects_capabilities_privacy_v1.md`;
    `docs/spec/flow/v1_scope.md`
  - **Command:** `go test ./compiler/... -run 'Privacy|Consent|Budget|Effect' -count=1`; `go run
    ./tools/internal/repocmd/verify-docs --manifest docs/generated/manifest.json`
  - **Required evidence fields:** commit, both exit codes, resource-budget decision, reviewer/date

- **Item:** Named reviewer signoff validates
  - **Evidence source:** release report directory
  - **Command:** `bash scripts/release/security-review.sh --signoff
    REPORT_DIR/artifacts/security-review.md`
  - **Required evidence fields:** reviewer identity, report directory, commit, command exit code,
    accepted residual risks

- **Item:** Signoff lists release artifact hashes
  - **Evidence source:** `REPORT_DIR/artifacts/security-review.md`
  - **Command:** `bash scripts/release/security-review.sh --signoff
    REPORT_DIR/artifacts/security-review.md`
  - **Required evidence fields:** artifact file name, `sha256:<64 lowercase hex chars>`, command
    exit code

## Known Residual Risks

This table is the minimum summary required for the security, performance, and
fuzz/stress surfaces. A final release can replace `accepted for RC review` only
with a concrete owner decision from the release report.

- **Surface:** Security
  - **Known residual risk:** WASM build-only reports are not host-isolation proof; browser/WASI
    runtime proof must come from dedicated smoke scripts.
  - **Current evidence:** `reports/plan250/backend/web-ui-smoke.json`;
    `reports/plan250/backend/wasi-smoke.json`
  - **Release decision field:** owner/date plus accepted/blocking decision

- **Surface:** Performance
  - **Known residual risk:** Plan250 benchmark snapshot used `-count=1`, not the release-candidate
    `-count=5` threshold run.
  - **Current evidence:** `docs/performance/v1_0_thresholds.md`
  - **Release decision field:** owner/date plus accepted/blocking decision

- **Surface:** Fuzz/stress
  - **Known residual risk:** Short fuzz smoke can miss unstable seeds; crashers must become
    deterministic regression tests before promotion.
  - **Current evidence:** `docs/testing/fuzz_property_stress.md`
  - **Release decision field:** owner/date plus accepted/blocking decision

## Threat Model Notes

Unsafe review must verify that every unsafe-only builtin is documented, remains
inside explicit unsafe syntax, and has the matching `uses` declaration where an
effect is observable.

Capability review must verify that `uses` declarations do not grant tokens by
themselves, that capability tokens are obtained only through the documented
unsafe builtins, and that missing capabilities produce diagnostics or failing
tests.

Effects review must verify that stable `lib/core` module `// Effects:`
metadata matches the compiler-parsed `uses` declarations. The docs verifier
performs this audit and should fail the release if wrapper metadata drifts.

Eco review must verify that local capsule permissions do not escalate through
dependencies, that trust metadata is treated as beta/local evidence rather than
a global trust network, and that post-v1 trust claims remain out of the v1
contract.

WASM/WASI/web review must verify that build-only smoke is not treated as runtime
isolation evidence, that host imports are documented, and that browser/WASI
runner reports are archived before release signoff.

## Closure Rule

Do not check this gate complete until all required evidence commands have been
run in the same branch state and the reviewer signoff file validates in the
release artifact archive.
