#!/usr/bin/env python3
"""Publish V107 with a coherent V1-065 output phase."""

from __future__ import annotations

import argparse
import copy
import gc
import hashlib
import importlib.util
import json
import os
from pathlib import Path, PurePosixPath
import shutil
import tempfile
from typing import Any


class ValidationFailure(RuntimeError):
    """The V107 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V106_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v106.py"
V106_POINTER = "docs/contracts/release/v1-authority-manifest.v106.json"
V106_POINTER_SHA256 = (
    "d1e8533c7580c6912270d38953d09be9924567b30f11f87d3ca2ebc8421d1f77"
)
V106_SOURCE_COMMIT = "4c890dde6910a4410258401496672f6250c25dc2"
TASK_ID = "V1-065"
SOURCE_PHASE = "V1-065#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
IMPLEMENTATION_PRODUCER_ID = "V1-065.implementation_producer.0"
EVIDENCE_PRODUCER_ID = "V1-065.producer.0"
REPAIR_PATH = "docs/contracts/actors/actor-language-api.v1.json"
REPAIR_PATHS_SHA256 = (
    "15b3c96cc0ed71205eb5d4e7a668b9b53033dff52b41246148de06edcdb65cfc"
)
EVIDENCE_REPORT = "reports/v1_0/actors/actor-mailbox-memory.json"
CONTROLLER_PATH = "tools/internal/v1roadmapexec/controller/product.go"
SUCCESSOR_PATH = (
    "docs/architecture/actor_language_api_output_phase_successor_v1.md"
)
V106_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v106_validation_only_evidence_"
    "receipt_successor_test.py"
)
V107_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v107_v1_065_actor_language_api_output_phase_"
    "successor_test.py"
)
NORMATIVE_PROJECTION = """\
schema=tetra.actors.actor-language-api-output-phase-successor.v1
decision=ADR-ACTOR-LANGUAGE-API-OUTPUT-PHASE-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v106.json
predecessor_sha256=d1e8533c7580c6912270d38953d09be9924567b30f11f87d3ca2ebc8421d1f77
predecessor_source_commit=4c890dde6910a4410258401496672f6250c25dc2
task_id=V1-065
source_phase=V1-065#implementation
next_ready_phase=V1-065#implementation
implementation_producer=V1-065.implementation_producer.0
implementation_output_count=15
repaired_output_count=1
repaired_output_set_sha256=15b3c96cc0ed71205eb5d4e7a668b9b53033dff52b41246148de06edcdb65cfc
repaired_output=docs/contracts/actors/actor-language-api.v1.json
repaired_availability_phase=implementation
repaired_consumption_phase=implementation
evidence_report=reports/v1_0/actors/actor-mailbox-memory.json
evidence_report_phase=evidence
evidence_report_producer=V1-065.producer.0
output_owner_change=NONE
command_output_edge_change=NONE
focused_command_change=NONE
invalidation_source=V1-065#implementation
prior_bootstrap_trust_reusable=true
prior_product_implementation_reusable_outside_invalidation=true
prior_product_evidence_reusable=false
"""
NEGATIVE_ROWS = (
    (
        "Reject any V1-065 implementation-producer edge whose task-I/O "
        "or local-catalog row is not implementation-available."
    ),
    (
        "Reject promotion of the Actor language API contract out of "
        "implementation, or promotion of the Actor mailbox memory report "
        "out of evidence or replacement of either producer."
    ),
)

SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v107"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v107"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v107.json",
    "docs/contracts/release/v1-roadmap-task-io.v107.json",
    "docs/contracts/release/v1-external-capabilities.v106.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v106.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v107.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v107.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v109.json",
    "docs/contracts/release/v1-roadmap-coverage.v107.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v106.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v107.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v106.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v105.json",
    (
        "docs/plans/2026-08-25-tetra-v1-product-orchestration-v107-v1-065-"
        "actor-language-api-output-phase-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v107.json",
    "docs/contracts/release/v1-authority-manifest.v107.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = tuple(sorted((
    V106_POINTER,
    "scripts/release/v1_0/product_orchestration_v106.py",
    "scripts/release/v1_0/product_orchestration_v106_sources.py",
    "scripts/release/v1_0/validate-v1-roadmap-v106.py",
    V106_TEST_PATH,
    "scripts/release/v1_0/product_orchestration_v107.py",
    "scripts/release/v1_0/validate-v1-roadmap-v107.py",
    V107_TEST_PATH,
    CONTROLLER_PATH,
    "docs/architecture/actor_runtime_v1.md",
    "docs/release/v1_0/technical_decision_ledger.md",
    SUCCESSOR_PATH,
)))
JOURNAL = ".product-orchestration-v107-transaction.json"


def _load_v106_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v106_for_v107", V106_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V106 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V106 = _load_v106_module()
_BASE = _V106._BASE
_PHASE_PROJECTION = _V106._PHASE_PROJECTION
_PATH_REPLACEMENTS = dict(zip(_V106.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
_V106_GENERATION_CACHE: dict[str, Any] | None = None
_V106_GENERATION_ROOT: Path | None = None
_V107_GENERATION_CACHE: dict[str, Any] | None = None
_V107_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V106._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V106._load(root, relative)


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS:
        raise ValidationFailure("V107 source inventory is not sorted")
    if len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V107 source inventory has duplicate paths")
    for path in SOURCE_PATHS:
        pure = PurePosixPath(path)
        if (
            not path
            or "\\" in path
            or pure.is_absolute()
            or ".." in pure.parts
            or str(pure) != path
            or not (root / path).is_file()
        ):
            raise ValidationFailure(f"V107 source path is invalid: {path}")


def _path_set_digest() -> str:
    payload = "".join(path + "\n" for path in SOURCE_PATHS).encode("utf-8")
    return hashlib.sha256(payload).hexdigest()


def _source_content_set_digest(root: Path) -> str:
    digest = hashlib.sha256(b"tetra-v107-source-content-set\0")
    for path in SOURCE_PATHS:
        digest.update(path.encode("utf-8"))
        digest.update(b"\0")
        digest.update(hashlib.sha256((root / path).read_bytes()).digest())
    return digest.hexdigest()


def validate_v106_snapshot(root: Path) -> None:
    global _V106_GENERATION_CACHE, _V106_GENERATION_ROOT
    root = root.resolve(strict=True)
    digest = hashlib.sha256((root / V106_POINTER).read_bytes()).hexdigest()
    if digest != V106_POINTER_SHA256:
        raise ValidationFailure("immutable Product V106 predecessor drift")
    if _V106_GENERATION_CACHE is not None and _V106_GENERATION_ROOT == root:
        return
    generation = _V106.load_generation(root)
    _V106.validate_generation(root, generation)
    _V106_GENERATION_CACHE = generation
    _V106_GENERATION_ROOT = root


def load_v106_generation(root: Path) -> dict[str, Any]:
    validate_v106_snapshot(root)
    if _V106_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V106 predecessor is absent")
    return copy.deepcopy(_V106_GENERATION_CACHE)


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
        ("product-orchestration-v106", "product-orchestration-v107"),
        ("tetra.v1.roadmap.task-graph.v106", "tetra.v1.roadmap.task-graph.v107"),
        ("tetra.v1.roadmap.task-io.v106", "tetra.v1.roadmap.task-io.v107"),
        ("tetra.v1.external-capabilities.v105", "tetra.v1.external-capabilities.v106"),
        (
            "tetra.v1.roadmap.evidence-contracts.v105",
            "tetra.v1.roadmap.evidence-contracts.v106",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v106",
            "tetra.v1.roadmap.proof-registry.v107",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v106",
            "tetra.v1.roadmap.proof-case-manifest.v107",
        ),
        ("tetra.v1.roadmap.proof-cases.v106", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v108", "tetra.v1.invalidation-graph.v109"),
        ("tetra.v1.roadmap.coverage.v106", "tetra.v1.roadmap.coverage.v107"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v105",
            "tetra.v1.roadmap.local-output-contract-catalog.v106",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v106",
            "tetra.v1.roadmap-authority-registry.v107",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v105",
            "tetra.v1.roadmap.output-content-registry.v106",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v104",
            "tetra.v1.roadmap.generation-closure.v105",
        ),
        ("tetra.v1.authority-manifest.v106", "tetra.v1.authority-manifest.v107"),
    ):
        value = value.replace(old, new)
    return value


def _graph_task(container: dict[str, Any], task_id: str = TASK_ID) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)


def _io_task(container: dict[str, Any], task_id: str = TASK_ID) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _proof_contract(container: dict[str, Any], task_id: str = TASK_ID) -> dict[str, Any]:
    return next(row for row in container["proof_contracts"] if row["task_id"] == task_id)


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
    return _V106._descendants(nodes, edges, order, source)


def _state_rows(
    generation: dict[str, Any],
) -> tuple[
    dict[str, Any],
    dict[str, dict[str, Any]],
    dict[str, str],
    dict[str, dict[str, Any]],
]:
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
    return task, paths, edges, catalog


def _validate_v106_state_defect(generation: dict[str, Any]) -> None:
    task, paths, edges, catalog = _state_rows(generation)
    implementation_outputs = {
        locator
        for locator, producer in edges.items()
        if producer == IMPLEMENTATION_PRODUCER_ID
    }
    mismatches = {
        locator
        for locator in implementation_outputs
        if locator not in paths
        or locator not in catalog
        or paths[locator].get("availability_phase") != "implementation"
        or paths[locator].get("consumption_phase") != "implementation"
        or catalog[locator].get("availability_phase") != "implementation"
    }
    if len(implementation_outputs) != 15 or mismatches != {REPAIR_PATH}:
        raise ValidationFailure("V106 V1-065 output-phase defect is not exact")
    repair = paths[REPAIR_PATH]
    if (
        repair.get("availability_phase") != "evidence"
        or repair.get("consumption_phase") != "evidence"
        or repair.get("access") != "write"
        or repair.get("output_owner") != TASK_ID
        or edges.get(REPAIR_PATH) != IMPLEMENTATION_PRODUCER_ID
        or catalog[REPAIR_PATH].get("availability_phase") != "evidence"
    ):
        raise ValidationFailure("V106 V1-065 output-phase defect drifted")
    report = paths.get(EVIDENCE_REPORT)
    report_catalog = catalog.get(EVIDENCE_REPORT)
    if (
        report is None
        or report.get("availability_phase") != "evidence"
        or report.get("consumption_phase") != "evidence"
        or report.get("access") != "write"
        or report.get("output_owner") != TASK_ID
        or edges.get(EVIDENCE_REPORT) != EVIDENCE_PRODUCER_ID
        or report_catalog is None
        or report_catalog.get("availability_phase") != "evidence"
    ):
        raise ValidationFailure("V106 V1-065 evidence boundary drifted")
    if any(row in task["negative_tests"] for row in NEGATIVE_ROWS):
        raise ValidationFailure("V106 unexpectedly contains a V107 negative row")


def validate_language_api_output_phase_successor(
    root: Path, payload: str | None = None
) -> None:
    _validate_source_inventory(root)
    controller = (root / CONTROLLER_PATH).read_text(encoding="utf-8")
    if (
        'path.AvailabilityPhase != "implementation"' not in controller
        or "lacks a task-owned writable path" not in controller
    ):
        raise ValidationFailure("V106 product-output controller rule drifted")
    predecessor = load_v106_generation(root)
    _validate_v106_state_defect(predecessor)
    repair_digest = hashlib.sha256(
        (REPAIR_PATH + "\n").encode("utf-8")
    ).hexdigest()
    if repair_digest != REPAIR_PATHS_SHA256:
        raise ValidationFailure("V107 repaired output set digest drifted")
    text = (
        (root / SUCCESSOR_PATH).read_text(encoding="utf-8")
        if payload is None
        else payload
    )
    begin = (
        "<!-- BEGIN ACTOR_LANGUAGE_API_OUTPUT_PHASE_SUCCESSOR_V1 -->\n"
        "```text\n"
    )
    end = (
        "```\n<!-- END ACTOR_LANGUAGE_API_OUTPUT_PHASE_SUCCESSOR_V1 -->"
    )
    if text == NORMATIVE_PROJECTION:
        projection = text
    elif text.count(begin) == 1 and text.count(end) == 1:
        projection = text.split(begin, 1)[1].split(end, 1)[0]
    else:
        raise ValidationFailure("V107 Actor language API successor projection is absent")
    if projection != NORMATIVE_PROJECTION:
        raise ValidationFailure("V107 Actor language API successor projection drifted")


def write_contract_sources(root: Path) -> dict[str, Any]:
    validate_language_api_output_phase_successor(root)
    return {"mode": "write-contracts", "status": "current", "written": []}


def _repair_language_api_output_phase(generation: dict[str, Any]) -> None:
    _validate_v106_state_defect(generation)
    task, paths, _, catalog = _state_rows(generation)
    paths[REPAIR_PATH]["availability_phase"] = "implementation"
    paths[REPAIR_PATH]["consumption_phase"] = "implementation"
    catalog[REPAIR_PATH]["availability_phase"] = "implementation"
    task["negative_tests"].extend(NEGATIVE_ROWS)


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
        "generation": "product-orchestration-v107",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _successor_invalidation(
    root: Path, invalidated: list[str]
) -> dict[str, Any]:
    return {
        "successor_id": "ACTOR_LANGUAGE_API_OUTPUT_PHASE_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE,
        "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "V1_065_ACTOR_LANGUAGE_API_OUTPUT_PHASE_CONTRADICTION",
        "observed_failure_codes": [
            "V1_065_ACTOR_LANGUAGE_API_NOT_WRITABLE",
            "PRODUCT_CONTROLLER_REJECTED_BEFORE_STAGING",
        ],
        "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": [IMPLEMENTATION_PRODUCER_ID],
        "mismatched_output_locators": [REPAIR_PATH],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V106_SOURCE_COMMIT,
        "predecessor_authority_sha256": V106_POINTER_SHA256,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(),
        "source_content_set_sha256": _source_content_set_digest(root),
        "implementation_producer_change": "NONE",
        "output_owner_change": "NONE",
        "evidence_report_phase_change": "NONE",
        "added_input_locators": [],
        "added_output_locators": [],
        "added_environment_bindings": [],
        "focused_command_change": "NONE",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "v1_065_task_io_output_availability_phase",
            "v1_065_task_io_output_consumption_phase",
            "v1_065_local_output_catalog_availability_phase",
            "v1_065_output_phase_negative_contract",
        ],
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
        "invalidated_phase_ids": invalidated,
        "invalidated_phase_count": len(invalidated),
    }


def _build_generation_uncached(root: Path) -> dict[str, Any]:
    predecessor = load_v106_generation(root)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v107"
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v107",
        "task_io": "tetra.v1.roadmap.task-io.v107",
        "capabilities": "tetra.v1.external-capabilities.v106",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v106",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v107",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v107",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v106"
        ),
    }
    for key, schema in schemas.items():
        generation[key].update({
            "schema": schema,
            "generation": "product-orchestration-v107",
        })
    _repair_language_api_output_phase(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V107 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v109",
        "generation": "product-orchestration-v107",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": _successor_invalidation(
            root, invalidated
        ),
    }
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "V1-100",
        "authority_repair_ready_phase_id": NEXT_READY_PHASE,
        "authority_repair_root_phase_ids": [SOURCE_PHASE],
        "predecessor_authority_sha256": V106_POINTER_SHA256,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    })
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V107_GENERATION_CACHE, _V107_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V107_GENERATION_CACHE is None or _V107_GENERATION_ROOT != root:
        _V107_GENERATION_CACHE = _build_generation_uncached(root)
        _V107_GENERATION_ROOT = root
    return copy.deepcopy(_V107_GENERATION_CACHE)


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
            "V107 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V107 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V107 {key} digest closure drifted")
    predecessor = load_v106_generation(root)
    old_manifests = {
        row["task_id"]: row
        for row in predecessor["proof_cases"]["task_case_manifests"]
    }
    current_manifests = {
        row["task_id"]: row
        for row in generation["proof_cases"]["task_case_manifests"]
    }
    for task_id, manifest in current_manifests.items():
        if len(manifest["cases"]) != len(old_manifests[task_id]["cases"]):
            raise ValidationFailure(f"V107 {task_id} proof-case cardinality drifted")
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"]
    ):
        raise ValidationFailure("V107 global proof-case cardinality drifted")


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
        raise ValidationFailure("WK-EXE-02 V107 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        mutation = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if mutation["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(f"{task['task_id']} V107 mutation authority is stale")
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V107 product runner owner path drifted"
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
        or scoped.get("generation") != "product-orchestration-v107"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V107 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V107 proof input binding drifted: {locator}")
    command = next(
        row for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_path = command["argv"][command["argv"].index("--proof-cases") + 1]
    if proof_path != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V107 V1-023I command lost scoped registry")


def _validate_language_api_output_contract(
    root: Path, generation: dict[str, Any]
) -> None:
    validate_language_api_output_phase_successor(root)
    predecessor = _replace(copy.deepcopy(load_v106_generation(root)))
    expected = copy.deepcopy(predecessor)
    _repair_language_api_output_phase(expected)
    _BASE._refresh_selector_identities(expected["proof_cases"])
    _BASE._recompute_proof_closure(expected)
    for key in (
        "task_graph",
        "task_io",
        "capabilities",
        "evidence",
        "proof_modules",
        "proof_cases",
        "coverage",
        "local_output_catalog",
    ):
        if generation[key] != expected[key]:
            raise ValidationFailure(f"V107 Actor language API authority delta drifted: {key}")

    task, paths, edges, catalog = _state_rows(generation)
    repair = paths.get(REPAIR_PATH)
    catalog_row = catalog.get(REPAIR_PATH)
    if (
        repair is None
        or repair.get("availability_phase") != "implementation"
        or repair.get("consumption_phase") != "implementation"
        or repair.get("access") != "write"
        or repair.get("output_owner") != TASK_ID
        or edges.get(REPAIR_PATH) != IMPLEMENTATION_PRODUCER_ID
        or catalog_row is None
        or catalog_row.get("availability_phase") != "implementation"
    ):
        raise ValidationFailure("V107 V1-065 implementation output drifted")
    report = paths.get(EVIDENCE_REPORT)
    report_catalog = catalog.get(EVIDENCE_REPORT)
    if (
        report is None
        or report.get("availability_phase") != "evidence"
        or report.get("consumption_phase") != "evidence"
        or report.get("access") != "write"
        or report.get("output_owner") != TASK_ID
        or edges.get(EVIDENCE_REPORT) != EVIDENCE_PRODUCER_ID
        or report_catalog is None
        or report_catalog.get("availability_phase") != "evidence"
        or any(task["negative_tests"].count(row) != 1 for row in NEGATIVE_ROWS)
    ):
        raise ValidationFailure("V107 V1-065 evidence boundary drifted")
    proof = _proof_contract(generation["proof_modules"])
    if proof["expanded_case_count"] != 250:
        raise ValidationFailure("V107 V1-065 proof-case cardinality drifted")
    next_task = _graph_task(generation["task_graph"])
    next_key = (
        next_task["execution_epoch"],
        next_task["unified_barrier"],
        next_task["lane_rank"],
        next_task["id"],
    )
    if next_key != (1, 31, 4, "V1-065"):
        raise ValidationFailure("V107 next-ready canonical key drifted")


def _validate_invalidation(root: Path, generation: dict[str, Any]) -> None:
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v109"
        or invalidation.get("generation") != "product-orchestration-v107"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor != _successor_invalidation(root, descendants)
        or len(descendants) != 156
    ):
        raise ValidationFailure("V107 successor invalidation closure mismatch")
    for retained in (
        "V1-064S#implementation",
        "V1-068P#implementation",
        "V1-069A#implementation",
        "V1-083#implementation",
        "V1-101#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V107 invalidated retained phase {retained}")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    digest = hashlib.sha256((root / V106_POINTER).read_bytes()).hexdigest()
    if digest != V106_POINTER_SHA256:
        raise ValidationFailure("immutable Product V106 predecessor drift")
    if generation.get("generation") != "product-orchestration-v107":
        raise ValidationFailure("V107 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v107",
        "task_io": "tetra.v1.roadmap.task-io.v107",
        "capabilities": "tetra.v1.external-capabilities.v106",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v106",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v107",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v107",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v106"
        ),
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V107 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v107":
            raise ValidationFailure(f"V107 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V106 authority locator remains: " + ", ".join(stale)
        )
    _validate_language_api_output_contract(root, generation)
    _validate_invalidation(root, generation)
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    if generation != _build_generation(root):
        raise ValidationFailure("V107 generation differs from the exact successor")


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
        "v1_065_expanded_proof_case_count": proof["expanded_case_count"],
        "expanded_proof_case_count": generation["proof_cases"][
            "expanded_case_count"
        ],
        "invalidated_phase_count": len(invalidated),
        "authority_repair_owner_task_id": "V1-100",
        "source_binding_count": len(SOURCE_PATHS),
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V107 V1-065 output-phase repair\n\n"
        "V107 preserves immutable V106 and all completed work outside the "
        "V1-065 descendant closure. It makes only the Actor language API "
        "contract writable during implementation. It preserves its owner "
        "and producer edge. The Actor mailbox memory report and its evidence "
        "producer remain evidence-only. V1-065 "
        "remains the next canonical repository-local implementation phase.\n"
    )


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    for index, key in enumerate((
        "task_graph", "task_io", "capabilities", "evidence", "proof_modules",
        "proof_cases", "invalidation", "coverage", "local_output_catalog",
    )):
        values[OUTPUT_ORDER[index]] = _json_bytes(
            generation[key], canonical=True
        )
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes({
        "schema": "tetra.v1.roadmap-authority-registry.v107",
        "generation": "product-orchestration-v107",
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
    }, canonical=True)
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
        "schema": "tetra.v1.roadmap.output-content-registry.v106",
        "generation": "product-orchestration-v107",
        "rows": output_rows,
        "row_count": len(output_rows),
    }, canonical=True)
    values[OUTPUT_ORDER[12]] = _appendix().encode("utf-8")
    values[SCOPED_PROOF_CASES_PATH] = _json_bytes(
        generation["scoped_proof_cases"], canonical=True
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
        "schema": "tetra.v1.roadmap.generation-closure.v105",
        "generation": "product-orchestration-v107",
        "members": closure_members,
        "member_count": len(closure_members),
        "source_rows": source_rows,
        "source_row_count": len(source_rows),
    }, canonical=True)
    content_rows = [
        {
            "path": path,
            "bytes_u64": str(len(values[path])),
            "sha256": hashlib.sha256(values[path]).hexdigest(),
        }
        for path in OUTPUT_ORDER[:-1]
    ]
    generation_digest = hashlib.sha256(
        b"tetra-product-orchestration-v107\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v107",
        "manifest_version": 107,
        "generation": "product-orchestration-v107",
        "active": True,
        "predecessor": {
            "path": V106_POINTER,
            "sha256": V106_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V107 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V107 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V107 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V107 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V107 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V106._matches_output(path, expected)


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
                "authoritative V107 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V107 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v107-stage-", dir=root))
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
                "published V107 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V107 V1-065 output-phase renderer"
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
        print(f"product-orchestration-v107: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
