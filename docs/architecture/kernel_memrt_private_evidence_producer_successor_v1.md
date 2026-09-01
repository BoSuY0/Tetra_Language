# Kernel-to-memrt private evidence producer successor v1

Owner: `V1-100`

Immutable predecessor:

- `docs/contracts/release/v1-authority-manifest.v63.json`
- SHA-256: `064dfedcd3ac54ec1495aeaa2fabf5a12f5c5e86cb45b3857c09f2ca6b1e3534`

## Observed contradiction

V63 keeps `reports/v1_0/kernel/memrt-teardown-private.json` in the
evidence phase, but binds its command-output edge and proof claim to
`V1-042.implementation_producer.0`. The product controller therefore rejects
`V1-042#implementation` before it can create a private stage:

```text
implementation output edge "reports/v1_0/kernel/memrt-teardown-private.json" lacks a task-owned writable path
```

The private report contains restricted raw teardown proof. It is local,
mode-0600, and non-promotable. It is not an implementation output.

## Successor decision

V64 makes the minimum coherent repair:

1. Keep both kernel reports at evidence availability and consumption.
2. Keep `reports/v1_0/kernel/memrt-binding.json` bound to
   `V1-042.producer.0`.
3. Rebind `reports/v1_0/kernel/memrt-teardown-private.json` from
   `V1-042.implementation_producer.0` to `V1-042.producer.0`.
4. Recompute the private-output claim, evidence requirement, aggregate proof,
   task semantic digest, proof digest, proof-case manifest, and all references.
5. Reject any implementation-phase promotion or implementation-producer edge
   for either evidence report.

This successor does not restamp evidence. It does not add a compatibility
producer, expose private content, or publish any artifact.

## Invalidation and continuation

The source phase is `V1-042#implementation`. V64 invalidates exactly its
transitive phase descendants. It preserves bootstrap trust and every completed
implementation outside that closure. The next canonical phase remains
`V1-042#implementation`.
