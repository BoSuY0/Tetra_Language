# Memory numerical closure evidence pipeline successor v1

## Status

This active normative successor is owned by `V1-100`. It repairs the
`V1-045#implementation` authority in Product Orchestration V95. It does not
change the Memory runtime, Kernel runtime, numerical thresholds, or performance
measurement method.

## Reproduced contradictions

V95 binds `reports/v1_0/memory/numerical-closure.json` to
`V1-045.implementation_producer.0`, but the report is available only in the
evidence phase. The live product controller accepts an implementation output
only when its task-owned writable path is available in the implementation
phase. It rejects the ready task before staging with the diagnostic
`lacks a task-owned writable path`.

The three focused commands also use obsolete performance tool interfaces. The
calibrator command omits required `--phase`. The measurement command omits
required `--plan` and `--raw-dir`. The validator command uses unsupported
`--report-dir` instead of a campaign input. The integration command uses a
regular expression that selects no intended Kernel or Memory tests.

## Selected repair

V96 keeps the numerical and pre-Actor closure reports evidence-only. It binds
the numerical report to `V1-045.tdd.2`, which validates the measured campaign
and writes the canonical verdict through an explicit no-clobber report sink.
It adds the required absolute measurement plan as a typed task parameter. It
writes calibration and campaign inputs under `TETRA_RAW_EVIDENCE`, outside the
repository. It replaces the ineffective integration filter with the exact
affected packages and no `-run` filter.

V96 refreshes versioned selectors and recomputes the complete task, proof,
evidence-dispatch, invalidation, catalog, registry, generation, and manifest
digest closure. It preserves V95 as an immutable predecessor.

## Normative projection

<!-- BEGIN MEMORY_NUMERICAL_CLOSURE_EVIDENCE_PIPELINE_SUCCESSOR_V1 -->
```text
schema=tetra.memory.numerical-closure-evidence-pipeline-successor.v1
decision=ADR-MEMORY-NUMERICAL-CLOSURE-EVIDENCE-PIPELINE-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v95.json
predecessor_sha256=a3912848ed51821934c2972c0bafe25b78a3a7477ac4e67fd7645628f2e758dc
predecessor_source_commit=b2f74f8a73bae6003b9c8b0a457fc732b392afac
task_id=V1-045
source_phase=V1-045#implementation
next_ready_phase=V1-045#implementation
implementation_producer=V1-045.implementation_producer.0
implementation_stage_outputs=0
numerical_report=reports/v1_0/memory/numerical-closure.json
numerical_report_availability_phase=evidence
numerical_report_consumption_phase=evidence
numerical_report_producer=V1-045.tdd.2
envelope_report=reports/v1_0/kernel/pre-actor-closure.json
envelope_report_producer=V1-045.producer.0
measurement_plan_parameter=TETRA_MEMORY_MEASUREMENT_PLAN:absolute-path
raw_campaign_root=TETRA_RAW_EVIDENCE/v1-045-memory-campaign
calibration_cli=profile+phase+out
measurement_cli=profile+plan+raw-dir+out
validation_cli=profile+campaign+explicit-noclobber-report-sink
integration_selector=EXACT_PACKAGES_WITHOUT_RUN_FILTER
focused_command_change=STALE_V95_TO_CURRENT_V1_026_CLI
invalidation_source=V1-045#implementation
prior_bootstrap_trust_reusable=true
prior_product_implementation_reusable_outside_invalidation=true
prior_product_evidence_reusable=false
```
<!-- END MEMORY_NUMERICAL_CLOSURE_EVIDENCE_PIPELINE_SUCCESSOR_V1 -->

## Invalidation

Invalidate exactly `V1-045#implementation` and its 175 transitive phase
descendants. Preserve every completed phase outside that 176-phase closure,
including `V1-044#implementation`, `V1-062A#implementation`,
`V1-062R#implementation`, `V1-076B#implementation`, and
`V1-101#implementation`. Keep `V1-045#implementation` as the sole
repository-local ready phase.
