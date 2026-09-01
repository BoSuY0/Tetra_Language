#!/usr/bin/env python3
"""Publish V81 with honest CaptureReady authority and deferred replay."""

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
    """The V81 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V80_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v80.py"
V80_POINTER = "docs/contracts/release/v1-authority-manifest.v80.json"
V80_POINTER_SHA256 = (
    "33d8dbb9ac88cc10fe3103eec4159bfdda2c450192b9ca5cbf1509540a33107a"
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
    "control_seal_candidate_sink_callsite_binding_successor_v1.md"
)
SUCCESSOR_PATH = (
    "docs/architecture/"
    "control_seal_capture_ready_authority_successor_v1.md"
)
C14_PATH = "docs/contracts/release/control-seal-capture-contract.v14.schema.json"
C14_SHA256 = "cb5284beaf1ae7d4564591721c34c44c890b3a2d30a81ca6f8a24f4ff235f7ee"
C15_PATH = "docs/contracts/release/control-seal-capture-contract.v15.schema.json"
L10_PATH = (
    "docs/contracts/release/control-seal-evidence-launch-receipt.v10.schema.json"
)
L10_SHA256 = "ce6f081f0b1e18212e8240cca9801d075854ab94a6cbba280ec3d0015f1dc1b6"
L11_PATH = (
    "docs/contracts/release/control-seal-evidence-launch-receipt.v11.schema.json"
)

OLD_CHAIN = "C14->L10->S3->X3->Y2->V3"
ACTIVE_CHAIN = "C15->L11->S3->X3->Y2->V3"
READY_AUTHORITY_FIELD = "capture_ready_authority_profile"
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

CAPTURE_READY_AUTHORITY_PROFILE = {
    "name": "ControlSealCaptureReadyAuthorityV1",
    "abi": 1,
    "wire_profile": "CaptureReadyV1",
    "wire_abi": 1,
    "wire_bytes": 512,
    "pre_accept_controller_authority_fields": [
        "attempt_binding_sha256",
        "execution_generation_id",
        "candidate_identity_sha256",
        "controller_identity_sha256",
        "candidate_trace_sha256",
        "capture_contract_sha256",
        "receipt_sink_policy_sha256",
        "capture_ready_callsite_sha256",
    ],
    "controller_reauthentication_inputs": [
        "candidate_pidfd_identity_sha256",
        "candidate_starttime",
        "candidate_trace_state_sha256",
        "ready_received_monotonic_ns",
    ],
    "fixed_structural_fields": {
        "magic": "T4CSRDY1",
        "flags_u32": 31,
        "task_count_u32": 1,
        "ready_sequence_u64": "1",
        "terminal_control_u64": "65548",
        "control_page_extent_u64": "4096",
        "evidence_page_extent_u64": "4096",
        "plan_extent_u64": "528384",
        "reserved_tail_bytes": 16,
        "reserved_tail_value": "ZERO",
        "rights_count": 0,
        "credentials_cmsg_count": 1,
    },
    "candidate_terminal_claim_fields": CANDIDATE_TERMINAL_CLAIM_FIELDS,
    "terminal_state_digest_domain": "tetra.control-seal.terminal-state.v1\0",
    "terminal_state_digest_preimage": [
        "DOMAIN",
        "TERMINAL_CONTROL_U64LE",
        "MEMORY_ROOT_GENERATION_U64LE",
        "LIFECYCLE_GENERATION_U64LE",
        "TERMINAL_EVIDENCE_SEQUENCE_U64LE",
        "TERMINAL_DEADLINE_MONOTONIC_NS_U64LE",
        "CONTROL_PAGE_SHA32",
        "EVIDENCE_PAGE_SHA32",
        "PLAN_EXTENT_SHA32",
    ],
    "terminal_deadline_remaining_max_ns_u64": "30000000000",
    "pre_accept_check_order": [
        "RECEIVE_ONE_EXACT_ZERO_RIGHTS_CREDENTIALLED_PACKET",
        "PARSE_FIXED_READY_WIRE",
        "RECOMPUTE_READY_SHA256",
        "COMPARE_CONTROLLER_HELD_IDENTITY_TRACE_CONTRACT_POLICY_AND_CALLSITE",
        "REAUTHENTICATE_CURRENT_PIDFD_START_AND_TRACE_STATE",
        "RECOMPUTE_TERMINAL_STATE_DIGEST_FROM_READY_FIELDS",
        "REQUIRE_DEADLINE_NONZERO_UNEXPIRED_NO_WRAP_AND_REMAINING_LE_30S",
        "SEND_ONE_EXACT_ZERO_RIGHTS_READY_ACCEPTED",
    ],
    "pre_accept_dynamic_claim_equality": "FORBIDDEN",
    "pre_accept_target_memory_read": "FORBIDDEN",
    "candidate_claim_as_controller_expectation": "FORBIDDEN",
    "accepted_meaning": "AUTHENTICATED_BOUNDED_TERMINAL_CLAIM",
    "accepted_not_page_content_proof": True,
    "accepted_not_promotion": True,
    "sensitive_object_creation_boundary": "AFTER_CAPTURE_READY_ACCEPTED",
    "promotion_boundary": "AFTER_S3_TWO_PASS_AND_L11_INDEPENDENT_REPLAY",
    "wire_change": "PROFILE_ONLY_READY_AND_ACCEPTED_WIRE_UNCHANGED",
}

CAPTURE_READY_REPLAY_PROFILE = {
    "name": "ControlSealCaptureReadyReplayV1",
    "abi": 1,
    "authority_profile": "ControlSealCaptureReadyAuthorityV1",
    "ready_wire_source": "EXACT_512_BYTES_FROM_CAPTURE_READY_HEX",
    "ready_wire_digest_field": "capture_ready_sha256",
    "ready_accepted_digest_source": "EXACT_CAPTURE_READY_ACCEPTED_V1",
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
        "L11_TERMINAL_DEADLINE",
        "BOOTSTRAP_ENVELOPE",
        "S3_TERMINAL_DEADLINE",
    ],
    "ready_digest_equality_chain": [
        "CAPTURE_READY_V1",
        "CAPTURE_READY_ACCEPTED_V1",
        "L11",
        "S3",
        "X3",
        "Y2",
        "V3",
    ],
    "replay_order": [
        "DECODE_EXACT_READY_HEX",
        "PARSE_FIXED_READY_WIRE",
        "RECOMPUTE_READY_SHA256",
        "REPLAY_L11_KERNEL_IDENTITY_TRACE_AND_TIMING",
        "REQUIRE_TWO_CAPTURE_PASSES_BYTE_IDENTICAL",
        "RECOMPUTE_THREE_EXTENT_DIGESTS_FOR_BOTH_PASSES",
        "COMPARE_READY_DIGEST_CLAIMS_TO_ALL_SIX_PASS_DIGESTS",
        "PARSE_TWO_MAPS_SNAPSHOTS_AND_COMPARE_BASES_AND_EXTENTS",
        "PARSE_CAPTURED_TERMINAL_STATE_FIELDS",
        "RECOMPUTE_TERMINAL_STATE_V1",
        "COMPARE_DEADLINE_EQUALITY_AND_TIME_BOUNDS",
        "COMPARE_READY_DIGEST_THROUGH_ACCEPTED_L11_S3_X3_Y2_V3",
        "ALLOW_TECHNICAL_PROMOTION_ONLY_AFTER_ALL_EQUALITIES",
    ],
    "candidate_claim_as_preaccept_controller_authority": "FORBIDDEN",
    "digest_only_ready": "FORBIDDEN",
    "producer_rebuilt_ready": "FORBIDDEN",
    "producer_verdict": "FORBIDDEN",
    "promotion_before_replay": "FORBIDDEN",
    "retry_or_fallback": "FORBIDDEN",
}

READY_IMPLEMENTATION_CLAUSE = (
    " Preserve the exact kernel-received 512-byte CaptureReadyV1 as "
    "capture_ready_hex in L11. Before ReadyAccepted, independently check only "
    "controller-held identity, trace, contract, policy, callsite, pidfd/start "
    "and fixed wire authority. Treat page digests, terminal-state components, "
    "deadline and bases as authenticated candidate claims; copying them into "
    "a controller expectation is forbidden. Recompute their internal "
    "TerminalStateV1 digest and require an unexpired, nonwrapping deadline "
    "with at most 30 seconds remaining. Before any promotion, the independent "
    "validator must replay the exact L11 Ready bytes against both identical S3 "
    "worker capture passes, parsed maps, captured terminal fields, deadline "
    "chain and every Ready digest projection through V3."
)
READY_NEGATIVE_CLAUSE = (
    " Reject a missing, short, long, noncanonical or digest-only Ready wire; "
    "wrong credential, right, fixed byte, identity, trace, contract, policy "
    "or callsite; a zero, expired, wrapped or more-than-30-second remaining "
    "deadline; a malformed TerminalStateV1 preimage; target-memory use to "
    "manufacture pre-accept authority; a candidate claim copied into a "
    "controller expectation; a producer verdict, hidden provider or "
    "undeclared descriptor; unequal capture passes; a page digest, base, "
    "extent, generation, evidence sequence, terminal state or deadline that "
    "differs from independent S3 replay; a Ready digest mismatch through "
    "Accepted/L11/S3/X3/Y2/V3; promotion before replay; an old C14/L10 "
    "profile; or any C15/L11 replay mismatch."
)
READY_DONE_SUFFIX = (
    " ControlSealCaptureReadyAuthorityV1 makes pre-accept authority honest: "
    "dynamic terminal values are authenticated claims, not invented "
    "controller expectations. L11 preserves the exact Ready wire, and the "
    "independent validator accepts technical promotion only after both S3 "
    "capture passes, maps, terminal fields, deadlines and downstream digest "
    "projections replay exactly."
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

SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v81"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v81"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v81.json",
    "docs/contracts/release/v1-roadmap-task-io.v81.json",
    "docs/contracts/release/v1-external-capabilities.v80.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v80.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v81.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v81.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v83.json",
    "docs/contracts/release/v1-roadmap-coverage.v81.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v80.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v81.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v80.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v79.json",
    (
        "docs/plans/2026-08-21-tetra-v1-product-orchestration-v81-"
        "v1-042s-ready-authority-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v81.json",
    "docs/contracts/release/v1-authority-manifest.v81.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V80_POINTER,
    "scripts/release/v1_0/product_orchestration_v80.py",
    "scripts/release/v1_0/validate-v1-roadmap-v80.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v80_v1_042s_candidate_callsite_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v81.py",
    "scripts/release/v1_0/validate-v1-roadmap-v81.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v81_v1_042s_ready_authority_successor_test.py"
    ),
    DECISION_PATH,
    C14_PATH,
    C15_PATH,
    L10_PATH,
    L11_PATH,
    PRIOR_SUCCESSOR_PATH,
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v81-transaction.json"


def _load_v80_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v80_for_v81", V80_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V80 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V80 = _load_v80_module()
_BASE = _V80._BASE
_PHASE_PROJECTION = _V80._PHASE_PROJECTION
_PATH_REPLACEMENTS = dict(zip(_V80.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V80._json_bytes(value, canonical=canonical)


def _schema_bytes(value: dict[str, Any]) -> bytes:
    return (json.dumps(value, ensure_ascii=False, indent=2) + "\n").encode("utf-8")


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V80._load(root, relative)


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
        ("product-orchestration-v80", "product-orchestration-v81"),
        ("tetra.v1.roadmap.task-graph.v80", "tetra.v1.roadmap.task-graph.v81"),
        ("tetra.v1.roadmap.task-io.v80", "tetra.v1.roadmap.task-io.v81"),
        ("tetra.v1.external-capabilities.v79", "tetra.v1.external-capabilities.v80"),
        (
            "tetra.v1.roadmap.evidence-contracts.v79",
            "tetra.v1.roadmap.evidence-contracts.v80",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v80",
            "tetra.v1.roadmap.proof-registry.v81",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v80",
            "tetra.v1.roadmap.proof-case-manifest.v81",
        ),
        ("tetra.v1.roadmap.proof-cases.v80", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v82", "tetra.v1.invalidation-graph.v83"),
        ("tetra.v1.roadmap.coverage.v80", "tetra.v1.roadmap.coverage.v81"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v79",
            "tetra.v1.roadmap.local-output-contract-catalog.v80",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v80",
            "tetra.v1.roadmap-authority-registry.v81",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v79",
            "tetra.v1.roadmap.output-content-registry.v80",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v78",
            "tetra.v1.roadmap.generation-closure.v79",
        ),
        ("tetra.v1.authority-manifest.v80", "tetra.v1.authority-manifest.v81"),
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
    c14 = _load(root, C14_PATH)
    c15 = copy.deepcopy(c14)
    properties = c14["properties"]
    ready_profile = properties.get("capture_ready_profile", {}).get("const", {})
    if READY_AUTHORITY_FIELD in properties:
        raise ValidationFailure("C14 unexpectedly defines Ready authority closure")
    if (
        ready_profile.get("name") != "CaptureReadyV1"
        or ready_profile.get("record_bytes") != 512
    ):
        raise ValidationFailure("C14 CaptureReady wire profile drifted")
    c15["$id"] = "https://tetra.invalid/schema/v1/control-seal-capture-contract.v15"
    c15["title"] = (
        "Tetra v1 trace-isolated control-seal capture contract v15 with "
        "honest CaptureReady authority and deferred independent replay"
    )
    c15["required"] = _insert_required_after(
        c15["required"], "capture_ready_profile", (READY_AUTHORITY_FIELD,)
    )
    c15["properties"] = _insert_mapping_after(
        c15["properties"],
        "capture_ready_profile",
        {READY_AUTHORITY_FIELD: {"const": CAPTURE_READY_AUTHORITY_PROFILE}},
    )
    c15["properties"]["schema"] = {
        "const": "tetra.v1.control-seal-capture-contract.v15"
    }
    c15["properties"]["producer_argv"] = {"const": PRODUCER_ARGV}
    c15["properties"]["validator_argv"] = {"const": VALIDATOR_ARGV}

    l10 = _load(root, L10_PATH)
    l11 = copy.deepcopy(l10)
    if READY_WIRE_FIELD in l10["properties"] or READY_REPLAY_FIELD in l10["properties"]:
        raise ValidationFailure("L10 unexpectedly preserves exact Ready replay")
    l11["$id"] = (
        "https://tetra.invalid/schema/v1/"
        "control-seal-evidence-launch-receipt.v11"
    )
    l11["title"] = (
        "Tetra v1 control-seal evidence launch receipt v11 with exact "
        "CaptureReady wire preservation and deferred replay"
    )
    l11["required"] = _insert_required_after(
        l11["required"],
        "capture_ready_sha256",
        (READY_WIRE_FIELD, READY_REPLAY_FIELD),
    )
    l11["properties"] = _insert_mapping_after(
        l11["properties"],
        "capture_ready_sha256",
        {
            READY_WIRE_FIELD: {
                "type": "string",
                "pattern": "^[0-9a-f]{1024}$",
            },
            READY_REPLAY_FIELD: {"const": CAPTURE_READY_REPLAY_PROFILE},
        },
    )
    l11["properties"]["schema"] = {
        "const": "tetra.v1.control-seal-evidence-launch-receipt.v11"
    }
    return {C15_PATH: _schema_bytes(c15), L11_PATH: _schema_bytes(l11)}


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
    return _V80._authority_read_path(locator)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    return _V80._descendants(nodes, edges, order, source)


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
    _V80._regenerate_input_family(generation)


def _repair_capture_ready_authority(generation: dict[str, Any]) -> None:
    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    files = detail["files"]
    anchor = "E:" + PRIOR_SUCCESSOR_PATH
    new_markers = ["E:" + C15_PATH, "E:" + L11_PATH, "E:" + SUCCESSOR_PATH]
    if files.count(anchor) != 1 or any(row in files for row in new_markers):
        raise ValidationFailure("V80 Ready-authority source boundary drifted")
    insert_at = files.index(anchor) + 1
    files[insert_at:insert_at] = new_markers

    implementation = detail["implement"][2]
    if (
        implementation.count(OLD_CHAIN) != 1
        or implementation.count("before C14 consumes its SHA-256") != 1
        or READY_IMPLEMENTATION_CLAUSE in implementation
        or "ControlSealCandidateSinkCallsiteBindingV1" not in implementation
    ):
        raise ValidationFailure("V80 active Ready-authority text drifted")
    detail["implement"][2] = (
        implementation.replace(OLD_CHAIN, ACTIVE_CHAIN)
        .replace("before C14 consumes its SHA-256", "before C15 consumes its SHA-256")
        .replace("exact C14 descriptor-only", "exact C15 descriptor-only")
        .replace("exact C14 runtime-input closure", "exact C15 runtime-input closure")
        .replace("exact C14 candidate ELF", "exact C15 candidate ELF")
        .replace("C14/L10", "C15/L11")
        .replace(" in L10", " in L11")
        + READY_IMPLEMENTATION_CLAUSE
    )

    old_done = detail["done"]
    if (
        "C14/L10/S3/X3/Y2/V3" not in old_done
        or READY_DONE_SUFFIX in old_done
        or "ControlSealCandidateSinkCallsiteBindingV1" not in old_done
    ):
        raise ValidationFailure("V80 Ready done claim drifted")
    detail["done"] = (
        old_done.replace("C14/L10/S3/X3/Y2/V3", ACTIVE_CHAIN)
        .replace("in L10", "in L11")
        .replace("gives L10", "gives L11")
        + READY_DONE_SUFFIX
    )

    old_forbidden = detail["forbidden"]
    if (
        "any C14/L10 replay mismatch" not in old_forbidden
        or READY_NEGATIVE_CLAUSE in old_forbidden
    ):
        raise ValidationFailure("V80 Ready negative contract drifted")
    detail["forbidden"] = (
        old_forbidden.replace("C14/L10", "C15/L11")
        + READY_NEGATIVE_CLAUSE
    )

    task = _io_task(generation["task_io"], TASK_ID)
    for locator in (C15_PATH, L11_PATH, SUCCESSOR_PATH):
        if any(row["locator"] == locator for row in task["paths"]):
            raise ValidationFailure(f"V80 already binds V81 input {locator}")
        task["paths"].append(_authority_read_path(locator))
    task["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))
    if not task["negative_tests"] or task["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V80 task negative contract drifted")
    task["negative_tests"][0] = detail["forbidden"]
    if not task["evidence_requirements"] or task["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V80 task aggregate evidence requirement drifted")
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
        raise ValidationFailure("V80 proof negative contract drifted")
    first_rule["summary"] = detail["forbidden"]
    first_rule["provenance_text_sha256"] = hashlib.sha256(
        detail["forbidden"].encode("utf-8")
    ).hexdigest()

    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if evidence["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V80 evidence negative contract drifted")
    evidence["negative_tests"][0] = detail["forbidden"]
    if evidence["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V80 evidence aggregate requirement drifted")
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
        "generation": "product-orchestration-v81",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V80.load_generation(root)
    _V80.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v81"
    schema_updates = {
        "task_graph": "tetra.v1.roadmap.task-graph.v81",
        "task_io": "tetra.v1.roadmap.task-io.v81",
        "capabilities": "tetra.v1.external-capabilities.v80",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v80",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v81",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v81",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v80"
        ),
    }
    for key, schema in schema_updates.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v81"}
        )
    _repair_capture_ready_authority(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V81 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v83",
        "generation": "product-orchestration-v81",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "CONTROL_SEAL_CAPTURE_READY_AUTHORITY_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_042S_C14_PRE_READY_DYNAMIC_AUTHORITY_SOURCE_ABSENT",
            "observed_failure_codes": [
                "V1_042S_C14_READY_PAGE_AUTHORITY_SOURCE_ABSENT",
                "V1_042S_C14_READY_BASE_AUTHORITY_SOURCE_ABSENT",
                "V1_042S_C14_READY_DEADLINE_AUTHORITY_SOURCE_ABSENT",
                "V1_042S_C14_CANDIDATE_VALUE_EXPECTATION_FALSE_INDEPENDENCE",
                "V1_042S_L10_EXACT_READY_WIRE_REPLAY_ABSENT",
            ],
            "mismatched_task_ids": [TASK_ID],
            "decision_successor_path": SUCCESSOR_PATH,
            "repaired_authority_locators": list(OUTPUT_ORDER),
            "repaired_contract_fields": [
                "control_seal_c15_capture_ready_authority_v1",
                "control_seal_c15_pre_accept_controller_authority_set",
                "control_seal_c15_authenticated_candidate_terminal_claim_set",
                "control_seal_c15_bounded_unexpired_deadline_admission",
                "control_seal_l11_exact_capture_ready_hex",
                "control_seal_l11_capture_ready_replay_v1",
                "control_seal_l11_s3_two_pass_page_equality",
                "control_seal_l11_maps_terminal_deadline_and_digest_replay",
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
        raise ValidationFailure("WK-EXE-02 V81 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        command = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(
                f"{task['task_id']} V81 mutation authority is stale"
            )
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V81 product runner owner path drifted"
            )


def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V81 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V81 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V81 {key} digest closure drifted")

    predecessor = _V80.load_generation(root)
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
        raise ValidationFailure("V81 V1-042S selector delta is not exact")
    expected_delta = (
        input_delta * len(current_families["U02-INPUT"]["operator_bindings"])
    )
    if expected_delta != 9:
        raise ValidationFailure("V81 V1-042S proof-case delta is not nine")
    for task_id, manifest in current_manifests.items():
        expected = len(old_manifests[task_id]["cases"])
        if task_id == TASK_ID:
            expected += expected_delta
        if len(manifest["cases"]) != expected:
            raise ValidationFailure(f"V81 {task_id} proof-case cardinality drifted")
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"] + expected_delta
    ):
        raise ValidationFailure("V81 global proof-case cardinality drifted")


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
        or scoped.get("generation") != "product-orchestration-v81"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V81 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V81 proof input binding drifted: {locator}")
    command = next(
        row
        for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_index = command["argv"].index("--proof-cases") + 1
    if command["argv"][proof_index] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V81 V1-023I command lost scoped registry")


def _validate_runtime_schema(root: Path) -> None:
    _V80._validate_runtime_schema(root)
    if hashlib.sha256((root / C14_PATH).read_bytes()).hexdigest() != C14_SHA256:
        raise ValidationFailure("immutable C14 predecessor drifted")
    if hashlib.sha256((root / L10_PATH).read_bytes()).hexdigest() != L10_SHA256:
        raise ValidationFailure("immutable L10 predecessor drifted")

    rendered = render_contract_sources(root)
    for path, expected in rendered.items():
        if not (root / path).is_file() or (root / path).read_bytes() != expected:
            raise ValidationFailure(f"V81 contract source drifted: {path}")

    c14 = _load(root, C14_PATH)
    c15 = _load(root, C15_PATH)
    c14_properties = c14.get("properties", {})
    c15_properties = c15.get("properties", {})
    retained_c15_drift = [
        name
        for name, value in c14_properties.items()
        if name not in {"schema", "producer_argv", "validator_argv"}
        and c15_properties.get(name) != value
    ]
    authority = c15_properties.get(READY_AUTHORITY_FIELD, {}).get("const")
    if (
        c15.get("$schema") != c14.get("$schema")
        or c15.get("$id")
        != "https://tetra.invalid/schema/v1/control-seal-capture-contract.v15"
        or c15.get("title")
        != (
            "Tetra v1 trace-isolated control-seal capture contract v15 with "
            "honest CaptureReady authority and deferred independent replay"
        )
        or c15.get("type") != "object"
        or c15.get("additionalProperties") is not False
        or c15.get("$defs") != c14.get("$defs")
        or set(c15.get("required", [])) != set(c15_properties)
        or set(c15.get("required", [])) - set(c14.get("required", []))
        != {READY_AUTHORITY_FIELD}
        or set(c15_properties) - set(c14_properties)
        != {READY_AUTHORITY_FIELD}
        or retained_c15_drift
        or c15_properties.get("schema", {}).get("const")
        != "tetra.v1.control-seal-capture-contract.v15"
        or c15_properties.get("producer_argv", {}).get("const") != PRODUCER_ARGV
        or c15_properties.get("validator_argv", {}).get("const") != VALIDATOR_ARGV
        or authority != CAPTURE_READY_AUTHORITY_PROFILE
        or authority.get("candidate_terminal_claim_fields")
        != CANDIDATE_TERMINAL_CLAIM_FIELDS
        or authority.get("pre_accept_dynamic_claim_equality") != "FORBIDDEN"
        or authority.get("pre_accept_target_memory_read") != "FORBIDDEN"
        or authority.get("candidate_claim_as_controller_expectation") != "FORBIDDEN"
        or authority.get("accepted_meaning")
        != "AUTHENTICATED_BOUNDED_TERMINAL_CLAIM"
        or authority.get("accepted_not_page_content_proof") is not True
        or authority.get("accepted_not_promotion") is not True
        or authority.get("terminal_deadline_remaining_max_ns_u64")
        != "30000000000"
        or authority.get("promotion_boundary")
        != "AFTER_S3_TWO_PASS_AND_L11_INDEPENDENT_REPLAY"
    ):
        raise ValidationFailure("C15 CaptureReady authority schema drifted")

    l10 = _load(root, L10_PATH)
    l11 = _load(root, L11_PATH)
    l10_properties = l10.get("properties", {})
    l11_properties = l11.get("properties", {})
    retained_l11_drift = [
        name
        for name, value in l10_properties.items()
        if name != "schema" and l11_properties.get(name) != value
    ]
    replay = l11_properties.get(READY_REPLAY_FIELD, {}).get("const")
    if (
        l11.get("$schema") != l10.get("$schema")
        or l11.get("$id")
        != (
            "https://tetra.invalid/schema/v1/"
            "control-seal-evidence-launch-receipt.v11"
        )
        or l11.get("title")
        != (
            "Tetra v1 control-seal evidence launch receipt v11 with exact "
            "CaptureReady wire preservation and deferred replay"
        )
        or l11.get("type") != "object"
        or l11.get("additionalProperties") is not False
        or l11.get("$defs") != l10.get("$defs")
        or set(l11.get("required", [])) != set(l11_properties)
        or set(l11.get("required", [])) - set(l10.get("required", []))
        != {READY_WIRE_FIELD, READY_REPLAY_FIELD}
        or set(l11_properties) - set(l10_properties)
        != {READY_WIRE_FIELD, READY_REPLAY_FIELD}
        or retained_l11_drift
        or l11_properties.get("schema", {}).get("const")
        != "tetra.v1.control-seal-evidence-launch-receipt.v11"
        or l11_properties.get(READY_WIRE_FIELD)
        != {"type": "string", "pattern": "^[0-9a-f]{1024}$"}
        or replay != CAPTURE_READY_REPLAY_PROFILE
        or replay.get("ready_wire_source")
        != "EXACT_512_BYTES_FROM_CAPTURE_READY_HEX"
        or replay.get("independent_capture_source")
        != "EXACT_S3_STOPPED_WORKER_TWO_PASS_BYTES_AND_PROC_METADATA"
        or replay.get("candidate_claim_as_preaccept_controller_authority")
        != "FORBIDDEN"
        or replay.get("digest_only_ready") != "FORBIDDEN"
        or replay.get("producer_rebuilt_ready") != "FORBIDDEN"
        or replay.get("producer_verdict") != "FORBIDDEN"
        or replay.get("promotion_before_replay") != "FORBIDDEN"
    ):
        raise ValidationFailure("L11 CaptureReady replay schema drifted")


def _validate_successor_contract(
    root: Path, generation: dict[str, Any]
) -> None:
    _validate_runtime_schema(root)
    new_locators = {C15_PATH, L11_PATH, SUCCESSOR_PATH}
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
        raise ValidationFailure("V81 successor input task set is not exact")

    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    implementation = detail["implement"][2]
    if (
        any(
            "E:" + path not in detail["files"]
            for path in (
                C14_PATH,
                C15_PATH,
                L10_PATH,
                L11_PATH,
                PRIOR_SUCCESSOR_PATH,
                SUCCESSOR_PATH,
            )
        )
        or ACTIVE_CHAIN not in implementation
        or OLD_CHAIN in implementation
        or "before C14 consumes its SHA-256" in implementation
        or "before C15 consumes its SHA-256" not in implementation
        or "ControlSealCandidateSinkCallsiteBindingV1" not in implementation
        or READY_IMPLEMENTATION_CLAUSE not in implementation
        or READY_NEGATIVE_CLAUSE not in detail["forbidden"]
        or READY_DONE_SUFFIX not in detail["done"]
        or ACTIVE_CHAIN not in detail["done"]
    ):
        raise ValidationFailure("V81 V1-042S authored Ready closure drifted")

    task = _io_task(generation["task_io"], TASK_ID)
    paths = {row["locator"]: row for row in task["paths"]}
    for locator in new_locators:
        if paths.get(locator) != _authority_read_path(locator):
            raise ValidationFailure(f"V81 task input drifted: {locator}")
    if not task["negative_tests"] or task["negative_tests"][0] != detail["forbidden"]:
        raise ValidationFailure("V81 task negative contract drifted")

    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    read_inputs = sorted(
        [row["locator"] for row in task["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    if any(row["input_locator_ids"] != read_inputs for row in proof["done_claims"]):
        raise ValidationFailure("V81 proof input closure drifted")
    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if (
        evidence["negative_tests"][0] != detail["forbidden"]
        or task["evidence_requirements"][-1] != detail["done"]
        or evidence["evidence_requirements"][-1] != detail["done"]
    ):
        raise ValidationFailure("V81 proof/evidence text projection drifted")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V80_POINTER).read_bytes()).hexdigest() != V80_POINTER_SHA256:
        raise ValidationFailure("immutable Product V80 predecessor drift")
    if generation.get("generation") != "product-orchestration-v81":
        raise ValidationFailure("V81 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v81",
        "task_io": "tetra.v1.roadmap.task-io.v81",
        "capabilities": "tetra.v1.external-capabilities.v80",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v80",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v81",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v81",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v80"
        ),
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V81 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v81":
            raise ValidationFailure(f"V81 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old
        for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V80 authority locator remains: " + ", ".join(stale)
        )
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    _validate_successor_contract(root, generation)
    try:
        _V80._V79._V78._V77._V76._V75._V74._V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._validate_repair(
            generation
        )
        _V80._V79._V78._V77._V76._V75._V74._V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._V63._validate_affected_tasks(
            generation
        )
        _V80._V79._V78._V77._V76._V75._V74._V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._V63._V62._validate_v1_042_contract(
            generation
        )
    except RuntimeError as error:
        raise ValidationFailure(str(error)) from error

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v83"
        or invalidation.get("generation") != "product-orchestration-v81"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "CONTROL_SEAL_CAPTURE_READY_AUTHORITY_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_042S_C14_PRE_READY_DYNAMIC_AUTHORITY_SOURCE_ABSENT"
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
        raise ValidationFailure("V81 successor invalidation closure mismatch")
    for retained in (
        "V1-023I#implementation",
        "V1-032R#implementation",
        "V1-040#implementation",
        "V1-041#implementation",
        "V1-042#implementation",
        "V1-076A#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V81 invalidated retained phase {retained}")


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
        "# Tetra v1 Product Orchestration V81 CaptureReady authority repair\n\n"
        "V81 preserves immutable V80 and completed work outside the V1-042S "
        "descendant closure. C15 separates controller-held pre-accept facts "
        "from authenticated candidate terminal claims. L11 preserves the "
        "exact Ready wire and requires independent replay against both S3 "
        "capture passes, maps, terminal fields, deadline equality and every "
        "downstream digest before technical promotion. C14, L10 and all prior "
        "manifests remain immutable historical inputs.\n"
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
            "schema": "tetra.v1.roadmap-authority-registry.v81",
            "generation": "product-orchestration-v81",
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
            "schema": "tetra.v1.roadmap.output-content-registry.v80",
            "generation": "product-orchestration-v81",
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
            "schema": "tetra.v1.roadmap.generation-closure.v79",
            "generation": "product-orchestration-v81",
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
        b"tetra-product-orchestration-v81\0"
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
            "schema": "tetra.v1.authority-manifest.v81",
            "manifest_version": 81,
            "generation": "product-orchestration-v81",
            "active": True,
            "predecessor": {
                "path": V80_POINTER,
                "sha256": V80_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V81 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V81 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V81 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V81 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V80._matches_output(path, expected)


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
                "authoritative V81 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V81 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v81-stage-", dir=root))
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
                "published V81 member differs: " + ", ".join(stale)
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
            "Product Orchestration V81 CaptureReady authority successor renderer"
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
        print(f"product-orchestration-v81: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
