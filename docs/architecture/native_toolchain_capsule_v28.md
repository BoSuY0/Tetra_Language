# Tetra v1 Native Toolchain Capsule V28

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V28`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v27.md`

Parent SHA-256: `79e33c5c53f0e54dab577d609bf18709a04f6e7def143b9bdc2e4d2dc7b335de`

## Reproduced counterexample

The first V129 HOST_I source-capture attempt used the V27 producer and reached
the network once. Capture failed with `SOURCE_SIGNATURE_INVALID` and message
`OpenPGP primary key is not signing-capable`. It wrote no CAS object and
finalized no network response row. The capture attempt ID is
`5cbf8ceee41e7ec8166517018d9fbe6aeb93d6860b2296a652f97a316619e565`.
The capability receipt is consumed. No retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v27/failed-attempts/HOST_I-V129-5cbf8cee-failure.json`
with SHA-256
`a63d776f3fb1a788a86b4280b8c59a82c610f7600643c9e9749248cdea165ef8`.

## Root cause

The V27 producer correctly selected the pinned primary authority
`5EF3A41171BB77E6110ED2D01F3D03348DB1A3E2` and resolved the actual detached
signer as its bound subkey
`25A6BB88DD9B764C6B5541C2738409F520DF9190`. It then validated the primary
authority with a rule that required the primary certification to declare
signing capability. That rule is correct only when the primary key is the
actual detached signer. It incorrectly rejects a certification-only primary
when a valid bound signing subkey is the actual signer.

The diagnostic is in
`reports/v1_0/provenance/native-toolchain-v27/diagnostics/`
`binutils-certify-only-primary-v130.v1.json`
with SHA-256
`8f781ab86b65dae5f9898b1d84f9d36fe94142082a01f9bbc86ce85ffec31079`.
It reuses the preserved V129 failure and V27 pinned identities. It performs no
new network request and is not qualification or promotion evidence.

## Selected repair

V28 creates recipe V14 from recipe V13 and command registry V13 from registry
V12. It preserves every V27 source row, locator, redirect, authentication
object, authentication mode, derivation rule, executable topology row, and
test row.

The producer continues to select exactly one authority entity through the full
required fingerprint. It validates the primary key creation time,
self-certification, expiry policy, and revocation state in all paths. If the
primary key is the actual detached signer, its current certification must
declare signing capability. If a bound subkey is the actual detached signer,
the primary signing flag is not required. The subkey binding must still be
valid at signing time and must declare signing capability. The subkey must not
be revoked. The exact resolved signing-key fingerprint continues to control
cryptographic verification.

Generic expiry remains forbidden. The exact Binutils post-expiry exception and
the exact GCC legacy SHA-1 exception are unchanged. Every archive, signature,
primary, subkey, issuer, algorithm, creation-time, and keyring identity remains
fully pinned.

Only command-registry rows 2 and 14 move from the recipe V13 schema role to the
recipe V14 schema role. The new identities prevent a V27 producer or consumed
V129 receipt from being accepted as V28 evidence.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v14.json
recipe_file_sha256=9c9e28302bc3ecb2110e4e161915b9d74410b4b544ad9322f88da51c0717cb6b
recipe_id=7a473e7332b95cbddb8f7d77476d968fb74b0b273f81b249aa2348c5f7dec642
registry_path=docs/release/v1_0/native-command-source-registry.v13.json
registry_file_sha256=54d798e6692cefa1df211f0007f1ed61d7b8ad7efa6bf186ed16e5ba8edf2aa0
registry_id=4771be2c933709f591f9ee1cc4c3e8831d375e23c48aff125aca0a394c3ead70
capture_command_row_id=42574f1f556b19cabdd3fa23d4fbb6d9d6d5274ac7e5375fde99855508bc707b
verifier_command_row_id=e578f69a19a81f9b08926aea30e2efb9df669ab2cdeb9d92d51409ca5c163792
destination_set_sha256=0d4e1280269865c935d20384687897b5f4108280e1ed307cf43abd895d13d587
binutils_authentication_mode=OPENPGP_DETACHED_EXACT_POST_EXPIRY_SUBKEY_V1
binutils_primary_fingerprint=5EF3A41171BB77E6110ED2D01F3D03348DB1A3E2
binutils_signing_subkey_fingerprint=25A6BB88DD9B764C6B5541C2738409F520DF9190
intel_output=reports/v1_0/provenance/native-toolchain-v28/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v28/source-amd
```

## Invalidation and recovery

V28 invalidates V1-000A evidence and every descendant that depends on the
source lock. It preserves unrelated implementation and predecessor authority.

All twelve consumed HOST_I receipt attempts remain forbidden. A separate
authority must issue a fresh current HOST_I receipt that binds the V28 recipe,
registry, destination set, network policy, credential-absence proof,
repository-absence proof, and single-DNS-resolution rule. HOST_A requires its
own independent receipt and attempt.

V28 does not supply either site receipt, source capture, pair verification,
source lock, compiler build, host qualification, equality, release,
publication, credential, signature, or legal evidence. No external
publication is authorized.
