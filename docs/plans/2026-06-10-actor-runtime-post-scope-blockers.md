# Actor Runtime Post-Scope Production Blockers

Status: post-scope blocker ledger for Actor Runtime Production Foundation v1.

This file records what remains outside the current actor runtime production
foundation. It is not an implementation plan for this session and does not
promote the current foundation to a full production actor runtime.

## Current Foundation Boundary

Current evidence is scoped to the actor runtime production foundation:

- Linux-x64 local actor/task runtime foundation evidence.
- Linux-x64 distributed loopback runtime smoke through `actornet`.
- Actor/island ownership and typed mailbox transfer guards.
- Parallel production smoke rows and scheduler prototype evidence.
- Actor foundation gate, validator, docs, and artifact hash checks.

The current foundation still does not claim full Erlang/OTP parity, a full
production actor runtime, cluster membership, reconnect/retry production,
non-Linux distributed actor runtime support, distributed zero-copy pointer or
region transfer, official actor benchmarks, performance superiority, or a
formal race/liveness proof.

## Post-Scope Blockers

- **Blocker:** Production multi-threaded actor scheduler
  - **Current status:** Blocked. The current actor runtime is single-thread cooperative; per-core
    scheduler work is prototype/model evidence only.
  - **Required promotion evidence:** Integrated runtime scheduler implementation, actor/task
    compatibility tests, stress tests, race-enabled evidence, and validator rejection of
    prototype-only scheduler promotion.

- **Blocker:** Supervision and restart tree
  - **Current status:** Blocked. Done-actor sends return checked failure, but there is no
    supervision, linking, restart policy, mailbox drain lifecycle, or crash tree.
  - **Required promotion evidence:** Source API/spec, runtime state machine, failure propagation,
    restart semantics, lifecycle tests, docs, and release-gated evidence.

- **Blocker:** Cluster membership
  - **Current status:** Blocked. Distributed actors are bounded to Linux-x64 loopback broker
    evidence and explicitly do not provide cluster membership.
  - **Required promotion evidence:** Membership protocol, discovery or static membership model, node
    join/leave/failure semantics, partition behavior, executable multi-node evidence, and validator
    non-fake checks.

- **Blocker:** Reconnect/retry/TLS/auth
  - **Current status:** Blocked. Current distributed evidence does not claim reconnect/retry
    production, TLS, public internet routing, or authentication.
  - **Required promotion evidence:** Reconnect and retry state machine, authenticated transport, TLS
    policy, credential handling, negative security tests, broker/node compatibility evidence, and
    threat-model updates.

- **Blocker:** Non-Linux distributed runtime gates
  - **Current status:** Blocked. Non-Linux distributed actor runtime support is not claimed.
  - **Required promotion evidence:** Target-specific runtime implementation and host execution
    evidence for macOS/Windows or other promoted targets, plus same-head distributed reports and
    artifact hashes.

- **Blocker:** Distributed serialization for owned regions
  - **Current status:** Blocked. `zero_copy_move` is local typed mailbox evidence only; cross-node
    pointer or region zero-copy is not claimed.
  - **Required promotion evidence:** Serialization contract for owned regions, receiver ownership
    reconstruction, lifetime/provenance checks, negative unsafe payload cases, and distributed smoke
    evidence.

- **Blocker:** Full structured concurrency
  - **Current status:** Blocked. Current task group cancellation is cooperative and scoped; it is
    not a full actor supervision or structured-concurrency model for every blocking API.
  - **Required promotion evidence:** Unified task/actor cancellation model, parent/child lifetime
    rules, deadline propagation, resource cleanup semantics, and cross-API conformance tests.

- **Blocker:** Stronger liveness/race proof
  - **Current status:** Blocked. Current race-enabled slices and leak cleanup are bounded evidence,
    not formal or exhaustive liveness/race proof.
  - **Required promotion evidence:** Expanded race/stress matrix, liveness properties,
    starvation/fairness checks, scheduler/transport adversarial tests, and formal or
    machine-checkable proof artifacts where claimed.

- **Blocker:** Production broker deployment evidence
  - **Current status:** Blocked. `actornet` loopback broker evidence is executable, but there is no
    production deployment, operations, upgrade, availability, or hardening proof.
  - **Required promotion evidence:** Deployment profile, operational limits, observability, graceful
    upgrade/shutdown behavior, external network hardening, security review, and release-gated
    deployment smoke.

## Promotion Rule

Any future plan may promote one blocker only when it adds code/test/script or
validator evidence for that blocker and updates the public docs without
weakening the nonclaims above. A docs-only change cannot upgrade the actor
runtime foundation to a full production actor runtime.

## Source Anchors

- `docs/spec/actors.md`
- `docs/user/async_actors_guide.md`
- `docs/design/actor_region_transfer.md`
- `docs/audits/actor-runtime-production-boundary-v1.md`
- `docs/audits/actor-runtime-production-foundation-final.md`
