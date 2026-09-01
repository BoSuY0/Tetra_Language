# Control-seal seccomp validator regression snapshot successor v1

Status: `ACTIVE_NORMATIVE_SUCCESSOR`.

Decision ID:
`ADR-CONTROL-SEAL-SECCOMP-VALIDATOR-REGRESSION-SNAPSHOT-SUCCESSOR-V1`.

Owner: `V1-100` authority repair for `V1-042S`.

## 1. Exact scope

This decision succeeds
`docs/architecture/control_seal_seccomp_validator_ownership_successor_v1.md`.
It changes only how the V90 authority regression reconstructs the historical
V89 ownership contradiction. It does not change a product contract, a
seccomp bound, a task output, a producer edge, or the active phase order.

The historical schema and oracle bytes come from exact Git blobs at
`55a59813c31beecda8f7693dd5edbb30af7a8259`. The V90 regression must not read
either active output from the working tree when it checks the V89
contradiction. The current files are writable outputs of
`V1-042S.implementation_producer.0` and must be free to move from the
historical 256/2,048 bounds to the active 272/3,072 bounds.

## 2. Reproduced contradiction

The committed V90 regression reads the working-tree schema and oracle, then
requires their historical V89 values. V90 also makes those same two files
writable V1-042S outputs and requires the implementation to change those
values. A correct implementation therefore makes its own authority regression
fail. No product bytes can satisfy both requirements.

The predecessor manifest and its recorded source bytes remain immutable. The
original V90 regression source is reconstructed from the V90 authority commit
when predecessor provenance is checked. The active regression source is the
minimal successor-owned correction and reads only the two exact V89 Git blobs
for the historical assertion.

The active regression does not require the V90 renderer to report current
against successor-owned source bytes. That check is no longer applicable. It
instead verifies every V90 generated member against the immutable V90 manifest
and verifies the original regression source against its exact V90 Git blob.

## 3. Negative boundary

The authority rejects:

- a historical assertion against either active working-tree output;
- `HEAD`, an unbound branch, an uncommitted file, a mutable path, or a fallback
  commit in place of the exact V89 source commit;
- changing the V90 manifest or any V90 generated member;
- changing the V90 product ownership transfer, producer closure, caps, or
  declared outputs;
- omitting the snapshot successor from the V1-042S input and proof closure;
- broad invalidation, restamping, compatibility fallback, or a skipped
  predecessor regression.

## 4. Invalidation and continuation

Activation invalidates `V1-042S#implementation` and the same exact transitive
descendants already invalidated by V90. Completed predecessors and product
bytes outside that closure remain reusable. The sole next ready phase remains
`V1-042S#implementation`.

## 5. Normative projection

<!-- BEGIN CONTROL_SEAL_SECCOMP_VALIDATOR_REGRESSION_SNAPSHOT_SUCCESSOR_V1 -->
```text
schema=tetra.security.control-seal-seccomp-validator-regression-snapshot-successor.v1
decision=ADR-CONTROL-SEAL-SECCOMP-VALIDATOR-REGRESSION-SNAPSHOT-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v90.json
predecessor_source_commit=5bb8f137560ac0577c423f8d9cb523da91bc64ba
historical_source_commit=55a59813c31beecda8f7693dd5edbb30af7a8259
historical_schema_path=docs/contracts/release/seccomp-policy-template.v3.schema.json
historical_oracle_path=scripts/release/v1_0/verify-seccomp-program-v2.py
regression_test_path=tools/scriptstest/release_v10/product_orchestration_v90_v1_042s_seccomp_validator_ownership_successor_test.py
snapshot_transport=git_show_exact_blob
predecessor_replay=manifest_members_plus_original_test_blob
predecessor_renderer_current_check=NOT_APPLICABLE_AFTER_SOURCE_SUCCESSOR
active_output_owner=V1-042S
active_producer_command=V1-042S.implementation_producer.0
working_tree_historical_assertion=FORBIDDEN
product_contract_change=NONE
invalidation_source=V1-042S#implementation
```
<!-- END CONTROL_SEAL_SECCOMP_VALIDATOR_REGRESSION_SNAPSHOT_SUCCESSOR_V1 -->
