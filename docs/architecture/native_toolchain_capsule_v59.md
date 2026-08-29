# Native Toolchain Capsule V59

Native V59 is the exact live-bootstrap archive-root successor to Native V58.

## Evidence boundary

The Product V167 Intel capture used one fresh, independently verified, non-fixture receipt. It captured the literal live-bootstrap repository source. Plan expansion then failed closed with `CAPTURE_PLAN_EXPANSION_MISMATCH: live-bootstrap manifest absent`.

The sealed inputs are:

- `reports/v1_0/provenance/native-toolchain-v58/failed-attempts/HOST_I-V167-bace5c4c-failure.json`
- `reports/v1_0/provenance/native-toolchain-v58/diagnostics/live-bootstrap-archive-root-successor-v168.v1.json`

The failed attempt's response set and CAS stayed empty. Its receipt is consumed. No retry with that receipt is permitted. AMD did not start. No external publication occurred.

An exact preserved copy of the captured source archive has 627054 bytes and SHA-256 `382fc4f0b4fc6617935c6173f82260e7a705332d6e825200be90f1fa81116214`. All 734 regular files are under `live-bootstrap-9a268c4c39cae952b268bc86da342be2175f03d4/`. The manifest is `live-bootstrap-9a268c4c39cae952b268bc86da342be2175f03d4/steps/manifest`.

The V58 rule bound `manifest_path=steps/manifest`. The archive reader preserved the authenticated GitHub archive root. The derivation code looked up the repository-relative path without first resolving that exact root. The manifest bytes were present, but the lookup key was not.

## Decision

The active decision is `TD-010F-A8-PRODUCT-CAPSULE-V59`.

Native V59 adds one parameter to the exact `LIVE_BOOTSTRAP_REACHABLE_SOURCE_CLOSURE_V1` rule:

`archive_root=live-bootstrap-9a268c4c39cae952b268bc86da342be2175f03d4`

The capture tool and the source-disjoint verifier require that exact value for V59. They strip it before resolving `steps/manifest` and step source files. They reject an invalid root, a member outside the root, a path collision after stripping, an empty root, or a missing manifest. They do not infer or accept an arbitrary prefix.

A focused offline replay with the exact preserved archive derived 283 source rows through `gcc-10.5.0`. No network read was needed for that proof.

All 47 literal acquisition rows stay byte-identical. The live-bootstrap repository URL, source archive bytes and digest, mirror origin, mirror policy, cut step, network policy, and executable topology stay unchanged. Historical recipes keep their original path rules and remain immutable.

## Active identities

- recipe: `docs/release/v1_0/native-bootstrap-recipe.v45.json`
- recipe SHA-256: `ff6cb34a2221fadfff19bf15408d0be99388121906c3009174941f8599bfe930`
- recipe ID: `0658b0fbb9b2c2e7972ab47adf6266d3f61df5e72e411d9e85d346edc793b9a7`
- command registry: `docs/release/v1_0/native-command-source-registry.v44.json`
- command registry SHA-256: `2855e13318b9dc10ff9b376eeb52926d8a4c1d21c314947cff45b402cdbbc50d`
- command registry ID: `88e098b7eb466dbc7477231626b646577ffaa45c234d65681988f1d2c508153b`
- capture row ID: `ca35d7b94b0e99ffda5a71f9290a9542609f96215ef208031f4793c8f86cbe1b`
- pair-verifier row ID: `15668bd336cf5f77a804e15176d687ebb75ba9ace37b20e1c13c0515ffcd9d26`
- destination set SHA-256: `fcc6ee233f416c97947488b395a78e17fa57626986d81b50f5da49a4cd6592bf`
- Intel output: `reports/v1_0/provenance/native-toolchain-v59/source-intel`
- AMD output: `reports/v1_0/provenance/native-toolchain-v59/source-amd`

Recipe V45 changes only the active decision and generation, the live-bootstrap derivation rule identity, and the registry binding from Native V58. Registry V44 changes only the capture and pair-verifier recipe schema roles from V44 to V45.

## Capture boundary

The consumed V167 receipt must never be reused. A future Intel capture needs a separate Product V168 authority generation and one fresh, independently verified, non-fixture receipt. Exactly one capture is permitted per receipt. AMD must not start until Intel succeeds.

No external publication is authorized.
