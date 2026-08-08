# RAM Contract Compiler Handoff

Release gate: `scripts/release/post_v0_4/ram-contract-linux-x64-smoke.sh`
CI job: `ram-contract-release-readiness-linux`
Package workflow: `ram-contract-linux-x64`

## Handoff Status

Status: scoped local handoff ready for review.

This handoff transfers the RAM Contract Compiler report/gate evidence bundle to
downstream release packaging and review. It is not a clean release-candidate
checkout claim; dirty-state evidence is recorded in
`reports/ram-contract/P12/git-status-short.txt`.

## Required artifacts:

- `ram-contract-report.json`
- `memory-grade-report.json`
- `proof-store-summary.json`
- `validation-pipeline-coverage.json`
- `heap-blockers.json`
- `copy-blockers.json`
- `ram-contract-fuzz-oracle.json`
- `artifact-hashes.json`

## Final Evidence

- Final memory-production report tree:
  `reports/ram-contract/final/memory-production/`
- Final integrated Memory/Islands/Surface report tree:
  `reports/ram-contract/final/integrated/`
- Final artifact hash manifest:
  `reports/ram-contract/final/artifact-hashes.json`
- P12 command logs:
  `reports/ram-contract/P12/`

The final artifact hash manifest uses
`tetra.release-artifact-hashes.v1alpha1` and covers 339 artifacts.

## Operator Notes

Run the release gate with a fresh report directory. The gate runs the compiler
with `--emit-ram-contract-report`, validates the report bundle, runs the RAM
contract fuzz oracle, and validates the artifact hashes. Reusing a non-empty
report directory is rejected so stale reports cannot satisfy the gate.

For package upload, keep RAM artifacts hash-covered and same-commit with the
release bundle. `validate-ram-contract-release` checks the RAM sidecars, hash
manifest, and same-commit `git_head` when a current head is supplied.

## Handoff Boundaries

This handoff gives downstream release packaging a scoped RAM contract evidence
bundle.

Nonclaims:

- no zero heap for all programs claim
- no zero-copy for all programs claim
- no full formal proof claim
- no Memory 100% claim
- no performance claim
- no production object memory claim
- no production persistent memory claim
- no all-target RAM parity claim
