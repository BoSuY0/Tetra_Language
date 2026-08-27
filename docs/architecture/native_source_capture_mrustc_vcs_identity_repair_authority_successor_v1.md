# Native source capture MRustC VCS-identity repair authority successor

V134 preserves immutable V133 and all sixteen consumed HOST_I attempts.
The V133 attempt failed closed because the MRustC row omitted peeled_commit and tree.
Its response set and CAS stayed empty. The receipt is consumed and no retry is permitted.
An existing local Git object database rehashed the exact selected commit and tree.
No network access was used.
V134 selects Native V32. Recipe V18 changes only the MRustC peeled commit and tree.
Every V31 source URL, redirect, size, digest, authentication object, HTTP header,
signature policy, terminal rule, derivation rule, and executable topology remains unchanged.
The independent pair verifier now selects V32 and retains V28 through V31 for historical replay.
Command registry V17 advances only capture and pair verification to the recipe V18 schema role.
A fresh external receipt is mandatory for the corrected HOST_I generation.
The network policy is direct anonymous HTTPS with no proxy, credential, repository mount,
ambient trust store, or retry.
The two site receipts must bind distinct lease, attempt, and independence-domain identities.
V1-000A evidence waits for the two external site receipts. No fixture is promotion evidence.
No external publication is authorized.

<!-- BEGIN TETRA_V1_MRUSTC_VCS_IDENTITY_AUTHORITY_SUCCESSOR_V1 -->
```text
schema=tetra.v1.native-source-capture-mrustc-vcs-identity-repair-authority-successor.v1
decision=ADR-NATIVE-SOURCE-CAPTURE-MRUSTC-VCS-IDENTITY-REPAIR-AUTHORITY-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v133.json
predecessor_sha256=5569ba58a3c624a5ab200841c5898316ab83e1d5badff2dc76acf730fa2d77c7
predecessor_source_commit=fc3c13d1e71907341a4e48f07942d3d7093e3a90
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
failed_attempts=HOST_I-ATTEMPT-453023ed-5f18-47dc-964d-86651cd7af8e,HOST_I-V119-ATTEMPT-4e1cb97a-f7d5-46a3-8afc-01fa2dc1e809,HOST_I-V120-ATTEMPT-cb07b2e7-0cd4-414d-a66a-bec0743b170f,HOST_I-V121-ATTEMPT-411131b6-d228-48aa-b2f7-264baed50fdb,HOST_I-V122-ATTEMPT-7fb23c03-a3e7-4a50-bfe1-2c6ec96ec4e9,HOST_I-V123-ATTEMPT-80e86f7b-71ba-4aed-b661-7c37987ced33,HOST_I-V124-ATTEMPT-f5b009ea-85f1-4caa-8580-6a2b7ccbde3f,HOST_I-V125-ATTEMPT-222ae420-6af8-4494-9249-c6f877d8caa1,HOST_I-V126-ATTEMPT-c5322fea-cebc-4e4c-a740-6b4c7372bd24,HOST_I-V127-ATTEMPT-4b51ea1e-2fa6-4698-8228-4d5b55ea0a0d,HOST_I-V128-ATTEMPT-42ef60cd-51da-401c-bf3e-53b06d657301,HOST_I-V129-ATTEMPT-6ed8518e-a4cb-4a91-a3a7-d4376bea759b,HOST_I-V130-ATTEMPT-35dd911c-e36f-44d9-981d-56c6cb227ceb,HOST_I-V131-ATTEMPT-2a50e9ac-f068-480a-8d9d-01f3771cb34d,HOST_I-V132-ATTEMPT-715856b3-b254-4d6a-b27c-c28101b8ca61,HOST_I-V133-ATTEMPT-21c1db60-3e70-4388-b357-e2bc313a9916
latest_failed_capture_attempt=7bfa0c8c97562086d62876442d0d439bd2e7ae76c2f70be90b3f5e2c10e62c6c
latest_failed_attempt_failure=SOURCE_SIGNATURE_INVALID:MRUSTC_VCS_IDENTITY_MISSING
latest_failed_attempt_source_id=SL-MRUSTC-0_12_0
latest_failed_attempt_network=STARTED
latest_failed_attempt_receipt=CONSUMED
latest_failed_attempt_response_set=EMPTY
latest_failed_attempt_cas=EMPTY
native_authority=docs/architecture/native_toolchain_capsule_v32.md
native_authority_sha256=7ee3c018aaadbb5eb5801374b72218b832c39769e95840d2b5a991e16ff1040b
recovery_receipt=FRESH_EXTERNAL_RECEIPT_REQUIRED
distinct_lease_attempt_independence_domains=REQUIRED
recipe=docs/release/v1_0/native-bootstrap-recipe.v18.json
recipe_sha256=c982155a3be6f8d97d554c75e85651251ff6db2ee11bcc0e1d2ce7f52a5f86c2
recipe_id=ca2cbac1df6185f7cf288a7fc420b50970ea163eb121509cdc77cd4477033d55
command_registry=docs/release/v1_0/native-command-source-registry.v17.json
command_registry_sha256=588b2c67fa8d4064dbf35cd12fc79ae771e54d47bfd18b9b3a993d071b7538cb
command_registry_id=7ede2409cc4dee1d5d3163e81b63bc3c3ddb0dc7a13d39d3de08eff2c1793599
destination_set_sha256=f353ab46d7a2c6b7e10c38551f8f80fb0f5c3c65ac2764226b66ac21cc0b64a1
repair_diagnostic=reports/v1_0/provenance/native-toolchain-v31/diagnostics/mrustc-vcs-identity-v134.v1.json
repair_diagnostic_sha256=71ad9eb8a296f519088e50df7881a67c4a53c24ad9d9987fcbdbc844b2d5fdf7
repair_diagnostic_evidence_class=REPAIR_DIAGNOSIS_ONLY
acquisition_identity_change=MRUSTC_PEELED_COMMIT_AND_TREE_ONLY
mrustc_peeled_commit=2d14b09a7e75166bec4413f48f61e3b3cd4de8ca
mrustc_tree=7a2135bf0768053832312e17c2568005f61d9dec
pair_verifier_active_authority=V32
pair_verifier_v28_v31=HISTORICAL_REPLAY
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
intel_output=reports/v1_0/provenance/native-toolchain-v32/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v32/source-amd
ca_bundle=tools/roadmapexec/capsule/ca/ca-bundle.pem
ca_bundle_sha256=d008b552aa3f17669946adec8aea3e2cec421f6daed602561cd56a28992f6aa5
debian_keyring_sha256=506b815cbb32d9b6066b4a2aa524071e071761e7e7f68c3ac74f3061ba852017
external_publication=NOT_AUTHORIZED
source_path_count=170
source_path_set_sha256=8a05a0afedf61fb0ec9875ead3dcd92886a47e96fbbf5d6928d890cf2f4f9348
repair_row_count=11
repair_row_set_sha256=279181e355d5e55829701480bb626d0b1cd6e86f00dec58b14523819ed402816
```
<!-- END TETRA_V1_MRUSTC_VCS_IDENTITY_AUTHORITY_SUCCESSOR_V1 -->

<!-- BEGIN TETRA_V1_MRUSTC_VCS_IDENTITY_REPAIR_ROWS_V1 -->
```text
V1-000A|acquisition_identity|V31_MRUSTC_VCS_INCOMPLETE|V32_MRUSTC_COMMIT_TREE_BOUND
V1-000A|capture_consumer_schema_role|RECIPE_V17|RECIPE_V18
V1-000A|failed_attempt_receipt|FIFTEEN_CONSUMED|SIXTEEN_CONSUMED_AND_FORBIDDEN
V1-000A|http_user_agent|TETRA_NATIVE_SOURCE_CAPTURE_V1_EXACT|UNCHANGED_EXACT
V1-000A|latest_failure|SOURCEFORGE_REJECTED_GO_DEFAULT_USER_AGENT|MRUSTC_VCS_IDENTITY_MISSING
V1-000A|mrustc_vcs_identity|PEELED_COMMIT_AND_TREE_EMPTY|FROZEN_COMMIT_AND_TREE_BOUND
V1-000A|output_roots|NATIVE_TOOLCHAIN_V31|NATIVE_TOOLCHAIN_V32
V1-000A|pair_verifier_authority|V27_ACTIVE_V28_V31_ABSENT|V32_ACTIVE_V28_V31_HISTORICAL
V1-000A|recipe_registry_destination|V31_RECIPE_V17_REGISTRY_V16|V32_RECIPE_V18_REGISTRY_V17
V1-000A|recovery_authority|V133_RETRY|V134_FRESH_RECEIPT_GENERATION
V1-000A|terminal_acceptance_policy|FAIL_CLOSED|UNCHANGED_FAIL_CLOSED
```
<!-- END TETRA_V1_MRUSTC_VCS_IDENTITY_REPAIR_ROWS_V1 -->
