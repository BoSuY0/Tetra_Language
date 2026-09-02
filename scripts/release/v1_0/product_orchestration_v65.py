#!/usr/bin/env python3
"""Publish V65 with coherent Runtime owner rows and handle-one proof."""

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
    """The V65 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V64_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v64.py"
V64_POINTER = "docs/contracts/release/v1-authority-manifest.v64.json"
V64_POINTER_SHA256 = (
    "62d8c30a5aca1ee90c7631440494fed630a25ff42f3c6f23b0d5fd5077890172"
)
TASK_ID = "V1-042"
SOURCE_PHASE = "V1-042#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
SUCCESSOR_PATH = (
    "docs/architecture/kernel_memrt_runtime_free_row_successor_v1.md"
)
AFFECTED_TASK_IDS = {
    "V1-042",
    "V1-043",
    "V1-063A",
    "V1-068F",
    "V1-073",
}
ROOT_IMPLEMENTATION_CLAUSE = (
    " Canonical Runtime rows are state-dependent: initialize all five exact "
    "zero-based ordinals; activate handle one from the canonical FREE ordinal-"
    "zero row with generation one and the exact KERNEL_COMBINED digest from the "
    "final TD-003-O union; and leave unselected handles two through five as "
    "canonical FREE rows whose generation, pair and subsystem digest are zero. "
    "Never add an absent-handle union row or source an unselected digest outside "
    "the exact final union."
)
HANDOFF_IMPLEMENTATION_CLAUSE = (
    " After Kernel shutdown and successful handle-one pair close, serialize the "
    "exact 192-byte KernelCombinedTerminalProofV1 handoff and bind SHA-256 of "
    "those exact bytes as the Runtime handle-one terminal proof; the "
    "KERNEL_COMBINED contract digest is not a terminal proof."
)
ROOT_NEGATIVE = (
    "Reject an unselected RuntimeDomainOwnerSlotV1 row unless state is FREE, "
    "its zero-based ordinal is exact and generation, pair and all 32 subsystem-"
    "digest bytes are zero; reject an absent-handle union row or digest."
)
HANDOFF_NEGATIVE = (
    "Reject any KernelCombinedTerminalProofV1 byte substitution, serialization "
    "before successful Kernel shutdown and handle-one pair close, or use of the "
    "KERNEL_COMBINED contract digest as the handle-one terminal proof."
)
ACTIVATION_CLAUSES = {
    "V1-043": (
        " Activate Runtime handle two only by validating and transitioning its "
        "canonical FREE ordinal-one row to INITIALIZING, then install the exact "
        "selected final-union digest, nonzero generation and opened pair before "
        "ACTIVE publication."
    ),
    "V1-063A": (
        " Activate Runtime handle three only by validating and transitioning its "
        "canonical FREE ordinal-two row to INITIALIZING, then install the exact "
        "selected final-union digest, nonzero generation and opened pair before "
        "ACTIVE publication."
    ),
    "V1-068F": (
        " Activate Runtime handle five only by validating and transitioning its "
        "canonical FREE ordinal-four row to INITIALIZING, then install the exact "
        "selected final-union digest, nonzero generation and opened pair before "
        "ACTIVE publication."
    ),
    "V1-073": (
        " Activate Runtime handle four only by validating and transitioning its "
        "canonical FREE ordinal-three row to INITIALIZING, then install the exact "
        "selected final-union digest, nonzero generation and opened pair before "
        "ACTIVE publication."
    ),
}
NEGATIVE_BY_TASK = {
    "V1-042": ROOT_NEGATIVE + " " + HANDOFF_NEGATIVE,
    "V1-043": (
        "Do not activate Runtime handle two from a noncanonical FREE ordinal-one "
        "row or prefill, substitute or source its generation, pair or subsystem "
        "digest outside the exact selected final union."
    ),
    "V1-063A": (
        "Do not activate Runtime handle three from a noncanonical FREE ordinal-"
        "two row or prefill, substitute or source its generation, pair or "
        "subsystem digest outside the exact selected final union."
    ),
    "V1-068F": (
        "Do not activate Runtime handle five from a noncanonical FREE ordinal-"
        "four row or prefill, substitute or source its generation, pair or "
        "subsystem digest outside the exact selected final union."
    ),
    "V1-073": (
        "Do not activate Runtime handle four from a noncanonical FREE ordinal-"
        "three row or prefill, substitute or source its generation, pair or "
        "subsystem digest outside the exact selected final union."
    ),
}
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v65"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v65"


def _load_v64_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v64_for_v65", V64_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V64 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V64 = _load_v64_module()
_BASE = _V64._BASE
_PHASE_PROJECTION = _V64._PHASE_PROJECTION

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v65.json",
    "docs/contracts/release/v1-roadmap-task-io.v65.json",
    "docs/contracts/release/v1-external-capabilities.v64.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v64.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v65.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v65.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v67.json",
    "docs/contracts/release/v1-roadmap-coverage.v65.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v64.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v65.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v64.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v63.json",
    (
        "docs/plans/2026-08-20-tetra-v1-product-orchestration-v65-"
        "v1-042-runtime-free-row-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v65.json",
    "docs/contracts/release/v1-authority-manifest.v65.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V64_POINTER,
    "scripts/release/v1_0/product_orchestration_v64.py",
    "scripts/release/v1_0/validate-v1-roadmap-v64.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v64_v1_042_private_evidence_producer_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v65.py",
    "scripts/release/v1_0/validate-v1-roadmap-v65.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v65_v1_042_runtime_free_row_successor_test.py"
    ),
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v65-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V64.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V64._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V64._load(root, relative)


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
        ("product-orchestration-v64", "product-orchestration-v65"),
        ("tetra.v1.roadmap.task-graph.v64", "tetra.v1.roadmap.task-graph.v65"),
        ("tetra.v1.roadmap.task-io.v64", "tetra.v1.roadmap.task-io.v65"),
        ("tetra.v1.external-capabilities.v63", "tetra.v1.external-capabilities.v64"),
        (
            "tetra.v1.roadmap.evidence-contracts.v63",
            "tetra.v1.roadmap.evidence-contracts.v64",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v64",
            "tetra.v1.roadmap.proof-registry.v65",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v64",
            "tetra.v1.roadmap.proof-case-manifest.v65",
        ),
        ("tetra.v1.roadmap.proof-cases.v64", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v66", "tetra.v1.invalidation-graph.v67"),
        ("tetra.v1.roadmap.coverage.v64", "tetra.v1.roadmap.coverage.v65"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v63",
            "tetra.v1.roadmap.local-output-contract-catalog.v64",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v63",
            "tetra.v1.roadmap.output-content-registry.v64",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v62",
            "tetra.v1.roadmap.generation-closure.v63",
        ),
        ("tetra.v1.authority-manifest.v64", "tetra.v1.authority-manifest.v65"),
    )
    for old, new in replacements:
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
    return _V64._V63._authority_read_path(locator)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    if source not in {row["node_id"] for row in nodes}:
        raise ValidationFailure("V65 invalidation source is absent")
    adjacency: dict[str, list[str]] = {}
    for edge in edges:
        adjacency.setdefault(edge["source"], []).append(edge["target"])
    seen = {source}
    stack = [source]
    while stack:
        for target in adjacency.get(stack.pop(), []):
            if target not in seen:
                seen.add(target)
                stack.append(target)
    return [node for node in order if node in seen]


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


def _insert_architecture_input(files: list[str]) -> None:
    authored = "E:" + SUCCESSOR_PATH
    if authored in files:
        raise ValidationFailure("V64 already binds the Runtime owner successor")
    architecture = [
        index for index, item in enumerate(files)
        if item.startswith("E:docs/architecture/")
    ]
    if not architecture:
        raise ValidationFailure("affected task has no architecture input boundary")
    files.insert(architecture[-1] + 1, authored)


def _append_contract_closure(
    generation: dict[str, Any], task_id: str, implementation_clause: str
) -> None:
    graph = _graph_task(generation["task_graph"], task_id)
    detail = graph["authored_task_detail"]
    if implementation_clause in detail["implement"][2]:
        raise ValidationFailure(f"V64 {task_id} already carries the V65 repair")
    detail["implement"][2] += implementation_clause
    negative = NEGATIVE_BY_TASK[task_id]
    old_forbidden = detail["forbidden"]
    if negative in old_forbidden:
        raise ValidationFailure(f"V64 {task_id} already carries the V65 negative")
    detail["forbidden"] = old_forbidden + " " + negative

    task = _io_task(generation["task_io"], task_id)
    if not task["negative_tests"] or task["negative_tests"][0] != old_forbidden:
        raise ValidationFailure(f"V64 {task_id} primary negative contract drifted")
    task["negative_tests"][0] = detail["forbidden"]

    proof = _proof_contract(generation["proof_modules"], task_id)
    first_rule = proof["forbidden_rules"][0]
    if first_rule["summary"] != old_forbidden:
        raise ValidationFailure(f"V64 {task_id} proof negative contract drifted")
    first_rule["summary"] = detail["forbidden"]
    first_rule["provenance_text_sha256"] = hashlib.sha256(
        detail["forbidden"].encode("utf-8")
    ).hexdigest()

    evidence = _evidence_contract(generation["evidence"], task_id)
    if not evidence["negative_tests"] or evidence["negative_tests"][0] != old_forbidden:
        raise ValidationFailure(f"V64 {task_id} evidence negative contract drifted")
    evidence["negative_tests"][0] = detail["forbidden"]


def _repair_runtime_owner_authority(generation: dict[str, Any]) -> None:
    for task_id in sorted(AFFECTED_TASK_IDS, key=str.encode):
        graph = _graph_task(generation["task_graph"], task_id)
        _insert_architecture_input(graph["authored_task_detail"]["files"])
        task = _io_task(generation["task_io"], task_id)
        if any(row["locator"] == SUCCESSOR_PATH for row in task["paths"]):
            raise ValidationFailure(f"V64 {task_id} already binds the successor path")
        task["paths"].append(_authority_read_path(SUCCESSOR_PATH))
        task["paths"].sort(key=lambda row: row["locator"].encode())
        clause = ROOT_IMPLEMENTATION_CLAUSE if task_id == TASK_ID else (
            ACTIVATION_CLAUSES[task_id]
        )
        _append_contract_closure(generation, task_id, clause)
        if task_id == TASK_ID:
            _graph_task(generation["task_graph"], task_id)["authored_task_detail"][
                "implement"
            ][2] += HANDOFF_IMPLEMENTATION_CLAUSE
        _V64._V63._regenerate_input_family(generation, task_id)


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
        "generation": "product-orchestration-v65",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V64.load_generation(root)
    _V64.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v65"
    schema_updates = {
        "task_graph": "tetra.v1.roadmap.task-graph.v65",
        "task_io": "tetra.v1.roadmap.task-io.v65",
        "capabilities": "tetra.v1.external-capabilities.v64",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v64",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v65",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v65",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v64"
        ),
    }
    for key, schema in schema_updates.items():
        generation[key].update({
            "schema": schema,
            "generation": "product-orchestration-v65",
        })
    _repair_runtime_owner_authority(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V65 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v67",
        "generation": "product-orchestration-v65",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "KERNEL_MEMRT_RUNTIME_OWNER_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_042_RUNTIME_OWNER_AUTHORITY_CONTRADICTION",
            "observed_failure_codes": [
                "V1_042_UNSELECTED_RUNTIME_DIGEST_UNAVAILABLE",
                "V1_042_KERNEL_TERMINAL_PROOF_PREIMAGE_UNDEFINED",
            ],
            "mismatched_task_ids": sorted(AFFECTED_TASK_IDS, key=str.encode),
            "decision_successor_path": SUCCESSOR_PATH,
            "repaired_authority_locators": [
                OUTPUT_ORDER[0], OUTPUT_ORDER[1], OUTPUT_ORDER[3], OUTPUT_ORDER[4],
            ],
            "repaired_contract_fields": [
                "runtime_owner_canonical_free_row",
                "selected_runtime_owner_activation",
                "final_union_absent_handle_boundary",
                "runtime_terminal_selected_row_scan",
                "kernel_handle_one_terminal_proof_preimage",
                "runtime_owner_negative_and_input_closure",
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
        raise ValidationFailure("WK-EXE-02 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        command = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(
                f"{task['task_id']} V65 mutation authority is stale"
            )
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V65 product runner owner path drifted"
            )


def _expected_case_counts(root: Path) -> tuple[int, dict[str, int]]:
    predecessor = _V64.load_generation(root)
    old_manifests = {
        row["task_id"]: row
        for row in predecessor["proof_cases"]["task_case_manifests"]
    }
    old_proofs = {
        row["task_id"]: row
        for row in predecessor["proof_modules"]["proof_contracts"]
    }
    per_task = {task_id: len(row["cases"]) for task_id, row in old_manifests.items()}
    for task_id in AFFECTED_TASK_IDS:
        family = next(
            row
            for row in old_proofs[task_id]["universal_case_families"]
            if row["family_id"] == "U02-INPUT"
        )
        per_task[task_id] += len(family["operator_bindings"])
    return sum(per_task.values()), per_task


def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V65 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V65 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V65 {key} digest closure drifted")
    expected_total, expected_per_task = _expected_case_counts(root)
    if generation["proof_cases"]["expanded_case_count"] != expected_total:
        raise ValidationFailure("V65 global proof-case cardinality drifted")
    manifests = {
        row["task_id"]: row
        for row in generation["proof_cases"]["task_case_manifests"]
    }
    if any(
        len(manifests[task_id]["cases"]) != count
        for task_id, count in expected_per_task.items()
    ):
        raise ValidationFailure("V65 per-task proof-case cardinality drifted")
    proofs = {
        row["task_id"]: row
        for row in generation["proof_modules"]["proof_contracts"]
    }
    for evidence in generation["evidence"]["contracts"]:
        expected = proofs[evidence["task_id"]]["proof_contract_sha256"]
        actual = evidence["validator_dispatch"]["pass_predicate"][
            "proof_contract_sha256"
        ]
        if actual != expected:
            raise ValidationFailure(
                f"{evidence['task_id']} V65 evidence proof hash mismatch"
            )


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
        or scoped.get("generation") != "product-orchestration-v65"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V65 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V65 proof input binding drifted: {locator}")
    command = next(
        row for row in task["commands"] if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_index = command["argv"].index("--proof-cases") + 1
    if command["argv"][proof_index] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V65 V1-023I command lost scoped registry")


def _validate_successor_contract(generation: dict[str, Any]) -> None:
    successor_graph_ids = set()
    successor_io_ids = set()
    for task in generation["task_graph"]["tasks"]:
        if "E:" + SUCCESSOR_PATH in task["authored_task_detail"]["files"]:
            successor_graph_ids.add(task["id"])
    for task in generation["task_io"]["tasks"]:
        paths = {row["locator"]: row for row in task["paths"]}
        if SUCCESSOR_PATH not in paths:
            continue
        successor_io_ids.add(task["task_id"])
        if paths[SUCCESSOR_PATH] != _authority_read_path(SUCCESSOR_PATH):
            raise ValidationFailure(
                f"{task['task_id']} V65 successor input binding drifted"
            )
        read_inputs = sorted(
            [row["locator"] for row in task["paths"] if row["access"] != "write"],
            key=str.encode,
        )
        proof = _proof_contract(generation["proof_modules"], task["task_id"])
        if any(
            claim.get("input_locator_ids") != read_inputs
            for claim in proof["done_claims"]
        ):
            raise ValidationFailure(
                f"{task['task_id']} V65 proof input closure drifted"
            )
        family = next(
            row
            for row in proof["universal_case_families"]
            if row["family_id"] == "U02-INPUT"
        )
        if family["selector_ids"] != read_inputs:
            raise ValidationFailure(
                f"{task['task_id']} V65 mutation input closure drifted"
            )
    if successor_graph_ids != AFFECTED_TASK_IDS or successor_io_ids != AFFECTED_TASK_IDS:
        raise ValidationFailure("V65 successor input task set is not exact")

    root = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    if (
        ROOT_IMPLEMENTATION_CLAUSE not in root["implement"][2]
        or HANDOFF_IMPLEMENTATION_CLAUSE not in root["implement"][2]
        or ROOT_NEGATIVE not in root["forbidden"]
        or HANDOFF_NEGATIVE not in root["forbidden"]
    ):
        raise ValidationFailure("V65 V1-042 Runtime owner contract drifted")
    for task_id in sorted(AFFECTED_TASK_IDS, key=str.encode):
        detail = _graph_task(generation["task_graph"], task_id)["authored_task_detail"]
        if task_id != TASK_ID and ACTIVATION_CLAUSES[task_id] not in detail["implement"][2]:
            raise ValidationFailure(f"V65 {task_id} activation contract drifted")
        if NEGATIVE_BY_TASK[task_id] not in detail["forbidden"]:
            raise ValidationFailure(f"V65 {task_id} negative contract drifted")
        task = _io_task(generation["task_io"], task_id)
        proof = _proof_contract(generation["proof_modules"], task_id)
        evidence = _evidence_contract(generation["evidence"], task_id)
        expected_hash = hashlib.sha256(detail["forbidden"].encode("utf-8")).hexdigest()
        if (
            task["negative_tests"][0] != detail["forbidden"]
            or proof["forbidden_rules"][0]["summary"] != detail["forbidden"]
            or proof["forbidden_rules"][0]["provenance_text_sha256"] != expected_hash
            or evidence["negative_tests"][0] != detail["forbidden"]
        ):
            raise ValidationFailure(f"V65 {task_id} negative closure drifted")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V64_POINTER).read_bytes()).hexdigest() != V64_POINTER_SHA256:
        raise ValidationFailure("immutable Product V64 predecessor drift")
    if generation.get("generation") != "product-orchestration-v65":
        raise ValidationFailure("V65 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v65",
        "task_io": "tetra.v1.roadmap.task-io.v65",
        "capabilities": "tetra.v1.external-capabilities.v64",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v64",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v65",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v65",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v64"
        ),
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V65 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v65":
            raise ValidationFailure(f"V65 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure("stale V64 authority locator remains: " + ", ".join(stale))
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    _validate_successor_contract(generation)
    try:
        _V64._validate_repair(generation)
        _V64._V63._validate_affected_tasks(generation)
        _V64._V63._V62._validate_v1_042_contract(generation)
    except RuntimeError as error:
        raise ValidationFailure(str(error)) from error

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v67"
        or invalidation.get("generation") != "product-orchestration-v65"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id") != "KERNEL_MEMRT_RUNTIME_OWNER_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason") != "V1_042_RUNTIME_OWNER_AUTHORITY_CONTRADICTION"
        or successor.get("observed_failure_codes") != [
            "V1_042_UNSELECTED_RUNTIME_DIGEST_UNAVAILABLE",
            "V1_042_KERNEL_TERMINAL_PROOF_PREIMAGE_UNDEFINED",
        ]
        or successor.get("mismatched_task_ids")
        != sorted(AFFECTED_TASK_IDS, key=str.encode)
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable_outside_invalidation")
        is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V65 successor invalidation closure mismatch")
    for retained in (
        "V1-023I#implementation",
        "V1-032R#implementation",
        "V1-040#implementation",
        "V1-041#implementation",
        "V1-076A#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V65 invalidated retained phase {retained}")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "proof_ref_mismatch_count": len(_BASE._proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "v1_042_expanded_proof_case_count": proof["expanded_case_count"],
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
        "# Tetra v1 Product Orchestration V65 Runtime owner repair\n\n"
        "V65 preserves immutable V64 and completed work outside the V1-042 "
        "descendant closure. It defines canonical state-dependent FREE rows for "
        "unselected Runtime handles, keeps absent handles out of the exact final "
        "TD-003-O union, and requires each later owner to activate only its exact "
        "canonical row. It also names the existing exact 192-byte post-Kernel-"
        "shutdown handoff as the handle-one terminal proof preimage. All affected "
        "task, input, negative, proof, evidence and invalidation contracts are "
        "regenerated. No compatibility row, fabricated digest, evidence restamp, "
        "or external publication is admitted.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v65",
        "generation": "product-orchestration-v65",
        "active_pointer": ACTIVE_POINTER,
        "entries": [
            {
                "path": path,
                "kind": "FILE",
                "authority_class": (
                    "GENERATION_POINTER" if path == ACTIVE_POINTER else "CONTENT_AUTHORITY"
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
        "schema": "tetra.v1.roadmap.output-content-registry.v64",
        "generation": "product-orchestration-v65",
        "rows": output_rows,
        "row_count": len(output_rows),
    })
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
    values[OUTPUT_ORDER[11]] = _json_bytes({
        "schema": "tetra.v1.roadmap.generation-closure.v63",
        "generation": "product-orchestration-v65",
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
        b"tetra-product-orchestration-v65\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "V1-100",
        "authority_repair_ready_phase_id": NEXT_READY_PHASE,
        "authority_repair_root_phase_ids": [SOURCE_PHASE],
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    })
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v65",
        "manifest_version": 65,
        "generation": "product-orchestration-v65",
        "active": True,
        "predecessor": {
            "path": V64_POINTER,
            "sha256": V64_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V65 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V65 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V65 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V65 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V64._matches_output(path, expected)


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
                "authoritative V65 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V65 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v65-stage-", dir=root))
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
            raise ValidationFailure(
                "published V65 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V65 Runtime owner successor renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (
        ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError
    ) as error:
        print(f"product-orchestration-v65: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
