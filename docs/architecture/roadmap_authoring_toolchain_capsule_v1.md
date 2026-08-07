# Tetra v1 roadmap authoring toolchain capsule v1

Status: `DECIDED`.

Activation: `DETACHED_EXACT_BYTE_NONAUTHOR_RECEIPT_CONTROLLED`.

Canonical contract: `A8_AUTHORING_TOOLCHAIN_CAPSULE_V1`.

Semantic generation: `V9`.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

```text
CLOSES_FINDINGS=[P340-P1-01,P341-R2-P1-01,P341-R2-P1-02,
P341-R2-P1-03,P341-R2-P1-04,P346-R1-P1-01,P352-R1-P1-01,
P352-R1-P1-02,P352-R1-P1-03,P352-R1-P1-04,P352-R1-P1-05,
P361-R1-P1-01,P361-R1-P1-02,P361-R1-P1-03,P361-R1-P1-04,
P361-R1-P1-05,P361-R1-P1-06,P368-R1-P1-01]
EXPECTED_STATE_TRANSITION=P368-R1-P1-01:OPEN->REPAIRED_AWAITING_REVIEW
```

This document is the sole canonical architecture contract for the A8 V9
authoring toolchain capsule. It is not a workflow successor memo. It is not a
human signature, legal opinion, credential grant, release approval or
publication authorization.

## 1. Scope and current state

The contract freezes the complete architecture needed to materialize, build,
qualify, review and publish one versioned A8 authoring toolchain capsule. It
defines canonical wire rules, type families, exact cardinalities, ownership,
lifecycle, process isolation, resource limits, mutation execution, path
closure, publication confinement, compatibility and invalidation.

The candidate incorporates the accepted repairs in the P343 staging design
and directly repairs the changed surfaces admitted by P346, P352 and P361. It
does
not claim that schemas, instances, fixtures, executables, capsules,
qualification, publication, downstream cascade or release evidence already
exist.

The current repository contains this canonical contract. The versioned schema,
instance, fixture and executable paths declared below are `NEW_STATIC` future
materialization outputs. Their absence is expected before migration begins and
is not permission to substitute a different path or format.

## 2. Provenance and authority boundary

The immutable staging decision is:

- path:
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/`
  `P343-a8-authoring-capsule-v9-consolidated-acceptance-repair.md`;
- SHA-256:
  `801b9b4d486ce07cfc4ba4cdfd811a9e62f38b458c9bb3091b5006416909005f`;
- bytes/LF/mode/max-line: `57476` / `1444` / `0644` / `88`;
- staging decision ID:
  `P343-A8-AUTHORING-CAPSULE-V9-CONSOLIDATED-REPAIR-V1`.

Its observed author result is:

- path:
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P343.md`;
- SHA-256:
  `25ada5c38b3885e3e34c95c73dc5fe8b6f9f4463c0313150ff8027d4b97f890c`;
- bytes/LF/mode: `2557` / `66` / `0600`;
- status at observation: `ACCEPTABLE` pending targeted recheck.

The immutable P336 base provenance is:

- decision path:
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/`
  `P336-a8-authoring-capsule-v8-final-repair.md`;
- decision SHA-256:
  `e0f748914ea3742fcb5ed94ee54b47ec60ffb3638bf6b41eefd0fe4224f2c293`;
- decision bytes/LF/mode/max-line:
  `260981` / `6563` / `0644` / `88`;
- result path:
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P336.md`;
- result SHA-256:
  `0b46c25c033fae779d44bcc34f9363f1f17094a9658afcbe9439c4e0ed9986a7`;
- result bytes/LF/mode: `2235` / `51` / `0600`.

The causal source-disjoint agent review results are:

- P340 result:
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P340.md`, SHA-256
  `afdce9e5a6a33e8a66392f91bd2b6c5b50693af69e5451ce8ca0b0653af796b2`,
  bytes/LF/mode `2749` / `61` / `0600`;
- P341 result:
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P341.md`, SHA-256
  `c3aec17a87ba97aecf27ce3607cd53f84e06244169c2d340eb1771346ca1bc99`,
  bytes/LF/mode `3396` / `72` / `0600`.

P340 and P341 are internal agent technical reviews. They are not human
signatures or human approvals. Their five P1 findings are closed by the
canonical rules in sections 5, 6, 8, 9 and 15.

The changed-surface review input is:

- P346 result:
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P346.md`, SHA-256
  `af4da2ff6d66a3541835f4000fb48caf5f30e818d6ab52df8ce4803109330133`,
  bytes/LF/mode `2223` / `54` / `0600`;
- observed verdict: `REPAIR_REQUIRED`, P0 `0`, P1 `1`;
- admitted finding: `P346-R1-P1-01`.

The P346 adjudication review admits the finding and authorizes the minimal
canonical repair. It does not claim that the repaired candidate has passed its
required changed-surface nonauthor recheck.

The bounded P352 nonauthor review result is:

- path:
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P352.md`;
- result SHA-256:
  `a3d5ac64df1c48bb805aeb60f806cfdc3a988689e4da2191810c2b6e553026ed`;
- result bytes/LF/mode: `785` / `16` / `0600`;
- subject SHA-256:
  `107f991a3243f6192b12995272b78ef23c694f22aac430e9d09f1be59e9f8777`;
- observed verdict: `REPAIR_REQUIRED`, P0 `0`, P1 `5`;
- admitted findings: `P352-R1-P1-01` through `P352-R1-P1-05`.

P352 is rejection evidence for its exact subject bytes. This successor repairs
all five admitted surfaces without rewriting that historical verdict. Its
static nonauthor review can activate this architecture decision, but it cannot
stand in for future materialization, executable, BPF, construction or
publication evidence.

The bounded P355 author receipt and P361 final targeted review are:

- P355 result path:
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P355.md`;
- P355 SHA-256:
  `21a1c1441197aed045e6268f0bc5db66247dea174a15901281ebeee7139b0089`;
- P355 bytes/LF/mode: `1289` / `24` / `0600`;
- P361 result path:
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P361.md`;
- P361 SHA-256:
  `9b1e8f1014eec18b885baf88eea95980c77f51bd7e69da8f3d650891d5c2f016`;
- P361 bytes/LF/mode: `2419` / `45` / `0600`;
- P361 subject SHA-256:
  `7f3a80c890746323356f36c1ea5a4d160d0c8cf0bf40ade71037f03622701de5`;
- observed verdict: `REPAIR_REQUIRED`, P0 `0`, P1 `6`;
- admitted findings: `P361-R1-P1-01` through `P361-R1-P1-06`.

P361 is rejection evidence for its exact subject bytes. This consolidated
successor repairs all six admitted surfaces without rewriting that historical
verdict. It remains inactive until a source-disjoint nonauthor recheck binds
the final successor bytes.

The P368 exact-byte recheck result is:

- path:
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P368.md`;
- SHA-256:
  `b6db14e747b40665b2d6c4e980378b45dfa5d1e92f1da4bb8d96f51c0ee3a2db`;
- subject SHA-256:
  `edfa45df121416c26c588c2bf261b76a4da73d04394139699472a97d7e4db9d0`;
- observed verdict: `REPAIR_REQUIRED`, P0 `0`, P1 `1`;
- admitted finding: `P368-R1-P1-01`.

P368 proved that the destination-FD-6 branch skipped the mandatory `linkat`
flag predicates. P370 applies the single-instruction repair, regenerates the
literal program and invalidates every identity that consumes those bytes. P368
remains rejection evidence for its exact subject; only a fresh targeted recheck
of the P370 bytes may activate this contract.

The formatting inputs are nonnormative style references:

- `docs/architecture/execution_kernel_v1.md`, SHA-256
  `0787bb86094251b9a83895271b936edb63c4aff2301de884a370ecf8f492f32f`;
- `docs/architecture/native_toolchain_capsule_v2.md`, SHA-256
  `bd485101c9673a6229ece2d5ab0fedacdd0d49406639996b65b5b5f6248c1321`.

P336, P343 and their workflow paths prove staging provenance only. They are
not active architecture authorities after this projection. Consumers bind the
exact bytes and future canonical digest of this file. No consumer opens a
workflow memo to discover active semantics.

## 3. Canonical changed-surface repair

P346 proved that the P343 staging literal contradicted its own raw-ASCII order
rule. The inactive staging sequence was:

```text
close exit_group fcntl fsync fstat getpid linkat lseek
mmap munmap openat pread64 statx write
```

The sole active canonical sequence is:

```text
close exit_group fcntl fstat fsync getpid linkat lseek
mmap munmap openat pread64 statx write
```

The sequence contains exactly 14 unique tokens and is byte-identical to
`LC_ALL=C sort`. Sections 6, 8, 9, 14, 16 and 17 also repair the six P361
findings. The selected install primitive is the unprivileged fixed-procfd
transit design: FD 12 is the verified `/proc/self/fd` directory, every target
temporary inode is exactly FD 13, and the only commit is
`linkat(12,"13",parent_fd,leaf,AT_SYMLINK_FOLLOW)`. No host capability,
ambient credential, `AT_EMPTY_PATH`, named temporary file, rename, overwrite,
chmod or fchmod fallback is part of the design. All other P343-selected
counts, invariants, ABI, ownership, lifecycle, failure behavior, limits and
nonclaims are incorporated here unchanged.

The repair invalidates every identity that consumes the syscall array, M09
C02, process 23 cwd/FD/launch semantics, derived rebuild cardinality, publisher
source/build receipts or write-set rows. This includes the confinement profile
ID, BPF binding, process/profile/source/build identities, mutation program,
row, audit, fixture and receipt identities, publisher identity, write-set
receipt, architecture binding, capsule binding and claim. No digest for any
repaired descendant is guessed in this document.

## 4. Canonical wire algebra

All canonical objects are strict JSON Schema Draft 2020-12 objects serialized
as exact RFC 8785 JCS without a terminal LF. Duplicate or unrecognized keys,
null, floats, negative zero, malformed UTF-8, lone surrogates or noncanonical
JCS reject before identity construction.

Scalar types are exact:

```text
bool=JSON true or false
u8=JSON integer 0..255
u16=JSON integer 0..65535
u32=JSON integer 0..4294967295
u64=JSON integer 0..9007199254740991
h64=lowercase ASCII [0-9a-f]{64}
agent=ASCII 1..128 bytes, pattern [A-Za-z0-9_./:-]+
relpath=raw-ASCII relative regular-file path
hostpath=normalized absolute ASCII path, no dot segment
token=ASCII 1..4096 bytes with no NUL
text=ASCII 0..4096 bytes with no NUL
mode=ASCII one of 0444,0555,0644
b64url=RFC4648 URL-safe base64 without padding
```

`Array[T,n,m]` is ordered and has length `n..m`. A set is sorted by its
declared raw-byte key and rejects duplicates. `Option[T]` is exactly one of:

```json
{"kind":"NONE"}
{"kind":"SOME","value":"T"}
```

`TypedArtifactBindingV2` has the exact ordered keys:

```text
schema_id:token domain:token semantic_id:h64 path_class:enum
path:token bytes:u64 sha256:h64
```

`path_class` is `REPOSITORY`, `CAS_OBJECT`, `HOST_CAPTURE` or `EVIDENCE`.
The bound object must replay under the stated schema and domain before use.

Unless a custom preimage is stated, an object whose final key is an ID uses:

```text
body=JCS(exact object with only the final ID key omitted)
ID=SHA256(ASCII(domain)||U8(0)||U64BE(len(body))||body)
```

Every caller-supplied ID is recomputed. Every listed key is required. No key
has a default. Arrays retain displayed order. V9 field-matrix identity uses:

```text
domain=tetra.roadmap.a8-v9-field-matrix.v1
preimage=U32BE(419)||each_length_framed_cell_JCS_in_schema_field_order
```

## 5. Versioned canonical materialization registry

The following paths are the only canonical static schema targets. They are
`NEW_STATIC`, mode `0644`, strict Draft 2020-12 schemas. Their producer is
`A8-S0_SCHEMA_MATERIALIZER_V1`. Their mandatory consumers are both
source-disjoint validators, every named instance producer and every downstream
consumer of the corresponding typed object.

```text
S01 docs/contracts/release/a8-authoring-common.v2.schema.json
S02 docs/contracts/release/a8-authoring-schema-set.v9.schema.json
S03 docs/contracts/release/a8-authoring-role-catalog.v2.schema.json
S04 docs/contracts/release/a8-authoring-bootstrap-eligibility.v1.schema.json
S05 docs/contracts/release/a8-authoring-review-bootstrap.v1.schema.json
S06 docs/contracts/release/a8-authoring-literal-path-closure.v2.schema.json
S07 docs/contracts/release/a8-authoring-host-capture-catalog.v1.schema.json
S08 docs/contracts/release/a8-authoring-object-path-profile.v1.schema.json
S09 docs/contracts/release/a8-authoring-source-digest-set.v2.schema.json
S10 docs/contracts/release/a8-authoring-reviewed-tuple.v9.schema.json
S11 docs/contracts/release/a8-authoring-architecture-review.v2.schema.json
S12 docs/contracts/release/a8-authoring-architecture-binding.v3.schema.json
S13 docs/contracts/release/authoring-toolchain-role-content-row.v2.schema.json
S14 docs/contracts/release/authoring-toolchain-role-content-row-set.v2.schema.json
S15 docs/contracts/release/authoring-toolchain-capsule-subject.v9.schema.json
S16 docs/contracts/release/authoring-toolchain-component-wrapper.v2.schema.json
S17 docs/contracts/release/authoring-toolchain-component-set.v9.schema.json
S18 docs/contracts/release/authoring-toolchain-capsule.v9.schema.json
S19 docs/contracts/release/a8-authoring-runtime-layout.v1.schema.json
S20 docs/contracts/release/a8-authoring-role-protocols.v1.schema.json
S21 docs/contracts/release/a8-authoring-go-module-closure.v2.schema.json
S22 docs/contracts/release/a8-authoring-build-recipe.v2.schema.json
S23 docs/contracts/release/a8-authoring-process-set.v2.schema.json
S24 docs/contracts/release/a8-authoring-construction-receipt.v2.schema.json
S25 docs/contracts/release/a8-authoring-derived-rebuild-row.v2.schema.json
S26 docs/contracts/release/a8-authoring-fixed-point-qualification.v2.schema.json
S27 docs/contracts/release/a8-authoring-instance-review.v2.schema.json
S28 docs/contracts/release/accepted-a8-authoring-capsule-binding.v3.schema.json
S29 docs/contracts/release/accepted-a8-capsule-claim.v2.schema.json
S30 docs/contracts/release/a8-authoring-publication-transaction.v2.schema.json
S31 docs/contracts/release/a8-protected-overlay-observation.v2.schema.json
S32 docs/contracts/release/a8-authoring-mutation-registry.v3.schema.json
S33 docs/contracts/release/a8-authoring-resource-profile.v1.schema.json
S34 docs/contracts/release/a8-technical-gate-record.v3.schema.json
S35 docs/contracts/release/a8-authoring-downstream-abi-family.v2.schema.json
```

The exact schema-field vector is:

```text
01=59 02=8 03=9 04=9 05=9 06=12 07=6 08=6 09=7
10=14 11=9 12=8 13=14 14=6 15=12 16=8 17=7 18=6
19=16 20=7 21=7 22=17 23=8 24=18 25=17 26=13
27=10 28=14 29=10 30=13 31=17 32=15 33=9 34=7 35=12
```

The vector sums to `419`. Omission, surplus, reordering or any other sum is
`A8_E_SCHEMA`. S31 is the 17-field Overlay V2 schema in section 8. The other
field vectors retain their selected V9 key order and are materialized from the
type contracts in this document.

`A8AuthoringSchemaSetV9` has domain
`tetra.roadmap.a8-authoring-schema-set.v9` and exact ordered keys:

```text
schema schema_count schema_rows field_matrix_count field_matrix_id limits
nonclaims schema_set_id
```

Schema count is 35 and field-matrix count is 419. Schema rows sort by
`schema_token`; every schema artifact binding is replayed before the set ID.

The only canonical static instance and fixture targets are:

```text
I01 docs/contracts/release/a8-authoring-schema-set.v9.instance.json
    schema=S02 producer=A8-S0 consumers=A8-RB0,A8-S1,A8-S2
I02 docs/contracts/release/a8-authoring-role-catalog.v2.instance.json
    schema=S03 producer=A8-S0 consumers=A8-RB0,A8-H0,A8-H1,A8-D0
I03 docs/contracts/release/a8-authoring-bootstrap-eligibility.v1.instance.json
    schema=S04 producer=A8-S0 consumers=A8-RB0,A8-H0
I04 docs/contracts/release/a8-authoring-literal-path-closure.v2.instance.json
    schema=S06 producer=A8-S0 consumers=A8-RB0,A8-S1,A8-H0,A8-A0
I05 docs/contracts/release/a8-authoring-host-capture-catalog.v1.instance.json
    schema=S07 producer=A8-S0 consumers=A8-RB0,A8-H0,A8-H1
I06 docs/contracts/release/a8-authoring-object-path-profile.v1.instance.json
    schema=S08 producer=A8-S0 consumers=A8-RB0,A8-H0,A8-A0
I07 docs/contracts/release/a8-authoring-mutation-registry.v3.instance.json
    schema=S32 producer=A8-S0 consumers=A8-RB0,A8-Q2
I08 docs/contracts/release/a8-authoring-resource-profile.v1.instance.json
    schema=S33 producer=A8-S0 consumers=ALL_A8_V9_STAGES
F01 docs/contracts/release/testdata/a8-authoring-v9-positive.v3.json
    schema=PF3 producer=A8-S0 consumers=A8-RB0-PY,A8-RB0-GO,A8-Q2
F02 docs/contracts/release/testdata/a8-authoring-v9-negative-catalog.v3.json
    schema=NF3 producer=A8-S0 consumers=A8-RB0-PY,A8-RB0-GO,A8-Q2
```

`PF3` is `A8PositiveFixtureSetV3`; `NF3` is
`A8NegativeFixtureCatalogV3`. F01 contains one active positive fixture. F02
contains 78 logical mutation fixtures plus 419 field fixtures, for 497 total.
Both engines consume identical decoded registry and fixture bytes and emit
separate ordered result arrays.

Schema materialization is not discretionary. S01..S35, I01..I08 and F01..F02
must be written from this canonical candidate by source-disjoint producers,
then replayed by both validators. The materializers may not open P336 or P343
to fill an omitted semantic choice.

## 6. Executable mutation-program ABI

### 6.1 V3 row, program, audit and result schemas

`A8MutationCaseRowV3` has domain
`tetra.roadmap.a8-mutation-case-row.v3` and exactly eight keys:

```text
schema:token
ordinal:u8
case_id:token
mutation_program_jcs_b64url:b64url
program_sha256:h64
explicit_execution_count:u8
expected_code:token
row_id:h64
```

`A8MutationProgramV1` has domain
`tetra.roadmap.a8-mutation-program.v1` and exactly thirteen keys:

```text
profile:enum
operator:enum
target_fixture_id:h64
target_schema_id:token
target_pointer:token
expected_preimage_kind:enum
expected_preimage_sha256:h64
operand_kind:enum
operand:MutationOperandV1
subcase_count:u8
subcases:Array[MutationSubcaseV1,1,32]
postcondition:MutationPostconditionV1
failure_stage:enum
```

`profile=V9_MUTATION_PROGRAM_V1`. Operator is exactly one of:

```text
ADD ALIAS CORRUPT DUPLICATE EXCEED PRECREATE RACE REMOVE
REORDER REPLACE RESTAMP RETAIN_DOMAIN SET_BOTH SET_NEITHER SWAP TRUNCATE
```

Preimage kind is `FIELD`, `CONTAINER`, `BYTE_OBJECT` or
`UNION_OBJECT`. Failure stage is one of:

```text
DECODE SCHEMA IDENTITY SEMANTIC EXECUTION PUBLICATION
```

`MutationSubcaseV1` has exact keys:

```text
ordinal:u8 operand_kind:enum operand:MutationOperandV1
postcondition:MutationPostconditionV1 subcase_id:h64
```

`MutationPostconditionV1` has exact keys:

```text
predicate:enum expected_code:token failure_stage:enum
canonical_write_count:u8
```

The only predicate is `EXACT_CODE_AND_ZERO_CANONICAL_WRITE` and
`canonical_write_count=0`.

`A8MutationPointerAuditRowV3` has domain
`tetra.roadmap.a8-mutation-pointer-audit-row.v3` and exactly eleven keys:

```text
schema:token ordinal:u8 mutation_row_id:h64 program_sha256:h64
target_pointer:token target_kind:enum resolution_count:u8
operator_valid:bool subcase_count:u8 expected_code:token audit_row_id:h64
```

Required values are `resolution_count=1` and `operator_valid=true`.

The containing domains advance exactly:

```text
A8MutationCaseRegistryV2 -> A8MutationCaseRegistryV3
tetra.roadmap.a8-mutation-case-registry.v2
  -> tetra.roadmap.a8-mutation-case-registry.v3
A8PositiveFixtureSetV2 -> A8PositiveFixtureSetV3
tetra.roadmap.a8-positive-fixture-set.v2
  -> tetra.roadmap.a8-positive-fixture-set.v3
A8NegativeFixtureCatalogV2 -> A8NegativeFixtureCatalogV3
tetra.roadmap.a8-negative-fixture-catalog.v2
  -> tetra.roadmap.a8-negative-fixture-catalog.v3
A8MutationResultV2 -> A8MutationResultV3
tetra.roadmap.a8-mutation-result.v2
  -> tetra.roadmap.a8-mutation-result.v3
A8MutationReceiptSetV2 -> A8MutationReceiptSetV3
tetra.roadmap.a8-mutation-receipt-set.v2
  -> tetra.roadmap.a8-mutation-receipt-set.v3
```

Their predecessor key vectors are retained one-for-one. Only schema/domain,
nested row type, field count `419`, fixture count `497`, and recomputed final
ID change. The negative catalog contains 78 logical fixtures plus 419 field
fixtures. Engine expansion produces 106 explicit results separately.

`A8MutationCaseRegistryV3` has domain
`tetra.roadmap.a8-mutation-case-registry.v3` and exact ordered keys:

```text
schema logical_case_count cases explicit_execution_count_per_engine
field_matrix_count field_matrix_id limits nonclaims mutation_registry_id
```

`A8MutationResultV3` is the per-execution result row. It has domain
`tetra.roadmap.a8-mutation-result.v3` and exact ordered keys:

```text
schema engine case_id execution_ordinal input_sha256 expected_code
observed_code exit_status canonical_mutation_count result
execution_result_id
```

`A8MutationReceiptSetV3` has domain
`tetra.roadmap.a8-mutation-receipt-set.v3` and exact ordered keys:

```text
schema registry_id python_result_count python_results go_result_count
go_results field_result_count_per_engine python_field_results
go_field_results cross_engine_mismatch_count canonical_mutation_count
result limits nonclaims mutation_receipt_set_id
```

Logical count is 78, explicit result count is 106 per engine and field result
count is 419 per engine. All mismatch and canonical-mutation counts are zero;
result is `ALL_REJECTED_AS_EXPECTED`.

`A8PositiveFixtureSetV3` retains exact keys:

```text
schema fixture_count fixtures schema_set_id result fixture_set_id
```

`A8NegativeFixtureCatalogV3` retains exact keys:

```text
schema logical_case_count mutation_registry_id field_matrix_count
fixture_count fixtures result catalog_id
```

The positive set has one active fixture. The negative set has 497 fixtures.

### 6.2 Closed operand union

`MutationOperandV1` is a discriminated union. Exactly one branch below is
present; the branch name is also the program `operand_kind`.

```text
SCALAR_JCS:
  kind:const(SCALAR_JCS) value_jcs_b64url:b64url value_sha256:h64
COMPLETE_OBJECT_JCS:
  kind:const(COMPLETE_OBJECT_JCS) object_schema_id:token domain:token
  object_jcs_b64url:b64url object_sha256:h64 projection:enum
ARRAY_EDIT:
  kind:const(ARRAY_EDIT) edit:enum index:u32 delete_count:u32
  source_pointer:Option[token] values_jcs_b64url:b64url values_sha256:h64
BYTE_XOR:
  kind:const(BYTE_XOR) byte_offset:u64 xor_mask_u8:u8
ALIAS_SOURCE:
  kind:const(ALIAS_SOURCE) source_pointer:token
  source_preimage_sha256:h64
LIMIT_ARITHMETIC:
  kind:const(LIMIT_ARITHMETIC) field_pointer:token operation:enum
  operand_u64:u64 accepted_ceiling_u64:u64
RACE_SCHEDULE:
  kind:const(RACE_SCHEDULE) schedule_id:token actor_count:u8
  step_count:u8 steps:Array[RaceStepV1,2,16]
```

`projection` is `FULL_OBJECT` or `SEMANTIC_ID`. Array edit is exactly one of
`OBJECT_ADD`, `OBJECT_REMOVE`, `ARRAY_INSERT`, `ARRAY_REMOVE`, `ARRAY_SWAP`,
`ARRAY_REPLACE`, `SET_BOTH` or `SET_NEITHER`. `Option[token]` uses the
canonical tagged union in section 4. Limit operation is `SET`, `ADD` or
`TRUNCATE`. A race step has
exact keys `ordinal:u8`, `actor:u8`, `operation:enum`, `barrier:token` and
`expected:enum`.

The following textual constructors are normative and expand before JCS:

```text
S(jcs) = SCALAR_JCS over the exact supplied scalar JCS bytes
O(name,projection) = COMPLETE_OBJECT_JCS over object catalog row name
E(edit,index,delete,source,jcs) = ARRAY_EDIT
X(offset,mask) = BYTE_XOR
A(pointer) = ALIAS_SOURCE resolved in the same fixture
L(pointer,operation,operand,ceiling) = LIMIT_ARITHMETIC
R(name) = RACE_SCHEDULE row name
```

For `S`, `E` and `O`, base64url and SHA-256 are computed over the exact JCS
bytes printed or selected. `NONE` expands to `{"kind":"NONE"}`. Every alias
preimage digest is computed before mutation. There is no text in wire JCS.

The complete-object catalog is:

```text
B_AMBIENT schema=urn:tetra:release-schema:a8-operand-executable.v1
  domain=tetra.roadmap.a8-operand-executable.v1
  path_class=EVIDENCE path=fixtures/ambient-executable.jcs ordinal=1
B_REPORT schema=urn:tetra:release-schema:a8-operand-report.v1
  domain=tetra.roadmap.a8-operand-report.v1
  path_class=EVIDENCE path=fixtures/non-authority-report.jcs ordinal=2
B_GENERIC_A schema=urn:tetra:release-schema:a8-operand-generic.v1
  domain=tetra.roadmap.a8-operand-generic.v1
  path_class=EVIDENCE path=fixtures/generic-a.jcs ordinal=3
B_GENERIC_B schema=urn:tetra:release-schema:a8-operand-generic.v1
  domain=tetra.roadmap.a8-operand-generic.v1
  path_class=EVIDENCE path=fixtures/generic-b.jcs ordinal=4
B_GENERIC_C schema=urn:tetra:release-schema:a8-operand-generic.v1
  domain=tetra.roadmap.a8-operand-generic.v1
  path_class=EVIDENCE path=fixtures/generic-c.jcs ordinal=5
B_PRODUCT schema=urn:tetra:release-schema:a8-product-receipt.v3
  domain=tetra.release.a8-product-receipt.v3
  path_class=EVIDENCE path=fixtures/product-receipt.jcs ordinal=6
```

Each catalog artifact body is the exact JCS object
`{"ordinal":N,"result":"OPERAND_FIXTURE","schema":SCHEMA}`. Its semantic ID
uses its displayed domain and the common ID rule. The complete
`TypedArtifactBindingV2` contains that schema, domain, semantic ID, displayed
path class/path, exact full-object byte count and SHA-256. Thus every `O`
operand is a complete replayable binding, not a naked digest.

`B_AMBIENT` is valid evidence but is absent from E01..E24. Projecting its
semantic ID into a process executable reference therefore reaches
`A8_E_AMBIENT_LOOKUP`, after schema and ID replay. `B_REPORT` is a valid
report binding but not qualification authority.

The race schedules are exact:

```text
PRECREATE_BINDING actors=2
  01 actor=2 operation=INSTALL_UNEQUAL_BINDING barrier=BEFORE_PUBLISH
     expected=FIRST_INSTALL
  02 actor=1 operation=RENAME_NOREPLACE_BINDING barrier=AFTER_PRECREATE
     expected=EEXIST_NO_MUTATION
PRECREATE_CLAIM actors=2
  01 actor=2 operation=INSTALL_UNEQUAL_CLAIM barrier=BEFORE_PUBLISH
     expected=FIRST_INSTALL
  02 actor=1 operation=RENAME_NOREPLACE_CLAIM barrier=AFTER_PRECREATE
     expected=EEXIST_NO_MUTATION
UNEQUAL_CLAIM_WRITERS actors=2
  01 actor=1 operation=RENAME_NOREPLACE_CLAIM barrier=SIMULTANEOUS
     expected=ONE_FIRST_INSTALL
  02 actor=2 operation=RENAME_NOREPLACE_CLAIM barrier=SIMULTANEOUS
     expected=ONE_TYPED_CONFLICT
```

Schedule expansion emits `RaceStepV1` objects in displayed order.

### 6.3 Literal 78-program expansion table

The table grammar is exact. A header is:

```text
MNN|OPERATOR|JSON_POINTER|PREIMAGE_KIND|SUBCASE_COUNT|CODE|FAILURE_STAGE
```

These pointer aliases expand before parsing and never enter JCS:

```text
Q21=/process_profiles/2/executable_binding_id
Q23=/build_recipes/1/verifier_role_ordinals
Q34=/root_observations/1/writable_ancestor_rows/0/backing_identity
Q45=/architecture_reviews/0/reviewer_agent_id
Q46=/architecture_reviews/1/reviewer_agent_id
Q51=/schema_set/schema_rows/0/artifact/sha256
Q52=/downstream/cascade_rows/0/successor_binding
Q60=/downstream/cascade_rows/0/transform
Q62=/architecture_binding/architecture_review_set
Q64=/architecture_reviews/0/validator_observation_set
Q72=/go_module_closure/module_rows/0/source_rows/0/sha256
Q73=/instance_reviews/0/reviewer_agent_id
Q78=/root_observations/1/writable_ancestor_rows
```

It is followed by exactly `SUBCASE_COUNT` rows `CNN OPERAND`. For every
program, table-wide fields are explicitly:

```text
profile=V9_MUTATION_PROGRAM_V1
target_fixture_id=ID(A8PositiveFixtureSetV3.active_fixture)
target_schema_id=urn:tetra:release-schema:a8-v9-positive-fixture.v1
expected_preimage_sha256=SHA256(JCS(resolve(JSON_POINTER)))
operand_kind=kind(first subcase operand)
operand=first subcase operand
postcondition=the header CODE/FAILURE_STAGE/zero-write postcondition
```

`subcases` are the displayed case operands and the same exact postcondition.
Program JCS is encoded in the thirteen-key order above. `program_sha256` is
SHA-256 of decoded JCS. The row ID consumes the complete decoded JCS bytes as
an additional length-framed member; it cannot be satisfied by the digest
alone.

```text
M01|REPLACE|/schema_set/schema|FIELD|1|A8_E_SCHEMA|SCHEMA
  C01 S("tetra.invalid.schema")
M02|REPLACE|/schema_set/schema_set_id|FIELD|1|A8_E_DOMAIN|IDENTITY
  C01 S("0000000000000000000000000000000000000000000000000000000000000001")
M03|REPLACE|/schema_set/schema_set_id|FIELD|1|A8_E_ID_REPLAY|IDENTITY
  C01 S("0000000000000000000000000000000000000000000000000000000000000002")
M04|CORRUPT|/schema_set|BYTE_OBJECT|1|A8_E_JCS|DECODE
  C01 X(0,1)
M05|ADD|/schema_set/surplus|CONTAINER|1|A8_E_EXTRA_FIELD|SCHEMA
  C01 E(OBJECT_ADD,0,0,NONE,[{"key":"surplus","value":true}])
M06|REMOVE|/schema_set/limits|FIELD|1|A8_E_MISSING_FIELD|SCHEMA
  C01 E(OBJECT_REMOVE,0,1,NONE,[])
M07|REPLACE|/role_catalog/role_rows/0/ordinal|FIELD|1|A8_E_ORDINAL|SEMANTIC
  C01 S(2)
M08|SWAP|/role_catalog/role_rows|CONTAINER|1|A8_E_ROLE_ORDER|SEMANTIC
  C01 E(ARRAY_SWAP,0,0,NONE,[0,1])
M09|REPLACE|/role_catalog/role_count|FIELD|3|A8_E_ROLE_COUNT|SEMANTIC
  C01 S(22)
  C02 S(23)
  C03 S(255)
M10|DUPLICATE|/role_catalog/role_rows|CONTAINER|1|A8_E_ROLE_DUPLICATE|SEMANTIC
  C01 E(ARRAY_INSERT,1,0,SOME(/role_catalog/role_rows/0),[])
M11|SET_BOTH|/role_content_rows/0|UNION_OBJECT|1|A8_E_ROLE_UNION|SEMANTIC
  C01 E(SET_BOTH,0,0,NONE,[B_GENERIC_A,B_GENERIC_B])
M12|SET_NEITHER|/role_content_rows/13|UNION_OBJECT|1|A8_E_ROLE_UNION|SEMANTIC
  C01 E(SET_NEITHER,0,0,NONE,[])
M13|REPLACE|/source_digest_set/rows/0/path|FIELD|1|A8_E_SOURCE_PATH|SEMANTIC
  C01 S("renamed.go")
M14|REMOVE|/source_digest_set/rows|CONTAINER|1|A8_E_SOURCE_CLOSURE|SEMANTIC
  C01 E(ARRAY_REMOVE,0,1,NONE,[])
M15|ADD|/source_digest_set/rows|CONTAINER|1|A8_E_SOURCE_SURPLUS|SEMANTIC
  C01 E(ARRAY_INSERT,1,0,SOME(/source_digest_set/rows/0),[])
M16|REPLACE|/source_digest_set/rows/0/sha256|FIELD|1|A8_E_SOURCE_DIGEST|IDENTITY
  C01 S("0000000000000000000000000000000000000000000000000000000000000001")
M17|REPLACE|/process_profiles/0/argv/0|FIELD|1|A8_E_BUILD_ARGV|SEMANTIC
  C01 S("/usr/bin/env")
M18|REORDER|/process_profiles/0/argv|CONTAINER|1|A8_E_BUILD_ARGV|SEMANTIC
  C01 E(ARRAY_SWAP,0,0,NONE,[0,1])
M19|ADD|/environment_profiles/GO_BUILD_ENV_V2/rows|CONTAINER|1|A8_E_ENVIRONMENT|SEMANTIC
  C01 E(ARRAY_INSERT,1,0,SOME(/environment_profiles/GO_BUILD_ENV_V2/rows/0),[])
M20|ADD|/fd_profiles/PROTOCOL_FDS_V2/rows|CONTAINER|1|A8_E_FD_SET|SEMANTIC
  C01 E(ARRAY_INSERT,1,0,SOME(/fd_profiles/PROTOCOL_FDS_V2/rows/0),[])
M21|REPLACE|Q21|FIELD|1|A8_E_AMBIENT_LOOKUP|SEMANTIC
  C01 O(B_AMBIENT,SEMANTIC_ID)
M22|REPLACE|/build_recipes/0/builder_role_ordinals|CONTAINER|1|A8_E_RAW_GO_TOOL|SEMANTIC
  C01 E(ARRAY_REPLACE,0,8,NONE,[23])
M23|REPLACE|Q23|CONTAINER|1|A8_E_RAW_GO_TOOL|SEMANTIC
  C01 E(ARRAY_REPLACE,0,8,NONE,[1])
M24|REPLACE|/role_catalog/role_rows/0/entry_symbol|FIELD|1|A8_E_ENTRY_SYMBOL|SEMANTIC
  C01 S("main")
M25|REPLACE|/output_profiles/0/relative_leaf|FIELD|1|A8_E_OUTPUT_PATH|SEMANTIC
  C01 S("../escape")
M26|REPLACE|/role_catalog/role_rows/0/normalized_mode|FIELD|1|A8_E_MODE|SEMANTIC
  C01 S("0777")
M27|REPLACE|/role_content_rows/0/sha256|FIELD|1|A8_E_PAYLOAD|IDENTITY
  C01 S("0000000000000000000000000000000000000000000000000000000000000001")
M28|REMOVE|/runtime_layout/rows|CONTAINER|1|A8_E_RUNTIME_CLOSURE|SEMANTIC
  C01 E(ARRAY_REMOVE,0,1,NONE,[])
M29|ADD|/runtime_layout/rows|CONTAINER|1|A8_E_RUNTIME_SURPLUS|SEMANTIC
  C01 E(ARRAY_INSERT,1,0,SOME(/runtime_layout/rows/0),[])
M30|REPLACE|/role_content_rows/0/artifact_kind|FIELD|1|A8_E_STATIC_ELF|SEMANTIC
  C01 S("DYNAMIC_ELF")
M31|ADD|/native_outputs/0/exports|CONTAINER|1|A8_E_DSO_SYMBOL|SEMANTIC
  C01 E(ARRAY_INSERT,0,0,NONE,["forbidden_symbol"])
M32|ADD|/native_outputs/0/dt_needed|CONTAINER|1|A8_E_NOLIBC|SEMANTIC
  C01 E(ARRAY_INSERT,0,0,NONE,["libc.so.6"])
M33|REPLACE|/native_outputs/0/segments/0/flags|FIELD|1|A8_E_WX|SEMANTIC
  C01 S("RWX")
M34|ALIAS|Q34|FIELD|1|A8_E_ROOT_DISJOINTNESS|SEMANTIC
  C01 A(/root_observations/0/writable_ancestor_rows/0/backing_identity)
M35|REPLACE|/construction_checks/0/result|FIELD|1|A8_E_CONSTRUCTION_EQUALITY|SEMANTIC
  C01 S("FAIL")
M36|REMOVE|/qualification/rebuild_rows|CONTAINER|1|A8_E_REBUILD_COUNT|SEMANTIC
  C01 E(ARRAY_REMOVE,0,1,NONE,[])
M37|REPLACE|/qualification/check_rows/0/result|FIELD|1|A8_E_FIXED_POINT|SEMANTIC
  C01 S("FAIL")
M38|ADD|/capsule/construction_receipt|CONTAINER|1|A8_E_CAUSAL_CYCLE|SEMANTIC
  C01 O(B_GENERIC_A,FULL_OBJECT)
M39|ADD|/capsule/architecture_review|CONTAINER|1|A8_E_CAUSAL_CYCLE|SEMANTIC
  C01 O(B_GENERIC_B,FULL_OBJECT)
M40|ADD|/downstream/p219/runtime_receipt|CONTAINER|3|A8_E_DOWNSTREAM_INPUT|SEMANTIC
  C01 O(B_GENERIC_A,FULL_OBJECT)
  C02 O(B_GENERIC_B,FULL_OBJECT)
  C03 O(B_GENERIC_C,FULL_OBJECT)
M41|ADD|/downstream/p266/h4_receipt|CONTAINER|2|A8_E_DOWNSTREAM_INPUT|SEMANTIC
  C01 O(B_GENERIC_A,FULL_OBJECT)
  C02 O(B_GENERIC_B,FULL_OBJECT)
M42|ADD|/gate/product_receipt|CONTAINER|1|A8_E_PRODUCT_CONTAMINATION|SEMANTIC
  C01 O(B_PRODUCT,FULL_OBJECT)
M43|REPLACE|/gate/record_kind|FIELD|1|A8_E_GATE_KIND|SEMANTIC
  C01 S("A8-PRODUCT")
M44|REPLACE|/gate/record_kind|FIELD|1|A8_E_GATE_KIND|SCHEMA
  C01 S("A8-BOTH")
M45|REPLACE|Q45|FIELD|1|A8_E_REVIEW_DISJOINTNESS|SEMANTIC
  C01 S("/root/g2_a8_v7_repair_author")
M46|REPLACE|Q46|FIELD|1|A8_E_REVIEW_DISJOINTNESS|SEMANTIC
  C01 S("p343-reviewer-one")
M47|REPLACE|/publisher/publisher_agent_id|FIELD|1|A8_E_PUBLISHER_DISJOINTNESS|SEMANTIC
  C01 S("p343-reviewer-one")
M48|REPLACE|/architecture_reviews/0/p1_count|FIELD|2|A8_E_REVIEW_VERDICT|SEMANTIC
  C01 S(1)
  C02 S(2)
M49|PRECREATE|/publication/binding|FIELD|1|A8_E_NO_REPLACE|PUBLICATION
  C01 R(PRECREATE_BINDING)
M50|REPLACE|/snapshot/rows/0/sha256|FIELD|1|A8_E_STALE_EVIDENCE|IDENTITY
  C01 S("0000000000000000000000000000000000000000000000000000000000000001")
M51|REPLACE|Q51|FIELD|1|A8_E_STALE_EVIDENCE|IDENTITY
  C01 S("0000000000000000000000000000000000000000000000000000000000000001")
M52|REPLACE|Q52|FIELD|1|A8_E_STALE_EVIDENCE|IDENTITY
  C01 O(B_GENERIC_C,FULL_OBJECT)
M53|REPLACE|/runtime_layout/rows/0/sha256|FIELD|1|A8_E_STALE_EVIDENCE|IDENTITY
  C01 S("0000000000000000000000000000000000000000000000000000000000000001")
M54|TRUNCATE|/resource_profile/limits/report_bytes_max|FIELD|1|A8_E_LIMIT|SEMANTIC
  C01 L(/resource_profile/limits/report_bytes_max,TRUNCATE,0,67108864)
M55|EXCEED|/resource_profile/limits|CONTAINER|23|A8_E_LIMIT|SEMANTIC
  C01 L(/path_bytes_max,ADD,1,4096)
  C02 L(/path_rows_max,ADD,1,4096)
  C03 L(/source_files_per_role_max,ADD,1,65536)
  C04 L(/source_files_total_max,ADD,1,1048576)
  C05 L(/source_file_bytes_max,ADD,1,67108864)
  C06 L(/source_bytes_per_role_max,ADD,1,536870912)
  C07 L(/component_bytes_max,ADD,1,67108864)
  C08 L(/runtime_rows_per_role_max,ADD,1,4096)
  C09 L(/runtime_bytes_per_role_max,ADD,1,536870912)
  C10 L(/capsule_bytes_max,ADD,1,2147483648)
  C11 L(/schema_or_jcs_bytes_max,ADD,1,16777216)
  C12 L(/argv_tokens_max,ADD,1,1024)
  C13 L(/argv_token_bytes_max,ADD,1,4096)
  C14 L(/argv_aggregate_bytes_max,ADD,1,65536)
  C15 L(/environment_rows_max,ADD,1,128)
  C16 L(/environment_aggregate_bytes_max,ADD,1,32768)
  C17 L(/inherited_fds_max,ADD,1,64)
  C18 L(/processes_per_build_max,ADD,1,256)
  C19 L(/processes_per_root_max,ADD,1,1024)
  C20 L(/stdout_bytes_max,ADD,1,1048576)
  C21 L(/stderr_bytes_max,ADD,1,1048576)
  C22 L(/report_bytes_max,ADD,1,67108864)
  C23 L(/evidence_bytes_total_max,ADD,1,4294967296)
M56|ADD|/literal_path_closure/rows|CONTAINER|1|A8_E_PATH_REGISTRY|SEMANTIC
  C01 E(ARRAY_INSERT,1,0,SOME(/literal_path_closure/rows/0),[])
M57|REMOVE|/literal_path_closure/rows|CONTAINER|1|A8_E_PATH_REGISTRY|SEMANTIC
  C01 E(ARRAY_REMOVE,0,1,NONE,[])
M58|REPLACE|/object_path_profile/rows/0/segments|CONTAINER|1|A8_E_PATH_GRAMMAR|SEMANTIC
  C01 E(ARRAY_REPLACE,0,16,NONE,[{"kind":"TOKEN","value":"CALLER_PATH"}])
M59|RESTAMP|/downstream/cascade_rows/0/transform|FIELD|1|A8_E_VERSION_BRIDGE|IDENTITY
  C01 S("RESTAMP_DIGEST_ONLY")
M60|RETAIN_DOMAIN|Q60|FIELD|1|A8_E_VERSION_BRIDGE|SEMANTIC
  C01 S("A8_FIELDS_ONLY")
M61|REPLACE|/reviewed_tuple/schema_set|FIELD|1|A8_E_SCHEMA_SET_BINDING|IDENTITY
  C01 O(B_GENERIC_A,FULL_OBJECT)
M62|REPLACE|Q62|FIELD|1|A8_E_ARCH_REVIEW_SET|IDENTITY
  C01 O(B_GENERIC_B,FULL_OBJECT)
M63|REPLACE|/reviewed_tuple/source_digest_set|FIELD|1|A8_E_SOURCE_SET_BINDING|IDENTITY
  C01 O(B_GENERIC_C,FULL_OBJECT)
M64|REPLACE|Q64|FIELD|1|A8_E_CROSS_BINDING|IDENTITY
  C01 O(B_GENERIC_A,FULL_OBJECT)
M65|ALIAS|/role_content_rows/1/sha256|FIELD|1|A8_E_ROLE_IDENTITY_ALIAS|IDENTITY
  C01 A(/role_content_rows/0/sha256)
M66|PRECREATE|/publication/claim|FIELD|1|A8_E_TARGET_PREEXISTS|PUBLICATION
  C01 R(PRECREATE_CLAIM)
M67|REPLACE|/publisher/qualification|FIELD|1|A8_E_NONAUTHORITY|SEMANTIC
  C01 O(B_REPORT,FULL_OBJECT)
M68|REPLACE|/literal_path_closure/rows/0/path|FIELD|1|A8_E_P245_ABSOLUTE_PATH|SCHEMA
  C01 S("/absolute/path")
M69|REPLACE|/literal_path_closure/rows/0/path|FIELD|1|A8_E_P245_DYNAMIC_PATH|SEMANTIC
  C01 S("${CALLER}/dynamic")
M70|ALIAS|/qualification/rebuild_rows/1/root_ordinal|FIELD|1|A8_E_REBUILD_ROOT|SEMANTIC
  C01 A(/qualification/rebuild_rows/0/root_ordinal)
M71|REMOVE|/resource_profile/cgroup_rows|CONTAINER|1|A8_E_KERNEL_LIMIT|SEMANTIC
  C01 E(ARRAY_REMOVE,0,1,NONE,[])
M72|REPLACE|Q72|FIELD|1|A8_E_GO_SOURCE_DRIFT|IDENTITY
  C01 S("0000000000000000000000000000000000000000000000000000000000000001")
M73|REPLACE|Q73|FIELD|1|A8_E_REVIEW_DISJOINTNESS|SEMANTIC
  C01 S("/root/g2_a8_v7_repair_author")
M74|REPLACE|/publisher/publisher_agent_id|FIELD|1|A8_E_PUBLISHER_DISJOINTNESS|SEMANTIC
  C01 S("/root/g2_a8_v7_repair_author")
M75|REPLACE|/publisher/publisher_agent_id|FIELD|1|A8_E_PUBLISHER_DISJOINTNESS|SEMANTIC
  C01 S("a8-v9-source-producer")
M76|RACE|/publication/claim|FIELD|1|A8_E_CAPSULE_CLAIM_CONFLICT|PUBLICATION
  C01 R(UNEQUAL_CLAIM_WRITERS)
M77|REPLACE|/protected_overlay/protected_row_set_id|FIELD|1|A8_E_OVERLAY_DRIFT|SEMANTIC
  C01 S("0000000000000000000000000000000000000000000000000000000000000001")
M78|ALIAS|Q78|CONTAINER|1|A8_E_ROOT_ANCESTRY|SEMANTIC
  C01 A(/root_observations/0/writable_ancestor_rows)
```

The parser rejects a missing/extra header, case, field or constructor; a case
ordinal gap; constructor/type mismatch; alias that does not resolve;
noncanonical JCS;
or a row count different from 78. The exact arithmetic is:

```text
78 + (3-1) + (3-1) + (2-1) + (2-1) + (23-1) = 106
```

Both engines receive the same sealed decoded program bytes. Results order by
mutation ordinal then subcase ordinal and are byte-identical JCS. All 106
ordered executions must reach their displayed rejection code with zero
canonical writes. M09 C02 changes the canonical role count `24` to invalid
`23`; its decoded program bytes, `program_sha256`, `subcase_id`, mutation row
ID, pointer-audit row ID, negative-fixture ID, registry ID, per-engine result
IDs and mutation-receipt-set ID are regenerated. Every enclosing fixture,
materialization, reviewed-tuple, architecture, capsule and publication
identity that consumes them is regenerated transitively; no P355-era identity
is retained. M21, M54, M55, M60, M67 and M77 must respectively reach:

```text
A8_E_AMBIENT_LOOKUP A8_E_LIMIT A8_E_LIMIT
A8_E_VERSION_BRIDGE A8_E_NONAUTHORITY A8_E_OVERLAY_DRIFT
```

Pointer, schema or operand failure instead is a failed V9 registry.

## 7. Coherent 35-schema, 419-field closure

The exact field-count vector is:

```text
01=59 02=8 03=9 04=9 05=9 06=12 07=6 08=6 09=7
10=14 11=9 12=8 13=14 14=6 15=12 16=8 17=7 18=6
19=16 20=7 21=7 22=17 23=8 24=18 25=17 26=13
27=10 28=14 29=10 30=13 31=17 32=15 33=9 34=7 35=12
```

The sum is 419. Rows 01..30 and 32..35 retain their canonical field vectors;
renamed V9/V3 schema tokens do not change their field counts. Row 31 alone
replaces 11 V1 cells with these 17 ordered V2 cells:

```text
01 /schema=token
02 /repository_identity_id=h64
03 /root_backing_identity=h64
04 /causal_path_set_id=h64
05 /walker_executable_binding_id=h64
06 /phase=enum
07 /row_count=u32
08 /rows=array
09 /protected_row_count=u32
10 /protected_row_ids=array
11 /protected_row_set_id=h64
12 /root_pre_metadata_id=h64
13 /root_post_metadata_id=h64
14 /attempt_count=u8
15 /limit_profile_id=h64
16 /result=enum
17 /observation_id=h64
```

The schema artifact is exactly
`a8-protected-overlay-observation.v2.schema.json`, with schema ID
`urn:tetra:release-schema:a8-protected-overlay-observation.v2` and domain
`tetra.roadmap.a8-protected-overlay-observation.v2`.

`A8OverlayPathV2` has domain `tetra.roadmap.a8-overlay-path.v2` and keys:

```text
segment_count:u16 path_bytes_u32:u32 path_b64url:b64url path_id:h64
```

Decoded paths are 1..4096 bytes. They have no leading slash, NUL, empty, dot
or dot-dot segment, trailing slash or segment longer than 255 bytes.

`A8OverlayEntryV2` has domain `tetra.roadmap.a8-overlay-entry.v2` and keys:

```text
schema:token ordinal:u32 path:A8OverlayPathV2 entry_kind:enum mode:u32
uid:u32 gid:u32 nlink:u64 size:u64 rdev_major:u32 rdev_minor:u32
mount_id:u64 device_major:u32 device_minor:u32 inode:u64
inode_generation:Option[u64] mtime_ns:u64 ctime_ns:u64 content_sha256:h64
symlink_target_bytes:u32 symlink_target_sha256:h64 child_count:u32
metadata_id:h64 entry_id:h64
```

`metadata_id` covers fields through `child_count`; `entry_id` additionally
covers the complete path JCS. Zero digests are 64 ASCII zeroes.

`A8ProtectedOverlayObservationV2` has the exact 17 typed keys above.
`phase` is `PRE_LOCK`, `POST_LOCK_PRE_CLAIM` or `POST_CLAIM`; `attempt_count`
is 1..4. Rows contain the root first and then raw-byte path order.
`protected_row_ids` exclude only exact causal paths. Counts equal array
lengths. Result is `DIAGNOSTIC_NONCAUSAL_OVERLAY_OBSERVED`.

P20 emits only this V2 object. Its output/schema ordered-key symmetric
difference is zero. No V1 field, schema, filename, ID or adapter is accepted.
The field fixture catalog has 419 wrong-type cases per engine and includes all
17 row-31 fields.


## 8. Noncausal overlay and confined publisher write set

### 8.1 Weighted selection

The project weights remain exactly `25/20/12/10/9/7/7/4/4/2` for
correctness, security, v1 semantics, ownership, bounded failure, ABI,
evidence, performance, maintenance and implementation cost.

```text
option                                  C S V O B A E P M I total
advisory_repository_lock                2 1 4 2 2 3 2 5 3 5   233
host_fs_freeze_or_privileged_snapshot   5 4 4 1 4 3 4 1 1 1   358
noncausal_overlay_confined_write_set    5 5 5 5 5 5 5 4 5 4   494
```

`NONCAUSAL_OVERLAY_PLUS_CONFINED_WRITE_SET_V1` is selected. Advisory locks
cannot stop existing or uncooperative writers. A host-wide freeze or
privileged snapshot is intrusive, target-dependent and mutates the user's
execution environment. G1-A8-13 already freezes unrelated overlay as
noncausal, so a concurrent user edit is diagnostic rather than an authority
change.

Pre/post `protected_row_set_id` equality is removed from every architecture,
publication, binding and claim predicate. Overlay observations remain complete
descriptor-rooted diagnostic receipts. Drift records
`EXTERNAL_NONCAUSAL_DRIFT_OBSERVED`; it cannot reject or revoke a claim.

M77 remains a negative self-consistency test: changing an observation's set ID
without changing its protected rows returns `A8_E_OVERLAY_DRIFT`. It does not
make equality between two different observations causal.

### 8.2 Publisher capabilities, targets and confinement

The publisher remains process P23 and binds derived role 24 on this changed
surface:

```text
process=P23
executable=/tetra/authoring/bin/publish-a8-authoring-binding-v3
environment=EMPTY_ENV_V2
cwd=STORE_CAPABILITY_ROOT
deadline_ms=120000
owner=A8_V9_PUBLISHER
controller=A8_CONTROLLER_V9
```

`PUBLISH_FDS_V4` is exact:

```text
3 IN REG ACCEPTED_BINDING O_RDONLY F_SEAL_WRITE CONTROLLER
4 IN REG CLAIM O_RDONLY F_SEAL_WRITE CONTROLLER
5 IN DIR BINDING_PARENT O_RDONLY|O_DIRECTORY|O_CLOEXEC NO_SEAL CONTROLLER
6 IN DIR CLAIM_PARENT O_RDONLY|O_DIRECTORY|O_CLOEXEC NO_SEAL CONTROLLER
7 IN REG OVERLAY_BEFORE_DIAGNOSTIC O_RDONLY F_SEAL_WRITE CONTROLLER
8 IN REG OVERLAY_AFTER_DIAGNOSTIC O_RDONLY F_SEAL_WRITE CONTROLLER
9 OUT REG PUBLICATION_REPORT O_WRONLY F_SEAL_WRITE_AFTER_CLOSE CONTROLLER
10 INOUT REG CAPSULE_LOCK O_RDWR F_SEAL_GROW|F_SEAL_SHRINK CONTROLLER
11 IN REG CONFINEMENT_PROFILE O_RDONLY F_SEAL_WRITE CONTROLLER
12 IN DIR PROC_SELF_FD O_RDONLY|O_DIRECTORY|O_CLOEXEC NO_SEAL CONTROLLER
```

FDs 3 through 12 are all occupied exactly and every other nonstandard FD is
closed before `execveat`. No repository-root write descriptor, arbitrary
destination FD, cwd path or caller path is inherited. The exact argv is:

```text
[/tetra/authoring/bin/publish-a8-authoring-binding-v3,
 --binding-fd,3,--claim-fd,4,--binding-parent-dirfd,5,
 --claim-parent-dirfd,6,--overlay-before-fd,7,--overlay-after-fd,8,
 --result-fd,9,--lock-fd,10,--confinement-profile-fd,11,
 --proc-self-fd,12]
```

The two `*-parent-dirfd` arguments mean both descriptor-relative namespace
authority and durability authority for the same parent. They never denote a
path to reopen. The controller obtains each descriptor through `openat2` with
the no-follow resolution policy below, verifies `O_DIRECTORY`, rejects write
access and surplus rights, and clears `FD_CLOEXEC` only while constructing the
closed inherited FD table. The publisher uses the inherited descriptor
directly for `openat`, `linkat`, `statx` and parent `fsync`; it cannot replace
it from a caller path or ambient lookup.

The controller that calls `execveat` for process 23 opens
`/proc/self/fd` itself with `O_RDONLY|O_DIRECTORY|O_CLOEXEC`, places it at FD
12 and closes the original descriptor. It records `getpid()`, requires
`readlink("/proc/self")` to equal the same decimal PID, requires
`fstatfs(12).f_type=PROC_SUPER_MAGIC=0x00009fa0`, and obtains a no-follow
`statx` identity for FD 12 and for `/proc/<decimal-pid>/fd`. The stable tuples
`(stx_dev_major,stx_dev_minor,stx_mnt_id,stx_ino,stx_mode)` must match; the
volatile directory size and link count are diagnostic only. It enumerates FD
12 and proves the inherited set is exactly 3..12, clears `FD_CLOEXEC` only on
those ten descriptors, uses `capset` only to clear permitted, effective and
inheritable sets, requires the ambient set to be empty, and then calls
`execveat` without fork or PID change. No capability is added or raised.

Before Landlock or seccomp installation, the publisher requires
`getpid()` to equal the controller PID, repeats `fstatfs(12)` and the stable
no-follow `statx` identity, rewinds and enumerates FD 12, and again requires
exactly FDs 3..12 with no surplus. It also requires permitted, effective,
inheritable and ambient capability sets all to be empty. Missing FD 12, a
non-procfs mount, wrong PID, changed stable identity, wrong flags, an extra FD,
an omitted FD or a nonempty capability set returns `A8_E_FD_SET` before
`openat`, `linkat` or any canonical write. This is a descriptor-transit
continuity proof, not pathname authority.

`A8PublisherDescriptorCapabilityV1` has domain
`tetra.roadmap.a8-publisher-descriptor-capability.v1` and keys:

```text
schema:token ordinal:u8 fd:u8 target_class:enum parent_path_profile_id:h64
parent_pre_identity_id:h64 parent_post_identity_id:h64 open_flags:token
landlock_rule_id:h64 seccomp_rule_id:h64 retained:bool sealed:bool
capability_id:h64
```

Required values are `retained=true` and `sealed=false`; a directory descriptor
has no memfd seal vocabulary. Pre/post identities are equal. The three literal
capability rows are:

```text
D01 fd=5 target=BINDING_PAYLOAD parent=accepted-binding-payloads
  open_flags=O_RDONLY|O_DIRECTORY|O_CLOEXEC retained=true sealed=false
D02 fd=6 target=CAPSULE_CLAIM parent=capsule-claims
  open_flags=O_RDONLY|O_DIRECTORY|O_CLOEXEC retained=true sealed=false
D03 fd=12 target=PROC_SELF_FD_TRANSIT parent=/proc/self/fd
  open_flags=O_RDONLY|O_DIRECTORY|O_CLOEXEC retained=true sealed=false
```

Each parent is opened by the controller with `openat2`, no-follow,
`O_RDONLY|O_DIRECTORY|O_CLOEXEC`, and
`RESOLVE_BENEATH|RESOLVE_NO_SYMLINKS|RESOLVE_NO_MAGICLINKS`. D01 and D02 are
separate retained descriptors even if a store implementation places their
parents on one backing filesystem. An `O_PATH` descriptor, a reopened parent,
or a descriptor for which focused `fsync(fd)` does not return zero rejects as
`A8_E_FD_SET` before publisher dispatch.

D03 binds the fixed procfs magic, stable pre/post-exec identity, controller
PID, publisher PID, exact FD table and `PUBLISH_FDS_V4` profile through its
path-profile, Landlock-rule, seccomp-rule and capability IDs. It is not a
destination, write, repository or host credential capability. The credential
profile has empty permitted, effective, inheritable and ambient capability
sets, including no `CAP_DAC_READ_SEARCH`; a missing or surplus capability
rejects before dispatch. Raw `AT_EMPTY_PATH` behavior is not relied upon:
the mandatory cBPF vector below rejects flag `0x00001000` before its syscall
can dispatch.

`A8PublisherWriteTargetV1` has domain
`tetra.roadmap.a8-publisher-write-target.v1` and keys:

```text
schema:token ordinal:u8 target_class:enum capability_id:h64 parent_fd:u8
leaf_grammar:enum leaf_bytes_b64url:b64url payload_binding:TypedArtifactBindingV2
install_primitive:enum collision_policy:enum mode:mode target_id:h64
```

The exact target rows are:

```text
T01 BINDING_PAYLOAD D01 fd=5 leaf=lowerhex64(binding_id)+".jcs"
  payload=accepted_binding install=LINKAT_PROC_SELF_FD_FOLLOW_FIRST_INSTALL
  collision=FAIL_NO_TARGET_MUTATION mode=0444
T02 CAPSULE_CLAIM D02 fd=6 leaf=lowerhex64(capsule_id)+".jcs"
  payload=accepted_claim install=LINKAT_PROC_SELF_FD_FOLLOW_FIRST_INSTALL
  collision=FAIL_NO_TARGET_MUTATION mode=0444
```

The leaf grammar is compiled into the accepted executable. Input IDs must
replay from FDs 3 and 4. A caller string, slash, dot segment, uppercase hex,
alternate suffix or unequal ID returns `A8_E_PUBLISH_TARGET` before a write.
The source leaf is the executable constant raw-ASCII `13`; it is relative to
FD 12 and is never accepted from a caller, request, environment or cwd.

`A8PublisherConfinementProfileV1` has domain
`tetra.roadmap.a8-publisher-confinement-profile.v1` and keys:

```text
schema:token profile:enum executable_binding_id:h64 source_receipt_id:h64
build_receipt_id:h64 runtime_receipt_id:h64 capability_count:u8
capability_ids:Array[h64,3,3] target_count:u8 target_ids:Array[h64,2,2]
landlock_abi:u8 landlock_ruleset_id:h64 seccomp_bpf_sha256:h64
allowed_syscall_count:u8 allowed_syscalls:Array[token,14,14]
network_policy:enum dynamic_leaf_count:u8 widening_syscall_count:u8
result:enum profile_id:h64
```

Required values are:

```text
profile=NONCAUSAL_OVERLAY_PLUS_CONFINED_WRITE_SET_V1
capability_count=3 target_count=2 landlock_abi=6
seccomp_bpf_sha256=ba3a14ed5a4be81c6223a5e61d892be69a78a1f31fc82fbb790dcbd7e5d23083
network_policy=NO_NETWORK_NAMESPACE
dynamic_leaf_count=0 widening_syscall_count=0 result=CONFINED
```

The profile consumes D01, D02 and D03 in ordinal order. Its source receipt,
build receipt, runtime receipt and executable binding each consume the exact
`PUBLISH_FDS_V4` row ID, fixed procfd-transit source literal, 65-instruction
BPF request, empty credential-profile ID, and the publisher launch invariant:
`umask(0000)` occurs after FD/PID/procfs continuity validation and before
Landlock, seccomp installation and request dispatch. The process 23 row ID,
role 24 source digest set, build receipt, executable binding, confinement
profile and every descendant identity are recomputed over these values. A
digest-only restamp or a source/build receipt that omits any value is
`A8_E_VERSION_BRIDGE`.

Allowed syscalls are exactly, in raw-ASCII order:

```text
close exit_group fcntl fstat fsync getpid linkat lseek
mmap munmap openat pread64 statx write
```

Linux ABI selection is not ambient. The profile is valid only for
`linux/x86_64`, little-endian `struct seccomp_data`, with
`AUDIT_ARCH_X86_64=0xc000003e`. Its literal syscall-number table is:

```text
01 close=3
02 exit_group=231
03 fcntl=72
04 fstat=5
05 fsync=74
06 getpid=39
07 linkat=265
08 lseek=8
09 mmap=9
10 munmap=11
11 openat=257
12 pread64=17
13 statx=332
14 write=1
```

No host header, libc, `uname`, syscall database or compiler target lookup may
change those values. A non-x86-64 build or observation returns
`A8_E_CONFINEMENT_ABI` before program construction.

Validation order is exact and fail-closed. Decode and raw-ASCII `token` schema
validation precede domain membership, count, uniqueness and displayed-order
validation; identity replay follows only after the entire array passes. A
schema failure returns `A8_E_SCHEMA`; any domain, membership, count, duplicate
or order mismatch returns `A8_E_DOMAIN`. Syscall-number lookup, BPF
construction and syscall dispatch occur only after all three stages succeed.
Every earlier failure performs zero lookup, dispatch and canonical writes.

`A8PublisherCBPFGeneratorV1` is the exact generator ABI. Its request has the
ordered keys:

```text
schema audit_arch seccomp_data_layout syscall_number_rows
argument_filter_rows instruction_encoding expected_instruction_count
expected_program_bytes expected_program_sha256
```

The request is strict JCS. `seccomp_data_layout` is exactly
`nr@0:u32,arch@4:u32,args@16:[u64;6]`; each argument is serialized by the
kernel in native little-endian order. `instruction_encoding` is exactly
`SOCK_FILTER_LE_V1`: every instruction is eight bytes
`u16le(code),u8(jt),u8(jf),u32le(k)`. Codes are
`LD_W_ABS=0x0020`, `JEQ_K=0x0015` and `RET_K=0x0006`; actions are
`KILL_PROCESS=0x80000000` and `ALLOW=0x7fff0000`. Conditional offsets are
unsigned forward instruction counts relative to the instruction after the
branch. Backward, out-of-range or nonminimal jumps reject.

The argument-filter construction is exact:

```text
linkat arg0=olddirfd 12; arg2=newdirfd in {5,6}
linkat arg4=AT_SYMLINK_FOLLOW=0x00000400
openat arg0=dirfd in {5,6}; arg2=0x00490002; arg3=0444=0x00000124
statx target arg0=dirfd in {5,6}; arg2=0x00000100
statx tmpfd arg0=13; arg2=0x00001100
statx arg3=STATX_BASIC_STATS|STATX_MNT_ID=0x000017ff
```

`openat` flags `0x00490002` mean exactly
`O_TMPFILE|O_RDWR|O_CLOEXEC`. Target `statx` uses
`AT_SYMLINK_NOFOLLOW`; tmpfd `statx` uses
`AT_EMPTY_PATH|AT_SYMLINK_NOFOLLOW`. Every tested scalar first requires its
upper 32 bits to be zero and then compares its lower 32 bits. Other allowed
syscalls have no scalar argument predicate in V1. Unknown syscall numbers,
wrong architecture, high-half aliases, `linkat` flag `AT_EMPTY_PATH`, and any
failed predicate return `KILL_PROCESS`. Landlock and the closed inherited
descriptor table remain independent mandatory controls; cBPF never claims to
inspect pointer bytes.

The complete resolved 65-instruction program is:

```text
00|0020|00|00|00000004
01|0015|01|00|c000003e
02|0006|00|00|80000000
03|0020|00|00|00000000
04|0015|3b|00|00000003
05|0015|3a|00|000000e7
06|0015|39|00|00000048
07|0015|38|00|00000005
08|0015|37|00|0000004a
09|0015|36|00|00000027
10|0015|08|00|00000109
11|0015|34|00|00000008
12|0015|33|00|00000009
13|0015|32|00|0000000b
14|0015|11|00|00000101
15|0015|30|00|00000011
16|0015|1c|00|0000014c
17|0015|2e|00|00000001
18|0006|00|00|80000000
19|0020|00|00|00000014
20|0015|00|2a|00000000
21|0020|00|00|00000010
22|0015|00|28|0000000c
23|0020|00|00|00000024
24|0015|00|26|00000000
25|0020|00|00|00000020
26|0015|01|00|00000005
27|0015|00|23|00000006
28|0020|00|00|00000034
29|0015|00|21|00000000
30|0020|00|00|00000030
31|0015|20|1f|00000400
32|0020|00|00|00000014
33|0015|00|1d|00000000
34|0020|00|00|00000010
35|0015|01|00|00000005
36|0015|00|1a|00000006
37|0020|00|00|00000024
38|0015|00|18|00000000
39|0020|00|00|00000020
40|0015|00|16|00490002
41|0020|00|00|0000002c
42|0015|00|14|00000000
43|0020|00|00|00000028
44|0015|13|12|00000124
45|0020|00|00|00000014
46|0015|00|10|00000000
47|0020|00|00|00000010
48|0015|06|00|00000005
49|0015|05|00|00000006
50|0015|00|0c|0000000d
51|0020|00|00|00000024
52|0015|00|0a|00000000
53|0020|00|00|00000020
54|0015|04|08|00001100
55|0020|00|00|00000024
56|0015|00|06|00000000
57|0020|00|00|00000020
58|0015|00|04|00000100
59|0020|00|00|0000002c
60|0015|00|02|00000000
61|0020|00|00|00000028
62|0015|01|00|000017ff
63|0006|00|00|80000000
64|0006|00|00|7fff0000
```

The instruction rows serialize to exactly 520 bytes. Their literal hex bytes
are:

```text
2000000004000000150001003e0000c00600000000000080200000000000000015003b000300000015003a00e7000000
15003900480000001500380005000000150037004a000000150036002700000015000800090100001500340008000000
1500330009000000150032000b0000001500110001010000150030001100000015001c004c01000015002e0001000000
060000000000008020000000140000001500002a000000002000000010000000150000280c0000002000000024000000
150000260000000020000000200000001500010005000000150000230600000020000000340000001500002100000000
20000000300000001500201f0004000020000000140000001500001d0000000020000000100000001500010005000000
1500001a060000002000000024000000150000180000000020000000200000001500001602004900200000002c000000
150000140000000020000000280000001500131224010000200000001400000015000010000000002000000010000000
150006000500000015000500060000001500000c0d00000020000000240000001500000a000000002000000020000000
15000408001100002000000024000000150000060000000020000000200000001500000400010000200000002c000000
1500000200000000200000002800000015000100ff1700000600000000000080060000000000ff7f
```

The exact SHA-256 is
`ba3a14ed5a4be81c6223a5e61d892be69a78a1f31fc82fbb790dcbd7e5d23083`.
The Go generator in literal source row 079 and Python generator in row 080
must independently parse the request and reproduce the same rows, bytes and
digest without sharing generated tables or generated source. Their future
receipts bind source digests, request JCS, 65 rows, 520 bytes and the digest.

Role 24 embeds the expected bytes and digest. Before request decoding or any
publish operation, it performs the FD/PID/procfs continuity proof, reads FD
11, validates the strict profile object, reconstructs its declared program
bytes, requires byte equality and recomputes the digest. Any length, byte or
digest mismatch returns
`A8_E_CONFINEMENT_DIGEST` through FD 9 and then exits with zero syscall-number
lookup continuation, request dispatch and canonical writes. Only exact
equality permits the launcher to call `umask(0000)`. The returned prior umask
is recorded only in the diagnostic probe receipt and enters no authority ID or
acceptance predicate. The fixed value `0000` and order are identity-bearing:
continuity proof, profile/BPF equality, `umask(0000)`, Landlock restriction,
`PR_SET_NO_NEW_PRIVS`, seccomp installation, request dispatch. Any reordering,
omission, second umask call or nonzero fixed value is `A8_E_MODE` before a
target write. No `chmod` or `fchmod` fallback exists.

Landlock grants only read access to FDs 3, 4, 7, 8 and 11, lock access to FD
10, `READ_DIR|REFER` transit beneath D03, and
`WRITE_FILE|MAKE_REG|REFER` beneath D01/D02. Seccomp still permits `openat`
only as an unnamed `O_TMPFILE` beneath FDs 5 or 6 and permits `linkat` only
from FD 12 leaf `13` to destination FD 5 or 6 with
`AT_SYMLINK_FOLLOW`. It forbids
`openat2`, `renameat`, `renameat2`, `unlinkat`, `truncate`, `ftruncate`,
`chmod`, `fchmod`, `mount`, `pivot_root`, `unshare`, `clone3`, `io_uring_setup`
and every network syscall. Neither layer can widen after entry.

### 8.3 Exact syscall/write-set receipt

`A8PublisherSyscallRowV1` has domain
`tetra.roadmap.a8-publisher-syscall-row.v1` and keys:

```text
schema:token ordinal:u16 target_ordinal:u8 syscall:enum dirfd:u8 fd:u8
path_bytes_b64url:b64url flags:token requested_bytes:u64 returned_i64:u64
payload_offset:u64 payload_sha256:h64 pre_identity_id:h64
post_identity_id:h64 result:enum row_id:h64
```

For target `parent_fd`, steps 1 and 9 use `dirfd=parent_fd,fd=0`; step 2
uses `dirfd=parent_fd,fd=13`; steps 3..7 and 11 use
`dirfd=parent_fd,fd=13`; step 8 uses `dirfd=12,fd=parent_fd`; and step 10
uses `dirfd=parent_fd,fd=parent_fd`. FD zero means not applicable only in
the two displayed namespace-stat rows. Step 7 binds the empty path and flags
`AT_EMPTY_PATH|AT_SYMLINK_NOFOLLOW`; step 8 binds path bytes raw-ASCII `13`
and `AT_SYMLINK_FOLLOW`. No row can encode `AT_EMPTY_PATH` for `linkat`.

For each target, the successful operation program is exact:

```text
01 statx(parent_fd,leaf,AT_SYMLINK_NOFOLLOW) -> ENOENT
02 openat(parent_fd,".",O_TMPFILE|O_RDWR|O_CLOEXEC,0444) -> fd 13
03 write_all(13,payload_bytes) -> exact payload length
04 fsync(13) -> 0
05 lseek(13,0,SEEK_SET) -> 0
06 pread_all(13) -> byte-identical payload
07 statx(13,"",AT_EMPTY_PATH|AT_SYMLINK_NOFOLLOW) -> temporary identity
08 linkat(12,"13",parent_fd,leaf,AT_SYMLINK_FOLLOW) -> 0
09 statx(parent_fd,leaf,AT_SYMLINK_NOFOLLOW) -> exact final identity
10 fsync(parent_fd) -> 0
11 close(13) -> 0
```

`write_all` and `pread_all` expand into ordered syscall rows for every partial
positive return. A zero or negative return is failure. Aggregate rows are at
most 16384 per target, bytes at most 67108864 per target, and total deadline
is 120000 ms. Every expanded row binds exact offset, return, digest and target
ID. Because FDs 3..12 are already occupied, `openat` must return FD 13; any
other return is closed and returns `A8_E_FD_SET` before link. FD 13 is closed
after each target before the next `openat`, so both targets independently use
13. `linkat` is the no-replace first-install commit: an existing leaf returns
`EEXIST` and creates no target mutation. The unnamed temporary inode is closed
on every failure. No named pre-publication file, rename or cleanup pathname
exists.

`READ_ONLY_FIRST_INSTALL_VERIFIED` is the exact truthful installed-file
property. It requires all eleven rows, payload readback bytes and SHA-256 equal
to the input binding, temporary and final `(stx_dev_major,stx_dev_minor,
stx_mnt_id,stx_ino,stx_size,stx_mode)` identity equality, temporary mode
`0444` and link count zero, final mode `0444` and link count one, successful
no-replace procfd `linkat`, and successful `fsync(parent_fd)`. The binding and
claim parents each have their own required step-10 fsync. A mismatch returns
`A8_E_FIRST_INSTALL` and
cannot produce an accepted binding or claim. This property does not claim the
filesystem, inode or pathname is immutable; later mutation by a separately
authorized actor is outside this publisher authority and invalidates any
fresh observation that detects unequal bytes or identity.

`A8PublisherWriteSetReceiptV1` has domain
`tetra.roadmap.a8-publisher-write-set-receipt.v1` and keys:

```text
schema:token publisher_executable_binding:TypedArtifactBindingV2
publisher_source_receipt:TypedArtifactBindingV2
publisher_build_receipt:TypedArtifactBindingV2
confinement_profile:A8PublisherConfinementProfileV1
capability_count:u8 capabilities:Array[A8PublisherDescriptorCapabilityV1,3,3]
target_count:u8 targets:Array[A8PublisherWriteTargetV1,2,2]
syscall_row_count:u32 syscall_rows:Array[A8PublisherSyscallRowV1,22,32768]
outside_write_count:u32 overwrite_count:u32 delete_count:u32 chmod_count:u32
truncate_count:u32 recursive_operation_count:u32 source_replay_receipt_id:h64
write_set_replay_receipt_id:h64 result:enum receipt_id:h64
```

All six prohibited-operation counts are zero. Both targets report
`READ_ONLY_FIRST_INSTALL_VERIFIED`. Result is
`EXACT_CONFINED_FIRST_INSTALL_WRITE_SET`. A source-disjoint replayer consumes
the executable/source/build receipts, FD12 continuity proof, fixed umask/order,
policy BPF, capabilities, targets, syscall trace and final files; it
reconstructs the same receipt ID. `source_replay_receipt_id` consumes the
complete continuity proof and launch invariant, not only their digests.

`A8PublisherReceiptV2` replaces `overlay_before` and `overlay_after` authority
with these exact keys in the same positions:

```text
overlay_before_diagnostic:TypedArtifactBindingV2
overlay_after_diagnostic:TypedArtifactBindingV2
publisher_write_set_receipt:A8PublisherWriteSetReceiptV1
```

Its complete ordered key vector is:

```text
schema publisher_identity reviewed_tuple architecture_binding capsule
qualification instance_review_set causal_source_snapshot
disjointness_receipt overlay_before_diagnostic overlay_after_diagnostic
publisher_write_set_receipt claim transaction_receipt result
publisher_receipt_id
```

Publisher identity is V2, reviewed tuple is V9 and all bindings are the active
V9 family. Accepted binding V3 and claim V2 consume the write-set receipt ID,
the exact two target IDs, accepted source tuple and recomputed enclosing IDs.
They do not consume overlay equality.

### 8.4 Concurrent-writer and crash invariants

The injection schedule is exact:

```text
01 P20 emits PRE_LOCK diagnostic observation
02 external actor opens an untracked noncausal leaf
03 P23 proves launch continuity and enters Landlock/seccomp with D01..D03
04 external actor writes and fsyncs the untracked leaf
05 P23 first-installs T01 and T02 only
06 P20 emits POST_CLAIM diagnostic observation
07 replayer proves external leaf absent from target and syscall sets
08 claim remains valid and drift result is EXTERNAL_NONCAUSAL_DRIFT_OBSERVED
```

The external leaf is never opened, overwritten, deleted, chmodded, truncated
or included in the publisher write set. A target collision yields a typed
failure or exact equal replay. The exact nine crash cuts are:

```text
01 PRE_BINDING_WRITE DISCARD_PRIVATE 0 N N N N NONE NONE ABSENT
02 BINDING_WRITE_PARTIAL DISCARD_PRIVATE 0 N N N N NONE NONE ABSENT
03 BINDING_FILE_FSYNC REPLAY_BINDING 0 Y N N N NONE NONE RESUME
04 BINDING_LINKAT REPLAY_ORPHAN 1 Y N N N NONE NONE RESUME
05 BINDING_PARENT_FSYNC REPLAY_PAYLOAD 1 Y Y N N VERIFIED NONE RESUME
06 CLAIM_WRITE_PARTIAL DISCARD_CLAIM 1 Y Y N N VERIFIED NONE RESUME
07 CLAIM_FILE_FSYNC REPLAY_CLAIM 1 Y Y Y N VERIFIED NONE RESUME
08 CLAIM_LINKAT FSYNC_OR_EQUAL_REPLAY 2 Y Y Y N VERIFIED NONE RESUME
09 CLAIM_PARENT_FSYNC RETURN_DURABLE 2 Y Y Y Y VERIFIED VERIFIED DURABLE
```

`Y/N` mean `FSYNC_VERIFIED/FSYNC_NOT_REACHED`. `VERIFIED/NONE` mean
`READ_ONLY_FIRST_INSTALL_VERIFIED/FIRST_INSTALL_NOT_REACHED`.
`ABSENT/RESUME/DURABLE` mean `NO_AUTHORITY`, `RECOVERY_REQUIRED` and
`DURABLE_ACCEPTED_CLAIM`. Before T02, failure creates no claim. After durable
T02 plus its parent fsync, recovery returns success or exact equal replay.
Every `*_LINKAT` cut means the fixed procfd-follow primitive; no crash-recovery
branch may substitute `AT_EMPTY_PATH`, a named file, rename or chmod.

## 9. Role, process and protocol ABI

`A8AuthoringRoleCatalogV2` has domain
`tetra.roadmap.a8-authoring-role-catalog.v2` and exact ordered keys:

```text
schema architecture_decision bootstrap_count derived_count role_count
role_rows limits nonclaims role_catalog_id
```

Counts are bootstrap `13`, derived `11`, total `24`. Every row contains the
exact ordered fields:

```text
schema ordinal role plane source_kind source_set_id build_recipe_id
runtime_profile_id artifact_kind relative_path normalized_mode entry_symbol
consumer_role_ordinals limits nonclaims catalog_row_id
```

The role-content set and executable-binding set each contain exactly 24 rows,
`R01..R24` and `E01..E24`, with a one-to-one ordinal mapping. There is no
surplus executable binding and no role without one.

In this registry, `W` expands to
`.workflow/tetra-v1-roadmap-ultra-rearchitecture` before serialization. The
canonical role registry is:

```text
01 GO_DRIVER
source=HOST:01 owner=A8-H0 profile=HOST_CAPTURE
artifact=ELF_EXECUTABLE bootstrap/go/bin/go mode=0555
runtime=CAPTURED_PRIVATE_MIRROR

02 GO_COMPILE
source=HOST:02 owner=A8-H0 profile=HOST_CAPTURE
artifact=ELF_EXECUTABLE bootstrap/go/tool/compile mode=0555
runtime=CAPTURED_PRIVATE_MIRROR

03 GO_ASM
source=HOST:03 owner=A8-H0 profile=HOST_CAPTURE
artifact=ELF_EXECUTABLE bootstrap/go/tool/asm mode=0555
runtime=CAPTURED_PRIVATE_MIRROR

04 GO_PACK
source=GOROOT:cmd/pack owner=A8-H1 profile=RAW_GO_BUILD_V2
builders=01,02,03,05 verifiers=04,06
artifact=GO_STATIC_ELF bootstrap/go/tool/pack mode=0555
runtime=EMPTY_STATIC_ELF

05 GO_LINK
source=HOST:04 owner=A8-H0 profile=HOST_CAPTURE
artifact=ELF_EXECUTABLE bootstrap/go/tool/link mode=0555
runtime=CAPTURED_PRIVATE_MIRROR

06 GO_BUILDID
source=GOROOT:cmd/buildid owner=A8-H1 profile=RAW_GO_BUILD_V2
builders=01,02,03,05 verifiers=04,06
artifact=GO_STATIC_ELF bootstrap/go/tool/buildid mode=0555
runtime=EMPTY_STATIC_ELF

07 PYTHON_INTERPRETER
source=HOST:05 owner=A8-H0 profile=HOST_CAPTURE
artifact=ELF_EXECUTABLE bootstrap/python/bin/python3.14 mode=0555
runtime=CAPTURED_PRIVATE_MIRROR

08 GCC_DRIVER
source=HOST:06 owner=A8-H0 profile=HOST_CAPTURE
artifact=ELF_EXECUTABLE bootstrap/native/bin/gcc mode=0555
runtime=CAPTURED_PRIVATE_MIRROR

09 GNU_LD
source=HOST:07 owner=A8-H0 profile=HOST_CAPTURE
artifact=ELF_EXECUTABLE bootstrap/native/bin/ld mode=0555
runtime=CAPTURED_PRIVATE_MIRROR

10 CLANG_DRIVER
source=HOST:08 owner=A8-H0 profile=HOST_CAPTURE
artifact=ELF_EXECUTABLE bootstrap/oracle/bin/clang-22 mode=0555
runtime=CAPTURED_PRIVATE_MIRROR

11 LLD
source=HOST:09 owner=A8-H0 profile=HOST_CAPTURE
artifact=ELF_EXECUTABLE bootstrap/oracle/bin/ld.lld mode=0555
runtime=CAPTURED_PRIVATE_MIRROR

12 GO_CAPTURE_ENGINE
source=TOOLS:./cmd/p224-bootstrap-capture-v3 owner=A8-H1
profile=RAW_GO_BUILD_V2 builders=01,02,03,05 verifiers=04,06
artifact=GO_STATIC_ELF bin/p224-bootstrap-capture-v3 mode=0555
runtime=EMPTY_STATIC_ELF

13 CAPSULE_BUILDER
source=TOOLS:./cmd/p224-capsule-builder-v2 owner=A8-H1
profile=RAW_GO_BUILD_V2 builders=01,02,03,05 verifiers=04,06
artifact=GO_STATIC_ELF bin/p224-capsule-builder-v2 mode=0555
runtime=EMPTY_STATIC_ELF

14 PYTHON_ZIPAPP_RUNTIME
source=PY:scripts/release/v1_0/p224_python_zipapp_runtime_v1.py
owner=A8-D0 profile=PYTHON_ZIPAPP_BUILD_V2 builders=07,13
artifact=PYTHON_ZIPAPP libexec/p224-python-zipapp-runtime-v1.pyz mode=0555
runtime=CAPTURED_PYTHON_PRIVATE_MIRROR consumers=15,18

15 SOURCE_CLOSURE_CAPTURE_PYTHON
source=PY:$W/capture_authoring_source_v1.py
owner=A8-D0 profile=PYTHON_ZIPAPP_BUILD_V2 builders=07,13
artifact=PYTHON_ZIPAPP bin/capture-authoring-source-v1.pyz mode=0555
runtime=CAPTURED_PYTHON_PRIVATE_MIRROR

16 SOURCE_CLOSURE_CAPTURE_GO
source=TOOLS:./cmd/capture-roadmap-authoring-source-v1
owner=A8-D0 profile=RAW_GO_BUILD_V2 builders=01,02,03,05
verifiers=04,06 artifact=GO_STATIC_ELF
path=bin/capture-roadmap-authoring-source-v1 mode=0555
runtime=EMPTY_STATIC_ELF

17 NATIVE_HASH_ORACLE
source=TOOLS:./cmd/p224-native-hash-oracle-v1
owner=A8-D0 profile=RAW_GO_BUILD_V2 builders=01,02,03,05
verifiers=04,06 artifact=GO_STATIC_ELF
path=bin/p224-native-hash-oracle-v1 mode=0555 runtime=EMPTY_STATIC_ELF

18 PROCESS_CONTROLLER
source=PY:$W/local_set_activation_v2.py
owner=A8-D0 profile=PYTHON_ZIPAPP_BUILD_V2 builders=07,13
artifact=PYTHON_ZIPAPP bin/local-set-activation-v2.pyz mode=0555
runtime=CAPTURED_PYTHON_PRIVATE_MIRROR

19 ACTIVATION_CRITICAL_WINDOW
source=NATIVE:activation_critical_window_v2 owner=A8-D0
profile=NATIVE_DSO_BUILD_V3 builders=08,09,10,11,13
artifact=NOLIBC_DSO lib/p224/activation-critical-window-v2.so mode=0444
runtime=EMPTY_NOLIBC_DSO

20 LIVE_RUNTIME_VERIFIER
source=NATIVE:p224_live_runtime_verifier_v1 owner=A8-D0
profile=NOLIBC_STATIC_BUILD_V2 builders=08,09,10,11,13
artifact=NOLIBC_STATIC_ELF bin/p224-live-runtime-verifier-v1 mode=0555
runtime=EMPTY_STATIC_ELF

21 LIVE_RUNTIME_REPLAYER
source=TOOLS:./cmd/replay-p224-live-runtime-v1
owner=A8-D0 profile=RAW_GO_BUILD_V2 builders=01,02,03,05
verifiers=04,06 artifact=GO_STATIC_ELF
path=bin/replay-p224-live-runtime-v1 mode=0555 runtime=EMPTY_STATIC_ELF

22 MAPPING_REPLAYER
source=TOOLS:./cmd/replay-p224-live-load-v1
owner=A8-D0 profile=RAW_GO_BUILD_V2 builders=01,02,03,05
verifiers=04,06 artifact=GO_STATIC_ELF
path=bin/replay-p224-live-load-v1 mode=0555 runtime=EMPTY_STATIC_ELF

23 RESULT_HANDOFF_REPLAYER
source=TOOLS:./cmd/replay-p224-result-handoff-v1
owner=A8-D0 profile=RAW_GO_BUILD_V2 builders=01,02,03,05
verifiers=04,06 artifact=GO_STATIC_ELF
path=bin/replay-p224-result-handoff-v1 mode=0555
runtime=EMPTY_STATIC_ELF

24 BINDING_PUBLISHER
source=TOOLS:./cmd/publish-a8-authoring-binding-v3
owner=A8-D0 profile=RAW_GO_BUILD_V2 builders=01,02,03,05
verifiers=04,06 artifact=GO_STATIC_ELF
path=bin/publish-a8-authoring-binding-v3 mode=0555
runtime=EMPTY_STATIC_ELF consumers=PROCESS23
```

Roles 04 and 06 are verifiers, never builders. Raw Go builder roles are exactly
01, 02, 03 and 05. Roles 04 and 06 verify archive and empty build-ID behavior.
No Rust, Tetra product binary, product linker or product receipt is a role.

`A8CausalProcessProfileV1` has domain
`tetra.roadmap.a8-causal-process-profile.v1` and exact ordered keys:

```text
schema ordinal process_role executable_binding cwd_profile argv
environment_profile_id fd_profile_id request_schema result_schema
result_framing error_vocabulary deadline_ms producer_interface_id row_id
```

All 23 process profiles use `EMPTY_ENV_V2`. Request/result framing is
`U64BE_JCS_U64BE_PAYLOAD`; errors use a closed typed enum. Cwd resolves only
from a retained descriptor. No shell, PATH lookup, environment expansion or
caller-supplied executable path exists.

Exact argv constructors are:

```text
FD34(E)=[E,--request-fd,3,--result-fd,4]
PY34(S)=[/usr/bin/python3.14,-I,-S,S,--request-fd,3,--result-fd,4]
GIT=[/usr/bin/git,status,--porcelain=v2,-z]
OVERLAY=[E,--root-fd,3,--causal-set-fd,4,--result-fd,7]
PUBLISH=[E,--binding-fd,3,--claim-fd,4,--binding-parent-dirfd,5,
 --claim-parent-dirfd,6,--overlay-before-fd,7,--overlay-after-fd,8,
 --result-fd,9,--lock-fd,10,--confinement-profile-fd,11,
 --proc-self-fd,12]
```

The 23-row process registry is:

```text
01 RB0_PYTHON
   PY34(/tetra/authoring/libexec/validate-a8-authoring-capsule-v8.pyz)
02 RB0_GO FD34(/tetra/authoring/bin/validate-a8-authoring-capsule-v8)
03 OVERLAY_GIT GIT REPOSITORY_FD3
04 ROLE14_PY_RUNTIME
   PY34(/tetra/authoring/libexec/p224-python-zipapp-runtime-v1.pyz)
05 ROLE15_CAPTURE_PY PY34(/tetra/authoring/bin/capture-authoring-source-v1.pyz)
06 ROLE16_CAPTURE_GO FD34(/tetra/authoring/bin/capture-roadmap-authoring-source-v1)
07 ROLE17_HASH FD34(/tetra/authoring/bin/p224-native-hash-oracle-v1)
08 ROLE18_CONTROLLER PY34(/tetra/authoring/bin/local-set-activation-v2.pyz)
09 ROLE20_LIVE_VERIFY FD34(/tetra/authoring/bin/p224-live-runtime-verifier-v1)
10 ROLE21_RUNTIME_REPLAY FD34(/tetra/authoring/bin/replay-p224-live-runtime-v1)
11 ROLE22_MAPPING_REPLAY FD34(/tetra/authoring/bin/replay-p224-live-load-v1)
12 ROLE23_HANDOFF_REPLAY FD34(/tetra/authoring/bin/replay-p224-result-handoff-v1)
13 ROLE_CATALOG_GENERATOR
   FD34(/tetra/authoring/bin/generate-a8-authoring-role-catalog-v2)
14 LITERAL_PATH_REPLAYER
   FD34(/tetra/authoring/bin/replay-a8-authoring-literal-path-closure-v1)
15 RUNTIME_LAYOUT_BUILDER
   FD34(/tetra/authoring/bin/build-a8-captured-runtime-layout-v1)
16 CAPSULE_MATERIALIZER
   FD34(/tetra/authoring/bin/materialize-a8-authoring-capsule-v8)
17 CAPSULE_QUALIFIER FD34(/tetra/authoring/bin/qualify-a8-authoring-capsule-v8)
18 GO_MUTATION_ENGINE FD34(/tetra/authoring/bin/mutate-a8-authoring-capsule-v8)
19 PY_MUTATION_ENGINE
   PY34(/tetra/authoring/libexec/a8-authoring-capsule-v8-mutations.pyz)
20 OVERLAY_CAPTURE
   OVERLAY(/tetra/authoring/bin/capture-a8-protected-overlay-v2)
21 DOWNSTREAM_PROJECTOR
   FD34(/tetra/authoring/bin/project-a8-downstream-abi-family-v1)
22 DOWNSTREAM_REPLAYER
   PY34(/tetra/authoring/libexec/replay-a8-downstream-abi-family-v1.pyz)
23 BINDING_PUBLISHER role=24 binding=E24
   PUBLISH(/tetra/authoring/bin/publish-a8-authoring-binding-v3)
```

Cwd profiles are exact:

```text
SNAPSHOT_ROOT=01,02,13,14,18,19,21,22
REPOSITORY_FD3=03,20
STORE_CAPABILITY_ROOT=23
PRIVATE_ROOT=04..12,15..17
```

`STORE_CAPABILITY_ROOT` is the sole cwd token; no alternate token or alias
exists. Row 03 uses `GIT_FDS_V1`; row 23 uses exactly FDs 3..12
from `PUBLISH_FDS_V4`;
every other row uses its closed protocol FD set and may not inherit a surplus
descriptor.

Process row 23 has
`producer_interface_id=PUBLISH_PROC_SELF_FD_TRANSIT_V1`. Its row ID consumes
the exact cwd token, argv, FD profile, empty credential profile, controller/PID
continuity contract, required tmpfd 13 and fixed `umask(0000)` order. Role 24's
source set and build receipt consume that same producer-interface object and
the 65-row BPF bytes. Thus a P355 process, source or build ID cannot be reused.

The historical `v8` leaf tokens in rows 01, 02, 16..19 are literal ABI paths,
not permission to consume a V8 object. Requests bind the active V9 schema set,
fixture set, mutation V3 registry and repaired canonical contract digest.

Request/result schema pairs are exact:

```text
01..02 A8ValidatorRequestV8 -> A8ValidatorResultV8
03 A8GitStatusRequestV1 -> A8GitStatusResultV1
04 A8PythonRuntimeProbeRequestV1 -> A8PythonRuntimeProbeResultV1
05..06 A8SourceCaptureRequestV1 -> A8SourceCaptureResultV1
07 A8NativeHashRequestV1 -> A8NativeHashResultV1
08 A8ProcessControllerRequestV1 -> A8ProcessControllerResultV1
09 A8LiveVerifyRequestV1 -> A8LiveVerifyResultV1
10..12 A8ReplayRequestV1 -> A8ReplayResultV1
13 A8CatalogRequestV2 -> A8CatalogResultV2
14 A8PathReplayRequestV1 -> A8PathReplayResultV1
15 A8RuntimeLayoutRequestV1 -> A8RuntimeLayoutResultV1
16 A8MaterializeRequestV8 -> A8MaterializeResultV8
17 A8QualificationRequestV8 -> A8QualificationResultV8
18..19 A8MutationRequestV2 -> A8MutationResultV3
20 A8OverlayRequestV1 -> A8OverlayResultV1
21..22 A8DownstreamRequestV1 -> A8DownstreamResultV1
23 A8PublishRequestV2 -> A8PublisherReceiptV2
```

Historical version tokens in request/result names are closed wire names. Their
nested schema, fixture, tuple, binding, mutation and publication values are the
active V9/V3/V2 family required here; an actual V8 nested value rejects.

S20, S23 and F01 carry the complete typed protocol and process rows. Their
producer is `A8-S0`; consumers are both validators, the process controller,
materializer, qualifier, publisher and downstream replayers. A later schema
packet materializes those paths but cannot choose a different argv, FD, cwd,
environment, request, result or failure contract.

The publisher mapping is total and singular:

```text
role=24
source=TOOLS:./cmd/publish-a8-authoring-binding-v3
literal_source_binding=L090
build_recipe=RAW_GO_BUILD_V2(builders=01,02,03,05;verifiers=04,06)
output=bin/publish-a8-authoring-binding-v3
executable_binding=E24
consumer_process=23
```

The executable registry row is exactly
`E24 P23 exec=L090 build=GO_V2 out=bin/publish-a8-authoring-binding-v3`;
`GO_V2` resolves the displayed `RAW_GO_BUILD_V2` profile and no other recipe.

Role 23 remains solely `RESULT_HANDOFF_REPLAYER`; it is not aliased, renamed or
used as publisher source authority. A missing, duplicate or cross-bound link
in this five-edge mapping returns `A8_E_ROLE_UNION` before process execution.

## 10. Ownership, lifecycle and concurrency

Single ownership is exact:

- this canonical document owns architecture semantics;
- `A8-RB0` owns only two source-disjoint validator observations;
- `A8-S0` owns static schema, registry, fixture and validator execution bytes;
- a changed-surface rechecker owns only its immutable review receipt;
- `A8-S2` owns only the accepted architecture binding;
- the host controller owns roots, runtime mirrors and host observations;
- each build row owns one output, scratch root and cgroup;
- the materializer owns subjects, wrappers, component sets and capsules;
- the qualifier owns comparisons and never payload bytes;
- each instance reviewer owns only one immutable review receipt;
- the publisher owns only T01, T02 and the publication receipt; and
- downstream owners own only their versioned containing objects.

The exact causal graph has 21 nodes and 22 hard edges:

```text
rank node       hard predecessors              output
01 A8-S0        -                              V9 materialized static bytes
02 A8-RB0       A8-S0                          two validator observations
03 A8-S1        A8-RB0                         materialization evidence set
04 A8-S2        A8-S1                          V9 architecture binding
05 A8-H0        A8-S2                          roots, host and runtime layout
06 A8-H1        A8-H0                          roles 04,06,12,13
07 A8-H2        A8-H1                          capture receipts
08 A8-H3        A8-H2                          capture attestation
09 A8-Q0        A8-H3                          pre-subject attestation
10 A8-B0        A8-Q0                          bootstrap capsule
11 A8-D0        A8-B0                          22 root-bound derived outputs
12 A8-C0        A8-D0                          two V9 constructions
13 A8-C1        A8-C0                          construction equality
14 A8-Q1        A8-C1                          22 root-bound rebuilds
15 A8-Q2        A8-Q1                          fixed point and mutations
16 A8-R0        A8-Q2                          two instance reviews
17 A8-A0        A8-R0                          binding, claim, publisher receipt
18 P219-G-1     A8-A0                          P219 V5 predecessor input
19 P224-I0B     A8-A0                          P224 V5 architecture binding
20 P245-I0C     P224-I0B,P219-G-1             P245 V9 architecture binding
21 P258-I0      A8-A0,P245-I0C                P258 V4 I0 binding
```

This 21-node graph is the future materialization-to-product-binding graph. It
does not execute and produces no receipt during MIG00 static architecture
review. Its first executable edge is enabled only after the architecture
decision is active; MIG01 through MIG03 then satisfy the materialization
evidence boundary before A8-S2 may publish a product-consumable binding.

The A8 chain contributes 16 edges. Downstream adds exactly:

```text
A8-A0 -> P219-G-1
A8-A0 -> P224-I0B
P219-G-1 -> P245-I0C
P224-I0B -> P245-I0C
A8-A0 -> P258-I0
P245-I0C -> P258-I0
```

Kahn replay consumes all 21 nodes and reports zero cycle, missing-edge or
surplus-edge counts. No runtime or product receipt enters an architecture
review edge. `A8-RB0` produces no accepted binding or capsule bytes.

Within a node, ready work orders by:

```text
(rank,root_ordinal,role_ordinal,rebuild_ordinal,raw_task_id)
```

Roots may run concurrently. One scratch root and one cgroup have one writer.
A child writes immutable output, fsyncs, closes and exits; the parent waits by
pidfd and reopens read-only. Parent state release-publishes only after replay;
consumers acquire before reading. No shared writable mapping carries identity
bytes.

No broader language memory model, lock-free, wait-free, shared-memory
linearizability, hard-real-time or global filesystem transaction is claimed.
Publisher durability is limited to the exact descriptor and fsync order in
section 8.

## 11. Kernel-enforced limits and capacity

`A8AuthoringLimitsV2` is a closed embedded object. Every A8 object carries the
complete value and no caller can lower or widen one member:

```text
bootstrap_roles_exact=13
derived_roles_exact=11
authoring_roles_exact=24
literal_path_rows_exact=108
host_capture_rows_exact=21
dynamic_path_profile_rows_exact=34
capture_roots_exact=2
construction_runs_exact=2
rebuild_rows_exact=22
reviewers_exact=2
accepted_claims_per_capsule_exact=1
path_bytes_max=4096
path_rows_max=4096
source_files_per_role_max=65536
source_files_total_max=1048576
source_file_bytes_max=67108864
source_bytes_per_role_max=536870912
component_bytes_max=67108864
runtime_rows_per_role_max=4096
runtime_bytes_per_role_max=536870912
capsule_bytes_max=2147483648
schema_or_jcs_bytes_max=16777216
argv_tokens_max=1024
argv_token_bytes_max=4096
argv_aggregate_bytes_max=65536
environment_rows_max=128
environment_aggregate_bytes_max=32768
inherited_fds_max=64
processes_per_build_max=256
processes_per_root_max=1024
stdout_bytes_max=1048576
stderr_bytes_max=1048576
report_bytes_max=67108864
evidence_bytes_total_max=4294967296
capture_deadline_ms=600000
build_deadline_ms=900000
construction_deadline_ms=600000
qualification_deadline_ms=1800000
mutation_deadline_ms=1800000
review_deadline_ms=900000
publisher_deadline_ms=120000
```

`A8ResourceProfileV1` has domain
`tetra.roadmap.a8-resource-profile.v1` and exact ordered keys:

```text
schema cgroup_row_count cgroup_rows capacity_row_count capacity_rows
retry_count limits result resource_profile_id
```

It contains exactly eight cgroup rows and seven capacity rows. A row has exact
ordered keys `ordinal`, `name`, `value`, `enforcement`, `failure_code`.
The exact kernel and capacity values are:

```text
build.memory.max=4294967296
build.memory.swap.max=0
build.pids.max=256
root.memory.max=17179869184
root.memory.swap.max=0
root.pids.max=1024
pair.memory.max=34359738368
pair.pids.max=2048
build.scratch_bytes_max=8589934592
root.scratch_bytes_max=34359738368
generation.retained_bytes_max=68719476736
authority_store.bytes_max=137438953472
private_attempts_max=4
quarantine_entries_max=4
quarantine_bytes_max=4294967296
```

The controller creates cgroup-v2 children before exec and reads back effective
`memory.max`, `memory.swap.max` and `pids.max`. Deadlines use timerfd and pidfd
termination/reaping. Scratch uses controller-owned project quota. Store and
generation capacity is reserved before work. Capacity failure occurs before
canonical mutation and never deletes accepted, foreign or user-owned bytes.

Every private attempt is content addressed. At most four attempts exist. A
failed attempt retains at most one GiB of diagnostics. Verified private scratch
is detached and removed through its retained descriptor. Ownership mismatch
forbids recursive deletion and records a zero-payload quarantine row.

`A8_E_LIMIT` covers an embedded limit mismatch or overflow. `A8_E_KERNEL_LIMIT`
covers absent, surplus, ineffective or violated cgroup/capacity enforcement.
M54 and all 23 M55 subcases bind the exact values above.

## 12. Exact 108-row literal path closure

`ExternalImplementationArtifactPathClosureRowV1` has domain
`tetra.v1.external-implementation-artifact-path-closure-row.v1` and exact
ordered keys:

```text
schema source_ordinal path path_state artifact_kind artifact_class
artifact_role materialization_target artifact_schema_id artifact_domain
producer_interface_id replayer_interface_id consumer_count
consumer_interface_ids first_required_phase lifecycle invalidation_class
provenance_role provenance_reference external_path_row_id
```

The row-set preimage is:

```text
SHA256(ASCII("tetra.v1.external-implementation-artifact-path-row-set.v1")
       ||U8(0)||U32BE(108)
       ||each U64BE(len(row_jcs))||row_jcs in ordinal order)
```

`ExternalImplementationArtifactPathClosureV2` has domain
`tetra.v1.external-implementation-artifact-path-closure.v2` and exact ordered
keys:

```text
schema source_role accepted_authority_reference row_count rows row_set_id
producer_interface_id replayer_interface_id result limits nonclaims
external_implementation_artifact_path_closure_id
```

Its result is `FINITE_ACCEPTED_ARCHITECTURE_PATH_CLOSURE` and row count is
exactly 108. Compact profiles expand as follows before JCS:

```text
AD kind=MARKDOWN_DECISION class=ARCHITECTURE_CATALOG target=SOURCE_TREE
SC kind=JSON_SCHEMA class=ARCHITECTURE_SCHEMA target=SOURCE_TREE
SJ kind=JSON_INSTANCE class=ARCHITECTURE_CATALOG target=SOURCE_TREE
PD kind=MARKDOWN_DECISION class=EXTERNAL_SOURCE target=EXTERNAL_BOUND_SOURCE
PR kind=MARKDOWN_REVIEW class=EXTERNAL_SOURCE target=EXTERNAL_BOUND_SOURCE
BM kind=BUILD_METADATA class=IMPLEMENTATION_SOURCE target=SOURCE_TREE
PY kind=PYTHON_SOURCE class=IMPLEMENTATION_SOURCE target=SOURCE_TREE
GO kind=GO_SOURCE class=IMPLEMENTATION_SOURCE target=SOURCE_TREE
VS kind=TEST_SOURCE class=VERIFICATION_SOURCE target=SOURCE_TREE
FX kind=JSON_INSTANCE class=VERIFICATION_SOURCE target=SOURCE_TREE
CT kind=MARKDOWN_DECISION class=CANONICAL_TARGET
CT target=CANONICAL_AUTHORITY_TARGET
```

Native `NA` kind derives only from suffix:

```text
.c=C_SOURCE .h=C_HEADER .S=ASSEMBLY_SOURCE .ld=LINKER_SCRIPT
```

AD, SC and SJ are produced by `A8-S0` and consumed by
`A8-RB0,A8-S0,A8-S1,A8-S2`. PD and PR are immutable provenance inputs to those
same stages. BM, PY, GO and NA are produced by their named source owners and
consumed by `A8-RB0,A8-S0,A8-H1,A8-D0,A8-Q1`. VS and FX are consumed by
`A8-S0,A8-S1,A8-Q2,A8-R0`. CT is produced only by the downstream transactional
migrator and replayed by `P219-G-1,P224-I0B,P245-I0C,P258-I0`.

The literal `V8` tokens in some paths and interface names are closed historical
ABI labels. They never permit a V8 nested object or old semantic identity.
`EXTERNAL_ACCEPTED_INPUT` means accepted immutable provenance, not current
architecture authority.

These schema aliases expand before serialization:

```text
Z=JSON null
SS9=tetra.roadmap.a8-authoring-schema-set.v9
RC2=tetra.roadmap.a8-authoring-role-catalog.v2
BE1=tetra.roadmap.a8-authoring-bootstrap-eligibility-set.v1
LP2=tetra.v1.external-implementation-artifact-path-closure.v2
HC1=tetra.roadmap.a8-host-capture-catalog.v1
OP1=tetra.roadmap.a8-authority-object-path-profile.v1
MR3=tetra.roadmap.a8-mutation-case-registry.v3
RP1=tetra.roadmap.a8-resource-profile.v1
PF3=tetra.roadmap.a8-positive-fixture-set.v3
NF3=tetra.roadmap.a8-negative-fixture-catalog.v3
```

The row grammar is `ordinal|path_state|profile|schema_alias`, followed by one
`P=` path fragment and zero or more `P+=` fragments. Fragments concatenate
with zero inserted bytes. Whitespace outside the fragment value is not data.
Alias expansion is exact:

```text
W=.workflow/tetra-v1-roadmap-ultra-rearchitecture
C=docs/contracts/release
TC=tools/cmd
TN=tools/native
S=scripts/release/v1_0
```

The complete registry is:

```text
001|NEW_STATIC|AD|Z
  P=docs/architecture/roadmap_authoring_toolchain_capsule_v1.md
002|NEW_STATIC|SC|Z
  P=$C/a8-authoring-common.v2.schema.json
003|NEW_STATIC|SC|Z
  P=$C/a8-authoring-schema-set.v9.schema.json
004|NEW_STATIC|SC|Z
  P=$C/a8-authoring-role-catalog.v2.schema.json
005|NEW_STATIC|SC|Z
  P=$C/a8-authoring-bootstrap-eligibility.v1.schema.json
006|NEW_STATIC|SC|Z
  P=$C/a8-authoring-review-bootstrap.v1.schema.json
007|NEW_STATIC|SC|Z
  P=$C/a8-authoring-literal-path-closure.v2.schema.json
008|NEW_STATIC|SC|Z
  P=$C/a8-authoring-host-capture-catalog.v1.schema.json
009|NEW_STATIC|SC|Z
  P=$C/a8-authoring-object-path-profile.v1.schema.json
010|NEW_STATIC|SC|Z
  P=$C/a8-authoring-source-digest-set.v2.schema.json
011|NEW_STATIC|SC|Z
  P=$C/a8-authoring-reviewed-tuple.v9.schema.json
012|NEW_STATIC|SC|Z
  P=$C/a8-authoring-architecture-review.v2.schema.json
013|NEW_STATIC|SC|Z
  P=$C/a8-authoring-architecture-binding.v3.schema.json
014|NEW_STATIC|SC|Z
  P=$C/authoring-toolchain-role-content-row.v2.schema.json
015|NEW_STATIC|SC|Z
  P=$C/authoring-toolchain-role-content-row-set.v2.schema.json
016|NEW_STATIC|SC|Z
  P=$C/authoring-toolchain-capsule-subject.v9.schema.json
017|NEW_STATIC|SC|Z
  P=$C/authoring-toolchain-component-wrapper.v2.schema.json
018|NEW_STATIC|SC|Z
  P=$C/authoring-toolchain-component-set.v9.schema.json
019|NEW_STATIC|SC|Z
  P=$C/authoring-toolchain-capsule.v9.schema.json
020|NEW_STATIC|SC|Z
  P=$C/a8-authoring-runtime-layout.v1.schema.json
021|NEW_STATIC|SC|Z
  P=$C/a8-authoring-role-protocols.v1.schema.json
022|NEW_STATIC|SC|Z
  P=$C/a8-authoring-go-module-closure.v2.schema.json
023|NEW_STATIC|SC|Z
  P=$C/a8-authoring-build-recipe.v2.schema.json
024|NEW_STATIC|SC|Z
  P=$C/a8-authoring-process-set.v2.schema.json
025|NEW_STATIC|SC|Z
  P=$C/a8-authoring-construction-receipt.v2.schema.json
026|NEW_STATIC|SC|Z
  P=$C/a8-authoring-derived-rebuild-row.v2.schema.json
027|NEW_STATIC|SC|Z
  P=$C/a8-authoring-fixed-point-qualification.v2.schema.json
028|NEW_STATIC|SC|Z
  P=$C/a8-authoring-instance-review.v2.schema.json
029|NEW_STATIC|SC|Z
  P=$C/accepted-a8-authoring-capsule-binding.v3.schema.json
030|NEW_STATIC|SC|Z
  P=$C/accepted-a8-capsule-claim.v2.schema.json
031|NEW_STATIC|SC|Z
  P=$C/a8-authoring-publication-transaction.v2.schema.json
032|NEW_STATIC|SC|Z
  P=$C/a8-protected-overlay-observation.v2.schema.json
033|NEW_STATIC|SC|Z
  P=$C/a8-authoring-mutation-registry.v3.schema.json
034|NEW_STATIC|SC|Z
  P=$C/a8-authoring-resource-profile.v1.schema.json
035|NEW_STATIC|SC|Z
  P=$C/a8-technical-gate-record.v3.schema.json
036|NEW_STATIC|SC|Z
  P=$C/a8-authoring-downstream-abi-family.v2.schema.json
037|NEW_STATIC|SJ|SS9
  P=$C/a8-authoring-schema-set.v9.instance.json
038|NEW_STATIC|SJ|RC2
  P=$C/a8-authoring-role-catalog.v2.instance.json
039|NEW_STATIC|SJ|BE1
  P=$C/a8-authoring-bootstrap-eligibility.v1.instance.json
040|NEW_STATIC|SJ|LP2
  P=$C/a8-authoring-literal-path-closure.v2.instance.json
041|NEW_STATIC|SJ|HC1
  P=$C/a8-authoring-host-capture-catalog.v1.instance.json
042|NEW_STATIC|SJ|OP1
  P=$C/a8-authoring-object-path-profile.v1.instance.json
043|NEW_STATIC|SJ|MR3
  P=$C/a8-authoring-mutation-registry.v3.instance.json
044|NEW_STATIC|SJ|RP1
  P=$C/a8-authoring-resource-profile.v1.instance.json
045|EXTERNAL_ACCEPTED_INPUT|PD|Z
  P=$W/decisions/
  P+=P343-a8-authoring-capsule-v9-consolidated-acceptance-repair.md
046|EXTERNAL_ACCEPTED_INPUT|PD|Z
  P=$W/decisions/P336-a8-authoring-capsule-v8-final-repair.md
047|EXTERNAL_ACCEPTED_INPUT|PR|Z
  P=$W/results/P340.md
048|EXTERNAL_ACCEPTED_INPUT|PR|Z
  P=$W/results/P341.md
049|EXTERNAL_ACCEPTED_INPUT|PD|Z
  P=$W/results/G0-A8.md
050|EXTERNAL_ACCEPTED_INPUT|PD|Z
  P=$W/results/P336.md
051|EXTERNAL_ACCEPTED_INPUT|PD|Z
  P=$W/decisions/P219-authority-contract-generation3-successor-v3.md
052|EXTERNAL_ACCEPTED_INPUT|PD|Z
  P=$W/decisions/
  P+=P224-content-addressed-authority-install-and-closeout-v1.md
053|EXTERNAL_ACCEPTED_INPUT|PD|Z
  P=$W/decisions/P245-p211-generation3-successor-blueprint.md
054|EXTERNAL_ACCEPTED_INPUT|PD|Z
  P=$W/decisions/P258-topology-proof-v2-renderer-v5-successor.md
055|EXTERNAL_ACCEPTED_INPUT|PD|Z
  P=$W/results/root-a8-current-toolchain-primary-source-audit.md
056|EXISTING_MODIFIED|BM|Z
  P=go.mod
057|EXISTING_MODIFIED|BM|Z
  P=go.sum
058|EXISTING_MODIFIED|BM|Z
  P=tools/go.mod
059|EXISTING_MODIFIED|BM|Z
  P=tools/go.sum
060|NEW_STATIC|PY|Z
  P=$S/p224_python_zipapp_runtime_v1.py
061|NEW_STATIC|PY|Z
  P=$W/capture_authoring_source_v1.py
062|NEW_STATIC|PY|Z
  P=$W/local_set_activation_v2.py
063|NEW_STATIC|GO|Z
  P=$TC/p224-bootstrap-capture-v3/main.go
064|NEW_STATIC|GO|Z
  P=$TC/p224-capsule-builder-v2/main.go
065|NEW_STATIC|GO|Z
  P=$TC/capture-roadmap-authoring-source-v1/main.go
066|NEW_STATIC|GO|Z
  P=$TC/p224-native-hash-oracle-v1/main.go
067|NEW_STATIC|GO|Z
  P=$TC/replay-p224-live-runtime-v1/main.go
068|NEW_STATIC|GO|Z
  P=$TC/replay-p224-live-load-v1/main.go
069|NEW_STATIC|GO|Z
  P=$TC/replay-p224-result-handoff-v1/main.go
070|NEW_STATIC|NA|Z
  P=$TN/activation_critical_window_v2/activation_critical_window_v2.h
071|NEW_STATIC|NA|Z
  P=$TN/activation_critical_window_v2/critical_window.c
072|NEW_STATIC|NA|Z
  P=$TN/activation_critical_window_v2/sha256.c
073|NEW_STATIC|NA|Z
  P=$TN/activation_critical_window_v2/syscall_x86_64.S
074|NEW_STATIC|NA|Z
  P=$TN/activation_critical_window_v2/linker.ld
075|NEW_STATIC|NA|Z
  P=$TN/p224_live_runtime_verifier_v1/main.c
076|NEW_STATIC|NA|Z
  P=$TN/p224_live_runtime_verifier_v1/sha256.c
077|NEW_STATIC|NA|Z
  P=$TN/p224_live_runtime_verifier_v1/syscall_x86_64.S
078|NEW_STATIC|NA|Z
  P=$TN/p224_live_runtime_verifier_v1/linker.ld
079|NEW_STATIC|GO|Z
  P=cmd/validate-a8-authoring-capsule-v8/main.go
080|NEW_STATIC|PY|Z
  P=$W/validate_a8_authoring_capsule_v8.py
081|NEW_STATIC|VS|Z
  P=cmd/validate-a8-authoring-capsule-v8/main_test.go
082|NEW_STATIC|VS|Z
  P=$W/tests/test_a8_authoring_capsule_v8.py
083|NEW_STATIC|GO|Z
  P=$TC/generate-a8-authoring-role-catalog-v2/main.go
084|NEW_STATIC|PY|Z
  P=$W/a8_authoring_literal_path_closure_v1.py
085|NEW_STATIC|GO|Z
  P=$TC/replay-a8-authoring-literal-path-closure-v1/main.go
086|NEW_STATIC|PY|Z
  P=$S/p224_bootstrap_capture_v3.py
087|NEW_STATIC|PY|Z
  P=$W/a8_authoring_two_root_controller_v2.py
088|NEW_STATIC|GO|Z
  P=$TC/materialize-a8-authoring-capsule-v8/main.go
089|NEW_STATIC|GO|Z
  P=$TC/qualify-a8-authoring-capsule-v8/main.go
090|NEW_STATIC|GO|Z
  P=$TC/publish-a8-authoring-binding-v3/main.go
091|NEW_STATIC|PY|Z
  P=$W/a8_authoring_capsule_v8_mutations.py
092|NEW_STATIC|GO|Z
  P=$TC/mutate-a8-authoring-capsule-v8/main.go
093|NEW_STATIC|GO|Z
  P=$TC/build-a8-captured-runtime-layout-v1/main.go
094|NEW_STATIC|GO|Z
  P=$TC/capture-a8-protected-overlay-v2/main.go
095|NEW_STATIC|GO|Z
  P=$TC/project-a8-downstream-abi-family-v1/main.go
096|NEW_STATIC|PY|Z
  P=$W/replay_a8_downstream_abi_family_v1.py
097|NEW_STATIC|PY|Z
  P=$W/producers/generate_activation_critical_window_abi_v2.py
098|NEW_STATIC|PY|Z
  P=$W/producers/activation_critical_window_loader_v2.py
099|NEW_STATIC|PY|Z
  P=$W/producers/observe_activation_critical_window_live_load_v1.py
100|NEW_STATIC|GO|Z
  P=$TC/replay-activation-critical-window-layout-v2/main.go
101|NEW_STATIC|GO|Z
  P=$TC/replay-activation-critical-window-load-v2/main.go
102|NEW_STATIC|GO|Z
  P=$TC/replay-p224-bootstrap-v2/main.go
103|NEW_STATIC|GO|Z
  P=$TC/replay-p224-authority-dag-v1/main.go
104|NEW_STATIC|PY|Z
  P=$W/producers/generate_p224_live_runtime_verifier_abi_v1.py
105|NEW_STATIC|FX|PF3
  P=$C/testdata/a8-authoring-v9-positive.v3.json
106|NEW_STATIC|FX|NF3
  P=$C/testdata/a8-authoring-v9-negative-catalog.v3.json
107|GENERATED_TRANSACTION_TARGET|CT|Z
  P=docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md
108|GENERATED_TRANSACTION_TARGET|CT|Z
  P=docs/release/v1_0/technical_decision_ledger.md
```

Rows are serialized in ordinal order; the set ID consumes all complete row
JCS. All paths must be relative, whitespace-exact, unique and nonempty. Every
`EXTERNAL_ACCEPTED_INPUT` is opened descriptor-relative, no-follow, and binds
its current byte count and SHA-256 in the materialized V9 row. Row 045 binds
the frozen P343 digest supplied by its author result; it is not self-embedded.
Row 050 is immutable P336 author-result evidence, not mutable ledger state.

The constructor rejects an absent external path, digest mismatch, reordered
row, duplicate path, fragment whitespace, absolute path, dynamic token or
count other than 108 before constructing a reviewed tuple.

The fixed `/proc/self/fd` kernel mount is a runtime descriptor profile in
`PUBLISH_FDS_V4`, not a repository, source, generated target or authority
object path. It therefore adds D03 but no literal-path row; this registry
remains exactly 108 rows.

## 13. Versioned identity and downstream cascade

### 13.1 Directly affected A8 objects

`A8V9VersionedFieldMapRowV1` has domain
`tetra.roadmap.a8-v9-versioned-field-map-row.v1` and keys:

```text
family:enum ordinal:u16 predecessor_key:token successor_key:token
key_transform:enum value_transform:enum row_id:h64
```

Every retained key maps at the same ordinal. The direct maps are:

```text
A8AuthoringSchemaSetV8 -> A8AuthoringSchemaSetV9 keys=8->8
  schema VERSIONED_SCHEMA_V9
  field_matrix_count REPLACE_413_WITH_419
  field_matrix_id RECOMPUTE_V9
  schema_set_id RECOMPUTE_V9
A8ReviewedSourceTupleV8 -> A8ReviewedSourceTupleV9 keys=14->14
  decision REPLACE_WITH_CANONICAL_V1
  schema_set REPLACE_WITH_V9
  literal_path_closure REPLACE_WITH_V9
  tuple_id RECOMPUTE_V9
AcceptedA8AuthoringArchitectureBindingV2
  -> AcceptedA8AuthoringArchitectureBindingV3 keys=8->8
  reviewed_tuple REPLACE_WITH_V9
  architecture_review_set FRESH_TARGETED_RECHECK
  binding_id RECOMPUTE_V3
AuthoringToolchainCapsuleSubjectV8
  -> AuthoringToolchainCapsuleSubjectV9 keys=12->12
  architecture_binding REPLACE_WITH_V3
  subject_id RECOMPUTE_V9
AuthoringToolchainComponentSetV8
  -> AuthoringToolchainComponentSetV9 keys=7->7
  subject REPLACE_WITH_V9
  component_set_id RECOMPUTE_V9
AuthoringToolchainCapsuleV8 -> AuthoringToolchainCapsuleV9 keys=6->6
  subject REPLACE_WITH_V9
  component_set REPLACE_WITH_V9
  capsule_id RECOMPUTE_V9
A8PublisherIdentityV1 -> A8PublisherIdentityV2 keys=8->9
  keys 01..07 RETAIN_EXACT
  key 08 publisher_write_set_receipt ADD_COMPLETE_V1
  key 09 publisher_identity_id RECOMPUTE_V2
AcceptedA8AuthoringCapsuleBindingV2
  -> AcceptedA8AuthoringCapsuleBindingV3 keys=14->14
  reviewed_tuple REPLACE_WITH_V9
  architecture_binding REPLACE_WITH_V3
  capsule REPLACE_WITH_V9
  publisher_identity REPLACE_WITH_V2_AND_WRITE_SET
  binding_id RECOMPUTE_V3
AcceptedA8CapsuleClaimV1 -> AcceptedA8CapsuleClaimV2 keys=10->10
  capsule_id REPLACE_WITH_V9
  binding_id REPLACE_WITH_V3
  binding_sha256 RECOMPUTE_V3_BYTES
  claim_key RECOMPUTE_V2
  claim_id RECOMPUTE_V2
A8PublicationTransactionReceiptV1
  -> A8PublicationTransactionReceiptV2 keys=13->13
  capsule_id REPLACE_WITH_V9
  binding REPLACE_WITH_V3
  claim REPLACE_WITH_V2
  crash_cut_rows REPLAY_FIRST_INSTALL_EQUIVALENT
  publication_transaction_receipt_id RECOMPUTE_V2
A8DownstreamABIFamilyV1 -> A8DownstreamABIFamilyV2 keys=12->12
  schema sets REPLACE_A8_V9_FAMILY
  cascade_rows REPLAY_V9_MAPS
  source_tuple_id REPLACE_WITH_V9
  downstream_abi_family_id RECOMPUTE_V2
```

Unprinted keys in each displayed object map same-name, same-ordinal with
`RETAIN_EXACT`. The constructor expands them from the complete bound
predecessor schema JCS and rejects a missing, surplus, reordered or changed
predecessor key. Thus these are deterministic total maps, not an open wildcard
or a dependency on a staging memo.

The active V9 key vectors are exact:

```text
A8ReviewedSourceTupleV9:
  schema decision schema_set role_catalog literal_path_closure
  host_capture_catalog object_path_profile bootstrap_eligibility_set
  source_digest_set causal_source_snapshot review_bootstrap_observation_set
  limits nonclaims tuple_id

AcceptedA8AuthoringArchitectureBindingV3:
  schema reviewed_tuple architecture_review_set bootstrap_dag_profile_id
  result limits nonclaims binding_id

AuthoringToolchainCapsuleSubjectV9:
  schema architecture_binding bootstrap_capsule pre_subject_attestation
  qualified_bootstrap_set role_count role_content_row_set
  go_module_closure_set runtime_layout_set_id limits nonclaims subject_id

AuthoringToolchainComponentSetV9:
  schema subject wrapper_count wrappers limits nonclaims component_set_id

AuthoringToolchainCapsuleV9:
  schema subject component_set limits nonclaims capsule_id

AcceptedA8AuthoringCapsuleBindingV3:
  schema reviewed_tuple architecture_binding capsule construction_receipts
  fixed_point_qualification qualified_derived_set instance_review_set
  publisher_identity disjointness_receipt causal_source_snapshot
  limits nonclaims binding_id

AcceptedA8CapsuleClaimV2:
  schema capsule_id binding_id binding_sha256 source_snapshot_id claim_key
  result limits nonclaims claim_id
```

Every tuple occurrence is full-JCS and semantic-ID equal. Architecture
binding result is `V9_ARCHITECTURE_REVIEWED`. Claim result is
`FIRST_ASSIGNMENT`. The claim-key preimage remains:

```text
SHA256(ASCII("tetra.roadmap.a8-capsule-claim-key.v1")||U8(0)
       ||raw32(capsule_id))
```

The binding path is keyed by `binding_id`; the claim path is keyed only by
`capsule_id`. Equal IDs with unequal full JCS, or equal JCS with unequal IDs,
returns `A8_E_ID_REPLAY` before publication.

`A8PublisherIdentityV2` has exact ordered keys:

```text
schema publisher_agent_id executable source_digest_set build_receipt
runtime_layout result publisher_write_set_receipt publisher_identity_id
```

The new member is the complete `A8PublisherWriteSetReceiptV1`, not a naked
digest. Accepted binding V3 consumes it through this identity. Claim V2 binds
the complete binding bytes and therefore consumes it transitively without
adding a claim key.

### 13.2 P219 and P245 maps

The exact downstream version advances are:

```text
P219_GMINUS1_V4 -> P219_GMINUS1_V5
P219_G0_BINDING_V4 -> P219_G0_BINDING_V5
AUTHORING_PROJECTION_V3 -> AUTHORING_PROJECTION_V4
P224_CONTRACT_PROJECTION_V3 -> P224_CONTRACT_PROJECTION_V4
P224_ARCH_BINDING_V4 -> P224_ARCH_BINDING_V5
P224_ACCEPTED_BINDING_V4 -> P224_ACCEPTED_BINDING_V5
P245_ARCH_BINDING_V8 -> P245_ARCH_BINDING_V9
P245_GENERATION_PROJECTION_V6 -> P245_GENERATION_PROJECTION_V7
P258_I0_BINDINGS_V3 -> P258_I0_BINDINGS_V4
P258_FINAL_BINDING_V2 -> P258_FINAL_BINDING_V3
P258_I5_FREEZE_V3 -> P258_I5_FREEZE_V4
```

P219 retains every predecessor key. Its five A8 nested values transform:

```text
a8_architecture_binding V2 -> V3 REBIND_CURRENT_BYTES
a8_capsule_binding V2 -> V3 REBIND_CURRENT_BYTES
a8_capsule_claim V1 -> V2 REBIND_CURRENT_BYTES
reviewed_source_tuple V8 -> V9 REBIND_CURRENT_BYTES
authoring_projection_binding V3 -> V4 RECOMPUTE
```

P245 maps every bound predecessor ordinal P001..P124 one-for-one to
S001..S124. The input schema JCS fixes every predecessor key before mapping.
Its seven V9 successor members are:

```text
S125 a8_architecture_binding AcceptedA8AuthoringArchitectureBindingV3
S126 a8_literal_path_closure A8ExpandedP245PathSetV2
S127 a8_host_capture_catalog A8HostCaptureCatalogV1
S128 a8_object_path_profile A8AuthorityObjectPathProfileV1
S129 a8_source_digest_set A8AuthoringSourceDigestSetV2
S130 accepted_a8_capsule_claim AcceptedA8CapsuleClaimV2
S131 authoring_projection_binding AuthoringToolchainProjectionBindingV4
```

The only predecessor-key renames remain ordinals 034 and 048 from authoring
projection V2 to V3; V9 advances their nested schema values to V4
without another key rename. Counts are `124 mapped + 7 added = 131`, with
omission, duplicate and collision counts zero.

### 13.3 P224 exact 45-key successor

P224 V5 retains this exact successor key order from V4:

```text
schema decision acceptance_review p224_accepted_architecture_binding_id
p224_contract_authority_projection combined_authority_dag_v2
combined_authority_dag_v2_replay_receipt protocol_contract
profile_registry_contract generation3_profile_contract request_response_abi
component_contract build_receipt_contract memfd_execution_profile_contract
live_load_observation_contract mapping_replay_contract
live_replay_rendezvous_contract live_runtime_verifier_contract
load_receipt_contract entry_fd_set_contract core_policy_receipt_contract
environment_profile_contract environment_receipt_contract
seccomp_profile_contract result_memfd_contract result_envelope_contract
call_payload_record_contract call_receipt_contract controller_exit_contract
result_handoff_contract primitive_result_abi primitive_failure_cause_abi
limit_profile bootstrap_capsule_contract authoring_capsule_v9_contract
derived_content_identity_contract derived_rebuild_receipt_contract
fixed_point_qualification_contract h4_evidence_package_contract
source_digest_set historical_qualification_evidence nonclaims
accepted_a8_capsule_binding accepted_a8_capsule_claim
authoring_projection_binding
```

The V4 key `authoring_capsule_v8_contract` semantically renames at ordinal 35
to `authoring_capsule_v9_contract`. All other keys retain ordinal and name.
The three final nested values advance to binding V3, claim V2 and projection
V4. Mapping counts are predecessor 45, mapped 45, successor 45, renamed 1,
added 0, omitted 0 and collisions 0.

### 13.4 P258 exact V4/V3/V4 maps

P258 I0 V4 has the same exact 15-key order:

```text
schema stable_design_binding p219_g0_binding p224_architecture_binding
p245_architecture_binding a8_architecture_binding a8_capsule_binding
a8_capsule_claim reviewed_source_tuple cross_check_count cross_checks
result limits nonclaims combined_binding_id
```

Its seven predecessor mappings and eight additions remain ordinal-total; the
five A8 values advance to the canonical versions above. The twelve endpoint
checks remain exact and compare full JCS plus semantic IDs. Count is
`7 mapped + 8
added = 15`, omissions and collisions zero.

P258 final V3 retains all 22 exact keys:

```text
schema decision_path decision_bytes_u64 decision_sha256 stable_binding_path
stable_binding_bytes_u64 stable_binding_sha256 stable_design_id
i0_binding_path i0_binding_bytes_u64 i0_binding_sha256
i0_combined_binding_id binding_sensitive_subject_id final_review_path
final_review_bytes_u64 final_review_sha256 final_reviewed_subject_id
final_reviewer_agent_id verdict p0_count p1_count final_accepted_id
```

All map same-name and same-ordinal. I0 fields consume V4; the changed-surface
canonical recheck is fresh and distinct. Count is 22 mapped to 22, with zero
omission or collision.

P258 I5 V4 retains all 31 exact keys:

```text
schema repository_identity_id source_row_count source_rows producer_count
producer_manifests interface_set_id lane_manifest_set_id schema_closure_set_id
historical_archive_root_id data_memfd_profile_id capsule_id
sandbox_environment_id sandbox_profile_id p258_decision_binding
p258_stable_design_binding p224_architecture_binding
p245_architecture_binding p224_accepted_binding_v4
p224_contract_schema_projection_set_id p258_i0_binding
p258_final_accepted_binding validation_command_registry_id
p170_process_registry_id activation_profile_registry_contract_id
a8_architecture_binding a8_capsule_binding a8_capsule_claim
reviewed_source_tuple authoring_projection_binding source_freeze_id
```

The key `p224_accepted_binding_v4` keeps its ordinal and advances its typed
value to P224 V5; the key name remains historical ABI. Every other key maps
same-name. Nested P219/P224/P245/P258/A8 values advance exactly once. Count is
31 mapped to 31, with zero omission or collision.

Any old domain, V8 matrix, V2 mutation program, V1 overlay, stale path set,
overlay-equality predicate, missing write-set receipt or restamped containing
ID returns `A8_E_VERSION_BRIDGE`.

## 14. Source capture, construction and fixed-point qualification

The causal source digest set is raw-path sorted and binds every regular source
file by mode, byte count and SHA-256. A no-follow snapshot producer copies the
exact set into a private content-addressed store, file-fsyncs, replays, seals
and reopens each object read-only. After snapshot completion, live repository
paths are not build, review, construction or publication inputs.

The bootstrap closure has exactly ten executable eligibility rows, 21 host
capture rows and 34 authority object-path rows. I03, I05 and I06 are their
versioned canonical instances. `A8-S0` produces the typed row candidates;
`A8-RB0` replays them; the host controller consumes them only after A8-S2.
Missing, surplus, duplicate, dynamic, ambient or path-following input rejects.

Go module closure has exactly two rows in order `ROOT,TOOLS` and requires
`workspace_policy=GOWORK_OFF_EXACTLY`. Build cwd is a retained descriptor.
Every argv, environment, inherited FD, output leaf and runtime read is closed
by S20, S22 and S23. A cache hit, ambient package, PATH lookup, shell, workspace
file or undeclared compiler resource is noncausal and rejects.

There are exactly two capture roots, two initial construction runs and 22
root-bound rebuild rows. The two construction roots must have namespace-
independent disjoint writable ancestry. Bind mounts reaching shared backing
storage count as shared and return `A8_E_ROOT_DISJOINTNESS`.

`A8CapsuleConstructionReceiptV2` has exact ordered keys:

```text
schema architecture_binding reviewed_tuple_id source_snapshot root_ordinal
root_observation runtime_layout bootstrap_capsule derived_build_set
role_content_row_set subject component_set capsule process_set result limits
nonclaims construction_receipt_id
```

Result is `CONSTRUCTED_AND_REPLAYED`. Process count, scratch IDs, cgroup IDs
and pidfd identities are unique. Every child is closed and reaped.

`A8DerivedRebuildRowV2` has exact ordered keys:

```text
schema role_ordinal role rebuild_ordinal root_ordinal capsule source_set
build_recipe scratch_id cgroup_id build_receipt output_binding
role_content_row_id result limits nonclaims rebuild_row_id
```

For each derived role 14..24, rebuild ordinal 01 uses root 01 and ordinal 02
uses root 02. Swapped, shared or duplicate root/scratch/cgroup values reject.
The unique closure is exactly the Cartesian product of eleven roles 14..24 and
two roots 01..02. It has 22 distinct `(role_ordinal,root_ordinal)` pairs; an
omission, surplus, duplicate or stale declared count 20 is
`A8_E_REBUILD_COUNT`. The 33 fixed-point rows are three ordered comparisons
for each of those eleven roles.

`AuthoringCapsuleFixedPointQualificationV2` has exact ordered keys:

```text
schema capsule construction_count construction_receipts rebuild_count
rebuild_rows comparison_ruleset check_count check_rows result limits
nonclaims fixed_point_qualification_id
```

Construction count is 2, rebuild count is 22 and check count is 33. For every
derived role, both initial outputs and both rebuild outputs must match under
the exact ordered comparison rules:

```text
RAW_BYTES NORMALIZED_SEMANTICS RUNTIME_CLOSURE_SET
```

Result is `FIXED_POINT_REPRODUCED`. Majority equality, one-root equality,
digest-only equality or a missing comparison is `A8_E_FIXED_POINT`.

Two instance review receipts bind the same full reviewed tuple, architecture
binding, capsule, construction receipts, fixed-point qualification, qualified
derived set and mutation receipt set. Reviewers are disjoint from source
author, producers, each other and publisher. Each accepted receipt has P0 zero,
P1 zero and verdict `ACCEPT`. Those future instance reviews are distinct from
the one changed-surface canonical recheck required to activate this candidate.

## 15. Failure contract and negative corpus

Failure stages are ordered exactly:

```text
DECODE SCHEMA IDENTITY SEMANTIC EXECUTION PUBLICATION
```

The first failing stage returns its typed code and performs zero canonical
writes. The complete A8 V9 failure vocabulary used by this candidate is:

```text
A8_E_AMBIENT_LOOKUP A8_E_ARCH_REVIEW_SET A8_E_BUILD_ARGV
A8_E_CAPSULE_CLAIM_CONFLICT A8_E_CAUSAL_CYCLE
A8_E_CONFINEMENT_ABI A8_E_CONFINEMENT_DIGEST
A8_E_CONSTRUCTION_EQUALITY A8_E_CROSS_BINDING A8_E_DOMAIN
A8_E_DOWNSTREAM_INPUT A8_E_DSO_SYMBOL A8_E_ENTRY_SYMBOL
A8_E_ENVIRONMENT A8_E_EXTRA_FIELD A8_E_FD_SET A8_E_FIXED_POINT
A8_E_FIRST_INSTALL A8_E_GATE_KIND A8_E_GO_SOURCE_DRIFT A8_E_ID_REPLAY A8_E_JCS
A8_E_KERNEL_LIMIT A8_E_LIMIT A8_E_MISSING_FIELD A8_E_MODE
A8_E_NOLIBC A8_E_NONAUTHORITY A8_E_NO_REPLACE A8_E_ORDINAL
A8_E_OUTPUT_PATH A8_E_OVERLAY_DRIFT A8_E_P245_ABSOLUTE_PATH
A8_E_P245_DYNAMIC_PATH A8_E_PATH_GRAMMAR A8_E_PATH_REGISTRY
A8_E_PAYLOAD A8_E_PRODUCT_CONTAMINATION A8_E_PUBLISHER_DISJOINTNESS
A8_E_PUBLISH_TARGET A8_E_RAW_GO_TOOL A8_E_REBUILD_COUNT
A8_E_REBUILD_ROOT A8_E_REVIEW_DISJOINTNESS A8_E_REVIEW_VERDICT
A8_E_ROLE_COUNT A8_E_ROLE_DUPLICATE A8_E_ROLE_IDENTITY_ALIAS
A8_E_ROLE_ORDER A8_E_ROLE_UNION A8_E_ROOT_ANCESTRY
A8_E_ROOT_DISJOINTNESS A8_E_RUNTIME_CLOSURE A8_E_RUNTIME_SURPLUS
A8_E_SCHEMA A8_E_SCHEMA_SET_BINDING A8_E_SOURCE_CLOSURE
A8_E_SOURCE_DIGEST A8_E_SOURCE_PATH A8_E_SOURCE_SET_BINDING
A8_E_SOURCE_SURPLUS A8_E_STALE_EVIDENCE A8_E_STATIC_ELF
A8_E_TARGET_PREEXISTS A8_E_V9_PRECEDENCE A8_E_VERSION_BRIDGE A8_E_WX
```

The mutation table assigns exact codes to all 106 logical executions. A parser
or pointer-resolution failure is a registry failure before engine execution;
it cannot be relabeled as the mutation's expected code.

A failed child is terminated by pidfd, all descendants are reaped and outputs
remain private. A full store fails before mutation. Foreign or user-owned bytes
are never deleted, restored, staged, overwritten or used as scratch. Before a
durable T02, failure implies no claim. After durable T02 and parent fsync, the
only outcomes are success or exact equal replay.

The following shortcuts always reject:

- the inactive `fcntl fsync fstat` syscall sequence;
- a container digest used as executable or runtime closure identity;
- a capture-selected tool, absolute path or dynamic literal path;
- workspace-mode Go, root-cwd builds, shell parsing or ambient expansion;
- prefix-relocated Python or compiler resources;
- roles 04 or 06 used as a builder;
- both rebuilds placed in one root, scratch or cgroup;
- an H0 runtime value used for static architecture acceptance;
- overlay cleanliness or overlay equality used as authority;
- two claim paths for one capsule or any overwrite on collision;
- missing or wrong FD 12, non-procfs FD 12, PID discontinuity or a changed
  stable procfs identity;
- tmpfd other than 13, a surplus inherited FD, or any nonempty host capability
  set;
- direct `linkat(AT_EMPTY_PATH)`, link flags other than `0x00000400`, olddirfd
  other than 12, newdirfd outside 5/6, or source leaf other than `13`;
- `O_WRONLY`, flags other than `0x00490002`, a named temporary file, rename,
  chmod, fchmod or overwrite fallback;
- an existing target, pre/post inode or mount mismatch, unequal readback,
  missing parent fsync, non-0444 mode or wrong link count;
- a launcher that omits or reorders `umask(0000)`, including one inheriting
  hostile `0077` or `0777` without normalization;
- report, summary, mutable ledger or workflow status used as authority;
- product evidence included in authoring identity;
- raw digest, old schema token, old nested version or unchanged-domain restamp;
- a technical user choice, human approval or implementation fallback gate.

## 16. Finding dispositions and activation condition

The causal finding dispositions are exact:

```text
P340-P1-01 CLOSED sections=6.1-6.3
  evidence=78 decoded V3 programs,typed operands,program-byte row binding
  recheck=M21 resolves executable_binding_id and returns AMBIENT_LOOKUP
P341-R2-P1-01 CLOSED section=6.3
  evidence=M54 and M55 target resource_profile.limits;all 78 resolve once
  recheck=106 ordered byte-identical results from each engine
P341-R2-P1-02 CLOSED section=7
  evidence=S31 is exact 17-field Overlay V2;matrix total is 419
  recheck=overlay/schema symmetric difference zero;17 wrong-type cases
P341-R2-P1-03 CLOSED section=12
  evidence=108 literal rows;corrected P343/P336/P340/P341 provenance chain
  recheck=all external rows open and reproduce pins;no spaces or duplicates
P341-R2-P1-04 CLOSED section=8
  evidence=overlay equality noncausal;two-target confined write-set receipt
  recheck=injected untracked writer is untouched and outside publisher set
P346-R1-P1-01 REPAIRED_AWAITING_REVIEW sections=3,8.2
  evidence=14 unique raw-ASCII-sorted syscall tokens;fstat precedes fsync
  recheck=static literal table and frozen cBPF bytes/digest
P352-R1-P1-01 REPAIRED_AWAITING_REVIEW sections=16,17
  evidence=static activation and future materialization evidence are disjoint
  recheck=zero future receipt claims in static acceptance
P352-R1-P1-02 REPAIRED_AWAITING_REVIEW section=8.2
  evidence=x86-64 table;65 instructions;520 bytes;fixed digest;pre-dispatch check
  recheck=static byte replay now;two source-disjoint generators after MIG02
P352-R1-P1-03 REPAIRED_AWAITING_REVIEW sections=8.2,8.4
  evidence=FDs 5/6 are O_RDONLY directory capabilities used for parent fsync
  recheck=focused parent-fsync probe and nine crash cuts after materialization
P352-R1-P1-04 REPAIRED_AWAITING_REVIEW sections=8.3,8.4
  evidence=truthful read-only first-install property;no filesystem immutability
  recheck=mode,readback,digest,statx,nlink,no-replace,parent-fsync replay
P352-R1-P1-05 REPAIRED_AWAITING_REVIEW sections=9,11,12,14
  evidence=role24 V3 source/build/output binds process23;role23 stays handoff
  recheck=one role-to-source-to-recipe-to-output-to-process mapping
P361-R1-P1-01 REPAIRED_AWAITING_REVIEW sections=8.2,8.3
  evidence=O_TMPFILE|O_RDWR|O_CLOEXEC;FD13 readback;65-row cBPF
  recheck=write,fsync,lseek,pread,statx,procfd-link,statx,parent-fsync
P361-R1-P1-02 REPAIRED_AWAITING_REVIEW section=6.3
  evidence=M09 C02 changes canonical role-count 24 to invalid 23
  recheck=all 106 ordered executions reject with zero canonical writes
P361-R1-P1-03 REPAIRED_AWAITING_REVIEW sections=8.2,9
  evidence=STORE_CAPABILITY_ROOT resolves exactly process23;no alias
  recheck=process/profile/source/build identity replay
P361-R1-P1-04 REPAIRED_AWAITING_REVIEW section=14
  evidence=11 roles times two roots equals 22 unique rebuild rows
  recheck=22 unique pairs and 33 ordered fixed-point checks
P361-R1-P1-05 REPAIRED_AWAITING_REVIEW sections=8.2,8.3
  evidence=FD12 procfd transit;FD13 tmpfile;empty host capability sets
  recheck=positive Linux probe and all closed negative vectors
P361-R1-P1-06 REPAIRED_AWAITING_REVIEW sections=8.2,8.3,9
  evidence=umask(0000) before Landlock/seccomp/dispatch;no chmod fallback
  recheck=hostile 0077 and 0777 parents produce exact final mode 0444
P368-R1-P1-01 REPAIRED_AWAITING_REVIEW sections=2,8.2,16,18,19
  evidence=destination FD6 rejoins the shared linkat arg4 predicate path
  recheck=FDs5/6 allow only 0x400;all invalid flags SIGSYS before dispatch
```

No finding is downgraded, merged away or represented only by a ledger token.
P346, P352, P361 and P368 remain the admitted repair-required results; this
candidate does not rewrite any historical verdict or claim a review that has
not occurred.

Activation requires one changed-surface nonauthor recheck that binds the exact
final bytes and SHA-256 of this canonical candidate and reports:

```text
verdict=ACCEPT
p0_count=0
p1_count=0
subject_sha256=EXACT_FINAL_CANONICAL_DIGEST
declared_schema_count=35
declared_field_count=419
declared_mutation_program_count=78
declared_explicit_case_count_per_engine=106
declared_path_row_count=108
declared_overlay_schema_key_count=17
declared_role_count=24
declared_derived_role_count=11
declared_process_count=23
declared_rebuild_count=22
declared_fixed_point_check_count=33
publisher_role_mapping_count=1
publisher_source_row_ordinal=90
publisher_source_version=V3
allowed_syscall_count=14
allowed_syscall_unique_count=14
allowed_syscalls_equal_raw_ascii_sort=true
syscall_number_row_count=14
cbpf_instruction_count=65
cbpf_program_bytes=520
cbpf_program_sha256=ba3a14ed5a4be81c6223a5e61d892be69a78a1f31fc82fbb790dcbd7e5d23083
descriptor_capability_count=3
durability_capability_count=2
proc_self_fd_capability_count=1
fixed_tmpfd=13
o_path_parent_capability_count=0
host_capability_count=0
fixed_umask=0000
filesystem_immutability_claim_count=0
future_materialization_receipt_claim_count=0
future_execution_receipt_claim_count=0
omission_count=0
collision_count=0
result=STATIC_ARCHITECTURE_ACCEPT
```

The rechecker is distinct from this candidate author. Root must integrate the
exact review-result digest before changing activation to active. This is a
technical evidence condition, not a technical choice, user gate, human
signature or external-action authorization.

This static receipt proves only exact current-document architecture. Counts
prefixed `declared_` are parser observations over normative rows in this file,
not claims that their future files or executions exist. Static acceptance
therefore activates the design authority while leaving every materialization
and product-binding gate below unsatisfied.

## 17. Migration and evidence gates

Migration order is exact:

```text
MIG00 static-recheck exact bytes and activate architecture design authority
MIG01 materialize S01..S35, I01..I08 and F01..F02 from this contract
MIG02 build both source-disjoint generation-minus-one validators
MIG03 replay schemas,fixtures,mutations,paths,BPF and parent-fsync probe
MIG04 bind the accepted V9 materialization evidence and architecture binding
MIG05 capture two roots, host inputs and private runtime mirrors
MIG06 construct two V9 capsules and prove construction equality
MIG07 run 22 rebuilds, 33 fixed-point checks and all mutation cases
MIG08 obtain two instance reviews over the same full reviewed tuple
MIG09 publish T01, then T02, with the confined write-set receipt
MIG10 generate P219 V5
MIG11 generate P224 V5, P245 V9/V7 and P258 V4/V3/V4 in DAG order
MIG12 render roadmap, decision ledger and projections transactionally
```

A failure before MIG09 removes only controller-owned private scratch. A
failure at MIG09 follows the nine crash cuts and never replaces accepted,
foreign or user-owned bytes. A later failure leaves prior complete authority
intact and marks incomplete V9 descendants invalid. Rollback selects a prior
complete generation and never restamps partial bytes.

Architecture activation requires only the exact candidate bytes and one
accepted static changed-surface review satisfying section 16. It neither
requires nor claims materialized files or execution receipts.

MIG01 through MIG03 produce one strict-JCS
`A8MaterializationEvidenceSetV1` with the ordered keys:

```text
schema architecture_contract_binding schema_materialization_receipt
instance_materialization_receipt fixture_materialization_receipt
go_validator_observation python_validator_observation
go_cbpf_generator_receipt python_cbpf_generator_receipt
parent_fsync_probe_receipt mutation_receipt_set path_replay_receipt
omission_count collision_count result materialization_evidence_set_id
```

MIG01's materializer process 16 produces the three materialization receipts
after opening every declared output and binding its exact bytes, schema ID,
domain and digest. MIG02's Go process 02 and Python process 01 consume the same
FD3 request with the exact architecture digest and independently emit their
FD4 observations. Each must validate 35 schemas and 419 declared fields,
resolve 78 programs, execute 106 explicit cases, replay all 108 path rows and
produce byte-equal results. The same source-disjoint implementations generate
the cBPF program from section 8.2 and must each report the literal syscall
table, 65 instructions, 520 bytes and exact frozen digest.

MIG03's process 23 runs the exact `PUBLISH` argv against a controller-owned
private directory on the intended authority-store filesystem. The focused
probe requires both FDs 5 and 6 to be
`O_RDONLY|O_DIRECTORY|O_CLOEXEC` before inheritance, both parent `fsync` calls
to return zero, FD 12 to pass the procfs/PID/self-exec continuity proof, both
temporary inodes to be FD 13 with `O_RDWR` readback, all nine crash cuts to
replay, both read-only first-install properties to validate, and zero outside
writes. It runs from hostile parent umasks `0077` and `0777`, records each
prior value as diagnostic only, and requires final mode `0444` without chmod.
Its receipt is diagnostic test evidence only; it installs no canonical
binding or claim. Any unsupported parent-fsync or procfd behavior returns
`A8_E_FD_SET` and blocks MIG04 rather than substituting `O_PATH`, reopening by
path or claiming weaker durability.

The same probe has closed negative rows for missing/wrong FD 12, wrong procfs
magic or PID, tmpfd not 13, direct `AT_EMPTY_PATH`, named temporary files,
surplus FD or host capability, wrong open/link flags, existing target,
pre/post identity mismatch and omitted hostile-umask normalization. The direct
`AT_EMPTY_PATH` row is decided by VM replay of the installed cBPF and must
reach `KILL_PROCESS` before syscall dispatch; a host kernel's raw unfiltered
behavior is non-authoritative. Every negative row proves zero canonical writes
and no cleanup outside controller-owned private scratch.

The MIG03 controller accepts the materialization evidence set only when all
receipt source digests bind the active architecture bytes, both engine and BPF
observations are equal, `omission_count=0`, `collision_count=0` and
`result=MATERIALIZATION_REPLAY_ACCEPT`. MIG04 is the first consumer and embeds
its ID in the accepted V9 architecture binding. No product capsule,
construction, accepted binding, claim or downstream projection may consume
the architecture without that ID. This is a future typed evidence gate, not a
condition for static architecture activation.

Construction evidence gates require ten exact bootstrap executables, two
disjoint roots, closed runtime mirrors, two equal constructions, 22 rebuilds,
33 fixed-point comparisons, identical Go/Python mutation receipts and two
accepted instance reviews.

Publication evidence gates require repaired sorted syscall identity, exact
Landlock/seccomp bytes and bindings, two retained durability-capable directory
capabilities, one FD12 transit capability, two targets, zero outside writes,
both truthful first-install properties, both parent fsyncs, all nine crash
cuts, durable T02 and exact equal replay. Downstream gates require every
version map in section 13 and zero omissions or collisions.

## 18. Compatibility, invalidation and change control

V9 is the only accepted generation. A 413-field matrix, Mutation V2, Overlay
V1, stale path set, overlay-equality authority, missing write-set receipt,
inactive syscall ordering or mixed containing identity is incompatible. No
adapter, alias, negotiated version, raw-digest bridge, fallback or restamp
exists.

Any normative-byte change requires:

1. a new version of this canonical architecture contract;
2. exact predecessor and successor source digests;
3. ABI/schema advancement for every affected observable surface;
4. transitive source-digest and containing-identity cascade;
5. targeted nonauthor revalidation of the exact successor bytes; and
6. regeneration of every affected implementation and evidence producer.

Generated outputs, historical reviews, workflow memos, mutable ledgers,
templates, implementation convenience and publication gates cannot silently
amend this contract.

The P346/P352/P361/P368 repairs invalidate all predecessor identities consuming
the old syscall order, M09 C02 operand, cwd token, rebuild count, publisher
role graph, V2 source row, directory/procfd semantics, launch umask,
first-install property or predecessor BPF. Any further change to this file,
schema field, domain, preimage,
mutation program, path row, role, process, executable, payload, receipt, argv,
FD, protocol, overlay rule, backing identity, capability, syscall, write-set
row, crash cut, version map, limit or negative vector invalidates:

```text
A8_V9_SCHEMA_SET A8_V9_FIELD_MATRIX A8_V9_POSITIVE_FIXTURE
A8_V9_NEGATIVE_CATALOG A8_V9_MUTATION_PROGRAM_SET A8_V9_RB0_RESULTS
A8_V9_REVIEWED_TUPLE A8_V9_ARCHITECTURE_RECHECK
A8_V9_ARCHITECTURE_BINDING A8_V9_CAPSULE A8_V9_CONSTRUCTION
A8_V9_QUALIFICATION A8_V9_INSTANCE_REVIEWS A8_V9_PUBLICATION
A8_V9_PUBLISHER_PROFILE A8_V9_PUBLISHER_BPF A8_V9_PUBLISHER_WRITE_SET
A8_V9_ACCEPTED_BINDING A8_V9_CLAIM
P219_V5 P224_V5 P245_V9 P258_I0_V4 P258_FINAL_V3 P258_I5_V4
RENDERED_ROADMAP TECHNICAL_DECISION_LEDGER RELEASE_EVIDENCE
```

Invalidation is transitive and fail-closed. A matching filename, old report,
old review, workflow status, diagnostic Git bytes or equal digest under an old
domain cannot heal it.

## 19. Residual nonclaims and candidate result

Already proved from current immutable inputs:

- P336, P340, P341, P343, P343-result and P346-result digests reproduce;
- the P352 rejection result binds its exact predecessor subject digest;
- the P355 receipt and P361 rejection result bind their exact predecessor
  subject digest;
- the P368 rejection result binds its exact predecessor subject digest and its
  admitted FD6 jump-bypass counterexample is repaired in section 8.2;
- P346 independently reproduced 35 schemas, 419 fields, 78 programs, 106
  expanded cases, 78 resolving pointers, 108 paths and 17 Overlay V2 keys;
- the canonical candidate applies all six P361 repairs and retains all
  unaffected selected cardinalities and contracts;
- the active syscall sequence has 14 unique raw-ASCII-sorted tokens; and
- the literal x86-64 cBPF program has 65 instructions, 520 bytes and the frozen
  digest stated in section 8.2.

Not yet proved or claimed:

- changed-surface review acceptance or root activation;
- materialized schemas, instances, fixtures or executables;
- physical capsule construction, qualification or instance review;
- publisher execution, write-set receipt, binding or claim installation;
- P219/P224/P245/P258 cascade or canonical roadmap/ledger transaction;
- credentials, private-key access, release approval, legal acceptance or
  irreversible external publication.

```text
CANDIDATE_RESULT=DECIDED
ACTIVATION_STATUS=DETACHED_EXACT_BYTE_NONAUTHOR_RECEIPT_CONTROLLED
OPEN_P0=0
OPEN_P1=0
REPAIRED_AWAITING_REVIEW_P1=1
ARCHITECTURE_CHOICES_LEFT_FOR_IMPLEMENTER=0
EXTERNAL_ACTIONS_AUTHORIZED=0
```
