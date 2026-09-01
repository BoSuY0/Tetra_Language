#!/usr/bin/env python3
"""Publish V46 with executable V1-076A producer-phase ownership."""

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
    """The V46 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V45_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v45.py"
V45_POINTER = "docs/contracts/release/v1-authority-manifest.v45.json"
V45_POINTER_SHA256 = (
    "517180a1ffc7fcae91ad29e1f9afcd57a7f7ee5e7f778afe88aceeccf4bcd13f"
)
TASK_ID = "V1-076A"
SOURCE_PHASE = "V1-076A#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
IMPLEMENTATION_PRODUCER = "V1-076A.implementation_producer.0"
GENERATOR_PRODUCER = "V1-076A.tdd.1"
SUCCESSOR_PATH = (
    "docs/architecture/surface_text_inputs_producer_successor_v1.md"
)
IMPLEMENTATION_LOCATORS = (
    "compiler/internal/surfacetextabi",
    "compiler/internal/surfacetextabi/generate.go",
    "compiler/internal/surfacetextabi/generate_test.go",
    "tools/cmd/generate-surface-text-v1",
    "tools/cmd/generate-surface-text-v1/main.go",
    "tools/cmd/generate-surface-text-v1/main_test.go",
    "tools/cmd/validate-surface-text-inputs",
    "tools/cmd/validate-surface-text-inputs/main.go",
)
GENERATOR_LOCATORS = (
    "compiler/internal/runtimeabi/surface_text_v1.go",
    "compiler/internal/surfaceassets/text",
    "compiler/internal/surfaceassets/text/dejavu_sans_v1.ttf",
    "compiler/internal/surfaceassets/text/text-profile.v1.json",
    "compiler/internal/surfaceassets/text/unicode17_v1.bin",
    "compiler/tests/surface/testdata/text_v1",
    "compiler/tests/surface/testdata/text_v1/manifest.v1.json",
    "compiler/tests/surface/testdata/text_v1/oracle.v1.bin",
    "docs/contracts/surface/a11-text-ime-environment-profile.v1.json",
    "docs/contracts/surface/text-editing-physical-abi.v1.json",
    "docs/contracts/surface/web-semantic-mirror-physical-abi.v1.json",
)
MISPHASED_TREE_LOCATORS = (
    "compiler/internal/surfaceassets/text",
    "compiler/tests/surface/testdata/text_v1",
)


def _load_v45_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v45_for_v46", V45_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V45 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V45 = _load_v45_module()
_BASE = _V45._V44
_PHASE_PROJECTION = _V45._PHASE_PROJECTION
_DIGESTS = _V45._DIGESTS

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v46.json",
    "docs/contracts/release/v1-roadmap-task-io.v46.json",
    "docs/contracts/release/v1-external-capabilities.v45.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v45.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v46.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v46.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v46.json",
    "docs/contracts/release/v1-roadmap-coverage.v46.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v45.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v46.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v45.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v44.json",
    (
        "docs/plans/2026-08-10-tetra-v1-product-orchestration-v46-"
        "v1-076a-producer.md"
    ),
    "docs/contracts/release/v1-authority-manifest.v46.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V45_POINTER,
    "scripts/release/v1_0/product_orchestration_v45.py",
    "scripts/release/v1_0/validate-v1-roadmap-v45.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v45_v1_041t_ownership_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v46.py",
    "scripts/release/v1_0/validate-v1-roadmap-v46.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v46_v1_076a_generation_successor_test.py"
    ),
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v46-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V45.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V45._json_bytes(value, canonical=canonical)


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
        ("product-orchestration-v45", "product-orchestration-v46"),
        ("tetra.v1.roadmap.task-graph.v45", "tetra.v1.roadmap.task-graph.v46"),
        ("tetra.v1.roadmap.task-io.v45", "tetra.v1.roadmap.task-io.v46"),
        ("tetra.v1.external-capabilities.v44", "tetra.v1.external-capabilities.v45"),
        (
            "tetra.v1.roadmap.evidence-contracts.v44",
            "tetra.v1.roadmap.evidence-contracts.v45",
        ),
        ("tetra.v1.roadmap.proof-registry.v45", "tetra.v1.roadmap.proof-registry.v46"),
        (
            "tetra.v1.roadmap.proof-case-manifest.v45",
            "tetra.v1.roadmap.proof-case-manifest.v46",
        ),
        ("tetra.v1.invalidation-graph.v47", "tetra.v1.invalidation-graph.v48"),
        ("tetra.v1.roadmap.coverage.v45", "tetra.v1.roadmap.coverage.v46"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v44",
            "tetra.v1.roadmap.local-output-contract-catalog.v45",
        ),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _task(container: dict[str, Any], task_id: str = TASK_ID) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _proof(container: dict[str, Any], task_id: str = TASK_ID) -> dict[str, Any]:
    return next(
        row for row in container["proof_contracts"]
        if row["task_id"] == task_id
    )


def _evidence(container: dict[str, Any], task_id: str = TASK_ID) -> dict[str, Any]:
    return next(row for row in container["contracts"] if row["task_id"] == task_id)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    node_ids = {row["node_id"] for row in nodes}
    if source not in node_ids:
        raise ValidationFailure("V46 invalidation source is absent")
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


def _proof_ref_mismatches(generation: dict[str, Any]) -> list[str]:
    return _V45._proof_ref_mismatches(generation)


def _selector_identity_issues(generation: dict[str, Any]) -> list[str]:
    return _V45._selector_identity_issues(generation)


def _mutation_argv(task_id: str) -> list[str]:
    return [
        "${TETRA_ROADMAP_EXEC}",
        "run-product-mutation-case",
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
        task_id = task["task_id"]
        command = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task_id):
            raise ValidationFailure(f"{task_id} active mutation authority is stale")
        paths = {row["locator"]: row for row in task["paths"]}
        if (
            _BASE.STALE_CORPUS_PATH in paths
            or not _BASE.EXECUTOR_PATHS.issubset(paths)
        ):
            raise ValidationFailure(f"{task_id} product runner owner path drifted")
        for locator in _BASE.EXECUTOR_PATHS:
            row = paths[locator]
            if (
                row["access"] != "read"
                or row["producer"] != "WK-EXE-02"
                or row["baseline_producer"] != "WK-EXE-02"
                or row.get("output_owner") is not None
            ):
                raise ValidationFailure(
                    f"{task_id} product runner ownership binding is invalid"
                )


def _repair_v1_076a_producers(generation: dict[str, Any]) -> None:
    task = _task(generation["task_io"])
    paths = {row["locator"]: row for row in task["paths"]}
    edges = {row["locator"]: row for row in task["command_output_edges"]}
    catalog = {
        row["locator"]: row
        for row in generation["local_output_catalog"]["rows"]
        if row["task_id"] == TASK_ID
    }
    for locator in IMPLEMENTATION_LOCATORS:
        path = paths.get(locator, {})
        row = catalog.get(locator, {})
        edge = edges.get(locator, {})
        if (
            path.get("availability_phase") != "implementation"
            or path.get("consumption_phase") != "implementation"
            or path.get("access") not in ("write", "read_write")
            or path.get("producer") != TASK_ID
            or path.get("output_owner") != TASK_ID
            or row.get("availability_phase") != "implementation"
            or edge.get("producer_command_id") != IMPLEMENTATION_PRODUCER
        ):
            raise ValidationFailure(f"V45 {locator} source ownership is not exact")

    for locator in GENERATOR_LOCATORS:
        path = paths.get(locator, {})
        row = catalog.get(locator, {})
        edge = edges.get(locator, {})
        expected_phase = (
            "implementation" if locator in MISPHASED_TREE_LOCATORS else "evidence"
        )
        if (
            path.get("availability_phase") != expected_phase
            or path.get("consumption_phase") != expected_phase
            or path.get("access") not in ("write", "read_write")
            or path.get("producer") != TASK_ID
            or path.get("output_owner") != TASK_ID
            or row.get("availability_phase") != expected_phase
            or edge.get("producer_command_id") != IMPLEMENTATION_PRODUCER
        ):
            raise ValidationFailure(f"V45 {locator} generator defect is not exact")
        path["availability_phase"] = "evidence"
        path["consumption_phase"] = "evidence"
        row["availability_phase"] = "evidence"
        edge["producer_command_id"] = GENERATOR_PRODUCER

    proof = _proof(generation["proof_modules"])
    output_claims = {
        row["output_locator_ids"][0]: row
        for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
    }
    evidence = _evidence(generation["evidence"])
    requirements = {
        row["claim_id"]: row for row in evidence["task_specific_requirements"]
    }
    for locator in GENERATOR_LOCATORS:
        claim = output_claims[locator]
        if (
            claim["producer_command_ids"] != [IMPLEMENTATION_PRODUCER]
            or claim["predicate_parameters"]["producer_command_id"]
            != IMPLEMENTATION_PRODUCER
        ):
            raise ValidationFailure(f"V45 {locator} proof producer is not exact")
        claim["producer_command_ids"] = [GENERATOR_PRODUCER]
        claim["predicate_parameters"]["producer_command_id"] = (
            GENERATOR_PRODUCER
        )
        requirement = requirements[claim["claim_id"]]
        requirement["ordered_command_ids"] = [GENERATOR_PRODUCER]
        requirement["pass_predicate"]["predicate_parameters"][
            "producer_command_id"
        ] = GENERATOR_PRODUCER

    aggregate = next(
        row for row in proof["done_claims"]
        if row["claim_kind"] == "TASK_AGGREGATE"
    )
    aggregate["producer_command_ids"] = sorted({
        producer
        for claim in output_claims.values()
        for producer in claim["producer_command_ids"]
    })
    aggregate_requirement = requirements[aggregate["claim_id"]]
    aggregate_requirement["ordered_command_ids"] = copy.deepcopy(
        aggregate["producer_command_ids"]
    )

    artifacts = {
        row["locator"]: row
        for row in evidence["validator_dispatch"]["artifact_contracts"]
    }
    for locator in GENERATOR_LOCATORS:
        claim = output_claims[locator]
        requirement = requirements[claim["claim_id"]]
        parameters = requirement["pass_predicate"]["predicate_parameters"]
        digest = hashlib.sha256(_json_bytes(parameters, canonical=True)).hexdigest()
        for artifact in requirement["artifact_validators"]:
            artifact["predicate_parameters_sha256"] = digest
        artifacts[locator]["predicate_parameters_sha256"] = digest


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V45.load_generation(root)
    _V45.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v46"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v46",
        "generation": "product-orchestration-v46",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v46",
        "generation": "product-orchestration-v46",
    })
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v45"
    generation["evidence"]["schema"] = "tetra.v1.roadmap.evidence-contracts.v45"
    generation["proof_modules"]["schema"] = "tetra.v1.roadmap.proof-registry.v46"
    generation["proof_cases"]["schema"] = (
        "tetra.v1.roadmap.proof-case-manifest.v46"
    )
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v46",
        "generation": "product-orchestration-v46",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v45",
        "generation": "product-orchestration-v46",
    })

    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"]
        != _BASE.EXPECTED_STALE_CASE_COUNT
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != _BASE.EXPECTED_STALE_CASE_COUNT
    ):
        raise ValidationFailure("V46 versioned selector refresh is incomplete")
    _repair_v1_076a_producers(generation)
    _BASE._recompute_proof_closure(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v48",
        "generation": "product-orchestration-v46",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "V1_076A_GENERATOR_PRODUCER_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_076A_GENERATED_OUTPUTS_BOUND_TO_IMPLEMENTATION_PRODUCER",
            "observed_failure_code": "IMPLEMENTATION_OUTPUT_EDGE_LACKS_WRITABLE_PATH",
            "mismatched_task_id": TASK_ID,
            "repaired_implementation_locator_count": len(
                IMPLEMENTATION_LOCATORS
            ),
            "repaired_generator_producer_locator_count": len(
                GENERATOR_LOCATORS
            ),
            "repaired_generator_tree_phase_count": len(
                MISPHASED_TREE_LOCATORS
            ),
            "decision_successor_path": SUCCESSOR_PATH,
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


def _validate_v1_076a_producers(generation: dict[str, Any]) -> None:
    task = _task(generation["task_io"])
    paths = {row["locator"]: row for row in task["paths"]}
    edges = {row["locator"]: row for row in task["command_output_edges"]}
    catalog = {
        row["locator"]: row
        for row in generation["local_output_catalog"]["rows"]
        if row["task_id"] == TASK_ID
    }
    for locator in IMPLEMENTATION_LOCATORS:
        path = paths.get(locator, {})
        if (
            path.get("availability_phase") != "implementation"
            or path.get("consumption_phase") != "implementation"
            or path.get("access") not in ("write", "read_write")
            or path.get("output_owner") != TASK_ID
            or path.get("producer") != TASK_ID
            or edges.get(locator, {}).get("producer_command_id")
            != IMPLEMENTATION_PRODUCER
            or catalog.get(locator, {}).get("availability_phase")
            != "implementation"
        ):
            raise ValidationFailure(f"V1-076A source ownership mismatch: {locator}")
    for locator in GENERATOR_LOCATORS:
        path = paths.get(locator, {})
        if (
            path.get("availability_phase") != "evidence"
            or path.get("consumption_phase") != "evidence"
            or path.get("access") not in ("write", "read_write")
            or path.get("output_owner") != TASK_ID
            or path.get("producer") != TASK_ID
            or edges.get(locator, {}).get("producer_command_id")
            != GENERATOR_PRODUCER
            or catalog.get(locator, {}).get("availability_phase") != "evidence"
        ):
            raise ValidationFailure(f"V1-076A generator ownership mismatch: {locator}")

    proof = _proof(generation["proof_modules"])
    output_claims = {
        row["output_locator_ids"][0]: row
        for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
    }
    evidence = _evidence(generation["evidence"])
    requirements = {
        row["claim_id"]: row for row in evidence["task_specific_requirements"]
    }
    artifacts = {
        row["locator"]: row
        for row in evidence["validator_dispatch"]["artifact_contracts"]
    }
    for locator in GENERATOR_LOCATORS:
        claim = output_claims[locator]
        requirement = requirements[claim["claim_id"]]
        parameters = claim["predicate_parameters"]
        digest = hashlib.sha256(_json_bytes(parameters, canonical=True)).hexdigest()
        if (
            claim["producer_command_ids"] != [GENERATOR_PRODUCER]
            or parameters.get("producer_command_id") != GENERATOR_PRODUCER
            or requirement["ordered_command_ids"] != [GENERATOR_PRODUCER]
            or requirement["pass_predicate"]["predicate_parameters"]
            != parameters
            or any(
                row["predicate_parameters_sha256"] != digest
                for row in requirement["artifact_validators"]
            )
            or artifacts[locator]["predicate_parameters_sha256"] != digest
        ):
            raise ValidationFailure(f"V1-076A producer proof mismatch: {locator}")

    implementation_paths = {
        locator for locator, path in paths.items()
        if path.get("availability_phase") == "implementation"
        and path.get("output_owner") == TASK_ID
        and path.get("access") in ("write", "read_write")
    }
    implementation_edges = {
        locator for locator, edge in edges.items()
        if edge["producer_command_id"] == IMPLEMENTATION_PRODUCER
    }
    if not implementation_edges.issubset(implementation_paths):
        raise ValidationFailure("V1-076A has an unowned implementation edge")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V45_POINTER).read_bytes()).hexdigest() != V45_POINTER_SHA256:
        raise ValidationFailure("immutable Product V45 predecessor drift")
    if generation.get("generation") != "product-orchestration-v46":
        raise ValidationFailure("V46 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v46",
        "task_io": "tetra.v1.roadmap.task-io.v46",
        "capabilities": "tetra.v1.external-capabilities.v45",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v45",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v46",
        "proof_cases": "tetra.v1.roadmap.proof-case-manifest.v46",
        "coverage": "tetra.v1.roadmap.coverage.v46",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v45",
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V46 {key} schema mismatch")

    selector_issues = _selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V46 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    _BASE._validate_proof_digests(generation)
    mismatches = _proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V46 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    proofs = {
        row["task_id"]: row
        for row in generation["proof_modules"]["proof_contracts"]
    }
    for evidence in generation["evidence"]["contracts"]:
        proof_sha = proofs[evidence["task_id"]]["proof_contract_sha256"]
        if evidence["validator_dispatch"]["pass_predicate"]["proof_contract_sha256"] != proof_sha:
            raise ValidationFailure(
                f"{evidence['task_id']} V46 evidence dispatch proof hash mismatch"
            )

    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [path for path in _V45.OUTPUT_ORDER[:-1] if path in encoded]
    if stale:
        raise ValidationFailure("stale V45 authority locator remains: " + ", ".join(stale))
    _validate_runner_ownership(generation)
    _validate_v1_076a_producers(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation["phase_nodes"] != nodes
        or invalidation["phase_edges"] != edges
        or invalidation["phase_topological_order"] != order
        or invalidation["phase_cycle_count"] != 0
        or invalidation["schema"] != "tetra.v1.invalidation-graph.v48"
        or successor.get("successor_id")
        != "V1_076A_GENERATOR_PRODUCER_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_076A_GENERATED_OUTPUTS_BOUND_TO_IMPLEMENTATION_PRODUCER"
        or successor.get("observed_failure_code")
        != "IMPLEMENTATION_OUTPUT_EDGE_LACKS_WRITABLE_PATH"
        or successor.get("mismatched_task_id") != TASK_ID
        or successor.get("repaired_implementation_locator_count") != 8
        or successor.get("repaired_generator_producer_locator_count") != 11
        or successor.get("repaired_generator_tree_phase_count") != 2
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V46 successor invalidation closure mismatch")
    if len(descendants) != 110 or "V1-041T#implementation" in descendants:
        raise ValidationFailure("V46 successor invalidation is not exact")


def validate_predecessor(root: Path) -> None:
    if hashlib.sha256((root / V45_POINTER).read_bytes()).hexdigest() != V45_POINTER_SHA256:
        raise ValidationFailure("immutable Product V45 predecessor drift")
    _V45.validate_generation(root, _V45.load_generation(root))


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "waiting_external_capabilities": [
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _DIGESTS.CAPABILITY_V2,
            "CAP-SURFACE-INPUT-SNAPSHOT-V1",
        ],
        "proof_ref_mismatch_count": len(_proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _selector_identity_issues(generation)
        ),
        "v1_076a_implementation_locator_count": len(IMPLEMENTATION_LOCATORS),
        "v1_076a_generator_producer_repairs": len(GENERATOR_LOCATORS),
        "v1_076a_generator_tree_phase_repairs": len(
            MISPHASED_TREE_LOCATORS
        ),
        "authority_repair_owner_task_id": "V1-100",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V46 V1-076A producer repair\n\n"
        "V46 preserves immutable V45, bootstrap trust, and completed product "
        "implementations through V1-041T. V45 binds nine evidence-phase files "
        "and two generator-owned evidence trees to the V1-076A implementation "
        "producer, which the live controller rejects before staging. V46 keeps "
        "the eight source locators under the implementation producer and binds "
        "all eleven generated ABI/data/oracle outputs to the exact evidence "
        "generator command. It refreshes selector identities, recomputes every "
        "dependent authority and proof digest, and invalidates exactly 110 "
        "descendants from V1-076A#implementation. No generated-byte restamp, "
        "compatibility fallback, simulated source, or stale evidence is admitted.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v46",
        "generation": "product-orchestration-v46",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v45",
        "generation": "product-orchestration-v46",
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
        "schema": "tetra.v1.roadmap.generation-closure.v44",
        "generation": "product-orchestration-v46",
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
        b"tetra-product-orchestration-v46\0"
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
        "prior_product_evidence_reusable": False,
    })
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v46",
        "manifest_version": 46,
        "generation": "product-orchestration-v46",
        "active": True,
        "predecessor": {
            "path": V45_POINTER,
            "sha256": V45_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V46 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V46 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V46 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V46 active manifest is not canonical JSON")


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
                "authoritative V46 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V46 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v46-stage-", dir=root))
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
            raise ValidationFailure("published V46 member differs: " + ", ".join(stale))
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
        description="Product Orchestration V46 V1-076A producer renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError) as error:
        print(f"product-orchestration-v46: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
