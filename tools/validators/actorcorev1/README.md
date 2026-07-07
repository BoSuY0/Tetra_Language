# tools/validators/actorcorev1

Validator package for local Actor Core v1 evidence.

This boundary owns the `tetra.actors.actor_core_v1.evidence.v1` report
contract. A passing report must show the local typed-handle, typed-message,
ownership-transfer, mailbox-domain, bounded-mailbox, backpressure, lifecycle,
shutdown-cleanup, supervision, and negative-test evidence from Actor Core v1.
The report is explicitly local-only and must reject distributed actor runtime
claims.
