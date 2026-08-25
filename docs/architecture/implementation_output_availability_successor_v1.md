# Implementation output controller successor

## Decision

An implementation producer can stage only private repository outputs. V107 has
88 controller-incompatible implementation edges across 22 tasks. This set
includes 62 local outputs with the wrong availability and 26 external
publication outputs bound to the wrong command.

This successor makes the 62 local outputs implementation-available. It binds
the 26 publication edges to their evidence-phase publishers. It also moves 18
external-effect paths from implementation to evidence. It preserves access
modes, output owners, commands, and publication boundaries. It invalidates the
union of the affected implementation descendant closures. It does not authorize
external publication.

<!-- BEGIN IMPLEMENTATION_OUTPUT_CONTROLLER_SUCCESSOR_V1 -->
```text
schema=tetra.v1.implementation-output-controller-successor.v1
decision=ADR-IMPLEMENTATION-OUTPUT-CONTROLLER-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v107.json
predecessor_sha256=ff6bf1c282b02d9585f880912bd91f2202f0df38a326e928b1b75a26844e16eb
predecessor_source_commit=b4442bbe654687f7a9840600df7cf192c3c0336d
controller_contract=WK-EXE-02
controller_source=tools/internal/v1roadmapexec/controller/product.go
controller_incompatible_output_count=88
affected_task_count=22
repair_row_serialization=task_id<TAB>locator<LF>
repaired_output_set_sha256=69775d136178d87327c152a00083d7b1c5b69f17190309d11662ae6d7a7b1b92
local_implementation_output_count=62
local_output_set_sha256=77ecaeb117782d4b57b8420f3e76425a9c949b181c9f9f6fd43cbf8d14ed09fb
local_task_io_availability_change=evidence->implementation
local_catalog_availability_change=evidence->implementation
publication_effect_path_count=18
publication_effect_path_set_sha256=0618dc641a8c37541cc519ddfdc7a3c64dee437e1cd3ceae310040e5a2cddc74
publication_effect_availability_change=implementation->evidence
publication_effect_consumption_change=implementation->evidence
publication_edge_rebind_count=26
publication_edge_set_sha256=7c985cf5169bf5c1bfc5bcbab3d7af2af8b40016f692315b64da512f1a5a2321
publication_edge_change=implementation_producer->tdd
publication_boundary_change=NONE
access_change=NONE
output_owner_change=NONE
focused_command_change=NONE
source_phase_count=22
next_ready_phase=V1-066A#implementation
prior_bootstrap_trust_reusable=true
prior_product_implementation_reusable_outside_invalidation=true
prior_product_evidence_reusable=false
external_publication_authorized=false
```
<!-- END IMPLEMENTATION_OUTPUT_CONTROLLER_SUCCESSOR_V1 -->

## Exact repair rows

The row digest uses the UTF-8 serialization that the normative projection
specifies. The following block is sorted by task ID and locator.

<!-- BEGIN IMPLEMENTATION_OUTPUT_CONTROLLER_REPAIR_ROWS_V1 -->
```text
V1-066A	compiler/internal/actorsrt/task_scope_io_binding_v1.go
V1-066A	compiler/internal/actorsrt/task_scope_layout_v1.go
V1-066A	docs/contracts/actors/task-result-transfer-plan.v1.json
V1-066A	docs/contracts/actors/task-scope-completion-bitmap-layout.v1.json
V1-066A	docs/contracts/actors/task-scope-io-binding-layout.v1.json
V1-066A	docs/contracts/actors/task-scope-kernel-descriptor-index.v1.json
V1-066A	docs/contracts/actors/task-scope-layout.v1.json
V1-066A	docs/contracts/actors/task-scope-membership-layout.v1.json
V1-066A	docs/contracts/actors/task-scope-source-api.v1.json
V1-067	compiler/internal/runtimeabi/actor_relations_v1.go
V1-068F	compiler/internal/buildruntime/actors/supervisor_factory_dispatch_linux_x64.go
V1-068F	compiler/internal/runtimeabi/supervisor_factory_registry_v1.go
V1-068F	docs/contracts/actors/supervisor-factory-registry.v1.json
V1-068T	compiler/internal/actorsrt/actor_terminal_abi_v1.go
V1-068T	compiler/internal/actorsrt/actor_terminal_proof_v1.go
V1-068T	compiler/internal/actorsrt/actor_terminal_proof_v1_test.go
V1-068T	compiler/internal/actorterminalabi/generate.go
V1-068T	compiler/internal/actorterminalabi/generate_test.go
V1-068T	compiler/internal/buildruntime/execkernel/actor_terminal_teardown_linux_x64.go
V1-068T	compiler/internal/buildruntime/execkernel/actor_terminal_teardown_linux_x64_test.go
V1-068T	docs/contracts/actors/actor-terminal-proof.v1.json
V1-068T	docs/contracts/actors/actor-terminal-proof.v1.schema.json
V1-069C	compiler/internal/actorbroker/native/patches/glibc/0005-relink-liveness-note.patch
V1-069C	docs/contracts/actors/actor-broker-image-closure.v1.json
V1-069C	docs/contracts/release/actor-broker-native-build.v1.schema.json
V1-069C	docs/contracts/release/actor-broker-relink.v1.schema.json
V1-069C	reports/v1_0/actor/broker-native-substrate-rehearsal.json
V1-069C	reports/v1_0/actor/broker-relink-producer.json
V1-069C	reports/v1_0/actors/actor-broker-toolchain-closure.json
V1-069C	tools/cmd/build-actor-broker-native/main.go
V1-069C	tools/cmd/validate-actor-broker-relink/main.go
V1-073A	docs/contracts/actors/remote-entry-causal-manifest.v1.schema.json
V1-073A	docs/contracts/actors/remote-semantic-execution-fixtures.v1.json
V1-073A	docs/contracts/actors/remote-semantic-execution-fixtures.v1.schema.json
V1-073A	docs/contracts/actors/remote-semantic-outcome.v1.schema.json
V1-073E	docs/contracts/actors/remote-entry-causal-manifest.v1.json
V1-074	reports/v1_0/actors/actor-broker-link.map
V1-074	reports/v1_0/actors/actor-broker-relink.json
V1-074	reports/v1_0/actors/actor-broker-selected-objects.json
V1-074	reports/v1_0/actors/actor-broker-source-offer.json
V1-074	reports/v1_0/actors/tetra-actor-broker
V1-074	reports/v1_0/actors/tetra-actor-broker-relink-v1.tar.gz
V1-075	reports/v1_0/surface/surface-drm-broker-integration.json
V1-077	reports/v1_0/actors/actor-structured-p16-backfill.json
V1-080	docs/contracts/actors/actor-program-target-note-v2.json
V1-084H	reports/v1_0/surface/surface-drm-broker-latency.json
V1-104	reports/v1_0/actor/broker-relink-independent.json
V1-104	tools/cmd/verify-actor-broker-relink-independent/main.go
V1-113	docs/release/v1_0/generated_candidate_checklist.md
V1-113	docs/release/v1_0/generated_handoff.md
V1-133	reports/v1_0/rc/<version>/reviews/architecture-review.json
V1-133	reports/v1_0/rc/<version>/reviews/release-review.json
V1-135A	reports/v1_0/rc/<version>/a7-no-go-record.json
V1-135A	reports/v1_0/rc/<version>/a7-record.json
V1-135A	reports/v1_0/rc/<version>/a7-undecided-record.json
V1-135B	publication-effect://rc/01/authorization-signature
V1-135B	publication-effect://rc/02/dual-archive-sidecar
V1-135B	publication-effect://rc/03/visibility-and-settings
V1-135B	publication-effect://rc/04/annotated-tag
V1-135B	publication-effect://rc/05/draft-release-assets
V1-135B	publication-effect://rc/06/ghcr-semantic-manifest
V1-135B	publication-effect://rc/07/oci-manifest-signature
V1-135B	publication-effect://rc/08/immutable-release-publish
V1-135B	publication-effect://rc/09/supplemental-attestations
V1-135B	reports/v1_0/rc/<version>/authenticated-destination-preflight.json
V1-135B	reports/v1_0/rc/<version>/public-receipt-archive-binding.json
V1-135B	reports/v1_0/rc/<version>/public-signed-receipt.json
V1-135B	reports/v1_0/rc/<version>/publication-authorization.json
V1-142	reports/v1_0/final/reviews/architecture-review.json
V1-142	reports/v1_0/final/reviews/release-review.json
V1-144A	reports/v1_0/final/a7-final-no-go-record.json
V1-144A	reports/v1_0/final/a7-final-record.json
V1-144A	reports/v1_0/final/a7-final-undecided-record.json
V1-144B	publication-effect://final/01/authorization-signature
V1-144B	publication-effect://final/02/dual-archive-sidecar
V1-144B	publication-effect://final/03/annotated-tag
V1-144B	publication-effect://final/04/draft-release-assets
V1-144B	publication-effect://final/05/ghcr-semantic-manifest
V1-144B	publication-effect://final/06/oci-manifest-signature
V1-144B	publication-effect://final/07/immutable-release-publish
V1-144B	publication-effect://final/08/supplemental-attestations
V1-144B	publication-effect://final/09/homebrew-tap-fast-forward
V1-144B	reports/v1_0/final/authenticated-destination-preflight.json
V1-144B	reports/v1_0/final/public-receipt-archive-binding.json
V1-144B	reports/v1_0/final/public-signed-receipt.json
V1-144B	reports/v1_0/final/publication-authorization.json
V1-145	reports/v1_0/final/release-public-projection.json
V1-146	reports/v1_0/final/offline-handoff-receipt.json
```
<!-- END IMPLEMENTATION_OUTPUT_CONTROLLER_REPAIR_ROWS_V1 -->
