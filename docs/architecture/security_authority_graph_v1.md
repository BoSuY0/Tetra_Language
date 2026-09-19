# Tetra security authority graph v2 in the canonical v1 release path

Status: DECIDED.

Decision ID: ADR-SECURITY-AUTHORITY-GRAPH-V2.

Decision authority:
user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra.

This document is the complete architecture contract for the Tetra v1 security
authority DAG. It proves architecture consistency only. It never claims that
the compiler, Kernel, Broker, Surface Host, runtime or release evidence has
been implemented or executed.

## 1. Problem

The predecessor P75/P100 contract mixed four independent domains:

1. architecture semantics and ABI;
2. roadmap task counts and review packet identifiers;
3. implementation and runtime receipts;
4. release promotion state.

That design could return a success-shaped result after a producer, schema,
projection or runtime input had changed. It also contained reverse-owner edges,
omitted direct security dependencies and allowed a document-only result to be
read as runtime evidence.

The required outcome is one bounded authority DAG whose edges follow semantic
ownership, plus disjoint architecture, raw-runtime and verified-runtime
artifacts.

## 2. Current observed state and provenance

The adjudication baseline is branch main at commit
72d0c0f6646b8c0e08b45cac2852f735ffd28a09. Graphify reported the same commit.
The repository had a protected user-owned dirty overlay; none of its paths are
an authority input to this decision.

The exact canonical graph artifacts retain their pre-release v1 filenames so
no parallel authority exists, while their root schema and hash domains are v2:

- Existing:
  docs/contracts/release/v1-security-authority-graph.v1.json
- Existing:
  docs/contracts/release/v1-security-authority-graph.v1.schema.json
- Existing:
  docs/contracts/release/
  v1-security-architecture-validation-report.v2.schema.json
- Existing:
  docs/contracts/release/
  v1-broker-security-evidence-capture.v1.schema.json
- Existing:
  docs/contracts/release/
  v1-broker-security-evidence-verdict.v1.schema.json
- New implementation output:
  scripts/release/v1_0/validate-p75-security-contract.py
- New implementation output:
  scripts/release/v1_0/validate-broker-security-evidence.py
- New private runtime output:
  reports/v1_0/security/private/attempts/<attempt-id>/
  broker-security-evidence-capture.v1.json
- New public runtime output:
  reports/v1_0/security/broker-security-evidence-verdict.v1.json

The two report paths are future task outputs. Their absence during architecture
authoring is not a blocker and is not runtime evidence.

## 3. Hard constraints

1. Memory safety and lifecycle correctness outrank convenience.
2. Every authority has one semantic owner and one bounded projection.
3. Every consumer projection embeds every direct parent projection digest.
4. The graph has exactly 18 nodes and 37 edges.
5. The graph and every ordered projection are acyclic.
6. Same-task outputs use distinct owner_output_ordinal values.
7. Roadmap counts, review IDs and publication results are forbidden graph data.
8. Architecture success is PLAN_CONSISTENT and nothing stronger.
9. Raw runtime capture and independent verdict use different schemas.
10. Producer and verifier source and executable closures are distinct.
11. Every read is component-safe, bounded and replayed twice.
12. Any drift fails closed and creates no success artifact.
13. Supply Chain is the terminal authority and never consumes its own verdict.
14. No graph, template or historical report can substitute for runtime bytes.
15. No human approval or signature is represented by an agent identifier.

## 4. Affected modules and contracts

The graph binds narrow projections owned by Execution Kernel, Memory Runtime,
runtime-object trust, Linux control flow, trace isolation, seccomp, Actor
distribution, Broker allocator/readiness/supervision, Surface Host, privacy,
credentials, stack geometry, control-seal evidence and supply chain.

The architecture validator consumes the graph instance, graph schema,
architecture-report schema, its own source, independent test source, the 18
projection sources and a narrow owner-ancestry projection derived from the
roadmap task graph. Its safe-capture manifest additionally contains the exact
generation-2 authority-block registry and schema, all 23 registered source
documents, and the Broker worker-geometry join source. It proves the exact
95-live-row registry intersection before graph validation; tombstones are
absence constraints and never live graph nodes. It never consumes global task
counts.

The runtime collector consumes implemented image, kernel, filter, receipt and
campaign bytes. The runtime verifier reopens the raw attempt root and does not
trust collector verdict text.

## 5. Alternatives and weighted decision matrix

Scores use 0 through 10. The weight vector follows the delegated adjudication
order.

| Key | Criterion | Weight |
| --- | --- | ---: |
| C1 | memory safety and correctness | 25 |
| C2 | security and fail-closed behavior | 20 |
| C3 | full v1 semantic coverage | 10 |
| C4 | single ownership and lifecycle | 10 |
| C5 | bounded deterministic failure | 10 |
| C6 | ABI and migration safety | 5 |
| C7 | machine-checkable verification | 10 |
| C8 | performance | 5 |
| C9 | maintainability | 3 |
| C10 | implementation cost | 2 |

| Design | C1..C10 scores | Total / 1000 |
| --- | --- | ---: |
| P125 17-node, 34-edge draft | 7/8/7/4/6/6/5/7/4/6 | 644 |
| exact 18-node, 37-edge trust-owner split | 10/10/10/10/10/9/10/9/8/8 | 980 |
| 20-plus micro-authorities | 10/10/9/9/9/6/9/8/6/8 | 914 |

Selected design: exact 18-node, 37-edge trust-owner split.

The 34-edge draft is rejected because two edges reversed implementation
ownership and two direct parent relationships were absent. The former
17-node/36-edge graph is rejected because `TRUST_CREDENTIALS` assigned public
and private lifecycle to one owner. Micro-authorities are rejected because they
add ABI seams and invalidation joins without a correctness or security gain.

## 6. Graph root and node ABI

The graph root has exactly these members:

    schema
    architecture_state
    claim_scope
    edges
    nodes

Their fixed values are:

    schema=tetra.v1.security-authority-graph.v2
    architecture_state=DECIDED
    claim_scope=ARCHITECTURE_ONLY

A node has exactly these members:

    decision_id
    id
    implementation_owner_task
    marker
    owner_output_ordinal
    path
    projection_bytes
    projection_sha256

An edge has exactly:

    consumer
    producer
    purpose

Nodes are ordered by id. Edges are ordered by producer, consumer and purpose.
Ordering uses unsigned UTF-8 bytes. IDs and purposes are uppercase ASCII tokens.
Every path is a normalized repository-relative path.

## 7. Exact authority registry

### ACTOR_CREDENTIAL_RUNTIME

    path=docs/architecture/trust_bootstrap_v1.md
    marker=ACTOR_CREDENTIAL_RUNTIME_SECURITY_V1
    decision=TD-008-TB
    owner=V1-073
    owner_output_ordinal=1
    projection_bytes=1154
    sha256=b426a7582f2aebbfe0c98fcdd937e452e962fbe4e86bd4f2eafa67d3b52d25c4

### ACTOR_DISTRIBUTION

    path=docs/architecture/actor_distribution_v1.md
    marker=ACTOR_DISTRIBUTION_SECURITY_V1
    decision=TD-005-D
    owner=V1-073R
    owner_output_ordinal=1
    projection_bytes=1210
    sha256=b58202549285c0941bd73e25d7781e7e09ae8aef490e62a68dcd2c3f887b5666

### BROKER_ALLOCATOR

    path=docs/architecture/broker_allocator_v2.md
    marker=BROKER_ALLOCATOR_V2
    decision=ADR-BROKER-ALLOCATOR-V2
    owner=V1-069C
    owner_output_ordinal=1
    projection_bytes=5449
    sha256=d85098285b8c82e90079eafda1d94cf1a66fa9e6463ebe7310a27cb81b84d3be

### BROKER_READINESS

    path=docs/architecture/broker_launch_manager_adoption_v1.md
    marker=BROKER_READINESS_V1
    decision=ADR-BROKER-READINESS-V1
    owner=V1-074
    owner_output_ordinal=1
    projection_bytes=1456
    sha256=f15c14713dae217c392607697e853d550abc4b0bed8aed2c15734f7f025d3213

### BROKER_SUPERVISION

    path=docs/architecture/broker_launch_manager_adoption_v1.md
    marker=BROKER_SUPERVISION_V1
    decision=ADR-BROKER-SUPERVISION-V1
    owner=V1-074
    owner_output_ordinal=2
    projection_bytes=1009
    sha256=a241118c6303be51900f657fdc28234e8513dd4dea569701d62ab8323beac2f1

### CONTROL_SEAL_EVIDENCE

    path=docs/architecture/execution_kernel_memrt_binding_v1.md
    marker=CONTROL_SEAL_EVIDENCE_SECURITY_V1
    decision=ADR-CONTROL-SEAL-EVIDENCE-V1
    owner=V1-042S
    owner_output_ordinal=1
    projection_bytes=1358
    sha256=84ad5b1f637aa2e1d8df3e1a0e2cd6cdff130fd62f4d602fbe8813b524052202

### EXECUTION_KERNEL_SECURITY

    path=docs/architecture/execution_kernel_v1.md
    marker=EXECUTION_KERNEL_SECURITY_V1
    decision=TD-002
    owner=V1-041
    owner_output_ordinal=1
    projection_bytes=964
    sha256=1ff25e7fa994d93445f92ade46b84b7fda7180d87e3b2d428d60fbcabcb7dd88

### KERNEL_MEMRT_COMBINED

    path=docs/architecture/execution_kernel_memrt_binding_v1.md
    marker=KERNEL_MEMRT_COMBINED_SECURITY_V1
    decision=ADR-KERNEL-MEMRT-COMBINED-V1
    owner=V1-042
    owner_output_ordinal=2
    projection_bytes=1139
    sha256=f22d25fba1d46036dc63bcabcc5fad5363b40a9283065da310f86ecac7df5c72

### LINUX_CONTROL_FLOW

    path=docs/architecture/linux_x64_control_flow_security_profile_v1.md
    marker=LINUX_CONTROL_FLOW_SECURITY_V1
    decision=P75-LINUX-X64-CET-PROFILE-V1
    owner=V1-041S
    owner_output_ordinal=2
    projection_bytes=851
    sha256=9a542e6e9f4304f60d82a6a94994aeb5d4795acbacfa2d4fcdcd7a0e35776dd0

### MEMRT_BINDING_SECURITY

    path=docs/architecture/execution_kernel_memrt_binding_v1.md
    marker=MEMRT_BINDING_SECURITY_V1
    decision=TD-004
    owner=V1-042
    owner_output_ordinal=1
    projection_bytes=713
    sha256=28fddaa2083afaa7c7e4a769657b58f02ae70f6af6c19a202e23d2c30d4b5a1c

### RUNTIME_OBJECT_TRUST

    path=docs/architecture/runtime_object_trust_manifest_v1.md
    marker=RUNTIME_OBJECT_TRUST_SECURITY_V1
    decision=TD-003-RTM
    owner=V1-032R
    owner_output_ordinal=1
    projection_bytes=753
    sha256=68162a20c4183a6ad25f324e36ec3536efdd348e6b69f0dd3d176fb9ae81a2e5

### SECCOMP_COMPILER

    path=docs/architecture/seccomp_policy_compiler_v2.md
    marker=SECCOMP_POLICY_COMPILER_V2
    decision=ADR-SECCOMP-COMPILER-V2
    owner=V1-041P
    owner_output_ordinal=1
    projection_bytes=2100
    sha256=a0c48b544c05279546c8cc17b50cec1e789acfb2ce21038949f6b8f7bbfc943f

### SECURITY_PRIVACY

    path=docs/architecture/security_privacy_v1.md
    marker=SECURITY_PRIVACY_AUTHORITY_V1
    decision=TD-008-SP1
    owner=V1-101
    owner_output_ordinal=1
    projection_bytes=765
    sha256=0a3f63b8587006fb0553d554f757349f92d0c9f2fcb4c3bc949eff9590d1384d

### STACK_GEOMETRY

    path=docs/architecture/native_thread_stack_geometry_v1.md
    marker=NATIVE_THREAD_STACK_GEOMETRY_V1
    decision=ADR-NATIVE-THREAD-STACK-GEOMETRY-V1
    owner=V1-041S
    owner_output_ordinal=1
    projection_bytes=608
    sha256=166778d5fb1c9806005294d793737cd98108723ec0b4d7ff6c1be5e5deac75f6

### SUPPLY_CHAIN

    path=docs/architecture/security_supply_chain_v1.md
    marker=SUPPLY_CHAIN_SECURITY_V1
    decision=TD-013-P
    owner=V1-104
    owner_output_ordinal=1
    projection_bytes=1534
    sha256=f65a23b151c9be71a7a27b2dd0a6fd8774523a48fd8607b824c5909a47420d7b

### SURFACE_HOST_CAPABILITY

    path=docs/architecture/surface_host_capability_bootstrap_v1.md
    marker=SURFACE_HOST_CAPABILITY_V1
    decision=ADR-SURFACE-HOST-CAPABILITY-V1
    owner=V1-075
    owner_output_ordinal=1
    projection_bytes=2239
    sha256=776f2bdeb0e83bb80cab8d1438ea571d0206149350e1b330540fee11c3f4074f

### TRACE_ISOLATION_BUNDLE

    path=docs/architecture/linux_trace_isolation_v1.md
    marker=TRACE_ISOLATION_BUNDLE_V1
    decision=ADR-TRACE-ISO-V1
    owner=V1-041T
    owner_output_ordinal=1
    projection_bytes=679
    sha256=ca94b0b1bca2eafaaf9a1a468779a0f85a36bfcbe4bf3c343f094435bf679c7c

### TRUST_BOOTSTRAP_PUBLIC

    path=docs/architecture/trust_bootstrap_v1.md
    marker=TRUST_BOOTSTRAP_PUBLIC_SECURITY_V1
    decision=TD-008-TB
    owner=V1-101T
    owner_output_ordinal=1
    projection_bytes=1253
    sha256=9609c59e0a66f7174440b6860128a62c196ef1ca08711616b69f9c79e3e2cb36

## 8. Exact edge set

    ACTOR_CREDENTIAL_RUNTIME -> ACTOR_DISTRIBUTION : NODE_CREDENTIAL_RUNTIME
    ACTOR_CREDENTIAL_RUNTIME -> BROKER_READINESS : CREDENTIAL_AUTHORITY
    ACTOR_CREDENTIAL_RUNTIME -> SUPPLY_CHAIN : RELEASE_TRUST
    ACTOR_DISTRIBUTION -> BROKER_READINESS : ACTOR_ABI
    BROKER_ALLOCATOR -> BROKER_READINESS : ALLOCATOR_AUTHORITY
    BROKER_READINESS -> BROKER_SUPERVISION : READY_PRECONDITION
    BROKER_READINESS -> SUPPLY_CHAIN : BROKER_IMAGE
    BROKER_SUPERVISION -> SUPPLY_CHAIN : MANAGER_ADOPTION
    CONTROL_SEAL_EVIDENCE -> SUPPLY_CHAIN : TERMINAL_EVIDENCE
    EXECUTION_KERNEL_SECURITY -> KERNEL_MEMRT_COMBINED : KERNEL_PARENT
    KERNEL_MEMRT_COMBINED -> ACTOR_DISTRIBUTION : ACTOR_EXECUTION_ROOT
    KERNEL_MEMRT_COMBINED -> CONTROL_SEAL_EVIDENCE : LIFECYCLE_STATE
    LINUX_CONTROL_FLOW -> BROKER_READINESS : PROCESS_BOUNDARY
    LINUX_CONTROL_FLOW -> CONTROL_SEAL_EVIDENCE : CAPTURE_ENFORCEMENT
    LINUX_CONTROL_FLOW -> EXECUTION_KERNEL_SECURITY :
    PLATFORM_SECURITY_SUBSTRATE
    LINUX_CONTROL_FLOW -> SURFACE_HOST_CAPABILITY : HOST_PROCESS_BOUNDARY
    MEMRT_BINDING_SECURITY -> KERNEL_MEMRT_COMBINED : MEMRT_PARENT
    RUNTIME_OBJECT_TRUST -> CONTROL_SEAL_EVIDENCE :
    PRIVILEGED_SITE_AUTHORITY
    RUNTIME_OBJECT_TRUST -> KERNEL_MEMRT_COMBINED :
    PRIVILEGED_OBJECT_FORMAT
    RUNTIME_OBJECT_TRUST -> SUPPLY_CHAIN : TOOLCHAIN_TRUST_ROOT
    SECCOMP_COMPILER -> BROKER_READINESS : BROKER_SYSCALL_BOUNDARY
    SECCOMP_COMPILER -> LINUX_CONTROL_FLOW : SYSCALL_BOUNDARY
    SECCOMP_COMPILER -> SURFACE_HOST_CAPABILITY : HOST_SYSCALL_BOUNDARY
    SECURITY_PRIVACY -> ACTOR_DISTRIBUTION : ACTOR_SECURITY_POLICY
    SECURITY_PRIVACY -> BROKER_READINESS : PRIVACY_POLICY
    SECURITY_PRIVACY -> CONTROL_SEAL_EVIDENCE : EVIDENCE_PRIVACY_POLICY
    SECURITY_PRIVACY -> EXECUTION_KERNEL_SECURITY : KERNEL_SECURITY_POLICY
    SECURITY_PRIVACY -> SUPPLY_CHAIN : RELEASE_POLICY
    SECURITY_PRIVACY -> SURFACE_HOST_CAPABILITY : HOST_PRIVACY_POLICY
    SECURITY_PRIVACY -> TRUST_BOOTSTRAP_PUBLIC : CREDENTIAL_POLICY
    STACK_GEOMETRY -> BROKER_READINESS : STACK_AUTHORITY
    STACK_GEOMETRY -> SURFACE_HOST_CAPABILITY : HOST_STACK_AUTHORITY
    SURFACE_HOST_CAPABILITY -> SUPPLY_CHAIN : HOST_IMAGE
    TRACE_ISOLATION_BUNDLE -> BROKER_SUPERVISION : ADOPTION_IDENTITY
    TRACE_ISOLATION_BUNDLE -> LINUX_CONTROL_FLOW : TRACE_BOUNDARY
    TRACE_ISOLATION_BUNDLE -> SURFACE_HOST_CAPABILITY : HOST_IDENTITY
    TRUST_BOOTSTRAP_PUBLIC -> ACTOR_CREDENTIAL_RUNTIME :
    BOOTSTRAP_PROFILE_PARENT

The line wraps above are prose only. The JSON edge values remain one exact
producer, consumer and purpose tuple per item.

## 9. Projection extraction and parent integrity

For marker X, the unique framing bytes are:

    <!-- BEGIN X -->
    opening fence: three backticks followed by text and LF
    projection bytes
    closing fence: three backticks and LF
    <!-- END X -->

The digest covers projection bytes only, including their final LF. It excludes
both fence lines and both HTML marker lines. A missing or duplicate marker,
nested marker, BOM, CR, missing final LF or non-UTF-8 byte rejects.

For every graph edge P to C, C must contain exactly one line:

    parent.P.projection_sha256=<P projection SHA-256>

No undeclared parent line is legal. The parent line is inside C's projection,
so a parent change deterministically invalidates C and every descendant.

## 10. Safe capture and concurrency

The validator opens the repository root once with O_PATH, O_DIRECTORY,
O_CLOEXEC and O_NOFOLLOW. It splits every relative path by slash and rejects an
empty component, dot, dot-dot, backslash, NUL, absolute path or path over 1,024
bytes.

Each component is opened with openat2 and all of:

    RESOLVE_BENEATH
    RESOLVE_NO_SYMLINKS
    RESOLVE_NO_MAGICLINKS
    RESOLVE_NO_XDEV

The final descriptor uses O_RDONLY, O_CLOEXEC and O_NOFOLLOW. Both the visible
path and open descriptor must name one regular file with st_nlink equal to 1.
Before and after each read, statx captures:

    device major and minor
    inode
    byte size
    mtime seconds and nanoseconds
    ctime seconds and nanoseconds
    mode
    link count

The visible-path and open-descriptor tuples must match. The before and after
tuples must match. Reads over the per-file cap reject before hashing.

One validation attempt performs two complete ordered captures, A then B. It
opens every unique source path independently in each capture. A and B must have
identical canonical capture manifests and byte digests. There is no retry. A
single drift result aborts the attempt.

The validator holds no writable source descriptor and writes only to a private
staging directory. Publication uses create-only rename after every check. No
thread or process may mutate graph inputs during a successful attempt.

## 11. Ownership and lifecycle

Source projection owners implement their own nodes. An edge producer owner must
be the same task or an ancestor of the consumer owner in the product DAG.
V1-101T owns only `TRUST_BOOTSTRAP_PUBLIC`; V1-073 owns only
`ACTOR_CREDENTIAL_RUNTIME`. The latter embeds the former's exact projection
digest. A reverse runtime-to-public digest, report or task edge is forbidden.

Two nodes share V1-041S:

    STACK_GEOMETRY owner_output_ordinal=1
    LINUX_CONTROL_FLOW owner_output_ordinal=2

Two nodes share V1-042:

    MEMRT_BINDING_SECURITY owner_output_ordinal=1
    KERNEL_MEMRT_COMBINED owner_output_ordinal=2

Two nodes share V1-074:

    BROKER_READINESS owner_output_ordinal=1
    BROKER_SUPERVISION owner_output_ordinal=2

Ordinal order is a hard local predecessor. Duplicate or reversed ordinals
reject. The validator derives a narrow ancestry projection for only the owner
tasks and predecessor paths needed by these 18 nodes. Unrelated roadmap tasks
or global counts cannot change the security graph digest.

Graph lifecycle is:

    source projections stable
    first safe capture
    second safe capture
    schema and exact-inventory validation
    parent and owner-ancestry validation
    cycle replay
    architecture report staging
    create-only publication

Runtime evidence begins only after the architecture report exists and product
implementation tasks have produced real executable evidence.

## 12. Hash and data-layout ABI

All multibyte integers below are unsigned big-endian. SHA-256 values are raw
32-byte values inside preimages and lowercase hex only in JSON.

FRAME(label, value) is:

    u16 label_byte_count
    label UTF-8 bytes
    u64 value_byte_count
    value bytes

The authority-closure preimage is:

    ASCII TETRA_SECURITY_AUTHORITY_CLOSURE_V2 plus NUL
    FRAME(schema, graph schema value)
    FRAME(architecture_state, DECIDED)
    FRAME(claim_scope, ARCHITECTURE_ONLY)
    u32 node count
    each ordered node:
      FRAME(id, UTF-8 value)
      FRAME(path, UTF-8 value)
      FRAME(marker, UTF-8 value)
      FRAME(decision_id, UTF-8 value)
      FRAME(implementation_owner_task, UTF-8 value)
      FRAME(owner_output_ordinal, u32 value)
      FRAME(projection_bytes, u64 value)
      FRAME(projection_sha256, raw 32 bytes)
    u32 edge count
    each ordered edge:
      FRAME(producer, UTF-8 value)
      FRAME(consumer, UTF-8 value)
      FRAME(purpose, UTF-8 value)

The preimage is 10,378 bytes. Its SHA-256 is:

    46e41395a17ea4d9cd3fb17f09d9665b71efd47eaf6c32574d6a0d8c6b2f85e6

The graph file SHA-256 is:

    78e06c10073c744547744b934f8d81620deda49b64e72b857eb8c2a2d48b2843

A semantic graph-value digest is also available. Recursively sort object keys,
emit canonical compact JSON with no insignificant whitespace or final LF, then
hash:

    ASCII TETRA_SECURITY_AUTHORITY_GRAPH_VALUE_V2 plus NUL
    u64 canonical JSON byte count
    canonical JSON bytes

The canonical value has 9,804 bytes. Its domain-separated SHA-256 is:

    66e5839cd4f3697b851f72f451d746d3f359674b116467f18c6f4e55f122e9cd

The architecture input digest uses the same FRAME operation:

    ASCII TETRA_SECURITY_ARCH_INPUT_V2 plus NUL
    FRAME(graph_file, exact graph file bytes)
    FRAME(graph_schema, exact graph schema bytes)
    FRAME(report_schema, exact report schema bytes)
    FRAME(validator_source, exact validator source bytes)
    FRAME(independent_test_source, exact independent test source bytes)
    FRAME(owner_projection, canonical narrow owner-ancestry bytes)
    FRAME(capture_manifest, canonical equal A/B manifest bytes)

`capture_manifest` is the canonical ordered component-safe capture of the
graph/schema/report sources, validator and independent test sources, all 18
projection sources, generation-2 authority-block registry/schema, all 23
registered documents, worker-geometry join source and narrow owner-ancestry
projection. The manifest binds the exact 95 live authority rows and four
tombstone absence results. Omitting a registered source, accepting an
unregistered authority fence or substituting a predecessor registry fails
before architecture-report staging.

No timestamp, absolute path, agent ID or roadmap count enters a digest.

## 13. Architecture report v2

The success report schema is
tetra.release.security-architecture-validation-report.v2. It contains exactly:

    schema
    status
    code
    claim_scope
    implementation_evidence
    runtime_evidence
    architecture_graph_sha256
    architecture_authority_sha256
    authority_count
    authority_edge_count
    capture_a_sha256
    capture_b_sha256
    input_sha256
    detail

Success values are:

    status=PLAN_CONSISTENT
    code=P75A200_PLAN_CONSISTENT
    claim_scope=ARCHITECTURE_ONLY
    implementation_evidence=NOT_EVALUATED
    runtime_evidence=NOT_EVALUATED
    authority_count=18
    authority_edge_count=37
    detail=ALL_18_AUTHORITIES_AND_37_EDGES_CONSISTENT

capture_a_sha256 and capture_b_sha256 must be equal. The schema file is
existing and has SHA-256:

    1fcdea090474762f143b7f8f7ac115e7b074aa30ec2db7b58cc3be6aee2b596f

The implementation command shape is:

    python3 scripts/release/v1_0/validate-p75-security-contract.py \
      --repo . \
      --graph docs/contracts/release/ \
      v1-security-authority-graph.v1.json \
      --graph-schema docs/contracts/release/ \
      v1-security-authority-graph.v1.schema.json \
      --report-schema docs/contracts/release/ \
      v1-security-architecture-validation-report.v2.schema.json \
      --out <private-staging-report>

The command wrapping above denotes one argument after each option; newline
layout is not part of the command ABI.

Failure emits one compact sorted-key JSON object plus LF to stdout and exits
nonzero. It never writes or preserves a success report. The object contains
exactly schema, status, code and detail. status is FAIL. Stable code classes are:

    P75A201_JSON_INVALID
    P75A202_SCHEMA_MISMATCH
    P75A203_INVENTORY_MISMATCH
    P75A204_UNSAFE_PATH
    P75A205_SOURCE_DRIFT
    P75A206_PROJECTION_MISMATCH
    P75A207_PARENT_MISMATCH
    P75A208_OWNER_ORDER
    P75A209_OWNER_FORWARD
    P75A210_CYCLE
    P75A211_CAPTURE_REPLAY
    P75A212_HASH_MISMATCH
    P75A213_REPORT_PUBLICATION
    P75A299_INTERNAL

P75A299_INTERNAL is the terminal validator-internal class. It is not a
semantic, schema, hash, source-drift or publication mismatch and must never be
relabeled as one. Its detail is exactly `unexpected validator failure`. It
emits the same four-field failure object to stdout, emits nothing to stderr,
contains no traceback, exception text, source path or captured content, and
never creates or preserves the requested output report.

## 14. Raw runtime capture

The private capture schema is
tetra.release.broker-security-evidence-capture.v1. Its state is always
CAPTURED_NOT_VERIFIED and claim_scope is RUNTIME_INPUT_ONLY.

It freezes exact identities for:

- graph, graph schema and authority closure;
- clean Git source, compiler source/executable and linker executable;
- producer source, executable, executable closure and command;
- Native Tetra, Actor Broker and Surface Host image closures;
- kernel source, config, patch, image, microcode and CPU capability;
- systemd source and executable plus calibration profile;
- the 32-object seccomp v2 bundle and installed-filter root;
- Kernel, memrt, Actor, trace, stack, allocator, TLS, launch, manager,
  Surface capability and control-seal receipts;
- eight exact positive/negative campaign classes;
- raw manifest and Merkle roots, byte count and artifact count;
- closed invalidation generation and complete input-vector digest.

The exact campaign order is:

    BROKER_ADOPTION
    FALSE_EVIDENCE
    SECCOMP_MUTATION
    SHUTDOWN_RACE
    STACK_GEOMETRY
    STALE_ABI
    SURFACE_CAPABILITY
    TRACE_ISOLATION

The first capture in a lineage uses 64 lowercase zeroes for
supersedes_capture_sha256. Later captures use the prior exact capture digest.
No raw path, host identifier, address, key material or trace payload is copied
to the public verdict.

The collector command shape is:

    tetra collect-broker-security-evidence \
      --architecture-graph <graph> \
      --attempt <64-lowercase-hex-attempt-id> \
      --raw-root <new-private-attempt-root> \
      --out <new-private-capture>

The capture schema file SHA-256 is:

    7f559daaa9d02d869e17d0089459c7a35ae35b0e6ff2f2e47c6506d5ff5e159e

## 15. Independent runtime verdict

The public schema is
tetra.release.broker-security-evidence-verdict.v1. A persisted verdict has:

    state=EVIDENCE_VERIFIED
    code=P75R200_EVIDENCE_VERIFIED
    claim_scope=RUNTIME_VERDICT_REDACTED
    image_count=3
    campaign_class_count=8
    detail=INDEPENDENT_RAW_REPLAY_VERIFIED

### 15.1 Exact eleven-receipt aggregate ABI

The initial draft named `receipts_root_sha256` without freezing its preimage.
That would allow producer and verifier to agree accidentally on JSON order,
hex text or a different Merkle shape. Three alternatives were adjudicated:

| Alternative | Correctness | Fail closed | Verifiable | Evolution | Result |
| --- | ---: | ---: | ---: | ---: | --- |
| RFC 8785 hash of the receipts object | 7 | 7 | 8 | 6 | rejected |
| sorted binary Merkle tree | 8 | 8 | 7 | 9 | rejected |
| fixed domain-separated typed vector | 10 | 10 | 10 | 7 | selected |

The JSON hash is coupled to representation instead of the semantic raw
digests. The Merkle design needs a second tree-shape, odd-leaf and duplicate
policy without providing value for a closed eleven-member set. The fixed vector
has one decoder, no implicit ordering and the smallest proof surface.

`receipts_root_profile` is exactly
`TETRA_BROKER_SECURITY_RECEIPTS_ROOT_V1`. The root is:

```text
SHA256(
  ASCII("TETRA_BROKER_SECURITY_RECEIPTS_ROOT_V1") || 0x00 ||
  u32be(11) ||
  for each exact label below in listed lexical order:
    u16be(label_ascii_byte_count) || label_ascii ||
    hex_decode_exact_64_lowercase(receipts[label])
)
```

The labels are exactly:

```text
actor_runtime_root_sha256
broker_allocator_root_sha256
broker_launch_root_sha256
broker_manager_adoption_root_sha256
control_seal_root_sha256
execution_kernel_root_sha256
memrt_binding_root_sha256
stack_geometry_root_sha256
surface_capability_root_sha256
tls_identity_root_sha256
trace_isolation_root_sha256
```

Labels are ASCII, have no NUL, and are length-prefixed even though the set is
closed. Digest text is decoded to raw 32 bytes; hashing its 64 hexadecimal
characters is forbidden. `control_seal_root_sha256` must equal the exact
canonical JCS whole-object SHA-256 of the accepted V3 control-seal domain
verdict. No path, receipt bytes, producer verdict or twelfth label enters this
root.

The independent verifier recomputes this vector from the private capture and
requires byte equality with the public verdict. Missing, extra, reordered,
renamed, duplicate, uppercase, non-hex, text-hashed or V3-substituted inputs
fail before verdict publication. Any profile, label, encoding, order or member
change requires a versioned successor and invalidates the capture, public
verdict, supply-chain root and all release descendants.

The verifier source closure and executable closure must differ from both
producer closures. Equality in either dimension rejects. The verifier opens
the raw attempt root independently, rebuilds its Merkle manifest, replays every
receipt and campaign oracle, recomputes every root and compares the complete
invalidation vector. Producer verdict text is not an input.

The verifier command shape is:

    python3 scripts/release/v1_0/ \
      validate-broker-security-evidence.py \
      --capture <private-capture> \
      --raw-root <private-attempt-root> \
      --architecture-graph <graph> \
      --out <new-public-verdict>

A failed runtime replay emits FAIL JSON to stdout, exits nonzero and creates no
verdict file. A previous verdict for another capture or generation cannot be
restamped.

The verdict schema file SHA-256 is:

    43a229c78cd3fe62a323a4350921ca7080f8cbfd2fb798daacefe3ecf832be5c

## 16. Resource limits

Architecture limits are exact:

    node_count=18
    edge_count=37
    node_cap=18
    edge_cap=37
    source_file_bytes<=16777216
    graph_file_bytes<=262144
    schema_file_bytes<=1048576
    marker_name_bytes<=256
    path_bytes<=1024
    JSON_depth<=16
    capture_passes=2
    capture_retries=0

Runtime limits are exact:

    images=3
    seccomp_objects=32
    campaign_classes=8
    campaign_cases_per_class<=1048576
    raw_artifacts<=1048576
    raw_total_bytes<=1099511627776
    capture_generation<=9007199254740991
    one_private_attempt_root_per_attempt_id
    one_public_verdict_per_capture_digest

Exceeding a limit is deterministic resource failure, never partial evidence.

## 17. Failure, rollback and memory ordering

Architecture capture is read-only. Staging is private and unpublished until
both captures, all digests, parent rows, owner order and cycle replay succeed.
On failure, close descriptors, delete only the current private staging file and
leave current published authority untouched.

Runtime collection is create-only. On collection failure, the attempt remains
private and non-promotable. On verification failure, no public verdict exists.
Deletion or cleanup of prior evidence is never a recovery step.

The file publication happens after all source reads and hashes. The create-only
rename is the publication release point. Consumers open the published inode,
verify its expected digest, then parse it; successful digest verification is
their acquire point. No consumer may combine files from different graph or
invalidation generations.

## 18. Negative tests

The architecture validator must reject at least:

1. 17 or 19 nodes;
2. 36 or 38 edges;
3. any reordered node or edge;
4. either P125 reverse-owner edge;
5. a missing Seccomp-to-Broker edge;
6. a missing Privacy-to-Control-Seal edge;
7. a missing, extra or stale parent digest row;
8. same-task duplicate or reversed ordinals;
9. an owner task that is not an ancestor of its consumer;
10. graph, owner or projection cycles;
11. an overbroad stack projection with Broker-private policy;
12. marker duplication, nesting or framing drift;
13. a path with dot, dot-dot, empty, backslash or absolute components;
14. symlink, magic link, mount crossing or hardlink;
15. visible/open inode mismatch;
16. size, mode, link, mtime or ctime drift during read;
17. unequal A and B capture manifests;
18. BOM, CRLF, duplicate JSON key, float, null or extra property;
19. a roadmap count, review ID or P100 receipt in graph/report;
20. PASS_FINAL, PROMOTABLE or runtime success in architecture output;
21. architecture success used as runtime evidence;
22. producer and verifier source or executable identity equality;
23. missing raw Merkle leaf or changed runtime receipt;
24. dirty-worktree runtime capture;
25. verdict reuse after any invalidation-vector change.
26. composite `TRUST_CREDENTIALS`, a multi-owner node or either split node
    assigned to the other's owner;
27. a missing public-to-runtime edge, a reverse runtime-to-public edge or a
    runtime projection that omits the exact public projection digest;

## 19. Evidence gates and invalidation

Architecture evidence is current only when:

- all 18 source digests match the registry;
- every direct parent line matches;
- schema validation accepts the exact inventory;
- both source captures are equal;
- the authority DAG and projection DAG have zero cycles;
- owner forward contradictions are zero;
- graph and authority digests match this contract;
- focused positive and negative tests pass.

A source projection, graph/schema, validator/test source, marker, owner, edge,
hash rule, path rule or owner-ancestry change invalidates architecture evidence.

A compiler, linker, image, kernel, seccomp object, receipt, campaign,
environment, collector, verifier, raw manifest or invalidation change
invalidates runtime evidence. Architecture drift invalidates both domains.
Runtime-only drift does not rewrite a correct architecture graph.

## 20. Migration and compatibility

The historical 15-node/21-edge graph, P125 17-node/34-edge draft, former
17-node/36-edge composite-trust graph, `tetra.broker.p75-binding.v2` and P100
mutable replacement receipt are rejected as current authority. They have no
compatibility adapter and remain historical rejection evidence only.

The canonical release-path compatibility boundary is the v2 root schema,
ordered inventory, projection registry, edge set, extraction rules, v2 hash
domains and split report schemas in this document. The retained `v1-*`
filenames are locators only and do not authorize the rejected v1 graph value.
No fallback parser or compatibility adapter exists. Any semantic change requires
a versioned successor, a new instance, fresh negative tests and full descendant
invalidation.

An unrelated roadmap node or edge does not change this graph. A change to an
owner task's relevant ancestry does.

## 21. Rejected alternatives and residual risks

Rejected:

- copied task counts and report fields, because they create false invalidation;
- one whole-file global manifest, because it hides semantic ownership;
- repeated whole-graph blocks, because they create reciprocal digest pressure;
- 34-edge P125 draft, because ownership and direct dependencies are incomplete;
- composite public/private `TRUST_CREDENTIALS`, because one singular owner
  cannot own both V1-101T bootstrap publication and V1-073 secret lifecycle;
- more than 20 micro-authorities, because extra seams add no safety;
- one combined capture/verdict, because the producer could certify itself;
- retry on source drift, because it can hide a live mutator;
- last-known-good restamping, because it creates false evidence.

Residual risks:

- the future validators and runtime producers are not implemented by this
  architecture-only task;
- a compromised kernel or evidence host can falsify local observations;
- SHA-256 collision risk is accepted as the v1 cryptographic assumption;
- external publication still requires A7-RC or A7-FINAL;
- credentials, private signing keys and legal signatures remain human/external.

None of these risks reopens the technical graph decision.

## 22. Independent review evidence

P126 independently reviewed the P125 draft, corrected two reverse-owner edges,
added two missing direct edges and reproduced zero graph cycles and zero
owner-forward contradictions. P148 then independently found the remaining
composite trust owner and selected the two-node successor after comparing four
ownership designs. P150 applied the bounded trust/graph remediation; neither
agent is a human approver.

Reviewer agent:

    /root/p126_security_graph_rebuttal
    /root/p148_trust_boundary_crossreview
    /root/p150_trust_boundary_remediation

Review digest:

    01d487056a90d2fb89c3d437a8bb6c258b75b28f41013d4ceaa637a5e0465aea
    3dd9ad8f8cd9da5b343f6ec42a30a6b5b527a897cd378a0531306169b042a275

The identifier is internal AI review evidence, not a human approval or
signature.

Artifact digests:

    graph_schema_sha256=
    84006ec7c2dac91070e599a3c4c9434d480c31d1b45e161e3510db655e773332
    architecture_report_schema_sha256=
    1fcdea090474762f143b7f8f7ac115e7b074aa30ec2db7b58cc3be6aee2b596f
    runtime_capture_schema_sha256=
    7f559daaa9d02d869e17d0089459c7a35ae35b0e6ff2f2e47c6506d5ff5e159e
    runtime_verdict_schema_sha256=
    43a229c78cd3fe62a323a4350921ca7080f8cbfd2fb798daacefe3ecf832be5c

## 23. Normative projection

<!-- BEGIN SECURITY_AUTHORITY_GRAPH_V2 -->
```text
schema=tetra.security.authority-graph-contract.v2
decision=ADR-SECURITY-AUTHORITY-GRAPH-V2
status=DECIDED
claim_scope=ARCHITECTURE_ONLY
node_count=18
edge_count=37
graph_schema=tetra.v1.security-authority-graph.v2
graph_sha256=78e06c10073c744547744b934f8d81620deda49b64e72b857eb8c2a2d48b2843
authority_sha256=46e41395a17ea4d9cd3fb17f09d9665b71efd47eaf6c32574d6a0d8c6b2f85e6
graph_value_sha256=66e5839cd4f3697b851f72f451d746d3f359674b116467f18c6f4e55f122e9cd
report_schema=tetra.release.security-architecture-validation-report.v2
success=PLAN_CONSISTENT_ONLY
implementation_evidence=NOT_EVALUATED
runtime_evidence=NOT_EVALUATED
capture=COMPONENT_SAFE_TWO_EQUAL_PASSES_NO_RETRY
hashing=DOMAIN_SEPARATED_LENGTH_FRAMED
runtime_capture=tetra.release.broker-security-evidence-capture.v1
runtime_verdict=tetra.release.broker-security-evidence-verdict.v1
producer_verifier=DISJOINT_SOURCE_AND_EXECUTABLE_CLOSURES
roadmap_counts=FORBIDDEN
review_ids=FORBIDDEN
runtime_claim_from_architecture=FORBIDDEN
failure=FAIL_CLOSED_NO_SUCCESS_ARTIFACT
change_control=VERSIONED_SUCCESSOR_AND_TYPED_INVALIDATION
```
<!-- END SECURITY_AUTHORITY_GRAPH_V2 -->

The exact inner UTF-8/LF projection bytes include one final LF.

Projection bytes: 1,091.

Projection SHA-256:

    246dd92ab1785c99f16fc024f118277f9e09414f5c516c562bc7b2f9e52ba4cf
