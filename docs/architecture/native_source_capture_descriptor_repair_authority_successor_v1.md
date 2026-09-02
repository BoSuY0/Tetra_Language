# Native source capture descriptor repair authority successor

V119 preserves immutable V118.
The first authorized HOST_I attempt failed before network access because the launcher passed
sealed inputs as read-write descriptors while the producer requires read-only access.
V119 preserves that failed attempt, consumes its receipt, reopens sealed inputs read-only,
and creates every producer and verifier output as a new write-only descriptor.
A fresh external receipt is mandatory for the post-repair HOST_I generation.
The network policy is direct anonymous HTTPS with no proxy, credential, repository mount,
ambient trust store, or retry.
The two site receipts must bind distinct lease, attempt, and independence-domain identities.
V1-000A evidence is the invalidation root and waits for the two external site receipts.
No fixture is promotion evidence.
No external publication is authorized.

<!-- BEGIN TETRA_V1_NATIVE_SOURCE_CAPTURE_DESCRIPTOR_REPAIR_AUTHORITY_SUCCESSOR_V1 -->
```text
schema=tetra.v1.native-source-capture-descriptor-repair-authority-successor.v1
decision=ADR-NATIVE-SOURCE-CAPTURE-DESCRIPTOR-REPAIR-AUTHORITY-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v118.json
predecessor_sha256=4debb1b84bd7ccfa56e177dccabec444f4c8b9fdc704c0f2a71f0fc0eaa75547
predecessor_source_commit=3c9fa2c7502be146da7a40c68bfc946e2f64fe72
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
failed_attempt=HOST_I-ATTEMPT-453023ed-5f18-47dc-964d-86651cd7af8e
failed_attempt_failure=SEALED_INPUT_ACCESS_INVALID
failed_attempt_network=NOT_STARTED
failed_attempt_receipt=CONSUMED
recovery_receipt=FRESH_EXTERNAL_RECEIPT_REQUIRED
distinct_lease_attempt_independence_domains=REQUIRED
recipe=docs/release/v1_0/native-bootstrap-recipe.v4.json
recipe_sha256=af8cf55cb148414908613ac07e229a0cc3e0af7629df0e565bd66e21f222e507
command_registry=docs/release/v1_0/native-command-source-registry.v3.json
command_registry_sha256=b6b2d92818cb69eed695f1991acdb52f50bdbfe60a3ef7abefb5aa1b72aab11c
ca_bundle=tools/roadmapexec/capsule/ca/ca-bundle.pem
ca_bundle_sha256=d008b552aa3f17669946adec8aea3e2cec421f6daed602561cd56a28992f6aa5
debian_keyring_sha256=506b815cbb32d9b6066b4a2aa524071e071761e7e7f68c3ac74f3061ba852017
external_publication=NOT_AUTHORIZED
source_path_count=26
source_path_set_sha256=e480cb64c577f563c8c70cac153bcd458440d283b55adc2ac712f08c942cdd1f
repair_row_count=6
repair_row_set_sha256=1cd5cc2ed01431a259f821b7fc7460fd80e28b53d3e0952be488956f7f28f0dc
```
<!-- END TETRA_V1_NATIVE_SOURCE_CAPTURE_DESCRIPTOR_REPAIR_AUTHORITY_SUCCESSOR_V1 -->

<!-- BEGIN TETRA_V1_NATIVE_SOURCE_CAPTURE_DESCRIPTOR_REPAIR_ROWS_V1 -->
```text
V1-000A|failed_attempt|ABSENT|HOST_I_ATTEMPT_453023ED_SEALED_INPUT_ACCESS_INVALID
V1-000A|failed_attempt_network|UNKNOWN|NOT_STARTED
V1-000A|failed_attempt_receipt|REUSABLE|CONSUMED_AND_FORBIDDEN
V1-000A|launcher.input_descriptor_access|SEALED_READ_WRITE|SEALED_READ_ONLY_REOPEN
V1-000A|launcher.output_descriptor_access|NEW_READ_WRITE|NEW_WRITE_ONLY
V1-000A|recovery_authority|SAME_GENERATION_RETRY|V119_FRESH_RECEIPT_GENERATION
```
<!-- END TETRA_V1_NATIVE_SOURCE_CAPTURE_DESCRIPTOR_REPAIR_ROWS_V1 -->
