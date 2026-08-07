# P39 — Corrected roadmap execution-contract adjudication

Status: `DECIDED`

Packet: `P39-EXECUTION-CONTRACT-CORRECTED-ADJUDICATION`

Author agent: `/root/execution_contract_architect`

Supersedes as execution authority:
`P36-roadmap-execution-contract-adjudication.md`.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

P39 is the formal Round-3 rebuttal to P38. It accepts every P38 finding and
replaces the defective P36 details with one closed execution architecture.
P36 remains immutable historical evidence; an implementer consumes P39.

This packet changes no renderer, validator, generated roadmap, product
architecture document, source file, user-owned path, Git state or external
system. It writes only this structured adjudication.

## 1. Review boundary and frozen evidence

- Repository: `/home/tetra/Desktop/Projects/Tetra_Language`.
- Branch: `main`.
- HEAD: `72d0c0f6646b8c0e08b45cac2852f735ffd28a09`.
- Git object format: `sha1`.
- Git common directory: source-root `.git`.
- The worktree was already dirty. The six user-owned `dumps/*` deletions were
  neither restored nor modified.
- P35 is now a stable replayable artifact. Its final SHA-256 is
  `a8933fa205295537e2a1067d6c7aecf2075fd7379aa65b4fdf72cca2a16a3081`.
- P38 contains ten P0 and eight P1 findings. Its SHA-256 is
  `9f7aae672a0838bd2a110063f6d3c51cc2ff05f2ed8ef796263e6768930b9b3f`.
- P32 currently proves an eleven-output transaction. P39 expands the selected
  future transaction to fourteen outputs; this correction supersedes P35's
  older eleven-output staged-root text.
- Editable graph remains 118/236 while current in-memory authority is 120/238
  through a hidden A7 split. The corrected source authority is directly
  120 tasks and 238 hard edges.

## 2. Formal finding dispositions

Every finding is `ACCEPT`. There are zero unsupported rejections.

| Finding | Disposition | Repository evidence and correction owner |
| --- | --- | --- |
| P38-P0-01 | `ACCEPT` | source `.git`; D01 bundle/import and commit-tree |
| P38-P0-02 | `ACCEPT` | future values in P36 static rows; D02 receipt split |
| P38-P0-03 | `ACCEPT` | no prior proof producer; D03 bootstrap engines |
| P38-P0-04 | `ACCEPT` | mutable `statvfs`, observed FDs; D04 round lease |
| P38-P0-05 | `ACCEPT` | terminal non-GO pending state; D05 attempt lifecycle |
| P38-P0-06 | `ACCEPT` | principal/window absent; D06 bounded dispatcher |
| P38-P0-07 | `ACCEPT` | reverse-edge BFS error; D07 flow adjacency |
| P38-P0-08 | `ACCEPT` | bare tools and no broker/proxy; D08 capsule |
| P38-P0-09 | `ACCEPT` | manifest self-reference; D09 typed pointer |
| P38-P0-10 | `ACCEPT` | executor owner absent; D10 authoring delivery |
| P38-P1-01 | `ACCEPT` | P32 has eleven paths; D11 fourteen-path boundary |
| P38-P1-02 | `ACCEPT` | private repo API 404; D12 identity receipt |
| P38-P1-03 | `ACCEPT` | legal fact not technical; D13 policy receipt |
| P38-P1-04 | `ACCEPT` | missing framing/bounds/hardlink rule; D14 paths |
| P38-P1-05 | `ACCEPT` | producer/candidate contradiction; D15 roles |
| P38-P1-06 | `ACCEPT` | unsigned stage called signed; D16 journal binding |
| P38-P1-07 | `ACCEPT` | resolved by final P35 artifact and digest above |
| P38-P1-08 | `ACCEPT` | unbounded stored closure; D07 bounded Merkle graph |

Evidence details:

- `git rev-parse --git-common-dir` resolves to `.git`; therefore linked
  `git worktree add` would write source metadata.
- Current renderer lines 8078-8136 give every task the same worktree cwd and
  infer environment types from names.
- Current renderer lines 8175-8360 emit generic proof roles and broad
  invalidation axes.
- Current renderer lines 5921-5924 and 6134-6137 still use ambient `gh`.
- Current renderer and transaction tests enumerate eleven outputs.
- Current validator derives `ROOT` from its own path, lacks staged `--root`,
  and owns a separate static authority list.
- P35 independently records the 118/236, 120/238 and stale 112/224 split.

## 3. Weighted corrected-design matrices

Scores are 1 through 5. Weights are correctness 30, security 20, machine
verification 20, bounded resources 10, maintainability 10, performance 5 and
implementation cost 5. Maximum is 500. The highest-scoring alternative is
selected in every row group.

| Decision | Alternative | C | S | V | B | M | P | Cost | Total |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| D01 | linked source worktree | 1 | 1 | 1 | 3 | 4 | 4 | 5 | 185 |
| D01 | copied checkout without object proof | 3 | 3 | 3 | 3 | 3 | 3 | 4 | 305 |
| D01 | read-only bundle/import plus commit-tree | 5 | 5 | 5 | 4 | 4 | 3 | 2 | 455 |
| D02 | future values in static plan | 1 | 2 | 1 | 3 | 3 | 5 | 5 | 200 |
| D02 | rerender plan after each task | 3 | 3 | 3 | 3 | 2 | 2 | 3 | 285 |
| D02 | plan plus attempt/result receipts | 5 | 5 | 5 | 4 | 4 | 4 | 3 | 465 |
| D03 | mechanically distinct wrappers | 2 | 2 | 2 | 4 | 1 | 3 | 1 | 210 |
| D03 | one generic proof engine | 2 | 2 | 2 | 4 | 4 | 5 | 5 | 270 |
| D03 | claim specs plus two engines and one seal | 5 | 5 | 5 | 4 | 4 | 4 | 3 | 465 |
| D04 | one execution-wide observed lease | 2 | 2 | 2 | 1 | 4 | 4 | 5 | 235 |
| D04 | periodic observation without enforcement | 2 | 2 | 3 | 2 | 3 | 3 | 4 | 245 |
| D04 | boot-bound enforceable round lease | 5 | 5 | 5 | 5 | 4 | 4 | 2 | 470 |
| D05 | retain non-GO publisher pending | 1 | 1 | 1 | 2 | 3 | 4 | 5 | 165 |
| D05 | fail the whole roadmap on non-GO | 3 | 3 | 3 | 4 | 3 | 4 | 4 | 320 |
| D05 | terminal publication-attempt lifecycle | 5 | 5 | 5 | 5 | 4 | 4 | 3 | 475 |
| D06 | ambient dispatch | 1 | 1 | 1 | 2 | 4 | 4 | 5 | 175 |
| D06 | identity tuple without bounds | 4 | 4 | 3 | 3 | 4 | 4 | 3 | 365 |
| D06 | exact principal, clock, window and polls | 5 | 5 | 5 | 5 | 4 | 4 | 3 | 475 |
| D07 | stored reverse-edge closure | 1 | 2 | 1 | 2 | 2 | 2 | 4 | 160 |
| D07 | invalidate every report | 4 | 4 | 3 | 5 | 2 | 1 | 4 | 355 |
| D07 | bounded flow adjacency and Merkle root | 5 | 5 | 5 | 5 | 4 | 4 | 2 | 470 |
| D08 | clearenv plus absolute executable | 2 | 2 | 2 | 3 | 4 | 4 | 4 | 250 |
| D08 | mutable general container image | 4 | 4 | 3 | 4 | 3 | 3 | 2 | 355 |
| D08 | hermetic capsule, FD broker and proxy | 5 | 5 | 5 | 5 | 4 | 3 | 2 | 465 |
| D09 | manifest hashes itself | 1 | 1 | 1 | 2 | 3 | 4 | 5 | 165 |
| D09 | omit pointer from registry | 3 | 3 | 3 | 4 | 4 | 4 | 4 | 330 |
| D09 | typed pointer-only exclusion | 5 | 5 | 5 | 5 | 5 | 4 | 3 | 485 |
| D10 | orchestration prose only | 1 | 1 | 1 | 2 | 3 | 4 | 5 | 165 |
| D10 | impossible meta-task before V1-000 | 3 | 3 | 4 | 3 | 2 | 3 | 2 | 305 |
| D10 | current authoring workflow delivery | 5 | 5 | 5 | 4 | 4 | 4 | 2 | 460 |

The ten selected designs form one contract. A partial combination is invalid.

## 4. D01 — Read-only bootstrap bundle, trust and deterministic Git state

### 4.1 Bootstrap trust root

Before `V1-000`, the roadmap-authoring workflow delivers
`BootstrapTrustBundleV1`. It is a static content authority, not a roadmap task
result. Its exact fields are:

```text
schema = tetra.v1.bootstrap-trust-bundle.v1
target = linux-x64
git_object_format = sha1
workflow_execution_kernel_sha256 = 64 lower-hex
tool_capsule_tree_sha256 = 64 lower-hex
bootstrap_runner = ExecutableBindingV1
bootstrap_validator = ExecutableBindingV1
proof_engine_a = ExecutableBindingV1
proof_engine_b = ExecutableBindingV1
seal_verifier = ExecutableBindingV1
schema_set_sha256 = 64 lower-hex
dynamic_dependency_set_sha256 = 64 lower-hex
toolchain_provenance_sha256 = 64 lower-hex
producer_receipt_sha256 = 64 lower-hex
```

Every executable binds its source tree, build recipe, exact bytes, interpreter
or loader, dynamic dependency closure and producer. The bootstrap refuses an
unlisted binary, library, interpreter, schema or configuration byte.

### 4.2 Source-zero-write capture

The controller opens the user repository read-only, records full source and
`.git` metadata roots, then runs the capsule Git with:

```text
GIT_OPTIONAL_LOCKS=0
GIT_CONFIG_NOSYSTEM=1
GIT_CONFIG_GLOBAL=/dev/null
GIT_TERMINAL_PROMPT=0
```

It produces outside the source root:

1. a Git bundle containing the exact bound HEAD and its reachable objects;
2. a separately framed protected-overlay archive and manifest;
3. a source provenance receipt binding tracked tree, dirty patch, untracked
   names, source `.git` metadata and bundle digest.

The bundle is verified, imported into a scheduler-owned bare repository, and
all integration/task worktrees are created only from that bare repository.
`git worktree add` is never invoked against the user repository. Source file
and `.git` roots are rehashed after import; any byte or metadata change fails.

### 4.3 Seven states and six edges

`BootstrapTransitionV2` has exactly seven states:

```text
UNINITIALIZED
SOURCE_CAPTURED
BUNDLE_VERIFIED
INTEGRATION_IMPORTED
BASELINE_VALIDATED
BASELINE_COMMITTED
TASK_MODE
```

Only the six adjacent edges are legal. Every transition receipt binds
`previous_state`, `previous_receipt_sha256`, state-specific inputs, result
digest and controller generation. A byte-identical replay returns the existing
receipt; a divergent replay is rejected.

### 4.4 Deterministic baseline commit

After applying only the protected overlay inside the imported repository, the
controller creates the tree and commit through capsule Git plumbing:

```text
git write-tree
git commit-tree <tree> -p <captured-head>
```

All Git configuration is command-scoped. Hooks, templates, signing and ambient
configuration are disabled. Exact commit inputs are:

```text
author_name = Tetra Roadmap Executor
author_email = roadmap-executor@tetra.invalid
committer_name = Tetra Roadmap Executor
committer_email = roadmap-executor@tetra.invalid
timestamp = parent_commit_timestamp + 1 second
timezone = +0000
message = "tetra v1 roadmap execution baseline\n\n"
          "Plan-Authority: <plan-authority-sha256>\n"
encoding = UTF-8
gpgsig = absent
```

The plan digest is static and does not include the future baseline commit, so
the commit object has no digest cycle. The resulting commit/tree IDs and a
SHA-256 content projection enter `ExecutionGenerationV1`.

### 4.5 Failure codes and negatives

Closed codes are `BOOTSTRAP_TRUST_BUNDLE_MISMATCH`,
`BOOTSTRAP_EXECUTABLE_UNTRUSTED`, `SOURCE_ROOT_WRITE`, `SOURCE_ROOT_DRIFT`,
`SOURCE_GIT_METADATA_DRIFT`, `GIT_BUNDLE_INVALID`, `GIT_IMPORT_MISMATCH`,
`PROTECTED_OVERLAY_MISMATCH`, `BOOTSTRAP_STATE_EDGE_INVALID`,
`BOOTSTRAP_RECEIPT_CHAIN_MISMATCH`, `COMMIT_TREE_INPUT_MISMATCH`,
`BASELINE_COMMIT_NONDETERMINISTIC` and `BOOTSTRAP_PROFILE_FORBIDDEN`.

Negatives create `.git/worktrees`, index/config locks, substitute Git author,
time, hook, template or config, omit one trust-bundle dependency, alter source
Git metadata without changing the worktree, skip/repeat a state and replay one
transition with different bytes. Every case rejects with zero source write.

## 5. D02 — Static plan authority versus execution receipts

### 5.1 Static `RoadmapPlanAuthorityV2`

The fourteen canonical renderer outputs form one logical static plan. Static
rows may contain only declarations available during roadmap authoring:

- task IDs, topology, producer task IDs and output ownership;
- path kind, scope, digest algorithm and resource bounds;
- command and executable plans;
- claim specifications and allowed predecessor-produced plugin plans;
- environment, confinement, scheduler and network policy IDs;
- decision, schema, ABI, threshold, corpus and golden source digests;
- capability type and exact runtime producer, never a future receipt value.

Static rows must not contain a future integration generation, task commit,
PRE/POST materialized digest, proof binary produced by a future task, evidence
root, CI run identity, capacity lease or external capability receipt.

The logical digest is:

```text
SHA256("tetra-roadmap-plan-authority-v2\0" ||
       ordered_non_pointer_authority_content_root32)
```

### 5.2 Runtime receipt types

`ExecutionGenerationV1` is created once after D01:

```text
schema, execution_generation_id
plan_authority_sha256
baseline_parent_git_oid, baseline_commit_git_oid
baseline_tree_sha256
bootstrap_trust_bundle_sha256
workflow_execution_kernel_sha256
controller_identity_sha256
created_boot_id, created_monotonic_ns
```

`TaskAttemptBindingV1` is created immediately before dispatch:

```text
schema, execution_generation_id, task_id, attempt_u32
plan_task_row_sha256
pre_snapshot_receipts
ancestor_result_receipts
resolved_executable_receipts
resolved_plugin_receipts
capacity_lease_sha256
capability_receipts
environment_instance_sha256
confinement_instance_sha256
dispatch_nonce
```

`TaskResultBindingV1` is created only after candidate process-tree death and
descriptor closure:

```text
schema, execution_generation_id, task_id, attempt_u32
attempt_binding_sha256
candidate_exit_receipt_sha256
post_snapshot_receipts
output_object_receipts
raw_evidence_root_sha256
engine_a_verdict_sha256
engine_b_verdict_sha256
seal_receipt_sha256
integration_commit_git_oid or null
terminal_status = DONE | FAILED | STALE
```

All runtime rows validate against the immutable plan. A producer task must be
in the declared ancestor set and its result generation must match the current
execution generation. POST receipts before process-tree death are invalid.

Runtime receipts live below:

```text
.workflow/tetra-v1-roadmap-execution/<execution-generation-id>/
```

They are execution evidence, not additional canonical renderer outputs. A new
runtime receipt never triggers rerendering of the static roadmap.

### 5.3 Failure codes and negatives

Closed codes are `PLAN_FUTURE_VALUE_FORBIDDEN`, `PLAN_RECEIPT_PLACEHOLDER`,
`EXECUTION_GENERATION_MISMATCH`, `ATTEMPT_PLAN_MISMATCH`,
`ATTEMPT_ANCESTOR_MISMATCH`, `ATTEMPT_CAPABILITY_MISMATCH`,
`RESULT_BEFORE_PROCESS_DEATH`, `RESULT_OUTPUT_SET_MISMATCH`,
`RESULT_RECEIPT_REUSE` and `CROSS_GENERATION_REUSE`.

Negatives place a future digest in a plan, accept a zero/placeholder receipt,
use a sibling/future producer, emit POST before process death, bind a lease from
another boot/round, or reuse a task result under another generation.

## 6. D03 — Bootstrap-safe task-specific proof

### 6.1 Declarative claim registry

`v1-roadmap-proof-modules.v1.json` becomes a static claim-specification
registry. It contains exactly 120 task entries, but no future task binary
digest. Each `TaskClaimPlanV1` contains:

```text
task_id, claim_ids
claim_spec_sha256
claim_spec_operations
static_input_ids
raw_object_schema_ids
threshold_ids, corpus_ids, golden_ids
optional_native_plugin = null or PluginPlanV1
failure_code_set
```

The closed declarative operation registry is:

```text
FILE_EXISTS, FILE_ABSENT, DIGEST_EQUALS, BYTES_EQUALS,
JSON_SCHEMA_VALID, JSON_POINTER_EQUALS, SET_EQUALS, ORDER_EQUALS,
DAG_ACYCLIC, COMMAND_RESULT_EQUALS, REGEX_MATCHES,
INTEGER_COMPARE, RATIO_COMPARE, MERKLE_ROOT_EQUALS,
MUTATION_CORPUS_ALL_REJECTED
```

Each operation has a versioned typed operand schema. There is no arbitrary
code, expression language, shell, plugin lookup or default-pass opcode.

### 6.2 Two engines and one seal

The bootstrap trust bundle contains:

- Engine A: statically linked Go implementation with its own parser and claim
  evaluator.
- Engine B: hermetic Python 3.14 `-I -S` implementation with an independent
  parser and evaluator.
- One statically linked, separately reviewed generic seal verifier that checks
  roots, verdict equality, receipt chains and invalidation keys but evaluates
  no product claim.

Engines A and B share only the versioned claim schema and the adversarial
mutation corpus. They share no task-claim implementation library. Both evaluate
the same raw objects independently and must emit byte-identical ordered claim
vectors. Distinct wrapper hashes are not evidence of independence.

`V1-000` uses declarative claims only, so it has no proof bootstrap cycle.
Every task can use declarative claims. A native plugin is legal only when
`PluginPlanV1` names an exact hard predecessor as producer, and the attempt
binds that predecessor's source/build/binary result receipt. Sibling, current
or future plugin producers are forbidden.

`V1-066A` owns the dedicated structured-concurrency validator plugin consumed
by `V1-066E`. `V1-085` may aggregate its result but is never its producer.

### 6.3 Failure codes and negatives

Closed codes are `CLAIM_PLAN_ABSENT`, `CLAIM_PLAN_DUPLICATE`,
`CLAIM_OPCODE_FORBIDDEN`, `CLAIM_INPUT_SET_MISMATCH`,
`PROOF_ENGINE_TRUST_MISMATCH`, `PROOF_ENGINE_PROVENANCE_ALIAS`,
`PROOF_VERDICT_DIVERGENCE`, `PROOF_DEFAULT_PASS_FORBIDDEN`,
`PLUGIN_PREDECESSOR_MISMATCH`, `PLUGIN_RECEIPT_MISMATCH`,
`PLUGIN_FUTURE_PRODUCER` and `SEAL_CLAIM_EVALUATION_FORBIDDEN`.

Negatives make V1-000 produce its own engine, wrap one unchecked predicate in
two binaries, share task-claim code, substitute V1-085 for V1-066E proof,
load a sibling/future plugin, omit raw input, drift threshold/corpus/golden,
introduce an unsupported opcode or let the seal verifier decide a claim.

## 7. D04 — Per-round, boot-bound, enforceable capacity leases

### 7.1 Static scheduler policy

`SchedulerPolicyV1` is static plan authority:

```text
max_running_tasks = 4
selection_order = [barrier, lane_rank, task_id]
cleanup_allowance_seconds = 600
capacity_dimensions = [rss_bytes, pids, fd_upper_bound, workspace_bytes]
resource_profiles = exact standard/campaign/external-publication rows
fd_accounting = PIDS_TIMES_PER_PROCESS_NOFILE
workspace_enforcement = PROJECT_QUOTA
memory_pid_enforcement = CGROUP_V2
```

There is no execution-wide mutable-capacity lease.

### 7.2 Round snapshot and lease

Before each scheduling round, the controller proves the prior round has no
live process, descendant, open broker/proxy descriptor, cgroup member or
unreleased quota reservation. It captures `CapacitySnapshotV1`:

```text
boot_id = exact Linux /proc/sys/kernel/random/boot_id
controller_identity_sha256
cgroup_v2_mount_identity
parent_cgroup_inode, parent_cgroup_generation
memory_max, memory_current
pids_max, pids_current
fs_file_max, fs_file_allocated
filesystem_device, project_quota_generation
quota_capacity_bytes, quota_reserved_bytes
capture_monotonic_ns
```

The scheduler derives available capacity from this snapshot and static policy,
sorts all READY tasks, scans the full list and tentatively packs up to four
nonconflicting tasks component-wise.

FD request is conservative and enforceable:

```text
task_fd_upper_bound = task_pids_limit * task_per_process_nofile
```

Each process receives `RLIMIT_NOFILE`; its cgroup receives the pids cap. The
sum of admitted upper bounds cannot exceed available global file-table slots.
Observation remains evidence only and is never called enforcement.

Workspace request reserves an exact project quota before dispatch. Expected
scheduler-owned worktree/stage allocation consumes that reservation and does
not invalidate the snapshot. External quota/free-space loss before reservation
causes the round to be recomputed.

After tentative packing, the controller issues `CapacityLeaseV1`:

```text
schema, round_u64, lease_nonce
boot_id, controller_identity_sha256
capacity_snapshot_sha256
selected_task_attempt_ids
reserved_vector
per_task_vectors
issued_monotonic_ns
expires_monotonic_ns = issued + max(selected wall_seconds) + 600 seconds
cgroup_child_ids, project_quota_ids
```

Dispatch occurs only after all cgroup, FD-upper-bound and quota reservations
are committed. Lease renewal always creates a new round and is forbidden while
any old process, descriptor or reservation survives.

### 7.3 Selection, failure and negatives

The scan skips a task that does not fit and may select a later fitting task.
Integration retains `(barrier,lane_rank,task_id)` order. If no independently
runnable task fits its minimum vector, the result is
`INSUFFICIENT_EXECUTION_CAPACITY`.

Other closed codes are `CAPACITY_SNAPSHOT_INVALID`, `BOOT_ID_MISMATCH`,
`CONTROLLER_IDENTITY_MISMATCH`, `CGROUP_GENERATION_MISMATCH`,
`QUOTA_GENERATION_MISMATCH`, `CAPACITY_LEASE_EXPIRED`,
`CAPACITY_VECTOR_OVERFLOW`, `CAPACITY_RESERVATION_RACE`,
`FD_UPPER_BOUND_EXCEEDED`, `OLD_ROUND_STILL_LIVE` and
`RESOURCE_LIMIT_EXCEEDED`.

Negatives reboot/substitute boot ID, alter cgroup/quota generation, create
expected workspace bytes after reservation, consume external space before
reservation, exceed the FD cap between observations, select a fifth task,
overflow vector arithmetic, and renew while old descendants/descriptors live.

## 8. D05 — Terminal A7 attempt lifecycle

### 8.1 Static templates and runtime instances

The editable graph directly contains 120 tasks and 238 hard edges.
`V1-135A/B` and `V1-144A/B` are static task templates. Each external
publication run instantiates them with one exact `publication_attempt_id`:

```text
SHA256(channel || intent_sha256 || intent_nonce || execution_generation_id)
```

An attempt cannot change intent, nonce or generation.

`PublicationAttemptV1` states are:

```text
PREPARED
WAITING_EXTERNAL_GATE
GO_AUTHORIZED
WAITING_EXTERNAL_CAPABILITIES
PUBLISHING
TERMINAL_PUBLISHED
TERMINAL_NOT_AUTHORIZED
TERMINAL_FAILED_PARTIAL
```

Legal transitions are:

```text
PREPARED -> WAITING_EXTERNAL_GATE
WAITING_EXTERNAL_GATE -> GO_AUTHORIZED
WAITING_EXTERNAL_GATE -> TERMINAL_NOT_AUTHORIZED
GO_AUTHORIZED -> WAITING_EXTERNAL_CAPABILITIES
WAITING_EXTERNAL_CAPABILITIES -> PUBLISHING
PUBLISHING -> TERMINAL_PUBLISHED
PUBLISHING -> TERMINAL_FAILED_PARTIAL
```

No platform event leaves the observer in `WAITING_EXTERNAL_GATE` and emits no
terminal outcome record. An authenticated GO creates the GO record and opens
the publisher for the same attempt. Authenticated NO_GO, or a fail-closed
UNDECIDED classification caused by timeout/conflict/policy drift, creates the
corresponding terminal record and moves to `TERMINAL_NOT_AUTHORIZED`.

Terminal non-GO removes that attempt's B instance from the pending set, emits
`PUBLICATION_NOT_AUTHORIZED_ZERO_MUTATION`, and ends the channel attempt
cleanly. It is neither roadmap deadlock nor task DONE. A retry creates fresh A/B
instances with a new intent/nonce and cannot consume prior attempt evidence.

The scheduler exempts only waits with a legal future transition from deadlock.
Terminal attempts are absent from the incomplete-task set.

### 8.2 Failure codes and negatives

Closed codes are `PUBLICATION_ATTEMPT_ID_MISMATCH`, `A7_EVENT_ABSENT`,
`A7_OUTCOME_AMBIGUOUS`, `A7_STALE_ATTEMPT`, `A7_OUTCOME_DUPLICATE`,
`A7_GO_REQUIRED`, `A7_TERMINAL_REOPEN_FORBIDDEN`,
`PUBLICATION_NOT_AUTHORIZED_ZERO_MUTATION`,
`PRE_GO_CREDENTIAL_EXPOSURE` and `EXTERNAL_MUTATION_BEFORE_GO`.

Negatives retain a terminal non-GO publisher as pending, apply a new nonce to
an old instance, reuse old GO, serialize event absence as an observation,
classify a closed non-GO attempt as deadlock or expose credentials before GO.

## 9. D06 — Principal-bound and time-bounded GitHub dispatch

### 9.1 Static plan and attempt values

Static `GitHubDispatcherPlanV1` names the expected repository pin, workflow
paths, ref policy, capability producers and bounds. Runtime
`GitHubDispatcherIdentityV2` resolves exact values in the publisher attempt.

```text
schema = tetra.v1.github-dispatcher-identity.v2
repository_identity_receipt_sha256
repository_id, repository_owner_id, repository_full_name
workflow_id, workflow_path, workflow_ref
workflow_head_sha, workflow_git_object_id, workflow_bytes_sha256
reusable_workflow_path, reusable_workflow_git_object_id
reusable_workflow_bytes_sha256
event = workflow_dispatch
intent_sha256, intent_nonce, publication_attempt_id
dispatcher_principal = {
  kind = GITHUB_APP_INSTALLATION | GITHUB_USER,
  numeric_actor_id,
  app_id_or_zero,
  installation_id_or_zero,
  capability_receipt_sha256
}
dispatch_utc_start
dispatch_utc_deadline = dispatch_utc_start + 600 seconds
clock_calibration_receipt_sha256
max_poll_requests = 24
poll_backoff_schedule_id = EXP24_600S_V1
max_response_bytes = 1048576
max_total_response_bytes = 25165824
```

`EXP24_600S_V1` schedules GET requests at these exact seconds from start:

```text
[0, 1, 3, 7, 15, 31, 61, 91, 121, 151, 181, 211,
 241, 271, 301, 331, 361, 391, 421, 451, 481, 511, 541, 571]
```

Clock calibration is at most 60 seconds old and proves UTC/monotonic mapping
with at most five seconds skew. `Retry-After` may delay one scheduled GET only
within the 600-second deadline; it cannot add a request. The dispatch POST is
never automatically retried because its response does not provide an
idempotent run ID. Ambiguity is a terminal dispatch failure.

The versioned dispatcher filters runs by exact numeric repository/workflow,
principal, event, head SHA, intent-bound run name and window. Exactly one run
is required. It binds `run_id`, `run_attempt=1`, actor, App/installation,
workflow bytes and platform context. Protected workflow and preflight tool
independently compare the same tuple before credential activation.

The plan-time publication tool is produced by `V1-115`; `V1-134` and
`V1-143` consume it for preflight, and A7 publishers consume its bound result.
It is not a prerequisite of `V1-000`.

### 9.2 Failure codes and negatives

Closed codes are `DISPATCH_PRINCIPAL_MISMATCH`, `DISPATCH_APP_MISMATCH`,
`DISPATCH_INSTALLATION_MISMATCH`, `DISPATCH_CLOCK_RECEIPT_INVALID`,
`DISPATCH_WINDOW_EXPIRED`, `DISPATCH_POLL_LIMIT`,
`DISPATCH_RESPONSE_LIMIT`, `DISPATCH_RATE_LIMIT_DEADLINE`,
`DISPATCH_POST_RETRY_FORBIDDEN`, `DISPATCH_RUN_NOT_FOUND`,
`DISPATCH_RUN_AMBIGUOUS`, `WORKFLOW_IDENTITY_MISMATCH` and
`AMBIENT_DISPATCH_FORBIDDEN`.

Negatives use the wrong actor/App/installation, stale clock receipt, one poll
beyond 24, response beyond one MiB, aggregate beyond 24 MiB, `Retry-After`
past deadline, repeated POST, duplicate run, ref/head/intent drift and ambient
repository or Git state.

## 10. D07 — Correctly directed bounded invalidation graph

### 10.1 Edge direction and generation union

The canonical graph stores data-flow adjacency, never a precomputed transitive
closure. An edge is always:

```text
changed input, authority, receipt or evidence -> direct consumer
```

Invalidation starts at the changed node and follows outgoing edges. Task hard
edges use the same producer-to-consumer direction. Traversing inverse edges
would find producers and is forbidden.

Every `InvalidationInputV2` carries one framed `GenerationRefV1`:

```text
tag 0x00 INTERNAL_GENERATION = tag || u64be(integration_generation)
tag 0x01 EXTERNAL_RECEIPT =
  tag || u16be(receipt_id_len) || receipt_id_utf8 || receipt_sha256
```

Receipt IDs are ASCII, 1 through 256 bytes. An internal generation cannot
carry a receipt ID or digest. An external receipt cannot carry a numeric
integration generation. Untagged or mixed values fail before allocation.

`FlowNodeKindV1` has these exact numeric values:

```text
0 STATIC_INPUT       1 PLAN_TASK          2 TASK_RESULT
3 RAW_EVIDENCE       4 DOMAIN_VERDICT     5 EVIDENCE_SEAL
6 CONTENT_AUTHORITY  7 EXTERNAL_RECEIPT   8 GENERATION_POINTER
9 VALIDATION_REPORT  10 PUBLICATION_ATTEMPT
```

`FlowEdgeKindV1` has these exact numeric values:

```text
0 DATA_READ             1 SCHEMA_READ
2 DECISION_READ         3 TOOL_READ
4 ANCESTOR_RESULT_READ  5 RAW_TO_VERDICT
6 VERDICT_TO_SEAL       7 SEAL_TO_RESULT
8 AUTHORITY_TO_POINTER  9 RECEIPT_TO_ATTEMPT
10 RESULT_TO_REPORT     11 RESULT_TO_DESCENDANT
```

No name inference may choose either enum.

### 10.2 Canonical adjacency and limits

`InvalidationGraphV2` contains the plan digest, ordered nodes, ordered direct
edges, stable topological order and adjacency Merkle root. Nodes sort by their
framed key. Edges sort by `(source_key, edge_kind_u8, target_key)`. Duplicate
nodes and edges fail.

All variable fields use a big-endian length prefix. Before allocating, both
independent validators enforce:

```text
node_count <= 16384
direct_edge_count <= 65536
out_degree_per_node <= 512
direct_inputs_per_task <= 4096
node_key_bytes <= 256
receipt_id_bytes <= 256
serialized_graph_bytes <= 16777216
one_traversal_node_visits <= 16384
one_traversal_edge_visits <= 65536
serialized_staleness_record_bytes <= 16777216
```

The graph stores no closure row. One adjacency leaf is:

```text
u32be(node_key_len) || node_key || u32be(out_degree) ||
for each outgoing edge:
  edge_kind_u8 || u32be(target_key_len) || target_key
```

Its hash is `SHA256(0x00 || leaf_bytes)`. Internal Merkle nodes are
`SHA256(0x01 || left32 || right32)`. The tree follows RFC 6962 splitting at
the largest power of two below the current leaf count. The empty root is
`SHA256(0x00)`. This fixes odd-leaf and empty-graph behavior.

### 10.3 Set equality, staleness and lifecycle

The renderer derives each direct edge from the exact task input set. Engine A
and Engine B independently rederive the adjacency from task I/O, proof plans,
authority registry and predecessor rows. They compare node set, edge set,
topological order and Merkle root.

At runtime, a changed node seeds a deterministic queue ordered by node key.
The validator follows outgoing edges once, records the visited set, and marks
all reached results, reports, seals and publication attempts stale. It then
recomputes the same set with the second engine. A stale ancestor cannot have a
fresh descendant.

`StalenessRecordV2` binds old and new tagged generations, old and new digests,
changed node, visited node set, visited edge count, graph root, plan digest,
execution generation and reason code. Former evidence remains immutable and
visibly superseded. Reuse requires byte-equal direct input keys, graph root and
ancestor result roots.

Graph, proof-plan, task-I/O, runtime ABI, tool capsule, kernel, schema,
threshold, corpus, golden, capability or authority change flows to every
consumer. A downstream report never invalidates its producer merely because
it consumes that producer.

### 10.4 Failure codes and negatives

Closed codes are `INVALIDATION_NODE_SET_MISMATCH`,
`INVALIDATION_EDGE_SET_MISMATCH`, `INVALIDATION_EDGE_DIRECTION`,
`INVALIDATION_ENUM_INVALID`, `INVALIDATION_GENERATION_TAG_INVALID`,
`INVALIDATION_GRAPH_LIMIT`, `INVALIDATION_MERKLE_MISMATCH`,
`INVALIDATION_CYCLE`, `INVALIDATION_TRAVERSAL_DIVERGENCE`,
`STALE_DESCENDANT_FRESH`, `STALE_EVIDENCE_REUSE` and
`SUPERSESSION_RECORD_MISSING`.

Negatives reverse one edge, omit/add an edge, use an untagged generation,
exceed each bound by one, allocate before checking a count, change an ABI and
retain its report, change a report and invalidate an unrelated producer,
reorder adjacency, collide an ID by concatenation, introduce a cycle, or
materialize an unbounded closure.

## 11. D08 — Hermetic tool capsule, descriptor broker and policy proxy

### 11.1 Executable and capsule binding

Every command names `ExecutableBindingV1`; a bare executable name is invalid.
The binding is:

```text
executable_id, target_os, target_arch
object_sha256, source_tree_sha256, build_recipe_sha256
format = ELF_STATIC | ELF_DYNAMIC | INTERPRETER
interpreter_or_loader_id = null or exact capsule object ID
dependency_object_ids = sorted complete transitive closure
subprocess_executable_ids = sorted closed set
configuration_object_ids = sorted closed set
ca_bundle_object_id = exact capsule object ID
capsule_tree_sha256, producer_receipt_sha256
```

`ToolCapsuleV1` contains every executable, interpreter, ELF loader, shared
library, locale, timezone file, CA root, module cache and subprocess byte. ELF
dependency scanning and a denied-object mutation corpus are part of capsule
production. A dynamic executable may load only an absolute object inside the
read-only capsule mount.

The runner opens the bound executable without following a symlink and uses
`execveat(fd, "", argv, envp, AT_EMPTY_PATH)`. Script files are never executed
through a kernel shebang; their declared interpreter is executed by descriptor
with the script descriptor exposed through `/proc/self/fd`. PATH is not an
execution authority.

### 11.2 Exact environment and filesystem

The runner calls `clearenv` and builds one sorted environment. Candidate
values cannot override these reserved keys:

```text
PATH=/capsule/bin
HOME=/task/home
TMPDIR=/task/tmp
XDG_CACHE_HOME=/task-cache/xdg
GOCACHE=/task-cache/go-build
GOMODCACHE=/capsule/go/pkg/mod
GOENV=off
GOTOOLCHAIN=local
GOPROXY=off
GOSUMDB=off
LANG=C.UTF-8
LC_ALL=C.UTF-8
TZ=UTC
TZDIR=/capsule/share/zoneinfo
SSL_CERT_FILE=/capsule/ca/ca-bundle.pem
GIT_CONFIG_NOSYSTEM=1
GIT_CONFIG_GLOBAL=/dev/null
GIT_OPTIONAL_LOCKS=0
GIT_TERMINAL_PROMPT=0
PYTHONHASHSEED=0
PYTHONDONTWRITEBYTECODE=1
PYTHONNOUSERSITE=1
PYTHONUTF8=1
PYTHONSAFEPATH=1
SOURCE_DATE_EPOCH=<bound baseline epoch>
```

Go caches are fresh per attempt and backed by persistent executor-owned
storage under `${XDG_CACHE_HOME:-$HOME/.cache}/tetra-language/`, never tmpfs
and never the repository. The cache is not shared between attempts. After the
evidence run the exact cache path is cleaned with `go clean -cache` and the
cleanup receipt is bound to the attempt.

Additional variables must be declared typed `TETRA_*` rows in the task plan.
Proxy variables, loader variables, language package paths and credential
variables are forbidden. The mount namespace exposes only the capsule,
declared read-only input snapshots, one candidate-output root, empty HOME and
TMPDIR, the task cache and fixed virtual kernel paths. Host root, source root,
raw evidence, verdict and seal roots are absent.

### 11.3 Secret and network channels

Secret bytes are never an environment value, argv value, filesystem path or
candidate-readable descriptor. A secret-capable task receives two
generation-bound `SOCK_SEQPACKET` channels:

```text
FD 3 = TETRA_CAP_BROKER_FD
FD 4 = TETRA_POLICY_PROXY_FD
```

FD 3 exposes a closed operation API such as `SIGN_DIGEST` or
`AUTHORIZE_REQUEST`; it never returns key or token material. The broker keeps
credential material in its own process through a non-dumpable locked buffer
or sealed memfd. FD 4 accepts typed HTTP operations and returns bounded typed
responses. Non-secret tasks receive neither descriptor. Reserved descriptors
count against the enforceable FD bound.

The candidate has no network interface. Only the policy proxy can egress. Its
attempt policy fixes TLS verification, CA digest, minimum TLS 1.2, SNI, host,
port, method, normalized path template, repository/object numeric IDs, request
body schema, redirect rule, request count, response bytes and total bytes.
Redirects default to forbidden; an allowed redirect must remain in the same
exact policy tuple and consumes another request.

Each request carries execution generation, task attempt, publication attempt,
intent nonce and monotonically increasing sequence. The proxy rejects replay,
cross-attempt use and semantic mismatch before contacting the network. After
candidate process-tree death, the supervisor closes both channels, revokes the
capability at the broker and waits for broker/proxy descriptor closure before
issuing a result.

### 11.4 Confinement and failure behavior

The runner owns user, mount, PID and network namespaces, cgroup v2,
`no_new_privs`, empty ambient capabilities, seccomp, project quota and
descriptor tables. `openat2` uses `RESOLVE_BENEATH | RESOLVE_NO_MAGICLINKS |
RESOLVE_NO_SYMLINKS`. If any required primitive is absent, dispatch fails; no
weaker profile is selected.

Closed codes are `TOOL_CAPSULE_MISMATCH`, `EXECUTABLE_BINDING_MISMATCH`,
`EXECUTABLE_AMBIENT_LOOKUP`, `DYNAMIC_DEPENDENCY_UNDECLARED`,
`SUBPROCESS_UNDECLARED`, `CONFIGURATION_UNDECLARED`,
`RESERVED_ENV_OVERRIDE`, `ENV_UNDECLARED`, `CACHE_ROOT_INVALID`,
`CONFINEMENT_UNAVAILABLE`, `SECRET_MATERIAL_EXPOSED`,
`CAPABILITY_CHANNEL_STALE`, `CAPABILITY_REVOKE_FAILED`,
`NETWORK_DIRECT_FORBIDDEN`, `PROXY_POLICY_MISMATCH`,
`PROXY_REDIRECT_FORBIDDEN`, `PROXY_REQUEST_LIMIT` and
`PROXY_RESPONSE_LIMIT`.

Negatives use ambient PATH, host loader/library/interpreter/configuration,
`LD_PRELOAD`, user site packages, inherited HOME, repository-local cache,
tmpfs Go cache, undeclared subprocess, raw token in env/argv/file, stale FD 3,
direct socket, allowed host with forbidden path/method/object, redirect escape,
response overflow, post-death broker descriptor or a silently weakened
namespace.

## 12. D09 — Typed authority registry and non-self-referential pointer

### 12.1 Two authority classes

Both renderer and validator bootstrap only this locator:

```text
docs/contracts/release/v1-roadmap-authority-registry.v1.json
```

`AuthorityRegistryV2` contains every authoritative path and exactly two
classes:

```text
CONTENT_AUTHORITY
GENERATION_POINTER
```

Every entry has path, file/tree kind, class, schema ID, producer, required-by
IDs, digest rule and derivation rule IDs. The registry contains exactly one
`GENERATION_POINTER`:

```text
docs/contracts/release/v1-authority-manifest.v1.json
```

That entry alone has `excluded_from_manifest_content_rows=true`. The registry
itself is `CONTENT_AUTHORITY`, is included in manifest rows and never contains
the future pointer digest. All other exclusions are schema-invalid.

The validator derives the required authority set from graph, task I/O,
evidence, proof plans, invalidation graph, capabilities, coverage, decisions,
architecture/ABI preimages, renderer inputs and generated outputs. Declared
and derived sets must be equal.

### 12.2 Pointer construction

`AuthorityManifestV2` is the generation pointer. Its canonical RFC 8785 bytes
contain:

```text
schema, plan_generation_u64, captured_git_head
authority_registry_sha256
content_rows = sorted {
  path, kind, schema_id, bytes_u64, digest_rule, sha256
}
content_row_count, content_merkle_root_sha256
renderer_source_inventory_sha256
plan_authority_sha256
```

Content rows contain every `CONTENT_AUTHORITY` and omit the one pointer. The
manifest digest is computed after all content rows validate. It is not an
input to its own bytes.

The pointer digest is separately bound by the durable P32 transaction journal,
`StagedValidationContextV2`, staged validation report and final
`ExecutionAuthorityV1`. Consumers read the pointer, verify its journal-close
receipt and then verify every content row before consuming any authority.

Validation order is fixed:

1. validate registry schema without using the pointer;
2. derive and compare the complete registry entry set;
3. hash every non-pointer authority from the private validation root;
4. construct expected pointer bytes and compare the staged pointer;
5. bind its digest into context, report and prepared journal envelope;
6. publish all content authorities and publish the pointer last;
7. reread pointer plus all rows and emit `ExecutionAuthorityV1`.

### 12.3 Failure codes and negatives

Closed codes are `AUTHORITY_CLASS_INVALID`, `AUTHORITY_POINTER_COUNT`,
`AUTHORITY_POINTER_PATH_MISMATCH`, `AUTHORITY_POINTER_SELF_REFERENCE`,
`AUTHORITY_EXCLUSION_FORBIDDEN`, `AUTHORITY_REQUIRED_SET_MISMATCH`,
`AUTHORITY_CONTENT_ROW_MISMATCH`, `AUTHORITY_POINTER_DIGEST_MISMATCH`,
`AUTHORITY_POINTER_EARLY_PUBLICATION`, `AUTHORITY_RECOVERY_STALE_ROW` and
`EXECUTION_AUTHORITY_MISMATCH`.

Negatives insert the pointer in its own rows, exclude a second path, omit the
registry row, let the registry contain the future pointer digest, publish the
pointer first, bind a context to a different pointer, retain one stale content
row after recovery, or consume a content row before pointer verification.

## 13. D10 — Explicit workflow execution-kernel owner and boundary

### 13.1 Ownership decision

The selected owner is `ROADMAP_AUTHORING_WORKFLOW`. The execution kernel is a
current workflow deliverable required before the roadmap can be labelled
autonomously executable. It is not a Tetra product task, does not count toward
120 tasks or 238 hard edges, and cannot satisfy any product acceptance row.

The exact versioned implementation paths are:

```text
tools/cmd/v1-roadmap-exec/
tools/internal/v1roadmapexec/
tools/roadmapexec/engine-b/
tools/roadmapexec/capsule/
tools/scriptstest/release_v10/roadmap_execution_kernel_test.py
docs/contracts/release/v1-roadmap-execution-kernel.v1.schema.json
docs/contracts/release/v1-roadmap-bootstrap-trust-bundle.v1.schema.json
docs/contracts/release/v1-roadmap-execution-receipts.v1.schema.json
```

Versioned generated verification lives at:

```text
.workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/
```

Its required immutable files are `bootstrap-trust-bundle.v1.json`,
`tool-capsule.v1.json`, `mutation-corpus.v1.json`, `verification-report.v1.json`
and `source-digest-ledger.v1.json`.

The Go controller owns D01 state transitions, scheduling, confinement,
candidate lifecycle, raw capture, receipts, invalidation, integration and
recovery. Engine A is a separately built Go claim evaluator. Engine B is the
independent hermetic Python evaluator. The seal verifier, secret broker and
policy proxy have distinct executable identities and least-privilege profiles.

### 13.2 Current-workflow delivery order

The authoring workflow executes these exact packets before autonomous handoff:

```text
WK-EXE-01 schemas and canonical encodings
WK-EXE-02 controller, runner, scheduler and recovery
WK-EXE-03 independent engines and generic seal verifier
WK-EXE-04 descriptor broker and semantic policy proxy
WK-EXE-05 adversarial mutation, crash and isolation suites
WK-EXE-06 capsule build, provenance, trust bundle and final verification
```

Each packet has the previous packet as a hard predecessor. WK-EXE-03 may
develop its two engines in parallel after WK-EXE-01, but WK-EXE-04 and
WK-EXE-05 consume the integrated WK-EXE-02 interface. WK-EXE-06 is the sole
freeze point. No roadmap task starts before its trust-bundle digest is in the
static plan authority.

Any kernel, schema, capsule, claim-engine, broker, proxy, mutation-corpus or
trust-bundle byte change invalidates the plan and all runtime evidence. Kernel
upgrades create a new plan generation; in-place receipt compatibility is
forbidden.

### 13.3 Product/release boundary

`tools/cmd/dispatch-v1-publication/` is different. It is the planned Tetra
release tool produced by `V1-115`, consumed by `V1-134` and `V1-143`, and then
used by A7 publishers. The workflow kernel may transport its bound invocation
but may not implement its repository-specific domain verdict.

The current-workflow kernel does not implement Memory, Actor, Surface,
compiler, security, target, packaging or release product work. Planned tasks
remain responsible for those outputs. Conversely, no planned task may invent
runner, scheduling, receipt, proof or isolation semantics.

### 13.4 Delivery gate and failures

The delivery gate requires:

- exact source/build/capsule digests and reproducible rebuild equality;
- D01 through D16 schemas and both independent engine verdicts;
- all negative corpora and P32 crash checkpoints passing;
- source-root zero-write proof, process-tree cleanup and broker revocation;
- a fresh final review by two non-author agents and one red-team agent.

Closed codes are `EXECUTION_KERNEL_ABSENT`, `EXECUTION_KERNEL_UNVERSIONED`,
`EXECUTION_KERNEL_TRUST_MISMATCH`, `EXECUTION_KERNEL_PLAN_STALE`,
`EXECUTION_KERNEL_SCOPE_SUBSTITUTION`, `EXECUTION_KERNEL_TEST_GAP` and
`PUBLICATION_DISPATCHER_PREDECESSOR_MISMATCH`.

Negatives start V1-000 without the trust bundle, implement behavior only in
prose, mutate the kernel without rerendering, count kernel delivery as product
scope, use the publication dispatcher before V1-115, share claim code between
engines, or omit an adversarial test class.

## 14. Weighted matrices for the P1 corrections

The weights and 1-through-5 scale are identical to section 3.

| Decision | Alternative | C | S | V | B | M | P | Cost | Total |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| D11 | retain eleven outputs | 1 | 1 | 1 | 4 | 4 | 5 | 5 | 200 |
| D11 | separate side transaction | 3 | 3 | 3 | 4 | 2 | 3 | 3 | 300 |
| D11 | one fourteen-output transaction | 5 | 5 | 5 | 4 | 4 | 3 | 2 | 455 |
| D12 | repository-authored numeric pin only | 1 | 1 | 2 | 5 | 4 | 5 | 5 | 230 |
| D12 | one unauthenticated endpoint | 3 | 2 | 3 | 4 | 3 | 4 | 4 | 300 |
| D12 | fresh authenticated dual lookup | 5 | 5 | 5 | 4 | 4 | 3 | 3 | 460 |
| D13 | machine chooses legal `NONE` | 1 | 1 | 2 | 5 | 4 | 5 | 5 | 230 |
| D13 | legal token for every attempt | 5 | 5 | 5 | 4 | 3 | 2 | 2 | 440 |
| D13 | authorized policy receipt union | 5 | 5 | 5 | 4 | 4 | 4 | 3 | 465 |
| D14 | unframed and unbounded snapshots | 1 | 1 | 1 | 1 | 4 | 5 | 5 | 170 |
| D14 | reject all hardlinks with low caps | 4 | 5 | 4 | 5 | 3 | 2 | 2 | 400 |
| D14 | framed bounded containment proof | 5 | 5 | 5 | 5 | 4 | 4 | 3 | 475 |
| D15 | candidate is evidence producer | 1 | 1 | 1 | 3 | 4 | 5 | 5 | 190 |
| D15 | trusted producer also decides | 3 | 4 | 3 | 4 | 3 | 3 | 3 | 330 |
| D15 | capture, two engines and seal split | 5 | 5 | 5 | 4 | 4 | 4 | 3 | 465 |
| D16 | label a hash as signed | 1 | 1 | 1 | 5 | 4 | 5 | 5 | 210 |
| D16 | introduce an unnecessary signing key | 4 | 4 | 4 | 4 | 2 | 3 | 1 | 360 |
| D16 | content-addressed journal binding | 5 | 5 | 5 | 5 | 5 | 4 | 4 | 490 |

The selected rows are the highest score in each decision group. They are
mandatory corrections, not optional refinements.

## 15. D11 — Fourteen-output transaction and complete validation root

### 15.1 Ordered output set

P32's eleven-output proof is preserved as historical evidence, then expanded.
The corrected pointer-last transaction owns these fourteen paths in order:

```text
01 docs/contracts/release/v1-roadmap-authority-registry.v1.json
02 docs/contracts/release/v1-roadmap-proof-modules.v1.json
03 docs/contracts/release/v1-roadmap-invalidation-dag.v1.json
04 docs/contracts/release/v1-external-capabilities.v1.json
05 docs/contracts/release/v1-roadmap-task-graph.v1.json
06 .workflow/tetra-v1-roadmap-ultra-rearchitecture/task-io.json
07 docs/contracts/release/v1-roadmap-task-io.v1.json
08 docs/contracts/release/v1-roadmap-evidence-contracts.v1.json
09 .workflow/tetra-v1-roadmap-ultra-rearchitecture/coverage-map.json
10 docs/contracts/release/v1-roadmap-coverage.v2.json
11 .workflow/tetra-v1-roadmap-ultra-rearchitecture/coverage-matrix.md
12 .workflow/tetra-v1-roadmap-ultra-rearchitecture/dependency-dag.md
13 docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md
14 docs/contracts/release/v1-authority-manifest.v1.json
```

The journal, recovery inventory, lock scope, stage inventory, owner marker,
backup inventory, output-only stage hook and final digest set use exactly this
ordered list. Path 14 is always replaced last.

The deterministic fault suite expands from 36 to 45 exception checkpoints:

```text
14 stage + 1 prepared journal + 14 pre-publish +
2 pointer-adjacent + 14 post-replace = 45
```

Real pre-commit subprocess deaths expand from 23 to 29:

```text
14 stage + 1 prepared journal + 14 pre-publish = 29
```

The real death immediately after pointer replacement remains a separate case.
All old/new/partial/source-drift recovery states are rerun over fourteen paths.

### 15.2 Output-only stage and sibling validation root

The P32 publication stage remains output-only. The renderer creates one
owner-only sibling transaction directory with disjoint children:

```text
stage/       fourteen staged outputs only
validation/  logical registry-required repository view
control/     owner marker, context, journal envelope and report
backup/      verified old canonical-output backups
```

The validation tree is built from the captured immutable input inventory. Each
input is copied to a new inode, fsynced and rehashed; no live-root hardlink,
symlink, reflink with writable sharing or ambient fallback is allowed. Each
staged output is copied into its canonical logical path in `validation/` and
must equal its `stage/` digest before and after validation.

The registry determines the complete logical file set. Control files are
outside that logical root and cannot satisfy authority completeness. The
validator receives open descriptors for the validation root, context and
report. Its capsule executable is not loaded from either live or staged root.

### 15.3 Complete staged validation

The capsule validator supports only this authoritative shape:

```text
validate-v1-roadmap --root-fd <fd> --context-fd <fd> --report-fd <fd> --all
```

Path-valued developer diagnostics are a separate non-authoritative mode and
cannot emit a valid stage report. The authoritative validator performs:

1. owner, device, inode, mode and transaction binding;
2. context and journal-core binding;
3. descriptor-relative no-follow hash of every validation-root byte;
4. authority-registry derived-set equality;
5. all JSON schemas and cross-document digests;
6. graph 120, hard edges 238, conditional edges 3, cycles 0;
7. task-I/O, proof, invalidation, capability and coverage equality;
8. decision, ABI, architecture, threshold, corpus and golden bindings;
9. roadmap projection, legacy replay and negative fixtures;
10. second complete byte inventory and a content-addressed report.

The renderer then revalidates every input snapshot and every staged output,
prepares backups, executes the 45-checkpoint transaction and revalidates the
new generation before journal removal.

### 15.4 Failure codes and negatives

Closed codes are `TRANSACTION_OUTPUT_SET_MISMATCH`,
`TRANSACTION_POINTER_ORDER`, `TRANSACTION_CHECKPOINT_SET_MISMATCH`,
`VALIDATION_ROOT_OWNER_MISMATCH`, `VALIDATION_ROOT_INPUT_SET_MISMATCH`,
`VALIDATION_ROOT_OUTPUT_MISMATCH`, `VALIDATION_ROOT_ALIAS_FORBIDDEN`,
`VALIDATOR_AMBIENT_READ`, `VALIDATION_REPORT_ROOT_MISMATCH`,
`TRANSACTION_RECOVERY_PARTIAL` and `TRANSACTION_SOURCE_DRIFT`.

Negatives omit/swap/add one output, publish path 14 early, kill at every one of
45 checkpoints, hardlink one validation input to live state, mutate a copied
input or staged output, read from cwd, validate only the output stage, reuse a
report for another root, race two writers or recover all-new bytes after
source drift.

## 16. D12 — Fresh authenticated repository-identity receipt

### 16.1 Static pin versus current proof

The following values remain expected static pins, not claims of current
external verification:

```text
expected_repository_id = 1128440217
expected_owner_id = 129595369
expected_full_name = BoSuY0/Tetra_Language
```

Before `V1-134` or `V1-143` can make a publication intent eligible for A7, the
policy proxy performs two authenticated read-only GitHub API operations:

```text
GET /repos/BoSuY0/Tetra_Language
GET /repositories/1128440217
```

Both responses must describe the same numeric repository, owner, node ID, full
name, visibility and default branch. Authentication uses the exact read-only
App installation or user capability already bound to the publication attempt.
An unauthenticated 404 is not identity evidence.

### 16.2 Receipt schema and freshness

`RepositoryIdentityReceiptV1` is:

```text
schema, publication_attempt_id, execution_generation_id
expected_repository_id, expected_owner_id, expected_full_name
observed_repository_id, observed_owner_id, observed_owner_login
observed_repository_node_id, observed_full_name
visibility = PUBLIC | PRIVATE | INTERNAL
archived, disabled, default_branch
default_branch_ref_sha
request_principal, app_id, installation_id
first_request_path, second_request_path
first_status = 200, second_status = 200
first_response_sha256, second_response_sha256
response_pair_merkle_root_sha256
tls_policy_sha256, ca_bundle_sha256
issued_utc, issued_monotonic_ns, boot_id
expires_monotonic_ns = issued_monotonic_ns + 600 seconds
clock_calibration_receipt_sha256
comparison_result = MATCH
```

Raw response bodies are retained as bounded raw evidence. Each body is at most
one MiB, both requests count against the D06 request budget, and the receipt is
fresh only on the same boot and controller. It must remain unexpired when A7
observer eligibility is evaluated and again when the publisher activates
credentials.

Mismatch fails closed without modifying any expected pin. A repository move,
rename, owner transfer, visibility change, default-branch change or archived
state requires a new technical plan generation and a fresh receipt; it is not
accepted by learning from the response.

### 16.3 Failure codes and negatives

Closed codes are `REPOSITORY_IDENTITY_RECEIPT_MISSING`,
`REPOSITORY_IDENTITY_UNAUTHENTICATED`, `REPOSITORY_IDENTITY_STALE`,
`REPOSITORY_IDENTITY_DUAL_LOOKUP_MISMATCH`,
`REPOSITORY_IDENTITY_PIN_MISMATCH`, `REPOSITORY_OWNER_MISMATCH`,
`REPOSITORY_VISIBILITY_MISMATCH`, `REPOSITORY_DEFAULT_BRANCH_MISMATCH`,
`REPOSITORY_ARCHIVED` and `REPOSITORY_IDENTITY_AUTO_PIN_FORBIDDEN`.

Negatives use an unauthenticated 404, only one endpoint, a stale receipt,
wrong owner/repository/node ID, renamed repository, changed visibility/default
branch, response overflow, another principal, another attempt or automatic pin
replacement.

## 17. D13 — Authorized legal-policy receipt and closed `NONE` arm

### 17.1 Separation of technical policy and legal fact

Machine code owns license inventory, SPDX parsing, technical compatibility,
artifact enumeration and policy evaluation. It cannot author the legal fact
that no additional signature is required.

The external legal authority issues one `AuthorizedLegalPolicyReceiptV1` for
the exact publication intent and inventory. The receipt is a DSSE v1 envelope
over an RFC 8785 `LegalPolicyStatementV1`. DSSE pre-authentication encoding is
signed with Ed25519. The public-key SHA-256 and allowed issuer identity are
pinned by the versioned A12 trust-root authority; private key material remains
external and is never fabricated or stored in the repository.

The payload is:

```text
schema, policy_id, policy_version
publication_attempt_id, intent_sha256, release_root_sha256
license_inventory_sha256, artifact_inventory_sha256
source_offer_inventory_sha256, notice_bundle_sha256
issuer_identity, issuer_role = AUTHORIZED_LEGAL_AUTHORITY
issued_utc, expires_utc
decision = NO_ADDITIONAL_SIGNATURE | SIGNATURE_REQUIRED
required_signature_scope = null or exact scope ID
policy_text_sha256, trust_root_id
```

Maximum validity is 24 hours and expiry may not exceed the publication attempt
deadline. The verifier binds intent, all four inventories, issuer, trust root,
clock receipt and DSSE signature.

### 17.2 Closed discriminated union

`LegalAuthorizationInputV2` has exactly two arms:

```text
NONE {
  authorized_legal_policy_receipt_sha256,
  verified_decision = NO_ADDITIONAL_SIGNATURE
}
TOKEN {
  authorized_legal_policy_receipt_sha256,
  verified_decision = SIGNATURE_REQUIRED,
  legal_authorization_token_sha256
}
```

`NONE` is accepted only when the exact valid receipt explicitly selects
`NO_ADDITIONAL_SIGNATURE`. If the receipt is absent, expired, ambiguous,
wrongly scoped or selects `SIGNATURE_REQUIRED`, the machine selects the TOKEN
path and remains in `WAITING_EXTERNAL_CAPABILITIES` until the permitted
external legal action exists. It never falls back to `NONE`.

The legal receipt and optional token are publication capabilities. Their
absence does not block architecture or implementation before the external
publication phase. A legal issuer cannot change a technical license inventory,
artifact set or signing/trust architecture through this receipt.

### 17.3 Failure codes and negatives

Closed codes are `LEGAL_POLICY_RECEIPT_MISSING`,
`LEGAL_POLICY_RECEIPT_SIGNATURE_INVALID`, `LEGAL_POLICY_ISSUER_FORBIDDEN`,
`LEGAL_POLICY_RECEIPT_STALE`, `LEGAL_POLICY_SCOPE_MISMATCH`,
`LEGAL_POLICY_INVENTORY_MISMATCH`, `LEGAL_POLICY_DECISION_AMBIGUOUS`,
`LEGAL_NONE_NOT_AUTHORIZED`, `LEGAL_TOKEN_REQUIRED` and
`LEGAL_MACHINE_FACT_FORBIDDEN`.

Negatives let machine code emit `NONE`, use a receipt for another intent or
inventory, omit one artifact/source-offer/notice root, use an expired or
untrusted issuer, select both decisions, accept TOKEN without its digest or
let a legal receipt override a technical license finding.

## 18. D14 — Framed, bounded and hardlink-safe path snapshots

### 18.1 Static plan and runtime receipt split

`PathPlanV2` is static authority and contains no future digest or generation:

```text
schema, path_id, task_id, snapshot_phase
kind = FILE | TREE | EXTERNAL | COMPOSITE
view_kind = null | FILE | TREE
locator, existence, access, confinement_root_id
follow_policy = NO_FOLLOW
digest_rule, bounds_profile_id
planned_baseline_component
planned_producer_task_ids, planned_output_path_ids
mutation_owner
```

`PathSnapshotReceiptV2` is materialized per attempt:

```text
schema, attempt_binding_sha256, path_plan_sha256
snapshot_phase, root_identity, observed_existence
resolved_components
materialized_digest, entry_count, total_bytes
inode_containment_root_sha256
capture_started_monotonic_ns, capture_finished_monotonic_ns
```

Resolved components carry the tagged D07 generation, producer result receipt
and output root. Their task-ID set must equal the static planned producer set.
This removes future PRE/POST digests and integration generations from the plan.

### 18.2 Canonical framing

All path bytes are valid UTF-8 NFC, repository-relative, slash-separated and
free of control characters, empty components, `.` and `..`. Every variable
field uses an explicit big-endian length.

Absence is a first-class digest:

```text
ABSENT_V1 = SHA256(
  "tetra-path-absent-v1\0" || u32be(path_len) || path_utf8)
```

File digest remains domain-separated and framed:

```text
FILE_V2 = SHA256(
  "tetra-path-file-v2\0" ||
  u32be(path_len) || path_utf8 || mode_class_u8 ||
  u64be(file_size) || SHA256(file_bytes) || hardlink_group32)
```

`hardlink_group32` is all zero for link count one. For an allowed contained
hardlink group it is SHA-256 over the sorted, individually framed path list.

One tree record is independently framed:

```text
record = kind_u8 || u32be(path_len) || path_utf8 ||
         mode_class_u8 || u64be(size) || content_sha256 ||
         u32be(link_count) || hardlink_group32

TREE_V2 = SHA256(
  "tetra-path-tree-v2\0" || u32be(entry_count) ||
  for each sorted record: u32be(record_len) || record)
```

Directory records use size zero, link count zero and zero digests. Symlinks,
sockets, devices, FIFOs, mount crossings and unsupported modes are rejected.

Each composite component is encoded as:

```text
u32be(jcs_component_len) || JCS(ProducerComponentV2)
```

`COMPOSITE_V2` binds view kind, framed locator, component count, every framed
component and framed materialized FILE_V2 or TREE_V2 digest. Concatenated JCS
objects without lengths are invalid.

### 18.3 Hardlink containment and rename pairing

Traversal uses descriptor-relative `openat2` and records `(st_dev, st_ino,
st_nlink)` for every regular file. For each inode group, the number of distinct
paths discovered inside the declared root must equal `st_nlink`. A lower count
proves at least one alias outside the root and rejects the snapshot. The device
must equal the root device.

Any path writable by the candidate or integration process must have
`st_nlink=1`; contained hardlinks are read-only evidence only. The capture
opens all files first, verifies topology, reads by descriptor, then re-stats
every descriptor and parent directory. Identity or link-count drift rejects
the receipt.

A rename is represented by one `PathMutationTransactionV1`:

```text
mutation_transaction_id
source_pre_snapshot_sha256
destination_pre_snapshot_sha256
source_post_absent_sha256
destination_post_snapshot_sha256
candidate_exit_receipt_sha256
integration_commit_git_oid
```

The source tombstone and destination creation are inseparable. Missing either
half, cross-attempt pairing or a destination from another mutation transaction
fails. This receipt describes the integrated state; it does not infer atomic
syscall behavior from matching bytes.

### 18.4 Resource-profile maxima

The limits are bytes, not Unicode scalar counts:

| Bound | standard | campaign | external-publication |
| --- | ---: | ---: | ---: |
| path bytes | 4,096 | 4,096 | 4,096 |
| component bytes | 255 | 255 | 255 |
| path components | 256 | 256 | 256 |
| tree entries | 262,144 | 1,048,576 | 262,144 |
| one file bytes | 4 GiB | 16 GiB | 4 GiB |
| total tree bytes | 16 GiB | 64 GiB | 16 GiB |
| composite components | 512 | 512 | 512 |
| one component JCS bytes | 1 MiB | 1 MiB | 1 MiB |

Counters use checked unsigned arithmetic. Limits are tested before path-buffer,
entry-array, file-buffer or component allocation. File hashing is streaming in
one MiB chunks.

### 18.5 Failure codes and negatives

Closed codes are `PATH_PLAN_FUTURE_VALUE`, `PATH_FRAMING_INVALID`,
`PATH_ABSENCE_DIGEST_MISMATCH`, `PATH_NORMALIZATION_COLLISION`,
`PATH_TYPE_FORBIDDEN`, `PATH_LIMIT_EXCEEDED`, `PATH_COUNTER_OVERFLOW`,
`PATH_HARDLINK_ESCAPE`, `PATH_WRITABLE_HARDLINK`,
`PATH_TOPOLOGY_DRIFT`, `PATH_PRODUCER_SET_MISMATCH`,
`PATH_COMPOSITE_FRAME_MISMATCH`, `PATH_RENAME_PAIR_MISSING` and
`PATH_RENAME_TRANSACTION_MISMATCH`.

Negatives exploit concatenation ambiguity, omit the absence domain, exceed
each bound by one, overflow a total, use a symlink/FIFO/device, hardlink to a
file outside the root, mutate one contained hardlink, change `st_nlink` during
capture, put a future digest in the plan, omit one producer, or split a rename
across attempts.

## 19. D15 — Candidate, capture producer, validators and seal are separate

### 19.1 Role table

The word `producer` means trusted evidence-capture producer, never the
candidate process. The five roles are disjoint:

| Role | May read | May write | Forbidden authority |
| --- | --- | --- | --- |
| candidate | declared inputs | declared task outputs | raw, verdict, seal |
| capture producer | frozen outputs, streams | raw root | domain verdict |
| Engine A | raw, claims | verdict-A root | raw, verdict-B, seal |
| Engine B | raw, claims | verdict-B root | raw, verdict-A, seal |
| seal verifier | raw roots, both verdicts | seal root | domain claim |

Each role has a different executable binding, UID, mount view, output root and
receipt identity. The capture producer and seal verifier are trusted workflow
components but cannot turn a failing domain claim into success.

### 19.2 Lifecycle

The scheduler creates disjoint roots:

```text
candidate-output/
raw/objects/
raw/streams/
verdict/engine-a/
verdict/engine-b/
seal/
```

Candidate stdout/stderr are bounded pipes owned by the supervisor. The
candidate can write only `candidate-output/`. When the complete candidate
process tree is dead and every writable descriptor is closed, the supervisor
freezes that root read-only and emits `CandidateExitReceiptV1`.

Only then does the capture producer traverse the frozen root with D14 rules,
copy declared objects, store bounded streams and emit
`RawEvidenceCaptureReceiptV1`. It rejects undeclared outputs and cannot execute
candidate code. The raw root is then sealed read-only.

Engine A and Engine B start from separate mount namespaces and independently
evaluate the same raw object root and claim plan. After both process trees die,
the generic seal verifier compares ordered claim vectors, raw roots, engine
provenance, invalidation keys and failure-code sets. It verifies consistency
only; it has no task-specific predicate implementation.

The scheduler alone combines the seal with integration outcome into
`TaskResultBindingV1`. No role may write a predecessor's or another attempt's
root.

### 19.3 Bounds and failure behavior

Stdout and stderr each have an exact per-task bound from the resource profile.
On overflow the supervisor closes the write pipe, terminates the process tree
and records a truncated-hash marker; truncated output cannot satisfy a claim.
Raw object count/bytes inherit D14 limits. Verdicts are at most 16 MiB each and
the seal is at most 16 MiB.

Closed codes are `CANDIDATE_RAW_WRITE`, `CANDIDATE_VERDICT_WRITE`,
`CANDIDATE_SEAL_WRITE`, `CAPTURE_BEFORE_PROCESS_DEATH`,
`CAPTURE_OUTPUT_SET_MISMATCH`, `CAPTURE_DOMAIN_VERDICT_FORBIDDEN`,
`VALIDATOR_RAW_WRITE`, `VALIDATOR_CROSS_WRITE`,
`VALIDATOR_CANDIDATE_EXECUTION`, `VERDICT_LIMIT_EXCEEDED`,
`STREAM_LIMIT_EXCEEDED`, `SEAL_TASK_CLAIM_FORBIDDEN` and
`EVIDENCE_ROLE_IDENTITY_MISMATCH`.

Negatives let the candidate write raw bytes, capture while a descendant or FD
survives, include an undeclared output, let capture emit PASS, share verdict
roots, let one engine call the candidate, let the seal evaluate one predicate,
reuse another attempt root, overflow a stream or mutate raw evidence after one
engine finishes.

## 20. D16 — Content-addressed, journal-bound staged context

### 20.1 No fabricated signature

`StagedValidationContextV2` is content-addressed and journal-bound. It is not
signed, carries no `signature` field and makes no signer claim. Introducing a
new signing key would add no security because the same local controller would
hold it; the existing bootstrap trust bundle and durable journal are the
correct trust boundary.

Transaction control objects are created without a digest cycle:

1. create and fsync `StageOwnerV1`;
2. stage, fsync and hash all fourteen outputs;
3. copy, fsync and hash the complete validation root;
4. create `PreparedJournalCoreV2` from owner, source and output inventories;
5. create context binding `prepared_journal_core_sha256`;
6. validate and create the report binding context;
7. create and fsync `PreparedJournalEnvelopeV2` binding core, context, report;
8. publish content outputs, then pointer, and close with execution authority.

The context is canonical RFC 8785 JSON:

```text
schema = tetra.v1.staged-validation-context.v2
transaction_id, stage_owner_sha256
stage_root_identity, validation_root_identity
captured_git_head, input_inventory_sha256
authority_registry_sha256, staged_output_set_sha256
validation_root_inventory_sha256
expected_authority_pointer_sha256
plan_authority_sha256, bootstrap_trust_bundle_sha256
workflow_execution_kernel_sha256, tool_capsule_tree_sha256
prepared_journal_core_sha256
file_rows = sorted framed rows
```

The context digest is:

```text
SHA256("tetra-staged-validation-context-v2\0" || JCS(context))
```

It is stored in the journal envelope and supplied to the validator by an open
descriptor. The report binds context digest, validator executable binding,
claim-engine verdicts and both complete root inventories.

### 20.2 Owner, journal and authority binding

`StageOwnerV1` binds transaction ID, controller identity, boot ID, UID, root
device/inode, mode 0700, plan digest and random 256-bit nonce. Recovery may
delete or reuse a root only after every field and marker digest matches.

`PreparedJournalCoreV2` binds old and new rows for all fourteen outputs,
backup identities, captured source inventory, Git parent, owner and stage
inventories. The envelope adds context and report digests plus state
`PREPARED`. Neither object is called signed.

After pointer-last publication and full reread, `ExecutionAuthorityV1` binds
plan, execution generation, journal transaction, final pointer digest, final
content root, kernel/capsule digests and closeout receipt. A context/report from
another transaction, root, plan or executable is not reusable.

### 20.3 Failure codes and negatives

Closed codes are `STAGE_OWNER_MISMATCH`, `STAGE_CONTEXT_HASH_MISMATCH`,
`STAGE_CONTEXT_JOURNAL_MISMATCH`, `STAGE_CONTEXT_POINTER_MISMATCH`,
`STAGE_REPORT_CONTEXT_MISMATCH`, `STAGE_VALIDATOR_TRUST_MISMATCH`,
`STAGE_CONTROL_CYCLE`, `STAGE_SIGNATURE_CLAIM_FORBIDDEN`,
`STAGE_RECOVERY_OWNER_MISMATCH` and `EXECUTION_AUTHORITY_CLOSEOUT_MISMATCH`.

Negatives add a fake signature label, bind the context to the envelope that
contains it, substitute owner/root/validator/pointer, create context before the
output set is closed, reuse a report across transactions, accept a stale
journal core, recover an owner-mismatched stage or launch ambient Python.

## 21. P35 execution-contract closures retained by P39

### 21.1 One scheduler semantic object

`SchedulerSemanticsV2` is structured source authority with exact fields for
selection tuple, ready predicate, per-round lease, resource-vector packing,
wait-state transition table, terminal-state set and deadlock predicate. Machine
graph, human DAG and roadmap prose are rendered from this one object.

Deadlock exists only when incomplete nonterminal work remains and no task is
ready, running or in a wait state with a legal future transition. An A7 event
absence may wait; a terminal NO_GO/UNDECIDED attempt cannot. Mutating one
projection sentence or state set fails set-equal semantic replay.

### 21.2 Lossless legacy traceability

The content-addressed legacy roadmap remains immutable with SHA-256
`3bcbaace766234b6e4b841f721c41c368e6d3555b8d454dc85fc26fb6fb90bb6`.
The renderer and both engines verify its exact byte/line count, all 100 unique
task headings, line spans and section hashes.

Each coverage row's `old_purpose` must byte-match its archived heading after
only line-ending decoding. Purpose, disposition, reason and preserved
acceptance are mandatory. No sanitizer, inferred purpose, default or
placeholder can replace archived text.

### 21.3 Reachable A7 and decision-document checks

A7 validation is outside unrelated loops and requires exactly:

```text
A7-RC -> [V1-135A, V1-135B], external=true
A7-FINAL -> [V1-144A, V1-144B], external=true
```

Only each `A` row carries the external gate. Only each `B` row carries
publication mutation, and only authenticated GO enables its conditional edge.

`V1-001` decision inputs are derived from the versioned decision registry.
Consumed decision IDs and document paths must be equal. This includes
`docs/architecture/island_runtime_v1.md` and
`docs/architecture/trust_bootstrap_v1.md`; omission, addition or substitution
fails.

### 21.4 Authority closure and same-generation closeout

The D09 registry replaces the renderer's 37-path and validator's 31-path
independent lists. It also derives the final Actor entry/composite ABI paths
when those versioned decisions are in the integrated authority:

```text
docs/architecture/actor_task_entry_abi_v1.md
docs/architecture/actor_task_composite_layout_v1.md
```

No execution-contract value is inferred from an interim Actor memo. The
integrated final decision bytes, not reviewer chronology, determine registry
membership and task inputs.

Every closeout artifact binds one pointer digest, graph digest, plan digest,
task/edge counts, validator report and execution authority. `state.json`,
`STATUS.md`, `final-report.md`, coverage, DAG, task I/O, evidence, proof and
invalidation summaries are derived from the last-published generation. Mixing
112/224, 118/236 or any stale count with 120/238 is invalid.

## 22. Current workflow delivery versus planned roadmap tasks

| Owner boundary | Deliverable | Consumer | Status at P39 |
| --- | --- | --- | --- |
| current authoring | WK-EXE-01 through 06 kernel | all tasks | specified, not built by P39 |
| current authoring | 14-output pipeline | plan | specified; current code has 11 |
| current authoring | editable 120/238 source graph | renderer | required migration |
| current authoring | P39 decisions and schemas | kernel/renderer | P39 decided |
| planned `V1-000` | execution-generation bootstrap | later tasks | consumes trust bundle |
| planned `V1-001` | decision-source closure | architecture lane | consumes registry |
| planned `V1-066A` | Actor proof plugin | `V1-066E` | hard predecessor |
| planned `V1-066E` | structured-concurrency proof | `V1-085` | dedicated result |
| planned `V1-085` | Actor aggregate | later Actor work | not plugin producer |
| planned `V1-115` | publication dispatcher | preflight/publish | product release tool |
| planned `V1-134` | RC preflight | RC A7 observer | fresh identity receipt |
| planned `V1-135A/B` | RC observe/publish | RC channel | runtime attempt instances |
| planned `V1-143` | final preflight | final A7 observer | fresh identity receipt |
| planned `V1-144A/B` | final observe/publish | final channel | runtime attempt instances |

P39 itself is an architecture result only. It does not claim the current
kernel, fourteen-output renderer, staged validator or generated 120/238
authority has already been implemented. Those current-workflow deliveries are
hard prerequisites for an autonomous implementation handoff, not hidden work
assigned to a product implementer.

## 23. Deterministic migration and change control

The integration order is fixed:

1. freeze P39 and bind its SHA-256 in the technical decision ledger;
2. implement D01-D16 schemas and WK-EXE-01;
3. implement controller/runner/scheduler and independent proof engines;
4. implement broker/proxy, adversarial corpus and reproducible capsule;
5. migrate editable graph directly from 118/236 to 120/238;
6. replace inferred path/environment/proof/invalidation rows with typed rows;
7. introduce `AuthorityRegistryV2` and the three new generated authorities;
8. expand P32 renderer, journal, recovery and tests from 11 to 14 outputs;
9. implement the capsule staged-root validator and both claim-engine passes;
10. add every P35/P38 negative before rendering canonical bytes;
11. run immutable render check and complete copied-root staged validation;
12. run exactly one protected pointer-last write after all prior checks pass;
13. run live full validation and derive every closeout from that generation;
14. obtain two fresh non-author reviews and a separate final red-team review.

A later step may not move before its predecessor. Within steps 3 and 10,
disjoint engine/test work may run in parallel, but integration follows the
listed order.

Compatibility is generation-scoped. P36 schemas, eleven-output journals,
untagged generations, unframed composites, self-referential manifests and
candidate-written raw evidence are rejected, not silently upgraded. Historical
receipts remain readable only by an offline migration reader and cannot
satisfy current authority.

Any change to plan source, graph, task I/O, schema, decision, ABI, tool,
capsule, kernel, proof plan, invalidation adjacency, threshold, corpus,
capability, source inventory or generated output creates a new plan generation
and invalidates all dependent runtime evidence according to D07. Change
control never edits a sealed receipt in place.

Rollback before pointer publication restores exact old canonical targets and
removes only verified scheduler-owned private state. After pointer publication,
recovery accepts all-new state only when every source and output row matches;
otherwise it restores all-old. External publication rollback follows its
versioned compensating transaction and never rewrites roadmap authority.

## 24. Integrated invariants and acceptance gates

The corrected architecture is accepted only when all of these hold together:

1. source repository files and source `.git` remain byte/metadata unchanged;
2. bootstrap has seven states, six adjacent edges and deterministic commit;
3. static plan contains no value created by a future task attempt;
4. every attempt/result binds one plan and execution generation;
5. exactly 120 task claim plans run through two independent engines;
6. each scheduling round owns one same-boot enforceable lease;
7. terminal A7 nonauthorization removes that attempt's publisher from pending;
8. dispatch binds exact principal, workflow bytes, clock and bounded polling;
9. invalidation follows input-to-consumer adjacency within fixed limits;
10. every executable/readable byte is capsule- or snapshot-bound;
11. secret-bearing traffic goes only through descriptor broker and proxy;
12. exactly one typed pointer is excluded from its own content rows;
13. current authoring workflow, not a hidden product task, owns the kernel;
14. P32 publishes exactly fourteen outputs with pointer last;
15. repository identity is a fresh authenticated dual-lookup receipt;
16. legal `NONE` requires an externally authorized exact policy receipt;
17. path encodings are framed, bounded and hardlink-contained;
18. candidate, capture, two validators and seal have disjoint authority;
19. staged context is content-addressed and journal-bound, never fake-signed;
20. all closeout artifacts consume one generation pointer.

Machine acceptance requires:

```text
P38 findings accepted = 18
P38 findings rejected = 0
unresolved execution-contract P0 = 0
unresolved execution-contract P1 = 0
technical decision branches left to implementer = 0
static task count = 120
hard edge count = 238
conditional edge count = 3
graph cycles = 0
forward dependency contradictions = 0
transaction outputs = 14
transaction exception checkpoints = 45
pre-commit process-death checkpoints = 29
```

A failure at any gate produces no integration advance. It preserves immutable
raw evidence, emits the exact closed failure code, marks dependent prior
evidence stale when applicable and retains/restores the last complete pointer
generation.

## 25. Accepted, rejected and conflict resolution

Accepted designs are read-only bundle/import bootstrap; plan/receipt split;
declarative claims with independent engines; per-round leases; terminal A7
attempts; bounded principal dispatch; forward flow adjacency; capsule plus
broker/proxy; typed pointer exclusion; authoring-workflow kernel ownership;
fourteen-output publication; fresh repository receipt; authorized legal-policy
union; framed path containment; separated capture/validation roles; and
journal-bound staged context.

Rejected designs are every lower-scoring matrix row, including linked source
worktrees, copied checkouts without object proof, future runtime values in the
plan, rerender-after-task authority, wrapper-only proof independence, one
execution-wide observed lease, permanent non-GO pending state, ambient
dispatch, stored reverse closure, mutable general containers, manifest
self-hashing, hidden prose-only executor, eleven-output or side transactions,
static repository identity, machine-authored legal `NONE`, unframed snapshots,
candidate-authored evidence and fabricated stage signatures.

Conflicts are resolved as follows:

- read-only source versus Git worktree metadata: bundle/import into private Git;
- plan authority versus future evidence: immutable plan plus runtime receipts;
- proof specificity versus bootstrap cycle: declarative bootstrap and bound
  predecessor plugins;
- capacity observation versus enforcement: boot-bound cgroups, RLIMIT and
  project-quota reservations;
- external waiting versus deadlock: explicit live-wait and terminal attempt
  states;
- invalidation name versus edge direction: flow is producer/input to consumer;
- clear environment versus runnable commands: immutable capsule and exact env;
- secret access versus exfiltration: non-exporting broker and semantic proxy;
- complete authority versus pointer self-reference: typed pointer-only
  exclusion;
- executor necessity versus product DAG purity: current-workflow delivery;
- P32 proof versus new authority set: one expanded fourteen-path transaction;
- legal autonomy versus legal fact: autonomous technical policy plus external
  legal-policy receipt only at publication;
- candidate output versus trusted evidence: post-death capture producer split;
- content address versus signature: journal-bound hash without signer claim.

## 26. Review evidence and source digest ledger

Independent reviewer agent IDs used in this adjudication are:

- `/root/execution_contract_redteam` for P38;
- `/root/pre_render_adversary` for P29.

P35 supplies an independent structured reconciliation artifact but does not
record an agent ID in its bytes, so no identity is invented for it. These are
internal swarm reviews, not human signatures, approvals or publication gates.

All values below are SHA-256 over exact bytes reviewed by P39:

| Source | SHA-256 |
| --- | --- |
| P29 pre-render audit | `8ed09ea625f6db96c3ee7ae6e162aa8c9945902349594e6b2ef3f8f2bc5eb4eb` |
| P32 transaction memo | `5c7e14c126068c3b57df7e6742a6610ca66abc064b64a486229554b5331ff50b` |
| P35 gap matrix | `a8933fa205295537e2a1067d6c7aecf2075fd7379aa65b4fdf72cca2a16a3081` |
| P36 prior adjudication | `f305b4da2bb54d5cc3df1bc765ff814a9f1e6d3cbdab9bee51b9a930034eeff3` |
| P38 red team | `9f7aae672a0838bd2a110063f6d3c51cc2ff05f2ed8ef796263e6768930b9b3f` |
| renderer | `c5d1abbcbda3ccb0233acac5219afecc7f4eb743dc6e966549dfdcbc9d12fa8b` |
| transaction test | `a8c5111aba6967673782d4124106cede8435cf2e932ca3b4a64a6c07da068333` |
| roadmap validator | `a4d58de15d4601764b5e126c3a7f0ab76daf5cea822538869a8c24f104a00243` |
| editable task graph | `1f3986943e130aa127150b835a063531fe6b98a5c195cd371b3e4bbc76629d41` |
| workflow task I/O | `8ec7d81b09795c50f2cbd6c346ede968d3d5e504cb050864966a1b866587d7bd` |
| publication transaction | `2f09853b9b569e4fb1d142267a1078d11c304411c946425c0799bfcb03b9c433` |
| security supply chain | `d02f9c6a2b0e8a14c5227f623b270619906bd684d5437a232b617d933ddbb468` |
| release evidence | `82cee702ce58532674e23e98f3b086c8a4e0867578d27aee4599318dde156cef` |

The P39 digest is reported externally after the final byte is written; placing
its own digest here would create the self-reference rejected by D09.

## 27. Residual risks and exact nonclaims

P39 closes architecture decisions, not implementation. At its review boundary:

- current renderer and P32 tests still implement eleven outputs;
- current validator still derives live root and has no authoritative FD mode;
- editable source graph remains 118/236 while canonical outputs show 120/238;
- workflow execution-kernel files and three new authorities are not present;
- current closeout summaries can still represent the older 112/224 generation;
- external identity, legal, credential and A7 receipts exist only during their
  future publication attempts.

These are implementation work defined by sections 13, 15 and 23, not remaining
technical choices. P39 makes no claim that product tasks, external publication,
credentials, legal authorization, signing keys, tags, Releases or package
registries were executed.

Risk remains that a host lacks required Linux isolation, cgroup v2 or project
quota. The deterministic behavior is `CONFINEMENT_UNAVAILABLE` or
`INSUFFICIENT_EXECUTION_CAPACITY`; the runner never weakens the profile. Risk
also remains that external APIs or legal policy do not yield a valid receipt;
the publication attempt terminates or waits without external mutation.

## 28. Adjudication result

Every P38 finding is accepted and corrected in one integrated design. There
are no rejected findings, unresolved execution-contract P0/P1 findings or
technical alternatives left for the implementation agent to choose.

Status of this architecture decision: `DECIDED`.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

P39 supersedes P36 for execution-contract semantics. P29, P32, P35, P36 and
P38 remain immutable provenance and review evidence.
