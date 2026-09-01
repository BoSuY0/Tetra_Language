# Native toolchain capsule V39

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V39`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v38.md`

Parent SHA-256: `8aa8829df9b967a16b8dd758a56588a27dd34a85b3ed89bcb953f33f37c05474`

## Reproduced counterexample

The single Product V147 `HOST_I` capture used Native V38. Preflight passed on
`x86_64` and `GenuineIntel`. The capture rejected a redirect tuple with
`SOURCE_SIGNATURE_INVALID` and message
`SOURCE_SIGNATURE_INVALID: redirect identity mismatch`. It wrote no CAS
object and left the HTTP response set empty. The capture attempt ID is
`4dbda6d0ef6c10406b1a06452c22f5ca1df16893ec4bdae709f7a609b5d0f36f`.
The capability receipt is consumed. No V147 retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v38/failed-attempts/HOST_I-V147-4dbda6d0-failure.json`
with SHA-256
`11a6cdfeca92e4fea5a4b8511cb819c4f546ddd33cfb9889ded0519896c7ba75`.

## Root cause

The V38 producer validates each declared redirect against its exact HTTP
status, source host, destination host, and destination path. When any field
differs, `downloadExpected` returns only `redirect identity mismatch`. The
consumed V147 diagnostic therefore does not identify the source row, redirect
ordinal, expected tuple, or sanitized observed tuple. It cannot justify a
locator or redirect repair. Guessing a tuple would weaken the fail-closed
transport contract.

The read-free diagnostic is
`reports/v1_0/provenance/native-toolchain-v38/diagnostics/listed-redirect-identity-mismatch-v148.v1.json`
with SHA-256
`d1dbba1dc9949749fb2d6c0a55140789baa9a8aa2c6f8eb1667892eafac6f584`.
It is repair diagnosis only. It performs no network read and is not capture,
qualification, or promotion evidence.

## Selected repair

V39 creates recipe V25 from recipe V24 and command registry V24 from registry
V23. It changes no source row, locator, redirect, terminal identity, byte
count, digest, authentication object, authentication mode, derivation rule,
or executable topology.

For a listed redirect identity mismatch, the producer now emits the source ID,
object ID, redirect ordinal, expected redirect count, observed HTTP status,
sanitized observed source and destination URLs, and the expected status, source
host, destination host, and destination path. URL sanitization preserves only
scheme, host, and path. It omits query and user information. Redirect
acceptance remains unchanged and fail closed.

Only command-registry rows 2 and 14 move from the recipe V24 schema role to the
recipe V25 schema role. The new identities prevent a V38 producer or consumed
V147 receipt from being accepted as V39 evidence.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v25.json
recipe_file_sha256=a6eb2592d0cb9d2f0cb801ba93399d7a62a8ae0d8947c816c784a2aec9f70127
recipe_id=1cf3a66185a15f375455757ecbe3dc1aa9046450aafbad433491ca708cca1339
registry_path=docs/release/v1_0/native-command-source-registry.v24.json
registry_file_sha256=877aea3066104fdac5bb7165cf55ae0aefb9a8419885dff0df52ad777177bf1f
registry_id=f10b95027385c23092c8a194775bd57c9dc9094359da5b222d5038f59f546cc0
capture_command_row_id=724162e67b2870ce0a28aa33d8d9ba380ebc8842354b97631aa41f6e6efc3178
verifier_command_row_id=f4eaa52fa16af50ef6a9e5e8394ce3de5c4b9a4d4e3200be3bd14eff26167854
destination_set_sha256=99aacbfabf782d1830dd1783c3813101197fe6f66d666fce0bf914ff5a3ca98a
intel_output=reports/v1_0/provenance/native-toolchain-v39/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v39/source-amd
```

## Invalidation and recovery

V39 invalidates V1-000A evidence and every descendant that depends on the
source lock. It preserves unrelated implementation and predecessor authority.

All thirty consumed `HOST_I` receipt attempts remain forbidden. A separate
Product V148 authority must issue a fresh `HOST_I` receipt that binds the V39
recipe, registry, destination set, network policy, credential-absence proof,
repository-absence proof, and single-DNS-resolution rule. If that capture
fails on a listed redirect identity mismatch, its diagnostic must supply the
exact sanitized expected and observed context before a locator or redirect
successor is selected.

V39 does not supply a site receipt, successful source capture, pair
verification, source lock, compiler build, host qualification, equality,
release, publication, credential, signature, or legal evidence. AMD remains
blocked until Intel succeeds. No external publication is authorized.
