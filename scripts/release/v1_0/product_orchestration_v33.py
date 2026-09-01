#!/usr/bin/env python3
"""Publish V33 with V1-100 ownership of its workflow integration tests."""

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
    """The V33 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V32_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v32.py"
V32_POINTER = "docs/contracts/release/v1-authority-manifest.v32.json"
V32_POINTER_SHA256 = (
    "3d1724d439e35207a8efe761bb95ef423a2c92d1c3f7d55d3ad3715b128fb55b"
)
WORKFLOW_TESTS = "tools/scriptstest/workflows"


def _load_v32_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v32_for_v33", V32_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V32 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V32 = _load_v32_module()
_PHASE_PROJECTION = _V32._PHASE_PROJECTION
_DIGESTS = _V32._DIGESTS

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v33.json",
    "docs/contracts/release/v1-roadmap-task-io.v33.json",
    "docs/contracts/release/v1-external-capabilities.v32.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v32.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v33.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v33.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v33.json",
    "docs/contracts/release/v1-roadmap-coverage.v33.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v32.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v32.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v32.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v31.json",
    "docs/plans/2026-08-09-tetra-v1-product-orchestration-v33-v1-100-workflow-test-ownership.md",
    "docs/contracts/release/v1-authority-manifest.v33.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V32_POINTER,
    "scripts/release/v1_0/product_orchestration_v32.py",
    "scripts/release/v1_0/validate-v1-roadmap-v32.py",
    "tools/scriptstest/release_v10/product_orchestration_v32_v1_100_actionlint_authority_test.py",
    "scripts/release/v1_0/product_orchestration_v33.py",
    "scripts/release/v1_0/validate-v1-roadmap-v33.py",
    "tools/scriptstest/release_v10/product_orchestration_v33_v1_100_workflow_test_ownership_test.py",
)
JOURNAL = ".product-orchestration-v33-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V32.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V32._json_bytes(value, canonical=canonical)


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
        ("product-orchestration-v32", "product-orchestration-v33"),
        ("tetra.v1.roadmap.task-graph.v32", "tetra.v1.roadmap.task-graph.v33"),
        ("tetra.v1.roadmap.task-io.v32", "tetra.v1.roadmap.task-io.v33"),
        ("tetra.v1.external-capabilities.v31", "tetra.v1.external-capabilities.v32"),
        (
            "tetra.v1.roadmap.evidence-contracts.v31",
            "tetra.v1.roadmap.evidence-contracts.v32",
        ),
        ("tetra.v1.roadmap.proof-registry.v32", "tetra.v1.roadmap.proof-registry.v33"),
        (
            "tetra.v1.roadmap.proof-case-manifest.v32",
            "tetra.v1.roadmap.proof-case-manifest.v33",
        ),
        ("tetra.v1.invalidation-graph.v34", "tetra.v1.invalidation-graph.v35"),
        ("tetra.v1.roadmap.coverage.v32", "tetra.v1.roadmap.coverage.v33"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v31",
            "tetra.v1.roadmap.local-output-contract-catalog.v32",
        ),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _graph_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)


def _proof_contract(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["proof_contracts"] if row["task_id"] == task_id)


def _case_manifest(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(
        row for row in container["task_case_manifests"] if row["task_id"] == task_id
    )


def _evidence_contract(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["contracts"] if row["task_id"] == task_id)


def _repair_v1_100_workflow_test_ownership(generation: dict[str, Any]) -> None:
    graph_row = _graph_task(generation["task_graph"], "V1-100")
    authored_files = graph_row["authored_task_detail"]["files"]
    authored_entry = f"E:{WORKFLOW_TESTS}"
    if authored_entry in authored_files:
        raise ValidationFailure("V32 already owns the V1-100 workflow test update")
    authored_files.append(authored_entry)

    task = _task(generation["task_io"], "V1-100")
    path_row = next(row for row in task["paths"] if row["locator"] == WORKFLOW_TESTS)
    if (
        path_row["role"] != "existing_read"
        or path_row["access"] != "read"
        or path_row["output_owner"] is not None
    ):
        raise ValidationFailure("V32 workflow-test ownership defect no longer reproduces")
    path_row.update({
        "role": "existing_modify",
        "access": "read_write",
        "output_owner": "V1-100",
        "producer_closure": ["authority-baseline", "V1-100"],
    })
    task["declared_output_locators"].append(WORKFLOW_TESTS)
    task["command_output_edges"].append({
        "locator": WORKFLOW_TESTS,
        "producer_command_id": "V1-100.implementation_producer.0",
        "transform_index": 0,
        "publication_boundary": "PRIVATE_STAGE_BEFORE_INTEGRATION",
    })

    proof = _proof_contract(generation["proof_modules"], "V1-100")
    existing_claims = {
        row["output_locator_ids"][0]: row
        for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
    }
    tree_template = next(
        row for row in existing_claims.values()
        if row["predicate_module_id"] == "DECLARED_TREE_OUTPUT_V1"
    )
    producer = "V1-100.implementation_producer.0"
    summary = f"Exact declared output {WORKFLOW_TESTS} is valid and producer-bound."
    claim = copy.deepcopy(tree_template)
    claim.update({
        "claim_id": (
            "TASK.V1-100.OUTPUT."
            + hashlib.sha256(WORKFLOW_TESTS.encode("utf-8")).hexdigest()
        ),
        "summary": summary,
        "provenance_text_sha256": hashlib.sha256(summary.encode()).hexdigest(),
        "producer_command_ids": [producer],
        "output_locator_ids": [WORKFLOW_TESTS],
        "predicate_module_id": "DECLARED_TREE_OUTPUT_V1",
        "predicate_parameters": {
            "digest_rule": "canonical-tree-sha256",
            "locator": WORKFLOW_TESTS,
            "producer_command_id": producer,
        },
    })
    existing_claims[WORKFLOW_TESTS] = claim
    aggregate = copy.deepcopy(next(
        row for row in proof["done_claims"] if row["claim_kind"] == "TASK_AGGREGATE"
    ))
    claims = [existing_claims[locator] for locator in task["declared_output_locators"]]
    aggregate["output_locator_ids"] = copy.deepcopy(task["declared_output_locators"])
    aggregate["producer_command_ids"] = sorted(set(
        command for row in claims for command in row["producer_command_ids"]
    ))
    aggregate["predicate_parameters"]["required_claim_ids"] = sorted(
        row["claim_id"] for row in claims
    )
    proof["done_claims"] = [*claims, aggregate]

    manifest = _case_manifest(generation["proof_cases"], "V1-100")
    family = next(
        row for row in proof["universal_case_families"]
        if row["family_id"] == "U04-OUTPUT"
    )
    _V32._V31._V30._V29._regenerate_family_cases(
        "V1-100", family, manifest, task["declared_output_locators"]
    )
    for case in manifest["cases"]:
        case["evidence_output_locator_ids"] = copy.deepcopy(
            task["declared_output_locators"]
        )
    for case in proof["domain_failure_cases"]:
        case["evidence_output_locator_ids"] = copy.deepcopy(
            task["declared_output_locators"]
        )

    task["evidence_requirements"] = [
        *(row["summary"] for row in claims),
        aggregate["summary"],
    ]
    evidence = _evidence_contract(generation["evidence"], "V1-100")
    old_requirements = {
        row["claim_id"]: row for row in evidence["task_specific_requirements"]
    }
    tree_requirement = next(
        row for row in evidence["task_specific_requirements"]
        if row["artifact_validators"]
        and row["artifact_validators"][0]["content_contract_kind"] == "TREE"
    )
    requirements: list[dict[str, Any]] = []
    artifacts: list[dict[str, Any]] = []
    for index, output_claim in enumerate(claims):
        requirement = copy.deepcopy(
            old_requirements.get(output_claim["claim_id"], tree_requirement)
        )
        parameters = output_claim["predicate_parameters"]
        artifact = {
            "locator": output_claim["output_locator_ids"][0],
            "content_contract_kind": "TREE",
            "schema_id": None,
            "predicate_module_id": "DECLARED_TREE_OUTPUT_V1",
            "predicate_parameters_sha256": hashlib.sha256(
                _json_bytes(parameters, canonical=True)
            ).hexdigest(),
            "validator_command_id": "V1-100.domain_validator.0",
        }
        if output_claim["claim_id"] in old_requirements:
            artifact = copy.deepcopy(requirement["artifact_validators"][0])
        requirement.update({
            "id": f"V1-100.claim-validator.{index}",
            "claim_id": output_claim["claim_id"],
            "ordered_command_ids": copy.deepcopy(output_claim["producer_command_ids"]),
            "artifact_validators": [copy.deepcopy(artifact)],
            "pass_predicate": {
                "predicate_id": output_claim["predicate_module_id"],
                "predicate_parameters": copy.deepcopy(parameters),
                "expected_verdict": "PASS",
                "producer_verdict_visible": False,
            },
        })
        requirements.append(requirement)
        artifacts.append(artifact)
    aggregate_requirement = copy.deepcopy(old_requirements[aggregate["claim_id"]])
    aggregate_requirement.update({
        "id": f"V1-100.claim-validator.{len(claims)}",
        "claim_id": aggregate["claim_id"],
        "ordered_command_ids": copy.deepcopy(aggregate["producer_command_ids"]),
        "artifact_validators": [],
        "pass_predicate": {
            "predicate_id": "TASK_AGGREGATE_V1",
            "predicate_parameters": copy.deepcopy(aggregate["predicate_parameters"]),
            "expected_verdict": "PASS",
            "producer_verdict_visible": False,
        },
    })
    requirements.append(aggregate_requirement)
    evidence["claim_ids"] = [*(row["claim_id"] for row in claims), aggregate["claim_id"]]
    evidence["evidence_requirements"] = copy.deepcopy(task["evidence_requirements"])
    evidence["task_specific_requirements"] = requirements
    dispatch = evidence["validator_dispatch"]
    dispatch["artifact_contracts"] = artifacts
    dispatch["pass_predicate"]["required_claim_ids"] = copy.deepcopy(
        evidence["claim_ids"]
    )

    catalog = generation["local_output_catalog"]
    if any(
        row["task_id"] == "V1-100" and row["locator"] == WORKFLOW_TESTS
        for row in catalog["rows"]
    ):
        raise ValidationFailure("V32 local-output catalog already owns workflow tests")
    catalog["rows"].append({
        "task_id": "V1-100",
        "locator": WORKFLOW_TESTS,
        "locator_kind": "LOCAL_TREE",
        "content_contract_kind": "TREE",
        "schema_id": None,
        "availability_phase": "implementation",
    })
    catalog["rows"].sort(
        key=lambda row: (row["task_id"].encode(), row["locator"].encode())
    )
    if "row_count" in catalog:
        catalog["row_count"] = len(catalog["rows"])


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    node_ids = {row["node_id"] for row in nodes}
    if source not in node_ids:
        raise ValidationFailure("V33 invalidation source is absent")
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
    generation = _replace(copy.deepcopy(_V32.load_generation(root)))
    generation["generation"] = "product-orchestration-v33"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v33",
        "generation": "product-orchestration-v33",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v33",
        "generation": "product-orchestration-v33",
    })
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v32"
    generation["evidence"]["schema"] = "tetra.v1.roadmap.evidence-contracts.v32"
    generation["proof_modules"]["schema"] = "tetra.v1.roadmap.proof-registry.v33"
    generation["proof_cases"]["schema"] = (
        "tetra.v1.roadmap.proof-case-manifest.v33"
    )
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v33",
        "generation": "product-orchestration-v33",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v32",
        "generation": "product-orchestration-v33",
    })
    _repair_v1_100_workflow_test_ownership(generation)
    _V32._V31._V30._V29._V28._V27._repair_domain_fixture_baselines(generation)
    _V32._V31._V30._V29._V28._V27._V26._V25._V24._V23._V22._V21._recompute_proof_closure(
        generation
    )
    _V32._V31._V30._V29._V28._V27._close_dispatch_proof_hashes(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    source = "V1-100#implementation"
    invalidated = _descendants(nodes, edges, order, source)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v35",
        "generation": "product-orchestration-v33",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "V1_100_WORKFLOW_TEST_OWNERSHIP_REPAIR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": source,
            "next_ready_phase_id": source,
            "reason": "V1_100_PIN_REFRESH_REQUIRES_OWNED_INTEGRATION_TEST_UPDATE",
            "observed_failure_code": "STALE_WORKFLOW_PIN_TEST_OWNERSHIP",
            "mismatched_task_id": "V1-100",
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
    if hashlib.sha256((root / V32_POINTER).read_bytes()).hexdigest() != V32_POINTER_SHA256:
        raise ValidationFailure("immutable Product V32 predecessor drift")
    _V32.validate_generation(root, _V32.load_generation(root))
    if generation.get("generation") != "product-orchestration-v33":
        raise ValidationFailure("V33 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v33",
        "task_io": "tetra.v1.roadmap.task-io.v33",
        "capabilities": "tetra.v1.external-capabilities.v32",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v32",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v33",
        "proof_cases": "tetra.v1.roadmap.proof-case-manifest.v33",
        "coverage": "tetra.v1.roadmap.coverage.v33",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v32",
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V33 {key} schema mismatch")
    mismatches = _V32._V31._V30._V29._V28._V27._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V33 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [path for path in _V32.OUTPUT_ORDER[:-1] if path in encoded]
    if stale:
        raise ValidationFailure("stale V32 authority locator remains: " + ", ".join(stale))
    for task_row in generation["task_io"]["tasks"]:
        command = next(
            row for row in task_row["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task_row["task_id"]):
            raise ValidationFailure(f"{task_row['task_id']} active authority binding is stale")

    task = _task(generation["task_io"], "V1-100")
    path_row = next(row for row in task["paths"] if row["locator"] == WORKFLOW_TESTS)
    if path_row != {
        "locator": WORKFLOW_TESTS,
        "kind": "directory",
        "role": "existing_modify",
        "scope": "recursive",
        "access": "read_write",
        "producer": "authority-baseline",
        "baseline_producer": "authority-baseline",
        "output_owner": "V1-100",
        "producer_closure": ["authority-baseline", "V1-100"],
        "baseline_state": "must_exist",
        "digest_rule": "canonical-tree-sha256",
        "availability_phase": "implementation",
        "consumption_phase": "implementation",
    }:
        raise ValidationFailure("V1-100 workflow-test path ownership mismatch")
    if task["declared_output_locators"].count(WORKFLOW_TESTS) != 1:
        raise ValidationFailure("V1-100 workflow-test declared output mismatch")
    edges = [
        row for row in task["command_output_edges"] if row["locator"] == WORKFLOW_TESTS
    ]
    if edges != [{
        "locator": WORKFLOW_TESTS,
        "producer_command_id": "V1-100.implementation_producer.0",
        "transform_index": 0,
        "publication_boundary": "PRIVATE_STAGE_BEFORE_INTEGRATION",
    }]:
        raise ValidationFailure("V1-100 workflow-test producer edge mismatch")
    graph_row = _graph_task(generation["task_graph"], "V1-100")
    if graph_row["authored_task_detail"]["files"].count(f"E:{WORKFLOW_TESTS}") != 1:
        raise ValidationFailure("V1-100 authored workflow-test ownership mismatch")

    actionlint = next(row for row in task["commands"] if row["id"] == "V1-100.tdd.4")
    if (
        actionlint["argv"] != ["${TETRA_ACTIONLINT}"]
        or actionlint["environment_refs"] != ["TETRA_ACTIONLINT"]
        or actionlint["execution_phase"] != "evidence"
    ):
        raise ValidationFailure("V1-100 pinned actionlint binding regressed")
    proof = _proof_contract(generation["proof_modules"], "V1-100")
    output_claims = [
        row for row in proof["done_claims"] if row["claim_kind"] == "DECLARED_OUTPUT"
    ]
    if [row["output_locator_ids"][0] for row in output_claims] != task[
        "declared_output_locators"
    ]:
        raise ValidationFailure("V1-100 declared output proof closure mismatch")
    family = next(
        row for row in proof["universal_case_families"]
        if row["family_id"] == "U04-OUTPUT"
    )
    if family["selector_ids"] != task["declared_output_locators"]:
        raise ValidationFailure("V1-100 output mutation family is stale")
    catalog_rows = [
        row for row in generation["local_output_catalog"]["rows"]
        if row["task_id"] == "V1-100" and row["locator"] == WORKFLOW_TESTS
    ]
    if len(catalog_rows) != 1 or catalog_rows[0]["content_contract_kind"] != "TREE":
        raise ValidationFailure("V1-100 workflow-test local output catalog mismatch")

    nodes, phase_edges, order = _PHASE_PROJECTION(generation["task_graph"])
    source = "V1-100#implementation"
    descendants = _descendants(nodes, phase_edges, order, source)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation["phase_nodes"] != nodes
        or invalidation["phase_edges"] != phase_edges
        or invalidation["phase_topological_order"] != order
        or invalidation["phase_cycle_count"] != 0
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != source
        or successor.get("next_ready_phase_id") != source
        or successor.get("observed_failure_code")
        != "STALE_WORKFLOW_PIN_TEST_OWNERSHIP"
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V33 successor invalidation closure mismatch")
    for retained in (
        "V1-000#implementation",
        "V1-003#implementation",
        "V1-101#implementation",
        "V1-004#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V33 invalidates valid predecessor {retained}")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": ["V1-100#implementation"],
        "waiting_external_capabilities": [
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _DIGESTS.CAPABILITY_V2,
            "CAP-SURFACE-INPUT-SNAPSHOT-V1",
        ],
        "proof_ref_mismatch_count": len(
            _V32._V31._V30._V29._V28._V27._proof_ref_mismatches(generation)
        ),
        "workflow_test_output_owner": "V1-100",
        "authority_repair_owner_task_id": "V1-100",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V33 V1-100 workflow-test ownership repair\n\n"
        "V33 preserves immutable V32, the acquire-validated bootstrap trust "
        "boundary, the pinned evidence-only actionlint binding, and every "
        "completed predecessor implementation. V32 required V1-100 to replace "
        "forbidden floating workflow, Action, tool and runner identities while "
        "declaring the integration tests that encode those identities read-only. "
        "V33 assigns that existing test tree to V1-100 as a recursive "
        "implementation output, adds the exact producer edge and proof/mutation "
        "closure, recomputes every dependent authority digest, and invalidates "
        "only the descendant closure from `V1-100#implementation`. No product "
        "evidence is reused and no compatibility sentinel is admitted.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v34",
        "generation": "product-orchestration-v33",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v32",
        "generation": "product-orchestration-v33",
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
        "schema": "tetra.v1.roadmap.generation-closure.v31",
        "generation": "product-orchestration-v33",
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
        b"tetra-product-orchestration-v33\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "V1-100",
        "authority_repair_ready_phase_id": "V1-100#implementation",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_evidence_reusable": False,
    })
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v36",
        "manifest_version": 33,
        "generation": "product-orchestration-v33",
        "active": True,
        "predecessor": {
            "path": V32_POINTER,
            "sha256": V32_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V33 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V33 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V33 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V33 active manifest is not canonical JSON")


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
                "authoritative V33 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V33 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v33-stage-", dir=root))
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
            raise ValidationFailure("published V33 member differs: " + ", ".join(stale))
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
        description="Product Orchestration V33 V1-100 workflow-test owner renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError) as error:
        print(f"product-orchestration-v33: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
