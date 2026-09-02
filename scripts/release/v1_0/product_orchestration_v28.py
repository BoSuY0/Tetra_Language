#!/usr/bin/env python3
"""Publish V28 after the retained WK-EXE-01 envelope fails replay."""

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
    """The V28 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V27_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v27.py"
V27_POINTER = "docs/contracts/release/v1-authority-manifest.v27.json"
V27_POINTER_SHA256 = (
    "0e370f6e8d032194b17e8cc4375e78d510b95bc50df1d3fd1d2643c57e520c66"
)


def _load_v27_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v27", V27_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V27 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V27 = _load_v27_module()
_PHASE_PROJECTION = _V27._PHASE_PROJECTION
_DIGESTS = _V27._DIGESTS

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v28.json",
    "docs/contracts/release/v1-roadmap-task-io.v28.json",
    "docs/contracts/release/v1-external-capabilities.v27.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v27.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v28.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v28.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v28.json",
    "docs/contracts/release/v1-roadmap-coverage.v28.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v27.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v27.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v27.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v26.json",
    "docs/plans/2026-08-09-tetra-v1-product-orchestration-v28-bootstrap-replay.md",
    "docs/contracts/release/v1-authority-manifest.v28.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V27_POINTER,
    "scripts/release/v1_0/product_orchestration_v27.py",
    "scripts/release/v1_0/validate-v1-roadmap-v27.py",
    "tools/scriptstest/release_v10/product_orchestration_v27_execution_owner_test.py",
    "scripts/release/v1_0/product_orchestration_v28.py",
    "scripts/release/v1_0/validate-v1-roadmap-v28.py",
    "tools/scriptstest/release_v10/product_orchestration_v28_bootstrap_replay_test.py",
)
JOURNAL = ".product-orchestration-v28-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V27.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V27._json_bytes(value, canonical=canonical)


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
        ("product-orchestration-v27", "product-orchestration-v28"),
        ("tetra.v1.roadmap.task-graph.v27", "tetra.v1.roadmap.task-graph.v28"),
        ("tetra.v1.roadmap.task-io.v27", "tetra.v1.roadmap.task-io.v28"),
        ("tetra.v1.external-capabilities.v26", "tetra.v1.external-capabilities.v27"),
        ("tetra.v1.roadmap.evidence-contracts.v26", "tetra.v1.roadmap.evidence-contracts.v27"),
        ("tetra.v1.roadmap.proof-registry.v27", "tetra.v1.roadmap.proof-registry.v28"),
        ("tetra.v1.roadmap.proof-case-manifest.v27", "tetra.v1.roadmap.proof-case-manifest.v28"),
        ("tetra.v1.roadmap.coverage.v27", "tetra.v1.roadmap.coverage.v28"),
        ("tetra.v1.roadmap.local-output-contract-catalog.v26", "tetra.v1.roadmap.local-output-contract-catalog.v27"),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    node_ids = {row["node_id"] for row in nodes}
    if source not in node_ids:
        raise ValidationFailure("V28 invalidation source is absent")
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


def _build_generation(root: Path) -> dict[str, Any]:
    generation = _replace(copy.deepcopy(_V27.load_generation(root)))
    generation["generation"] = "product-orchestration-v28"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v28",
        "generation": "product-orchestration-v28",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v28",
        "generation": "product-orchestration-v28",
    })
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v27"
    generation["evidence"]["schema"] = "tetra.v1.roadmap.evidence-contracts.v27"
    generation["proof_modules"]["schema"] = "tetra.v1.roadmap.proof-registry.v28"
    generation["proof_cases"]["schema"] = "tetra.v1.roadmap.proof-case-manifest.v28"
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v28",
        "generation": "product-orchestration-v28",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v27",
        "generation": "product-orchestration-v28",
    })
    _V27._repair_domain_fixture_baselines(generation)
    _V27._V26._V25._V24._V23._V22._V21._recompute_proof_closure(generation)
    _V27._close_dispatch_proof_hashes(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    source = "WK-EXE-01#implementation"
    invalidated = _descendants(nodes, edges, order, source)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v30",
        "generation": "product-orchestration-v28",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "WK_EXE_01_STALE_REPLAY_REPAIR_V1",
            "owner_task_id": "WK-EXE-01",
            "source_phase_id": source,
            "next_ready_phase_id": source,
            "reason": "WK_EXE_01_RETAINED_ENVELOPE_REPLAY_DIGEST_MISMATCH",
            "observed_failure_code": "TASK_INPUT_DIGEST_MISMATCH",
            "stale_evidence_source_commit": "4611e6928e7a23a894d105b24ac9acc520bc51eb",
            "mismatched_output_locators": [
                "tools/internal/v1roadmapexec/canonical",
                "tools/internal/v1roadmapexec/model",
            ],
            "prior_bootstrap_trust_reusable": False,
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
    if hashlib.sha256((root / V27_POINTER).read_bytes()).hexdigest() != V27_POINTER_SHA256:
        raise ValidationFailure("immutable Product V27 predecessor drift")
    _V27.validate_generation(root, _V27.load_generation(root))
    if generation.get("generation") != "product-orchestration-v28":
        raise ValidationFailure("V28 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v28",
        "task_io": "tetra.v1.roadmap.task-io.v28",
        "capabilities": "tetra.v1.external-capabilities.v27",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v27",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v28",
        "proof_cases": "tetra.v1.roadmap.proof-case-manifest.v28",
        "coverage": "tetra.v1.roadmap.coverage.v28",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v27",
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V28 {key} schema mismatch")
    mismatches = _V27._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V28 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [path for path in _V27.OUTPUT_ORDER[:-1] if path in encoded]
    if stale:
        raise ValidationFailure("stale V27 authority locator remains: " + ", ".join(stale))

    proof_rows = {
        row["task_id"]: row for row in generation["proof_modules"]["proof_contracts"]
    }
    case_rows = {
        row["task_id"]: row for row in generation["proof_cases"]["task_case_manifests"]
    }
    for task in generation["task_io"]["tasks"]:
        task_id = task["task_id"]
        commands = [row for row in task["commands"] if row["class"] == "mutation_runner"]
        if len(commands) != 1:
            raise ValidationFailure(f"{task_id} mutation runner is absent or duplicated")
        command = commands[0]
        if command["argv"] != _replace(_V27._mutation_argv(task_id)):
            raise ValidationFailure(f"{task_id} active-manifest command binding is stale")
        paths = {row["locator"] for row in task["paths"]}
        if ACTIVE_POINTER not in paths or _V27.ACTIVE_POINTER in paths:
            raise ValidationFailure(f"{task_id} active-manifest path binding is stale")
        required = {*_V27.EXECUTOR_PATHS, ACTIVE_POINTER, OUTPUT_ORDER[2]}
        family = next(
            row for row in proof_rows[task_id]["universal_case_families"]
            if row["family_id"] == "U02-INPUT"
        )
        if not required.issubset(family["selector_ids"]):
            raise ValidationFailure(f"{task_id} U02 authority closure is stale")
        manifest = case_rows[task_id]
        if manifest["execution_phase"] != "evidence":
            raise ValidationFailure(f"{task_id} proof execution phase is stale")

    graph_rows = {
        row.get("id", row.get("task_id")): row
        for row in [
            *generation["task_graph"]["bootstrap_tasks"],
            *generation["task_graph"]["tasks"],
        ]
    }
    for task_id, proof in proof_rows.items():
        baseline = hashlib.sha256(_json_bytes(graph_rows[task_id], canonical=True)).hexdigest()
        for case in proof["domain_failure_cases"]:
            fixture = case["fixture_binding"]
            if fixture["kind"] == "STATIC_GRAPH_FIXTURE" and fixture["baseline_sha256"] != baseline:
                raise ValidationFailure(f"{task_id} domain fixture baseline is stale")

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    source = "WK-EXE-01#implementation"
    descendants = _descendants(nodes, edges, order, source)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation["phase_nodes"] != nodes
        or invalidation["phase_edges"] != edges
        or invalidation["phase_topological_order"] != order
        or invalidation["phase_cycle_count"] != 0
        or successor.get("owner_task_id") != "WK-EXE-01"
        or successor.get("source_phase_id") != source
        or successor.get("next_ready_phase_id") != source
        or successor.get("observed_failure_code") != "TASK_INPUT_DIGEST_MISMATCH"
        or successor.get("mismatched_output_locators") != [
            "tools/internal/v1roadmapexec/canonical",
            "tools/internal/v1roadmapexec/model",
        ]
        or successor.get("prior_bootstrap_trust_reusable") is not False
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V28 successor invalidation closure mismatch")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": ["WK-EXE-01#implementation"],
        "waiting_external_capabilities": [
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _DIGESTS.CAPABILITY_V2,
        ],
        "proof_ref_mismatch_count": len(_V27._proof_ref_mismatches(generation)),
        "authority_repair_owner_task_id": "WK-EXE-01",
        "prior_bootstrap_trust_reusable": False,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V28 bootstrap-replay projection\n\n"
        "V28 preserves immutable V27 and records the failed WK-EXE-03 replay "
        "of retained WK-EXE-01 evidence. The canonical and model output trees "
        "differ from that envelope, so WK-EXE-01 and its exact descendant "
        "closure are invalidated.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v29",
        "generation": "product-orchestration-v28",
        "active_pointer": ACTIVE_POINTER,
        "entries": [{
            "path": path,
            "kind": "FILE",
            "authority_class": (
                "GENERATION_POINTER" if path == ACTIVE_POINTER else "CONTENT_AUTHORITY"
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
        "schema": "tetra.v1.roadmap.output-content-registry.v27",
        "generation": "product-orchestration-v28",
        "rows": output_rows,
        "row_count": len(output_rows),
    })
    values[OUTPUT_ORDER[12]] = _appendix().encode("utf-8")
    source_rows = [{
        "path": path,
        "bytes_u64": str((root / path).stat().st_size),
        "sha256": hashlib.sha256((root / path).read_bytes()).hexdigest(),
    } for path in SOURCE_PATHS]
    closure_paths = [*OUTPUT_ORDER[:11], OUTPUT_ORDER[12]]
    closure_members = [{
        "path": path,
        "bytes_u64": str(len(values[path])),
        "sha256": hashlib.sha256(values[path]).hexdigest(),
    } for path in closure_paths]
    values[OUTPUT_ORDER[11]] = _json_bytes({
        "schema": "tetra.v1.roadmap.generation-closure.v26",
        "generation": "product-orchestration-v28",
        "members": closure_members,
        "member_count": len(closure_members),
        "source_rows": source_rows,
        "source_row_count": len(source_rows),
    })
    content_rows = [{
        "path": path,
        "bytes_u64": str(len(values[path])),
        "sha256": hashlib.sha256(values[path]).hexdigest(),
    } for path in OUTPUT_ORDER[:-1]]
    generation_digest = hashlib.sha256(
        b"tetra-product-orchestration-v28\0"
        + b"".join(bytes.fromhex(row["sha256"]) for row in [*content_rows, *source_rows])
    ).hexdigest()
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "WK-EXE-01",
        "authority_repair_ready_phase_id": "WK-EXE-01#implementation",
        "prior_bootstrap_trust_reusable": False,
        "prior_product_evidence_reusable": False,
    })
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v31",
        "manifest_version": 28,
        "generation": "product-orchestration-v28",
        "active": True,
        "predecessor": {
            "path": V27_POINTER,
            "sha256": V27_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V28 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V28 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V28 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V28 active manifest is not canonical JSON")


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
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale:
            raise ValidationFailure("authoritative V28 successor differs: " + ", ".join(stale))
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V28 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v28-stage-", dir=root))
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
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale:
            raise ValidationFailure("published V28 member differs: " + ", ".join(stale))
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
        description="Product Orchestration V28 bootstrap-replay renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, TypeError, ValueError) as error:
        print(f"product-orchestration-v28: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
