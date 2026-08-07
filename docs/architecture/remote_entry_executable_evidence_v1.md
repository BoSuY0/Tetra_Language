# Remote entry executable evidence v1

Status: `DECIDED`.

Implementation state: `PLANNED_NOT_IMPLEMENTED`.

Decision ID: `P74-REMOTE-ENTRY-EXECUTABLE-AUTHORITY-EVIDENCE-V1`.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

This contract freezes the evidence architecture consumed by the v1 roadmap.
It does not claim that the future interpreters, coordinator, runtime or release
evidence already exist.

## 1. Purpose and boundary

`remote_entry_executable_closure_v1.md` defines the semantic identity of a
remote entry. This document defines how an implementation must prove that the
identity is executable, complete and bound to the exact compiler/runtime
generation.

The evidence boundary has four independent layers:

1. retained-fd capture of one immutable source generation;
2. exact Draft 2020-12 schema and complete opcode validation;
3. two code-independent semantic interpreters; and
4. a typed causal manifest plus byte-identical outcome comparison.

Static decoding, matching hashes, generated prose or a historical report does
not satisfy this contract.

## 2. Hard constraints

1. P61 program identity, P68 dispatch identity and P74 semantic identity stay
   distinct and join only at their declared integration records.
2. Every one of the 14 opcode fields is consumed by both interpreters.
3. Every rule and frontend program has a positive execution fixture.
4. Every applicable semantic fault axis has an isolated negative fixture.
5. Both interpreters consume the same sealed captured bytes, not each other's
   outputs and not a shared evaluator.
6. Schema, semantic, capture and harness failures remain distinguishable.
7. A harness exception can never count as an expected semantic rejection.
8. The causal manifest covers every direct source, producer, validator,
   fixture, generated output and evidence consumer.
9. No current planning validator may claim production execution evidence.

## 3. Selected design and rejected alternatives

The council compared four designs using correctness, security, full v1
semantics, ownership, boundedness, compatibility, verification, performance,
maintainability and implementation cost.

| Design | Weighted score / 1000 | Disposition |
| --- | ---: | --- |
| Patch the structural validators | 581 | Rejected |
| Generate two evaluators from one source | 723 | Rejected |
| Independent transactional authority | **952** | Selected |
| Proof-assistant extraction | 779 | Deferred beyond v1 |

Patching the current validators cannot prove execution or same-generation
capture. Generating both evaluators from one source creates correlated faults.
Proof-assistant extraction remains a valuable successor direction, but adding
a new proof compiler and extraction runtime would create another unverified v1
toolchain boundary.

## 4. Versioned paths

The implementation task creates these canonical contracts:

```text
docs/contracts/actors/remote-entry-causal-manifest.v1.schema.json
docs/contracts/actors/remote-entry-causal-manifest.v1.json
docs/contracts/actors/remote-semantic-execution-fixtures.v1.schema.json
docs/contracts/actors/remote-semantic-execution-fixtures.v1.json
docs/contracts/actors/remote-semantic-outcome.v1.schema.json
```

The implementation paths are:

```text
compiler/internal/semantics/remoteclosure/**
compiler/internal/frontend/remote_entry_projection_test.go
tools/cmd/p74-authority/**
tools/cmd/p74-go-interpreter/**
scripts/release/v1_0/p74_reference_interpreter.py
scripts/release/v1_0/replay-remote-semantic-contracts.sh
```

Current planning validation additionally consumes:

```text
docs/contracts/actors/remote-semantic-ir-causal-sources.v2.json
docs/contracts/actors/remote-semantic-ir-schema-engine.v1.json
scripts/release/v1_0/p74_exact_draft202012_v1.py
scripts/release/v1_0/validate-remote-semantic-contracts.py
```

Those four paths prove only `STRUCTURAL_BASELINE_NONPROMOTABLE`. They apply the
persisted schema, close every opcode field and bind one descriptor-captured
planning generation. They are not either future interpreter, the production
schema coordinator or V1-073D/E evidence.

The v2 causal contract has exactly 48 sorted required rows under the v3 digest
domain. It includes P108, P117, P156, P157, P160 and P161 as live adjudication
inputs. A present P31 join resolves `HEAD^{commit}` before and after complete
capture through sanitized Git on the same retained root descriptor and compares
both values with `baseline_head`; syntax-only or caller-supplied HEAD values are
not evidence. The v1 evidence profile requires an in-root no-follow `.git`
directory; worktree gitfiles use a standalone release clone or a successor.

The resolver has an empty inherited environment with
`GIT_NO_LAZY_FETCH=1`, empty `GIT_ALLOW_PROTOCOL` and
`GIT_PROTOCOL_FROM_USER=0`; command configuration sets
`protocol.allow=never`. An absent local commit object cannot consult a promisor,
remote helper or network and cannot mutate any `.git` file bytes. Every Git child owns
a new process group; timeout and oversized-output cancellation kill the group
and reap its leader before returning a typed rejection.

Reports expose three non-overloaded counts:

```text
causal_base_file_count=48
causal_optional_join_file_count=0|1
causal_captured_file_count=base+optional
```

The receipt-placement owner is machine-closed to `OUTER_AUTHORITY_ONLY`.
P164 prereview digest
`d65e9731350a942742659fa773cc85502676ef7a2ac536adae827b362b6d28f8`
is the rejection input that required these boundaries.

The workflow-local semantic renderer is an audit and migration input. It is
not the production authority. `tools/cmd/p74-authority` becomes the sole
canonical producer.

## 5. Schema engine

The Go coordinator pins:

```text
module=github.com/santhosh-tekuri/jsonschema/v6
version=v6.0.2
origin_commit=29cbed948d24a04700eb94436416b18a07953b71
module_sum=h1:KRzFb2m7YtdldCEkzs6KqmJw4nqEVZGK7IN2kJkjTuQ=
go_mod_sum=h1:JXeL+ps8p7/KNMjDQk3TCwPpBy0wYklyWTfbkIzdIFU=
module_zip_sha256=fe5eb88614e560d2072d1f95708ac217b6cb047789531ad633114ec277338635
go_mod_sha256=48f5e138633d4d85be9f6cd447e2db32aabd00e530a00a45985695af5e0372e5
```

The engine uses Draft 2020-12 explicitly, enables format and content
assertions, disables network/resource loading and resolves every reference
from retained in-memory resources. Meta-schema compilation precedes instance
validation. The module zip, module files and transitive sums are causal inputs.

The current planning verifier uses the separate repository-owned engine
`tetra.p74.exact-draft2020-12-engine.v1`, whose raw source digest and closed
keyword profile are pinned in
`remote-semantic-ir-schema-engine.v1.json`. This is intentional diversity, not
a substitute product engine: V1-073B must still use the exact Go module above,
and V1-073D must compare the two production-independent semantic outcomes.

## 6. Complete opcode consumption

An opcode row has exactly these 14 fields:

```text
code
name
immediate
immediate_id
min_children
max_children
child_rule
result_rule
operand_rule
effect_floor
effect_rule
ownership
ownership_rule
remote
```

Both implementations reject an extra, missing or unrecognized field. They
independently validate code/name uniqueness, immediate name-to-ID equality,
child bounds, operand/result typing, effect floor and rule, ownership set and
rule, and remote disposition.

## 7. RemoteSemanticOutcomeV1

The outcome uses big-endian encoding. The fixed header is 192 bytes.

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 8 | ASCII `T4RSOV1\0` |
| 8 | 2 | ABI, exactly 1 |
| 10 | 2 | header bytes, exactly 192 |
| 12 | 1 | status: `ACCEPT=1`, `REJECT=2` |
| 13 | 1 | frozen ownership value |
| 14 | 2 | failure class |
| 16 | 2 | kind: rule 1, frontend 2, graph 3, receiver 4 |
| 18 | 2 | program ID, or zero outside a program |
| 20 | 2 | failing instruction ordinal, or zero |
| 22 | 2 | zero |
| 24 | 4 | exact effect bits |
| 28 | 4 | flags, exactly zero |
| 32 | 32 | result TypeKey digest |
| 64 | 32 | fixture digest |
| 96 | 32 | EnvironmentV1 digest |
| 128 | 4 | cleanup row count |
| 132 | 4 | emitted row count |
| 136 | 8 | body bytes |
| 144 | 32 | body SHA-256 |
| 176 | 16 | zero |

The body encodes cleanup rows as
`BE32(row_bytes) || canonical_cleanup_action`. Emitted rows encode
`BE16(kind) || BE16(0) || BE32(ordinal) || BE32(payload_bytes) || payload`.

For `ACCEPT`, the failure tuple is zero and the result digest is nonzero. For
`REJECT`, failure class is nonzero and result, ownership, effects, counts and
body are zero. Trailing bytes, nonzero reserved bytes, count mismatch or body
digest mismatch reject.

Failure classes are closed:

```text
1 CAPTURE
2 FRAMING
3 JSON_SCHEMA
4 OPCODE_CONTRACT
5 ENVIRONMENT
6 RULE_VM
7 FRONTEND_SELECTOR
8 FRONTEND_VM
9 CLEANUP_DERIVATION
10 HIR_REENCODE
11 GRAPH_CLOSURE
12 RECEIVER_JOIN
13 RESOURCE_LIMIT
14 INTERNAL_HARNESS
```

Class 14 fails the evidence run. It is never a successful negative fixture.

## 8. Fixture contract

Every fixture contains exactly:

```text
fixture_id
fixture_kind
program_category
program_id
program_ref
polarity
base_environment
base_environment_sha256
fault_axis
mutation
expected_failure_class
coverage_obligations
```

`fixture_kind` is `RULE`, `FRONTEND`, `GRAPH` or `RECEIVER`. `polarity` is
`POSITIVE` or `SINGLE_FAULT`. Mutation contains operator, JSON pointer,
before-digest and operand.

The corpus contains a positive fixture for all 145 rule programs and all 68
frontend programs. Each applicable fault axis has exactly one isolated
negative. The mutation verifies its before-digest, changes one declared axis
and must produce the exact failure class. A setup exception fails the harness.

The 14 stored SemanticHIR trees become derived outputs from the current 37
shape rows and 68 selectors. They are not accepted as independent examples.

## 9. Interpreter independence

The Go interpreter owns typed Go structures, strict token parsing, checked
arithmetic, complete opcode dispatch, the rule VM, frontend projection,
cleanup derivation, graph/SCC/root closure and receiver join.

The Python interpreter independently owns the JSON parser, type algebra,
checked arithmetic, opcode dispatch, VM, selectors, cleanup, encoder and graph
replay.

The only shared inputs are versioned contract bytes. Neither implementation
imports the other, the workflow renderer, generated evaluator code, expected
verdict files or a shared semantic library. Both emit complete outcome streams
and the coordinator compares the streams byte for byte.

## 10. Retained-fd snapshot protocol

1. Open the repository root once as a directory descriptor.
2. Resolve every path with `openat2` using `RESOLVE_BENEATH`,
   `RESOLVE_NO_SYMLINKS` and `RESOLVE_NO_MAGICLINKS`.
3. Open with `O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK`.
4. Require a regular file, link count one, expected owner, no group/other
   write bit and the declared size bound.
5. Read bytes once and compare device, inode, mode, UID, link count, size,
   mtime and ctime before and after the read.
6. Copy captured bytes to a memfd sealed against write, grow, shrink and seal
   changes.
7. Give duplicated read-only descriptors for the same sealed objects to both
   interpreters.
8. Retain the original descriptors until both executions complete.
9. Before acceptance, replay descriptor identity, descriptor-relative reopen
   and raw hash for the complete ordered set.
10. Install the manifest and generation receipt last.

Text authorities require strict UTF-8, no BOM, NUL or CR, LF endings and a
terminal LF. JSON rejects duplicate keys and trailing tokens. Markdown parsing
covers the whole document and requires one exact marker, heading, opener and
closer with no surplus authority-looking block.

## 11. Typed causal manifest

The manifest has at most 512 entries and 4,096 edges. Entries are sorted by
UTF-8 `entry_id`; edges by `(from,to,relation)`.

Entry roles are `DECISION`, `SEMANTIC_AUTHORITY`, `SOURCE`, `PRODUCER`,
`VALIDATOR`, `SCHEMA_ENGINE`, `FIXTURE`, `GENERATED_OUTPUT` and
`EVIDENCE_CONSUMER`. Locations are repository or Go module. Capture kinds are
whole file, exact fence, heading range and module zip.

Every entry includes location, selector, raw byte count/hash, selected byte
count/hash and generator. Relations are `CONSUMES`, `PROJECTS`, `GENERATES`,
`VALIDATES`, `EXECUTES`, `DERIVES`, `BINDS`, `PINS` and `INVALIDATES`.

The manifest includes all current P102 inputs, the exact P61 fence, the exact
Actor-distribution selected range, scalar/Memory/Actor/Wire/Island/release
sources, FunctionContract and release-contract sources, both interpreters,
coordinator, wrapper, schemas, fixtures, goldens, toolchain and outputs.

The manifest does not contain its own aggregate. The receipt is:

```text
SHA256(
  "tetra.actor.remote-authority-generation.v1\0"
  || raw32(manifest_file_sha256)
  || each ordered UTF8(entry_id) || NUL
     || raw32(raw_sha256) || raw32(selected_sha256)
)
```

This binds the manifest without a self-cycle.

## 12. Resource limits

```text
manifest_entries=512
causal_edges=4096
repository_path_bytes=512
one_authority_file_bytes=33554432
captured_authority_bytes=268435456
retained_original_fds=512
sealed_snapshot_fds=512
fixture_count=65535
one_fixture_or_environment_bytes=8388608
one_outcome_bytes=8388608
vm_steps_per_fixture=1048576
vm_steps_full_corpus=4294967296
rss_per_interpreter_bytes=536870912
combined_rss_bytes=1073741824
elapsed_per_interpreter_seconds=600
network=FORBIDDEN
```

All additions and multiplications use checked u64 arithmetic before read,
allocation or append.

## 13. Roadmap ownership and order

The roadmap uses five deterministic tasks:

1. `V1-073A` materializes the already-frozen schemas, selectors, fixture axes,
   outcome ABI and pins without reopening architecture.
2. `V1-073B` implements the Go interpreter, producer and coordinator.
3. `V1-073C` independently implements the Python interpreter.
4. `V1-073D` executes both, runs the adversarial corpus and derives HIR.
5. `V1-073E` integrates P61/P68/P74 roots, registry and reviewed evidence.

The Go and Python tasks share only the frozen A contracts and may run in
parallel. D requires both. E requires D. Remote lifecycle task `V1-073R`
requires E and no architecture approval.

## 14. Evidence producer and acceptance

The canonical command shape is:

```text
go run -buildvcs=false ./tools/cmd/p74-authority verify \
  --root "${TETRA_INTEGRATION_ROOT}" \
  --manifest \
  docs/contracts/actors/remote-entry-causal-manifest.v1.json \
  --fixtures \
  docs/contracts/actors/remote-semantic-execution-fixtures.v1.json \
  --out "${TETRA_EVIDENCE_ROOT}/actors/remote-entry-executable-closure-v1"
```

Acceptance requires exact schema validation, byte-identical interpreter
outcomes, complete opcode/program/fault coverage, current AST-derived HIR,
unchanged identity replay, the exact P68 join and a fresh nonauthor review with
zero P0/P1 findings.

Two spaced source samples may detect drift but are not causal authority. The
retained-fd transaction is the snapshot proof.

## 15. Failure and rollback

All outputs are built in a private persistent-cache stage. Canonical paths do
not change before validation. The install journal lists task-owned targets and
their exact preimage identities. Receipt and aggregate publish last.

Pre-install failure removes the private stage. Partial-install rollback may
restore a target only while it still equals the installed candidate identity.
Concurrent target drift fails closed without overwriting another writer.
There is no static-only, hash-only, historical-report or prior-receipt
fallback.

P31 uses the stricter create-once profile. Its stage is an anonymous Linux
`O_TMPFILE` inode, not a private pathname. `linkat(AT_EMPTY_PATH)` is the sole
publication point and does not replace an existing target. P31 performs no
pathname unlink during success or failure handling because POSIX provides no
atomic inode-conditioned unlink. A post-link rejection preserves the complete
candidate or a concurrent foreign replacement; neither is accepted until the
public verifier replays current authority. This bounds residue to one final
pathname and eliminates check-to-unlink deletion races.

## 16. Required negative corpus

The implementation rejects:

- every deletion, addition or substitution of each opcode field;
- every wrong JSON type for each opcode field, including unhashable ownership;
- missing, surplus, wrong-type or u32-wide effect/rule registry entries;
- schema required/constant/range/item/reference/property mutations;
- fixture, selector, program, HIR tree and outcome omissions or duplicates;
- harness exceptions presented as semantic failures;
- BOM, CRLF, missing terminal LF, duplicate or malformed fences;
- symlink, hardlink, special file, parent replacement and inode exchange;
- mixed P61, P68, P74, source, producer, validator or schema generations;
- foreign or changing P31 `baseline_head` and a copied root without a Git
  commit-object anchor;
- a P31 named-stage residue, any pathname cleanup call, an unsupported
  anonymous-stage capability, and post-link foreign-inode substitution;
- partial-clone missing HEAD object with a valid promisor, requiring zero lazy
  fetches, protocol/helper execution, network access and object-store writes;
- a descendant retaining Git stdout past timeout, requiring complete process-
  group death and leader reap;
- every missing, surplus, null, scalar, array or wrong-member causal field;
- non-object child/result/operand/ownership definition registries;
- base/optional/captured count substitution or the ambiguous predecessor field;
- every machine-listed forbidden causal-member receipt field and current
  whole-file digest insertion;
- causal orphan, missing edge, duplicate owner, cycle or manifest self-edge;
- resource limit plus one, arithmetic overflow and truncated outcome bodies;
- stale P68 with equal P74, changed P74 with equal P61 and pre-prepare join.

## 17. Compatibility and migration

The existing P102 aggregate is rejected historical evidence. The P74 semantic
root algorithm may retain version 1 only if its exact semantic preimages do not
change. The evidence/capture contract has the separate decision ID above.

Any semantic component, opcode, root, schema or certificate change requires a
complete P61/P68/P74/D24 regeneration. An adapter or report restamp is
forbidden.

## 18. Provenance, review and change control

Inputs:

- P108 independent review SHA-256:
  `d9e90d3d6fdc399782ddfff8d3030fc0f12da5a546df7e6e8a6bf6c3050021c0`;
- P115 packet SHA-256:
  `e8d36dcc742591d3798cbbc4b2175871ffc2f0f920de670330e61a052a7f99ac`;
- current P61 selected-fence SHA-256:
  `dd55e740e9109601792e6c3fd7a7d3afb53ed94c484520796b7a4d19b54eb9c3`.
- this document's normative projection is 789 bytes with SHA-256
  `daf7c08b021a16119ded11d0d298acdad372426845ab52697cce44f4a82db2d6`.

Independent reviewers were `/root/p108_p74_postrepair_review` and
`/root/p115_p74_ideal_repair_r2`. Their identifiers record internal AI review,
not human signatures.

Any schema, opcode, selector, interpreter, module, fixture, outcome, capture,
manifest edge, P61, P68 or D24 input change requires a versioned successor,
fresh independent review and transitive evidence invalidation.

## 19. Normative projection

The following exact LF-terminated block is the compact downstream authority.

<!-- BEGIN REMOTE_ENTRY_EXECUTABLE_EVIDENCE_V1 -->
```text
schema=tetra.actor.remote-entry-executable-evidence.v1
decision=P74-REMOTE-ENTRY-EXECUTABLE-AUTHORITY-EVIDENCE-V1
semantic_parent=P74-REMOTE-ENTRY-EXECUTABLE-CLOSURE-V1
schema_engine=github.com/santhosh-tekuri/jsonschema/v6@v6.0.2
json_schema=https://json-schema.org/draft/2020-12/schema
opcode_fields=14_exact_closed
outcome=T4RSOV1_big_endian_header192
interpreters=go_product,python_independent
shared_evaluator=FORBIDDEN
comparison=COMPLETE_OUTCOME_BYTE_EQUALITY
capture=openat2_retained_fd_sealed_memfd_identity_replay
manifest_entries_max=512
manifest_edges_max=4096
fixture_count_max=65535
vm_steps_per_fixture_max=1048576
rss_per_interpreter_max=536870912
network=FORBIDDEN
install=PRIVATE_STAGE_JOURNAL_RECEIPT_LAST
implementation_state=PLANNED_NOT_IMPLEMENTED
fallback=FORBIDDEN
```
<!-- END REMOTE_ENTRY_EXECUTABLE_EVIDENCE_V1 -->
