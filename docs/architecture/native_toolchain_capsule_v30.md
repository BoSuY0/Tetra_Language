# Tetra v1 Native Toolchain Capsule V30

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V30`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v29.md`

Parent SHA-256: `2cbbbf74102644913993bfb7f839a22823114eb29da18ae003ec4a0cedf491a6`

## Reproduced counterexample

The single V131 HOST_I source-capture attempt used the V29 producer. Preflight
passed on `x86_64` and `GenuineIntel`. Capture reached the network and failed
with `SOURCE_SIGNATURE_INVALID` and message `HTTP terminal identity mismatch`.
It wrote no CAS object and finalized no network response row. The capture
attempt ID is
`4ad8699e575875b8ebf887e4491ff2568da8f74274b69ea5b9edca44453b5bac`.
The capability receipt is consumed. No V131 retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v29/failed-attempts/HOST_I-V131-4ad8699e-failure.json`
with SHA-256
`3c05d0fd9f79f6b4d3c413da850f57c3e6bc9a930bb60b13ff010de993f71c18`.

## Root cause

The V29 producer returned a generic terminal-identity error before it rendered
the response set. The error did not identify the source, authentication
object, redirect ordinal, expected redirect count, HTTP status, or terminal
scheme, host, and path. The consumed attempt therefore cannot support an
exact network-identity repair. The underlying network failure remains
unknown. Guessing or reusing the consumed receipt is forbidden.

The diagnostic is
`reports/v1_0/provenance/native-toolchain-v29/diagnostics/http-terminal-identity-v132.v1.json`
with SHA-256
`42308bd4e018757006a796ad9278e942ecf54fbbce638d63ecf6b99b0d207cc0`.
It reuses only the V131 failure. It performs no new source capture and is not
qualification or promotion evidence.

## Selected repair

V30 creates recipe V16 from recipe V15 and command registry V15 from registry
V14. It changes no source row, locator, redirect, authentication object,
authentication mode, derivation rule, executable topology row, lane row, or
test row. Recipe and registry identities advance so that a fresh receipt must
bind the diagnostic-capable producer generation.

When the terminal response does not match the expected redirect count or HTTP
200 status, the producer now binds these fields in the failure diagnostic:
source ID, object ID, redirect ordinal, expected redirect count, status, and
terminal scheme, host, and escaped path. It never includes the query or user
information. This prevents signed release-asset query data from entering a
failure artifact. The terminal acceptance policy does not change.

Only command-registry rows 2 and 14 move from the recipe V15 schema role to
the recipe V16 schema role. All exact V29 OpenPGP policies remain unchanged.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v16.json
recipe_file_sha256=79991c0b0c8106778acb826e9b2170f9f0a41a86df9eaa4c8d3506d384322456
recipe_id=63664e0960615d0ec74a267b74712577086df12194567d2acb36e3d893181ace
registry_path=docs/release/v1_0/native-command-source-registry.v15.json
registry_file_sha256=2b15bc2c72cda8ed36412ba896356a8cf32873e936a0c9d3fc323a1ac54f11ba
registry_id=a7e023facb8fa55625fd466e5dd4d2fee2591f73f32eb8aedb86da332998a62d
capture_command_row_id=b59248708d03b4343a154accfb2b15ebf7bc097b65fd6b6990d9e0ab69172462
verifier_command_row_id=517764b49149d38d305069b79f7796d5f5c81e5c7f1dc5fafb980f2c447dc9a1
destination_set_sha256=0ea0b9395a02c6790c81ccf3d7d3c3c72ef23551d2a127a69cab42b6cb990335
intel_output=reports/v1_0/provenance/native-toolchain-v30/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v30/source-amd
```

## Invalidation and recovery

V30 invalidates V1-000A evidence and every descendant that depends on the
source lock. It preserves unrelated implementation and predecessor authority.

All fourteen consumed HOST_I receipt attempts remain forbidden. A separate
authority must issue a fresh HOST_I receipt that binds the V30 recipe,
registry, destination set, network policy, credential-absence proof,
repository-absence proof, and single-DNS-resolution rule. A V30 failure must
identify the exact terminal context before any behavioral successor is chosen.

V30 does not supply a site receipt, successful source capture, pair
verification, source lock, compiler build, host qualification, equality,
release, publication, credential, signature, or legal evidence. No external
publication is authorized.
