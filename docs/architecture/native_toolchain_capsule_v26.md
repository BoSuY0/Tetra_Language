# Tetra v1 Native Toolchain Capsule V26

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V26`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v25.md`

Parent SHA-256: `fefc1b94934a523a31ec091605e104720e17849ade7036c68c66b67f34f00267`

## Reproduced counterexample

The first V127 HOST_I source-capture attempt used the V25 producer and reached
the network once. Capture failed with `SOURCE_SIGNATURE_INVALID` and message
`OpenPGP subkey binding signature invalid`. It wrote no CAS object and finalized
no network response row. The capture attempt ID is
`43ba99b487544f05403b24ec271174357a5afae48f171187516e171c56abc88f`.
The capability receipt is consumed. No retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v25/failed-attempts/HOST_I-V127-43ba99b4-failure.json`
with SHA-256
`c148706539060bd6fef4a663cb6270751e93c1a42820c6a0f254c041f534d371`.

## Root cause

The V25 producer parsed and validated every entity in the exact pinned GNU
keyring before it selected the required signer. The first rejected subkey
binding belongs to primary fingerprint
`0424D4EE81A0E3D119C6F835EDA21E94B565716F` and subkey fingerprint
`29D3A434FBECDA57940E251DBAF9BD614D5D40AE`. Neither fingerprint is the
required GCC signer.

The exact 3,687,794-byte keyring with SHA-256
`b136fbe57ade4ee5270ca66c402cae7b50349fd07646b5b3de7962d58d4df608`
contains 612 primary keys. GnuPG reads the keyring and reports the required
fingerprint `D3A93CAD751C2AF4F8C7AD516C35B99309B5FA62` exactly once as a primary
key with key ID `6C35B99309B5FA62`. The failed binding is outside that authority
entity. It must not decide whether the pinned signer is valid.

The diagnostic is
`reports/v1_0/provenance/native-toolchain-v25/diagnostics/gnu-keyring-target-selection-v128.v1.json`
with SHA-256
`55112a6cba5f61025caa39858294ed6f09fbc0d79ba8400ab2e0546e70fdfefb`.
It has purpose `REPAIR_DIAGNOSIS_ONLY`. It is not qualification or promotion
evidence and contains no capability receipt.

## Selected repair

V26 preserves every V25 source archive, authentication object, signature,
derivation rule, transport locator, network rule, executable topology,
smart-HTTP response-drain repair, GNU keyring identity, and exact GCC legacy
signature rule. It creates recipe V12 from recipe V11 and command registry V11
from registry V10.

The producer now reads the keyring as opaque OpenPGP packets. It divides the
packets at primary-key boundaries and selects the one entity that contains the
exact required fingerprint. It then parses and validates that selected entity
through the existing authority checks. An absent signer, duplicate matching
entity, malformed packet stream, invalid target certification, invalid target
revocation, invalid target subkey binding, key expiry, key revocation, signer
algorithm mismatch, or detached-signature mismatch fails closed.

An unrelated entity is not part of the exact pinned signer authority. Its
unsupported or invalid binding cannot reject the selected signer. The producer
does not import a key by key ID, trust an ambient keyring, or accept a signer by
name. It still requires the frozen keyring byte count and SHA-256, the full
fingerprint, and the detached-signature authority checks.

Generic OpenPGP SHA-1 remains forbidden. The GCC exception remains limited to
the exact frozen GCC 16.1 archive, signature, signer, algorithm, creation-time,
and issuer tuple with a separate archive SHA-256 pin.

Only command-registry rows 2 and 14 move from the recipe V11 schema role to the
recipe V12 schema role. The new decision and identities prevent a V25 producer
or consumed V127 receipt from being accepted as V26 evidence.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v12.json
recipe_file_sha256=38d22d4e11967a1453f96192d2fa4c5200067b20d987c5791609b7d3441ddce5
recipe_id=63469703fba95bda8d0e6112a29a5df140b4358aa516fef80035e496dc44c3e4
registry_path=docs/release/v1_0/native-command-source-registry.v11.json
registry_file_sha256=8721a8fa15c9e69ba440e5a71bcdfbb9dacd33a91b7acfae4195a056e092e8e1
registry_id=eebbe5ef6f43ae1fded6ef834b7a3d2c387d9499e2288433446e1085f1916d71
capture_command_row_id=e5db740eecec8cc97ecdd2d9deef837413ea30911a6a345d13f2b9eaddc8e3e3
verifier_command_row_id=9955414f16d88f081c150cadc490b650eebe11412ec297f9d7613a6b293217f0
destination_set_sha256=71fa2e73e017f48d79c0b3bca55468fba22000383d27313b301b59afce10d20f
gcc_authentication_mode=OPENPGP_DETACHED_EXACT_SHA1_LEGACY_V1
openpgp_authority_scope=EXACT_REQUIRED_FINGERPRINT_ENTITY
intel_output=reports/v1_0/provenance/native-toolchain-v26/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v26/source-amd
```

## Invalidation and recovery

V26 invalidates V1-000A evidence and every descendant that depends on the
source lock. It does not invalidate unrelated implementation or preserved
predecessor authority.

All ten consumed HOST_I receipt attempts remain forbidden. A separate
authority must issue a fresh current HOST_I receipt that binds the V26 recipe,
registry, destination set, network policy, credential-absence proof,
repository-absence proof, and single-DNS-resolution rule. HOST_A requires its
own independent receipt and attempt.

V26 does not supply either site receipt, source capture, pair verification,
source lock, compiler build, host qualification, equality, release,
publication, credential, signature, or legal evidence. No external
publication is authorized.
