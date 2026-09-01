# Native Toolchain Capsule V55

Native V55 is the fail-closed artifact-size received-digest diagnostic
successor to Native V54.

## Evidence boundary

The Product V163 Intel capture used one fresh, independently verified,
non-fixture receipt. It failed closed with `SOURCE_ARTIFACT_SIZE_MISMATCH` for
public source `SL-MARKUPSAFE-3_0_3` and public authentication object
`AUTH-MARKUPSAFE-3_0_3-PROVENANCE`.

The sealed diagnostic reported expected size `9208` and received size `9209`.
The response set and CAS stayed empty. The receipt is consumed. No retry is
permitted. The diagnostic did not report the received SHA-256, so the evidence
is not sufficient for a safe MarkupSafe provenance authority repair.

The sealed inputs are:

- `reports/v1_0/provenance/native-toolchain-v54/failed-attempts/HOST_I-V163-4d2d6e58-failure.json`
- `reports/v1_0/provenance/native-toolchain-v54/diagnostics/source-artifact-digest-diagnostic-v164.v1.json`

Neither input is promotion or qualification evidence. No diagnostic network
read was used.

## Decision

The active decision is `TD-010F-A8-PRODUCT-CAPSULE-V55`.

Native V55 changes only the stage-reader size-mismatch diagnostic. It appends
the received SHA-256 that the reader already computes before the size check.
The diagnostic keeps the public source ID, public object ID, expected byte
count, and received byte count from V54.

The diagnostic does not add a URL, query value, credential, or payload byte.
It does not change network authority, payload authority, source acquisition,
redirect acceptance, response-override acceptance, authentication, or payload
validation.

Native V54 remains immutable and historical.

## Active identities

- recipe: `docs/release/v1_0/native-bootstrap-recipe.v41.json`
- recipe SHA-256: `01143b6bfa1644d03835b48b1d51d518499f6066f1acca9748378666a4d489b9`
- recipe ID: `8afd8426659a4b85a6fba9779f2d7ff04625230f3d1dc3eed40d373d003018e9`
- command registry: `docs/release/v1_0/native-command-source-registry.v40.json`
- command registry SHA-256: `9cc1cede8afe902a74a4ce4d7a75bbd7126ca98a40e3eecdb72d15f0e082da66`
- command registry ID: `db870389b2c04153bc16dfa2f518a800da1548568b32f0582a6fc8451513242e`
- capture row ID: `2c80e56ec31458b3e8593dd04413d6068b7cd04b419dd3b579e6263d5ecd9520`
- pair-verifier row ID: `c7c00a6acefaf0f1422debf43598b5292705cecc93c49a8aeacd5c2225e0d54c`
- destination set SHA-256: `047e0353979b5efc2921d4846b5a15f25b0659c20c85dfab2086f1a06c489cfa`
- Intel output: `reports/v1_0/provenance/native-toolchain-v55/source-intel`
- AMD output: `reports/v1_0/provenance/native-toolchain-v55/source-amd`

Recipe V41 preserves every Native V54 literal acquisition row and derivation
rule. Registry V40 changes only the capture and pair-verifier recipe schema
roles from V40 to V41. The executable topology is unchanged.

## Capture boundary

The consumed V163 receipt must never be reused. A future Intel capture needs a
separate Product V164 authority generation and one fresh, independently
verified, non-fixture receipt. Exactly one capture is permitted per receipt.
AMD must not start until Intel succeeds.

No external publication is authorized.
