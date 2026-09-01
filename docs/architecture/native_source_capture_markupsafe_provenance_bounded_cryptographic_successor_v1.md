# Native source capture MarkupSafe provenance bounded cryptographic successor

Product V166 preserves immutable Product V165 and all forty-eight consumed HOST_I attempts. The V165 capture failed closed on the MarkupSafe provenance object with SOURCE_ARTIFACT_SIZE_MISMATCH after the network started. The response set and CAS stayed empty. The sealed failure identifies source SL-MARKUPSAFE-3_0_3, object AUTH-MARKUPSAFE-3_0_3-PROVENANCE, 9209 expected bytes, and a 9210-byte diagnostic prefix with SHA-256 0ab9c9e2a6c31699ad6d3d910386fef9fae0eeff4e0b45a186e5e6407296f388. The reader captured only expected bytes plus one. The complete response byte count and digest are unknown, so exact rebinding to the diagnostic prefix is unsafe. The V165 capability receipt is permanently consumed. No retry is permitted.

Native V57 captures the complete provenance response under a 16 MiB maximum and records its actual byte count and SHA-256 in CAS evidence. It requires the exact canonical stable-core SHA-256 9a5673890f36887ec0f26e7d3875fcdd7f53e96519ab1f0f9556cd7d3f8e911b after removing only the dynamic Rekor inclusionProof. The inclusionProof remains mandatory and must pass the pinned Rekor checkpoint and inclusion-path checks. The full DSSE, signed Rekor entry, Fulcio chain, certificate transparency, publisher identity, and exact source subject checks remain mandatory. The source ID, object ID, PyPI origin and path, source archive bytes and digest, publisher, trust root, network, and redirect policies stay unchanged. Native V56 stays immutable and historical. Recipe V43 and registry V42 preserve every other V56 tuple. Every mismatch remains fail closed. A future Intel attempt needs separate Product V166 authority and one fresh independently verified non-fixture receipt. AMD still waits for Intel success. No publication is authorized.

<!-- BEGIN TETRA_V1_MARKUPSAFE_PROVENANCE_BOUNDED_CRYPTOGRAPHIC_SUCCESSOR_V1 -->
```text
schema=tetra.v1.native-source-capture-markupsafe-provenance-bounded-cryptographic-successor.v1
decision=ADR-NATIVE-SOURCE-CAPTURE-MARKUPSAFE-PROVENANCE-BOUNDED-CRYPTOGRAPHIC-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v165.json
predecessor_sha256=434d2a23e246b9479f1c869eb7581d9ed82d733f5ad41913d5de16dd8989d77f
predecessor_source_commit=a1afefd1437f98e10e44ace976cf173629845e5a
root_phase=V1-000A#evidence
capability=CAP-NATIVE-SOURCE-CAPTURE-V1
readiness=WAITING_EXTERNAL_CAPABILITY
failed_attempts=HOST_I-ATTEMPT-453023ed-5f18-47dc-964d-86651cd7af8e,HOST_I-V119-ATTEMPT-4e1cb97a-f7d5-46a3-8afc-01fa2dc1e809,HOST_I-V120-ATTEMPT-cb07b2e7-0cd4-414d-a66a-bec0743b170f,HOST_I-V121-ATTEMPT-411131b6-d228-48aa-b2f7-264baed50fdb,HOST_I-V122-ATTEMPT-7fb23c03-a3e7-4a50-bfe1-2c6ec96ec4e9,HOST_I-V123-ATTEMPT-80e86f7b-71ba-4aed-b661-7c37987ced33,HOST_I-V124-ATTEMPT-f5b009ea-85f1-4caa-8580-6a2b7ccbde3f,HOST_I-V125-ATTEMPT-222ae420-6af8-4494-9249-c6f877d8caa1,HOST_I-V126-ATTEMPT-c5322fea-cebc-4e4c-a740-6b4c7372bd24,HOST_I-V127-ATTEMPT-4b51ea1e-2fa6-4698-8228-4d5b55ea0a0d,HOST_I-V128-ATTEMPT-42ef60cd-51da-401c-bf3e-53b06d657301,HOST_I-V129-ATTEMPT-6ed8518e-a4cb-4a91-a3a7-d4376bea759b,HOST_I-V130-ATTEMPT-35dd911c-e36f-44d9-981d-56c6cb227ceb,HOST_I-V131-ATTEMPT-2a50e9ac-f068-480a-8d9d-01f3771cb34d,HOST_I-V132-ATTEMPT-715856b3-b254-4d6a-b27c-c28101b8ca61,HOST_I-V133-ATTEMPT-21c1db60-3e70-4388-b357-e2bc313a9916,HOST_I-V134-ATTEMPT-43b26d85-1b24-47a8-bd20-2fdb19a4a029,HOST_I-V135-ATTEMPT-fea9e40d-7cab-4592-b822-d567893a3d83,HOST_I-V136-ATTEMPT-0ba1ba36-6ae1-432d-803f-e336309c247f,HOST_I-V137-ATTEMPT-ac514294-c4b9-45a9-97b6-fbab2b21ac95,HOST_I-V138-ATTEMPT-dd2902af-7a1b-4092-a31b-dd676029a2c3,HOST_I-V139-ATTEMPT-88814ff9-90b5-43e1-8a74-d7600eefc6ac,HOST_I-V140-ATTEMPT-94b29684-c112-4ce3-8cd8-99b4d4b4bafd,HOST_I-V141-ATTEMPT-594f16d2-3772-4b5e-8b9e-d1983367f161,HOST_I-V142-ATTEMPT-2bfb5f92-a695-4df7-b65b-3f9804cb1ace,HOST_I-V143-ATTEMPT-9b19acc2-51b5-4d5f-a42a-797ad5a45d5f,HOST_I-V144-ATTEMPT-fa62bb1a-b56e-4da7-bff5-85f35792b7d4,HOST_I-V145-ATTEMPT-069bd9b9-7aac-4042-8955-f4a81ff612df,HOST_I-V146-ATTEMPT-0d0f9c90-be97-49cf-ad10-12437267b85c,HOST_I-V147-ATTEMPT-b0d51d9e-2895-4656-a7cd-73316e26eb48,HOST_I-V148-ATTEMPT-69715f8c-af4a-4c6c-b9aa-14368497ef35,HOST_I-V149-ATTEMPT-43e020f7-6d1f-4144-a5bf-916e34a41166,HOST_I-V150-ATTEMPT-71cb0a59-d775-46f3-83c5-1d042bafe3f7,HOST_I-V151-ATTEMPT-64dd9f07-8b08-4ffa-960b-036304fc3520,HOST_I-V152-ATTEMPT-eba0f7ce-2064-4070-92f5-86aaae604d66,HOST_I-V153-ATTEMPT-40d765ef-c92b-4dee-85f7-2e6e667a2d75,HOST_I-V154-ATTEMPT-8bfc75b4-182f-4366-9f55-bfeaf84dc420,HOST_I-V155-ATTEMPT-5e8bee95-2696-4197-9a1e-b051c2c94f63,HOST_I-V156-ATTEMPT-d7def7ff-3af4-43ae-b44d-946fc1ab09c4,HOST_I-V157-ATTEMPT-286893f6-19dc-445e-9956-8c7966e22eef,HOST_I-V158-ATTEMPT-1c832026-f732-490a-b9ce-6ab4ff6ac21d,HOST_I-V159-ATTEMPT-a70646e1-cd90-4a95-ac5c-eeeecc2d804c,HOST_I-V160-ATTEMPT-ea1f649d-131a-4ebd-8a30-e3c8d93af5b1,HOST_I-V161-ATTEMPT-2232032f-02d2-4b6f-a6f6-807b50de4195,HOST_I-V162-ATTEMPT-cd4b62aa-3e8b-4e86-ae28-ee3c02693a4c,HOST_I-V163-ATTEMPT-701b4cfe-4f8f-4d01-a7f8-cbc82eea7111,HOST_I-V164-ATTEMPT-cc07c0ff-ee8b-48c7-8509-0f4950b8f1c8,HOST_I-V165-ATTEMPT-f681b9b7-a23d-4167-b093-c7da607903f0
latest_failed_attempt=HOST_I-V165-ATTEMPT-f681b9b7-a23d-4167-b093-c7da607903f0
latest_failed_capture_attempt=75892127401a0027ac55e784c4413ca955a67650c38c8b77f5a68fce9c6d415c
latest_failed_attempt_class=SOURCE_ARTIFACT_SIZE_MISMATCH
latest_failed_attempt_analysis=EXPECTED_PLUS_ONE_DIAGNOSTIC_IS_A_LIMITED_PREFIX_NOT_A_COMPLETE_RESPONSE
latest_failed_attempt_network=STARTED_RESPONSE_PREFIX_REJECTED
latest_failed_attempt_receipt=CONSUMED
latest_failed_attempt_output=EMPTY_RESPONSE_SET_AND_CAS
latest_failed_attempt_source_id=SL-MARKUPSAFE-3_0_3
latest_failed_attempt_object_id=AUTH-MARKUPSAFE-3_0_3-PROVENANCE
latest_failed_attempt_expected_bytes=9209
latest_failed_attempt_expected_sha256=43f66187fa869ff07def03bcb3745812d3139e4141a21a1f0908d7effc020315
latest_failed_attempt_limited_prefix_bytes=9210
latest_failed_attempt_limited_prefix_sha256=0ab9c9e2a6c31699ad6d3d910386fef9fae0eeff4e0b45a186e5e6407296f388
complete_response_bytes=UNKNOWN
complete_response_sha256=UNKNOWN
latest_failed_attempt_evidence=reports/v1_0/provenance/native-toolchain-v56/failed-attempts/HOST_I-V165-75892127-failure.json
latest_failed_attempt_evidence_sha256=87b3ed28b954255176587491faf72d434d63a6d4f942df05034c691e07183993
repair_diagnostic=reports/v1_0/provenance/native-toolchain-v56/diagnostics/markupsafe-provenance-bounded-cryptographic-successor-v166.v1.json
repair_diagnostic_sha256=d2894ce0620665575bf908c8d292a0639bc2e3e4fcc580bcb18ac6eec41c24d6
repair_diagnostic_evidence_class=BOUNDED_CRYPTOGRAPHIC_SUCCESSOR_DIAGNOSIS_ONLY
native_authority=docs/architecture/native_toolchain_capsule_v57.md
native_authority_sha256=829c9fb7aad551186798d9302b8679fadfd28714cf53af8c2e4d47e1e570fd13
capture_producer=tools/cmd/capture-native-bootstrap-sources/main.go
capture_producer_sha256=585253509bae1df5a3202a8d20e3bd8fb627b808dde0e056cf7ff6ef9a95e71a
markupsafe_provenance_authority_change=EXACT_COMPLETE_OBJECT_TO_16_MIB_MAXIMUM_AND_EXACT_STABLE_CORE
complete_response_capture=REQUIRED_AND_ACTUAL_BYTES_SHA256_RECORDED_IN_CAS_EVIDENCE
stable_core_sha256=9a5673890f36887ec0f26e7d3875fcdd7f53e96519ab1f0f9556cd7d3f8e911b
stable_core_exclusion=ONLY_REKOR_INCLUSION_PROOF
dynamic_inclusion_proof=REQUIRED_AND_CRYPTOGRAPHICALLY_VERIFIED
capture_acceptance_change=EXACT_STABLE_CORE_PLUS_EXISTING_DSSE_REKOR_FULCIO_CT_SOURCE_SUBJECT_VALIDATION
network_authority_change=NONE
payload_authority_change=NONE_SOURCE_ARCHIVE_BYTES_AND_DIGEST_UNCHANGED
source_url_recording=FORBIDDEN
query_value_recording=FORBIDDEN
payload_byte_recording=FORBIDDEN
kit_launcher_renderer=scripts/release/v1_0/native_source_capture_kit_v57.py
kit_launcher_renderer_sha256=9eb328dec01dc5e803c1257db60e63249180384bca379b6a884c607b4dd673a9
intel_output=reports/v1_0/provenance/native-toolchain-v57/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v57/source-amd
recipe=docs/release/v1_0/native-bootstrap-recipe.v43.json
recipe_sha256=6b575fc236b48b48be951fe62fd49ab10ebf658acb36b15d3b0476d9b8b1e181
recipe_id=dd388acaa826e9c04489eff6c8918436d32331263d3bbc41f4c5feffc6caac6d
command_registry=docs/release/v1_0/native-command-source-registry.v42.json
command_registry_id=d0c6bb05d45ef36c29a191ff7e6b217dabee4ea39cf86ba4ec4303c74ca0e861
destination_set_sha256=12722eaf1473e231b3e955bff8434607e4d3019298827218bb2a0a7e7aa4458a
native_authority_change=V57_BOUNDED_COMPLETE_PEP740_STABLE_CORE_PROFILE_ONLY
recipe_registry_destination_change=V56_V42_V41_TO_V57_V43_V42
current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED
future_capture=SEPARATE_PRODUCT_V166_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED
amd_capture=WAIT_FOR_INTEL_SUCCESS
external_publication=NOT_AUTHORIZED
source_path_count=610
source_path_set_sha256=0dffed32acc63cce3db3b774a36f5c9d1a8b7bceb9be997d23d9b4597f3be528
repair_row_count=7
repair_row_set_sha256=7909ee3ea2d9367ec881618bf85c013a2257e8baee67e57b5b1ee501f4cb1d4c
```
<!-- END TETRA_V1_MARKUPSAFE_PROVENANCE_BOUNDED_CRYPTOGRAPHIC_SUCCESSOR_V1 -->

<!-- BEGIN TETRA_V1_MARKUPSAFE_PROVENANCE_BOUNDED_CRYPTOGRAPHIC_REPAIR_ROWS_V1 -->
```text
V1-000A|capture_attempt|V165_RECEIPT_CONSUMED|V166_FRESH_RECEIPT_REQUIRED
V1-000A|capture_output|V56_FAILURE_RECEIPT_ONLY|V57_NEW_WRITE_ONLY
V1-000A|latest_capture_failure_class|MARKUPSAFE_PROVENANCE_EXPECTED_PLUS_ONE_PREFIX_REJECTED|BOUNDED_COMPLETE_RESPONSE_SUCCESSOR
V1-000A|network_state|STARTED_RESPONSE_PREFIX_REJECTED|UNCHANGED_DIRECT_ANONYMOUS_HTTPS_POLICY
V1-000A|provenance_acceptance|UNSAFE_EXACT_WHOLE_OBJECT_REBINDING|EXACT_STABLE_CORE_PLUS_CRYPTOGRAPHIC_DYNAMIC_INCLUSION_PROOF
V1-000A|recipe_registry_destination|V56_RECIPE_V42_REGISTRY_V41|V57_RECIPE_V43_REGISTRY_V42
V1-000A|source_and_network_authority|MARKUPSAFE_SOURCE_AND_PYPI_ENDPOINT|UNCHANGED
```
<!-- END TETRA_V1_MARKUPSAFE_PROVENANCE_BOUNDED_CRYPTOGRAPHIC_REPAIR_ROWS_V1 -->
