#!/usr/bin/env python3
"""Publish V38 with closed V1-032R product-runner bindings."""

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
    """The V38 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V37_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v37.py"
V37_POINTER = "docs/contracts/release/v1-authority-manifest.v37.json"
V37_POINTER_SHA256 = (
    "893714c736596bcb13d3dc585221cb798b160b8f38b942af95b37cb40b55b4c0"
)
TASK_ID = "V1-032R"
SOURCE_PHASE = "V1-032R#implementation"
STALE_GENERATED_OUTPUTS = (
    "docs/schemas/tetra.runtime-object-manifest.v1.schema.json",
    "reports/v1_0/compiler/runtime-object-manifest.json",
)
CURRENT_GENERATED_OUTPUTS = (
    "docs/contracts/runtime/rtm-link-combined-v1.json",
    "docs/contracts/runtime/rtm-link-standalone-v1.json",
    "docs/contracts/runtime/runtime-object-trust-manifest.v1.json",
    "reports/v1_0/compiler/object-format-v8.json",
)
OUTPUT_BINDINGS = ("TETRA_COMBINED_OUTPUT", "TETRA_STANDALONE_OUTPUT")
OUTPUT_BINDING_CONTRACT = {
    "type": "absolute-path",
    "source": "typed-task-parameter",
    "required": True,
    "empty_allowed": False,
}


def _load_v37_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v37_for_v38", V37_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V37 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V37 = _load_v37_module()
_PHASE_PROJECTION = _V37._PHASE_PROJECTION
_DIGESTS = _V37._DIGESTS

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v38.json",
    "docs/contracts/release/v1-roadmap-task-io.v38.json",
    "docs/contracts/release/v1-external-capabilities.v37.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v37.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v38.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v38.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v38.json",
    "docs/contracts/release/v1-roadmap-coverage.v38.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v37.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v37.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v37.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v36.json",
    "docs/plans/2026-08-09-tetra-v1-product-orchestration-v38-v1-032r-runner-bindings.md",
    "docs/contracts/release/v1-authority-manifest.v38.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V37_POINTER,
    "scripts/release/v1_0/product_orchestration_v37.py",
    "scripts/release/v1_0/validate-v1-roadmap-v37.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v37_v1_032r_rtm_contract_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v38.py",
    "scripts/release/v1_0/validate-v1-roadmap-v38.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v38_v1_032r_runner_bindings_test.py"
    ),
)
JOURNAL = ".product-orchestration-v38-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V37.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V37._json_bytes(value, canonical=canonical)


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
        ("product-orchestration-v37", "product-orchestration-v38"),
        ("tetra.v1.roadmap.task-graph.v37", "tetra.v1.roadmap.task-graph.v38"),
        ("tetra.v1.roadmap.task-io.v37", "tetra.v1.roadmap.task-io.v38"),
        ("tetra.v1.external-capabilities.v36", "tetra.v1.external-capabilities.v37"),
        (
            "tetra.v1.roadmap.evidence-contracts.v36",
            "tetra.v1.roadmap.evidence-contracts.v37",
        ),
        ("tetra.v1.roadmap.proof-registry.v37", "tetra.v1.roadmap.proof-registry.v38"),
        (
            "tetra.v1.roadmap.proof-case-manifest.v37",
            "tetra.v1.roadmap.proof-case-manifest.v38",
        ),
        ("tetra.v1.invalidation-graph.v39", "tetra.v1.invalidation-graph.v40"),
        ("tetra.v1.roadmap.coverage.v37", "tetra.v1.roadmap.coverage.v38"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v36",
            "tetra.v1.roadmap.local-output-contract-catalog.v37",
        ),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    node_ids = {row["node_id"] for row in nodes}
    if source not in node_ids:
        raise ValidationFailure("V38 invalidation source is absent")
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


def _repair_v1_032r_runner_bindings(generation: dict[str, Any]) -> None:
    task_io = generation["task_io"]
    task = _task(task_io, TASK_ID)
    expected_stale = [
        STALE_GENERATED_OUTPUTS[0],
        "reports/v1_0/compiler/object-format-v8.json",
        STALE_GENERATED_OUTPUTS[1],
    ]
    if task.get("generated_outputs") != expected_stale:
        raise ValidationFailure("V37 stale V1-032R generated-output rows are absent")
    declared = set(task["declared_output_locators"])
    paths = {row["locator"]: row for row in task["paths"]}
    for locator in CURRENT_GENERATED_OUTPUTS:
        path = paths.get(locator)
        if (
            locator not in declared
            or path is None
            or path.get("role") != "generated"
            or path.get("output_owner") != TASK_ID
        ):
            raise ValidationFailure(f"V37 current generated output is not owned: {locator}")
    task["generated_outputs"] = list(CURRENT_GENERATED_OUTPUTS)

    bindings = task_io["environment_bindings"]
    for name in OUTPUT_BINDINGS:
        if name in bindings:
            raise ValidationFailure(f"V37 unexpectedly declares output binding {name}")
        bindings[name] = copy.deepcopy(OUTPUT_BINDING_CONTRACT)
    task["negative_tests"] = [
        *task["negative_tests"],
        "Reject any command environment reference absent from the typed authority binding map.",
        "Reject stale generated-output rows that are not exact declared generated-role outputs of V1-032R.",
    ]


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V37.load_generation(root)
    _V37.validate_generation(root, predecessor)
    generation = _replace(predecessor)
    generation["generation"] = "product-orchestration-v38"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v38",
        "generation": "product-orchestration-v38",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v38",
        "generation": "product-orchestration-v38",
    })
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v37"
    generation["evidence"]["schema"] = "tetra.v1.roadmap.evidence-contracts.v37"
    generation["proof_modules"]["schema"] = "tetra.v1.roadmap.proof-registry.v38"
    generation["proof_cases"]["schema"] = (
        "tetra.v1.roadmap.proof-case-manifest.v38"
    )
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v38",
        "generation": "product-orchestration-v38",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v37",
        "generation": "product-orchestration-v38",
    })
    _repair_v1_032r_runner_bindings(generation)
    _V37._V36._V35._V34._V33._V32._V31._V30._V29._V28._V27._repair_domain_fixture_baselines(
        generation
    )
    _V37._V36._V35._V34._V33._V32._V31._V30._V29._V28._V27._V26._V25._V24._V23._V22._V21._recompute_proof_closure(
        generation
    )
    _V37._V36._V35._V34._V33._V32._V31._V30._V29._V28._V27._close_dispatch_proof_hashes(
        generation
    )

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v40",
        "generation": "product-orchestration-v38",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "V1_032R_RUNNER_BINDINGS_REPAIR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": SOURCE_PHASE,
            "reason": "V1_032R_AUTHORITY_RUNNER_BINDINGS_INCOMPLETE",
            "observed_failure_code": (
                "V1_032R_RUNNER_BINDINGS_AND_GENERATED_OUTPUTS_STALE"
            ),
            "mismatched_task_id": TASK_ID,
            "mismatched_output_locators": list(STALE_GENERATED_OUTPUTS),
            "mismatched_environment_bindings": list(OUTPUT_BINDINGS),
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
    if hashlib.sha256((root / V37_POINTER).read_bytes()).hexdigest() != V37_POINTER_SHA256:
        raise ValidationFailure("immutable Product V37 predecessor drift")
    if generation.get("generation") != "product-orchestration-v38":
        raise ValidationFailure("V38 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v38",
        "task_io": "tetra.v1.roadmap.task-io.v38",
        "capabilities": "tetra.v1.external-capabilities.v37",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v37",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v38",
        "proof_cases": "tetra.v1.roadmap.proof-case-manifest.v38",
        "coverage": "tetra.v1.roadmap.coverage.v38",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v37",
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V38 {key} schema mismatch")
    mismatches = (
        _V37._V36._V35._V34._V33._V32._V31._V30._V29._V28._V27._proof_ref_mismatches(
            generation
        )
    )
    if mismatches:
        raise ValidationFailure(
            "V38 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [path for path in _V37.OUTPUT_ORDER[:-1] if path in encoded]
    if stale:
        raise ValidationFailure("stale V37 authority locator remains: " + ", ".join(stale))

    task_io = generation["task_io"]
    declared_bindings = set(task_io["environment_bindings"])
    for task_row in task_io["tasks"]:
        command = next(
            row for row in task_row["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task_row["task_id"]):
            raise ValidationFailure(f"{task_row['task_id']} active authority binding is stale")

    task = _task(task_io, TASK_ID)
    commands = {row["id"]: row for row in task["commands"]}
    for command_id, binding in (
        ("V1-032R.producer.1", "TETRA_STANDALONE_OUTPUT"),
        ("V1-032R.producer.2", "TETRA_COMBINED_OUTPUT"),
    ):
        if commands.get(command_id, {}).get("environment_refs") != [binding]:
            raise ValidationFailure(f"{command_id} output binding reference mismatch")
        if binding not in declared_bindings:
            raise ValidationFailure(f"{command_id} output binding is untyped")
    if task.get("generated_outputs") != list(CURRENT_GENERATED_OUTPUTS):
        raise ValidationFailure("V1-032R generated-output projection is stale")
    declared = set(task["declared_output_locators"])
    paths = {row["locator"]: row for row in task["paths"]}
    for locator in CURRENT_GENERATED_OUTPUTS:
        path = paths.get(locator)
        if (
            locator not in declared
            or path is None
            or path.get("role") != "generated"
            or path.get("output_owner") != TASK_ID
        ):
            raise ValidationFailure(f"V1-032R generated output mismatch: {locator}")
    if set(STALE_GENERATED_OUTPUTS) & set(task["generated_outputs"]):
        raise ValidationFailure("V1-032R retains superseded generated outputs")
    for name in OUTPUT_BINDINGS:
        if task_io["environment_bindings"].get(name) != OUTPUT_BINDING_CONTRACT:
            raise ValidationFailure(f"V1-032R output binding mismatch: {name}")

    nodes, phase_edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, phase_edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation["phase_nodes"] != nodes
        or invalidation["phase_edges"] != phase_edges
        or invalidation["phase_topological_order"] != order
        or invalidation["phase_cycle_count"] != 0
        or invalidation["schema"] != "tetra.v1.invalidation-graph.v40"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != SOURCE_PHASE
        or successor.get("observed_failure_code")
        != "V1_032R_RUNNER_BINDINGS_AND_GENERATED_OUTPUTS_STALE"
        or successor.get("mismatched_output_locators")
        != list(STALE_GENERATED_OUTPUTS)
        or successor.get("mismatched_environment_bindings")
        != list(OUTPUT_BINDINGS)
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V38 successor invalidation closure mismatch")
    for retained in (
        "V1-000#implementation",
        "V1-100#implementation",
        "V1-020#implementation",
        "V1-030#implementation",
        "V1-031#implementation",
        "V1-032#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V38 invalidates valid predecessor {retained}")


def validate_predecessor(root: Path) -> None:
    if hashlib.sha256((root / V37_POINTER).read_bytes()).hexdigest() != V37_POINTER_SHA256:
        raise ValidationFailure("immutable Product V37 predecessor drift")
    predecessor = _V37.load_generation(root)
    _V37.validate_generation(root, predecessor)


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": [SOURCE_PHASE],
        "waiting_external_capabilities": [
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _DIGESTS.CAPABILITY_V2,
            "CAP-SURFACE-INPUT-SNAPSHOT-V1",
        ],
        "proof_ref_mismatch_count": len(
            _V37._V36._V35._V34._V33._V32._V31._V30._V29._V28._V27._proof_ref_mismatches(
                generation
            )
        ),
        "v1_032r_runner_bindings": "TYPED_AND_CURRENT",
        "authority_repair_owner_task_id": "V1-100",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V38 V1-032R runner-binding repair\n\n"
        "V38 preserves immutable V37, the acquire-validated bootstrap trust "
        "boundary, and every completed predecessor implementation through "
        "V1-032. V37's two RTM evidence producers reference standalone and "
        "kernel-combined product paths that are absent from the typed "
        "environment-binding map, while V1-032R.generated_outputs still names "
        "two removed V36 artifacts. V38 adds the two exact absolute-path typed "
        "bindings, projects only the four current generated-role outputs, "
        "recomputes every dependent authority and proof digest, and invalidates "
        "only descendants of V1-032R#implementation. No compatibility fallback, "
        "stale restamp, simulated capability, or evidence promotion is admitted.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v38",
        "generation": "product-orchestration-v38",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v37",
        "generation": "product-orchestration-v38",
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
        "schema": "tetra.v1.roadmap.generation-closure.v36",
        "generation": "product-orchestration-v38",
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
        b"tetra-product-orchestration-v38\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "V1-100",
        "authority_repair_ready_phase_id": SOURCE_PHASE,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_evidence_reusable": False,
    })
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v40",
        "manifest_version": 38,
        "generation": "product-orchestration-v38",
        "active": True,
        "predecessor": {
            "path": V37_POINTER,
            "sha256": V37_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V38 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V38 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V38 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V38 active manifest is not canonical JSON")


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
                "authoritative V38 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V38 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v38-stage-", dir=root))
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
            raise ValidationFailure("published V38 member differs: " + ", ".join(stale))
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
        description="Product Orchestration V38 V1-032R runner-binding renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError) as error:
        print(f"product-orchestration-v38: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
