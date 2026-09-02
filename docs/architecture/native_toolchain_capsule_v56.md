# Native Toolchain Capsule V56

Native V56 is the exact MarkupSafe provenance byte-and-digest authority
successor to Native V55.

## Evidence boundary

The Product V164 Intel capture used one fresh, independently verified,
non-fixture receipt. It failed closed with `SOURCE_ARTIFACT_SIZE_MISMATCH` for
public source `SL-MARKUPSAFE-3_0_3` and public authentication object
`AUTH-MARKUPSAFE-3_0_3-PROVENANCE`.

The sealed diagnostic reported expected size `9208`, expected SHA-256
`826b5d3da9af488e8d4100ba99cdf202a876a5040f9c050e47d6d451f42507b9`,
received size `9209`, and received SHA-256
`43f66187fa869ff07def03bcb3745812d3139e4141a21a1f0908d7effc020315`.
The response set and CAS stayed empty. The receipt is consumed. No retry is
permitted.

The sealed inputs are:

- `reports/v1_0/provenance/native-toolchain-v55/failed-attempts/HOST_I-V164-e4bc3d39-failure.json`
- `reports/v1_0/provenance/native-toolchain-v55/diagnostics/markupsafe-provenance-artifact-authority-repair-v165.v1.json`

Neither input is promotion or qualification evidence. No diagnostic network
read was used.

## Decision

The active decision is `TD-010F-A8-PRODUCT-CAPSULE-V56`.

Native V56 changes only the existing MarkupSafe 3.0.3 PyPI provenance object.
It binds that object to `9209` bytes and received SHA-256 `43f66187...0315`.
The public source ID, public object ID, origin, path, signer identity, and
`PEP_740_DSSE_REKOR_FULCIO_CT_V1` authentication mode stay unchanged.

The next capture still must validate the full PEP 740 DSSE, Rekor, Fulcio, and
certificate-transparency authority before it can accept the source. A new
mismatch or any cryptographic failure remains fail closed. Native V56 does not
change a source URL, network policy, redirect acceptance, authentication
profile, or payload-validation rule.

Native V55 remains immutable and historical.

## Active identities

- recipe: `docs/release/v1_0/native-bootstrap-recipe.v42.json`
- recipe SHA-256: `b03626f33e8d1c832590db7fdc350f19762c718f601548c6ecd3dfd244bd69cf`
- recipe ID: `085cdb4c83d9d686c3f1a23527164c1c6a7ea1776b3f0961ed33a3b2edb42c1a`
- command registry: `docs/release/v1_0/native-command-source-registry.v41.json`
- command registry SHA-256: `a356a9dd873abd93d95d163ddf7ef3f9deaae749a388675defa747a5233d5607`
- command registry ID: `2b7144470a90739b3a6a8b6902b1ca3c54a0459f6826a74def262cda3b990cac`
- capture row ID: `176a36bcfbdd8ddd8c8b0b11a619dc7668c2dd715062c2ba54072ca0c46cfedd`
- pair-verifier row ID: `5f78a32e75d859c57aab9f77d53d21c8ce9a1ffdfa6633f2947e4fdd00f4490d`
- destination set SHA-256: `ce795ddde8bdf1c8837b7b99788c537109b1ff5ae7119ffccbcfbd7bcdda69d8`
- Intel output: `reports/v1_0/provenance/native-toolchain-v56/source-intel`
- AMD output: `reports/v1_0/provenance/native-toolchain-v56/source-amd`

Recipe V42 preserves every Native V55 literal acquisition row and derivation
rule except the exact MarkupSafe provenance object byte count and digest.
Registry V41 changes only the capture and pair-verifier recipe schema roles
from V41 to V42. The executable topology is unchanged.

## Capture boundary

The consumed V164 receipt must never be reused. A future Intel capture needs a
separate Product V165 authority generation and one fresh, independently
verified, non-fixture receipt. Exactly one capture is permitted per receipt.
AMD must not start until Intel succeeds.

No external publication is authorized.
