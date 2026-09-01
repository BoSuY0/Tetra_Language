# Native source capture listed redirect diagnostic authority successor

Product V148 preserves immutable Product V147 and all thirty consumed HOST_I attempts. The one V147 attempt reached the network and rejected a listed redirect identity. It emitted only a generic mismatch message. The failure receipt, empty response set, and empty CAS are sealed. The capability receipt remains permanently consumed.

The repair advances Native V38 to V39, recipe V24 to V25, and registry V23 to V24. It changes no acquisition row or redirect acceptance. The producer now emits sanitized expected and observed redirect context. A future Intel attempt needs separate Product V148 authority and one fresh independently verified non-fixture receipt. AMD still waits for Intel success. No publication is authorized.

<!-- BEGIN TETRA_V1_LISTED_REDIRECT_DIAGNOSTIC_AUTHORITY_SUCCESSOR_V1 -->
```text
schema=tetra.v1.native-source-capture-listed-redirect-diagnostic-authority-successor.v1
decision=ADR-NATIVE-SOURCE-CAPTURE-LISTED-REDIRECT-DIAGNOSTIC-AUTHORITY-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v147.json
predecessor_sha256=bd05fbcce4fff37a18e2e956d8ed67f4097ff4f6403d8399a0f9b7ffa78af036
predecessor_source_commit=1743a61595a4822d74b9d4ed09cd4399f6ee0df5
root_phase=V1-000A#evidence
capability=CAP-NATIVE-SOURCE-CAPTURE-V1
readiness=WAITING_EXTERNAL_CAPABILITY
failed_attempts=HOST_I-ATTEMPT-453023ed-5f18-47dc-964d-86651cd7af8e,HOST_I-V119-ATTEMPT-4e1cb97a-f7d5-46a3-8afc-01fa2dc1e809,HOST_I-V120-ATTEMPT-cb07b2e7-0cd4-414d-a66a-bec0743b170f,HOST_I-V121-ATTEMPT-411131b6-d228-48aa-b2f7-264baed50fdb,HOST_I-V122-ATTEMPT-7fb23c03-a3e7-4a50-bfe1-2c6ec96ec4e9,HOST_I-V123-ATTEMPT-80e86f7b-71ba-4aed-b661-7c37987ced33,HOST_I-V124-ATTEMPT-f5b009ea-85f1-4caa-8580-6a2b7ccbde3f,HOST_I-V125-ATTEMPT-222ae420-6af8-4494-9249-c6f877d8caa1,HOST_I-V126-ATTEMPT-c5322fea-cebc-4e4c-a740-6b4c7372bd24,HOST_I-V127-ATTEMPT-4b51ea1e-2fa6-4698-8228-4d5b55ea0a0d,HOST_I-V128-ATTEMPT-42ef60cd-51da-401c-bf3e-53b06d657301,HOST_I-V129-ATTEMPT-6ed8518e-a4cb-4a91-a3a7-d4376bea759b,HOST_I-V130-ATTEMPT-35dd911c-e36f-44d9-981d-56c6cb227ceb,HOST_I-V131-ATTEMPT-2a50e9ac-f068-480a-8d9d-01f3771cb34d,HOST_I-V132-ATTEMPT-715856b3-b254-4d6a-b27c-c28101b8ca61,HOST_I-V133-ATTEMPT-21c1db60-3e70-4388-b357-e2bc313a9916,HOST_I-V134-ATTEMPT-43b26d85-1b24-47a8-bd20-2fdb19a4a029,HOST_I-V135-ATTEMPT-fea9e40d-7cab-4592-b822-d567893a3d83,HOST_I-V136-ATTEMPT-0ba1ba36-6ae1-432d-803f-e336309c247f,HOST_I-V137-ATTEMPT-ac514294-c4b9-45a9-97b6-fbab2b21ac95,HOST_I-V138-ATTEMPT-dd2902af-7a1b-4092-a31b-dd676029a2c3,HOST_I-V139-ATTEMPT-88814ff9-90b5-43e1-8a74-d7600eefc6ac,HOST_I-V140-ATTEMPT-94b29684-c112-4ce3-8cd8-99b4d4b4bafd,HOST_I-V141-ATTEMPT-594f16d2-3772-4b5e-8b9e-d1983367f161,HOST_I-V142-ATTEMPT-2bfb5f92-a695-4df7-b65b-3f9804cb1ace,HOST_I-V143-ATTEMPT-9b19acc2-51b5-4d5f-a42a-797ad5a45d5f,HOST_I-V144-ATTEMPT-fa62bb1a-b56e-4da7-bff5-85f35792b7d4,HOST_I-V145-ATTEMPT-069bd9b9-7aac-4042-8955-f4a81ff612df,HOST_I-V146-ATTEMPT-0d0f9c90-be97-49cf-ad10-12437267b85c,HOST_I-V147-ATTEMPT-b0d51d9e-2895-4656-a7cd-73316e26eb48
latest_failed_attempt=HOST_I-V147-ATTEMPT-b0d51d9e-2895-4656-a7cd-73316e26eb48
latest_failed_attempt_class=SOURCE_SIGNATURE_INVALID
latest_failed_attempt_analysis=LISTED_REDIRECT_IDENTITY_MISMATCH_CONTEXT_ABSENT
latest_failed_attempt_network=STARTED_REDIRECT_REJECTED
latest_failed_attempt_receipt=CONSUMED
latest_failed_attempt_output=FAILURE_RECEIPT_ONLY
latest_failed_attempt_evidence=reports/v1_0/provenance/native-toolchain-v38/failed-attempts/HOST_I-V147-4dbda6d0-failure.json
latest_failed_attempt_evidence_sha256=11a6cdfeca92e4fea5a4b8511cb819c4f546ddd33cfb9889ded0519896c7ba75
repair_diagnostic=reports/v1_0/provenance/native-toolchain-v38/diagnostics/listed-redirect-identity-mismatch-v148.v1.json
repair_diagnostic_sha256=d1dbba1dc9949749fb2d6c0a55140789baa9a8aa2c6f8eb1667892eafac6f584
native_authority=docs/architecture/native_toolchain_capsule_v39.md
native_authority_sha256=9d10be4425b14fec9ec354db40b2e550ff606281f410aa2ca193ce135e67daeb
capture_producer=tools/cmd/capture-native-bootstrap-sources/main.go
capture_producer_sha256=a234f4be3db6044baccd951e3f5ca9e03d0a92c36ce231ce24d96aa8a2d073b0
capture_diagnostic_change=SANITIZED_LISTED_REDIRECT_EXPECTED_AND_OBSERVED_CONTEXT
capture_acceptance_change=NONE_KEEP_EXACT_FAIL_CLOSED_VALIDATION
kit_launcher_renderer=scripts/release/v1_0/native_source_capture_kit_v39.py
kit_launcher_renderer_sha256=1a4b3d7d9f9d9f877a5b0e4545aa005881c4d7020406a5bae79a62109c5b4e53
intel_output=reports/v1_0/provenance/native-toolchain-v39/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v39/source-amd
recipe=docs/release/v1_0/native-bootstrap-recipe.v25.json
recipe_sha256=a6eb2592d0cb9d2f0cb801ba93399d7a62a8ae0d8947c816c784a2aec9f70127
recipe_id=1cf3a66185a15f375455757ecbe3dc1aa9046450aafbad433491ca708cca1339
command_registry=docs/release/v1_0/native-command-source-registry.v24.json
command_registry_id=f10b95027385c23092c8a194775bd57c9dc9094359da5b222d5038f59f546cc0
destination_set_sha256=99aacbfabf782d1830dd1783c3813101197fe6f66d666fce0bf914ff5a3ca98a
native_authority_change=V39_LISTED_REDIRECT_DIAGNOSTIC_SUCCESSOR
recipe_registry_destination_change=V38_V24_V23_TO_V39_V25_V24
current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED
future_capture=SEPARATE_PRODUCT_V148_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED
amd_capture=WAIT_FOR_INTEL_SUCCESS
external_publication=NOT_AUTHORIZED
source_path_count=321
source_path_set_sha256=c21ec52d7cc40876d408d95efda73adf2fe1fcd9d04a7d6c0337b13972d03f90
repair_row_count=7
repair_row_set_sha256=5b9bb0e245fe3e6a6044c4216cc634b3b9215a6f0b8ec16e8900a0c1336b2e6b
```
<!-- END TETRA_V1_LISTED_REDIRECT_DIAGNOSTIC_AUTHORITY_SUCCESSOR_V1 -->

<!-- BEGIN TETRA_V1_LISTED_REDIRECT_DIAGNOSTIC_REPAIR_ROWS_V1 -->
```text
V1-000A|capture_attempt|V147_RECEIPT_CONSUMED|V148_FRESH_RECEIPT_REQUIRED
V1-000A|capture_output|V38_FAILURE_RECEIPT_ONLY|V39_NEW_WRITE_ONLY
V1-000A|latest_capture_failure_class|LISTED_REDIRECT_IDENTITY_MISMATCH_CONTEXT_ABSENT|DIAGNOSTIC_CAPABLE_SUCCESSOR
V1-000A|network_state|STARTED_REDIRECT_REJECTED|UNCHANGED_DIRECT_ANONYMOUS_HTTPS_POLICY
V1-000A|producer_diagnostic|GENERIC_LISTED_REDIRECT_MISMATCH|SANITIZED_EXPECTED_AND_OBSERVED_CONTEXT
V1-000A|recipe_registry_destination|V38_RECIPE_V24_REGISTRY_V23|V39_RECIPE_V25_REGISTRY_V24
V1-000A|redirect_acceptance|EXACT_FAIL_CLOSED|UNCHANGED
```
<!-- END TETRA_V1_LISTED_REDIRECT_DIAGNOSTIC_REPAIR_ROWS_V1 -->
