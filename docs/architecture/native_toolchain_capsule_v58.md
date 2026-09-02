# Native Toolchain Capsule V58

Native V58 is the bounded complete-response and cryptographic stable-core successor to Native V57 for the packaging PEP 740 provenance object.

## Evidence boundary

The Product V166 Intel capture used one fresh, independently verified, non-fixture receipt. It failed closed with `SOURCE_ARTIFACT_SIZE_MISMATCH` for public source `SL-PACKAGING-26_2` and public authentication object `AUTH-PACKAGING-26_2-PROVENANCE`.

The capture reader recorded 9602 bytes after an expected 9601 bytes. The reader limit was expected bytes plus one. Therefore, the recorded SHA-256 identifies a limited prefix. It does not identify a complete provenance response. The complete response byte count and SHA-256 remain unknown. Exact whole-object rebinding to the observed digest is unsafe.

The sealed inputs are:

- `reports/v1_0/provenance/native-toolchain-v57/failed-attempts/HOST_I-V166-96de8371-failure.json`
- `reports/v1_0/provenance/native-toolchain-v57/diagnostics/packaging-provenance-bounded-cryptographic-successor-v167.v1.json`

The V166 response set and CAS stayed empty. Its receipt is consumed. No retry is permitted. Neither input is promotion or qualification evidence. No diagnostic network read was used.

## Decision

The active decision is `TD-010F-A8-PRODUCT-CAPSULE-V58`.

Native V58 changes only the exact packaging 26.2 provenance object profile. It captures the complete response under an exact 16 MiB maximum. It records the actual complete byte count and SHA-256 in CAS and capture evidence. A zero-byte or oversized response fails closed.

For this exact profile, the authentication object's `bytes` field is the maximum accepted response size, not an exact response size. Its `sha256` field is the exact canonical stable-core SHA-256: `bba2287b34d7d9b4f5adce5bb0d8179d53a0d50d9abf17f57f76d82e1eede212`. No other authentication profile gives those fields these meanings.

The stable core excludes only the Rekor transparency entry's dynamic `inclusionProof` member. The response must contain exactly one attestation bundle, one attestation, and one transparency entry with an `inclusionProof`. The verifier still validates that dynamic proof against the pinned Rekor key. It also keeps every prior PEP 740 check: DSSE signature, signed Rekor entry, checkpoint and inclusion path, Fulcio certificate chain, certificate transparency proof, publisher identity, and exact source subject digest.

The public source ID, public object ID, PyPI origin and path, packaging source archive bytes and digest, publisher identity, pinned Sigstore trust root, network policy, redirect policy, and all other acquisition rows stay unchanged. Native V58 does not weaken payload validation. Any stable-core change, malformed proof, cryptographic failure, or authority mismatch remains fail closed.

Each site receipt and CAS retain the actual complete MarkupSafe and packaging provenance response byte counts and SHA-256 values. The pair verifier permits actual identities to differ only for these two exact dynamic objects. It recomputes both stable cores from each CAS object and compares normalized digest evidence with every other object exact. It rejects a missing, duplicate, oversized, unauthorised, or stable-core-mismatched dynamic object.

Native V57 remains immutable and historical.

## Active identities

- recipe: `docs/release/v1_0/native-bootstrap-recipe.v44.json`
- recipe SHA-256: `b3e3e2490c768901d1090d71424996dd04ce6c768e0319e10b4b2f40b8eafe09`
- recipe ID: `a5d6c6695bc724818283d225f024bab55c0f88c39634cc3fa6645174546c7cf5`
- command registry: `docs/release/v1_0/native-command-source-registry.v43.json`
- command registry SHA-256: `7726a20e1b103e75325137a2078d57560c5d6463cd666254709ab44b28713d71`
- command registry ID: `240de6e4f85122c22db755a62fe8f8b3033d130c7342468674ec4372d3def93b`
- capture row ID: `23bbea54af5187a3d4e911fffed28ec0adb12bd7f122da39073b75fa943a994b`
- pair-verifier row ID: `3c9f7722738c105cf8a9514dfec0b7f46a6ef4b1cacb61c3c90cfdab07bf95fa`
- destination set SHA-256: `ce3d7b1d69a4d577c0d481b73fd47d009911408da4c6caa271556403049179aa`
- Intel output: `reports/v1_0/provenance/native-toolchain-v58/source-intel`
- AMD output: `reports/v1_0/provenance/native-toolchain-v58/source-amd`

Recipe V44 preserves every Native V57 literal acquisition row and derivation rule except the exact packaging provenance profile fields described above. Registry V43 changes only the capture and pair-verifier recipe schema roles from V43 to V44. The executable topology is unchanged.

## Capture boundary

The consumed V166 receipt must never be reused. A future Intel capture needs a separate Product V167 authority generation and one fresh, independently verified, non-fixture receipt. Exactly one capture is permitted per receipt. AMD must not start until Intel succeeds.

No external publication is authorized.
