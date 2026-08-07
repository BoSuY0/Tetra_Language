# Native Toolchain V4 Rust archive profile design

## Status and authority

This is the bounded implementability repair authorized by section 7 of
`2026-07-20-tetra-v1-single-agent-implementation-prompt.md`. That prompt
delegates autonomous technical adjudication when a reproducible current-byte
counterexample makes the frozen contract impossible; no additional semantics
choice is requested from the user.

Parent authority:

- `docs/architecture/native_toolchain_capsule_v3.md`
- decision `TD-010F-A8-PRODUCT-CAPSULE-V3`
- SHA-256 `91d26921ffe945ed877abb7f44832d2ccd74a8ac5930880de77a445c14351694`

## Reproducible counterexample

The exact selected Rust archive is
`rustc-1.97.1-src.tar.xz`, 242,787,896 bytes, SHA-256
`0ed06fdaffd4722a7702e0b4eebfafc897ab8f513e8e1b247cdd7e5c6df6ded2`.
GNU tar table replay reports 323,914 extractable entries:

- 281,339 regular files;
- 42,427 directories;
- 148 symlinks;
- zero other listed entry types.

V3 section 16.3 assigns every Rust stage to `LARGE_SOURCE_V1`, whose exact
entry cap is 262,144. Consequently the selected archive must fail before any
positive `derive-rust-source-tree` execution. This changes implementability,
not style or fixture plumbing, and therefore satisfies the architecture-reopen
threshold.

## Alternatives

1. Redefine `LARGE_SOURCE_V1` to 524,288 entries. This preserves argv but
   silently widens a historical token for GCC, Linux, QEMU, and every Rust
   stage.
2. Reuse `LIVE_BOOTSTRAP_V1`. This already permits 524,288 entries but mixes
   unrelated source families and doubles the expanded-byte allowance.
3. Introduce `RUST_1_97_1_SOURCE_V1` with an exact 323,914-entry cap while
   retaining path 240 bytes, one-file 2,147,483,648 bytes, and expanded
   34,359,738,368 bytes.

Alternative 3 is selected. It proves the exact source identity with the
smallest bounded attack surface and leaves every historical profile byte and
meaning unchanged.

## V4 contract

`TD-010F-A8-PRODUCT-CAPSULE-V4` is a versioned successor of V3 and overrides
only the terminal Rust 1.97.1 extraction profile and its mechanical consumers.

- New profile token: `RUST_1_97_1_SOURCE_V1`.
- Entry count/cap: exactly 323,914.
- Maximum relative path: 240 bytes.
- Maximum one-file expansion: 2,147,483,648 bytes.
- Maximum aggregate expansion: 34,359,738,368 bytes.
- Supported archive table features, path normalization, forbidden entry
  classes, descriptor confinement, stage0 identity, source digest, and all
  publication/nonclaim boundaries remain unchanged from V3.
- Command row 4 changes only
  `--archive-profile=LARGE_SOURCE_V1` to
  `--archive-profile=RUST_1_97_1_SOURCE_V1`; its row identity is recomputed.
- `RustExtractedTreeManifestV1.entry_count` and `rows` are closed to 323,914
  for this exact terminal source.
- Metadata aggregation and the independent Python replay reject any different
  cardinality, counter tuple, ordered rows digest, or source tree ID.

## Migration and invalidation

V3 files and generation remain immutable history. A Product Orchestration V4
successor preserves all 140 product and six bootstrap task identities, derives
new phase/output/command authority from V3, publishes a new active authority
manifest last, and updates the freeze and technical-decision ledger. No V3
artifact is restamped.

Invalidated local consumers are:

- Native authority pointer/digest;
- command registry row 4 and registry aggregate identities;
- Rust extracted-tree schema constraints;
- row 3 metadata validator;
- row 4 Go extractor;
- row 13 independent Python verifier;
- Product Orchestration source/content registries and generated V4 manifests;
- downstream G0 binding evidence, which does not yet exist and therefore
  remains an explicit nonclaim.

## Failure and verification

The extractor remains fail-closed for traversal, absolute paths, malformed
UTF-8/NFC, duplicates, case-fold collisions, unsupported PAX/GNU records,
devices, FIFOs, sockets, sparse files, xattrs, ACLs, capabilities, setuid,
setgid, oversized members, aggregate overflow, wrong source bytes, or any
entry count other than 323,914.

Success requires:

- a static successor test proving immutable V3 and exact V4 deltas;
- exact archive inventory replay from the pinned bytes;
- Go parser negative fixtures and real-archive extraction;
- source-disjoint Python archive replay over the same archive and candidate
  manifest;
- equality of all 323,914 rows, counters, expanded bytes,
  `ordered_rows_sha256`, and `source_tree_id`;
- schema/registry/orchestration replay, race/vet, diff checks, and Graphify
  update;
- no G0, capability, product acceptance, publication, or release claim until
  their separate evidence gates pass.
