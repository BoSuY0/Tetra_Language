# Tetra v1 Native Toolchain Capsule V12

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V12`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v11.md`

Parent SHA-256: `b196a9f23abb1c9c5e8e954087939981cc3a67b362bbdb00c173680e5e814aaf`

Design record:
`docs/plans/2026-07-22-native-toolchain-v12-live-mirror-design.md`.

## Scope

V12 is a bounded constructibility successor.  Every V3-V11 source identity,
authentication rule, schema role, fd ABI, command row, build topology,
product task ID, external capability boundary and nonclaim remains selected
unless this record states an exact mechanical successor.

## Counterexample

The selected live-bootstrap commit reaches 437 `sources` directives through
the GCC 10.5.0 phase-C cut and yields 283 unique digest rows.  Of those digest
groups, 245 have only `http://` file/snapshot locators and 19 Git directives
have `_` in place of an HTTP snapshot.  V11 nevertheless requires every row
to be selected by `LEFTMOST_HTTPS_V1`.  No complete V11 acquisition plan can
satisfy both requirements.

## Exact live-bootstrap acquisition rule

`LIVE_BOOTSTRAP_REACHABLE_SOURCE_CLOSURE_V1` retains its kind and ordered
root.  Its closed parameter vector is now, in this order:

1. `repository_source_id`;
2. `manifest_path`;
3. `steps_root`;
4. `cut_step`;
5. `mirror_origin=https://live-bootstrap.stikonas.eu`;
6. `mirror_policy=EXACT_HTTPS_CONTENT_MIRROR_V1`.

The authenticated repository parser accepts only these source grammars:

```text
f <http-or-https-url> <sha256> [filename]
g <https-repository>~<reference> <http-or-https-snapshot-or-_> <sha256> [filename]
```

For `f`, a missing filename is the final URL path segment.  For `g`, a
missing filename is the final snapshot path segment and is forbidden when the
snapshot is `_`.  Filenames are single safe path segments.  Rows are visited
in manifest build order through and including the first `gcc-10.5.0`, then in
source-file order.  The first occurrence of each SHA-256 wins; a repeated
digest with a different filename rejects.  The selected commit deterministically
produces exactly 283 rows, from `mes-0.27.1.tar.gz` with SHA-256
`183a40ea47ea49f8a1e3bd1b9d12e676374d64d63bc79e7bc1ae7d673dfdf25d`
through `gcc-10.5.0.tar.xz` with SHA-256
`25109543fdf46f397c347b5d8b7a2c7e5694a5a51cce4b9c6e1ea8a71ca307c1`.

Each resulting acquisition locator is exactly
`https://live-bootstrap.stikonas.eu/<filename>`.  The mirror is a content
transport, not an authentication authority: the authenticated repository
binds every SHA-256.  Existing TLS 1.3, frozen WebPKI, DNS, peer, redirect,
single-attempt, response, CAS and two-site verification rules remain exact.
No HTTP acquisition is permitted.

## Mechanical successors and nonclaims

The active Native decision ID, command-registry identity, decision-bearing
command implementations, static acquisition plan/recipe and Product
Orchestration generation advance to V12.  V11 and every predecessor remain
byte-identical historical authority.

This decision supplies no source bytes, candidate or final source lock,
capture PASS, site lease, capability receipt, G0 executable binding, host
qualification, build, review, accepted binding or promotion evidence.  A
mirror reachability probe is not capture or authentication evidence.
