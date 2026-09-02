# Native toolchain capsule V46

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V46`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v45.md`

Parent SHA-256: `4c2f3d4c6ee319199e813aaecf7a5043326d564311d45aea2e43126681d7dc43`

## Reproduced counterexample

The single Product V154 `HOST_I` capture used Native V45. It reached the exact
second detached-signature redirect. The redirect had the frozen source,
destination, status, exact eight-key set, valid base AWS SigV4 fields, and
exact detached-signature content disposition. Its response content type was
the exact bounded profile `APPLICATION_PGP_SIGNATURE`. Native V45 required
`application/octet-stream`, classified the combined query as `OTHER`, and
rejected it fail closed.

The capture attempt ID is
`5a08c6326b33145b8867c4076b4b99b378d8cfe00f3412478c1b5cf9a82711e3`.
The capability receipt is consumed. No V154 retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v45/failed-attempts/HOST_I-V154-5a08c632-failure.json`
with SHA-256
`c21e33d6fe7edb7d8871bc65e4cec1aeaa41b394f02ea8faf0a396de86b5dd6f`.

## Diagnosis

V154 removes the remaining value ambiguity. The exact key set, base SigV4
fields, and response content disposition match Native V45. Only the response
content type differs, and its sanitized value is the standard exact media type
`application/pgp-signature`. Raw presigned query values were not recorded.

The read-free diagnosis is
`reports/v1_0/provenance/native-toolchain-v45/diagnostics/wayland-signature-pgp-content-type-v155.v1.json`
with SHA-256
`582d2d68617427ad71328270b90af3c8f313e088c7b47d6bdcd37487088f2163`.
It is repair evidence only. It is not capture, qualification, or promotion
evidence.

## Selected repair

V46 creates recipe V32 from recipe V31 and command registry V31 from registry
V30. It changes no source row, locator, redirect tuple, expected byte count,
expected digest, authentication object, authentication mode, derivation rule,
executable topology, archive query profile, or payload validation.

Only the active V46 exact `SL-WAYLAND-1_25` detached-signature second redirect
may use the exact response content type `application/pgp-signature`. The
existing exact `application/octet-stream` value remains accepted for that same
tuple. Native V45 historical replay keeps its earlier content-type rule.

The exact eight-key set, valid base AWS SigV4 fields, exact signature filename,
source path, destination path, hosts, status, no-user-information rule, and
no-fragment rule remain mandatory. Parameters, mixed content types, missing or
duplicate keys, other filenames, other paths, and other media types remain fail
closed. The 566-byte signature still must match its frozen SHA-256 and pass
OpenPGP verification.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v32.json
recipe_file_sha256=361857d9d5bdef0379086f79f917dfee9b7a4da0ee14a9dbbe60a5eb85b00eff
recipe_id=8409a506bdad49c569cdcb95cc519a0d14dc4524ccc189a900b639b19dda6e58
registry_path=docs/release/v1_0/native-command-source-registry.v31.json
registry_file_sha256=ecb822ca379763cc408d57db540ed41dc1f32e9afb324d7cc8bac73e2b8d2a50
registry_id=942eabeaeba94950aea60362e3dbc6b9405839c230f80ccdaa449f6984892638
capture_command_row_id=cf5f40cbfd58be658f73e06ca06b84c0a79c8a1bdc326d4347cc34f0e29c0903
verifier_command_row_id=ebbf088e725882d7f5dc423a48f97fdf598c64ef7977b427ad2804cb9da1972a
destination_set_sha256=63fad95257548adcac6545ee150bc9207c7bc5159ebf91206588d8e4ec338282
intel_output=reports/v1_0/provenance/native-toolchain-v46/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v46/source-amd
```

## Invalidation and recovery

V46 invalidates V1-000A evidence and every source-lock descendant. It preserves
unrelated implementation and immutable predecessor authority.

All thirty-seven consumed `HOST_I` receipt attempts remain forbidden. A
separate Product V155 authority must issue one fresh non-fixture `HOST_I`
receipt bound to the V46 recipe, registry, destination set, isolation proofs,
and single-DNS-resolution rule. It permits one capture only.

V46 does not supply a receipt, successful capture, pair verification, source
lock, compiler build, host qualification, equality, release, publication,
credential, signature, or legal evidence. AMD remains blocked until Intel
succeeds. No external publication is authorized.
