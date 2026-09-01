#!/usr/bin/env python3
"""Publish V101 with exact filesystem-kind contracts for roadmap inputs."""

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
import stat
import tempfile
from typing import Any


class ValidationFailure(RuntimeError):
    """The V101 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V100_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v100.py"
V100_POINTER = "docs/contracts/release/v1-authority-manifest.v100.json"
V100_POINTER_SHA256 = (
    "4386ac3d38691e8efe145b71578322753c57392a9af8405315f51decfcf19e83"
)
V100_SOURCE_COMMIT = "f3e32f2908857e15568992849b2904f058339a2a"
NEXT_READY_PHASE = "V1-002#implementation"
CONTROLLER_PATH = "tools/internal/v1roadmapexec/controller/product.go"
CAPTURE_PATH = "tools/internal/v1roadmapexec/controller/capture.go"
SUCCESSOR_PATH = "docs/architecture/v1_roadmap_filesystem_kind_successor_v1.md"
V100_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v100_v1_063b_generated_sendable_registry_output_"
    "phase_successor_test.py"
)
V101_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v101_filesystem_kind_successor_test.py"
)
FILE_KIND = ("file", "exact", "sha256-exact-bytes")
DIRECTORY_KIND = ("directory", "recursive", "canonical-tree-sha256")
REPAIR_ROWS = (
    ("V1-002", "tools/cmd/validate-manifest", FILE_KIND, DIRECTORY_KIND),
    ("V1-010", ".git", DIRECTORY_KIND, FILE_KIND),
    ("V1-030", "tools/cmd/validate-manifest", FILE_KIND, DIRECTORY_KIND),
    ("V1-031", "compiler/selfhostrt", FILE_KIND, DIRECTORY_KIND),
    ("V1-031", "compiler/tests/frontend", FILE_KIND, DIRECTORY_KIND),
    ("V1-031", "tools/cmd/validate-flow-only", FILE_KIND, DIRECTORY_KIND),
    ("V1-043", "tools/validators/surface", FILE_KIND, DIRECTORY_KIND),
    ("V1-050", "tools/validators/surface", FILE_KIND, DIRECTORY_KIND),
    ("V1-051", "tools/validators/surface", FILE_KIND, DIRECTORY_KIND),
    ("V1-052", "tools/validators/surface", FILE_KIND, DIRECTORY_KIND),
    ("V1-060", "tools/cmd/validate-actor-capabilities", FILE_KIND, DIRECTORY_KIND),
    (
        "V1-063A",
        "compiler/cmd/actor-system-layout-report",
        FILE_KIND,
        DIRECTORY_KIND,
    ),
    (
        "V1-066A",
        "compiler/cmd/actor-system-layout-report",
        FILE_KIND,
        DIRECTORY_KIND,
    ),
    (
        "V1-067",
        "tools/cmd/validate-actor-system-messages",
        FILE_KIND,
        DIRECTORY_KIND,
    ),
    ("V1-069A", "compiler/actorwire", FILE_KIND, DIRECTORY_KIND),
    ("V1-073A", "tools/cmd/validate-manifest", FILE_KIND, DIRECTORY_KIND),
    ("V1-076C", "tools/validators/surface", FILE_KIND, DIRECTORY_KIND),
    ("V1-078", "tools/validators/surface", FILE_KIND, DIRECTORY_KIND),
    (
        "V1-086",
        "tools/cmd/validate-artifact-hashes",
        FILE_KIND,
        DIRECTORY_KIND,
    ),
    ("V1-091", "compiler/tests/frontend", FILE_KIND, DIRECTORY_KIND),
    ("V1-094", "tools/cmd/gen-docs", FILE_KIND, DIRECTORY_KIND),
    ("V1-094", "tools/cmd/validate-api-docs", FILE_KIND, DIRECTORY_KIND),
)
REPAIR_ROWS_SHA256 = (
    "8f9ebadfddf83b8a7d40d4eb57e4a572b4436b5a0564a0655166b14077364e63"
)
AFFECTED_TASK_IDS = tuple(sorted({row[0] for row in REPAIR_ROWS}))
ROOT_PHASES = tuple(f"{task_id}#implementation" for task_id in AFFECTED_TASK_IDS)
NEGATIVE_ROWS = tuple(
    (
        task_id,
        f"Reject {task_id} filesystem contract drift for {locator}: require "
        f"{new[0]}/{new[1]}/{new[2]} and reject every other type tuple.",
    )
    for task_id, locator, _old, new in REPAIR_ROWS
)
NORMATIVE_PROJECTION = """\
schema=tetra.v1.roadmap-filesystem-kind-successor.v1
decision=ADR-V1-ROADMAP-FILESYSTEM-KIND-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v100.json
predecessor_sha256=4386ac3d38691e8efe145b71578322753c57392a9af8405315f51decfcf19e83
predecessor_source_commit=f3e32f2908857e15568992849b2904f058339a2a
repaired_row_count=22
repaired_row_set_sha256=8f9ebadfddf83b8a7d40d4eb57e4a572b4436b5a0564a0655166b14077364e63
repaired_locator_count=13
affected_task_count=19
invalidation_root_count=19
invalidated_phase_count=258
next_ready_phase=V1-002#implementation
directory_tuple=directory/recursive/canonical-tree-sha256
file_tuple=file/exact/sha256-exact-bytes
directory_repair_count=21
file_repair_count=1
changed_fields=kind,scope,digest_rule
locator_change=NONE
access_change=NONE
producer_change=NONE
output_owner_change=NONE
availability_phase_change=NONE
consumption_phase_change=NONE
prior_bootstrap_trust_reusable=true
prior_product_implementation_reusable_outside_invalidation=true
prior_product_evidence_reusable=false
"""

SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v101"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v101"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v101.json",
    "docs/contracts/release/v1-roadmap-task-io.v101.json",
    "docs/contracts/release/v1-external-capabilities.v100.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v100.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v101.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v101.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v103.json",
    "docs/contracts/release/v1-roadmap-coverage.v101.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v100.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v101.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v100.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v99.json",
    (
        "docs/plans/2026-08-23-tetra-v1-product-orchestration-v101-"
        "filesystem-kind-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v101.json",
    "docs/contracts/release/v1-authority-manifest.v101.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V100_POINTER,
    "scripts/release/v1_0/product_orchestration_v100.py",
    "scripts/release/v1_0/validate-v1-roadmap-v100.py",
    V100_TEST_PATH,
    "scripts/release/v1_0/product_orchestration_v101.py",
    "scripts/release/v1_0/validate-v1-roadmap-v101.py",
    V101_TEST_PATH,
    CONTROLLER_PATH,
    CAPTURE_PATH,
    "docs/release/v1_0/technical_decision_ledger.md",
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v101-transaction.json"


def _load_v100_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v100_for_v101", V100_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V100 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V100 = _load_v100_module()
_BASE = _V100._BASE
_PHASE_PROJECTION = _V100._PHASE_PROJECTION
_PATH_REPLACEMENTS = dict(zip(_V100.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
_V100_GENERATION_CACHE: dict[str, Any] | None = None
_V100_GENERATION_ROOT: Path | None = None
_V101_GENERATION_CACHE: dict[str, Any] | None = None
_V101_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V100._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V100._load(root, relative)


def validate_v100_snapshot(root: Path) -> None:
    global _V100_GENERATION_CACHE, _V100_GENERATION_ROOT
    root = root.resolve(strict=True)
    digest = hashlib.sha256((root / V100_POINTER).read_bytes()).hexdigest()
    if digest != V100_POINTER_SHA256:
        raise ValidationFailure("immutable Product V100 predecessor drift")
    if _V100_GENERATION_CACHE is not None and _V100_GENERATION_ROOT == root:
        return
    generation = _V100.load_generation(root)
    _V100.validate_generation(root, generation)
    _V100_GENERATION_CACHE = generation
    _V100_GENERATION_ROOT = root


def load_v100_generation(root: Path) -> dict[str, Any]:
    validate_v100_snapshot(root)
    if _V100_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V100 predecessor is absent")
    return copy.deepcopy(_V100_GENERATION_CACHE)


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
        ("product-orchestration-v100", "product-orchestration-v101"),
        ("tetra.v1.roadmap.task-graph.v100", "tetra.v1.roadmap.task-graph.v101"),
        ("tetra.v1.roadmap.task-io.v100", "tetra.v1.roadmap.task-io.v101"),
        ("tetra.v1.external-capabilities.v99", "tetra.v1.external-capabilities.v100"),
        (
            "tetra.v1.roadmap.evidence-contracts.v99",
            "tetra.v1.roadmap.evidence-contracts.v100",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v100",
            "tetra.v1.roadmap.proof-registry.v101",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v100",
            "tetra.v1.roadmap.proof-case-manifest.v101",
        ),
        ("tetra.v1.roadmap.proof-cases.v100", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v102", "tetra.v1.invalidation-graph.v103"),
        ("tetra.v1.roadmap.coverage.v100", "tetra.v1.roadmap.coverage.v101"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v99",
            "tetra.v1.roadmap.local-output-contract-catalog.v100",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v100",
            "tetra.v1.roadmap-authority-registry.v101",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v99",
            "tetra.v1.roadmap.output-content-registry.v100",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v98",
            "tetra.v1.roadmap.generation-closure.v99",
        ),
        ("tetra.v1.authority-manifest.v100", "tetra.v1.authority-manifest.v101"),
    ):
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _proof_contract(container: dict[str, Any], task_id: str) -> dict[str, Any]:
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
    return _V100._descendants(nodes, edges, order, source)


def _kind_tuple(row: dict[str, Any]) -> tuple[str, str, str]:
    return row["kind"], row["scope"], row["digest_rule"]


def _repair_payload() -> bytes:
    return "".join(
        "\t".join((task_id, locator, *old, *new)) + "\n"
        for task_id, locator, old, new in sorted(REPAIR_ROWS)
    ).encode("utf-8")


def _actual_kind_tuple(path: Path) -> tuple[str, str, str]:
    info = path.lstat()
    if path.is_dir():
        return DIRECTORY_KIND
    if stat.S_ISREG(info.st_mode):
        return FILE_KIND
    raise ValidationFailure(f"unsupported repository filesystem kind: {path}")


def _validate_v100_filesystem_defect(
    root: Path, generation: dict[str, Any]
) -> None:
    if hashlib.sha256(_repair_payload()).hexdigest() != REPAIR_ROWS_SHA256:
        raise ValidationFailure("V101 filesystem repair set digest drifted")
    expected = {(task_id, locator): (old, new) for task_id, locator, old, new in REPAIR_ROWS}
    if len(expected) != len(REPAIR_ROWS):
        raise ValidationFailure("V101 filesystem repair rows are not unique")
    observed: dict[
        tuple[str, str],
        tuple[tuple[str, str, str], tuple[str, str, str]],
    ] = {}
    for group in ("bootstrap_tasks", "tasks"):
        for task in generation["task_io"].get(group, []):
            for row in task["paths"]:
                path = root / row["locator"]
                if not path.exists() and not path.is_symlink():
                    continue
                declared = _kind_tuple(row)
                actual = _actual_kind_tuple(path)
                if declared != actual:
                    observed[(task["task_id"], row["locator"])] = (
                        declared,
                        actual,
                    )
    if observed != expected:
        raise ValidationFailure("V100 filesystem-kind defect set is not exact")
    for task_id, negative in NEGATIVE_ROWS:
        task = _io_task(generation["task_io"], task_id)
        if negative in task["negative_tests"]:
            raise ValidationFailure("V100 unexpectedly contains a V101 negative row")


def validate_filesystem_kind_successor(
    root: Path, payload: str | None = None
) -> None:
    capture = (root / CAPTURE_PATH).read_text(encoding="utf-8")
    if (
        "declared file output is not a regular file" not in capture
        or "tree digest root is not a directory" not in capture
        or 'if kind == "directory"' not in capture
    ):
        raise ValidationFailure("filesystem capture boundary drifted")
    predecessor = load_v100_generation(root)
    _validate_v100_filesystem_defect(root, predecessor)
    text = (
        (root / SUCCESSOR_PATH).read_text(encoding="utf-8")
        if payload is None
        else payload
    )
    begin = "<!-- BEGIN V1_ROADMAP_FILESYSTEM_KIND_SUCCESSOR_V1 -->\n```text\n"
    end = "```\n<!-- END V1_ROADMAP_FILESYSTEM_KIND_SUCCESSOR_V1 -->"
    if text == NORMATIVE_PROJECTION:
        projection = text
    elif text.count(begin) == 1 and text.count(end) == 1:
        projection = text.split(begin, 1)[1].split(end, 1)[0]
    else:
        raise ValidationFailure("V101 filesystem successor projection is absent")
    if projection != NORMATIVE_PROJECTION:
        raise ValidationFailure("V101 filesystem successor projection drifted")


def write_contract_sources(root: Path) -> dict[str, Any]:
    validate_filesystem_kind_successor(root)
    return {"mode": "write-contracts", "status": "current", "written": []}


def _repair_filesystem_kinds(root: Path, generation: dict[str, Any]) -> None:
    _validate_v100_filesystem_defect(root, generation)
    negatives: dict[str, list[str]] = {}
    for task_id, negative in NEGATIVE_ROWS:
        negatives.setdefault(task_id, []).append(negative)
    for task_id, locator, old, new in REPAIR_ROWS:
        task = _io_task(generation["task_io"], task_id)
        row = next(path for path in task["paths"] if path["locator"] == locator)
        if _kind_tuple(row) != old:
            raise ValidationFailure(f"V100 filesystem row drifted: {task_id}:{locator}")
        row.update({"kind": new[0], "scope": new[1], "digest_rule": new[2]})
    for task_id, rows in negatives.items():
        _io_task(generation["task_io"], task_id)["negative_tests"].extend(rows)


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
        "generation": "product-orchestration-v101",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _successor_invalidation(invalidated: list[str]) -> dict[str, Any]:
    return {
        "successor_id": "V1_ROADMAP_FILESYSTEM_KIND_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": NEXT_READY_PHASE,
        "source_phase_ids": list(ROOT_PHASES),
        "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "V1_ROADMAP_FILESYSTEM_KIND_CONTRADICTION",
        "observed_failure_codes": [
            "DECLARED_FILE_OUTPUT_IS_NOT_A_REGULAR_FILE",
            "TASK_IO_FILESYSTEM_KIND_MISMATCH",
        ],
        "mismatched_task_ids": list(AFFECTED_TASK_IDS),
        "mismatched_command_ids": [],
        "mismatched_input_locators": sorted({row[1] for row in REPAIR_ROWS}),
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V100_SOURCE_COMMIT,
        "locator_change": "NONE",
        "access_change": "NONE",
        "producer_change": "NONE",
        "output_owner_change": "NONE",
        "availability_phase_change": "NONE",
        "consumption_phase_change": "NONE",
        "added_input_locators": [],
        "added_output_locators": [],
        "added_environment_bindings": [],
        "focused_command_change": "NONE",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "task_io_path_kind",
            "task_io_path_scope",
            "task_io_path_digest_rule",
            "task_io_filesystem_kind_negative_contract",
        ],
        "repaired_row_count": len(REPAIR_ROWS),
        "repaired_row_set_sha256": REPAIR_ROWS_SHA256,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
        "invalidated_phase_ids": invalidated,
        "invalidated_phase_count": len(invalidated),
    }


def _build_generation_uncached(root: Path) -> dict[str, Any]:
    predecessor = load_v100_generation(root)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v101"
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v101",
        "task_io": "tetra.v1.roadmap.task-io.v101",
        "capabilities": "tetra.v1.external-capabilities.v100",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v100",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v101",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v101",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v100"
        ),
    }
    for key, schema in schemas.items():
        generation[key].update({
            "schema": schema,
            "generation": "product-orchestration-v101",
        })
    _repair_filesystem_kinds(root, generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V101 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated_set: set[str] = set()
    for source in ROOT_PHASES:
        invalidated_set.update(_descendants(nodes, edges, order, source))
    invalidated = [phase for phase in order if phase in invalidated_set]
    if len(invalidated) != 258 or invalidated[0] != NEXT_READY_PHASE:
        raise ValidationFailure("V101 filesystem invalidation union drifted")
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v103",
        "generation": "product-orchestration-v101",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": _successor_invalidation(invalidated),
    }
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "V1-100",
        "authority_repair_ready_phase_id": NEXT_READY_PHASE,
        "authority_repair_root_phase_ids": list(ROOT_PHASES),
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    })
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V101_GENERATION_CACHE, _V101_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V101_GENERATION_CACHE is None or _V101_GENERATION_ROOT != root:
        _V101_GENERATION_CACHE = _build_generation_uncached(root)
        _V101_GENERATION_ROOT = root
    return copy.deepcopy(_V101_GENERATION_CACHE)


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
            "V101 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V101 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V101 {key} digest closure drifted")
    predecessor = load_v100_generation(root)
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
            raise ValidationFailure(f"V101 {task_id} proof-case cardinality drifted")
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"]
    ):
        raise ValidationFailure("V101 global proof-case cardinality drifted")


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
        raise ValidationFailure("WK-EXE-02 V101 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        mutation = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if mutation["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(f"{task['task_id']} V101 mutation authority is stale")
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V101 product runner owner path drifted"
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
        or scoped.get("generation") != "product-orchestration-v101"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V101 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V101 proof input binding drifted: {locator}")
    command = next(
        row for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_path = command["argv"][command["argv"].index("--proof-cases") + 1]
    if proof_path != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V101 V1-023I command lost scoped registry")


def _validate_filesystem_contract(
    root: Path, generation: dict[str, Any]
) -> None:
    validate_filesystem_kind_successor(root)
    predecessor = _replace(copy.deepcopy(load_v100_generation(root)))
    expected = copy.deepcopy(predecessor)
    _repair_filesystem_kinds(root, expected)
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
            raise ValidationFailure(f"V101 filesystem authority delta drifted: {key}")

    for task_id, locator, _old, new in REPAIR_ROWS:
        task = _io_task(generation["task_io"], task_id)
        row = next(path for path in task["paths"] if path["locator"] == locator)
        if _kind_tuple(row) != new or _actual_kind_tuple(root / locator) != new:
            raise ValidationFailure(f"V101 filesystem row drifted: {task_id}:{locator}")
    for task_id, negative in NEGATIVE_ROWS:
        if _io_task(generation["task_io"], task_id)["negative_tests"].count(
            negative
        ) != 1:
            raise ValidationFailure(f"V101 negative row drifted: {task_id}")
    next_task = next(
        row for row in generation["task_graph"]["tasks"] if row["id"] == "V1-002"
    )
    next_key = (
        next_task["execution_epoch"],
        next_task["unified_barrier"],
        next_task["lane_rank"],
        next_task["id"],
    )
    if next_key != (1, 11, 38, "V1-002"):
        raise ValidationFailure("V101 next-ready canonical key drifted")


def _validate_invalidation(generation: dict[str, Any]) -> None:
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated_set: set[str] = set()
    for source in ROOT_PHASES:
        invalidated_set.update(_descendants(nodes, edges, order, source))
    invalidated = [phase for phase in order if phase in invalidated_set]
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v103"
        or invalidation.get("generation") != "product-orchestration-v101"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor != _successor_invalidation(invalidated)
        or len(invalidated) != 258
        or invalidated[0] != NEXT_READY_PHASE
    ):
        raise ValidationFailure("V101 successor invalidation closure mismatch")
    for retained in (
        "V1-001#implementation",
        "V1-003#implementation",
        "V1-100#implementation",
        "V1-101#implementation",
    ):
        if retained in invalidated:
            raise ValidationFailure(f"V101 invalidated retained phase {retained}")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    digest = hashlib.sha256((root / V100_POINTER).read_bytes()).hexdigest()
    if digest != V100_POINTER_SHA256:
        raise ValidationFailure("immutable Product V100 predecessor drift")
    if generation.get("generation") != "product-orchestration-v101":
        raise ValidationFailure("V101 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v101",
        "task_io": "tetra.v1.roadmap.task-io.v101",
        "capabilities": "tetra.v1.external-capabilities.v100",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v100",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v101",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v101",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v100"
        ),
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V101 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v101":
            raise ValidationFailure(f"V101 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V100 authority locator remains: " + ", ".join(stale)
        )
    _validate_filesystem_contract(root, generation)
    _validate_invalidation(generation)
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    if generation != _build_generation(root):
        raise ValidationFailure("V101 generation differs from the exact successor")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    proof = _proof_contract(generation["proof_modules"], "V1-002")
    return {
        "ready_phase_count": 1,
        "next_ready_phase": NEXT_READY_PHASE,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "proof_ref_mismatch_count": len(_BASE._proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "v1_002_expanded_proof_case_count": proof["expanded_case_count"],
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
        "# Tetra v1 Product Orchestration V101 filesystem-kind repair\n\n"
        "V101 preserves immutable V100. It repairs the exact 22 task-I/O rows "
        "whose file or directory type contradicts the current checkout. It "
        "changes only kind, scope, digest rule and exact negative contracts. "
        "The 19 implementation roots invalidate 258 phases. V1-002 remains "
        "the next canonical repository-local implementation phase.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v101",
        "generation": "product-orchestration-v101",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v100",
        "generation": "product-orchestration-v101",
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
        "schema": "tetra.v1.roadmap.generation-closure.v99",
        "generation": "product-orchestration-v101",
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
        b"tetra-product-orchestration-v101\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v101",
        "manifest_version": 101,
        "generation": "product-orchestration-v101",
        "active": True,
        "predecessor": {
            "path": V100_POINTER,
            "sha256": V100_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V101 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V101 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V101 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V101 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V100._matches_output(path, expected)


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
                "authoritative V101 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V101 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v101-stage-", dir=root))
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
                "published V101 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V101 filesystem-kind renderer"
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
        print(f"product-orchestration-v101: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
