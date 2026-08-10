#!/usr/bin/env python3
"""Publish V53 with owned V1-023A focused proof tests."""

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
    """The V53 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V52_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v52.py"
V52_POINTER = "docs/contracts/release/v1-authority-manifest.v52.json"
V52_POINTER_SHA256 = (
    "3ac5c508e93683bdb934fd5d71eaaf17e534abcfd0526eb2349809a158e07177"
)
TASK_ID = "V1-023A"
SOURCE_PHASE = "V1-023A#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
IMPLEMENTATION_PRODUCER_ID = "V1-023A.implementation_producer.0"
FOCUSED_COMMAND_ID = "V1-023A.tdd.1"
TEST_PATHS = (
    "compiler/internal/format/tobj/memory_runtime_v2_contract_test.go",
    "compiler/internal/callabi/memory_runtime_v2_contract_test.go",
)
NEGATIVE_ROW = (
    "Reject a focused V1-023A proof command that selects zero MemoryRuntimeV2 "
    "or stale-memrt tests."
)
SUCCESSOR_PATH = (
    "docs/architecture/memrt_v2_focused_test_ownership_successor_v1.md"
)


def _load_v52_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v52_for_v53", V52_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V52 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V52 = _load_v52_module()
_BASE = _V52._BASE
_PHASE_PROJECTION = _V52._PHASE_PROJECTION
_DIGESTS = _V52._DIGESTS

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v53.json",
    "docs/contracts/release/v1-roadmap-task-io.v53.json",
    "docs/contracts/release/v1-external-capabilities.v52.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v52.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v53.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v53.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v53.json",
    "docs/contracts/release/v1-roadmap-coverage.v53.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v52.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v53.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v52.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v51.json",
    "docs/plans/2026-08-10-tetra-v1-product-orchestration-v53-v1-023a-focused-tests.md",
    "docs/contracts/release/v1-authority-manifest.v53.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V52_POINTER,
    "scripts/release/v1_0/product_orchestration_v52.py",
    "scripts/release/v1_0/validate-v1-roadmap-v52.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v52_v1_023a_output_phase_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v53.py",
    "scripts/release/v1_0/validate-v1-roadmap-v53.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v53_v1_023a_focused_test_ownership_successor_test.py"
    ),
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v53-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V52.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V52._json_bytes(value, canonical=canonical)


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
        ("product-orchestration-v52", "product-orchestration-v53"),
        ("tetra.v1.roadmap.task-graph.v52", "tetra.v1.roadmap.task-graph.v53"),
        ("tetra.v1.roadmap.task-io.v52", "tetra.v1.roadmap.task-io.v53"),
        ("tetra.v1.external-capabilities.v51", "tetra.v1.external-capabilities.v52"),
        (
            "tetra.v1.roadmap.evidence-contracts.v51",
            "tetra.v1.roadmap.evidence-contracts.v52",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v52",
            "tetra.v1.roadmap.proof-registry.v53",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v52",
            "tetra.v1.roadmap.proof-case-manifest.v53",
        ),
        ("tetra.v1.invalidation-graph.v54", "tetra.v1.invalidation-graph.v55"),
        ("tetra.v1.roadmap.coverage.v52", "tetra.v1.roadmap.coverage.v53"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v51",
            "tetra.v1.roadmap.local-output-contract-catalog.v52",
        ),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any], task_id: str = TASK_ID) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _graph_task(container: dict[str, Any], task_id: str = TASK_ID) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    if source not in {row["node_id"] for row in nodes}:
        raise ValidationFailure("V53 invalidation source is absent")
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
        "--proof-cases", OUTPUT_ORDER[5],
        "--task", task_id,
        "--case", "${TETRA_FAILURE_CASE_ID}",
        "--private-stage", "${TETRA_PRIVATE_STAGE}",
        "--capability-receipt-root", "${TETRA_CAPABILITY_RECEIPT_ROOT}",
        "--raw-result", "${TETRA_MUTATION_RESULT}",
    ]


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
        raise ValidationFailure("WK-EXE-02 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        command = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(
                f"{task['task_id']} active mutation authority is stale"
            )
        paths = {row["locator"]: row for row in task["paths"]}
        if (
            _BASE.STALE_CORPUS_PATH in paths
            or not _BASE.EXECUTOR_PATHS.issubset(paths)
        ):
            raise ValidationFailure(
                f"{task['task_id']} product runner owner path drifted"
            )
        for locator in _BASE.EXECUTOR_PATHS:
            row = paths[locator]
            if (
                row["access"] != "read"
                or row["producer"] != "WK-EXE-02"
                or row["baseline_producer"] != "WK-EXE-02"
                or row.get("output_owner") is not None
            ):
                raise ValidationFailure(
                    f"{task['task_id']} product runner ownership binding is invalid"
                )


def _new_path(locator: str) -> dict[str, Any]:
    return {
        "locator": locator,
        "kind": "file",
        "role": "new",
        "scope": "exact",
        "access": "write",
        "producer": TASK_ID,
        "baseline_producer": None,
        "output_owner": TASK_ID,
        "producer_closure": [TASK_ID],
        "baseline_state": "must_be_absent",
        "digest_rule": "sha256-exact-bytes",
        "availability_phase": "implementation",
        "consumption_phase": "implementation",
    }


def _new_edge(locator: str) -> dict[str, Any]:
    return {
        "locator": locator,
        "producer_command_id": IMPLEMENTATION_PRODUCER_ID,
        "transform_index": 0,
        "publication_boundary": "PRIVATE_STAGE_BEFORE_INTEGRATION",
    }


def _new_catalog_row(locator: str) -> dict[str, Any]:
    return {
        "task_id": TASK_ID,
        "locator": locator,
        "locator_kind": "LOCAL_FILE",
        "content_contract_kind": "BYTES",
        "schema_id": None,
        "availability_phase": "implementation",
    }


def _insert_before(values: list[Any], marker: Any, additions: list[Any]) -> None:
    try:
        index = values.index(marker)
    except ValueError as error:
        raise ValidationFailure(f"V52 insertion marker is absent: {marker}") from error
    values[index:index] = additions


def _repair_focused_test_ownership(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"])
    graph_task = _graph_task(generation["task_graph"])
    paths = {row["locator"] for row in task["paths"]}
    edges = {row["locator"] for row in task["command_output_edges"]}
    catalog = {
        row["locator"] for row in generation["local_output_catalog"]["rows"]
        if row["task_id"] == TASK_ID
    }
    authored = graph_task["authored_task_detail"]["files"]
    declared = task["declared_output_locators"]
    if any(
        locator in paths
        or locator in edges
        or locator in catalog
        or locator in declared
        or "N:" + locator in authored
        for locator in TEST_PATHS
    ):
        raise ValidationFailure("V52 already assigns a V1-023A focused test")
    command = next(row for row in task["commands"] if row["id"] == FOCUSED_COMMAND_ID)
    expected_argv = [
        "go", "test", "-buildvcs=false",
        "./compiler/internal/format/tobj", "./compiler/internal/callabi",
        "-run", "MemoryRuntimeV2|Stale.*Memrt", "-count=1",
    ]
    if command.get("argv") != expected_argv:
        raise ValidationFailure("V52 V1-023A focused command drifted")

    runtime_marker = "compiler/internal/runtimeabi"
    runtime_index = next(
        index for index, row in enumerate(task["paths"])
        if row["locator"] == runtime_marker
    )
    task["paths"][runtime_index:runtime_index] = [
        _new_path(locator) for locator in TEST_PATHS
    ]
    report_edge = next(
        row for row in task["command_output_edges"]
        if row["locator"] == _V52.REPORT_PATH
    )
    _insert_before(
        task["command_output_edges"], report_edge,
        [_new_edge(locator) for locator in TEST_PATHS],
    )
    _insert_before(
        task["declared_output_locators"], _V52.REPORT_PATH, list(TEST_PATHS)
    )
    report_requirement = (
        f"Exact declared output {_V52.REPORT_PATH} is valid and producer-bound."
    )
    _insert_before(
        task["evidence_requirements"], report_requirement,
        [
            f"Exact declared output {locator} is valid and producer-bound."
            for locator in TEST_PATHS
        ],
    )
    if NEGATIVE_ROW not in task["negative_tests"]:
        task["negative_tests"].append(NEGATIVE_ROW)

    memory_marker = "E:compiler/internal/runtimeabi/memory_runtime_v2.go"
    _insert_before(
        authored, memory_marker, ["N:" + locator for locator in TEST_PATHS]
    )
    rows = generation["local_output_catalog"]["rows"]
    report_catalog = next(
        row for row in rows
        if row["task_id"] == TASK_ID and row["locator"] == _V52.REPORT_PATH
    )
    _insert_before(
        rows, report_catalog, [_new_catalog_row(locator) for locator in TEST_PATHS]
    )


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V52.load_generation(root)
    _V52.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v53"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v53",
        "generation": "product-orchestration-v53",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v53",
        "generation": "product-orchestration-v53",
    })
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v52"
    generation["evidence"]["schema"] = "tetra.v1.roadmap.evidence-contracts.v52"
    generation["proof_modules"]["schema"] = "tetra.v1.roadmap.proof-registry.v53"
    generation["proof_cases"]["schema"] = (
        "tetra.v1.roadmap.proof-case-manifest.v53"
    )
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v53",
        "generation": "product-orchestration-v53",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v52",
        "generation": "product-orchestration-v53",
    })
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V53 versioned selector refresh is incomplete")
    _repair_focused_test_ownership(generation)
    _BASE._recompute_proof_closure(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v55",
        "generation": "product-orchestration-v53",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "V1_023A_FOCUSED_TEST_OWNERSHIP_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_023A_FOCUSED_GATE_SELECTED_ZERO_TESTS",
            "observed_failure_code": "V1_023A_FOCUSED_GATE_NO_TESTS_TO_RUN",
            "mismatched_task_id": TASK_ID,
            "mismatched_command_ids": [FOCUSED_COMMAND_ID],
            "assigned_output_locators": list(TEST_PATHS),
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable": True,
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


def _validate_focused_test_ownership(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"])
    graph_task = _graph_task(generation["task_graph"])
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
    authored = graph_task["authored_task_detail"]["files"]
    declared = task["declared_output_locators"]
    for locator in TEST_PATHS:
        path = paths.get(locator)
        catalog_row = catalog.get(locator)
        if (
            path != _new_path(locator)
            or edges.get(locator) != IMPLEMENTATION_PRODUCER_ID
            or declared.count(locator) != 1
            or catalog_row != _new_catalog_row(locator)
            or authored.count("N:" + locator) != 1
            or (
                f"Exact declared output {locator} is valid and producer-bound."
                not in task["evidence_requirements"]
            )
        ):
            raise ValidationFailure(f"V53 focused-test ownership drifted: {locator}")
    if NEGATIVE_ROW not in task["negative_tests"]:
        raise ValidationFailure("V53 zero-test negative row is missing")
    command = next(row for row in task["commands"] if row["id"] == FOCUSED_COMMAND_ID)
    if command.get("argv") != [
        "go", "test", "-buildvcs=false",
        "./compiler/internal/format/tobj", "./compiler/internal/callabi",
        "-run", "MemoryRuntimeV2|Stale.*Memrt", "-count=1",
    ]:
        raise ValidationFailure("V53 changed the focused command ABI")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V52_POINTER).read_bytes()).hexdigest() != V52_POINTER_SHA256:
        raise ValidationFailure("immutable Product V52 predecessor drift")
    if generation.get("generation") != "product-orchestration-v53":
        raise ValidationFailure("V53 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v53",
        "task_io": "tetra.v1.roadmap.task-io.v53",
        "capabilities": "tetra.v1.external-capabilities.v52",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v52",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v53",
        "proof_cases": "tetra.v1.roadmap.proof-case-manifest.v53",
        "coverage": "tetra.v1.roadmap.coverage.v53",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v52"
        ),
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V53 {key} schema mismatch")

    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V53 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    _V52._V51._V50._validate_proof_digests(generation)
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V53 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    proofs = {
        row["task_id"]: row
        for row in generation["proof_modules"]["proof_contracts"]
    }
    for evidence in generation["evidence"]["contracts"]:
        proof_sha = proofs[evidence["task_id"]]["proof_contract_sha256"]
        actual = evidence["validator_dispatch"]["pass_predicate"][
            "proof_contract_sha256"
        ]
        if actual != proof_sha:
            raise ValidationFailure(
                f"{evidence['task_id']} V53 evidence dispatch proof hash mismatch"
            )

    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old
        for old, new in zip(_V52.OUTPUT_ORDER, OUTPUT_ORDER, strict=True)
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V52 authority locator remains: " + ", ".join(stale)
        )
    _validate_runner_ownership(generation)
    _V52._V51._V50._V49._V48._validate_v1_041v_runtime_harness(
        root, generation
    )
    _V52._validate_repair(generation)
    v1_033 = _io_task(generation["task_io"], "V1-033")
    if (
        _V52._V51._command(
            v1_033, _V52._V51.INTEGRATION_COMMAND_ID
        ).get("argv")
        != _V52._V51.NEW_INTEGRATION_ARGV
        or _V52._V51.NEGATIVE_ROW not in v1_033["negative_tests"]
    ):
        raise ValidationFailure("V53 lost the V51 V1-033 integration repair")
    _validate_focused_test_ownership(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v55"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "V1_023A_FOCUSED_TEST_OWNERSHIP_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_023A_FOCUSED_GATE_SELECTED_ZERO_TESTS"
        or successor.get("observed_failure_code")
        != "V1_023A_FOCUSED_GATE_NO_TESTS_TO_RUN"
        or successor.get("mismatched_task_id") != TASK_ID
        or successor.get("mismatched_command_ids") != [FOCUSED_COMMAND_ID]
        or successor.get("assigned_output_locators") != list(TEST_PATHS)
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable") is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V53 successor invalidation closure mismatch")
    for retained in (
        "V1-021#implementation", "V1-022#implementation",
        "V1-033#implementation", "V1-041#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V53 invalidated retained phase {retained}")


def validate_predecessor(root: Path) -> None:
    if hashlib.sha256((root / V52_POINTER).read_bytes()).hexdigest() != V52_POINTER_SHA256:
        raise ValidationFailure("immutable Product V52 predecessor drift")
    _V52.validate_generation(root, _V52.load_generation(root))


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "waiting_external_capabilities": [
            _V52._V51._V50._V49._V48.CAPABILITY_ID,
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _DIGESTS.CAPABILITY_V2,
            "CAP-SURFACE-INPUT-SNAPSHOT-V1",
        ],
        "proof_ref_mismatch_count": len(_BASE._proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "v1_023a_owned_focused_test_count": len(TEST_PATHS),
        "expanded_proof_case_count": generation["proof_cases"][
            "expanded_case_count"
        ],
        "invalidated_phase_count": len(invalidated),
        "authority_repair_owner_task_id": "V1-100",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable": True,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V53 V1-023A focused-test repair\n\n"
        "V53 preserves immutable V52, bootstrap trust and every completed "
        "predecessor implementation. The exact V1-023A downstream focused "
        "command exits zero while both packages report `[no tests to run]`, and "
        "V52 gives V1-023A no writable test path in either package. V53 assigns "
        "two exact new test outputs to V1-023A, keeps the focused command "
        "unchanged, refreshes every selector and dependent proof digest, and "
        "invalidates exactly the descendant closure from "
        "`V1-023A#implementation`. No production ownership, compatibility "
        "fallback, stale restamp, simulated capability or evidence promotion is "
        "added.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v53",
        "generation": "product-orchestration-v53",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v52",
        "generation": "product-orchestration-v53",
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
        "schema": "tetra.v1.roadmap.generation-closure.v51",
        "generation": "product-orchestration-v53",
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
        b"tetra-product-orchestration-v53\0"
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
        "prior_product_implementation_reusable": True,
        "prior_product_evidence_reusable": False,
    })
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v53",
        "manifest_version": 53,
        "generation": "product-orchestration-v53",
        "active": True,
        "predecessor": {
            "path": V52_POINTER,
            "sha256": V52_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V53 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V53 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V53 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V53 active manifest is not canonical JSON")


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
                "authoritative V53 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V53 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v53-stage-", dir=root))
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
                "published V53 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V53 V1-023A focused-test renderer"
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
        print(f"product-orchestration-v53: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
