#!/usr/bin/env python3
"""Publish V94 with coherent V1-062A static-ABI output phases."""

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
    """The V94 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V93_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v93.py"
V93_POINTER = "docs/contracts/release/v1-authority-manifest.v93.json"
V93_POINTER_SHA256 = (
    "6291924309cf9b7b034587f0a36c69ab96bab615c3dff69644b579066bdfda4d"
)
V93_SOURCE_COMMIT = "a1e5df862c7285e29b7f81003d1d314d7839bb10"
TASK_ID = "V1-062A"
SOURCE_PHASE = "V1-062A#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
IMPLEMENTATION_PRODUCER_ID = "V1-062A.implementation_producer.0"
REPAIR_PATH = "docs/contracts/actors/actor-static-abi.v1.json"
REPORT_PATH = "reports/v1_0/actors/actor-static-abi.json"
CONTROLLER_PATH = "tools/internal/v1roadmapexec/controller/product.go"
SUCCESSOR_PATH = (
    "docs/architecture/actor_static_abi_output_phase_successor_v1.md"
)
V93_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v93_v1_044_surface_registry_lane_policy_"
    "successor_test.py"
)
V94_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v94_v1_062a_actor_static_abi_output_phase_"
    "successor_test.py"
)
NORMATIVE_PROJECTION = """\
schema=tetra.actor.static-abi-output-phase-successor.v1
decision=ADR-ACTOR-STATIC-ABI-OUTPUT-PHASE-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v93.json
predecessor_sha256=6291924309cf9b7b034587f0a36c69ab96bab615c3dff69644b579066bdfda4d
predecessor_source_commit=a1e5df862c7285e29b7f81003d1d314d7839bb10
task_id=V1-062A
source_phase=V1-062A#implementation
next_ready_phase=V1-062A#implementation
implementation_producer=V1-062A.implementation_producer.0
contract_output=docs/contracts/actors/actor-static-abi.v1.json
contract_availability_phase=implementation
contract_consumption_phase=implementation
evidence_report=reports/v1_0/actors/actor-static-abi.json
evidence_report_phase=evidence
output_owner=V1-062A
command_output_edge=UNCHANGED
focused_command_change=NONE
invalidation_source=V1-062A#implementation
prior_bootstrap_trust_reusable=true
prior_product_implementation_reusable_outside_invalidation=true
prior_product_evidence_reusable=false
"""
NEGATIVE_ROWS = (
    (
        "Reject a V1-062A implementation-producer edge whose static ABI "
        "contract task-I/O or local-catalog row remains evidence-only."
    ),
    (
        "Reject promotion of the generated Actor static ABI evidence report "
        "into the implementation phase."
    ),
)

SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v94"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v94"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v94.json",
    "docs/contracts/release/v1-roadmap-task-io.v94.json",
    "docs/contracts/release/v1-external-capabilities.v93.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v93.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v94.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v94.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v96.json",
    "docs/contracts/release/v1-roadmap-coverage.v94.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v93.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v94.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v93.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v92.json",
    (
        "docs/plans/2026-08-22-tetra-v1-product-orchestration-v94-v1-062a-"
        "actor-static-abi-output-phase-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v94.json",
    "docs/contracts/release/v1-authority-manifest.v94.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V93_POINTER,
    "scripts/release/v1_0/product_orchestration_v93.py",
    "scripts/release/v1_0/validate-v1-roadmap-v93.py",
    V93_TEST_PATH,
    "scripts/release/v1_0/product_orchestration_v94.py",
    "scripts/release/v1_0/validate-v1-roadmap-v94.py",
    V94_TEST_PATH,
    CONTROLLER_PATH,
    "docs/architecture/actor_language_api_v1.md",
    "docs/architecture/actor_runtime_v1.md",
    "docs/architecture/actor_task_entry_abi_v1.md",
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v94-transaction.json"


def _load_v93_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v93_for_v94", V93_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V93 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V93 = _load_v93_module()
_BASE = _V93._BASE
_PHASE_PROJECTION = _V93._PHASE_PROJECTION
_PATH_REPLACEMENTS = dict(zip(_V93.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
_V93_GENERATION_CACHE: dict[str, Any] | None = None
_V93_GENERATION_ROOT: Path | None = None
_V94_GENERATION_CACHE: dict[str, Any] | None = None
_V94_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V93._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V93._load(root, relative)


def validate_v93_snapshot(root: Path) -> None:
    global _V93_GENERATION_CACHE, _V93_GENERATION_ROOT
    root = root.resolve(strict=True)
    digest = hashlib.sha256((root / V93_POINTER).read_bytes()).hexdigest()
    if digest != V93_POINTER_SHA256:
        raise ValidationFailure("immutable Product V93 predecessor drift")
    if _V93_GENERATION_CACHE is not None and _V93_GENERATION_ROOT == root:
        return
    generation = _V93.load_generation(root)
    _V93.validate_generation(root, generation)
    _V93_GENERATION_CACHE = generation
    _V93_GENERATION_ROOT = root


def load_v93_generation(root: Path) -> dict[str, Any]:
    validate_v93_snapshot(root)
    if _V93_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V93 predecessor is absent")
    return copy.deepcopy(_V93_GENERATION_CACHE)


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
        ("product-orchestration-v93", "product-orchestration-v94"),
        ("tetra.v1.roadmap.task-graph.v93", "tetra.v1.roadmap.task-graph.v94"),
        ("tetra.v1.roadmap.task-io.v93", "tetra.v1.roadmap.task-io.v94"),
        ("tetra.v1.external-capabilities.v92", "tetra.v1.external-capabilities.v93"),
        (
            "tetra.v1.roadmap.evidence-contracts.v92",
            "tetra.v1.roadmap.evidence-contracts.v93",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v93",
            "tetra.v1.roadmap.proof-registry.v94",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v93",
            "tetra.v1.roadmap.proof-case-manifest.v94",
        ),
        ("tetra.v1.roadmap.proof-cases.v93", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v95", "tetra.v1.invalidation-graph.v96"),
        ("tetra.v1.roadmap.coverage.v93", "tetra.v1.roadmap.coverage.v94"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v92",
            "tetra.v1.roadmap.local-output-contract-catalog.v93",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v93",
            "tetra.v1.roadmap-authority-registry.v94",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v92",
            "tetra.v1.roadmap.output-content-registry.v93",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v91",
            "tetra.v1.roadmap.generation-closure.v92",
        ),
        ("tetra.v1.authority-manifest.v93", "tetra.v1.authority-manifest.v94"),
    ):
        value = value.replace(old, new)
    return value


def _graph_task(container: dict[str, Any], task_id: str = TASK_ID) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)


def _io_task(container: dict[str, Any], task_id: str = TASK_ID) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _proof_contract(container: dict[str, Any], task_id: str = TASK_ID) -> dict[str, Any]:
    return next(row for row in container["proof_contracts"] if row["task_id"] == task_id)


def _evidence_contract(container: dict[str, Any], task_id: str = TASK_ID) -> dict[str, Any]:
    return next(row for row in container["contracts"] if row["task_id"] == task_id)


def authority_read_path(locator: str) -> dict[str, Any]:
    return _V93.authority_read_path(locator)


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


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    return _V93._descendants(nodes, edges, order, source)


def validate_output_phase_successor(
    root: Path, payload: str | None = None
) -> None:
    controller = (root / CONTROLLER_PATH).read_text(encoding="utf-8")
    if (
        'path.AvailabilityPhase != "implementation"' not in controller
        or "lacks a task-owned writable path" not in controller
    ):
        raise ValidationFailure("V93 product-output controller rule drifted")
    predecessor = _V93.load_generation(root)
    task = _io_task(predecessor["task_io"])
    paths = {row["locator"]: row for row in task["paths"]}
    edges = {
        row["locator"]: row["producer_command_id"]
        for row in task["command_output_edges"]
    }
    catalog = {
        row["locator"]: row
        for row in predecessor["local_output_catalog"]["rows"]
        if row["task_id"] == TASK_ID
    }
    contract = paths.get(REPAIR_PATH)
    contract_catalog = catalog.get(REPAIR_PATH)
    if (
        contract is None
        or contract.get("availability_phase") != "evidence"
        or contract.get("consumption_phase") != "evidence"
        or contract.get("access") != "write"
        or contract.get("output_owner") != TASK_ID
        or edges.get(REPAIR_PATH) != IMPLEMENTATION_PRODUCER_ID
        or contract_catalog is None
        or contract_catalog.get("availability_phase") != "evidence"
    ):
        raise ValidationFailure("V93 V1-062A output-phase contradiction is absent")
    text = (
        (root / SUCCESSOR_PATH).read_text(encoding="utf-8")
        if payload is None
        else payload
    )
    begin = (
        "<!-- BEGIN ACTOR_STATIC_ABI_OUTPUT_PHASE_SUCCESSOR_V1 -->\n"
        "```text\n"
    )
    end = (
        "```\n<!-- END ACTOR_STATIC_ABI_OUTPUT_PHASE_SUCCESSOR_V1 -->"
    )
    if text == NORMATIVE_PROJECTION:
        projection = text
    elif text.count(begin) == 1 and text.count(end) == 1:
        projection = text.split(begin, 1)[1].split(end, 1)[0]
    else:
        raise ValidationFailure("V94 output-phase projection is absent")
    if projection != NORMATIVE_PROJECTION:
        raise ValidationFailure("V94 output-phase projection drifted")


def write_contract_sources(root: Path) -> dict[str, Any]:
    validate_output_phase_successor(root)
    return {"mode": "write-contracts", "status": "current", "written": []}


def _repair_actor_static_abi_output_phase(
    generation: dict[str, Any]
) -> None:
    task = _io_task(generation["task_io"])
    paths = {row["locator"]: row for row in task["paths"]}
    edges = {
        row["locator"]: row["producer_command_id"]
        for row in task["command_output_edges"]
    }
    catalog = {
        row["locator"]: row
        for row in generation["local_output_catalog"]["rows"]
        if row["task_id"] == TASK_ID
    }
    contract = paths.get(REPAIR_PATH)
    contract_catalog = catalog.get(REPAIR_PATH)
    if (
        contract is None
        or contract.get("availability_phase") != "evidence"
        or contract.get("consumption_phase") != "evidence"
        or contract.get("access") != "write"
        or contract.get("output_owner") != TASK_ID
        or edges.get(REPAIR_PATH) != IMPLEMENTATION_PRODUCER_ID
        or contract_catalog is None
        or contract_catalog.get("availability_phase") != "evidence"
    ):
        raise ValidationFailure("V93 V1-062A output-phase contradiction is absent")
    report = paths.get(REPORT_PATH)
    report_catalog = catalog.get(REPORT_PATH)
    if (
        report is None
        or report.get("availability_phase") != "evidence"
        or report.get("consumption_phase") != "evidence"
        or report.get("access") != "write"
        or report.get("output_owner") != TASK_ID
        or edges.get(REPORT_PATH) != "V1-062A.producer.0"
        or report_catalog is None
        or report_catalog.get("availability_phase") != "evidence"
    ):
        raise ValidationFailure("V93 V1-062A evidence report boundary drifted")
    contract["availability_phase"] = "implementation"
    contract["consumption_phase"] = "implementation"
    contract_catalog["availability_phase"] = "implementation"
    for row in NEGATIVE_ROWS:
        if row in task["negative_tests"]:
            raise ValidationFailure("V93 already contains the V94 negative row")
        task["negative_tests"].append(row)


def _proof_cases_for_v1_023i(generation: dict[str, Any]) -> dict[str, Any]:
    manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    return {
        "schema": SCOPED_SCHEMA,
        "product_task_count": 1,
        "bootstrap_task_count": 0,
        "unified_task_count": 1,
        "expanded_case_count": len(manifest["cases"]),
        "generation": "product-orchestration-v94",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _build_generation_uncached(root: Path) -> dict[str, Any]:
    predecessor = load_v93_generation(root)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v94"
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v94",
        "task_io": "tetra.v1.roadmap.task-io.v94",
        "capabilities": "tetra.v1.external-capabilities.v93",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v93",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v94",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v94",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v93"
        ),
    }
    for key, schema in schemas.items():
        generation[key].update({
            "schema": schema,
            "generation": "product-orchestration-v94",
        })
    _repair_actor_static_abi_output_phase(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V94 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v96",
        "generation": "product-orchestration-v94",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "ACTOR_STATIC_ABI_OUTPUT_PHASE_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_062A_STATIC_ABI_OUTPUT_PHASE_MISMATCH",
            "observed_failure_codes": [
                "V1_062A_IMPLEMENTATION_OUTPUT_NOT_WRITABLE",
                "PRODUCT_CONTROLLER_REJECTED_BEFORE_STAGING",
            ],
            "mismatched_task_ids": [TASK_ID],
            "mismatched_command_ids": [IMPLEMENTATION_PRODUCER_ID],
            "mismatched_output_locators": [REPAIR_PATH],
            "decision_successor_path": SUCCESSOR_PATH,
            "predecessor_source_commit": V93_SOURCE_COMMIT,
            "implementation_producer_change": "NONE",
            "output_owner_change": "NONE",
            "evidence_report_phase_change": "NONE",
            "added_input_locators": [],
            "added_output_locators": [],
            "focused_command_change": "NONE",
            "repaired_authority_locators": list(OUTPUT_ORDER),
            "repaired_contract_fields": [
                "v1_062a_contract_availability_phase",
                "v1_062a_contract_consumption_phase",
                "v1_062a_local_output_catalog_availability_phase",
                "v1_062a_output_phase_negative_contract",
            ],
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable_outside_invalidation": True,
            "prior_product_evidence_reusable": False,
            "invalidated_phase_ids": invalidated,
            "invalidated_phase_count": len(invalidated),
        },
    }
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "V1-100",
        "authority_repair_ready_phase_id": NEXT_READY_PHASE,
        "authority_repair_root_phase_ids": [SOURCE_PHASE],
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    })
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V94_GENERATION_CACHE, _V94_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V94_GENERATION_CACHE is None or _V94_GENERATION_ROOT != root:
        _V94_GENERATION_CACHE = _build_generation_uncached(root)
        _V94_GENERATION_ROOT = root
    return copy.deepcopy(_V94_GENERATION_CACHE)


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


def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V94 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V94 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V94 {key} digest closure drifted")
    predecessor = load_v93_generation(root)
    old_manifests = {
        row["task_id"]: row
        for row in predecessor["proof_cases"]["task_case_manifests"]
    }
    current_manifests = {
        row["task_id"]: row
        for row in generation["proof_cases"]["task_case_manifests"]
    }
    for task_id, manifest in current_manifests.items():
        expected = len(old_manifests[task_id]["cases"])
        if len(manifest["cases"]) != expected:
            raise ValidationFailure(f"V94 {task_id} proof-case cardinality drifted")
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"]
    ):
        raise ValidationFailure("V94 global proof-case cardinality drifted")


def _validate_runner_ownership(generation: dict[str, Any]) -> None:
    wk02 = next(
        row for row in generation["task_io"]["bootstrap_tasks"]
        if row["task_id"] == "WK-EXE-02"
    )
    owned = {
        row["locator"] for row in wk02["paths"]
        if row.get("output_owner") == "WK-EXE-02"
    }
    if not _BASE.EXECUTOR_PATHS.issubset(owned):
        raise ValidationFailure("WK-EXE-02 V94 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        mutation = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if mutation["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(f"{task['task_id']} V94 mutation authority is stale")
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V94 product runner owner path drifted"
            )


def _validate_scoped_registry(generation: dict[str, Any]) -> None:
    scoped = generation["scoped_proof_cases"]
    expected = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        generation["proof_cases"].get("schema") != GLOBAL_SCHEMA
        or scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v94"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V94 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V94 proof input binding drifted: {locator}")
    command = next(
        row for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    if command["argv"][command["argv"].index("--proof-cases") + 1] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V94 V1-023I command lost scoped registry")


def _validate_output_phase_contract(
    root: Path, generation: dict[str, Any]
) -> None:
    validate_output_phase_successor(root)
    predecessor = _replace(copy.deepcopy(load_v93_generation(root)))
    current_graph = {
        row["id"]: row for row in generation["task_graph"]["tasks"]
    }
    old_graph = {row["id"]: row for row in predecessor["task_graph"]["tasks"]}
    current_io = {
        row["task_id"]: row for row in generation["task_io"]["tasks"]
    }
    old_io = {row["task_id"]: row for row in predecessor["task_io"]["tasks"]}

    def without_proof_ref(row: dict[str, Any]) -> dict[str, Any]:
        value = copy.deepcopy(row)
        value.pop("proof_contract_ref", None)
        return value

    if (
        current_graph != old_graph
        or {
            key: without_proof_ref(value)
            for key, value in current_io.items()
            if key != TASK_ID
        }
        != {
            key: without_proof_ref(value)
            for key, value in old_io.items()
            if key != TASK_ID
        }
    ):
        raise ValidationFailure("V94 changed authority outside V1-062A")
    task = current_io[TASK_ID]
    old_task = old_io[TASK_ID]
    expected_task = copy.deepcopy(old_task)
    expected_paths = {
        row["locator"]: row for row in expected_task["paths"]
    }
    expected_paths[REPAIR_PATH]["availability_phase"] = "implementation"
    expected_paths[REPAIR_PATH]["consumption_phase"] = "implementation"
    expected_task["negative_tests"].extend(NEGATIVE_ROWS)
    if without_proof_ref(task) != without_proof_ref(expected_task):
        raise ValidationFailure("V94 V1-062A task-I/O delta is not exact")

    expected_catalog = copy.deepcopy(predecessor["local_output_catalog"])
    catalog_row = next(
        row
        for row in expected_catalog["rows"]
        if row["task_id"] == TASK_ID and row["locator"] == REPAIR_PATH
    )
    catalog_row["availability_phase"] = "implementation"
    if generation["local_output_catalog"] != expected_catalog:
        raise ValidationFailure("V94 local-output catalog delta is not exact")

    paths = {row["locator"]: row for row in task["paths"]}
    edges = {
        row["locator"]: row["producer_command_id"]
        for row in task["command_output_edges"]
    }
    if (
        paths[REPAIR_PATH]["availability_phase"] != "implementation"
        or paths[REPAIR_PATH]["consumption_phase"] != "implementation"
        or paths[REPAIR_PATH]["output_owner"] != TASK_ID
        or edges.get(REPAIR_PATH) != IMPLEMENTATION_PRODUCER_ID
        or paths[REPORT_PATH]["availability_phase"] != "evidence"
        or paths[REPORT_PATH]["consumption_phase"] != "evidence"
        or edges.get(REPORT_PATH) != "V1-062A.producer.0"
        or any(task["negative_tests"].count(row) != 1 for row in NEGATIVE_ROWS)
    ):
        raise ValidationFailure("V94 V1-062A output-phase repair drifted")


def _validate_invalidation(generation: dict[str, Any]) -> None:
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v96"
        or invalidation.get("generation") != "product-orchestration-v94"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "ACTOR_STATIC_ABI_OUTPUT_PHASE_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_062A_STATIC_ABI_OUTPUT_PHASE_MISMATCH"
        or successor.get("observed_failure_codes")
        != [
            "V1_062A_IMPLEMENTATION_OUTPUT_NOT_WRITABLE",
            "PRODUCT_CONTROLLER_REJECTED_BEFORE_STAGING",
        ]
        or successor.get("mismatched_task_ids") != [TASK_ID]
        or successor.get("mismatched_command_ids")
        != [IMPLEMENTATION_PRODUCER_ID]
        or successor.get("mismatched_output_locators") != [REPAIR_PATH]
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("predecessor_source_commit") != V93_SOURCE_COMMIT
        or successor.get("added_input_locators") != []
        or successor.get("added_output_locators") != []
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
        or len(descendants) != 174
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable_outside_invalidation")
        is not True
        or successor.get("prior_product_evidence_reusable") is not False
    ):
        raise ValidationFailure("V94 successor invalidation closure mismatch")
    for retained in (
        "V1-044#implementation",
        "V1-060#implementation",
        "V1-061#implementation",
        "V1-076B#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V94 invalidated retained phase {retained}")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    digest = hashlib.sha256((root / V93_POINTER).read_bytes()).hexdigest()
    if digest != V93_POINTER_SHA256:
        raise ValidationFailure("immutable Product V93 predecessor drift")
    if generation.get("generation") != "product-orchestration-v94":
        raise ValidationFailure("V94 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v94",
        "task_io": "tetra.v1.roadmap.task-io.v94",
        "capabilities": "tetra.v1.external-capabilities.v93",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v93",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v94",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v94",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v93"
        ),
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V94 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v94":
            raise ValidationFailure(f"V94 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V93 authority locator remains: " + ", ".join(stale)
        )
    _validate_output_phase_contract(root, generation)
    _validate_invalidation(generation)
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    if generation != _build_generation(root):
        raise ValidationFailure("V94 generation differs from the exact successor")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    proof = _proof_contract(generation["proof_modules"])
    return {
        "ready_phase_count": 1,
        "next_ready_phase": NEXT_READY_PHASE,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "proof_ref_mismatch_count": len(_BASE._proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "v1_062a_expanded_proof_case_count": proof["expanded_case_count"],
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
        "# Tetra v1 Product Orchestration V94 V1-062A output-phase repair\n\n"
        "V94 preserves immutable V93 and all completed work outside the "
        "V1-062A descendant closure. It moves only the Actor static ABI "
        "contract row to implementation availability and consumption. The "
        "evidence report stays evidence-only, and producer ownership does not "
        "change.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v94",
        "generation": "product-orchestration-v94",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v93",
        "generation": "product-orchestration-v94",
        "rows": output_rows,
        "row_count": len(output_rows),
    })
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
    values[OUTPUT_ORDER[11]] = _json_bytes({
        "schema": "tetra.v1.roadmap.generation-closure.v92",
        "generation": "product-orchestration-v94",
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
        b"tetra-product-orchestration-v94\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v94",
        "manifest_version": 94,
        "generation": "product-orchestration-v94",
        "active": True,
        "predecessor": {
            "path": V93_POINTER,
            "sha256": V93_POINTER_SHA256,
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
    }, canonical=True)
    return {path: values[path] for path in OUTPUT_ORDER}


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER:
        raise ValidationFailure("partial or reordered V94 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V94 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V94 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V94 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V93._matches_output(path, expected)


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
                "authoritative V94 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V94 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v94-stage-", dir=root))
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
                "published V94 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V94 V1-062A output-phase renderer"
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
        ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError
    ) as error:
        print(f"product-orchestration-v94: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
