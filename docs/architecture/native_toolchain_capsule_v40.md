# Native toolchain capsule V40

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V40`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v39.md`

Parent SHA-256: `9d10be4425b14fec9ec354db40b2e550ff606281f410aa2ca193ce135e67daeb`

## Reproduced counterexample

The single Product V148 `HOST_I` capture used Native V39. Preflight passed on
`x86_64` and `GenuineIntel`. The capture rejected redirect ordinal 1 for
`SL-WAYLAND-1_25` with `SOURCE_SIGNATURE_INVALID`. The observed status, source
host, destination host, and destination path equal the frozen redirect tuple.
V39 did not report whether the remaining mismatch was user information, a
fragment, or a query. It wrote no CAS object and left the HTTP response set
empty. The capture attempt ID is
`6350a49c5216473f20de8708b3184e2a3f736371b53d3e71ef2cab030f8013f7`.
The capability receipt is consumed. No V148 retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v39/failed-attempts/HOST_I-V148-6350a49c-failure.json`
with SHA-256
`b539c87811bd7be1656e7912e97f1af9c39c93425ee2176b0023f1577a32c12e`.

## Diagnosis

Observed fact: the complete visible redirect tuple matches the frozen row.

Source inspection shows that V39 can still reject that redirect only because
the destination has user information, a fragment, or a non-GitHub query.
Object storage can use an AWS Signature Version 4 query to authorize an exact
object URL. V39 omitted the query shape, so the AWS SigV4 cause remains an
inference rather than a captured fact.

The read-free diagnosis is
`reports/v1_0/provenance/native-toolchain-v39/diagnostics/wayland-sigv4-redirect-query-v149.v1.json`
with SHA-256
`8c65ed311bec59b004a064dcfc8152d3b0c649012c0b546ae004b9be144b3ab5`.
It is repair diagnosis only. It performs no network read and is not capture,
qualification, or promotion evidence.

## Selected repair

V40 creates recipe V26 from recipe V25 and command registry V25 from registry
V24. It changes no source row, locator, visible redirect tuple, terminal
identity, byte count, digest, authentication object, authentication mode,
derivation rule, or executable topology.

The producer accepts a query only for source `SL-WAYLAND-1_25`, HTTP status
302, the frozen second-redirect source host, and the exact frozen object-storage
host and path. The query must have exactly one non-empty value for each of six
keys: `X-Amz-Algorithm`, `X-Amz-Credential`, `X-Amz-Date`, `X-Amz-Expires`,
`X-Amz-Signature`, and `X-Amz-SignedHeaders`. The algorithm must be
`AWS4-HMAC-SHA256`. The signed header set must be exactly `host`. The credential
scope, UTC timestamp, bounded expiry, and lowercase 256-bit hexadecimal
signature must be structurally valid. Extra, missing, empty, duplicated, or
malformed query fields remain rejected. User information and fragments remain
rejected.

If a listed redirect still fails, the diagnostic preserves the V39 sanitized
expected and observed identity and adds only safe shape data: user-information
and fragment presence, query presence, an enum query profile, pair and key
counts, and a SHA-256 digest of sorted query key names. It never records query
values.

Only command-registry rows 2 and 14 move from the recipe V25 schema role to the
recipe V26 schema role. The new identities prevent a V39 producer or consumed
V148 receipt from being accepted as V40 evidence.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v26.json
recipe_file_sha256=cad95d61c58ad7789f2b0c84065031f66fcaa8447c83978faa72144895eadafe
recipe_id=4bc261a0b41e1b400355b0b2b84ae2672c6114a1346aa86deda1fa3cbaed55c9
registry_path=docs/release/v1_0/native-command-source-registry.v25.json
registry_file_sha256=4761f1664ca54b45b7edda3ee33b5e4227caf82a6eb7b7b01385d37a6518732e
registry_id=312b264c576a2d320bc23b85ea1a37f58585441d059a00b701f5ded99462b7bb
capture_command_row_id=1c904051556256d9ec6bc0e6a423d1b39d1c448a47c4b63a30a39f5290abcb3f
verifier_command_row_id=07543f6e34521ff05269b9e6eafe005afa373a7114013cadbc1c5664c3456c0e
destination_set_sha256=7d740c7f917e5267440ed62dfcd3b0e11047f92dcb49997482433d73ed4e9f1b
intel_output=reports/v1_0/provenance/native-toolchain-v40/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v40/source-amd
```

## Invalidation and recovery

V40 invalidates V1-000A evidence and every descendant that depends on the
source lock. It preserves unrelated implementation and predecessor authority.

All thirty-one consumed `HOST_I` receipt attempts remain forbidden. A separate
Product V149 authority must issue a fresh `HOST_I` receipt that binds the V40
recipe, registry, destination set, network policy, credential-absence proof,
repository-absence proof, and single-DNS-resolution rule. That receipt permits
one capture only.

V40 does not supply a site receipt, successful source capture, pair
verification, source lock, compiler build, host qualification, equality,
release, publication, credential, signature, or legal evidence. AMD remains
blocked until Intel succeeds. No external publication is authorized.
