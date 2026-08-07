#!/usr/bin/env python3
"""Publish Product Orchestration V23 with pinned actionlint binding."""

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
    """The V23 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V22_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v22.py"
V22_POINTER = "docs/contracts/release/v1-authority-manifest.v22.json"
V22_POINTER_SHA256 = (
    "672b641a4648f2f903f126f0718027139be34fb74c39330c0181b2be6031a322"
)
ACTIONLINT_BINDING = "TETRA_ACTIONLINT"


def _load_v22_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v22", V22_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V22 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V22 = _load_v22_module()
_PHASE_PROJECTION = _V22._PHASE_PROJECTION

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v23.json",
    "docs/contracts/release/v1-roadmap-task-io.v23.json",
    "docs/contracts/release/v1-external-capabilities.v22.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v22.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v23.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v23.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v23.json",
    "docs/contracts/release/v1-roadmap-coverage.v23.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v22.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v22.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v22.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v21.json",
    "docs/plans/2026-07-30-tetra-v1-product-orchestration-v23-dependency-dag.md",
    "docs/contracts/release/v1-authority-manifest.v23.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V22_POINTER,
    "scripts/release/v1_0/product_orchestration_v22.py",
    "scripts/release/v1_0/validate-v1-roadmap-v22.py",
    "scripts/release/v1_0/product_orchestration_v23.py",
    "scripts/release/v1_0/validate-v1-roadmap-v23.py",
    "tools/scriptstest/release_v10/product_orchestration_v23_actionlint_binding_test.py",
    "docs/plans/2026-07-20-tetra-v1-single-agent-implementation-prompt.md",
)
JOURNAL = ".product-orchestration-v23-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V22.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V22._json_bytes(value, canonical=canonical)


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
    return (
        value.replace("product-orchestration-v22", "product-orchestration-v23")
        .replace("tetra.v1.roadmap.task-graph.v22", "tetra.v1.roadmap.task-graph.v23")
        .replace("tetra.v1.roadmap.task-io.v22", "tetra.v1.roadmap.task-io.v23")
        .replace(
            "tetra.v1.external-capabilities.v21",
            "tetra.v1.external-capabilities.v22",
        )
        .replace(
            "tetra.v1.roadmap.evidence-contracts.v21",
            "tetra.v1.roadmap.evidence-contracts.v22",
        )
        .replace(
            "tetra.v1.roadmap.proof-registry.v22",
            "tetra.v1.roadmap.proof-registry.v23",
        )
        .replace(
            "tetra.v1.roadmap.proof-case-manifest.v22",
            "tetra.v1.roadmap.proof-case-manifest.v23",
        )
        .replace("tetra.v1.roadmap.coverage.v22", "tetra.v1.roadmap.coverage.v23")
        .replace(
            "tetra.v1.roadmap.local-output-contract-catalog.v21",
            "tetra.v1.roadmap.local-output-contract-catalog.v22",
        )
    )


def _v1_003_io(generation: dict[str, Any]) -> dict[str, Any]:
    return next(
        row for row in generation["task_io"]["tasks"]
        if row["task_id"] == "V1-003"
    )


def _repair_actionlint_binding(generation: dict[str, Any]) -> None:
    bindings = generation["task_io"]["environment_bindings"]
    if ACTIONLINT_BINDING in bindings:
        raise ValidationFailure("V22 already binds actionlint explicitly")
    bindings[ACTIONLINT_BINDING] = {
        "type": "absolute-path",
        "source": "typed-task-parameter",
        "required": True,
        "empty_allowed": False,
    }
    command = next(
        row for row in _v1_003_io(generation)["commands"]
        if row["id"] == "V1-003.tdd.1"
    )
    if (
        command["argv"] != ["actionlint"]
        or command["execution_phase"] != "implementation"
        or command["environment_refs"]
    ):
        raise ValidationFailure("unexpected V22 actionlint command")
    command["argv"] = ["${TETRA_ACTIONLINT}"]
    command["environment_refs"] = [ACTIONLINT_BINDING]
    command["execution_phase"] = "evidence"


def _build_generation(root: Path) -> dict[str, Any]:
    generation = _replace(copy.deepcopy(_V22.load_generation(root)))
    generation["generation"] = "product-orchestration-v23"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v23",
        "generation": "product-orchestration-v23",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v23",
        "generation": "product-orchestration-v23",
    })
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v22"
    generation["evidence"]["schema"] = (
        "tetra.v1.roadmap.evidence-contracts.v22"
    )
    generation["proof_modules"]["schema"] = (
        "tetra.v1.roadmap.proof-registry.v23"
    )
    generation["proof_cases"]["schema"] = (
        "tetra.v1.roadmap.proof-case-manifest.v23"
    )
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v23",
        "generation": "product-orchestration-v23",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v22",
        "generation": "product-orchestration-v23",
    })
    _repair_actionlint_binding(generation)
    _V22._V21._recompute_proof_closure(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v25",
        "generation": "product-orchestration-v23",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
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


def _proof_ref_mismatches(generation: dict[str, Any]) -> list[str]:
    return _V22._proof_ref_mismatches(generation)


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V22_POINTER).read_bytes()).hexdigest() != (
        V22_POINTER_SHA256
    ):
        raise ValidationFailure("immutable Product V22 predecessor drift")
    _V22.validate_generation(root, _V22.load_generation(root))
    if generation.get("generation") != "product-orchestration-v23":
        raise ValidationFailure("V23 generation identity mismatch")
    if generation["task_graph"].get("schema") != (
        "tetra.v1.roadmap.task-graph.v23"
    ):
        raise ValidationFailure("V23 task graph schema mismatch")
    if generation["task_io"].get("schema") != "tetra.v1.roadmap.task-io.v23":
        raise ValidationFailure("V23 task I/O schema mismatch")
    mismatches = _proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V23 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [path for path in _V22.OUTPUT_ORDER[:-1] if path in encoded]
    if stale:
        raise ValidationFailure(
            "stale V22 authority locator remains: " + ", ".join(stale)
        )

    task_io = generation["task_io"]
    binding = task_io["environment_bindings"].get(ACTIONLINT_BINDING)
    if binding != {
        "type": "absolute-path",
        "source": "typed-task-parameter",
        "required": True,
        "empty_allowed": False,
    }:
        raise ValidationFailure("V1-003 actionlint binding mismatch")
    row = _v1_003_io(generation)
    command = next(
        item for item in row["commands"] if item["id"] == "V1-003.tdd.1"
    )
    if (
        command["argv"] != ["${TETRA_ACTIONLINT}"]
        or command["environment_refs"] != [ACTIONLINT_BINDING]
        or command["execution_phase"] != "evidence"
        or command["required_capability_ids"]
    ):
        raise ValidationFailure("V1-003 actionlint execution contract mismatch")
    if any(
        item["argv"] in (["actionlint"], ["${TETRA_ACTIONLINT}"])
        for item in row["commands"]
        if item["execution_phase"] == "implementation"
    ):
        raise ValidationFailure("ambient actionlint remains in implementation")
    lock_path = next(
        path for path in row["paths"]
        if path["locator"] == "docs/release/v1_0/toolchain-lock.v2.json"
    )
    if (
        lock_path["availability_phase"] != "evidence"
        or lock_path["consumption_phase"] != "evidence"
        or lock_path["producer"] != "V1-000"
    ):
        raise ValidationFailure("V1-003 toolchain lock phase mismatch")

    proof_rows = {
        item["task_id"]: item
        for item in generation["proof_modules"]["proof_contracts"]
    }
    case_rows = {
        item["task_id"]: item
        for item in generation["proof_cases"]["task_case_manifests"]
    }
    for task_id, contract in proof_rows.items():
        manifest = case_rows[task_id]
        case_digest = _V22._V21._V20._V19._case_manifest_digest(manifest)
        projected = copy.deepcopy(contract)
        contract_digest = projected.pop("proof_contract_sha256")
        if (
            manifest["expanded_case_manifest_sha256"] != case_digest
            or contract["expanded_case_manifest_sha256"] != case_digest
            or contract_digest != _V22._V21._V20._V19._task_digest(
                b"tetra.v1.roadmap.task-proof-contract.v1\0",
                task_id,
                projected,
            )
        ):
            raise ValidationFailure(f"{task_id} proof closure mismatch")
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidation = generation["invalidation"]
    if (
        invalidation["phase_nodes"] != nodes
        or invalidation["phase_edges"] != edges
        or invalidation["phase_topological_order"] != order
        or invalidation["phase_cycle_count"] != 0
    ):
        raise ValidationFailure("V23 invalidation projection mismatch")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": ["V1-003#implementation"],
        "waiting_external_capabilities": [
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _V22._V21._V20._V19.CAPABILITY_V2,
        ],
        "proof_ref_mismatch_count": len(_proof_ref_mismatches(generation)),
        "profile_validator_output_count": _v1_003_io(generation)[
            "declared_output_locators"
        ].count(_V22.PROFILE_VALIDATOR),
        "actionlint_binding_count": int(
            ACTIONLINT_BINDING
            in generation["task_io"]["environment_bindings"]
        ),
        "stale_native_receipts_reused": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V23 dependency projection\n\n"
        "V23 preserves the immutable Product V22 pointer and removes the "
        "ambient-PATH actionlint dependency from V1-003 implementation. The "
        "actionlint gate now executes only in evidence, through the required "
        "absolute-path `TETRA_ACTIONLINT` typed parameter and the V1-000-owned "
        "evidence-phase toolchain lock. The 146-task proof closure is "
        "recomputed; no toolchain lock or evidence receipt is synthesized.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v24",
        "generation": "product-orchestration-v23",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v22",
        "generation": "product-orchestration-v23",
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
        "schema": "tetra.v1.roadmap.generation-closure.v21",
        "generation": "product-orchestration-v23",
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
        b"tetra-product-orchestration-v23\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v26",
        "manifest_version": 23,
        "generation": "product-orchestration-v23",
        "active": True,
        "predecessor": {
            "path": V22_POINTER,
            "sha256": V22_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V23 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(
        OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True
    ):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V23 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V23 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V23 active manifest is not canonical JSON")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    if not write:
        stale = [
            path
            for path, data in outputs.items()
            if not (root / path).is_file() or (root / path).read_bytes() != data
        ]
        if stale:
            raise ValidationFailure(
                "authoritative V23 successor differs: " + ", ".join(stale)
            )
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {
            "mode": "check",
            "status": "current",
            "output_count": len(outputs),
        }

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V23 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(
        prefix=".product-orchestration-v23-stage-", dir=root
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
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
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
        description="Product Orchestration V23 actionlint-binding renderer"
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
        print(f"product-orchestration-v23: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
