#!/usr/bin/env python3
"""Publish V45 with executable V1-041T output ownership."""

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
    """The V45 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V44_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v44.py"
V44_POINTER = "docs/contracts/release/v1-authority-manifest.v44.json"
V44_POINTER_SHA256 = (
    "cd395291f1fc7c16b185a7b03c292e975f85d426d445fdd7ee1e383583117cf6"
)
TASK_ID = "V1-041T"
SOURCE_PHASE = "V1-041T#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
IMPLEMENTATION_PRODUCER = "V1-041T.implementation_producer.0"
INTEGRATION_PRODUCER = "V1-041T.integration.0"
SUCCESSOR_PATH = (
    "docs/architecture/linux_trace_isolation_v1_ownership_successor_v1.md"
)
P113_PATH = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
    "P113-linux-trace-isolation-v1.md"
)
P113_BYTES = 8827
P113_SHA256 = "dd3a72662ed5c64dfd8db5bc41b546e455b6639e10f87ef1570104f20ac552ba"
IMPLEMENTATION_LOCATORS = (
    "docs/contracts/release/trace-isolation-hook-manifest.v1.schema.json",
    "docs/contracts/release/trace-isolation-receipt.v1.schema.json",
    "runtime/kernel/linux_x64/configs/linux-6.18.38-tetra-v1.config",
    "runtime/kernel/linux_x64/patches/linux-6.18.38-tetra-trace-isolation.patch",
)
EVIDENCE_BUILD_LOCATORS = (
    "reports/v1_0/security/bzImage-tetra-trace-v1",
    "reports/v1_0/security/trace-isolation-initramfs.v1.cpio",
)


def _load_v44_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v44_for_v45", V44_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V44 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V44 = _load_v44_module()
_PHASE_PROJECTION = _V44._PHASE_PROJECTION
_DIGESTS = _V44._DIGESTS

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v45.json",
    "docs/contracts/release/v1-roadmap-task-io.v45.json",
    "docs/contracts/release/v1-external-capabilities.v44.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v44.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v45.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v45.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v45.json",
    "docs/contracts/release/v1-roadmap-coverage.v45.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v44.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v45.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v44.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v43.json",
    (
        "docs/plans/2026-08-10-tetra-v1-product-orchestration-v45-"
        "v1-041t-ownership.md"
    ),
    "docs/contracts/release/v1-authority-manifest.v45.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V44_POINTER,
    "scripts/release/v1_0/product_orchestration_v44.py",
    "scripts/release/v1_0/validate-v1-roadmap-v44.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v44_selector_identity_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v45.py",
    "scripts/release/v1_0/validate-v1-roadmap-v45.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v45_v1_041t_ownership_successor_test.py"
    ),
    SUCCESSOR_PATH,
    P113_PATH,
)
JOURNAL = ".product-orchestration-v45-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V44.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V44._json_bytes(value, canonical=canonical)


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
        ("product-orchestration-v44", "product-orchestration-v45"),
        ("tetra.v1.roadmap.task-graph.v44", "tetra.v1.roadmap.task-graph.v45"),
        ("tetra.v1.roadmap.task-io.v44", "tetra.v1.roadmap.task-io.v45"),
        ("tetra.v1.external-capabilities.v43", "tetra.v1.external-capabilities.v44"),
        (
            "tetra.v1.roadmap.evidence-contracts.v43",
            "tetra.v1.roadmap.evidence-contracts.v44",
        ),
        ("tetra.v1.roadmap.proof-registry.v44", "tetra.v1.roadmap.proof-registry.v45"),
        (
            "tetra.v1.roadmap.proof-case-manifest.v44",
            "tetra.v1.roadmap.proof-case-manifest.v45",
        ),
        ("tetra.v1.invalidation-graph.v46", "tetra.v1.invalidation-graph.v47"),
        ("tetra.v1.roadmap.coverage.v44", "tetra.v1.roadmap.coverage.v45"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v43",
            "tetra.v1.roadmap.local-output-contract-catalog.v44",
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
        raise ValidationFailure("V45 invalidation source is absent")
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
    return _V44._proof_ref_mismatches(generation)


def _selector_identity_issues(generation: dict[str, Any]) -> list[str]:
    return _V44._selector_identity_issues(generation)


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
    if not _V44.EXECUTOR_PATHS.issubset(owned):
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
            _V44.STALE_CORPUS_PATH in paths
            or not _V44.EXECUTOR_PATHS.issubset(paths)
        ):
            raise ValidationFailure(f"{task_id} product runner owner path drifted")
        for locator in _V44.EXECUTOR_PATHS:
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


def _repair_v1_041t_ownership(generation: dict[str, Any]) -> None:
    task = _task(generation["task_io"])
    paths = {row["locator"]: row for row in task["paths"]}
    edges = {row["locator"]: row for row in task["command_output_edges"]}
    catalog = {
        row["locator"]: row
        for row in generation["local_output_catalog"]["rows"]
        if row["task_id"] == TASK_ID
    }
    for locator in IMPLEMENTATION_LOCATORS:
        path = paths.get(locator)
        row = catalog.get(locator)
        edge = edges.get(locator)
        if (
            path is None
            or row is None
            or edge is None
            or path["availability_phase"] != "evidence"
            or path["consumption_phase"] != "evidence"
            or row["availability_phase"] != "evidence"
            or edge["producer_command_id"] != IMPLEMENTATION_PRODUCER
        ):
            raise ValidationFailure(f"V44 {locator} phase defect is not exact")
        path["availability_phase"] = "implementation"
        path["consumption_phase"] = "implementation"
        row["availability_phase"] = "implementation"

    for locator in EVIDENCE_BUILD_LOCATORS:
        path = paths.get(locator)
        edge = edges.get(locator)
        if (
            path is None
            or edge is None
            or path["availability_phase"] != "evidence"
            or path["consumption_phase"] != "evidence"
            or edge["producer_command_id"] != IMPLEMENTATION_PRODUCER
        ):
            raise ValidationFailure(f"V44 {locator} producer defect is not exact")
        edge["producer_command_id"] = INTEGRATION_PRODUCER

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
    for locator in EVIDENCE_BUILD_LOCATORS:
        claim = output_claims[locator]
        if (
            claim["producer_command_ids"] != [IMPLEMENTATION_PRODUCER]
            or claim["predicate_parameters"]["producer_command_id"]
            != IMPLEMENTATION_PRODUCER
        ):
            raise ValidationFailure(f"V44 {locator} proof producer is not exact")
        claim["producer_command_ids"] = [INTEGRATION_PRODUCER]
        claim["predicate_parameters"]["producer_command_id"] = (
            INTEGRATION_PRODUCER
        )
        requirement = requirements[claim["claim_id"]]
        requirement["ordered_command_ids"] = [INTEGRATION_PRODUCER]
        requirement["pass_predicate"]["predicate_parameters"][
            "producer_command_id"
        ] = INTEGRATION_PRODUCER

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
    for locator in EVIDENCE_BUILD_LOCATORS:
        claim = output_claims[locator]
        requirement = requirements[claim["claim_id"]]
        parameters = requirement["pass_predicate"]["predicate_parameters"]
        digest = hashlib.sha256(_json_bytes(parameters, canonical=True)).hexdigest()
        for artifact in requirement["artifact_validators"]:
            artifact["predicate_parameters_sha256"] = digest
        artifacts[locator]["predicate_parameters_sha256"] = digest


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V44.load_generation(root)
    _V44.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v45"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v45",
        "generation": "product-orchestration-v45",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v45",
        "generation": "product-orchestration-v45",
    })
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v44"
    generation["evidence"]["schema"] = "tetra.v1.roadmap.evidence-contracts.v44"
    generation["proof_modules"]["schema"] = "tetra.v1.roadmap.proof-registry.v45"
    generation["proof_cases"]["schema"] = (
        "tetra.v1.roadmap.proof-case-manifest.v45"
    )
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v45",
        "generation": "product-orchestration-v45",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v44",
        "generation": "product-orchestration-v45",
    })

    selector_repair = _V44._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"]
        != _V44.EXPECTED_STALE_CASE_COUNT
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != _V44.EXPECTED_STALE_CASE_COUNT
    ):
        raise ValidationFailure("V45 versioned selector refresh is incomplete")
    _repair_v1_041t_ownership(generation)
    _V44._recompute_proof_closure(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v47",
        "generation": "product-orchestration-v45",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "V1_041T_OUTPUT_OWNERSHIP_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_041T_IMPLEMENTATION_EDGES_LACK_PHASE_OWNERSHIP",
            "observed_failure_code": "IMPLEMENTATION_OUTPUT_EDGE_LACKS_WRITABLE_PATH",
            "mismatched_task_id": TASK_ID,
            "repaired_implementation_locator_count": len(
                IMPLEMENTATION_LOCATORS
            ),
            "repaired_evidence_producer_locator_count": len(
                EVIDENCE_BUILD_LOCATORS
            ),
            "restored_authority_path": P113_PATH,
            "restored_authority_sha256": P113_SHA256,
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


def _validate_p113(root: Path) -> None:
    path = root / P113_PATH
    if (
        path.stat().st_size != P113_BYTES
        or hashlib.sha256(path.read_bytes()).hexdigest() != P113_SHA256
    ):
        raise ValidationFailure("V45 P113 authority bytes drifted")


def _validate_v1_041t_ownership(generation: dict[str, Any]) -> None:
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
            raise ValidationFailure(f"V1-041T ownership mismatch: {locator}")
    for locator in EVIDENCE_BUILD_LOCATORS:
        path = paths.get(locator, {})
        if (
            path.get("availability_phase") != "evidence"
            or path.get("consumption_phase") != "evidence"
            or path.get("output_owner") != TASK_ID
            or edges.get(locator, {}).get("producer_command_id")
            != INTEGRATION_PRODUCER
            or catalog.get(locator, {}).get("availability_phase") != "evidence"
        ):
            raise ValidationFailure(f"V1-041T ownership mismatch: {locator}")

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
    for locator in EVIDENCE_BUILD_LOCATORS:
        claim = output_claims[locator]
        requirement = requirements[claim["claim_id"]]
        parameters = claim["predicate_parameters"]
        digest = hashlib.sha256(_json_bytes(parameters, canonical=True)).hexdigest()
        if (
            claim["producer_command_ids"] != [INTEGRATION_PRODUCER]
            or parameters.get("producer_command_id") != INTEGRATION_PRODUCER
            or requirement["ordered_command_ids"] != [INTEGRATION_PRODUCER]
            or requirement["pass_predicate"]["predicate_parameters"]
            != parameters
            or any(
                row["predicate_parameters_sha256"] != digest
                for row in requirement["artifact_validators"]
            )
            or artifacts[locator]["predicate_parameters_sha256"] != digest
        ):
            raise ValidationFailure(f"V1-041T ownership mismatch: {locator}")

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
        raise ValidationFailure("V1-041T ownership has an unowned implementation edge")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V44_POINTER).read_bytes()).hexdigest() != V44_POINTER_SHA256:
        raise ValidationFailure("immutable Product V44 predecessor drift")
    _validate_p113(root)
    if generation.get("generation") != "product-orchestration-v45":
        raise ValidationFailure("V45 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v45",
        "task_io": "tetra.v1.roadmap.task-io.v45",
        "capabilities": "tetra.v1.external-capabilities.v44",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v44",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v45",
        "proof_cases": "tetra.v1.roadmap.proof-case-manifest.v45",
        "coverage": "tetra.v1.roadmap.coverage.v45",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v44",
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V45 {key} schema mismatch")

    selector_issues = _selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V45 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    _V44._validate_proof_digests(generation)
    mismatches = _proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V45 proof-reference closure mismatch: "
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
                f"{evidence['task_id']} V45 evidence dispatch proof hash mismatch"
            )

    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [path for path in _V44.OUTPUT_ORDER[:-1] if path in encoded]
    if stale:
        raise ValidationFailure("stale V44 authority locator remains: " + ", ".join(stale))
    _validate_runner_ownership(generation)
    _validate_v1_041t_ownership(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation["phase_nodes"] != nodes
        or invalidation["phase_edges"] != edges
        or invalidation["phase_topological_order"] != order
        or invalidation["phase_cycle_count"] != 0
        or invalidation["schema"] != "tetra.v1.invalidation-graph.v47"
        or successor.get("successor_id")
        != "V1_041T_OUTPUT_OWNERSHIP_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_041T_IMPLEMENTATION_EDGES_LACK_PHASE_OWNERSHIP"
        or successor.get("observed_failure_code")
        != "IMPLEMENTATION_OUTPUT_EDGE_LACKS_WRITABLE_PATH"
        or successor.get("mismatched_task_id") != TASK_ID
        or successor.get("repaired_implementation_locator_count") != 4
        or successor.get("repaired_evidence_producer_locator_count") != 2
        or successor.get("restored_authority_path") != P113_PATH
        or successor.get("restored_authority_sha256") != P113_SHA256
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V45 successor invalidation closure mismatch")
    if len(descendants) != 204 or "V1-041P#implementation" in descendants:
        raise ValidationFailure("V45 successor invalidation is not exact")


def validate_predecessor(root: Path) -> None:
    if hashlib.sha256((root / V44_POINTER).read_bytes()).hexdigest() != V44_POINTER_SHA256:
        raise ValidationFailure("immutable Product V44 predecessor drift")
    _V44.validate_generation(root, _V44.load_generation(root))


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
        "v1_041t_implementation_locator_repairs": len(IMPLEMENTATION_LOCATORS),
        "v1_041t_evidence_producer_repairs": len(EVIDENCE_BUILD_LOCATORS),
        "v1_041t_p113_sha256": P113_SHA256,
        "authority_repair_owner_task_id": "V1-100",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V45 V1-041T ownership repair\n\n"
        "V45 preserves immutable V44, bootstrap trust, and completed product "
        "implementations through V1-041P. V44 binds six evidence-phase outputs "
        "to the V1-041T implementation producer and omits the required P113 "
        "authority bytes. V45 restores the exact 8,827-byte P113 member, moves "
        "the four normative N outputs to implementation, binds the bzImage and "
        "initramfs claims to the real network-denied double-clean integration "
        "build, refreshes versioned selector identities, recomputes every "
        "dependent authority and proof digest, and invalidates exactly 204 "
        "descendants from V1-041T#implementation. No mock Linux source, stale "
        "image, compatibility fallback, evidence restamp, or output deletion is "
        "admitted.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v45",
        "generation": "product-orchestration-v45",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v44",
        "generation": "product-orchestration-v45",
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
        "schema": "tetra.v1.roadmap.generation-closure.v43",
        "generation": "product-orchestration-v45",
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
        b"tetra-product-orchestration-v45\0"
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
        "manifest_version": 45,
        "generation": "product-orchestration-v45",
        "active": True,
        "predecessor": {
            "path": V44_POINTER,
            "sha256": V44_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V45 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V45 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V45 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V45 active manifest is not canonical JSON")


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
                "authoritative V45 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V45 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v45-stage-", dir=root))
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
            raise ValidationFailure("published V45 member differs: " + ", ".join(stale))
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
        description="Product Orchestration V45 V1-041T ownership renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError) as error:
        print(f"product-orchestration-v45: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
