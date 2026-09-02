# Native source capture Wayland SigV4 response-overrides authority successor

Product V150 preserves immutable Product V149 and all thirty-two consumed HOST_I attempts. The one V149 attempt reached the network and rejected Wayland redirect ordinal 1 although its visible tuple equals the frozen tuple. V40 reported no user information or fragment, plus eight unique query keys whose sanitized key-set digest exactly matches the six core SigV4 keys and the two signed response override keys. The failure receipt, empty response set, and empty CAS are sealed. The capability receipt remains permanently consumed.

The repair advances Native V40 to V41, recipe V26 to V27, and registry V25 to V26. It preserves every acquisition row and visible redirect tuple. It accepts only the exact Wayland object-storage tuple with either the existing strict six-key AWS SigV4 V1 query or the strict eight-key profile. The latter profile adds only a safe content disposition and an allowlisted archive content type. Every other query, user information, fragment, or tuple stays fail closed. No query value is recorded. A future Intel attempt needs separate Product V150 authority and one fresh independently verified non-fixture receipt. AMD still waits for Intel success. No publication is authorized.

<!-- BEGIN TETRA_V1_WAYLAND_SIGV4_RESPONSE_OVERRIDES_AUTHORITY_SUCCESSOR_V1 -->
```text
schema=tetra.v1.native-source-capture-wayland-sigv4-response-overrides-authority-successor.v1
decision=ADR-NATIVE-SOURCE-CAPTURE-WAYLAND-SIGV4-RESPONSE-OVERRIDES-AUTHORITY-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v149.json
predecessor_sha256=74050f876283ab1e3b8bacbdf27540b6b7ad143b829cd7b0b37a0e1408de127c
predecessor_source_commit=5dce23406a652464fb2577e258aa357b7891ab25
root_phase=V1-000A#evidence
capability=CAP-NATIVE-SOURCE-CAPTURE-V1
readiness=WAITING_EXTERNAL_CAPABILITY
failed_attempts=HOST_I-ATTEMPT-453023ed-5f18-47dc-964d-86651cd7af8e,HOST_I-V119-ATTEMPT-4e1cb97a-f7d5-46a3-8afc-01fa2dc1e809,HOST_I-V120-ATTEMPT-cb07b2e7-0cd4-414d-a66a-bec0743b170f,HOST_I-V121-ATTEMPT-411131b6-d228-48aa-b2f7-264baed50fdb,HOST_I-V122-ATTEMPT-7fb23c03-a3e7-4a50-bfe1-2c6ec96ec4e9,HOST_I-V123-ATTEMPT-80e86f7b-71ba-4aed-b661-7c37987ced33,HOST_I-V124-ATTEMPT-f5b009ea-85f1-4caa-8580-6a2b7ccbde3f,HOST_I-V125-ATTEMPT-222ae420-6af8-4494-9249-c6f877d8caa1,HOST_I-V126-ATTEMPT-c5322fea-cebc-4e4c-a740-6b4c7372bd24,HOST_I-V127-ATTEMPT-4b51ea1e-2fa6-4698-8228-4d5b55ea0a0d,HOST_I-V128-ATTEMPT-42ef60cd-51da-401c-bf3e-53b06d657301,HOST_I-V129-ATTEMPT-6ed8518e-a4cb-4a91-a3a7-d4376bea759b,HOST_I-V130-ATTEMPT-35dd911c-e36f-44d9-981d-56c6cb227ceb,HOST_I-V131-ATTEMPT-2a50e9ac-f068-480a-8d9d-01f3771cb34d,HOST_I-V132-ATTEMPT-715856b3-b254-4d6a-b27c-c28101b8ca61,HOST_I-V133-ATTEMPT-21c1db60-3e70-4388-b357-e2bc313a9916,HOST_I-V134-ATTEMPT-43b26d85-1b24-47a8-bd20-2fdb19a4a029,HOST_I-V135-ATTEMPT-fea9e40d-7cab-4592-b822-d567893a3d83,HOST_I-V136-ATTEMPT-0ba1ba36-6ae1-432d-803f-e336309c247f,HOST_I-V137-ATTEMPT-ac514294-c4b9-45a9-97b6-fbab2b21ac95,HOST_I-V138-ATTEMPT-dd2902af-7a1b-4092-a31b-dd676029a2c3,HOST_I-V139-ATTEMPT-88814ff9-90b5-43e1-8a74-d7600eefc6ac,HOST_I-V140-ATTEMPT-94b29684-c112-4ce3-8cd8-99b4d4b4bafd,HOST_I-V141-ATTEMPT-594f16d2-3772-4b5e-8b9e-d1983367f161,HOST_I-V142-ATTEMPT-2bfb5f92-a695-4df7-b65b-3f9804cb1ace,HOST_I-V143-ATTEMPT-9b19acc2-51b5-4d5f-a42a-797ad5a45d5f,HOST_I-V144-ATTEMPT-fa62bb1a-b56e-4da7-bff5-85f35792b7d4,HOST_I-V145-ATTEMPT-069bd9b9-7aac-4042-8955-f4a81ff612df,HOST_I-V146-ATTEMPT-0d0f9c90-be97-49cf-ad10-12437267b85c,HOST_I-V147-ATTEMPT-b0d51d9e-2895-4656-a7cd-73316e26eb48,HOST_I-V148-ATTEMPT-69715f8c-af4a-4c6c-b9aa-14368497ef35,HOST_I-V149-ATTEMPT-43e020f7-6d1f-4144-a5bf-916e34a41166
latest_failed_attempt=HOST_I-V149-ATTEMPT-43e020f7-6d1f-4144-a5bf-916e34a41166
latest_failed_attempt_class=SOURCE_SIGNATURE_INVALID
latest_failed_attempt_analysis=EIGHT_UNIQUE_QUERY_KEYS_MATCH_SIGV4_RESPONSE_OVERRIDE_PROFILE
latest_failed_attempt_network=STARTED_REDIRECT_REJECTED
latest_failed_attempt_receipt=CONSUMED
latest_failed_attempt_output=FAILURE_RECEIPT_ONLY
latest_failed_attempt_evidence=reports/v1_0/provenance/native-toolchain-v40/failed-attempts/HOST_I-V149-d68f596f-failure.json
latest_failed_attempt_evidence_sha256=af41eeb33130e9e4eea07351e8359e99ce8b80ceb3610cbcff676449daee4b19
repair_diagnostic=reports/v1_0/provenance/native-toolchain-v40/diagnostics/wayland-sigv4-response-overrides-v150.v1.json
repair_diagnostic_sha256=250d8f9d23075257396a410bdff8343f776e1bd7b3a84d0901074fca386765f0
native_authority=docs/architecture/native_toolchain_capsule_v41.md
native_authority_sha256=1e2fddae0d7e21bf59a960a607c2c95168ed71e4eddab7b17a910c20e7529dae
capture_producer=tools/cmd/capture-native-bootstrap-sources/main.go
capture_producer_sha256=915096d5760811e0fd429b2bb61689a68f09ef78bb0d9a8ecf00a3267e5a4a6a
capture_diagnostic_change=SANITIZED_EIGHT_KEY_RESPONSE_OVERRIDE_PROFILE_WITHOUT_VALUES
capture_acceptance_change=EXACT_WAYLAND_TUPLE_PLUS_STRICT_SIGV4_RESPONSE_OVERRIDES
kit_launcher_renderer=scripts/release/v1_0/native_source_capture_kit_v41.py
kit_launcher_renderer_sha256=98f4bbe7d48b2607390f56d8c849affbe4c4f14f97abbfe8e1d55a77ca8ad314
intel_output=reports/v1_0/provenance/native-toolchain-v41/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v41/source-amd
recipe=docs/release/v1_0/native-bootstrap-recipe.v27.json
recipe_sha256=7cfffd323c6b4c0e931ea77188f1b6cbaf5f3f597ea89600027309b77b64caa4
recipe_id=2b6b24f591722efd0cbdf37265aeafcd1a918ea6f7f3de2b9bceea96316fd49d
command_registry=docs/release/v1_0/native-command-source-registry.v26.json
command_registry_id=f43fa7a107105b51a855ae4fa75140f4bca4e11047a606c5d33b121d1aeffcc3
destination_set_sha256=59576f8dcb5cb08e36e7b5f8a7eef7db09074a78d458e8fde5d79d8de290fa2d
native_authority_change=V41_WAYLAND_SIGV4_RESPONSE_OVERRIDES_SUCCESSOR
recipe_registry_destination_change=V40_V26_V25_TO_V41_V27_V26
current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED
future_capture=SEPARATE_PRODUCT_V150_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED
amd_capture=WAIT_FOR_INTEL_SUCCESS
external_publication=NOT_AUTHORIZED
source_path_count=353
source_path_set_sha256=b38b204d077cfd80556a9095cfffd32a54249f325c605b2130621366b26e4013
repair_row_count=7
repair_row_set_sha256=a40bec87f7d83a704252158a218fcf14cdaaa12738595c5f5d69da8fddded83d
```
<!-- END TETRA_V1_WAYLAND_SIGV4_RESPONSE_OVERRIDES_AUTHORITY_SUCCESSOR_V1 -->

<!-- BEGIN TETRA_V1_WAYLAND_SIGV4_RESPONSE_OVERRIDES_REPAIR_ROWS_V1 -->
```text
V1-000A|capture_attempt|V149_RECEIPT_CONSUMED|V150_FRESH_RECEIPT_REQUIRED
V1-000A|capture_output|V40_FAILURE_RECEIPT_ONLY|V41_NEW_WRITE_ONLY
V1-000A|latest_capture_failure_class|STRICT_SIGV4_SIX_KEY_REJECTS_OBSERVED_EIGHT_KEY_OVERRIDES|STRICT_WAYLAND_SIGV4_RESPONSE_OVERRIDES_SUCCESSOR
V1-000A|network_state|STARTED_REDIRECT_REJECTED|UNCHANGED_DIRECT_ANONYMOUS_HTTPS_POLICY
V1-000A|producer_diagnostic|SANITIZED_QUERY_PROFILE_COUNTS_AND_KEY_SET|SANITIZED_EIGHT_KEY_RESPONSE_OVERRIDE_PROFILE
V1-000A|recipe_registry_destination|V40_RECIPE_V26_REGISTRY_V25|V41_RECIPE_V27_REGISTRY_V26
V1-000A|redirect_acceptance|EXACT_WAYLAND_TUPLE_PLUS_STRICT_AWS_SIGV4_V1|EXACT_WAYLAND_TUPLE_PLUS_STRICT_SIGV4_RESPONSE_OVERRIDES
```
<!-- END TETRA_V1_WAYLAND_SIGV4_RESPONSE_OVERRIDES_REPAIR_ROWS_V1 -->
