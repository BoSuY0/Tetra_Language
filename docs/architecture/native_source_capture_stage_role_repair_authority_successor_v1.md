# Native source capture stage-role repair authority successor

V121 preserves immutable V120 and all three consumed HOST_I attempts.
The V120 HOST_I attempt reached the network once and failed with
`SOURCE_ARTIFACT_DIGEST_MISMATCH: source archive stage identity mismatch`.
Its response set and CAS stayed empty. The producer authenticated the exact source bytes
as a SOURCE_INDEX object, then rejected the deduplicated stage because its role was not
SOURCE_ARCHIVE.
V121 selects Native V19. It normalizes that stage role only when the verified digest equals
the source row's exact digest. Recipe V5, command registry V4, and the destination set stay
unchanged. V121 does not mutate V18 or V120.
A fresh external receipt is mandatory for the corrected HOST_I generation.
The network policy is direct anonymous HTTPS with no proxy, credential, repository mount,
ambient trust store, or retry.
The two site receipts must bind distinct lease, attempt, and independence-domain identities.
V1-000A evidence is the invalidation root and waits for the two external site receipts.
No fixture is promotion evidence.
No external publication is authorized.

<!-- BEGIN TETRA_V1_NATIVE_SOURCE_CAPTURE_STAGE_ROLE_REPAIR_AUTHORITY_SUCCESSOR_V1 -->
```text
schema=tetra.v1.native-source-capture-stage-role-repair-authority-successor.v1
decision=ADR-NATIVE-SOURCE-CAPTURE-STAGE-ROLE-REPAIR-AUTHORITY-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v120.json
predecessor_sha256=57190ee5172966c1bed896888ed7e34ac002b9e42e79721afae6455d32ea2925
predecessor_source_commit=93ccfbaee5cb13b3561c728c36cd045bbe683b78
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
failed_attempts=HOST_I-ATTEMPT-453023ed-5f18-47dc-964d-86651cd7af8e,HOST_I-V119-ATTEMPT-4e1cb97a-f7d5-46a3-8afc-01fa2dc1e809,HOST_I-V120-ATTEMPT-cb07b2e7-0cd4-414d-a66a-bec0743b170f
latest_failed_capture_attempt=4d43d1dec1bb1522c6b53a1cd29538325b974b6a22fd2098454a043fedaf13f8
latest_failed_attempt_failure=SOURCE_ARTIFACT_DIGEST_MISMATCH:source_archive_stage_identity_mismatch
latest_failed_attempt_network=STARTED
latest_failed_attempt_receipt=CONSUMED
latest_failed_attempt_response_set=EMPTY
latest_failed_attempt_cas=EMPTY
native_authority=docs/architecture/native_toolchain_capsule_v19.md
native_authority_sha256=47cbcc1856a5006782e0e6890136be466b39c107ccc7193e2d2a64bffe9b9427
recovery_receipt=FRESH_EXTERNAL_RECEIPT_REQUIRED
distinct_lease_attempt_independence_domains=REQUIRED
recipe=docs/release/v1_0/native-bootstrap-recipe.v5.json
recipe_sha256=b657b7341baec5d0549e6b2379dc02d3bbbb6248882c2e91c9f8d4d981abcecf
recipe_id=f3ec2ce10a21d1e80e1ded9ca3c312f7788a2ff44a436f0d63d43ff90896c35c
command_registry=docs/release/v1_0/native-command-source-registry.v4.json
command_registry_sha256=f85c9dfb92eb2234133228d8b1f8136e855fe373b71d6adeb7baa266467cdce6
command_registry_id=8e64b15157270b3efcafbd865fdd8107252a581f76c29d1eb3c9a1107a53a669
destination_set_sha256=80d2154ebca24b6ccd5e0515c6d258bc13d34b59c0c6386e81e5cd33ad6427db
intel_output=reports/v1_0/provenance/native-toolchain-v18/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v18/source-amd
ca_bundle=tools/roadmapexec/capsule/ca/ca-bundle.pem
ca_bundle_sha256=d008b552aa3f17669946adec8aea3e2cec421f6daed602561cd56a28992f6aa5
debian_keyring_sha256=506b815cbb32d9b6066b4a2aa524071e071761e7e7f68c3ac74f3061ba852017
external_publication=NOT_AUTHORIZED
source_path_count=43
source_path_set_sha256=5325e832b43201cc8774ab9f8cd84b8cc79bf077092fcd321961605924389617
repair_row_count=7
repair_row_set_sha256=3330fcd43994b71e9d7b0c477335c66983eef8ff2e533a2cd0d07c10eb94f7f9
```
<!-- END TETRA_V1_NATIVE_SOURCE_CAPTURE_STAGE_ROLE_REPAIR_AUTHORITY_SUCCESSOR_V1 -->

<!-- BEGIN TETRA_V1_NATIVE_SOURCE_CAPTURE_STAGE_ROLE_REPAIR_ROWS_V1 -->
```text
V1-000A|failed_attempt|V118_AND_V119|V118_V119_V120_PRESERVED
V1-000A|failed_attempt_network|V119_NETWORK_STARTED|V120_NETWORK_STARTED_EMPTY_OUTPUTS
V1-000A|failed_attempt_receipt|V118_V119_CONSUMED|V118_V119_V120_CONSUMED_AND_FORBIDDEN
V1-000A|recipe_registry_destination|V18_IDENTITIES|UNCHANGED
V1-000A|recovery_authority|V120_RETRY|V121_FRESH_RECEIPT_GENERATION
V1-000A|source_archive_request|DEDUPLICATED_THEN_REJECTED|DEDUPLICATED_AND_ROLE_NORMALIZED
V1-000A|source_stage_role|SOURCE_INDEX|SOURCE_ARCHIVE_ON_EXACT_SOURCE_DIGEST
```
<!-- END TETRA_V1_NATIVE_SOURCE_CAPTURE_STAGE_ROLE_REPAIR_ROWS_V1 -->
