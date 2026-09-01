#!/usr/bin/env python3
"""Render V112 with exact native-prefix readiness authority."""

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
    """The V112 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V111_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v111.py"
V111_POINTER = "docs/contracts/release/v1-authority-manifest.v111.json"
V111_POINTER_SHA256 = (
    "f454228f0e870ed3d38b95ebadff0d8802daa691768b5f0f8929916d293e9782"
)
V111_SOURCE_COMMIT = "87311b9dac3de0a8aaa234245801b3d541c4fa58"
SUCCESSOR_PATH = "docs/architecture/native_prefix_readiness_authority_successor_v1.md"
ROOT_TASK_ID = "V1-000A"
CONSUMER_TASK_ID = "V1-050"
SOURCE_PHASE_ID = "V1-000A#implementation"
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v112"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v112"
V111_OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v111.json",
    "docs/contracts/release/v1-roadmap-task-io.v111.json",
    "docs/contracts/release/v1-external-capabilities.v110.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v110.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v111.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v111.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v113.json",
    "docs/contracts/release/v1-roadmap-coverage.v111.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v110.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v111.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v110.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v109.json",
    (
        "docs/plans/2026-08-25-tetra-v1-product-orchestration-v111-"
        "surface-release-gate-command-authority-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v111.json",
    V111_POINTER,
)
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v112.json",
    "docs/contracts/release/v1-roadmap-task-io.v112.json",
    "docs/contracts/release/v1-external-capabilities.v111.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v111.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v112.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v112.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v114.json",
    "docs/contracts/release/v1-roadmap-coverage.v112.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v111.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v112.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v111.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v110.json",
    (
        "docs/plans/2026-08-26-tetra-v1-product-orchestration-v112-"
        "native-prefix-readiness-authority-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v112.json",
    "docs/contracts/release/v1-authority-manifest.v112.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V111_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v111_surface_release_gate_command_authority_"
    "successor_test.py"
)
V112_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v112_native_prefix_readiness_authority_"
    "successor_test.py"
)
SOURCE_PATHS = tuple(
    sorted(
        (
            V111_POINTER,
            "scripts/release/v1_0/product_orchestration_v111.py",
            "scripts/release/v1_0/validate-v1-roadmap-v111.py",
            V111_TEST_PATH,
            "scripts/release/v1_0/product_orchestration_v112.py",
            "scripts/release/v1_0/validate-v1-roadmap-v112.py",
            V112_TEST_PATH,
            SUCCESSOR_PATH,
        )
    )
)
AUDIT_ROWS = (
    (
        CONSUMER_TASK_ID,
        "input:docs/release/v1_0/native-bootstrap-source-lock.v2.json",
        "absent",
        "producer:V1-000A",
    ),
    (
        CONSUMER_TASK_ID,
        "input:reports/v1_0/provenance/native-toolchain-v16/source-amd",
        "absent",
        "producer:V1-000A",
    ),
    (
        CONSUMER_TASK_ID,
        "input:reports/v1_0/provenance/native-toolchain-v16/source-intel",
        "absent",
        "producer:V1-000A",
    ),
    (
        CONSUMER_TASK_ID,
        "input:docs/release/v1_0/toolchain-lock.v2.json",
        "absent",
        "producer:V1-000",
    ),
    (
        CONSUMER_TASK_ID,
        "input:reports/v1_0/provenance/native-toolchain-v16/acquire.v1.json",
        "absent",
        "producer:V1-000",
    ),
    (
        CONSUMER_TASK_ID,
        (
            "input:reports/v1_0/provenance/native-toolchain-v16/"
            "publication-staging"
        ),
        "absent",
        "producer:V1-000",
    ),
)
AUDIT_ROWS_SHA256 = (
    "e6d7312521fb3dce4c34f7bd20e4ab4f77b0f63c7cf0f745bbdd43b4b266c1a3"
)
JOURNAL = ".product-orchestration-v112-transaction.json"


def _load_v111_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v111_for_v112", V111_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V111 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V111 = _load_v111_module()
_BASE = _V111._BASE
_PHASE_PROJECTION = _V111._PHASE_PROJECTION
_DESCENDANTS = _V111._DESCENDANTS
_PATH_REPLACEMENTS = dict(zip(V111_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
_V111_GENERATION_CACHE: dict[str, Any] | None = None
_V111_GENERATION_ROOT: Path | None = None
_V112_GENERATION_CACHE: dict[str, Any] | None = None
_V112_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V111._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V111._load(root, relative)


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
        ("product-orchestration-v111", "product-orchestration-v112"),
        ("tetra.v1.roadmap.task-graph.v111", "tetra.v1.roadmap.task-graph.v112"),
        ("tetra.v1.roadmap.task-io.v111", "tetra.v1.roadmap.task-io.v112"),
        ("tetra.v1.external-capabilities.v110", "tetra.v1.external-capabilities.v111"),
        (
            "tetra.v1.roadmap.evidence-contracts.v110",
            "tetra.v1.roadmap.evidence-contracts.v111",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v111",
            "tetra.v1.roadmap.proof-registry.v112",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v111",
            "tetra.v1.roadmap.proof-case-manifest.v112",
        ),
        ("tetra.v1.roadmap.proof-cases.v111", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v113", "tetra.v1.invalidation-graph.v114"),
        ("tetra.v1.roadmap.coverage.v111", "tetra.v1.roadmap.coverage.v112"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v110",
            "tetra.v1.roadmap.local-output-contract-catalog.v111",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v111",
            "tetra.v1.roadmap-authority-registry.v112",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v110",
            "tetra.v1.roadmap.output-content-registry.v111",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v109",
            "tetra.v1.roadmap.generation-closure.v110",
        ),
        ("tetra.v1.authority-manifest.v111", "tetra.v1.authority-manifest.v112"),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS:
        raise ValidationFailure("V112 source inventory is not sorted")
    if len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V112 source inventory has duplicate paths")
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
            raise ValidationFailure(f"V112 source path is invalid: {path}")


def _path_set_digest() -> str:
    payload = "".join(path + "\n" for path in SOURCE_PATHS).encode("utf-8")
    return hashlib.sha256(payload).hexdigest()


def _source_content_set_digest(root: Path) -> str:
    digest = hashlib.sha256(b"tetra-v112-source-content-set\0")
    for path in SOURCE_PATHS:
        digest.update(path.encode("utf-8"))
        digest.update(b"\0")
        digest.update(hashlib.sha256((root / path).read_bytes()).digest())
    return digest.hexdigest()


def _audit_rows_digest() -> str:
    payload = "".join(
        "\t".join(row) + "\n" for row in AUDIT_ROWS
    ).encode("utf-8")
    return hashlib.sha256(payload).hexdigest()


def validate_v111_snapshot(root: Path) -> None:
    global _V111_GENERATION_CACHE, _V111_GENERATION_ROOT
    root = root.resolve(strict=True)
    if hashlib.sha256((root / V111_POINTER).read_bytes()).hexdigest() != (
        V111_POINTER_SHA256
    ):
        raise ValidationFailure("immutable Product V111 predecessor drift")
    if _V111_GENERATION_CACHE is not None and _V111_GENERATION_ROOT == root:
        return
    generation = _V111.load_generation(root)
    _V111.validate_generation(root, generation)
    _V111_GENERATION_CACHE = generation
    _V111_GENERATION_ROOT = root


def load_v111_generation(root: Path) -> dict[str, Any]:
    validate_v111_snapshot(root)
    if _V111_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V111 predecessor is absent")
    return copy.deepcopy(_V111_GENERATION_CACHE)


def _io_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _graph_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)


def _extract_projection(text: str, marker: str) -> str:
    begin = f"<!-- BEGIN {marker} -->\n```text\n"
    end = f"```\n<!-- END {marker} -->"
    if text.count(begin) != 1 or text.count(end) != 1:
        raise ValidationFailure(f"V112 decision projection is absent: {marker}")
    return text.split(begin, 1)[1].split(end, 1)[0]


def _normative_projection() -> str:
    return "\n".join(
        (
            "schema=tetra.v1.native-prefix-readiness-authority-successor.v1",
            "decision=ADR-NATIVE-PREFIX-READINESS-SUCCESSOR-V1",
            "status=ACTIVE_NORMATIVE_SUCCESSOR",
            "owner=V1-100",
            f"predecessor_manifest={V111_POINTER}",
            f"predecessor_sha256={V111_POINTER_SHA256}",
            f"predecessor_source_commit={V111_SOURCE_COMMIT}",
            f"root_phase={SOURCE_PHASE_ID}",
            "causal_prefix=V1-000A,V1-000H,V1-000B,V1-000,V1-050",
            f"observed_missing_input_count={len(AUDIT_ROWS)}",
            "audit_row_serialization=owner<TAB>field<TAB>state<TAB>producer<LF>",
            f"audit_row_set_sha256={AUDIT_ROWS_SHA256}",
            "implementation_external_requirement_count=0",
            "evidence_capability=CAP-NATIVE-SOURCE-CAPTURE-V1",
            "prior_product_implementation_reusable_outside_invalidation=true",
            "prior_product_evidence_reusable=false",
            "external_publication_authorized=false",
            "",
        )
    )


def _audit_rows_projection() -> str:
    return "".join("\t".join(row) + "\n" for row in AUDIT_ROWS)


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    if _audit_rows_digest() != AUDIT_ROWS_SHA256:
        raise ValidationFailure("V112 audit-row digest drifted")
    predecessor = load_v111_generation(root)
    if predecessor["transition_policy"].get(
        "authority_repair_ready_phase_id"
    ) != "V1-050#implementation":
        raise ValidationFailure("V111 readiness precondition drifted")
    root_graph = _graph_task(predecessor["task_graph"], ROOT_TASK_ID)
    if (
        root_graph["implementation_predecessors"]
        or root_graph["implementation_external_requirements"]
    ):
        raise ValidationFailure("V1-000A implementation is not locally ready")
    consumer = _io_task(predecessor["task_io"], CONSUMER_TASK_ID)
    paths = {row["locator"]: row for row in consumer["paths"]}
    for _, field, _, producer_field in AUDIT_ROWS:
        locator = field.removeprefix("input:")
        row = paths.get(locator)
        producer = producer_field.removeprefix("producer:")
        if (
            row is None
            or row.get("producer") != producer
            or row.get("baseline_state") != "producer_owned"
        ):
            raise ValidationFailure(
                f"V111 missing-input authority drifted: {locator}"
            )
    text = (
        (root / SUCCESSOR_PATH).read_text(encoding="utf-8")
        if payload is None
        else payload
    )
    if (
        _extract_projection(
            text, "NATIVE_PREFIX_READINESS_AUTHORITY_SUCCESSOR_V1"
        )
        != _normative_projection()
    ):
        raise ValidationFailure("V112 normative successor projection drifted")
    if (
        _extract_projection(
            text, "NATIVE_PREFIX_READINESS_AUTHORITY_AUDIT_ROWS_V1"
        )
        != _audit_rows_projection()
    ):
        raise ValidationFailure("V112 audit-row projection drifted")


def write_contract_sources(root: Path) -> dict[str, Any]:
    validate_authority_successor(root)
    return {"mode": "write-contracts", "status": "current", "written": []}


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v112"
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v112",
        "task_io": "tetra.v1.roadmap.task-io.v112",
        "capabilities": "tetra.v1.external-capabilities.v111",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v111",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v112",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v112",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v111"
        ),
    }
    for key, schema in schemas.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v112"}
        )


def _scoped_proof_cases(generation: dict[str, Any]) -> dict[str, Any]:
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
        "generation": "product-orchestration-v112",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _successor_invalidation(root: Path, invalidated: list[str]) -> dict[str, Any]:
    missing_locators = [
        field.removeprefix("input:") for _, field, _, _ in AUDIT_ROWS
    ]
    return {
        "successor_id": "NATIVE_PREFIX_READINESS_AUTHORITY_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID,
        "source_phase_ids": [SOURCE_PHASE_ID],
        "next_ready_phase_id": SOURCE_PHASE_ID,
        "reason": "NATIVE_PREFIX_PRODUCER_OUTPUTS_ABSENT_FROM_REUSE_LINEAGE",
        "observed_failure_codes": [
            "V1_000A_SOURCE_LOCK_INSTANCE_ABSENT",
            "V1_000A_SOURCE_ROOTS_ABSENT",
            "V1_000_TOOLCHAIN_LOCK_INSTANCE_ABSENT",
            "V1_000_ACQUIRE_RECEIPT_ABSENT",
            "V1_000_PUBLICATION_STAGING_ABSENT",
        ],
        "mismatched_task_ids": ["V1-000A", "V1-000", CONSUMER_TASK_ID],
        "mismatched_command_ids": [],
        "mismatched_output_locators": missing_locators,
        "mismatched_output_rows": [
            {
                "task_id": producer.removeprefix("producer:"),
                "locator": field.removeprefix("input:"),
            }
            for _, field, _, producer in AUDIT_ROWS
        ],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V111_SOURCE_COMMIT,
        "predecessor_authority_sha256": V111_POINTER_SHA256,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(),
        "source_content_set_sha256": _source_content_set_digest(root),
        "implementation_producer_change": "NONE",
        "output_owner_change": "NONE",
        "consumption_phase_change": "NONE",
        "evidence_producer_change": "NONE",
        "publication_boundary_change": "NONE",
        "added_input_locators": [],
        "added_output_locators": [],
        "added_environment_bindings": [],
        "focused_command_change": "NONE",
        "readiness_root_change": "V1_050_TO_V1_000A",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "authority_successor_invalidation_root",
            "transition_policy_authority_repair_ready_phase",
        ],
        "audit_row_count": len(AUDIT_ROWS),
        "audit_row_set_sha256": AUDIT_ROWS_SHA256,
        "external_publication_authorized": False,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
        "invalidated_phase_ids": invalidated,
        "invalidated_phase_count": len(invalidated),
    }


def _build_generation_uncached(root: Path) -> dict[str, Any]:
    validate_authority_successor(root)
    predecessor = load_v111_generation(root)
    generation = _replace(copy.deepcopy(predecessor))
    _set_generation_identity(generation)
    selector_repair = _BASE._refresh_selector_identities(
        generation["proof_cases"]
    )
    if selector_repair["after"]["case_count"] != 0:
        raise ValidationFailure("V112 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _DESCENDANTS(nodes, edges, order, SOURCE_PHASE_ID)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v114",
        "generation": "product-orchestration-v112",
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
    transition.update(
        {
            "authority_repair_owner_task_id": "V1-100",
            "authority_repair_ready_phase_id": SOURCE_PHASE_ID,
            "authority_repair_root_phase_ids": [SOURCE_PHASE_ID],
            "predecessor_authority_sha256": V111_POINTER_SHA256,
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable_outside_invalidation": True,
            "prior_product_evidence_reusable": False,
        }
    )
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V112_GENERATION_CACHE, _V112_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V112_GENERATION_CACHE is None or _V112_GENERATION_ROOT != root:
        _V112_GENERATION_CACHE = _build_generation_uncached(root)
        _V112_GENERATION_ROOT = root
    return copy.deepcopy(_V112_GENERATION_CACHE)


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


def _validate_repair(generation: dict[str, Any]) -> None:
    root_graph = _graph_task(generation["task_graph"], ROOT_TASK_ID)
    root_key = (
        root_graph["execution_epoch"],
        root_graph["unified_barrier"],
        root_graph["lane_rank"],
    )
    if (
        root_key != (1, 6, 101)
        or root_graph["implementation_predecessors"]
        or root_graph["implementation_external_requirements"]
    ):
        raise ValidationFailure("V112 V1-000A readiness root drifted")
    transition = generation["transition_policy"]
    if (
        transition.get("authority_repair_ready_phase_id") != SOURCE_PHASE_ID
        or transition.get("authority_repair_root_phase_ids")
        != [SOURCE_PHASE_ID]
    ):
        raise ValidationFailure("V112 transition readiness root drifted")
    incompatible = _V111._V110._V109._V108._controller_incompatible_edges(
        generation["task_io"]
    )
    if incompatible:
        raise ValidationFailure("V112 retains a controller-incompatible output")


def _validate_proof_closure(generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V112 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V112 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V112 {key} digest closure drifted")
    predecessor = load_v111_generation(ROOT)
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"]
    ):
        raise ValidationFailure("V112 proof-case cardinality drifted")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v111_snapshot(root)
    if generation.get("generation") != "product-orchestration-v112":
        raise ValidationFailure("V112 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v112",
        "task_io": "tetra.v1.roadmap.task-io.v112",
        "capabilities": "tetra.v1.external-capabilities.v111",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v111",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v112",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v112",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v111"
        ),
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V112 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v112":
            raise ValidationFailure(f"V112 {key} generation mismatch")
    _validate_repair(generation)
    _validate_proof_closure(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _DESCENDANTS(nodes, edges, order, SOURCE_PHASE_ID)
    invalidation = generation["invalidation"]
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v114"
        or invalidation.get("generation") != "product-orchestration-v112"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or invalidation.get("authority_successor_invalidation")
        != _successor_invalidation(root, invalidated)
    ):
        raise ValidationFailure("V112 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(
        row
        for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v112"
        or scoped.get("task_case_manifests") != [scoped_manifest]
    ):
        raise ValidationFailure("V112 scoped proof registry drifted")
    if generation != _build_generation(root):
        raise ValidationFailure("V112 generation differs from exact successor")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    return {
        "ready_phase_count": 1,
        "next_ready_phase": SOURCE_PHASE_ID,
        "repository_local_phase_ids": [SOURCE_PHASE_ID],
        "proof_ref_mismatch_count": len(_BASE._proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "expanded_proof_case_count": generation["proof_cases"][
            "expanded_case_count"
        ],
        "audit_row_count": len(AUDIT_ROWS),
        "invalidated_phase_count": len(invalidated),
        "authority_repair_owner_task_id": "V1-100",
        "source_binding_count": len(SOURCE_PATHS),
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
        "external_publication_authorized": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V112 native-prefix readiness repair\n\n"
        "V112 preserves immutable V111. It rejects reuse claims for absent "
        "producer-owned native-prefix artifacts and makes V1-000A "
        "implementation the next canonical repository-local phase. The exact "
        "V1-000A, V1-000H, V1-000B and V1-000 prefix must complete before "
        "V1-050. This successor does not authorize external publication.\n"
    )


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    keys = (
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
    for index, key in enumerate(keys):
        values[OUTPUT_ORDER[index]] = _json_bytes(
            generation[key], canonical=True
        )
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap-authority-registry.v112",
            "generation": "product-orchestration-v112",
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
            "schema": "tetra.v1.roadmap.output-content-registry.v111",
            "generation": "product-orchestration-v112",
            "rows": output_rows,
            "row_count": len(output_rows),
        },
        canonical=True,
    )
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
    values[OUTPUT_ORDER[11]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap.generation-closure.v110",
            "generation": "product-orchestration-v112",
            "members": closure_members,
            "member_count": len(closure_members),
            "source_rows": source_rows,
            "source_row_count": len(source_rows),
        },
        canonical=True,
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
        b"tetra-product-orchestration-v112\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes(
        {
            "schema": "tetra.v1.authority-manifest.v112",
            "manifest_version": 112,
            "generation": "product-orchestration-v112",
            "active": True,
            "predecessor": {
                "path": V111_POINTER,
                "sha256": V111_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V112 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V112 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(
        OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True
    ):
        expected = {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"mixed or stale V112 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        expected = {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"V112 renderer source binding drift: {path}")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V111._matches_output(path, expected)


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
                "authoritative V112 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V112 transaction requires manual audit")
    stage = Path(
        tempfile.mkdtemp(prefix=".product-orchestration-v112-stage-", dir=root)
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
                "published V112 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V112 native-prefix readiness renderer"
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
        print(f"product-orchestration-v112: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
