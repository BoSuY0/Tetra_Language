# Native Toolchain Capsule V57

Native V57 is the bounded complete-response and cryptographic stable-core
successor to Native V56 for the MarkupSafe PEP 740 provenance object.

## Evidence boundary

The Product V165 Intel capture used one fresh, independently verified,
non-fixture receipt. It failed closed with `SOURCE_ARTIFACT_SIZE_MISMATCH` for
public source `SL-MARKUPSAFE-3_0_3` and public authentication object
`AUTH-MARKUPSAFE-3_0_3-PROVENANCE`.

The V164 diagnostic recorded 9209 bytes after an expected 9208 bytes. The
V165 diagnostic recorded 9210 bytes after an expected 9209 bytes. The capture
reader used a limit of expected bytes plus one in both cases. Therefore, both
recorded digests identify limited prefixes. They do not identify a complete
provenance response. The complete response byte count and SHA-256 remain
unknown. Exact whole-object rebinding to either observed digest is unsafe.

The sealed inputs are:

- `reports/v1_0/provenance/native-toolchain-v56/failed-attempts/HOST_I-V165-75892127-failure.json`
- `reports/v1_0/provenance/native-toolchain-v56/diagnostics/markupsafe-provenance-bounded-cryptographic-successor-v166.v1.json`

The V165 response set and CAS stayed empty. Its receipt is consumed. No retry
is permitted. Neither input is promotion or qualification evidence. No
diagnostic network read was used.

## Decision

The active decision is `TD-010F-A8-PRODUCT-CAPSULE-V57`.

Native V57 changes only the exact MarkupSafe 3.0.3 provenance object profile.
It captures the complete response under an exact 16 MiB maximum. It records
the actual complete byte count and SHA-256 in CAS and capture evidence. A zero
byte or oversized response fails closed.

For this exact profile, the authentication object's `bytes` field is the
maximum accepted response size, not an exact response size. Its `sha256` field
is the exact canonical stable-core SHA-256:
`9a5673890f36887ec0f26e7d3875fcdd7f53e96519ab1f0f9556cd7d3f8e911b`.
No other authentication profile gives those fields these meanings.

The stable core excludes only the Rekor transparency entry's dynamic
`inclusionProof` member. The response must contain exactly one attestation
bundle, one attestation, and one transparency entry with an `inclusionProof`.
The verifier still validates that dynamic proof against the pinned Rekor key.
It also keeps every prior PEP 740 check: DSSE signature, signed Rekor entry,
checkpoint and inclusion path, Fulcio certificate chain, certificate
transparency proof, publisher identity, and exact source subject digest.

The public source ID, public object ID, PyPI origin and path, MarkupSafe source
archive bytes and digest, publisher identity, pinned Sigstore trust root,
network policy, redirect policy, and all other acquisition rows stay
unchanged. Native V57 does not weaken payload validation. Any stable-core
change, malformed proof, cryptographic failure, or authority mismatch remains
fail closed.

Each site receipt and CAS retain the actual complete provenance response byte
count and SHA-256. The pair verifier permits those actual identities to differ
only for this exact dynamic object. It recomputes the stable core from each CAS
object and compares normalized digest evidence with every other object exact.
It rejects a missing, duplicate, oversized, or stable-core-mismatched dynamic
object.

Native V56 remains immutable and historical.

## Active identities

- recipe: `docs/release/v1_0/native-bootstrap-recipe.v43.json`
- recipe SHA-256: `6b575fc236b48b48be951fe62fd49ab10ebf658acb36b15d3b0476d9b8b1e181`
- recipe ID: `dd388acaa826e9c04489eff6c8918436d32331263d3bbc41f4c5feffc6caac6d`
- command registry: `docs/release/v1_0/native-command-source-registry.v42.json`
- command registry SHA-256: `ac3ed0db8ec2df56fc762d6414252579e782a0403bf17650a921c5d5d1674bb1`
- command registry ID: `d0c6bb05d45ef36c29a191ff7e6b217dabee4ea39cf86ba4ec4303c74ca0e861`
- capture row ID: `702f074899708543b576b1afc5236a1b1717cf68cfd1c5c4de889c77d744fe2a`
- pair-verifier row ID: `b85a73b85cb4fb96aa212c81a72a53a3c537a67d40393b6d038c24dbc1e1fc95`
- destination set SHA-256: `12722eaf1473e231b3e955bff8434607e4d3019298827218bb2a0a7e7aa4458a`
- Intel output: `reports/v1_0/provenance/native-toolchain-v57/source-intel`
- AMD output: `reports/v1_0/provenance/native-toolchain-v57/source-amd`

Recipe V43 preserves every Native V56 literal acquisition row and derivation
rule except the exact MarkupSafe provenance profile fields described above.
Registry V42 changes only the capture and pair-verifier recipe schema roles
from V42 to V43. The executable topology is unchanged.

## Capture boundary

The consumed V165 receipt must never be reused. A future Intel capture needs a
separate Product V166 authority generation and one fresh, independently
verified, non-fixture receipt. Exactly one capture is permitted per receipt.
AMD must not start until Intel succeeds.

No external publication is authorized.
