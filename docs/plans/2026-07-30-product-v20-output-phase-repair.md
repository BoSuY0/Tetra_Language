# Product Orchestration V20 output-phase repair implementation plan

**Goal:** remove the noncausal Native-evidence gate from V1-003 authoring while
preserving the real toolchain lock as an evidence-only input.

**Context:** Product V19 is structurally valid but its V1-003 phase projection
contradicts the current implementation prompt's output-level anti-stall rule.

**Execution:** use `executing-plans` sequentially with RED-to-GREEN tests.

## Task 1 — Establish RED successor tests

- **Files:** add
  `tools/scriptstest/release_v10/product_orchestration_v20_successor_test.py`.
- **Approach:** assert immutable V19 bytes, the exact phase-edge move, the
  evidence-only lock row, unchanged task IDs/cardinality, dynamic-host
  preservation, atomic output closure, and rejection of stale or partial
  generations.
- **Verification:** run the new Python unittest and capture its expected
  failure before production code exists.
- **Done when:** the test fails because V20 renderer/outputs are absent.

## Task 2 — Publish Product Orchestration V20

- **Files:** add
  `scripts/release/v1_0/product_orchestration_v20.py`,
  `scripts/release/v1_0/validate-v1-roadmap-v20.py`, and their versioned
  generated successor family under `docs/contracts/release/`; append the
  dependency appendix and technical decision without editing V19 bytes.
- **Approach:** derive from the validated V19 generation, change only the
  V1-003 lock phase and causal edge, recompute every directly bound registry,
  proof, invalidation, schema-store, closure, source digest, and manifest, then
  publish the active manifest last.
- **Verification:** run the new successor unittest, renderer `--check`,
  standalone V20 validator, predecessor immutability checks, and
  `git diff --check`.
- **Done when:** the full staged generation validates with 140 product tasks,
  six bootstrap tasks, zero phase cycles, and V1-003 implementation locally
  unblocked.

## Task 3 — Implement V1-003 authoring

- **Files:** create `docs/release/v1_0/version_policy_v1.json` and
  `docs/contracts/actors/actor-runtime-profile.v1.json`; update only the
  V1-003-owned fields of
  `docs/contracts/actors/actor-capability-manifest.v1.json`; add or extend the
  real validators/tests selected by the V1-003 task contract.
- **Approach:** derive exact version/RC and Actor resource/delivery values from
  frozen decisions and current workflows. Record expected immutable action and
  image pins without asserting that the evidence-only Native lock exists.
- **Verification:** run V1-003 focused Go tests, `actionlint`, manifest/docs
  integration checks, negative pin/profile cases, and clean dispatcher staging
  against V20.
- **Done when:** all three local outputs are present, validated, staged by the
  canonical dispatcher, and no evidence artifact or toolchain lock is emitted.

## Task 4 — Recompute the complete frontier

- **Files:** current Todium workflow metadata through revision-checked CLI
  operations; no direct state edits.
- **Approach:** record V20 and V1-003 evidence, recompute all local/evidence
  phase candidates, select the earliest repository-local unit, and continue
  the master implementation loop.
- **Verification:** run V20 standalone validation, Todium doctor, protected
  overlay rehash, and `graphify update .`.
- **Done when:** the next local unit is explicit and no external wait blocks a
  disjoint authoring unit.
