# Native Toolchain Capsule V61

Native V61 is the per-descriptor derived Debian transport successor to Native V60.

## Evidence boundary

The Product V169 Intel capture used one fresh, independently verified, non-fixture receipt. It failed closed before network capture with `CAPTURE_PLAN_EXPANSION_MISMATCH: derived Debian digest is not transport-unique`.

The sealed inputs are:

- `reports/v1_0/provenance/native-toolchain-v60/failed-attempts/HOST_I-V169-2f367ce6-failure.json`
- `reports/v1_0/provenance/native-toolchain-v60/diagnostics/derived-debian-transport-alias-successor-v170.v1.json`

The failed attempt's response set and CAS stayed empty. Its receipt is consumed. No retry with that receipt is permitted. AMD did not start. No external publication occurred.

The failure came from an invalid local invariant. Native V60 treated a repeated signed content SHA-256 as proof that the derived Debian transport was not unique. Content identity does not prove transport identity. Two signed index rows can name different snapshot paths that resolve to the same authenticated bytes.

## Decision

The active decision is `TD-010F-A8-PRODUCT-CAPSULE-V61`.

Native V61 preserves every Native V60 literal source and derivation parameter. For each derived Debian descriptor, capture now does these steps in order:

1. Run the descriptor's exact bounded `snapshot.debian.org` transport.
2. Validate and record its exact redirect and terminal observation.
3. Verify the downloaded byte size and SHA-256 against the signed index row.
4. Deduplicate only the verified content stage and CAS object.

If a verified content digest already exists, capture closes the duplicate anonymous temporary stage and reuses the retained stage. It does not count the same CAS bytes twice. A bad stage index, digest mismatch, size mismatch, or aggregate bound mismatch stays fail closed. Generic redirects remain forbidden.

The source-disjoint verifier already replays every candidate derived row. It verifies every descriptor's transport fields, signed-index fields, canonical row identity, and complete row equality. It does not infer transport identity from content identity.

All 47 literal acquisition rows stay byte-identical. All three derivation rules stay byte-identical. The Debian indexes, snapshot origin and prefix, root packages, exact package redirect policy, live-bootstrap archive-root repair, source bytes and digests, network policy, and executable topology stay unchanged. Historical recipes remain immutable.

## Active identities

- recipe: `docs/release/v1_0/native-bootstrap-recipe.v47.json`
- recipe SHA-256: `cbeafb7e31a9264ec37c9730fb3328851d83a67a292dad26c70bb96419c17fa1`
- recipe ID: `fc8af3bba87de1a0b07f91d7729707ccf94563294045bcd58c38ca1c68d40f6c`
- command registry: `docs/release/v1_0/native-command-source-registry.v46.json`
- command registry SHA-256: `62a08ca9b5afee7779015641f067ed87731e6e6bba0877226be72a7311782278`
- command registry ID: `2175b0751f1291f589d614a78c7b68aa2792a607159d1b4d9dba5871268dc64f`
- capture row ID: `601fd3963e24b5f2ea0849b9f60ff20cc401013be58d1fc3ee8b314a03c49171`
- pair-verifier row ID: `8169de688e21bf1ceffca8a890ca391f50059cf3a6f8b716e8056c6178175074`
- destination set SHA-256: `b3f300a83d9349c0cccff3a8150a0fa0afcea3eb16f5e9bc7d2d936f3bc7e270`
- Intel output: `reports/v1_0/provenance/native-toolchain-v61/source-intel`
- AMD output: `reports/v1_0/provenance/native-toolchain-v61/source-amd`

Recipe V47 changes only the active decision, generations, and command-registry binding from Native V60. Registry V46 changes only the capture and pair-verifier recipe schema roles from V46 to V47.

## Capture boundary

The consumed V169 receipt must never be reused. A future Intel capture needs a separate Product V170 authority generation and one fresh, independently verified, non-fixture receipt. Exactly one capture is permitted per receipt. AMD must not start until Intel succeeds.

No external publication is authorized.
