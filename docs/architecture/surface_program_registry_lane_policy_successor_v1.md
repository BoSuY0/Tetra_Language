# Surface program-registry lane-policy successor v1

## Status

This active normative successor is owned by `V1-100`. It repairs the registry
projection used by `V1-044#implementation` under Product Orchestration V92.
It preserves the Execution Kernel grammar, the Surface descriptor digest and
all completed predecessor work.

## Contradiction

The Execution Kernel grammar permits only `lanes=1`, `lanes=2`, `lanes=3` or
`lanes=4`. The Surface architecture's concrete registry fragment uses the
non-grammar token `lanes=1..4`. The current parser correctly rejects that
token. No implementation can both use the exact Surface fragment and satisfy
the exact Kernel grammar.

## Selected repair

For a Surface registry row, `lanes=N` is the maximum lane count admitted for
that entry. A job can use any nonzero lane count not greater than `N`. The
Surface entries use `lanes=4`, so each supports job lane counts one through
four. An Actor row remains exact `lanes=1`. This interpretation needs no
grammar or descriptor-digest change.

The exact LF-terminated Surface registry is:

```text
tetra.exec.program-dispatch-registry.v1
entry_count|3
entry|00000001|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=4
entry|00000002|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=4
entry|00000003|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=4
```

Its SHA-256 is
`e8117d2143d1ce4f18ea1d796c1dd4997cb5e8820b0e0222c5534350a03cfc53`.

## Normative projection

<!-- BEGIN SURFACE_PROGRAM_REGISTRY_LANE_POLICY_SUCCESSOR_V1 -->
```text
schema=tetra.surface.program-registry-lane-policy-successor.v1
decision=ADR-SURFACE-PROGRAM-REGISTRY-LANE-POLICY-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v92.json
predecessor_sha256=c80c92a30f8d8389d87d52fe74ae650c618a9af479bad235fd30d410789fe307
predecessor_source_commit=b0dcbe471fec108d3eddee813b83e32379e1cb42
task_id=V1-044
source_phase=V1-044#implementation
next_ready_phase=V1-044#implementation
kernel_registry_grammar=UNCHANGED
surface_descriptor_digest=58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2
surface_registry_lane_policy=lanes=4
surface_job_lane_rule=1_to_registry_maximum
actor_registry_lane_policy=lanes=1_exact
range_token_lanes_1_dotdot_4=FORBIDDEN
surface_registry_sha256=e8117d2143d1ce4f18ea1d796c1dd4997cb5e8820b0e0222c5534350a03cfc53
added_input=docs/architecture/surface_program_registry_lane_policy_successor_v1.md
product_output_change=NONE
focused_command_change=NONE
invalidation_source=V1-044#implementation
prior_bootstrap_trust_reusable=true
prior_product_implementation_reusable_outside_invalidation=true
prior_product_evidence_reusable=false
```
<!-- END SURFACE_PROGRAM_REGISTRY_LANE_POLICY_SUCCESSOR_V1 -->

## Invalidation

Invalidate exactly `V1-044#implementation` and its transitive phase
descendants. Preserve all implementation outside that closure.
