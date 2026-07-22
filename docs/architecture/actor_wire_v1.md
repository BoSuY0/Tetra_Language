# Tetra Actor Wire v1 Contract

Status: `DECIDED`

Decision ID: `TD-005-W`

Decision parent: `TD-005`

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

## 1. Provenance, problem and current observed state

This decision was made on branch `main` at
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09`. The current legacy source
`compiler/actorwire/frame.go` has SHA-256
`1b543c2610ca83fcc3911ae44517b52b2d7ac166ea12f9672c7d851c0bf1123e`. It uses
a fixed
60-byte little-endian frame, 16-bit identity and a one-slot Actor reference.
It cannot carry the v1 Actor identity, authenticated epochs or typed payload
contract and is diagnostic-only.

Independent inputs are `/root/p06_rebuttal`, `/root/p09_security_privacy`,
`/root/p11_ci_evidence`, `/root/p15_feasibility` and the bounded cross-contract
packet `/root/cross_contract_finalizer_audit`. They are agent review records,
not human signatures. TD-005-D consumes this canonical digest and owns the
remote-spawn, lease and remote-monitor lifecycle; this wire decision is the
sole authority for their network layouts and frame registry and therefore does
not embed the downstream TD-005-D file or canonical digest.

Problem: the legacy frame cannot authenticate the full cluster/node/Actor
incarnation, bind the generated Sendable registry or support owner-commit ACK
without compatibility ambiguity.

Source digests: `compiler/actorwire/frame.go` =
`1b543c2610ca83fcc3911ae44517b52b2d7ac166ea12f9672c7d851c0bf1123e`.
The frozen TD-005-L source-API digest is
`0fd516062ea487887cfbf2e5482d90b27158c43478272b373cc4b391edb09bb9`;
its physical ABI digest is
`a536a7feab89dfe02984051ad76ac15e546a69f6b219b919dc57c15bede5a211`.
The Wire contract consumes the Actor runtime-base digest, never kind 32. This
is the one-way Base-to-Wire edge required before D24 and the final integrated
aggregate are built.

## 2. Hard constraints and affected modules

Hard constraints are network-byte-order canonical encoding, authenticated full
identity including source Actor creation epoch, ACK only after receiver owner
commit, checked bounds before allocation, one closed Sendable registry, an
exhaustive frame/role/schema matrix, no downgrade and deterministic credit
rollback on every rejected or partial frame.

Affected modules and contracts are `compiler/actorwire`, Actor mailboxes and
runtime slots, Kernel reactor descriptors, node agent/broker transport, mTLS
identity/revocation, compiler serializer generation and Actor release evidence.

## 3. Alternatives and weighted decision matrix

Weights are correctness 30, security 20, v1 semantics 15, boundedness 15,
machine proof 10, performance 5 and migration cost 5.

| Alternative | Correct | Secure | v1 | Bounded | Proof | Perf | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Fixed big-endian typed header | 30 | 20 | 15 | 15 | 10 | 4 | 3 | **97** |
| Extend the legacy 60-byte frame | 9 | 8 | 6 | 12 | 5 | 5 | 4 | 49 |
| Self-describing map envelope | 18 | 13 | 12 | 6 | 5 | 2 | 2 | 58 |

The fixed typed header is selected. The legacy extension cannot carry full
epochs without compatibility ambiguity. A self-describing map increases parser
and allocation attack surface before authentication and reservation.

Rejected alternatives: extending the legacy frame and a self-describing map
envelope are both `REJECTED` for the reasons in the matrix above.

## 4. Selected design, exact invariants and physical wire layout

Every integer is network byte order, most-significant byte first. All are
unsigned except the explicitly declared signed i32 terminal reason-code fields;
status values are closed unsigned enums. The four-byte stream prefix is
`frame_bytes:u32` and must equal header plus payload bytes. It is not included
in `frame_bytes` or payload digest.

`ActorWireHeaderV1` is exactly 256 bytes. Payload is at most 65,536 bytes; a
decoded frame is at most 65,792 bytes and the stream record is at most 65,796
bytes. Allocation uses the existing 66,048-byte rounded frame credit.

The following UTF-8 bytes, with final LF and no CR, are the canonical preimage:

```text
schema=tetra.actor.wire.physical-abi.v1
encoding=network-byte-order
actor_language_source_api=0fd516062ea487887cfbf2e5482d90b27158c43478272b373cc4b391edb09bb9
actor_language_physical_abi=a536a7feab89dfe02984051ad76ac15e546a69f6b219b919dc57c15bede5a211
actor_runtime_base_sha256=b5ce0e2a76a2020b7ef1dd0dd55e3e8291f8e69ed6649ba0923b09fc3ea6076c
dependency_boundary|Wire_consumes_Actor_runtime_base|Wire_must_not_consume_kind32_or_D24
stream_prefix|size=4|frame_bytes|u32
header|size=256|align=1
header|0|magic|u8[8]=5445545241435431
header|8|version|u16=1
header|10|header_bytes|u16=256
header|12|frame_type|u16
header|14|flags|u16
header|16|total_bytes|u32
header|20|payload_bytes|u32
header|24|cluster_id_digest|u8[16]
header|40|schema_prefix|u8[16]
header|56|schema_registry_digest|u8[32]
header|88|source_node_id|u32
header|92|destination_node_id|u32
header|96|source_node_epoch|u64
header|104|destination_node_epoch|u64
header|112|source_actor_slot|u32
header|116|destination_actor_slot|u32
header|120|source_actor_generation|u64
header|128|destination_actor_generation|u64
header|136|stream_epoch|u64
header|144|sequence|u64
header|152|message_id|u8[16]
header|168|correlation_id|u8[16]
header|184|ttl_millis|u32
header|188|attempt|u32
header|192|payload_digest|u8[32]
header|224|status_code|u32
header|228|error_detail_code|u32
header|232|trace_id|u8[16]
header|248|source_creation_epoch|u64
frame_type|HELLO=1
frame_type|HELLO_ACK=2
frame_type|MESSAGE=3
frame_type|ACK=4
frame_type|NACK=5
frame_type|HEARTBEAT=6
frame_type|NODE_DOWN=7
frame_type|CLOSE=8
frame_type|REVOCATION_NOTICE=9
frame_type|SPAWN_PREPARE=10
frame_type|SPAWN_PREPARED=11
frame_type|SPAWN_CLAIM=12
frame_type|SPAWN_ACK=13
frame_type|SPAWN_NACK=14
frame_type|SPAWN_QUERY=15
frame_type|SPAWN_REVOKE=16
frame_type|LEASE_RENEW=17
frame_type|LEASE_TERMINAL=18
frame_type|MONITOR_CREATE=19
frame_type|MONITOR_ACK=20
frame_type|MONITOR_CANCEL=21
frame_type|MONITOR_CANCEL_ACK=22
frame_type|MONITOR_DOWN=23
frame_type|MONITOR_QUERY=24
frame_type|MONITOR_STATUS=25
flags|SYSTEM=1
flags|RETRY=2
flags|RESPONSE=4
flags|HAS_TTL=8
WireStatusV1|OK=0|MAILBOX_FULL=1|MESSAGE_TOO_LARGE=2|TARGET_EXITED=3
WireStatusV1|INVALID=4|STALE=5|PROTOCOL_MISMATCH=6|RESOURCE_EXHAUSTED=7
WireStatusV1|RUNTIME_ERROR=9|CANCELED=10|SHUTDOWN=11
WireDetailV1|NONE=0|MAILBOX_COUNT=1|MAILBOX_BYTES=2|DECODE_LIMIT=3|SCHEMA=4
WireDetailV1|TARGET_LIFECYCLE=5|RESOURCE_CREDIT=6|CANCEL=7|SHUTDOWN=8|INTERNAL=9
wire_failure_pair_rule|MAILBOX_FULL=MAILBOX_COUNT_or_MAILBOX_BYTES
wire_failure_pair_rule|MESSAGE_TOO_LARGE=DECODE_LIMIT
wire_failure_pair_rule|INVALID_or_PROTOCOL_MISMATCH=SCHEMA
wire_failure_pair_rule|TARGET_EXITED_or_STALE=TARGET_LIFECYCLE
wire_failure_pair_rule|RESOURCE_EXHAUSTED=RESOURCE_CREDIT|RUNTIME_ERROR=INTERNAL
wire_failure_pair_rule|CANCELED=CANCEL|SHUTDOWN=SHUTDOWN|all_other_pairs_reject
frame_common|stream_prefix.frame_bytes=header.total_bytes=256+header.payload_bytes
frame_common|header.total_bytes=256..65792|header.payload_bytes=0..65536
frame_common|cluster_id_digest=authenticated_connection_cluster_digest_nonzero
frame_common|schema_registry_digest=exact_local_generated_registry_digest_nonzero
frame_common|source_node_id=authenticated_peer_node_id_nonzero
frame_common|source_node_epoch=authenticated_peer_node_epoch_nonzero
frame_common|destination_node_id=local_node_id_nonzero
frame_common|destination_node_epoch=local_node_epoch_nonzero
frame_common|payload_digest=zero32_iff_payload_bytes_0_else_sha256_exact_payload_nonzero
frame_common|trace_id=zero_or_opaque16
actor_identity|slot_zero_iff_generation_zero|nonzero_slot=1..4096|generation=u64_nonzero
actor_identity|source_zero_requires_source_creation_epoch_zero
actor_identity|source_nonzero_requires_authenticated_source_creation_epoch_nonzero
message_id|source_node_epoch_u64be_then_message_counter_u64be|counter_starts_1
spawn_id|source_node_epoch_u64be_then_spawn_counter_u64be|counter_starts_1
monitor_id|source_node_epoch_u64be_then_remote_monitor_counter_u64be|counter_starts_1
id_rule|each_counter_nonwrapping|exhaustion_closes_kind_admission_before_mutation
role_rule|BOTH=HELLO_HELLO_ACK_CLOSE
role_rule|DATA=MESSAGE_ACK_NACK_SPAWN_PREPARE_SPAWN_PREPARED_SPAWN_CLAIM
role_rule|DATA=SPAWN_ACK_SPAWN_NACK_SPAWN_QUERY
role_rule|CONTROL=HEARTBEAT_NODE_DOWN_REVOCATION_NOTICE_SPAWN_REVOKE
role_rule|CONTROL=LEASE_RENEW_LEASE_TERMINAL_MONITOR_CREATE_MONITOR_ACK
role_rule|CONTROL=MONITOR_CANCEL_MONITOR_CANCEL_ACK_MONITOR_DOWN
role_rule|CONTROL=MONITOR_QUERY_MONITOR_STATUS
frame_rule|all_rows_for_one_frame_type_are_conjunctive_and_exhaustive
frame_rule|HELLO|flags=0x0001|payload=ActorHelloV1|payload_bytes=256|total_bytes=512
frame_rule|HELLO|schema_prefix=ActorHelloV1|actor_fields=zero|source_creation_epoch=zero
frame_rule|HELLO|stream_sequence_message_correlation=zero|ttl_attempt_status_detail=zero
frame_rule|HELLO_ACK|flags=0x0005|payload=ActorHelloV1|payload_bytes=256|total_bytes=512
frame_rule|HELLO_ACK|schema_prefix=ActorHelloV1|actor_fields=zero|source_creation_epoch=zero
frame_rule|HELLO_ACK|stream_sequence_message_correlation=zero|ttl_attempt_status_detail=zero
frame_rule|MESSAGE|flags=0x0000..0x000f|payload=RemotePrivacyEnvelopeV1_then_SendableRegistryRow
frame_rule|MESSAGE|payload_bytes=81..65536|total_bytes=337..65792
frame_rule|MESSAGE|schema_prefix=exact_encoded_value_schema|actor_fields=all_nonzero
frame_rule|MESSAGE|source_creation_epoch=authenticated_nonzero
frame_rule|MESSAGE|stream_epoch_sequence_message_id=all_nonzero|status_detail=zero
frame_rule|ACK|flags=0x0005|payload=DeliveryReceiptV1|payload_bytes=64|total_bytes=320
frame_rule|ACK|schema_prefix=DeliveryReceiptV1|actor_fields=zero|source_creation_epoch=zero
frame_rule|ACK|header_stream_sequence_message_id=nonzero_equal_receipt
frame_rule|ACK|correlation_ttl_attempt=zero|status=OK|detail=NONE
frame_rule|NACK|flags=0x0005|payload=DeliveryReceiptV1|payload_bytes=64|total_bytes=320
frame_rule|NACK|schema_prefix=DeliveryReceiptV1|actor_fields=zero|source_creation_epoch=zero
frame_rule|NACK|header_stream_sequence_message_id=nonzero_equal_receipt
frame_rule|NACK|correlation_ttl_attempt=zero|status=nonzero_equal_receipt
frame_rule|NACK|detail=compatible_nonzero_WireDetailV1
frame_rule|HEARTBEAT|flags=0x0001|payload=ActorHeartbeatV1|payload_bytes=32|total_bytes=288
frame_rule|HEARTBEAT|schema_prefix=ActorHeartbeatV1|actor_fields=zero|source_creation_epoch=zero
frame_rule|HEARTBEAT|stream_sequence_message_correlation=zero|ttl_attempt_status_detail=zero
frame_rule|NODE_DOWN|flags=0x0001|payload=ActorHeartbeatV1|payload_bytes=32|total_bytes=288
frame_rule|NODE_DOWN|schema_prefix=ActorHeartbeatV1|actor_fields=zero|source_creation_epoch=zero
frame_rule|NODE_DOWN|stream_sequence_message_correlation=zero|ttl_attempt_status_detail=zero
frame_rule|CLOSE|flags=0x0001|payload=none|payload_bytes=0|total_bytes=256
frame_rule|CLOSE|schema_prefix=zero16|actor_fields=zero|source_creation_epoch=zero
frame_rule|CLOSE|stream_sequence_message_correlation=zero|ttl_attempt_status_detail=zero
frame_rule|REVOCATION_NOTICE|flags=0x0001|payload=RevocationNoticeV1
frame_rule|REVOCATION_NOTICE|payload_bytes=1..65536|total_bytes=257..65792
frame_rule|REVOCATION_NOTICE|schema_prefix=RevocationNoticeV1|actor_fields=zero
frame_rule|REVOCATION_NOTICE|source_creation_epoch=zero
frame_rule|REVOCATION_NOTICE|stream_sequence_message_correlation=zero
frame_rule|REVOCATION_NOTICE|ttl_attempt_status_detail=zero
frame_rule|SPAWN_PREPARE|flags=0x0009_or_0x000b|payload=RemoteSpawnRequestV1
frame_rule|SPAWN_PREPARE|payload_bytes=400..65536|total_bytes=656..65792
frame_rule|SPAWN_PREPARE|schema_prefix=RemoteSpawnRequestV1|source_actor=nonzero
frame_rule|SPAWN_PREPARE|destination_actor=zero|source_creation_epoch=authenticated_nonzero
frame_rule|SPAWN_PREPARE|message_id=spawn_id_nonzero|stream_sequence_correlation=zero
frame_rule|SPAWN_PREPARE|ttl_millis=30000|attempt=1..10|status_detail=zero
frame_rule|SPAWN_PREPARED|flags=0x0005|payload=RemoteSpawnReceiptV1
frame_rule|SPAWN_PREPARED|payload_bytes=192|total_bytes=448
frame_rule|SPAWN_PREPARED|schema_prefix=RemoteSpawnReceiptV1|actor_fields=zero
frame_rule|SPAWN_PREPARED|source_creation_epoch=zero|message_id=spawn_id_nonzero
frame_rule|SPAWN_PREPARED|stream_sequence_correlation_ttl_attempt_status_detail=zero
frame_rule|SPAWN_PREPARED|payload_status=PREPARED
frame_rule|SPAWN_CLAIM|flags=0x0001|payload=RemoteSpawnControlV1|payload_bytes=128|total_bytes=384
frame_rule|SPAWN_CLAIM|schema_prefix=RemoteSpawnControlV1|source_actor=nonzero
frame_rule|SPAWN_CLAIM|destination_actor=zero|source_creation_epoch=payload_exact_nonzero
frame_rule|SPAWN_CLAIM|message_id=spawn_id_nonzero
frame_rule|SPAWN_CLAIM|stream_sequence_correlation_ttl_attempt_status_detail=zero
frame_rule|SPAWN_CLAIM|payload_operation=CLAIM
frame_rule|SPAWN_ACK|flags=0x0005|payload=RemoteSpawnReceiptV1|payload_bytes=192|total_bytes=448
frame_rule|SPAWN_ACK|schema_prefix=RemoteSpawnReceiptV1|actor_fields=zero
frame_rule|SPAWN_ACK|source_creation_epoch=zero|message_id=spawn_id_nonzero
frame_rule|SPAWN_ACK|stream_sequence_correlation_ttl_attempt_status_detail=zero
frame_rule|SPAWN_ACK|payload_status=SPAWNED
frame_rule|SPAWN_NACK|flags=0x0005|payload=RemoteSpawnReceiptV1|payload_bytes=192|total_bytes=448
frame_rule|SPAWN_NACK|schema_prefix=RemoteSpawnReceiptV1|actor_fields=zero
frame_rule|SPAWN_NACK|source_creation_epoch=zero|message_id=spawn_id_nonzero
frame_rule|SPAWN_NACK|stream_sequence_correlation_ttl_attempt_status_detail=zero
frame_rule|SPAWN_NACK|payload_status=2..11
frame_rule|SPAWN_QUERY|flags=0x0001|payload=RemoteSpawnControlV1|payload_bytes=128|total_bytes=384
frame_rule|SPAWN_QUERY|schema_prefix=RemoteSpawnControlV1|source_actor=nonzero
frame_rule|SPAWN_QUERY|destination_actor=zero|source_creation_epoch=payload_exact_nonzero
frame_rule|SPAWN_QUERY|message_id=spawn_id_nonzero
frame_rule|SPAWN_QUERY|stream_sequence_correlation_ttl_attempt_status_detail=zero
frame_rule|SPAWN_QUERY|payload_operation=QUERY
frame_rule|SPAWN_REVOKE|flags=0x0001|payload=RemoteSpawnControlV1|payload_bytes=128|total_bytes=384
frame_rule|SPAWN_REVOKE|schema_prefix=RemoteSpawnControlV1|source_actor=nonzero
frame_rule|SPAWN_REVOKE|destination_actor=zero|source_creation_epoch=payload_exact_nonzero
frame_rule|SPAWN_REVOKE|message_id=spawn_id_nonzero
frame_rule|SPAWN_REVOKE|stream_sequence_correlation_ttl_attempt_status_detail=zero
frame_rule|SPAWN_REVOKE|payload_operation=REVOKE
frame_rule|LEASE_RENEW|flags=0x0001|payload=RemoteLeaseRenewBatchV1
frame_rule|LEASE_RENEW|payload_bytes=96..65504|total_bytes=352..65760
frame_rule|LEASE_RENEW|schema_prefix=RemoteLeaseRenewBatchV1|actor_fields=zero
frame_rule|LEASE_RENEW|source_creation_epoch=zero
frame_rule|LEASE_RENEW|stream_sequence_message_correlation_ttl_attempt_status_detail=zero
frame_rule|LEASE_TERMINAL|flags=0x0005|payload=RemoteLeaseStatusV1|payload_bytes=96|total_bytes=352
frame_rule|LEASE_TERMINAL|schema_prefix=RemoteLeaseStatusV1|actor_fields=zero
frame_rule|LEASE_TERMINAL|source_creation_epoch=zero
frame_rule|LEASE_TERMINAL|stream_sequence_message_correlation_ttl_attempt_status_detail=zero
frame_rule|LEASE_TERMINAL|payload_status=1..4
frame_rule|MONITOR_CREATE|flags=0x0001|payload=RemoteMonitorCommandV1
frame_rule|MONITOR_CREATE|payload_bytes=160|total_bytes=416
frame_rule|MONITOR_CREATE|schema_prefix=RemoteMonitorCommandV1|source_actor=owner_nonzero
frame_rule|MONITOR_CREATE|destination_actor=subject_nonzero
frame_rule|MONITOR_CREATE|source_creation_epoch=owner_payload_exact_nonzero
frame_rule|MONITOR_CREATE|message_id=monitor_id_nonzero
frame_rule|MONITOR_CREATE|stream_sequence_correlation_ttl_attempt_status_detail=zero
frame_rule|MONITOR_CREATE|payload_operation=CREATE
frame_rule|MONITOR_ACK|flags=0x0005|payload=RemoteMonitorReceiptV1|payload_bytes=192|total_bytes=448
frame_rule|MONITOR_ACK|schema_prefix=RemoteMonitorReceiptV1|actor_fields=zero
frame_rule|MONITOR_ACK|source_creation_epoch=zero|message_id=monitor_id_nonzero
frame_rule|MONITOR_ACK|stream_sequence_correlation_ttl_attempt_status_detail=zero
frame_rule|MONITOR_ACK|payload_status=0_or_1_or_3_or_5..10
frame_rule|MONITOR_CANCEL|flags=0x0001|payload=RemoteMonitorCommandV1
frame_rule|MONITOR_CANCEL|payload_bytes=160|total_bytes=416
frame_rule|MONITOR_CANCEL|schema_prefix=RemoteMonitorCommandV1|source_actor=owner_nonzero
frame_rule|MONITOR_CANCEL|destination_actor=subject_nonzero
frame_rule|MONITOR_CANCEL|source_creation_epoch=owner_payload_exact_nonzero
frame_rule|MONITOR_CANCEL|message_id=monitor_id_nonzero
frame_rule|MONITOR_CANCEL|stream_sequence_correlation_ttl_attempt_status_detail=zero
frame_rule|MONITOR_CANCEL|payload_operation=CANCEL
frame_rule|MONITOR_CANCEL_ACK|flags=0x0005|payload=RemoteMonitorReceiptV1
frame_rule|MONITOR_CANCEL_ACK|payload_bytes=192|total_bytes=448
frame_rule|MONITOR_CANCEL_ACK|schema_prefix=RemoteMonitorReceiptV1|actor_fields=zero
frame_rule|MONITOR_CANCEL_ACK|source_creation_epoch=zero|message_id=monitor_id_nonzero
frame_rule|MONITOR_CANCEL_ACK|stream_sequence_correlation_ttl_attempt_status_detail=zero
frame_rule|MONITOR_CANCEL_ACK|payload_status=1..10
frame_rule|MONITOR_DOWN|flags=0x0005|payload=RemoteMonitorReceiptV1
frame_rule|MONITOR_DOWN|payload_bytes=192|total_bytes=448
frame_rule|MONITOR_DOWN|schema_prefix=RemoteMonitorReceiptV1|actor_fields=zero
frame_rule|MONITOR_DOWN|source_creation_epoch=zero|message_id=monitor_id_nonzero
frame_rule|MONITOR_DOWN|stream_sequence_correlation_ttl_attempt_status_detail=zero
frame_rule|MONITOR_DOWN|payload_status=TERMINAL
frame_rule|MONITOR_QUERY|flags=0x0001|payload=RemoteMonitorCommandV1
frame_rule|MONITOR_QUERY|payload_bytes=160|total_bytes=416
frame_rule|MONITOR_QUERY|schema_prefix=RemoteMonitorCommandV1|source_actor=owner_nonzero
frame_rule|MONITOR_QUERY|destination_actor=subject_nonzero
frame_rule|MONITOR_QUERY|source_creation_epoch=owner_payload_exact_nonzero
frame_rule|MONITOR_QUERY|message_id=monitor_id_nonzero
frame_rule|MONITOR_QUERY|stream_sequence_correlation_ttl_attempt_status_detail=zero
frame_rule|MONITOR_QUERY|payload_operation=QUERY
frame_rule|MONITOR_STATUS|flags=0x0005|payload=RemoteMonitorReceiptV1
frame_rule|MONITOR_STATUS|payload_bytes=192|total_bytes=448
frame_rule|MONITOR_STATUS|schema_prefix=RemoteMonitorReceiptV1|actor_fields=zero
frame_rule|MONITOR_STATUS|source_creation_epoch=zero|message_id=monitor_id_nonzero
frame_rule|MONITOR_STATUS|stream_sequence_correlation_ttl_attempt_status_detail=zero
frame_rule|MONITOR_STATUS|payload_status=0..10
actor_origin_rule|creation_epoch=exact_source_ActorRelationsRootV1.creation_epoch
actor_origin_rule|sender_RUNTIME_OWNER_validates_full_ref_and_epoch_before_handoff
actor_origin_rule|peer_broker_preserves_value|receiver_never_derives_from_generation
schema_prefix_rule|MESSAGE=unique_full_digest_in_generated_Sendable_registry
schema_prefix_rule|fixed_system_payload=first16_sha256_exact_canonical_schema
schema_prefix_rule|frame_type_selects_one_fixed_system_schema_before_allocation
spawn_prepare_outer|source_actor_and_node_epoch_equal_request|destination_epoch_equal_request
spawn_prepare_outer|message_id_equal_spawn_id|state_bytes_equal_payload_minus_320
spawn_prepare_retry|flags9_iff_attempt1|flags11_iff_attempt2..10
spawn_receipt_outer|source_node_and_epoch_equal_target|destination_epoch_equal_spawn_id_epoch
spawn_receipt_outer|destination_node_equals_outstanding_source_record
spawn_control_outer|source_actor_node_creation_equal_payload|target_epoch_equal_payload
lease_renew_outer|source_node_epoch_equal_batch|all_outer_delivery_identity_zero
lease_terminal_outer|authenticated_peer_matches_retained_token_owner
monitor_command_outer|source_identity_equal_owner|destination_identity_equal_subject
monitor_receipt_outer|source_node_identity_equal_subject|destination_node_identity_equal_owner
system_response_rule|RESPONSE_flag_with_zero_correlation_is_closed_control_response
system_response_rule|outer_status_detail_zero|payload_status_is_authority
message_rule|SYSTEM_set_iff_schema_registry_row_is_runtime_system
message_rule|RETRY_set_iff_attempt=2..10|RETRY_clear_iff_attempt=1
message_rule|HAS_TTL_set_iff_ttl_millis=1..30000|HAS_TTL_clear_iff_ttl_millis=0
message_rule|RESPONSE_set_iff_correlation_id_is_nonzero_original_message_id
message_rule|RESPONSE_clear_iff_correlation_id=zero16
receipt_rule|receipt.reserved_zero=0|ACK_status=OK|ACK_commit_sequence_nonzero
receipt_rule|ACK_detail_digest=zero16
receipt_rule|NACK_status=header_nonzero_WireStatusV1|NACK_commit_sequence=0
receipt_rule|NACK_detail_digest=sha256_detail_prefix16_nonzero
heartbeat_rule|payload.node_epoch=header.source_node_epoch|membership_epoch_nonzero
heartbeat_rule|counter_nonzero|revocation_version_nonzero
hello_rule|cluster_id_bytes=36|reserved_zero=0
hello_rule|cluster_id_ascii_0_35=canonical_lowercase_hyphenated_uuidv4
hello_rule|cluster_id_ascii_36_63=zero
hello_rule|node_id=header.source_node_id|node_epoch=header.source_node_epoch
hello_rule|protocol_wire_runtime_kernel_capabilities_digests=all_nonzero_exact
hello_rule|revocation_version_nonzero|max_frame_bytes=65792|max_streams=65536
hello|size=256|align=1
hello|0|protocol_digest|u8[32]
hello|32|actor_wire_digest|u8[32]
hello|64|actor_runtime_abi_digest|u8[32]
hello|96|kernel_combined_digest|u8[32]
hello|128|cluster_id_bytes|u16
hello|130|reserved_zero|u16
hello|132|node_id|u32
hello|136|node_epoch|u64
hello|144|capabilities_digest|u8[32]
hello|176|revocation_version|u64
hello|184|max_frame_bytes|u32=65792
hello|188|max_streams|u32=65536
hello|192|cluster_id_ascii|u8[64]
receipt|size=64|align=1
receipt|0|message_id|u8[16]
receipt|16|stream_epoch|u64
receipt|24|sequence|u64
receipt|32|status_code|u32
receipt|36|reserved_zero|u32
receipt|40|receiver_commit_sequence|u64
receipt|48|detail_digest|u8[16]
heartbeat|size=32|align=1
heartbeat|0|node_epoch|u64
heartbeat|8|membership_epoch|u64
heartbeat|16|counter|u64
heartbeat|24|revocation_version|u64
remote_privacy_envelope|RemotePrivacyEnvelopeV1|size=80|align=1|endian=network
remote_privacy_envelope|0|version|u16=1
remote_privacy_envelope|2|class|u8=0..3
remote_privacy_envelope|3|flags|u8_subset_of_0x03
remote_privacy_envelope|4|purpose_registry_version|u32=1
remote_privacy_envelope|8|purpose_mask|u8[32]_nonzero_actor_remote_bit_set
remote_privacy_envelope|40|provenance_digest|u8[32]_nonzero
remote_privacy_envelope|72|reserved_zero|u8[8]
remote_privacy_envelope_digest|sha256_domain_tetra.actor.remote-privacy-envelope.v1_NUL_then_exact80
message_payload|RemotePrivacyEnvelopeV1_then_encoded_value
message_payload|encoded_value_offset=80|encoded_value_bytes=1..65456
message_payload|schema_prefix_selects_encoded_value_not_envelope
message_payload|payload_digest=sha256_envelope_then_encoded_value
spawn_payload|RemoteSpawnRequestV1=RemoteSpawnRequestHeaderV1_then_RemotePrivacyEnvelopeV1_then_state_bytes
spawn_request|RemoteSpawnRequestHeaderV1|size=320|align=1
spawn_request|0|version|u16=1
spawn_request|2|header_bytes|u16=320
spawn_request|4|total_bytes|u32=400_plus_state_bytes
spawn_request|8|spawn_id|u8[16]
spawn_request|24|source_actor_slot|u32
spawn_request|28|entry_id|u32
spawn_request|32|source_actor_generation|u64
spawn_request|40|source_node_epoch|u64
spawn_request|48|target_node_epoch|u64
spawn_request|56|state_bytes|u32=0..65136
spawn_request|60|flags|u32=0
spawn_request|64|entry_contract_digest|u8[32]
spawn_request|96|remote_entry_registry_digest|u8[32]
spawn_request|128|state_schema_digest|u8[32]
spawn_request|160|message_schema_digest|u8[32]
spawn_request|192|runtime_config_digest|u8[32]
spawn_request|224|capability_digest|u8[32]
spawn_request|256|executable_digest|u8[32]
spawn_request|288|encoded_state_digest|u8[32]
spawn_request_rule|privacy_envelope_offset=320|state_offset=400
spawn_request_rule|all_digests_nonzero|state_digest=sha256_exact_state_only
spawn_request_rule|outer_payload_digest=sha256_header_then_envelope_then_state
spawn_request_rule|entry_id=0x1000..0x1fff|all_outer_duplicates_exact
spawn_receipt|RemoteSpawnReceiptV1|size=192|align=1
spawn_receipt|0|version|u16=1
spawn_receipt|2|bytes|u16=192
spawn_receipt|4|status|u32
spawn_receipt|8|spawn_id|u8[16]
spawn_receipt|24|receiver_state_sequence|u64
spawn_receipt|32|target_node_id|u32
spawn_receipt|36|target_actor_slot|u32
spawn_receipt|40|target_node_epoch|u64
spawn_receipt|48|target_actor_generation|u64
spawn_receipt|56|target_creation_epoch|u64
spawn_receipt|64|lease_token|u8[32]
spawn_receipt|96|entry_contract_digest|u8[32]
spawn_receipt|128|encoded_state_digest|u8[32]
spawn_receipt|160|detail_digest|u8[16]
spawn_receipt|176|reserved_zero|u8[16]
spawn_status|SPAWNED=0|PREPARED=1|NOT_COMMITTED=2|ACTOR_LIMIT=3
spawn_status|STATE_TOO_LARGE=4|INVALID_ENTRY=5|SCHEMA_MISMATCH=6
spawn_status|RESOURCE_EXHAUSTED=7|TARGET_UNAVAILABLE=8|REVOKED=9
spawn_status|SHUTDOWN=10|RUNTIME_ERROR=11
spawn_receipt_rule|all_statuses_sequence_target_node_entry_state_digests_nonzero
spawn_receipt_rule|SPAWNED_PREPARED_target_actor_creation_token_nonzero_detail_zero
spawn_receipt_rule|NACK_2..11_target_actor_creation_token_zero_detail_nonzero
spawn_receipt_rule|NACK_detail=first16_sha256_tetra.actor.remote-spawn-detail.v1_NUL_status
spawn_control|RemoteSpawnControlV1|size=128|align=1
spawn_control|0|version|u16=1
spawn_control|2|bytes|u16=128
spawn_control|4|operation|u32
spawn_control|8|spawn_id|u8[16]
spawn_control|24|source_node_epoch|u64
spawn_control|32|target_node_epoch|u64
spawn_control|40|source_actor_slot|u32
spawn_control|44|reserved_zero|u32
spawn_control|48|source_actor_generation|u64
spawn_control|56|source_creation_epoch|u64
spawn_control|64|lease_token|u8[32]
spawn_control|96|entry_contract_digest|u8[32]
spawn_control_operation|CLAIM=1|QUERY=2|REVOKE=3
spawn_control_rule|all_identity_and_entry_fields_nonzero
spawn_control_rule|CLAIM_token_nonzero
spawn_control_rule|QUERY_REVOKE_zero_token_only_exact_unresolved_identity
lease_batch|RemoteLeaseRenewBatchV1|header=32|row=64|align=1
lease_batch|0|version|u16=1
lease_batch|2|header_bytes|u16=32
lease_batch|4|total_bytes|u32=32_plus_64_times_row_count
lease_batch|8|batch_sequence|u64
lease_batch|16|source_node_epoch|u64
lease_batch|24|row_count|u32=1..1023
lease_batch|28|reserved_zero|u32
lease_row|0|lease_kind|u16_SPAWN1_MONITOR2
lease_row|2|reserved_zero|u16
lease_row|4|owner_actor_slot|u32
lease_row|8|owner_actor_generation|u64
lease_row|16|owner_creation_epoch|u64
lease_row|24|lease_sequence|u64
lease_row|32|lease_token|u8[32]
lease_batch_rule|all_identity_sequence_token_fields_nonzero|rows_unique
lease_batch_rule|batch_exact_increment|lease_strict_increase|replay_no_extend
lease_status|RemoteLeaseStatusV1|size=96|align=1
lease_status|0|version|u16=1
lease_status|2|bytes|u16=96
lease_status|4|lease_kind|u32_SPAWN1_MONITOR2
lease_status|8|status|u32
lease_status|12|reason_kind|u32
lease_status|16|reason_code|i32
lease_status|20|reserved_zero0|u32
lease_status|24|lease_token|u8[32]
lease_status|56|object_id|u8[16]
lease_status|72|state_sequence|u64
lease_status|80|reserved_zero1|u8[16]
lease_status_enum|ACTIVE=0|TERMINAL=1|EXPIRED=2|REVOKED=3|NOT_ACTIVE=4
lease_status_rule|wire_admits_1..4|token_object_sequence_nonzero
lease_status_rule|TERMINAL_reason_exact_RS_ExitReason|other_reason_fields_zero
lease_status_rule|NOT_ACTIVE_only_retained_never_ACTIVE_tombstone
monitor_command|RemoteMonitorCommandV1|size=160|align=1
monitor_command|0|version|u16=1
monitor_command|2|bytes|u16=160
monitor_command|4|operation|u32
monitor_command|8|monitor_id|u8[16]
monitor_command|24|owner_node_id|u32
monitor_command|28|subject_node_id|u32
monitor_command|32|owner_node_epoch|u64
monitor_command|40|subject_node_epoch|u64
monitor_command|48|owner_actor_slot|u32
monitor_command|52|subject_actor_slot|u32
monitor_command|56|owner_actor_generation|u64
monitor_command|64|subject_actor_generation|u64
monitor_command|72|owner_creation_epoch|u64
monitor_command|80|remote_monitor_token|u8[32]
monitor_command|112|command_sequence|u64
monitor_command|120|reserved_zero|u8[40]
monitor_operation|CREATE=1|CANCEL=2|QUERY=3
monitor_command_rule|all_identity_fields_and_monitor_id_nonzero
monitor_command_rule|CREATE_token_zero_sequence1
monitor_command_rule|CANCEL_QUERY_zero_token_only_exact_unresolved_identity
monitor_command_rule|otherwise_token_nonzero|sequence_strict_increase_nonwrapping
monitor_receipt|RemoteMonitorReceiptV1|size=192|align=1
monitor_receipt|0|version|u16=1
monitor_receipt|2|bytes|u16=192
monitor_receipt|4|status|u32
monitor_receipt|8|monitor_id|u8[16]
monitor_receipt|24|owner_node_id|u32
monitor_receipt|28|subject_node_id|u32
monitor_receipt|32|owner_node_epoch|u64
monitor_receipt|40|subject_node_epoch|u64
monitor_receipt|48|owner_actor_slot|u32
monitor_receipt|52|subject_actor_slot|u32
monitor_receipt|56|owner_actor_generation|u64
monitor_receipt|64|subject_actor_generation|u64
monitor_receipt|72|owner_creation_epoch|u64
monitor_receipt|80|subject_creation_epoch|u64
monitor_receipt|88|remote_monitor_token|u8[32]
monitor_receipt|120|terminal_reason_kind|u32
monitor_receipt|124|terminal_reason_code|i32
monitor_receipt|128|state_sequence|u64
monitor_receipt|136|detail_digest|u8[16]
monitor_receipt|152|reserved_zero|u8[40]
monitor_status|ACTIVE=0|TERMINAL=1|CANCELED=2|ABSENT=3|EXPIRED=4
monitor_status|RESOURCE_EXHAUSTED=5|INVALID=6|STALE=7|REVOKED=8
monitor_status|SHUTDOWN=9|RUNTIME_ERROR=10
monitor_receipt_rule|all_statuses_complete_owner_subject_identity_nonzero
monitor_receipt_rule|ACTIVE_epoch_token_sequence_nonzero_reason_detail_zero
monitor_receipt_rule|TERMINAL_epoch_token_sequence_nonzero_reason_legal_detail_zero
monitor_receipt_rule|CANCELED_EXPIRED_epoch_token_sequence_nonzero_reason_detail_zero
monitor_receipt_rule|ABSENT_subject_epoch_token_zero_reason_detail_zero
monitor_receipt_rule|failure_5..10_subject_epoch_token_reason_zero_detail_nonzero
monitor_receipt_rule|failure_detail=first16_sha256_tetra.actor.remote-monitor-detail.v1_NUL_status
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=571d78d5713519dad6b3cea3334197b3e2ba52f7b7f6c569a2fd1b49c55d9881
payload_sha256=445b80b3222433a66280f3a30b8530d9c6209d9dd1e685acd69b891e92c20dd9
-->

`actor_wire_physical_abi_sha256` is
`445b80b3222433a66280f3a30b8530d9c6209d9dd1e685acd69b891e92c20dd9`.

## 5. Identity, schemas and frame rules

`cluster_id_digest` is the first 16 bytes of SHA-256 over
`tetra.cluster-id.v1\n`, the exact lowercase ASCII cluster ID and a final LF.
The full ASCII value appears only in HELLO/HELLO_ACK and must match the mTLS URI
SAN and authenticated registry. A 16-byte collision fails the connection.

Node IDs and epochs are complete authenticated identities. Actor slots are
1..4096 and generations are nonzero u64. The process-local route index is never
serialized. A message ID is `source_node_epoch:u64 || monotonic_counter:u64` in
network order. MESSAGE, remote spawn and remote monitor use their three distinct
root counters. Each starts at one and never wraps; exhaustion closes admission
for that kind before mutation.

Header bytes 248..255 are `source_creation_epoch:u64`, not padding. A nonzero
source Actor requires the exact immutable TD-005-RS creation epoch; a zero
source Actor requires zero. The sender RUNTIME_OWNER validates the full ActorRef
and epoch before broker handoff, the authenticated broker preserves it and the
receiver never derives it from Actor generation. Every response and node-only
frame has zero Actor fields and zero source creation epoch.

`schema_prefix` is the first 16 bytes of a payload schema SHA-256. For MESSAGE
it resolves exactly one encoded-value schema in the negotiated Sendable
registry; the fixed 80-byte privacy envelope at payload offset zero is not the
selected schema and cannot replace the prefix. Every fixed system frame instead
selects the one canonical full payload schema named by its frame type before
allocation. Missing or colliding MESSAGE prefixes, an envelope-derived prefix,
or a fixed prefix unequal to that schema fails. Compression and extension
fields are unsupported; reserved bytes and unrecognized bits reject.

The full registry is the compiler-generated RFC 8785
`docs/contracts/actors/generated-sendable-registry.v1.json` frozen by
TD-005-L. It is the sole admitted type/serializer universe for compiler,
mailbox runtime and wire generator. Remote serialization is an independent
encode/decode copy bounded to depth 32, 4,096 items and 65,456 encoded-value
bytes after the mandatory 80-byte privacy envelope; local MOVE metadata never
authorizes a wire pointer or island-region alias.
Any registry, descriptor or serializer digest mismatch closes the connection
before payload allocation. The same registry digest remains in every system
header because remote-entry state/message schemas are validated against it.

The canonical `frame_rule`, `message_rule`, `receipt_rule`, `heartbeat_rule` and
`hello_rule` rows are the exhaustive per-type matrix. A frame is rejected if
its four-byte prefix, header `total_bytes`, `256 + payload_bytes` and consumed
stream-record length are not all equal. No frame type accepts a flag outside its
listed exact value or set, a payload size outside its listed exact value/range,
or an unspecified nonzero delivery/control field.

Frame types 10..16 are the complete PREPARE/CLAIM remote-spawn protocol;
17..18 are lease renewal/terminal control; 19..25 are remote-monitor
create/cancel/down/query control. The canonical role rows allow each on exactly
one DATA or CONTROL session. Repeated canonical rows for one frame type are
conjunctive. The request, receipt, lease and monitor layouts and their closed
status/operation combinations in the preimage are the sole network authority;
TD-005-D may define lifecycle but cannot extend or reinterpret these bytes.

MESSAGE requires zero status/detail, nonzero Actor identities, stream, sequence
and message ID. Its payload is exactly `RemotePrivacyEnvelopeV1` followed by
the encoded Sendable value. The schema prefix selects only that encoded value,
while the outer payload digest covers all 80 envelope bytes followed by every
encoded byte. Its conditional SYSTEM, RETRY, RESPONSE and HAS_TTL fields obey
`message_rule`; retry preserves the original composite bytes, message ID,
stream epoch and sequence. ACK/NACK uses
`DeliveryReceiptV1`; all three receipt identity fields equal the header, and ACK
is emitted only after the nonzero receiver owner-commit sequence exists. The
closed `WireStatusV1` and `WireDetailV1` numeric values and their exhaustive
compatibility pairs are frozen in the canonical preimage; unlisted values and
unlisted pairs reject. In particular numeric status 8 (`DELIVERY_INDETERMINATE`
in the local language API) is never serialized: a NACK is a definite pre-commit
failure and therefore has zero receiver commit sequence. `RUNTIME_ERROR` is
admitted only with `INTERNAL`; it reports a definite failure before owner commit,
not an uncertain delivery result.

SPAWN_PREPARE duplicates its source Actor/node identity and spawn ID in the
fixed request/header fields, carries a 30-second TTL and uses attempt 1 or exact
retries 2..10. Its payload is the 320-byte request header, the exact 80-byte
privacy envelope and 0..65,136 encoded-state bytes. The request's state digest
covers only the state bytes; the outer payload digest covers header, envelope
and state in that order. PREPARED, ACK and NACK select one closed receipt
status; CLAIM, QUERY and REVOKE select their exact operation. Lease and monitor responses use
zero outer Actor/delivery fields: payload identity, token and status are
authoritative. A monitor command maps the outer source to owner and destination
to subject; a monitor response reverses those node roles and carries both full
Actor identities in the receipt. Any equality or status-shape mismatch rejects
before lifecycle mutation.

HELLO/HELLO_ACK uses `ActorHelloV1`: `cluster_id_bytes` is exactly 36, ASCII bytes
0..35 are the canonical lowercase hyphenated UUIDv4 and bytes 36..63 are zero.
Its node identity equals the header source identity. HEARTBEAT and NODE_DOWN use
`ActorHeartbeatV1` and bind its node epoch to the header source epoch. CLOSE has
zero payload, schema prefix and payload digest. REVOCATION_NOTICE uses the
canonical signed `RevocationNoticeV1` schema from TD-008.

TTL is zero unless HAS_TTL is set. MESSAGE admits 1..30,000; SPAWN_PREPARE is
exactly 30,000. Attempt is 1 on first MESSAGE/SPAWN_PREPARE publication and
2..10 exactly when RETRY is set; every other frame has zero TTL and attempt.
MESSAGE RESPONSE requires its original correlation ID. Closed control responses
set RESPONSE with zero correlation as specified by their exact frame rows.
Payload digest is SHA-256 of the exact payload and is all zero only for CLOSE.

## 6. Ownership, lifecycle, concurrency, limits and failure

The reactor reads the four-byte length and exact header into fixed bounded
storage. It validates prefix, magic, version, sizes, type/flags, authenticated
cluster/node epochs, route, schema registry, TTL and whole-composite payload
digest before any Actor payload allocation. For MESSAGE and SPAWN_PREPARE it
then validates the fixed privacy envelope, local policy intersection and exact
encoded-value boundary before reserving decode, mailbox or Actor-state bytes.
For MESSAGE it then reserves stream, frame, decode, mailbox count/bytes and
ownership plan. For types 10..25 it reserves the exact
TD-005-D broker/runtime record and byte credits selected by the payload kind
before decoding. Partial input never mutates a mailbox, lease or monitor half.

One connection has at most 256 queued frames and eight MiB queued bytes. The
process has at most 32,768 reactor descriptors and completions. Arithmetic is
checked before allocation. Oversize, partial, duplicate, stale, reordered or
unauthenticated input closes the narrowest stream or connection with a typed
failure and deterministic credit rollback.

Wire header/payload storage belongs to the Kernel descriptor until a CPU decoder
acquire-consumes completion. A decoded unpublished node belongs to its mailbox
reservation. Receiver ownership begins only at owner commit. No reactor or
blocking thread releases, reallocates or interprets Tetra-owned payload state.

Concurrency and memory ordering use Kernel descriptor release publication and
CPU decoder acquire consumption; mailbox publication occurs only after all
frame, decode and ownership reservations succeed. Resource limits are the
65,536-byte payload, 65,792-byte decoded frame, 65,796-byte stream record,
256-frame/eight-MiB connection queue and 32,768 process descriptors stated
above; limit plus one rejects before Actor allocation.

## 7. Compatibility, migration, negative tests and evidence

The legacy 60-byte frame, 16-bit node epoch and one-slot Actor reference are
incompatible. There is no downgrade, dual decoder or silent adapter. A peer must
match the exact wire ABI and full registry digest in HELLO before Actor traffic.

Any interim 256-byte object with zero-reserved bytes 248..255, frame registry
1..9 only or an earlier L source/physical digest is also stale ABI. It is never
treated as an extension-compatible frame because doing so could erase creation
epoch identity or reinterpret remote lifecycle payloads.

Migration generates the L registry, all 25 frame codecs and exact system-schema
digests first. It adds the bounded native decoder behind an exact-v1 handshake,
switches all peers in one candidate and removes every legacy/interim decoder
from promotable paths. Mixed peers fail before Actor traffic and are never
translated.

Negative tests mutate every offset, size, enum, reserved byte, digest and
endianness; exercise lengths 0/255/256/257/287/288/319/320/511/512/65,792/65,793,
split every byte boundary, and independently mismatch stream prefix,
`total_bytes`, `payload_bytes` and consumed bytes. Every frame type tests all
unlisted flag bits/combinations, exact payload size/range at limit and limit+1,
required-zero made nonzero, required-nonzero made zero and every required header
to payload equality substitution. HELLO/HELLO_ACK additionally test
`cluster_id_bytes` 35/37, uppercase/noncanonical UUID and each nonzero ASCII byte
36..63. MESSAGE tests schema-prefix collision, stale epoch/generation,
message-counter exhaustion, RETRY/attempt disagreement, RESPONSE/correlation
disagreement, SYSTEM/user-schema substitution, attempt 11, TTL 30,001,
missing/moved/duplicate privacy envelope, each illegal envelope field,
encoded-value lengths 0/1/65,456/65,457 and a digest covering only the encoded
value.
Receipt tests cover partial ACK, header/receipt identity mismatch, ACK before
commit, NACK with a commit sequence, duplicate commit and close during decode.
They independently test every unlisted status/detail number, forbidden status
8, zero NACK status/detail, nonzero ACK status/detail, each incompatible closed
status/detail pair and header/receipt status substitution.
Remote tests independently mutate source creation epoch, role, type, schema,
payload operation/status, duplicated node/Actor/ID/digest, token zero/nonzero
shape, retry/TTL, state lengths 0/65,136/65,137, privacy offset, envelope digest,
batch count and every reserved byte for types
10..25. They cover PREPARE/PREPARED/CLAIM/ACK/NACK/QUERY replay, monitor ACK
versus DOWN ordering, lease row 0/1/1,023/1,024, signed reason-code byte order,
and every forbidden frame/status pairing. A response with nonzero outer Actor,
creation, correlation or outer status/detail is rejected before record lookup.
Fuzzing uses the exact allocation caps and proves zero mailbox mutation on every
rejected prefix/header/payload.

Dependency negatives reject a missing or stale Actor runtime-base digest, Wire
consuming kind 32 or D24, D24 feeding Wire, and any cycle that prevents
topological Base-to-Wire replay.

Evidence binds source, this digest, both L digests, Actor runtime ABI, Kernel
combined digest, schema registry, producer/validator binaries, raw corpus and
transport profile. Any change invalidates decoder, Actor network/security and
release descendants.

## 8. Change control and residual risks/nonclaims

Changes require a successor decision, new digest, compatibility/migration plan,
negative fixtures and two independent agent reviews. Reviews are technical
evidence, not human approval. QUIC, compression, schema negotiation beyond the
closed registry and exactly-once execution are v1 nonclaims.
