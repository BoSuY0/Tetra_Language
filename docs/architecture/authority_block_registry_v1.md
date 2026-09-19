# Authority-block registry v1

Status: `DECIDED`.

Decision ID: `TD-015-ABR`.

Architecture record name: `ADR-AUTHORITY-BLOCK-REGISTRY-V1`.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

Claim scope: `ARCHITECTURE_ONLY`.

This document freezes the one membership authority for current v1 Markdown
architecture blocks. It is not a human signature, legal approval, release
publication authorization, credential grant or runtime-conformance report.

## 1. Provenance

This successor is derived from repository bytes at HEAD
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09` on branch `main`.
The worktree was already dirty. This transformation restores or edits neither
the user-owned dirty overlay nor any of the six deleted `dumps/*` paths.

The exact predecessor contract input is 31,964 bytes with SHA-256:

```text
90dc8eb7c1c04ab8284e37f7fa71d88da736d0757b830957a2b73eafaf836572
```

Generation-3 staged authority identities are:

```text
registry_bytes=49211
registry_sha256=9eb15407bbe0c70426ea4adcb6943a8a210204f6fa2e7e72115b14540fe07622
schema_bytes=6725
schema_sha256=c1e7df7135da1c75cfcd0bade7ae8b497c58ba4d799393e3ff5016220f607cda
```

The exact generation-2 predecessor archive identity is:

```text
archive_bytes=46420
archive_sha256=a890fbb56e4b486d5374df76957af98826b0965c64dc9c15a3600a796e52a3e3
```

The P207/P210 security identities are preserved unchanged:

```text
security_graph_sha256=78e06c10073c744547744b934f8d81620deda49b64e72b857eb8c2a2d48b2843
security_schema_sha256=84006ec7c2dac91070e599a3c4c9434d480c31d1b45e161e3510db655e773332
security_decision_sha256=ffb101f74ad77822bf754dbabcacb1a36861e631cb63ad722f057d68da8bbcc6
graph_projection_sha256=246dd92ab1785c99f16fc024f118277f9e09414f5c516c562bc7b2f9e52ba4cf
authority_closure_sha256=46e41395a17ea4d9cd3fb17f09d9665b71efd47eaf6c32574d6a0d8c6b2f85e6
graph_value_sha256=66e5839cd4f3697b851f72f451d746d3f359674b116467f18c6f4e55f122e9cd
P207_result_sha256=69f3d11f56ff8bf1f09f1894b10d6519cf5670fbfc36b70e55cf5f7e43342241
P210_result_sha256=30cd4622e5bce22e71442793af0755d14a6847bb3ec54df62464d395efe9189f
```

Decision sources are P201, P209, P210, P211, P215 and P216-A. Their exact
digests are recorded in the immutable packet results. P219 records the
transformer, tests, input and output digests without creating a self-reference.

Source digests:

- `docs/architecture/authority_materialization_v3.md` =
  `1629e134384ed2343cbdab978aa5c5881de143e2cd348aac01188445dd38766f`.

Independent technical reviewers are:

- `/root/p211_gen3_transaction_review`;
- `/root/p211b_gen3_transaction_verdict`;
- `/root/p213_p209_adversarial_review`;
- `/root/p216_independent_line_oracle`.

## 2. Problem

Membership, exact payload tags, per-line authority, security joins and their
consumers form one source-authority value. Publishing any subset would permit
two green processes to certify different bytes or let strict line validation
authorize an unrelated sibling line. The design must provide one closed set,
independent consumers and crash-recoverable all-or-nothing publication.

## 3. Current observed state — generation-3 authority

The only promotable registry generation has exactly:

```text
registry_generation=3
documents=26
live_entries=100
historical_prohibited_entries=4
entries=104
renderer_digest_bindings=33
canonical_preimages=87
security_graph_projections=10
security_dependency_bindings=3
```

The deterministic compiler produces the exact registry and schema identities
in section 1. Its output is staging evidence, not publication. The transaction
also installs 100 tags, the line-binding instance, the generated Go equality
projection and exact generation-aware consumer pins. `COMMITTED` is the sole
boundary at which generation 3 is current.

## 4. Hard constraints

1. Membership comes only from the static captured registry.
2. The exact generation-2 registry bytes are a create-once predecessor archive.
3. Registry, schema, tags, line authority and consumers publish together.
4. Every listed document is closed-world for authority-looking `text` fences.
5. Every live entry occurs once and every tombstone occurs zero times.
6. Every live payload has one exact adjacent four-line digest tag.
7. Renderer, Python validator and Go oracle use independent loaders.
8. Raw line-binding JCS and compiled Go projection must decode identically.
9. One source-disjoint replay imports neither producer nor production loader.
10. Security graph and binding joins use the same retained source capture.
11. Readers take the shared authority lock or return `AUTHORITY_BUSY`.
12. Resource-limit failure occurs before the prohibited construction.
13. No consumer retries with wider bounds or falls back to an older literal.
14. Historical evidence is archived and invalidated, never restamped.

## 5. Affected modules and contracts

The authority transaction owns these contract classes:

- the registry, registry schema and exact predecessor archive;
- the 26 closed-world architecture documents and their 100 live tags;
- the line-binding schema, portable instance and generated Go projection;
- renderer, roadmap validator, P75 validator and both Go consumers;
- this versioned architecture contract and the P211 transaction decision;
- V1-000 provenance, V1-001 authority validation and P31/P169 consumers.

The registry is source authority. It is not one of the 16 generated roadmap
outputs and the renderer never rewrites it.

## 6. Alternatives and weighted decision matrix

Scores are 1 through 5. The weighted maximum is 500.

| Criterion | Weight | Patch literals | Shared parser | Static plus independent | Mutable pointer |
| --- | ---: | ---: | ---: | ---: | ---: |
| Correctness | 24 | 2 | 4 | 5 | 4 |
| Security | 20 | 2 | 3 | 5 | 4 |
| v1 fidelity | 14 | 2 | 4 | 5 | 4 |
| Single ownership | 12 | 2 | 3 | 5 | 4 |
| Bounded failure | 10 | 2 | 4 | 5 | 4 |
| ABI safety | 7 | 2 | 3 | 5 | 3 |
| Machine proof | 6 | 3 | 2 | 5 | 4 |
| Performance | 3 | 5 | 5 | 4 | 3 |
| Maintainability | 3 | 2 | 3 | 5 | 2 |
| Cost | 1 | 5 | 4 | 3 | 2 |
| **Total** | **100** | **222** | **354** | **495** | **382** |

The selected design is one static generation-3 registry with independent
consumers, a separate exact-line authority and one typed publication journal.
A shared parser cannot independently certify its own defect. A mutable current
pointer adds rollback authority without improving the static closed set.

## 7. Registry ABI and exact invariants

### 7.1 Exact JCS profile

Registry and schema are RFC 8785/JCS exact bytes: no BOM, CR, terminal LF,
duplicate key, float, exponent, negative zero, `null` or unrecognized field. Object
keys use the JCS order. Arrays are bounded, ordered and unique.

Top-level registry fields are exactly:

```text
schema
registry_version
registry_generation
predecessor
schema_binding
normalization
limits
document_count
live_entry_count
historical_prohibited_entry_count
renderer_digest_binding_count
documents
entries
renderer_digest_bindings
```

`schema=tetra.v1.authority-block-registry.v1`, `registry_version=1` and the
generation/count values are exactly those in section 3.

### 7.2 Paths and documents

Paths are root-relative printable ASCII, POSIX component-normalized and at
most 256 bytes. Absolute paths, empty, `.` or `..` components, backslash,
control bytes and non-ASCII reject. ASCII is the frozen v1 NFC subset.

Each document row contains only `path`,
`scan_policy=CLOSED_WORLD_AUTHORITY_FENCES_V1`, `live_entry_count` and
`historical_prohibited_entry_count`. Rows are unique and raw-ASCII sorted.

### 7.3 Entry identity

An entry contains only `entry_id_sha256`, `path`, `selector_lines`,
`fence_info=text`, `lifecycle`, `authority_class` and `verification`.
The ID is SHA-256 over this exact frame:

```text
ASCII "TETRA_AUTHORITY_BLOCK_ENTRY_V1" || NUL
U32BE(path byte count) || path bytes
U32BE(selector count)
for each selector: U32BE(selector byte count) || selector bytes
```

Selector identity includes `join(selector_lines, LF) + LF`. Rows sort by path,
selector bytes including terminal LF, then lifecycle. Host-endian lengths,
truncation, normalization and path-independent IDs reject.

### 7.4 Verification modes and tag

The live classes are exact: 87 canonical preimages, ten security graph
projections and three security dependency bindings. Four tombstones use
`MUST_BE_ABSENT_V1` and cannot own a tag.

Every live block has exactly this adjacent tag:

```text
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=<64-lower-hex-entry-id>
payload_sha256=<64-lower-hex-payload-digest>
-->
```

The four LF-terminated lines immediately follow the exact closer or graph
envelope. A duplicate, misplaced, alternate or legacy form rejects.

### 7.5 Renderer binding

Each renderer row contains only `token` and `entry_id_sha256`. The exact 33
tokens are unique and sorted. A token targets one live canonical preimage; it
cannot target a tombstone or security-only entry. The renderer retains no path
or selector membership copy.

### 7.6 Exact-line authority and compiled equality projection

The portable primary is:

```text
docs/contracts/release/v1-authority-line-length-bindings.v1.json
```

Its closed schema is:

```text
docs/contracts/release/v1-authority-line-length-bindings.v1.schema.json
```

The second equality artifact is:

```text
tools/cmd/validate/line-length/authority_line_bindings_generated.go
```

The instance binds the exact generation-3 registry and schema. Each row binds
path, whole-document SHA-256 and bytes, entry ID, exact selector, one-based
line number, visible Unicode code-point count, LF-inclusive line SHA-256 and
the mechanically mapped authority role. Only physical payload lines longer
than 100 code points are present.

The generated Go file contains immutable deterministic interned constants and
typed rows. It has no parser, filesystem access or fallback. Strict validation
grants an exception only after raw JCS semantic replay, document reconstruction
and exact equality with the compiled projection. The source-disjoint Go oracle
reconstructs all rows independently.

## 8. Closed-world source extraction

Every consumer independently enforces:

1. one retained repository-root descriptor;
2. beneath-root, no-symlink, no-magic-link and same-filesystem resolution;
3. bounded regular files with before/after descriptor identity equality;
4. strict UTF-8 and NFC, no BOM or CR, and exactly one terminal LF;
5. exact triple-backtick `text` fences and exact closers;
6. one unambiguous path-scoped selector owner per authority block;
7. no missing, duplicate, undeclared, prohibited or prefix-ambiguous block;
8. SHA-256 of exact payload bytes including their final LF;
9. exact tag inventory, entry identity, payload hash and adjacency;
10. exact graph and binding joins from the same captured inputs.

The production Linux reader uses `openat2` with `RESOLVE_BENEATH`,
`RESOLVE_NO_SYMLINKS`, `RESOLVE_NO_MAGICLINKS` and `RESOLVE_NO_XDEV`.
The independent replay uses a retained descriptor walk. Path-based
`Lstat` followed by `ReadFile` is forbidden.

## 9. Security joins and generation-3 delta

The ten graph entries join path, node ID, envelope marker, payload byte count
and payload SHA-256 to one node in the exact P207 graph. The three binding rows
join to their closed dependency keys and canonical source values from the same
capture. Grammar-only acceptance is forbidden.

Generation 3 adds exactly these five live entries to its archived predecessor:

- worker TLS control, canonical;
- ordered six-v1-plus-twelve-v2 provider-symbol registry, canonical;
- Linux x64 Actor task-program registry, canonical;
- supply-chain security projection, graph-bound;
- Surface Host capability projection, graph-bound.

Their adjudicated entry IDs are:

```text
fa2e08774597ffc1d2b3af7697b2a6158d3c1a5314ed96f35edce2bb60ad4b48
27355aaf7addf7df46d4d55c05dda6efad6ab0c6d409910140de0e15108547e2
c271f548d5a339c64c35f31f5afeedcc602a7a5c840f5b7d18f6e1b0fda01fc0
7940227594b8df701723a56ffffb706be2e499a7d982589113b643f2a295061c
85cf3efc1e223d13eecdc0825777976b6b592597d2da5eb9ee13f946ef42b367
```

Every predecessor entry ID, tombstone, renderer token and verification policy
is byte-preserved. A sixth delta row rejects and requires a successor decision.

## 10. Resource limits

| Resource | Maximum |
| --- | ---: |
| Registry bytes | 262,144 |
| Registry schema bytes | 262,144 |
| Registry entries | 256 |
| Registered documents | 64 |
| Tombstones | 64 |
| Renderer bindings | 64 |
| One path | 256 bytes |
| Selector lines | 4 |
| One selector line | 160 bytes |
| One canonical payload | 1,048,576 bytes |
| One source document | 8,388,608 bytes |
| All source documents | 67,108,864 bytes |
| Line-binding instance | 4,194,304 bytes |
| Line-binding rows | 2,048 |
| Generated Go projection | 2,097,152 bytes |
| Journal | 262,144 bytes |
| Transaction targets | 48 |

Counts use checked arithmetic. Entry 257, document 65, binding 2,049 or a
byte-cap-plus-one input rejects before allocating, opening or appending the
prohibited state. A failure never widens a limit.

## 11. Ownership and lifecycle

The architecture council owns membership, hash framing and limits. Producers,
renderer, validators and release jobs have read or staged-output authority only.
The publication coordinator is the sole live writer.

The archive chain is exact:

```text
generation=1 predecessor.state=GENESIS
generation=2 predecessor=exact generation-1 archive
generation=3 predecessor=exact generation-2 archive
```

Generation 3 stores:

```text
predecessor.state=CHAINED
predecessor.archive_path=docs/contracts/release/archive/
v1-authority-block-registry.v1.generation-2.jcs
predecessor.raw_sha256=a890fbb56e4b486d5374df76957af98826b0965c64dc9c15a3600a796e52a3e3
```

The path wrap above is prose-only; the JSON value is one ASCII string.
An existing exact archive is idempotent. An existing different occupant is
fatal and is never overwritten or deleted.

Content-only payload changes update tags, graph joins, line authority and all
descendant evidence without changing membership. A path, selector, lifecycle,
class, verification policy or token-target change creates generation 4.

## 12. Concurrency, transaction and recovery

All writers and readers use the create-once verified authority lock. Writers
take nonblocking exclusive `flock`; readers take nonblocking shared `flock`.
Busy access returns `AUTHORITY_BUSY` and never reads through a mixed interval.

The durable phases are:

```text
IDLE -> PREPARED -> STAGED -> COMMITTED -> CLEANED
```

The bounded JCS journal records each target, stage, operation, byte count,
digest, retained identity, mode, owner and original state. Existing targets use
`EXCHANGE_EXISTING`; new paths use `INSTALL_NEW_NOREPLACE`. Each staged file,
journal update and affected parent directory is fsynced in dependency order.

Deterministic mutation order is:

1. install the exact generation-2 archive;
2. install the line-binding instance;
3. exchange consumer sources and this contract;
4. exchange the 26 tagged documents;
5. exchange the generated Go projection;
6. exchange the registry schema;
7. exchange the registry last.

Before `COMMITTED`, recovery restores the recorded predecessor state. It
exchanges back only when target and stage identities match the journal, and it
unlinks only a transaction-created exact new target. Any foreign occupant is
fatal. After `COMMITTED`, recovery preserves generation 3 and removes only
verified old stages. No in-memory flag is publication authority.

## 13. Failure behavior

Closed failure families are:

```text
ABR_SCHEMA ABR_NON_JCS ABR_DUPLICATE_KEY ABR_LIMIT ABR_PATH ABR_ORDER
ABR_COUNT ABR_ENTRY_ID ABR_SOURCE_DRIFT ABR_FENCE ABR_MISSING ABR_DUPLICATE
ABR_UNDECLARED ABR_AMBIGUOUS ABR_PROHIBITED ABR_DIGEST_TAG
ABR_DIGEST_MISMATCH ABR_SECURITY_GRAPH ABR_SECURITY_BINDING
ABR_RENDER_TOKEN ABR_GENERATION ABR_LINE_BINDING ABR_PROJECTION
AUTHORITY_BUSY AUTHORITY_JOURNAL AUTHORITY_RECOVERY
```

Every failure is nonpromotion. It creates no decision lock, roadmap pointer,
release evidence or fallback. Historical bytes remain evidence only.

## 14. Migration and deterministic integration order

The sole accepted order is:

1. capture exact predecessor registry, schema, archive and protected overlay;
2. compile exact 49,211-byte registry and 6,725-byte schema;
3. stage all 100 tags and prove the exact closed membership scan;
4. generate the line-binding instance after tag insertion;
5. generate the interned Go equality projection;
6. independently replay registry, tags, documents and line bindings;
7. stage every generation-aware consumer pin and this successor contract;
8. publish through the section-12 journal with registry last;
9. rerun raw replay and the complete mutation suites under the shared lock;
10. run two identical P31 captures and two independent P31 reviews;
11. create P31, then the create-once P169 admission receipt;
12. render all 16 outputs, check them and replay their authority manifests;
13. run final validators, two nonauthor reviews and final red-team review;
14. create P170 technical acceptance and close workflow state.

P31 is before renderer publication because renderer write consumes it. P169 is
the renderer admission receipt. P170 is post-render technical acceptance and
is not a renderer input. No circular approval edge exists.

## 15. Compatibility boundary

Compatible with registry ABI v1 at generation 3:

- payload content changes with unchanged membership and policy;
- monotonic generation 4 using the same field and hash framing;
- additional rows within every frozen maximum;
- prose edits outside registered payloads that preserve exact anchors.

Registry ABI v2 is required for non-ASCII membership paths, another JCS or
numeric profile, different entry-ID framing, selector normalization, changed
fence/tag grammar, changed verification semantics or wider limits.

Generation-1 and generation-2 bytes remain historical predecessor evidence.
Neither tag grammar nor consumer behavior from an archived generation is a
compatibility fallback.

## 16. Negative tests and examples

Independent mutation suites reject:

- duplicate keys, non-JCS order, extra fields, float, `null`, BOM and CR;
- missing, extra, unordered or count-inconsistent documents and entries;
- wrong derived ID, path, selector, class, lifecycle or renderer target;
- missing, duplicate, undeclared, prohibited or ambiguous authority fences;
- missing, nonadjacent, wrong-entry, wrong-digest or duplicate tags;
- graph node, marker, length, digest or binding-parent substitution;
- line at the wrong number, wrong LF hash, wrong role or wrong document hash;
- an unbound 101-code-point sibling or a line outside its selected payload;
- raw-JCS/compiled-Go split, reordered rows and a stale registry digest;
- NFD, symlink, FIFO, device, cross-filesystem or retained-identity drift;
- every limit-plus-one boundary and checked-integer overflow;
- crash after each journal phase or operation class;
- foreign target/stage substitution and concurrent writer or reader;
- stale evidence, dirty-overlay mutation and renderer write without P31/P169.

Positive evidence requires exact counts, zero selector mismatch, zero unbound
long line and byte-identical independent manifests.

## 17. Evidence gates

Architecture-stage evidence requires:

```text
registry=49211 bytes sha256=9eb15407bbe0c70426ea4adcb6943a8a210204f6fa2e7e72115b14540fe07622
schema=6725 bytes sha256=c1e7df7135da1c75cfcd0bade7ae8b497c58ba4d799393e3ff5016220f607cda
counts=26/100/4/104/33 classes=87/10/3
generation-2 archive exact and create-once
compiler two-run byte equality
```

Publication evidence additionally requires:

```text
100 adjacent tags and four absent tombstones
portable line instance equals generated Go projection
source-disjoint registry/tag/line replay
transaction crash and recovery mutation suite
post-generation-3 P75 repin and full P75 suite
strict line validator and independent oracle
two identical source captures
git diff --check and protected-overlay verification
```

Final roadmap evidence additionally requires:

```text
two P31 reviews, P31 and P169
renderer --write, --check and 16-output replay
validate-v1-roadmap.py --decisions and --all
verify-docs and validate-manifest
strict line-length validation
two final reviews and final red-team review
P170 and graphify update .
```

No producer PASS text, generated report, template or historical review is an
approval. Every receipt binds exact current source and consumer digests.

## 18. Rejected alternatives

- Patching literal membership tables preserves split-brain.
- A shared parser cannot provide independent verification.
- Inferred membership lets a producer create its own allowlist.
- Whole-block or whole-Markdown exemptions authorize unrelated lines.
- A Go-only line table has no portable primary authority.
- Publishing registry, tags, line authority or consumers separately is mixed.
- Sequential replacement without recovery has no crash-safe boundary.
- Dual generation acceptance permits downgrade and stale evidence reuse.
- Silent resource widening converts deterministic failure into policy drift.
- Human approval is not a substitute for technical machine evidence.

## 19. Residual risks and nonclaims

Three independent consumers can share a conceptual error; source-disjoint
mutation tests reduce but cannot eliminate that risk. A privileged repository
writer can alter all sources together; predecessor chaining and evidence make
the change visible but do not replace access control.

The contract does not prove runtime conformance, release cleanliness,
signing-key possession, legal approval, RC publication or final publication.
The stage hashes are not live publication evidence until the journal reaches
`COMMITTED` and all postflight gates pass.

## 20. Review result and change control

The architecture council accepted one generation-3 static authority, exact
generation-2 archive, five-row monotonic delta, 100 exact tags, portable
line-binding JCS, deterministic interned Go equality projection, independent
raw replay and typed registry-last recovery transaction.

Any change to membership, ABI, normalization, hash framing, tag or fence
grammar, security joins, line-binding semantics, resource limits, lock,
journal, operation order, recovery matrix or evidence gates requires a new
versioned decision and complete mutation replay. An invalidating producer,
schema, ABI, runtime or consumer change marks every descendant receipt stale.
Historical results are retained under their original digests and never
restamped.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

Final decision: `DECIDED`.
