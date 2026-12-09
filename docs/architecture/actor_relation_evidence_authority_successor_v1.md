# Actor relation evidence authority successor v1

Status: active normative successor for Product Orchestration V109.

## Decision

Product Orchestration V108 binds the V1-067 integration command to one
positional `${TETRA_REPORT}` argument. The bound smoke script accepts only the
two-argument `--report-dir DIR` form. V1-067 also makes `actor.monitor` affine,
but the bound validator requires the predecessor non-consuming source spelling.
Both bound paths are read-only inputs in V108. Therefore, the V108 command set
cannot pass without filesystem-contract drift.

V109 preserves V108. It changes only these V1-067 paths into task-owned,
implementation-available outputs:

1. `scripts/release/actor-system-messages-linux-x64-smoke.sh`
2. `tools/internal/repocmd/validate-actor-system-messages`

The smoke script can then accept the already-authorized positional report path,
run the relation contract checks, and resume the intentional evidence stop in
generated runtime binaries. The validator can require the affine monitor
surface and the generated relation contracts. No external publication is
authorized.

## Canonical projection

<!-- BEGIN ACTOR_RELATION_EVIDENCE_AUTHORITY_SUCCESSOR_V1 -->
```text
schema=tetra.v1.actor-relation-evidence-authority-successor.v1
decision=ADR-ACTOR-RELATION-EVIDENCE-AUTHORITY-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v108.json
predecessor_sha256=04c89e2e43c407fec33584dae50d3f100ac119e7ae5f3f468a5e1388bc5b8b37
predecessor_source_commit=bfa7891e7b26a87f31a0ff967d11e9b778063368
affected_task=V1-067
affected_phase=V1-067#implementation
repair_output_count=2
repair_output_serialization=kind<TAB>locator<LF>
repair_output_set_sha256=1e09761f0a761e90278c52dc088f13fdf2f36308371966144952b989fdf6f871
access_change=read->read_write
output_owner_change=null->V1-067
producer_closure_change=add:V1-067
role_change=existing_read->existing_modify
implementation_edge_change=add:V1-067.implementation_producer.0
publication_boundary=PRIVATE_STAGE_BEFORE_INTEGRATION
focused_command_change=NONE
integration_argv_change=NONE
external_publication_authorized=false
```
<!-- END ACTOR_RELATION_EVIDENCE_AUTHORITY_SUCCESSOR_V1 -->

<!-- BEGIN ACTOR_RELATION_EVIDENCE_AUTHORITY_REPAIR_ROWS_V1 -->
```text
file	scripts/release/actor-system-messages-linux-x64-smoke.sh
directory	tools/internal/repocmd/validate-actor-system-messages
```
<!-- END ACTOR_RELATION_EVIDENCE_AUTHORITY_REPAIR_ROWS_V1 -->
