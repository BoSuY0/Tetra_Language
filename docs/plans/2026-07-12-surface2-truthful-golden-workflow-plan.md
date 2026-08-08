# Surface 2 Truthful Golden Workflow Implementation Plan

**Goal:** Replace the handcrafted/self-golden producer with a canonical,
permission-separated capture → approve → compare workflow.

**Execution:** Primary agent executes locally in TDD batches; subagents are
forbidden by the user.

## Task 1 — Canonical bundle contract

- **Files:** replace `tools/cmd/surface-golden/main.go`; add focused types or an
  internal package only if the command becomes unwieldy.
- **Approach:** define versioned capture, approval and comparison manifests;
  strict JSON decoding, SHA-256 helpers, root-confined relative paths and
  create-only atomic directory publication.
- **Verification:** focused unit tests in `tools/cmd/surface-golden`.
- **Done when:** malformed manifests, traversal, overwrite and partial publish
  all fail before destination mutation.

## Task 2 — Capture

- **Files:** `tools/cmd/surface-golden/main.go`, `main_test.go`.
- **Approach:** consume canonical FramePacket, HostPacket, frame and provenance;
  verify packet identity/Host hashes/frame SHA; copy exact artifacts into a new
  candidate bundle.
- **Verification:** real canonical fixtures derived from existing CLI
  provenance tests; mutated frame/packet negative tests.
- **Done when:** capture writes no baseline and publishes a hash-bound candidate
  only after every input validates.

## Task 3 — Human approval

- **Files:** same package.
- **Approach:** verify an immutable candidate, require reviewer, approval id and
  expected frame SHA, then create a new baseline bundle. Reject existing output.
- **Verification:** wrong SHA/missing identity/existing baseline preservation.
- **Done when:** no candidate can self-authorize and approval is explicitly
  attributable.

## Task 4 — Read-only compare

- **Files:** same package.
- **Approach:** verify both bundles, compare canonical CPU frame bytes exactly,
  write only a comparison bundle/report, return non-zero on mismatch.
- **Verification:** equal/mismatch cases plus byte-for-byte baseline snapshot
  before and after comparison.
- **Done when:** compare has no baseline write path and reports exact changed
  bytes/max channel delta.

## Task 5 — CLI and truth integration

- **Files:** inspect `cli/cmd/tetra/tetra_commands.go` for the verified Surface
  subcommand integration point; update `tools/validators/surface2truth` producer
  policy only after the bundle verifier exists.
- **Approach:** expose the workflow through canonical `tetra surface` commands
  or keep the tool non-promotable until CLI integration is complete. Trust is a
  validator-owned code decision, never report-owned metadata.
- **Verification:** CLI tests, truth rescan, `--require-promotable` negative
  tests for dirty/missing approval/mutated artifacts.
- **Done when:** zero static blockers still cannot promote without a clean
  commit and a fully verified approved bundle.

## Task 6 — Checkpoint

- **Verification:** affected Go packages, `git diff --check`, workflow JSON,
  `graphify update .`.
- **Done when:** `GOAL.md`, state and W12 evidence distinguish marker-free from
  promotion-eligible and list remaining real target/human gates.

