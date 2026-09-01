#!/usr/bin/env python3
"""Publish V52 with coherent V1-023A generated-contract output phases."""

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
    """The V52 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V51_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v51.py"
V51_POINTER = "docs/contracts/release/v1-authority-manifest.v51.json"
V51_POINTER_SHA256 = (
    "dd75a9cbc44518396496c95b40e8990c97b3f41c657d411147dee99e114d586c"
)
TASK_ID = "V1-023A"
SOURCE_PHASE = "V1-023A#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
IMPLEMENTATION_PRODUCER_ID = "V1-023A.implementation_producer.0"
REPORT_PATH = "reports/v1_0/memory/memrt-v2-contracts.json"
REPAIR_PATHS = (
    "compiler/internal/runtimeabi/memrt_worker_tls_control_v1.go",
    "compiler/internal/runtimeabi/memrt_worker_tls_control_v1_test.go",
    "docs/contracts/memory/memory-domain-binding-layout.v1.json",
    "docs/contracts/memory/memory-domain-owner-layout.v1.json",
    "docs/contracts/memory/memory-runtime-v2-full-provider.v1.json",
    "docs/contracts/memory/memrt-allocator-authority-layout.v1.json",
    "docs/contracts/memory/memrt-lifecycle-binding.v1.json",
    "docs/contracts/memory/memrt-process-root-layout.v2.json",
    "docs/contracts/memory/memrt-typed-owner-directory-layout.v2.json",
    "docs/contracts/memory/memrt-worker-tls-control.v1.json",
)
NEGATIVE_ROWS = (
    "Reject a V1-023A implementation-producer edge whose generated contract path or local catalog row remains evidence-only.",
    "Reject promotion of the generated memrt-v2 evidence report into the implementation phase.",
)
SUCCESSOR_PATH = (
    "docs/architecture/memrt_v2_contract_output_phase_successor_v1.md"
)


def _load_v51_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v51_for_v52", V51_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V51 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V51 = _load_v51_module()
_BASE = _V51._BASE
_PHASE_PROJECTION = _V51._PHASE_PROJECTION
_DIGESTS = _V51._DIGESTS

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v52.json",
    "docs/contracts/release/v1-roadmap-task-io.v52.json",
    "docs/contracts/release/v1-external-capabilities.v51.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v51.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v52.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v52.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v52.json",
    "docs/contracts/release/v1-roadmap-coverage.v52.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v51.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v52.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v51.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v50.json",
    "docs/plans/2026-08-10-tetra-v1-product-orchestration-v52-v1-023a-output-phase.md",
    "docs/contracts/release/v1-authority-manifest.v52.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V51_POINTER,
    "scripts/release/v1_0/product_orchestration_v51.py",
    "scripts/release/v1_0/validate-v1-roadmap-v51.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v51_v1_033_integration_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v52.py",
    "scripts/release/v1_0/validate-v1-roadmap-v52.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v52_v1_023a_output_phase_successor_test.py"
    ),
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v52-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V51.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V51._json_bytes(value, canonical=canonical)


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
        ("product-orchestration-v51", "product-orchestration-v52"),
        ("tetra.v1.roadmap.task-graph.v51", "tetra.v1.roadmap.task-graph.v52"),
        ("tetra.v1.roadmap.task-io.v51", "tetra.v1.roadmap.task-io.v52"),
        ("tetra.v1.external-capabilities.v50", "tetra.v1.external-capabilities.v51"),
        (
            "tetra.v1.roadmap.evidence-contracts.v50",
            "tetra.v1.roadmap.evidence-contracts.v51",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v51",
            "tetra.v1.roadmap.proof-registry.v52",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v51",
            "tetra.v1.roadmap.proof-case-manifest.v52",
        ),
        ("tetra.v1.invalidation-graph.v53", "tetra.v1.invalidation-graph.v54"),
        ("tetra.v1.roadmap.coverage.v51", "tetra.v1.roadmap.coverage.v52"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v50",
            "tetra.v1.roadmap.local-output-contract-catalog.v51",
        ),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any], task_id: str = TASK_ID) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    if source not in {row["node_id"] for row in nodes}:
        raise ValidationFailure("V52 invalidation source is absent")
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


def _repair_v1_023a_output_phase(generation: dict[str, Any]) -> None:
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
    for locator in REPAIR_PATHS:
        path = paths.get(locator)
        catalog_row = catalog.get(locator)
        if (
            path is None
            or path.get("availability_phase") != "evidence"
            or path.get("consumption_phase") != "evidence"
            or path.get("access") != "write"
            or path.get("output_owner") != TASK_ID
            or edges.get(locator) != IMPLEMENTATION_PRODUCER_ID
            or catalog_row is None
            or catalog_row.get("availability_phase") != "evidence"
        ):
            raise ValidationFailure(
                f"V51 V1-023A output-phase contradiction is absent: {locator}"
            )
    report = paths.get(REPORT_PATH)
    report_catalog = catalog.get(REPORT_PATH)
    if (
        report is None
        or report.get("availability_phase") != "evidence"
        or report.get("consumption_phase") != "evidence"
        or report.get("access") != "write"
        or report.get("output_owner") != TASK_ID
        or edges.get(REPORT_PATH) != "V1-023A.producer.0"
        or report_catalog is None
        or report_catalog.get("availability_phase") != "evidence"
    ):
        raise ValidationFailure("V51 V1-023A evidence report boundary drifted")
    for locator in REPAIR_PATHS:
        paths[locator]["availability_phase"] = "implementation"
        paths[locator]["consumption_phase"] = "implementation"
        catalog[locator]["availability_phase"] = "implementation"
    for row in NEGATIVE_ROWS:
        if row not in task["negative_tests"]:
            task["negative_tests"].append(row)


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V51.load_generation(root)
    _V51.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v52"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v52",
        "generation": "product-orchestration-v52",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v52",
        "generation": "product-orchestration-v52",
    })
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v51"
    generation["evidence"]["schema"] = "tetra.v1.roadmap.evidence-contracts.v51"
    generation["proof_modules"]["schema"] = "tetra.v1.roadmap.proof-registry.v52"
    generation["proof_cases"]["schema"] = (
        "tetra.v1.roadmap.proof-case-manifest.v52"
    )
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v52",
        "generation": "product-orchestration-v52",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v51",
        "generation": "product-orchestration-v52",
    })
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V52 versioned selector refresh is incomplete")
    _repair_v1_023a_output_phase(generation)
    _BASE._recompute_proof_closure(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v54",
        "generation": "product-orchestration-v52",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "V1_023A_CONTRACT_OUTPUT_PHASE_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_023A_GENERATED_CONTRACT_OUTPUT_PHASE_MISMATCH",
            "observed_failure_code": "V1_023A_IMPLEMENTATION_OUTPUT_NOT_WRITABLE",
            "mismatched_task_id": TASK_ID,
            "mismatched_command_ids": [IMPLEMENTATION_PRODUCER_ID],
            "mismatched_output_locators": list(REPAIR_PATHS),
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


def _validate_repair(generation: dict[str, Any]) -> None:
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
    for locator in REPAIR_PATHS:
        path = paths.get(locator)
        catalog_row = catalog.get(locator)
        if (
            path is None
            or path.get("availability_phase") != "implementation"
            or path.get("consumption_phase") != "implementation"
            or path.get("access") != "write"
            or path.get("output_owner") != TASK_ID
            or edges.get(locator) != IMPLEMENTATION_PRODUCER_ID
            or catalog_row is None
            or catalog_row.get("availability_phase") != "implementation"
        ):
            raise ValidationFailure(f"V52 repair drifted: {locator}")
    report = paths.get(REPORT_PATH)
    report_catalog = catalog.get(REPORT_PATH)
    if (
        report is None
        or report.get("availability_phase") != "evidence"
        or report.get("consumption_phase") != "evidence"
        or edges.get(REPORT_PATH) != "V1-023A.producer.0"
        or report_catalog is None
        or report_catalog.get("availability_phase") != "evidence"
    ):
        raise ValidationFailure("V52 promoted or rebound the evidence report")
    for row in NEGATIVE_ROWS:
        if row not in task["negative_tests"]:
            raise ValidationFailure("V52 output-phase negative row is missing")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V51_POINTER).read_bytes()).hexdigest() != V51_POINTER_SHA256:
        raise ValidationFailure("immutable Product V51 predecessor drift")
    if generation.get("generation") != "product-orchestration-v52":
        raise ValidationFailure("V52 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v52",
        "task_io": "tetra.v1.roadmap.task-io.v52",
        "capabilities": "tetra.v1.external-capabilities.v51",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v51",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v52",
        "proof_cases": "tetra.v1.roadmap.proof-case-manifest.v52",
        "coverage": "tetra.v1.roadmap.coverage.v52",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v51"
        ),
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V52 {key} schema mismatch")

    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V52 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    _V51._V50._validate_proof_digests(generation)
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V52 proof-reference closure mismatch: "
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
                f"{evidence['task_id']} V52 evidence dispatch proof hash mismatch"
            )

    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old
        for old, new in zip(_V51.OUTPUT_ORDER, OUTPUT_ORDER, strict=True)
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V51 authority locator remains: " + ", ".join(stale)
        )
    _validate_runner_ownership(generation)
    _V51._V50._V49._V48._validate_v1_041v_runtime_harness(root, generation)
    v1_033 = _io_task(generation["task_io"], "V1-033")
    if (
        _V51._command(v1_033, _V51.INTEGRATION_COMMAND_ID).get("argv")
        != _V51.NEW_INTEGRATION_ARGV
        or _V51.NEGATIVE_ROW not in v1_033["negative_tests"]
    ):
        raise ValidationFailure("V52 lost the V51 V1-033 integration repair")
    _validate_repair(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v54"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "V1_023A_CONTRACT_OUTPUT_PHASE_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_023A_GENERATED_CONTRACT_OUTPUT_PHASE_MISMATCH"
        or successor.get("observed_failure_code")
        != "V1_023A_IMPLEMENTATION_OUTPUT_NOT_WRITABLE"
        or successor.get("mismatched_task_id") != TASK_ID
        or successor.get("mismatched_command_ids")
        != [IMPLEMENTATION_PRODUCER_ID]
        or successor.get("mismatched_output_locators") != list(REPAIR_PATHS)
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable") is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V52 successor invalidation closure mismatch")
    for retained in (
        "V1-021#implementation", "V1-022#implementation",
        "V1-033#implementation", "V1-041#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V52 invalidated retained phase {retained}")


def validate_predecessor(root: Path) -> None:
    if hashlib.sha256((root / V51_POINTER).read_bytes()).hexdigest() != V51_POINTER_SHA256:
        raise ValidationFailure("immutable Product V51 predecessor drift")
    _V51.validate_generation(root, _V51.load_generation(root))


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "waiting_external_capabilities": [
            _V51._V50._V49._V48.CAPABILITY_ID,
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _DIGESTS.CAPABILITY_V2,
            "CAP-SURFACE-INPUT-SNAPSHOT-V1",
        ],
        "proof_ref_mismatch_count": len(_BASE._proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "v1_023a_repaired_output_count": len(REPAIR_PATHS),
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
        "# Tetra v1 Product Orchestration V52 V1-023A output-phase repair\n\n"
        "V52 preserves immutable V51, bootstrap trust and every completed "
        "predecessor implementation. V51 binds ten generated V1-023A contract "
        "outputs to the implementation producer while their writable task-I/O "
        "and local-catalog rows remain evidence-only, so the live controller "
        "rejects V1-023A before staging. V52 moves only those ten normative "
        "contract/projection rows to implementation availability and consumption, "
        "keeps the memrt-v2 report evidence-only, refreshes every selector and "
        "dependent proof digest, and invalidates exactly the descendant closure "
        "from `V1-023A#implementation`. No compatibility producer, stale restamp, "
        "simulated capability or evidence promotion is admitted.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v52",
        "generation": "product-orchestration-v52",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v51",
        "generation": "product-orchestration-v52",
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
        "schema": "tetra.v1.roadmap.generation-closure.v50",
        "generation": "product-orchestration-v52",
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
        b"tetra-product-orchestration-v52\0"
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
        "schema": "tetra.v1.authority-manifest.v52",
        "manifest_version": 52,
        "generation": "product-orchestration-v52",
        "active": True,
        "predecessor": {
            "path": V51_POINTER,
            "sha256": V51_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V52 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V52 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V52 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V52 active manifest is not canonical JSON")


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
                "authoritative V52 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V52 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v52-stage-", dir=root))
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
                "published V52 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V52 V1-023A output-phase renderer"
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
        print(f"product-orchestration-v52: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
