# Actor program registry output-phase successor v1

## Status

This active normative successor is owned by `V1-100`. It repairs the
`V1-062R#implementation` authority in Product Orchestration V94. It does not
change the Actor program-registry contract, compiler output, or evidence
contract.

## Reproduced contradiction

V94 binds `docs/contracts/actors/actor-program-registry.v1.json` to
`V1-062R.implementation_producer.0`. Its writable task-I/O row and local output
catalog make the file available only in the evidence phase. The live product
controller accepts an implementation output only when its task-owned writable
path is available in the implementation phase. It therefore rejects the ready
task before staging. The diagnostic identifies the exact contract path and
ends with `lacks a task-owned writable path`.

The contract is the immutable Actor program-registry projection produced
during implementation. It is not the generated evidence report at
`reports/v1_0/actors/actor-program-registry.json`.

## Selected repair

V95 changes only the program-registry contract row from evidence availability
and consumption to implementation availability and consumption. It makes the
same availability change in the local output catalog. Ownership remains with
`V1-062R`, and the implementation-producer edge stays unchanged. The evidence
report and its producer remain evidence-only.

V95 refreshes every versioned selector and recomputes the complete task,
proof, evidence-dispatch, catalog, registry, generation, and manifest digest
closure. It preserves V94 as an immutable predecessor.

## Normative projection

<!-- BEGIN ACTOR_PROGRAM_REGISTRY_OUTPUT_PHASE_SUCCESSOR_V1 -->
```text
schema=tetra.actor.program-registry-output-phase-successor.v1
decision=ADR-ACTOR-PROGRAM-REGISTRY-OUTPUT-PHASE-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v94.json
predecessor_sha256=4f3e0b4c50f37ce5479eaae741de497184e8bd70d4833fd9c7c174d6ca7ea32e
predecessor_source_commit=9e4908c172066ed06b1dcaa8dce7c931215e705e
task_id=V1-062R
source_phase=V1-062R#implementation
next_ready_phase=V1-062R#implementation
implementation_producer=V1-062R.implementation_producer.0
contract_output=docs/contracts/actors/actor-program-registry.v1.json
contract_availability_phase=implementation
contract_consumption_phase=implementation
evidence_report=reports/v1_0/actors/actor-program-registry.json
evidence_report_phase=evidence
output_owner=V1-062R
command_output_edge=UNCHANGED
focused_command_change=NONE
invalidation_source=V1-062R#implementation
prior_bootstrap_trust_reusable=true
prior_product_implementation_reusable_outside_invalidation=true
prior_product_evidence_reusable=false
```
<!-- END ACTOR_PROGRAM_REGISTRY_OUTPUT_PHASE_SUCCESSOR_V1 -->

## Invalidation

Invalidate exactly `V1-062R#implementation` and its 171 transitive phase
descendants. Preserve all completed phases outside that 172-phase closure,
including `V1-062A#implementation`, `V1-076B#implementation`, and
`V1-101#implementation`. Keep `V1-062R#implementation` as the sole
repository-local ready phase.
