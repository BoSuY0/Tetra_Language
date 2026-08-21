#!/usr/bin/env python3
"""Publish V77 with replayable V1-042S bootstrap resources."""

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
    """The V77 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V76_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v76.py"
V76_POINTER = "docs/contracts/release/v1-authority-manifest.v76.json"
V76_POINTER_SHA256 = (
    "bc6b524bcd8d1d572bfa36c01dadb6ea3f1a758850480401d6cd0791e7f736d5"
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
    "control_seal_bootstrap_reservation_successor_v1.md"
)
SUCCESSOR_PATH = (
    "docs/architecture/"
    "control_seal_bootstrap_resource_materialization_successor_v1.md"
)
C10_PATH = "docs/contracts/release/control-seal-capture-contract.v10.schema.json"
C10_SHA256 = "d22d711e8c3004272bd887cdb9b58fdd5e929a53d24abbe35eff5cacea5fe695"
C11_PATH = "docs/contracts/release/control-seal-capture-contract.v11.schema.json"
L6_PATH = (
    "docs/contracts/release/control-seal-evidence-launch-receipt.v6.schema.json"
)
L6_SHA256 = "87bfec96ed87f02cc3a61e04dbbdbfe7f8fcf6a281ee3ac1435957948d3e1f74"
L7_PATH = (
    "docs/contracts/release/control-seal-evidence-launch-receipt.v7.schema.json"
)

OLD_CHAIN = "C10->L6->S3->X3->Y2->V3"
ACTIVE_CHAIN = "C11->L7->S3->X3->Y2->V3"
L7_RESOURCE_FIELDS = (
    "bootstrap_capability_envelope_hex",
    "bootstrap_resource_receipt_hex",
    "bootstrap_resource_receipt_sha256",
    "bootstrap_resource_replay_profile",
)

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
    "tetra-control-seal-capture-v11",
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
    "tetra-control-seal-verify-v11",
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

SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v77"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v77"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v77.json",
    "docs/contracts/release/v1-roadmap-task-io.v77.json",
    "docs/contracts/release/v1-external-capabilities.v76.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v76.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v77.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v77.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v79.json",
    "docs/contracts/release/v1-roadmap-coverage.v77.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v76.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v77.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v76.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v75.json",
    (
        "docs/plans/2026-08-21-tetra-v1-product-orchestration-v77-"
        "v1-042s-bootstrap-resource-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v77.json",
    "docs/contracts/release/v1-authority-manifest.v77.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V76_POINTER,
    "scripts/release/v1_0/product_orchestration_v76.py",
    "scripts/release/v1_0/validate-v1-roadmap-v76.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v76_v1_042s_bootstrap_reservation_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v77.py",
    "scripts/release/v1_0/validate-v1-roadmap-v77.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v77_v1_042s_bootstrap_resource_successor_test.py"
    ),
    DECISION_PATH,
    C10_PATH,
    C11_PATH,
    L6_PATH,
    L7_PATH,
    PRIOR_SUCCESSOR_PATH,
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v77-transaction.json"


def _load_v76_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v76_for_v77", V76_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V76 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V76 = _load_v76_module()
_BASE = _V76._BASE
_PHASE_PROJECTION = _V76._PHASE_PROJECTION
_PATH_REPLACEMENTS = dict(zip(_V76.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V76._json_bytes(value, canonical=canonical)


def _schema_bytes(value: dict[str, Any]) -> bytes:
    return (json.dumps(value, ensure_ascii=False, indent=2) + "\n").encode("utf-8")


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V76._load(root, relative)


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
        ("product-orchestration-v76", "product-orchestration-v77"),
        ("tetra.v1.roadmap.task-graph.v76", "tetra.v1.roadmap.task-graph.v77"),
        ("tetra.v1.roadmap.task-io.v76", "tetra.v1.roadmap.task-io.v77"),
        ("tetra.v1.external-capabilities.v75", "tetra.v1.external-capabilities.v76"),
        (
            "tetra.v1.roadmap.evidence-contracts.v75",
            "tetra.v1.roadmap.evidence-contracts.v76",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v76",
            "tetra.v1.roadmap.proof-registry.v77",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v76",
            "tetra.v1.roadmap.proof-case-manifest.v77",
        ),
        ("tetra.v1.roadmap.proof-cases.v76", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v78", "tetra.v1.invalidation-graph.v79"),
        ("tetra.v1.roadmap.coverage.v76", "tetra.v1.roadmap.coverage.v77"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v75",
            "tetra.v1.roadmap.local-output-contract-catalog.v76",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v76",
            "tetra.v1.roadmap-authority-registry.v77",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v75",
            "tetra.v1.roadmap.output-content-registry.v76",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v74",
            "tetra.v1.roadmap.generation-closure.v75",
        ),
        ("tetra.v1.authority-manifest.v76", "tetra.v1.authority-manifest.v77"),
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
    c10 = _load(root, C10_PATH)
    c11 = copy.deepcopy(c10)
    if "bootstrap_resource_materialization_profile" in c10["properties"]:
        raise ValidationFailure("C10 unexpectedly defines bootstrap resources")
    c11["$id"] = "https://tetra.invalid/schema/v1/control-seal-capture-contract.v11"
    c11["title"] = (
        "Tetra v1 trace-isolated control-seal capture contract v11 with "
        "replayable post-Ready bootstrap resource materialization"
    )
    c11["required"] = _insert_required_after(
        c11["required"],
        "bootstrap_capability_table",
        ("bootstrap_resource_materialization_profile",),
    )
    c11["properties"] = _insert_mapping_after(
        c11["properties"],
        "bootstrap_capability_table",
        {
            "bootstrap_resource_materialization_profile": {
                "const": RESOURCE_PROFILE
            }
        },
    )
    c11["properties"]["schema"] = {
        "const": "tetra.v1.control-seal-capture-contract.v11"
    }
    c11["properties"]["producer_argv"] = {"const": PRODUCER_ARGV}
    c11["properties"]["validator_argv"] = {"const": VALIDATOR_ARGV}

    l6 = _load(root, L6_PATH)
    l7 = copy.deepcopy(l6)
    l7["$id"] = (
        "https://tetra.invalid/schema/v1/"
        "control-seal-evidence-launch-receipt.v7"
    )
    l7["title"] = (
        "Tetra v1 control-seal evidence launch receipt v7 with exact "
        "bootstrap envelope and resource-receipt replay"
    )
    l7["required"] = _insert_required_after(
        l7["required"],
        "bootstrap_capability_descriptor_table_sha256",
        L7_RESOURCE_FIELDS,
    )
    l7["properties"] = _insert_mapping_after(
        l7["properties"],
        "bootstrap_capability_descriptor_table_sha256",
        {
            "bootstrap_capability_envelope_hex": {
                "type": "string",
                "pattern": "^[0-9a-f]{4096}$",
            },
            "bootstrap_resource_receipt_hex": {
                "type": "string",
                "pattern": "^[0-9a-f]{3072}$",
            },
            "bootstrap_resource_receipt_sha256": {
                "$ref": "roadmap-execution-kernel#/$defs/Sha256"
            },
            "bootstrap_resource_replay_profile": {
                "const": L7_REPLAY_PROFILE
            },
        },
    )
    l7["properties"]["schema"] = {
        "const": "tetra.v1.control-seal-evidence-launch-receipt.v7"
    }
    return {C11_PATH: _schema_bytes(c11), L7_PATH: _schema_bytes(l7)}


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
    return _V76._authority_read_path(locator)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    return _V76._descendants(nodes, edges, order, source)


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
    _V76._V75._V74._V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._V63._regenerate_input_family(
        generation, TASK_ID
    )


def _repair_bootstrap_resources(generation: dict[str, Any]) -> None:
    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    files = detail["files"]
    anchor = "E:" + PRIOR_SUCCESSOR_PATH
    new_markers = ["E:" + C11_PATH, "E:" + L7_PATH, "E:" + SUCCESSOR_PATH]
    if files.count(anchor) != 1 or any(row in files for row in new_markers):
        raise ValidationFailure("V76 bootstrap-resource source boundary drifted")
    insert_at = files.index(anchor) + 1
    files[insert_at:insert_at] = new_markers

    implementation = detail["implement"][2]
    old_boundary = (
        "Use the exact C10 descriptor-only runtime-input, output-envelope, "
        "execution-identity, pre-trace launch-context and ordered final-ELF-set "
        "closure with a causal prepare-time private-sink reservation and "
        "post-COMMIT sink-adoption proof."
    )
    new_boundary = (
        "Use the exact C11 descriptor-only runtime-input, output-envelope, "
        "execution-identity, pre-trace launch-context and ordered final-ELF-set "
        "closure with a causal prepare-time private-sink reservation and "
        "post-COMMIT sink-adoption proof plus the exact bootstrap resource "
        "receipt and envelope replay."
    )
    if (
        implementation.count(OLD_CHAIN) != 1
        or implementation.count("before C10 consumes its SHA-256") != 1
        or implementation.count(old_boundary) != 1
        or BOOTSTRAP_RESOURCE_IMPLEMENTATION_CLAUSE in implementation
    ):
        raise ValidationFailure("V76 active bootstrap-resource text drifted")
    detail["implement"][2] = (
        implementation.replace(OLD_CHAIN, ACTIVE_CHAIN)
        .replace("before C10 consumes its SHA-256", "before C11 consumes its SHA-256")
        .replace(old_boundary, new_boundary)
        + BOOTSTRAP_RESOURCE_IMPLEMENTATION_CLAUSE
    )

    old_done = detail["done"]
    done_suffix = (
        " ControlSealBootstrapResourceReceiptV1 and the exact envelope bytes "
        "make all nine descriptor identities, the bound proc directory, the "
        "direct socketpair and the post-Ready creation boundary independently "
        "replayable in L7 without controller-selected extension values."
    )
    if old_done.count("C10/L6/S3/X3/Y2/V3") != 1 or done_suffix in old_done:
        raise ValidationFailure("V76 C10/L6 done claim drifted")
    detail["done"] = old_done.replace(
        "C10/L6/S3/X3/Y2/V3", "C11/L7/S3/X3/Y2/V3"
    ) + done_suffix
    old_forbidden = detail["forbidden"]
    if BOOTSTRAP_RESOURCE_NEGATIVE_CLAUSE in old_forbidden:
        raise ValidationFailure("V76 bootstrap-resource negative contract drifted")
    detail["forbidden"] = old_forbidden + BOOTSTRAP_RESOURCE_NEGATIVE_CLAUSE

    task = _io_task(generation["task_io"], TASK_ID)
    for locator in (C11_PATH, L7_PATH, SUCCESSOR_PATH):
        if any(row["locator"] == locator for row in task["paths"]):
            raise ValidationFailure(f"V76 already binds V77 input {locator}")
        task["paths"].append(_authority_read_path(locator))
    task["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))
    if not task["negative_tests"] or task["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V76 task negative contract drifted")
    task["negative_tests"][0] = detail["forbidden"]
    if not task["evidence_requirements"] or task["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V76 task aggregate evidence requirement drifted")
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
        raise ValidationFailure("V76 proof negative contract drifted")
    first_rule["summary"] = detail["forbidden"]
    first_rule["provenance_text_sha256"] = hashlib.sha256(
        detail["forbidden"].encode("utf-8")
    ).hexdigest()

    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if evidence["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V76 evidence negative contract drifted")
    evidence["negative_tests"][0] = detail["forbidden"]
    if evidence["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V76 evidence aggregate requirement drifted")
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
        "generation": "product-orchestration-v77",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V76.load_generation(root)
    _V76.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v77"
    schema_updates = {
        "task_graph": "tetra.v1.roadmap.task-graph.v77",
        "task_io": "tetra.v1.roadmap.task-io.v77",
        "capabilities": "tetra.v1.external-capabilities.v76",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v76",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v77",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v77",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v76"
        ),
    }
    for key, schema in schema_updates.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v77"}
        )
    _repair_bootstrap_resources(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V77 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v79",
        "generation": "product-orchestration-v77",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "CONTROL_SEAL_BOOTSTRAP_RESOURCE_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_042S_C10_BOOTSTRAP_OBJECT_IDENTITY_INPUTS_ABSENT",
            "observed_failure_codes": [
                "V1_042S_C10_CLASS_EXTENSION_VALUES_ABSENT",
                "V1_042S_C10_PROC_BINDING_PREIMAGE_ABSENT",
                "V1_042S_L6_ENVELOPE_BYTES_ABSENT",
                "V1_042S_L6_RESOURCE_RECEIPT_ABSENT",
                "V1_042S_L6_INDEPENDENT_ROW_REPLAY_IMPOSSIBLE",
            ],
            "mismatched_task_ids": [TASK_ID],
            "decision_successor_path": SUCCESSOR_PATH,
            "repaired_authority_locators": list(OUTPUT_ORDER),
            "repaired_contract_fields": [
                "control_seal_c11_bootstrap_resource_receipt_v1",
                "control_seal_c11_exact_nine_object_identity_extensions",
                "control_seal_c11_bound_proc_directory_preimage",
                "control_seal_c11_post_ready_creation_order",
                "control_seal_l7_exact_envelope_bytes",
                "control_seal_l7_exact_resource_receipt_bytes",
                "control_seal_l7_independent_resource_replay",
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
        raise ValidationFailure("WK-EXE-02 V77 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        command = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(
                f"{task['task_id']} V77 mutation authority is stale"
            )
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V77 product runner owner path drifted"
            )


def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V77 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V77 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V77 {key} digest closure drifted")

    predecessor = _V76.load_generation(root)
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
        raise ValidationFailure("V77 V1-042S selector delta is not exact")
    expected_delta = (
        input_delta * len(current_families["U02-INPUT"]["operator_bindings"])
    )
    if expected_delta != 9:
        raise ValidationFailure("V77 V1-042S proof-case delta is not nine")
    for task_id, manifest in current_manifests.items():
        expected = len(old_manifests[task_id]["cases"])
        if task_id == TASK_ID:
            expected += expected_delta
        if len(manifest["cases"]) != expected:
            raise ValidationFailure(f"V77 {task_id} proof-case cardinality drifted")
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"] + expected_delta
    ):
        raise ValidationFailure("V77 global proof-case cardinality drifted")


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
        or scoped.get("generation") != "product-orchestration-v77"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V77 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V77 proof input binding drifted: {locator}")
    command = next(
        row
        for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_index = command["argv"].index("--proof-cases") + 1
    if command["argv"][proof_index] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V77 V1-023I command lost scoped registry")


def _validate_runtime_schema(root: Path) -> None:
    _V76._validate_runtime_schema(root)
    if hashlib.sha256((root / C10_PATH).read_bytes()).hexdigest() != C10_SHA256:
        raise ValidationFailure("immutable C10 predecessor drifted")
    if hashlib.sha256((root / L6_PATH).read_bytes()).hexdigest() != L6_SHA256:
        raise ValidationFailure("immutable L6 predecessor drifted")

    rendered = render_contract_sources(root)
    for path, expected in rendered.items():
        if not (root / path).is_file() or (root / path).read_bytes() != expected:
            raise ValidationFailure(f"V77 contract source drifted: {path}")

    c10 = _load(root, C10_PATH)
    c11 = _load(root, C11_PATH)
    c10_properties = c10.get("properties", {})
    c11_properties = c11.get("properties", {})
    retained_drift = [
        name
        for name, value in c10_properties.items()
        if name not in {"schema", "producer_argv", "validator_argv"}
        and c11_properties.get(name) != value
    ]
    resource_field = "bootstrap_resource_materialization_profile"
    if (
        c11.get("$schema") != c10.get("$schema")
        or c11.get("$id")
        != "https://tetra.invalid/schema/v1/control-seal-capture-contract.v11"
        or c11.get("title")
        != (
            "Tetra v1 trace-isolated control-seal capture contract v11 with "
            "replayable post-Ready bootstrap resource materialization"
        )
        or c11.get("type") != "object"
        or c11.get("additionalProperties") is not False
        or c11.get("$defs") != c10.get("$defs")
        or set(c11.get("required", [])) != set(c11_properties)
        or set(c11.get("required", [])) - set(c10.get("required", []))
        != {resource_field}
        or set(c11_properties) - set(c10_properties) != {resource_field}
        or retained_drift
        or c11_properties.get("schema", {}).get("const")
        != "tetra.v1.control-seal-capture-contract.v11"
        or c11_properties.get("producer_argv", {}).get("const") != PRODUCER_ARGV
        or c11_properties.get("validator_argv", {}).get("const") != VALIDATOR_ARGV
        or c11_properties.get(resource_field, {}).get("const")
        != RESOURCE_PROFILE
        or RESOURCE_PROFILE.get("record_bytes") != 1536
        or RESOURCE_PROFILE.get("class_flags_u32") != 0
        or RESOURCE_PROFILE.get("self_reported_extension") != "FORBIDDEN"
        or [row.get("ordinal") for row in RESOURCE_PROFILE["object_extensions"]]
        != list(range(9))
    ):
        raise ValidationFailure("C11 bootstrap-resource schema drifted")

    l6 = _load(root, L6_PATH)
    l7 = _load(root, L7_PATH)
    l6_properties = l6.get("properties", {})
    l7_properties = l7.get("properties", {})
    retained_l7_drift = [
        name
        for name, value in l6_properties.items()
        if name != "schema" and l7_properties.get(name) != value
    ]
    if (
        l7.get("$schema") != l6.get("$schema")
        or l7.get("$id")
        != (
            "https://tetra.invalid/schema/v1/"
            "control-seal-evidence-launch-receipt.v7"
        )
        or l7.get("title")
        != (
            "Tetra v1 control-seal evidence launch receipt v7 with exact "
            "bootstrap envelope and resource-receipt replay"
        )
        or l7.get("type") != "object"
        or l7.get("additionalProperties") is not False
        or l7.get("$defs") != l6.get("$defs")
        or set(l7.get("required", [])) != set(l7_properties)
        or set(l7.get("required", [])) - set(l6.get("required", []))
        != set(L7_RESOURCE_FIELDS)
        or set(l7_properties) - set(l6_properties) != set(L7_RESOURCE_FIELDS)
        or retained_l7_drift
        or l7_properties.get("schema", {}).get("const")
        != "tetra.v1.control-seal-evidence-launch-receipt.v7"
        or l7_properties.get("bootstrap_capability_envelope_hex", {}).get("pattern")
        != "^[0-9a-f]{4096}$"
        or l7_properties.get("bootstrap_resource_receipt_hex", {}).get("pattern")
        != "^[0-9a-f]{3072}$"
        or l7_properties.get("bootstrap_resource_replay_profile", {}).get("const")
        != L7_REPLAY_PROFILE
        or L7_REPLAY_PROFILE["envelope_source"] != "EXACT_2048_BYTES_FROM_HEX"
        or L7_REPLAY_PROFILE["self_reported_extension"] != "FORBIDDEN"
    ):
        raise ValidationFailure("L7 bootstrap-resource replay schema drifted")


def _validate_successor_contract(
    root: Path, generation: dict[str, Any]
) -> None:
    _validate_runtime_schema(root)
    new_locators = {C11_PATH, L7_PATH, SUCCESSOR_PATH}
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
        raise ValidationFailure("V77 successor input task set is not exact")

    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    implementation = detail["implement"][2]
    if (
        any(
            "E:" + path not in detail["files"]
            for path in (
                C10_PATH,
                C11_PATH,
                L6_PATH,
                L7_PATH,
                PRIOR_SUCCESSOR_PATH,
                SUCCESSOR_PATH,
            )
        )
        or ACTIVE_CHAIN not in implementation
        or OLD_CHAIN in implementation
        or "before C10 consumes its SHA-256" in implementation
        or "before C11 consumes its SHA-256" not in implementation
        or "CandidatePrivateSinkReservationV2" not in implementation
        or "CandidateReceiptSinkAdoptionV1" not in implementation
        or "ControlSealBootstrapResourceReceiptV1" not in implementation
        or BOOTSTRAP_RESOURCE_IMPLEMENTATION_CLAUSE not in implementation
        or BOOTSTRAP_RESOURCE_NEGATIVE_CLAUSE not in detail["forbidden"]
        or "C11/L7/S3/X3/Y2/V3" not in detail["done"]
    ):
        raise ValidationFailure(
            "V77 V1-042S authored bootstrap resource closure drifted"
        )

    task = _io_task(generation["task_io"], TASK_ID)
    paths = {row["locator"]: row for row in task["paths"]}
    for locator in new_locators:
        if paths.get(locator) != _authority_read_path(locator):
            raise ValidationFailure(f"V77 task input drifted: {locator}")
    if not task["negative_tests"] or task["negative_tests"][0] != detail["forbidden"]:
        raise ValidationFailure("V77 task negative contract drifted")

    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    read_inputs = sorted(
        [row["locator"] for row in task["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    if any(row["input_locator_ids"] != read_inputs for row in proof["done_claims"]):
        raise ValidationFailure("V77 proof input closure drifted")
    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if (
        evidence["negative_tests"][0] != detail["forbidden"]
        or task["evidence_requirements"][-1] != detail["done"]
        or evidence["evidence_requirements"][-1] != detail["done"]
    ):
        raise ValidationFailure("V77 proof/evidence text projection drifted")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V76_POINTER).read_bytes()).hexdigest() != V76_POINTER_SHA256:
        raise ValidationFailure("immutable Product V76 predecessor drift")
    if generation.get("generation") != "product-orchestration-v77":
        raise ValidationFailure("V77 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v77",
        "task_io": "tetra.v1.roadmap.task-io.v77",
        "capabilities": "tetra.v1.external-capabilities.v76",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v76",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v77",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v77",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v76"
        ),
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V77 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v77":
            raise ValidationFailure(f"V77 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old
        for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V76 authority locator remains: " + ", ".join(stale)
        )
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    _validate_successor_contract(root, generation)
    try:
        _V76._V75._V74._V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._validate_repair(
            generation
        )
        _V76._V75._V74._V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._V63._validate_affected_tasks(
            generation
        )
        _V76._V75._V74._V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._V63._V62._validate_v1_042_contract(
            generation
        )
    except RuntimeError as error:
        raise ValidationFailure(str(error)) from error

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v79"
        or invalidation.get("generation") != "product-orchestration-v77"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "CONTROL_SEAL_BOOTSTRAP_RESOURCE_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_042S_C10_BOOTSTRAP_OBJECT_IDENTITY_INPUTS_ABSENT"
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
        raise ValidationFailure("V77 successor invalidation closure mismatch")
    for retained in (
        "V1-023I#implementation",
        "V1-032R#implementation",
        "V1-040#implementation",
        "V1-041#implementation",
        "V1-042#implementation",
        "V1-076A#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V77 invalidated retained phase {retained}")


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
        "# Tetra v1 Product Orchestration V77 bootstrap-resource repair\n\n"
        "V77 preserves immutable V76 and completed work outside the V1-042S "
        "descendant closure. C11 fixes every descriptor-identity class input, "
        "defines the bound-proc digest and adds one exact 1,536-byte resource "
        "receipt after ReadyAccepted. L7 preserves the exact 2,048-byte "
        "envelope and resource receipt so the independent validator can "
        "recompute all nine rows, the proc binding, the direct socketpair and "
        "the creation boundary. C10, L6 and all prior manifests remain "
        "immutable historical inputs.\n"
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
            "schema": "tetra.v1.roadmap-authority-registry.v77",
            "generation": "product-orchestration-v77",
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
            "schema": "tetra.v1.roadmap.output-content-registry.v76",
            "generation": "product-orchestration-v77",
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
            "schema": "tetra.v1.roadmap.generation-closure.v75",
            "generation": "product-orchestration-v77",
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
        b"tetra-product-orchestration-v77\0"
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
            "schema": "tetra.v1.authority-manifest.v77",
            "manifest_version": 77,
            "generation": "product-orchestration-v77",
            "active": True,
            "predecessor": {
                "path": V76_POINTER,
                "sha256": V76_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V77 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V77 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V77 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V77 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V76._matches_output(path, expected)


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
                "authoritative V77 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V77 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v77-stage-", dir=root))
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
                "published V77 member differs: " + ", ".join(stale)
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
            "Product Orchestration V77 bootstrap-resource successor renderer"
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
        print(f"product-orchestration-v77: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
