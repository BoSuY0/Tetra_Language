# RAM Contract Report Schema

Status: current scoped schema contract.

## Schemas

- `tetra.ram-contract-report.v1` is written as `ram-contract-report.json`.
- `tetra.memory-grade-report.v1` is written as `memory-grade-report.json`.
- `tetra.proof-store-summary.v1` is written as `proof-store-summary.json`.
- `tetra.validation-pipeline-coverage.v1` is written as `validation-pipeline-coverage.json`.
- `tetra.ram-blockers.v1` is written as `heap-blockers.json` and `copy-blockers.json`.
- `ram-contract-fuzz-oracle.json` is the deterministic RAM contract fuzz oracle artifact.

## Validators

- `go run ./tools/cmd/validate-ram-contract-report --report ram-contract-report.json`
- `go run ./tools/cmd/validate-memory-grade-report --report memory-grade-report.json`
- `go run ./tools/cmd/validate-proof-store-summary --report proof-store-summary.json`
- `go run ./tools/cmd/validate-validation-pipeline-coverage --report validation-pipeline-coverage.json`
- `go run ./tools/cmd/validate-heap-blockers --report heap-blockers.json`
- `go run ./tools/cmd/validate-copy-blockers --report copy-blockers.json`
- `go run ./tools/cmd/validate-ram-contract-fuzz-oracle --report ram-contract-fuzz-oracle.json --artifact-dir .`

## RAM Contract Report

`tetra.ram-contract-report.v1` uses `schema_version` with value
`tetra.ram-contract-report.v1`. It also records `git_head`, `target`,
`generated_by`, optional `generated_at`, `functions`, `rows`, `proofs`,
`summary`, and `non_claims`.

Each row has stable IDs and compiler-owned terminology:

- `site_id`, `value_id`, `function`, and optional `source_span`.
- `intent`: `allocation`, `copy`, `intern`, `region_alloc`,
  `heap_fallback`, `copy_eliminated`, `copy_stack_backed`,
  `copy_heap_bounded`, `copy_heap_unbounded`, `copy_required_boundary`,
  `copy_required_mutable_alias`, or `copy_into_no_allocation`.
- `requested_bytes`, `bounded`, `owner`, and `lifetime`.
- `escape_status`: `no_escape`, `escapes_return`, `escapes_call`,
  `actor_crossing`, `task_crossing`, `ffi_crossing`, `browser_crossing`,
  `unsafe_exposure`, or `unknown`.
- `placement`: `eliminated`, `register`, `stack`, `static`, `interned`,
  `island`, `region`, `heap_bounded`, `heap_unbounded`, `external`, or
  `rejected`.
- `proof_ids`, `blockers`, optional `copy_reason`, optional `free_point`,
  `contract_grade`, `validation_status`, and optional `source_fact_id`.

`contract_grade` is one of `M0`, `M1`, `M2`, `M3`, `M4`, `M5`, or `M6`.
The grade is derived from `placement`; contradictory summaries are invalid.
`validation_status` is `validated`, `conservative`, `rejected`, or `unknown`.

Rows with trusted placements (`eliminated`, `register`, `stack`, `static`,
`interned`, `island`, `region`) need usable `proof_ids` when they are marked
`validated`. Heap rows require blocker explanations. Copy rows require
`copy_reason`.

`proofs` records `proof_id`, `kind`, `subject`, `stable_hash`, and `status`.
Proof IDs referenced by rows must be present in `proofs`, and rejected,
unknown, `report_only`, or `unsafe_unknown` proof evidence cannot be promoted as
trusted RAM evidence.

## Related Reports

`tetra.memory-grade-report.v1` records `schema_version`, `git_head`, `target`,
`generated_by`, `artifact_grade`, `functions`, `summary`, and `non_claims`.

`tetra.proof-store-summary.v1` records proof IDs, stable hashes, statuses, and
summary counts. A stale proof hash or a proof that promotes `unsafe_unknown` as
trusted evidence is invalid.

`tetra.validation-pipeline-coverage.v1` records artifact-producing
`entrypoint` rows as `validated_by_pipeline`,
`formal_exemption_with_reason`, `not_artifact_producing`, or
`legacy_untrusted_path_blocked`.

`tetra.ram-blockers.v1` records heap and copy blocker rows. Heap blockers need
`blockers`; copy blockers need `copy_reason`.

## Nonclaims

The schema records report evidence. It is not benchmark evidence, not performance evidence, and not proof completeness evidence. It makes no zero heap for all programs claim, no zero-copy for all programs claim, no full formal proof claim, and no all-target RAM parity claim.
