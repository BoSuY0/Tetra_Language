# Actor filesystem backfill phase authority successor v1

Status: active normative successor.

## Problem

Product Orchestration V112 assigns the P16 structured backfill to the
implementation phase. The backfill must bind the accepted V1-066E evidence
envelope. That envelope does not exist until V1-066E evidence completes.

The V1-077 implementation producer therefore cannot stage its declared
outputs. Its preflight rejects the absent predecessor evidence before it
creates a private stage.

## Decision

V113 preserves V112 as an immutable replay input. It moves only the P16
backfill to the evidence phase. The existing V1-077 integration command owns
the backfill. No new command ID or proof case is added.

The integration command first runs the unchanged compiler integration test.
It then validates the canonical passing V1-066E envelope and its envelope
root. It validates the filesystem contract and its six operation names.

The command writes one canonical JSON backfill with `O_EXCL` and mode `0600`.
It binds the exact predecessor and filesystem contract digests. It reads the
predecessor again before publication and rejects any byte change.

V1-077 implementation remains the next repository-local phase. Evidence and
all transitive descendants are invalidated from that phase. V113 does not
authorize a push, deployment, release, or other external publication.

## Normative projection

<!-- BEGIN ACTOR_FILESYSTEM_BACKFILL_PHASE_AUTHORITY_SUCCESSOR_V1 -->
```text
schema=tetra.v1.actor-filesystem-backfill-phase-authority-successor.v1
decision=ADR-ACTOR-FILESYSTEM-BACKFILL-PHASE-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v112.json
predecessor_sha256=8da3761823f82484775d738ad61aba9029bf53224eb7c24e54469a0539f45fac
predecessor_source_commit=04f899b9119700a2c074a3045d2b8a42304f1638
root_phase=V1-077#implementation
affected_task=V1-077
backfill_locator=reports/v1_0/actors/actor-structured-p16-backfill.json
predecessor_evidence_locator=reports/v1_0/actors/actor-structured-concurrency.json
filesystem_contract_locator=docs/contracts/actors/actor-filesystem.v1.json
backfill_availability_phase=evidence
backfill_producer_command=V1-077.integration.0
integration_argv_sha256=63d50197cb6a1ba46d865fc5513610d830b75219d823a44b20068978870a71db
repair_row_count=9
repair_row_serialization=owner<TAB>field<TAB>before<TAB>after<LF>
repair_row_set_sha256=1b75f019ca5b41a11f67ee022533fc78a8e283f50eb04d334f7c51152dd5f639
predecessor_bytes_must_remain_unchanged=true
prior_product_implementation_reusable_outside_invalidation=true
prior_product_evidence_reusable=false
external_publication_authorized=false
```
<!-- END ACTOR_FILESYSTEM_BACKFILL_PHASE_AUTHORITY_SUCCESSOR_V1 -->

## Exact repair rows

<!-- BEGIN ACTOR_FILESYSTEM_BACKFILL_PHASE_AUTHORITY_REPAIR_ROWS_V1 -->
```text
V1-077	backfill.availability_phase	implementation	evidence
V1-077	backfill.producer_command_id	V1-077.implementation_producer.0	V1-077.integration.0
V1-077	integration.0.argv_sha256	567b7c211fca2992716a1a4ab2dff065333e8190e9bde9aa55bf1fc893a90c60	63d50197cb6a1ba46d865fc5513610d830b75219d823a44b20068978870a71db
V1-077	task_graph.integration_detail_sha256	816460a32233a5327e362d4f1c448d291caa2c9bcbb72fe92338dc349fd3774f	1c7c208d3e38812881ca1c6a61b7bd528f1433b5c2762f94f80084fea0d827a5
V1-077	local_catalog.availability_phase	implementation	evidence
V1-077	proof_claim.producer_command_id	V1-077.implementation_producer.0	V1-077.integration.0
V1-077	evidence_requirement.producer_command_id	V1-077.implementation_producer.0	V1-077.integration.0
V1-077	proof_aggregate.producer_command_ids	V1-077.implementation_producer.0,V1-077.producer.0	V1-077.implementation_producer.0,V1-077.integration.0,V1-077.producer.0
V1-077	evidence_aggregate.ordered_command_ids	V1-077.implementation_producer.0,V1-077.producer.0	V1-077.implementation_producer.0,V1-077.integration.0,V1-077.producer.0
```
<!-- END ACTOR_FILESYSTEM_BACKFILL_PHASE_AUTHORITY_REPAIR_ROWS_V1 -->
