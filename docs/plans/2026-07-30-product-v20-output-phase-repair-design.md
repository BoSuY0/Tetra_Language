# Product Orchestration V20 output-phase repair

## Authority

This design applies section 4 of the current-byte implementation prompt at
`/home/tetra/Desktop/Projects/Tetra_Language/docs/plans/2026-07-20-tetra-v1-single-agent-implementation-prompt.md`,
SHA-256
`04ebde14c9eb4f227501345faeb3b826e176408d8d80b4395283d92e14e08619`.
The prompt explicitly authorizes the minimum versioned repair of a noncausal
evidence-to-authoring edge.

## Observed defect

Product V19 makes `V1-003#implementation` depend on
`V1-000#evidence` because `docs/release/v1_0/toolchain-lock.v2.json` is marked
as an implementation-consumed input. That lock contains real source,
qualification, capsule, and lane identities and therefore cannot exist before
genuine Native qualification.

The repository-local V1-003 outputs are version policy, Actor runtime profile,
and Actor capability-manifest authoring. Their source authorities are the
frozen decisions, current workflows, and existing Actor manifest. The
toolchain lock is required to verify the authored pins, not to author those
three local documents.

## Considered approaches

1. Keep V19 and wait for Native evidence. Rejected: it attaches external
   qualification to unrelated repository-local authoring.
2. Create a synthetic or static `toolchain-lock.v2.json`. Rejected: the schema
   binds real source, qualification, capsule, and lane identities; a synthetic
   instance would fabricate evidence.
3. Move the existing lock read and causal predecessor from V1-003
   implementation to V1-003 evidence. Selected: it preserves the lock schema
   and all external gates while reopening only the local authoring phase.

## V20 contract

- Product V19 and every earlier authority remain byte-immutable.
- Publish a Product Orchestration V20 successor and advance its active manifest
  last.
- Remove only
  `V1-000#evidence -> V1-003#implementation`.
- Add `V1-000#evidence -> V1-003#evidence`.
- Keep `docs/release/v1_0/toolchain-lock.v2.json` producer-owned by V1-000,
  with both availability and consumption in the evidence phase.
- Keep V1-003 implementation capability-free and network-free.
- Preserve all 140 product IDs, six bootstrap IDs, public semantics, proof
  identities, local-output ownership, V19 dynamic-host bindings, and external
  evidence nonclaims.

## Failure behavior

The successor validator rejects a changed V19 digest, missing or duplicate
phase edges, implementation-time toolchain-lock consumption, any synthetic
lock instance, task cardinality drift, phase cycles, stale V19 path references,
or a partially published generation. Publication uses private staging,
rollback on failure, and active-pointer-last replacement.

## Verification

RED tests prove V19 currently contains the bad edge. GREEN tests prove V20
moves only the causal lock edge to evidence, retains V19 byte identities, keeps
V1-003 implementation capability-free, validates all successor members, and
exposes `V1-003#implementation` as the next repository-local unit.
