#!/usr/bin/env python3
"""Publish the V105 Memory production evidence authority successor."""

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
    """The V105 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V104_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v104.py"
V105_SOURCES_MODULE_PATH = (
    ROOT / "scripts/release/v1_0/product_orchestration_v105_sources.py"
)
V104_POINTER = "docs/contracts/release/v1-authority-manifest.v104.json"
V104_POINTER_SHA256 = (
    "64ee616fcbdc88037823a2376606d5e325496981c7ff44fc9a90292d994a626a"
)
SOURCE_PHASE = "V1-012#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
TASK_ID = "V1-012"
SUCCESSOR_PATH = "docs/architecture/memory_production_evidence_successor_v1.md"
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v105"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v105"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v105.json",
    "docs/contracts/release/v1-roadmap-task-io.v105.json",
    "docs/contracts/release/v1-external-capabilities.v104.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v104.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v105.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v105.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v107.json",
    "docs/contracts/release/v1-roadmap-coverage.v105.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v104.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v105.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v104.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v103.json",
    (
        "docs/plans/2026-08-24-tetra-v1-product-orchestration-v105-"
        "memory-production-evidence-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v105.json",
    "docs/contracts/release/v1-authority-manifest.v105.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
JOURNAL = ".product-orchestration-v105-transaction.json"
BOUND_SOURCE_SHA256 = {
    "cli/cmd/tetra/tetra_lsp_smoke.go": (
        "20159b6f8757b8b94764de70f17940c85f8d5adc044fe242ae469bf2a284a967"
    ),
    "compiler/internal/memoryfacts/fromplir/from_plir_unsafe.go": (
        "df2206a1d26f57bdc313e25d7275609bcc2b6b98131e3230fa0eab5978897fc0"
    ),
    "compiler/internal/plir/plir_memory.go": (
        "5b15d3d388f8aeff3b77a104874a87002d6ca676a9963af53364d14be63f3ac1"
    ),
    "scripts/release/post_v0_4/memory-island-proof-gate.sh": (
        "c6441b48ba8c6a04bc68be6fb987c7243b39ec1a90c479198f11e78af38d8af4"
    ),
    "scripts/release/post_v0_4/memory-production-linux-x64-smoke/helpers.sh": (
        "578244b968f8311c02a6450384fd04364d3f18346ee5ff7df2dbbae101d906e9"
    ),
    "tools/cmd/memory-production-smoke/sources.go": (
        "f049e800bc66eaeb291429327d2c04849d888a8a1528f4610cb3bb98994da749"
    ),
    "tools/internal/islandsdebugcontract/overflow.go": (
        "f5a6ea99ad89f7518246279f40dc54835189246cb3c82623024fea98a1e5126f"
    ),
}


def _load_module(path: Path, name: str):
    spec = importlib.util.spec_from_file_location(name, path)
    if spec is None or spec.loader is None:
        raise ValidationFailure(f"required V105 module is unavailable: {path}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V104 = _load_module(
    V104_MODULE_PATH,
    "tetra_product_orchestration_v104_for_v105",
)
_SOURCES = _load_module(
    V105_SOURCES_MODULE_PATH,
    "tetra_product_orchestration_v105_sources",
)
_BASE = _V104._BASE
_PHASE_PROJECTION = _V104._PHASE_PROJECTION
SOURCE_PATHS = tuple(_SOURCES.SOURCE_PATHS)
PREDECESSOR_SOURCE_COMMIT = _SOURCES.PREDECESSOR_SOURCE_COMMIT
_PATH_REPLACEMENTS = dict(zip(_V104.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
_V104_GENERATION_CACHE: dict[str, Any] | None = None
_V104_GENERATION_ROOT: Path | None = None
_V105_GENERATION_CACHE: dict[str, Any] | None = None
_V105_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V104._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V104._load(root, relative)


def _bytes_row(path: str, payload: bytes) -> dict[str, str]:
    return {
        "path": path,
        "bytes_u64": str(len(payload)),
        "sha256": hashlib.sha256(payload).hexdigest(),
    }


def _safe_source_path(path: str) -> bool:
    pure = PurePosixPath(path)
    return (
        bool(path)
        and "\\" not in path
        and not pure.is_absolute()
        and ".." not in pure.parts
        and str(pure) == path
    )


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS:
        raise ValidationFailure("V105 source inventory is not sorted")
    if len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V105 source inventory has duplicate paths")
    required = {
        V104_POINTER,
        SUCCESSOR_PATH,
        "scripts/release/v1_0/product_orchestration_v105.py",
        "scripts/release/v1_0/product_orchestration_v105_sources.py",
        "scripts/release/v1_0/validate-v1-roadmap-v105.py",
        (
            "tools/scriptstest/release_v10/"
            "product_orchestration_v105_memory_production_"
            "evidence_successor_test.py"
        ),
        *BOUND_SOURCE_SHA256,
    }
    missing = sorted(required.difference(SOURCE_PATHS))
    if missing:
        raise ValidationFailure(
            "V105 required source bindings are absent: " + ", ".join(missing)
        )
    for path in SOURCE_PATHS:
        if not _safe_source_path(path) or not (root / path).is_file():
            raise ValidationFailure(f"V105 source path is invalid: {path}")


def _path_set_digest(paths: tuple[str, ...]) -> str:
    payload = "".join(path + "\n" for path in paths).encode("utf-8")
    return hashlib.sha256(payload).hexdigest()


def _source_content_set_digest(root: Path) -> str:
    digest = hashlib.sha256(b"tetra-v105-source-content-set\0")
    for path in SOURCE_PATHS:
        digest.update(path.encode("utf-8"))
        digest.update(b"\0")
        digest.update(hashlib.sha256((root / path).read_bytes()).digest())
    return digest.hexdigest()


def validate_v104_snapshot(root: Path) -> None:
    global _V104_GENERATION_CACHE, _V104_GENERATION_ROOT
    root = root.resolve(strict=True)
    raw = (root / V104_POINTER).read_bytes()
    if hashlib.sha256(raw).hexdigest() != V104_POINTER_SHA256:
        raise ValidationFailure("immutable Product V104 predecessor drift")
    manifest = json.loads(raw)
    if raw != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("immutable Product V104 predecessor is not canonical")
    content_rows = manifest.get("content_rows", [])
    source_rows = manifest.get("source_rows", [])
    if (
        manifest.get("schema") != "tetra.v1.authority-manifest.v104"
        or manifest.get("manifest_version") != 104
        or manifest.get("generation") != "product-orchestration-v104"
        or not manifest.get("active")
        or manifest.get("content_row_count") != len(_V104.OUTPUT_ORDER) - 1
        or len(content_rows) != len(_V104.OUTPUT_ORDER) - 1
        or manifest.get("source_row_count") != len(source_rows)
        or not source_rows
    ):
        raise ValidationFailure("immutable Product V104 identity drift")
    for path, row in zip(_V104.OUTPUT_ORDER[:-1], content_rows, strict=True):
        payload = (root / path).read_bytes()
        if row != _bytes_row(path, payload):
            raise ValidationFailure(f"immutable Product V104 content drift: {path}")
    source_paths = [row.get("path") for row in source_rows]
    if source_paths != sorted(source_paths) or len(source_paths) != len(
        set(source_paths)
    ):
        raise ValidationFailure("immutable Product V104 source rows drift")
    generation_digest = hashlib.sha256(
        b"tetra-product-orchestration-v104\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    if manifest.get("generation_sha256") != generation_digest:
        raise ValidationFailure("immutable Product V104 generation digest drift")
    if _V104_GENERATION_CACHE is not None and _V104_GENERATION_ROOT == root:
        return
    generation = _V104.load_generation(root)
    if (
        generation.get("generation") != "product-orchestration-v104"
        or generation["task_graph"].get("schema")
        != "tetra.v1.roadmap.task-graph.v104"
        or generation["task_io"].get("schema")
        != "tetra.v1.roadmap.task-io.v104"
        or generation["proof_modules"].get("schema")
        != "tetra.v1.roadmap.proof-registry.v104"
        or generation["proof_cases"].get("schema")
        != "tetra.v1.roadmap.proof-case-manifest.v104"
    ):
        raise ValidationFailure("immutable Product V104 generation identity drift")
    _V104_GENERATION_CACHE = generation
    _V104_GENERATION_ROOT = root


def load_v104_generation(root: Path) -> dict[str, Any]:
    validate_v104_snapshot(root)
    if _V104_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V104 predecessor is absent")
    return copy.deepcopy(_V104_GENERATION_CACHE)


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
        ("product-orchestration-v104", "product-orchestration-v105"),
        ("tetra.v1.roadmap.task-graph.v104", "tetra.v1.roadmap.task-graph.v105"),
        ("tetra.v1.roadmap.task-io.v104", "tetra.v1.roadmap.task-io.v105"),
        ("tetra.v1.external-capabilities.v103", "tetra.v1.external-capabilities.v104"),
        (
            "tetra.v1.roadmap.evidence-contracts.v103",
            "tetra.v1.roadmap.evidence-contracts.v104",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v104",
            "tetra.v1.roadmap.proof-registry.v105",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v104",
            "tetra.v1.roadmap.proof-case-manifest.v105",
        ),
        ("tetra.v1.roadmap.proof-cases.v104", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v106", "tetra.v1.invalidation-graph.v107"),
        ("tetra.v1.roadmap.coverage.v104", "tetra.v1.roadmap.coverage.v105"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v103",
            "tetra.v1.roadmap.local-output-contract-catalog.v104",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v104",
            "tetra.v1.roadmap-authority-registry.v105",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v103",
            "tetra.v1.roadmap.output-content-registry.v104",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v102",
            "tetra.v1.roadmap.generation-closure.v103",
        ),
        ("tetra.v1.authority-manifest.v104", "tetra.v1.authority-manifest.v105"),
    ):
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _proof_contract(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(
        row for row in container["proof_contracts"] if row["task_id"] == task_id
    )


def _mutation_argv(task_id: str) -> list[str]:
    return [
        "$" "{TETRA_ROADMAP_EXEC}",
        "run-product-mutation-case",
        "--authority-manifest",
        ACTIVE_POINTER,
        "--task-graph",
        OUTPUT_ORDER[0],
        "--task-io",
        OUTPUT_ORDER[1],
        "--external-capabilities",
        OUTPUT_ORDER[2],
        "--proof-registry",
        OUTPUT_ORDER[4],
        "--evidence-contracts",
        OUTPUT_ORDER[3],
        "--proof-cases",
        GLOBAL_PROOF_CASES_PATH,
        "--task",
        task_id,
        "--case",
        "$" "{TETRA_FAILURE_CASE_ID}",
        "--private-stage",
        "$" "{TETRA_PRIVATE_STAGE}",
        "--capability-receipt-root",
        "$" "{TETRA_CAPABILITY_RECEIPT_ROOT}",
        "--raw-result",
        "$" "{TETRA_MUTATION_RESULT}",
    ]


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    return _V104._descendants(nodes, edges, order, source)


def validate_memory_production_evidence_successor(root: Path) -> None:
    validate_v104_snapshot(root)
    _validate_source_inventory(root)
    text = (root / SUCCESSOR_PATH).read_text(encoding="utf-8")
    tick = chr(96)
    required_rows = (
        (
            f"{tick}{V104_POINTER}{tick} with exact SHA-256\n"
            f"{tick}{V104_POINTER_SHA256}{tick}"
        ),
        "V105 invalidates the exact closure rooted at `V1-012#implementation`.",
        "Island proof fixtures emit canonical `tetra.memory-report.v2` reports.",
        "accepts either a live trap or the exact physical-binding gate.",
        "does not\nauthorize external publication.",
    )
    for row in required_rows:
        if row not in text:
            raise ValidationFailure(f"V105 successor decision row drifted: {row}")
    for path, expected in BOUND_SOURCE_SHA256.items():
        observed = hashlib.sha256((root / path).read_bytes()).hexdigest()
        binding = f"{tick}{path}{tick}:\n  {tick}{expected}{tick}"
        if observed != expected or binding not in text:
            raise ValidationFailure(f"V105 exact source review binding drifted: {path}")


def write_contract_sources(root: Path) -> dict[str, Any]:
    validate_memory_production_evidence_successor(root)
    return {"mode": "write-contracts", "status": "current", "written": []}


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
        "generation": "product-orchestration-v105",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _successor_invalidation(root: Path, invalidated: list[str]) -> dict[str, Any]:
    return {
        "successor_id": "MEMORY_PRODUCTION_EVIDENCE_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE,
        "source_phase_ids": [SOURCE_PHASE],
        "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "MEMORY_RAW_OWNER_BOUNDS_AND_EVIDENCE_SCHEMA_DRIFT",
        "observed_failure_codes": [
            "RAW_OWNER_BOUNDS_UNPROVEN",
            "MEMORY_REPORT_SCHEMA_DRIFT",
            "ISLANDV2001_PHYSICAL_GATE_MISCLASSIFIED",
        ],
        "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": [],
        "mismatched_output_locators": [],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": PREDECESSOR_SOURCE_COMMIT,
        "predecessor_authority_sha256": V104_POINTER_SHA256,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(SOURCE_PATHS),
        "source_content_set_sha256": _source_content_set_digest(root),
        "raw_owner_bounds": "USABLE_ALLOCATION_BOUNDS_VERIFIED",
        "memory_report_schema": "tetra.memory-report.v2",
        "islands_overflow_contract": "LIVE_TRAP_OR_EXACT_PHYSICAL_GATE",
        "locator_change": "VERSIONED_AUTHORITY_SUCCESSOR_ONLY",
        "access_change": "NONE",
        "producer_change": "NONE",
        "output_owner_change": "NONE",
        "availability_phase_change": "NONE",
        "consumption_phase_change": "NONE",
        "added_input_locators": [],
        "added_output_locators": [],
        "added_environment_bindings": [],
        "focused_command_change": "MEMORY_PRODUCTION_AND_ISLAND_PROOF_REPLAY",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "raw_owner_usable_bounds_metadata",
            "memory_report_v2_fixture_migration",
            "shared_islands_overflow_contract",
            "complete_successor_source_binding",
        ],
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
        "invalidated_phase_ids": invalidated,
        "invalidated_phase_count": len(invalidated),
    }


def _build_generation_uncached(root: Path) -> dict[str, Any]:
    validate_memory_production_evidence_successor(root)
    predecessor = load_v104_generation(root)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v105"
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v105",
        "task_io": "tetra.v1.roadmap.task-io.v105",
        "capabilities": "tetra.v1.external-capabilities.v104",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v104",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v105",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v105",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v104"
        ),
    }
    for key, schema in schemas.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v105"}
        )
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V105 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    if len(invalidated) != 252 or invalidated[0] != NEXT_READY_PHASE:
        raise ValidationFailure("V105 Memory evidence invalidation drifted")
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v107",
        "generation": "product-orchestration-v105",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": _successor_invalidation(
            root,
            invalidated,
        ),
    }
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update(
        {
            "authority_repair_owner_task_id": "V1-100",
            "authority_repair_ready_phase_id": NEXT_READY_PHASE,
            "authority_repair_root_phase_ids": [SOURCE_PHASE],
            "predecessor_authority_sha256": V104_POINTER_SHA256,
            "raw_owner_bounds": "USABLE_ALLOCATION_BOUNDS_VERIFIED",
            "memory_report_schema": "tetra.memory-report.v2",
            "islands_overflow_contract": "LIVE_TRAP_OR_EXACT_PHYSICAL_GATE",
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable_outside_invalidation": True,
            "prior_product_evidence_reusable": False,
        }
    )
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V105_GENERATION_CACHE, _V105_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V105_GENERATION_CACHE is None or _V105_GENERATION_ROOT != root:
        _V105_GENERATION_CACHE = _build_generation_uncached(root)
        _V105_GENERATION_ROOT = root
    return copy.deepcopy(_V105_GENERATION_CACHE)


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


def _validate_contract_delta(root: Path, generation: dict[str, Any]) -> None:
    expected = _replace(copy.deepcopy(load_v104_generation(root)))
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
        "native_authority",
        "promotion_policy",
    ):
        if generation[key] != expected[key]:
            raise ValidationFailure(f"V105 unexpected Product contract delta: {key}")


def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V105 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V105 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V105 {key} digest closure drifted")
    predecessor = load_v104_generation(root)
    old_manifests = {
        row["task_id"]: row
        for row in predecessor["proof_cases"]["task_case_manifests"]
    }
    for manifest in generation["proof_cases"]["task_case_manifests"]:
        if len(manifest["cases"]) != len(old_manifests[manifest["task_id"]]["cases"]):
            raise ValidationFailure(
                f"V105 {manifest['task_id']} proof-case cardinality drifted"
            )
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"]
    ):
        raise ValidationFailure("V105 global proof-case cardinality drifted")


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
        raise ValidationFailure("WK-EXE-02 V105 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        mutation = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if mutation["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(f"{task['task_id']} V105 mutation authority is stale")
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(
            paths
        ):
            raise ValidationFailure(
                f"{task['task_id']} V105 product runner owner path drifted"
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
        or scoped.get("generation") != "product-orchestration-v105"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V105 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V105 proof input binding drifted: {locator}")
    command = next(
        row
        for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_path = command["argv"][command["argv"].index("--proof-cases") + 1]
    if proof_path != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V105 V1-023I command lost scoped registry")


def _validate_invalidation(root: Path, generation: dict[str, Any]) -> None:
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v107"
        or invalidation.get("generation") != "product-orchestration-v105"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor != _successor_invalidation(root, invalidated)
        or len(invalidated) != 252
        or invalidated[0] != NEXT_READY_PHASE
    ):
        raise ValidationFailure("V105 successor invalidation closure mismatch")
    for retained in (
        "V1-001#implementation",
        "V1-002#implementation",
        "V1-003#implementation",
        "V1-011#implementation",
        "V1-100#implementation",
        "V1-101#implementation",
    ):
        if retained in invalidated:
            raise ValidationFailure(f"V105 invalidated retained phase {retained}")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_memory_production_evidence_successor(root)
    if generation.get("generation") != "product-orchestration-v105":
        raise ValidationFailure("V105 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v105",
        "task_io": "tetra.v1.roadmap.task-io.v105",
        "capabilities": "tetra.v1.external-capabilities.v104",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v104",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v105",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v105",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v104"
        ),
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V105 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v105":
            raise ValidationFailure(f"V105 {key} generation mismatch")
    stale_probe = copy.deepcopy(generation)
    stale_probe["invalidation"]["authority_successor_invalidation"][
        "repaired_authority_locators"
    ] = []
    encoded = json.dumps(stale_probe, ensure_ascii=False, sort_keys=True)
    stale = [
        old
        for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V104 authority locator remains: " + ", ".join(stale)
        )
    _validate_contract_delta(root, generation)
    _validate_invalidation(root, generation)
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    if generation != _build_generation(root):
        raise ValidationFailure("V105 generation differs from the exact successor")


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
        "v1_012_expanded_proof_case_count": proof["expanded_case_count"],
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
        "# Tetra v1 Product Orchestration V105 Memory evidence successor\n\n"
        "V105 preserves immutable V104. It verifies raw owner usable bounds,\n"
        "migrates Island proof fixtures to memory-report v2, and shares one\n"
        "truthful Islands overflow contract. It binds the complete V105 source\n"
        f"delta of {len(SOURCE_PATHS)} files. The V1-012 implementation closure\n"
        "contains 252 phases. V1-012 is the next repository-local phase.\n"
        "External publication is not authorized.\n"
    )


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    for index, key in enumerate(
        (
            "task_graph",
            "task_io",
            "capabilities",
            "evidence",
            "proof_modules",
            "proof_cases",
            "invalidation",
            "coverage",
            "local_output_catalog",
        )
    ):
        values[OUTPUT_ORDER[index]] = _json_bytes(generation[key], canonical=True)
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap-authority-registry.v105",
            "generation": "product-orchestration-v105",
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
        },
        canonical=True,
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
            "schema": "tetra.v1.roadmap.output-content-registry.v104",
            "generation": "product-orchestration-v105",
            "rows": output_rows,
            "row_count": len(output_rows),
        },
        canonical=True,
    )
    values[OUTPUT_ORDER[12]] = _appendix().encode("utf-8")
    values[SCOPED_PROOF_CASES_PATH] = _json_bytes(
        generation["scoped_proof_cases"],
        canonical=True,
    )
    source_rows = [
        _bytes_row(path, (root / path).read_bytes()) for path in SOURCE_PATHS
    ]
    closure_paths = [*OUTPUT_ORDER[:11], OUTPUT_ORDER[12], OUTPUT_ORDER[13]]
    closure_members = [_bytes_row(path, values[path]) for path in closure_paths]
    values[OUTPUT_ORDER[11]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap.generation-closure.v103",
            "generation": "product-orchestration-v105",
            "members": closure_members,
            "member_count": len(closure_members),
            "source_rows": source_rows,
            "source_row_count": len(source_rows),
        },
        canonical=True,
    )
    content_rows = [_bytes_row(path, values[path]) for path in OUTPUT_ORDER[:-1]]
    generation_digest = hashlib.sha256(
        b"tetra-product-orchestration-v105\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes(
        {
            "schema": "tetra.v1.authority-manifest.v105",
            "manifest_version": 105,
            "generation": "product-orchestration-v105",
            "active": True,
            "predecessor": {
                "path": V104_POINTER,
                "sha256": V104_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V105 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V105 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != _bytes_row(path, outputs[path]):
            raise ValidationFailure(f"mixed or stale V105 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        if row != _bytes_row(path, (root / path).read_bytes()):
            raise ValidationFailure(f"V105 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V105 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V104._matches_output(path, expected)


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    output_count = len(outputs)
    generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [
            path
            for path, data in outputs.items()
            if not _matches_output(root / path, data)
        ]
        if stale:
            raise ValidationFailure(
                "authoritative V105 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V105 transaction requires manual audit")
    stage = Path(
        tempfile.mkdtemp(prefix=".product-orchestration-v105-stage-", dir=root)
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
            path
            for path, data in outputs.items()
            if not _matches_output(root / path, data)
        ]
        if stale:
            raise ValidationFailure(
                "published V105 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V105 Memory evidence renderer"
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
        print(f"product-orchestration-v105: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
