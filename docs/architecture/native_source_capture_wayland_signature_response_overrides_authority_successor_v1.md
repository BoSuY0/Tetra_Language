# Native source capture Wayland signature response-override authority successor

Product V153 preserves immutable Product V152 and all thirty-five consumed HOST_I attempts. The V152 attempt reached the exact second redirect for SIG-WAYLAND-1_25 and rejected its eight-key response-override query because Native V43 classified the signature query as OTHER. The failure receipt, empty response set, and empty CAS are sealed. The capability receipt remains permanently consumed. Its attempt authority was HOST_I-V152-ATTEMPT-eba0f7ce-2064-4070-92f5-86aaae604d66.

The repair advances Native V43 to V44, recipe V29 to V30, and registry V28 to V29. It preserves every acquisition row and authentication object. It accepts only the exact second signature redirect tuple with the strict eight-key AWS SigV4 fields, exact optional signature filename, and exact application/octet-stream set. Duplicate, missing, extra, malformed, archive-filename, other-filename, source, path, host, status, user-information, and fragment mutations stay fail closed. The archive response-override profile is unchanged. The signature payload must still match its frozen size and SHA-256 and pass OpenPGP verification. A future Intel attempt needs separate Product V153 authority and one fresh independently verified non-fixture receipt. AMD still waits for Intel success. No publication is authorized.

<!-- BEGIN TETRA_V1_WAYLAND_SIGNATURE_RESPONSE_OVERRIDES_AUTHORITY_SUCCESSOR_V1 -->
```text
schema=tetra.v1.native-source-capture-wayland-signature-response-overrides-authority-successor.v1
decision=ADR-NATIVE-SOURCE-CAPTURE-WAYLAND-SIGNATURE-RESPONSE-OVERRIDES-AUTHORITY-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v152.json
predecessor_sha256=bd731c65f09754962f31538e2e4841622fc47f0fe7fef7f7cbbe80afc293423e
predecessor_source_commit=ad67c23cfd8ca99c3154f1cb963b8b1eb78fe095
root_phase=V1-000A#evidence
capability=CAP-NATIVE-SOURCE-CAPTURE-V1
readiness=WAITING_EXTERNAL_CAPABILITY
failed_attempts=HOST_I-ATTEMPT-453023ed-5f18-47dc-964d-86651cd7af8e,HOST_I-V119-ATTEMPT-4e1cb97a-f7d5-46a3-8afc-01fa2dc1e809,HOST_I-V120-ATTEMPT-cb07b2e7-0cd4-414d-a66a-bec0743b170f,HOST_I-V121-ATTEMPT-411131b6-d228-48aa-b2f7-264baed50fdb,HOST_I-V122-ATTEMPT-7fb23c03-a3e7-4a50-bfe1-2c6ec96ec4e9,HOST_I-V123-ATTEMPT-80e86f7b-71ba-4aed-b661-7c37987ced33,HOST_I-V124-ATTEMPT-f5b009ea-85f1-4caa-8580-6a2b7ccbde3f,HOST_I-V125-ATTEMPT-222ae420-6af8-4494-9249-c6f877d8caa1,HOST_I-V126-ATTEMPT-c5322fea-cebc-4e4c-a740-6b4c7372bd24,HOST_I-V127-ATTEMPT-4b51ea1e-2fa6-4698-8228-4d5b55ea0a0d,HOST_I-V128-ATTEMPT-42ef60cd-51da-401c-bf3e-53b06d657301,HOST_I-V129-ATTEMPT-6ed8518e-a4cb-4a91-a3a7-d4376bea759b,HOST_I-V130-ATTEMPT-35dd911c-e36f-44d9-981d-56c6cb227ceb,HOST_I-V131-ATTEMPT-2a50e9ac-f068-480a-8d9d-01f3771cb34d,HOST_I-V132-ATTEMPT-715856b3-b254-4d6a-b27c-c28101b8ca61,HOST_I-V133-ATTEMPT-21c1db60-3e70-4388-b357-e2bc313a9916,HOST_I-V134-ATTEMPT-43b26d85-1b24-47a8-bd20-2fdb19a4a029,HOST_I-V135-ATTEMPT-fea9e40d-7cab-4592-b822-d567893a3d83,HOST_I-V136-ATTEMPT-0ba1ba36-6ae1-432d-803f-e336309c247f,HOST_I-V137-ATTEMPT-ac514294-c4b9-45a9-97b6-fbab2b21ac95,HOST_I-V138-ATTEMPT-dd2902af-7a1b-4092-a31b-dd676029a2c3,HOST_I-V139-ATTEMPT-88814ff9-90b5-43e1-8a74-d7600eefc6ac,HOST_I-V140-ATTEMPT-94b29684-c112-4ce3-8cd8-99b4d4b4bafd,HOST_I-V141-ATTEMPT-594f16d2-3772-4b5e-8b9e-d1983367f161,HOST_I-V142-ATTEMPT-2bfb5f92-a695-4df7-b65b-3f9804cb1ace,HOST_I-V143-ATTEMPT-9b19acc2-51b5-4d5f-a42a-797ad5a45d5f,HOST_I-V144-ATTEMPT-fa62bb1a-b56e-4da7-bff5-85f35792b7d4,HOST_I-V145-ATTEMPT-069bd9b9-7aac-4042-8955-f4a81ff612df,HOST_I-V146-ATTEMPT-0d0f9c90-be97-49cf-ad10-12437267b85c,HOST_I-V147-ATTEMPT-b0d51d9e-2895-4656-a7cd-73316e26eb48,HOST_I-V148-ATTEMPT-69715f8c-af4a-4c6c-b9aa-14368497ef35,HOST_I-V149-ATTEMPT-43e020f7-6d1f-4144-a5bf-916e34a41166,HOST_I-V150-ATTEMPT-71cb0a59-d775-46f3-83c5-1d042bafe3f7,HOST_I-V151-ATTEMPT-64dd9f07-8b08-4ffa-960b-036304fc3520,HOST_I-V152-ATTEMPT-eba0f7ce-2064-4070-92f5-86aaae604d66
latest_failed_attempt=HOST_I-V152-ATTEMPT-eba0f7ce-2064-4070-92f5-86aaae604d66
latest_failed_attempt_class=SOURCE_SIGNATURE_INVALID
latest_failed_attempt_analysis=WAYLAND_SIGNATURE_SECOND_REDIRECT_RESPONSE_OVERRIDE_PROFILE_MISMATCH
latest_failed_attempt_network=STARTED_REDIRECT_REJECTED
latest_failed_attempt_receipt=CONSUMED
latest_failed_attempt_output=FAILURE_RECEIPT_ONLY
latest_failed_attempt_evidence=reports/v1_0/provenance/native-toolchain-v43/failed-attempts/HOST_I-V152-c1ef04b7-failure.json
latest_failed_attempt_evidence_sha256=cfc7ac4ed523f694e20c1ae7152e4d2ccf2d22405571af969141621e7376e109
repair_diagnostic=reports/v1_0/provenance/native-toolchain-v43/diagnostics/wayland-signature-response-overrides-v153.v1.json
repair_diagnostic_sha256=4218691c98d17ef0102343f7682828366a60584a29b8323955649b073ae3d924
native_authority=docs/architecture/native_toolchain_capsule_v44.md
native_authority_sha256=a3aaac7fc88196dfa80296cc615465c1cf35a02d4d5c118f368ea018bc84d91d
capture_producer=tools/cmd/capture-native-bootstrap-sources/main.go
capture_producer_sha256=21d27183e570ca7396360716dc5c4ffd541b32e1d1268cf8f22ee31ffa674a89
capture_diagnostic_change=CLASSIFY_EXACT_SIGNATURE_AWS_SIGV4_RESPONSE_OVERRIDE_PROFILE_WITHOUT_VALUES
capture_acceptance_change=EXACT_SIGNATURE_RESPONSE_OVERRIDE_PROFILE_ONLY
kit_launcher_renderer=scripts/release/v1_0/native_source_capture_kit_v44.py
kit_launcher_renderer_sha256=d31136e1a42bf1c50c2fa3fd0d78fafad5eef1a953f356d508a4d99d572b3b7d
intel_output=reports/v1_0/provenance/native-toolchain-v44/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v44/source-amd
recipe=docs/release/v1_0/native-bootstrap-recipe.v30.json
recipe_sha256=e7387afe909bc7672ad4f4c25554d03100e9608f7c343518eda2957caaa56e55
recipe_id=03f258b3c211ea60e421f79cb63ec02415425df097c137189d7f6b5e72e6fe6b
command_registry=docs/release/v1_0/native-command-source-registry.v29.json
command_registry_id=0849067bc9b6b9dfabe0e8befe4eea3a88b48bda3e01247dc9a5cc50154710b8
destination_set_sha256=0527d555cb3323f979218229985f9e9dd19f00fa88921bcdd71c1e60f1877bfb
native_authority_change=V44_WAYLAND_SIGNATURE_RESPONSE_OVERRIDES_SUCCESSOR
recipe_registry_destination_change=V43_V29_V28_TO_V44_V30_V29
current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED
future_capture=SEPARATE_PRODUCT_V153_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED
amd_capture=WAIT_FOR_INTEL_SUCCESS
external_publication=NOT_AUTHORIZED
source_path_count=401
source_path_set_sha256=b4ac76f54f1d202913b6c3439d6dc61d712d8854e5b214d39f040e5dad52727b
repair_row_count=7
repair_row_set_sha256=03a6b9ee9694902511471a3d5fd19dfb6a589d1dbaaa55440d571a598eed01b6
```
<!-- END TETRA_V1_WAYLAND_SIGNATURE_RESPONSE_OVERRIDES_AUTHORITY_SUCCESSOR_V1 -->

<!-- BEGIN TETRA_V1_WAYLAND_SIGNATURE_RESPONSE_OVERRIDES_REPAIR_ROWS_V1 -->
```text
V1-000A|capture_attempt|V152_RECEIPT_CONSUMED|V153_FRESH_RECEIPT_REQUIRED
V1-000A|capture_output|V43_FAILURE_RECEIPT_ONLY|V44_NEW_WRITE_ONLY
V1-000A|latest_capture_failure_class|WAYLAND_SIGNATURE_RESPONSE_OVERRIDE_PROFILE_MISMATCH|STRICT_WAYLAND_SIGNATURE_RESPONSE_OVERRIDE_SUCCESSOR
V1-000A|network_state|STARTED_REDIRECT_REJECTED|UNCHANGED_DIRECT_ANONYMOUS_HTTPS_POLICY
V1-000A|producer_diagnostic|SIGNATURE_RESPONSE_OVERRIDE_PROFILE_OTHER|EXACT_SIGNATURE_AWS_SIGV4_RESPONSE_OVERRIDE_PROFILE
V1-000A|recipe_registry_destination|V43_RECIPE_V29_REGISTRY_V28|V44_RECIPE_V30_REGISTRY_V29
V1-000A|redirect_acceptance|SIGNATURE_QUERY_PROFILE_OTHER|EXACT_SIGNATURE_RESPONSE_OVERRIDE_PROFILE_ONLY
```
<!-- END TETRA_V1_WAYLAND_SIGNATURE_RESPONSE_OVERRIDES_REPAIR_ROWS_V1 -->
