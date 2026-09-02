# Native source capture artifact-size digest diagnostic authority successor

Product V164 preserves immutable Product V163 and all forty-six consumed HOST_I attempts. The V163 capture passed the exact V54 acquisition and response-override authority, then failed closed on the MarkupSafe provenance object with SOURCE_ARTIFACT_SIZE_MISMATCH after the network started. The response set and CAS stayed empty. The sealed failure identifies source SL-MARKUPSAFE-3_0_3, object AUTH-MARKUPSAFE-3_0_3-PROVENANCE, 9208 expected bytes, and 9209 received bytes. It does not emit the received SHA-256 needed to distinguish a one-byte upstream change from an unsafe or unrelated payload. The V163 capability receipt is permanently consumed. No retry is permitted.

The evidence is not sufficient for a safe MarkupSafe provenance byte-and-digest authority repair. Product V164 therefore changes only the fail-closed diagnostic. Native V55 adds the already-computed received SHA-256 to the existing public source ID, public object ID, expected byte count, and received byte count in the stage-reader size mismatch. It does not record a source URL, query value, credential, or payload byte. Native V54 stays immutable and historical. Recipe V41 and registry V40 preserve every V54 source, redirect, acceptance, payload, and authentication tuple. Every mutation remains fail closed. A future Intel attempt needs separate Product V164 authority and one fresh independently verified non-fixture receipt. AMD still waits for Intel success. No publication is authorized.

<!-- BEGIN TETRA_V1_ARTIFACT_SIZE_DIGEST_DIAGNOSTIC_AUTHORITY_SUCCESSOR_V1 -->
```text
schema=tetra.v1.native-source-capture-artifact-size-digest-diagnostic-authority-successor.v1
decision=ADR-NATIVE-SOURCE-CAPTURE-ARTIFACT-SIZE-DIGEST-DIAGNOSTIC-AUTHORITY-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v163.json
predecessor_sha256=eb4ee1326b64dde971ce8518d50e08cac6fb1d8b9d5dcc7fabf5d5220049224e
predecessor_source_commit=22b90e0a65988a12c8e4ff1e06953c9126aa8fd6
root_phase=V1-000A#evidence
capability=CAP-NATIVE-SOURCE-CAPTURE-V1
readiness=WAITING_EXTERNAL_CAPABILITY
failed_attempts=HOST_I-ATTEMPT-453023ed-5f18-47dc-964d-86651cd7af8e,HOST_I-V119-ATTEMPT-4e1cb97a-f7d5-46a3-8afc-01fa2dc1e809,HOST_I-V120-ATTEMPT-cb07b2e7-0cd4-414d-a66a-bec0743b170f,HOST_I-V121-ATTEMPT-411131b6-d228-48aa-b2f7-264baed50fdb,HOST_I-V122-ATTEMPT-7fb23c03-a3e7-4a50-bfe1-2c6ec96ec4e9,HOST_I-V123-ATTEMPT-80e86f7b-71ba-4aed-b661-7c37987ced33,HOST_I-V124-ATTEMPT-f5b009ea-85f1-4caa-8580-6a2b7ccbde3f,HOST_I-V125-ATTEMPT-222ae420-6af8-4494-9249-c6f877d8caa1,HOST_I-V126-ATTEMPT-c5322fea-cebc-4e4c-a740-6b4c7372bd24,HOST_I-V127-ATTEMPT-4b51ea1e-2fa6-4698-8228-4d5b55ea0a0d,HOST_I-V128-ATTEMPT-42ef60cd-51da-401c-bf3e-53b06d657301,HOST_I-V129-ATTEMPT-6ed8518e-a4cb-4a91-a3a7-d4376bea759b,HOST_I-V130-ATTEMPT-35dd911c-e36f-44d9-981d-56c6cb227ceb,HOST_I-V131-ATTEMPT-2a50e9ac-f068-480a-8d9d-01f3771cb34d,HOST_I-V132-ATTEMPT-715856b3-b254-4d6a-b27c-c28101b8ca61,HOST_I-V133-ATTEMPT-21c1db60-3e70-4388-b357-e2bc313a9916,HOST_I-V134-ATTEMPT-43b26d85-1b24-47a8-bd20-2fdb19a4a029,HOST_I-V135-ATTEMPT-fea9e40d-7cab-4592-b822-d567893a3d83,HOST_I-V136-ATTEMPT-0ba1ba36-6ae1-432d-803f-e336309c247f,HOST_I-V137-ATTEMPT-ac514294-c4b9-45a9-97b6-fbab2b21ac95,HOST_I-V138-ATTEMPT-dd2902af-7a1b-4092-a31b-dd676029a2c3,HOST_I-V139-ATTEMPT-88814ff9-90b5-43e1-8a74-d7600eefc6ac,HOST_I-V140-ATTEMPT-94b29684-c112-4ce3-8cd8-99b4d4b4bafd,HOST_I-V141-ATTEMPT-594f16d2-3772-4b5e-8b9e-d1983367f161,HOST_I-V142-ATTEMPT-2bfb5f92-a695-4df7-b65b-3f9804cb1ace,HOST_I-V143-ATTEMPT-9b19acc2-51b5-4d5f-a42a-797ad5a45d5f,HOST_I-V144-ATTEMPT-fa62bb1a-b56e-4da7-bff5-85f35792b7d4,HOST_I-V145-ATTEMPT-069bd9b9-7aac-4042-8955-f4a81ff612df,HOST_I-V146-ATTEMPT-0d0f9c90-be97-49cf-ad10-12437267b85c,HOST_I-V147-ATTEMPT-b0d51d9e-2895-4656-a7cd-73316e26eb48,HOST_I-V148-ATTEMPT-69715f8c-af4a-4c6c-b9aa-14368497ef35,HOST_I-V149-ATTEMPT-43e020f7-6d1f-4144-a5bf-916e34a41166,HOST_I-V150-ATTEMPT-71cb0a59-d775-46f3-83c5-1d042bafe3f7,HOST_I-V151-ATTEMPT-64dd9f07-8b08-4ffa-960b-036304fc3520,HOST_I-V152-ATTEMPT-eba0f7ce-2064-4070-92f5-86aaae604d66,HOST_I-V153-ATTEMPT-40d765ef-c92b-4dee-85f7-2e6e667a2d75,HOST_I-V154-ATTEMPT-8bfc75b4-182f-4366-9f55-bfeaf84dc420,HOST_I-V155-ATTEMPT-5e8bee95-2696-4197-9a1e-b051c2c94f63,HOST_I-V156-ATTEMPT-d7def7ff-3af4-43ae-b44d-946fc1ab09c4,HOST_I-V157-ATTEMPT-286893f6-19dc-445e-9956-8c7966e22eef,HOST_I-V158-ATTEMPT-1c832026-f732-490a-b9ce-6ab4ff6ac21d,HOST_I-V159-ATTEMPT-a70646e1-cd90-4a95-ac5c-eeeecc2d804c,HOST_I-V160-ATTEMPT-ea1f649d-131a-4ebd-8a30-e3c8d93af5b1,HOST_I-V161-ATTEMPT-2232032f-02d2-4b6f-a6f6-807b50de4195,HOST_I-V162-ATTEMPT-cd4b62aa-3e8b-4e86-ae28-ee3c02693a4c,HOST_I-V163-ATTEMPT-701b4cfe-4f8f-4d01-a7f8-cbc82eea7111
latest_failed_attempt=HOST_I-V163-ATTEMPT-701b4cfe-4f8f-4d01-a7f8-cbc82eea7111
latest_failed_capture_attempt=4d2d6e588a6bd9eb9a6e0bd5907a44aeb614a7d48b3ad0f3f5a70e62aa50b2cf
latest_failed_attempt_class=SOURCE_ARTIFACT_SIZE_MISMATCH
latest_failed_attempt_analysis=MARKUPSAFE_PROVENANCE_ARTIFACT_SIZE_AUTHORITY_STALE_RECEIVED_DIGEST_UNKNOWN
latest_failed_attempt_network=STARTED_RESPONSE_BODY_SIZE_REJECTED
latest_failed_attempt_receipt=CONSUMED
latest_failed_attempt_output=EMPTY_RESPONSE_SET_AND_CAS
latest_failed_attempt_source_id=SL-MARKUPSAFE-3_0_3
latest_failed_attempt_object_id=AUTH-MARKUPSAFE-3_0_3-PROVENANCE
latest_failed_attempt_expected_bytes=9208
latest_failed_attempt_received_bytes=9209
latest_failed_attempt_received_sha256=NOT_EMITTED
latest_failed_attempt_evidence=reports/v1_0/provenance/native-toolchain-v54/failed-attempts/HOST_I-V163-4d2d6e58-failure.json
latest_failed_attempt_evidence_sha256=ebb7bd7f8ef634874979cb406ba4abf8b45ccd48986c18a35dedf5b04b6724fa
repair_diagnostic=reports/v1_0/provenance/native-toolchain-v54/diagnostics/source-artifact-digest-diagnostic-v164.v1.json
repair_diagnostic_sha256=4ca058dbf2084c28a816760a36b548ea670b79bb37492353d4ec8f1eee01a312
repair_diagnostic_evidence_class=REPAIR_DIAGNOSIS_ONLY
native_authority=docs/architecture/native_toolchain_capsule_v55.md
native_authority_sha256=f2b6c691910226d38eccb0a5baf4c8778ca0a2773df21f00ff84175a3c188927
capture_producer=tools/cmd/capture-native-bootstrap-sources/main.go
capture_producer_sha256=db79a0d765403442af85c05ad9e3c9bd883ccf1319f076fcf51ae3bdb31609a4
capture_diagnostic_change=ADD_SANITIZED_RECEIVED_SHA256_TO_EXISTING_PUBLIC_IDS_AND_INTEGER_COUNTS
capture_acceptance_change=NONE_KEEP_V54_EXACT_FAIL_CLOSED_VALIDATION
network_authority_change=NONE
payload_authority_change=NONE
source_url_recording=FORBIDDEN
query_value_recording=FORBIDDEN
payload_byte_recording=FORBIDDEN
kit_launcher_renderer=scripts/release/v1_0/native_source_capture_kit_v55.py
kit_launcher_renderer_sha256=f984c3c37d39a288b8313dec72a11f5bf01ee8515d78ac35bab3d88b52d9395d
intel_output=reports/v1_0/provenance/native-toolchain-v55/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v55/source-amd
recipe=docs/release/v1_0/native-bootstrap-recipe.v41.json
recipe_sha256=01143b6bfa1644d03835b48b1d51d518499f6066f1acca9748378666a4d489b9
recipe_id=8afd8426659a4b85a6fba9779f2d7ff04625230f3d1dc3eed40d373d003018e9
command_registry=docs/release/v1_0/native-command-source-registry.v40.json
command_registry_id=db870389b2c04153bc16dfa2f518a800da1548568b32f0582a6fc8451513242e
destination_set_sha256=047e0353979b5efc2921d4846b5a15f25b0659c20c85dfab2086f1a06c489cfa
native_authority_change=V55_RECEIVED_DIGEST_DIAGNOSTIC_ONLY
recipe_registry_destination_change=V54_V40_V39_TO_V55_V41_V40
current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED
future_capture=SEPARATE_PRODUCT_V164_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED
amd_capture=WAIT_FOR_INTEL_SUCCESS
external_publication=NOT_AUTHORIZED
source_path_count=577
source_path_set_sha256=81d25de26ca2f290efe5b7014f0cd0dbb7894f2bbe8c680156165542613aac32
repair_row_count=7
repair_row_set_sha256=e8d5dc3623fafa28215772555e73ea9891d439897bac56ead73f4c78c79b1d2b
```
<!-- END TETRA_V1_ARTIFACT_SIZE_DIGEST_DIAGNOSTIC_AUTHORITY_SUCCESSOR_V1 -->

<!-- BEGIN TETRA_V1_ARTIFACT_SIZE_DIGEST_DIAGNOSTIC_REPAIR_ROWS_V1 -->
```text
V1-000A|capture_attempt|V163_RECEIPT_CONSUMED|V164_FRESH_RECEIPT_REQUIRED
V1-000A|capture_output|V54_FAILURE_RECEIPT_ONLY|V55_NEW_WRITE_ONLY
V1-000A|latest_capture_failure_class|MARKUPSAFE_PROVENANCE_SIZE_OBSERVED_DIGEST_UNKNOWN|SANITIZED_RECEIVED_DIGEST_DIAGNOSTIC_SUCCESSOR
V1-000A|network_state|STARTED_RESPONSE_BODY_SIZE_REJECTED|UNCHANGED_DIRECT_ANONYMOUS_HTTPS_POLICY
V1-000A|producer_diagnostic|PUBLIC_IDS_AND_INTEGER_BYTE_COUNTS|ADD_RECEIVED_SHA256
V1-000A|recipe_registry_destination|V54_RECIPE_V40_REGISTRY_V39|V55_RECIPE_V41_REGISTRY_V40
V1-000A|source_and_acceptance_authority|V54_EXACT_FAIL_CLOSED_AUTHORITY|PRESERVED_IN_V55
```
<!-- END TETRA_V1_ARTIFACT_SIZE_DIGEST_DIAGNOSTIC_REPAIR_ROWS_V1 -->
