# Product Orchestration V18 authority repair implementation plan

> Execute with `executing-plans`, `test-driven-development`, and
> `verification-before-completion`. Do not modify frozen V17 bytes.

## Acceptance

1. V18 truthfully blocks V1-003 implementation on V1-000 evidence.
2. V1-011 has exact write authority for every included frozen Surface change.
3. V1-011 replays the frozen snapshot byte-for-byte without importing
   `GOAL.md`.
4. V18 generation, validator, dispatcher, task evidence, and active pointer
   pass integration verification.

## Task 1: Freeze Surface authority

Files:

- create `scripts/release/v1_0/capture-v1-011-surface-authority.py`
- create `tools/scriptstest/release_v10/v1_011_surface_authority_test.py`
- create `docs/contracts/release/v1-011-surface-import-authority.v1.json`

Steps:

1. Write tests for exact snapshot identity, classification, digests,
   deletions, symlink rejection, and GOAL exclusion.
2. Run the focused test and capture RED.
3. Implement deterministic porcelain-v2 parsing and authority rendering.
4. Generate the frozen authority from the exact Surface worktree and rerun
   the focused test to GREEN.

## Task 2: Publish V18 authority

Files:

- create `scripts/release/v1_0/product_orchestration_v18.py`
- create `scripts/release/v1_0/validate-v1-roadmap-v18.py`
- create `tools/scriptstest/release_v10/product_orchestration_v18_successor_test.py`
- generate the V18 contract set and dependency DAG

Steps:

1. Write a successor test asserting the V1-003 edge/read and complete V1-011
   per-path authority.
2. Run it and capture RED.
3. Implement V18 as a digest-pinned successor over V17.
4. Rebuild phase projection, invalidation DAG, coverage, registries, closure,
   and active manifest from the repaired graph/task-I/O.
5. Validate the staged generation before replacing the active pointer.
6. Run focused tests and the standalone V18 validator.

## Task 3: Replay V1-011

Files:

- create `scripts/release/v1_0/replay-v1-011-surface.py`
- create/update `docs/contracts/surface/surface-input-policy.v1.json`
- create/update `.workflow/tetra-v1-integration/surface-input-manifest.json`
- replay included Surface source paths

Steps:

1. Write replay tests for private staging, exact upserts, deletions, protected
   exclusion, and rollback.
2. Run them and capture RED.
3. Implement deterministic policy/manifest projection and exact replay.
4. Validate source snapshot before replay and the clean task worktree after
   replay.
5. Commit the task replay at the frozen base, merge it into the descendant
   integration branch, resolve conflicts without dropping either side, and
   rerun integration tests.
6. Run task evidence through the canonical dispatcher.

## Task 4: Continue canonical DAG

1. Recompute readiness from V18 and verified task receipts.
2. Execute each newly READY local task in scheduler order with TDD.
3. Stop only at a truthful external/capability boundary or after all roadmap
   acceptance criteria pass.
4. Run affected Go/Python suites, full roadmap validators, stable-snapshot
   verification, and `graphify update .`.
