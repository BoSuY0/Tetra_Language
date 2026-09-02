# Actor broker final materialization phase authority successor

## Decision

V113 makes six V1-074 final broker artifacts implementation outputs. The
implementation producer cannot create them before the evidence-only toolchain
lock and V1-069C evidence exist. The declared final build command also lacks a
publication root, and the declared relink validator command uses an interface
that its V1-069C-owned validator does not implement.

This successor moves the six artifacts to evidence. V1-074 integration command
1 invokes the unchanged locked V1-069C producer in two clean roots, requires
byte-and-mode equality, and publishes the closed output set to the canonical
report root. V1-074 integration command 2 uses the existing image-closure,
relink-liveness, and ELF validator interface. V1-104 retains independent relink
archive replay authority. The focused BrokerAggregate test targets the package
that contains nonempty final materialization tests.

The successor changes no output owner. It creates no broker semantics,
toolchain bytes, archive bytes, or external publication. It invalidates from
V1-069C implementation because that task owns the final-capable producer.

<!-- BEGIN ACTOR_BROKER_FINAL_MATERIALIZATION_PHASE_AUTHORITY_SUCCESSOR_V1 -->
```text
schema=tetra.v1.actor-broker-final-materialization-phase-authority-successor.v1
decision=ADR-ACTOR-BROKER-FINAL-MATERIALIZATION-PHASE-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v113.json
predecessor_sha256=16b4b845b3b6c197c2a6023e5587d55f99b434e08bc1ebfe9fff78e62448e345
predecessor_source_commit=249ded250cb60e495ef91033258c665e52334723
root_phase=V1-069C#implementation
affected_task=V1-074
final_output_count=6
final_output_order_sha256=e1f1395c2e96a8501264007a444edbab49badedca508e7d0b327230233785c91
final_output_availability_phase=evidence
final_output_producer_command=V1-074.integration.1
tdd_argv_sha256=f000b00bbb5069f1cac02132eaebf079343fef1765a90b2d8201b9cc64d59da9
final_materialization_argv_sha256=e20bc9559d0cbefca303a7f8ccdae9a3bedfb6e4b5185978b7a834aba754303c
final_validation_argv_sha256=6d202f5ee41668804b2dc0c0e16b087a574be76c58d6ba89ea4ec7cc9d6f4dfa
locked_producer_owner=V1-069C
locked_producer_phase_parameter=TETRA_PRODUCT_PHASE
clean_root_count=2
network_policy=NO_SOCKET
independent_archive_replay_owner=V1-104
repair_row_count=37
repair_row_serialization=owner<TAB>field<TAB>before<TAB>after<LF>
repair_row_set_sha256=dfb97071d5ba1ab488f5ff3e5a3dc75e3b87a78988ccd729223ec704f416366d
prior_product_implementation_reusable_outside_invalidation=true
prior_product_evidence_reusable=false
external_publication_authorized=false
```
<!-- END ACTOR_BROKER_FINAL_MATERIALIZATION_PHASE_AUTHORITY_SUCCESSOR_V1 -->

## Exact repair rows

The rows are sorted by their four UTF-8 fields. The digest uses the serialized
rows with one tab between fields and one line feed after each row.

<!-- BEGIN ACTOR_BROKER_FINAL_MATERIALIZATION_PHASE_AUTHORITY_REPAIR_ROWS_V1 -->
```text
V1-074	catalog[reports/v1_0/actors/actor-broker-link.map].availability_phase	implementation	evidence
V1-074	catalog[reports/v1_0/actors/actor-broker-relink.json].availability_phase	implementation	evidence
V1-074	catalog[reports/v1_0/actors/actor-broker-selected-objects.json].availability_phase	implementation	evidence
V1-074	catalog[reports/v1_0/actors/actor-broker-source-offer.json].availability_phase	implementation	evidence
V1-074	catalog[reports/v1_0/actors/tetra-actor-broker-relink-v1.tar.gz].availability_phase	implementation	evidence
V1-074	catalog[reports/v1_0/actors/tetra-actor-broker].availability_phase	implementation	evidence
V1-074	evidence[reports/v1_0/actors/actor-broker-link.map].producer_command_id	V1-074.implementation_producer.0	V1-074.integration.1
V1-074	evidence[reports/v1_0/actors/actor-broker-relink.json].producer_command_id	V1-074.implementation_producer.0	V1-074.integration.1
V1-074	evidence[reports/v1_0/actors/actor-broker-selected-objects.json].producer_command_id	V1-074.implementation_producer.0	V1-074.integration.1
V1-074	evidence[reports/v1_0/actors/actor-broker-source-offer.json].producer_command_id	V1-074.implementation_producer.0	V1-074.integration.1
V1-074	evidence[reports/v1_0/actors/tetra-actor-broker-relink-v1.tar.gz].producer_command_id	V1-074.implementation_producer.0	V1-074.integration.1
V1-074	evidence[reports/v1_0/actors/tetra-actor-broker].producer_command_id	V1-074.implementation_producer.0	V1-074.integration.1
V1-074	evidence_aggregate.ordered_command_ids	V1-074.implementation_producer.0,V1-074.producer.0	V1-074.implementation_producer.0,V1-074.integration.1,V1-074.producer.0
V1-074	integration.1.argv_sha256	7c84313bac0d4d5742600f716859642c4cb96f970a2b18d2e74be0b992118474	e20bc9559d0cbefca303a7f8ccdae9a3bedfb6e4b5185978b7a834aba754303c
V1-074	integration.2.argv_sha256	983e279105ccf330e424bcb6ecd8cfbebb2ca24d774eddf1eb38ff85e477cc9a	6d202f5ee41668804b2dc0c0e16b087a574be76c58d6ba89ea4ec7cc9d6f4dfa
V1-074	output[reports/v1_0/actors/actor-broker-link.map].availability_phase	implementation	evidence
V1-074	output[reports/v1_0/actors/actor-broker-link.map].producer_command_id	V1-074.implementation_producer.0	V1-074.integration.1
V1-074	output[reports/v1_0/actors/actor-broker-relink.json].availability_phase	implementation	evidence
V1-074	output[reports/v1_0/actors/actor-broker-relink.json].producer_command_id	V1-074.implementation_producer.0	V1-074.integration.1
V1-074	output[reports/v1_0/actors/actor-broker-selected-objects.json].availability_phase	implementation	evidence
V1-074	output[reports/v1_0/actors/actor-broker-selected-objects.json].producer_command_id	V1-074.implementation_producer.0	V1-074.integration.1
V1-074	output[reports/v1_0/actors/actor-broker-source-offer.json].availability_phase	implementation	evidence
V1-074	output[reports/v1_0/actors/actor-broker-source-offer.json].producer_command_id	V1-074.implementation_producer.0	V1-074.integration.1
V1-074	output[reports/v1_0/actors/tetra-actor-broker-relink-v1.tar.gz].availability_phase	implementation	evidence
V1-074	output[reports/v1_0/actors/tetra-actor-broker-relink-v1.tar.gz].producer_command_id	V1-074.implementation_producer.0	V1-074.integration.1
V1-074	output[reports/v1_0/actors/tetra-actor-broker].availability_phase	implementation	evidence
V1-074	output[reports/v1_0/actors/tetra-actor-broker].producer_command_id	V1-074.implementation_producer.0	V1-074.integration.1
V1-074	proof[reports/v1_0/actors/actor-broker-link.map].producer_command_id	V1-074.implementation_producer.0	V1-074.integration.1
V1-074	proof[reports/v1_0/actors/actor-broker-relink.json].producer_command_id	V1-074.implementation_producer.0	V1-074.integration.1
V1-074	proof[reports/v1_0/actors/actor-broker-selected-objects.json].producer_command_id	V1-074.implementation_producer.0	V1-074.integration.1
V1-074	proof[reports/v1_0/actors/actor-broker-source-offer.json].producer_command_id	V1-074.implementation_producer.0	V1-074.integration.1
V1-074	proof[reports/v1_0/actors/tetra-actor-broker-relink-v1.tar.gz].producer_command_id	V1-074.implementation_producer.0	V1-074.integration.1
V1-074	proof[reports/v1_0/actors/tetra-actor-broker].producer_command_id	V1-074.implementation_producer.0	V1-074.integration.1
V1-074	proof_aggregate.producer_command_ids	V1-074.implementation_producer.0,V1-074.producer.0	V1-074.implementation_producer.0,V1-074.integration.1,V1-074.producer.0
V1-074	task_graph.focused_sha256	df3db07928028b41300508fa9db12f5f4e099aa94db33463f9000c476c47113b	9a5cf57ff7687697a2068fa2fb0a9612c2193acec2a4092398fd309510dcb057
V1-074	task_graph.integration_sha256	7001d8f680be71aa974f77d5e42d075cf0edf749a79dd9fb1d31dbd8dc28e245	4384ab60ae8bf17a225a761bae34f5a0900d823f0a3633d9f246595f273aa0ab
V1-074	tdd.1.argv_sha256	4d7bc4173195b1f7ae3b241379faa122238da26035f4733c73803b5b42703b3e	f000b00bbb5069f1cac02132eaebf079343fef1765a90b2d8201b9cc64d59da9
```
<!-- END ACTOR_BROKER_FINAL_MATERIALIZATION_PHASE_AUTHORITY_REPAIR_ROWS_V1 -->

## Result

V1-069C implementation is the next local phase. V1-074 implementation can run
after the producer is restaged. The six final artifacts remain closed until
their evidence predecessors exist. No external publication is authorized.
