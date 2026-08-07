#!/usr/bin/env python3
"""Publish Product Orchestration V24 with corrected A11 schema ownership."""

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
    """The V24 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V23_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v23.py"
V23_POINTER = "docs/contracts/release/v1-authority-manifest.v23.json"
V23_POINTER_SHA256 = (
    "2cba1c05fc515bce4a4d6465bc032eb363c0d94a051abea6fcf046e307a8fe5e"
)
CAPABILITY_SCHEMA = (
    "docs/contracts/release/external-capability-receipt.v1.schema.json"
)


def _load_v23_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v23", V23_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V23 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V23 = _load_v23_module()
_PHASE_PROJECTION = _V23._PHASE_PROJECTION

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v24.json",
    "docs/contracts/release/v1-roadmap-task-io.v24.json",
    "docs/contracts/release/v1-external-capabilities.v23.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v23.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v24.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v24.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v24.json",
    "docs/contracts/release/v1-roadmap-coverage.v24.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v23.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v23.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v23.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v22.json",
    "docs/plans/2026-07-30-tetra-v1-product-orchestration-v24-dependency-dag.md",
    "docs/contracts/release/v1-authority-manifest.v24.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V23_POINTER,
    "scripts/release/v1_0/product_orchestration_v23.py",
    "scripts/release/v1_0/validate-v1-roadmap-v23.py",
    "scripts/release/v1_0/product_orchestration_v24.py",
    "scripts/release/v1_0/validate-v1-roadmap-v24.py",
    "tools/scriptstest/release_v10/product_orchestration_v24_a11_schema_ownership_test.py",
    "docs/plans/2026-07-20-tetra-v1-single-agent-implementation-prompt.md",
)
JOURNAL = ".product-orchestration-v24-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V23.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V23._json_bytes(value, canonical=canonical)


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
        value.replace("product-orchestration-v23", "product-orchestration-v24")
        .replace("tetra.v1.roadmap.task-graph.v23", "tetra.v1.roadmap.task-graph.v24")
        .replace("tetra.v1.roadmap.task-io.v23", "tetra.v1.roadmap.task-io.v24")
        .replace(
            "tetra.v1.external-capabilities.v22",
            "tetra.v1.external-capabilities.v23",
        )
        .replace(
            "tetra.v1.roadmap.evidence-contracts.v22",
            "tetra.v1.roadmap.evidence-contracts.v23",
        )
        .replace(
            "tetra.v1.roadmap.proof-registry.v23",
            "tetra.v1.roadmap.proof-registry.v24",
        )
        .replace(
            "tetra.v1.roadmap.proof-case-manifest.v23",
            "tetra.v1.roadmap.proof-case-manifest.v24",
        )
        .replace("tetra.v1.roadmap.coverage.v23", "tetra.v1.roadmap.coverage.v24")
        .replace(
            "tetra.v1.roadmap.local-output-contract-catalog.v22",
            "tetra.v1.roadmap.local-output-contract-catalog.v23",
        )
    )


def _task(container: dict[str, Any], key: str, task_id: str) -> dict[str, Any]:
    return next(row for row in container[key] if row.get("id") == task_id)


def _contract(
    container: dict[str, Any], key: str, task_id: str
) -> dict[str, Any]:
    return next(row for row in container[key] if row["task_id"] == task_id)


def _repair_a11_schema_ownership(generation: dict[str, Any]) -> None:
    graph = _task(generation["task_graph"], "tasks", "V1-004")
    old_file = f"N:{CAPABILITY_SCHEMA}"
    new_file = f"G:{CAPABILITY_SCHEMA}"
    if graph["authored_task_detail"]["files"].count(old_file) != 1:
        raise ValidationFailure("unexpected V23 V1-004 authored schema row")
    graph["authored_task_detail"]["files"][
        graph["authored_task_detail"]["files"].index(old_file)
    ] = new_file

    task_io = _contract(generation["task_io"], "tasks", "V1-004")
    path = next(
        row for row in task_io["paths"] if row["locator"] == CAPABILITY_SCHEMA
    )
    if (
        path["producer"] != "V1-000A"
        or path["output_owner"] is not None
        or CAPABILITY_SCHEMA in task_io["declared_output_locators"]
    ):
        raise ValidationFailure("unexpected V23 V1-004 schema path ownership")
    edges = [
        row for row in task_io["command_output_edges"]
        if row["locator"] == CAPABILITY_SCHEMA
    ]
    if len(edges) != 1:
        raise ValidationFailure("unexpected V23 V1-004 schema output edge")
    task_io["command_output_edges"].remove(edges[0])
    requirements = [
        row for row in task_io["evidence_requirements"]
        if CAPABILITY_SCHEMA in row
    ]
    if len(requirements) != 1:
        raise ValidationFailure("unexpected V23 V1-004 schema requirement")
    task_io["evidence_requirements"].remove(requirements[0])

    consumer = _contract(generation["task_io"], "tasks", "V1-004E")
    consumer_path = next(
        row for row in consumer["paths"] if row["locator"] == CAPABILITY_SCHEMA
    )
    if consumer_path["producer"] != "V1-004":
        raise ValidationFailure("unexpected V23 V1-004E schema producer")
    consumer_path.update({
        "producer": "V1-000A",
        "baseline_producer": "V1-000A",
        "producer_closure": ["V1-000A"],
        "output_owner": None,
    })

    proof = _contract(
        generation["proof_modules"], "proof_contracts", "V1-004"
    )
    claim_id = "TASK.V1-004.OUTPUT." + hashlib.sha256(
        CAPABILITY_SCHEMA.encode("utf-8")
    ).hexdigest()
    claims = [row for row in proof["done_claims"] if row["claim_id"] == claim_id]
    if len(claims) != 1:
        raise ValidationFailure("unexpected V23 V1-004 schema proof claim")
    proof["done_claims"].remove(claims[0])
    aggregate = next(
        row for row in proof["done_claims"]
        if row["claim_kind"] == "TASK_AGGREGATE"
    )
    aggregate["output_locator_ids"].remove(CAPABILITY_SCHEMA)
    aggregate["predicate_parameters"]["required_claim_ids"].remove(claim_id)

    cases = _contract(
        generation["proof_cases"], "task_case_manifests", "V1-004"
    )
    _V23._V22._regenerate_u04_cases(
        proof, cases, task_io["declared_output_locators"]
    )

    evidence = _contract(generation["evidence"], "contracts", "V1-004")
    evidence["claim_ids"].remove(claim_id)
    evidence["validator_dispatch"]["artifact_contracts"] = [
        row
        for row in evidence["validator_dispatch"]["artifact_contracts"]
        if row["locator"] != CAPABILITY_SCHEMA
    ]
    evidence["validator_dispatch"]["pass_predicate"][
        "required_claim_ids"
    ].remove(claim_id)
    evidence["task_specific_requirements"] = [
        row for row in evidence["task_specific_requirements"]
        if row["claim_id"] != claim_id
    ]
    aggregate_requirement = next(
        row for row in evidence["task_specific_requirements"]
        if row["claim_id"] == "TASK.V1-004.DONE"
    )
    aggregate_requirement["pass_predicate"]["predicate_parameters"][
        "required_claim_ids"
    ].remove(claim_id)


def _build_generation(root: Path) -> dict[str, Any]:
    generation = _replace(copy.deepcopy(_V23.load_generation(root)))
    generation["generation"] = "product-orchestration-v24"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v24",
        "generation": "product-orchestration-v24",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v24",
        "generation": "product-orchestration-v24",
    })
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v23"
    generation["evidence"]["schema"] = (
        "tetra.v1.roadmap.evidence-contracts.v23"
    )
    generation["proof_modules"]["schema"] = (
        "tetra.v1.roadmap.proof-registry.v24"
    )
    generation["proof_cases"]["schema"] = (
        "tetra.v1.roadmap.proof-case-manifest.v24"
    )
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v24",
        "generation": "product-orchestration-v24",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v23",
        "generation": "product-orchestration-v24",
    })
    _repair_a11_schema_ownership(generation)
    _V23._V22._V21._recompute_proof_closure(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v26",
        "generation": "product-orchestration-v24",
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
    return _V23._proof_ref_mismatches(generation)


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V23_POINTER).read_bytes()).hexdigest() != (
        V23_POINTER_SHA256
    ):
        raise ValidationFailure("immutable Product V23 predecessor drift")
    _V23.validate_generation(root, _V23.load_generation(root))
    if generation.get("generation") != "product-orchestration-v24":
        raise ValidationFailure("V24 generation identity mismatch")
    if generation["task_graph"].get("schema") != (
        "tetra.v1.roadmap.task-graph.v24"
    ):
        raise ValidationFailure("V24 task graph schema mismatch")
    if generation["task_io"].get("schema") != "tetra.v1.roadmap.task-io.v24":
        raise ValidationFailure("V24 task I/O schema mismatch")
    mismatches = _proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V24 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [path for path in _V23.OUTPUT_ORDER[:-1] if path in encoded]
    if stale:
        raise ValidationFailure(
            "stale V23 authority locator remains: " + ", ".join(stale)
        )

    graph = _task(generation["task_graph"], "tasks", "V1-004")
    if (
        f"N:{CAPABILITY_SCHEMA}" in graph["authored_task_detail"]["files"]
        or f"G:{CAPABILITY_SCHEMA}" not in graph["authored_task_detail"]["files"]
    ):
        raise ValidationFailure("V1-004 authored schema provenance mismatch")
    task_io = _contract(generation["task_io"], "tasks", "V1-004")
    path = next(
        row for row in task_io["paths"] if row["locator"] == CAPABILITY_SCHEMA
    )
    if (
        path["producer"] != "V1-000A"
        or path["output_owner"] is not None
        or CAPABILITY_SCHEMA in task_io["declared_output_locators"]
        or any(
            row["locator"] == CAPABILITY_SCHEMA
            for row in task_io["command_output_edges"]
        )
        or any(CAPABILITY_SCHEMA in row for row in task_io["evidence_requirements"])
    ):
        raise ValidationFailure("V1-004 schema ownership remains")
    consumer = _contract(generation["task_io"], "tasks", "V1-004E")
    consumer_path = next(
        row for row in consumer["paths"] if row["locator"] == CAPABILITY_SCHEMA
    )
    if (
        consumer_path["producer"] != "V1-000A"
        or consumer_path["baseline_producer"] != "V1-000A"
        or consumer_path["producer_closure"] != ["V1-000A"]
        or consumer_path["output_owner"] is not None
    ):
        raise ValidationFailure("V1-004E schema producer mismatch")

    proof = _contract(
        generation["proof_modules"], "proof_contracts", "V1-004"
    )
    if any(
        CAPABILITY_SCHEMA in row.get("output_locator_ids", [])
        for row in proof["done_claims"]
    ):
        raise ValidationFailure("V1-004 schema proof claim remains")
    family = next(
        row for row in proof["universal_case_families"]
        if row["family_id"] == "U04-OUTPUT"
    )
    cases = _contract(
        generation["proof_cases"], "task_case_manifests", "V1-004"
    )
    if (
        family["selector_ids"] != task_io["declared_output_locators"]
        or family["expected_expanded_case_count"] != 48
        or cases["expanded_case_count"] != 199
        or any(
            row.get("selector_id") == CAPABILITY_SCHEMA
            or CAPABILITY_SCHEMA in row["evidence_output_locator_ids"]
            for row in cases["cases"]
        )
    ):
        raise ValidationFailure("V1-004 schema proof-case closure mismatch")
    evidence = _contract(generation["evidence"], "contracts", "V1-004")
    if any(
        row["locator"] == CAPABILITY_SCHEMA
        for row in evidence["validator_dispatch"]["artifact_contracts"]
    ):
        raise ValidationFailure("V1-004 schema evidence artifact remains")

    proof_rows = {
        row["task_id"]: row
        for row in generation["proof_modules"]["proof_contracts"]
    }
    case_rows = {
        row["task_id"]: row
        for row in generation["proof_cases"]["task_case_manifests"]
    }
    for task_id, contract in proof_rows.items():
        manifest = case_rows[task_id]
        case_digest = _V23._V22._V21._V20._V19._case_manifest_digest(manifest)
        projected = copy.deepcopy(contract)
        contract_digest = projected.pop("proof_contract_sha256")
        if (
            manifest["expanded_case_manifest_sha256"] != case_digest
            or contract["expanded_case_manifest_sha256"] != case_digest
            or contract_digest != _V23._V22._V21._V20._V19._task_digest(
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
        raise ValidationFailure("V24 invalidation projection mismatch")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": ["V1-004#implementation"],
        "waiting_external_capabilities": [
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _V23._V22._V21._V20._V19.CAPABILITY_V2,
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
        "# Tetra v1 Product Orchestration V24 dependency projection\n\n"
        "V24 preserves the immutable Product V23 pointer and removes the "
        "V1-000A-owned external capability receipt schema from V1-004 output "
        "claims, command edges, evidence dispatch and mutation selectors. "
        "V1-004 and V1-004E consume that schema with V1-000A provenance. The "
        "146-task proof closure is recomputed; no capability or evidence "
        "receipt is synthesized.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v25",
        "generation": "product-orchestration-v24",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v23",
        "generation": "product-orchestration-v24",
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
        "schema": "tetra.v1.roadmap.generation-closure.v22",
        "generation": "product-orchestration-v24",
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
        b"tetra-product-orchestration-v24\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v27",
        "manifest_version": 24,
        "generation": "product-orchestration-v24",
        "active": True,
        "predecessor": {
            "path": V23_POINTER,
            "sha256": V23_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V24 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(
        OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True
    ):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V24 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V24 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V24 active manifest is not canonical JSON")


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
                "authoritative V24 successor differs: " + ", ".join(stale)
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
        raise ValidationFailure("pending V24 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(
        prefix=".product-orchestration-v24-stage-", dir=root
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
        description="Product Orchestration V24 A11-schema renderer"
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
        print(f"product-orchestration-v24: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
