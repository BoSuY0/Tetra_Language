# Actor static ABI output-phase successor v1

## Status

This active normative successor is owned by `V1-100`. It repairs the
`V1-062A#implementation` authority in Product Orchestration V93. It does not
change the Actor language, static ABI, compiler output, or evidence contract.

## Reproduced contradiction

V93 binds `docs/contracts/actors/actor-static-abi.v1.json` to
`V1-062A.implementation_producer.0`. Its writable task-I/O row and local
output catalog make the file available only in the evidence phase. The live
product controller accepts an implementation output only when its task-owned
writable path is available in the implementation phase. It therefore rejects
the ready task before staging. The diagnostic identifies the exact contract
path and ends with `lacks a task-owned writable path`.

The contract is the compiler-static ABI projection produced during
implementation. It is not the generated evidence report at
`reports/v1_0/actors/actor-static-abi.json`.

## Selected repair

V94 changes only the static ABI contract row from evidence availability and
consumption to implementation availability and consumption. It makes the
same availability change in the local output catalog. Ownership remains with
`V1-062A`, and the implementation-producer edge stays unchanged. The evidence
report and its producer remain evidence-only.

V94 refreshes every versioned selector and recomputes the complete task,
proof, evidence-dispatch, catalog, registry, generation, and manifest digest
closure. It preserves V93 as an immutable predecessor.

## Normative projection

<!-- BEGIN ACTOR_STATIC_ABI_OUTPUT_PHASE_SUCCESSOR_V1 -->
```text
schema=tetra.actor.static-abi-output-phase-successor.v1
decision=ADR-ACTOR-STATIC-ABI-OUTPUT-PHASE-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v93.json
predecessor_sha256=6291924309cf9b7b034587f0a36c69ab96bab615c3dff69644b579066bdfda4d
predecessor_source_commit=a1e5df862c7285e29b7f81003d1d314d7839bb10
task_id=V1-062A
source_phase=V1-062A#implementation
next_ready_phase=V1-062A#implementation
implementation_producer=V1-062A.implementation_producer.0
contract_output=docs/contracts/actors/actor-static-abi.v1.json
contract_availability_phase=implementation
contract_consumption_phase=implementation
evidence_report=reports/v1_0/actors/actor-static-abi.json
evidence_report_phase=evidence
output_owner=V1-062A
command_output_edge=UNCHANGED
focused_command_change=NONE
invalidation_source=V1-062A#implementation
prior_bootstrap_trust_reusable=true
prior_product_implementation_reusable_outside_invalidation=true
prior_product_evidence_reusable=false
```
<!-- END ACTOR_STATIC_ABI_OUTPUT_PHASE_SUCCESSOR_V1 -->

## Invalidation

Invalidate exactly `V1-062A#implementation` and its 173 transitive phase
descendants. Preserve all completed phases outside that 174-phase closure,
including `V1-076B#implementation`. Keep `V1-062A#implementation` as the sole
repository-local ready phase.
