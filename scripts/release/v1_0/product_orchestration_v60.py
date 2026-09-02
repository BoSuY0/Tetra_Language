#!/usr/bin/env python3
"""Publish V60 with exact ownership for the V1-024 example migration."""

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
    """The V60 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V59_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v59.py"
V59_POINTER = "docs/contracts/release/v1-authority-manifest.v59.json"
V59_POINTER_SHA256 = (
    "a5808d2eb58a7a52ea56485b264d360ddde2bf5c328eec391773f7af46882789"
)
TASK_ID = "V1-024"
SOURCE_PHASE = "V1-024#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
EXPECTED_EXPANDED_CASE_COUNT = 28633
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v60"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v60"
SUCCESSOR_PATH = (
    "docs/architecture/island_examples_ownership_successor_v1.md"
)
EXAMPLE_PATHS = (
    "examples/memory/islands/islands_double_free.tetra",
    "examples/microservices/compiler_island_generic_pack/app/main.tetra",
    (
        "examples/microservices/memory/islands/core/"
        "memory_island_alias_region_service.tetra"
    ),
    (
        "examples/microservices/memory/islands/core/"
        "memory_island_generic_box_region_service.tetra"
    ),
    (
        "examples/microservices/memory/islands/optional/"
        "memory_island_optional_generic_box_service.tetra"
    ),
    (
        "examples/microservices/memory/islands/optional/"
        "memory_island_optional_struct_box_service.tetra"
    ),
)


def _load_v59_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v59_for_v60", V59_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V59 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V59 = _load_v59_module()
_BASE = _V59._BASE
_PHASE_PROJECTION = _V59._PHASE_PROJECTION
_DIGESTS = _V59._DIGESTS

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v60.json",
    "docs/contracts/release/v1-roadmap-task-io.v60.json",
    "docs/contracts/release/v1-external-capabilities.v59.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v59.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v60.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v60.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v62.json",
    "docs/contracts/release/v1-roadmap-coverage.v60.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v59.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v60.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v59.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v58.json",
    (
        "docs/plans/2026-08-12-tetra-v1-product-orchestration-v60-"
        "v1-024-example-ownership.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v60.json",
    "docs/contracts/release/v1-authority-manifest.v60.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V59_POINTER,
    "scripts/release/v1_0/product_orchestration_v59.py",
    "scripts/release/v1_0/validate-v1-roadmap-v59.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v59_v1_024_island_contract_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v60.py",
    "scripts/release/v1_0/validate-v1-roadmap-v60.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v60_v1_024_example_ownership_successor_test.py"
    ),
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v60-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V59.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V59._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    value = json.loads((root / relative).read_text(encoding="utf-8"))
    if not isinstance(value, dict):
        raise ValidationFailure(f"JSON root is not an object: {relative}")
    return value


def _replace(value: Any) -> Any:
    if isinstance(value, dict):
        for key in tuple(value):
            value[key] = _replace(value[key])
        return value
    if isinstance(value, list):
        for index in range(len(value)):
            value[index] = _replace(value[index])
        return value
    if not isinstance(value, str):
        return value
    for old, new in _PATH_REPLACEMENTS.items():
        value = value.replace(old, new)
    replacements = (
        ("product-orchestration-v59", "product-orchestration-v60"),
        ("tetra.v1.roadmap.task-graph.v59", "tetra.v1.roadmap.task-graph.v60"),
        ("tetra.v1.roadmap.task-io.v59", "tetra.v1.roadmap.task-io.v60"),
        ("tetra.v1.external-capabilities.v58", "tetra.v1.external-capabilities.v59"),
        (
            "tetra.v1.roadmap.evidence-contracts.v58",
            "tetra.v1.roadmap.evidence-contracts.v59",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v59",
            "tetra.v1.roadmap.proof-registry.v60",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v59",
            "tetra.v1.roadmap.proof-case-manifest.v60",
        ),
        ("tetra.v1.roadmap.proof-cases.v59", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v61", "tetra.v1.invalidation-graph.v62"),
        ("tetra.v1.roadmap.coverage.v59", "tetra.v1.roadmap.coverage.v60"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v58",
            "tetra.v1.roadmap.local-output-contract-catalog.v59",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v58",
            "tetra.v1.roadmap.output-content-registry.v59",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v57",
            "tetra.v1.roadmap.generation-closure.v58",
        ),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def _graph_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    if source not in {row["node_id"] for row in nodes}:
        raise ValidationFailure("V60 invalidation source is absent")
    adjacency: dict[str, list[str]] = {}
    for edge in edges:
        adjacency.setdefault(edge["source"], []).append(edge["target"])
    seen = {source}
    stack = [source]
    while stack:
        for target in adjacency.get(stack.pop(), []):
            if target not in seen:
                seen.add(target)
                stack.append(target)
    return [node for node in order if node in seen]


def _mutation_argv(task_id: str) -> list[str]:
    return [
        "${TETRA_ROADMAP_EXEC}", "run-product-mutation-case",
        "--authority-manifest", ACTIVE_POINTER,
        "--task-graph", OUTPUT_ORDER[0],
        "--task-io", OUTPUT_ORDER[1],
        "--external-capabilities", OUTPUT_ORDER[2],
        "--proof-registry", OUTPUT_ORDER[4],
        "--evidence-contracts", OUTPUT_ORDER[3],
        "--proof-cases", GLOBAL_PROOF_CASES_PATH,
        "--task", task_id,
        "--case", "${TETRA_FAILURE_CASE_ID}",
        "--private-stage", "${TETRA_PRIVATE_STAGE}",
        "--capability-receipt-root", "${TETRA_CAPABILITY_RECEIPT_ROOT}",
        "--raw-result", "${TETRA_MUTATION_RESULT}",
    ]


def _example_output_path(locator: str) -> dict[str, Any]:
    return {
        "locator": locator,
        "kind": "file",
        "role": "existing_modify",
        "scope": "exact",
        "access": "read_write",
        "producer": "authority-baseline",
        "baseline_producer": "authority-baseline",
        "output_owner": TASK_ID,
        "producer_closure": ["authority-baseline", TASK_ID],
        "baseline_state": "must_exist",
        "digest_rule": "sha256-exact-bytes",
        "availability_phase": "implementation",
        "consumption_phase": "implementation",
    }


def _example_output_edge(locator: str) -> dict[str, Any]:
    return {
        "locator": locator,
        "producer_command_id": f"{TASK_ID}.implementation_producer.0",
        "transform_index": 0,
        "publication_boundary": "PRIVATE_STAGE_BEFORE_INTEGRATION",
    }


def _repair_example_ownership(generation: dict[str, Any]) -> None:
    task = _graph_task(generation["task_graph"])
    detail = task["authored_task_detail"]
    for locator in EXAMPLE_PATHS:
        marker = "E:" + locator
        if marker in detail["files"]:
            raise ValidationFailure(f"V59 already owns required example {locator}")
        detail["files"].append(marker)

    task_io = _io_task(generation["task_io"])
    existing = {row["locator"] for row in task_io["paths"]}
    if existing.intersection(EXAMPLE_PATHS):
        raise ValidationFailure("V59 contains partial example ownership")
    task_io["paths"].extend(_example_output_path(path) for path in EXAMPLE_PATHS)
    task_io["paths"].sort(key=lambda row: row["locator"].encode())
    task_io["command_output_edges"].extend(
        _example_output_edge(path) for path in EXAMPLE_PATHS
    )
    task_io["command_output_edges"].sort(
        key=lambda row: row["locator"].encode()
    )
    task_io["declared_output_locators"].extend(EXAMPLE_PATHS)
    task_io["declared_output_locators"].sort(key=str.encode)

    proof = next(
        row for row in generation["proof_modules"]["proof_contracts"]
        if row["task_id"] == TASK_ID
    )
    read_inputs = sorted(
        [row["locator"] for row in task_io["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    family = next(
        row for row in proof["universal_case_families"]
        if row["family_id"] == "U02-INPUT"
    )
    manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == TASK_ID
    )
    _V59._V58._V57._V56._V55._V54._regenerate_family_cases(
        TASK_ID, family, manifest, read_inputs
    )
    _rebuild_task_claims(generation, read_inputs)
    _V59._V58._V57._V56._V55._V54._refresh_local_output_catalog(generation)


def _rebuild_task_claims(
    generation: dict[str, Any], read_inputs: list[str]
) -> None:
    task_io = _io_task(generation["task_io"])
    graph_detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    proof = next(
        row for row in generation["proof_modules"]["proof_contracts"]
        if row["task_id"] == TASK_ID
    )
    evidence = next(
        row for row in generation["evidence"]["contracts"]
        if row["task_id"] == TASK_ID
    )
    old_claims = proof["done_claims"]
    tree_template = next(
        row for row in old_claims
        if row["predicate_module_id"] == "DECLARED_TREE_OUTPUT_V1"
    )
    bytes_template = next(
        row for row in old_claims
        if row["predicate_module_id"] == "DECLARED_BYTES_OUTPUT_V1"
    )
    envelope_template = next(
        row for row in old_claims
        if row["predicate_module_id"] == "DECLARED_EVIDENCE_ENVELOPE_V1"
    )
    aggregate = copy.deepcopy(next(
        row for row in old_claims if row["claim_kind"] == "TASK_AGGREGATE"
    ))
    edge_commands = {
        row["locator"]: row["producer_command_id"]
        for row in task_io["command_output_edges"]
    }
    output_paths = sorted(
        [
            row for row in task_io["paths"]
            if row.get("output_owner") == TASK_ID
            and row.get("kind") != "external"
        ],
        key=lambda row: row["locator"].encode(),
    )
    claims: list[dict[str, Any]] = []
    for path in output_paths:
        locator = path["locator"]
        producer = edge_commands[locator]
        if path["availability_phase"] == "evidence":
            claim = copy.deepcopy(envelope_template)
            predicate = "DECLARED_EVIDENCE_ENVELOPE_V1"
            parameters = copy.deepcopy(claim["predicate_parameters"])
            parameters.update({
                "digest_rule": path["digest_rule"],
                "locator": locator,
                "producer_command_id": producer,
            })
        elif path["kind"] == "directory":
            claim = copy.deepcopy(tree_template)
            predicate = "DECLARED_TREE_OUTPUT_V1"
            parameters = {
                "digest_rule": path["digest_rule"],
                "locator": locator,
                "producer_command_id": producer,
            }
        else:
            claim = copy.deepcopy(bytes_template)
            predicate = "DECLARED_BYTES_OUTPUT_V1"
            parameters = {
                "digest_rule": path["digest_rule"],
                "locator": locator,
                "producer_command_id": producer,
            }
        summary = f"Exact declared output {locator} is valid and producer-bound."
        claim.update({
            "claim_id": (
                f"TASK.{TASK_ID}.OUTPUT."
                f"{hashlib.sha256(locator.encode()).hexdigest()}"
            ),
            "summary": summary,
            "provenance_text_sha256": hashlib.sha256(
                summary.encode()
            ).hexdigest(),
            "producer_command_ids": [producer],
            "input_locator_ids": copy.deepcopy(read_inputs),
            "output_locator_ids": [locator],
            "predicate_module_id": predicate,
            "predicate_parameters": parameters,
        })
        claims.append(claim)

    aggregate["summary"] = graph_detail["done"]
    aggregate["provenance_text_sha256"] = hashlib.sha256(
        aggregate["summary"].encode()
    ).hexdigest()
    aggregate["input_locator_ids"] = copy.deepcopy(read_inputs)
    aggregate["output_locator_ids"] = [
        row["locator"] for row in output_paths
    ]
    aggregate["predicate_parameters"]["required_claim_ids"] = sorted(
        row["claim_id"] for row in claims
    )
    proof["done_claims"] = [*claims, aggregate]

    requirements: list[dict[str, Any]] = []
    artifacts: list[dict[str, Any]] = []
    for index, claim in enumerate(claims):
        predicate = claim["predicate_module_id"]
        if predicate == "DECLARED_TREE_OUTPUT_V1":
            content_kind = "TREE"
            schema_id = None
        elif predicate == "DECLARED_BYTES_OUTPUT_V1":
            content_kind = "BYTES"
            schema_id = None
        else:
            content_kind = "EVIDENCE_ENVELOPE"
            schema_id = "tetra.release.evidence-envelope.v1"
        parameters = copy.deepcopy(claim["predicate_parameters"])
        parameters_digest = hashlib.sha256(
            _BASE._canonical_bytes(parameters)
        ).hexdigest()
        artifact = {
            "locator": claim["output_locator_ids"][0],
            "content_contract_kind": content_kind,
            "schema_id": schema_id,
            "predicate_module_id": predicate,
            "predicate_parameters_sha256": parameters_digest,
            "validator_command_id": f"{TASK_ID}.domain_validator.0",
        }
        requirement = {
            "id": f"{TASK_ID}.claim-validator.{index}",
            "claim_id": claim["claim_id"],
            "claim_contract_sha256": hashlib.sha256(
                _BASE._canonical_bytes(claim)
            ).hexdigest(),
            "ordered_command_ids": copy.deepcopy(
                claim["producer_command_ids"]
            ),
            "artifact_validators": [copy.deepcopy(artifact)],
            "pass_predicate": {
                "predicate_id": predicate,
                "predicate_parameters": parameters,
                "expected_verdict": "PASS",
                "producer_verdict_visible": False,
            },
        }
        requirements.append(requirement)
        artifacts.append(artifact)
    requirements.append({
        "id": f"{TASK_ID}.claim-validator.{len(claims)}",
        "claim_id": aggregate["claim_id"],
        "claim_contract_sha256": hashlib.sha256(
            _BASE._canonical_bytes(aggregate)
        ).hexdigest(),
        "ordered_command_ids": copy.deepcopy(
            aggregate["producer_command_ids"]
        ),
        "artifact_validators": [],
        "pass_predicate": {
            "predicate_id": "TASK_AGGREGATE_V1",
            "predicate_parameters": copy.deepcopy(
                aggregate["predicate_parameters"]
            ),
            "expected_verdict": "PASS",
            "producer_verdict_visible": False,
        },
    })
    evidence["claim_ids"] = [
        *(row["claim_id"] for row in claims), aggregate["claim_id"]
    ]
    task_io["evidence_requirements"] = [
        *(row["summary"] for row in claims), graph_detail["done"]
    ]
    evidence["task_specific_requirements"] = requirements
    evidence["validator_dispatch"]["artifact_contracts"] = artifacts
    evidence["validator_dispatch"]["pass_predicate"][
        "required_claim_ids"
    ] = copy.deepcopy(evidence["claim_ids"])


def _proof_cases_for_v1_023i(generation: dict[str, Any]) -> dict[str, Any]:
    manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    return {
        "schema": SCOPED_SCHEMA,
        "product_task_count": 1,
        "bootstrap_task_count": 0,
        "unified_task_count": 1,
        "expanded_case_count": len(manifest["cases"]),
        "generation": "product-orchestration-v60",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _validate_proof_digests(generation: dict[str, Any]) -> None:
    proofs = {
        row["task_id"]: row
        for row in generation["proof_modules"]["proof_contracts"]
    }
    cases = {
        row["task_id"]: row
        for row in generation["proof_cases"]["task_case_manifests"]
    }
    if set(proofs) != set(cases):
        raise ValidationFailure("V60 proof/case task closure mismatch")
    total = 0
    for task_id, proof in proofs.items():
        manifest = cases[task_id]
        case_digest = _DIGESTS._case_manifest_digest(manifest)
        projected = copy.deepcopy(proof)
        contract_digest = projected.pop("proof_contract_sha256")
        expected_contract = _DIGESTS._task_digest(
            b"tetra.v1.roadmap.task-proof-contract.v1\0", task_id, projected
        )
        if (
            manifest["expanded_case_count"] != len(manifest["cases"])
            or manifest["expanded_case_manifest_sha256"] != case_digest
            or proof["expanded_case_count"] != len(manifest["cases"])
            or proof["expanded_case_manifest_sha256"] != case_digest
            or contract_digest != expected_contract
        ):
            raise ValidationFailure(f"{task_id} V60 proof digest closure mismatch")
        total += len(manifest["cases"])
    if (
        total != EXPECTED_EXPANDED_CASE_COUNT
        or generation["proof_cases"]["expanded_case_count"] != total
    ):
        raise ValidationFailure(
            f"V60 expanded proof-case count is {total}, "
            f"want {EXPECTED_EXPANDED_CASE_COUNT}"
        )


def _validate_runner_ownership(generation: dict[str, Any]) -> None:
    wk02 = next(
        row for row in generation["task_io"]["bootstrap_tasks"]
        if row["task_id"] == "WK-EXE-02"
    )
    owned = {
        row["locator"] for row in wk02["paths"]
        if row.get("output_owner") == "WK-EXE-02"
    }
    if not _BASE.EXECUTOR_PATHS.issubset(owned):
        raise ValidationFailure("WK-EXE-02 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        command = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(
                f"{task['task_id']} active mutation authority is stale"
            )
        paths = {row["locator"]: row for row in task["paths"]}
        if (
            _BASE.STALE_CORPUS_PATH in paths
            or not _BASE.EXECUTOR_PATHS.issubset(paths)
        ):
            raise ValidationFailure(
                f"{task['task_id']} product runner owner path drifted"
            )


def _validate_scoped_registry(generation: dict[str, Any]) -> None:
    if generation["proof_cases"].get("schema") != GLOBAL_SCHEMA:
        raise ValidationFailure("V60 complete mutation registry identity drifted")
    scoped = generation["scoped_proof_cases"]
    expected = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v60"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
        or len(_json_bytes(scoped)) >= _V59._V58.DEFAULT_CANONICAL_LIMIT
        or len(_json_bytes(generation["proof_cases"]))
        <= _V59._V58.DEFAULT_CANONICAL_LIMIT
    ):
        raise ValidationFailure("V60 scoped V1-023I registry drifted")
    task = next(
        row for row in generation["task_io"]["tasks"]
        if row["task_id"] == "V1-023I"
    )
    paths = {row["locator"]: row for row in task["paths"]}
    for locator in (SCOPED_PROOF_CASES_PATH, GLOBAL_PROOF_CASES_PATH):
        row = paths.get(locator)
        if (
            row is None
            or row["access"] != "read"
            or row["producer"] != "authority-baseline"
            or row.get("output_owner") is not None
        ):
            raise ValidationFailure(f"V60 proof input binding drifted: {locator}")
    domain = next(
        row for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_index = domain["argv"].index("--proof-cases") + 1
    if domain["argv"][proof_index] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V60 V1-023I domain command lost scoped registry")


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V59.load_generation(root)
    _V59.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v60"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v60",
        "generation": "product-orchestration-v60",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v60",
        "generation": "product-orchestration-v60",
    })
    generation["capabilities"].update({
        "schema": "tetra.v1.external-capabilities.v59",
        "generation": "product-orchestration-v60",
    })
    generation["evidence"].update({
        "schema": "tetra.v1.roadmap.evidence-contracts.v59",
        "generation": "product-orchestration-v60",
    })
    generation["proof_modules"].update({
        "schema": "tetra.v1.roadmap.proof-registry.v60",
        "generation": "product-orchestration-v60",
    })
    generation["proof_cases"].update({
        "schema": GLOBAL_SCHEMA,
        "generation": "product-orchestration-v60",
    })
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v60",
        "generation": "product-orchestration-v60",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v59",
        "generation": "product-orchestration-v60",
    })
    _repair_example_ownership(generation)
    selector_repair = _BASE._refresh_selector_identities(
        generation["proof_cases"]
    )
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V60 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v62",
        "generation": "product-orchestration-v60",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "V1_024_EXAMPLE_OWNERSHIP_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_024_REQUIRED_EXAMPLE_PATHS_UNOWNED",
            "observed_failure_code": "TASK_IO_WRITE_AUTHORITY_INCOMPLETE",
            "mismatched_task_id": TASK_ID,
            "decision_successor_path": SUCCESSOR_PATH,
            "added_output_locators": list(EXAMPLE_PATHS),
            "repaired_authority_locators": [OUTPUT_ORDER[0], OUTPUT_ORDER[1]],
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable": True,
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
        "scoped_proof_cases": _load(root, SCOPED_PROOF_CASES_PATH),
        "native_authority": manifest["native_authority"],
        "transition_policy": manifest["transition_policy"],
        "promotion_policy": manifest["promotion_policy"],
    }


def _validate_example_ownership(generation: dict[str, Any]) -> None:
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    task_io = _io_task(generation["task_io"])
    paths = {row["locator"]: row for row in task_io["paths"]}
    edges = {
        row["locator"]: row for row in task_io["command_output_edges"]
    }
    for locator in EXAMPLE_PATHS:
        if "E:" + locator not in detail["files"]:
            raise ValidationFailure(f"V60 authored path is absent: {locator}")
        if paths.get(locator) != _example_output_path(locator):
            raise ValidationFailure(f"V60 example ownership drifted: {locator}")
        if edges.get(locator) != _example_output_edge(locator):
            raise ValidationFailure(f"V60 example producer edge drifted: {locator}")
        if locator not in task_io["declared_output_locators"]:
            raise ValidationFailure(f"V60 declared output is absent: {locator}")

    output_locators = sorted(
        [
            row["locator"] for row in task_io["paths"]
            if row.get("output_owner") == TASK_ID
            and row.get("kind") != "external"
        ],
        key=str.encode,
    )
    proof = next(
        row for row in generation["proof_modules"]["proof_contracts"]
        if row["task_id"] == TASK_ID
    )
    output_claims = [
        row for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
    ]
    aggregate = next(
        row for row in proof["done_claims"]
        if row["claim_kind"] == "TASK_AGGREGATE"
    )
    if (
        [row["output_locator_ids"][0] for row in output_claims]
        != output_locators
        or aggregate["output_locator_ids"] != output_locators
    ):
        raise ValidationFailure("V60 V1-024 output proof closure drifted")
    catalog = {
        (row["task_id"], row["locator"])
        for row in generation["local_output_catalog"]["rows"]
    }
    if any((TASK_ID, locator) not in catalog for locator in EXAMPLE_PATHS):
        raise ValidationFailure("V60 local output catalog omits an example")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V59_POINTER).read_bytes()).hexdigest() != V59_POINTER_SHA256:
        raise ValidationFailure("immutable Product V59 predecessor drift")
    if generation.get("generation") != "product-orchestration-v60":
        raise ValidationFailure("V60 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v60",
        "task_io": "tetra.v1.roadmap.task-io.v60",
        "capabilities": "tetra.v1.external-capabilities.v59",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v59",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v60",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v60",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v59"
        ),
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V60 {key} schema mismatch")
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V60 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    _validate_proof_digests(generation)
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V60 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    proofs = {
        row["task_id"]: row
        for row in generation["proof_modules"]["proof_contracts"]
    }
    for evidence in generation["evidence"]["contracts"]:
        proof_sha = proofs[evidence["task_id"]]["proof_contract_sha256"]
        actual = evidence["validator_dispatch"]["pass_predicate"][
            "proof_contract_sha256"
        ]
        if actual != proof_sha:
            raise ValidationFailure(
                f"{evidence['task_id']} V60 evidence proof hash mismatch"
            )
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V59 authority locator remains: " + ", ".join(stale)
        )
    _validate_runner_ownership(generation)
    _V59._V58._V57._V56._V55._V54._validate_v1_023a_contract(generation)
    _V59._V58._V57._V56._V55._validate_v1_023i_gate(generation)
    _validate_scoped_registry(generation)
    _validate_example_ownership(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v62"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "V1_024_EXAMPLE_OWNERSHIP_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason") != "V1_024_REQUIRED_EXAMPLE_PATHS_UNOWNED"
        or successor.get("observed_failure_code")
        != "TASK_IO_WRITE_AUTHORITY_INCOMPLETE"
        or successor.get("mismatched_task_id") != TASK_ID
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("added_output_locators") != list(EXAMPLE_PATHS)
        or successor.get("repaired_authority_locators")
        != [OUTPUT_ORDER[0], OUTPUT_ORDER[1]]
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable") is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V60 successor invalidation closure mismatch")
    for retained in (
        "V1-023I#implementation", "V1-023B#implementation",
        "V1-023A#implementation", "V1-022#implementation",
        "V1-041#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V60 invalidated retained phase {retained}")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    task_proof = next(
        row for row in generation["proof_modules"]["proof_contracts"]
        if row["task_id"] == TASK_ID
    )
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "proof_ref_mismatch_count": len(_BASE._proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "v1_024_expanded_proof_case_count": task_proof["expanded_case_count"],
        "expanded_proof_case_count": generation["proof_cases"][
            "expanded_case_count"
        ],
        "invalidated_phase_count": len(invalidated),
        "added_output_locator_count": len(EXAMPLE_PATHS),
        "authority_repair_owner_task_id": "V1-100",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable": True,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V60 V1-024 example ownership\n\n"
        "V60 preserves immutable V59 and every completed implementation. V59 "
        "requires the V1-024 migration from public `free(island)` examples to "
        "`drop`, but grants no write authority for the six repository example "
        "files that still use the legacy spelling. V60 adds only those exact "
        "paths to the implementation output set, recomputes all dependent "
        "proof and evidence authority, and invalidates exactly from "
        "`V1-024#implementation`. It adds no compatibility alias, fabricated "
        "evidence or publication.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v60",
        "generation": "product-orchestration-v60",
        "active_pointer": ACTIVE_POINTER,
        "entries": [
            {
                "path": path,
                "kind": "FILE",
                "authority_class": (
                    "GENERATION_POINTER"
                    if path == ACTIVE_POINTER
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
        "schema": "tetra.v1.roadmap.output-content-registry.v59",
        "generation": "product-orchestration-v60",
        "rows": output_rows,
        "row_count": len(output_rows),
    })
    values[OUTPUT_ORDER[12]] = _appendix().encode("utf-8")
    values[SCOPED_PROOF_CASES_PATH] = _json_bytes(
        generation["scoped_proof_cases"]
    )
    source_rows = [
        {
            "path": path,
            "bytes_u64": str((root / path).stat().st_size),
            "sha256": hashlib.sha256((root / path).read_bytes()).hexdigest(),
        }
        for path in SOURCE_PATHS
    ]
    closure_paths = [*OUTPUT_ORDER[:11], OUTPUT_ORDER[12], OUTPUT_ORDER[13]]
    closure_members = [
        {
            "path": path,
            "bytes_u64": str(len(values[path])),
            "sha256": hashlib.sha256(values[path]).hexdigest(),
        }
        for path in closure_paths
    ]
    values[OUTPUT_ORDER[11]] = _json_bytes({
        "schema": "tetra.v1.roadmap.generation-closure.v58",
        "generation": "product-orchestration-v60",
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
        b"tetra-product-orchestration-v60\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "V1-100",
        "authority_repair_ready_phase_id": NEXT_READY_PHASE,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable": True,
        "prior_product_evidence_reusable": False,
    })
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v60",
        "manifest_version": 60,
        "generation": "product-orchestration-v60",
        "active": True,
        "predecessor": {
            "path": V59_POINTER,
            "sha256": V59_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V60 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V60 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V60 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V60 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V59._matches_output(path, expected)


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    output_count = len(outputs)
    generation_sha256 = json.loads(outputs[ACTIVE_POINTER])[
        "generation_sha256"
    ]
    if not write:
        stale = [
            path for path, data in outputs.items()
            if not _matches_output(root / path, data)
        ]
        if stale:
            raise ValidationFailure(
                "authoritative V60 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V60 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v60-stage-", dir=root))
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
            raise ValidationFailure(
                "published V60 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V60 V1-024 example-ownership renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (
        ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError
    ) as error:
        print(f"product-orchestration-v60: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
