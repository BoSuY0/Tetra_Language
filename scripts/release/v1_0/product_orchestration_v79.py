#!/usr/bin/env python3
"""Publish V79 with byte-exact V1-042S receipt callsite bindings."""

from __future__ import annotations

import argparse
import copy
import gc
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import shutil
import tempfile
from typing import Any


class ValidationFailure(RuntimeError):
    """The V79 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V78_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v78.py"
V78_POINTER = "docs/contracts/release/v1-authority-manifest.v78.json"
V78_POINTER_SHA256 = (
    "1432228d3f7d28a28ea7b39bf7e563682a614bc9704e04110854810cb328c020"
)
TASK_ID = "V1-042S"
SOURCE_PHASE = "V1-042S#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
DECISION_PATH = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
    "ADR-CONTROL-SEAL-EVIDENCE-V1.md"
)
PRIOR_SUCCESSOR_PATH = (
    "docs/architecture/"
    "control_seal_receipt_readback_successor_v1.md"
)
SUCCESSOR_PATH = (
    "docs/architecture/"
    "control_seal_receipt_readback_callsite_binding_successor_v1.md"
)
C12_PATH = "docs/contracts/release/control-seal-capture-contract.v12.schema.json"
C12_SHA256 = "38bd456f86ea6a29d76aaff05d0f3577b89f0600250692436ca435ad46d8df2b"
C13_PATH = "docs/contracts/release/control-seal-capture-contract.v13.schema.json"
L8_PATH = (
    "docs/contracts/release/control-seal-evidence-launch-receipt.v8.schema.json"
)
L8_SHA256 = "28fc22d538f7c22795b519120953ceefd86a64eb25d3f58ec03f24807b99d62a"
L9_PATH = (
    "docs/contracts/release/control-seal-evidence-launch-receipt.v9.schema.json"
)

OLD_CHAIN = "C12->L8->S3->X3->Y2->V3"
ACTIVE_CHAIN = "C13->L9->S3->X3->Y2->V3"
CALLSITE_BINDING_FIELD = "receipt_seal_readback_callsite_binding_profile"

RESOURCE_PROFILE = {
    "name": "ControlSealBootstrapResourceReceiptV1",
    "abi": 1,
    "record_bytes": 1536,
    "magic": "T4CSRES1",
    "flags_u32": 63,
    "flag_bits": {
        "READY_ACCEPTED_BEFORE_CREATION": 0,
        "PRE_READY_COUNTS_ZERO": 1,
        "PROC_BINDING_REPLAYABLE": 2,
        "CHANNEL_PAIR_REPLAYABLE": 3,
        "OBJECT_EXTENSIONS_FIXED": 4,
        "ENVELOPE_BYTES_PRESERVED": 5,
    },
    "descriptor_row_count": 9,
    "raw_object_count": 8,
    "object_extension_count": 9,
    "class_flags_u32": 0,
    "digest_domain": "tetra.control-seal.bootstrap-resource-receipt.v1\0",
    "proc_binding_domain": "tetra.control-seal.bound-proc-directory.v1\0",
    "creation_boundary": "STRICTLY_AFTER_CAPTURE_READY_ACCEPTED_SEND",
    "envelope_boundary": "AFTER_ALL_OBJECTS_BEFORE_EITHER_PREPARE",
    "pre_ready_sensitive_object_count": 0,
    "pre_ready_sensitive_right_count": 0,
    "immutable_sources": {
        "ordinal_4": "EXACT_C11_CANDIDATE_ELF_BYTES",
        "ordinal_5": "EXACT_C11_RTM_LINK_EVIDENCE_BYTES",
    },
    "raw_object_creation_order": [
        "RECEIPT_MEMFD",
        "BOUND_CANDIDATE_PROC_DIRECTORY",
        "CANDIDATE_SEQPACKET_ENDPOINT",
        "WORKER_SEQPACKET_ENDPOINT_SAME_SOCKETPAIR",
        "CANDIDATE_ELF_IMMUTABLE_COPY",
        "RTM_LINK_EVIDENCE_IMMUTABLE_COPY",
        "SNAPSHOT_CONTAINER_MEMFD",
        "SNAPSHOT_RECEIPT_MEMFD",
    ],
    "record_layout": [
        {"offset": 0, "type": "u8[8]", "name": "magic:T4CSRES1"},
        {"offset": 8, "type": "u32", "name": "abi"},
        {"offset": 12, "type": "u32", "name": "record_bytes"},
        {"offset": 16, "type": "u32", "name": "flags"},
        {"offset": 20, "type": "u32", "name": "descriptor_row_count"},
        {"offset": 24, "type": "u32", "name": "raw_object_count"},
        {"offset": 28, "type": "u32", "name": "extension_count"},
        {"offset": 32, "type": "u8[32]", "name": "attempt_binding_sha256"},
        {"offset": 64, "type": "u8[32]", "name": "execution_generation_id"},
        {"offset": 96, "type": "u8[32]", "name": "capture_ready_accepted_sha256"},
        {"offset": 128, "type": "u8[32]", "name": "envelope_sha256"},
        {"offset": 160, "type": "u8[32]", "name": "descriptor_table_sha256"},
        {"offset": 192, "type": "u8[32]", "name": "proc_binding_sha256"},
        {"offset": 224, "type": "u8[32]", "name": "channel_pair_sha256"},
        {"offset": 256, "type": "u8[32]", "name": "controller_identity_sha256"},
        {"offset": 288, "type": "u8[32]", "name": "candidate_identity_sha256"},
        {"offset": 320, "type": "u64", "name": "ready_accepted_sent_ns"},
        {"offset": 328, "type": "u64", "name": "creation_started_ns"},
        {"offset": 336, "type": "u64", "name": "envelope_frozen_ns"},
        {"offset": 344, "type": "u32", "name": "pre_ready_object_count"},
        {"offset": 348, "type": "u32", "name": "pre_ready_right_count"},
        {"offset": 352, "type": "u32", "name": "controller_pid"},
        {"offset": 356, "type": "u32", "name": "controller_tid"},
        {"offset": 360, "type": "u32", "name": "candidate_tgid"},
        {"offset": 364, "type": "u32", "name": "reserved_zero"},
        {"offset": 368, "type": "u64", "name": "candidate_starttime"},
        {"offset": 376, "type": "u64", "name": "procfs_magic"},
        {"offset": 384, "type": "u64", "name": "proc_mount_ns_dev"},
        {"offset": 392, "type": "u64", "name": "proc_mount_ns_ino"},
        {"offset": 400, "type": "u64", "name": "procdir_st_dev"},
        {"offset": 408, "type": "u64", "name": "procdir_st_ino"},
        {"offset": 416, "type": "u32", "name": "procdir_st_mode"},
        {"offset": 420, "type": "u32", "name": "procdir_st_uid"},
        {"offset": 424, "type": "u32", "name": "procdir_st_gid"},
        {"offset": 428, "type": "u32", "name": "procdir_st_nlink"},
        {"offset": 432, "type": "u64", "name": "candidate_socket_cookie"},
        {"offset": 440, "type": "u64", "name": "worker_socket_cookie"},
        {"offset": 448, "type": "u64", "name": "candidate_socket_st_dev"},
        {"offset": 456, "type": "u64", "name": "candidate_socket_st_ino"},
        {"offset": 464, "type": "u64", "name": "worker_socket_st_dev"},
        {"offset": 472, "type": "u64", "name": "worker_socket_st_ino"},
        {"offset": 480, "type": "u32", "name": "socket_domain:AF_UNIX"},
        {"offset": 484, "type": "u32", "name": "socket_type:SOCK_SEQPACKET"},
        {"offset": 488, "type": "u32", "name": "socket_protocol_zero"},
        {"offset": 492, "type": "u32", "name": "candidate_passcred_one"},
        {"offset": 496, "type": "u32", "name": "worker_passcred_one"},
        {"offset": 500, "type": "u32", "name": "class_flags_zero"},
        {"offset": 504, "type": "u64[8]", "name": "object_creation_ns"},
        {"offset": 568, "type": "ObjectExtensionV1[9]", "name": "extensions"},
        {"offset": 1288, "type": "u8[248]", "name": "reserved_zero"},
    ],
    "object_extension_layout": [
        {"offset": 0, "type": "u32", "name": "ordinal"},
        {"offset": 4, "type": "u32", "name": "class"},
        {"offset": 8, "type": "u32", "name": "class_flags_zero"},
        {"offset": 12, "type": "u32", "name": "reserved_zero"},
        {"offset": 16, "type": "u8[32]", "name": "primary_sha256"},
        {"offset": 48, "type": "u8[32]", "name": "secondary_sha256"},
    ],
    "object_extensions": [
        {"ordinal": 0, "class": "MEMFD", "primary": "ZERO32", "secondary": "ZERO32"},
        {"ordinal": 1, "class": "BOUND_PROC_DIRECTORY", "primary": "PROC_BINDING_SHA32", "secondary": "ZERO32"},
        {"ordinal": 2, "class": "UNIX_SEQPACKET_ENDPOINT", "primary": "CHANNEL_PAIR_SHA32", "secondary": "ZERO32"},
        {"ordinal": 3, "class": "MEMFD", "primary": "ZERO32", "secondary": "ZERO32"},
        {"ordinal": 4, "class": "IMMUTABLE_FILE", "primary": "CANDIDATE_ELF_SHA32", "secondary": "ZERO32"},
        {"ordinal": 5, "class": "IMMUTABLE_FILE", "primary": "RTM_LINK_EVIDENCE_SHA32", "secondary": "CAPTURE_CONTRACT_SHA32"},
        {"ordinal": 6, "class": "MEMFD", "primary": "ZERO32", "secondary": "ZERO32"},
        {"ordinal": 7, "class": "MEMFD", "primary": "ZERO32", "secondary": "ZERO32"},
        {"ordinal": 8, "class": "UNIX_SEQPACKET_ENDPOINT", "primary": "CHANNEL_PAIR_SHA32", "secondary": "ZERO32"},
    ],
    "proc_binding_preimage": [
        "DOMAIN", "ATTEMPT32", "GENERATION32", "CANDIDATE_ID32",
        "CANDIDATE_TGID_U32LE", "CANDIDATE_STARTTIME_U64LE",
        "PROCFS_MAGIC_U64LE", "PROC_MOUNT_NS_DEV_U64LE",
        "PROC_MOUNT_NS_INO_U64LE", "ROW1_WITH_OBJECT_ID_ZERO128",
    ],
    "object_identity_preimage": [
        "DOMAIN", "ATTEMPT32", "GENERATION32",
        "ROW128_WITH_OBJECT_ID_ZERO", "CLASS_U32LE", "ZERO_FLAGS_U32LE",
        "PRIMARY_SHA32", "SECONDARY_SHA32",
    ],
    "self_reported_extension": "FORBIDDEN",
    "wire_change": "RESOURCE_RECEIPT_ONLY_ENVELOPE_UNCHANGED",
}

L7_REPLAY_PROFILE = {
    "name": "ControlSealBootstrapResourceReplayV1",
    "abi": 1,
    "envelope_source": "EXACT_2048_BYTES_FROM_HEX",
    "resource_receipt_source": "EXACT_1536_BYTES_FROM_HEX",
    "object_identity_source": "RECOMPUTED_FROM_EXACT_ROW_AND_FIXED_EXTENSION",
    "proc_binding_source": "RECOMPUTED_FROM_RESOURCE_RECEIPT_AND_ROW1",
    "channel_pair_source": "RECOMPUTED_FROM_RESOURCE_RECEIPT",
    "static_content_source": "C11_DESCRIPTOR_ONLY_STATIC_CLOSURE",
    "self_reported_extension": "FORBIDDEN",
    "replay_order": [
        "PARSE_RESOURCE_RECEIPT",
        "PARSE_BOOTSTRAP_ENVELOPE",
        "RECOMPUTE_PROC_BINDING",
        "RECOMPUTE_CHANNEL_PAIR",
        "RECOMPUTE_NINE_OBJECT_IDENTITIES",
        "RECOMPUTE_DESCRIPTOR_TABLE",
        "RECOMPUTE_ENVELOPE",
        "RECOMPUTE_RESOURCE_RECEIPT_DIGEST",
        "REPLAY_L7_EQUALITY_FIELDS",
    ],
}

READBACK_PROFILE = {
    "name": "ControlSealReceiptSealReadbackV2",
    "abi": 2,
    "record_bytes": 768,
    "magic": "T4CSRBR2",
    "flags_u32": 255,
    "flag_bits": {
        "AFTER_BOTH_COMMIT_SENDS": 0,
        "CONTROLLER_DISTINCT_OFD_RO_MONITOR": 1,
        "BEFORE_FSTAT_SUCCEEDED": 2,
        "EXACT_PREAD64_160_SUCCEEDED": 3,
        "SEAL_READBACK_15_SUCCEEDED": 4,
        "AFTER_FSTAT_SUCCEEDED": 5,
        "OBJECT_AND_METADATA_STABLE": 6,
        "CANONICAL_RUNTIME_RECEIPT": 7,
    },
    "monitor_descriptor_role_u32": 1,
    "monitor_descriptor_role": "CONTROLLER_RETAINED_PREOPENED_RO_MONITOR",
    "stat_observation_bytes": 64,
    "digest_domain": "tetra.control-seal.receipt-seal-readback.v2\0",
    "digest_preimage": (
        "DOMAIN||EXACT_CONTROL_SEAL_RECEIPT_SEAL_READBACK_V2_768"
    ),
    "observation_boundary": (
        "AFTER_BOTH_COMMIT_SENDS_BEFORE_FIRST_CANDIDATE_PROC_OPEN"
    ),
    "record_layout": [
        {"offset": 0, "type": "u8[8]", "name": "magic:T4CSRBR2"},
        {"offset": 8, "type": "u32", "name": "abi"},
        {"offset": 12, "type": "u32", "name": "record_bytes"},
        {"offset": 16, "type": "u32", "name": "flags"},
        {"offset": 20, "type": "u32", "name": "monitor_descriptor_role"},
        {"offset": 24, "type": "u8[32]", "name": "attempt_binding_sha256"},
        {"offset": 56, "type": "u8[32]", "name": "execution_generation_id"},
        {"offset": 88, "type": "u8[32]", "name": "sink_object_identity_sha256"},
        {"offset": 120, "type": "u8[32]", "name": "bootstrap_commit_sha256"},
        {"offset": 152, "type": "u8[32]", "name": "private_sink_reservation_sha256"},
        {"offset": 184, "type": "u8[32]", "name": "controller_identity_sha256"},
        {"offset": 216, "type": "u8[32]", "name": "c7_r2_program_sha256"},
        {"offset": 248, "type": "u8[32]", "name": "terminal_callsite_manifest_sha256"},
        {"offset": 280, "type": "ReceiptMonitorStatV2", "name": "before_stat"},
        {"offset": 344, "type": "u8[160]", "name": "exact_runtime_receipt"},
        {"offset": 504, "type": "u8[32]", "name": "runtime_receipt_sha256"},
        {"offset": 536, "type": "ReceiptMonitorStatV2", "name": "after_stat"},
        {"offset": 600, "type": "u8[32]", "name": "pread64_callsite_sha256"},
        {"offset": 632, "type": "u8[32]", "name": "before_fstat_callsite_sha256"},
        {"offset": 664, "type": "u8[32]", "name": "after_fstat_callsite_sha256"},
        {"offset": 696, "type": "u8[32]", "name": "seal_readback_callsite_sha256"},
        {"offset": 728, "type": "u64", "name": "observation_started_monotonic_ns"},
        {"offset": 736, "type": "u64", "name": "receipt_read_monotonic_ns"},
        {"offset": 744, "type": "u64", "name": "observation_completed_monotonic_ns"},
        {"offset": 752, "type": "u64", "name": "pread64_offset_zero"},
        {"offset": 760, "type": "i32", "name": "pread64_result_160"},
        {"offset": 764, "type": "i32", "name": "pread64_errno_zero"},
    ],
    "stat_observation_layout": [
        {"offset": 0, "type": "u64", "name": "st_dev"},
        {"offset": 8, "type": "u64", "name": "st_ino"},
        {"offset": 16, "type": "u32", "name": "st_mode"},
        {"offset": 20, "type": "u32", "name": "st_uid"},
        {"offset": 24, "type": "u32", "name": "st_gid"},
        {"offset": 28, "type": "u32", "name": "st_nlink"},
        {"offset": 32, "type": "u64", "name": "st_size_160"},
        {"offset": 40, "type": "u32", "name": "raw_f_getfl"},
        {"offset": 44, "type": "u32", "name": "raw_f_getfd_cloexec"},
        {"offset": 48, "type": "u32", "name": "seals_15"},
        {"offset": 52, "type": "i32", "name": "fstat_result_zero"},
        {"offset": 56, "type": "i32", "name": "fstat_errno_zero"},
        {"offset": 60, "type": "u32", "name": "reserved_zero"},
    ],
    "stat_invariants": [
        "BEFORE_AND_AFTER_BYTES_IDENTICAL",
        "ROW0_ST_DEV_INO_MODE_UID_GID_NLINK_EQUAL",
        "SIZE_EXACTLY_160",
        "SEALS_EXACTLY_15",
        "F_GETFD_EXACTLY_FD_CLOEXEC_1",
        "F_GETFL_ACCESS_MODE_O_RDONLY_AND_O_APPEND_CLEAR",
        "FSTAT_RESULT_AND_ERRNO_EXACTLY_ZERO",
    ],
    "receipt_invariants": [
        "EXACT_CANONICAL_MEMRT_CONTROL_SEAL_RECEIPT_V1",
        "RUNTIME_RECEIPT_SHA256_RECOMPUTED_FROM_EXACT_160_BYTES",
        "PREAD64_OFFSET_0_RESULT_160_ERRNO_0",
        (
            "C7_R2_FOUR_CALLSITE_DIGESTS_RECOMPUTED_BY_"
            "CONTROL_SEAL_RECEIPT_READBACK_CALLSITE_BINDING_V1"
        ),
        "MONOTONIC_START_LE_READ_LE_COMPLETION",
    ],
    "self_reported_stat_digest": "FORBIDDEN",
    "digest_only_readback": "FORBIDDEN",
    "wire_change": "EVIDENCE_ONLY_BOOTSTRAP_WIRE_UNCHANGED",
}

CALLSITE_BINDING_PROFILE = {
    "name": "ControlSealReceiptReadbackCallsiteBindingV1",
    "abi": 1,
    "target": "linux-x64",
    "role": "CONTROLLER",
    "selected_program": "C7_R2",
    "digest_domain": "tetra.control-seal.receipt-readback-callsite.v1\0",
    "digest_preimage": [
        "DOMAIN",
        "C7_R2_PROGRAM_SHA32",
        "TERMINAL_CALLSITE_MANIFEST_SHA32",
        "OPERATION_ORDINAL_U32LE",
        "SYSCALL_NR_U32LE",
        "CALLSITE_ID_LENGTH_U32LE",
        "CALLSITE_ID_ASCII",
        "ELF_SHA32",
        "LOAD_BIAS_U64LE",
        "POST_IP_U64LE",
        "SYSCALL_OPCODE_BYTES_0F05",
    ],
    "resolved_row_source": (
        "INDEPENDENT_STATIC_CLOSURE_EXACT_CONTROLLER_ELF_AND_MANIFEST"
    ),
    "resolved_row_fields": [
        "ELF_SHA256_32",
        "LOAD_BIAS_U64",
        "POST_IP_U64",
        "OPCODE_0F05",
    ],
    "callsites": [
        {
            "operation_ordinal_u32": 0,
            "operation": "BEFORE_FSTAT",
            "record_field": "before_fstat_callsite_sha256",
            "syscall_nr_u32": 5,
            "manifest_callsite_id": "C7_RECEIPT_READBACK_BEFORE_FSTAT",
        },
        {
            "operation_ordinal_u32": 1,
            "operation": "PREAD64_RECEIPT",
            "record_field": "pread64_callsite_sha256",
            "syscall_nr_u32": 17,
            "manifest_callsite_id": "C7_RECEIPT_READBACK_PREAD64",
        },
        {
            "operation_ordinal_u32": 2,
            "operation": "AFTER_FSTAT",
            "record_field": "after_fstat_callsite_sha256",
            "syscall_nr_u32": 5,
            "manifest_callsite_id": "C7_RECEIPT_READBACK_AFTER_FSTAT",
        },
        {
            "operation_ordinal_u32": 3,
            "operation": "MONITOR_FCNTL_READBACK",
            "record_field": "seal_readback_callsite_sha256",
            "syscall_nr_u32": 72,
            "manifest_callsite_id": "C7_RECEIPT_READBACK_GET_SEALS",
        },
    ],
    "manifest_membership": "EACH_ID_EXACTLY_ONCE_IN_CONTROLLER_ROLE_ONLY",
    "resolved_post_ip_policy": "FOUR_DISTINCT",
    "controller_fcntl_commands": ["F_GETFL", "F_GETFD", "F_GET_SEALS"],
    "observation_order": [
        "BEFORE_FSTAT",
        "F_GETFL",
        "F_GETFD",
        "PREAD64_OFFSET0_RESULT160",
        "F_GET_SEALS",
        "AFTER_FSTAT",
    ],
    "path_fallback": "FORBIDDEN",
    "producer_resolved_row": "FORBIDDEN",
    "digest_only_binding": "FORBIDDEN",
    "self_reported_binding": "FORBIDDEN",
}

L9_REPLAY_PROFILE = {
    "name": "ControlSealBootstrapReservationReplayV3",
    "abi": 3,
    "prepare_digest_field": "candidate_private_sink_reservation_sha256",
    "prepare_digest_profile": "CandidatePrivateSinkReservationV2",
    "prepare_boundary": "BEFORE_CANDIDATE_PREPARE_ACK",
    "prepare_observation": "PRE_PREPARE_FD199_EBADF_ONLY",
    "post_commit_digest_field": "candidate_receipt_sink_adoption_sha256",
    "post_commit_digest_profile": "CandidateReceiptSinkAdoptionV2",
    "post_commit_boundary": "AFTER_CONTROLLER_RO_RECEIPT_SEAL_READBACK_V2",
    "post_commit_proof_source": (
        "EXACT_C5_R2_CONTROL_FLOW_PLUS_EXACT_C7_R2_RECEIPT_READBACK_V2"
    ),
    "receipt_readback_record_field": "candidate_receipt_seal_readback_hex",
    "receipt_readback_digest_field": "candidate_receipt_seal_readback_sha256",
    "receipt_readback_digest_profile": "ControlSealReceiptSealReadbackV2",
    "receipt_readback_source": "EXACT_768_BYTES_FROM_HEX",
    "receipt_readback_callsite_binding_profile": (
        "ControlSealReceiptReadbackCallsiteBindingV1"
    ),
    "receipt_readback_callsite_source": "EXACT_C13_RUNTIME_INPUT_CLOSURE",
    "receipt_readback_boundary": (
        "AFTER_BOTH_COMMIT_SENDS_BEFORE_FIRST_CANDIDATE_PROC_OPEN"
    ),
    "receipt_readback_replay_order": [
        "PARSE_EXACT_READBACK_V2",
        "VALIDATE_EXACT_C13_RUNTIME_INPUT_CLOSURE",
        "RESOLVE_FOUR_FIXED_CONTROLLER_MANIFEST_CALLSITE_ROWS",
        "RECOMPUTE_C7_R2_PROGRAM_AND_TERMINAL_MANIFEST_DIGESTS",
        "RECOMPUTE_FOUR_CALLSITE_BINDING_V1_DIGESTS",
        "COMPARE_FOUR_EXACT_READBACK_CALLSITE_FIELDS",
        "RECOMPUTE_ROW0_OBJECT_AND_MONITOR_STAT_EQUALITY",
        "PARSE_EXACT_RUNTIME_RECEIPT160",
        "RECOMPUTE_RUNTIME_RECEIPT_SHA256",
        "RECOMPUTE_READBACK_V2_SHA256",
        "RECOMPUTE_CANDIDATE_RECEIPT_SINK_ADOPTION_V2",
        "REPLAY_L9_EQUALITY_FIELDS",
    ],
    "causal_order": [
        "PRE_PREPARE_FD199_EBADF",
        "CANDIDATE_PREPARE_ACK",
        "WORKER_PREPARE_ACK",
        "CANDIDATE_COMMIT",
        "WORKER_COMMIT",
        "PRE_DUP3_FD199_EBADF",
        "DUP3_198_TO_199_O_CLOEXEC",
        "CLOSE_198",
        "RUNTIME_RECEIPT_WRITE_AND_SEAL",
        "CONTROLLER_RO_RECEIPT_SEAL_READBACK_V2",
        "CANDIDATE_RECEIPT_SINK_ADOPTION_V2_DIGEST",
    ],
    "prepare_digest_future_observation": "FORBIDDEN",
    "self_reported_stat_digest": "FORBIDDEN",
    "digest_only_readback": "FORBIDDEN",
    "digest_only_callsite_binding": "FORBIDDEN",
    "producer_resolved_callsite_row": "FORBIDDEN",
    "use_before_commit": "FORBIDDEN",
    "wire_change": "NONE",
}

RECEIPT_CALLSITE_IMPLEMENTATION_CLAUSE = (
    " Preserve the unchanged exact 768-byte "
    "ControlSealReceiptSealReadbackV2 in L9. Recompute each of its four "
    "callsite digests through ControlSealReceiptReadbackCallsiteBindingV1 "
    "from the exact C7_R2 program, exact terminal callsite manifest, fixed "
    "operation ordinal and syscall number, fixed ASCII manifest ID, and "
    "independently resolved controller ELF row. Resolve all four distinct "
    "post-IP values from the exact C13 runtime-input closure; a path, "
    "producer-supplied row, digest-only binding or self-report is forbidden."
)
RECEIPT_CALLSITE_NEGATIVE_CLAUSE = (
    " Reject an absent, duplicate, cross-role, reordered or substituted "
    "receipt-readback callsite ID; a non-C7_R2 controller role; changed "
    "operation ordinal, record field, syscall number, digest domain, "
    "preimage field, ASCII length or ID byte; an unresolved, path-resolved, "
    "producer-supplied or non-controller ELF row; changed ELF digest, load "
    "bias, post-IP, opcode, C7_R2 program or manifest; repeated post-IP; "
    "self-reported or digest-only binding; missing F_GETFL, F_GETFD or "
    "F_GET_SEALS; changed monitor descriptor, fcntl command, result or "
    "observation order; an old C12/L8 profile; or any C13/L9 replay mismatch."
)

BOOTSTRAP_RESOURCE_IMPLEMENTATION_CLAUSE = (
    " Materialize every bootstrap resource only after ReadyAccepted. Preserve "
    "the exact 2,048-byte envelope and one exact 1,536-byte "
    "ControlSealBootstrapResourceReceiptV1 in L7. The receipt binds the zero "
    "pre-Ready object/right counts, eight ordered raw objects, proc mount and "
    "candidate start authority, both seqpacket cookies and stat identities, "
    "nine fixed class extensions and every creation boundary. Recompute each "
    "row identity from the row with bytes 88..119 zero and the fixed extension; "
    "controller-selected or self-reported extension values are forbidden."
)
BOOTSTRAP_RESOURCE_NEGATIVE_CLAUSE = (
    " Reject a missing, short, long, noncanonical or digest-only bootstrap "
    "envelope or resource receipt; nonzero pre-Ready sensitive count; creation "
    "before ReadyAccepted; reordered, omitted or extra raw object; a changed "
    "proc mount, TGID, starttime, socket cookie, stat identity, PASSCRED value, "
    "class, class flag, primary or secondary digest; a self-reported extension; "
    "row/content/source substitution; or any C11/L7 resource replay mismatch."
)

PRODUCER_ARGV = [
    "tetra-control-seal-capture-v13",
    "--contract-fd", "3",
    "--trace-authority-fd", "4",
    "--candidate-elf-fd", "5",
    "--worker-elf-fd", "6",
    "--controller-elf-fd", "7",
    "--policy-template-fd", "8",
    "--callsite-manifest-fd", "9",
    "--compiler-receipt-fd", "10",
    "--seccomp-object-bundle-fd", "11",
    "--candidate-policy-fd", "12",
    "--worker-policy-fd", "13",
    "--controller-policy-fd", "14",
    "--seccomp-final-fd", "15",
    "--rtm-manifest-fd", "16",
    "--rtm-link-evidence-fd", "17",
    "--output-fd", "18",
    "--current-executable-fd", "19",
]
VALIDATOR_ARGV = [
    "tetra-control-seal-verify-v13",
    "--raw-evidence-fd", "3",
    "--contract-fd", "4",
    "--candidate-elf-fd", "5",
    "--worker-elf-fd", "6",
    "--controller-elf-fd", "7",
    "--policy-template-fd", "8",
    "--callsite-manifest-fd", "9",
    "--compiler-receipt-fd", "10",
    "--seccomp-object-bundle-fd", "11",
    "--candidate-policy-fd", "12",
    "--worker-policy-fd", "13",
    "--controller-policy-fd", "14",
    "--seccomp-final-fd", "15",
    "--rtm-manifest-fd", "16",
    "--rtm-link-evidence-fd", "17",
    "--verdict-fd", "18",
    "--current-executable-fd", "19",
]

SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v79"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v79"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v79.json",
    "docs/contracts/release/v1-roadmap-task-io.v79.json",
    "docs/contracts/release/v1-external-capabilities.v78.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v78.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v79.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v79.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v81.json",
    "docs/contracts/release/v1-roadmap-coverage.v79.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v78.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v79.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v78.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v77.json",
    (
        "docs/plans/2026-08-21-tetra-v1-product-orchestration-v79-"
        "v1-042s-receipt-callsite-binding-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v79.json",
    "docs/contracts/release/v1-authority-manifest.v79.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V78_POINTER,
    "scripts/release/v1_0/product_orchestration_v78.py",
    "scripts/release/v1_0/validate-v1-roadmap-v78.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v78_v1_042s_receipt_readback_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v79.py",
    "scripts/release/v1_0/validate-v1-roadmap-v79.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v79_v1_042s_receipt_callsite_successor_test.py"
    ),
    DECISION_PATH,
    C12_PATH,
    C13_PATH,
    L8_PATH,
    L9_PATH,
    PRIOR_SUCCESSOR_PATH,
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v79-transaction.json"


def _load_v78_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v78_for_v79", V78_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V78 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V78 = _load_v78_module()
_BASE = _V78._BASE
_PHASE_PROJECTION = _V78._PHASE_PROJECTION
_PATH_REPLACEMENTS = dict(zip(_V78.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V78._json_bytes(value, canonical=canonical)


def _schema_bytes(value: dict[str, Any]) -> bytes:
    return (json.dumps(value, ensure_ascii=False, indent=2) + "\n").encode("utf-8")


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V78._load(root, relative)


def _replace(value: Any) -> Any:
    if isinstance(value, dict):
        for key in tuple(value):
            value[key] = _replace(value[key])
        return value
    if isinstance(value, list):
        for index in range(len(value)):
            value[index] = _replace(value[index])
        return value
    if not isinstance(value, str):
        return value
    for old, new in _PATH_REPLACEMENTS.items():
        value = value.replace(old, new)
    for old, new in (
        ("product-orchestration-v78", "product-orchestration-v79"),
        ("tetra.v1.roadmap.task-graph.v78", "tetra.v1.roadmap.task-graph.v79"),
        ("tetra.v1.roadmap.task-io.v78", "tetra.v1.roadmap.task-io.v79"),
        ("tetra.v1.external-capabilities.v77", "tetra.v1.external-capabilities.v78"),
        (
            "tetra.v1.roadmap.evidence-contracts.v77",
            "tetra.v1.roadmap.evidence-contracts.v78",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v78",
            "tetra.v1.roadmap.proof-registry.v79",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v78",
            "tetra.v1.roadmap.proof-case-manifest.v79",
        ),
        ("tetra.v1.roadmap.proof-cases.v78", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v80", "tetra.v1.invalidation-graph.v81"),
        ("tetra.v1.roadmap.coverage.v78", "tetra.v1.roadmap.coverage.v79"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v77",
            "tetra.v1.roadmap.local-output-contract-catalog.v78",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v78",
            "tetra.v1.roadmap-authority-registry.v79",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v77",
            "tetra.v1.roadmap.output-content-registry.v78",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v76",
            "tetra.v1.roadmap.generation-closure.v77",
        ),
        ("tetra.v1.authority-manifest.v78", "tetra.v1.authority-manifest.v79"),
    ):
        value = value.replace(old, new)
    return value


def _insert_mapping_after(
    source: dict[str, Any], after: str, additions: dict[str, Any]
) -> dict[str, Any]:
    result: dict[str, Any] = {}
    inserted = False
    for key, value in source.items():
        result[key] = value
        if key == after:
            for addition, addition_value in additions.items():
                if addition in source:
                    raise ValidationFailure(f"mapping already contains {addition}")
                result[addition] = copy.deepcopy(addition_value)
            inserted = True
    if not inserted:
        raise ValidationFailure(f"mapping anchor is absent: {after}")
    return result


def _insert_required_after(
    required: list[str], after: str, additions: tuple[str, ...]
) -> list[str]:
    if required.count(after) != 1 or any(row in required for row in additions):
        raise ValidationFailure("required-field insertion boundary drifted")
    index = required.index(after) + 1
    return [*required[:index], *additions, *required[index:]]


def render_contract_sources(root: Path) -> dict[str, bytes]:
    c12 = _load(root, C12_PATH)
    c13 = copy.deepcopy(c12)
    properties = c12["properties"]
    if CALLSITE_BINDING_FIELD in properties:
        raise ValidationFailure("C12 unexpectedly defines exact callsite bindings")
    old_readback = properties["receipt_seal_readback_record_profile"]["const"]
    if (
        old_readback.get("receipt_invariants", []).count(
            "C7_R2_CALLSITES_RECOMPUTED_FROM_STATIC_MANIFEST"
        )
        != 1
    ):
        raise ValidationFailure("C12 vague callsite invariant drifted")
    c13["$id"] = "https://tetra.invalid/schema/v1/control-seal-capture-contract.v13"
    c13["title"] = (
        "Tetra v1 trace-isolated control-seal capture contract v13 with "
        "byte-exact receipt-readback callsite bindings"
    )
    c13["required"] = _insert_required_after(
        c13["required"],
        "receipt_seal_readback_record_profile",
        (CALLSITE_BINDING_FIELD,),
    )
    c13["properties"] = _insert_mapping_after(
        c13["properties"],
        "receipt_seal_readback_record_profile",
        {CALLSITE_BINDING_FIELD: {"const": CALLSITE_BINDING_PROFILE}},
    )
    c13["properties"]["receipt_seal_readback_record_profile"] = {
        "const": READBACK_PROFILE
    }
    c13["properties"]["schema"] = {
        "const": "tetra.v1.control-seal-capture-contract.v13"
    }
    c13["properties"]["producer_argv"] = {"const": PRODUCER_ARGV}
    c13["properties"]["validator_argv"] = {"const": VALIDATOR_ARGV}

    l8 = _load(root, L8_PATH)
    l9 = copy.deepcopy(l8)
    old_replay = l8["properties"]["bootstrap_reservation_replay_profile"]
    if old_replay.get("const", {}).get("name") != (
        "ControlSealBootstrapReservationReplayV2"
    ):
        raise ValidationFailure("L8 bootstrap reservation replay drifted")
    l9["$id"] = (
        "https://tetra.invalid/schema/v1/"
        "control-seal-evidence-launch-receipt.v9"
    )
    l9["title"] = (
        "Tetra v1 control-seal evidence launch receipt v9 with exact "
        "receipt-readback callsite replay"
    )
    l9["properties"]["bootstrap_reservation_replay_profile"] = {
        "const": L9_REPLAY_PROFILE
    }
    l9["properties"]["schema"] = {
        "const": "tetra.v1.control-seal-evidence-launch-receipt.v9"
    }
    return {C13_PATH: _schema_bytes(c13), L9_PATH: _schema_bytes(l9)}


def write_contract_sources(root: Path) -> dict[str, Any]:
    outputs = render_contract_sources(root)
    written: list[str] = []
    for path, payload in outputs.items():
        target = root / path
        if target.exists():
            if target.read_bytes() != payload:
                raise ValidationFailure(f"refuse to overwrite drifted contract source: {path}")
            continue
        target.parent.mkdir(parents=True, exist_ok=True)
        with target.open("xb") as stream:
            stream.write(payload)
        written.append(path)
    return {"mode": "write-contracts", "status": "current", "written": written}


def _graph_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)


def _io_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _proof_contract(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(
        row for row in container["proof_contracts"] if row["task_id"] == task_id
    )


def _evidence_contract(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["contracts"] if row["task_id"] == task_id)


def _authority_read_path(locator: str) -> dict[str, Any]:
    return _V78._authority_read_path(locator)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    return _V78._descendants(nodes, edges, order, source)


def _mutation_argv(task_id: str) -> list[str]:
    return [
        "${TETRA_ROADMAP_EXEC}", "run-product-mutation-case",
        "--authority-manifest", ACTIVE_POINTER,
        "--task-graph", OUTPUT_ORDER[0],
        "--task-io", OUTPUT_ORDER[1],
        "--external-capabilities", OUTPUT_ORDER[2],
        "--proof-registry", OUTPUT_ORDER[4],
        "--evidence-contracts", OUTPUT_ORDER[3],
        "--proof-cases", GLOBAL_PROOF_CASES_PATH,
        "--task", task_id,
        "--case", "${TETRA_FAILURE_CASE_ID}",
        "--private-stage", "${TETRA_PRIVATE_STAGE}",
        "--capability-receipt-root", "${TETRA_CAPABILITY_RECEIPT_ROOT}",
        "--raw-result", "${TETRA_MUTATION_RESULT}",
    ]


def _regenerate_input_family(generation: dict[str, Any]) -> None:
    _V78._regenerate_input_family(generation)


def _repair_receipt_callsite_binding(generation: dict[str, Any]) -> None:
    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    files = detail["files"]
    anchor = "E:" + PRIOR_SUCCESSOR_PATH
    new_markers = ["E:" + C13_PATH, "E:" + L9_PATH, "E:" + SUCCESSOR_PATH]
    if files.count(anchor) != 1 or any(row in files for row in new_markers):
        raise ValidationFailure("V78 receipt-callsite source boundary drifted")
    insert_at = files.index(anchor) + 1
    files[insert_at:insert_at] = new_markers

    implementation = detail["implement"][2]
    if (
        implementation.count(OLD_CHAIN) != 1
        or implementation.count("before C12 consumes its SHA-256") != 1
        or "Preserve one exact 768-byte ControlSealReceiptSealReadbackV2 in L8"
        not in implementation
        or RECEIPT_CALLSITE_IMPLEMENTATION_CLAUSE in implementation
    ):
        raise ValidationFailure("V78 active receipt-callsite text drifted")
    detail["implement"][2] = (
        implementation.replace(OLD_CHAIN, ACTIVE_CHAIN)
        .replace("before C12 consumes its SHA-256", "before C13 consumes its SHA-256")
        .replace("exact C12 descriptor-only", "exact C13 descriptor-only")
        .replace(
            "ControlSealBootstrapResourceReceiptV1 in L8",
            "ControlSealBootstrapResourceReceiptV1 in L9",
        )
        .replace(
            "ControlSealReceiptSealReadbackV2 in L8",
            "ControlSealReceiptSealReadbackV2 in L9",
        )
        + RECEIPT_CALLSITE_IMPLEMENTATION_CLAUSE
    )

    old_done = detail["done"]
    done_suffix = (
        " ControlSealReceiptReadbackCallsiteBindingV1 gives L9 one exact "
        "domain and preimage for each fixed C7_R2 operation. The independent "
        "validator resolves all four controller ELF rows, recomputes the four "
        "record digests, and accepts no producer-resolved or digest-only row."
    )
    if old_done.count("C12/L8/S3/X3/Y2/V3") != 1 or done_suffix in old_done:
        raise ValidationFailure("V78 C12/L8 done claim drifted")
    detail["done"] = (
        old_done.replace("C12/L8/S3/X3/Y2/V3", "C13/L9/S3/X3/Y2/V3")
        .replace("replayable in L8", "replayable in L9")
        .replace("gives L8", "gives L9")
        + done_suffix
    )
    old_forbidden = detail["forbidden"]
    if RECEIPT_CALLSITE_NEGATIVE_CLAUSE in old_forbidden:
        raise ValidationFailure("V78 receipt-callsite negative contract drifted")
    detail["forbidden"] = (
        old_forbidden.replace("C12/L8", "C13/L9")
        + RECEIPT_CALLSITE_NEGATIVE_CLAUSE
    )

    task = _io_task(generation["task_io"], TASK_ID)
    for locator in (C13_PATH, L9_PATH, SUCCESSOR_PATH):
        if any(row["locator"] == locator for row in task["paths"]):
            raise ValidationFailure(f"V78 already binds V79 input {locator}")
        task["paths"].append(_authority_read_path(locator))
    task["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))
    if not task["negative_tests"] or task["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V78 task negative contract drifted")
    task["negative_tests"][0] = detail["forbidden"]
    if not task["evidence_requirements"] or task["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V78 task aggregate evidence requirement drifted")
    task["evidence_requirements"][-1] = detail["done"]

    _regenerate_input_family(generation)
    read_inputs = sorted(
        [row["locator"] for row in task["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    for claim in proof["done_claims"]:
        claim["input_locator_ids"] = copy.deepcopy(read_inputs)
        if claim["claim_kind"] == "TASK_AGGREGATE":
            claim["summary"] = detail["done"]
            claim["provenance_text_sha256"] = hashlib.sha256(
                detail["done"].encode("utf-8")
            ).hexdigest()
    first_rule = proof["forbidden_rules"][0]
    if first_rule["summary"] != old_forbidden:
        raise ValidationFailure("V78 proof negative contract drifted")
    first_rule["summary"] = detail["forbidden"]
    first_rule["provenance_text_sha256"] = hashlib.sha256(
        detail["forbidden"].encode("utf-8")
    ).hexdigest()

    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if evidence["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V78 evidence negative contract drifted")
    evidence["negative_tests"][0] = detail["forbidden"]
    if evidence["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V78 evidence aggregate requirement drifted")
    evidence["evidence_requirements"][-1] = detail["done"]


def _proof_cases_for_v1_023i(generation: dict[str, Any]) -> dict[str, Any]:
    manifest = next(
        row
        for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    return {
        "schema": SCOPED_SCHEMA,
        "product_task_count": 1,
        "bootstrap_task_count": 0,
        "unified_task_count": 1,
        "expanded_case_count": len(manifest["cases"]),
        "generation": "product-orchestration-v79",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V78.load_generation(root)
    _V78.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v79"
    schema_updates = {
        "task_graph": "tetra.v1.roadmap.task-graph.v79",
        "task_io": "tetra.v1.roadmap.task-io.v79",
        "capabilities": "tetra.v1.external-capabilities.v78",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v78",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v79",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v79",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v78"
        ),
    }
    for key, schema in schema_updates.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v79"}
        )
    _repair_receipt_callsite_binding(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V79 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v81",
        "generation": "product-orchestration-v79",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": (
                "CONTROL_SEAL_RECEIPT_READBACK_CALLSITE_BINDING_SUCCESSOR_V1"
            ),
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_042S_C12_RECEIPT_CALLSITE_DIGEST_PREIMAGE_ABSENT",
            "observed_failure_codes": [
                "V1_042S_C12_CALLSITE_DIGEST_DOMAIN_ABSENT",
                "V1_042S_C12_CALLSITE_DIGEST_PREIMAGE_ABSENT",
                "V1_042S_C12_OPERATION_TO_MANIFEST_MAPPING_ABSENT",
                "V1_042S_C7_RECEIPT_READBACK_CALLSITE_IDS_ABSENT",
                "V1_042S_L8_INDEPENDENT_CALLSITE_REPLAY_IMPOSSIBLE",
            ],
            "mismatched_task_ids": [TASK_ID],
            "decision_successor_path": SUCCESSOR_PATH,
            "repaired_authority_locators": list(OUTPUT_ORDER),
            "repaired_contract_fields": [
                "control_seal_c13_receipt_readback_callsite_binding_v1",
                "control_seal_c13_four_fixed_manifest_callsite_ids",
                "control_seal_c13_exact_callsite_digest_domain_and_preimage",
                "control_seal_c13_independent_resolved_controller_elf_rows",
                "control_seal_l9_exact_four_callsite_digest_replay",
                "control_seal_l9_c13_runtime_input_closure_source",
                "control_seal_proof_input_closure",
            ],
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable_outside_invalidation": True,
            "prior_product_evidence_reusable": False,
            "invalidated_phase_ids": invalidated,
            "invalidated_phase_count": len(invalidated),
        },
    }
    return generation


def load_generation(root: Path) -> dict[str, Any]:
    manifest = _load(root, ACTIVE_POINTER)
    return {
        "generation": manifest["generation"],
        "task_graph": _load(root, OUTPUT_ORDER[0]),
        "task_io": _load(root, OUTPUT_ORDER[1]),
        "capabilities": _load(root, OUTPUT_ORDER[2]),
        "evidence": _load(root, OUTPUT_ORDER[3]),
        "proof_modules": _load(root, OUTPUT_ORDER[4]),
        "proof_cases": _load(root, OUTPUT_ORDER[5]),
        "invalidation": _load(root, OUTPUT_ORDER[6]),
        "coverage": _load(root, OUTPUT_ORDER[7]),
        "local_output_catalog": _load(root, OUTPUT_ORDER[8]),
        "scoped_proof_cases": _load(root, SCOPED_PROOF_CASES_PATH),
        "native_authority": manifest["native_authority"],
        "transition_policy": manifest["transition_policy"],
        "promotion_policy": manifest["promotion_policy"],
    }


def _validate_runner_ownership(generation: dict[str, Any]) -> None:
    wk02 = next(
        row
        for row in generation["task_io"]["bootstrap_tasks"]
        if row["task_id"] == "WK-EXE-02"
    )
    owned = {
        row["locator"]
        for row in wk02["paths"]
        if row.get("output_owner") == "WK-EXE-02"
    }
    if not _BASE.EXECUTOR_PATHS.issubset(owned):
        raise ValidationFailure("WK-EXE-02 V79 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        command = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(
                f"{task['task_id']} V79 mutation authority is stale"
            )
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V79 product runner owner path drifted"
            )


def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V79 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V79 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V79 {key} digest closure drifted")

    predecessor = _V78.load_generation(root)
    old_manifests = {
        row["task_id"]: row
        for row in predecessor["proof_cases"]["task_case_manifests"]
    }
    current_manifests = {
        row["task_id"]: row
        for row in generation["proof_cases"]["task_case_manifests"]
    }
    old_proof = _proof_contract(predecessor["proof_modules"], TASK_ID)
    current_proof = _proof_contract(generation["proof_modules"], TASK_ID)
    old_families = {
        row["family_id"]: row for row in old_proof["universal_case_families"]
    }
    current_families = {
        row["family_id"]: row
        for row in current_proof["universal_case_families"]
    }
    input_delta = (
        len(current_families["U02-INPUT"]["selector_ids"])
        - len(old_families["U02-INPUT"]["selector_ids"])
    )
    output_delta = (
        len(current_families["U04-OUTPUT"]["selector_ids"])
        - len(old_families["U04-OUTPUT"]["selector_ids"])
    )
    if input_delta != 3 or output_delta != 0:
        raise ValidationFailure("V79 V1-042S selector delta is not exact")
    expected_delta = (
        input_delta * len(current_families["U02-INPUT"]["operator_bindings"])
    )
    if expected_delta != 9:
        raise ValidationFailure("V79 V1-042S proof-case delta is not nine")
    for task_id, manifest in current_manifests.items():
        expected = len(old_manifests[task_id]["cases"])
        if task_id == TASK_ID:
            expected += expected_delta
        if len(manifest["cases"]) != expected:
            raise ValidationFailure(f"V79 {task_id} proof-case cardinality drifted")
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"] + expected_delta
    ):
        raise ValidationFailure("V79 global proof-case cardinality drifted")


def _validate_scoped_registry(generation: dict[str, Any]) -> None:
    scoped = generation["scoped_proof_cases"]
    expected = next(
        row
        for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        generation["proof_cases"].get("schema") != GLOBAL_SCHEMA
        or scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v79"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V79 scoped V1-023I registry drifted")
    task = _io_task(generation["task_io"], "V1-023I")
    paths = {row["locator"]: row for row in task["paths"]}
    for locator in (SCOPED_PROOF_CASES_PATH, GLOBAL_PROOF_CASES_PATH):
        row = paths.get(locator)
        if (
            row is None
            or row["access"] != "read"
            or row["producer"] != "authority-baseline"
            or row.get("output_owner") is not None
        ):
            raise ValidationFailure(f"V79 proof input binding drifted: {locator}")
    command = next(
        row
        for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_index = command["argv"].index("--proof-cases") + 1
    if command["argv"][proof_index] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V79 V1-023I command lost scoped registry")


def _validate_runtime_schema(root: Path) -> None:
    _V78._validate_runtime_schema(root)
    if hashlib.sha256((root / C12_PATH).read_bytes()).hexdigest() != C12_SHA256:
        raise ValidationFailure("immutable C12 predecessor drifted")
    if hashlib.sha256((root / L8_PATH).read_bytes()).hexdigest() != L8_SHA256:
        raise ValidationFailure("immutable L8 predecessor drifted")

    rendered = render_contract_sources(root)
    for path, expected in rendered.items():
        if not (root / path).is_file() or (root / path).read_bytes() != expected:
            raise ValidationFailure(f"V79 contract source drifted: {path}")

    c12 = _load(root, C12_PATH)
    c13 = _load(root, C13_PATH)
    c12_properties = c12.get("properties", {})
    c13_properties = c13.get("properties", {})
    retained_drift = [
        name
        for name, value in c12_properties.items()
        if name
        not in {
            "schema",
            "producer_argv",
            "validator_argv",
            "receipt_seal_readback_record_profile",
        }
        and c13_properties.get(name) != value
    ]
    rows = CALLSITE_BINDING_PROFILE.get("callsites", [])
    row_ids = [row.get("manifest_callsite_id") for row in rows]
    row_fields = [row.get("record_field") for row in rows]
    row_ordinals = [row.get("operation_ordinal_u32") for row in rows]
    row_syscalls = [row.get("syscall_nr_u32") for row in rows]
    old_invariants = c12_properties.get(
        "receipt_seal_readback_record_profile", {}
    ).get("const", {}).get("receipt_invariants", [])
    if (
        c13.get("$schema") != c12.get("$schema")
        or c13.get("$id")
        != "https://tetra.invalid/schema/v1/control-seal-capture-contract.v13"
        or c13.get("title")
        != (
            "Tetra v1 trace-isolated control-seal capture contract v13 with "
            "byte-exact receipt-readback callsite bindings"
        )
        or c13.get("type") != "object"
        or c13.get("additionalProperties") is not False
        or c13.get("$defs") != c12.get("$defs")
        or set(c13.get("required", [])) != set(c13_properties)
        or set(c13.get("required", [])) - set(c12.get("required", []))
        != {CALLSITE_BINDING_FIELD}
        or set(c13_properties) - set(c12_properties)
        != {CALLSITE_BINDING_FIELD}
        or retained_drift
        or c13_properties.get("schema", {}).get("const")
        != "tetra.v1.control-seal-capture-contract.v13"
        or c13_properties.get("producer_argv", {}).get("const") != PRODUCER_ARGV
        or c13_properties.get("validator_argv", {}).get("const") != VALIDATOR_ARGV
        or c13_properties.get(
            "receipt_seal_readback_record_profile", {}
        ).get("const")
        != READBACK_PROFILE
        or c13_properties.get(CALLSITE_BINDING_FIELD, {}).get("const")
        != CALLSITE_BINDING_PROFILE
        or old_invariants.count(
            "C7_R2_CALLSITES_RECOMPUTED_FROM_STATIC_MANIFEST"
        )
        != 1
        or CALLSITE_BINDING_PROFILE.get("digest_domain")
        != "tetra.control-seal.receipt-readback-callsite.v1\0"
        or CALLSITE_BINDING_PROFILE.get("digest_preimage")
        != [
            "DOMAIN",
            "C7_R2_PROGRAM_SHA32",
            "TERMINAL_CALLSITE_MANIFEST_SHA32",
            "OPERATION_ORDINAL_U32LE",
            "SYSCALL_NR_U32LE",
            "CALLSITE_ID_LENGTH_U32LE",
            "CALLSITE_ID_ASCII",
            "ELF_SHA32",
            "LOAD_BIAS_U64LE",
            "POST_IP_U64LE",
            "SYSCALL_OPCODE_BYTES_0F05",
        ]
        or row_ordinals != [0, 1, 2, 3]
        or row_syscalls != [5, 17, 5, 72]
        or row_fields
        != [
            "before_fstat_callsite_sha256",
            "pread64_callsite_sha256",
            "after_fstat_callsite_sha256",
            "seal_readback_callsite_sha256",
        ]
        or row_ids
        != [
            "C7_RECEIPT_READBACK_BEFORE_FSTAT",
            "C7_RECEIPT_READBACK_PREAD64",
            "C7_RECEIPT_READBACK_AFTER_FSTAT",
            "C7_RECEIPT_READBACK_GET_SEALS",
        ]
        or len(set(row_ids)) != 4
        or any(
            not isinstance(value, str)
            or not value.isascii()
            or not value.isprintable()
            for value in row_ids
        )
        or CALLSITE_BINDING_PROFILE.get("resolved_post_ip_policy")
        != "FOUR_DISTINCT"
        or CALLSITE_BINDING_PROFILE.get("path_fallback") != "FORBIDDEN"
        or CALLSITE_BINDING_PROFILE.get("producer_resolved_row")
        != "FORBIDDEN"
        or CALLSITE_BINDING_PROFILE.get("digest_only_binding")
        != "FORBIDDEN"
        or CALLSITE_BINDING_PROFILE.get("self_reported_binding")
        != "FORBIDDEN"
    ):
        raise ValidationFailure("C13 receipt-callsite schema drifted")

    l8 = _load(root, L8_PATH)
    l9 = _load(root, L9_PATH)
    l8_properties = l8.get("properties", {})
    l9_properties = l9.get("properties", {})
    retained_l9_drift = [
        name
        for name, value in l8_properties.items()
        if name not in {"schema", "bootstrap_reservation_replay_profile"}
        and l9_properties.get(name) != value
    ]
    if (
        l9.get("$schema") != l8.get("$schema")
        or l9.get("$id")
        != (
            "https://tetra.invalid/schema/v1/"
            "control-seal-evidence-launch-receipt.v9"
        )
        or l9.get("title")
        != (
            "Tetra v1 control-seal evidence launch receipt v9 with exact "
            "receipt-readback callsite replay"
        )
        or l9.get("type") != "object"
        or l9.get("additionalProperties") is not False
        or l9.get("$defs") != l8.get("$defs")
        or l9.get("required") != l8.get("required")
        or set(l9_properties) != set(l8_properties)
        or retained_l9_drift
        or l9_properties.get("schema", {}).get("const")
        != "tetra.v1.control-seal-evidence-launch-receipt.v9"
        or l9_properties.get("bootstrap_reservation_replay_profile", {}).get(
            "const"
        )
        != L9_REPLAY_PROFILE
        or L9_REPLAY_PROFILE["receipt_readback_source"]
        != "EXACT_768_BYTES_FROM_HEX"
        or L9_REPLAY_PROFILE["receipt_readback_callsite_binding_profile"]
        != "ControlSealReceiptReadbackCallsiteBindingV1"
        or L9_REPLAY_PROFILE["receipt_readback_callsite_source"]
        != "EXACT_C13_RUNTIME_INPUT_CLOSURE"
        or L9_REPLAY_PROFILE["digest_only_callsite_binding"] != "FORBIDDEN"
        or L9_REPLAY_PROFILE["producer_resolved_callsite_row"] != "FORBIDDEN"
    ):
        raise ValidationFailure("L9 receipt-callsite replay schema drifted")


def _validate_successor_contract(
    root: Path, generation: dict[str, Any]
) -> None:
    _validate_runtime_schema(root)
    new_locators = {C13_PATH, L9_PATH, SUCCESSOR_PATH}
    graph_ids = {
        task["id"]
        for task in generation["task_graph"]["tasks"]
        if any(
            "E:" + locator in task["authored_task_detail"]["files"]
            for locator in new_locators
        )
    }
    io_ids = {
        task["task_id"]
        for task in generation["task_io"]["tasks"]
        if any(row["locator"] in new_locators for row in task["paths"])
    }
    if graph_ids != {TASK_ID} or io_ids != {TASK_ID}:
        raise ValidationFailure("V79 successor input task set is not exact")

    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    implementation = detail["implement"][2]
    if (
        any(
            "E:" + path not in detail["files"]
            for path in (
                C12_PATH,
                C13_PATH,
                L8_PATH,
                L9_PATH,
                PRIOR_SUCCESSOR_PATH,
                SUCCESSOR_PATH,
            )
        )
        or ACTIVE_CHAIN not in implementation
        or OLD_CHAIN in implementation
        or "before C12 consumes its SHA-256" in implementation
        or "before C13 consumes its SHA-256" not in implementation
        or "CandidatePrivateSinkReservationV2" not in implementation
        or "CandidateReceiptSinkAdoptionV2" not in implementation
        or "ControlSealBootstrapResourceReceiptV1" not in implementation
        or "ControlSealReceiptSealReadbackV2" not in implementation
        or "ControlSealReceiptReadbackCallsiteBindingV1" not in implementation
        or RECEIPT_CALLSITE_IMPLEMENTATION_CLAUSE not in implementation
        or RECEIPT_CALLSITE_NEGATIVE_CLAUSE not in detail["forbidden"]
        or "C13/L9/S3/X3/Y2/V3" not in detail["done"]
    ):
        raise ValidationFailure(
            "V79 V1-042S authored receipt-callsite closure drifted"
        )

    task = _io_task(generation["task_io"], TASK_ID)
    paths = {row["locator"]: row for row in task["paths"]}
    for locator in new_locators:
        if paths.get(locator) != _authority_read_path(locator):
            raise ValidationFailure(f"V79 task input drifted: {locator}")
    if not task["negative_tests"] or task["negative_tests"][0] != detail["forbidden"]:
        raise ValidationFailure("V79 task negative contract drifted")

    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    read_inputs = sorted(
        [row["locator"] for row in task["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    if any(row["input_locator_ids"] != read_inputs for row in proof["done_claims"]):
        raise ValidationFailure("V79 proof input closure drifted")
    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if (
        evidence["negative_tests"][0] != detail["forbidden"]
        or task["evidence_requirements"][-1] != detail["done"]
        or evidence["evidence_requirements"][-1] != detail["done"]
    ):
        raise ValidationFailure("V79 proof/evidence text projection drifted")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V78_POINTER).read_bytes()).hexdigest() != V78_POINTER_SHA256:
        raise ValidationFailure("immutable Product V78 predecessor drift")
    if generation.get("generation") != "product-orchestration-v79":
        raise ValidationFailure("V79 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v79",
        "task_io": "tetra.v1.roadmap.task-io.v79",
        "capabilities": "tetra.v1.external-capabilities.v78",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v78",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v79",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v79",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v78"
        ),
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V79 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v79":
            raise ValidationFailure(f"V79 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old
        for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V78 authority locator remains: " + ", ".join(stale)
        )
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    _validate_successor_contract(root, generation)
    try:
        _V78._V77._V76._V75._V74._V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._validate_repair(
            generation
        )
        _V78._V77._V76._V75._V74._V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._V63._validate_affected_tasks(
            generation
        )
        _V78._V77._V76._V75._V74._V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._V63._V62._validate_v1_042_contract(
            generation
        )
    except RuntimeError as error:
        raise ValidationFailure(str(error)) from error

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v81"
        or invalidation.get("generation") != "product-orchestration-v79"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "CONTROL_SEAL_RECEIPT_READBACK_CALLSITE_BINDING_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_042S_C12_RECEIPT_CALLSITE_DIGEST_PREIMAGE_ABSENT"
        or successor.get("mismatched_task_ids") != [TASK_ID]
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("repaired_authority_locators") != list(OUTPUT_ORDER)
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable_outside_invalidation")
        is not True
        or successor.get("prior_product_evidence_reusable") is not False
    ):
        raise ValidationFailure("V79 successor invalidation closure mismatch")
    for retained in (
        "V1-023I#implementation",
        "V1-032R#implementation",
        "V1-040#implementation",
        "V1-041#implementation",
        "V1-042#implementation",
        "V1-076A#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V79 invalidated retained phase {retained}")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    return {
        "ready_phase_count": 1,
        "next_ready_phase": NEXT_READY_PHASE,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "proof_ref_mismatch_count": len(_BASE._proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "v1_042s_expanded_proof_case_count": proof["expanded_case_count"],
        "expanded_proof_case_count": generation["proof_cases"][
            "expanded_case_count"
        ],
        "invalidated_phase_count": len(invalidated),
        "authority_repair_owner_task_id": "V1-100",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V79 receipt-callsite repair\n\n"
        "V79 preserves immutable V78 and completed work outside the V1-042S "
        "descendant closure. C13 defines one exact domain, byte preimage and "
        "operation-to-manifest mapping for each of the four C7_R2 receipt "
        "readback callsites. L9 requires independent resolution against the "
        "exact controller ELF and C13 runtime-input closure before the "
        "unchanged ReceiptSealReadbackV2 and CandidateReceiptSinkAdoptionV2 "
        "replay. C12, L8 and all prior manifests remain immutable historical "
        "inputs.\n"
    )


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    for index, key in enumerate(
        (
            "task_graph", "task_io", "capabilities", "evidence",
            "proof_modules", "proof_cases", "invalidation", "coverage",
            "local_output_catalog",
        )
    ):
        values[OUTPUT_ORDER[index]] = _json_bytes(generation[key])
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap-authority-registry.v79",
            "generation": "product-orchestration-v79",
            "active_pointer": ACTIVE_POINTER,
            "entries": [
                {
                    "path": path,
                    "kind": "FILE",
                    "authority_class": (
                        "GENERATION_POINTER"
                        if path == ACTIVE_POINTER
                        else "CONTENT_AUTHORITY"
                    ),
                }
                for path in registry_paths
            ],
        }
    )
    output_rows = [
        {
            "task_id": row["task_id"],
            "locator": row["locator"],
            "availability_phase": row["availability_phase"],
            "owner": row["task_id"],
        }
        for row in generation["local_output_catalog"]["rows"]
    ]
    values[OUTPUT_ORDER[10]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap.output-content-registry.v78",
            "generation": "product-orchestration-v79",
            "rows": output_rows,
            "row_count": len(output_rows),
        }
    )
    values[OUTPUT_ORDER[12]] = _appendix().encode("utf-8")
    values[SCOPED_PROOF_CASES_PATH] = _json_bytes(generation["scoped_proof_cases"])
    source_rows = [
        {
            "path": path,
            "bytes_u64": str((root / path).stat().st_size),
            "sha256": hashlib.sha256((root / path).read_bytes()).hexdigest(),
        }
        for path in SOURCE_PATHS
    ]
    closure_paths = [*OUTPUT_ORDER[:11], OUTPUT_ORDER[12], OUTPUT_ORDER[13]]
    closure_members = [
        {
            "path": path,
            "bytes_u64": str(len(values[path])),
            "sha256": hashlib.sha256(values[path]).hexdigest(),
        }
        for path in closure_paths
    ]
    values[OUTPUT_ORDER[11]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap.generation-closure.v77",
            "generation": "product-orchestration-v79",
            "members": closure_members,
            "member_count": len(closure_members),
            "source_rows": source_rows,
            "source_row_count": len(source_rows),
        }
    )
    content_rows = [
        {
            "path": path,
            "bytes_u64": str(len(values[path])),
            "sha256": hashlib.sha256(values[path]).hexdigest(),
        }
        for path in OUTPUT_ORDER[:-1]
    ]
    generation_digest = hashlib.sha256(
        b"tetra-product-orchestration-v79\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update(
        {
            "authority_repair_owner_task_id": "V1-100",
            "authority_repair_ready_phase_id": NEXT_READY_PHASE,
            "authority_repair_root_phase_ids": [SOURCE_PHASE],
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable_outside_invalidation": True,
            "prior_product_evidence_reusable": False,
        }
    )
    values[ACTIVE_POINTER] = _json_bytes(
        {
            "schema": "tetra.v1.authority-manifest.v79",
            "manifest_version": 79,
            "generation": "product-orchestration-v79",
            "active": True,
            "predecessor": {
                "path": V78_POINTER,
                "sha256": V78_POINTER_SHA256,
                "state": "IMMUTABLE_REPLAY_INPUT",
            },
            "native_authority": generation["native_authority"],
            "content_rows": content_rows,
            "content_row_count": len(content_rows),
            "source_rows": source_rows,
            "source_row_count": len(source_rows),
            "generation_sha256": generation_digest,
            "pointer_publish_policy": "ACTIVE_MANIFEST_REPLACED_LAST",
            "transition_policy": transition,
            "promotion_policy": generation["promotion_policy"],
        },
        canonical=True,
    )
    return {path: values[path] for path in OUTPUT_ORDER}


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER:
        raise ValidationFailure("partial or reordered V79 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V79 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V79 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V79 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V78._matches_output(path, expected)


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    output_count = len(outputs)
    generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [
            path for path, data in outputs.items()
            if not _matches_output(root / path, data)
        ]
        if stale:
            raise ValidationFailure(
                "authoritative V79 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V79 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v79-stage-", dir=root))
    backups = stage / "backups"
    backups.mkdir()
    published: list[str] = []
    try:
        for path, data in outputs.items():
            target = stage / "outputs" / path
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(data)
        journal.write_bytes(
            _json_bytes(
                {
                    "schema": "tetra.v1.product-orchestration-transaction.v1",
                    "state": "PREPARED",
                    "output_order": list(OUTPUT_ORDER),
                    "active_pointer": ACTIVE_POINTER,
                },
                canonical=True,
            )
        )
        for index, path in enumerate(OUTPUT_ORDER):
            destination = root / path
            if destination.exists():
                shutil.copyfile(destination, backups / str(index))
            destination.parent.mkdir(parents=True, exist_ok=True)
            os.replace(stage / "outputs" / path, destination)
            published.append(path)
        stale = [
            path for path, data in outputs.items()
            if not _matches_output(root / path, data)
        ]
        if stale:
            raise ValidationFailure(
                "published V79 member differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        journal.unlink()
        return {
            "mode": "write",
            "status": "published",
            "output_count": output_count,
            "generation_sha256": generation_sha256,
        }
    except BaseException:
        for path in reversed(published):
            index = OUTPUT_ORDER.index(path)
            destination = root / path
            backup = backups / str(index)
            if backup.exists():
                os.replace(backup, destination)
            elif destination.exists():
                destination.unlink()
        if journal.exists():
            journal.unlink()
        raise
    finally:
        shutil.rmtree(stage, ignore_errors=True)


def main(arguments: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description=(
            "Product Orchestration V79 receipt-readback callsite-binding successor renderer"
        )
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    modes.add_argument("--write-contracts", action="store_true")
    options = parser.parse_args(arguments)
    try:
        if options.write_contracts:
            result = write_contract_sources(ROOT)
        else:
            result = run(ROOT, write=options.write)
    except (
        ValidationFailure,
        OSError,
        KeyError,
        StopIteration,
        TypeError,
        ValueError,
    ) as error:
        print(f"product-orchestration-v79: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
