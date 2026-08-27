# Tetra v1 Native Toolchain Capsule V32

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V32`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v31.md`

Parent SHA-256: `f69b2c79ad7a10d701da63ab5f2d599fed2edbe0a1f7311f91dd3c02fb9c0198`

## Reproduced counterexample

The single V133 HOST_I source-capture attempt used the V31 producer. Preflight
passed on `x86_64` and `GenuineIntel`. Capture failed closed with
`SOURCE_SIGNATURE_INVALID: WebPKI VCS identity missing: peeled_commit`.
The capture attempt ID is
`7bfa0c8c97562086d62876442d0d439bd2e7ae76c2f70be90b3f5e2c10e62c6c`.
The response set and CAS remained empty. The capability receipt is consumed.
No V133 retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v31/failed-attempts/HOST_I-V133-7bfa0c8c-failure.json`
with SHA-256
`82d0a4c01ab22048b65b45296e7d471b3776e6e647d50c083c894772fa23705f`.

## Root cause and frozen VCS authority

Recipe V17 has four literal source rows that use
`WEBPKI_PLUS_COUNCIL_SHA256_AND_VCS`. Three rows have complete VCS identities.
The sole incomplete row is `SL-MRUSTC-0_12_0`. It selects commit
`2d14b09a7e75166bec4413f48f61e3b3cd4de8ca` but leaves `peeled_commit` and
`tree` empty. The producer correctly rejects the row.

An existing local read-only Git object database for
`https://github.com/thepowersgang/mrustc.git` contains that exact commit. The
commit object and its tree were rehashed without a network request:

```text
commit=2d14b09a7e75166bec4413f48f61e3b3cd4de8ca
tree=7a2135bf0768053832312e17c2568005f61d9dec
commit_object_bytes=245
commit_object_sha256=d3e2200f4051d7cf507c739a3736fed568fd36b9685707ad51674ede33710e00
tree_object_bytes=1725
tree_object_sha256=9b47edde015b58e52aff736abd90a4a397fe30f58eb46c3a57e2d3cb230c6f04
recursive_tree_entry_count=622
recursive_ls_tree_z_sha256=dbcc765a3d01159a7cdf00b470dc85c6ff6659b0a1254b0c6a737fd3cdcf3613
```

The diagnostic is
`reports/v1_0/provenance/native-toolchain-v31/diagnostics/mrustc-vcs-identity-v134.v1.json`
with SHA-256
`71ad9eb8a296f519088e50df7881a67c4a53c24ad9d9987fcbdbc844b2d5fdf7`.
It is repair diagnosis only. It is not qualification or promotion evidence.

The same end-to-end review found that the independent pair verifier still
selected Native V27 as active and had no V28 through V31 replay cases. That
stale selector would reject a valid current pair even after both captures
succeeded. V32 therefore advances the pair verifier to V32 and adds V28
through V31 as explicit historical replay authorities.

## Selected repair

V32 creates recipe V18 from recipe V17 and command registry V17 from registry
V16. It sets the MRustC row's `peeled_commit` to the exact selected commit and
sets `tree` to the exact rehashed tree. The row, acquisition plan, registry,
and recipe identities are rebound in their successor domains.

No source URL, redirect, expected size, expected digest, authentication mode,
authentication object, derivation rule, executable topology row, lane row,
test row, HTTP header, OpenPGP policy, or terminal-acceptance rule changes.
Every producer HTTPS GET still sends the exact user agent
`Tetra-Native-Source-Capture/1.0` and `Accept-Encoding: identity`.

Only command-registry rows 2 and 14 move from the recipe V17 schema role to
the recipe V18 schema role. The producer and pair verifier accept V18 as the
active authority and retain V17 through V4 as historical replay authorities.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v18.json
recipe_file_sha256=c982155a3be6f8d97d554c75e85651251ff6db2ee11bcc0e1d2ce7f52a5f86c2
recipe_id=ca2cbac1df6185f7cf288a7fc420b50970ea163eb121509cdc77cd4477033d55
registry_path=docs/release/v1_0/native-command-source-registry.v17.json
registry_file_sha256=588b2c67fa8d4064dbf35cd12fc79ae771e54d47bfd18b9b3a993d071b7538cb
registry_id=7ede2409cc4dee1d5d3163e81b63bc3c3ddb0dc7a13d39d3de08eff2c1793599
capture_command_row_id=958fb2cbe9f934744aeae6187a53e934c68b6423797004e9b6f94f551d5e414d
verifier_command_row_id=63287cee062368ca78659d1a2385ff24f0bd1a872a9efe4713a20435109673e0
destination_set_sha256=f353ab46d7a2c6b7e10c38551f8f80fb0f5c3c65ac2764226b66ac21cc0b64a1
intel_output=reports/v1_0/provenance/native-toolchain-v32/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v32/source-amd
```

## Invalidation and recovery

V32 invalidates V1-000A evidence and every descendant that depends on the
source lock. It preserves unrelated implementation and predecessor authority.

All sixteen consumed HOST_I receipt attempts remain forbidden. A separate
authority must issue a fresh HOST_I receipt that binds the V32 recipe,
registry, destination set, network policy, credential-absence proof,
repository-absence proof, and single-DNS-resolution rule. A V32 failure must
remain fail-closed and consumes that receipt.

V32 does not supply a site receipt, successful source capture, pair
verification, source lock, compiler build, host qualification, equality,
release, publication, credential, signature, or legal evidence. No external
publication is authorized.
