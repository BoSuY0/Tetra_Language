# Tetra v1 Native Toolchain Capsule V25

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V25`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v24.md`

Parent SHA-256: `8a08a4e72d8a232db62dfd482f3ac47ceed9a1ac1dc2d9bd4a913e21b283f708`

## Reproduced counterexample

The first V126 HOST_I source-capture attempt used the V24 producer and reached
the network once. Capture failed with `SOURCE_SIGNATURE_INVALID` and message
`OpenPGP SHA-1 signature forbidden`. It wrote no CAS object and finalized no
network response row. The capture attempt ID is
`0c2680c07c97cce76c7fdef0d460562eb3185c225a2564ebb7c2e52202d097ba`.
The capability receipt is consumed. No retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v24/failed-attempts/HOST_I-V126-0c2680c0-failure.json`
with SHA-256
`f6540c797d2e65fbda01ca2c1f395adba9c2980aae6037b4886d0a808faea665`.

## Root cause

The exact pinned GCC 16.1 detached signature uses OpenPGP hash algorithm 2,
SHA-1. Its byte count is 543 and its SHA-256 is
`33a851c045ea2ef6f580d82b2abfb1dc75d8b270727800028ca5f40c3b4a4246`.
It signs the separately pinned 102,456,900-byte GCC archive with SHA-256
`50efb4d94c3397aff3b0d61a5abd748b4dd31d9d3f2ab7be05b171d36a510f79`.
The signer fingerprint is
`D3A93CAD751C2AF4F8C7AD516C35B99309B5FA62`.

Receipt-free diagnosis inspected all 19 detached signature objects in recipe
V10. GCC was the only SHA-1 signature. Two signatures use SHA-256 and sixteen
use SHA-512. The three other signatures listed in the GCC 16.1 directory also
use SHA-1. No modern-hash GCC alternative was observed.

The diagnostic is
`reports/v1_0/provenance/native-toolchain-v24/diagnostics/gcc-sha1-signature-v127.v1.json`
with SHA-256
`951bfd87802b8ce503b72db17b3998de30e11db3e146b3e5a2bea2d93cb58d12`.
It has purpose `REPAIR_DIAGNOSIS_ONLY`. It is not qualification or promotion
evidence and contains no capability receipt.

## Selected repair

V25 preserves every V24 source archive, authentication object, signature,
derivation rule, transport locator, network rule, executable topology,
smart-HTTP response-drain repair, and GNU keyring identity repair. It creates
recipe V11 from recipe V10 and command registry V10 from registry V9.

Recipe V11 changes only the GCC 16.1 authentication mode from
`OPENPGP_DETACHED_V1` to
`OPENPGP_DETACHED_EXACT_SHA1_LEGACY_V1`. The GCC source row, acquisition plan,
recipe, registry consumer rows, and destination set are rebound.

The producer still rejects SHA-1 for every generic OpenPGP signature. It permits
SHA-1 only when all fields of the frozen GCC tuple match: source ID, archive
size and SHA-256, explicit authentication mode, signature size and SHA-256,
signer fingerprint, binary-signature type, RSA algorithm, SHA-1 algorithm,
creation time, issuer key ID, and optional issuer fingerprint. It then verifies
the complete signature and key authority through the normal path. A mutation
of any bound field fails closed.

This exception does not make SHA-1 collision resistant. The security boundary
also requires the separately pinned SHA-256 archive digest. The exception is a
narrow compatibility rule for one immutable legacy signature, not a general
policy relaxation.

Only command-registry rows 2 and 14 move from the recipe V10 schema role to the
recipe V11 schema role. The new decision and identities prevent a V24 producer
or consumed V126 receipt from being accepted as V25 evidence.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v11.json
recipe_file_sha256=804420f466547d43b1280ca6ed03f7c7b46cc70b7b0908044374f2adfeb9b0e3
recipe_id=06ecd9ed439e351cba31d7a2eb52a8360e53918c749ed37f979660bc6a9285ba
registry_path=docs/release/v1_0/native-command-source-registry.v10.json
registry_file_sha256=bfd2ad0454c7a5a24ed23c01191df6a904f0af6a9daaa309b8bae9b3f27ef7a7
registry_id=8503db739af3ac6c603d572c5f78f20b497c1beb5f8620184d372c2e8de5e578
capture_command_row_id=7afeaf233f0b806a917373691beee9d2323d0479ecf144080a1114e1d1aa6072
verifier_command_row_id=3e1f7268b3f7da17517672e0b6d24416d7fc0837c97397816617c92513b88916
destination_set_sha256=9ac02ad768b8129639a997feeafe2afefcf1bcfec3640683078880801c0c06da
gcc_authentication_mode=OPENPGP_DETACHED_EXACT_SHA1_LEGACY_V1
intel_output=reports/v1_0/provenance/native-toolchain-v25/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v25/source-amd
```

## Invalidation and recovery

V25 invalidates V1-000A evidence and every descendant that depends on the
source lock. It does not invalidate unrelated implementation or preserved
predecessor authority.

All nine consumed HOST_I receipt attempts remain forbidden. A separate
authority must issue a fresh current HOST_I receipt that binds the V25 recipe,
registry, destination set, network policy, credential-absence proof,
repository-absence proof, and single-DNS-resolution rule. HOST_A requires its
own independent receipt and attempt.

V25 does not supply either site receipt, source capture, pair verification,
source lock, compiler build, host qualification, equality, release,
publication, credential, signature, or legal evidence. No external
publication is authorized.
