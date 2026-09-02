#!/usr/bin/env python3
"""Publish V30 with the repaired V1-000B focused-command ABI."""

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
    """The V30 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V29_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v29.py"
V29_POINTER = "docs/contracts/release/v1-authority-manifest.v29.json"
V29_POINTER_SHA256 = (
    "89735b679f43c3ec4a098583a6de7ae94a9bab68b3ee1ff47afedb4962fd84f4"
)

BROKEN_V1_000B_ARGV = [
    "go",
    "test",
    "-buildvcs=false",
    "./tools/cmd/build-native-bootstrap-capsule/main.go",
    "./tools/cmd/validate-native-bootstrap-capsule/main.go",
    "-count=1",
]
FIXED_V1_000B_ARGV = [
    "go",
    "test",
    "-buildvcs=false",
    "./tools/cmd/build-native-bootstrap-capsule",
    "./tools/cmd/validate-native-bootstrap-capsule",
    "-count=1",
]


def _load_v29_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v29_for_v30", V29_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V29 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V29 = _load_v29_module()
_PHASE_PROJECTION = _V29._PHASE_PROJECTION
_DIGESTS = _V29._DIGESTS

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v30.json",
    "docs/contracts/release/v1-roadmap-task-io.v30.json",
    "docs/contracts/release/v1-external-capabilities.v29.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v29.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v30.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v30.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v30.json",
    "docs/contracts/release/v1-roadmap-coverage.v30.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v29.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v29.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v29.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v28.json",
    "docs/plans/2026-08-09-tetra-v1-product-orchestration-v30-v1-000b-command-abi.md",
    "docs/contracts/release/v1-authority-manifest.v30.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V29_POINTER,
    "scripts/release/v1_0/product_orchestration_v29.py",
    "scripts/release/v1_0/validate-v1-roadmap-v29.py",
    "tools/scriptstest/release_v10/product_orchestration_v29_wk06_authority_test.py",
    "scripts/release/v1_0/product_orchestration_v30.py",
    "scripts/release/v1_0/validate-v1-roadmap-v30.py",
    "tools/scriptstest/release_v10/product_orchestration_v30_v1_000b_command_authority_test.py",
    "tools/cmd/build-native-bootstrap-capsule/main.go",
    "tools/cmd/validate-native-bootstrap-capsule/main.go",
)
JOURNAL = ".product-orchestration-v30-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V29.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V29._json_bytes(value, canonical=canonical)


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
        ("product-orchestration-v29", "product-orchestration-v30"),
        ("tetra.v1.roadmap.task-graph.v29", "tetra.v1.roadmap.task-graph.v30"),
        ("tetra.v1.roadmap.task-io.v29", "tetra.v1.roadmap.task-io.v30"),
        ("tetra.v1.external-capabilities.v28", "tetra.v1.external-capabilities.v29"),
        (
            "tetra.v1.roadmap.evidence-contracts.v28",
            "tetra.v1.roadmap.evidence-contracts.v29",
        ),
        ("tetra.v1.roadmap.proof-registry.v29", "tetra.v1.roadmap.proof-registry.v30"),
        (
            "tetra.v1.roadmap.proof-case-manifest.v29",
            "tetra.v1.roadmap.proof-case-manifest.v30",
        ),
        ("tetra.v1.invalidation-graph.v31", "tetra.v1.invalidation-graph.v32"),
        ("tetra.v1.roadmap.coverage.v29", "tetra.v1.roadmap.coverage.v30"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v28",
            "tetra.v1.roadmap.local-output-contract-catalog.v29",
        ),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _graph_task(graph: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in graph["tasks"] if row["id"] == task_id)


def _repair_v1_000b_command(generation: dict[str, Any]) -> None:
    task = _task(generation["task_io"], "V1-000B")
    command = next(row for row in task["commands"] if row["id"] == "V1-000B.tdd.0")
    if command["argv"] != BROKEN_V1_000B_ARGV:
        raise ValidationFailure("V29 V1-000B command no longer reproduces the ABI defect")
    command["argv"] = list(FIXED_V1_000B_ARGV)

    graph_task = _graph_task(generation["task_graph"], "V1-000B")
    focused = graph_task["authored_task_detail"]["focused"]
    broken = " ".join(BROKEN_V1_000B_ARGV)
    if focused[0] != broken:
        raise ValidationFailure("V29 V1-000B authored focused command drift")
    focused[0] = " ".join(FIXED_V1_000B_ARGV)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    node_ids = {row["node_id"] for row in nodes}
    if source not in node_ids:
        raise ValidationFailure("V30 invalidation source is absent")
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
    generation = _replace(copy.deepcopy(_V29.load_generation(root)))
    generation["generation"] = "product-orchestration-v30"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v30",
        "generation": "product-orchestration-v30",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v30",
        "generation": "product-orchestration-v30",
    })
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v29"
    generation["evidence"]["schema"] = "tetra.v1.roadmap.evidence-contracts.v29"
    generation["proof_modules"]["schema"] = "tetra.v1.roadmap.proof-registry.v30"
    generation["proof_cases"]["schema"] = "tetra.v1.roadmap.proof-case-manifest.v30"
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v30",
        "generation": "product-orchestration-v30",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v29",
        "generation": "product-orchestration-v30",
    })
    _repair_v1_000b_command(generation)
    _V29._V28._V27._repair_domain_fixture_baselines(generation)
    _V29._V28._V27._V26._V25._V24._V23._V22._V21._recompute_proof_closure(
        generation
    )
    _V29._V28._V27._close_dispatch_proof_hashes(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    source = "V1-000B#implementation"
    invalidated = _descendants(nodes, edges, order, source)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v32",
        "generation": "product-orchestration-v30",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "V1_000B_GO_TEST_PACKAGE_ABI_AUTHORITY_REPAIR_V1",
            "owner_task_id": "V1-000B",
            "source_phase_id": source,
            "next_ready_phase_id": source,
            "reason": "V1_000B_FOCUSED_COMMAND_RUNNER_ABI_MISMATCH",
            "observed_failure_code": "GO_TEST_NAMED_FILES_CROSS_DIRECTORY",
            "mismatched_task_id": "V1-000B",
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


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V29_POINTER).read_bytes()).hexdigest() != V29_POINTER_SHA256:
        raise ValidationFailure("immutable Product V29 predecessor drift")
    _V29.validate_generation(root, _V29.load_generation(root))
    if generation.get("generation") != "product-orchestration-v30":
        raise ValidationFailure("V30 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v30",
        "task_io": "tetra.v1.roadmap.task-io.v30",
        "capabilities": "tetra.v1.external-capabilities.v29",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v29",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v30",
        "proof_cases": "tetra.v1.roadmap.proof-case-manifest.v30",
        "coverage": "tetra.v1.roadmap.coverage.v30",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v29",
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V30 {key} schema mismatch")

    mismatches = _V29._V28._V27._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V30 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [path for path in _V29.OUTPUT_ORDER[:-1] if path in encoded]
    if stale:
        raise ValidationFailure("stale V29 authority locator remains: " + ", ".join(stale))

    for task in generation["task_io"]["tasks"]:
        command = next(row for row in task["commands"] if row["class"] == "mutation_runner")
        if command["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(f"{task['task_id']} active authority binding is stale")

    task = _task(generation["task_io"], "V1-000B")
    command = next(row for row in task["commands"] if row["id"] == "V1-000B.tdd.0")
    if command["argv"] != FIXED_V1_000B_ARGV:
        raise ValidationFailure("V1-000B focused command ABI remains invalid")
    graph_task = _graph_task(generation["task_graph"], "V1-000B")
    if graph_task["authored_task_detail"]["focused"][0] != " ".join(
        FIXED_V1_000B_ARGV
    ):
        raise ValidationFailure("V1-000B authored focused command remains invalid")

    graph_rows = {row["id"]: row for row in generation["task_graph"]["tasks"]}
    proofs = {
        row["task_id"]: row for row in generation["proof_modules"]["proof_contracts"]
    }
    for task_id, task_proof in proofs.items():
        graph_row = graph_rows.get(task_id)
        if graph_row is None:
            graph_row = next(
                row for row in generation["task_graph"]["bootstrap_tasks"]
                if row["id"] == task_id
            )
        baseline = hashlib.sha256(
            _json_bytes(graph_row, canonical=True)
        ).hexdigest()
        for case in task_proof["domain_failure_cases"]:
            fixture = case["fixture_binding"]
            if (
                fixture["kind"] == "STATIC_GRAPH_FIXTURE"
                and fixture["baseline_sha256"] != baseline
            ):
                raise ValidationFailure(f"{task_id} domain fixture baseline is stale")

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    source = "V1-000B#implementation"
    descendants = _descendants(nodes, edges, order, source)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation["phase_nodes"] != nodes
        or invalidation["phase_edges"] != edges
        or invalidation["phase_topological_order"] != order
        or invalidation["phase_cycle_count"] != 0
        or successor.get("owner_task_id") != "V1-000B"
        or successor.get("source_phase_id") != source
        or successor.get("next_ready_phase_id") != source
        or successor.get("observed_failure_code")
        != "GO_TEST_NAMED_FILES_CROSS_DIRECTORY"
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V30 successor invalidation closure mismatch")
    if (
        "V1-000A#implementation" in descendants
        or "V1-000H#implementation" in descendants
    ):
        raise ValidationFailure("V30 invalidates valid product predecessors")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": ["V1-000B#implementation"],
        "waiting_external_capabilities": [
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _DIGESTS.CAPABILITY_V2,
        ],
        "proof_ref_mismatch_count": len(
            _V29._V28._V27._proof_ref_mismatches(generation)
        ),
        "authority_repair_owner_task_id": "V1-000B",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V30 V1-000B command ABI repair\n\n"
        "V30 preserves immutable V29 and the acquire-validated bootstrap trust "
        "boundary. V29 passed two named Go files from different directories to "
        "one `go test` invocation, which the Go runner rejects before compiling "
        "the owned code. V30 replaces only that command with the two canonical "
        "package paths, recomputes every dependent authority digest, and "
        "invalidates the exact descendant closure from "
        "`V1-000B#implementation`. V1-000A and V1-000H implementation receipts "
        "remain valid; no product evidence is reused.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v31",
        "generation": "product-orchestration-v30",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v29",
        "generation": "product-orchestration-v30",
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
        "schema": "tetra.v1.roadmap.generation-closure.v28",
        "generation": "product-orchestration-v30",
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
        b"tetra-product-orchestration-v30\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "V1-000B",
        "authority_repair_ready_phase_id": "V1-000B#implementation",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_evidence_reusable": False,
    })
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v33",
        "manifest_version": 30,
        "generation": "product-orchestration-v30",
        "active": True,
        "predecessor": {
            "path": V29_POINTER,
            "sha256": V29_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V30 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V30 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V30 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V30 active manifest is not canonical JSON")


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
                "authoritative V30 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V30 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v30-stage-", dir=root))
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
            raise ValidationFailure("published V30 member differs: " + ", ".join(stale))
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
        description="Product Orchestration V30 V1-000B command-ABI renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, TypeError, ValueError) as error:
        print(f"product-orchestration-v30: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
