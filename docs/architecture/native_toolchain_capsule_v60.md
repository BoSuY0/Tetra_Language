# Native Toolchain Capsule V60

Native V60 is the bounded derived Debian snapshot redirect successor to Native V59.

## Evidence boundary

The Product V168 Intel capture used one fresh, independently verified, non-fixture receipt. It authenticated the three Debian indexes and derived the Debian dependency closure. The first derived package request then failed closed with `SOURCE_SIGNATURE_INVALID: HTTP unlisted redirect`.

The sealed inputs are:

- `reports/v1_0/provenance/native-toolchain-v59/failed-attempts/HOST_I-V168-eb5902a3-failure.json`
- `reports/v1_0/provenance/native-toolchain-v59/diagnostics/derived-debian-snapshot-redirect-successor-v169.v1.json`

The failed attempt's response set and CAS stayed empty. Its receipt is consumed. No retry with that receipt is permitted. AMD did not start. No external publication occurred.

The signed `Packages` and `Sources` indexes authenticate each derived initial path, exact byte size, and SHA-256. Native V59 projected zero redirects for derived rows. `snapshot.debian.org` returned a same-host 302 from the authenticated archive path to `/file/c3d560d63523ba240e565376b57724de72e89e6b/bash_5.2.15-2%2Bb13_amd64.deb`. The downloader correctly rejected that unlisted transition.

## Decision

The active decision is `TD-010F-A8-PRODUCT-CAPSULE-V60`.

Native V60 adds one parameter to the exact `DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1` rule:

`package_redirect_policy=EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1`

For each derived Debian package or source archive, capture permits exactly one 302 only when all conditions hold:

- The source and destination use HTTPS and the exact host `snapshot.debian.org`.
- The source path is below `/archive/debian/`.
- The destination has no user information, query, or fragment.
- The destination path is `/file/<object>/<filename>`.
- `<object>` is exactly 40 lowercase hexadecimal characters.
- The decoded destination filename equals the basename from the signed-index path.
- The terminal body still has the exact signed-index byte size and SHA-256.

Capture records the exact accepted redirect row and terminal path in the expanded source row. The source-disjoint verifier derives every non-transport field again, validates the same redirect profile from the candidate row, recomputes its row identity, and then compares the complete canonical row. Any other redirect remains fail closed.

All 47 literal acquisition rows stay byte-identical. The Debian indexes, snapshot origin and prefix, root packages, live-bootstrap archive-root repair, source bytes and digests, network policy, and executable topology stay unchanged. Historical recipes remain immutable.

## Active identities

- recipe: `docs/release/v1_0/native-bootstrap-recipe.v46.json`
- recipe SHA-256: `a706ec39af6a62ba7ef094d974340c80dedd62d983c6e4cc8fa64e405f3bced5`
- recipe ID: `24c179c435447d2ab595852e47248639be226bcf9dd7f4f330ff17746ef8c1e8`
- command registry: `docs/release/v1_0/native-command-source-registry.v45.json`
- command registry SHA-256: `130130266936a85f4f83042b7d514aea0ec414eb9ddd0110645d2e22c7c2cc98`
- command registry ID: `61f31b943383ebd5ac2aadaf221a3f17f90684d758a640a36d54ee9803bbf084`
- capture row ID: `5c428191d12b59debdf704d078f4ea66705ddfe51327dda70e0dda6db38935d5`
- pair-verifier row ID: `b6db6c6a60edad6f369f01d4d7c449148b2385f8ab5c7281b7e518189c666f11`
- destination set SHA-256: `03b5cf1849bab0b8d8d6c8c78c34d24e7c51753e3b352766a966bf15b4f3e7b4`
- Intel output: `reports/v1_0/provenance/native-toolchain-v60/source-intel`
- AMD output: `reports/v1_0/provenance/native-toolchain-v60/source-amd`

Recipe V46 changes only the active decision and generation, the Debian derivation rule identity, and the registry binding from Native V59. Registry V45 changes only the capture and pair-verifier recipe schema roles from V45 to V46.

## Capture boundary

The consumed V168 receipt must never be reused. A future Intel capture needs a separate Product V169 authority generation and one fresh, independently verified, non-fixture receipt. Exactly one capture is permitted per receipt. AMD must not start until Intel succeeds.

No external publication is authorized.
