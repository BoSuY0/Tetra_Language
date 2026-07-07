# Actor Core v1 Implementation Boundary

## Scope

Actor Core v1 is a local-only actor runtime foundation built on the pre-actor
safety checkpoint:

```text
checkpoint/pre-actor-safety-foundation-v1
```

Primary executable evidence is Linux-x64. Other targets may keep existing
unsupported or no-op behavior unless a task explicitly names them.

## Required Claims

Actor Core v1 must provide:

- local-only actor runtime behavior;
- Linux-x64 primary evidence;
- typed handles;
- typed messages;
- ownership transfer enforced before runtime send;
- bounded mailbox;
- backpressure;
- mailbox MemoryDomain accounting;
- deterministic shutdown;
- minimal supervision.

## Contract Boundaries

Typed actor handles must be compiler-owned contracts, not forgeable raw runtime
references. The contract must preserve local actor identity, message type,
generation or stale-handle evidence when present, sendability, memory-domain
binding, and deterministic digest evidence.

Typed actor messages must be compiler-owned contracts consumed by the send
checker and runtime mailbox layout. The contract must represent payload shape,
ownership mode, transfer kind, copy kind, unsafe payload facts, callable payload
facts, and deterministic digest evidence.

Ownership transfer must happen before runtime send. Borrowed/reference payloads
must reject unless explicitly copied, owned moved payloads must consume sender
access, and callable payloads must use the canonical callable contract from the
pre-actor safety foundation.

The mailbox must be bounded. Overflow or full-capacity behavior must be a stable
backpressure result or diagnostic, never overwrite a live message, and never
grow without a configured bound.

Mailbox accounting must use the existing Memory Core domain vocabulary. Actor
Core v1 may add actor-specific report or validator code, but it must not create
a duplicate memory ledger.

Shutdown and cleanup must be deterministic for actor-owned resources already in
scope. Actor Core v1 must not add a global implicit shutdown rule to user
semantics.

Minimal supervision is local only. It may use existing link, monitor, system
lane, or event-lane machinery, but it must remain bounded and must not become a
distributed supervision claim.

## Non-Claims

Actor Core v1 does not claim:

- distributed delivery;
- exactly-once delivery;
- remote zero-copy;
- cross-node region transfer;
- Erlang/OTP compatibility;
- full actor product runtime completeness;
- full task runtime redesign;
- non-Linux-x64 production actor support;
- release approval;
- security signoff.

## Forbidden Changes

Actor Core v1 must not change:

- public syntax;
- Memory Core schema;
- optimizer proof rules;
- `.t4i` schema;
- `.tobj` schema;
- release process.

Actor Core v1 must not repair inherited broad-suite blockers from the safety
delta docs unless a later approved task explicitly assigns that work.

## Evidence Gate

The final local evidence must be represented by schema:

```text
tetra.actors.actor_core_v1.evidence.v1
```

The evidence must keep `local_only=true`, `distributed_claim=false`, and must
prove typed handles, typed messages, ownership transfer, mailbox MemoryDomain
accounting, bounded mailbox behavior, backpressure, lifecycle, shutdown cleanup,
minimal local supervision, and negative tests.
