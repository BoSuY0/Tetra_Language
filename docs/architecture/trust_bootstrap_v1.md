# Tetra Trust Bootstrap and Credential Custody v1

Status: `DECIDED`

Decision ID: `TD-008-TB`

Decision parent: `TD-008-SP1`

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

This child decision freezes the trust-anchor bootstrap, rollback state, root
separation, TLS credential handoff and private-key custody consumed by the
privacy runtime and Actor Node Agent. It is implementation authority, not a
claim that the facilities already exist.

## 1. Provenance and observed state

The decision was produced on branch `main` at repository commit
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09`. The worktree was dirty; existing
user-owned modifications and six deleted `dumps/*` paths were read-only inputs.

Direct architecture inputs at adjudication were:

- `cli/internal/actornet/broker.go` =
  `038d41d6f93afa9a3452865996bfdcc5bcb33efafa8a53100ae9db92ab8edeec`;
- `docs/architecture/security_privacy_v1.md`, canonical
  `SECURITY_PRIVACY_AUTHORITY_V1` projection SHA-256
  `0a3f63b8587006fb0553d554f757349f92d0c9f2fcb4c3bc949eff9590d1384d`;
- `docs/architecture/execution_kernel_v1.md`, canonical
  `EXECUTION_KERNEL_SECURITY_V1` projection SHA-256
  `0aa7bacb640f55be1660d6084334724132f77d32187699d0415002b13f960761`.

Historical Actor drafts were navigation inputs only and are deliberately not a
trust-bootstrap digest dependency: TD-005-D consumes this decision, so a
reverse whole-file dependency would create a digest cycle. Independent
reviewers were
`/root/scm_rights_ipc_adjudication`, `/root/p09_security_privacy` and
`/root/p06_actor_runtime`; these are agent IDs, not human signatures.

The production-TLS/custody successor additionally consumes the independent
P75 broker adjudication (SHA-256
`18c2ff11cd9328b29c163423d8ec9de5fc1a4c14bb942c6991fa6268e55c54e0`)
and primary-source correction record (SHA-256
`3dda1c293e2b6aa096c3c51ea056b95f46e801e8a221c8e14834ac35e0647c6e`).
Those records supersede only the former Go TLS/signer substrate. Root,
certificate, handoff and rollback semantics in this document remain.

The public/private boundary and authority-ownership successor additionally
consumes independent cross-review P148, SHA-256
`3dd9ad8f8cd9da5b343f6ec42a30a6b5b527a897cd378a0531306169b042a275`.
The successor closes two false digest claims, type confusion in the public
projection, a generic proof-of-possession path and composite graph ownership.
`/root/p148_trust_boundary_crossreview` is an AI reviewer ID, not a human
signature or approval.

The production signer additionally consumes these exact non-self-referential
authorities:

```text
schema=tetra.security.trust-bootstrap-binding.v3
consumer=trust_bootstrap_v1
broker_worker_stack_geometry_decision=P92-BROKER-WORKER-STACK-GEOMETRY-V1
broker_worker_stack_geometry_digest=53cfcc6d7238e053923b233aede5351c92c3dcdbce175232d42d754382c46ad9
broker_arena_allocator_digest=d85098285b8c82e90079eafda1d94cf1a66fa9e6463ebe7310a27cb81b84d3be
seccomp_compiler_projection_sha256=a0c48b544c05279546c8cc17b50cec1e789acfb2ce21038949f6b8f7bbfc943f
security_privacy_projection_sha256=0a3f63b8587006fb0553d554f757349f92d0c9f2fcb4c3bc949eff9590d1384d
trace_isolation_bundle_sha256=ca94b0b1bca2eafaaf9a1a468779a0f85a36bfcbe4bf3c343f094435bf679c7c
credential_profile_sha256=cc8288f2d8f025a73208a0d9a36645a05b789e80c684606baf740c77655d24b0
architecture_graph=docs/contracts/release/v1-security-authority-graph.v1.json
claim_scope=ARCHITECTURE_ONLY
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=3cb7cd15329e04839e5f47a1b87bf147766ccbd959f854683ac4cd6021d6b438
payload_sha256=c8aa86aa37d24192a98fdc2ff718ffaaf026bef65df2a15a25fe250287be958d
-->

These exact architecture inputs have no dependency on roadmap counts, review
packet IDs or a mutable P100 replacement transaction. Runtime and release
evidence must bind this generation separately.

Credential custody consumes only the preserved Broker role filters from the
32-object v2 bundle. Control-seal variants C5..C7 contain no signer or secret
fd source and cannot be used as a credential-worker compatibility profile.

Observed gaps were decisive: the privacy and cluster documents named offline
roots but supplied no bootstrap verifier key, privileged provisioning path,
persistent rollback floor or TLS leaf-key custody. Consequently an implementer
would otherwise have to invent TOFU, a path convention or a private-key API.

### Decision-record field map

- Problem: v1 had no non-TOFU trust-anchor bootstrap, persistent rollback floor
  or bounded node TLS private-key custody contract.
- Current observed state: security and Actor contracts named roots and signed
  views but did not define their initial verifier, installation transaction or
  process-local signer ownership.
- Hard constraints: fail closed before readiness, pairwise key-domain
  separation, no production secret in repository/evidence/ordinary allocator
  memory, deterministic offline verification, bounded Linux-x64 implementation
  and no hardware-token prerequisite.
- Affected modules/contracts: `internal/trustbootstrap`,
  `compiler/internal/actorbroker`, the public-only Go oracle/launcher, Actor
  authority/membership/revocation views, privacy-root publication, TLS session
  construction, provision/validation tools and the schemas in sections 4, 5
  and 8.
- Selected design and exact invariants: the fourth weighted alternative is
  authoritative; sections 3 through 9 are indivisible invariants and no
  consumer may select a subset or a legacy fallback.
- Ownership and lifecycle: V1-101T owns only public bootstrap/state/provisioning
  and public projection contracts; V1-073 alone owns Rust parsing of the
  secret-bearing memfd, locked custody, TLS and operations 6/7. The privileged
  provisioner owns filesystem replacement; one pre-ready Rust process owner
  adopts the credential memfd; one opaque signer owns locked secret pages until
  drain and verified zeroization. V1-074 is the sole runtime aggregate owner;
  V1-102 is an independent quality consumer. Neither moves either ownership
  boundary backward.
- ABI/data layout: the binary envelopes, 4,096-byte two-slot state and
  320-byte credential header in sections 4, 5 and 8 are exact.
- Failure behavior: any ambiguity, rollback, path/key substitution or custody
  failure preserves no false readiness and exposes no secret-bearing detail.
- Concurrency/memory ordering: one owner constructs an inactive public slot,
  then release-publishes its generation-tagged selector; readers acquire-copy
  immutable public values and never retain a slot or secret-page pointer.
- Resource limits: JCS inputs are bounded to 16,384/4,096 bytes, state to 4,096
  bytes, a credential bundle to 8,544 bytes and signer concurrency to its fixed
  preallocated in-flight table.
- Migration path: a deployment without these files must run the privileged
  epoch-one provisioner, then start a fresh process; root or leaf rotation also
  uses provision plus process replacement, never hot mutation.
- Compatibility: exact schema/layout/domain/path/profile digest equality only;
  unrecognized fields, PEM/TOFU fallback and permissive readers are incompatible.
- Negative tests and evidence gates: sections 10 and 11 are mandatory and bind
  every nonsecret input, producer, validator and state transition.
- Rejected alternatives: environment/ordinary files, compiled secrets and
  mandatory hardware-only custody are rejected by the weighted matrix.
- Residual risks: privileged filesystem rollback, live host-memory compromise,
  kernel compromise and crash-time copies outside owned pages remain explicit
  nonclaims.

## 2. Alternatives and adjudication

Weights are correctness 30, security 25, root separation 15, rollback 10,
portability 10, machine proof 5 and migration 5.

Columns C/S/Sep/R/P/Pf/M are the weighted criteria in the order above.

| Alternative | C | S | Sep | R | P | Pf | M | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Environment or ordinary PEM/JSON paths | 12 | 5 | 6 | 2 | 10 | 2 | 5 | 42 |
| Compile roots and leaf private key into the executable | 18 | 10 | 6 | 4 | 8 | 4 | 2 | 52 |
| Mandatory TPM/HSM/PKCS#11 | 30 | 25 | 15 | 10 | 2 | 4 | 1 | 87 |
| Selected design | 30 | 25 | 15 | 10 | 10 | 5 | 3 | **98** |

The selected design is dual-signed bootstrap, two-phase credential handoff and
a locked AWS-LC signer inside the production Rust broker. Mandatory hardware
custody is an allowed future backend but is not a v1 prerequisite: generic
Linux availability and deterministic offline verification are hard
constraints. Environment roots are
TOFU/path substitution. Compiled private keys make artifact compromise an
identity compromise and require a rebuild for rotation.

## 3. Root and key separation

The following key domains are pairwise non-substitutable:

1. Cluster Offline Authority Root is raw Ed25519 and signs only cluster trust
   bootstrap successors and `ClusterAuthorityManifestV1`.
2. TLS Root CA is a distinct Ed25519 X.509 CA and signs only the TLS
   intermediate. Its private key never enters a node.
3. TLS intermediate, membership and revocation keys are three distinct keys.
4. A node leaf key is the only node-local TLS secret.
5. Privacy Offline Root signs only privacy trust bootstrap successors and
   `PrivacyPolicyRootManifestV1`.
6. Privacy policy operational keys are distinct from the Privacy Offline Root.
7. Launcher-ticket, release, Sigstore and installer roots remain distinct from
   every key above.

Equality of a key ID, raw public key, SPKI or certificate key across domains is
fatal before readiness. A cluster signature cannot authorize privacy, TLS,
release or installation; no generic `verify(signature,key)` entry is exposed.

Every public key ID in this decision is
`SHA256(ASCII(domain) || 0x00 || material)` with one of these exact rows:

- Cluster Offline Authority Root:
  domain `tetra.key-id.cluster-offline-authority-root.v1`; material raw Ed25519
  public key, 32 bytes.
- Actor TLS Root CA: domain `tetra.key-id.actor-tls-root-ca.v1`; material exact
  SPKI DER.
- Actor TLS Intermediate CA: domain
  `tetra.key-id.actor-tls-intermediate-ca.v1`; material exact SPKI DER.
- Actor membership signer: domain `tetra.key-id.actor-membership-signing.v1`;
  material raw Ed25519 public key, 32 bytes.
- Actor revocation signer: domain `tetra.key-id.actor-revocation-signing.v1`;
  material raw Ed25519 public key, 32 bytes.
- Actor node TLS leaf: domain `tetra.key-id.actor-node-tls-leaf.v1`; material
  exact SPKI DER.
- Privacy Offline Root: domain `tetra.key-id.privacy-offline-root.v1`; material
  raw Ed25519 public key, 32 bytes.
- Privacy policy signer: domain `tetra.key-id.privacy-policy-signing.v1`;
  material raw Ed25519 public key, 32 bytes.

All eight extracted Ed25519 public values are pairwise different even where
their material encoding differs. Domain bytes are lowercase ASCII exactly as
shown. NUL is one byte and is not part of the displayed domain. A normalized,
aliased, truncated or generic domain string rejects before signature use.

## 4. Bootstrap documents and signatures

Both documents use RFC 8785 JCS, UTF-8, no duplicate keys and no extensions.
Times are unsigned Unix seconds. Validity is nonempty and at most ten years.
`bootstrap_epoch` starts at one, advances by exactly one and never wraps.

`ClusterTrustBootstrapV1` is at most 16,384 JCS bytes and has exactly:

```text
schema="tetra.actor.cluster-trust-bootstrap.v1"
cluster_uuid=<canonical lowercase UUIDv4>
bootstrap_epoch=<u64 decimal>
valid_from=<u64 decimal>
valid_until=<u64 decimal>
previous_jcs_sha256=<64 lowercase hex; zero at epoch 1>
authority_root_key_id=<64 lowercase hex>
authority_root_ed25519_public_key=<64 lowercase hex raw 32 bytes>
tls_root_cert_der_base64=<canonical padded base64>
tls_root_cert_sha256=<64 lowercase hex>
tls_root_spki_sha256=<64 lowercase hex>
```

The TLS root is exact DER, self-signed Ed25519, `BasicConstraints` critical
`CA=true,pathLen=1`, critical `KeyUsage=keyCertSign|cRLSign`, no SAN/EKU, and
has the named DER and SPKI digests. Its SPKI differs from the authority root.

`PrivacyTrustBootstrapV1` is at most 4,096 JCS bytes and has exactly:

```text
schema="tetra.privacy.trust-bootstrap.v1"
privacy_domain_uuid=<canonical lowercase UUIDv4>
bootstrap_epoch=<u64 decimal>
valid_from=<u64 decimal>
valid_until=<u64 decimal>
previous_jcs_sha256=<64 lowercase hex; zero at epoch 1>
privacy_root_key_id=<64 lowercase hex>
privacy_root_ed25519_public_key=<64 lowercase hex raw 32 bytes>
```

Each key ID is lowercase hexadecimal SHA-256 over its domain string, one NUL
and the exact raw public key or SPKI DER. The binary envelope is:

```text
0  jcs_bytes:u32be
4  prior_signature_bytes:u16be       # 0 at epoch 1, otherwise 64
6  successor_signature_bytes:u16be   # always 64
8  jcs[jcs_bytes]
   prior_signature[prior_signature_bytes]
   successor_possession_signature[64]
   no padding or trailing bytes
```

Cluster signature domains are respectively
`"tetra.actor.cluster-trust-bootstrap.v1/prior\0"` and
`"tetra.actor.cluster-trust-bootstrap.v1/successor\0"`, followed by
`SHA256(JCS)`. Privacy uses the same suffixes under
`tetra.privacy.trust-bootstrap.v1`. Epoch one is trusted only by privileged
provisioning and has no prior signature; the successor signature proves
possession of the included root. Later epochs require both the accepted prior
root signature and the included successor root signature. Skip, rollback,
chain mismatch or equal-epoch mutation fails closed.

## 5. Persistent rollback floor and provisioning

Runtime path selection is rooted in one immutable `NodeTrustLocatorV1`; it never
comes from an environment variable, command-line runtime argument, current
directory, network response or a bootstrap document. The file is
`/etc/tetra/v1/trust/node-locator.v1`, `root:root 0444`, exactly 256 bytes and
big-endian:

```text
0   magic[8]="T4LOC001"
8   version:u16=1
10  bytes:u16=256
12  flags:u32=0
16  locator_generation:u64=1
24  cluster_uuid[16]
40  privacy_domain_uuid[16]
56  deployment_id[16]
72  node_id:u32
76  reserved_zero0:u32
80  cluster_genesis_bootstrap_jcs_sha256[32]
112 privacy_genesis_bootstrap_jcs_sha256[32]
144 cluster_offline_root_key_id[32]
176 privacy_offline_root_key_id[32]
208 reserved_zero1[16]
224 locator_sha256[32]
```

All UUID bytes are RFC 9562 variant/version-4 and nonzero; `node_id` is nonzero.
Genesis digests and key IDs bind the two epoch-one documents and roots forever
and cannot change during rotation. `locator_sha256` is SHA-256 of
`"tetra.trust-locator.v1\0"` plus the complete locator with that field zero.
The privileged epoch-one provisioner accepts the three canonical lowercase
UUID values and node ID only through explicit descriptor/argv fields, validates
both epoch-one documents, then creates a same-directory staged locator with
`O_CREAT|O_EXCL`, fsyncs it, atomically
renames and fsyncs the directory. Once either anchor state exists, replacing
the locator is forbidden; a different locator is a new deployment and trust
domain, not rotation.

Runtime first opens `/` as `O_PATH|O_DIRECTORY|O_CLOEXEC`, then opens
`etc/tetra/v1/trust` relative to that fd with `openat2` and
`RESOLVE_BENEATH|RESOLVE_NO_SYMLINKS|RESOLVE_NO_MAGICLINKS|RESOLVE_NO_XDEV`.
It verifies every traversed/opened object is on the root-fd device, owned by
root, not group/other writable and not a symlink. All later opens are relative
to this immutable trust-directory fd with the same resolve mask. Cluster and
privacy subpaths are derived only from the locator UUID bytes rendered as
canonical lowercase UUIDv4. A separate `/etc`, bind mount or symlink therefore
fails closed instead of silently changing the trust root.

The canonical files are:

```text
/etc/tetra/v1/trust/cluster/<uuid>/bootstrap.v1
/etc/tetra/v1/trust/cluster/<uuid>/anchor-state.v1
/etc/tetra/v1/trust/privacy/<uuid>/bootstrap.v1
/etc/tetra/v1/trust/privacy/<uuid>/anchor-state.v1
```

Bootstrap is `root:root 0444`; state is `root:root 0600`. A root-opened directory
fd and `openat2` with `RESOLVE_BENEATH|RESOLVE_NO_SYMLINKS|
RESOLVE_NO_MAGICLINKS|RESOLVE_NO_XDEV` is mandatory. Each component is a
regular file owned by UID/GID zero, link count one and has no group/other write
bit. Environment, current-directory, XDG, home, `/tmp`, symlink and network
fallbacks are forbidden.

`TrustAnchorStateV1` is exactly 4,096 bytes: two independent 2,048-byte slots.
There is no mutable active selector. Integers are big-endian.

```text
0     magic[8]="T4ANCH01"
8     version:u16=1
10    slot_bytes:u16=2048
12    kind:u16                    # CLUSTER=1, PRIVACY=2
14    slot_index:u16              # 0 or 1
16    state_generation:u64
24    bootstrap_epoch:u64
32    bootstrap_jcs_sha256[32]
64    bootstrap_envelope_sha256[32]
96    previous_jcs_sha256[32]
128   domain_binding_sha256[32]
160   flags:u32=0
164   reserved_zero[1852]
2016  slot_sha256[32]
```

`slot_sha256` is SHA-256 of domain
`"tetra.trust-anchor-state-slot.v1\0"` plus the complete slot with that field
zero. A zero/all-invalid file is unprovisioned. The reader validates both slots,
selects the greatest nonzero nonwrapping `state_generation`, and rejects two
different valid slots with the same generation. The selected slot is the
rollback floor; the current bootstrap must match both stored digests and epoch.

The privileged provisioner performs one crash-safe transaction:

1. validate the successor and write/fsync a same-directory staged bootstrap;
2. write the inactive state slot with exact generation+1 and prior digest;
3. `fdatasync` the state file;
4. atomically rename the staged bootstrap over `bootstrap.v1`;
5. `fsync` the containing directory.

A crash after step 3 leaves the rollback floor ahead of the current file. The
service stays unavailable until the provisioner completes the same
epoch/digest; it never accepts the older file. State-generation exhaustion
requires a new trust domain. Root compromise or rollback of the entire
root-owned filesystem snapshot is an explicit residual risk without a TPM.

## 6. In-process publication

Bootstrap bytes are loaded before process readiness. A public trust view uses
two fixed slots. The single owner validates into the inactive slot, reserves
all dependent memory, then release-publishes one generation-tagged active-slot
word. Jobs copy epochs, digests and public keys; they never retain a slot
pointer. The old slot is reusable only after the owner proves no outstanding
command references. Equal-version refresh is a byte-identical no-op. An invalid
successor preserves the last-good bytes but closes admission and readiness.

Actor authority, membership, route and revocation views are subordinate to the
active cluster-bootstrap digest. Privacy root manifests and deployment policies
are subordinate to the active privacy-bootstrap digest. Expiry closes new
admission; once the last-good validity ends, affected sessions/tokens close.

Root-bootstrap rotation is provision plus process restart in v1. This avoids
two simultaneously usable offline roots or TLS roots in one process. Signed
membership, route and revocation snapshots plus deployment policies may use
their existing two-slot hot publication only beneath byte-identical bootstrap
and authority/root-manifest bytes. An Actor cluster-authority manifest or TLS
chain change requires process replacement as specified in section 9.1.

## 7. Manifest bindings

`ClusterAuthorityManifestV1` additionally contains exact keys
`bootstrap_epoch`, `bootstrap_jcs_sha256`, `tls_root_cert_sha256` and
`tls_root_spki_sha256`. `PrivacyPolicyRootManifestV1` additionally contains
`bootstrap_epoch` and `bootstrap_jcs_sha256`. `DeploymentPrivacyPolicyV1`
contains `policy_root_manifest_sha256` and `privacy_bootstrap_jcs_sha256`.

Bytes 224..255 of `ActorAuthorityBundleHeaderV1` are
`cluster_trust_bootstrap_sha256[32]`, not reserved. Every section signature,
leaf chain, membership row and route SPKI must resolve under that same digest.

## 8. Node TLS credential bundle

`NodeTLSCredentialBundleV1` is one anonymous memfd created with
`MFD_ALLOW_SEALING|MFD_CLOEXEC`, exact-sized and sealed with
`F_SEAL_WRITE|F_SEAL_GROW|F_SEAL_SHRINK|F_SEAL_SEAL`. It is at most 8,544
bytes, big-endian and has this 320-byte header:

```text
0    magic[8]="T4TLSC01"
8    version:u16=1
10   header_bytes:u16=320
12   flags:u32=0
16   total_bytes:u32
20   leaf_der_offset:u32
24   leaf_der_bytes:u32            # 1..4096
28   intermediate_der_offset:u32
32   intermediate_der_bytes:u32    # 1..4096
36   seed_offset:u32
40   seed_bytes:u32=32
44   reserved_zero0:u32
48   cluster_uuid[16]
64   node_id:u32
68   reserved_zero1:u32
72   node_epoch:u64
80   authority_epoch:u64
88   membership_version:u64
96   not_before:u64
104  not_after:u64
112  bootstrap_jcs_sha256[32]
144  authority_manifest_sha256[32]
176  leaf_cert_sha256[32]
208  intermediate_cert_sha256[32]
240  leaf_spki_sha256[32]
272  credential_profile_sha256[32]
304  reserved_zero2[16]
```

Sections are ordered leaf DER, intermediate DER and the 32-byte Ed25519 seed;
offsets are eight-aligned, padding is zero and `total_bytes` ends at the seed.
No root certificate, CA private key, membership key, revocation key, privacy
key or unrelated certificate is permitted. The loader proves the chain to the
bootstrap TLS root, exact intermediate SPKI from the authority manifest, exact
single SPIFFE URI SAN, leaf SPKI/membership equality, validity and that the
seed-derived public key equals the leaf key.

The full secret-bearing digest is never logged. Evidence uses the public digest:

```text
SHA256("tetra.node-tls-credential-public.v1\0" ||
       canonical_T4TLSC01_header_and_public_sections_with_seed_zero32)
```

The header, DER sections, zero alignment and one literal 32-byte zero span are
fed to SHA-256 incrementally. A verifier must not serialize or retain a complete
secret-shaped bundle image to compute this digest.

`NodeTLSCredentialPublicProjectionV1` is a byte-disjoint, nonsecret strict-JCS
type, never a redacted or zero-seed `NodeTLSCredentialBundleV1`. It is at most
16,384 bytes, begins with `{`, and has the required logical type discriminator
`magic="T4TLSP01"`. Its exact closed field set is:

```text
schema="tetra.security.node-tls-credential-public-projection.v1"
magic="T4TLSP01"
projection_version=1
projection_purpose="NONPRODUCTION_CROSS_LANGUAGE_CONFORMANCE"
source_bundle_version=1
source_header_bytes=320
source_total_bytes=<u32>
leaf_der_base64=<canonical padded base64>
intermediate_der_base64=<canonical padded base64>
seed_offset=<u32>
seed_bytes=32
cluster_uuid=<canonical lowercase UUIDv4>
node_id=<nonzero u32>
node_epoch=<nonzero u64>
authority_epoch=<nonzero u64>
membership_version=<nonzero u64>
not_before=<u64>
not_after=<u64>
bootstrap_jcs_sha256=<64 lowercase hex>
authority_manifest_sha256=<64 lowercase hex>
leaf_cert_sha256=<64 lowercase hex>
intermediate_cert_sha256=<64 lowercase hex>
leaf_spki_sha256=<64 lowercase hex>
credential_profile_sha256=<64 lowercase hex>
public_bundle_digest=<64 lowercase hex>
leaf_spki_ed25519_base64=<canonical 32-byte padded base64>
fixture_case_id=<u32 1..65535>
fixture_vector_id_sha256=<64 lowercase hex>
proof_profile="TLS13_SERVER_CERTIFICATE_VERIFY_ED25519_SHA256_V1"
proof_of_possession_ed25519_base64=<canonical 64-byte padded base64>
```

`source_bundle_magic` is forbidden. Unknown, missing or duplicate fields; BOM;
CR; non-JCS bytes; floats; alternate base64; seed material; raw-bundle fields;
and any field capable of carrying a secret extent reject before publication.
The Go oracle receives neither the secret fd nor secret bundle bytes. It
reconstructs the canonical public header fields internally, streams the two DER
sections and exact zero padding, hashes one literal 32-byte zero span, and never
materializes a complete `T4TLSC01` object.

The conformance-vector ID is:

```text
fixture_vector_id_sha256 =
  SHA256("tetra.node-tls-credential-public-vector-id.v1\0" ||
         U32BE(fixture_case_id) ||
         public_bundle_digest_raw32 ||
         leaf_spki_sha256_raw32 ||
         credential_profile_sha256_raw32)
```

The synthetic transcript hash is:

```text
pop_transcript_hash =
  SHA256("tetra.node-tls-credential-public-projection-pop.v1\0" ||
         fixture_vector_id_sha256_raw32 ||
         public_bundle_digest_raw32 ||
         leaf_spki_sha256_raw32)
```

The proof signs exactly the 130-byte TLS 1.3 server CertificateVerify message:

```text
0x20 repeated 64 times ||
ASCII("TLS 1.3, server CertificateVerify") ||
0x00 ||
pop_transcript_hash_raw32
```

The proof profile fixes suite `TLS_AES_128_GCM_SHA256` (`0x1301`), server role,
pure Ed25519 scheme `0x0807` and a 64-byte result. A changed suite, role,
context, separator, vector ID, digest, transcript-hash length or signature
length rejects. Signing `pop_transcript_hash` directly is forbidden.

Rust obtains the proof once through the existing CertificateVerify-restricted
signer on a reserved construction lane. The lane binds vector ID, profile
digest, construction generation and the operation-6 absolute deadline; it signs
once, zeroes and returns to FREE before operation 7 can publish ACTIVE. No
caller supplies arbitrary message bytes and no generic signer is introduced.
Go reconstructs the 130 bytes and verifies with the public leaf key.

The positive public vector is frozen architecture input consumed independently
by V1-101T and V1-073; it is not first generated by either downstream report.
Its retained repository bytes are certificate, public digest, profile binding
and signature only. Any construction seed is ephemeral and never a repository,
report or workflow artifact. The projection proves cross-language conformance
only. Production key possession is proven separately by the live V1-073 mTLS
handshake; the projection cannot substitute for credential access, readiness,
publication authorization or a production handshake.

### 8.0 Frozen public conformance fixture

The public fixture is an architecture input, not generated evidence. Its four
retained files and exact identities are:

- Projection schema: raw bytes 4,094, JCS bytes 3,057; raw SHA-256
  `b82b976d36a8753ec2bb25867df062f75e711ca04f771f4edcfc0fd6aed38003`;
  JCS SHA-256
  `2da22aa9179df53f952b111dde21d4ee1e2fb7d0c8e8b8ba82217ca03c94b081`.
- Public vector: raw bytes 2,810, JCS bytes 2,688; raw SHA-256
  `bc9891b73157da48ad8418fed727dd1fb415aac31f74ad9b57b9f8adb9095982`;
  JCS SHA-256
  `4e72abeee3fc06370aa4af560634a1149b92e41806b7122f22ae0ff968d9fca4`.
- Context schema: raw bytes 12,187, JCS bytes 8,172; raw SHA-256
  `aa4e8517540c792455fbd6162a85d9a6122727297b2e4e31454226bab2dd4f43`;
  JCS SHA-256
  `e1255d7e0a852b902f938aa2f2c4fb03899183a45d5ab92ea2bfc5cf8c807083`.
- Public context: raw bytes 5,622, JCS bytes 5,096; raw SHA-256
  `97104c07d92cec60317801b04abc48fb3b1b358ba90befc1a3cfd0944eb973f6`;
  JCS SHA-256
  `7a3655daf50aea0ef0d5a062770272fe4bb11f3a7b734a9ab53039ff8d667dd3`.

The rows bind these paths in the same order:

```text
docs/contracts/security/node-tls-credential-public-projection.v1.schema.json
docs/contracts/security/node-tls-credential-public-vector.v1.json
docs/contracts/security/node-tls-credential-public-vector-context.v1.schema.json
docs/contracts/security/node-tls-credential-public-vector-context.v1.json
```

Repository vector and context sources are reviewable JSON with exactly one
final LF. A bounded fixture loader rejects BOM, CR, duplicate or unknown keys,
validates the corresponding closed schema, canonicalizes with RFC 8785 and
requires the exact JCS length and digest above. Only the resulting byte-exact
JCS projection may enter the strict `T4TLSP01` product parser. Feeding the
readable repository bytes directly to that parser must fail.

The context is the distinct logical type
`tetra.security.node-tls-credential-public-vector-context.v1`. It carries the
public root, bootstrap, authority, membership, layout and proof parents needed
to verify the complete root-to-leaf chain. It is never accepted as
`T4TLSP01`, never accepted as `T4TLSC01` and never passed to the secret adopter.
The context joins the vector through exact raw and JCS digests; neither file is
authoritative alone.

The conformance validity instant is frozen at Unix second `1767268800`.
Wall-clock test time must not replace it. Every integer in either public JCS
type is in the closed range zero through `9007199254740991` (`2^53-1`), with
the stricter nonzero bounds required by its field. The binary credential ABI
retains u64 fields. Values above the exact interoperable JCS range fail before
serialization; a future larger counter requires a successor string-encoded
projection and cannot be rounded or accepted through a language-local big
integer extension.

Fixture provenance is P154, SHA-256
`75e11e4069bc83faef84add3d19e1cc701a2d5a12496315ea132e17953f00c14`.
Its retained-public replay, strict OpenSSL X.509 path validation, exact
130-byte Ed25519 CertificateVerify proof and eight negative mutations passed.
This is technical review evidence, not runtime evidence or a human signature.
Changing any retained byte, schema, loader order, JCS limit, validation instant,
certificate, signature, digest domain or consumer requires a successor fixture
decision and invalidates every dependent trust, Actor transport, aggregate,
security-campaign, RC and final report.

Rust test support derives a nonproduction seed only in memory from
`SHA256("tetra.credential-test-seed.v1\0" || U32BE(fixture_case_id))`, writes
directly into an anonymous memfd, seals it, sends its affine fd once over a
private seqpacket, closes the sender reference and exits. The adopted side emits
only bounded `T4TLSP01` JCS over a length-prefixed pipe after temporary copies
are zeroed. A regular-file bundle, secret `.bin`, fixture `src/bin` target, Go
seed helper or production feature reaching fixture support is forbidden.

The secret Rust adopter accepts only one correctly sealed `T4TLSC01` memfd from
authenticated launcher operation 6. It rejects `T4TLSP01`, JCS beginning `{`,
test-helper capability and an all-zero seed before key construction or copying
a seed extent into ordinary memory. Seed, derived private representation and
signer scratch are forbidden in the ordinary allocator, Rust `Vec`/`Box`, Go
heap, `crypto.PrivateKey`, exported private-key object, log, panic or evidence.
Production never accepts a credential from the Go oracle or test helper.

`authority_manifest_sha256` is immutable for the process lifetime and must
equal the manifest installed by construction-generation one. The credential's
`membership_version` is its issuance floor, not a second mutable membership
pointer. During the initial generation-one authority install and generation-two
credential adoption it must equal the installed membership version. After
READY, a higher membership version is usable only while the bootstrap digest,
authority-manifest bytes, local node ID, node epoch and leaf SPKI remain exact;
the current version must be greater than or equal to the credential floor.
Changing the authority manifest, intermediate/root chain, local membership row,
leaf SPKI or credential floor requires admission close, drain, process
replacement and a new node epoch; it is never an in-process credential update.

### 8.1 Closed X.509, TLS and credential profile

All certificate and SPKI `AlgorithmIdentifier` values are id-Ed25519
`1.3.101.112` with absent parameters. Certificates are strict DER X.509 v3;
BER, indefinite lengths, duplicate/out-of-order extensions, unrecognized critical
or noncritical extensions and non-minimal INTEGER/length encodings reject.
Signatures are pure RFC 8032 Ed25519, exactly 64 bytes, never Ed25519ph/context.

Each serial DER content is exactly 16 positive nonzero bytes. It is the first
16 bytes of the applicable SHA-256 preimage below, with byte zero transformed
to `(byte & 0x7f) | 0x01`:

- root: `"tetra.x509.serial.root.v1\0" || root_spki_der || not_before_u64be ||
  not_after_u64be`;
- intermediate: `"tetra.x509.serial.intermediate.v1\0" || root_spki_sha256 ||
  intermediate_spki_der || not_before_u64be || not_after_u64be`;
- leaf: `"tetra.x509.serial.node-leaf.v1\0" || cluster_uuid_16 || node_id_u32be
  || node_epoch_u64be || leaf_spki_der || not_before_u64be || not_after_u64be`.

Root subject and issuer are one RDN containing only CN UTF8String
`Tetra Actor TLS Root v1`. Intermediate subject is one CN UTF8String
`Tetra Actor TLS Intermediate v1` and its issuer is the exact root subject.
Leaf subject is the empty SEQUENCE and issuer is the exact intermediate
subject. All validity values end before 2050 and use canonical UTC time with
seconds and `Z`; notBefore/notAfter are second-aligned. Issuer validity nests
the subject validity. Root lifetime is at most ten years, intermediate at most
30 days and leaf at most 24 hours; validation skew is exactly five minutes.

The leaf's sole URI SAN is exactly
`spiffe://tetra/cluster/<canonical-lowercase-uuidv4>/node/<canonical-u32>`.
The UUID and node ID equal the bundle header and signed membership row;
canonical u32 is unsigned base-10 without a leading zero except the forbidden
node ID zero. Percent encoding, a query, fragment, user info, port, alternate
case, trailing slash or any other SAN entry rejects.

Root extensions, in order, are critical BasicConstraints `CA=true,pathLen=1`,
critical KeyUsage `keyCertSign|cRLSign`, noncritical SKI and noncritical AKI.
Intermediate extensions use the same order with `pathLen=0`. Leaf extensions,
in order, are critical BasicConstraints `CA=false` with no pathLen, critical
KeyUsage `digitalSignature`, critical EKU ordered `serverAuth,clientAuth`,
critical SAN containing exactly that one SPIFFE URI, noncritical SKI and
noncritical AKI. SKI is SHA-256 of the exact subject SPKI DER; AKI contains
only the issuer SKI keyIdentifier. No DNS/IP/email/other URI, certificate
policy, name constraint, AIA, CRL distribution, OCSP, unique ID or extra name
attribute is permitted.

Production TLS uses rustls 0.23.41 with default features disabled and only
`std` plus `aws_lc_rs` enabled. The pinned provider uses aws-lc-rs 1.17.1 and
aws-lc-sys 0.42.0 as one cryptographic TCB. Version 0.23.42 is rejected because
its material protocol delta adds RFC 9149 ticket-request parsing while Tetra
rejects tickets and ticket requests.

The provider is constructed explicitly and compared field-for-field before
READY. Protocol versions contain TLS 1.3 only. ALPN is exactly
`tetra-actor-v1`. The suite preference order is exactly 0x1302
TLS_AES_256_GCM_SHA384, 0x1301 TLS_AES_128_GCM_SHA256, then 0x1303
TLS_CHACHA20_POLY1305_SHA256. The key-exchange group list contains only
X25519MLKEM768/4588, with no X25519, P-256 or alternate fallback. The exact
uncompressed hybrid key-share payload is 1,216 client bytes and 1,120 server
bytes; fixed handshake-arena and network-byte credits are reserved before
either is accepted or emitted.

Server ticket production is zero; client resumption storage and server session
storage are disabled; ticket requests, NewSessionTicket, external PSK,
resumption, 0-RTT, TLS 1.2, renegotiation and key logging reject. Certificate
and CertificateVerify algorithms contain only pure Ed25519 `0x0807`. The
0x1301/0x1303 transcript hash is SHA-256 and the signed raw message is 130
bytes; 0x1302 uses SHA-384 and a 146-byte raw message. The Go implementation is
an independent shared-corpus oracle only and cannot produce a production TLS or
custody verdict.

The canonical credential profile preimage is:

```text
schema=tetra.actor.node-tls-credential-profile.v1
status=DECIDED
product|runtime=rust_static_PIE|Go=oracle_launcher_only
tls_rustls|version=0.23.41|default_features=false|features=std,aws_lc_rs
tls_rustls|sha256=6b92b125634d9b795e7beca796cc790df15a7fb38323bf3196fda83292d06b1f
tls|aws_lc_rs=1.17.1|crate_sha256=4342d8937fc7e5dd9b1c60292261c0670c882a2cd1719cfc11b1af41731e32ad
tls|aws_lc_sys=0.42.0|crate_sha256=6d9ceb1da931507a12f4fccea479dccd00da1943e1b4ae72d8e502d707361444
tls|version=1.3_only|alpn=tetra-actor-v1|zero_rtt=false|renegotiation=false
tls|resumption=false|psk=false|tickets=false|ticket_requests=false|keylog=false
tls_suite|rank1=0x1302_AES256GCM_SHA384|rank2=0x1301_AES128GCM_SHA256
tls_suite|rank3=0x1303_CHACHA20POLY1305_SHA256|record_selected_suite=true
tls_kx|group=X25519MLKEM768_4588_only|fallback=false
tls_kx|client_key_share_bytes=1216|server_key_share_bytes=1120
tls|certificate_and_selected_verify=Ed25519_0x0807_only
tls_signer|adapter=rustls_SigningKey_Signer|backend=AWS_LC_ED25519_sign
tls_signer|sha256_raw_bytes=130|sha384_raw_bytes=146|generic_sign=false
algorithm|spki_signature=id-Ed25519_1.3.101.112|parameters=absent
algorithm|certificate_signature=pure_Ed25519|signature_bytes=64
name|root_subject_and_issuer=CN_UTF8:Tetra_Actor_TLS_Root_v1
name|intermediate_subject=CN_UTF8:Tetra_Actor_TLS_Intermediate_v1|issuer=exact_root_subject
name|leaf_subject=empty_sequence|issuer=exact_intermediate_subject
serial|content_bytes=16|positive_nonzero
serial|first_byte=(sha256_byte0_and_0x7f)_or_0x01|domain_preimages=root,intermediate,leaf
validity|UTCTime_seconds_Z_before2050|nested|skew_seconds=300
validity|root_max10y|intermediate_max30d|leaf_max24h
root_extensions|critical_BC_CA_true_pathLen1|critical_KU_keyCertSign_cRLSign
root_extensions|noncritical_SKI_sha256_spki|noncritical_AKI_issuer_ski
intermediate_extensions|critical_BC_CA_true_pathLen0
intermediate_extensions|critical_KU_keyCertSign_cRLSign
intermediate_extensions|noncritical_SKI_sha256_spki|noncritical_AKI_root_ski
leaf_extensions|critical_BC_CA_false_no_pathLen|critical_KU_digitalSignature
leaf_extensions|critical_EKU_serverAuth_clientAuth
leaf_extensions|critical_SAN_one_canonical_SPIFFE_URI
leaf_extensions|noncritical_SKI_sha256_spki|noncritical_AKI_intermediate_ski
certificate_forbidden|unrecognized_extension|DNS|IP|email|extra_URI|policy
certificate_forbidden|name_constraint|AIA|CRLDP|OCSP|unique_id|extra_name
bundle|header_bytes=320|total_max=8544|ordering=leaf_DER,intermediate_DER,seed32
bundle|eight_align=true|zero_padding=true|sealed=true
bundle|credential_profile_sha256=sha256_this_preimage|public_digest_zeroes_seed_span
bundle|magic=T4TLSC01|Rust_adopter_only=true|zero_seed=reject_before_key_construction
bundle|ordinary_allocator=false|Rust_Vec_Box=false|Go_heap=false
bundle|crypto_PrivateKey=false|private_key_export=false|generic_sign=false
bundle|membership_version=issuance_floor|initial_equals_authority_membership
bundle|authority_manifest=immutable_process_lifetime
public_projection|schema=tetra.security.node-tls-credential-public-projection.v1
public_projection|magic=T4TLSP01|strict_JCS=true|bytes_max=16384
public_projection|purpose=NONPRODUCTION_CROSS_LANGUAGE_CONFORMANCE
public_projection|source_bundle_magic=forbidden|seed_or_raw_bundle_field=forbidden
public_projection|digest=stream_header_DER_padding_literal_zero32
public_projection|complete_secret_shaped_buffer=false
public_projection|fixture_case_id=1..65535|vector_id=domain_separated_sha256
public_projection|proof=TLS13_SERVER_CERTIFICATE_VERIFY_ED25519_SHA256_V1
public_projection|suite=0x1301|role=server|scheme=Ed25519_0x0807
public_projection|message=64_spaces_context_zero_sha256|bytes=130
public_projection|signer=CertificateVerify_restricted_reserved_lane_once
public_projection|Go=public_reconstruction_and_verification_only
public_projection|production_key_possession=false|readiness=false
fixture|secret_memfd=in_memory_sealed_affine_once|regular_file=false
fixture|src_bin=false|release_feature=false|production_ELF_reachability=false
handoff|same_authenticated_launcher_session|construction_gen1_authority
handoff|gen2_op6_adopt_one_fd|gen3_op7_confirm_no_fd|ready_mask=255
handoff|same_nonce_digest_root_deadline|no_retry=true
signer|mapping_pages=13|interior_locked_pages=11|guard_pages=2
signer|AWS_LC_key=seed32_plus_public32_all_secret
signer|scratch_lanes=8|scratch_bytes_per_lane=4096
signer_preimage|64_spaces_plus_role_context_plus_zero_plus_transcript_hash
signer_preimage|sha256_bytes=130|sha384_bytes=146|sign_once_per_lane
signer|one_crypto_TCB=AWS_LC|custom_expanded_key=false|dalek=false|secret_export=false
stack_authority|sha256=53cfcc6d7238e053923b233aede5351c92c3dcdbce175232d42d754382c46ad9
allocator|policy_sha256=9c91802e60da43e87592cd7af56c38d6f313a4fafbda29e78b5c6c82d8629636
allocator|global=TetraBrokerGlobalAllocV1|strong_OPENSSL_memory_symbols=4
allocator|callback=false|ptmalloc=false|host_fallback=false
seccomp|policy_sha256=71535aa77bed4fafeff3198ca8e7de27e9b930e84efe02c9e59b65d6ea5a90d2
seccomp|post_seal_mprotect=false|pkey_mprotect=false|worker_munmap=false
signer|admission_reserves_lane_before_TLS_bytes|ninth=ADMISSION_BUSY
signer|generic_sign=false|secret_export=false
evidence|public_owner=V1-101T|public_scope=PUBLIC_TRUST_ONLY
evidence|private_owner=V1-073|runtime_scope=ACTOR_CREDENTIAL_RUNTIME_ONLY
evidence|runtime_aggregate_owner=V1-074|quality_consumer=V1-102
evidence|public_private_aggregate_digests=SEPARATE_REQUIRED
change_control|new_profile_digest|new_bundle|process_replacement|negative_tests|fresh_evidence
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=b34d2d0960dba7281a45e0a05027d20c4eabd14f937cc674028370a2bff7ce2c
payload_sha256=cc8288f2d8f025a73208a0d9a36645a05b789e80c684606baf740c77655d24b0
-->

Credential profile SHA-256:
`cc8288f2d8f025a73208a0d9a36645a05b789e80c684606baf740c77655d24b0`.

The exact fenced preimage and the digest above are the architecture authority.
Future runtime evidence must bind them and cannot replace them with a copied
status string, generated placeholder or historical digest.

## 9. Private-key custody

The credential bundle is delivered only in the authenticated post-trace,
pre-readiness window. Before accepting its fd, the Rust broker validates its
external trace receipt and kernel-owned dumpable zero, sets `RLIMIT_CORE=0`,
reads `RLIMIT_MEMLOCK`, and proves that already locked
bytes plus exactly 45,056 new bytes fit the soft limit without wrap. A lower or
indeterminate limit fails before copying the seed. The sender closes its sole
copy only through section 9.1.

`OpaqueLockedEd25519SignerV1` owns one exact 53,248-byte, 13-page mapping.
Page zero and page 12 are `PROT_NONE` guards. Pages 1..11 are 45,056 locked
interior bytes. Construction uses one private anonymous `PROT_NONE` mapping
and one interior `mprotect(PROT_READ|PROT_WRITE)`; `MAP_NORESERVE`, huge
pages, split mappings and growth are forbidden. Every interior page requires
`mlock`, `MADV_DONTDUMP` and `MADV_WIPEONFORK` before seed adoption.

Interior page 1 is public control metadata, page 2 is the transient seed
adoption page, page 3 stores exactly one AWS-LC 64-byte private representation,
and pages 4..11 are eight fixed 4,096-byte scratch lanes. The adoption seed
occupies bytes 0..31 and every other byte of page 2 is zero. Pinned low-level
`ED25519_keypair_from_seed` derives page-3 bytes as
`seed[0..32] || public[0..32]`. The public half is compared in constant time
with the leaf SPKI. Every one of the 64 bytes remains secret-bearing and the
complete adoption page is compiler-resistant-zeroed, reread and required zero
before state becomes ACTIVE. There is no scalar/prefix custody representation.

AWS-LC is the sole signing and TLS/PQ cryptographic implementation. The
versioned `TETRA_REQUIRE_STATIC_MEMORY_OVERRIDE` source patch removes the three
mutable allocator callback globals, debug-only setter and indirect dispatch.
It direct-calls exactly one strong definition each of
`OPENSSL_memory_alloc`, `OPENSSL_memory_free`,
`OPENSSL_memory_get_size` and `OPENSSL_memory_realloc`. Those definitions
are no-panic and no-unwind functions that enter the sole ticketed
`TetraBrokerGlobalAllocV1` arena primitives and call neither glibc nor AWS-LC
allocation code. Link map, relocation and disassembly replay proves all four
definitions, the Rust/glibc aliases, one backing authority and zero callback,
ptmalloc, host or recursive allocator edge before key adoption.

A scratch lane has one packed state/generation word with states FREE, RESERVED,
SIGNING, COMPLETE, RELEASING and RETIRED. Every transition is a full-word CAS
and a would-wrap generation retires. Public control stores only lane binding
and counters. The 64-byte key, transcript, RFC 8032 intermediate values and
message/signature scratch are secret-bearing. They stay on proven nonescaping
native stacks or in the reserved lane and are zeroed on every exit.

Handshake admission reserves one of eight lanes before accepting or emitting
the first TLS handshake byte. A ninth concurrent handshake returns
`ADMISSION_BUSY` before TLS state or bytes exist; it never waits in another
queue. A lane binds role, peer-session handle and generation, TLS-substate
generation, selected suite and an absolute deadline at most five seconds after
admission. It may sign once. It is zeroed and released only after its handshake
result is consumed.

The only private operation is
`SignCertificateVerify(role,session,generation,tls_generation,deadline,suite,
transcript_hash)`. It accepts only 0x1301, 0x1302 or 0x1303 and an exact live
lane. Suites 0x1301 and 0x1303 require 32 SHA-256 transcript bytes and produce
a 130-byte raw message. Suite 0x1302 requires 48 SHA-384 bytes and produces a
146-byte raw message. Both use 64 bytes of 0x20, the exact role-specific TLS
1.3 CertificateVerify context, one zero byte and the transcript hash.

The unexported Rust adapter implements only
`rustls::sign::SigningKey` and `rustls::sign::Signer`. Algorithm selection
returns Ed25519 0x0807 only. `sign` requires the exact bound lane, role,
session generations, suite, context, length, constant-time complete-message
equality and unused one-shot credit before directly calling low-level
`ED25519_sign`. Any mismatch or second call rejects before key access. There
is no generic message signer, seed/private-byte view, serialization, cloning,
debug output, alternate signer or secret-export API.

The selected design explicitly rejects a custom
`filippo.io/edwards25519` scalar/prefix signer and a dalek custody backend.
Either would add a second cryptographic TCB, a second allocator/CET closure and
no reduction in post-compromise signing power. Go remains a public-vector and
wire-decision oracle only; no Go private-key object or production signer exists.

Stable nonfatal results are OK, ADMISSION_BUSY, STALE_SESSION, DEADLINE and
DRAINING. Profile/input mismatch, a second sign, lane corruption,
seed/public-key mismatch, allocator invariant failure or impossible AWS-LC
failure is pre-READY fatal or post-READY process-fatal. Secret material is
forbidden in ordinary allocator memory, argv, environment, pathname, log,
report, panic, core or evidence.

Shutdown closes admission, cancels lanes that have not started, and permits an
admitted lane to run only until its five-second deadline within the one
30-second global drain deadline. After every lane is zero-owned, the owner
zeroes and rereads the complete 64-byte key and all interior secret/scratch
bytes. Post-READY `munmap` and `munlock` are forbidden by design; after
verified zeroization the process calls raw `exit_group` and the kernel
reclaims mappings. A lane still owned at the global deadline causes immediate
fatal exit without racing zeroization. Crash-time zeroization and a compromised
kernel/live process remain residual nonclaims.

### 9.1 Two-phase launcher handoff

The same authenticated construction-owner launcher connection has an exact
three-request prefix. Request generation one is initial operation 2
`INSTALL_AUTHORITY_BUNDLE`; it must return OK and pin the process-lifetime
authority-manifest digest. Generation two is operation 6
`INSTALL_TLS_CREDENTIAL_ADOPT`; generation three is operation 7
`CONFIRM_TLS_CREDENTIAL_SENDER_CLOSED`. No request may interleave. Operations 6
and 7 are illegal before successful operation 2 and after listener bind,
admission, root READY or any root-generation change.

`BrokerControlRequestV1` is the tagged-union ABI frozen by TD-005-D. For
operation 6, `object_bytes` is the exact credential-bundle size,
`object_digest` is `public_bundle_digest`, and `operation_binding` is a
cryptographically random nonzero 32-byte `handoff_nonce`;
`BrokerControlRequestV1.flags` is zero. The enclosing `TetraIPCHeaderV1` sets
`HAS_FD` and ancillary profile 2 supplies one credentials cmsg followed by
exactly one rights fd. For operation 7 the three fields repeat byte-for-byte,
both body and enclosing header flags are zero, and ancillary profile 1 has
credentials only and no rights cmsg. Both packets
use the same nonzero expected root generation and the same
`ApplicationPrefixV1.absolute_monotonic_deadline_ns=D`, selected once as
`CLOCK_MONOTONIC(now)+5_000_000_000` immediately before operation 6.
`operation_timeout_ns=5_000_000_000` is a cap used against D and never creates
or extends a deadline.

The launcher performs exactly one `sendmsg` for operation 6. A negative return
proves no descriptor transfer: it closes the original once and fails/reaps the
candidate. An exact full-packet return means the queued receiver copy may exist;
the launcher retains its sole original until authenticated child OK. A positive
short return is transfer-uncertain: the launcher kills and reaps the candidate,
closes its original once and never retries or sends operation 7. No outcome is
retried in the same process.

The child performs one destructive
`recvmsg(MSG_DONTWAIT|MSG_CMSG_CLOEXEC)`, installs an affine fd guard before
parsing application bytes, validates the session, request, credential bundle,
authority/membership floor and all resource reservations, then derives and
validates the locked AWS-LC `seed||public` key. It zeroes temporary copies,
unmaps the bundle and closes the received fd exactly once without retry on
EINTR, enters ADOPTED_WAIT_SENDER_CLOSE and returns authenticated OK with
`TLS_CREDENTIAL_VALID` clear. Truncation, malformed ancillary data or any parse
failure closes all received descriptors through the guard before session
failure.

Only after validating that response does the launcher close its original fd
once, without EINTR retry, and send operation 7. The child requires the exact
session, generation, root, D, nonce, byte count, public digest and pinned
authority manifest from operation 6. It then release-publishes ACTIVE and
`TLS_CREDENTIAL_VALID=128`, returns OK, and only then permits listener bind,
peer handshake, admission or root READY. The complete ready mask is therefore
255, including the seven TD-005-D public/runtime bits plus credential validity.

Loss, deadline, wrong order/generation/session/root/nonce/digest/bytes/D,
missing/extra fd, duplicate operation, root mutation or any resend transitions
to terminal pre-ready failure, zeroizes the signer and reaps the candidate.
Evidence records authenticated transcript digests, tagged-union field values,
state transitions and close-once outcome classes, never raw fd numbers, seeds,
64-byte key material or a full secret-bearing bundle digest. This proves the honest
authenticated-launcher protocol, not absence of aliases after launcher, root or
kernel compromise.

V1 never hot-swaps a private leaf key. A READY operation-2 refresh may change
membership, route or revocation only when bootstrap and authority-manifest bytes
are identical and the local row preserves node ID, epoch and leaf SPKI. Any
authority/intermediate/root/leaf/local-row change closes admission, drains the
old process before leaf expiry and starts a fresh process with a strictly newer
node epoch, membership row and credential bundle. Operations 2, 6 and 7 are
serialized, and a root generation cannot change between 6 and 7. This removes
dual-live-key and handshake-selection races.

## 10. Failure behavior and negative tests

All parse, ownership, signature, chain, persistence and custody failures occur
before readiness or publication and return a stable typed reason without a
secret. Required negative cases include:

- absent bootstrap/state, wrong path, owner, mode, type, link count or symlink;
- cluster/privacy substitution, equal cross-domain key/SPKI and wrong root cert;
- epoch zero, skip, rollback, wrap, prior-digest mismatch, one missing signature,
  equal-epoch mutation and expired last-good;
- either state slot torn at every write boundary, same-generation equivocation,
  state-ahead crash and old bootstrap beneath the persisted floor;
- authority/bundle/bootstrap mismatch and chain to another TLS root;
- credential gap/overlap/padding/trailing bytes, missing seals, writable memfd,
  extra/root certificate, seed/leaf mismatch and wrong SAN/node/epoch;
- the Rust secret adopter receives JCS, `T4TLSP01`, a test-helper capability or
  a sealed `T4TLSC01` bundle with an all-zero seed; every case rejects before
  seed access, ordinary allocation and readiness;
- the Go public parser receives `T4TLSC01`, `magic=T4TLSC01`, missing or
  alternate-case magic, a secret/raw-bundle field, a seed field, a secret fd or
  any capability whose extent can carry private material;
- every public header byte, offset, DER byte, alignment byte and zero-span byte
  mutated once; zero span length 31/33; a nonzero zero-span byte; wrong
  bootstrap, authority, certificate, SPKI or profile digest;
- noncanonical public UUID, integer, base64 or JCS; BOM, CRLF, duplicate,
  unrecognized or missing key; materialization of a whole secret-shaped buffer;
- CertificateVerify with 63/65 spaces, client context, changed context byte,
  missing/extra separator, 31/33-byte transcript hash, suite 0x1302/0x1303,
  alternate scheme, wrong vector/case/SPKI/profile, proof length 63/65, wrong
  leaf key or direct signing of the transcript hash;
- generic signing entry, caller-controlled proof message, second construction
  sign, stale lane/generation, sign after deadline/drain, or a conformance PoP
  accepted as a live production TLS/readiness result;
- wrong Rust/rustls/AWS-LC source or lock digest, TLS 1.2, wrong suite order,
  ticket/ticket-request/PSK/resumption/0-RTT acceptance, X25519/P-256 fallback,
  wrong hybrid-share size, non-Ed25519 CertificateVerify, wrong raw-message
  role/hash/length, generic signing entry or a second sign;
- missing or altered static-memory patch, retained allocator callback, indirect
  allocator dispatch, duplicate/missing strong memory symbol, arena escape,
  custom scalar/prefix signer, dalek signer or RFC 8032 differential mismatch;
- secret occurrence in argv, environment, path, logs, reports, panic and core;
- insufficient `RLIMIT_MEMLOCK`, failed `mlock`/`madvise`, adoption seed after
  derivation, changed public half, ninth-lane queueing, signer use after drain,
  zeroization racing an owned lane and nonzero key/scratch byte at clean exit;
- negative, full and positive-short operation-6 send outcomes; op6 before op2,
  interleaving, op7 with fd, operation-7 before sender close, changed D/root/
  nonce/digest/bytes, duplicate or retry, sender-retained fd after op7 and
  release of readiness before operation-7 validation.
- fixture code under `src/bin`, fixture reachability from a release feature,
  fixture domain/seed/symbol in the selected production ELF, a secret-parsable
  regular file, secret bytes in a report/log/panic, raw-byte transfer instead of
  one affine fd, retained/retried sender fd, leaked child fd or a public pipe
  exceeding 16,384 bytes;
- public report containing private/runtime results, private report omitting or
  substituting the public receipt digest, V1-074 accepting one report or mixed
  generations, V1-102 aliasing rows, or an RC/final recollector restamping an
  earlier report.

## 11. Evidence, compatibility and change control

Evidence ownership is split and cannot form a forward dependency. V1-101T owns
the retained public fixture schemas/vector/context as architecture inputs and
`reports/v1_0/security/trust-bootstrap.json` with exact
`claim_scope=PUBLIC_TRUST_ONLY`. It covers public bootstrap schemas and dual
signatures, two-slot rollback, path/provisioning transaction, certificate and
profile declarations, the secret physical ABI declaration without a secret
instance, `T4TLSP01` schema/vector/context, public operation-6/7 state-machine
oracle and the public-only Go parser/oracle.

The public report has no Rust, glibc, rustls, AWS-LC, locked-page,
secret-custody syscall, operation-6/7 runtime, negotiated TLS or production
key-possession result field. It does not encode a future private field as
passing, `NOT_OWNED`, copied or pending. Schema separation makes such a field
an unrecognized-key failure.

V1-073 consumes exact current instances of:

```text
docs/contracts/security/node-tls-credential-bundle-physical-abi.v1.json
docs/contracts/security/node-tls-credential-public-projection.v1.schema.json
docs/contracts/security/node-tls-credential-public-vector.v1.json
docs/contracts/security/node-tls-credential-public-vector-context.v1.schema.json
docs/contracts/security/node-tls-credential-public-vector-context.v1.json
docs/contracts/security/trust-bootstrap-profile.v1.json
reports/v1_0/security/trust-bootstrap.json
```

It writes `reports/v1_0/actors/actor-transport-security.json` from the
production Rust broker closure. It owns Rust secret adoption, AWS-LC signer/TLS,
operation-6/7 runtime, revocation, live mTLS key-possession evidence and the
cross-language conformance projection. The report binds the exact public-report
digest and source generation without copying the public producer verdict. It
contains no seed, private key, session secret, raw fd number, secret bundle
bytes or full secret-bearing digest. Its independent validator recomputes all
public digests and state transitions from captured nonsecret inputs without
reading the producer verdict.

V1-074 is the sole runtime aggregate. It consumes exact current instances of
`reports/v1_0/security/trust-bootstrap.json` and
`reports/v1_0/actors/actor-transport-security.json`, recomputes their source,
profile and graph parents, and writes `actor-broker-deployment.json`. It owns no
bootstrap parser, private-key operation, TLS implementation or input report.
Mixed generations, one missing report or a copied producer verdict rejects.

V1-102 is an independent quality consumer, not a co-owner. It reads the public,
private and V1-074 aggregate receipts as three distinct inputs and writes its
race/fuzz/vulnerability/fault campaign. The V1-112 gate registry has four
non-aliasable rows: public trust, private Actor transport, broker aggregate and
security campaign. V1-131 and V1-141 rerun all four producers from empty roots
on their exact clean commit; development and RC evidence is never restamped.

Compatibility is exact equality of schema values, binary layouts, signature
domains, root separation, path policy, bootstrap and credential-profile digests.
There is no permissive reader, TOFU, legacy PEM fallback or unrecognized-field
acceptance. Existing deployments without the bootstrap are incompatible and
must run the privileged provisioner before v1 readiness.

Any change to a field, limit, key domain, certificate profile, signature
preimage, path, state transaction, custody syscall, signer behavior, vendored
crate, glibc/AWS patch, producer, validator or toolchain requires a successor decision,
new schema/profile digests, fresh negative tests and invalidation of all
Actor/privacy/TLS evidence.

Residual risks are root-owned filesystem rollback by a privileged attacker,
host-memory compromise while the signer is live, kernel compromise and
crash-time secret persistence outside explicitly owned pages. They are not v1
claims and cannot be hidden by evidence wording.

## 12. Security-authority projections

The authority graph consumes two projections because public bootstrap and
private/runtime custody have different implementation owners and evidence
lifecycle. Legal signatures and real private-key access remain external actions
and are not fabricated by this technical contract.

<!-- BEGIN TRUST_BOOTSTRAP_PUBLIC_SECURITY_V1 -->
```text
schema=tetra.security.trust-bootstrap-public.v1
decision=TD-008-TB
status=DECIDED
implementation_owner=V1-101T
owner_output_ordinal=1
parent.SECURITY_PRIVACY.projection_sha256=0a3f63b8587006fb0553d554f757349f92d0c9f2fcb4c3bc949eff9590d1384d
root_domains=CLUSTER_TLS_PRIVACY_RELEASE_INSTALLER_PAIRWISE_DISTINCT
bootstrap=DUAL_SIGNED_SUCCESSOR_POSSESSION_WITH_EPOCH_CHAIN
rollback=ROOT_OWNED_TWO_SLOT_MONOTONIC_FLOOR
path_resolution=OPENAT2_BENEATH_NO_SYMLINKS_NO_XDEV
secret_bundle_abi=T4TLSC01_DECLARATION_ONLY
secret_instance=FORBIDDEN
public_projection=T4TLSP01_STRICT_JCS_BYTE_DISJOINT
source_bundle_magic=FORBIDDEN
public_digest=STREAM_HEADER_DER_PADDING_LITERAL_ZERO32
public_pop=TLS13_SERVER_CERTIFICATE_VERIFY_ED25519_SHA256_V1
public_pop_message_bytes=130
credential_profile_sha256=cc8288f2d8f025a73208a0d9a36645a05b789e80c684606baf740c77655d24b0
public_report=reports/v1_0/security/trust-bootstrap.json
public_report_scope=PUBLIC_TRUST_ONLY
private_runtime_claims=FORBIDDEN
tofu=FORBIDDEN
generic_verify=FORBIDDEN
technical_signing_architecture=DECIDED
private_key_access=EXTERNAL_HUMAN_GATE
legal_signature=EXTERNAL_HUMAN_GATE
failure=FAIL_CLOSED_BEFORE_PUBLICATION
fallback=FORBIDDEN
change_control=SUCCESSOR_PROFILE_GRAPH_AND_FRESH_EVIDENCE
```
<!-- END TRUST_BOOTSTRAP_PUBLIC_SECURITY_V1 -->
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=9c3149503a4926126683ddb16f87e5ef69968b247a1db5fa8fee5e86fe374861
payload_sha256=9609c59e0a66f7174440b6860128a62c196ef1ca08711616b69f9c79e3e2cb36
-->

The exact 1,253 inner UTF-8/LF bytes with one final LF form the public
projection. SHA-256:
`9609c59e0a66f7174440b6860128a62c196ef1ca08711616b69f9c79e3e2cb36`.

<!-- BEGIN ACTOR_CREDENTIAL_RUNTIME_SECURITY_V1 -->
```text
schema=tetra.security.actor-credential-runtime.v1
decision=TD-008-TB
status=DECIDED
implementation_owner=V1-073
owner_output_ordinal=1
parent.TRUST_BOOTSTRAP_PUBLIC.projection_sha256=9609c59e0a66f7174440b6860128a62c196ef1ca08711616b69f9c79e3e2cb36
secret_bundle=T4TLSC01_SEALED_MEMFD_RUST_ONLY
zero_seed=REJECT_BEFORE_KEY_CONSTRUCTION
ordinary_allocator_secret=FORBIDDEN
tls=TLS13_ONLY_HYBRID_GROUP_ED25519_CERTIFICATE_VERIFY
leaf_key=NODE_LOCAL_LOCKED_MEMORY_OPAQUE_SIGNER
credential_handoff=SEALED_MEMFD_TWO_PHASE_ONE_SEND
certificate_verify_api=ROLE_SUITE_TRANSCRIPT_BOUND_ONLY
public_pop=RESERVED_CONSTRUCTION_LANE_ONE_SHOT
generic_sign=FORBIDDEN
signer_concurrency=EIGHT_FIXED_LANES_NO_QUEUE
rotation=FRESH_PROCESS_STRICTLY_NEWER_NODE_EPOCH
resumption=FORBIDDEN
zero_rtt=FORBIDDEN
runtime_report=reports/v1_0/actors/actor-transport-security.json
runtime_report_scope=ACTOR_CREDENTIAL_RUNTIME_ONLY
public_report_digest_binding=REQUIRED
runtime_aggregate_owner=V1-074
quality_consumer=V1-102
secret_evidence=FORBIDDEN
failure=FAIL_CLOSED_OR_PROCESS_FATAL_NO_FALSE_READINESS
fallback=FORBIDDEN
change_control=SUCCESSOR_PROFILE_GRAPH_AND_FRESH_EVIDENCE
```
<!-- END ACTOR_CREDENTIAL_RUNTIME_SECURITY_V1 -->
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=8f99c8cc3534843229356d105d194ed0e2761771b749070f8fc8940c5c70d034
payload_sha256=b426a7582f2aebbfe0c98fcdd937e452e962fbe4e86bd4f2eafa67d3b52d25c4
-->

The exact 1,154 inner UTF-8/LF bytes with one final LF form the runtime
projection. SHA-256:
`b426a7582f2aebbfe0c98fcdd937e452e962fbe4e86bd4f2eafa67d3b52d25c4`.

The former composite `TRUST_CREDENTIALS_SECURITY_V1` authority and its
`tetra.security.trust-credentials.v1` schema identifier are tombstoned. Their
exact selector bytes MUST be absent from every live architecture source,
including examples. Validators exercise the rejected multi-owner model only
through a mutation fixture whose placeholder schema is deliberately not the
former live selector. The only replacements are
`TRUST_BOOTSTRAP_PUBLIC_SECURITY_V1` and
`ACTOR_CREDENTIAL_RUNTIME_SECURITY_V1`; fallback is forbidden.
