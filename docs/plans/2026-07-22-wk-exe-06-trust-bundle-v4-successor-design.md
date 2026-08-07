# WK-EXE-06 trust-input bundle V4 successor design

Status: `DECIDED` under the implementation prompt's delegated counterexample
rule.

## Provenance and counterexample

The current implementation prompt is SHA-256
`e570dab374a49991f658a2bb5e39a2971013617bd909b102647a9ccb11275ef4`.
It requires the one-way dependency chain
`BootstrapTrustInputsV1 -> BootstrapTrustBundleV2 ->
BootstrapFreezeReceiptV2 -> acquire-validated BOOTSTRAP_TRUST_READY`.

Execution-kernel V3, SHA-256
`8690d10a376181d9ba47966a8b12ff91d851224f6d8ee837f17710719c14767e`,
was already published with a different contract: a prepared freeze receipt is
captured into an evidence envelope and a separate runtime V1 receipt activates
dispatch. Rewriting those V3 bytes would invalidate historical replay and
violate version identity. Treating the runtime V1 receipt as the required V2
pointer would silently substitute a different protocol.

## Selected versioned successor

Preserve V2 and V3 byte-for-byte for historical replay and make
execution-kernel V4 the sole current producer contract. V4 retains the
already-correct 51/33/1 verification policy and replaces the active freeze
shape with these ordered types:

1. `BootstrapTrustInputsV1` records exactly six generation-bound members in
   this order: source ledger file, capsule manifest file, verification report
   file, proof-engine vector digest, immutable mutation-corpus evidence, and
   capsule tree.
2. `BootstrapTrustBundleV2` binds the canonical trust-input document digest,
   trust-input root, source commit, and execution generation.
3. `BootstrapFreezeReceiptV2` is the only activation pointer. It binds the
   final bundle digest, trust-input root, proof-seal digest, generation,
   release sequence 1, acquire sequence 2, `BOOTSTRAP_TRUST_READY`, and
   `product_dispatch_enabled=true`.

The bundle and receipt are forbidden as trust-input members. A producer writes
and hashes the immutable members, writes and hashes the canonical bundle,
fsyncs the bundle and its parent directory, and only then atomically replaces
and fsyncs the pointer under the exclusive activation lock. A consumer obtains
the shared lock and validates the pointer, bundle, trust-input manifest, proof
seal, and every transitive file/tree digest before dispatch.

## Renderer and migration contract

The renderer exposes three explicit path roles:
`capture_member`, `capture_output`, and
`post_capture_activation_pointer`. Their publication order is strict and the
pointer role may never appear in a capture output set. Active task-I/O, graph
boundary, evidence, proof, schema inventory, JSON resolution, authority
registry, and digest projections use execution-kernel V4. Historical V2 and V3
schema paths remain in the authority inventory but cannot authorize current
production.

WK-EXE-01..05 immutable evidence is replayed, not regenerated, while its source
and producer digests remain unchanged. The proof seal therefore retains
`task_id=WK-EXE-05`: it attests the accepted predecessor raw receipt. The
`proof-engine-vector:WK-EXE-06` trust-input row binds that agreed predecessor
vector into the new activation generation; it does not relabel or recapture
historical evidence. WK-EXE-06 must regenerate all affected freeze artifacts
and acquire-validate the new pointer before V1-000A can become ready.

## Rejected alternatives

- Rewriting V3 in place breaks digest-bound historical replay.
- Keeping the post-capture runtime V1 receipt fails the prompt's exact V2
  pointer contract.
- Including either bundle or activation pointer in the captured member set
  recreates a backward digest edge.
- Publishing the pointer without durable bundle and parent-directory state can
  expose authority that is not recoverable after a crash.
- Accepting a producer PASS or an unlocked receipt read bypasses the required
  transitive acquire validation.

## Required evidence

Focused schema/model tests, Go and isolated-Python proof agreement, claim-blind
seal verification, reordered/duplicate/future-member negatives, bundle/input/
generation/sequence drift negatives, pointer-order crash tests, `go test
-race`, `go vet`, renderer transaction validation, and a fresh WK-EXE-06
release/acquire replay must all pass on one clean integration commit.
