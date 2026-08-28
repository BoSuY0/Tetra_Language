# Native source capture Wayland SigV4 redirect authority successor

Product V149 preserves immutable Product V148 and all thirty-one consumed HOST_I attempts. The one V148 attempt reached the network and rejected Wayland redirect ordinal 1 although its visible tuple equals the frozen tuple. V39 did not report the remaining user-information, fragment, or query component. The failure receipt, empty response set, and empty CAS are sealed. The capability receipt remains permanently consumed.

The repair advances Native V39 to V40, recipe V25 to V26, and registry V24 to V25. It preserves every acquisition row and visible redirect tuple. It accepts only the exact Wayland object-storage tuple with a strict AWS SigV4 V1 query shape. Every other query, user information, fragment, or tuple stays fail closed. The diagnostic adds safe query-shape data without query values. A future Intel attempt needs separate Product V149 authority and one fresh independently verified non-fixture receipt. AMD still waits for Intel success. No publication is authorized.

<!-- BEGIN TETRA_V1_WAYLAND_SIGV4_REDIRECT_AUTHORITY_SUCCESSOR_V1 -->
```text
schema=tetra.v1.native-source-capture-wayland-sigv4-redirect-authority-successor.v1
decision=ADR-NATIVE-SOURCE-CAPTURE-WAYLAND-SIGV4-REDIRECT-AUTHORITY-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v148.json
predecessor_sha256=911c16f30d9b510aa5abb1d90c5dc5caac0a21902e399ce8d2a288a3609fea9b
predecessor_source_commit=f0e09178b2a1e64c5197a9522d6b58384a55096c
root_phase=V1-000A#evidence
capability=CAP-NATIVE-SOURCE-CAPTURE-V1
readiness=WAITING_EXTERNAL_CAPABILITY
failed_attempts=HOST_I-ATTEMPT-453023ed-5f18-47dc-964d-86651cd7af8e,HOST_I-V119-ATTEMPT-4e1cb97a-f7d5-46a3-8afc-01fa2dc1e809,HOST_I-V120-ATTEMPT-cb07b2e7-0cd4-414d-a66a-bec0743b170f,HOST_I-V121-ATTEMPT-411131b6-d228-48aa-b2f7-264baed50fdb,HOST_I-V122-ATTEMPT-7fb23c03-a3e7-4a50-bfe1-2c6ec96ec4e9,HOST_I-V123-ATTEMPT-80e86f7b-71ba-4aed-b661-7c37987ced33,HOST_I-V124-ATTEMPT-f5b009ea-85f1-4caa-8580-6a2b7ccbde3f,HOST_I-V125-ATTEMPT-222ae420-6af8-4494-9249-c6f877d8caa1,HOST_I-V126-ATTEMPT-c5322fea-cebc-4e4c-a740-6b4c7372bd24,HOST_I-V127-ATTEMPT-4b51ea1e-2fa6-4698-8228-4d5b55ea0a0d,HOST_I-V128-ATTEMPT-42ef60cd-51da-401c-bf3e-53b06d657301,HOST_I-V129-ATTEMPT-6ed8518e-a4cb-4a91-a3a7-d4376bea759b,HOST_I-V130-ATTEMPT-35dd911c-e36f-44d9-981d-56c6cb227ceb,HOST_I-V131-ATTEMPT-2a50e9ac-f068-480a-8d9d-01f3771cb34d,HOST_I-V132-ATTEMPT-715856b3-b254-4d6a-b27c-c28101b8ca61,HOST_I-V133-ATTEMPT-21c1db60-3e70-4388-b357-e2bc313a9916,HOST_I-V134-ATTEMPT-43b26d85-1b24-47a8-bd20-2fdb19a4a029,HOST_I-V135-ATTEMPT-fea9e40d-7cab-4592-b822-d567893a3d83,HOST_I-V136-ATTEMPT-0ba1ba36-6ae1-432d-803f-e336309c247f,HOST_I-V137-ATTEMPT-ac514294-c4b9-45a9-97b6-fbab2b21ac95,HOST_I-V138-ATTEMPT-dd2902af-7a1b-4092-a31b-dd676029a2c3,HOST_I-V139-ATTEMPT-88814ff9-90b5-43e1-8a74-d7600eefc6ac,HOST_I-V140-ATTEMPT-94b29684-c112-4ce3-8cd8-99b4d4b4bafd,HOST_I-V141-ATTEMPT-594f16d2-3772-4b5e-8b9e-d1983367f161,HOST_I-V142-ATTEMPT-2bfb5f92-a695-4df7-b65b-3f9804cb1ace,HOST_I-V143-ATTEMPT-9b19acc2-51b5-4d5f-a42a-797ad5a45d5f,HOST_I-V144-ATTEMPT-fa62bb1a-b56e-4da7-bff5-85f35792b7d4,HOST_I-V145-ATTEMPT-069bd9b9-7aac-4042-8955-f4a81ff612df,HOST_I-V146-ATTEMPT-0d0f9c90-be97-49cf-ad10-12437267b85c,HOST_I-V147-ATTEMPT-b0d51d9e-2895-4656-a7cd-73316e26eb48,HOST_I-V148-ATTEMPT-69715f8c-af4a-4c6c-b9aa-14368497ef35
latest_failed_attempt=HOST_I-V148-ATTEMPT-69715f8c-af4a-4c6c-b9aa-14368497ef35
latest_failed_attempt_class=SOURCE_SIGNATURE_INVALID
latest_failed_attempt_analysis=VISIBLE_TUPLE_EQUAL_HIDDEN_COMPONENT_UNKNOWN
latest_failed_attempt_network=STARTED_REDIRECT_REJECTED
latest_failed_attempt_receipt=CONSUMED
latest_failed_attempt_output=FAILURE_RECEIPT_ONLY
latest_failed_attempt_evidence=reports/v1_0/provenance/native-toolchain-v39/failed-attempts/HOST_I-V148-6350a49c-failure.json
latest_failed_attempt_evidence_sha256=b539c87811bd7be1656e7912e97f1af9c39c93425ee2176b0023f1577a32c12e
repair_diagnostic=reports/v1_0/provenance/native-toolchain-v39/diagnostics/wayland-sigv4-redirect-query-v149.v1.json
repair_diagnostic_sha256=8c65ed311bec59b004a064dcfc8152d3b0c649012c0b546ae004b9be144b3ab5
native_authority=docs/architecture/native_toolchain_capsule_v40.md
native_authority_sha256=f974f6767a9469314ec6a4b859a2a0c2ff970cf1e24606ff39eb4df965d3ac22
capture_producer=tools/cmd/capture-native-bootstrap-sources/main.go
capture_producer_sha256=32905e726a42bfa53243eda04bcbda460a0a87869224e93322d462de37ea2f81
capture_diagnostic_change=SANITIZED_HIDDEN_COMPONENT_QUERY_SHAPE_WITHOUT_VALUES
capture_acceptance_change=EXACT_WAYLAND_TUPLE_PLUS_STRICT_AWS_SIGV4_V1_QUERY
kit_launcher_renderer=scripts/release/v1_0/native_source_capture_kit_v40.py
kit_launcher_renderer_sha256=1af8211c708c0c6cbb9d4c05dde42d7ee2fbf6c707d1313dd8952f840d395ef0
intel_output=reports/v1_0/provenance/native-toolchain-v40/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v40/source-amd
recipe=docs/release/v1_0/native-bootstrap-recipe.v26.json
recipe_sha256=cad95d61c58ad7789f2b0c84065031f66fcaa8447c83978faa72144895eadafe
recipe_id=4bc261a0b41e1b400355b0b2b84ae2672c6114a1346aa86deda1fa3cbaed55c9
command_registry=docs/release/v1_0/native-command-source-registry.v25.json
command_registry_id=312b264c576a2d320bc23b85ea1a37f58585441d059a00b701f5ded99462b7bb
destination_set_sha256=7d740c7f917e5267440ed62dfcd3b0e11047f92dcb49997482433d73ed4e9f1b
native_authority_change=V40_WAYLAND_SIGV4_REDIRECT_SUCCESSOR
recipe_registry_destination_change=V39_V25_V24_TO_V40_V26_V25
current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED
future_capture=SEPARATE_PRODUCT_V149_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED
amd_capture=WAIT_FOR_INTEL_SUCCESS
external_publication=NOT_AUTHORIZED
source_path_count=337
source_path_set_sha256=d3e9eea8f22abb458bdb5b3e73e22d8cc34fd47ff5aa6767addce661485a6fda
repair_row_count=7
repair_row_set_sha256=05603c776b95ae5665ac3207afec83c03247022c2a595d457f63004be9bfffcd
```
<!-- END TETRA_V1_WAYLAND_SIGV4_REDIRECT_AUTHORITY_SUCCESSOR_V1 -->

<!-- BEGIN TETRA_V1_WAYLAND_SIGV4_REDIRECT_REPAIR_ROWS_V1 -->
```text
V1-000A|capture_attempt|V148_RECEIPT_CONSUMED|V149_FRESH_RECEIPT_REQUIRED
V1-000A|capture_output|V39_FAILURE_RECEIPT_ONLY|V40_NEW_WRITE_ONLY
V1-000A|latest_capture_failure_class|LISTED_REDIRECT_VISIBLE_TUPLE_EQUAL_HIDDEN_COMPONENT_UNKNOWN|STRICT_WAYLAND_SIGV4_SUCCESSOR
V1-000A|network_state|STARTED_REDIRECT_REJECTED|UNCHANGED_DIRECT_ANONYMOUS_HTTPS_POLICY
V1-000A|producer_diagnostic|VISIBLE_TUPLE_ONLY|SANITIZED_HIDDEN_COMPONENT_SHAPE
V1-000A|recipe_registry_destination|V39_RECIPE_V25_REGISTRY_V24|V40_RECIPE_V26_REGISTRY_V25
V1-000A|redirect_acceptance|NON_GITHUB_QUERY_REJECTED|EXACT_WAYLAND_TUPLE_PLUS_STRICT_AWS_SIGV4_V1
```
<!-- END TETRA_V1_WAYLAND_SIGV4_REDIRECT_REPAIR_ROWS_V1 -->
