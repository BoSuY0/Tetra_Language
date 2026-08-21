#!/usr/bin/env python3
"""Publish V85 with controller-visible WorkerProcReady transfer authority."""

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
    """The V85 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V84_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v84.py"
V84_POINTER = "docs/contracts/release/v1-authority-manifest.v84.json"
V84_POINTER_SHA256 = (
    "78f6ff0396c1fcb5c4ea053066363b40f36f1768f154692db16d0c5db59a0928"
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
    "control_seal_capture_activation_observation_successor_v1.md"
)
SUCCESSOR_PATH = (
    "docs/architecture/"
    "control_seal_worker_proc_ready_transfer_authority_successor_v1.md"
)
C15_PATH = "docs/contracts/release/control-seal-capture-contract.v15.schema.json"
C15_SHA256 = "2379abbaf263bcc7c749d1bde5c2a2cc8091a720d68cc680b0f79f27e3d1081a"
C16_PATH = "docs/contracts/release/control-seal-capture-contract.v16.schema.json"
ACTIVE_CHAIN = "C16->L13->S3->X3->Y2->V3"

WORKER_READY_V1_DOMAIN = (
    "tetra.control-seal.worker-proc-ready.v1\0"
)
WORKER_READY_V2_DOMAIN = (
    "tetra.control-seal.worker-proc-ready.v2\0"
)

IMPLEMENTATION_CLAUSE = (
    " Use exact 256-byte WorkerProcReadyV2 from C16. The authenticated worker "
    "replaces only the redundant offset-184 worker-filter projection with the "
    "SHA-256 of the exact direct CaptureFdTransferV1 packet it received. The "
    "controller must reconstruct the fixed-filter adoption ACK, copy that "
    "transfer digest into unchanged CaptureWorkerStartV3 offset 320 and never "
    "receive, relay, peek, reopen or infer the direct packet. The worker and "
    "independent validator must replay the same V2 record, transfer digest, "
    "unchanged activation and snapshot binding before promotion."
)
NEGATIVE_CLAUSE = (
    " Reject WorkerProcReadyV1; a missing, zero, changed, self-reported or "
    "unrecomputable V2 transfer digest; a V2 transfer value unequal to the "
    "worker's exact direct packet, L13, activation offset 320 or snapshot "
    "binding; a wrong fixed C6 filter or reconstructed ACK; any controller "
    "relay, receive, peek, reopen, pidfd-getfd, target-memory, pathname, "
    "result-memfd or extra-packet side channel; a short, long, noncanonical, "
    "rights-bearing, uncredentialled, reordered, duplicate or retried V2 "
    "packet; an old C15 active profile; or promotion before exact replay."
)
DONE_SUFFIX = (
    " C16 WorkerProcReadyV2 gives the controller the authenticated direct "
    "transfer digest required by unchanged CaptureWorkerStartV3 without "
    "violating the candidate-to-worker channel boundary. Controller, worker "
    "and independent validator reconstruct the same ACK, V2 ready, activation "
    "and snapshot authority before S3 or technical promotion."
)

SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v85"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v85"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v85.json",
    "docs/contracts/release/v1-roadmap-task-io.v85.json",
    "docs/contracts/release/v1-external-capabilities.v84.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v84.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v85.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v85.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v87.json",
    "docs/contracts/release/v1-roadmap-coverage.v85.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v84.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v85.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v84.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v83.json",
    (
        "docs/plans/2026-08-21-tetra-v1-product-orchestration-v85-"
        "v1-042s-worker-proc-ready-transfer-authority-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v85.json",
    "docs/contracts/release/v1-authority-manifest.v85.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V84_POINTER,
    "scripts/release/v1_0/product_orchestration_v84.py",
    "scripts/release/v1_0/validate-v1-roadmap-v84.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v84_v1_042s_capture_activation_observation_"
        "successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v85.py",
    "scripts/release/v1_0/validate-v1-roadmap-v85.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v85_v1_042s_worker_proc_ready_transfer_"
        "authority_successor_test.py"
    ),
    DECISION_PATH,
    C15_PATH,
    C16_PATH,
    PRIOR_SUCCESSOR_PATH,
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v85-transaction.json"


def _load_v84_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v84_for_v85", V84_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V84 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V84 = _load_v84_module()
_BASE = _V84._BASE
_PHASE_PROJECTION = _V84._PHASE_PROJECTION
_PATH_REPLACEMENTS = dict(zip(_V84.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V84._json_bytes(value, canonical=canonical)


def _schema_bytes(value: dict[str, Any]) -> bytes:
    return (json.dumps(value, ensure_ascii=False, indent=2) + "\n").encode("utf-8")


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V84._load(root, relative)


_C15_REFERENCE = _load(ROOT, C15_PATH)
_C15_ACTIVATION_PROFILE = copy.deepcopy(
    _C15_REFERENCE["properties"]["worker_activation_profile"]["const"]
)
_C15_CONTROLLER_CALLSITE_ROWS = copy.deepcopy(
    _C15_REFERENCE["properties"]["terminal_channel_profile"]["const"][
        "controller_callsite_rows"
    ]
)


def render_contract_sources(root: Path) -> dict[str, bytes]:
    c15_path = root / C15_PATH
    if hashlib.sha256(c15_path.read_bytes()).hexdigest() != C15_SHA256:
        raise ValidationFailure("immutable C15 predecessor drifted")
    c15 = _load(root, C15_PATH)
    c16 = copy.deepcopy(c15)
    properties = c16["properties"]
    transfer = properties["proc_transfer_profile"]["const"]
    activation = properties["worker_activation_profile"]["const"]
    terminal = properties["terminal_channel_profile"]["const"]
    digest = properties["digest_preimage_profiles"]["const"][
        "worker_proc_ready"
    ]
    ready_layout = transfer["worker_proc_ready_layout"]
    ready_rows = [
        row for row in terminal["callsite_rows"] if row.get("ordinal") == 15
    ]
    if (
        c15.get("$id")
        != "https://tetra.invalid/schema/v1/control-seal-capture-contract.v15"
        or properties.get("schema", {}).get("const")
        != "tetra.v1.control-seal-capture-contract.v15"
        or transfer.get("worker_proc_ready_abi") != 1
        or transfer.get("worker_proc_ready_record_bytes") != 256
        or transfer.get("worker_proc_ready_digest_domain")
        != WORKER_READY_V1_DOMAIN
        or len(ready_layout) != 13
        or ready_layout[0]
        != {"offset": 0, "type": "u8[8]", "name": "magic:T4CSWPR1"}
        or ready_layout[10]
        != {
            "offset": 184,
            "type": "u8[32]",
            "name": "worker_filter_sha256",
        }
        or ready_rows
        != [
            {
                "ordinal": 15,
                "actor": "WORKER",
                "operation": "SENDMSG",
                "fd": 3,
                "message": "WorkerProcReadyV1",
                "rights_count": 0,
                "ancillary": "NONE",
            }
        ]
        or digest.get("ready_domain") != WORKER_READY_V1_DOMAIN
        or digest.get("ready_preimage")
        != "DOMAIN||EXACT_WORKER_PROC_READY_256"
        or activation != _C15_ACTIVATION_PROFILE
        or terminal.get("controller_callsite_rows")
        != _C15_CONTROLLER_CALLSITE_ROWS
    ):
        raise ValidationFailure("C15 WorkerProcReady boundary drifted")

    c16["$id"] = (
        "https://tetra.invalid/schema/v1/control-seal-capture-contract.v16"
    )
    c16["title"] = (
        "Tetra v1 trace-isolated control-seal capture contract v16 with "
        "controller-visible direct-transfer authority"
    )
    properties["schema"] = {
        "const": "tetra.v1.control-seal-capture-contract.v16"
    }
    transfer["worker_proc_ready_abi"] = 2
    transfer["worker_proc_ready_digest_domain"] = WORKER_READY_V2_DOMAIN
    ready_layout[0]["name"] = "magic:T4CSWPR2"
    ready_layout[10]["name"] = "proc_transfer_sha256"
    ready_rows[0]["message"] = "WorkerProcReadyV2"
    digest["ready_domain"] = WORKER_READY_V2_DOMAIN
    digest["ready_preimage"] = "DOMAIN||EXACT_WORKER_PROC_READY_V2_256"
    return {C16_PATH: _schema_bytes(c16)}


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


def validate_capture_contract_v16(
    root: Path, c16: dict[str, Any] | None = None
) -> None:
    expected = json.loads(render_contract_sources(root)[C16_PATH])
    actual = _load(root, C16_PATH) if c16 is None else c16
    if actual != expected:
        raise ValidationFailure("C16 differs from its exact immutable successor")
    properties = actual["properties"]
    transfer = properties["proc_transfer_profile"]["const"]
    activation = properties["worker_activation_profile"]["const"]
    terminal = properties["terminal_channel_profile"]["const"]
    digest = properties["digest_preimage_profiles"]["const"][
        "worker_proc_ready"
    ]
    ready_layout = transfer["worker_proc_ready_layout"]
    ready_row = next(
        row for row in terminal["callsite_rows"] if row.get("ordinal") == 15
    )
    if (
        actual.get("$id")
        != "https://tetra.invalid/schema/v1/control-seal-capture-contract.v16"
        or properties.get("schema", {}).get("const")
        != "tetra.v1.control-seal-capture-contract.v16"
        or transfer.get("worker_proc_ready_abi") != 2
        or transfer.get("worker_proc_ready_record_bytes") != 256
        or transfer.get("worker_proc_ready_digest_domain")
        != WORKER_READY_V2_DOMAIN
        or ready_layout[0].get("name") != "magic:T4CSWPR2"
        or ready_layout[10]
        != {
            "offset": 184,
            "type": "u8[32]",
            "name": "proc_transfer_sha256",
        }
        or ready_row.get("message") != "WorkerProcReadyV2"
        or digest
        != {
            "close_domain": (
                "tetra.control-seal.proc-channel-close.v1\0"
            ),
            "close_preimage": [
                "DOMAIN",
                "ATTEMPT32",
                "GENERATION32",
                "CHANNEL_PAIR_SHA32",
                "SOURCE_CLOSE_SHA32",
                "ACK_V2_SHA32",
                "EOF_SEQUENCE_U64LE",
                "RECV_RESULT_I64LE_0",
                "MSG_FLAGS_U32LE_0",
                "ANCILLARY_COUNT_U32LE_0",
            ],
            "ready_domain": WORKER_READY_V2_DOMAIN,
            "ready_preimage": "DOMAIN||EXACT_WORKER_PROC_READY_V2_256",
        }
        or activation != _C15_ACTIVATION_PROFILE
        or terminal.get("controller_callsite_rows")
        != _C15_CONTROLLER_CALLSITE_ROWS
    ):
        raise ValidationFailure("C16 WorkerProcReadyV2 authority drifted")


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
        ("product-orchestration-v84", "product-orchestration-v85"),
        ("tetra.v1.roadmap.task-graph.v84", "tetra.v1.roadmap.task-graph.v85"),
        ("tetra.v1.roadmap.task-io.v84", "tetra.v1.roadmap.task-io.v85"),
        ("tetra.v1.external-capabilities.v83", "tetra.v1.external-capabilities.v84"),
        (
            "tetra.v1.roadmap.evidence-contracts.v83",
            "tetra.v1.roadmap.evidence-contracts.v84",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v84",
            "tetra.v1.roadmap.proof-registry.v85",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v84",
            "tetra.v1.roadmap.proof-case-manifest.v85",
        ),
        ("tetra.v1.roadmap.proof-cases.v84", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v86", "tetra.v1.invalidation-graph.v87"),
        ("tetra.v1.roadmap.coverage.v84", "tetra.v1.roadmap.coverage.v85"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v83",
            "tetra.v1.roadmap.local-output-contract-catalog.v84",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v84",
            "tetra.v1.roadmap-authority-registry.v85",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v83",
            "tetra.v1.roadmap.output-content-registry.v84",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v82",
            "tetra.v1.roadmap.generation-closure.v83",
        ),
        ("tetra.v1.authority-manifest.v84", "tetra.v1.authority-manifest.v85"),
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
    return _V84._authority_read_path(locator)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    return _V84._descendants(nodes, edges, order, source)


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


def _repair_worker_ready_transfer_authority(generation: dict[str, Any]) -> None:
    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    files = detail["files"]
    anchor = "E:" + PRIOR_SUCCESSOR_PATH
    markers = ["E:" + C16_PATH, "E:" + SUCCESSOR_PATH]
    if files.count(anchor) != 1 or any(marker in files for marker in markers):
        raise ValidationFailure("V84 worker-ready transfer boundary drifted")
    insert_at = files.index(anchor) + 1
    files[insert_at:insert_at] = markers

    implementation = detail["implement"][2]
    old_forbidden = detail["forbidden"]
    old_done = detail["done"]
    if (
        IMPLEMENTATION_CLAUSE in implementation
        or NEGATIVE_CLAUSE in old_forbidden
        or DONE_SUFFIX in old_done
        or implementation.count("C15") != 7
        or old_done.count("C15") != 2
        or implementation.count("C15->L13->S3->X3->Y2->V3") != 1
    ):
        raise ValidationFailure("V84 worker-ready transfer task text drifted")
    detail["implement"][2] = (
        implementation.replace("C15", "C16") + IMPLEMENTATION_CLAUSE
    )
    detail["forbidden"] = (
        old_forbidden.replace("C15/L13", "C16/L13")
        .replace("C15/L11", "C16/L11")
        .replace("differs from C15 or", "differs from C16 or")
        + NEGATIVE_CLAUSE
    )
    detail["done"] = old_done.replace("C15", "C16") + DONE_SUFFIX

    task = _io_task(generation["task_io"], TASK_ID)
    for locator in (C16_PATH, SUCCESSOR_PATH):
        if any(row["locator"] == locator for row in task["paths"]):
            raise ValidationFailure(f"V84 already binds V85 input {locator}")
        task["paths"].append(_authority_read_path(locator))
    task["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))
    if not task["negative_tests"] or task["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V84 task negative contract drifted")
    task["negative_tests"][0] = detail["forbidden"]
    if not task["evidence_requirements"] or task["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V84 task evidence contract drifted")
    task["evidence_requirements"][-1] = detail["done"]

    _V84._V83._regenerate_input_family(generation)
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
        raise ValidationFailure("V84 proof negative contract drifted")
    first_rule["summary"] = detail["forbidden"]
    first_rule["provenance_text_sha256"] = hashlib.sha256(
        detail["forbidden"].encode("utf-8")
    ).hexdigest()

    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if evidence["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V84 evidence negative contract drifted")
    evidence["negative_tests"][0] = detail["forbidden"]
    if evidence["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V84 evidence aggregate requirement drifted")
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
        "generation": "product-orchestration-v85",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V84.load_generation(root)
    _V84.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v85"
    schema_updates = {
        "task_graph": "tetra.v1.roadmap.task-graph.v85",
        "task_io": "tetra.v1.roadmap.task-io.v85",
        "capabilities": "tetra.v1.external-capabilities.v84",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v84",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v85",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v85",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v84"
        ),
    }
    for key, schema in schema_updates.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v85"}
        )
    _repair_worker_ready_transfer_authority(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V85 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v87",
        "generation": "product-orchestration-v85",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": (
                "CONTROL_SEAL_WORKER_PROC_READY_TRANSFER_AUTHORITY_SUCCESSOR_V1"
            ),
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_042S_CONTROLLER_CANNOT_OBSERVE_PROC_TRANSFER_DIGEST",
            "observed_failure_codes": [
                "V1_042S_C15_DIRECT_TRANSFER_HIDDEN_FROM_CONTROLLER",
                "V1_042S_C15_ACTIVATION_REQUIRES_HIDDEN_TRANSFER_DIGEST",
                "V1_042S_HASH_ROOT_CANNOT_RECOVER_TRANSFER_DIGEST",
                "V1_042S_CONTROLLER_RELAY_FORBIDDEN",
            ],
            "mismatched_task_ids": [TASK_ID],
            "decision_successor_path": SUCCESSOR_PATH,
            "repaired_authority_locators": list(OUTPUT_ORDER),
            "repaired_contract_fields": [
                "control_seal_capture_contract_v16",
                "control_seal_worker_proc_ready_v2",
                "control_seal_controller_visible_proc_transfer_sha256",
                "control_seal_capture_worker_start_v3_dataflow",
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
        raise ValidationFailure("WK-EXE-02 V85 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        command = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(
                f"{task['task_id']} V85 mutation authority is stale"
            )
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V85 product runner owner path drifted"
            )


def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V85 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V85 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V85 {key} digest closure drifted")

    predecessor = _V84.load_generation(root)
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
        raise ValidationFailure("V85 V1-042S selector delta is not exact")
    expected_delta = (
        input_delta * len(current_families["U02-INPUT"]["operator_bindings"])
    )
    if expected_delta != 6:
        raise ValidationFailure("V85 V1-042S proof-case delta is not six")
    for task_id, manifest in current_manifests.items():
        expected = len(old_manifests[task_id]["cases"])
        if task_id == TASK_ID:
            expected += expected_delta
        if len(manifest["cases"]) != expected:
            raise ValidationFailure(f"V85 {task_id} proof-case cardinality drifted")
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"] + expected_delta
    ):
        raise ValidationFailure("V85 global proof-case cardinality drifted")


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
        or scoped.get("generation") != "product-orchestration-v85"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V85 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V85 proof input binding drifted: {locator}")
    command = next(
        row
        for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_index = command["argv"].index("--proof-cases") + 1
    if command["argv"][proof_index] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V85 V1-023I command lost scoped registry")


def _validate_successor_contract(
    root: Path, generation: dict[str, Any]
) -> None:
    validate_capture_contract_v16(root)
    for locator in (C16_PATH, SUCCESSOR_PATH):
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
                f"V85 successor input task set is not exact: {locator}"
            )

    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    if (
        "E:" + PRIOR_SUCCESSOR_PATH not in detail["files"]
        or "E:" + C16_PATH not in detail["files"]
        or "E:" + SUCCESSOR_PATH not in detail["files"]
        or IMPLEMENTATION_CLAUSE not in detail["implement"][2]
        or NEGATIVE_CLAUSE not in detail["forbidden"]
        or DONE_SUFFIX not in detail["done"]
        or ACTIVE_CHAIN not in detail["implement"][2]
        or "C15->L13->S3->X3->Y2->V3" in detail["implement"][2]
    ):
        raise ValidationFailure("V85 V1-042S transfer authority drifted")
    task = _io_task(generation["task_io"], TASK_ID)
    paths = {row["locator"]: row for row in task["paths"]}
    for locator in (C16_PATH, SUCCESSOR_PATH):
        if paths.get(locator) != _authority_read_path(locator):
            raise ValidationFailure(f"V85 task successor input drifted: {locator}")
    if task["negative_tests"][0] != detail["forbidden"]:
        raise ValidationFailure("V85 task negative contract drifted")
    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    read_inputs = sorted(
        [row["locator"] for row in task["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    if any(row["input_locator_ids"] != read_inputs for row in proof["done_claims"]):
        raise ValidationFailure("V85 proof input closure drifted")
    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if (
        evidence["negative_tests"][0] != detail["forbidden"]
        or task["evidence_requirements"][-1] != detail["done"]
        or evidence["evidence_requirements"][-1] != detail["done"]
    ):
        raise ValidationFailure("V85 proof/evidence text projection drifted")


def _validate_invalidation(generation: dict[str, Any]) -> None:
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v87"
        or invalidation.get("generation") != "product-orchestration-v85"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "CONTROL_SEAL_WORKER_PROC_READY_TRANSFER_AUTHORITY_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_042S_CONTROLLER_CANNOT_OBSERVE_PROC_TRANSFER_DIGEST"
        or successor.get("observed_failure_codes")
        != [
            "V1_042S_C15_DIRECT_TRANSFER_HIDDEN_FROM_CONTROLLER",
            "V1_042S_C15_ACTIVATION_REQUIRES_HIDDEN_TRANSFER_DIGEST",
            "V1_042S_HASH_ROOT_CANNOT_RECOVER_TRANSFER_DIGEST",
            "V1_042S_CONTROLLER_RELAY_FORBIDDEN",
        ]
        or successor.get("mismatched_task_ids") != [TASK_ID]
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("repaired_authority_locators") != list(OUTPUT_ORDER)
        or successor.get("repaired_contract_fields")
        != [
            "control_seal_capture_contract_v16",
            "control_seal_worker_proc_ready_v2",
            "control_seal_controller_visible_proc_transfer_sha256",
            "control_seal_capture_worker_start_v3_dataflow",
            "control_seal_proof_input_closure",
        ]
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable_outside_invalidation")
        is not True
        or successor.get("prior_product_evidence_reusable") is not False
    ):
        raise ValidationFailure("V85 successor invalidation closure mismatch")
    for retained in (
        "V1-023I#implementation",
        "V1-032R#implementation",
        "V1-040#implementation",
        "V1-041#implementation",
        "V1-042#implementation",
        "V1-076A#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V85 invalidated retained phase {retained}")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if (
        hashlib.sha256((root / V84_POINTER).read_bytes()).hexdigest()
        != V84_POINTER_SHA256
    ):
        raise ValidationFailure("immutable Product V84 predecessor drift")
    if generation.get("generation") != "product-orchestration-v85":
        raise ValidationFailure("V85 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v85",
        "task_io": "tetra.v1.roadmap.task-io.v85",
        "capabilities": "tetra.v1.external-capabilities.v84",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v84",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v85",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v85",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v84"
        ),
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V85 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v85":
            raise ValidationFailure(f"V85 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old
        for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V84 authority locator remains: " + ", ".join(stale)
        )
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    _validate_successor_contract(root, generation)
    _validate_invalidation(generation)
    expected = _build_generation(root)
    if generation != expected:
        raise ValidationFailure("V85 generation differs from the exact successor")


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
        "# Tetra v1 Product Orchestration V85 WorkerProcReady repair\n\n"
        "V85 preserves immutable V84 and completed work outside the V1-042S "
        "descendant closure. C16 replaces only the redundant WorkerProcReady "
        "worker-filter field with the exact direct-transfer digest. L13 and "
        "CaptureWorkerStartV3 remain unchanged. Controller, worker and "
        "independent validator can now reconstruct the same activation "
        "authority without relaying the direct channel.\n"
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
            "schema": "tetra.v1.roadmap-authority-registry.v85",
            "generation": "product-orchestration-v85",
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
            "schema": "tetra.v1.roadmap.output-content-registry.v84",
            "generation": "product-orchestration-v85",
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
            "schema": "tetra.v1.roadmap.generation-closure.v83",
            "generation": "product-orchestration-v85",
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
        b"tetra-product-orchestration-v85\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes(
        {
            "schema": "tetra.v1.authority-manifest.v85",
            "manifest_version": 85,
            "generation": "product-orchestration-v85",
            "active": True,
            "predecessor": {
                "path": V84_POINTER,
                "sha256": V84_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V85 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V85 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V85 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V85 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V84._matches_output(path, expected)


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
                "authoritative V85 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V85 transaction requires manual audit")
    stage = Path(
        tempfile.mkdtemp(prefix=".product-orchestration-v85-stage-", dir=root)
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
                "published V85 member differs: " + ", ".join(stale)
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
            "Product Orchestration V85 WorkerProcReady transfer-authority "
            "successor renderer"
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
        print(f"product-orchestration-v85: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
