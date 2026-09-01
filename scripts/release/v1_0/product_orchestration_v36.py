#!/usr/bin/env python3
"""Publish V36 with coherent V1-032R implementation-output phases."""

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
    """The V36 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V35_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v35.py"
V35_POINTER = "docs/contracts/release/v1-authority-manifest.v35.json"
V35_POINTER_SHA256 = (
    "1f9bcb5c97dedf7a991f7586517b3c99fce892d429f4938946297b743b829aab"
)
RUNTIME_SCHEMA = "docs/schemas/tetra.runtime-object-manifest.v1.schema.json"
RUNTIME_INVENTORY = "reports/v1_0/compiler/runtime-object-manifest.json"
IMPLEMENTATION_PRODUCER = "V1-032R.implementation_producer.0"


def _load_v35_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v35_for_v36", V35_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V35 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V35 = _load_v35_module()
_PHASE_PROJECTION = _V35._PHASE_PROJECTION
_DIGESTS = _V35._DIGESTS

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v36.json",
    "docs/contracts/release/v1-roadmap-task-io.v36.json",
    "docs/contracts/release/v1-external-capabilities.v35.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v35.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v36.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v36.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v36.json",
    "docs/contracts/release/v1-roadmap-coverage.v36.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v35.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v35.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v35.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v34.json",
    "docs/plans/2026-08-09-tetra-v1-product-orchestration-v36-v1-032r-output-phase.md",
    "docs/contracts/release/v1-authority-manifest.v36.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V35_POINTER,
    "scripts/release/v1_0/product_orchestration_v35.py",
    "scripts/release/v1_0/validate-v1-roadmap-v35.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v35_v1_032_normative_ownership_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v36.py",
    "scripts/release/v1_0/validate-v1-roadmap-v36.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v36_v1_032r_output_phase_test.py"
    ),
)
JOURNAL = ".product-orchestration-v36-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V35.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V35._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    value = json.loads((root / relative).read_text(encoding="utf-8"))
    if not isinstance(value, dict):
        raise ValidationFailure(f"JSON root is not an object: {relative}")
    return value


def _replace(value: Any) -> Any:
    if isinstance(value, dict):
        return {key: _replace(item) for key, item in value.items()}
    if isinstance(value, list):
        return [_replace(item) for item in value]
    if not isinstance(value, str):
        return value
    for old, new in _PATH_REPLACEMENTS.items():
        value = value.replace(old, new)
    replacements = (
        ("product-orchestration-v35", "product-orchestration-v36"),
        ("tetra.v1.roadmap.task-graph.v35", "tetra.v1.roadmap.task-graph.v36"),
        ("tetra.v1.roadmap.task-io.v35", "tetra.v1.roadmap.task-io.v36"),
        ("tetra.v1.external-capabilities.v34", "tetra.v1.external-capabilities.v35"),
        (
            "tetra.v1.roadmap.evidence-contracts.v34",
            "tetra.v1.roadmap.evidence-contracts.v35",
        ),
        ("tetra.v1.roadmap.proof-registry.v35", "tetra.v1.roadmap.proof-registry.v36"),
        (
            "tetra.v1.roadmap.proof-case-manifest.v35",
            "tetra.v1.roadmap.proof-case-manifest.v36",
        ),
        ("tetra.v1.invalidation-graph.v37", "tetra.v1.invalidation-graph.v38"),
        ("tetra.v1.roadmap.coverage.v35", "tetra.v1.roadmap.coverage.v36"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v34",
            "tetra.v1.roadmap.local-output-contract-catalog.v35",
        ),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _proof_contract(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["proof_contracts"] if row["task_id"] == task_id)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    node_ids = {row["node_id"] for row in nodes}
    if source not in node_ids:
        raise ValidationFailure("V36 invalidation source is absent")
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
        OUTPUT_ORDER[5],
        "--task",
        task_id,
        "--case",
        "${TETRA_FAILURE_CASE_ID}",
        "--private-stage",
        "${TETRA_PRIVATE_STAGE}",
        "--capability-receipt-root",
        "${TETRA_CAPABILITY_RECEIPT_ROOT}",
        "--raw-result",
        "${TETRA_MUTATION_RESULT}",
    ]


def _repair_v1_032r_output_phases(generation: dict[str, Any]) -> None:
    task = _task(generation["task_io"], "V1-032R")
    paths = {row["locator"]: row for row in task["paths"]}
    edges = {row["locator"]: row for row in task["command_output_edges"]}
    for locator in (RUNTIME_SCHEMA, RUNTIME_INVENTORY):
        path = paths.get(locator)
        edge = edges.get(locator)
        if (
            path is None
            or path.get("availability_phase") != "evidence"
            or path.get("consumption_phase") != "evidence"
            or path.get("output_owner") != "V1-032R"
            or edge is None
            or edge.get("producer_command_id") != IMPLEMENTATION_PRODUCER
        ):
            raise ValidationFailure(
                f"V35 V1-032R output-phase defect no longer reproduces: {locator}"
            )
        path["availability_phase"] = "implementation"
        path["consumption_phase"] = "implementation"

    catalog = generation["local_output_catalog"]["rows"]
    catalog_by_locator = {
        row["locator"]: row
        for row in catalog
        if row["task_id"] == "V1-032R"
    }
    for locator in (RUNTIME_SCHEMA, RUNTIME_INVENTORY):
        row = catalog_by_locator.get(locator)
        if row is None or row.get("availability_phase") != "evidence":
            raise ValidationFailure(
                f"V35 V1-032R output catalog defect no longer reproduces: {locator}"
            )
        row["availability_phase"] = "implementation"


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V35.load_generation(root)
    _V35.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v36"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v36",
        "generation": "product-orchestration-v36",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v36",
        "generation": "product-orchestration-v36",
    })
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v35"
    generation["evidence"]["schema"] = "tetra.v1.roadmap.evidence-contracts.v35"
    generation["proof_modules"]["schema"] = "tetra.v1.roadmap.proof-registry.v36"
    generation["proof_cases"]["schema"] = (
        "tetra.v1.roadmap.proof-case-manifest.v36"
    )
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v36",
        "generation": "product-orchestration-v36",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v35",
        "generation": "product-orchestration-v36",
    })
    _repair_v1_032r_output_phases(generation)
    _V35._V34._V33._V32._V31._V30._V29._V28._V27._repair_domain_fixture_baselines(
        generation
    )
    _V35._V34._V33._V32._V31._V30._V29._V28._V27._V26._V25._V24._V23._V22._V21._recompute_proof_closure(
        generation
    )
    _V35._V34._V33._V32._V31._V30._V29._V28._V27._close_dispatch_proof_hashes(
        generation
    )

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    source = "V1-032R#implementation"
    invalidated = _descendants(nodes, edges, order, source)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v38",
        "generation": "product-orchestration-v36",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "V1_032R_IMPLEMENTATION_OUTPUT_PHASE_REPAIR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": source,
            "next_ready_phase_id": source,
            "reason": "V1_032R_PRODUCT_OUTPUTS_REQUIRE_IMPLEMENTATION_PRODUCER_OWNERSHIP",
            "observed_failure_code": "V1_032R_IMPLEMENTATION_OUTPUT_PHASE_MISMATCH",
            "mismatched_task_id": "V1-032R",
            "mismatched_output_locators": [RUNTIME_SCHEMA, RUNTIME_INVENTORY],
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
    if hashlib.sha256((root / V35_POINTER).read_bytes()).hexdigest() != V35_POINTER_SHA256:
        raise ValidationFailure("immutable Product V35 predecessor drift")
    _V35.validate_generation(root, _V35.load_generation(root))
    if generation.get("generation") != "product-orchestration-v36":
        raise ValidationFailure("V36 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v36",
        "task_io": "tetra.v1.roadmap.task-io.v36",
        "capabilities": "tetra.v1.external-capabilities.v35",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v35",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v36",
        "proof_cases": "tetra.v1.roadmap.proof-case-manifest.v36",
        "coverage": "tetra.v1.roadmap.coverage.v36",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v35",
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V36 {key} schema mismatch")
    mismatches = (
        _V35._V34._V33._V32._V31._V30._V29._V28._V27._proof_ref_mismatches(
            generation
        )
    )
    if mismatches:
        raise ValidationFailure(
            "V36 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [path for path in _V35.OUTPUT_ORDER[:-1] if path in encoded]
    if stale:
        raise ValidationFailure("stale V35 authority locator remains: " + ", ".join(stale))
    for task_row in generation["task_io"]["tasks"]:
        command = next(
            row for row in task_row["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task_row["task_id"]):
            raise ValidationFailure(f"{task_row['task_id']} active authority binding is stale")

    task = _task(generation["task_io"], "V1-032R")
    paths = {row["locator"]: row for row in task["paths"]}
    edges = {row["locator"]: row for row in task["command_output_edges"]}
    commands = {row["id"]: row for row in task["commands"]}
    for locator in (RUNTIME_SCHEMA, RUNTIME_INVENTORY):
        path = paths.get(locator)
        edge = edges.get(locator)
        if (
            path is None
            or path.get("availability_phase") != "implementation"
            or path.get("consumption_phase") != "implementation"
            or path.get("output_owner") != "V1-032R"
            or edge is None
            or edge.get("producer_command_id") != IMPLEMENTATION_PRODUCER
            or commands[IMPLEMENTATION_PRODUCER]["execution_phase"] != "implementation"
        ):
            raise ValidationFailure(f"V1-032R output phase/producer mismatch: {locator}")
    catalog = {
        row["locator"]: row
        for row in generation["local_output_catalog"]["rows"]
        if row["task_id"] == "V1-032R"
    }
    for locator in (RUNTIME_SCHEMA, RUNTIME_INVENTORY):
        if catalog.get(locator, {}).get("availability_phase") != "implementation":
            raise ValidationFailure(f"V1-032R output catalog phase mismatch: {locator}")
    proof = _proof_contract(generation["proof_modules"], "V1-032R")
    output_claims = {
        row["output_locator_ids"][0]: row
        for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
    }
    for locator in (RUNTIME_SCHEMA, RUNTIME_INVENTORY):
        if output_claims.get(locator, {}).get("producer_command_ids") != [
            IMPLEMENTATION_PRODUCER
        ]:
            raise ValidationFailure(f"V1-032R output proof producer mismatch: {locator}")

    nodes, phase_edges, order = _PHASE_PROJECTION(generation["task_graph"])
    source = "V1-032R#implementation"
    descendants = _descendants(nodes, phase_edges, order, source)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation["phase_nodes"] != nodes
        or invalidation["phase_edges"] != phase_edges
        or invalidation["phase_topological_order"] != order
        or invalidation["phase_cycle_count"] != 0
        or invalidation["schema"] != "tetra.v1.invalidation-graph.v38"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != source
        or successor.get("next_ready_phase_id") != source
        or successor.get("observed_failure_code")
        != "V1_032R_IMPLEMENTATION_OUTPUT_PHASE_MISMATCH"
        or successor.get("mismatched_output_locators")
        != [RUNTIME_SCHEMA, RUNTIME_INVENTORY]
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V36 successor invalidation closure mismatch")
    for retained in (
        "V1-000#implementation",
        "V1-100#implementation",
        "V1-020#implementation",
        "V1-030#implementation",
        "V1-031#implementation",
        "V1-032#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V36 invalidates valid predecessor {retained}")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": ["V1-032R#implementation"],
        "waiting_external_capabilities": [
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _DIGESTS.CAPABILITY_V2,
            "CAP-SURFACE-INPUT-SNAPSHOT-V1",
        ],
        "proof_ref_mismatch_count": len(
            _V35._V34._V33._V32._V31._V30._V29._V28._V27._proof_ref_mismatches(
                generation
            )
        ),
        "v1_032r_implementation_output_phase": "implementation",
        "authority_repair_owner_task_id": "V1-100",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V36 V1-032R output-phase repair\n\n"
        "V36 preserves immutable V35, the acquire-validated bootstrap trust "
        "boundary, and every completed predecessor implementation through "
        "V1-032. The V35 V1-032R implementation producer binds the normative "
        "runtime-object manifest schema and deterministic runtime-object "
        "inventory, but their task-I/O paths are evidence-only. The live "
        "controller therefore rejects the schema edge before product staging. "
        "V36 assigns exactly those two product outputs to the implementation "
        "phase, preserves their V1-032R owner and implementation producer, "
        "recomputes every dependent proof and authority digest, and invalidates "
        "only descendants of V1-032R#implementation. The object-format evidence "
        "envelope remains evidence-only. No compatibility fallback, stale "
        "restamp, simulated capability, or evidence promotion is admitted.\n"
    )


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    for index, key in enumerate((
        "task_graph",
        "task_io",
        "capabilities",
        "evidence",
        "proof_modules",
        "proof_cases",
        "invalidation",
        "coverage",
        "local_output_catalog",
    )):
        values[OUTPUT_ORDER[index]] = _json_bytes(generation[key])

    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes({
        "schema": "tetra.v1.roadmap-authority-registry.v36",
        "generation": "product-orchestration-v36",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v35",
        "generation": "product-orchestration-v36",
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
        "schema": "tetra.v1.roadmap.generation-closure.v34",
        "generation": "product-orchestration-v36",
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
        b"tetra-product-orchestration-v36\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "V1-100",
        "authority_repair_ready_phase_id": "V1-032R#implementation",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_evidence_reusable": False,
    })
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v38",
        "manifest_version": 36,
        "generation": "product-orchestration-v36",
        "active": True,
        "predecessor": {
            "path": V35_POINTER,
            "sha256": V35_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V36 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V36 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V36 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V36 active manifest is not canonical JSON")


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
                "authoritative V36 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V36 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v36-stage-", dir=root))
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
            raise ValidationFailure("published V36 member differs: " + ", ".join(stale))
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
        description="Product Orchestration V36 V1-032R output-phase renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError) as error:
        print(f"product-orchestration-v36: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
