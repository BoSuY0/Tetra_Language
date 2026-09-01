# Native Toolchain Capsule V62

Native V62 is the canonical transport-observation number successor to Native V61.

## Evidence boundary

The Product V170 Intel capture used one fresh, independently verified, non-fixture receipt. The source transports and authentication completed, but final artifact construction failed closed with `SOURCE_ATTESTATION_INVALID: TRANSPORT_OBSERVATION_MISMATCH`.

The sealed inputs are:

- `reports/v1_0/provenance/native-toolchain-v61/failed-attempts/HOST_I-V170-46592be7-failure.json`
- `reports/v1_0/provenance/native-toolchain-v61/diagnostics/transport-observation-number-successor-v171.v1.json`

The failed attempt did not publish a response set or CAS manifest. Its receipt is consumed. No retry with that receipt is permitted. AMD did not start. No external publication occurred.

The failure came from a local representation mismatch. All three transport-row reindex paths replaced decoded JSON numbers with Go `int` values. The final validator accepts only canonical `json.Number` unsigned decimals. It rejected the first affected observation before writing success artifacts. The sealed failure does not identify one transport as the first rejected row, so the repair covers all three reindex paths.

## Decision

The active decision is `TD-010F-A8-PRODUCT-CAPSULE-V62`.

Native V62 uses one helper for every literal, authentication, smart-HTTP, and derived transport observation. The helper:

1. Assigns the next sequential ordinal as canonical `json.Number` decimal text.
2. Assigns the same canonical number to `attempt`.
3. Recomputes the observation row identity after both assignments.
4. Appends the row only after the canonical identity exists.

The helper does not change transport requests, redirect profiles, network policy, source bytes, source digests, authentication, derivation, content deduplication, CAS accounting, or the source-disjoint verifier.

All 47 literal acquisition rows stay byte-identical. All three derivation rules stay byte-identical. Historical recipes remain immutable.

## Active identities

- recipe: `docs/release/v1_0/native-bootstrap-recipe.v48.json`
- recipe SHA-256: `d1e6077ed5f360d49da35ebf315d5bf570b03da591c4654f71763f24174978d4`
- recipe ID: `a524d4e9fd83bdaac06afbb020f3fd0c286e5ecee67e4f09eddaaa278c75597f`
- command registry: `docs/release/v1_0/native-command-source-registry.v47.json`
- command registry SHA-256: `0359211bf9e9a9f25b7d260046612a0e731f9bbbddb8f0a6997a64bfaf59bafd`
- command registry ID: `028b65f126cff88f16091566d2afd2c412e17f8b2206064de5eead9d740757eb`
- capture row ID: `cba436dc35fc3f0c54c80b426b59e589cdb575a698deccc3934dc4f9e0136f89`
- pair-verifier row ID: `3dc7230fada60b576d0f33ccddf8467236d03f280dbed2841fa78869cb43d7c8`
- destination set SHA-256: `7c216c0496852d08141eb0f28fcaf23623fcac5bd05ee136a554c018a05062d5`
- Intel output: `reports/v1_0/provenance/native-toolchain-v62/source-intel`
- AMD output: `reports/v1_0/provenance/native-toolchain-v62/source-amd`

Recipe V48 changes only the active decision, generations, and command-registry binding from Native V61. Registry V47 changes only the capture and pair-verifier recipe schema roles from V47 to V48.

## Capture boundary

The consumed V170 receipt must never be reused. A future Intel capture needs a separate Product V171 authority generation and one fresh, independently verified, non-fixture receipt. Exactly one capture is permitted per receipt. AMD must not start until Intel succeeds.

No external publication is authorized.
