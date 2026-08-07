# Native Toolchain Capsule V8 — exact Rust vendored-closure profile

## Authority

- Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V8`.
- Parent: `docs/architecture/native_toolchain_capsule_v7.md`.
- Parent SHA-256: `8e1eb2d05c96b390f6024215cf28df2ec603b82e22d5eddb2ff8af6631239b0d`.
- Record kind: bounded terminal-Rust vendored-closure successor.

This record overrides only the Rust 1.97.1 vendored-closure inventory,
derivation, declaration scalar, and exact forbidden-lookup policy. All V3
semantics retained by V4 through V7 remain normative unless this record
explicitly overrides them.

## Reproducible counterexamples

The exact accepted Rust archive is 242,787,896 bytes with SHA-256
`0ed06fdaffd4722a7702e0b4eebfafc897ab8f513e8e1b247cdd7e5c6df6ded2`.
Its `vendor` tree contains:

- 1,975 package directories and 1,975 `.cargo-checksum.json` files;
- 118,053 declared per-file checksum rows;
- 312 `build.rs` files.

The ordered package-name array SHA-256 is
`13a733a8da68d2fb09e98945ec8f46a317681b6f770defd45f582e5e6a6286f3`.
The ordered `[package-directory, relative-path, checksum]` array SHA-256 is
`2fc7d7e24420af6aaa8edb2d6d55e2311388b7ffb63674aaafd2deb1041f869f`.
The ordered build-script-path array SHA-256 is
`d5c4fb6d8437f0380d0531069bac607afa80b0c2c57bf760fd357279c9f8692a`.

The active `RustVendoredClosureV1.checksums` schema caps the array at 65,535,
so every complete exact closure is rejected. Independently, V3 prose calls
`declared_inputs` and `declared_outputs` ObjectBinding arrays while the closed
`RustBuildScriptRowV1` schema requires strings. Finally, row 5 has no patch-set
input and V3 names forbidden lookup classes without freezing their tokens or
errno mapping. A producer cannot emit one object that simultaneously satisfies
all inherited claims.

## Adjudication

| Design | Correctness | Security | Exact v1 semantics | Bounded verification | Cost | Result |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Keep 65,535 sampled checksum rows | 0 | 1 | 0 | 2 | 3 | 6/25 |
| Aggregate one checksum row per package | 2 | 2 | 1 | 3 | 3 | 11/25 |
| Exact per-file profile with closed derivation | 5 | 5 | 5 | 5 | 3 | 23/25 |

The selected design is the exact per-file profile. Sampling is rejected
because an omitted vendored byte could influence a compiler build. Per-package
aggregation is rejected because it erases Cargo's signed file-level checksum
claims and weakens mutation localization. Sharding is unnecessary because the
existing U32 count ABI and bounded output profile already accommodate 118,053
rows.

## Exact Rust 1.97.1 closure

`derive-rust-vendored-closure` retains its historical argv and fd map. It reads
only `Cargo.lock`, `vendor`, and the complete accepted tree manifest beneath
fd 3. Descriptor-relative resolution rejects symlinks, traversal, inode drift,
undeclared regular files, and any tree/manifest disagreement.

The exact output counters are:

```text
package_count=1975
build_script_count=312
checksum_count=118053
patch_count=0
forbidden_lookup_count=5
```

Package rows sort by raw UTF-8 name, version, then source-binding bytes. Each
immediate vendor directory must have a unique basename that splits
unambiguously into a crate name and SemVer suffix. Its source is the complete
`SourceFileBindingV1` for `.cargo-checksum.json` with
`kind=VENDORED_LOCAL`. `cargo_lock_sha256` is the complete canonical input
file digest. `directory_manifest_id` uses domain
`tetra.release.rust-vendor-directory-manifest.v1` over that package's ordered
complete checksum rows.

For a name/version present in `Cargo.lock`, `dependencies` is the raw-byte
sorted unique dependency-string array from that exact lock row. A vendored
package absent from the selected root lock has an empty dependency array.
Cargo lock v4 does not encode a selected feature set, so `features` is empty;
this is not a claim about features later selected by a build recipe.

Every `.cargo-checksum.json` must be strict canonical JSON with exactly
`files` and `package`. Its `files` object maps relative NFC paths to lowercase
SHA-256. Each map entry produces one `VendorChecksumRowV1`; the referenced
regular tree row must match bytes and SHA-256, and `cargo_checksum` equals
`sha256`. No listed file may be absent and no regular package file other than
the checksum document itself may be unlisted.

Build-script rows are the 312 checksum rows whose relative path is `build.rs`
at any package depth. They bind exact path, bytes, SHA-256, package ordinal,
and command row 5. `declared_inputs` and `declared_outputs` are ordered unique
string arrays, matching the closed schema. They contain only explicit static
declarations; the exact archive contains none, so both arrays are empty. This
closure does not infer dynamic build-script access.

Row 5 has no patch-set input, so `patches=[]` and `patch_count=0`. Patch
authority remains solely owned by `manifest-native-bootstrap-patches` and is
bound later by the metadata receipt.

The exact forbidden lookup rows sort by raw token bytes:

| ordinal | lookup_kind | token | expected_errno |
| ---: | --- | --- | --- |
| 0 | USER_CONFIG | `.cargo/config.toml` | ENOENT |
| 1 | AMBIENT_CARGO_HOME | `CARGO_HOME` | ENOENT |
| 2 | GIT_SOURCE | `git+` | EACCES |
| 3 | NETWORK_URL | `https://` | EACCES |
| 4 | CRATES_REGISTRY | `registry+` | EACCES |

These are policy rows, not evidence that a forbidden lookup was attempted.
Any added registry/network/Git/user-config/CARGO_HOME edge is
`RUST_VENDOR_CLOSURE_MISMATCH`.

## Limits, failure, and invalidation

The row 5 profile is `RUST_1_97_1_VENDOR_CLOSURE_V1`: CPU 1, wall 7,200
seconds, RSS 2,147,483,648 bytes, fd max 7, pids 1, output 268,435,456 bytes,
diagnostic 65,536 bytes, jobs 1, instruction cap and swap zero.

Any malformed lock/checksum JSON, wrong source-tree identity, count, order,
mode, digest, package split, dependency set, extra/missing file, nonregular
member, symlink, declaration, patch, lookup policy, ID, or resource bound emits
one V8 `RUST_VENDOR_CLOSURE_MISMATCH` FailureReceiptV1 and leaves fd 5 empty.

V8 invalidates the active Native authority pointer, affected schema bytes,
decision-bearing registry/producer identities, row 4 candidate producer
binding, row 13 report, and all downstream Native generated authority roots.
V7 and its exact replay remain immutable predecessor provenance. No G0,
capture, compiler build, product acceptance, publication, release, signing,
legal, benchmark, or external-capability evidence is inferred.
