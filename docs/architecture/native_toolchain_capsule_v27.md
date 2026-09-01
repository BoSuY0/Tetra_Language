# Tetra v1 Native Toolchain Capsule V27

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V27`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v26.md`

Parent SHA-256: `9461790406e42db2c27407171a3c84039c1d3d86528086ecb92cbf3c5104ffbd`

## Reproduced counterexample

The first V128 HOST_I source-capture attempt used the V26 producer and reached
the network once. Capture failed with `SOURCE_SIGNATURE_INVALID` and message
`OpenPGP signature packet absent`. It wrote no CAS object and finalized no
network response row. The capture attempt ID is
`353db23fac740844b95608b95c12e6c0131fee2e47d60aecce06f09d9ea85f99`.
The capability receipt is consumed. No retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v26/failed-attempts/HOST_I-V128-353db23f-failure.json`
with SHA-256
`f541452587e8d9ff5bf1da85341756bd68d5030be2acf73ec0c042116e49b134`.

## Root cause

The pinned Binutils signer fingerprint
`5EF3A41171BB77E6110ED2D01F3D03348DB1A3E2` identifies the primary authority.
The exact Binutils 2.46.1 detached signature was made by its bound signing
subkey `25A6BB88DD9B764C6B5541C2738409F520DF9190`. V26 filtered the detached issuer
fingerprint against the primary fingerprint before it resolved subkeys in the
selected entity. It therefore skipped the present tag-2 signature packet and
reported that the packet was absent.

The frozen GNU keyring also records expiration time `1770208646` for the
primary and signing subkey. The exact detached signature creation time is
`1780958567`. A generic post-expiry rule would be unsafe. V27 records a separate
exact Binutils tuple before it permits this one pinned signature.

The diagnostic is
`reports/v1_0/provenance/native-toolchain-v26/diagnostics/binutils-primary-subkey-v129.v1.json`
with SHA-256
`17888c52298e9e59c29c10b438124909352459bb45dc37ec7d46b0a08c8fdc34`.
It reuses already pinned V126 and V127 diagnostic inputs. It performs no new
network request and is not qualification or promotion evidence.

## Selected repair

V27 creates recipe V13 from recipe V12 and command registry V12 from registry
V11. It preserves every V26 source byte, locator, redirect, authentication
object, derivation rule, executable topology row, and test row. Only the
Binutils authentication mode changes from `OPENPGP_DETACHED_V1` to
`OPENPGP_DETACHED_EXACT_POST_EXPIRY_SUBKEY_V1`.

When the required fingerprint identifies a primary authority, a detached
signature can use the primary key or a signing subkey in that selected entity.
The producer returns the exact matched signing-key fingerprint to the
cryptographic verifier. It validates the primary certification, subkey
binding, signing flag, revocation state, issuer fingerprint, issuer key ID,
signature bytes, and signed archive bytes.

Post-expiry signing remains forbidden by default. The Binutils exception
requires the exact source ID, archive size and SHA-256, authentication mode,
signature size and SHA-256, pinned primary fingerprint, issuer subkey
fingerprint and key ID, algorithms, signature type, and creation time. A change
to any field fails closed. Generic OpenPGP SHA-1 remains forbidden. The exact
GCC legacy SHA-1 tuple remains the only SHA-1 exception.

Only command-registry rows 2 and 14 move from the recipe V12 schema role to the
recipe V13 schema role. The new identities prevent a V26 producer or consumed
V128 receipt from being accepted as V27 evidence.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v13.json
recipe_file_sha256=7052885a585dad76ada39b80774228c7fb4be98dd627ad753f12e0b4e9335fe9
recipe_id=0c62fd50d7b46c992948aeee405b030070fb59323a01e27846a6126190c93614
registry_path=docs/release/v1_0/native-command-source-registry.v12.json
registry_file_sha256=6669459894835bc333aa48e0b33594326c1ed49c9072191982a7f6845d91283f
registry_id=80eaf0efb6c410e1c045a08a78d099612285604e0c2ab58ccafb9a5d5fb466f3
capture_command_row_id=065ee0e87f71fe1e06dd095132b46e1a71f4993e77ca189d4d355cd09e39a6c3
verifier_command_row_id=cd1820b7dafa88e8bc30584ff51498a0db03c75935742d36e89b1fc4c6ad9856
destination_set_sha256=c2a082f4de4bdeb7a007766a107814fab03c2e2562d2702b054478f6b0d21f54
binutils_authentication_mode=OPENPGP_DETACHED_EXACT_POST_EXPIRY_SUBKEY_V1
binutils_primary_fingerprint=5EF3A41171BB77E6110ED2D01F3D03348DB1A3E2
binutils_signing_subkey_fingerprint=25A6BB88DD9B764C6B5541C2738409F520DF9190
intel_output=reports/v1_0/provenance/native-toolchain-v27/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v27/source-amd
```

## Invalidation and recovery

V27 invalidates V1-000A evidence and every descendant that depends on the
source lock. It preserves unrelated implementation and predecessor authority.

All eleven consumed HOST_I receipt attempts remain forbidden. A separate
authority must issue a fresh current HOST_I receipt that binds the V27 recipe,
registry, destination set, network policy, credential-absence proof,
repository-absence proof, and single-DNS-resolution rule. HOST_A requires its
own independent receipt and attempt.

V27 does not supply either site receipt, source capture, pair verification,
source lock, compiler build, host qualification, equality, release,
publication, credential, signature, or legal evidence. No external
publication is authorized.
