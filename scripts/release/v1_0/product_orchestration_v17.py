#!/usr/bin/env python3
"""Publish Product Orchestration V17 over immutable V16 generation bytes."""

from __future__ import annotations

import argparse
import copy
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import shutil
import struct
import tempfile
from typing import Any


class ValidationFailure(RuntimeError):
    """The V17 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V16_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v16.py"
V16_POINTER = "docs/contracts/release/v1-authority-manifest.v16.json"
V16_POINTER_SHA256 = "49b03caa0491458a24d8ec6677108f31a42d2e6986dd4f1309f75d952e671148"
NATIVE_AUTHORITY_PATH = "docs/architecture/native_toolchain_capsule_v16.md"
NATIVE_AUTHORITY_SHA256 = "b1d118c9783cccd132244b90458535e00b258e55db1b7828186146788a9080d8"
NATIVE_TASKS = ("V1-000A", "V1-000H", "V1-000B", "V1-000")


def _load_v16_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v16", V16_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V16 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V16 = _load_v16_module()
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-execution-kernel.v20.schema.json",
    "docs/contracts/release/v1-roadmap-task-graph.v17.json",
    "docs/contracts/release/v1-roadmap-task-io.v17.json",
    "docs/contracts/release/v1-external-capabilities.v17.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v17.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v18.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v18.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v17.json",
    "docs/contracts/release/v1-roadmap-coverage.v18.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v17.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v17.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v17.schema.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v17.json",
    "docs/contracts/release/v1-roadmap-json-resolution.v18.schema.json",
    "docs/contracts/release/v1-roadmap-json-resolution.v18.json",
    "docs/contracts/release/v1-roadmap-publication-effects.v17.schema.json",
    "docs/contracts/release/v1-roadmap-publication-effects.v17.json",
    "docs/contracts/release/v1-authority-block-registry.v17.schema.json",
    "docs/contracts/release/v1-authority-block-registry.v17.json",
    "docs/contracts/release/v1-roadmap-schema-store.v16.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v16.json",
    "docs/plans/2026-07-29-tetra-v1-product-orchestration-v17-dependency-dag.md",
    "docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md",
    "docs/release/v1_0/technical_decision_ledger.md",
    "docs/contracts/release/v1-authority-manifest.v17.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V16_POINTER,
    "scripts/release/v1_0/product_orchestration_v16.py",
    "scripts/release/v1_0/product_orchestration_v17.py",
    "scripts/release/v1_0/validate-v1-roadmap-v17.py",
    "tools/scriptstest/release_v10/product_orchestration_v17_successor_test.py",
    "docs/architecture/ARCHITECTURE_FREEZE.md",
    NATIVE_AUTHORITY_PATH,
)
JOURNAL = ".product-orchestration-v17-transaction.json"
MARKER_BEGIN = "<!-- PRODUCT_ORCHESTRATION_V17_BEGIN -->"
MARKER_END = "<!-- PRODUCT_ORCHESTRATION_V17_END -->"
_PATH_REPLACEMENTS = {
    old: new for old, new in zip(_V16.OUTPUT_ORDER, OUTPUT_ORDER, strict=True)
}


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V16._json_bytes(value, canonical=canonical)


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
    if isinstance(value, str):
        for old, new in _PATH_REPLACEMENTS.items():
            value = value.replace(old, new)
        if value == "product-orchestration-v16":
            value = "product-orchestration-v17"
        return value
    return value


def _native_assignments() -> dict[str, tuple[str, ...]]:
    return {
        task_id: tuple(dict.fromkeys(locators))
        for task_id, locators in _V16._native_assignments().items()
    }


def _native_evidence_assignments() -> dict[str, tuple[str, ...]]:
    return {
        task_id: tuple(locators)
        for task_id, locators in _V16._native_evidence_assignments().items()
    }


def _native_base():
    return _V16._native_base()


def _repair_native_command_output_edges(task_io: dict[str, Any]) -> None:
    rows = {row["task_id"]: row for row in task_io["tasks"]}
    for task_id in NATIVE_TASKS:
        row = rows[task_id]
        path_phases = {
            path["locator"]: path["availability_phase"]
            for path in row["paths"]
            if (
                path.get("output_owner") == task_id
                and path.get("kind") != "external"
            )
        }
        command_phases = {
            command["id"]: command["execution_phase"]
            for command in row["commands"]
        }
        repaired = []
        seen: set[tuple[str, str]] = set()
        for edge in row["command_output_edges"]:
            key = (edge["producer_command_id"], edge["locator"])
            if key in seen:
                raise ValidationFailure(
                    f"duplicate Native command output edge: {task_id}: {key}"
                )
            seen.add(key)
            if (
                edge["locator"] not in path_phases
                or edge["producer_command_id"] not in command_phases
                or path_phases[edge["locator"]]
                != command_phases[edge["producer_command_id"]]
            ):
                continue
            repaired.append(edge)
        row["command_output_edges"] = repaired


def _build_generation(root: Path) -> dict[str, Any]:
    generation = _replace(_V16.load_generation(root))
    graph = generation["task_graph"]
    task_io = generation["task_io"]
    graph["schema"] = "tetra.v1.roadmap.task-graph.v17"
    task_io["schema"] = "tetra.v1.roadmap.task-io.v17"
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v17"
    generation["evidence"]["schema"] = "tetra.v1.roadmap.evidence-contracts.v17"
    generation["proof_modules"]["schema"] = "tetra.v1.roadmap.proof-registry.v18"
    generation["proof_cases"]["schema"] = "tetra.v1.roadmap.proof-case-manifest.v18"
    generation["coverage"]["schema"] = "tetra.v1.roadmap.coverage.v18"
    generation["local_output_catalog"]["schema"] = (
        "tetra.v1.roadmap.local-output-contract-catalog.v17"
    )
    generation["generation"] = "product-orchestration-v17"
    generation["native_authority"] = copy.deepcopy(
        _V16.load_generation(root)["native_authority"]
    )
    base = _native_base()
    rows = {row["task_id"]: row for row in task_io["tasks"]}
    for task in [*task_io["bootstrap_tasks"], *task_io["tasks"]]:
        for command in task["commands"]:
            if (
                command["execution_phase"] == "implementation"
                and command["required_capability_ids"]
            ):
                raise ValidationFailure(
                    "external capability leaked into implementation command"
                )
    for task_id, locators in _native_assignments().items():
        row = rows[task_id]
        existing = {path["locator"] for path in row["paths"]}
        for locator in locators:
            if locator not in existing:
                row["paths"].append(base._owned_path(task_id, locator))
        row["paths"].sort(key=lambda path: path["locator"].encode("utf-8"))
        row["declared_output_locators"] = base._output_locators(task_io, task_id)
        row["generated_outputs"] = list(row["declared_output_locators"])
    _repair_native_command_output_edges(task_io)

    task_order = {
        task_id: index
        for index, task_id in enumerate([
            *(row["task_id"] for row in task_io["bootstrap_tasks"]),
            *(row["task_id"] for row in task_io["tasks"]),
        ])
    }
    catalog_rows = []
    for task in [*task_io["bootstrap_tasks"], *task_io["tasks"]]:
        for path in task["paths"]:
            if (
                path.get("output_owner") != task["task_id"]
                or path.get("kind") == "external"
            ):
                continue
            catalog_rows.append({
                "task_id": task["task_id"],
                "locator": path["locator"],
                "locator_kind": (
                    "LOCAL_TREE" if path["kind"] == "directory" else "LOCAL_FILE"
                ),
                "content_contract_kind": (
                    "TREE" if path["kind"] == "directory" else "BYTES"
                ),
                "schema_id": None,
                "availability_phase": path["availability_phase"],
            })
    catalog_rows.sort(
        key=lambda row: (
            task_order[row["task_id"]],
            row["locator"].encode("utf-8"),
        )
    )
    topology = [f"{row['task_id']}|{row['locator']}" for row in catalog_rows]
    preimage = bytearray(b"tetra.v1.roadmap.output-topology.v1\0")
    preimage.extend(struct.pack(">I", len(topology)))
    for item in topology:
        encoded = item.encode()
        preimage.extend(struct.pack(">I", len(encoded)))
        preimage.extend(encoded)
    counts: dict[str, int] = {}
    for row in catalog_rows:
        kind = row["content_contract_kind"]
        counts[kind] = counts.get(kind, 0) + 1
    generation["local_output_catalog"].update({
        "rows": catalog_rows,
        "local_output_count": len(catalog_rows),
        "contract_kind_counts": counts,
        "local_output_topology_sha256": hashlib.sha256(preimage).hexdigest(),
        "generation": "product-orchestration-v17",
    })
    base._repair_native_proofs(generation)
    nodes, edges, order = (
        _V16._V15._V14._V13._V12._V11._V10._V9._V8._V7._V6._V5._V4._V3._V2
        ._phase_projection(graph)
    )
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v19",
        "generation": "product-orchestration-v17",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
    }
    return generation


def load_generation(root: Path) -> dict[str, Any]:
    result = {
        "task_graph": _load(root, OUTPUT_ORDER[1]),
        "task_io": _load(root, OUTPUT_ORDER[2]),
        "capabilities": _load(root, OUTPUT_ORDER[3]),
        "evidence": _load(root, OUTPUT_ORDER[4]),
        "proof_modules": _load(root, OUTPUT_ORDER[5]),
        "proof_cases": _load(root, OUTPUT_ORDER[6]),
        "invalidation": _load(root, OUTPUT_ORDER[7]),
        "coverage": _load(root, OUTPUT_ORDER[8]),
        "local_output_catalog": _load(root, OUTPUT_ORDER[12]),
    }
    manifest = _load(root, ACTIVE_POINTER)
    result.update({
        "generation": manifest["generation"],
        "native_authority": manifest["native_authority"],
        "transition_policy": manifest["transition_policy"],
        "promotion_policy": manifest["promotion_policy"],
    })
    return result


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V16_POINTER).read_bytes()).hexdigest() != V16_POINTER_SHA256:
        raise ValidationFailure("immutable V16 predecessor manifest drift")
    if hashlib.sha256((root / NATIVE_AUTHORITY_PATH).read_bytes()).hexdigest() != NATIVE_AUTHORITY_SHA256:
        raise ValidationFailure("Native Toolchain V16 authority digest drift")
    if generation.get("generation") != "product-orchestration-v17":
        raise ValidationFailure("V17 generation identity mismatch")
    expected_authority = {
        "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V16",
        "path": NATIVE_AUTHORITY_PATH,
        "sha256": NATIVE_AUTHORITY_SHA256,
        "integration_state": "ACTIVE_EXECUTABLE_RECIPE_INTERFACE",
    }
    if generation.get("native_authority") != expected_authority:
        raise ValidationFailure("Native Toolchain V16 authority binding mismatch")
    graph = generation["task_graph"]
    task_io = generation["task_io"]
    if graph.get("schema") != "tetra.v1.roadmap.task-graph.v17":
        raise ValidationFailure("V17 task graph schema mismatch")
    if task_io.get("schema") != "tetra.v1.roadmap.task-io.v17":
        raise ValidationFailure("V17 task I/O schema mismatch")
    if len(graph.get("tasks", [])) != 140 or len(graph.get("bootstrap_tasks", [])) != 6:
        raise ValidationFailure("public task identity cardinality drift")
    if {row["id"] for row in graph["tasks"]} != {
        row["task_id"] for row in task_io["tasks"]
    }:
        raise ValidationFailure("task graph/task I/O identity mismatch")
    nodes, edges, order = (
        _V16._V15._V14._V13._V12._V11._V10._V9._V8._V7._V6._V5._V4._V3._V2
        ._phase_projection(graph)
    )
    if len(nodes) != 286 or len(order) != 286:
        raise ValidationFailure("phase projection cardinality drift or cycle")
    positions = {node: index for index, node in enumerate(order)}
    if any(positions[edge["source"]] >= positions[edge["target"]] for edge in edges):
        raise ValidationFailure("phase projection forward contradiction")
    rows = {row["task_id"]: row for row in task_io["tasks"]}
    for task_id, locators in _native_assignments().items():
        owned = {
            path["locator"]
            for path in rows[task_id]["paths"]
            if (
                path.get("output_owner") == task_id
                and path["availability_phase"] == "implementation"
            )
        }
        if not set(locators) <= owned:
            raise ValidationFailure(
                f"Native V17 G0 reservation incomplete for {task_id}"
            )
    for task_id, locators in _native_evidence_assignments().items():
        owned = {
            path["locator"]
            for path in rows[task_id]["paths"]
            if (
                path.get("output_owner") == task_id
                and path["availability_phase"] == "evidence"
            )
        }
        if not set(locators) <= owned:
            raise ValidationFailure(
                f"Native V17 evidence reservation incomplete for {task_id}"
            )
    stale_evidence = [
        path["locator"]
        for task_id in NATIVE_TASKS
        for path in rows[task_id]["paths"]
        if path["locator"].startswith(
            "reports/v1_0/provenance/native-toolchain-v15/"
        )
    ]
    if stale_evidence:
        raise ValidationFailure("V15 evidence locator leaked into V17 generation")
    for task_id in NATIVE_TASKS:
        row = rows[task_id]
        path_phases = {
            path["locator"]: path["availability_phase"]
            for path in row["paths"]
            if (
                path.get("output_owner") == task_id
                and path.get("kind") != "external"
            )
        }
        command_phases = {
            command["id"]: command["execution_phase"]
            for command in row["commands"]
        }
        for edge in row["command_output_edges"]:
            if (
                path_phases.get(edge["locator"])
                != command_phases.get(edge["producer_command_id"])
            ):
                raise ValidationFailure(
                    f"Native V17 command-output phase mismatch: "
                    f"{task_id}: {edge['locator']}"
                )
    owned_pairs = {
        (task["task_id"], path["locator"])
        for task in [*task_io["bootstrap_tasks"], *task_io["tasks"]]
        for path in task["paths"]
        if (
            path.get("output_owner") == task["task_id"]
            and path.get("kind") != "external"
        )
    }
    catalog = {
        (row["task_id"], row["locator"])
        for row in generation["local_output_catalog"]["rows"]
    }
    if catalog != owned_pairs:
        raise ValidationFailure("V17 local output ownership closure mismatch")
    proof_rows = {
        row["task_id"]: row
        for row in generation["proof_modules"]["proof_contracts"]
    }
    evidence_rows = {
        row["task_id"]: row for row in generation["evidence"]["contracts"]
    }
    case_rows = {
        row["task_id"]: row
        for row in generation["proof_cases"]["task_case_manifests"]
    }
    for task_id in NATIVE_TASKS:
        locators = _native_base()._output_locators(task_io, task_id)
        proof_locators = sorted(
            claim["output_locator_ids"][0]
            for claim in proof_rows[task_id]["done_claims"]
            if claim["claim_kind"] == "DECLARED_OUTPUT"
        )
        if (
            proof_locators != locators
            or evidence_rows[task_id]["generated_outputs"] != locators
        ):
            raise ValidationFailure(
                f"Native V17 proof/evidence locator closure mismatch for {task_id}"
            )
        if any(
            case["evidence_output_locator_ids"] != locators
            for case in case_rows[task_id]["cases"]
        ):
            raise ValidationFailure(
                f"Native V17 proof case locator closure mismatch for {task_id}"
            )


def _schema(schema_id: str, schema_const: str) -> dict[str, Any]:
    return (
        _V16._V15._V14._V13._V12._V11._V10._V9._V8._V7._V6._V5._V4._V3._V2
        ._simple_schema(schema_id, schema_const)
    )


def _appendix() -> str:
    body = (
        "## Product Orchestration V17 output-edge projection\n\n"
        "Product Orchestration generation `product-orchestration-v17` preserves "
        "all 140 product and six bootstrap task identities over immutable V16 "
        "bytes. It removes only stale Native command-output edges whose locator "
        "is no longer task-owned in the command phase. No path, capability, "
        "proof claim, runtime binding, source capture, compiler build, host "
        "qualification, review, or publication evidence is added.\n"
    )
    return f"\n{MARKER_BEGIN}\n{body.rstrip()}\n{MARKER_END}\n"


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    kernel = _replace(_load(root, _V16.OUTPUT_ORDER[0]))
    kernel.update({
        "$id": "https://tetra.invalid/schema/v1/roadmap-execution-kernel.v20",
        "title": "Tetra v1 Product Orchestration execution kernel v20",
        "schema": "tetra.v1.roadmap.execution-kernel.v20",
    })
    values[OUTPUT_ORDER[0]] = _json_bytes(kernel)
    mapping = {
        1: "task_graph",
        2: "task_io",
        3: "capabilities",
        4: "evidence",
        5: "proof_modules",
        6: "proof_cases",
        7: "invalidation",
        8: "coverage",
        12: "local_output_catalog",
    }
    for index, key in mapping.items():
        values[OUTPUT_ORDER[index]] = _json_bytes(generation[key])
    values[OUTPUT_ORDER[11]] = _json_bytes(_schema(
        "https://tetra.invalid/schema/v1/roadmap-local-output-catalog.v17",
        "tetra.v1.roadmap.local-output-contract-catalog.v17",
    ))
    json_resolution = _replace(_load(root, _V16.OUTPUT_ORDER[14]))
    json_resolution.update({
        "schema": "tetra.v1.roadmap.json-resolution.v18",
        "generation": "product-orchestration-v17",
        "active_schema_store": OUTPUT_ORDER[19],
    })
    values[OUTPUT_ORDER[13]] = _json_bytes(_schema(
        "https://tetra.invalid/schema/v1/roadmap-json-resolution.v18",
        "tetra.v1.roadmap.json-resolution.v18",
    ))
    values[OUTPUT_ORDER[14]] = _json_bytes(json_resolution)
    publication = _replace(_load(root, _V16.OUTPUT_ORDER[16]))
    publication.update({
        "schema": "tetra.v1.roadmap.publication-effects.v17",
        "generation": "product-orchestration-v17",
    })
    values[OUTPUT_ORDER[15]] = _json_bytes(_schema(
        "https://tetra.invalid/schema/v1/roadmap-publication-effects.v17",
        "tetra.v1.roadmap.publication-effects.v17",
    ))
    values[OUTPUT_ORDER[16]] = _json_bytes(publication)
    values[OUTPUT_ORDER[17]] = _json_bytes(_schema(
        "https://tetra.invalid/schema/v1/authority-block-registry.v17",
        "tetra.v1.authority-block-registry.v17",
    ))
    block = _replace(copy.deepcopy(_load(root, _V16.OUTPUT_ORDER[18])))
    block.update({
        "schema": "tetra.v1.authority-block-registry.v17",
        "registry_version": 17,
        "registry_generation": "17",
        "predecessor": {
            "path": _V16.OUTPUT_ORDER[18],
            "raw_sha256": hashlib.sha256(
                (root / _V16.OUTPUT_ORDER[18]).read_bytes()
            ).hexdigest(),
            "state": "CHAINED_IMMUTABLE",
        },
        "schema_binding": {
            "path": OUTPUT_ORDER[17],
            "raw_sha256": "GENERATION_CLOSURE_BOUND",
        },
    })
    values[OUTPUT_ORDER[18]] = _json_bytes(block, canonical=True)
    values[OUTPUT_ORDER[19]] = _json_bytes({
        "schema": "tetra.v1.roadmap.schema-store.v16",
        "generation": "product-orchestration-v17",
        "schemas": [
            {"path": path}
            for path in OUTPUT_ORDER
            if path.endswith(".schema.json")
        ],
    })
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes({
        "schema": "tetra.v1.roadmap-authority-registry.v19",
        "generation": "product-orchestration-v17",
        "active_pointer": ACTIVE_POINTER,
        "entries": [{
            "path": path,
            "kind": "FILE",
            "authority_class": (
                "GENERATION_POINTER"
                if path == ACTIVE_POINTER
                else "CONTENT_AUTHORITY"
            ),
        } for path in registry_paths],
    })
    output_rows = [{
        "task_id": row["task_id"],
        "locator": row["locator"],
        "availability_phase": row["availability_phase"],
        "owner": row["task_id"],
    } for row in generation["local_output_catalog"]["rows"]]
    values[OUTPUT_ORDER[10]] = _json_bytes({
        "schema": "tetra.v1.roadmap.output-content-registry.v17",
        "generation": "product-orchestration-v17",
        "rows": output_rows,
        "row_count": len(output_rows),
    })
    values[OUTPUT_ORDER[21]] = (
        "# Tetra v1 Product Orchestration V17 dependency projection\n"
        + _appendix()
    ).encode()
    values[OUTPUT_ORDER[22]] = (root / OUTPUT_ORDER[22]).read_bytes()
    values[OUTPUT_ORDER[23]] = (root / OUTPUT_ORDER[23]).read_bytes()
    closure_members = [{
        "path": path,
        "bytes_u64": str(len(values[path])),
        "sha256": hashlib.sha256(values[path]).hexdigest(),
    } for path in OUTPUT_ORDER[:20] + OUTPUT_ORDER[21:24]]
    source_rows = [{
        "path": path,
        "bytes_u64": str((root / path).stat().st_size),
        "sha256": hashlib.sha256((root / path).read_bytes()).hexdigest(),
    } for path in SOURCE_PATHS]
    values[OUTPUT_ORDER[20]] = _json_bytes({
        "schema": "tetra.v1.roadmap.generation-closure.v16",
        "generation": "product-orchestration-v17",
        "members": closure_members,
        "member_count": len(closure_members),
        "source_rows": source_rows,
        "source_row_count": len(source_rows),
    })
    manifest_rows = [{
        "path": path,
        "bytes_u64": str(len(values[path])),
        "sha256": hashlib.sha256(values[path]).hexdigest(),
    } for path in OUTPUT_ORDER[:-1]]
    digest = hashlib.sha256(
        b"tetra-product-orchestration-v17\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*manifest_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v20",
        "manifest_version": 17,
        "generation": "product-orchestration-v17",
        "active": True,
        "predecessor": {
            "path": V16_POINTER,
            "sha256": V16_POINTER_SHA256,
            "state": "IMMUTABLE_REPLAY_INPUT",
        },
        "native_authority": generation["native_authority"],
        "content_rows": manifest_rows,
        "content_row_count": len(manifest_rows),
        "source_rows": source_rows,
        "source_row_count": len(source_rows),
        "generation_sha256": digest,
        "pointer_publish_policy": "ACTIVE_MANIFEST_REPLACED_LAST",
        "transition_policy": generation["transition_policy"],
        "promotion_policy": generation["promotion_policy"],
    }, canonical=True)
    return {path: values[path] for path in OUTPUT_ORDER}


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER:
        raise ValidationFailure(
            "partial or reordered Product Orchestration V17 generation"
        )
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(
        OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True
    ):
        if (
            row["path"] != path
            or row["sha256"] != hashlib.sha256(outputs[path]).hexdigest()
        ):
            raise ValidationFailure(f"mixed or stale V17 generation member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        expected = {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"V17 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V17 active manifest is not canonical JSON")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    if not write:
        stale = [
            path
            for path, data in outputs.items()
            if not (root / path).is_file()
            or (root / path).read_bytes() != data
        ]
        if stale:
            raise ValidationFailure(
                "authoritative V17 successor differs: " + ", ".join(stale)
            )
        validate_generation(root, load_generation(root))
        return {"mode": "check", "status": "current", "output_count": len(outputs)}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V17 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(
        prefix=".product-orchestration-v17-stage-", dir=root
    ))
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
                (backups / str(index)).write_bytes(destination.read_bytes())
            destination.parent.mkdir(parents=True, exist_ok=True)
            os.replace(stage / "outputs" / path, destination)
            published.append(path)
        journal.unlink()
        validate_generation(root, load_generation(root))
        return {
            "mode": "write",
            "status": "published",
            "output_count": len(outputs),
            "generation_sha256": json.loads(
                outputs[ACTIVE_POINTER]
            )["generation_sha256"],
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
        description="Native Toolchain V17 Product Orchestration renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (
        ValidationFailure,
        OSError,
        KeyError,
        TypeError,
        ValueError,
    ) as error:
        print(f"product-orchestration-v17: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
