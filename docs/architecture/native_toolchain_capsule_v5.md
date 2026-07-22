# Tetra v1 Native Toolchain Capsule V5

Status: `DECIDED`.

Activation: `USER_DELEGATED_IMPLEMENTABILITY_REPAIR`.

Instance evidence: `false`.

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V5`.

Parent decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V4`.

Parent path: `docs/architecture/native_toolchain_capsule_v4.md`.

Parent SHA-256: `3e299a5c6470e188d7822452f38c123612bb293e0c2857a0839b76bc1fdd935d`.

Decision authority: `user-delegated autonomous technical adjudication under
the implementation prompt architecture-reopen rule`.

This is a technical architecture contract. It is not source-capture, build,
qualification, product-acceptance, publication, signing, legal, licensing,
benchmark, performance, or release evidence.

## 1. Effective composition

V5 incorporates every V4 byte except the terminal Rust collision, root-row,
profile-token, and mechanical-consumer surfaces replaced below. V4 and V3
remain immutable history. Every unlisted invariant, ABI, limit, failure,
identity domain, owner, review gate, lifecycle, publication rule and nonclaim
retains its exact inherited meaning.

## 2. Reproducible implementability counterexample

The selected archive remains 242,787,896 bytes with SHA-256
`0ed06fdaffd4722a7702e0b4eebfafc897ab8f513e8e1b247cdd7e5c6df6ded2`.
A complete Python-standard-library table scan after stripping exactly
`rustc-1.97.1-src/` finds these ten case-fold collision pairs, in encounter
order:

```text
src/tools/rustfmt/tests/source/reorder_modules/ABCD | src/tools/rustfmt/tests/source/reorder_modules/abcd
src/tools/rustfmt/tests/source/reorder_modules/ZYXW | src/tools/rustfmt/tests/source/reorder_modules/zyxw
src/tools/rustfmt/tests/target/reorder_modules/ABCD | src/tools/rustfmt/tests/target/reorder_modules/abcd
src/tools/rustfmt/tests/target/reorder_modules/ZYXW | src/tools/rustfmt/tests/target/reorder_modules/zyxw
vendor/windows-sys-0.61.0/README.md | vendor/windows-sys-0.61.0/readme.md
vendor/windows-link-0.2.0/README.md | vendor/windows-link-0.2.0/readme.md
src/tools/rustfmt/tests/source/reorder_modules/ABCD/mod.rs | src/tools/rustfmt/tests/source/reorder_modules/abcd/mod.rs
src/tools/rustfmt/tests/target/reorder_modules/ABCD/mod.rs | src/tools/rustfmt/tests/target/reorder_modules/abcd/mod.rs
src/tools/rustfmt/tests/source/reorder_modules/ZYXW/mod.rs | src/tools/rustfmt/tests/source/reorder_modules/zyxw/mod.rs
src/tools/rustfmt/tests/target/reorder_modules/ZYXW/mod.rs | src/tools/rustfmt/tests/target/reorder_modules/zyxw/mod.rs
```

The JCS SHA-256 of that ordered array of two-string arrays is
`dbab6c15eb7718bf6900b5b0a64fc322f947f72209bde0248860aa212a3e8a4b`.
V3 section 16.3, inherited by V4, rejects every case-fold collision. Therefore
the exact archive still must fail under V4.

Separately, archive member zero is the directory `rustc-1.97.1-src`. Dropping
that row after root stripping produces 323,913 entries and 42,426 directories;
retaining the original name violates the strip rule. V4 does not define a
row representation satisfying both exact requirements.

## 3. Alternatives and adjudication

| Alternative | Correctness | Security | Semantics | Bounded | Verification | Migration | Maintenance |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| remove case-fold rejection globally | 3 | 1 | 2 | 2 | 3 | 5 | 2 |
| allow arbitrary terminal-Rust case collisions | 4 | 2 | 4 | 2 | 3 | 4 | 3 |
| exact pair allowlist plus `.` root row | 5 | 5 | 5 | 5 | 5 | 4 | 5 |

The exact allowlist is selected. A global change weakens unrelated profiles.
An open terminal exception admits future unreviewed ambiguity. Exact pairs and
destination inode separation close only the observed bytes.

## 4. Exact Rust 1.97.1 source profile V2

The active token is exactly `RUST_1_97_1_SOURCE_V2`. It retains V4's exact
323,914 entries, 240-byte path and symlink-target caps, 2,147,483,648-byte
single-file cap, 34,359,738,368-byte expanded cap, 32-component depth cap,
256-MiB manifest cap, type counts, archive grammar, and source identity.

Paths must be valid UTF-8 and NFC. Raw duplicates and Unicode-normalization
collisions reject. Case-fold collisions reject except when the complete
unordered pair equals one of the ten printed pairs above. The complete
observed allowlist must occur exactly once: missing, duplicate, reversed-extra,
or additional collision pairs reject.

The destination must represent each admitted pair as two distinct exact-name
objects with different `(device,inode)` identities. Case-insensitive aliasing,
wrong-name lookup, inode equality, or parent drift emits `RUST_TREE_INVALID`.

## 5. Root strip and row representation

Exactly one top-level archive directory named `rustc-1.97.1-src` is required.
It maps to the sole row path `.` with type `DIRECTORY`, archive mode 0755, zero
bytes and null identity arms. `.` denotes retained output-tree fd 5 itself and
is never supplied to `mkdirat`, `openat2`, `symlinkat`, `linkat`, rename, or
unlink as a child pathname. Every other member must have the exact prefix
`rustc-1.97.1-src/`, which is stripped once.

The `.` row participates in raw UTF-8 sorting, ordinal assignment,
`ordered_rows_sha256`, counters and `source_tree_id`. This preserves the exact
323,914 total and 42,427 directory count.

## 6. Command, schema and identity override

Command row 4 changes only its final argument to:

```text
--archive-profile=RUST_1_97_1_SOURCE_V2
```

All fds, modes, seals, transport arms, inputs, outputs, schemas and failure
classes remain inherited. The argv-profile ID, command row ID, ordered rows,
registry decision binding and registry ID are recomputed under V5. Row 13
retains its V3 isolated Python argv but requires the V2 candidate profile.

`RustExtractedTreeManifestV1.archive_profile` is exactly the V2 token. Counts,
row schema URI, object domains and preimages remain unchanged. Existing rows 0
and 3 emit V5 accepting/failure authority; the V3 patch-set command ABI remains
unchanged because this successor still overrides only extractor argv.

## 7. Materialization and failure

Both parsers prevalidate the complete table before any accepting output. The
Go producer creates only beneath fd 5 using descriptor-relative operations and
the inherited `openat2` resolution mask. It hashes and fsyncs all regular
files, defers symlinks until the regular closure is complete, verifies exact
case-pair inode separation, fsyncs directories, and emits fd 6 last.

Any parsing, normalization, table, content, materialization, confinement,
case-sensitivity, inode, fsync, manifest or output error emits a bounded V5
`RUST_TREE_INVALID` receipt to fd 7 and scrubs fd 5 back to its required empty
state. No accepting manifest or residual tree may survive failure.

## 8. Migration and invalidation

Migration order is:

1. publish V5 authority, freeze and ledger while preserving V4 bytes;
2. publish Product Orchestration V5 from immutable V4;
3. migrate the extracted-tree schema, registry and existing rows 0/3;
4. implement row 4 and verify the real archive;
5. implement source-disjoint row 13 and compare every row and identity;
6. rerun all invalidated G0, mutation, review, product and release descendants.

No accepted G0 or runtime Native evidence exists, so nothing is translated or
promoted by this migration.

## 9. Required verification and nonclaims

Verification requires immutable V4 replay, exact archive inventory and pair
digest replay, malicious unknown-collision and case-insensitive-destination
negatives, exact `.` row replay, two source-disjoint full parsers, equality of
all 323,914 rows and identities, schema/registry/orchestration replay, race,
vet, diff, Graphify and stable-snapshot checks.

This decision claims no extraction, source capture, compiler build, G0 binding,
host convergence, review, product acceptance, materialization, publication,
release, signing, legal, licensing, vulnerability-currency, benchmark or
performance result.

## 10. Change control

Changing the exact pair set/digest, root-row representation, V2 token, archive
bytes, source identity, grammar, row schema, command transport, limits or
failure behavior requires another versioned successor and full descendant
invalidation. A broader filesystem convenience exception is forbidden.
