# Native source capture packaging provenance bounded cryptographic successor

Product V167 preserves immutable Product V166 and all forty-nine consumed HOST_I attempts. The V166 capture failed closed on the packaging provenance object with SOURCE_ARTIFACT_SIZE_MISMATCH after the network started. The response set and CAS stayed empty. The sealed failure identifies source SL-PACKAGING-26_2, object AUTH-PACKAGING-26_2-PROVENANCE, 9601 expected bytes, and a 9602-byte diagnostic prefix with SHA-256 305ccd7895fe9f207988dc7aa0dccefbe8c76b45983db500a67692b6e6796441. The reader captured only expected bytes plus one. The complete response byte count and digest are unknown, so exact rebinding to the diagnostic prefix is unsafe. The V166 capability receipt is permanently consumed. No retry is permitted.

Native V58 captures the complete provenance response under a 16 MiB maximum and records its actual byte count and SHA-256 in CAS evidence. It requires the exact canonical stable-core SHA-256 bba2287b34d7d9b4f5adce5bb0d8179d53a0d50d9abf17f57f76d82e1eede212 after removing only the dynamic Rekor inclusionProof. The inclusionProof remains mandatory and must pass the pinned Rekor checkpoint and inclusion-path checks. The full DSSE, signed Rekor entry, Fulcio chain, certificate transparency, publisher identity, and exact source subject checks remain mandatory. The source ID, object ID, PyPI origin and path, source archive bytes and digest, publisher, trust root, network, and redirect policies stay unchanged. Native V57 stays immutable and historical. Recipe V44 and registry V43 preserve every other V57 tuple. Every mismatch remains fail closed. A future Intel attempt needs separate Product V167 authority and one fresh independently verified non-fixture receipt. AMD still waits for Intel success. No publication is authorized.

<!-- BEGIN TETRA_V1_PACKAGING_PROVENANCE_BOUNDED_CRYPTOGRAPHIC_SUCCESSOR_V1 -->
```text
schema=tetra.v1.native-source-capture-packaging-provenance-bounded-cryptographic-successor.v1
decision=ADR-NATIVE-SOURCE-CAPTURE-PACKAGING-PROVENANCE-BOUNDED-CRYPTOGRAPHIC-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v166.json
predecessor_sha256=9ce175699e42e8aad802b95f62d9158f0801f31fb80ac992d33444340f2dd94d
predecessor_source_commit=b0b363d349bc2e2bf8730e6bd98c048ccd47d25f
root_phase=V1-000A#evidence
capability=CAP-NATIVE-SOURCE-CAPTURE-V1
readiness=WAITING_EXTERNAL_CAPABILITY
failed_attempts=HOST_I-ATTEMPT-453023ed-5f18-47dc-964d-86651cd7af8e,HOST_I-V119-ATTEMPT-4e1cb97a-f7d5-46a3-8afc-01fa2dc1e809,HOST_I-V120-ATTEMPT-cb07b2e7-0cd4-414d-a66a-bec0743b170f,HOST_I-V121-ATTEMPT-411131b6-d228-48aa-b2f7-264baed50fdb,HOST_I-V122-ATTEMPT-7fb23c03-a3e7-4a50-bfe1-2c6ec96ec4e9,HOST_I-V123-ATTEMPT-80e86f7b-71ba-4aed-b661-7c37987ced33,HOST_I-V124-ATTEMPT-f5b009ea-85f1-4caa-8580-6a2b7ccbde3f,HOST_I-V125-ATTEMPT-222ae420-6af8-4494-9249-c6f877d8caa1,HOST_I-V126-ATTEMPT-c5322fea-cebc-4e4c-a740-6b4c7372bd24,HOST_I-V127-ATTEMPT-4b51ea1e-2fa6-4698-8228-4d5b55ea0a0d,HOST_I-V128-ATTEMPT-42ef60cd-51da-401c-bf3e-53b06d657301,HOST_I-V129-ATTEMPT-6ed8518e-a4cb-4a91-a3a7-d4376bea759b,HOST_I-V130-ATTEMPT-35dd911c-e36f-44d9-981d-56c6cb227ceb,HOST_I-V131-ATTEMPT-2a50e9ac-f068-480a-8d9d-01f3771cb34d,HOST_I-V132-ATTEMPT-715856b3-b254-4d6a-b27c-c28101b8ca61,HOST_I-V133-ATTEMPT-21c1db60-3e70-4388-b357-e2bc313a9916,HOST_I-V134-ATTEMPT-43b26d85-1b24-47a8-bd20-2fdb19a4a029,HOST_I-V135-ATTEMPT-fea9e40d-7cab-4592-b822-d567893a3d83,HOST_I-V136-ATTEMPT-0ba1ba36-6ae1-432d-803f-e336309c247f,HOST_I-V137-ATTEMPT-ac514294-c4b9-45a9-97b6-fbab2b21ac95,HOST_I-V138-ATTEMPT-dd2902af-7a1b-4092-a31b-dd676029a2c3,HOST_I-V139-ATTEMPT-88814ff9-90b5-43e1-8a74-d7600eefc6ac,HOST_I-V140-ATTEMPT-94b29684-c112-4ce3-8cd8-99b4d4b4bafd,HOST_I-V141-ATTEMPT-594f16d2-3772-4b5e-8b9e-d1983367f161,HOST_I-V142-ATTEMPT-2bfb5f92-a695-4df7-b65b-3f9804cb1ace,HOST_I-V143-ATTEMPT-9b19acc2-51b5-4d5f-a42a-797ad5a45d5f,HOST_I-V144-ATTEMPT-fa62bb1a-b56e-4da7-bff5-85f35792b7d4,HOST_I-V145-ATTEMPT-069bd9b9-7aac-4042-8955-f4a81ff612df,HOST_I-V146-ATTEMPT-0d0f9c90-be97-49cf-ad10-12437267b85c,HOST_I-V147-ATTEMPT-b0d51d9e-2895-4656-a7cd-73316e26eb48,HOST_I-V148-ATTEMPT-69715f8c-af4a-4c6c-b9aa-14368497ef35,HOST_I-V149-ATTEMPT-43e020f7-6d1f-4144-a5bf-916e34a41166,HOST_I-V150-ATTEMPT-71cb0a59-d775-46f3-83c5-1d042bafe3f7,HOST_I-V151-ATTEMPT-64dd9f07-8b08-4ffa-960b-036304fc3520,HOST_I-V152-ATTEMPT-eba0f7ce-2064-4070-92f5-86aaae604d66,HOST_I-V153-ATTEMPT-40d765ef-c92b-4dee-85f7-2e6e667a2d75,HOST_I-V154-ATTEMPT-8bfc75b4-182f-4366-9f55-bfeaf84dc420,HOST_I-V155-ATTEMPT-5e8bee95-2696-4197-9a1e-b051c2c94f63,HOST_I-V156-ATTEMPT-d7def7ff-3af4-43ae-b44d-946fc1ab09c4,HOST_I-V157-ATTEMPT-286893f6-19dc-445e-9956-8c7966e22eef,HOST_I-V158-ATTEMPT-1c832026-f732-490a-b9ce-6ab4ff6ac21d,HOST_I-V159-ATTEMPT-a70646e1-cd90-4a95-ac5c-eeeecc2d804c,HOST_I-V160-ATTEMPT-ea1f649d-131a-4ebd-8a30-e3c8d93af5b1,HOST_I-V161-ATTEMPT-2232032f-02d2-4b6f-a6f6-807b50de4195,HOST_I-V162-ATTEMPT-cd4b62aa-3e8b-4e86-ae28-ee3c02693a4c,HOST_I-V163-ATTEMPT-701b4cfe-4f8f-4d01-a7f8-cbc82eea7111,HOST_I-V164-ATTEMPT-cc07c0ff-ee8b-48c7-8509-0f4950b8f1c8,HOST_I-V165-ATTEMPT-f681b9b7-a23d-4167-b093-c7da607903f0,HOST_I-V166-ATTEMPT-e5e86df7-bc9b-4cf3-9af5-beec5dd2848b
latest_failed_attempt=HOST_I-V166-ATTEMPT-e5e86df7-bc9b-4cf3-9af5-beec5dd2848b
latest_failed_capture_attempt=96de837138a42fa30cdf5bd742d6d4f8c50134fabfee6a3cb03404ea74c282fb
latest_failed_attempt_class=SOURCE_ARTIFACT_SIZE_MISMATCH
latest_failed_attempt_analysis=EXPECTED_PLUS_ONE_DIAGNOSTIC_IS_A_LIMITED_PREFIX_NOT_A_COMPLETE_RESPONSE
latest_failed_attempt_network=STARTED_RESPONSE_PREFIX_REJECTED
latest_failed_attempt_receipt=CONSUMED
latest_failed_attempt_output=EMPTY_RESPONSE_SET_AND_CAS
latest_failed_attempt_source_id=SL-PACKAGING-26_2
latest_failed_attempt_object_id=AUTH-PACKAGING-26_2-PROVENANCE
latest_failed_attempt_expected_bytes=9601
latest_failed_attempt_expected_sha256=27fb8591c0c3459e6852a1fbc3314f92e652a6dfaf0b68751cfef0b4bbe19e38
latest_failed_attempt_limited_prefix_bytes=9602
latest_failed_attempt_limited_prefix_sha256=305ccd7895fe9f207988dc7aa0dccefbe8c76b45983db500a67692b6e6796441
complete_response_bytes=UNKNOWN
complete_response_sha256=UNKNOWN
latest_failed_attempt_evidence=reports/v1_0/provenance/native-toolchain-v57/failed-attempts/HOST_I-V166-96de8371-failure.json
latest_failed_attempt_evidence_sha256=851402e2d72108ea8817cbfab4ceacaed2c56946bc0cdac06e1d718ab5f4b529
repair_diagnostic=reports/v1_0/provenance/native-toolchain-v57/diagnostics/packaging-provenance-bounded-cryptographic-successor-v167.v1.json
repair_diagnostic_sha256=5a22b3f25a1097571a741d4e4f684ee6ab9ece2d6472223105d9be9b207802f3
repair_diagnostic_evidence_class=BOUNDED_CRYPTOGRAPHIC_SUCCESSOR_DIAGNOSIS_ONLY
native_authority=docs/architecture/native_toolchain_capsule_v58.md
native_authority_sha256=bb0ad2bfab2dc5d63aa17f9ce97da42b7dc45e8f5d20568287e3ddf811d76097
capture_producer=tools/cmd/capture-native-bootstrap-sources/main.go
capture_producer_sha256=6e85a34c4982aabc4885fbd22c6b8be6710e3505c727a3333776fe7d31e8a1e2
packaging_provenance_authority_change=EXACT_COMPLETE_OBJECT_TO_16_MIB_MAXIMUM_AND_EXACT_STABLE_CORE
complete_response_capture=REQUIRED_AND_ACTUAL_BYTES_SHA256_RECORDED_IN_CAS_EVIDENCE
stable_core_sha256=bba2287b34d7d9b4f5adce5bb0d8179d53a0d50d9abf17f57f76d82e1eede212
stable_core_exclusion=ONLY_REKOR_INCLUSION_PROOF
dynamic_inclusion_proof=REQUIRED_AND_CRYPTOGRAPHICALLY_VERIFIED
capture_acceptance_change=EXACT_STABLE_CORE_PLUS_EXISTING_DSSE_REKOR_FULCIO_CT_SOURCE_SUBJECT_VALIDATION
network_authority_change=NONE
payload_authority_change=NONE_SOURCE_ARCHIVE_BYTES_AND_DIGEST_UNCHANGED
source_url_recording=FORBIDDEN
query_value_recording=FORBIDDEN
payload_byte_recording=FORBIDDEN
kit_launcher_renderer=scripts/release/v1_0/native_source_capture_kit_v58.py
kit_launcher_renderer_sha256=f82167b127b3689fa6dde8c924ab9a1654baac0dc61b6830f38fd73f017f047a
intel_output=reports/v1_0/provenance/native-toolchain-v58/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v58/source-amd
recipe=docs/release/v1_0/native-bootstrap-recipe.v44.json
recipe_sha256=b3e3e2490c768901d1090d71424996dd04ce6c768e0319e10b4b2f40b8eafe09
recipe_id=a5d6c6695bc724818283d225f024bab55c0f88c39634cc3fa6645174546c7cf5
command_registry=docs/release/v1_0/native-command-source-registry.v43.json
command_registry_id=240de6e4f85122c22db755a62fe8f8b3033d130c7342468674ec4372d3def93b
destination_set_sha256=ce3d7b1d69a4d577c0d481b73fd47d009911408da4c6caa271556403049179aa
native_authority_change=V58_BOUNDED_COMPLETE_PEP740_STABLE_CORE_PROFILE_ONLY
recipe_registry_destination_change=V57_V43_V42_TO_V58_V44_V43
current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED
future_capture=SEPARATE_PRODUCT_V167_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED
amd_capture=WAIT_FOR_INTEL_SUCCESS
external_publication=NOT_AUTHORIZED
source_path_count=626
source_path_set_sha256=c3a4a03066fc17e58e073a8ae49ad10e98bd7e845f797df3b7b5902ab968f6c6
repair_row_count=7
repair_row_set_sha256=2ac7a569ed86cce6b6f29fa02e6d06de7c9dadeeab0182b1464fbdb5513c11bc
```
<!-- END TETRA_V1_PACKAGING_PROVENANCE_BOUNDED_CRYPTOGRAPHIC_SUCCESSOR_V1 -->

<!-- BEGIN TETRA_V1_PACKAGING_PROVENANCE_BOUNDED_CRYPTOGRAPHIC_REPAIR_ROWS_V1 -->
```text
V1-000A|capture_attempt|V166_RECEIPT_CONSUMED|V167_FRESH_RECEIPT_REQUIRED
V1-000A|capture_output|V57_FAILURE_RECEIPT_ONLY|V58_NEW_WRITE_ONLY
V1-000A|latest_capture_failure_class|PACKAGING_PROVENANCE_EXPECTED_PLUS_ONE_PREFIX_REJECTED|BOUNDED_COMPLETE_RESPONSE_SUCCESSOR
V1-000A|network_state|STARTED_RESPONSE_PREFIX_REJECTED|UNCHANGED_DIRECT_ANONYMOUS_HTTPS_POLICY
V1-000A|provenance_acceptance|UNSAFE_EXACT_WHOLE_OBJECT_REBINDING|EXACT_STABLE_CORE_PLUS_CRYPTOGRAPHIC_DYNAMIC_INCLUSION_PROOF
V1-000A|recipe_registry_destination|V57_RECIPE_V43_REGISTRY_V42|V58_RECIPE_V44_REGISTRY_V43
V1-000A|source_and_network_authority|PACKAGING_SOURCE_AND_PYPI_ENDPOINT|UNCHANGED
```
<!-- END TETRA_V1_PACKAGING_PROVENANCE_BOUNDED_CRYPTOGRAPHIC_REPAIR_ROWS_V1 -->
