# RAM Contract Report Schema

Status: current scoped schema contract.

## Schemas

- `tetra.ram-contract-report.v1` is written as `ram-contract-report.json`.
- `tetra.memory-grade-report.v1` is written as `memory-grade-report.json`.
- `tetra.proof-store-summary.v1` is written as `proof-store-summary.json`.
- `tetra.validation-pipeline-coverage.v1` is written as `validation-pipeline-coverage.json`.
- `tetra.ram-blockers.v1` is written as `heap-blockers.json` and `copy-blockers.json`.
- `fuzz/ram-contract-fuzz-oracle.json` is the deterministic RAM contract fuzz oracle artifact in
  release bundles.

## Validators

- `go run ./tools/cmd/repo validate-ram-contract-report --report ram-contract-report.json`
- `go run ./tools/cmd/repo validate-memory-grade-report --report memory-grade-report.json`
- `go run ./tools/cmd/repo validate-proof-store-summary --report proof-store-summary.json`
- `go run ./tools/cmd/repo validate-validation-pipeline-coverage --report
  validation-pipeline-coverage.json`
- `go run ./tools/cmd/repo validate-heap-blockers --report heap-blockers.json`
- `go run ./tools/cmd/repo validate-copy-blockers --report copy-blockers.json`
- `go run ./tools/cmd/repo validate-ram-contract-fuzz-oracle --report fuzz/ram-contract-fuzz-oracle.json
  --artifact-dir .`
- `go run ./tools/cmd/repo validate-ram-contract-release --report-dir reports/ram-contract-release
  --current-git-head "$(git rev-parse HEAD)"`

## Required Fields

`tetra.ram-contract-report.v1` records `schema_version`, `git_head`, `target`, `generated_by`,
optional `generated_at`, optional `functions`, `rows`, optional `proofs`, `summary`, and
`non_claims`.

Rows record `site_id`, `value_id`, `function`, optional `source_span`, `intent`, `requested_bytes`,
`bounded`, `owner`, `lifetime`, `escape_status`, `placement`, `proof_ids`, `blockers`, optional
`copy_reason`, optional `free_point`, `contract_grade`, `validation_status`, and optional
`source_fact_id`. Rows may also carry optional `domain` metadata as defined in
`docs/spec/memory/memory_domains_vnext.md`. Heap placements require blocker explanations. Copy
intents require `copy_reason`. Trusted validated placements require usable proof IDs.

`summary` records `row_count`, `artifact_grade`, `heap_rows`, `copy_rows`, `unbounded_rows`,
`budget_bytes`, and optional per-domain summaries; it must match the rows exactly.

`tetra.memory-grade-report.v1` records `artifact_grade`, `functions`, `summary`, and `non_claims`.
In a release bundle, its top-level `artifact_grade` and full `summary` must match
`ram-contract-report.json`.

`tetra.proof-store-summary.v1` records proof IDs, kind, subject, stable hash, status, and status
counts. Duplicate proofs, missing proof fields, stale RAM references, rejected references, unknown
references, and a proof that promotes `unsafe_unknown` as trusted evidence are invalid.

`tetra.validation-pipeline-coverage.v1` records release-profile entrypoints. `validated_by_pipeline`
entries require validators and `artifact_path`. Non-exercised release entrypoints require specific
`formal_exemption_with_reason` entries.

`tetra.ram-blockers.v1` is emitted separately for heap and copy blockers. In a release bundle, heap
rows and copy rows are indexed by `site_id` in both directions against `ram-contract-report.json`;
extra blocker rows and missing blocker rows are invalid.

Blocker rows are implementation inputs, not just summaries. Non-empty blocker rows record `file`,
`line`, `symbol`, `source_location_status`, `severity`, `reason`, `suggested_fix`, `evidence_id` or
`proof_id`, and `safe_to_optimize`. Copy blocker rows also record `copy_kind`, `source_value`,
`destination_value`, `bytes_estimate`, and `safety_reason`. If a real source span is not available,
producers must set `source_location_status` to `unavailable`, `generated`, or `internal` rather than
inventing a file or line.

## Nonclaims

The schema records report evidence. It makes no zero heap for all programs claim, no zero-copy for
all programs claim, no full formal proof claim, and no all-target RAM parity claim.
