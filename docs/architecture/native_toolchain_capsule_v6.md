# Tetra v1 Native Toolchain Capsule V6

Status: `DECIDED`.

Activation: `USER_DELEGATED_IMPLEMENTABILITY_REPAIR`.

Instance evidence: `false`.

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V6`.

Parent decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V5`.

Parent path: `docs/architecture/native_toolchain_capsule_v5.md`.

Parent SHA-256: `7f229a62964568b65aa10cc4afea969dd30d33d01c84fe0f1ae167e88ac86db3`.

Decision authority: `user-delegated autonomous technical adjudication under
the implementation prompt architecture-reopen rule`.

This is a technical contract, not runtime, G0, build, review, publication or
release evidence.

## 1. Effective composition

V6 incorporates V5 in full and replaces only the terminal Rust symlink-target
schema and semantic rule plus mechanical authority consumers. V5/V4/V3 remain
immutable. The active archive profile token remains exactly
`RUST_1_97_1_SOURCE_V2`; command row 4 argv and row identity do not change.

## 2. Reproducible counterexample

Complete replay of the exact 242,787,896-byte Rust archive finds 148 symlink
rows. Exactly 134 raw targets contain `..`; zero are absolute; zero resolve
outside the stripped root; all 148 resolve to existing members; the targets
are 94 directories and 54 regular files; maximum raw target size is 38 bytes.
For example:

```text
path=src/tools/cargo/credential/cargo-credential-wincred/LICENSE-APACHE
link_target=../../LICENSE-APACHE
resolved=src/tools/cargo/LICENSE-APACHE
```

V3 section 16.3 requires relative in-root links, but the materialized
`rust-tree-entry-row.v1` schema rejects any `../` segment. Thus a manifest for
the selected archive cannot pass its own active schema under V5.

## 3. Alternatives

- Target rewriting is rejected because it changes archive bytes and symlink
  behavior.
- Unchecked relative targets are rejected because they permit root escape.
- Raw target preservation plus contextual in-root resolution is selected.

## 4. Exact symlink rule

For a `SYMLINK` row, `link_target` is the exact raw UTF-8 target, 1 through 240
bytes, contains no NUL, and is not absolute. Let `P` be the row path and `T`
the target. Slash-component lexical resolution of `dirname(P) + T` must never
pop above the stripped root and must produce a canonical member path other
than `.`. That resolved member must exist exactly once and have type
`DIRECTORY` or `REGULAR`; targets resolving to another symlink are forbidden.

The row identity retains the raw `link_target`. The resolved target is a
validation result and is not a new field. Materialization uses the raw target
only after complete-table validation, regular-file fsync, exact collision
checks and parent-inode replay. `openat2` verification of the resolved member
must remain beneath fd 5. Absolute, empty, NUL, escaping, missing, duplicate,
or symlink-chain targets emit `RUST_TREE_INVALID` and trigger empty rollback.

## 5. Schema and authority migration

`rust-tree-entry-row.v1.schema.json` changes only the non-null `link_target`
arm to admit relative contextual targets syntactically: nonempty, at most 240
UTF-8 characters/bytes in the producer, no leading slash and no NUL. The Go
and independent Python parsers enforce the contextual rule above.

The Native registry decision binding, existing row 0/3 accepting/failure
decision IDs, Product Orchestration active authority and evidence roots advance
to V6. Registry command rows, argv profiles, row IDs, ordered rows and
`RUST_1_97_1_SOURCE_V2` remain byte-identical; only the outer registry identity
changes with its decision binding. Row 13 keeps the inherited isolated argv.

## 6. Verification and nonclaims

Required verification includes immutable V5 replay, exact 148/134/0/0 link
inventory, absolute/escape/missing/symlink-chain negatives, real archive
materialization, source-disjoint Python replay, all 323,914 rows and identities,
schema/registry/orchestration replay, race, vet, diff and Graphify checks.

No extraction, G0, capture, compiler build, convergence, review, acceptance,
publication, release, signing, legal, benchmark or performance claim follows
from this decision.

## 7. Change control

Changing raw-target preservation, contextual resolution, target type closure,
profile token, archive bytes, row preimage, command transport, limits or failure
behavior requires a versioned successor and descendant invalidation.
