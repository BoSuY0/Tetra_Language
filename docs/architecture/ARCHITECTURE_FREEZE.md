# Tetra v1 Architecture Freeze

Status: `FROZEN_FOR_IMPLEMENTATION`

Snapshot date: 2026-07-20

Repository snapshot: branch `main`, Git HEAD
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09` plus the preserved dirty overlay.

## 1. Scope

This document freezes the product architecture consumed by Tetra v1
implementation. It does not claim that Tetra v1 is implemented, tested,
packaged, releasable or published. It also does not close G5-G7 of the paused
roadmap-authoring workflow.

The freeze is a compact index over existing normative contracts. Those
contracts remain authoritative for exact ABI layouts, limits, lifecycle,
failure behavior, migration and negative tests. This document does not replace
their details or the deterministic implementation task graph.

P828 and the independent P829 review were verified as accepted inputs. P828
changes authority lineage and closure tooling; it does not reopen the product
architecture accepted by G2-G4.

## 2. Verified snapshot boundary

At capture time the worktree had 208 status entries: 78 modified, six deleted
and 124 untracked. The six deleted
`dumps/tetra_language_dump_20260707_160330Z_part_00{1..6}.md` files and all
non-P828 dirty paths are preserved user-owned state. They are not release
evidence and must not be restored or normalized by an implementation agent.

The exact P828 candidate is the 19-path patch with SHA-256
`91079c64793075459b9876540733549ac836b5780966a43d275893e77e9a9e77`.
Its accepted result is
`aba41ffca52f1c164601840d6d45549c61c017a47087fba4244ca82b1b59a34c`;
the P829 targeted review is
`81586337e094364750b3d91b7f606598646f0acdb7f97e358d038cc52cc21526`.
Every path outside that patch is outside P828 attribution.

The P828 delta comprises:

- the output-transaction decision and the P828 causal-authority decision;
- the roadmap renderer and exact199 transition plan, schema, executor and
  focused tests;
- the remote-entry architecture contract, causal V5 contract and its
  validator tests;
- machine-artifact authority V3, its schema, Go authority loader and tests;
- the technical decision ledger and focused roadmap validator bindings.

Historical causal V4 remains byte-identical at
`54152bdb22c62209721afc36568b21591b40729bffa7b6615e226b1ede188eb9`.
Historical machine authority V2 remains byte-identical at
`a3b1497c9a6fe5c32d83a544524f4ad6f8b27db8751e8766cf6cbec6265f58ed`.
Historical P31 G7 remains byte-identical at
`26d55d2597830ad4859399b76ba2dbd1e57ad5554e311c36f4018173bac15199`.

Causal V5 is the active successor at
`3aa37205a13d4f8390d54ec9e444a92d07bf5a9c6a6b123da6fe08c6cc7c8f0e`.
Machine authority V3 is the active successor at
`0e6a3ce10bebb75db0283f09c168c3cc00cc5abca3358c3ee78ce1ce0043b38a`.
The new renderer digest can be authorized only by future create-once G8; G7
reuse is a fail-closed predecessor-substitution error. P829 found no new
admission-complete product P0/P1.

## 3. Architecture freeze matrix

`Start` means whether missing architecture blocks implementation. It does not
claim that the implementation already exists.

| Area | State | Sources | Frozen decision | Start | Residual risk |
| --- | --- | --- | --- | --- | --- |
| Language semantics | `FROZEN` | L1 | Full v1 scope; portable scalar and ownership semantics; no implicit ABI choice | yes | implementation coverage remains incomplete |
| Compiler and lowering | `FROZEN` | C1 | typed semantic IR, fixed scalar/object boundaries and explicit target lowering | yes | current compiler does not yet satisfy every v1 task |
| Execution Kernel | `FROZEN` | K1 | one process-wide worker/reactor owner; no second general executor | yes | runtime is not yet implemented to the frozen contract |
| Memory | `FROZEN` | M1 | ownership API, 18-symbol provider, hidden lifecycle fence and Kernel TLS binding | yes | legacy provider must be replaced atomically |
| Actors and concurrency | `FROZEN` | A1 | bounded M:N runtime, one worker per Actor, typed identity, scopes, wire and supervision | yes | production Actor platform remains an implementation milestone |
| Surface and host API | `FROZEN` | S1 | Block-based display contract, bounded raster plan and explicit native/Web host boundaries | yes | supported-target production proof remains unproduced |
| Security boundaries | `FROZEN` | SEC1 | fail-closed authority graph, authenticated IPC/transport, privacy lattice and fixed trust bootstrap | yes | keys, credentials and runtime evidence are intentionally absent |
| Native toolchain | `FROZEN` | T1 | one pinned, materialized, content-addressed native capsule and producer contract | yes | host qualification and actual builds remain future tasks |
| Packaging and release | `FROZEN` | R1 | proof, package construction and external publication are separate immutable transactions | yes | A7 and credentials remain external publish-only gates |
| Task graph and ordering | `FROZEN` | G1 | 140 product tasks, six bootstrap tasks, 312 hard edges and deterministic scheduling | yes | generated closure refresh is deferred tooling work |

### L1 — language semantics

- `docs/release/v1_0/v1_0_scope_decisions.md`
- `docs/architecture/scalar_abi_v1.md`
- `docs/architecture/memory_language_api_v1.md`
- `docs/architecture/actor_language_api_v1.md`
- `docs/spec/flow/v1_scope.md`

### C1 — compiler and lowering

- `docs/architecture/scalar_abi_v1.md`
- `docs/architecture/tooling_and_targets_v1.md`
- `docs/architecture/object_contract_digest_table_v1.md`
- `docs/release/v1_0/technical_decision_ledger.md`
- `docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md`

### K1 — Execution Kernel

- `docs/architecture/execution_kernel_v1.md`
- `docs/architecture/execution_kernel_memrt_binding_v1.md`
- `docs/architecture/island_runtime_v1.md`

### M1 — Memory

- `docs/architecture/memory_language_api_v1.md`
- `docs/architecture/execution_kernel_memrt_binding_v1.md`
- `docs/architecture/broker_allocator_v2.md`
- `docs/contracts/memory/`

### A1 — Actors and concurrency

- `docs/architecture/actor_runtime_integrated_v1.md`
- `docs/architecture/actor_language_api_v1.md`
- `docs/architecture/actor_structured_scope_v1.md`
- `docs/architecture/actor_wire_v1.md`
- `docs/architecture/actor_relations_supervision_v1.md`
- `docs/architecture/actor_distribution_v1.md`

### S1 — Surface and host API

- `docs/architecture/surface_execution_and_evidence_v1.md`
- `docs/architecture/surface_display_list_v1.md`
- `docs/architecture/surface_text_editing_v1.md`
- `docs/architecture/surface_host_capability_bootstrap_v1.md`
- `docs/architecture/surface_web_host_v1.md`
- `docs/architecture/surface_web_semantic_mirror_v1.md`

### SEC1 — security boundaries

- `docs/architecture/security_privacy_v1.md`
- `docs/architecture/security_supply_chain_v1.md`
- `docs/architecture/security_authority_graph_v1.md`
- `docs/architecture/trust_bootstrap_v1.md`
- `docs/architecture/seccomp_policy_compiler_v2.md`

### T1 — native toolchain

- `docs/architecture/native_toolchain_capsule_v12.md`
- `docs/architecture/authority_materialization_v3.md`
- `docs/architecture/materialization_kernel_cell_producer_v3.md`

### R1 — packaging and release

- `docs/architecture/release_evidence_v1.md`
- `docs/architecture/release_publication_transaction_v1.md`
- `docs/architecture/security_supply_chain_v1.md`
- `docs/release/v1_0/v1_0_scope_decisions.md`

### G1 — implementation task graph

- `docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md`
- `docs/contracts/release/v1-roadmap-task-graph.v1.json`
- `docs/contracts/release/v1-roadmap-task-io.v1.json`
- `docs/contracts/release/v1-roadmap-coverage.v2.json`
- `.workflow/tetra-v1-roadmap-ultra-rearchitecture/dependency-dag.md`
- `.workflow/tetra-v1-roadmap-ultra-rearchitecture/coverage-matrix.md`

## 4. Invariants implementation must preserve

1. Full A0 scope remains v1 scope. An agent may not defer a mandatory Memory,
   compiler, Actor, Surface, security, target, packaging or release capability
   to simplify implementation.
2. `Int` is signed i32 on every target. `i64` and `u32` are distinct explicit
   types; implicit cross-width or signedness conversion is forbidden.
3. Execution Kernel is the sole owner of CPU workers, the reactor, blocking
   workers, physical worker identity, parking, cancellation and shutdown. No
   subsystem may add a second general-purpose pool.
4. The Memory full provider has exactly 18 ordered symbols: the six-symbol v1
   prefix followed by the twelve-symbol v2 extension. A partial or mixed
   provider fails closed.
5. Kernel worker identity is singular: dispatch identity, `%fs:32` and `r15`
   must agree. Reactor, blocking workers and host threads never execute Tetra
   or memrt work.
6. An Actor executes on at most one worker. Actor identity includes generation;
   mailbox, scheduling, waiter, structured-scope and teardown transitions are
   bounded and reject ABA, double execution and lost wakeups.
7. Surface uses the frozen Block/display-list and prepared-raster contracts,
   bounded scratch/cache/queues and explicit native/Web host capability
   boundaries. Surface cannot create a competing executor.
8. Security decisions are fail closed: typed authorities, authenticated local
   IPC, TLS 1.3 mTLS Actor transport, privacy/declassification policy and trust
   roots cannot be replaced by names, mutable reports or ambient credentials.
9. Toolchain, object, ABI, schema and evidence identities are content-addressed
   and versioned. Changed bytes create a successor and invalidate descendants;
   they are never restamped in place.
10. Package production is unprivileged and separate from publication. Only
    `A7-RC`, `A7-FINAL`, credentials, private-key access, legal sign-off and an
    irreversible external action may require a human.
11. Task readiness and integration order come only from the machine graph and
    task-I/O reservations. An implementation agent may not choose a convenient
    alternative order when the deterministic scheduler yields another one.
12. Causal V5 and machine authority V3 are active. V4, V2 and G7 are immutable
    history; G7 cannot authorize the current renderer.

## 5. Product-level gaps

No missing product-architecture decision was found in the bounded verification.
The real remaining product gaps are implementation gaps:

- current compiler/runtime code does not yet implement every frozen v1
  language, Memory and object contract;
- Execution Kernel and the atomic Memory-provider migration remain roadmap
  work;
- the complete production Actor and Surface platforms remain roadmap work;
- native qualification, same-source security/performance proof, packaging and
  publication have not occurred.

These gaps are already represented by implementation tasks. They do not grant
an implementation agent authority to redesign their contracts.

The architecture files are local dirty/untracked bytes rather than a clean
committed release baseline. Implementation should therefore start in an
isolated clean integration worktree that preserves these exact contract bytes;
the dirty root worktree is navigation input, not promotion evidence.

## 6. Deferred tooling closure

The following work is intentionally outside this architecture freeze:

- two exact-subject reviews and create-once P31 G8;
- the renderer/generated-output transaction;
- application of the verified exact199 transition to the live blocker pair;
- G5 validator evidence, G6 final reviews and G7 Todium finalization;
- replacement of the stale live blocker projection `P0/P1 = 3/164` with its
  verified terminal projection `0/0`.

These are evidence and tooling lifecycle tasks. Their absence does not reopen
G2-G4, does not invalidate the selected product semantics or ABI, and does not
authorize reuse of G7. They can block an evidence/promotional claim, but not
the start of implementation against the frozen contracts.

## 7. Implementation entry and milestone order

Implementation may start when its coordinator:

1. creates an isolated worktree without modifying the preserved dirty overlay;
2. binds the exact canonical contract and machine-graph bytes listed here;
3. validates task input existence and reservations from task I/O;
4. uses the graph's selection tuple
   `(execution_epoch, unified_barrier, lane_rank, id)`;
5. treats an unimplemented contract as task work, not an invitation to choose
   a new architecture.

The first executable milestone is the fixed workflow-bootstrap chain
`WK-EXE-01` through `WK-EXE-06`. The first product task is `V1-000A`; the
coordinator must then follow graph readiness rather than this prose.

The product milestone sequence is the roadmap sequence:

1. R0: source, toolchain and policy authority;
2. R1-R3: clean integration, Memory/compiler ABI foundations and complete v1
   compiler/language closure;
3. R4: Execution Kernel, Memory binding and Surface worker integration;
4. R5: Surface product closure;
5. R6: native Actor platform;
6. R7: CLI, LSP, Eco, stdlib, targets and adoption;
7. R8-R10: security/performance quality, evidence protocol and hermetic
   packaging rehearsal;
8. R11-R12: RC and final publication paths, each separated by its explicit
   external A7 gate.

The first direct Tetra foundation milestone is therefore R1-R3, but no product
task may bypass its WK/R0 hard predecessors.

## 8. Change control

This freeze may be reconsidered only when a current-byte, reproducible
counterexample proves an effect on at least one of:

- language or runtime semantics;
- ABI or compatibility;
- memory safety;
- security or fail-closed behavior;
- implementability of the frozen Tetra v1 scope.

Style, novelty, a more elaborate abstraction, validator bookkeeping, stale
fixtures, counters, receipts, digest plumbing or a missing future evidence run
are insufficient. A valid change creates a versioned successor, names every
invalidated consumer and supplies a migration and negative-test boundary.
