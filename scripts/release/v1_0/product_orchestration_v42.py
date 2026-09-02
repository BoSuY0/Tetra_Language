#!/usr/bin/env python3
"""Publish V42 with the active V1-041P W2-cap successor."""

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
    """The V42 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V41_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v41.py"
V41_POINTER = "docs/contracts/release/v1-authority-manifest.v41.json"
V41_POINTER_SHA256 = (
    "6d23b3bec2359eddf78b134e30b7e4ce94b8df57213dd93bf627ec4276ca4dce"
)
TASK_ID = "V1-041P"
SOURCE_PHASE = "V1-041P#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
SUCCESSOR_PATH = (
    "docs/architecture/seccomp_policy_compiler_v2_w2_cap_successor_v1.md"
)
SUCCESSOR_FILE_ENTRY = "E:" + SUCCESSOR_PATH
NEGATIVE_GATE = (
    "Reject a W2 cap other than the active successor value 2048, including the "
    "superseded 1024 cap or a receipt produced under it."
)


def _load_v41_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v41_for_v42", V41_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V41 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V41 = _load_v41_module()
_PHASE_PROJECTION = _V41._PHASE_PROJECTION
_DIGESTS = _V41._DIGESTS

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v42.json",
    "docs/contracts/release/v1-roadmap-task-io.v42.json",
    "docs/contracts/release/v1-external-capabilities.v41.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v41.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v42.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v42.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v42.json",
    "docs/contracts/release/v1-roadmap-coverage.v42.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v41.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v42.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v41.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v40.json",
    "docs/plans/2026-08-10-tetra-v1-product-orchestration-v42-v1-041p-w2-cap-successor.md",
    "docs/contracts/release/v1-authority-manifest.v42.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V41_POINTER,
    "scripts/release/v1_0/product_orchestration_v41.py",
    "scripts/release/v1_0/validate-v1-roadmap-v41.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v41_v1_041p_semantic_oracle_input_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v42.py",
    "scripts/release/v1_0/validate-v1-roadmap-v42.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v42_v1_041p_w2_cap_successor_test.py"
    ),
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v42-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V41.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V41._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    value = json.loads((root / relative).read_text(encoding="utf-8"))
    if not isinstance(value, dict):
        raise ValidationFailure(f"JSON root is not an object: {relative}")
    return value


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
    replacements = (
        ("product-orchestration-v41", "product-orchestration-v42"),
        ("tetra.v1.roadmap.task-graph.v41", "tetra.v1.roadmap.task-graph.v42"),
        ("tetra.v1.roadmap.task-io.v41", "tetra.v1.roadmap.task-io.v42"),
        ("tetra.v1.external-capabilities.v40", "tetra.v1.external-capabilities.v41"),
        (
            "tetra.v1.roadmap.evidence-contracts.v40",
            "tetra.v1.roadmap.evidence-contracts.v41",
        ),
        ("tetra.v1.roadmap.proof-registry.v41", "tetra.v1.roadmap.proof-registry.v42"),
        (
            "tetra.v1.roadmap.proof-case-manifest.v41",
            "tetra.v1.roadmap.proof-case-manifest.v42",
        ),
        ("tetra.v1.invalidation-graph.v43", "tetra.v1.invalidation-graph.v44"),
        ("tetra.v1.roadmap.coverage.v41", "tetra.v1.roadmap.coverage.v42"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v40",
            "tetra.v1.roadmap.local-output-contract-catalog.v41",
        ),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _graph_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    node_ids = {row["node_id"] for row in nodes}
    if source not in node_ids:
        raise ValidationFailure("V42 invalidation source is absent")
    adjacency: dict[str, list[str]] = {}
    for edge in edges:
        adjacency.setdefault(edge["source"], []).append(edge["target"])
    seen = {source}
    stack = [source]
    while stack:
        node = stack.pop()
        for target in adjacency.get(node, []):
            if target not in seen:
                seen.add(target)
                stack.append(target)
    return [node for node in order if node in seen]


def _mutation_argv(task_id: str) -> list[str]:
    return [
        "${TETRA_ROADMAP_EXEC}",
        "run-product-mutation-case",
        "--authority-manifest", ACTIVE_POINTER,
        "--task-graph", OUTPUT_ORDER[0],
        "--task-io", OUTPUT_ORDER[1],
        "--external-capabilities", OUTPUT_ORDER[2],
        "--proof-registry", OUTPUT_ORDER[4],
        "--evidence-contracts", OUTPUT_ORDER[3],
        "--proof-cases", OUTPUT_ORDER[5],
        "--task", task_id,
        "--case", "${TETRA_FAILURE_CASE_ID}",
        "--private-stage", "${TETRA_PRIVATE_STAGE}",
        "--capability-receipt-root", "${TETRA_CAPABILITY_RECEIPT_ROOT}",
        "--raw-result", "${TETRA_MUTATION_RESULT}",
    ]


def _repair_v1_041p_w2_cap(generation: dict[str, Any]) -> None:
    graph = _graph_task(generation["task_graph"], TASK_ID)
    detail = graph["authored_task_detail"]
    files = detail["files"]
    if SUCCESSOR_FILE_ENTRY in files:
        raise ValidationFailure("V41 unexpectedly binds the W2-cap successor")
    predecessor_entry = "E:docs/architecture/seccomp_policy_compiler_v2.md"
    try:
        files.insert(files.index(predecessor_entry) + 1, SUCCESSOR_FILE_ENTRY)
    except ValueError as error:
        raise ValidationFailure("V41 V1-041P decision input is absent") from error
    detail["implement"][2] += (
        " Apply ADR-SECCOMP-COMPILER-V2-W2-CAP-SUCCESSOR-V1 exactly: W2 uses "
        "the active 2,048-instruction cap while every other V2 cap and semantic "
        "requirement remains unchanged."
    )
    detail["done"] += (
        " The active W2 header/oracle cap is exactly 2,048; a 1,024-cap object "
        "or receipt is superseded and nonpromotable."
    )

    task = _io_task(generation["task_io"], TASK_ID)
    if any(row["locator"] == SUCCESSOR_PATH for row in task["paths"]):
        raise ValidationFailure("V41 unexpectedly owns the W2-cap successor path")
    predecessor_index = next(
        index for index, row in enumerate(task["paths"])
        if row["locator"] == "docs/architecture/seccomp_policy_compiler_v2.md"
    )
    task["paths"].insert(predecessor_index + 1, {
        "locator": SUCCESSOR_PATH,
        "kind": "file",
        "role": "existing_read",
        "scope": "exact",
        "access": "read",
        "producer": "authority-baseline",
        "baseline_producer": "authority-baseline",
        "output_owner": None,
        "producer_closure": ["authority-baseline"],
        "baseline_state": "must_exist",
        "digest_rule": "sha256-exact-bytes",
        "availability_phase": "implementation",
        "consumption_phase": "implementation",
    })
    task["negative_tests"] = [*task["negative_tests"], NEGATIVE_GATE]


def _proof_ref_mismatches(generation: dict[str, Any]) -> list[str]:
    return (
        _V41._V40._V39._V38._V37._V36._V35._V34._V33._V32._V31._V30._V29._V28._V27._proof_ref_mismatches(
            generation
        )
    )


def _recompute_proof_closure(generation: dict[str, Any]) -> None:
    _V41._V40._V39._V38._V37._V36._V35._V34._V33._V32._V31._V30._V29._V28._V27._repair_domain_fixture_baselines(
        generation
    )
    _V41._V40._V39._V38._V37._V36._V35._V34._V33._V32._V31._V30._V29._V28._V27._V26._V25._V24._V23._V22._V21._recompute_proof_closure(
        generation
    )
    _V41._V40._V39._V38._V37._V36._V35._V34._V33._V32._V31._V30._V29._V28._V27._close_dispatch_proof_hashes(
        generation
    )


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V41.load_generation(root)
    _V41.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v42"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v42",
        "generation": "product-orchestration-v42",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v42",
        "generation": "product-orchestration-v42",
    })
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v41"
    generation["evidence"]["schema"] = "tetra.v1.roadmap.evidence-contracts.v41"
    generation["proof_modules"]["schema"] = "tetra.v1.roadmap.proof-registry.v42"
    generation["proof_cases"]["schema"] = "tetra.v1.roadmap.proof-case-manifest.v42"
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v42",
        "generation": "product-orchestration-v42",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v41",
        "generation": "product-orchestration-v42",
    })
    _repair_v1_041p_w2_cap(generation)
    _recompute_proof_closure(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v44",
        "generation": "product-orchestration-v42",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "V1_041P_W2_CAP_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_041P_REQUIRED_WORKER_TOPOLOGY_EXCEEDS_V41_W2_CAP",
            "observed_failure_code": "SECCOMP_W2_INSTRUCTION_CAP_UNREACHABLE",
            "mismatched_task_id": TASK_ID,
            "superseded_instruction_cap": 1024,
            "active_instruction_cap": 2048,
            "observed_full_instruction_count": 1706,
            "observed_reduced_instruction_count": 1234,
            "decision_successor_path": SUCCESSOR_PATH,
            "prior_bootstrap_trust_reusable": True,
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
        "native_authority": manifest["native_authority"],
        "transition_policy": manifest["transition_policy"],
        "promotion_policy": manifest["promotion_policy"],
    }


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V41_POINTER).read_bytes()).hexdigest() != V41_POINTER_SHA256:
        raise ValidationFailure("immutable Product V41 predecessor drift")
    if generation.get("generation") != "product-orchestration-v42":
        raise ValidationFailure("V42 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v42",
        "task_io": "tetra.v1.roadmap.task-io.v42",
        "capabilities": "tetra.v1.external-capabilities.v41",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v41",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v42",
        "proof_cases": "tetra.v1.roadmap.proof-case-manifest.v42",
        "coverage": "tetra.v1.roadmap.coverage.v42",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v41",
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V42 {key} schema mismatch")
    mismatches = _proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V42 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [path for path in _V41.OUTPUT_ORDER[:-1] if path in encoded]
    if stale:
        raise ValidationFailure("stale V41 authority locator remains: " + ", ".join(stale))

    for task_row in generation["task_io"]["tasks"]:
        command = next(
            row for row in task_row["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task_row["task_id"]):
            raise ValidationFailure(f"{task_row['task_id']} active authority binding is stale")

    graph = _graph_task(generation["task_graph"], TASK_ID)
    if graph["authored_task_detail"]["files"].count(SUCCESSOR_FILE_ENTRY) != 1:
        raise ValidationFailure("V1-041P successor decision input is not exact")
    task = _io_task(generation["task_io"], TASK_ID)
    paths = [row for row in task["paths"] if row["locator"] == SUCCESSOR_PATH]
    expected_path = {
        "locator": SUCCESSOR_PATH,
        "kind": "file",
        "role": "existing_read",
        "scope": "exact",
        "access": "read",
        "producer": "authority-baseline",
        "baseline_producer": "authority-baseline",
        "output_owner": None,
        "producer_closure": ["authority-baseline"],
        "baseline_state": "must_exist",
        "digest_rule": "sha256-exact-bytes",
        "availability_phase": "implementation",
        "consumption_phase": "implementation",
    }
    if paths != [expected_path] or task["negative_tests"].count(NEGATIVE_GATE) != 1:
        raise ValidationFailure("V1-041P W2-cap input/negative closure mismatch")

    nodes, phase_edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, phase_edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation["phase_nodes"] != nodes
        or invalidation["phase_edges"] != phase_edges
        or invalidation["phase_topological_order"] != order
        or invalidation["phase_cycle_count"] != 0
        or invalidation["schema"] != "tetra.v1.invalidation-graph.v44"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("observed_failure_code")
        != "SECCOMP_W2_INSTRUCTION_CAP_UNREACHABLE"
        or successor.get("superseded_instruction_cap") != 1024
        or successor.get("active_instruction_cap") != 2048
        or successor.get("observed_full_instruction_count") != 1706
        or successor.get("observed_reduced_instruction_count") != 1234
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V42 successor invalidation closure mismatch")
    for required in ("V1-041P#implementation", "V1-041P#evidence"):
        if required not in descendants:
            raise ValidationFailure(f"V42 invalidation omits {required}")
    for retained in (
        "V1-000#implementation",
        "V1-100#implementation",
        "V1-020#implementation",
        "V1-030#implementation",
        "V1-031#implementation",
        "V1-032#implementation",
        "V1-032R#implementation",
        "V1-101T#implementation",
        "V1-004#implementation",
        "V1-004E#implementation",
        "V1-060#implementation",
        "V1-040#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V42 invalidates valid predecessor {retained}")


def validate_predecessor(root: Path) -> None:
    if hashlib.sha256((root / V41_POINTER).read_bytes()).hexdigest() != V41_POINTER_SHA256:
        raise ValidationFailure("immutable Product V41 predecessor drift")
    predecessor = _V41.load_generation(root)
    _V41.validate_generation(root, predecessor)


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "waiting_external_capabilities": [
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _DIGESTS.CAPABILITY_V2,
            "CAP-SURFACE-INPUT-SNAPSHOT-V1",
        ],
        "proof_ref_mismatch_count": len(_proof_ref_mismatches(generation)),
        "v1_041p_active_w2_instruction_cap": 2048,
        "v1_041p_cap_successor": SUCCESSOR_PATH,
        "authority_repair_owner_task_id": "V1-100",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V42 V1-041P W2-cap successor\n\n"
        "V42 preserves immutable V41 and every completed predecessor through "
        "V1-040. The required C6 worker topology reproduces 1,706 instructions "
        "under the V41 1,024-instruction W2 cap; a reduced required-topology "
        "fixture still produces 1,234. V42 binds the V1-100-owned versioned "
        "decision successor, raises only W2 to 2,048, recomputes every dependent "
        "authority and proof digest, and invalidates the exact closure from "
        "V1-041P#implementation. No row deletion, semantic weakening, "
        "compatibility fallback, stale restamp, or evidence promotion is admitted.\n"
    )


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    for index, key in enumerate((
        "task_graph", "task_io", "capabilities", "evidence", "proof_modules",
        "proof_cases", "invalidation", "coverage", "local_output_catalog",
    )):
        values[OUTPUT_ORDER[index]] = _json_bytes(generation[key])

    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes({
        "schema": "tetra.v1.roadmap-authority-registry.v42",
        "generation": "product-orchestration-v42",
        "active_pointer": ACTIVE_POINTER,
        "entries": [
            {
                "path": path,
                "kind": "FILE",
                "authority_class": (
                    "GENERATION_POINTER" if path == ACTIVE_POINTER
                    else "CONTENT_AUTHORITY"
                ),
            }
            for path in registry_paths
        ],
    })
    output_rows = [
        {
            "task_id": row["task_id"],
            "locator": row["locator"],
            "availability_phase": row["availability_phase"],
            "owner": row["task_id"],
        }
        for row in generation["local_output_catalog"]["rows"]
    ]
    values[OUTPUT_ORDER[10]] = _json_bytes({
        "schema": "tetra.v1.roadmap.output-content-registry.v41",
        "generation": "product-orchestration-v42",
        "rows": output_rows,
        "row_count": len(output_rows),
    })
    values[OUTPUT_ORDER[12]] = _appendix().encode("utf-8")

    source_rows = [
        {
            "path": path,
            "bytes_u64": str((root / path).stat().st_size),
            "sha256": hashlib.sha256((root / path).read_bytes()).hexdigest(),
        }
        for path in SOURCE_PATHS
    ]
    closure_paths = [*OUTPUT_ORDER[:11], OUTPUT_ORDER[12]]
    closure_members = [
        {
            "path": path,
            "bytes_u64": str(len(values[path])),
            "sha256": hashlib.sha256(values[path]).hexdigest(),
        }
        for path in closure_paths
    ]
    values[OUTPUT_ORDER[11]] = _json_bytes({
        "schema": "tetra.v1.roadmap.generation-closure.v40",
        "generation": "product-orchestration-v42",
        "members": closure_members,
        "member_count": len(closure_members),
        "source_rows": source_rows,
        "source_row_count": len(source_rows),
    })

    content_rows = [
        {
            "path": path,
            "bytes_u64": str(len(values[path])),
            "sha256": hashlib.sha256(values[path]).hexdigest(),
        }
        for path in OUTPUT_ORDER[:-1]
    ]
    generation_digest = hashlib.sha256(
        b"tetra-product-orchestration-v42\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "V1-100",
        "authority_repair_ready_phase_id": NEXT_READY_PHASE,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_evidence_reusable": False,
    })
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v43",
        "manifest_version": 42,
        "generation": "product-orchestration-v42",
        "active": True,
        "predecessor": {
            "path": V41_POINTER,
            "sha256": V41_POINTER_SHA256,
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
    }, canonical=True)
    return {path: values[path] for path in OUTPUT_ORDER}


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER:
        raise ValidationFailure("partial or reordered V42 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V42 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V42 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V42 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    try:
        if path.stat().st_size != len(expected):
            return False
        digest = hashlib.sha256()
        with path.open("rb") as source:
            while chunk := source.read(1024 * 1024):
                digest.update(chunk)
        return digest.digest() == hashlib.sha256(expected).digest()
    except OSError:
        return False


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
                "authoritative V42 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V42 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v42-stage-", dir=root))
    backups = stage / "backups"
    backups.mkdir()
    published: list[str] = []
    try:
        for path, data in outputs.items():
            target = stage / "outputs" / path
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(data)
        journal.write_bytes(_json_bytes({
            "schema": "tetra.v1.product-orchestration-transaction.v1",
            "state": "PREPARED",
            "output_order": list(OUTPUT_ORDER),
            "active_pointer": ACTIVE_POINTER,
        }, canonical=True))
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
            raise ValidationFailure("published V42 member differs: " + ", ".join(stale))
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
        description="Product Orchestration V42 V1-041P W2-cap successor renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError) as error:
        print(f"product-orchestration-v42: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
