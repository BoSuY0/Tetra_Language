# Actor Core v1 Current-State Audit

## reviewed_commit

`f8c3d9b5531b27a9f151b7dc5bd0af023a683206`

Branch under audit: `feat/actor-core-v1`.

Checkpoint branch: `checkpoint/pre-actor-safety-foundation-v1`.

This audit is read-only. It records the current actor surface before Actor Core
v1 implementation work starts.

## existing_actor_runtime_surface

- `compiler/internal/actorsrt/actorsrt_core.go` builds the current Linux-x64
  actor runtime object through `BuildLinuxX64`. The runtime has fixed actor and
  scheduler layouts, actor generations, local/remote actor reference bit lanes,
  mailbox counters, message-pool counters, link/monitor tables, lifecycle status
  codes, and system-mailbox fields.
- `compiler/internal/actorsrt/layout_report.go` projects schema
  `tetra.actor.system_layout.v1`, including actor mailbox fields, generation,
  system mailbox accounting, scheduler monitor tables, and runtime-owned raw
  types such as `actor.monitor`, `actor.node`, and `actor.system_recv_raw`.
- `compiler/internal/buildruntime/actors/actor_usage.go` detects actor runtime
  usage from `core.spawn`, actor send/recv, actor status/wait/stop/link/monitor,
  typed actor messaging, system receive, distributed actor node calls, and task
  runtime entrypoints.
- `compiler/internal/buildruntime/actors/actor_glue.go` and
  `actor_dispatch.go` build dispatch glue and deterministic FNV-1a actor entry
  IDs.
- `lib/core/actors/actors.tetra` exposes library-level lifecycle, wait, stop,
  link, monitor, and system-message result enums around runtime-owned raw actor
  handles.
- `compiler/actorwire/frame.go` contains a versioned wire frame and actor ref
  codec with local and remote actor refs, node epochs, actor generations, stale
  generation checks, and frame validation.
- `cli/internal/actornet/broker.go` implements a loopback TCP actor broker for
  distributed runtime smoke evidence, with routing, duplicate-node rejection,
  decode errors, and report counters.

## existing_actor_safety_surface

- `compiler/internal/actorsafety/sendability.go` contains a small checker model
  with `ValueKind`, `SendMode`, send/use events, explicit move/copy decisions,
  borrowed-view rejection unless copied, owned-region move checks through
  `islandkernel`, unsafe pointer rejection unless an audited internal contract is
  present, and `VerifyMailbox`.
- `compiler/internal/actorsafety/ownership_transfer.go` emits schema
  `tetra.actors.ownership_transfer.v1` as an evidence/coverage report for
  typed actor ownership transfer. It is explicitly narrow, forbids distributed
  zero-copy and runtime behavior claims, and references semantics, PLIR,
  parallelrt, and report evidence.
- `compiler/internal/semantics/semantics_expressions.go` checks
  `core.send_typed`: target must be `actor`, message must be an enum, payload
  type must pass `validateTypedActorMessageType`, payload expression must pass
  `validateActorBoundaryPayloadExpr`, `checkBorrowedEscape` runs on the message
  expression, and `consumeTypedActorTransferPayloads` consumes island and
  region-backed slice payloads.
- Current message type validation accepts scalar/value aggregate/island/string
  or slice shapes as current semantics allow, rejects runtime system message
  types through the ordinary mailbox, rejects actor/capability/pointer/array/
  optional wrapper payloads, and caps typed message payloads at eight value
  slots.

## existing_actor_memory_accounting

- `compiler/internal/parallelrt/scheduler_model.go` contains a model
  `TypedMailbox`, `MailboxConfig`, `BackpressurePolicy`, `TransferReport`,
  `DomainOwnershipMove`, and schema `tetra.actors.memory-domain.v1` for
  `ActorMemoryDomainReport`.
- The model tracks capacity, queued bytes, peak queued bytes, reclaimed bytes,
  requested bytes, copied bytes, copy count, moved bytes, last backpressure
  status, message pool data, owned region rows, and non-claims.
- Runtime-side `compiler/internal/actorsrt/actorsrt_core.go` has mailbox and
  system-mailbox counters in the actor/scheduler layout, including mailbox
  bytes, peak bytes, reclaimed bytes, copied bytes, over-budget/backpressure
  counters, message-pool live/reclaimed/allocation-failure counters, and system
  event memory counters.
- Current memory evidence is split: `parallelrt` model reports are not the same
  as production runtime measurement, and the actor runtime boundary audit keeps
  full production actor runtime claims blocked.

## existing_actor_transfer_checker

- `PlanOwnershipTransfer` in `compiler/internal/actorsafety/sendability.go`
  returns ledger-style move/copy decisions using `runtimeabi.MemoryDomainEvent`
  for owned-region moves and explicit copies.
- The semantic checker consumes typed actor transfer payloads before runtime send
  lowering, rejects borrowed payloads unless copied, rejects wrappers that carry
  unsafe payloads, and marks island/region-backed payloads consumed.
- PLIR already records actor send facts in the T12/T13 foundation path through
  existing actor ownership transfer coverage rows, but there is not yet a single
  Actor Core v1 message contract that both the send checker and runtime mailbox
  layout consume.

## existing_actor_reports

- `compiler/internal/buildreports/actor_transfer.go` builds an
  `actor_transfer` report from checked programs. It records typed mailbox rows,
  scalar copy rows, aggregate copy rows, explicit copied borrowed-view rows,
  island move rows, owned-region-slice zero-copy evidence rows, transfer mode,
  bytes copied, owner paths, runtime path, claim level, and boundary scope.
- `compiler/internal/buildreports/types.go` contains `ActorTransferReport`,
  `ActorTransferTotals`, `ActorMailboxRow`, and `ActorTransferRow`.
- `compiler/internal/actorsrt/actorsrt_core.go` exposes
  `ActorRuntimeProductionBoundaryAudit()` with schema
  `tetra.runtime.actor.production_boundary.v1`; it documents current runtime
  limits, scheduler prototype evidence, future production acceptance, and full
  production claim blockers.
- Existing release-oriented actor artifacts live under
  `docs/contracts/actors/` and `docs/audits/runtime/actors/`. They are not an
  Actor Core v1 local evidence gate.

## existing_actor_tests

- `compiler/internal/actorsafety/sendability_test.go` covers scalar copy,
  borrowed-view copy boundary, owned string copy/move, owned-region move and
  sender use-after-move rejection, unsafe pointer contract checks, and mailbox
  capacity/backpressure validation.
- `compiler/internal/actorsafety/ownership_transfer_test.go` and
  `ownership_transfer_t12_test.go` cover the narrow ownership-transfer coverage
  report, fake-claim rejection, race-safety matrix requirements, and move/copy
  ledger decisions.
- `compiler/internal/parallelrt/scheduler_model_test.go` covers typed mailbox
  metadata, memory-domain byte tracking, backpressure, owned-region move
  evidence, drain/reclaim behavior, and prototype benchmark rows.
- `compiler/internal/actorsrt/actorsrt_suite_test.go` and many
  `compiler/compiler_suite_test.go` actor tests cover x64 runtime entrypoints,
  mailbox backpressure, message-pool exhaustion/reclaim, invalid/done actor send
  failures, lifecycle/done behavior, link/unlink, system messages, actor state,
  sleep/yield fairness, task cancellation interactions, and distributed node
  smoke boundaries.
- `compiler/tests/ownership/actor_task/**` covers actor/task ownership and
  stress diagnostics, but known flow fixed-point inherited blockers remain
  documented in the safety delta docs.
- `compiler/tests/runtime/resource_finalization*actor*` contains actor consume
  resource-finalization tests.
- `compiler/actorwire/frame_test.go` and `cli/internal/actornet/*_test.go`
  cover wire frame and loopback broker behavior.

## nonclaims_currently_present

- No full production actor runtime claim.
- No Erlang/OTP compatibility claim.
- No distributed actor delivery guarantee beyond bounded Linux-x64 loopback TCP
  smoke evidence.
- No exactly-once delivery claim.
- No distributed zero-copy pointer or region transfer claim.
- No production multi-threaded scheduler claim for the `parallelrt` model.
- No automatic retry, reconnect, restart, or supervision claim from missing-node
  `node_down` status evidence.
- No release approval, security signoff, tag, or package-publishing gate is
  created by Actor Core v1 audit work.

## confirmed_gaps_for_actor_core_v1

- No canonical `ActorHandleContractV1` exists yet with typed actor/message
  identity, local-only flag, generation support, sendability, domain, and
  deterministic digest.
- No canonical `ActorMessageContractV1` exists yet with payload shape,
  ownership mode, transfer kind, copy kind, unsafe-payload flags, callable
  contract linkage, and deterministic digest.
- Actor handle typing currently relies on the builtin `actor` surface and raw
  runtime ABI/layout evidence; forged raw actor references are checked at runtime
  and by runtime-owned type rules, but not through a single compiler-owned
  Actor Core v1 handle contract.
- Actor message transfer checks exist, but the checker, report, PLIR facts, and
  runtime mailbox layout do not yet consume one shared Actor Core v1 message
  contract.
- Mailbox byte accounting exists in both runtime layout and `parallelrt` model
  evidence, but there is not yet one Actor Core v1 mailbox MemoryDomain contract
  with final evidence schema and validator.
- Bounded mailbox/backpressure exists in runtime and model pieces, but Actor Core
  v1 still needs explicit tests and evidence tying capacity, overflow behavior,
  counter updates, and no-overwrite semantics together.
- Lifecycle states exist in runtime constants and `lib.core.actors`, but Actor
  Core v1 still needs a deterministic lifecycle state-machine contract and
  stale-generation checks at the local typed-handle boundary.
- Local link/monitor/system-message machinery exists, but Actor Core v1 still
  needs a bounded local supervision contract. Distributed supervision remains
  out of scope.
- There is no canonical `tetra.actors.actor_core_v1.evidence.v1` report or
  Actor Core v1 validator/gate.

## forbidden_expansions

- Do not implement distributed actors as part of Actor Core v1.
- Do not claim exactly-once delivery, remote zero-copy, cross-node region
  transfer, Erlang/OTP compatibility, or full actor product runtime completeness.
- Do not change Memory Core schemas, optimizer proof rules, `.t4i` schema,
  `.tobj` schema, public syntax, release process, or security signoff.
- Do not repair inherited broad-suite blockers documented in the T09/T10/T12
  safety delta docs unless a later explicit task assigns those fixes.
- Do not promote `parallelrt` prototype evidence into production scheduler
  evidence.
- Do not treat loopback distributed actor smoke as general distributed actor
  production support.

## implementation_order

1. ACT-T00: create `docs/design/actors/actor-core-v1-boundary.md`.
2. ACT-T01: define the typed local actor handle contract.
3. ACT-T02: define the typed actor message contract.
4. ACT-T03: wire ownership-transfer checking through the canonical contracts.
5. ACT-T04: bind mailbox accounting to the MemoryDomain evidence path.
6. ACT-T05: enforce bounded mailbox capacity and backpressure evidence.
7. ACT-T06: define and test deterministic actor lifecycle state transitions.
8. ACT-T07: make actor shutdown cleanup deterministic for actor-owned runtime
   resources already in scope.
9. ACT-T08: add only bounded local supervision contract support.
10. ACT-T09: add `tetra.actors.actor_core_v1.evidence.v1` report/validator.
11. ACT-T10: run focused Actor Core v1 validation, safety guards, broad delta,
    and final clean-status evidence.
