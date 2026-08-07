#!/usr/bin/env python3
"""Publish Product Orchestration V21 with closed proof-reference bindings."""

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
    """The V21 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V20_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v20.py"
V20_POINTER = "docs/contracts/release/v1-authority-manifest.v20.json"
V20_POINTER_SHA256 = (
    "654378268a54446632f0ba8f545b3a817310ff818f577dddff9e49afc214113b"
)


def _load_v20_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v20", V20_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V20 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V20 = _load_v20_module()
_PHASE_PROJECTION = _V20._PHASE_PROJECTION

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v21.json",
    "docs/contracts/release/v1-roadmap-task-io.v21.json",
    "docs/contracts/release/v1-external-capabilities.v20.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v20.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v21.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v21.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v21.json",
    "docs/contracts/release/v1-roadmap-coverage.v21.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v20.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v20.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v20.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v19.json",
    "docs/plans/2026-07-30-tetra-v1-product-orchestration-v21-dependency-dag.md",
    "docs/contracts/release/v1-authority-manifest.v21.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V20_POINTER,
    "scripts/release/v1_0/product_orchestration_v20.py",
    "scripts/release/v1_0/validate-v1-roadmap-v20.py",
    "scripts/release/v1_0/product_orchestration_v21.py",
    "scripts/release/v1_0/validate-v1-roadmap-v21.py",
    "tools/scriptstest/release_v10/product_orchestration_v21_proof_binding_test.py",
    "docs/plans/2026-07-20-tetra-v1-single-agent-implementation-prompt.md",
)
JOURNAL = ".product-orchestration-v21-transaction.json"

_AUTHORITY_REPLACEMENTS = {
    "docs/contracts/release/v1-roadmap-task-graph.v17.json": OUTPUT_ORDER[0],
    "docs/contracts/release/v1-roadmap-task-graph.v19.json": OUTPUT_ORDER[0],
    "docs/contracts/release/v1-roadmap-task-graph.v20.json": OUTPUT_ORDER[0],
    "docs/contracts/release/v1-roadmap-task-io.v17.json": OUTPUT_ORDER[1],
    "docs/contracts/release/v1-roadmap-task-io.v19.json": OUTPUT_ORDER[1],
    "docs/contracts/release/v1-roadmap-task-io.v20.json": OUTPUT_ORDER[1],
    "docs/contracts/release/v1-external-capabilities.v19.json": OUTPUT_ORDER[2],
    "docs/contracts/release/v1-roadmap-evidence-contracts.v18.json": OUTPUT_ORDER[3],
    "docs/contracts/release/v1-roadmap-evidence-contracts.v19.json": OUTPUT_ORDER[3],
    "docs/contracts/release/v1-roadmap-proof-modules.v19.json": OUTPUT_ORDER[4],
    "docs/contracts/release/v1-roadmap-proof-modules.v20.json": OUTPUT_ORDER[4],
    "docs/contracts/release/v1-roadmap-proof-cases.v19.json": OUTPUT_ORDER[5],
    "docs/contracts/release/v1-roadmap-proof-cases.v20.json": OUTPUT_ORDER[5],
    "docs/contracts/release/v1-roadmap-invalidation-dag.v20.json": OUTPUT_ORDER[6],
    "docs/contracts/release/v1-roadmap-coverage.v20.json": OUTPUT_ORDER[7],
    "docs/contracts/release/v1-roadmap-local-output-catalog.v19.json": OUTPUT_ORDER[8],
    "docs/contracts/release/v1-roadmap-authority-registry.v19.json": OUTPUT_ORDER[9],
    "docs/contracts/release/v1-roadmap-output-content-registry.v19.json": (
        OUTPUT_ORDER[10]
    ),
}
_STALE_DIRECT_AUTHORITIES = tuple(_AUTHORITY_REPLACEMENTS)


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V20._json_bytes(value, canonical=canonical)


def _canonical_bytes(value: Any) -> bytes:
    return json.dumps(
        value, ensure_ascii=False, sort_keys=True, separators=(",", ":")
    ).encode("utf-8")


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
    for old, new in _AUTHORITY_REPLACEMENTS.items():
        value = value.replace(old, new)
    return (
        value.replace("product-orchestration-v20", "product-orchestration-v21")
        .replace("tetra.v1.roadmap.task-graph.v20", "tetra.v1.roadmap.task-graph.v21")
        .replace("tetra.v1.roadmap.task-io.v20", "tetra.v1.roadmap.task-io.v21")
        .replace(
            "tetra.v1.external-capabilities.v19",
            "tetra.v1.external-capabilities.v20",
        )
        .replace(
            "tetra.v1.roadmap.evidence-contracts.v19",
            "tetra.v1.roadmap.evidence-contracts.v20",
        )
        .replace(
            "tetra.v1.roadmap.proof-registry.v20",
            "tetra.v1.roadmap.proof-registry.v21",
        )
        .replace(
            "tetra.v1.roadmap.proof-case-manifest.v20",
            "tetra.v1.roadmap.proof-case-manifest.v21",
        )
        .replace("tetra.v1.roadmap.coverage.v20", "tetra.v1.roadmap.coverage.v21")
        .replace(
            "tetra.v1.roadmap.local-output-contract-catalog.v19",
            "tetra.v1.roadmap.local-output-contract-catalog.v20",
        )
    )


def _all_rows(container: dict[str, Any], bootstrap: str, product: str):
    return [*container[bootstrap], *container[product]]


def _proof_ref(proof: dict[str, Any]) -> dict[str, Any]:
    return {
        "task_id": proof["task_id"],
        "task_semantic_sha256": proof["task_semantic_sha256"],
        "proof_contract_sha256": proof["proof_contract_sha256"],
        "expanded_case_count": proof["expanded_case_count"],
        "expanded_case_manifest_sha256": proof[
            "expanded_case_manifest_sha256"
        ],
    }


def _semantic_io_projection(row: dict[str, Any]) -> dict[str, Any]:
    projected = copy.deepcopy(row)
    for field in (
        "proof_contract_ref",
        "negative_tests",
        "evidence_requirements",
        "runtime_failure_rollback",
    ):
        projected.pop(field, None)
    return projected


def _recompute_proof_closure(generation: dict[str, Any]) -> None:
    graph_rows = {
        row.get("id", row.get("task_id")): row
        for row in _all_rows(
            generation["task_graph"], "bootstrap_tasks", "tasks"
        )
    }
    io_rows = {
        row["task_id"]: row
        for row in _all_rows(
            generation["task_io"], "bootstrap_tasks", "tasks"
        )
    }
    proof_rows = {
        row["task_id"]: row
        for row in generation["proof_modules"]["proof_contracts"]
    }
    case_rows = {
        row["task_id"]: row
        for row in generation["proof_cases"]["task_case_manifests"]
    }
    evidence_rows = {
        row["task_id"]: row
        for row in _all_rows(
            generation["evidence"], "bootstrap_contracts", "contracts"
        )
    }

    profile = generation["proof_modules"]["proof_profile"]
    projected_profile = copy.deepcopy(profile)
    projected_profile.pop("proof_profile_sha256", None)
    profile_digest = _V20._V19._framed_digest(
        b"tetra.v1.roadmap.proof-profile.v1\0", projected_profile
    )
    profile["proof_profile_sha256"] = profile_digest

    generation["proof_cases"]["expanded_case_count"] = 0
    for task_id, proof in proof_rows.items():
        semantic = _V20._V19._task_digest(
            b"tetra.v1.roadmap.task-semantic.v21\0",
            task_id,
            {
                "canonical_unified_graph_row": graph_rows[task_id],
                "task_io_base_row": _semantic_io_projection(io_rows[task_id]),
            },
        )
        proof["task_semantic_sha256"] = semantic
        manifest = case_rows[task_id]
        manifest["task_semantic_sha256"] = semantic
        manifest["expanded_case_count"] = len(manifest["cases"])
        manifest["expanded_case_manifest_sha256"] = (
            _V20._V19._case_manifest_digest(manifest)
        )
        proof["expanded_case_count"] = manifest["expanded_case_count"]
        proof["expanded_case_manifest_sha256"] = manifest[
            "expanded_case_manifest_sha256"
        ]
        proof["proof_profile_sha256"] = profile_digest
        generation["proof_cases"]["expanded_case_count"] += len(
            manifest["cases"]
        )

    for proof in proof_rows.values():
        projected = copy.deepcopy(proof)
        projected.pop("proof_contract_sha256", None)
        proof["proof_contract_sha256"] = _V20._V19._task_digest(
            b"tetra.v1.roadmap.task-proof-contract.v1\0",
            proof["task_id"],
            projected,
        )

    for task_id, proof in proof_rows.items():
        reference = _proof_ref(proof)
        io_rows[task_id]["proof_contract_ref"] = copy.deepcopy(reference)
        evidence_rows[task_id]["proof_contract_ref"] = copy.deepcopy(reference)
        claims = {row["claim_id"]: row for row in proof["done_claims"]}
        for requirement in evidence_rows[task_id]["task_specific_requirements"]:
            claim = claims.get(requirement["claim_id"])
            if claim is not None:
                requirement["claim_contract_sha256"] = hashlib.sha256(
                    _canonical_bytes(claim)
                ).hexdigest()
            parameters_digest = hashlib.sha256(
                _canonical_bytes(
                    requirement["pass_predicate"]["predicate_parameters"]
                )
            ).hexdigest()
            for validator in requirement["artifact_validators"]:
                validator["predicate_parameters_sha256"] = parameters_digest


def _build_generation(root: Path) -> dict[str, Any]:
    generation = _replace(copy.deepcopy(_V20.load_generation(root)))
    generation["generation"] = "product-orchestration-v21"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v21",
        "generation": "product-orchestration-v21",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v21",
        "generation": "product-orchestration-v21",
    })
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v20"
    generation["evidence"]["schema"] = (
        "tetra.v1.roadmap.evidence-contracts.v20"
    )
    generation["proof_modules"]["schema"] = (
        "tetra.v1.roadmap.proof-registry.v21"
    )
    generation["proof_cases"]["schema"] = (
        "tetra.v1.roadmap.proof-case-manifest.v21"
    )
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v21",
        "generation": "product-orchestration-v21",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v20",
        "generation": "product-orchestration-v21",
    })
    _recompute_proof_closure(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v23",
        "generation": "product-orchestration-v21",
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
    expected = {
        row["task_id"]: _proof_ref(row)
        for row in generation["proof_modules"]["proof_contracts"]
    }
    rows = [
        *_all_rows(generation["task_io"], "bootstrap_tasks", "tasks"),
        *_all_rows(generation["evidence"], "bootstrap_contracts", "contracts"),
    ]
    return [
        row["task_id"]
        for row in rows
        if row["proof_contract_ref"] != expected[row["task_id"]]
    ]


def _stale_authorities(generation: dict[str, Any]) -> list[str]:
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    return [path for path in _STALE_DIRECT_AUTHORITIES if path in encoded]


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V20_POINTER).read_bytes()).hexdigest() != (
        V20_POINTER_SHA256
    ):
        raise ValidationFailure("immutable Product V20 predecessor drift")
    _V20.validate_generation(root, _V20.load_generation(root))
    if generation.get("generation") != "product-orchestration-v21":
        raise ValidationFailure("V21 generation identity mismatch")
    if generation["task_graph"].get("schema") != (
        "tetra.v1.roadmap.task-graph.v21"
    ):
        raise ValidationFailure("V21 task graph schema mismatch")
    if generation["task_io"].get("schema") != "tetra.v1.roadmap.task-io.v21":
        raise ValidationFailure("V21 task I/O schema mismatch")

    graph_rows = _all_rows(
        generation["task_graph"], "bootstrap_tasks", "tasks"
    )
    io_rows = _all_rows(generation["task_io"], "bootstrap_tasks", "tasks")
    if len(graph_rows) != 146 or len(io_rows) != 146:
        raise ValidationFailure("unified task cardinality drift")
    if {
        row.get("id", row.get("task_id")) for row in graph_rows
    } != {row["task_id"] for row in io_rows}:
        raise ValidationFailure("task graph/task I/O identity mismatch")
    mismatches = _proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "registry/task-I/O/evidence proof-ref mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    stale = _stale_authorities(generation)
    if stale:
        raise ValidationFailure(
            "stale direct authority locator remains: " + ", ".join(stale)
        )

    profile = generation["proof_modules"]["proof_profile"]
    projected_profile = copy.deepcopy(profile)
    profile_digest = projected_profile.pop("proof_profile_sha256")
    if profile_digest != _V20._V19._framed_digest(
        b"tetra.v1.roadmap.proof-profile.v1\0", projected_profile
    ):
        raise ValidationFailure("V21 proof profile digest mismatch")
    cases = {
        row["task_id"]: row
        for row in generation["proof_cases"]["task_case_manifests"]
    }
    for proof in generation["proof_modules"]["proof_contracts"]:
        manifest = cases[proof["task_id"]]
        case_digest = _V20._V19._case_manifest_digest(manifest)
        if (
            manifest["expanded_case_manifest_sha256"] != case_digest
            or proof["expanded_case_manifest_sha256"] != case_digest
            or proof["task_semantic_sha256"]
            != manifest["task_semantic_sha256"]
        ):
            raise ValidationFailure(
                f"{proof['task_id']} proof case closure mismatch"
            )
        projected = copy.deepcopy(proof)
        contract_digest = projected.pop("proof_contract_sha256")
        if contract_digest != _V20._V19._task_digest(
            b"tetra.v1.roadmap.task-proof-contract.v1\0",
            proof["task_id"],
            projected,
        ):
            raise ValidationFailure(
                f"{proof['task_id']} proof contract digest mismatch"
            )

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidation = generation["invalidation"]
    if (
        invalidation["phase_nodes"] != nodes
        or invalidation["phase_edges"] != edges
        or invalidation["phase_topological_order"] != order
        or invalidation["phase_cycle_count"] != 0
    ):
        raise ValidationFailure("V21 invalidation projection mismatch")
    graph = {row["id"]: row for row in generation["task_graph"]["tasks"]}
    io = {row["task_id"]: row for row in generation["task_io"]["tasks"]}
    if graph["V1-003"]["implementation_external_requirements"]:
        raise ValidationFailure("V1-003 implementation gained an external gate")
    implementation_commands = [
        row
        for row in io["V1-003"]["commands"]
        if row["execution_phase"] == "implementation"
    ]
    if not implementation_commands or any(
        row["required_capability_ids"] for row in implementation_commands
    ):
        raise ValidationFailure("V1-003 implementation is not locally runnable")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": ["V1-003#implementation"],
        "waiting_external_capabilities": [
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _V20._V19.CAPABILITY_V2,
        ],
        "proof_ref_mismatch_count": len(_proof_ref_mismatches(generation)),
        "stale_direct_authority_locator_count": len(
            _stale_authorities(generation)
        ),
        "stale_native_receipts_reused": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V21 dependency projection\n\n"
        "V21 preserves the immutable Product V20 pointer, versions every "
        "direct task-graph, task-I/O, evidence, proof-registry and proof-case "
        "authority locator, recomputes the complete 146-task proof closure, "
        "and binds identical proof references into task I/O and evidence. "
        "The V1-003 implementation frontier remains repository-local while "
        "all Native and publication evidence gates remain fail-closed.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v22",
        "generation": "product-orchestration-v21",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v20",
        "generation": "product-orchestration-v21",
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
        "schema": "tetra.v1.roadmap.generation-closure.v19",
        "generation": "product-orchestration-v21",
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
        b"tetra-product-orchestration-v21\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v24",
        "manifest_version": 21,
        "generation": "product-orchestration-v21",
        "active": True,
        "predecessor": {
            "path": V20_POINTER,
            "sha256": V20_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V21 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(
        OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True
    ):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V21 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V21 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V21 active manifest is not canonical JSON")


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
                "authoritative V21 successor differs: " + ", ".join(stale)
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
        raise ValidationFailure("pending V21 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(
        prefix=".product-orchestration-v21-stage-", dir=root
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
        description="Product Orchestration V21 proof-binding repair renderer"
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
        print(f"product-orchestration-v21: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
