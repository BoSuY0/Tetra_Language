#!/usr/bin/env python3
"""Publish Product Orchestration V25 with task-bound proof-case identities."""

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
    """The V25 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V24_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v24.py"
V24_POINTER = "docs/contracts/release/v1-authority-manifest.v24.json"
V24_POINTER_SHA256 = (
    "98b2f91e71fb4ef759c96c8abc70a5e57bad1965df6371e584c131eaef56b701"
)


def _load_v24_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v24", V24_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V24 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V24 = _load_v24_module()
_PHASE_PROJECTION = _V24._PHASE_PROJECTION

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v25.json",
    "docs/contracts/release/v1-roadmap-task-io.v25.json",
    "docs/contracts/release/v1-external-capabilities.v24.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v24.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v25.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v25.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v25.json",
    "docs/contracts/release/v1-roadmap-coverage.v25.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v24.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v24.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v24.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v23.json",
    "docs/plans/2026-07-30-tetra-v1-product-orchestration-v25-dependency-dag.md",
    "docs/contracts/release/v1-authority-manifest.v25.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V24_POINTER,
    "scripts/release/v1_0/product_orchestration_v24.py",
    "scripts/release/v1_0/validate-v1-roadmap-v24.py",
    "scripts/release/v1_0/product_orchestration_v25.py",
    "scripts/release/v1_0/validate-v1-roadmap-v25.py",
    "tools/scriptstest/release_v10/product_orchestration_v25_proof_case_identity_test.py",
    "docs/plans/2026-07-20-tetra-v1-single-agent-implementation-prompt.md",
)
JOURNAL = ".product-orchestration-v25-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V24.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V24._json_bytes(value, canonical=canonical)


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
        value.replace("product-orchestration-v24", "product-orchestration-v25")
        .replace("tetra.v1.roadmap.task-graph.v24", "tetra.v1.roadmap.task-graph.v25")
        .replace("tetra.v1.roadmap.task-io.v24", "tetra.v1.roadmap.task-io.v25")
        .replace(
            "tetra.v1.external-capabilities.v23",
            "tetra.v1.external-capabilities.v24",
        )
        .replace(
            "tetra.v1.roadmap.evidence-contracts.v23",
            "tetra.v1.roadmap.evidence-contracts.v24",
        )
        .replace(
            "tetra.v1.roadmap.proof-registry.v24",
            "tetra.v1.roadmap.proof-registry.v25",
        )
        .replace(
            "tetra.v1.roadmap.proof-case-manifest.v24",
            "tetra.v1.roadmap.proof-case-manifest.v25",
        )
        .replace("tetra.v1.roadmap.coverage.v24", "tetra.v1.roadmap.coverage.v25")
        .replace(
            "tetra.v1.roadmap.local-output-contract-catalog.v23",
            "tetra.v1.roadmap.local-output-contract-catalog.v24",
        )
    )


def _task(container: dict[str, Any], key: str, task_id: str) -> dict[str, Any]:
    return next(row for row in container[key] if row.get("id") == task_id)


def _contract(
    container: dict[str, Any], key: str, task_id: str
) -> dict[str, Any]:
    return next(row for row in container[key] if row["task_id"] == task_id)


def _regenerate_u04_cases(
    task_id: str,
    proof: dict[str, Any],
    manifest: dict[str, Any],
    outputs: list[str],
) -> None:
    family = next(
        row for row in proof["universal_case_families"]
        if row["family_id"] == "U04-OUTPUT"
    )
    family["selector_ids"] = outputs
    family["expected_expanded_case_count"] = (
        len(outputs) * len(family["operator_bindings"])
    )
    old = [
        row for row in manifest["cases"]
        if row["source_id"] == "U04-OUTPUT"
    ]
    templates = {
        row["mutation_operator_id"]: row
        for row in old[:len(family["operator_bindings"])]
    }
    if set(templates) != {
        row["mutation_operator_id"] for row in family["operator_bindings"]
    }:
        raise ValidationFailure("V1-004 U04 operator templates are incomplete")
    retained = [
        row for row in manifest["cases"]
        if row["source_id"] != "U04-OUTPUT"
    ]
    expanded: list[dict[str, Any]] = []
    index = 0
    for selector in outputs:
        selector_sha = hashlib.sha256(selector.encode("utf-8")).hexdigest()
        for binding in family["operator_bindings"]:
            index += 1
            row = copy.deepcopy(templates[binding["mutation_operator_id"]])
            row.update({
                "case_id": (
                    f"{task_id}.U04-OUTPUT.{index:06d}.{selector_sha}"
                ),
                "task_id": task_id,
                "selector_id": selector,
                "selector_sha256": selector_sha,
                "mutation_operator_id": binding["mutation_operator_id"],
                "mutation_parameters": copy.deepcopy(
                    binding["mutation_parameters"]
                ),
                "fault_point_id": binding["fault_point_id"],
                "expected_exit_class": binding["expected_exit_class"],
                "expected_exit_code": binding["expected_exit_code"],
                "expected_diagnostic_code": binding[
                    "expected_diagnostic_code"
                ],
                "expected_verdict": binding["expected_verdict"],
                "rollback_profile_id": binding["rollback_profile_id"],
                "runner_binding_id": f"IN-TASK:{task_id}",
            })
            expanded.append(row)
    manifest["cases"] = sorted(
        [*retained, *expanded],
        key=lambda row: row["case_id"].encode("utf-8"),
    )
    for row in manifest["cases"]:
        row["evidence_output_locator_ids"] = list(outputs)


def _repair_proof_case_identity(generation: dict[str, Any]) -> None:
    task_id = "V1-004"
    proof = _contract(
        generation["proof_modules"], "proof_contracts", task_id
    )
    manifest = _contract(
        generation["proof_cases"], "task_case_manifests", task_id
    )
    task_io = _contract(generation["task_io"], "tasks", task_id)
    bad = [
        row for row in manifest["cases"]
        if not row["case_id"].startswith(task_id + ".")
    ]
    if len(bad) != 48 or any(
        not row["case_id"].startswith("V1-003.U04-OUTPUT.")
        or row["task_id"] != task_id
        for row in bad
    ):
        raise ValidationFailure("unexpected V24 proof-case identity defect")
    _regenerate_u04_cases(
        task_id, proof, manifest, task_io["declared_output_locators"]
    )


def _normalized_manifest(manifest: dict[str, Any]) -> dict[str, Any]:
    normalized = _replace(copy.deepcopy(manifest))
    normalized.pop("task_semantic_sha256", None)
    normalized.pop("expanded_case_manifest_sha256", None)
    for row in normalized["cases"]:
        if row["source_id"] == "U04-OUTPUT":
            row["case_id"] = row["case_id"].replace(
                manifest["task_id"] + ".", "<TASK>.", 1
            )
    return normalized


def _build_generation(root: Path) -> dict[str, Any]:
    generation = _replace(copy.deepcopy(_V24.load_generation(root)))
    generation["generation"] = "product-orchestration-v25"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v25",
        "generation": "product-orchestration-v25",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v25",
        "generation": "product-orchestration-v25",
    })
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v24"
    generation["evidence"]["schema"] = (
        "tetra.v1.roadmap.evidence-contracts.v24"
    )
    generation["proof_modules"]["schema"] = (
        "tetra.v1.roadmap.proof-registry.v25"
    )
    generation["proof_cases"]["schema"] = (
        "tetra.v1.roadmap.proof-case-manifest.v25"
    )
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v25",
        "generation": "product-orchestration-v25",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v24",
        "generation": "product-orchestration-v25",
    })
    _repair_proof_case_identity(generation)
    _V24._V23._V22._V21._recompute_proof_closure(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v27",
        "generation": "product-orchestration-v25",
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
    return _V24._proof_ref_mismatches(generation)


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V24_POINTER).read_bytes()).hexdigest() != (
        V24_POINTER_SHA256
    ):
        raise ValidationFailure("immutable Product V24 predecessor drift")
    _V24.validate_generation(root, _V24.load_generation(root))
    if generation.get("generation") != "product-orchestration-v25":
        raise ValidationFailure("V25 generation identity mismatch")
    if generation["task_graph"].get("schema") != (
        "tetra.v1.roadmap.task-graph.v25"
    ):
        raise ValidationFailure("V25 task graph schema mismatch")
    if generation["task_io"].get("schema") != "tetra.v1.roadmap.task-io.v25":
        raise ValidationFailure("V25 task I/O schema mismatch")
    mismatches = _proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V25 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [path for path in _V24.OUTPUT_ORDER[:-1] if path in encoded]
    if stale:
        raise ValidationFailure(
            "stale V24 authority locator remains: " + ", ".join(stale)
        )

    proof_rows = {
        row["task_id"]: row
        for row in generation["proof_modules"]["proof_contracts"]
    }
    case_rows = {
        row["task_id"]: row
        for row in generation["proof_cases"]["task_case_manifests"]
    }
    predecessor_case_rows = {
        row["task_id"]: row
        for row in _V24.load_generation(root)["proof_cases"][
            "task_case_manifests"
        ]
    }
    if set(case_rows) != set(predecessor_case_rows):
        raise ValidationFailure("V25 proof-case task closure changed")
    semantically_changed = [
        task_id
        for task_id in sorted(case_rows)
        if _normalized_manifest(case_rows[task_id])
        != _normalized_manifest(predecessor_case_rows[task_id])
    ]
    if semantically_changed != ["V1-004"]:
        raise ValidationFailure("V25 repair changed unrelated proof cases")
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
        case_digest = _V24._V23._V22._V21._V20._V19._case_manifest_digest(manifest)
        projected = copy.deepcopy(contract)
        contract_digest = projected.pop("proof_contract_sha256")
        if (
            manifest["expanded_case_manifest_sha256"] != case_digest
            or contract["expanded_case_manifest_sha256"] != case_digest
            or contract_digest != _V24._V23._V22._V21._V20._V19._task_digest(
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
        raise ValidationFailure("V25 invalidation projection mismatch")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": ["V1-004#implementation"],
        "waiting_external_capabilities": [
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _V24._V23._V22._V21._V20._V19.CAPABILITY_V2,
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
        "# Tetra v1 Product Orchestration V25 dependency projection\n\n"
        "V25 preserves the immutable Product V24 pointer and regenerates the "
        "V1-004 U04 cases with the manifest task identity instead of the "
        "historical V1-003 constant. The 146-task proof closure is recomputed; "
        "no product, capability or evidence receipt is synthesized.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v26",
        "generation": "product-orchestration-v25",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v24",
        "generation": "product-orchestration-v25",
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
        "schema": "tetra.v1.roadmap.generation-closure.v23",
        "generation": "product-orchestration-v25",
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
        b"tetra-product-orchestration-v25\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v28",
        "manifest_version": 25,
        "generation": "product-orchestration-v25",
        "active": True,
        "predecessor": {
            "path": V24_POINTER,
            "sha256": V24_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V25 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(
        OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True
    ):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V25 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V25 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V25 active manifest is not canonical JSON")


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
                "authoritative V25 successor differs: " + ", ".join(stale)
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
        raise ValidationFailure("pending V25 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(
        prefix=".product-orchestration-v25-stage-", dir=root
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
                "published V25 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V25 proof-case identity renderer"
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
        print(f"product-orchestration-v25: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
