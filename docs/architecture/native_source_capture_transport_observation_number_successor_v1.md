# Native source capture transport-observation number successor

Product V171 preserves immutable Product V170 and all fifty-three consumed HOST_I attempts. The V170 capture completed source transport and authentication, then failed closed during final artifact construction because the producer reindexed transport rows with Go int values while the validator accepts only canonical json.Number values. The response set and CAS manifest stayed empty. The V170 capability receipt is permanently consumed. No retry is permitted.

Native V62 routes all transport-row reindexing through one helper. The helper writes sequential ordinal and attempt fields as canonical JSON unsigned decimals, recomputes row identity, and then appends the row. Transport requests, redirects, authentication, source bytes and digests, derivation, content deduplication, CAS accounting, network policy, and source-disjoint replay stay unchanged. Native V61 remains immutable and historical. Recipe V48 and registry V47 preserve every other Native V61 tuple. Every mismatch remains fail closed. A future Intel attempt needs separate Product V171 authority and one fresh independently verified non-fixture receipt. AMD still waits for Intel success. No publication is authorized.

<!-- BEGIN TETRA_V1_TRANSPORT_OBSERVATION_NUMBER_SUCCESSOR_V1 -->
```text
schema=tetra.v1.native-source-capture-transport-observation-number-successor.v1
decision=ADR-NATIVE-SOURCE-CAPTURE-TRANSPORT-OBSERVATION-NUMBER-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v170.json
predecessor_sha256=363cadb675699f1414724e66dd1fc35bea29b680d4bc9274487cd102f92a4f68
predecessor_source_commit=2aacbae07eaf7f7387e0e9158f36acbb26b2dcc8
root_phase=V1-000A#evidence
capability=CAP-NATIVE-SOURCE-CAPTURE-V1
readiness=WAITING_EXTERNAL_CAPABILITY
failed_attempts=HOST_I-ATTEMPT-453023ed-5f18-47dc-964d-86651cd7af8e,HOST_I-V119-ATTEMPT-4e1cb97a-f7d5-46a3-8afc-01fa2dc1e809,HOST_I-V120-ATTEMPT-cb07b2e7-0cd4-414d-a66a-bec0743b170f,HOST_I-V121-ATTEMPT-411131b6-d228-48aa-b2f7-264baed50fdb,HOST_I-V122-ATTEMPT-7fb23c03-a3e7-4a50-bfe1-2c6ec96ec4e9,HOST_I-V123-ATTEMPT-80e86f7b-71ba-4aed-b661-7c37987ced33,HOST_I-V124-ATTEMPT-f5b009ea-85f1-4caa-8580-6a2b7ccbde3f,HOST_I-V125-ATTEMPT-222ae420-6af8-4494-9249-c6f877d8caa1,HOST_I-V126-ATTEMPT-c5322fea-cebc-4e4c-a740-6b4c7372bd24,HOST_I-V127-ATTEMPT-4b51ea1e-2fa6-4698-8228-4d5b55ea0a0d,HOST_I-V128-ATTEMPT-42ef60cd-51da-401c-bf3e-53b06d657301,HOST_I-V129-ATTEMPT-6ed8518e-a4cb-4a91-a3a7-d4376bea759b,HOST_I-V130-ATTEMPT-35dd911c-e36f-44d9-981d-56c6cb227ceb,HOST_I-V131-ATTEMPT-2a50e9ac-f068-480a-8d9d-01f3771cb34d,HOST_I-V132-ATTEMPT-715856b3-b254-4d6a-b27c-c28101b8ca61,HOST_I-V133-ATTEMPT-21c1db60-3e70-4388-b357-e2bc313a9916,HOST_I-V134-ATTEMPT-43b26d85-1b24-47a8-bd20-2fdb19a4a029,HOST_I-V135-ATTEMPT-fea9e40d-7cab-4592-b822-d567893a3d83,HOST_I-V136-ATTEMPT-0ba1ba36-6ae1-432d-803f-e336309c247f,HOST_I-V137-ATTEMPT-ac514294-c4b9-45a9-97b6-fbab2b21ac95,HOST_I-V138-ATTEMPT-dd2902af-7a1b-4092-a31b-dd676029a2c3,HOST_I-V139-ATTEMPT-88814ff9-90b5-43e1-8a74-d7600eefc6ac,HOST_I-V140-ATTEMPT-94b29684-c112-4ce3-8cd8-99b4d4b4bafd,HOST_I-V141-ATTEMPT-594f16d2-3772-4b5e-8b9e-d1983367f161,HOST_I-V142-ATTEMPT-2bfb5f92-a695-4df7-b65b-3f9804cb1ace,HOST_I-V143-ATTEMPT-9b19acc2-51b5-4d5f-a42a-797ad5a45d5f,HOST_I-V144-ATTEMPT-fa62bb1a-b56e-4da7-bff5-85f35792b7d4,HOST_I-V145-ATTEMPT-069bd9b9-7aac-4042-8955-f4a81ff612df,HOST_I-V146-ATTEMPT-0d0f9c90-be97-49cf-ad10-12437267b85c,HOST_I-V147-ATTEMPT-b0d51d9e-2895-4656-a7cd-73316e26eb48,HOST_I-V148-ATTEMPT-69715f8c-af4a-4c6c-b9aa-14368497ef35,HOST_I-V149-ATTEMPT-43e020f7-6d1f-4144-a5bf-916e34a41166,HOST_I-V150-ATTEMPT-71cb0a59-d775-46f3-83c5-1d042bafe3f7,HOST_I-V151-ATTEMPT-64dd9f07-8b08-4ffa-960b-036304fc3520,HOST_I-V152-ATTEMPT-eba0f7ce-2064-4070-92f5-86aaae604d66,HOST_I-V153-ATTEMPT-40d765ef-c92b-4dee-85f7-2e6e667a2d75,HOST_I-V154-ATTEMPT-8bfc75b4-182f-4366-9f55-bfeaf84dc420,HOST_I-V155-ATTEMPT-5e8bee95-2696-4197-9a1e-b051c2c94f63,HOST_I-V156-ATTEMPT-d7def7ff-3af4-43ae-b44d-946fc1ab09c4,HOST_I-V157-ATTEMPT-286893f6-19dc-445e-9956-8c7966e22eef,HOST_I-V158-ATTEMPT-1c832026-f732-490a-b9ce-6ab4ff6ac21d,HOST_I-V159-ATTEMPT-a70646e1-cd90-4a95-ac5c-eeeecc2d804c,HOST_I-V160-ATTEMPT-ea1f649d-131a-4ebd-8a30-e3c8d93af5b1,HOST_I-V161-ATTEMPT-2232032f-02d2-4b6f-a6f6-807b50de4195,HOST_I-V162-ATTEMPT-cd4b62aa-3e8b-4e86-ae28-ee3c02693a4c,HOST_I-V163-ATTEMPT-701b4cfe-4f8f-4d01-a7f8-cbc82eea7111,HOST_I-V164-ATTEMPT-cc07c0ff-ee8b-48c7-8509-0f4950b8f1c8,HOST_I-V165-ATTEMPT-f681b9b7-a23d-4167-b093-c7da607903f0,HOST_I-V166-ATTEMPT-e5e86df7-bc9b-4cf3-9af5-beec5dd2848b,HOST_I-V167-ATTEMPT-4f478918-c4c2-4f61-9685-c2ffe5601154,HOST_I-V168-ATTEMPT-eb5902a3-f539-4370-9690-e9c4b21e5b66,HOST_I-V169-ATTEMPT-2f367ce6-ff42-4caa-bcf4-93e036131f58,HOST_I-V170-ATTEMPT-46592be7-d53b-4556-bc79-622f86d89afe
latest_failed_attempt=HOST_I-V170-ATTEMPT-46592be7-d53b-4556-bc79-622f86d89afe
latest_failed_capture_attempt=fc90b3f4a69341f97bfeb78820ef339a2f6f542649b0dc58f516477f040f8e6b
latest_failed_attempt_class=SOURCE_ATTESTATION_INVALID
latest_failed_attempt_message=TRANSPORT_OBSERVATION_MISMATCH
latest_failed_attempt_analysis=TRANSPORT_REINDEX_WROTE_GO_INT_WHILE_VALIDATOR_REQUIRES_JSON_NUMBER
latest_failed_attempt_network=TRANSPORT_AND_AUTHENTICATION_COMPLETED_BEFORE_FINAL_ARTIFACT_VALIDATION
latest_failed_attempt_receipt=CONSUMED
latest_failed_attempt_output=EMPTY_RESPONSE_SET_AND_CAS
first_offending_transport_identity=UNKNOWN_FROM_SEALED_FAILURE
transport_reindex_sites=LITERAL_AUTHENTICATION_SMART_HTTP_AND_DERIVED
transport_ordinal=CANONICAL_JSON_NUMBER_UNSIGNED_DECIMAL
transport_attempt=CANONICAL_JSON_NUMBER_UNSIGNED_DECIMAL
transport_row_identity=RECOMPUTED_AFTER_CANONICAL_REINDEX
latest_failed_attempt_evidence=reports/v1_0/provenance/native-toolchain-v61/failed-attempts/HOST_I-V170-46592be7-failure.json
latest_failed_attempt_evidence_sha256=a5c59a388a5d2c886a16fff13243ad79d2290adedeb041b9cd4c31abb4c017fc
repair_diagnostic=reports/v1_0/provenance/native-toolchain-v61/diagnostics/transport-observation-number-successor-v171.v1.json
repair_diagnostic_sha256=043cdede4444b3d097cdc861eb8c116afd8bad4cc1f6498b3332dedd90a404f4
repair_diagnostic_evidence_class=SEALED_V170_FAILURE_PLUS_V61_REINDEX_CONTROL_FLOW_AND_FINAL_VALIDATOR
native_authority=docs/architecture/native_toolchain_capsule_v62.md
native_authority_sha256=d4a5fbdf63ec9b0fe57e0cfb6e47095adc9ea1b048920ec96af4205c71aa181d
capture_producer=tools/cmd/capture-native-bootstrap-sources/main.go
capture_producer_sha256=15d20d02134da937631a820ee979433ce446cf372146f4b5a7070044a201b23d
transport_observation_change=ONE_HELPER_WRITES_JSON_NUMBER_ORDINAL_AND_ATTEMPT_THEN_RECOMPUTES_ROW_ID
transport_requests=UNCHANGED
transport_replay=UNCHANGED_SOURCE_DISJOINT_PER_ROW_CANONICAL_COMPARE
network_authority_change=NONE
payload_authority_change=NONE
source_url_recording=SANITIZED_IDENTITY_ONLY
query_value_recording=FORBIDDEN
payload_byte_recording=FORBIDDEN
kit_launcher_renderer=scripts/release/v1_0/native_source_capture_kit_v62.py
kit_launcher_renderer_sha256=82016e19b1147fcfa7eeaf6c9dcfc2bb735098e2168fc65d634648a414f1e0cc
intel_output=reports/v1_0/provenance/native-toolchain-v62/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v62/source-amd
recipe=docs/release/v1_0/native-bootstrap-recipe.v48.json
recipe_sha256=d1e6077ed5f360d49da35ebf315d5bf570b03da591c4654f71763f24174978d4
recipe_id=a524d4e9fd83bdaac06afbb020f3fd0c286e5ecee67e4f09eddaaa278c75597f
command_registry=docs/release/v1_0/native-command-source-registry.v47.json
command_registry_id=028b65f126cff88f16091566d2afd2c412e17f8b2206064de5eead9d740757eb
destination_set_sha256=7c216c0496852d08141eb0f28fcaf23623fcac5bd05ee136a554c018a05062d5
native_authority_change=V62_CANONICAL_TRANSPORT_OBSERVATION_NUMBERS
recipe_registry_destination_change=V61_V47_V46_TO_V62_V48_V47
current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED
future_capture=SEPARATE_PRODUCT_V171_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED
amd_capture=WAIT_FOR_INTEL_SUCCESS
external_publication=NOT_AUTHORIZED
source_path_count=691
source_path_set_sha256=b9be607d8283ddf839e9a50847696342506fc3b4af462d5042d1e6e7cf941d4e
repair_row_count=7
repair_row_set_sha256=7211139734fe3c2bdfa4098849be8344345c774d04bc0c500677d9f8b7a4906f
```
<!-- END TETRA_V1_TRANSPORT_OBSERVATION_NUMBER_SUCCESSOR_V1 -->

<!-- BEGIN TETRA_V1_TRANSPORT_OBSERVATION_NUMBER_REPAIR_ROWS_V1 -->
```text
V1-000A|capture_attempt|V170_RECEIPT_CONSUMED|V171_FRESH_RECEIPT_REQUIRED
V1-000A|capture_output|V61_FAILURE_RECEIPT_ONLY|V62_NEW_WRITE_ONLY
V1-000A|latest_capture_failure_class|SOURCE_ATTESTATION_INVALID|TRANSPORT_OBSERVATION_NUMBER_SUCCESSOR
V1-000A|network_state|TRANSPORT_AND_AUTHENTICATION_COMPLETED|UNCHANGED_DIRECT_ANONYMOUS_HTTPS_POLICY
V1-000A|recipe_registry_destination|V61_RECIPE_V47_REGISTRY_V46|V62_RECIPE_V48_REGISTRY_V47
V1-000A|source_and_network_authority|SIGNED_DEBIAN_INDEX_PATH_SIZE_SHA256|UNCHANGED
V1-000A|transport_observation_numbers|GO_INT_REINDEX|CANONICAL_JSON_NUMBER_REINDEX
```
<!-- END TETRA_V1_TRANSPORT_OBSERVATION_NUMBER_REPAIR_ROWS_V1 -->
