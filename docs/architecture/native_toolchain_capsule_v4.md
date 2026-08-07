# Tetra v1 Native Toolchain Capsule V4

Status: `DECIDED`.

Activation: `USER_DELEGATED_IMPLEMENTABILITY_REPAIR`.

Instance evidence: `false`.

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V4`.

Parent decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V3`.

Parent path: `docs/architecture/native_toolchain_capsule_v3.md`.

Parent SHA-256: `91d26921ffe945ed877abb7f44832d2ccd74a8ac5930880de77a445c14351694`.

Decision authority: `user-delegated autonomous technical adjudication under
the implementation prompt architecture-reopen rule`.

This is a technical architecture contract. It is not source-capture, build,
qualification, product-acceptance, publication, signing, legal, licensing,
benchmark, performance, or release evidence.

## 1. Effective composition

V4 incorporates every V3 byte and P339/P362 override except the exact
terminal Rust 1.97.1 archive-profile surfaces replaced in sections 4 through
8 below. V3 remains immutable history. An unlisted V3 invariant, ABI, identity
domain, failure, owner, lifecycle, command, schema, limit, review gate,
publication rule, or nonclaim remains authoritative without reinterpretation.

## 2. Reproducible implementability counterexample

The selected source remains exact:

```text
source_id=SL-RUST-1_97_1
archive_bytes=242787896
archive_sha256=0ed06fdaffd4722a7702e0b4eebfafc897ab8f513e8e1b247cdd7e5c6df6ded2
path_list_sha256=a0e326ac8fb1bc5aefa7748c0dcb86b1bbb76fff72d007d5f66d6c155c63c02b
entry_count=323914
regular_count=281339
directory_count=42427
symlink_count=148
hardlink_group_count=0
```

The path-list digest is SHA-256 over the LF-delimited member names emitted in
archive order by a complete table replay of those exact bytes. The type counts
come from the same complete table, not sampling. Their sum is 323914.

V3 section 16.3 assigns every Rust stage to `LARGE_SOURCE_V1`, whose exact
entry cap is 262144. The selected terminal archive exceeds that cap by 61770.
Therefore every conforming V3 extractor must emit `RUST_TREE_INVALID` before
producing a positive terminal tree. This is a current-byte implementability
counterexample and reopens only the bound and mechanical consumers below.

## 3. Alternatives and adjudication

The inherited priority order is correctness, security, full-v1 semantics,
single ownership, bounded failure, ABI/migration, machine verification,
performance, maintainability, and cost. Scores are 1 through 5.

| Alternative | Correctness | Security | Semantics | Ownership | Bounded | Migration | Verification | Performance | Maintenance | Cost |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| redefine `LARGE_SOURCE_V1` to 524288 | 4 | 3 | 4 | 4 | 4 | 5 | 4 | 4 | 3 | 5 |
| reuse `LIVE_BOOTSTRAP_V1` | 3 | 2 | 3 | 2 | 4 | 4 | 3 | 3 | 2 | 4 |
| exact terminal-Rust profile | 5 | 5 | 5 | 5 | 5 | 4 | 5 | 4 | 5 | 3 |

The exact terminal-Rust profile is selected. Redefining an old token would
silently widen GCC, Linux, QEMU, and historical Rust consumers. Reusing the
live-bootstrap token would mix source families and double the aggregate
expansion allowance. A source-specific token closes the observed archive with
the smallest attack surface and a forward-only ABI migration.

## 4. Exact Rust 1.97.1 archive profile

The new token is exactly:

```text
profile=RUST_1_97_1_SOURCE_V1
entry_cap=323914
path_bytes=240
one_file_bytes=2147483648
expanded_bytes=34359738368
```

For `SL-RUST-1_97_1`, `entry_count` is exactly the cap, not merely at most the
cap. All entries remain subject to V3 section 16.3 compression, table,
normalization, collision, type, metadata, descriptor-confinement, materialize,
fsync, and replay rules. `LARGE_SOURCE_V1`, `LIVE_BOOTSTRAP_V1`, and every
other V3 profile retain their exact historical meanings and consumers.

## 5. Command ABI override

V4 replaces only command row 4's archive-profile argument. Its exact argv is:

```text
tools/cmd/derive-rust-source-tree
--source-row-fd=3
--archive-fd=4
--output-tree-fd=5
--manifest-fd=6
--receipt-fd=7
--expected-source-id=SL-RUST-1_97_1
--expected-root=rustc-1.97.1-src
--archive-profile=RUST_1_97_1_SOURCE_V1
```

Every fd, access mode, seal, cwd, environment, mount mirror, input, output,
transport arm, schema role, and failure membership remains byte-semantically
equal to V3. The expanded row and its `row_id`, registry aggregates, registry
decision binding, and registry identity are recomputed under V4. No V3 row or
registry instance is restamped.

Row 13 keeps its V3 isolated Python argv. Its candidate-manifest validation is
overridden to require the V4 profile token and exact cardinality before its
source-disjoint archive replay can report equality.

## 6. Schema and identity override

`RustExtractedTreeManifestV1` retains its V3 fields, schema URI, identity
domain, universal preimage, row type, and ordering. For the terminal Rust
object only:

```text
root_name=rustc-1.97.1-src
archive_profile=RUST_1_97_1_SOURCE_V1
entry_count=323914
rows.minItems=323914
rows.maxItems=323914
regular_count=281339
directory_count=42427
symlink_count=148
hardlink_group_count=0
```

`expanded_bytes`, every member digest, `ordered_rows_sha256`, `stage0_row`,
and `source_tree_id` remain observed outputs recomputed from all entries.
Neither this decision nor a generated fixture invents their values.

The metadata producer accepts only a complete source tree satisfying this
exact profile and count tuple. Its independent replay input must reproduce all
323914 rows, counters, ordered digest, stage0 row, and source tree ID. A smaller
synthetic fixture may test internal helpers but is never an accepting command
instance, G0 binding, or evidence artifact.

## 7. Limits and failure behavior

Parsing remains finite. Each parser admits at most 323914 member rows, a
256-MiB canonical manifest input, four million JSON values, depth 256, and the
V3 per-path/member/expanded limits. Implementations may use a smaller bound
only if it still accepts the exact selected object and every schema-valid V4
instance.

The extractor emits `RUST_TREE_INVALID` and retains no accepting manifest or
tree if archive size/digest, profile, entry count, type counts, source ID,
root, path, normalization, collision, mode, link, metadata, per-file size,
aggregate size, stage0, or output confinement differs. The independent parser
emits `RUST_TREE_INDEPENDENCE_MISMATCH` for any candidate/replay difference.
Failure receipts remain bounded and nonpromoting under V3.

## 8. Migration and invalidation

The migration order is:

1. publish this authority and update the freeze/technical ledger;
2. derive Product Orchestration V4 from immutable V3 and publish its active
   manifest last;
3. update the extracted-tree schema and command registry instance;
4. migrate existing command rows 0 and 3 to the V4 decision binding;
5. implement row 4 and row 13 independently;
6. rerun every invalidated schema, command, G0, mutation, review, product,
   materialization, renderer, and release descendant before promotion.

No accepted G0 binding or runtime Native V3 evidence currently exists, so
there is no accepting artifact to translate. Static V3 source text and Git
history remain provenance only.

## 9. Required verification

Closure requires all of the following:

- exact V3 digest replay;
- exact source archive size/digest/path-list/type inventory replay;
- two source-disjoint full archive parsers;
- equality of all 323914 rows and containing identities;
- malicious archive and limit-boundary rejection;
- V4 schema and command-registry expansion replay;
- Product Orchestration V2/V3 immutable replay and V4 validation;
- affected race, vet, diff, Graphify, and stable-snapshot checks.

One parser, one digest, sampled rows, a synthetic small archive, generated
expected output, or this decision text cannot satisfy runtime evidence.

## 10. Residual nonclaims

This decision claims no archive extraction, source capture, tree manifest,
vendored closure, compiler build, host convergence, G0 binding, mutation
execution, qualification, architecture review, production review, product
acceptance, materialization, publication, RC, final release, credential,
private-key, signing, legal, licensing, vulnerability-currency, benchmark, or
performance result.

## 11. Change control

Changing the source bytes/digest, exact inventory, profile token or bound,
archive grammar, row schema, command transport, identity preimage, failure
class, or downstream authority requires another versioned successor and full
descendant invalidation. A moving Rust channel, sampled inventory, host-tool
convenience, generated fixture, or implementation limit cannot modify V4.
