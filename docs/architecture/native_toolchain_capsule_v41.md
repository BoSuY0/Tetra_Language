# Native toolchain capsule V41

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V41`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v40.md`

Parent SHA-256: `f974f6767a9469314ec6a4b859a2a0c2ff970cf1e24606ff39eb4df965d3ac22`

## Reproduced counterexample

The single Product V149 `HOST_I` capture used Native V40. The capture rejected
redirect ordinal 1 for `SL-WAYLAND-1_25` with `SOURCE_SIGNATURE_INVALID`.
Status 302, both hosts, and the exact escaped destination path matched the
frozen row. User information and a fragment were absent. The query was valid,
had eight pairs and eight unique keys, but did not match the strict six-key V40
profile. Its sorted key-set SHA-256 was
`b2719c5e7363895b48a1905348bb64ce60e93e87fc3eb4ec01299cacabd6fcf9`.
The capture attempt ID is
`d68f596f8aff48076ecbc36d117a0e0d7ac9b075551677bd9bbb87b264a7eb2c`.
The capability receipt is consumed. No V149 retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v40/failed-attempts/HOST_I-V149-d68f596f-failure.json`
with SHA-256
`af41eeb33130e9e4eea07351e8359e99ce8b80ceb3610cbcff676449daee4b19`.

## Diagnosis

The producer computes the key-set digest by sorting decoded key names, joining
them with LF, and hashing those bytes. Offline reconstruction gives one exact
match for the six V40 SigV4 keys plus `response-content-disposition` and
`response-content-type`. No query value was recorded or reconstructed.

The read-free diagnosis is
`reports/v1_0/provenance/native-toolchain-v40/diagnostics/wayland-sigv4-response-overrides-v150.v1.json`
with SHA-256
`250d8f9d23075257396a410bdff8343f776e1bd7b3a84d0901074fca386765f0`.
It is repair evidence only. It is not capture, qualification, or promotion
evidence.

## Selected repair

V41 creates recipe V27 from recipe V26 and command registry V26 from registry
V25. It changes no source row, locator, visible redirect tuple, terminal
identity, expected byte count, expected digest, authentication object,
authentication mode, derivation rule, or executable topology.

The six-key V40 profile remains exact. V41 adds one exact eight-key profile for
the same `SL-WAYLAND-1_25` redirect tuple. It requires the six structurally
valid SigV4 keys plus exactly one non-empty `response-content-disposition` and
`response-content-type`. The disposition must be `attachment`, with no control
characters and with at most the exact Wayland archive filename. The content
type must be `application/octet-stream` or `application/x-xz`, without
parameters. Raw key names must be canonical. Extra, missing, empty, duplicated,
encoded-alias, malformed, user-information, fragment, host, path, status, or
source changes remain rejected. The downloaded payload still must match its
frozen byte count and SHA-256.

Only command-registry rows 2 and 14 move from recipe V26 to recipe V27. The
new identities prevent a V40 producer or consumed V149 receipt from being
accepted as V41 evidence.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v27.json
recipe_file_sha256=7cfffd323c6b4c0e931ea77188f1b6cbaf5f3f597ea89600027309b77b64caa4
recipe_id=2b6b24f591722efd0cbdf37265aeafcd1a918ea6f7f3de2b9bceea96316fd49d
registry_path=docs/release/v1_0/native-command-source-registry.v26.json
registry_file_sha256=aa63b3317e71c9140f49ffbd8441503836e74750bc541de64f6225b744dc5980
registry_id=f43fa7a107105b51a855ae4fa75140f4bca4e11047a606c5d33b121d1aeffcc3
capture_command_row_id=3dde449daefd52abd038eacdb86b2744072d2f830d01e2f41d974d19a3b1d315
verifier_command_row_id=f2a2d82e3b52537cd38d4975d67ddf254845b2fd8ca15722f38ec37fe5d875b7
destination_set_sha256=59576f8dcb5cb08e36e7b5f8a7eef7db09074a78d458e8fde5d79d8de290fa2d
intel_output=reports/v1_0/provenance/native-toolchain-v41/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v41/source-amd
```

## Invalidation and recovery

V41 invalidates V1-000A evidence and every source-lock descendant. It
preserves unrelated implementation and immutable predecessor authority.

All thirty-two consumed `HOST_I` receipt attempts remain forbidden. A separate
Product V150 authority must issue one fresh non-fixture `HOST_I` receipt bound
to the V41 recipe, registry, destination set, isolation proofs, and
single-DNS-resolution rule. It permits one capture only.

V41 does not supply a receipt, successful capture, pair verification, source
lock, compiler build, host qualification, equality, release, publication,
credential, signature, or legal evidence. AMD remains blocked until Intel
succeeds. No external publication is authorized.
