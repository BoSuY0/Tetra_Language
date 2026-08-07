# P40 — Roadmap plan-authority cycle closure

Status: `DECIDED`

## Decision ID

`P40-PLAN-AUTHORITY-PROJECTION-V1`

## Problem

P39 defines `RoadmapPlanAuthorityV2` from all non-pointer renderer outputs.
It also requires output 03, `InvalidationGraphV2`, to contain that plan digest.
Hashing the final bytes of output 03 would therefore require its digest before
the digest exists. A fixed-point search is neither deterministic nor bounded.

## Current observed state

- P39 lines 259–264 define the plan digest over non-pointer content.
- P39 lines 693–696 place the plan digest in `InvalidationGraphV2`.
- P39 lines 927–954 include every content authority in the final manifest.
- P39 lines 1115–1128 fix outputs 01–13 as content and output 14 as pointer.
- The current renderer still uses an eleven-output V1 manifest and does not
  implement `RoadmapPlanAuthorityV2`.

## Hard constraints

1. Output 14 never participates in its own plan or content preimage.
2. Every plan-semantic byte of outputs 01–13 is covered exactly once.
3. Only the one derived plan field may be projected out.
4. Projection is identical in Go and independent Python implementations.
5. Counts and lengths are checked before allocation.
6. No prior generation byte influences a new plan digest.
7. The final output 03 must reproduce the same projected root.

## Affected modules and contracts

- `docs/contracts/release/v1-roadmap-invalidation-dag.v1.json`
- `docs/contracts/release/v1-authority-manifest.v1.json`
- `docs/contracts/release/v1-roadmap-authority-registry.v1.json`
- `.workflow/tetra-v1-roadmap-ultra-rearchitecture/render_roadmap.py`
- `scripts/release/v1_0/validate-v1-roadmap.py`
- `tools/internal/v1roadmapexec/planroot/`
- `tools/roadmapexec/engine-b/`

## Alternatives and weighted decision matrix

Weights are correctness 30, security 20, machine verification 20, bounded
resources 10, maintainability 10, performance 5 and implementation cost 5.
Scores are 1 through 5; maximum is 500.

| Alternative | C | S | V | B | M | P | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Hash final output 03 directly | 1 | 2 | 1 | 4 | 4 | 5 | 5 | 220 |
| Search for a digest fixed point | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 100 |
| Hash only renderer source inputs | 4 | 4 | 4 | 5 | 5 | 5 | 4 | 425 |
| Project one derived top-level field | 5 | 5 | 5 | 5 | 4 | 5 | 4 | 485 |

## Selected design

The plan digest uses a fixed ordered projection of outputs 01–13. Output 14 is
excluded. Output 03 is parsed with duplicate-key rejection, exactly one
top-level `plan_authority_sha256` member is removed, and the remaining object
is canonicalized with RFC 8785. All other output rows use their exact bytes.

One projected row is:

```text
u32be(path_len) || path_utf8 ||
u64be(projected_len) || SHA256(projected_bytes)
```

Rows occur in the P39 output order. The content root is:

```text
SHA256(
  "tetra-roadmap-plan-content-root-v1\0" ||
  u16be(13) || row_01 || ... || row_13)
```

The plan authority is:

```text
SHA256("tetra-roadmap-plan-authority-v2\0" || content_root32)
```

The renderer inserts that lower-hex digest into output 03, reprojects the final
object and requires identical root and plan digests. It then constructs output
14. No staged or canonical output may contain a provisional digest.

## Exact invariants

1. The row count is exactly 13 and is encoded as `u16be(13)`.
2. Paths are the fixed P39 output paths 01–13 in that exact order.
3. Every path is UTF-8 NFC, repository-relative and length-framed.
4. Output 03 is strict JSON with no duplicate key at any depth.
5. Output 03 has exactly one top-level `plan_authority_sha256` in final bytes.
6. Projection removes only that top-level member.
7. A nested member with the same name is forbidden.
8. Outputs 01, 02 and 04–13 do not carry the computed plan digest.
9. Output 01 carries only static IDs and has no plan, generation, pointer,
   content-root or runtime-receipt value.
10. Reprojection after insertion is byte-for-byte stable.
11. Output 14 is not a projected row.
12. Source inventory excludes all fourteen generated outputs, transaction
    journals, stages, backups, contexts and reports.

## Ownership and lifecycle

The renderer owns initial computation in a private stage. Engine A and Engine B
independently recompute the projection. The generic seal verifier compares the
two verdicts but does not compute a task claim. The generation pointer is built
only after both engines accept the final output 03.

For `plan_generation_u64`:

- no recognized V2 predecessor, or an exact V1-to-V2 migration, starts at `1`;
- a valid V2 predecessor with equal content root and plan digest reuses its
  generation;
- changed projected content uses checked predecessor plus one;
- a corrupt V2 predecessor or overflow fails closed;
- check-only, failed validation and aborted publication consume no generation;
- the one-time V1 predecessor digest is bound by the journal migration row.

## ABI and data layout

The binary preimage uses `u16be`, `u32be` and `u64be` as specified above.
SHA-256 values are 32 raw bytes inside binary preimages and 64 lower-hex bytes
inside JSON. Paths are length-framed UTF-8 bytes, not NUL-delimited strings.

## Failure behavior

Failures emit no canonical replacement and preserve the prior complete
generation. Closed codes are:

- `PLAN_PROJECTION_OUTPUT_SET_MISMATCH`
- `PLAN_PROJECTION_ORDER_MISMATCH`
- `PLAN_PROJECTION_DUPLICATE_KEY`
- `PLAN_PROJECTION_FIELD_MISSING`
- `PLAN_PROJECTION_FIELD_NESTED`
- `PLAN_PROJECTION_REINSERT_MISMATCH`
- `PLAN_PROJECTION_ROOT_MISMATCH`
- `PLAN_SOURCE_INVENTORY_RECURSIVE`
- `PLAN_GENERATION_PREDECESSOR_INVALID`
- `PLAN_GENERATION_OVERFLOW`

## Concurrency and memory ordering

Projection reads immutable staged descriptors. No renderer thread may mutate an
output after its row digest is recorded. Publication remains single-writer and
pointer-last. A concurrent source or staged-output change invalidates the
transaction before the first canonical replacement.

## Resource limits

- projected rows: exactly 13;
- path bytes: at most 4,096 per D14;
- output 03 serialized bytes: at most 16,777,216;
- count and length arithmetic: checked before allocation;
- hashing: streaming with one MiB maximum chunk;
- generation: checked unsigned 64-bit domain.

## Migration path

1. Add closed schemas for registry, proof modules and invalidation DAG.
2. Add Go and independent Python projection implementations.
3. Add projection mutation vectors before renderer integration.
4. Expand the renderer to the fourteen-output ordered set.
5. Recognize the exact current V1 pointer only as a one-time predecessor.
6. Build and validate the first V2 pointer at generation `1`.
7. Reject every later V1 pointer or unrecognized predecessor.

## Compatibility boundary

P40 supersedes only P39 D02 lines 259–264 and supplies the missing generation
rule for D09. P39 D01–D16 otherwise remain in force. V1 authority manifests,
eleven-output journals and full-output03 hashing cannot satisfy V2 evidence.

## Negative tests

- include output 14 in the projection;
- omit, duplicate or reorder one row;
- accept a duplicate JSON key;
- remove a nested or second plan field;
- hash the full output 03;
- insert a wrong final plan digest;
- change one DAG edge while retaining the prior plan digest;
- allow output 01 to carry a derived digest;
- include one generated output in source inventory;
- overflow generation or treat a corrupt V2 pointer as bootstrap.

## Evidence gates

1. Go and Python produce identical vectors for every positive corpus row.
2. Both reject the entire negative corpus with the same closed category.
3. Reprojection equality holds after final field insertion.
4. Output-set equality is exactly paths 01–13.
5. Plan change and nonchange generation tests pass.
6. The staged validator recomputes the plan from copied-root descriptors.
7. Pointer-last recovery preserves either all-old or all-new state.

## Rejected alternatives

Direct hashing is circular. Fixed-point search is unbounded and has no required
solution. A source-only digest can bind deterministic inputs but weakens direct
coverage of generated semantics and makes renderer correctness part of the
identity boundary. The selected projection directly covers final plan bytes
while excluding only the mathematically derived field.

## Residual risks

Independent RFC 8785 implementations may diverge on Unicode or numeric edge
cases. Cross-engine mutation vectors and exact-byte replay are mandatory before
publication. A future second derived field requires a successor decision and a
new plan-authority domain; it cannot be silently projected.

## Decision authority

`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

## Independent reviewer agent IDs

- `/root/workflow_kernel_preflight`
- `/root/execution_contract_architect`

These are internal swarm reviews, not human signatures.

## Source digests

- P39: `0a259068d49fe3972b8580f6d82c42948f04644ee294c6aa3309a39fbac762fa`
- pre-migration renderer snapshot:
  `c5d1abbcbda3ccb0233acac5219afecc7f4eb743dc6e966549dfdcbc9d12fa8b`
- pre-migration validator snapshot:
  `a4d58de15d4601764b5e126c3a7f0ab76daf5cea822538869a8c24f104a00243`
- pre-migration editable graph snapshot:
  `1f3986943e130aa127150b835a063531fe6b98a5c195cd371b3e4bbc76629d41`

## Change-control rule

Changing the domain strings, output order, row framing, projected field,
canonicalization, generation rule or source-inventory exclusion creates a new
plan-authority version and invalidates all V2 plan and runtime evidence.
