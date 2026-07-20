# P43 — Workflow bootstrap scope and execution boundary

Status: `DECIDED`

## Decision ID

`P43-EXACT-PREPRODUCT-BOOTSTRAP-LANE-V1`

## Problem

P39 D10 requires a complete self-hosted roadmap execution kernel as a current
authoring deliverable. The user contract instead scopes this turn to completed
architecture and a deterministic roadmap for another implementation agent.
Building controller, scheduler, two proof engines, broker, proxy, isolation and
capsule now would replace roadmap authoring with a second implementation
project. Leaving only prose would be equally unsafe.

## Current observed state

- The durable goal defines a deterministic implementation contract.
- `PLAN.md` excludes roadmap implementation from this turn.
- P39 lines 985–1069 require a current executable kernel.
- P39 lines 1728–1749 and 1915–1936 acknowledge that kernel is not built.
- P39 D02 forbids future runtime digests in the static plan.
- The exact runtime kernel paths are absent at this decision boundary.

## Hard constraints

1. No technical choice may be delegated to the user or implementation agent.
2. The first product task must not depend on a fabricated future digest.
3. The kernel cannot be the trusted verifier of its own initial construction.
4. Bootstrap work must be machine-addressable and topologically ordered.
5. The product graph remains full v1 scope with 120 tasks and 238 hard edges.
6. Current authoring must prove its own roadmap outputs without claiming future
   runtime isolation, credentials, cgroups, proxy or trust-bundle evidence.
7. No schema-only or prose-only artifact may be called a delivered kernel.

## Affected modules and contracts

- editable and canonical roadmap task graphs;
- roadmap renderer and staged validator;
- execution-kernel, bootstrap-trust and receipt schemas;
- master roadmap bootstrap section and task records;
- authority registry, proof modules, invalidation DAG and coverage authority;
- P39 D01, D02 and D10 boundaries.

## Alternatives and weighted decision matrix

Weights are correctness 30, security 22, full-v1 semantics 16, ownership 12,
boundedness 9, verification 7 and scope fidelity 4. Maximum is 500.

| Alternative | C | S | V1 | O | B | V | Scope | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Fully implement P39 kernel now | 3 | 3 | 5 | 5 | 4 | 4 | 1 | 364 |
| Exact pre-product bootstrap lane | 5 | 5 | 5 | 5 | 5 | 4 | 5 | 493 |
| Add six ordinary v1 product tasks | 4 | 4 | 5 | 4 | 4 | 5 | 3 | 419 |
| Implement a partial half-kernel now | 3 | 3 | 4 | 2 | 3 | 3 | 3 | 304 |
| Keep orchestration prose only | 2 | 1 | 3 | 1 | 1 | 1 | 5 | 178 |

## Selected design

WK-EXE-01 through WK-EXE-06 form an exact pre-product bootstrap lane executed
by the future implementation agent. They are not Tetra product tasks, but they
are first-class execution nodes with task records, paths, commands, bounds,
failure codes, proof obligations and a hard boundary edge into `V1-000`.

The authoring turn implements only the mechanisms required to create and prove
the roadmap authority itself:

- fourteen-output transactional renderer;
- copied-root staged validator and negative fixtures;
- versioned schemas and static bootstrap policy;
- machine-readable bootstrap lane and unified topology;
- exact future path kinds and producer ownership.

It does not create future kernel executables, a capsule, a trust-bundle receipt
or runtime execution evidence.

## Exact invariants

1. Product topology is `120 tasks / 238 hard edges / 3 conditional edges`.
2. Bootstrap topology is `6 tasks / 5 internal hard edges`.
3. The sole cross-boundary edge is `WK-EXE-06 -> V1-000`.
4. Unified execution topology is `126 nodes / 244 hard edges`.
5. Bootstrap order is strictly WK-EXE-01 through WK-EXE-06.
6. Engine A and B preparation may run in parallel after WK-EXE-01.
7. WK-EXE-03 acceptance waits for the integrated WK-EXE-02 interface.
8. No product task becomes READY before WK-EXE-06 succeeds.
9. Static plan contains `BootstrapBuildPolicyV1`, not a future bundle digest.
10. `BootstrapTrustBundleV1` is a WK-EXE-06 runtime result.
11. `ExecutionGenerationV1` binds that result before `V1-000` dispatch.
12. Static roadmap bytes are not rerendered after the runtime result exists.
13. Absence of future executable paths now is represented as path kind `New`.
14. No current report claims runtime kernel delivery or product execution.

## Ownership and lifecycle

The roadmap author owns static policy, schemas, task definitions and authoring
validation. The future implementation agent owns bootstrap execution. During
WK-EXE-01 and WK-EXE-02 it uses bounded host-bootstrap mode and preserves raw
inputs plus two reproducible build results. WK-EXE-03 independently replays
those claims. Only WK-EXE-06 seals the trust bundle and opens `V1-000`.

No bootstrap result before WK-EXE-06 is product execution authority. Any
bootstrap source, schema, tool, corpus or binary change invalidates the lane
from its earliest producer and requires a new WK-EXE-06 result.

## ABI and data layout

The editable and canonical graph carry separate `product` and `bootstrap`
sections plus one typed boundary edge. Counts are explicit and recomputed. A
bootstrap task ID uses ASCII `WK-EXE-0[1-6]`. The runtime trust-bundle digest
appears only in an execution receipt and never as a static placeholder.

## Failure behavior

Failure leaves all product tasks `PENDING`. Raw bootstrap inputs and failed
receipts remain immutable and nonpromotable. Closed codes are:

- `BOOTSTRAP_LANE_ABSENT`
- `BOOTSTRAP_LANE_ORDER_MISMATCH`
- `BOOTSTRAP_BOUNDARY_EDGE_MISMATCH`
- `BOOTSTRAP_PRODUCT_DISPATCH_EARLY`
- `BOOTSTRAP_FUTURE_DIGEST_IN_PLAN`
- `BOOTSTRAP_SELF_PROOF_FORBIDDEN`
- `BOOTSTRAP_REPLAY_DIVERGENCE`
- `BOOTSTRAP_TRUST_BUNDLE_NOT_SEALED`
- `BOOTSTRAP_SCOPE_SUBSTITUTION`

## Concurrency and memory ordering

Bootstrap integration is single-writer in task-ID order. Engine A and Engine B
may build concurrently in isolated roots, but neither result is accepted until
WK-EXE-02 interfaces and raw inputs are frozen. WK-EXE-06 release-publishes one
immutable bundle receipt; `V1-000` acquire-validates it before any product
mutation.

## Resource limits

Every bootstrap task consumes one exact P39 resource profile, enforceable host
limits and zero retries. Host-bootstrap mode retains P39 path, stream, process,
descriptor, workspace and wall-clock bounds. Missing enforcement fails closed;
there is no weaker fallback.

## Migration path

1. Add six bootstrap rows to the editable graph's separate bootstrap section.
2. Add five internal edges and one typed boundary edge.
3. Render unified counts without adding bootstrap rows to product task count.
4. Render complete task records before `V1-000` in the master roadmap.
5. Add bootstrap claim plans, task I/O, evidence and invalidation rows.
6. Mark every future implementation path as `New` with an exact producer.
7. Update validator and negative fixtures for set and topology equality.
8. Remove every P39 claim that executable kernel bytes already exist now.

## Compatibility boundary

P43 supersedes P39 D10's current-delivery timing and D01's static future bundle
digest. P39's kernel architecture, failure semantics and WK packet content stay
normative. Product task IDs and product edges remain compatible. Execution
authorities that omit the bootstrap lane or boundary edge are incompatible.

## Negative tests

- omit, duplicate or reorder one WK task;
- move one WK task into the product count;
- omit or reverse `WK-EXE-06 -> V1-000`;
- dispatch `V1-000` after WK-EXE-05;
- put a zero or future trust-bundle digest in static plan;
- let the first kernel prove its own creation without replay;
- accept one reproducible build or one proof engine;
- call schemas or prose a delivered kernel;
- emit current cgroup, proxy, capsule or trust evidence without execution;
- hide the six bootstrap nodes behind the reported count 120.

## Evidence gates

1. Product, bootstrap and unified count checks all pass.
2. Unified graph has zero cycles and zero forward contradictions.
3. Every WK task has the complete roadmap task field set.
4. Static plan scan finds no future receipt or digest placeholder.
5. Every future path is typed `New` and names its producer.
6. The staged validator rejects every bootstrap negative fixture.
7. Final report separately states 120 product tasks and 126 execution nodes.

## Rejected alternatives

Full implementation now violates the authoring scope and cannot be truthfully
verified on this host without turning the task into a new implementation
project. Ordinary product tasks contaminate v1 scope and product counts. A
half-kernel creates false assurance. Prose alone leaves ownership and proof
semantics unenforceable.

## Residual risks

The future host may lack required isolation or project-quota enforcement. The
defined result is deterministic capability failure. Bootstrap duration may be
large, but bounded resource profiles prevent silent scope reduction. The first
two packets rely on retrospective dual-engine replay; they cannot be promoted
until WK-EXE-06.

## Decision authority

`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

## Independent reviewer agent IDs

- `/root/workflow_scope_arbiter`
- `/root/workflow_kernel_preflight`

These are internal swarm reviews, not human signatures.

## Source digests

- P39: `0a259068d49fe3972b8580f6d82c42948f04644ee294c6aa3309a39fbac762fa`
- P38: `9f7aae672a0838bd2a110063f6d3c51cc2ff05f2ed8ef796263e6768930b9b3f`
- durable goal and plan: exact current bytes are authority-registry inputs;
- P42 preflight: final digest is recorded after its integrated bytes freeze.

## Change-control rule

Changing bootstrap task count, order, boundary edge, trust-bundle ownership,
host-bootstrap replay rule or current/future scope requires a successor decision
and invalidates the static plan plus every dependent execution receipt.
