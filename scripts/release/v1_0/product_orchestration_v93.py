#!/usr/bin/env python3
"""Publish V93 with a canonical Surface registry lane policy."""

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
    """The V93 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V92_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v92.py"
V92_POINTER = "docs/contracts/release/v1-authority-manifest.v92.json"
V92_POINTER_SHA256 = (
    "c80c92a30f8d8389d87d52fe74ae650c618a9af479bad235fd30d410789fe307"
)
V92_SOURCE_COMMIT = "b0dcbe471fec108d3eddee813b83e32379e1cb42"
TASK_ID = "V1-044"
SOURCE_PHASE = "V1-044#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
KERNEL_ARCHITECTURE = "docs/architecture/execution_kernel_v1.md"
SURFACE_ARCHITECTURE = "docs/architecture/surface_execution_and_evidence_v1.md"
PRODUCTION_SUCCESSOR_PATH = (
    "docs/architecture/"
    "surface_persistent_worker_production_integration_successor_v1.md"
)
SUCCESSOR_PATH = (
    "docs/architecture/surface_program_registry_lane_policy_successor_v1.md"
)
V92_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v92_v1_044_surface_persistent_worker_"
    "production_integration_successor_test.py"
)
V93_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v93_v1_044_surface_registry_lane_policy_"
    "successor_test.py"
)
SURFACE_DESCRIPTOR_SHA256 = (
    "58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2"
)
SURFACE_REGISTRY_SHA256 = (
    "e8117d2143d1ce4f18ea1d796c1dd4997cb5e8820b0e0222c5534350a03cfc53"
)
SURFACE_REGISTRY = (
    "tetra.exec.program-dispatch-registry.v1\n"
    "entry_count|3\n"
    "entry|00000001|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=4\n"
    "entry|00000002|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=4\n"
    "entry|00000003|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=4\n"
)
NORMATIVE_PROJECTION = """\
schema=tetra.surface.program-registry-lane-policy-successor.v1
decision=ADR-SURFACE-PROGRAM-REGISTRY-LANE-POLICY-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v92.json
predecessor_sha256=c80c92a30f8d8389d87d52fe74ae650c618a9af479bad235fd30d410789fe307
predecessor_source_commit=b0dcbe471fec108d3eddee813b83e32379e1cb42
task_id=V1-044
source_phase=V1-044#implementation
next_ready_phase=V1-044#implementation
kernel_registry_grammar=UNCHANGED
surface_descriptor_digest=58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2
surface_registry_lane_policy=lanes=4
surface_job_lane_rule=1_to_registry_maximum
actor_registry_lane_policy=lanes=1_exact
range_token_lanes_1_dotdot_4=FORBIDDEN
surface_registry_sha256=e8117d2143d1ce4f18ea1d796c1dd4997cb5e8820b0e0222c5534350a03cfc53
added_input=docs/architecture/surface_program_registry_lane_policy_successor_v1.md
product_output_change=NONE
focused_command_change=NONE
invalidation_source=V1-044#implementation
prior_bootstrap_trust_reusable=true
prior_product_implementation_reusable_outside_invalidation=true
prior_product_evidence_reusable=false
"""
IMPLEMENTATION_CLAUSE = (
    " Apply ADR-SURFACE-PROGRAM-REGISTRY-LANE-POLICY-SUCCESSOR-V1 exactly. "
    "Emit `lanes=4` for each Surface entry and treat it as the maximum admitted "
    "job lane count; accept one through four lanes. Preserve exact Actor lane "
    "one and reject the non-grammar `lanes=1..4` token."
)
NEGATIVE_CLAUSE = (
    " Reject `lanes=1..4`, treating a Surface maximum as an exact job lane "
    "count, an Actor lane count other than one, or a registry whose concrete "
    "SHA-256 differs from the generated provider note."
)
DONE_SUFFIX = (
    " The compiler emits the exact three-row `lanes=4` Surface registry with "
    "SHA-256 e8117d2143d1ce4f18ea1d796c1dd4997cb5e8820b0e0222c5534350a03cfc53 "
    "and the Kernel admits job lane counts one through that row maximum."
)
EXPECTED_CASE_DELTA = 3

SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v93"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v93"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v93.json",
    "docs/contracts/release/v1-roadmap-task-io.v93.json",
    "docs/contracts/release/v1-external-capabilities.v92.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v92.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v93.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v93.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v95.json",
    "docs/contracts/release/v1-roadmap-coverage.v93.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v92.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v93.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v92.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v91.json",
    (
        "docs/plans/2026-08-22-tetra-v1-product-orchestration-v93-v1-044-"
        "surface-program-registry-lane-policy-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v93.json",
    "docs/contracts/release/v1-authority-manifest.v93.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V92_POINTER,
    "scripts/release/v1_0/product_orchestration_v92.py",
    "scripts/release/v1_0/validate-v1-roadmap-v92.py",
    V92_TEST_PATH,
    "scripts/release/v1_0/product_orchestration_v93.py",
    "scripts/release/v1_0/validate-v1-roadmap-v93.py",
    V93_TEST_PATH,
    KERNEL_ARCHITECTURE,
    SURFACE_ARCHITECTURE,
    PRODUCTION_SUCCESSOR_PATH,
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v93-transaction.json"


def _load_v92_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v92_for_v93", V92_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V92 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V92 = _load_v92_module()
_BASE = _V92._BASE
_V63 = _V92._V63
_PHASE_PROJECTION = _V92._PHASE_PROJECTION
_PATH_REPLACEMENTS = dict(zip(_V92.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V92._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V92._load(root, relative)


def validate_v92_snapshot(root: Path) -> None:
    if hashlib.sha256((root / V92_POINTER).read_bytes()).hexdigest() != V92_POINTER_SHA256:
        raise ValidationFailure("immutable Product V92 predecessor drift")
    generation = _V92.load_generation(root)
    _V92.validate_generation(root, generation)


def load_v92_generation(root: Path) -> dict[str, Any]:
    validate_v92_snapshot(root)
    return _V92.load_generation(root)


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
        ("product-orchestration-v92", "product-orchestration-v93"),
        ("tetra.v1.roadmap.task-graph.v92", "tetra.v1.roadmap.task-graph.v93"),
        ("tetra.v1.roadmap.task-io.v92", "tetra.v1.roadmap.task-io.v93"),
        ("tetra.v1.external-capabilities.v91", "tetra.v1.external-capabilities.v92"),
        (
            "tetra.v1.roadmap.evidence-contracts.v91",
            "tetra.v1.roadmap.evidence-contracts.v92",
        ),
        ("tetra.v1.roadmap.proof-registry.v92", "tetra.v1.roadmap.proof-registry.v93"),
        (
            "tetra.v1.roadmap.proof-case-manifest.v92",
            "tetra.v1.roadmap.proof-case-manifest.v93",
        ),
        ("tetra.v1.roadmap.proof-cases.v92", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v94", "tetra.v1.invalidation-graph.v95"),
        ("tetra.v1.roadmap.coverage.v92", "tetra.v1.roadmap.coverage.v93"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v91",
            "tetra.v1.roadmap.local-output-contract-catalog.v92",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v92",
            "tetra.v1.roadmap-authority-registry.v93",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v91",
            "tetra.v1.roadmap.output-content-registry.v92",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v90",
            "tetra.v1.roadmap.generation-closure.v91",
        ),
        ("tetra.v1.authority-manifest.v92", "tetra.v1.authority-manifest.v93"),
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
    return _V92.authority_read_path(locator)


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
    return _V92._descendants(nodes, edges, order, source)


def validate_lane_policy_successor(root: Path, payload: str | None = None) -> None:
    kernel = (root / KERNEL_ARCHITECTURE).read_text(encoding="utf-8")
    surface = (root / SURFACE_ARCHITECTURE).read_text(encoding="utf-8")
    if (
        "lane_policy|lanes=1|lanes=2|lanes=3|lanes=4" not in kernel
        or "|lanes=1..4" not in surface
    ):
        raise ValidationFailure("V92 registry contradiction source drifted")
    if hashlib.sha256(SURFACE_REGISTRY.encode("utf-8")).hexdigest() != SURFACE_REGISTRY_SHA256:
        raise ValidationFailure("V93 canonical Surface registry digest drifted")
    text = (
        (root / SUCCESSOR_PATH).read_text(encoding="utf-8")
        if payload is None
        else payload
    )
    begin = (
        "<!-- BEGIN SURFACE_PROGRAM_REGISTRY_LANE_POLICY_SUCCESSOR_V1 -->\n"
        "```text\n"
    )
    end = (
        "```\n<!-- END SURFACE_PROGRAM_REGISTRY_LANE_POLICY_SUCCESSOR_V1 -->"
    )
    if text == NORMATIVE_PROJECTION:
        projection = text
    elif text.count(begin) == 1 and text.count(end) == 1:
        projection = text.split(begin, 1)[1].split(end, 1)[0]
    else:
        raise ValidationFailure("V93 lane-policy projection is absent")
    if projection != NORMATIVE_PROJECTION:
        raise ValidationFailure("V93 lane-policy projection drifted")
    if SURFACE_REGISTRY not in text:
        raise ValidationFailure("V93 canonical Surface registry fragment is absent")


def write_contract_sources(root: Path) -> dict[str, Any]:
    validate_lane_policy_successor(root)
    return {"mode": "write-contracts", "status": "current", "written": []}


def _repair_lane_policy(generation: dict[str, Any]) -> None:
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    files = detail["files"]
    prior_marker = "E:" + PRODUCTION_SUCCESSOR_PATH
    marker = "E:" + SUCCESSOR_PATH
    if files.count(prior_marker) != 1 or marker in files:
        raise ValidationFailure("V92 lane-policy input boundary drifted")
    files.insert(files.index(prior_marker) + 1, marker)
    old_forbidden = detail["forbidden"]
    old_done = detail["done"]
    if (
        IMPLEMENTATION_CLAUSE in detail["implement"][2]
        or NEGATIVE_CLAUSE in old_forbidden
        or DONE_SUFFIX in old_done
    ):
        raise ValidationFailure("V92 lane-policy successor text already present")
    detail["implement"][2] += IMPLEMENTATION_CLAUSE
    detail["forbidden"] = old_forbidden + NEGATIVE_CLAUSE
    detail["done"] = old_done + DONE_SUFFIX

    task = _io_task(generation["task_io"])
    if any(row["locator"] == SUCCESSOR_PATH for row in task["paths"]):
        raise ValidationFailure("V92 already contains the V93 successor input")
    task["paths"].append(authority_read_path(SUCCESSOR_PATH))
    task["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))
    if task["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V92 V1-044 task negative contract drifted")
    task["negative_tests"][0] = detail["forbidden"]

    _V63._regenerate_input_family(generation, TASK_ID)
    read_inputs = sorted(
        (row["locator"] for row in task["paths"] if row["access"] != "write"),
        key=str.encode,
    )
    proof = _proof_contract(generation["proof_modules"])
    for claim in proof["done_claims"]:
        claim["input_locator_ids"] = copy.deepcopy(read_inputs)
        if claim["claim_kind"] == "TASK_AGGREGATE":
            claim["summary"] = detail["done"]
            claim["provenance_text_sha256"] = hashlib.sha256(
                detail["done"].encode("utf-8")
            ).hexdigest()
    if proof["forbidden_rules"][0]["summary"] != old_forbidden:
        raise ValidationFailure("V92 V1-044 proof negative contract drifted")
    proof["forbidden_rules"][0]["summary"] = detail["forbidden"]
    proof["forbidden_rules"][0]["provenance_text_sha256"] = hashlib.sha256(
        detail["forbidden"].encode("utf-8")
    ).hexdigest()
    if not task["evidence_requirements"] or task["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V92 V1-044 aggregate evidence text drifted")
    task["evidence_requirements"][-1] = detail["done"]
    evidence = _evidence_contract(generation["evidence"])
    if evidence["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V92 V1-044 evidence negative contract drifted")
    evidence["negative_tests"][0] = detail["forbidden"]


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
        "generation": "product-orchestration-v93",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = load_v92_generation(root)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v93"
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v93",
        "task_io": "tetra.v1.roadmap.task-io.v93",
        "capabilities": "tetra.v1.external-capabilities.v92",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v92",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v93",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v93",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v92"
        ),
    }
    for key, schema in schemas.items():
        generation[key].update({
            "schema": schema,
            "generation": "product-orchestration-v93",
        })
    _repair_lane_policy(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V93 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v95",
        "generation": "product-orchestration-v93",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "SURFACE_PROGRAM_REGISTRY_LANE_POLICY_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "SURFACE_REGISTRY_LANE_POLICY_NOT_IN_KERNEL_GRAMMAR",
            "observed_failure_codes": [
                "SURFACE_REGISTRY_USES_LANES_RANGE_TOKEN",
                "KERNEL_REGISTRY_GRAMMAR_REJECTS_LANES_RANGE_TOKEN",
                "V1_044_EXACT_REGISTRY_CANNOT_VALIDATE",
            ],
            "mismatched_task_ids": [TASK_ID],
            "decision_successor_path": SUCCESSOR_PATH,
            "predecessor_source_commit": V92_SOURCE_COMMIT,
            "kernel_registry_grammar_change": "NONE",
            "surface_descriptor_digest_change": "NONE",
            "surface_registry_lane_policy": "lanes=4_maximum",
            "surface_registry_sha256": SURFACE_REGISTRY_SHA256,
            "added_input_locators": [SUCCESSOR_PATH],
            "added_output_locators": [],
            "focused_command_change": "NONE",
            "repaired_authority_locators": list(OUTPUT_ORDER),
            "repaired_contract_fields": [
                "surface_registry_lane_policy_maximum_semantics",
                "surface_registry_exact_three_row_bytes",
                "surface_registry_concrete_sha256",
                "v1_044_lane_policy_successor_input_closure",
                "v1_044_lane_policy_proof_evidence_closure",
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
            "V93 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V93 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V93 {key} digest closure drifted")
    predecessor = load_v92_generation(root)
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
        if task_id == TASK_ID:
            expected += EXPECTED_CASE_DELTA
        if len(manifest["cases"]) != expected:
            raise ValidationFailure(f"V93 {task_id} proof-case cardinality drifted")
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"] + EXPECTED_CASE_DELTA
    ):
        raise ValidationFailure("V93 global proof-case cardinality drifted")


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
        raise ValidationFailure("WK-EXE-02 V93 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        mutation = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if mutation["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(f"{task['task_id']} V93 mutation authority is stale")
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V93 product runner owner path drifted"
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
        or scoped.get("generation") != "product-orchestration-v93"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V93 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V93 proof input binding drifted: {locator}")
    command = next(
        row for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    if command["argv"][command["argv"].index("--proof-cases") + 1] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V93 V1-023I command lost scoped registry")


def _validate_lane_policy_contract(root: Path, generation: dict[str, Any]) -> None:
    validate_lane_policy_successor(root)
    predecessor = _replace(copy.deepcopy(load_v92_generation(root)))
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
        {key: value for key, value in current_graph.items() if key != TASK_ID}
        != {key: value for key, value in old_graph.items() if key != TASK_ID}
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
        raise ValidationFailure("V93 changed a task outside V1-044")
    task = current_io[TASK_ID]
    old_task = old_io[TASK_ID]
    paths = {row["locator"]: row for row in task["paths"]}
    old_paths = {row["locator"]: row for row in old_task["paths"]}
    if (
        {key: value for key, value in paths.items() if key != SUCCESSOR_PATH}
        != old_paths
        or paths.get(SUCCESSOR_PATH) != authority_read_path(SUCCESSOR_PATH)
        or task["declared_output_locators"] != old_task["declared_output_locators"]
        or task["command_output_edges"] != old_task["command_output_edges"]
        or task["commands"] != old_task["commands"]
    ):
        raise ValidationFailure("V93 V1-044 successor delta is not exact")
    detail = current_graph[TASK_ID]["authored_task_detail"]
    if (
        "E:" + SUCCESSOR_PATH not in detail["files"]
        or IMPLEMENTATION_CLAUSE not in detail["implement"][2]
        or NEGATIVE_CLAUSE not in detail["forbidden"]
        or DONE_SUFFIX not in detail["done"]
        or task["negative_tests"][0] != detail["forbidden"]
        or task["evidence_requirements"][-1] != detail["done"]
    ):
        raise ValidationFailure("V93 authored lane-policy contract drifted")
    proof = _proof_contract(generation["proof_modules"])
    read_inputs = sorted(
        (row["locator"] for row in task["paths"] if row["access"] != "write"),
        key=str.encode,
    )
    if any(row["input_locator_ids"] != read_inputs for row in proof["done_claims"]):
        raise ValidationFailure("V93 V1-044 proof input closure drifted")
    evidence = _evidence_contract(generation["evidence"])
    if evidence["negative_tests"][0] != detail["forbidden"]:
        raise ValidationFailure("V93 evidence negative projection drifted")


def _validate_invalidation(generation: dict[str, Any]) -> None:
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v95"
        or invalidation.get("generation") != "product-orchestration-v93"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "SURFACE_PROGRAM_REGISTRY_LANE_POLICY_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("added_input_locators") != [SUCCESSOR_PATH]
        or successor.get("added_output_locators") != []
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable_outside_invalidation")
        is not True
        or successor.get("prior_product_evidence_reusable") is not False
    ):
        raise ValidationFailure("V93 successor invalidation closure mismatch")
    for retained in (
        "V1-023I#implementation", "V1-032R#implementation",
        "V1-040#implementation", "V1-041#implementation",
        "V1-042#implementation", "V1-042S#implementation",
        "V1-043#implementation", "V1-076A#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V93 invalidated retained phase {retained}")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V92_POINTER).read_bytes()).hexdigest() != V92_POINTER_SHA256:
        raise ValidationFailure("immutable Product V92 predecessor drift")
    if generation.get("generation") != "product-orchestration-v93":
        raise ValidationFailure("V93 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v93",
        "task_io": "tetra.v1.roadmap.task-io.v93",
        "capabilities": "tetra.v1.external-capabilities.v92",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v92",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v93",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v93",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v92"
        ),
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V93 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v93":
            raise ValidationFailure(f"V93 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V92 authority locator remains: " + ", ".join(stale)
        )
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    _validate_lane_policy_contract(root, generation)
    _validate_invalidation(generation)
    if generation != _build_generation(root):
        raise ValidationFailure("V93 generation differs from the exact successor")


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
        "v1_044_expanded_proof_case_count": proof["expanded_case_count"],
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
        "# Tetra v1 Product Orchestration V93 Surface registry lane policy\n\n"
        "V93 preserves immutable V92 and completed work outside the V1-044 "
        "descendant closure. It keeps the Kernel grammar and product outputs "
        "unchanged. Surface registry rows use `lanes=4` as a maximum, so each "
        "entry admits one through four job lanes.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v93",
        "generation": "product-orchestration-v93",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v92",
        "generation": "product-orchestration-v93",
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
        "schema": "tetra.v1.roadmap.generation-closure.v91",
        "generation": "product-orchestration-v93",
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
        b"tetra-product-orchestration-v93\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v93",
        "manifest_version": 93,
        "generation": "product-orchestration-v93",
        "active": True,
        "predecessor": {
            "path": V92_POINTER,
            "sha256": V92_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V93 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V93 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V93 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V93 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V92._matches_output(path, expected)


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
                "authoritative V93 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V93 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v93-stage-", dir=root))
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
                "published V93 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V93 Surface lane-policy successor renderer"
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
        print(f"product-orchestration-v93: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
