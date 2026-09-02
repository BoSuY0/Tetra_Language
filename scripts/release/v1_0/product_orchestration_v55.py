#!/usr/bin/env python3
"""Publish V55 with an owned V1-023I owner-return integration gate."""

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
    """The V55 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V54_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v54.py"
V54_POINTER = "docs/contracts/release/v1-authority-manifest.v54.json"
V54_POINTER_SHA256 = (
    "2a5347ae55826cc856ef7c577607f6c950006c7a1154f70bf43f8046afafcb95"
)
TASK_ID = "V1-023I"
SOURCE_PHASE = "V1-023I#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
IMPLEMENTATION_PRODUCER_ID = "V1-023I.implementation_producer.0"
INTEGRATION_COMMAND_ID = "V1-023I.integration.0"
GATE_PATH = "scripts/release/memory/memory-core-v2-gate.sh"
TEST_PATH = "compiler/tests/memory/memory_core_v2_gate_test.go"
ASSIGNED_OUTPUTS = (GATE_PATH, TEST_PATH)
FIXTURE_PATH = "compiler/tests/fixtures/memory_owner_return_v1.tetra"
NEGATIVE_ROW = (
    "Reject a Memory Core v2 gate that ignores, substitutes or fails to execute "
    "the exact V1-023I owner-return fixture under the authenticated runtime."
)
SUCCESSOR_PATH = "docs/architecture/memory_owner_fixture_gate_successor_v1.md"


def _load_v54_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v54_for_v55", V54_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V54 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V54 = _load_v54_module()
_BASE = _V54._BASE
_PHASE_PROJECTION = _V54._PHASE_PROJECTION
_DIGESTS = _V54._DIGESTS

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v55.json",
    "docs/contracts/release/v1-roadmap-task-io.v55.json",
    "docs/contracts/release/v1-external-capabilities.v54.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v54.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v55.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v55.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v55.json",
    "docs/contracts/release/v1-roadmap-coverage.v55.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v54.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v55.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v54.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v53.json",
    (
        "docs/plans/2026-08-12-tetra-v1-product-orchestration-v55-"
        "v1-023i-owner-fixture-gate.md"
    ),
    "docs/contracts/release/v1-authority-manifest.v55.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V54_POINTER,
    "scripts/release/v1_0/product_orchestration_v54.py",
    "scripts/release/v1_0/validate-v1-roadmap-v54.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v54_v1_023a_contract_runner_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v55.py",
    "scripts/release/v1_0/validate-v1-roadmap-v55.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v55_v1_023i_owner_fixture_gate_successor_test.py"
    ),
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v55-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V54.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V54._json_bytes(value, canonical=canonical)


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
        ("product-orchestration-v54", "product-orchestration-v55"),
        ("tetra.v1.roadmap.task-graph.v54", "tetra.v1.roadmap.task-graph.v55"),
        ("tetra.v1.roadmap.task-io.v54", "tetra.v1.roadmap.task-io.v55"),
        ("tetra.v1.external-capabilities.v53", "tetra.v1.external-capabilities.v54"),
        (
            "tetra.v1.roadmap.evidence-contracts.v53",
            "tetra.v1.roadmap.evidence-contracts.v54",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v54",
            "tetra.v1.roadmap.proof-registry.v55",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v54",
            "tetra.v1.roadmap.proof-case-manifest.v55",
        ),
        ("tetra.v1.invalidation-graph.v56", "tetra.v1.invalidation-graph.v57"),
        ("tetra.v1.roadmap.coverage.v54", "tetra.v1.roadmap.coverage.v55"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v53",
            "tetra.v1.roadmap.local-output-contract-catalog.v54",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v53",
            "tetra.v1.roadmap.output-content-registry.v54",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v52",
            "tetra.v1.roadmap.generation-closure.v53",
        ),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any], task_id: str = TASK_ID) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _graph_task(container: dict[str, Any], task_id: str = TASK_ID) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    if source not in {row["node_id"] for row in nodes}:
        raise ValidationFailure("V55 invalidation source is absent")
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
        "--proof-cases", OUTPUT_ORDER[5],
        "--task", task_id,
        "--case", "${TETRA_FAILURE_CASE_ID}",
        "--private-stage", "${TETRA_PRIVATE_STAGE}",
        "--capability-receipt-root", "${TETRA_CAPABILITY_RECEIPT_ROOT}",
        "--raw-result", "${TETRA_MUTATION_RESULT}",
    ]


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
            raise ValidationFailure(f"{task['task_id']} active mutation authority is stale")
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(f"{task['task_id']} product runner owner path drifted")
        for locator in _BASE.EXECUTOR_PATHS:
            row = paths[locator]
            if (
                row["access"] != "read"
                or row["producer"] != "WK-EXE-02"
                or row["baseline_producer"] != "WK-EXE-02"
                or row.get("output_owner") is not None
            ):
                raise ValidationFailure(
                    f"{task['task_id']} product runner ownership binding is invalid"
                )


def _existing_file_output(locator: str) -> dict[str, Any]:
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


def _new_file_output(locator: str) -> dict[str, Any]:
    return {
        "locator": locator,
        "kind": "file",
        "role": "new",
        "scope": "exact",
        "access": "write",
        "producer": TASK_ID,
        "baseline_producer": None,
        "output_owner": TASK_ID,
        "producer_closure": [TASK_ID],
        "baseline_state": "must_be_absent",
        "digest_rule": "sha256-exact-bytes",
        "availability_phase": "implementation",
        "consumption_phase": "implementation",
    }


def _output_edge(locator: str) -> dict[str, Any]:
    return {
        "locator": locator,
        "producer_command_id": IMPLEMENTATION_PRODUCER_ID,
        "transform_index": 0,
        "publication_boundary": "PRIVATE_STAGE_BEFORE_INTEGRATION",
    }


def _catalog_row(locator: str) -> dict[str, Any]:
    return {
        "task_id": TASK_ID,
        "locator": locator,
        "locator_kind": "LOCAL_FILE",
        "content_contract_kind": "BYTES",
        "schema_id": None,
        "availability_phase": "implementation",
    }


def _repair_v1_023i_gate(generation: dict[str, Any]) -> None:
    graph = _graph_task(generation["task_graph"])
    detail = graph["authored_task_detail"]
    authored = detail["files"]
    additions = ("E:" + GATE_PATH, "N:" + TEST_PATH)
    if any(row in authored for row in additions):
        raise ValidationFailure("V54 already assigns the V1-023I fixture gate")
    marker = "N:compiler/tests/memory/memory_language_runtime_v1_test.go"
    marker_index = authored.index(marker)
    authored[marker_index:marker_index] = list(additions)

    implementation = detail["implement"][2]
    gate_sentence = (
        " The exact integration gate must validate, build and execute "
        f"{FIXTURE_PATH} with MemoryRuntimeV2 and must preserve its raw "
        "stdout, stderr and exit status; accepting or ignoring the argument "
        "without execution is forbidden."
    )
    if gate_sentence.strip() in implementation:
        raise ValidationFailure("V54 already contains the owner-fixture gate contract")
    detail["implement"][2] = implementation + gate_sentence

    task = _io_task(generation["task_io"])
    paths = {row["locator"]: row for row in task["paths"]}
    gate = paths.get(GATE_PATH)
    if gate is None or (
        gate["access"] != "read"
        or gate.get("output_owner") is not None
        or gate["scope"] != "exact"
    ):
        raise ValidationFailure("V54 Memory Core gate read boundary drifted")
    if TEST_PATH in paths:
        raise ValidationFailure("V54 already owns the V1-023I gate test")
    task["paths"] = [
        _existing_file_output(GATE_PATH) if row["locator"] == GATE_PATH else row
        for row in task["paths"]
    ]
    task["paths"].append(_new_file_output(TEST_PATH))
    task["paths"].sort(key=lambda row: row["locator"].encode())
    task["command_output_edges"].extend(
        _output_edge(locator) for locator in ASSIGNED_OUTPUTS
    )
    task["command_output_edges"].sort(key=lambda row: row["locator"].encode())
    task["declared_output_locators"] = sorted(
        [*task["declared_output_locators"], *ASSIGNED_OUTPUTS], key=str.encode
    )
    if NEGATIVE_ROW not in task["negative_tests"]:
        task["negative_tests"].append(NEGATIVE_ROW)

    integration = next(
        row for row in task["commands"] if row["id"] == INTEGRATION_COMMAND_ID
    )
    if integration.get("argv") != [
        "bash", GATE_PATH, "--report-dir", "${TETRA_REPORT}",
        "--fixture", FIXTURE_PATH,
    ]:
        raise ValidationFailure("V54 V1-023I owner-fixture command ABI drifted")


def _repair_v1_023i_proof_output_closure(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"])
    outputs = task["declared_output_locators"]
    proof = next(
        row for row in generation["proof_modules"]["proof_contracts"]
        if row["task_id"] == TASK_ID
    )
    existing_claims = {
        row["output_locator_ids"][0]: row
        for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
    }
    missing = [locator for locator in outputs if locator not in existing_claims]
    if missing != sorted(ASSIGNED_OUTPUTS, key=str.encode):
        raise ValidationFailure(f"V54 V1-023I missing output closure is not exact: {missing}")
    bytes_template = next(
        row for row in existing_claims.values()
        if row["predicate_module_id"] == "DECLARED_BYTES_OUTPUT_V1"
    )
    for locator in missing:
        summary = f"Exact declared output {locator} is valid and producer-bound."
        claim = copy.deepcopy(bytes_template)
        claim.update({
            "claim_id": (
                f"TASK.{TASK_ID}.OUTPUT."
                + hashlib.sha256(locator.encode("utf-8")).hexdigest()
            ),
            "summary": summary,
            "provenance_text_sha256": hashlib.sha256(
                summary.encode("utf-8")
            ).hexdigest(),
            "producer_command_ids": [IMPLEMENTATION_PRODUCER_ID],
            "output_locator_ids": [locator],
            "predicate_module_id": "DECLARED_BYTES_OUTPUT_V1",
            "predicate_parameters": {
                "digest_rule": "sha256-exact-bytes",
                "locator": locator,
                "producer_command_id": IMPLEMENTATION_PRODUCER_ID,
            },
        })
        existing_claims[locator] = claim

    claims = [existing_claims[locator] for locator in outputs]
    aggregate = copy.deepcopy(next(
        row for row in proof["done_claims"] if row["claim_kind"] == "TASK_AGGREGATE"
    ))
    aggregate["output_locator_ids"] = copy.deepcopy(outputs)
    aggregate["producer_command_ids"] = sorted(set(
        command for row in claims for command in row["producer_command_ids"]
    ))
    aggregate["predicate_parameters"]["required_claim_ids"] = sorted(
        row["claim_id"] for row in claims
    )
    proof["done_claims"] = [*claims, aggregate]

    manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == TASK_ID
    )
    family = next(
        row for row in proof["universal_case_families"]
        if row["family_id"] == "U04-OUTPUT"
    )
    _V54._regenerate_family_cases(TASK_ID, family, manifest, outputs)
    for case in manifest["cases"]:
        case["evidence_output_locator_ids"] = copy.deepcopy(outputs)
    for case in proof["domain_failure_cases"]:
        case["evidence_output_locator_ids"] = copy.deepcopy(outputs)

    task["evidence_requirements"] = [
        *(row["summary"] for row in claims), aggregate["summary"]
    ]
    evidence = next(
        row for row in generation["evidence"]["contracts"]
        if row["task_id"] == TASK_ID
    )
    old_requirements = {
        row["claim_id"]: row for row in evidence["task_specific_requirements"]
    }
    bytes_requirement = next(
        row for row in evidence["task_specific_requirements"]
        if row["artifact_validators"]
        and row["artifact_validators"][0]["content_contract_kind"] == "BYTES"
    )
    requirements: list[dict[str, Any]] = []
    artifacts: list[dict[str, Any]] = []
    for index, output_claim in enumerate(claims):
        requirement = copy.deepcopy(
            old_requirements.get(output_claim["claim_id"], bytes_requirement)
        )
        parameters = output_claim["predicate_parameters"]
        locator = output_claim["output_locator_ids"][0]
        if output_claim["claim_id"] in old_requirements:
            artifact = copy.deepcopy(requirement["artifact_validators"][0])
        else:
            artifact = {
                "locator": locator,
                "content_contract_kind": "BYTES",
                "schema_id": None,
                "predicate_module_id": "DECLARED_BYTES_OUTPUT_V1",
                "predicate_parameters_sha256": hashlib.sha256(
                    _json_bytes(parameters, canonical=True)
                ).hexdigest(),
                "validator_command_id": f"{TASK_ID}.domain_validator.0",
            }
        requirement.update({
            "id": f"{TASK_ID}.claim-validator.{index}",
            "claim_id": output_claim["claim_id"],
            "ordered_command_ids": copy.deepcopy(
                output_claim["producer_command_ids"]
            ),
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
        "id": f"{TASK_ID}.claim-validator.{len(claims)}",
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
    evidence["claim_ids"] = [
        *(row["claim_id"] for row in claims), aggregate["claim_id"]
    ]
    evidence["evidence_requirements"] = copy.deepcopy(task["evidence_requirements"])
    evidence["task_specific_requirements"] = requirements
    dispatch = evidence["validator_dispatch"]
    dispatch["artifact_contracts"] = artifacts
    dispatch["pass_predicate"]["required_claim_ids"] = copy.deepcopy(
        evidence["claim_ids"]
    )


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
        raise ValidationFailure("V55 proof/case task closure mismatch")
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
            raise ValidationFailure(f"{task_id} V55 proof digest closure mismatch")
        total += len(manifest["cases"])
    expected_total = 28603 + 3 * len(ASSIGNED_OUTPUTS)
    if total != expected_total or generation["proof_cases"]["expanded_case_count"] != total:
        raise ValidationFailure(
            f"V55 expanded proof-case count is {total}, want {expected_total}"
        )


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V54.load_generation(root)
    _V54.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v55"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v55",
        "generation": "product-orchestration-v55",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v55",
        "generation": "product-orchestration-v55",
    })
    generation["capabilities"].update({
        "schema": "tetra.v1.external-capabilities.v54",
        "generation": "product-orchestration-v55",
    })
    generation["evidence"].update({
        "schema": "tetra.v1.roadmap.evidence-contracts.v54",
        "generation": "product-orchestration-v55",
    })
    generation["proof_modules"].update({
        "schema": "tetra.v1.roadmap.proof-registry.v55",
        "generation": "product-orchestration-v55",
    })
    generation["proof_cases"].update({
        "schema": "tetra.v1.roadmap.proof-case-manifest.v55",
        "generation": "product-orchestration-v55",
    })
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v55",
        "generation": "product-orchestration-v55",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v54",
        "generation": "product-orchestration-v55",
    })
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V55 versioned selector refresh is incomplete")
    _repair_v1_023i_gate(generation)
    _repair_v1_023i_proof_output_closure(generation)
    _V54._refresh_local_output_catalog(generation)
    _BASE._recompute_proof_closure(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v57",
        "generation": "product-orchestration-v55",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "V1_023I_OWNER_FIXTURE_GATE_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_023I_OWNER_FIXTURE_GATE_UNOWNED",
            "observed_failure_code": "V1_023I_INTEGRATION_UNKNOWN_FIXTURE_OPTION",
            "mismatched_task_id": TASK_ID,
            "mismatched_command_ids": [INTEGRATION_COMMAND_ID],
            "assigned_output_locators": list(ASSIGNED_OUTPUTS),
            "repaired_contract_fields": [
                "owner_fixture_gate_ownership",
                "owner_fixture_negative_test_ownership",
                "owner_fixture_execution_contract",
            ],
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
        "native_authority": manifest["native_authority"],
        "transition_policy": manifest["transition_policy"],
        "promotion_policy": manifest["promotion_policy"],
    }


def _validate_v1_023i_gate(generation: dict[str, Any]) -> None:
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    for authored in ("E:" + GATE_PATH, "N:" + TEST_PATH):
        if detail["files"].count(authored) != 1:
            raise ValidationFailure(f"V55 authored gate ownership drifted: {authored}")
    implementation = detail["implement"][2]
    for phrase in (FIXTURE_PATH, "preserve its raw stdout, stderr and exit status"):
        if phrase not in implementation:
            raise ValidationFailure(f"V55 owner-fixture execution contract lacks {phrase}")

    task = _io_task(generation["task_io"])
    paths = {row["locator"]: row for row in task["paths"]}
    expected_paths = {
        GATE_PATH: _existing_file_output(GATE_PATH),
        TEST_PATH: _new_file_output(TEST_PATH),
    }
    edges = {row["locator"]: row for row in task["command_output_edges"]}
    catalog = {
        row["locator"]: row
        for row in generation["local_output_catalog"]["rows"]
        if row["task_id"] == TASK_ID
    }
    for locator in ASSIGNED_OUTPUTS:
        if (
            paths.get(locator) != expected_paths[locator]
            or edges.get(locator) != _output_edge(locator)
            or catalog.get(locator) != _catalog_row(locator)
            or task["declared_output_locators"].count(locator) != 1
            or (
                f"Exact declared output {locator} is valid and producer-bound."
                not in task["evidence_requirements"]
            )
        ):
            raise ValidationFailure(f"V55 fixture-gate ownership drifted: {locator}")
    if task["declared_output_locators"] != sorted(
        task["declared_output_locators"], key=str.encode
    ):
        raise ValidationFailure("V55 V1-023I output locators are not sorted")
    if NEGATIVE_ROW not in task["negative_tests"]:
        raise ValidationFailure("V55 owner-fixture negative row is absent")
    integration = next(
        row for row in task["commands"] if row["id"] == INTEGRATION_COMMAND_ID
    )
    if integration.get("argv") != [
        "bash", GATE_PATH, "--report-dir", "${TETRA_REPORT}",
        "--fixture", FIXTURE_PATH,
    ]:
        raise ValidationFailure("V55 changed the V1-023I integration ABI")

    proof = next(
        row for row in generation["proof_modules"]["proof_contracts"]
        if row["task_id"] == TASK_ID
    )
    output_claims = [
        row["output_locator_ids"][0]
        for row in proof["done_claims"] if row["claim_kind"] == "DECLARED_OUTPUT"
    ]
    if output_claims != task["declared_output_locators"]:
        raise ValidationFailure("V55 V1-023I output proof closure is stale")
    family = next(
        row for row in proof["universal_case_families"]
        if row["family_id"] == "U04-OUTPUT"
    )
    if family["selector_ids"] != task["declared_output_locators"]:
        raise ValidationFailure("V55 V1-023I output mutation closure is stale")
    evidence = next(
        row for row in generation["evidence"]["contracts"]
        if row["task_id"] == TASK_ID
    )
    artifact_locators = [
        row["locator"] for row in evidence["validator_dispatch"]["artifact_contracts"]
    ]
    if any(locator not in artifact_locators for locator in ASSIGNED_OUTPUTS):
        raise ValidationFailure("V55 V1-023I evidence artifact closure is stale")

    earlier = _io_task(generation["task_io"], "V1-012")
    earlier_gate = next(row for row in earlier["paths"] if row["locator"] == GATE_PATH)
    if (
        earlier_gate["access"] != "read"
        or earlier_gate["producer_closure"] != ["authority-baseline"]
        or earlier_gate.get("output_owner") is not None
    ):
        raise ValidationFailure("V55 retroactively changed the earlier V1-012 gate input")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V54_POINTER).read_bytes()).hexdigest() != V54_POINTER_SHA256:
        raise ValidationFailure("immutable Product V54 predecessor drift")
    if generation.get("generation") != "product-orchestration-v55":
        raise ValidationFailure("V55 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v55",
        "task_io": "tetra.v1.roadmap.task-io.v55",
        "capabilities": "tetra.v1.external-capabilities.v54",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v54",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v55",
        "proof_cases": "tetra.v1.roadmap.proof-case-manifest.v55",
        "coverage": "tetra.v1.roadmap.coverage.v55",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v54",
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V55 {key} schema mismatch")
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V55 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    _validate_proof_digests(generation)
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V55 proof-reference closure mismatch: "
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
                f"{evidence['task_id']} V55 evidence dispatch proof hash mismatch"
            )
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old for old, new in zip(_V54.OUTPUT_ORDER, OUTPUT_ORDER, strict=True)
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure("stale V54 authority locator remains: " + ", ".join(stale))
    _validate_runner_ownership(generation)
    _V54._validate_v1_023a_contract(generation)
    _V54._V53._validate_focused_test_ownership(generation)
    _V54._V53._V52._validate_repair(generation)
    _V54._V53._V52._V51._V50._V49._V48._validate_v1_041v_runtime_harness(
        root, generation
    )
    _validate_v1_023i_gate(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v57"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "V1_023I_OWNER_FIXTURE_GATE_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason") != "V1_023I_OWNER_FIXTURE_GATE_UNOWNED"
        or successor.get("observed_failure_code")
        != "V1_023I_INTEGRATION_UNKNOWN_FIXTURE_OPTION"
        or successor.get("mismatched_task_id") != TASK_ID
        or successor.get("mismatched_command_ids") != [INTEGRATION_COMMAND_ID]
        or successor.get("assigned_output_locators") != list(ASSIGNED_OUTPUTS)
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable") is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V55 successor invalidation closure mismatch")
    for retained in (
        "V1-012#implementation", "V1-021#implementation",
        "V1-022#implementation", "V1-023A#implementation",
        "V1-023B#implementation", "V1-033#implementation",
        "V1-041#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V55 invalidated retained phase {retained}")


def validate_predecessor(root: Path) -> None:
    if hashlib.sha256((root / V54_POINTER).read_bytes()).hexdigest() != V54_POINTER_SHA256:
        raise ValidationFailure("immutable Product V54 predecessor drift")
    _V54.validate_generation(root, _V54.load_generation(root))


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "waiting_external_capabilities": [
            _V54._V53._V52._V51._V50._V49._V48.CAPABILITY_ID,
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _DIGESTS.CAPABILITY_V2,
            "CAP-SURFACE-INPUT-SNAPSHOT-V1",
        ],
        "proof_ref_mismatch_count": len(_BASE._proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "v1_023i_owner_fixture_gate_output_count": len(ASSIGNED_OUTPUTS),
        "expanded_proof_case_count": generation["proof_cases"]["expanded_case_count"],
        "invalidated_phase_count": len(invalidated),
        "authority_repair_owner_task_id": "V1-100",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable": True,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V55 V1-023I owner-fixture gate repair\n\n"
        "V55 preserves immutable V54, bootstrap trust and every completed "
        "predecessor implementation. V54 requires the Memory Core v2 gate to "
        "receive the exact owner-return fixture while granting V1-023I only "
        "read access to a script that rejects that argument. V55 assigns the "
        "existing gate and one exact RED/negative test to V1-023I, freezes real "
        "fixture build and execution with raw result capture, refreshes every "
        "selector and dependent proof digest, and invalidates exactly the "
        "descendants of `V1-023I#implementation`. It adds no ignored option, "
        "compatibility fallback, simulated provider, stale evidence restamp or "
        "Kernel execution claim.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v55",
        "generation": "product-orchestration-v55",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v54",
        "generation": "product-orchestration-v55",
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
        "schema": "tetra.v1.roadmap.generation-closure.v53",
        "generation": "product-orchestration-v55",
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
        b"tetra-product-orchestration-v55\0"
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
        "schema": "tetra.v1.authority-manifest.v55",
        "manifest_version": 55,
        "generation": "product-orchestration-v55",
        "active": True,
        "predecessor": {
            "path": V54_POINTER,
            "sha256": V54_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V55 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V55 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V55 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V55 active manifest is not canonical JSON")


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
                "authoritative V55 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V55 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v55-stage-", dir=root))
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
            raise ValidationFailure("published V55 member differs: " + ", ".join(stale))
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
        description="Product Orchestration V55 V1-023I owner-fixture renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError) as error:
        print(f"product-orchestration-v55: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
