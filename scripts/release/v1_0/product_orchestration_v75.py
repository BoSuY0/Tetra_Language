#!/usr/bin/env python3
"""Publish V75 with the exact V1-042S pre-trace launch context."""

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
    """The V75 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V74_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v74.py"
V74_POINTER = "docs/contracts/release/v1-authority-manifest.v74.json"
V74_POINTER_SHA256 = (
    "a22cc70f870259426fdf11119aa4d0b701d512d32ba9872178820120719bd256"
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
    "control_seal_execution_identity_closure_successor_v1.md"
)
SUCCESSOR_PATH = (
    "docs/architecture/"
    "control_seal_pre_trace_launch_context_successor_v1.md"
)
C8_PATH = "docs/contracts/release/control-seal-capture-contract.v8.schema.json"
C8_SHA256 = "7f1f2a869dd52a32552cc5f633e1c78a7a06e33580cb51ec5dc2a20703f3d0af"
C9_PATH = "docs/contracts/release/control-seal-capture-contract.v9.schema.json"
L4_PATH = (
    "docs/contracts/release/control-seal-evidence-launch-receipt.v4.schema.json"
)
L4_SHA256 = "329e3f5c38bfe1fd8f300a9235ff2c0d51fee5056e406c1884e96eb87cd5280b"
L5_PATH = (
    "docs/contracts/release/control-seal-evidence-launch-receipt.v5.schema.json"
)

OLD_CHAIN = "C8->L4->S3->X3->Y2->V3"
ACTIVE_CHAIN = "C9->L5->S3->X3->Y2->V3"
CONTEXT_DIGEST_FIELDS = (
    "controller_identity_sha256",
    "receipt_sink_policy_sha256",
    "capture_ready_callsite_sha256",
)
CONTEXT_PROFILE_FIELDS = (
    "pre_trace_launch_context_profile",
    "final_elf_set_profile",
)
CONTEXT_FIELDS = (*CONTEXT_DIGEST_FIELDS, *CONTEXT_PROFILE_FIELDS)

PRE_TRACE_LAUNCH_CONTEXT_PROFILE = {
    "name": "ControlSealPreTraceLaunchContextV1",
    "abi": 1,
    "record_bytes": 256,
    "magic": "T4CSLCX1",
    "flags_u32": 15,
    "flag_bits": {
        "NO_RIGHTS": 0,
        "KERNEL_CREDENTIAL_REQUIRED": 1,
        "IMMUTABLE_CONTEXT": 2,
        "HELLO_ECHO_REQUIRED": 3,
    },
    "roles": {"CANDIDATE": 5, "WORKER": 6},
    "sequences": {"CANDIDATE": 0, "WORKER": 1},
    "layout": [
        {"offset": 0, "type": "u8[8]", "name": "magic:T4CSLCX1"},
        {"offset": 8, "type": "u32", "name": "abi:1"},
        {"offset": 12, "type": "u32", "name": "bytes:256"},
        {"offset": 16, "type": "u32", "name": "image_role"},
        {"offset": 20, "type": "u32", "name": "flags:0x0f"},
        {"offset": 24, "type": "u64", "name": "sequence"},
        {"offset": 32, "type": "u8[32]", "name": "attempt_binding_sha256"},
        {"offset": 64, "type": "u8[32]", "name": "execution_generation_id"},
        {"offset": 96, "type": "u8[32]", "name": "role_elf_sha256"},
        {"offset": 128, "type": "u8[32]", "name": "controller_identity_sha256"},
        {"offset": 160, "type": "u8[32]", "name": "capture_contract_sha256"},
        {"offset": 192, "type": "u8[32]", "name": "receipt_sink_policy_sha256"},
        {"offset": 224, "type": "u8[32]", "name": "capture_ready_callsite_sha256"},
    ],
    "context_digest_domain": (
        "tetra.control-seal.pre-trace-launch-context.v1\0"
    ),
    "context_pair_digest_domain": (
        "tetra.control-seal.pre-trace-launch-context-pair.v1\0"
    ),
    "controller_to_child_packet_order": [
        "CANDIDATE_CONTEXT",
        "WORKER_CONTEXT",
        "CANDIDATE_HELLO",
        "WORKER_HELLO",
    ],
    "rights_count": 0,
    "credentials_cmsg_count": 1,
    "receive_flags": "MSG_CMSG_CLOEXEC",
    "child_attempt_source": "EXACT_CONTEXT_OFFSET_32",
    "child_environment": "EMPTY",
    "child_argv": "ROLE_NAME_ONLY",
    "path_fallback": "FORBIDDEN",
    "embedded_attempt_fallback": "FORBIDDEN",
    "retry_count": 0,
}

FINAL_ELF_SET_PROFILE = {
    "name": "ControlSealFinalELFSetV2",
    "abi": 2,
    "role_count": 3,
    "role_order": ["CANDIDATE:5", "WORKER:6", "CONTROLLER:7"],
    "digest_domain": "tetra.control-seal.final-elf-set.v2\0",
    "digest_preimage": [
        "u32le(3)",
        "u32le(5)",
        "candidate_elf_sha256",
        "u32le(6)",
        "worker_elf_sha256",
        "u32le(7)",
        "controller_elf_sha256",
    ],
    "repeated_role_images": "ALLOWED_BUT_NOT_COLLAPSED",
    "distinct_role_images": "ALLOWED",
    "role_substitution": "FORBIDDEN",
    "path_input": "FORBIDDEN",
    "opaque_assertion": "FORBIDDEN",
}

LAUNCH_CONTEXT_IMPLEMENTATION_CLAUSE = (
    " Before either child emits TetraTraceHelloV1, send the exact zero-rights "
    "ControlSealPreTraceLaunchContextV1 records in candidate then worker "
    "order. Each child must authenticate the kernel controller credential, "
    "validate every C9 field, and derive its Hello attempt only from the "
    "256-byte context. Preserve both contexts, both exact Hellos, credentials, "
    "ordered monotonic observations, zero retry count and their binary roots "
    "in L5 for independent replay. Recompute ControlSealFinalELFSetV2 from "
    "the exact ordered candidate, worker and controller descriptor bytes; "
    "copy that one role-labelled digest through the manifest, three policies, "
    "compiler receipt and final receipt."
)
LAUNCH_CONTEXT_NEGATIVE_CLAUSE = (
    " Reject a child Hello before its exact pre-trace context; a missing, "
    "short, long, reordered, retried, rights-bearing, uncredentialled or "
    "noncanonical context; role, sequence, attempt, generation, role-ELF, "
    "controller, contract, sink-policy or callsite drift; argv, environment, "
    "path, embedded-attempt or hidden-provider fallback; an L5 context, Hello, "
    "credential, time or digest mismatch; an opaque, unordered, collapsed, "
    "old-domain or role-substituted final ELF set; or a manifest, policy or "
    "receipt that does not copy the recomputed ControlSealFinalELFSetV2 digest."
)

PRODUCER_ARGV = [
    "tetra-control-seal-capture-v9",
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
    "tetra-control-seal-verify-v9",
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

L5_ADDITIONS = {
    "candidate_launch_context_hex": {
        "type": "string", "pattern": "^[0-9a-f]{512}$"
    },
    "candidate_launch_context_sha256": {
        "$ref": "roadmap-execution-kernel#/$defs/Sha256"
    },
    "worker_launch_context_hex": {
        "type": "string", "pattern": "^[0-9a-f]{512}$"
    },
    "worker_launch_context_sha256": {
        "$ref": "roadmap-execution-kernel#/$defs/Sha256"
    },
    "launch_context_pair_sha256": {
        "$ref": "roadmap-execution-kernel#/$defs/Sha256"
    },
    "launch_context_exchange_order": {
        "const": [
            "CANDIDATE_CONTEXT",
            "WORKER_CONTEXT",
            "CANDIDATE_HELLO",
            "WORKER_HELLO",
        ]
    },
    "launch_context_rights_counts": {"const": [0, 0]},
    "launch_context_credentials_cmsg_counts": {"const": [1, 1]},
    "launch_context_receive_flags": {
        "const": ["MSG_CMSG_CLOEXEC", "MSG_CMSG_CLOEXEC"]
    },
    "candidate_launch_context_sent_monotonic_ns_u64": {
        "allOf": [
            {"$ref": "roadmap-execution-kernel#/$defs/SemanticU64"},
            {"not": {"const": "0"}},
        ]
    },
    "candidate_trace_hello_received_monotonic_ns_u64": {
        "allOf": [
            {"$ref": "roadmap-execution-kernel#/$defs/SemanticU64"},
            {"not": {"const": "0"}},
        ]
    },
    "worker_launch_context_sent_monotonic_ns_u64": {
        "allOf": [
            {"$ref": "roadmap-execution-kernel#/$defs/SemanticU64"},
            {"not": {"const": "0"}},
        ]
    },
    "worker_trace_hello_received_monotonic_ns_u64": {
        "allOf": [
            {"$ref": "roadmap-execution-kernel#/$defs/SemanticU64"},
            {"not": {"const": "0"}},
        ]
    },
    "launch_context_retry_count": {"const": 0},
    "candidate_trace_hello_hex": {
        "type": "string", "pattern": "^[0-9a-f]{128}$"
    },
    "candidate_trace_hello_sha256": {
        "$ref": "roadmap-execution-kernel#/$defs/Sha256"
    },
    "worker_trace_hello_hex": {
        "type": "string", "pattern": "^[0-9a-f]{128}$"
    },
    "worker_trace_hello_sha256": {
        "$ref": "roadmap-execution-kernel#/$defs/Sha256"
    },
    "candidate_trace_hello_credential_pid": {
        "type": "integer", "minimum": 1, "maximum": 4294967295
    },
    "candidate_trace_hello_credential_uid": {
        "type": "integer", "minimum": 0, "maximum": 4294967295
    },
    "candidate_trace_hello_credential_gid": {
        "type": "integer", "minimum": 0, "maximum": 4294967295
    },
    "worker_trace_hello_credential_pid": {
        "type": "integer", "minimum": 1, "maximum": 4294967295
    },
    "worker_trace_hello_credential_uid": {
        "type": "integer", "minimum": 0, "maximum": 4294967295
    },
    "worker_trace_hello_credential_gid": {
        "type": "integer", "minimum": 0, "maximum": 4294967295
    },
}

SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v75"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v75"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v75.json",
    "docs/contracts/release/v1-roadmap-task-io.v75.json",
    "docs/contracts/release/v1-external-capabilities.v74.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v74.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v75.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v75.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v77.json",
    "docs/contracts/release/v1-roadmap-coverage.v75.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v74.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v75.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v74.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v73.json",
    (
        "docs/plans/2026-08-21-tetra-v1-product-orchestration-v75-"
        "v1-042s-pre-trace-launch-context-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v75.json",
    "docs/contracts/release/v1-authority-manifest.v75.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V74_POINTER,
    "scripts/release/v1_0/product_orchestration_v74.py",
    "scripts/release/v1_0/validate-v1-roadmap-v74.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v74_v1_042s_execution_identity_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v75.py",
    "scripts/release/v1_0/validate-v1-roadmap-v75.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v75_v1_042s_launch_context_successor_test.py"
    ),
    DECISION_PATH,
    C8_PATH,
    C9_PATH,
    L4_PATH,
    L5_PATH,
    PRIOR_SUCCESSOR_PATH,
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v75-transaction.json"


def _load_v74_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v74_for_v75", V74_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V74 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V74 = _load_v74_module()
_BASE = _V74._BASE
_PHASE_PROJECTION = _V74._PHASE_PROJECTION
_PATH_REPLACEMENTS = dict(zip(_V74.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V74._json_bytes(value, canonical=canonical)


def _schema_bytes(value: dict[str, Any]) -> bytes:
    return (json.dumps(value, ensure_ascii=False, indent=2) + "\n").encode("utf-8")


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V74._load(root, relative)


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
        ("product-orchestration-v74", "product-orchestration-v75"),
        ("tetra.v1.roadmap.task-graph.v74", "tetra.v1.roadmap.task-graph.v75"),
        ("tetra.v1.roadmap.task-io.v74", "tetra.v1.roadmap.task-io.v75"),
        ("tetra.v1.external-capabilities.v73", "tetra.v1.external-capabilities.v74"),
        (
            "tetra.v1.roadmap.evidence-contracts.v73",
            "tetra.v1.roadmap.evidence-contracts.v74",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v74",
            "tetra.v1.roadmap.proof-registry.v75",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v74",
            "tetra.v1.roadmap.proof-case-manifest.v75",
        ),
        ("tetra.v1.roadmap.proof-cases.v74", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v76", "tetra.v1.invalidation-graph.v77"),
        ("tetra.v1.roadmap.coverage.v74", "tetra.v1.roadmap.coverage.v75"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v73",
            "tetra.v1.roadmap.local-output-contract-catalog.v74",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v74",
            "tetra.v1.roadmap-authority-registry.v75",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v73",
            "tetra.v1.roadmap.output-content-registry.v74",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v72",
            "tetra.v1.roadmap.generation-closure.v73",
        ),
        ("tetra.v1.authority-manifest.v74", "tetra.v1.authority-manifest.v75"),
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
    c8 = _load(root, C8_PATH)
    c9 = copy.deepcopy(c8)
    c9["$id"] = "https://tetra.invalid/schema/v1/control-seal-capture-contract.v9"
    c9["title"] = (
        "Tetra v1 trace-isolated control-seal capture contract v9 with "
        "pre-trace child context and ordered final ELF-set closure"
    )
    c9["required"] = _insert_required_after(
        c9["required"], "controller_elf_sha256", CONTEXT_FIELDS
    )
    c9_additions: dict[str, Any] = {
        **{
            field: {"$ref": "roadmap-execution-kernel#/$defs/Sha256"}
            for field in CONTEXT_DIGEST_FIELDS
        },
        "pre_trace_launch_context_profile": {
            "const": PRE_TRACE_LAUNCH_CONTEXT_PROFILE
        },
        "final_elf_set_profile": {"const": FINAL_ELF_SET_PROFILE},
    }
    c9["properties"] = _insert_mapping_after(
        c9["properties"], "controller_elf_sha256", c9_additions
    )
    c9["properties"]["schema"] = {
        "const": "tetra.v1.control-seal-capture-contract.v9"
    }
    c9["properties"]["producer_argv"] = {"const": PRODUCER_ARGV}
    c9["properties"]["validator_argv"] = {"const": VALIDATOR_ARGV}

    l4 = _load(root, L4_PATH)
    l5 = copy.deepcopy(l4)
    l5["$id"] = (
        "https://tetra.invalid/schema/v1/"
        "control-seal-evidence-launch-receipt.v5"
    )
    l5["title"] = (
        "Tetra v1 control-seal evidence launch receipt v5 with pre-trace "
        "launch-context and exact Hello replay"
    )
    l5_fields = tuple(L5_ADDITIONS)
    l5["required"] = _insert_required_after(
        l5["required"], "capture_contract_sha256", l5_fields
    )
    l5["properties"] = _insert_mapping_after(
        l5["properties"], "capture_contract_sha256", L5_ADDITIONS
    )
    l5["properties"]["schema"] = {
        "const": "tetra.v1.control-seal-evidence-launch-receipt.v5"
    }
    return {C9_PATH: _schema_bytes(c9), L5_PATH: _schema_bytes(l5)}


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
    return _V74._authority_read_path(locator)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    return _V74._descendants(nodes, edges, order, source)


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
    _V74._V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._V63._regenerate_input_family(
        generation, TASK_ID
    )


def _repair_launch_context(generation: dict[str, Any]) -> None:
    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    files = detail["files"]
    anchor = "E:" + PRIOR_SUCCESSOR_PATH
    new_markers = ["E:" + C9_PATH, "E:" + L5_PATH, "E:" + SUCCESSOR_PATH]
    if files.count(anchor) != 1 or any(row in files for row in new_markers):
        raise ValidationFailure("V74 launch-context source boundary drifted")
    insert_at = files.index(anchor) + 1
    files[insert_at:insert_at] = new_markers

    implementation = detail["implement"][2]
    old_boundary = (
        "Use the exact C8 descriptor-only runtime-input, output-envelope "
        "and execution-identity closure."
    )
    new_boundary = (
        "Use the exact C9 descriptor-only runtime-input, output-envelope, "
        "execution-identity, pre-trace launch-context and ordered final-ELF-set "
        "closure."
    )
    if (
        implementation.count(OLD_CHAIN) != 1
        or implementation.count("before C8 consumes its SHA-256") != 1
        or implementation.count(old_boundary) != 1
        or LAUNCH_CONTEXT_IMPLEMENTATION_CLAUSE in implementation
    ):
        raise ValidationFailure("V74 active launch-context text drifted")
    detail["implement"][2] = (
        implementation.replace(OLD_CHAIN, ACTIVE_CHAIN)
        .replace("before C8 consumes its SHA-256", "before C9 consumes its SHA-256")
        .replace(old_boundary, new_boundary)
        + LAUNCH_CONTEXT_IMPLEMENTATION_CLAUSE
    )

    old_done = detail["done"]
    done_suffix = (
        " ControlSealPreTraceLaunchContextV1 gives each child every immutable "
        "pre-Hello value through its sole fd3 channel, and L5 preserves the "
        "exact ordered contexts, Hellos, credentials and timing for replay. "
        "ControlSealFinalELFSetV2 binds the ordered candidate, worker and "
        "controller descriptor bytes without an opaque set assertion."
    )
    if old_done.count("C8/L4/S3/X3/Y2/V3") != 1 or done_suffix in old_done:
        raise ValidationFailure("V74 C8/L4 done claim drifted")
    detail["done"] = old_done.replace(
        "C8/L4/S3/X3/Y2/V3", "C9/L5/S3/X3/Y2/V3"
    ) + done_suffix
    old_forbidden = detail["forbidden"]
    if LAUNCH_CONTEXT_NEGATIVE_CLAUSE in old_forbidden:
        raise ValidationFailure("V74 launch-context negative contract drifted")
    detail["forbidden"] = old_forbidden + LAUNCH_CONTEXT_NEGATIVE_CLAUSE

    task = _io_task(generation["task_io"], TASK_ID)
    for locator in (C9_PATH, L5_PATH, SUCCESSOR_PATH):
        if any(row["locator"] == locator for row in task["paths"]):
            raise ValidationFailure(f"V74 already binds V75 input {locator}")
        task["paths"].append(_authority_read_path(locator))
    task["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))
    if not task["negative_tests"] or task["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V74 task negative contract drifted")
    task["negative_tests"][0] = detail["forbidden"]
    if not task["evidence_requirements"] or task["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V74 task aggregate evidence requirement drifted")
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
        raise ValidationFailure("V74 proof negative contract drifted")
    first_rule["summary"] = detail["forbidden"]
    first_rule["provenance_text_sha256"] = hashlib.sha256(
        detail["forbidden"].encode("utf-8")
    ).hexdigest()

    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if evidence["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V74 evidence negative contract drifted")
    evidence["negative_tests"][0] = detail["forbidden"]
    if evidence["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V74 evidence aggregate requirement drifted")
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
        "generation": "product-orchestration-v75",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V74.load_generation(root)
    _V74.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v75"
    schema_updates = {
        "task_graph": "tetra.v1.roadmap.task-graph.v75",
        "task_io": "tetra.v1.roadmap.task-io.v75",
        "capabilities": "tetra.v1.external-capabilities.v74",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v74",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v75",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v75",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v74"
        ),
    }
    for key, schema in schema_updates.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v75"}
        )
    _repair_launch_context(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V75 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v77",
        "generation": "product-orchestration-v75",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": (
                "CONTROL_SEAL_PRE_TRACE_LAUNCH_CONTEXT_SUCCESSOR_V1"
            ),
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": (
                "V1_042S_C8_CHILD_ATTEMPT_CONTEXT_AND_FINAL_ELF_SET_UNSOURCED"
            ),
            "observed_failure_codes": [
                "V1_042S_C8_CHILD_ATTEMPT_SOURCE_ABSENT",
                "V1_042S_C8_CAPTURE_READY_CONTEXT_SOURCE_ABSENT",
                "V1_042S_L4_PRE_TRACE_CONTEXT_REPLAY_ABSENT",
                "V1_042S_SECCOMP_FINAL_ELF_SET_PREIMAGE_ABSENT",
                "V1_042S_HIDDEN_CHILD_INPUT_FORBIDDEN",
            ],
            "mismatched_task_ids": [TASK_ID],
            "decision_successor_path": SUCCESSOR_PATH,
            "repaired_authority_locators": list(OUTPUT_ORDER),
            "repaired_contract_fields": [
                "control_seal_c9_pre_trace_launch_context",
                "control_seal_c9_child_attempt_source",
                "control_seal_c9_capture_ready_static_context",
                "control_seal_l5_context_and_hello_replay",
                "control_seal_final_elf_set_v2_preimage",
                "control_seal_no_argv_env_path_or_embedded_attempt_fallback",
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
        raise ValidationFailure("WK-EXE-02 V75 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        command = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(
                f"{task['task_id']} V75 mutation authority is stale"
            )
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V75 product runner owner path drifted"
            )


def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V75 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V75 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V75 {key} digest closure drifted")

    predecessor = _V74.load_generation(root)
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
        raise ValidationFailure("V75 V1-042S selector delta is not exact")
    expected_delta = (
        input_delta * len(current_families["U02-INPUT"]["operator_bindings"])
    )
    if expected_delta != 9:
        raise ValidationFailure("V75 V1-042S proof-case delta is not nine")
    for task_id, manifest in current_manifests.items():
        expected = len(old_manifests[task_id]["cases"])
        if task_id == TASK_ID:
            expected += expected_delta
        if len(manifest["cases"]) != expected:
            raise ValidationFailure(f"V75 {task_id} proof-case cardinality drifted")
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"] + expected_delta
    ):
        raise ValidationFailure("V75 global proof-case cardinality drifted")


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
        or scoped.get("generation") != "product-orchestration-v75"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V75 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V75 proof input binding drifted: {locator}")
    command = next(
        row
        for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_index = command["argv"].index("--proof-cases") + 1
    if command["argv"][proof_index] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V75 V1-023I command lost scoped registry")


def _validate_runtime_schema(root: Path) -> None:
    _V74._validate_runtime_schema(root)
    if hashlib.sha256((root / C8_PATH).read_bytes()).hexdigest() != C8_SHA256:
        raise ValidationFailure("immutable C8 predecessor drifted")
    if hashlib.sha256((root / L4_PATH).read_bytes()).hexdigest() != L4_SHA256:
        raise ValidationFailure("immutable L4 predecessor drifted")

    rendered = render_contract_sources(root)
    for path, expected in rendered.items():
        if not (root / path).is_file() or (root / path).read_bytes() != expected:
            raise ValidationFailure(f"V75 contract source drifted: {path}")

    c8 = _load(root, C8_PATH)
    c9 = _load(root, C9_PATH)
    c8_properties = c8.get("properties", {})
    properties = c9.get("properties", {})
    additions = set(CONTEXT_FIELDS)
    retained_drift = [
        name
        for name, value in c8_properties.items()
        if name not in {"schema", "producer_argv", "validator_argv"}
        and properties.get(name) != value
    ]
    digest_schema = {"$ref": "roadmap-execution-kernel#/$defs/Sha256"}
    if (
        c9.get("$schema") != c8.get("$schema")
        or c9.get("$id")
        != "https://tetra.invalid/schema/v1/control-seal-capture-contract.v9"
        or c9.get("title")
        != (
            "Tetra v1 trace-isolated control-seal capture contract v9 with "
            "pre-trace child context and ordered final ELF-set closure"
        )
        or c9.get("type") != "object"
        or c9.get("additionalProperties") is not False
        or c9.get("$defs") != c8.get("$defs")
        or set(c9.get("required", [])) != set(properties)
        or set(c9.get("required", [])) - set(c8.get("required", [])) != additions
        or set(properties) - set(c8_properties) != additions
        or retained_drift
        or properties.get("schema", {}).get("const")
        != "tetra.v1.control-seal-capture-contract.v9"
        or any(properties.get(field) != digest_schema for field in CONTEXT_DIGEST_FIELDS)
        or properties.get("pre_trace_launch_context_profile", {}).get("const")
        != PRE_TRACE_LAUNCH_CONTEXT_PROFILE
        or properties.get("final_elf_set_profile", {}).get("const")
        != FINAL_ELF_SET_PROFILE
        or properties.get("producer_argv", {}).get("const") != PRODUCER_ARGV
        or properties.get("validator_argv", {}).get("const") != VALIDATOR_ARGV
    ):
        raise ValidationFailure("C9 launch-context schema drifted")

    l4 = _load(root, L4_PATH)
    l5 = _load(root, L5_PATH)
    l4_properties = l4.get("properties", {})
    l5_properties = l5.get("properties", {})
    l5_retained_drift = [
        name
        for name, value in l4_properties.items()
        if name != "schema" and l5_properties.get(name) != value
    ]
    if (
        l5.get("$schema") != l4.get("$schema")
        or l5.get("$id")
        != (
            "https://tetra.invalid/schema/v1/"
            "control-seal-evidence-launch-receipt.v5"
        )
        or l5.get("title")
        != (
            "Tetra v1 control-seal evidence launch receipt v5 with pre-trace "
            "launch-context and exact Hello replay"
        )
        or l5.get("type") != "object"
        or l5.get("additionalProperties") is not False
        or l5.get("$defs") != l4.get("$defs")
        or set(l5.get("required", [])) != set(l5_properties)
        or set(l5.get("required", [])) - set(l4.get("required", []))
        != set(L5_ADDITIONS)
        or set(l5_properties) - set(l4_properties) != set(L5_ADDITIONS)
        or l5_retained_drift
        or l5_properties.get("schema", {}).get("const")
        != "tetra.v1.control-seal-evidence-launch-receipt.v5"
        or any(l5_properties.get(key) != value for key, value in L5_ADDITIONS.items())
    ):
        raise ValidationFailure("L5 pre-trace replay schema drifted")


def _validate_successor_contract(
    root: Path, generation: dict[str, Any]
) -> None:
    _validate_runtime_schema(root)
    new_locators = {C9_PATH, L5_PATH, SUCCESSOR_PATH}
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
        raise ValidationFailure("V75 successor input task set is not exact")

    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    implementation = detail["implement"][2]
    if (
        any("E:" + path not in detail["files"] for path in (
            C8_PATH, C9_PATH, L4_PATH, L5_PATH, PRIOR_SUCCESSOR_PATH,
            SUCCESSOR_PATH,
        ))
        or ACTIVE_CHAIN not in implementation
        or OLD_CHAIN in implementation
        or "before C8 consumes its SHA-256" in implementation
        or "before C9 consumes its SHA-256" not in implementation
        or "ControlSealPreTraceLaunchContextV1" not in implementation
        or "ControlSealFinalELFSetV2" not in implementation
        or LAUNCH_CONTEXT_IMPLEMENTATION_CLAUSE not in implementation
        or LAUNCH_CONTEXT_NEGATIVE_CLAUSE not in detail["forbidden"]
        or "C9/L5/S3/X3/Y2/V3" not in detail["done"]
    ):
        raise ValidationFailure("V75 V1-042S authored launch context drifted")

    task = _io_task(generation["task_io"], TASK_ID)
    paths = {row["locator"]: row for row in task["paths"]}
    for locator in new_locators:
        if paths.get(locator) != _authority_read_path(locator):
            raise ValidationFailure(f"V75 task input drifted: {locator}")
    if not task["negative_tests"] or task["negative_tests"][0] != detail["forbidden"]:
        raise ValidationFailure("V75 task negative contract drifted")

    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    read_inputs = sorted(
        [row["locator"] for row in task["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    if any(row["input_locator_ids"] != read_inputs for row in proof["done_claims"]):
        raise ValidationFailure("V75 proof input closure drifted")
    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if (
        evidence["negative_tests"][0] != detail["forbidden"]
        or task["evidence_requirements"][-1] != detail["done"]
        or evidence["evidence_requirements"][-1] != detail["done"]
    ):
        raise ValidationFailure("V75 proof/evidence text projection drifted")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V74_POINTER).read_bytes()).hexdigest() != V74_POINTER_SHA256:
        raise ValidationFailure("immutable Product V74 predecessor drift")
    if generation.get("generation") != "product-orchestration-v75":
        raise ValidationFailure("V75 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v75",
        "task_io": "tetra.v1.roadmap.task-io.v75",
        "capabilities": "tetra.v1.external-capabilities.v74",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v74",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v75",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v75",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v74"
        ),
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V75 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v75":
            raise ValidationFailure(f"V75 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old
        for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V74 authority locator remains: " + ", ".join(stale)
        )
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    _validate_successor_contract(root, generation)
    try:
        _V74._V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._validate_repair(
            generation
        )
        _V74._V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._V63._validate_affected_tasks(
            generation
        )
        _V74._V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._V63._V62._validate_v1_042_contract(
            generation
        )
    except RuntimeError as error:
        raise ValidationFailure(str(error)) from error

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v77"
        or invalidation.get("generation") != "product-orchestration-v75"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "CONTROL_SEAL_PRE_TRACE_LAUNCH_CONTEXT_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_042S_C8_CHILD_ATTEMPT_CONTEXT_AND_FINAL_ELF_SET_UNSOURCED"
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
        raise ValidationFailure("V75 successor invalidation closure mismatch")
    for retained in (
        "V1-023I#implementation",
        "V1-032R#implementation",
        "V1-040#implementation",
        "V1-041#implementation",
        "V1-042#implementation",
        "V1-076A#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V75 invalidated retained phase {retained}")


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
        "# Tetra v1 Product Orchestration V75 pre-trace launch-context repair\n\n"
        "V75 preserves immutable V74 and completed work outside the V1-042S "
        "descendant closure. C9 retains every C8 descriptor and execution-"
        "identity rule. It adds one exact zero-rights 256-byte context for each "
        "child before Hello. L5 preserves both contexts, both exact Hellos, "
        "kernel credentials, ordered times and zero retries. The child uses no "
        "argument, environment, path, embedded attempt or hidden provider. "
        "ControlSealFinalELFSetV2 defines the ordered role-labelled digest over "
        "candidate, worker and controller bytes. C8, L4 and all prior manifests "
        "remain immutable historical inputs.\n"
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
            "schema": "tetra.v1.roadmap-authority-registry.v75",
            "generation": "product-orchestration-v75",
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
            "schema": "tetra.v1.roadmap.output-content-registry.v74",
            "generation": "product-orchestration-v75",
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
            "schema": "tetra.v1.roadmap.generation-closure.v73",
            "generation": "product-orchestration-v75",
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
        b"tetra-product-orchestration-v75\0"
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
            "schema": "tetra.v1.authority-manifest.v75",
            "manifest_version": 75,
            "generation": "product-orchestration-v75",
            "active": True,
            "predecessor": {
                "path": V74_POINTER,
                "sha256": V74_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V75 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V75 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V75 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V75 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V74._matches_output(path, expected)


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
                "authoritative V75 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V75 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v75-stage-", dir=root))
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
                "published V75 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V75 launch-context successor renderer"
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
        print(f"product-orchestration-v75: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
