# Product Orchestration V18 authority repair design

## Status

Approved on 2026-07-29 by the user's explicit instruction to finish the
versioned successor. V17 remains immutable.

## Problem

Product Orchestration V17 has two authority defects:

1. `V1-003#implementation` reads
   `docs/release/v1_0/toolchain-lock.v2.json`, but the graph and task-I/O do
   not bind that read to `V1-000#evidence`. The scheduler can therefore report
   V1-003 as READY before its real input exists.
2. V1-011 owns only its policy, manifest, and evidence envelope. Its frozen
   Surface snapshot contains hundreds of source writes and deletions which are
   absent from the V1-011 task-I/O authority.

## Direct solution

Publish Product Orchestration V18 as an atomic successor over the exact V17
pointer digest.

- Add a phase predecessor from `V1-000#evidence` to
  `V1-003#implementation`.
- Add an exact V1-003 read row for `toolchain-lock.v2.json`, produced by
  V1-000 and available at evidence.
- Capture the frozen Surface worktree into
  `docs/contracts/release/v1-011-surface-import-authority.v1.json`.
- Classify every dirty Surface path. Exclude only `GOAL.md`. Represent each
  included upsert and deletion as an exact V1-011 `read_write` authority row.
- Bind every upsert to SHA-256, byte size, and file mode. Bind every deletion
  to an absent terminal state.
- Make the V1-011 policy and runtime manifest deterministic projections of the
  frozen authority. Replay exact bytes first into a clean task worktree at the
  frozen Surface commit, create the task commit there, then merge that commit
  into the descendant integration branch with Git's three-way merge.

Imported source paths are not added as V1-011 declared evidence outputs:
the frozen authority, policy, and manifest cryptographically prove replay,
while downstream tasks retain their declared output ownership.

## Classification

- `GOAL.md`: `WORKFLOW_STATE`, excluded.
- `docs/**`: `VERSIONED_DOC`, included.
- paths ending `_test.go`, paths under a `testdata/` component, and
  `benchmarks/**`: `TEST`, included.
- every other dirty path: `SOURCE`, included.

Any unclassified path, symlink, status outside the frozen snapshot, digest
mismatch, or attempt to import `GOAL.md` fails closed.

## Atomicity and rollback

V18 stages all generated authorities, validates the complete generation, and
replaces the active pointer last using the existing journaled V17 transaction
model. Surface replay uses a private stage at the exact frozen base, verifies
all staged bytes, applies deletions and upserts, validates the resulting task
tree, and discards the stage on failure. Integration is a three-way merge from
that task commit so unrelated post-Surface changes are preserved; exact-file
copy directly over a descendant is forbidden.

## Proof

The successor test must first fail without V18, then prove:

- exact predecessor pointer digest;
- unchanged task/bootstrap cardinality and zero cycles;
- the new V1-003 phase edge and lock read;
- bijection between included Surface rows and V1-011 write-authority rows;
- excluded `GOAL.md` has no V1-011 write authority;
- manifest digests match the frozen source and replayed destination;
- the active manifest points only to the validated V18 generation.
