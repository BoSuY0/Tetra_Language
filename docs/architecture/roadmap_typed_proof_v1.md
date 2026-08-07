# Roadmap typed-proof architecture v1

Status: `DECIDED`.

Decision ID: `TD-015-PROOF`.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

Claim scope: `ARCHITECTURE_ONLY`.

This contract freezes how all 140 product tasks and six private bootstrap tasks
prove completion. It is not a release attestation, credential grant, legal
signature or external-publication authorization.

## 1. Provenance and observed state

The decision was derived from repository bytes at HEAD
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09` on branch `main`. The worktree was
already dirty. This decision does not authorize restoring or rewriting any
user-owned dirty path or any of the six deleted `dumps/*` paths.

Graphify supplied navigation only. Direct inspection of the renderer,
validator, execution-kernel schema and packet evidence is the source of truth.

Path-bound source: `docs/contracts/release/v1-roadmap-proof-registry.v2.schema.json` =
`b854b564f18ffa611a5957a0b35b2b1321491c6efe530fdd1a20e91804fc7694`.

- Proof-registry schema:
  `b854b564f18ffa611a5957a0b35b2b1321491c6efe530fdd1a20e91804fc7694`.
- Proof-cases schema:
  `3783731ac14db02a3727605e165b0a0295f8d9b6dd5c70532b5df0add8da3c2e`.
- P144 remediation:
  `8153c96f74bd1f12603119db424b3519ce5f8084a5e7d76e2c3fde92a7c77e50`.
- P145 independent review:
  `8d62d2cc48713f48a513055b7dc2a46f1502257bd10b6efcea4a77707eb1100c`.
- P143 authority red team:
  `cf175b43a7e6c6f56637ce12367bb27ced5b13bade86920a76aa2e812bd3b6ff`.
- Renderer snapshot:
  `182236b163135228428bf15f9d617114c05cc84f96db0b2212c00b51dcfa9d10`.
- Validator snapshot:
  `fee8e9ef3df14f1c892690dc0cb1454f5f4da25be5e9915b2b14ee981df0a516`.

The snapshots were moving integration surfaces. Their hashes identify the
observed state; they are not final validation evidence.

The prior model embedded different proof objects in task I/O and evidence,
retained a third 136-task proof policy, omitted bootstrap proof nodes, derived
fixtures from English text and reduced rollback to one profile per task. It
could not prove that an implementation satisfied the task semantics it named.

## 2. Problem

An autonomous implementation agent needs one finite, executable and
independently reproducible acceptance language for every task. A Done sentence
is useful provenance but is not an executable predicate. A symbolic mutation
family is useful authoring syntax but is not enough unless its exact expansion
is materialized before implementation. A copied proof object is not a second
attestation; it is a second mutable authority.

The architecture must therefore bind the complete task semantics, positive
claims, prohibited states, failure cases, rollback state and evidence joins in
one digest graph whose complete case set is known before task execution.

## 3. Hard constraints

1. Exactly 146 proof contracts exist: 140 product and six bootstrap contracts.
2. One registry owns every full proof; all consumers carry digest-only refs.
3. Every declared output has exactly one content producer and one positive
   output claim.
4. Every task has one aggregate claim over its exact output closure.
5. English prose and its digest are provenance only and never yield PASS.
6. Every predicate module is a closed, bounded opcode program with typed
   parameters and at least two independent implementation owners.
7. Every prohibited rule maps to at least one concrete runtime or static case.
8. Every symbolic family expands into exact versioned case bytes.
9. The authoring expander, Go expander and isolated Python expander must emit
   byte-identical case manifests.
10. Every case selects exactly one legal rollback profile at one fault point.
11. Publication tasks distinguish zero-write preflight from observed external
    commit; no task-wide post-commit shortcut exists.
12. Bootstrap work cannot consume a future runner or accept its own proof.
13. Producer, domain validator, both proof engines and seal verifier are
    independently identified and cannot read a producer-authored verdict.
14. Every bound array and JCS payload rejects limit plus one before execution.
15. Any semantic, ABI, schema, producer or runtime change invalidates all
    dependent proof, evidence, invalidation and publication claims.

## 4. Alternatives and weighted decision matrix

Weights follow the delegated adjudication order. Scores are 1 through 5 and
the maximum total is 500.

Columns are correctness C, security S, v1 semantics V, ownership O,
boundedness B, verification X, performance P, maintainability M and cost I.

| Alternative | C | S | V | O | B | X | P | M | I | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| A. Embedded heuristic JSON | 2 | 2 | 1 | 2 | 4 | 1 | 5 | 3 | 5 | 215 |
| B. Hand-copy every expanded case | 4 | 4 | 5 | 3 | 3 | 5 | 3 | 2 | 1 | 386 |
| C. Symbolic families expanded only at execution | 5 | 5 | 4 | 5 | 5 | 4 | 4 | 5 | 4 | 470 |
| D. Typed IR, cases and three expanders | 5 | 5 | 5 | 5 | 5 | 5 | 4 | 4 | 2 | **486** |

Alternative D is selected. Its implementation cost is higher, but it uniquely
prevents the first runtime expander from silently redefining the acceptance
set while retaining reusable symbolic authoring.

## 5. Selected design and exact invariants

Affected modules and contracts are the roadmap renderer, Profile-A validator,
proof registry/schema, predicate and mutation registries, evidence registry,
task I/O registry and the independent Go proof oracle. Their construction order
is single-owner and normative:

The renderer constructs one immutable in-memory model in this exact order:

1. canonical unified graph rows, capability rows and decision bindings;
2. task-I/O base rows without proof refs or display projections;
3. the closed global proof profile;
4. typed claims, rules, families, cases and rollback bindings without digests;
5. resolved environment, resource, network, rollback and capability rows;
6. task-semantic digests;
7. exact family and domain case expansion;
8. per-task case-manifest digests;
9. task proof-contract digests;
10. the sole proof registry and sole complete case manifest;
11. identical digest refs in task I/O, evidence and invalidation nodes; and
12. human roadmap projections from that same immutable model.

No renderer invokes another renderer and reparses its output to discover
semantics. Serialization begins only after the shared model is complete.

## 6. Canonical files and top-level ABI

The sole full-proof authority is:

```text
docs/contracts/release/v1-roadmap-proof-modules.v1.json
```

Its closed standalone schema is
`docs/contracts/release/v1-roadmap-proof-registry.v2.schema.json`, schema ID
`https://tetra.invalid/schema/v1/roadmap-proof-registry.v2`, SHA-256
`b854b564f18ffa611a5957a0b35b2b1321491c6efe530fdd1a20e91804fc7694`.

Its transport is the deterministic roadmap pretty-JSON profile: strict JSON,
UTF-8 ASCII escapes, two-space indentation, schema-member order and exactly
one terminal LF. Its exact top-level keys are:

```text
schema
product_task_count
bootstrap_task_count
unified_task_count
proof_profile
proof_contracts
```

`schema` is `tetra.v1.roadmap.proof-registry.v2`; counts are exactly 140, 6
and 146. `proof_contracts` is the exact unified-task order, not discovery
order.

The sole expanded-case authority is:

```text
docs/contracts/release/v1-roadmap-proof-cases.v1.json
```

Its closed standalone schema is
`docs/contracts/release/v1-roadmap-proof-cases.v2.schema.json`, schema ID
`https://tetra.invalid/schema/v1/roadmap-proof-cases.v2`, SHA-256
`3783731ac14db02a3727605e165b0a0295f8d9b6dd5c70532b5df0add8da3c2e`.
The execution-kernel v2 schema consumes both through closed `$ref` wrappers
and does not duplicate their full definitions. Its exact SHA-256 is
`58b532070b429da610e5a8e640bf7dc4e912f3aad671a60dc8bfaebf6bbb19fc`.

Its schema is `tetra.v1.roadmap.proof-case-manifest.v2`. Its exact keys are:

```text
schema
product_task_count
bootstrap_task_count
unified_task_count
expanded_case_count
task_case_manifests
```

Each task case row has exactly:

```text
task_id
task_semantic_sha256
expanded_case_count
expanded_case_manifest_sha256
cases
```

The case manifest uses the same pretty-JSON-plus-LF transport. It never
contains `proof_contract_sha256`; this breaks the otherwise circular
proof-to-case dependency. The join is task ID, semantic digest, exact case
count and per-task case-manifest digest.

Task I/O, evidence and invalidation carry only this exact reference:

```text
task_id
task_semantic_sha256
proof_contract_sha256
expanded_case_count
expanded_case_manifest_sha256
```

Any embedded full proof, old generic proof-policy row or 136-only proof node
is rejected as a competing authority.

The output locators `v1-roadmap-proof-modules.v1.json` and
`v1-roadmap-proof-cases.v1.json`, plus the per-task
`tetra.v1.roadmap.task-proof-case-manifest.v1` digest domain, are stable v1
compatibility ABI. They do not select the current aggregate schema generation.

## 7. Global proof profile

`proof_profile` has exactly:

```text
schema
opcode_signatures
predicate_modules
mutation_operators
exit_classes
diagnostic_codes
rollback_profiles
limits
proof_profile_sha256
```

Its schema is `tetra.v1.roadmap.proof-profile.v1`.
The exact profile digest is
`66dd5fa9efd97c75156185d516e4c5efad3fc7bf003db5fff328080b55a44498`.

### 7.1 Predicate-module ABI

Every opcode signature has exactly:

```text
opcode operand_roles stack_input_types stack_output_types terminal
```

The exact 34-opcode set is:

```text
A7_AUTHORIZED A7_INPUT_LOCATOR_EQUALS AGGREGATE_CONTAINS_STEP
AGGREGATE_DESTINATION_SET_EQUALS AGGREGATE_INPUT_LOCATOR_EQUALS ALL_TRUE
CAPABILITY_SET_VALID
COMMAND_OUTPUT_BOUND EXTERNAL_COMMIT_STATE_EQUALS
EXTERNAL_DESTINATION_VALID EXTERNAL_REMOTE_IMMUTABLE
EXTERNAL_SUBJECTS_MATCH FIELD_STRING FILE_DIGEST_RULE_MATCH
FILE_REGULAR_NO_SYMLINK FORBIDDEN_OBSERVATION_ABSENT
JSON_RESOLUTION_BOUND LOAD_INPUT LOAD_PARAMETER LOOKUP_UNIQUE_BY_ID
OBJECT_JCS_SHA256 PRIVATE_STAGE_VALID RAW_INPUT_SHA256
RAW_RESULT_INPUT_LOCATOR_EQUALS REGISTRY_INPUT_LOCATOR_EQUALS RETURN
ROLLBACK_POSTCONDITION_VALID SHA256_EQUALS STATE_DIGEST_UNCHANGED
STEP_INPUT_LOCATOR_EQUALS STRICT_JSON_SYNTAX_VALID STRING_EQUALS
TASK_AGGREGATE_VALID TREE_MERKLE_VALID
```

Operand roles are closed static names. Stack types are exact members of
`BOOL`, `INTEGER`, `SHA256`, `STRING`, `STRING_ARRAY`, `VERDICT`,
`$BOOL_COUNT`, `$INPUT_TYPE`, `$PARAMETER_TYPE` and the exact nominal
`OBJECT<type-id>` for each declared input type. A step receipt, aggregate,
capability set, A7 observation, file, tree, registry, raw result, state,
rollback receipt, claim row, claim set and forbidden set are never mutually
substitutable. Only `RETURN` is terminal; it consumes one `BOOL`, produces one
`VERDICT` and must be the last instruction. Every program is statically
simulated from an empty stack. Underflow, residual stack values, unknown
operand roles, unresolved type variables, an early terminal or a post-terminal
instruction rejects before serialization.

Every predicate module has exactly:

```text
predicate_module_id
input_type_ids
output_type_id
parameter_fields
opcode_program
maximum_steps
maximum_stack_depth
pass_exit_class
reject_exit_class
implementation_owner_ids
```

Every parameter field has `name`, `value_type`, `required`, `maximum_items`
and `maximum_utf8_bytes`. The closed value types are `BOOLEAN`, `INTEGER`,
`NULLABLE_STRING`, `SHA256`, `STRING`, `STRING_ARRAY` and `U64_DECIMAL`.

Programs are straight-line, deterministic, side-effect-free and have no
dynamic dispatch, loops, recursion, clock, randomness, network or filesystem
access. Inputs are immutable captured objects. `maximum_steps` equals the
instruction count; `maximum_stack_depth` is exactly 32 and is checked by the
static stack simulation before evaluation.

The exact 12 predicate modules are:

```text
CANONICAL_STATE_UNCHANGED_V1 DECLARED_BYTES_OUTPUT_V1
DECLARED_EVIDENCE_ENVELOPE_V1 DECLARED_EXTERNAL_OUTPUT_V1
DECLARED_JSON_OUTPUT_V1 DECLARED_PUBLICATION_OUTPUT_V1
DECLARED_TREE_OUTPUT_V1 FORBIDDEN_OBSERVATION_ABSENT_V1
PRIVATE_STAGE_STATE_V1 ROLLBACK_POSTCONDITION_V1 TASK_AGGREGATE_V1
TEXT_EVIDENCE_AUTHORITY_V1
```

They cover exact bytes, strict schema/JCS validity, trees, authenticated
external commits, A7 publication, frozen Text evidence, forbidden
observations, state/rollback and aggregate conjunction. Adding or altering a
module or opcode requires a new proof-profile digest; free-form predicate IDs
are prohibited.

### 7.2 Mutation-operator ABI

Every operator has exactly:

```text
mutation_operator_id
target_kind_ids
parameter_fields
maximum_steps
maximum_mutated_bytes_u64
failure_atomicity
```

`failure_atomicity` is `PRIVATE_STAGE_CREATE_ONLY`. The closed operator set is:

```text
BIT_FLIP CAP_PLUS_ONE DESTINATION_SUBSTITUTE DIGEST_SUBSTITUTE DUPLICATE
EXPIRE EXTRA_OUTPUT FAULT_POINT_ABORT OMIT REORDER REPLAY REVOKE ROLE_ALIAS
ROLLBACK_POSTCONDITION_CORRUPT SCHEMA_FIELD_SUBSTITUTE SHORT_IO SIGNAL
STALE_GENERATION TIMEOUT
```

Operators never mutate canonical inputs. They create a bounded private
candidate and raw result. A runner returning zero means that it successfully
observed the expected rejection, not that the mutated candidate passed.

### 7.3 Exit and diagnostic ABI

The closed exit classes are:

| Exit class | Code |
| --- | ---: |
| `SUCCESS` | 0 |
| `AUTHORING_CONTRACT_INVALID` | 20 |
| `PRECONDITION_REJECTED` | 21 |
| `PRODUCER_FAILED` | 22 |
| `DOMAIN_VALIDATION_REJECTED` | 23 |
| `SEAL_REJECTED` | 24 |
| `INTEGRATION_REJECTED` | 25 |
| `RECOVERY_FAILED_FATAL` | 26 |
| `DEADLINE_EXPIRED` | 124 |

Every diagnostic row is exactly `diagnostic_code` plus `exit_class`.
Diagnostics are closed profile members and cannot be replaced by prose.
The exact 15 diagnostic codes are:

```text
RAW_COMMAND_RESULT_DIGEST_MISMATCH TASK_CAPABILITY_INVALID
TASK_COMMAND_DEADLINE TASK_COMMAND_FAILED TASK_CONTRACT_DIGEST_MISMATCH
TASK_DECLARED_OUTPUT_MISSING TASK_DOMAIN_RULE_REJECTED
TASK_INPUT_DIGEST_MISMATCH TASK_INVALIDATION_AXIS_DRIFT
TASK_OUTPUT_SCHEMA_INVALID TASK_PREDECESSOR_INVALID TASK_PROOF_ROLE_ALIAS
TASK_ROLLBACK_POSTCONDITION_FAILED TASK_STATIC_POLICY_REJECTED
TASK_UNDECLARED_OUTPUT
```

### 7.4 Rollback-profile ABI

Every global rollback profile has exactly:

```text
profile_id
trigger_boundary
ordered_actions
retry_policy
idempotence
preserved_raw_evidence
forbidden_cleanup
final_predicate
```

The closed profiles are `NO_MUTATION`, `PRIVATE_STAGE_DISCARD`,
`PROCESS_REAP_AND_RESOURCE_CLOSE`, `SECRET_ZEROIZE_REAP_AND_EXIT_GROUP`,
`ATOMIC_EXCHANGE_ROLLBACK`, `EXTERNAL_PREFLIGHT_NO_WRITE` and
`EXTERNAL_POST_COMMIT_NO_ROLLBACK`.

Every task binds one or more profiles with exactly `profile_id`,
`activation_predicate_id` and `applicable_fault_point_ids`. Every reachable
fault point belongs to exactly one binding. V1-135B and V1-144B bind both
external profiles with disjoint points. The post-commit profile activates only
at `AFTER_AUTHENTICATED_EXTERNAL_COMMIT`; every earlier authentication, A7 and
first-write point uses the zero-write profile.

### 7.5 Resource limits

The exact profile limits are:

| Field | Value |
| --- | ---: |
| `maximum_task_contract_jcs_bytes_u64` | `16777216` |
| `maximum_selector_items` | 4096 |
| `maximum_family_expanded_cases` | 65536 |
| `maximum_manifest_jcs_bytes_u64` | `67108864` |
| `maximum_total_expanded_cases` | 1048576 |
| `maximum_identifier_utf8_bytes` | 256 |
| `maximum_path_utf8_bytes` | 4096 |

Counts and framed lengths are checked before allocation, hashing or execution.

## 8. Per-task proof-contract ABI

Every `TaskProofContractV1` has exactly:

```text
schema
task_id
task_semantic_sha256
proof_profile_sha256
runner_binding
done_claims
forbidden_rules
universal_case_families
domain_failure_cases
rollback_profile_bindings
expanded_case_count
expanded_case_manifest_sha256
proof_contract_sha256
```

Its schema is `tetra.v1.roadmap.task-proof-contract.v1`.

### 8.1 Done claim

Every claim has exactly:

```text
claim_id
claim_kind
summary
provenance_text_sha256
producer_command_ids
input_locator_ids
output_locator_ids
validator_binding_ids
predicate_module_id
predicate_parameters
expected_verdict
invalidates_on
```

`claim_kind` is `DECLARED_OUTPUT`, `TEXT_EVIDENCE` or `TASK_AGGREGATE`;
`expected_verdict` is `PASS`. The provenance digest is SHA-256 of the exact
UTF-8 summary, but no predicate may consume that digest as success. Product
validator bindings contain both frozen proof engines and the task-domain
validator. Bootstrap claims contain both engines. Neither engine is a
producer.

Every declared write or read-write output locator occurs in exactly one
`OUTPUT` claim. The aggregate claim is `TASK.<task_id>.DONE` and covers the
exact complete output set. Each claim binds the singular content producer and
the exact input closure.

Every `DECLARED_OUTPUT` claim projects one exact artifact-contract row with
exactly:

```text
locator content_contract_kind schema_id predicate_module_id
predicate_parameters_sha256 validator_command_id
```

Rows are ordered by locator UTF-8 bytes. `content_contract_kind` is exactly one
of `EVIDENCE_ENVELOPE`, `JSON`, `BYTES`, `TREE`, `EXTERNAL` or `PUBLICATION`.
Only envelope and JSON rows carry a nonempty `schema_id`; the other four carry
JSON null. A predicate ID never substitutes for a schema ID. The parameter
digest is SHA-256 of RFC-8785 JCS for the exact claim parameters. Each output
claim consumes its singleton row; `TEXT_EVIDENCE` and `TASK_AGGREGATE` consume
an empty artifact-row array. The task-domain validator command ID is bound in
every row.

JSON output is legal only with an exact per-locator closed schema binding.
The generic `tetra.task.output.v1` identifier is forbidden. A directory uses
the tree module; raw files use the bytes module; the task evidence artifact
uses the evidence-envelope module. External and publication locators use
distinct modules and must bind the exact capability, destination scheme,
request/response subject pointers, immutable remote version or ETag, step and
aggregate receipts. Publication additionally binds the A7 observation,
credential receipt and classifier outcome. Every external output requires
`AUTHENTICATED_EXTERNAL_COMMIT_OBSERVED`; a preflight cannot satisfy it.

Text claims come only from the Existing authority
`docs/contracts/surface/text-evidence-claims.v1.json`. It has exactly 24 rows,
IDs `TE-V1-001` through `TE-V1-024` in UTF-8 order, exact producer task IDs and
schema `tetra.surface.text-evidence.v1`. Each claim binds the authority raw
SHA-256 and its row JCS SHA-256. The producer task must declare the authority
path as an input. A copied summary, missing row, wrong producer or text claim
attached to another task rejects.

### 8.2 Forbidden rule and concrete domain case

Every forbidden rule has exactly:

```text
rule_id
rule_kind
summary
provenance_text_sha256
boundary_id
predicate_module_id
predicate_parameters
required_case_ids
```

`rule_kind` is `RUNTIME_INVARIANT` or `STATIC_POLICY`. Every required case ID
must exist and every domain case has exactly:

```text
case_id case_kind rule_ids fixture_binding mutation_operator_id
mutation_parameters runner_binding_id expected_exit_class expected_exit_code
expected_diagnostic_code expected_verdict state_before_predicate_id
state_after_predicate_id rollback_profile_id evidence_output_locator_ids
invalidated_consumer_ids
```

`expected_verdict` is `REJECTED_FAIL_CLOSED`. Runtime fixtures form a closed
tagged union with exact fields:

```text
kind fixture_locator_id baseline_sha256 target_kind json_pointer
byte_offset_u64 byte_length_u64 cap_field_id fault_point_id
```

`target_kind` selects exactly one of `JSON_POINTER`, `BYTE_RANGE`, `CAP_FIELD`
or `FAULT_POINT`; inapplicable members are JSON null. Static fixtures contain
exactly `kind`, `graph_authority_id`, `json_pointer`, `baseline_sha256` and
`fault_point_id`. A prose-only fixture is invalid.

### 8.3 Universal family and operator binding

Every family has exactly:

```text
family_id family_kind selector_kind selector_ids operator_bindings
combination_rule case_id_rule expected_expanded_case_count
```

Every operator binding has exactly:

```text
mutation_operator_id mutation_parameters expected_exit_class
expected_exit_code expected_diagnostic_code expected_verdict fault_point_id
rollback_profile_id
```

`combination_rule` is `CARTESIAN_UTF8_BYTE_ORDER` and `case_id_rule` is
`TASK_FAMILY_SELECTOR_INDEX_OPERATOR_INDEX_FULL_SHA256_V1`.

The nine mandatory families are:

| Family | Exact selector domain |
| --- | --- |
| U01 | every unified hard predecessor |
| U02 | every input locator |
| U03 | every non-runner command |
| U04 | every declared output locator |
| U05 | every forbidden role alias plus producer-verdict exposure |
| U06 | every semantic-preimage field and invalidation axis |
| U07 | every forbidden rule |
| U08 | before and after every local commit plus publication boundaries |
| U09 | every required external capability |

U01 uses omission, stale generation, digest substitution and schema-field
substitution. U02 uses omission, bit flip and digest substitution. U03 uses
schema-field substitution, timeout, signal and digest substitution. U04 uses
omission, bit flip, schema-field substitution and extra output. U05 uses role
alias. U06 uses omission, schema-field substitution and digest substitution.
U07 uses omission and schema-field substitution. U08 uses fault-point abort
and rollback-postcondition corruption. U09 uses omission, expiry, replay,
revocation, digest substitution and destination substitution.

### 8.4 Expanded case ABI

Every expanded case has exactly:

```text
case_id task_id source_kind source_id selector_kind selector_id
selector_sha256 mutation_operator_id mutation_parameters runner_binding_id
fault_point_id expected_exit_class expected_exit_code
expected_diagnostic_code expected_verdict rollback_profile_id
state_before_predicate_id state_after_predicate_id
evidence_output_locator_ids invalidated_consumer_ids
```

`selector_sha256` is full lower-hex SHA-256 of selector UTF-8 bytes. A
truncated suffix is never an identity. Cases are ordered by family, selector
UTF-8 bytes, operator order, then domain case ID UTF-8 bytes.

## 9. Runner ownership and bootstrap lifecycle

Product contracts use the exact tagged union:

```text
mode=IN_TASK
runner_binding_id=IN-TASK:<task_id>
runner_command_id=<exact mutation-runner command ID>
```

Bootstrap contracts use:

```text
mode=RETROSPECTIVE_BOOTSTRAP
runner_binding_id=RETROSPECTIVE:<task_id>:CORPUS-WK-EXE-05:ACCEPT-WK-EXE-06
mutation_corpus_owner_task_id=WK-EXE-05
replay_acceptance_owner_task_id=WK-EXE-06
product_dispatch_before_replay=false
provisional_receipt_schema=tetra.v1.bootstrap-provisional-receipt.v1
replay_target_task_ids=<exact ordered closure>
```

WK-EXE-01 through WK-EXE-04 emit immutable provisional raw receipts and never
dispatch product work. WK-EXE-05 builds the corpus and replays WK-EXE-01
through WK-EXE-04, but cannot accept itself. WK-EXE-06 replays and seals all
six rows using the already-created corpus, both independent engines and the
pre-existing seal verifier. Only WK-EXE-06 publishes `BOOTSTRAP_TRUST_READY`.

## 10. Task semantic preimage

The closed semantic object has exactly:

```text
schema task_id canonical_unified_graph_row task_io_base_row
authored_task_detail resolved_environment_bindings
resolved_resource_profile resolved_network_destination_set
resolved_execution_rollback_profile external_capability_rows
output_content_registry_sha256 resolved_output_content_rows
decision_bindings proof_profile_sha256 done_claims forbidden_rules
universal_case_families domain_failure_cases rollback_profile_bindings
```

`authored_task_detail` contains exact `files`, `implement`, `focused`,
`integration`, `artifact`, `done`, `forbidden`, `residual_nonclaims`,
`proof_ownership`, `next_task_rule`, `invalidates`, `negative_tests`,
`evidence_requirements`, `runtime_failure_rollback` and `generated_outputs`.
The canonical graph row includes phase and task decisions, unified
predecessors, required outcomes, external gates, next-task rules and bootstrap
boundaries.

The base I/O row includes exact typed paths, singular command-output edges,
locks, commands, argv, environment refs, timeouts, expected exits, generated
outputs, resource/network/rollback IDs and failure policy. The semantic copy
removes the proof ref and duplicate display projections of negative tests,
evidence requirements and rollback prose because their exact authored values
already occur in `authored_task_detail`; removing them cannot remove semantic
authority or create a second owner.

Each decision binding is UTF-8-byte sorted by decision ID and contains exactly
`decision_id`, `canonical_source_path`, `canonical_payload_sha256`,
`whole_source_sha256` and `compatibility_boundary_id`. Each external
capability and resolved profile is copied by exact value, not only by ID.

## 11. Digest and serialization ABI

Registry and case-manifest transport bytes are pretty JSON with one terminal
LF. They are independently parsed under the closed schema before semantic
hashing; transport whitespace never enters a semantic digest preimage.

JCS means RFC 8785 strict UTF-8, no BOM or CR, no duplicate keys, floats,
non-I-JSON integers or invalid Unicode scalar values.

The exact domain-separated hashes are:

```text
semantic = SHA256(
  ASCII("tetra.v1.roadmap.task-semantic.v1") || 0x00 ||
  U32BE(len(task_id_utf8)) || task_id_utf8 ||
  U64BE(len(JCS(semantic_object))) || JCS(semantic_object))

profile = SHA256(
  ASCII("tetra.v1.roadmap.proof-profile.v1") || 0x00 ||
  U64BE(len(JCS(profile_without_digest))) ||
  JCS(profile_without_digest))

case_manifest = SHA256(
  ASCII("tetra.v1.roadmap.task-proof-case-manifest.v1") || 0x00 ||
  U32BE(len(task_id_utf8)) || task_id_utf8 ||
  U64BE(len(JCS({task_id,task_semantic_sha256,cases}))) ||
  JCS({task_id,task_semantic_sha256,cases}))

proof = SHA256(
  ASCII("tetra.v1.roadmap.task-proof-contract.v1") || 0x00 ||
  U32BE(len(task_id_utf8)) || task_id_utf8 ||
  U64BE(len(JCS(contract_without_proof_digest))) ||
  JCS(contract_without_proof_digest))
```

Lengths are byte lengths. SHA-256 values in JSON are exactly 64 lower-hex
digits. Digest recomputation removes only the named top-level digest member.

## 12. Ownership, concurrency and memory ordering

The roadmap renderer owns authoring and private staging. It cannot certify its
own bytes. The independent Python validator and independently implemented Go
expander reconstruct the semantic preimage and expansion without importing
renderer code. Proof Engines A and B evaluate captured raw results in distinct
source packages, binaries, processes and CI jobs. The seal verifier compares
their immutable verdicts and never produces a task claim.

All proof inputs are immutable descriptor-captured bytes. Expansion is pure
and single-generation. Publication remains one writer and pointer-last. A
concurrent source, profile, graph or staged-output change invalidates the
transaction before canonical replacement. No proof-layer CPU atomic is
introduced; ordering authority is capture, immutable bytes, process
separation, journal durability and the roadmap transaction protocol.

## 13. Failure behavior

- malformed or over-limit authoring exits `AUTHORING_CONTRACT_INVALID`;
- missing or stale prerequisites exit `PRECONDITION_REJECTED`;
- producer failure preserves raw receipts and exits `PRODUCER_FAILED`;
- candidate semantic failure exits `DOMAIN_VALIDATION_REJECTED`;
- proof or seal disagreement exits `SEAL_REJECTED`;
- cross-artifact join failure exits `INTEGRATION_REJECTED`;
- a failed rollback predicate exits `RECOVERY_FAILED_FATAL`;
- deadline exhaustion exits `DEADLINE_EXPIRED`;
- every failure preserves the prior canonical generation and invalidates all
  affected transitive evidence.

No retry changes a bound, runner mode, command, profile, fault point or
predicate. External post-commit recovery continues same-byte reconciliation;
it never performs destructive rollback.

## 14. Migration and compatibility boundary

The previous proof objects are precanonical and receive no compatibility
mode. Migration is one atomic roadmap generation:

1. delete stale prose-marker and generic-proof validation;
2. build the immutable two-pass model;
3. emit the 146-row registry and complete case manifest;
4. attach digest-only refs to I/O, evidence and invalidation;
5. replace the 136-only execution-kernel schema;
6. run both independent validators and all negative mutations; and
7. publish the sixteen-output roadmap transaction only after byte agreement.

Changing any top-level key, schema ID, field set, domain string, framing,
count, family, operator, exit code, profile, case-order rule or bootstrap
sequence is an incompatible proof ABI change. It requires a versioned
successor decision and invalidates all proof-derived evidence.

## 15. Mandatory negative tests

The mutation suite must independently reject at least:

1. a missing, extra, duplicate or reordered proof field, contract or case;
2. a graph outcome, decision, predecessor, gate or next-task mutation with a
   stale semantic digest;
3. a path owner, access, producer edge, command argv, env, timeout or exit
   mutation;
4. a resolved profile, capability or decision-binding substitution;
5. a missing, expired, replayed, revoked or destination-substituted capability;
6. a missing output claim or any U04 negative case;
7. every role alias and producer-verdict exposure;
8. an unregistered predicate, wrong parameter type or prose-as-pass attempt;
9. a domain summary without a concrete fixture and a fixture not bound to its
   rule;
10. a post-commit profile at any pre-authentication, pre-A7 or pre-write point;
11. abort immediately before and after every local commit;
12. rollback postcondition corruption with any nonfatal classification;
13. WK-EXE-01 consuming WK-EXE-05 output or WK-EXE-05 accepting itself;
14. Engine A and B sharing source, binary, process or CI identity;
15. divergence among the registry, task I/O, evidence and invalidation refs;
16. any selector, family, manifest or JCS limit plus one;
17. two selectors with a colliding truncated suffix;
18. a case-manifest byte mutation with retained count or a count mutation with
    retained digest; and
19. reintroduction of a copied proof or the generic 136-task policy;
20. a product JSON row resolved to a kernel fragment, a bootstrap JSON row
    resolved to a product validator, or a schema document accepted by syntax
    alone;
21. a publication destination, sequence, capability allocation, receipt,
    raw-result locator or authenticated boundary retarget; and
22. any 15-output predecessor transaction or 14-row plan projection.

## 16. Evidence gates

The architecture is implementation-ready only when one quiet generation
proves all of these:

1. exact 140, 6 and 146 closures and exact unified order;
2. byte-identical authoring, Go and isolated-Python expanded manifests;
3. recomputed profile, semantic, case and proof digests for all 146 tasks;
4. exact positive output coverage and exact singular producer edges;
5. complete U01 through U09 selector coverage and concrete rule coverage;
6. legal unique rollback selection for every case;
7. exact equality of proof refs across I/O, evidence and invalidation;
8. retrospective bootstrap replay with no forward runner dependency;
9. two deterministic renders with byte-identical proof artifacts;
10. all named negative mutations rejecting with the closed category; and
11. no canonical replacement on any proof or transaction failure.

## 17. Rejected alternatives and residual risks

Embedded copies are rejected because they create mutable competing owners.
Manual case duplication is rejected because universal changes can drift among
146 declarations. Runtime-only expansion is rejected because the first
implementation would define its own test set. Done prose is rejected as a
predicate because it has no executable semantics. A shared validator library
is rejected because one parsing defect could certify itself twice.

Residual risk remains in independent RFC 8785 behavior, semantic fixture
quality and the measured 64 MiB manifest cap. Golden Unicode/number vectors,
full mutation coverage and limit telemetry control these risks. A cap change
or new fixture target is a profile change and triggers the full digest cascade.

## 18. Review evidence and change control

Independent review agent IDs:

- `/root/p145_typed_proof_contract_reviewer`;
- `/root/p143_authority_registry_redteam`;
- `/root/p149_bounded_validator_writer`;
- `/root/p155_execution_schema_v3`; and
- `/root/p163_output_catalog_adjudication_retry`.

P144 supplied remediation input but is not counted as the independent review
that selected the final materialized-case design. These are internal swarm
reviews, not human signatures.

Any change to a frozen item in section 14 requires a successor decision, new
schema identity where the byte language changes, complete re-expansion, both
independent validator suites, the full sixteen-output transaction suite and
invalidation of all earlier task, evidence, manifest and release claims.
