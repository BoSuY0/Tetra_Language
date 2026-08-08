# Tetra Memory + IslandKernel Production Control

## Status Contract

status_file: `PLAN.md`
attempt_log: `ATTEMPTS.md`
durable_notes: `NOTES.md`
workflow_dir: `.workflow/memory-islands-production-v1/`
external_plan: `/home/tetra/Downloads/tetra-memory-islands-production-plan.md`
update_memory_after: every_packet, every_validation_gate, every_blocker
check_control_before: phase_change, strategic_pivot, expensive_step,
release_gate_change

## Human Priorities

primary_priority: production_ready_supported_island_memory_surface
secondary_priority: host_leak_reliability_and_release_attestation
third_priority: claim_honesty_and_conservative_non_goals
fourth_priority: preserve_unrelated_dirty_worktree_changes

## Scope Knobs

allowed_files:
- compiler island/memory packages named by the external plan
- `cli/internal/actornet` host lifecycle files/tests
- memory/island validators, scripts, workflows, and docs named by the plan
- `GOAL.md`
- `PLAN.md`
- `ATTEMPTS.md`
- `NOTES.md`
- `CONTROL.md`
- `.workflow/memory-islands-production-v1/`
- `reports/memory-islands-production/`

protected_files:
- unrelated dirty files not required by the current packet
- previous `.workflow/memory-production-ready-v1/` final evidence, except
  additive cross-links
- generated dumps unless explicitly requested

max_blast_radius: implement the external IslandKernel production plan while
keeping changes tied to explicit `MEM-ISLAND-*` packets and validators.

## Resource Knobs

max_runtime_per_step: none
max_parallel_jobs: repo_default
network_allowed: false_for_normal_work
external_api_allowed: false_for_normal_work
go_cache: persistent `.cache/go-build-memory-islands-*` or
`${XDG_CACHE_HOME:-$HOME/.cache}/tetra-language/go-build-memory-islands-*`

## Decision Gates

require_approval_for:
- destructive_change
- revert_or_delete_unrelated_dirty_file
- dependency_change
- broad target parity claim
- arbitrary unsafe proof claim
- full actor runtime scheduler proof claim
- persistent memory subsystem invention if packages remain absent
- performance/official benchmark/fastest-language claim
- scope_expansion_beyond_external_plan

## Latest Human Nudge

Implement the full plan from
`/home/tetra/Downloads/tetra-memory-islands-production-plan.md` using
goal-forge, goal-loop, and define-goal discipline.

## Latest Batch

latest_completed: `MEM-ISLAND-P18` final production audit evidence stack
latest_evidence: P18 added
`docs/audits/tetra-memory-islands-production-final.md` with DOD-01..DOD-23,
live `.git` and HEAD evidence, `MEM-ISLAND-P14` exclusion, final Linux-x64
artifact paths, exact command evidence, and conservative nonclaims. Final
focused compiler/validator gates, broad package sweep, `scripts/ci/test.sh`,
release smoke, short fuzz, `verify-docs`, and `validate-manifest` passed after
bounded short-fuzz stabilization (`--short` now uses `5s`; manifest/capsule
fuzz targets reject oversized inputs).
next_recommended: final status/diff audit, then mark the active goal complete;
every retained `GOAL.md done_when` item is proven in the final audit evidence.
