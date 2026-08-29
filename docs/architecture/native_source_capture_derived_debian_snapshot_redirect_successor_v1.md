# Native source capture derived Debian snapshot redirect successor

Product V169 preserves immutable Product V168 and all fifty-one consumed HOST_I attempts. The V168 capture authenticated the Debian indexes, derived the dependency closure, and then failed closed because the first derived package row projected zero redirects while snapshot.debian.org returned a same-host 302 to its file object path. The response set and CAS stayed empty. The V168 capability receipt is permanently consumed. No retry is permitted.

Native V60 binds EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1 in the Debian derivation rule. It permits one same-host HTTPS 302 only to /file/<40-lowercase-hex>/<same-decoded-basename>, forbids user information, query, and fragment data, and still requires the signed-index byte size and SHA-256. Capture records the exact redirect row. The source-disjoint verifier validates the same profile and compares the full canonical derived row. All literal rows and all other source, network, signer, and payload policies stay unchanged. Native V59 stays immutable and historical. Recipe V46 and registry V45 preserve every other V59 tuple. Every mismatch remains fail closed. A future Intel attempt needs separate Product V169 authority and one fresh independently verified non-fixture receipt. AMD still waits for Intel success. No publication is authorized.

<!-- BEGIN TETRA_V1_DERIVED_DEBIAN_SNAPSHOT_REDIRECT_SUCCESSOR_V1 -->
```text
schema=tetra.v1.native-source-capture-derived-debian-snapshot-redirect-successor.v1
decision=ADR-NATIVE-SOURCE-CAPTURE-DERIVED-DEBIAN-SNAPSHOT-REDIRECT-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v168.json
predecessor_sha256=327a587986f15692052fad40959ea6a5b16c1057c67932f193f126254400dd4a
predecessor_source_commit=89ed398e18f6250f22807650151462584cdd16b9
root_phase=V1-000A#evidence
capability=CAP-NATIVE-SOURCE-CAPTURE-V1
readiness=WAITING_EXTERNAL_CAPABILITY
failed_attempts=HOST_I-ATTEMPT-453023ed-5f18-47dc-964d-86651cd7af8e,HOST_I-V119-ATTEMPT-4e1cb97a-f7d5-46a3-8afc-01fa2dc1e809,HOST_I-V120-ATTEMPT-cb07b2e7-0cd4-414d-a66a-bec0743b170f,HOST_I-V121-ATTEMPT-411131b6-d228-48aa-b2f7-264baed50fdb,HOST_I-V122-ATTEMPT-7fb23c03-a3e7-4a50-bfe1-2c6ec96ec4e9,HOST_I-V123-ATTEMPT-80e86f7b-71ba-4aed-b661-7c37987ced33,HOST_I-V124-ATTEMPT-f5b009ea-85f1-4caa-8580-6a2b7ccbde3f,HOST_I-V125-ATTEMPT-222ae420-6af8-4494-9249-c6f877d8caa1,HOST_I-V126-ATTEMPT-c5322fea-cebc-4e4c-a740-6b4c7372bd24,HOST_I-V127-ATTEMPT-4b51ea1e-2fa6-4698-8228-4d5b55ea0a0d,HOST_I-V128-ATTEMPT-42ef60cd-51da-401c-bf3e-53b06d657301,HOST_I-V129-ATTEMPT-6ed8518e-a4cb-4a91-a3a7-d4376bea759b,HOST_I-V130-ATTEMPT-35dd911c-e36f-44d9-981d-56c6cb227ceb,HOST_I-V131-ATTEMPT-2a50e9ac-f068-480a-8d9d-01f3771cb34d,HOST_I-V132-ATTEMPT-715856b3-b254-4d6a-b27c-c28101b8ca61,HOST_I-V133-ATTEMPT-21c1db60-3e70-4388-b357-e2bc313a9916,HOST_I-V134-ATTEMPT-43b26d85-1b24-47a8-bd20-2fdb19a4a029,HOST_I-V135-ATTEMPT-fea9e40d-7cab-4592-b822-d567893a3d83,HOST_I-V136-ATTEMPT-0ba1ba36-6ae1-432d-803f-e336309c247f,HOST_I-V137-ATTEMPT-ac514294-c4b9-45a9-97b6-fbab2b21ac95,HOST_I-V138-ATTEMPT-dd2902af-7a1b-4092-a31b-dd676029a2c3,HOST_I-V139-ATTEMPT-88814ff9-90b5-43e1-8a74-d7600eefc6ac,HOST_I-V140-ATTEMPT-94b29684-c112-4ce3-8cd8-99b4d4b4bafd,HOST_I-V141-ATTEMPT-594f16d2-3772-4b5e-8b9e-d1983367f161,HOST_I-V142-ATTEMPT-2bfb5f92-a695-4df7-b65b-3f9804cb1ace,HOST_I-V143-ATTEMPT-9b19acc2-51b5-4d5f-a42a-797ad5a45d5f,HOST_I-V144-ATTEMPT-fa62bb1a-b56e-4da7-bff5-85f35792b7d4,HOST_I-V145-ATTEMPT-069bd9b9-7aac-4042-8955-f4a81ff612df,HOST_I-V146-ATTEMPT-0d0f9c90-be97-49cf-ad10-12437267b85c,HOST_I-V147-ATTEMPT-b0d51d9e-2895-4656-a7cd-73316e26eb48,HOST_I-V148-ATTEMPT-69715f8c-af4a-4c6c-b9aa-14368497ef35,HOST_I-V149-ATTEMPT-43e020f7-6d1f-4144-a5bf-916e34a41166,HOST_I-V150-ATTEMPT-71cb0a59-d775-46f3-83c5-1d042bafe3f7,HOST_I-V151-ATTEMPT-64dd9f07-8b08-4ffa-960b-036304fc3520,HOST_I-V152-ATTEMPT-eba0f7ce-2064-4070-92f5-86aaae604d66,HOST_I-V153-ATTEMPT-40d765ef-c92b-4dee-85f7-2e6e667a2d75,HOST_I-V154-ATTEMPT-8bfc75b4-182f-4366-9f55-bfeaf84dc420,HOST_I-V155-ATTEMPT-5e8bee95-2696-4197-9a1e-b051c2c94f63,HOST_I-V156-ATTEMPT-d7def7ff-3af4-43ae-b44d-946fc1ab09c4,HOST_I-V157-ATTEMPT-286893f6-19dc-445e-9956-8c7966e22eef,HOST_I-V158-ATTEMPT-1c832026-f732-490a-b9ce-6ab4ff6ac21d,HOST_I-V159-ATTEMPT-a70646e1-cd90-4a95-ac5c-eeeecc2d804c,HOST_I-V160-ATTEMPT-ea1f649d-131a-4ebd-8a30-e3c8d93af5b1,HOST_I-V161-ATTEMPT-2232032f-02d2-4b6f-a6f6-807b50de4195,HOST_I-V162-ATTEMPT-cd4b62aa-3e8b-4e86-ae28-ee3c02693a4c,HOST_I-V163-ATTEMPT-701b4cfe-4f8f-4d01-a7f8-cbc82eea7111,HOST_I-V164-ATTEMPT-cc07c0ff-ee8b-48c7-8509-0f4950b8f1c8,HOST_I-V165-ATTEMPT-f681b9b7-a23d-4167-b093-c7da607903f0,HOST_I-V166-ATTEMPT-e5e86df7-bc9b-4cf3-9af5-beec5dd2848b,HOST_I-V167-ATTEMPT-4f478918-c4c2-4f61-9685-c2ffe5601154,HOST_I-V168-ATTEMPT-eb5902a3-f539-4370-9690-e9c4b21e5b66
latest_failed_attempt=HOST_I-V168-ATTEMPT-eb5902a3-f539-4370-9690-e9c4b21e5b66
latest_failed_capture_attempt=ef21332847ba3511f5e5d09bd47b0d799e7ec1deaf517aebb253f922782b3ae7
latest_failed_attempt_class=SOURCE_SIGNATURE_INVALID
latest_failed_attempt_analysis=SIGNED_DEBIAN_DERIVED_ROW_PROJECTED_ZERO_REDIRECTS_BUT_SNAPSHOT_RETURNED_SAME_HOST_302
latest_failed_attempt_network=SIGNED_INDEX_CAPTURE_AND_DERIVATION_COMPLETED_FIRST_PACKAGE_REDIRECT_REJECTED
latest_failed_attempt_receipt=CONSUMED
latest_failed_attempt_output=EMPTY_RESPONSE_SET_AND_CAS
failed_source_id=SL-DEBIAN-BINARY-BASH-5-2-15-2-B13-AMD64-82130bb6a560cd2a
failed_redirect_status=302
failed_redirect_source_host=snapshot.debian.org
failed_redirect_destination_host=snapshot.debian.org
package_redirect_policy=EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1
package_redirect_count=1
package_redirect_object=LOWERCASE_HEX_WIDTH_40
package_redirect_filename=SAME_DECODED_SIGNED_INDEX_BASENAME
package_redirect_userinfo_query_fragment=FORBIDDEN
terminal_payload=EXACT_SIGNED_INDEX_SIZE_AND_SHA256
latest_failed_attempt_evidence=reports/v1_0/provenance/native-toolchain-v59/failed-attempts/HOST_I-V168-eb5902a3-failure.json
latest_failed_attempt_evidence_sha256=038413d430f423e0504b07d064997a3cc58d36e5a7254be2b2fc4767612d9485
repair_diagnostic=reports/v1_0/provenance/native-toolchain-v59/diagnostics/derived-debian-snapshot-redirect-successor-v169.v1.json
repair_diagnostic_sha256=ef0d9beb4b2c9a9bdcad885b9fa4c7b04704e4a5ce0c0268f95c82cd90261787
repair_diagnostic_evidence_class=SEALED_FAILURE_PLUS_SIGNED_INDEX_DERIVATION_AND_SANITIZED_REDIRECT_IDENTITY
native_authority=docs/architecture/native_toolchain_capsule_v60.md
native_authority_sha256=9fb45cd4141d03a295dd962f60965fe7fe4818e811918fbf36bb4a520651d82f
capture_producer=tools/cmd/capture-native-bootstrap-sources/main.go
capture_producer_sha256=8410bcd9f66e99a775c19bdcf8bf02af1e65d0df7a6bf55e57cd05ca7d322be2
derived_debian_redirect_authority_change=ADD_EXACT_STRUCTURAL_POLICY_TO_ACTIVE_DEBIAN_RULE
derived_debian_redirect_capture=RECORD_EXACT_ACCEPTED_ROW_AND_TERMINAL_PATH
derived_debian_redirect_replay=SOURCE_DISJOINT_STRUCTURAL_VALIDATION_AND_CANONICAL_ROW_COMPARE
generic_redirect_following=FORBIDDEN
network_authority_change=NONE
payload_authority_change=NONE_SIGNED_DEBIAN_INDEX_PATH_SIZE_AND_SHA256_UNCHANGED
source_url_recording=SANITIZED_IDENTITY_ONLY
query_value_recording=FORBIDDEN
payload_byte_recording=FORBIDDEN
kit_launcher_renderer=scripts/release/v1_0/native_source_capture_kit_v60.py
kit_launcher_renderer_sha256=d2da048658795eb99bde1b84b13681484965f04c5ab9d96127253678c4053004
intel_output=reports/v1_0/provenance/native-toolchain-v60/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v60/source-amd
recipe=docs/release/v1_0/native-bootstrap-recipe.v46.json
recipe_sha256=a706ec39af6a62ba7ef094d974340c80dedd62d983c6e4cc8fa64e405f3bced5
recipe_id=24c179c435447d2ab595852e47248639be226bcf9dd7f4f330ff17746ef8c1e8
command_registry=docs/release/v1_0/native-command-source-registry.v45.json
command_registry_id=61f31b943383ebd5ac2aadaf221a3f17f90684d758a640a36d54ee9803bbf084
destination_set_sha256=03b5cf1849bab0b8d8d6c8c78c34d24e7c51753e3b352766a966bf15b4f3e7b4
native_authority_change=V60_BOUNDED_DERIVED_DEBIAN_SNAPSHOT_REDIRECT_RULE_ONLY
recipe_registry_destination_change=V59_V45_V44_TO_V60_V46_V45
current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED
future_capture=SEPARATE_PRODUCT_V169_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED
amd_capture=WAIT_FOR_INTEL_SUCCESS
external_publication=NOT_AUTHORIZED
source_path_count=659
source_path_set_sha256=7635e6c6197c0c704d39d5d873281fdd91ef607cb1c313d6b6228265a42fdbe4
repair_row_count=7
repair_row_set_sha256=7e7205ce8efa40821f432daa7be7ed50f0be0a2b12d7596175885e8b06c0494a
```
<!-- END TETRA_V1_DERIVED_DEBIAN_SNAPSHOT_REDIRECT_SUCCESSOR_V1 -->

<!-- BEGIN TETRA_V1_DERIVED_DEBIAN_SNAPSHOT_REDIRECT_REPAIR_ROWS_V1 -->
```text
V1-000A|capture_attempt|V168_RECEIPT_CONSUMED|V169_FRESH_RECEIPT_REQUIRED
V1-000A|capture_output|V59_FAILURE_RECEIPT_ONLY|V60_NEW_WRITE_ONLY
V1-000A|derived_debian_redirect|UNLISTED_SNAPSHOT_302|EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1
V1-000A|latest_capture_failure_class|SOURCE_SIGNATURE_INVALID_UNLISTED_REDIRECT|BOUNDED_SNAPSHOT_REDIRECT_SUCCESSOR
V1-000A|network_state|SIGNED_DEBIAN_CLOSURE_DERIVED_FIRST_PACKAGE_REDIRECT_REJECTED|UNCHANGED_DIRECT_ANONYMOUS_HTTPS_POLICY
V1-000A|recipe_registry_destination|V59_RECIPE_V45_REGISTRY_V44|V60_RECIPE_V46_REGISTRY_V45
V1-000A|source_and_network_authority|SIGNED_DEBIAN_INDEX_PATH_SIZE_SHA256|UNCHANGED
```
<!-- END TETRA_V1_DERIVED_DEBIAN_SNAPSHOT_REDIRECT_REPAIR_ROWS_V1 -->
