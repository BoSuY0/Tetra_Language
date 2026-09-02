#!/usr/bin/env python3
"""Publish V82 with complete CaptureReady observation replay authority."""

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
    """The V82 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V81_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v81.py"
V81_POINTER = "docs/contracts/release/v1-authority-manifest.v81.json"
V81_POINTER_SHA256 = (
    "dcf8c9b8dde8357a0b73005ab274eccdf8b5a6f37153c78eab5c074ea3ac183b"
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
    "control_seal_capture_ready_authority_successor_v1.md"
)
SUCCESSOR_PATH = (
    "docs/architecture/"
    "control_seal_capture_ready_observation_successor_v1.md"
)
C15_PATH = "docs/contracts/release/control-seal-capture-contract.v15.schema.json"
C15_SHA256 = "2379abbaf263bcc7c749d1bde5c2a2cc8091a720d68cc680b0f79f27e3d1081a"
L11_PATH = (
    "docs/contracts/release/control-seal-evidence-launch-receipt.v11.schema.json"
)
L11_SHA256 = "367c53fda50ad3f491c5993d047041f667a8f71f73328c8f80aac2b7c8bb3b0a"
L12_PATH = (
    "docs/contracts/release/control-seal-evidence-launch-receipt.v12.schema.json"
)

OLD_CHAIN = "C15->L11->S3->X3->Y2->V3"
ACTIVE_CHAIN = "C15->L12->S3->X3->Y2->V3"
READY_WIRE_FIELD = "capture_ready_hex"
READY_REPLAY_FIELD = "capture_ready_replay_profile"

CANDIDATE_TERMINAL_CLAIM_FIELDS = [
    "control_page_sha256",
    "evidence_page_sha256",
    "plan_extent_sha256",
    "terminal_state_sha256",
    "memory_root_generation",
    "lifecycle_generation",
    "terminal_evidence_sequence",
    "terminal_deadline_monotonic_ns",
    "control_page_base",
    "evidence_page_base",
    "plan_extent_base",
]

CAPTURE_READY_KERNEL_OBSERVATION_FIELDS = [
    "capture_ready_payload_bytes",
    "capture_ready_rights_count",
    "capture_ready_credentials_cmsg_count",
    "capture_ready_receive_flags",
    "capture_ready_message_flags",
    "capture_ready_credential_pid",
    "capture_ready_credential_uid",
    "capture_ready_credential_gid",
    "capture_ready_candidate_pidfd_identity_sha256",
    "capture_ready_candidate_starttime_ticks_u64",
    "capture_ready_candidate_trace_state_sha256",
]

CAPTURE_READY_REAUTHENTICATION_PREIMAGE = [
    "DOMAIN",
    "ATTEMPT_BINDING_SHA256",
    "EXECUTION_GENERATION_ID",
    "CAPTURE_READY_SHA256",
    "CANDIDATE_PIDFD_IDENTITY_SHA256",
    "CANDIDATE_STARTTIME_TICKS_U64LE",
    "CANDIDATE_TRACE_STATE_SHA256",
    "CONTROLLER_IDENTITY_SHA256",
    "CAPTURE_READY_RECEIVED_MONOTONIC_NS_U64LE",
]

CAPTURE_READY_REPLAY_PROFILE_V2 = {
    "name": "ControlSealCaptureReadyReplayV2",
    "abi": 2,
    "authority_profile": "ControlSealCaptureReadyAuthorityV1",
    "evidence_schema": "L12",
    "ready_wire_source": "EXACT_512_BYTES_FROM_CAPTURE_READY_HEX",
    "ready_wire_digest_field": "capture_ready_sha256",
    "ready_accepted_digest_source": "EXACT_CAPTURE_READY_ACCEPTED_V1",
    "ready_observation_source": "EXACT_L12_CAPTURE_READY_KERNEL_OBSERVATION_FIELDS",
    "kernel_observation_fields": CAPTURE_READY_KERNEL_OBSERVATION_FIELDS,
    "credential_equality_chain": [
        "L12_CAPTURE_READY_SCM_CREDENTIALS",
        "C15_BOOTSTRAPPED_CANDIDATE_PID_UID_GID",
        "L12_CANDIDATE_TRACE_HELLO_SCM_CREDENTIALS",
        "L12_CANDIDATE_TRACE_REQUEST_SCM_CREDENTIALS",
    ],
    "reauthentication_digest_domain": (
        "tetra.control-seal.capture-ready-reauth.v1\0"
    ),
    "reauthentication_digest_preimage": CAPTURE_READY_REAUTHENTICATION_PREIMAGE,
    "pidfd_identity_equality_chain": [
        "L12_CAPTURE_READY_CANDIDATE_PIDFD_IDENTITY",
        "C15_CANDIDATE_PROCESS_IDENTITY",
        "TRACE_CANDIDATE_RECEIPT_PROCESS_IDENTITY",
    ],
    "starttime_equality_chain": [
        "L12_CAPTURE_READY_CANDIDATE_STARTTIME",
        "TRACE_CANDIDATE_RECEIPT_STARTTIME",
    ],
    "trace_state_equality_chain": [
        "L12_CAPTURE_READY_CANDIDATE_TRACE_STATE",
        "C15_CANDIDATE_PROCESS_IDENTITY",
        "TRACE_CANDIDATE_RECEIPT_PROCESS_IDENTITY",
    ],
    "candidate_terminal_claim_fields": CANDIDATE_TERMINAL_CLAIM_FIELDS,
    "independent_capture_source": (
        "EXACT_S3_STOPPED_WORKER_TWO_PASS_BYTES_AND_PROC_METADATA"
    ),
    "page_digest_equalities": {
        "control_page_sha256": [
            "control_page_pass1_sha256",
            "control_page_pass2_sha256",
        ],
        "evidence_page_sha256": [
            "evidence_page_pass1_sha256",
            "evidence_page_pass2_sha256",
        ],
        "plan_extent_sha256": [
            "plan_page_pass1_sha256",
            "plan_page_pass2_sha256",
        ],
    },
    "mapping_authority": (
        "INDEPENDENT_PARSE_OF_EXACT_TWO_MAPS_SNAPSHOTS_AND_CAPTURED_EXTENTS"
    ),
    "terminal_state_authority": (
        "INDEPENDENT_PARSE_OF_EXACT_S3_CAPTURED_CONTROL_EVIDENCE_AND_PLAN_BYTES"
    ),
    "deadline_equality_chain": [
        "CAPTURE_READY_V1",
        "L12_TERMINAL_DEADLINE",
        "BOOTSTRAP_ENVELOPE",
        "S3_TERMINAL_DEADLINE",
    ],
    "ready_digest_equality_chain": [
        "CAPTURE_READY_V1",
        "CAPTURE_READY_ACCEPTED_V1",
        "L12",
        "S3",
        "X3",
        "Y2",
        "V3",
    ],
    "replay_order": [
        "DECODE_EXACT_READY_HEX",
        "PARSE_FIXED_READY_WIRE",
        "RECOMPUTE_READY_SHA256",
        "REPLAY_EXACT_L12_KERNEL_PACKET_OBSERVATION",
        "RECOMPUTE_CONTROLLER_REAUTHENTICATION_FROM_L12_PREIMAGE",
        "COMPARE_L12_PIDFD_START_AND_TRACE_TO_EXACT_TRACE_RECEIPT",
        "REQUIRE_TWO_CAPTURE_PASSES_BYTE_IDENTICAL",
        "RECOMPUTE_THREE_EXTENT_DIGESTS_FOR_BOTH_PASSES",
        "COMPARE_READY_DIGEST_CLAIMS_TO_ALL_SIX_PASS_DIGESTS",
        "PARSE_TWO_MAPS_SNAPSHOTS_AND_COMPARE_BASES_AND_EXTENTS",
        "PARSE_CAPTURED_TERMINAL_STATE_FIELDS",
        "RECOMPUTE_TERMINAL_STATE_V1",
        "COMPARE_DEADLINE_EQUALITY_AND_TIME_BOUNDS",
        "COMPARE_READY_DIGEST_THROUGH_ACCEPTED_L12_S3_X3_Y2_V3",
        "ALLOW_TECHNICAL_PROMOTION_ONLY_AFTER_ALL_EQUALITIES",
    ],
    "candidate_claim_as_preaccept_controller_authority": "FORBIDDEN",
    "digest_only_ready": "FORBIDDEN",
    "producer_rebuilt_ready": "FORBIDDEN",
    "producer_verdict": "FORBIDDEN",
    "promotion_before_replay": "FORBIDDEN",
    "promotion_before_observation_replay": "FORBIDDEN",
    "digest_only_observation": "FORBIDDEN",
    "retry_or_fallback": "FORBIDDEN",
}

OBSERVATION_IMPLEMENTATION_CLAUSE = (
    " L12 must preserve the exact Ready packet observation: payload bytes, "
    "rights count, credentials cmsg count, receive flags, message flags, "
    "kernel credential PID/UID/GID, current candidate pidfd identity, "
    "starttime and trace-state digest. The independent validator must compare "
    "those fields with C15 and the exact TRACE candidate receipt, recompute "
    "the controller reauthentication digest from its complete preimage and "
    "reject promotion before that replay. A digest-only observation or reuse "
    "of an earlier packet credential is forbidden."
)
OBSERVATION_NEGATIVE_CLAUSE = (
    " Reject a missing or changed Ready payload length, rights count, "
    "credentials cmsg count, receive flags, message flags, credential PID, "
    "UID or GID; a pidfd identity, starttime or trace-state value that differs "
    "from C15 or the exact TRACE receipt; an unrecomputable or mismatched "
    "controller reauthentication digest; a digest-only observation; reuse of "
    "a trace-Hello, request, response or attestation credential as the Ready "
    "credential; an old C15/L11 profile; or promotion before complete L12 "
    "observation replay."
)
OBSERVATION_DONE_SUFFIX = (
    " L12 closes the Ready observation preimage: it preserves the exact "
    "kernel packet observation and current pidfd/start/trace values, and the "
    "independent validator recomputes controller reauthentication and compares "
    "those values with C15 and the exact TRACE receipt before promotion."
)

PRODUCER_ARGV = [
    "tetra-control-seal-capture-v15",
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
    "tetra-control-seal-verify-v15",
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

SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v82"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v82"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v82.json",
    "docs/contracts/release/v1-roadmap-task-io.v82.json",
    "docs/contracts/release/v1-external-capabilities.v81.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v81.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v82.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v82.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v84.json",
    "docs/contracts/release/v1-roadmap-coverage.v82.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v81.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v82.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v81.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v80.json",
    (
        "docs/plans/2026-08-21-tetra-v1-product-orchestration-v82-"
        "v1-042s-ready-observation-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v82.json",
    "docs/contracts/release/v1-authority-manifest.v82.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V81_POINTER,
    "scripts/release/v1_0/product_orchestration_v81.py",
    "scripts/release/v1_0/validate-v1-roadmap-v81.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v81_v1_042s_ready_authority_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v82.py",
    "scripts/release/v1_0/validate-v1-roadmap-v82.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v82_v1_042s_ready_observation_successor_test.py"
    ),
    DECISION_PATH,
    C15_PATH,
    L11_PATH,
    L12_PATH,
    PRIOR_SUCCESSOR_PATH,
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v82-transaction.json"


def _load_v81_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v81_for_v82", V81_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V81 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V81 = _load_v81_module()
_BASE = _V81._BASE
_PHASE_PROJECTION = _V81._PHASE_PROJECTION
_PATH_REPLACEMENTS = dict(zip(_V81.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V81._json_bytes(value, canonical=canonical)


def _schema_bytes(value: dict[str, Any]) -> bytes:
    return (json.dumps(value, ensure_ascii=False, indent=2) + "\n").encode("utf-8")


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V81._load(root, relative)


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
        ("product-orchestration-v81", "product-orchestration-v82"),
        ("tetra.v1.roadmap.task-graph.v81", "tetra.v1.roadmap.task-graph.v82"),
        ("tetra.v1.roadmap.task-io.v81", "tetra.v1.roadmap.task-io.v82"),
        ("tetra.v1.external-capabilities.v80", "tetra.v1.external-capabilities.v81"),
        (
            "tetra.v1.roadmap.evidence-contracts.v80",
            "tetra.v1.roadmap.evidence-contracts.v81",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v81",
            "tetra.v1.roadmap.proof-registry.v82",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v81",
            "tetra.v1.roadmap.proof-case-manifest.v82",
        ),
        ("tetra.v1.roadmap.proof-cases.v81", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v83", "tetra.v1.invalidation-graph.v84"),
        ("tetra.v1.roadmap.coverage.v81", "tetra.v1.roadmap.coverage.v82"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v80",
            "tetra.v1.roadmap.local-output-contract-catalog.v81",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v81",
            "tetra.v1.roadmap-authority-registry.v82",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v80",
            "tetra.v1.roadmap.output-content-registry.v81",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v79",
            "tetra.v1.roadmap.generation-closure.v80",
        ),
        ("tetra.v1.authority-manifest.v81", "tetra.v1.authority-manifest.v82"),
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
    l11 = _load(root, L11_PATH)
    l12 = copy.deepcopy(l11)
    if any(field in l11["properties"] for field in CAPTURE_READY_KERNEL_OBSERVATION_FIELDS):
        raise ValidationFailure("L11 unexpectedly preserves Ready observation preimage")
    replay_v1 = l11["properties"].get(READY_REPLAY_FIELD, {}).get("const", {})
    if (
        replay_v1.get("name") != "ControlSealCaptureReadyReplayV1"
        or "kernel_observation_fields" in replay_v1
        or "reauthentication_digest_preimage" in replay_v1
    ):
        raise ValidationFailure("L11 Ready replay predecessor drifted")
    l12["$id"] = (
        "https://tetra.invalid/schema/v1/"
        "control-seal-evidence-launch-receipt.v12"
    )
    l12["title"] = (
        "Tetra v1 control-seal evidence launch receipt v12 with complete "
        "CaptureReady packet and process observation replay"
    )
    l12["required"] = _insert_required_after(
        l12["required"],
        READY_REPLAY_FIELD,
        tuple(CAPTURE_READY_KERNEL_OBSERVATION_FIELDS),
    )
    l12["properties"] = _insert_mapping_after(
        l12["properties"],
        READY_REPLAY_FIELD,
        {
            "capture_ready_payload_bytes": {"const": 512},
            "capture_ready_rights_count": {"const": 0},
            "capture_ready_credentials_cmsg_count": {"const": 1},
            "capture_ready_receive_flags": {"const": "MSG_CMSG_CLOEXEC"},
            "capture_ready_message_flags": {"const": 0},
            "capture_ready_credential_pid": {
                "type": "integer",
                "minimum": 1,
                "maximum": 4294967295,
            },
            "capture_ready_credential_uid": {
                "type": "integer",
                "minimum": 0,
                "maximum": 4294967295,
            },
            "capture_ready_credential_gid": {
                "type": "integer",
                "minimum": 0,
                "maximum": 4294967295,
            },
            "capture_ready_candidate_pidfd_identity_sha256": {
                "$ref": "roadmap-execution-kernel#/$defs/Sha256"
            },
            "capture_ready_candidate_starttime_ticks_u64": {
                "allOf": [
                    {"$ref": "roadmap-execution-kernel#/$defs/SemanticU64"},
                    {"not": {"const": "0"}},
                ]
            },
            "capture_ready_candidate_trace_state_sha256": {
                "$ref": "roadmap-execution-kernel#/$defs/Sha256"
            },
        },
    )
    l12["properties"][READY_REPLAY_FIELD] = {
        "const": CAPTURE_READY_REPLAY_PROFILE_V2
    }
    l12["properties"]["schema"] = {
        "const": "tetra.v1.control-seal-evidence-launch-receipt.v12"
    }
    return {L12_PATH: _schema_bytes(l12)}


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
    return _V81._authority_read_path(locator)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    return _V81._descendants(nodes, edges, order, source)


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
    _V81._regenerate_input_family(generation)


def _repair_capture_ready_observation(generation: dict[str, Any]) -> None:
    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    files = detail["files"]
    anchor = "E:" + PRIOR_SUCCESSOR_PATH
    new_markers = ["E:" + L12_PATH, "E:" + SUCCESSOR_PATH]
    if files.count(anchor) != 1 or any(row in files for row in new_markers):
        raise ValidationFailure("V81 Ready-observation source boundary drifted")
    insert_at = files.index(anchor) + 1
    files[insert_at:insert_at] = new_markers

    implementation = detail["implement"][2]
    if (
        implementation.count(OLD_CHAIN) != 1
        or OBSERVATION_IMPLEMENTATION_CLAUSE in implementation
        or "capture_ready_hex in L11" not in implementation
    ):
        raise ValidationFailure("V81 active Ready-observation text drifted")
    detail["implement"][2] = (
        implementation.replace(OLD_CHAIN, ACTIVE_CHAIN)
        .replace("exact L11 Ready bytes", "exact L12 Ready bytes")
        .replace("capture_ready_hex in L11", "capture_ready_hex in L12")
        .replace(" L11 ", " L12 ")
        + OBSERVATION_IMPLEMENTATION_CLAUSE
    )

    old_done = detail["done"]
    if (
        OLD_CHAIN not in old_done
        or OBSERVATION_DONE_SUFFIX in old_done
        or "ControlSealCaptureReadyAuthorityV1" not in old_done
    ):
        raise ValidationFailure("V81 Ready-observation done claim drifted")
    detail["done"] = (
        old_done.replace(OLD_CHAIN, ACTIVE_CHAIN)
        .replace("L11 preserves", "L12 preserves")
        + OBSERVATION_DONE_SUFFIX
    )

    old_forbidden = detail["forbidden"]
    if (
        "any C15/L11 replay mismatch" not in old_forbidden
        or OBSERVATION_NEGATIVE_CLAUSE in old_forbidden
    ):
        raise ValidationFailure("V81 Ready-observation negative contract drifted")
    detail["forbidden"] = (
        old_forbidden.replace(
            "any C15/L11 replay mismatch", "any C15/L12 replay mismatch"
        )
        + OBSERVATION_NEGATIVE_CLAUSE
    )

    task = _io_task(generation["task_io"], TASK_ID)
    for locator in (L12_PATH, SUCCESSOR_PATH):
        if any(row["locator"] == locator for row in task["paths"]):
            raise ValidationFailure(f"V81 already binds V82 input {locator}")
        task["paths"].append(_authority_read_path(locator))
    task["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))
    if not task["negative_tests"] or task["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V81 task negative contract drifted")
    task["negative_tests"][0] = detail["forbidden"]
    if not task["evidence_requirements"] or task["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V81 task aggregate evidence requirement drifted")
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
        raise ValidationFailure("V81 proof negative contract drifted")
    first_rule["summary"] = detail["forbidden"]
    first_rule["provenance_text_sha256"] = hashlib.sha256(
        detail["forbidden"].encode("utf-8")
    ).hexdigest()

    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if evidence["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V81 evidence negative contract drifted")
    evidence["negative_tests"][0] = detail["forbidden"]
    if evidence["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V81 evidence aggregate requirement drifted")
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
        "generation": "product-orchestration-v82",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V81.load_generation(root)
    _V81.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v82"
    schema_updates = {
        "task_graph": "tetra.v1.roadmap.task-graph.v82",
        "task_io": "tetra.v1.roadmap.task-io.v82",
        "capabilities": "tetra.v1.external-capabilities.v81",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v81",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v82",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v82",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v81"
        ),
    }
    for key, schema in schema_updates.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v82"}
        )
    _repair_capture_ready_observation(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V82 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v84",
        "generation": "product-orchestration-v82",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "CONTROL_SEAL_CAPTURE_READY_OBSERVATION_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_042S_L11_READY_KERNEL_OBSERVATION_PREIMAGE_ABSENT",
            "observed_failure_codes": [
                "V1_042S_L11_READY_PACKET_CREDENTIAL_OBSERVATION_ABSENT",
                "V1_042S_L11_READY_PACKET_SHAPE_OBSERVATION_ABSENT",
                "V1_042S_L11_READY_PROCESS_STATE_PREIMAGE_ABSENT",
                "V1_042S_L11_REAUTHENTICATION_DIGEST_NOT_RECOMPUTABLE",
                "V1_042S_L11_EARLIER_PACKET_CREDENTIAL_NOT_READY_EVIDENCE",
            ],
            "mismatched_task_ids": [TASK_ID],
            "decision_successor_path": SUCCESSOR_PATH,
            "repaired_authority_locators": list(OUTPUT_ORDER),
            "repaired_contract_fields": [
                "control_seal_l12_ready_packet_observation_preimage",
                "control_seal_l12_ready_kernel_credential_triplet",
                "control_seal_l12_ready_pidfd_start_trace_preimage",
                "control_seal_l12_ready_reauthentication_recomputation",
                "control_seal_l12_capture_ready_replay_v2",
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
        raise ValidationFailure("WK-EXE-02 V82 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        command = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(
                f"{task['task_id']} V82 mutation authority is stale"
            )
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V82 product runner owner path drifted"
            )


def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V82 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V82 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V82 {key} digest closure drifted")

    predecessor = _V81.load_generation(root)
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
    if input_delta != 2 or output_delta != 0:
        raise ValidationFailure("V82 V1-042S selector delta is not exact")
    expected_delta = (
        input_delta * len(current_families["U02-INPUT"]["operator_bindings"])
    )
    if expected_delta != 6:
        raise ValidationFailure("V82 V1-042S proof-case delta is not six")
    for task_id, manifest in current_manifests.items():
        expected = len(old_manifests[task_id]["cases"])
        if task_id == TASK_ID:
            expected += expected_delta
        if len(manifest["cases"]) != expected:
            raise ValidationFailure(f"V82 {task_id} proof-case cardinality drifted")
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"] + expected_delta
    ):
        raise ValidationFailure("V82 global proof-case cardinality drifted")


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
        or scoped.get("generation") != "product-orchestration-v82"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V82 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V82 proof input binding drifted: {locator}")
    command = next(
        row
        for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_index = command["argv"].index("--proof-cases") + 1
    if command["argv"][proof_index] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V82 V1-023I command lost scoped registry")


def _validate_runtime_schema(root: Path) -> None:
    _V81._validate_runtime_schema(root)
    if hashlib.sha256((root / C15_PATH).read_bytes()).hexdigest() != C15_SHA256:
        raise ValidationFailure("immutable C15 predecessor drifted")
    if hashlib.sha256((root / L11_PATH).read_bytes()).hexdigest() != L11_SHA256:
        raise ValidationFailure("immutable L11 predecessor drifted")

    rendered = render_contract_sources(root)
    for path, expected in rendered.items():
        if not (root / path).is_file() or (root / path).read_bytes() != expected:
            raise ValidationFailure(f"V82 contract source drifted: {path}")

    l11 = _load(root, L11_PATH)
    l12 = _load(root, L12_PATH)
    l11_properties = l11.get("properties", {})
    l12_properties = l12.get("properties", {})
    retained_l12_drift = [
        name
        for name, value in l11_properties.items()
        if name not in {"schema", READY_REPLAY_FIELD}
        and l12_properties.get(name) != value
    ]
    replay = l12_properties.get(READY_REPLAY_FIELD, {}).get("const")
    expected_fields = {
        "capture_ready_payload_bytes": {"const": 512},
        "capture_ready_rights_count": {"const": 0},
        "capture_ready_credentials_cmsg_count": {"const": 1},
        "capture_ready_receive_flags": {"const": "MSG_CMSG_CLOEXEC"},
        "capture_ready_message_flags": {"const": 0},
        "capture_ready_credential_pid": {
            "type": "integer", "minimum": 1, "maximum": 4294967295,
        },
        "capture_ready_credential_uid": {
            "type": "integer", "minimum": 0, "maximum": 4294967295,
        },
        "capture_ready_credential_gid": {
            "type": "integer", "minimum": 0, "maximum": 4294967295,
        },
        "capture_ready_candidate_pidfd_identity_sha256": {
            "$ref": "roadmap-execution-kernel#/$defs/Sha256"
        },
        "capture_ready_candidate_starttime_ticks_u64": {
            "allOf": [
                {"$ref": "roadmap-execution-kernel#/$defs/SemanticU64"},
                {"not": {"const": "0"}},
            ]
        },
        "capture_ready_candidate_trace_state_sha256": {
            "$ref": "roadmap-execution-kernel#/$defs/Sha256"
        },
    }
    if (
        l12.get("$schema") != l11.get("$schema")
        or l12.get("$id")
        != (
            "https://tetra.invalid/schema/v1/"
            "control-seal-evidence-launch-receipt.v12"
        )
        or l12.get("title")
        != (
            "Tetra v1 control-seal evidence launch receipt v12 with complete "
            "CaptureReady packet and process observation replay"
        )
        or l12.get("type") != "object"
        or l12.get("additionalProperties") is not False
        or l12.get("$defs") != l11.get("$defs")
        or set(l12.get("required", [])) != set(l12_properties)
        or set(l12.get("required", [])) - set(l11.get("required", []))
        != set(CAPTURE_READY_KERNEL_OBSERVATION_FIELDS)
        or set(l12_properties) - set(l11_properties)
        != set(CAPTURE_READY_KERNEL_OBSERVATION_FIELDS)
        or retained_l12_drift
        or l12_properties.get("schema", {}).get("const")
        != "tetra.v1.control-seal-evidence-launch-receipt.v12"
        or any(l12_properties.get(name) != value for name, value in expected_fields.items())
        or replay != CAPTURE_READY_REPLAY_PROFILE_V2
        or replay.get("kernel_observation_fields")
        != CAPTURE_READY_KERNEL_OBSERVATION_FIELDS
        or replay.get("reauthentication_digest_preimage")
        != CAPTURE_READY_REAUTHENTICATION_PREIMAGE
        or replay.get("ready_observation_source")
        != "EXACT_L12_CAPTURE_READY_KERNEL_OBSERVATION_FIELDS"
        or replay.get("credential_equality_chain")
        != [
            "L12_CAPTURE_READY_SCM_CREDENTIALS",
            "C15_BOOTSTRAPPED_CANDIDATE_PID_UID_GID",
            "L12_CANDIDATE_TRACE_HELLO_SCM_CREDENTIALS",
            "L12_CANDIDATE_TRACE_REQUEST_SCM_CREDENTIALS",
        ]
        or replay.get("digest_only_observation") != "FORBIDDEN"
        or replay.get("promotion_before_observation_replay") != "FORBIDDEN"
    ):
        raise ValidationFailure("L12 CaptureReady observation replay schema drifted")


def _validate_successor_contract(
    root: Path, generation: dict[str, Any]
) -> None:
    _validate_runtime_schema(root)
    new_locators = {L12_PATH, SUCCESSOR_PATH}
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
        raise ValidationFailure("V82 successor input task set is not exact")

    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    implementation = detail["implement"][2]
    if (
        any(
            "E:" + path not in detail["files"]
            for path in (
                C15_PATH,
                L11_PATH,
                L12_PATH,
                PRIOR_SUCCESSOR_PATH,
                SUCCESSOR_PATH,
            )
        )
        or ACTIVE_CHAIN not in implementation
        or OLD_CHAIN in implementation
        or "capture_ready_hex in L12" not in implementation
        or OBSERVATION_IMPLEMENTATION_CLAUSE not in implementation
        or OBSERVATION_NEGATIVE_CLAUSE not in detail["forbidden"]
        or OBSERVATION_DONE_SUFFIX not in detail["done"]
        or ACTIVE_CHAIN not in detail["done"]
    ):
        raise ValidationFailure("V82 V1-042S authored Ready observation drifted")

    task = _io_task(generation["task_io"], TASK_ID)
    paths = {row["locator"]: row for row in task["paths"]}
    for locator in new_locators:
        if paths.get(locator) != _authority_read_path(locator):
            raise ValidationFailure(f"V82 task input drifted: {locator}")
    if not task["negative_tests"] or task["negative_tests"][0] != detail["forbidden"]:
        raise ValidationFailure("V82 task negative contract drifted")

    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    read_inputs = sorted(
        [row["locator"] for row in task["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    if any(row["input_locator_ids"] != read_inputs for row in proof["done_claims"]):
        raise ValidationFailure("V82 proof input closure drifted")
    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if (
        evidence["negative_tests"][0] != detail["forbidden"]
        or task["evidence_requirements"][-1] != detail["done"]
        or evidence["evidence_requirements"][-1] != detail["done"]
    ):
        raise ValidationFailure("V82 proof/evidence text projection drifted")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V81_POINTER).read_bytes()).hexdigest() != V81_POINTER_SHA256:
        raise ValidationFailure("immutable Product V81 predecessor drift")
    if generation.get("generation") != "product-orchestration-v82":
        raise ValidationFailure("V82 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v82",
        "task_io": "tetra.v1.roadmap.task-io.v82",
        "capabilities": "tetra.v1.external-capabilities.v81",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v81",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v82",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v82",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v81"
        ),
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V82 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v82":
            raise ValidationFailure(f"V82 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old
        for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V81 authority locator remains: " + ", ".join(stale)
        )
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    _validate_successor_contract(root, generation)
    try:
        _V81._V80._V79._V78._V77._V76._V75._V74._V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._validate_repair(
            generation
        )
        _V81._V80._V79._V78._V77._V76._V75._V74._V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._V63._validate_affected_tasks(
            generation
        )
        _V81._V80._V79._V78._V77._V76._V75._V74._V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._V63._V62._validate_v1_042_contract(
            generation
        )
    except RuntimeError as error:
        raise ValidationFailure(str(error)) from error

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v84"
        or invalidation.get("generation") != "product-orchestration-v82"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "CONTROL_SEAL_CAPTURE_READY_OBSERVATION_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_042S_L11_READY_KERNEL_OBSERVATION_PREIMAGE_ABSENT"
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
        raise ValidationFailure("V82 successor invalidation closure mismatch")
    for retained in (
        "V1-023I#implementation",
        "V1-032R#implementation",
        "V1-040#implementation",
        "V1-041#implementation",
        "V1-042#implementation",
        "V1-076A#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V82 invalidated retained phase {retained}")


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
        "# Tetra v1 Product Orchestration V82 Ready observation repair\n\n"
        "V82 preserves immutable V81 and completed work outside the V1-042S "
        "descendant closure. L12 retains the exact L11 Ready wire and adds the "
        "complete kernel packet observation plus the current pidfd, starttime "
        "and trace-state values. The independent validator can now recompute "
        "the controller reauthentication digest and compare the observation "
        "with C15 and the exact TRACE receipt before technical promotion. C15, "
        "L11 and all prior manifests remain immutable historical inputs.\n"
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
            "schema": "tetra.v1.roadmap-authority-registry.v82",
            "generation": "product-orchestration-v82",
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
            "schema": "tetra.v1.roadmap.output-content-registry.v81",
            "generation": "product-orchestration-v82",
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
            "schema": "tetra.v1.roadmap.generation-closure.v80",
            "generation": "product-orchestration-v82",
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
        b"tetra-product-orchestration-v82\0"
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
            "schema": "tetra.v1.authority-manifest.v82",
            "manifest_version": 82,
            "generation": "product-orchestration-v82",
            "active": True,
            "predecessor": {
                "path": V81_POINTER,
                "sha256": V81_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V82 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V82 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V82 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V82 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V81._matches_output(path, expected)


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
                "authoritative V82 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V82 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v82-stage-", dir=root))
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
                "published V82 member differs: " + ", ".join(stale)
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
            "Product Orchestration V82 CaptureReady observation successor renderer"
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
        print(f"product-orchestration-v82: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
