#!/usr/bin/env python3
"""Publish Product Orchestration V20 with causal V1-003 phase ownership."""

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
    """The V20 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V19_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v19.py"
V19_POINTER = "docs/contracts/release/v1-authority-manifest.v19.json"
V19_POINTER_SHA256 = (
    "8676c0b0748f306f91d75ff77bd39e1470c9feeb44f9b59e60c9619b2d23805c"
)
TOOLCHAIN_LOCK = "docs/release/v1_0/toolchain-lock.v2.json"


def _load_v19_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v19", V19_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V19 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V19 = _load_v19_module()
_PHASE_PROJECTION = _V19._PHASE_PROJECTION

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-execution-kernel.v23.schema.json",
    "docs/contracts/release/v1-roadmap-task-graph.v20.json",
    "docs/contracts/release/v1-roadmap-task-io.v20.json",
    "docs/contracts/release/v1-external-capabilities.v19.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v19.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v20.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v20.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v20.json",
    "docs/contracts/release/v1-roadmap-coverage.v20.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v19.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v19.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v19.schema.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v19.json",
    "docs/contracts/release/v1-roadmap-json-resolution.v20.schema.json",
    "docs/contracts/release/v1-roadmap-json-resolution.v20.json",
    "docs/contracts/release/v1-roadmap-publication-effects.v19.schema.json",
    "docs/contracts/release/v1-roadmap-publication-effects.v19.json",
    "docs/contracts/release/v1-authority-block-registry.v19.schema.json",
    "docs/contracts/release/v1-authority-block-registry.v19.json",
    "docs/contracts/release/v1-roadmap-schema-store.v18.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v18.json",
    "docs/plans/2026-07-30-tetra-v1-product-orchestration-v20-dependency-dag.md",
    "docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md",
    "docs/release/v1_0/technical_decision_ledger.md",
    "docs/contracts/release/v1-authority-manifest.v20.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V19_POINTER,
    "scripts/release/v1_0/product_orchestration_v19.py",
    "scripts/release/v1_0/validate-v1-roadmap-v19.py",
    "scripts/release/v1_0/product_orchestration_v20.py",
    "scripts/release/v1_0/validate-v1-roadmap-v20.py",
    "tools/scriptstest/release_v10/product_orchestration_v20_successor_test.py",
    "docs/plans/2026-07-30-product-v20-output-phase-repair-design.md",
    "docs/plans/2026-07-30-product-v20-output-phase-repair.md",
    "docs/plans/2026-07-20-tetra-v1-single-agent-implementation-prompt.md",
)
JOURNAL = ".product-orchestration-v20-transaction.json"

_PATH_REPLACEMENTS = dict(zip(_V19.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
_IMPLEMENTATION_GATE = {
    "task_id": "V1-000",
    "phase": "evidence",
    "required_outcome": "DONE",
}
_EVIDENCE_GATE = {
    "task_id": "V1-000",
    "phase": "evidence",
    "required_outcome": "DONE",
}
_DECISION_MARKER = "## TD-010F-A8-PRODUCT-ORCHESTRATION-V20"


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V19._json_bytes(value, canonical=canonical)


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
    for old, new in _PATH_REPLACEMENTS.items():
        value = value.replace(old, new)
    return (
        value.replace("product-orchestration-v19", "product-orchestration-v20")
        .replace("tetra.v1.roadmap.task-graph.v19", "tetra.v1.roadmap.task-graph.v20")
        .replace("tetra.v1.roadmap.task-io.v19", "tetra.v1.roadmap.task-io.v20")
        .replace("tetra.v1.external-capabilities.v18", "tetra.v1.external-capabilities.v19")
        .replace(
            "tetra.v1.roadmap.evidence-contracts.v18",
            "tetra.v1.roadmap.evidence-contracts.v19",
        )
        .replace("tetra.v1.roadmap.proof-registry.v19", "tetra.v1.roadmap.proof-registry.v20")
        .replace(
            "tetra.v1.roadmap.proof-case-manifest.v19",
            "tetra.v1.roadmap.proof-case-manifest.v20",
        )
        .replace("tetra.v1.roadmap.coverage.v19", "tetra.v1.roadmap.coverage.v20")
        .replace(
            "tetra.v1.roadmap.local-output-contract-catalog.v18",
            "tetra.v1.roadmap.local-output-contract-catalog.v19",
        )
    )


def _repair_v1_003(generation: dict[str, Any]) -> None:
    graph_rows = {
        row["id"]: row for row in generation["task_graph"]["tasks"]
    }
    task = graph_rows["V1-003"]
    predecessors = task["implementation_predecessors"]
    matches = [row for row in predecessors if row == _IMPLEMENTATION_GATE]
    if len(matches) != 1:
        raise ValidationFailure("V19 V1-003 implementation gate is not singular")
    task["implementation_predecessors"] = [
        row for row in predecessors if row != _IMPLEMENTATION_GATE
    ]
    if _EVIDENCE_GATE in task["evidence_predecessors"]:
        raise ValidationFailure("V19 already contains the V20 evidence gate")
    task["evidence_predecessors"].append(copy.deepcopy(_EVIDENCE_GATE))

    io_rows = {
        row["task_id"]: row for row in generation["task_io"]["tasks"]
    }
    lock_rows = [
        row
        for row in io_rows["V1-003"]["paths"]
        if row["locator"] == TOOLCHAIN_LOCK
    ]
    if len(lock_rows) != 1:
        raise ValidationFailure("V1-003 toolchain-lock read is not singular")
    lock_rows[0]["availability_phase"] = "evidence"
    lock_rows[0]["consumption_phase"] = "evidence"


def _recompute_proof_closure(generation: dict[str, Any]) -> None:
    proofs = generation["proof_modules"]
    cases = generation["proof_cases"]
    evidence = generation["evidence"]
    graph_rows = {
        row["id"]: row for row in generation["task_graph"]["tasks"]
    }
    io_rows = {
        row["task_id"]: row for row in generation["task_io"]["tasks"]
    }
    profile = proofs["proof_profile"]
    projected_profile = copy.deepcopy(profile)
    projected_profile.pop("proof_profile_sha256", None)
    profile_digest = _V19._framed_digest(
        b"tetra.v1.roadmap.proof-profile.v1\0", projected_profile
    )
    profile["proof_profile_sha256"] = profile_digest

    proof_by_task = {
        row["task_id"]: row for row in proofs["proof_contracts"]
    }
    case_by_task = {
        row["task_id"]: row for row in cases["task_case_manifests"]
    }
    evidence_by_task = {
        row["task_id"]: row for row in evidence["contracts"]
    }
    semantic = _V19._task_digest(
        b"tetra.v1.roadmap.task-semantic.v20\0",
        "V1-003",
        {
            "graph": graph_rows["V1-003"],
            "task_io": io_rows["V1-003"],
        },
    )
    proof_by_task["V1-003"]["task_semantic_sha256"] = semantic
    case_by_task["V1-003"]["task_semantic_sha256"] = semantic

    cases["expanded_case_count"] = 0
    for manifest in cases["task_case_manifests"]:
        manifest["expanded_case_count"] = len(manifest["cases"])
        manifest["expanded_case_manifest_sha256"] = _V19._case_manifest_digest(
            manifest
        )
        cases["expanded_case_count"] += len(manifest["cases"])
        proof = proof_by_task[manifest["task_id"]]
        proof["task_semantic_sha256"] = manifest["task_semantic_sha256"]
        proof["expanded_case_count"] = manifest["expanded_case_count"]
        proof["expanded_case_manifest_sha256"] = manifest[
            "expanded_case_manifest_sha256"
        ]

    for proof in proofs["proof_contracts"]:
        proof["proof_profile_sha256"] = profile_digest
        projected = copy.deepcopy(proof)
        projected.pop("proof_contract_sha256", None)
        proof["proof_contract_sha256"] = _V19._task_digest(
            b"tetra.v1.roadmap.task-proof-contract.v1\0",
            proof["task_id"],
            projected,
        )

    for task_id, contract in evidence_by_task.items():
        claims = {
            row["claim_id"]: row
            for row in proof_by_task[task_id]["done_claims"]
        }
        for requirement in contract["task_specific_requirements"]:
            claim = claims.get(requirement["claim_id"])
            if claim is not None:
                requirement["claim_contract_sha256"] = hashlib.sha256(
                    _canonical_bytes(claim)
                ).hexdigest()
            parameters = requirement["pass_predicate"]["predicate_parameters"]
            parameters_digest = hashlib.sha256(
                _canonical_bytes(parameters)
            ).hexdigest()
            for validator in requirement["artifact_validators"]:
                validator["predicate_parameters_sha256"] = parameters_digest


def _build_generation(root: Path) -> dict[str, Any]:
    generation = _replace(copy.deepcopy(_V19.load_generation(root)))
    generation["generation"] = "product-orchestration-v20"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v20",
        "generation": "product-orchestration-v20",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v20",
        "generation": "product-orchestration-v20",
    })
    generation["capabilities"].update({
        "schema": "tetra.v1.external-capabilities.v19",
    })
    generation["evidence"].update({
        "schema": "tetra.v1.roadmap.evidence-contracts.v19",
    })
    generation["proof_modules"].update({
        "schema": "tetra.v1.roadmap.proof-registry.v20",
    })
    generation["proof_cases"].update({
        "schema": "tetra.v1.roadmap.proof-case-manifest.v20",
    })
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v20",
        "generation": "product-orchestration-v20",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v19",
        "generation": "product-orchestration-v20",
    })
    _repair_v1_003(generation)
    _recompute_proof_closure(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v22",
        "generation": "product-orchestration-v20",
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
        "task_graph": _load(root, OUTPUT_ORDER[1]),
        "task_io": _load(root, OUTPUT_ORDER[2]),
        "capabilities": _load(root, OUTPUT_ORDER[3]),
        "evidence": _load(root, OUTPUT_ORDER[4]),
        "proof_modules": _load(root, OUTPUT_ORDER[5]),
        "proof_cases": _load(root, OUTPUT_ORDER[6]),
        "invalidation": _load(root, OUTPUT_ORDER[7]),
        "coverage": _load(root, OUTPUT_ORDER[8]),
        "local_output_catalog": _load(root, OUTPUT_ORDER[12]),
        "native_authority": manifest["native_authority"],
        "transition_policy": manifest["transition_policy"],
        "promotion_policy": manifest["promotion_policy"],
    }


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V19_POINTER).read_bytes()).hexdigest() != (
        V19_POINTER_SHA256
    ):
        raise ValidationFailure("immutable Product V19 predecessor drift")
    _V19.validate_generation(root, _V19.load_generation(root))
    if generation.get("generation") != "product-orchestration-v20":
        raise ValidationFailure("V20 generation identity mismatch")
    graph = generation["task_graph"]
    task_io = generation["task_io"]
    if graph.get("schema") != "tetra.v1.roadmap.task-graph.v20":
        raise ValidationFailure("V20 task graph schema mismatch")
    if task_io.get("schema") != "tetra.v1.roadmap.task-io.v20":
        raise ValidationFailure("V20 task I/O schema mismatch")
    if len(graph.get("tasks", [])) != 140 or len(
        graph.get("bootstrap_tasks", [])
    ) != 6:
        raise ValidationFailure("public task identity cardinality drift")
    if {row["id"] for row in graph["tasks"]} != {
        row["task_id"] for row in task_io["tasks"]
    }:
        raise ValidationFailure("task graph/task I/O identity mismatch")

    graph_rows = {row["id"]: row for row in graph["tasks"]}
    task = graph_rows["V1-003"]
    if _IMPLEMENTATION_GATE in task["implementation_predecessors"]:
        raise ValidationFailure("noncausal V1-003 implementation gate remains")
    if task["evidence_predecessors"].count(_EVIDENCE_GATE) != 1:
        raise ValidationFailure("V1-003 evidence gate is absent or duplicated")
    if task["implementation_external_requirements"]:
        raise ValidationFailure("V1-003 implementation gained an external gate")

    io_rows = {row["task_id"]: row for row in task_io["tasks"]}
    lock_rows = [
        row
        for row in io_rows["V1-003"]["paths"]
        if row["locator"] == TOOLCHAIN_LOCK
    ]
    if len(lock_rows) != 1:
        raise ValidationFailure("V1-003 toolchain-lock read is not singular")
    lock = lock_rows[0]
    if (
        lock["producer"] != "V1-000"
        or lock["access"] != "read"
        or lock["availability_phase"] != "evidence"
        or lock["consumption_phase"] != "evidence"
    ):
        raise ValidationFailure("V1-003 toolchain-lock phase ownership mismatch")
    implementation_commands = [
        row
        for row in io_rows["V1-003"]["commands"]
        if row["execution_phase"] == "implementation"
    ]
    if not implementation_commands or any(
        row["required_capability_ids"]
        or TOOLCHAIN_LOCK in " ".join(row["argv"])
        for row in implementation_commands
    ):
        raise ValidationFailure("V1-003 implementation is not locally runnable")

    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    for stale in (
        "v1-roadmap-task-graph.v19.json",
        "v1-roadmap-task-io.v19.json",
    ):
        if stale in encoded:
            raise ValidationFailure(f"stale V19 execution binding remains: {stale}")

    nodes, edges, order = _PHASE_PROJECTION(graph)
    if len(nodes) != 286 or len(order) != 286:
        raise ValidationFailure("phase projection cardinality drift or cycle")
    positions = {node: index for index, node in enumerate(order)}
    if any(
        positions[edge["source"]] >= positions[edge["target"]]
        for edge in edges
    ):
        raise ValidationFailure("phase projection forward contradiction")
    old_edge = {
        "source": "V1-000#evidence",
        "target": "V1-003#implementation",
        "required_outcome": "DONE",
    }
    new_edge = {
        "source": "V1-000#evidence",
        "target": "V1-003#evidence",
        "required_outcome": "DONE",
    }
    if old_edge in edges or edges.count(new_edge) != 1:
        raise ValidationFailure("V1-003 causal phase-edge move is incomplete")
    invalidation = generation["invalidation"]
    if (
        invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_cycle_count") != 0
    ):
        raise ValidationFailure("V20 invalidation projection mismatch")

    owned_pairs = {
        (task_row["task_id"], path["locator"])
        for task_row in [*task_io["bootstrap_tasks"], *task_io["tasks"]]
        for path in task_row["paths"]
        if (
            path.get("output_owner") == task_row["task_id"]
            and path.get("kind") != "external"
        )
    }
    catalog_pairs = {
        (row["task_id"], row["locator"])
        for row in generation["local_output_catalog"]["rows"]
    }
    if owned_pairs != catalog_pairs:
        raise ValidationFailure("V20 local output ownership closure mismatch")

    profile = generation["proof_modules"]["proof_profile"]
    projected_profile = copy.deepcopy(profile)
    profile_digest = projected_profile.pop("proof_profile_sha256")
    if profile_digest != _V19._framed_digest(
        b"tetra.v1.roadmap.proof-profile.v1\0", projected_profile
    ):
        raise ValidationFailure("V20 proof profile digest mismatch")
    proof_by_task = {
        row["task_id"]: row
        for row in generation["proof_modules"]["proof_contracts"]
    }
    case_by_task = {
        row["task_id"]: row
        for row in generation["proof_cases"]["task_case_manifests"]
    }
    for task_id, proof in proof_by_task.items():
        manifest = case_by_task[task_id]
        manifest_digest = _V19._case_manifest_digest(manifest)
        if (
            manifest["expanded_case_manifest_sha256"] != manifest_digest
            or proof["expanded_case_manifest_sha256"] != manifest_digest
            or proof["task_semantic_sha256"]
            != manifest["task_semantic_sha256"]
        ):
            raise ValidationFailure(f"{task_id} proof case closure mismatch")
        projected = copy.deepcopy(proof)
        contract_digest = projected.pop("proof_contract_sha256")
        if contract_digest != _V19._task_digest(
            b"tetra.v1.roadmap.task-proof-contract.v1\0",
            task_id,
            projected,
        ):
            raise ValidationFailure(f"{task_id} proof contract digest mismatch")
    for contract in generation["evidence"]["contracts"]:
        claims = {
            row["claim_id"]: row
            for row in proof_by_task[contract["task_id"]]["done_claims"]
        }
        for requirement in contract["task_specific_requirements"]:
            claim = claims.get(requirement["claim_id"])
            if claim is not None and requirement["claim_contract_sha256"] != (
                hashlib.sha256(_canonical_bytes(claim)).hexdigest()
            ):
                raise ValidationFailure(
                    f"{contract['task_id']} evidence claim binding mismatch"
                )
            expected_parameters = hashlib.sha256(
                _canonical_bytes(
                    requirement["pass_predicate"]["predicate_parameters"]
                )
            ).hexdigest()
            if any(
                row["predicate_parameters_sha256"] != expected_parameters
                for row in requirement["artifact_validators"]
            ):
                raise ValidationFailure(
                    f"{contract['task_id']} predicate binding mismatch"
                )


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    fabricated = int((root / TOOLCHAIN_LOCK).is_file())
    if fabricated:
        raise ValidationFailure("unvalidated toolchain lock exists in V20 source")
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": ["V1-003#implementation"],
        "waiting_external_capabilities": [
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _V19.CAPABILITY_V2,
        ],
        "fabricated_toolchain_lock_count": fabricated,
        "stale_native_receipts_reused": False,
    }


def _schema(schema_id: str, schema_const: str) -> dict[str, Any]:
    return _V19._schema(schema_id, schema_const)


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V20 dependency projection\n\n"
        "V20 preserves immutable Product V19 and moves only the generated "
        "`toolchain-lock.v2.json` read and `V1-000#evidence` causal edge from "
        "`V1-003#implementation` to `V1-003#evidence`. V1-003 authoring remains "
        "capability-free and network-free; the real toolchain lock, Native "
        "source capture, physical-host qualification, review, publication, and "
        "release evidence remain fail-closed. No evidence artifact is "
        "synthesized.\n"
    )


def _ledger_bytes(root: Path) -> bytes:
    text = (root / OUTPUT_ORDER[23]).read_text(encoding="utf-8")
    if _DECISION_MARKER in text:
        return text.encode("utf-8")
    suffix = (
        "\n\n"
        f"{_DECISION_MARKER}\n\n"
        "- Status: `DECIDED`.\n"
        "- Product V19 is immutable and remains replayable.\n"
        "- `V1-000#evidence -> V1-003#implementation` is noncausal because "
        "the toolchain lock verifies authored pins but does not produce the "
        "version or Actor policy documents.\n"
        "- Product V20 moves that single lock read and phase edge to "
        "`V1-003#evidence`, versions every direct authority consumer, and "
        "keeps all external evidence boundaries fail-closed.\n"
    )
    return (text.rstrip() + suffix).encode("utf-8")


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    kernel = _replace(_load(root, _V19.OUTPUT_ORDER[0]))
    kernel.update({
        "$id": "https://tetra.invalid/schema/v1/roadmap-execution-kernel.v23",
        "title": "Tetra v1 Product Orchestration execution kernel v23",
        "schema": "tetra.v1.roadmap.execution-kernel.v23",
    })
    values[OUTPUT_ORDER[0]] = _json_bytes(kernel)
    for index, key in {
        1: "task_graph",
        2: "task_io",
        3: "capabilities",
        4: "evidence",
        5: "proof_modules",
        6: "proof_cases",
        7: "invalidation",
        8: "coverage",
        12: "local_output_catalog",
    }.items():
        values[OUTPUT_ORDER[index]] = _json_bytes(generation[key])

    values[OUTPUT_ORDER[11]] = _json_bytes(_schema(
        "https://tetra.invalid/schema/v1/roadmap-local-output-catalog.v19",
        "tetra.v1.roadmap.local-output-contract-catalog.v19",
    ))
    json_resolution = _replace(_load(root, _V19.OUTPUT_ORDER[14]))
    json_resolution.update({
        "schema": "tetra.v1.roadmap.json-resolution.v20",
        "generation": "product-orchestration-v20",
        "active_schema_store": OUTPUT_ORDER[19],
    })
    values[OUTPUT_ORDER[13]] = _json_bytes(_schema(
        "https://tetra.invalid/schema/v1/roadmap-json-resolution.v20",
        "tetra.v1.roadmap.json-resolution.v20",
    ))
    values[OUTPUT_ORDER[14]] = _json_bytes(json_resolution)

    publication = _replace(_load(root, _V19.OUTPUT_ORDER[16]))
    publication.update({
        "schema": "tetra.v1.roadmap.publication-effects.v19",
        "generation": "product-orchestration-v20",
    })
    values[OUTPUT_ORDER[15]] = _json_bytes(_schema(
        "https://tetra.invalid/schema/v1/roadmap-publication-effects.v19",
        "tetra.v1.roadmap.publication-effects.v19",
    ))
    values[OUTPUT_ORDER[16]] = _json_bytes(publication)

    values[OUTPUT_ORDER[17]] = _json_bytes(_schema(
        "https://tetra.invalid/schema/v1/authority-block-registry.v19",
        "tetra.v1.authority-block-registry.v19",
    ))
    block = _replace(_load(root, _V19.OUTPUT_ORDER[18]))
    block.update({
        "schema": "tetra.v1.authority-block-registry.v19",
        "registry_version": 19,
        "registry_generation": "19",
        "predecessor": {
            "path": _V19.OUTPUT_ORDER[18],
            "raw_sha256": hashlib.sha256(
                (root / _V19.OUTPUT_ORDER[18]).read_bytes()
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
        "schema": "tetra.v1.roadmap.schema-store.v18",
        "generation": "product-orchestration-v20",
        "schemas": [
            {"path": path}
            for path in OUTPUT_ORDER
            if path.endswith(".schema.json")
        ],
    })

    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes({
        "schema": "tetra.v1.roadmap-authority-registry.v21",
        "generation": "product-orchestration-v20",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v19",
        "generation": "product-orchestration-v20",
        "rows": output_rows,
        "row_count": len(output_rows),
    })
    values[OUTPUT_ORDER[21]] = _appendix().encode("utf-8")
    values[OUTPUT_ORDER[22]] = (root / OUTPUT_ORDER[22]).read_bytes()
    values[OUTPUT_ORDER[23]] = _ledger_bytes(root)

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
        "schema": "tetra.v1.roadmap.generation-closure.v18",
        "generation": "product-orchestration-v20",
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
    digest = hashlib.sha256(
        b"tetra-product-orchestration-v20\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v23",
        "manifest_version": 20,
        "generation": "product-orchestration-v20",
        "active": True,
        "predecessor": {
            "path": V19_POINTER,
            "sha256": V19_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V20 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(
        OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True
    ):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V20 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V20 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V20 active manifest is not canonical JSON")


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
                "authoritative V20 successor differs: " + ", ".join(stale)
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
        raise ValidationFailure("pending V20 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(
        prefix=".product-orchestration-v20-stage-", dir=root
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
        description="Product Orchestration V20 output-phase repair renderer"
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
        print(f"product-orchestration-v20: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
