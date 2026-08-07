# Roadmap output-contract authority v1

Status: `DECIDED`.

Decision ID: `TD-015-OC`.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

Claim scope: `ARCHITECTURE_ONLY`.

This decision freezes the content contract of every declared roadmap output,
the executable resolution of every JSON output and the exact eighteen remote
publication effects. It grants no credential, legal signature, RC publication
or final publication authority.

## 1. Problem

Task I/O is the sole owner of path topology, access, producer and output owner,
but those fields do not say whether a local file is bytes, JSON, an evidence
envelope or a tree. A suffix rule cannot safely provide that meaning. JSON also
needs an executable nominal validator, not a free-form schema label. Finally,
the RC and final publication tasks need exact remote-effect outputs; local
receipts alone cannot prove that a named destination was mutated.

The contract must resist coherent edits that preserve counts while changing a
kind, validator, destination, receipt, capability set or publication boundary.
It must also avoid a generated registry proving its own meaning.

## 2. Current observed state and provenance

The adjudication used repository HEAD
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09` on branch `main`. The worktree was
already dirty and contained six user-owned deleted `dumps/*` paths. This
decision neither restores nor modifies those paths.

Graphify supplied navigation. Direct repository bytes and independent model
replay are authoritative. The source digests for this decision generation are:

Path-bound source: `docs/contracts/release/v1-roadmap-local-output-catalog.v1.json` =
`2102f520d315fc6524548ed4d5b533785d322b853bde129dd60579273d469951`.

- Local-output catalog source:
  `c0bf26c17be07cf79171f7b28218662a7e5e3091e78368842f72b84a2159c90d`.
- Local catalog: `42ec7a669dea2964bf02c74648c19e0264f96eb6a16546efb074d5ec73bc6dc2`.
- Local catalog schema:
  `0b769467d44624447a50ed315248fe3a14690cfcdcf162471ab566c4da755e4c`.
- JSON resolver: `210453254ce6d5de7c81443ecbd7ef3a4324fba665972d9c1e864908762a2ead`.
- JSON resolver schema:
  `7da6e8a4bd4d814828bf91c465b927dc1da36a07f54449100b8e91d81e5d3904`.
- Publication effects:
  `264545d197a477780f9e25609d9ad6cdcb10c8b5d187996ff48064bc62256335`.
- Publication-effects schema:
  `3b1ed5c6efd86edaefea3f3276724dd4c3e8e93f2463958af2153237fddcfb9c`.
- Registry schema: `7eb3b81bcf83376d2070c342324dd62547918c36138861227074c24095cf468b`.
- Execution-kernel schema:
  `3ac07b0ababea8bcc354ce52d68b6b30e10d45b0ef80c803a5f88541f0a1bb5b`.
- P155 cross-review:
  `456a2e818aee50732eddc62ef7a8b0abf22da755faa7b8fbdc2e2b2a528b2917`.
- P162 adversarial review:
  `d29eac2f55e458081fdc7a795f34807c2ae8be92d5dcdf84c633c6bfb5a1ad43`.
- P163 catalog adjudication:
  `496cac8a0e23e3b2a11464f555d4c05b648312a2c3ee71d02c5b59a49f190ef9`.

The prior intermediate design typed only selected outputs and left ordinary
JSON semantics implicit. It also derived remote bindings inside the renderer.
P155 and P162 rejected that integration. P163 independently selected the full
source-catalog hybrid used here.

## 3. Hard constraints

1. Task I/O alone owns topology, access, producer and lifecycle.
2. The source catalog owns local content kind and nominal schema identity.
3. The resolver authority owns executable JSON validator selection.
4. The publication authority owns all remote destination semantics.
5. The generated output-content registry is only an exact projection.
6. Every source authority is raw-SHA-256 pinned by producer and validator.
7. The join key is exactly `(task_id, locator)`; fallback lookup is forbidden.
8. A missing, extra, duplicate, reordered or retyped row rejects generation.
9. Filename, extension, prose and historical evidence never infer a kind.
10. Every JSON row resolves before proof evaluation or fails closed.
11. Publication effects exist only for `V1-135B` and `V1-144B`.
12. Each publisher owns exactly nine ordered, authenticated remote commits.
13. A remote HTTP success or local receipt never proves a publication effect.
14. Every semantic change invalidates proof, evidence and release eligibility.
15. All sixteen generated outputs publish under the shared mount/root authority
    protocol; the first fifteen form the plan projection and output sixteen is
    replaced last. This is not a cross-file atomicity claim.

## 4. Affected modules and contracts

- `docs/contracts/release/v1-roadmap-local-output-catalog.v1.json`;
- `docs/contracts/release/v1-roadmap-json-resolution.v1.json`;
- `docs/contracts/release/v1-roadmap-publication-effects.v1.json`;
- `docs/contracts/release/v1-roadmap-output-content-registry.v1.json`;
- the four corresponding closed Draft 2020-12 schemas;
- `docs/contracts/release/v1-roadmap-task-io.v1.json`;
- `docs/contracts/release/v1-roadmap-proof-modules.v1.json`;
- `docs/contracts/release/v1-roadmap-proof-cases.v1.json`;
- `docs/contracts/release/v1-roadmap-invalidation-dag.v1.json`;
- `.workflow/tetra-v1-roadmap-ultra-rearchitecture/proof_model.py`;
- `.workflow/tetra-v1-roadmap-ultra-rearchitecture/render_roadmap.py`; and
- `scripts/release/v1_0/validate-v1-roadmap.py`.

## 5. Alternatives and weighted decision matrix

Weights are correctness 25, security 20, v1 completeness 15, single ownership
10, boundedness 10, verification 10, performance 4, maintainability 4 and cost
2. Scores are 1 through 5; the maximum is 500.

| Alternative | C | S | V | O | B | X | P | M | I | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| A. Suffix inference in renderer | 1 | 2 | 1 | 2 | 5 | 2 | 5 | 3 | 5 | 214 |
| B. Partial hand-maintained lists | 3 | 3 | 3 | 2 | 4 | 3 | 5 | 3 | 3 | 320 |
| C. Generated registry as authority | 4 | 4 | 4 | 3 | 5 | 3 | 5 | 4 | 3 | 396 |
| D. Full source catalog plus exact resolvers | 5 | 5 | 5 | 5 | 5 | 5 | 4 | 4 | 2 | **486** |

Alternative D is selected. It costs more source rows, but uniquely provides an
answer for every output without circular self-attestation or a heuristic.

## 6. Selected design

### 6.1 Local output-contract catalog

The catalog contains exactly 1,118 rows in unified-task order and then locator
UTF-8 order. Its closed counts are:

| Kind | Rows |
| --- | ---: |
| `BYTES` | 517 |
| `JSON` | 202 |
| `EVIDENCE_ENVELOPE` | 142 |
| `TREE` | 257 |

Its topology domain is
`tetra.v1.roadmap.output-topology.v1\0`. The framed preimage contains the row
count and each exact `task_id|locator` byte string. The frozen topology digest
is `78ffcca940c06be05b5f5b06b2ac9d7ddd950c657ffdd98d131cb218a4680b3b`.

Each row has exactly:

```text
task_id locator locator_kind content_contract_kind schema_id
```

`schema_id` is nonnull only for `JSON` and `EVIDENCE_ENVELOPE`.

### 6.2 Executable JSON resolution

The 344 JSON-bearing local rows resolve into four exact classes:

| Resolver class | Rows | Executable authority |
| --- | ---: | --- |
| `EVIDENCE_ENVELOPE_SCHEMA` | 142 | kernel `EvidenceEnvelopeV1` |
| `DRAFT202012_SCHEMA_DOCUMENT` | 53 | exact P74 Draft 2020-12 engine |
| `BOOTSTRAP_KERNEL_DEFINITION` | 5 | exact kernel `$defs` fragment |
| `PRODUCT_TASK_DOMAIN_VALIDATOR` | 144 | task-unique domain validator |

Product schema IDs are
`urn:tetra:task-domain-json:v1:{task_id}:{sha256}` where the digest is over
`task_id UTF-8 || NUL || locator UTF-8`. The only producer of the product
validator source is `V1-000`; the command ID is
`{task_id}.domain_validator.0`.

Bootstrap JSON resolves only to one of five named kernel definitions and must
pass both independent proof engines. Seal-only acceptance is forbidden.
Schema-document outputs pass strict JSON syntax and the exact P74 closed-profile
compiler. External references reject.

The typed VM separates `STRICT_JSON_SYNTAX_VALID` from
`JSON_RESOLUTION_BOUND`. Syntax success cannot substitute for nominal schema
resolution.

### 6.3 Publication-effect authority

The authority contains eighteen rows: RC sequences 1 through 9, followed by
final sequences 1 through 9. Each row has exactly:

```text
task_id channel sequence effect_locator destination_id destination_scheme
destination_locator required_capability_ids request_subject_sha256_pointer
response_subject_sha256_pointer remote_version_or_etag_pointer
step_receipt_locator aggregate_receipt_locator raw_command_result_locator
a7_observation_locator classifier_outcome_locator credential_receipt_locator
producer_command_id authenticated_commit_state publication_boundary
```

The required success state and boundary are both
`AUTHENTICATED_EXTERNAL_COMMIT_OBSERVED`. The proof VM binds destination ID,
sequence, ordered destination set, raw command input locator and boundary.

### 6.4 Generated projection

The generated registry contains 1,136 rows: 1,118 local contracts plus 18
publication effects. The baseline local count is 1,088 and the frozen authority
expansion is 30, so `1088 + 30 + 18 = 1136` is checked independently.

Each generated row has exactly:

```text
task_id locator locator_kind content_contract_kind schema_id
json_resolution external_effect_binding
```

The projection records the paths and raw digests of all three source
authorities. It never becomes an input to its own construction.

The static invalidation ABI refers to declaration authorities by the frozen
one-based transaction position below. Positions not listed are projections,
case aggregates or the invalidation artifact itself and cannot masquerade as a
row-declaration source.

| Position | Declaration row kind |
| ---: | --- |
| 1 | `AUTHORITY_ENTRY` |
| 2 | `OUTPUT_CONTENT` |
| 3 | `PROOF_CONTRACT` |
| 6 | `EXTERNAL_CAPABILITY` |
| 7 | `TASK` |
| 9 | `TASK_INPUT`, `TASK_OUTPUT` |
| 10 | `EVIDENCE_CONTRACT` |
| 12 | `OLD_TASK_COVERAGE`, `NEW_TASK_COVERAGE`, `CROSS_PHASE_REFERENCE` |

`InvalidationGraphV3` separately binds the raw output-content registry digest
and the proof-case manifest digest. Omitting either binding or retaining any
predecessor output index is a schema and semantic failure.

## 7. Exact invariants

1. Local keys equal the non-external task-I/O key set exactly.
2. Effect keys equal the external task-I/O key set exactly.
3. The local/effect sets are disjoint and total 1,136.
4. Directory topology maps only to `TREE`; all other local topology is file.
5. Every evidence envelope uses `tetra.release.evidence-envelope.v1`.
6. Every JSON row has one nonnull resolution; all other rows have null.
7. Resolution cardinalities are exactly 142, 53, 5 and 144.
8. The V1-000 validator source is owned and writable only by V1-000.
9. Each effect has a task-owned producer command-output edge.
10. Destination IDs, effect locators and affine receipts are globally unique.
11. Capability arrays and destination orders are byte-order deterministic.
12. Each publisher's capability union equals its declared capability inputs.
13. External bindings reference only declared task paths.
14. A same-version raw digest change rejects before semantic projection.
15. Output rows and their registry digest enter every task semantic preimage.
16. Authoring and promotion receipts expose separate exact transaction,
    projected-content and terminal-pointer counts of 16, 15 and one.

## 8. Ownership and lifecycle

Architecture source owners are the three immutable input authorities. The
renderer owns one in-memory projection and private stage. The validator owns an
independent parser, exact-key checks, topology reconstruction and joins. Neither
implementation consumes the other's verdict.

The lifecycle is capture authorities, validate raw digests and schemas, join
task I/O, resolve JSON, attach effects, build proof and cases, build evidence
and invalidation, stage fifteen content outputs, validate them independently,
then replace the terminal manifest pointer. A generation is current only for a
reader holding both shared authority locks and replaying all pointer-bound
digests; an unlocked path read is nonauthoritative and may observe replacement.

Publication is a single-writer sequential state machine. Before the first
authenticated remote commit, failure proves zero remote writes. After one
commit, destructive rollback is forbidden; recovery resumes only the same
transaction bytes with fresh authorization and complete readback.

## 9. Concurrency and memory ordering

All authority bytes are descriptor-captured before parsing. Construction is
pure and generation-local. Writers take exclusive filesystem-mount then
repository-root locks; authoritative readers take shared locks in the same
order and cannot enter during replacement. Journal durability precedes
canonical replacement and the pointer is replaced last. No kernel operation
atomically replaces all sixteen paths. An unlocked reader may see a mixture and
has no authority; a locked reader enters only before the writer or after its
release and must verify every digest. A concurrent authority, ABI, schema,
producer or staged-output change aborts and rolls back only through the retained
repository-root namespace.

No CPU-atomic runtime ABI is introduced. Ordering comes from immutable capture,
process separation, journal `fsync`, ordered replacement and pointer-last
publication.

## 10. Resource limits

- local catalog rows: exactly 1,118;
- publication-effect rows: exactly 18;
- generated rows: exactly 1,136;
- unified tasks: exactly 142;
- locator length: at most 8,192 bytes;
- schema/resolver identifiers: at most 4,096 bytes;
- publication destinations per publisher: exactly nine;
- capability IDs per effect: two or three in source authority; and
- all counts and lengths check before allocation, hashing or mutation.

## 11. Failure behavior

Malformed JSON, duplicate keys, schema rejection, raw-digest drift, topology
drift, unresolved JSON, wrong validator role, row mismatch, destination
retarget, receipt reuse, capability mismatch or transaction mismatch aborts
generation before pointer replacement. The failed private stage and raw
diagnostics remain nonauthoritative evidence. After rollback and lock release,
the previous complete generation is again authoritative. No claim is made that
uncoordinated readers continuously observed it during replacement.

## 12. Migration and compatibility

This is a breaking successor to partial type lists and renderer-owned remote
bindings. There is no compatibility alias. Migration is one atomic generation:

1. retire partial classification files and all inference paths;
2. capture the full local catalog, resolver and effect authorities;
3. project and independently validate all 1,136 rows;
4. rebuild the 34-opcode proof profile and all 142 task contracts;
5. rebuild cases, task I/O, evidence, invalidation and projections; and
6. publish the sixteen-output transaction only after byte agreement.

Historical 1,088, 1,106, 1,117, 1,135 and 15-output artifacts are provenance
only and cannot promote.

## 13. Mandatory negative tests

Independent suites reject:

- local row omission, insertion, duplicate, reorder or kind/schema swap;
- task-I/O owner, producer, access or topology substitution;
- suffix-based typing and any fallback default;
- product JSON resolved to the kernel or bootstrap JSON resolved to product;
- schema-document syntax accepted without P74 closed-profile compilation;
- resolver command, source, role, digest or fragment substitution;
- destination retarget, reorder, deletion, duplication or scheme swap;
- capability redistribution, receipt reuse or raw-result locator swap;
- A7, classifier, credential or authenticated boundary substitution;
- retained proof/evidence after any authority or producer change;
- a 15-output transaction, 14-row projection or nonterminal manifest;
- renderer-inode, repository-root rename and byte-identical root replacement
  attempts that try to split the stable mount/root authority lock; and
- any limit plus one before allocation or external mutation.

## 14. Evidence gates

1. All three source authorities pass their closed schemas.
2. Producer and independent validator agree on all source raw digests.
3. Exact counts are 1,118 local, 18 effects and 1,136 total.
4. Exact content-kind counts are 517, 202, 142 and 257.
5. Exact resolver counts are 142, 53, 5 and 144.
6. Task-I/O joins have zero missing, extra or duplicate keys.
7. Python and Go proof engines agree on the 34-opcode profile digest.
8. Every coherent negative mutation rejects.
9. Two private renders are byte-identical.
10. All transaction crash/recovery positions deterministically recover to exact
    all-old or validate exact all-new state; mixed visibility during an unlocked
    read is an explicit nonclaim.
11. Concurrent writer and authoritative-reader exclusion, renderer replacement
    and repository-root replacement negatives pass.
12. A final quiet-snapshot red-team replay records zero P0/P1 findings.

## 15. Rejected alternatives

Suffix inference is rejected because renaming changes semantics. Partial lists
are rejected because every omitted row falls into an implicit default.
Generated-registry authority is rejected because a projection would certify its
own source meaning. Stable-path pointer-last without the mount/root reader and
writer protocol is rejected because it cannot prevent authoritative acceptance
of a mixed generation. One aggregate publication output is rejected because it
cannot localize order, destination, receipt or capability substitution.

## 16. Residual risks and review evidence

Residual risk is limited to defects shared by independent implementations,
future platform API changes and SHA-256 trust assumptions. Distinct Python and
Go replays, exact schemas, raw digest pins, nominal VM types and versioned
successors contain those risks.

Review evidence:

- P155 cross-review rejected the partial integration and supplied five findings;
- `/root/p162_output_authority_redteam` rejected the pre-successor snapshot and
  specified coherent retarget and JSON-resolution attacks; evidence SHA-256 is
  `d29eac2f55e458081fdc7a795f34807c2ae8be92d5dcdf84c633c6bfb5a1ad43`;
  and
- `/root/p163_output_catalog_adjudication_retry` independently selected the
  full source-catalog hybrid and requires final quiet-snapshot replay; evidence
  SHA-256 is
  `496cac8a0e23e3b2a11464f555d4c05b648312a2c3ee71d02c5b59a49f190ef9`.

These are internal swarm reviews, not human signatures.

## 17. Change control

No field, count, ordering rule, resolver, destination, resource limit, digest
domain or failure behavior may change in place. A versioned successor decision,
new raw source digests, complete proof/evidence invalidation and the full
negative/recovery replay are mandatory.
