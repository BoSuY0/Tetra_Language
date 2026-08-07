# Tetra v1 Security and Supply-Chain Architecture

Status: `DECIDED`

Contract ID: `tetra.security-supply-chain.v1`

Decision date: 2026-07-14

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

This contract freezes A12 technical policy. It does not provide a legal opinion,
grant credentials, create a human signature or authorize an external release.
The normative publication child contract is
`docs/architecture/release_publication_transaction_v1.md`, audited at SHA-256
`85e0cf25136b2211b4028cbc961b7a1f50a48a2e07c6e290aa8f9ed012e9f4d3`.

This revision consumes P168 native successor
`ce2fade538446e0a6da0837c02855b6dbb831b8d964a8eba9b48eff8e6453769`,
P176 integration/rebuttal
`a28c7b02186dac1c75660407930861df6090b96ea9ae27a1de528fa3410a53fe`
and `403cb5b153b2d68064fdf912d2bb65ec278b6d2ca1d9408b3f8af031a11f13d5`,
and P179 source audit/rebuttal
`799ed5968b93faa1c29c0ae573a6b414de01f62fa85b5c059fdf954cc0cdec38`
and `06100cf10fa5f706d95fcf46cadc3da56d19d2c6646a740579c90895b7d5969e`.
The access date was 2026-07-16. Review packets are provenance, never source or
release evidence. The P207 security projection cascade replays the graph from
current canonical payload bytes. Shared renderer, ledger, authority-registry
and generated-output digests remain downstream generation-3 transaction
outputs; this contract does not copy a predecessor value to describe the
revised source contract.

This contract also consumes the autonomous coordinator decisions:

- `TD-010C-SURFACE-NATIVE-TOPOLOGY-V1`,
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/`
  `P182-surface-toolchain-topology-successor.md`, SHA-256
  `5ab1c4f763b55739fa286d338a6000c3b010bd2e4c5308a879192d165d0f5aea`;
- `TD-010D-EXACT-UPSTREAM-PROVENANCE-V1`,
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/`
  `P185-toolchain-provenance-successor.md`, SHA-256
  `fca3f2224a6d57e6c61e8c1926078d8df552fae4e19ea0e5ecc93fcfdd7287e3`.

TD-010C supersedes predecessor native topology, producer-authorized V1-104 and
Surface Host/DRM ownership. TD-010D supersedes the causal Go root, incomplete
acquisition rows and native source-lock ABI. Contract ID
`tetra.security-supply-chain.v1` is preserved; the superseded graph, source-lock
paths, Go root and upstream identities are stale and have no adapter.

## 1. Provenance and observed state

Repository source state used for adjudication:

- branch `main`;
- HEAD `72d0c0f6646b8c0e08b45cac2852f735ffd28a09`;
- repository `BoSuY0/Tetra_Language`, numeric repository ID `1128440217`;
- owner numeric ID `129595369`;
- private repository at the audit time;
- user-owned dirty overlay preserved and excluded from promotion evidence.

Audited source SHA-256 values:

- `.github/workflows/release-packages.yml`:
  `4f3a338c7987f24250be42b0afecc06e5db1701b252e2c448490bc20cf2a94f3`;
- `Dockerfile`:
  `ee6914a948ccfed2781b9c5c4396f318ccf588cca042c296ed3d3211e38e9da1`;
- `install.sh`:
  `821b19f982c90bdca10cbc7b1e811b45b85018b7e4675228f58b23095910765e`;
- `scripts/release/packages/build-release-archives.sh`:
  `8101abaa8a28ebfddc727ae64d86bde75e580f000dd35372004ad2c161c82895`;
- `scripts/release/v1_0/security-review.sh`:
  `f7ac5066ca7d5891290d9bb0d0a96e5bd7ad6d5daed0e1f0f5c45c62c4611528`;
- `scripts/release/v1_0/gate.sh`:
  `3e66733c0bb4dd8d1736c2ff63d8cdb2223add828b2a9616f6e6b44d47d5059a`.

The authoritative security input is the versioned 18-node, 37-edge graph in:

- `docs/contracts/release/v1-security-authority-graph.v1.json`, SHA-256
  `11cbc3cf54d1f80b86f873acd9d81795f072bee7e7b4be1b081751957c35caa0`;
- `docs/contracts/release/v1-security-authority-graph.v1.schema.json`, SHA-256
  `84006ec7c2dac91070e599a3c4c9434d480c31d1b45e161e3510db655e773332`;
- `docs/architecture/security_authority_graph_v1.md`, which freezes authority
  closure SHA-256
  `319d6e93bedf32f3ba8040dd7f3b6a8b5c6b5588331742476d8b89ff920eed3f`.

The Supply Chain node has one semantic owner, V1-104, and exactly seven direct
parents: Broker readiness, Broker supervision, control-seal evidence,
runtime-object trust, security/privacy, Surface Host capability and Actor
credential runtime. Their exact projection digests are inside the canonical block in
section 14. A whole-file review hash, task count or workflow packet identifier
is not an authority.

### 1.1 Alternatives and weighted adjudication

The predecessor mixed architecture, roadmap topology, mutable text replacement,
runtime evidence and promotion state. Four designs were compared. Scores are
0 through 10 and weights follow the delegated adjudication order.

| Criterion | Weight |
| --- | ---: |
| memory safety and correctness | 25 |
| security and fail-closed behavior | 20 |
| full v1 semantics | 10 |
| single ownership and lifecycle | 10 |
| bounded deterministic failure | 10 |
| ABI and migration safety | 5 |
| machine-checkable verification | 10 |
| performance | 5 |
| maintainability | 3 |
| implementation cost | 2 |

| Design | Scores in criterion order | Total / 1000 |
| --- | --- | ---: |
| mutable digest-token materializer | 3/2/4/2/3/3/2/8/3/7 | 295 |
| one whole-repository manifest and verdict | 7/6/8/3/6/6/6/6/5/6 | 604 |
| release root directly consumes private raw evidence | 8/4/9/7/7/5/8/3/4/4 | 665 |
| graph-native split architecture/raw/verdict planes | 10/10/10/10/10/9/10/9/8/9 | 982 |

Selected: graph-native split architecture/raw/verdict planes.

The mutable materializer is rejected because reviewed bytes can change into an
unreviewed semantic state. The monolithic manifest is rejected because it hides
owner edges and cannot distinguish plan consistency from runtime truth. Direct
release-root consumption of raw evidence is rejected because it leaks private
process material, couples publication to storage layout and lets a producer
present its own capture as a verdict.

### 1.2 Selected authority and evidence planes

The three planes are disjoint:

1. The architecture validator emits only
   `tetra.release.security-architecture-validation-report.v2` with
   `status=PLAN_CONSISTENT`, `claim_scope=ARCHITECTURE_ONLY` and both
   implementation/runtime evidence set to `NOT_EVALUATED`.
2. The runtime collector emits only the private
   `tetra.release.broker-security-evidence-capture.v1` state
   `CAPTURED_NOT_VERIFIED`. Its private attempt root and raw artifacts are not
   release subjects.
3. A source- and executable-disjoint verifier emits only the redacted public
   `tetra.release.broker-security-evidence-verdict.v1` state
   `EVIDENCE_VERIFIED` after independent raw replay.

An architecture report cannot satisfy a runtime gate. A private capture cannot
satisfy a release gate. A public verdict from another graph, authority closure,
capture digest or invalidation generation cannot be translated or restamped.

The release root consumes the architecture report and public runtime verdict
from one exact graph/authority generation. It also consumes the canonical
control-seal domain verdict described below. It never consumes a task count,
reviewer identity, authoring placeholder, raw bundle path or producer verdict
text.

### 1.3 Control-seal successor boundary

The only accepted control-seal schema lineage is:

```text
C3  control-seal-capture-contract.v3
 -> L2  control-seal-evidence-launch-receipt.v2
 -> S3  control-seal-snapshot-receipt.v3
 -> X3  control-seal-capture-receipt.v3
 -> Y2  control-seal-raw-evidence-receipt.v2
 -> V3  control-seal-domain-verdict.v3
```

All six files are under `docs/contracts/release/`. V3 is the sole control-seal
artifact consumed by the release root. V3 must transitively commit to Y2, the
external trace receipt, L2, S3 and X3. Y2 remains
`promotion_eligible=false`; its raw bundle bytes and private paths are never
published or directly consumed by the release root.

V3 admission requires all of:

- exact schema `tetra.v1.control-seal-domain-verdict.v3`;
- canonical JSON and an exact whole-object SHA-256;
- `verdict=PASS`, `failure_code=NONE` and
  `technical_promotion_eligible=true`;
- `external_publication_authorized=false`;
- `dirty=false`, `proc_capability_live_at_verdict=false` and sealed raw
  evidence before the separately generated verdict;
- exact source-schema digest set and no schema-field translation;
- current trace, delegated-procfs, `pread64`, close/revocation and raw-bundle
  equality claims.

The public Broker-security verdict's `receipts_root_sha256` must transitively
commit to the exact V3 object digest. The release root repeats that V3 digest as
`control_seal_domain_verdict_sha256`; V1-104 proves both references equal. This
is intentional defense in depth, not two owners. It makes a changed V3 object
unusable even if a stale public verdict remains reachable.

The aggregate is not a JSON hash. Its profile is exactly
`TETRA_BROKER_SECURITY_RECEIPTS_ROOT_V1`, and its preimage is the ASCII profile
plus NUL, `u32be(11)`, then the eleven lexical receipt labels frozen in
`security_authority_graph_v1.md`; each row is
`u16be(label_bytes)||label_ascii||digest_raw32`. The control-seal row equals the
canonical JCS V3 whole-object digest. Any other order, field set, hex-text hash,
Merkle shape or schema translation rejects before V1-104 constructs the release
root.

The six-schema-set digest is:

```text
SHA256("TETRA_CONTROL_SEAL_SCHEMA_SET_V1\0" ||
       u32be(6) ||
       for each C3,L2,S3,X3,Y2,V3 in that order:
         u16be(path_byte_count) || path_utf8 || file_sha256_raw32)
```

The schema-set digest is computed from two equal component-safe captures. A
schema path, byte, order or count change invalidates the V3 verdict, public
Broker-security verdict, release root, package, SBOM, provenance and every
publication descendant.

### 1.4 Exact release-root security binding

`tetra.release.root.v1.security_evidence` has exactly these members:

```text
architecture_graph_sha256
architecture_authority_sha256
architecture_report_schema_sha256
architecture_report_sha256
architecture_report_input_sha256
runtime_verdict_schema_sha256
runtime_verdict_sha256
runtime_capture_sha256
runtime_receipts_root_sha256
runtime_input_vector_sha256
runtime_invalidation_generation_u64
control_seal_schema_set_sha256
control_seal_domain_verdict_schema_sha256
control_seal_domain_verdict_sha256
control_seal_claim_vector_sha256
```

All SHA-256 values are lowercase 64-hex and the generation is 1 through
9,007,199,254,740,991. The architecture report must bind the exact graph file,
authority closure and equal safe-capture digests. The public runtime verdict
must bind the same graph and authority closure, its exact private-capture digest,
closed invalidation state and the listed generation/input vector. V1-104
recomputes every field from independently opened regular files before emitting
the root; it never copies a field without recomputation.

The release root stores no private raw path, PID, inode, address, map bytes,
trace payload, credential, key or host identifier. `runtime_capture_sha256` is
the redacted public verdict's authenticated capture digest, not a copy of the
private capture or raw bundle. The architecture-report and public-verdict schema
digests are exact current whole-file digests, not schema names alone.

On any mismatch V1-104 emits a stable failure, writes no release root and leaves
all prior evidence immutable. Retrying with drifted inputs is forbidden; a new
attempt and invalidation generation are required.

The current workflow grants publication privileges to a combined build and
publish job, automatically promotes version tags, contains floating inputs and
permits replacement. The current installer authenticates an archive only with a
checksum from the same channel and extracts before complete structural
validation. Current OCI and Linuxbrew paths are mutable. None is promotable.

## 2. Hard constraints

1. A technical proof job has no repository, release, package, registry, tap or
   public-attestation write and no publication OIDC/credentials. Its only
   external writes are digest-namespaced CI transport and create-only WORM
   evidence objects through a separate archive workload identity.
2. A publication job never builds, tests, normalizes, patches, creates a
   candidate/package/evidence archive or repackages. The separate
   publication-archive job stores only already frozen receipt bytes.
3. The candidate source tree is clean; binary and source archives derive from
   the same exact source commit, bind its full 40-hex SHA and preserve identical
   bytes for every common subject.
4. Every artifact is a subject of one deterministic release root.
5. Public identity disclosure occurs only after `A7-RC` or `A7-FINAL`.
6. A publisher may publish only the byte-exact sealed transaction.
7. Artifact, SBOM, provenance, license and trust-root changes invalidate every
   transitive consumer.
8. Archive extraction, installation and package publication fail closed and are
   bounded before external mutation.
9. No mutable tag, force move, `--clobber`, tag deletion or remote cleanup is a
   rollback mechanism.
10. Legal approval, credentials and private signing material are external
    tokens, never fabricated technical facts.
11. The only human publication decisions are `A7-RC` and `A7-FINAL`. A legal
    token and credential access are external inputs at the applicable publish
    boundary; no technical implementation or evidence task waits for another
    human architecture decision.
12. A reusable workflow cannot elevate its caller's permission ceiling. AWS
    evidence archival, AWS publication archival, job-scoped GitHub operations,
    main-repository mutation, tap mutation and Sigstore signing use six
    non-substitutable profiles.
13. A7 observation is exactly `GO`, explicit `NO_GO` or fail-closed
    `UNDECIDED`. Only `GO` releases one sealed authorization. Neither a job
    conclusion nor mutation completion is a release verdict.
14. V1-145 alone may emit `publication_complete`; V1-146 only consumes the
    terminal receipt offline.

## 3. Selected trust architecture

The canonical design is a deterministic release root plus portable in-toto/SLSA
provenance, a canonical SPDX SBOM and keyless Sigstore GitHub OIDC signing after
A7. GitHub attestations may be supplemental only; they are not the portable v1
trust root.

The stage branching is exact:

```text
FINAL_UNSIGNED
  -> PUBLICATION_INTENT
  -> WAIT_A7
       -> A7NoGoRecordV1(NO_GO) -> TERMINAL_ZERO_MUTATION
       -> A7UndecidedRecordV1(UNDECIDED) -> TERMINAL_ZERO_MUTATION
       -> A7RecordV1(GO)
            -> SIGNED_PUBLICATION_AUTHORIZATION
            -> PUBLIC_SIGNED_RECEIPT
            -> PUBLIC_RECEIPT_ARCHIVE_BINDING
            -> BYTE_IDENTICAL_PUBLISH
            -> V1_145_INDEPENDENT_REMOTE_VERIFY
            -> PUBLICATION_COMPLETE
            -> V1_146_OFFLINE_CONSUME
```

No pre-A7 workflow invokes a signer or requests Sigstore/publication OIDC. The
separate evidence archive job may request only AWS STS OIDC with audience
`sts.amazonaws.com` and its two prefix-scoped evidence roles. V1-104 runs checked
deterministic offline conformance vectors with `identity_class:test_vector` to
validate parsers, policy and ancestry rejection. A vector has no release
subject, is permanently `promotable:false` and cannot become an input to
`PUBLIC_SIGNED_RECEIPT` or publication. The DAG validator rejects direct, indirect,
renamed or restamped test-vector ancestry.

## 4. Permission and workflow ownership

`.github/workflows/release-prove.yml` is the sole candidate producer. Its
permissions are exactly `contents:read`; it has no `id-token`, release, package,
tap or environment write. A separate evidence-archive job has
`contents:none,id-token:write` and may exchange only an audience
`sts.amazonaws.com` token for `aws-evidence-archive-v1`. The role permits
conditional Put/Get/Head on the two evidence prefixes and no publication
operation. The prove workflow produces `FINAL_UNSIGNED` and
`PublicationIntentV1`.
The intent binds the unsigned root, candidate source/version/intended tag,
destinations, policy and exact protected publisher workflow ref/SHA. It does
not contain a future certificate, transparency or Sigstore-bundle digest.

`.github/workflows/release-publish.yml` is a minimal explicit-ceiling
dispatcher: GitHub reusable workflows cannot elevate their caller.
Its sole caller job declares exactly `actions:read`, `attestations:write`,
`contents:read`, `deployments:read`, `id-token:write` and `packages:write`; every
other permission is `none`. It calls `.github/workflows/release-publisher.yml`
at the exact full policy commit recorded by the intent. The callee permission
map must be set-equal or weaker. `secrets:inherit`, implicit defaults and a
callee-only permission fail before environment entry.

Main repository writes do not use `GITHUB_TOKEN`: they use a short-lived
`main-repository-app-v1` installation token scoped to repository ID
`1128440217`. Tap writes use the independent `homebrew-tap-app-v1` installation
token scoped only to `BoSuY0/homebrew-tetra`. `github-job-v1` is limited to
GHCR package and supplemental-attestation operations. Sigstore uses a separate
audience-`sigstore` OIDC token. Post-GO publication-receipt archival uses
`aws-publication-archive-v1`, whose roles and prefixes differ from the evidence
archive. One command receives one profile; tokens cannot overlap, be forwarded
or enter argv/disk/evidence.

Protected environments are exactly `release-rc` and `release-final`. Each has
exactly one required-reviewer platform rule for user ID `129595369`,
`prevent_self_review:false`, administrator bypass disabled and the intent's
exact `refs/heads/main` dispatcher SHA. Their absence blocks only the
corresponding external action.

`PublicationIntentV1` expires exactly 24 hours after creation. An expired intent
is replaced by a new transaction and is never extended. The publisher:

1. resolves and validates immutable `PublicationIntentV1` in an unprivileged
   preflight, then enters exactly one protected environment pause;
2. classifies the exact platform snapshot as `GO`, explicit `NO_GO`, or
   fail-closed `UNDECIDED`; either non-GO result seals a zero-mutation record in
   the evidence archive and requests no publication credential;
3. only on `GO`, completes a post-gate destination preflight, validates and
   binds a
   required legal-token digest or canonical `none`, exact version/ref/SHA,
   precomputed tag object and every destination/input digest, then records the
   GO-only `A7RecordV1` with run/attempt, deployment, environment, intent/root,
   protection-rule, numeric platform-event, legal and preflight digests;
4. downloads sealed bytes from the primary archive version into an empty
   workspace and independently verifies both archive receipts;
5. creates canonical `PublicationAuthorizationV1` binding root, intent, A7,
   legal token, version/tag/SHA/tree, OCI manifest, four typed authorization
   subjects, execution profiles, destinations, workflow identity and attempt;
6. keyless-signs that authorization and verifies certificate, Rekor and subject;
7. freezes `PublicSignedReceiptV1` as a non-authoritative locator containing the
   authorization, certificate, transparency and bundle digests, but no archive
   receipt or future sidecar digest;
8. dual-archives those frozen bytes and seals the separate
   `PublicReceiptArchiveBindingV1` with exact object versions and full readback;
9. performs the frozen remote sequence; V1-145 alone issues the anonymous
   terminal verdict/projection and V1-146 only rechecks it offline.

`A7RecordV1.decision` is exactly `GO`; `A7NoGoRecordV1.decision` is exactly
`NO_GO`; `A7UndecidedRecordV1.decision` is exactly `UNDECIDED`; and the schemas
are disjoint. The GO platform event is evidence from
one required-reviewer rule for numeric user ID `129595369`, not a human or legal
signature. The post-gate preflight is at most ten minutes old when signing
begins. Signing begins no later than five minutes after gate release. The first
destination mutation begins no later than 15 minutes after authorization issue.

It never invokes a compiler, package builder, normalizer, candidate/package
archive writer or source generator. The publication-archive job only stores the
frozen receipt bytes. Partial publication is retained and resumed from identical
sealed bytes. A failed public RC signing burns the RC counter. A final
transaction may resume its exact bytes but may never rebuild under the same
identity.

### 4.1 Exact publication order

Every RC uses exactly this order:

1. sign and verify the authorization;
2. freeze and dual-readback the public signed receipt, then seal its external
   archive-binding sidecar;
3. complete the private-to-public hardening transaction for the first public RC,
   or verify its identical prior visibility receipt for a later RC;
4. create the annotated tag object and create-only tag ref;
5. create a private draft prerelease and upload exact assets by digest;
6. use only `github-job-v1` to copy the OCI layout under the one semantic RC
   version tag; this GHCR capability is not first-public authority;
7. sign the OCI manifest digest and verify its bundle and identity;
8. publish the immutable prerelease once with `make_latest=false`;
9. create and read back supplemental attestations for exact subjects;
10. run anonymous remote verification.

Every final publication uses exactly this order:

1. sign and verify the final authorization;
2. freeze and dual-readback the public signed receipt, then seal its external
   archive-binding sidecar;
3. verify the already-public repository and immutable-release settings;
4. create the annotated final tag object and create-only tag ref;
5. create a private draft final release and upload exact assets by digest;
6. use only `github-job-v1` to copy the OCI layout under the semantic
   `v1.0.0` tag;
7. sign the OCI manifest digest and verify its bundle and identity;
8. publish the immutable final release once with `make_latest=true`;
9. create and read back supplemental attestations for exact subjects;
10. create the deterministic tap blob/tree/one-parent commit, verify the branch
    still equals the intent's exact parent, fast-forward it once with
    `force:false`, and read back the commit/formula/archive digest;
11. run anonymous remote verification.

RC never mutates the tap. The final exact-parent tap fast-forward is the last
mutation. A moved parent, merge/rebase, force update or regenerated commit
fails without retry against a new parent. Neither
flow creates OCI `latest`, `v1` or `v1.0` aliases, adds another protected pause,
deletes partial state or performs cleanup. The lists above are order-equal with
TD-013-P section 13; any divergence invalidates both contracts.

## 5. Deterministic release root

Schema ID: `tetra.release.root.v1`. Encoding is RFC 8785 canonical JSON.

Limits:

- root size at most 1 MiB;
- at most 128 artifacts;
- flat, unique ASCII artifact names of at most 128 bytes;
- at most 2 GiB per artifact and 4 GiB for the artifact set;
- exact lower-case SHA-256 and byte size for every subject;
- no link, traversal, duplicate, case-collision or undeclared subject.

The root contains exact source SHA and version; source/tree status; toolchain,
Action, image, policy, schema, architecture-decision and evidence digests; and
the SBOM, provenance, license-report, archive, OCI and formula subjects.

Its `security_evidence` member is mandatory and is exactly the closed object in
section 1.4. The root producer accepts only the runtime-evidence receipt-root
preimage frozen by `security_authority_graph_v1.md`; it does not hash an
unordered JSON object or invent another receipt order. The control-seal slot in
that preimage is the exact canonical V3 domain-verdict digest. Missing, extra or
duplicate receipt labels reject before any release-root byte is written.

The Sigstore bundle is not recursively included in the unsigned root or signed
authorization. Its digest appears only in post-A7 `PublicSignedReceiptV1`, the
signed evidence envelope and remote-verification receipt. The authorization is
an in-toto Statement whose fixed byte subjects are `release-root.json`,
`publication-intent.json`, the exact annotated Git tag object and the sealed OCI
manifest in that order. Its predicate also contains exactly the typed capability
rows `github_release`, `ghcr_oci`, `homebrew_tap` and `sigstore_bundle`; every row
binds an `execution_profile_sha256`. RC carries the canonical forbidden tap row
rather than omitting it.
Authorization, not an unsigned receipt or root-only signature, is the
cryptographic publication grant. Signing `release-root.json` alone is invalid.

## 6. Sigstore identity and trusted root

The exact expected dispatcher certificate identity is:

```text
https://github.com/BoSuY0/Tetra_Language/.github/workflows/
release-publish.yml@refs/heads/main
```

The line break above is presentational; the verified URI contains no newline.

Required claims are:

- issuer `https://token.actions.githubusercontent.com`;
- repository `BoSuY0/Tetra_Language` and ID `1128440217`;
- owner ID `129595369`;
- workflow `release-publish`, ref `refs/heads/main`, exact dispatcher bytes and
  exact reusable `job_workflow_ref` policy commit recorded by the intent;
- trigger `workflow_dispatch`;
- candidate version, intended tag and exact candidate source SHA as signed
  intent/root fields; the remote tag must not exist before signing;
- environment `release-rc` or `release-final` matching the transaction.

The mutable branch identity is insufficient alone. Custom OIDC/certificate
validation must match repository/owner numeric IDs, dispatcher file digest,
reusable workflow path and full policy commit. Any mismatch fails before signing.

Regex, wildcard identity and every `--insecure-ignore-*` option are forbidden.
Rekor inclusion and integrated time are required. Verification also runs
offline against candidate-pinned trusted-root bytes.

Audit pins:

- cosign `3.1.1` asset SHA-256
  `ae1ecd212663f3693ad9edf8b1a183900c9a52d3155ba6e354237f9a0f6463fc`;
- Sigstore `root-signing` bootstrap commit
  `0287f2e6b92ffaa95621afa7732d30f46344040c`;
- TUF root 10 SHA-256
  `836bff947925edfc23eb9ce17af66fb1e43bb5e2bdd240520985ae52b585eae9`;
- TUF root 11 SHA-256
  `641adcaddce7b4af7d7ce81d8b58fa5dc871f13af48097dbf543597677702587`;
- TUF root 12 SHA-256
  `5fe1e509a47277183a004745942c0a116379297da9f1cca529774320f1a5dfab`;
- TUF root 13 SHA-256
  `39277f1fbd482f84d924b6cb77748f62ab0f031b3b5b9b29e681dae056c32250`;
- TUF root 14 SHA-256
  `c8c41ec13f06ccabf5b48541ee2550098b4c7b5349e1d180390c29a7d5c2642c`;
- terminal TUF root 15 SHA-256
  `73747011d0857ada15479a16c4cae0f3ed03aac698b523b97e1de314ac9d9ca8`;
- trusted-root size 6,787 bytes and SHA-256
  `6494e21ea73fa7ee769f85f57d5a3e6a08725eae1e38c755fc3517c9e6bc0b66`;
- signing-config size 1,230 bytes and SHA-256
  `0f5f38554e29e770d4d5d6f0e1b51fcbf84f61dc6934530a09b7a901eaad5bee`;
- TUF timestamp 728 SHA-256
  `6f23b58c5384a763fdb2d1f46f6f14a60119a7ce62121aa5047c705ecacd0245`,
  expiry `2026-07-21T07:56:56Z`;
- TUF snapshot 165 SHA-256
  `8f784ab614ec62bfdd5f568eb2a2e3011668449ba235ed4eb7befa99f8469933`;
- TUF targets 14 SHA-256
  `6a697f7f8908c8ab26f11786ecb490b54acec97fa8c802e399f065f8a0cc1acd`;
- TUF root version 15, expiry `2026-11-20T13:58:18Z`.

Candidate preparation refreshes trusted-root bytes only through cosign's
embedded-root TUF chain. An accepted refresh invalidates every dependent proof.
`validate-sigstore-policy` additionally checks numeric repository and owner OIDs.

## 7. SBOM, provenance and license policy

Syft `1.46.0` asset SHA-256 is
`d654f678b709eb53c393d38519d5ed7d2e57205529404018614cfefa0fb2b5ca`.
Raw Syft output is retained because its namespace and timestamp are not
deterministic. `normalize-spdx` creates a canonical subject without dropping any
package or relationship. It fixes namespace, commit timestamp and array order,
then an independent validator proves semantic equality with the raw output.

Canonical provenance is an in-toto Statement with predicate type
`https://slsa.dev/provenance/v1` and build type
`https://tetra-lang.org/buildtypes/release/v1`. It has at most 128 exact
subjects and binds source, commands, environment, tools, Actions, images,
schemas, decisions and evidence inputs. Subject-set mismatch fails closed.

The license policy is a machine packaging policy, not a legal opinion. Each row
contains `package`, `purl`, `version`, `sourceDigest`, `licenseExpression`,
`licenseTextDigest`, `noticePath`, `scope` and `status`. Status is one of
`allowed`, `denied` or `external-legal-required`. An absent dependency, changed
license bytes, missing notice or unresolved third-party `NOASSERTION` fails the
technical package gate. An `external-legal-required` row remains a typed
pre-publication nonclaim and may be satisfied only by an explicit external
legal token bound during protected post-A7 publication authorization.

The Rust broker adds one closed technical relink/source-offer subject set to the
release root. It contains the exact selected glibc source archive, all local
glibc/AWS-LC patches, corresponding build scripts/configuration, notices and
license texts, broker application object files before static glibc linkage,
linker script, link map, exact relink command/environment and a validator that
relinks in a network-denied clean root. A mere URL, source tag, SBOM row or
compiler command is not a relink-material subject. Technical completeness is a
machine gate; whether those materials satisfy a jurisdictional legal duty
remains an external legal-token decision and is not inferred here.

## 8. Archive and installer contract

The release has two non-substitutable toolchain families represented by exactly
five typed lane kinds. `GO_RELEASE_TOOLS` is the Go control/release family.
`TETRA_NATIVE`, `LINUX_TRACE_KERNEL_NATIVE`, `SURFACE_HOST_NATIVE`, and
`ACTOR_BROKER_NATIVE` are the four members of the native product-image family.
“Two families” never means two schema rows, and a matching target, property
note, compiler executable, or container digest never allows one row to
substitute for another.

The causal native-capsule authority is
`docs/architecture/native_toolchain_capsule_v2.md`. Its technical order is
exactly:

```text
WK-EXE-06 -> V1-000A -> V1-000H -> V1-000B -> V1-000
```

V1-000A is the only network owner and performs two independent exact-byte
captures with the source-authentication matrix. V1-000H qualifies the physical
Intel-N100/AMD-Zen4 host pair and two source-independent software CPUs. V1-000B
builds the two-seed by two-VMM phase-C matrix twice and the two-lineage by
two-physical-host phase-P matrix twice. V1-000 independently proves the Merkle
reachability and emits toolchain lock v2. No descendant receives a socket,
ambient compiler, package manager, executable cache, credential, or
same-release trust-root update.

The source-lock-v2 schema and canonical v1 release instance are exactly:

```text
docs/contracts/release/native-bootstrap-source-lock.v2.schema.json
docs/release/v1_0/native-bootstrap-source-lock.v2.json
```

The schema `$id` is
`https://tetra-lang.org/schemas/release/native-bootstrap-source-lock.v2.schema.json`
and `schema_version` is `2`. The planned `.v1` schema and instance locators are
`REJECTED_BY_SUCCESSOR`; substitution preserves V1-000A's twelve locators and
the frozen global catalog counts. No alias, dual publication or adapter exists.

Seed A is the frozen signed Debian bookworm closure. Seed B is the exact
229-byte hex0 plus 618-byte kaem POSIX AMD64 pair and has zero executable edge
from Seed A. The 512-byte builder image and seed-A QEMU are noncausal
differential witnesses only. HOST_I runs pinned QEMU 11.0.2 TCG-only with its
deterministic-machine patch; HOST_A runs pinned Bochs 3.0 with a source-disjoint
patch. KVM, Firecracker, a common emulator core, diagonal-only comparison, and
same-host convergence are nonpromoting.

Both guests expose one x86-64-v2 vCPU and exactly 8 GiB RAM. Hosts have at
least 16 GiB physical RAM with swap/zram/zswap disabled, strict overcommit, and
the fixed 12-GiB cgroup envelope. Every build system uses one job. Failure of
the V1-000H memory/CPU/VMM feasibility corpus requires a versioned successor;
it cannot widen resources or request a user choice.

Each of the four `HOST_I/QEMU` or `HOST_A/Bochs` by seed-A/seed-B complete cuts
also advances its own nonpromoting result through final GCC 16.1.0/binutils
2.46.1/glibc 2.43, maintained Go bootstrap, and Go 1.17.13. It runs exact dist,
`std cmd`, and frozen hello tests, then requires raw equality across all four
cells and destroys every suffix output. Each suffix has a separate 45-day,
`2^44`-instruction, 64-GiB-output cap under the unchanged 8-GiB guest and
12-GiB cgroup. V1-000H has a 180-day task cap. Failure is
`CAPSULE_GO_BOOTSTRAP_UNSUPPORTED`; no binary/gccgo/historical-source fallback
or partial qualification exists.

The Go compiler is source-causal through
maintained-bootstrap-20260507 -> 1.17.13 -> 1.20.14 -> 1.22.12 -> 1.24.6 ->
1.26.5. The root is exact official Go commit
`6dea79a07ad81332253a1ea1d52bbdbb50a3ed2f`, tree
`a41643c3ba776e9575e98717fc325eb7c9b32a57`, archive size 10985248 and SHA-256
`be795fb45ef9158b1e38a669103ba9bb3b520f1b975337c2c3e32ca6a4235f83`.
Pristine 1.4.3, the 2017 bootstrap snapshot and the official Go 1.26.5 Linux
archive are noncausal differential references. The source-built
Go 1.26.5 result builds CLI/compiler/LSP/package and canonical
archive/OCI/installer tools; it does not build or prove the production broker.
The repository-native Tetra emitter/linker/ELF writer is the sole
`TETRA_NATIVE` product-byte producer; pinned binutils independently parses its
outputs and never produces them. `LINUX_TRACE_KERNEL_NATIVE` consumes the
source-built GCC/binutils/glibc/kernel lane and owns the exact trace kernel and
initramfs. `SURFACE_HOST_NATIVE` consumes source-built LLVM/Clang 22.1.8, Mesa
26.1.4 ANV, libdrm 2.4.134, Wayland 1.25.0, wayland-protocols 1.49, Vulkan SDK
1.4.350.1, private glibc, memory-safe `SurfaceDrmBrokerV1`, broker-owned real
fd196, Host fd196 channel, F1/F2, and peer-launch closure. The lane row binds
both Host and broker image/toolchain closures as one inseparable set.
Host main and its eight helpers use only manifested glibc TLS and never attach
or inspect memrt, including `%fs+56`. The no_std broker has no libc, `PT_TLS`,
TLS relocation, pthread, thread-runtime TLS or memrt. Neither image creates a
second Kernel/runtime pool or carries memrt identity over fd196; only Execution
Kernel CPU workers own memrt TLS.
`ACTOR_BROKER_NATIVE` consumes the full source-causal Rust bridge plus native
sources/tools, offline Cargo vendor bytes and exact selected members. V1-000 is
therefore a direct eighth hard predecessor of V1-069C. The generic path
`V1-000 -> V1-001 -> V1-003 -> V1-100` exists, but proves neither exact
capsule-member consumption nor acquisition/invalidation authority. Using that
ancestry as a substitute for the direct edge rejects.

Each lane row binds its source lock, complete recipe and patch Merkle root,
producer executable, environment, target, installed-file manifest, causal
lineage receipts, independent acquisition receipt, and every transitive
evidence digest. A source, signature/root, host/VMM profile, memory controller,
recipe, patch, environment, lane, ABI, runtime, producer, schema, or verifier
change invalidates that row and all consumers. Historical lock-v1, four-row,
package-ICD, Mesa-25.2.8, or producer-self-verdict reports have no adapter.

Exact A8 inputs are:

- Go 1.26.5 linux-amd64 archive:
  `5c2c3b16caefa1d968a94c1daca04a7ca301a496d9b086e17ad77bb81393f053`.
- Go 1.26.5 source:
  `495be4bc87176ac567392e5b4116abd98466d33d7b49d41e764ccc6976b2dc42`.
- maintained Go bootstrap archive:
  `be795fb45ef9158b1e38a669103ba9bb3b520f1b975337c2c3e32ca6a4235f83`;
  commit `6dea79a07ad81332253a1ea1d52bbdbb50a3ed2f`, tree
  `a41643c3ba776e9575e98717fc325eb7c9b32a57`.
- Rust nightly 2026-07-10 manifest:
  `6f3fbadf6a5514ab9ee2b2b7dd2c34726e4535be4cba04f9828e3d2039e1d67b`.
- `rustc` source commit: `af3d95584dbddcae597890340995509a7fb47a50`.
- Rust complete archive:
  `7b471a43935a06758326fd5ac60a53a74e5665f33e536da6ee203adb043bfd60`.
- `rustc` component:
  `ee80bf3ba4d483eb0372188c68ed58f5a56c7dc4e8554c577cbd7b52c8a659b7`.
- `rust-std` component:
  `4a4f58da0835ba9a122f98a853b41e23cf24215233be902e40ac6faa35b56135`.
- `cargo` component:
  `b706b7c0c425235bb840d07cf47ed455d9098aa1357f7123aca8ac7f8a6842fd`.
- `rust-src` component:
  `af73a309f04a7823c6bdf5b0232d02dafe87cc009a84d5f4c427fee5066424be`.
- glibc 2.43 maintenance commit:
  `1c9988e52540c844928c6d93ff45305adc2c24a0`.
- glibc 2.43 maintenance tree:
  `0fa358553eb3ed41bbebeea5ea153b53b63b75d3`.
- normalized glibc archive:
  `667d59d8ff4f57a6ab8d7071f6845d4547bb3530e5c29f200bcd421b522f9525`.
- GCC 16.1.0 source:
  `50efb4d94c3397aff3b0d61a5abd748b4dd31d9d3f2ab7be05b171d36a510f79`.
- binutils 2.46.1 source:
  `e127a709cba24c76de8936cb7083dd768f28cd37eb010492e2f19b71eb1294e4`.
- Linux 6.18.38 source and headers:
  `ac26e508abd56e9f8b89872b6e10c49fc823bcc70d8068a5d8504c1a7c4ff045`.
- CMake 4.3.4 source:
  `fdeff897b9eb49d764539f2b1edc6eb7e1440df325678a97c1978499e931adda`.
- Ninja 1.13.2 source:
  `974d6b2f4eeefa25625d34da3cb36bdcebe7fbce40f4c16ac0835fd1c0cbae17`.
- Python 3.14.6 source:
  `143b1dddefaec3bd2e21e3b839b34a2b7fb9842272883c576420d605e9f30c63`.
- Vulkan-Loader SDK 1.4.350.1: commit
  `a9e72c66d5cb79911eb9a9063bf4016dd0a3a123`, tree
  `61eb65af794dc839eb61dde009755179f58c2c90`, archive SHA-256
  `602984a71000981e25e4feb419e6cdd70b18ffe2b8004f60f591706027bca468`.
- Vulkan-Headers SDK 1.4.350.1: commit
  `8864cdc896bbc2a9b6eb36b3218fc9ef57908d77`, tree
  `25b446994cd7956846e2d07e9958724d78c7ae3d`, archive SHA-256
  `6d1bb65e49520344cc0a48af3dc02e993781efff14c7ebdcb8ae9fa23ddf7e83`.
- LLVM 22.1.8: tag object `e013073558445169e8732e25fa86e9913bfdd24e`,
  commit `ca7933e47d3a3451d81e72ac174dcb5aa28b59d1`, tree
  `1e4fdb95266974a0cbca9ec4c6f740488322f238`, asset ID 449271625,
  archive SHA-256
  `922f1817a0df7b1489272d18134ee0087a8b068828f87ac63b9861b1a9965888`.

Direct crates.io inputs are exact:

Each record below uses its exact source-lock-v2 `source_id`. URL fields are the
bytewise concatenation of `origin`, `path` and `filename`, with no separator.

```text
source_id=SL-CRATE-RUSTLS-0_23_41
sparse_origin=https://index.crates.io
sparse_path=/ru/st/rustls
sparse_row_bytes=3959
sparse_row_sha256=bd5fe678b5c6ce2174a0a55583bf2acfaf6c61d15ea076893dad2c8c66d633f6
artifact_origin=https://static.crates.io
artifact_path=/crates/rustls/
artifact_filename=rustls-0.23.41.crate
artifact_bytes=374360
artifact_sha256=6b92b125634d9b795e7beca796cc790df15a7fb38323bf3196fda83292d06b1f

source_id=SL-CRATE-AWS-LC-RS-1_17_1
sparse_origin=https://index.crates.io
sparse_path=/aw/s-/aws-lc-rs
sparse_row_bytes=1772
sparse_row_sha256=733c04eb574ce0d018fa988efc5877c65da6e364bf89f1fac05d462bce6419ca
artifact_origin=https://static.crates.io
artifact_path=/crates/aws-lc-rs/
artifact_filename=aws-lc-rs-1.17.1.crate
artifact_bytes=240498
artifact_sha256=4342d8937fc7e5dd9b1c60292261c0670c882a2cd1719cfc11b1af41731e32ad

source_id=SL-CRATE-AWS-LC-SYS-0_42_0
sparse_origin=https://index.crates.io
sparse_path=/aw/s-/aws-lc-sys
sparse_row_bytes=1156
sparse_row_sha256=2d4d27f0ad6b86c3620114c57446ebdec017e8ecc1c890b9724a37917b30c714
artifact_origin=https://static.crates.io
artifact_path=/crates/aws-lc-sys/
artifact_filename=aws-lc-sys-0.42.0.crate
artifact_bytes=9649430
artifact_sha256=6d9ceb1da931507a12f4fccea479dccd00da1943e1b4ae72d8e502d707361444
```

The exact crates.io config is
`https://index.crates.io/config.json`, 76 bytes, SHA-256
`5b943a2c6f7eb743f7308aba07bdbb47d9ae44aafecd832d7f15df186afbafb3`.
It binds download base `https://static.crates.io/crates`; config, sparse rows,
and artifacts permit zero redirects. Every selected row is exact version,
`v=2`, `yanked=false`, and is hashed without the trailing LF.

Direct VCS corroboration is:

```text
crate=rustls
ref=refs/tags/v/0.23.41
tag_object=ffee11a2a64518fd61c0ec3b0ed4b53d30218725
commit=642a10300a1e703279bdc70e73f7e6db8d99ccbf
tree=fa0e2af8711094b19acd9f499f5471290042581a
signature=VALID_SSH_CORROBORATING

crate=aws-lc-rs
ref=refs/tags/v1.17.1
tag_object=c89c538c3a206fcd100fa16b7d57e008dab389ef
commit=741dbf573a64b6a1e1e6b7c1131a0f8153a28441
tree=48678c8a563f7598ae37e5fc70a66de534168959
signature=UNSIGNED_ANNOTATED_TAG

crate=aws-lc-sys
ref=refs/tags/aws-lc-sys/v0.42.0
tag_object=783d782a13ca4cdfc4fca004aee5d7f1b5fb2171
commit=741dbf573a64b6a1e1e6b7c1131a0f8153a28441
tree=48678c8a563f7598ae37e5fc70a66de534168959
signature=UNSIGNED_ANNOTATED_TAG
```

Literal remotes are `https://github.com/rustls/rustls.git` and
`https://github.com/aws/aws-lc-rs.git`. Tag signatures are corroboration; the
normative crate authority is exact sparse-row checksum, exact artifact bytes,
WebPKI, two independent captures and frozen VCS identity. No unsigned tag is
described as signed.

Surface and Python acquisition locators are literal:

```text
https://gitlab.freedesktop.org/wayland/wayland/-/releases/1.25.0/downloads/wayland-1.25.0.tar.xz
source-lock-ref=SL-WAYLAND-PROTOCOLS-1_49
https://github.com/KhronosGroup/Vulkan-Loader/archive/refs/tags/vulkan-sdk-1.4.350.1.tar.gz
https://github.com/KhronosGroup/Vulkan-Headers/archive/refs/tags/vulkan-sdk-1.4.350.1.tar.gz
https://github.com/llvm/llvm-project/releases/download/llvmorg-22.1.8/llvm-project-22.1.8.src.tar.xz
```

Wayland sidecars are the exact archive URL plus `.sig`; neither redirects.
Vulkan has one exact 302 to its codeload tag path. LLVM release API is
`https://api.github.com/repos/llvm/llvm-project/releases/tags/llvmorg-22.1.8`,
release ID 340179026, asset ID 449271625, asset-row SHA-256
`0977a8b84dfce5099a3c77246cdec030dc2f94062233329fcf5bb8d1bd1fa833`,
and one 302 to the exact release-assets path frozen in the native capsule.

Python generator source rows are:

| Source-lock ID | Authentication |
| --- | --- |
| `SL-MAKO-1_3_12` | WebPKI plus council SHA |
| `SL-MARKUPSAFE-3_0_3` | mandatory PEP 740 |
| `SL-PYYAML-6_0_3` | WebPKI plus council SHA |
| `SL-PACKAGING-26_2` | mandatory PEP 740 |

The exact version API, artifact URL and selected-row JCS SHA-256 are the
same-ID records in `native_toolchain_capsule_v2.md` and source-lock v2.

The exact sizes and artifact SHA-256 values are the four native-capsule source
table rows. Selection is one exact non-yanked `sdist` filename and the closed
`PyPIReleaseFileRowV1` field projection; the whole mutable API response is not
stable identity. MarkupSafe Integrity bytes are 9,208 bytes, SHA-256
`826b5d3da9af488e8d4100ba99cdf202a876a5040f9c050e47d6d451f42507b9`,
publisher `pallets/markupsafe`/`publish.yaml`/`publish`. Packaging Integrity
bytes are 9,601 bytes, SHA-256
`27fb8591c0c3459e6852a1fbc3314f92e652a6dfaf0b68751cfef0b4bbe19e38`,
publisher `pypa/packaging`/`publish.yml`/`pypi`. DSSE subject, artifact digest,
Fulcio identity, Rekor inclusion and Fulcio CT inclusion are mandatory. Mako
and PyYAML cannot silently adopt a later attestation.

V1-000A authenticates each row by the closed per-source method in
`native_toolchain_capsule_v2.md`: signed Debian indexes; exact GNU/Linux/QEMU/
freedesktop detached OpenPGP keys and signatures; signed Rust manifests;
Python's pinned Sigstore identity, Rekor entry and trusted-root bytes; or the
explicit `WEBPKI_PLUS_COUNCIL_SHA256` fallback where upstream publishes no
independent signature path. Go is in that last class; no nonexistent Go PGP
signature is claimed. Key bytes, signature/bundle bytes, signer identity,
validity/revocation state and source signing time are source-lock objects. A
missing mandatory sidecar, expired/revoked/wrong signer, stale Sigstore root,
or WebPKI substitution for a mandatory detached signature fails closed before
offline execution.

Every source row has exactly one `verification_level` from
`UPSTREAM_IDENTITY_VERIFIED`, `AUDIT_BYTES_VERIFIED`, and
`V1_000A_AUTHENTICATED`. Only the last value is a causal input. Matching a
review memo, API projection, streamed hash or sidecar digest cannot promote a
row or prove signature verification over archive bytes.

Selected glibc bytes come from official remote
`https://sourceware.org/git/glibc.git`. The normalized source command is
exactly `git archive --format=tar --prefix=glibc-2.43-tetra/` followed by the
selected commit. The release tag
`5d3654a1b7dccb7959df975ab26868612dbcd24e` and official tar SHA-256
`d9c86c6b5dbddb43a3e08270c5844fc5177d19442cf5b8df4be7c07cd5fa3831`
are provenance baselines, not production source substitutes.

Every transitive Cargo row is exact in `Cargo.lock`; every vendored path has a
separate digest and build/test/relink run with network disabled. The custom
entry, linker script, exact-stack NPTL patch, clone3 patch, glibc single-arena
patch, glibc RTLD patch, AWS-LC static-memory patch, exact stack, allocator,
seccomp, Linux/trace and Broker projection digests, build image, environment
and full argv are first-class release-root subjects. V1-069C owns the immutable
builder, schemas, crate/toolchain/vendor/patch closure and substrate rehearsal.
V1-074, after V1-070..V1-073R, invokes that unchanged producer to materialize
the final semantic broker ELF, application-object set, link map, relink receipt,
source-offer record and relink archive. This ownership split prevents V1-069C
from claiming final application objects before their source tasks exist while
retaining one producer implementation. V1-104 independently performs the
two-root network-denied replay; V1-120 only packages the verified subjects.
A source, patch, flag, selected object, authority or build-image change
invalidates the broker and every downstream package/evidence row.

`tools/cmd/build-release-archives` is the sole canonical archive producer. A
shell entry point may validate argv and `exec` it, but may not enumerate,
transform, compress, hash or copy archive content. Its binary archive must place
the Go tool at `bin/tetra` and the separately authenticated broker at
`libexec/tetra/tetra-actor-broker`; a Go production broker symbol or missing
broker image rejects.

Archives are deterministic POSIX USTAR plus gzip, built from a clean tree with
commit `SOURCE_DATE_EPOCH`, sorted names, uid/gid zero, empty owner names, fixed
modes, gzip level 9, empty name/comment, zero mtime and OS byte 255.
`MANIFEST.json` binds every other path, mode, size and SHA-256 and excludes
itself. Binary/source caps are respectively 512/65,536 entries, depth 16/32,
240-byte UTF-8 paths, 256 MiB per regular file, 1 MiB/16 MiB manifest,
1 GiB/8 GiB expanded bytes and 512 MiB/2 GiB compressed bytes.

Broker source/relink delivery is a separate deterministic subject named
`tetra-actor-broker-relink-v1.tar.gz`. Its manifest is closed and contains:

- normalized `glibc-2.43-tetra/` source bytes at the selected archive digest;
- exact source patches for clone3-only fallback, private exact-stack NPTL,
  glibc single-arena allocation, RTLD pre-first-CALL SHSTK and AWS-LC static
  memory override;
- every non-system Rust/AWS/native source and license/notice byte used by the
  broker, plus the complete Cargo vendor tree and lock file;
- application and AWS-LC object/archive members before static glibc linkage,
  with selected-member ordinals/digests and no private material;
- custom entry, linker script, build configuration, response files, link map,
  toolchain/source manifest, exact stack, allocator, seccomp, Linux/trace and
  Broker authority preimages, graph instance/schema, focused validators/tests
  and deterministic environment/argv; and
- `relink.json` plus a network-denied validator that rebuilds the pinned glibc,
  relinks the broker, reparses the typed SHSTK closure and reproduces the release
  image digest from two different absolute roots.

The release-root manifest binds that archive, a canonical license report and a
technical source-offer record. Missing application objects, an unreplayable
command, source/patch drift, absolute build path, network access or failure to
relink is `SUPPLY_RELINK_INCOMPLETE`. A separate negative fixture modifies one
benign glibc source row and proves that relink consumes the replacement rather
than a hidden prelinked glibc object; that fixture is permanently
`promotable:false`. No legal adequacy is claimed without the external token.

The canonical installer is a static versioned binary. Shell extraction is not a
trusted installation path. Before extraction it enforces:

- at most 512 entries;
- path depth at most 16 and UTF-8 path length at most 240 bytes;
- file size at most 256 MiB and total expansion at most 1 GiB;
- exact regular-file/directory allowlist;
- no absolute path, `..`, NUL, duplicate or case-colliding name;
- no symlink, hardlink, device, FIFO, sparse entry or unrecognized PAX record.

Writes are descriptor-relative and no-follow. The installer acquires a lock,
uses same-filesystem staging, fsyncs files and directory, validates installed
bytes, atomically renames and rolls back the staging name on failure. It never
overwrites an unmanaged path and never selects an executable with `find`.
Documentation must not recommend `curl | bash`.

The installer trust root is independent of the candidate, archive, checksum,
release root and GitHub Release response. `InstallerTrustRootV1` is a closed JCS
policy with exactly these values:

```text
schema = tetra.installer-trust-root.v1
version = 1
cosign_version = 3.1.1
bootstrap_root_sha256 = 836bff947925edfc23eb9ce17af66fb1e43bb5e2bdd240520985ae52b585eae9
terminal_root_version = 15
terminal_root_sha256 = 73747011d0857ada15479a16c4cae0f3ed03aac698b523b97e1de314ac9d9ca8
trusted_root_sha256 = 6494e21ea73fa7ee769f85f57d5a3e6a08725eae1e38c755fc3517c9e6bc0b66
signing_config_sha256 = 0f5f38554e29e770d4d5d6f0e1b51fcbf84f61dc6934530a09b7a901eaad5bee
expected_issuer = https://token.actions.githubusercontent.com
expected_repository_id = 1128440217
expected_owner_id = 129595369
expected_workflow =
  "https://github.com/BoSuY0/Tetra_Language/" ||
  ".github/workflows/release-publish.yml@refs/heads/main"
required_subjects = [release-root.json, publication-intent.json,
                     git-tag-object, oci-manifest]
require_sct = true
require_rekor = true
allow_online_root_replacement = false
```

The RFC 8785 digest of that field set is
`5a0475383d1264dca51f0a18dd22e2f91585b7ed7febf49b2c5c803c58660f9d`.
The policy is compiled into the static installer and separately published from
the versioned source policy path; candidate assets may name the digest but may
not supply or replace the bytes. An existing trusted Tetra installation or an
external Cosign invocation using those pinned bytes verifies the installer
binary before execution. The installer then verifies the authorization, bundle
and selected archive against the embedded policy before parsing the archive.
Supplying `--trust-root` from the same release, accepting a checksum beside the
archive, network-refreshing the root or trusting GitHub TLS alone is forbidden.

## 9. OCI and Linuxbrew contracts

`tools/cmd/build-oci-layout` is the sole canonical OCI producer;
`tools/cmd/validate-v1-oci` independently reconstructs it. Docker, BuildKit,
buildx, a daemon import and `Dockerfile` are forbidden canonical producers.
The OCI Image Specification is 1.1.1. The runtime is `scratch`, UID/GID
65532:65532. Only sealed binaries, stdlib/runner subjects and the pinned CA
bundle are copied. There is no shell, package manager, root runtime, online
mutation or dirty context. Two isolated Go producers must yield equal OCI
index, manifest, config, layer and layout-tar digests.

The CA upstream update is `2026-05-14T03:12:02Z`. The bundle path is
`packaging/ca/mozilla-cacert-2026-05-14.pem`, size 189,462 bytes, 121
certificates and SHA-256
`86a1f3366afac7c6f8ae9f3c779ac221129328c43f0ab2b8817eb2f362a5025c`.
Its Mozilla `certdata.txt` SHA-256 is
`77130ef91213772844561fbd3aa31d413b25c2ac7f576fea3bc3bbff7ef93489`;
the extractor is curl `mk-ca-bundle` 1.33 under MPL-2.0.
It is rejected when more than 90 days older than candidate creation; a verified
date-versioned successor invalidates binary/archive/OCI/package/signature
evidence and never silently replaces this path.

The OCI caps are 16 layout files, 1 MiB per JSON object, 512 layer entries,
1 GiB raw layer, 512 MiB compressed layer and 1 GiB deterministic layout tar.
ORAS is exactly 1.3.3; its official Linux AMD64 archive is 4,668,550 bytes with
SHA-256
`9ce999f8d2de03fc03968b29d743077a58783e545e5eaa53917ca177352d0e59`.
Its checksum-file SHA-256 is
`5cf7ff102a941bdb35e8eabfc8cbe937c5387d20e7a2ee75dc4be90410e462cd`.
Publication copies the sealed layout under exactly the semantic candidate tag
and reads its digest back. OCI tags `latest`, `v1` and `v1.0` do not exist in
the v1 policy.

Linuxbrew uses a custom-tap, Linux-only binary formula with exact release URL and
SHA-256. It has no `head`, mutable Go build dependency or macOS claim. Formula
bytes are a signed-root subject; its test checks `tetra`, the `t` symlink and the
exact version. The intent binds the tap default ref, exact parent, formula blob,
resulting tree and one-parent commit. `homebrew-tap-app-v1` creates those Git
objects, proves the ref still equals the parent and performs one `force:false`
fast-forward. It never fetches a new parent, rebases, merges or retries after a
branch race. This exact-parent fast-forward is the last publication write, and
its remote bytes must match the transaction digest. Credentials never appear in
URL or argv.

## 10. Failure behavior and rollback

All static inputs and each destination's prestate are validated before that
destination's external mutation. Every mutation is followed by immutable
receipt write and independent readback before the next step. Canonical failure
codes are:

- `SUPPLY_SOURCE_DIRTY`;
- `SUPPLY_INPUT_DIGEST_MISMATCH`;
- `SUPPLY_SBOM_NONCANONICAL`;
- `SUPPLY_LICENSE_UNMAPPED`;
- `SUPPLY_PROVENANCE_SUBJECT_MISMATCH`;
- `SUPPLY_TRUST_ROOT_STALE`;
- `SUPPLY_SIG_IDENTITY_MISMATCH`;
- `SUPPLY_SIG_TLOG_MISSING`;
- `SUPPLY_A7_UNDECIDED`;
- `SUPPLY_PERMISSION_ELEVATION`;
- `SUPPLY_CREDENTIAL_DOMAIN_CROSSING`;
- `SUPPLY_RECEIPT_ARCHIVE_CYCLE`;
- `SUPPLY_SECURITY_GRAPH_MISMATCH`;
- `SUPPLY_SECURITY_ARCHITECTURE_ONLY`;
- `SUPPLY_SECURITY_RUNTIME_UNVERIFIED`;
- `SUPPLY_SECURITY_RECEIPT_ROOT_MISMATCH`;
- `SUPPLY_CONTROL_SEAL_VERDICT_MISMATCH`;
- `SUPPLY_ARCHIVE_UNSAFE_ENTRY`;
- `SUPPLY_TOOLCHAIN_PIN_MISMATCH`;
- `SUPPLY_SELECTED_OBJECT_UNCLOSED`;
- `SUPPLY_RELINK_INCOMPLETE`;
- `SUPPLY_INSTALL_PARTIAL`;
- `SUPPLY_INSTALL_ROOT_SUBSTITUTION`;
- `SUPPLY_OCI_MUTABLE_ONLY`;
- `SUPPLY_PUBLISH_REBUILD_FORBIDDEN`;
- `SUPPLY_TAP_PARENT_MOVED`;
- `SUPPLY_TERMINAL_VERIFIER_MISMATCH`;
- `SUPPLY_PUBLISH_PARTIAL`.

Rollback never deletes a tag, release, image, formula or historical evidence.
Before publication, the transaction is abandoned and a new RC counter is used.
After any external mutation, the transaction is resumed idempotently with the
same bytes or superseded by a later monotonic version.

## 11. Required negative tests

Tests must cover:

- artifact/root/provenance substitution and incomplete subject sets;
- 17 or 19 authority nodes, 36 or 38 edges, reordered edges, a changed direct
  parent, wrong owner ancestry or a copied authority-closure digest;
- architecture `PLAN_CONSISTENT` used as runtime evidence, private
  `CAPTURED_NOT_VERIFIED` used as a release input or a producer self-verdict;
- graph/authority mismatch between architecture report and public runtime
  verdict, stale capture digest, reopened invalidation state or generation mix;
- receipt-root missing/extra/duplicate/reordered labels, unordered-object hash,
  V3 digest substitution or a root computed from V3's internal raw root;
- C2/L1/S2/X2/Y1/V2 control-seal input, schema-field translation, V3 restamp,
  `technical_promotion_eligible=false` or external authorization claimed true;
- stale ABI, schema, tool, policy or trusted-root reuse;
- wrong repository, owner, workflow, ref, SHA, trigger or environment;
- missing Rekor inclusion and expired or untrusted root;
- public signing before A7 and any signature-bearing fixture/test-vector ancestry;
- signing the release root instead of `PublicationAuthorizationV1`;
- stale intent/preflight, late signing or late first mutation;
- missing/conflicting/cancelled A7 classified as `GO` or explicit rejection
  collapsed with `UNDECIDED`;
- `NO_GO` or `UNDECIDED` followed by publication OIDC, signing, visibility or
  destination mutation;
- reusable-workflow permission elevation, `secrets:inherit`, credential reuse
  or two credential profiles visible to one command;
- dirty binary paired with a clean source archive;
- wrong Rust/glibc/GCC/binutils/Linux/CMake/Ninja/Python/crate byte, Cargo
  network access, changed source patch/flag/link map, unclassified executable
  member or final broker mask other than exact SHSTK 2;
- pristine/2017 Go source on a causal edge, moving Go branch resolution,
  missing V1-000H Go suffix, maintained-root/dist/hello/1.17.13 failure,
  unequal four-cell tree, retained suffix output, binary/gccgo fallback or a
  success after `CAPSULE_GO_BOOTSTRAP_UNSUPPORTED`;
- inferred or redirected Wayland/Python/crates.io URL; Vulkan/LLVM unlisted
  redirect, tag retarget, archive regeneration, commit/tree/asset mismatch, or
  unsigned tag represented as signed;
- zero/two Python sdist matches, selected-row JCS drift, yanked row, PEP 740
  downgrade, wrong publisher/SAN/DSSE subject, missing Rekor/Fulcio CT proof,
  or an authentication-mode upgrade without a successor decision;
- altered/duplicate/yanked sparse row, checksum/artifact disagreement, wrong
  crate feature/build script/vendor path, tag-object/commit/tree drift, or a
  registry/download URL inferred instead of consumed from the frozen config;
- `UPSTREAM_IDENTITY_VERIFIED` or `AUDIT_BYTES_VERIFIED` used causally,
  sidecar digest treated as signature validation, or P168/P176/P179 review
  evidence reused as capture/runtime/release evidence;
- missing/incomplete glibc source offer, notice/license byte, application object,
  relink command or source patch; hidden prelinked glibc object; failure to
  reproduce the broker in two clean absolute roots; and any technical relink
  PASS presented as a legal conclusion;
- traversal, absolute path, link escape, duplicate, device, FIFO, sparse/PAX
  entry and decompression bomb;
- hostile prefix, partial write, interrupted rename and unmanaged overwrite;
- candidate-supplied installer root, same-channel checksum trust, online root
  replacement or archive parsing before independent signature verification;
- Docker/buildx canonical production, root OCI user, shell/package manager,
  mutable or stable-alias tag, dirty context and drift;
- formula `head`, mutable build dependency, URL injection, tap mismatch, moved
  parent, rebase/merge, force update or retry on a different parent;
- GHCR push treated as first-public authority;
- `PublicSignedReceiptV1` containing archive receipts, a sidecar self-reference,
  multipart archive upload or object over 4,294,967,296 bytes;
- any producer other than V1-145 claiming `publication_complete`, or V1-146
  upgrading a partial/failed terminal receipt;
- publish-time build, repack, normalization, `--clobber` or replacement;
- report reuse after producer, schema, ABI, runtime, policy or root change.
- either rejected
  `docs/contracts/release/native-bootstrap-source-lock.v1.schema.json` or
  `docs/release/v1_0/native-bootstrap-source-lock.v1.json` path, its schema ID,
  or a compatibility alias accepted, emitted or consumed.

## 12. Compatibility and migration

The v1 publication compatibility boundary starts at canonical
`FINAL_UNSIGNED` bytes and ends only at a V1-145 passing
`RemoteVerificationReceiptV1` plus its valid `ReleasePublicProjectionV1`. No
earlier receipt, `GO`, successful job or complete mutation chain is release
success.

Current `release-packages.yml`, `install.sh`, `Dockerfile`, formula renderer and
checksum-only artifacts remain diagnostic inputs only. They cannot be wrapped or
restamped into compliance. Migration creates the checked schemas and validators,
splits prove/publish permissions, replaces shell/Docker canonical production
with the Go archive/OCI producers, replaces extraction, builds all package lanes
against one unsigned root, validates signing policy with offline conformance
vectors and permits the first live signing operation only after A7.

The predecessor three-authority report, topology-coupled replacement receipt
and C2/L1/S2/X2/Y1/V2 control-seal lineage are historical rejection evidence.
There is no compatibility adapter. Migration regenerates the 18-node graph
report, runtime capture, independent public verdict and C3/L2/S3/X3/Y2/V3
lineage from current source and runtime bytes, then creates a new release root.

Previously published version identities are never replaced. Current artifact
readers may remain for historical inspection but must emit `promotable:false`.

## 13. Evidence, reviewers and change control

Independent reviewers:

- `/root/p12_supply_chain`;
- `/root/p09_security_privacy`;
- `/root/p11_ci_evidence`.

Review result: keyless split-root design accepted; public signing moved after A7
because the repository is private; GitHub attestations demoted to supplemental;
static private keys, checksum-only trust, Docker/buildx canonical OCI and a
monolithic publisher rejected. TD-013-P further freezes four signed byte
subjects, four typed capability subjects, tri-state A7 observation, permission
ceilings, six authority profiles, timing windows, receipt sidecar and exact
RC/final destination order.

Evidence producers and schemas are created by V1-104, V1-115 and V1-120 through
V1-123. V1-134 and V1-143 prepare immutable unsigned RC/final transactions.
V1-135 and V1-144 publish only after the corresponding GO A7 record. V1-145 is
the sole terminal publication verifier and projection producer; V1-146 is a
network-denied consumer that checks consistency for maintenance handoff without
issuing a publication verdict.

V1-069C is the sole broker substrate, toolchain and relink-producer
implementation/schema owner; V1-070..V1-073R may add Rust semantic modules only
against that frozen closure. V1-074 invokes the unchanged producer after those
modules exist and is the sole materialization owner for the final broker image,
application-object set, link map, source-offer record and relink archive.
V1-104 independently replays every pin, selected member, patch,
license/source-offer row and relink receipt before any release-root consumer
may treat the broker as promotable. No V1-074 or publication task may construct
a substitute builder/toolchain/schema or repair a missing V1-069C subject.

The architecture validator remains at the compatibility filename
`scripts/release/v1_0/validate-p75-security-contract.py`; the filename and its
`P75A2xx` code namespace do not confer predecessor task, topology or promotion
authority. Its only success schema is
`tetra.release.security-architecture-validation-report.v2`.

The command shape is exactly:

```text
python3 scripts/release/v1_0/validate-p75-security-contract.py
--repo .
--graph docs/contracts/release/v1-security-authority-graph.v1.json
--graph-schema docs/contracts/release/v1-security-authority-graph.v1.schema.json
--report-schema docs/contracts/release/
v1-security-architecture-validation-report.v2.schema.json
--out <new-private-staging-report>
```

The line wrap before the report-schema filename is presentational: the command
passes one repository-relative argument. Success is exactly
`PLAN_CONSISTENT`, `P75A200_PLAN_CONSISTENT`, `ARCHITECTURE_ONLY`, 18 nodes,
37 edges, equal two-pass capture digests and implementation/runtime evidence
`NOT_EVALUATED`. Failure emits one four-field compact JSON object to stdout,
exits nonzero and creates no success report.

Runtime collection is exact:

```text
tetra collect-broker-security-evidence
--architecture-graph docs/contracts/release/
v1-security-authority-graph.v1.json
--attempt <64-lowercase-hex-attempt-id>
--raw-root <new-private-attempt-root>
--out <new-private-capture>
```

The private capture uses
`tetra.release.broker-security-evidence-capture.v1` and always states
`CAPTURED_NOT_VERIFIED`. It cannot enter the release root. The independent
verifier command is exact:

```text
python3 scripts/release/v1_0/validate-broker-security-evidence.py
--capture <private-capture>
--raw-root <private-attempt-root>
--architecture-graph docs/contracts/release/
v1-security-authority-graph.v1.json
--out reports/v1_0/security/broker-security-evidence-verdict.v1.json
```

The public verdict must validate against
`v1-broker-security-evidence-verdict.v1.schema.json` and state only
`EVIDENCE_VERIFIED`. Producer and verifier source digests and executable
digests must both differ. The verifier independently rebuilds the raw Merkle
root, exact receipt root, eight campaign roots and closed invalidation vector;
producer verdict text is not an input.

V1-104 admits a release-root security binding only when:

1. the architecture report matches the exact graph, authority closure and its
   current independently recomputed input digest;
2. the public runtime verdict matches that graph and authority closure, the
   current capture digest and one closed invalidation generation/input vector;
3. its exact receipt root contains the current canonical V3 control-seal
   verdict digest and all other ten required labeled receipt roots;
4. V3 independently satisfies every section 1.3 condition;
5. the source/index are clean and every schema, validator, executable, image,
   kernel, filter, receipt and campaign input matches the same candidate;
6. the section 1.4 object is recomputed, canonicalized and create-only sealed.

A changed projection, graph/schema, owner ancestry, validator/test, compiler,
linker, image, kernel, seccomp object, receipt, V3 claim, campaign, environment,
collector, verifier, raw manifest, invalidation vector or Python runtime
invalidates the corresponding report/verdict and every transitive broker,
package and release consumer. Old files remain historical evidence; copying,
field translation, status editing, digest restamping and cleanup cannot renew
them.

Any change to this contract, A7 classifier, permission or credential profile,
repository visibility/identity, authorization subject, installer/trusted root,
workflow identity, producer, validator, schema, tool, Action, image, artifact,
license policy, package format, public projection, source URL, selected index
row, tag object, commit, tree, authentication mode, verification level, Go
rehearsal or publication order requires a new versioned decision, negative-test
update and complete transitive evidence recollection.
No prose review or historical report can amend the contract.

The transaction child contract and its digest are compatibility inputs. A
change to its bytes invalidates this contract's review evidence until an
explicit successor decision reconciles the difference. Publication receipts
are immutable and create-only; repository or CI cleanup is never a recovery
operation.

Additional independent architecture/source reviewers for this revision are
`/root/p168_toolchain_successor`, `/root/p176_surface_toolchain`, and
`/root/p179_toolchain_primary_source`; final adjudicator is `/root`. P179's two
P1 classes were accepted, while inconsistent VCS values were independently
replaced from official refs and commit objects. These are agent reviews, not
human signatures.

Residual canonical P0 findings in this contract: `0`.

Residual canonical P1 architecture decisions in this contract: `0`. The P207
security graph projection cascade is current. Renderer, roadmap, ledger,
task-I/O, local-output, authority-registry and release projections remain one
downstream generation-3 publication transaction; predecessor values cannot be
copied forward or treated as current evidence.

Residual risks are operational only: protected environments and credentials do
not yet exist, no legal approval is inferred, cross-host reproducibility and
production signing have not run, and the selected validators are implementation
tasks. These facts do not reopen A12.

## 14. Security-authority projection

This node is the terminal technical supply-chain authority. It consumes only
the exact parent projections below; an unchanged filename or historical report
cannot substitute for a changed parent digest.

<!-- BEGIN SUPPLY_CHAIN_SECURITY_V1 -->
```text
schema=tetra.security.supply-chain.v1
decision=TD-013-P
implementation_owner=V1-104
parent.BROKER_READINESS.projection_sha256=c55a30ed4a9d72f80c0380a6e8d89c4d446e04e67b0ef3603932cef7a4b86455
parent.BROKER_SUPERVISION.projection_sha256=27db207f289000c16aab3f76f58545228e39228dcc1b00cca670607e0e321bef
parent.CONTROL_SEAL_EVIDENCE.projection_sha256=df7c628c97ba7f39db6d73db42bc489d1298cf0d95165bfcbd7c0400d7d07684
parent.RUNTIME_OBJECT_TRUST.projection_sha256=d922e050b19b0400fc03592b3410312c67fe4971df665d0f6d89940ea9f2dc26
parent.SECURITY_PRIVACY.projection_sha256=0a3f63b8587006fb0553d554f757349f92d0c9f2fcb4c3bc949eff9590d1384d
parent.SURFACE_HOST_CAPABILITY.projection_sha256=776f2bdeb0e83bb80cab8d1438ea571d0206149350e1b330540fee11c3f4074f
parent.ACTOR_CREDENTIAL_RUNTIME.projection_sha256=b426a7582f2aebbfe0c98fcdd937e452e962fbe4e86bd4f2eafa67d3b52d25c4
release_root=DETERMINISTIC_UNSIGNED_SUBJECT_GRAPH
provenance=PORTABLE_IN_TOTO_SLSA_SUBJECT
sbom=CANONICAL_SPDX
signing=KEYLESS_SIGSTORE_GITHUB_OIDC_AFTER_A7_ONLY
installer_trust=PINNED_OFFLINE_ROOT_INDEPENDENT_OF_CANDIDATE
oci=ROOTLESS_REPRODUCIBLE_NO_SHELL_OR_PACKAGE_MANAGER
licenses=MACHINE_CLOSED_POLICY_WITH_EXTERNAL_LEGAL_ROWS_TYPED
toolchain=EXACT_VERSION_ACTION_IMAGE_AND_DIGEST_PINS
retention=CREATE_ONLY_CONTENT_ADDRESSED_NONDESTRUCTIVE_ARCHIVE
dirty_worktree=NONPROMOTABLE
report_reuse=FORBIDDEN_AFTER_ANY_PARENT_OR_PRODUCER_CHANGE
publication=A7_RC_OR_A7_FINAL_HUMAN_GO_NO_GO
credentials=EXTERNAL_HUMAN_GATE
legal_signature=EXTERNAL_HUMAN_GATE
fallback=FORBIDDEN
```
<!-- END SUPPLY_CHAIN_SECURITY_V1 -->
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=7940227594b8df701723a56ffffb706be2e499a7d982589113b643f2a295061c
payload_sha256=68293311d04dede607f263fac802be61e7100d519295b4e8170a20429ad6028c
-->

The exact inner UTF-8/LF bytes with one final LF form this projection.
