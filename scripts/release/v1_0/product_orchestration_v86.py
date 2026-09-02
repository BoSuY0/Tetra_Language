#!/usr/bin/env python3
"""Publish V86 with a causally complete receipt-readback barrier."""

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
    """The V86 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V85_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v85.py"
V85_POINTER = "docs/contracts/release/v1-authority-manifest.v85.json"
V85_POINTER_SHA256 = (
    "c5189a1269c4e6b80933aa582468fd895387351920d495e78427dec6bcf65a43"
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
    "control_seal_worker_proc_ready_transfer_authority_successor_v1.md"
)
SUCCESSOR_PATH = (
    "docs/architecture/"
    "control_seal_receipt_readback_barrier_successor_v1.md"
)
C16_PATH = "docs/contracts/release/control-seal-capture-contract.v16.schema.json"
C16_SHA256 = "a3b18c8e23a21adf4dd4303e098d90a5aabafa755a0a2c50da45ca12c701ef60"
C17_PATH = "docs/contracts/release/control-seal-capture-contract.v17.schema.json"
L13_PATH = (
    "docs/contracts/release/control-seal-evidence-launch-receipt.v13.schema.json"
)
L13_SHA256 = "51fdf2e9919598f0341c2d4ebe7cd4e47f37a80393fe7d4d98c019cf428adaef"
L14_PATH = (
    "docs/contracts/release/control-seal-evidence-launch-receipt.v14.schema.json"
)
ACTIVE_CHAIN = "C17->L14->S3->X3->Y2->V3"

CANDIDATE_RECEIPT_SEALED_DOMAIN = (
    "tetra.control-seal.candidate-receipt-sealed.v1\0"
)
CONTROLLER_READBACK_ACCEPTED_DOMAIN = (
    "tetra.control-seal.controller-receipt-readback-accepted.v1\0"
)
CANDIDATE_RECEIPT_SEALED_LAYOUT = [
    {"offset": 0, "type": "u8[8]", "name": "magic:T4CSRSL1"},
    {"offset": 8, "type": "u32", "name": "abi"},
    {"offset": 12, "type": "u32", "name": "bytes"},
    {"offset": 16, "type": "u32", "name": "flags"},
    {"offset": 20, "type": "u32", "name": "sequence"},
    {"offset": 24, "type": "u64", "name": "reserved_zero"},
    {"offset": 32, "type": "u8[32]", "name": "attempt_binding_sha256"},
    {"offset": 64, "type": "u8[32]", "name": "execution_generation_id"},
    {"offset": 96, "type": "u8[32]", "name": "bootstrap_commit_sha256"},
    {"offset": 128, "type": "u8[32]", "name": "runtime_receipt_sha256"},
]
CONTROLLER_READBACK_ACCEPTED_LAYOUT = [
    {"offset": 0, "type": "u8[8]", "name": "magic:T4CSRBA1"},
    {"offset": 8, "type": "u32", "name": "abi"},
    {"offset": 12, "type": "u32", "name": "bytes"},
    {"offset": 16, "type": "u32", "name": "flags"},
    {"offset": 20, "type": "u32", "name": "sequence"},
    {"offset": 24, "type": "u64", "name": "reserved_zero"},
    {"offset": 32, "type": "u8[32]", "name": "attempt_binding_sha256"},
    {"offset": 64, "type": "u8[32]", "name": "execution_generation_id"},
    {
        "offset": 96,
        "type": "u8[32]",
        "name": "candidate_receipt_sealed_sha256",
    },
    {
        "offset": 128,
        "type": "u8[32]",
        "name": "receipt_seal_readback_sha256",
    },
]

RECEIPT_READBACK_BARRIER_PROFILE_V1 = {
    "name": "ControlSealReceiptReadbackBarrierV1",
    "abi": 1,
    "transport": "CANDIDATE_CONTROL_FD3_AF_UNIX_SOCK_SEQPACKET_PASSCRED",
    "packet_count": 2,
    "retry_count": 0,
    "candidate_receipt_sealed_bytes": 160,
    "candidate_receipt_sealed_flags_u32": 15,
    "candidate_receipt_sealed_flag_bits": {
        "BOTH_COMMITS_OBSERVED": 0,
        "RUNTIME_RECEIPT_WRITTEN": 1,
        "RUNTIME_RECEIPT_SEALED_15": 2,
        "ZERO_RIGHTS": 3,
    },
    "candidate_receipt_sealed_sequence_u32": 1,
    "candidate_receipt_sealed_layout": CANDIDATE_RECEIPT_SEALED_LAYOUT,
    "candidate_receipt_sealed_digest_domain": CANDIDATE_RECEIPT_SEALED_DOMAIN,
    "candidate_receipt_sealed_digest_preimage": (
        "DOMAIN||EXACT_CANDIDATE_RECEIPT_SEALED_V1_160"
    ),
    "controller_readback_accepted_bytes": 160,
    "controller_readback_accepted_flags_u32": 15,
    "controller_readback_accepted_flag_bits": {
        "CANDIDATE_SIGNAL_AUTHENTICATED": 0,
        "RECEIPT_READBACK_SUCCEEDED": 1,
        "BEFORE_FIRST_CANDIDATE_PROC_OPEN": 2,
        "ZERO_RIGHTS": 3,
    },
    "controller_readback_accepted_sequence_u32": 1,
    "controller_readback_accepted_layout": CONTROLLER_READBACK_ACCEPTED_LAYOUT,
    "controller_readback_accepted_digest_domain": (
        CONTROLLER_READBACK_ACCEPTED_DOMAIN
    ),
    "controller_readback_accepted_digest_preimage": (
        "DOMAIN||EXACT_CONTROLLER_RECEIPT_READBACK_ACCEPTED_V1_160"
    ),
    "candidate_signal_sender": "LAUNCH_BOUND_CANDIDATE",
    "candidate_signal_receiver": "CONTROLLER",
    "candidate_signal_ancillary": "ONE_KERNEL_UCRED_ZERO_RIGHTS",
    "accepted_sender": "CONTROLLER",
    "accepted_receiver": "LAUNCH_BOUND_CANDIDATE",
    "accepted_ancillary": "ONE_KERNEL_UCRED_ZERO_RIGHTS",
    "bootstrap_commit_send_order": ["WORKER", "CANDIDATE"],
    "causal_order": [
        "BOTH_BOOTSTRAP_COMMITS_SENT",
        "CANDIDATE_RECEIPT_SINK_FD_ADOPTED",
        "CANDIDATE_RUNTIME_RECEIPT_WRITTEN_AND_SEALED",
        "CANDIDATE_RECEIPT_SEALED_V1_SENT",
        "CONTROLLER_AUTHENTICATES_CANDIDATE_RECEIPT_SEALED_V1",
        "CONTROLLER_EXACT_C7_R2_RECEIPT_READBACK_V2",
        "CONTROLLER_RECEIPT_READBACK_ACCEPTED_V1_SENT",
        "CANDIDATE_AUTHENTICATES_READBACK_ACCEPTED_V1",
        "CANDIDATE_CONTROL_FD3_CLOSED_EBADF_PROVED",
        "FIRST_CANDIDATE_PROC_OPEN",
    ],
    "candidate_proc_open_before_accepted": "FORBIDDEN",
    "poll_sleep_peek_retry_or_fallback": "FORBIDDEN",
    "rights_on_either_packet": "FORBIDDEN",
    "self_reported_controller_readback": "FORBIDDEN",
}

RECEIPT_READBACK_BARRIER_EVIDENCE_FIELDS = [
    "candidate_receipt_sealed_hex",
    "candidate_receipt_sealed_sha256",
    "candidate_receipt_sealed_payload_bytes",
    "candidate_receipt_sealed_rights_count",
    "candidate_receipt_sealed_credentials_cmsg_count",
    "candidate_receipt_sealed_receive_flags",
    "candidate_receipt_sealed_message_flags",
    "candidate_receipt_sealed_credential_pid",
    "candidate_receipt_sealed_credential_uid",
    "candidate_receipt_sealed_credential_gid",
    "candidate_receipt_sealed_received_monotonic_ns_u64",
    "controller_receipt_readback_accepted_hex",
    "controller_receipt_readback_accepted_sha256",
    "controller_receipt_readback_accepted_sent_monotonic_ns_u64",
]

RECEIPT_READBACK_BARRIER_REPLAY_PROFILE_V1 = {
    "name": "ControlSealReceiptReadbackBarrierReplayV1",
    "abi": 1,
    "evidence_schema": "L14",
    "capture_contract_schema": "C17",
    "barrier_profile": "ControlSealReceiptReadbackBarrierV1",
    "candidate_signal_wire_source": (
        "EXACT_160_BYTES_FROM_CANDIDATE_RECEIPT_SEALED_HEX"
    ),
    "candidate_signal_digest_field": "candidate_receipt_sealed_sha256",
    "candidate_kernel_observation_fields": [
        "candidate_receipt_sealed_payload_bytes",
        "candidate_receipt_sealed_rights_count",
        "candidate_receipt_sealed_credentials_cmsg_count",
        "candidate_receipt_sealed_receive_flags",
        "candidate_receipt_sealed_message_flags",
        "candidate_receipt_sealed_credential_pid",
        "candidate_receipt_sealed_credential_uid",
        "candidate_receipt_sealed_credential_gid",
        "candidate_receipt_sealed_received_monotonic_ns_u64",
    ],
    "candidate_credential_equality_chain": [
        "L14_CANDIDATE_RECEIPT_SEALED_SCM_CREDENTIALS",
        "C17_BOOTSTRAPPED_CANDIDATE_PID_UID_GID",
        "L14_CAPTURE_READY_SCM_CREDENTIALS",
        "L14_CANDIDATE_TRACE_HELLO_SCM_CREDENTIALS",
    ],
    "readback_record_source": (
        "EXACT_768_BYTES_FROM_CANDIDATE_RECEIPT_SEAL_READBACK_HEX"
    ),
    "readback_digest_field": "candidate_receipt_seal_readback_sha256",
    "accepted_wire_source": (
        "EXACT_160_BYTES_FROM_CONTROLLER_RECEIPT_READBACK_ACCEPTED_HEX"
    ),
    "accepted_digest_field": "controller_receipt_readback_accepted_sha256",
    "accepted_sender_authority": "EXACT_LAUNCH_BOUND_CONTROLLER_IDENTITY",
    "candidate_receive_proof": (
        "EXACT_C5_R2_ORDERED_RECV_BEFORE_FD3_CLOSE_AND_PROC_OPEN"
    ),
    "controller_observation_proof": (
        "EXACT_C7_R2_ORDERED_RECV_READBACK_SEND_SEQUENCE"
    ),
    "bootstrap_commit_send_order": ["WORKER", "CANDIDATE"],
    "replay_order": [
        "DECODE_AND_PARSE_EXACT_CANDIDATE_RECEIPT_SEALED_V1",
        "RECOMPUTE_CANDIDATE_RECEIPT_SEALED_SHA256",
        "REPLAY_EXACT_KERNEL_PACKET_OBSERVATION_AND_CANDIDATE_CREDENTIAL",
        "COMPARE_ATTEMPT_GENERATION_COMMIT_AND_RUNTIME_RECEIPT_DIGEST",
        "PARSE_AND_REPLAY_EXACT_RECEIPT_SEAL_READBACK_V2",
        "DECODE_AND_PARSE_EXACT_CONTROLLER_READBACK_ACCEPTED_V1",
        "RECOMPUTE_CONTROLLER_READBACK_ACCEPTED_SHA256",
        "COMPARE_SIGNAL_AND_READBACK_DIGESTS_IN_ACCEPTED_WIRE",
        "REPLAY_EXACT_C7_R2_RECV_READBACK_SEND_ORDER",
        "REPLAY_EXACT_C5_R2_SEND_RECV_CLOSE_PROC_OPEN_ORDER",
        "REQUIRE_ACCEPTED_SENT_BEFORE_CANDIDATE_CONTROL_CLOSE_AND_PROC_OPEN",
        "ALLOW_CANDIDATE_RECEIPT_ADOPTION_AND_PROC_TRANSFER_ONLY_AFTER_BARRIER",
    ],
    "digest_only_signal_or_accepted": "FORBIDDEN",
    "candidate_self_reported_readback": "FORBIDDEN",
    "poll_sleep_peek_retry_or_fallback": "FORBIDDEN",
    "promotion_before_complete_replay": "FORBIDDEN",
}

IMPLEMENTATION_CLAUSE = (
    " Use the exact two-packet C17 candidate-fd3 receipt-readback barrier. "
    "The controller must send worker COMMIT before candidate COMMIT, so the "
    "candidate's COMMIT receipt proves both sends. The candidate must then "
    "adopt, write and seal the "
    "runtime receipt, then send exact zero-rights CandidateReceiptSealedV1. "
    "The controller must authenticate that packet, perform the single exact "
    "C7_R2 ReceiptSealReadbackV2 sequence and send exact zero-rights "
    "ControllerReceiptReadbackAcceptedV1. The candidate must authenticate the "
    "response, close and prove fd3, and only then open proc. L14 must preserve "
    "both wires, the kernel candidate observation, both times and the exact "
    "readback for independent C5/C7 causal replay."
)
NEGATIVE_CLAUSE = (
    " Reject a missing, short, long, noncanonical, rights-bearing, "
    "uncredentialled, changed, reordered, duplicate or retried receipt "
    "barrier packet; a wrong candidate or controller credential, attempt, "
    "generation, COMMIT, receipt, signal or readback digest; readback before "
    "candidate COMMIT or candidate COMMIT before worker COMMIT; "
    "the authenticated signal or acceptance after the first proc open; fd3 "
    "close before the response; poll, sleep, peek, retry, self-report, hidden "
    "channel or compatibility fallback; an old C16/L13 active profile; or "
    "promotion before complete L14 and fixed C5/C7 causal replay."
)
DONE_SUFFIX = (
    " C17 provides a deterministic zero-rights fd3 barrier between candidate "
    "receipt sealing, the controller's single exact C7 readback and the first "
    "candidate proc open. L14 preserves and independently replays both wires, "
    "the kernel observation, the readback and the fixed C5/C7 order before S3 "
    "or technical promotion."
)

SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v86"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v86"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v86.json",
    "docs/contracts/release/v1-roadmap-task-io.v86.json",
    "docs/contracts/release/v1-external-capabilities.v85.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v85.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v86.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v86.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v88.json",
    "docs/contracts/release/v1-roadmap-coverage.v86.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v85.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v86.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v85.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v84.json",
    (
        "docs/plans/2026-08-21-tetra-v1-product-orchestration-v86-"
        "v1-042s-receipt-readback-barrier-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v86.json",
    "docs/contracts/release/v1-authority-manifest.v86.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V85_POINTER,
    "scripts/release/v1_0/product_orchestration_v85.py",
    "scripts/release/v1_0/validate-v1-roadmap-v85.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v85_v1_042s_worker_proc_ready_transfer_"
        "authority_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v86.py",
    "scripts/release/v1_0/validate-v1-roadmap-v86.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v86_v1_042s_receipt_readback_barrier_"
        "successor_test.py"
    ),
    DECISION_PATH,
    C16_PATH,
    C17_PATH,
    L13_PATH,
    L14_PATH,
    PRIOR_SUCCESSOR_PATH,
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v86-transaction.json"


def _load_v85_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v85_for_v86", V85_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V85 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V85 = _load_v85_module()
_BASE = _V85._BASE
_PHASE_PROJECTION = _V85._PHASE_PROJECTION
_PATH_REPLACEMENTS = dict(zip(_V85.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V85._json_bytes(value, canonical=canonical)


def _schema_bytes(value: dict[str, Any]) -> bytes:
    return (json.dumps(value, ensure_ascii=False, indent=2) + "\n").encode("utf-8")


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V85._load(root, relative)


_C16_REFERENCE = _load(ROOT, C16_PATH)
_L13_REFERENCE = _load(ROOT, L13_PATH)
_C16_WORKER_ACTIVATION_PROFILE = copy.deepcopy(
    _C16_REFERENCE["properties"]["worker_activation_profile"]["const"]
)
_C16_PROC_TRANSFER_PROFILE = copy.deepcopy(
    _C16_REFERENCE["properties"]["proc_transfer_profile"]["const"]
)


def _replace_schema_label(value: Any, old: str, new: str) -> Any:
    if isinstance(value, dict):
        for key in tuple(value):
            value[key] = _replace_schema_label(value[key], old, new)
        return value
    if isinstance(value, list):
        for index in range(len(value)):
            value[index] = _replace_schema_label(value[index], old, new)
        return value
    if isinstance(value, str):
        return value.replace(old, new)
    return value


def _sha_property() -> dict[str, Any]:
    return {"$ref": "roadmap-execution-kernel#/$defs/Sha256"}


def _u64_property() -> dict[str, Any]:
    return {"$ref": "roadmap-execution-kernel#/$defs/SemanticU64"}


def _credential_property(*, minimum: int) -> dict[str, Any]:
    return {"type": "integer", "minimum": minimum, "maximum": 4294967295}


def render_contract_sources(root: Path) -> dict[str, bytes]:
    c16_path = root / C16_PATH
    l13_path = root / L13_PATH
    if hashlib.sha256(c16_path.read_bytes()).hexdigest() != C16_SHA256:
        raise ValidationFailure("immutable C16 predecessor drifted")
    if hashlib.sha256(l13_path.read_bytes()).hexdigest() != L13_SHA256:
        raise ValidationFailure("immutable L13 predecessor drifted")
    c16 = _load(root, C16_PATH)
    l13 = _load(root, L13_PATH)
    c16_properties = c16["properties"]
    terminal_v1 = c16_properties["terminal_channel_profile"]["const"]
    lifecycle_v1 = c16_properties["lifecycle_order"]["const"]
    closure_v1 = c16_properties["closure_profile"]["const"]
    readback_v2 = c16_properties["receipt_seal_readback_record_profile"][
        "const"
    ]
    table_v1 = c16_properties["bootstrap_capability_table"]["const"]
    if (
        c16.get("$id")
        != "https://tetra.invalid/schema/v1/control-seal-capture-contract.v16"
        or c16_properties.get("schema", {}).get("const")
        != "tetra.v1.control-seal-capture-contract.v16"
        or "receipt_readback_barrier_profile" in c16_properties
        or len(terminal_v1.get("callsite_rows", [])) != 17
        or any(
            row["message"]
            in {
                "CandidateReceiptSealedV1",
                "ControllerReceiptReadbackAcceptedV1",
            }
            for row in terminal_v1["callsite_rows"]
        )
        or terminal_v1.get("controller_callsite_rows", [])[7:9]
        != [
            "WORKER_FD3_SEND_COMMIT",
            "WORKER_FD3_RECV_WORKER_PROC_READY",
        ]
        or lifecycle_v1[10:14]
        != [
            "CANDIDATE_CONTROL_FD3_CLOSED_PROVED",
            "CANDIDATE_RECEIPT_SINK_ADOPTED",
            "CANDIDATE_RECEIPT_SEALED_READBACK",
            "PROC_VIEWS_OPENED",
        ]
        or closure_v1.get("candidate_control_fd_closed_before_receipt_use")
        is not True
        or "candidate_control_fd_closed_before_proc_open" in closure_v1
        or readback_v2.get("observation_boundary")
        != "AFTER_BOTH_COMMIT_SENDS_BEFORE_FIRST_CANDIDATE_PROC_OPEN"
        or table_v1[0].get("close_boundary")
        != "MOVE_TO_PRIVATE_199_AFTER_FD3_CLOSE_BEFORE_RECEIPT_WRITE"
        or l13.get("$id")
        != (
            "https://tetra.invalid/schema/v1/"
            "control-seal-evidence-launch-receipt.v13"
        )
        or l13["properties"].get(
            "candidate_control_channel_closed_before_receipt_use"
        )
        != {"const": True}
        or "receipt_readback_barrier_replay_profile" in l13["properties"]
    ):
        raise ValidationFailure("C16/L13 receipt-readback boundary drifted")

    c17 = copy.deepcopy(c16)
    properties = c17["properties"]
    c17["$id"] = (
        "https://tetra.invalid/schema/v1/control-seal-capture-contract.v17"
    )
    c17["title"] = (
        "Tetra v1 trace-isolated control-seal capture contract v17 with "
        "a deterministic receipt-readback barrier"
    )
    properties["schema"] = {
        "const": "tetra.v1.control-seal-capture-contract.v17"
    }
    properties["receipt_readback_barrier_profile"] = {
        "const": copy.deepcopy(RECEIPT_READBACK_BARRIER_PROFILE_V1)
    }
    required = c17["required"]
    required.insert(
        required.index("receipt_seal_readback_callsite_binding_profile") + 1,
        "receipt_readback_barrier_profile",
    )

    readback = properties["receipt_seal_readback_record_profile"]["const"]
    readback["observation_boundary"] = (
        "AFTER_AUTHENTICATED_CANDIDATE_RECEIPT_SEALED_V1_"
        "BEFORE_ACCEPT_RESPONSE_AND_FIRST_CANDIDATE_PROC_OPEN"
    )
    readback["wire_change"] = (
        "READBACK_RECORD_UNCHANGED_TWO_ZERO_RIGHTS_FD3_BARRIER_PACKETS_ADDED"
    )
    table = properties["bootstrap_capability_table"]["const"]
    table[0]["close_boundary"] = (
        "MOVE_TO_PRIVATE_199_AFTER_BOTH_COMMITS_KEEP_FD3_FOR_READBACK_BARRIER"
    )
    table[1]["close_boundary"] = (
        "MOVE_TO_SOURCE_200_AFTER_READBACK_ACCEPTED_AND_FD3_CLOSE_BEFORE_PROC_OPEN"
    )

    terminal = properties["terminal_channel_profile"]["const"]
    terminal["name"] = "ControlSealTerminalChannelProfileV2"
    old_rows = terminal["callsite_rows"]
    for row in old_rows:
        if row["ordinal"] >= 5:
            row["ordinal"] += 2
    old_rows[5:5] = [
        {
            "ordinal": 5,
            "actor": "CANDIDATE",
            "operation": "SENDMSG",
            "fd": 3,
            "message": "CandidateReceiptSealedV1",
            "rights_count": 0,
            "ancillary": "NONE",
        },
        {
            "ordinal": 6,
            "actor": "CANDIDATE",
            "operation": "RECVMSG",
            "fd": 3,
            "message": "ControllerReceiptReadbackAcceptedV1",
            "rights_count": 0,
            "ancillary": "KERNEL_UCRED_ONLY",
        },
    ]
    controller_rows = terminal["controller_callsite_rows"]
    controller_rows[6:8] = [
        "WORKER_FD3_SEND_COMMIT",
        "CANDIDATE_FD3_SEND_COMMIT",
    ]
    controller_rows[8:8] = [
        "CANDIDATE_FD3_RECV_RECEIPT_SEALED",
        "CANDIDATE_FD3_SEND_RECEIPT_READBACK_ACCEPTED",
    ]
    terminal["message_order"] = [
        "WORKLOAD_WITHOUT_SENSITIVE_EVIDENCE_AUTHORITY",
        "CANDIDATE_CAPTURE_READY",
        "CONTROLLER_READY_ACCEPTED",
        "CANDIDATE_PREPARE",
        "WORKER_PREPARE",
        "CANDIDATE_PREPARE_ACK",
        "WORKER_PREPARE_ACK",
        "WORKER_COMMIT",
        "CANDIDATE_COMMIT",
        "CANDIDATE_RECEIPT_SINK_FD_ADOPTED",
        "CANDIDATE_RECEIPT_WRITTEN_AND_SEALED",
        "CANDIDATE_RECEIPT_SEALED_SIGNAL_AUTHENTICATED",
        "CONTROLLER_RECEIPT_SEAL_READBACK",
        "CONTROLLER_RECEIPT_READBACK_ACCEPTED",
        "CANDIDATE_FD3_CLOSE_PROOF",
        "CANDIDATE_PROC_TRANSFER",
        "CANDIDATE_PROC_SOURCE_CLOSE",
        "WORKER_ADOPTION_ACK_V2",
        "DIRECT_CHANNEL_EOF_AND_CLOSE",
        "WORKER_PROC_READY",
        "WORKER_READY_AND_CANDIDATE_WSTOPPED_JOIN_SATISFIED",
        "WORKER_ACTIVATION",
    ]

    properties["lifecycle_order"]["const"] = [
        "PROTECTED_EXEC",
        "BOTH_TRACE_RECEIPTS_VERIFIED",
        "WORKLOAD_EXECUTED_WITHOUT_SENSITIVE_EVIDENCE_AUTHORITY",
        "TERMINAL_EXTENTS_SEALED_REHASHED",
        "CAPTURE_READY_SENT",
        "CAPTURE_READY_ACCEPTED",
        "BOOTSTRAP_OBJECTS_CREATED",
        "BOOTSTRAP_CAPABILITY_ENVELOPE_FROZEN",
        "BOOTSTRAP_CAPABILITIES_PREPARED",
        "BOOTSTRAP_CAPABILITIES_COMMITTED",
        "CANDIDATE_RECEIPT_SINK_FD_ADOPTED",
        "CANDIDATE_RUNTIME_RECEIPT_WRITTEN_AND_SEALED",
        "CANDIDATE_RECEIPT_SEALED_V1_AUTHENTICATED",
        "CONTROLLER_RECEIPT_SEAL_READBACK_V2_COMPLETED",
        "CONTROLLER_RECEIPT_READBACK_ACCEPTED",
        "CANDIDATE_RECEIPT_SINK_ADOPTION_V2_COMPLETED",
        "CANDIDATE_CONTROL_FD3_CLOSED_PROVED",
        "PROC_VIEWS_OPENED",
        "PROC_FD_TRANSFER_SENT",
        "CANDIDATE_PROC_SOURCE_FDS_200_206_CLOSED_EBADF_PROVED",
        "CANDIDATE_PROC_SOURCE_CLOSE_V1_SENT",
        "WORKER_PROC_FDS_ADOPTED",
        "WORKER_PROC_ADOPTION_ACK_V2_RECEIVED",
        "CANDIDATE_DIRECT_FD196_CLOSED",
        "WORKER_DIRECT_EOF_OBSERVED_FD199_CLOSED",
        "WORKER_PROC_READY_AUTHENTICATED",
        "CANDIDATE_WSTOPPED_AND_WORKER_READY_JOINED",
        "WORKER_ACTIVATED_AFTER_JOIN",
        "SNAPSHOT_CAPTURED",
        "WORKER_PROC_FDS_CLOSED",
        "OLD_MM_REVOCATION_REPLAYED",
        "RAW_EVIDENCE_SEALED",
        "DOMAIN_VERDICT_EMITTED",
    ]
    closure = properties["closure_profile"]["const"]
    del closure["candidate_control_fd_closed_before_receipt_use"]
    closure["candidate_control_fd_closed_before_proc_open"] = True
    digests = properties["digest_preimage_profiles"]["const"]
    digests["receipt_readback_barrier"] = {
        "candidate_signal_domain": CANDIDATE_RECEIPT_SEALED_DOMAIN,
        "candidate_signal_preimage": (
            "DOMAIN||EXACT_CANDIDATE_RECEIPT_SEALED_V1_160"
        ),
        "accepted_domain": CONTROLLER_READBACK_ACCEPTED_DOMAIN,
        "accepted_preimage": (
            "DOMAIN||EXACT_CONTROLLER_RECEIPT_READBACK_ACCEPTED_V1_160"
        ),
    }
    adopted = digests["bootstrap_adopted_subset"]
    adopted["adoption_completion"] = (
        "AFTER_AUTHENTICATED_CONTROLLER_RECEIPT_READBACK_ACCEPTED_V1"
    )
    adopted["adoption_proof_source"] = (
        "EXACT_C5_R2_CONTROL_FLOW_PLUS_EXACT_C7_R2_READBACK_AND_"
        "CONTROL_SEAL_RECEIPT_READBACK_BARRIER_V1"
    )

    l14 = _replace_schema_label(copy.deepcopy(l13), "L13", "L14")
    l14["$id"] = (
        "https://tetra.invalid/schema/v1/"
        "control-seal-evidence-launch-receipt.v14"
    )
    l14["title"] = (
        "Tetra v1 control-seal evidence launch receipt v14 with exact "
        "receipt-readback barrier replay"
    )
    l14_properties = l14["properties"]
    l14_properties["schema"] = {
        "const": "tetra.v1.control-seal-evidence-launch-receipt.v14"
    }
    del l14_properties["candidate_control_channel_closed_before_receipt_use"]
    l14_properties["candidate_control_channel_closed_before_proc_open"] = {
        "const": True
    }
    evidence_properties: dict[str, dict[str, Any]] = {
        "candidate_receipt_sealed_hex": {
            "type": "string",
            "pattern": "^[0-9a-f]{320}$",
        },
        "candidate_receipt_sealed_sha256": _sha_property(),
        "candidate_receipt_sealed_payload_bytes": {"const": 160},
        "candidate_receipt_sealed_rights_count": {"const": 0},
        "candidate_receipt_sealed_credentials_cmsg_count": {"const": 1},
        "candidate_receipt_sealed_receive_flags": {"const": "MSG_CMSG_CLOEXEC"},
        "candidate_receipt_sealed_message_flags": {"const": 0},
        "candidate_receipt_sealed_credential_pid": _credential_property(
            minimum=1
        ),
        "candidate_receipt_sealed_credential_uid": _credential_property(
            minimum=0
        ),
        "candidate_receipt_sealed_credential_gid": _credential_property(
            minimum=0
        ),
        "candidate_receipt_sealed_received_monotonic_ns_u64": _u64_property(),
        "controller_receipt_readback_accepted_hex": {
            "type": "string",
            "pattern": "^[0-9a-f]{320}$",
        },
        "controller_receipt_readback_accepted_sha256": _sha_property(),
        "controller_receipt_readback_accepted_sent_monotonic_ns_u64": (
            _u64_property()
        ),
        "receipt_readback_barrier_replay_profile": {
            "const": copy.deepcopy(RECEIPT_READBACK_BARRIER_REPLAY_PROFILE_V1)
        },
    }
    l14_properties.update(evidence_properties)
    packet_order = l14_properties["bootstrap_capability_packet_order"]["const"]
    packet_order[-2:] = ["WORKER_COMMIT", "CANDIDATE_COMMIT"]
    l14_required = l14["required"]
    old_close_index = l14_required.index(
        "candidate_control_channel_closed_before_receipt_use"
    )
    l14_required[old_close_index] = (
        "candidate_control_channel_closed_before_proc_open"
    )
    insert_at = l14_required.index("candidate_receipt_seal_readback_hex") + 1
    l14_required[insert_at:insert_at] = [
        *RECEIPT_READBACK_BARRIER_EVIDENCE_FIELDS,
        "receipt_readback_barrier_replay_profile",
    ]
    reservation = l14_properties["bootstrap_reservation_replay_profile"]["const"]
    reservation.update(
        {
            "name": "ControlSealBootstrapReservationReplayV5",
            "abi": 5,
            "post_commit_boundary": (
                "AFTER_AUTHENTICATED_CONTROLLER_RECEIPT_READBACK_ACCEPTED_V1"
            ),
            "post_commit_proof_source": (
                "EXACT_C5_R2_AND_C7_R2_CONTROL_FLOW_PLUS_EXACT_C17_"
                "RECEIPT_READBACK_BARRIER_V1"
            ),
            "receipt_readback_boundary": (
                "AFTER_AUTHENTICATED_CANDIDATE_RECEIPT_SEALED_V1_"
                "BEFORE_ACCEPT_RESPONSE_AND_FIRST_CANDIDATE_PROC_OPEN"
            ),
            "receipt_readback_barrier_profile": (
                "ControlSealReceiptReadbackBarrierV1"
            ),
            "receipt_readback_barrier_replay_profile": (
                "ControlSealReceiptReadbackBarrierReplayV1"
            ),
            "candidate_receipt_sealed_wire_field": (
                "candidate_receipt_sealed_hex"
            ),
            "controller_readback_accepted_wire_field": (
                "controller_receipt_readback_accepted_hex"
            ),
            "causal_order": [
                "PRE_PREPARE_FD199_EBADF",
                "CANDIDATE_PREPARE_ACK",
                "WORKER_PREPARE_ACK",
                "WORKER_COMMIT",
                "CANDIDATE_COMMIT",
                "PRE_DUP3_FD199_EBADF",
                "DUP3_198_TO_199_O_CLOEXEC",
                "CLOSE_198",
                "RUNTIME_RECEIPT_WRITE_AND_SEAL",
                "CANDIDATE_RECEIPT_SEALED_V1_AUTHENTICATED",
                "CONTROLLER_RO_RECEIPT_SEAL_READBACK_V2",
                "CONTROLLER_RECEIPT_READBACK_ACCEPTED_V1",
                "CANDIDATE_RECEIPT_SINK_ADOPTION_V2_DIGEST",
                "CANDIDATE_CONTROL_FD3_CLOSE_EBADF_PROOF",
                "FIRST_CANDIDATE_PROC_OPEN",
            ],
            "wire_change": "TWO_ZERO_RIGHTS_FD3_BARRIER_PACKETS_ONLY",
        }
    )
    l14_properties["lifecycle_order"] = {
        "const": copy.deepcopy(properties["lifecycle_order"]["const"][:26])
    }
    return {
        C17_PATH: _schema_bytes(c17),
        L14_PATH: _schema_bytes(l14),
    }


def write_contract_sources(root: Path) -> dict[str, Any]:
    outputs = render_contract_sources(root)
    written: list[str] = []
    for path, payload in outputs.items():
        target = root / path
        if target.exists():
            if target.read_bytes() != payload:
                raise ValidationFailure(
                    f"refuse to overwrite drifted contract source: {path}"
                )
            continue
        target.parent.mkdir(parents=True, exist_ok=True)
        with target.open("xb") as stream:
            stream.write(payload)
        written.append(path)
    return {"mode": "write-contracts", "status": "current", "written": written}


def validate_capture_contract_v17(
    root: Path, c17: dict[str, Any] | None = None
) -> None:
    expected = json.loads(render_contract_sources(root)[C17_PATH])
    actual = _load(root, C17_PATH) if c17 is None else c17
    if actual != expected:
        raise ValidationFailure("C17 differs from its exact immutable successor")
    properties = actual["properties"]
    barrier = properties["receipt_readback_barrier_profile"]["const"]
    terminal = properties["terminal_channel_profile"]["const"]
    lifecycle = properties["lifecycle_order"]["const"]
    closure = properties["closure_profile"]["const"]
    barrier_rows = terminal["callsite_rows"][5:7]
    if (
        actual.get("$id")
        != "https://tetra.invalid/schema/v1/control-seal-capture-contract.v17"
        or properties.get("schema", {}).get("const")
        != "tetra.v1.control-seal-capture-contract.v17"
        or barrier != RECEIPT_READBACK_BARRIER_PROFILE_V1
        or properties["proc_transfer_profile"]["const"]
        != _C16_PROC_TRANSFER_PROFILE
        or properties["worker_activation_profile"]["const"]
        != _C16_WORKER_ACTIVATION_PROFILE
        or len(terminal["callsite_rows"]) != 19
        or [row["message"] for row in barrier_rows]
        != ["CandidateReceiptSealedV1", "ControllerReceiptReadbackAcceptedV1"]
        or [row["rights_count"] for row in barrier_rows] != [0, 0]
        or terminal["controller_callsite_rows"][8:10]
        != [
            "CANDIDATE_FD3_RECV_RECEIPT_SEALED",
            "CANDIDATE_FD3_SEND_RECEIPT_READBACK_ACCEPTED",
        ]
        or terminal["controller_callsite_rows"][6:8]
        != ["WORKER_FD3_SEND_COMMIT", "CANDIDATE_FD3_SEND_COMMIT"]
        or lifecycle.index("CONTROLLER_RECEIPT_READBACK_ACCEPTED")
        >= lifecycle.index("CANDIDATE_CONTROL_FD3_CLOSED_PROVED")
        or lifecycle.index("CANDIDATE_CONTROL_FD3_CLOSED_PROVED")
        >= lifecycle.index("PROC_VIEWS_OPENED")
        or closure.get("candidate_control_fd_closed_before_proc_open") is not True
        or "candidate_control_fd_closed_before_receipt_use" in closure
    ):
        raise ValidationFailure("C17 receipt-readback barrier authority drifted")


def validate_launch_receipt_v14(
    root: Path, l14: dict[str, Any] | None = None
) -> None:
    expected = json.loads(render_contract_sources(root)[L14_PATH])
    actual = _load(root, L14_PATH) if l14 is None else l14
    if actual != expected:
        raise ValidationFailure("L14 differs from its exact immutable successor")
    properties = actual["properties"]
    replay = properties["receipt_readback_barrier_replay_profile"]["const"]
    lifecycle = properties["lifecycle_order"]["const"]
    if (
        actual.get("$id")
        != (
            "https://tetra.invalid/schema/v1/"
            "control-seal-evidence-launch-receipt.v14"
        )
        or properties.get("schema", {}).get("const")
        != "tetra.v1.control-seal-evidence-launch-receipt.v14"
        or replay != RECEIPT_READBACK_BARRIER_REPLAY_PROFILE_V1
        or properties["bootstrap_capability_packet_order"]["const"][-2:]
        != ["WORKER_COMMIT", "CANDIDATE_COMMIT"]
        or any(field not in properties for field in RECEIPT_READBACK_BARRIER_EVIDENCE_FIELDS)
        or any(field not in actual["required"] for field in RECEIPT_READBACK_BARRIER_EVIDENCE_FIELDS)
        or properties.get("candidate_control_channel_closed_before_proc_open")
        != {"const": True}
        or "candidate_control_channel_closed_before_receipt_use" in properties
        or lifecycle.index("CONTROLLER_RECEIPT_READBACK_ACCEPTED")
        >= lifecycle.index("CANDIDATE_CONTROL_FD3_CLOSED_PROVED")
        or lifecycle.index("CANDIDATE_CONTROL_FD3_CLOSED_PROVED")
        >= lifecycle.index("PROC_VIEWS_OPENED")
    ):
        raise ValidationFailure("L14 receipt-readback replay authority drifted")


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
        ("product-orchestration-v85", "product-orchestration-v86"),
        ("tetra.v1.roadmap.task-graph.v85", "tetra.v1.roadmap.task-graph.v86"),
        ("tetra.v1.roadmap.task-io.v85", "tetra.v1.roadmap.task-io.v86"),
        ("tetra.v1.external-capabilities.v84", "tetra.v1.external-capabilities.v85"),
        (
            "tetra.v1.roadmap.evidence-contracts.v84",
            "tetra.v1.roadmap.evidence-contracts.v85",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v85",
            "tetra.v1.roadmap.proof-registry.v86",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v85",
            "tetra.v1.roadmap.proof-case-manifest.v86",
        ),
        ("tetra.v1.roadmap.proof-cases.v85", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v87", "tetra.v1.invalidation-graph.v88"),
        ("tetra.v1.roadmap.coverage.v85", "tetra.v1.roadmap.coverage.v86"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v84",
            "tetra.v1.roadmap.local-output-contract-catalog.v85",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v85",
            "tetra.v1.roadmap-authority-registry.v86",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v84",
            "tetra.v1.roadmap.output-content-registry.v85",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v83",
            "tetra.v1.roadmap.generation-closure.v84",
        ),
        ("tetra.v1.authority-manifest.v85", "tetra.v1.authority-manifest.v86"),
    ):
        value = value.replace(old, new)
    return value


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
    return _V85._authority_read_path(locator)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    return _V85._descendants(nodes, edges, order, source)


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


def _repair_receipt_readback_barrier_authority(
    generation: dict[str, Any]
) -> None:
    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    files = detail["files"]
    anchor = "E:" + PRIOR_SUCCESSOR_PATH
    markers = ["E:" + C17_PATH, "E:" + L14_PATH, "E:" + SUCCESSOR_PATH]
    if files.count(anchor) != 1 or any(marker in files for marker in markers):
        raise ValidationFailure("V85 receipt-readback barrier boundary drifted")
    insert_at = files.index(anchor) + 1
    files[insert_at:insert_at] = markers

    implementation = detail["implement"][2]
    old_forbidden = detail["forbidden"]
    old_done = detail["done"]
    if (
        IMPLEMENTATION_CLAUSE in implementation
        or NEGATIVE_CLAUSE in old_forbidden
        or DONE_SUFFIX in old_done
        or implementation.count("C16->L13->S3->X3->Y2->V3") != 1
        or "C17" in implementation
        or "L14" in implementation
    ):
        raise ValidationFailure("V85 receipt-readback task text drifted")
    detail["implement"][2] = (
        implementation.replace("C16", "C17").replace("L13", "L14")
        + IMPLEMENTATION_CLAUSE
    )
    detail["forbidden"] = (
        old_forbidden.replace("C16", "C17").replace("L13", "L14")
        + NEGATIVE_CLAUSE
    )
    detail["done"] = (
        old_done.replace("C16", "C17").replace("L13", "L14")
        + DONE_SUFFIX
    )

    task = _io_task(generation["task_io"], TASK_ID)
    for locator in (C17_PATH, L14_PATH, SUCCESSOR_PATH):
        if any(row["locator"] == locator for row in task["paths"]):
            raise ValidationFailure(f"V85 already binds V86 input {locator}")
        task["paths"].append(_authority_read_path(locator))
    task["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))
    if not task["negative_tests"] or task["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V85 task negative contract drifted")
    task["negative_tests"][0] = detail["forbidden"]
    if not task["evidence_requirements"] or task["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V85 task evidence contract drifted")
    task["evidence_requirements"][-1] = detail["done"]

    _V85._V84._V83._regenerate_input_family(generation)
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
        raise ValidationFailure("V85 proof negative contract drifted")
    first_rule["summary"] = detail["forbidden"]
    first_rule["provenance_text_sha256"] = hashlib.sha256(
        detail["forbidden"].encode("utf-8")
    ).hexdigest()

    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if evidence["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V85 evidence negative contract drifted")
    evidence["negative_tests"][0] = detail["forbidden"]
    if evidence["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V85 evidence aggregate requirement drifted")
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
        "generation": "product-orchestration-v86",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V85.load_generation(root)
    _V85.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v86"
    schema_updates = {
        "task_graph": "tetra.v1.roadmap.task-graph.v86",
        "task_io": "tetra.v1.roadmap.task-io.v86",
        "capabilities": "tetra.v1.external-capabilities.v85",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v85",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v86",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v86",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v85"
        ),
    }
    for key, schema in schema_updates.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v86"}
        )
    _repair_receipt_readback_barrier_authority(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V86 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v88",
        "generation": "product-orchestration-v86",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": (
                "CONTROL_SEAL_RECEIPT_READBACK_BARRIER_SUCCESSOR_V1"
            ),
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_042S_RECEIPT_READBACK_HAS_NO_CAUSAL_BARRIER",
            "observed_failure_codes": [
                "V1_042S_C16_CANDIDATE_CLOSES_FD3_BEFORE_RECEIPT_USE",
                "V1_042S_C16_CANDIDATE_COMMIT_PRECEDES_WORKER_COMMIT",
                "V1_042S_C16_CONTROLLER_HAS_NO_RECEIPT_READY_SIGNAL",
                "V1_042S_C16_SINGLE_READBACK_CANNOT_POLL_OR_RETRY",
                "V1_042S_C16_FIRST_PROC_OPEN_HAS_NO_CONTROLLER_ACK_BARRIER",
            ],
            "mismatched_task_ids": [TASK_ID],
            "decision_successor_path": SUCCESSOR_PATH,
            "repaired_authority_locators": list(OUTPUT_ORDER),
            "repaired_contract_fields": [
                "control_seal_capture_contract_v17",
                "control_seal_launch_receipt_v14",
                "candidate_receipt_sealed_v1",
                "controller_receipt_readback_accepted_v1",
                "control_seal_bootstrap_commit_send_order",
                "control_seal_receipt_readback_barrier_v1",
                "control_seal_receipt_readback_barrier_replay_v1",
                "control_seal_proof_input_closure",
            ],
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable_outside_invalidation": True,
            "prior_product_evidence_reusable": False,
            "invalidated_phase_ids": invalidated,
            "invalidated_phase_count": len(invalidated),
        },
    }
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
    generation["transition_policy"] = transition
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
        raise ValidationFailure("WK-EXE-02 V86 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        command = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(
                f"{task['task_id']} V86 mutation authority is stale"
            )
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V86 product runner owner path drifted"
            )


def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V86 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V86 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V86 {key} digest closure drifted")

    predecessor = _V85.load_generation(root)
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
        raise ValidationFailure("V86 V1-042S selector delta is not exact")
    expected_delta = (
        input_delta * len(current_families["U02-INPUT"]["operator_bindings"])
    )
    if expected_delta != 9:
        raise ValidationFailure("V86 V1-042S proof-case delta is not nine")
    for task_id, manifest in current_manifests.items():
        expected = len(old_manifests[task_id]["cases"])
        if task_id == TASK_ID:
            expected += expected_delta
        if len(manifest["cases"]) != expected:
            raise ValidationFailure(f"V86 {task_id} proof-case cardinality drifted")
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"] + expected_delta
    ):
        raise ValidationFailure("V86 global proof-case cardinality drifted")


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
        or scoped.get("generation") != "product-orchestration-v86"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V86 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V86 proof input binding drifted: {locator}")
    command = next(
        row
        for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_index = command["argv"].index("--proof-cases") + 1
    if command["argv"][proof_index] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V86 V1-023I command lost scoped registry")


def _validate_successor_contract(
    root: Path, generation: dict[str, Any]
) -> None:
    validate_capture_contract_v17(root)
    validate_launch_receipt_v14(root)
    for locator in (C17_PATH, L14_PATH, SUCCESSOR_PATH):
        graph_ids = {
            task["id"]
            for task in generation["task_graph"]["tasks"]
            if "E:" + locator in task["authored_task_detail"]["files"]
        }
        io_ids = {
            task["task_id"]
            for task in generation["task_io"]["tasks"]
            if any(row["locator"] == locator for row in task["paths"])
        }
        if graph_ids != {TASK_ID} or io_ids != {TASK_ID}:
            raise ValidationFailure(
                f"V86 successor input task set is not exact: {locator}"
            )

    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    if (
        "E:" + PRIOR_SUCCESSOR_PATH not in detail["files"]
        or "E:" + C17_PATH not in detail["files"]
        or "E:" + L14_PATH not in detail["files"]
        or "E:" + SUCCESSOR_PATH not in detail["files"]
        or IMPLEMENTATION_CLAUSE not in detail["implement"][2]
        or NEGATIVE_CLAUSE not in detail["forbidden"]
        or DONE_SUFFIX not in detail["done"]
        or ACTIVE_CHAIN not in detail["implement"][2]
        or "C16->L13->S3->X3->Y2->V3" in detail["implement"][2]
    ):
        raise ValidationFailure("V86 V1-042S barrier authority drifted")
    task = _io_task(generation["task_io"], TASK_ID)
    paths = {row["locator"]: row for row in task["paths"]}
    for locator in (C17_PATH, L14_PATH, SUCCESSOR_PATH):
        if paths.get(locator) != _authority_read_path(locator):
            raise ValidationFailure(f"V86 task successor input drifted: {locator}")
    if task["negative_tests"][0] != detail["forbidden"]:
        raise ValidationFailure("V86 task negative contract drifted")
    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    read_inputs = sorted(
        [row["locator"] for row in task["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    if any(row["input_locator_ids"] != read_inputs for row in proof["done_claims"]):
        raise ValidationFailure("V86 proof input closure drifted")
    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if (
        evidence["negative_tests"][0] != detail["forbidden"]
        or task["evidence_requirements"][-1] != detail["done"]
        or evidence["evidence_requirements"][-1] != detail["done"]
    ):
        raise ValidationFailure("V86 proof/evidence text projection drifted")


def _validate_invalidation(generation: dict[str, Any]) -> None:
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v88"
        or invalidation.get("generation") != "product-orchestration-v86"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "CONTROL_SEAL_RECEIPT_READBACK_BARRIER_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_042S_RECEIPT_READBACK_HAS_NO_CAUSAL_BARRIER"
        or successor.get("observed_failure_codes")
        != [
            "V1_042S_C16_CANDIDATE_CLOSES_FD3_BEFORE_RECEIPT_USE",
            "V1_042S_C16_CANDIDATE_COMMIT_PRECEDES_WORKER_COMMIT",
            "V1_042S_C16_CONTROLLER_HAS_NO_RECEIPT_READY_SIGNAL",
            "V1_042S_C16_SINGLE_READBACK_CANNOT_POLL_OR_RETRY",
            "V1_042S_C16_FIRST_PROC_OPEN_HAS_NO_CONTROLLER_ACK_BARRIER",
        ]
        or successor.get("mismatched_task_ids") != [TASK_ID]
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("repaired_authority_locators") != list(OUTPUT_ORDER)
        or successor.get("repaired_contract_fields")
        != [
            "control_seal_capture_contract_v17",
            "control_seal_launch_receipt_v14",
            "candidate_receipt_sealed_v1",
            "controller_receipt_readback_accepted_v1",
            "control_seal_bootstrap_commit_send_order",
            "control_seal_receipt_readback_barrier_v1",
            "control_seal_receipt_readback_barrier_replay_v1",
            "control_seal_proof_input_closure",
        ]
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable_outside_invalidation")
        is not True
        or successor.get("prior_product_evidence_reusable") is not False
    ):
        raise ValidationFailure("V86 successor invalidation closure mismatch")
    for retained in (
        "V1-023I#implementation",
        "V1-032R#implementation",
        "V1-040#implementation",
        "V1-041#implementation",
        "V1-042#implementation",
        "V1-076A#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V86 invalidated retained phase {retained}")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if (
        hashlib.sha256((root / V85_POINTER).read_bytes()).hexdigest()
        != V85_POINTER_SHA256
    ):
        raise ValidationFailure("immutable Product V85 predecessor drift")
    if generation.get("generation") != "product-orchestration-v86":
        raise ValidationFailure("V86 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v86",
        "task_io": "tetra.v1.roadmap.task-io.v86",
        "capabilities": "tetra.v1.external-capabilities.v85",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v85",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v86",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v86",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v85"
        ),
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V86 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v86":
            raise ValidationFailure(f"V86 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old
        for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V85 authority locator remains: " + ", ".join(stale)
        )
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    _validate_successor_contract(root, generation)
    _validate_invalidation(generation)
    expected = _build_generation(root)
    if generation != expected:
        raise ValidationFailure("V86 generation differs from the exact successor")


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
        "# Tetra v1 Product Orchestration V86 receipt-readback barrier repair\n\n"
        "V86 preserves immutable V85 and completed work outside the V1-042S "
        "descendant closure. C17 adds one exact candidate signal and one exact "
        "controller acceptance packet around the unchanged C7 readback. L14 "
        "preserves both wires and their kernel observation for independent "
        "causal replay before fd3 close or the first candidate proc open.\n"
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
            "schema": "tetra.v1.roadmap-authority-registry.v86",
            "generation": "product-orchestration-v86",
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
            "schema": "tetra.v1.roadmap.output-content-registry.v85",
            "generation": "product-orchestration-v86",
            "rows": output_rows,
            "row_count": len(output_rows),
        }
    )
    values[OUTPUT_ORDER[12]] = _appendix().encode("utf-8")
    values[SCOPED_PROOF_CASES_PATH] = _json_bytes(
        generation["scoped_proof_cases"]
    )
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
            "schema": "tetra.v1.roadmap.generation-closure.v84",
            "generation": "product-orchestration-v86",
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
        b"tetra-product-orchestration-v86\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes(
        {
            "schema": "tetra.v1.authority-manifest.v86",
            "manifest_version": 86,
            "generation": "product-orchestration-v86",
            "active": True,
            "predecessor": {
                "path": V85_POINTER,
                "sha256": V85_POINTER_SHA256,
                "state": "IMMUTABLE_REPLAY_INPUT",
            },
            "native_authority": generation["native_authority"],
            "content_rows": content_rows,
            "content_row_count": len(content_rows),
            "source_rows": source_rows,
            "source_row_count": len(source_rows),
            "generation_sha256": generation_digest,
            "pointer_publish_policy": "ACTIVE_MANIFEST_REPLACED_LAST",
            "transition_policy": generation["transition_policy"],
            "promotion_policy": generation["promotion_policy"],
        },
        canonical=True,
    )
    return {path: values[path] for path in OUTPUT_ORDER}


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER:
        raise ValidationFailure("partial or reordered V86 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V86 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V86 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V86 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V85._matches_output(path, expected)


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
                "authoritative V86 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V86 transaction requires manual audit")
    stage = Path(
        tempfile.mkdtemp(prefix=".product-orchestration-v86-stage-", dir=root)
    )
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
                "published V86 member differs: " + ", ".join(stale)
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
            "Product Orchestration V86 receipt-readback barrier successor "
            "renderer"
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
        print(f"product-orchestration-v86: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
