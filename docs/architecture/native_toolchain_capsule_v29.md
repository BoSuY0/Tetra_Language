# Tetra v1 Native Toolchain Capsule V29

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V29`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v28.md`

Parent SHA-256: `710507f2aa711b40be0f237e79fe2c4fa1750195096192a8a849735ae48ec34f`

## Reproduced counterexample

The first V130 HOST_I source-capture attempt used the V28 producer. The
preflight passed on `x86_64` and `GenuineIntel`. Capture reached the network
once and failed with `SOURCE_SIGNATURE_INVALID` and message `OpenPGP primary
key certification invalid at signing time`. It wrote no CAS object and
finalized no network response row. The capture attempt ID is
`3362080509523f57c62e42acf785ab8f96513e2aad00c0404308c451cef8e252`.
The capability receipt is consumed. No retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v28/failed-attempts/HOST_I-V130-33620805-failure.json`
with SHA-256
`dad292f0a8bced6bfaebbfc25aacb82b85acb06ec09a4ddc0dcb444df2a1b2de`.

## Root cause

An offline scan used the V28 producer, the exact preserved GNU keyring, and
the exact preserved detached signatures. GCC 16.1, Binutils 2.46.1, and MPFR
4.2.2 pass the current authority policy. The frozen GMP 6.3 and MPC 1.3.1
release signatures were created after the certification lifetimes of their
pinned primary keys. GMP is the first failing source in recipe order. MPC is
the next identical blocker.

The diagnostic is
`reports/v1_0/provenance/native-toolchain-v28/diagnostics/gnu-expired-primary-v131.v1.json`
with SHA-256
`be922d3abd9a212264cea77158da16ab2f7e9ef6791a3e9e62dccd5c8b18c499`.
It reuses the preserved V130 failure and V28 identities. It performs no new
network request and is not qualification or promotion evidence.

## Selected repair

V29 creates recipe V15 from recipe V14 and command registry V14 from registry
V13. It preserves every V28 source row except the authentication modes of GMP
6.3 and MPC 1.3.1. It preserves every locator, redirect, authentication
object, derivation rule, executable topology row, lane row, and test row.

The new mode is
`OPENPGP_DETACHED_EXACT_POST_EXPIRY_PRIMARY_V1`. It permits primary expiry
only when the source ID, archive byte count, archive SHA-256, detached
signature byte count, detached signature SHA-256, primary fingerprint,
signature type, public-key algorithm, hash algorithm, signature creation
time, issuer key ID, and issuer fingerprint match one exact frozen GMP or MPC
tuple. The selected primary must still have a valid self-certification, must
declare signing capability for the direct signature, and must not be revoked.
Cryptographic verification remains mandatory.

Generic primary expiry remains forbidden. No new subkey-expiry exception is
added. The exact Binutils post-expiry subkey exception and exact GCC legacy
SHA-1 exception are unchanged. Any mutation fails closed.

Only command-registry rows 2 and 14 move from the recipe V14 schema role to
the recipe V15 schema role. The new identities prevent a V28 producer or
consumed V130 receipt from being accepted as V29 evidence.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v15.json
recipe_file_sha256=316cb7fcf6e31e8a3e277c7b94cb7f1bb92d6cb23a8353ab50c7f7cf59095501
recipe_id=a8fe995d87ed31612a5994482b85a68ca3c4f73595b152bdf8d1aef3336b0bc5
registry_path=docs/release/v1_0/native-command-source-registry.v14.json
registry_file_sha256=3b6b113774a8fd0b255de602eaaec3247ae6a0f0fb256bfa53ad6d7dd7b2098a
registry_id=f7971cbcf320fdb428fd26226fa3bcb26c2c756d48129c76192988028f3459fd
capture_command_row_id=4e1610033cf8c8589f43e3cbc6fcaf51488048ee13cfca1416850960f1c9a5ef
verifier_command_row_id=08ff0fe59d769055757c2bf3d412c5924ef3a8a825f18b6424bc84c352a6e037
destination_set_sha256=38cd61657eec53f5c5edfcc49e166702ec65251aa577e7893fa7c629118ae4ce
gmp_authentication_mode=OPENPGP_DETACHED_EXACT_POST_EXPIRY_PRIMARY_V1
mpc_authentication_mode=OPENPGP_DETACHED_EXACT_POST_EXPIRY_PRIMARY_V1
intel_output=reports/v1_0/provenance/native-toolchain-v29/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v29/source-amd
```

## Invalidation and recovery

V29 invalidates V1-000A evidence and every descendant that depends on the
source lock. It preserves unrelated implementation and predecessor authority.

All thirteen consumed HOST_I receipt attempts remain forbidden. A separate
authority must issue a fresh current HOST_I receipt that binds the V29 recipe,
registry, destination set, network policy, credential-absence proof,
repository-absence proof, and single-DNS-resolution rule. HOST_A requires its
own independent receipt and attempt.

V29 does not supply either site receipt, source capture, pair verification,
source lock, compiler build, host qualification, equality, release,
publication, credential, signature, or legal evidence. No external
publication is authorized.
