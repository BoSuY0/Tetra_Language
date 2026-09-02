# Tetra v1 Native Toolchain Capsule V24

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V24`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v23.md`

Parent SHA-256: `d9a0fca925e118d8b1643558a9385e2e98563e40174cf3c8d9ab86605b0ec15e`

## Reproduced counterexample

The first V125 HOST_I source-capture attempt used the V23 producer and reached
the network once. Capture failed with `SOURCE_ARTIFACT_SIZE_MISMATCH` before it
wrote a CAS object or finalized a network response row. The capture attempt ID
is `89af4015113144e0d3e59c965b4fe3f1276de783d945e614f664cfa88a9319e4`.
The capability receipt is consumed. No retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v23/failed-attempts/HOST_I-V125-89af4015-failure.json`
with SHA-256
`d5b33c36872eddac2436526b8678d6ca1a204f35537f77598523b91e4b42f35c`.

## Root cause

Recipe V9 pinned `https://ftp.gnu.org/gnu/gnu-keyring.gpg` to 3,675,217 bytes
and SHA-256
`5de4e5fc372d8c32fd6cf154f4250c4d882d1cd4f765fe4f1bc2602bc8bf1510`.
The server changed that mutable object to 3,687,794 bytes and SHA-256
`b136fbe57ade4ee5270ca66c402cae7b50349fd07646b5b3de7962d58d4df608`.
Its reported last-modified value was `Thu, 27 Aug 2026 01:22:41 GMT`.

Receipt-free diagnosis matched all 38 direct source artifacts that exposed a
known `Content-Length`. Six GitHub archive endpoints omitted that header, two
Wayland endpoints rejected the diagnostic `HEAD` request, and a full diagnostic
GET of live-bootstrap matched recipe V9 exactly. The only observed byte-count
mismatch was the shared GNU keyring used to authenticate GCC, Binutils, GMP,
MPFR, and MPC.

The diagnostic is
`reports/v1_0/provenance/native-toolchain-v23/diagnostics/gnu-keyring-mutation-v126.v1.json`.
It has purpose `REPAIR_DIAGNOSIS_ONLY`. It is not qualification or promotion
evidence and contains no capability receipt.

## Selected repair

V24 preserves every V23 source archive identity, signature identity,
derivation rule, transport locator, network rule, executable topology, and
smart-HTTP response-drain repair. It creates recipe V10 from recipe V9 and
command registry V9 from registry V8.

Recipe V10 changes only the five embedded `AUTH-GNU-KEYRING` authentication
objects. Each object keeps the same object ID, URL, role, kind, signer, and
verification profile. Each object moves to the exact observed byte count and
SHA-256. The five authentication row IDs and their five parent source row IDs
are rebound. The acquisition plan, recipe, registry consumer rows, and
destination set are then rebound under the V24 decision.

Only command-registry rows 2 and 14 move from the recipe V9 schema role to the
recipe V10 schema role. The new decision and identities prevent a V23 producer
or consumed V125 receipt from being accepted as V24 evidence.

The GNU keyring server path remains mutable. V24 does not claim server-side
immutability. Exact byte count and SHA-256 make this successor fail closed: a
later server mutation is rejected and cannot be retried with the same receipt.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v10.json
recipe_file_sha256=4feb957128cd8559f34dd4f0b278bacb73a02983e7e60fc0e4699a1aa89b77b2
recipe_id=6e6da67d0e61e0510fb95ee4c45be4ff5a922b5280d3f98cfb6baa9d35e3df6c
registry_path=docs/release/v1_0/native-command-source-registry.v9.json
registry_file_sha256=e6f0fc5a1492bd02481fdeb2cb6e9721d68f171f013bdb8900e34fe5e5f32304
registry_id=a469f0118a80d585229b3bcf7dc294f69a06a6d041ea301cc1147d3c47195221
capture_command_row_id=463d1b42db8c0e4d78a5c21a75117b8854a6fddf745064d6fa30e697301fe64d
verifier_command_row_id=c67f6a3272f0a1347da59383c6dd5025d02db874c58f0c25c12d7883ececa6dc
destination_set_sha256=9144ea7f9d8249d80fd428eaa1feaa17b5e7e9584594d0adeb704088094019e9
gnu_keyring_bytes=3687794
gnu_keyring_sha256=b136fbe57ade4ee5270ca66c402cae7b50349fd07646b5b3de7962d58d4df608
intel_output=reports/v1_0/provenance/native-toolchain-v24/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v24/source-amd
```

## Invalidation and recovery

V24 invalidates V1-000A evidence and every descendant that depends on the
source lock. It does not invalidate unrelated implementation or preserved
predecessor authority.

All eight consumed HOST_I receipt attempts remain forbidden. A separate
authority must issue a fresh current HOST_I receipt that binds the V24 recipe,
registry, destination set, network policy, credential-absence proof,
repository-absence proof, and single-DNS-resolution rule. HOST_A requires its
own independent receipt and attempt.

V24 does not supply either site receipt, source capture, pair verification,
source lock, compiler build, host qualification, equality, release,
publication, credential, signature, or legal evidence. No external
publication is authorized.
