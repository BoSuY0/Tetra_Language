# Native source capture HTTP terminal identity diagnostic authority successor

V132 preserves immutable V131 and all fourteen consumed HOST_I attempts.
The V131 HOST_I attempt reached the network once and failed with an HTTP terminal identity mismatch.
Its response set and CAS stayed empty. The receipt is consumed and no retry is permitted.
The V29 producer did not emit the source, object, redirect ordinal, expected redirect count, status,
or sanitized terminal identity. The underlying network defect is therefore unknown.
V132 selects Native V30. Recipe V16 preserves every V29 acquisition identity and executable row.
The producer now binds the missing context in the failure diagnostic.
It omits the query and user information.
The terminal acceptance policy remains fail-closed. No locator, redirect, status, size,
hash, or signature policy changes.
Command registry V15 advances only capture and pair verification to the recipe V16 schema role.
A fresh external receipt is mandatory for the corrected HOST_I generation.
The network policy is direct anonymous HTTPS with no proxy, credential, repository mount,
ambient trust store, or retry.
The two site receipts must bind distinct lease, attempt, and independence-domain identities.
V1-000A evidence waits for the two external site receipts. No fixture is promotion evidence.
No external publication is authorized.

<!-- BEGIN TETRA_V1_HTTP_TERMINAL_IDENTITY_DIAGNOSTIC_AUTHORITY_SUCCESSOR_V1 -->
```text
schema=tetra.v1.native-source-capture-http-terminal-identity-diagnostic-authority-successor.v1
decision=ADR-NATIVE-SOURCE-CAPTURE-HTTP-TERMINAL-IDENTITY-DIAGNOSTIC-AUTHORITY-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v131.json
predecessor_sha256=7b68bfa3a2e391662e470df90c759e8ce645fa64a093b84ad8adc4555f39d111
predecessor_source_commit=37a2229d553d963218ae7834f251512bde2e2136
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
failed_attempts=HOST_I-ATTEMPT-453023ed-5f18-47dc-964d-86651cd7af8e,HOST_I-V119-ATTEMPT-4e1cb97a-f7d5-46a3-8afc-01fa2dc1e809,HOST_I-V120-ATTEMPT-cb07b2e7-0cd4-414d-a66a-bec0743b170f,HOST_I-V121-ATTEMPT-411131b6-d228-48aa-b2f7-264baed50fdb,HOST_I-V122-ATTEMPT-7fb23c03-a3e7-4a50-bfe1-2c6ec96ec4e9,HOST_I-V123-ATTEMPT-80e86f7b-71ba-4aed-b661-7c37987ced33,HOST_I-V124-ATTEMPT-f5b009ea-85f1-4caa-8580-6a2b7ccbde3f,HOST_I-V125-ATTEMPT-222ae420-6af8-4494-9249-c6f877d8caa1,HOST_I-V126-ATTEMPT-c5322fea-cebc-4e4c-a740-6b4c7372bd24,HOST_I-V127-ATTEMPT-4b51ea1e-2fa6-4698-8228-4d5b55ea0a0d,HOST_I-V128-ATTEMPT-42ef60cd-51da-401c-bf3e-53b06d657301,HOST_I-V129-ATTEMPT-6ed8518e-a4cb-4a91-a3a7-d4376bea759b,HOST_I-V130-ATTEMPT-35dd911c-e36f-44d9-981d-56c6cb227ceb,HOST_I-V131-ATTEMPT-2a50e9ac-f068-480a-8d9d-01f3771cb34d
latest_failed_capture_attempt=4ad8699e575875b8ebf887e4491ff2568da8f74274b69ea5b9edca44453b5bac
latest_failed_attempt_failure=SOURCE_SIGNATURE_INVALID:HTTP_TERMINAL_IDENTITY_MISMATCH
latest_failed_attempt_terminal_context=UNKNOWN_NOT_EMITTED
latest_failed_attempt_network=STARTED
latest_failed_attempt_receipt=CONSUMED
latest_failed_attempt_response_set=EMPTY
latest_failed_attempt_cas=EMPTY
native_authority=docs/architecture/native_toolchain_capsule_v30.md
native_authority_sha256=b66556e981eed9108d82f808224c94b0e02822f1f97a2f60f4c8cb73aec73106
recovery_receipt=FRESH_EXTERNAL_RECEIPT_REQUIRED
distinct_lease_attempt_independence_domains=REQUIRED
recipe=docs/release/v1_0/native-bootstrap-recipe.v16.json
recipe_sha256=79991c0b0c8106778acb826e9b2170f9f0a41a86df9eaa4c8d3506d384322456
recipe_id=63664e0960615d0ec74a267b74712577086df12194567d2acb36e3d893181ace
command_registry=docs/release/v1_0/native-command-source-registry.v15.json
command_registry_sha256=2b15bc2c72cda8ed36412ba896356a8cf32873e936a0c9d3fc323a1ac54f11ba
command_registry_id=a7e023facb8fa55625fd466e5dd4d2fee2591f73f32eb8aedb86da332998a62d
destination_set_sha256=0ea0b9395a02c6790c81ccf3d7d3c3c72ef23551d2a127a69cab42b6cb990335
repair_diagnostic=reports/v1_0/provenance/native-toolchain-v29/diagnostics/http-terminal-identity-v132.v1.json
repair_diagnostic_sha256=42308bd4e018757006a796ad9278e942ecf54fbbce638d63ecf6b99b0d207cc0
repair_diagnostic_evidence_class=REPAIR_DIAGNOSIS_ONLY
acquisition_identity_change=NONE
terminal_acceptance_policy=UNCHANGED_FAIL_CLOSED
terminal_diagnostic_fields=SOURCE_ID,OBJECT_ID,REDIRECT_ORDINAL,EXPECTED_REDIRECT_COUNT,STATUS,TERMINAL_SCHEME_HOST_PATH
terminal_query_disclosure=FORBIDDEN
terminal_userinfo_disclosure=FORBIDDEN
generic_post_expiry=FORBIDDEN
gmp_post_expiry=EXACT_FROZEN_TUPLE_ONLY
mpc_post_expiry=EXACT_FROZEN_TUPLE_ONLY
binutils_post_expiry=EXACT_FROZEN_TUPLE_ONLY
generic_openpgp_sha1=FORBIDDEN
exact_gcc_sha1_tuple=REQUIRED
smart_http_close_policy=BOUNDED_DRAIN_THROUGH_HASHING_OBSERVER_THEN_CLOSE_V1
intel_output=reports/v1_0/provenance/native-toolchain-v30/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v30/source-amd
ca_bundle=tools/roadmapexec/capsule/ca/ca-bundle.pem
ca_bundle_sha256=d008b552aa3f17669946adec8aea3e2cec421f6daed602561cd56a28992f6aa5
debian_keyring_sha256=506b815cbb32d9b6066b4a2aa524071e071761e7e7f68c3ac74f3061ba852017
external_publication=NOT_AUTHORIZED
source_path_count=150
source_path_set_sha256=58fe1cb51c34a3beefbc5777a84bc36a97a423d9351fb7f9a58fbb1d393ae1e1
repair_row_count=10
repair_row_set_sha256=0ce87263dfd1486a1be18933aa3ad6680cf0f029ffc7066f2586c8b80e770961
```
<!-- END TETRA_V1_HTTP_TERMINAL_IDENTITY_DIAGNOSTIC_AUTHORITY_SUCCESSOR_V1 -->

<!-- BEGIN TETRA_V1_HTTP_TERMINAL_IDENTITY_DIAGNOSTIC_REPAIR_ROWS_V1 -->
```text
V1-000A|acquisition_identity|V29_EXACT_PLAN|V30_UNCHANGED_EXACT_PLAN
V1-000A|capture_consumer_schema_role|RECIPE_V15|RECIPE_V16
V1-000A|failed_attempt_receipt|THIRTEEN_CONSUMED|FOURTEEN_CONSUMED_AND_FORBIDDEN
V1-000A|http_terminal_context|GENERIC_ERROR|QUERY_FREE_SOURCE_OBJECT_REDIRECT_STATUS_TERMINAL
V1-000A|latest_failure|GNU_PRIMARY_EXPIRED_AT_SIGNATURE_TIME|HTTP_TERMINAL_IDENTITY_UNKNOWN_CONTEXT
V1-000A|output_roots|NATIVE_TOOLCHAIN_V29|NATIVE_TOOLCHAIN_V30
V1-000A|query_disclosure|UNSPECIFIED|FORBIDDEN
V1-000A|recipe_registry_destination|V29_RECIPE_V15_REGISTRY_V14|V30_RECIPE_V16_REGISTRY_V15
V1-000A|recovery_authority|V131_RETRY|V132_FRESH_RECEIPT_GENERATION
V1-000A|terminal_acceptance_policy|FAIL_CLOSED|UNCHANGED_FAIL_CLOSED
```
<!-- END TETRA_V1_HTTP_TERMINAL_IDENTITY_DIAGNOSTIC_REPAIR_ROWS_V1 -->
