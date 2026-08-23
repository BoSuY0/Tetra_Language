# ActorSlot implementation output-phase successor v1

## Status

This active normative successor is owned by `V1-100`. It repairs the
`V1-063A#implementation` authority in Product Orchestration V96. It does not
change the ActorSlot layout, Actor lifetime rules, Runtime owner rules, or
evidence contract.

## Reproduced contradiction

V96 binds eight V1-063A source, generated-contract and product-report outputs
to `V1-063A.implementation_producer.0`. Their writable task-I/O rows and local
output catalog rows make them available only in the evidence phase. The live
product controller accepts an implementation output only when its task-owned
writable path is available in the implementation phase. It rejects V1-063A
before staging and reports that
`compiler/internal/actorsrt/actor_shadow_context_v1.go` lacks a task-owned
writable path.

The actual evidence envelope remains
`reports/v1_0/actors/actor-slot-lifetime.json`. It is produced by
`V1-063A.producer.0` after implementation and predecessor evidence.

## Selected repair

V97 changes only the eight implementation-produced rows to implementation
availability and consumption in task-I/O and to implementation availability
in the local output catalog. Ownership and command-output edges do not change.
The ActorSlot lifetime evidence report and its producer remain evidence-only.

V97 refreshes versioned selectors and recomputes the complete task, proof,
evidence-dispatch, invalidation, catalog, registry, generation and manifest
digest closure. It preserves V96 as an immutable predecessor.

## Normative projection

<!-- BEGIN ACTOR_SLOT_IMPLEMENTATION_OUTPUT_PHASE_SUCCESSOR_V1 -->
```text
schema=tetra.actor.actor-slot-implementation-output-phase-successor.v1
decision=ADR-ACTOR-SLOT-IMPLEMENTATION-OUTPUT-PHASE-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v96.json
predecessor_sha256=245d26b9e06c7742c516b87e621c5ff09701cf71e23f41e36c4fc6b68f7332b1
predecessor_source_commit=6bf8bf806b36bb87dda1268300eebab749690212
task_id=V1-063A
source_phase=V1-063A#implementation
next_ready_phase=V1-063A#implementation
implementation_producer=V1-063A.implementation_producer.0
implementation_output_count=19
repaired_output_count=8
repaired_output_1=compiler/internal/actorsrt/actor_shadow_context_v1.go
repaired_output_2=compiler/internal/actorsrt/actor_shadow_context_v1_test.go
repaired_output_3=compiler/internal/actorsrt/actor_slot_v1.go
repaired_output_4=docs/contracts/actors/actor-shadow-context-layout.v1.json
repaired_output_5=docs/contracts/actors/actor-slot-layout.v1.json
repaired_output_6=docs/contracts/actors/actor-task-owned-region-layout.v1.json
repaired_output_7=docs/contracts/actors/task-join-waiter-layout.v1.json
repaired_output_8=reports/v1_0/actors/actor-shadow-context-lifecycle.json
repaired_availability_phase=implementation
repaired_consumption_phase=implementation
evidence_report=reports/v1_0/actors/actor-slot-lifetime.json
evidence_report_phase=evidence
evidence_report_producer=V1-063A.producer.0
output_owner_change=NONE
command_output_edge_change=NONE
focused_command_change=NONE
invalidation_source=V1-063A#implementation
prior_bootstrap_trust_reusable=true
prior_product_implementation_reusable_outside_invalidation=true
prior_product_evidence_reusable=false
```
<!-- END ACTOR_SLOT_IMPLEMENTATION_OUTPUT_PHASE_SUCCESSOR_V1 -->

## Invalidation

Invalidate exactly `V1-063A#implementation` and its 169 transitive phase
descendants. Preserve every completed phase outside that 170-phase closure,
including `V1-045#implementation`, `V1-050#implementation`,
`V1-062A#implementation`, `V1-062R#implementation`,
`V1-076B#implementation` and `V1-101#implementation`. Keep
`V1-063A#implementation` as the sole repository-local ready phase.
