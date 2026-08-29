# Native source capture derived Debian transport alias successor

Product V170 preserves immutable Product V169 and all fifty-two consumed HOST_I attempts. The V169 capture failed closed during plan expansion because Native V60 rejected a derived Debian descriptor when its signed content SHA-256 already existed in the content-stage map. The response set and CAS stayed empty. The V169 capability receipt is permanently consumed. No retry is permitted.

Native V61 removes the invalid content-digest-is-transport-identity assumption. It runs each derived Debian descriptor's exact bounded transport, records its redirect and terminal observation, and verifies the signed-index byte size and SHA-256 before it reuses an existing content stage. A verified alias closes its duplicate anonymous temporary stage. Unique CAS bytes count once. Generic redirects remain forbidden. The source-disjoint verifier already replays and compares each canonical derived row, so its behavior does not change. All literal rows, derivation rules, source, network, signer, and payload policies stay unchanged. Native V60 stays immutable and historical. Recipe V47 and registry V46 preserve every other V60 tuple. Every mismatch remains fail closed. A future Intel attempt needs separate Product V170 authority and one fresh independently verified non-fixture receipt. AMD still waits for Intel success. No publication is authorized.

<!-- BEGIN TETRA_V1_DERIVED_DEBIAN_TRANSPORT_ALIAS_SUCCESSOR_V1 -->
```text
schema=tetra.v1.native-source-capture-derived-debian-transport-alias-successor.v1
decision=ADR-NATIVE-SOURCE-CAPTURE-DERIVED-DEBIAN-TRANSPORT-ALIAS-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v169.json
predecessor_sha256=dc1a68b232efc065af59542139d17998c3063120c415c0a33621660da1556f1b
predecessor_source_commit=e1addf442f02acac0439c84a88a49452cd9cbf1f
root_phase=V1-000A#evidence
capability=CAP-NATIVE-SOURCE-CAPTURE-V1
readiness=WAITING_EXTERNAL_CAPABILITY
failed_attempts=HOST_I-ATTEMPT-453023ed-5f18-47dc-964d-86651cd7af8e,HOST_I-V119-ATTEMPT-4e1cb97a-f7d5-46a3-8afc-01fa2dc1e809,HOST_I-V120-ATTEMPT-cb07b2e7-0cd4-414d-a66a-bec0743b170f,HOST_I-V121-ATTEMPT-411131b6-d228-48aa-b2f7-264baed50fdb,HOST_I-V122-ATTEMPT-7fb23c03-a3e7-4a50-bfe1-2c6ec96ec4e9,HOST_I-V123-ATTEMPT-80e86f7b-71ba-4aed-b661-7c37987ced33,HOST_I-V124-ATTEMPT-f5b009ea-85f1-4caa-8580-6a2b7ccbde3f,HOST_I-V125-ATTEMPT-222ae420-6af8-4494-9249-c6f877d8caa1,HOST_I-V126-ATTEMPT-c5322fea-cebc-4e4c-a740-6b4c7372bd24,HOST_I-V127-ATTEMPT-4b51ea1e-2fa6-4698-8228-4d5b55ea0a0d,HOST_I-V128-ATTEMPT-42ef60cd-51da-401c-bf3e-53b06d657301,HOST_I-V129-ATTEMPT-6ed8518e-a4cb-4a91-a3a7-d4376bea759b,HOST_I-V130-ATTEMPT-35dd911c-e36f-44d9-981d-56c6cb227ceb,HOST_I-V131-ATTEMPT-2a50e9ac-f068-480a-8d9d-01f3771cb34d,HOST_I-V132-ATTEMPT-715856b3-b254-4d6a-b27c-c28101b8ca61,HOST_I-V133-ATTEMPT-21c1db60-3e70-4388-b357-e2bc313a9916,HOST_I-V134-ATTEMPT-43b26d85-1b24-47a8-bd20-2fdb19a4a029,HOST_I-V135-ATTEMPT-fea9e40d-7cab-4592-b822-d567893a3d83,HOST_I-V136-ATTEMPT-0ba1ba36-6ae1-432d-803f-e336309c247f,HOST_I-V137-ATTEMPT-ac514294-c4b9-45a9-97b6-fbab2b21ac95,HOST_I-V138-ATTEMPT-dd2902af-7a1b-4092-a31b-dd676029a2c3,HOST_I-V139-ATTEMPT-88814ff9-90b5-43e1-8a74-d7600eefc6ac,HOST_I-V140-ATTEMPT-94b29684-c112-4ce3-8cd8-99b4d4b4bafd,HOST_I-V141-ATTEMPT-594f16d2-3772-4b5e-8b9e-d1983367f161,HOST_I-V142-ATTEMPT-2bfb5f92-a695-4df7-b65b-3f9804cb1ace,HOST_I-V143-ATTEMPT-9b19acc2-51b5-4d5f-a42a-797ad5a45d5f,HOST_I-V144-ATTEMPT-fa62bb1a-b56e-4da7-bff5-85f35792b7d4,HOST_I-V145-ATTEMPT-069bd9b9-7aac-4042-8955-f4a81ff612df,HOST_I-V146-ATTEMPT-0d0f9c90-be97-49cf-ad10-12437267b85c,HOST_I-V147-ATTEMPT-b0d51d9e-2895-4656-a7cd-73316e26eb48,HOST_I-V148-ATTEMPT-69715f8c-af4a-4c6c-b9aa-14368497ef35,HOST_I-V149-ATTEMPT-43e020f7-6d1f-4144-a5bf-916e34a41166,HOST_I-V150-ATTEMPT-71cb0a59-d775-46f3-83c5-1d042bafe3f7,HOST_I-V151-ATTEMPT-64dd9f07-8b08-4ffa-960b-036304fc3520,HOST_I-V152-ATTEMPT-eba0f7ce-2064-4070-92f5-86aaae604d66,HOST_I-V153-ATTEMPT-40d765ef-c92b-4dee-85f7-2e6e667a2d75,HOST_I-V154-ATTEMPT-8bfc75b4-182f-4366-9f55-bfeaf84dc420,HOST_I-V155-ATTEMPT-5e8bee95-2696-4197-9a1e-b051c2c94f63,HOST_I-V156-ATTEMPT-d7def7ff-3af4-43ae-b44d-946fc1ab09c4,HOST_I-V157-ATTEMPT-286893f6-19dc-445e-9956-8c7966e22eef,HOST_I-V158-ATTEMPT-1c832026-f732-490a-b9ce-6ab4ff6ac21d,HOST_I-V159-ATTEMPT-a70646e1-cd90-4a95-ac5c-eeeecc2d804c,HOST_I-V160-ATTEMPT-ea1f649d-131a-4ebd-8a30-e3c8d93af5b1,HOST_I-V161-ATTEMPT-2232032f-02d2-4b6f-a6f6-807b50de4195,HOST_I-V162-ATTEMPT-cd4b62aa-3e8b-4e86-ae28-ee3c02693a4c,HOST_I-V163-ATTEMPT-701b4cfe-4f8f-4d01-a7f8-cbc82eea7111,HOST_I-V164-ATTEMPT-cc07c0ff-ee8b-48c7-8509-0f4950b8f1c8,HOST_I-V165-ATTEMPT-f681b9b7-a23d-4167-b093-c7da607903f0,HOST_I-V166-ATTEMPT-e5e86df7-bc9b-4cf3-9af5-beec5dd2848b,HOST_I-V167-ATTEMPT-4f478918-c4c2-4f61-9685-c2ffe5601154,HOST_I-V168-ATTEMPT-eb5902a3-f539-4370-9690-e9c4b21e5b66,HOST_I-V169-ATTEMPT-2f367ce6-ff42-4caa-bcf4-93e036131f58
latest_failed_attempt=HOST_I-V169-ATTEMPT-2f367ce6-ff42-4caa-bcf4-93e036131f58
latest_failed_capture_attempt=789bc6cedd112bfce95a6bb2715c0b9f875d957547b3fc95d6acb5420a24bf9c
latest_failed_attempt_class=RUST_SOURCE_IDENTITY_MISMATCH
latest_failed_attempt_message=CAPTURE_PLAN_EXPANSION_MISMATCH_DERIVED_DEBIAN_DIGEST_IS_NOT_TRANSPORT_UNIQUE
latest_failed_attempt_analysis=CONTENT_DIGEST_IDENTITY_WAS_INCORRECTLY_TREATED_AS_TRANSPORT_IDENTITY
latest_failed_attempt_network=PLAN_EXPANSION_REJECTED_BEFORE_DERIVED_TRANSPORT_EVIDENCE
latest_failed_attempt_receipt=CONSUMED
latest_failed_attempt_output=EMPTY_RESPONSE_SET_AND_CAS
failed_alias_source_identity=UNKNOWN_FROM_SEALED_FAILURE
package_redirect_policy=EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1
per_descriptor_transport=REQUIRED_BEFORE_CONTENT_DEDUPLICATION
per_descriptor_redirect_row=REQUIRED
per_descriptor_transport_observation=REQUIRED
terminal_payload=EXACT_SIGNED_INDEX_SIZE_AND_SHA256_REQUIRED
duplicate_temporary_stage=CLOSED_AFTER_VERIFIED_ALIAS
cas_content_deduplication=PRESERVED
aggregate_accounting=UNIQUE_CONTENT_BYTES_ONLY
latest_failed_attempt_evidence=reports/v1_0/provenance/native-toolchain-v60/failed-attempts/HOST_I-V169-2f367ce6-failure.json
latest_failed_attempt_evidence_sha256=25396690a192f02f8597de37e65af1ad0559d25c01801b6c767d8e921e900bd4
repair_diagnostic=reports/v1_0/provenance/native-toolchain-v60/diagnostics/derived-debian-transport-alias-successor-v170.v1.json
repair_diagnostic_sha256=1810a6f018441e205e61308e0a48188d2466529651742ac0f4118128cf37fd2e
repair_diagnostic_evidence_class=SEALED_FAILURE_PLUS_V60_MATERIALIZATION_CONTROL_FLOW_AND_SIGNED_DEBIAN_ROW_AUTHORITY
native_authority=docs/architecture/native_toolchain_capsule_v61.md
native_authority_sha256=fa3d10d24f05db67820fdef23e23564045e8a38e6e58072732ae98f80f901e9d
capture_producer=tools/cmd/capture-native-bootstrap-sources/main.go
capture_producer_sha256=9027f8c81049a96fe66253692d9d8cefc66623fe50612b42609a3c10ce3cb377
derived_debian_transport_change=DOWNLOAD_VERIFY_AND_RECORD_EACH_DESCRIPTOR_BEFORE_CONTENT_STAGE_REUSE
derived_debian_content_reuse=ONLY_AFTER_SIGNED_SIZE_AND_SHA256_VERIFICATION
derived_debian_replay=UNCHANGED_SOURCE_DISJOINT_PER_ROW_CANONICAL_COMPARE
generic_redirect_following=FORBIDDEN
network_authority_change=NONE
payload_authority_change=NONE_SIGNED_DEBIAN_INDEX_PATH_SIZE_AND_SHA256_UNCHANGED
source_url_recording=SANITIZED_IDENTITY_ONLY
query_value_recording=FORBIDDEN
payload_byte_recording=FORBIDDEN
kit_launcher_renderer=scripts/release/v1_0/native_source_capture_kit_v61.py
kit_launcher_renderer_sha256=946422960467a3391f9d5a1017bb604de806f0ce3c8a61600b42b6ea6ad71ea5
intel_output=reports/v1_0/provenance/native-toolchain-v61/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v61/source-amd
recipe=docs/release/v1_0/native-bootstrap-recipe.v47.json
recipe_sha256=cbeafb7e31a9264ec37c9730fb3328851d83a67a292dad26c70bb96419c17fa1
recipe_id=fc8af3bba87de1a0b07f91d7729707ccf94563294045bcd58c38ca1c68d40f6c
command_registry=docs/release/v1_0/native-command-source-registry.v46.json
command_registry_id=2175b0751f1291f589d614a78c7b68aa2792a607159d1b4d9dba5871268dc64f
destination_set_sha256=b3f300a83d9349c0cccff3a8150a0fa0afcea3eb16f5e9bc7d2d936f3bc7e270
native_authority_change=V61_PER_DESCRIPTOR_DERIVED_DEBIAN_TRANSPORT_BEFORE_CONTENT_DEDUPLICATION
recipe_registry_destination_change=V60_V46_V45_TO_V61_V47_V46
current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED
future_capture=SEPARATE_PRODUCT_V170_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED
amd_capture=WAIT_FOR_INTEL_SUCCESS
external_publication=NOT_AUTHORIZED
source_path_count=675
source_path_set_sha256=297e2f82e6fd35ba30b537b0b70efd93fad9c161952f16d9361289c8560a12e8
repair_row_count=7
repair_row_set_sha256=db3443f5b800863043d8471d1f65f30c31970438b81f841e0899e487b0043277
```
<!-- END TETRA_V1_DERIVED_DEBIAN_TRANSPORT_ALIAS_SUCCESSOR_V1 -->

<!-- BEGIN TETRA_V1_DERIVED_DEBIAN_TRANSPORT_ALIAS_REPAIR_ROWS_V1 -->
```text
V1-000A|capture_attempt|V169_RECEIPT_CONSUMED|V170_FRESH_RECEIPT_REQUIRED
V1-000A|capture_output|V60_FAILURE_RECEIPT_ONLY|V61_NEW_WRITE_ONLY
V1-000A|derived_debian_transport|CONTENT_DIGEST_ALIAS_REJECTED|PER_DESCRIPTOR_VERIFIED_TRANSPORT_BEFORE_CONTENT_DEDUPLICATION
V1-000A|latest_capture_failure_class|CAPTURE_PLAN_EXPANSION_MISMATCH|DERIVED_DEBIAN_TRANSPORT_ALIAS_SUCCESSOR
V1-000A|network_state|PLAN_EXPANSION_REJECTED_BEFORE_DERIVED_TRANSPORT|UNCHANGED_DIRECT_ANONYMOUS_HTTPS_POLICY
V1-000A|recipe_registry_destination|V60_RECIPE_V46_REGISTRY_V45|V61_RECIPE_V47_REGISTRY_V46
V1-000A|source_and_network_authority|SIGNED_DEBIAN_INDEX_PATH_SIZE_SHA256|UNCHANGED
```
<!-- END TETRA_V1_DERIVED_DEBIAN_TRANSPORT_ALIAS_REPAIR_ROWS_V1 -->
