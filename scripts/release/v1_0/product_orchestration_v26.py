#!/usr/bin/env python3
"""Publish Product Orchestration V26 with executable product-mutation bindings."""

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
    """The V26 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V25_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v25.py"
V25_POINTER = "docs/contracts/release/v1-authority-manifest.v25.json"
V25_POINTER_SHA256 = (
    "d1d3451ab91584dfb00f85c758ff6f2e3692f612a76f934ed7c6e95ebacfb658"
)


def _load_v25_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v25", V25_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V25 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V25 = _load_v25_module()
_PHASE_PROJECTION = _V25._PHASE_PROJECTION

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v26.json",
    "docs/contracts/release/v1-roadmap-task-io.v26.json",
    "docs/contracts/release/v1-external-capabilities.v25.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v25.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v26.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v26.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v26.json",
    "docs/contracts/release/v1-roadmap-coverage.v26.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v25.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v25.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v25.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v24.json",
    "docs/plans/2026-07-30-tetra-v1-product-orchestration-v26-dependency-dag.md",
    "docs/contracts/release/v1-authority-manifest.v26.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V25_POINTER,
    "scripts/release/v1_0/product_orchestration_v25.py",
    "scripts/release/v1_0/validate-v1-roadmap-v25.py",
    "scripts/release/v1_0/product_orchestration_v26.py",
    "scripts/release/v1_0/validate-v1-roadmap-v26.py",
    "tools/scriptstest/release_v10/product_orchestration_v26_mutation_binding_test.py",
    "docs/plans/2026-07-20-tetra-v1-single-agent-implementation-prompt.md",
)
JOURNAL = ".product-orchestration-v26-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V25.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V25._json_bytes(value, canonical=canonical)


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
        value.replace("product-orchestration-v25", "product-orchestration-v26")
        .replace("tetra.v1.roadmap.task-graph.v25", "tetra.v1.roadmap.task-graph.v26")
        .replace("tetra.v1.roadmap.task-io.v25", "tetra.v1.roadmap.task-io.v26")
        .replace(
            "tetra.v1.external-capabilities.v24",
            "tetra.v1.external-capabilities.v25",
        )
        .replace(
            "tetra.v1.roadmap.evidence-contracts.v24",
            "tetra.v1.roadmap.evidence-contracts.v25",
        )
        .replace(
            "tetra.v1.roadmap.proof-registry.v25",
            "tetra.v1.roadmap.proof-registry.v26",
        )
        .replace(
            "tetra.v1.roadmap.proof-case-manifest.v25",
            "tetra.v1.roadmap.proof-case-manifest.v26",
        )
        .replace("tetra.v1.roadmap.coverage.v25", "tetra.v1.roadmap.coverage.v26")
        .replace(
            "tetra.v1.roadmap.local-output-contract-catalog.v24",
            "tetra.v1.roadmap.local-output-contract-catalog.v25",
        )
    )


def _task(container: dict[str, Any], key: str, task_id: str) -> dict[str, Any]:
    return next(row for row in container[key] if row.get("id") == task_id)


def _contract(
    container: dict[str, Any], key: str, task_id: str
) -> dict[str, Any]:
    return next(row for row in container[key] if row["task_id"] == task_id)


def _repair_mutation_bindings(generation: dict[str, Any]) -> None:
    proof_path = OUTPUT_ORDER[4]
    for task in generation["task_io"]["tasks"]:
        task_id = task["task_id"]
        commands = [
            row for row in task["commands"]
            if row["class"] == "mutation_runner"
        ]
        if len(commands) != 1:
            raise ValidationFailure(
                f"{task_id} mutation runner is absent or duplicated"
            )
        command = commands[0]
        if (
            command["id"] != task_id + ".mutation_runner.0"
            or "--proof-registry" in command["argv"]
            or command["argv"].count("--evidence-contracts") != 1
        ):
            raise ValidationFailure(
                f"{task_id} V25 mutation runner shape is unexpected"
            )
        insert_at = command["argv"].index("--evidence-contracts")
        command["argv"][insert_at:insert_at] = [
            "--proof-registry", proof_path,
        ]


def _close_dispatch_proof_hashes(generation: dict[str, Any]) -> None:
    proofs = {
        row["task_id"]: row["proof_contract_sha256"]
        for row in generation["proof_modules"]["proof_contracts"]
    }
    for evidence in generation["evidence"]["contracts"]:
        task_id = evidence["task_id"]
        proof_sha = evidence["proof_contract_ref"]["proof_contract_sha256"]
        if proof_sha != proofs[task_id]:
            raise ValidationFailure(f"{task_id} proof reference did not close")
        evidence["validator_dispatch"]["pass_predicate"][
            "proof_contract_sha256"
        ] = proof_sha


def _build_generation(root: Path) -> dict[str, Any]:
    generation = _replace(copy.deepcopy(_V25.load_generation(root)))
    generation["generation"] = "product-orchestration-v26"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v26",
        "generation": "product-orchestration-v26",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v26",
        "generation": "product-orchestration-v26",
    })
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v25"
    generation["evidence"]["schema"] = (
        "tetra.v1.roadmap.evidence-contracts.v25"
    )
    generation["proof_modules"]["schema"] = (
        "tetra.v1.roadmap.proof-registry.v26"
    )
    generation["proof_cases"]["schema"] = (
        "tetra.v1.roadmap.proof-case-manifest.v26"
    )
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v26",
        "generation": "product-orchestration-v26",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v25",
        "generation": "product-orchestration-v26",
    })
    _repair_mutation_bindings(generation)
    _V25._V24._V23._V22._V21._recompute_proof_closure(generation)
    _close_dispatch_proof_hashes(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v28",
        "generation": "product-orchestration-v26",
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
    return _V25._proof_ref_mismatches(generation)


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V25_POINTER).read_bytes()).hexdigest() != (
        V25_POINTER_SHA256
    ):
        raise ValidationFailure("immutable Product V25 predecessor drift")
    _V25.validate_generation(root, _V25.load_generation(root))
    if generation.get("generation") != "product-orchestration-v26":
        raise ValidationFailure("V26 generation identity mismatch")
    if generation["task_graph"].get("schema") != (
        "tetra.v1.roadmap.task-graph.v26"
    ):
        raise ValidationFailure("V26 task graph schema mismatch")
    if generation["task_io"].get("schema") != "tetra.v1.roadmap.task-io.v26":
        raise ValidationFailure("V26 task I/O schema mismatch")
    mismatches = _proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V26 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [path for path in _V25.OUTPUT_ORDER[:-1] if path in encoded]
    if stale:
        raise ValidationFailure(
            "stale V25 authority locator remains: " + ", ".join(stale)
        )

    proof_rows = {
        row["task_id"]: row
        for row in generation["proof_modules"]["proof_contracts"]
    }
    case_rows = {
        row["task_id"]: row
        for row in generation["proof_cases"]["task_case_manifests"]
    }
    if set(case_rows) != set(proof_rows):
        raise ValidationFailure("V26 proof-case task closure changed")
    for task in generation["task_io"]["tasks"]:
        task_id = task["task_id"]
        commands = [
            row for row in task["commands"]
            if row["class"] == "mutation_runner"
        ]
        if len(commands) != 1:
            raise ValidationFailure(
                f"{task_id} mutation runner is absent or duplicated"
            )
        command = commands[0]
        argv = command["argv"]
        if (
            command["id"] != task_id + ".mutation_runner.0"
            or argv.count("--proof-registry") != 1
            or argv[argv.index("--proof-registry") + 1] != OUTPUT_ORDER[4]
        ):
            raise ValidationFailure(
                f"{task_id} proof registry is not bound to mutation runner"
            )
    evidence_rows = {
        row["task_id"]: row for row in generation["evidence"]["contracts"]
    }
    if set(evidence_rows) != {
        row["task_id"] for row in generation["task_io"]["tasks"]
    }:
        raise ValidationFailure("V26 product evidence closure changed")
    for task_id, evidence in evidence_rows.items():
        proof_sha = proof_rows[task_id]["proof_contract_sha256"]
        if (
            evidence["proof_contract_ref"]["proof_contract_sha256"]
            != proof_sha
            or evidence["validator_dispatch"]["pass_predicate"][
                "proof_contract_sha256"
            ] != proof_sha
        ):
            raise ValidationFailure(
                f"{task_id} evidence dispatch proof hash mismatch"
            )
    for task_id, contract in proof_rows.items():
        manifest = case_rows[task_id]
        expected_runner = (
            f"RETROSPECTIVE:{task_id}:CORPUS-WK-EXE-05:ACCEPT-WK-EXE-06"
            if task_id.startswith("WK-EXE-")
            else f"IN-TASK:{task_id}"
        )
        case_ids = [row["case_id"] for row in manifest["cases"]]
        if (
            manifest["expanded_case_count"] != len(case_ids)
            or len(case_ids) != len(set(case_ids))
            or any(
                row["task_id"] != task_id
                or not row["case_id"].startswith(task_id + ".")
                or row["runner_binding_id"] != expected_runner
                for row in manifest["cases"]
            )
        ):
            raise ValidationFailure(f"{task_id} proof-case identity mismatch")
        case_digest = _V25._V24._V23._V22._V21._V20._V19._case_manifest_digest(manifest)
        projected = copy.deepcopy(contract)
        contract_digest = projected.pop("proof_contract_sha256")
        if (
            manifest["expanded_case_manifest_sha256"] != case_digest
            or contract["expanded_case_manifest_sha256"] != case_digest
            or contract_digest != _V25._V24._V23._V22._V21._V20._V19._task_digest(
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
        raise ValidationFailure("V26 invalidation projection mismatch")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": ["V1-004#implementation"],
        "waiting_external_capabilities": [
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _V25._V24._V23._V22._V21._V20._V19.CAPABILITY_V2,
        ],
        "proof_ref_mismatch_count": len(_proof_ref_mismatches(generation)),
        "a11_owned_output_count": len(
            _contract(generation["task_io"], "tasks", "V1-004")[
                "declared_output_locators"
            ]
        ),
        "stale_a11_schema_output_count": 0,
        "stale_native_receipts_reused": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V26 dependency projection\n\n"
        "V26 preserves the immutable Product V25 pointer, binds the full proof "
        "registry to every product mutation runner and closes each evidence "
        "dispatch hash over its current proof contract. The 146-task proof "
        "closure is recomputed; no product, capability or evidence receipt is "
        "synthesized.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v27",
        "generation": "product-orchestration-v26",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v25",
        "generation": "product-orchestration-v26",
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
        "schema": "tetra.v1.roadmap.generation-closure.v24",
        "generation": "product-orchestration-v26",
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
        b"tetra-product-orchestration-v26\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v29",
        "manifest_version": 26,
        "generation": "product-orchestration-v26",
        "active": True,
        "predecessor": {
            "path": V25_POINTER,
            "sha256": V25_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V26 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(
        OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True
    ):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V26 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V26 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V26 active manifest is not canonical JSON")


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
    generation_sha256 = json.loads(
        outputs[ACTIVE_POINTER]
    )["generation_sha256"]
    if not write:
        stale = [
            path
            for path, data in outputs.items()
            if not _matches_output(root / path, data)
        ]
        if stale:
            raise ValidationFailure(
                "authoritative V26 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {
            "mode": "check",
            "status": "current",
            "output_count": output_count,
        }

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V26 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(
        prefix=".product-orchestration-v26-stage-", dir=root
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
                "published V26 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V26 mutation-binding renderer"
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
        print(f"product-orchestration-v26: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
