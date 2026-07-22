# Native Toolchain Capsule V10 — source-row absence unions

## Authority

- Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V10`.
- Parent: `docs/architecture/native_toolchain_capsule_v9.md`.
- Parent SHA-256: `ffd342bd597cd88029debcb8563a04d21328c0c88e3ec25de4181a73bdc49011`.
- Record kind: bounded source-row constructibility successor.

This record overrides the absence arms of SourceLockRowV2 and
AuthenticationObjectV1 and closes the previously under-specified pinned
Sigstore verification material for row 2. All other V3-through-V9 capture,
vendor, fd, publication, identity and external-evidence semantics remain
normative.

## Exact unions

`selected_row_size` and `selected_row_sha256` are a coupled pair: both are
null when no selected index row exists, otherwise both carry their retained
U53 and SHA-256 values. `index_origin` and `index_path` are both empty exactly
when no index exists; otherwise they retain Origin and UrlPath semantics.

`vcs_repository` and `vcs_ref` are both empty exactly when no VCS projection
exists. `tag_object`, `peeled_commit`, and `tree` are either all empty or all
exact lowercase 40-hex Git SHA-1 values. Mixed absence rejects.

`AuthenticationObjectV1.signer_fingerprint` is empty exactly for a
signer-free authentication mode. A mode requiring OpenPGP, Sigstore, PEP 740,
or another named signer requires the exact non-empty frozen fingerprint or
publisher identity.

## Exact Sigstore trust object

Every Python Sigstore and PEP 740 source row contains the following complete
AuthenticationObjectV1 in addition to its bundle or provenance object:

    object_id=AUTH-SIGSTORE-TRUST-ROOT-6494E21E
    kind=SIGSTORE_TRUST_ROOT
    origin=https://tuf-repo-cdn.sigstore.dev
    path=/targets/6494e21ea73fa7ee769f85f57d5a3e6a08725eae1e38c755fc3517c9e6bc0b66.trusted_root.json
    bytes=6787
    sha256=6494e21ea73fa7ee769f85f57d5a3e6a08725eae1e38c755fc3517c9e6bc0b66
    authority_role=PINNED_SIGSTORE_TRUST_ROOT
    signer_fingerprint=SIGSTORE_TUF_TARGET_SHA256:6494e21ea73fa7ee769f85f57d5a3e6a08725eae1e38c755fc3517c9e6bc0b66
    verification_profile=SIGSTORE_TRUST_ROOT_V1

Its ordinal is source-row local and contiguous. The target bytes are the
sole trust input for Fulcio roots, Rekor keys and Fulcio CT keys. A bundle or
provenance document cannot add, replace or select a trust root.

Python 3.14.6 uses authentication mode
`SIGSTORE_BUNDLE_REKOR_FULCIO_CT_V1`. Its `SIG-PYTHON-3_14_6` object retains
the V3 bytes and digest and has this exact signer_fingerprint value:

    SIGSTORE_BUNDLE|fulcio_san=hugo@python.org|oidc_issuer=https://github.com/login/oauth|serial=2E479E1D52DE6F378A5FED3770CE63F240E18928|validity_start=2026-06-10T13:11:12Z|validity_end=2026-06-10T13:21:12Z|rekor_log_id=wNI9atQGlz+VWfO6LRygH4QUfY/8W4RFwiT5i5WRgB0=|rekor_log_index=1779450776|integrated_time=1781097073|rekor_kind=hashedrekord/0.0.1

MarkupSafe 3.0.3 and packaging 26.2 use authentication mode
`PEP_740_DSSE_REKOR_FULCIO_CT_V1`. Their provenance objects retain the V3
locators, bytes and digests and use these respective exact publisher values:

    PEP740_GITHUB|repository=pallets/markupsafe|workflow=publish.yaml|environment=publish|ref=refs/tags/3.0.3
    PEP740_GITHUB|repository=pypa/packaging|workflow=publish.yml|environment=pypi|ref=refs/heads/main

## Sigstore verification closure

The producer independently verifies all of the following before PASS:

1. the artifact digest and filename bound by the bundle or in-toto subject;
2. the artifact or DSSE signature under the exact Fulcio leaf key;
3. the leaf chain at the authenticated Rekor integrated time under a pinned
   Fulcio root valid at that time;
4. the exact Python SAN/issuer/serial/validity/Rekor tuple or exact PEP 740
   repository/workflow/environment/ref projection;
5. the Rekor canonical body binding, Signed Entry Timestamp, RFC 6962
   inclusion proof and signed checkpoint under the matching pinned Rekor key;
6. at least one embedded SCT under the matching pinned Fulcio CT key and its
   validity interval.

Every arm is conjunctive. Missing, malformed, substituted, expired or
cryptographically invalid material is `SOURCE_ATTESTATION_INVALID`; WebPKI
downgrade is forbidden.

The active global failure registry and row 2 command subset therefore add
`SOURCE_ATTESTATION_INVALID` and `SOURCE_CAPTURE_PUBLICATION_FAILED`. The
latter is used only after authenticated capture when CAS, response-set or
receipt publication fails; it never describes source authenticity. The
command-row ID, ordered command-row digest, outer registry ID and every
generated consumer are recomputed; the argv, fd map, transport bindings and
all other command-row semantics are unchanged.

Fd 4 is byte-bound to the accepted WK-EXE-06 WebPKI member
`tools/roadmapexec/capsule/ca/ca-bundle.pem`: 185859 bytes, SHA-256
`d008b552aa3f17669946adec8aea3e2cec421f6daed602561cd56a28992f6aa5`.
A different sealed but syntactically valid CA bundle is
`SOURCE_ATTESTATION_INVALID`; sealing alone is never trust authority.

OpenPGP verification uses both the exact source-row key/keyring objects and
fd 5. The exact pinned objects establish authority; fd 5 must independently
contain the declared signing key. A bare public-key packet, missing or invalid
self-certification/subkey binding, missing signing usage, unknown critical
subpacket, SHA-1 data signature, signature outside the key lifetime, or primary
or subkey revocation effective at or before the embedded signing time rejects.
A later revocation does not rewrite a historically valid signature.

Upstream source JSON bytes are external authentication objects and retain
their exact raw SHA-256 even when the upstream serialization is not JCS. They
must still be one UTF-8 JSON value with no duplicate keys, malformed scalar or
trailing bytes. JCS remains mandatory for every Tetra-authored recipe,
projection, receipt, manifest and identity preimage. Rekor canonical bodies,
SET payloads and other cryptographic preimages use their upstream-specified
canonicalization. Testdata copies of the three exact frozen upstream objects
are `STATIC_FIXTURE` only and never G0 or runtime evidence.

## Exact WebPKI residual profiles

The only unsigned-source modes accepted by row 2 are the retained exact
tokens `WEBPKI_PLUS_COUNCIL_SHA256`,
`WEBPKI_PLUS_COUNCIL_SHA256_AND_DUAL_UPSTREAM_COMMIT`,
`WEBPKI_PLUS_COUNCIL_SHA256_AND_VCS`, and the LLVM-specific token
`WEBPKI_PLUS_COUNCIL_SHA256_AND_ANNOTATED_TAG_RELEASE_ASSET_TREE`.
The last three require the complete VCS/Git triple; the LLVM arm additionally
requires the selected release-asset projection. Any other token containing
`WEBPKI` rejects instead of inheriting a permissive substring fallback.

These modes retain the V2 council-residual boundary: row 2 proves the frozen
TLS policy, exact locator, size and content digest. The complete G0 source-lock
identity binds any selected-row and VCS projection, while the two independent
site reviews required by V1-000A remain external promotion evidence. Row 2
does not mislabel those projections as an upstream signature or fabricate the
two-review threshold.

## Invalidation and nonclaims

V10 invalidates the two amended schema bytes, active Native authority,
global and row 2 failure subsets, outer command registry DecisionId,
decision-bearing producer bytes, Product
Orchestration authority and downstream generated roots. All fourteen command
row IDs remain unchanged. V9 and its predecessor evidence remain immutable.
No source capture, G0 binding, external capability, host qualification,
product acceptance, publication, release, signing, or legal evidence is
inferred.
