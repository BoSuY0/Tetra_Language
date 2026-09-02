# Native source capture live-bootstrap archive-root successor

Product V168 preserves immutable Product V167 and all fifty consumed HOST_I attempts. The V167 capture acquired the literal source set and then failed closed with CAPTURE_PLAN_EXPANSION_MISMATCH because the live-bootstrap manifest lookup omitted the authenticated GitHub archive root. The response set and CAS stayed empty. The exact preserved 627054-byte archive has SHA-256 382fc4f0b4fc6617935c6173f82260e7a705332d6e825200be90f1fa81116214. All 734 regular files are below live-bootstrap-9a268c4c39cae952b268bc86da342be2175f03d4, including its steps/manifest. The V167 capability receipt is permanently consumed. No retry is permitted.

Native V59 binds that exact archive root in the live-bootstrap derivation rule and strips it before resolving repository-relative manifest and step paths. It rejects every member outside the root and does not infer an arbitrary prefix. A focused offline replay of the exact preserved archive derived 283 rows through gcc-10.5.0. The literal source rows, archive bytes and digest, mirror, cut step, network, redirect, signer, and payload policies stay unchanged. Native V58 stays immutable and historical. Recipe V45 and registry V44 preserve every other V58 tuple. Every mismatch remains fail closed. A future Intel attempt needs separate Product V168 authority and one fresh independently verified non-fixture receipt. AMD still waits for Intel success. No publication is authorized.

<!-- BEGIN TETRA_V1_LIVE_BOOTSTRAP_ARCHIVE_ROOT_SUCCESSOR_V1 -->
```text
schema=tetra.v1.native-source-capture-live-bootstrap-archive-root-successor.v1
decision=ADR-NATIVE-SOURCE-CAPTURE-LIVE-BOOTSTRAP-ARCHIVE-ROOT-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v167.json
predecessor_sha256=290232faa1d0139e26c8414a7392bfae903b001d9c76d8f834b129077a04214b
predecessor_source_commit=c8631f37ea4458a74f267af0e0e07d5f4fca7b2e
root_phase=V1-000A#evidence
capability=CAP-NATIVE-SOURCE-CAPTURE-V1
readiness=WAITING_EXTERNAL_CAPABILITY
failed_attempts=HOST_I-ATTEMPT-453023ed-5f18-47dc-964d-86651cd7af8e,HOST_I-V119-ATTEMPT-4e1cb97a-f7d5-46a3-8afc-01fa2dc1e809,HOST_I-V120-ATTEMPT-cb07b2e7-0cd4-414d-a66a-bec0743b170f,HOST_I-V121-ATTEMPT-411131b6-d228-48aa-b2f7-264baed50fdb,HOST_I-V122-ATTEMPT-7fb23c03-a3e7-4a50-bfe1-2c6ec96ec4e9,HOST_I-V123-ATTEMPT-80e86f7b-71ba-4aed-b661-7c37987ced33,HOST_I-V124-ATTEMPT-f5b009ea-85f1-4caa-8580-6a2b7ccbde3f,HOST_I-V125-ATTEMPT-222ae420-6af8-4494-9249-c6f877d8caa1,HOST_I-V126-ATTEMPT-c5322fea-cebc-4e4c-a740-6b4c7372bd24,HOST_I-V127-ATTEMPT-4b51ea1e-2fa6-4698-8228-4d5b55ea0a0d,HOST_I-V128-ATTEMPT-42ef60cd-51da-401c-bf3e-53b06d657301,HOST_I-V129-ATTEMPT-6ed8518e-a4cb-4a91-a3a7-d4376bea759b,HOST_I-V130-ATTEMPT-35dd911c-e36f-44d9-981d-56c6cb227ceb,HOST_I-V131-ATTEMPT-2a50e9ac-f068-480a-8d9d-01f3771cb34d,HOST_I-V132-ATTEMPT-715856b3-b254-4d6a-b27c-c28101b8ca61,HOST_I-V133-ATTEMPT-21c1db60-3e70-4388-b357-e2bc313a9916,HOST_I-V134-ATTEMPT-43b26d85-1b24-47a8-bd20-2fdb19a4a029,HOST_I-V135-ATTEMPT-fea9e40d-7cab-4592-b822-d567893a3d83,HOST_I-V136-ATTEMPT-0ba1ba36-6ae1-432d-803f-e336309c247f,HOST_I-V137-ATTEMPT-ac514294-c4b9-45a9-97b6-fbab2b21ac95,HOST_I-V138-ATTEMPT-dd2902af-7a1b-4092-a31b-dd676029a2c3,HOST_I-V139-ATTEMPT-88814ff9-90b5-43e1-8a74-d7600eefc6ac,HOST_I-V140-ATTEMPT-94b29684-c112-4ce3-8cd8-99b4d4b4bafd,HOST_I-V141-ATTEMPT-594f16d2-3772-4b5e-8b9e-d1983367f161,HOST_I-V142-ATTEMPT-2bfb5f92-a695-4df7-b65b-3f9804cb1ace,HOST_I-V143-ATTEMPT-9b19acc2-51b5-4d5f-a42a-797ad5a45d5f,HOST_I-V144-ATTEMPT-fa62bb1a-b56e-4da7-bff5-85f35792b7d4,HOST_I-V145-ATTEMPT-069bd9b9-7aac-4042-8955-f4a81ff612df,HOST_I-V146-ATTEMPT-0d0f9c90-be97-49cf-ad10-12437267b85c,HOST_I-V147-ATTEMPT-b0d51d9e-2895-4656-a7cd-73316e26eb48,HOST_I-V148-ATTEMPT-69715f8c-af4a-4c6c-b9aa-14368497ef35,HOST_I-V149-ATTEMPT-43e020f7-6d1f-4144-a5bf-916e34a41166,HOST_I-V150-ATTEMPT-71cb0a59-d775-46f3-83c5-1d042bafe3f7,HOST_I-V151-ATTEMPT-64dd9f07-8b08-4ffa-960b-036304fc3520,HOST_I-V152-ATTEMPT-eba0f7ce-2064-4070-92f5-86aaae604d66,HOST_I-V153-ATTEMPT-40d765ef-c92b-4dee-85f7-2e6e667a2d75,HOST_I-V154-ATTEMPT-8bfc75b4-182f-4366-9f55-bfeaf84dc420,HOST_I-V155-ATTEMPT-5e8bee95-2696-4197-9a1e-b051c2c94f63,HOST_I-V156-ATTEMPT-d7def7ff-3af4-43ae-b44d-946fc1ab09c4,HOST_I-V157-ATTEMPT-286893f6-19dc-445e-9956-8c7966e22eef,HOST_I-V158-ATTEMPT-1c832026-f732-490a-b9ce-6ab4ff6ac21d,HOST_I-V159-ATTEMPT-a70646e1-cd90-4a95-ac5c-eeeecc2d804c,HOST_I-V160-ATTEMPT-ea1f649d-131a-4ebd-8a30-e3c8d93af5b1,HOST_I-V161-ATTEMPT-2232032f-02d2-4b6f-a6f6-807b50de4195,HOST_I-V162-ATTEMPT-cd4b62aa-3e8b-4e86-ae28-ee3c02693a4c,HOST_I-V163-ATTEMPT-701b4cfe-4f8f-4d01-a7f8-cbc82eea7111,HOST_I-V164-ATTEMPT-cc07c0ff-ee8b-48c7-8509-0f4950b8f1c8,HOST_I-V165-ATTEMPT-f681b9b7-a23d-4167-b093-c7da607903f0,HOST_I-V166-ATTEMPT-e5e86df7-bc9b-4cf3-9af5-beec5dd2848b,HOST_I-V167-ATTEMPT-4f478918-c4c2-4f61-9685-c2ffe5601154
latest_failed_attempt=HOST_I-V167-ATTEMPT-4f478918-c4c2-4f61-9685-c2ffe5601154
latest_failed_capture_attempt=bace5c4cc42ee84dac21f65731d38ff1c312c2b2ecdba023b315eb872d273c27
latest_failed_attempt_class=CAPTURE_PLAN_EXPANSION_MISMATCH
latest_failed_attempt_analysis=AUTHENTICATED_GITHUB_ARCHIVE_ROOT_WAS_NOT_STRIPPED_BEFORE_REPOSITORY_RELATIVE_MANIFEST_LOOKUP
latest_failed_attempt_network=LITERAL_CAPTURE_COMPLETED_PLAN_EXPANSION_FAILED
latest_failed_attempt_receipt=CONSUMED
latest_failed_attempt_output=EMPTY_RESPONSE_SET_AND_CAS
live_bootstrap_source_id=SL-LIVE-BOOTSTRAP-9A268C4C
live_bootstrap_archive_bytes=627054
live_bootstrap_archive_sha256=382fc4f0b4fc6617935c6173f82260e7a705332d6e825200be90f1fa81116214
live_bootstrap_archive_regular_files=734
live_bootstrap_archive_root=live-bootstrap-9a268c4c39cae952b268bc86da342be2175f03d4
live_bootstrap_manifest_path=steps/manifest
live_bootstrap_manifest_archive_path=live-bootstrap-9a268c4c39cae952b268bc86da342be2175f03d4/steps/manifest
latest_failed_attempt_evidence=reports/v1_0/provenance/native-toolchain-v58/failed-attempts/HOST_I-V167-bace5c4c-failure.json
latest_failed_attempt_evidence_sha256=cd11d7c60624aad3818913337310174509860a00eaaeb83368167c17d025628a
repair_diagnostic=reports/v1_0/provenance/native-toolchain-v58/diagnostics/live-bootstrap-archive-root-successor-v168.v1.json
repair_diagnostic_sha256=1cb175192cff5ec73d36724b2370be30b5a10a81ec62c46493796a39d4b8684e
repair_diagnostic_evidence_class=EXACT_PRESERVED_ARCHIVE_INVENTORY_AND_FOCUSED_OFFLINE_REPLAY
native_authority=docs/architecture/native_toolchain_capsule_v59.md
native_authority_sha256=cbf40d852e1354cbafbcb75dca02e88be61ef764f33c43436b93401791ad68d8
capture_producer=tools/cmd/capture-native-bootstrap-sources/main.go
capture_producer_sha256=c48df1c2e2b2cad2d0f607f95c2885dabd34f591b05a26884db7879c7d99c71d
archive_root_authority_change=ADD_EXACT_BOUND_ROOT_TO_ACTIVE_LIVE_BOOTSTRAP_RULE
archive_root_resolution=STRIP_EXACT_BOUND_ROOT_BEFORE_REPOSITORY_RELATIVE_LOOKUP
archive_root_negative_policy=REJECT_INVALID_OUTSIDE_COLLIDING_OR_EMPTY_ROOT
generic_prefix_inference=FORBIDDEN
focused_offline_replay=283_ROWS_THROUGH_GCC_10_5_0
network_authority_change=NONE
payload_authority_change=NONE_LIVE_BOOTSTRAP_ARCHIVE_BYTES_AND_DIGEST_UNCHANGED
source_url_recording=FORBIDDEN
query_value_recording=FORBIDDEN
payload_byte_recording=FORBIDDEN
kit_launcher_renderer=scripts/release/v1_0/native_source_capture_kit_v59.py
kit_launcher_renderer_sha256=39a42f9d3391af025f7bf45d007a43d6366e67d23b010e6e65a273da0ca234bf
intel_output=reports/v1_0/provenance/native-toolchain-v59/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v59/source-amd
recipe=docs/release/v1_0/native-bootstrap-recipe.v45.json
recipe_sha256=ff6cb34a2221fadfff19bf15408d0be99388121906c3009174941f8599bfe930
recipe_id=0658b0fbb9b2c2e7972ab47adf6266d3f61df5e72e411d9e85d346edc793b9a7
command_registry=docs/release/v1_0/native-command-source-registry.v44.json
command_registry_id=88e098b7eb466dbc7477231626b646577ffaa45c234d65681988f1d2c508153b
destination_set_sha256=fcc6ee233f416c97947488b395a78e17fa57626986d81b50f5da49a4cd6592bf
native_authority_change=V59_EXACT_LIVE_BOOTSTRAP_ARCHIVE_ROOT_RULE_ONLY
recipe_registry_destination_change=V58_V44_V43_TO_V59_V45_V44
current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED
future_capture=SEPARATE_PRODUCT_V168_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED
amd_capture=WAIT_FOR_INTEL_SUCCESS
external_publication=NOT_AUTHORIZED
source_path_count=643
source_path_set_sha256=0852fc282366ace7b9e51310ca48f1cd5ea27720245998e951dbbaa0cf236c46
repair_row_count=7
repair_row_set_sha256=079123d22b9cc74414b866cb125ad55b9256d98e2be49879baf0a3bf5b604963
```
<!-- END TETRA_V1_LIVE_BOOTSTRAP_ARCHIVE_ROOT_SUCCESSOR_V1 -->

<!-- BEGIN TETRA_V1_LIVE_BOOTSTRAP_ARCHIVE_ROOT_REPAIR_ROWS_V1 -->
```text
V1-000A|archive_path_resolution|REPOSITORY_RELATIVE_PATH_WITH_UNSTRIPPED_ARCHIVE_ROOT|EXACT_BOUND_ARCHIVE_ROOT_STRIPPED_FIRST
V1-000A|capture_attempt|V167_RECEIPT_CONSUMED|V168_FRESH_RECEIPT_REQUIRED
V1-000A|capture_output|V58_FAILURE_RECEIPT_ONLY|V59_NEW_WRITE_ONLY
V1-000A|latest_capture_failure_class|LIVE_BOOTSTRAP_MANIFEST_ABSENT|BOUND_ARCHIVE_ROOT_SUCCESSOR
V1-000A|network_state|LITERAL_CAPTURE_COMPLETED_PLAN_EXPANSION_FAILED|UNCHANGED_DIRECT_ANONYMOUS_HTTPS_POLICY
V1-000A|recipe_registry_destination|V58_RECIPE_V44_REGISTRY_V43|V59_RECIPE_V45_REGISTRY_V44
V1-000A|source_and_network_authority|LIVE_BOOTSTRAP_ARCHIVE_AND_MIRROR|UNCHANGED
```
<!-- END TETRA_V1_LIVE_BOOTSTRAP_ARCHIVE_ROOT_REPAIR_ROWS_V1 -->
