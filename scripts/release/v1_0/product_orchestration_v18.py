#!/usr/bin/env python3
"""Publish the bounded Product Orchestration V18 authority repair over V17."""

from __future__ import annotations

import argparse
import copy
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import shutil
import tempfile
from typing import Any


class ValidationFailure(RuntimeError):
    """The V18 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V17_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v17.py"
V17_POINTER = "docs/contracts/release/v1-authority-manifest.v17.json"
V17_POINTER_SHA256 = "07216f59c1ef2a427029ec0f32445ec385eb963e496b952c5872b7b64f9d898b"
SURFACE_AUTHORITY = (
    "docs/contracts/release/v1-011-surface-import-authority.v1.json"
)
TOOLCHAIN_LOCK = "docs/release/v1_0/toolchain-lock.v2.json"


def _load_v17_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v17", V17_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V17 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V17 = _load_v17_module()
_PHASE_PROJECTION = (
    _V17._V16._V15._V14._V13._V12._V11._V10._V9._V8._V7._V6._V5._V4._V3._V2
    ._phase_projection
)

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-execution-kernel.v21.schema.json",
    "docs/contracts/release/v1-roadmap-task-graph.v18.json",
    "docs/contracts/release/v1-roadmap-task-io.v18.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v18.json",
    "docs/plans/2026-07-29-tetra-v1-product-orchestration-v18-dependency-dag.md",
    "docs/contracts/release/v1-authority-manifest.v18.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V17_POINTER,
    "scripts/release/v1_0/product_orchestration_v18.py",
    "scripts/release/v1_0/validate-v1-roadmap-v18.py",
    "scripts/release/v1_0/capture-v1-011-surface-authority.py",
    "scripts/release/v1_0/replay-v1-011-surface.py",
    "tools/scriptstest/release_v10/product_orchestration_v18_successor_test.py",
    "tools/scriptstest/release_v10/v1_011_surface_authority_test.py",
    "tools/scriptstest/release_v10/v1_011_surface_replay_test.py",
    SURFACE_AUTHORITY,
    "docs/plans/2026-07-29-tetra-v1-product-orchestration-v18-authority-repair-design.md",
    "docs/plans/2026-07-29-tetra-v1-product-orchestration-v18-authority-repair.md",
)
JOURNAL = ".product-orchestration-v18-transaction.json"
_PATH_REPLACEMENTS = {
    _V17.OUTPUT_ORDER[0]: OUTPUT_ORDER[0],
    _V17.OUTPUT_ORDER[1]: OUTPUT_ORDER[1],
    _V17.OUTPUT_ORDER[2]: OUTPUT_ORDER[2],
    _V17.OUTPUT_ORDER[7]: OUTPUT_ORDER[3],
    _V17.ACTIVE_POINTER: ACTIVE_POINTER,
}


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V17._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    value = json.loads((root / relative).read_text(encoding="utf-8"))
    if not isinstance(value, dict):
        raise ValidationFailure(f"JSON root is not an object: {relative}")
    return value


def _replace_paths(value: Any) -> Any:
    if isinstance(value, dict):
        return {key: _replace_paths(item) for key, item in value.items()}
    if isinstance(value, list):
        return [_replace_paths(item) for item in value]
    if isinstance(value, str):
        for old, new in _PATH_REPLACEMENTS.items():
            value = value.replace(old, new)
        return value
    return value


def _surface_authority(root: Path) -> dict[str, Any]:
    authority = _load(root, SURFACE_AUTHORITY)
    if authority.get("schema") != "tetra.v1.surface-import-authority.v1":
        raise ValidationFailure("Surface import authority schema mismatch")
    rows = authority.get("rows")
    if not isinstance(rows, list) or len(rows) != authority.get("row_count"):
        raise ValidationFailure("Surface import authority row count mismatch")
    included = [row for row in rows if row.get("included") is True]
    excluded = [row for row in rows if row.get("included") is False]
    if (
        len(included) != authority.get("included_count")
        or len(excluded) != authority.get("excluded_count")
        or [row.get("path") for row in excluded] != ["GOAL.md"]
    ):
        raise ValidationFailure("Surface import inclusion policy mismatch")
    paths = [row.get("path") for row in rows]
    if (
        any(not isinstance(path, str) or not path for path in paths)
        or len(paths) != len(set(paths))
        or paths != sorted(paths, key=lambda path: path.encode("utf-8"))
    ):
        raise ValidationFailure("Surface import paths are invalid or unsorted")
    return authority


def _surface_write_row(snapshot: dict[str, Any]) -> dict[str, Any]:
    tracked = snapshot["origin"] == "tracked"
    return {
        "locator": snapshot["path"],
        "kind": "file",
        "role": "existing_modify" if tracked else "new",
        "scope": "exact",
        "access": "read_write",
        "producer": "V1-011",
        "baseline_producer": "authority-baseline" if tracked else None,
        "output_owner": None,
        "producer_closure": ["V1-011"],
        "baseline_state": "must_exist" if tracked else "must_be_absent",
        "digest_rule": "sha256-exact-bytes",
        "availability_phase": "implementation",
        "consumption_phase": "implementation",
    }


def _surface_authority_read_row() -> dict[str, Any]:
    return {
        "locator": SURFACE_AUTHORITY,
        "kind": "file",
        "role": "existing_read",
        "scope": "exact",
        "access": "read",
        "producer": "authority-baseline",
        "baseline_producer": "authority-baseline",
        "output_owner": None,
        "producer_closure": ["authority-baseline"],
        "baseline_state": "must_exist",
        "digest_rule": "sha256-exact-bytes",
        "availability_phase": "implementation",
        "consumption_phase": "implementation",
    }


def _toolchain_lock_read_row() -> dict[str, Any]:
    return {
        "locator": TOOLCHAIN_LOCK,
        "kind": "file",
        "role": "generated",
        "scope": "exact",
        "access": "read",
        "producer": "V1-000",
        "baseline_producer": "V1-000",
        "output_owner": None,
        "producer_closure": ["V1-000"],
        "baseline_state": "producer_owned",
        "digest_rule": "sha256-exact-bytes",
        "availability_phase": "evidence",
        "consumption_phase": "implementation",
    }


def _build_generation(root: Path) -> dict[str, Any]:
    generation = copy.deepcopy(_V17.load_generation(root))
    graph = _replace_paths(generation["task_graph"])
    task_io = _replace_paths(generation["task_io"])
    graph["schema"] = "tetra.v1.roadmap.task-graph.v18"
    graph["generation"] = "product-orchestration-v18"
    task_io["schema"] = "tetra.v1.roadmap.task-io.v18"
    task_io["generation"] = "product-orchestration-v18"

    graph_rows = {row["id"]: row for row in graph["tasks"]}
    predecessor = {
        "task_id": "V1-000",
        "phase": "evidence",
        "required_outcome": "DONE",
    }
    if predecessor not in graph_rows["V1-003"]["implementation_predecessors"]:
        graph_rows["V1-003"]["implementation_predecessors"].insert(0, predecessor)

    io_rows = {row["task_id"]: row for row in task_io["tasks"]}
    v1_003 = io_rows["V1-003"]
    if any(path["locator"] == TOOLCHAIN_LOCK for path in v1_003["paths"]):
        raise ValidationFailure("V17 unexpectedly already owns the V1-003 lock read")
    v1_003["paths"].append(_toolchain_lock_read_row())
    v1_003["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))

    authority = _surface_authority(root)
    v1_011 = io_rows["V1-011"]
    existing = {path["locator"] for path in v1_011["paths"]}
    imported = {
        row["path"]
        for row in authority["rows"]
        if row["included"] is True
    }
    overlap = existing & imported
    if overlap:
        raise ValidationFailure(
            "Surface import collides with V1-011 path authority: "
            + ", ".join(sorted(overlap))
        )
    if SURFACE_AUTHORITY in existing:
        raise ValidationFailure("Surface authority read is already declared")
    v1_011["paths"].append(_surface_authority_read_row())
    v1_011["paths"].extend(
        _surface_write_row(row)
        for row in authority["rows"]
        if row["included"] is True
    )
    v1_011["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))

    nodes, edges, order = _PHASE_PROJECTION(graph)
    invalidation = {
        "schema": "tetra.v1.invalidation-graph.v20",
        "generation": "product-orchestration-v18",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
    }
    generation.update({
        "generation": "product-orchestration-v18",
        "task_graph": graph,
        "task_io": task_io,
        "invalidation": invalidation,
    })
    return generation


def load_generation(root: Path) -> dict[str, Any]:
    manifest = _load(root, ACTIVE_POINTER)
    predecessor = _V17.load_generation(root)
    return {
        **predecessor,
        "generation": manifest["generation"],
        "task_graph": _load(root, OUTPUT_ORDER[1]),
        "task_io": _load(root, OUTPUT_ORDER[2]),
        "invalidation": _load(root, OUTPUT_ORDER[3]),
        "native_authority": manifest["native_authority"],
        "transition_policy": manifest["transition_policy"],
        "promotion_policy": manifest["promotion_policy"],
    }


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    predecessor_bytes = (root / V17_POINTER).read_bytes()
    if hashlib.sha256(predecessor_bytes).hexdigest() != V17_POINTER_SHA256:
        raise ValidationFailure("immutable V17 predecessor manifest drift")
    _V17.validate_generation(root, _V17.load_generation(root))
    if generation.get("generation") != "product-orchestration-v18":
        raise ValidationFailure("V18 generation identity mismatch")
    graph = generation["task_graph"]
    task_io = generation["task_io"]
    if graph.get("schema") != "tetra.v1.roadmap.task-graph.v18":
        raise ValidationFailure("V18 task graph schema mismatch")
    if task_io.get("schema") != "tetra.v1.roadmap.task-io.v18":
        raise ValidationFailure("V18 task I/O schema mismatch")
    if len(graph.get("tasks", [])) != 140 or len(graph.get("bootstrap_tasks", [])) != 6:
        raise ValidationFailure("public task identity cardinality drift")
    if {row["id"] for row in graph["tasks"]} != {
        row["task_id"] for row in task_io["tasks"]
    }:
        raise ValidationFailure("task graph/task I/O identity mismatch")

    graph_rows = {row["id"]: row for row in graph["tasks"]}
    expected_predecessor = {
        "task_id": "V1-000",
        "phase": "evidence",
        "required_outcome": "DONE",
    }
    if expected_predecessor not in graph_rows["V1-003"]["implementation_predecessors"]:
        raise ValidationFailure("V1-003 evidence predecessor repair is absent")
    io_rows = {row["task_id"]: row for row in task_io["tasks"]}
    lock_rows = [
        row for row in io_rows["V1-003"]["paths"]
        if row["locator"] == TOOLCHAIN_LOCK
    ]
    if lock_rows != [_toolchain_lock_read_row()]:
        raise ValidationFailure("V1-003 toolchain-lock read authority mismatch")

    authority = _surface_authority(root)
    included = {
        row["path"] for row in authority["rows"] if row["included"] is True
    }
    v1_011_paths = io_rows["V1-011"]["paths"]
    writes = {
        row["locator"] for row in v1_011_paths
        if (
            row.get("producer") == "V1-011"
            and row.get("output_owner") is None
            and row.get("access") == "read_write"
        )
    }
    if writes != included:
        raise ValidationFailure("V1-011 Surface write authority is not bijective")
    authority_rows = [
        row for row in v1_011_paths if row["locator"] == SURFACE_AUTHORITY
    ]
    if authority_rows != [_surface_authority_read_row()] or "GOAL.md" in writes:
        raise ValidationFailure("V1-011 Surface authority/exclusion mismatch")

    nodes, edges, order = _PHASE_PROJECTION(graph)
    if len(nodes) != 286 or len(order) != 286:
        raise ValidationFailure("phase projection cardinality drift or cycle")
    positions = {node: index for index, node in enumerate(order)}
    if any(positions[edge["source"]] >= positions[edge["target"]] for edge in edges):
        raise ValidationFailure("phase projection forward contradiction")
    expected_edge = {
        "source": "V1-000#evidence",
        "target": "V1-003#implementation",
        "required_outcome": "DONE",
    }
    if expected_edge not in edges:
        raise ValidationFailure("V1-003 phase edge is absent")
    invalidation = generation["invalidation"]
    if (
        invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_cycle_count") != 0
    ):
        raise ValidationFailure("V18 invalidation projection mismatch")

    encoded_io = json.dumps(task_io, ensure_ascii=False)
    if (
        _V17.OUTPUT_ORDER[1] in encoded_io
        or _V17.OUTPUT_ORDER[2] in encoded_io
    ):
        raise ValidationFailure("V17 graph/task-I/O command reference leaked into V18")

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
    if owned_pairs != catalog:
        raise ValidationFailure("V18 local output ownership closure mismatch")


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V18 dependency projection\n\n"
        "V18 preserves immutable V17 product semantics and public task IDs. "
        "It adds the missing `V1-000#evidence -> V1-003#implementation` edge, "
        "binds the generated toolchain-lock read, and gives V1-011 exact "
        "per-path authority for all 414 included frozen Surface changes. "
        "`GOAL.md` remains excluded. No external evidence, approval, source "
        "capture, build, review, or publication receipt is created.\n"
    )


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root)
    validate_generation(root, generation)
    kernel = copy.deepcopy(_load(root, _V17.OUTPUT_ORDER[0]))
    kernel.update({
        "$id": "https://tetra.invalid/schema/v1/roadmap-execution-kernel.v21",
        "title": "Tetra v1 Product Orchestration execution kernel v21",
        "schema": "tetra.v1.roadmap.execution-kernel.v21",
    })
    values: dict[str, bytes] = {
        OUTPUT_ORDER[0]: _json_bytes(kernel),
        OUTPUT_ORDER[1]: _json_bytes(generation["task_graph"]),
        OUTPUT_ORDER[2]: _json_bytes(generation["task_io"]),
        OUTPUT_ORDER[3]: _json_bytes(generation["invalidation"]),
        OUTPUT_ORDER[4]: _appendix().encode("utf-8"),
    }
    content_rows = [{
        "path": path,
        "bytes_u64": str(len(values[path])),
        "sha256": hashlib.sha256(values[path]).hexdigest(),
    } for path in OUTPUT_ORDER[:-1]]
    source_rows = [{
        "path": path,
        "bytes_u64": str((root / path).stat().st_size),
        "sha256": hashlib.sha256((root / path).read_bytes()).hexdigest(),
    } for path in SOURCE_PATHS]
    digest = hashlib.sha256(
        b"tetra-product-orchestration-v18\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v21",
        "manifest_version": 18,
        "generation": "product-orchestration-v18",
        "active": True,
        "predecessor": {
            "path": V17_POINTER,
            "sha256": V17_POINTER_SHA256,
            "state": "IMMUTABLE_REPLAY_INPUT",
        },
        "native_authority": generation["native_authority"],
        "content_rows": content_rows,
        "content_row_count": len(content_rows),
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
        raise ValidationFailure("partial or reordered V18 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(
        OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True
    ):
        if (
            row["path"] != path
            or row["sha256"] != hashlib.sha256(outputs[path]).hexdigest()
            or row["bytes_u64"] != str(len(outputs[path]))
        ):
            raise ValidationFailure(f"mixed or stale V18 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V18 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V18 active manifest is not canonical JSON")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    if not write:
        stale = [
            path for path, data in outputs.items()
            if not (root / path).is_file() or (root / path).read_bytes() != data
        ]
        if stale:
            raise ValidationFailure(
                "authoritative V18 successor differs: " + ", ".join(stale)
            )
        validate_generation(root, load_generation(root))
        return {"mode": "check", "status": "current", "output_count": len(outputs)}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V18 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v18-stage-", dir=root))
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
        description="Product Orchestration V18 authority repair renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, TypeError, ValueError) as error:
        print(f"product-orchestration-v18: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
