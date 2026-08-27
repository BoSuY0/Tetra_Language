# Native source capture HTTP user-agent authority successor

V133 preserves immutable V132 and all fifteen consumed HOST_I attempts.
The V132 HOST_I attempt reached the exact pinned ISL URL once and received HTTP 403.
Its response set and CAS stayed empty. The receipt is consumed and no retry is permitted.
A controlled replay proved that SourceForge accepts the same request and pinned bytes
when the producer sends User-Agent: Tetra-Native-Source-Capture/1.0.
V133 selects Native V31. Recipe V17 preserves every V30 acquisition and executable identity.
Every producer HTTPS GET now sends the exact explicit user agent and Accept-Encoding: identity.
The terminal acceptance policy remains fail-closed. No locator, redirect, status, size, hash,
authentication, signature, or executable topology policy changes.
Command registry V16 advances only capture and pair verification to the recipe V17 schema role.
A fresh external receipt is mandatory for the corrected HOST_I generation.
The network policy is direct anonymous HTTPS with no proxy, credential, repository mount,
ambient trust store, or retry.
The two site receipts must bind distinct lease, attempt, and independence-domain identities.
V1-000A evidence waits for the two external site receipts. No fixture is promotion evidence.
No external publication is authorized.

<!-- BEGIN TETRA_V1_HTTP_USER_AGENT_AUTHORITY_SUCCESSOR_V1 -->
```text
schema=tetra.v1.native-source-capture-http-user-agent-authority-successor.v1
decision=ADR-NATIVE-SOURCE-CAPTURE-HTTP-USER-AGENT-AUTHORITY-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v132.json
predecessor_sha256=aae628b0955e7bf04ebb28270c687fafdf07fa195e39991f28de95362d383f63
predecessor_source_commit=a560ffd56ad55312c9673f030ab831da8ad5d323
root_phase=V1-000A#evidence
next_ready_phase=V1-000A#evidence
readiness=WAITING_EXTERNAL_CAPABILITY
capability=CAP-NATIVE-SOURCE-CAPTURE-V1
site_count=2
site_profiles=HOST_I,HOST_A
capture_argv_profile=FD_3_4_5_TO_6_7_8
verify_argv_profile=FD_3_THROUGH_11
network_policy=DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1
fixture_receipts=FORBIDDEN
input_descriptor_access=SEALED_READ_ONLY_REOPEN
output_descriptor_access=NEW_WRITE_ONLY
failed_attempts=HOST_I-ATTEMPT-453023ed-5f18-47dc-964d-86651cd7af8e,HOST_I-V119-ATTEMPT-4e1cb97a-f7d5-46a3-8afc-01fa2dc1e809,HOST_I-V120-ATTEMPT-cb07b2e7-0cd4-414d-a66a-bec0743b170f,HOST_I-V121-ATTEMPT-411131b6-d228-48aa-b2f7-264baed50fdb,HOST_I-V122-ATTEMPT-7fb23c03-a3e7-4a50-bfe1-2c6ec96ec4e9,HOST_I-V123-ATTEMPT-80e86f7b-71ba-4aed-b661-7c37987ced33,HOST_I-V124-ATTEMPT-f5b009ea-85f1-4caa-8580-6a2b7ccbde3f,HOST_I-V125-ATTEMPT-222ae420-6af8-4494-9249-c6f877d8caa1,HOST_I-V126-ATTEMPT-c5322fea-cebc-4e4c-a740-6b4c7372bd24,HOST_I-V127-ATTEMPT-4b51ea1e-2fa6-4698-8228-4d5b55ea0a0d,HOST_I-V128-ATTEMPT-42ef60cd-51da-401c-bf3e-53b06d657301,HOST_I-V129-ATTEMPT-6ed8518e-a4cb-4a91-a3a7-d4376bea759b,HOST_I-V130-ATTEMPT-35dd911c-e36f-44d9-981d-56c6cb227ceb,HOST_I-V131-ATTEMPT-2a50e9ac-f068-480a-8d9d-01f3771cb34d,HOST_I-V132-ATTEMPT-715856b3-b254-4d6a-b27c-c28101b8ca61
latest_failed_capture_attempt=7bc06bf1c6ba64140c046ddfd31db72d111a3631e3c9f058968142f2f5b36e3b
latest_failed_attempt_failure=SOURCE_SIGNATURE_INVALID:HTTP_STATUS_403
latest_failed_attempt_terminal_context=EMITTED_QUERY_FREE
latest_failed_attempt_network=STARTED
latest_failed_attempt_receipt=CONSUMED
latest_failed_attempt_response_set=EMPTY
latest_failed_attempt_cas=EMPTY
native_authority=docs/architecture/native_toolchain_capsule_v31.md
native_authority_sha256=f69b2c79ad7a10d701da63ab5f2d599fed2edbe0a1f7311f91dd3c02fb9c0198
recovery_receipt=FRESH_EXTERNAL_RECEIPT_REQUIRED
distinct_lease_attempt_independence_domains=REQUIRED
recipe=docs/release/v1_0/native-bootstrap-recipe.v17.json
recipe_sha256=e6c94c07b421bca1663b49342f2e4dede52e785938b06889637346a72550f1fd
recipe_id=babcdaeadd0482f4d425130226930af79a0b7aa86fc4cdc2881a059c9b3ea3eb
command_registry=docs/release/v1_0/native-command-source-registry.v16.json
command_registry_sha256=6cec65689be24ab84f3cda6a0462f69c472692cdbbb6574a9bfd0da52697f284
command_registry_id=cd06506de68b8f6a3b2aa1208d5979db2726b6a4721ae8c465f6547bca696052
destination_set_sha256=0fbf84bcce26b4a665fbf5038f6808be64b93c15fca73fc2b8e3047e1bb8b073
repair_diagnostic=reports/v1_0/provenance/native-toolchain-v30/diagnostics/http-user-agent-v133.v1.json
repair_diagnostic_sha256=bc1a8faa3b9797531838efbc2becee03de1cfa3db3229838f424a84ae634b555
repair_diagnostic_evidence_class=REPAIR_DIAGNOSIS_ONLY
acquisition_identity_change=NONE
terminal_acceptance_policy=UNCHANGED_FAIL_CLOSED
http_user_agent=Tetra-Native-Source-Capture/1.0
http_user_agent_scope=EVERY_HTTPS_GET
accept_encoding=identity
source_locator_change=NONE
redirect_change=NONE
generic_post_expiry=FORBIDDEN
gmp_post_expiry=EXACT_FROZEN_TUPLE_ONLY
mpc_post_expiry=EXACT_FROZEN_TUPLE_ONLY
binutils_post_expiry=EXACT_FROZEN_TUPLE_ONLY
generic_openpgp_sha1=FORBIDDEN
exact_gcc_sha1_tuple=REQUIRED
smart_http_close_policy=BOUNDED_DRAIN_THROUGH_HASHING_OBSERVER_THEN_CLOSE_V1
intel_output=reports/v1_0/provenance/native-toolchain-v31/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v31/source-amd
ca_bundle=tools/roadmapexec/capsule/ca/ca-bundle.pem
ca_bundle_sha256=d008b552aa3f17669946adec8aea3e2cec421f6daed602561cd56a28992f6aa5
debian_keyring_sha256=506b815cbb32d9b6066b4a2aa524071e071761e7e7f68c3ac74f3061ba852017
external_publication=NOT_AUTHORIZED
source_path_count=160
source_path_set_sha256=03e66077359af65d4f7cb59488acb76632d818d6c21880db5c6ccd5e1031b46e
repair_row_count=10
repair_row_set_sha256=abb61b2e9023a925dd324d0e2a31190aad48b10040cbbea8e43ec32b20043571
```
<!-- END TETRA_V1_HTTP_USER_AGENT_AUTHORITY_SUCCESSOR_V1 -->

<!-- BEGIN TETRA_V1_HTTP_USER_AGENT_REPAIR_ROWS_V1 -->
```text
V1-000A|acquisition_identity|V30_EXACT_PLAN|V31_UNCHANGED_EXACT_PLAN
V1-000A|capture_consumer_schema_role|RECIPE_V16|RECIPE_V17
V1-000A|failed_attempt_receipt|FOURTEEN_CONSUMED|FIFTEEN_CONSUMED_AND_FORBIDDEN
V1-000A|http_user_agent|GO_DEFAULT|TETRA_NATIVE_SOURCE_CAPTURE_V1_EXACT
V1-000A|latest_failure|HTTP_TERMINAL_IDENTITY_403|SOURCEFORGE_REJECTED_GO_DEFAULT_USER_AGENT
V1-000A|output_roots|NATIVE_TOOLCHAIN_V30|NATIVE_TOOLCHAIN_V31
V1-000A|recipe_registry_destination|V30_RECIPE_V16_REGISTRY_V15|V31_RECIPE_V17_REGISTRY_V16
V1-000A|recovery_authority|V132_RETRY|V133_FRESH_RECEIPT_GENERATION
V1-000A|terminal_acceptance_policy|FAIL_CLOSED|UNCHANGED_FAIL_CLOSED
V1-000A|user_agent_scope|UNSPECIFIED|EVERY_HTTPS_GET
```
<!-- END TETRA_V1_HTTP_USER_AGENT_REPAIR_ROWS_V1 -->
