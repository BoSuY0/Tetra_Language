# Tetra v1 Authority Materialization V3

Status: `DECIDED`.

Activation: `PENDING_TWO_EXACT_NONAUTHOR_REVIEWS`.

Instance evidence: `false`.

Decision ID: `ADR-P269-AUTHORITY-MATERIALIZATION-V3`.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

This is a technical architecture contract, not a human signature, legal
opinion, credential grant, execution receipt or release permission.

## 1. Canonical identity and provenance

This self-contained successor binds the frozen Materialization ADR to current
accepted A8, Native Toolchain, Kernel-cell producer and schema bytes:

```text
ADR_P269_SHA256=
4a162d3b2a0024b6bc9c972c27ff809af2ace28f311b15692c930da339904fa4
P316_CURRENT_SHA256=
9e3dae305814d4e44d6db495ed106312c9d7372a3b2fc308c067e9631243022f
P345_INTEGRATION_MAP_SHA256=
fbc5eeacab366d4f4d968e69fc2fa44a9d57cf4b3b6906c8ef2a69f4d9130e88
KERNEL_CELL_PRODUCER_V3_SHA256=
d83ada338ae677033ef885fbecda616f88e50cc9c82ed9d7c6bf9eb74e58fdf5
ACCEPTED_A8_CANONICAL_SHA256=
4f27e90dd2f9a815e0be89d25218c2b4108dca001aa6f43d7374937dfdbb310f
ACCEPTED_A8_NONAUTHOR_REVIEW_SHA256=
2efbc9a5d7ef89d7a585f37fa159250911e03465e79a2cbcaba0cd3284bae211
ACCEPTED_NATIVE_CANONICAL_SHA256=
91d26921ffe945ed877abb7f44832d2ccd74a8ac5930880de77a445c14351694
ACCEPTED_NATIVE_CANONICAL_REVIEW_SHA256=
d71e3ce44424a0eb437a845f1fd5687f0d022a84dce54ca3b1fd7caf1b5e9aa2
MATERIALIZATION_V3_SCHEMA_BUNDLE_SHA256=
df768526c4442a3e43789c8629e3288c47049b69c87a9e4c9671ffce834d376e
MATERIALIZATION_V3_SCHEMA_REVIEW_SHA256=
b8e863b6430835e673ab345a4e6affc573b41dce2904ec82c57703c5e6d057d9
ARCHITECTURE_GENERATION=Materialization_V3
EXECUTION_PROFILE=MaterializationExecutionProfileV5
LAUNCHER_SUBSTRATE=TetraAuthorityLauncherSubstrateV4
RUNTIME_FAMILY=DEFERRED_FD_ZERO_RELOC_RUST_GO_FOUR_EXECUTION_V1
```

The schema-bundle preimage is the bytewise path order of
`path || NUL || lowercase_sha256 || NUL`; its exact rows are:

```text
path=docs/contracts/release/materialization-v3/acceptance-binding.v1.schema.json
sha256=3db8fc4d1b8007545659499a89d49a316bfc3f8c5796f0f770d81b3edbc4daf7
path=docs/contracts/release/materialization-v3/execution-receipt.v5.schema.json
sha256=8ee63d4d6b68e944956b0cb80dfeb12c0a9f18df097e7fdba1c4e762fdf5c99e
path=docs/contracts/release/materialization-v3/mutation-registry.v5.schema.json
sha256=2a2603776cf8b82d6fca25f6dd902207e057d5d8750d8faf4233a23fc563f3ad
path=docs/contracts/release/materialization-v3/object-set.v5.schema.json
sha256=245148f8670ceb01480a21d00d71269c55b9d2fe0b06d1eec7568ad23c9a2be1
path=docs/contracts/release/materialization-v3/profile.v5.schema.json
sha256=57eaea7a54b7426c5beebee5f130a9fb1c1fe9e440ee4eea36bd9df431ded6e7
path=docs/contracts/release/materialization-v3/review-receipt.v1.schema.json
sha256=f3c3e5f058e6ab9f7f2f684ad34fc31775a490171a0278f929176fe33f2bd73b
path=docs/contracts/release/materialization-v3/typed-reference.v3.schema.json
sha256=28f6d0bc142b7d2b4c67e9b06b60ca9608dec433efd37f2037008be14a671b41
path=docs/contracts/release/materialization-v3/wire-profile.v1.schema.json
sha256=cdd499a3db0077b1e874c99194999df65049fab2d517ae9eaf6119cf966dcde6
```

## 2. Normative composition and binding rule

Appendix A is the complete frozen ADR-P269 authority. Appendix B is the exact
P345 current-binding map. This preface replaces only stale lifecycle and empty
binding slots: P316 remains immutable history; the accepted kernel producer is
P333 plus the exact P338 replacement regions as accepted by P342 and projected
by the canonical kernel-cell producer digest above; the A8 and Native slots are
the exact canonical bytes above. No historical P318/P322/P325/V1/V2 review,
schema, producer or publication object can satisfy this generation.

## 3. Exact invariants, ownership and failure behavior

One authority launcher owns descriptor admission, immutable object resolution,
execution plan, four isolated execution lanes, mutation campaign, review
assignment, acceptance and publication handoff. Every typed reference binds
the expected kind/version and is accepted only after resolver recomputation of
semantic ID, raw digest and byte length. The object graph has member endpoints,
unique edges, no self-edge or cycle, reconciled roots/counts/topology digest and
deterministic lexical Kahn order. Acceptance requires two distinct non-author
receipts over identical exact subject bytes, both COMPLETE and ACCEPTABLE with
P0=0 and P1=0. All resources and arrays are bounded by the eight schemas and
embedded ADR. Missing, extra, duplicated, reordered, stale, aliased or
digest-substituted authority fails closed before allocation or publication.

## 4. Compatibility and migration

Migration creates new V3/V5 typed objects from frozen bytes and never mutates,
aliases or restamps predecessor objects. Changes to P316, P333, P338, P342,
either accepted capsule, the kernel-cell producer, any schema/domain/preimage,
producer executable, endpoint, review subject or this canonical digest require
a versioned successor and invalidate all typed descendants through G04/G06,
P219/P224/P245, renderer projections and release evidence.

## 5. Negative examples

Reject duplicate or dangling graph edges, self/cyclic graphs, kind/version or
semantic-ID substitution, one receipt used twice, one reviewer used twice,
author self-review, nonzero P0/P1 marked ACCEPTABLE, subject-byte mismatch,
stale P316 or V1/V2 authority, missing one of six kernel results or twelve
consumer equalities, an undeclared FD/path/environment input, and any attempt
to present this design record as build, KVM, four-lane, 732-result,
qualification, publication, legal or human-approval evidence.

## 6. Review evidence and change control

Activation requires two fresh non-author reviews of identical final canonical
bytes and the same eight-schema bundle. Their detached Todium receipts publish
path, digest, shape, reviewer identity, non-author relation and P0=0/P1=0,
avoiding an impossible self-digest cycle. Any admitted P0/P1 permits one bounded
repair and targeted recheck. P2/P3 does not reopen the frozen design. Future
producer/build/KVM/G04/G06/qualification/publication evidence must bind this
canonical digest and the exact producer, command, schemas, inputs, outputs,
consumer and failure conditions in the embedded contract.

## Appendix A — exact ADR-P269 bytes

# ADR-P269 — Authority Materialization V3

## Decision identity

- Decision ID: `ADR-P269-AUTHORITY-MATERIALIZATION-V3`.
- Architecture generation: `Materialization V3`.
- Execution profile: `MaterializationExecutionProfileV5`.
- Launcher substrate: `TetraAuthorityLauncherSubstrateV4`.
- Runtime family:
  `DEFERRED_FD_ZERO_RELOC_RUST_GO_FOUR_EXECUTION_V1`.
- Status: `DECIDED_PENDING_TWO_NONAUTHOR_REVIEWS`.
- Decision authority:
  `user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.
- ADR author: `/root/p295_p245_v8_exact_reviewer`.
- Nonauthor review slot P321:
  `/root/p300_p219_v2_exact_reviewer`.
- Nonauthor review slot P322:
  `/root/p308_p306_blueprint_critic`.

The design is decided. P321 and P322 must review the final immutable ADR bytes.
Their receipts do not reopen an alternative and no verdict is predicted here.
Production implementation, qualification, publication, human signature, legal
approval, credential use, and external release authorization are not claimed.

## 1. Frozen current-byte basis

Every frozen input was read in full. Its SHA-256 reproduced exactly:

```text
P319_PACKET=
d9804c22932d4c06735bd44d229dc3cee784baf7de45572d91509a581b283574
P310=
7275a8d4d587533b8d5139309acdf2754adf7c5b9a36c34c2cee7a4d24d8370b
P311=
068c13e0977c48ef627ad6091728cc1a39ed967bb22b535bd05b19fc58ddf0f0
P312=
17dc8eca7031e62412570dba49a5cc322243d9c4b0a1611e337825f94270fa63
P315=
7a8c03710962f93ee2f00eecd6ecccb9566a0eb12fd1a0c3e4079cbf8dea223c
P316=
b01aaa16a2f2486e3f94b13969668abde586ef2ed7bc474daa69f9ac77b980f1
P288=
1f9738d6492da5a071bbb438cac285b60809f7440df2266676ff049de9dda5ff
P292=
6f47e21d2bd703df0f8e6c1b0778838a6256674e3f0a52a411c9dad0b80e9429
ROOT_SECCOMP_LANDLOCK=
9c6f60b4506ed11ca0936383be1e03500712d0e76aa270e31f043517fe236757
ROOT_PARENTAGE_SCM=
d3620201bd40b7f42ac3b11698c7e57f2e63e62eccd26f6b38538e25d1da5fe6
ROOT_SIGNED_KERNEL_CELLS=
81c2386376fcb23a9287e85be2490e21b52699c82fd298e15232c5a736812251
ROOT_TOOLCHAINS=
b71c05bc3717e12a20937dce2ce23dcea75ceb262bd351fec4780ffa83de0919
ROOT_GO_CLONE=
c6c9f6c9a11ce75486d775436953f966872b684e7281611e5d99971a20c09557
```

The independent predecessor agents were:

```text
/root/p299_author_runtime_architect
/root/p295_p245_v8_exact_reviewer
/root/p308_p306_blueprint_critic
```

They authored or reviewed predecessor proposals. They did not sign this ADR or
qualify a future implementation. P321 and P322 are the exact fresh ADR review
slots named above.

The repository observation before this ADR's sole write was:

```text
HEAD=72d0c0f6646b8c0e08b45cac2852f735ffd28a09
branch=main
graphify_commit=72d0c0f6
dirty_status_rows=135
user_owned_deleted_dumps=6
```

Graphify matches HEAD for navigation. Direct file inspection remains the basis
for contract claims. No pre-existing dirty byte or deletion is changed here.

## 2. Problem

The repository has no canonical Materialization V3 runtime architecture, no
production coordinator or target, no executable V5 schemas, no exact semantic
frame ABI, and no qualified kernel or mutation result set. Predecessor memos
select the same strong Rust-plus-Go family but disagree about topology,
capability transfer, relocation, Go entry, Go clone TLS, mutation cardinality,
typed references, durability, and profile identity.

Leaving any disagreement to an implementation agent would make that agent an
undeclared architect. Treating a report as authority by citation would make
historical prose substitute for versioned bytes. Treating missing future runs
as an architecture defect would incorrectly move a technical choice to a user.

This ADR closes all design choices, defines prospective producers and evidence,
and preserves qualification as a later machine-checkable state.

## 3. Current observed state

1. `docs/architecture/authority_materialization_v3.md` does not exist.
2. `tools/authority/materialization/` does not exist.
3. No Materialization V3 schema set exists under `docs/contracts/release/`.
4. No source-built Rust or Go authority target exists.
5. No versioned Go authority-runtime patch exists.
6. No C0, B1, or S2 literal filter table exists.
7. No direct-child launcher, cgroup controller, or rights protocol exists.
8. No four-spool transaction or dual comparator exists.
9. No 719-source or 732-result registry exists as canonical product bytes.
10. No signed ABI-8, ABI-9, or ABI-10 behavior receipt exists.
11. The current Eco materialization validator is a different product contract.
12. Current native-toolchain prose still has stale Rust descendants.
13. P314 is an authoring-capsule proposal, not A8-PRODUCT qualification.
14. P310 through P316 are review evidence, not canonical implementation bytes.
15. All implementation and production evidence in this ADR is prospective.

## 4. Hard constraints

1. The full v1 semantic subject is not narrowed.
2. Rust and Go independently reconstruct the complete subject.
3. Two live seeds run per engine and all four complete streams are equal.
4. There is no majority, fallback, CPython, or alternate accepting runtime.
5. Each lane has one direct namespace-PID-1 child and one pidfd.
6. Constructor and target are successive exec images of that direct child.
7. The coordinator is the only parent, signal owner, waiter, and reaper.
8. No semantic input capability exists before verified target READY.
9. One atomic seqpacket carries one manifest and at most 120 role FDs.
10. Rust ET_DYN and Go ET_EXEC have zero load-time relocations.
11. Machine state is closed before either runtime or initial-stack parse.
12. C0, B1, and S2 are literal monotonic predicate sets.
13. RAM, swap, tasks, address space, descriptors, bytes, and time are bounded.
14. Four complete streams remain durable fs-verity instances.
15. Two source-disjoint comparators replay every byte and EOF.
16. All 575 predecessor, 68 P311, and 76 P312 source IDs remain distinct.
17. Exactly 719 source IDs and 732 result rows exist.
18. Materialization and P219 share no execution-profile instance or report.
19. Strict-JCS references bind kind, version, ID, bytes, digest, and length.
20. ABI 8, 9, and 10 use signed source-causal real-kernel cells.
21. Rust 1.97.1 is the only terminal Rust compiler.
22. Any producer or contract change invalidates all typed descendants.
23. Failure is deterministic, non-destructive, and cannot widen a profile.
24. No technical choice is delegated to a user or implementation agent.

## 5. Affected contracts and path classification

### 5.1 Current evidence paths

The frozen paths above are `Existing / evidence-only`. They remain immutable.
The six deleted `dumps/*` paths are user-owned and outside this ADR.

### 5.2 New canonical and schema paths

The following paths are `New`:

```text
docs/architecture/authority_materialization_v3.md
docs/contracts/release/materialization-v3/object-set.v5.schema.json
docs/contracts/release/materialization-v3/typed-reference.v3.schema.json
docs/contracts/release/materialization-v3/profile.v5.schema.json
docs/contracts/release/materialization-v3/wire-profile.v1.schema.json
docs/contracts/release/materialization-v3/mutation-registry.v5.schema.json
docs/contracts/release/materialization-v3/execution-receipt.v5.schema.json
docs/contracts/release/materialization-v3/review-receipt.v1.schema.json
docs/contracts/release/materialization-v3/acceptance-binding.v1.schema.json
toolchains/kernel/materialization_landlock_cell.config
toolchains/patches/go/go1.26.5/tetra-authority-runtime-v1.patch
```

### 5.3 New implementation paths

The following paths are `New`:

```text
tools/authority/materialization/schema-gen/
tools/authority/materialization/profile-gen/
tools/authority/materialization/go-patch-gen/
tools/authority/materialization/kernel-cell/
tools/authority/materialization/coordinator/
tools/authority/materialization/constructor/
tools/authority/materialization/rust-target/
tools/authority/materialization/go-target/
tools/authority/materialization/filter-gen-rust/
tools/authority/materialization/filter-gen-go/
tools/authority/materialization/comparator-rust/
tools/authority/materialization/comparator-go/
tools/authority/materialization/mutation-runner/
tools/authority/materialization/qualification/
tools/cmd/validate-authority-materialization-v3/
scripts/release/v1_0/materialize-authority-v3.sh
```

### 5.4 Generated outputs

The following paths are `Generated` and never hand-edited:

```text
docs/generated/authority-materialization-v3.json
reports/release/v1_0/materialization-v3/source-locks/
reports/release/v1_0/materialization-v3/builds/
reports/release/v1_0/materialization-v3/kernel-cells/
reports/release/v1_0/materialization-v3/executions/
reports/release/v1_0/materialization-v3/spools/
reports/release/v1_0/materialization-v3/comparators/
reports/release/v1_0/materialization-v3/mutations/
reports/release/v1_0/materialization-v3/qualification/
```

### 5.5 External capture inputs

The following are `External capture` inputs, not mutable selectors:

- official Rust 1.97.1 manifest and source archive;
- official Go 1.26.5 source archive and exact upstream tag bytes;
- signed Linux v7.0, v7.1, and v7.2-rc3 Git objects;
- the two official Linux remotes required by the kernel-cell profile; and
- the accepted Intel and AMD KVM host capability instances.

Every capture becomes a content-addressed typed object before a build.

## 6. Alternatives and weighted adjudication

Scores are zero through ten. Weights are exactly
`25/20/12/10/9/7/7/4/4/2`. Maximum is 1,000.

| Option | C25 | S20 | V12 | O10 | B9 | A7 | E7 | P4 | M4 | I2 | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| A P310 mounted/nested | 5 | 4 | 9 | 3 | 5 | 6 | 5 | 7 | 6 | 7 | 531 |
| B P312 sequential/monitor | 9 | 9 | 10 | 8 | 10 | 8 | 9 | 6 | 7 | 5 | 876 |
| C P315 dedup successor | 8 | 8 | 9 | 10 | 9 | 7 | 8 | 9 | 8 | 4 | 830 |
| D P316 direct predecessor | 9 | 9 | 10 | 10 | 10 | 9 | 9 | 9 | 8 | 4 | 917 |
| E root-corrected V3 | 10 | 10 | 10 | 10 | 10 | 10 | 10 | 9 | 8 | 3 | **974** |

`C` is correctness and memory safety. `S` is security. `V` is complete v1
semantics. `O` is singular ownership. `B` is bounded deterministic failure.
`A` is ABI and migration. `E` is machine evidence. `P` is performance. `M` is
maintenance. `I` is implementation cost.

Option E is selected. It retains P316's strongest atomic and direct topology,
integrates P312 hardening, preserves all provenance rows, and corrects Go's
actual TLS-bearing clone syscall. Its higher implementation cost cannot defeat
higher-priority correctness, security, or verifiability.

## 7. Selected design and version boundary

The exact accepting values are:

```text
architecture=AUTHORITY_MATERIALIZATION_V3
runtime_family=DEFERRED_FD_ZERO_RELOC_RUST_GO_FOUR_EXECUTION_V1
execution_profile=MATERIALIZATION_EXECUTION_PROFILE_V5
launcher_substrate=TETRA_AUTHORITY_LAUNCHER_SUBSTRATE_V4
object_set=MATERIALIZATION_AUTHORITY_OBJECT_SET_V5
wire_profile=MATERIALIZATION_WIRE_PROFILE_V1
```

Rust `no_std` and source-disjoint Go reconstruct the same semantic subject.
Rust-A and Rust-B run first. Go-A and Go-B run only after the Rust pair is
complete and equal. All six pairwise stream comparisons must pass under each
of two comparators. No successful subset can rescue a failed lane.

V3 is the architecture generation. V5 versions the execution and identity
profile after predecessor corrections. V4 versions the shared low-level
launcher substrate. These numbers are different typed axes and never alias.

## 8. Strict-JCS identity system

### 8.1 Common envelope

Every metadata object has exactly these keys:

```text
schema
version
object_kind
payload
nonclaims
object_id
```

Metadata bytes are strict RFC 8785 JCS with no terminal LF. Keys serialize in
JCS order. Duplicate or unrecognized keys, malformed UTF-8, non-NFC strings,
floats, negative zero, unpaired surrogates, and noncanonical bytes reject.

`version` is four lowercase hexadecimal digits. Payload integers use exact
width strings:

```text
u8=2 lowercase hex digits
u16=4 lowercase hex digits
u32=8 lowercase hex digits
u64=16 lowercase hex digits
SHA-256=64 lowercase hex digits
```

Every object has this exact `nonclaims` array in this exact order:

```text
NOT_A_HUMAN_SIGNATURE
NOT_A_LEGAL_APPROVAL
NOT_EXTERNAL_PUBLICATION_AUTHORIZATION
NOT_CREDENTIAL_AUTHORITY
```

For object kind `K`, its registry row supplies one exact ASCII schema/domain
`D`. Define:

```text
body=JCS({schema,version,object_kind,payload,nonclaims})
object_id=SHA256(ASCII(D)||U8(0)||U64BE(len(body))||body)
```

The complete object including `object_id` is then JCS-serialized. A caller ID
is always recomputed. No object contains itself, its final path, a future
receipt, a descendant acceptance bit, or its own raw-content digest.

### 8.2 Typed references

`TypedIdentityReferenceV3` has exactly:

```text
schema
reference_version
object_kind
object_version
object_id
raw_content_sha256
byte_length_u64hex
```

Exact constants are:

```text
schema=tetra.materialization.typed-identity-reference.v3
reference_version=0003
```

The reference binds kind, version, recomputed semantic ID, SHA-256 of complete
JCS bytes, and a 16-hex-digit byte length. All five resolved properties must
match one immutable object. A path, basename, naked digest, report label, or
mutable selector cannot substitute.

### 8.3 Closed object-kind registry

Each schema string below is also its unique ID domain.

| Kind | Schema and domain |
| --- | --- |
| `SourceLockV1` | `tetra.materialization.source-lock.v1` |
| `ToolchainBindingV3` | `tetra.materialization.toolchain-binding.v3` |
| `UapiBindingV1` | `tetra.materialization.uapi-binding.v1` |
| `KernelCellV1` | `tetra.materialization.kernel-cell.v1` |
| `SourceClosureV1` | `tetra.materialization.source-closure.v1` |
| `BuildIdentityV1` | `tetra.materialization.build-identity.v1` |
| `GoRuntimePatchProfileV1` | `tetra.materialization.go-patch.v1` |
| `RawEntryProfileV3` | `tetra.materialization.raw-entry.v3` |
| `FilterProfileV3` | `tetra.materialization.filter-profile.v3` |
| `LandlockProfileFamilyV2` | `tetra.materialization.landlock.v2` |
| `CgroupProfileV2` | `tetra.materialization.cgroup-profile.v2` |
| `WireProfileV1` | `tetra.materialization.wire-profile.v1` |
| `LimitProfileV2` | `tetra.materialization.limit-profile.v2` |
| `ComparatorProfileV1` | `tetra.materialization.comparator-profile.v1` |
| `RetentionProfileV1` | `tetra.materialization.retention-profile.v1` |
| `MutationRegistryV5` | `tetra.materialization.mutation-registry.v5` |
| `ExecutionProfileV5` | `tetra.materialization.execution-profile.v5` |
| `RoleContentBindingV1` | `tetra.materialization.role-content.v1` |
| `RoleFdManifestV1` | `tetra.materialization.role-fd-manifest.v1` |
| `SemanticRoleRegistryV1` | `tetra.materialization.semantic-roles.v1` |
| `SemanticFramePlanV1` | `tetra.materialization.frame-plan.v1` |
| `CorePlanV5` | `tetra.materialization.core-plan.v5` |
| `SeedSetV3` | `tetra.materialization.seed-set.v3` |
| `InvocationPlanV5` | `tetra.materialization.invocation-plan.v5` |
| `OuterLaunchPlanV5` | `tetra.materialization.outer-plan.v5` |
| `SetupObservationV1` | `tetra.materialization.setup-observation.v1` |
| `TargetReadyObservationV1` | `tetra.materialization.target-ready.v1` |
| `CgroupObservationV2` | `tetra.materialization.cgroup-observation.v2` |
| `LaneExecutionV5` | `tetra.materialization.lane-execution.v5` |
| `SpoolBindingV1` | `tetra.materialization.spool-binding.v1` |
| `ComparatorReceiptV1` | `tetra.materialization.comparator-receipt.v1` |
| `EqualityReceiptV2` | `tetra.materialization.equality-receipt.v2` |
| `MutationResultV5` | `tetra.materialization.mutation-result.v5` |
| `ConstructionQualificationV5` | `tetra.materialization.qualification.v5` |
| `AssignmentReplayV1` | `tetra.materialization.assignment-replay.v1` |
| `PublicationBindingV1` | `tetra.materialization.publication.v1` |
| `ArchitectureReviewReceiptV1` | `tetra.materialization.arch-review.v1` |
| `ArchitectureAcceptanceV1` | `tetra.materialization.arch-acceptance.v1` |

### 8.4 Exact payload keys

`SourceLockV1.payload` has exactly:

```text
source_role source_uri source_version capture_policy bytes_u64hex
raw_sha256 archive_tree_sha256 signature_binding source_lock_status
```

`ToolchainBindingV3.payload` has exactly:

```text
toolchain_role source_lock predecessor_stage build_recipe environment
compiler_identity linker_identity runtime_identity regression_set status
```

`UapiBindingV1.payload` has exactly:

```text
kernel_source_lock architecture header_rows documentation_rows
constant_rows layout_rows shared_uapi_sha256 status
```

`KernelCellV1.payload` has exactly:

```text
cell_id signed_tag tag_object commit tree expected_abi source_lock
config_binding build_identity vmlinux_binding bzimage_binding
initramfs_binding qemu_binding host_profile boot_log_binding
abi_query errata_query behavior_results status
```

`SourceClosureV1.payload` has exactly:

```text
closure_role source_rows generated_rows patch_rows forbidden_rows
ordered_merkle_root member_count_u32hex total_bytes_u64hex status
```

`BuildIdentityV1.payload` has exactly:

```text
build_role source_closure toolchain_binding uapi_binding command_argv
environment working_directory output_binding elf_profile disassembly_binding
reproducibility_rows status
```

`GoRuntimePatchProfileV1.payload` has exactly:

```text
go_source_lock patch_plan generator_build owned_files owned_symbols
source_anchors thread_ceiling_u16hex startup_closure forbidden_closure
patch_binding applied_tree_binding mutation_rows status
```

`RawEntryProfileV3.payload` has exactly:

```text
runtime_role architecture initial_signal_profile initial_fd_profile
instruction_profile scratch_bytes_u64hex successful_syscalls failure_edge
stack_parse_boundary parent_guard relocation_policy status
```

`FilterProfileV3.payload` has exactly:

```text
runtime_role uapi_binding c0_rows b1_rows s2_rows decoded_rows
subset_proof default_action special_actions pointer_classes generator_receipts
filter_byte_bindings status
```

`LandlockProfileFamilyV2.payload` has exactly:

```text
uapi_binding abi_rows errata_policy ruleset_rows rule_rows tsync_policy
future_abi_policy kernel_cells negative_rows status
```

`CgroupProfileV2.payload` has exactly:

```text
controller_version pair_rows leaf_rows delegation_policy placement_policy
observation_keys arithmetic_policy terminal_policy negative_rows status
```

`WireProfileV1.payload` has exactly:

```text
setup_record ready_record release_record semantic_frame terminal_payload
error_record endian_policy uapi_layout state_machine negative_rows status
```

`LimitProfileV2.payload` has exactly:

```text
descriptor_limits file_limits elf_limits memory_limits task_limits
root_limits stream_limits diagnostic_limits control_limits deadline_limits
rlimit_rows retention_limits arithmetic_policy status
```

`ComparatorProfileV1.payload` has exactly:

```text
comparator_role source_closure build_identity input_roles buffer_bytes_u64hex
pair_rows byte_policy eof_policy forbidden_dependencies receipt_schema status
```

`RetentionProfileV1.payload` has exactly:

```text
reservation_bytes_u64hex spool_roles spool_limit mutation_limit stderr_limit
receipt_limit fsverity_profile crash_states quarantine_profile rename_profile
parent_fsync_policy status
```

`MutationRegistryV5.payload` has exactly:

```text
origin_sets source_rows execution_expansions expected_source_count_u64hex
expected_result_count_u64hex duplicate_policy skip_policy result_schema status
```

`ExecutionProfileV5.payload` has exactly:

```text
runtime_family launcher_substrate toolchains sources builds raw_entries
filters landlock cgroups wire limits comparators retention mutations
semantic_roles compatibility_boundary status
```

`RoleContentBindingV1.payload` has exactly:

```text
ordinal_u16hex role_id_u16hex semantic_kind content_binding instance_binding
bytes_u64hex raw_sha256 fsverity_algorithm_u16hex fsverity_digest
flags_u32hex fd_flags_u32hex status
```

`RoleFdManifestV1.payload` has exactly:

```text
subject_manifest_id rows row_count_u16hex total_bytes_u64hex
ordered_rows_sha256 status role_fd_manifest_id
```

`SemanticRoleRegistryV1.payload` has exactly:

```text
role_rows reserved_rows terminal_role_u16hex registry_sha256 status
```

`SemanticFramePlanV1.payload` has exactly:

```text
subject_manifest_id semantic_role_registry frame_rows
data_frame_count_u32hex total_frame_count_u32hex
total_payload_bytes_u64hex ordered_rows_sha256 status
```

`CorePlanV5.payload` has exactly:

```text
execution_profile subject_manifest role_fd_manifest semantic_frame_plan
source_subjects toolchain_set build_set filter_set kernel_cell_set
limit_profile mutation_registry compatibility_nonclaims core_plan_status
```

`SeedSetV3.payload` has exactly:

```text
bootstrap_subject_manifest_id core_plan epoch_u8hex seed_rows
distinct_nonzero_proof seed_set_status
```

`InvocationPlanV5.payload` has exactly:

```text
execution_nonce core_plan subject_manifest role_fd_manifest target_build
b1_filter s2_filter runtime_role_u8hex replica_lane_u8hex epoch_u8hex seed
expected_parent_pid_u32hex invocation_digest_q status
```

`OuterLaunchPlanV5.payload` has exactly:

```text
core_plan execution_nonce seed_set invocation_rows pair_order
deadline_profile cgroup_profile outer_plan_status
```

`SetupObservationV1.payload` has exactly:

```text
invocation map_binding namespace_binding cgroup_binding fd_binding
constructor_binding signal_binding setup_frames terminal_status
```

`TargetReadyObservationV1.payload` has exactly:

```text
invocation ready_record ready_record_sha256 c0_binding b1_binding s2_binding
fd_bitmap task_count_u16hex memory_cap_u64hex relocation_count_u32hex status
```

`CgroupObservationV2.payload` has exactly:

```text
invocation mount_id inode parent controllers values_before values_after
placement memory_current memory_peak memory_events memory_events_local
pids_current pids_events cgroup_events cpu_stat status
```

`LaneExecutionV5.payload` has exactly:

```text
invocation setup_observation target_ready release_observation
cgroup_observation stdout_binding stderr_binding pidfd_terminal wait_receipt
exit_status spool_binding lane_status
```

`SpoolBindingV1.payload` has exactly:

```text
spool_role lane_execution bytes_u64hex raw_sha256 content_binding
instance_binding fsverity_algorithm_u16hex fsverity_digest mode_u16hex
complete_stream_observation status
```

`ComparatorReceiptV1.payload` has exactly:

```text
comparator_profile comparator_build spool_rows pair_results
buffer_bytes_u64hex bytes_compared_u64hex eof_results receipt_status
```

`EqualityReceiptV2.payload` has exactly:

```text
spool_rows comparator_receipts all_six_pairs_equal terminal_eof_equal
semantic_stream_sha256 equality_status
```

`MutationResultV5.payload` has exactly:

```text
source_id execution_id result_id origin fixture expected_class expected_detail
actual_class actual_detail kernel_cell runtime_role filter_profile
assertion_identity stdout_binding stderr_binding terminal_binding status
```

`ConstructionQualificationV5.payload` has exactly:

```text
execution_profile outer_plan lane_executions equality_receipt
mutation_result_set kernel_cell_set gate_results reviewer_boundary
qualification_status
```

`AssignmentReplayV1.payload` has exactly:

```text
assignment_identity qualification raw_object_set replayed_edges
recomputed_ids recomputed_digests recomputed_lengths replay_status
```

`PublicationBindingV1.payload` has exactly:

```text
assignment_replay qualification transaction_id candidate_binding
incumbent_observation rename_flags_u32hex parent_fsync_receipt
canonical_binding publication_status
```

`ArchitectureReviewReceiptV1.payload` has exactly:

```text
packet_id reviewer_agent_id reviewer_assignment adr_path adr_sha256
adr_bytes_u64hex adr_lf_u64hex adr_max_line_u64hex adr_mode_u16hex
finding_set p0_count_u32hex p1_count_u32hex p2_count_u32hex verdict status
```

`ArchitectureAcceptanceV1.payload` has exactly:

```text
decision_id adr_path adr_sha256 adr_bytes_u64hex adr_lf_u64hex
p321_review p322_review acceptance_rule accepted_profile status
```

### 8.5 Typed DAG

The validator loads every referenced byte before execution and runs
deterministic Kahn order with lexical `object_id` tie-break. Required layers are:

```text
source locks, trust roots, toolchains, UAPI, signed kernel cells
-> source closures, Go patch profile, builds
-> raw-entry, filter, Landlock, cgroup, wire, limit profiles
-> comparator, retention, mutation, execution profiles
-> role contents, role manifest, semantic-role registry, frame plan
-> core plan
-> seed set
-> four invocation plans
-> outer launch plan
-> setup, READY, and cgroup observations
-> four lane executions and four spool bindings
-> two comparator receipts
-> equality receipt
-> 732 mutation results
-> construction qualification
-> first-assignment replay
-> no-replace publication binding
```

Cycle count is zero. Dangling, duplicate-edge, kind-mismatched, version-drifted,
self, future, descendant, acceptance-bit, or raw-path edges reject.

## 9. Producer and consumer registry

Every prospective producer runs with `env -i`, a typed A8-PRODUCT executable,
an exact argv array, no ambient `PATH`, no network after capture, umask `077`,
and a private bounded working directory. A producer emits one closed JCS
receipt even on failure. Text logs are diagnostics only.

### PR00 — schema and profile producer

```text
source=tools/authority/materialization/schema-gen/
inputs=ADR final bytes, ArchitectureAcceptanceV1
command=materialization-schema-gen --adr <fd3> --out-dir <fd4>
outputs=all materialization-v3 schemas and closed enum registries
bound=16777216 output bytes, 4096 files
failure=SCHEMA/MISMATCH or CAPACITY/BOUND
consumer=validators, profile generators, renderer
```

### PR01 — Go authority-runtime patch producer

```text
source=tools/authority/materialization/go-patch-gen/
inputs=Go 1.26.5 source lock, patch plan, two exact source-file digests
command=go-patch-gen --source <fd3> --plan <fd4> --patch <fd5>
outputs=exact patch, applied-tree manifest, source-anchor receipt
bound=1048576 patch bytes, 64 touched files, fuzz=0
failure=TOOLCHAIN/STALE_SOURCE or SOURCE_DISJOINTNESS/MISMATCH
consumer=Go toolchain build and Go target build
```

### PR02 — official source capture producer

```text
source=tools/authority/materialization/kernel-cell/source-capture
inputs=exact source-lock row, two official remote identities, trust root
command=source-capture --lock <fd3> --cas <fd4> --network-once
outputs=normalized archive, object manifest, signature receipt
bound=one tag graph per invocation, no submodule, no credential helper
failure=TOOLCHAIN/INTEGRITY or KERNEL_CELL/STALE_SOURCE
consumer=toolchain and kernel builders
```

### PR03 — kernel-cell producer

```text
source=tools/authority/materialization/kernel-cell/
inputs=source archive, A8 GCC/binutils, config fragment, initramfs inputs
command=kernel-cell build --cell <LL-K8|LL-K9|LL-K10> --out <fd4>
outputs=vmlinux, bzImage, config, System.map, initramfs, build receipt
bound=three cells, two builds per lineage, two lineages
failure=KERNEL_CELL/MISMATCH or RESOURCE/BOUND
consumer=Intel and AMD KVM behavior runner
```

### PR04 — launcher producer

```text
source=coordinator/ plus constructor/
inputs=Rust 1.97.1, UAPI, wire, cgroup, Landlock, retention profiles
command=launcher-build --profile <fd3> --out <fd4>
outputs=coordinator ELF, constructor ELF, source and ELF closures
bound=coordinator 67108864 bytes, constructor 16777216 bytes
failure=ELF_PROFILE/MISMATCH or TOOLCHAIN/STALE_SOURCE
consumer=kernel-cell and four-lane runners
```

### PR05 — Rust target producer

```text
source=tools/authority/materialization/rust-target/
inputs=Rust 1.97.1, UAPI, semantic subjects, raw-entry and filter profiles
command=rust-target-build --profile <fd3> --out <fd4>
outputs=ET_DYN target, source/MIR/object/ELF/disassembly proofs
bound=16777216 ELF bytes, 32 unsafe rows, zero relocations
failure=ELF_PROFILE/RELOCATION or SOURCE_DISJOINTNESS/MISMATCH
consumer=Rust-A and Rust-B lanes
```

### PR06 — Go target producer

```text
source=tools/authority/materialization/go-target/
inputs=patched Go 1.26.5 tree, semantic subjects, entry and filter profiles
command=go-target-build --profile <fd3> --out <fd4>
outputs=ET_EXEC target, source/object/ELF/disassembly/startup proofs
bound=67108864 ELF bytes, eight cumulative runtime tasks
failure=ELF_PROFILE/RELOCATION or FILTER_PROFILE/SOURCE_CLOSURE
consumer=Go-A and Go-B lanes
```

### PR07 — dual literal-filter producer

```text
source=filter-gen-rust/ and filter-gen-go/
inputs=UAPI, exact target sources, disassembly, entry and runtime profiles
command=filter-gen-{rust|go} --closure <fd3> --profile <fd4> --out <fd5>
outputs=decoded predicates, cBPF bytes, subset and source-callsite receipts
bound=4096 cBPF instructions per stage, three stages per runtime
failure=FILTER_PROFILE/VALIDATOR_DISAGREEMENT or FILTER_PROFILE/BOUND
consumer=constructor, targets, mutation runner
```

### PR08 — plan producer

```text
source=tools/authority/materialization/profile-gen/
inputs=accepted profile, role contents, subject manifest, execution nonce
command=profile-gen plan --inputs <fd3> --out <fd4>
outputs=manifest, frame plan, core, seed set, four Q rows, outer plan
bound=120 role rows, 64 frames, epoch search 0 through 255
failure=IDENTITY_DAG/CYCLE or PROTOCOL_FRAME/BOUND
consumer=coordinator and all four targets
```

### PR09 — lane execution producer

```text
source=AuthorityCoordinatorV4
inputs=outer plan, launcher, exact target, role FDs, pair cgroup
syscalls=clone3, pidfd_send_signal, waitid, sendmsg, recvmsg, write, fsync
outputs=setup, READY, cgroup, execution, stderr, and spool objects
bound=two concurrent lanes and every numeric limit in LimitProfileV2
failure=closed MaterializationFailureClassV5 pair
consumer=comparators, mutation runner, qualification
```

### PR10 — comparator producers

```text
source=comparator-rust/ and comparator-go/
inputs=four read-only fs-verity spool FDs, ComparatorProfileV1
command=authority-compare --profile <fd3> --spools <fd4..fd7>
outputs=one ComparatorReceiptV1 per independent comparator
bound=131072-byte buffer, six pairs, exact EOF
failure=COMPARATOR/BYTE_MISMATCH or COMPARATOR/EOF
consumer=EqualityReceiptV2 producer
```

### PR11 — mutation producer

```text
source=tools/authority/materialization/mutation-runner/
inputs=MutationRegistryV5, qualified fixtures, kernel cells, exact profiles
command=mutation-runner --registry <fd3> --results <fd4>
outputs=exactly 732 MutationResultV5 objects
bound=16384 retained bytes per result, no skip and no aggregate
failure=MUTATION/COUNT or MUTATION/EXPECTED_CLASS
consumer=ConstructionQualificationV5
```

### PR12 — qualification producer

```text
source=tools/authority/materialization/qualification/
inputs=all DAG objects through equality and 732 results
command=materialization-qualify --object-set <fd3> --out <fd4>
outputs=ConstructionQualificationV5
bound=one complete DAG, zero unresolved edges, zero failed gate
failure=CONSTRUCTION/INCOMPLETE or IDENTITY_DAG/MISMATCH
consumer=first-assignment replay
```

### PR13 — publication producer

```text
source=AuthorityCoordinatorV4 publication module
inputs=qualification, assignment replay, retained candidate, incumbent state
syscalls=renameat2(RENAME_NOREPLACE), fsync parent
outputs=PublicationBindingV1 or typed collision residue
bound=one attempt ID, one rename, one parent fsync
failure=COLLISION/EXISTS or PUBLICATION/FSYNC
consumer=renderer and release evidence graph
```

### PR14 — renderer consumer

```text
source=scripts/release/v1_0/materialize-authority-v3.sh
inputs=ArchitectureAcceptanceV1 and qualified publication binding
command=materialize-authority-v3.sh --binding <fd3> --repo <fd4>
outputs=canonical architecture projection and generated manifest rows
bound=declared generated paths only, no external publication
failure=STALE_EVIDENCE/DIGEST or PUBLICATION/PATH
consumer=roadmap validators and release evidence
```

The first assignment and renderer consume qualifications. They cannot build,
validate, review, or accept any ancestor in their own preimage.

## 10. Ownership and process topology

### 10.1 Single owners

`AuthorityCoordinatorV4` is a source-causal Rust 1.97.1 static executable with
one OS thread and one reactor. It alone owns plans, cgroups, source and role
FDs, pidfds, control endpoints, drains, deadlines, waits, spools, comparators,
qualification staging, and no-replace publication.

`TetraAuthorityConstructorV4` is Rust `no_std`, static PIE, one task, and no
allocator. It owns namespace-root setup, capabilities, securebits, signal
normalization, rlimits, Landlock, C0, constructor READY, and FD-125 target exec.
It cannot clone, parse semantic inputs, compare, or publish.

`AuthorityRustProducerV3` and `AuthorityGoReplayerV4` reconstruct semantics
only. Neither can publish, accept itself, open a path, create a new socket,
read another lane, or consume another lane's output.

### 10.2 Exact topology

```text
AuthorityCoordinatorV4
`-- clone3 direct child, namespace PID 1, one coordinator-owned pidfd
    `-- exec TetraAuthorityConstructorV4, same process and pidfd
        `-- exec exact Rust or Go target, same process and pidfd
            `-- Go-only bounded CLONE_THREAD tasks, same process
```

No constructor monitor, inner child, second process, subreaper, pidfd transfer,
numeric-PID lifecycle call, or terminal-record proxy exists.

### 10.3 Exact clone3 contract

The coordinator creates the leaf cgroup before clone and passes its O_PATH FD
in `clone_args.cgroup`. Flags are exactly:

```text
CLONE_PIDFD | CLONE_CLEAR_SIGHAND | CLONE_INTO_CGROUP
| CLONE_NEWUSER | CLONE_NEWNET | CLONE_NEWNS | CLONE_NEWPID
| CLONE_NEWIPC | CLONE_NEWUTS | CLONE_NEWCGROUP
```

`exit_signal=SIGCHLD`. The pidfd field names a zeroed coordinator slot. Every
other field and padding byte is zero. `CLONE_VM`, `CLONE_VFORK`, `CLONE_FILES`,
`CLONE_FS`, `CLONE_SIGHAND`, `CLONE_THREAD`, `CLONE_PARENT`, `CLONE_PTRACE`, and
`CLONE_NEWTIME` reject the launcher invocation.

The child is born in its exact leaf. A later write to `cgroup.procs` cannot
satisfy placement. The coordinator remains outside the delegated pair.

### 10.4 FD ownership

The coordinator owns all original content, executable, cgroup, pidfd, spool,
and parent-side channel FDs. A lane receives fresh read-only duplicates only.

| Boundary | Exact child FDs |
| --- | --- |
| raw stub | `0,1,2,5,125,127` |
| constructor entry and READY | `0,1,2,5,125` |
| immediately before target exec | `0,1,2,125` |
| target entry through READY | `0,1,2` |
| maximum post-release target | `0..123` |
| after target closes capability channel | `1..123` |

FD 0 is the target seqpacket endpoint. FD 1 carries READY then semantic frames.
FD 2 is bounded diagnostic stderr. FD 5 is the constructor setup channel.
FD 125 is the target ELF and FD 127 is the constructor ELF. Both executable
FDs are O_RDONLY, exact fs-verity instances, and `FD_CLOEXEC`.

After release, FD 3 is the role manifest and FDs 4 through the declared last
slot are role files. Every received FD is `FD_CLOEXEC`. The maximum last FD is
123. Target `RLIMIT_NOFILE=128`, so four slots remain unavailable to protocol
growth and any extra FD rejects.

### 10.5 Lane state machine

```text
PLANNED
-> STORAGE_RESERVED
-> CGROUP_VERIFIED
-> CLONED_BLOCKED
-> MAPS_VERIFIED
-> CONSTRUCTOR_READY
-> CONSTRUCTOR_RELEASED
-> TARGET_READY
-> CAPABILITY_FRAME_SENT
-> INPUT_SET_VERIFIED
-> SEMANTIC_STREAM_COMPLETE
-> PIDFD_TERMINAL
-> REAPED
-> SPOOL_VERIFIED
-> ELIGIBLE
```

Any failure moves once to `CANCELING`, then `PIDFD_TERMINAL`, `REAPED`, and
`FAILED`. No invocation retries and no failed state becomes eligible.

### 10.6 Reap and cancellation

The coordinator calls `waitid(P_PIDFD, ..., WEXITED)` exactly once per lane.
The pidfd must name its direct child. Another process cannot wait it.

Before target READY, cancellation uses immediate pidfd `SIGKILL`. After READY,
the coordinator closes unsent capability endpoints, drains bounded pipes,
sends pidfd `SIGTERM`, waits 100,000,000 `CLOCK_BOOTTIME` ns, sends pidfd
`SIGKILL` and `cgroup.kill=1` to survivors, waits once, and requires
`cgroup.events populated=0`. Pair failure cancels the sibling.

## 11. Fixed setup, READY, and release records

All fixed records are big-endian. Unused and reserved bytes are zero.

### 11.1 `AuthoritySetupFrameV1`

FD 5 is one connected `AF_UNIX SOCK_SEQPACKET` pair. Each setup record is
exactly 160 bytes:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 8 | magic `TTSETV1\0` |
| 8 | 2 | version `1` |
| 10 | 2 | record bytes `160` |
| 12 | 2 | kind |
| 14 | 2 | runtime role |
| 16 | 1 | replica lane |
| 17 | 1 | seed epoch |
| 18 | 2 | flags zero |
| 20 | 4 | sequence |
| 24 | 32 | execution nonce |
| 56 | 32 | invocation digest Q |
| 88 | 32 | observation digest |
| 120 | 2 | status |
| 122 | 2 | failure class |
| 124 | 4 | reserved zero |
| 128 | 32 | record SHA-256 |

Kinds and sequences are exact:

```text
1 MAP_READY sequence=1 coordinator-to-child
2 CONSTRUCTOR_READY sequence=2 child-to-coordinator
3 CONSTRUCTOR_RELEASE sequence=3 coordinator-to-child
```

The record digest is SHA-256 of
`"tetra-authority-setup-frame-v1\0"`, the kind as U16BE, and the first 128
bytes. Success status and failure class are zero. Each datagram is exactly 160
bytes with no ancillary object, tail, truncation, replay, or extra frame.

### 11.2 `TargetPreludeReadyV3`

READY is exactly 376 bytes:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 8 | magic `TTRDYV3\0` |
| 8 | 2 | version `3` |
| 10 | 2 | record bytes `376` |
| 12 | 2 | runtime role |
| 14 | 1 | replica lane |
| 15 | 1 | seed epoch |
| 16 | 32 | execution nonce |
| 48 | 32 | core-plan digest |
| 80 | 32 | subject-manifest ID |
| 112 | 32 | role-FD-manifest digest |
| 144 | 32 | target-build identity |
| 176 | 32 | invocation digest Q |
| 208 | 32 | seed |
| 240 | 32 | B1 digest |
| 272 | 32 | S2 digest |
| 304 | 16 | initial FD bitmap |
| 320 | 4 | expected parent PID |
| 324 | 1 | dumpable zero |
| 325 | 1 | no-new-privs one |
| 326 | 2 | filter count three |
| 328 | 8 | runtime memory cap `536870912` |
| 336 | 4 | relocation count zero |
| 340 | 4 | reserved zero |
| 344 | 32 | record SHA-256 |

The digest is SHA-256 of
`"tetra-target-prelude-ready-v3\0"` and the first 344 bytes. The initial FD
bitmap has only bits 0, 1, and 2. READY is the first 376 bytes on FD 1.

### 11.3 `TargetCapabilityReleaseV3`

Release is exactly 160 bytes:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 8 | magic `TTCAPV3\0` |
| 8 | 2 | version `3` |
| 10 | 2 | record bytes `160` |
| 12 | 2 | runtime role |
| 14 | 1 | replica lane |
| 15 | 1 | seed epoch |
| 16 | 32 | execution nonce |
| 48 | 32 | invocation digest Q |
| 80 | 32 | role-FD-manifest digest |
| 112 | 2 | role count |
| 114 | 2 | rights count |
| 116 | 2 | first received FD |
| 118 | 2 | last received FD |
| 120 | 4 | expected parent PID |
| 124 | 4 | reserved zero |
| 128 | 32 | record SHA-256 |

The digest is SHA-256 of
`"tetra-target-capability-release-v3\0"` and the first 128 bytes.
`role_count` is 1 through 120. `rights_count=role_count+1`, first FD is 3, and
last FD is `3+rights_count-1`.

FD 0 is one inherited connected `AF_UNIX SOCK_SEQPACKET` endpoint. The
coordinator sends one release datagram and one `SOL_SOCKET/SCM_RIGHTS` object.
Maximum ancillary arithmetic is:

```text
SCM_MAX_FD=253
rights_max=121
descriptor_width=4
rights_payload=121*4=484
cmsghdr=16
cmsg_len=16+484=500
alignment=8
msg_controllen=CMSG_SPACE(484)=504
```

The target calls `recvmsg` once with `MSG_CMSG_CLOEXEC`, a 160-byte iovec, and
a zeroed 504-byte control buffer. It requires return 160, no message flag, one
exact cmsg, exact rights, zero padding, no tail, and consecutive FDs from 3.
It validates the whole set before reading FD 3, then closes FD 0.

The coordinator requires `sendmsg` return 160, closes its peer immediately,
and never sends again. The target has no `sendmsg` predicate. Any second
receive, reverse transfer, missing peer EOF, or accepted prefix rejects.

## 12. Complete semantic frame-stream ABI

READY belongs to the control transcript and is excluded from semantic equality.
The semantic spool begins with the first byte after successful capability-set
validation and FD-0 close.

### 12.1 Semantic roles

`AuthoritySemanticRoleRegistryV1` is exact:

```text
0x0001 STRICT_JCS_AUTHORITY_OBJECT
0x0002 FIXED_BINARY_AUTHORITY_OBJECT
0x0003 RAW_CONTENT_OBJECT
0x0004 RELATION_INDEX_OBJECT
0x0005 NONCLAIM_OBJECT
0xffff TERMINAL
```

Values 0x0000, 0x0006 through 0xfffe, and any role not present in the frozen
`SemanticFramePlanV1` reject. The frame plan fixes every DATA sequence, role,
and payload length before launch.

### 12.2 `AuthoritySemanticFrameV1`

Every frame has a 96-byte header:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 8 | magic `TTSMFV1\0` |
| 8 | 2 | version `1` |
| 10 | 2 | header bytes `96` |
| 12 | 2 | kind |
| 14 | 2 | semantic role |
| 16 | 4 | flags zero |
| 20 | 4 | sequence |
| 24 | 8 | payload bytes |
| 32 | 32 | invocation digest Q |
| 64 | 32 | payload SHA-256 |

Kinds are exactly `DATA=1` and `TERMINAL=2`. DATA sequence starts at zero and
increments by one. DATA count is 1 through 63. TERMINAL is last, has sequence
equal to DATA count, role `0xffff`, and a 160-byte payload. All integers are
big-endian. `payload_sha256` covers only the exact payload bytes.

Each DATA payload is at most 8,388,608 bytes. Total payload bytes across DATA
and TERMINAL are at most 16,777,216. Total frames are 2 through 64. Total raw
stream bytes are at most 16,785,408:

```text
maximum_headers=64*96=6144
maximum_payloads=16777216
maximum_encoded=16783360
stream_cap=16785408
headroom=2048
```

### 12.3 `AuthoritySemanticTerminalV1`

The exact 160-byte TERMINAL payload is:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 8 | magic `TTSMEND\0` |
| 8 | 2 | version `1` |
| 10 | 2 | payload bytes `160` |
| 12 | 4 | DATA frame count |
| 16 | 4 | total frame count |
| 20 | 4 | reserved zero |
| 24 | 8 | DATA payload bytes |
| 32 | 8 | all payload bytes, including TERMINAL |
| 40 | 4 | first sequence zero |
| 44 | 4 | terminal sequence |
| 48 | 32 | invocation digest Q |
| 80 | 32 | complete DATA-frame bytes SHA-256 |
| 112 | 32 | role-length sequence SHA-256 |
| 144 | 2 | status zero |
| 146 | 2 | failure class zero |
| 148 | 2 | detail code zero |
| 150 | 2 | reserved zero |
| 152 | 8 | reserved zero |

The DATA-frame digest is SHA-256 of
`"tetra-authority-semantic-data-v1\0"` followed by every complete DATA header
and payload byte. The role-length digest is SHA-256 of
`"tetra-authority-semantic-role-length-v1\0"` followed by each DATA row as
`role_u16be || payload_bytes_u64be || payload_sha256_raw32`.

The coordinator verifies the TERMINAL payload, its frame-header payload digest,
then requires immediate EOF and no trailing byte. It computes the final spool
SHA-256 over every semantic header and payload under domain
`"tetra-authority-semantic-stream-v1\0"`. Missing TERMINAL, early EOF, extra
frame, extra byte, count drift, role drift, length drift, or digest drift
rejects both pair lanes.

### 12.4 `AuthorityTargetErrorV1`

Successful stderr is empty. A target-controlled failure may emit at most one
128-byte record, followed by EOF and nonzero exit:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 8 | magic `TTERRV1\0` |
| 8 | 2 | version `1` |
| 10 | 2 | record bytes `128` |
| 12 | 2 | failure class |
| 14 | 2 | detail code |
| 16 | 2 | runtime role |
| 18 | 1 | replica lane |
| 19 | 1 | phase |
| 20 | 4 | reserved zero |
| 24 | 32 | invocation digest Q |
| 56 | 32 | evidence digest |
| 88 | 4 | errno as signed two's-complement u32 |
| 92 | 4 | signal number or zero |
| 96 | 32 | record SHA-256 |

The digest is SHA-256 of `"tetra-authority-target-error-v1\0"` and the first
96 bytes. Locale text, traceback, warning, second record, partial record, or
error record with zero exit rejects.

## 13. Plan, seed, and invocation identities

Target `envp[0]=NULL`, `argc=12`, and argv is exactly:

```text
0 fixed role-specific executable name
1 execution nonce, 64 lowercase hex digits
2 core-plan digest, 64 lowercase hex digits
3 bootstrap-subject-manifest ID, 64 lowercase hex digits
4 role-FD-manifest digest, 64 lowercase hex digits
5 target-build identity, 64 lowercase hex digits
6 B1 digest, 64 lowercase hex digits
7 S2 digest, 64 lowercase hex digits
8 runtime role, two lowercase hex digits
9 replica lane, two lowercase hex digits
10 seed epoch, two lowercase hex digits
11 expected coordinator PID, minimal unsigned decimal
12 NULL
```

Rust role is 1, Go role is 2, lane A is 0, and lane B is 1. The coordinator
obtains one 32-byte execution nonce by exact `getrandom(flags=0)`. It permits at
most eight `EINTR` retries, requires an exact 32-byte result, and fails before
clone on any other result. The nonce is control identity, not semantic input.

For role `r`, lane `l`, and epoch `e`:

```text
seed=SHA256(
  "tetra-authority-order-seed-v3\0"
  || bootstrap_subject_manifest_id_raw32
  || core_plan_digest_raw32 || r_u8 || l_u8 || e_u8
)
```

Epoch is the first value 0 through 255 producing four distinct nonzero seeds.
Failure through 255 rejects the plan. Invocation digest is:

```text
Q=SHA256(
  "tetra-target-invocation-v3\0" || execution_nonce_raw32
  || core_plan_digest_raw32 || subject_manifest_id_raw32
  || role_fd_manifest_digest_raw32 || target_build_identity_raw32
  || B1_digest_raw32 || S2_digest_raw32
  || r_u8 || l_u8 || e_u8 || seed_raw32
  || expected_parent_pid_u32be
)
```

The core plan excludes nonce, PID, role, lane, epoch, seed, Q, runtime
observations, output, and clocks. The outer plan binds the core and all four Q
rows. No identity cycle exists.

## 14. Raw entry and ELF profiles

### 14.1 Constructor pre-exec state

Immediately before target exec, the constructor proves:

- empty signal mask and pending set;
- every catchable disposition is `SIG_DFL`;
- alternate signal stack disabled;
- no handler reinstalled before S2;
- `PR_GET_NO_NEW_PRIVS=1`;
- `PR_GET_DUMPABLE=0`;
- `PR_GET_PDEATHSIG=SIGKILL`;
- expected coordinator parent; and
- exact FDs `0,1,2,125` with FD 125 `FD_CLOEXEC`.

Signals 1 through `NSIG-1`, except `SIGKILL` and `SIGSTOP`, are normalized with
pinned UAPI structures whose full storage is zero. A failed readback rejects.

### 14.2 Common target entry

The entry is a hand-audited AMD64 assembly leaf. It executes `cld`, preserves
the original RSP, does not dereference initial-stack content, uses at most 256
16-byte-aligned scratch bytes, and uses no red zone. It has no call, indirect
branch, GOT, TLS, global or static write, canary, helper, PLT, IFUNC, or hidden
constructor. B1 bytes use bounded RIP-relative loads.

All six syscall argument registers are assigned. Unused registers and every
UAPI field, reserved byte, native padding byte, and alignment tail are zero.

The exact successful pre-B1 sequence is:

```text
1 prctl(PR_SET_DUMPABLE, 0, 0, 0, 0)
2 prctl(PR_GET_DUMPABLE, 0, 0, 0, 0) -> 0
3 prctl(PR_SET_PDEATHSIG, SIGKILL, 0, 0, 0)
4 prctl(PR_GET_PDEATHSIG, &scratch, 0, 0, 0) -> SIGKILL
5 getppid() -> scratch_parent_pid
6 prctl(PR_GET_NO_NEW_PRIVS, 0, 0, 0, 0) -> 1
7 seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_TSYNC, &B1)
```

Only after B1 may argv be parsed. The stored parent PID must equal argv[11].
Parent loss is also closed by PDEATHSIG. Any pre-B1 failure takes the sole raw
`exit_group(127)` edge and emits no semantic byte.

### 14.3 Rust image

Rust is source-causal 1.97.1, `no_std`, `panic=abort`, overflow-checked, one
task, no FFI, no async runtime, no general allocator, and one exact
268,435,456-byte monotonic static arena. Unsafe code is limited to 32 bound
raw-entry, syscall/UAPI, and arena rows.

The target is AMD64 `ET_DYN` static PIE with:

```text
PT_INTERP=absent
PT_TLS=absent
PT_DYNAMIC=absent
DT_NEEDED=absent
load_time_relocations=0
IFUNC=absent
PLT=absent
init_fini_arrays=absent
undefined_symbols=0
executable_stack=false
writable_executable_load=false
```

An allocated synthetic `.dynamic`, any relocation, loader write, W+X mapping,
or helper rejects. Address-bearing tables initialize in the arena after B1.
There is no bounded RELATIVE relocation fallback.

### 14.4 Go image and preentry

Go is source-built 1.26.5, `CGO_ENABLED=0`, `GOTOOLCHAIN=local`, internal static
link, and exact AMD64 `ET_EXEC`. It has no interpreter, DSO, PT_TLS, dynamic
relocation, plugin, FFI, executable-memory transition, or path runtime.

`go_authority_preentry_amd64.s` is the exact ELF entry. It runs the common raw
sequence, restores original RSP, loads `argc=0(RSP)` into DI, loads
`argv=RSP+8` into SI, and jumps directly to bound `runtime.rt0_go`. It never
reenters `_rt0_amd64_linux` or `_rt0_amd64`.

Semantic code uses one goroutine and `GOMAXPROCS=1`. Runtime support may create
at most eight cumulative kernel tasks. All helpers required by the qualified
closure exist before S2. S2 denies later thread creation.

## 15. Literal seccomp construction

For runtime role `r`, exact decoded predicate sets satisfy:

```text
C0_ALLOW(r)=constructor_exec union RAW(r) union B1_ALLOW(r)
B1_ALLOW(r)=runtime_bootstrap(r) union S2_ALLOW(r) union install_S2
S2_ALLOW(r)=semantic_and_retained_runtime(r)
S2_ALLOW(r) subset B1_ALLOW(r) subset C0_ALLOW(r)
```

Proof compares audit architecture, syscall number, all six scalar arguments,
action, and errno data. Default is `KILL_PROCESS`. `USER_NOTIF`, `TRACE`, and
`LOG` are forbidden. C0 alone admits FD-125 `execveat(AT_EMPTY_PATH)`. B1 and
S2 deny exec. S2 denies seccomp, prctl, policy mutation, and path access.

### 15.1 Common S2 rows

The common set is exactly:

```text
recvmsg pread64 fstat statx fcntl ioctl write close
clock_gettime rt_sigreturn exit exit_group
```

Predicates are:

- `recvmsg`: FD 0, flags exactly `MSG_CMSG_CLOEXEC`;
- `pread64`: FD 3 through 123, count at most 8,388,608;
- `fstat`: FD 3 through 123;
- `statx`: the same FDs, empty path, `AT_EMPTY_PATH` only;
- `fcntl`: `F_GETFD` or `F_GETFL` only;
- `ioctl`: `FS_IOC_MEASURE_VERITY` on FD 3 through 123 only;
- `write`: FD 1 or 2 and count within the remaining stream cap;
- `close`: FD 0 through 123 only;
- clock IDs: `CLOCK_MONOTONIC` or `CLOCK_BOOTTIME`; and
- exit: zero success or a closed nonzero target failure.

`read`, `readv`, `lseek`, mutating or duplicating `fcntl`, path syscalls, new
descriptors, and every socket operation except the one receive are denied.

### 15.2 Rust B1 rows

Rust B1 adds only:

```text
rt_sigpending seccomp
```

The pending set must be empty. Seccomp admits only the exact Rust S2 install
with TSYNC. Rust performs no mapping syscall after target entry.

### 15.3 Go B1 rows

The exact Go B1 extension is:

```text
mmap mprotect munmap madvise arch_prctl
rt_sigaction rt_sigprocmask sigaltstack rt_sigreturn tgkill
clone clone3 futex rseq gettid getpid
sched_getaffinity sched_yield nanosleep clock_gettime seccomp
```

Mappings are anonymous, private, nonexecutable, FD `-1`, offset zero, and only
`PROT_NONE` or `PROT_READ|PROT_WRITE`. `mprotect` cannot add execute.
`arch_prctl` is `ARCH_SET_FS` only. `clone3` returns `ERRNO(ENOSYS)`.
`rseq` uses length 32, flags zero, signature `0x53053053`, and a bound runtime
address. Futex admits private wait and private wake on a bound runtime word.

Go S2 retains only:

```text
mmap mprotect munmap madvise futex rt_sigreturn tgkill
gettid sched_yield nanosleep clock_gettime
```

plus the common set. It denies clone, clone3, rseq, arch_prctl, signal-policy
changes, altstack changes, random devices, DNS, module data, epoll, eventfd,
pipe, path, and network FDs.

Two source-disjoint filter generators must produce equal decoded rows and equal
cBPF bytes. Runtime tracing can disprove a profile but cannot add a predicate.
An indispensable denied syscall fails qualification and requires a versioned
ADR successor; no in-place widening exists.

## 16. Go 1.26.5 runtime patch and clone/TLS ABI

### 16.1 Exact official source anchors

```text
go_source_archive_sha256=
495be4bc87176ac567392e5b4116abd98466d33d7b49d41e764ccc6976b2dc42
src/runtime/os_linux.go_sha256=
f211c96802c315ffa23343fc3a672f38713418f46658681da1f4d8187d9462a1
src/runtime/sys_linux_amd64.s_sha256=
98ec6f0afedcc07d64f94c299c201b1ca5e7d52f7ed284bf6782c5ca7b9760f2
```

The source-level mask is `0x00050f00`. `runtime.clone` adds
`CLONE_SETTLS=0x00080000` when normal `runtime.newosproc` supplies nonnull M and
G arguments. The only accepted runtime-thread syscall mask is therefore:

```text
0x000d0f00 =
CLONE_VM | CLONE_FS | CLONE_FILES | CLONE_SIGHAND
| CLONE_THREAD | CLONE_SYSVSEM | CLONE_SETTLS
```

### 16.2 Exact clone syscall predicate

Linux AMD64 arguments are:

```text
arg0 flags=0x000d0f00
arg1 child_stack=bound Go runtime stack top
arg2 parent_tid=0
arg3 child_tid=0
arg4 tls=bound m_tls address plus the AMD64 ELF adjustment
arg5=0
```

The source callsite must be `runtime.newosproc -> runtime.clone` with nonnull M
and G. `runtime.newosproc0` is unreachable in the authority executable closure.
Any alternate callsite rejects the build.

cBPF checks flags, zero TID arguments, pointer scalar range, and alignment. It
does not dereference a stack or TLS pointer and this ADR makes no such claim.
The scalar stack class is 16-byte aligned canonical user space from
`0x0000000000010000` through `0x00007fffffffffff`. TLS is eight-byte aligned
in the same scalar range.

The real-kernel qualification harness retains initial-user-namespace
`CAP_SYS_PTRACE` only in the isolated KVM evidence cell. It observes the exact
clone callsite and arguments and binds each stack and TLS address to an
anonymous private RW Go-runtime mapping. The production coordinator has no
such capability. Qualification evidence complements cBPF scalar checks; it
does not become an unstated production syscall.

`P312-M033` removes `CLONE_SETTLS` or drifts any flag bit and must reject. The
source-level `0x00050f00` value can appear only as an intermediate source fact,
never as an accepting terminal predicate.

### 16.3 Versioned patch producer and owned symbols

The exact future patch path is:

```text
toolchains/patches/go/go1.26.5/tetra-authority-runtime-v1.patch
```

The patch generator requires both source-file hashes above and fuzz zero. It
owns exactly these authority-only symbols:

```text
runtime.tetraAuthorityThreadCreations
runtime.tetraAuthorityReserveThread
runtime.tetraAuthorityRejectNetpoll
runtime.tetraAuthorityRejectRandomFallback
runtime.tetraAuthorityStartupClosed
runtime.tetraAuthorityCloneObservation
```

The patch performs these exact transformations:

1. initialize the cumulative task counter to one;
2. reserve a slot before every reachable `newosproc` clone;
3. reject a ninth cumulative task without retry or counter decrement;
4. make authority-build `newosproc0` a closed unreachable failure;
5. reject netpoll initialization before any epoll or eventfd syscall;
6. require kernel-supplied startup random bytes and reject device fallback;
7. close the startup call graph before target S2 installation; and
8. record at most eight clone callsite, stack, TLS, and mapping-observation rows.

The observation rows are qualification control evidence, never semantic bytes.
Patch, applied tree, owned symbol, call graph, startup syscall, thread ceiling,
or source-anchor drift invalidates Go target, B1/S2, both Go lanes, both
comparators, every mutation result, qualification, and all descendants.

## 17. Landlock and signed real-kernel cells

`MaterializationLandlockProfileFamilyV2` uses pinned ABI-10 UAPI bytes for all
builds and exact runtime ABI selection:

| ABI | attr bytes | handled FS | handled net | scoped | quiet fields |
| ---: | ---: | ---: | ---: | ---: | --- |
| 8 | 24 | `0x0000ffff` | `0x3` | `0x3` | absent |
| 9 | 24 | `0x0001ffff` | `0x3` | `0x3` | absent |
| 10 | 48 | `0x0001ffff` | `0xf` | `0x3` | all zero |

The only filesystem grant is `EXECUTE` for the exact FD-125 target file.
Inputs are already-open capabilities. There is no read-directory, root, input,
write, create, remove, refer, truncate, device, UNIX, TCP, UDP, or scope grant.

`landlock_add_rule` flags are zero. `landlock_restrict_self` uses exactly
`LANDLOCK_RESTRICT_SELF_TSYNC`. Erratum bit two, mask `0x4`, is mandatory.
ABI below 8, above 10, disabled, unsupported, missing erratum, quiet-field
drift, or an unlisted query failure rejects without downgrade.

The exact signed source cells are:

```text
LL-K8 tag=v7.0 abi=8
tag=3131ff5a117498bb4b9db3a238bb311cbf8383ce
commit=028ef9c96e96197026887c0f092424679298aae8
tree=6e2e13adb3ebf0a7a19583d58009f8372b592387

LL-K9 tag=v7.1 abi=9
tag=b3f94b2b3f3e51ab880a51fc6510e1dafba654ed
commit=8cd9520d35a6c38db6567e97dd93b1f11f185dc6
tree=96667ed2997d7b49f3e9a36c4297b1faca4d87e3

LL-K10 tag=v7.2-rc3 abi=10
tag=1137d8b5df06137fb49513cc923b3b24d94cb809
commit=a13c140cc289c0b7b3770bce5b3ad42ab35074aa
tree=d9437e736cf07ba277c13260966ff39c45a58767
```

Tag verification pins Linus Torvalds's complete primary fingerprint:

```text
ABAF11C65A2970B130ABE3C479BE3E4300411886
```

Short-key, email, ambient keyring, moving branch, or later-tag substitution
rejects. Each tag and peeled object is fetched independently from kernel.org
and the official GitHub mirror and must yield equal Git objects.

The shared exact UAPI source digests are:

```text
seccomp_filter.rst=
cd51ec8cf62f5029614e8c14d43d52ce1b69efbdb73e1f8c7d1c93d646b06ad7
landlock.rst=
01dca210e4a1839c45bb181f7b886465bcbd9e66f55e4f450a76091966aeabf2
include/uapi/linux/landlock.h=
1ba3d648f9abba84f2068279c8a0a1a1249ce8f29758957ed57ccc51773c8166
```

Each cell builds twice in two accepted lineages and runs on both accepted Intel
and AMD KVM hosts with source-causal QEMU 11.0.2:

```text
machine=q35
accel=kvm
cpu=host,migratable=off
vcpus=2
ram_bytes=1610612736
network=none
serial=stdio
reboot=disabled
```

Raw ABI must equal the declared cell. TCG, syscall emulation, LD_PRELOAD,
container kernel, host UAPI, or report-only substitution is diagnostic only.

## 18. Cgroup and numeric limits

### 18.1 Direct-child cgroup profile

The coordinator creates a fresh cgroup-v2 pair and two leaves before clone.
Only `memory`, `pids`, and `cpu` are enabled. Leaf subtree control is empty.

| Control | Rust leaf | Go leaf | same-runtime pair |
| --- | ---: | ---: | ---: |
| `memory.max` | 536870912 | 536870912 | 1073741824 |
| `memory.swap.max` | 0 | 0 | 0 |
| `memory.oom.group` | 1 | 1 | 1 |
| `pids.max` | 1 | 8 | 2 or 16 |
| `cpu.max quota` | 100000 | 100000 | 200000 |
| `cpu.max period` | 100000 | 100000 | 100000 |

`memory.min=0`, `memory.low=0`, and `memory.high=max`. Rust and Go pairs never
overlap. Pair values are checked exact sums. Overflow rejects.

Every receipt binds mount ID, inode, parent, delegation, controller values,
placement, `memory.current`, `memory.peak`, `memory.events`,
`memory.events.local`, `pids.current`, `pids.events`, `cgroup.events`, and
`cpu.stat`. OOM requires a positive leaf-local `oom_kill` delta. PID exhaustion
requires a positive leaf-local `pids.events:max` delta. Bare signal death is
neither class. Success requires terminal `populated=0`.

### 18.2 Exact limits

```text
constructor_setup_nofile=1024
target_nofile=128
target_initial_fd_count=3
role_count_max=120
rights_count_max=121
role_file_bytes_max=8388608
role_file_bytes_total_max=67108864
Rust_target_elf_bytes_max=16777216
Go_target_elf_bytes_max=67108864
load_time_relocations_exact=0
Rust_unsafe_manifest_rows_max=32
Rust_arena_bytes_exact=268435456
Rust_tasks_exact=1
Go_semantic_goroutines_exact=1
Go_kernel_tasks_cumulative_max=8
stack_bytes_max=16777216
private_root_bytes_exact=8388608
private_root_inodes_exact=512
final_mount_count_exact=1
semantic_data_frames_min=1
semantic_total_frames_max=64
semantic_frame_payload_bytes_max=8388608
semantic_payload_bytes_total_max=16777216
semantic_stream_bytes_max=16785408
stderr_bytes_max=1048576
outer_control_bytes_max=65536
setup_record_bytes_exact=160
target_ready_bytes_exact=376
target_release_bytes_exact=160
target_rights_control_bytes_exact=504
semantic_header_bytes_exact=96
semantic_terminal_payload_bytes_exact=160
target_error_bytes_exact=128
constructor_ready_deadline_ns=5000000000
target_ready_deadline_ns=5000000000
per_run_wall_deadline_ns=120000000000
four_run_wall_deadline_ns=600000000000
sigterm_grace_ns=100000000
RLIMIT_CORE=0
RLIMIT_FSIZE=0
RLIMIT_MEMLOCK=0
RLIMIT_MSGQUEUE=0
RLIMIT_NOFILE=128
RLIMIT_STACK=16777216
RLIMIT_CPU_seconds=60
Rust_RLIMIT_AS=536870912
Go_RLIMIT_AS=2147483648
```

Every count, offset, length, multiplication, alignment, interval, and deadline
uses checked u64 arithmetic. Overflow never saturates or widens a cap.

## 19. Toolchain and semantic source disjointness

The terminal Rust source is exactly:

```text
version=1.97.1
commit=8bab26f4f68e0e26f0bb7960be334d5b520ea452
source_size=242787896
source_sha256=
0ed06fdaffd4722a7702e0b4eebfafc897ab8f513e8e1b247cdd7e5c6df6ded2
manifest_sha256=
03569b1886ceb5c05276b50c8431ab111de944cd6140fe1fa7d821dd8e0f29cf
```

It is built causally from the preceding accepted source-built stage in both
lineages. Both the LLVM correction and defensive Rust IR disablement must be
present. The complete issue-159035 regression corpus runs in every lineage and
physical host cell. Rust 1.97.0, old nightly, rustup, official binary, distro,
ambient, or silently newer Rust cannot enter ancestry.

Rust and Go semantic source content-ID sets have empty intersection. They share
only schemas, UAPI constants, immutable subjects, role bytes, and mutation IDs
as data. They share no semantic generator, parser, canonicalizer, JCS engine,
SHA-256 implementation, Merkle implementation, table generator, mutation
dispatcher, object, library, FFI, RPC, subprocess, or output edge.

Each engine independently implements UTF-8, duplicate-key rejection, JCS,
SHA-256, fs-verity Merkle validation, schemas, IDs, counts, and mutations.
Shared coordinator, constructor, kernel, CPU, storage, specification, and base
native roots are explicit residual intersections, not independence claims.

Four build roots span two accepted lineages and two physical hosts. Equality
within a role is required across builds before the selected target identity can
run. A filename or command difference is insufficient; complete source-to-ELF
Merkle closures bind the distinction.

## 20. Four-run durable equality

The fixed spool roles are:

```text
RUST_A
RUST_B
GO_A
GO_B
```

Each lane drains to a separate private mode-0600 bounded spool. A spool is
complete only after valid semantic framing, TERMINAL, exact EOF, empty success
stderr, zero exit, one pidfd reap, and empty terminal cgroup. The coordinator
closes and fsyncs the writer, enables fs-verity through P292's exact transaction,
measures it, and retains content plus instance bindings.

Comparator A is source-disjoint Rust 1.97.1 `no_std`. Comparator B is
source-disjoint Go 1.26.5. Neither shares semantic source or comparison source
with either engine or the other comparator. Each uses a 131,072-byte buffer and
checks lengths, every byte, and EOF for all six pairs:

```text
RUST_A/RUST_B RUST_A/GO_A RUST_A/GO_B
RUST_B/GO_A RUST_B/GO_B GO_A/GO_B
```

Both receipts must bind the same four spool instances. Hash-only, prefix-only,
transitive-only, coordinator-authored, or one-comparator equality rejects.

Before the first lane, 134,217,728 distinct durable bytes are reserved:

```text
four_streams=16785408*4=67141632
mutation_rows=16384*732=11993088
four_stderr_caps=1048576*4=4194304
receipts_and_excerpts=1048576
analytical_total=84377600
reservation=134217728
headroom=49840128
```

An extra byte fails before launch. Age, glob, free-space pressure, retry, or a
successful report never authorizes cleanup.

P288/P292 crash handling is exact: incomplete scratch is removable only after
dual classification and parent fsync; verity-enabled, ambiguous, canonical, or
referenced residue is retained or moved by no-replace into pre-reserved
quarantine. Publication uses one `renameat2(RENAME_NOREPLACE)` and parent fsync.
A collision preserves both objects and fails closed.

## 21. Exact mutation ownership and cardinality

The source namespaces remain distinct by origin, phase, producer, fixture, and
expected class:

```text
P302 inherited chain=382
P299=81
P302=40
P304A=40
P304B=32
predecessor_source_ids=575
P311-M001..P311-M068=68
P312-M001..P312-M076=76
source_ids=575+68+76=719
```

Seven predecessor Landlock source rows expand into 20 kernel-cell executions:

```text
predecessor_results=575-7+20=588
successor_results=588+68+76=732
missing=0
extra=0
duplicate_id=0
not_applicable=0
```

P315's eight-ID dedup is rejected. Similar intent labels do not erase distinct
source origin, target profile, injection phase, producer, fixture bytes, or
expected result. Each P311 and P312 row remains separately executable.

Apparent overlaps retain distinct scopes:

| Pair | P311 scope / P312 scope |
| --- | --- |
| M003/M023 | every generated veneer / raw pre-B1 register frame |
| M004/M024 | generated UAPI storage / entry-local `sock_fprog` |
| M018/M037 | filter compiler edge / decoded runtime subset edge |
| M044/M050 | profile errata row / real-kernel errata observation |
| M051/M016 | cancellation code / rejected topology fixture |
| M052/M032 | role-wide task cap / Go normal-runtime ninth task |
| M053/M043 | classifier / leaf-local counter evidence |
| M058/M060 | perturbation transcript / seed dataflow liveness |

The following P312 rows have exact V5 wording:

| ID | V5 mutation | Exact result |
| --- | --- | --- |
| M002 | capability datagram before accepted READY | phase reject |
| M003 | zero declared rights with one attached FD | ancillary reject |
| M004 | one declared right omitted | ancillary reject |
| M005 | one undeclared right added | ancillary reject |
| M008 | one manifest ordinal skipped | protocol-order reject |
| M009 | semantic byte before full input validation and FD-0 close | phase reject |
| M011 | coordinator peer remains open after the one send | channel reject |
| M012 | target attempts reverse `sendmsg` or rights transfer | target SIGSYS |
| M013 | inner child introduced and coordinator waits it | `ECHILD` reject |
| M014 | monitor exits with a live descendant | orphan reject |
| M015 | forbidden inner-terminal record kind appears | identity reject |
| M017 | direct-child terminal observation omitted | lifecycle reject |
| M028 | any Rust load-time relocation exists | zero-reloc ELF reject |
| M033 | `CLONE_SETTLS` omitted or any clone flag bit drifts | filter reject |
| M052 | target path renamed after FD 125 opens | same inode executes |
| M054 | `lseek`, mutating, or duplicating `fcntl` on input | target SIGSYS |
| M067 | result-row count is not 732 | cardinality reject |

P312-M013 through M015 run an isolated rejected-monitor fixture. They are not
skipped. P312-M052 is positive. P311-M045 and P311-M046 are positive errata
compatibility rows. Every source ID owns one result except the exact seven-row
Landlock expansion already included in 588.

Each result binds origin packet digest, local ID, source ID, execution ID,
result ID, phase, producer, fixture, assertion, kernel, runtime, filter,
expected and actual closed class/detail, stdout, stderr, and terminal evidence.
A missing, aggregate, skipped, duplicate, extra, or text-only result rejects.

## 22. Closed failure and detail enums

`MaterializationFailureClassV5` is network-order u16:

```text
0 SUCCESS
1 ENTRY_STATE
2 ELF_PROFILE
3 FILTER_PROFILE
4 SETUP_PROTOCOL
5 TARGET_READY
6 CAPABILITY_TRANSFER
7 SEMANTIC_FRAME
8 FD_PROFILE
9 LIFECYCLE
10 SIGNAL
11 MEMORY_OOM
12 PID_LIMIT
13 CGROUP
14 LANDLOCK
15 KERNEL_CELL
16 SOURCE_DISJOINTNESS
17 COMPARATOR
18 MUTATION
19 RETENTION
20 COLLISION
21 TOOLCHAIN
22 STALE_EVIDENCE
23 IDENTITY_DAG
24 CAPACITY
25 DEADLINE
26 CONSTRUCTION
27 PUBLICATION
28 VALIDATOR_DISAGREEMENT
29 RESOURCE
```

`MaterializationFailureDetailV1` is network-order u16:

```text
0 NONE
1 MISSING
2 EXTRA
3 MISMATCH
4 ORDER
5 BOUND
6 STALE
7 UNSUPPORTED
8 SYSCALL
9 INTEGRITY
10 TIMEOUT
11 OWNERSHIP
12 ARITHMETIC
13 POINTER_CLASS
14 SOURCE_CLOSURE
15 KERNEL_OBSERVATION
16 CRASH_STATE
17 EOF
18 BYTE_MISMATCH
19 COUNT
20 RELOCATION
21 ANCILLARY
22 SIGNAL_STATE
23 PARENTAGE
24 FSYNC
25 EXISTS
```

Allowed class/detail sets are exact:

```text
SUCCESS={NONE}
ENTRY_STATE={MISMATCH,ORDER,SYSCALL,POINTER_CLASS,SIGNAL_STATE,PARENTAGE}
ELF_PROFILE={MISMATCH,BOUND,INTEGRITY,RELOCATION}
FILTER_PROFILE={MISSING,EXTRA,MISMATCH,ORDER,BOUND,STALE,POINTER_CLASS}
SETUP_PROTOCOL={MISSING,EXTRA,MISMATCH,ORDER,INTEGRITY,TIMEOUT}
TARGET_READY={MISSING,EXTRA,MISMATCH,ORDER,INTEGRITY,TIMEOUT}
CAPABILITY_TRANSFER={MISSING,EXTRA,MISMATCH,ORDER,BOUND,ANCILLARY,EOF}
SEMANTIC_FRAME={MISSING,EXTRA,MISMATCH,ORDER,BOUND,INTEGRITY,EOF,COUNT}
FD_PROFILE={MISSING,EXTRA,MISMATCH,BOUND,OWNERSHIP}
LIFECYCLE={MISSING,EXTRA,ORDER,TIMEOUT,OWNERSHIP,PARENTAGE}
SIGNAL={MISMATCH,SYSCALL,TIMEOUT,OWNERSHIP}
MEMORY_OOM={BOUND,KERNEL_OBSERVATION}
PID_LIMIT={BOUND,KERNEL_OBSERVATION,COUNT}
CGROUP={MISSING,MISMATCH,BOUND,ARITHMETIC,KERNEL_OBSERVATION}
LANDLOCK={MISSING,EXTRA,MISMATCH,STALE,UNSUPPORTED,KERNEL_OBSERVATION}
KERNEL_CELL={MISSING,MISMATCH,STALE,INTEGRITY,KERNEL_OBSERVATION}
SOURCE_DISJOINTNESS={EXTRA,MISMATCH,STALE,SOURCE_CLOSURE}
COMPARATOR={MISSING,MISMATCH,INTEGRITY,EOF,BYTE_MISMATCH,SOURCE_CLOSURE}
MUTATION={MISSING,EXTRA,MISMATCH,STALE,COUNT}
RETENTION={MISSING,MISMATCH,BOUND,INTEGRITY,CRASH_STATE,FSYNC}
COLLISION={MISMATCH,INTEGRITY,EXISTS}
TOOLCHAIN={MISSING,MISMATCH,STALE,UNSUPPORTED,INTEGRITY,SOURCE_CLOSURE}
STALE_EVIDENCE={STALE,MISMATCH,INTEGRITY}
IDENTITY_DAG={MISSING,EXTRA,MISMATCH,ORDER,INTEGRITY,COUNT}
CAPACITY={BOUND,ARITHMETIC}
DEADLINE={TIMEOUT,ORDER}
CONSTRUCTION={MISSING,MISMATCH,ORDER,INTEGRITY,COUNT}
PUBLICATION={MISSING,MISMATCH,ORDER,INTEGRITY,FSYNC,EXISTS}
VALIDATOR_DISAGREEMENT={MISMATCH,BYTE_MISMATCH,COUNT}
RESOURCE={MISSING,EXTRA,MISMATCH,BOUND,ARITHMETIC}
```

An unlisted class, detail, or pair rejects. Free text, regex, errno, signal, or
platform message cannot select success.

## 23. Memory ordering and synchronization

Targets share no mutable memory with coordinator or siblings because launcher
clone omits `CLONE_VM`. The coordinator reactor is the sole cross-lane state
owner. Rust semantics is one task. Go semantic state belongs to one goroutine;
runtime helpers cannot own or publish semantic state.

Kernel and durability edges are exact:

```text
CLONE_INTO_CGROUP placement before child first instruction
MAP_READY enqueue before map-dependent child continuation
constructor READY complete receive before constructor RELEASE send
target READY complete read before capability sendmsg invocation
successful seqpacket enqueue before target recvmsg completion
complete rights validation and FD-0 close before semantic first byte
target exit before terminal pidfd observation and waitid reap
writer close and fsync before fs-verity enable and measurement
four spool bindings before either comparator
two comparator receipts before equality receipt
732 mutation results before construction qualification
qualification before first-assignment replay
RENAME_NOREPLACE before parent fsync
parent fsync before publication binding
```

No shared-memory atomic is claimed for a process boundary. Go runtime internal
atomics follow the pinned Go memory model but do not establish semantic order.

## 24. Compatibility, migration, rollback, and invalidation

### 24.1 Compatibility boundary

Only `TetraAuthorityLauncherSubstrateV4`, fixed setup/READY/release schemas,
and typed low-level UAPI definitions may be shared with P219.

`MaterializationExecutionProfileV5` and `P219ExecutionProfileV2` own distinct
targets, sources, role manifests, filters, limits, mutations, executions,
spools, comparators, equality receipts, qualifications, and publications.
Neither instance or report satisfies the other. A shared substrate change
invalidates both descendant profiles.

There is no adapter from Python, mounted roles, release pipes, sequential
ROLE/ACK, nested monitor, nonzero relocation, inherited authority FDs, P219-v3,
P310, P311, P312, P315, P316, or one-comparator evidence. Historical bytes
remain immutable rejection or provenance evidence only.

### 24.2 Deterministic migration

```text
freeze this ADR and its exact current-byte identity
-> complete P321 and P322 nonauthor reviews
-> emit ArchitectureAcceptanceV1 only with both zero-P0/P1 receipts
-> generate schemas, enums, profiles, and validator negative fixtures
-> source-capture Rust, Go, Linux, QEMU, and build toolchains
-> build Go patch, launcher, Rust target, Go target, and comparators
-> qualify raw entry, filters, Landlock, cgroups, wire, and semantic frames
-> execute four lanes and seal four spools
-> obtain two comparator receipts
-> execute all 732 mutation results
-> construct qualification and first-assignment replay
-> publish locally by no-replace and parent fsync
-> regenerate canonical documentation and generated manifests
```

### 24.3 Invalidation

Any source, toolchain, patch, target, constructor, coordinator, entry, filter,
UAPI, kernel, QEMU, host profile, cgroup, wire, semantic frame, manifest, role,
seed, plan, limit, comparator, mutation, retention, schema, validator, renderer,
review subject, or producer byte change invalidates every typed descendant.

Rust changes invalidate all Rust-derived broker, Surface, Host, P219, P224,
P245, packaging, RC, and final descendants. Go patch or runtime changes
invalidate both Go lanes, Go filter proof, comparator B, all equality, all 732
results, qualification, and downstream release evidence.

Immutable CAS bytes may remain. No old accepting edge, report, restamp,
qualification, review, or publication binding survives a changed ancestor.

### 24.4 Failure and rollback

Pair failure closes endpoints, drains within caps, kills by pidfd, reaps once,
requires empty cgroups, retains typed failures, and publishes nothing. Before
rename, residue follows P288/P292 classification. After rename and before
parent fsync, recovery inspects actual directory and inode state. It never
overwrites, truncates, guesses, or deletes ambiguous bytes.

Missing KVM, compiler regression, denied syscall, zero-relocation failure,
capacity exhaustion, mutation failure, or comparator disagreement blocks
qualification. It cannot widen a cap, select another runtime, downgrade an ABI,
reuse stale evidence, or create a technical user gate.

## 25. Mandatory negative and positive tests

1. Every pre-B1 syscall order, register, padding, signal, DF, and stack state.
2. Rust relocation, dynamic section, helper, TLS, W+X, and unsafe-row limits.
3. Go direct entry, wrapper bypass, startup closure, patch, and source anchors.
4. Go clone `0x000d0f00`, required SETTLS, zero TID args, stack/TLS classes.
5. `newosproc0`, ninth cumulative task, clone3 success, and post-S2 clone.
6. C0/B1/S2 argument rows, subset, action, TSYNC, and trace widening.
7. Setup record kind, direction, sequence, digest, truncation, and replay.
8. READY magic, size, ordering, fields, digest, FD bitmap, and relocation count.
9. Release magic, size, count, ancillary layout, truncation, repeat, and EOF.
10. Maximum 121-right and exact 504-byte control positive transfer.
11. Role manifest order, FD class, flags, size, bytes, inode, and fs-verity.
12. Semantic magic, role, kind, count, sequence, payload, TERMINAL, and EOF.
13. Error record class/detail pairing, size, exit, multiplicity, and stderr cap.
14. Direct parentage, constructor clone, inner child, pidfd substitution, wait.
15. Cgroup birth placement, controller values, pair sums, OOM, pid, and empty.
16. Landlock ABI 8/9/10, erratum, quiet fields, signed sources, and real kernels.
17. Same-UID path reopen, proc access, injected memfd, and executable rename.
18. Four seed liveness, within-engine determinism, and cross-engine equality.
19. Four spools, both comparators, all six pairs, every byte, and exact EOF.
20. Capacity, fs-verity, crash cuts, quarantine, collision, rename, and fsync.
21. All 719 source IDs and 732 result rows with no skip or aggregate.
22. Strict JCS, typed kind/version/ID/digest/length, cycles, and stale edges.
23. Materialization/P219 profile and report-instance substitution.
24. Rust 1.97.0, old nightly, missing compiler repair, and stale descendants.
25. First-assignment replay and renderer use of any stale or incomplete object.

Positive cells include maximum rights, errata bits 0/1 absence with bit 2
present, additional errata recording, renamed FD-125 path preserving the open
inode, all four distinct live seeds, and both comparators proving equality.

## 26. Evidence gates and safe parallel lanes

### 26.1 Exact gate order

```text
G00 final ADR bytes frozen
G01 P321 current-byte review receipt
G02 P322 current-byte review receipt
G03 ArchitectureAcceptanceV1 with zero residual P0/P1
G04 generated schemas, enums, object registry, and negative validators
G05 source-causal A8-PRODUCT toolchain and all source locks
G06 signed LL-K8, LL-K9, and LL-K10 builds and KVM cells
G07 Go authority patch and applied-tree qualification
G08 launcher and direct-child real-kernel qualification
G09 Rust full-image zero-relocation and entry qualification
G10 Go ET_EXEC, entry, clone/TLS, startup, and S2 qualification
G11 literal C0/B1/S2 dual-generator equality and monotonic proof
G12 exact setup, READY, release, 121-right, and FD qualification
G13 semantic frame, TERMINAL, error, and EOF qualification
G14 cgroup, rlimit, Landlock, same-UID, and cancellation qualification
G15 four independent semantic target source/build closures
G16 Rust-A and Rust-B complete equal sealed spools
G17 Go-A and Go-B complete equal sealed spools
G18 two source-disjoint comparator builds and receipts
G19 all six pairwise raw streams equal under both comparators
G20 exact 719-source registry and 732-result execution set
G21 crash, retention, quarantine, collision, and no-replace replay
G22 ConstructionQualificationV5
G23 first-assignment independent raw-byte replay
G24 local publication binding and regenerated canonical projections
```

No gate above is claimed to pass by this ADR except G00 after its final write.
G01 and G02 remain pending and bind final ADR SHA-256, bytes, LF, max line, and
mode. A future receipt cannot bind a draft digest.

### 26.2 Safe parallel lanes

After G03, the deterministic parallel schedule is:

```text
Lane A: schemas, object registry, failure/detail registry, validators
Lane B: Rust, Go, QEMU, Linux, GCC/binutils source captures
Lane C: three signed kernel builds and two-host KVM preparation
Lane D: Rust coordinator, constructor, target, and comparator A
Lane E: Go patch, Go target, Go filter analyzer, and comparator B
Lane F: role manifest, semantic frame plan, seeds, and mutation fixtures
```

G04 joins Lane A. G05 joins Lane B. G06 joins C. G07 joins the Go-patch part of
E. G08 joins launcher work in D. G09 and G10 join target work. G11 through G14
join A, C, D, E, and F. Only then may four execution lanes start. Comparator
and mutation execution wait for all four sealed spools and qualified fixtures.
Publication waits for every preceding gate.

If one lane is blocked, another listed lane may continue only until its next
hard join. No agent chooses a new next task or crosses a failed join.

## 27. P312, P315, and P316 conflict disposition

| Finding | Disposition | Final closure |
| --- | --- | --- |
| P1-01 | `AMEND` | one atomic post-READY 121-right frame |
| P1-02 | `AMEND` | one direct child, pidfd, parent, and reap |
| P1-03 | `ACCEPT` | complete entry state plus exact parent guard |
| P1-04 | `ACCEPT_WITH_ROOT_CORRECTION` | direct rt0_go and clone SETTLS |
| P1-05 | `AMEND` | CLONE_INTO_CGROUP and direct-child sums |
| P1-06 | `ACCEPT` | four verity spools and two comparators |
| P1-07 | `AMEND` | signed cells and exact 719/732 union |
| P1-08 | `ACCEPT` | separate Materialization V5 and P219 V2 |
| P1-09 | `AMEND` | strict references add raw digest and hex length |
| P1-10 | `ACCEPT` | source-causal Rust 1.97.1 and invalidation |

P315 is accepted for direct cgroup placement, durability, typed identities,
signed kernel cells, and Rust repair. Its eight-ID dedup, 711/724 cardinality,
Go wrapper continuation, and incomplete clone predicate are rejected.

P316 is accepted for the direct-child topology, atomic bulk capability frame,
zero relocation, provenance-preserving 719/732 union, cgroup arithmetic,
durability, and profile split. Its `0x00050f00` terminal Go clone mask and
shorter pre-B1 sequence are superseded by the root clone and parent-guard
audits. `P312-M033` changes meaning, not cardinality.

The final count conflict is:

```text
P311 proposal=643, incomplete
P312 proposal=651 sources and 664 results, omits P311
P315 proposal=711 sources and 724 results, rejects eight provenance rows
P316/root final=719 sources and 732 results
```

No P312 P1 remains unresolved and no conflict is delegated.

## 28. Rejected alternatives and shortcuts

Rejected:

- readable role mounts, release pipes, or pre-READY input capability;
- sequential ROLE/ACK/END delivery or any partial authority prefix;
- monitor, inner child, second pidfd, subreaper, or nonparent wait;
- numeric-PID lifecycle, signal, wait, or success evidence;
- bounded RELATIVE relocation, dynamic loader, helper, W+X, or CPython fallback;
- standard Go wrappers before B1 or `0x00050f00` as terminal clone predicate;
- absent SETTLS, nonzero TID pointers, unbound stack/TLS class, or cBPF-deref claim;
- trace-generated syscall widening or an implementation-selected predicate;
- post-clone cgroup migration, RLIMIT-only RAM, or asserted task cap;
- hash-only, partial, volatile, one-comparator, or three-comparison evidence;
- destructive cleanup, overwrite, rename replacement, or report convenience;
- syscall-emulated ABI 9/10, moving kernel head, ambient UAPI, or TCG authority;
- dedup of provenance-distinct P311/P312 rows or any count below 719/732;
- one Materialization/P219 execution profile or report restamping;
- naked digest, JSON number length, untyped edge, cycle, or text-selected success;
- old nightly, Rust 1.97.0, rustup, binary, distro, or ambient Rust;
- stale receipt reuse after any invalidating byte;
- future evidence represented as already passing; and
- any technical choice, threshold, reviewer, or architecture gate left to a user.

## 29. Residual risks and production nonclaims

1. Rust and Go share kernel, CPU, coordinator, storage, schemas, inputs, and
   specification. Equality is not independent platform attestation.
2. Comparator A and B share host and some toolchain ancestry with producers.
   Their exact intersections are recorded rather than hidden.
3. A privileged hostile host, kernel, firmware, or hardware fault can forge
   local evidence. This profile proves only its stated local boundary.
4. Qualification pointer evidence observes mappings in isolated KVM cells;
   cBPF itself validates only scalar arguments and cannot inspect pointed bytes.
5. Complete targets, filters, kernel runs, 732 results, comparator receipts,
   qualification, review receipts, and publication do not exist by decision.
6. Append-only storage is bounded. Capacity exhaustion fails closed and never
   authorizes deletion, fallback, or widening.

These are bounded nonclaims, not architecture decisions left open.

## 30. Review evidence contract

P321 and P322 must each receive the final ADR bytes only after this atomic
write. Their packets and receipts bind:

```text
decision_id=ADR-P269-AUTHORITY-MATERIALIZATION-V3
subject_path=decisions/ADR-P269-AUTHORITY-MATERIALIZATION-V3.md
subject_sha256=<final current-byte digest>
subject_bytes=<final current-byte count>
subject_lf=<final LF count>
subject_max_line=<final maximum physical line bytes>
subject_mode=0644
```

The angle-bracket fields are mechanically captured from final bytes by the
review packet producer. They are not author-selected constants and cannot be
filled from a draft. Each review must report structured P0, P1, P2 findings,
replay source digests, and avoid human-signature terminology.

`ArchitectureAcceptanceV1` can exist only when both exact reviewer IDs return
current-byte receipts with residual P0 and P1 counts zero. A rejection leaves
the ADR design decided but evidence acceptance pending a versioned corrected
ADR. It cannot be relabeled as acceptance.

## 31. Decision result

```text
DECISION_ID=ADR-P269-AUTHORITY-MATERIALIZATION-V3
ARCHITECTURE_GENERATION=Materialization_V3
EXECUTION_PROFILE=MaterializationExecutionProfileV5
LAUNCHER_SUBSTRATE=TetraAuthorityLauncherSubstrateV4
RUNTIME_FAMILY=DEFERRED_FD_ZERO_RELOC_RUST_GO_FOUR_EXECUTION_V1
DIRECT_CHILD_PER_LANE=1
PIDFD_PER_LANE=1
REAP_PER_LANE=1
MAX_ROLE_FDS=120
MAX_RIGHTS_PER_RELEASE=121
RELEASE_BYTES=160
ANCILLARY_BYTES=504
RUST_LOAD_TIME_RELOCATIONS=0
GO_LOAD_TIME_RELOCATIONS=0
GO_CLONE_FLAGS=0x000d0f00
GO_THREAD_CEILING=8
SEMANTIC_HEADER_BYTES=96
SEMANTIC_TOTAL_FRAMES_MAX=64
SEMANTIC_STREAM_BYTES_MAX=16785408
MUTATION_SOURCE_IDS=719
MUTATION_RESULT_ROWS=732
DURABLE_SPOOLS=4
RAW_BYTE_COMPARATORS=2
P219_PROFILE_DISTINCT=true
OPEN_TECHNICAL_DECISIONS=0
USER_TECHNICAL_DECISIONS_REQUIRED=0
PRODUCTION_QUALIFIED=false
CANONICAL_PUBLICATION_AUTHORIZED=false
STATUS=DECIDED_PENDING_TWO_NONAUTHOR_REVIEWS
```

Implementation agents must consume this selected design and its later accepted
typed projection. They do not choose topology, runtime, capability protocol,
relocation policy, Go clone/TLS behavior, limits, identities, evidence, or
fallbacks.

## 32. Artifact verification boundary

This ADR is the sole permitted P319 write. Final digest, bytes, LF count,
maximum line length, mode, placeholder scan, arithmetic, two quiet full reads,
and `git diff --check` are reported after the write. The file cannot contain its
own final digest without changing that digest.

## Appendix B — exact P345 current-binding map bytes

# P345 result — Materialization current-binding integration map

Status: `ACCEPTABLE`.

## Current-byte evidence

The read-only agent reproduced all six immutable packet inputs:

```text
ADR=4a162d3b2a0024b6bc9c972c27ff809af2ace28f311b15692c930da339904fa4
P316=9e3dae305814d4e44d6db495ed106312c9d7372a3b2fc308c067e9631243022f
P333=689a55390b478b329f7700d5951c997db5c899c5a51bce992d3b4671241e1935
P338=dc8b89f026bb06b71acdf1d22388afcf44ae877016925592cc3865c22d23d2d6
P342=98e96e0c980386a9f2ab7851e7d68fe8e668c47a59c8bb270535cd301180795b
G0_MAT=2bd0480839e321a22aeeab5d8bed94eae64cf3d3d87f7ec655499eddd4ddccae
```

The agent performed no repository write and intentionally did not read the
pending P343 or P344 subjects.

## Successor identity and current P316 binding

The successor retains the architecture family, execution profile and launcher
substrate, but replaces the stale frozen basis with:

```text
DECISION_ID=ADR-P269-AUTHORITY-MATERIALIZATION-V3
ARCHITECTURE_GENERATION=Materialization_V3
EXECUTION_PROFILE=MaterializationExecutionProfileV5
LAUNCHER_SUBSTRATE=TetraAuthorityLauncherSubstrateV4
RUNTIME_FAMILY=DEFERRED_FD_ZERO_RELOC_RUST_GO_FOUR_EXECUTION_V1
STATUS=DECIDED_PENDING_TWO_NONAUTHOR_REVIEWS
CURRENT_P316_SHA256=
9e3dae305814d4e44d6db495ed106312c9d7372a3b2fc308c067e9631243022f
CURRENT_P316_LOCAL_OPEN_P0=0
CURRENT_P316_LOCAL_OPEN_P1=1
CURRENT_P316_REWRITTEN=false
CURRENT_P316_KERNEL_PRODUCER_P1=
CLOSED_BY_ACCEPTED_P333_P338_P342_DECISION_COMPOSITE
```

The obsolete P316 digest
`b01aaa16a2f2486e3f94b13969668abde586ef2ed7bc474daa69f9ac77b980f1`
must not appear in the new authoritative basis. P316 remains immutable
history; the successor records a typed closure edge instead of restamping it.
Evidence: ADR lines 25–55; P316 lines 3–31, 989–1038 and 1555–1577;
P333 lines 64–80; G0-MAT lines 23–48.

## Accepted kernel-producer composite

The exact causal binding is:

```text
KERNEL_PRODUCER_BASE_DECISION_PATH=
decisions/P333-landlock-kernel-config-image-producer-final-repair.md
KERNEL_PRODUCER_BASE_DECISION_SHA256=
689a55390b478b329f7700d5951c997db5c899c5a51bce992d3b4671241e1935
KERNEL_PRODUCER_OVERRIDE_DECISION_PATH=
decisions/P338-p333-kernel-producer-v4-targeted-repair.md
KERNEL_PRODUCER_OVERRIDE_DECISION_SHA256=
dc8b89f026bb06b71acdf1d22388afcf44ae877016925592cc3865c22d23d2d6
KERNEL_PRODUCER_ACCEPTANCE_RESULT_PATH=results/P342.md
KERNEL_PRODUCER_ACCEPTANCE_RESULT_SHA256=
98e96e0c980386a9f2ab7851e7d68fe8e668c47a59c8bb270535cd301180795b
KERNEL_PRODUCER_ACCEPTANCE_VERDICT=ACCEPTABLE
KERNEL_PRODUCER_ACCEPTANCE_OPEN_P0=0
KERNEL_PRODUCER_ACCEPTANCE_OPEN_P1=0
KERNEL_PRODUCER_EFFECTIVE_CONTRACT=
P333_ALL_BYTES_EXCEPT_EXACT_P338_REPLACEMENT_REGIONS
KERNEL_PRODUCER_DECISION_LAYER_ACCEPTED=true
KERNEL_PRODUCER_INSTANCE_EVIDENCE=false
```

P338 replaces only P333 section 13.11 and the owner-before-journal branch in
sections 12.4–12.6. All other P333 bytes remain normative. P337, mutable ledger
state and the P338 author receipt are not causal authority. Evidence: P338
lines 15–55 and P342 lines 9–21 and 41–59.

## Finding dispositions

Do not invent nonexistent literal `G1-MAT-02`…`G1-MAT-06` identifiers. The
six exact closure rows are:

```text
G0-MAT-P1-01 / producer portion of G1-MAT-01=
CLOSED_AT_ACCEPTED_DECISION_LAYER_BY_P333_PLUS_P338_PLUS_P342
P329-R1-P1-01=CLOSED_IN_P333_DECISION_LAYER
P329-R1-P1-02=CLOSED_IN_P333_DECISION_LAYER
P329-R1-P1-03=CLOSED_IN_P333_AND_REPLACED_BY_P338_P342
P329-R1-P1-04=CLOSED_IN_P333_DECISION_LAYER
P329-R1-P1-05=CLOSED_IN_P333_AND_REPLACED_BY_P338_P342
P337-R1-P1-01=CLOSED_IN_P338
P337-R1-P1-02=CLOSED_IN_P338
```

The aggregate recovery result is acceptable, while execution evidence remains
future:

```text
G0_MAT_RECOVERY_DISPOSITION=ACCEPTABLE
G0_MAT_ORIGINAL_TARGET_CONTRACT_DISPOSITION=REPAIR_REQUIRED
G0_MAT_SUCCESSOR_DISPOSITION=
REPAIR_SATISFIED_AT_DECISION_INTEGRATION_LAYER_PENDING_TWO_ADR_REVIEWS
G0_MAT_EXECUTION_GATE_COMPLETE=false
```

## Producer request, result and consumer bindings

PR03 becomes an exact future descriptor-bound P333+P338 producer:

```text
authority=ProducerExecutableBindingV3 on FD13 by execveat(AT_EMPTY_PATH)
input=MaterializationKernelCellProducerRequestV3
output=MaterializationKernelCellProducerResultSetV3
matrix=LL-K8/LL-K9/LL-K10 x Intel/AMD, six ordered results
consumer=P316KernelProducerBindingV2,
ArchitectureAcceptanceKernelBindingV2, six KernelCellV2,
G04KernelCellBindingV2 and G06KernelCellBindingV2
acceptance=ConsumerEndpointManifestV2 with exactly 12 equalities
failure=P333 closed failure_code/failure_phase enums
current_instance_evidence=false
```

The request keys remain exactly:

```text
schema decision_id decision_sha256 p316_sha256 source_audit_sha256
accepted_toolchain_capsule producer_exec_binding admission_launcher_receipt
cells host_classes guest_payload_manifest capacity requested_result_schema
request_id
```

The result keys remain exactly:

```text
schema producer_interface_id request_id run_id cell host_class
producer_exec_binding producer_exec_receipt_id accepted_toolchain_capsule
source_binding toolchain_binding kernel_config_binding
kernel_artifact_binding initramfs_binding ext4_seed_binding
writable_disk_binding fsverity_manifest qemu_runtime_binding
host_kvm_profile boot_protocol_binding landlock_abi errata_set_id
behavior_result_id serial_log_binding diagnostic_log_binding qmp_transcript_binding
timing cleanup_receipt admission_receipt_id status failure nonclaims
producer_result_id
```

The result-set keys remain exactly:

```text
schema decision_id decision_sha256 request_id producer_exec_binding
producer_exec_receipt accepted_toolchain_capsule source_set kernel_config_set
kernel_image_set initramfs_set ext4_seed_set qemu_runtime_binding_id
admission_receipt results result_count consumer_endpoint_manifest nonclaims
result_set_id
```

`results` has cardinality six. The successor imports the accepted 73-schema
P333 graph without recopying or mutating it. Exact P333 evidence is at lines
2918–3000, 3027–3079, 3153–3169 and 3795–3839. Every old `KernelCellV1`
consumer becomes the typed `KernelCellV2` endpoint; V1 closed schemas are not
mutated in place.

## Reserved accepted-binding slots

Final ADR bytes must populate, not guess, these fields from accepted P343 and
P344 bytes:

```text
accepted_a8_product_binding:TypedIdentityReferenceV3
accepted_a8_product_binding_path:token
accepted_a8_product_binding_sha256:h64
accepted_native_toolchain_capsule:AcceptedNativeToolchainCapsuleBindingV3
accepted_native_toolchain_binding_path:token
accepted_native_toolchain_binding_sha256:h64
```

The A8 slot is owned by the successor architecture-acceptance binding,
produced by the accepted A8 artifact and consumed by PR00 and all A8-PRODUCT
tools. Missing acceptance, self-review, nonzero P0/P1 or path/digest/reference
mismatch fails closed.

The Native Toolchain slot has the same owner, is produced by the accepted
P344 artifact and is consumed byte-identically by PR03, its executable/build
manifests, all six results and the result set. Any canonical-byte, raw-digest,
semantic-ID, subject, review, schema/source-set or binding-ID mismatch fails
closed. Path text is diagnostic, never authority.

## Compatibility, migration and review boundary

No old review, acceptance, schema, producer or publication object is
restamped. P322/P325/P318/V1/V2 authority cannot satisfy P333 V3. Changes to
P316, P333, P338, P342, either accepted binding, a schema/domain/preimage,
producer executable, endpoint or review subject invalidate every typed
descendant through G04/G06, P219/P224/P245 and rendered projections.

Exact migration order:

```text
populate both accepted-binding slots from accepted final bytes
freeze one corrected ADR successor
run two nonauthor reviews on identical frozen bytes
emit versioned ArchitectureAcceptance only after both report P0=0/P1=0
materialize one canonical architecture document and eight schema files
continue future build/KVM/G04/G06/qualification/publication evidence
```

The canonical handoff is
`docs/architecture/authority_materialization_v3.md`. It is a projection of the
accepted ADR, not execution evidence. Both reviews bind identical path,
SHA-256, bytes, LF, max-line and mode `0644`.

## Focused rechecks and residual nonclaims

The final author must reproduce the six P345 inputs, prove the stale P316
digest absent, bind exact P333/P338/P342 bytes and override scope, validate the
request/result/result-set keys, six-result order and 12 endpoints, populate
both accepted-binding slots, and obtain two zero-P0/P1 reviews on identical
ADR bytes. Two quiet reads, format checks and a placeholder scan are required.

No producer executable, kernel/config/initramfs/ext4/QEMU output, KVM boot,
G04/G06 run, four-lane execution, 732-result qualification or publication is
claimed by this mapping.
