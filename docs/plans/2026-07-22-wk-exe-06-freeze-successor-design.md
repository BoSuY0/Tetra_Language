# WK-EXE-06 cycle-free freeze successor design

Status: approved by the implementation prompt's delegated counterexample rule.

## Observed counterexamples

The active sixteen-output transaction decision requires exactly 51 exception
checkpoints, 33 pre-pointer process-death checkpoints, and one post-pointer
death case. The historical execution-kernel v2 schema instead fixes 48/31/1.

`BootstrapFreezeReceiptV1` also requires the final bootstrap trust-bundle
digest while the canonical capture envelope includes that receipt in its own
ordered output digest set. Satisfying both relations requires an unbounded hash
fixed point, which P40 explicitly forbids.

## Considered designs

1. Search for a SHA-256 fixed point. Rejected: unbounded, not guaranteed to
   terminate, and forbidden by P40.
2. Reinterpret `bootstrap_trust_bundle_sha256` as a pre-capture semantic hash
   without changing the schema. Rejected: the field would have two incompatible
   meanings and stale consumers could silently accept the wrong object.
3. Introduce a versioned receipt and an explicit two-stage binding. Selected.

## Selected contract

Historical execution-kernel v2 bytes remain immutable. Execution-kernel v3
adds `BootstrapFreezeReceiptV2`, updates the verification and transaction
counts to 51/33/1, and makes v3 the active WK-EXE-06 runtime schema.

The V2 freeze receipt replaces the cyclic final-bundle field with
`bootstrap_generation_commitment_sha256`. The commitment is:

```text
SHA256(
  "tetra-bootstrap-generation-commitment-v2\0" ||
  raw32(source_digest_ledger_sha256) ||
  raw32(tool_capsule_sha256) ||
  raw32(verification_report_sha256) ||
  raw32(engine_vector_root_sha256))
```

The capture envelope then binds the exact V2 receipt and every other declared
WK-EXE-06 output. Its `envelope_root_sha256` is the final bootstrap trust-bundle
digest. After both proof engines agree and the claim-blind seal passes, the
controller emits a runtime-only `BootstrapTrustReadyReceiptV1` that binds the
capture envelope root, proof-seal root, generation commitment, and release /
acquire sequence. V1-000A must acquire-validate that runtime receipt; neither
the static plan nor the pre-capture receipt predicts the final envelope hash.

## Compatibility and migration

- Historical v2 schema and WK-EXE-01..05 evidence stay byte-identical.
- Active WK-EXE-06 producers reject V1 freeze receipts and 48/31 reports.
- The existing declared freeze-receipt locator is retained as a transport path;
  its JSON `schema` identity is V2 and active readers dispatch by schema, never
  by filename.
- The historical generated proof projection remains a documented stale
  authoring nonclaim. Runtime acceptance requires the v3 schema, V2 receipt,
  both independent engine verdicts, and the post-seal trust-ready receipt.
- Any change to the commitment domain, field order, count inventory, or
  release/acquire rule requires another versioned successor.

## Failure behavior

Reject V1 receipt submission, 48/31 count substitution, missing or duplicate
commitment components, malformed lower-hex digests, receipt/envelope mismatch,
engine divergence, seal mismatch, release before seal, repeated release,
acquire before release, and cross-generation reuse. A failure grants no product
dispatch authority and preserves prior immutable evidence.

## Verification

1. Preserve the exact v2 schema digest.
2. Validate v3 as canonical Draft 2020-12 JSON with 51/33/1 constants.
3. Prove the V2 receipt has no final trust-bundle digest field.
4. Cross-check generation commitment vectors in Go and isolated Python.
5. Exercise negative receipt, count, engine, seal, release/acquire, and replay
   cases before the positive WK-EXE-06 flow.
